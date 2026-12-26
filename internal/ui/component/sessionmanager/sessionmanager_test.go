package sessionmanager

import (
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/grafviktor/termview"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/state"
	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
	"github.com/grafviktor/goto/internal/ui/component/session"
	"github.com/grafviktor/goto/internal/ui/keybindings"
	"github.com/grafviktor/goto/internal/ui/message"
)

// newManagerWithSession creates a session manager with one running session. The session is closed when the test ends.
func newManagerWithSession(t *testing.T) *Model {
	t.Helper()

	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "title", "mock status")
	require.True(t, manager.HasSessions())

	return manager
}

// In this test we check that a new manager has no sessions and can be used safely in that state.
// Scenario: create a manager, call every method without adding a session.
// Expected:
// 1) nothing panics;
// 2) the view is empty;
// 3) there is no selected session.
func TestModel_Empty(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})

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
// Expected:
// 1) the list has a session;
// 2) the session is selected;
// 3) the manager renders it.
func TestModel_AddSession(t *testing.T) {
	manager := newManagerWithSession(t)

	require.NotNil(t, manager.Selected())
	require.Contains(t, manager.View().Content, "mock status")
}

// addSession adds a session which runs until the test ends and returns it.
func addSession(t *testing.T, manager *Model, title, status string) *session.Model {
	t.Helper()

	shellCommand := testutils.Command("mock-shell")
	manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, title, shellCommand...)
	selected := manager.Selected()
	selected.SetStatus(status)

	return selected
}

// In this test we check that adding a session keeps the existing sessions running in the background.
// Scenario: add a session, then add another one.
// Expected:
// 1) the first session is still running;
// 2) the second one is selected and shown;
// 3) the list has both.
func TestModel_AddSession_KeepsExistingSession(t *testing.T) {
	manager := newManagerWithSession(t)
	previous := manager.Selected()

	addSession(t, manager, "title", "second status")

	require.False(t, previous.Closed())
	require.NotSame(t, previous, manager.Selected())
	require.False(t, manager.Selected().Closed())
	require.Len(t, manager.sessions, 2)
	require.Same(t, previous, manager.sessions[0])
	require.Same(t, manager.Selected(), manager.sessions[1])
	require.Contains(t, manager.View().Content, "second status")
	require.NotContains(t, manager.View().Content, "mock status")
}

// In this test we check that the same host can be opened twice, and that the sessions are independent.
// Scenario: add two sessions with the same title and command.
// Expected:
// 1) the sessions are different;
// 2) each keeps its own status line.
func TestModel_AddSession_SameHostTwice(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)

	first := addSession(t, manager, "host", "first status")
	second := addSession(t, manager, "host", "second status")

	require.NotSame(t, first, second)
	require.NotEqual(t, first.ID(), second.ID())
	require.Contains(t, manager.View().Content, "second status")
}

// In this test we check that a session which cannot be started is reported and does not change the list.
// Scenario: add a session with an executable which does not exist.
// Expected:
// 1) the returned command produces the SSH connect process error;
// 2) the list is empty.
func TestModel_AddSession_Error(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})

	cmd := manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "title", "no_such_binary", "test")

	require.False(t, manager.HasSessions())
	require.NotNil(t, cmd)
	msg := cmd()
	require.Equal(t, "RunProcessErrorOccurred", reflect.TypeOf(msg).Name())
	errorMsg, _ := msg.(message.RunProcessErrorOccurred)
	require.Equal(t, constant.ProcessTypeSSHConnect, errorMsg.ProcessType)
	require.NotEmpty(t, errorMsg.StdErr)
}

// In this test we check that a session which cannot be started reports the process type it was started with.
// Scenario: add a session with ProcessTypeSSHCopyID and an executable which does not exist.
// Expected: the returned error message has ProcessTypeSSHCopyID.
func TestModel_AddSession_Error_ReportsProcessType(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})

	cmd := manager.AddSession(80, 24, constant.ProcessTypeSSHCopyID, "title", "no_such_binary", "test")

	require.False(t, manager.HasSessions())
	require.NotNil(t, cmd)
	errorMsg, ok := cmd().(message.RunProcessErrorOccurred)
	require.True(t, ok)
	require.Equal(t, constant.ProcessTypeSSHCopyID, errorMsg.ProcessType)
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
// Expected:
// 1) the session is closed;
// 2) the list is empty;
// 3) the second call does not fail.
func TestModel_CloseAll(t *testing.T) {
	manager := newManagerWithSession(t)
	session := manager.Selected()

	manager.CloseAll()

	require.True(t, session.Closed())
	require.False(t, manager.HasSessions())
	require.Nil(t, manager.Selected())
	require.NotPanics(t, manager.CloseAll)
}

// In this test we check that the top row shows the title above the terminal.
// Scenario: add a session with a title which differs from the status text.
// Expected:
// 1) the first line is the title;
// 2) the first line has no border;
// 3) the terminal follows;
// 4) the whole view keeps the requested height.
func TestModel_View_TopRow(t *testing.T) {
	manager := newManagerWithSession(t)

	content := manager.View().Content
	lines := strings.Split(content, "\n")

	require.Contains(t, lines[0], "title")
	require.NotContains(t, lines[0], "─")
	require.NotContains(t, lines[1], "title")
	require.Equal(t, 24, lipgloss.Height(content))
}

// In this test we check that a long title is truncated and does not wrap.
// Scenario: add a session with a title which is wider than the window, then make the window narrower.
// Expected:
// 1) the view height does not change;
// 2) the top row is not wider than the window.
func TestModel_View_TopRow_TruncatesLongTitle(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	longTitle := strings.Repeat("a long title ", 10)
	manager.AddSession(40, 24, constant.ProcessTypeSSHConnect, longTitle, testutils.Command("mock-shell")...)

	require.Equal(t, 24, lipgloss.Height(manager.View().Content))
	topRow := strings.Split(manager.View().Content, "\n")[0]
	require.Equal(t, 40, lipgloss.Width(topRow))

	manager.Update(tea.WindowSizeMsg{Width: 30, Height: 24})

	content := manager.View().Content
	require.Equal(t, 24, lipgloss.Height(content))
	topRow = strings.Split(content, "\n")[0]
	require.Equal(t, 30, lipgloss.Width(topRow))
	require.Contains(t, topRow, "a long")
}

// In this test we check that the top row height is subtracted from the height of the session.
// Scenario: add a session and resize the window several times.
// Expected: the rendered height always equals the window height, so the status line stays at the bottom.
func TestModel_Update_WindowSizeMsg_TopRowHeight(t *testing.T) {
	manager := newManagerWithSession(t)

	for _, height := range []int{24, 10, 40} {
		manager.Update(tea.WindowSizeMsg{Width: 80, Height: height})

		lines := strings.Split(manager.View().Content, "\n")
		require.Len(t, lines, height)
		require.Contains(t, lines[len(lines)-1], "ctrl+b sidebar • ctrl+pgup/ctrl+pgdown tabs")
	}
}

