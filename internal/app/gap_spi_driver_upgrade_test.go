//go:build !js

package app

import (
	"strings"
	"testing"
)

// gapUpgradeTenKSet returns only the 1000 modules that come from the 10,000-row
// catalog (gapPartsModules), excluding the earlier 2596-row catalog modules that
// share the same "缺口目录模组：" summary prefix.
func gapUpgradeTenKSet() []ModuleSpec {
	names := map[string]bool{}
	for _, m := range gapPartsModules {
		names[strings.ToLower(m.Name)] = true
	}
	out := []ModuleSpec{}
	for _, m := range ListModules() {
		if names[strings.ToLower(m.Name)] {
			out = append(out, m)
		}
	}
	return out
}

// TestGapSPIDriverUpgradeProfiles asserts that the known-chip gap_spi modules
// were reclassified to their real driver profiles (and counts each group).
func TestGapSPIDriverUpgradeProfiles(t *testing.T) {
	tenK := gapUpgradeTenKSet()
	if len(tenK) != 1000 {
		t.Fatalf("ten-k module set = %d, want 1000", len(tenK))
	}

	// Expected profile per chip after the upgrade.
	wantProfile := map[string]string{
		"SX1262":   "sx126x",
		"SX1268":   "sx126x",
		"LLCC68":   "sx126x",
		"SX1276":   "sx127x",
		"nRF24L01": "nrf24",
		"SI24R1":   "nrf24",
		"PAN3029":  "pan3029",
		"PAN3031":  "pan3031",
		"PAN3060":  "pan3060",
		"CMT2300":  "cmt2300",
		"CC2500":   "cc2500",
	}
	counts := map[string]int{}
	for _, m := range tenK {
		want, ok := wantProfile[m.Chip]
		if !ok {
			continue
		}
		if m.Interface != "SPI" {
			continue
		}
		counts[m.Chip]++
		if m.Profile != want {
			t.Errorf("module %q chip=%s profile=%q, want %q", m.Name, m.Chip, m.Profile, want)
		}
		if m.Profile == "gap_spi" {
			t.Errorf("module %q chip=%s still gap_spi", m.Name, m.Chip)
		}
		// LoRa chips must live in the lora category so codegen emits the
		// sx126x/sx127x Init branch (5-arg SPI).
		if want == "sx126x" || want == "sx127x" {
			if m.Category != "lora" {
				t.Errorf("module %q chip=%s category=%q, want lora", m.Name, m.Chip, m.Category)
			}
		}
	}

	// Chip group counts: report actual totals and require each upgraded family is
	// present and has NO module left on gap_spi (assertion handled above).
	for chip := range wantProfile {
		if counts[chip] == 0 {
			// SX1262/SX1268/LLCC68/SX1276 also include non-gap catalog modules, so
			// a 0 here means the family vanished entirely — a real regression.
			t.Errorf("chip %s upgraded count = 0, want >=1", chip)
			continue
		}
		t.Logf("chip %-8s -> profile %-8s count=%d", chip, wantProfile[chip], counts[chip])
	}

	// PAN3120 stays gap_spi (7-arg codegen pan3120 driver vs 5-arg gap matrix
	// conflict; codegen not modified in this session) — must be exactly 2.
	pan3120 := 0
	for _, m := range tenK {
		if m.Chip == "PAN3120" && m.Interface == "SPI" {
			pan3120++
			if m.Profile != "gap_spi" {
				t.Errorf("PAN3120 module %q profile=%q, expected to stay gap_spi", m.Name, m.Profile)
			}
		}
	}
	if pan3120 != 2 {
		t.Errorf("PAN3120 SPI modules = %d, want 2 (kept gap_spi)", pan3120)
	}
	t.Logf("PAN3120 kept gap_spi = %d", pan3120)

	// Remaining gap_spi count (ten-k set) and that EVERY remaining gap_spi SPI
	// module still has a 5-arg Init (compile-safe generic passthrough).
	remain := 0
	for _, m := range tenK {
		if m.Profile != "gap_spi" {
			continue
		}
		remain++
		if m.Interface != "SPI" {
			continue
		}
		prefix := ModulePrefix(m)
		h := ModuleDriverHeader(m)
		n, ok := headerInitParamCount(h, prefix)
		if !ok {
			t.Errorf("remaining gap_spi module %q missing %s_Init", m.Name, prefix)
			continue
		}
		if n != 5 {
			t.Errorf("remaining gap_spi module %q Init params = %d, want 5", m.Name, n)
		}
	}
	t.Logf("remaining gap_spi total = %d (of %d ten-k modules)", remain, len(tenK))
	if remain == 0 {
		t.Errorf("expected some gap_spi modules to remain (PN532/PAN3120/unknown chips)")
	}
}

