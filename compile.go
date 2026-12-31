package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CompilerInfo describes a locally detected C compiler usable for syntax checks.
type CompilerInfo struct {
	Key    string // armclang, arm-none-eabi-gcc, gcc
	Label  string
	Path   string
	Family string // armclang, armgcc, hostgcc
}

// CompileDiagnostic is one compiler diagnostic mapped back onto a Tile block
// when possible.
type CompileDiagnostic struct {
	Severity    string // error, warning, note
	File        string
	Line        int
	Column      int
	Message     string
	RoutineID   string
	BlockID     string
	RoutineName string
	BlockLabel  string
	Mapped      bool
}

// CompileResult is the outcome of one local compilation check.
type CompileResult struct {
	OK           bool
	Toolchain    string
	Compiler     string
	Command      string
	Output       string
	Diagnostics  []CompileDiagnostic
	Errors       int
	Warnings     int
	DurationMS   int64
	Message      string
	TargetChip   string
	ProjectTool  string
	CheckedFiles int
	Skipped      []string
}

func fileExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func lookPathOrEmpty(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

func globFirst(patterns ...string) string {
	for _, pat := range patterns {
		matches, err := filepath.Glob(pat)
		if err != nil {
			continue
		}
		sort.Strings(matches)
		for _, m := range matches {
			if fileExists(m) {
				return m
			}
		}
	}
	return ""
}

// findCompiler locates one compiler family. Env overrides come first.
func findCompiler(key string) *CompilerInfo {
	home, _ := os.UserHomeDir()
	localApp := os.Getenv("LOCALAPPDATA")
	switch key {
	case "armclang":
		cands := []string{
			os.Getenv("TILEMCU_ARMCLANG"),
			lookPathOrEmpty("armclang"),
			lookPathOrEmpty("armclang.exe"),
			filepath.Join(localApp, "Keil_v5", "ARM", "ARMCLANG", "Bin", "armclang.exe"),
			`C:\Keil_v5\ARM\ARMCLANG\Bin\armclang.exe`,
			filepath.Join(home, "Keil_v5", "ARM", "ARMCLANG", "Bin", "armclang.exe"),
		}
		for _, c := range cands {
			if fileExists(c) {
				return &CompilerInfo{Key: "armclang", Label: "ARMCLANG（Keil MDK AC6）", Path: c, Family: "armclang"}
			}
		}
	case "arm-none-eabi-gcc":
		cands := []string{
			os.Getenv("TILEMCU_ARM_GCC"),
			lookPathOrEmpty("arm-none-eabi-gcc"),
			lookPathOrEmpty("arm-none-eabi-gcc.exe"),
			globFirst(
				`D:\arm-gnu-toolchain*\bin\arm-none-eabi-gcc.exe`,
				`C:\Program Files (x86)\Arm GNU Toolchain arm-none-eabi\*\bin\arm-none-eabi-gcc.exe`,
				`C:\Program Files\Arm GNU Toolchain arm-none-eabi\*\bin\arm-none-eabi-gcc.exe`,
				`C:\ST\*\*\bin\arm-none-eabi-gcc.exe`,
			),
		}
		for _, c := range cands {
			if fileExists(c) {
				return &CompilerInfo{Key: "arm-none-eabi-gcc", Label: "GNU Arm Embedded GCC", Path: c, Family: "armgcc"}
			}
		}
	case "gcc":
		cands := []string{
			os.Getenv("CC"),
			lookPathOrEmpty("gcc"),
			lookPathOrEmpty("gcc.exe"),
			globFirst(
				`F:\Toolchains\*\bin\gcc.exe`,
				`C:\msys64\mingw64\bin\gcc.exe`,
				`C:\mingw64\bin\gcc.exe`,
				`C:\TDM-GCC-64\bin\gcc.exe`,
			),
		}
		for _, c := range cands {
			if fileExists(c) {
				return &CompilerInfo{Key: "gcc", Label: "主机 GCC（语法检查）", Path: c, Family: "hostgcc"}
			}
		}
	}
	return nil
}

// DetectCompilers returns all locally available C compilers.
func DetectCompilers() []*CompilerInfo {
	out := []*CompilerInfo{}
	for _, k := range []string{"armclang", "arm-none-eabi-gcc", "gcc"} {
		if c := findCompiler(k); c != nil {
			out = append(out, c)
		}
	}
	return out
}

func chipIsCortexM(core string) bool {
	return strings.Contains(strings.ToLower(core), "cortex-m")
}

// selectCompiler chooses a compiler for a project. preferred is one of
// "auto", "armclang", "arm-none-eabi-gcc", "gcc".
func selectCompiler(preferred, projectToolchain, chipCore string) *CompilerInfo {
	isCM := chipIsCortexM(chipCore)
	order := []string{}
	switch preferred {
	case "armclang", "arm-none-eabi-gcc", "gcc":
		order = append(order, preferred)
	case "auto", "":
		// Prefer the toolchain configured in project settings, then fallbacks.
		switch projectToolchain {
		case "gnu":
			if isCM {
				order = append(order, "arm-none-eabi-gcc")
			}
			order = append(order, "gcc", "armclang")
		default: // armcc6 / armcc5
			if isCM {
				order = append(order, "armclang", "arm-none-eabi-gcc")
			}
			order = append(order, "gcc")
		}
	default:
		order = append(order, preferred)
	}
	seen := map[string]bool{}
	for _, k := range order {
		if seen[k] {
			continue
		}
		seen[k] = true
		if k == "armclang" || k == "arm-none-eabi-gcc" {
			if !isCM {
				continue // ARM compilers cannot parse RISC-V / 8051 / Xtensa targets
			}
		}
		if c := findCompiler(k); c != nil {
			return c
		}
	}
	return nil
}

var (
	reDiagWithCol = regexp.MustCompile(`^(.+):(\d+):(\d+):\s+(fatal error|error|warning|note|remark):\s+(.*)$`)
	reDiagNoCol   = regexp.MustCompile(`^(.+):(\d+):\s+(fatal error|error|warning|note|remark):\s+(.*)$`)
)

func parseCompilerOutput(output string) []CompileDiagnostic {
	out := []CompileDiagnostic{}
	for _, rawLine := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		var file, sev, msg string
		var ln, col int
		if m := reDiagWithCol.FindStringSubmatch(line); len(m) == 6 {
			file = m[1]
			ln, _ = strconv.Atoi(m[2])
			col, _ = strconv.Atoi(m[3])
			sev = m[4]
			msg = strings.TrimSpace(m[5])
		} else if m := reDiagNoCol.FindStringSubmatch(line); len(m) == 5 {
			// Avoid mis-parsing Windows drive paths with no column.
			file = m[1]
			ln, _ = strconv.Atoi(m[2])
			col = 0
			sev = m[3]
			msg = strings.TrimSpace(m[4])
		} else {
			continue
		}
		switch sev {
		case "error", "fatal error":
			sev = "error"
		case "warning":
			sev = "warning"
		default:
			sev = "note"
		}
		out = append(out, CompileDiagnostic{File: file, Line: ln, Column: col, Severity: sev, Message: msg})
	}
	return out
}

