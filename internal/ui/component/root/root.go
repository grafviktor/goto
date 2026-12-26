// Package root contains parent UI component.
package root

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/model/sshconfig"
	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/storage"
	"github.com/grafviktor/goto/internal/ui/component/sessionmanager"
	"github.com/grafviktor/goto/internal/ui/component/sidebar"
	"github.com/grafviktor/goto/internal/ui/component/splitview"
	"github.com/grafviktor/goto/internal/ui/keybindings"
	"github.com/grafviktor/goto/internal/ui/message"
	"github.com/grafviktor/goto/internal/utils"
)

type iLogger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
	Warn(format string, args ...any)
	Error(format string, args ...any)
}

// The command builders are variables so unit tests can replace real ssh commands
// with a helper process. Production code uses the host methods.
var (
	buildSSHConnectCommand = func(msg message.RunProcessSSHConnect) string {
		return msg.Host.CmdSSHConnect()
	}
	buildSSHLoadConfigCommand = func(msg message.RunProcessSSHLoadConfig) string {
		return msg.Host.CmdSSHConfig()
	}
	buildSSHCopyIDCommand = func(msg message.RunProcessSSHCopyID) string {
		return msg.Host.CmdSSHCopyID()
	}
)

// layout defines which components are shown on the screen.
type layout int

const (
	// layoutSidebar - the sidebar is shown in full screen. It is the default layout.
	layoutSidebar layout = iota
	// layoutSession - the embedded SSH session is shown in full screen.
	layoutSession
	// layoutSplit - the sidebar and the embedded SSH session are shown side by side.
	layoutSplit
)

// New - creates the root UI model. The root model owns the sidebar and
// forwards all messages to it.
func New(
	ctx context.Context,
	storage storage.HostStorage,
	appState *state.State,
	log iLogger,
) Model {
	sidebarModel := sidebar.New(ctx, storage, appState, log)

	return Model{
		sidebar:     &sidebarModel,
		sessions:    sessionmanager.New(appState, log),
		appState:    appState,
		logger:      log,
		keybindings: keybindings.Get(),
	}
}

// Model is the root UI model. It wraps the sidebar, which contains the host list,
// the group list, the host edit form and the message view.
type Model struct {
	sidebar     *sidebar.Model
	appState    *state.State
	logger      iLogger
	viewport    viewport.Model
	ready       bool
	layout      layout
	sessions    *sessionmanager.Model
	splitView   *splitview.Model
	keybindings *keybindings.Keybindings
	exitErr     error
}

func (m *Model) Init() tea.Cmd {
	return m.sidebar.Init()
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// The root model is the only owner of the real terminal size. Children receive
		// their own size via messages and must not write it to the app state.
		m.logger.Debug("[UI] Set root component size: %d %d", msg.Width, msg.Height)
		m.appState.Width = msg.Width
		m.appState.Height = msg.Height
		m.updateViewPort(msg.Width, msg.Height)
	case message.RunProcessSSHConnect:
		m.logger.Debug("[UI] Connect to focused SSH host")
		m.logger.Debug("[EXEC] Build ssh connect command for hostname: %v, title: %v",
			msg.Host.Address, msg.Host.Title)

		if m.appState.EmbeddedTerminalEnabled {
			m.logger.Debug("[EXEC] Use embedded terminal for SSH connection")
			return m, m.dispatchProcessSSHConnectWithEmbeddedTerminal(msg)
		}

		m.logger.Debug("[EXEC] Use OS terminal for SSH connection")
		return m, m.dispatchProcessSSHConnectWithOsTerminal(msg)
	case message.RunProcessSSHLoadConfig:
		m.logger.Debug("[UI] Load SSH config for focused host id: %d, title: %q", msg.Host.ID, msg.Host.Title)
		return m, m.dispatchProcessSSHLoadConfig(msg)
	case message.RunProcessSSHCopyID:
		m.logger.Debug("[UI] Copy SSH config to host id: %d, title: %q", msg.Host.ID, msg.Host.Title)

		if m.appState.EmbeddedTerminalEnabled {
			m.logger.Debug("[EXEC] Use embedded terminal for SSH copy ID")
			return m, m.dispatchProcessSSHCopyIDWithEmbeddedTerminal(msg)
		}

		m.logger.Debug("[EXEC] Use OS terminal for SSH copy ID")
		return m, m.dispatchProcessSSHCopyID(msg)
	case message.RunProcessSuccess:
		m.logger.Debug("[UI] Handle process success message. Process: %v", msg.ProcessType)
		return m, m.handleProcessSuccess(msg)
	case message.RunProcessErrorOccurred:
		m.logger.Debug("[UI] Handle process error message. Process: %v", msg.ProcessType)
		return m, m.handleProcessError(msg)
	case tea.KeyPressMsg, tea.MouseMsg, tea.PasteMsg:
		return m.handleInputEvent(msg)
	case message.ExitWithError:
		m.logger.Debug("[UI] Quit application with error")
		m.exitErr = msg.Err
		return m, tea.Quit
	}

	return m, m.handleNonInputEvent(msg)
}