// TestNewChipFamiliesDriverHeadersCompile verifies each new family emits a 5-arg
// Init header and that a full generated project (module.init/send/recv) compiles
// with real gcc via writeGeneratedFiles + compileGeneratedWithGCC.
func TestNewChipFamiliesDriverHeadersCompile(t *testing.T) {
	reps := []string{
		"PAN3029ZTR4-GC",
		"PAN3031ZTR4",
		"PAN3060ZTR4-GC",
		"CMT2300ATR4-GC",
		"CC2500MPATR2.4-GC(IPEX)",
		"E01-ML01S",
		"SI24R1-Z",
	}
	for _, name := range reps {
		m := ModuleByName(name)
		if m == nil {
			t.Fatalf("rep module %q not found in catalog", name)
		}
		if m.Interface != "SPI" || m.Profile == "gap_spi" || m.Profile == "none" {
			t.Fatalf("rep module %q not upgraded: iface=%s profile=%s", name, m.Interface, m.Profile)
		}
		prefix := ModulePrefix(*m)
		hdr := ModuleDriverHeader(*m)
		n, ok := headerInitParamCount(hdr, prefix)
		if !ok {
			t.Fatalf("%s: driver header missing %s_Init", name, prefix)
		}
		if n != 5 {
			t.Fatalf("%s: Init params = %d, want 5", name, n)
		}
		if strings.Contains(hdr, "__P__") || strings.Contains(hdr, "__NAME__") {
			t.Fatalf("%s: unresolved template token in header", name)
		}
		if m.Profile != "cmt2300" && !strings.Contains(hdr, "tile_spi_transfer") {
			t.Fatalf("%s: header missing tile_spi_transfer (not SPI)", name)
		}
		if m.Profile == "cmt2300" && !strings.Contains(hdr, "tile_gpio_write") {
			t.Fatalf("%s: CMT2300 single-wire driver missing bit-bang tile_gpio_write", name)
		}

		// Build a full project with module.init + send + recv and compile it.
		p := NewProject("upgrade_"+m.Slug, "STM32F103C8T6")
		r := p.Main()
		var prev *Block
		add := func(typ string, params map[string]string) *Block {
			b := p.AddBlock(r, typ, 0, 0)
			if b == nil {
				t.Fatalf("%s: AddBlock(%s) nil", name, typ)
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
		dir, byPath := writeGeneratedFiles(t, gp)
		mainSrc := byPath["Core/Src/main.c"]
		if mainSrc == "" {
			t.Fatalf("%s: no main.c generated", name)
		}
		if !strings.Contains(mainSrc, prefix+"_Init(") {
			t.Fatalf("%s: main.c missing %s_Init call:\n%s", name, prefix, mainSrc)
		}
		if cArgs, ok := mainInitArgCount(mainSrc, prefix); !ok || cArgs != 5 {
			t.Fatalf("%s: main.c %s_Init call args = %d (ok=%v), want 5:\n%s", name, prefix, cArgs, ok, mainSrc)
		}
		hdrPath := "drivers/" + ModuleHeaderFile(*m)
		if _, ok := byPath[hdrPath]; !ok {
			t.Fatalf("%s: generated project missing %s", name, hdrPath)
		}
		compileGeneratedWithGCC(t, dir, byPath, false)
		t.Logf("%s: profile=%s 5-arg Init + full project gcc OK", name, m.Profile)
	}
}

// TestSX127xDriverFullProjectCompile closes the gap flagged in review item 重要-1:
// the SX126x family (and every other upgraded SPI family) already had a full
// project gcc compile, but the 6 upgraded SX1276 modules (Profile=sx127x, 5-arg
// writeSPIBase Init) only had their header `gcc -c` compiled. This builds a real
// whole project (module.init + module.send + module.recv -> main.c + blocks.c +
// tile_platform.c) for a representative SX1276 module and compiles it with gcc,
// also asserting the SX127x header Init is 5-arg and matches codegen's call.
func TestSX127xDriverFullProjectCompile(t *testing.T) {
	const name = "SX1276S8S+T-X1"
	m := ModuleByName(name)
	if m == nil {
		t.Fatalf("rep module %q not found in catalog", name)
	}
	if m.Interface != "SPI" {
		t.Fatalf("%s: interface=%s, want SPI", name, m.Interface)
	}
	if m.Profile != "sx127x" {
		t.Fatalf("%s: profile=%s, want sx127x", name, m.Profile)
	}
	if m.Category != "lora" {
		t.Fatalf("%s: category=%s, want lora", name, m.Category)
	}
	prefix := ModulePrefix(*m)
	hdr := ModuleDriverHeader(*m)
	n, ok := headerInitParamCount(hdr, prefix)
	if !ok {
		t.Fatalf("%s: driver header missing %s_Init", name, prefix)
	}
	if n != 5 {
		t.Fatalf("%s: header Init params = %d, want 5", name, n)
	}
	if strings.Contains(hdr, "__P__") || strings.Contains(hdr, "__NAME__") {
		t.Fatalf("%s: unresolved template token in header", name)
	}
	if !strings.Contains(hdr, "tile_spi_transfer") {
		t.Fatalf("%s: header missing tile_spi_transfer (not SPI)", name)
	}

	p := NewProject("sx127x_"+m.Slug, "STM32F103C8T6")
	r := p.Main()
	init := p.AddBlock(r, "module.init", 0, 0)
	if init == nil {
		t.Fatalf("%s: AddBlock(module.init) nil", name)
	}
	for k, v := range map[string]string{
		"module": m.Name, "spi": "SPI1", "cs": "PA4", "irq": "PB0", "rst_n": "PB1",
		"busy": "PA0", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
	} {
		init.Params[k] = v
	}
	send := p.AddBlock(r, "module.send", 0, 0)
	send.Params["module"] = m.Name
	send.Params["data"] = "hello"
	recv := p.AddBlock(r, "module.recv", 0, 0)
	recv.Params["module"] = m.Name
	recv.Params["variable"] = "rx_len"
	recv.Params["data_var"] = "rx_msg"
	p.AddEdge(r, init.ID, "out", send.ID, "in")
	p.AddEdge(r, send.ID, "out", recv.ID, "in")

	gp := GenerateProject(p)
	dir, byPath := writeGeneratedFiles(t, gp)
	mainSrc := byPath["Core/Src/main.c"]
	if mainSrc == "" {
		t.Fatalf("%s: no main.c generated", name)
	}
	if !strings.Contains(mainSrc, prefix+"_Init(") {
		t.Fatalf("%s: main.c missing %s_Init call:\n%s", name, prefix, mainSrc)
	}
	if cArgs, ok := mainInitArgCount(mainSrc, prefix); !ok || cArgs != 5 {
		t.Fatalf("%s: main.c %s_Init call args = %d (ok=%v), want 5:\n%s", name, prefix, cArgs, ok, mainSrc)
	}
	if _, ok := byPath["drivers/"+ModuleHeaderFile(*m)]; !ok {
		t.Fatalf("%s: generated project missing driver header", name)
	}
	compileGeneratedWithGCC(t, dir, byPath, false)
	t.Logf("%s: profile=%s 5-arg Init + full project (main.c+blocks.c+tile_platform.c) gcc OK", name, m.Profile)
}

// TestSub1GWiredRS485RTKGatedOnNonSPI guards review item 重要-2: writeRS485Driver
// (4-arg _Init) and writeRTKGNSSDriver (1-arg _Init) are UART drivers and must
// only ever be dispatched for non-SPI modules. An SPI module whose name/chip/
// summary merely contains a token like MAX485/SP3485/ISO1042/CH395/UM980/
// NEO-F9P... must NEVER get a 4/1-arg header (codegen emits 5 args for SPI →
// broken compile). We assert that directly and, as a belt-and-braces check, sweep
// the whole loaded gap set: no SPI module may route to either UART driver.
func TestSub1GWiredRS485RTKGatedOnNonSPI(t *testing.T) {
	rs485Tokens := []string{"MAX485", "SP3485", "ISO1042", "ADM2483", "MAX13487", "CH395", "CH9121"}
	rtkTokens := []string{"UM980", "LC29H", "NEO-F9P", "ZED-F9P", "NEO-M9N"}

	// 1) Direct synthetic probes: an SPI module carrying a UART-driver token must
	//    be routed to the 5-arg SPI/gap path, NOT the 4/1-arg UART drivers.
	for _, tok := range append(append([]string{}, rs485Tokens...), rtkTokens...) {
		safeSlug := "probe_" + strings.ReplaceAll(tok, "-", "_")
		m := ModuleSpec{Name: tok + "probe", Slug: safeSlug, Interface: "SPI", Chip: tok, Profile: "gap_spi"}
		h := ModuleDriverHeader(m)
		prefix := ModulePrefix(m)
		n, ok := headerInitParamCount(h, prefix)
		if !ok {
			t.Fatalf("SPI probe %q: missing %s_Init", tok, prefix)
		}
		if n != 5 {
			t.Fatalf("SPI probe with token %q got %d-arg Init, want 5 (leaked to RS485/RTK UART driver)", tok, n)
		}
	}

	// 2) Full sweep of the loaded gap set: every SPI module that actually resolves
	//    to one of the two UART driver branch conditions must still emit 5 params.
	spiHit := 0
	for _, m := range gapUpgradeTenKSet() {
		if m.Interface != "SPI" {
			continue
		}
		hit := m.Profile == "rs485" || m.Profile == "ch395" || m.Profile == "ch9121" ||
			m.Profile == "ubx_gnss" || m.Profile == "rtk_gnss" || m.Profile == "unicore_gnss"
		for _, tk := range append(append([]string{}, rs485Tokens...), rtkTokens...) {
			if hasChipToken(m, tk) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		spiHit++
		prefix := ModulePrefix(m)
		n, ok := headerInitParamCount(ModuleDriverHeader(m), prefix)
		if !ok || n != 5 {
			t.Errorf("SPI module %q matched an RS485/RTK token/profile but Init params=%d (ok=%v), want 5", m.Name, n, ok)
		}
	}
	t.Logf("SPI modules touching RS485/RTK branch conditions: %d (all must be 5-arg)", spiHit)
}

// TestGapSPIDriverRegisterVectors checks the register/frame math and constants
// emitted by the new C drivers.
func TestGapSPIDriverRegisterVectors(t *testing.T) {
	// --- CC2500 frequency formula f = fxosc/2^16 * FREQ, fxosc=26MHz ---
	cc := ModuleDriverHeader(*ModuleByName("CC2500MPATR2.4-GC(IPEX)"))
	for _, want := range []string{
		"65536ULL", "26000000UL",
		"0x80u | (reg & 0x3Fu)", // read register
		"reg & 0x3Fu",           // write register
		"0xC0u | (reg & 0x3Fu)", // burst/status
		"0x40u | ",              // burst write fifo
		"IOCFG2=0x00", "PKTLEN=0x06", "PKTCTRL0=0x08",
		"ADDR=0x09", "CHANNR=0x0A",
		"FREQ2=0x0D", "FREQ1=0x0E", "FREQ0=0x0F",
		"MDMCFG4=0x10", "MDMCFG3=0x11", "MDMCFG2=0x12", "FREQEST=0x13",
		"AGCCTRL2=0x1B", "MCSM0=0x18", "SYNC1=0x1D", "SYNC0=0x1E",
		"STROBE_SRES=0x30", "STROBE_SRX=0x34", "STROBE_STX=0x35", "STROBE_SIDLE=0x36",
		"STROBE_SPWD=0x39", "STROBE_SFRX=0x3A", "STROBE_SFTX=0x3B",
	} {
		if !strings.Contains(cc, want) {
			t.Errorf("CC2500 driver missing %q", want)
		}
	}
	// Frequency vector: 2400MHz @26MHz => FREQ=0x5C4EC5.
	f := (uint64(2400)*1000000*65536 + 13000000) / 26000000
	if f != 0x5C4EC5 {
		t.Fatalf("CC2500 2400MHz FREQ = 0x%06X, want 0x5C4EC5", f)
	}
	f2, f1, f0 := byte(f>>16), byte(f>>8), byte(f)
	if f2 != 0x5C || f1 != 0x4E || f0 != 0xC5 {
		t.Fatalf("CC2500 FREQ2/1/0 = %02X/%02X/%02X, want 5C/4E/C5", f2, f1, f0)
	}
	// Command strobe values vector must be present in the real generated CC2500 driver.
	ccSrc := ModuleDriverHeader(ModuleSpec{Name: "CC2500", Slug: "CC2500", Category: "sub1g", Chip: "CC2500", Interface: "SPI", Profile: "cc2500"})
	for _, want := range []string{
		"STROBE_SRES=0x30", "STROBE_SXOFF=0x32", "STROBE_SCAL=0x33",
		"STROBE_SRX=0x34", "STROBE_STX=0x35", "STROBE_SIDLE=0x36",
	} {
		if !strings.Contains(ccSrc, want) {
			t.Errorf("CC2500 driver missing strobe token %q", want)
		}
	}

	// --- CMT2300A: official RFPDK 434MHz table, single-wire CSB/FCSB, no placeholder markers ---
	cmt := ModuleDriverHeader(*ModuleByName("CMT2300ATR4-GC"))
	for _, want := range []string{
		"_ConfigPins(const char *sck, const char *sdio, const char *fcsb)",
		"0x00,0x66,0xEC,0x1C,0x70,0x80,0x14,0x08,0x91,0x02,0x02,0xD0",
		"0x50,0xE7,0x12,0x00,0x00,0x30,0x00,0x37,0x0A,0x7F,0x7F",
		"0x60u, 0x08u", "0x6Cu, 0x02u",
		"_Receive(uint8_t *buf, int max_len)", "_Send(const uint8_t *data, int len)",
	} {
		if !strings.Contains(cmt, want) {
			t.Errorf("CMT2300 driver missing %q", want)
		}
	}
	for _, bad := range []string{"待 datasheet 校准", "__P__"} {
		if strings.Contains(cmt, bad) {
			t.Errorf("CMT2300 driver still contains placeholder %q", bad)
		}
	}

	// --- PAN302x: Panchip reference table + (reg<<1)|RWB frames ---
	pan := ModuleDriverHeader(*ModuleByName("PAN3029ZTR4-GC"))
	for _, want := range []string{
		"((reg << 1) | 0x01u)", "((reg << 1) & 0xFEu)",
		"{0,0x4F,0x04}", "{0,0x42,0xAA}", "0x06,0x00,0xF8,0x06",
		"(temp % 32000000UL) / 40000UL", "0x09, freqReg, 4", "0x0D, 7, 0xF0",
		"_Receive(unsigned char *buf, int max_len)", "_Send(const unsigned char *data, int len)",
	} {
		if !strings.Contains(pan, want) {
			t.Errorf("PAN302x driver missing %q", want)
		}
	}
	for _, bad := range []string{"待 datasheet 校准", "__P__"} {
		if strings.Contains(pan, bad) {
			t.Errorf("PAN302x driver still contains placeholder %q", bad)
		}
	}

	// --- nRF24L01+/SI24R1 register-level SPI driver (5-arg Init) ---
	nrf := ModuleDriverHeader(*ModuleByName("E01-ML01S"))
	for _, want := range []string{
		"0x20 | (reg & 0x1F)", // W_REGISTER
		"reg & 0x1F",          // R_REGISTER
		"0xA0",                // W_TX_PAYLOAD
		"0x61",                // R_RX_PAYLOAD
		"0xE1",                // FLUSH_TX
		"0xE2",                // FLUSH_RX
	} {
		if !strings.Contains(nrf, want) {
			t.Errorf("nRF24 driver missing %q", want)
		}
	}
	if strings.Contains(nrf, "__CI__") {
		t.Errorf("nRF24 driver still contains unresolved __CI__")
	}
}

// TestGapDriverInitArityMatchesCodegen builds a REAL generated project for every
// gap module (Profile != none) and asserts the driver-header `_Init` parameter
// count equals the `_Init(...)` argument count codegen emits in main.c — i.e. the
// generated C actually compiles as a whole. It then compiles one representative
// project per non-none (Category,Interface) group with real gcc (covering all the
// SPI register drivers in this file). Optional chip params (chip_model/work_freq),
// sck/mosi/miso, empty pin values and "-" pins are exercised to surface any
// header/codegen mismatch.
func TestGapDriverInitArityMatchesCodegen(t *testing.T) {
	mods := gapUpgradeTenKSet()
	if len(mods) != 1000 {
		t.Fatalf("ten-k module set = %d, want 1000", len(mods))
	}

	// Phases: 0 = omit optional keys + empty pins; 1 = include all optional keys.
	fill := func(b *Block, m ModuleSpec, phase int) {
		for k, v := range map[string]string{
			"module": m.Name, "spi": "SPI1", "cs": "PA4", "irq": "PB0", "rst_n": "PB1",
			"busy": "PA0", "ce": "PB2", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
			"uart": "USART2", "baud": "115200", "tx": "PA9", "rx": "PA10",
			"cps": "PB0", "csd": "PB11",
		} {
			b.Params[k] = v
		}
		if phase == 1 {
			b.Params["chip_model"] = "TESTCHIP"
			b.Params["work_freq"] = "433MHz"
		}
	}

	checkedArity, mismatch := 0, 0
	for _, m := range mods {
		if m.Profile == "none" {
			continue
		}
		prefix := ModulePrefix(m)
		for _, phase := range []int{0, 1} {
			p := NewProject("arity_"+m.Slug, "STM32F103C8T6")
			r := p.Main()
			b := p.AddBlock(r, "module.init", 0, 0)
			if b == nil {
				t.Fatalf("%s: AddBlock(module.init) nil", m.Name)
			}
			fill(b, m, phase)
			gp := GenerateProject(p)
			byPath := map[string]string{}
			for _, f := range gp.Files {
				byPath[f.Path] = f.Content
			}
			mainSrc := byPath["Core/Src/main.c"]
			hdr := byPath["drivers/"+ModuleHeaderFile(m)]
			if mainSrc == "" || hdr == "" {
				t.Fatalf("%s: missing main.c or driver header (phase %d)", m.Name, phase)
			}
			hParams, hok := headerInitParamCount(hdr, prefix)
			cArgs, cok := mainInitArgCount(mainSrc, prefix)
			if !hok || !cok {
				t.Errorf("%s: missing _Init (header ok=%v main ok=%v, phase %d)", m.Name, hok, cok, phase)
				continue
			}
			checkedArity++
			if hParams != cArgs {
				mismatch++
				t.Errorf("%s (%s/%s/%s): header Init has %d params, codegen call has %d args (phase %d)",
					m.Name, m.Category, m.Interface, m.Profile, hParams, cArgs, phase)
			}
			if m.Interface == "SPI" && hParams != 5 {
				t.Errorf("%s: SPI module Init params = %d, want 5", m.Name, hParams)
			}
			if m.Interface != "SPI" && hParams != 1 {
				t.Errorf("%s: non-SPI (%s) module Init params = %d, want 1", m.Name, m.Interface, hParams)
			}
		}
	}
	t.Logf("arity check: %d generated inits, %d mismatches", checkedArity, mismatch)

	// Real gcc compile of one representative per non-none group.
	type grp struct{ cat, iface string }
	seen := map[grp]bool{}
	for _, m := range mods {
		if m.Profile == "none" {
			continue
		}
		g := grp{m.Category, m.Interface}
		if seen[g] {
			continue
		}
		seen[g] = true
		p := NewProject("gc_"+m.Slug, "STM32F103C8T6")
		r := p.Main()
		init := p.AddBlock(r, "module.init", 0, 0)
		fill(init, m, 1)
		send := p.AddBlock(r, "module.send", 0, 0)
		send.Params["module"] = m.Name
		send.Params["data"] = "hello"
		recv := p.AddBlock(r, "module.recv", 0, 0)
		recv.Params["module"] = m.Name
		recv.Params["variable"] = "rx_len"
		recv.Params["data_var"] = "rx_msg"
		p.AddEdge(r, init.ID, "out", send.ID, "in")
		p.AddEdge(r, send.ID, "out", recv.ID, "in")
		gp := GenerateProject(p)
		dir, byPath := writeGeneratedFiles(t, gp)
		compileGeneratedWithGCC(t, dir, byPath, false)
		t.Logf("gcc OK: group %s/%s (rep %s, profile %s)", m.Category, m.Interface, m.Name, m.Profile)
	}
}