// In this test we check that the status bar displays configured keybindings instead of hardcoded defaults,
// and restores the configured hints after a temporary notice clears.
// User steps:
// 1) the user configures custom sidebar and tab-switching keybindings and opens a session;
// 2) views the status bar;
// 3) a temporary notice clears.
// Expected: 2) and 3) the status bar shows the custom keybinding labels and not the old defaults.
func TestModel_View_CustomKeybindingHints(t *testing.T) {
	custom := &keybindings.Keybindings{
		SessionToggleSidebar: "ctrl+g",
		SessionPreviousTab:   "ctrl+p",
		SessionNextTab:       "ctrl+n",
	}
	keybindings.Set(custom)
	t.Cleanup(func() {
		keybindings.Set(keybindings.Default())
	})

	manager := newManagerWithSession(t)
	manager.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	lines := strings.Split(manager.View().Content, "\n")
	require.Contains(t, lines[len(lines)-1], "ctrl+g sidebar • ctrl+p/ctrl+n tabs")
	require.NotContains(t, lines[len(lines)-1], "ctrl+b")

	manager.notice = "temporary notice"
	manager.Update(clearNoticeMsg{})
	lines = strings.Split(manager.View().Content, "\n")
	require.Contains(t, lines[len(lines)-1], "ctrl+g sidebar • ctrl+p/ctrl+n tabs")
}

// In this test we check that the cursor is moved down by the height of the top row.
// Scenario: add a session and compare the cursor of the manager with the cursor of the session.
// Expected:
// 1) the Y position of the manager cursor is greater by the top row height;
// 2) X is the same.
func TestModel_View_CursorShift(t *testing.T) {
	manager := newManagerWithSession(t)
	sessionCursor := manager.Selected().View().Cursor
	require.NotNil(t, sessionCursor)

	cursor := manager.View().Cursor

	require.NotNil(t, cursor)
	require.Equal(t, sessionCursor.X, cursor.X)
	require.Equal(t, sessionCursor.Y+manager.topRowHeight(), cursor.Y)
}

// newManagerWithOutput creates a manager with a session which prints three lines (AAA, BBB, CCC) and waits.
// It returns when the lines are rendered. The session is closed when the test ends.
// The window is 80x24, so the top row is on the screen line 0, "AAA" on the line 1, "BBB" on the line 2.
func newManagerWithOutput(t *testing.T) *Model {
	t.Helper()

	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	printfCommand := testutils.Command("mock-printf", "AAA\nBBB\nCCC\n")
	cmd := manager.AddSession(
		80,
		24,
		constant.ProcessTypeSSHConnect,
		"title",
		printfCommand...,
	)

	// Each command waits for the next chunk of the process output.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for cmd != nil && !strings.Contains(manager.View().Content, "CCC") {
			_, cmd = manager.Update(cmd())
		}
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the session output was not rendered")
	}

	return manager
}

// dragMouse selects text with the left button, from (x1, y) to (x2, y) in the screen coordinates.
// It returns the command produced by releasing the button.
func dragMouse(manager *Model, x1, x2, y int) tea.Cmd {
	manager.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x1, Y: y})
	manager.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x2, Y: y})
	_, cmd := manager.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x2, Y: y})

	return cmd
}

// In this test we check that the mouse selection hits the line under the pointer, as the top row shifts the terminal.
// User steps:
// 1) the terminal shows AAA, BBB, CCC below the top row;
// 2) the user drags the pointer over BBB.
// Expected: the selected text is BBB only, not the line above or below it.
func TestModel_Update_MouseBelowTopRow(t *testing.T) {
	manager := newManagerWithOutput(t)

	cmd := dragMouse(manager, 0, 2, 2)

	require.NotNil(t, cmd)
	selected, ok := cmd().(termview.TextSelectedMsg)
	require.True(t, ok)
	require.Equal(t, "BBB", selected.Text)
}

// In this test we check that clicks on the top row do not reach the session.
// User steps:
// 1) the user presses the left button on the top row, drags the pointer and releases it.
// Expected:
// 1) the session gets no mouse events;
// 2) no text is selected;
// 3) no command is returned.
func TestModel_Update_MouseOnTopRow(t *testing.T) {
	manager := newManagerWithOutput(t)

	cmd := dragMouse(manager, 0, 5, 0)

	require.Nil(t, cmd)
}

// In this test we check that mouse events on the status line are still ignored by the session.
// User steps:
// 1) the user presses the left button on the last line of the window, drags the pointer and releases it.
// Expected:
// 1) the session gets no selection;
// 2) no command is returned.
func TestModel_Update_MouseInStatusArea(t *testing.T) {
	manager := newManagerWithOutput(t)

	cmd := dragMouse(manager, 0, 5, 23)

	require.Nil(t, cmd)
}

// In this test we check that a session which cannot be started leaves the running sessions untouched.
// Scenario: add a session, then try to add a session with an executable which does not exist.
// Expected:
// 1) the process error is returned;
// 2) the first session is running, selected and focused;
// 3) the list is not changed.
func TestModel_AddSession_ErrorKeepsExistingSessions(t *testing.T) {
	manager := newManagerWithSession(t)
	existing := manager.Selected()

	cmd := manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "title", "no_such_binary", "test")

	require.NotNil(t, cmd)
	_, isError := cmd().(message.RunProcessErrorOccurred)
	require.True(t, isError)
	require.Len(t, manager.sessions, 1)
	require.Same(t, existing, manager.Selected())
	require.False(t, existing.Closed())
	require.Contains(t, manager.View().Content, "mock status")
}

// stripANSI returns the text without the escape sequences, so the tests compare the text only.
func stripANSI(text string) string {
	return ansi.Strip(text)
}

// In this test we check that the top row shows all titles in the order in which sessions were started.
// Scenario: add three sessions with different titles.
// Expected:
// 1) the first line contains all titles in the start order;
// 2) the view height is not changed.
func TestModel_View_TopRow_AllTitles(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "alpha", "status")
	addSession(t, manager, "beta", "status")
	addSession(t, manager, "gamma", "status")

	content := manager.View().Content
	topRow := stripANSI(strings.Split(content, "\n")[0])

	require.Contains(t, topRow, "alpha")
	require.Less(t, strings.Index(topRow, "alpha"), strings.Index(topRow, "beta"))
	require.Less(t, strings.Index(topRow, "beta"), strings.Index(topRow, "gamma"))
	require.Equal(t, 80, lipgloss.Width(topRow))
	require.Equal(t, 24, lipgloss.Height(content))
}

// In this test we check that the selected title looks different from the others.
// Scenario: add two sessions, so the second one is selected.
// Expected:
// 1) the rendered titles differ in style;
// 2) the same text rendered without a selection is plain.
func TestModel_View_TopRow_SelectedTitleStyle(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "alpha", "status")
	addSession(t, manager, "beta", "status")

	topRow := strings.Split(manager.View().Content, "\n")[0]

	require.Contains(t, topRow, manager.styles.title.Render("alpha"))
	require.Contains(t, topRow, manager.styles.selectedTitle.Render("beta"))
	require.NotEqual(t, manager.styles.title.Render("beta"), manager.styles.selectedTitle.Render("beta"))
}

