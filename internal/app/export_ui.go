package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func exportTargetSummary(target string, p *Project) string {
	name := sanitizeFileBase(p.Name)
	switch normalizeExportTargetChoice(target) {
	case "cmake":
		return "CMakeLists.txt + cmake/ 工具链文件"
	case "makefile":
		return "Makefile + 启动文件 + .ld 链接脚本"
	case "iar":
		return "EWARM/" + name + ".eww + .ewp + .icf + 启动文件"
	case "stm32cubeide":
		return ".project + .cproject + 启动/链接文件"
	case "mounriver":
		return ".project + .cproject + " + name + ".wvproj"
	case "platformio":
		return "platformio.ini"
	case "vscode":
		if projectIs8051Chip(p) {
			return ".vscode/ + MDK-ARM/" + name + ".uvproj"
		}
		return ".vscode/ + Makefile"
	case "ses":
		return name + ".emProject + Setup/SEGGER_Flash.icf"
	case "eclipse-cdt":
		return ".project + .cproject + Makefile"
	case "microchipstudio":
		return name + ".atsln + " + name + ".cproj"
	case "arduino":
		sn := arduinoSketchName(p)
		return sn + "/" + sn + ".ino（Arduino Sketch）"
	case "source":
		return "Core/Inc + Core/Src + 启动/链接文件"
	}
	if projectIs8051Chip(p) {
		return "MDK-ARM/" + name + ".uvproj + Core 源码"
	}
	return "MDK-ARM/" + name + ".uvprojx + .uvoptx + 启动文件 + .sct"
}

