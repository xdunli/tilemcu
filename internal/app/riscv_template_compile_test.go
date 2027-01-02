package app

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type riscvTemplateResult struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Stage       string   `json:"stage"`
	OK          bool     `json:"ok"`
	Errors      []string `json:"errors,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
	DurationMS  int64    `json:"durationMs"`
	SourceCount int      `json:"sourceCount"`
}

func riscvTestCompilerPath() string {
	if p := strings.TrimSpace(os.Getenv("TILEMCU_RISCV_COMPILER")); p != "" {
		return p
	}
	return filepath.Join(`E:\MounRiver\MounRiver_Studio3\resources\app\resources\win32\components\WCH\Toolchain\RISC-V Embedded GCC\bin`, "riscv-none-embed-gcc.exe")
}

func riscvSafeDirName(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "template"
	}
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

func riscvDiagLines(output string, needles ...string) []string {
	var out []string
	for _, raw := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		low := strings.ToLower(line)
		for _, needle := range needles {
			if strings.Contains(low, needle) {
				out = append(out, line)
				break
			}
		}
	}
	return out
}

func compileRiscvExportedProject(proj *Project, dir string) (warnings, errs []string, sourceCount int) {
	compiler := riscvTestCompilerPath()
	if _, err := os.Stat(compiler); err != nil {
		return nil, []string{"RISC-V compiler not found: " + compiler}, 0
	}
	chip := ChipByName("CH32V307VCT6")
	march, abi := riscvMArchForChip(chip)
	opt := strings.TrimSpace(proj.Settings.OptLevel)
	switch opt {
	case "-O0", "-O1", "-O2", "-O3", "-Os":
	default:
		opt = "-Os"
	}
	std := strings.ToLower(strings.TrimSpace(proj.Settings.CStandard))
	switch std {
	case "c99", "c11", "gnu11":
	default:
		std = "gnu11"
	}
	defs := []string{"CH32V307VCT6", "TILEMCU_GENERATED"}
	for _, d := range proj.Settings.Defines {
		d = strings.TrimSpace(d)
		if d != "" {
			defs = append(defs, d)
		}
	}
	seenDef := map[string]bool{}
	cleanDefs := make([]string, 0, len(defs))
	for _, d := range defs {
		if seenDef[strings.ToUpper(d)] {
			continue
		}
		seenDef[strings.ToUpper(d)] = true
		cleanDefs = append(cleanDefs, d)
	}
	incDirs := []string{"Core/Inc", "drivers", "extra"}
	incDirs = append(incDirs, proj.Settings.IncludePaths...)
	seenInc := map[string]bool{}
	cleanInc := make([]string, 0, len(incDirs))
	for _, inc := range incDirs {
		inc = strings.TrimSpace(inc)
		if inc == "" {
			continue
		}
		abs := inc
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(dir, filepath.FromSlash(inc))
		}
		key := strings.ToLower(filepath.Clean(abs))
		if seenInc[key] {
			continue
		}
		seenInc[key] = true
		cleanInc = append(cleanInc, abs)
	}
	baseFlags := []string{
		"-march=" + march,
		"-mabi=" + abi,
		"-msave-restore",
		opt,
		"-fmessage-length=0",
		"-fsigned-char",
		"-ffunction-sections",
		"-fdata-sections",
		"-fno-common",
		"-Wunused",
		"-Wuninitialized",
		"-std=" + std,
	}
	for _, d := range cleanDefs {
		baseFlags = append(baseFlags, "-D"+d)
	}
	for _, inc := range cleanInc {
		baseFlags = append(baseFlags, "-I"+inc)
	}

	objDir := filepath.Join(dir, "obj")
	if err := os.MkdirAll(objDir, 0o755); err != nil {
		return nil, []string{"mkdir obj: " + err.Error()}, 0
	}
	var sources, asmSources []string
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			if info.Name() == "obj" || info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".c" {
			sources = append(sources, path)
		} else if ext == ".s" || ext == ".asm" {
			asmSources = append(asmSources, path)
		}
		return nil
	})
	sort.Strings(sources)
	sort.Strings(asmSources)
	sourceCount = len(sources)
	var objs []string
	appendDiags := func(out []byte) {
		text := string(out)
		errs = append(errs, riscvDiagLines(text, "error:", "fatal error:", "undefined reference", "region `", "region overflowed", "will not fit", "cannot find", "multiple definition", "relocation truncated", "ld returned 1 exit status")...)
		warnings = append(warnings, riscvDiagLines(text, "warning:")...)
	}
	for i, src := range sources {
		obj := filepath.Join(objDir, fmt.Sprintf("src_%03d_%s.o", i, strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))))
		args := append(append([]string{}, baseFlags...), "-c", src, "-o", obj)
		cmd := exec.Command(compiler, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		appendDiags(out)
		if err != nil {
			if len(riscvDiagLines(string(out), "error:", "fatal error:", "undefined reference", "region `", "will not fit", "cannot find", "multiple definition")) == 0 {
				errs = append(errs, fmt.Sprintf("compile %s: %v: %s", filepath.Base(src), err, strings.TrimSpace(string(out))))
			}
			return warnings, errs, sourceCount
		}
		objs = append(objs, obj)
	}
	for i, src := range asmSources {
		obj := filepath.Join(objDir, fmt.Sprintf("asm_%03d_%s.o", i, strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))))
		args := append(append([]string{}, baseFlags...), "-c", src, "-o", obj)
		cmd := exec.Command(compiler, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		appendDiags(out)
		if err != nil {
			errs = append(errs, fmt.Sprintf("assemble %s: %v: %s", filepath.Base(src), err, strings.TrimSpace(string(out))))
			return warnings, errs, sourceCount
		}
		objs = append(objs, obj)
	}
	linker := filepath.Join(dir, "Core", "Linker", "generated_flash.ld")
	if _, err := os.Stat(linker); err != nil {
		errs = append(errs, "linker script missing: "+linker)
		return warnings, errs, sourceCount
	}
	elf := filepath.Join(objDir, "firmware.elf")
	linkArgs := []string{
		"-march=" + march,
		"-mabi=" + abi,
		"-msave-restore",
		opt,
		"-nostartfiles",
		"--specs=nano.specs",
		"--specs=nosys.specs",
		"-Wl,--gc-sections",
		"-T", linker,
	}
	linkArgs = append(linkArgs, objs...)
	linkArgs = append(linkArgs, "-lm", "-o", elf)
	cmd := exec.Command(compiler, linkArgs...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	appendDiags(out)
	if err != nil {
		if len(riscvDiagLines(string(out), "error:", "fatal error:", "undefined reference", "region `", "will not fit", "cannot find", "multiple definition")) == 0 {
			errs = append(errs, fmt.Sprintf("link: %v: %s", err, strings.TrimSpace(string(out))))
		}
		return warnings, errs, sourceCount
	}
	if st, statErr := os.Stat(elf); statErr != nil || st.Size() == 0 {
		errs = append(errs, "link produced no ELF output")
	}
	// Deduplicate diagnostics while preserving first-seen order.
	warnings = uniqueStrings(warnings)
	errs = uniqueStrings(errs)
	return warnings, errs, sourceCount
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func TestRiscvCompileAllTemplates(t *testing.T) {
	if os.Getenv("TILEMCU_RISCV_COMPILE_ALL") != "1" {
		t.Skip("set TILEMCU_RISCV_COMPILE_ALL=1 to export and compile every template as MounRiver RISC-V")
	}
	// Warm global caches before starting workers so goroutines only read them.
	ResetSDKPackCache()
	_ = LoadSDKPacks()
	_ = lazyChunkString(lazyAssetKindProjectTemplates, templateCatalogChunkKey)

	root := `E:\riscvtest`
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("create %s: %v", root, err)
	}
	workers := 6
	if raw := strings.TrimSpace(os.Getenv("TILEMCU_RISCV_WORKERS")); raw != "" {
		fmt.Sscanf(raw, "%d", &workers)
	}
	if workers < 1 {
		workers = 1
	}
	only := strings.TrimSpace(os.Getenv("TILEMCU_RISCV_ONLY"))
	reportPath := strings.TrimSpace(os.Getenv("TILEMCU_RISCV_REPORT"))
	if reportPath == "" {
		reportPath = filepath.Join(os.TempDir(), "tilemcu-riscv-template-report.json")
	}

	type job struct {
		id   string
		name string
	}
	loaded := map[string]riscvTemplateResult{}
	if os.Getenv("TILEMCU_RISCV_RESUME") == "1" {
		if raw, err := os.ReadFile(reportPath + ".jsonl"); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				var r riscvTemplateResult
				if json.Unmarshal([]byte(line), &r) == nil && r.ID != "" {
					loaded[r.ID] = r
				}
			}
		}
	}
	jobs := make(chan job)
	results := make([]riscvTemplateResult, 0, len(presetProjectTemplateMeta))
	var loadedCount int64
	selectedTotal := 0
	for _, tpl := range presetProjectTemplateMeta {
		if only != "" && !strings.Contains(tpl.ID, only) && !strings.Contains(tpl.Name, only) {
			continue
		}
		selectedTotal++
		if r, ok := loaded[tpl.ID]; ok {
			results = append(results, r)
			loadedCount++
		}
	}
	var mu sync.Mutex
	done := loadedCount
	start := time.Now()

	for w := 0; w < workers; w++ {
		go func() {
			for j := range jobs {
				t0 := time.Now()
				res := riscvTemplateResult{ID: j.id, Name: j.name, Stage: "build"}
				dir := filepath.Join(root, "w_"+riscvSafeDirName(j.id))
				// Make sure stale leftovers from an interrupted earlier run are gone.
				_ = os.RemoveAll(dir)
				func() {
					defer os.RemoveAll(dir)
					defer func() {
						if r := recover(); r != nil {
							res.Stage = "panic"
							res.Errors = []string{fmt.Sprintf("panic: %v", r)}
						}
					}()
					p := buildPresetTemplateProject(j.id)
					if p == nil {
						res.Errors = []string{"buildPresetTemplateProject returned nil"}
						return
					}
					// Force the RISC-V test target while keeping every template
					// block, parameter, variable and edge untouched.
					p.Chip = "CH32V307VCT6"
					p.Settings.TargetPlatform = "mounriver"
					res.Stage = "export"
					if _, err := ExportProjectWithOptions(p, dir, ExportOptions{}); err != nil {
						res.Errors = []string{"export: " + err.Error()}
						return
					}
					res.Stage = "compile"
					warnings, errs, srcCount := compileRiscvExportedProject(p, dir)
					res.Warnings = warnings
					res.Errors = errs
					res.SourceCount = srcCount
					res.Stage = "done"
				}()
				res.OK = len(res.Errors) == 0 && len(res.Warnings) == 0
				res.DurationMS = time.Since(t0).Milliseconds()
				mu.Lock()
				results = append(results, res)
				if b, err := json.Marshal(res); err == nil {
					if f, ferr := os.OpenFile(reportPath+".jsonl", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); ferr == nil {
						_, _ = f.Write(append(b, '\n'))
						_ = f.Close()
					}
				}
				mu.Unlock()
				n := atomic.AddInt64(&done, 1)
				if n%20 == 0 {
					failed := 0
					mu.Lock()
					for _, r := range results {
						if !r.OK {
							failed++
						}
					}
					mu.Unlock()
					_ = os.WriteFile(reportPath, []byte(fmt.Sprintf(`{"inProgress":true,"done":%d,"failedOrWarned":%d}`, n, failed)), 0o644)
					fmt.Printf("[riscv] %d done, failedOrWarned=%d, elapsed=%s\n", n, failed, time.Since(start).Round(time.Second))
				}
			}
		}()
	}
	var deadline time.Time
	if raw := strings.TrimSpace(os.Getenv("TILEMCU_RISCV_MAX_SECONDS")); raw != "" {
		var sec int
		if _, err := fmt.Sscanf(raw, "%d", &sec); err == nil && sec > 0 {
			deadline = time.Now().Add(time.Duration(sec) * time.Second)
		}
	}
	count := 0
	stoppedEarly := false
	for _, tpl := range presetProjectTemplateMeta {
		if only != "" && !strings.Contains(tpl.ID, only) && !strings.Contains(tpl.Name, only) {
			continue
		}
		if _, ok := loaded[tpl.ID]; ok {
			continue
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			stoppedEarly = true
			break
		}
		count++
		jobs <- job{id: tpl.ID, name: tpl.Name}
	}
	close(jobs)
	// Wait for workers by polling completion count.
	for atomic.LoadInt64(&done) < loadedCount+int64(count) {
		time.Sleep(100 * time.Millisecond)
	}
	sort.Slice(results, func(i, j int) bool { return results[i].ID < results[j].ID })
	failed, warned, buildFailed, exportFailed := 0, 0, 0, 0
	for _, r := range results {
		if len(r.Errors) > 0 {
			failed++
			if r.Stage == "build" {
				buildFailed++
			}
			if r.Stage == "export" {
				exportFailed++
			}
		}
		if len(r.Warnings) > 0 {
			warned++
		}
	}
	complete := !stoppedEarly && len(results) >= selectedTotal
	summary := map[string]any{
		"total":        len(results),
		"selected":     selectedTotal,
		"complete":     complete,
		"passed":       len(results) - failed - warned + countBoth(results),
		"errors":       failed,
		"warned":       warned,
		"buildFailed":  buildFailed,
		"exportFailed": exportFailed,
		"elapsedSec":   int(time.Since(start).Seconds()),
		"results":      results,
	}
	raw, _ := json.MarshalIndent(summary, "", "  ")
	_ = os.WriteFile(reportPath, raw, 0o644)
	fmt.Printf("[riscv] finished: total=%d/%d complete=%v errors=%d warned=%d buildFailed=%d exportFailed=%d elapsed=%s report=%s\n",
		len(results), selectedTotal, complete, failed, warned, buildFailed, exportFailed, time.Since(start).Round(time.Second), reportPath)
	for i, r := range results {
		if r.OK {
			continue
		}
		if i < 15 {
			fmt.Printf("[riscv] FAIL %s (%s) stage=%s errors=%d warnings=%d\n", r.ID, r.Name, r.Stage, len(r.Errors), len(r.Warnings))
			for _, e := range r.Errors {
				if len(e) > 300 {
					e = e[:300]
				}
				fmt.Printf("    E: %s\n", e)
			}
			for _, w := range r.Warnings {
				if len(w) > 300 {
					w = w[:300]
				}
				fmt.Printf("    W: %s\n", w)
			}
		}
	}
	if complete && (failed > 0 || warned > 0) {
		t.Fatalf("RISC-V template compile test failed: %d errors, %d warned", failed, warned)
	}
}

func countBoth(results []riscvTemplateResult) int {
	n := 0
	for _, r := range results {
		if len(r.Errors) > 0 && len(r.Warnings) > 0 {
			n++
		}
	}
	return n
}
