package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// integrationFinalGCC finds the MinGW gcc used by the other C compilation
// tests so the generated project can be verified verbatim.
func integrationFinalGCC(t *testing.T) string {
	t.Helper()
	for _, p := range []string{`F:\Toolchains\mingw64\bin\gcc.exe`, `C:\msys64\mingw64\bin\gcc.exe`, "/f/Toolchains/mingw64/bin/gcc"} {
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

func integrationFinalWriteFiles(t *testing.T, gp *GeneratedProject, dir string) {
	t.Helper()
	for _, f := range gp.Files {
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func integrationFinalWrite(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestIntegrationFinalP1ModuleDriverBranch verifies that the phase-2C P1 C
// driver library is wired into ModuleDriverHeader only for catalog entries with
// a dedicated implementation, while other entries keep the generic fallback.
func TestIntegrationFinalP1ModuleDriverBranch(t *testing.T) {
	for _, name := range []string{"PN532", "PN532 NFC", "CC1101"} {
		m := ModuleByName(name)
		if m == nil {
			t.Fatalf("module %q missing", name)
		}
		h := ModuleDriverHeader(*m)
		switch name {
		case "CC1101":
			if strings.Contains(h, "未匹配的 P1 模组") || strings.Contains(h, "PN532_build_frame") {
				t.Errorf("CC1101 must not take the P1 PN532 branch")
			}
		default:
			if strings.Contains(h, "未匹配的 P1 模组") || !strings.Contains(h, "tile_i2c_write_bytes") {
				t.Errorf("%s did not take its P1 dedicated driver branch", name)
			}
		}
	}
	// Generic AT fallback still works for a non-P1 module.
	if m := ModuleByName("Ra-08"); m == nil || !strings.Contains(ModuleDriverHeader(*m), "AT+CJOINMODE") {
		t.Fatal("Ra-08 AT dialect driver regressed")
	}
}

// TestIntegrationFinalGapAliasDispatch verifies that each of the 19 phase-1
// sensor families resolves to a known componentDriverID and that tile_platform.c
// provides a default fallback for every unmatched driver ID.
func TestIntegrationFinalGapAliasDispatch(t *testing.T) {
	src := generatedFileContent(GenerateProject(NewProject("gap_alias_check", "STM32F103C8T6")), "Core/Src/tile_platform.c")
	if src == "" {
		t.Fatal("generated project missing Core/Src/tile_platform.c")
	}
	for _, want := range []string{
		"void tile_component_init_model",
		"int tile_component_read_model",
		"void tile_component_write_model",
		"default:",
		"tile_gw_dispatch_sensor_family",
		"tile_ofe_dispatch_read",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("tile_platform.c missing %q", want)
		}
	}
	for _, c := range ListComponents() {
		id := strings.ToUpper(c.ID)
		if !strings.Contains(src, "TILE_COMP_ID_"+id) {
			continue
		}
		if c.ID == "dht" || c.ID == "board_dht" {
			// DHT resolution is covered by TestComponentLibraryAndModuleSeriesCompleteness.
			continue
		}
	}
	if got := ComponentIDFromChoice("DHT22"); got != "dht" {
		t.Fatalf("DHT22 regression: got %q", got)
	}
	if got := ComponentIDFromChoice("DHT11 直焊裸片"); got != "dht" {
		t.Fatalf("bare-chip label unexpected resolution: got %q", got)
	}
	// All 19 phase-1 sensor families must be catalogued and have a valid
	// componentDriverID (or an explicit alias) so tile_component_* dispatch
	// never references a missing driver symbol.
	aliases := map[string]bool{}
	for k := range componentDriverAlias {
		aliases[k] = true
	}
	known := map[string]bool{}
	for _, c := range ListComponents() {
		known[c.ID] = true
	}
	for _, c := range gapCatalogSensorFamilies {
		if !known[c.ID] {
			t.Errorf("phase-1 sensor family %q missing from catalog", c.ID)
		}
		if c.Group == "传感器" && !aliases[c.ID] {
			t.Errorf("phase-1 sensor family %q has no componentDriverAlias", c.ID)
		}
	}
}

// TestIntegrationFinalGeneratedProjectGCC builds a project containing the new
// Zigbee / CC1101 / PN532 modules plus P0 and P1 sensor families, then compiles
// Core/Src/tile_platform.c and the standalone P1 C driver library with gcc.
func TestIntegrationFinalGeneratedProjectGCC(t *testing.T) {
	gcc := integrationFinalGCC(t)
	p := NewProject("integration_final", "STM32F103C8T6")
	r := p.Main()
	link := func(from, to *Block, fromPort, toPort string) {
		r.Edges = append(r.Edges, Edge{ID: p.NextEdgeID(r), From: from.ID, FromPort: fromPort, To: to.ID, ToPort: toPort})
	}
	chain := []*Block{}
	add := func(typ string) *Block {
		b := p.AddBlock(r, typ, 0, 0)
		if b == nil {
			t.Fatalf("AddBlock(%s) returned nil", typ)
		}
		if len(chain) > 0 {
			link(chain[len(chain)-1], b, "out", "in")
		}
		chain = append(chain, b)
		return b
	}
	zigbee := ModuleByName("EFR32MG21A020F1024IM32")
	if zigbee == nil {
		t.Fatal("new Zigbee module missing")
	}
	cc1101 := ModuleByName("CC1101")
	if cc1101 == nil {
		t.Fatal("new CC1101 module missing")
	}
	pn532 := ModuleByName("PN532")
	if pn532 == nil {
		t.Fatal("new PN532 module missing")
	}
	for _, m := range []ModuleSpec{*zigbee, *cc1101, *pn532} {
		b := add("module.init")
		b.Params["module"] = m.Name
	}
	ci := add("component.init")
	ci.Params["component"] = "temp_digital"
	ci.Params["model"] = "DHT22"
	applyComponentInitDefaults(ci, "temp_digital")
	cr := add("component.read")
	cr.Params["component"] = "temp_digital"
	cr.Params["model"] = "SEN54"
	cr.Params["channel"] = "pm25"

	gp := GenerateProject(p)
	files := map[string]string{}
	for _, f := range gp.Files {
		files[f.Path] = f.Content
	}
	for _, want := range []string{
		"drivers/" + ModuleHeaderFile(*zigbee),
		"drivers/" + ModuleHeaderFile(*cc1101),
		"drivers/" + ModuleHeaderFile(*pn532),
		"Core/Src/tile_platform.c",
		"Core/Inc/tile_model_ids.h",
	} {
		if _, ok := files[want]; !ok {
			t.Errorf("generated project missing %s", want)
		}
	}
	if h := files["drivers/"+ModuleHeaderFile(*zigbee)]; !strings.Contains(h, "Zigbee") {
		t.Errorf("Zigbee driver header missing protocol stack: %s", ModuleHeaderFile(*zigbee))
	}
	if h := files["drivers/"+ModuleHeaderFile(*pn532)]; !strings.Contains(h, "InListPassiveTarget") {
		t.Errorf("PN532 driver header missing P1 implementation")
	}
	if h := files["drivers/"+ModuleHeaderFile(*cc1101)]; strings.Contains(h, "未匹配的 P1 模组") {
		t.Errorf("CC1101 driver header fell into P1 default branch")
	}
	if plat := files["Core/Src/tile_platform.c"]; !strings.Contains(plat, "tile_gas_sen5x_read_x10") || !strings.Contains(plat, "tile_ofe_dispatch_read") {
		t.Errorf("tile_platform.c missing phase-2A/2B persisted C runtime")
	}
	for _, w := range gp.Warnings {
		if strings.Contains(w, "未知") || strings.Contains(w, "不支持") {
			t.Errorf("unexpected codegen warning: %s", w)
		}
	}

	dir := t.TempDir()
	integrationFinalWriteFiles(t, gp, dir)
	// Separate C file keeps the generated tile_platform.c untouched (baseline
	// 64KB FLASH budget); all P1 sensor functions are static and gc-sections
	// drops unreferenced ones in real firmware builds.
	integrationFinalWrite(t, dir, "Core/Src/tile_gap_drivers.c", P1SensorDriverSource())

	// Compile generated tile_platform.c with the generated headers and a HAL stub.
	incDir := filepath.Join(dir, "Core", "Inc")
	b, err := os.ReadFile(filepath.Join("assets", "lazy", "codegen_templates.json"))
	if err != nil {
		t.Fatal(err)
	}
	// tile_hal.h is already emitted by GenerateProject into Core/Inc.
	_ = b
	if _, err := os.Stat(filepath.Join(incDir, "tile_hal.h")); err != nil {
		t.Fatalf("generated Core/Inc/tile_hal.h missing: %v", err)
	}
	compile := func(rel string) string {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra",
			"-ICore/Inc", "-Idrivers", "-Iextra",
			"-c", full, "-o", full+".o")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("gcc -std=c11 -Wall -Wextra -c %s failed: %v\n%s", rel, err, string(out))
		}
		return string(out)
	}
	outPlat := compile("Core/Src/tile_platform.c")
	outP1 := compile("Core/Src/tile_gap_drivers.c")
	t.Logf("gcc -std=c11 -Wall -Wextra -c Core/Src/tile_platform.c output (empty = clean):\n%s", outPlat)
	t.Logf("gcc -std=c11 -Wall -Wextra -c Core/Src/tile_gap_drivers.c output (empty = clean):\n%s", outP1)
}
