//go:build !js

package app

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The current on-disk v3 snapshot has 12,060 rows: 2,841 chips + 8,401
// components (11,242 parts-domain rows) plus 436 modules + 252 sensors + 130
// MCUs (818 ledger rows). All 12,060 names and LCSCs are unique inside v3 and
// do not overlap v1/v2/v4 (0 duplicates).
const gapV3WantCount = 12060

func loadGapPartsV3JSONFile(t *testing.T) []PartSpec {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_parts_v3.json"))
	if err != nil {
		t.Fatalf("read assets/lazy/gap_parts_v3.json: %v", err)
	}
	out, err := parseGapPartsV3JSON(raw)
	if err != nil {
		t.Fatalf("parse gap_parts_v3.json: %v", err)
	}
	return out
}

func loadGapPartsV3TSVFile(t *testing.T) []PartSpec {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("assets", "parts-gap-v3.tsv"))
	if err != nil {
		t.Fatalf("read assets/parts-gap-v3.tsv: %v", err)
	}
	return parseGapPartsV3TSV(string(raw))
}

func gapV3Diff(a, b PartSpec) string {
	strs := [][3]string{
		{"name", a.Name, b.Name}, {"domain", a.Domain, b.Domain},
		{"category", a.Category, b.Category}, {"subcategory", a.Subcategory, b.Subcategory},
		{"vendor", a.Vendor, b.Vendor}, {"package", a.Package, b.Package},
		{"interface", a.Interface, b.Interface}, {"keyParams", a.KeyParams, b.KeyParams},
		{"lcsc", a.LCSC, b.LCSC}, {"priority", a.Priority, b.Priority},
		{"officialSdk", a.OfficialSDK, b.OfficialSDK}, {"officialUrl", a.OfficialURL, b.OfficialURL},
		{"datasheet", a.Datasheet, b.Datasheet}, {"driverDir", a.DriverDir, b.DriverDir},
		{"usageNote", a.UsageNote, b.UsageNote}, {"typeClass", a.TypeClass, b.TypeClass},
		{"driverStatus", a.DriverStatus, b.DriverStatus},
		// blockedReason: the current 19-column v3 TSV has no blockedReason
		// column while JSON carries per-model enrichment text on 153 blocked
		// rows; the TSV path synthesizes an explicit generic missing-SDK
		// statement instead, so free-form wording is intentionally excluded
		// from byte-level parity here (presence is asserted separately).
		{"officialDocStatus", a.OfficialDocStatus, b.OfficialDocStatus},
	}
	for _, s := range strs {
		if s[1] != s[2] {
			return fmt.Sprintf("%s differs: %q != %q", s[0], s[1], s[2])
		}
	}
	if a.PriceUSD != b.PriceUSD {
		return fmt.Sprintf("priceUSD differs: %v != %v", a.PriceUSD, b.PriceUSD)
	}
	if a.Stock != b.Stock {
		return fmt.Sprintf("stock differs: %d != %d", a.Stock, b.Stock)
	}
	if a.Preferred != b.Preferred {
		return fmt.Sprintf("preferred differs: %v != %v", a.Preferred, b.Preferred)
	}
	if a.NeedsSDK != b.NeedsSDK {
		return fmt.Sprintf("needsSdk differs: %v != %v", a.NeedsSDK, b.NeedsSDK)
	}
	return ""
}

