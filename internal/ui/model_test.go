package ui

import (
	"context"
	"errors"
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/constant"
	hostModel "github.com/grafviktor/goto/internal/model/host"
	"github.com/grafviktor/goto/internal/model/sshconfig"
	"github.com/grafviktor/goto/internal/state"
	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
	"github.com/grafviktor/goto/internal/ui/component/sshsession"
	"github.com/grafviktor/goto/internal/ui/message"
)

// In this test we check that the root model returns itself from Update, not the sidebar,
// because the program must keep the root model.
func TestMainModel_Update_ReturnsRootModel(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})

	updated, _ := model.Update(message.GroupListLoadComplete{GroupCount: 0})

	// The sidebar is an implementation detail, the program must keep the root model.
	require.Same(t, &model, updated)
}

// In this test we check that a window size message updates the app state size and sizes
// the viewport, and that the next message resizes the existing viewport.
func TestMainModel_Update_WindowSizeMsg(t *testing.T) {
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
func TestMainModel_View(t *testing.T) {
	const expectedContent = "mock host list"

	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	model.sidebar.modelHostList = modelFunc{
		init:   func() tea.Cmd { return nil },
		update: func(_ tea.Msg) (tea.Model, tea.Cmd) { return nil, nil },
		view:   func() tea.View { return tea.NewView(expectedContent) },
	}
	// There will be no output without setting proper size of the viewport.
	// The first viewport is sized from the app state, see Update.
	model.appState.Width = len(expectedContent)
	model.appState.Height = 1
	model.updateViewPort(len(expectedContent), 1)

	view := model.View()

	require.Equal(t, expectedContent, view.Content)
	require.True(t, view.AltScreen)
}

// In this test we check the mouse mode: it is enabled when the setting is on, and also
// when the session is shown in full screen, otherwise it is off.
func TestMainModel_mouseMode(t *testing.T) {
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
			Address:       "localhost",
			SSHHostConfig: &sshconfig.Config{Hostname: "localhost"},
		},
	}
}

// In this test we check that connecting with the embedded terminal creates a session
// and switches the layout to the full screen session.
func TestMainModel_dispatchProcessSSHConnectWithEmbeddedTerminal(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)

	cmd := model.dispatchProcessSSHConnectWithEmbeddedTerminal(newMockSSHConnectMsg())

	require.Equal(t, "OutputMsg", reflect.TypeOf(cmd()).Name())
	require.NotNil(t, model.session)
	require.Equal(t, layoutSession, model.layout)
}

// In this test we check who handles the SSH connect message: the root model opens the session
// when the embedded terminal is enabled, otherwise the sidebar runs the OS terminal.
func TestMainModel_Update_RunProcessSSHConnect(t *testing.T) {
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
			name:             "Embedded terminal is disabled, the sidebar runs the OS terminal",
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
			require.Equal(t, tt.embeddedTerminal, model.session != nil)
		})
	}
}

// In this test we check that connecting to a host while a session is open closes the old
// session and opens a new one.
func TestMainModel_Update_RunProcessSSHConnect_ClosesPreviousSession(t *testing.T) {
	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	t.Cleanup(model.closeSession)

	model.dispatchProcessSSHConnectWithEmbeddedTerminal(newMockSSHConnectMsg())
	previous := model.session

	model.Update(newMockSSHConnectMsg())

	require.True(t, previous.Closed())
	require.NotSame(t, previous, model.session)
	require.Equal(t, layoutSession, model.layout)
}

// newMockModelWithSession creates the root model, which has a running session in the full screen layout.
func newMockModelWithSession(t *testing.T) *MainModel {
	t.Helper()

	appState := MockAppState()
	appState.EmbeddedTerminalEnabled = true
	appState.Width, appState.Height = 80, 24
	appState.Logger = &mocklogger.Logger{}
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	model.updateViewPort(appState.Width, appState.Height)

	session, err := sshsession.New(appState.Width, appState.Height, &mocklogger.Logger{}, "sleep", "30")
	require.NoError(t, err)
	session.SetStatus("mock session status")
	model.session = &session
	model.layout = layoutSession
	t.Cleanup(model.closeSession)
	// Init starts the goroutine which forwards the key presses to the process. Without it, sending a key blocks.
	_ = model.session.Init()

	return &model
}

// newCountingModel creates a model which counts the messages it receives.
func newCountingModel(calls *int) tea.Model {
	var m modelFunc
	m = modelFunc{
		init: func() tea.Cmd { return nil },
		update: func(_ tea.Msg) (tea.Model, tea.Cmd) {
			*calls++
			return m, nil
		},
		view: func() tea.View { return tea.NewView("mock host list") },
	}

	return m
}

// In this test we check that the root view shows the session in the session layout
// and the sidebar in the sidebar layout.
func TestMainModel_View_Session(t *testing.T) {
	model := newMockModelWithSession(t)
	var hostListCalls int
	model.sidebar.modelHostList = newCountingModel(&hostListCalls)

	require.Contains(t, model.View().Content, "mock session status")
	require.NotContains(t, model.View().Content, "mock host list")

	model.layout = layoutSidebar

	require.Contains(t, model.View().Content, "mock host list")
	require.NotContains(t, model.View().Content, "mock session status")
}

