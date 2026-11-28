package ui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/state"
	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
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
		currentView  state.View
		expected     tea.MouseMode
	}{
		{
			name:         "Mouse is enabled in settings",
			mouseEnabled: true,
			currentView:  state.ViewHostList,
			expected:     tea.MouseModeCellMotion,
		},
		{
			name:         "Mouse is disabled, but the SSH session is shown",
			mouseEnabled: false,
			currentView:  state.ViewSSHSession,
			expected:     tea.MouseModeCellMotion,
		},
		{
			name:         "Mouse is disabled and there is no SSH session",
			mouseEnabled: false,
			currentView:  state.ViewHostList,
			expected:     tea.MouseModeNone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appState := MockAppState()
			appState.MouseEnabled = tt.mouseEnabled
			appState.CurrentView = tt.currentView
			model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})

			require.Equal(t, tt.expected, model.mouseMode())
		})
	}
}

func TestMainModel_ExitError(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	require.NoError(t, model.exitError())

	model.Update(message.ExitWithError{Err: errors.New("mock error")})
	require.EqualError(t, model.exitError(), "mock error")
}
