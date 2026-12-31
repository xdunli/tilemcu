package main

import (
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ImportReport summarizes a messy-project import.
type ImportReport struct {
	Folder         string
	Mode           string
	Chip           string
	FilesKept      int
	Functions      int
	Routines       int
	PatternBlocks  int
	FallbackBlocks int
	Modules        []string
	Notes          []string
	DetectedMain   string
}

// CFunc is one function extracted from a C/C++ source file.
type CFunc struct {
	Name      string
	Signature string
	Body      string
	File      string
	Line      int
}

func hasNulByte(data []byte) bool {
	for _, b := range data {
		if b == 0 {
			return true
		}
	}
	return false
}

var maxImportedBytes = 48 * 1024 * 1024
var maxImportedFiles = 3000

var textExtensions = map[string]bool{
	".c": true, ".h": true, ".cpp": true, ".cc": true, ".cxx": true, ".hpp": true, ".hh": true,
	".s": true, ".S": true, ".uvprojx": true, ".uvoptx": true, ".uvproj": true, ".uvopt": true,
	".ioc": true, ".ld": true, ".sct": true, ".icf": true, ".ini": true, ".txt": true,
	".md": true, ".json": true, ".cmake": true, ".mk": true, ".py": true, ".bat": true,
	".sh": true, ".xml": true, ".yaml": true, ".yml": true, ".toml": true, ".cfg": true,
	".conf": true, ".inl": true, ".inc": true, ".asm": true, ".dts": true, ".dtsi": true,
}

var skipImportDirs = map[string]bool{
	".git": true, ".svn": true, ".hg": true, "node_modules": true, "__pycache__": true,
	"objects": true, "listings": true, "build": true, "debug": true, "release": true,
	"rte": true, ".vs": true, ".idea": true, "out": true, "target": true,
}

var skipParseDirs = map[string]bool{
	"drivers": true, "hal": true, "cmsis": true, "stm32f10x_fwlib": true, "stm32f4xx_fwlib": true,
	"stm32f0xx_fwlib": true, "stm32f3xx_fwlib": true, "usmart": true, "middlewares": true,
	"sdk": true, "libraries": true, "library": true, "freertos": true,
	"rt-thread": true, "rtthread": true, "zephyr": true, "esp-idf": true, "tools": true,
	"mdkproject": true, "mdk-arm": true, "toolchain": true, "assets": true, "docs": true,
}

var skipFuncPrefixes = []string{}

// normalizeImportedArchive strips ARMCC debug info and normalizes the ELF
// symbol table ordering inside legacy Keil .lib archives so GNU ld accepts
// their object members. Falls back to the original bytes when objcopy is not
// available or the file is not an archive.
func normalizeImportedArchive(raw []byte) []byte {
	if !bytes.HasPrefix(raw, []byte("!<arch>\n")) {
		return raw
	}
	objcopy, err := exec.LookPath("arm-none-eabi-objcopy")
	if err != nil {
		objcopy = ""
		for _, cand := range []string{
			`D:\arm-gnu-toolchain\bin\arm-none-eabi-objcopy.exe`,
			`C:\Program Files (x86)\GNU Arm Embedded Toolchain\bin\arm-none-eabi-objcopy.exe`,
		} {
			if st, serr := os.Stat(cand); serr == nil && !st.IsDir() {
				objcopy = cand
				break
			}
		}
	}
	if objcopy == "" {
		return raw
	}
	dir, err := os.MkdirTemp("", "tilemcu-lib-*")
	if err != nil {
		return raw
	}
	defer os.RemoveAll(dir)
	inPath := filepath.Join(dir, "in.lib")
	outPath := filepath.Join(dir, "out.lib")
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		return raw
	}
	cmd := exec.Command(objcopy, "--strip-debug", inPath, outPath)
	if err := cmd.Run(); err != nil {
		return raw
	}
	outRaw, err := os.ReadFile(outPath)
	if err != nil || len(outRaw) == 0 || !bytes.HasPrefix(outRaw, []byte("!<arch>\n")) {
		return raw
	}
	return outRaw
}

