package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	autoSaveFormat = "tilemcu-autosave"
	autoSaveDelay  = 800 * time.Millisecond
)

// autoSaveDraft is the crash-recovery document stored under the user config
// folder. It is only left behind when the app owns unsaved edits; a clean
// save, discard, or graceful exit removes it. Finding one at startup means the
// previous process exited unexpectedly, so the editor restores it automatically.
type autoSaveDraft struct {
	Format      string   `json:"format"`
	Version     int      `json:"version"`
	UpdatedAt   string   `json:"updatedAt"`
	UpdatedUnix int64    `json:"updatedUnix"`
	ProjectPath string   `json:"projectPath,omitempty"`
	SavedDigest string   `json:"savedDigest,omitempty"`
	Project     *Project `json:"project"`
}

func autoSaveDraftPath() string {
	return filepath.Join(tileMCUConfigDir(), "autosave.json")
}

func writeAutoSaveDraftFile(d autoSaveDraft) error {
	d.Format = autoSaveFormat
	d.Version = 1
	d.UpdatedAt = time.Now().Format(time.RFC3339)
	d.UpdatedUnix = time.Now().Unix()
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if isBrowserRuntime() {
		return browserSaveAutoSaveDraft(raw)
	}
	path := autoSaveDraftPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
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

// writeAutoSaveDraft snapshots the current dirty project for crash recovery.
// The on-disk baseline digest is preserved so a restored project still knows
// which file it belongs to and whether it differs from the last real save.
func (a *App) writeAutoSaveDraft(digest string) error {
	if a.proj == nil {
		return errors.New("工程为空")
	}
	return writeAutoSaveDraftFile(autoSaveDraft{
		ProjectPath: strings.TrimSpace(a.projectPath),
		SavedDigest: a.savedDigest,
		Project:     a.proj,
	})
}

func (a *App) clearAutoSaveDraft() {
	if isBrowserRuntime() {
		browserRemoveAutoSaveDraft()
		a.autoSaveLastDigest = ""
		return
	}
	path := autoSaveDraftPath()
	_ = os.Remove(path)
	_ = os.Remove(path + ".tmp")
	a.autoSaveLastDigest = ""
}

func readAutoSaveDraftRaw() ([]byte, error) {
	if isBrowserRuntime() {
		return browserLoadAutoSaveDraft()
	}
	return os.ReadFile(autoSaveDraftPath())
}

func discardCorruptAutoSaveDraft() {
	if isBrowserRuntime() {
		browserRemoveAutoSaveDraft()
		return
	}
	path := autoSaveDraftPath()
	_ = os.Rename(path, path+".corrupt")
}

// scheduleAutoSave debounces autosave writes while the user is typing/dragging
// and flushes once they pause. It relies on mygo's UI-thread Update callback,
// matching App.markEdit; headless unit tests call flushAutoSave directly.
func (a *App) scheduleAutoSave() {
	a.autoSaveGen++
	gen := a.autoSaveGen
	if a.win == nil {
		return
	}
	time.AfterFunc(autoSaveDelay, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.autoSaveGen != gen {
				return
			}
			a.flushAutoSave()
		})
	})
}