// TestGapPartsV3JSONTSVParityZeroDiff locks the current v3 snapshot to one
// source of truth: assets/lazy/gap_parts_v3.json, assets/parts-gap-v3.tsv and
// the native embedded TSV must expose the same 12,060 rows and zero field
// diffs across the 19 base columns + normalized triage fields (typeClass /
// driverStatus / officialDocStatus). The JSON-only enrichment keys
// (type/status/official_doc_status/official_sdk/default_*/blocked_reason) are
// normalized identically by parseGapPartsV3JSON/normalizeGapPartsV3Row; the
// free-form blockedReason wording is JSON-only (see gapV3Diff).
func TestGapPartsV3JSONTSVParityZeroDiff(t *testing.T) {
	jparts := loadGapPartsV3JSONFile(t)
	tparts := loadGapPartsV3TSVFile(t)
	eparts := parseGapPartsV3TSV(gapPartsV3TSV)
	if len(jparts) != gapV3WantCount {
		t.Fatalf("gap_parts_v3.json rows = %d, want %d", len(jparts), gapV3WantCount)
	}
	if len(tparts) != len(jparts) {
		t.Fatalf("parts-gap-v3.tsv rows = %d, want %d", len(tparts), len(jparts))
	}
	if len(eparts) != len(jparts) {
		t.Fatalf("embedded parts-gap-v3.tsv rows = %d, want %d", len(eparts), len(jparts))
	}
	diffs := 0
	for i := range jparts {
		if d := gapV3Diff(jparts[i], tparts[i]); d != "" {
			if diffs < 10 {
				t.Errorf("row %d (%s) JSON vs TSV: %s", i, jparts[i].Name, d)
			}
			diffs++
		}
		if d := gapV3Diff(jparts[i], eparts[i]); d != "" {
			if diffs < 10 {
				t.Errorf("row %d (%s) JSON vs embedded TSV: %s", i, jparts[i].Name, d)
			}
			diffs++
		}
	}
	if diffs > 0 {
		t.Fatalf("JSON<->TSV zero-diff check failed in %d field/row comparisons", diffs)
	}
	// The parsed catalog installed from the embedded TSV must equal the JSON.
	cat := GapPartsV3Catalog()
	if len(cat) != len(jparts) {
		t.Fatalf("GapPartsV3Catalog() = %d, want %d", len(cat), len(jparts))
	}
	for i := range cat {
		if d := gapV3Diff(jparts[i], cat[i]); d != "" {
			t.Fatalf("catalog row %d (%s) differs from JSON: %s", i, jparts[i].Name, d)
		}
	}
}

func gapV3TokenVocabulary() (labels map[string]bool, tokens map[string]bool) {
	labels = map[string]bool{
		"无源": true, "物理连接器": true, "模拟": true, "待核实（原始记录未标注接口）": true,
		"无总线（电源）": true, "无总线（电源复位）": true, "无总线（隔离）": true,
		"无总线（滤波磁性）": true, "无总线（分立功率）": true, "无总线（保护）": true,
		"无总线（射频）": true, "无总线（光电）": true, "无总线（时钟）": true,
		"自定义串行": true, "GPIO/PWM": true,
	}
	tokens = map[string]bool{
		"I2C": true, "SPI": true, "UART": true, "CAN": true, "USB": true, "I2S": true,
		"1-Wire": true, "SDIO": true, "Ethernet": true, "RS485": true, "RS232": true,
		"RS422": true, "LVDS": true, "MIPI": true, "PCIe": true, "Parallel": true,
		"PWM": true, "GPIO": true, "JTAG": true, "SWD": true, "RSD": true, "HDQ": true,
		"模拟": true, "自定义串行": true,
	}
	return labels, tokens
}