// In this test we check which component receives keyboard and mouse events: the session
// in the session layout, the sidebar in the sidebar layout.
func TestMainModel_Update_InputEvent(t *testing.T) {
	ctrlC := tea.KeyPressMsg{Mod: uv.ModCtrl, Code: 'c'}

	// In this subtest we check that in the session layout keyboard and mouse events go to the
	// session only, and that Ctrl+C does not quit the application.
	t.Run("The session consumes input, the sidebar does not receive it", func(t *testing.T) {
		model := newMockModelWithSession(t)
		var hostListCalls int
		model.sidebar.modelHostList = newCountingModel(&hostListCalls)

		// Ctrl+C belongs to the session, it must not quit the application.
		_, cmd := model.Update(ctrlC)
		if cmd != nil {
			require.NotEqual(t, tea.Quit(), cmd())
		}
		model.Update(tea.MouseClickMsg{})

		require.Zero(t, hostListCalls)
	})

	// In this subtest we check that in the sidebar layout events go to the sidebar,
	// and that Ctrl+C quits the application.
	t.Run("The sidebar consumes input when there is no session layout", func(t *testing.T) {
		model := newMockModelWithSession(t)
		var hostListCalls int
		model.sidebar.modelHostList = newCountingModel(&hostListCalls)
		model.layout = layoutSidebar

		model.Update(tea.KeyPressMsg{Code: 'a'})
		require.Equal(t, 1, hostListCalls)

		_, cmd := model.Update(ctrlC)
		require.Equal(t, tea.Quit(), cmd())
	})
}

// In this test we check that the sidebar receives non-input messages, such as a window size,
// even when the session is shown in full screen, and that the session stays open.
func TestMainModel_Update_NonInputEvent(t *testing.T) {
	model := newMockModelWithSession(t)
	var hostListCalls int
	model.sidebar.modelHostList = newCountingModel(&hostListCalls)

	// The sidebar receives messages even when it is hidden.
	model.Update(tea.WindowSizeMsg{Width: 100, Height: 50})

	require.Equal(t, 1, hostListCalls)
	require.NotNil(t, model.session)
	require.Equal(t, layoutSession, model.layout)
}

// In this test we check that when the session ends, with success or with an error, the root
// model closes it, returns to the sidebar layout and the sidebar shows the result.
func TestMainModel_Update_SessionEnd(t *testing.T) {
	tests := []struct {
		name         string
		msg          tea.Msg
		expectedView state.View
		expectedText string
	}{
		{
			name:         "Session ends gracefully",
			msg:          message.RunProcessSuccess{ProcessType: constant.ProcessTypeSSHConnect},
			expectedView: state.ViewHostList,
		},
		{
			name: "Session ends with an error",
			msg: message.RunProcessErrorOccurred{
				ProcessType: constant.ProcessTypeSSHConnect,
				StdErr:      "mock error",
			},
			expectedView: state.ViewMessage,
			expectedText: "mock error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := newMockModelWithSession(t)
			session := model.session

			model.Update(tt.msg)

			require.True(t, session.Closed())
			require.Nil(t, model.session)
			require.Equal(t, layoutSidebar, model.layout)
			require.Equal(t, tt.expectedView, model.appState.CurrentView)
			require.Equal(t, tt.expectedText, model.sidebar.viewMessageContent)
		})
	}
}

// In this test we check that the end of another process, such as ssh-copy-id, does not close
// the running session.
func TestMainModel_Update_OtherProcessEndKeepsSession(t *testing.T) {
	model := newMockModelWithSession(t)

	model.Update(message.RunProcessSuccess{ProcessType: constant.ProcessTypeSSHCopyID})

	require.NotNil(t, model.session)
	require.False(t, model.session.Closed())
	require.Equal(t, layoutSession, model.layout)
}

var ctrlB = tea.KeyPressMsg{Mod: uv.ModCtrl, Code: 'b'}

// In this test we check that ctrl+b shows the sidebar beside the session, and that
// ctrl+b again returns to the full screen session.
func TestMainModel_Update_ToggleSplit(t *testing.T) {
	model := newMockModelWithSession(t)

	model.Update(ctrlB)

	require.Equal(t, layoutSplit, model.layout)
	require.NotNil(t, model.splitView)

	model.Update(ctrlB)

	require.Equal(t, layoutSession, model.layout)
	require.Nil(t, model.splitView)
	require.NotNil(t, model.session)
}

