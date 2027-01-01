package main

import (
	"strings"
	"testing"
)

// TestGapBatch2DeliveryCounts locks the second 10,000-row catalog batch to the
// real generated assets: 9,000 parts (2,996 chips + 6,004 components), 500
// sensor models across four ADC/GPIO families, and 500 hardware modules.
func TestGapBatch2DeliveryCounts(t *testing.T) {
	parts := parseGapPartsTSV(gapPartsV2TSV)
	if len(parts) != 9000 {
		t.Fatalf("gap_parts_v2 rows = %d, want 9000", len(parts))
	}
	chips, comps, names, lcsc := 0, 0, map[string]bool{}, map[string]bool{}
	for _, p := range parts {
		switch p.Domain {
		case "芯片":
			chips++
		case "元器件":
			comps++
		default:
			t.Fatalf("part %q has unexpected domain %q", p.Name, p.Domain)
		}
		if names[p.Name] {
			t.Fatalf("duplicate name in gap_parts_v2: %q", p.Name)
		}
		names[p.Name] = true
		if p.LCSC != "" {
			if lcsc[p.LCSC] {
				t.Fatalf("duplicate LCSC in gap_parts_v2: %q", p.LCSC)
			}
			lcsc[p.LCSC] = true
		}
		if strings.TrimSpace(p.Interface) == "" || strings.TrimSpace(p.KeyParams) == "" {
			t.Fatalf("part %q has empty interface/keyParams", p.Name)
		}
	}
	if chips != 2996 || comps != 6004 {
		t.Fatalf("domain split = %d chips + %d components, want 2996 + 6004", chips, comps)
	}

	if len(gapBatch2SensorFamilies) != 4 {
		t.Fatalf("batch2 sensor families = %d, want 4", len(gapBatch2SensorFamilies))
	}
	models, seen := 0, map[string]bool{}
	for _, c := range gapBatch2SensorFamilies {
		if !c.CanRead {
			t.Errorf("sensor family %s CanRead=false", c.ID)
		}
		if c.DefaultBus == "" || c.DefaultPin == "" {
			t.Errorf("sensor family %s missing default bus/pin", c.ID)
		}
		for _, m := range strings.Split(c.Models, " / ") {
			m = strings.TrimSpace(m)
			if m == "" || seen[m] {
				continue
			}
			seen[m] = true
			models++
		}
	}
	if models != 500 {
		t.Fatalf("batch2 unique sensor models = %d, want 500", models)
	}

	if len(gapBatch2ModuleEntries) != 500 {
		t.Fatalf("batch2 modules = %d, want 500", len(gapBatch2ModuleEntries))
	}
	if got := ListParts(); len(got) != 16500 {
		t.Fatalf("ListParts() = %d, want 16500 (7500 v1 + 9000 v2)", len(got))
	}
}