// TestGapPartsV3FieldCompletenessAndTriageConsistency verifies every v3 row:
// complete fields, unique names/LCSC, valid Chinese domain vocabulary,
// interface/status consistency and honest official-document status text.
func TestGapPartsV3FieldCompletenessAndTriageConsistency(t *testing.T) {
	parts := loadGapPartsV3JSONFile(t)
	if len(parts) != gapV3WantCount {
		t.Fatalf("gap_parts_v3 rows = %d, want %d", len(parts), gapV3WantCount)
	}
	if err := ValidateGapPartsV3(parts); err != nil {
		t.Fatalf("ValidateGapPartsV3: %v", err)
	}
	// 口径说明：当前落盘 v3 共 12,060 行，按名称与 LCSC 全部唯一（批内 0 重复，
	// 与 v1/v2 也 0 重名/重 LCSC）；其中 818 行（436 模组 + 252 传感器 +
	// 130 MCU）是随 v3 台账落盘的扩展域行，并非重复行，loadParts 如实保留。
	existing := map[string]bool{}
	for _, fn := range []string{"gap_parts.json", "gap_parts_v2.json"} {
		raw, err := os.ReadFile(filepath.Join("assets", "lazy", fn))
		if err != nil {
			t.Fatalf("read legacy %s: %v", fn, err)
		}
		var rows []struct{ Name string }
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatalf("parse legacy %s: %v", fn, err)
		}
		for _, r := range rows {
			existing[strings.ToLower(strings.TrimSpace(r.Name))] = true
		}
	}
	labels, tokens := gapV3TokenVocabulary()
	// 当前 v3 规格字段中的合法组合写法（与 InterfaceQuality 白名单一致）。
	tokens["ADC"] = true
	tokens["DAC"] = true
	tokens["GPIO (1-Wire single bus)"] = true
	names := map[string]bool{}
	lcscs := map[string]bool{}
	domainCount := map[string]int{}
	statusCount := map[string]int{}
	for _, p := range parts {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if names[key] {
			t.Errorf("duplicate v3 name %q", p.Name)
		}
		names[key] = true
		if existing[key] {
			t.Errorf("v3 name %q collides with batch 1/2 catalog", p.Name)
		}
		if lcscs[p.LCSC] {
			t.Errorf("duplicate v3 LCSC %q", p.LCSC)
		}
		lcscs[p.LCSC] = true
		domainCount[p.Domain]++
		statusCount[p.DriverStatus]++

		// Required text fields never carry placeholder dashes. officialUrl is
		// intentionally empty in the current 19-column v3 snapshot; datasheet
		// carries the document link instead.
		for name, val := range map[string]string{
			"name": p.Name, "domain": p.Domain, "category": p.Category, "subcategory": p.Subcategory,
			"vendor": p.Vendor, "package": p.Package, "interface": p.Interface, "keyParams": p.KeyParams,
			"lcsc": p.LCSC, "priority": p.Priority, "officialSdk": p.OfficialSDK,
			"datasheet": p.Datasheet, "driverDir": p.DriverDir, "usageNote": p.UsageNote,
			"typeClass": p.TypeClass, "driverStatus": p.DriverStatus, "officialDocStatus": p.OfficialDocStatus,
		} {
			v := strings.TrimSpace(val)
			if v == "" || v == "-" || v == "--" || v == "N/A" {
				t.Errorf("%s: field %s invalid %q", p.Name, name, val)
			}
		}
		lu := strings.ToLower(p.Datasheet)
		if !strings.HasPrefix(p.Datasheet, "https://") {
			t.Errorf("%s: datasheet must be an https document URL, got %q", p.Name, p.Datasheet)
		}
		if strings.Contains(lu, "/product-detail/") || strings.HasSuffix(lu, ".html") {
			t.Errorf("%s: datasheet is an HTML product page: %q", p.Name, p.Datasheet)
		}
		if p.OfficialURL != "" {
			t.Errorf("%s: current 19-column v3 snapshot should keep officialUrl empty, got %q", p.Name, p.OfficialURL)
		}
		if p.OfficialDocStatus != "datasheet_linked" {
			t.Errorf("%s: officialDocStatus=%q, want datasheet_linked", p.Name, p.OfficialDocStatus)
		}
		if wantTC := gapPartsV3TypeClass(p.Domain); p.TypeClass != wantTC {
			t.Errorf("%s: typeClass=%q, want %q (actual JSON type)", p.Name, p.TypeClass, wantTC)
		}
		// Interface vocabulary: controlled non-bus labels or bus tokens.
		iv := strings.TrimSpace(p.Interface)
		if !labels[iv] {
			for _, tok := range strings.Split(iv, "/") {
				if !tokens[strings.TrimSpace(tok)] {
					t.Errorf("%s: interface token %q not in controlled vocabulary (%q)", p.Name, tok, iv)
					break
				}
			}
		}
		// needsSdk <-> driverStatus <-> actual snapshot markers.
		switch p.DriverStatus {
		case "blocked_unported":
			if !p.NeedsSDK {
				t.Errorf("%s: blocked_unported with needsSdk=false", p.Name)
			}
			if strings.TrimSpace(p.BlockedReason) == "" {
				t.Errorf("%s: blocked_unported requires blockedReason", p.Name)
			}
			if p.Domain == "元器件" {
				t.Errorf("%s: only chip/MCU rows may be blocked_unported, domain=%q", p.Name, p.Domain)
			}
			if p.OfficialSDK == "不需要 SDK" {
				t.Errorf("%s: blocked_unported must not claim 不需要 SDK", p.Name)
			}
		case "no_sdk_required":
			if p.NeedsSDK {
				t.Errorf("%s: no_sdk_required with needsSdk=true", p.Name)
			}
			if strings.TrimSpace(p.BlockedReason) != "" {
				t.Errorf("%s: no_sdk_required must have empty blockedReason", p.Name)
			}
			if p.OfficialSDK != "不需要 SDK" {
				t.Errorf("%s: no_sdk_required officialSdk=%q, want 不需要 SDK", p.Name, p.OfficialSDK)
			}
		case "runtime_supported":
			if p.NeedsSDK {
				t.Errorf("%s: runtime_supported with needsSdk=true", p.Name)
			}
			if strings.TrimSpace(p.BlockedReason) != "" {
				t.Errorf("%s: runtime_supported must have empty blockedReason", p.Name)
			}
			if !strings.HasPrefix(p.OfficialSDK, "复用 TileMCU") && p.OfficialSDK != "未取得（需原厂 SDK/寄存器资料）" {
				t.Errorf("%s: runtime_supported officialSdk=%q unexpected", p.Name, p.OfficialSDK)
			}
		default:
			t.Errorf("%s: unexpected driverStatus %q", p.Name, p.DriverStatus)
		}
		// Mechanical switch/relay class resolves to GPIO only.
		if p.Domain == "元器件" && (p.Category == "开关" || p.Category == "继电器") && p.Interface != "GPIO" {
			t.Errorf("%s: switch/relay interface=%q, want GPIO", p.Name, p.Interface)
		}
		if strings.Contains(p.Subcategory, "传感器") && strings.HasPrefix(p.Subcategory, "模拟") && !strings.HasPrefix(p.Interface, "ADC") {
			t.Errorf("%s: analog sensor interface %q must start with ADC", p.Name, p.Interface)
		}
	}
	if domainCount["芯片"] != 2841 || domainCount["元器件"] != 8401 || domainCount["模组"] != 436 ||
		domainCount["传感器"] != 252 || domainCount["MCU"] != 130 {
		t.Errorf("domain split = %v, want 芯片 2841 + 元器件 8401 + 模组 436 + 传感器 252 + MCU 130", domainCount)
	}
	if statusCount["blocked_unported"] != 153 || statusCount["no_sdk_required"] != 11825 || statusCount["runtime_supported"] != 82 {
		t.Errorf("status split = %v, want blocked_unported 153 + no_sdk_required 11825 + runtime_supported 82", statusCount)
	}
}

