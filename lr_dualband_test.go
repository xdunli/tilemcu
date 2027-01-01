package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLR11xxLR20xxModuleSupport(t *testing.T) {
	want := map[string]struct {
		chip    string
		profile string
		freq    string
	}{
		"Ra-11":  {"LR1121", "lr1121", "470"},
		"Ra-11H": {"LR1121", "lr1121", "860"},
		"Ra-20":  {"LR2021", "lr2021", "470"},
		"Ra-20H": {"LR2021", "lr2021", "860"},
	}
	for name, w := range want {
		m := ModuleByName(name)
		if m == nil {
			t.Fatalf("module %s missing from catalog", name)
		}
		if m.Chip != w.chip || m.Profile != w.profile || !strings.Contains(m.Frequency, w.freq) {
			t.Fatalf("%s spec = %+v", name, m)
		}
		s := loraPingPongSpecByName(name)
		if s.Module == "" {
			t.Fatalf("%s missing from ping-pong specs", name)
		}
		if s.CS != "PA4" || s.IRQ != "PB1" || s.RST != "PB14" || s.Busy != "PA0" {
			t.Fatalf("%s pins = %+v", name, s)
		}
	}
	aliases := map[string]string{
		"ra-11": "Ra-11", "ra-11h": "Ra-11H", "lr1121": "Ra-11", "lr11xx": "Ra-11",
		"ra-20": "Ra-20", "ra-20h": "Ra-20H", "lr2021": "Ra-20", "lr20xx": "Ra-20",
	}
	for in, out := range aliases {
		if got := resolveAIModuleHint(in, "lora"); got != out {
			t.Fatalf("resolveAIModuleHint(%q) = %q, want %q", in, got, out)
		}
	}
}

func loraPingPongSpecByName(name string) loraPingPongSpec {
	for _, s := range LoRaPingPongSpecs() {
		if s.Module == name {
			return s
		}
	}
	return loraPingPongSpec{}
}

func TestLR11xxLR20xxPingPongHostCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	for _, name := range []string{"Ra-11", "Ra-11H", "Ra-20", "Ra-20H"} {
		spec := loraPingPongSpecByName(name)
		p := BuildLoRaPingPongProject(spec)
		gp := GenerateProject(p)
		dir := t.TempDir()
		writeGeneratedProject(t, dir, gp)
		out := filepath.Join(dir, "lora_sim.exe")
		cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
			"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out)
		cmd.Dir = dir
		if dump, err := cmd.CombinedOutput(); err != nil {
			msg := string(dump)
			if len(msg) > 6000 {
				msg = msg[:6000]
			}
			t.Fatalf("%s host compile failed: %v\n%s", name, err, msg)
		}
		var header string
		for _, f := range gp.Files {
			if strings.HasPrefix(f.Path, "drivers/") && strings.HasSuffix(f.Path, "_driver.h") {
				header += f.Content
			}
		}
		if spec.Chip == "LR1121" && (!strings.Contains(header, "0x020B") || !strings.Contains(header, "0x022B")) {
			t.Fatalf("%s LR1121 driver missing expected opcodes", name)
		}
		if spec.Chip == "LR2021" && (!strings.Contains(header, "0x0220") || !strings.Contains(header, "0x0227")) {
			t.Fatalf("%s LR2021 driver missing expected opcodes", name)
		}
	}
}

func TestLR11xxLR20xxMultiInstanceHostCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	p := NewProject("lr-dual-multi", "STM32F103C8T6")
	main := p.Main()
	for _, item := range []struct {
		module string
		inst   string
	}{{"Ra-11", "node_a1"}, {"Ra-11", "node_a2"}, {"Ra-20", "node_b1"}, {"Ra-20", "node_b2"}} {
		b := p.AddBlock(main, "module.init", 0, 0)
		b.Params["module"] = item.module
		b.Params["instance"] = item.inst
		b.Params["cs"] = "PA4"
		b.Params["irq"] = "PB1"
		b.Params["rst_n"] = "PB14"
		b.Params["busy"] = "PA0"
	}
	gp := GenerateProject(p)
	var all strings.Builder
	for _, f := range gp.Files {
		all.WriteString(f.Path + "\n" + f.Content + "\n")
	}
	text := all.String()
	for _, want := range []string{
		"tilemcu_lora_init(\"node_a1\", 3,",
		"tilemcu_lora_init(\"node_a2\", 3,",
		"tilemcu_lora_init(\"node_b1\", 4,",
		"tilemcu_lora_init(\"node_b2\", 4,",
		"tilemcu_lora_lr_probe",
		"tilemcu_lora_lr_send",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("multi LR generated code missing %q", want)
		}
	}
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "lr_multi_sim.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		msg := string(dump)
		if len(msg) > 6000 {
			msg = msg[:6000]
		}
		t.Fatalf("multi LR host compile failed: %v\n%s", err, msg)
	}
}