// rememberExportTargetInProject applies a successful export's target and
// destination to the live project and persists them. For a saved .tilemcu
// project only the target/exportDir metadata is patched on disk, so unsaved
// canvas edits stay unsaved; a clean project stays clean because the on-disk
// baseline now matches. Unsaved/browser projects are marked dirty so the
// autosave draft carries the new target as well.
func (a *App) rememberExportTargetInProject(target, dir string) error {
	if a.proj == nil {
		return nil
	}
	target = normalizeExportTargetChoice(target)
	dir = strings.TrimSpace(dir)
	wasClean := strings.TrimSpace(a.savedDigest) != "" && projectDigest(a.proj) == a.savedDigest
	a.proj.EnsureSettings()
	a.proj.Settings.TargetPlatform = target
	if dir != "" {
		a.proj.ExportDir = dir
	}
	a.invalidateProjectCaches()
	path := strings.TrimSpace(a.projectPath)
	persisted := false
	if path != "" && !isBrowserRuntime() {
		if err := PersistProjectExportMeta(path, target, dir); err != nil {
			a.syncDirtyFromBaseline()
			a.scheduleAutoSave()
			return err
		}
		persisted = true
	}
	if wasClean && persisted {
		a.savedDigest = projectDigest(a.proj)
		a.projectDirty = false
		a.autoSaveNotice = ""
		return nil
	}
	if path == "" || isBrowserRuntime() {
		a.syncDirtyFromBaseline()
	}
	if a.projectDirty {
		a.scheduleAutoSave()
	}
	return nil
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

func (a *App) applyExportOptions(opts ExportOptions) {
	a.exportReportTXT = opts.PinClockTXT
	a.exportReportPDF = opts.PinClockPDF
	a.exportDeviceTree = opts.DeviceTree && IsSTM32MPProject(a.proj)
	a.exportWasm = opts.WasmSim
	a.exportRTThread = opts.RTThread
}

func (a *App) loadRememberedExportOptionsForCurrentProject() {
	opts, ok := LoadRememberedExportOptions()
	if !ok {
		opts = ExportOptionsForProject(a.proj)
	}
	if !IsSTM32MPProject(a.proj) {
		opts.DeviceTree = false
	}
	a.applyExportOptions(opts)
	a.exportOptionsReady = true
}

func (a *App) persistRememberedExportOptions() {
	_ = SaveRememberedExportOptions(a.currentExportOptions())
}

func (a *App) ensureExportOptionsReady() {
	if a.exportOptionsReady {
		return
	}
	a.loadRememberedExportOptionsForCurrentProject()
}

func (a *App) currentExportOptions() ExportOptions {
	a.ensureExportOptionsReady()
	return ExportOptions{
		PinClockTXT: a.exportReportTXT,
		PinClockPDF: a.exportReportPDF,
		DeviceTree:  a.exportDeviceTree,
		WasmSim:     a.exportWasm,
		RTThread:    a.exportRTThread,
	}
}

func (a *App) openExportDialog() {
	if a.dialogBusy {
		return
	}
	a.retrySDKSupportOnDemand(true)
	// Always restore the last exported option set so switching to a new
	// project (or reopening the app) does not start with every option off.
	a.loadRememberedExportOptionsForCurrentProject()
	a.exportTargetDraft = EffectiveExportTarget(a.proj)
	if reason := exportTargetUnavailableReason(a.proj, a.exportTargetDraft); reason != "" {
		a.exportTargetDraft = "makefile"
	}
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
		a.toast("浏览器导出将直接下载 ZIP")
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
	a.status = "正在生成工程…"
	opts := a.currentExportOptions()
	go func() {
		if err := ensureDesktopSDKForProject(projCopy, func(text string) {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.busyText = text
				a.status = text
				a.redraw()
			})
		}); err != nil {
			if a.win != nil {
				a.win.Update(func() {
					a.busyText = ""
					a.dialogBusy = false
					a.status = "导出失败：" + err.Error()
					a.toast("导出失败：" + err.Error())
					a.redraw()
				})
			}
			return
		}
		if a.win != nil {
			a.win.Update(func() {
				a.busyText = "正在导出 " + ExportTargetLabel(target) + " 工程到 " + dir + " …"
				a.status = "正在生成工程…"
				a.redraw()
			})
		}
		res, err := ExportProjectWithOptions(projCopy, dir, opts)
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
			// live project and .tilemcu so reopening / Ctrl+E keeps this platform.
			a.lastExportDir = res.Dest
			_ = SaveRememberedExportState(a.projectPath, a.proj.Name, res.Dest, opts)
			persistErr := a.rememberExportTargetInProject(res.Target, res.Dest)
			msg := fmt.Sprintf("已导出 %s 工程：%d 个文件", ExportTargetLabel(res.Target), len(res.Files))
			if res.Preserved > 0 {
				msg += fmt.Sprintf("，保留原工程文件 %d 个", res.Preserved)
			}
			if persistErr != nil {
				msg += "；导出目标未能写回工程文件，已转自动保存重试：" + persistErr.Error()
			}
			a.status = msg
			toast := fmt.Sprintf("已导出 %s（%d 个文件）", ExportTargetLabel(res.Target), len(res.Files))
			if len(res.Warnings) > 0 {
				toast += "（" + itoa(len(res.Warnings)) + " 条提示）"
			}
			if persistErr != nil {
				toast = "已导出，但导出目标未能写回工程文件：" + persistErr.Error()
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
	a.status = "正在生成工程…"
	opts := a.currentExportOptions()
	go func() {
		if err := awaitBrowserCodegenAssets(projCopy, opts); err != nil {
			if a.win != nil {
				a.win.Update(func() {
					a.busyText = ""
					a.dialogBusy = false
					a.status = "导出失败：" + err.Error()
					a.toast("导出失败：" + err.Error())
					a.redraw()
				})
			}
			return
		}
		archive, err := buildExportArchiveRuntime(projCopy, true, ".zip", opts)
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
			_ = SaveRememberedExportOptions(opts)
			persistErr := a.rememberExportTargetInProject(res.Target, "")
			msg := fmt.Sprintf("已导出 %s 工程：%d 个文件，已下载 %s", ExportTargetLabel(res.Target), len(res.Files), archive.Filename)
			if res.Preserved > 0 {
				msg += fmt.Sprintf("，保留原工程文件 %d 个", res.Preserved)
			}
			if persistErr != nil {
				msg += "；导出目标未能写回工程文件：" + persistErr.Error()
			}
			a.status = msg
			toast := fmt.Sprintf("已导出 %s（%d 个文件）", ExportTargetLabel(res.Target), len(res.Files))
			if len(res.Warnings) > 0 {
				toast += "（" + itoa(len(res.Warnings)) + " 条提示）"
			}
			if persistErr != nil {
				toast = "已导出，但导出目标未能写回工程文件：" + persistErr.Error()
			}
			a.toast(toast)
			a.redraw()
		})
	}()
}

