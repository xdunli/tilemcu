package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFirstRunModeHintShowsOnFreshInstallAndPersistsSeen(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TILEMCU_CONFIG_DIR", dir)

	a := newApp()
	if a.uiMode != uiModePro {
		t.Fatalf("fresh install should default to pro mode, got %q", a.uiMode)
	}
	if !a.modeHintVisible || a.modeHintEligible {
		t.Fatalf("fresh install should show the one-time mode hint: visible=%v eligible=%v", a.modeHintVisible, a.modeHintEligible)
	}
	if a.modeHintTimer == nil {
		t.Fatal("mode hint should schedule its auto-dismiss timer")
	}
	prefs := loadUIPreferences()
	if !prefs.UIModeHintSeen || prefs.UIMode != uiModePro {
		t.Fatalf("first-run hint should persist seen state and default mode: %+v", prefs)
	}

	a.proj = NewDemoProject()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	for _, want := range []string{"第一次使用？", "切换模式快速上手", "后续可前往设置进行切换"} {
		if !tt.HasText(want) {
			t.Fatalf("mode hint banner missing %q; texts=%v", want, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "关闭模式引导"); !ok {
		if _, ok := tt.Find("关闭模式引导"); !ok {
			t.Fatal("mode hint banner should expose a close button")
		}
	}
	if err := tt.Click("切换到简洁模式快速上手"); err != nil {
		t.Fatalf("click mode hint arrow: %v", err)
	}
	tt.Frame()
	if a.modeHintVisible {
		t.Fatal("clicking the arrow should dismiss the mode hint")
	}
	if a.uiMode != uiModeSimple {
		t.Fatalf("clicking the arrow should switch to simple mode, got %q", a.uiMode)
	}
	prefs = loadUIPreferences()
	if !prefs.UIModeHintSeen || prefs.UIMode != uiModeSimple {
		t.Fatalf("clicked mode hint should persist simple mode: %+v", prefs)
	}

	// A second launch in the same config directory must never show it again.
	reloaded := newApp()
	if reloaded.modeHintVisible || reloaded.modeHintEligible {
		t.Fatalf("mode hint must not reappear after being seen: visible=%v eligible=%v", reloaded.modeHintVisible, reloaded.modeHintEligible)
	}
	if reloaded.uiMode != uiModeSimple {
		t.Fatalf("reloaded mode = %q, want simple", reloaded.uiMode)
	}
}

func TestFirstRunModeHintCloseButtonAndManualSwitchPersist(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.proj = NewDemoProject()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("关闭模式引导"); err != nil {
		t.Fatalf("click mode hint close button: %v", err)
	}
	tt.Frame()
	if a.modeHintVisible {
		t.Fatal("close button should dismiss the mode hint")
	}
	if a.uiMode != uiModePro {
		t.Fatalf("close button should keep pro mode, got %q", a.uiMode)
	}
	if tt.HasText("第一次使用？") {
		t.Fatalf("dismissed hint should disappear from the canvas; texts=%v", tt.Texts())
	}
	if again := newApp(); again.modeHintVisible {
		t.Fatal("closing the hint should mark it seen for later launches")
	}

	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	manual := newApp()
	if !manual.modeHintVisible {
		t.Fatal("fresh config should show the hint before a manual switch")
	}
	manual.setUIMode(uiModeSimple)
	if manual.modeHintVisible {
		t.Fatal("manual mode switch should dismiss the hint immediately")
	}
	if again := newApp(); again.modeHintVisible {
		t.Fatal("after a manual switch the hint must stay dismissed on later launches")
	}
}

func TestFirstRunModeHintAutoDismissesAfterCountdown(t *testing.T) {
	oldDuration := modeHintDuration
	modeHintDuration = 400 * time.Millisecond
	t.Cleanup(func() { modeHintDuration = oldDuration })

	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	if !a.modeHintVisible {
		t.Fatal("fresh config should show the hint")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !a.modeHintVisible {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if a.modeHintVisible {
		t.Fatal("mode hint should auto-dismiss after the countdown")
	}
	if again := newApp(); again.modeHintVisible {
		t.Fatal("auto-dismissed hint must stay dismissed on later launches")
	}
}
