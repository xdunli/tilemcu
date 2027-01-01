package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	lastSessionFormat     = "tilemcu-session"
	lastSessionConfigName = "last_session.json"
)

// lastSessionRecord remembers the project that was open when the user last
// closed TileMCU. On the desktop build it stores only the .tilemcu path so
// startup reopens the real file (autosave keeps existing files up to date).
// In the browser build there is no reopenable file path, so a full project
// snapshot is stored in localStorage instead.
type lastSessionRecord struct {
	Format      string   `json:"format"`
	Version     int      `json:"version"`
	UpdatedAt   string   `json:"updatedAt"`
	ProjectPath string   `json:"projectPath,omitempty"`
	ProjectName string   `json:"projectName,omitempty"`
	Chip        string   `json:"chip,omitempty"`
	RoutineID   string   `json:"routineID,omitempty"`
	Project     *Project `json:"project,omitempty"`
}

func lastSessionFile() string {
	return filepath.Join(tileMCUConfigDir(), lastSessionConfigName)
}

func writeLastSessionFile(rec lastSessionRecord) error {
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	dir := tileMCUConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := lastSessionFile()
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

func loadLastSessionRecord() (lastSessionRecord, bool) {
	var rec lastSessionRecord
	if isBrowserRuntime() {
		raw, ok := browserConfigGet(lastSessionConfigName)
		if !ok || len(raw) == 0 {
			return rec, false
		}
		if err := json.Unmarshal(raw, &rec); err != nil || rec.Format != lastSessionFormat {
			return lastSessionRecord{}, false
		}
		return rec, true
	}
	raw, err := os.ReadFile(lastSessionFile())
	if err != nil {
		return rec, false
	}
	if err := json.Unmarshal(raw, &rec); err != nil || rec.Format != lastSessionFormat {
		return lastSessionRecord{}, false
	}
	return rec, true
}

// rememberLastSession persists the currently open project for next launch.
// An unsaved new project clears the record so a discarded draft does not make
// an older project reappear.
func (a *App) rememberLastSession() {
	if a == nil || a.proj == nil {
		return
	}
	path := normalizeRecentPath(a.projectPath)
	rec := lastSessionRecord{
		Format:      lastSessionFormat,
		Version:     1,
		UpdatedAt:   time.Now().Format(time.RFC3339),
		ProjectPath: path,
		ProjectName: a.proj.Name,
		Chip:        a.proj.Chip,
		RoutineID:   a.curRoutineID,
	}
	if isBrowserRuntime() {
		rec.ProjectPath = ""
		rec.Project = a.proj
		raw, err := json.Marshal(rec)
		if err != nil {
			return
		}
		_ = browserConfigSet(lastSessionConfigName, raw)
		return
	}
	if path == "" {
		_ = os.Remove(lastSessionFile())
		_ = os.Remove(lastSessionFile() + ".tmp")
		return
	}
	_ = writeLastSessionFile(rec)
}

func (a *App) clearLastSession() {
	if isBrowserRuntime() {
		browserConfigRemove(lastSessionConfigName)
		return
	}
	_ = os.Remove(lastSessionFile())
	_ = os.Remove(lastSessionFile() + ".tmp")
}

// restoreStartupSession is called once from main before the window is shown.
// A recovered autosave draft always wins so crash recovery is never replaced
// by an older file on disk.
func (a *App) restoreStartupSession() bool {
	if a == nil || a.recoveredDraftAtStartup {
		return false
	}
	return a.restoreLastSession()
}

func (a *App) restoreLastSession() bool {
	if a == nil {
		return false
	}
	rec, ok := loadLastSessionRecord()
	if !ok {
		return false
	}
	var (
		p    *Project
		path string
	)
	if isBrowserRuntime() {
		if rec.Project == nil {
			return false
		}
		if err := validateLoadedProject(rec.Project); err != nil {
			// On the browser build the catalogue-only chips arrive via an async
			// chunk; keep the saved session and retry once that chunk is ready
			// instead of discarding it as an unsupported chip.
			if isBrowserRuntime() && !lazyAssetIsLoaded(lazyAssetKindChipCatalog) && strings.Contains(err.Error(), "不支持的芯片型号") {
				return false
			}
			a.clearLastSession()
			return false
		}
		p = rec.Project
	} else {
		path = normalizeRecentPath(rec.ProjectPath)
		if path == "" {
			return false
		}
		st, err := os.Stat(path)
		if err != nil || st.IsDir() {
			a.status = "未能恢复上次工程：文件不存在或已移动（" + path + "），已载入示例工程"
			a.pendingToast = "上次打开的工程文件不存在，已载入示例工程"
			return false
		}
		loaded, err := OpenProjectFile(path)
		if err != nil {
			a.status = "未能恢复上次工程：" + err.Error() + "（已载入示例工程）"
			a.pendingToast = "上次打开的工程无法读取，已载入示例工程"
			return false
		}
		p = loaded
	}
	if p == nil {
		return false
	}
	a.invalidateProjectCaches()
	a.adoptProject(p, path, "", 1)
	if isBrowserRuntime() {
		a.projectPath = ""
		a.markProjectSaved()
		a.rememberLastSession()
	}
	if strings.TrimSpace(rec.RoutineID) != "" && a.proj.RoutineByID(strings.TrimSpace(rec.RoutineID)) != nil {
		a.curRoutineID = strings.TrimSpace(rec.RoutineID)
		a.syncEditors()
	}
	a.pendingFit = true
	name := strings.TrimSpace(a.proj.Name)
	if name == "" {
		if path != "" {
			name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		} else {
			name = "未命名工程"
		}
	}
	if path != "" {
		a.status = "已自动恢复上次未关闭的工程：" + path
	} else {
		a.status = "已自动恢复上次未关闭的工程：" + name
	}
	a.pendingToast = "已恢复上次未关闭的工程「" + name + "」"
	a.redraw()
	return true
}