func sourceExportTip() string {
	if isBrowserRuntime() {
		return "打包下载完整源码与工程 ZIP"
	}
	return "导出完整源码与工程文件"
}

// startExportSourceCode is the one-click "export source" action. In the
// browser it generates a source-only ZIP and downloads it directly; the desktop
// build opens the regular export dialog/folder flow.
func (a *App) startExportSourceCode() {
	if a.dialogBusy {
		return
	}
	if !isBrowserRuntime() {
		a.openExportDialog()
		return
	}
	a.retrySDKSupportOnDemand(true)
	projCopy := a.proj.DeepCopy()
	projCopy.EnsureSettings()
	a.dialogBusy = true
	a.busyText = "正在打包源码…"
	a.status = "正在生成代码并打包源码压缩包…"
	go func() {
		if err := awaitBrowserCodegenAssets(projCopy, ExportOptions{}); err != nil {
			if a.win != nil {
				a.win.Update(func() {
					a.busyText = ""
					a.dialogBusy = false
					a.status = "导出源码失败：" + err.Error()
					a.toast("导出源码失败：" + err.Error())
					a.redraw()
				})
			}
			return
		}
		archive, err := buildExportArchiveRuntime(projCopy, true, "-source.zip", ExportOptions{})
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			if err != nil {
				a.status = "导出源码失败：" + err.Error()
				a.toast("导出源码失败：" + err.Error())
				return
			}
			if !browserDownloadFile(archive.Filename, archive.Data, "application/zip") {
				a.status = "导出源码失败：页面未能启动文件下载"
				a.toast("页面未能启动文件下载，请允许本页下载文件后重试")
				return
			}
			a.status = fmt.Sprintf("已导出源码：%d 个文件，已下载 %s", len(archive.Result.Files), archive.Filename)
			toast := fmt.Sprintf("源码包已下载：%s", archive.Filename)
			if len(archive.Result.Warnings) > 0 {
				toast += "（" + itoa(len(archive.Result.Warnings)) + " 条提示）"
			}
			a.toast(toast)
			a.redraw()
		})
	}()
}

// downloadGeneratedFile saves one generated source file directly in browser
// builds; desktop builds use the export folder dialog instead.
func (a *App) downloadGeneratedFile(rel string) {
	if !isBrowserRuntime() {
		a.openExportDialog()
		return
	}
	gen := a.generatedProjectForUI()
	if gen == nil {
		a.toast("当前没有可导出的生成文件")
		return
	}
	for _, f := range gen.Files {
		if f.Path != rel {
			continue
		}
		if !browserDownloadFile(filepath.Base(f.Path), []byte(f.Content), "text/plain; charset=utf-8") {
			a.toast("页面未能启动文件下载，请允许本页下载文件后重试")
			return
		}
		a.status = "已下载源码文件：" + f.Path
		a.toast("已下载 " + filepath.Base(f.Path))
		return
	}
	a.toast("没有找到生成文件：" + rel)
}

