package app

import (
	"github.com/egoist/mygo/ui"

	"tilemcu/internal/i18n"
)

// Compatibility layer for the i18n package. Existing UI code keeps calling
// the historical package-level names while the implementation lives in
// internal/i18n.
type localeSpec = i18n.LocaleSpec
type localeBundle = i18n.LocaleBundle

var supportedLocales = i18n.SupportedLocales

const defaultLocale = i18n.DefaultLocale

func normalizeLocale(raw string) string         { return i18n.NormalizeLocale(raw) }
func localeNativeName(code string) string       { return i18n.LocaleNativeName(code) }
func localeCodeByNativeName(name string) string { return i18n.LocaleCodeByNativeName(name) }
func activeLocaleCode() string                  { return i18n.ActiveLocaleCode() }
func setActiveLocaleBundle(code string, b *localeBundle) {
	i18n.SetActiveLocaleBundle(code, b)
}
func loadLocaleBundleExternal(locale string) (*localeBundle, error) {
	return i18n.LoadLocaleBundleExternal(locale)
}
func loadLocaleBundleFromBytes(requestedLocale string, raw []byte) (*localeBundle, error) {
	return i18n.LoadLocaleBundleFromBytes(requestedLocale, raw)
}
func T(s string) string  { return i18n.T(s) }
func resetActiveLocale() { i18n.ResetActiveLocale() }

func mygoLocaleFor(code string) string { return i18n.MyGoLocaleFor(code) }
func syncMyGoLocale(code string)       { i18n.SyncMyGoLocale(code) }

func textT(c *ui.Context, s string) ui.Element { return i18n.TextT(c, s) }
func buttonT(c *ui.Context, label string) ui.Element {
	return tactileButton(i18n.ButtonT(c, label), 0.03)
}
func primaryButtonT(c *ui.Context, label string) ui.Element {
	return tactileButton(i18n.PrimaryButtonT(c, label), 0.035)
}

// baseButtonT / basePrimaryButtonT expose the platform button look without
// the tactile wrapper. Custom controls that apply their own pressState use
// these so the press spring is never stacked twice on one element.
func baseButtonT(c *ui.Context, label string) ui.Element {
	return i18n.ButtonT(c, label)
}
func basePrimaryButtonT(c *ui.Context, label string) ui.Element {
	return i18n.PrimaryButtonT(c, label)
}

// tactileButton gives platform-styled buttons the same color easing and
// press-spring feedback as the hand-built controls, so dialogs and forms do
// not feel static next to the editor chrome.
func tactileButton(e ui.Element, depth float32) ui.Element {
	hovered := e.Hovered()
	pressed := e.Pressed()
	e = colorsOnly(e)
	return pressHoverState(e, pressed, hovered, depth)
}
func checkboxT(c *ui.Context, bind *bool, label string) ui.Element {
	return i18n.CheckboxT(c, bind, label)
}
