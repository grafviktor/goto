package hostlist

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/model/host"
	"github.com/grafviktor/goto/internal/model/sshconfig"
	"github.com/grafviktor/goto/internal/state"
	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
	"github.com/grafviktor/goto/internal/ui/message"
	"github.com/grafviktor/goto/internal/utils"
)

func TestModel_Init(t *testing.T) {
	// Test Init function which loads data from storage
	storageShouldFail := false
	storage := testutils.NewMockStorage(storageShouldFail)
	fakeAppState := state.State{Selected: 1}
	lm := New(context.TODO(), storage, &fakeAppState, &mocklogger.Logger{})
	teaCmd := lm.Init()

	var dst []tea.Msg
	testutils.CmdToMessage(teaCmd, &dst)
	require.Equal(t, []tea.Msg{
		message.HostSelect{HostID: 1},
		message.RunProcessSSHLoadConfig{
			Host: host.Host{
				ID:               1,
				Title:            "Mock Host 1",
				Description:      "",
				Group:            "Group 1",
				Address:          "localhost",
				RemotePort:       "2222",
				LoginName:        "root",
				IdentityFilePath: "id_rsa",
				SSHHostConfig:    &sshconfig.Config{},
			},
		},
	}, dst)

	// Check that hosts are filtered by Title
	require.Equal(t, "Mock Host 1", lm.Items()[0].(ListItemHost).Title())
	require.Equal(t, "Mock Host 2", lm.Items()[1].(ListItemHost).Title())
	// Check that currently selected item is "1"
	require.Equal(t, 1, lm.SelectedItem().(ListItemHost).ID)

	// Test loadHosts function when a group is selected
	storage = testutils.NewMockStorage(false)
	lm = New(
		context.TODO(),
		storage,
		&state.State{Group: "Group 2"},
		&mocklogger.Logger{},
	)
	lm.Init()
	require.Len(t, lm.Items(), 1)
	require.Equal(t, "Mock Host 2", lm.SelectedItem().(ListItemHost).Title())

	// Now test initialLoad function simulating a broken storage
	storageShouldFail = true
	storage = testutils.NewMockStorage(storageShouldFail)
	lm = New(
		context.TODO(),
		storage,
		&state.State{}, // we don't need app state, as error should be reported before we can even use it
		&mocklogger.Logger{},
	)
	teaCmd = lm.Init()

	// Check that ExitWithError{} was found among returned messages, which indicate that
	// something is wrong with the storage
	require.Equal(t, "mock error", teaCmd().(message.ExitWithError).Err.Error())
}

func Test_listModel_Change_Selection(t *testing.T) {
	tests := []struct {
		tea.KeyPressMsg

		name                   string
		expectedSelectionIndex int
	}{
		// Simulate focus next event
		{
			tea.KeyPressMsg{Code: 'j'},
			"Select next using 'j' key",
			2,
		},
		{
			tea.KeyPressMsg{Code: tea.KeyDown},
			"Select next using '↓' key",
			2,
		},
		{
			tea.KeyPressMsg{Code: tea.KeyTab},
			"Select next using 'tab' key",
			2,
		},
		// Simulate focus previous event
		{
			tea.KeyPressMsg{Code: 'k'},
			"Select previous using 'k' key",
			0,
		},
		{
			tea.KeyPressMsg{Code: tea.KeyUp},
			"Select previous using '↑' key",
			0,
		},
		{
			tea.KeyPressMsg{
				Code: tea.KeyTab,
				Mod:  tea.ModShift,
			},
			"Select previous using 'shift+tab' key",
			0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := *newMockModel(false)
			// Select item at index 1. We need this preselection in order
			// to test 'focus previous' and 'focus next' messages
			model.Select(1)

			// Receive updated model
			model.Update(tt.KeyPressMsg)

			// Check if the selected index is correct
			require.Equal(t, tt.expectedSelectionIndex, model.Index())
		})
	}
}

// When remove mode is enabled, test confirm action event.
// Once confirmed, the item should be removed rom the list.
// However, we can't check whether the item was really deleted
// from the database, as we would have to wait for a while.
func TestRemoveItem(t *testing.T) {
	tests := []struct {
		name          string
		model         Model
		mode          string
		want          interface{}
		preselectItem int
		expectedItems int
	}{
		{
			name:          "Remove item success",
			model:         *newMockModel(false),
			mode:          modeRemoveItem,
			preselectItem: 0, // It's already '0' by default. Just to be more explicit
			want: []tea.Msg{
				message.HideUINotification{ComponentName: "hostlist"},
				// Because we remote item "Mock Host 1" (which has index 0), we should ensure that next available item will be focused
				message.HostSelect{HostID: 2},
				message.RunProcessSSHLoadConfig{
					Host: host.Host{
						ID:               2,
						Title:            "Mock Host 2",
						Description:      "",
						Group:            "Group 2",
						Address:          "localhost",
						RemotePort:       "2222",
						LoginName:        "root",
						IdentityFilePath: "id_rsa",
						SSHHostConfig:    &sshconfig.Config{},
					},
				},
			},
			expectedItems: 2,
		},
		{
			// Checking this because there is a focusing problem in bubbles/list component
			// when remove last item, the component does not set focus on any item.
			name:          "Remove LAST item success",
			model:         *newMockModel(false),
			mode:          modeRemoveItem,
			preselectItem: 2, // We have 3 items in the mock storage. Selecting the last one
			want: []tea.Msg{
				message.HideUINotification{ComponentName: "hostlist"},
				// Because we remote item "Mock Host 1" (which has index 0), we should ensure that next available item will be focused
				message.HostSelect{HostID: 2},
				message.RunProcessSSHLoadConfig{
					Host: host.Host{
						ID:               2,
						Title:            "Mock Host 2",
						Description:      "",
						Group:            "Group 2",
						Address:          "localhost",
						RemotePort:       "2222",
						LoginName:        "root",
						IdentityFilePath: "id_rsa",
						SSHHostConfig:    &sshconfig.Config{},
					},
				},
			},
			expectedItems: 2,
		},
		{
			name:  "Remove item error because of the database error",
			model: *newMockModel(true),
			mode:  modeRemoveItem,
			want: []tea.Msg{
				message.ErrorOccurred{Err: errors.New("mock error")},
			},
			expectedItems: 3,
		},
		{
			name:  "Remove item error wrong item selected",
			model: *newMockModel(false),
			mode:  modeRemoveItem,
			want: []tea.Msg{
				message.ErrorOccurred{Err: errors.New("you must select an item")},
			},
			preselectItem: 10,
			expectedItems: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.model.logger = &mocklogger.Logger{}
			// Preselect item
			tt.model.Select(tt.preselectItem)
			// Set mode removeMode
			tt.model.mode = tt.mode
			// Call remove function
			cmd := tt.model.removeItem()
			// Cmd() can return a sequence or tea.Msg
			var actual []tea.Msg
			testutils.CmdToMessage(cmd, &actual)
			require.ElementsMatch(t, tt.want, actual, "Wrong message type")
			// Get all items from the database without error
			items, _ := tt.model.repo.GetAll()
			// Make sure that the list contains expected quantity of ite,s after remove operation
			require.Len(t, items, tt.expectedItems)
		})
	}
}

