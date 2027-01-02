//go:build !js

package app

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

// CompilerInfo describes a locally detected C compiler usable for builds.
type CompilerInfo struct {
	Key        string // armclang, arm-none-eabi-gcc, c51, gcc
	Label      string
	Path       string
	Family     string // armclang, armgcc, c51, hostgcc
	IncludeDir string // Keil C51 INC directory
	BinDir     string // Keil C51 BIN directory (C51/UV4 tools)
	UV4        string // Keil uVision executable for project builds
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

// FirmwareArtifact is one final flashable build output (elf/bin/hex/map).
type FirmwareArtifact struct {
	Name  string
	Path  string
	Kind  string
	Bytes int64
}

// CompileResult is the outcome of one local compilation / firmware build.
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
	OutputDir    string // firmware output directory (never the user's export dir)
	Skipped      []string
	Firmware     []FirmwareArtifact
	Size         *FirmwareSizeReport // Flash/RAM usage parsed from the built ELF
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

// findKeilC51 locates an installed Keil C51 toolchain (C51.exe, INC, UV4).
// It checks environment overrides, the Windows registry, and common install
// locations including per-user Keil_v5_C51 installs.
func findKeilC51() *CompilerInfo {
	roots := []string{}
	addRoot := func(p string) {
		p = strings.TrimSpace(strings.Trim(p, `"`))
		if p == "" {
			return
		}
		roots = append(roots, filepath.Clean(p))
	}
	for _, env := range []string{"TILEMCU_C51", "KEIL_C51_DIR", "C51_HOME"} {
		v := strings.TrimSpace(os.Getenv(env))
		if v == "" {
			continue
		}
		addRoot(v)
		addRoot(filepath.Join(v, "C51"))
		addRoot(filepath.Dir(v))
	}
	for _, p := range keilRegistryC51Paths() {
		addRoot(p)
		addRoot(filepath.Dir(p))
	}
	local := os.Getenv("LOCALAPPDATA")
	home, _ := os.UserHomeDir()
	for _, base := range []string{local, home} {
		if base == "" {
			continue
		}
		if entries, err := os.ReadDir(base); err == nil {
			for _, e := range entries {
				if e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), "keil") {
					addRoot(filepath.Join(base, e.Name()))
				}
			}
		}
	}
	addRoot(`C:\Keil_v5`)
	addRoot(`C:\Keil`)
	addRoot(`D:\Keil_v5`)
	addRoot(`D:\Keil`)
	addRoot(`C:\Program Files\Keil_v5`)
	addRoot(`C:\Program Files (x86)\Keil_v5`)
	for _, pat := range []string{
		filepath.Join(local, "Keil*"),
		filepath.Join(home, "Keil*"),
		`C:\Keil*`,
		`D:\Keil*`,
	} {
		if matches, err := filepath.Glob(pat); err == nil {
			for _, m := range matches {
				addRoot(m)
			}
		}
	}
	seen := map[string]bool{}
	for _, root := range roots {
		if root == "" || seen[root] {
			continue
		}
		seen[root] = true
		c51Dir := root
		if !fileExists(filepath.Join(c51Dir, "BIN", "C51.exe")) && !fileExists(filepath.Join(c51Dir, "BIN", "C51.EXE")) {
			c51Dir = filepath.Join(root, "C51")
		}
		exe := filepath.Join(c51Dir, "BIN", "C51.exe")
		if !fileExists(exe) {
			exe = filepath.Join(c51Dir, "BIN", "C51.EXE")
		}
		if !fileExists(exe) {
			continue
		}
		installRoot := filepath.Dir(c51Dir)
		uv4 := filepath.Join(installRoot, "UV4", "UV4.exe")
		if !fileExists(uv4) {
			uv4 = globFirst(
				filepath.Join(installRoot, "UV4", "UV4.EXE"),
				filepath.Join(installRoot, "*", "UV4", "UV4.exe"),
			)
		}
		return &CompilerInfo{
			Key:        "c51",
			Label:      "Keil C51（8051）",
			Path:       exe,
			Family:     "c51",
			IncludeDir: filepath.Join(c51Dir, "INC"),
			BinDir:     filepath.Join(c51Dir, "BIN"),
			UV4:        uv4,
		}
	}
	return nil
}

