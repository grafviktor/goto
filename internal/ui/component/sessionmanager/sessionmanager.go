// Package sessionmanager owns the list of embedded SSH sessions and renders the selected one.
package sessionmanager

import (
	tea "charm.land/bubbletea/v2"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/ui/component/sshsession"
	"github.com/grafviktor/goto/internal/ui/message"
)

type iLogger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
}

// Model keeps the list of embedded SSH sessions. In the first milestone, the list holds one session at most.
type Model struct {
	sessions []*sshsession.Model
	selected int
	logger   iLogger
}

func New(log iLogger) *Model {
	return &Model{logger: log}
}

// Init does nothing, because a session is initialised when it is added.
func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyMsg, tea.MouseMsg:
		selected := m.Selected()
		if selected == nil {
			return m, nil
		}

		_, cmd := selected.Update(msg)
		return m, cmd
	default:
		// Sessions receive non-input messages in the background as well. For instance,
		// they need the window size and the message which tells that the process has ended.
		var cmds []tea.Cmd
		for _, session := range m.sessions {
			_, cmd := session.Update(msg)
			cmds = append(cmds, cmd)
		}

		return m, tea.Batch(cmds...)
	}
}

func (m *Model) View() tea.View {
	selected := m.Selected()
	if selected == nil {
		return tea.NewView("")
	}

	return selected.View()
}

// AddSession creates a session, adds it to the list and selects it. A session which is already
// in the list is closed first, because only one session is supported for now.
func (m *Model) AddSession(width, height int, status string, commandAndArgs ...string) tea.Cmd {
	m.CloseAll()

	session, err := sshsession.New(width, height, m.logger, commandAndArgs...)
	if err != nil {
		m.logger.Info("[EXEC] Cannot open the embedded terminal: %v", err)
		return message.TeaCmd(message.RunProcessErrorOccurred{
			ProcessType: constant.ProcessTypeSSHConnect,
			StdOut:      "",
			StdErr:      err.Error(),
		})
	}

	session.SetStatus(status)
	m.sessions = append(m.sessions, &session)
	m.selected = len(m.sessions) - 1
	m.logger.Info("[EXEC] Open the embedded SSH session.")

	return session.Init()
}

// Selected returns the selected session, or nil if there are no sessions.
func (m *Model) Selected() *sshsession.Model {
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
