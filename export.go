package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

const (
	exportManifestFile = ".tilemcu-export.json"
	exportManifestVer  = 1
)

type exportManifest struct {
	Format    string   `json:"format"`
	Version   int      `json:"version"`
	Target    string   `json:"target"`
	Files     []string `json:"files"`
	UpdatedAt string   `json:"updatedAt"`
}

// ExportResult describes a completed export.
type ExportResult struct {
	Dest      string
	Prefix    string
	Target    string
	Files     []string
	Warnings  []string
	Preserved int
	Bytes     int
	Routines  int
	Blocks    int
	UsedMods  []string
}

func readExportManifest(dest string) *exportManifest {
	raw, err := os.ReadFile(filepath.Join(dest, exportManifestFile))
	if err != nil {
		return nil
	}
	var m exportManifest
	if json.Unmarshal(raw, &m) != nil || m.Format != "tilemcu-export" {
		return nil
	}
	return &m
}

// cleanupExportFiles removes stale files tracked by an earlier export of the
// SAME target. Switching to a different target leaves previously exported
// target files untouched, so testing/comparing multiple IDE projects in one
// folder does not delete the earlier output.
func cleanupExportFiles(dest string, old *exportManifest, planned map[string]bool, preserved map[string]bool, prefix, target string) {
	cleanupManagedBuildCache(dest, old, target)
	if old == nil || old.Target != target {
		return
	}
	for _, rel := range old.Files {
		clean, ok := safeRelPath(rel)
		if !ok || planned[clean] || preserved[clean] {
			continue
		}
		full := filepath.Join(dest, filepath.FromSlash(clean))
		if os.Remove(full) == nil {
			pruneEmptyDirs(dest, filepath.Dir(full))
		}
	}
}

// cleanupManagedBuildCache removes MounRiver Studio's generated obj/ folder
// when re-exporting over an existing TileMCU MounRiver project. Eclipse CDT
// keeps stale subdir.mk rules (for previous wasm/rt-thread extras or old
// include paths) in obj/ across an incremental build, so a re-export must
// force MRS to regenerate makefiles from the new .cproject.
func cleanupManagedBuildCache(dest string, old *exportManifest, target string) {
	if canonicalExportTarget(target) != "mounriver" {
		return
	}
	owned := old != nil && canonicalExportTarget(old.Target) == "mounriver"
	if !owned {
		raw, err := os.ReadFile(filepath.Join(dest, ".cproject"))
		if err != nil || !strings.Contains(string(raw), "TileMCU generated MounRiver Studio project") {
			return
		}
	}
	_ = os.RemoveAll(filepath.Join(dest, "obj"))
}

func pruneEmptyDirs(root, dir string) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return
	}
	cur, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	for strings.HasPrefix(cur, rootAbs+string(filepath.Separator)) {
		if os.Remove(cur) != nil {
			return
		}
		cur = filepath.Dir(cur)
	}
}

func exportErrNoTarget() error {
	return fmt.Errorf("目标平台无效，请在「导出设置」中选择 Keil / CMake / Makefile / IAR EWARM / STM32CubeIDE / MounRiver Studio / PlatformIO / Arduino IDE / VS Code / SEGGER ES / Eclipse CDT / Microchip Studio / 仅源码 之一")
}

// ---- Persistent export destination & options state (per project path / name) ----

type exportStateFile struct {
	Dirs    map[string]string `json:"dirs"`
	Options *ExportOptions    `json:"options,omitempty"`
}

func exportStateConfigPath() string {
	return filepath.Join(tileMCUConfigDir(), "export_state.json")
}

func exportProjectKey(projectPath, name string) string {
	if strings.TrimSpace(projectPath) != "" {
		if abs, err := filepath.Abs(projectPath); err == nil {
			projectPath = abs
		}
		return "file:" + strings.ToLower(filepath.Clean(projectPath))
	}
	return "name:" + strings.ToLower(strings.TrimSpace(name))
}

func readExportState() exportStateFile {
	var raw []byte
	if isBrowserRuntime() {
		b, ok := browserConfigGet("export_state.json")
		if !ok {
			return exportStateFile{Dirs: map[string]string{}}
		}
		raw = b
	} else {
		var err error
		raw, err = os.ReadFile(exportStateConfigPath())
		if err != nil {
			return exportStateFile{Dirs: map[string]string{}}
		}
	}
	var st exportStateFile
	if json.Unmarshal(raw, &st) != nil {
		return exportStateFile{Dirs: map[string]string{}}
	}
	if st.Dirs == nil {
		st.Dirs = map[string]string{}
	}
	return st
}