// findCompiler locates one compiler family. Env overrides come first.
func findCompiler(key string) *CompilerInfo {
	home, _ := os.UserHomeDir()
	localApp := os.Getenv("LOCALAPPDATA")
	switch key {
	case "c51":
		return findKeilC51()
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
	case "riscv64-unknown-elf-gcc":
		cands := []string{
			os.Getenv("TILEMCU_RISCV_GCC"),
			lookPathOrEmpty("riscv64-unknown-elf-gcc"),
			lookPathOrEmpty("riscv64-unknown-elf-gcc.exe"),
			globFirst(
				`F:\bl602-tools\xuantie\*\bin\riscv64-unknown-elf-gcc.exe`,
				`D:\xpack-riscv-none-elf-gcc*\bin\riscv-none-elf-gcc.exe`,
				`C:\xpack-riscv-none-elf-gcc*\bin\riscv-none-elf-gcc.exe`,
				`C:\Program Files\RISC-V\*\bin\riscv64-unknown-elf-gcc.exe`,
			),
		}
		for _, c := range cands {
			if fileExists(c) {
				return &CompilerInfo{Key: "riscv64-unknown-elf-gcc", Label: "RISC-V GCC", Path: c, Family: "riscv-gcc"}
			}
		}
	}
	return nil
}

// DetectCompilers returns all locally available C compilers.
func DetectCompilers() []*CompilerInfo {
	out := []*CompilerInfo{}
	for _, k := range []string{"armclang", "arm-none-eabi-gcc", "c51", "riscv64-unknown-elf-gcc", "gcc"} {
		if c := findCompiler(k); c != nil {
			out = append(out, c)
		}
	}
	return out
}

