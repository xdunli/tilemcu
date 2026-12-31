package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) anyModalOpen() bool {
	return a.dialogBusy || a.unsavedOpen || a.sourceOpen || a.guideOpen || a.pinoutOpen || a.settingsOpen || a.templateOpen || a.versionOpen || a.compileOpen || a.exportOpen || a.chipPickerOpen || a.searchOpen || a.commandOpen || a.flashOpen || a.serialPanelOpen || a.aiSettingsOpen || a.renameOpen
}

// adoptProject swaps the active project and resets all editor-local UI state.
// Callers are responsible for pushing an undo entry beforehand when desired.
func (a *App) adoptProject(p *Project, path, status string, leftTab int) {
	if p == nil {
		return
	}
	a.proj = p
	a.projectPath = path
	if path != "" {
		a.lastProjectDir = filepath.Dir(path)
		a.markProjectSaved()
	} else {
		a.markProjectUnsavedNew()
	}
	a.syncRememberedExportDir()
	if path != "" {
		a.rememberRecentProject()
	}
	main := p.Main()
	a.curRoutineID = main.ID
	a.clearSelection()
	a.pendingFit = true
	a.routineFileFilter = "全部文件"
	a.symDirty = true
	a.editSessionActive = false
	a.compileResult = nil
	a.compileShowOutput = false
	a.centerTab = 0
	if leftTab >= 0 {
		a.leftTab = leftTab
	}
	a.syncEditors()
	a.status = status
}

func (a *App) newFromTemplate(t ProjectTemplate) {
	if t.Build == nil {
		return
	}
	a.guardUnsaved("从模板新建工程「"+t.Name+"」（会替换当前工程）", func() {
		a.applyTemplate(t)
	})
}

func (a *App) applyTemplate(t ProjectTemplate) {
	p := t.Build()
	a.pushUndo()
	a.adoptProject(p, "", "已从模板新建工程：「"+t.Name+"」（芯片 "+p.Chip+"，尚未保存，Ctrl+S 保存为 .tilemcu）", 0)
	a.templateOpen = false
	a.toast("已创建模板工程「" + t.Name + "」（未保存，Ctrl+S 保存）")
}

func (a *App) startTemplates() {
	if a.dialogBusy {
		return
	}
	a.templateOpen = true
}

// ---- Open .tilemcu ----

func (a *App) startOpenProject() {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	if isBrowserRuntime() {
		go func() {
			name, raw, err := browserPickSingleFile(".tilemcu,.json")
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("选择工程文件失败：" + err.Error())
					return
				}
				if name == "" || len(raw) == 0 {
					return
				}
				a.beginOpenProjectData(name, raw)
			})
		}()
		return
	}
	dir := a.lastProjectDir
	if dir == "" {
		dir = a.lastImportDir
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "打开 TileMCU 工程文件（.tilemcu）",
			DefaultPath: dir,
			Filters: []mygo.FileFilter{
				{Name: "TileMCU 工程 (*.tilemcu)", Extensions: []string{"tilemcu"}},
				{Name: "JSON 工程文件 (*.json)", Extensions: []string{"json"}},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
		})
		if a.win == nil {
			return
		}
		if err != nil || len(paths) == 0 {
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("打开文件对话框失败：" + err.Error())
				}
			})
			return
		}
		chosen := paths[0]
		a.win.Update(func() {
			a.dialogBusy = false
			a.beginOpenProject(chosen)
		})
	}()
}
func (a *App) beginOpenProject(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	a.guardUnsaved("打开其他工程（会替换当前工程）", func() {
		a.loadProjectFile(path)
	})
}

func (a *App) loadProjectFile(path string) {
	a.dialogBusy = true
	a.busyText = "正在打开工程：" + filepath.Base(path) + " …"
	a.status = "正在读取 .tilemcu 工程文件…"
	go func() {
		p, err := OpenProjectFile(path)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			if err != nil {
				a.status = "打开工程失败：" + err.Error()
				a.toast("打开工程失败：" + err.Error())
				return
			}
			a.pushUndo()
			abs := path
			if v, err := filepath.Abs(path); err == nil {
				abs = v
			}
			a.adoptProject(p, abs, "已打开工程："+abs, 1)
			a.toast(fmt.Sprintf("已打开「%s」：%d 个子程序，%d 个代码块", filepath.Base(path), len(p.Routines), p.TotalBlocks()))
		})
	}()
}

