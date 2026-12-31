//go:build !js

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func saveDevTestProject(t *testing.T, p *Project, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".tilemcu")
	if err := SaveProjectFileDirect(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}
	return path
}

func newVariableRenameTestProject() *Project {
	p := NewProject("rename_demo", "STM32F103C8T6")
	r := p.Main()
	p.Variables = []VarDef{{Name: "temp_c", Type: "int", Init: "0"}}
	cond := p.AddBlock(r, "flow.if", 100, 100)
	if cond != nil {
		cond.Label = "温度判断"
		cond.Params["condition"] = "temp_c > 30"
	}
	show := p.AddBlock(r, "oled.show", 320, 100)
	if show != nil {
		show.Label = "显示温度"
		show.Params["text"] = "temp_c=%d"
		show.Params["args"] = "temp_c"
	}
	p.BusinessCode = "int cli_probe(void) { return temp_c; }\n"
	p.ExtraSources = map[string]string{"extra.c": "int extra_probe(void) { return temp_c; }\n"}
	p.ImportedFiles = map[string]string{"imported.c": "int imported_probe(void) { return temp_c; }\n"}
	return p
}

func TestCLICodeListAndExtract(t *testing.T) {
	p := NewDemoProject()
	path := saveDevTestProject(t, p, "code_demo")

	code, out, errOut := runCLIForTest(t, "code", path, "--list", "--json")
	if code != 0 {
		t.Fatalf("code --list code=%d err=%q out=%s", code, errOut, out)
	}
	var listRep cliCodeReport
	if err := json.Unmarshal([]byte(out), &listRep); err != nil {
		t.Fatalf("decode list report: %v\n%s", err, out)
	}
	if !listRep.OK || listRep.FileCount == 0 || len(listRep.Files) != listRep.FileCount {
		t.Fatalf("unexpected code list report: %+v", listRep)
	}
	foundMain := false
	for _, f := range listRep.Files {
		if f.Content != "" {
			t.Fatalf("--list should not include file contents: %+v", f)
		}
		if strings.HasSuffix(strings.ToLower(f.Path), "main.c") {
			foundMain = true
		}
	}
	if !foundMain {
		t.Fatalf("generated file list missing main.c: %+v", listRep.Files)
	}

	code, out, errOut = runCLIForTest(t, "code", path, "--file", "main.c", "--json")
	if code != 0 {
		t.Fatalf("code --file main.c code=%d err=%q out=%s", code, errOut, out)
	}
	var fileRep cliCodeReport
	if err := json.Unmarshal([]byte(out), &fileRep); err != nil {
		t.Fatalf("decode file report: %v\n%s", err, out)
	}
	if fileRep.Selected == "" || !strings.Contains(strings.ToLower(fileRep.Selected), "main.c") || !strings.Contains(fileRep.Content, "main") {
		t.Fatalf("unexpected selected code report: selected=%q contentLen=%d", fileRep.Selected, len(fileRep.Content))
	}
	// Text mode prints raw code only (no JSON wrapper).
	code, out, errOut = runCLIForTest(t, "code", path, "--file", "main.c")
	if code != 0 || strings.TrimSpace(out) == "" || strings.Contains(out, "\"fileCount\"") {
		t.Fatalf("code text output unexpected: code=%d err=%q out=%s", code, errOut, out)
	}
	code, _, _ = runCLIForTest(t, "code", path, "--file", "missing-file.c")
	if code == 0 {
		t.Fatalf("missing --file selector should fail")
	}
}