// TestGapPartsV3LoadQueryRegister exercises the load/query functions and the
// explicit parts-catalog registration hook (restoring partsDB afterwards so
// legacy 16,500-row assertions stay untouched).
func TestGapPartsV3LoadQueryRegister(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_parts_v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyGapPartsV3JSON(raw); err != nil {
		t.Fatalf("ApplyGapPartsV3JSON: %v", err)
	}
	// Invalid payloads are rejected.
	if err := ApplyGapPartsV3JSON([]byte(`[{"name":"BAD"}]`)); err == nil {
		t.Fatal("ApplyGapPartsV3JSON accepted an incomplete row")
	}
	if err := ApplyGapPartsV3JSON(raw); err != nil {
		t.Fatalf("re-apply valid JSON: %v", err)
	}
	if n := len(GapPartsV3Catalog()); n != gapV3WantCount {
		t.Fatalf("GapPartsV3Catalog len = %d, want %d", n, gapV3WantCount)
	}
	byDom := GapPartsV3CountByDomain()
	if byDom["芯片"] != 2841 || byDom["元器件"] != 8401 || byDom["模组"] != 436 || byDom["传感器"] != 252 || byDom["MCU"] != 130 {
		t.Fatalf("GapPartsV3CountByDomain = %v, want 芯片2841/元器件8401/模组436/传感器252/MCU130", byDom)
	}
	byStatus := GapPartsV3CountByDriverStatus()
	if byStatus["blocked_unported"] != 153 || byStatus["no_sdk_required"] != 11825 || byStatus["runtime_supported"] != 82 {
		t.Fatalf("GapPartsV3CountByDriverStatus = %v, want blocked_unported=153 no_sdk_required=11825 runtime_supported=82", byStatus)
	}
	if len(GapPartsV3Categories()) < 20 {
		t.Fatalf("GapPartsV3Categories too small: %v", GapPartsV3Categories())
	}
	p := GapPartsV3ByName("24AA01T-I/OT")
	if p == nil || p.DriverStatus != "no_sdk_required" || p.Interface != "I2C" {
		t.Fatalf("GapPartsV3ByName(24AA01T-I/OT) = %+v", p)
	}
	if blocked := GapPartsV3ByName("BQ24296MRGER"); blocked == nil || blocked.DriverStatus != "blocked_unported" ||
		blocked.Interface != "I2C" || strings.TrimSpace(blocked.BlockedReason) == "" {
		t.Fatalf("GapPartsV3ByName(BQ24296MRGER) = %+v", blocked)
	}
	if GapPartsV3ByName("no-such-model-xyz") != nil {
		t.Fatal("GapPartsV3ByName returned a row for an unknown model")
	}
	if got := GapPartsV3Search("eeprom", "芯片", "Memory"); len(got) == 0 {
		t.Fatal("GapPartsV3Search(eeprom, 芯片, Memory) returned no rows")
	}
	if got := GapPartsV3Search("tactile", "元器件", "Switches"); len(got) == 0 {
		t.Fatal("GapPartsV3Search(tactile, 元器件, Switches) returned no rows")
	}
	// Explicit registration hook: appends to partsDB and rebuilds the index.
	// Start from an empty partsDB snapshot (restored afterwards) so the test is
	// independent of whatever the native loader pre-loaded.
	oldDB := append([]PartSpec(nil), partsDB...)
	oldIdx := partsIdx
	defer func() {
		partsDB = oldDB
		partsIdx = oldIdx
	}()
	partsDB = nil
	partsIdx = map[string]int{}
	added, err := RegisterGapPartsV3IntoPartsCatalog()
	if err != nil {
		t.Fatalf("RegisterGapPartsV3IntoPartsCatalog: %v", err)
	}
	if added != gapV3WantCount || len(partsDB) != gapV3WantCount {
		t.Fatalf("registered %d rows (partsDB=%d), want %d", added, len(partsDB), gapV3WantCount)
	}
	if PartByName("24AA01T-I/OT") == nil {
		t.Fatal("PartByName cannot resolve a registered v3 model")
	}
	// Re-registering is idempotent (name de-duplication).
	again, err := RegisterGapPartsV3IntoPartsCatalog()
	if err != nil || again != 0 {
		t.Fatalf("second register added=%d err=%v, want 0/nil", again, err)
	}
}

