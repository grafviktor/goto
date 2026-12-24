// Package hostedit contains UI components for editing host model attributes.
package hostedit

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/constant"
	model "github.com/grafviktor/goto/internal/model/host"
	"github.com/grafviktor/goto/internal/model/sshconfig"
	"github.com/grafviktor/goto/internal/state"
	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
	"github.com/grafviktor/goto/internal/ui/message"
)

func TestNotEmptyValidator(t *testing.T) {
	tests := []struct {
		input    string
		expected error
	}{
		{"", errors.New("value is required")},
		{"non-empty", nil},
	}

	for _, test := range tests {
		result := notEmptyValidator(test.input)

		if (result == nil && test.expected != nil) || (result != nil && test.expected == nil) {
			t.Errorf("For input %q, expected error %v but got %v", test.input, test.expected, result)
		}

		if result != nil && result.Error() != test.expected.Error() {
			t.Errorf("For input %q, expected error %v but got %v", test.input, test.expected, result)
		}
	}
}

func TestNetworkPortValidator(t *testing.T) {
	tests := []struct {
		input    string
		expected error
	}{
		{"", nil},
		{"abc", errors.New("network port must be a number which is less than 65,535")},
		{"0", errors.New("network port must be a number which is less than 65,535")},
		{"65536", errors.New("network port must be a number which is less than 65,535")},
		{"123", nil},
	}

	for _, test := range tests {
		result := networkPortValidator(test.input)

		if (result == nil && test.expected != nil) || (result != nil && test.expected == nil) {
			t.Errorf("For input %q, expected error %v but got %v", test.input, test.expected, result)
		}

		if result != nil && result.Error() != test.expected.Error() {
			t.Errorf("For input %q, expected error %v but got %v", test.input, test.expected, result)
		}
	}
}

func TestGetKeyMap(t *testing.T) {
	host := model.Host{}
	// When title or address is selected, we can copy its values between each other using a shortcut
	underTest := getKeyMap(host, inputTitle)
	require.True(t, underTest.CopyInputValue.Enabled())
	underTest = getKeyMap(host, inputTitle)
	require.True(t, underTest.CopyInputValue.Enabled())

	// However, when any other input selected, this keyboard shortcut should NOT be available.
	underTest = getKeyMap(host, inputDescription)
	require.False(t, underTest.CopyInputValue.Enabled())

	// If host was loaded from read-only storage, then all hotkeys apart from 'Discard'
	// should be disabled independently from which input is selected.
	host.StorageType = constant.HostStorageType.SSHConfig
	for i := range 7 {
		underTest = getKeyMap(host, i)
		require.False(t, underTest.Up.Enabled(), "Input %s shoud be disabled", underTest.Up)
		require.False(t, underTest.Down.Enabled(), "Input %s shoud be disabled", underTest.Down)
		require.False(t, underTest.Save.Enabled(), "Input %s shoud be disabled", underTest.Save)
		require.False(t, underTest.CopyInputValue.Enabled(), "Input %s shoud be disabled", underTest.CopyInputValue)
		require.True(t, underTest.Discard.Enabled(), "Input %s shoud be disabled", underTest.Discard)
	}
}

func TestSave(t *testing.T) {
	hostEditModel := New(context.TODO(), testutils.NewMockStorage(true), MockAppState(), &mocklogger.Logger{})
	require.Equal(t, inputTitle, hostEditModel.focusedInput)

	hostEditModel.inputs[inputDescription].SetValue("test")
	hostEditModel.inputs[inputLogin].SetValue("root")
	hostEditModel.inputs[inputNetworkPort].SetValue("2222")
	hostEditModel.inputs[inputIdentityFile].SetValue("id_rsa")

	// Should fail because mandatory fields are not set
	messageSequence := hostEditModel.save(nil)

	require.Nil(t, messageSequence)
	require.Contains(t, hostEditModel.title, "not valid")

	hostEditModel.inputs[inputTitle].SetValue("test")
	hostEditModel.inputs[inputAddress].SetValue("localhost")

	messageSequence = hostEditModel.save(nil)

	require.NotNil(t, messageSequence)

	var dst []tea.Msg
	testutils.CmdToMessage(messageSequence, &dst)
	require.Contains(t, dst, message.ViewHostEditClose{})
	require.Contains(t, dst, message.HostSelect{HostID: 0})
}