func (a *App) beginOpenProjectData(base string, raw []byte) {
	base = strings.TrimSpace(base)
	if base == "" {
		return
	}
	a.guardUnsaved("打开其他工程（会替换当前工程）", func() {
		a.loadProjectFromBytes(base, raw)
	})
}

func (a *App) loadProjectFromBytes(base string, raw []byte) {
	a.dialogBusy = true
	a.busyText = "正在打开工程：" + base + " …"
	a.status = "正在读取 .tilemcu 工程文件…"
	go func() {
		p, err := DecodeProjectFile(raw)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			if err != nil {
				a.status = "打开工程失败：" + err.Error()
				a.toast("打开工程失败：" + err.Error())
				return
			}
			a.pushUndo()
			a.adoptProject(p, "", "已打开工程："+base, 1)
			a.markProjectSaved()
			a.toast(fmt.Sprintf("已打开「%s」：%d 个子程序，%d 个代码块", base, len(p.Routines), p.TotalBlocks()))
		})
	}()
}

// ---- Save / Save As ----

func (a *App) startSaveProject(saveAs bool) {
	a.startSaveProjectThen(saveAs, nil)
}

func (a *App) startSaveProjectThen(saveAs bool, after func()) {
	if isBrowserRuntime() {
		if a.dialogBusy {
			return
		}
		if a.saveProjectInBrowser() && after != nil {
			after()
		}
		return
	}
	if !saveAs && a.projectPath != "" {
		if a.saveProjectTo(a.projectPath) && after != nil {
			after()
		}
		return
	}
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	dir := a.lastProjectDir
	if dir == "" {
		dir = defaultStartDir()
	}
	name := safeFileName(a.proj.Name) + TileMCUFileExtension
	defaultPath := filepath.Join(dir, name)
	go func() {
		chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "保存 TileMCU 工程（.tilemcu）",
			DefaultPath: defaultPath,
			ButtonLabel: "保存",
			Filters: []mygo.FileFilter{
				{Name: "TileMCU 工程 (*.tilemcu)", Extensions: []string{"tilemcu"}},
			},
		})
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.dialogBusy = false
			if err != nil {
				a.toast("保存文件对话框失败：" + err.Error())
				return
			}
			if strings.TrimSpace(chosen) == "" {
				return
			}
			if a.saveProjectTo(EnsureTileMCUExtension(chosen)) && after != nil {
				after()
			}
		})
	}()
}

func (a *App) saveProjectInBrowser() bool {
	data, err := EncodeProjectFile(a.proj)
	if err != nil {
		a.status = "保存工程失败：" + err.Error()
		a.toast("保存工程失败：" + err.Error())
		return false
	}
	name := safeFileName(a.proj.Name) + TileMCUFileExtension
	if !browserDownloadFile(name, data, "application/json") {
		a.toast("页面未能启动文件下载，请允许本页下载文件后重试")
		return false
	}
	a.markProjectSaved()
	a.status = "已下载工程文件：" + name + "（可通过「打开工程」重新载入）"
	a.toast("工程文件已下载：" + name)
	return true
}
func (a *App) saveProjectTo(path string) bool {
	path = EnsureTileMCUExtension(strings.TrimSpace(path))
	if path == "" {
		return false
	}
	snap, changed, err := SaveProjectFile(path, a.proj)
	if err != nil {
		a.status = "保存工程失败：" + err.Error()
		a.toast("保存工程失败：" + err.Error())
		return false
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	a.projectPath = path
	a.lastProjectDir = filepath.Dir(path)
	a.markProjectSaved()
	a.rememberRecentProject()
	if !changed {
		a.status = "工程内容未变化，已确认保存：" + path
		a.toast("工程内容未变化")
		return true
	}
	msg := "已保存工程：" + path
	if snap != "" {
		msg += "（上一版本已自动归档到 .tilemcu_versions）"
	}
	a.status = msg
	if snap != "" {
		a.toast("已保存 .tilemcu 工程，并自动归档上一版本")
	} else {
		a.toast("已保存 .tilemcu 工程")
	}
	return true
}

func safeFileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "untitled"
	}
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			b.WriteByte('_')
		default:
			if r >= 32 {
				b.WriteRune(r)
			}
		}
	}
	out := strings.Trim(b.String(), ". ")
	if out == "" {
		return "untitled"
	}
	return out
}

