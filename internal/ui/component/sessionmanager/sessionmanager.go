// Package sessionmanager owns the list of embedded SSH sessions and renders the selected one.
package sessionmanager

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/ui/component/session"
	"github.com/grafviktor/goto/internal/ui/message"
)

type iLogger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
}

// Model keeps the list of embedded SSH sessions. In the first milestone, the list holds one session at most.
type Model struct {
	sessions []*session.Model
	selected int
	width    int
	styles   styles
	logger   iLogger
}

func New(log iLogger) *Model {
	return &Model{
		logger: log,
		styles: defaultStyles(),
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
		// The top row takes some lines, sessions get the rest.
		msg.Height -= m.topRowHeight()

		return m, m.updateSessions(msg)
	case tea.MouseMsg:
		selected := m.Selected()
		if selected == nil {
			return m, nil
		}

		topRowHeight := m.topRowHeight()
		if msg.Mouse().Y < topRowHeight {
			// Do not send clicks on the top row to the remote machine.
			return m, nil
		}

		// The session does not know about the top row, so its Y coordinate starts below it.
		_, cmd := selected.Update(shiftMouseY(msg, -topRowHeight))
		return m, cmd
	case tea.KeyMsg:
		selected := m.Selected()
		if selected == nil {
			return m, nil
		}

		_, cmd := selected.Update(msg)
		return m, cmd
	default:
		return m, m.updateSessions(msg)
	}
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

	topRow := m.topRowView(selected.Title())
	sessionView := selected.View()
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Top, topRow, sessionView.Content))
	if sessionView.Cursor != nil {
		// The session does not know about the top row, so move the cursor down.
		v.Cursor = sessionView.Cursor
		v.Cursor.Y += lipgloss.Height(topRow)
	}

	return v
}

// topRowView renders the row above the session. Add more items here when more sessions are supported.
func (m *Model) topRowView(title string) string {
	availableWidth := m.width - m.styles.topRow.GetHorizontalFrameSize()
	// Truncate the title, otherwise a long title wraps and breaks the layout.
	title = lipgloss.NewStyle().MaxWidth(max(availableWidth, 0)).Render(title)

	return m.styles.topRow.Width(m.width).Render(title)
}

// topRowHeight is one text line.
func (m *Model) topRowHeight() int {
	return lipgloss.Height(m.topRowView(""))
}

// AddSession creates a session, adds it to the list and selects it. A session which is already
// in the list is closed first, because only one session is supported for now.
func (m *Model) AddSession(width, height int, title, status string, commandAndArgs ...string) tea.Cmd {
	m.CloseAll()

	m.width = width
	height -= m.topRowHeight()
	newSession, err := session.New(width, height, m.logger, commandAndArgs...)
	if err != nil {
		m.logger.Info("[EXEC] Cannot open the embedded terminal: %v", err)
		return message.TeaCmd(message.RunProcessErrorOccurred{
			ProcessType: constant.ProcessTypeSSHConnect,
			StdOut:      "",
			StdErr:      err.Error(),
		})
	}

	newSession.SetTitle(title)
	newSession.SetStatus(status)
	m.sessions = append(m.sessions, &newSession)
	m.selected = len(m.sessions) - 1
	m.logger.Info("[EXEC] Open the embedded SSH session.")

	return newSession.Init()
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
}
