//go:build !js

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gapV4WantCount = 10049

// TestGapPartsV4AssetAndCounts guards the fourth real-device catalog batch
// (N_EXPANSION_V4): 10,309 new real models from the 2026-12-28 JLCPCB/LCSC
// catalog, each carrying a real datasheet link, parameter snapshot and an
// explicit triage status (no_sdk_required or blocked_unported with its exact
// blocked reason). No driver or SDK name is fabricated for blocked rows.
func TestGapPartsV4AssetAndCounts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_parts_v4.json"))
	if err != nil {
		t.Fatalf("read assets/lazy/gap_parts_v4.json: %v", err)
	}
	var parts []PartSpec
	if err := json.Unmarshal(raw, &parts); err != nil {
		t.Fatalf("parse gap_parts_v4.json: %v", err)
	}
	if len(parts) != gapV4WantCount {
		t.Fatalf("gap_parts_v4.json rows = %d, want %d", len(parts), gapV4WantCount)
	}
	if err := ValidateGapPartsV4(parts); err != nil {
		t.Fatalf("ValidateGapPartsV4: %v", err)
	}
	domain, status := map[string]int{}, map[string]int{}
	for _, p := range parts {
		domain[p.Domain]++
		status[p.DriverStatus]++
	}
	if domain["芯片"] != 98 || domain["元器件"] != 9951 {
		t.Fatalf("gap_parts_v4 domain split = %v, want 芯片 98 + 元器件 9951", domain)
	}
	if status["blocked_unported"] != 3 || status["no_sdk_required"] != 10046 {
		t.Fatalf("gap_parts_v4 status split = %v, want blocked_unported 3 + no_sdk_required 10046", status)
	}

	// The embedded TSV copy must decode to the same number of rows and expose
	// the triage columns as well.
	tsvParts := parseGapPartsV4TSV(gapPartsV4TSV)
	if len(tsvParts) != gapV4WantCount {
		t.Fatalf("parseGapPartsV4TSV rows = %d, want %d", len(tsvParts), gapV4WantCount)
	}
	if tsvParts[0].Name != parts[0].Name || tsvParts[0].DriverStatus != parts[0].DriverStatus {
		t.Fatalf("v4 TSV/JSON first row mismatch: %q/%q vs %q/%q",
			tsvParts[0].Name, tsvParts[0].DriverStatus, parts[0].Name, parts[0].DriverStatus)
	}
}

// TestGapPartsV4Spots checks representative blocked and no-SDK rows.
func TestGapPartsV4Spots(t *testing.T) {
	for _, p := range parseGapPartsV4TSV(gapPartsV4TSV) {
		switch p.Name {
		case "BQ27Z746YAHR":
			if p.Domain != "芯片" || !p.NeedsSDK || p.DriverStatus != "blocked_unported" {
				t.Errorf("BQ27Z746YAHR triage = domain=%q needsSdk=%t status=%q", p.Domain, p.NeedsSDK, p.DriverStatus)
			}
			if !strings.Contains(p.BlockedReason, "专用驱动未移植") ||
				!strings.Contains(p.BlockedReason, "BQ27Z746YAHR") ||
				!strings.Contains(p.BlockedReason, "原厂官方《") ||
				!strings.Contains(p.BlockedReason, "SDK") {
				t.Errorf("BQ27Z746YAHR blockedReason lacks exact missing-material details: %q", p.BlockedReason)
			}
			if p.Datasheet == "" {
				t.Errorf("BQ27Z746YAHR missing datasheet link")
			}
		case "HRC0603J201 ENTN":
			if p.Domain != "元器件" || p.NeedsSDK || p.DriverStatus != "no_sdk_required" {
				t.Errorf("HRC0603J201 ENTN triage = domain=%q needsSdk=%t status=%q", p.Domain, p.NeedsSDK, p.DriverStatus)
			}
			if p.BlockedReason != "" {
				t.Errorf("HRC0603J201 ENTN no_sdk row must not carry blockedReason: %q", p.BlockedReason)
			}
			if !strings.Contains(p.OfficialSDK, "不需要 SDK") {
				t.Errorf("HRC0603J201 ENTN officialSdk = %q, want 不需要 SDK", p.OfficialSDK)
			}
		}
	}
}

// TestGapPartsV4LoadQuery exercises the browser-style JSON install path and
// the query helpers.
func TestGapPartsV4LoadQuery(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_parts_v4.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyGapPartsV4JSON(raw); err != nil {
		t.Fatalf("ApplyGapPartsV4JSON: %v", err)
	}
	if err := ApplyGapPartsV4JSON([]byte(`[{"name":"BAD"}]`)); err == nil {
		t.Fatal("ApplyGapPartsV4JSON accepted an incomplete row")
	}
	if n := len(GapPartsV4Catalog()); n != gapV4WantCount {
		t.Fatalf("GapPartsV4Catalog len = %d, want %d", n, gapV4WantCount)
	}
	if p := GapPartsV4ByName("BQ27Z746YAHR"); p == nil || p.DriverStatus != "blocked_unported" {
		t.Fatalf("GapPartsV4ByName(BQ27Z746YAHR) = %+v", p)
	}
	if GapPartsV4ByName("no-such-model-v4-xyz") != nil {
		t.Fatal("GapPartsV4ByName returned a row for an unknown model")
	}
	if got := GapPartsV4Search("resistor", "元器件", ""); len(got) == 0 && len(GapPartsV4Categories()) == 0 {
		t.Fatal("GapPartsV4 query helpers returned no rows/categories")
	}
	if byDom := GapPartsV4CountByDomain(); byDom["芯片"] != 98 || byDom["元器件"] != 9951 {
		t.Fatalf("GapPartsV4CountByDomain = %v", byDom)
	}
	if bySt := GapPartsV4CountByDriverStatus(); bySt["blocked_unported"] != 3 || bySt["no_sdk_required"] != 10046 {
		t.Fatalf("GapPartsV4CountByDriverStatus = %v", bySt)
	}
}
