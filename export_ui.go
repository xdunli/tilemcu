package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func normalizeExportTargetChoice(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "cmake":
		return "cmake"
	case "makefile":
		return "makefile"
	}
	return "keil"
}

func exportTargetSummary(target string, p *Project) string {
	name := sanitizeFileBase(p.Name)
	switch normalizeExportTargetChoice(target) {
	case "cmake":
		return "CMakeLists.txt + cmake/<工具链>.cmake（仅 CMake 工程）"
	case "makefile":
		return "Makefile + Core/Startup/startup_gnu.s + Core/Linker/generated_flash.ld（仅裸机 Makefile）"
	}
	return "MDK-ARM/" + name + ".uvprojx + Core/Startup/startup_armasm.s + Core/Linker/generated_flash.sct（仅 Keil 工程）"
}

// syncRememberedExportDir restores the remembered export folder for the
// active project (stored in .tilemcu or the local export_state.json).
func (a *App) syncRememberedExportDir() {
	if a.proj == nil {
		return
	}
	if strings.TrimSpace(a.proj.ExportDir) == "" {
		a.proj.ExportDir = LoadRememberedExportDir(a.projectPath, a.proj.Name)
	}
	if d := strings.TrimSpace(a.proj.ExportDir); d != "" {
		a.lastExportDir = d
	}
}

func (a *App) openExportDialog() {
	if a.dialogBusy {
		return
	}
	a.exportTargetDraft = EffectiveExportTarget(a.proj)
	dir := strings.TrimSpace(a.proj.ExportDir)
	if dir == "" {
		dir = strings.TrimSpace(a.lastExportDir)
	}
	if dir == "" {
		dir = defaultExportDir()
	}
	a.exportDirDraft = dir
	a.exportPicking = false
	a.exportOpen = true
}

func (a *App) chooseExportDir() {
	if a.exportPicking || a.dialogBusy {
		return
	}
	if isBrowserRuntime() {
		a.toast("网页版导出会直接下载 ZIP 压缩包，无需选择文件夹")
		return
	}
	dir := strings.TrimSpace(a.exportDirDraft)
	if dir == "" {
		dir = a.lastExportDir
	}
	a.exportPicking = true
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择导出文件夹（只生成当前目标平台的工程文件）",
			DefaultPath: dir,
			Directory:   true,
		})
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.exportPicking = false
			if err != nil {
				a.toast("打开文件夹对话框失败：" + err.Error())
				return
			}
			if len(paths) > 0 {
				a.exportDirDraft = paths[0]
			}
		})
	}()
}

// exportProjectTo renders and writes the selected target platform to dir.
func (a *App) exportProjectTo(dir, target string) {
	if a.dialogBusy {
		return
	}
	target = normalizeExportTargetChoice(target)
	if isBrowserRuntime() {
		a.exportProjectArchiveInBrowser(target)
		return
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		a.toast("请先选择导出目录")
		return
	}
	target = normalizeExportTargetChoice(target)
	projCopy := a.proj.DeepCopy()
	projCopy.EnsureSettings()
	projCopy.Settings.TargetPlatform = target
	a.dialogBusy = true
	a.busyText = "正在导出 " + ExportTargetLabel(target) + " 工程到 " + dir + " …"
	a.status = "正在生成 C 代码与所选目标平台工程文件…"
	go func() {
		res, err := ExportProject(projCopy, dir)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			if err != nil {
				a.status = "导出失败：" + err.Error()
				a.toast("导出失败：" + err.Error())
				return
			}
			// Remember both the export folder and the chosen target in the
			// live project so subsequent Ctrl+E / 导出工程 updates in one click.
			a.proj.EnsureSettings()
			a.proj.Settings.TargetPlatform = res.Target
			a.proj.ExportDir = res.Dest
			a.invalidateProjectCaches()
			a.lastExportDir = res.Dest
			_ = SaveRememberedExportDir(a.projectPath, a.proj.Name, res.Dest)
			msg := fmt.Sprintf("已导出 %s 工程到 %s：%d 个文件（%d 代码块 / %d 子程序）", ExportTargetLabel(res.Target), res.Dest, len(res.Files), res.Blocks, res.Routines)
			if res.Preserved > 0 {
				msg += fmt.Sprintf("，保留原工程文件 %d 个", res.Preserved)
			}
			a.status = msg
			toast := fmt.Sprintf("导出完成：%s · %d 个文件 · 已记住目录（下次点击「导出工程」直接更新）", ExportTargetLabel(res.Target), len(res.Files))
			if len(res.Warnings) > 0 {
				toast += "（" + itoa(len(res.Warnings)) + " 条提示）"
			}
			a.toast(toast)
		})
	}()
}

func (a *App) exportProjectArchiveInBrowser(target string) {
	if a.dialogBusy {
		return
	}
	target = normalizeExportTargetChoice(target)
	projCopy := a.proj.DeepCopy()
	projCopy.EnsureSettings()
	projCopy.Settings.TargetPlatform = target
	a.dialogBusy = true
	a.busyText = "正在打包 " + ExportTargetLabel(target) + " 工程…"
	a.status = "正在生成 C 代码并打包工程文件…"
	go func() {
		archive, err := BuildExportArchive(projCopy)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			if err != nil {
				a.status = "导出失败：" + err.Error()
				a.toast("导出失败：" + err.Error())
				return
			}
			if !browserDownloadFile(archive.Filename, archive.Data, "application/zip") {
				a.status = "导出失败：页面未能启动文件下载"
				a.toast("页面未能启动文件下载，请允许本页下载文件后重试")
				return
			}
			res := archive.Result
			a.proj.EnsureSettings()
			a.proj.Settings.TargetPlatform = res.Target
			a.invalidateProjectCaches()
			msg := fmt.Sprintf("已导出 %s 工程：%d 个文件（%d 代码块 / %d 子程序），已下载 %s", ExportTargetLabel(res.Target), len(res.Files), res.Blocks, res.Routines, archive.Filename)
			if res.Preserved > 0 {
				msg += fmt.Sprintf("，保留原工程文件 %d 个", res.Preserved)
			}
			a.status = msg
			toast := fmt.Sprintf("导出完成：%s · %d 个文件 · 已下载 %s", ExportTargetLabel(res.Target), len(res.Files), archive.Filename)
			if len(res.Warnings) > 0 {
				toast += "（" + itoa(len(res.Warnings)) + " 条提示）"
			}
			a.toast(toast)
			a.redraw()
		})
	}()
}