func (m *Model) handleInputEvent(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.appState.EmbeddedTerminalEnabled {
		return m, m.handleEmbeddedTerminalInputEvent(msg)
	}

	return m, m.handleExternalTerminalInputEvent(msg)
}

func (m *Model) handleEmbeddedTerminalInputEvent(msg tea.Msg) tea.Cmd {
	isAwaitingClose := m.layout == layoutSession && m.sessions.IsSelectedAwaitingClose()
	if isAwaitingClose {
		_, cmd := m.sessions.Update(msg)
		return cmd
	}

	keyMsg, isKeyMsg := msg.(tea.KeyPressMsg)
	isToggleSidebarKey := isKeyMsg && keyMsg.Keystroke() == m.keybindings.SessionToggleSidebar
	hasSessions := m.sessions.HasSessions()

	if isToggleSidebarKey && hasSessions {
		if m.layout == layoutSplit {
			return m.closeSplit()
		}

		return m.openSplit()
	}

	// Only the visible component receives input events.
	if m.layout == layoutSession {
		// Do not log msg. The key is forwarded to the session unchanged.
		_, cmd := m.sessions.Update(msg)
		return cmd
	}

	// In the split layout, the sidebar consumes all input events until it is closed.
	if m.layout == layoutSplit {
		// The split view forwards input events to the sidebar only.
		_, cmd := m.splitView.Update(msg)
		return cmd
	}

	return m.handleExternalTerminalInputEvent(msg)
}

func (m *Model) handleExternalTerminalInputEvent(msg tea.Msg) tea.Cmd {
	// The sidebar returns itself as the updated model. Ignore it, because
	// the root model must stay the program's model.
	_, cmd := m.sidebar.Update(msg)

	return cmd
}

func (m *Model) handleNonInputEvent(msg tea.Msg) tea.Cmd {
	// The split view resizes the sidebar and the session and forwards other messages to both of them.
	if m.layout == layoutSplit {
		_, cmd := m.splitView.Update(msg)
		return cmd
	}

	var cmds []tea.Cmd

	_, cmd := m.sidebar.Update(msg)
	cmds = append(cmds, cmd)

	// The session receives non-input messages in the background as well. For instance,
	// it needs the window size and the message which tells that the process has ended.
	if m.sessions.HasSessions() {
		_, cmd = m.sessions.Update(msg)
		cmds = append(cmds, cmd)
	}

	return tea.Batch(cmds...)
}

// handleSessionEnd returns to the sidebar layout if there are no sessions left and
// resizes the sidebar to the full screen, so it can show the result. The session manager has already
// removed the finished session. If other sessions are running, or a new session failed to start, the layout stays.
func (m *Model) handleSessionEnd() tea.Cmd {
	if m.sessions.HasSessions() || m.layout == layoutSidebar {
		return nil
	}

	m.closeSession()

	_, resizeCmd := m.sidebar.Update(tea.WindowSizeMsg{
		Height: m.appState.Height,
		Width:  m.appState.Width,
	})

	return resizeCmd
}

