package splitview

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/grafviktor/goto/internal/state"
)

const (
	dividerSymbol        = "│"
	bottomJunctionSymbol = "┼"
	titleJunctionSymbol  = " "
)

type iLogger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
	Error(format string, args ...any)
}

type Model struct {
	appState *state.State
	left     tea.Model
	right    tea.Model
	styles   styles
	logger   iLogger
	height   int
}

func New(appState *state.State, left, right tea.Model) *Model {
	return &Model{
		appState: appState,
		left:     left,
		right:    right,
		styles:   defaultStyles(),
		logger:   appState.Logger,
	}
}

func (m *Model) Init() tea.Cmd {
	return m.resizeChildComponents(m.appState.Width, m.appState.Height)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyMsg, tea.MouseMsg, tea.PasteMsg:
		m.left, cmd = m.left.Update(msg)
		cmds = append(cmds, cmd)
	case tea.WindowSizeMsg:
		m.logger.Debug("[UI] Set splitview size: %d %d", msg.Width, msg.Height)
		cmd = m.resizeChildComponents(msg.Width, msg.Height)
		cmds = append(cmds, cmd)
	default:
		m.left, cmd = m.left.Update(msg)
		cmds = append(cmds, cmd)
		m.right, cmd = m.right.Update(msg)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) resizeChildComponents(totalWidth, totalHeight int) tea.Cmd {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	m.height = totalHeight
	leftWidth, rightWidth := sessionPaneWidths(totalWidth, m.dividerWidth())
	leftModelSizeMsg := tea.WindowSizeMsg{
		Height: totalHeight,
		Width:  leftWidth,
	}
	rightModelSizeMsg := tea.WindowSizeMsg{
		Height: totalHeight,
		Width:  rightWidth,
	}

	m.left, cmd = m.left.Update(leftModelSizeMsg)
	cmds = append(cmds, cmd)
	m.right, cmd = m.right.Update(rightModelSizeMsg)
	cmds = append(cmds, cmd)

	return tea.Batch(cmds...)
}

func (m *Model) View() tea.View {
	divider := m.sessionSplitDivider(m.height)
	left := m.left.View().Content
	right := m.right.View().Content

	return tea.NewView(lipgloss.JoinHorizontal(lipgloss.Top, left, divider, right))
}

// dividerWidth returns the width of the rendered divider. The panes must leave room for it,
// otherwise the joined view becomes wider than the terminal and its right edge is clipped.
func (m *Model) dividerWidth() int {
	return lipgloss.Width(m.styles.divider.Render(dividerSymbol))
}

func (m *Model) sessionSplitDivider(height int) string {
	if height < 1 {
		return m.styles.divider.Render(dividerSymbol)
	}

	titleBarCell := m.styles.topBar.Render(titleJunctionSymbol)
	if height == 1 {
		return titleBarCell
	}

	lines := make([]string, height-1)
	for i := range lines {
		lines[i] = dividerSymbol
	}

	// The sidebar footer border is drawn on the line above the last one (the session status line).
	// Join the border with the divider there.
	if junctionLine := len(lines) - 2; junctionLine >= 0 {
		lines[junctionLine] = bottomJunctionSymbol
	}

	dividerCells := m.styles.divider.Render(strings.Join(lines, "\n"))
	return titleBarCell + "\n" + dividerCells
}

// sessionPaneWidths splits the total width between the panes. The divider is
// drawn between them, so its width is taken from the right pane.
func sessionPaneWidths(total, dividerWidth int) (int, int) {
	leftWidth := total / 2
	rightWidth := max(total-leftWidth-dividerWidth, 0)
	return leftWidth, rightWidth
}