// selectCompiler chooses a compiler for a project. preferred is one of
// "auto", "armclang", "arm-none-eabi-gcc", "c51", "gcc".
func selectCompiler(preferred, projectToolchain, chipCore string) *CompilerInfo {
	isCM := chipIsCortexM(chipCore)
	is51 := chipIs8051(chipCore) || strings.EqualFold(strings.TrimSpace(projectToolchain), "c51")
	order := []string{}
	switch preferred {
	case "armclang", "arm-none-eabi-gcc", "c51", "riscv64-unknown-elf-gcc", "gcc":
		order = append(order, preferred)
	case "auto", "":
		// Prefer the toolchain configured in project settings, then fallbacks.
		if is51 {
			order = append(order, "c51")
		}
		switch projectToolchain {
		case "gnu":
			if isCM {
				order = append(order, "arm-none-eabi-gcc")
			}
			order = append(order, "gcc", "armclang")
		case "c51":
			order = append(order, "c51")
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
		if k == "c51" && !is51 {
			continue
		}
		if k == "riscv64-unknown-elf-gcc" {
			low := strings.ToLower(chipCore)
			if !strings.Contains(low, "risc-v") && !strings.Contains(low, "riscv") {
				continue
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

// compileProjectSyntaxOnly runs a syntax/diagnostic check in an isolated temp
// copy. It never writes to (or overwrites) the user's export directory. It is
// used when an explicit host syntax checker is chosen or when the target
// architecture has no supported firmware compiler yet.
func compileProjectSyntaxOnly(p *Project, preferred string) *CompileResult {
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

	// Syntax checks happen in a throw-away temp directory so testing never
	// touches the user's exported project or any source files on disk.
	outDir, tmpErr := os.MkdirTemp("", "tilemcu-syntax-*")
	if tmpErr != nil {
		res.Message = "创建临时检查目录失败：" + tmpErr.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	defer os.RemoveAll(outDir)
	// For portable projects use the makefile target so the temp copy has all
	// generated sources and headers available to the compiler.
	proj.Settings.TargetPlatform = "makefile"
	expRes, expErr := ExportProject(proj, outDir)
	if expErr != nil {
		res.Message = "准备临时检查工程失败：" + expErr.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	imported := projectedImported(proj)
	buildRoot := outDir
	if imported {
		buildRoot = filepath.Join(outDir, "TileMCU")
	}
	exportedCount := len(expRes.Files)
	if exportedCount == 0 {
		exportedCount = len(proj.ImportedFiles) + len(proj.ExtraSources)
	}

	if comp == nil {
		res.Skipped = append(res.Skipped, "compiler")
		res.Message = fmt.Sprintf("未生成固件：未找到可用的本地编译器（尝试过 armclang、arm-none-eabi-gcc、gcc）。本次仅在临时目录检查，未改动导出目录和源码（临时工程 %d 个文件已自动清理）。", exportedCount)
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}

	// Keil C51/C251 (8051/251) sources use sfr/sbit and cannot be parsed by host
	// gcc/armclang. Keep the exported files and point at the preserved original
	// Keil project instead of reporting hundreds of bogus syntax errors.
	if comp.Family == "hostgcc" && !chipIsCortexM(core) &&
		(is8051Project(proj) || strings.EqualFold(proj.Settings.Toolchain, "c51") || projectNeedsC51Toolchain(proj, buildRoot)) {
		res.Skipped = append(res.Skipped, "c51-compiler")
		res.Message = fmt.Sprintf("未生成固件：当前是 Keil C51/C251（8051/251）工程，主机 GCC 不支持 sfr/sbit 语法；请用 Keil C51/C251 打开原工程（%s）编译。本次仅在临时目录检查，未改动导出目录和源码。", originalKeilProjectFile(proj.ImportedFiles))
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}

	gp := GenerateProjectForTarget(proj)
	if comp.Family == "hostgcc" && gp != nil && gp.RealSDK && gp.SDKID == "esp-idf" {
		// ESP-IDF projects include esp-idf headers and target intrinsics that
		// host GCC does not ship; avoid reporting bogus missing-header errors.
		res.Skipped = append(res.Skipped, "esp-idf-compiler")
		res.Message = "未生成固件：当前是 ESP-IDF 工程，主机 GCC 缺少 ESP-IDF 头文件与目标架构内建函数；请安装 ESP-IDF 工具链后用 idf.py build 编译。本次仅在临时目录检查，未改动导出目录和源码。"
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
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
		res.Message = "未生成固件：没有找到可检查的 C 源文件；检查在临时目录完成，未改动导出目录和源码"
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
			if strings.HasPrefix(f.Path, "Drivers/") || strings.HasPrefix(f.Path, "SDK/") || strings.HasPrefix(f.Path, "CMSIS/") {
				// Real-SDK exports place vendor headers under Drivers/ (ST HAL)
				// or SDK/<pack>/... (DFP / architecture packs) and ARM CMSIS core
				// headers under CMSIS/Include. Add every header directory so host
				// syntax checks resolve the same includes as the exported Keil/GCC project.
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
		if chip != nil && (strings.HasPrefix(strings.ToLower(gp.SDKID), "nxp-") || strings.EqualFold(strings.TrimSpace(chip.Vendor), "NXP")) {
			// NXP MCUXpresso DFP 通过 CPU_<型号> 选择具体器件的寄存器头文件。
			args = append(args, "-DCPU_"+chip.Name)
		}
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
		res.Message = "语法检查通过，没有错误或警告；检查在临时目录完成，未改动导出目录和源码。"
	} else if res.OK {
		res.Message = fmt.Sprintf("语法检查通过，有 %d 条警告；检查在临时目录完成，未改动导出目录和源码。", res.Warnings)
	} else if res.Message == "" {
		res.Message = fmt.Sprintf("语法检查发现 %d 个错误；检查在临时目录完成，未改动导出目录和源码。", res.Errors)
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