// In this test we check that only the selected session receives the keyboard input.
// Scenario: add two sessions which echo typed input, type "x" and look at the sessions.
// Expected: the character is echoed by the second (selected) session only.
func TestModel_Update_KeyGoesToSelectedSession(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	shellCommand := testutils.Command("mock-shell")
	manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "first", shellCommand...)
	first := manager.Selected()
	secondCmd := manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "second", shellCommand...)
	second := manager.Selected()

	manager.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})

	waitForText(t, second, secondCmd, "x")
	// The first session is blurred, so it has no echo of the input.
	require.NotContains(t, first.View().Content, "x")
}

// waitForText runs the session commands until the session shows the text.
func waitForText(t *testing.T, s *session.Model, cmd tea.Cmd, text string) {
	t.Helper()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for cmd != nil && !strings.Contains(stripANSI(s.View().Content), text) {
			_, cmd = s.Update(cmd())
		}
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("the session did not show %q", text)
	}
}

// In this test we check that the mouse events go to the selected session only.
// Scenario: add two sessions, the second one is selected, drag the pointer over the first line of the terminal.
// Expected:
// 1) the Y coordinate is shifted by the top row;
// 2) the selected session reports the selection.
func TestModel_Update_MouseGoesToSelectedSession(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	// The first session prints nothing, so a selection routed to it would be empty.
	shellCommand := testutils.Command("mock-shell")
	manager.AddSession(
		80,
		24,
		constant.ProcessTypeSSHConnect,
		"first",
		shellCommand...,
	)
	printfCommand := testutils.Command("mock-printf", "BBB\n")
	secondCmd := manager.AddSession(
		80,
		24,
		constant.ProcessTypeSSHConnect,
		"second",
		printfCommand...,
	)
	waitForText(t, manager.Selected(), secondCmd, "BBB")

	cmd := dragMouse(manager, 0, 2, 1)

	require.NotNil(t, cmd)
	selected, ok := cmd().(termview.TextSelectedMsg)
	require.True(t, ok)
	require.Equal(t, "BBB", selected.Text)
}

// In this test we check that a window size message reaches all sessions, including the background ones.
// Scenario: add two sessions and send a smaller window size.
// Expected: the background session is resized as well, without the top row and the status line.
func TestModel_Update_WindowSizeReachesAllSessions(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "first", "status")
	addSession(t, manager, "second", "status")

	manager.Update(tea.WindowSizeMsg{Width: 60, Height: 20})

	// The session gets the window height without the top row (1 line) and the status line (2 lines).
	require.Equal(t, 17, lipgloss.Height(first.View().Content))
	require.Equal(t, 20, lipgloss.Height(manager.View().Content))
}

// In this test we check that the cursor of the selected session is shifted by the top row when there are several sessions.
// Scenario: add two sessions and compare the manager cursor with the cursor of the selected session.
// Expected:
// 1) the Y position is greater by the top row height;
// 2) X is the same.
func TestModel_View_CursorShift_SeveralSessions(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "first", "status")
	addSession(t, manager, "second", "status")
	sessionCursor := manager.Selected().View().Cursor
	require.NotNil(t, sessionCursor)

	cursor := manager.View().Cursor

	require.NotNil(t, cursor)
	require.Equal(t, sessionCursor.X, cursor.X)
	require.Equal(t, sessionCursor.Y+manager.topRowHeight(), cursor.Y)
}

// closeSession simulates the end of the session by the terminal-closed message.
// It returns the command which reports the outcome.
func closeSession(manager *Model, s *session.Model) tea.Cmd {
	_, cmd := manager.Update(termview.ClosedMsg{ID: s.ID()})

	return cmd
}

// In this test we check which session is selected after the selected session ends.
// Scenario: add three sessions, then end the selected (last) session, the first one and the remaining first one.
// Expected:
// 1) the previous session is selected after the last one ends;
// 2) the new first one is selected after the first one ends;
// 3) the outcome message is returned each time;
// 4) the list is empty after the last one ends.
func TestModel_Update_SessionClosed_SelectedSession(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "first", "status")
	second := addSession(t, manager, "second", "status")
	third := addSession(t, manager, "third", "status")

	cmd := closeSession(manager, third)
	require.NotNil(t, cmd)
	require.Equal(t, message.RunProcessSuccess{ProcessType: constant.ProcessTypeSSHConnect}, cmd())
	require.Same(t, second, manager.Selected())

	closeSession(manager, first)
	require.Len(t, manager.sessions, 1)
	require.Same(t, second, manager.Selected())

	closeSession(manager, second)
	require.False(t, manager.HasSessions())
	require.Nil(t, manager.Selected())
}

// In this test we check that ending a background session does not change the selected one.
// Scenario: add two sessions, then end the first (background) session.
// Expected:
// 1) the selected session does not change;
// 2) its title stays in the top row;
// 3) the closed title is removed.
func TestModel_Update_SessionClosed_BackgroundSession(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "alpha", "status")
	addSession(t, manager, "beta", "status")
	selected := manager.Selected()

	closeSession(manager, first)

	require.Same(t, selected, manager.Selected())
	topRow := stripANSI(strings.Split(manager.View().Content, "\n")[0])
	require.Contains(t, topRow, "beta")
	require.NotContains(t, topRow, "alpha")
}

// In this test we check that a message for a session which is not in the list is ignored.
// Scenario: end a session, then deliver the closed message for the same session again.
// Expected:
// 1) the second message produces no command;
// 2) the list does not change.
func TestModel_Update_SessionClosed_UnknownSession(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "first", "status")
	addSession(t, manager, "second", "status")
	closeSession(manager, first)

	cmd := closeSession(manager, first)

	require.Nil(t, cmd)
	require.Len(t, manager.sessions, 1)
}

// topRowOf returns the first line of the view without the escape sequences.
func topRowOf(manager *Model) string {
	return stripANSI(strings.Split(manager.View().Content, "\n")[0])
}

// In this test we check that long titles are shortened, not wrapped, when several sessions are open.
// Scenario: add three sessions with long titles to a window which is 40 columns wide.
// Expected:
// 1) the top row is one line of exactly the window width;
// 2) the titles are shortened with an ellipsis;
// 3) the selected title is still recognisable by its beginning;
// 4) the view keeps the window height.
func TestModel_View_TopRow_ShortensLongTitles(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	manager.AddSession(40, 24, constant.ProcessTypeSSHConnect,
		"alpha-"+strings.Repeat("a", 40), testutils.Command("mock-shell")...)
	manager.AddSession(40, 24, constant.ProcessTypeSSHConnect,
		"beta-"+strings.Repeat("b", 40), testutils.Command("mock-shell")...)
	manager.AddSession(40, 24, constant.ProcessTypeSSHConnect,
		"gamma-"+strings.Repeat("c", 40), testutils.Command("mock-shell")...)

	content := manager.View().Content
	topRow := topRowOf(manager)

	require.Equal(t, 24, lipgloss.Height(content))
	require.Equal(t, 40, lipgloss.Width(topRow))
	require.Equal(t, 1, lipgloss.Height(topRow))
	require.Equal(t, 3, strings.Count(topRow, ellipsis))
	require.Contains(t, topRow, "alpha-")
	require.Contains(t, topRow, "beta-")
	require.Contains(t, topRow, "gamma-")
}

