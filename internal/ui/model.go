// Package ui - contains UI iteraction code.
package ui

import (
	"context"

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

	return MainModel{sidebar: &sidebar}
}

// MainModel is the root UI model. It wraps the sidebar, which contains the host list,
// the group list, the host edit form and the message view.
type MainModel struct {
	sidebar *sidebarModel
}

func (m *MainModel) Init() tea.Cmd {
	return m.sidebar.Init()
}

func (m *MainModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// The sidebar returns itself as the updated model. Ignore it, because
	// the root model must stay the program's model.
	_, cmd := m.sidebar.Update(msg)

	return m, cmd
}

func (m *MainModel) View() tea.View {
	return m.sidebar.View()
}

// exitError returns an error which closed the application, if any.
func (m *MainModel) exitError() error {
	return m.sidebar.exitError
}
