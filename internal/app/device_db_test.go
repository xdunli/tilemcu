//go:build !js

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExternalDeviceDBValidAndMapped(t *testing.T) {
	db := loadDeviceDB()
	if len(db.Entries) < 39 {
		t.Fatalf("external device DB unexpectedly small: %d entries", len(db.Entries))
	}
	if problems := ValidateDeviceDB(db); len(problems) > 0 {
		t.Fatalf("device DB validation failed: %v", problems)
	}
	curated := map[string]bool{}
	for _, c := range ListChips() {
		curated[strings.ToLower(strings.TrimSpace(c.Name))] = true
	}
	for _, rec := range db.Entries {
		status := ChipSupportStatus(rec.Name)
		if status != DeviceStatusPorted && status != DeviceStatusVerified {
			t.Errorf("%s: expected ported/verified, got %s", rec.Name, status)
		}
		chip := ChipByName(rec.Name)
		if chip == nil {
			t.Errorf("%s: not resolvable through ChipByName", rec.Name)
			continue
		}
		if !curated[strings.ToLower(strings.TrimSpace(rec.Name))] {
			t.Errorf("%s: missing from ListChips()", rec.Name)
		}
		if chip.SupportStatus != rec.Status {
			t.Errorf("%s: ChipSpec.SupportStatus=%q, want %q", rec.Name, chip.SupportStatus, rec.Status)
		}
	}
	// A catalog-only model must stay selection_only, and unknown ones unsupported.
	if s := ChipSupportStatus("MIMXRT1052CVJ5B"); s != DeviceStatusPorted {
		t.Errorf("imported MIMXRT1052CVJ5B status = %s", s)
	}
	if s := ChipSupportStatus("STM32F103C8T6"); s != DeviceStatusPorted {
		t.Errorf("curated STM32F103C8T6 status = %s", s)
	}
	if s := ChipSupportStatus("THIS_MODEL_DOES_NOT_EXIST_XYZ"); s != DeviceStatusUnsupported {
		t.Errorf("unknown model status = %s", s)
	}
}

func TestExternalDeviceDBTargetFamiliesCoverage(t *testing.T) {
	summary := BuildDeviceCoverageSummary()
	if summary.CatalogModels < 10000 {
		t.Fatalf("catalog models = %d, want >= 10000", summary.CatalogModels)
	}
	if summary.CuratedModels < 39 {
		t.Fatalf("curated models = %d, want >= 39", summary.CuratedModels)
	}
	if summary.StatusCounts[DeviceStatusSelectionOnly] <= 0 {
		t.Fatalf("selection_only count = %d, want > 0", summary.StatusCounts[DeviceStatusSelectionOnly])
	}
	if len(summary.TargetFamilies) < 20 {
		t.Fatalf("target family buckets = %d, want >= 20", len(summary.TargetFamilies))
	}
	for _, f := range summary.TargetFamilies {
		if f.Total == 0 {
			t.Errorf("target family %s has 0 catalog models", f.Label)
		}
		if f.Curated == 0 {
			t.Errorf("target family %s has 0 curated/ported models", f.Label)
		}
		if f.Statuses[DeviceStatusPorted]+f.Statuses[DeviceStatusVerified] == 0 {
			t.Errorf("target family %s has no ported/verified models", f.Label)
		}
	}
}

func TestExternalDeviceDBAllEntriesGenerateRealProject(t *testing.T) {
	ResetSDKPackCache()
	for _, rec := range loadDeviceDB().Entries {
		chip := ChipByName(rec.Name)
		if chip == nil {
			t.Fatalf("%s: ChipByName returned nil", rec.Name)
		}
		if pack, _, _, ok := ResolveSDKPackForChip(chip); !ok || pack == nil {
			t.Errorf("%s (%s): no SDK pack resolved", rec.Name, chip.Core)
		}
		p := NewProject("device_db_"+strings.ToLower(rec.Name), rec.Name)
		gp := GenerateProjectForTarget(p)
		if !gp.RealSDK || gp.SDKID == "" {
			t.Errorf("%s: expected real SDK export, sdk=%q warnings=%v", rec.Name, gp.SDKID, gp.Warnings)
		}
		if len(gp.Files) == 0 {
			t.Errorf("%s: export produced no files", rec.Name)
		}
	}
}

