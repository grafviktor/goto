package root

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/grafviktor/termview"
	"github.com/samber/lo"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/constant"
	hostModel "github.com/grafviktor/goto/internal/model/host"
	"github.com/grafviktor/goto/internal/model/sshconfig"
	"github.com/grafviktor/goto/internal/state"
	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
	"github.com/grafviktor/goto/internal/ui/component/session"
	"github.com/grafviktor/goto/internal/ui/keybindings"
	"github.com/grafviktor/goto/internal/ui/message"
	"github.com/grafviktor/goto/internal/utils"
)

// In this test we check that the root model returns itself from Update, not the sidebar,
// because the program must keep the root model.
func TestModel_Update_ReturnsRootModel(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})

	updated, _ := model.Update(message.GroupListLoadComplete{GroupCount: 0})

	// The sidebar is an implementation detail, the program must keep the root model.
	require.Same(t, &model, updated)
}

// In this test we check that a window size message updates the app state size and sizes
// the viewport, and that the next message resizes the existing viewport.
func TestModel_Update_WindowSizeMsg(t *testing.T) {
	appState := MockAppState()
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	require.Zero(t, appState.Width)
	require.Zero(t, appState.Height)

	model.Update(tea.WindowSizeMsg{Width: 100, Height: 50})

	require.Equal(t, 100, appState.Width)
	require.Equal(t, 50, appState.Height)
	require.True(t, model.ready)
	require.Equal(t, 100, model.viewport.Width())
	require.Equal(t, 50, model.viewport.Height())

	// The second message resizes the existing viewport.
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 40})

	require.Equal(t, 80, appState.Width)
	require.Equal(t, 40, appState.Height)
	require.Equal(t, 80, model.viewport.Width())
	require.Equal(t, 40, model.viewport.Height())
}

// In this test we check that the root view renders the sidebar content inside the viewport
// and enables the alternative screen.
func TestModel_View(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	loadSidebar(&model)

	view := model.View()

	require.Contains(t, view.Content, mockHostTitle)
	require.True(t, view.AltScreen)
}

// In this test we check the mouse mode: it is enabled when the setting is on, and also
// when the session is shown in full screen, otherwise it is off.
func TestModel_mouseMode(t *testing.T) {
	tests := []struct {
		name         string
		mouseEnabled bool
		layout       layout
		expected     tea.MouseMode
	}{
		{
			name:         "Mouse is enabled in settings",
			mouseEnabled: true,
			layout:       layoutSidebar,
			expected:     tea.MouseModeCellMotion,
		},
		{
			name:         "Mouse is disabled, but the SSH session is shown",
			mouseEnabled: false,
			layout:       layoutSession,
			expected:     tea.MouseModeCellMotion,
		},
		{
			name:         "Mouse is disabled and there is no SSH session",
			mouseEnabled: false,
			layout:       layoutSidebar,
			expected:     tea.MouseModeNone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appState := MockAppState()
			appState.MouseEnabled = tt.mouseEnabled
			model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
			model.layout = tt.layout

			require.Equal(t, tt.expected, model.mouseMode())
		})
	}
}

func newMockSSHConnectMsg() message.RunProcessSSHConnect {
	return message.RunProcessSSHConnect{
		Host: hostModel.Host{
			Address:       "127.0.0.1",
			SSHHostConfig: &sshconfig.Config{Hostname: "localhost"},
		},
	}
}

// In this test we check that connecting with the embedded terminal creates a session
// and switches the layout to the full screen session.
func TestModel_dispatchProcessSSHConnectWithEmbeddedTerminal(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)

	cmd := model.dispatchProcessSSHConnectWithEmbeddedTerminal(newMockSSHConnectMsg())

	require.Equal(t, "OutputMsg", reflect.TypeOf(cmd()).Name())
	require.True(t, model.sessions.HasSessions())
	require.Equal(t, layoutSession, model.layout)
}

// In this test we check that the session status text contains the host and the process ID.
// Scenario: connect to a host with the embedded terminal.
// Expected: the status of the selected session is "Host: localhost • PID: <pid of the session process>".
func TestModel_dispatchProcessSSHConnectWithEmbeddedTerminal_StatusHasPID(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)

	model.dispatchProcessSSHConnectWithEmbeddedTerminal(newMockSSHConnectMsgWithTitle("My Server"))

	selected := model.sessions.Selected()
	require.Positive(t, selected.PID())
	require.Equal(t, fmt.Sprintf("Host: localhost • PID: %d", selected.PID()), selected.Status())
}

// In this test we check that formatSessionStatus builds the status line from group, host, and PID.
// Scenario: format status with and without a group.
// Expected:
// 1) "Group: <group>" is shown only when the group is set;
// 2) "Host: <hostname>" and "PID: <pid>" are always shown.
func TestModel_formatSessionStatus(t *testing.T) {
	model := &Model{}
	tests := []struct {
		name     string
		group    string
		host     string
		pid      int
		expected string
	}{
		{
			name:     "group present",
			group:    "prod",
			host:     "10.0.0.1",
			pid:      1234,
			expected: "Group: prod • Host: 10.0.0.1 • PID: 1234",
		},
		{
			name:     "no group",
			group:    "",
			host:     "10.0.0.1",
			pid:      1234,
			expected: "Host: 10.0.0.1 • PID: 1234",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := model.formatSessionStatus(tt.group, tt.host, tt.pid)
			require.Equal(t, tt.expected, actual)
		})
	}
}

// In this test we check who handles the SSH connect message: the root model opens the session
// when the embedded terminal is enabled, otherwise the root model runs the OS terminal.
func TestModel_Update_RunProcessSSHConnect(t *testing.T) {
	tests := []struct {
		name             string
		embeddedTerminal bool
		expectedMsgName  string
		expectedLayout   layout
	}{
		{
			name:             "Embedded terminal is enabled, the root model opens the session",
			embeddedTerminal: true,
			expectedMsgName:  "OutputMsg",
			expectedLayout:   layoutSession,
		},
		{
			name:             "Embedded terminal is disabled, the root model runs the OS terminal",
			embeddedTerminal: false,
			expectedMsgName:  "execMsg",
			expectedLayout:   layoutSidebar,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appState := MockAppState()
			appState.EmbeddedTerminalEnabled = tt.embeddedTerminal
			model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
			t.Cleanup(model.closeSession)

			_, cmd := model.Update(newMockSSHConnectMsg())

			require.Equal(t, tt.expectedMsgName, reflect.TypeOf(cmd()).Name())
			require.Equal(t, tt.expectedLayout, model.layout)
			require.Equal(t, tt.embeddedTerminal, model.sessions.HasSessions())
		})
	}
}

