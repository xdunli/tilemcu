package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBusinessCodeHasNoRestoreTemplateButton(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.centerTab = 2
	tt := ui.NewTester(a.view, 1440, 900)
	if tt.HasText("恢复模板注释") {
		t.Fatal("business code editor must not render the bottom-right restore-template button")
	}
	if tt.HasText("恢复业务代码为模板注释") {
		t.Fatal("business code editor must not expose the restore-template action")
	}
}
