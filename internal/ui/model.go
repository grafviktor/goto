// Package ui - contains UI iteraction code.
package ui

import (
	"context"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/storage"
)

// New - creates the root UI model. The root model owns the sidebar and
// forwards all messages to it.
func New(
	ctx context.Context,
	storage storage.HostStorage,
	appState *state.State,
	log iLogger,
) MainModel {
	sidebar := newSidebar(ctx, storage, appState, log)

	return MainModel{
		sidebar:  &sidebar,
		appState: appState,
		logger:   log,
	}
}

// MainModel is the root UI model. It wraps the sidebar, which contains the host list,
// the group list, the host edit form and the message view.
type MainModel struct {
	sidebar  *sidebarModel
	appState *state.State
	logger   iLogger
	viewport viewport.Model
	ready    bool
}

func (m *MainModel) Init() tea.Cmd {
	return m.sidebar.Init()
}

func (m *MainModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		// The root model is the only owner of the real terminal size. Children receive
		// their own size via messages and must not write it to the app state.
		m.logger.Debug("[UI] Set root component size: %d %d", size.Width, size.Height)
		m.appState.Width = size.Width
		m.appState.Height = size.Height
		m.updateViewPort(size.Width, size.Height)
	}

	// The sidebar returns itself as the updated model. Ignore it, because
	// the root model must stay the program's model.
	_, cmd := m.sidebar.Update(msg)

	return m, cmd
}

func (m *MainModel) View() tea.View {
	content := m.sidebar.View()

	// Wrap UI into the ViewPort
	m.viewport.SetContent(content.Content)
	viewPortContent := m.viewport.View()

	view := tea.NewView(viewPortContent)
	view.AltScreen = true
	view.Cursor = content.Cursor
	view.MouseMode = m.mouseMode()

	return view
}

func (m *MainModel) mouseMode() tea.MouseMode {
	if m.appState.MouseEnabled {
		// Do not use MouseModeCellMotion, as it's buggy. For instance,
		// If you press right mouse button, you will not be able to select
		// text in ssh session until you restart the app. According to
		// bubbletea, cell motion is better supported. See here:
		// https://github.com/charmbracelet/bubbletea/blob/a23da80847e6fc928febc62114f761403ac5d2f1/tea.go#L290-L297
		return tea.MouseModeCellMotion
	}

	if m.appState.CurrentView == state.ViewSSHSession {
		return tea.MouseModeCellMotion
	}

	return tea.MouseModeNone
}

func (m *MainModel) updateViewPort(w, h int) tea.Model {
	if !m.ready {
		m.ready = true
		m.viewport = viewport.New(viewport.WithWidth(m.appState.Width), viewport.WithHeight(m.appState.Height))
	} else {
		m.viewport.SetWidth(w)
		m.viewport.SetHeight(h)
	}

	return m
}

// exitError returns an error which closed the application, if any.
func (m *MainModel) exitError() error {
	return m.sidebar.exitError
}