// ---- Version history ----

func (a *App) startVersions() {
	if strings.TrimSpace(a.projectPath) == "" {
		a.toast("当前工程还没有保存为 .tilemcu 文件，请先按 Ctrl+S 保存工程")
		a.status = "版本管理：请先保存工程为 .tilemcu 文件，之后每次保存会自动归档上一版本"
		return
	}
	a.versions = ListProjectVersions(a.projectPath)
	a.versionOpen = true
}

func (a *App) refreshVersions() {
	if a.projectPath == "" {
		a.versions = nil
		return
	}
	a.versions = ListProjectVersions(a.projectPath)
}

func (a *App) backupCurrentVersion() {
	snap, err := BackupProjectVersion(a.projectPath, a.proj)
	if err != nil {
		a.toast("创建版本快照失败：" + err.Error())
		return
	}
	a.refreshVersions()
	a.toast("已创建版本快照：" + filepath.Base(snap))
	a.status = "已创建版本快照：" + snap
}

func (a *App) restoreVersion(path string) {
	if a.versionRestoring {
		return
	}
	a.guardUnsaved("恢复历史版本（会替换当前画布）", func() {
		a.startRestoreVersion(path)
	})
}

func (a *App) startRestoreVersion(path string) {
	if a.versionRestoring {
		return
	}
	a.versionRestoring = true
	go func() {
		p, err := OpenProjectFile(path)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.versionRestoring = false
			if err != nil {
				a.toast("恢复版本失败：" + err.Error())
				return
			}
			a.pushUndo()
			label := filepath.Base(path)
			a.adoptProject(p, a.projectPath, "已恢复版本「"+label+"」（尚未写入磁盘，按 Ctrl+S 保存）", -1)
			a.markProjectUnsavedNew()
			a.versionOpen = false
			a.toast("已恢复版本「" + label + "」，按 Ctrl+S 保存生效")
		})
	}()
}

// ---- Project menu & dialogs ----

func (a *App) projectMenu(c *ui.Context) {
	ui.MenuButton(c, "工程 ▾", func(m *ui.Menu) {
		m.MaxWidth(300)
		if menuItem(m, "file-add-line", "新建 / 模板…").Disabled(a.dialogBusy).Chosen() {
			a.startTemplates()
		}
		if menuItem(m, "search-line", "工程搜索与替换…").Disabled(a.dialogBusy).Chosen() {
			a.openSearchDialog()
		}
		if menuItem(m, "lightbulb-flash-line", "命令面板…").Disabled(a.dialogBusy).Chosen() {
			a.openCommandPalette()
		}
		if menuItem(m, "folder-open-line", "打开工程 (.tilemcu)…").Disabled(a.dialogBusy).Chosen() {
			a.startOpenProject()
		}
		a.recentProjectsMenu(m)
		m.Separator()
		if menuItem(m, "save-line", "保存").Disabled(a.dialogBusy).Chosen() {
			a.startSaveProject(false)
		}
		if menuItem(m, "file-copy-line", "另存为…").Disabled(a.dialogBusy).Chosen() {
			a.startSaveProject(true)
		}
		m.Separator()
		if menuItem(m, "history-line", "版本历史 / 快照…").Disabled(a.dialogBusy).Chosen() {
			a.startVersions()
		}
		if menuItem(m, "lightbulb-flash-line", "烧录固件（使用已编译产物）…").Disabled(a.dialogBusy).Chosen() {
			a.openFlashDialog()
		}
		if menuItem(m, "terminal-box-line", "串口监视器…").Disabled(a.dialogBusy).Chosen() {
			a.openSerialDialog()
		}
		m.Separator()
		if menuItem(m, "folder-3-line", "导入工程文件夹…").Disabled(a.dialogBusy).Chosen() {
			a.startImport()
		}
		if menuItem(m, "file-upload-line", "导入单个 C/H 文件…").Disabled(a.dialogBusy).Chosen() {
			a.startImportFile()
		}
		m.Separator()
		if a.proj.ExportDir != "" {
			if menuItem(m, "export-line", "立即更新导出（"+ExportTargetLabel(EffectiveExportTarget(a.proj))+"）").Disabled(a.dialogBusy).Chosen() {
				a.startExport()
			}
		}
		if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
			a.openExportDialog()
		}
	})
}

