//go:build !js

package app

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func chipDfpReadCSV(t *testing.T, path string) []map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(rows) < 2 {
		t.Fatalf("%s: missing rows", path)
	}
	header := rows[0]
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}
	out := make([]map[string]string, 0, len(rows)-1)
	for _, rec := range rows[1:] {
		m := make(map[string]string, len(header))
		for i, h := range header {
			if i < len(rec) {
				m[strings.TrimSpace(h)] = strings.TrimSpace(rec[i])
			}
		}
		out = append(out, m)
	}
	return out
}

func chipDfpSplitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func chipDfpSameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var chipDfpClockNoteRe = regexp.MustCompile(`·\s*(\d+)\s*MHz\s*·`)

// TestChipDFPMCUCatalogIntegration verifies that every provenance row from the
// local real DFP manifests is present in the built-in chip catalog, carries only
// DFP-derivable metadata, resolves through lookupDFPTarget to the intended real
// vendor DFP pack, and passes the real header/startup files through codegen.
func TestChipDFPMCUCatalogIntegration(t *testing.T) {
	ResetSDKPackCache()
	defer ResetSDKPackCache()
	LoadSDKPacks()
	prov := chipDfpReadCSV(t, filepath.Join("assets", "chips-dfp-mcu-provenance.csv"))
	if len(prov) < 1000 {
		t.Fatalf("provenance only has %d integrated models, want >= 1000", len(prov))
	}
	// 1063 source rows contain 34 duplicate target names across overlapping
	// Toshiba override packs + 1 generic CMSIS template device (ARMCM0P).
	if len(prov) != 1028 {
		t.Fatalf("provenance integrated models = %d, want 1028 unique real MCUs", len(prov))
	}
	catalogMu.Lock()
	_, armcmInCatalog := catalogByName["armcm0p"]
	catalogMu.Unlock()
	_, armcmCurated := chipByName["armcm0p"]
	if armcmInCatalog || armcmCurated {
		t.Fatalf("ARMCM0P is a generic CMSIS template device, must not be catalogued as an MCU")
	}

	sources := chipDfpReadCSV(t, filepath.Join("assets", "chips-dfp-mcu-sources.csv"))
	if len(sources) != 76 {
		t.Fatalf("source evidence rows = %d, want 76 packs", len(sources))
	}
	for _, s := range sources {
		if !strings.HasPrefix(s["source_url"], "http") {
			t.Errorf("%s: missing official source URL", s["pack"])
		}
		if s["http_status"] != "200" && s["http_status"] != "206" {
			t.Errorf("%s: source URL %s returned HTTP %s", s["pack"], s["source_url"], s["http_status"])
		}
		if s["access_date"] != "2026-12-28" {
			t.Errorf("%s: access_date = %q", s["pack"], s["access_date"])
		}
	}

	seen := map[string]bool{}
	for _, row := range prov {
		name := row["model"]
		if seen[strings.ToLower(name)] {
			t.Fatalf("duplicate model in provenance: %s", name)
		}
		seen[strings.ToLower(name)] = true

		chip := ChipByName(name)
		if chip == nil {
			t.Errorf("ChipByName(%q) = nil", name)
			continue
		}
		if chip.Vendor != row["vendor"] {
			t.Errorf("%s vendor = %q, want %q", name, chip.Vendor, row["vendor"])
		}
		if !strings.EqualFold(chip.Core, row["core"]) {
			t.Errorf("%s core = %q, want %q", name, chip.Core, row["core"])
		}
		if chip.Family != row["family_label"] {
			t.Errorf("%s family label = %q, want %q", name, chip.Family, row["family_label"])
		}
		wantFlash, _ := strconv.Atoi(row["flash_kb"])
		wantRAM, _ := strconv.Atoi(row["ram_kb"])
		if chip.FlashKB != wantFlash || chip.RAMKB != wantRAM {
			t.Errorf("%s flash/ram = %d/%d, want %d/%d", name, chip.FlashKB, chip.RAMKB, wantFlash, wantRAM)
		}
		if m := chipDfpClockNoteRe.FindStringSubmatch(chip.Note); len(m) != 2 || m[1] != row["clock_mhz"] {
			t.Errorf("%s clock in note = %v, want %s MHz (note=%q)", name, m, row["clock_mhz"], chip.Note)
		}
		if !chipDfpSameStrings(chip.UART, chipDfpSplitList(row["uarts"])) {
			t.Errorf("%s UART = %v, want %v", name, chip.UART, row["uarts"])
		}
		if !chipDfpSameStrings(chip.I2C, chipDfpSplitList(row["i2cs"])) {
			t.Errorf("%s I2C = %v, want %v", name, chip.I2C, row["i2cs"])
		}
		if !chipDfpSameStrings(chip.SPI, chipDfpSplitList(row["spis"])) {
			t.Errorf("%s SPI = %v, want %v", name, chip.SPI, row["spis"])
		}
		if !chipDfpSameStrings(chip.Timers, chipDfpSplitList(row["timers"])) {
			t.Errorf("%s Timers = %v, want %v", name, chip.Timers, row["timers"])
		}
		if !chipDfpSameStrings(chip.ADC, chipDfpSplitList(row["adcs"])) {
			t.Errorf("%s ADC = %v, want %v", name, chip.ADC, row["adcs"])
		}
		if chip.HasPWM != (row["pwm"] == "1") || chip.HasEXTI != (row["exti"] == "1") {
			t.Errorf("%s flags pwm/exti = %v/%v, want %s/%s", name, chip.HasPWM, chip.HasEXTI, row["pwm"], row["exti"])
		}
		// If pin metadata is absent in the DFP, catalogPins must not fabricate
		// generic PA0.. placeholders for these entries.
		if len(chip.Pins) != 0 {
			t.Errorf("%s has %d catalog pins, want 0 (pin names not present in DFP manifest/PDSC)", name, len(chip.Pins))
		}
		pack, _, tgt, ok := ResolveSDKPackForChip(chip)
		if !ok || pack == nil {
			t.Errorf("%s does not resolve to a DFP pack", name)
			continue
		}
		if strings.HasPrefix(pack.ID, "zz-catalog-") || pack.ID == cmsisGeneratedPackID || sdkPackUsesSynthesizedSupport(pack) {
			t.Errorf("%s resolved to synthetic pack %s, want real vendor DFP", name, pack.ID)
		}
		if pack.ID != row["pack"] {
			t.Errorf("%s resolved pack = %s, want %s", name, pack.ID, row["pack"])
		}
		if tgt.Header != row["header"] || tgt.GCCStartup != row["gcc_startup"] || tgt.ARMStartup != row["arm_startup"] {
			t.Errorf("%s target metadata mismatch: %+v vs provenance header=%q gcc=%q arm=%q", name, tgt, row["header"], row["gcc_startup"], row["arm_startup"])
		}
		for _, rel := range []string{tgt.Header, tgt.ARMStartup, tgt.GCCStartup} {
			if rel == "" {
				t.Errorf("%s has empty DFP file field", name)
				continue
			}
			if _, err := os.Stat(filepath.Join("sdks", pack.ID, filepath.FromSlash(rel))); err != nil {
				t.Errorf("%s DFP file missing: sdks/%s/%s (%v)", name, pack.ID, rel, err)
			}
		}
	}
}

