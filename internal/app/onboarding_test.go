package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func newOnboardingTestApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.proj = NewDemoProject()
	a.homeOpen = true
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("开始新手引导"); err != nil {
		t.Fatalf("click start onboarding: %v", err)
	}
	tt.Frame()
	return a, tt
}

func TestOnboardingFullWalkthroughShowsConfettiThenDismisses(t *testing.T) {
	a, tt := newOnboardingTestApp(t)
	if !a.onboarding.active || a.onboarding.step != 0 {
		t.Fatalf("onboarding should start at step 0: active=%v step=%d", a.onboarding.active, a.onboarding.step)
	}
	// Step 0: open chip picker via the highlighted button.
	if err := tt.Click("帮我打开芯片库"); err != nil {
		t.Fatalf("step 0 action: %v", err)
	}
	tt.Frame()
	if a.onboarding.step != 1 || !a.chipPickerOpen {
		t.Fatalf("after opening chip picker want step 1 + picker open, got step=%d open=%v", a.onboarding.step, a.chipPickerOpen)
	}
	if !a.onboarding.chipPickerSeen {
		t.Fatal("chip picker seen flag should be set")
	}
	if !tt.HasText("搜索并配置 MCU") {
		t.Fatalf("step 1 coach card missing; texts=%v", tt.Texts())
	}
	// Step 1: fallback choose target chip.
	if err := tt.Click("选择 STM32F103C8T6"); err != nil {
		t.Fatalf("step 1 action: %v", err)
	}
	tt.Frame()
	if !strings.EqualFold(a.proj.Chip, onboardingChipTarget) {
		t.Fatalf("chip = %q, want %q", a.proj.Chip, onboardingChipTarget)
	}
	if a.chipPickerOpen {
		t.Fatal("chip picker should be closed after choosing target")
	}
	if a.onboarding.step != 2 {
		t.Fatalf("after chip selection want step 2, got %d", a.onboarding.step)
	}
	// Step 2: search palette.
	if err := tt.Click("帮我搜索「翻转」"); err != nil {
		t.Fatalf("step 2 action: %v", err)
	}
	tt.Frame()
	if a.onboarding.step != 3 {
		t.Fatalf("after palette search want step 3, got %d (search=%q)", a.onboarding.step, a.paletteSearch)
	}
	if !a.onboardingPaletteHasToggle() {
		t.Fatal("palette search should expose gpio.toggle for the drag step")
	}
	// Step 3: add toggle block.
	if err := tt.Click("帮我添加「GPIO 翻转」"); err != nil {
		t.Fatalf("step 3 action: %v", err)
	}
	tt.Frame()
	toggle := a.onboardingToggleBlock()
	if toggle == nil {
		t.Fatal("toggle block should exist after step 3")
	}
	if a.onboarding.step != 4 {
		t.Fatalf("after adding block want step 4, got %d", a.onboarding.step)
	}
	// Step 4: connect loop body -> toggle input.
	if err := tt.Click("帮我连好这条线"); err != nil {
		t.Fatalf("step 4 action: %v", err)
	}
	tt.Frame()
	if !a.onboardingHasEdge() {
		t.Fatal("loop -> toggle edge should exist after step 4")
	}
	if a.onboarding.step != 5 {
		t.Fatalf("after connecting want step 5, got %d", a.onboarding.step)
	}
	// Step 5: change pin PA5 -> PA6.
	if err := tt.Click("帮我改成 PA6"); err != nil {
		t.Fatalf("step 5 action: %v", err)
	}
	tt.Frame()
	toggle = a.onboardingToggleBlock()
	if toggle == nil || toggle.Params["pin"] != onboardingNewPin {
		t.Fatalf("toggle pin = %v, want %s", toggle, onboardingNewPin)
	}
	if a.onboarding.step != 6 {
		t.Fatalf("after changing pin want step 6, got %d", a.onboarding.step)
	}
	// Step 6: open generated code.
	if err := tt.Click("查看生成代码"); err != nil {
		t.Fatalf("step 6 action: %v", err)
	}
	tt.Frame()
	if a.centerTab != 1 {
		t.Fatalf("centerTab = %d, want 1", a.centerTab)
	}
	if a.onboarding.step != 7 {
		t.Fatalf("after viewing code want step 7, got %d", a.onboarding.step)
	}
	// Step 7: finish via generate project.
	if err := tt.Click("一键生成工程"); err != nil {
		t.Fatalf("step 7 action: %v", err)
	}
	tt.Frame()
	if a.onboarding.active || !a.onboarding.done {
		t.Fatalf("after final step want celebration done: active=%v done=%v", a.onboarding.active, a.onboarding.done)
	}
	if !tt.HasText("新手引导完成！") {
		t.Fatalf("celebration card missing; texts=%v", tt.Texts())
	}
	if len(a.onboarding.particles) == 0 {
		t.Fatal("confetti particles should be initialized on celebration frame")
	}
	if err := tt.Click("开始创作"); err != nil {
		t.Fatalf("dismiss celebration: %v", err)
	}
	tt.Frame()
	if a.onboarding.done || a.onboarding.active {
		t.Fatalf("celebration should dismiss cleanly: done=%v active=%v", a.onboarding.done, a.onboarding.active)
	}
	if a.proj == nil || a.proj.Name != "LED 闪烁入门" {
		t.Fatalf("first-run completion should stay in tutorial project, got %+v", a.proj)
	}
}

