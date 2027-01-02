package app

import "time"

// startBackgroundWarmup prepares the large model-block search index after the
// first screen has settled. The index build allocates ~280MB and blocks the
// goroutine for ~430ms, so running it ~1s after launch caused the startup
// freeze users noticed. It is deferred until the welcome prompt and onboarding
// tour are out of the way, and skipped entirely if the app is closed first.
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