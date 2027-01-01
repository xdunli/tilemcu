package main

import (
	"fmt"
	"strings"
)

// saveLanguagePreference persists the active language without disturbing other
// interface preferences. Desktop stores preferences.json in the app config
// directory; the browser stores it in localStorage through the existing bridge.
func saveLanguagePreference(locale string) error {
	canonical := normalizeLocale(locale)
	if canonical == "" {
		canonical = defaultLocale
	}
	prefs := loadUIPreferences()
	prefs.Language = canonical
	return saveUIPreferences(prefs)
}

// initLanguageRuntime loads the persisted language file from outside the
// binary/WASM after the window is ready. Startup runs in a goroutine so the
// browser fetch never blocks the UI thread.
func (a *App) initLanguageRuntime() {
	prefs := loadUIPreferences()
	saved := normalizeLocale(prefs.Language)
	if saved == "" || saved == defaultLocale {
		return
	}
	b, err := loadLocaleBundleExternal(saved)
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		// A user selection made before startup loading finished always wins.
		if a.uiLanguage != defaultLocale || a.languageLoading {
			return
		}
		a.languageLoadSeq++
		a.languageLoading = true
		a.applyLanguageLoadResult(saved, b, err)
	})
}

// requestLanguage starts an asynchronous external load for target. It is
// called from the UI thread (settings card). The UI keeps using the previous
// language until the new file is parsed successfully.
func (a *App) requestLanguage(target string, force bool) {
	canonical := normalizeLocale(target)
	if canonical == "" {
		a.languageError = "不支持的语言代码：" + target
		a.settingsLanguageChoice = localeNativeName(a.uiLanguage)
		a.toast(a.languageError)
		a.redraw()
		return
	}
	if !force && canonical == a.uiLanguage && !a.languageLoading {
		a.languageError = ""
		a.settingsLanguageChoice = localeNativeName(a.uiLanguage)
		return
	}
	// Chinese is the compiled-in source baseline; no external file is needed.
	if canonical == defaultLocale {
		a.languageLoadSeq++
		a.languageLoading = false
		a.languageError = ""
		a.applyLoadedLanguage(canonical, nil)
		return
	}
	a.languageLoadSeq++
	seq := a.languageLoadSeq
	a.languageLoading = true
	a.languageError = ""
	a.status = "正在从外部加载语言文件…"
	a.redraw()
	go func() {
		b, err := loadLocaleBundleExternal(canonical)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if seq != a.languageLoadSeq {
				return
			}
			a.languageLoading = false
			a.applyLanguageLoadResult(canonical, b, err)
		})
	}()
}

// applyLanguageLoadResult applies a finished external load on the UI thread.
func (a *App) applyLanguageLoadResult(target string, b *localeBundle, err error) {
	canonical := normalizeLocale(target)
	if err != nil {
		a.languageLoading = false
		a.languageError = err.Error()
		a.settingsLanguageChoice = localeNativeName(a.uiLanguage)
		a.status = "语言文件加载失败：" + err.Error()
		a.toast("语言文件加载失败：" + err.Error())
		a.redraw()
		return
	}
	a.languageError = ""
	a.applyLoadedLanguage(canonical, b)
}

// applyLoadedLanguage switches the runtime translator and persists the choice.
func (a *App) applyLoadedLanguage(canonical string, b *localeBundle) {
	if canonical == "" {
		canonical = defaultLocale
	}
	setActiveLocaleBundle(canonical, b)
	a.uiLanguage = canonical
	a.settingsLanguageChoice = localeNativeName(canonical)
	// Keep the draft in sync when the settings dialog is open.
	if !a.settingsOpen {
		a.settingsLanguageChoice = localeNativeName(canonical)
	}
	if err := saveLanguagePreference(canonical); err != nil {
		a.status = "语言已切换，但保存语言设置失败：" + err.Error()
		a.toast(a.status)
		a.redraw()
		return
	}
	if canonical == defaultLocale {
		a.status = "界面语言已切换为 简体中文"
	} else {
		a.status = fmt.Sprintf("界面语言已切换为 %s", localeNativeName(canonical))
	}
	a.toast(a.status)
	a.redraw()
}

// onSettingsLanguageChanged handles a selection in the language dropdown.
func (a *App) onSettingsLanguageChanged() {
	if a.languageLoading {
		return
	}
	target := localeCodeByNativeName(strings.TrimSpace(a.settingsLanguageChoice))
	if target == "" {
		a.settingsLanguageChoice = localeNativeName(a.uiLanguage)
		return
	}
	if target == a.uiLanguage {
		a.languageError = ""
		return
	}
	a.requestLanguage(target, false)
}
