package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestMobileLayoutNavigationAndPanes verifies the phone layout uses the
// single-pane workspace with bottom navigation and hides desktop sidebars.
func TestMobileLayoutNavigationAndPanes(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	if _, ok := tt.Find("收起左侧栏"); ok {
		t.Fatalf("desktop sidebar divider should not be rendered on phones")
	}
	for _, label := range []string{"底部导航：积木", "底部导航：画布", "底部导航：代码", "底部导航：属性", "底部导航：AI"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("mobile bottom nav missing %q", label)
		}
	}
	if tt.HasText("属性与工程体检") {
		t.Fatalf("props panel should not be visible on the initial canvas tab")
	}

	if err := tt.Click("底部导航：积木"); err != nil {
		t.Fatalf("open blocks pane: %v", err)
	}
	tt.Frame()
	if a.mobilePane != "blocks" {
		t.Fatalf("mobilePane=%q, want blocks", a.mobilePane)
	}
	if _, ok := tt.Find("搜索积木"); !ok {
		t.Fatalf("blocks pane should render the block palette with search")
	}

	if err := tt.Click("底部导航：代码"); err != nil {
		t.Fatalf("open code pane: %v", err)
	}
	tt.Frame()
	if a.mobilePane != "workspace" || a.centerTab != 1 {
		t.Fatalf("code tab state: pane=%q centerTab=%d", a.mobilePane, a.centerTab)
	}
	if !tt.HasText("可选中复制") {
		t.Fatalf("mobile code view should show selectable/copyable code hint")
	}

	// Open the mobile file picker and switch to a different generated file.
	if err := tt.Click("选择生成文件"); err != nil {
		t.Fatalf("open file picker: %v", err)
	}
	tt.Frame()
	if !a.mobileFilePickerOpen {
		t.Fatalf("file picker did not open")
	}
	if _, ok := tt.Find("筛选生成文件"); !ok {
		t.Fatalf("file picker search input missing")
	}
	if err := tt.Click("Core/Src/blocks.c"); err != nil {
		t.Fatalf("pick Core/Src/blocks.c: %v", err)
	}
	tt.Frame()
	if a.mobileFilePickerOpen {
		t.Fatalf("file picker should close after picking a file")
	}
	if a.genFile != "Core/Src/blocks.c" {
		t.Fatalf("genFile=%q, want Core/Src/blocks.c", a.genFile)
	}

	if err := tt.Click("底部导航：属性"); err != nil {
		t.Fatalf("open props pane: %v", err)
	}
	tt.Frame()
	if a.mobilePane != "props" || !tt.HasText("属性与工程体检") {
		t.Fatalf("props pane not rendered: pane=%q", a.mobilePane)
	}

	if err := tt.Click("底部导航：AI"); err != nil {
		t.Fatalf("open AI pane: %v", err)
	}
	tt.Frame()
	if a.mobilePane != "ai" || !a.aiOpen {
		t.Fatalf("AI pane state: pane=%q aiOpen=%v", a.mobilePane, a.aiOpen)
	}
	if !tt.HasText("AI 工程助手") {
		t.Fatalf("AI pane title missing")
	}

	if err := tt.Click("底部导航：画布"); err != nil {
		t.Fatalf("return to canvas: %v", err)
	}
	tt.Frame()
	if a.mobilePane != "workspace" || a.centerTab != 0 {
		t.Fatalf("canvas tab state: pane=%q centerTab=%d", a.mobilePane, a.centerTab)
	}
	if _, ok := tt.Find("缩小画布"); !ok {
		t.Fatalf("mobile canvas zoom controls missing")
	}

	// Every AI entry point (including shortcut / command palette) must switch
	// the phone layout to the full-screen AI pane.
	a.openAIModal()
	tt.Frame()
	if a.mobilePane != "ai" || !a.aiOpen {
		t.Fatalf("openAIModal should switch mobile pane to ai: pane=%q aiOpen=%v", a.mobilePane, a.aiOpen)
	}
}

func mustButtonInside(t *testing.T, tt *ui.Tester, label string, w, h float32) {
	t.Helper()
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatalf("button %q not found", label)
	}
	if rect.W <= 0 || rect.H <= 0 {
		t.Fatalf("button %q has empty bounds: %+v", label, rect)
	}
	if rect.X < -0.5 || rect.Y < -0.5 || rect.X+rect.W > w+0.5 || rect.Y+rect.H > h+0.5 {
		t.Fatalf("button %q overflows %dx%d viewport: %+v", label, int(w), int(h), rect)
	}
}