func TestConfirmAction(t *testing.T) {
	// Test the fallback option when there is no active mode
	// Create a new model. There is no special mode (like for instance, "remove item" mode)
	model := newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// Imagine that user triggers confirm action
	cmd := model.confirmAction()
	// When cancel action, we reset mode and return back to normal state
	require.Equal(t, modeDefault, model.mode)
	// Because there is no active mode, model should ignore the event
	require.Nil(t, cmd)

	// Now test remove item mode
	model = newMockModel(false)
	// Now we enable remove mode
	model.mode = modeRemoveItem
	// Imagine that user triggers confirm action
	cmd = model.confirmAction()
	// When confirm action is triggered, we reset mode and return back to normal state
	require.Equal(t, modeDefault, model.mode)
	// cmd should not be nil because when we modify storage, some Cmds will be dispatched
	require.IsType(t, tea.Cmd(nil), cmd)

	// Now test copy ssh ID item mode
	model = newMockModel(false)
	// Now we enable copy SSG ID mode
	model.mode = modeSSHCopyID
	// Imagine that user triggers confirm action
	cmd = model.confirmAction()
	// When confirm action is triggered, we reset mode and return back to normal state
	require.Equal(t, modeDefault, model.mode)
	// cmd should not be nil because when we modify storage, some Cmds will be dispatched
	require.IsType(t, tea.Cmd(nil), cmd)

	// Now test close app mode
	model = newMockModel(false)
	// Now we enable close application mode
	model.mode = modeCloseApp
	// Imagine that user triggers confirm action
	cmd = model.confirmAction()
	// When confirm action is triggered, we reset mode and return back to normal state
	require.Equal(t, modeDefault, model.mode)
	// If this mode is confirm the model should dispatch QuitMsg
	require.IsType(t, tea.QuitMsg{}, cmd())
}

func TestEnterSSHCopyIDMode(t *testing.T) {
	// Create a new model
	model := *newMockModel(false)
	// Select non-existent index
	model.Select(10)
	// Call enterRemoveItemMode function
	cmd := model.enterSSHCopyIDMode()
	// and make sure that mode is unchanged
	require.Empty(t, model.mode)
	// cmd() should return msgErrorOccurred error
	require.IsType(t, message.ErrorOccurred{}, cmd(), "Wrong message type")

	// Now select an existing item in the host list
	model.Select(0)
	// Call enterRemoveItemMode function
	cmd = model.enterSSHCopyIDMode()
	// cmd should be equal to nil
	require.Nil(t, cmd, "Wrong message type")
	// Ensure that we entered remove mode and title is updated
	require.Equal(t, modeSSHCopyID, model.mode)
	require.Equal(t, "copy ssh key to the remote host? (y/N)", utils.StripStyles(model.Title))
}

func TestEnterRemoveItemMode(t *testing.T) {
	// Create a new model
	model := *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// Select non-existent index
	model.Select(10)
	// Call enterRemoveItemMode function
	cmd := model.enterRemoveItemMode()
	// and make sure that mode is unchanged
	require.Empty(t, model.mode)
	// cmd() should return msgErrorOccurred error
	require.IsType(t, message.ErrorOccurred{}, cmd(), "Wrong message type")

	// Create another model
	model = *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// Select a first item, which is valid
	model.Select(0)
	// Call enterRemoveItemMode function
	cmd = model.enterRemoveItemMode()
	// cmd should be equal to nil
	require.Nil(t, cmd, "Wrong message type")
	// Ensure that we entered remove mode and title is updated
	require.Equal(t, modeRemoveItem, model.mode)
	require.Equal(t, "delete \"Mock Host 1\"? (y/N)", utils.StripStyles(model.Title))
}

func TestExitRemoveItemMode(t *testing.T) {
	// Create a new model
	model := *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// Select a first item, which is valid
	model.Select(0)
	// Call enterRemoveItemMode function
	model.enterRemoveItemMode()
	// Ensure that we entered remove mode
	require.Equal(t, modeRemoveItem, model.mode)

	// Reject the action by pressing 'n' (it can be any key apart from 'y')
	_, cmd := model.Update(tea.KeyPressMsg{Code: 'n'})

	expected := []tea.Msg{
		// Because we remote item "Mock Host 1" (which has index 0), we should ensure that next available item will be focused
		message.HostSelect{HostID: 1},
		message.RunProcessSSHLoadConfig{
			Host: host.Host{
				ID:               1,
				Title:            "Mock Host 1",
				Description:      "",
				Group:            "Group 1",
				Address:          "localhost",
				RemotePort:       "2222",
				LoginName:        "root",
				IdentityFilePath: "id_rsa",
				SSHHostConfig:    &sshconfig.Config{},
			},
		},
	}

	var actual []tea.Msg
	testutils.CmdToMessage(cmd, &actual)
	require.Equal(t, expected, actual, "Wrong message type")

	// Ensure that model exited remove move
	require.Equal(t, modeDefault, model.mode)
}

func TestListTitleUpdate(t *testing.T) {
	// 1 Call updateTitle when host is not selected
	model := *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// Select non-existent item
	model.Select(10)
	// Call updateTitle function, but it will fail, however without throwing any errors
	model.updateTitle()
	// Check that model is not nil
	require.NotNil(t, model)

	// 2 Call updateTitle when removeMode is active
	model = *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// Select a host by valid index
	model.Select(0)
	// Enter remove mode
	model.enterRemoveItemMode()
	// Call updateTitle function
	model.updateTitle()
	// Check that app is now asking for a confirmation before delete
	require.Equal(t, "delete \"Mock Host 1\"? (y/N)", utils.StripStyles(model.Title))

	// 3 Call updateTitle selected a host
	model = *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// Select a host by valid index
	model.Select(0)
	// Call updateTitle function
	model.updateTitle()
	// Check that app is displaying ssh connection string.
	require.Equal(t, "ssh -i id_rsa -p 2222 -l root localhost", utils.StripStyles(model.Title))

	// 4 Call updateTitle selected a host and group is selected.
	model = *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	//
	model.appState.Group = "Group 1"
	// Select a host by valid index
	model.Select(0)
	// Call updateTitle function
	model.updateTitle()
	// Check that app is displaying ssh connection string prepended by a group abbreviation.
	require.Equal(t, "G1  ssh -i id_rsa -p 2222 -l root localhost", utils.StripStyles(model.Title))

	// 5 Call updateTitle when exiting app.
	model = *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// Enter exit app mode
	model.enterCloseAppMode()
	// Call updateTitle function
	model.updateTitle()
	// Check that app is asking the user for confirmation.
	require.Equal(t, "close app? (y/N)", utils.StripStyles(model.Title))
}

