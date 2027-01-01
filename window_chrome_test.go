package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestWindowTitleBarLayout verifies the custom title bar sits at the top of the
// desktop window and its minimize/maximize/close buttons occupy the old title
// bar strip flush with the top-right corner, switching glyphs when maximized.
func TestWindowTitleBarLayout(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	for _, s := range []string{"最小化", "最大化", "关闭"} {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("window button %q missing", s)
		}
		if r.Y < -0.5 || r.Y+r.H > windowTitleBarHeight+0.5 || r.X+r.W > 1440.5 {
			t.Fatalf("window button %q outside title bar: %+v", s, r)
		}
	}
	closeRect, _ := tt.Find("关闭")
	if closeRect.X+closeRect.W < 1439 || closeRect.W != 46 || closeRect.H != windowTitleBarHeight {
		t.Fatalf("close button not flush top-right: %+v", closeRect)
	}
	maxRect, _ := tt.Find("最大化")
	if maxRect.X+maxRect.W != closeRect.X {
		t.Fatalf("maximize button should sit left of close: max=%+v close=%+v", maxRect, closeRect)
	}
	minRect, _ := tt.Find("最小化")
	if minRect.X+minRect.W != maxRect.X {
		t.Fatalf("minimize button should sit left of maximize: min=%+v max=%+v", minRect, maxRect)
	}

	a.windowMaximized = true
	tt.Frame()
	restore, ok := tt.Find("向下还原")
	if !ok || restore != maxRect {
		t.Fatalf("maximized window should show restore button at %+v, got %+v ok=%v", maxRect, restore, ok)
	}
	// The desktop header drops the large brand block now that the custom
	// title bar carries the icon and app name.
	if _, ok := tt.Find("拖拽一下 开发如此简单"); ok {
		t.Fatal("desktop header should not repeat the large brand logo/title")
	}
}