func (m *Model) handleProcessSuccess(msg message.RunProcessSuccess) tea.Cmd {
	if msg.ProcessType == constant.ProcessTypeSSHLoadConfig {
		parsedSSHConfig := sshconfig.Parse(msg.StdOut)
		m.logger.Debug("[EXEC] Host SSH config loaded: %+v", *parsedSSHConfig)
		return message.TeaCmd(message.HostSSHConfigLoadComplete{
			HostID: m.appState.Selected,
			Config: *parsedSSHConfig,
		})
	}

	if msg.ProcessType == constant.ProcessTypeSSHCopyID {
		m.logger.Debug("[EXEC] Host SSH key copied. Details:\n%s\n%s", msg.StdOut, msg.StdErr)

		if m.appState.EmbeddedTerminalEnabled {
			return m.handleEmbeddedTerminalCopyIDSuccess()
		}

		return m.handleExternalTerminalCopyIDSuccess(msg)
	}

	if msg.ProcessType == constant.ProcessTypeSSHConnect {
		m.logger.Debug("[EXEC] SSH connect process finished. Details:\n%s\n%s", msg.StdOut, msg.StdErr)
		sessionEndCmd := m.handleSessionEnd()
		m.sidebar.ShowHostList()

		return sessionEndCmd
	}

	return nil
}

// handleEmbeddedTerminalCopyIDSuccess returns to split mode if other sessions remain, otherwise to the sidebar.
func (m *Model) handleEmbeddedTerminalCopyIDSuccess() tea.Cmd {
	if m.sessions.HasSessions() {
		m.sidebar.ShowHostList()

		return m.openSplit()
	}

	sessionEndCmd := m.handleSessionEnd()
	m.sidebar.ShowHostList()

	return sessionEndCmd
}

// handleExternalTerminalCopyIDSuccess shows the ssh-copy-id output in the message view.
func (m *Model) handleExternalTerminalCopyIDSuccess(msg message.RunProcessSuccess) tea.Cmd {
	sessionEndCmd := m.handleSessionEnd()
	content := msg.StdOut
	if strings.Contains(msg.StdErr, "ERROR") || strings.Contains(msg.StdErr, "WARNING") {
		content = msg.StdErr
	}

	m.sidebar.ShowMessage(content)

	return sessionEndCmd
}

func (m *Model) handleProcessError(msg message.RunProcessErrorOccurred) tea.Cmd {
	var errMsg string
	if !utils.StringEmpty(&msg.StdOut) {
		errMsg = fmt.Sprintf("%s\nDetails: %s", msg.StdErr, msg.StdOut)
	} else {
		errMsg = msg.StdErr
	}

	// Use Debug method to log the error, as the error was
	// already reported by run process module. Just duplicate here.
	m.logger.Debug("[EXEC] External process error. %v", errMsg)

	var sessionEndCmd tea.Cmd
	if msg.ProcessType == constant.ProcessTypeSSHConnect || msg.ProcessType == constant.ProcessTypeSSHCopyID {
		sessionEndCmd = m.handleSessionEnd()
	}

	m.sidebar.ShowMessage(errMsg)

	return sessionEndCmd
}

// openSplit shows the sidebar beside the session. The sidebar receives all input events until it is closed.
func (m *Model) openSplit() tea.Cmd {
	m.logger.Debug("[UI] Show the sidebar beside the SSH session")
	m.splitView = splitview.New(m.appState, m.sidebar, m.sessions)
	m.sessions.Blur()
	m.layout = layoutSplit

	return m.splitView.Init()
}

// closeSplit hides the sidebar and shows the session in full screen.
func (m *Model) closeSplit() tea.Cmd {
	m.logger.Debug("[UI] Hide the sidebar beside the SSH session")
	m.splitView = nil
	m.sessions.Focus()
	m.layout = layoutSession

	fullSize := tea.WindowSizeMsg{
		Height: m.appState.Height,
		Width:  m.appState.Width,
	}
	_, sidebarCmd := m.sidebar.Update(fullSize)
	_, sessionCmd := m.sessions.Update(fullSize)

	return tea.Batch(sidebarCmd, sessionCmd)
}