func TestModel_title_when_app_just_starts(t *testing.T) {
	// This is just a sanity test, which checks title update function
	model := *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	// When app just starts, it should display "press 'n' to add a new host"
	require.Equal(t, "press 'n' to add a new host", utils.StripStyles(model.Title))
	// When press 'down' key, it should display a proper ssh connection string
	model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, "ssh -i id_rsa -p 2222 -l root localhost", utils.StripStyles(model.Title))
}

func TestModel_title_when_filter_is_enabled(t *testing.T) {
	// Test bugfix for https://github.com/grafviktor/goto/issues/37
	model := *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	assert.Equal(t, list.Unfiltered, model.FilterState())
	// Enable filter
	model.Update(tea.KeyPressMsg{Code: '/'})
	assert.Equal(t, list.Filtering, model.FilterState())
	model.Update(tea.KeyPressMsg{Text: "3"})
	// Press down key and make sure that title is properly updated
	model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, list.FilterApplied, model.FilterState())
	require.Equal(t, "ssh -i id_rsa -p 2222 -l root localhost", utils.StripStyles(model.Title))
}

func TestCmdSSHConnectPreview(t *testing.T) {
	tests := []struct {
		name     string
		host     host.Host
		expected string
	}{
		{
			name: "YAML file host",
			host: host.Host{
				Title:            "MOCK_HOST_1",
				Address:          "localhost",
				RemotePort:       "2222",
				LoginName:        "root",
				IdentityFilePath: "id_rsa",
				StorageType:      constant.HostStorageType.YAMLFile,
			},
			expected: "ssh -i id_rsa -p 2222 -l root localhost",
		},
		{
			name: "SSH config host",
			host: host.Host{
				Title: "MOCK_HOST_2",
				SSHHostConfig: &sshconfig.Config{
					Hostname:     "localhost",
					IdentityFile: "id_rsa",
					Port:         "2222",
					User:         "root",
				},
				StorageType: constant.HostStorageType.SSHConfig,
			},
			expected: "ssh root@localhost -p 2222",
		},
		{
			name: "SSH config host, config not yet loaded",
			host: host.Host{
				Title:         "MOCK_HOST_3",
				SSHHostConfig: nil,
				StorageType:   constant.HostStorageType.SSHConfig,
			},
			expected: "ssh MOCK_HOST_3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := cmdSSHConnectPreview(tt.host)
			require.Equal(t, tt.expected, actual)
		})
	}
}

func TestModel_editItem(t *testing.T) {
	// Test edit item function by making sure that it's returning correct messages

	// First case - when host is not selected in the list of hosts.
	// We should receive an error because there is nothing to edit
	storage := testutils.NewMockStorage(false)
	lm := New(
		context.TODO(),
		storage,
		&state.State{}, // we don't need app state, as error should be reported before we can even use it
		&mocklogger.Logger{},
	)
	lm.logger = &mocklogger.Logger{}
	teaCmd := lm.editItem()

	require.IsType(t, message.ErrorOccurred{}, teaCmd())

	// Second case - we select a host from the list and sending a message to parent form
	// That a host with a certain ID is ready to be modified.
	//
	// Note, that here we use NewMockListModel instead of just 'list.New(...)' like in the first case
	// we need it to automatically preselect first item from the list of hosts and NewMockListModel
	// will do that for us
	lm = newMockModel(false)
	lm.logger = &mocklogger.Logger{}

	teaCmd = lm.editItem()

	var dst []tea.Msg
	testutils.CmdToMessage(teaCmd, &dst)

	require.Contains(t, dst, message.ViewHostEditOpen{HostID: 1})
	require.Contains(t, dst, message.RunProcessSSHLoadConfig{Host: lm.SelectedItem().(ListItemHost).Host})
}

func TestModel_copyItem(t *testing.T) {
	// First case - test that we receive an error when item is not selected
	storageShouldFail := true
	storage := testutils.NewMockStorage(storageShouldFail)
	lm := New(context.TODO(), storage, &state.State{}, &mocklogger.Logger{})
	teaCmd := lm.copyItem()
	require.Equal(t, itemNotSelectedErrMsg, teaCmd().(message.ErrorOccurred).Err.Error())

	// Second case: storage is OK, and we have to ensure that copied host title as we expect it to be:
	lm = newMockModel(false)
	lm.logger = &mocklogger.Logger{}

	lm.copyItem()
	host, err := lm.repo.Get(3)
	require.NoError(t, err)
	require.Equal(t, "Mock Host 1 (1)", host.Title)
}

func TestModel_updateKeyMap(t *testing.T) {
	// Case 1: Test that if a host list contains items and item is selected, then all keyboard shortcuts are shown on the screen
	lm := *newMockModel(false)
	lm.logger = &mocklogger.Logger{}
	lm.Init()

	// Actually "displayedKeys" will also contain cursor up and cursor down and help keybindings,
	// but we're ignoring them in this test
	displayedKeys := lm.keyMap.ShortHelp()
	availableKeys := newDelegateKeyMap()

	require.Len(t, displayedKeys, 6)
	require.Contains(t, displayedKeys, availableKeys.append)
	require.Contains(t, displayedKeys, availableKeys.clone)
	require.Contains(t, displayedKeys, availableKeys.connect)
	require.Contains(t, displayedKeys, availableKeys.edit)
	require.Contains(t, displayedKeys, availableKeys.remove)

	// Case 2: Test that if a host list does not contain any items,
	// then some of the keyboard shortcuts should NOT be shown.
	// Removing all hosts.
	lm.enterRemoveItemMode()
	lm.Update(tea.KeyPressMsg{Code: 'y'})
	lm.enterRemoveItemMode()
	lm.Update(tea.KeyPressMsg{Code: 'y'})
	lm.enterRemoveItemMode()
	lm.Update(tea.KeyPressMsg{Code: 'y'})

	displayedKeys = lm.keyMap.ShortHelp()

	// Only "new" and "change group" shortcuts are available
	require.Len(t, displayedKeys, 2)
	require.Contains(t, displayedKeys, availableKeys.append)
	require.NotContains(t, displayedKeys, availableKeys.clone)
	require.NotContains(t, displayedKeys, availableKeys.connect)
	require.NotContains(t, displayedKeys, availableKeys.edit)
	require.NotContains(t, displayedKeys, availableKeys.remove)
}

func TestUpdate_TeaSizeMsg(t *testing.T) {
	// Test that if model is ready, WindowSizeMsg message will update inner model size
	model := *newMockModel(false)
	model.logger = &mocklogger.Logger{}
	model.Update(tea.WindowSizeMsg{Width: 100, Height: 100})

	require.Positive(t, model.Height())
	require.Positive(t, model.Width())
}

