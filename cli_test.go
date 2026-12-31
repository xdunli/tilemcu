//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLIForTest(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, err bytes.Buffer
	code := runCLIWithIO(args, &out, &err)
	return code, out.String(), err.String()
}

func TestCLIHelpAndErrors(t *testing.T) {
	code, out, _ := runCLIForTest(t, "help")
	if code != 0 || !strings.Contains(out, "tilemcu export") || !strings.Contains(out, "templates") {
		t.Fatalf("help code=%d out=%q", code, out)
	}
	code, out, _ = runCLIForTest(t, "help", "export")
	if code != 0 || !strings.Contains(out, "--target") || !strings.Contains(out, "--list-targets") || !strings.Contains(out, "--zip") {
		t.Fatalf("help export code=%d out=%q", code, out)
	}
	code, _, errOut := runCLIForTest(t, "exprot")
	if code != 2 || !strings.Contains(errOut, "未知命令") {
		t.Fatalf("unknown command code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIForTest(t, "help", "not-a-command")
	if code != 2 || !strings.Contains(errOut, "未知命令") {
		t.Fatalf("help unknown code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIForTest(t, "templates", "--nope")
	if code != 2 || !strings.Contains(errOut, "未知选项") {
		t.Fatalf("bad flag code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIForTest(t, "new")
	if code != 2 || !strings.Contains(errOut, "缺少模板") {
		t.Fatalf("new missing template code=%d err=%q", code, errOut)
	}
}

func TestCLIHeadlessAndFilePathCompatibility(t *testing.T) {
	if code, _, _ := runCLIForTest(t, "--headless", "--port", "0"); code != -1 {
		t.Fatalf("--headless should keep legacy headless parser, got code=%d", code)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.tilemcu")
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCLIForTest(t, path); code != -1 {
		t.Fatalf("existing project path should open GUI, got code=%d", code)
	}
}

func TestCLITemplatesListAndJSON(t *testing.T) {
	code, out, errOut := runCLIForTest(t, "templates", "充电区", "--json")
	if code != 0 {
		t.Fatalf("templates json code=%d err=%q", code, errOut)
	}
	var items []cliTemplateInfo
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatalf("decode templates json: %v\n%s", err, out)
	}
	found := false
	for _, item := range items {
		if item.ID == "charging-zone-gas-warning" {
			found = true
			if item.Chip != "STM32F103C8T6" {
				t.Fatalf("charging-zone chip=%q", item.Chip)
			}
		}
	}
	if !found {
		t.Fatalf("charging-zone-gas-warning not found in %+v", items)
	}
	code, out, _ = runCLIForTest(t, "templates", "充电区")
	if code != 0 || !strings.Contains(out, "charging-zone-gas-warning") {
		t.Fatalf("templates text code=%d out=%q", code, out)
	}
	code, out, _ = runCLIForTest(t, "templates", "--category", TemplateCategoryBasics, "--json")
	if code != 0 {
		t.Fatalf("templates category code=%d", code)
	}
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatalf("decode category json: %v", err)
	}
	if len(items) == 0 {
		t.Fatalf("expected basics templates")
	}
	for _, item := range items {
		if item.Category != TemplateCategoryBasics {
			t.Fatalf("category filter leaked %+v", item)
		}
		if item.ID == "charging-zone-gas-warning" {
			t.Fatalf("category filter should not include charging-zone")
		}
	}
}

func TestCLINewInfoValidateExport(t *testing.T) {
	dir := t.TempDir()
	projectPath := filepath.Join(dir, "blink.tilemcu")

	code, out, errOut := runCLIForTest(t, "new", "blink", projectPath, "--json")
	if code != 0 {
		t.Fatalf("new blink code=%d err=%q", code, errOut)
	}
	var created cliProjectSummary
	if err := json.Unmarshal([]byte(out), &created); err != nil {
		t.Fatalf("decode new json: %v\n%s", err, out)
	}
	if created.Name != "blink" || created.Chip != "STM32F103C8T6" || created.Blocks == 0 {
		t.Fatalf("unexpected created summary: %+v", created)
	}
	p, err := OpenProjectFile(projectPath)
	if err != nil {
		t.Fatalf("exported project cannot be reopened: %v", err)
	}
	if p.Name != "blink" || p.Chip != "STM32F103C8T6" {
		t.Fatalf("reopened project name=%q chip=%q", p.Name, p.Chip)
	}

	// Refuse accidental overwrite, then allow explicit --force.
	if code, _, errOut := runCLIForTest(t, "new", "blink", projectPath); code != 1 || !strings.Contains(errOut, "--force") {
		t.Fatalf("overwrite guard code=%d err=%q", code, errOut)
	}
	if code, _, errOut := runCLIForTest(t, "new", "blink", projectPath, "--force"); code != 0 {
		t.Fatalf("force overwrite code=%d err=%q", code, errOut)
	}

	code, out, errOut = runCLIForTest(t, "info", projectPath, "--json")
	if code != 0 {
		t.Fatalf("info code=%d err=%q", code, errOut)
	}
	var info cliProjectSummary
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		t.Fatalf("decode info json: %v\n%s", err, out)
	}
	if info.Name != "blink" || info.Target == "" || info.TargetLabel == "" || info.Blocks != created.Blocks {
		t.Fatalf("unexpected info summary: %+v", info)
	}

	code, out, errOut = runCLIForTest(t, "validate", projectPath, "--json")
	if code != 0 {
		t.Fatalf("validate code=%d err=%q\n%s", code, errOut, out)
	}
	var vr cliValidateReport
	if err := json.Unmarshal([]byte(out), &vr); err != nil {
		t.Fatalf("decode validate json: %v\n%s", err, out)
	}
	if !vr.OK || vr.ErrorCount != 0 || vr.Generated == 0 {
		t.Fatalf("unexpected validate report: %+v", vr)
	}

	exportDir := filepath.Join(dir, "keil_out")
	code, out, errOut = runCLIForTest(t, "export", projectPath, exportDir, "--target", "keil", "--no-reports", "--json")
	if code != 0 {
		t.Fatalf("export code=%d err=%q", code, errOut)
	}
	var er cliExportReport
	if err := json.Unmarshal([]byte(out), &er); err != nil {
		t.Fatalf("decode export json: %v\n%s", err, out)
	}
	if !er.OK || er.Target != "keil" || er.FileCount == 0 || !strings.Contains(er.TargetLabel, "Keil") {
		t.Fatalf("unexpected export report: %+v", er)
	}
	if _, err := os.Stat(exportDir); err != nil {
		t.Fatalf("export dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, exportManifestFile)); err != nil {
		t.Fatalf("export manifest missing: %v", err)
	}

	code, out, errOut = runCLIForTest(t, "export", projectPath, filepath.Join(dir, "blink.zip"), "--target", "cmake", "--no-reports", "--json")
	if code != 0 {
		t.Fatalf("export zip code=%d err=%q", code, errOut)
	}
	var zr cliExportReport
	if err := json.Unmarshal([]byte(out), &zr); err != nil {
		t.Fatalf("decode zip export json: %v\n%s", err, out)
	}
	if !zr.OK || !zr.Archive || zr.FileCount == 0 {
		t.Fatalf("unexpected zip report: %+v", zr)
	}
	zipData, err := os.ReadFile(zr.Dest)
	if err != nil || len(zipData) < 4 || !bytes.Equal(zipData[:4], []byte{0x50, 0x4b, 0x03, 0x04}) {
		t.Fatalf("zip file invalid: err=%v bytes=%d", err, len(zipData))
	}

	code, _, errOut = runCLIForTest(t, "export", projectPath, filepath.Join(dir, "bad_out"), "--target", "not-a-target")
	if code != 2 || !strings.Contains(errOut, "不支持的导出目标") {
		t.Fatalf("invalid target code=%d err=%q", code, errOut)
	}

	code, out, errOut = runCLIForTest(t, "export", "--list-targets", "--json")
	if code != 0 {
		t.Fatalf("list targets code=%d err=%q", code, errOut)
	}
	var targets []cliExportTargetInfo
	if err := json.Unmarshal([]byte(out), &targets); err != nil {
		t.Fatalf("decode targets: %v", err)
	}
	seenKeil := false
	for _, target := range targets {
		if target.Key == "keil" {
			seenKeil = true
		}
	}
	if !seenKeil {
		t.Fatalf("keil target missing: %+v", targets)
	}
}

func TestCLIImportAndBuildValidation(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "main.c")
	if err := os.WriteFile(src, []byte("#include <stdint.h>\nvoid app_task(void) {}\nint main(void) { app_task(); for (;;) {} }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "imported.tilemcu")
	code, out, errOut := runCLIForTest(t, "import", src, "-o", outPath, "--json")
	if code != 0 {
		t.Fatalf("import source code=%d err=%q\n%s", code, errOut, out)
	}
	var ir cliImportReport
	if err := json.Unmarshal([]byte(out), &ir); err != nil {
		t.Fatalf("decode import json: %v\n%s", err, out)
	}
	if ir.Path == "" || ir.Chip == "" || ir.Summary.Name == "" {
		t.Fatalf("unexpected import report: %+v", ir)
	}
	if _, err := OpenProjectFile(outPath); err != nil {
		t.Fatalf("imported project unreadable: %v", err)
	}

	// Copying an existing .tilemcu through `import` keeps the project model.
	copied := filepath.Join(dir, "copied.tilemcu")
	code, _, errOut = runCLIForTest(t, "import", outPath, "-o", copied, "--name", "renamed")
	if code != 0 {
		t.Fatalf("import tilemcu code=%d err=%q", code, errOut)
	}
	if p, err := OpenProjectFile(copied); err != nil || p.Name != "renamed" {
		t.Fatalf("copied project name=%v err=%v", func() string {
			if p == nil {
				return ""
			}
			return p.Name
		}(), err)
	}

	code, _, errOut = runCLIForTest(t, "build", filepath.Join(dir, "missing.tilemcu"))
	if code != 1 || !strings.Contains(errOut, "无法读取工程文件") {
		t.Fatalf("build missing project code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIForTest(t, "build", outPath, "--compiler", "bogus")
	if code != 2 || !strings.Contains(errOut, "不支持的编译器") {
		t.Fatalf("build bad compiler code=%d err=%q", code, errOut)
	}
}

func TestCLIDoctorFlashToolsAndVersion(t *testing.T) {
	code, out, errOut := runCLIForTest(t, "version", "--json")
	if code != 0 {
		t.Fatalf("version code=%d err=%q", code, errOut)
	}
	var ver map[string]string
	if err := json.Unmarshal([]byte(out), &ver); err != nil || ver["version"] == "" || ver["os"] == "" {
		t.Fatalf("version json=%q err=%v", out, err)
	}
	code, out, errOut = runCLIForTest(t, "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor code=%d err=%q", code, errOut)
	}
	var doc cliDoctorReport
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.OS == "" || doc.Version == "" {
		t.Fatalf("doctor json=%q err=%v", out, err)
	}
	code, out, errOut = runCLIForTest(t, "flash", "--list-tools", "--json")
	if code != 0 {
		t.Fatalf("flash tools code=%d err=%q", code, errOut)
	}
	var tools []FlashTool
	if err := json.Unmarshal([]byte(out), &tools); err != nil {
		t.Fatalf("flash tools json=%q err=%v", out, err)
	}
}