func TestExternalDeviceDBImportersAndMerge(t *testing.T) {
	pdsc := `<?xml version="1.0" encoding="UTF-8"?>
<package>
  <vendor>TestVendor</vendor><name>TestPack</name><url>https://example.com/test.pack</url>
  <devices>
    <family Dname="TESTFAM" Dcore="Cortex-M4">
      <device Dname="TESTMCU100" Dcore="Cortex-M4" Dvendor="TestVendor:1">
        <memory name="IROM1" size="256K" />
        <memory name="IRAM1" size="64K" />
      </device>
    </family>
  </devices>
</package>`
	recs, err := ParseCMSISPackPDSC([]byte(pdsc))
	if err != nil {
		t.Fatalf("ParseCMSISPackPDSC: %v", err)
	}
	if len(recs) != 1 || recs[0].Name != "TESTMCU100" || recs[0].Status != DeviceStatusSelectionOnly {
		t.Fatalf("unexpected PDSC parse: %+v", recs)
	}
	if recs[0].Core != "ARM Cortex-M4" || recs[0].FlashKB != 256 || recs[0].RAMKB != 64 {
		t.Errorf("PDSC fields not parsed: %+v", recs[0])
	}

	boards := "uno.name=Arduino Uno\nuno.build.mcu=atmega328p\nuno.build.f_cpu=16000000L\nuno.upload.maximum_size=32256\n"
	arecs := ParseArduinoBoardsTxt([]byte(boards))
	if len(arecs) != 1 || arecs[0].Name != "ATMEGA328P" || arecs[0].Core != "8-bit AVR" || arecs[0].Status != DeviceStatusSelectionOnly {
		t.Fatalf("unexpected Arduino boards parse: %+v", arecs)
	}

	csvData := "MPN,Manufacturer,LCSC Part #,Footprint\nNE555DR,TI,C12345,SOIC-8\n"
	lrecs, err := ParseLCSCBOMCSV([]byte(csvData))
	if err != nil {
		t.Fatalf("ParseLCSCBOMCSV: %v", err)
	}
	if len(lrecs) != 1 || lrecs[0].Name != "NE555DR" || lrecs[0].Status != DeviceStatusSelectionOnly {
		t.Fatalf("unexpected LCSC parse: %+v", lrecs)
	}

	base := DeviceDBFile{SchemaVersion: 1, Entries: []DeviceRecord{{
		Name: "TESTMCU100", Kind: "mcu", Vendor: "TestVendor", Core: "ARM Cortex-M4",
		Pins: []string{"PA0"}, Status: DeviceStatusPorted, Note: "ported",
	}}}
	merged := MergeDeviceDB(base, recs)
	if len(merged.Entries) != 1 || merged.Entries[0].Status != DeviceStatusPorted {
		t.Fatalf("merge should not downgrade ported record: %+v", merged.Entries)
	}
	if problems := ValidateDeviceDB(merged); len(problems) > 0 {
		t.Fatalf("merged DB validation failed: %v", problems)
	}
	raw, err := MarshalDeviceDBJSON(merged)
	if err != nil {
		t.Fatalf("MarshalDeviceDBJSON: %v", err)
	}
	parsed, err := ParseDeviceDBJSON(raw)
	if err != nil || len(parsed.Entries) != 1 {
		t.Fatalf("ParseDeviceDBJSON: %v entries=%d", err, len(parsed.Entries))
	}
}

func TestDeviceCoverageReportWritesHTMLAndJSON(t *testing.T) {
	dir := t.TempDir()
	summary, err := WriteDeviceCoverageReport(dir)
	if err != nil {
		t.Fatalf("WriteDeviceCoverageReport: %v", err)
	}
	htmlRaw, err := os.ReadFile(filepath.Join(dir, "device-coverage.html"))
	if err != nil {
		t.Fatalf("read html: %v", err)
	}
	if !strings.Contains(string(htmlRaw), "TileMCU 器件覆盖率看板") || !strings.Contains(string(htmlRaw), "selection_only") {
		t.Fatalf("HTML dashboard missing expected content")
	}
	jsonRaw, err := os.ReadFile(filepath.Join(dir, "device-coverage.json"))
	if err != nil {
		t.Fatalf("read json: %v", err)
	}
	var decoded DeviceCoverageSummary
	if err := json.Unmarshal(jsonRaw, &decoded); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if decoded.CatalogModels != summary.CatalogModels || decoded.CuratedModels < 39 {
		t.Fatalf("json summary mismatch: %+v", decoded)
	}
}

func TestCLIDeviceCoverageAndImport(t *testing.T) {
	dir := t.TempDir()
	var out, errOut strings.Builder
	if code := runCLIWithIO([]string{"device-coverage", "-out", dir, "-json"}, &out, &errOut); code != 0 {
		t.Fatalf("device-coverage exit=%d stderr=%s", code, errOut.String())
	}
	var summary DeviceCoverageSummary
	if err := json.Unmarshal([]byte(out.String()), &summary); err != nil {
		t.Fatalf("coverage JSON output invalid: %v\n%s", err, out.String())
	}
	if summary.CatalogModels < 10000 {
		t.Fatalf("CLI coverage catalog=%d", summary.CatalogModels)
	}

	inFile := filepath.Join(dir, "boards.txt")
	if err := os.WriteFile(inFile, []byte("uno.name=Arduino Uno\nuno.build.mcu=atmega328p\nuno.build.f_cpu=16000000L\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dbFile := filepath.Join(dir, "device_db.json")
	out.Reset()
	errOut.Reset()
	code := runCLIWithIO([]string{"device-import", "-type", "arduino-boards", "-file", inFile, "-out", dbFile, "-json"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("device-import exit=%d stderr=%s", code, errOut.String())
	}
	var db DeviceDBFile
	if err := json.Unmarshal([]byte(out.String()), &db); err != nil {
		t.Fatalf("import JSON invalid: %v", err)
	}
	if len(db.Entries) != 1 || db.Entries[0].Name != "ATMEGA328P" || db.Entries[0].Status != DeviceStatusSelectionOnly {
		t.Fatalf("unexpected imported DB: %+v", db.Entries)
	}
}