// TestChipDFPMCURealDFPCodegenRepresentative builds a real DFP project for one
// representative model per vendor and checks that the generated SDK tree uses
// the actual vendor header/startup bytes from sdks/<pack>/ instead of synthetic
// fallbacks.
func TestChipDFPMCURealDFPCodegenRepresentative(t *testing.T) {
	ResetSDKPackCache()
	defer ResetSDKPackCache()
	LoadSDKPacks()
	reps := map[string]string{
		"Ambiq":                  "AP330MPA-CBR",
		"Analog Devices":         "ADuCM320",
		"CMSemicon":              "CMS32F030",
		"Fudan Microelectronics": "FT32F103VE",
		"Geehy":                  "APM32F103RC",
		"GigaDevice":             "GD32F101T4",
		"Holtek":                 "HT32F49163_32QFN",
		"Infineon":               "XMC1100-T016x0008",
		"KungFu":                 "MG32F103C9T6",
		"MindMotion":             "MM32L051PF",
		"Nordic Semiconductor":   "nRF52832_xxAB",
		"Puya Semiconductor":     "PY32F002Ax5",
		"Silicon Labs":           "EFM32GG12B110F1024GM64",
		"SinoWealth":             "SH30F9871",
		"Toshiba":                "TMPM344F10XBG",
	}
	prov := chipDfpReadCSV(t, filepath.Join("assets", "chips-dfp-mcu-provenance.csv"))
	byModel := map[string]map[string]string{}
	for _, r := range prov {
		byModel[r["model"]] = r
	}
	if len(reps) != 15 {
		t.Fatalf("representative vendor map has %d vendors", len(reps))
	}
	for vendor, model := range reps {
		row, ok := byModel[model]
		if !ok {
			t.Errorf("%s representative %q missing from provenance", vendor, model)
			continue
		}
		p := NewProject("dfp_repr_"+strings.ToLower(strings.ReplaceAll(model, "-", "_")), model)
		p.Settings.TargetPlatform = "makefile"
		gp := GenerateProjectForTarget(p)
		if gp == nil || !gp.RealSDK {
			t.Errorf("%s/%s: GenerateProjectForTarget not RealSDK", vendor, model)
			continue
		}
		if gp.SDKID != row["pack"] {
			t.Errorf("%s/%s: SDKID = %q, want %q", vendor, model, gp.SDKID, row["pack"])
			continue
		}
		headerDisk, err := os.ReadFile(filepath.Join("sdks", row["pack"], filepath.FromSlash(row["header"])))
		if err != nil {
			t.Fatalf("read header %s: %v", row["header"], err)
		}
		headerGen := generatedFileContent(gp, "SDK/"+row["pack"]+"/"+row["header"])
		if headerGen == "" {
			t.Errorf("%s/%s: generated project missing SDK device header %s", vendor, model, row["header"])
		} else if headerGen != string(headerDisk) {
			t.Errorf("%s/%s: generated header differs from vendor DFP header %s", vendor, model, row["header"])
		}
		vendorHdr := generatedFileContent(gp, "Core/Inc/bsp_vendor.h")
		if !strings.Contains(vendorHdr, `#include "`+filepath.Base(row["header"])+`"`) {
			t.Errorf("%s/%s: bsp_vendor.h does not include vendor header %s", vendor, model, filepath.Base(row["header"]))
		}
		startupDisk, err := os.ReadFile(filepath.Join("sdks", row["pack"], filepath.FromSlash(row["gcc_startup"])))
		if err != nil {
			t.Fatalf("read startup %s: %v", row["gcc_startup"], err)
		}
		startupGen := generatedFileContent(gp, "Core/Startup/gcc/"+filepath.Base(row["gcc_startup"]))
		if startupGen == "" {
			t.Errorf("%s/%s: generated project missing real GCC startup %s", vendor, model, row["gcc_startup"])
		} else if !strings.HasPrefix(startupGen, string(startupDisk)) {
			t.Errorf("%s/%s: generated GCC startup is not the real DFP startup file", vendor, model)
		}
		if generatedFileContent(gp, "Core/Startup/gcc/startup_generic.s") != "" {
			t.Errorf("%s/%s: synthetic generic startup emitted for a real DFP target", vendor, model)
		}
	}
}

