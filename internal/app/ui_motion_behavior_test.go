package app

import (
	"crypto/sha256"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHomeSectionSwitchWithMotionPane(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.showHome()
	tt := ui.NewTester(a.view, 1440, 900)

	if err := tt.Click("导航：本地工程"); err != nil {
		t.Fatalf("click local section: %v", err)
	}
	if a.home.section != homeSectionLocal {
		t.Fatalf("section = %q, want local", a.home.section)
	}
	// The keyed motion pane is still mounted after transition settles.
	if homeSectionMotionKey(a.home.section, false) != "home-section-desktop-local" {
		t.Fatalf("unexpected desktop motion key: %q", homeSectionMotionKey(a.home.section, false))
	}
	if err := tt.Click("导航：最近工程"); err != nil {
		t.Fatalf("click recent section: %v", err)
	}
	if a.home.section != homeSectionRecent {
		t.Fatalf("section = %q, want recent", a.home.section)
	}
	if homeSectionMotionKey(a.home.section, true) != "home-section-compact-recent" {
		t.Fatalf("unexpected compact motion key: %q", homeSectionMotionKey(a.home.section, true))
	}
}

func TestHomeHoverDoesNotQueueRepaintAnimation(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.showHome()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	r, ok := tt.Find("新建工程")
	if !ok {
		t.Fatal("new project button not found")
	}
	// Moving across a button must change its hover look in the next build
	// without leaving a color/pose animation running: animated hovers force a
	// full-scene repaint on every pointer move and make dense toolbars lag.
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("hovering a plain button should not leave repaint frames pending")
	}
	before := sha256.Sum256(tt.Image().Pix)
	tt.Advance(160 * time.Millisecond)
	after := sha256.Sum256(tt.Image().Pix)
	if before != after {
		t.Fatal("hover should settle instantly instead of animating a color tail")
	}
}

func TestSelectedCountsAvoidSetAllocation(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	a.selectedBlockID = "legacy"
	if got := a.selectedBlockCount(); got != 1 {
		t.Fatalf("legacy primary selectedBlockCount = %d, want 1", got)
	}
	a.selectedBlockIDs = map[string]bool{"b1": true, "b2": true, "off": false, "": true}
	if got := a.selectedBlockCount(); got != 2 {
		t.Fatalf("multi selectedBlockCount = %d, want 2", got)
	}
	a.selectedBlockIDs = nil
	a.selectedEdgeID = "e1"
	if got := a.selectedEdgeCount(); got != 1 {
		t.Fatalf("legacy primary selectedEdgeCount = %d, want 1", got)
	}
	a.selectedEdgeIDs = map[string]bool{"e1": true, "e2": true}
	if got := a.selectedEdgeCount(); got != 2 {
		t.Fatalf("multi selectedEdgeCount = %d, want 2", got)
	}
}

func TestMinimapSampleStride(t *testing.T) {
	if got := minimapSampleStride(80, minimapMaxBlockRects); got != 1 {
		t.Fatalf("small routine should draw every block, stride=%d", got)
	}
	if got := minimapSampleStride(3000, minimapMaxBlockRects); got <= 1 {
		t.Fatalf("large routine should be sampled, stride=%d", got)
	}
	if got := minimapSampleStride(3000, minimapMaxBlockRects); got > 3000/minimapMaxBlockRects+2 {
		t.Fatalf("stride too coarse for large routine: %d", got)
	}
}
