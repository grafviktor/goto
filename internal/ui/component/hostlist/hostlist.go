// Package hostlist implements the host list view.
package hostlist

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/samber/lo"

	"github.com/grafviktor/goto/internal/constant"
	hostModel "github.com/grafviktor/goto/internal/model/host"
	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/storage"
	"github.com/grafviktor/goto/internal/ui/message"
	"github.com/grafviktor/goto/internal/utils"
)

const (
	itemNotSelectedErrMsg      = "you must select an item"
	modeCloseApp               = "closeApp"
	modeDefault                = ""
	modeRemoveItem             = "removeItem"
	modeSSHCopyID              = "sshCopyID"
	defaultListTitle           = "press 'n' to add a new host"
	timeToWaitForSecondClick   = 500 * time.Millisecond
	timeToWaitForSSHConfigLoad = 100 * time.Millisecond
	sshConfigLoadRetryCount    = 5
)

type iLogger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
	Warn(format string, args ...any)
	Error(format string, args ...any)
}

type msgToggleLayout struct{ layout constant.ScreenLayout }

type msgSecondClickTimeOut struct{}

type msgHostSSHConfigLoadWait struct {
	hostID       int
	attemptsLeft int
	processType  constant.ProcessType
}

func buildHostSSHConfigLoadWaitCmd(host hostModel.Host, processType constant.ProcessType, attemptsLeft int) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(timeToWaitForSSHConfigLoad)
		return msgHostSSHConfigLoadWait{
			hostID:       host.ID,
			attemptsLeft: attemptsLeft,
			processType:  processType,
		}
	}
}

type Model struct {
	list.Model

	repo                storage.HostStorage
	keyMap              *keyMap
	appState            *state.State
	logger              iLogger
	mode                string
	sessionSidebar      bool
	showingNotification bool
	styles              styles
	// For handling double click
	waitForSecondClick bool
}

// New - creates new host list model.
// context - is not used.
// storage - is the data layer.
// appState - is the application state, usually we want to restore previous state when application restarts,
// for instance focus previously selected host.
// log - application logger.
func New(_ context.Context, storage storage.HostStorage, appState *state.State, log iLogger) *Model {
	delegate := NewHostDelegate(&appState.ScreenLayout, &appState.Group, log)
	delegateKeys := newDelegateKeyMap()

	var listItems []list.Item
	model := list.New(listItems, delegate, 0, 0)
	model.Filter = hostListFilter

	// Setup styles.
	styles := defaultStyles()
	model.Styles = styles.list
	model.Styles.HelpStyle = styles.footer
	filterStyles := model.FilterInput.Styles()
	filterStyles.Focused.Prompt = styles.prompt
	filterStyles.Focused.Text = styles.filterInput
	model.FilterInput.SetStyles(filterStyles)

	model.Paginator.ActiveDot = styles.paginatorActiveDot
	model.Paginator.InactiveDot = styles.paginatorInactiveDot
	model.Help.Styles = styles.help

	m := Model{
		Model:    model,
		keyMap:   delegateKeys,
		repo:     storage,
		appState: appState,
		logger:   log,
		styles:   styles,
	}

	m.KeyMap.CursorUp.Unbind()
	m.KeyMap.CursorUp = delegateKeys.cursorUp
	m.KeyMap.CursorDown.Unbind()
	m.KeyMap.CursorDown = delegateKeys.cursorDown

	// Additional key mappings for the short and full help views. This allows
	// you to add additional key mappings to the help menu without
	// re-implementing the help component.
	m.AdditionalShortHelpKeys = delegateKeys.ShortHelp
	m.AdditionalFullHelpKeys = delegateKeys.FullHelp

	m.Title = defaultListTitle

	return &m
}

func (m *Model) Init() tea.Cmd {
	// This function is called from model.go#init() file
	return m.loadHosts()
}