func TestView_RenderedWidthStaysWithinWindow(t *testing.T) {
	model := newMockModel(false)
	// A long title is truncated inside the list. The shortcut row is what used
	// to spill out and pull every other row with it.
	model.Title = strings.Repeat("ssh user@very-long-host ", 8)

	for _, width := range []int{36, 48, 63, 80, 128} {
		model.Update(tea.WindowSizeMsg{Width: width, Height: 18})
		got := lipgloss.Width(model.View().Content)
		require.LessOrEqual(t, got, width, "window %d", width)
	}

	model.Update(tea.WindowSizeMsg{Width: 63, Height: 18})
	narrow := utils.StripStyles(model.View().Content)
	require.NotContains(t, narrow, "? more")

	model.Update(tea.WindowSizeMsg{Width: 160, Height: 24})
	wide := utils.StripStyles(model.View().Content)
	require.Contains(t, wide, "quit")
	require.Contains(t, wide, "? more")
}

func TestUpdate_HostSSHConfigLoaded(t *testing.T) {
	// Test that host receives SSH expectedConfig once HostConfigLoaded message is dispatched
	lm := *newMockModel(false)
	lm.Init()
	expectedConfig := sshconfig.Config{
		Hostname:     "mock_hostname",
		IdentityFile: "/tmp",
		Port:         "9999",
		User:         "mock_username",
	}
	lm.Update(message.HostSSHConfigLoadComplete{
		HostID: 1,
		Config: expectedConfig,
	})

	actualConfig := lm.Items()[0].(ListItemHost).SSHHostConfig
	require.Equal(t, &expectedConfig, actualConfig)
}

func TestUpdate_HostUpdated(t *testing.T) {
	// Test that host is updated when hostlist model receives message.HostUpdated.
	lm := *newMockModel(false)
	lm.Init()

	// Check that the host we're going to update exists and has the expected title
	require.Equal(t, "Mock Host 1", lm.Items()[0].(ListItemHost).Title())

	updatedHost := host.Host{
		ID:               1,
		Title:            "Mock Host 11",
		Description:      "Mock Host Updated",
		Address:          "mock_hostname",
		RemotePort:       "9999",
		LoginName:        "mock_username",
		IdentityFilePath: "/tmp",
		SSHHostConfig:    nil,
	}

	lm.Update(message.HostUpdate{Host: updatedHost})
	require.Equal(t, updatedHost, lm.Items()[0].(ListItemHost).Host)

	// Also check that host is inserted into a correct position of the hostlist model
	updatedHost = host.Host{
		ID:               1,
		Title:            "zzz", // Title is now updated, the host should be positioned at the last index
		Description:      "Mock Host Updated",
		Address:          "mock_hostname",
		RemotePort:       "9999",
		LoginName:        "mock_username",
		IdentityFilePath: "/tmp",
		SSHHostConfig:    nil,
	}

	lm.Update(message.HostUpdate{Host: updatedHost})
	lastIndex := 2
	require.Equal(t, updatedHost, lm.Items()[lastIndex].(ListItemHost).Host)
}

func TestUpdate_HostCreated(t *testing.T) {
	// Test that when host is created it is appended to the host list and
	// its visual position in the list of hosts is correct
	lm := *newMockModel(false)
	lm.Init()

	require.Equal(t, "Mock Host 1", lm.Items()[0].(ListItemHost).Title())

	createdHost1 := host.Host{
		ID:               999,
		Title:            "AAA new host", // Should be positioned first
		Description:      "Mock Host Updated",
		Address:          "mock_hostname",
		RemotePort:       "9999",
		LoginName:        "mock_username",
		IdentityFilePath: "/tmp",
		SSHHostConfig:    nil,
	}

	lm.Update(message.HostCreate{Host: createdHost1})
	require.Len(t, lm.Items(), 4, "Wrong host list size")
	require.Equal(t, createdHost1, lm.Items()[0].(ListItemHost).Host)

	// Also check that host is inserted into a correct position of the hostlist model
	createdHost2 := host.Host{
		ID:               666,
		Title:            "ZZZ new host", // Should be positioned at last index
		Description:      "Mock Host Updated",
		Address:          "mock_hostname",
		RemotePort:       "9999",
		LoginName:        "mock_username",
		IdentityFilePath: "/tmp",
		SSHHostConfig:    nil,
	}

	lm.Update(message.HostCreate{Host: createdHost2})
	require.Len(t, lm.Items(), 5, "Wrong host list size")
	lastIndex := 4 // because we have 5 hosts in total
	require.Equal(t, createdHost2, lm.Items()[lastIndex].(ListItemHost).Host)
}

func TestUpdate_GroupListSelectItem(t *testing.T) {
	// Test when select group, the model must reload hosts and reset filter
	model := newMockModel(false)
	// Load All items from the collection
	require.Len(t, model.Items(), 3)
	// Enable filter
	model.Update(tea.KeyPressMsg{Code: '/'})
	require.Equal(t, list.Filtering, model.FilterState())

	// Dispatch message
	model.Update(message.GroupSelect{Name: "Group 1"})

	// Now test, that there is only a single list in the collection
	require.Len(t, model.Items(), 1)
	// Filtering is off
	require.Equal(t, list.Unfiltered, model.FilterState())
}

func TestUpdate_msgHideNotification(t *testing.T) {
	// Test that title resets back to normal when hiding notification
	model := newMockModel(false)
	model.showingNotification = true
	model.Title = "Mock notification message"

	model.Update(message.HideUINotification{ComponentName: "hostlist"})

	// Ensure that notification returned back to normal when hid the notification message.
	require.Equal(t, "ssh -i id_rsa -p 2222 -l root localhost", utils.StripStyles(model.Title))
}

func TestUpdate_msgSecondClickTimeOut(t *testing.T) {
	model := newMockModel(false)
	model.waitForSecondClick = true
	model.Update(msgSecondClickTimeOut{})
	require.False(t, model.waitForSecondClick)
}