func normalizeDiagFile(raw, tmpDir string) string {
	p := strings.TrimSpace(raw)
	p = strings.Trim(p, `"`)
	p = strings.ReplaceAll(p, "\\", "/")
	if tmpDir != "" {
		td := strings.ReplaceAll(tmpDir, "\\", "/")
		td = strings.TrimSuffix(td, "/")
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(td)+"/") {
			p = p[len(td)+1:]
		} else if strings.HasPrefix(strings.ToLower(p), strings.ToLower(td)) {
			p = strings.TrimPrefix(p, td)
		}
	}
	if filepath.IsAbs(p) && tmpDir != "" {
		if rel, err := filepath.Rel(tmpDir, p); err == nil && !strings.HasPrefix(rel, "..") {
			p = filepath.ToSlash(rel)
		}
	}
	p = strings.TrimPrefix(p, "./")
	return p
}

func mapDiagnosticToBlock(d *CompileDiagnostic, spans []BlockSpan, proj *Project) {
	file := strings.TrimPrefix(strings.ToLower(d.File), "./")
	for _, sp := range spans {
		if strings.ToLower(sp.File) != file {
			continue
		}
		if d.Line < sp.StartLine || d.Line > sp.EndLine {
			continue
		}
		r := proj.RoutineByID(sp.RoutineID)
		var b *Block
		if r != nil {
			b = r.BlockByID(sp.BlockID)
		}
		d.RoutineID = sp.RoutineID
		d.BlockID = sp.BlockID
		d.Mapped = true
		if r != nil {
			d.RoutineName = r.Name
			if b != nil {
				d.BlockLabel = BlockLabel(b, proj)
			}
		}
		return
	}
}

