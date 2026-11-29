package ui

import (
	"context"
	"errors"
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"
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

func TestMainModel_Update_ReturnsRootModel(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})

	updated, _ := model.Update(message.GroupListLoadComplete{GroupCount: 0})

	// The sidebar is an implementation detail, the program must keep the root model.
	require.Same(t, &model, updated)
}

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

func TestMainModel_Update_InputEvent(t *testing.T) {
	ctrlC := tea.KeyPressMsg{Mod: uv.ModCtrl, Code: 'c'}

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

func TestMainModel_Update_OtherProcessEndKeepsSession(t *testing.T) {
	model := newMockModelWithSession(t)

	model.Update(message.RunProcessSuccess{ProcessType: constant.ProcessTypeSSHCopyID})

	require.NotNil(t, model.session)
	require.False(t, model.session.Closed())
	require.Equal(t, layoutSession, model.layout)
}

func TestMainModel_ExitError(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	require.NoError(t, model.exitError())

	model.Update(message.ExitWithError{Err: errors.New("mock error")})
	require.EqualError(t, model.exitError(), "mock error")
}
