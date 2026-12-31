package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestAuditAiThinkerRoundTrip is an opt-in end-to-end audit over every real
// Ai-Thinker driver example on D:. Run with TILEMCU_AUDIT_AITHINKER=1.
func TestAuditAiThinkerRoundTrip(t *testing.T) {
	if os.Getenv("TILEMCU_AUDIT_AITHINKER") != "1" {
		t.Skip("set TILEMCU_AUDIT_AITHINKER=1 to audit D:\\Ai-Thinker-* projects")
	}
	roots := []string{
		`D:\Ai-Thinker-2.4G-Driver`,
		`D:\Ai-Thinker-LoRa-Driver`,
		`D:\Ai-Thinker-RF433-Driver`,
		`D:\Ai-Thinker-UWB-Driver`,
	}
	outBase := os.Getenv("TILEMCU_AUDIT_OUT")
	if outBase == "" {
		outBase = filepath.Join(t.TempDir(), "aithinker-audit")
	}
	if err := os.MkdirAll(outBase, 0o755); err != nil {
		t.Fatal(err)
	}
	type auditCase struct {
		label string
		root  string
	}
	var cases []auditCase
	seen := map[string]bool{}
	for _, r := range roots {
		_ = filepath.WalkDir(r, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				if d != nil && d.IsDir() && strings.EqualFold(d.Name(), ".git") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(path), ".uvprojx") {
				return nil
			}
			projectRoot := auditProjectRoot(path)
			if projectRoot == "" || seen[projectRoot] {
				return nil
			}
			seen[projectRoot] = true
			rel, _ := filepath.Rel(`D:\`, projectRoot)
			label := strings.NewReplacer(`\`, "_", ":", "_").Replace(rel)
			cases = append(cases, auditCase{label: label, root: projectRoot})
			return nil
		})
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].root < cases[j].root })
	if filter := strings.ToLower(strings.TrimSpace(os.Getenv("TILEMCU_AUDIT_FILTER"))); filter != "" {
		filtered := cases[:0]
		for _, tc := range cases {
			if strings.Contains(strings.ToLower(tc.root), filter) {
				filtered = append(filtered, tc)
			}
		}
		cases = filtered
	}
	t.Logf("AUDIT cases=%d out=%s", len(cases), outBase)
	failures := 0
	for idx, tc := range cases {
		start := time.Now()
		p, rep, err := ImportProjectFromFolder(tc.root)
		if err != nil {
			failures++
			t.Errorf("[%02d] IMPORT FAIL %s: %v", idx+1, tc.label, err)
			continue
		}
		dest := filepath.Join(outBase, tc.label)
		eres, eerr := ExportProject(p, dest)
		status := "OK"
		if eerr != nil {
			status = "EXPORT_FAIL"
		} else if len(eres.Warnings) > 0 {
			status = "EXPORT_WARN"
		}
		reimport := "reimport=skip"
		if eerr == nil {
			if p2, rep2, rerr := ImportProjectFromFolder(dest); rerr != nil {
				reimport = "reimport=FAIL:" + rerr.Error()
				if status == "OK" {
					status = "REIMPORT_FAIL"
				}
			} else if len(p2.Routines) != len(p.Routines) || p2.TotalBlocks() != p.TotalBlocks() {
				reimport = fmt.Sprintf("reimport=MISMATCH routines %d/%d blocks %d/%d mode=%s", len(p2.Routines), len(p.Routines), p2.TotalBlocks(), p.TotalBlocks(), rep2.Mode)
				if status == "OK" {
					status = "REIMPORT_MISMATCH"
				}
			} else {
				reimport = fmt.Sprintf("reimport=OK routines=%d blocks=%d", len(p2.Routines), p2.TotalBlocks())
			}
		}
		warnText := ""
		if eerr == nil && len(eres.Warnings) > 0 {
			warnText = " warnings=" + strings.Join(eres.Warnings, " | ")
		}
		compText := ""
		if os.Getenv("TILEMCU_AUDIT_COMPILE") == "1" {
			cr := CompileProject(p, "auto")
			compText = fmt.Sprintf(" compileOK=%v errors=%d warnings=%d msg=%q skipped=%v", cr.OK, cr.Errors, cr.Warnings, cr.Message, cr.Skipped)
			if !cr.OK {
				status += " COMPILE_FAIL"
				out := cr.Output
				lines := strings.Split(out, "\n")
				var errLines []string
				for _, ln := range lines {
					if strings.Contains(ln, "error:") || strings.Contains(ln, "Error") || strings.Contains(ln, "undefined reference") || strings.Contains(ln, "multiple definition") {
						errLines = append(errLines, strings.TrimSpace(ln))
					}
				}
				if len(errLines) > 14 {
					errLines = errLines[:14]
				}
				t.Logf("    compile_errors: %s", strings.Join(errLines, " || "))
				if len(lines) > 12 {
					lines = lines[len(lines)-12:]
				}
				t.Logf("    compile_tail: %s", strings.ReplaceAll(strings.Join(lines, "\n"), "\n", " | "))
			}
		}
		if eerr != nil {
			failures++
		}
		t.Logf("[%02d] %-14s root=%s chip=%s tool=%s files=%d funcs=%d routines=%d blocks=%d modules=%v exportErr=%v preserved=%d %s%s%s dur=%s",
			idx+1, status, tc.root, rep.Chip, p.Settings.Toolchain, rep.FilesKept, rep.Functions, len(p.Routines), p.TotalBlocks(), rep.Modules,
			eerr, func() int {
				if eres != nil {
					return eres.Preserved
				}
				return 0
			}(), reimport, warnText, compText, time.Since(start).Round(time.Millisecond))
		if eerr != nil {
			t.Logf("    output: %s", strings.ReplaceAll(p.ImportNotes[0], "\n", " ; "))
			continue
		}
		// Verify expected generated files exist in the exported tree.
		generated := filepath.Join(dest, "TileMCU", "Core", "Src", "main.c")
		if _, err := os.Stat(generated); err != nil {
			t.Logf("    generated main missing: %s", generated)
			status += " NO_MAIN"
			failures++
		}
	}
	t.Logf("AUDIT DONE cases=%d failures=%d", len(cases), failures)
	if failures > 0 {
		t.Errorf("audit failures: %d", failures)
	}
}

func auditProjectRoot(uvprojx string) string {
	dir := filepath.Dir(uvprojx)
	base := strings.ToLower(filepath.Base(dir))
	parent := filepath.Dir(dir)
	if base == "user" && strings.EqualFold(filepath.Base(parent), "Projects") {
		return filepath.Dir(parent)
	}
	switch base {
	case "mdk-arm", "mdkproject", "project":
		return parent
	}
	return dir
}