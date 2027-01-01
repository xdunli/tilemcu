//go:build !js

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CompileProject builds the final flashable firmware into a dedicated firmware
// output directory. It never writes into (or overwrites) the project's export
// directory or the user's source files: all intermediate sources live in a
// temporary build sandbox that is removed afterwards. The firmware artifacts
// (.elf/.bin/.hex/.map) remain available for flashing.
//
// Explicit "gcc"/"armclang" choices or targets without a supported firmware
// toolchain fall back to an isolated syntax-only check in a temp directory.
func CompileProject(p *Project, preferred string) *CompileResult {
	res := compileProjectInternal(p, preferred)
	if res != nil && res.OK && len(res.Firmware) > 0 {
		res.Size = AnalyzeCompileResultSize(res)
	}
	return res
}

func compileProjectInternal(p *Project, preferred string) *CompileResult {
	if p == nil {
		return &CompileResult{Message: "工程为空"}
	}
	proj := p.DeepCopy()
	proj.NormalizeForChip()
	proj.EnsureSettings()

	if is8051Project(proj) {
		if preferred == "gcc" {
			return compileProjectSyntaxOnly(p, preferred)
		}
		if c51 := findCompiler("c51"); c51 != nil {
			return compileC51Project(proj, p, c51)
		}
		res := &CompileResult{
			TargetChip:  proj.Chip,
			ProjectTool: proj.Settings.Toolchain,
			Toolchain:   "c51",
			Skipped:     []string{"c51-compiler"},
		}
		keil := originalKeilProjectFile(proj.ImportedFiles)
		if keil != "" {
			res.Message = fmt.Sprintf("未生成固件：当前是 Keil C51/C351（8051）工程，本机未检测到 Keil C51（C51.EXE / UV4.exe）。可在设置中安装或指定 C51 安装目录（原工程 %s）。TileMCU 未改动导出目录和源码。", keil)
		} else {
			res.Message = "未生成固件：本机未检测到 Keil C51（C51.EXE / UV4.exe），请安装 Keil C51 或设置 TILEMCU_C51；TileMCU 未改动导出目录和源码。"
		}
		return res
	}

	chip := ChipByName(proj.Chip)
	core := ""
	if chip != nil {
		core = chip.Core
	}
	// Explicit host-style choices keep the isolated syntax check semantics.
	if preferred == "gcc" || preferred == "armclang" {
		return compileProjectSyntaxOnly(p, preferred)
	}
	if chipIsCortexM(core) || strings.Contains(strings.ToLower(core), "cortex-a") {
		if arm := findCompiler("arm-none-eabi-gcc"); arm != nil {
			return compileFirmwareProject(proj, p, arm)
		}
	}
	lowCore := strings.ToLower(core)
	if (strings.Contains(lowCore, "risc-v") || strings.Contains(lowCore, "riscv")) && !strings.Contains(lowCore, "xt804") {
		if rv := findCompiler("riscv64-unknown-elf-gcc"); rv != nil {
			return compileFirmwareProject(proj, p, rv)
		}
	}
	return compileProjectSyntaxOnly(p, preferred)
}

func is8051Project(proj *Project) bool {
	if proj == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(proj.Settings.Toolchain), "c51") {
		return true
	}
	core, name := "", strings.ToUpper(strings.TrimSpace(proj.Chip))
	if chip := ChipByName(proj.Chip); chip != nil {
		core = strings.ToLower(chip.Core)
		name = strings.ToUpper(chip.Name)
	}
	return strings.Contains(core, "8051") || strings.Contains(core, "mcs-51") ||
		strings.Contains(core, "8xc251") || strings.Contains(core, "motor engine") ||
		strings.Contains(name, "8051") || strings.Contains(name, "STC8") || strings.Contains(name, "STC32")
}

// firmwareOutputDir is where final flashable artifacts are stored. It is
// deliberately separate from the export directory so testing/building firmware
// can never overwrite the code someone is editing or exporting.
func firmwareOutputDir(proj *Project) string {
	base := strings.TrimSpace(os.Getenv("TILEMCU_FIRMWARE_DIR"))
	if base == "" {
		home, _ := os.UserHomeDir()
		appBase := os.Getenv("LOCALAPPDATA")
		if strings.TrimSpace(home) != "" {
			if st, err := os.Stat(filepath.Join(home, "Documents")); err == nil && st.IsDir() {
				appBase = filepath.Join(home, "Documents")
			} else if appBase == "" {
				appBase = home
			}
		}
		if appBase == "" {
			appBase = os.TempDir()
		}
		base = filepath.Join(appBase, "TileMCU", "firmware")
	}
	name := "tilemcu_project"
	if proj != nil {
		name = sanitizeFileBase(proj.Name)
	}
	return filepath.Join(base, name)
}

