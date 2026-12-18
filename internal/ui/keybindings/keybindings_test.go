package keybindings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/testutils/mocklogger"
)

func cleanup() {
	current = nil
}

// Test_SetAndGet verifies that Get returns defaults when unset and returns the overridden
// keybindings after Set is called.
func Test_SetAndGet(t *testing.T) {
	cleanup()
	t.Cleanup(cleanup)

	got := Get()
	require.Equal(t, Default(), got)

	custom := &Keybindings{
		SessionNextTab:       "ctrl+n",
		SessionPreviousTab:   "ctrl+p",
		SessionToggleSidebar: "ctrl+g",
	}
	Set(custom)
	require.Equal(t, custom, Get())
}

// Test_Load_CreatesDefaultFileWhenAbsent verifies that calling Load on an empty directory
// creates keybindings.yaml with the expected default YAML content and activates defaults.
func Test_Load_CreatesDefaultFileWhenAbsent(t *testing.T) {
	cleanup()
	t.Cleanup(cleanup)

	tempDir := t.TempDir()
	logger := &mocklogger.Logger{}

	err := Load(tempDir, logger)
	require.NoError(t, err)

	filePath := filepath.Join(tempDir, fileName)
	require.FileExists(t, filePath)

	content, readErr := os.ReadFile(filePath)
	require.NoError(t, readErr)
	expectedYAML := "keybindings:\n  session_next_tab: ctrl+pgdown\n  session_previous_tab: ctrl+pgup\n  session_toggle_sidebar: ctrl+b\n"
	require.YAMLEq(t, expectedYAML, string(content))
	require.Equal(t, Default(), Get())
}

// Test_Load_PartialAndEmptyKeysFallBackToDefaults verifies that omitted or empty key values
// in keybindings.yaml fall back individually to built-in defaults while preserving valid overrides.
func Test_Load_PartialAndEmptyKeysFallBackToDefaults(t *testing.T) {
	cleanup()
	t.Cleanup(cleanup)

	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, fileName)
	yamlContent := "keybindings:\n  session_toggle_sidebar: ctrl+g\n  session_previous_tab: \"\"\n"
	writeErr := os.WriteFile(filePath, []byte(yamlContent), 0o644)
	require.NoError(t, writeErr)

	err := Load(tempDir, &mocklogger.Logger{})
	require.NoError(t, err)

	got := Get()
	require.Equal(t, "ctrl+pgdown", got.SessionNextTab)
	require.Equal(t, "ctrl+pgup", got.SessionPreviousTab)
	require.Equal(t, "ctrl+g", got.SessionToggleSidebar)
}

// Test_Load_IgnoresUnknownKeys verifies that unrecognized keys in keybindings.yaml are ignored
// gracefully without preventing valid keys from loading.
func Test_Load_IgnoresUnknownKeys(t *testing.T) {
	cleanup()
	t.Cleanup(cleanup)

	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, fileName)
	yamlContent := "keybindings:\n  session_toggle_sidebar: ctrl+g\n  future_action: ctrl+f\nunknown_top_level: true\n"
	writeErr := os.WriteFile(filePath, []byte(yamlContent), 0o644)
	require.NoError(t, writeErr)

	err := Load(tempDir, &mocklogger.Logger{})
	require.NoError(t, err)

	got := Get()
	require.Equal(t, "ctrl+pgdown", got.SessionNextTab)
	require.Equal(t, "ctrl+pgup", got.SessionPreviousTab)
	require.Equal(t, "ctrl+g", got.SessionToggleSidebar)
}

// Test_Load_MalformedYAMLFallsBackToDefaults verifies that invalid YAML in keybindings.yaml
// returns an error, logs it, and falls back to built-in defaults.
func Test_Load_MalformedYAMLFallsBackToDefaults(t *testing.T) {
	cleanup()
	t.Cleanup(cleanup)

	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, fileName)
	writeErr := os.WriteFile(filePath, []byte("keybindings: [\ninvalid"), 0o644)
	require.NoError(t, writeErr)

	logger := &mocklogger.Logger{}
	err := Load(tempDir, logger)
	require.Error(t, err)
	require.Equal(t, Default(), Get())
	require.NotEmpty(t, logger.Logs)
}

// Test_Load_UnwritablePathFallsBackToDefaults verifies that when keybindings.yaml cannot be
// created because the config directory path is blocked by a regular file, Load logs an error
// and falls back to built-in defaults.
func Test_Load_UnwritablePathFallsBackToDefaults(t *testing.T) {
	cleanup()
	t.Cleanup(cleanup)

	tempDir := t.TempDir()
	blockingFile := filepath.Join(tempDir, "not-a-dir")
	f, createErr := os.Create(blockingFile)
	require.NoError(t, createErr)
	defer f.Close()

	logger := &mocklogger.Logger{}
	err := Load(blockingFile, logger)
	require.Error(t, err)
	require.Equal(t, Default(), Get())
	require.NotEmpty(t, logger.Logs)
}
