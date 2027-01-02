//go:build !js

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resetLocaleForTest() { resetActiveLocale() }

func TestI18nPreferencesAndApplyResult(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TILEMCU_CONFIG_DIR", tmp)
	resetLocaleForTest()
	defer resetLocaleForTest()

	// Save other preferences first, then verify language changes preserve them.
	prefs := loadUIPreferences()
	prefs.UIMode = uiModePro
	prefs.FavoriteBlocks = []string{"block-a"}
	if err := saveUIPreferences(prefs); err != nil {
		t.Fatalf("seed prefs: %v", err)
	}
	a := newApp()
	a.dismissModeHint()
	bundle, err := loadLocaleBundleExternal("fr")
	if err != nil {
		t.Fatalf("load fr: %v", err)
	}
	a.settingsOpen = true
	a.applyLanguageLoadResult("fr", bundle, nil)
	if a.uiLanguage != "fr" || activeLocaleCode() != "fr" {
		t.Fatalf("active language = %q / %q", a.uiLanguage, activeLocaleCode())
	}
	if a.settingsLanguageChoice != localeNativeName("fr") {
		t.Fatalf("settings choice = %q", a.settingsLanguageChoice)
	}
	saved := loadUIPreferences()
	if saved.Language != "fr" {
		t.Fatalf("persisted language = %q", saved.Language)
	}
	if saved.UIMode != uiModePro || len(saved.FavoriteBlocks) != 1 || saved.FavoriteBlocks[0] != "block-a" {
		t.Fatalf("other prefs lost: %+v", saved)
	}
	raw, err := os.ReadFile(filepath.Join(tmp, "preferences.json"))
	if err != nil {
		t.Fatalf("preferences.json missing: %v", err)
	}
	var onDisk uiPreferences
	if err := json.Unmarshal(raw, &onDisk); err != nil || onDisk.Language != "fr" {
		t.Fatalf("preferences.json content invalid: %v %+v", err, onDisk)
	}

	// A failed external load keeps the previous language and clears loading.
	a.languageLoading = true
	a.applyLanguageLoadResult("de", nil, os.ErrNotExist)
	if a.languageLoading || a.languageError == "" || a.uiLanguage != "fr" || activeLocaleCode() != "fr" {
		t.Fatalf("failed load should keep fr: %+v", a)
	}
	if a.settingsLanguageChoice != localeNativeName("fr") {
		t.Fatalf("settings choice after failure = %q", a.settingsLanguageChoice)
	}

	// Switching back to zh-CN is immediate and persisted.
	a.requestLanguage("zh-CN", false)
	if a.uiLanguage != defaultLocale || activeLocaleCode() != defaultLocale {
		t.Fatalf("zh switch failed: %q / %q", a.uiLanguage, activeLocaleCode())
	}
	if loadUIPreferences().Language != defaultLocale {
		t.Fatalf("zh preference not persisted")
	}
}

func TestI18nAllLanguageFileKeysMatchEnglish(t *testing.T) {
	baseDir := filepath.Join(".", "i18n")
	read := func(name string) map[string]string {
		raw, err := os.ReadFile(filepath.Join(baseDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		var doc struct {
			Messages map[string]string `json:"messages"`
			Terms    map[string]string `json:"terms"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		out := map[string]string{}
		for k, v := range doc.Messages {
			out["m:"+k] = v
		}
		for k, v := range doc.Terms {
			out["t:"+k] = v
		}
		return out
	}
	en := read("en.json")
	for _, spec := range supportedLocales {
		if spec.Code == defaultLocale || spec.Code == "en" {
			continue
		}
		other := read(spec.Code + ".json")
		for k := range en {
			if strings.TrimSpace(other[k]) == "" {
				t.Errorf("%s missing key %q", spec.Code, k)
			}
		}
	}
}
