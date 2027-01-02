//go:build !js

package app

import (
	"sort"
	"strings"
	"testing"
)

// loraGapSet returns the lora-category modules out of the 1000-module 10,000-row
// gap catalog (the set gapgen regenerates into assets/lazy/gap_modules.json).
func loraGapSet(t *testing.T) []ModuleSpec {
	t.Helper()
	out := []ModuleSpec{}
	for _, m := range gapUpgradeTenKSet() {
		if m.Category == "lora" {
			out = append(out, m)
		}
	}
	return out
}

// loraNameChipHas reports whether a lora module's chip or model name contains any
// of the given (upper-case) tokens.
func loraNameChipHas(m ModuleSpec, tokens ...string) bool {
	hay := strings.ToUpper(m.Chip + " " + m.Name)
	for _, t := range tokens {
		if strings.Contains(hay, t) {
			return true
		}
	}
	return false
}

// TestGapLoraProfileAccuracy asserts that the LoRa driver profile is derived
// precisely from the chip / model name — the core bug being that deriveProfile
// used to return "sx126x" for every unrecognised SPI LoRa chip (so 50 of 83
// sx126x modules were empty-chip parts, and LR1121/LR2021/PAN3029/PAN3060/ASR6601/
// RAK/RN2483 were all mislabelled SX126x).
func TestGapLoraProfileAccuracy(t *testing.T) {
	lora := loraGapSet(t)
	if len(lora) == 0 {
		t.Fatal("no lora gap modules found")
	}

	byProfile := map[string]int{}
	sx126xEmptyChip := 0
	for _, m := range lora {
		byProfile[m.Profile]++
		if m.Profile == "sx126x" && strings.TrimSpace(m.Chip) == "" {
			sx126xEmptyChip++
		}
	}

	// ---- Report per-profile counts ----
	keys := make([]string, 0, len(byProfile))
	for k := range byProfile {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("lora profile %-9s = %d", k, byProfile[k])
	}
	t.Logf("lora gap total = %d, sx126x empty-chip = %d", len(lora), sx126xEmptyChip)

	// ---- 1) LR1121 / LR2021 / PAN3029 / PAN3060 exact mapping ----
	for _, m := range lora {
		switch {
		case loraNameChipHas(m, "LR1121", "LORA1121"):
			if m.Profile != "lr1121" {
				t.Errorf("%q (chip %q): LR1121 identified but profile=%q, want lr1121", m.Name, m.Chip, m.Profile)
			}
		case loraNameChipHas(m, "LR2021", "LORA2021"):
			if m.Profile != "lr2021" {
				t.Errorf("%q (chip %q): LR2021 identified but profile=%q, want lr2021", m.Name, m.Chip, m.Profile)
			}
		case loraNameChipHas(m, "PAN3029", "P3029"):
			if m.Profile != "pan3029" {
				t.Errorf("%q (chip %q): PAN3029 identified but profile=%q, want pan3029", m.Name, m.Chip, m.Profile)
			}
		case loraNameChipHas(m, "PAN3060", "P3060"):
			if m.Profile != "pan3060" {
				t.Errorf("%q (chip %q): PAN3060 identified but profile=%q, want pan3060", m.Name, m.Chip, m.Profile)
			}
		}
	}
	// Each dedicated family must actually be present (guards against a silent
	// regression that drops the mapping back to sx126x).
	for _, want := range []string{"lr1121", "lr2021", "pan3029", "pan3060"} {
		if byProfile[want] == 0 {
			t.Errorf("lora profile %q count = 0, want >=1", want)
		}
	}

	// ---- 2) sx126x must only hold genuine SX126x/LLCC68 chips, zero empty ----
	realSX126x := func(chip string) bool {
		u := strings.ToUpper(chip)
		for _, tok := range []string{"SX1262", "SX1268", "SX1261", "LLCC68"} {
			if strings.Contains(u, tok) {
				return true
			}
		}
		return false
	}
	for _, m := range lora {
		if m.Profile != "sx126x" {
			continue
		}
		if !realSX126x(m.Chip) {
			t.Errorf("sx126x module %q has non-SX126x chip %q (must be SX126x/LLCC68, not a fallback)", m.Name, m.Chip)
		}
	}
	if sx126xEmptyChip != 0 {
		t.Errorf("sx126x empty-chip fallback count = %d, want 0 (all 50 must be reclassified)", sx126xEmptyChip)
	}

	// ---- 3) Unknown / no-public-driver parts fall to gap_spi ----
	// A lora module that identifies none of the dedicated chips above must NOT be
	// served a fake sx126x body; it must be gap_spi (5-arg generic SPI passthrough).
	hasDedicated := func(m ModuleSpec) bool {
		return loraNameChipHas(m, "LR1121", "LORA1121", "LR2021", "LORA2021",
			"PAN3029", "P3029", "PAN3060", "P3060", "PAN3031", "P3031",
			"SX1278", "SX1276", "SX1272", "RFM95", "RFM96", "SX128",
			"SX1262", "SX1268", "SX1261", "LLCC68")
	}
	for _, m := range lora {
		if hasDedicated(m) {
			continue
		}
		// Non-SPI lora (UART AT) modules deliberately stay Profile=none; only
		// SPI modules without a dedicated chip fall to the 5-arg gap_spi fallback.
		if m.Interface != "SPI" {
			if m.Profile != "none" {
				t.Errorf("non-SPI lora module %q interface=%s profile=%q, want none", m.Name, m.Interface, m.Profile)
			}
			continue
		}
		if m.Profile != "gap_spi" {
			t.Errorf("unknown-chip lora module %q (chip %q) profile=%q, want gap_spi", m.Name, m.Chip, m.Profile)
		}
	}
	// Explicit named representatives that MUST be gap_spi (SPI, no public driver).
	for _, name := range []string{"RAK3172-9-SM-NI", "RAK11720-9-SM-NI", "RN2483A-I/RM104", "Ra-08H(915)", "GC2400-TC014"} {
		m := ModuleByName(name)
		if m == nil {
			t.Errorf("representative module %q not found in catalog", name)
			continue
		}
		if m.Profile != "gap_spi" {
			t.Errorf("no-public-driver module %q profile=%q, want gap_spi", name, m.Profile)
		}
	}
}

