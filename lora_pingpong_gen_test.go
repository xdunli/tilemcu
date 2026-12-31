package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoRaPingPongProjectsRoundTrip guards that all Ai-Thinker LoRa PingPong
// projects are real TileMCU block projects that survive save/open unchanged
// and export a Keil project generated from those blocks only.
func TestLoRaPingPongProjectsRoundTrip(t *testing.T) {
	specs := LoRaPingPongSpecs()
	if len(specs) != 18 {
		t.Fatalf("expected 18 Ai-Thinker LoRa modules, got %d", len(specs))
	}
	tmp := t.TempDir()
	for _, s := range specs {
		switch s.Module {
		case "Ra-01", "Ra-02", "Ra-01S", "Ra-01S-P", "Ra-01SC", "Ra-01SC-P", "Ra-11", "Ra-20":
			if s.FreqMHz != "470.5" || s.Bandwidth != "125" || s.SF != "9" || s.CR != "4/5" {
				t.Fatalf("%s 470MHz 组参数未统一: %+v", s.Module, s)
			}
		case "Ra-01H", "Ra-01SH", "Ra-01SH-P", "Ra-01SCH", "Ra-01SCH-P", "Ra-03SCH", "Ra-11H", "Ra-20H":
			if s.FreqMHz != "868.0" || s.Bandwidth != "125" || s.SF != "9" || s.CR != "4/5" {
				t.Fatalf("%s 868MHz 组参数未统一: %+v", s.Module, s)
			}
		case "Ra-05", "Ra-05U":
			if s.FreqMHz != "2426.0" || s.Bandwidth != "1600" || s.SF != "10" || s.CR != "4/7" {
				t.Fatalf("%s 2.4GHz 组参数异常: %+v", s.Module, s)
			}
		}
		p := BuildLoRaPingPongProject(s)
		slave := BuildLoRaPingPongSlaveProject(s)
		if slave.Name != strings.ReplaceAll(s.Module, "-", "_")+"_PingPong_Slave" {
			t.Fatalf("%s slave name = %q", s.Module, slave.Name)
		}
		slaveMasterVar := ""
		for _, v := range slave.Variables {
			if v.Name == "is_master" {
				slaveMasterVar = v.Init
			}
		}
		if slaveMasterVar != "false" {
			t.Fatalf("%s slave is_master default = %q, want false", s.Module, slaveMasterVar)
		}
		if p.Chip != "STM32F103C8T6" {
			t.Fatalf("%s chip = %q", s.Module, p.Chip)
		}
		if len(p.Routines) == 0 || p.Routines[0] == nil {
			t.Fatalf("%s has no main routine", s.Module)
		}
		main := p.Routines[0]
		if len(main.Blocks) < 30 || len(main.Edges) < 30 {
			t.Fatalf("%s too small: %d blocks / %d edges", s.Module, len(main.Blocks), len(main.Edges))
		}
		for _, b := range main.Blocks {
			if b.Type == "code.custom" {
				t.Fatalf("%s unexpectedly contains code.custom block", s.Module)
			}
		}
		if p.ImportedFrom != "" || len(p.ImportedFiles) != 0 {
			t.Fatalf("%s must be built from blocks, not imported source", s.Module)
		}

		file := filepath.Join(tmp, s.Module+"_PingPong.tilemcu")
		if err := SaveProjectFileDirect(file, p); err != nil {
			t.Fatalf("%s save: %v", s.Module, err)
		}
		loaded, err := OpenProjectFile(file)
		if err != nil {
			t.Fatalf("%s open: %v", s.Module, err)
		}
		lm := loaded.Routines[0]
		if len(lm.Blocks) != len(main.Blocks) || len(lm.Edges) != len(main.Edges) {
			t.Fatalf("%s roundtrip changed graph: %d/%d -> %d/%d",
				s.Module, len(main.Blocks), len(main.Edges), len(lm.Blocks), len(lm.Edges))
		}
		var initBlock, cfgBlock *Block
		for _, b := range lm.Blocks {
			switch b.Type {
			case "module.init":
				initBlock = b
			case "lora.config":
				cfgBlock = b
			}
		}
		if initBlock == nil || cfgBlock == nil {
			t.Fatalf("%s missing module.init/lora.config after open", s.Module)
		}
		wantInst := "lora_" + strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(s.Module, "-", "_"), ".", "_"))
		if initBlock.Params["instance"] != wantInst {
			t.Fatalf("%s instance = %q, want %q", s.Module, initBlock.Params["instance"], wantInst)
		}
		if initBlock.Params["cs"] != s.CS || initBlock.Params["irq"] != s.IRQ || initBlock.Params["rst_n"] != s.RST {
			t.Fatalf("%s pin params mismatch: %+v", s.Module, initBlock.Params)
		}
		if initBlock.Params["busy"] != s.Busy {
			t.Fatalf("%s busy = %q, want %q", s.Module, initBlock.Params["busy"], s.Busy)
		}
	}

	// Export a representative SX127x, SX126x and SX1281 project from the
	// freshly re-opened .tilemcu and check that the Keil project and generated
	// firmware exist.
	for _, name := range []string{"Ra-01", "Ra-01S", "Ra-05", "Ra-11", "Ra-20"} {
		var spec loraPingPongSpec
		for _, s := range specs {
			if s.Module == name {
				spec = s
				break
			}
		}
		loaded, err := OpenProjectFile(filepath.Join(tmp, name+"_PingPong.tilemcu"))
		if err != nil {
			t.Fatalf("%s open: %v", name, err)
		}
		out := filepath.Join(tmp, "export_"+name)
		if _, err := ExportProject(loaded, out); err != nil {
			t.Fatalf("%s export: %v", name, err)
		}
		for _, rel := range []string{
			"MDK-ARM/" + strings.ReplaceAll(spec.Module, "-", "_") + "_PingPong.uvprojx",
			"Core/Src/main.c",
			"Core/Src/blocks.c",
			"drivers/" + strings.ToLower(strings.ReplaceAll(spec.Module, "-", "_")) + "_driver.h",
		} {
			if _, err := os.Stat(filepath.Join(out, rel)); err != nil {
				t.Fatalf("%s export missing %s: %v", name, rel, err)
			}
		}
		raw, _ := os.ReadFile(filepath.Join(out, "Core", "Src", "main.c"))
		if !strings.Contains(string(raw), "PingPong") {
			t.Fatalf("%s exported main.c missing PingPong banner", name)
		}
	}
}
