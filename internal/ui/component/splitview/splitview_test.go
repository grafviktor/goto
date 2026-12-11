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

// In this test we check that the first line of the split divider renders a space styled like
// the top bar so the top bar appears continuous across both panes, while the remaining lines
// render the vertical divider and the footer junction.
func TestSessionSplitDivider_TopBarCell(t *testing.T) {
	appState := &state.State{Logger: &mocklogger.Logger{}}
	model := New(appState, &stubModel{"left"}, &stubModel{"right"})

	divider := model.sessionSplitDivider(5)
	lines := strings.Split(divider, "\n")

	require.Len(t, lines, 5)
	require.Equal(t, model.styles.topBar.Render(" "), lines[0])
	require.Contains(t, lines[1], dividerSymbol)
	require.Contains(t, lines[2], dividerSymbol)
	require.Contains(t, lines[3], bottomJunctionSymbol)
	require.Contains(t, lines[4], dividerSymbol)
}
