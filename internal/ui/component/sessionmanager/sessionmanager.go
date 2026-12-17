// Package sessionmanager owns the list of embedded SSH sessions and renders the selected one.
package sessionmanager

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/grafviktor/termview"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/ui/component/session"
	"github.com/grafviktor/goto/internal/ui/keybindings"
	"github.com/grafviktor/goto/internal/ui/message"
)

type iLogger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
}

const (
	// noticeDisplayTime is how long a notice replaces the default text.
	noticeDisplayTime = 2 * time.Second
)

// defaultNotificationAreaText builds the status line hint shown when there is no active notice.
func defaultNotificationAreaText(kb *keybindings.Keybindings) string {
	return fmt.Sprintf("%s sidebar • %s/%s tabs", kb.SessionToggleSidebar, kb.SessionPreviousTab, kb.SessionNextTab)
}

// clearNoticeMsg tells that the time of a notice is over.
type clearNoticeMsg struct{}

// ellipsis marks text which was shortened.
const ellipsis = "…"

// Model keeps the list of embedded SSH sessions in the order in which they were started.
// Only the selected session is focused and receives the input.
type Model struct {
	sessions      []*session.Model
	selected      int
	awaitingClose map[int]bool
	width         int
	height        int
	// notice is shown on the right side of the status line. It is shared by all sessions.
	notice        string
	defaultNotice string
	appState      *state.State
	keybindings   *keybindings.Keybindings
	styles        styles
	logger        iLogger
}

func New(appState *state.State, log iLogger) *Model {
	kb := keybindings.Get()
	defaultNotice := defaultNotificationAreaText(kb)
	return &Model{
		awaitingClose: make(map[int]bool),
		appState:      appState,
		logger:        log,
		styles:        defaultStyles(),
		notice:        defaultNotice,
		defaultNotice: defaultNotice,
		keybindings:   kb,
	}
}

// Init does nothing, because a session is initialised when it is added.
func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// The top row and the status line take some lines, sessions get the rest.
		topRowHeight := m.topRowHeight()
		statusLineHeight := m.statusLineHeight()
		msg.Height -= topRowHeight + statusLineHeight

		return m, m.updateSessions(msg)
	case termview.ClosedMsg:
		return m, m.handleSessionClosed(msg)
	case termview.TextSelectedMsg:
		return m, m.handleTextSelected(msg)
	case clearNoticeMsg:
		m.notice = m.defaultNotice
		return m, nil
	case tea.MouseMsg:
		return m, m.handleMouseMsg(msg)
	case tea.KeyMsg:
		return m, m.handleKeyboardEvent(msg)
	default:
		return m, m.updateSessions(msg)
	}
}

// handleMouseMsg selects a session when a title in the top row is clicked, and forwards mouse events
// between the top row and the status line to the selected session. The events on the top row and on the status
// line are never sent to a session.
func (m *Model) handleMouseMsg(msg tea.MouseMsg) tea.Cmd {
	selected := m.Selected()
	if selected == nil {
		return nil
	}

	topRowHeight := m.topRowHeight()
	if msg.Mouse().Y < topRowHeight {
		// Do not send clicks on the top row to the remote machine.
		m.handleTopRowClick(msg)
		return nil
	}

	statusLineHeight := m.statusLineHeight()
	statusLineTop := m.height - statusLineHeight
	if msg.Mouse().Y >= statusLineTop {
		// Do not send events on the status line to the remote machine.
		return nil
	}

	// The session does not know about the top row, so its Y coordinate starts below it.
	_, cmd := selected.Update(shiftMouseY(msg, -topRowHeight))

	return cmd
}

func (m *Model) handleTopRowClick(msg tea.MouseMsg) {
	if !m.appState.MouseEnabled {
		return
	}

	click, isClick := msg.(tea.MouseClickMsg)
	if isClick && click.Button == tea.MouseLeft {
		m.selectTabAt(click.X)
	}
}

// handleKeyboardEvent handles the switch keys in the manager and forwards all other keys to the selected session.
func (m *Model) handleKeyboardEvent(msg tea.KeyMsg) tea.Cmd {
	selected := m.Selected()
	if selected == nil {
		return nil
	}

	// The switch keys belong to the manager. Never write them to the remote terminal.
	if keyPress, isPress := msg.(tea.KeyPressMsg); isPress {
		if m.awaitingClose[selected.ID()] {
			delete(m.awaitingClose, selected.ID())
			processType := selected.ProcessType()
			m.removeSession(m.selected)
			return message.TeaCmd(message.RunProcessSuccess{
				ProcessType: processType,
			})
		}

		switch keyPress.Keystroke() {
		case m.keybindings.SessionNextTab:
			// Move forward by one. After the last session, focus the first one.
			nextIndex := m.selected + 1
			if nextIndex == len(m.sessions) {
				nextIndex = 0
			}
			m.selectSession(nextIndex)
			return nil
		case m.keybindings.SessionPreviousTab:
			// Move back by one. Before the first session, focus the last one.
			previousIndex := m.selected - 1
			if previousIndex < 0 {
				previousIndex = len(m.sessions) - 1
			}
			m.selectSession(previousIndex)
			return nil
		}
	}

	_, cmd := selected.Update(msg)

	return cmd
}