func ImportProjectFromFolder(root string) (*Project, *ImportReport, error) {
	root = strings.TrimSpace(root)
	info, err := os.Stat(root)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		root = filepath.Dir(root)
	}
	absRoot, _ := filepath.Abs(root)
	report := &ImportReport{Folder: absRoot}

	// 1) If the folder is (or contains) a TileMCU project file, load it directly.
	jsonCandidates := []string{
		filepath.Join(absRoot, "project.tilemcu.json"),
		filepath.Join(absRoot, "TileMCU", "project.tilemcu.json"),
		filepath.Join(absRoot, "tilemcu.project.json"),
	}
	for _, cand := range jsonCandidates {
		if raw, err := os.ReadFile(cand); err == nil {
			p, err := projectFromJSON(string(raw))
			if err == nil {
				p.NormalizeForChip()
				report.Mode = "TileMCU 工程文件"
				report.Chip = p.Chip
				report.FilesKept = len(p.ImportedFiles) + len(p.ImportedBin)
				report.Functions = 0
				report.Routines = len(p.Routines)
				report.Notes = append(report.Notes, "已直接载入 TileMCU 工程："+cand)
				return p, report, nil
			}
		}
	}

	projectName := filepath.Base(absRoot)
	report.Mode = "C / Keil 工程识别"
	chip := DetectChipFromText(absRoot)
	moduleHits := map[string]bool{}
	importedFiles := map[string]string{}
	importedBin := map[string]string{}
	importedRaw := map[string]string{}
	importedEncoding := map[string]string{}
	analysis := map[string]string{}
	totalBytes := 0
	filesKept := 0

	_ = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(absRoot, path)
		if err != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			name := strings.ToLower(d.Name())
			if skipImportDirs[name] {
				return filepath.SkipDir
			}
			return nil
		}
		if filesKept >= maxImportedFiles || totalBytes >= maxImportedBytes {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		base := d.Name()
		isLib := ext == ".lib" || ext == ".a"
		isSpecial := strings.EqualFold(base, "Makefile") || strings.EqualFold(base, "CMakeLists.txt") || strings.EqualFold(base, "Kconfig") || strings.EqualFold(base, "prj.conf")
		if !textExtensions[ext] && !isSpecial && !isLib {
			return nil
		}
		info, err := d.Info()
		limit := int64(768 * 1024)
		if isLib {
			limit = 32 * 1024 * 1024
		}
		if err != nil || info.Size() > limit {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if len(raw) == 0 {
			return nil
		}
		if totalBytes+len(raw) > maxImportedBytes {
			return nil
		}
		if isLib {
			// Prebuilt static archives (e.g. vendor UWB ranging/SDK libraries)
			// cannot be decoded as text; keep them byte-exact for linking.
			totalBytes += len(raw)
			filesKept++
			importedBin[relSlash] = base64.StdEncoding.EncodeToString(normalizeImportedArchive(raw))
			return nil
		}
		// Skip binary files even if extension looks like text.
		probe := raw
		if len(probe) > 1024 {
			probe = probe[:1024]
		}
		for _, b := range probe {
			if b == 0 {
				return nil
			}
		}
		totalBytes += len(raw)
		filesKept++
		var text string
		if utf8.Valid(raw) {
			text = string(raw)
			importedFiles[relSlash] = text
		} else if decoded, derr := simplifiedchinese.GBK.NewDecoder().Bytes(raw); derr == nil && utf8.Valid(decoded) && !hasNulByte(decoded) {
			// Legacy Keil projects are commonly GBK/GB2312 encoded. Decode to
			// UTF-8 for editing and remember to encode back on export.
			text = string(decoded)
			importedFiles[relSlash] = text
			importedRaw[relSlash] = base64.StdEncoding.EncodeToString(raw)
			importedEncoding[relSlash] = "gbk"
		} else {
			importedBin[relSlash] = base64.StdEncoding.EncodeToString(raw)
			text = strings.ToValidUTF8(string(raw), "?")
		}
		lowerRel := strings.ToLower(relSlash)
		lowerText := strings.ToLower(text)
		snippet := text
		if len(snippet) > 4000 {
			snippet = snippet[:4000]
		}
		if chip == nil {
			chip = DetectChipFromText(lowerRel + "\n" + snippet)
		}
		detectModules(lowerRel, lowerText, moduleHits)
		// Only user-looking C/C++ files feed the function splitter.
		if ext == ".c" || ext == ".cpp" || ext == ".cc" || ext == ".cxx" || ext == ".ino" {
			if shouldParseSourceForImport(relSlash) {
				analysis[relSlash] = text
			}
		}
		return nil
	})

	keilCfg := ParseKeilProjectConfig(importedFiles, projectName)
	if keilCfg.Found {
		filesKept += captureExternalKeilDependencies(absRoot, &keilCfg, importedFiles, importedBin, importedRaw, importedEncoding)
	}
	cmakeCfg := CMakeConfig{}
	if !keilCfg.Found {
		cmakeCfg = ParseCMakeProjectConfig(importedFiles)
	}
	if keilCfg.Found && keilCfg.Device != "" {
		if c := KeilDeviceToChip(keilCfg.Device); c != nil {
			chip = c
		}
	} else if cmakeCfg.Found && cmakeCfg.ChipHint != "" {
		if c := DetectChipFromText(cmakeCfg.ChipHint); c != nil {
			chip = c
		}
	}
	if chip == nil {
		chip = ChipByName(DefaultChipName)
		report.Notes = append(report.Notes, "未在工程中识别到明确芯片型号，默认使用 "+DefaultChipName+"（可在顶部随时切换）")
	}
	report.Chip = chip.Name

	// Extract functions in deterministic file order; user/main files first.
	funcs := extractFuncsFromTexts(analysis)
	report.Functions = len(funcs)

	proj := NewProject(projectName, chip.Name)
	proj.ImportedFrom = absRoot
	proj.PreserveSourceTree = true
	proj.ImportedFiles = importedFiles
	proj.ImportedBin = importedBin
	proj.ImportedRaw = importedRaw
	proj.ImportedEncoding = importedEncoding
	mainRoutine := proj.Main()
	mainRoutine.Blocks = []*Block{}
	mainRoutine.Edges = []Edge{}
	mainRoutine.Imported = true

	mainFound, subCount := buildRoutinesFromFuncs(proj, funcs, report)
	if !mainFound {
		report.Notes = append(report.Notes, "未识别到 main() 函数，已创建空白主程序画布，所有源码与函数均已保留")
	}
	if keilCfg.Found {
		ApplyKeilConfigToProject(proj, keilCfg)
		msg := "已读取 Keil 工程配置：" + keilCfg.File
		if keilCfg.TargetName != "" {
			msg += "（Target " + keilCfg.TargetName + "）"
		}
		msg += " · 芯片 " + proj.Chip + " · 编译器 " + proj.Settings.Toolchain + " · " + proj.Settings.OptLevel + " · " + strings.ToUpper(proj.Settings.CStandard)
		msg += " · 宏定义 " + itoa(len(proj.Settings.Defines)) + " 个 · 头文件路径 " + itoa(len(proj.Settings.IncludePaths)) + " 个"
		if keilCfg.ScatterFile != "" {
			msg += " · 分散加载 " + keilCfg.ScatterFile
		}
		proj.ImportNotes = append(proj.ImportNotes, msg)
	} else if cmakeCfg.Found {
		ApplyCMakeConfigToProject(proj, cmakeCfg)
		msg := "已读取 CMake 工程配置：" + cmakeCfg.File + " · 工具链 " + proj.Settings.Toolchain + " · " + proj.Settings.OptLevel + " · " + strings.ToUpper(proj.Settings.CStandard)
		msg += " · 宏定义 " + itoa(len(proj.Settings.Defines)) + " 个 · 头文件路径 " + itoa(len(proj.Settings.IncludePaths)) + " 个"
		proj.ImportNotes = append(proj.ImportNotes, msg)
	}

	proj.BusinessCode = "/* 导入工程保留的业务代码区域：可继续在此编写全局变量、辅助函数等文件作用域代码。 */\n"
	if mainFound && mainRoutine.SourceRef != "" {
		parts := strings.SplitN(mainRoutine.SourceRef, ":", 2)
		if src, ok := importedFiles[parts[0]]; ok {
			if preamble := ExtractFileScopePreamble(src); strings.TrimSpace(preamble) != "" {
				proj.BusinessCode = "/* 原 main 源文件（" + parts[0] + "）的文件作用域声明：头文件 / 宏 / 类型 / 全局变量 / 原型 */\n" + preamble + "\n"
			}
		}
	}
	// Module hints.
	moduleList := []string{}
	for _, m := range ListModules() {
		if moduleHits[m.Name] {
			moduleList = append(moduleList, m.Name)
		}
	}
	report.Modules = moduleList

	noteHead := "已识别工程文件：" + itoa(filesKept) + " 个（原样保留，导出时一并写出）"
	proj.ImportNotes = append(proj.ImportNotes, noteHead)
	if len(funcs) > 0 {
		proj.ImportNotes = append(proj.ImportNotes, "已拆分函数："+itoa(len(funcs))+" 个（main + "+itoa(subCount)+" 个子程序）")
	} else {
		proj.ImportNotes = append(proj.ImportNotes, "未识别到 C 函数定义：源码已保留，可在画布中手动添加代码块")
	}
	if mainFound {
		proj.ImportNotes = append(proj.ImportNotes, "主程序来源："+report.DetectedMain)
	}
	if report.PatternBlocks+report.FallbackBlocks > 0 {
		proj.ImportNotes = append(proj.ImportNotes, "逆向图形化：已识别并转换为图形块 "+itoa(report.PatternBlocks)+" 个；无法识别的语句以原生 C 代码块无损保留 "+itoa(report.FallbackBlocks)+" 个")
	}
	if len(moduleList) > 0 {
		proj.ImportNotes = append(proj.ImportNotes, "检测到无线模块线索："+strings.Join(moduleList, "、"))
	}
	if len(importedBin) > 0 {
		proj.ImportNotes = append(proj.ImportNotes, "非 UTF-8 源码以 Base64 原样保留："+itoa(len(importedBin))+" 个")
	}
	report.FilesKept = filesKept
	report.Routines = len(proj.Routines)
	report.Notes = append(report.Notes, proj.ImportNotes...)
	return proj, report, nil
}