func TestCopyInputValueFromTo(t *testing.T) {
	// Test copy values from title to hostname when create a new record in hosts database
	storageHostNoFound := testutils.NewMockStorage(true)
	hostEditModel := New(context.TODO(), storageHostNoFound, MockAppState(), &mocklogger.Logger{})
	// Check that selected input is title
	assert.Equal(t, inputTitle, hostEditModel.focusedInput)

	// Type word 'test' in title
	hostEditModel.Update(tea.KeyPressMsg{Text: "test"})

	// Check that both inputs contain the same values
	require.Equal(t, "test", hostEditModel.inputs[inputTitle].Value())
	require.Equal(t, "test", hostEditModel.inputs[inputAddress].Value())

	// Select address input
	hostEditModel.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	// Check that selected input is now address
	assert.Equal(t, inputAddress, hostEditModel.focusedInput)

	// Append word 'test' to address, so it will become "testtest"
	hostEditModel.Update(tea.KeyPressMsg{Text: "test"})

	// Check that address was updated, but title still preserves the initial value
	require.Equal(t, "test", hostEditModel.inputs[inputTitle].Value())
	require.Equal(t, "testtest", hostEditModel.inputs[inputAddress].Value())

	// Select title again
	hostEditModel.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	// Check that selected input is title
	assert.Equal(t, inputTitle, hostEditModel.focusedInput)

	// Append '123' to title, so it will become "test123"
	hostEditModel.Update(tea.KeyPressMsg{Text: "123"})

	// Check that title was updated, but address still preserves the initial value
	require.Equal(t, "test123", hostEditModel.inputs[inputTitle].Value())
	require.Equal(t, "testtest", hostEditModel.inputs[inputAddress].Value())
}

func TestHandleCopyInputValueShortcut(t *testing.T) {
	// Test that we can copy values from Title to Address and vice-versa
	// using keyMap.CopyInputValue keyboard shortcut

	// That is important in this test - we should make sure that the host which we edit exists
	// in the storage. Otherwise, everything what we type in title will automatically be
	// propagated to address field.
	storageShouldFail := false
	model := New(context.TODO(), testutils.NewMockStorage(storageShouldFail), MockAppState(), &mocklogger.Logger{})
	// Override mock values which we received from mock database and set model values to 'test'
	model.host.Title = "test"
	model.host.Address = "test"
	// Update input fields to reflect the model's values
	model.updateInputFields()
	// Ensure that selected input is 'Title'
	assert.Equal(t, inputTitle, model.focusedInput)
	// Confirm that 'Title' and 'Host' values are equal to 'test'
	assert.Equal(t, "test", model.inputs[inputTitle].Value())
	assert.Equal(t, "test", model.inputs[inputAddress].Value())
	// Append '123' to title, so it will become 'test123'
	model.Update(tea.KeyPressMsg{Text: "123"})
	// Confirm that 'Title' value is 'test123' and 'Address' hasn't changed
	require.Equal(t, "test123", model.inputs[inputTitle].Value())
	require.Equal(t, "test", model.inputs[inputAddress].Value())
	// Now press the shortcut which will copy Title value to Address
	model.Update(tea.KeyPressMsg{
		Code: tea.KeyEnter,
		Mod:  tea.ModAlt,
	})
	// Confirm that 'Title' and 'Host' values are now equal top 'test123'
	assert.Equal(t, "test123", model.inputs[inputTitle].Value())
	assert.Equal(t, "test123", model.inputs[inputAddress].Value())

	// Then select address input and append '456', so the value will be test123456
	model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, inputAddress, model.focusedInput)
	model.Update(tea.KeyPressMsg{Text: "456"})
	// Check that title still preserves value 'teste123' and address was updated
	assert.Equal(t, "test123", model.inputs[inputTitle].Value())
	assert.Equal(t, "test123456", model.inputs[inputAddress].Value())
	// Now press the shortcut which will copy Address value to Title
	model.Update(tea.KeyPressMsg{
		Code: tea.KeyEnter,
		Mod:  tea.ModAlt,
	})
	// Ensure that 'Title' and 'Host' values are now equal top 'test123456'
	assert.Equal(t, "test123456", model.inputs[inputTitle].Value())
	assert.Equal(t, "test123456", model.inputs[inputAddress].Value())
}

