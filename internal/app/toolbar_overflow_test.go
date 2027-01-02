package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSplitOverflowActions(t *testing.T) {
	mk := func(n int) []overflowAction {
		out := make([]overflowAction, n)
		for i := range out {
			out[i] = overflowAction{width: 100, label: "x"}
		}
		return out
	}
	actions := mk(3) // total cost = 3*(8+100) = 324
	if vis, over := splitOverflowActions(400, actions); vis != 3 || over {
		t.Fatalf("wide: got visible=%d overflow=%v, want 3/false", vis, over)
	}
	// 1 visible = (8+100) + more(8+68) = 184; 2 visible+more = 292 > 250.
	if vis, over := splitOverflowActions(250, actions); vis != 1 || !over {
		t.Fatalf("medium: got visible=%d overflow=%v, want 1/true", vis, over)
	}
	// Not even one action + More fits: visible=0 and More carries everything.
	if vis, over := splitOverflowActions(100, actions); vis != 0 || !over {
		t.Fatalf("narrow: got visible=%d overflow=%v, want 0/true", vis, over)
	}
	if vis, over := splitOverflowActions(100, nil); vis != 0 || over {
		t.Fatalf("empty: got visible=%d overflow=%v, want 0/false", vis, over)
	}
}

func TestToolbarShowsMoreMenuWhenNarrow(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModeSimple
	a.proj = NewDemoProject()

	// Simple mode folds secondary buttons into 更多 even on wide windows.
	wide := ui.NewTester(a.view, 1600, 900)
	if !wide.HasText("更多") {
		t.Fatal("simple mode should fold secondary toolbar buttons into 更多")
	}
	if _, ok := wide.Find("更多"); !ok {
		t.Fatal("wide window 更多 menu button is not accessible")
	}

	// Pro mode shows every toolbar button on a wide window.
	a.uiMode = uiModePro
	proWide := ui.NewTester(a.view, 1600, 900)
	if proWide.HasText("更多") {
		t.Fatal("pro mode wide window should show all toolbar buttons without a 更多 menu")
	}

	// Narrow simple mode still exposes folded buttons through 更多.
	a.uiMode = uiModeSimple
	narrow := ui.NewTester(a.view, 900, 800)
	if !narrow.HasText("更多") {
		t.Fatal("narrow window should fold overflowing toolbar buttons into 更多")
	}
	if _, ok := narrow.Find("更多"); !ok {
		t.Fatal("narrow window 更多 menu button is not accessible")
	}
	if err := narrow.Click("更多"); err != nil {
		t.Fatalf("clicking 更多 failed: %v", err)
	}
	labels := narrow.Menu()
	if len(labels) == 0 {
		t.Fatal("clicking 更多 did not open a dropdown menu with hidden buttons")
	}
	joined := strings.Join(labels, " | ")
	if !strings.Contains(joined, "引脚图") && !strings.Contains(joined, "设置") && !strings.Contains(joined, "编译固件") {
		t.Fatalf("更多 menu does not list hidden toolbar buttons: %s", joined)
	}
}

func TestZoomPercentIsNotListedInMoreMenu(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj = NewDemoProject()
	a.uiMode = uiModePro
	if r := a.currentRoutine(); r != nil && len(r.Blocks) > 0 {
		a.selectBlock(r.Blocks[0].ID)
	}
	tt := ui.NewTester(a.view, 1440, 900)
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("clicking center toolbar 更多 failed: %v", err)
	}
	labels := tt.Menu()
	if len(labels) == 0 {
		t.Fatal("center toolbar 更多 menu did not open")
	}
	joined := strings.Join(labels, " | ")
	if strings.Contains(joined, "当前缩放") || strings.Contains(joined, "100%") {
		t.Fatalf("zoom percentage should be hidden instead of listed in 更多: %s", joined)
	}
	if !strings.Contains(joined, "自动布局") {
		t.Fatalf("center toolbar 更多 menu missing hidden buttons: %s", joined)
	}
}
