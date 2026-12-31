//go:build !js

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIRemapPinDryRunAndSave(t *testing.T) {
	p := testPinToolsTemplate(t)
	uses := collectPinUses(p)
	if len(uses) == 0 {
		t.Fatal("template should use at least one pin")
	}
	from := uses[0].Pin
	to := testFreeGPIOPin(t, p)
	dir := t.TempDir()
	src := filepath.Join(dir, "in.tilemcu")
	if _, _, err := SaveProjectFile(src, p); err != nil {
		t.Fatalf("save source project: %v", err)
	}

	code, out, errOut := runCLIForTest(t, "remap-pin", src, from, to, "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("remap dry-run failed: code=%d out=%s err=%s", code, out, errOut)
	}
	var preview struct {
		OK      bool `json:"ok"`
		Changes int  `json:"changes"`
		DryRun  bool `json:"dryRun"`
	}
	if err := json.Unmarshal([]byte(out), &preview); err != nil {
		t.Fatalf("parse preview json: %v\n%s", err, out)
	}
	if !preview.OK || !preview.DryRun || preview.Changes == 0 {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	dst := filepath.Join(dir, "out.tilemcu")
	code, out, errOut = runCLIForTest(t, "remap-pin", src, from, to, "--out", dst, "--json")
	if code != 0 {
		t.Fatalf("remap save failed: code=%d out=%s err=%s", code, out, errOut)
	}
	var saved struct {
		OK      bool   `json:"ok"`
		Output  string `json:"output"`
		Changes int    `json:"changes"`
	}
	if err := json.Unmarshal([]byte(out), &saved); err != nil {
		t.Fatalf("parse saved json: %v\n%s", err, out)
	}
	if !saved.OK || saved.Changes == 0 || saved.Output == "" {
		t.Fatalf("unexpected saved result: %+v", saved)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("output file missing: %v", err)
	}
	reloaded, err := cliLoadProject(dst)
	if err != nil {
		t.Fatalf("reload output: %v", err)
	}
	for _, u := range collectPinUses(reloaded) {
		if u.Pin == from {
			t.Fatalf("pin %s should be remapped in output file", from)
		}
	}
	orig, err := cliLoadProject(src)
	if err != nil {
		t.Fatalf("reload source: %v", err)
	}
	stillThere := false
	for _, u := range collectPinUses(orig) {
		if u.Pin == from {
			stillThere = true
			break
		}
	}
	if !stillThere {
		t.Fatalf("--out should not modify the source project")
	}
}

func TestCLITidyDryRun(t *testing.T) {
	p := testPinToolsTemplate(t)
	path := filepath.Join(t.TempDir(), "tidy.tilemcu")
	if _, _, err := SaveProjectFile(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}
	code, out, errOut := runCLIForTest(t, "tidy", path, "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("tidy dry-run failed: code=%d out=%s err=%s", code, out, errOut)
	}
	var res struct {
		OK             bool     `json:"ok"`
		DryRun         bool     `json:"dryRun"`
		LayoutRoutines []string `json:"layoutRoutines"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("parse tidy json: %v\n%s", err, out)
	}
	if !res.OK || !res.DryRun || len(res.LayoutRoutines) != len(p.Routines) {
		t.Fatalf("unexpected tidy result: %+v", res)
	}
}