// TestChipDFPMCUGuessingBoundary enforces the "do not guess fields" rule: when
// the DFP/manifest lacks a clock or peripheral instance, the catalog entry must
// stay empty and the provenance/blocked CSVs must record the precise reason.
func TestChipDFPMCUGuessingBoundary(t *testing.T) {
	ResetSDKPackCache()
	defer ResetSDKPackCache()
	LoadSDKPacks()
	prov := chipDfpReadCSV(t, filepath.Join("assets", "chips-dfp-mcu-provenance.csv"))
	byModel := map[string]map[string]string{}
	for _, r := range prov {
		byModel[r["model"]] = r
	}
	// Two SinoWealth targets have no PDSC <processor Dclock>; clock must stay 0.
	for _, name := range []string{"SH32F9861", "SH32F9B00"} {
		row, ok := byModel[name]
		if !ok {
			t.Fatalf("%s missing from provenance", name)
		}
		if row["clock_mhz"] != "0" || !strings.Contains(row["blocked_fields"], "clock_mhz") {
			t.Errorf("%s clock=%q blocked=%q, want 0 with clock_mhz blocked", name, row["clock_mhz"], row["blocked_fields"])
		}
		chip := ChipByName(name)
		if chip == nil || !strings.Contains(chip.Note, "· 0 MHz ·") {
			t.Errorf("%s should expose 0 MHz (unknown) in note, got %+v", name, chip)
		}
		if len(chip.Pins) != 0 {
			t.Errorf("%s pins must stay empty (no pin names in DFP)", name)
		}
		if !chipDfpSameStrings(chip.UART, chipDfpSplitList(row["uarts"])) {
			t.Errorf("%s UART = %v, want provenance %q", name, chip.UART, row["uarts"])
		}
	}
	// Vendor headers without machine-mappable peripheral macros must stay blank.
	for _, name := range []string{"MG32F103C9T6", "XMC1100-T016x0008"} {
		row := byModel[name]
		if row == nil {
			t.Fatalf("%s missing from provenance", name)
		}
		if !strings.Contains(row["blocked_fields"], "uarts") || !strings.Contains(row["blocked_fields"], "timers") {
			t.Errorf("%s blocked_fields = %q, want periph fields blocked", name, row["blocked_fields"])
		}
		chip := ChipByName(name)
		if chip == nil {
			t.Fatalf("ChipByName(%q) = nil", name)
		}
		if len(chip.UART) != 0 || len(chip.I2C) != 0 || len(chip.SPI) != 0 || len(chip.Timers) != 0 {
			t.Errorf("%s UART/I2C/SPI/Timers should be empty (not derivable), got %+v", name, chip)
		}
		if !chipDfpSameStrings(chip.ADC, chipDfpSplitList(row["adcs"])) {
			t.Errorf("%s ADC = %v, want provenance %q", name, chip.ADC, row["adcs"])
		}
		if len(chip.Pins) != 0 {
			t.Errorf("%s pins should be empty (not fabricated)", name)
		}
	}
	// Every new entry leaves pins empty and records that boundary explicitly.
	for _, row := range prov {
		if !strings.Contains(row["blocked_fields"], "pins") {
			t.Errorf("%s: provenance should record pins as blocked (no pin names in DFP)", row["model"])
		}
	}
	// Manifest data repairs verified by the catalog test.
	LoadSDKPacks()
	if h, ok := lookupDFPTarget("nRF52832_xxAB"); !ok || !strings.Contains(h.value.GCCStartup, "nrf52") {
		t.Errorf("nRF52832_xxAB startup = %+v, want nRF52 startup (manifest repaired)", h)
	}
	if raw, err := os.ReadFile(filepath.Join("sdks", "megawin-cm3-dfp", "manifest.json")); err == nil {
		var doc struct {
			Targets map[string]struct {
				Header string `json:"header"`
			} `json:"targets"`
		}
		if err := json.Unmarshal(raw, &doc); err == nil {
			if hdr := doc.Targets["MG32F103C9T6"].Header; !strings.HasSuffix(hdr, "mg32f10x.h") {
				t.Errorf("megawin-cm3 manifest header = %q, want mg32f10x.h", hdr)
			}
		}
	}
	// Blocked CSV must contain precise reasons (no vague "no official data" text).
	blocked := chipDfpReadCSV(t, filepath.Join("assets", "chips-dfp-mcu-blocked.csv"))
	if len(blocked) == 0 {
		t.Fatal("blocked CSV is empty")
	}
	compileBlocked := 0
	for _, b := range blocked {
		if strings.TrimSpace(b["exact_reason"]) == "" {
			t.Errorf("blocked row for %s has empty reason", b["model"])
		}
		if strings.Contains(b["exact_reason"], "官方没资料") {
			t.Errorf("blocked row for %s uses vague reason", b["model"])
		}
		if b["blocked_type"] == "compile_blocked" {
			compileBlocked++
		}
	}
	if compileBlocked == 0 {
		t.Fatal("expected explicit compile_blocked rows for vendor DFP GCC limitations")
	}
}

// TestChipDFPMCUBuildSamplesRecorded checks the recorded per-vendor
// compose+build sampling evidence (all 15 vendors, 0 error / 0 warning).
func TestChipDFPMCUBuildSamplesRecorded(t *testing.T) {
	rows := chipDfpReadCSV(t, filepath.Join("assets", "chips-dfp-mcu-build-samples.csv"))
	vendors := map[string]bool{}
	for _, r := range rows {
		vendors[r["vendor"]] = true
		if r["compiler"] != "arm-none-eabi-gcc" {
			t.Errorf("%s: compiler = %q", r["sample_model"], r["compiler"])
		}
		if r["build_ok"] != "true" || r["errors"] != "0" || r["warnings"] != "0" {
			t.Errorf("%s: build sample not 0/0: %+v", r["sample_model"], r)
		}
		if r["status"] != "编译验证通过、待上板" {
			t.Errorf("%s: status = %q", r["sample_model"], r["status"])
		}
		if r["compose_result"] != "ok" {
			t.Errorf("%s: compose_result = %q", r["sample_model"], r["compose_result"])
		}
	}
	if len(vendors) != 15 {
		t.Errorf("build samples cover %d vendors, want 15", len(vendors))
	}
}
