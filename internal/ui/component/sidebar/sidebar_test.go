package sidebar

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/constant"
	"github.com/grafviktor/goto/internal/state"
	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
	"github.com/grafviktor/goto/internal/ui/message"
)

func TestNew(t *testing.T) {
	model := newMockModel()
	require.NotNil(t, model)
	cmd := model.Init()
	var msgs []tea.Msg
	testutils.CmdToMessage(cmd, &msgs)

	require.IsType(t, message.HostSelect{}, msgs[0])
	require.IsType(t, message.RunProcessSSHLoadConfig{}, msgs[1])
	require.Equal(t, state.ViewHostList, model.appState.CurrentView)

	var loaded message.GroupListLoadComplete
	require.True(t, lo.ContainsBy(msgs, func(msg tea.Msg) bool {
		loaded, _ = msg.(message.GroupListLoadComplete)
		return loaded.GroupCount > 0
	}))

	updated, _ := model.Update(loaded)
	require.Equal(t, state.ViewGroupList, updated.(*Model).appState.CurrentView)
}

func TestUpdate_GroupListLoadComplete(t *testing.T) {
	model := newMockModel()

	updated, _ := model.Update(message.GroupListLoadComplete{GroupCount: 0})
	require.Equal(t, state.ViewHostList, updated.(*Model).appState.CurrentView)

	updated, _ = model.Update(message.GroupListLoadComplete{GroupCount: 1})
	require.Equal(t, state.ViewGroupList, updated.(*Model).appState.CurrentView)
}

// In this test we check which view is shown after the group list finishes loading.
// Scenario: groups are available and the app starts with screen_start set to "groups" or "hosts".
// Expected:
// 1) with screen_start "groups" the app opens the group list;
// 2) with screen_start "hosts" the app keeps the host list open;
// 3) with no groups the app keeps the host list open regardless of screen_start.
func TestUpdate_GroupListLoadComplete_ScreenStart(t *testing.T) {
	tests := []struct {
		name         string
		screenStart  constant.ScreenStart
		groupCount   int
		expectedView state.View
	}{
		{
			name:         "groups screen start with groups opens group list",
			screenStart:  constant.ScreenStartGroups,
			groupCount:   1,
			expectedView: state.ViewGroupList,
		},
		{
			name:         "hosts screen start with groups stays on host list",
			screenStart:  constant.ScreenStartHosts,
			groupCount:   1,
			expectedView: state.ViewHostList,
		},
		{
			name:         "groups screen start without groups stays on host list",
			screenStart:  constant.ScreenStartGroups,
			groupCount:   0,
			expectedView: state.ViewHostList,
		},
		{
			name:         "hosts screen start without groups stays on host list",
			screenStart:  constant.ScreenStartHosts,
			groupCount:   0,
			expectedView: state.ViewHostList,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := newMockModel()
			model.appState.ScreenStart = tt.screenStart
			model.appState.CurrentView = state.ViewHostList

			_, _ = model.Update(message.GroupListLoadComplete{GroupCount: tt.groupCount})

			require.Equal(t, tt.expectedView, model.appState.CurrentView)
		})
	}
}

func TestUpdate_KeyMsg(t *testing.T) {
	// Random key test - make sure that the app reacts on Ctrl+C
	model := New(context.TODO(), testutils.NewMockStorage(true), MockAppState(), &mocklogger.Logger{})
	_, cmd := model.Update(tea.KeyPressMsg{
		Code: 'c',
		Mod:  tea.ModCtrl,
	})

	assert.NotNil(t, model)
	require.IsType(t, tea.QuitMsg{}, cmd(), "Wrong message type")
}

func TestUpdate_WindowSizeMsg(t *testing.T) {
	model := newMockModel()

	model.Update(tea.WindowSizeMsg{
		Width:  100,
		Height: 50,
	})

	// The sidebar must not touch the app size, it belongs to the root model.
	require.Zero(t, model.appState.Width)
	require.Zero(t, model.appState.Height)
}

// In this test we check that the sidebar asks for the terminal size when it opens the host edit form.
// Scenario: the app state has the terminal size and the sidebar receives message.ViewHostEditOpen.
// Expected:
// 1) the edit view is opened;
// 2) the returned command sends the full terminal size, so the split view can resize the form;
// 3) the form is rendered with the full width at first.
func TestUpdate_ViewHostEditOpen(t *testing.T) {
	model := newMockModel()
	model.appState.Width = 100
	model.appState.Height = 50

	updated, cmd := model.Update(message.ViewHostEditOpen{HostID: 1})
	var msgs []tea.Msg
	testutils.CmdToMessage(cmd, &msgs)

	require.Equal(t, state.ViewEditItem, updated.(*Model).appState.CurrentView)
	require.Contains(t, msgs, tea.WindowSizeMsg{Width: 100, Height: 50})
}