// In this test we check that titles which fit are not shortened.
// Scenario: add two sessions with short titles to a wide window.
// Expected:
// 1) both titles are shown in full;
// 2) there is no ellipsis.
func TestModel_View_TopRow_ShortTitlesAreNotShortened(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "alpha", "status")
	addSession(t, manager, "beta", "status")

	topRow := topRowOf(manager)

	require.Contains(t, topRow, "alpha")
	require.Contains(t, topRow, "beta")
	require.NotContains(t, topRow, ellipsis)
}

// In this test we check that many sessions do not break the layout.
// Scenario: add 12 sessions to a window which is 30 columns wide (the tab frames take 24 columns), then
// make the window so narrow that the tab frames do not fit.
// Expected:
// 1) in both cases the top row is one line of exactly the window width;
// 2) the view keeps the window height.
func TestModel_View_TopRow_ManySessions(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	shellCommand := testutils.Command("mock-shell")
	for i := range 12 {
		manager.AddSession(
			30,
			24,
			constant.ProcessTypeSSHConnect,
			"session number "+strings.Repeat("x", i),
			shellCommand...,
		)
	}

	require.Equal(t, 30, lipgloss.Width(topRowOf(manager)))
	require.Equal(t, 24, lipgloss.Height(manager.View().Content))

	manager.Update(tea.WindowSizeMsg{Width: 10, Height: 24})

	// The status line of a session is wider than the window, so check the top row itself.
	topRow := manager.topRowView()
	require.Equal(t, 10, lipgloss.Width(topRow))
	require.Equal(t, 1, lipgloss.Height(topRow))
	require.Equal(t, 24, lipgloss.Height(manager.View().Content))
}

// In this test we check that the window size and the number of sessions do not change the height of the view.
// User steps:
// 1) the user has one session;
// 2) opens a second and a third one with long titles;
// 3) makes the window narrower;
// 4) two sessions end.
// Expected after each step:
// 1) the top row is one line of the window width;
// 2) the view height equals the window height.
func TestModel_View_TopRow_HeightStaysSame(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	longTitle := strings.Repeat("a long title ", 5)
	first := addSession(t, manager, longTitle, "status")
	assertRow := func(width int) {
		t.Helper()

		require.Equal(t, width, lipgloss.Width(topRowOf(manager)))
		require.Equal(t, 24, lipgloss.Height(manager.View().Content))
	}
	assertRow(80)

	second := addSession(t, manager, longTitle, "status")
	third := addSession(t, manager, longTitle, "status")
	assertRow(80)

	manager.Update(tea.WindowSizeMsg{Width: 35, Height: 24})
	assertRow(35)

	closeSession(manager, second)
	closeSession(manager, third)
	assertRow(35)
	require.Same(t, first, manager.Selected())
}

// In this test we check that the cursor and the mouse still line up with the terminal when titles are shortened.
// Scenario: add two sessions with long titles to a narrow window, check the cursor shift and drag over the first line.
// Expected:
// 1) the cursor is one line lower than in the session;
// 2) the selection covers the first terminal line.
func TestModel_View_TopRow_ShortenedTitlesKeepAlignment(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	longTitle := strings.Repeat("a long title ", 5)
	shellCommand := testutils.Command("mock-shell")
	manager.AddSession(
		30,
		24,
		constant.ProcessTypeSSHConnect,
		longTitle,
		shellCommand...,
	)
	printfCommand := testutils.Command("mock-printf", "BBB\n")
	secondCmd := manager.AddSession(
		30,
		24,
		constant.ProcessTypeSSHConnect,
		longTitle,
		printfCommand...,
	)
	waitForText(t, manager.Selected(), secondCmd, "BBB")
	sessionCursor := manager.Selected().View().Cursor
	require.NotNil(t, sessionCursor)

	cursor := manager.View().Cursor
	cmd := dragMouse(manager, 0, 2, 1)

	require.NotNil(t, cursor)
	require.Equal(t, sessionCursor.Y+1, cursor.Y)
	require.NotNil(t, cmd)
	selected, ok := cmd().(termview.TextSelectedMsg)
	require.True(t, ok)
	require.Equal(t, "BBB", selected.Text)
}

var (
	ctrlPgDown = tea.KeyPressMsg{Code: tea.KeyPgDown, Mod: tea.ModCtrl}
	ctrlPgUp   = tea.KeyPressMsg{Code: tea.KeyPgUp, Mod: tea.ModCtrl}
)

// In this test we check that ctrl+pgdown and ctrl+pgup select the next and the previous session, with wrap-around.
// User steps:
// 1) the user opens three sessions, the third one is selected;
// 2) presses ctrl+pgdown;
// 3) presses ctrl+pgdown again;
// 4) presses ctrl+pgup;
// 5) presses ctrl+pgup twice.
// Expected:
// 1) after step 2 the first session is selected (wrap-around);
// 2) after step 3 the second session is selected;
// 3) after step 4 the first session is selected;
// 4) after step 5 the last session is selected (wrap-around), then the second.
func TestModel_Update_SwitchSessionWithKeys(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "first", "status")
	second := addSession(t, manager, "second", "status")
	third := addSession(t, manager, "third", "status")
	require.Same(t, third, manager.Selected())

	manager.Update(ctrlPgDown)
	require.Same(t, first, manager.Selected())

	manager.Update(ctrlPgDown)
	require.Same(t, second, manager.Selected())

	manager.Update(ctrlPgUp)
	require.Same(t, first, manager.Selected())

	manager.Update(ctrlPgUp)
	require.Same(t, third, manager.Selected())

	manager.Update(ctrlPgUp)
	require.Same(t, second, manager.Selected())
}

