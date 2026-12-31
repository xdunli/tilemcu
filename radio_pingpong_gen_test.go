package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRadioPingPongProjectsRoundTrip(t *testing.T) {
	specs := RadioPingPongSpecs()
	if len(specs) != 6 {
		t.Fatalf("expected 6 2.4G/RF433 modules, got %d", len(specs))
	}
	tmp := t.TempDir()
	for _, s := range specs {
		p := buildRadioPingPongProject(s, true)
		slave := buildRadioPingPongProject(s, false)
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
		main := p.Routines[0]
		if len(main.Blocks) < 25 || len(main.Edges) < 25 {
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
		var initBlock *Block
		for _, b := range lm.Blocks {
			if b.Type == "module.init" {
				initBlock = b
			}
		}
		if initBlock == nil {
			t.Fatalf("%s missing module.init after open", s.Module)
		}
		if initBlock.Params["module"] != s.Module {
			t.Fatalf("%s module param = %q", s.Module, initBlock.Params["module"])
		}
		if initBlock.Params["cs"] != s.CS || initBlock.Params["irq"] != s.IRQ {
			t.Fatalf("%s pin params mismatch: %+v", s.Module, initBlock.Params)
		}
		if s.Family == "2.4G" && initBlock.Params["ce"] != s.CE {
			t.Fatalf("%s ce = %q, want %q", s.Module, initBlock.Params["ce"], s.CE)
		}
		if s.Family == "RF433" && initBlock.Params["rst_n"] != s.RST {
			t.Fatalf("%s rst_n = %q, want %q", s.Module, initBlock.Params["rst_n"], s.RST)
		}
	}

	for _, name := range []string{"SI24R1", "CI24R1", "Ai-SG01-P"} {
		var spec radioPingPongSpec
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
		base := strings.ReplaceAll(spec.Module, "-", "_")
		for _, rel := range []string{
			"MDK-ARM/" + base + "_PingPong.uvprojx",
			"Core/Src/main.c",
			"Core/Src/blocks.c",
			"drivers/" + strings.ToLower(base) + "_driver.h",
		} {
			if _, err := os.Stat(filepath.Join(out, rel)); err != nil {
				t.Fatalf("%s export missing %s: %v", name, rel, err)
			}
		}
		raw, _ := os.ReadFile(filepath.Join(out, "drivers", strings.ToLower(base)+"_driver.h"))
		h := string(raw)
		if !strings.Contains(h, "PingPong") && !strings.Contains(h, "nRF24") && !strings.Contains(h, "PAN3120") {
			t.Fatalf("%s exported driver missing expected protocol header", name)
		}
		switch name {
		case "SI24R1":
			if !strings.Contains(h, "__P___g_ci24 = 0") && !strings.Contains(h, "g_ci24 = 0") {
				t.Fatalf("SI24R1 must not use CI24R1 private commands")
			}
		case "CI24R1":
			if !strings.Contains(h, "0x74") || !strings.Contains(h, "0x70") || !strings.Contains(h, "0x71") {
				t.Fatalf("CI24R1 driver missing SELSPI/CE_ON/CE_OFF commands")
			}
		case "Ai-SG01-P":
			if !strings.Contains(h, "g_has_gc1131 = 1") || !strings.Contains(h, "0x53A") || !strings.Contains(h, "90D9") {
				t.Fatalf("Ai-SG01-P driver missing GC1131 or PAN3120 init sequence")
			}
		}
	}
}