// TestMobileDialogsFitViewport checks every primary mobile dialog renders its
// main action inside a 390x844 phone viewport.
func TestMobileDialogsFitViewport(t *testing.T) {
	const w, h = 390, 844
	cases := []struct {
		name  string
		setup func(a *App)
		text  string
		btn   string
	}{
		{"templates", func(a *App) { a.templateOpen = true }, "新建工程 · 选择模板", "使用此模板"},
		{"chip picker", func(a *App) { a.openChipPicker("header") }, "选择目标芯片", "使用此芯片"},
		{"pinout", func(a *App) { a.openPinout("") }, "引脚图", "完成"},
		{"export", func(a *App) { a.openExportDialog() }, "导出工程 · 选择目标与目录", "保存并导出"},
		{"settings", func(a *App) { a.openSettingsDialog() }, "工程设置 · 统一工程模型", "保存并应用"},
		{"search", func(a *App) { a.openSearchDialog() }, "工程搜索与替换", "全部替换"},
		{"guide", func(a *App) { a.guideOpen = true }, "上手指南", "知道了，开始使用"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp()
			a.dismissModeHint()
			tc.setup(a)
			tt := ui.NewTester(a.view, w, h)
			tt.Frame()
			if !tt.HasText(tc.text) {
				// Fall back to substring matching for titles that include dynamic suffixes.
				found := false
				for _, txt := range tt.Texts() {
					if strings.Contains(txt, tc.text) {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("dialog title %q not rendered", tc.text)
				}
			}
			mustButtonInside(t, tt, tc.btn, w, h)
		})
	}
}

// TestMobilePWAStaticAssets guards the installable PWA shell files.
func TestMobilePWAStaticAssets(t *testing.T) {
	manifest, err := os.ReadFile("assets/manifest.webmanifest")
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	for _, want := range []string{`"display": "standalone"`, `"start_url": "./"`, `"scope": "./"`, "icon-192.png", "icon-512-maskable.png"} {
		if !strings.Contains(string(manifest), want) {
			t.Fatalf("manifest missing %s", want)
		}
	}
	sw, err := os.ReadFile("assets/sw.js")
	if err != nil {
		t.Fatalf("read service worker: %v", err)
	}
	for _, want := range []string{"req.method !== 'GET'", "path.endsWith('.wasm')", "path.includes('/sdk/')", "cache.match"} {
		if !strings.Contains(string(sw), want) {
			t.Fatalf("service worker missing %s", want)
		}
	}
	shell, err := os.ReadFile("assets/web_index.html")
	if err != nil {
		t.Fatalf("read web shell: %v", err)
	}
	for _, want := range []string{"rel=\"manifest\"", "apple-touch-icon", "tilemcuInstallApp", "serviceWorker", "@media (max-width:899px)"} {
		if !strings.Contains(string(shell), want) {
			// width might be formatted with spaces; tolerate that variant.
			if want == "@media (max-width:899px)" && strings.Contains(string(shell), "@media (max-width: 899px)") {
				continue
			}
			t.Fatalf("web shell missing %s", want)
		}
	}
	for _, icon := range []string{"assets/icon-192.png", "assets/icon-512-maskable.png", "assets/apple-touch-icon.png"} {
		if st, err := os.Stat(icon); err != nil || st.Size() < 1000 {
			t.Fatalf("PWA icon %s missing or too small", icon)
		}
	}
}

func TestBrowserOpenProjectPickerAllowsUnknownExtension(t *testing.T) {
	src, err := os.ReadFile("internal/app/ui_workspace.go")
	if err != nil {
		t.Fatalf("read ui_workspace.go: %v", err)
	}
	if !strings.Contains(string(src), `browserStartRawFilePick("")`) {
		t.Fatalf("打开工程必须不限制 accept，否则手机文件选择器会把 .tilemcu 置灰")
	}
	if strings.Contains(string(src), `browserStartRawFilePick(".tilemcu`) {
		t.Fatalf("打开工程不应把 .tilemcu 传给 accept")
	}
}

func TestTopBarPrioritizesOpenProjectOnDesktopAndMobile(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
	}{
		{"desktop", 1440},
		{"mobile-390", 390},
		{"mobile-360", 360},
		{"mobile-320", 320},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp()
			a.dismissModeHint()
			tt := ui.NewTester(a.view, tc.width, 844)
			tt.Frame()
			rect, ok := tt.Find("顶部打开工程")
			if !ok {
				t.Fatalf("顶部缺少主要「打开」按钮（%s）", tc.name)
			}
			width := float32(tc.width)
			// 2026-12-26: desktop header wraps its overflow row below the first
			// row, so the primary 打开 button can sit at Y>48 while still inside
			// the header band; mobile keeps the compact single-row 48px bar.
			headerLimit := float32(48.5)
			if tc.width >= 900 {
				headerLimit = 80
			}
			if rect.X < -0.5 || rect.X+rect.W > width+0.5 || rect.Y < -0.5 || rect.Y+rect.H > headerLimit {
				t.Fatalf("「打开」按钮超出顶部栏或屏幕：%+v (width=%v limit=%v)", rect, width, headerLimit)
			}
		})
	}
}
