package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsDialogStartsWithProjectCategoryAndHasLeftNav(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj = NewDemoProject()
	a.settingsTab = settingsTabAbout
	a.openSettingsDialog()
	if a.settingsTab != settingsTabProject {
		t.Fatalf("settings dialog should always open on project settings, got %q", a.settingsTab)
	}
	if a.settingsButtonsOpen {
		t.Fatal("button layout overrides should start collapsed")
	}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	for _, want := range []string{"工程设置", "界面", "语言", "操作历史", "关于", "目标与工具链", "编译与链接", "目标芯片"} {
		if !tt.HasText(want) {
			t.Fatalf("settings dialog missing %q", want)
		}
	}
	for _, hidden := range []string{"关于 TileMCU", "界面与按钮", "界面语言"} {
		if tt.HasText(hidden) {
			t.Fatalf("project settings tab should not render other category card %q", hidden)
		}
	}

	if err := tt.Click("界面"); err != nil {
		t.Fatalf("click 界面 failed: %v", err)
	}
	tt.Frame()
	if a.settingsTab != settingsTabInterface || !tt.HasText("界面与按钮") {
		t.Fatalf("interface category did not activate: tab=%q", a.settingsTab)
	}

	if err := tt.Click("语言"); err != nil {
		t.Fatalf("click 语言 failed: %v", err)
	}
	tt.Frame()
	if a.settingsTab != settingsTabLanguage || !tt.HasText("界面语言") {
		t.Fatalf("language category did not activate: tab=%q", a.settingsTab)
	}

	if err := tt.Click("关于"); err != nil {
		t.Fatalf("click 关于 failed: %v", err)
	}
	tt.Frame()
	if a.settingsTab != settingsTabAbout || !tt.HasText("关于 TileMCU") {
		t.Fatalf("about category did not activate: tab=%q", a.settingsTab)
	}
}