func (m *Model) loadHosts() tea.Cmd {
	m.logger.Debug("[UI] Load hostnames from the database")
	hosts, err := m.repo.GetAll()
	if err != nil {
		m.logger.Error("[UI] Cannot read database. %v", err)
		return message.TeaCmd(message.ExitWithError{Err: err})
	}

	// If host group is selected only load hosts from this group.
	if m.appState.Group != "" {
		hosts = lo.Filter(hosts, func(h hostModel.Host, _ int) bool {
			return strings.EqualFold(h.Group, m.appState.Group)
		})
	}

	// Wrap hosts into List items.
	items := make([]list.Item, 0, len(hosts))
	for _, h := range hosts {
		items = append(items, ListItemHost{Host: h})
	}

	slices.SortFunc(items, hostComparator)
	setItemsCmd := m.SetItems(items)
	selectHostByIDCmd := m.selectHostByID(m.appState.Selected)
	return tea.Sequence(setItemsCmd, selectHostByIDCmd)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m, m.handleKeyboardEvent(msg)
	case tea.MouseMsg:
		return m, m.handleMouseMsg(msg)
	case msgSecondClickTimeOut:
		m.logger.Debug("[UI] Second click timeout. Stay on the focused host.")
		m.waitForSecondClick = false
		return m, nil
	case tea.WindowSizeMsg:
		// Triggers immediately after app start because we render this component by default
		h, v := m.styles.componentMargins.GetFrameSize()
		m.SetSize(msg.Width-h, msg.Height-v)
		m.limitHelpWidth()
		m.logger.Debug("[UI] Set host list size: %d %d", m.Width(), m.Height())
		return m, nil
	case msgHostSSHConfigLoadWait:
		cmd := m.onHostSSHConfigLoadWait(msg)
		return m, cmd
	case message.HostSSHConfigLoadComplete:
		m.onHostSSHConfigLoaded(msg)
		return m, nil
	case message.HostUpdate:
		cmd := m.onHostUpdated(msg)
		return m, cmd
	case message.HostCreate:
		cmd := m.onHostCreated(msg)
		return m, cmd
	case message.GroupSelect:
		cmd := m.onGroupSelect(msg)
		return m, cmd
	case message.HideUINotification:
		if msg.ComponentName == "hostlist" && m.showingNotification {
			m.logger.Debug("[UI] Hide notification message by timeout")
			m.showingNotification = false
			m.updateTitle()
		}

		return m, nil
	case message.ErrorOccurred:
		return m, m.displayNotificationMsg(msg.Err.Error())
	default:
		m.SetShowStatusBar(m.FilterState() != list.Unfiltered)
		return m, m.updateChildModel(msg)
	}
}

func (m *Model) handleKeyboardEvent(msg tea.KeyPressMsg) tea.Cmd {
	m.showingNotification = false // Reset notification, when user presses any key.

	if cmd, handled := m.ignoreSessionSidebarKey(msg); handled {
		return cmd
	}

	switch {
	case m.SettingFilter():
		m.logger.Debug("[UI] Process key message when in filter mode")
		// If filter is enabled, we should not handle any keyboard messages,
		// as it should be done by filter component.
		if key.Matches(msg, m.KeyMap.AcceptWhileFiltering) {
			// When user presses enter key while in filter mode, we should load SSH config.
			m.logger.Debug("[UI] Focus item while in filter mode")
			return tea.Sequence(m.updateChildModel(msg), m.onFocusChanged())
		} else if key.Matches(msg, m.KeyMap.CancelWhileFiltering) {
			// When user presses Escape key while in filter mode without accepting filter results.
			// Be aware that focus will be set to the first item from the search results, though we haven't
			// selected it explicitly.
			m.logger.Debug("[UI] Clear and exit filter mode")

			if hostItem, ok := m.SelectedItem().(ListItemHost); ok {
				selectedID := hostItem.ID
				return tea.Sequence(m.updateChildModel(msg), m.selectHostByID(selectedID))
			}
		}
		m.logger.Debug("[UI] The host filter handles key %q.", msg.String())
		return m.updateChildModel(msg)
	case key.Matches(msg, m.Model.KeyMap.ClearFilter):
		// When user clears the host filter, child model resets the focus. Explicitly set focus on previously selected item.
		selectedID := m.SelectedItem().(ListItemHost).ID //nolint:errcheck // SelectedItem always returns ListItemHost
		m.logger.Debug("[UI] Clear the filter and restore focus to host id %d.", selectedID)
		return tea.Sequence(m.updateChildModel(msg), m.selectHostByID(selectedID))
	case m.mode != modeDefault:
		// Handle key event when some mode is enabled. For instance "removeMode".
		m.logger.Debug("[UI] Handle key %q in %s mode.", msg.String(), m.mode)
		return m.handleKeyEventWhenModeEnabled(msg)
	case key.Matches(msg, m.keyMap.selectGroup):
		m.logger.Debug("[UI] Open the group list.")
		return message.TeaCmd(message.ViewGroupListOpen{})
	case key.Matches(msg, m.keyMap.connect):
		m.logger.Debug("[UI] Connect to the focused host.")
		return m.constructProcessCmd(constant.ProcessTypeSSHConnect)
	case key.Matches(msg, m.keyMap.copyID):
		m.logger.Debug("[UI] Ask to copy the SSH key to the focused host.")
		return m.enterSSHCopyIDMode()
	case key.Matches(msg, m.keyMap.remove):
		m.logger.Debug("[UI] Ask to remove the focused host.")
		return m.enterRemoveItemMode()
	case key.Matches(msg, m.keyMap.edit):
		m.logger.Debug("[UI] Edit the focused host.")
		return m.editItem()
	case key.Matches(msg, m.keyMap.append):
		m.logger.Debug("[UI] Open the host editor for a new host.")
		return message.TeaCmd(message.ViewHostEditOpen{}) // When create a new item, jump to edit mode.
	case key.Matches(msg, m.keyMap.clone):
		m.logger.Debug("[UI] Clone the focused host.")
		return m.copyItem()
	case key.Matches(msg, m.keyMap.toggleLayout):
		m.logger.Debug("[UI] Toggle the host list layout.")
		return m.onToggleLayout()
	case msg.Key().Code == tea.KeyEsc:
		m.logger.Debug("[UI] Receive Escape key. Ask user for confirmation to close the app.")
		m.enterCloseAppMode()
		return nil
	default:
		cmd := m.updateChildModel(msg)
		return tea.Sequence(cmd, m.onFocusChanged())
	}
}

