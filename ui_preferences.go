package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// uiPreferences stores small per-user display preferences that only affect the
// workspace UI (never code generation or project compatibility).
type uiPreferences struct {
	FavoriteBlocks       []string `json:"favoriteBlocks,omitempty"`
	// UIMode picks the pro (default) or simple workspace preset.
	UIMode string `json:"uiMode,omitempty"`
	// UIModeHintSeen records that the first-run mode-switch banner has been
	// shown once, so it never asks again on later launches.
	UIModeHintSeen bool `json:"uiModeHintSeen,omitempty"`
	// ToolbarPrefs / PanelPrefs store explicit per-button "show" or "fold"
	// choices; absent entries follow the active UI mode / automatic overflow.
	ToolbarPrefs map[string]string `json:"toolbarPrefs,omitempty"`
	PanelPrefs   map[string]string `json:"panelPrefs,omitempty"`
	// Language stores the UI locale code (zh-CN / en / fr / de / es / ja).
	// Non-Chinese language files are loaded externally at runtime.
	Language string `json:"language,omitempty"`
}

func uiPreferencesPath() string {
	return filepath.Join(tileMCUConfigDir(), "preferences.json")
}

// loadUIPreferences reads preferences.json. Fresh installs default to the
func loadUIPreferences() uiPreferences {
	prefs := uiPreferences{}
	var raw []byte
	if isBrowserRuntime() {
		b, ok := browserConfigGet("preferences.json")
		if !ok {
			return prefs
		}
		raw = b
	} else {
		var err error
		raw, err = os.ReadFile(uiPreferencesPath())
		if err != nil {
			return prefs
		}
	}
	var loaded uiPreferences
	if json.Unmarshal(raw, &loaded) != nil {
		return prefs
	}
	return loaded
}

// uiPreferencesFileExists reports whether this install has saved preferences
// already. A missing file means a genuinely fresh launch where the one-time
// first-run mode banner may be shown.
func uiPreferencesFileExists() bool {
	if isBrowserRuntime() {
		_, ok := browserConfigGet("preferences.json")
		return ok
	}
	_, err := os.Stat(uiPreferencesPath())
	return err == nil
}

func saveUIPreferences(prefs uiPreferences) error {
	raw, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	if isBrowserRuntime() {
		return browserConfigSet("preferences.json", raw)
	}
	path := uiPreferencesPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}
