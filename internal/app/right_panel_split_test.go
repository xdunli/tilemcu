package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRightPanelDesktopTabsAndSplitter(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj = NewDemoProject()
	a.uiMode = uiModePro
	tt := ui.NewTester(a.view, 1600, 900)
	tt.Frame()

	if !tt.HasText("用户变量") || !tt.HasText("引脚占用") {
		t.Fatalf("desktop right panel should show both tabs; texts=%v", tt.Texts())
	}
	const varHint = "引用计数 · 全工程重命名 · 输入已有变量名可更新类型/初值"
	if !tt.HasText(varHint) {
		t.Fatalf("variables tab should be active by default")
	}
	uses := a.pinUsesForUI()
	if len(uses) == 0 {
		t.Fatalf("demo project should report pin usages")
	}
	if err := tt.Click("引脚占用"); err != nil {
		t.Fatalf("click pin tab: %v", err)
	}
	tt.Frame()
	if a.rightPanelBottomTab != rightPanelTabPins {
		t.Fatalf("bottom tab=%d, want pins", a.rightPanelBottomTab)
	}
	if tt.HasText(varHint) {
		t.Fatalf("variables content should hide when pin tab is active")
	}
	if !tt.HasText(uses[0].Pin) {
		t.Fatalf("pin tab should show pin usage %q", uses[0].Pin)
	}

	split, ok := tt.AccessByRole(ui.RoleSplitter, "")
	if !ok {
		t.Fatalf("desktop right panel splitter not found")
	}
	sx := split.Bounds.X + split.Bounds.W/2
	sy := split.Bounds.Y + split.Bounds.H/2
	tt.Move(sx, sy)
	if tt.Cursor() != ui.CursorResizeNS {
		t.Fatalf("cursor over right-panel splitter = %v, want CursorResizeNS", tt.Cursor())
	}
	start := a.rightPanelBottomHeight
	tt.Press(sx, sy)
	tt.Move(sx, sy-50)
	tt.Release(sx, sy-50)
	tt.Frame()
	if a.rightPanelBottomHeight < start+40 {
		t.Fatalf("dragging splitter up should grow bottom pane: start=%v now=%v", start, a.rightPanelBottomHeight)
	}

	if err := tt.Click("用户变量"); err != nil {
		t.Fatalf("click variables tab: %v", err)
	}
	tt.Frame()
	if a.rightPanelBottomTab != rightPanelTabVars {
		t.Fatalf("bottom tab=%d, want vars", a.rightPanelBottomTab)
	}
	if !tt.HasText(varHint) {
		t.Fatalf("variables content should return after selecting the variables tab")
	}
}

func TestRightPanelSimpleToggleRevealsDesktopTabs(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModeSimple
	a.dismissModeHint()
	a.proj = NewDemoProject()
	tt := ui.NewTester(a.view, 1600, 900)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleSplitter, ""); ok {
		t.Fatalf("folded simple mode should not render the right-panel splitter yet")
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("open header 更多: %v", err)
	}
	if err := tt.Click("变量与引脚"); err != nil {
		t.Fatalf("click 变量与引脚 from 更多: %v", err)
	}
	tt.Frame()
	if !a.simpleInfoPanelOpen {
		t.Fatalf("clicking 变量与引脚 should open the on-demand info panel")
	}
	if !tt.HasText("用户变量") || !tt.HasText("引脚占用") {
		t.Fatalf("expanded desktop panel should expose variables and pin usage; texts=%v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleSplitter, ""); ok {
		t.Fatalf("simple mode right panel should not render a collapse divider")
	}
	if tt.HasText("收起右侧栏") {
		t.Fatalf("simple mode right panel should not offer a collapse button")
	}
}

func TestRightPanelMobileKeepsSingleColumnList(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModeSimple
	a.dismissModeHint()
	a.proj = NewDemoProject()
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if err := tt.Click("底部导航：属性"); err != nil {
		t.Fatalf("open mobile props pane: %v", err)
	}
	tt.Frame()
	if err := tt.Click("展开变量与引脚信息"); err != nil {
		t.Fatalf("expand mobile right panel: %v", err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleSplitter, ""); ok {
		t.Fatalf("mobile props list must not use the desktop splitter")
	}
	const varHint = "引用计数 · 全工程重命名 · 输入已有变量名可更新类型/初值"
	if !tt.HasText("用户变量") || !tt.HasText(varHint) {
		t.Fatalf("mobile list should show variables inline")
	}
	uses := a.pinUsesForUI()
	if len(uses) > 0 {
		if !tt.HasText("引脚占用") || !tt.HasText(uses[0].Pin) {
			t.Fatalf("mobile list should show pin usage inline alongside variables")
		}
	} else if !tt.HasText("引脚占用") {
		t.Fatalf("mobile list should show pin section header")
	}
}
