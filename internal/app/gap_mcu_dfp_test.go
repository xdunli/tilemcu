//go:build !js

package app

import (
	"strings"
	"testing"
)

// TestMCUOrderableDFPResolution verifies that orderable MCU part numbers with
// tape/reel/package suffixes resolve to a real vendor DFP (not the synthetic
// zz-catalog CMSIS catalog) and preserve the user's original part number.
func TestMCUOrderableDFPResolution(t *testing.T) {
	cases := []struct{ name, pack, target, core string }{
		{"PY32F002BF15U6TR", "puya-py32f0xx-dfp", "PY32F002Bx5", "Cortex-M0"},
		{"PY32F003F18P6TR", "puya-py32f0xx-dfp", "PY32F003x8", "Cortex-M0"},
		{"GD32F103RBT6", "gigadevice-gd32f10x-dfp", "GD32F103RB", "Cortex-M3"},
		{"NRF52840-QIAA-R", "nordic-nrf-devicefamilypack", "nRF52840_xxAA", "Cortex-M4"},
	}
	for _, tc := range cases {
		c := lookupChip(tc.name)
		if c == nil {
			t.Fatalf("lookupChip(%q) = nil", tc.name)
		}
		if c.Name != tc.name {
			t.Errorf("lookupChip(%q).Name = %q, want original orderable name preserved", tc.name, c.Name)
		}
		if !strings.Contains(strings.ToUpper(c.Core), "CORTEX-M") {
			t.Errorf("%s core = %q, want ARM Cortex-M core from DFP metadata", tc.name, c.Core)
		}
		if c.FlashKB <= 0 || c.RAMKB <= 0 {
			t.Errorf("%s flash/ram = %d/%d KB, want positive values from DFP", tc.name, c.FlashKB, c.RAMKB)
		}
		h, ok := lookupDFPTarget(tc.name)
		if !ok || h == nil || h.pack == nil {
			t.Fatalf("lookupDFPTarget(%q) not found", tc.name)
		}
		if h.pack.ID != tc.pack || h.key != tc.target {
			t.Errorf("%s DFP hit = %s/%s, want %s/%s", tc.name, h.pack.ID, h.key, tc.pack, tc.target)
		}
		if strings.HasPrefix(h.pack.ID, "zz-catalog-") {
			t.Errorf("%s resolved to virtual catalog pack %s, want real vendor DFP", tc.name, h.pack.ID)
		}
		pack, target, tgt, ok := ResolveSDKPackForChip(c)
		if !ok || pack == nil || strings.HasPrefix(pack.ID, "zz-catalog-") {
			t.Errorf("ResolveSDKPackForChip(%q) failed or virtual pack: ok=%v pack=%v", tc.name, ok, pack)
		} else if pack.ID != tc.pack {
			t.Errorf("ResolveSDKPackForChip(%q) pack = %s, want %s (target=%s/%s)", tc.name, pack.ID, tc.pack, target, tgt.Device)
		}
		p := NewProject("dfp_lookup_"+tc.name, tc.name)
		gp := GenerateProjectForTarget(p)
		if gp == nil || len(gp.Files) == 0 {
			t.Errorf("GenerateProjectForTarget(%q) returned no files", tc.name)
		}
	}
}
