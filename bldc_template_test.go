//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestSyncBLDCTemplateAssets writes the BLDC template graphs into
// assets/lazy/project_templates.json. Run with TILEMCU_SYNC_BLDC_TEMPLATES=1,
// then run TestSyncProjectTemplateCatalogChunk to refresh the catalog.
func TestSyncBLDCTemplateAssets(t *testing.T) {
	if os.Getenv("TILEMCU_SYNC_BLDC_TEMPLATES") != "1" {
		t.Skip("set TILEMCU_SYNC_BLDC_TEMPLATES=1 to write BLDC template graphs")
	}
	path := filepath.Join("assets", "lazy", "project_templates.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	payload := map[string]string{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	for id, build := range bldcPresetBuilders {
		p := build()
		if p == nil || p.Chip == "" || len(p.Main().Blocks) == 0 {
			t.Fatalf("template %s build failed", id)
		}
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("marshal %s: %v", id, err)
		}
		payload[id] = string(data)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		t.Fatalf("encode payload: %v", err)
	}
	if err := os.WriteFile(path, bytes.TrimSpace(buf.Bytes()), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	t.Logf("wrote %d BLDC templates to %s", len(bldcPresetBuilders), path)
}

func TestBLDCTemplatesExistAndGenerate(t *testing.T) {
	ids := []string{
		"bldc-sixstep-hall-2212", "bldc-sixstep-sensorless-2212", "bldc-sine-vf-2212",
		"bldc-foc-encoder-speed-f407", "bldc-foc-encoder-position-f407",
		"bldc-foc-sensorless-hfi-f407", "bldc-esc-throttle-2212",
	}
	for _, id := range ids {
		tpl := TemplateByID(id)
		if tpl == nil {
			t.Fatalf("template metadata missing: %s", id)
		}
		p := tpl.Build()
		if p == nil || len(p.Main().Blocks) == 0 {
			t.Fatalf("template build failed: %s", id)
		}
		gp := GenerateProject(p)
		if len(gp.Files) == 0 {
			t.Fatalf("template generated no files: %s", id)
		}
		foundLib := false
		for _, f := range gp.Files {
			if f.Path == "Core/Src/tile_bldc.c" || f.Path == "Core/Inc/tile_bldc.h" {
				foundLib = true
			}
		}
		if !foundLib {
			t.Fatalf("template %s did not generate tile_bldc runtime", id)
		}
	}
}

func TestBLDCTemplateRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" || func() bool { _, err := os.Stat(arm); return err != nil }() {
		t.Skip("arm-none-eabi-gcc or make not available")
	}
	ids := []string{
		"bldc-sixstep-hall-2212", "bldc-sixstep-sensorless-2212", "bldc-sine-vf-2212",
		"bldc-foc-encoder-speed-f407", "bldc-foc-encoder-position-f407",
		"bldc-foc-sensorless-hfi-f407", "bldc-esc-throttle-2212",
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			tpl := TemplateByID(id)
			if tpl == nil {
				t.Fatalf("missing template %s", id)
			}
			p := tpl.Build()
			if p == nil {
				t.Fatalf("template %s build failed", id)
			}
			p.Settings.TargetPlatform = "makefile"
			gen := GenerateProjectForTarget(p)
			if !gen.RealSDK {
				t.Fatalf("template %s not real SDK, warnings=%v", id, gen.Warnings)
			}
			dir := t.TempDir()
			writeGeneratedProject(t, dir, gen)
			env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd := exec.Command(makeTool, "-j4")
			cmd.Dir = dir
			cmd.Env = env
			if dump, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("template %s build failed: %v\n%s", id, err, string(dump))
			}
		})
	}
}
