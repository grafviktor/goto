// Package keybindings provides centralized, configurable keybindings loaded from keybindings.yaml.
package keybindings

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v2"
)

const fileName = "keybindings.yaml"

type loggerInterface interface {
	Info(format string, args ...any)
	Warn(format string, args ...any)
	Error(format string, args ...any)
	Debug(format string, args ...any)
}

// Keybindings holds configurable keyboard shortcuts for UI components.
type Keybindings struct {
	SessionNextTab       string `yaml:"session_next_tab"`
	SessionPreviousTab   string `yaml:"session_previous_tab"`
	SessionToggleSidebar string `yaml:"session_toggle_sidebar"`
}

type fileConfig struct {
	Keybindings Keybindings `yaml:"keybindings"`
}

var current *Keybindings

// Default returns a new Keybindings instance populated with built-in defaults.
func Default() *Keybindings {
	return &Keybindings{
		SessionNextTab:       "ctrl+pgdown",
		SessionPreviousTab:   "ctrl+pgup",
		SessionToggleSidebar: "ctrl+b",
	}
}

// Set sets the active application keybindings.
func Set(kb *Keybindings) {
	current = kb
}

// Get returns the active application keybindings, initializing defaults if unset.
func Get() *Keybindings {
	if current == nil {
		current = Default()
	}
	return current
}

// Load reads keybindings.yaml from configDir, creating it with defaults if absent.
// On any read, parse, or write error, it logs the error, activates defaults, and returns the error.
func Load(configDir string, logger loggerInterface) error {
	filePath := filepath.Join(configDir, fileName)

	_, statErr := os.Stat(filePath)
	if os.IsNotExist(statErr) {
		defaults := Default()
		Set(defaults)

		writeErr := writeDefaultFile(filePath, defaults)
		if writeErr != nil {
			logger.Error("[KEYBINDINGS] Failed to create %q: %v", filePath, writeErr)
			return writeErr
		}

		logger.Info("[KEYBINDINGS] Created default keybindings at %q", filePath)
		return nil
	}
	if statErr != nil {
		logger.Error("[KEYBINDINGS] Failed to stat %q: %v", filePath, statErr)
		Set(Default())
		return statErr
	}

	logger.Info("[KEYBINDINGS] Load keybindings from %q", filePath)
	kb, err := loadFromFile(filePath)
	if err != nil {
		logger.Error("[KEYBINDINGS] Failed to load %q: %v", filePath, err)
		Set(Default())
		return err
	}

	Set(kb)
	return nil
}

func loadFromFile(filePath string) (*Keybindings, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	var cfg fileConfig
	err = yaml.Unmarshal(data, &cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to parse keybindings file: %w", err)
	}

	result := mergeWithDefaults(cfg.Keybindings)
	return result, nil
}

func mergeWithDefaults(parsed Keybindings) *Keybindings {
	result := Default()

	if strings.TrimSpace(parsed.SessionNextTab) != "" {
		result.SessionNextTab = parsed.SessionNextTab
	}
	if strings.TrimSpace(parsed.SessionPreviousTab) != "" {
		result.SessionPreviousTab = parsed.SessionPreviousTab
	}
	if strings.TrimSpace(parsed.SessionToggleSidebar) != "" {
		result.SessionToggleSidebar = parsed.SessionToggleSidebar
	}

	return result
}

func writeDefaultFile(filePath string, defaults *Keybindings) error {
	cfg := fileConfig{
		Keybindings: *defaults,
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal default keybindings: %w", err)
	}

	dir := filepath.Dir(filePath)
	err = os.MkdirAll(dir, 0o755) //nolint:gosec // Folder permissions are sufficient
	if err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	err = os.WriteFile(filePath, data, 0o644) //nolint:gosec // File permissions are sufficient
	if err != nil {
		return fmt.Errorf("failed to write keybindings file: %w", err)
	}

	return nil
}