// In this test we check that custom session_next_tab and session_previous_tab keybindings
// switch sessions with wrap-around, and that overridden defaults (ctrl+pgdown/ctrl+pgup)
// are not intercepted by the manager.
// User steps:
// 1) the user configures session_next_tab to ctrl+n and session_previous_tab to ctrl+p, and opens three sessions (third is selected);
// 2) presses ctrl+pgdown and ctrl+pgup (old defaults);
// 3) presses ctrl+n;
// 4) presses ctrl+n again;
// 5) presses ctrl+p;
// 6) presses ctrl+p again.
// Expected:
// 1) after step 2 the selection remains third;
// 2) after step 3 the first session is selected (wrap-around);
// 3) after step 4 the second session is selected;
// 4) after step 5 the first session is selected;
// 5) after step 6 the third session is selected (wrap-around).
func TestModel_Update_SwitchSessionWithKeys_CustomKeybindings(t *testing.T) {
	custom := keybindings.Default()
	custom.SessionNextTab = "ctrl+n"
	custom.SessionPreviousTab = "ctrl+p"
	keybindings.Set(custom)
	t.Cleanup(func() {
		keybindings.Set(keybindings.Default())
	})

	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "first", "status")
	second := addSession(t, manager, "second", "status")
	third := addSession(t, manager, "third", "status")
	require.Same(t, third, manager.Selected())

	ctrlN := tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl}
	ctrlP := tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}

	manager.Update(ctrlPgDown)
	require.Same(t, third, manager.Selected())

	manager.Update(ctrlPgUp)
	require.Same(t, third, manager.Selected())

	manager.Update(ctrlN)
	require.Same(t, first, manager.Selected())

	manager.Update(ctrlN)
	require.Same(t, second, manager.Selected())

	manager.Update(ctrlP)
	require.Same(t, first, manager.Selected())

	manager.Update(ctrlP)
	require.Same(t, third, manager.Selected())
}

// In this test we check that the tab bar highlight follows the selection.
// User steps:
// 1) the user opens two sessions, the second one is selected;
// 2) presses ctrl+pgdown.
// Expected:
// 1) the second title is highlighted;
// 2) the first title is highlighted;
// 3) the second title is not highlighted.
func TestModel_Update_SwitchSessionWithKeys_Highlight(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "alpha", "status")
	addSession(t, manager, "beta", "status")
	topRow := strings.Split(manager.View().Content, "\n")[0]
	require.Contains(t, topRow, manager.styles.selectedTitle.Render("beta"))

	manager.Update(ctrlPgDown)

	topRow = strings.Split(manager.View().Content, "\n")[0]
	require.Contains(t, topRow, manager.styles.selectedTitle.Render("alpha"))
	require.Contains(t, topRow, manager.styles.title.Render("beta"))
}

// In this test we check that each session keeps its content when the user switches away and back.
// User steps:
// 1) the user opens a session which prints AAA and another one which prints BBB;
// 2) presses ctrl+pgup;
// 3) presses ctrl+pgdown.
// Expected:
// 1) after step 1 BBB is shown;
// 2) after step 2 AAA is shown;
// 3) after step 2 BBB is not shown;
// 4) after step 3 BBB is shown again;
// 5) after step 3 AAA is not shown.
func TestModel_Update_SwitchSessionWithKeys_KeepsContent(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	firstPrintfCommand := testutils.Command("mock-printf", "AAA\n")
	firstCmd := manager.AddSession(
		80,
		24,
		constant.ProcessTypeSSHConnect,
		"first",
		firstPrintfCommand...,
	)
	manager.Selected().SetStatus("status-first")
	waitForText(t, manager.Selected(), firstCmd, "AAA")
	secondPrintfCommand := testutils.Command("mock-printf", "BBB\n")
	secondCmd := manager.AddSession(
		80,
		24,
		constant.ProcessTypeSSHConnect,
		"second",
		secondPrintfCommand...,
	)
	manager.Selected().SetStatus("status-second")
	waitForText(t, manager.Selected(), secondCmd, "BBB")
	require.Contains(t, manager.View().Content, "BBB")

	manager.Update(ctrlPgUp)

	require.Contains(t, manager.View().Content, "AAA")
	require.Contains(t, manager.View().Content, "status-first")
	require.NotContains(t, manager.View().Content, "BBB")

	manager.Update(ctrlPgDown)

	require.Contains(t, manager.View().Content, "BBB")
	require.Contains(t, manager.View().Content, "status-second")
	require.NotContains(t, manager.View().Content, "AAA")
}

// In this test we check that the switch keys are not written to the process and that the newly selected session
// receives the input. The sessions echo typed input.
// User steps:
// 1) the user opens two sessions;
// 2) presses ctrl+pgup to select the first one;
// 3) types "x".
// Expected:
// 1) the first session shows "x";
// 2) the first session shows no escape sequence of the switch key;
// 3) the second session shows nothing.
func TestModel_Update_SwitchSessionWithKeys_NotForwarded(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	shellCommand := testutils.Command("mock-shell")
	firstCmd := manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "first", shellCommand...)
	first := manager.Selected()
	manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "second", shellCommand...)
	second := manager.Selected()

	manager.Update(ctrlPgUp)
	manager.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})

	waitForText(t, first, firstCmd, "x")
	require.NotContains(t, first.View().Content, "[6;5~")
	require.NotContains(t, first.View().Content, "[5;5~")
	require.NotContains(t, second.View().Content, "x")
}

// In this test we check that the switch keys change nothing when there is one session.
// User steps:
// 1) the user opens one session;
// 2) presses ctrl+pgdown and ctrl+pgup.
// Expected:
// 1) the session stays selected;
// 2) the view does not change.
func TestModel_Update_SwitchSessionWithKeys_OneSession(t *testing.T) {
	manager := newManagerWithSession(t)
	selected := manager.Selected()
	before := manager.View().Content

	manager.Update(ctrlPgDown)
	manager.Update(ctrlPgUp)

	require.Same(t, selected, manager.Selected())
	require.Equal(t, before, manager.View().Content)
}

// In this test we check that the switch keys are harmless when there are no sessions.
// Scenario: send ctrl+pgdown and ctrl+pgup to an empty manager.
// Expected:
// 1) nothing panics;
// 2) the manager stays empty.
func TestModel_Update_SwitchSessionWithKeys_NoSessions(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})

	require.NotPanics(t, func() {
		manager.Update(ctrlPgDown)
		manager.Update(ctrlPgUp)
	})
	require.False(t, manager.HasSessions())
}

// clickTopRow sends a left click to the manager on the top row at the column x. It returns the command of the manager.
func clickTopRow(manager *Model, x int) tea.Cmd {
	_, cmd := manager.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: 0})

	return cmd
}

// In this test we check that a click on a title selects the session and the highlight follows.
// User steps:
// 1) the user opens three sessions, the third one is selected;
// 2) clicks the title of the first one;
// 3) clicks the title of the second one;
// 4) clicks the title of the second one again.
// Expected:
// 1) after step 2 the first session is selected;
// 2) after step 3 the second one is selected;
// 3) after step 4 the second one stays selected;
// 4) no click returns a command, because nothing is sent to a session.
func TestModel_Update_ClickTitle(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "alpha", "status")
	second := addSession(t, manager, "beta", "status")
	third := addSession(t, manager, "gamma", "status")
	require.Same(t, third, manager.Selected())
	topRow := topRowOf(manager)

	cmd := clickTopRow(manager, strings.Index(topRow, "alpha"))
	require.Nil(t, cmd)
	require.Same(t, first, manager.Selected())
	require.Contains(t, manager.View().Content, manager.styles.selectedTitle.Render("alpha"))

	cmd = clickTopRow(manager, strings.Index(topRow, "beta"))
	require.Nil(t, cmd)
	require.Same(t, second, manager.Selected())

	cmd = clickTopRow(manager, strings.Index(topRow, "beta"))
	require.Nil(t, cmd)
	require.Same(t, second, manager.Selected())
}

