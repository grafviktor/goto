package ui

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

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

func TestMainModel_ExitError(t *testing.T) {
	model := New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
	require.NoError(t, model.exitError())

	model.Update(message.ExitWithError{Err: errors.New("mock error")})
	require.EqualError(t, model.exitError(), "mock error")
}