// shiftMouseY returns the mouse message of the same type, with the Y coordinate moved by dy.
func shiftMouseY(msg tea.MouseMsg, dy int) tea.MouseMsg {
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		msg.Y += dy
		return msg
	case tea.MouseReleaseMsg:
		msg.Y += dy
		return msg
	case tea.MouseWheelMsg:
		msg.Y += dy
		return msg
	case tea.MouseMotionMsg:
		msg.Y += dy
		return msg
	}

	return msg
}

// updateSessions sends a message to all sessions. Sessions receive non-input messages in the background
// as well. For instance, they need the window size and the message which tells that the process has ended.
func (m *Model) updateSessions(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for _, session := range m.sessions {
		_, cmd := session.Update(msg)
		cmds = append(cmds, cmd)
	}

	return tea.Batch(cmds...)
}

func (m *Model) View() tea.View {
	selected := m.Selected()
	if selected == nil {
		return tea.NewView("")
	}

	topRow := m.topRowView()
	sessionView := selected.View()
	statusLine := m.statusLineView()
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Top, topRow, sessionView.Content, statusLine))
	if sessionView.Cursor != nil {
		// The session does not know about the top row, so move the cursor down.
		v.Cursor = sessionView.Cursor
		v.Cursor.Y += lipgloss.Height(topRow)
	}

	return v
}

// topRowView renders the row above the session. It shows the title of each session, the selected one is highlighted.
// The row is always one line of the window width. Titles are shortened when they do not fit, and if there
// are too many sessions, the tabs on the right are cut off.
func (m *Model) topRowView() string {
	titles := m.tabViews()
	row := strings.Join(titles, "")
	// There is no room even for empty tabs. Cut the row, otherwise it wraps and breaks the layout.
	row = lipgloss.NewStyle().MaxWidth(max(m.width, 0)).Render(row)
	gapWidth := max(m.width-lipgloss.Width(row), 0)
	gap := m.styles.topRow.UnsetPadding().Render(strings.Repeat(" ", gapWidth))

	return row + gap
}

// tabViews renders a tab for each session. Each tab gets an equal part of the row, a longer title is shortened.
// The top row and the hit test of a click use it, so they always have the same layout.
func (m *Model) tabViews() []string {
	if len(m.sessions) == 0 {
		return nil
	}

	// Both title styles have the same horizontal padding.
	frameSize := m.styles.title.GetHorizontalFrameSize()
	maxTitleWidth := max(m.width/len(m.sessions)-frameSize, 0)

	var tabs []string
	for i, session := range m.sessions {
		style := m.styles.title
		if i == m.selected {
			style = m.styles.selectedTitle
		}
		title := ansi.Truncate(session.Title(), maxTitleWidth, ellipsis)
		tabs = append(tabs, style.Render(title))
	}

	return tabs
}

// selectTabAt selects the session whose tab is rendered at the column x of the top row.
// Nothing changes if there is no tab at that column, for instance in the empty area of the row.
func (m *Model) selectTabAt(x int) {
	if x >= m.width {
		return
	}

	tabStart := 0
	for i, tab := range m.tabViews() {
		tabEnd := tabStart + lipgloss.Width(tab)
		if x >= tabStart && x < tabEnd {
			m.selectSession(i)
			return
		}
		tabStart = tabEnd
	}
}

// statusLineView renders the status line under the session. It shows the status text of the selected
// session on the left and the notification area on the right.
func (m *Model) statusLineView() string {
	var statusText string
	selected := m.Selected()
	if selected != nil {
		statusText = selected.Status()
	}

	notice := m.notice
	if m.IsSelectedAwaitingClose() &&
		// Without this check, on closed session copy to clipboard notification will not be shown.
		m.notice == m.defaultNotice {
		notice = m.styles.notice.Render("Press any key to close")
	}

	// To calculate style paddings from both sides we use m.styles.footer.GetHorizontalFrameSize().
	availableWidth := m.width - m.styles.footer.GetHorizontalFrameSize()
	gapSize := availableWidth - lipgloss.Width(statusText) - lipgloss.Width(notice)
	gapSize = max(gapSize, 1)
	gap := strings.Repeat(" ", gapSize)
	status := lipgloss.JoinHorizontal(lipgloss.Top, statusText, gap, notice)
	if availableWidth > 0 && lipgloss.Width(status) > availableWidth {
		status = ansi.Truncate(status, availableWidth, " "+ellipsis)
	}

	return m.styles.footer.Render(status)
}

// statusLineHeight is the text line and the border above it.
func (m *Model) statusLineHeight() int {
	return lipgloss.Height(m.statusLineView())
}

// topRowHeight is one text line.
func (m *Model) topRowHeight() int {
	return lipgloss.Height(m.topRowView())
}

