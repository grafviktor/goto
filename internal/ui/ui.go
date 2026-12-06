package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/storage"
	"github.com/grafviktor/goto/internal/ui/component/root"
)

type iLogger interface {
	Error(format string, args ...any)
}

// Start - starts UI subsystem of the application. *state.ApplicationState should be substituted
// with interface type which would have getters and setters for appropriate fields, without doing it
// it's hard to use mock objects in unit tests of the child components. Search for 'MockAppState'.
func Start(ctx context.Context, storage storage.HostStorage, appState *state.State) error {
	if ctx.Err() != nil {
		// I use it in tests to prevent UI start
		return ctx.Err()
	}

	uiComponent := root.New(ctx, storage, appState, appState.Logger)
	p := tea.NewProgram(&uiComponent)
	// The program loop can end in many ways (Ctrl+C, 'q' in a list, an error),
	// but running embedded SSH sessions must be stopped in all of them.
	defer uiComponent.Close()

	appState.Logger.Debug("[UI] Start user interface")
	if _, err := p.Run(); err != nil {
		return handleUIStartError(err, appState.Logger)
	}

	// There is no way to return error from Bubble Tea application,
	// so we need to read error right from the model object to check
	// if application closed with error or not.
	if err := uiComponent.ExitError(); err != nil {
		appState.Logger.Error("[UI] Application closed with error: %v", err)
		return err
	}

	return nil
}
