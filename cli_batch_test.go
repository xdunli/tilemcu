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

func runCLIBatchForTest(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, err bytes.Buffer
	code := runCLIWithIO(args, &out, &err)
	return code, out.String(), err.String()
}
func cliBatchTestWriteBlink(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLIBatchForTest(t, "new", "blink", path, "--force", "--json")
	if code != 0 {
		t.Fatalf("new blink failed code=%d out=%q err=%q", code, out, errOut)
	}
}

func cliBatchDecodeReport(t *testing.T, out string) cliBatchReport {
	t.Helper()
	var rep cliBatchReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode batch json: %v\n%s", err, out)
	}
	return rep
}

func TestCLIBatchHelpAndUsage(t *testing.T) {
	code, out, _ := runCLIBatchForTest(t, "help", "batch")
	if code != 0 || !strings.Contains(out, "batch <validate|fix|export|build>") || !strings.Contains(out, "--jobs") {
		t.Fatalf("help batch code=%d out=%q", code, out)
	}
	code, out, _ = runCLIBatchForTest(t, "help")
	if code != 0 || !strings.Contains(out, "batch") {
		t.Fatalf("root help should list batch: code=%d", code)
	}
	code, _, errOut := runCLIBatchForTest(t, "batch")
	if code != 2 || !strings.Contains(errOut, "缺少批处理动作") {
		t.Fatalf("batch without action code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIBatchForTest(t, "batch", "nope")
	if code != 2 || !strings.Contains(errOut, "不支持的批处理动作") {
		t.Fatalf("batch bad action code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIBatchForTest(t, "batch", "validate", ".", "--jobs", "0")
	if code != 2 || !strings.Contains(errOut, "--jobs") {
		t.Fatalf("batch bad jobs code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIBatchForTest(t, "batch", "export", ".")
	if code != 2 || !strings.Contains(errOut, "--out") {
		t.Fatalf("batch export without out code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIBatchForTest(t, "batch", "export", ".", "--out", "x.zip")
	if code != 2 || !strings.Contains(errOut, "--zip") {
		t.Fatalf("batch export zip out guard code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLIBatchForTest(t, "batch", "validate", ".", "--target", "keil")
	if code != 2 || !strings.Contains(errOut, "batch export") {
		t.Fatalf("batch target guard code=%d err=%q", code, errOut)
	}
}

func TestCLIBatchValidateDirectoryJSON(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a", "blink.tilemcu")
	b := filepath.Join(root, "b", "nested", "copy.tilemcu")
	cliBatchTestWriteBlink(t, a)
	cliBatchTestWriteBlink(t, b)
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("ignored"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Hidden/cache folders are not scanned.
	cliBatchTestWriteBlink(t, filepath.Join(root, ".git", "ignored.tilemcu"))

	code, out, errOut := runCLIBatchForTest(t, "batch", "validate", root, "--jobs", "2", "--json")
	if code != 0 {
		t.Fatalf("batch validate code=%d out=%s err=%q", code, out, errOut)
	}
	rep := cliBatchDecodeReport(t, out)
	if !rep.OK || rep.Action != "validate" || rep.Total != 2 || rep.Passed != 2 || rep.Failed != 0 {
		t.Fatalf("unexpected batch report: %+v", rep)
	}
	if rep.Jobs != 2 || len(rep.Items) != 2 {
		t.Fatalf("jobs/items mismatch: %+v", rep)
	}
	if !strings.HasSuffix(rep.Items[0].Path, filepath.Join("a", "blink.tilemcu")) || !strings.HasSuffix(rep.Items[1].Path, filepath.Join("b", "nested", "copy.tilemcu")) {
		t.Fatalf("items not sorted or wrong paths: %+v", rep.Items)
	}
	for _, item := range rep.Items {
		if !item.OK || item.Status != "ok" || item.ErrorCount != 0 || item.Generated == 0 || item.Name == "" || item.Chip == "" {
			t.Fatalf("unexpected item: %+v", item)
		}
	}

	// Text mode prints a readable summary.
	code, out, _ = runCLIBatchForTest(t, "batch", "validate", root)
	if code != 0 || !strings.Contains(out, "批量校验完成：共 2 个工程，通过 2 个，失败 0 个") {
		t.Fatalf("batch text code=%d out=%s", code, out)
	}

	// Glob input works as well.
	code, out, errOut = runCLIBatchForTest(t, "batch", "validate", filepath.Join(root, "a", "*.tilemcu"), "--json")
	if code != 0 {
		t.Fatalf("batch glob code=%d err=%q", code, errOut)
	}
	if rep = cliBatchDecodeReport(t, out); rep.Total != 1 {
		t.Fatalf("glob report total=%d", rep.Total)
	}
}

func TestCLIBatchValidateFailuresAndFailFast(t *testing.T) {
	root := t.TempDir()
	bad := filepath.Join(root, "a_bad.tilemcu")
	good := filepath.Join(root, "b_good.tilemcu")
	if err := os.WriteFile(bad, []byte("{not valid json"), 0o644); err != nil {
		t.Fatal(err)
	}
	cliBatchTestWriteBlink(t, good)

	code, out, _ := runCLIBatchForTest(t, "batch", "validate", root, "--json")
	if code != 1 {
		t.Fatalf("expected failure exit code 1, got %d out=%s", code, out)
	}
	rep := cliBatchDecodeReport(t, out)
	if rep.OK || rep.Total != 2 || rep.Failed != 1 || rep.Passed != 1 {
		t.Fatalf("unexpected failure report: %+v", rep)
	}

	code, out, _ = runCLIBatchForTest(t, "batch", "validate", root, "--jobs", "1", "--fail-fast", "--json")
	if code != 1 {
		t.Fatalf("fail-fast code=%d", code)
	}
	rep = cliBatchDecodeReport(t, out)
	if rep.Failed != 1 || rep.Skipped != 1 || rep.Passed != 0 {
		t.Fatalf("fail-fast should skip remaining project: %+v", rep)
	}
	if !rep.Items[1].Skipped || rep.Items[1].Status != "skipped" {
		t.Fatalf("second item should be marked skipped: %+v", rep.Items[1])
	}
}

func TestCLIBatchEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	code, out, errOut := runCLIBatchForTest(t, "batch", "validate", root, "--json")
	if code != 1 {
		t.Fatalf("empty dir should fail, code=%d", code)
	}
	rep := cliBatchDecodeReport(t, out)
	if rep.OK || rep.Total != 0 || len(rep.Items) != 0 {
		t.Fatalf("unexpected empty report: %+v", rep)
	}
	code, _, errOut = runCLIBatchForTest(t, "batch", "validate", root)
	if code != 1 || !strings.Contains(errOut, "没有找到可处理的 .tilemcu 工程文件") {
		t.Fatalf("empty dir text code=%d err=%q", code, errOut)
	}
}

func TestCLIBatchFixAndExport(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a", "blink.tilemcu")
	b := filepath.Join(root, "b", "copy.tilemcu")
	cliBatchTestWriteBlink(t, a)
	cliBatchTestWriteBlink(t, b)
	orig, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}

	// Dry-run fix never writes files.
	outBase := t.TempDir()
	dryOut := filepath.Join(outBase, "fixed_dry")
	code, out, errOut := runCLIBatchForTest(t, "batch", "fix", root, "--out", dryOut, "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("batch fix dry-run code=%d err=%q out=%s", code, errOut, out)
	}
	rep := cliBatchDecodeReport(t, out)
	if !rep.OK || rep.Total != 2 || rep.Passed != 2 {
		t.Fatalf("unexpected fix report: %+v", rep)
	}
	for _, item := range rep.Items {
		if item.Saved || item.OutputPath != "" {
			t.Fatalf("dry-run should not save: %+v", item)
		}
	}
	if _, err := os.Stat(dryOut); !os.IsNotExist(err) {
		t.Fatalf("dry-run should not create output dir, stat err=%v", err)
	}

	// Copying fixed projects to --out preserves relative directories and leaves originals intact.
	fixOut := filepath.Join(outBase, "fixed_out")
	code, out, errOut = runCLIBatchForTest(t, "batch", "fix", root, "--out", fixOut, "--json")
	if code != 0 {
		t.Fatalf("batch fix copy code=%d err=%q out=%s", code, errOut, out)
	}
	rep = cliBatchDecodeReport(t, out)
	for _, item := range rep.Items {
		if !item.OK || !item.Saved || item.OutputPath == "" {
			t.Fatalf("fix copy item should be saved: %+v", item)
		}
		if _, err := os.Stat(item.OutputPath); err != nil {
			t.Fatalf("missing fixed output %s: %v", item.OutputPath, err)
		}
	}
	if _, err := os.Stat(filepath.Join(fixOut, "a", "blink.tilemcu")); err != nil {
		t.Fatalf("relative output layout not preserved: %v", err)
	}
	after, _ := os.ReadFile(a)
	if string(after) != string(orig) {
		t.Fatalf("original project changed when --out was used")
	}

	// Export to a directory with Keil target.
	expOut := filepath.Join(outBase, "exports")
	code, out, errOut = runCLIBatchForTest(t, "batch", "export", root, "--out", expOut, "--target", "keil", "--no-reports", "--jobs", "2", "--json")
	if code != 0 {
		t.Fatalf("batch export code=%d err=%q out=%s", code, errOut, out)
	}
	rep = cliBatchDecodeReport(t, out)
	if !rep.OK || rep.Action != "export" || rep.Total != 2 || rep.Passed != 2 || rep.OutDir == "" {
		t.Fatalf("unexpected export report: %+v", rep)
	}
	for _, item := range rep.Items {
		if !item.OK || item.Generated == 0 || item.OutputPath == "" {
			t.Fatalf("unexpected export item: %+v", item)
		}
		if _, err := os.Stat(filepath.Join(item.OutputPath, exportManifestFile)); err != nil {
			t.Fatalf("export manifest missing in %s: %v", item.OutputPath, err)
		}
	}

	// Zip export writes one archive per project in the output directory.
	zipOut := filepath.Join(outBase, "zips")
	code, out, errOut = runCLIBatchForTest(t, "batch", "export", root, "--out", zipOut, "--zip", "--target", "cmake", "--no-reports", "--json")
	if code != 0 {
		t.Fatalf("batch export zip code=%d err=%q out=%s", code, errOut, out)
	}
	rep = cliBatchDecodeReport(t, out)
	for _, item := range rep.Items {
		if !strings.HasSuffix(strings.ToLower(item.OutputPath), ".zip") {
			t.Fatalf("expected zip output, got %+v", item)
		}
		st, err := os.Stat(item.OutputPath)
		if err != nil || st.Size() == 0 {
			t.Fatalf("zip missing or empty: %s err=%v", item.OutputPath, err)
		}
	}
}