// TestGapLoraDriverBodyAccuracy proves the second bug is fixed: a Profile=pan3029/
// pan3060/lr1121/lr2021 lora module must render its OWN chip driver body — never
// the SX127x register driver (RegFifo / 0x42 / "SX1276/SX1278 兼容") that the
// pre-fix switch reached first for Category=lora.
func TestGapLoraDriverBodyAccuracy(t *testing.T) {
	wantChip := map[string][]string{
		"pan3029": {"PAN3029"},
		"pan3060": {"PAN3060"},
		"lr1121":  {"LR1121"},
		"lr2021":  {"LR2021"},
	}
	sx127xMarkers := []string{"RegFifo", "SPI probe reg 0x42", "SX1276/SX1278 兼容"}

	found := map[string]ModuleSpec{}
	for _, m := range loraGapSet(t) {
		if _, ok := wantChip[m.Profile]; !ok {
			continue
		}
		if nt, ok := found[m.Profile]; !ok || strings.TrimSpace(m.Chip) != "" && strings.TrimSpace(nt.Chip) == "" {
			found[m.Profile] = m
		}
	}
	for _, prof := range []string{"pan3029", "pan3060", "lr1121", "lr2021"} {
		m, ok := found[prof]
		if !ok {
			t.Fatalf("no lora module with profile %q found to verify driver body", prof)
		}
		prefix := ModulePrefix(m)
		hdr := ModuleDriverHeader(m)
		if hdr == "" {
			t.Fatalf("%q: empty driver header", m.Name)
		}
		for _, bad := range sx127xMarkers {
			if strings.Contains(hdr, bad) {
				t.Errorf("%s module %q (chip %q) driver body contains SX127x marker %q — lora fallback shadowed the dedicated driver", prof, m.Name, m.Chip, bad)
			}
		}
		hitChip := false
		for _, c := range wantChip[prof] {
			if strings.Contains(hdr, c) {
				hitChip = true
				break
			}
		}
		if !hitChip {
			t.Errorf("%s module %q driver body missing own chip name %v", prof, m.Name, wantChip[prof])
		}
		if !strings.Contains(hdr, "tile_spi_transfer") {
			t.Errorf("%s module %q driver body missing tile_spi_transfer (not SPI)", prof, m.Name)
		}
		if n, ok := headerInitParamCount(hdr, prefix); !ok || n != 5 {
			t.Errorf("%s module %q Init params=%d (ok=%v), want 5", prof, m.Name, n, ok)
		}
		for _, sym := range []string{"_LoRaSleep(", "_LoRaDeepSleep(", "_LoRaWake("} {
			if !strings.Contains(hdr, prefix+sym) {
				t.Errorf("%s module %q driver body missing %s%s (codegen Category=lora sleep/wake contract)", prof, m.Name, prefix, sym)
			}
		}
		t.Logf("%s driver body OK: %q chip=%q prefix=%s (no SX127x markers, own chip name present)", prof, m.Name, m.Chip, prefix)
	}
}