func (a *App) exportDialog(c *ui.Context, p palette) {
	if !a.exportOpen {
		return
	}
	ui.DialogBase(c, &a.exportOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 760, 560)
		panel.Children(func() {
			cur := normalizeExportTargetChoice(a.exportTargetDraft)
			dialogHeader(c, p, "export-line", "导出工程 · 选择目标与目录",
				"每次只导出工程设置里选定的一个目标平台，不再同时生成 Keil / CMake / Makefile；导出成功后会记住目录，以后点击顶部「导出工程」或按 Ctrl+E 直接一键更新。",
				func() { a.exportOpen = false })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 12, 20).Gap(12).Children(func() {
					ui.Text(c, "导出目标平台").FontSize(11.8).Bold().TextColor(p.Text2).SingleLine()
					targets := []struct {
						key, title, desc, icon string
					}{
						{"keil", "Keil MDK-ARM", "生成 .uvprojx + armasm 启动文件 + 分散加载 .sct", "cpu-line"},
						{"cmake", "CMake", "生成 CMakeLists.txt + cmake/ 工具链文件", "tools-line"},
						{"makefile", "裸机 Makefile", "生成 GNU Arm GCC Makefile + 启动文件 + .ld", "terminal-line"},
					}
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						for _, t := range targets {
							target := t
							selected := cur == target.key
							card := ui.ButtonBase(c).Grow(1).Height(92).Padding(10, 12).Radius(10).Gap(4).
								Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
							if selected {
								card = card.Border(1, p.Accent).Background(p.AccentSoft)
							} else if card.Hovered() {
								card = card.Background(p.Hover)
							}
							if card.Clicked() {
								a.exportTargetDraft = target.key
								cur = target.key
							}
							card.Children(func() {
								ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, remixIcon(target.icon)).FontSize(16).TextColor(p.Accent).Shrink(0)
									ui.Text(c, target.title).FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
									if selected {
										iconBadge(c, "check-line", "当前目标", p.Accent, p.AccentSoft)
									}
								})
								ui.Text(c, target.desc).FontSize(10.4).TextColor(p.Text3).Wrap()
								card = card.ContextMenu(func(m *ui.Menu) {
									if menuItem(m, "check-line", "选择此导出目标").Chosen() {
										a.exportTargetDraft = target.key
										cur = target.key
									}
									m.Separator()
									if menuItem(m, target.icon, "复制目标名称").Chosen() {
										a.copyTextValue("导出目标名称", target.title)
									}
									if menuItem(m, "clipboard-line", "复制目标说明").Chosen() {
										a.copyTextValue("导出目标说明", fmt.Sprintf("%s（%s）\n%s\n%s", target.title, target.key, target.desc, exportTargetSummary(target.key, a.proj)))
									}
								})
							})
						}
					})
					ui.Column(c).FillWidth().Gap(4).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						ui.Text(c, "本次将生成").FontSize(10.8).TextColor(p.Text3).SingleLine()
						ui.Text(c, exportTargetSummary(cur, a.proj)).FontSize(11.2).TextColor(p.Text2).Wrap()
					})

					ui.Text(c, "导出目录（会记住，下次一键更新）").FontSize(11.8).Bold().TextColor(p.Text2).SingleLine()
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c, &a.exportDirDraft).Grow(1).Font(monoFont).FontSize(11.5).Label("导出目录").Placeholder("选择或输入导出文件夹路径")
						chooseLabel := "选择文件夹…"
						if a.exportPicking {
							chooseLabel = "选择中…"
						}
						choose := iconButton(c, "folder-open-line", chooseLabel, "选择导出目录")
						if a.exportPicking {
							choose = choose.Disabled(true)
						}
						if choose.Clicked() {
							a.chooseExportDir()
						}
					})
					ui.Text(c, "提示：切换导出目标后再次导出到同一目录，会自动清理上一次目标留下的旧工程文件（如旧的 CMakeLists.txt / Makefile / MDK-ARM），不会动你的源码。").FontSize(10.6).TextColor(p.Text3).Wrap()
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "将同步保存到工程设置：目标平台 = "+cur).FontSize(10.8).TextColor(p.Text3).Grow(1).SingleLine()
				cancel := iconButton(c, "close-line", "取消", "关闭导出设置")
				if cancel.Clicked() {
					a.exportOpen = false
				}
				doExport := primaryIconButton(c, "export-line", "保存并导出", "记住目标和目录并导出当前工程")
				if doExport.Clicked() {
					dir := strings.TrimSpace(a.exportDirDraft)
					if dir == "" {
						a.toast("请先选择导出目录")
						return
					}
					if !filepath.IsAbs(dir) {
						if abs, err := filepath.Abs(dir); err == nil {
							dir = abs
						}
					}
					a.exportTargetDraft = cur
					a.exportOpen = false
					a.exportProjectTo(dir, cur)
				}
			})
		})
	})
}
