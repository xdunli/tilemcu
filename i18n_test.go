//go:build !js

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resetLocaleForTest() {
	activeLocale.Store(nil)
}

func TestI18nNormalizeLocaleAliases(t *testing.T) {
	cases := map[string]string{
		"zh":        "zh-CN",
		"zh_CN":     "zh-CN",
		"zh-Hans":   "zh-CN",
		"en-US":     "en",
		"EN_gb":     "en",
		"fr-FR":     "fr",
		"de-DE":     "de",
		"es-ES":     "es",
		"ja-JP":     "ja",
		"":          "",
		"ru-RU":     "",
		"not-local": "",
	}
	for in, want := range cases {
		if got := normalizeLocale(in); got != want {
			t.Errorf("normalizeLocale(%q) = %q, want %q", in, got, want)
		}
	}
	for _, spec := range supportedLocales {
		if got := localeCodeByNativeName(spec.NativeName); got != spec.Code {
			t.Errorf("localeCodeByNativeName(%q) = %q, want %q", spec.NativeName, got, spec.Code)
		}
		if got := localeNativeName(spec.Code); got != spec.NativeName {
			t.Errorf("localeNativeName(%q) = %q, want %q", spec.Code, got, spec.NativeName)
		}
	}
}

func TestI18nExternalLanguageFiles(t *testing.T) {
	resetLocaleForTest()
	defer resetLocaleForTest()

	for _, spec := range supportedLocales {
		if spec.Code == defaultLocale {
			continue
		}
		bundle, err := loadLocaleBundleExternal(spec.Code)
		if err != nil {
			t.Fatalf("load %s: %v", spec.Code, err)
		}
		if bundle.Locale != spec.Code || bundle.NativeName != spec.NativeName {
			t.Fatalf("unexpected metadata for %s: %+v", spec.Code, bundle)
		}
		if bundle.Messages["工程设置"] == "" {
			t.Fatalf("%s missing core translation", spec.Code)
		}
		if len(bundle.patterns) == 0 {
			t.Fatalf("%s did not compile printf patterns", spec.Code)
		}
		setActiveLocaleBundle(spec.Code, bundle)
		if got := activeLocaleCode(); got != spec.Code {
			t.Fatalf("active locale = %q, want %q", got, spec.Code)
		}
		if got := T("工程设置"); got == "工程设置" {
			t.Fatalf("%s translation not applied: %q", spec.Code, got)
		}
		if got := T("缩放 150%"); bundle.Locale == "en" && got != "Zoom 150%" {
			t.Fatalf("en pattern translation = %q, want Zoom 150%%", got)
		}
		if got := T("未知的工程设置"); spec.Code == "en" && !strings.Contains(got, "Project Settings") {
			t.Fatalf("en term fallback = %q", got)
		}
	}

	// Switching back to Chinese uses the compiled-in baseline.
	setActiveLocaleBundle(defaultLocale, nil)
	if got := T("工程设置"); got != "工程设置" {
		t.Fatalf("zh-CN baseline changed: %q", got)
	}
}

func TestI18nBundleValidationAndPatterns(t *testing.T) {
	raw := []byte(`{"locale":"en","messages":{"已复制 %s":"Copied %s","缩放 %d%%":"Zoom %d%%"},"terms":{"工程":"Project "}}`)
	b, err := loadLocaleBundleFromBytes("en-US", raw)
	if err != nil {
		t.Fatalf("load bundle: %v", err)
	}
	if b.Locale != "en" {
		t.Fatalf("normalized locale = %q", b.Locale)
	}
	resetLocaleForTest()
	defer resetLocaleForTest()
	setActiveLocaleBundle("en", b)
	if got := T("已复制 文件"); got != "Copied 文件" {
		t.Fatalf("pattern = %q", got)
	}
	if got := T("缩放 75%"); got != "Zoom 75%" {
		t.Fatalf("percent pattern = %q", got)
	}
	if got := T("打开工程"); got != "打开Project " && got != "打开Project" {
		t.Fatalf("term fallback = %q", got)
	}
	if _, err := loadLocaleBundleFromBytes("en", []byte(`{"locale":"fr","messages":{}}`)); err == nil {
		t.Fatal("expected locale mismatch error")
	}
	if _, err := loadLocaleBundleFromBytes("ru", []byte(`{}`)); err == nil {
		t.Fatal("expected unsupported locale error")
	}
}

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