// TestGapLoraProfilesCompile builds a real module.init+send+recv project for one
// representative module per LoRa profile and compiles main.c + blocks.c +
// tile_platform.c with real gcc.
func TestGapLoraProfilesCompile(t *testing.T) {
	want := []string{"sx126x", "sx127x", "sx128x", "lr1121", "lr2021", "pan3029", "pan3060", "gap_spi"}
	reps := map[string]ModuleSpec{}
	for _, m := range loraGapSet(t) {
		if m.Interface != "SPI" {
			continue
		}
		if _, ok := reps[m.Profile]; ok {
			continue
		}
		for _, w := range want {
			if m.Profile == w {
				// Prefer a module with a non-empty chip for a more meaningful build.
				if strings.TrimSpace(m.Chip) != "" || reps[w].Name == "" {
					reps[w] = m
				}
			}
		}
	}

	for _, prof := range want {
		m, ok := reps[prof]
		if !ok {
			t.Fatalf("no representative lora module for profile %q", prof)
		}
		prefix := ModulePrefix(m)
		hdr := ModuleDriverHeader(m)
		if n, ok := headerInitParamCount(hdr, prefix); !ok || n != 5 {
			t.Fatalf("%s (%s): header Init params=%d (ok=%v), want 5", m.Name, prof, n, ok)
		}
		p := NewProject("loraprof_"+prof, "STM32F103C8T6")
		r := p.Main()
		var prev *Block
		add := func(typ string, params map[string]string) *Block {
			b := p.AddBlock(r, typ, 0, 0)
			if b == nil {
				t.Fatalf("%s: AddBlock(%s) nil", m.Name, typ)
			}
			for k, v := range params {
				b.Params[k] = v
			}
			if prev != nil {
				p.AddEdge(r, prev.ID, "out", b.ID, "in")
			}
			prev = b
			return b
		}
		add("module.init", map[string]string{
			"module": m.Name, "spi": "SPI1", "cs": "PA4", "irq": "PB0", "rst_n": "PB1",
			"busy": "PA0", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
		})
		add("module.send", map[string]string{"module": m.Name, "data": "hello"})
		add("module.recv", map[string]string{"module": m.Name, "variable": "rx_len", "data_var": "rx_msg"})

		gp := GenerateProject(p)
		hdrPath := "drivers/" + ModuleHeaderFile(m)
		dir, byPath := writeGeneratedFiles(t, gp)
		mainSrc := byPath["Core/Src/main.c"]
		if mainSrc == "" {
			t.Fatalf("%s: no main.c generated", m.Name)
		}
		if cArgs, ok := mainInitArgCount(mainSrc, prefix); !ok || cArgs != 5 {
			t.Fatalf("%s: main.c %s_Init args=%d (ok=%v), want 5", m.Name, prefix, cArgs, ok)
		}
		if _, ok := byPath[hdrPath]; !ok {
			t.Fatalf("%s: generated project missing driver header", m.Name)
		}
		compileGeneratedWithGCC(t, dir, byPath, false)
		t.Logf("gcc OK: lora profile %-8s rep %q (chip %q)", prof, m.Name, m.Chip)
	}
}

// TestGapLoraInitArityAll asserts, across every non-none gap module, the driver
// header `_Init(` parameter count equals the codegen `_Init(...)` argument count
// (SPI → 5, UART → 1) — i.e. the generated C compiles as a whole.
func TestGapLoraInitArityAll(t *testing.T) {
	checked, mismatch := 0, 0
	for _, m := range gapUpgradeTenKSet() {
		if m.Profile == "none" {
			continue
		}
		prefix := ModulePrefix(m)
		p := NewProject("arity_"+m.Slug, "STM32F103C8T6")
		r := p.Main()
		b := p.AddBlock(r, "module.init", 0, 0)
		if b == nil {
			t.Fatalf("%s: AddBlock(module.init) nil", m.Name)
		}
		params := map[string]string{
			"module": m.Name, "spi": "SPI1", "cs": "PA4", "irq": "PB0", "rst_n": "PB1",
			"busy": "PA0", "ce": "PB2", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
			"uart": "USART2", "baud": "115200", "tx": "PA9", "rx": "PA10",
		}
		for k, v := range params {
			b.Params[k] = v
		}
		gp := GenerateProject(p)
		byPath := map[string]string{}
		for _, f := range gp.Files {
			byPath[f.Path] = f.Content
		}
		mainSrc := byPath["Core/Src/main.c"]
		hdr := byPath["drivers/"+ModuleHeaderFile(m)]
		if mainSrc == "" || hdr == "" {
			t.Fatalf("%s: missing main.c or driver header", m.Name)
		}
		hParams, hok := headerInitParamCount(hdr, prefix)
		cArgs, cok := mainInitArgCount(mainSrc, prefix)
		if !hok || !cok {
			t.Errorf("%s: missing _Init (header ok=%v main ok=%v)", m.Name, hok, cok)
			continue
		}
		checked++
		if hParams != cArgs {
			mismatch++
			t.Errorf("%s (%s/%s/%s): header Init %d params vs codegen %d args", m.Name, m.Category, m.Interface, m.Profile, hParams, cArgs)
		}
		if m.Interface == "SPI" && hParams != 5 {
			t.Errorf("%s: SPI Init params=%d, want 5", m.Name, hParams)
		}
		if m.Interface != "SPI" && hParams != 1 {
			t.Errorf("%s: non-SPI (%s) Init params=%d, want 1", m.Name, m.Interface, hParams)
		}
	}
	t.Logf("gap init arity: %d generated inits, %d mismatches", checked, mismatch)
}