func Test_handleKeyboardEvent_cancelWhileFiltering(t *testing.T) {
	// Test that when user presses 'Esc' key while filtering, the model doesn't lose focus
	// Create model
	model := newMockModel(false)
	model.Init()

	// Make sure there are 3 items in the collection
	require.Len(t, model.VisibleItems(), 3)

	// Check that first item is selected
	require.IsType(t, ListItemHost{}, model.SelectedItem())
	require.Equal(t, "Mock Host 1", model.SelectedItem().(ListItemHost).Title())

	// Check that current status is "Unfiltered" and then enter filtering mode
	require.Equal(t, list.Unfiltered, model.FilterState())
	model.Update(tea.KeyPressMsg{Code: '/'})
	require.Equal(t, list.Filtering, model.FilterState())

	// When in filter mode type '2', so only "Mock Host 2" will become visible
	_, cmds := model.Update(tea.KeyPressMsg{Text: "2"})

	// Extract batch messages returned by the model
	msgs := []tea.Msg{}
	testutils.CmdToMessage(cmds, &msgs)

	// Send those messages back to the model
	for _, m := range msgs {
		model.Update(m)
	}

	require.Len(t, model.VisibleItems(), 1)

	// When in filter mode type 'Esc', and ensure that we exited filter mode but the
	// focus is set on the first item from the search results
	_, cmds = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	// Extract batch messages returned by the model
	testutils.CmdToMessage(cmds, &msgs)

	// Send those messages back to the model
	for _, m := range msgs {
		model.Update(m)
	}

	require.Equal(t, list.Unfiltered, model.FilterState())
	require.Len(t, model.VisibleItems(), 3)
	// By triggering filter, though we haven't selected anything, we implicitly selected the first item from the search results
	require.Equal(t, "Mock Host 2", model.SelectedItem().(ListItemHost).Title())
}

func Test_handleKeyboardEvent_clearFilter(t *testing.T) {
	// When enable filter and then focus a host (while still in filtering mode)
	// and after that press Escape button (to exit from filter mode),
	// we must ensure that focus hasn't changed and the same host is still
	// focused which was selected when filter was enabled.
	model := newMockModel(false)
	model.Init()

	// Make sure there are 3 items in the collection
	require.Len(t, model.VisibleItems(), 3)

	// Check that first item is selected
	require.IsType(t, ListItemHost{}, model.SelectedItem())
	require.Equal(t, "Mock Host 1", model.SelectedItem().(ListItemHost).Title())

	// Check that current status is "Unfiltered" and then enter filtering mode
	require.Equal(t, list.Unfiltered, model.FilterState())
	model.Update(tea.KeyPressMsg{Code: '/'})
	require.Equal(t, list.Filtering, model.FilterState())

	// When in filter mode type '2', so only "Mock Host 2" will become visible
	_, cmds := model.Update(tea.KeyPressMsg{Text: "2"})

	// Extract batch messages returned by the model
	msgs := []tea.Msg{}
	testutils.CmdToMessage(cmds, &msgs)

	// Send those messages back to the model
	for _, m := range msgs {
		model.Update(m)
	}

	require.Len(t, model.VisibleItems(), 1)

	// When in filter mode press 'Enter', and ensure that
	// focus is set to host "Mock Host 2"
	_, cmds = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Extract batch messages returned by the model
	testutils.CmdToMessage(cmds, &msgs)
	for _, m := range msgs {
		model.Update(m)
	}
	// Check that we're still in filter mode when pressed Enter
	require.Equal(t, list.FilterApplied, model.FilterState())
	require.Len(t, model.VisibleItems(), 1)
	// And check that now "Mock Host 2" is selected
	require.Equal(t, "Mock Host 2", model.SelectedItem().(ListItemHost).Title())

	// Now press 'Esc', and ensure that we exited filter mode but the
	// focus is set on the same item which was focused while we were in filter mode
	_, cmds = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	// Extract batch messages returned by the model
	testutils.CmdToMessage(cmds, &msgs)
	for _, m := range msgs {
		model.Update(m)
	}
	require.Len(t, model.VisibleItems(), 3)
	require.Equal(t, list.Unfiltered, model.FilterState())
	require.Equal(t, "Mock Host 2", model.SelectedItem().(ListItemHost).Title())
}

// In this test we check that when the user presses "q" in the host list, the app asks whether
// it should close, and that "Y" confirms and quits.
func Test_HandleKeyboardEvent_Q(t *testing.T) {
	// If press "q", the app should ask the user whether it wants to close the program.
	model := newMockModel(false)
	model.Init()

	_, cmd := model.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	require.Nil(t, cmd)
	require.Equal(t, modeCloseApp, model.mode)
	require.Equal(t, "close app? (y/N)", utils.StripStyles(model.Title))

	_, cmd = model.Update(tea.KeyPressMsg{Code: 'Y', Text: "Y"})
	require.IsType(t, tea.QuitMsg{}, cmd())
}

func Test_handleKeyboardEvent_selectGroup(t *testing.T) {
	model := newMockModel(false)
	model.Init()
	_, cmd := model.Update(tea.KeyPressMsg{Code: 'z'})
	res := cmd()
	require.IsType(t, message.ViewGroupListOpen{}, res)
}

func Test_handleKeyboardEvent_connect(t *testing.T) {
	// Check that when we press Enter button while host is selected
	// we dispatch processConstruct command from the host list model
	model := newMockModel(false)
	model.Init()

	// Make sure there are 3 items in the collection
	require.Len(t, model.VisibleItems(), 3)
	// Check that first item is selected
	require.IsType(t, ListItemHost{}, model.SelectedItem())
	require.Equal(t, "Mock Host 1", model.SelectedItem().(ListItemHost).Title())

	// Hit enter
	_, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, message.RunProcessSSHConnect{}, cmd())
}

func Test_handleKeyboardEvent_copyID(t *testing.T) {
	// Just check that we enter copyID mode when a host is selected and press "t" button
	model := newMockModel(false)
	model.Init()

	// Make sure there are 3 items in the collection
	require.Len(t, model.VisibleItems(), 3)
	// Check that first item is selected
	require.IsType(t, ListItemHost{}, model.SelectedItem())
	require.Equal(t, "Mock Host 1", model.SelectedItem().(ListItemHost).Title())

	_, cmds := model.Update(tea.KeyPressMsg{
		Code: 't',
	})

	msgs := []tea.Msg{}
	testutils.CmdToMessage(cmds, &msgs)
	for _, m := range msgs {
		model.Update(m)
	}

	require.Equal(t, modeSSHCopyID, model.mode)
}

func Test_handleKeyboardEvent_remove(t *testing.T) {
	// Just check that we enter removeItem mode when a host is selected and press "t" button
	model := newMockModel(false)
	model.Init()

	// Make sure there are 3 items in the collection
	require.Len(t, model.VisibleItems(), 3)
	// Check that first item is selected
	require.IsType(t, ListItemHost{}, model.SelectedItem())
	require.Equal(t, "Mock Host 1", model.SelectedItem().(ListItemHost).Title())

	_, cmds := model.Update(tea.KeyPressMsg{Code: 'x'})

	msgs := []tea.Msg{}
	testutils.CmdToMessage(cmds, &msgs)
	for _, m := range msgs {
		model.Update(m)
	}

	require.Equal(t, modeRemoveItem, model.mode)
}

