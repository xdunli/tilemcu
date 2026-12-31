package main

import (
	"encoding/base64"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ImportInput is one in-memory file picked from a folder (used by the
// browser build where no local filesystem path exists).
type ImportInput struct {
	Path string
	Data []byte
}

// importCollector accumulates source files for a project import. It is shared
// by the desktop folder importer and the browser folder importer so both paths
// produce identical projects.
type importCollector struct {
	projectName      string
	report           *ImportReport
	chip             *ChipSpec
	moduleHits       map[string]bool
	importedFiles    map[string]string
	importedBin      map[string]string
	importedRaw      map[string]string
	importedEncoding map[string]string
	analysis         map[string]string
	totalBytes       int
	filesKept        int
}

func newImportCollector(projectName string, report *ImportReport) *importCollector {
	if strings.TrimSpace(projectName) == "" {
		projectName = "imported_project"
	}
	return &importCollector{
		projectName:      projectName,
		report:           report,
		moduleHits:       map[string]bool{},
		importedFiles:    map[string]string{},
		importedBin:      map[string]string{},
		importedRaw:      map[string]string{},
		importedEncoding: map[string]string{},
		analysis:         map[string]string{},
	}
}

// addFile applies the same filtering, encoding and analysis rules used for a
// desktop folder import. It reports whether the file was kept.
func (c *importCollector) addFile(relSlash string, raw []byte) bool {
	relSlash = strings.TrimSpace(strings.ReplaceAll(relSlash, "\\", "/"))
	relSlash = strings.TrimPrefix(path.Clean(relSlash), "./")
	if relSlash == "" || relSlash == "." || relSlash == ".." || strings.HasPrefix(relSlash, "/") || strings.HasPrefix(relSlash, "../") {
		return false
	}
	if len(raw) == 0 {
		return false
	}
	ext := strings.ToLower(path.Ext(relSlash))
	base := path.Base(relSlash)
	if base == "." || base == "/" {
		return false
	}
	isLib := ext == ".lib" || ext == ".a"
	isSpecial := strings.EqualFold(base, "Makefile") || strings.EqualFold(base, "CMakeLists.txt") || strings.EqualFold(base, "Kconfig") || strings.EqualFold(base, "prj.conf")
	if !textExtensions[ext] && !isSpecial && !isLib {
		return false
	}
	limit := 768 * 1024
	if isLib {
		limit = 32 * 1024 * 1024
	}
	if len(raw) > limit {
		return false
	}
	if c.filesKept >= maxImportedFiles || c.totalBytes >= maxImportedBytes {
		return false
	}
	if c.totalBytes+len(raw) > maxImportedBytes {
		return false
	}
	if isLib {
		// Prebuilt static archives (e.g. vendor UWB ranging/SDK libraries)
		// cannot be decoded as text; keep them byte-exact for linking.
		c.totalBytes += len(raw)
		c.filesKept++
		c.importedBin[relSlash] = base64.StdEncoding.EncodeToString(normalizeImportedArchive(raw))
		return true
	}
	// Skip binary files even if extension looks like text.
	probe := raw
	if len(probe) > 1024 {
		probe = probe[:1024]
	}
	if hasNulByte(probe) {
		return false
	}
	c.totalBytes += len(raw)
	c.filesKept++
	var text string
	if utf8.Valid(raw) {
		text = string(raw)
		c.importedFiles[relSlash] = text
	} else if decoded, derr := simplifiedchinese.GBK.NewDecoder().Bytes(raw); derr == nil && utf8.Valid(decoded) && !hasNulByte(decoded) {
		// Legacy Keil projects are commonly GBK/GB2312 encoded. Decode to
		// UTF-8 for editing and remember to encode back on export.
		text = string(decoded)
		c.importedFiles[relSlash] = text
		c.importedRaw[relSlash] = base64.StdEncoding.EncodeToString(raw)
		c.importedEncoding[relSlash] = "gbk"
	} else {
		c.importedBin[relSlash] = base64.StdEncoding.EncodeToString(raw)
		text = strings.ToValidUTF8(string(raw), "?")
	}
	lowerRel := strings.ToLower(relSlash)
	lowerText := strings.ToLower(text)
	snippet := text
	if len(snippet) > 4000 {
		snippet = snippet[:4000]
	}
	if c.chip == nil {
		c.chip = DetectChipFromText(lowerRel + "\n" + snippet)
	}
	detectModules(lowerRel, lowerText, c.moduleHits)
	// Only user-looking C/C++ files feed the function splitter.
	if ext == ".c" || ext == ".cpp" || ext == ".cc" || ext == ".cxx" || ext == ".ino" {
		if shouldParseSourceForImport(relSlash) {
			c.analysis[relSlash] = text
		}
	}
	return true
}

func keilConfigHasExternalPaths(cfg *KeilConfig) bool {
	if cfg == nil || !cfg.Found {
		return false
	}
	for _, src := range cfg.SourceFiles {
		if isExternalKeilPath(src) {
			return true
		}
	}
	for _, inc := range cfg.IncludePaths {
		if isExternalKeilPath(inc) {
			return true
		}
	}
	return false
}

// build finalizes the collected files into a visual project. captureExternal
// may pull in shared driver folders referenced by a Keil project on desktop;
// browser imports pass nil and get a note when external paths were referenced.
func (c *importCollector) build(absRoot string, captureExternal func(*KeilConfig) int) (*Project, *ImportReport, error) {
	report := c.report
	projectName := c.projectName

	keilCfg := ParseKeilProjectConfig(c.importedFiles, projectName)
	if keilCfg.Found {
		if captureExternal != nil {
			c.filesKept += captureExternal(&keilCfg)
		} else if keilConfigHasExternalPaths(&keilCfg) {
			report.Notes = append(report.Notes, "工程引用了所选文件夹之外的共享驱动目录，仅导入当前文件夹内的文件")
		}
	}
	cmakeCfg := CMakeConfig{}
	if !keilCfg.Found {
		cmakeCfg = ParseCMakeProjectConfig(c.importedFiles)
	}
	chip := c.chip
	if keilCfg.Found && keilCfg.Device != "" {
		if c2 := KeilDeviceToChip(keilCfg.Device); c2 != nil {
			chip = c2
		}
	} else if cmakeCfg.Found && cmakeCfg.ChipHint != "" {
		if c2 := DetectChipFromText(cmakeCfg.ChipHint); c2 != nil {
			chip = c2
		}
	}
	if chip == nil {
		chip = ChipByName(DefaultChipName)
		report.Notes = append(report.Notes, "未在工程中识别到明确芯片型号，默认使用 "+DefaultChipName+"（可在顶部随时切换）")
	}
	report.Chip = chip.Name

	// Extract functions in deterministic file order; user/main files first.
	funcs := extractFuncsFromTexts(c.analysis)
	report.Functions = len(funcs)

	proj := NewProject(projectName, chip.Name)
	proj.ImportedFrom = absRoot
	proj.PreserveSourceTree = true
	proj.ImportedFiles = c.importedFiles
	proj.ImportedBin = c.importedBin
	proj.ImportedRaw = c.importedRaw
	proj.ImportedEncoding = c.importedEncoding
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
		if src, ok := c.importedFiles[parts[0]]; ok {
			if preamble := ExtractFileScopePreamble(src); strings.TrimSpace(preamble) != "" {
				proj.BusinessCode = "/* 原 main 源文件（" + parts[0] + "）的文件作用域声明：头文件 / 宏 / 类型 / 全局变量 / 原型 */\n" + preamble + "\n"
			}
		}
	}
	// Module hints.
	moduleList := []string{}
	for _, m := range ListModules() {
		if c.moduleHits[m.Name] {
			moduleList = append(moduleList, m.Name)
		}
	}
	report.Modules = moduleList

	noteHead := "已识别工程文件：" + itoa(c.filesKept) + " 个（原样保留，导出时一并写出）"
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
	if len(c.importedBin) > 0 {
		proj.ImportNotes = append(proj.ImportNotes, "非 UTF-8 源码以 Base64 原样保留："+itoa(len(c.importedBin))+" 个")
	}
	report.FilesKept = c.filesKept
	report.Routines = len(proj.Routines)
	report.Notes = append(report.Notes, proj.ImportNotes...)
	return proj, report, nil
}

func pathHasSkippedImportDir(relSlash string) bool {
	parts := strings.Split(relSlash, "/")
	for _, part := range parts[:len(parts)-1] {
		if skipImportDirs[strings.ToLower(part)] {
			return true
		}
	}
	return false
}

func normalizeImportFilePaths(displayName string, files []ImportInput) (string, []ImportInput) {
	projectName := strings.TrimSpace(displayName)
	cleaned := make([]ImportInput, 0, len(files))
	prefix := ""
	for _, f := range files {
		rel := strings.TrimSpace(strings.ReplaceAll(f.Path, "\\", "/"))
		rel = strings.TrimPrefix(rel, "./")
		if rel == "" || strings.HasPrefix(rel, "/") {
			continue
		}
		clean := path.Clean(rel)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			continue
		}
		if prefix == "" {
			if i := strings.IndexByte(clean, '/'); i > 0 {
				prefix = clean[:i]
			} else {
				prefix = "\x00" // mark no common top folder
			}
		}
		if prefix != "\x00" && prefix != "" {
			first := clean
			if i := strings.IndexByte(clean, '/'); i > 0 {
				first = clean[:i]
			}
			if first != prefix {
				prefix = "\x00"
			}
		}
		cleaned = append(cleaned, ImportInput{Path: clean, Data: f.Data})
	}
	if prefix != "" && prefix != "\x00" && projectName == "" {
		projectName = prefix
		trimmed := make([]ImportInput, 0, len(cleaned))
		strip := prefix + "/"
		for _, f := range cleaned {
			if strings.HasPrefix(f.Path, strip) {
				trimmed = append(trimmed, ImportInput{Path: strings.TrimPrefix(f.Path, strip), Data: f.Data})
			}
		}
		if len(trimmed) > 0 {
			cleaned = trimmed
		}
	}
	if projectName == "" {
		projectName = "imported_project"
	}
	return projectName, cleaned
}