func isExternalKeilPath(rel string) bool {
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	return rel == ".." || strings.HasPrefix(rel, "../")
}

func keilDependencyInternalPath(rel string) (string, bool) {
	clean := path.Clean(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"))
	if !strings.HasPrefix(clean, "../") && clean != ".." {
		return "", false
	}
	for strings.HasPrefix(clean, "../") {
		clean = strings.TrimPrefix(clean, "../")
	}
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "/") || strings.Contains(clean, ":") {
		return "", false
	}
	return "_keil_deps/" + clean, true
}

// captureExternalKeilDependencies brings shared driver folders referenced by a
// Keil project (e.g. ../../Libraries and ../../Utilities) into the imported
// project so the exported tree is self-contained and compilable.
func captureExternalKeilDependencies(absRoot string, cfg *KeilConfig, importedFiles, importedBin, importedRaw, importedEncoding map[string]string) int {
	if cfg == nil || !cfg.Found {
		return 0
	}
	added := 0
	const maxDepFiles = 600
	readText := func(orig string) (string, string, string, bool) {
		data, err := os.ReadFile(orig)
		if err != nil || len(data) == 0 || len(data) > 2*1024*1024 || hasNulByte(data) {
			return "", "", "", false
		}
		if utf8.Valid(data) {
			return string(data), "", "", true
		}
		if decoded, derr := simplifiedchinese.GBK.NewDecoder().Bytes(data); derr == nil && utf8.Valid(decoded) && !hasNulByte(decoded) {
			return string(decoded), "gbk", base64.StdEncoding.EncodeToString(data), true
		}
		return "", "", "", false
	}
	addFile := func(origRel, internal string) bool {
		if _, ok := importedFiles[internal]; ok {
			return true
		}
		if _, ok := importedBin[internal]; ok {
			return true
		}
		if added >= maxDepFiles {
			return false
		}
		text, enc, rawB64, ok := readText(filepath.Join(absRoot, filepath.FromSlash(origRel)))
		if !ok {
			return false
		}
		importedFiles[internal] = text
		if enc == "gbk" {
			importedEncoding[internal] = "gbk"
			if rawB64 != "" {
				importedRaw[internal] = rawB64
			}
		}
		added++
		return true
	}
	for i, src := range cfg.SourceFiles {
		if !isExternalKeilPath(src) {
			continue
		}
		internal, ok := keilDependencyInternalPath(src)
		if !ok {
			continue
		}
		if addFile(src, internal) {
			cfg.SourceFiles[i] = internal
		}
	}
	for i, inc := range cfg.IncludePaths {
		if !isExternalKeilPath(inc) {
			continue
		}
		dir := filepath.Join(absRoot, filepath.FromSlash(inc))
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		count := 0
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() || added >= maxDepFiles {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if ext != ".h" && ext != ".inc" && ext != ".c" {
				return nil
			}
			relToRoot, rerr := filepath.Rel(absRoot, p)
			if rerr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(relToRoot)
			internal, ok := keilDependencyInternalPath(relSlash)
			if !ok {
				return nil
			}
			if addFile(relSlash, internal) {
				count++
			}
			return nil
		})
		internalDir, ok := keilDependencyInternalPath(inc)
		if ok && count > 0 {
			cfg.IncludePaths[i] = internalDir
		}
	}
	return added
}