func TestUpdate_Paste(t *testing.T) {
	// In this test we check that pasted text is inserted into the focused input.
	// Scenario: a new host edit form is open with the title input focused.
	// User steps:
	// 1) Receive a paste message with the content "pasted-host".
	// Expected:
	// 1) The title input contains the pasted text;
	// 2) The address input contains the same text because title is propagated for a new host;
	// 3) The host model is updated with both values.
	model := New(context.TODO(), testutils.NewMockStorage(true), MockAppState(), &mocklogger.Logger{})
	require.Equal(t, inputTitle, model.focusedInput)
	require.Empty(t, model.inputs[inputTitle].Value())

	model.Update(tea.PasteMsg{Content: "pasted-host"})

	require.Equal(t, "pasted-host", model.inputs[inputTitle].Value())
	require.Equal(t, "pasted-host", model.inputs[inputAddress].Value())
	require.Equal(t, "pasted-host", model.host.Title)
	require.Equal(t, "pasted-host", model.host.Address)
}

func TestUpdate_Paste_ReadOnly(t *testing.T) {
	// In this test we check that a read-only host does not accept pasted text.
	// Scenario: a host loaded from the SSH config is opened in the edit form.
	// User steps:
	// 1) Receive a paste message with the content "pasted-host".
	// Expected:
	// 1) The input values stay empty;
	// 2) The form displays a notification that the host is read-only.
	storage := testutils.NewMockStorage(false)
	storage.Hosts[0].StorageType = constant.HostStorageType.SSHConfig
	model := New(context.TODO(), storage, MockAppState(), &mocklogger.Logger{})

	_, cmd := model.Update(tea.PasteMsg{Content: "pasted-host"})

	require.NotNil(t, cmd)
	require.Empty(t, model.inputs[inputTitle].Value())
	require.Empty(t, model.inputs[inputAddress].Value())
	require.Equal(t, "host loaded from SSH config is readonly", model.title)
}

func TestUpdate_HostSSHConfigLoaded(t *testing.T) {
	// Test that when the model receives HostSSHConfigLoaded message,
	// the input placeholders are updated with the values from the SSH config.
	model := newMockModel()
	require.NotEqual(t, "default: Mock Identity File", model.inputs[inputIdentityFile].Placeholder)
	require.NotEqual(t, "default: Mock User", model.inputs[inputLogin].Placeholder)
	require.NotEqual(t, "default: Mock Port", model.inputs[inputNetworkPort].Placeholder)

	model.Update(message.HostSSHConfigLoadComplete{
		HostID: 0,
		Config: sshconfig.Config{
			IdentityFile: "Mock Identity File",
			User:         "Mock User",
			Port:         "Mock Port",
		},
	})

	require.Equal(t, "default: Mock Identity File", model.inputs[inputIdentityFile].Placeholder)
	require.Equal(t, "default: Mock User", model.inputs[inputLogin].Placeholder)
	require.Equal(t, "default: Mock Port", model.inputs[inputNetworkPort].Placeholder)
}

func TestUpdate_HideUINotification(t *testing.T) {
	// Test display notification message show and hide functionality
	uiComponentName := "hostedit"
	model := newMockModel()
	cmd := message.DisplayNotification(uiComponentName, "Test notification message", model)
	require.Equal(t, "Test notification message", model.title)

	done := make(chan tea.Msg, 1)
	go func() {
		done <- cmd()
	}()

	// Wait for notification message timeout
	select {
	case msg := <-done:
		// Timeout is over, let's return the default title to the model
		model.Update(msg)
		require.Equal(t, defaultTitle, model.title)
	case <-time.After(5 * time.Second):
		// If nothing happens within 5 seconds, then the test failed
		t.Fatal("timeout waiting for message on channel")
	}
}

func TestView(t *testing.T) {
	// Test that by calling View() function first time, we set ready flag to true
	// and view() returns non-empty string which will be used to build terminal user interface
	model := newMockModel()
	assert.False(t, model.ready)
	ui := model.View()

	require.True(t, model.ready)
	require.NotEmpty(t, ui)
}

func TestHelpView(t *testing.T) {
	// Test that help view is not empty
	model := newMockModel()
	require.NotEmpty(t, model.helpView())
}

func TestHeaderView(t *testing.T) {
	// Test that header view is not empty
	model := newMockModel()
	require.NotEmpty(t, model.headerView())
}

