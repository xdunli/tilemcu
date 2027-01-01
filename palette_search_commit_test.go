package main

import "testing"

func TestPaletteSearchOnlyCommitsOnAction(t *testing.T) {
	a := &App{paletteSearch: "Ra-01"}
	a.paletteSearchDraft = "ESP32"

	if a.paletteSearch != "Ra-01" {
		t.Fatalf("typing draft should not change committed query, got %q", a.paletteSearch)
	}

	a.applyPaletteSearch()
	if a.paletteSearch != "ESP32" || a.paletteSearchDraft != "ESP32" {
		t.Fatalf("applyPaletteSearch should commit trimmed draft, got query=%q draft=%q", a.paletteSearch, a.paletteSearchDraft)
	}

	a.paletteSearchDraft = "  DHT11  "
	a.applyPaletteSearch()
	if a.paletteSearch != "DHT11" || a.paletteSearchDraft != "DHT11" {
		t.Fatalf("applyPaletteSearch should trim whitespace, got query=%q draft=%q", a.paletteSearch, a.paletteSearchDraft)
	}

	a.paletteSearchDraft = "uncommitted"
	a.clearPaletteSearch()
	if a.paletteSearch != "" || a.paletteSearchDraft != "" {
		t.Fatalf("clearPaletteSearch should clear both query and draft, got query=%q draft=%q", a.paletteSearch, a.paletteSearchDraft)
	}
}