func (m *Model) handleMouseMsg(msg tea.MouseMsg) tea.Cmd {
	if m.mode != modeDefault {
		m.logger.Debug("[UI] Ignore the mouse event while in %s mode.", m.mode)
		return nil
	}

	if m.FilterState() == list.Filtering {
		m.logger.Debug("[UI] Ignore the mouse event while filtering hosts.")
		return nil
	}

	if msg, ok := msg.(tea.MouseClickMsg); ok {
		if msg.Mouse().Button == tea.MouseLeft {
			return m.focusItem(msg.Mouse().Y)
		}

		m.logger.Debug("[UI] Ignore the %s mouse button.", msg.Mouse().Button)
	}

	return nil
}

func (m *Model) focusItem(atPosition int) tea.Cmd {
	if m.paginatorRowPosition() == atPosition {
		return m.handlePaginatorClick()
	}

	index := m.itemAt(atPosition)
	if index < 0 {
		m.logger.Debug("[UI] Mouse click misses the host list at row %d.", atPosition)
		return nil
	}

	if index == m.Index() && m.waitForSecondClick {
		m.waitForSecondClick = false
		m.logger.Debug("[UI] Mouse double click. Connect to the focused host.")
		return m.constructProcessCmd(constant.ProcessTypeSSHConnect)
	}

	m.Select(index)
	m.waitForSecondClick = true
	m.logger.Debug("[UI] Mouse click. Focus host at index %d and wait for a second click.", index)
	return tea.Batch(m.onFocusChanged(), tea.Tick(timeToWaitForSecondClick, func(_ time.Time) tea.Msg {
		return msgSecondClickTimeOut{}
	}))
}

func (m *Model) paginatorRowPosition() int {
	if m.Paginator.TotalPages <= 1 {
		return -1
	}

	paginationStyle := m.Styles.PaginationStyle
	// This tweak is taken from charm.land/bubbles/v2@v2.1.0/list/list.go lines 1195-1200
	if paginationStyle.GetMarginTop() == 0 {
		paginationStyle = paginationStyle.MarginTop(1)
	}

	paginationHeight := lipgloss.Height(paginationStyle.Render(m.Paginator.View()))
	helpHeight := lipgloss.Height(m.Styles.HelpStyle.Render(m.Help.View(m.Model)))
	// Take the full height plus top margin and subtract help and pagination heights
	topSectionsHeight := m.styles.componentMargins.GetMarginTop() + m.Height() - helpHeight - paginationHeight
	// Height of the top sections plus paginator margin is becoming your paginator index.
	return topSectionsHeight + paginationStyle.GetMarginTop()
}

func (m *Model) handlePaginatorClick() tea.Cmd {
	if m.Paginator.TotalPages <= 1 {
		m.logger.Debug("[UI] Click on the paginator. There is only one page. Ignore.")
		return nil
	}

	// Paginator must reset the second click wait flag as we're
	// changing pages and user cannot click to the same host.
	m.waitForSecondClick = false

	if m.Paginator.OnLastPage() {
		for !m.Paginator.OnFirstPage() {
			m.Paginator.PrevPage()
		}
	} else {
		m.Paginator.NextPage()

		// When go to a next page, the list focuses an item which is located at the same
		// index as on the current page. What will happen if current page contains
		// 10 items and 10th item is selected and we move to the next page where only 5 items?
		// Nothing will be focused! Here we explicitly focus the last item in the list.
		if m.Paginator.OnLastPage() && m.SelectedItem() == nil {
			m.Select(len(m.VisibleItems()) - 1)
			m.logger.Debug("[UI] Select the last host on the page.")
		}
	}

	m.logger.Debug("[UI] Click on paginator. Move to page: %d, total pages: %d.",
		m.Paginator.Page+1, m.Paginator.TotalPages)
	return m.onFocusChanged()
}

func (m *Model) itemAt(mousePositionY int) int {
	topOffset := m.styles.componentMargins.GetMarginTop()
	// There is no direct way to get height of the title, that's why we
	// simulate what render does and calculate its height manually.
	topOffset += lipgloss.Height(m.Styles.TitleBar.Render(m.Styles.Title.Render(m.Title)))
	if m.ShowStatusBar() {
		// Need to render at least one letter to get real height.
		topOffset += lipgloss.Height(m.Styles.StatusBar.Render("x"))
	}

	// mousePositionInList is just the position relative to the list start, excluding top offset.
	// offSet is where the first item starts.
	mousePositionInList := mousePositionY - topOffset
	if mousePositionInList < 0 {
		return -1
	}

	// List item height depends on the current screen layout.
	listItemHeight := 3
	if m.appState.ScreenLayout == constant.ScreenLayoutCompact {
		listItemHeight = 1
	}

	indexOnPage := mousePositionInList / listItemHeight
	pageStart, pageEnd := m.Paginator.GetSliceBounds(len(m.VisibleItems()))
	visibleItemIndex := pageStart + indexOnPage
	if visibleItemIndex >= pageEnd {
		// We're beyond the bottom of the list
		return -1
	}
	return visibleItemIndex
}