// ImportSourceFile imports a single .c/.h source file (file-level import) into
// a fresh TileMCU project. C files are split into functions and reverse-parsed
// into visual blocks; headers are kept verbatim as native file-scope code.
func ImportSourceFile(path string) (*Project, *ImportReport, error) {
	abs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return nil, nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, nil, err
	}
	if info.IsDir() {
		return ImportProjectFromFolder(abs)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil, nil, err
	}
	text := ""
	enc := ""
	if utf8.Valid(raw) {
		text = string(raw)
	} else if decoded, derr := simplifiedchinese.GBK.NewDecoder().Bytes(raw); derr == nil && utf8.Valid(decoded) && !hasNulByte(decoded) {
		text = string(decoded)
		enc = "gbk"
	} else {
		text = strings.ToValidUTF8(string(raw), "?")
	}
	base := filepath.Base(abs)
	ext := strings.ToLower(filepath.Ext(base))
	name := strings.TrimSuffix(base, filepath.Ext(base))
	report := &ImportReport{Folder: abs, Mode: "单文件导入"}

	chip := DetectChipFromText(text)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
		report.Notes = append(report.Notes, "未在文件中识别到芯片型号，默认使用 "+DefaultChipName)
	}
	report.Chip = chip.Name

	proj := NewProject(name, chip.Name)
	proj.ImportedFrom = filepath.Dir(abs)
	proj.ImportedFiles = map[string]string{base: text}
	if enc == "gbk" {
		proj.ImportedEncoding = map[string]string{base: "gbk"}
	}
	mainRoutine := proj.Main()
	mainRoutine.Blocks = []*Block{}
	mainRoutine.Edges = []Edge{}
	mainRoutine.Imported = true

	moduleHits := map[string]bool{}
	detectModules(strings.ToLower(base), strings.ToLower(text), moduleHits)
	for _, m := range ListModules() {
		if moduleHits[m.Name] {
			report.Modules = append(report.Modules, m.Name)
		}
	}

	if ext == ".c" || ext == ".cpp" || ext == ".cc" || ext == ".cxx" || ext == ".ino" {
		funcs := extractFuncsFromTexts(map[string]string{base: text})
		report.Functions = len(funcs)
		mainFound, subCount := buildRoutinesFromFuncs(proj, funcs, report)
		if len(funcs) == 0 {
			b := &Block{ID: proj.NextBlockID(), Type: "code.raw", Label: "导入的源码 " + base, Params: map[string]string{"code": strings.TrimSpace(text)}}
			mainRoutine.Blocks = append(mainRoutine.Blocks, b)
			report.FallbackBlocks++
		}
		proj.ImportNotes = append(proj.ImportNotes, "单文件导入："+base+"，拆分函数 "+itoa(len(funcs))+" 个（main + "+itoa(subCount)+" 个子程序）")
		proj.ImportNotes = append(proj.ImportNotes, "逆向图形化：已识别并转换为图形块 "+itoa(report.PatternBlocks)+" 个；无法识别的语句以原生 C 代码块无损保留 "+itoa(report.FallbackBlocks)+" 个")
		if !mainFound && len(funcs) > 0 {
			proj.ImportNotes = append(proj.ImportNotes, "文件中没有 main()，函数已全部拆分为左侧子程序画布")
		}
	} else {
		// Headers and other text files: preserve full contents in a native
		// file-scope block so they stay visible and editable.
		b := &Block{ID: proj.NextBlockID(), Type: "code.global", Label: "导入的文件 " + base, Params: map[string]string{"code": strings.TrimSpace(text)}}
		mainRoutine.Blocks = append(mainRoutine.Blocks, b)
		report.FallbackBlocks = 1
		proj.ImportNotes = append(proj.ImportNotes, "单文件导入："+base+"，已作为原生 C 代码块保留在文件作用域")
	}
	proj.AutoLayout(mainRoutine)
	report.FilesKept = 1
	report.Routines = len(proj.Routines)
	report.Notes = append(report.Notes, proj.ImportNotes...)
	return proj, report, nil
}

