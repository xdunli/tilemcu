package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	maxRecentProjects             = 10
	browserRecentSnapshotsConfig  = "recent_project_snapshots.json"
	browserRecentProjectPathPref  = "browser://"
	browserRecentMaxSnapshotBytes = 4 * 1024 * 1024
)

type RecentProjectEntry struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Chip     string `json:"chip"`
	Blocks   int    `json:"blocks"`
	OpenedAt string `json:"openedAt"`
}

func recentProjectsFile() string {
	return filepath.Join(tileMCUConfigDir(), "recent_projects.json")
}

func normalizeRecentPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if isBrowserRuntime() {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Clean(path)
}

func readRecentProjectsRaw() ([]byte, bool) {
	if isBrowserRuntime() {
		raw, ok := browserConfigGet("recent_projects.json")
		return raw, ok && len(raw) > 0
	}
	raw, err := os.ReadFile(recentProjectsFile())
	if err != nil {
		return nil, false
	}
	return raw, true
}

func writeRecentProjectsRaw(raw []byte) error {
	if isBrowserRuntime() {
		return browserConfigSet("recent_projects.json", raw)
	}
	dir := tileMCUConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := recentProjectsFile()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// LoadRecentProjects reads the persisted recently-opened project list. Missing
// or corrupt files simply yield an empty list.
func LoadRecentProjects() []RecentProjectEntry {
	raw, ok := readRecentProjectsRaw()
	if !ok {
		return nil
	}
	var list []RecentProjectEntry
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil
	}
	out := make([]RecentProjectEntry, 0, len(list))
	seen := map[string]bool{}
	for _, e := range list {
		p := normalizeRecentPath(e.Path)
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		e.Path = p
		if strings.TrimSpace(e.Name) == "" {
			e.Name = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		}
		out = append(out, e)
		if len(out) >= maxRecentProjects {
			break
		}
	}
	return out
}

// SaveRecentProjects writes the list atomically when possible.
func SaveRecentProjects(list []RecentProjectEntry) error {
	if len(list) > maxRecentProjects {
		list = list[:maxRecentProjects]
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return writeRecentProjectsRaw(raw)
}

func browserRecentSnapshots() map[string]json.RawMessage {
	raw, ok := browserConfigGet(browserRecentSnapshotsConfig)
	if !ok || len(raw) == 0 {
		return map[string]json.RawMessage{}
	}
	out := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]json.RawMessage{}
	}
	return out
}

func saveBrowserRecentSnapshots(snaps map[string]json.RawMessage) error {
	raw, err := json.Marshal(snaps)
	if err != nil {
		return err
	}
	return browserConfigSet(browserRecentSnapshotsConfig, raw)
}

func browserRecentIDForProject(p *Project) string {
	if p == nil {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(p.Name) + "\x00" + strings.TrimSpace(p.Chip)))
	return hex.EncodeToString(sum[:8])
}

// loadRecentProjectSnapshot returns the saved browser-side project bytes for a
// recent entry, if it was stored in localStorage.
func loadRecentProjectSnapshot(entry RecentProjectEntry) (*Project, error) {
	id := strings.TrimPrefix(strings.TrimSpace(entry.Path), browserRecentProjectPathPref)
	if id == "" {
		return nil, os.ErrNotExist
	}
	raw, ok := browserRecentSnapshots()[id]
	if !ok || len(raw) == 0 {
		return nil, os.ErrNotExist
	}
	return DecodeProjectFile(raw)
}

func removeBrowserRecentSnapshotsExcept(entries []RecentProjectEntry) {
	snaps := browserRecentSnapshots()
	if len(snaps) == 0 {
		return
	}
	keep := map[string]bool{}
	for _, e := range entries {
		if id := strings.TrimPrefix(strings.TrimSpace(e.Path), browserRecentProjectPathPref); id != "" {
			keep[id] = true
		}
	}
	changed := false
	for id := range snaps {
		if !keep[id] {
			delete(snaps, id)
			changed = true
		}
	}
	if changed {
		_ = saveBrowserRecentSnapshots(snaps)
	}
}

