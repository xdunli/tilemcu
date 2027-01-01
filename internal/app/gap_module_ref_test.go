package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGapModuleRefCoverage asserts the structured reference fields (official SDK,
// official URL, usage note, driver dir) landed on the 1000 gap-catalog modules.
func TestGapModuleRefCoverage(t *testing.T) {
	mods := gapModules()
	if len(mods) != 1000 {
		t.Fatalf("gap modules = %d, want 1000", len(mods))
	}
	sdk, url, usage, drv := 0, 0, 0, 0
	noSDK, noURL, noUsage, noDrv := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	for _, m := range mods {
		if strings.TrimSpace(m.OfficialSDK) != "" {
			sdk++
		} else {
			noSDK[m.Category]++
		}
		if strings.TrimSpace(m.OfficialURL) != "" {
			url++
		} else {
			noURL[m.Category]++
		}
		if strings.TrimSpace(m.UsageNote) != "" {
			usage++
		} else {
			noUsage[m.Category]++
		}
		if strings.TrimSpace(m.DriverDir) != "" {
			drv++
		} else {
			noDrv[m.Category]++
		}
	}
	t.Logf("gap module refs: OfficialSDK=%d/1000 OfficialURL=%d/1000 UsageNote=%d/1000 DriverDir=%d/1000", sdk, url, usage, drv)
	if sdk < 500 {
		t.Errorf("OfficialSDK coverage %d/1000 < 500; uncovered by category: %v", sdk, noSDK)
	}
	// OfficialURL floor: the verified CSV has only 22 模组 rows with links, so 1000
	// modules legitimately top out around 400-500; never pad with invented URLs.
	if url < 400 {
		t.Errorf("OfficialURL coverage %d/1000 < 400; uncovered by category: %v", url, noURL)
	}
	if usage != 1000 {
		t.Errorf("UsageNote coverage %d/1000, want 1000; uncovered by category: %v", usage, noUsage)
	}
	if drv != 1000 {
		t.Errorf("DriverDir coverage %d/1000, want 1000; uncovered by category: %v", drv, noDrv)
	}
}

// TestGapModuleRefDriverMapping asserts every DriverDir points at a writer
// function that actually exists in the source tree, and that dispatch matches
// ModuleDriverHeader's rules for the representative profiles.
func TestGapModuleRefDriverMapping(t *testing.T) {
	type fileFunc struct{ file, fn string }
	known := map[string]fileFunc{
		"module_drivers.go writeDisabledModuleDriver":         {"module_drivers.go", "func WriteDisabledModuleDriver("},
		"module_drivers_t4_wired.go writeT4WiredDriver":       {"module_drivers_t4_wired.go", "func writeT4WiredDriver("},
		"module_drivers.go writeGenericSPIDriver":             {"module_drivers.go", "func writeGenericSPIDriver("},
		"module_drivers.go writeSX126xDriver":                 {"module_drivers.go", "func writeSX126xDriver("},
		"module_drivers.go writeSX127xDriver":                 {"module_drivers.go", "func writeSX127xDriver("},
		"module_driver_sx128x.go writeSX128xDriver":           {"module_driver_sx128x.go", "func writeSX128xDriver("},
		"module_driver_lr1121.go writeLR1121Driver":           {"module_driver_lr1121.go", "func writeLR1121Driver("},
		"module_driver_lr2021.go writeLR2021Driver":           {"module_driver_lr2021.go", "func writeLR2021Driver("},
		"module_drivers_uart.go writeUARTModuleDriver":        {"module_drivers_uart.go", "func writeUARTModuleDriver("},
		"module_drivers_uart.go writeGNSSDriver":              {"module_drivers_uart.go", "func writeGNSSDriver("},
		"module_drivers_zigbee.go writeZigbeeDriver":          {"module_drivers_zigbee.go", "func writeZigbeeDriver("},
		"module_drivers_sub1g_wired.go writePAN302xDriver":    {"module_drivers_sub1g_wired.go", "func writePAN302xDriver("},
		"module_drivers_sub1g_wired.go writeNRF24SPIDriver":   {"module_drivers_sub1g_wired.go", "func writeNRF24SPIDriver("},
		"module_drivers_sub1g_wired.go writeSi446xDriver":     {"module_drivers_sub1g_wired.go", "func writeSi446xDriver("},
		"module_drivers_sub1g_wired.go writeRFM69Driver":      {"module_drivers_sub1g_wired.go", "func writeRFM69Driver("},
		"module_drivers_sub1g_wired.go writeCMT2300Driver":    {"module_drivers_sub1g_wired.go", "func writeCMT2300Driver("},
		"module_drivers_sub1g_wired.go writeCC2500Driver":     {"module_drivers_sub1g_wired.go", "func writeCC2500Driver("},
		"module_drivers_sub1g_wired.go writeCC1101Driver":     {"module_drivers_sub1g_wired.go", "func writeCC1101Driver("},
		"module_drivers_sub1g_wired.go writeMCP2515Driver":    {"module_drivers_sub1g_wired.go", "func writeMCP2515Driver("},
		"module_drivers_sub1g_wired.go writeW5x00Driver":      {"module_drivers_sub1g_wired.go", "func writeW5x00Driver("},
		"module_drivers_sub1g_wired.go writeRS485Driver":      {"module_drivers_sub1g_wired.go", "func writeRS485Driver("},
		"module_drivers_sub1g_wired.go writeRTKGNSSDriver":    {"module_drivers_sub1g_wired.go", "func writeRTKGNSSDriver("},
		"module_drivers_sub1g_real.go writePAN302xRealDriver": {"module_drivers_sub1g_real.go", "func writePAN302xRealDriver("},
		"module_drivers_sub1g_real.go writeCMT2300RealDriver": {"module_drivers_sub1g_real.go", "func writeCMT2300RealDriver("},
		"module_drivers_sub1g_real.go writeSi446xRealDriver":  {"module_drivers_sub1g_real.go", "func writeSi446xRealDriver("},
	}
	for _, m := range gapModules() {
		drv := m.DriverDir
		if i := strings.Index(drv, "（"); i > 0 {
			drv = drv[:i]
		}
		k, ok := known[drv]
		if !ok {
			t.Errorf("module %q has unknown DriverDir %q", m.Name, m.DriverDir)
			continue
		}
		src, err := readSourceFile(k.file)
		if err != nil {
			t.Fatalf("read %s: %v", k.file, err)
		}
		if !strings.Contains(src, k.fn) {
			t.Errorf("DriverDir %q for %q: %q not found in %s", m.DriverDir, m.Name, k.fn, k.file)
		}
	}
	// Dispatch spot checks straight from ModuleDriverHeader's switch order.
	expect := map[string]string{
		"PAN3029ZTR4-GC":  "module_drivers_sub1g_real.go writePAN302xRealDriver",
		"E22-900M22S":     "module_drivers.go writeSX126xDriver",
		"A7682E":          "module_drivers_uart.go writeUARTModuleDriver",
		"B0505S-1WR3":     "module_drivers.go writeDisabledModuleDriver",
		"WIZ850io":        "module_drivers_sub1g_wired.go writeW5x00Driver",
		"DL-RFM69HC-915M": "module_drivers_sub1g_wired.go writeRFM69Driver",
	}
	for name, want := range expect {
		m := ModuleByName(name)
		if m == nil {
			t.Fatalf("module %q missing", name)
		}
		if m.DriverDir != want {
			t.Errorf("module %q DriverDir = %q, want %q", name, m.DriverDir, want)
		}
	}
}

// readSourceFile is a tiny helper so the test can assert the DriverDir writer
// function really exists in the named file.
func readSourceFile(name string) (string, error) {
	// Driver writers moved into internal/drivers during the package split;
	// tests run with the repository root as cwd, so search the package dirs
	// before falling back to the historical root-relative path.
	var lastErr error
	for _, dir := range []string{"internal/app", "internal/drivers", "internal/codegen", ""} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			return string(b), nil
		}
		lastErr = err
	}
	return "", lastErr
}

