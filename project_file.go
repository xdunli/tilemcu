package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	TileMCUFileFormat    = "tilemcu-project"
	TileMCUFileVersion   = 1
	TileMCUFileExtension = ".tilemcu"
	maxProjectVersionNum = 12
)

// TileProjectDoc is the single-file .tilemcu container. Older builds wrote a
// raw Project JSON to project.tilemcu.json; OpenProjectFile accepts both.
type TileProjectDoc struct {
	Format        string   `json:"format"`
	FormatVersion int      `json:"formatVersion"`
	App           string   `json:"app"`
	SavedAt       string   `json:"savedAt"`
	Project       *Project `json:"project"`
}

// EncodeProjectFile serializes a project into the .tilemcu JSON container.
func EncodeProjectFile(p *Project) ([]byte, error) {
	if p == nil {
		return nil, errors.New("工程为空")
	}
	p.EnsureSettings()
	SyncProjectHistory(p)
	doc := TileProjectDoc{
		Format:        TileMCUFileFormat,
		FormatVersion: TileMCUFileVersion,
		App:           "TileMCU",
		SavedAt:       time.Now().Format(time.RFC3339),
		Project:       p,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// OpenProjectFile loads a .tilemcu project file (or legacy raw project JSON).
func OpenProjectFile(path string) (*Project, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("文件路径为空")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeProjectFile(raw)
}

// DecodeProjectFile parses .tilemcu bytes in either container or raw format.
func DecodeProjectFile(raw []byte) (*Project, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("工程文件为空")
	}
	var probe struct {
		Format  string          `json:"format"`
		Project json.RawMessage `json:"project"`
	}
	if err := json.Unmarshal(raw, &probe); err == nil && len(probe.Project) > 0 {
		// If the document is not a TileMCU wrapper (no format marker), it is
		// still safe to unwrap when a project payload exists.
		if probe.Format == "" || strings.Contains(strings.ToLower(probe.Format), "tilemcu") {
			p, err := projectFromJSONPreserveChip(string(probe.Project))
			if err != nil {
				return nil, fmt.Errorf("解析工程内容失败：%w", err)
			}
			if err := validateLoadedProject(p); err != nil {
				return nil, err
			}
			return p, nil
		}
	}
	p, err := projectFromJSONPreserveChip(string(raw))
	if err != nil {
		return nil, fmt.Errorf("不是有效的 TileMCU 工程文件：%w", err)
	}
	if err := validateLoadedProject(p); err != nil {
		return nil, err
	}
	return p, nil
}

// DecodeProjectFileWithChipCatalog decodes a project, consulting the optional
// chip catalogue loader only when the project uses a chip that is not in the
// built-in list. Built-in chips such as STM32F103C8T6 must stay openable even
// when the browser build cannot fetch web/chunks/chip_catalog.json.gz.
func DecodeProjectFileWithChipCatalog(raw []byte, ensureChipCatalog func() error) (*Project, error) {
	p, err := DecodeProjectFile(raw)
	if err == nil {
		return p, nil
	}
	if ensureChipCatalog == nil || !IsUnsupportedChipError(err) {
		return nil, err
	}
	if waitErr := ensureChipCatalog(); waitErr != nil {
		return nil, fmt.Errorf("%v；加载芯片目录失败：%w", err, waitErr)
	}
	return DecodeProjectFile(raw)
}

// IsUnsupportedChipError reports whether err came from an unknown chip model
// that may still be resolved after the lazy chip catalogue chunk loads.
func IsUnsupportedChipError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "不支持的芯片型号")
}

func validateLoadedProject(p *Project) error {
	if p == nil {
		return errors.New("工程内容为空")
	}
	if strings.TrimSpace(p.Chip) == "" {
		p.Chip = DefaultChipName
	}
	if ChipByName(p.Chip) == nil {
		return fmt.Errorf("工程使用了当前版本不支持的芯片型号：%s", p.Chip)
	}
	if p.Name == "" {
		p.Name = "untitled"
	}
	for _, r := range p.Routines {
		if r == nil {
			return errors.New("工程包含空的画布节点")
		}
	}
	if len(p.Routines) == 0 {
		return errors.New("工程不包含任何主程序画布")
	}
	p.EnsureSettings()
	EnsureProjectHistory(p)
	return nil
}