func (m *Model) View() tea.View {
	// Keep the shortcut row inside the list. See limitHelpWidth.
	m.limitHelpWidth()
	return tea.NewView(m.styles.componentMargins.Render(m.Model.View()))
}

// limitHelpWidth stops the shortcut row from stretching the host list.
// Without this fix, help line is longer than component width. It breaks
// split view mode.
func (m *Model) limitHelpWidth() {
	width := m.Width()
	if width < 1 {
		return
	}

	inner := max(width-m.Styles.HelpStyle.GetHorizontalFrameSize(), 1)

	m.Help.SetWidth(inner)
	m.Styles.HelpStyle = m.Styles.HelpStyle.Width(width).MaxWidth(width)
}

func (m *Model) updateChildModel(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.Model, cmd = m.Model.Update(msg)

	return cmd
}

/*
 * Actions.
 */

func (m *Model) removeItem() tea.Cmd {
	m.logger.Debug("[UI] Remove host from the database")
	// Potential bug when filter is enabled as selected item reads from collection duplicate!
	// Consider taking "item" from m.Items()
	item, ok := m.SelectedItem().(ListItemHost)
	if !ok {
		// We should not be here at all, because delete
		// button isn't available when a host is not selected.
		m.logger.Error("[UI] Cannot cast selected item to host model")
		return message.TeaCmd(message.ErrorOccurred{Err: errors.New(itemNotSelectedErrMsg)})
	}

	err := m.repo.Delete(item.ID)
	if err != nil {
		m.logger.Debug("[UI] Error removing host from the database. %v", err)
		return message.TeaCmd(message.ErrorOccurred{Err: err})
	}

	_, index, _ := lo.FindIndexOf(m.Items(), func(i list.Item) bool {
		return i.(ListItemHost).ID == item.ID //nolint:errcheck // i always contains ListItemHost
	})

	/*
		nolint-godox BUG: Steps to reproduce:
		Create hosts with following titles:
		1
		1 (7)
		1 (7) (1)
		1 (7) (2)
		1 (7) (3)

		Go into filter mode and type "7"
		Delete host "1 (7) (2)"
		Go to host "1 (7)" and copy it
		Host "1 (7) (2)" will be re-created. All looks correct:
		1
		1 (7)
		1 (7) (1)
		1 (7) (2) // If you try to edit it, all fields will be empty
		1 (7) (3)

		Now restart the application and notice that re-created host was saved with a wrong title:
		1
		1 (7)
		1 (7) (1)
		1 (7) (1) // WRONG: Should be "1 (7) (2)"
		1 (7) (3)

		Brief analysis:
		When filter is enabled and user deletes and item, list.go modifies 2 collections simultaneously:
		1. m.items
		2. m.filteredItems

		These 2 collections are modified by RemoveItem method where we send the index of the item which should be removed.
		Because the index of the same item can be different in m.items and m.filteredItems, RemoveItem deletes different
		items in m.Items and m.filteredItems:

		m.items
			1
			1 (7)
			1 (7) (1)
			1 (7) (2) // index = 3, in m.items we delete item "1 (7) (2)"
			1 (7) (3)

		m.filteredItems
			1 (7)
			1 (7) (1)
			1 (7) (2)
			1 (7) (3) // index = 3, in m.filteredItems we delete item "1 (7) (3)"

		To raise a bug in https://charm.land/bubbles/v2 project
	*/
	m.Model.RemoveItem(index)
	// We have to reset filter when remove an item from the list because of the aforementioned bug.
	m.Model.ResetFilter()

	if index >= 1 {
		// If it's not the first item in the list, then let's focus on the previous one.
		m.Select(index - 1)
	}

	return tea.Sequence(
		m.onFocusChanged(),
		m.displayNotificationMsg(fmt.Sprintf("deleted \"%s\"", item.Title())),
	)
}

func (m *Model) editItem() tea.Cmd {
	item, ok := m.SelectedItem().(ListItemHost)
	if !ok {
		m.logger.Debug("[UI] Cannot edit. No host is selected.")
		return message.TeaCmd(message.ErrorOccurred{Err: errors.New(itemNotSelectedErrMsg)})
	}

	// m.Model.ResetFilter()
	m.logger.Info("[UI] Edit item id: %d, title: %s", item.ID, item.Title())
	return tea.Sequence(
		message.TeaCmd(message.ViewHostEditOpen{HostID: item.ID}),
		// Load SSH config for the selected host
		message.TeaCmd(message.RunProcessSSHLoadConfig{Host: item.Host}),
	)
}