// TestGapModuleRefSpotChecks covers representative models.
func TestGapModuleRefSpotChecks(t *testing.T) {
	// 1) Wi-Fi gap: any ESP32-C3 wifi module.
	var esp *ModuleSpec
	for i := range gapPartsModules {
		m := &gapPartsModules[i]
		if m.Category == "wifi" && strings.EqualFold(m.Chip, "ESP32-C3") {
			esp = m
			break
		}
	}
	if esp == nil {
		t.Fatal("no wifi ESP32-C3 gap module")
	}
	if !strings.Contains(esp.UsageNote, "AT+CWMODE") || !strings.Contains(esp.UsageNote, "CWJAP") {
		t.Errorf("%s UsageNote missing AT+CWMODE/CWJAP: %q", esp.Name, esp.UsageNote)
	}
	if !strings.Contains(strings.ToLower(esp.OfficialURL), "espressif") {
		t.Errorf("%s OfficialURL missing espressif: %q", esp.Name, esp.OfficialURL)
	}
	t.Logf("ESP32-C3 spot: %s | SDK=%q | URL=%q | Driver=%q", esp.Name, esp.OfficialSDK, esp.OfficialURL, esp.DriverDir)

	// 2) PAN3029ZTR4-GC
	pan := ModuleByName("PAN3029ZTR4-GC")
	if pan == nil {
		t.Fatal("PAN3029ZTR4-GC missing")
	}
	if !strings.Contains(pan.OfficialSDK, "Panchip") && !strings.Contains(pan.OfficialSDK, "PAN3029") {
		t.Errorf("PAN3029ZTR4-GC OfficialSDK = %q, want Panchip/PAN3029", pan.OfficialSDK)
	}
	if !strings.Contains(strings.ToLower(pan.OfficialURL), "panchip") {
		t.Errorf("PAN3029ZTR4-GC OfficialURL = %q, want panchip", pan.OfficialURL)
	}
	t.Logf("PAN3029ZTR4-GC spot: SDK=%q | URL=%q | Usage=%q", pan.OfficialSDK, pan.OfficialURL, pan.UsageNote)

	// 3) A7682E -> SIMCom
	sim := ModuleByName("A7682E")
	if sim == nil {
		t.Fatal("A7682E missing")
	}
	if !strings.Contains(sim.OfficialSDK, "SIMCom") && !strings.Contains(strings.ToLower(sim.OfficialURL), "simcom") {
		t.Errorf("A7682E SIMCom info missing: SDK=%q URL=%q", sim.OfficialSDK, sim.OfficialURL)
	}
	t.Logf("A7682E spot: SDK=%q | URL=%q | Usage=%q", sim.OfficialSDK, sim.OfficialURL, sim.UsageNote)

	// 4) E22-900M22S -> Semtech/EBYTE
	e22 := ModuleByName("E22-900M22S")
	if e22 == nil {
		t.Fatal("E22-900M22S missing")
	}
	// CSV cell is "sx126x_driver；EBYTE 下载中心": sx126x_driver is Semtech's
	// official Lora-net repo, so accept either Semtech / sx126x_driver or EBYTE.
	sdkLower := strings.ToLower(e22.OfficialSDK)
	if !strings.Contains(sdkLower, "semtech") && !strings.Contains(sdkLower, "sx126x_driver") && !strings.Contains(e22.OfficialSDK, "EBYTE") {
		t.Errorf("E22-900M22S OfficialSDK = %q, want Semtech/sx126x_driver or EBYTE", e22.OfficialSDK)
	}
	if !strings.Contains(strings.ToLower(e22.OfficialURL), "semtech") && !strings.Contains(strings.ToLower(e22.OfficialURL), "lora-net") {
		t.Errorf("E22-900M22S OfficialURL = %q, want Semtech", e22.OfficialURL)
	}
	t.Logf("E22-900M22S spot: SDK=%q | URL=%q | Usage=%q", e22.OfficialSDK, e22.OfficialURL, e22.UsageNote)

	// 5) B0505S-1WR3 (Profile=none) -> board-level, no SDK
	b := ModuleByName("B0505S-1WR3")
	if b == nil {
		t.Fatal("B0505S-1WR3 missing")
	}
	if b.Profile != "none" {
		t.Fatalf("B0505S-1WR3 Profile = %q, want none", b.Profile)
	}
	if !strings.Contains(b.UsageNote, "不需要 SDK") || !strings.Contains(b.UsageNote, "板级") {
		t.Errorf("B0505S-1WR3 UsageNote = %q, want 不需要 SDK/板级类", b.UsageNote)
	}
	t.Logf("B0505S-1WR3 spot: SDK=%q | Usage=%q | Driver=%q", b.OfficialSDK, b.UsageNote, b.DriverDir)
}