// flushAutoSave performs one autosave tick. Existing .tilemcu projects are
// written straight back to their file (without spamming version snapshots);
// new unsaved projects are persisted as a crash-recovery draft.
func (a *App) flushAutoSave() bool {
	if a.proj == nil || !a.projectDirty {
		return false
	}
	digest := projectDigest(a.proj)
	if digest == "" || digest == a.autoSaveLastDigest {
		return false
	}
	stamp := time.Now().Format("15:04:05")
	path := strings.TrimSpace(a.projectPath)
	if path != "" {
		if err := SaveProjectFileDirect(path, a.proj); err == nil {
			a.markProjectSaved()
			a.autoSaveLastDigest = digest
			a.autoSaveNotice = "已自动保存 " + stamp
			a.status = "已自动保存工程：" + path + "（" + stamp + "）"
			a.redraw()
			return true
		}
		// Could not write the project file (permissions / removed drive):
		// fall back to a recovery draft and keep the dirty flag set.
		if err := a.writeAutoSaveDraft(digest); err == nil {
			a.autoSaveLastDigest = digest
		}
		a.autoSaveNotice = "自动保存失败，已存恢复草稿 " + stamp
		a.status = "自动保存工程文件失败，已写入恢复草稿；请检查文件路径或按 Ctrl+Shift+S 另存为"
		a.redraw()
		return false
	}
	if err := a.writeAutoSaveDraft(digest); err != nil {
		a.autoSaveNotice = "自动保存草稿失败"
		if isBrowserRuntime() {
			a.autoSaveNotice = "自动草稿未保存"
			a.status = "工程较大，自动草稿未能保存；请按 Ctrl+S 下载工程文件"
		} else {
			a.status = "自动保存草稿失败：" + err.Error()
		}
		a.redraw()
		return false
	}
	a.autoSaveLastDigest = digest
	a.autoSaveNotice = "草稿已自动保存 " + stamp
	a.status = "已自动保存草稿（" + stamp + "）· 按 Ctrl+S 保存为 .tilemcu；意外退出会自动恢复"
	a.redraw()
	return true
}

// restoreRecoveredDraft checks for a leftover autosave draft at startup and
// restores it into the app as an unsaved project. It returns true when a draft
// was recovered.
func (a *App) restoreRecoveredDraft() bool {
	// 上一次是正常关闭（包括在导览台直接关闭窗口）时，即使清理竞态留下了
	// 自动保存草稿，也不能把它当成崩溃恢复：正常关闭后必须进入导览台。
	if rec, ok := loadLastSessionRecord(); ok && rec.NormalClose {
		a.clearAutoSaveDraft()
		return false
	}
	raw, err := readAutoSaveDraftRaw()
	if err != nil {
		return false
	}
	var d autoSaveDraft
	if err := json.Unmarshal(raw, &d); err != nil || d.Format != autoSaveFormat || d.Project == nil {
		// A corrupt draft cannot be recovered; keep a copy for debugging and
		// avoid repeatedly failing at every launch.
		discardCorruptAutoSaveDraft()
		return false
	}
	p := d.Project
	if err := validateLoadedProject(p); err != nil {
		discardCorruptAutoSaveDraft()
		return false
	}
	recoveredAt := time.Now()
	if d.UpdatedUnix > 0 {
		recoveredAt = time.Unix(d.UpdatedUnix, 0)
	}
	a.invalidateProjectCaches()
	a.proj = p
	a.projectPath = strings.TrimSpace(d.ProjectPath)
	if a.projectPath != "" {
		a.lastProjectDir = filepath.Dir(a.projectPath)
	}
	a.savedDigest = d.SavedDigest
	a.projectDirty = true
	a.autoSaveLastDigest = projectDigest(p)
	mainRoutine := p.Main()
	a.curRoutineID = mainRoutine.ID
	a.clearSelection()
	a.pendingFit = true
	a.routineFileFilter = "全部文件"
	a.symDirty = true
	a.editSessionActive = false
	a.compileResult = nil
	a.compileShowOutput = false
	a.centerTab = 0
	a.syncRememberedExportDir()
	a.syncEditors()
	stamp := recoveredAt.Format("2006-01-02 15:04:05")
	a.autoSaveNotice = "已恢复未保存内容"
	a.recoveredDraftAtStartup = true
	where := "新建工程草稿"
	if a.projectPath != "" {
		where = a.projectPath
	}
	a.status = "检测到上次意外退出，已自动恢复未保存内容（" + stamp + "，来源：" + where + "）；按 Ctrl+S 保存"
	a.pendingToast = "检测到上次意外退出，已自动恢复未保存内容"
	a.scheduleAutoSave()
	return true
}
