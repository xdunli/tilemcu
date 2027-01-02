package app

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestWindowTitleBarLayout verifies the custom title bar sits at the top of the
// desktop window. On macOS the system keeps its own traffic lights on the left
// (TitleBarHiddenInset): the bar only shows a centered logo and no project
// name. On other platforms the app draws its own minimize/maximize/close
// buttons flush with the top-right corner, switching glyphs when maximized.
func TestWindowTitleBarLayout(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	tt := ui.NewTester(a.view, 1440, 900)

	if runtime.GOOS == "darwin" {
		// The room macOS traffic lights take on a 1440-wide window.
		tt.SetTitleBar(ui.TitleBar{Height: 66, Left: 79, Right: 0, Bottom: 33})

		if _, ok := tt.Find("最小化"); ok {
			t.Fatal("macOS keeps its own window controls; the app must not draw minimize")
		}
		// The project name may still appear in the toolbar below, but not in
		// the title bar band (bar.Bottom+7 = 40).
		if name, ok := tt.Find("blink-demo"); ok && name.Y < 40 {
			t.Fatalf("macOS title bar should not show the project name: %+v", name)
		}
		logo, ok := tt.Find("TileMCU")
		if !ok {
			t.Fatal("centered logo/title missing")
		}
		// Pinned to the lights' center line (~bar.Bottom-7 = 26) and inside a
		// compact bar.
		if c := logo.Y + logo.H/2; c < 12 || c > 36 {
			t.Fatalf("logo not on the traffic-light center line: center=%.1f rect=%+v", c, logo)
		}
		if logo.Y < -0.5 || logo.Y+logo.H > 52.5 {
			t.Fatalf("logo outside the title bar: %+v", logo)
		}
		if c := logo.X + logo.W/2; c < 720-90 || c > 720+90 {
			t.Fatalf("logo not centered horizontally: center=%.1f rect=%+v", c, logo)
		}
		return
	}

	tt.Frame()
	// Windows keeps the brand at the left edge but drops the project filename
	// from the title bar band; the filename may still appear in the toolbar.
	if name, ok := tt.Find("blink-demo"); ok && name.Y < windowTitleBarHeight {
		t.Fatalf("Windows title bar should not show the project name: %+v", name)
	}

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
