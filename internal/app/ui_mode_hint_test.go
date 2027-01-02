package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFirstRunPromptOffersOnboardingAndPersistsSeen(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TILEMCU_CONFIG_DIR", dir)

	a := newApp()
	if a.uiMode != uiModePro {
		t.Fatalf("fresh install should default to pro mode, got %q", a.uiMode)
	}
	if !a.modeHintVisible || a.modeHintEligible {
		t.Fatalf("fresh install should show the one-time onboarding prompt: visible=%v eligible=%v", a.modeHintVisible, a.modeHintEligible)
	}
	if !a.onboarding.warmPaused.Load() {
		t.Fatal("startup warmup must stay paused while the welcome prompt is visible")
	}
	prefs := loadUIPreferences()
	if !prefs.UIModeHintSeen || prefs.UIMode != uiModePro {
		t.Fatalf("first-run prompt should persist seen state and default mode: %+v", prefs)
	}

	a.proj = NewDemoProject()
	a.homeOpen = true
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	for _, want := range []string{"欢迎使用 TileMCU", "开始新手引导", "先自己逛逛"} {
		if !tt.HasText(want) {
			t.Fatalf("first-run prompt missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("开始新手引导"); err != nil {
		t.Fatalf("click start onboarding: %v", err)
	}
	tt.Frame()
	if a.modeHintVisible {
		t.Fatal("starting onboarding should dismiss the welcome prompt")
	}
	if !a.onboarding.active || a.onboarding.step != 0 || !a.onboarding.fromFirstRun {
		t.Fatalf("expected active first-run onboarding step 0, got active=%v step=%d first=%v", a.onboarding.active, a.onboarding.step, a.onboarding.fromFirstRun)
	}
	if a.homeOpen {
		t.Fatal("starting onboarding should enter the editor with the tutorial project")
	}
	if a.proj == nil || a.proj.Name != "LED 闪烁入门" {
		t.Fatalf("tutorial project not loaded: %+v", a.proj)
	}
	if tt.HasText("打开芯片库") == false {
		t.Fatalf("step 0 coach card should be visible; texts=%v", tt.Texts())
	}

	// A second launch in the same config directory must never show the prompt again.
	reloaded := newApp()
	if reloaded.modeHintVisible || reloaded.modeHintEligible {
		t.Fatalf("prompt must not reappear after being seen: visible=%v eligible=%v", reloaded.modeHintVisible, reloaded.modeHintEligible)
	}
}

func TestFirstRunPromptDismissKeepsModeAndPersists(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.proj = NewDemoProject()
	a.homeOpen = true
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("先自己逛逛"); err != nil {
		t.Fatalf("click dismiss prompt: %v", err)
	}
	tt.Frame()
	if a.modeHintVisible {
		t.Fatal("dismiss button should close the prompt")
	}
	if a.uiMode != uiModePro {
		t.Fatalf("dismiss should keep pro mode, got %q", a.uiMode)
	}
	if tt.HasText("欢迎使用 TileMCU") {
		t.Fatalf("dismissed prompt should disappear; texts=%v", tt.Texts())
	}
	if again := newApp(); again.modeHintVisible {
		t.Fatal("closing the prompt should mark it seen for later launches")
	}
}

func TestManualModeSwitchDismissesFirstRunPrompt(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	manual := newApp()
	if !manual.modeHintVisible {
		t.Fatal("fresh config should show the prompt")
	}
	manual.setUIMode(uiModeSimple)
	if manual.modeHintVisible {
		t.Fatal("manual mode switch should dismiss the prompt immediately")
	}
	if again := newApp(); again.modeHintVisible {
		t.Fatal("after a manual switch the prompt must stay dismissed on later launches")
	}
}