func (a *App) templateDialog(c *ui.Context, p palette) {
	if !a.templateOpen {
		return
	}
	templates := ListProjectTemplates()
	ui.DialogBase(c, &a.templateOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 920, 680)
		panel.Children(func() {
			dialogHeader(c, p, "file-add-line", "新建工程 · 选择模板", "内置模板全部由真实可编译积木组成；创建后可撤销返回当前工程，当前路径会切换为未保存状态。", func() { a.templateOpen = false })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 18, 14, 18).Gap(10).Children(func() {
					for i := 0; i < len(templates); i += 2 {
						rowStart := i
						ui.Row(c).FillWidth().Gap(10).Children(func() {
							for j := rowStart; j < rowStart+2 && j < len(templates); j++ {
								t := templates[j]
								card := ui.Column(c).Grow(1).Height(124).Padding(12).Gap(5).Radius(10).Background(p.Surface2).Border(1, p.Border)
								card.Children(func() {
									ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
										ui.Text(c, t.Name).FontSize(13).Bold().TextColor(p.Text).SingleLine()
										badge(c, p, t.Badge, p.Accent, p.AccentSoft)
										ui.Box(c).Grow(1)
										ui.Text(c, t.Chip).FontSize(10).TextColor(p.Text4).SingleLine()
									})
									ui.Text(c, t.Description).FontSize(10.4).TextColor(p.Text3).Wrap()
									ui.Box(c).Grow(1)
									ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
										ui.Box(c).Grow(1)
										btn := primaryIconButton(c, "check-line", "使用此模板", "用所选模板创建工程")
										if btn.Clicked() {
											a.newFromTemplate(t)
										}
									})
								})
								card = card.ContextMenu(func(m *ui.Menu) {
									if menuItem(m, "check-line", "使用此模板新建工程").Chosen() {
										a.newFromTemplate(t)
									}
									m.Separator()
									if menuItem(m, "file-copy-line", "复制模板名称").Chosen() {
										a.copyTextValue("模板名称", t.Name)
									}
									if menuItem(m, "cpu-line", "复制模板说明").Chosen() {
										a.copyTextValue("模板说明", fmt.Sprintf("%s · %s · %s · %s", t.Name, t.Badge, t.Chip, t.Description))
									}
									if menuItem(m, "information-line", "查看模板摘要").Chosen() {
										a.status = t.Name + " · " + t.Chip + " · " + t.Description
										a.toast(fitRunes(t.Name+"："+t.Description, 96))
									}
								})
							}
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, fmt.Sprintf("共 %d 个模板 · 覆盖 GPIO / UART / I2C / SPI / ADC / LoRa / UWB", len(templates))).FontSize(10.8).TextColor(p.Text3).SingleLine().Grow(1)
				cancel := iconButton(c, "close-line", "取消", "关闭模板选择")
				if cancel.Clicked() {
					a.templateOpen = false
				}
			})
		})
	})
}

func formatFileSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
}