func Test_constructProcessCmd(t *testing.T) {
	// Test that we receive expected messages when invoke constructProcessCmd function
	lm := *newMockModel(false)
	lm.Init()
	connectSSHResultCmd := lm.constructProcessCmd(constant.ProcessTypeSSHConnect)
	selectedHost := lm.SelectedItem().(ListItemHost).Host
	require.Equal(t, message.RunProcessSSHConnect{Host: selectedHost}, connectSSHResultCmd())

	sshCopyID := lm.constructProcessCmd(constant.ProcessTypeSSHCopyID)
	require.Equal(t, message.RunProcessSSHCopyID{Host: selectedHost}, sshCopyID())
}

func TestUpdate_SearchFunctionOfInnerModelIsNotRegressed(t *testing.T) {
	// Test that filtering is working properly

	// Create mock storage which contains hosts:
	// "Mock Host 1"
	// "Mock Host 2"
	// "Mock Host 3"
	storage := testutils.NewMockStorage(false)
	fakeAppState := state.State{Selected: 1}

	// Create model
	model := New(context.TODO(), storage, &fakeAppState, &mocklogger.Logger{})
	model.logger = &mocklogger.Logger{}
	model.Init()

	// Make sure there are 3 items in the collection
	assert.Len(t, model.VisibleItems(), 3)

	// Enable filtering mode
	model.Update(tea.KeyPressMsg{Code: '/'})

	// Check that filtering mode is enabled
	assert.True(t, model.SettingFilter())

	// Now press "1" button. Only one item should left in the host list - with title: "Mock Host 1"
	_, cmds := model.Update(tea.KeyPressMsg{Text: "1"})

	// Extract batch messages from cmd
	msgs := []tea.Msg{}
	testutils.CmdToMessage(cmds, &msgs)

	// Feed all messages one by one to the model
	for _, msg := range msgs {
		model.Update(msg)
	}

	// Ensure, that only one item left in the list (which is "Mock Host 1")
	require.Len(t, model.VisibleItems(), 1)
}

func TestUpdate_ToggleBetweenScreenLayouts(t *testing.T) {
	// Create mock storage which contains hosts:
	// "Mock Host 1"
	// "Mock Host 2"
	// "Mock Host 3"
	storage := testutils.NewMockStorage(false)
	fakeAppState := state.State{Selected: 1}

	// Create model
	model := New(context.TODO(), storage, &fakeAppState, &mocklogger.Logger{})
	model.logger = &mocklogger.Logger{}
	model.Init()

	// Make sure there are 3 items in the collection
	assert.Len(t, model.VisibleItems(), 3)
	// Ensure that screen layout is not set
	layoutNotSet := constant.ScreenLayout("")
	assert.Equal(t, fakeAppState.ScreenLayout, layoutNotSet)

	// Toggle layout
	model.Update(tea.KeyPressMsg{Text: "v"})
	// Ensure that screen layout is equal to "compact"
	require.Equal(t, constant.ScreenLayoutCompact, fakeAppState.ScreenLayout)

	// Toggle layout again and check that it's now set to "normal"
	model.Update(tea.KeyPressMsg{Text: "v"})
	require.Equal(t, constant.ScreenLayoutDescription, fakeAppState.ScreenLayout)

	// Toggle layout again and check that it's now set to "group"
	model.Update(tea.KeyPressMsg{Text: "v"})
	require.Equal(t, constant.ScreenLayoutGroup, fakeAppState.ScreenLayout)
}

func Test_HandleKeyboardEvent_Escape(t *testing.T) {
	// If press Escape key, the app should ask the user whether
	// it wants to close the program
	model := newMockModel(false)
	_, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.Nil(t, cmd)
	require.Equal(t, modeCloseApp, model.mode)
	require.Equal(t, "close app? (y/N)", utils.StripStyles(model.Title))
}

func TestUpdate_HostFocusPreservedAfterClearFilterMessage(t *testing.T) {
	// Test that the same host is selected after we exit filter mode (clear filter with "Esc" button)

	// Create mock storage which contains hosts:
	// "Mock Host 1"
	// "Mock Host 2"
	// "Mock Host 3"
	storage := testutils.NewMockStorage(false)
	fakeAppState := state.State{Selected: 1}

	// Create model
	model := New(context.TODO(), storage, &fakeAppState, &mocklogger.Logger{})
	model.logger = &mocklogger.Logger{}
	model.Init()

	// Make sure there are 3 items in the collection
	assert.Len(t, model.VisibleItems(), 3)

	// Check that first item is selected
	assert.IsType(t, ListItemHost{}, model.SelectedItem())
	assert.Equal(t, "Mock Host 1", model.SelectedItem().(ListItemHost).Title())

	// Check that current status is "Unfiltered" and then enter filtering mode
	assert.Equal(t, list.Unfiltered, model.FilterState())
	model.Update(tea.KeyPressMsg{Code: '/'})
	assert.Equal(t, list.Filtering, model.FilterState())

	// When in filter mode type '2', so only "Mock Host 2" will become visible
	_, cmds := model.Update(tea.KeyPressMsg{Text: "2"})

	// Extract batch messages returned by the model
	msgs := []tea.Msg{}
	testutils.CmdToMessage(cmds, &msgs)

	// Send those messages back to the model
	for _, m := range msgs {
		model.Update(m)
	}

	assert.Len(t, model.VisibleItems(), 1)
}

func Test_displayNotificationMsg(t *testing.T) {
	modelInitialtitle := "ssh -i id_rsa -p 2222 -l root localhost"
	notificationMessageText := "Mock notification message"

	model := newMockModel(false)
	model.updateTitle()
	require.Equal(t, modelInitialtitle, model.Title)

	t.Run("Display notification message", func(t *testing.T) {
		cmd := model.displayNotificationMsg(notificationMessageText)
		require.True(t, model.showingNotification)
		require.Equal(t, model.Title, notificationMessageText)

		// Just to note - when we call cmd() , there is a timeout in this function, which we wait.
		// See displayNotificationMsg() implementation details.
		teaMsg := cmd()
		require.Equal(t, "HideUINotification", reflect.TypeOf(teaMsg).Name())
		model.Update(teaMsg)
		require.Equal(t, modelInitialtitle, model.Title)
	})

	t.Run("Display notification message and interrupt it by pressing on a keyboard", func(t *testing.T) {
		cmd := model.displayNotificationMsg(notificationMessageText)
		require.True(t, model.showingNotification)
		require.Equal(t, model.Title, notificationMessageText)

		// Now let's press a random keyboard button
		model.Update(tea.KeyPressMsg{Code: tea.KeySpace})
		// Immediatelly after that, the model should reset it's title to default
		require.Equal(t, modelInitialtitle, model.Title)

		teaMsg := cmd()
		require.Equal(t, "HideUINotification", reflect.TypeOf(teaMsg).Name())
		model.Update(teaMsg)
		require.Equal(t, modelInitialtitle, model.Title)
	})
}

