package app

import (
	"strings"
)

// firstRunPromptShown marks the one-time welcome prompt as seen as soon as it
// appears. The old release banner ran a 50fps countdown for ten seconds on
// every fresh launch; the new prompt is static and only redraws on input.
func (a *App) startFirstRunModeHintIfNeeded() {
	if a == nil || !a.modeHintEligible || a.modeHintVisible {
		return
	}
	a.modeHintEligible = false
	a.modeHintVisible = true
	a.onboarding.warmPaused.Store(true)
	a.persistModeHintSeen()
}

func (a *App) persistModeHintSeen() {
	prefs := loadUIPreferences()
	changed := false
	if !prefs.UIModeHintSeen {
		prefs.UIModeHintSeen = true
		changed = true
	}
	if strings.TrimSpace(prefs.UIMode) == "" {
		prefs.UIMode = normalizeUIMode(a.uiMode)
		changed = true
	}
	if changed {
		_ = saveUIPreferences(prefs)
	}
}

// dismissModeHint closes the first-run onboarding prompt without starting the
// tour. hideModeHint is kept as an alias for older call sites/tests.
func (a *App) dismissModeHint() {
	a.modeHintEligible = false
	if !a.modeHintVisible {
		return
	}
	a.modeHintVisible = false
	a.persistModeHintSeen()
	if !a.onboarding.active {
		a.onboarding.warmPaused.Store(false)
	}
	a.redraw()
}

func (a *App) hideModeHint() { a.dismissModeHint() }
