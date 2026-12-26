package session

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/grafviktor/termview"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/constant"
	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
	"github.com/grafviktor/goto/internal/ui/message"
)

func TestNew(t *testing.T) {
	_, err := New(80, 24, constant.ProcessTypeSSHConnect, &mocklogger.Logger{}, "hostname")
	require.NoError(t, err)
}

func TestNew_ExecutableNotFoundErr(t *testing.T) {
	_, err := New(80, 24, constant.ProcessTypeSSHConnect, &mocklogger.Logger{}, "no_such_binary", "test")
	require.Error(t, err)
}

func TestUpdate(t *testing.T) {
	tests := []struct {
		name            string
		sentMessage     tea.Msg
		expectedMessage tea.Msg
	}{{
		name:            "Handle termview.ClosedMsg",
		sentMessage:     termview.ClosedMsg{},
		expectedMessage: message.RunProcessSuccess{},
	}, {
		name:            "Other case",
		sentMessage:     struct{}{},
		expectedMessage: nil,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := New(80, 24, constant.ProcessTypeSSHConnect, &mocklogger.Logger{}, "hostname")
			require.NoError(t, err)

			if msg, ok := tt.sentMessage.(termview.ClosedMsg); ok {
				msg.ID = m.ID()
				tt.sentMessage = msg
			}

			_, cmd := m.Update(tt.sentMessage)
			var msgs []tea.Msg
			testutils.CmdToMessage(cmd, &msgs)

			if tt.expectedMessage == nil {
				require.Nil(t, msgs)
			} else {
				// Ensure there's at least one message to compare
				require.NotEmpty(t, msgs, "expected message should exist")
				require.IsType(t, tt.expectedMessage, msgs[0])
			}
		})
	}
}

func TestUpdate_WindowSizeMsg(t *testing.T) {
	// Test that terminal which we're wrapping gets the size it was given, because the status
	// line is drawn by the session manager. Testing both cases when create and update terminal.
	m, _ := New(80, 24, constant.ProcessTypeSSHConnect, &mocklogger.Logger{}, "hostname")
	require.Equal(t, 80, m.term.Width())
	require.Equal(t, 24, m.term.Height())

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 50})
	require.Equal(t, 100, m.term.Width())
	require.Equal(t, 50, m.term.Height())
}

// In this test we check that the session renders the terminal only: no status line is drawn.
// Scenario: create a session with a status text and render it.
// Expected:
// 1) the view has the height of the terminal;
// 2) the status text is available via Status();
// 3) the status text is not rendered in the view.
func TestView_TerminalOnly(t *testing.T) {
	m, _ := New(80, 24, constant.ProcessTypeSSHConnect, &mocklogger.Logger{}, "hostname")
	m.SetStatus("mock status")

	view := m.View()

	require.Equal(t, 24, lipgloss.Height(view.Content))
	require.NotContains(t, view.Content, "mock status")
	require.Equal(t, "mock status", m.Status())
}

// In this test we check that the session exposes the process ID of the started command.
// Scenario: start a session with a long-running command.
// Expected: PID() returns a positive number.
func TestPID(t *testing.T) {
	shellCommand := testutils.Command("mock-shell")
	m, err := New(80, 24, constant.ProcessTypeSSHConnect, &mocklogger.Logger{}, shellCommand...)
	require.NoError(t, err)
	t.Cleanup(m.Close)

	require.Positive(t, m.PID())
}

func TestHandleSessionClose(t *testing.T) {
	tests := []struct {
		name           string
		closedMsg      termview.ClosedMsg
		expectedType   tea.Msg
		expectedStdErr string
	}{
		{
			name:         "Process finished successfully",
			closedMsg:    termview.ClosedMsg{},
			expectedType: message.RunProcessSuccess{},
		},
		{
			name:           "Process finished with error",
			closedMsg:      termview.ClosedMsg{ProcessError: errors.New("mock error"), ProcessExitCode: 1},
			expectedType:   message.RunProcessErrorOccurred{},
			expectedStdErr: "mock error",
		},
		{
			name:           "Process finished with error, but error message was nil (Windows behaviour)",
			closedMsg:      termview.ClosedMsg{ProcessError: nil, ProcessExitCode: 1},
			expectedType:   message.RunProcessErrorOccurred{},
			expectedStdErr: "Process \"hostname\" exited with code 1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := New(80, 24, constant.ProcessTypeSSHConnect, &mocklogger.Logger{}, "hostname")
			result := m.handleSessionClose(tt.closedMsg)()
			require.IsType(t, tt.expectedType, result)

			if errMsg, ok := result.(message.RunProcessErrorOccurred); ok {
				require.Equal(t, tt.expectedStdErr, errMsg.StdErr)
			}
		})
	}
}

// In this test we check that closing a session reports the process type it was started with,
// both on success and on failure.
func TestHandleSessionClose_ReportsProcessType(t *testing.T) {
	m, err := New(80, 24, constant.ProcessTypeSSHCopyID, &mocklogger.Logger{}, "hostname")
	require.NoError(t, err)

	successResult := m.handleSessionClose(termview.ClosedMsg{})()
	successMsg, ok := successResult.(message.RunProcessSuccess)
	require.True(t, ok)
	require.Equal(t, constant.ProcessTypeSSHCopyID, successMsg.ProcessType)

	errorResult := m.handleSessionClose(
		termview.ClosedMsg{
			ProcessError:    errors.New("mock error"),
			ProcessExitCode: 1,
		},
	)()
	errorMsg, ok := errorResult.(message.RunProcessErrorOccurred)
	require.True(t, ok)
	require.Equal(t, constant.ProcessTypeSSHCopyID, errorMsg.ProcessType)
}