// In this test we check that connecting to a host while a session is open keeps the old
// session running and opens a new one next to it.
func TestModel_Update_RunProcessSSHConnect_KeepsPreviousSession(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)

	model.dispatchProcessSSHConnectWithEmbeddedTerminal(newMockSSHConnectMsg())
	previous := model.sessions.Selected()

	model.Update(newMockSSHConnectMsg())

	require.False(t, previous.Closed())
	require.NotSame(t, previous, model.sessions.Selected())
	require.False(t, model.sessions.Selected().Closed())
	require.Equal(t, layoutSession, model.layout)
}

// newMockSSHConnectMsgWithTitle creates a connect message for a host whose title differs from its hostname.
func newMockSSHConnectMsgWithTitle(title string) message.RunProcessSSHConnect {
	return message.RunProcessSSHConnect{
		Host: hostModel.Host{
			Title:         title,
			Address:       "localhost",
			SSHHostConfig: &sshconfig.Config{Hostname: "localhost"},
		},
	}
}

// In this test we check that the session layout shows the host title in the top row.
// User steps:
// 1) the window is 80x24;
// 2) the user connects to the host with the embedded terminal.
// Expected:
// 1) the first line is the host title (not the hostname);
// 2) the border is not drawn;
// 3) the terminal follows;
// 4) the status line stays in the last line of the window.
func TestModel_View_SessionTopRow(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	model.Update(newMockSSHConnectMsgWithTitle("My Server"))

	lines := strings.Split(model.View().Content, "\n")
	require.Len(t, lines, 24)
	require.Contains(t, lines[0], "My Server")
	require.NotContains(t, lines[0], "localhost")
	require.NotContains(t, lines[0], "─")
	require.NotContains(t, lines[1], "My Server")
	require.Contains(t, lines[len(lines)-1], "ctrl+b sidebar")
}

// In this test we check that the root view renders custom keybinding hints in the session status bar:
// The user configures custom session keybindings and connects to a host in an embedded session.
// Expected: the status bar displays the configured sidebar and tab-switching keybindings.
func TestModel_View_SessionStatusBar_CustomKeybindings(t *testing.T) {
	custom := &keybindings.Keybindings{
		SessionToggleSidebar: "ctrl+g",
		SessionPreviousTab:   "alt+left",
		SessionNextTab:       "alt+right",
	}
	keybindings.Set(custom)
	t.Cleanup(func() {
		keybindings.Set(keybindings.Default())
	})

	model := newMockModelWithSession(t)
	lines := strings.Split(model.View().Content, "\n")
	require.Contains(t, lines[len(lines)-1], "ctrl+g sidebar • alt+left/alt+right tabs")
}

// In this test we check that connecting to another host adds its title to the top row.
// User steps:
// 1) the user connects to the first host;
// 2) the user connects to the second host.
// Expected: the top row shows both titles in the start order.
func TestModel_View_SessionTopRow_TwoSessions(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model.Update(newMockSSHConnectMsgWithTitle("First Host"))

	model.Update(newMockSSHConnectMsgWithTitle("Second Host"))

	topRow := ansi.Strip(strings.Split(model.View().Content, "\n")[0])
	require.Contains(t, topRow, "First Host")
	require.Contains(t, topRow, "Second Host")
	require.Less(t, strings.Index(topRow, "First Host"), strings.Index(topRow, "Second Host"))
}

// In this test we check that the terminal height accounts for the top row, initially and after a resize.
// User steps:
// 1) the user connects in a 80x24 window;
// 2) the user resizes the window to 100x30.
// Expected: the rendered session always has the height of the window, so nothing is cut off or hidden.
func TestModel_View_SessionTopRow_Sizes(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model.Update(newMockSSHConnectMsgWithTitle("My Server"))
	require.Equal(t, 24, lipgloss.Height(model.View().Content))

	model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	lines := strings.Split(model.View().Content, "\n")
	require.Len(t, lines, 30)
	require.Contains(t, lines[0], "My Server")
	require.Contains(t, lines[len(lines)-1], "ctrl+b sidebar")
}

// In this test we check that the SSH load config message is handled by the root model,
// and that the process runs in the background and reports success.
func TestModel_Update_RunProcessSSHLoadConfig(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	host := hostModel.Host{Address: "localhost"}

	_, cmd := model.Update(message.RunProcessSSHLoadConfig{Host: host})

	require.IsType(t, message.RunProcessSuccess{}, cmd())
}

// In this test we check that the SSH copy ID message is handled by the root model,
// and that the process runs in the foreground, which means tea.execMsg is returned.
func TestModel_Update_RunProcessSSHCopyID(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	host := hostModel.Host{
		SSHHostConfig: &sshconfig.Config{IdentityFile: "/tmp/id_rsa", Hostname: "localhost"},
	}

	_, cmd := model.Update(message.RunProcessSSHCopyID{Host: host})

	require.Equal(t, "execMsg", reflect.TypeOf(cmd()).Name())
}

// In this test we check that Copy SSH ID with the embedded terminal enabled opens a full-screen
// session from the sidebar and sets the status line with the host and process ID.
// Scenario: embedded terminal is enabled, the sidebar is shown, and RunProcessSSHCopyID is sent.
// Expected:
// 1) a session is created;
// 2) layout switches to layoutSession;
// 3) the status includes the host and PID.
func TestModel_Update_RunProcessSSHCopyID_EmbeddedTerminal_FromSidebar(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)

	host := hostModel.Host{
		Title:         "My Server",
		SSHHostConfig: &sshconfig.Config{IdentityFile: "/tmp/id_rsa", Hostname: "localhost"},
	}

	_, cmd := model.Update(message.RunProcessSSHCopyID{Host: host})

	require.NotNil(t, cmd)
	require.True(t, model.sessions.HasSessions())
	require.Equal(t, layoutSession, model.layout)
	selected := model.sessions.Selected()
	require.NotNil(t, selected)
	require.Positive(t, selected.PID())
	require.Equal(t, fmt.Sprintf("Host: localhost • PID: %d", selected.PID()), selected.Status())
}