// RecordRecentProject inserts/updates an entry and persists the list.
func RecordRecentProject(entry RecentProjectEntry) []RecentProjectEntry {
	path := normalizeRecentPath(entry.Path)
	if path == "" {
		return LoadRecentProjects()
	}
	entry.Path = path
	if strings.TrimSpace(entry.Name) == "" && !strings.HasPrefix(path, browserRecentProjectPathPref) {
		entry.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if strings.TrimSpace(entry.OpenedAt) == "" {
		entry.OpenedAt = time.Now().Format(time.RFC3339)
	}
	old := LoadRecentProjects()
	out := make([]RecentProjectEntry, 0, len(old)+1)
	out = append(out, entry)
	key := strings.ToLower(path)
	for _, e := range old {
		if strings.ToLower(normalizeRecentPath(e.Path)) == key {
			continue
		}
		out = append(out, e)
		if len(out) >= maxRecentProjects {
			break
		}
	}
	_ = SaveRecentProjects(out)
	removeBrowserRecentSnapshotsExcept(out)
	return out
}

func ClearRecentProjects() error {
	if isBrowserRuntime() {
		browserConfigRemove("recent_projects.json")
		browserConfigRemove(browserRecentSnapshotsConfig)
		return nil
	}
	err := os.Remove(recentProjectsFile())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (a *App) rememberRecentProject() {
	if a == nil || a.proj == nil {
		return
	}
	if isBrowserRuntime() {
		// The web build cannot reopen a local path. Persist a compressed-in-
		// spirit snapshot (the project JSON itself) under a stable id so the
		// guide page's local recent list can reopen it in one click.
		raw, err := EncodeProjectFile(a.proj)
		if err != nil || len(raw) > browserRecentMaxSnapshotBytes {
			return
		}
		id := browserRecentIDForProject(a.proj)
		snaps := browserRecentSnapshots()
		snaps[id] = json.RawMessage(raw)
		// Bound the snapshot map to roughly 8 entries; localStorage quota on
		// mobile browsers is tight, so failures simply skip recording.
		if err := saveBrowserRecentSnapshots(snaps); err != nil {
			return
		}
		entry := RecentProjectEntry{
			Path:   browserRecentProjectPathPref + id,
			Name:   a.proj.Name,
			Chip:   a.proj.Chip,
			Blocks: a.proj.TotalBlocks(),
		}
		a.recentProjects = RecordRecentProject(entry)
		a.uiDataRev++
		return
	}
	if strings.TrimSpace(a.projectPath) == "" {
		return
	}
	entry := RecentProjectEntry{
		Path:   a.projectPath,
		Name:   a.proj.Name,
		Chip:   a.proj.Chip,
		Blocks: a.proj.TotalBlocks(),
	}
	a.recentProjects = RecordRecentProject(entry)
	a.uiDataRev++
}

func (a *App) removeRecentProject(path string) {
	path = normalizeRecentPath(path)
	if path == "" {
		return
	}
	key := strings.ToLower(path)
	list := LoadRecentProjects()
	out := make([]RecentProjectEntry, 0, len(list))
	for _, e := range list {
		if strings.ToLower(normalizeRecentPath(e.Path)) != key {
			out = append(out, e)
		}
	}
	_ = SaveRecentProjects(out)
	removeBrowserRecentSnapshotsExcept(out)
	a.recentProjects = out
	a.uiDataRev++
	a.status = "已从最近工程列表移除"
}

func (a *App) reloadRecentProjects() {
	a.recentProjects = LoadRecentProjects()
	a.uiDataRev++
}

func (a *App) clearRecentProjects() {
	_ = ClearRecentProjects()
	a.recentProjects = nil
	a.uiDataRev++
	a.status = "已清空最近打开的工程记录"
	a.toast("已清空最近打开的工程记录")
}

// recentProjectsMenu appends a "最近打开的工程" submenu to a native menu.
func (a *App) recentProjectsMenu(m *ui.Menu) {
	if len(a.recentProjects) == 0 {
		return
	}
	m.Submenu("最近打开的工程", func(sm *ui.Menu) {
		sm.MaxWidth(420)
		for _, entry := range a.recentProjects {
			e := entry
			label := e.Name + "  —  " + e.Path
			if r := []rune(label); len(r) > 64 {
				label = string(r[:63]) + "…"
			}
			if menuItem(sm, "file-code-line", label).Chosen() {
				a.openRecentProject(e)
			}
		}
		sm.Separator()
		if menuItem(sm, "delete-bin-line", "清空最近打开记录").Chosen() {
			a.clearRecentProjects()
		}
	})
}

// openRecentProject opens a recent entry, using the stored snapshot on the
// browser build or the local file path on desktop.
func (a *App) openRecentProject(e RecentProjectEntry) {
	if strings.HasPrefix(e.Path, browserRecentProjectPathPref) || isBrowserRuntime() {
		p, err := loadRecentProjectSnapshot(e)
		if err != nil || p == nil {
			a.toast("本地工程快照已失效，请从云端备份或本地文件重新打开")
			return
		}
		raw, err := json.Marshal(p)
		if err != nil {
			a.toast("读取本地工程快照失败：" + err.Error())
			return
		}
		a.beginOpenProjectData(e.Name+TileMCUFileExtension, raw)
		return
	}
	a.beginOpenProject(e.Path)
}