// EnsureTileMCUExtension appends .tilemcu when no known extension is present.
func EnsureTileMCUExtension(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return path
	}
	low := strings.ToLower(path)
	if strings.HasSuffix(low, TileMCUFileExtension) || strings.HasSuffix(low, ".json") {
		return path
	}
	return path + TileMCUFileExtension
}

// SaveProjectFile writes data to path atomically. If the destination already
// exists with different content, the previous content is first archived under
// the project's hidden version directory.
func SaveProjectFile(path string, p *Project) (snapshot string, changed bool, err error) {
	path = EnsureTileMCUExtension(path)
	if path == "" {
		return "", false, errors.New("保存路径为空")
	}
	data, err := EncodeProjectFile(p)
	if err != nil {
		return "", false, err
	}
	if old, rerr := os.ReadFile(path); rerr == nil {
		if bytes.Equal(old, data) {
			return "", false, nil
		}
		if snap, serr := writeProjectSnapshot(path, old); serr == nil {
			snapshot = snap
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return snapshot, false, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return snapshot, false, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return snapshot, false, err
	}
	return snapshot, true, nil
}

// SaveProjectFileDirect writes the .tilemcu file atomically without creating a
// version snapshot. It is used by autosave so frequent background saves do not
// flood the version history.
func SaveProjectFileDirect(path string, p *Project) error {
	path = EnsureTileMCUExtension(strings.TrimSpace(path))
	if path == "" {
		return errors.New("保存路径为空")
	}
	data, err := EncodeProjectFile(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".autosave.tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// PersistProjectExportMeta writes only settings.targetPlatform and exportDir
// back into an existing .tilemcu file. Unlike a full save it leaves unsaved
// canvas edits alone, while still guaranteeing that an export target survives
// closing and reopening the project.
func PersistProjectExportMeta(path, target, exportDir string) error {
	path = EnsureTileMCUExtension(strings.TrimSpace(path))
	if path == "" {
		return errors.New("保存路径为空")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return fmt.Errorf("解析工程文件失败：%w", err)
	}
	if root == nil {
		return errors.New("工程文件内容为空")
	}
	var project map[string]json.RawMessage
	wrapped := false
	if wrappedRaw, ok := root["project"]; ok && len(bytes.TrimSpace(wrappedRaw)) > 0 {
		var format string
		_ = json.Unmarshal(root["format"], &format)
		if format == "" || strings.Contains(strings.ToLower(format), "tilemcu") {
			if err := json.Unmarshal(wrappedRaw, &project); err != nil {
				return fmt.Errorf("解析工程内容失败：%w", err)
			}
			wrapped = true
		}
	}
	if project == nil {
		project = root
	}
	var settings map[string]json.RawMessage
	if settingsRaw, ok := project["settings"]; ok && len(bytes.TrimSpace(settingsRaw)) > 0 {
		if err := json.Unmarshal(settingsRaw, &settings); err != nil {
			return fmt.Errorf("解析工程设置失败：%w", err)
		}
	}
	if settings == nil {
		settings = map[string]json.RawMessage{}
	}
	targetRaw, err := json.Marshal(normalizeExportTargetChoice(target))
	if err != nil {
		return err
	}
	settings["targetPlatform"] = targetRaw
	settingsRaw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	project["settings"] = settingsRaw
	if strings.TrimSpace(exportDir) != "" {
		dirRaw, err := json.Marshal(strings.TrimSpace(exportDir))
		if err != nil {
			return err
		}
		project["exportDir"] = dirRaw
	}
	var doc any = project
	if wrapped {
		projectRaw, err := json.MarshalIndent(project, "", "  ")
		if err != nil {
			return err
		}
		root["project"] = projectRaw
		doc = root
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".export.tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ProjectVersionsDir returns the directory holding automatic snapshots for the
// given .tilemcu path.
func ProjectVersionsDir(projectPath string) string {
	abs, err := filepath.Abs(projectPath)
	if err != nil {
		abs = projectPath
	}
	dir := filepath.Dir(abs)
	base := filepath.Base(abs)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		stem = "project"
	}
	return filepath.Join(dir, ".tilemcu_versions", stem)
}

func writeProjectSnapshot(projectPath string, data []byte) (string, error) {
	dir := ProjectVersionsDir(projectPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	now := time.Now()
	var full string
	for i := 0; i < 2000; i++ {
		name := now.Add(time.Duration(i)*time.Millisecond).Format("20060102-150405.000") + TileMCUFileExtension
		cand := filepath.Join(dir, name)
		if _, statErr := os.Stat(cand); statErr == nil {
			continue
		}
		if err := os.WriteFile(cand, data, 0o644); err != nil {
			return "", err
		}
		full = cand
		break
	}
	if full == "" {
		return "", errors.New("无法生成唯一的版本快照文件名")
	}
	pruneProjectSnapshots(dir, maxProjectVersionNum)
	return full, nil
}

func pruneProjectSnapshots(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	names := []string{}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), TileMCUFileExtension) {
			names = append(names, e.Name())
		}
	}
	if len(names) <= keep {
		return
	}
	sort.Strings(names) // timestamp names sort chronologically
	for _, n := range names[:len(names)-keep] {
		_ = os.Remove(filepath.Join(dir, n))
	}
}

// BackupProjectVersion stores the current project as a manual snapshot even
// when there is no saved project path yet? It requires a path so snapshots have
// a stable home directory.
func BackupProjectVersion(projectPath string, p *Project) (string, error) {
	if strings.TrimSpace(projectPath) == "" {
		return "", errors.New("请先保存工程后再创建版本快照")
	}
	data, err := EncodeProjectFile(p)
	if err != nil {
		return "", err
	}
	return writeProjectSnapshot(projectPath, data)
}

// ProjectVersion describes one archived snapshot of a .tilemcu project.
type ProjectVersion struct {
	Path    string
	Name    string
	Label   string
	SavedAt time.Time
	Size    int64
}

// ListProjectVersions returns snapshots newest-first.
func ListProjectVersions(projectPath string) []ProjectVersion {
	dir := ProjectVersionsDir(projectPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := []ProjectVersion{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), TileMCUFileExtension) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		label := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		saved := info.ModTime()
		if t, err := time.ParseInLocation("20060102-150405.000", label, time.Local); err == nil {
			saved = t
			label = t.Format("2006-01-02 15:04:05.000")
		}
		out = append(out, ProjectVersion{
			Path: full, Name: e.Name(), Label: label, SavedAt: saved, Size: info.Size(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].SavedAt.Equal(out[j].SavedAt) {
			return out[i].SavedAt.After(out[j].SavedAt)
		}
		return out[i].Name > out[j].Name
	})
	return out
}

// DiffSummary gives a short human-readable comparison between two saved
// projects for version history cards.
func DiffSummary(oldP, newP *Project) string {
	if oldP == nil || newP == nil {
		return ""
	}
	parts := []string{}
	if oldP.Chip != newP.Chip {
		parts = append(parts, "芯片 "+oldP.Chip+" → "+newP.Chip)
	}
	if len(oldP.Routines) != len(newP.Routines) {
		parts = append(parts, fmt.Sprintf("子程序 %d → %d", len(oldP.Routines), len(newP.Routines)))
	}
	ob, nb := oldP.TotalBlocks(), newP.TotalBlocks()
	if ob != nb {
		parts = append(parts, fmt.Sprintf("代码块 %d → %d", ob, nb))
	}
	if strings.TrimSpace(oldP.BusinessCode) != strings.TrimSpace(newP.BusinessCode) {
		parts = append(parts, "业务代码有改动")
	}
	if oldP.Settings.Toolchain != newP.Settings.Toolchain || oldP.Settings.TargetPlatform != newP.Settings.TargetPlatform {
		parts = append(parts, "工程设置有改动")
	}
	if len(parts) == 0 {
		return "结构无变化"
	}
	return strings.Join(parts, " · ")
}