// gapV3CompileStrict compiles one generated project with gcc -Wall -Wextra
// -Werror and returns gcc output; any error or warning fails the test.
func gapV3CompileStrict(t *testing.T, gcc, dir string) string {
	t.Helper()
	exe := filepath.Join(dir, "gapv3_app.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-Werror",
		"-I", filepath.Join(dir, "Core", "Inc"),
		"-I", filepath.Join(dir, "drivers"),
		"-I", filepath.Join(dir, "extra"),
		filepath.Join(dir, "Core", "Src", "main.c"),
		filepath.Join(dir, "Core", "Src", "blocks.c"),
		filepath.Join(dir, "Core", "Src", "tile_platform.c"),
		"-o", exe)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil {
		mainSrc, _ := os.ReadFile(filepath.Join(dir, "Core", "Src", "main.c"))
		t.Fatalf("gcc build failed: %v\n%s\nmain.c:\n%s", err, text, string(mainSrc))
	}
	if strings.Contains(strings.ToLower(text), "warning:") {
		t.Fatalf("gcc emitted warnings: %s", text)
	}
	return text
}

// TestGapPartsV3RepresentativeModelsCodegenCompile walks representative v3
// rows across the current snapshot's three statuses: blocked_unported (153),
// runtime_supported (82 verified rows reusing existing TileMCU support) and
// no_sdk_required (11,825). EmitDriver stays false for every row (no guessed
// driver code is ever emitted); generated projects carrying the part
// annotation from RecordGapPartsV3InProject must compile with gcc 0 error /
// 0 warning.
func TestGapPartsV3RepresentativeModelsCodegenCompile(t *testing.T) {
	gcc := gapCompileGCC(t)
	names := []string{
		// blocked_unported (programmable interfaces without ported drivers)
		"BQ24296MRGER", // battery management I2C, blocked
		"BQ25756RRVR",  // battery management I2C, blocked
		// no_sdk_required / verified rows (actual snapshot status normalized below)
		"24AA01T-I/OT",      // EEPROM I2C
		"AT25SF081B-SSHD-T", // NOR Flash SPI
		"AD7193BRUZ-REEL",   // ADC SPI
		"BM85163EMA",        // RTC I2C
		"ARW3171",           // RF switch, interface pending
		// no_sdk_required chips (hardware peripherals)
		"6206A33",            // LDO
		"4558",               // op-amp
		"LM2903DGKR",         // comparator
		"74AHC1G08GW-JSM",    // logic gate
		"LSF0108BQ-Q100X",    // level shifter (reuses TileMCU component driver => verified)
		"MAX3051ESA+T",       // CAN transceiver
		"ADM485ARZ(UMW)",     // RS485 transceiver
		"4N25",               // optocoupler
		"ADUM1201BRZ-JSM",    // digital isolator
		"BCBF120N80M2",       // SiC MOSFET
		"1ED020I12-F2",       // gate driver
		"AL3353S-13",         // LED driver (PWM)
		"0465BL15B100E",      // RF balun
		"ADM2582EBRWZ-REEL7", // isolated RS485
		// no_sdk_required components
		"2N7002",                     // MOSFET
		"0201WMF0000TEE",             // resistor
		"2F01MC102X2K9D0",            // MLCC
		"AHW1005C-1N0JTF",            // inductor
		"0132M4-16.000F09DTNLL",      // crystal
		"1.0T-4PHorizontal SMD Tape", // connector
		"1TS001G-2500-1500-CT",       // tactile switch (GPIO)
		"TQ2-L2-5V",                  // relay (GPIO)
		"1N5819(SS14)",               // Schottky diode
		"17-21SYGC/S530-E2/4T",       // LED
		"FT12095-G/5V",               // buzzer
		"ICS-43434",                  // MEMS microphone
	}
	if len(names) < 20 {
		t.Fatalf("need at least 20 representative models, have %d", len(names))
	}
	compiled := 0
	blockedSeen, noSdkSeen, runtimeSeen := 0, 0, 0
	for i, name := range names {
		part := GapPartsV3ByName(name)
		if part == nil {
			t.Fatalf("representative model %q missing from gap_parts_v3", name)
		}
		d, err := DecideGapPartsV3Codegen(*part)
		if err != nil {
			t.Fatalf("%s: DecideGapPartsV3Codegen: %v", name, err)
		}
		if d.EmitDriver {
			t.Fatalf("%s: emitted a guessed driver; EmitDriver must stay false for v3 rows", name)
		}
		switch part.DriverStatus {
		case "blocked_unported":
			blockedSeen++
			if d.CodegenMode != "blocked_unported" || d.Reason == "" || !strings.Contains(d.UsageBoundary, "禁止") {
				t.Fatalf("%s: bad blocked decision %+v", name, d)
			}
		case "no_sdk_required":
			noSdkSeen++
			if d.CodegenMode != "no_sdk_required" || d.Reason != "" {
				t.Fatalf("%s: bad no_sdk decision %+v", name, d)
			}
		case "runtime_supported":
			runtimeSeen++
			if d.CodegenMode != "runtime_supported" || d.Reason != "" {
				t.Fatalf("%s: bad runtime decision %+v", name, d)
			}
		default:
			t.Fatalf("%s: unexpected status %q", name, part.DriverStatus)
		}

		p := NewDemoProject()
		p.Name = fmt.Sprintf("gapv3_%02d", i)
		decisions, err := RecordGapPartsV3InProject(p, name)
		if err != nil {
			t.Fatalf("%s: RecordGapPartsV3InProject: %v", name, err)
		}
		if len(decisions) != 1 || decisions[0].EmitDriver {
			t.Fatalf("%s: RecordGapPartsV3InProject decisions = %+v", name, decisions)
		}
		gp := GenerateProject(p)
		mainC := generatedFileContent(gp, "Core/Src/main.c")
		if mainC == "" {
			t.Fatalf("%s: generated project missing main.c", name)
		}
		if !strings.Contains(mainC, "gap_parts_v3: "+name) {
			t.Fatalf("%s: generated main.c missing gap_parts_v3 annotation", name)
		}
		if part.DriverStatus == "blocked_unported" {
			if !strings.Contains(mainC, "不生成驱动") {
				t.Fatalf("%s: blocked part annotation must state 不生成驱动", name)
			}
		}
		if strings.Contains(mainC, "gap_v3_driver_") || strings.Contains(mainC, "tile_gap_v3_") {
			t.Fatalf("%s: generated guessed driver symbol for a v3 part", name)
		}
		dir, _ := writeGeneratedFiles(t, gp)
		gapV3CompileStrict(t, gcc, dir)
		compiled++
	}
	if compiled < 20 {
		t.Fatalf("compiled only %d representative projects, want >= 20", compiled)
	}
	if blockedSeen == 0 || noSdkSeen == 0 {
		t.Fatalf("representative split blocked=%d no_sdk=%d, want both branches covered", blockedSeen, noSdkSeen)
	}
	t.Logf("gap_parts_v3 representative compile: %d models (%d blocked_unported, %d no_sdk_required, %d runtime_supported), gcc 0 error / 0 warning", compiled, blockedSeen, noSdkSeen, runtimeSeen)
}

