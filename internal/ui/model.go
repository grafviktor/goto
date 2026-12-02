// Package ui - contains UI iteraction code.
package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/storage"
	"github.com/grafviktor/goto/internal/ui/component/sidebar"
	"github.com/grafviktor/goto/internal/ui/component/splitview"
	"github.com/grafviktor/goto/internal/ui/component/sshsession"
	"github.com/grafviktor/goto/internal/ui/message"
	"github.com/grafviktor/goto/internal/utils"
)

type iLogger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
	Warn(format string, args ...any)
	Error(format string, args ...any)
}

const sessionHostListKey = "ctrl+b"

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
) MainModel {
	sidebarModel := sidebar.New(ctx, storage, appState, log)

	return MainModel{
		sidebar:  &sidebarModel,
		appState: appState,
		logger:   log,
	}
}

// MainModel is the root UI model. It wraps the sidebar, which contains the host list,
// the group list, the host edit form and the message view.
type MainModel struct {
	sidebar   *sidebar.Model
	appState  *state.State
	logger    iLogger
	viewport  viewport.Model
	ready     bool
	layout    layout
	session   *sshsession.Model
	splitView *splitview.Model
}

func (m *MainModel) Init() tea.Cmd {
	return m.sidebar.Init()
}

func (m *MainModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// The root model is the only owner of the real terminal size. Children receive
		// their own size via messages and must not write it to the app state.
		m.logger.Debug("[UI] Set root component size: %d %d", msg.Width, msg.Height)
		m.appState.Width = msg.Width
		m.appState.Height = msg.Height
		m.updateViewPort(msg.Width, msg.Height)
	case message.RunProcessSSHConnect:
		// The embedded terminal is owned by the root model. Without it, the sidebar runs an OS terminal.
		if m.appState.EmbeddedTerminalEnabled {
			m.logger.Debug("[EXEC] Build ssh connect command for hostname: %v, title: %v",
				msg.Host.Address, msg.Host.Title)
			m.logger.Debug("[EXEC] Use embedded terminal for SSH connection")
			m.closeSession()
			return m, m.dispatchProcessSSHConnectWithEmbeddedTerminal(msg)
		}
	case message.RunProcessSuccess:
		if m.session != nil && msg.ProcessType == constant.ProcessTypeSSHConnect {
			return m, m.handleSessionEnd(msg)
		}
	case message.RunProcessErrorOccurred:
		if m.session != nil && msg.ProcessType == constant.ProcessTypeSSHConnect {
			return m, m.handleSessionEnd(msg)
		}
	case message.ViewHostEditOpen:
		// The edit form sizes its viewport from the app state when it is created, which is the full
		// width of the terminal. Once the form is rendered, send the terminal size again,
		// so the split view resizes the form to the width of the sidebar.
		if m.layout == layoutSplit {
			resizeCmd := message.TeaCmd(tea.WindowSizeMsg{Height: m.appState.Height, Width: m.appState.Width})
			return m, tea.Batch(m.handleNonInputEvent(msg), resizeCmd)
		}
	case tea.KeyPressMsg, tea.MouseMsg:
		return m.handleInputEvent(msg)
	}

	return m, m.handleNonInputEvent(msg)
}

func (m *MainModel) handleInputEvent(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, isKey := msg.(tea.KeyPressMsg)
	if isKey && m.appState.EmbeddedTerminalEnabled && m.session != nil && keyMsg.Keystroke() == sessionHostListKey {
		if m.layout == layoutSplit {
			return m, m.closeSplit()
		}

		return m, m.openSplit()
	}

	// Only the visible component receives input events.
	if m.layout == layoutSession {
		// Do not log msg. The key is forwarded to the session unchanged.
		_, cmd := m.session.Update(msg)
		return m, cmd
	}

	// In the split layout, the sidebar consumes all input events until it is closed.
	if m.layout == layoutSplit {
		// The split view forwards input events to the sidebar only.
		_, cmd := m.splitView.Update(msg)
		return m, cmd
	}

	// The sidebar returns itself as the updated model. Ignore it, because
	// the root model must stay the program's model.
	_, cmd := m.sidebar.Update(msg)

	return m, cmd
}

