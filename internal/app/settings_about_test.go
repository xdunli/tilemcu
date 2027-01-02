package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsDialogShowsAboutAndAGPLLicense(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	a.openSettingsDialog()
	tt := ui.NewTester(a.view, 1280, 900)
	tt.Frame()
	if err := tt.Click("关于"); err != nil {
		t.Fatalf("click 关于 category failed: %v", err)
	}
	tt.Frame()
	var all strings.Builder
	for _, txt := range tt.Texts() {
		all.WriteString(txt)
		all.WriteString("\n")
	}
	text := all.String()
	for _, want := range []string{
		"关于 TileMCU",
		"https://tilemcu.com",
		"https://github.com/xdunli/tilemcu",
		"AGPL-3.0",
		"Copyright (C) 2026 Xdunli",
		"GNU Affero General Public License v3.0",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("settings dialog missing about/license text %q", want)
		}
	}
}
