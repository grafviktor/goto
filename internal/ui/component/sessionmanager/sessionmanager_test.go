package sessionmanager

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
	"github.com/grafviktor/goto/internal/ui/message"
)

// newManagerWithSession creates a session manager with one running session. The session is closed when the test ends.
func newManagerWithSession(t *testing.T) *Model {
	t.Helper()

	manager := New(&mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	manager.AddSession(80, 24, "mock status", "sleep", "30")
	require.True(t, manager.HasSessions())

	return manager
}

// In this test we check that a new manager has no sessions and can be used safely in that state.
// Scenario: create a manager, call every method without adding a session.
// Expected: nothing panics, the view is empty, there is no selected session.
func TestModel_Empty(t *testing.T) {
	manager := New(&mocklogger.Logger{})

	require.False(t, manager.HasSessions())
	require.Nil(t, manager.Selected())
	require.Empty(t, manager.View().Content)
	require.NotPanics(t, func() {
		manager.Focus()
		manager.Blur()
		manager.CloseAll()
		manager.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		manager.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	})
}

// In this test we check that a session is added to the list and selected.
// Scenario: add a session with a status text.
// Expected: the list has a session, it is selected and the manager renders it.
func TestModel_AddSession(t *testing.T) {
	manager := newManagerWithSession(t)

	require.NotNil(t, manager.Selected())
	require.Contains(t, manager.View().Content, "mock status")
}

// In this test we check that adding a session replaces the existing one, as only one session is supported.
// Scenario: add a session, then add another one.
// Expected: the first session is closed, the second one is selected and is the only one in the list.
func TestModel_AddSession_ReplacesExistingSession(t *testing.T) {
	manager := newManagerWithSession(t)
	previous := manager.Selected()

	manager.AddSession(80, 24, "second status", "sleep", "30")

	require.True(t, previous.Closed())
	require.NotSame(t, previous, manager.Selected())
	require.False(t, manager.Selected().Closed())
	require.Len(t, manager.sessions, 1)
	require.Contains(t, manager.View().Content, "second status")
}

// In this test we check that a session which cannot be started is reported and does not change the list.
// Scenario: add a session with an executable which does not exist.
// Expected: the returned command produces the SSH connect process error, the list is empty.
func TestModel_AddSession_Error(t *testing.T) {
	manager := New(&mocklogger.Logger{})

	cmd := manager.AddSession(80, 24, "status", "no_such_binary", "test")

	require.False(t, manager.HasSessions())
	require.NotNil(t, cmd)
	msg := cmd()
	require.Equal(t, "RunProcessErrorOccurred", reflect.TypeOf(msg).Name())
	errorMsg, _ := msg.(message.RunProcessErrorOccurred)
	require.Equal(t, constant.ProcessTypeSSHConnect, errorMsg.ProcessType)
	require.NotEmpty(t, errorMsg.StdErr)
}

// In this test we check that non-input messages reach the session.
// Scenario: send a window size message which is smaller than the initial size.
// Expected: the session is resized, so the rendered view has the new height.
func TestModel_Update_NonInputMessage(t *testing.T) {
	manager := newManagerWithSession(t)
	require.Equal(t, 24, lipgloss.Height(manager.View().Content))

	manager.Update(tea.WindowSizeMsg{Width: 60, Height: 20})

	require.Equal(t, 20, lipgloss.Height(manager.View().Content))
}

// In this test we check that Update returns the manager itself, because it is used as a child model.
// Scenario: send an input and a non-input message to the manager.
// Expected: both calls return the same manager.
func TestModel_Update_ReturnsManager(t *testing.T) {
	manager := newManagerWithSession(t)

	updated, _ := manager.Update(tea.MouseClickMsg{})
	require.Same(t, manager, updated)

	updated, _ = manager.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	require.Same(t, manager, updated)
}

// In this test we check that closing all sessions stops the process and empties the list.
// Scenario: add a session, close all, close all again.
// Expected: the session is closed, the list is empty and the second call does not fail.
func TestModel_CloseAll(t *testing.T) {
	manager := newManagerWithSession(t)
	session := manager.Selected()

	manager.CloseAll()

	require.True(t, session.Closed())
	require.False(t, manager.HasSessions())
	require.Nil(t, manager.Selected())
	require.NotPanics(t, manager.CloseAll)
}