func TestOnboardingSkipRestoresPreviousProjectAndScreen(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.modeHintVisible = false
	a.modeHintEligible = false
	orig := NewDemoProject()
	orig.Name = "我的原工程"
	a.adoptProject(orig, "", "test", 0)
	a.projectDirty = true
	a.homeOpen = true
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	a.startOnboarding(false)
	tt.Frame()
	if !a.onboarding.active || a.onboarding.fromFirstRun {
		t.Fatalf("manual onboarding should be active and not first-run")
	}
	if a.proj == orig {
		t.Fatal("onboarding should switch to the tutorial project")
	}
	if err := tt.Click("跳过引导"); err != nil {
		t.Fatalf("click skip: %v", err)
	}
	tt.Frame()
	if a.onboarding.active || a.onboarding.done {
		t.Fatalf("skip should exit onboarding: active=%v done=%v", a.onboarding.active, a.onboarding.done)
	}
	if a.proj != orig || a.proj.Name != "我的原工程" {
		t.Fatalf("skip should restore the previous project, got %+v", a.proj)
	}
	if !a.homeOpen {
		t.Fatal("skip should restore the previous home screen")
	}
	if !a.projectDirty {
		t.Fatal("skip should preserve previous dirty flag")
	}
}

func TestOnboardingFirstRunSkipReturnsHomeWithoutDirtyTutorial(t *testing.T) {
	a, tt := newOnboardingTestApp(t)
	if err := tt.Click("跳过引导"); err != nil {
		t.Fatalf("click skip on first-run tour: %v", err)
	}
	tt.Frame()
	if a.onboarding.active || a.onboarding.done {
		t.Fatal("first-run skip should close the tour")
	}
	if !a.homeOpen {
		t.Fatal("first-run skip should return to the home dashboard")
	}
	if a.projectDirty {
		t.Fatal("skipped tutorial project should not leave a dirty prompt")
	}
}

func TestOnboardingStepAutoAdvanceOnDragAndConnect(t *testing.T) {
	a, tt := newOnboardingTestApp(t)
	// Fast-forward to step 3 (drag) using fallbacks through steps 0..2.
	a.openChipPicker("header")
	tt.Frame()
	a.chooseOnboardingChip()
	tt.Frame()
	a.paletteSearchDraft = "翻转"
	a.applyPaletteSearch()
	tt.Frame()
	if a.onboarding.step != 3 {
		t.Fatalf("want step 3 before drag, got %d", a.onboarding.step)
	}
	// Simulate dropping the palette item onto the canvas.
	a.ensureOnboardingToggleBlock()
	tt.Frame()
	if a.onboarding.step != 4 {
		t.Fatalf("adding gpio.toggle should auto-advance to connect step, got %d", a.onboarding.step)
	}
	a.ensureOnboardingEdge()
	tt.Frame()
	if a.onboarding.step != 5 {
		t.Fatalf("adding loop->toggle edge should auto-advance to params step, got %d", a.onboarding.step)
	}
	a.setOnboardingPin(onboardingNewPin)
	tt.Frame()
	if a.onboarding.step != 6 {
		t.Fatalf("changing toggle pin should auto-advance to code step, got %d", a.onboarding.step)
	}
	a.centerTab = 1
	tt.Frame()
	if a.onboarding.step != 7 {
		t.Fatalf("opening generated code should auto-advance to export step, got %d", a.onboarding.step)
	}
}
