package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const maxRecentProjects = 10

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
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Clean(path)
}

// LoadRecentProjects reads the persisted recently-opened project list. Missing
// or corrupt files simply yield an empty list.
func LoadRecentProjects() []RecentProjectEntry {
	raw, err := os.ReadFile(recentProjectsFile())
	if err != nil {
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
	dir := tileMCUConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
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

// RecordRecentProject inserts/updates an entry and persists the list.
func RecordRecentProject(entry RecentProjectEntry) []RecentProjectEntry {
	path := normalizeRecentPath(entry.Path)
	if path == "" {
		return LoadRecentProjects()
	}
	entry.Path = path
	if strings.TrimSpace(entry.Name) == "" {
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
	return out
}

func ClearRecentProjects() error {
	err := os.Remove(recentProjectsFile())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (a *App) rememberRecentProject() {
	if a == nil || a.proj == nil || strings.TrimSpace(a.projectPath) == "" {
		return
	}
	entry := RecentProjectEntry{
		Path:   a.projectPath,
		Name:   a.proj.Name,
		Chip:   a.proj.Chip,
		Blocks: a.proj.TotalBlocks(),
	}
	a.recentProjects = RecordRecentProject(entry)
}

func (a *App) reloadRecentProjects() {
	a.recentProjects = LoadRecentProjects()
}

func (a *App) clearRecentProjects() {
	_ = ClearRecentProjects()
	a.recentProjects = nil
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
				a.beginOpenProject(e.Path)
			}
		}
		sm.Separator()
		if menuItem(sm, "delete-bin-line", "清空最近打开记录").Chosen() {
			a.clearRecentProjects()
		}
	})
}
