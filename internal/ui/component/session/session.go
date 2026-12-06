package session

import (
	"fmt"
	"io"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/grafviktor/termview"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/ui/message"
	"github.com/grafviktor/goto/internal/utils"
)

// Only used in `New`. Need to find a way to calculate this dynamically, as it may change.
const (
	statusHeight                = 2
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
	styles                      styles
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
		termview.WithInitialHeight(initialHeight-statusHeight),
	)
	if err != nil {
		return Model{}, err
	}

	m := Model{
		term:                        term.Focus(),
		command:                     commandAndArgs[0],
		stdErr:                      stdErr,
		styles:                      defaultStyles(),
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
		msg.Height -= lipgloss.Height(m.statusView())
		m.logger.Debug("[UI] Set session window size: %d %d", msg.Width, msg.Height)
		updated, cmd := m.term.Update(msg)
		m.term = updated
		return m, cmd
	case tea.MouseMsg:
		return m.handleMouseMsg(msg)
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

func (m *Model) handleMouseMsg(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Mouse().Y > m.term.Height() {
		// Skip mouse events in the status area.
		return m, nil
	}

	updated, cmd := m.term.Update(msg)
	m.term = updated
	return m, cmd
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

func (m *Model) View() tea.View {
	termView := m.term.View()
	statusView := m.statusView()
	joinedView := lipgloss.JoinVertical(lipgloss.Top, termView, statusView)
	v := tea.NewView(joinedView)
	v.Cursor = m.term.Cursor()
	return v
}

func (m *Model) statusView() string {
	// To calculate style paddings from both sides we use m.styles.footer.GetHorizontalFrameSize().
	availableWidth := m.term.Width() - m.styles.footer.GetHorizontalFrameSize()
	gapSize := availableWidth - lipgloss.Width(m.statusLineText) - lipgloss.Width(m.currentNotificationAreaText)
	gapSize = max(gapSize, 1)
	gap := strings.Repeat(" ", gapSize)
	status := lipgloss.JoinHorizontal(lipgloss.Top, m.statusLineText, gap, m.currentNotificationAreaText)
	return m.styles.footer.Render(status)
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

func (m *Model) SetStatus(status string) {
	m.statusLineText = status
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