func TestHandleDebounceMessage(t *testing.T) {
	// Test that only last message is executed when wrap message in the debounce container
	model := newMockModel()
	_, returned1 := model.Update(debouncedMessage{
		wrappedMsg:  struct{}{},
		debounceTag: 0,
	})

	_, returned2 := model.Update(debouncedMessage{
		wrappedMsg:  struct{}{},
		debounceTag: 1,
	})

	_, returned3 := model.Update(debouncedMessage{
		wrappedMsg:  struct{}{},
		debounceTag: 2,
	})

	result1 := returned1()
	result2 := returned2()
	result3 := returned3()

	require.Nil(t, result1)
	require.Nil(t, result2)
	require.NotNil(t, result3)
}

func TestUpdateInputPlaceHolders(t *testing.T) {
	// Make sure that placeholders have correct values once ssh config is changed.
	appState := MockAppState()
	model := New(context.TODO(), testutils.NewMockStorage(false), appState, &mocklogger.Logger{})
	model.host.SSHHostConfig = &sshconfig.Config{
		IdentityFile: "Mock Identity File",
		User:         "Mock User",
		Port:         "Mock Port",
	}
	model.updateInputFields()

	defaultPlaceholderPrefix := "default:"
	require.Equal(t, fmt.Sprintf(
		"%s %s",
		defaultPlaceholderPrefix,
		"Mock User",
	), model.inputs[inputLogin].Placeholder)

	require.Equal(t, fmt.Sprintf(
		"%s %s",
		defaultPlaceholderPrefix,
		"Mock Port",
	), model.inputs[inputNetworkPort].Placeholder)

	require.Equal(t, fmt.Sprintf(
		"%s %s",
		defaultPlaceholderPrefix,
		"Mock Identity File",
	), model.inputs[inputIdentityFile].Placeholder)

	// Now use custom connection settings and make sure that ssh parameters input fields
	// are disabled and placeholders are prefixed with 'readonly:' keyword.
	model.host.Address = "localhost -l root -p 9999 -i ~/.id_rsa"
	model.updateInputFields()

	defaultPlaceholderPrefix = "readonly:"
	require.Equal(t, fmt.Sprintf(
		"%s %s",
		defaultPlaceholderPrefix,
		"Mock User",
	), model.inputs[inputLogin].Placeholder)

	require.Equal(t, fmt.Sprintf(
		"%s %s",
		defaultPlaceholderPrefix,
		"Mock Port",
	), model.inputs[inputNetworkPort].Placeholder)

	require.Equal(t, fmt.Sprintf(
		"%s %s",
		defaultPlaceholderPrefix,
		"Mock Identity File",
	), model.inputs[inputIdentityFile].Placeholder)
}