// In this test we check that Copy SSH ID from split view closes split view, focuses the new
// session in full screen, and keeps existing sessions running in the background.
// User steps:
// 1) open an SSH session;
// 2) press ctrl+b to open split view;
// 3) trigger Copy SSH ID for a host.
// Expected:
// 1) split view closes to layoutSession;
// 2) a new session is selected;
// 3) the first session stays open.
func TestModel_Update_RunProcessSSHCopyID_EmbeddedTerminal_FromSplit(t *testing.T) {
	model := newMockModelWithSession(t)
	firstSession := model.sessions.Selected()
	model.Update(ctrlB)
	require.Equal(t, layoutSplit, model.layout)

	host := hostModel.Host{
		Title:         "Copy Target",
		SSHHostConfig: &sshconfig.Config{IdentityFile: "/tmp/id_rsa", Hostname: "localhost"},
	}
	model.Update(message.RunProcessSSHCopyID{Host: host})

	require.Equal(t, layoutSession, model.layout)
	require.Nil(t, model.splitView)
	// TODO: Check why is it causing dataraces:
	// require.NotEqual(t, firstSession, model.sessions.Selected())

	// Compare only stable session properties (ID) to avoid data race with terminal state
	require.NotEqual(t, model.sessions.Selected().ID(), firstSession.ID(), "sessions should be different by ID")
	require.False(t, firstSession.Closed())
}

// In this test we check that when a Copy SSH ID session cannot start, an error is reported with
// ProcessTypeSSHCopyID, existing sessions stay running, and the current layout does not change.
// Scenario: split view is open with a running session, and starting Copy SSH ID fails with a missing binary.
// Expected:
// 1) RunProcessErrorOccurred with ProcessTypeSSHCopyID is returned;
// 2) the existing session remains selected and running;
// 3) the layout stays layoutSplit.
func TestModel_dispatchProcessWithEmbeddedTerminal_CopyIDStartError(t *testing.T) {
	model := newMockModelWithSession(t)
	firstSession := model.sessions.Selected()
	model.Update(ctrlB)
	require.Equal(t, layoutSplit, model.layout)

	cmd := model.dispatchProcessWithEmbeddedTerminal(
		constant.ProcessTypeSSHCopyID,
		"",
		"localhost",
		"Copy Target",
		"no_such_binary",
	)

	require.NotNil(t, cmd)
	errMsg, ok := cmd().(message.RunProcessErrorOccurred)
	require.True(t, ok)
	require.Equal(t, constant.ProcessTypeSSHCopyID, errMsg.ProcessType)
	require.Equal(t, layoutSplit, model.layout)
	// Compare only stable session properties to avoid data race with terminal state
	require.Equal(t, firstSession.ID(), model.sessions.Selected().ID(), "session should be the same by ID")
	require.False(t, firstSession.Closed())
}

// In this test we check that when a Copy SSH ID session is the only session and exits,
// the layout returns to layoutSidebar instead of staying stuck in layoutSession with no sessions.
// Scenario: start a Copy SSH ID session with the embedded terminal enabled, then deliver termview.ClosedMsg
// (for both exit code 0 and non-zero exit code) and process the resulting outcome message.
// In this test we check that an embedded ssh-copy-id session stays open after exiting until
// the user presses any key, and then returns to the sidebar when no other sessions remain.
// User steps:
// 1) the user triggers ssh-copy-id with the embedded terminal enabled;
// 2) the ssh-copy-id process exits (with success or error);
// 3) the user presses a key.
// Expected:
// 1) the layout is layoutSession;
// 2) the session stays open in layoutSession with "Press any key to close" in the status line;
// 3) no sessions remain;
// 4) the layout returns to layoutSidebar.
func TestModel_Update_RunProcessSSHCopyID_EmbeddedTerminal_CloseReturnsToSidebar(t *testing.T) {
	tests := []struct {
		name      string
		closedMsg termview.ClosedMsg
	}{
		{
			name:      "Copy SSH ID exits with success",
			closedMsg: termview.ClosedMsg{ProcessExitCode: 0},
		},
		{
			name:      "Copy SSH ID exits with error",
			closedMsg: termview.ClosedMsg{ProcessExitCode: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appState := MockAppState()
			appState.EmbeddedTerminalEnabled = true
			model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
			t.Cleanup(model.closeSession)

			host := hostModel.Host{
				Title:         "Copy Target",
				SSHHostConfig: &sshconfig.Config{IdentityFile: "/tmp/id_rsa", Hostname: "localhost"},
			}
			model.Update(message.RunProcessSSHCopyID{Host: host})
			require.Equal(t, layoutSession, model.layout)

			closedMsg := tt.closedMsg
			closedMsg.ID = model.sessions.Selected().ID()
			model.Update(closedMsg)

			// Session stays open until the user presses a key.
			require.True(t, model.sessions.HasSessions())
			require.Equal(t, layoutSession, model.layout)
			require.Contains(t, model.sessions.View().Content, "Press any key to close")

			_, cmd := model.Update(tea.KeyPressMsg{Code: ' '})
			var msgs []tea.Msg
			testutils.CmdToMessage(cmd, &msgs)
			for _, msg := range msgs {
				model.Update(msg)
			}

			require.False(t, model.sessions.HasSessions())
			require.Equal(t, layoutSidebar, model.layout)
		})
	}
}

// In this test we check that an embedded ssh-copy-id session started while another session is open
// stays open after exiting until the user presses any key, and then returns to split mode.
// User steps:
// 1) the user connects to a host in the embedded terminal;
// 2) the user opens the sidebar and triggers ssh-copy-id;
// 3) the ssh-copy-id process exits (with success or error);
// 4) the user presses a key.
// Expected:
// 1) the first session is running in layoutSession;
// 2) the ssh-copy-id session is shown in layoutSession;
// 3) the ssh-copy-id session stays open in layoutSession;
// 4) the ssh-copy-id session is closed;
// 5) the first session remains open;
// 6) the layout returns to layoutSplit.
func TestModel_Update_RunProcessSSHCopyID_EmbeddedTerminal_CloseReturnsToSplit(t *testing.T) {
	tests := []struct {
		name      string
		closedMsg termview.ClosedMsg
	}{
		{
			name:      "Copy SSH ID exits with success",
			closedMsg: termview.ClosedMsg{ProcessExitCode: 0},
		},
		{
			name:      "Copy SSH ID exits with error",
			closedMsg: termview.ClosedMsg{ProcessExitCode: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appState := MockAppState()
			appState.EmbeddedTerminalEnabled = true
			model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
			t.Cleanup(model.closeSession)
			model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			model.Update(newMockSSHConnectMsg())
			require.Equal(t, layoutSession, model.layout)

			host := hostModel.Host{
				Title:         "Copy Target",
				SSHHostConfig: &sshconfig.Config{IdentityFile: "/tmp/id_rsa", Hostname: "localhost"},
			}
			model.Update(message.RunProcessSSHCopyID{Host: host})
			require.Equal(t, layoutSession, model.layout)

			closedMsg := tt.closedMsg
			closedMsg.ID = model.sessions.Selected().ID()
			model.Update(closedMsg)

			require.True(t, model.sessions.HasSessions())
			require.Equal(t, layoutSession, model.layout)
			require.Contains(t, model.sessions.View().Content, "Press any key to close")

			_, cmd := model.Update(tea.KeyPressMsg{Code: 'x'})
			var msgs []tea.Msg
			testutils.CmdToMessage(cmd, &msgs)
			for _, msg := range msgs {
				model.Update(msg)
			}

			require.True(t, model.sessions.HasSessions())
			require.Equal(t, layoutSplit, model.layout)
		})
	}
}