// TestGapPartsV3AllRowsCodegenGate verifies the gate rejects no row and never
// claims a guessed driver for the full 12,060-row on-disk batch.
func TestGapPartsV3AllRowsCodegenGate(t *testing.T) {
	parts := GapPartsV3Catalog()
	if len(parts) != gapV3WantCount {
		t.Fatalf("catalog rows = %d, want %d", len(parts), gapV3WantCount)
	}
	for i := range parts {
		d, err := DecideGapPartsV3Codegen(parts[i])
		if err != nil {
			t.Fatalf("%s: %v", parts[i].Name, err)
		}
		if d.EmitDriver {
			t.Fatalf("%s: EmitDriver=true without a verified ported driver", parts[i].Name)
		}
		switch parts[i].DriverStatus {
		case "blocked_unported":
			if !strings.Contains(d.UsageBoundary, "禁止") || d.Reason == "" {
				t.Fatalf("%s: blocked decision lacks guard/reason: %+v", parts[i].Name, d)
			}
		case "no_sdk_required":
			if d.CodegenMode != "no_sdk_required" {
				t.Fatalf("%s: mode=%q", parts[i].Name, d.CodegenMode)
			}
		case "runtime_supported":
			if d.CodegenMode != "runtime_supported" || d.Reason != "" {
				t.Fatalf("%s: bad runtime decision: %+v", parts[i].Name, d)
			}
		default:
			t.Fatalf("%s: unexpected driverStatus %q", parts[i].Name, parts[i].DriverStatus)
		}
	}
}