// In this test we check that a click on the padding of a tab or on the empty area of the top row does not
// change the selection.
// User steps:
// 1) the user opens two sessions, the second one is selected;
// 2) clicks on the empty area right of the tabs;
// 3) clicks on the last column of the window;
// 4) clicks outside of the window.
// Expected: the second session stays selected after each click.
func TestModel_Update_ClickTopRow_EmptyArea(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "alpha", "status")
	second := addSession(t, manager, "beta", "status")

	for _, x := range []int{40, 79, 80, 200, -1} {
		clickTopRow(manager, x)
		require.Same(t, second, manager.Selected())
	}
}

// In this test we check that only the left button switches sessions.
// User steps:
// 1) the user opens two sessions, the second one is selected;
// 2) clicks the title of the first one with the right button;
// 3) scrolls the wheel over the title of the first one.
// Expected: the second session stays selected.
func TestModel_Update_ClickTitle_OnlyLeftButton(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "alpha", "status")
	second := addSession(t, manager, "beta", "status")

	manager.Update(tea.MouseClickMsg{Button: tea.MouseRight, X: 2, Y: 0})
	manager.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 2, Y: 0})

	require.Same(t, second, manager.Selected())
}

// In this test we check that the click on a shortened title selects the session, which means the hit test
// uses the rendered layout.
// User steps:
// 1) the user opens three sessions with long titles in a 30 columns wide window;
// 2) clicks on the second tab;
// 3) clicks on the first tab;
// 4) clicks on the last column of the third tab.
// Expected:
// 1) after step 2 the second session is selected;
// 2) after step 3 the first session is selected;
// 3) after step 4 the third session is selected.
func TestModel_Update_ClickTitle_ShortenedTitles(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	longTitle := strings.Repeat("a long title ", 5)
	var sessions []*session.Model
	for range 3 {
		manager.AddSession(30, 24, constant.ProcessTypeSSHConnect, longTitle, testutils.Command("mock-shell")...)
		sessions = append(sessions, manager.Selected())
	}
	// Each tab takes a third of the row: 10 columns.
	tabWidth := 10

	clickTopRow(manager, tabWidth+1)
	require.Same(t, sessions[1], manager.Selected())

	clickTopRow(manager, 0)
	require.Same(t, sessions[0], manager.Selected())

	clickTopRow(manager, 3*tabWidth-1)
	require.Same(t, sessions[2], manager.Selected())
}

// In this test we check that a click on a tab which is cut off by a narrow window does nothing.
// User steps:
// 1) the user opens 12 sessions, the last one is selected;
// 2) makes the window 10 columns wide, so only the first tab is visible;
// 3) clicks on the visible tab;
// 4) clicks outside of the window.
// Expected:
// 1) after step 3 the first session is selected;
// 2) after step 4 the selection does not change.
func TestModel_Update_ClickTitle_HiddenTabs(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	var sessions []*session.Model
	for range 12 {
		manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "title", testutils.Command("mock-shell")...)
		sessions = append(sessions, manager.Selected())
	}
	manager.Update(tea.WindowSizeMsg{Width: 10, Height: 24})

	clickTopRow(manager, 0)
	require.Same(t, sessions[0], manager.Selected())

	clickTopRow(manager, 50)
	require.Same(t, sessions[0], manager.Selected())
}

// In this test we check that a click on a title does not reach any session, and that after the switch
// the input goes to the newly selected session.
// User steps:
// 1) the user opens two sessions which show AAA and BBB;
// 2) the user clicks the title of the first one;
// 3) drags the pointer over the first line of the terminal.
// Expected:
// 1) after step 2 no selection is made;
// 2) after step 2 the first session is shown;
// 3) after step 3 the selected text is AAA.
func TestModel_Update_ClickTitle_DoesNotReachSession(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	firstPrintfCommand := testutils.Command("mock-printf", "AAA\n")
	firstCmd := manager.AddSession(
		80,
		24,
		constant.ProcessTypeSSHConnect,
		"alpha",
		firstPrintfCommand...,
	)
	waitForText(t, manager.Selected(), firstCmd, "AAA")
	secondPrintfCommand := testutils.Command("mock-printf", "BBB\n")
	secondCmd := manager.AddSession(
		80,
		24,
		constant.ProcessTypeSSHConnect,
		"beta",
		secondPrintfCommand...,
	)
	waitForText(t, manager.Selected(), secondCmd, "BBB")

	cmd := dragMouse(manager, 1, 3, 0)
	require.Nil(t, cmd)
	clickTopRow(manager, strings.Index(topRowOf(manager), "alpha"))
	require.Contains(t, manager.View().Content, "AAA")
	require.NotContains(t, manager.View().Content, "BBB")

	cmd = dragMouse(manager, 0, 2, 1)

	require.NotNil(t, cmd)
	selected, ok := cmd().(termview.TextSelectedMsg)
	require.True(t, ok)
	require.Equal(t, "AAA", selected.Text)
}

// In this test we check which session is selected after the selected first or middle session ends.
// Scenario: add four sessions, select the second one and end it, select the first one and end it.
// Expected:
// 1) after the middle one ends, the previous (first) session is selected;
// 2) after the first one ends, the new first session (the former third one) is selected;
// 3) the selected session is focused: it shows the cursor.
func TestModel_Update_SessionClosed_FirstAndMiddleSession(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "first", "status")
	second := addSession(t, manager, "second", "status")
	third := addSession(t, manager, "third", "status")
	addSession(t, manager, "fourth", "status")
	manager.selectSession(1)
	require.Same(t, second, manager.Selected())

	closeSession(manager, second)

	require.Same(t, first, manager.Selected())
	require.NotNil(t, first.View().Cursor)

	closeSession(manager, first)

	require.Same(t, third, manager.Selected())
	require.NotNil(t, third.View().Cursor)
	require.Len(t, manager.sessions, 2)
}

// In this test we check that a session which ends with an error stays open until the user presses
// any key, and then is removed and selects the previous session.
// User steps:
// 1) two sessions are open, the second one is selected;
// 2) the second session exits with code 1;
// 3) the user presses a key.
// Expected:
// 1) both sessions are open;
// 2) the second session stays open with "Press any key to close" in its status line and no command is returned;
// 3) the second session is removed, the first one is selected, and RunProcessSuccess is returned.
func TestModel_Update_SessionClosed_Error(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "first", "status")
	second := addSession(t, manager, "second", "status")

	_, cmd := manager.Update(termview.ClosedMsg{ID: second.ID(), ProcessExitCode: 1})

	require.Nil(t, cmd)
	require.Same(t, second, manager.Selected())
	require.Len(t, manager.sessions, 2)
	require.Equal(t, "status", second.Status())
	statusLine := statusLineOf(manager)
	require.Contains(t, statusLine, "status")
	require.Contains(t, statusLine, "Press any key to close")
	require.NotContains(t, statusLine, manager.defaultNotice)
	require.Less(t, strings.Index(statusLine, "status"), strings.Index(statusLine, "Press any key to close"))

	_, cmd = manager.Update(tea.KeyPressMsg{Code: 'a'})

	require.NotNil(t, cmd)
	require.Equal(t, message.RunProcessSuccess{
		ProcessType: constant.ProcessTypeSSHConnect,
	}, cmd())
	require.Same(t, first, manager.Selected())
	require.Len(t, manager.sessions, 1)
	statusLine = statusLineOf(manager)
	require.Contains(t, statusLine, manager.defaultNotice)
	require.NotContains(t, statusLine, "Press any key to close")
}

