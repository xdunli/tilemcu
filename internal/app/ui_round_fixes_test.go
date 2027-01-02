package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRoundUIBackupLabelAndBusinessPreview(t *testing.T) {
	isolateTileMCUConfig(t)
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModePro
	a.modeHintEligible = false

	// 源码页顶部按钮改名为“备份”，不再出现旧的长文案。
	a.leftTab = 2
	tt := ui.NewTester(a.view, 1440, 900)
	if tt.HasText("导出我的源码") {
		t.Fatal("sources tab should not keep the old long export label")
	}
	if !tt.HasText("备份") {
		t.Fatal("sources tab should show the concise 备份 button")
	}

	// 业务代码页默认带行号高亮的预览，不再出现预览/编辑切换文案。
	a.centerTab = 2
	tt = ui.NewTester(a.view, 1440, 900)
	if tt.HasText("切换到带行号的只读预览") || tt.HasText("切换到代码编辑模式") {
		t.Fatal("business tab should not expose the preview/edit toggle")
	}
	if !tt.HasText("工程级业务代码（C 语言）") {
		t.Fatal("business tab header missing")
	}
}

func TestRoundUIExportAsksForConfigFirst(t *testing.T) {
	isolateTileMCUConfig(t)
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModePro
	a.modeHintEligible = false
	a.proj.ExportDir = ""
	a.exportOpen = false
	a.startExport()
	if !a.exportOpen {
		t.Fatal("exporting a project without export config should open the export template dialog first")
	}
}

func TestRoundUIAuthTabsRender(t *testing.T) {
	isolateTileMCUConfig(t)
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModePro
	a.modeHintEligible = false
	a.cloud.authOpen = true
	a.cloud.authMode = "register"
	tt := ui.NewTester(a.view, 1440, 900)
	for _, label := range []string{"登录", "注册", "找回密码"} {
		if !tt.HasText(label) {
			t.Fatalf("auth dialog missing tab %q", label)
		}
	}
}
