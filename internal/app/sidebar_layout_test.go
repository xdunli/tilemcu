package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarCollapseExpandAndResize(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModePro // resizable desktop sidebars belong to the full pro workspace
	tt := ui.NewTester(a.view, 1280, 800)

	left, ok := tt.Find("收起左侧栏")
	if !ok {
		t.Fatalf("left sidebar collapse button not rendered; texts=%v", tt.Texts())
	}
	right, ok := tt.Find("收起右侧栏")
	if !ok {
		t.Fatalf("right sidebar collapse button not rendered")
	}
	// Both boundary buttons sit at the vertical center of their boundaries.
	if math.Abs(float64((left.Y+left.H/2)-(right.Y+right.H/2))) > 1.5 {
		t.Fatalf("sidebar buttons are not vertically centered on the same boundary line: left=%+v right=%+v", left, right)
	}
	if left.H < 200 || right.H < 200 {
		t.Fatalf("divider strip should span the body height, got left=%+v right=%+v", left, right)
	}
	if !tt.HasText("属性与工程体检") {
		t.Fatalf("right panel should be visible initially")
	}

	// Click the left boundary pill to collapse, then expand again.
	if err := tt.Click("收起左侧栏"); err != nil {
		t.Fatalf("collapse left: %v", err)
	}
	tt.Frame()
	if !a.leftSidebarCollapsed {
		t.Fatalf("left sidebar did not collapse after click")
	}
	if _, ok := tt.Find("展开左侧栏"); !ok {
		t.Fatalf("expand label missing after collapsing left sidebar")
	}
	if err := tt.Click("展开左侧栏"); err != nil {
		t.Fatalf("expand left: %v", err)
	}
	tt.Frame()
	if a.leftSidebarCollapsed {
		t.Fatalf("left sidebar did not expand after click")
	}

	// Drag the left boundary right by 60 DIPs to widen the left sidebar.
	left, _ = tt.Find("收起左侧栏")
	lx, ly := left.X+left.W/2, left.Y+left.H/2-80
	tt.Move(lx, ly)
	tt.Press(lx, ly)
	tt.Move(lx+30, ly)
	tt.Move(lx+60, ly)
	tt.Release(lx+60, ly)
	tt.Frame()
	if got := a.effectiveLeftSidebarWidth(); math.Abs(float64(got-344)) > 2 {
		t.Fatalf("left sidebar drag resize: got width %.1f, want ~344", got)
	}

	// Drag far past the limit and verify clamping.
	left, ok = tt.Find("收起左侧栏")
	if !ok {
		t.Fatalf("left divider label missing after drag1, collapsed=%v", a.leftSidebarCollapsed)
	}
	lx, ly = left.X+left.W/2, left.Y+left.H/2-80
	tt.Move(lx, ly)
	tt.Press(lx, ly)
	tt.Move(lx+700, ly)
	tt.Release(lx+700, ly)
	tt.Frame()
	if got := a.effectiveLeftSidebarWidth(); got != leftSidebarMaxWidth {
		t.Fatalf("left sidebar max clamp failed: got %.1f, want %.1f", got, leftSidebarMaxWidth)
	}

	// Right boundary: drag left to widen the right panel, then collapse/expand.
	if err := tt.Click("收起右侧栏"); err != nil {
		t.Fatalf("collapse right: %v", err)
	}
	tt.Frame()
	if !a.rightSidebarCollapsed {
		t.Fatalf("right sidebar did not collapse after click")
	}
	if tt.HasText("属性与工程体检") {
		t.Fatalf("right panel content still rendered after collapsing")
	}
	if _, ok := tt.Find("展开右侧栏"); !ok {
		t.Fatalf("expand label missing after collapsing right sidebar")
	}
	if err := tt.Click("展开右侧栏"); err != nil {
		t.Fatalf("expand right: %v", err)
	}
	tt.Frame()
	if a.rightSidebarCollapsed || !tt.HasText("属性与工程体检") {
		t.Fatalf("right sidebar did not expand after click")
	}
	right, _ = tt.Find("收起右侧栏")
	rx, ry := right.X+right.W/2, right.Y+right.H/2-80
	tt.Move(rx, ry)
	tt.Press(rx, ry)
	tt.Move(rx-25, ry)
	tt.Move(rx-50, ry)
	tt.Release(rx-50, ry)
	tt.Frame()
	if got := a.effectiveRightSidebarWidth(); math.Abs(float64(got-386)) > 2 {
		t.Fatalf("right sidebar drag resize: got width %.1f, want ~386", got)
	}
}