func Test_buildHostSSHConfigLoadWaitCmd(t *testing.T) {
	storage := testutils.NewMockStorage(false)
	cmd := buildHostSSHConfigLoadWaitCmd(storage.Hosts[0], constant.ProcessTypeSSHLoadConfig, 1)
	msg, ok := cmd().(msgHostSSHConfigLoadWait)

	require.True(t, ok)
	require.Equal(t, storage.Hosts[0].ID, msg.hostID)
	require.Equal(t, constant.ProcessTypeSSHLoadConfig, msg.processType)
	require.Equal(t, 1, msg.attemptsLeft)
}

func Test_handleMouseMsg(t *testing.T) {
	mouseMsg := tea.MouseClickMsg{
		Button: tea.MouseLeft,
		// Why 6 ? We must simulate a click below hostlist header. I just know that header's height is 5.
		Y: 6,
	}

	t.Run("Hostlist is waiting for user action, mouse message should be ignored", func(t *testing.T) {
		m := newMockModel(false)
		m.mode = modeSSHCopyID
		cmd := m.handleMouseMsg(mouseMsg)
		require.Nil(t, cmd)
	})

	t.Run("Hostlist is in filter mode, mouse message should be ignored", func(t *testing.T) {
		m := newMockModel(false)
		m.SetFilterState(list.Filtering)
		cmd := m.handleMouseMsg(mouseMsg)
		require.Nil(t, cmd)
	})

	t.Run("Hostlist receives right mouse click, the message should be ignored", func(t *testing.T) {
		m := newMockModel(false)
		rightMouseMsg := mouseMsg
		rightMouseMsg.Button = tea.MouseRight
		cmd := m.handleMouseMsg(rightMouseMsg)
		require.Nil(t, cmd)
	})

	t.Run("Finally hostlist receives left mouse click and returns some tea.Cmd", func(t *testing.T) {
		m := newMockModel(false)
		cmd := m.handleMouseMsg(mouseMsg)
		require.NotNil(t, cmd)
	})
}

func Test_focusItem(t *testing.T) {
	var model *Model
	itemHeight := 3
	headerHeight := 5
	beforeEach := func() {
		model = newMockModel(false)
		model.SetHeight(15) // Required to display more than one item on the first page
	}

	t.Run("Click on paginator", func(t *testing.T) {
		beforeEach()
		model.SetHeight(5) // Decrease list height to simulate more than one page.
		paginatorPosition := model.paginatorRowPosition()

		cmd := model.focusItem(paginatorPosition)
		var msgs []tea.Msg
		testutils.CmdToMessage(cmd, &msgs)
		var msgNames []string
		for _, msg := range msgs {
			msgNames = append(msgNames, reflect.TypeOf(msg).Name())
		}
		require.Contains(t, msgNames, "HostSelect")
		require.Contains(t, msgNames, "RunProcessSSHLoadConfig")
	})

	t.Run("Click above the first item must be ignored", func(t *testing.T) {
		beforeEach()
		cmd := model.focusItem(4) // Click above the first item, assuming header height is 4.
		require.Nil(t, cmd)
	})

	t.Run("First click on an item must focus it and start timer for second click", func(t *testing.T) {
		beforeEach()
		assert.Equal(t, 0, model.Index())

		// Assuming header height is 5. Item height is 3, therefore headerHeight + 0 or 1 or 2, will point to item with index 0;
		// But headerHeight + 3 or 4 or 5 will point to item with index 1.
		cmd := model.focusItem(headerHeight + itemHeight)
		require.True(t, model.waitForSecondClick)
		require.Equal(t, 1, model.Index()) // The second item should be selected.

		var msgs []tea.Msg
		testutils.CmdToMessage(cmd, &msgs)
		var msgNames []string
		for _, msg := range msgs {
			msgNames = append(msgNames, reflect.TypeOf(msg).Name())
		}

		require.Contains(t, msgNames, "HostSelect")
		require.Contains(t, msgNames, "RunProcessSSHLoadConfig")
	})

	t.Run("Second click on an item must trigger SSH connection", func(t *testing.T) {
		beforeEach()
		model.waitForSecondClick = true

		cmd := model.focusItem(5)
		require.IsType(t, message.RunProcessSSHConnect{}, cmd())
	})
}

func Test_handlePaginatorClick(t *testing.T) {
	var model *Model
	beforeEach := func() {
		model = newMockModel(false)
		model.SetHeight(15) // 15 rows is enough to display 3 items from DB on a single page.
		model.waitForSecondClick = true
	}

	t.Run("If there is only a single page, then paginator click must be ignored", func(t *testing.T) {
		beforeEach()
		require.Equal(t, 1, model.Paginator.TotalPages)
		cmd := model.handlePaginatorClick()
		require.Nil(t, cmd)
		// Model must not reset click flag, when paginator click is ignored.
		require.True(t, model.waitForSecondClick)
		// Because there is only a single page, we're on first and last page at the same time.
		require.True(t, model.Paginator.OnFirstPage())
	})

	t.Run("Must go to next page if there is more than one page", func(t *testing.T) {
		beforeEach()
		model.SetHeight(5) // Decrease model height, it will give us 3 pages
		require.Equal(t, 3, model.Paginator.TotalPages)
		cmd := model.handlePaginatorClick()
		require.NotNil(t, cmd)
		// Model must reset click flag, when move to the next page.
		require.False(t, model.waitForSecondClick)
		// Because there is only a single page, we're on first and last page at the same time.
		require.False(t, model.Paginator.OnFirstPage())
	})

	t.Run("Must go to the first page when on last page and someone clicks on paginator", func(t *testing.T) {
		beforeEach()
		model.SetHeight(5) // Decrease model height, it will give us 3 pages
		require.Equal(t, 3, model.Paginator.TotalPages)
		model.handlePaginatorClick()
		model.handlePaginatorClick()
		require.True(t, model.Paginator.OnLastPage()) // Now we're on the last page.

		cmd := model.handlePaginatorClick() // Click one again
		require.NotNil(t, cmd)
		require.False(t, model.waitForSecondClick)
		require.True(t, model.Paginator.OnFirstPage()) // And ensure that we're on the first page.
	})

	t.Run("Must go to the first page when on last page and someone clicks on paginator", func(t *testing.T) {
		// This is what we test here:
		// When on the page before last and user clicks on paginator,
		// We need to focus last item on the last page, if item with
		// currently selected index is not present on the last page:

		// Page before last
		// | Page 1 * | Page 2 |
		// | Item 0   | Item 6 |
		// | Item 1   | Item 7 |
		// | Item 2   |        |
		// | Item 3   |        |
		// | Item 4   |        |
		// | Item 5 * |        |

		// Click on paginator, now we're on the last page, but item with such index
		// is not present on the last page, so we need to focus the last available item:
		// | Page 1 | Page 2 * |
		// | Item 0 | Item 6   |
		// | Item 1 | Item 7 * |
		// | Item 2 |          |
		// | Item 3 |          |
		// | Item 4 |          |
		// | Item 5 |          |

		beforeEach()
		itemsTotal := 8
		// Let's reset the model items, so we have more than 3 items in the list.
		model.SetItems([]list.Item{})
		items := model.Items()
		for id := range itemsTotal {
			h := host.NewHost(id, fmt.Sprintf("Mock Host %d", id), "", "localhost", "root", "id_rsa", "2222")
			items = append(items, ListItemHost{Host: h})
		}
		model.SetItems(items)
		model.SetHeight(25)
		require.Len(t, model.Items(), itemsTotal)
		require.True(t, model.Paginator.OnFirstPage())
		require.Equal(t, 2, model.Paginator.TotalPages)
		// There are 6 items on the first page: Item 0 to Item 5
		require.Equal(t, 6, model.Paginator.PerPage)
		// Select Item 5, which is last one on the current page.
		model.Select(5)
		require.Equal(t, 5, model.Index())
		// Switch to the last page.
		model.handlePaginatorClick()
		require.True(t, model.Paginator.OnLastPage())
		// Ensure that the last item on the last page is focused, which is Item 7.
		require.Equal(t, 7, model.Index())
	})
}