// In this test we check that a foreground process is wrapped into tea.execMsg.
func TestModel_dispatchProcess_Foreground(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	validProcess := utils.BuildProcess("echo test") // "echo test" is a cross-platform command
	validProcess.Stdout = os.Stdout
	validProcess.Stderr = &utils.ProcessBufferWriter{}

	teaCmd := model.dispatchProcess("test", validProcess, false, false)

	require.Equal(t, reflect.Func, reflect.ValueOf(teaCmd).Kind())
	// The callback is a private field of tea.execMsg, so we can only check the message type.
	require.Equal(t, "tea.execMsg", reflect.TypeOf(teaCmd()).String())
}

// In this test we check that a background process which ends successfully returns RunProcessSuccess.
func TestModel_dispatchProcess_Background_OK(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	command := lo.Ternary(runtime.GOOS == "windows", "cmd /C echo test", "echo test")
	validProcess := utils.BuildProcess(command)
	validProcess.Stdout = &utils.ProcessBufferWriter{}
	validProcess.Stderr = &utils.ProcessBufferWriter{}

	teaCmd := model.dispatchProcess("test", validProcess, true, false)

	require.IsType(t, message.RunProcessSuccess{}, teaCmd())
}

// In this test we check that a background process which fails returns RunProcessErrorOccurred.
func TestModel_dispatchProcess_Background_Fail(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	invalidProcess := utils.BuildProcess("nonexistent command")
	invalidProcess.Stdout = &utils.ProcessBufferWriter{}
	invalidProcess.Stderr = &utils.ProcessBufferWriter{}

	teaCmd := model.dispatchProcess("test", invalidProcess, true, false)

	require.IsType(t, message.RunProcessErrorOccurred{}, teaCmd())
}

// In this test we check how the root model reacts when an external process ends successfully.
// Scenario: the root model receives RunProcessSuccess for every supported process type.
// Expected:
// 1) SSH load config dispatches HostSSHConfigLoadComplete;
// 2) SSH copy ID displays the output in the sidebar message view;
// 3) SSH connect switches the sidebar to the host list;
// 4) unsupported process types do nothing.
func TestModel_handleProcessSuccess(t *testing.T) {
	tests := []struct {
		name            string
		msg             message.RunProcessSuccess
		expectedMsgs    []tea.Msg
		expectedView    state.View
		expectedContent string
	}{
		{
			name: "SSH load config sends the parsed config",
			msg: message.RunProcessSuccess{
				ProcessType: constant.ProcessTypeSSHLoadConfig,
				StdOut:      "hostname localhost\r\nport 2222\r\nidentityfile /tmp\r\nuser root",
			},
			expectedMsgs: []tea.Msg{message.HostSSHConfigLoadComplete{
				HostID: 0,
				Config: sshconfig.Config{
					Hostname:     "localhost",
					IdentityFile: "/tmp",
					Port:         "2222",
					User:         "root",
				},
			}},
			expectedView: state.ViewEditItem,
		},
		{
			name: "SSH copy ID shows stderr when it contains an error",
			msg: message.RunProcessSuccess{
				ProcessType: constant.ProcessTypeSSHCopyID,
				StdOut:      "normal output",
				StdErr:      "foo ERROR bar",
			},
			expectedView:    state.ViewMessage,
			expectedContent: "foo ERROR bar",
		},
		{
			name: "SSH copy ID shows stderr when it contains a warning",
			msg: message.RunProcessSuccess{
				ProcessType: constant.ProcessTypeSSHCopyID,
				StdOut:      "normal output",
				StdErr:      "foo WARNING bar",
			},
			expectedView:    state.ViewMessage,
			expectedContent: "foo WARNING bar",
		},
		{
			name: "SSH copy ID shows stdout when it ended successfully",
			msg: message.RunProcessSuccess{
				ProcessType: constant.ProcessTypeSSHCopyID,
				StdOut:      "normal output",
				StdErr:      "foo SOMETHING bar",
			},
			expectedView:    state.ViewMessage,
			expectedContent: "normal output",
		},
		{
			name: "SSH connect opens the host list",
			msg: message.RunProcessSuccess{
				ProcessType: constant.ProcessTypeSSHConnect,
				StdOut:      "normal output",
			},
			expectedView: state.ViewHostList,
		},
		{
			name:         "Unsupported process sends nothing",
			msg:          message.RunProcessSuccess{ProcessType: "unsupported"},
			expectedView: state.ViewEditItem,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
			model.appState.CurrentView = state.ViewEditItem

			_, cmd := model.Update(tt.msg)
			var msgs []tea.Msg
			testutils.CmdToMessage(cmd, &msgs)

			require.Equal(t, tt.expectedMsgs, msgs)
			require.Equal(t, tt.expectedView, model.appState.CurrentView)
			if tt.expectedContent != "" {
				require.Equal(t, tt.expectedContent, model.sidebar.View().Content)
			}
		})
	}
}

