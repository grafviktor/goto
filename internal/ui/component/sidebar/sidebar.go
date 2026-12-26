package sidebar

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/storage"
	"github.com/grafviktor/goto/internal/ui/component/grouplist"
	"github.com/grafviktor/goto/internal/ui/component/hostedit"
	"github.com/grafviktor/goto/internal/ui/component/hostlist"
	"github.com/grafviktor/goto/internal/ui/message"
)

const (
	keySignalInterrupt = "ctrl+c"
)

type iLogger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
	Warn(format string, args ...any)
	Error(format string, args ...any)
}

func New(
	ctx context.Context,
	storage storage.HostStorage,
	appState *state.State,
	log iLogger,
) Model {
	m := Model{
		modelHostList:  hostlist.New(ctx, storage, appState, log),
		modelGroupList: grouplist.New(ctx, storage, appState, log),
		appContext:     ctx,
		hostStorage:    storage,
		appState:       appState,
		logger:         log,
	}

	return m
}

type Model struct {
	appContext         context.Context
	hostStorage        storage.HostStorage
	modelHostList      tea.Model
	modelGroupList     tea.Model
	modelHostEdit      tea.Model
	appState           *state.State
	viewMessageContent string
	logger             iLogger
}

func (m *Model) Init() tea.Cmd {
	m.logger.Debug("[UI] Render main view")
	return tea.Batch(
		// Loads hosts from DB
		m.modelHostList.Init(),
		// Loads groups from DB
		m.modelGroupList.Init(),
	)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg, tea.PasteMsg:
		return m.handleInputEvent(msg)
	case message.ViewHostEditOpen:
		m.logger.Debug("[UI] Open host edit form")
		m.appState.CurrentView = state.ViewEditItem
		ctx := context.WithValue(m.appContext, hostedit.ItemID, msg.HostID)
		m.modelHostEdit = hostedit.New(ctx, m.hostStorage, m.appState, m.logger)
		// The edit form sizes its viewport from the app state when it is created, which is the full
		// width of the terminal. Once the form is rendered, send the terminal size again,
		// so the split view resizes the form to the width of the sidebar.
		resizeCmd := message.TeaCmd(tea.WindowSizeMsg{Height: m.appState.Height, Width: m.appState.Width})
		cmds = append(cmds, resizeCmd)
	case message.ViewHostEditClose:
		m.logger.Debug("[UI] Close host edit form")
		m.appState.CurrentView = state.ViewHostList
	case message.GroupListLoadComplete:
		m.logger.Debug("[UI] Group list loaded. Group count: %d", msg.GroupCount)
		// "~ all ~" is always present, but it's not included into the group count message.
		if msg.GroupCount > 0 && m.appState.ScreenStart == constant.ScreenStartGroups {
			m.logger.Debug("[UI] Open the group list.")
			m.appState.CurrentView = state.ViewGroupList
		}
	case message.ViewGroupListOpen:
		m.logger.Debug("[UI] Open select group form")
		m.appState.CurrentView = state.ViewGroupList
	case message.ViewGroupListClose:
		m.logger.Debug("[UI] Close select group form")
		m.appState.CurrentView = state.ViewHostList
	case message.HostSelect:
		m.logger.Debug("[UI] Update app state. Active host id: %d", msg.HostID)
		m.appState.Selected = msg.HostID
	}

	viewCmds := m.handleNonInputEvent(msg)
	cmds = append(cmds, viewCmds)
	return m, tea.Batch(cmds...)
}

// ShowMessage switches the sidebar to the message view and displays the given content.
func (m *Model) ShowMessage(content string) {
	m.logger.Debug("[UI] Open message view with the output")
	m.viewMessageContent = content
	m.appState.CurrentView = state.ViewMessage
}

// ShowHostList switches the sidebar to the host list view.
func (m *Model) ShowHostList() {
	m.logger.Debug("[UI] Open host list")
	m.appState.CurrentView = state.ViewHostList
}

func (m *Model) View() tea.View {
	// Build UI
	var content tea.View
	switch m.appState.CurrentView {
	case state.ViewHostList:
		content = m.modelHostList.View()
	case state.ViewGroupList:
		content = m.modelGroupList.View()
	case state.ViewMessage:
		content = tea.NewView(m.viewMessageContent)
	case state.ViewEditItem:
		content = m.modelHostEdit.View()
	}

	return content
}

func (m *Model) handleInputEvent(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyPressMsg); ok {
		m.logger.Debug("[UI] Keyboard event: '%v'", msg)
		if keyMsg.Keystroke() == keySignalInterrupt {
			m.logger.Debug("[UI] Receive Ctrl+C. Quit the application")
			return m, tea.Quit
		}
	}

	var cmd tea.Cmd

	// Only current view receives key messages
	switch m.appState.CurrentView {
	case state.ViewMessage:
		// When display external process's output and receive any keyboard event, we:
		// 1. Reset the error message
		// 2. Switch to HostList view
		m.logger.Info("[UI] Close the message view and return to the host list.")
		m.viewMessageContent = ""
		m.appState.CurrentView = state.ViewHostList
	case state.ViewHostList:
		m.modelHostList, cmd = m.modelHostList.Update(msg)
	case state.ViewGroupList:
		m.modelGroupList, cmd = m.modelGroupList.Update(msg)
	case state.ViewEditItem:
		m.modelHostEdit, cmd = m.modelHostEdit.Update(msg)
	}

	return m, cmd
}

func (m *Model) handleNonInputEvent(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	//exhaustive:ignore // Other views will receive the message unconditionally below.
	if m.appState.CurrentView == state.ViewEditItem {
		m.modelHostEdit, cmd = m.modelHostEdit.Update(msg)
		cmds = append(cmds, cmd)
	}

	// Why does the app unconditionally forwards messages to these 2 components?
	// At first, because this is an example of a bad design. Other arguments are:
	// * Both components need to track window size messages, so when we switch between them, they already have the correct size.
	// * GroupSelect message comes from groupList component and updates hosts hostList component in the background.
	// * The same is true for HostCreate and HostUpdate messages which comes from hostEdit.
	// * HostSSHConfigLoadComplete message comes from external process and updates hostList item in the background.
	m.modelHostList, cmd = m.modelHostList.Update(msg)
	cmds = append(cmds, cmd)
	m.modelGroupList, cmd = m.modelGroupList.Update(msg)
	cmds = append(cmds, cmd)

	return tea.Batch(cmds...)
}