func findMakeTool() string {
	cands := []string{
		os.Getenv("TILEMCU_MAKE"),
		lookPathOrEmpty("mingw32-make"),
		lookPathOrEmpty("mingw32-make.exe"),
		lookPathOrEmpty("make"),
		lookPathOrEmpty("make.exe"),
		globFirst(
			`F:\Toolchains\*\bin\mingw32-make.exe`,
			`D:\Toolchains\*\bin\mingw32-make.exe`,
			`D:\msys64\mingw64\bin\mingw32-make.exe`,
			`D:\msys64\usr\bin\make.exe`,
			`C:\msys64\mingw64\bin\mingw32-make.exe`,
			`C:\msys64\usr\bin\make.exe`,
			`C:\Program Files\mingw64\bin\mingw32-make.exe`,
			`C:\mingw64\bin\mingw32-make.exe`,
		),
	}
	for _, c := range cands {
		if c != "" && fileExists(c) {
			return c
		}
	}
	return ""
}

// findGCCCompanion locates a tool next to arm-none-eabi-gcc (objcopy/size).
func findGCCCompanion(gccPath, tool string) string {
	dir := filepath.Dir(gccPath)
	base := filepath.Base(gccPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	prefix := ""
	if idx := strings.LastIndex(strings.ToLower(stem), "gcc"); idx >= 0 {
		prefix = stem[:idx]
	}
	cands := []string{}
	if prefix != "" {
		cands = append(cands, filepath.Join(dir, prefix+tool+ext), filepath.Join(dir, prefix+tool))
	}
	cands = append(cands,
		filepath.Join(dir, "arm-none-eabi-"+tool+".exe"),
		filepath.Join(dir, "arm-none-eabi-"+tool),
		lookPathOrEmpty("arm-none-eabi-"+tool),
		lookPathOrEmpty("arm-none-eabi-"+tool+".exe"),
	)
	for _, c := range cands {
		if c != "" && fileExists(c) {
			return c
		}
	}
	return ""
}

func countCSources(root string) int {
	n := 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(filepath.Base(path), "_firmware") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".c") {
			n++
		}
		return nil
	})
	return n
}

func sanitizeCompileOutput(out, buildRoot, tmpRoot string) string {
	for _, root := range []string{buildRoot, tmpRoot} {
		if strings.TrimSpace(root) == "" {
			continue
		}
		clean := filepath.Clean(root)
		for _, variant := range []string{clean, strings.ReplaceAll(clean, "\\", "/")} {
			out = strings.ReplaceAll(out, variant+string(filepath.Separator), "")
			out = strings.ReplaceAll(out, variant+"/", "")
			out = strings.ReplaceAll(out, variant, "<build>")
		}
	}
	return out
}

func findBuiltELF(buildRoot, projectName string) string {
	cands := []string{
		filepath.Join(buildRoot, projectName+".elf"),
		filepath.Join(buildRoot, "build", projectName+".elf"),
	}
	for _, c := range cands {
		if fileExists(c) {
			return c
		}
	}
	found := ""
	_ = filepath.WalkDir(buildRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(filepath.Base(path), "_firmware") {
				return filepath.SkipDir
			}
			return nil
		}
		if found == "" && strings.HasSuffix(strings.ToLower(d.Name()), ".elf") {
			found = path
		}
		return nil
	})
	return found
}