// In this test we check how the root model reacts when an external process fails.
// Scenario: the root model receives RunProcessErrorOccurred with and without stdout.
// Expected: the sidebar switches to the message view and displays the formatted error text.
func TestModel_handleProcessError(t *testing.T) {
	tests := []struct {
		name     string
		msg      message.RunProcessErrorOccurred
		expected string
	}{
		{
			name: "stderr and stdout are populated",
			msg: message.RunProcessErrorOccurred{
				StdOut: "normal output",
				StdErr: "error output",
			},
			expected: "error output\nDetails: normal output",
		},
		{
			name:     "only stderr is populated",
			msg:      message.RunProcessErrorOccurred{StdErr: "error output"},
			expected: "error output",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
			model.appState.CurrentView = state.ViewHostList

			_, cmd := model.Update(tt.msg)
			var msgs []tea.Msg
			testutils.CmdToMessage(cmd, &msgs)

			require.Empty(t, msgs)
			require.Equal(t, state.ViewMessage, model.appState.CurrentView)
			require.Equal(t, tt.expected, model.sidebar.View().Content)
		})
	}
}

// newMockModelWithSession creates the root model, which has a running session in the full screen layout.
func newMockModelWithSession(t *testing.T) *Model {
	t.Helper()

	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	appState.Width, appState.Height = 80, 24
	appState.Logger = &mocklogger.Logger{}
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	model.Update(tea.WindowSizeMsg{Width: appState.Width, Height: appState.Height})
	loadSidebar(&model)

	// AddSession initialises the session, which starts the goroutine that forwards the key presses
	// to the process. Without it, sending a key blocks.
	shellCommand := testutils.Command("mock-shell")
	_ = model.sessions.AddSession(
		appState.Width,
		appState.Height,
		constant.ProcessTypeSSHConnect,
		"mock title",
		shellCommand...,
	)
	model.sessions.Selected().SetStatus("mock session status")
	require.True(t, model.sessions.HasSessions())
	model.layout = layoutSession
	t.Cleanup(model.closeSession)

	return &model
}

const mockHostTitle = "Mock Host 1"

// loadSidebar loads the hosts and the groups to the sidebar, as the application does on start,
// and shows the host list.
func loadSidebar(model *Model) {
	var msgs []tea.Msg
	testutils.CmdToMessage(model.Init(), &msgs)
	// The commands of the processes are not executed because they block.
	for _, msg := range msgs {
		model.Update(msg)
	}
	// The loaded groups open the group list, return to the host list.
	model.appState.CurrentView = state.ViewHostList
}

// countLogs returns how many times the logger received a message which contains the text.
func countLogs(model *Model, text string) int {
	logger, _ := model.logger.(*mocklogger.Logger)

	return lo.CountBy(logger.Logs, func(log string) bool {
		return strings.Contains(log, text)
	})
}

// isGroupListOpenKey sends "z" to the model. The host list answers with the command which opens
// the group list, so we can tell if the host list received the key.
func isGroupListOpenKey(model *Model) bool {
	_, cmd := model.Update(tea.KeyPressMsg{Code: 'z'})

	return cmd != nil && cmd() == message.ViewGroupListOpen{}
}

// In this test we check that the root view shows the session in the session layout
// and the sidebar in the sidebar layout.
func TestModel_View_Session(t *testing.T) {
	model := newMockModelWithSession(t)

	require.Contains(t, model.View().Content, "mock session status")
	require.NotContains(t, model.View().Content, mockHostTitle)

	model.layout = layoutSidebar

	require.Contains(t, model.View().Content, mockHostTitle)
	require.NotContains(t, model.View().Content, "mock session status")
}

// In this test we check which component receives keyboard and mouse events: the session
// in the session layout, the sidebar in the sidebar layout.
func TestModel_Update_InputEvent(t *testing.T) {
	ctrlC := tea.KeyPressMsg{Mod: uv.ModCtrl, Code: 'c'}

	// In this subtest we check that in the session layout keyboard and mouse events go to the
	// session only, and that Ctrl+C does not quit the application.
	t.Run("The session consumes input, the sidebar does not receive it", func(t *testing.T) {
		model := newMockModelWithSession(t)

		// Ctrl+C belongs to the session, it must not quit the application.
		_, cmd := model.Update(ctrlC)
		if cmd != nil {
			require.NotEqual(t, tea.Quit(), cmd())
		}
		model.Update(tea.MouseClickMsg{})

		// The key belongs to the session, the host list does not receive it.
		require.False(t, isGroupListOpenKey(model))
	})

	// In this subtest we check that in the sidebar layout events go to the sidebar,
	// and that Ctrl+C quits the application.
	t.Run("The sidebar consumes input when there is no session layout", func(t *testing.T) {
		model := newMockModelWithSession(t)
		model.layout = layoutSidebar

		require.True(t, isGroupListOpenKey(model))

		_, cmd := model.Update(ctrlC)
		require.Equal(t, tea.Quit(), cmd())
	})
}

// In this test we check that the sidebar receives non-input messages, such as a host selection,
// even when the session is shown in full screen, and that the session stays open.
func TestModel_Update_NonInputEvent(t *testing.T) {
	model := newMockModelWithSession(t)

	// The sidebar receives messages even when it is hidden.
	model.Update(message.HostSelect{HostID: 2})

	require.Equal(t, 2, model.appState.Selected)
	require.True(t, model.sessions.HasSessions())
	require.Equal(t, layoutSession, model.layout)
}

// endSession simulates the end of the session: the terminal sends the closed message, the session manager
// removes the session and reports the outcome. The root model does not change the view itself. It sends
// messages to the sidebar, so the helper delivers the messages returned by Update back to the root model.
func endSession(model *Model, session *session.Model, exitCode int) {
	_, cmd := model.Update(termview.ClosedMsg{ID: session.ID(), ProcessExitCode: exitCode})
	// The outcome is delivered in two steps: the process message, then the message for the sidebar.
	for range 2 {
		var msgs []tea.Msg
		testutils.CmdToMessage(cmd, &msgs)
		var cmds []tea.Cmd
		for _, msg := range msgs {
			_, nextCmd := model.Update(msg)
			cmds = append(cmds, nextCmd)
		}
		cmd = tea.Batch(cmds...)
	}
}