func extractFuncsFromTexts(analysis map[string]string) []CFunc {
	paths := make([]string, 0, len(analysis))
	for rel := range analysis {
		paths = append(paths, rel)
	}
	sort.SliceStable(paths, func(i, j int) bool {
		pi, pj := importFilePriority(paths[i]), importFilePriority(paths[j])
		if pi != pj {
			return pi < pj
		}
		return paths[i] < paths[j]
	})
	funcs := []CFunc{}
	for _, rel := range paths {
		fs := ExtractCFunctions(analysis[rel])
		for _, f := range fs {
			if shouldSkipImportedFunction(f) {
				continue
			}
			f.File = filepath.ToSlash(rel)
			funcs = append(funcs, f)
			if len(funcs) >= 5000 {
				return funcs
			}
		}
	}
	return funcs
}

// buildRoutinesFromFuncs creates routine entries for imported functions and
// reverse-parses each body into visual blocks (with native C fallback).
func buildRoutinesFromFuncs(proj *Project, funcs []CFunc, report *ImportReport) (bool, int) {
	mainRoutine := proj.Main()
	known := map[string]string{}
	mainFound := false
	var mainFunc *CFunc
	subFuncs := []*CFunc{}
	subRoutines := []*Routine{}
	usedNames := map[string]bool{"main": true, "主程序": true}

	for i := range funcs {
		f := &funcs[i]
		if f.Name == "main" {
			if !mainFound {
				mainFound = true
				mainFunc = f
				if report != nil {
					report.DetectedMain = f.File + ":" + itoa(f.Line)
				}
			}
			continue
		}
		name := f.Name
		idBase := sanitizeCIdent(name)
		if idBase == "" {
			idBase = "func"
		}
		id := idBase
		for n := 2; proj.RoutineByID(id) != nil || id == proj.MainRoutine; n++ {
			id = idBase + "_" + itoa(n)
		}
		routineName := name
		if usedNames[routineName] {
			for n := 2; usedNames[routineName]; n++ {
				routineName = name + "_" + itoa(n)
			}
		}
		usedNames[routineName] = true
		r := &Routine{
			ID:        id,
			Name:      routineName,
			Signature: f.Signature,
			Imported:  true,
			SourceRef: f.File + ":" + itoa(f.Line),
			Blocks:    []*Block{},
			Edges:     []Edge{},
		}
		proj.Routines = append(proj.Routines, r)
		if _, exists := known[name]; !exists {
			known[name] = id
		}
		subFuncs = append(subFuncs, f)
		subRoutines = append(subRoutines, r)
	}

	if mainFound && mainFunc != nil {
		mainRoutine.SourceRef = mainFunc.File + ":" + itoa(mainFunc.Line)
		stats := ParseImportedBody(proj, mainRoutine, mainFunc.Body, known)
		if report != nil {
			report.PatternBlocks += stats.Matched
			report.FallbackBlocks += stats.Fallback
		}
		proj.AutoLayout(mainRoutine)
	}
	for idx, r := range subRoutines {
		f := subFuncs[idx]
		stats := ParseImportedBody(proj, r, f.Body, known)
		if report != nil {
			report.PatternBlocks += stats.Matched
			report.FallbackBlocks += stats.Fallback
		}
		proj.AutoLayout(r)
	}
	return mainFound, len(proj.Routines)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func importFilePriority(rel string) int {
	low := strings.ToLower(rel)
	base := filepath.Base(low)
	if base == "main.c" || base == "main.cpp" {
		return 0
	}
	if strings.Contains(low, "firmware") || strings.Contains(low, "app") || strings.Contains(low, "user") ||
		strings.Contains(low, "bsp") || strings.Contains(low, "hal_compat") || strings.HasPrefix(low, "src/") {
		return 1
	}
	if strings.Contains(low, "radio") || strings.Contains(low, "driver") || strings.Contains(low, "pan312") {
		return 2
	}
	return 3
}

func shouldParseSourceForImport(rel string) bool {
	parts := strings.Split(strings.ToLower(rel), "/")
	for i, seg := range parts {
		if i == len(parts)-1 {
			break
		}
		if skipParseDirs[seg] {
			return false
		}
	}
	base := strings.ToLower(parts[len(parts)-1])
	if strings.HasPrefix(base, "startup_") || strings.HasPrefix(base, "core_cm") || strings.HasPrefix(base, "system_stm32") {
		return false
	}
	if strings.HasPrefix(base, "stm32f10x_") && base != "stm32f10x_it.c" {
		return false
	}
	if strings.HasPrefix(base, "stm32f1xx_hal_") || strings.HasPrefix(base, "stm32f4xx_hal_") {
		return false
	}
	return true
}

func shouldSkipImportedFunction(f CFunc) bool {
	if f.Name == "" || f.Name == "main" {
		return false
	}
	// Keep every function defined in the project's own C files — including
	// HAL callbacks (HAL_TIM_PeriodElapsedCallback / HAL_GPIO_EXTI_Callback),
	// interrupt handlers and __-prefixed helpers. Vendor SDK files are already
	// filtered earlier by shouldParseSourceForImport.
	low := strings.ToLower(f.Name)
	if strings.HasPrefix(low, "assert_") || strings.HasPrefix(low, "debug_") {
		return true
	}
	return false
}

func detectModules(lowerRel, lowerText string, hits map[string]bool) {
	mark := func(name string) {
		if ModuleByName(name) != nil {
			hits[name] = true
		}
	}
	hay := lowerRel + "\n" + lowerText
	for _, m := range ListModules() {
		if strings.Contains(hay, strings.ToLower(m.Name)) {
			hits[m.Name] = true
		}
	}
	if strings.Contains(hay, "sx127") || strings.Contains(hay, "lora") {
		mark("Ra-01")
	}
	if strings.Contains(hay, "sx126") {
		mark("Ra-01S")
	}
	if strings.Contains(hay, "ra-02") {
		mark("Ra-02")
	}
	if strings.Contains(hay, "nrf24") {
		mark("NRF24L01P")
	}
	if strings.Contains(hay, "bk2425") {
		mark("BK2425")
	}
	if strings.Contains(hay, "ci24r1") {
		mark("CI24R1")
	}
	if strings.Contains(hay, "si24r1") {
		mark("SI24R1")
	}
	if strings.Contains(hay, "ai-sg01") || strings.Contains(hay, "aisg01") || strings.Contains(hay, "sg01") {
		mark("Ai-SG01")
	}
	if strings.Contains(hay, "bu01") {
		mark("BU01")
	}
	if strings.Contains(hay, "bu03") {
		mark("BU03")
	}
	if strings.Contains(hay, "bu04") {
		mark("BU04")
	}
	if strings.Contains(hay, "uwb") {
		mark("BU01")
	}
}

// ---- Lightweight C function parser ----

func stripCComments(s string) string {
	var b strings.Builder
	n := len(s)
	for i := 0; i < n; {
		if i+1 < n && s[i] == '/' && s[i+1] == '/' {
			i += 2
			for i < n && s[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		if i+1 < n && s[i] == '/' && s[i+1] == '*' {
			i += 2
			for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			}
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func collapseSpaces(s string) string {
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

func findMatchingBrace(src string, openIdx int) (int, bool) {
	if openIdx < 0 || openIdx >= len(src) || src[openIdx] != '{' {
		return -1, false
	}
	depth := 0
	n := len(src)
	for i := openIdx; i < n; {
		c := src[i]
		if i+1 < n && c == '/' && src[i+1] == '/' {
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < n && c == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			i += 2
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < n {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return i, true
			}
		}
		i++
	}
	return -1, false
}

func isASCIIIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func parseFuncHeader(raw string) (string, string, bool) {
	h := collapseSpaces(stripCComments(raw))
	if h == "" || len(h) > 600 {
		return "", "", false
	}
	if strings.ContainsAny(h, "#=<>|") {
		return "", "", false
	}
	if strings.HasPrefix(h, "typedef ") || strings.HasPrefix(h, "using ") || strings.HasPrefix(h, "namespace ") || strings.HasPrefix(h, "template") {
		return "", "", false
	}
	if !strings.HasSuffix(h, ")") || !strings.Contains(h, "(") {
		return "", "", false
	}
	name := functionNameFromSignature(h)
	if name == "" {
		return "", "", false
	}
	switch name {
	case "if", "for", "while", "switch", "catch", "return", "sizeof", "do", "else":
		return "", "", false
	}
	if !isASCIIIdentStart(name[0]) {
		return "", "", false
	}
	// Must have a return type / storage prefix before the function name.
	idx := strings.LastIndex(h, name)
	if idx <= 0 {
		return "", "", false
	}
	prefix := strings.TrimSpace(h[:idx])
	if prefix == "" {
		return "", "", false
	}
	return name, h, true
}

// ExtractCFunctions finds top-level C/C++ function definitions and returns
// their normalized signatures and bodies (without outer braces).
func ExtractCFunctions(src string) []CFunc {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	n := len(src)
	funcs := []CFunc{}
	topStart := 0
	for i := 0; i < n; {
		c := src[i]
		// Skip line comments at top level.
		if i+1 < n && c == '/' && src[i+1] == '/' {
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		// Skip block comments at top level.
		if i+1 < n && c == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			}
			continue
		}
		// Skip string/char literals at top level.
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < n {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		// Skip preprocessor lines at top level (including indented directives).
		if preprocLineAt(src, i) {
			i = skipPreprocLine(src, i)
			topStart = i
			continue
		}
		if c == ';' {
			topStart = i + 1
			i++
			continue
		}
		if c == '}' {
			topStart = i + 1
			i++
			continue
		}
		if c == '{' {
			headerRaw := src[topStart:i]
			name, sig, ok := parseFuncHeader(headerRaw)
			closeIdx, found := findMatchingBrace(src, i)
			if !found {
				break
			}
			if ok {
				body := src[i+1 : closeIdx]
				body = strings.Trim(body, "\n")
				// Trim trailing whitespace on each line.
				lines := strings.Split(body, "\n")
				for li := range lines {
					lines[li] = strings.TrimRight(lines[li], " \t\r")
				}
				body = strings.Join(lines, "\n")
				line := 1 + strings.Count(src[:topStart], "\n")
				lead := src[topStart:i]
				line += strings.Count(lead, "\n") - strings.Count(strings.TrimLeft(lead, " \t\n"), "\n")
				funcs = append(funcs, CFunc{
					Name:      name,
					Signature: sig,
					Body:      strings.ToValidUTF8(body, "?"),
					Line:      line,
				})
				if len(funcs) >= 2000 {
					return funcs
				}
			}
			// Skip whole top-level block (function body or extern "C" { ... }).
			i = closeIdx + 1
			topStart = i
			continue
		}
		i++
	}
	return funcs
}