func (a *App) exportDialog(c *ui.Context, p palette) {
	if !a.exportOpen {
		return
	}
	winW, _ := c.Size()
	mobile := isMobileLayoutWidth(winW)
	dialogBase(c, &a.exportOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			cur := normalizeExportTargetChoice(a.exportTargetDraft)
			dialogTitle := "导出工程 · 选择目标与目录"
			dialogSubtitle := ""
			if isBrowserRuntime() {
				dialogTitle = "导出工程 · 选择目标平台"
			}
			if mobile {
				dialogSubtitle = ""
			}
			dialogHeader(c, p, "export-line", dialogTitle,
				dialogSubtitle,
				func() { a.exportOpen = false })
			pad := float32(20)
			if mobile {
				pad = 12
			}
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, pad, 12, pad).Gap(12).Children(func() {
					textT(c, "导出目标平台").FontSize(11.8).Bold().TextColor(p.Text2).SingleLine()
					keilTitle := "Keil MDK-ARM"
					keilDesc := "MDK-ARM 工程 + 启动文件 + 分散加载脚本"
					if projectIs8051Chip(a.proj) {
						keilTitle = "Keil C51 (uVision)"
						keilDesc = "Keil C51 工程 + 启动与内存配置"
					}
					targets := []struct {
						key, title, desc, icon, badge string
					}{
						{"keil", keilTitle, keilDesc, "cpu-line", ""},
						{"cmake", "CMake / CLion", "CMakeLists.txt + 工具链文件", "tools-line", ""},
						{"makefile", "Makefile / Toolchain", "Makefile + 启动文件 + .ld", "terminal-line", ""},
						{"iar", "IAR EWARM", "EWARM 工程 + .icf + 启动文件", "settings-5-line", ""},
						{"stm32cubeide", "STM32CubeIDE", ".project + .cproject + 启动/链接文件", "code-s-line", ""},
						{"mounriver", "MounRiver Studio", ".project + .cproject + .wvproj", "cpu-line", "仅 RISC-V"},
						{"platformio", "PlatformIO (VSCode)", "platformio.ini", "terminal-line", "STM32/AVR/MSP430"},
						{"arduino", "Arduino IDE", ".ino Sketch 工程", "code-s-line", "STM32F1/F4"},
						{"vscode", "VS Code / C/C++", ".vscode/ + Makefile", "code-s-line", ""},
						{"ses", "SEGGER Embedded Studio", ".emProject + 链接脚本", "settings-5-line", "仅 ARM"},
						{"eclipse-cdt", "Eclipse CDT 系 IDE", ".project + .cproject + Makefile", "global-line", ""},
						{"microchipstudio", "Microchip Studio (AVR)", ".atsln + .cproj", "cpu-line", "仅 AVR"},
						{"source", "仅生成源码", "HAL/LL 与 C/H，不含 IDE 工程", "file-code-line", ""},
					}
					rows := [][]int{}
					if mobile {
						for i := range targets {
							rows = append(rows, []int{i})
						}
					} else {
						for i := 0; i < len(targets); i += 3 {
							row := []int{}
							for j := i; j < i+3 && j < len(targets); j++ {
								row = append(row, j)
							}
							rows = append(rows, row)
						}
					}
					for _, rowIdx := range rows {
						ui.Row(c).FillWidth().Gap(10).Children(func() {
							for _, idx := range rowIdx {
								target := targets[idx]
								selected := cur == target.key
								cardH := float32(92)
								if mobile {
									cardH = 70
								}
								unavailableReason := exportTargetUnavailableReason(a.proj, target.key)
								targetUnavailable := unavailableReason != ""
								badge := ""
								if targetUnavailable {
									badge = target.badge
									if badge == "" {
										badge = "不支持"
									}
								}
								card := ui.ButtonBase(c).Grow(1).Height(cardH).Padding(8, 12).Radius(10).Gap(4).
									Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
								if selected && !targetUnavailable {
									card = card.Border(1, p.Accent).Background(p.AccentSoft)
								} else if card.Hovered() {
									card = card.Background(p.Hover)
								}
								card = colorsOnly(card)
								card = pressState(card, card.Pressed(), 0.025)
								if card.Clicked() {
									if targetUnavailable {
										a.toast(unavailableReason)
									} else {
										a.exportTargetDraft = target.key
										cur = target.key
									}
								}
								card.Children(func() {
									ui.Column(c).FillWidth().Gap(3).Children(func() {
										ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
											ui.Icon(c, remixIcon(target.icon)).FontSize(16).TextColor(p.Accent).Shrink(0)
											textT(c, target.title).FontSize(12.0).Bold().TextColor(p.Text).Grow(1).SingleLine()
											if targetUnavailable {
												textT(c, badge).FontSize(9.5).TextColor(p.Text3).Shrink(0)
											} else if selected {
												if mobile {
													ui.Icon(c, remixIcon("check-circle-fill")).FontSize(16).TextColor(p.Accent).Shrink(0)
												} else {
													iconBadge(c, "check-line", "当前目标", p.Accent, p.AccentSoft)
												}
											}
										})
										textT(c, target.desc).FontSize(10.0).TextColor(p.Text3).Wrap()
									})
									card = card.ContextMenu(func(m *ui.Menu) {
										if menuItem(m, "check-line", "选择此导出目标").Chosen() {
											if targetUnavailable {
												a.toast(unavailableReason)
											} else {
												a.exportTargetDraft = target.key
												cur = target.key
											}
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
							if !mobile && len(rowIdx) < 3 {
								for k := len(rowIdx); k < 3; k++ {
									ui.Box(c).Grow(1)
								}
							}
						})
					}
					ui.Column(c).FillWidth().Gap(4).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						textT(c, "本次将生成").FontSize(10.8).TextColor(p.Text3).SingleLine()
						textT(c, exportTargetSummary(cur, a.proj)).FontSize(11.2).TextColor(p.Text2).Wrap()
					})

					textT(c, "附加导出").FontSize(11.8).Bold().TextColor(p.Text2).SingleLine()
					type exportOptionRow struct {
						title, desc, icon string
						val               *bool
					}
					optionRows := []exportOptionRow{
						{"引脚 / 时钟配置报告（TXT）", "引脚占用、冲突检查与时钟配置", "file-text-line", &a.exportReportTXT},
						{"引脚 / 时钟配置报告（PDF）", "可打印的 A4 报告，内置中文字形", "file-download-line", &a.exportReportPDF},
					}
					if IsSTM32MPProject(a.proj) {
						optionRows = append(optionRows, exportOptionRow{"Linux 设备树片段（STM32MP）", "部分 .dtsi 节点与 pinctrl 引脚组", "git-branch-line", &a.exportDeviceTree})
					}
					optionRows = append(optionRows,
						exportOptionRow{"WASM 仿真工程（Emscripten）", "主机仿真源码 + Makefile + 网页", "global-line", &a.exportWasm},
						exportOptionRow{"RT-Thread 适配工程", "线程入口 + SConscript", "cpu-line", &a.exportRTThread},
					)
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						for _, opt := range optionRows {
							selected := *opt.val
							row := ui.ButtonBase(c).FillWidth().Padding(9, 12).Radius(10).Gap(8).
								Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
							if selected {
								row = row.Border(1, p.Accent).Background(p.AccentSoft)
							} else if row.Hovered() {
								row = row.Background(p.Hover)
							}
							row = colorsOnly(row)
							row = pressState(row, row.Pressed(), 0.025)
							if row.Clicked() {
								*opt.val = !selected
								selected = !selected
								a.persistRememberedExportOptions()
							}
							row.Children(func() {
								ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, remixIcon(opt.icon)).FontSize(15).TextColor(p.Accent).Shrink(0)
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										textT(c, opt.title).FontSize(11.4).Bold().TextColor(p.Text).SingleLine()
										textT(c, opt.desc).FontSize(10.0).TextColor(p.Text3).Wrap()
									})
									if selected {
										iconBadge(c, "check-line", "已包含", p.Accent, p.AccentSoft)
									} else {
										textT(c, "不包含").FontSize(10.0).TextColor(p.Text3).Shrink(0)
									}
								})
							})
						}
					})
					if !isBrowserRuntime() {
						textT(c, "导出目录").FontSize(11.8).Bold().TextColor(p.Text2).SingleLine()
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.TextInput(c, &a.exportDirDraft).Grow(1).Font(monoFont).FontSize(11.5).Label(T("导出目录")).Placeholder(T("选择或输入文件夹路径"))
							chooseLabel := "选择文件夹…"
							if a.exportPicking {
								loadingSpinner(c, p.Accent, 14, "正在选择导出文件夹")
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
					}
				})
			})
			dialogFooterRow(c, p, func() {
				textT(c, "目标平台："+cur).FontSize(10.8).TextColor(p.Text3).Grow(1).SingleLine()
				cancel := iconButton(c, "close-line", "取消", "关闭导出设置")
				if cancel.Clicked() {
					a.exportOpen = false
				}
				if !isBrowserRuntime() {
					zipBtn := iconButton(c, "archive-line", "打包 ZIP", "按当前目标和目录生成 ZIP 工程包")
					if zipBtn.Clicked() {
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
						a.startExportZipTo(dir, cur)
					}
				}
				exportLabel := "保存并导出"
				exportTip := "按所选目标导出"
				if isBrowserRuntime() {
					exportLabel = "下载工程压缩包"
					exportTip = "生成工程并下载 ZIP"
				}
				doExport := primaryIconButton(c, "export-line", exportLabel, exportTip)
				if doExport.Clicked() {
					dir := strings.TrimSpace(a.exportDirDraft)
					if !isBrowserRuntime() {
						if dir == "" {
							a.toast("请先选择导出目录")
							return
						}
						if !filepath.IsAbs(dir) {
							if abs, err := filepath.Abs(dir); err == nil {
								dir = abs
							}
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
