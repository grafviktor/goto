package splitview

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
)

type stubModel struct{ content string }

func (s *stubModel) Init() tea.Cmd                       { return nil }
func (s *stubModel) Update(tea.Msg) (tea.Model, tea.Cmd) { return s, nil }
func (s *stubModel) View() tea.View                      { return tea.NewView(s.content) }

// In this test we check that the divider height comes from the last resize message,
// not from the app state.
func TestView_DividerFollowsLastResizeMessage(t *testing.T) {
	appState := &state.State{Logger: &mocklogger.Logger{}}
	appState.Width, appState.Height = 80, 10
	model := New(appState, &stubModel{"left"}, &stubModel{"right"})
	model.Init()

	require.Equal(t, 10, strings.Count(model.sessionSplitDivider(model.height), "\n")+1)

	// The divider height comes from the last resize message, not from the app state.
	model.Update(tea.WindowSizeMsg{Width: 60, Height: 5})

	require.Equal(t, 5, strings.Count(model.sessionSplitDivider(model.height), "\n")+1)
}