func (m *Model) copyItem() tea.Cmd {
	item, ok := m.SelectedItem().(ListItemHost)
	if !ok {
		m.logger.Error("[UI] Cannot cast selected item to host model")
		return message.TeaCmd(message.ErrorOccurred{Err: errors.New(itemNotSelectedErrMsg)})
	}

	originalHost := item.Host
	m.logger.Info("[UI] Copy host item id: %d, title: %s", originalHost.ID, originalHost.Title)
	clonedHost := originalHost.Clone()
	for i := 1; ok; i++ {
		// Keep generating new title until it's unique
		clonedHostTitle := fmt.Sprintf("%s (%d)", originalHost.Title, i)
		listItems := m.Items()
		idx := slices.IndexFunc(listItems, func(li list.Item) bool {
			return li.(ListItemHost).Title() == clonedHostTitle //nolint:errcheck // list item always contains ListItemHost
		})

		// If title is unique, then we assign the title to the cloned host
		if idx < 0 {
			clonedHost.Title = clonedHostTitle
			break
		}
	}

	var err error
	// Re-assign clonedHost to obtain host ID which is assigned by the database
	if clonedHost, err = m.repo.Save(clonedHost); err != nil {
		return message.TeaCmd(message.ErrorOccurred{Err: err})
	}

	titles := lo.Reduce(m.Items(), func(agg []string, item list.Item, _ int) []string {
		return append(agg, item.(ListItemHost).Title()) //nolint:errcheck // item always contains ListItemHost
	}, []string{clonedHost.Title})

	slices.Sort(titles)
	index := lo.IndexOf(titles, clonedHost.Title)
	// We should NOT call onFocusChanged here, because we do not change focus when copying an item.
	return tea.Sequence(
		m.Model.InsertItem(index, ListItemHost{Host: clonedHost}),
		m.displayNotificationMsg(fmt.Sprintf("cloned \"%s\"", clonedHost.Title)),
	)
}

/*
 * Event handlers - those events come from other components.
 */

// onHostUpdated - not only updates a host, it also re-inserts the host into
// a correct position of the host list, to keep it sorted.
func (m *Model) onHostUpdated(msg message.HostUpdate) tea.Cmd {
	updatedHost := ListItemHost{Host: msg.Host}
	// Get all item titles, replacing the updated host's title
	allItems := lo.Map(m.Items(), func(item list.Item, _ int) list.Item {
		host, _ := item.(ListItemHost)
		return lo.Ternary(host.ID == updatedHost.ID, updatedHost, host)
	})

	slices.SortFunc(allItems, hostComparator)
	_, newIndex, _ := lo.FindIndexOf(allItems, func(item list.Item) bool {
		return updatedHost.ID == item.(ListItemHost).ID //nolint:errcheck // item always contains ListItemHost
	})

	_, currentIndex, _ := lo.FindIndexOf(m.Items(), func(item list.Item) bool {
		return updatedHost.ID == item.(ListItemHost).ID //nolint:errcheck // item always contains ListItemHost
	})

	// Do not use m.Index(), as it returns Visible Index, whilst
	// all other functions require the index among all items.
	cmd := lo.Ternary(
		newIndex == currentIndex,
		m.SetItem(currentIndex, updatedHost),
		m.setItemAndReorder(newIndex, currentIndex, updatedHost),
	)

	return tea.Sequence(
		cmd,
		m.onFocusChanged(),
		m.displayNotificationMsg(fmt.Sprintf("saved %q", updatedHost.Title())),
	)
}

func (m *Model) setItemAndReorder(newIndex, currentIndex int, updatedHost ListItemHost) tea.Cmd {
	m.Model.RemoveItem(currentIndex)
	cmd := m.Model.InsertItem(newIndex, updatedHost)

	// The collection is not yet updated and m.VisibleItems() may NOT contain the updated host yet,
	// filtering is enabled. However, we must predict the new host index.
	visibleItems := lo.Map(m.VisibleItems(), func(item list.Item, _ int) list.Item {
		host, _ := item.(ListItemHost)
		return lo.Ternary(host.ID == updatedHost.ID, updatedHost, host)
	})

	slices.SortFunc(visibleItems, hostComparator)
	_, newVisibleItemsIndex, _ := lo.FindIndexOf(visibleItems, func(item list.Item) bool {
		return updatedHost.ID == item.(ListItemHost).ID //nolint:errcheck // item always contains ListItemHost
	})

	m.Select(newVisibleItemsIndex)
	return cmd
}

func (m *Model) onHostCreated(msg message.HostCreate) tea.Cmd {
	// ResetFilter is required here because, user can create a new Item which will be filtered out,
	// therefore the user will not see any changes in the UI which is confusing.
	// ResetFilter must be done before calculating index of the new item.
	// Consider checking if the item will be filtered out or not before deciding whether to reset the filter.
	m.ResetFilter()
	createdHostItem := ListItemHost{Host: msg.Host}

	// Create a safe copy of visible items to avoid modifying the original collection
	items := append([]list.Item{createdHostItem}, m.VisibleItems()...)
	slices.SortFunc(items, hostComparator)
	_, index, _ := lo.FindIndexOf(items, func(item list.Item) bool {
		return createdHostItem.ID == item.(ListItemHost).ID //nolint:errcheck // item always contains ListItemHost
	})

	cmd := m.Model.InsertItem(index, createdHostItem)

	// m.Select requires a visible item index, but because we reset filter VisibleItems array equals to Items
	m.Select(index)

	return tea.Sequence(
		// If host position coincides with other host, then let the underlying model to handle that
		cmd,
		m.onFocusChanged(),
		m.displayNotificationMsg(fmt.Sprintf("created %q", createdHostItem.Title())),
	)
}

