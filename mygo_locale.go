package main

import "github.com/egoist/mygo"

// mygoLocaleFor maps TileMCU's interface language to a language MyGo ships
// translations for. MyGo has built-in Simplified Chinese and Japanese
// catalogs; the remaining external languages fall back to its English source
// strings for framework-owned menus and dialogs.
func mygoLocaleFor(code string) string {
	canonical := normalizeLocale(code)
	if canonical == "" {
		canonical = defaultLocale
	}
	switch canonical {
	case "zh-CN":
		return "zh-Hans"
	case "ja":
		return "ja"
	default:
		return "en"
	}
}

// syncMyGoLocale keeps MyGo's own controls in the same language as the
// TileMCU interface, so right-click editing menus never fall back to English
// while the app is showing Chinese.
func syncMyGoLocale(code string) {
	mygo.App.SetLocale(mygoLocaleFor(code))
}