func TestCLISearchAndReplaceWithScopes(t *testing.T) {
	p := newVariableRenameTestProject()
	path := saveDevTestProject(t, p, "search_demo")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runCLIForTest(t, "search", path, "temp_c", "--json")
	if code != 0 {
		t.Fatalf("search code=%d err=%q out=%s", code, errOut, out)
	}
	var searchRep cliSearchReport
	if err := json.Unmarshal([]byte(out), &searchRep); err != nil {
		t.Fatalf("decode search report: %v\n%s", err, out)
	}
	kinds := map[string]bool{}
	for _, h := range searchRep.Hits {
		kinds[h.Kind] = true
	}
	if searchRep.Count == 0 || !kinds["block.param"] || !kinds["business"] || !kinds["source"] {
		t.Fatalf("search should hit blocks/code/sources: %+v", searchRep)
	}

	code, out, errOut = runCLIForTest(t, "search", path, "temp_c", "--no-sources", "--limit", "2", "--json")
	if code != 0 {
		t.Fatalf("search filtered code=%d err=%q out=%s", code, errOut, out)
	}
	var filtered cliSearchReport
	if err := json.Unmarshal([]byte(out), &filtered); err != nil {
		t.Fatal(err)
	}
	if filtered.Count > 2 || len(filtered.Hits) > 2 || !filtered.Truncated {
		t.Fatalf("limit/truncate mismatch: %+v", filtered)
	}
	for _, h := range filtered.Hits {
		if h.Kind == "source" {
			t.Fatalf("--no-sources should hide source hits: %+v", h)
		}
	}

	code, out, errOut = runCLIForTest(t, "replace", path, "temp_c", "temp_new", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("replace dry-run code=%d err=%q out=%s", code, errOut, out)
	}
	var dry cliReplaceReport
	if err := json.Unmarshal([]byte(out), &dry); err != nil {
		t.Fatalf("decode replace report: %v\n%s", err, out)
	}
	if !dry.DryRun || dry.Total == 0 || dry.Blocks == 0 || dry.Code == 0 || dry.Sources == 0 {
		t.Fatalf("unexpected dry-run replace report: %+v", dry)
	}
	afterDry, _ := os.ReadFile(path)
	if string(afterDry) != string(original) {
		t.Fatalf("--dry-run replace modified project file")
	}

	changedPath := filepath.Join(t.TempDir(), "blocks_only.tilemcu")
	code, out, errOut = runCLIForTest(t, "replace", path, "temp_c", "temp_new", "--blocks", "--out", changedPath, "--json")
	if code != 0 {
		t.Fatalf("replace blocks code=%d err=%q out=%s", code, errOut, out)
	}
	var blockRep cliReplaceReport
	if err := json.Unmarshal([]byte(out), &blockRep); err != nil {
		t.Fatal(err)
	}
	if blockRep.Blocks == 0 || blockRep.Code != 0 || blockRep.Sources != 0 || blockRep.OutputPath == "" {
		t.Fatalf("scope --blocks report mismatch: %+v", blockRep)
	}
	cp, err := OpenProjectFile(changedPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cp.BusinessCode, "temp_c") || !strings.Contains(cp.ExtraSources["extra.c"], "temp_c") {
		t.Fatalf("--blocks must not touch business code or sources")
	}
	foundChanged := false
	for _, b := range cp.Main().Blocks {
		if b != nil && strings.Contains(b.Params["condition"], "temp_new") {
			foundChanged = true
		}
	}
	if !foundChanged {
		t.Fatalf("--blocks did not update condition param")
	}
	origAgain, _ := os.ReadFile(path)
	if string(origAgain) != string(original) {
		t.Fatalf("--out replace modified source project")
	}
}

