package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// projectDigest hashes the full editable project document so the UI can tell
// whether the in-memory canvas matches the last saved / opened baseline.
func projectDigest(p *Project) string {
	if p == nil {
		return ""
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (a *App) markProjectSaved() {
	a.savedDigest = projectDigest(a.proj)
	a.projectDirty = false
	a.autoSaveNotice = ""
	a.clearAutoSaveDraft()
}

// markProjectUnsavedNew marks a freshly created/imported/AI/restored project as
// having no on-disk baseline yet. Any previous recovery draft is discarded and
// a new one is scheduled so crashing before Ctrl+S still recovers the work.
func (a *App) markProjectUnsavedNew() {
	a.savedDigest = ""
	a.projectDirty = true
	a.autoSaveNotice = ""
	a.clearAutoSaveDraft()
	a.scheduleAutoSave()
}

func (a *App) syncDirtyFromBaseline() {
	if strings.TrimSpace(a.savedDigest) == "" {
		a.projectDirty = true
	} else {
		a.projectDirty = projectDigest(a.proj) != a.savedDigest
	}
	if a.projectDirty {
		a.scheduleAutoSave()
	} else {
		a.clearAutoSaveDraft()
		a.autoSaveNotice = ""
	}
}

// guardUnsaved runs next immediately when the project is clean; otherwise it
// stores next behind a confirmation modal offering save / discard / cancel.
func (a *App) guardUnsaved(label string, next func()) {
	if next == nil {
		return
	}
	if !a.projectDirty {
		next()
		return
	}
	if a.unsavedOpen {
		return
	}
	a.unsavedOpen = true
	a.unsavedLabel = label
	a.unsavedAction = next
	a.redraw()
}

func (a *App) takeUnsavedAction() func() {
	fn := a.unsavedAction
	a.unsavedOpen = false
	a.unsavedLabel = ""
	a.unsavedAction = nil
	return fn
}

func (a *App) cancelUnsavedAction() {
	a.unsavedOpen = false
	a.unsavedLabel = ""
	a.unsavedAction = nil
	a.status = "已取消操作，当前工程未改动"
	a.redraw()
}

func (a *App) discardUnsavedAndContinue() {
	next := a.takeUnsavedAction()
	if next != nil {
		next()
	}
	a.redraw()
}

func (a *App) saveAndContinueUnsaved() {
	next := a.takeUnsavedAction()
	if strings.TrimSpace(a.projectPath) != "" {
		if a.saveProjectTo(a.projectPath) && next != nil {
			next()
		}
		return
	}
	a.startSaveProjectThen(true, func() {
		if next != nil {
			next()
		}
	})
}

func (a *App) unsavedDialog(c *ui.Context, p palette) {
	if !a.unsavedOpen {
		if a.unsavedAction != nil || a.unsavedLabel != "" {
			a.unsavedAction = nil
			a.unsavedLabel = ""
		}
		return
	}
	ui.DialogBase(c, &a.unsavedOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(panel, p, 640, 320)
		panel.Children(func() {
			dialogHeader(c, p, "当前工程有未保存修改",
				"继续操作会替换当前画布。请确认先保存，避免丢失刚刚编辑的积木、连线、参数、源码或业务代码。",
				func() { a.cancelUnsavedAction() })
			ui.Column(c).Grow(1).FillWidth().Padding(4, 20, 12, 20).Gap(10).Children(func() {
				ui.Column(c).FillWidth().Padding(10, 12).Radius(9).Background(p.WarnSoft).Border(1, alphaColor(p.Warn, 0.45)).Gap(4).Children(func() {
					ui.Text(c, "即将执行："+a.unsavedLabel).FontSize(12.3).Bold().TextColor(p.Warn).Wrap()
					ui.Text(c, "当前工程存在尚未写入磁盘的修改。").FontSize(11).TextColor(p.Text2).Wrap()
				})
				pathLine := "当前工程尚未保存为 .tilemcu 文件（新建 / AI 生成 / 导入 / 恢复版本）"
				if strings.TrimSpace(a.projectPath) != "" {
					pathLine = "当前文件：" + a.projectPath + "（磁盘上的内容早于当前画布）"
				}
				ui.Text(c, pathLine).FontSize(11.2).TextColor(p.Text).Wrap().Selectable()
				ui.Text(c, fmt.Sprintf("工程：%s · 芯片：%s · %d 个子程序 / %d 个代码块", a.proj.Name, a.proj.Chip, len(a.proj.Routines), a.proj.TotalBlocks())).FontSize(10.8).TextColor(p.Text3).Wrap()
				ui.Text(c, "选择「保存并继续」会先保存当前工程；未保存的新工程会弹出另存为窗口。选择「不保存，继续」后仍可用 Ctrl+Z 撤销替换，但建议保存以防丢失。").FontSize(10.6).TextColor(p.Text3).Wrap()
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "未保存修改").FontSize(10.5).TextColor(p.Warn).SingleLine()
				ui.Box(c).Grow(1)
				cancel := ui.Button(c, "取消").Padding(6, 13).Radius(7).FontSize(12).Cursor(ui.CursorPointer)
				if cancel.Clicked() {
					a.cancelUnsavedAction()
				}
				discard := ui.Button(c, "不保存，继续").Padding(6, 13).Radius(7).FontSize(12).Cursor(ui.CursorPointer).Tooltip("丢弃当前未保存的修改并继续")
				if discard.Clicked() {
					a.discardUnsavedAndContinue()
				}
				saveBtn := ui.PrimaryButton(c, "保存并继续").Padding(6, 15).Radius(7).FontSize(12).Cursor(ui.CursorPointer).Tooltip("保存当前工程后继续")
				if saveBtn.Clicked() {
					a.saveAndContinueUnsaved()
				}
			})
		})
	})
}
