package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSearchIndexASCIIFoldAndLines(t *testing.T) {
	if pos, ok := searchIndex("GPIOA PIN PA5 引脚", "pa5", false); !ok || pos != 10 {
		t.Fatalf("expected zero-allocation ASCII fold to find pa5 at 10, got %d %v", pos, ok)
	}
	if _, ok := searchIndex("GPIOA PIN PA5 引脚", "uart", false); ok {
		t.Fatal("unexpected match for uart")
	}
	if pos, ok := searchIndex("OLED 显示内容", "显示", false); !ok || pos == 0 {
		t.Fatalf("expected unicode case-insensitive search to work, got %d %v", pos, ok)
	}

	hits := []SearchHit{}
	truncated := false
	searchLines("first NEEDLE\r\nsecond\r\nthird needle\n", "needle", false, "source", "a.c", &hits, &truncated)
	if len(hits) != 2 || hits[0].Line != 1 || hits[1].Line != 3 {
		t.Fatalf("CRLF line scanning wrong: %+v", hits)
	}
	if strings.TrimSpace(hits[0].Preview) != "first NEEDLE" {
		t.Fatalf("unexpected preview: %q", hits[0].Preview)
	}
}

func TestSearchPaginationLoadsInBatches(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	p := NewDemoProject()
	var b strings.Builder
	for i := 0; i < 95; i++ {
		fmt.Fprintf(&b, "// needle match line %d\n", i+1)
	}
	p.BusinessCode = b.String()
	a.proj = p
	a.searchQuery = "needle"
	a.refreshProjectSearch()
	if len(a.searchHits) != 95 {
		t.Fatalf("expected 95 hits, got %d", len(a.searchHits))
	}
	if a.searchShown != searchPageSize {
		t.Fatalf("initial page should be %d rows, got %d", searchPageSize, a.searchShown)
	}
	a.loadMoreSearchHits()
	if a.searchShown != searchPageSize*2 {
		t.Fatalf("second page should be %d rows, got %d", searchPageSize*2, a.searchShown)
	}
	a.loadMoreSearchHits()
	a.loadMoreSearchHits()
	if a.searchShown != len(a.searchHits) {
		t.Fatalf("should stop at total hits, got shown=%d total=%d", a.searchShown, len(a.searchHits))
	}

	if searchShouldPreloadMore(0, 2000) {
		t.Fatal("top of list should not preload next batch")
	}
	if !searchShouldPreloadMore(1700, 2000) {
		t.Fatal("near bottom should preload next batch")
	}
	if searchShouldPreloadMore(0, 0) {
		t.Fatal("unmeasured list should not preload")
	}
}

func TestSearchDialogPreloadsNextPageNearBottom(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	p := NewDemoProject()
	var b strings.Builder
	for i := 0; i < 95; i++ {
		fmt.Fprintf(&b, "// needle match line %d\n", i+1)
	}
	p.BusinessCode = b.String()
	a.proj = p
	a.searchQuery = "needle"
	a.refreshProjectSearch()
	a.searchOpen = true
	tt := ui.NewTester(a.view, 1440, 900)
	if a.searchShown != searchPageSize {
		t.Fatalf("dialog should render only the first page initially, shown=%d", a.searchShown)
	}
	if a.searchScroll.MaxY <= 0 {
		t.Fatalf("search result scroll container should be scrollable, MaxY=%v", a.searchScroll.MaxY)
	}
	// Simulate the user having scrolled near the bottom; the next frame should
	// append the next batch before building rows.
	a.searchScroll.Y = a.searchScroll.MaxY
	tt.Frame()
	if a.searchShown != searchPageSize*2 {
		t.Fatalf("near-bottom scroll should preload one more batch, got %d", a.searchShown)
	}
}
