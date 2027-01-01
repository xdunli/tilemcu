package app

import (
	"strings"
	"testing"
)

// TestGapBatch2DeliveryCounts locks the second 10,000-row catalog batch to the
// real generated assets: 9,000 parts (2,996 chips + 6,004 components), 500
// sensor models across five ADC/GPIO families (four original families plus the
// linear-Hall ADC family split out of the GPIO hall-switch family), and 500
// hardware modules.
func TestGapBatch2DeliveryCounts(t *testing.T) {
	parts := parseGapPartsTSV(gapPartsV2TSV)
	if len(parts) != 9000 {
		t.Fatalf("gap_parts_v2 rows = %d, want 9000", len(parts))
	}
	chips, comps, names, lcsc := 0, 0, map[string]bool{}, map[string]bool{}
	status := map[string]int{}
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
		if strings.TrimSpace(p.Vendor) == "" || strings.TrimSpace(p.Vendor) == "-" {
			t.Fatalf("part %q has empty vendor", p.Name)
		}
		if strings.TrimSpace(p.DriverDir) == "" {
			t.Fatalf("part %q has empty driverDir", p.Name)
		}
		status[p.DriverStatus]++
		if p.DriverStatus == "blocked_unported" {
			if p.BlockedReason == "" {
				t.Fatalf("blocked part %q has empty blockedReason", p.Name)
			}
			if !p.NeedsSDK {
				t.Fatalf("blocked part %q must have NeedsSDK=true", p.Name)
			}
		}
		if p.DriverStatus == "no_sdk_required" && p.NeedsSDK {
			t.Fatalf("no_sdk part %q must have NeedsSDK=false", p.Name)
		}
	}
	if chips != 2996 || comps != 6004 {
		t.Fatalf("domain split = %d chips + %d components, want 2996 + 6004", chips, comps)
	}
	// 6,004 passive/discrete + 2,927 active non-programmable + 471 no-SDK
	// hardware modules (handled below) leave 8,878 no_sdk_required parts;
	// 63 originally blocked programmable chips + 51 serial-interface parts
	// reclassified during the 2026-12-28 verification = 114 blocked;
	// 6 RTC + 2 MAX7219 are wired through the T7 runtime.
	if status["no_sdk_required"] != 8878 || status["blocked_unported"] != 114 || status["runtime_supported"] != 8 {
		t.Fatalf("batch2 part status = %v, want no_sdk=8878 blocked=114 runtime=8", status)
	}

	if len(gapBatch2SensorFamilies) != 5 {
		t.Fatalf("batch2 sensor families = %d, want 5", len(gapBatch2SensorFamilies))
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
	if !seen["DRV5053OAQDBZRQ1"] {
		t.Fatal("linear Hall DRV5053OAQDBZRQ1 missing from batch2 ADC family")
	}
	var hall, hallAnalog *ComponentSpec
	for i := range gapBatch2SensorFamilies {
		switch gapBatch2SensorFamilies[i].ID {
		case "gap2_s_hall":
			hall = &gapBatch2SensorFamilies[i]
		case "gap2_s_hall_analog":
			hallAnalog = &gapBatch2SensorFamilies[i]
		}
	}
	if hall == nil || hallAnalog == nil {
		t.Fatal("missing gap2_s_hall or gap2_s_hall_analog family")
	}
	if strings.Contains(hall.Models, "DRV5053OAQDBZRQ1") {
		t.Fatal("analog linear Hall DRV5053OAQDBZRQ1 must not stay in GPIO hall-switch family")
	}
	if !strings.Contains(hallAnalog.Models, "DRV5053OAQDBZRQ1") || hallAnalog.DefaultBus != "ADC1" {
		t.Fatalf("linear Hall family = %q bus=%q, want DRV5053OAQDBZRQ1 on ADC1", hallAnalog.Models, hallAnalog.DefaultBus)
	}

	if len(gapBatch2ModuleEntries) != 500 {
		t.Fatalf("batch2 modules = %d, want 500", len(gapBatch2ModuleEntries))
	}
	// Every batch2 module is Profile=none (no communication/register driver).
	// Blocked display modules carry their controller IC and stay Profile=none.
	blockedDisplay, powerModules, encoders := 0, 0, 0
	for _, m := range gapBatch2ModuleEntries {
		if m.Profile != "none" {
			t.Errorf("batch2 module %q Profile=%q, want none", m.Name, m.Profile)
		}
		if strings.Contains(m.DriverDir, "未移植") {
			blockedDisplay++
			if m.Chip == "" || strings.Contains(m.Chip, "未公开") || strings.Contains(m.Chip, "待核对") {
				t.Errorf("blocked display module %q lacks concrete controller IC: %q", m.Name, m.Chip)
			}
			if m.Interface == "" || strings.Contains(m.Interface, "待核对") {
				t.Errorf("blocked display module %q lacks concrete interface: %q", m.Name, m.Interface)
			}
		}
		if m.Category == "storage_power" {
			powerModules++
		}
		if m.Category == "industrial_exec" && m.Interface == "GPIO/AB 相" {
			encoders++
		}
	}
	if blockedDisplay != 29 {
		t.Fatalf("blocked display modules = %d, want 29", blockedDisplay)
	}
	if powerModules != 319 {
		t.Fatalf("storage_power modules = %d, want 319 (310 + 9 mislabeled PSUs fixed)", powerModules)
	}
	// Only the two unverifiable LCSC "Encoder" entries remain on GPIO/AB相.
	if encoders != 2 {
		t.Fatalf("remaining GPIO/AB相 encoder modules = %d, want 2", encoders)
	}

	// Batch-2 parts must all be present in ListParts(); other batches are in
	// flux in parallel sessions, so assert per-row presence rather than a
	// global total that depends on their counts.
	listed := map[string]PartSpec{}
	for _, lp := range ListParts() {
		listed[strings.ToLower(lp.Name)] = lp
	}
	missing := 0
	for _, p := range parts {
		lp, ok := listed[strings.ToLower(p.Name)]
		if !ok || lp.LCSC != p.LCSC || lp.DriverStatus != p.DriverStatus {
			missing++
		}
	}
	if missing > 0 {
		t.Fatalf("ListParts missing/mismatched batch2 parts = %d, want 0 (ListParts total %d)", missing, len(ListParts()))
	}
}