// TestGapPartsV3StatusCSVMatchesJSON guarantees notes/gap_v3_status.csv carries
// the required columns and every row matches the JSON catalog field for field.
func TestGapPartsV3StatusCSVMatchesJSON(t *testing.T) {
	parts := loadGapPartsV3JSONFile(t)
	f, err := os.Open(filepath.Join("notes", "gap_v3_status.csv"))
	if err != nil {
		t.Fatalf("open notes/gap_v3_status.csv: %v", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read status csv: %v", err)
	}
	wantHeader := []string{"型号", "厂家", "类别", "类型判断", "接口", "默认总线/引脚/地址", "Profile/驱动目录", "状态", "官方资料URL", "确切阻塞原因"}
	if len(rows) != len(parts)+1 {
		t.Fatalf("status csv rows = %d, want %d", len(rows), len(parts)+1)
	}
	if strings.Join(rows[0], "|") != strings.Join(wantHeader, "|") {
		t.Fatalf("status csv header = %v, want %v", rows[0], wantHeader)
	}
	for i, p := range parts {
		row := rows[i+1]
		if len(row) != len(wantHeader) {
			t.Fatalf("row %d has %d columns", i+1, len(row))
		}
		if row[0] != p.Name || row[1] != p.Vendor || row[3] != p.TypeClass || row[4] != p.Interface ||
			row[6] != p.DriverDir || row[7] != p.DriverStatus || row[8] != p.Datasheet || row[9] != p.BlockedReason {
			t.Fatalf("status csv row %s does not match JSON: %v", p.Name, row)
		}
		if !strings.Contains(row[2], p.Category) || !strings.Contains(row[2], p.Subcategory) {
			t.Fatalf("status csv row %s category %q missing %q / %q", p.Name, row[2], p.Category, p.Subcategory)
		}
		if strings.TrimSpace(row[5]) == "" {
			t.Fatalf("status csv row %s has empty default bus/pin/addr", p.Name)
		}
		if p.DriverStatus == "blocked_unported" && strings.TrimSpace(p.Interface) == "I2C" && !strings.Contains(row[5], "I2C1") {
			t.Fatalf("status csv row %s I2C default missing I2C1: %q", p.Name, row[5])
		}
	}
}