func (m *Model) View() tea.View {
	var content tea.View
	switch m.layout {
	case layoutSession:
		content = m.sessions.View()
	case layoutSplit:
		content = m.splitView.View()
	case layoutSidebar:
		content = m.sidebar.View()
	}

	// Wrap UI into the ViewPort
	m.viewport.SetContent(content.Content)
	viewPortContent := m.viewport.View()

	view := tea.NewView(viewPortContent)
	view.AltScreen = true
	view.Cursor = content.Cursor
	view.MouseMode = m.mouseMode()

	return view
}

func (m *Model) mouseMode() tea.MouseMode {
	if m.appState.MouseEnabled {
		// Do not use MouseModeCellMotion, as it's buggy. For instance,
		// If you press right mouse button, you will not be able to select
		// text in ssh session until you restart the app. According to
		// bubbletea, cell motion is better supported. See here:
		// https://github.com/charmbracelet/bubbletea/blob/a23da80847e6fc928febc62114f761403ac5d2f1/tea.go#L290-L297
		return tea.MouseModeCellMotion
	}

	if m.layout == layoutSession {
		return tea.MouseModeCellMotion
	}

	return tea.MouseModeNone
}

func (m *Model) updateViewPort(w, h int) tea.Model {
	if !m.ready {
		m.ready = true
		m.viewport = viewport.New(viewport.WithWidth(m.appState.Width), viewport.WithHeight(m.appState.Height))
	} else {
		m.viewport.SetWidth(w)
		m.viewport.SetHeight(h)
	}

	return m
}

func (m *Model) dispatchProcess(
	processType constant.ProcessType,
	process *exec.Cmd,
	inBackground,
	ignoreError bool,
) tea.Cmd {
	onProcessExitCallback := func(err error) tea.Msg {
		// We can only read StdOut or StdErr of a process which was built using `BuildProcessInterceptStdAll()`
		// function because it preserves process output in a temporary buffer.
		var processOutput string
		if readableStdOut, ok := process.Stdout.(*utils.ProcessBufferWriter); ok {
			processOutput = strings.TrimSpace(string(readableStdOut.Output))
		}

		var readableStdErr string
		if readableErrOutput, ok := process.Stderr.(*utils.ProcessBufferWriter); ok {
			readableStdErr = strings.TrimSpace(string(readableErrOutput.Output))
		}

		// This callback triggers when external process exits
		if err != nil {
			if utils.StringEmpty(&readableStdErr) {
				readableStdErr = err.Error()
			}

			// Sometimes we don't care when external process ends with an error.
			if ignoreError {
				m.logger.Info("[EXEC] Terminate process with reason %v. Error ignored.", readableStdErr)
				return nil
			}

			m.logger.Error("[EXEC] Terminate process with reason %v", readableStdErr)
			commandWhichFailed := strings.Join(process.Args, " ")
			// errorDetails contains command which was executed and the error text.
			errorDetails := fmt.Sprintf("Command: %s\nError:   %s", commandWhichFailed, readableStdErr)
			return message.RunProcessErrorOccurred{
				ProcessType: processType,
				StdOut:      processOutput,
				StdErr:      errorDetails,
			}
		}

		m.logger.Info("[EXEC] Terminate process gracefully: %q", process.String())

		return message.RunProcessSuccess{
			ProcessType: processType,
			StdOut:      processOutput,
			StdErr:      readableStdErr,
		}
	}

	if inBackground {
		// If process runs in background we have to read its output and store in msg.
		return func() tea.Msg {
			err := process.Run()

			return onProcessExitCallback(err)
		}
	}

	// tea.ExecProcess always runs in a foreground.
	// Return value is 'tea.Cmd' struct
	return tea.ExecProcess(process, onProcessExitCallback)
}

func (m *Model) dispatchProcessSSHConnectWithOsTerminal(msg message.RunProcessSSHConnect) tea.Cmd {
	process := utils.BuildProcessInterceptStdErr(buildSSHConnectCommand(msg))
	m.logger.Info("[EXEC] Run process: %q", process.String())

	return m.dispatchProcess(constant.ProcessTypeSSHConnect, process, false, false)
}

func (m *Model) dispatchProcessSSHLoadConfig(msg message.RunProcessSSHLoadConfig) tea.Cmd {
	m.logger.Debug("[EXEC] Read ssh configuration for host: '%+v'", msg.Host)
	process := utils.BuildProcessInterceptStdAll(buildSSHLoadConfigCommand(msg))
	m.logger.Info("[EXEC] Run process: %q", process.String())

	// Should run in non-blocking fashion for ssh load config
	return m.dispatchProcess(constant.ProcessTypeSSHLoadConfig, process, true, true)
}

