package app

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestLoadingSpinnerIsAnimated(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(16).Children(func() {
			loadingSpinner(c, ui.RGB(30, 180, 120), 24, "加载中测试")
		})
	}, 120, 80)
	if _, ok := tt.Find("加载中测试"); !ok {
		t.Fatal("spinner accessibility label missing")
	}
	before := append([]byte(nil), tt.Image().Pix...)
	tt.Advance(150 * time.Millisecond)
	if bytes.Equal(before, tt.Image().Pix) {
		t.Fatal("spinner pixels did not change over time; loading indicator is static")
	}
}

func TestBusyStatesShowAnimatedSpinner(t *testing.T) {
	t.Run("global busy banner and status bar", func(t *testing.T) {
		a := newApp()
		a.dismissModeHint()
		a.proj = NewDemoProject()
		a.busyText = "正在导出 STM32 工程…"
		a.status = "正在生成 C 代码、报告与目标平台工程文件…"
		tt := ui.NewTester(a.view, 1280, 800)
		label := "正在处理：" + a.busyText
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("global busy spinner label %q missing", label)
		}
		before := append([]byte(nil), tt.Image().Pix...)
		tt.Advance(150 * time.Millisecond)
		if bytes.Equal(before, tt.Image().Pix) {
			t.Fatal("global busy spinner is not animating")
		}
	})

	t.Run("ai chat busy", func(t *testing.T) {
		a := newApp()
		a.dismissModeHint()
		a.proj = NewDemoProject()
		a.aiOpen = true
		a.aiChatBusy = true
		a.aiChatScroll.Y = math.MaxFloat32
		tt := ui.NewTester(a.view, 1440, 900)
		if _, ok := tt.Find("AI 正在思考"); !ok {
			t.Fatal("AI chat header/busy strip spinner missing")
		}
		if !tt.HasText("正在理解你的需求并规划动作，请稍候…") {
			t.Fatal("AI chat thinking bubble missing")
		}
	})

	t.Run("compile dialog", func(t *testing.T) {
		a := newApp()
		a.dismissModeHint()
		a.proj = NewDemoProject()
		a.compileOpen = true
		a.compileRunning = true
		tt := ui.NewTester(a.view, 1440, 900)
		if _, ok := tt.Find("正在编译固件"); !ok {
			t.Fatal("compile dialog spinner missing")
		}
	})

	t.Run("flash dialog", func(t *testing.T) {
		a := newApp()
		a.dismissModeHint()
		a.proj = NewDemoProject()
		a.compileResult = &CompileResult{OutputDir: "build/firmware"}
		a.flashOpen = true
		a.flashRunning = true
		tt := ui.NewTester(a.view, 1440, 900)
		if _, ok := tt.Find("正在烧录固件"); !ok {
			t.Fatal("flash dialog spinner missing")
		}
	})

	t.Run("version restore", func(t *testing.T) {
		a := newApp()
		a.dismissModeHint()
		a.proj = NewDemoProject()
		a.versionOpen = true
		a.versionRestoring = true
		tt := ui.NewTester(a.view, 1440, 900)
		if _, ok := tt.Find("正在载入历史版本"); !ok {
			t.Fatal("version restore spinner missing")
		}
	})

	t.Run("browser asset chunk loading", func(t *testing.T) {
		a := newApp()
		a.dismissModeHint()
		a.proj = NewDemoProject()
		tt := ui.NewTester(func(c *ui.Context) {
			a.assetLoadingView(c, darkPalette(), lazyAssetKindHZK16, "中文字库（HZK16）")
		}, 420, 260)
		if _, ok := tt.Find("正在加载中文字库（HZK16）"); !ok {
			t.Fatal("HZK16 asset loading spinner accessibility label missing")
		}
		if !tt.HasText("正在加载中文字库（HZK16）…") {
			t.Fatal("HZK16 asset loading text missing")
		}
		before := append([]byte(nil), tt.Image().Pix...)
		tt.Advance(150 * time.Millisecond)
		if bytes.Equal(before, tt.Image().Pix) {
			t.Fatal("asset loading spinner is not animating")
		}
	})

	t.Run("oled image decode", func(t *testing.T) {
		a := newApp()
		a.dismissModeHint()
		a.proj = NewDemoProject()
		a.oledImgOpen = true
		a.dialogBusy = true
		tt := ui.NewTester(a.view, 1440, 900)
		if _, ok := tt.Find("正在解析图片"); !ok {
			t.Fatal("OLED image dialog spinner missing")
		}
	})
}