// In this test we check that the sidebar shows a text message.
// Scenario: the sidebar is on the host list and ShowMessage is called.
// Expected:
// 1) the content is stored;
// 2) the current view is the message view;
// 3) the view renders the content.
func TestShowMessage(t *testing.T) {
	model := newMockModel()
	model.appState.CurrentView = state.ViewHostList

	model.ShowMessage("mock message content")

	require.Equal(t, "mock message content", model.viewMessageContent)
	require.Equal(t, state.ViewMessage, model.appState.CurrentView)
	require.Equal(t, "mock message content", model.View().Content)
}

// In this test we check that the sidebar can return to the host list.
// Scenario: the sidebar shows a message and ShowHostList is called.
// Expected: the current view is the host list.
func TestShowHostList(t *testing.T) {
	model := newMockModel()
	model.appState.CurrentView = state.ViewMessage

	model.ShowHostList()

	require.Equal(t, state.ViewHostList, model.appState.CurrentView)
}

func Test_view(t *testing.T) {
	fakeModelFactory := func(modelViewContent string) tea.Model {
		return modelFunc{
			init:   func() tea.Cmd { return nil },
			update: func(_ tea.Msg) (tea.Model, tea.Cmd) { return nil, nil },
			view: func() tea.View {
				return tea.NewView(modelViewContent)
			},
		}
	}

	m := newMockModel()
	m.modelGroupList = fakeModelFactory("mock group list")
	m.modelHostList = fakeModelFactory("mock host list")
	m.viewMessageContent = "mock message content"
	m.modelHostEdit = fakeModelFactory("mock host edit")

	tests := []struct {
		name     string
		appState state.View
		expected string
	}{
		{
			name:     "View should return group list when app state is ViewGroupList",
			appState: state.ViewGroupList,
			expected: "mock group list",
		},
		{
			name:     "View should return host list when app state is ViewHostList",
			appState: state.ViewHostList,
			expected: "mock host list",
		},
		{
			name:     "View should return message content when app state is ViewMessage",
			appState: state.ViewMessage,
			expected: "mock message content",
		},
		{
			name:     "View should return host edit when app state is ViewEditItem",
			appState: state.ViewEditItem,
			expected: "mock host edit",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m.appState.CurrentView = tt.appState
			require.Equal(t, tt.expected, m.View().Content)
		})
	}
}

func Test_handleInputEvent(t *testing.T) {
	fakeModelFactory := func(modelName string, model *Model) tea.Model {
		var content string
		return modelFunc{
			init: func() tea.Cmd { return nil },
			update: func(_ tea.Msg) (tea.Model, tea.Cmd) {
				content = modelName
				switch modelName {
				case "HostList":
					return model.modelHostList, nil
				case "GroupList":
					return model.modelGroupList, nil
				case "HostEdit":
					return model.modelHostEdit, nil
				default:
					t.Fatal("Wrong model name!")
					return nil, nil
				}
			},
			view: func() tea.View {
				return tea.NewView(content)
			},
		}
	}

	const processOutput = "some output of the process which just has finished"

	var model Model
	beforeEach := func() {
		model = Model{
			appState:           MockAppState(),
			logger:             &mocklogger.Logger{},
			viewMessageContent: processOutput,
		}
		model.modelHostList = fakeModelFactory("HostList", &model)
		model.modelGroupList = fakeModelFactory("GroupList", &model)
		model.modelHostEdit = fakeModelFactory("HostEdit", &model)
	}

	// Only the active view receives an input event.
	// The message view closes and returns to the host list.
	// An empty view means that child did not receive the message.
	tests := []struct {
		name        string
		view        state.View
		msg         tea.Msg
		hostList    string
		groupList   string
		hostEdit    string
		wantView    state.View
		wantMessage string
	}{
		{
			name:        "input on the host list is delivered only to the host list",
			view:        state.ViewHostList,
			msg:         tea.KeyPressMsg{},
			hostList:    "HostList",
			wantView:    state.ViewHostList,
			wantMessage: processOutput,
		},
		{
			name:        "input on the group list is delivered only to the group list",
			view:        state.ViewGroupList,
			msg:         tea.KeyPressMsg{},
			groupList:   "GroupList",
			wantView:    state.ViewGroupList,
			wantMessage: processOutput,
		},
		{
			name:        "input on the edit view is delivered only to the edit view",
			view:        state.ViewEditItem,
			msg:         tea.KeyPressMsg{},
			hostEdit:    "HostEdit",
			wantView:    state.ViewEditItem,
			wantMessage: processOutput,
		},
		{
			name:        "input on the message view closes it and returns to the host list",
			view:        state.ViewMessage,
			msg:         tea.KeyPressMsg{},
			wantView:    state.ViewHostList,
			wantMessage: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			beforeEach()

			model.appState.CurrentView = tt.view
			model.handleInputEvent(tt.msg)

			require.Equal(t, tt.hostList, model.modelHostList.View().Content)
			require.Equal(t, tt.groupList, model.modelGroupList.View().Content)
			require.Equal(t, tt.hostEdit, model.modelHostEdit.View().Content)
			require.Equal(t, tt.wantView, model.appState.CurrentView)
			require.Equal(t, tt.wantMessage, model.viewMessageContent)
		})
	}
}