func (m *Model) dispatchProcessSSHCopyID(msg message.RunProcessSSHCopyID) tea.Cmd {
	identityFile, hostname := msg.Host.SSHHostConfig.IdentityFile, msg.Host.SSHHostConfig.Hostname
	m.logger.Debug("[EXEC] Copy ssh-key '%s.pub' to host %q", identityFile, hostname)
	process := utils.BuildProcessInterceptStdAll(buildSSHCopyIDCommand(msg))
	m.logger.Info("[EXEC] Run process: %q", process.String())

	// Should run in non-blocking fashion for ssh copy id
	return m.dispatchProcess(constant.ProcessTypeSSHCopyID, process, false, false)
}

func (m *Model) dispatchProcessSSHCopyIDWithEmbeddedTerminal(msg message.RunProcessSSHCopyID) tea.Cmd {
	identityFile, hostname := msg.Host.SSHHostConfig.IdentityFile, msg.Host.SSHHostConfig.Hostname
	m.logger.Debug("[EXEC] Copy ssh-key '%s.pub' to host %q", identityFile, hostname)
	rawCommand := buildSSHCopyIDCommand(msg)

	return m.dispatchProcessWithEmbeddedTerminal(
		constant.ProcessTypeSSHCopyID,
		msg.Host.Group,
		hostname,
		msg.Host.Title,
		rawCommand,
	)
}

func (m *Model) dispatchProcessSSHConnectWithEmbeddedTerminal(msg message.RunProcessSSHConnect) tea.Cmd {
	rawCommand := buildSSHConnectCommand(msg)

	return m.dispatchProcessWithEmbeddedTerminal(
		constant.ProcessTypeSSHConnect,
		msg.Host.Group,
		msg.Host.SSHHostConfig.Hostname,
		msg.Host.Title,
		rawCommand,
	)
}

func (m *Model) dispatchProcessWithEmbeddedTerminal(
	processType constant.ProcessType,
	group, hostname, title, rawCommand string,
) tea.Cmd {
	process := utils.BuildProcess(rawCommand)
	m.logger.Info("[EXEC] Run process: %q", process.String())
	commandAndArgs := append([]string{process.Path}, process.Args[1:]...)

	previousSelected := m.sessions.Selected()
	// The status text needs the process ID, which is known only after the session starts, so it's set below.
	cmd := m.sessions.AddSession(m.appState.Width, m.appState.Height, processType, title, commandAndArgs...)
	selected := m.sessions.Selected()
	if selected == previousSelected {
		// The session was not started. Leave the running sessions and the layout as they are.
		return cmd
	}

	statusText := m.formatSessionStatus(group, hostname, selected.PID())
	selected.SetStatus(statusText)

	if m.layout == layoutSplit {
		// Hide the sidebar and resize all sessions to the full screen.
		return tea.Batch(cmd, m.closeSplit())
	}

	m.layout = layoutSession

	return cmd
}

func (m *Model) formatSessionStatus(group, host string, pid int) string {
	var sb strings.Builder
	if !utils.StringEmpty(&group) {
		fmt.Fprintf(&sb, "Group: %s • ", group)
	}

	fmt.Fprintf(&sb, "Host: %s • PID: %d", host, pid)

	return sb.String()
}

// closeSession stops all embedded SSH sessions and returns to the sidebar layout.
func (m *Model) closeSession() {
	m.logger.Debug("[UI] Close the embedded SSH sessions")
	m.sessions.CloseAll()
	m.splitView = nil
	m.layout = layoutSidebar
}

// Close stops all embedded SSH sessions. Call it when the program loop ends, so no process stays in the
// background however the user quit. It is safe to call it several times and when there are no sessions.
func (m *Model) Close() {
	m.logger.Debug("[UI] Close all embedded SSH sessions")
	m.sessions.CloseAll()
}

// ExitError returns an error which closed the application, if any.
func (m *Model) ExitError() error {
	return m.exitErr
}