func (m *Model) onGroupSelect(msg message.GroupSelect) tea.Cmd {
	var cmds []tea.Cmd
	m.logger.Debug("[UI] Update app state. Active group: %q", msg.Name)
	m.appState.Group = msg.Name
	// Reset filter when group is selected
	m.ResetFilter()
	// We re-load hosts every time a group is selected. This is not the best way
	// to handle this, as it leads to series of hacks here and there. But it's the
	// simplest way to implement it.
	cmds = append(cmds, m.loadHosts())
	// Display selected group notification
	message := lo.Ternary(utils.StringEmpty(&msg.Name), "display all hosts", fmt.Sprintf("group %q", msg.Name))
	cmds = append(cmds, m.displayNotificationMsg(message))

	return tea.Sequence(cmds...)
}

func (m *Model) onFocusChanged() tea.Cmd {
	m.updateTitle()
	m.updateKeyMap()

	if hostItem, ok := m.SelectedItem().(ListItemHost); ok {
		m.logger.Debug("[UI] Focus changed to host id: %v, title: %q", hostItem.ID, hostItem.Title())

		return tea.Sequence(
			message.TeaCmd(message.HostSelect{HostID: hostItem.ID}),
			message.TeaCmd(message.RunProcessSSHLoadConfig{Host: hostItem.Host}),
		)
	}

	m.logger.Debug("[UI] Focus is not set to any item in the list")
	return nil
}

func (m *Model) onHostSSHConfigLoadWait(msg msgHostSSHConfigLoadWait) tea.Cmd {
	// If for some reason we switch to another host while still were waiting for ssh config load, we must ignore this message.
	// However, it looks like a completely synthetic situation, as there is not enough time for user to focus another host.
	if msg.hostID != m.appState.Selected {
		m.logger.Debug("[UI] Ignore SSH config wait for host id %d. Focus stays on host id %d.",
			msg.hostID, m.appState.Selected)
		return nil
	}

	host, _ := m.findHost(msg.hostID)
	if host.SSHHostConfig != nil {
		m.logger.Debug("[UI] SSH config for host id %d is ready. Continue %q.", host.ID, msg.processType)
		return m.constructProcessCmd(msg.processType)
	}

	if msg.attemptsLeft <= 0 {
		errorText := fmt.Sprintf("[UI] SSH config is not set for host ID='%d', Title=%q", host.ID, host.Title)
		m.logger.Error(errorText)
		return message.TeaCmd(message.ErrorOccurred{Err: errors.New(errorText)})
	}

	m.logger.Debug("[UI] SSH config for host id %d is still missing. Retry with %d attempt(s) left.",
		host.ID, msg.attemptsLeft-1)
	return buildHostSSHConfigLoadWaitCmd(host, msg.processType, msg.attemptsLeft-1)
}

func (m *Model) onHostSSHConfigLoaded(msg message.HostSSHConfigLoadComplete) {
	for index, item := range m.Items() {
		if hostListItem, ok := item.(ListItemHost); ok && hostListItem.ID == msg.HostID {
			hostListItem.SSHHostConfig = &msg.Config
			m.SetItem(index, hostListItem)
			m.updateTitle()
			m.logger.Debug("[UI] Store SSH config for host id %d, title %q.", hostListItem.ID, hostListItem.Title())
			break
		}
	}
}

func (m *Model) onToggleLayout() tea.Cmd {
	m.updateChildModel(msgToggleLayout{m.appState.ScreenLayout})
	// When switch between screen layouts, it's required to update pagination.
	// Model's updatePagination method is private and cannot be called from
	// here. One of the ways to trigger it is to invoke model.SetSize method.
	m.Model.SetSize(m.Width(), m.Height())
	// Another hack - need to invoke inner model's private updateKeyBindings method
	// when screen layout is toggled. If not update keybindings, then pagination
	// keys stop working properly when switching between compact and normal layouts.
	// The only way to trigger updateKeyBindings is via SetFilteringEnabled method.
	// The alternative way is copy and paste the entire updateKeyBindings method into
	// this file, and invoke it from here.
	m.SetFilteringEnabled(m.FilteringEnabled())
	notificationMsg := map[constant.ScreenLayout]string{
		constant.ScreenLayoutDescription: "show description",
		constant.ScreenLayoutGroup:       "group view",
		constant.ScreenLayoutCompact:     "compact view",
	}[m.appState.ScreenLayout]

	return m.displayNotificationMsg(notificationMsg)
}

/*
 * Helper methods.
 */