// CompileProject generates code for p, writes it to a temporary directory and
// runs a local compiler in syntax-only mode. Diagnostics are mapped back to
// Tile blocks via the generator's hidden source spans.
func CompileProject(p *Project, preferred string) *CompileResult {
	start := time.Now()
	res := &CompileResult{}
	if p == nil {
		res.Message = "工程为空"
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	// Normalize a copy so the UI project is not modified by a background check.
	proj := p.DeepCopy()
	proj.NormalizeForChip()
	proj.EnsureSettings()
	res.TargetChip = proj.Chip
	res.ProjectTool = proj.Settings.Toolchain

	chip := ChipByName(proj.Chip)
	core := ""
	if chip != nil {
		core = chip.Core
	}
	comp := selectCompiler(preferred, proj.Settings.Toolchain, core)
	if comp == nil {
		res.Message = "未找到可用的本地编译器（尝试过 armclang、arm-none-eabi-gcc、gcc）。请安装 Keil MDK 或 Arm GNU Toolchain，或把编译器加入 PATH / 设置 TILEMCU_ARMCLANG、TILEMCU_ARM_GCC 环境变量。"
		res.Toolchain = preferred
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	res.Toolchain = comp.Key
	res.Compiler = comp.Path

	gp := GenerateProjectForTarget(proj)
	tmpDir, err := os.MkdirTemp("", "tilemcu-compile-*")
	if err != nil {
		res.Message = "创建临时编译目录失败：" + err.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	defer os.RemoveAll(tmpDir)

	sources := []string{}
	seenSrc := map[string]bool{}
	written := map[string]bool{}
	// Write every generated file (headers included) so #include "blocks.h" and
	// "tile_hal.h" resolve inside the temporary tree.
	for _, f := range gp.Files {
		clean, ok := safeRelPath(f.Path)
		if !ok || written[clean] {
			continue
		}
		written[clean] = true
		full := filepath.Join(tmpDir, filepath.FromSlash(clean))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			res.Message = "写入临时文件失败：" + err.Error()
			res.DurationMS = time.Since(start).Milliseconds()
			return res
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			res.Message = "写入临时文件失败：" + err.Error()
			res.DurationMS = time.Since(start).Milliseconds()
			return res
		}
		if strings.HasSuffix(strings.ToLower(clean), ".c") && !seenSrc[clean] {
			// Real vendor SDK projects are syntax-checked on application/BSP
			// sources only; compiling hundreds of unchanged HAL .c files adds
			// no diagnostic value and makes the check slow.
			if gp.RealSDK && strings.HasPrefix(clean, "Drivers/") {
				continue
			}
			// GNU newlib retarget is only for Arm GNU GCC; armclang uses
			// MicroLIB and host gcc would collide with the host C library.
			if gp.RealSDK && clean == "Core/Src/syscalls_gcc.c" && comp.Family != "armgcc" {
				continue
			}
			seenSrc[clean] = true
			sources = append(sources, clean)
		}
	}
	// Include non-imported extra sources (user-added files) in the check.
	imported := projectedImported(proj)
	if !imported {
		extras := []string{}
		for rel := range proj.ExtraSources {
			if !strings.HasSuffix(strings.ToLower(rel), ".c") {
				continue
			}
			clean, ok := safeRelPath(rel)
			if !ok {
				continue
			}
			full := filepath.Join(tmpDir, filepath.FromSlash(clean))
			_ = os.MkdirAll(filepath.Dir(full), 0o755)
			_ = os.WriteFile(full, []byte(proj.ExtraSources[rel]), 0o644)
			if !seenSrc[clean] {
				seenSrc[clean] = true
				extras = append(extras, clean)
			}
		}
		sort.Strings(extras)
		sources = append(sources, extras...)
	}
	if len(sources) == 0 {
		res.Message = "没有可检查的 C 源文件"
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	sort.Strings(sources)
	res.CheckedFiles = len(sources)

	args := []string{}
	incSet := map[string]bool{}
	addInc := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" || incSet[dir] {
			return
		}
		incSet[dir] = true
		args = append(args, "-I"+dir)
	}
	addInc("Core/Inc")
	addInc("drivers")
	addInc(".")
	if gp.RealSDK {
		incDirs := map[string]bool{}
		for _, f := range gp.Files {
			if !strings.HasSuffix(strings.ToLower(f.Path), ".h") {
				continue
			}
			if strings.HasPrefix(f.Path, "Drivers/") {
				incDirs[filepath.ToSlash(filepath.Dir(f.Path))] = true
			}
		}
		incList := make([]string, 0, len(incDirs))
		for d := range incDirs {
			incList = append(incList, d)
		}
		sort.Strings(incList)
		for _, d := range incList {
			addInc(d)
		}
	}
	for _, inc := range proj.Settings.IncludePaths {
		inc = strings.TrimSpace(strings.ReplaceAll(inc, "\\", "/"))
		if inc == "" || strings.HasPrefix(inc, "/") || (len(inc) > 1 && inc[1] == ':') {
			continue
		}
		// Only include directories that exist inside the generated temp tree;
		// original vendor paths from an imported Keil project are not present.
		if st, err := os.Stat(filepath.Join(tmpDir, filepath.FromSlash(inc))); err == nil && st.IsDir() {
			addInc(inc)
		}
	}
	if !imported {
		for rel := range proj.ExtraSources {
			dir := filepath.ToSlash(filepath.Dir(rel))
			if dir != "." && dir != "" {
				addInc(dir)
			}
		}
	}
	switch proj.Settings.CStandard {
	case "c99":
		args = append(args, "-std=c99")
	case "gnu11":
		args = append(args, "-std=gnu11")
	default:
		args = append(args, "-std=c11")
	}
	for _, def := range proj.Settings.Defines {
		def = strings.TrimSpace(def)
		if def == "" {
			continue
		}
		args = append(args, "-D"+def)
	}
	if gp.RealSDK {
		if gp.DeviceMacro != "" {
			args = append(args, "-D"+gp.DeviceMacro)
		}
		if gp.FamilyDefine != "" {
			args = append(args, "-D"+gp.FamilyDefine)
		}
		args = append(args, "-DUSE_HAL_DRIVER")
	}
	switch comp.Family {
	case "armclang":
		args = append([]string{"--target=arm-arm-none-eabi", "-mcpu=" + gccCPUFlag(core)}, args...)
	case "armgcc":
		args = append([]string{"-mcpu=" + gccCPUFlag(core), "-mthumb"}, args...)
	}
	args = append(args, "-fsyntax-only")
	args = append(args, sources...)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, comp.Path, args...)
	cmd.Dir = tmpDir
	res.Command = comp.Path + " " + strings.Join(args, " ")
	startRun := time.Now()
	outBytes, runErr := cmd.CombinedOutput()
	res.DurationMS = time.Since(startRun).Milliseconds()
	output := string(outBytes)
	// Strip the temp directory prefix from raw output for readability.
	output = strings.ReplaceAll(output, tmpDir+string(filepath.Separator), "")
	output = strings.ReplaceAll(output, tmpDir+"/", "")
	output = strings.ReplaceAll(output, tmpDir, "<build>")
	res.Output = strings.TrimSpace(output)

	diags := parseCompilerOutput(output)
	for i := range diags {
		d := &diags[i]
		d.File = normalizeDiagFile(d.File, tmpDir)
		mapDiagnosticToBlock(d, gp.Spans, proj)
		switch d.Severity {
		case "error":
			res.Errors++
		case "warning":
			res.Warnings++
		}
	}
	res.Diagnostics = diags

	if ctx.Err() == context.DeadlineExceeded {
		res.Message = "本地编译检查超时（60 秒）"
		res.OK = false
		return res
	}
	if runErr != nil {
		res.OK = false
		if res.Errors == 0 {
			if ee := (*exec.ExitError)(nil); errors.As(runErr, &ee) {
				res.Message = fmt.Sprintf("编译器返回错误（退出码 %d），但没有解析到标准错误行，请查看完整编译器输出", ee.ExitCode())
			} else {
				res.Message = "调用编译器失败：" + runErr.Error()
			}
		}
		if res.Output == "" {
			res.Output = runErr.Error()
		}
	} else {
		res.OK = res.Errors == 0
	}
	if res.OK && res.Warnings == 0 {
		res.Message = "语法检查通过，没有错误或警告"
	} else if res.OK {
		res.Message = fmt.Sprintf("语法检查通过，有 %d 条警告", res.Warnings)
	}
	return res
}

// compilerLabelFor returns a friendly label for UI fingerprints.
func compilerLabelFor(key string) string {
	switch key {
	case "armclang":
		return "ARMCLANG（Keil MDK AC6）"
	case "arm-none-eabi-gcc":
		return "GNU Arm Embedded GCC"
	case "gcc":
		return "主机 GCC"
	}
	return key
}