// In this test we check that a session is removed when the user types "exit" in a real process.
// User steps:
// 1) the user opens a session which only waits, and a session which exits on input, which is selected;
// 2) types "exit" and presses Enter in the second session.
// Expected:
// 1) the second session ends;
// 2) the terminal-closed message removes it;
// 3) the first session is selected;
// 4) the returned command reports the success.
func TestModel_Update_SessionClosed_ExitTyped(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	first := addSession(t, manager, "first", "status")
	shellCommand := testutils.Command("mock-shell")
	shellCmd := manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "shell", shellCommand...)
	shell := manager.Selected()

	for _, key := range []tea.KeyPressMsg{
		{Code: 'e', Text: "e"},
		{Code: 'x', Text: "x"},
		{Code: 'i', Text: "i"},
		{Code: 't', Text: "t"},
		{Code: tea.KeyEnter},
	} {
		manager.Update(key)
	}

	// Each command waits for the next chunk of the shell output, the last one waits for the end of the process.
	var outcome tea.Cmd
	done := make(chan struct{})
	go func() {
		defer close(done)
		for shellCmd != nil {
			msg := shellCmd()
			if closed, isClosed := msg.(termview.ClosedMsg); isClosed {
				_, outcome = manager.Update(closed)
				return
			}
			_, shellCmd = shell.Update(msg)
		}
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the shell did not end")
	}

	require.NotNil(t, outcome)
	require.Equal(t, message.RunProcessSuccess{ProcessType: constant.ProcessTypeSSHConnect}, outcome())
	require.Len(t, manager.sessions, 1)
	require.Same(t, first, manager.Selected())
}

// In this test we check that the manager draws the status line of the selected session under the terminal.
// User steps:
// 1) the user opens a session with the status text "first status";
// 2) opens a second one with the status text "second status";
// 3) switches back to the first one with ctrl+pgup.
// Expected:
// 1) after step 1 the last line shows the status text and the hint;
// 2) the border is above the last line;
// 3) after step 2 the status text of the second session is shown;
// 4) after step 3 the status text of the first session is shown;
// 5) the view always has the height of the window.
func TestModel_View_StatusLine(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	assertStatus := func(expected, notExpected string) {
		t.Helper()

		lines := strings.Split(manager.View().Content, "\n")
		require.Len(t, lines, 24)
		require.Contains(t, lines[23], expected)
		require.Contains(t, lines[23], manager.defaultNotice)
		require.NotContains(t, manager.View().Content, notExpected)
		require.Contains(t, lines[22], "─")
	}

	addSession(t, manager, "first", "first status")
	assertStatus("first status", "second status")

	addSession(t, manager, "second", "second status")
	assertStatus("second status", "first status")

	manager.Update(ctrlPgUp)
	assertStatus("first status", "second status")
}

// In this test we check that the terminal height is the window height without the top row and the status line,
// and that the whole view keeps the window height when the window is resized.
// Scenario: add a session to a 80x24 window, then resize the window to 60x10 and 100x40.
// Expected:
// 1) the session is 21 lines high at first (24 - 1 - 2);
// 2) the view height always equals the window height.
func TestModel_View_StatusLine_Heights(t *testing.T) {
	manager := newManagerWithSession(t)
	require.Equal(t, 21, lipgloss.Height(manager.Selected().View().Content))

	for _, height := range []int{10, 40} {
		manager.Update(tea.WindowSizeMsg{Width: 60, Height: height})

		require.Equal(t, height-3, lipgloss.Height(manager.Selected().View().Content))
		require.Equal(t, height, lipgloss.Height(manager.View().Content))
	}
}

// In this test we check that a long status text does not wrap, is truncated with "…",
// and does not change the height of the screen, including when the window width is decreased.
// Scenario: add a session with a status text which is wider than the window, then shrink the window.
// Expected:
// 1) the view height equals the window height;
// 2) the status line ends with "…" without exceeding the window width.
func TestModel_View_StatusLine_LongText(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	longStatus := "Group: " + strings.Repeat("g", 100)

	addSession(t, manager, "title", longStatus)

	lines := strings.Split(manager.View().Content, "\n")
	require.Len(t, lines, 24)
	require.Contains(t, lines[23], "Group:")
	require.True(t, strings.HasSuffix(strings.TrimSpace(statusLineOf(manager)), " …"))

	manager.Update(tea.WindowSizeMsg{Width: 30, Height: 24})
	statusLine := statusLineOf(manager)
	require.Equal(t, 30, lipgloss.Width(statusLine))
	require.True(t, strings.HasSuffix(strings.TrimSpace(statusLine), " …"))
}

// In this test we check that mouse events on the status line do not reach the session.
// User steps:
// 1) the user presses the left button on the status line text, on the border above it, drags the pointer and releases it.
// Expected:
// 1) the session gets no mouse events;
// 2) no text is selected;
// 3) no command is returned.
func TestModel_Update_MouseOnStatusLine(t *testing.T) {
	manager := newManagerWithOutput(t)

	// The window is 80x24: the border is on the line 22, the status text on the line 23.
	for _, y := range []int{22, 23} {
		cmd := dragMouse(manager, 0, 5, y)

		require.Nil(t, cmd)
	}
}

// In this test we check that the last line of the terminal can still be selected, right above the status line.
// User steps:
// 1) the terminal prints 20 empty lines and then the text "LAST", so the text is on the last terminal
// line (the screen line 21, because the top row takes the line 0);
// 2) the user drags the pointer over it.
// Expected: the text is selected, because the last terminal line is not covered by the status line.
func TestModel_Update_MouseOnLastTerminalLine(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	printfCommand := testutils.Command("mock-printf", strings.Repeat("\n", 20)+"LAST")
	cmd := manager.AddSession(80, 24, constant.ProcessTypeSSHConnect, "title", printfCommand...)
	waitForText(t, manager.Selected(), cmd, "LAST")

	selection := dragMouse(manager, 0, 3, 21)

	require.NotNil(t, selection)
	selected, ok := selection().(termview.TextSelectedMsg)
	require.True(t, ok)
	require.Equal(t, "LAST", selected.Text)
}