func Test_handleInputEvent_CtrlC(t *testing.T) {
	tests := []struct {
		name        string
		currentView state.View
		wantCmd     tea.Cmd
	}{{
		name:        "Ctrl+C should quit the application when current view is the host list",
		currentView: state.ViewHostList,
		wantCmd:     tea.Quit,
	}}

	ctrlC := tea.KeyPressMsg{
		Mod:  uv.ModCtrl,
		Code: 'c',
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := newMockModel()
			model.appState.CurrentView = tt.currentView
			_, cmd := model.Update(ctrlC)
			if tt.wantCmd == nil {
				require.Nil(t, cmd)
			} else {
				require.Equal(t, tt.wantCmd(), cmd())
			}
		})
	}
}

func Test_handleNonInputEvent(t *testing.T) {
	fakeModelFactory := func(modelName string, model *Model) tea.Model {
		var content string
		return modelFunc{
			init: func() tea.Cmd { return nil },
			update: func(_ tea.Msg) (tea.Model, tea.Cmd) {
				content = modelName
				switch modelName {
				case "HostList":
					return model.modelHostList, nil
				case "GroupList":
					return model.modelGroupList, nil
				case "HostEdit":
					return model.modelHostEdit, nil
				default:
					t.Fatal("Wrong model name!")
					return nil, nil
				}
			},
			view: func() tea.View {
				return tea.NewView(content)
			},
		}
	}

	var model Model
	beforeEach := func() {
		model = Model{appState: MockAppState()}
		model.modelHostList = fakeModelFactory("HostList", &model)
		model.modelGroupList = fakeModelFactory("GroupList", &model)
		model.modelHostEdit = fakeModelFactory("HostEdit", &model)
	}

	// Every message is forwarded to the host list and the group list.
	// The edit view receives it only when that view is active.
	// An empty view means that child did not receive the message.
	tests := []struct {
		name      string
		view      state.View
		msg       tea.Msg
		hostList  string
		groupList string
		hostEdit  string
	}{
		{
			name:      "a message on the host list is forwarded to both lists",
			view:      state.ViewHostList,
			msg:       tea.WindowSizeMsg{},
			hostList:  "HostList",
			groupList: "GroupList",
		},
		{
			name:      "a message on the group list is forwarded to both lists",
			view:      state.ViewGroupList,
			msg:       tea.WindowSizeMsg{},
			hostList:  "HostList",
			groupList: "GroupList",
		},
		{
			name:      "the message view forwards the message only to both lists",
			view:      state.ViewMessage,
			msg:       tea.WindowSizeMsg{},
			hostList:  "HostList",
			groupList: "GroupList",
		},
		{
			name:      "the edit view receives the message together with both lists",
			view:      state.ViewEditItem,
			msg:       tea.WindowSizeMsg{},
			hostList:  "HostList",
			groupList: "GroupList",
			hostEdit:  "HostEdit",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			beforeEach()

			model.appState.CurrentView = tt.view
			model.handleNonInputEvent(tt.msg)

			require.Equal(t, tt.hostList, model.modelHostList.View().Content)
			require.Equal(t, tt.groupList, model.modelGroupList.View().Content)
			require.Equal(t, tt.hostEdit, model.modelHostEdit.View().Content)
		})
	}
}

// ==============================================
// ============== utility methods ===============
// ==============================================

func MockAppState() *state.State {
	return &state.State{ScreenStart: constant.ScreenStartGroups}
}

func newMockModel() Model {
	return New(context.TODO(), testutils.NewMockStorage(false), MockAppState(), &mocklogger.Logger{})
}

type modelFunc struct {
	init   func() tea.Cmd
	update func(tea.Msg) (tea.Model, tea.Cmd)
	view   func() tea.View
}

func (m modelFunc) Init() tea.Cmd                           { return m.init() }
func (m modelFunc) Update(msg tea.Msg) (tea.Model, tea.Cmd) { return m.update(msg) }
func (m modelFunc) View() tea.View                          { return m.view() }