// AddSession creates a session, adds it to the end of the list, selects and focuses it.
// The sessions which are already in the list keep running in the background.
func (m *Model) AddSession(
	width, height int,
	processType constant.ProcessType,
	title string,
	commandAndArgs ...string,
) tea.Cmd {
	m.width = width
	m.height = height
	topRowHeight := m.topRowHeight()
	statusLineHeight := m.statusLineHeight()
	height -= topRowHeight + statusLineHeight
	newSession, err := session.New(width, height, processType, m.logger, commandAndArgs...)
	if err != nil {
		m.logger.Info("[EXEC] Cannot open the embedded terminal: %v", err)
		return message.TeaCmd(message.RunProcessErrorOccurred{
			ProcessType: processType,
			StdOut:      "",
			StdErr:      err.Error(),
		})
	}

	newSession.SetTitle(title)
	m.Blur()
	m.sessions = append(m.sessions, &newSession)
	m.selected = len(m.sessions) - 1
	m.Focus()
	m.logger.Info("[EXEC] Open the embedded SSH session.")

	return newSession.Init()
}

// selectSession selects the session by its index and focuses it. All other sessions are blurred.
func (m *Model) selectSession(index int) {
	m.Blur()
	m.selected = index
	m.Focus()
}

// handleTextSelected copies the selected text to the clipboard and shows a notice with the number of lines
// instead of the default text. The notice stays until its timer ends, whichever session is selected in the meantime.
func (m *Model) handleTextSelected(msg termview.TextSelectedMsg) tea.Cmd {
	index := slices.IndexFunc(m.sessions, func(s *session.Model) bool {
		return s.ID() == msg.ID
	})
	if index < 0 {
		// The session has already been removed.
		return nil
	}

	lines := strings.Split(msg.Text, "\n")
	notice := fmt.Sprintf("%d line(s) copied to clipboard", len(lines))
	m.notice = m.styles.notice.Render(notice)

	return tea.Batch(
		tea.SetClipboard(msg.Text),
		tea.Tick(noticeDisplayTime, func(time.Time) tea.Msg {
			return clearNoticeMsg{}
		}),
	)
}

// handleSessionClosed removes the session which has ended and returns the message with the outcome.
// If the closed session was selected, the previous one is selected, or the first one if there is no previous.
func (m *Model) handleSessionClosed(msg termview.ClosedMsg) tea.Cmd {
	index := slices.IndexFunc(m.sessions, func(s *session.Model) bool {
		return s.ID() == msg.ID
	})
	if index < 0 {
		// The session has already been removed.
		return nil
	}

	closed := m.sessions[index]
	isCopyID := closed.ProcessType() == constant.ProcessTypeSSHCopyID
	isConnectError := closed.ProcessType() == constant.ProcessTypeSSHConnect &&
		(msg.ProcessError != nil || msg.ProcessExitCode != 0)
	if isCopyID || isConnectError {
		m.awaitingClose[closed.ID()] = true
		return nil
	}

	_, cmd := closed.Update(msg)
	m.removeSession(index)

	return cmd
}

// removeSession closes and removes the session at index, then updates the selected index.
func (m *Model) removeSession(index int) {
	closed := m.sessions[index]
	closed.Close()
	m.sessions = slices.Delete(m.sessions, index, index+1)

	switch {
	case index == m.selected:
		// The selected session ended. Select the previous one, or the new first one if there is no previous.
		m.selected = max(index-1, 0)
		m.Focus()
	case index < m.selected:
		// A background session before the selected one ended. The sessions after it moved one position
		// to the left, so move the index to keep the same session selected.
		m.selected--
	}
	// A background session after the selected one ended. The index of the selected session does not change.
}

// IsSelectedAwaitingClose reports whether the currently selected session has finished and is waiting for a key press.
func (m *Model) IsSelectedAwaitingClose() bool {
	selected := m.Selected()
	if selected == nil {
		return false
	}

	return m.awaitingClose[selected.ID()]
}

// Selected returns the selected session, or nil if there are no sessions.
func (m *Model) Selected() *session.Model {
	if m.selected < 0 || m.selected >= len(m.sessions) {
		return nil
	}

	return m.sessions[m.selected]
}

// HasSessions reports whether the list contains at least one session.
func (m *Model) HasSessions() bool {
	return len(m.sessions) > 0
}

// Focus lets the selected session receive keyboard input.
func (m *Model) Focus() {
	selected := m.Selected()
	if selected != nil {
		selected.Focus()
	}
}

// Blur stops the selected session from receiving keyboard input.
func (m *Model) Blur() {
	selected := m.Selected()
	if selected != nil {
		selected.Blur()
	}
}

// CloseAll stops all sessions and empties the list. It is safe to call it several times.
func (m *Model) CloseAll() {
	for _, session := range m.sessions {
		session.Close()
	}

	m.sessions = nil
	m.selected = 0
	clear(m.awaitingClose)
}
