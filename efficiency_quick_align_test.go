package main

import (
	"math"
	"strings"
	"testing"
)

func newArrangeTestApp(t *testing.T) (*App, *Routine, []*Block) {
	t.Helper()
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	p := NewProject("arrange-test", "STM32F103C8T6")
	r := p.Main()
	b1 := p.AddBlock(r, "flow.delay", 100, 40)
	b2 := p.AddBlock(r, "flow.delay", 300, 180)
	b3 := p.AddBlock(r, "flow.delay", 620, 90)
	if b1 == nil || b2 == nil || b3 == nil {
		t.Fatal("failed to add test blocks")
	}
	a := &App{
		proj:             p,
		curRoutineID:     r.ID,
		zoom:             1,
		paramBufs:        map[string]*string{},
		selectedBlockIDs: map[string]bool{b1.ID: true, b2.ID: true, b3.ID: true},
		selectedBlockID:  b3.ID,
		favoriteBlocks:   map[string]bool{},
	}
	return a, r, []*Block{b1, b2, b3}
}

func TestAlignSelectedBlocksEdgesAndCenters(t *testing.T) {
	a, _, blocks := newArrangeTestApp(t)
	if !a.alignSelectedBlocks("top") {
		t.Fatalf("top align should succeed: %s", a.status)
	}
	for _, b := range blocks {
		if b.Y != 40 {
			t.Fatalf("top aligned block Y=%v want 40", b.Y)
		}
	}
	a, _, blocks = newArrangeTestApp(t)
	if !a.alignSelectedBlocks("left") {
		t.Fatalf("left align should succeed: %s", a.status)
	}
	for _, b := range blocks {
		if b.X != 100 {
			t.Fatalf("left aligned block X=%v want 100", b.X)
		}
	}
	a, _, blocks = newArrangeTestApp(t)
	if !a.alignSelectedBlocks("right") {
		t.Fatalf("right align should succeed: %s", a.status)
	}
	// Rightmost original edge is b3.X + blockWidth = 620 + 212 = 832.
	for _, b := range blocks {
		if math.Abs(float64(b.X)-620) > 0.01 {
			t.Fatalf("right aligned block X=%v want 620", b.X)
		}
	}
	a, _, blocks = newArrangeTestApp(t)
	if !a.alignSelectedBlocks("hcenter") {
		t.Fatalf("hcenter align should succeed: %s", a.status)
	}
	// Bounding box center X = (100 + 832)/2 = 466, so each card X = 360.
	for _, b := range blocks {
		if math.Abs(float64(b.X)-360) > 0.01 {
			t.Fatalf("hcentered block X=%v want 360", b.X)
		}
	}
}

func TestDistributeSelectedBlocksEqualGaps(t *testing.T) {
	a, _, blocks := newArrangeTestApp(t)
	// Put the three blocks on one row with uneven gaps.
	blocks[0].X, blocks[0].Y = 100, 200
	blocks[1].X, blocks[1].Y = 380, 200
	blocks[2].X, blocks[2].Y = 900, 200
	if !a.distributeSelectedBlocks(true) {
		t.Fatalf("horizontal distribute should succeed: %s", a.status)
	}
	// Span = (900+212)-100 = 1012, total widths 636, gaps = 188.
	wantX := []float32{100, 500, 900}
	for i, b := range blocks {
		if math.Abs(float64(b.X)-float64(wantX[i])) > 0.01 {
			t.Fatalf("block %d X=%v want %v", i, b.X, wantX[i])
		}
	}
	a, _, blocks = newArrangeTestApp(t)
	blocks[0].Y, blocks[1].Y, blocks[2].Y = 20, 300, 520
	if !a.distributeSelectedBlocks(false) {
		t.Fatalf("vertical distribute should succeed: %s", a.status)
	}
	// Span = (520+96)-20 = 596, total heights 288, gaps = 154.
	wantY := []float32{20, 270, 520}
	for i, b := range blocks {
		if math.Abs(float64(b.Y)-float64(wantY[i])) > 0.01 {
			t.Fatalf("block %d Y=%v want %v", i, b.Y, wantY[i])
		}
	}
}

func TestQuickInsertSearchAndInsertAtPoint(t *testing.T) {
	a, r, _ := newArrangeTestApp(t)
	entries := a.quickInsertEntries("flow.delay")
	found := false
	for _, e := range entries {
		if e.Type == "flow.delay" {
			found = true
			before := len(r.Blocks)
			a.insertQuickEntry(e, true, 500, 300)
			if len(r.Blocks) != before+1 {
				t.Fatalf("quick insert added %d blocks, want 1", len(r.Blocks)-before)
			}
			last := r.Blocks[len(r.Blocks)-1]
			if last.Type != "flow.delay" {
				t.Fatalf("quick insert type=%q", last.Type)
			}
			// addPaletteBlock centers the card on the click point then snaps to
			// the 10px grid: 500 - 106 = 394 -> 390, 300 - 48 = 252 -> 250.
			if last.X != 390 || last.Y != 250 {
				t.Fatalf("quick insert at point got (%v,%v), want (390,250)", last.X, last.Y)
			}
			break
		}
	}
	if !found {
		t.Fatalf("quick insert search did not return flow.delay; got %d entries", len(entries))
	}
}

func TestPaletteFavoritesPersistAndReload(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := &App{favoriteBlocks: map[string]bool{}}
	a.togglePaletteFavorite("flow.delay", "", "延时")
	if !a.isPaletteFavorite("flow.delay", "") {
		t.Fatal("favorite should be marked on")
	}
	reloaded := loadFavoriteBlockKeys()
	if !reloaded[paletteFavoriteKey("flow.delay", "")] {
		t.Fatal("favorite should persist to preferences.json")
	}
	prefs := loadUIPreferences()
	if len(prefs.FavoriteBlocks) != 1 || prefs.FavoriteBlocks[0] != paletteFavoriteKey("flow.delay", "") {
		t.Fatalf("favorites were lost: %+v", prefs.FavoriteBlocks)
	}
	entries := a.favoritePaletteEntries()
	if len(entries) != 1 || entries[0].Type != "flow.delay" || strings.TrimSpace(entries[0].Label) == "" {
		t.Fatalf("unexpected favorite entries: %+v", entries)
	}
	a.togglePaletteFavorite("flow.delay", "", "延时")
	if len(loadFavoriteBlockKeys()) != 0 {
		t.Fatal("unfavorite should persist removal")
	}
}