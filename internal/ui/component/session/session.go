package session

import (
	"fmt"
	"io"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/grafviktor/termview"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/ui/message"
	"github.com/grafviktor/goto/internal/utils"
)

const (
	messageDisplayTime          = 2 * time.Second
	defaultNotificationAreaText = "ctrl+b sidebar"
)

type clearStatusMsg struct{}

type iLogger interface {
	Debug(format string, args ...any)
	// TODO: get rid of unused methods in logger
	// Info(format string, args ...any)
	// Error(format string, args ...any)
}

type Model struct {
	term                        termview.Model
	command                     string
	stdErr                      io.Writer
	title                       string
	statusLineText              string
	defaultNotificationAreaText string
	currentNotificationAreaText string
	logger                      iLogger
}

func New(initialWidth, initialHeight int, log iLogger, commandAndArgs ...string) (Model, error) {
	stdErr := &utils.ProcessBufferWriter{}
	term, err := termview.New(
		termview.WithCommand(commandAndArgs[0], commandAndArgs[1:]...),
		termview.WithStdErr(stdErr),
		termview.WithInitialWidth(initialWidth),
		termview.WithInitialHeight(initialHeight),
	)
	if err != nil {
		return Model{}, err
	}

	m := Model{
		term:                        term.Focus(),
		command:                     commandAndArgs[0],
		stdErr:                      stdErr,
		defaultNotificationAreaText: defaultNotificationAreaText,
		currentNotificationAreaText: defaultNotificationAreaText,
		logger:                      log,
	}

	return m, nil
}

func (m *Model) Init() tea.Cmd {
	return m.term.Init()
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case termview.ClosedMsg:
		// A previous session can still report that it exited after the user switches hosts.
		if msg.ID != m.term.ID() {
			return m, nil
		}
		cmd := m.handleSessionClose(msg)
		return m, cmd
	case tea.WindowSizeMsg:
		m.logger.Debug("[UI] Set session window size: %d %d", msg.Width, msg.Height)
		updated, cmd := m.term.Update(msg)
		m.term = updated
		return m, cmd
	case termview.TextSelectedMsg:
		return m.handleTextSelectedMsg(msg)
	case clearStatusMsg:
		m.currentNotificationAreaText = m.defaultNotificationAreaText
		return m, nil
	default:
		updated, cmd := m.term.Update(msg)
		m.term = updated
		return m, cmd
	}
}

func (m *Model) handleTextSelectedMsg(msg termview.TextSelectedMsg) (tea.Model, tea.Cmd) {
	if msg.ID != m.term.ID() {
		return m, nil
	}

	lines := strings.Split(msg.Text, "\n")
	m.currentNotificationAreaText = fmt.Sprintf("%d line(s) copied to clipboard", len(lines))
	return m, tea.Batch(
		tea.SetClipboard(msg.Text),
		tea.Tick(messageDisplayTime, func(time.Time) tea.Msg {
			return clearStatusMsg{}
		}),
	)
}

func (m *Model) handleSessionClose(msg termview.ClosedMsg) tea.Cmd {
	if msg.ProcessError == nil && msg.ProcessExitCode == 0 {
		return message.TeaCmd(message.RunProcessSuccess{
			ProcessType: constant.ProcessTypeSSHConnect,
			StdOut:      "",
			StdErr:      "",
		})
	}

	var errorMessage string
	// First, check if there is any output in the standard error buffer.
	if readableErrOutput, ok := m.stdErr.(*utils.ProcessBufferWriter); ok {
		errorMessage = strings.TrimSpace(string(readableErrOutput.Output))
	}

	// On Windows msg.ProcessError is nil, so it won't work. Consider displaying the terminal.
	if utils.StringEmpty(&errorMessage) && msg.ProcessError != nil {
		errorMessage = msg.ProcessError.Error()
	}

	// Use exit code as error message if nothing else is available.
	if utils.StringEmpty(&errorMessage) {
		errorMessage = fmt.Sprintf("Process %q exited with code %d", m.command, msg.ProcessExitCode)
	}

	return message.TeaCmd(message.RunProcessErrorOccurred{
		ProcessType: constant.ProcessTypeSSHConnect,
		StdOut:      "",
		StdErr:      errorMessage,
	})
}

// View renders the terminal only. The session manager draws everything around it.
func (m *Model) View() tea.View {
	v := tea.NewView(m.term.View())
	v.Cursor = m.term.Cursor()
	return v
}

// SetTitle sets the title of the remote machine. The session manager shows it in the top row.
func (m *Model) SetTitle(title string) {
	m.title = title
}

// ID returns the identity of the embedded terminal. The terminal-closed message carries the same identity.
func (m *Model) ID() int {
	return m.term.ID()
}

// Title returns the title of the remote machine.
func (m *Model) Title() string {
	return m.title
}

// SetStatus sets the status text of the remote machine. The session manager shows it in the status line.
func (m *Model) SetStatus(status string) {
	m.statusLineText = status
}

// Status returns the status text of the remote machine.
func (m *Model) Status() string {
	return m.statusLineText
}

// Focus lets the embedded terminal receive keyboard input.
func (m *Model) Focus() {
	m.term = m.term.Focus()
}

// Blur stops the embedded terminal from receiving keyboard input.
func (m *Model) Blur() {
	m.term = m.term.Blur()
}

// Close stops the embedded terminal process.
func (m *Model) Close() {
	m.term.Close()
}

// Closed reports whether the embedded terminal process has stopped.
func (m *Model) Closed() bool {
	return m.term.Closed()
}