// ImportProjectFromFiles builds a project from files picked in the browser.
// Paths are relative to the project folder. It reuses the same analysis and
// visual reverse-engineering pipeline as ImportProjectFromFolder.
func ImportProjectFromFiles(displayName string, files []ImportInput) (*Project, *ImportReport, error) {
	projectName, inputs := normalizeImportFilePaths(displayName, files)
	sort.SliceStable(inputs, func(i, j int) bool { return inputs[i].Path < inputs[j].Path })
	report := &ImportReport{Folder: projectName}

	byPath := make(map[string][]byte, len(inputs))
	for _, f := range inputs {
		byPath[f.Path] = f.Data
	}
	// 1) If the folder is (or contains) a TileMCU project file, load it directly.
	jsonCandidates := []string{
		"project.tilemcu.json",
		"TileMCU/project.tilemcu.json",
		"tilemcu.project.json",
	}
	for _, cand := range jsonCandidates {
		if raw, ok := byPath[cand]; ok {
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

	report.Mode = "C / Keil 工程识别"
	c := newImportCollector(projectName, report)
	c.chip = DetectChipFromText(projectName)
	for _, f := range inputs {
		rel := strings.ReplaceAll(path.Clean(strings.ReplaceAll(f.Path, "\\", "/")), "\\", "/")
		if rel == "." || rel == "" || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
			continue
		}
		if pathHasSkippedImportDir(rel) {
			continue
		}
		c.addFile(rel, f.Data)
	}
	return c.build(projectName, nil)
}