func (a *App) versionDialog(c *ui.Context, p palette) {
	if !a.versionOpen {
		return
	}
	ui.DialogBase(c, &a.versionOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 860, 620)
		panel.Children(func() {
			dialogHeader(c, p, "history-line", "版本历史 · "+filepath.Base(a.projectPath),
				"每次保存覆盖已有 .tilemcu 文件前，TileMCU 会自动把上一版本归档到同目录的 .tilemcu_versions 文件夹（保留最近 12 份）；也可以随时手动创建快照或恢复任意历史版本。",
				func() { a.versionOpen = false })
			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 8, 20).Gap(8).Children(func() {
				ui.Text(c, "当前工程："+a.projectPath).FontSize(10.6).TextColor(p.Text3).Wrap().Selectable()
				ui.Text(c, "归档目录："+ProjectVersionsDir(a.projectPath)).FontSize(10.2).TextColor(p.Text4).Wrap().Selectable()
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					backupBtn := primaryIconButton(c, "history-line", "为当前内容创建快照", "把当前工程内容保存为一个历史版本")
					if backupBtn.Clicked() {
						a.backupCurrentVersion()
					}
					refreshBtn := iconButton(c, "refresh-line", "刷新列表", "重新扫描历史版本目录")
					if refreshBtn.Clicked() {
						a.refreshVersions()
					}
					ui.Box(c).Grow(1)
					if a.versionRestoring {
						ui.Text(c, "正在载入所选历史版本…").FontSize(11).TextColor(p.Warn).SingleLine()
					}
				})
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(8, 20, 12, 20).Gap(6).Children(func() {
					if len(a.versions) == 0 {
						ui.Text(c, "暂无历史版本。首次保存后再次保存（内容有改动），或点击上方「为当前内容创建快照」，就会生成第一份归档。").FontSize(11.5).TextColor(p.Text3).Wrap().Padding(8)
						return
					}
					for idx, v := range a.versions {
						ver := v
						row := ui.Row(c).FillWidth().Shrink(0).Gap(10).AlignItems(ui.Center).Padding(9, 11).Radius(9).Background(p.Surface2).Border(1, p.Border)
						if idx == 0 {
							row = row.Border(1, p.Accent)
						}
						row.Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, ver.Label).FontSize(12.3).Bold().TextColor(p.Text).SingleLine()
									if idx == 0 {
										badge(c, p, "最新归档", p.Accent, p.AccentSoft)
									}
									badge(c, p, formatFileSize(ver.Size), p.Text3, p.Surface3)
								})
								ui.Text(c, ver.Path).FontSize(10).TextColor(p.Text4).SingleLine().Selectable()
							})
							restore := iconButton(c, "history-line", "恢复此版本", "载入该历史版本到画布（不会立即覆盖当前 .tilemcu，需要保存才写入磁盘）")
							if a.versionRestoring {
								restore = restore.Disabled(true)
							}
							if restore.Clicked() {
								a.restoreVersion(ver.Path)
							}
						})
						row = row.ContextMenu(func(m *ui.Menu) {
							if menuItem(m, "history-line", "恢复此版本到画布").Disabled(a.versionRestoring).Chosen() {
								a.restoreVersion(ver.Path)
							}
							m.Separator()
							if menuItem(m, "file-copy-line", "复制版本标签").Chosen() {
								a.copyTextValue("版本标签", ver.Label)
							}
							if menuItem(m, "clipboard-line", "复制归档文件路径").Chosen() {
								a.copyTextValue("归档文件路径", ver.Path)
							}
							if menuItem(m, "information-line", "复制版本摘要").Chosen() {
								a.copyTextValue("版本摘要", fmt.Sprintf("%s · %s · %s", ver.Label, formatFileSize(ver.Size), ver.Path))
							}
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "提示：恢复版本后可用 Ctrl+Z 撤销恢复操作。").FontSize(10.8).TextColor(p.Text3).SingleLine().Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭版本历史")
				if closeBtn.Clicked() {
					a.versionOpen = false
				}
			})
		})
	})
}
