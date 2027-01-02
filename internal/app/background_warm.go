package app

import "time"

// startBackgroundWarmup prepares the lightweight model-block search templates
// after the first screen has settled. It used to build every generated model
// definition and search index entry here (~300MB, ~430ms), which caused a
// visible stall well after launch. Now only ~5MB of keyword templates are
// warmed; the matching modules/families are materialized on demand by search.
// It also waits for the welcome prompt and onboarding tour to finish.
func (a *App) startBackgroundWarmup() {
	if a == nil || a.warmupStarted {
		return
	}
	a.warmupStarted = true
	go func() {
		time.Sleep(12 * time.Second)
		for i := 0; i < 240 && a.onboarding.warmPaused.Load(); i++ {
			time.Sleep(500 * time.Millisecond)
		}
		if a.onboarding.warmPaused.Load() {
			return
		}
		WarmModelBlockSearchIndex()
	}()
}
