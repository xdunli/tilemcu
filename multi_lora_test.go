package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMultiLoRaInstancesAndIndependentCAD(t *testing.T) {
	tpl := TemplateByID("lora-multi-poll")
	if tpl == nil {
		t.Fatal("missing lora-multi-poll template")
	}
	p := tpl.Build()
	gp := GenerateProject(p)
	var all strings.Builder
	for _, f := range gp.Files {
		all.WriteString(f.Path + "\n" + f.Content + "\n")
	}
	text := all.String()
	for _, want := range []string{
		"Core/Inc/tilemcu_lora_multi.h",
		"tilemcu_lora_init(\"node_a\"",
		"tilemcu_lora_init(\"node_b\"",
		"tilemcu_lora_init(\"node_c\"",
		"cad_a = tilemcu_lora_cad(\"node_a\", 20);",
		"cad_b = tilemcu_lora_cad(\"node_b\", 20);",
		"cad_c = tilemcu_lora_cad(\"node_c\", 20);",
		"tilemcu_lora_send_text(\"node_a\", \"node_a:hello\");",
		"tilemcu_lora_send_text(\"node_b\", \"node_b:hello\");",
		"tilemcu_lora_send_text(\"node_c\", \"node_c:hello\");",
		"TILEMCU_LORA_MAX",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("multi LoRa generated code missing %q", want)
		}
	}
	for _, bad := range []string{"%!", "cad_a = Ra_01SC_LoRaCAD", "cad_b = Ra_01SC_LoRaCAD"} {
		if strings.Contains(text, bad) {
			t.Errorf("multi LoRa generated code should not contain %q", bad)
		}
	}
}

func TestMultiLoRaAutoAssignsInstanceAndResultVars(t *testing.T) {
	p := NewProject("multi-auto", "STM32F103C8T6")
	main := p.Main()
	a := p.AddBlock(main, "module.init", 0, 0)
	a.Params["module"] = "Ra-01SC"
	b := p.AddBlock(main, "module.init", 0, 0)
	b.Params["module"] = "Ra-01SC"
	if a.Params["instance"] == "" || b.Params["instance"] == "" || a.Params["instance"] == b.Params["instance"] {
		t.Fatalf("auto instances not unique: a=%q b=%q", a.Params["instance"], b.Params["instance"])
	}
	c1 := p.AddBlock(main, "lora.cad", 0, 0)
	c1.Params["module"] = "Ra-01SC"
	c2 := p.AddBlock(main, "lora.cad", 0, 0)
	c2.Params["module"] = "Ra-01SC"
	if c1.Params["instance"] == "" || c2.Params["instance"] == "" {
		t.Fatalf("CAD blocks missing instance: %q / %q", c1.Params["instance"], c2.Params["instance"])
	}
	if c1.Params["result_var"] == c2.Params["result_var"] {
		t.Fatalf("two CAD blocks share result variable %q", c1.Params["result_var"])
	}
	// Explicit different instance picks must map to distinct CAD variables.
	c2.Params["instance"] = b.Params["instance"]
	c2.Params["result_var"] = "lora_cad_detected"
	p.AddEdge(main, c1.ID, "out", c2.ID, "in")
	gp := GenerateProject(p)
	var blocks strings.Builder
	for _, f := range gp.Files {
		if f.Path == "Core/Src/blocks.c" || f.Path == "Core/Src/main.c" {
			blocks.WriteString(f.Content)
			blocks.WriteByte('\n')
		}
	}
	lhs := []string{}
	for _, line := range strings.Split(blocks.String(), "\n") {
		if strings.Contains(line, "= tilemcu_lora_cad(") {
			lhs = append(lhs, strings.TrimSpace(strings.SplitN(line, " = ", 2)[0]))
		}
	}
	if len(lhs) != 2 || lhs[0] == lhs[1] {
		t.Fatalf("CAD results not written to distinct variables (%v):\n%s", lhs, blocks.String())
	}
}

func TestMultiLoRaHostCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	tpl := TemplateByID("lora-multi-poll")
	gp := GenerateProject(tpl.Build())
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "multi_lora_sim.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		msg := string(dump)
		if len(msg) > 6000 {
			msg = msg[:6000]
		}
		t.Fatalf("multi LoRa host compile failed: %v\n%s", err, msg)
	}
}

func TestCooperativeTimesliceTemplateHostCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	tpl := TemplateByID("cooperative-timeslice")
	if tpl == nil {
		t.Fatal("missing cooperative-timeslice template")
	}
	p := tpl.Build()
	gp := GenerateProject(p)
	var all strings.Builder
	for _, f := range gp.Files {
		all.WriteString(f.Content + "\n")
	}
	for _, want := range []string{"now_ms = (int)tile_millis();", "now_ms - last_led_ms >= 500", "now_ms - last_uart_ms >= 1000"} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("cooperative template missing %q", want)
		}
	}
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "timeslice_sim.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		msg := string(dump)
		if len(msg) > 6000 {
			msg = msg[:6000]
		}
		t.Fatalf("cooperative template compile failed: %v\n%s", err, msg)
	}
}

func TestEmbeddedProjectMetaRestoresBlocksFromCOnyImport(t *testing.T) {
	p := TemplateByID("lora-multi-poll").Build()
	origTypes := map[string]string{}
	origCadVars := map[string]string{}
	for _, b := range p.Main().Blocks {
		origTypes[b.ID] = b.Type
		if b.Type == "lora.cad" {
			origCadVars[b.ID] = b.Params["result_var"]
		}
	}
	gp := GenerateProject(p)
	attachEmbeddedProjectMeta(p, gp)
	files := []ImportInput{}
	for _, f := range gp.Files {
		if strings.HasSuffix(f.Path, ".c") || strings.HasSuffix(f.Path, ".h") {
			files = append(files, ImportInput{Path: f.Path, Data: []byte(f.Content)})
		}
	}
	restored, report, err := ImportProjectFromFiles("c-only-roundtrip", files)
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	if report.Mode != "TileMCU C 源码还原" {
		t.Fatalf("report mode=%q notes=%v", report.Mode, report.Notes)
	}
	if restored == nil || len(restored.Main().Blocks) != len(origTypes) {
		t.Fatalf("restored blocks=%d want %d", len(restored.Main().Blocks), len(origTypes))
	}
	for _, b := range restored.Main().Blocks {
		if origTypes[b.ID] != b.Type {
			t.Fatalf("block %s type=%q want %q", b.ID, b.Type, origTypes[b.ID])
		}
		if b.Type == "lora.cad" && origCadVars[b.ID] != b.Params["result_var"] {
			t.Fatalf("CAD result_var not restored: id=%s got=%q want=%q", b.ID, b.Params["result_var"], origCadVars[b.ID])
		}
	}
}

func TestMarkdownInlineParsing(t *testing.T) {
	spans := mdInlineSpans("好的，芯片已确认为 **ESP8266EX**，使用 `tile_spi_init`。", palette{}, 12, false)
	var text strings.Builder
	bold := false
	for _, s := range spans {
		text.WriteString(s.Text)
		if s.Weight >= 700 {
			bold = true
		}
	}
	out := text.String()
	if strings.Contains(out, "**") {
		t.Fatalf("markdown markers leaked: %q", out)
	}
	if !strings.Contains(out, "ESP8266EX") || !bold {
		t.Fatalf("bold span missing: %q", out)
	}
	if !strings.Contains(out, "tile_spi_init") {
		t.Fatalf("inline code missing: %q", out)
	}
}
