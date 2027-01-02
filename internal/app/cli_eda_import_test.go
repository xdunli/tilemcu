//go:build !js

package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIImportEDAStandardJSONFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SCH_charge_board.json"), easyedaStdTestProjectJSON(t), 0o644); err != nil {
		t.Fatalf("write easyeda fixture: %v", err)
	}
	outPath := filepath.Join(t.TempDir(), "nested", "output", "charge-board.tilemcu")
	var stdout, stderr bytes.Buffer
	code := runCLIWithIO([]string{"import", dir, "-o", outPath, "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("cli import EDA failed: code=%d stderr=%s", code, stderr.String())
	}
	var rep cliImportReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("parse import json: %v\n%s", err, stdout.String())
	}
	if rep.Chip != "STM32F103C8T6" {
		t.Errorf("chip = %q, want STM32F103C8T6", rep.Chip)
	}
	if !strings.Contains(rep.Mode, "嘉立创EDA") {
		t.Errorf("mode = %q, want 嘉立创EDA报告", rep.Mode)
	}
	if rep.Blocks == 0 {
		t.Errorf("blocks = 0, want generated initialization blocks")
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output project missing: %v", err)
	}
	p, err := OpenProjectFile(outPath)
	if err != nil {
		t.Fatalf("open saved project: %v", err)
	}
	if p.Chip != "STM32F103C8T6" || p.ImportedFrom != "嘉立创EDA工程" {
		t.Errorf("saved project chip/importedFrom = %q/%q", p.Chip, p.ImportedFrom)
	}
	if p.Main() == nil || len(p.Main().Blocks) == 0 {
		t.Error("saved project has no generated main blocks")
	}
}

func TestCLIImportSingleEDAFile(t *testing.T) {
	jsonPath := filepath.Join(t.TempDir(), "SCH_single.json")
	if err := os.WriteFile(jsonPath, easyedaStdTestProjectJSON(t), 0o644); err != nil {
		t.Fatalf("write easyeda json: %v", err)
	}
	kicadPath := filepath.Join(t.TempDir(), "single.kicad_sch")
	if err := os.WriteFile(kicadPath, []byte(kicadTestSchematic()), 0o644); err != nil {
		t.Fatalf("write kicad sch: %v", err)
	}
	for _, tc := range []struct {
		name     string
		input    string
		wantMode string
	}{
		{"standard-json", jsonPath, "嘉立创EDA工程"},
		{"kicad-sch", kicadPath, "KiCad工程"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(t.TempDir(), tc.name+".tilemcu")
			var stdout, stderr bytes.Buffer
			code := runCLIWithIO([]string{"import", tc.input, "-o", outPath, "--json"}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("single file import failed: code=%d stderr=%s", code, stderr.String())
			}
			var rep cliImportReport
			if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
				t.Fatalf("parse import json: %v\n%s", err, stdout.String())
			}
			if rep.Mode != tc.wantMode || rep.Chip != "STM32F103C8T6" || rep.Blocks == 0 {
				t.Errorf("report = mode %q chip %q blocks %d", rep.Mode, rep.Chip, rep.Blocks)
			}
			if _, err := os.Stat(outPath); err != nil {
				t.Errorf("saved project missing: %v", err)
			}
		})
	}
}

func TestCLIImportKiCadFolderAndAnalyzeJSONOut(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "demo.kicad_sch"), []byte(kicadTestSchematic()), 0o644); err != nil {
		t.Fatalf("write kicad fixture: %v", err)
	}
	outPath := filepath.Join(t.TempDir(), "nested", "kicad-demo.tilemcu")
	var stdout, stderr bytes.Buffer
	code := runCLIWithIO([]string{"import", dir, "-o", outPath, "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("cli import KiCad failed: code=%d stderr=%s", code, stderr.String())
	}
	var rep cliImportReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("parse import json: %v\n%s", err, stdout.String())
	}
	if rep.Chip != "STM32F103C8T6" || rep.Mode != "KiCad工程" {
		t.Errorf("chip/mode = %q/%q, want STM32F103C8T6 / KiCad工程", rep.Chip, rep.Mode)
	}
	if rep.Blocks == 0 {
		t.Error("KiCad import generated no blocks")
	}

	reportPath := filepath.Join(t.TempDir(), "reports", "deep", "kicad-plan.json")
	stdout.Reset()
	stderr.Reset()
	code = cliRunJLC([]string{"analyze", dir, "--json", "--out", reportPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("cli eda analyze failed: code=%d stderr=%s", code, stderr.String())
	}
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	var payload struct {
		OK     bool   `json:"ok"`
		Plan   any    `json:"plan"`
		Report string `json:"report"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse json report: %v", err)
	}
	if !payload.OK || payload.Plan == nil || payload.Report == "" {
		t.Errorf("json report payload incomplete: %+v", payload)
	}
}
