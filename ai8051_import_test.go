package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImportRealAI8051UProject regression-tests importing a real Keil C51
// firmware tree: every user C file/function must be recognized (including the
// large AT firmware and its Firmware_App entry), extras must survive export,
// and the generated wrapper must not redefine imported functions.
func TestImportRealAI8051UProject(t *testing.T) {
	root := `D:\Ai-Thinker-RF433-Driver\Ai-SG01-P\AI8051U-Single-Carrier`
	if _, err := os.Stat(root); err != nil {
		t.Skip("AI8051U sample project not present")
	}
	p, rep, err := ImportProjectFromFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Chip != "STC8051U" {
		t.Fatalf("chip = %q, want STC8051U", rep.Chip)
	}
	if rep.FilesKept < 30 || rep.Functions < 300 {
		t.Fatalf("incomplete import: files=%d funcs=%d", rep.FilesKept, rep.Functions)
	}
	have := map[string]bool{}
	for _, r := range p.Routines {
		have[r.Name] = true
	}
	for _, name := range []string{"Firmware_App", "AT_Command_Process", "PAN312x_Get_Gpio_Mode"} {
		if !have[name] {
			t.Errorf("missing routine %s", name)
		}
	}
	// The main routine must call the imported Firmware_App symbol, not raw code.
	mainRoutine := p.Main()
	if mainRoutine == nil {
		t.Fatal("project has no main routine")
	}
	joined := ""
	for _, b := range mainRoutine.Blocks {
		joined += " " + b.Label + " " + b.Params["code"] + " " + b.Params["text"] + " " + b.Params["name"]
		for _, v := range b.Params {
			joined += " " + v
		}
	}
	if !strings.Contains(joined, "Firmware_App") {
		t.Errorf("main routine does not reference Firmware_App: %q", joined)
	}
	if !strings.Contains(p.BusinessCode, "Firmware_App") {
		t.Errorf("main file-scope preamble not preserved in BusinessCode: %q", p.BusinessCode)
	}
	if strings.Contains(p.BusinessCode, "void main(void);") {
		t.Errorf("BusinessCode must drop conflicting main prototype")
	}
	if len(p.Settings.IncludePaths) < 5 {
		t.Errorf("include paths lost: %v", p.Settings.IncludePaths)
	}
	p.ExtraSources = map[string]string{"extra/user_added.c": "int user_added(void){return 7;}\n"}
	dest := t.TempDir()
	res, err := ExportProject(p, dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("unexpected export warnings: %v", res.Warnings)
	}
	if res.Preserved < 30 {
		t.Errorf("preserved files = %d", res.Preserved)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "extra", "user_added.c")); err != nil || !strings.Contains(string(b), "user_added") {
		t.Errorf("extra source not exported: %v", err)
	}
	for _, f := range []string{
		"Source/firmware/at_command_firmware.c",
		"Source/main.c",
		"AI8051U-AISG01.uvproj",
	} {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(f))); err != nil {
			t.Errorf("original file missing after export: %s", f)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "TileMCU", "MDK-ARM", "AI8051U-Single-Carrier.uvprojx")); err == nil {
		t.Errorf("C51 project must not generate a bogus ARM uvprojx")
	}
	mainSrc, err := os.ReadFile(filepath.Join(dest, "TileMCU", "Core", "Src", "main.c"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mainSrc), "Firmware_App") {
		t.Errorf("generated main.c does not call Firmware_App:\n%s", mainSrc)
	}
	blocksSrc, err := os.ReadFile(filepath.Join(dest, "TileMCU", "Core", "Src", "blocks.c"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blocksSrc), "Firmware_App(") {
		t.Errorf("blocks.c must not redefine imported Firmware_App")
	}
	if len(blocksSrc) > 4000 {
		t.Errorf("blocks.c unexpectedly large (%d bytes); imported bodies should not be duplicated", len(blocksSrc))
	}
	p.ExportDir = dest
	if err := os.WriteFile(filepath.Join(dest, "sentinel.txt"), []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}
	cr := CompileProject(p, "auto")
	if findCompiler("c51") == nil {
		if cr.OutputDir != "" || cr.Errors != 0 || len(cr.Skipped) == 0 || !strings.Contains(cr.Message, "未改动") {
			t.Errorf("unexpected compile result without C51: %+v", cr)
		}
		c51 := false
		for _, s := range cr.Skipped {
			if s == "c51-compiler" {
				c51 = true
			}
		}
		if !c51 {
			t.Errorf("C51 project should skip host gcc when C51 missing: skipped=%v", cr.Skipped)
		}
	} else {
		if !cr.OK || cr.Toolchain != "c51" || cr.Errors != 0 || len(cr.Firmware) == 0 {
			t.Errorf("expected real Keil C51 build to succeed: %+v", cr)
		}
		if cr.OutputDir == dest || strings.HasPrefix(cr.OutputDir, dest) {
			t.Errorf("C51 build output must stay outside export dir: %q", cr.OutputDir)
		}
	}

	// Compile must not overwrite or delete files in the user's export dir.
	if b, err := os.ReadFile(filepath.Join(dest, "sentinel.txt")); err != nil || string(b) != "keep-me" {
		t.Errorf("compile touched export dir sentinel: %v %q", err, b)
	}
	if after, err := os.ReadFile(filepath.Join(dest, "TileMCU", "Core", "Src", "main.c")); err != nil || string(after) != string(mainSrc) {
		t.Errorf("compile modified exported main.c: %v", err)
	}
}