func writeExportState(st exportStateFile) error {
	if st.Dirs == nil {
		st.Dirs = map[string]string{}
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if isBrowserRuntime() {
		return browserConfigSet("export_state.json", raw)
	}
	path := exportStateConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func LoadRememberedExportDir(projectPath, name string) string {
	st := readExportState()
	return strings.TrimSpace(st.Dirs[exportProjectKey(projectPath, name)])
}

func SaveRememberedExportDir(projectPath, name, dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil
	}
	st := readExportState()
	st.Dirs[exportProjectKey(projectPath, name)] = dir
	return writeExportState(st)
}

// LoadRememberedExportOptions returns the last extra-export selections used by
// any project. The saved choices are global so a newly created/opened project
// inherits the previous export setup instead of starting with everything off.
func LoadRememberedExportOptions() (ExportOptions, bool) {
	st := readExportState()
	if st.Options == nil {
		return ExportOptions{}, false
	}
	return *st.Options, true
}

func SaveRememberedExportOptions(opts ExportOptions) error {
	st := readExportState()
	copyOpts := opts
	st.Options = &copyOpts
	return writeExportState(st)
}

// SaveRememberedExportState updates both the destination folder and the last
// extra-export options in one state write (used after a successful export).
func SaveRememberedExportState(projectPath, name, dir string, opts ExportOptions) error {
	st := readExportState()
	dir = strings.TrimSpace(dir)
	if dir != "" {
		st.Dirs[exportProjectKey(projectPath, name)] = dir
	}
	copyOpts := opts
	st.Options = &copyOpts
	return writeExportState(st)
}

// ExportProject writes generated C sources, build scripts, project JSON and
// (for imported projects) every preserved original source file to dest.
func ExportProject(p *Project, dest string) (*ExportResult, error) {
	return ExportProjectWithOptions(p, dest, ExportOptions{})
}

// ExportProjectWithOptions writes the selected target project plus optional
// reports and migration packages (STM32MP device-tree fragments, WASM
// simulation project, RT-Thread adaptation package) to dest.
func ExportProjectWithOptions(p *Project, dest string, opts ExportOptions) (*ExportResult, error) {
	if p == nil {
		return nil, errors.New("没有可导出的工程")
	}
	dest = strings.TrimSpace(dest)
	if dest == "" {
		return nil, errors.New("导出目录为空")
	}
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(absDest); err == nil && !st.IsDir() {
		return nil, errors.New("导出路径不是文件夹：" + absDest)
	}
	if err := os.MkdirAll(absDest, 0o755); err != nil {
		return nil, err
	}

	// Export only the single target platform saved in the project settings.
	work := p.DeepCopy()
	work.EnsureSettings()
	target := EffectiveExportTarget(work)
	if target == "" {
		return nil, exportErrNoTarget()
	}
	if reason := exportTargetUnavailableReason(work, target); reason != "" {
		return nil, errors.New(reason)
	}
	work.Settings.TargetPlatform = target
	if err := ensureDesktopSDKForProject(work, nil); err != nil {
		return nil, err
	}
	gen := generateProjectForTargetForExport(work)
	if target == "keil" && work.Settings.Toolchain == "armcc5" {
		armcc5EscapeGeneratedSources(gen)
	}
	attachEmbeddedProjectMeta(work, gen)
	imported := projectedImported(work)
	prefix := ""
	if imported {
		prefix = "TileMCU/"
	}
	extras, extraWarnings := buildExportExtras(work, opts, prefix)

	res := &ExportResult{
		Dest:     absDest,
		Target:   target,
		Prefix:   prefix,
		Warnings: append(append([]string{}, gen.Warnings...), extraWarnings...),
		Routines: gen.Routines,
		Blocks:   gen.Blocks,
		UsedMods: gen.UsedMods,
	}

	preservedSet := map[string]bool{}
	planned := map[string]bool{}
	for _, gf := range gen.Files {
		if clean, ok := safeRelPath(prefix + gf.Path); ok {
			planned[clean] = true
		}
	}
	for _, ef := range extras {
		if clean, ok := safeRelPath(ef.Path); ok {
			planned[clean] = true
		}
	}
	planned[prefix+"project.tilemcu.json"] = true
	preservedSet[prefix+"project.tilemcu.json"] = true
	for rel := range work.ImportedFiles {
		if clean, ok := safeRelPath(rel); ok {
			preservedSet[clean] = true
		}
	}
	for rel := range work.ImportedBin {
		if clean, ok := safeRelPath(rel); ok {
			preservedSet[clean] = true
		}
	}
	for rel := range work.ExtraSources {
		if clean, ok := safeRelPath(rel); ok {
			preservedSet[clean] = true
		}
	}
	cleanupExportFiles(absDest, readExportManifest(absDest), planned, preservedSet, prefix, target)

	written := map[string]bool{}
	generated := []string{}
	writeOne := func(rel string, data []byte) string {
		clean, ok := safeRelPath(rel)
		if !ok {
			return ""
		}
		full := filepath.Join(absDest, filepath.FromSlash(clean))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			res.Warnings = append(res.Warnings, "创建目录失败："+clean)
			return ""
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			res.Warnings = append(res.Warnings, "写入失败："+clean+" ("+err.Error()+")")
			return ""
		}
		written[clean] = true
		res.Files = append(res.Files, clean)
		res.Bytes += len(data)
		return clean
	}

	// 1) Preserve every original text/binary source file for imported projects.
	if imported {
		for rel, content := range work.ImportedFiles {
			data := []byte(content)
			if work.ImportedEncoding[rel] == "gbk" {
				exact := false
				// Unmodified legacy files are written back byte-for-byte so
				// non-standard CP936 bytes survive the import/export round trip.
				if rawB64 := work.ImportedRaw[rel]; rawB64 != "" {
					if raw, derr := base64.StdEncoding.DecodeString(rawB64); derr == nil {
						if decoded, derr2 := simplifiedchinese.GBK.NewDecoder().Bytes(raw); derr2 == nil && string(decoded) == content {
							data = raw
							exact = true
						}
					}
				}
				if !exact {
					if enc, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(content)); err == nil {
						data = enc
					} else {
						// Modified text may still contain decoder replacement
						// runes from malformed original bytes; encode per rune
						// and fall back to '?' for unrepresentable characters.
						data = encodeGBKBestEffort(content)
					}
				}
			}
			writeOne(rel, data)
			res.Preserved++
		}
		for rel, b64 := range work.ImportedBin {
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				res.Warnings = append(res.Warnings, "跳过损坏的 Base64 原始文件："+rel)
				continue
			}
			writeOne(rel, raw)
			res.Preserved++
		}
	}
	// Manually added / edited source files are exported in both modes.
	for rel, content := range work.ExtraSources {
		data := []byte(content)
		low := strings.ToLower(rel)
		if target == "keil" && work.Settings.Toolchain == "armcc5" && (strings.HasSuffix(low, ".c") || strings.HasSuffix(low, ".h")) {
			data = []byte(armcc5EscapeNonASCIILiterals(content))
		}
		writeOne(rel, data)
	}

	// 2) Write generated project files.
	for _, gf := range gen.Files {
		content := gf.Content
		if imported && gf.Path == "README.md" && len(work.ImportNotes) > 0 {
			content += "\n## 原工程导入记录\n\n"
			for _, note := range work.ImportNotes {
				content += "- " + note + "\n"
			}
			content += "\n> 原工程源码已按原目录结构保留在本导出目录的根目录下；上方的 TileMCU/ 是识别拆分后的可视化重构工程。\n"
		}
		if clean := writeOne(prefix+gf.Path, []byte(content)); clean != "" {
			generated = append(generated, clean)
		}
	}

	// 2.5) Optional pin/clock reports and migration packages.
	for _, ef := range extras {
		if clean := writeOne(ef.Path, ef.Data); clean != "" {
			generated = append(generated, clean)
		}
	}

	// 3) Write the editable TileMCU project document so it can be re-imported.
	rawJSON, err := json.MarshalIndent(work, "", "  ")
	if err == nil {
		if clean := writeOne(prefix+"project.tilemcu.json", rawJSON); clean != "" {
			generated = append(generated, clean)
		}
	} else {
		res.Warnings = append(res.Warnings, "项目 JSON 序列化失败："+err.Error())
	}

	// 4) Write export manifest for incremental update / stale target cleanup.
	manifest := exportManifest{
		Format:    "tilemcu-export",
		Version:   exportManifestVer,
		Target:    target,
		Files:     generated,
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	if raw, err := json.MarshalIndent(manifest, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(absDest, exportManifestFile), raw, 0o644)
	}

	return res, nil
}

// encodeGBKBestEffort encodes text as GBK rune-by-rune, replacing runes that
// have no GBK mapping with '?'.
func encodeGBKBestEffort(text string) []byte {
	var out []byte
	enc := simplifiedchinese.GBK.NewEncoder()
	for _, r := range text {
		if r == '\uFFFD' {
			out = append(out, '?')
			continue
		}
		b, err := enc.Bytes([]byte(string(r)))
		if err != nil || len(b) == 0 {
			out = append(out, '?')
			continue
		}
		out = append(out, b...)
	}
	return out
}