// In this test we check that when the only session ends gracefully it returns to the sidebar immediately,
// and when it ends with an error it stays open until the user presses any key before returning to the sidebar.
func TestModel_Update_SessionEnd(t *testing.T) {
	t.Run("Session ends gracefully", func(t *testing.T) {
		model := newMockModelWithSession(t)
		session := model.sessions.Selected()

		endSession(model, session, 0)

		require.True(t, session.Closed())
		require.False(t, model.sessions.HasSessions())
		require.Equal(t, layoutSidebar, model.layout)
		require.Equal(t, state.ViewHostList, model.appState.CurrentView)
	})

	t.Run("Session ends with an error", func(t *testing.T) {
		model := newMockModelWithSession(t)
		session := model.sessions.Selected()

		endSession(model, session, 1)

		// Session stays open until the user presses any key.
		require.False(t, session.Closed())
		require.True(t, model.sessions.HasSessions())
		require.Equal(t, layoutSession, model.layout)
		require.Contains(t, model.View().Content, "Press any key to close")

		_, cmd := model.Update(tea.KeyPressMsg{Code: ' '})
		var msgs []tea.Msg
		testutils.CmdToMessage(cmd, &msgs)
		for _, msg := range msgs {
			model.Update(msg)
		}

		require.True(t, session.Closed())
		require.False(t, model.sessions.HasSessions())
		require.Equal(t, layoutSidebar, model.layout)
		require.Equal(t, state.ViewHostList, model.appState.CurrentView)
	})
}

// In this test we check that the end of ssh-copy-id does not close the running session
// and returns to split mode.
func TestModel_Update_OtherProcessEndKeepsSession(t *testing.T) {
	model := newMockModelWithSession(t)

	model.Update(message.RunProcessSuccess{ProcessType: constant.ProcessTypeSSHCopyID})

	require.True(t, model.sessions.HasSessions())
	require.False(t, model.sessions.Selected().Closed())
	require.Equal(t, layoutSplit, model.layout)
}

// In this test we check that a failed start of a new session does not affect the running session.
// User steps:
// 1) the user has a running session;
// 2) the user connects to a host and the new session cannot be started.
// Expected:
// 1) the process error reaches the root model;
// 2) the running session stays open;
// 3) the layout does not change.
func TestModel_Update_FailedStartKeepsSession(t *testing.T) {
	model := newMockModelWithSession(t)
	running := model.sessions.Selected()
	failedStartCmd := model.sessions.AddSession(80, 24, constant.ProcessTypeSSHConnect, "title", "no_such_binary")
	require.NotNil(t, failedStartCmd)

	model.Update(failedStartCmd())

	require.False(t, running.Closed())
	require.Same(t, running, model.sessions.Selected())
	require.Equal(t, layoutSession, model.layout)
}

// In this test we check that the end of one of several sessions keeps the session layout, and
// that the end of the last one returns to the sidebar.
// User steps:
// 1) the user opens two sessions;
// 2) the first session ends;
// 3) the second session ends.
// Expected:
// 1) after step 2 the second session is shown in full screen;
// 2) after step 3 the sidebar is shown.
func TestModel_Update_SessionEnd_SeveralSessions(t *testing.T) {
	model := newMockModelWithSession(t)
	first := model.sessions.Selected()
	model.Update(newMockSSHConnectMsg())
	second := model.sessions.Selected()
	require.NotSame(t, first, second)

	endSession(model, first, 0)

	require.Equal(t, layoutSession, model.layout)
	require.Same(t, second, model.sessions.Selected())
	require.False(t, second.Closed())

	endSession(model, second, 0)

	require.False(t, model.sessions.HasSessions())
	require.Equal(t, layoutSidebar, model.layout)
}

var ctrlB = tea.KeyPressMsg{Mod: uv.ModCtrl, Code: 'b'}

var (
	ctrlPgDown = tea.KeyPressMsg{Mod: uv.ModCtrl, Code: tea.KeyPgDown}
	ctrlPgUp   = tea.KeyPressMsg{Mod: uv.ModCtrl, Code: tea.KeyPgUp}
)

// In this test we check that the switch keys select another session when the session layout is shown.
// User steps:
// 1) the user opens two sessions, the second one is selected;
// 2) presses ctrl+pgup;
// 3) presses ctrl+pgdown.
// Expected:
// 1) after step 2 the first session is selected;
// 2) after step 3 the second session is selected;
// 3) the layout does not change.
func TestModel_Update_SwitchSession(t *testing.T) {
	model := newMockModelWithSession(t)
	first := model.sessions.Selected()
	model.Update(newMockSSHConnectMsg())
	second := model.sessions.Selected()
	require.NotSame(t, first, second)

	model.Update(ctrlPgUp)

	require.Same(t, first, model.sessions.Selected())
	require.Equal(t, layoutSession, model.layout)

	model.Update(ctrlPgDown)

	require.Same(t, second, model.sessions.Selected())
	require.Equal(t, layoutSession, model.layout)
}

// In this test we check that the switch keys do nothing in the split layout, where the host list has the keyboard.
// User steps:
// 1) the user opens two sessions;
// 2) presses ctrl+b to show the host list;
// 3) presses ctrl+pgup and ctrl+pgdown.
// Expected:
// 1) the selected session does not change;
// 2) the layout does not change.
func TestModel_Update_SwitchSession_IgnoredInSplit(t *testing.T) {
	model := newMockModelWithSession(t)
	model.Update(newMockSSHConnectMsg())
	selected := model.sessions.Selected()
	model.Update(ctrlB)
	require.Equal(t, layoutSplit, model.layout)

	model.Update(ctrlPgUp)
	model.Update(ctrlPgDown)

	require.Same(t, selected, model.sessions.Selected())
	require.Equal(t, layoutSplit, model.layout)
}

// In this test we check that a click on a title switches the session in the session layout, and does
// nothing in the split layout, where the host list receives the mouse events.
// User steps:
// 1) the user opens two sessions, the second one is selected;
// 2) clicks the first title;
// 3) presses ctrl+b to show the host list;
// 4) clicks the second title.
// Expected:
// 1) after step 2 the first session is selected;
// 2) after step 4 the first session stays selected.
func TestModel_Update_ClickTitle(t *testing.T) {
	model := newMockModelWithSession(t)
	model.appState.MouseEnabled = true
	first := model.sessions.Selected()
	model.Update(newMockSSHConnectMsg())
	second := model.sessions.Selected()
	require.NotSame(t, first, second)
	titleX := func(title string) int {
		return strings.Index(ansi.Strip(strings.Split(model.View().Content, "\n")[0]), title)
	}

	firstTitleX := titleX("mock title")
	secondTitleX := titleX("localhost")

	model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: firstTitleX, Y: 0})

	require.Same(t, first, model.sessions.Selected())

	model.Update(ctrlB)
	model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: secondTitleX, Y: 0})

	require.Equal(t, layoutSplit, model.layout)
	require.Same(t, first, model.sessions.Selected())
}