func TestCLIRenameVarSharedRulesAndSources(t *testing.T) {
	p := newVariableRenameTestProject()
	path := saveDevTestProject(t, p, "rename_src")
	original, _ := os.ReadFile(path)

	code, out, errOut := runCLIForTest(t, "rename-var", path, "temp_c", "temperature", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("rename-var dry-run code=%d err=%q out=%s", code, errOut, out)
	}
	var dry cliRenameVarReport
	if err := json.Unmarshal([]byte(out), &dry); err != nil {
		t.Fatalf("decode rename report: %v\n%s", err, out)
	}
	if !dry.DryRun || dry.Variables == 0 || dry.Params == 0 || dry.Code == 0 || dry.Sources == 0 || dry.Total != dry.Variables+dry.Params+dry.Code+dry.Sources {
		t.Fatalf("unexpected rename report: %+v", dry)
	}
	unchanged, _ := os.ReadFile(path)
	if string(unchanged) != string(original) {
		t.Fatalf("rename-var --dry-run modified project")
	}

	outPath := filepath.Join(t.TempDir(), "renamed.tilemcu")
	code, out, errOut = runCLIForTest(t, "rename-var", path, "temp_c", "temperature", "--sources", "--out", outPath, "--json")
	if code != 0 {
		t.Fatalf("rename-var code=%d err=%q out=%s", code, errOut, out)
	}
	var rep cliRenameVarReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.DryRun || rep.Total == 0 || rep.OutputPath == "" {
		t.Fatalf("unexpected rename result: %+v", rep)
	}
	rp, err := OpenProjectFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if rp.Variables[0].Name != "temperature" {
		t.Fatalf("variable table not renamed: %+v", rp.Variables)
	}
	if !strings.Contains(rp.BusinessCode, "temperature") || strings.Contains(rp.BusinessCode, "temp_c") {
		t.Fatalf("business code not renamed: %q", rp.BusinessCode)
	}
	if !strings.Contains(rp.ExtraSources["extra.c"], "temperature") {
		t.Fatalf("extra source not renamed: %q", rp.ExtraSources["extra.c"])
	}
	if !strings.Contains(rp.ImportedFiles["imported.c"], "temperature") {
		t.Fatalf("imported source should be renamed with --sources: %q", rp.ImportedFiles["imported.c"])
	}
	origAfter, _ := os.ReadFile(path)
	if string(origAfter) != string(original) {
		t.Fatalf("--out rename modified original project")
	}

	code, _, errOut = runCLIForTest(t, "rename-var", path, "temp_c", "temperature", "--out", outPath)
	if code != 0 {
		t.Fatalf("rename without --sources should succeed: %q", errOut)
	}
	rp2, err := OpenProjectFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rp2.ImportedFiles["imported.c"], "temperature") {
		t.Fatalf("imported source should stay untouched without --sources: %q", rp2.ImportedFiles["imported.c"])
	}

	code, _, errOut = runCLIForTest(t, "rename-var", path, "temp_c", "int", "--out", outPath+"_bad.tilemcu")
	if code == 0 || !strings.Contains(errOut, "变量名") {
		t.Fatalf("C keyword new name should be rejected: code=%d err=%q", code, errOut)
	}
}

func TestCLIAuditFixesOLEDHealth(t *testing.T) {
	p := NewProject("audit_oled", "STM32F103C8T6")
	r := p.Main()
	show := p.AddBlock(r, "oled.show", 200, 100)
	if show == nil {
		t.Fatal("oled.show block definition missing")
	}
	path := saveDevTestProject(t, p, "audit_oled")

	code, out, errOut := runCLIForTest(t, "audit", path, "--json")
	if code != 0 && code != 1 {
		t.Fatalf("audit unexpected exit code=%d err=%q out=%s", code, errOut, out)
	}
	var baseline cliAuditReport
	if err := json.Unmarshal([]byte(out), &baseline); err != nil {
		t.Fatalf("decode audit report: %v\n%s", err, out)
	}
	if baseline.IssueCount == 0 {
		t.Fatalf("OLED show without init/font should be flagged: %+v", baseline)
	}

	fixedPath := filepath.Join(t.TempDir(), "audit_oled_fixed.tilemcu")
	code, out, errOut = runCLIForTest(t, "audit", path, "--fix", "--out", fixedPath, "--json")
	if code != 0 && code != 1 {
		t.Fatalf("audit --fix code=%d err=%q out=%s", code, errOut, out)
	}
	var fixed cliAuditReport
	if err := json.Unmarshal([]byte(out), &fixed); err != nil {
		t.Fatalf("decode fixed audit report: %v\n%s", err, out)
	}
	if !fixed.Fixed || (fixed.StructuralFixes == 0 && len(fixed.PinFixes) == 0) {
		t.Fatalf("audit --fix should apply structural fixes: %+v", fixed)
	}
	if fixed.RemainingIssues >= baseline.IssueCount {
		t.Fatalf("audit --fix did not reduce issues: before=%d after=%d", baseline.IssueCount, fixed.RemainingIssues)
	}
	fp, err := OpenProjectFile(fixedPath)
	if err != nil {
		t.Fatalf("fixed project not saved: %v", err)
	}
	if remaining := AuditProject(fp); len(remaining) >= baseline.IssueCount {
		t.Fatalf("saved fixed project still has too many issues: before=%d after=%d", baseline.IssueCount, len(remaining))
	}
	// Dry-run must leave the original file untouched.
	before, _ := os.ReadFile(path)
	code, out, errOut = runCLIForTest(t, "audit", path, "--fix", "--dry-run", "--json")
	if code != 0 && code != 1 {
		t.Fatalf("audit --fix --dry-run code=%d err=%q out=%s", code, errOut, out)
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Fatalf("audit --fix --dry-run modified project file")
	}
}