// TestGapModuleRefCLIJSON asserts module <name> --json and the text detail carry
// the new fields end to end.
func TestGapModuleRefCLIJSON(t *testing.T) {
	var out, errb bytes.Buffer
	code := cliRunModule([]string{"PAN3029ZTR4-GC", "--json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("cliRunModule --json exit %d: %s", code, errb.String())
	}
	var view map[string]interface{}
	if err := json.Unmarshal(out.Bytes(), &view); err != nil {
		t.Fatalf("parse module JSON: %v\n%s", err, out.String())
	}
	for _, key := range []string{"officialSdk", "officialUrl", "usageNote", "driverDir", "protocol"} {
		if s, _ := view[key].(string); strings.TrimSpace(s) == "" {
			t.Errorf("module --json missing/non-empty field %q\n%s", key, out.String())
		}
	}
	if s, _ := view["officialSdk"].(string); !strings.Contains(s, "PAN3029") {
		t.Errorf("officialSdk = %q, want PAN3029 SDK", s)
	}
	if s, _ := view["officialUrl"].(string); !strings.Contains(strings.ToLower(s), "panchip") {
		t.Errorf("officialUrl = %q, want panchip URL", s)
	}

	out.Reset()
	errb.Reset()
	code = cliRunModule([]string{"PAN3029ZTR4-GC"}, &out, &errb)
	if code != 0 {
		t.Fatalf("cliRunModule text exit %d: %s", code, errb.String())
	}
	for _, want := range []string{"官方SDK/资料：", "官方链接：", "调用要点：", "驱动：", "协议："} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("module text detail missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errb.Reset()
	code = cliRunModules([]string{"espressif", "--json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("cliRunModules --json exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "officialSdk") || !strings.Contains(out.String(), "officialUrl") {
		t.Errorf("modules search JSON missing new fields:\n%s", out.String())
	}
}

// TestGapModuleRefCoreCatalogAsset asserts the regenerated core_catalog.json
// carries the new fields for the 1000 gap modules.
func TestGapModuleRefCoreCatalogAsset(t *testing.T) {
	raw, err := readSourceFile("assets/lazy/core_catalog.json")
	if err != nil {
		t.Fatalf("read core_catalog.json: %v", err)
	}
	var payload coreCatalogPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("parse core_catalog.json: %v", err)
	}
	gapSDK, gapURL, gapUsage, gapDrv := 0, 0, 0, 0
	for _, m := range payload.Modules {
		if !strings.Contains(m.Summary, "缺口目录模组：") {
			continue
		}
		if m.OfficialSDK != "" {
			gapSDK++
		}
		if m.OfficialURL != "" {
			gapURL++
		}
		if m.UsageNote != "" {
			gapUsage++
		}
		if m.DriverDir != "" {
			gapDrv++
		}
	}
	if gapUsage < 1000 || gapDrv < 1000 || gapSDK < 600 || gapURL < 400 {
		t.Errorf("core_catalog.json gap module refs: SDK=%d URL=%d Usage=%d Driver=%d (asset not refreshed?)", gapSDK, gapURL, gapUsage, gapDrv)
	}
	t.Logf("core_catalog.json gap module refs: SDK=%d URL=%d Usage=%d Driver=%d", gapSDK, gapURL, gapUsage, gapDrv)
}