// In this test we check that the switch keys do nothing when the embedded terminal is disabled.
// User steps:
// 1) the user starts the application with the embedded terminal disabled;
// 2) presses ctrl+pgup and ctrl+pgdown on the host list.
// Expected:
// 1) there are no sessions;
// 2) the host list stays on the screen.
func TestModel_Update_SwitchSession_EmbeddedTerminalDisabled(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	loadSidebar(&model)

	require.NotPanics(t, func() {
		model.Update(ctrlPgUp)
		model.Update(ctrlPgDown)
	})

	require.False(t, model.sessions.HasSessions())
	require.Equal(t, layoutSidebar, model.layout)
}

// In this test we check that ctrl+b shows the sidebar beside the session, and that
// ctrl+b again returns to the full screen session.
func TestModel_Update_ToggleSplit(t *testing.T) {
	model := newMockModelWithSession(t)

	model.Update(ctrlB)

	require.Equal(t, layoutSplit, model.layout)
	require.NotNil(t, model.splitView)

	model.Update(ctrlB)

	require.Equal(t, layoutSession, model.layout)
	require.Nil(t, model.splitView)
	require.True(t, model.sessions.HasSessions())
}

// In this test we check that a custom session_toggle_sidebar keybinding toggles the sidebar,
// and that the overridden default (ctrl+b) is no longer intercepted by the root model.
// User steps:
// 1) the user configures session_toggle_sidebar to ctrl+g and opens a session;
// 2) presses ctrl+b (old default);
// 3) presses ctrl+g (custom key);
// 4) presses ctrl+g again.
// Expected:
// 1) after step 2 layout stays layoutSession (ctrl+b is forwarded to the session);
// 2) after step 3 layout changes to layoutSplit;
// 3) after step 4 layout returns to layoutSession.
func TestModel_Update_ToggleSplit_CustomKeybinding(t *testing.T) {
	custom := keybindings.Default()
	custom.SessionToggleSidebar = "ctrl+g"
	keybindings.Set(custom)
	t.Cleanup(func() {
		keybindings.Set(keybindings.Default())
	})

	model := newMockModelWithSession(t)
	ctrlG := tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}

	model.Update(ctrlB)
	require.Equal(t, layoutSession, model.layout)
	require.Nil(t, model.splitView)

	model.Update(ctrlG)
	require.Equal(t, layoutSplit, model.layout)
	require.NotNil(t, model.splitView)

	model.Update(ctrlG)
	require.Equal(t, layoutSession, model.layout)
	require.Nil(t, model.splitView)
}

// In this test we check that ctrl+b does not open the split layout when there is no session
// or when the embedded terminal is disabled.
func TestModel_Update_ToggleSplit_Unavailable(t *testing.T) {
	// In this subtest we check that without a session ctrl+b is not intercepted, so the sidebar
	// receives it and the layout does not change.
	t.Run("There is no session", func(t *testing.T) {
		model := newMockModelWithSession(t)
		model.closeSession()

		model.Update(ctrlB)

		// The key belongs to the sidebar.
		require.Equal(t, layoutSidebar, model.layout)
		require.Equal(t, 1, countLogs(model, "Keyboard event: 'ctrl+b'"))
	})

	// In this subtest we check that with the embedded terminal disabled ctrl+b does not open
	// the split layout.
	t.Run("The embedded terminal is disabled", func(t *testing.T) {
		model := newMockModelWithSession(t)
		model.appState.EmbeddedTerminalEnabled = false

		model.Update(ctrlB)

		require.Equal(t, layoutSession, model.layout)
		require.Nil(t, model.splitView)
	})
}

// In this test we check how the root model behaves in the split layout: view, input events,
// Ctrl+C, other messages, resize, session end and connecting to another host.
func TestModel_Update_Split(t *testing.T) {
	setup := func(t *testing.T) *Model {
		model := newMockModelWithSession(t)
		model.Update(ctrlB)

		return model
	}

	// In this subtest we check that the split view renders both the sidebar and the session.
	t.Run("The view shows the sidebar and the session", func(t *testing.T) {
		model := setup(t)

		content := model.View().Content

		require.Contains(t, content, mockHostTitle)
		require.Contains(t, content, "mock session status")
	})

	// In this subtest we check that in the split layout keyboard events reach the sidebar.
	t.Run("The sidebar consumes input events", func(t *testing.T) {
		model := setup(t)

		require.True(t, isGroupListOpenKey(model))
		require.Equal(t, layoutSplit, model.layout)
	})

	// In this subtest we check that Ctrl+C is not intercepted in the split layout and quits
	// the application.
	t.Run("Ctrl+C quits the application", func(t *testing.T) {
		model := setup(t)

		_, cmd := model.Update(tea.KeyPressMsg{Mod: uv.ModCtrl, Code: 'c'})

		require.NotNil(t, cmd)
		require.Equal(t, tea.Quit(), cmd())
		require.True(t, model.sessions.HasSessions())
	})

	// In this subtest we check that a non-input message is delivered to the sidebar exactly once.
	t.Run("Other messages are delivered to the sidebar once", func(t *testing.T) {
		model := setup(t)

		model.Update(message.HostSelect{HostID: 7})

		require.Equal(t, 1, countLogs(model, "Active host id: 7"))
	})

	// In this subtest we check that a window size message keeps the full size in the app state,
	// while the sidebar is resized by the split view.
	t.Run("The root keeps the full size, the sidebar is resized", func(t *testing.T) {
		model := setup(t)

		model.Update(tea.WindowSizeMsg{Width: 100, Height: 50})

		require.Equal(t, 100, model.appState.Width)
		require.Equal(t, 50, model.appState.Height)
		require.LessOrEqual(t, lipgloss.Width(model.sidebar.View().Content), 100/2)
	})

	// In this subtest we check that when the session ends in the split layout, the root closes it,
	// drops the split view and shows the sidebar in full screen.
	t.Run("The session end returns to the sidebar", func(t *testing.T) {
		model := setup(t)
		session := model.sessions.Selected()

		endSession(model, session, 0)

		require.True(t, session.Closed())
		require.False(t, model.sessions.HasSessions())
		require.Nil(t, model.splitView)
		require.Equal(t, layoutSidebar, model.layout)
	})

	// In this subtest we check that connecting to another host from the split sidebar keeps the
	// old session running and opens the new one in full screen.
	t.Run("Connecting to another host opens the new session in full screen", func(t *testing.T) {
		model := setup(t)
		previous := model.sessions.Selected()

		model.Update(newMockSSHConnectMsg())

		require.False(t, previous.Closed())
		require.NotSame(t, previous, model.sessions.Selected())
		require.Nil(t, model.splitView)
		require.Equal(t, layoutSession, model.layout)
	})
}