func Test_itemAt(t *testing.T) {
	var model *Model
	beforeEach := func() {
		model = newMockModel(false)
		model.SetHeight(15) // Required to display more than one item on the first page.
	}

	// Header offset is 4. The list has 3 items loaded from the database. In compact mode, each item has a height of 1.
	// Therefore, the host range is from 5 to 7. If click is below 5, it should return -1. If click is above 7, it should also return -1.
	t.Run("In compact mode", func(t *testing.T) {
		t.Run("Click above the first item must return negative index", func(t *testing.T) {
			beforeEach()
			model.onToggleLayout()
			require.Equal(t, constant.ScreenLayoutCompact, model.appState.ScreenLayout)
			index := model.itemAt(4)
			require.Equal(t, -1, index)
		})

		t.Run("Click on the first item must return index 0", func(t *testing.T) {
			beforeEach()
			model.onToggleLayout()
			require.Equal(t, constant.ScreenLayoutCompact, model.appState.ScreenLayout)
			index := model.itemAt(5)
			require.Equal(t, 0, index)
		})

		t.Run("Click on the second item must return index 1", func(t *testing.T) {
			beforeEach()
			model.onToggleLayout()
			require.Equal(t, constant.ScreenLayoutCompact, model.appState.ScreenLayout)
			index := model.itemAt(6)
			require.Equal(t, 1, index)
		})

		t.Run("Click below the last item must return negative index", func(t *testing.T) {
			beforeEach()
			model.onToggleLayout()
			require.Equal(t, constant.ScreenLayoutCompact, model.appState.ScreenLayout)
			index := model.itemAt(8)
			require.Equal(t, -1, index)
		})
	})

	// Header offset is 4. The list has 3 items loaded from the database. In default mode, each item has a height of 3.
	// Therefore, the host range is from 5 to 13. If click is below 5, it should return -1. If click is above 13, it should also return -1.
	t.Run("In default mode", func(t *testing.T) {
		t.Run("Click above the first item must return negative index", func(t *testing.T) {
			beforeEach()
			index := model.itemAt(4)
			require.Equal(t, -1, index)
		})

		t.Run("Click on the first item must return index 0", func(t *testing.T) {
			beforeEach()
			index := model.itemAt(5)
			require.Equal(t, 0, index)
		})

		t.Run("Click on the second item must return index 1", func(t *testing.T) {
			beforeEach()
			index := model.itemAt(8)
			require.Equal(t, 1, index)
		})

		t.Run("Click below the last item must return negative index", func(t *testing.T) {
			beforeEach()
			index := model.itemAt(14)
			require.Equal(t, -1, index)
		})
	})
}

func Test_onHostSSHConfigLoadWait(t *testing.T) {
	var model *Model
	var msg msgHostSSHConfigLoadWait
	beforeEach := func() {
		model = newMockModel(false)
		model.SetHeight(15) // Required to display more than one item on the first page.

		msg = msgHostSSHConfigLoadWait{
			hostID:       1,
			processType:  constant.ProcessTypeSSHConnect,
			attemptsLeft: 3,
		}
	}

	t.Run("If host changed since we started to fetch SSH config, then we must ignore this message",
		func(t *testing.T) {
			beforeEach()
			model.appState.Selected = 2 // Change selected host to another one
			cmd := model.onHostSSHConfigLoadWait(msg)
			require.Nil(t, cmd)
		})

	t.Run("If SSH config is ready, then we must continue the process", func(t *testing.T) {
		beforeEach()
		model.appState.Selected = 1 // Keep the same selected host
		cmd := model.onHostSSHConfigLoadWait(msg)
		require.IsType(t, message.RunProcessSSHConnect{}, cmd())
	})

	t.Run("If there are no attempts left, must return the error", func(t *testing.T) {
		beforeEach()
		msg.attemptsLeft = 0

		item := model.Items()[0].(ListItemHost)
		item.SSHHostConfig = nil
		model.SetItem(0, item)

		cmd := model.onHostSSHConfigLoadWait(msg)
		require.IsType(t, message.ErrorOccurred{}, cmd())
	})

	t.Run("If there are still attempts left, must return another wait message", func(t *testing.T) {
		beforeEach()
		msg.attemptsLeft = 1

		item := model.Items()[0].(ListItemHost)
		item.SSHHostConfig = nil
		model.SetItem(0, item)

		cmd := model.onHostSSHConfigLoadWait(msg)
		result := cmd()
		require.IsType(t, msgHostSSHConfigLoadWait{}, result)
		// Decrease attempts count
		require.Equal(t, 0, result.(msgHostSSHConfigLoadWait).attemptsLeft)
		// Preserve host ID
		require.Equal(t, msg.hostID, result.(msgHostSSHConfigLoadWait).hostID)
		// Keep the same process type
		require.Equal(t, msg.processType, result.(msgHostSSHConfigLoadWait).processType)
	})
}

// ==============================================
// ============== utility methods ===============
// ==============================================

func newMockModel(storageShouldFail bool) *Model {
	storage := testutils.NewMockStorage(storageShouldFail)
	mockState := state.State{Selected: 1}

	// Create listModel using constructor function (using 'New' is important to preserve hotkeys)
	lm := New(context.TODO(), storage, &mockState, &mocklogger.Logger{})

	items := make([]list.Item, 0)
	// Wrap hosts into List items
	hosts := storage.Hosts
	for _, h := range hosts {
		items = append(items, ListItemHost{Host: h})
	}

	lm.SetItems(items)

	return lm
}
