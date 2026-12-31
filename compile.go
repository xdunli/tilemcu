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
	OutputDir    string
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

func compileOutputDir(proj *Project) string {
	if proj != nil && strings.TrimSpace(proj.ExportDir) != "" {
		return strings.TrimSpace(proj.ExportDir)
	}
	home, _ := os.UserHomeDir()
	base := os.Getenv("LOCALAPPDATA")
	if strings.TrimSpace(home) != "" {
		if st, err := os.Stat(filepath.Join(home, "Documents")); err == nil && st.IsDir() {
			base = filepath.Join(home, "Documents")
		} else if base == "" {
			base = home
		}
	}
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "TileMCU", "build", sanitizeFileBase(proj.Name))
}

var reC51Keyword = regexp.MustCompile(`(?m)^\s*(sfr|sbit|sfr16|sbit16)\b`)

func projectNeedsC51Toolchain(proj *Project, buildRoot string) bool {
	if proj == nil {
		return false
	}
	chip := ChipByName(proj.Chip)
	core := ""
	name := strings.ToUpper(proj.Chip)
	if chip != nil {
		core = strings.ToLower(chip.Core)
		name = strings.ToUpper(chip.Name)
	}
	if !strings.Contains(core, "8051") && !strings.Contains(name, "8051") && !strings.Contains(name, "STC8") && !strings.Contains(name, "STC32") {
		return false
	}
	// Look for Keil C51-only declarations in the exported sources.
	checkDir := buildRoot
	for _, root := range []string{checkDir, filepath.Join(buildRoot, "..")} {
		for _, pat := range []string{"*.h", "*.c", "*/*.h", "*/*.c"} {
			matches, _ := filepath.Glob(filepath.Join(root, pat))
			for _, m := range matches {
				if raw, err := os.ReadFile(m); err == nil && reC51Keyword.Match(raw) {
					return true
				}
			}
		}
	}
	return false
}

// CompileProject exports the complete project to a persistent output directory
// (the remembered export folder when set, otherwise Documents/TileMCU/build/<name>)
// and then runs a local compiler syntax/compile check there. The generated files
// stay on disk so the user can inspect, open and build them.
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
	res.Toolchain = preferred
	if comp != nil {
		res.Toolchain = comp.Key
		res.Compiler = comp.Path
	}

	// Always export real files: compile no longer lives in a throw-away temp dir.
	outDir := compileOutputDir(proj)
	expRes, expErr := ExportProject(proj, outDir)
	if expErr != nil {
		res.Message = "生成工程文件失败：" + expErr.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	res.OutputDir = outDir
	imported := projectedImported(proj)
	buildRoot := outDir
	if imported {
		buildRoot = filepath.Join(outDir, "TileMCU")
	}
	exportedCount := len(expRes.Files)
	if exportedCount == 0 {
		// expRes.Files includes preserved original files too; count generated C/build files.
		exportedCount = len(proj.ImportedFiles) + len(proj.ExtraSources)
	}

	if comp == nil {
		res.Skipped = append(res.Skipped, "compiler")
		res.Message = fmt.Sprintf("已生成完整工程文件到 %s（%d 个文件）。未找到可用的本地编译器（尝试过 armclang、arm-none-eabi-gcc、gcc），请安装 Keil MDK / Arm GNU Toolchain / GCC，或把编译器加入 PATH / 设置 TILEMCU_ARMCLANG、TILEMCU_ARM_GCC 环境变量。", outDir, exportedCount)
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}

	// Keil C51/C351 (8051) sources use sfr/sbit and cannot be parsed by host
	// gcc/armclang. Keep the exported files and point at the preserved original
	// Keil project instead of reporting hundreds of bogus syntax errors.
	if comp.Family == "hostgcc" && !chipIsCortexM(core) && (proj.Settings.Toolchain == "c51" || projectNeedsC51Toolchain(proj, buildRoot)) {
		res.Skipped = append(res.Skipped, "c51-compiler")
		res.Message = fmt.Sprintf("已生成完整工程文件到 %s（%d 个文件）。当前是 Keil C51/C351（8051）工程，主机 GCC 不支持 sfr/sbit 语法；请用 Keil C51 / 长缨-I 打开导出目录中保留的原工程（%s）编译。", outDir, exportedCount, originalKeilProjectFile(proj.ImportedFiles))
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}

	gp := GenerateProjectForTarget(proj)
	layout := platformLayoutFor(proj, gp.Files)
	sources := []string{}
	seenSrc := map[string]bool{}
	for _, src := range layout.Sources {
		clean := strings.TrimSpace(strings.ReplaceAll(src, "\\", "/"))
		if clean == "" || !strings.HasSuffix(strings.ToLower(clean), ".c") || seenSrc[clean] {
			continue
		}
		full := filepath.Join(buildRoot, filepath.FromSlash(clean))
		if st, err := os.Stat(full); err != nil || st.IsDir() {
			continue
		}
		if gp.RealSDK && strings.HasPrefix(clean, "Drivers/") {
			continue
		}
		if gp.RealSDK && clean == "Core/Src/syscalls_gcc.c" && comp.Family != "armgcc" {
			continue
		}
		seenSrc[clean] = true
		sources = append(sources, clean)
	}
	if len(sources) == 0 {
		res.Message = fmt.Sprintf("已生成完整工程文件到 %s（%d 个文件），但没有找到可检查的 C 源文件", outDir, exportedCount)
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	sort.Strings(sources)
	res.CheckedFiles = len(sources)

	args := []string{}
	incSet := map[string]bool{}
	addInc := func(dir string) {
		dir = strings.TrimSpace(strings.ReplaceAll(dir, "\\", "/"))
		if dir == "" || incSet[dir] {
			return
		}
		if st, err := os.Stat(filepath.Join(buildRoot, filepath.FromSlash(dir))); err != nil || !st.IsDir() {
			return
		}
		incSet[dir] = true
		args = append(args, "-I"+dir)
	}
	addInc("Core/Inc")
	addInc("drivers")
	addInc(".")
	for _, inc := range buildIncludePaths(proj) {
		inc = strings.TrimSpace(strings.ReplaceAll(inc, "\\", "/"))
		if inc == "" || strings.HasPrefix(inc, "/") || (len(inc) > 1 && inc[1] == ':') {
			continue
		}
		addInc(inc)
	}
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
	cmd.Dir = buildRoot
	res.Command = comp.Path + " " + strings.Join(args, " ")
	startRun := time.Now()
	outBytes, runErr := cmd.CombinedOutput()
	res.DurationMS = time.Since(startRun).Milliseconds()
	output := string(outBytes)
	output = strings.ReplaceAll(output, buildRoot+string(filepath.Separator), "")
	output = strings.ReplaceAll(output, buildRoot+"/", "")
	output = strings.ReplaceAll(output, buildRoot, "<build>")
	res.Output = strings.TrimSpace(output)

	diags := parseCompilerOutput(output)
	for i := range diags {
		d := &diags[i]
		d.File = normalizeDiagFile(d.File, buildRoot)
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
		res.Message = fmt.Sprintf("编译检查通过，没有错误或警告；生成文件已写入 %s", outDir)
	} else if res.OK {
		res.Message = fmt.Sprintf("编译检查通过，有 %d 条警告；生成文件已写入 %s", res.Warnings, outDir)
	} else if res.Message == "" {
		res.Message = fmt.Sprintf("编译检查发现 %d 个错误；生成文件已写入 %s", res.Errors, outDir)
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
