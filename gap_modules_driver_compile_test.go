//go:build !js

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// gapCompileGCC reuses the MinGW gcc discovery used by the other C compile tests.
func gapCompileGCC(t *testing.T) string {
	t.Helper()
	for _, p := range []string{`F:\Toolchains\mingw64\bin\gcc.exe`, `C:\msys64\mingw64\bin\gcc.exe`, "/f/Toolchains/mingw64/bin/gcc.exe"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("gcc"); err == nil {
		return p
	}
	t.Skip("gcc not available")
	return ""
}

// gapModules returns the 1000 gap-catalog modules currently in moduleDB.
func gapModules() []ModuleSpec {
	out := []ModuleSpec{}
	for _, m := range ListModules() {
		if strings.Contains(m.Summary, "缺口目录模组：") {
			out = append(out, m)
		}
	}
	return out
}

var initSigRe = regexp.MustCompile(`(?m)^static void (\w+)_Init\(([^)]*)\)`)
var initCallRe = regexp.MustCompile(`(\w+)_Init\(([^)]*)\)`)

func splitArgs(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" || s == "void" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// headerInitParamCount returns the number of parameters on PREFIX_Init in the
// generated driver header.
func headerInitParamCount(header, prefix string) (int, bool) {
	for _, m := range initSigRe.FindAllStringSubmatch(header, -1) {
		if m[1] == prefix {
			return len(splitArgs(m[2])), true
		}
	}
	return 0, false
}

// mainInitArgCount returns the number of arguments on PREFIX_Init( in main.c.
func mainInitArgCount(mainSrc, prefix string) (int, bool) {
	for _, m := range initCallRe.FindAllStringSubmatch(mainSrc, -1) {
		if m[1] == prefix {
			return len(splitArgs(m[2])), true
		}
	}
	return 0, false
}

func writeGapProject(t *testing.T, gp *GeneratedProject) (string, map[string]string) {
	t.Helper()
	dir := t.TempDir()
	byPath := map[string]string{}
	for _, f := range gp.Files {
		byPath[f.Path] = f.Content
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, byPath
}

// gapCellularFamilyPrefixes mirrors the cellular/open-cellular modem family
// prefixes used by cmd/gapgen's isCellularModel. A model whose name (or chip)
// starts with one of these is a cellular modem and must not be filed under sub1g.
var gapCellularFamilyPrefixes = []string{
	"EC20", "EC25", "EC200", "EC600", "EC800", "EC801",
	"EG21", "EG25", "EG800", "EG810", "EG912", "EG915", "EG916",
	"RM500", "RM520", "RM530",
	"BG77", "BG95", "BG96", "BG770", "BC25", "BC28", "BC66", "BC95", "BC660", "BC805",
	"SIM7500", "SIM7600", "SIM7670", "SIM7070", "SIM7080", "SIM7090",
	"A7600", "A7670", "A7676", "A7680", "A7682",
	"Air724", "Air780", "Air810",
	"ML307", "MN316", "M8321", "NT21", "NT26",
	"MC20", "MC60", "WH-GM5", "WH-LTE", "Y7025", "FC41D", "EM05",
}

// gapIsCellularFamily reports whether the module name or chip belongs to the
// cellular modem family. Prefix-anchored so EC800MCNGB matches EC800 while an
// unrelated "RMC20452T" (contains "MC20" but starts with "R") does not.
func gapIsCellularFamily(m ModuleSpec) bool {
	nameU := strings.ToUpper(strings.TrimSpace(m.Name))
	chipU := strings.ToUpper(strings.TrimSpace(m.Chip))
	for _, tok := range gapCellularFamilyPrefixes {
		if strings.HasPrefix(nameU, tok) || strings.HasPrefix(chipU, tok) {
			return true
		}
	}
	return false
}

// TestGapModulesDriverMetadata asserts metadata coverage for the 1000 gap modules.
func TestGapModulesDriverMetadata(t *testing.T) {
	mods := gapModules()
	if len(mods) != 1000 {
		t.Fatalf("gap modules = %d, want 1000", len(mods))
	}
	chipEmpty, freqEmpty := 0, 0
	byProfile := map[string]int{}
	for _, m := range mods {
		if m.Chip == "" {
			chipEmpty++
		}
		if m.Frequency == "" {
			freqEmpty++
		}
		byProfile[m.Profile]++
	}
	t.Logf("gap modules: chipEmpty=%d/%d, freqEmpty=%d/%d", chipEmpty, len(mods), freqEmpty, len(mods))
	keys := make([]string, 0, len(byProfile))
	for k := range byProfile {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("  profile %-12s = %d", k, byProfile[k])
	}
	// Tightened floor: chip inference must keep recovering a large share of the
	// catalog. A regression that loses chip inference (or a forced-default that
	// collapses it) is caught here; 620 now, hard cap 650.
	if chipEmpty > 650 {
		t.Errorf("chip empty count %d too high (want <= 650)", chipEmpty)
	}
	if byProfile["none"] == 0 {
		t.Errorf("expected Profile=none for电源/显示/风扇/裸SoC板级件, got 0")
	}

	// I-1 regression guard: no cellular-family modem (EC/EG/RM/BG/BC/SIM7/A76/
	// Air7/ML307/...) may be filed under sub1g, and every cellular-family module
	// must carry a real AT/Wi-Fi/BLE driver profile (never none/gap_spi/none).
	for _, m := range mods {
		if !gapIsCellularFamily(m) {
			continue
		}
		if m.Category == "sub1g" {
			t.Errorf("cellular-family module %q miscategorized as sub1g (chip %q, profile %q)", m.Name, m.Chip, m.Profile)
		}
		switch m.Profile {
		case "modem_at", "wifi_at", "ble_at":
			// ok
		default:
			t.Errorf("cellular-family module %q has profile %q, want modem_at/wifi_at/ble_at", m.Name, m.Profile)
		}
	}

	// I-2 regression guard: wired_bus parts with a known dedicated driver chip
	// must not stay Profile=none.
	dedicatedWired := []string{"W5500", "W5100S", "W6100", "MCP2515", "CH395", "CH9121"}
	for _, m := range mods {
		if m.Category != "wired_bus" {
			continue
		}
		chipU := strings.ToUpper(m.Chip)
		for _, tok := range dedicatedWired {
			if strings.Contains(chipU, tok) && m.Profile == "none" {
				t.Errorf("wired_bus module %q (chip %q) must not be Profile=none", m.Name, m.Chip)
			}
		}
	}
}

// TestGapModulesDriverSignatureAndCompile traverses gap modules grouped by
// (Category, Interface, Profile), builds one representative minimal project per
// combination (module.init + send/recv/command + sleep/deep_sleep/wake) and
// compiles it with real gcc. It also verifies the driver Init signature arity
// matches the codegen call arity, that SPI modules use the 5-arg Init, and that
// Profile=none modules emit neither a driver header nor an Init call.
func TestGapModulesDriverSignatureAndCompile(t *testing.T) {
	gcc := gapCompileGCC(t)
	mods := gapModules()

	type groupKey struct{ cat, iface, profile string }
	groups := map[groupKey]ModuleSpec{}
	for _, m := range mods {
		k := groupKey{m.Category, m.Interface, m.Profile}
		if _, ok := groups[k]; !ok {
			groups[k] = m
		}
	}
	keys := make([]groupKey, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].cat != keys[j].cat {
			return keys[i].cat < keys[j].cat
		}
		if keys[i].iface != keys[j].iface {
			return keys[i].iface < keys[j].iface
		}
		return keys[i].profile < keys[j].profile
	})

	for _, k := range keys {
		m := groups[k]
		t.Run(k.cat+"_"+k.iface+"_"+k.profile, func(t *testing.T) {
			prefix := ModulePrefix(m)
			p := NewProject("gap_matrix", "STM32F103C8T6")
			r := p.Main()
			var prev *Block
			add := func(typ string, params map[string]string) *Block {
				b := p.AddBlock(r, typ, 0, 0)
				if b == nil {
					t.Fatalf("AddBlock(%s) nil", typ)
				}
				for pk, pv := range params {
					b.Params[pk] = pv
				}
				if prev != nil {
					p.AddEdge(r, prev.ID, "out", b.ID, "in")
				}
				prev = b
				return b
			}
			initParams := map[string]string{"module": m.Name}
			if m.Interface == "SPI" {
				initParams["spi"] = "SPI1"
				initParams["cs"] = "PA4"
				initParams["irq"] = "PB0"
				initParams["rst_n"] = "PB1"
				initParams["busy"] = "PA0"
				initParams["sck"] = "PA5"
				initParams["mosi"] = "PA7"
				initParams["miso"] = "PA6"
			} else if m.Interface == "UART" {
				initParams["uart"] = "USART2"
				initParams["baud"] = "115200"
				initParams["tx"] = "PA9"
				initParams["rx"] = "PA10"
			}
			add("module.init", initParams)
			// Always add ops to prove Profile=none turns them into no-op comments.
			add("module.send", map[string]string{"module": m.Name, "data": "hello"})
			add("module.recv", map[string]string{"module": m.Name, "variable": "rx_len", "data_var": "rx_msg"})
			add("module.command", map[string]string{"module": m.Name, "command": "AT"})
			add("module.sleep", map[string]string{"module": m.Name})
			add("module.deep_sleep", map[string]string{"module": m.Name, "duration_ms": "1000"})
			add("module.wake", map[string]string{"module": m.Name})

			gp := GenerateProject(p)
			dir, byPath := writeGapProject(t, gp)
			mainSrc := byPath["Core/Src/main.c"]
			if mainSrc == "" {
				t.Fatalf("no main.c generated")
			}
			hdrPath := "drivers/" + ModuleHeaderFile(m)

			if m.Profile == "none" {
				// No driver header, no Init call, no send/recv symbols in main.
				if _, ok := byPath[hdrPath]; ok {
					t.Fatalf("Profile=none module %q should not emit a driver header", m.Name)
				}
				if _, found := mainInitArgCount(mainSrc, prefix); found {
					t.Fatalf("Profile=none module %q must not emit %s_Init call:\n%s", m.Name, prefix, mainSrc)
				}
				if strings.Contains(mainSrc, prefix+"_SendText(") || strings.Contains(mainSrc, prefix+"_Receive(") {
					t.Fatalf("Profile=none module %q must not emit send/recv calls:\n%s", m.Name, mainSrc)
				}
				// Still compile (init-only / comment blocks).
				gapCompileProject(t, gcc, dir)
				return
			}

			hdr, ok := byPath[hdrPath]
			if !ok {
				t.Fatalf("missing driver header %s for %q", hdrPath, m.Name)
			}
			hParams, hok := headerInitParamCount(hdr, prefix)
			if !hok {
				t.Fatalf("driver header for %q missing %s_Init signature", m.Name, prefix)
			}
			cArgs, cok := mainInitArgCount(mainSrc, prefix)
			if !cok {
				t.Fatalf("main.c for %q missing %s_Init call", m.Name, prefix)
			}
			if hParams != cArgs {
				t.Fatalf("signature mismatch for %q: header Init has %d params, main.c call has %d args\nheader:\n%s\nmain:\n%s",
					m.Name, hParams, cArgs, hdr, mainSrc)
			}
			if m.Interface == "SPI" && hParams != 5 {
				t.Fatalf("SPI module %q Init must be 5 params, got %d", m.Name, hParams)
			}
			if m.Interface == "UART" && hParams != 1 {
				t.Fatalf("UART module %q Init must be 1 param, got %d", m.Name, hParams)
			}
			out := gapCompileProject(t, gcc, dir)
			if m.Interface == "SPI" {
				t.Logf("[%s/%s/%s] %s: SPI Init=%d params, gcc OK:\n%s",
					k.cat, k.iface, k.profile, m.Name, hParams, strings.TrimSpace(string(out)))
			}
		})
	}
}

// TestGapModulesAllSPIHeaders5Arg verifies every SPI gap module header exposes a
// 5-argument Init, and every Profile=none header has no Init symbol.
func TestGapModulesAllSPIHeaders5Arg(t *testing.T) {
	checkedSPI, noneChecked := 0, 0
	for _, m := range gapModules() {
		prefix := ModulePrefix(m)
		h := ModuleDriverHeader(m)
		if m.Profile == "none" {
			noneChecked++
			if _, ok := headerInitParamCount(h, prefix); ok {
				t.Errorf("Profile=none module %q header must not define Init", m.Name)
			}
			continue
		}
		if m.Interface == "SPI" {
			checkedSPI++
			n, ok := headerInitParamCount(h, prefix)
			if !ok {
				t.Errorf("SPI module %q header missing %s_Init", m.Name, prefix)
				continue
			}
			if n != 5 {
				t.Errorf("SPI module %q Init must be 5 params, got %d", m.Name, n)
			}
		}
		if strings.Contains(h, "__P__") || strings.Contains(h, "{{SECRET") {
			t.Errorf("module %q header has unresolved placeholder", m.Name)
		}
	}
	t.Logf("verified %d SPI gap-module headers (all 5-arg) and %d Profile=none headers", checkedSPI, noneChecked)
	if checkedSPI == 0 || noneChecked == 0 {
		t.Fatalf("expected SPI and none modules, got spi=%d none=%d", checkedSPI, noneChecked)
	}
}

func gapCompileProject(t *testing.T, gcc, dir string) string {
	t.Helper()
	exe := filepath.Join(dir, "gap_app.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra",
		"-I", filepath.Join(dir, "Core", "Inc"),
		"-I", filepath.Join(dir, "drivers"),
		"-I", filepath.Join(dir, "extra"),
		filepath.Join(dir, "Core", "Src", "main.c"),
		filepath.Join(dir, "Core", "Src", "blocks.c"),
		filepath.Join(dir, "Core", "Src", "tile_platform.c"),
		"-o", exe)
	out, err := cmd.CombinedOutput()
	if err != nil {
		mainSrc, _ := os.ReadFile(filepath.Join(dir, "Core", "Src", "main.c"))
		t.Fatalf("gcc build failed: %v\n%s\nmain.c:\n%s", err, string(out), string(mainSrc))
	}
	return string(out)
}