func runObjcopy(objcopy, mode, inPath, outPath string) error {
	exe := objcopy
	if strings.TrimSpace(exe) == "" {
		exe = "arm-none-eabi-objcopy"
	}
	args := []string{"-O", mode, inPath, outPath}
	if mode == "binary" {
		args = []string{"-O", "binary", inPath, outPath}
	} else if mode == "ihex" {
		args = []string{"-O", "ihex", inPath, outPath}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("objcopy (%s) 失败：%v %s", mode, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func packageFirmwareArtifacts(elfPath, objcopy, tmpRoot, projectName string) ([]FirmwareArtifact, error) {
	artDir := filepath.Join(tmpRoot, "_firmware_artifacts")
	if err := os.MkdirAll(artDir, 0o755); err != nil {
		return nil, err
	}
	base := sanitizeFileBase(projectName)
	// 1) ELF (debug / GDB / programmer input).
	elfData, err := os.ReadFile(elfPath)
	if err != nil {
		return nil, fmt.Errorf("读取 ELF 失败：%w", err)
	}
	elfOut := filepath.Join(artDir, base+".elf")
	if err := os.WriteFile(elfOut, elfData, 0o644); err != nil {
		return nil, err
	}
	// 2) BIN + HEX for flashing tools.
	binOut := filepath.Join(artDir, base+".bin")
	if err := runObjcopy(objcopy, "binary", elfOut, binOut); err != nil {
		return nil, err
	}
	hexOut := filepath.Join(artDir, base+".hex")
	if err := runObjcopy(objcopy, "ihex", elfOut, hexOut); err != nil {
		return nil, err
	}
	// 3) Optional map file from the linker.
	mapOut := filepath.Join(artDir, base+".map")
	if mapData, err := os.ReadFile(filepath.Join(filepath.Dir(elfPath), base+".map")); err == nil {
		_ = os.WriteFile(mapOut, mapData, 0o644)
	} else if mapData, err := os.ReadFile(filepath.Join(filepath.Dir(elfPath), filepath.Base(elfPath)+".map")); err == nil {
		_ = os.WriteFile(mapOut, mapData, 0o644)
	} else if mapData, err := os.ReadFile(filepath.Join(filepath.Dir(elfPath), strings.TrimSuffix(filepath.Base(elfPath), ".elf")+".map")); err == nil {
		_ = os.WriteFile(mapOut, mapData, 0o644)
	}

	order := []struct {
		path string
		kind string
	}{
		{elfOut, "elf"}, {binOut, "bin"}, {hexOut, "hex"}, {mapOut, "map"},
	}
	out := []FirmwareArtifact{}
	for _, it := range order {
		st, err := os.Stat(it.path)
		if err != nil || st.IsDir() || st.Size() == 0 {
			continue
		}
		out = append(out, FirmwareArtifact{Name: filepath.Base(it.path), Path: it.path, Kind: it.kind, Bytes: st.Size()})
	}
	return out, nil
}

func copyArtifactsToFirmwareDir(artifacts []FirmwareArtifact, fwDir string) ([]FirmwareArtifact, error) {
	if err := os.MkdirAll(fwDir, 0o755); err != nil {
		return nil, err
	}
	final := make([]FirmwareArtifact, 0, len(artifacts))
	for _, a := range artifacts {
		data, err := os.ReadFile(a.Path)
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(fwDir, filepath.Base(a.Name))
		// Write to a temp sibling then rename so a failed build never leaves a
		// half-written firmware file.
		tmp := dst + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return nil, err
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return nil, err
		}
		final = append(final, FirmwareArtifact{Name: filepath.Base(dst), Path: dst, Kind: a.Kind, Bytes: int64(len(data))})
	}
	return final, nil
}

func compileFirmwareProject(proj *Project, orig *Project, armGCC *CompilerInfo) *CompileResult {
	start := time.Now()
	res := &CompileResult{
		TargetChip:  proj.Chip,
		ProjectTool: proj.Settings.Toolchain,
		Toolchain:   "arm-none-eabi-gcc",
		Compiler:    armGCC.Path,
	}
	if armGCC.Family == "riscv-gcc" || strings.Contains(strings.ToLower(filepath.Base(armGCC.Path)), "riscv") {
		res.Toolchain = "riscv64-unknown-elf-gcc"
	}
	tmpRoot, tmpErr := os.MkdirTemp("", "tilemcu-fw-*")
	if tmpErr != nil {
		res.Message = "创建临时构建目录失败：" + tmpErr.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	defer os.RemoveAll(tmpRoot)

	makeTool := findMakeTool()
	if makeTool == "" {
		res.Skipped = append(res.Skipped, "make")
		res.Message = "未生成固件：未找到 make（mingw32-make/make）。已检测到 GCC 工具链但缺少 make，请把 make 加入 PATH 或设置 TILEMCU_MAKE 环境变量。未改动导出目录和源码。"
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}

	buildProj := proj.DeepCopy()
	buildProj.EnsureSettings()
	// Firmware builds always use the GNU Makefile layout in a temp sandbox;
	// the user's saved target/export settings stay untouched.
	buildProj.Settings.TargetPlatform = "makefile"
	buildProj.Settings.Toolchain = "gnu"
	if _, err := ExportProject(buildProj, tmpRoot); err != nil {
		res.Message = "准备临时固件工程失败：" + err.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	imported := projectedImported(buildProj)
	buildRoot := tmpRoot
	if imported {
		buildRoot = filepath.Join(tmpRoot, "TileMCU")
	}
	gp := GenerateProjectForTarget(buildProj)
	projectName := sanitizeFileBase(buildProj.Name)
	res.CheckedFiles = countCSources(buildRoot)

	objcopy := findGCCCompanion(armGCC.Path, "objcopy")
	sizeTool := findGCCCompanion(armGCC.Path, "size")
	// Forward slashes keep tool paths working when GNU make falls back to a
	// POSIX shell for recipes that contain quoted include paths with spaces.
	args := []string{"-f", "Makefile", "all", "CC=" + filepath.ToSlash(armGCC.Path)}
	if objcopy != "" {
		args = append(args, "OBJCOPY="+filepath.ToSlash(objcopy))
	}
	if sizeTool != "" {
		args = append(args, "SIZE="+filepath.ToSlash(sizeTool))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, makeTool, args...)
	cmd.Dir = buildRoot
	// Help Makefile shell recipes find the detected compiler directory.
	extraPath := filepath.Dir(armGCC.Path) + string(os.PathListSeparator) + filepath.Dir(makeTool)
	cmd.Env = append(os.Environ(), "PATH="+extraPath+string(os.PathListSeparator)+os.Getenv("PATH"))
	res.Command = fmt.Sprintf("%s %s", makeTool, strings.Join(args, " "))
	runStart := time.Now()
	rawBytes, runErr := cmd.CombinedOutput()
	res.DurationMS = time.Since(runStart).Milliseconds()
	rawOut := string(rawBytes)
	res.Output = strings.TrimSpace(sanitizeCompileOutput(rawOut, buildRoot, tmpRoot))

	diags := parseCompilerOutput(rawOut)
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

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		res.Message = "固件编译超时（180 秒），未改动导出目录和源码。"
		return res
	}
	if runErr != nil {
		res.OK = false
		if res.Errors == 0 {
			if ee := (*exec.ExitError)(nil); errors.As(runErr, &ee) {
				res.Message = fmt.Sprintf("固件编译失败（退出码 %d），未修改导出目录和源码。请查看完整构建输出。", ee.ExitCode())
			} else {
				res.Message = "调用 " + armGCC.Label + " / make 失败：" + runErr.Error() + "（未改动导出目录和源码）"
			}
		} else {
			res.Message = fmt.Sprintf("固件编译失败：发现 %d 个错误、%d 个警告，未改动导出目录和源码。", res.Errors, res.Warnings)
		}
		return res
	}

	elf := findBuiltELF(buildRoot, projectName)
	if elf == "" {
		res.OK = false
		res.Message = "构建命令已结束，但没有找到生成的 .elf 固件，未改动导出目录和源码。请查看完整构建输出。"
		return res
	}
	tmpArts, err := packageFirmwareArtifacts(elf, objcopy, tmpRoot, projectName)
	if err != nil {
		res.OK = false
		res.Message = "固件打包失败：" + err.Error() + "（未改动导出目录和源码）"
		return res
	}
	fwDir := firmwareOutputDir(orig)
	finalArts, err := copyArtifactsToFirmwareDir(tmpArts, fwDir)
	if err != nil {
		res.OK = false
		res.Message = "写入固件目录失败：" + err.Error()
		return res
	}
	res.OK = res.Errors == 0
	res.Firmware = finalArts
	res.OutputDir = fwDir
	names := []string{}
	for _, a := range finalArts {
		names = append(names, a.Name)
	}
	sort.Strings(names)
	if res.OK {
		if res.Warnings > 0 {
			res.Message = fmt.Sprintf("固件已生成并可烧录（%d 条警告）：%s。未改动导出目录和源码。", res.Warnings, strings.Join(names, "、"))
		} else {
			res.Message = fmt.Sprintf("固件已生成并可烧录：%s。未改动导出目录和源码。", strings.Join(names, "、"))
		}
	} else {
		res.Message = fmt.Sprintf("固件已生成但编译过程中有 %d 个错误：%s。未改动导出目录和源码。", res.Errors, strings.Join(names, "、"))
	}
	return res
}
