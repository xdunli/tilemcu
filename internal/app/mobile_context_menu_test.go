package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestMobileContextDialogDeleteBlock verifies the long-press action sheet fits a
// phone viewport, deletes the selected block, and closes itself afterwards.
func TestMobileContextDialogDeleteBlock(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	r := a.currentRoutine()
	if r == nil || len(r.Blocks) == 0 {
		t.Fatal("demo project has no blocks")
	}
	before := len(r.Blocks)
	target := r.Blocks[0]
	a.selectedBlockID = target.ID
	a.selectedBlockIDs = map[string]bool{target.ID: true}
	a.mobileContextOpen = true
	tt.Frame()

	const delLabel = "长按操作：删除所选代码块"
	rect, ok := tt.Find(delLabel)
	if !ok {
		t.Fatalf("long-press action sheet missing %q", delLabel)
	}
	if rect.X < -0.5 || rect.Y < -0.5 || rect.X+rect.W > 390.5 || rect.Y+rect.H > 844.5 {
		t.Fatalf("delete action overflows 390x844 viewport: %+v", rect)
	}
	if err := tt.Click(delLabel); err != nil {
		t.Fatalf("click delete action: %v", err)
	}
	tt.Frame()

	if len(r.Blocks) != before-1 {
		t.Fatalf("block count after delete = %d, want %d", len(r.Blocks), before-1)
	}
	if r.BlockByID(target.ID) != nil {
		t.Fatalf("selected block %q should be deleted", target.ID)
	}
	if a.mobileContextOpen {
		t.Fatal("action sheet should close after deleting")
	}
}

// TestMobileContextDialogCancelAndEmptySelection verifies cancel closes the
// sheet without modifying the project, and empty selection offers select-all.
func TestMobileContextDialogCancelAndEmptySelection(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	r := a.currentRoutine()
	before := len(r.Blocks)
	a.clearSelection()
	a.mobileContextOpen = true
	tt.Frame()

	if _, ok := tt.Find("长按操作：全选当前画布代码块"); !ok {
		t.Fatal("empty selection should offer select-all in the action sheet")
	}
	if err := tt.Click("长按操作：取消"); err != nil {
		t.Fatalf("click cancel action: %v", err)
	}
	tt.Frame()
	if a.mobileContextOpen {
		t.Fatal("cancel should close the action sheet")
	}
	if len(r.Blocks) != before {
		t.Fatalf("cancel must not change blocks: %d vs %d", len(r.Blocks), before)
	}
}