func TestUpdate_CtrlJKMovesFocus(t *testing.T) {
	// Ctrl+j and Ctrl+k move between inputs like j and k in Vim,
	model := newMockModel()
	require.Equal(t, inputTitle, model.focusedInput)
	title := model.inputs[inputTitle].Value()
	address := model.inputs[inputAddress].Value()

	model.Update(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	require.Equal(t, inputAddress, model.focusedInput)

	model.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	require.Equal(t, inputTitle, model.focusedInput)

	// Already on the first input: Ctrl+k stays put.
	model.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	require.Equal(t, inputTitle, model.focusedInput)
	require.Equal(t, title, model.inputs[inputTitle].Value())
	require.Equal(t, address, model.inputs[inputAddress].Value())
}

func TestUpdate_KeyDiscard(t *testing.T) {
	// When press escape, should receive close form cmd
	model := newMockModel()
	_, cmd := model.Update(tea.KeyPressMsg{
		Code: tea.KeyEscape,
	})

	require.Equal(t, message.ViewHostEditClose{}, cmd())
}

func TestUpdate_KeySave(t *testing.T) {
	// When press escape, should receive close form cmd
	model := newMockModel()
	_, cmd := model.Update(tea.KeyPressMsg{
		Code: 's',
		Mod:  tea.ModCtrl,
	})

	var msgs []tea.Msg
	testutils.CmdToMessage(cmd, &msgs)

	for _, msg := range msgs {
		if _, ok := msg.(message.HostSelect); ok {
			continue
		}
		if _, ok := msg.(message.ViewHostEditClose); ok {
			continue
		}
		if _, ok := msg.(message.HostUpdate); ok {
			continue
		}

		require.Fail(t, "One or more messages is missing or unexpected message is found")
	}
}

func TestUpdate_KeyEventWhenHostIsReadOnly(t *testing.T) {
	// When host is read-only, then all key events should be ignored except 'Discard'
	// A warning notification message should be displayed
	storage := testutils.NewMockStorage(false)
	// simulate that we have a host which is read-only
	storage.Hosts[0].StorageType = constant.HostStorageType.SSHConfig
	model := New(context.TODO(), storage, MockAppState(), &mocklogger.Logger{})

	_, cmd := model.Update(tea.KeyPressMsg{
		// Save host shortcut
		Code: 's',
		Mod:  tea.ModCtrl,
	})

	// When host is read-only, the title should display a warning message
	require.Equal(t, "host loaded from SSH config is readonly", model.title)

	done := make(chan tea.Msg, 1)
	go func() {
		done <- cmd()
	}()

	// Wait for notification message timeout
	select {
	case msg := <-done:
		require.Equal(t, message.HideUINotification{ComponentName: "hostedit"}, msg)
	case <-time.After(5 * time.Second):
		// If nothing happens within 5 seconds, then the test failed
		t.Fatal("timeout waiting for message on channel")
	}
}

func TestDisplayNotificationMsg(t *testing.T) {
	model := newMockModel()
	cmd := model.displayNotificationMsg("")
	require.Nil(t, cmd)
}

func TestUpdate_handleMouseMsg(t *testing.T) {
	var logger *mocklogger.Logger
	var model *EditModel

	beforeEach := func() {
		logger = &mocklogger.Logger{}
		model = New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), logger)
	}

	t.Run("Should ignore right mouse button click", func(t *testing.T) {
		beforeEach()
		require.Equal(t, 0, model.viewport.TotalLineCount())
		_, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseRight})
		require.Positive(t, model.viewport.TotalLineCount())
		require.Contains(t, logger.Logs, "[UI] Ignore the right mouse button.")
	})

	t.Run("Should handle left mouse button click", func(t *testing.T) {
		beforeEach()
		require.Equal(t, 0, model.viewport.TotalLineCount())
		_, _ = model.Update(tea.MouseClickMsg{Button: tea.MouseLeft})
		require.Positive(t, model.viewport.TotalLineCount())
		require.Contains(t, logger.Logs, "[UI] Mouse click keeps the current input focused.")
	})
}

func Test_focusItem(t *testing.T) {
	model := newMockModel()
	model.viewport.SetHeight(20)

	t.Run("If mouse click is outside of any of the inputs, focus should not change", func(t *testing.T) {
		require.Equal(t, inputTitle, model.focusedInput)
		cmd := model.focusItem(tea.MouseClickMsg{Button: tea.MouseRight})
		require.Equal(t, inputTitle, model.focusedInput)
		require.Nil(t, cmd)
	})

	t.Run("If mouse click is inside an input, focus should change", func(t *testing.T) {
		require.Equal(t, inputTitle, model.focusedInput)
		cmd := model.focusItem(tea.MouseClickMsg{Button: tea.MouseRight, Y: 7})
		require.Equal(t, inputAddress, model.focusedInput)
		require.NotNil(t, cmd)
	})
}

func Test_itemAt(t *testing.T) {
	var logger *mocklogger.Logger
	var model *EditModel

	beforeEach := func() {
		logger = &mocklogger.Logger{}
		model = New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), logger)
		model.viewport.SetHeight(10)
	}

	t.Run("If mouse click is outside of any of the inputs, should return -1", func(t *testing.T) {
		beforeEach()
		index := model.itemAt(0)
		require.Equal(t, -1, index)

		index = model.itemAt(15)
		require.Equal(t, -1, index)
	})

	t.Run("If mouse click lands on a disabled input, should return -1", func(t *testing.T) {
		beforeEach()
		index := model.itemAt(10)
		require.Equal(t, 2, index)

		model.inputs[index].SetEnabled(false)

		index = model.itemAt(10)
		require.Equal(t, -1, index)
	})
}

// ==============================================
// ============== utility methods ===============
// ==============================================

func MockAppState() *state.State {
	return &state.State{}
}

func newMockModel() *EditModel {
	return New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
}
