package session

import (
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/grafviktor/termview"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/ui/message"
	"github.com/grafviktor/goto/internal/utils"
)

type iLogger interface {
	Debug(format string, args ...any)
	// TODO: get rid of unused methods in logger
	// Info(format string, args ...any)
	// Error(format string, args ...any)
}

type Model struct {
	term           termview.Model
	command        string
	processType    constant.ProcessType
	stdErr         io.Writer
	title          string
	statusLineText string
	logger         iLogger
}

func New(initialWidth, initialHeight int, processType constant.ProcessType, log iLogger, commandAndArgs ...string) (Model, error) {
	var (
		term   termview.Model
		stdErr io.Writer
		err    error
	)

	if processType == constant.ProcessTypeSSHCopyID {
		term, err = newSSHCopyIDTermView(initialWidth, initialHeight, commandAndArgs...)
	} else {
		stdErr = &utils.ProcessBufferWriter{}
		term, err = newSSHSessionTermView(initialWidth, initialHeight, stdErr, commandAndArgs...)
	}
	if err != nil {
		return Model{}, err
	}

	m := Model{
		term:        term.Focus(),
		command:     commandAndArgs[0],
		processType: processType,
		stdErr:      stdErr,
		logger:      log,
	}

	return m, nil
}

func newSSHSessionTermView(initialWidth, initialHeight int, stdErr io.Writer, commandAndArgs ...string) (termview.Model, error) {
	return termview.New(
		termview.WithCommand(commandAndArgs[0], commandAndArgs[1:]...),
		termview.WithStdErr(stdErr),
		termview.WithInitialWidth(initialWidth),
		termview.WithInitialHeight(initialHeight),
	)
}

// newSSHCopyIDTermView creates a termview for ssh-copy-id without redirecting stderr,
// because ssh-copy-id prints its output to stderr and it must remain visible on the terminal screen.
func newSSHCopyIDTermView(initialWidth, initialHeight int, commandAndArgs ...string) (termview.Model, error) {
	return termview.New(
		termview.WithCommand(commandAndArgs[0], commandAndArgs[1:]...),
		termview.WithInitialWidth(initialWidth),
		termview.WithInitialHeight(initialHeight),
	)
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
	default:
		updated, cmd := m.term.Update(msg)
		m.term = updated
		return m, cmd
	}
}

func (m *Model) handleSessionClose(msg termview.ClosedMsg) tea.Cmd {
	if msg.ProcessError == nil && msg.ProcessExitCode == 0 {
		return message.TeaCmd(message.RunProcessSuccess{
			ProcessType: m.processType,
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
		ProcessType: m.processType,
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

// PID returns the process ID of the local SSH client which runs in the embedded terminal.
func (m *Model) PID() int {
	return m.term.PID()
}

// Title returns the title of the remote machine.
func (m *Model) Title() string {
	return m.title
}

// ProcessType returns the type of process running in the session.
func (m *Model) ProcessType() constant.ProcessType {
	return m.processType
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