// In this test we check that an ssh-copy-id session stays open after exiting (whether it succeeded or failed)
// until the user presses any key, and then closes and emits RunProcessSuccess.
// User steps:
// 1) an ssh-copy-id session is added;
// 2) the process exits with code 0 or 1;
// 3) the user presses a key.
// Expected:
// 1) the session is open;
// 2) the session stays open with "Press any key to close" in its status line and no command is returned;
// 3) the session is removed and RunProcessSuccess with ProcessTypeSSHCopyID is returned.
func TestModel_Update_SSHCopyID_WaitForAnyKey(t *testing.T) {
	for _, exitCode := range []int{0, 1} {
		manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
		t.Cleanup(manager.CloseAll)
		manager.AddSession(80, 24, constant.ProcessTypeSSHCopyID, "copy", "hostname")

		_, cmd := manager.Update(termview.ClosedMsg{
			ID:              manager.Selected().ID(),
			ProcessExitCode: exitCode,
		})

		require.Nil(t, cmd)
		require.True(t, manager.HasSessions())
		statusLine := statusLineOf(manager)
		require.Contains(t, statusLine, "Press any key to close")
		require.NotContains(t, statusLine, manager.defaultNotice)

		_, cmd = manager.Update(tea.KeyPressMsg{Code: 'a'})

		require.False(t, manager.HasSessions())
		require.NotNil(t, cmd)
		require.Equal(t, message.RunProcessSuccess{
			ProcessType: constant.ProcessTypeSSHCopyID,
		}, cmd())
	}
}

// statusLineOf returns the last line of the view without the escape sequences.
func statusLineOf(manager *Model) string {
	lines := strings.Split(manager.View().Content, "\n")

	return stripANSI(lines[len(lines)-1])
}

// selectText simulates a text selection in the session and returns the command of the manager.
func selectText(manager *Model, s *session.Model, text string) tea.Cmd {
	_, cmd := manager.Update(termview.TextSelectedMsg{ID: s.ID(), Text: text})

	return cmd
}

// In this test we check that a text selection is copied to the clipboard and shown in the status line.
// User steps:
// 1) the user has one session, the status line shows the hint;
// 2) selects three lines of text with the mouse;
// 3) the notice time is over.
// Expected:
// 1) the hint;
// 2) the clipboard command and the timer command are returned, the status line shows "3 line(s) copied to clipboard" instead of the hint;
// 3) the hint is shown again.
func TestModel_Update_TextSelected(t *testing.T) {
	manager := newManagerWithSession(t)
	require.Contains(t, statusLineOf(manager), manager.defaultNotice)

	cmd := selectText(manager, manager.Selected(), "one\ntwo\nthree")

	require.NotNil(t, cmd)
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, batch, 2)
	// The first command writes to the clipboard, the second one is the timer (it waits, so it is not executed).
	require.Equal(t, "setClipboardMsg", reflect.TypeOf(batch[0]()).Name())
	status := statusLineOf(manager)
	require.Contains(t, status, "3 line(s) copied to clipboard")
	require.NotContains(t, status, manager.defaultNotice)
	require.Contains(t, status, "mock status")

	manager.Update(clearNoticeMsg{})

	status = statusLineOf(manager)
	require.Contains(t, status, manager.defaultNotice)
	require.NotContains(t, status, "copied to clipboard")
}

// In this test we check that a message from a session which is not in the list is ignored.
// Scenario: send the text selected message with the identity of a session which does not exist.
// Expected:
// 1) no command is returned (nothing is copied);
// 2) the status line still shows the hint.
func TestModel_Update_TextSelected_UnknownSession(t *testing.T) {
	manager := newManagerWithSession(t)
	unknownID := manager.Selected().ID() + 1000

	_, cmd := manager.Update(termview.TextSelectedMsg{ID: unknownID, Text: "text"})

	require.Nil(t, cmd)
	require.Contains(t, statusLineOf(manager), manager.defaultNotice)
}

// In this test we check that switching to another session does not remove the notice before the timer.
// User steps:
// 1) the user opens two sessions;
// 2) selects text in the second one;
// 3) presses ctrl+pgup;
// 4) clicks the title of the second session;
// 5) the notice time is over.
// Expected:
// 1) after steps 2, 3 and 4 the status line shows the notice (with the status text of the selected session);
// 2) after step 5 the hint is shown.
func TestModel_Update_TextSelected_SwitchSessions(t *testing.T) {
	manager := New(&state.State{MouseEnabled: true}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "alpha", "first status")
	addSession(t, manager, "beta", "second status")
	selectText(manager, manager.Selected(), "text")
	require.Contains(t, statusLineOf(manager), "1 line(s) copied to clipboard")

	manager.Update(ctrlPgUp)

	status := statusLineOf(manager)
	require.Contains(t, status, "1 line(s) copied to clipboard")
	require.Contains(t, status, "first status")

	clickTopRow(manager, strings.Index(topRowOf(manager), "beta"))

	status = statusLineOf(manager)
	require.Contains(t, status, "1 line(s) copied to clipboard")
	require.Contains(t, status, "second status")

	manager.Update(clearNoticeMsg{})

	status = statusLineOf(manager)
	require.Contains(t, status, manager.defaultNotice)
	require.NotContains(t, status, "copied to clipboard")
}

// In this test we check that clicking a tab in the top row is ignored when mouse is disabled.
// Scenario: mouse is disabled in app state, two sessions are open ("beta" is selected),
// and the user clicks on "alpha" in the top row.
// Expected:
// 1) the click is ignored;
// 2) "beta" remains selected.
func TestModel_Update_TopRowClick_MouseDisabled(t *testing.T) {
	manager := New(&state.State{MouseEnabled: false}, &mocklogger.Logger{})
	t.Cleanup(manager.CloseAll)
	addSession(t, manager, "alpha", "first status")
	addSession(t, manager, "beta", "second status")
	require.Equal(t, "beta", manager.Selected().Title())

	clickTopRow(manager, strings.Index(topRowOf(manager), "alpha"))

	require.Equal(t, "beta", manager.Selected().Title())
}

// In this test we check that status messages (clipboard copy notice and awaiting-close prompt)
// are highlighted with the notice style, while the default keybinding hints are not.
// User steps:
// 1) open a session and view the default status line;
// 2) select text to trigger the clipboard notice;
// 3) clear the notice and close the session with an error to trigger the awaiting-close prompt.
// Expected:
// 1) default hints are not styled with notice style;
// 2) clipboard notice is styled with notice style;
// 3) "Press any key to close" is styled with notice style.
func TestModel_View_StatusLine_NoticeStyle(t *testing.T) {
	manager := newManagerWithSession(t)
	rawStatusLine := func() string {
		lines := strings.Split(manager.View().Content, "\n")
		return lines[len(lines)-1]
	}

	require.NotContains(t, rawStatusLine(), manager.styles.notice.Render(manager.defaultNotice))

	selectText(manager, manager.Selected(), "one")
	require.Contains(t, rawStatusLine(), manager.styles.notice.Render("1 line(s) copied to clipboard"))

	manager.Update(clearNoticeMsg{})
	manager.Update(termview.ClosedMsg{ID: manager.Selected().ID(), ProcessExitCode: 1})
	require.Contains(t, rawStatusLine(), manager.styles.notice.Render("Press any key to close"))
}