func (m *MainModel) handleNonInputEvent(msg tea.Msg) tea.Cmd {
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
	if m.session != nil {
		_, cmd = m.session.Update(msg)
		cmds = append(cmds, cmd)
	}

	return tea.Batch(cmds...)
}

// handleSessionEnd closes the finished session and lets the sidebar show the result.
func (m *MainModel) handleSessionEnd(msg tea.Msg) tea.Cmd {
	m.closeSession()

	_, resizeCmd := m.sidebar.Update(tea.WindowSizeMsg{
		Height: m.appState.Height,
		Width:  m.appState.Width,
	})
	_, cmd := m.sidebar.Update(msg)

	return tea.Batch(resizeCmd, cmd)
}

// openSplit shows the sidebar beside the session. The sidebar receives all input events until it is closed.
func (m *MainModel) openSplit() tea.Cmd {
	m.logger.Debug("[UI] Show the sidebar beside the SSH session")
	m.splitView = splitview.New(m.appState, m.sidebar, m.session)
	m.session.Blur()
	m.layout = layoutSplit

	return m.splitView.Init()
}

// closeSplit hides the sidebar and shows the session in full screen.
func (m *MainModel) closeSplit() tea.Cmd {
	m.logger.Debug("[UI] Hide the sidebar beside the SSH session")
	m.splitView = nil
	m.session.Focus()
	m.layout = layoutSession

	fullSize := tea.WindowSizeMsg{
		Height: m.appState.Height,
		Width:  m.appState.Width,
	}
	_, sidebarCmd := m.sidebar.Update(fullSize)
	_, sessionCmd := m.session.Update(fullSize)

	return tea.Batch(sidebarCmd, sessionCmd)
}

func (m *MainModel) View() tea.View {
	var content tea.View
	switch m.layout {
	case layoutSession:
		content = m.session.View()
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

func (m *MainModel) mouseMode() tea.MouseMode {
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

func (m *MainModel) updateViewPort(w, h int) tea.Model {
	if !m.ready {
		m.ready = true
		m.viewport = viewport.New(viewport.WithWidth(m.appState.Width), viewport.WithHeight(m.appState.Height))
	} else {
		m.viewport.SetWidth(w)
		m.viewport.SetHeight(h)
	}

	return m
}

func (m *MainModel) dispatchProcessSSHConnectWithEmbeddedTerminal(msg message.RunProcessSSHConnect) tea.Cmd {
	process := utils.BuildProcess(msg.Host.CmdSSHConnect())
	m.logger.Info("[EXEC] Run process: %q", process.String())
	commandAndArgs := append([]string{process.Path}, process.Args[1:]...)

	sshSession, err := sshsession.New(m.appState.Width, m.appState.Height, m.logger, commandAndArgs...)
	if err != nil {
		m.logger.Info("[EXEC] Cannot open the embedded terminal: %v", err)
		return message.TeaCmd(message.RunProcessErrorOccurred{
			ProcessType: constant.ProcessTypeSSHConnect,
			StdOut:      "",
			StdErr:      err.Error(),
		})
	}

	statusText := m.formatSessionStatus(msg.Host.Group, msg.Host.SSHHostConfig.Hostname, msg.Host.Title)
	sshSession.SetStatus(statusText)
	m.session = &sshSession
	m.layout = layoutSession
	m.logger.Info("[EXEC] Open the embedded SSH session.")
	return m.session.Init()
}

func (m *MainModel) formatSessionStatus(group, host, alias string) string {
	var sb strings.Builder
	if !utils.StringEmpty(&group) {
		fmt.Fprintf(&sb, "Group: %s • ", group)
	}

	fmt.Fprintf(&sb, "Host: %s", host)

	if host != alias {
		fmt.Fprintf(&sb, " • Alias: %s", alias)
	}

	return sb.String()
}

// closeSession stops the embedded SSH session, if there is one, and returns to the sidebar layout.
func (m *MainModel) closeSession() {
	if m.session == nil {
		return
	}

	m.logger.Debug("[UI] Close the embedded SSH session")
	m.session.Close()
	m.session = nil
	m.splitView = nil
	m.layout = layoutSidebar
}

// exitError returns an error which closed the application, if any.
func (m *MainModel) exitError() error {
	return m.sidebar.ExitError()
}