func (m *Model) constructProcessCmd(processType constant.ProcessType) tea.Cmd {
	host, ok := m.findHost(m.appState.Selected)
	if !ok {
		m.logger.Error("[UI] Could not find host with id %d", m.appState.Selected)
		return message.TeaCmd(message.ErrorOccurred{Err: errors.New(itemNotSelectedErrMsg)})
	}

	// If ssh config is not yet loaded, let't give it some time. It's probably an overkill,
	// but we assume that user either moves focus and hit Enter really fast or double-clicks.
	if host.SSHHostConfig == nil {
		m.logger.Warn("[UI] SSH config is not yet loaded for host id %d", m.appState.Selected)
		return buildHostSSHConfigLoadWaitCmd(host, processType, sshConfigLoadRetryCount)
	}

	switch processType { //nolint:exhaustive // allow missing cases
	case constant.ProcessTypeSSHConnect:
		m.logger.Debug("[UI] Start SSH connect for host id %d, title %q.", host.ID, host.Title)
		return message.TeaCmd(message.RunProcessSSHConnect{Host: host})
	case constant.ProcessTypeSSHCopyID:
		m.logger.Debug("[UI] Start SSH key copy for host id %d, title %q.", host.ID, host.Title)
		return message.TeaCmd(message.RunProcessSSHCopyID{Host: host})
	default:
		m.logger.Debug("[UI] Ignore unknown process type %q.", processType)
		return nil
	}
}

func (m *Model) findHost(id int) (hostModel.Host, bool) {
	// Do not use m.SelectedItem() here!
	// list.Model keeps 2 collections - m.items and m.filteredItems, which can be inconsistent
	// as a result in some hosts taken from m.filteredItems ssh config is nil.
	for _, item := range m.Items() {
		if listItemHost, ok := item.(ListItemHost); ok && listItemHost.ID == id {
			return listItemHost.Host, true
		}
	}
	return hostModel.Host{}, false
}

func (m *Model) updateTitle() {
	if m.showingNotification {
		// If notification is displayed, then we should not update the title.
		return
	}

	var newTitle string
	item, isHost := m.SelectedItem().(ListItemHost)
	m.resetTitleStyle()

	switch {
	case m.mode == modeSSHCopyID && isHost:
		newTitle = "copy ssh key to the remote host? (y/N)"
	case m.mode == modeRemoveItem && isHost:
		newTitle = fmt.Sprintf("delete \"%s\"? (y/N)", item.Title())
	case m.mode == modeCloseApp:
		newTitle = "close app? (y/N)"
	case isHost:
		connectCmd := cmdSSHConnectPreview(item.Host)
		newTitle = m.prefixWithGroupName(connectCmd)
	default:
		// If it's NOT a host list item, then probably the list is just empty
		newTitle = m.prefixWithGroupName(defaultListTitle)
	}

	if m.Title != newTitle {
		m.Title = newTitle
		m.logger.Debug("[UI] New list title: %q", strings.TrimSpace(utils.StripStyles(newTitle)))
	}
}

func (m *Model) prefixWithGroupName(title string) string {
	if !utils.StringEmpty(&m.appState.Group) {
		shortGroupName := utils.StringAbbreviation(m.appState.Group)
		title = m.Styles.Title.Render(title)
		m.Styles.Title = m.Styles.Title.Padding(0)
		return fmt.Sprintf("%s%s", m.styles.groupAbbreviation.Render(shortGroupName), title)
	}

	return title
}

// SSH config path regex. Example: "... -F /home/user/.ssh/config ...".
var sshConfigPathRe = regexp.MustCompile(`\s-F "([^"]+)"`)

const sshDefaultPort = "22"

func cmdSSHConnectPreview(h hostModel.Host) string {
	if h.StorageType == constant.HostStorageType.SSHConfig && h.SSHHostConfig != nil {
		// If ssh_config is loaded for the host, then we can build approximate connect command.
		connectCmd := fmt.Sprintf("ssh %s@%s", h.SSHHostConfig.User, h.SSHHostConfig.Hostname)
		// Display only non-default network port
		if h.SSHHostConfig.Port != "" && h.SSHHostConfig.Port != sshDefaultPort {
			connectCmd = fmt.Sprintf("%s -p %s", connectCmd, h.SSHHostConfig.Port)
		}

		return connectCmd
	}

	// Replace Windows ssh prefix "cmd /c ssh" with "ssh"
	connectCmd := strings.Replace(h.CmdSSHConnect(), "cmd /c ", "", 1)
	// Remove ssh config file path (if present)
	connectCmd = sshConfigPathRe.ReplaceAllString(connectCmd, "")

	return connectCmd
}

func (m *Model) updateKeyMap() {
	keyMapState := m.keyMap.UpdateKeyVisibility(m.SelectedItem())
	m.keyMap.back.SetEnabled(false)
	if m.sessionSidebar {
		m.keyMap.disableActionsBesideSession()
		m.keyMap.back.SetEnabled(true)
	}
	m.logger.Debug("[UI] Edit keyboard shortcuts: %v", keyMapState)
}

// SetSessionSidebar limits the list to choosing a host while an SSH session stays open.
func (m *Model) SetSessionSidebar(on bool) {
	if m.sessionSidebar == on {
		return
	}

	m.sessionSidebar = on
	if on {
		m.mode = modeDefault
		m.styles.componentMargins = m.styles.sessionSidebarMargins
	} else {
		m.styles.componentMargins = defaultStyles().componentMargins
	}

	// Drop the cached key state so shortcuts are rebuilt for the new mode.
	m.keyMap.keyMapState = ""
	m.updateKeyMap()
	m.updateTitle()
}

func (m *Model) ignoreSessionSidebarKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.sessionSidebar {
		return nil, false
	}

	switch {
	case msg.Keystroke() == "ctrl+c":
		m.logger.Debug("[UI] Ignore Ctrl+C while hosts are shown beside an SSH session.")
		return nil, true
	case msg.Keystroke() == "q" && !m.SettingFilter():
		m.logger.Debug("[UI] Ignore q while hosts are shown beside an SSH session.")
		return nil, true
	case m.closesSessionSidebar(msg):
		m.logger.Debug("[UI] Close the host list beside the SSH session.")
		return message.TeaCmd(message.SessionHostListClose{}), true
	default:
		return nil, false
	}
}

func (m *Model) closesSessionSidebar(msg tea.KeyPressMsg) bool {
	if msg.Key().Code != tea.KeyEsc || m.SettingFilter() || m.mode != modeDefault {
		return false
	}

	// Escape clears an applied filter before it closes the sidebar.
	return m.FilterState() != list.FilterApplied
}

func (m *Model) selectHostByID(id int) tea.Cmd {
	// Use VisibleItems() instead of Items() because we need to find the correct index when deleting an item
	// while in filter mode where part of the collection is hidden. You can replicate a wrong behavior when using Items():
	// Enter filter mode, enter remove mode and then cancel it. The focus will be lost.
	_, index, found := lo.FindIndexOf(m.VisibleItems(), func(item list.Item) bool {
		hostItem, ok := item.(ListItemHost)
		return ok && hostItem.ID == id
	})

	if found {
		// Here we should check if the item with this index is already selected.
		// However, this will cause problems with title update when we enter remove
		// mode and then cancel it.
		m.Select(index)
	} else {
		// If host is not found, then we should reset the focus. Function 'onFocusChanged', will update application state.
		m.Select(0)
	}

	return m.onFocusChanged()
}

func hostComparator(a, b list.Item) int {
	return a.(ListItemHost).CompareTo(b.(ListItemHost)) //nolint:errcheck // a and b always contain ListItemHost
}

/*
 * Deal with actions which require confirmation from the user.
 */

func (m *Model) enterSSHCopyIDMode() tea.Cmd {
	// Check if item is selected.
	_, ok := m.SelectedItem().(ListItemHost)
	if !ok {
		m.logger.Debug("[UI] Cannot copy id. Host is not selected.")
		return message.TeaCmd(message.ErrorOccurred{Err: errors.New(itemNotSelectedErrMsg)})
	}

	m.mode = modeSSHCopyID
	m.logger.Debug("[UI] Enter %s mode. Ask user for confirmation.", m.mode)
	m.updateTitle()

	return nil
}

func (m *Model) enterRemoveItemMode() tea.Cmd {
	// Check if item is selected.
	_, ok := m.SelectedItem().(ListItemHost)
	if !ok {
		m.logger.Debug("[UI] Cannot remove. Host is not selected.")
		return message.TeaCmd(message.ErrorOccurred{Err: errors.New(itemNotSelectedErrMsg)})
	}

	m.mode = modeRemoveItem
	m.logger.Debug("[UI] Enter %s mode. Ask user for confirmation.", m.mode)
	m.updateTitle()

	return nil
}

func (m *Model) enterCloseAppMode() {
	m.mode = modeCloseApp
	m.logger.Debug("[UI] Enter %s mode. Ask user for confirmation.", m.mode)
	m.updateTitle()
}

func (m *Model) handleKeyEventWhenModeEnabled(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, m.keyMap.confirm) {
		return m.confirmAction()
	}

	// If user doesn't confirm the operation, we go back to normal mode and update
	// title back to normal, this exact key event won't be handled
	m.logger.Debug("[UI] Exit %s mode. Cancel action.", m.mode)

	if hostListItem, ok := m.SelectedItem().(ListItemHost); ok {
		m.mode = modeDefault
		return m.selectHostByID(hostListItem.ID)
	}

	m.logger.Error("[UI] Exit %s mode, but cannot set focus on an item in the list of hosts.", m.mode)
	m.mode = modeDefault
	m.updateTitle()
	return nil
}

func (m *Model) confirmAction() tea.Cmd {
	m.logger.Debug("[UI] Exit %s mode. Confirm action.", m.mode)

	var cmd tea.Cmd

	switch m.mode {
	case modeRemoveItem:
		m.mode = modeDefault
		cmd = m.removeItem() // removeItem triggers title and keymap updates. See "onFocusChanged" method.
	case modeSSHCopyID:
		m.mode = modeDefault
		m.updateTitle()
		cmd = m.constructProcessCmd(constant.ProcessTypeSSHCopyID)
	case modeCloseApp:
		m.mode = modeDefault
		cmd = tea.Quit
	}

	return cmd
}

func (m *Model) SetTitle(title string) {
	m.resetTitleStyle()
	m.Title = title
}

func (m *Model) resetTitleStyle() {
	m.Styles.Title = m.styles.list.Title
}

func (m *Model) displayNotificationMsg(msg string) tea.Cmd {
	if utils.StringEmpty(&msg) {
		return nil
	}

	m.logger.Debug("[UI] Notification message: %s", msg)
	m.showingNotification = true
	return message.DisplayNotification("hostlist", msg, m)
}
