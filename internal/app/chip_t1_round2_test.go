package app

import (
	"encoding/csv"
	"os"
	"strings"
	"testing"
)

// TestT1OrderCodeDFPResolution verifies that orderable MCU part numbers map
// only to concrete official DFP device targets with real header + startup files.
func TestT1OrderCodeDFPResolution(t *testing.T) {
	cases := []string{
		"GD32F103RBT6", "GD32F103VET6", "GD32F103VCT6", "GD32F103ZET6",
		"GD32F303VET6A", "APM32F103RCT6", "APM32F103TBU6", "APM32F103TBU7",
		"APM32E030K8U6", "APM32E030G8U6",
	}
	for _, name := range cases {
		c := ChipByName(name)
		if c == nil {
			t.Errorf("ChipByName(%q) = nil, want official DFP-backed spec", name)
			continue
		}
		h, ok := lookupDFPTarget(name)
		if !ok || h == nil || h.pack == nil {
			t.Errorf("lookupDFPTarget(%q) = %v, want concrete DFP hit", name, ok)
			continue
		}
		if h.pack.ID == "zz-catalog-stmicroelectronics" || len(h.pack.ID) >= 9 && h.pack.ID[:9] == "zz-catalog" {
			t.Errorf("%q resolved to synthetic catalog pack %q", name, h.pack.ID)
			continue
		}
		if h.value.Header == "" || h.value.ARMStartup == "" || h.value.GCCStartup == "" {
			t.Errorf("%q -> %s %s has incomplete DFP files (header=%q arm=%q gcc=%q)",
				name, h.pack.ID, h.key, h.value.Header, h.value.ARMStartup, h.value.GCCStartup)
		}
		if c.FlashKB <= 0 || c.RAMKB <= 0 {
			t.Errorf("%q -> spec has invalid memory flash=%d ram=%d", name, c.FlashKB, c.RAMKB)
		}
		t.Logf("%s -> %s (%s) core=%s flash=%dKB ram=%dKB", name, c.Name, h.pack.ID, c.Core, c.FlashKB, c.RAMKB)
	}
	// STM32 revision suffix (STM32L151C8T6A) must resolve to the same CubeMX
	// wildcard catalog row instead of a synthetic zz-catalog pack.
	if c := ChipByName("STM32L151C8T6A"); c == nil || c.Name != "STM32L151C8T6A" {
		t.Errorf("ChipByName(STM32L151C8T6A) = %+v, want catalog-backed spec", c)
	}
	// Guard against alias over-matching a different suffix family.
	if h, ok := lookupDFPTarget("GD32F103RB_Z99"); ok && h != nil && h.value.Header != "" {
		if h.key != "GD32F103RB" {
			t.Errorf("unexpected DFP key for invalid suffix: %s", h.key)
		}
	}
}

// TestT1GapCSVMCUResolution audits the 364 MCU rows of the 10,000-item gap CSV
// (optional: skipped when the catalog folder is not present beside this repo).
func TestT1GapCSVMCUResolution(t *testing.T) {
	f, err := os.Open(testDataPath("gap-catalog/TileMCU-真实器件缺口清单-10000.csv"))
	if err != nil {
		t.Skipf("gap CSV not available: %v", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil || len(recs) < 2 {
		t.Fatalf("read gap CSV: %v", err)
	}
	head := recs[0]
	idx := map[string]int{}
	for i, h := range head {
		idx[strings.TrimPrefix(strings.TrimSpace(h), "\ufeff")] = i
	}
	families := []string{"STM32", "HC32", "PY32", "APM32", "MSPM0", "CH5", "N32", "GD32", "CW32", "HK32", "AT32", "CH32"}
	total, resolved, resolvedExact, resolvedAlias := 0, 0, 0, 0
	var unresolved []string
	for _, rec := range recs[1:] {
		if idx["二级分类"] >= len(rec) || strings.TrimSpace(rec[idx["二级分类"]]) != "微控制器 MCU/MPU/SoC" {
			continue
		}
		name := strings.TrimSpace(rec[idx["缺口型号"]])
		upper := strings.ToUpper(name)
		target := false
		for _, p := range families {
			if strings.HasPrefix(upper, p) {
				target = true
				break
			}
		}
		if !target {
			continue
		}
		total++
		if ChipByName(name) != nil {
			resolved++
			if h, ok := lookupDFPTarget(name); ok && h != nil {
				if strings.EqualFold(h.key, name) {
					resolvedExact++
				} else {
					resolvedAlias++
				}
			}
		} else {
			unresolved = append(unresolved, name)
		}
	}
	if total != 166 {
		t.Fatalf("target-family MCU rows = %d, want 166", total)
	}
	if resolved < 113 {
		t.Fatalf("resolved MCU order codes = %d/166, want >= 113 after official DFP alias additions", resolved)
	}
	t.Logf("target-family MCU order codes resolved via ChipByName: %d/%d (exact DFP target=%d, official alias/revision=%d, remaining blocked=%d)",
		resolved, total, resolvedExact, resolvedAlias, total-resolved)
	if len(unresolved) > 0 {
		t.Logf("remaining unresolved: %s", strings.Join(unresolved, ", "))
	}
}