// In this test we check that the split layout shows the top row above the session pane and that
// the divider spans the whole window height, also after the window is resized.
// User steps:
// 1) the user is connected to a host in a 80x24 window;
// 2) presses ctrl+b to open the sidebar;
// 3) resizes the window to 100x30.
// Expected after each step:
// 1) the first line has the session title without a divider symbol so the top bar looks continuous;
// 2) the divider is drawn on every remaining line and joins the sidebar footer border above the last line;
// 3) the view has the window height.
func TestModel_View_SplitTopRow(t *testing.T) {
	model := newMockModelWithSession(t)
	model.Update(ctrlB)

	assertSplit := func(height int) {
		t.Helper()

		lines := strings.Split(model.View().Content, "\n")
		require.Len(t, lines, height)
		require.Contains(t, lines[0], "mock title")
		require.False(t, strings.ContainsAny(lines[0], "│┼"))
		for i := 1; i < len(lines); i++ {
			require.Truef(t, strings.ContainsAny(lines[i], "│┼"), "no divider on line %d", i)
		}
		require.Contains(t, lines[height-2], "┼")
	}

	assertSplit(24)

	model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	assertSplit(30)
}

// In this test we check that closing the root model after the user quits stops the running session.
// User steps:
// 1) the user is connected to a host and opens the sidebar beside the session with ctrl+b;
// 2) the user quits the application, either with Ctrl+C or with an error;
// 3) the program loop ends and the UI start path closes the root model.
// Expected:
// 1) the quit command is returned;
// 2) the session is still running until the root model is closed;
// 3) the session is closed after the root model is closed;
// 4) closing the root model again does not fail.
func TestModel_Close_AfterQuit(t *testing.T) {
	quits := []struct {
		name string
		msg  tea.Msg
	}{
		{name: "Ctrl+C", msg: tea.KeyPressMsg{Mod: uv.ModCtrl, Code: 'c'}},
		{name: "Quit with error", msg: message.ExitWithError{Err: errors.New("mock error")}},
	}

	for _, tt := range quits {
		t.Run(tt.name, func(t *testing.T) {
			model := newMockModelWithSession(t)
			model.Update(ctrlB)
			session := model.sessions.Selected()

			_, cmd := model.Update(tt.msg)

			require.Equal(t, tea.Quit(), cmd())
			require.False(t, session.Closed())

			model.Close()

			require.True(t, session.Closed())
			require.False(t, model.sessions.HasSessions())
			require.NotPanics(t, model.Close)
		})
	}
}

// In this test we check that closing the root model is safe when there is no session,
// for instance, when the embedded terminal is disabled.
// Scenario: create the root model without a session and close it twice.
// Expected: nothing panics.
func TestModel_Close_NoSessions(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})

	require.NotPanics(t, model.Close)
	require.NotPanics(t, model.Close)
}

// In this test we check that in the split layout the user can open the group list with "z",
// select a group with Enter and return to the host list, while the session stays open.
func TestModel_Update_Split_SelectGroup(t *testing.T) {
	model := newMockModelWithSession(t)
	session := model.sessions.Selected()
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model.Update(ctrlB)
	// "z" opens the group list in the sidebar, the session stays open.
	_, cmd := model.Update(tea.KeyPressMsg{Code: 'z'})
	require.Equal(t, message.ViewGroupListOpen{}, cmd())
	model.Update(message.ViewGroupListOpen{})
	require.Equal(t, state.ViewGroupList, model.appState.CurrentView)
	require.Equal(t, layoutSplit, model.layout)

	// Enter selects the group and returns to the host list.
	model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	var msgs []tea.Msg
	testutils.CmdToMessage(cmd, &msgs)
	require.Equal(t, []tea.Msg{
		message.GroupSelect{Name: "Group 1"},
		message.ViewGroupListClose{},
	}, msgs)
	for _, msg := range msgs {
		model.Update(msg)
	}

	require.Equal(t, state.ViewHostList, model.appState.CurrentView)
	require.Equal(t, layoutSplit, model.layout)
	require.Same(t, session, model.sessions.Selected())
	require.False(t, session.Closed())
}

// In this test we check that in the split layout pressing "q" on the host list asks whether
// to close the application, any other key cancels, and "Y" quits.
func TestModel_Update_Split_Quit(t *testing.T) {
	model := newMockModelWithSession(t)
	model.Update(ctrlB)

	// "q" asks for confirmation.
	_, cmd := model.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	require.Nil(t, cmd)
	require.Equal(t, layoutSplit, model.layout)

	// Any key but "y" cancels the question.
	model.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	_, cmd = model.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	require.Nil(t, cmd)

	// "Y" confirms the question.
	_, cmd = model.Update(tea.KeyPressMsg{Code: 'Y', Text: "Y"})
	require.NotNil(t, cmd)
	require.Equal(t, tea.Quit(), cmd())
}

// In this test we check that in the split layout the user can open and close the host edit
// form, that the form fits the left half of the screen and that the session stays open.
func TestModel_Update_Split_EditHost(t *testing.T) {
	model := newMockModelWithSession(t)
	session := model.sessions.Selected()
	model.Update(ctrlB)

	// Open the edit form from the sidebar.
	model.Update(message.ViewHostEditOpen{HostID: 1})
	require.Equal(t, state.ViewEditItem, model.appState.CurrentView)
	require.Equal(t, layoutSplit, model.layout)

	// The form is rendered and then the terminal size is sent by the command returned from the update.
	model.View()
	model.Update(tea.WindowSizeMsg{Width: model.appState.Width, Height: model.appState.Height})
	// The form must fit the left half of the screen.
	leftWidth := model.appState.Width / 2
	require.LessOrEqual(t, lipgloss.Width(model.sidebar.View().Content), leftWidth)

	model.Update(message.ViewHostEditClose{})

	require.Equal(t, state.ViewHostList, model.appState.CurrentView)
	require.Equal(t, layoutSplit, model.layout)
	require.Same(t, session, model.sessions.Selected())
}

// In this test we check that the root model returns the error from the exit message.
func TestModel_ExitError(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	require.NoError(t, model.ExitError())

	model.Update(message.ExitWithError{Err: errors.New("mock error")})
	require.EqualError(t, model.ExitError(), "mock error")
}

func MockAppState() *state.State {
	return &state.State{}
}