// In this test we check that ctrl+b does not open the split layout when there is no session
// or when the embedded terminal is disabled.
func TestMainModel_Update_ToggleSplit_Unavailable(t *testing.T) {
	// In this subtest we check that without a session ctrl+b is not intercepted, so the sidebar
	// receives it and the layout does not change.
	t.Run("There is no session", func(t *testing.T) {
		model := newMockModelWithSession(t)
		model.closeSession()
		var hostListCalls int
		model.sidebar.modelHostList = newCountingModel(&hostListCalls)

		model.Update(ctrlB)

		// The key belongs to the sidebar.
		require.Equal(t, layoutSidebar, model.layout)
		require.Equal(t, 1, hostListCalls)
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
func TestMainModel_Update_Split(t *testing.T) {
	setup := func(t *testing.T) (*MainModel, *int) {
		model := newMockModelWithSession(t)
		var hostListCalls int
		model.sidebar.modelHostList = newCountingModel(&hostListCalls)
		model.Update(ctrlB)
		hostListCalls = 0

		return model, &hostListCalls
	}

	// In this subtest we check that the split view renders both the sidebar and the session.
	t.Run("The view shows the sidebar and the session", func(t *testing.T) {
		model, _ := setup(t)

		content := model.View().Content

		require.Contains(t, content, "mock host list")
		require.Contains(t, content, "mock session status")
	})

	// In this subtest we check that in the split layout keyboard and mouse events reach the sidebar.
	t.Run("The sidebar consumes input events", func(t *testing.T) {
		model, hostListCalls := setup(t)

		model.Update(tea.KeyPressMsg{Code: 'a'})
		model.Update(tea.MouseClickMsg{})

		require.Equal(t, 2, *hostListCalls)
		require.Equal(t, layoutSplit, model.layout)
	})

	// In this subtest we check that Ctrl+C is not intercepted in the split layout and quits
	// the application.
	t.Run("Ctrl+C quits the application", func(t *testing.T) {
		model, _ := setup(t)

		_, cmd := model.Update(tea.KeyPressMsg{Mod: uv.ModCtrl, Code: 'c'})

		require.NotNil(t, cmd)
		require.Equal(t, tea.Quit(), cmd())
		require.NotNil(t, model.session)
	})

	// In this subtest we check that a non-input message is delivered to the sidebar exactly once.
	t.Run("Other messages are delivered to the sidebar once", func(t *testing.T) {
		model, hostListCalls := setup(t)

		model.Update(message.HostSelect{HostID: 1})

		require.Equal(t, 1, *hostListCalls)
	})

	// In this subtest we check that a window size message keeps the full size in the app state,
	// while the sidebar is resized by the split view.
	t.Run("The root keeps the full size, the sidebar is resized", func(t *testing.T) {
		model, hostListCalls := setup(t)

		model.Update(tea.WindowSizeMsg{Width: 100, Height: 50})

		require.Equal(t, 100, model.appState.Width)
		require.Equal(t, 50, model.appState.Height)
		require.Equal(t, 1, *hostListCalls)
	})

	// In this subtest we check that when the session ends in the split layout, the root closes it,
	// drops the split view and shows the sidebar in full screen.
	t.Run("The session end returns to the sidebar", func(t *testing.T) {
		model, _ := setup(t)
		session := model.session

		model.Update(message.RunProcessSuccess{ProcessType: constant.ProcessTypeSSHConnect})

		require.True(t, session.Closed())
		require.Nil(t, model.session)
		require.Nil(t, model.splitView)
		require.Equal(t, layoutSidebar, model.layout)
	})

	// In this subtest we check that connecting to another host from the split sidebar closes the
	// old session and opens the new one in full screen.
	t.Run("Connecting to another host opens the new session in full screen", func(t *testing.T) {
		model, _ := setup(t)
		previous := model.session

		model.Update(newMockSSHConnectMsg())

		require.True(t, previous.Closed())
		require.NotSame(t, previous, model.session)
		require.Nil(t, model.splitView)
		require.Equal(t, layoutSession, model.layout)
	})
}

// In this test we check that in the split layout the user can open the group list with "z",
// select a group with Enter and return to the host list, while the session stays open.
func TestMainModel_Update_Split_SelectGroup(t *testing.T) {
	model := newMockModelWithSession(t)
	session := model.session
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model.Update(ctrlB)
	// Load hosts and groups, the commands of the session are not executed because they block.
	hostListCmd := model.sidebar.modelHostList.Init()
	var loaded []tea.Msg
	testutils.CmdToMessage(hostListCmd, &loaded)
	for _, msg := range loaded {
		model.Update(msg)
	}
	model.sidebar.modelGroupList.Init()
	model.appState.CurrentView = state.ViewHostList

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
	require.Same(t, session, model.session)
	require.False(t, session.Closed())
}

// In this test we check that in the split layout pressing "q" on the host list asks whether
// to close the application, any other key cancels, and "Y" quits.
func TestMainModel_Update_Split_Quit(t *testing.T) {
	model := newMockModelWithSession(t)
	var loaded []tea.Msg
	testutils.CmdToMessage(model.sidebar.modelHostList.Init(), &loaded)
	for _, msg := range loaded {
		model.Update(msg)
	}
	model.appState.CurrentView = state.ViewHostList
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
func TestMainModel_Update_Split_EditHost(t *testing.T) {
	model := newMockModelWithSession(t)
	session := model.session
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
	require.Same(t, session, model.session)
}

// In this test we check that the root model returns the error from the exit message.
func TestMainModel_ExitError(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	require.NoError(t, model.exitError())

	model.Update(message.ExitWithError{Err: errors.New("mock error")})
	require.EqualError(t, model.exitError(), "mock error")
}
