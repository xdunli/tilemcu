package app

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
	Format    string `json:"format"`
	Version   int    `json:"version"`
	UpdatedAt string `json:"updatedAt"`
	// NormalClose 标记上一次进程是否通过关闭窗口/退出菜单正常结束。
	// 只有异常退出（崩溃、强杀、断电）留下的记录才会在下次启动时自动恢复编辑器；
	// 正常关闭后下次启动一律进入工程导览台。
	NormalClose bool     `json:"normalClose,omitempty"`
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
// an older project reappear. This marks the record as an active (not normally
// closed) session, so it is only restored after an unexpected exit.
func (a *App) rememberLastSession() {
	a.writeLastSessionForCurrentProject(false)
}

func (a *App) writeLastSessionForCurrentProject(normalClose bool) {
	if a == nil || a.proj == nil {
		return
	}
	path := normalizeRecentPath(a.projectPath)
	rec := lastSessionRecord{
		Format:      lastSessionFormat,
		Version:     1,
		UpdatedAt:   time.Now().Format(time.RFC3339),
		NormalClose: normalClose,
		ProjectPath: path,
		ProjectName: a.proj.Name,
		Chip:        a.proj.Chip,
		RoutineID:   a.curRoutineID,
	}
	if isBrowserRuntime() {
		rec.ProjectPath = ""
		// 正常关闭后下次启动固定进入导览台，无需再保存整份工程快照。
		if !normalClose {
			rec.Project = a.proj
		}
		raw, err := json.Marshal(rec)
		if err != nil {
			return
		}
		_ = browserConfigSet(lastSessionConfigName, raw)
		return
	}
	if path == "" && !normalClose {
		// 异常退出且工程从未落盘时没有可重开的路径：清掉旧会话，
		// 由自动保存草稿负责崩溃恢复。
		_ = os.Remove(lastSessionFile())
		_ = os.Remove(lastSessionFile() + ".tmp")
		return
	}
	// 正常关闭时即使工程未落盘也写入 normalClose 标记，让下次启动
	// 明确忽略任何残留草稿并停在导览台。
	_ = writeLastSessionFile(rec)
}

// markLastSessionClosedCleanly 在窗口正常关闭/退出时调用：记录尚在编辑的工程
// 但标记为正常关闭，确保下次打开进入导览台；若用户此时已经在导览台，则把旧的
// 未关闭记录补标为正常关闭，避免陈旧崩溃标记导致下次误恢复编辑器。
func (a *App) markLastSessionClosedCleanly() {
	if a == nil {
		return
	}
	if !a.homeOpen && a.proj != nil {
		a.writeLastSessionForCurrentProject(true)
		return
	}
	rec, ok := loadLastSessionRecord()
	if !ok {
		rec = lastSessionRecord{Format: lastSessionFormat, Version: 1}
	}
	rec.NormalClose = true
	rec.UpdatedAt = time.Now().Format(time.RFC3339)
	rec.Project = nil
	if isBrowserRuntime() {
		raw, err := json.Marshal(rec)
		if err == nil {
			_ = browserConfigSet(lastSessionConfigName, raw)
		}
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
	if rec.NormalClose {
		// 上一次正常关闭：不恢复编辑器，由启动流程进入导览台。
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
		a.rememberRecentProject()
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
