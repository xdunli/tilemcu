package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBLDCBlocksRegisteredAndRendered(t *testing.T) {
	defs := buildBlockDefs()
	byType := map[string]*BlockDef{}
	for _, d := range defs {
		byType[d.Type] = d
	}
	need := []string{
		"bldc.init", "bldc.hall_read", "bldc.encoder_init", "bldc.encoder_read",
		"bldc.sixstep_hall", "bldc.sixstep_sensorless", "bldc.sixstep_openloop",
		"bldc.sine_run", "bldc.esc_throttle", "bldc.align", "bldc.stop",
		"bldc.foc_config", "bldc.foc_calibrate", "bldc.foc_pid", "bldc.foc_align",
		"bldc.foc_sensorless_tune", "bldc.hfi_step", "bldc.foc_run",
	}
	for _, typ := range need {
		d := byType[typ]
		if d == nil {
			t.Fatalf("missing block %s", typ)
		}
		if d.Category != CatMotor {
			t.Fatalf("%s category = %q, want %q", typ, d.Category, CatMotor)
		}
	}
	if BlockDefByType("bldc.foc_run").Params == nil {
		t.Fatal("bldc.foc_run params missing")
	}

	p := NewProject("bldc_test", "STM32F103C8T6")
	r := p.Main()
	seq := []string{
		"bldc.init", "bldc.hall_read", "bldc.encoder_init", "bldc.encoder_read",
		"bldc.esc_throttle", "bldc.align", "bldc.sixstep_hall", "bldc.sixstep_sensorless",
		"bldc.sixstep_openloop", "bldc.sine_run", "bldc.foc_config", "bldc.foc_calibrate",
		"bldc.foc_pid", "bldc.foc_align", "bldc.foc_sensorless_tune", "bldc.hfi_step",
		"bldc.foc_run", "bldc.stop",
	}
	var prev *Block
	for _, typ := range seq {
		b := p.AddBlock(r, typ, 0, 0)
		if b == nil {
			t.Fatalf("AddBlock(%s) returned nil", typ)
		}
		if prev != nil {
			p.AddEdge(r, prev.ID, "out", b.ID, "in")
		}
		prev = b
	}
	gen := GenerateProject(p)
	files := map[string]string{}
	for _, f := range gen.Files {
		files[f.Path] = f.Content
	}
	for _, path := range []string{"Core/Inc/tile_bldc.h", "Core/Src/tile_bldc.c"} {
		if strings.TrimSpace(files[path]) == "" {
			t.Fatalf("missing generated runtime %s", path)
		}
	}
	mainC := files["Core/Src/main.c"]
	if mainC == "" {
		mainC = files["Src/main.c"]
	}
	joined := mainC
	for path, content := range files {
		if strings.HasSuffix(path, "main.c") || path == "Core/Src/blocks.c" || path == "Src/blocks.c" || path == "Src/app_blocks.c" {
			joined += "\n" + content
		}
	}
	for _, want := range []string{
		"tile_bldc_init(0, &bldc_cfg_",
		"tile_bldc_hall_read(",
		"tile_bldc_encoder_init(",
		"tile_bldc_encoder_update(0,",
		"tile_bldc_esc_write(",
		"tile_bldc_align(0,",
		"tile_bldc_sixstep_hall(0,",
		"tile_bldc_sixstep_sensorless(0,",
		"tile_bldc_sixstep_openloop(0,",
		"tile_bldc_sine_step(0,",
		"tile_bldc_foc_config(0,",
		"tile_bldc_foc_calibrate(0,",
		"tile_bldc_foc_pid(0,",
		"tile_bldc_foc_align(0,",
		"tile_bldc_foc_sensorless_tune(0,",
		"tile_bldc_hfi_step(0,",
		"tile_bldc_foc_step(0,",
		"tile_bldc_stop(0,",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("generated code missing %q", want)
		}
	}
	if !strings.Contains(files["Core/Inc/blocks.h"], `#include "tile_bldc.h"`) &&
		!strings.Contains(files["Include/blocks.h"], `#include "tile_bldc.h"`) {
		t.Error("blocks header missing tile_bldc.h include")
	}
}

func TestBLDCHostCompileAndRun(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	p := NewProject("bldc_host", "STM32F103C8T6")
	r := p.Main()
	seq := []string{
		"bldc.init", "bldc.hall_read", "bldc.encoder_init", "bldc.encoder_read",
		"bldc.esc_throttle", "bldc.align", "bldc.sixstep_hall", "bldc.sixstep_sensorless",
		"bldc.sixstep_openloop", "bldc.sine_run", "bldc.foc_config", "bldc.foc_calibrate",
		"bldc.foc_pid", "bldc.foc_align", "bldc.foc_sensorless_tune", "bldc.hfi_step",
		"bldc.foc_run", "bldc.stop",
	}
	var prev *Block
	for _, typ := range seq {
		b := p.AddBlock(r, typ, 0, 0)
		if prev != nil {
			p.AddEdge(r, prev.ID, "out", b.ID, "in")
		}
		prev = b
	}
	gp := GenerateProject(p)
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "bldc_sim.exe")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "Core/Src/tile_bldc.c", "-o", out}
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("host compile failed: %v\n%s", err, string(dump))
	}
	run := exec.Command(out)
	run.Dir = dir
	if dump, err := run.CombinedOutput(); err != nil {
		t.Fatalf("host run failed: %v\n%s", err, string(dump))
	}
}

func TestBLDCRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	for _, chip := range []string{"STM32F103C8T6", "STM32F407VGT6"} {
		t.Run(chip, func(t *testing.T) {
			p := NewProject("bldc_compile", chip)
			r := p.Main()
			seq := []string{
				"bldc.init", "bldc.hall_read", "bldc.encoder_init", "bldc.encoder_read",
				"bldc.esc_throttle", "bldc.align", "bldc.sixstep_hall", "bldc.sixstep_sensorless",
				"bldc.sixstep_openloop", "bldc.sine_run", "bldc.foc_config", "bldc.foc_calibrate",
				"bldc.foc_pid", "bldc.foc_align", "bldc.foc_sensorless_tune", "bldc.hfi_step",
				"bldc.foc_run", "bldc.stop",
			}
			var prev *Block
			for _, typ := range seq {
				b := p.AddBlock(r, typ, 0, 0)
				if prev != nil {
					p.AddEdge(r, prev.ID, "out", b.ID, "in")
				}
				prev = b
			}
			p.Settings.TargetPlatform = "makefile"
			gen := GenerateProjectForTarget(p)
			if !gen.RealSDK {
				t.Fatalf("expected real SDK project, warnings=%v", gen.Warnings)
			}
			dir := t.TempDir()
			writeGeneratedProject(t, dir, gen)
			env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd := exec.Command(makeTool, "-j4")
			cmd.Dir = dir
			cmd.Env = env
			if dump, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("real export build failed: %v\n%s", err, string(dump))
			}
		})
	}
}
