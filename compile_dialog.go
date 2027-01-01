//go:build !js

package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// startCompile opens the compile-check dialog and starts an asynchronous check.
func (a *App) startCompile() {
	if isBrowserRuntime() {
		a.openBrowserUnsupportedDialog(browserUnsupportedCompile)
		return
	}
	a.retrySDKSupportOnDemand(true)
	if a.compileRunning {
		a.compileOpen = true
		return
	}
	if a.compileCompiler == "" {
		a.compileCompiler = "auto"
	}
	a.compileOpen = true
	a.compileResult = nil
	a.compileShowOutput = false
	a.runCompile()
}

func (a *App) runCompile() {
	if isBrowserRuntime() {
		a.compileRunning = false
		a.openBrowserUnsupportedDialog(browserUnsupportedCompile)
		return
	}
	if a.compileRunning {
		return
	}
	a.compileRunning = true
	a.compileGen++
	gen := a.compileGen
	a.compileResult = nil
	a.compileBusyText = ""
	projCopy := a.proj.DeepCopy()
	preferred := a.compileCompiler
	a.status = "正在编译固件…"
	go func() {
		if err := ensureDesktopSDKForProject(projCopy, func(text string) {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if gen != a.compileGen {
					return
				}
				a.compileBusyText = text
				a.status = text
				a.redraw()
			})
		}); err != nil {
			res := &CompileResult{
				Message:     "芯片支持包下载失败：" + err.Error(),
				TargetChip:  projCopy.Chip,
				ProjectTool: projCopy.Settings.Toolchain,
				Skipped:     []string{"sdk"},
			}
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if gen != a.compileGen {
					return
				}
				a.compileRunning = false
				a.compileBusyText = ""
				a.compileResult = res
				a.status = res.Message
				a.finishCompilePipeline(res)
				a.redraw()
			})
			return
		}
		if a.win != nil {
			a.win.Update(func() {
				if gen == a.compileGen {
					a.compileBusyText = ""
					a.redraw()
				}
			})
		}
		res := CompileProject(projCopy, preferred)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if gen != a.compileGen {
				return
			}
			a.compileRunning = false
			a.compileBusyText = ""
			a.compileResult = res
			if res == nil {
				a.finishCompilePipeline(nil)
				return
			}
			if res.OK && len(res.Firmware) > 0 {
				a.status = fmt.Sprintf("固件编译成功（%s，%d 条警告，%dms）", res.Toolchain, res.Warnings, res.DurationMS)
			} else if res.OK {
				a.status = fmt.Sprintf("语法检查通过（%s，%d 条警告，%dms）", res.Toolchain, res.Warnings, res.DurationMS)
			} else if res.Errors > 0 {
				a.status = fmt.Sprintf("编译失败：%d 个错误、%d 个警告", res.Errors, res.Warnings)
			} else if res.Message != "" {
				a.status = res.Message
			}
			a.finishCompilePipeline(res)
		})
	}()
}

// jumpToBlock centers and selects the Tile block attached to a diagnostic.
func (a *App) jumpToBlock(d CompileDiagnostic) {
	if !d.Mapped || d.RoutineID == "" || d.BlockID == "" {
		return
	}
	r := a.proj.RoutineByID(d.RoutineID)
	if r == nil {
		return
	}
	b := r.BlockByID(d.BlockID)
	if b == nil {
		return
	}
	a.curRoutineID = r.ID
	a.selectedBlockID = b.ID
	a.selectedBlockIDs = map[string]bool{b.ID: true}
	a.selectedEdgeID = ""
	a.selectedEdgeIDs = map[string]bool{}
	a.marqueeArmed, a.marqueeActive = false, false
	a.marqueeBase = nil
	a.marqueeBaseEdges = nil
	a.dragOrigins = nil
	a.paramBufs = map[string]*string{}
	a.labelEdit = b.Label
	a.editSessionActive = false
	a.compileOpen = false
	a.centerTab = 0
	if a.zoom < 0.75 {
		a.zoom = 0.9
	}
	if a.canvasW > 0 && a.canvasH > 0 {
		cx, cy := blockCenter(b)
		a.panX = a.canvasW/2 - cx*a.zoom
		a.panY = a.canvasH/2 - cy*a.zoom
		a.pendingFit = false
	}
	a.status = fmt.Sprintf("已定位到代码块「%s」（子程序：%s，%s 第 %d 行）", BlockLabel(b, a.proj), r.Name, d.File, d.Line)
	a.toast("已定位到代码块：" + BlockLabel(b, a.proj))
}

func (a *App) compileDialog(c *ui.Context, p palette) {
	if !a.compileOpen {
		return
	}
	ui.DialogBase(c, &a.compileOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			compileTitle := "编译固件"
			compileSubtitle := "固件输出到 Documents/TileMCU/firmware/<工程名>"
			if isBrowserRuntime() {
				compileTitle = "编译固件"
				compileSubtitle = "浏览器版不支持本地编译，请导出工程后在本地工具链编译。"
			}
			dialogHeader(c, p, "terminal-box-line", compileTitle,
				compileSubtitle,
				func() { a.compileOpen = false })
			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 8, 20).Gap(8).Children(func() {
				if isBrowserRuntime() {
					textT(c, fmt.Sprintf("目标芯片：%s · 工程工具链：%s", a.proj.Chip, a.proj.Settings.Toolchain)).FontSize(11).TextColor(p.Text2).SingleLine()
					return
				}
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Width(230).Gap(3).Children(func() {
						textT(c, "编译器").FontSize(10.5).TextColor(p.Text3).SingleLine()
						sel := ui.Select(c, &a.compileCompiler, []string{"auto", "c51", "armclang", "arm-none-eabi-gcc", "gcc"}).FillWidth().FontSize(11.5).Label(T("编译器"))
						if sel.Changed() && !a.compileRunning {
							a.runCompile()
						}
					})
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						textT(c, fmt.Sprintf("目标芯片：%s · 工程工具链：%s", a.proj.Chip, a.proj.Settings.Toolchain)).FontSize(11).TextColor(p.Text2).SingleLine()
						avail := DetectCompilers()
						if len(avail) == 0 {
							textT(c, "未检测到可用编译器").FontSize(10.5).TextColor(p.Warn).SingleLine()
						} else {
							names := []string{}
							for _, ci := range avail {
								names = append(names, ci.Key)
							}
							textT(c, "可用："+strings.Join(names, "、")).FontSize(10.5).TextColor(p.Text3).SingleLine()
						}
					})
					runBtn := primaryIconButton(c, "refresh-line", "重新编译", "重新编译")
					if a.compileRunning {
						runBtn = runBtn.Disabled(true)
					}
					if runBtn.Clicked() {
						a.runCompile()
					}
				})
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(10, 20, 14, 20).Gap(10).Children(func() {
					res := a.compileResult
					if a.compileRunning {
						ui.Row(c).FillWidth().Padding(14).Gap(10).Radius(10).AlignItems(ui.Center).Background(p.AccentSoft).Border(1, p.Accent).Children(func() {
							loadingSpinner(c, p.Accent, 20, "正在编译固件")
							ui.Column(c).Grow(1).Gap(4).Children(func() {
								busy := "正在编译…"
								if strings.TrimSpace(a.compileBusyText) != "" {
									busy = a.compileBusyText
								}
								textT(c, busy).FontSize(13).Bold().TextColor(p.Accent).SingleLine()
							})
						})
						return
					}
					if res == nil {
						textT(c, "尚未运行编译。").FontSize(11.5).TextColor(p.Text3).Wrap()
						return
					}
					bannerBg, bannerBorder, bannerFg := p.Surface2, p.Border, p.Text
					if res.OK {
						bannerBg, bannerBorder, bannerFg = p.SuccessSoft, p.Success, p.Success
					} else if res.Errors > 0 {
						bannerBg, bannerBorder, bannerFg = p.DangerSoft, p.Danger, p.Danger
					} else {
						bannerBg, bannerBorder, bannerFg = p.WarnSoft, p.Warn, p.Warn
					}
					ui.Column(c).FillWidth().Padding(12, 14).Gap(4).Radius(10).Background(bannerBg).Border(1, bannerBorder).Children(func() {
						title := "编译检查未通过"
						iconName := "error-warning-line"
						if res.OK && len(res.Firmware) > 0 {
							title = "固件编译成功"
							iconName = "hard-drive-2-line"
						} else if res.OK {
							title = "语法检查通过"
							iconName = "check-line"
						} else if len(res.Skipped) > 0 && res.Errors == 0 {
							title = "未生成固件"
							iconName = "information-line"
							if isBrowserRuntime() {
								title = "浏览器版不支持本地编译"
							}
						} else if res.Errors > 0 {
							title = fmt.Sprintf("编译失败：%d 个错误、%d 个警告", res.Errors, res.Warnings)
						}
						if res.OK && res.Warnings > 0 {
							if len(res.Firmware) > 0 {
								title = fmt.Sprintf("固件编译成功（%d 条警告）", res.Warnings)
							} else {
								title = fmt.Sprintf("语法检查通过（%d 条警告）", res.Warnings)
							}
						}
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon(iconName)).FontSize(18).TextColor(bannerFg).Shrink(0)
							textT(c, title).FontSize(14).Bold().TextColor(bannerFg).SingleLine().Grow(1)
						})
						if res.Message != "" {
							textT(c, res.Message).FontSize(11).TextColor(p.Text2).Wrap()
						}
						if !res.OK && !isBrowserRuntime() && (res.Errors > 0 || len(res.Diagnostics) > 0) {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								textT(c, "可直接让 AI 读取诊断并修复对应积木").FontSize(10.4).TextColor(p.Text2).Grow(1).SingleLine()
								aiBtn := iconButton(c, "robot-2-line", "AI 分析并修复", "把编译诊断发送给 AI 助手分析并直接修复工程")
								if a.aiChatBusy {
									aiBtn = aiBtn.Disabled(true)
								}
								if aiBtn.Clicked() {
									a.aiFixCompileErrors()
								}
							})
						}
						if strings.TrimSpace(res.OutputDir) != "" {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, remixIcon("folder-3-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
								textT(c, "固件输出目录："+res.OutputDir).FontSize(10.4).TextColor(p.Text2).Grow(1).Selectable()
								openDir := iconButtonSmall(c, "folder-open-line", "打开目录", "在文件管理器中打开固件输出目录")
								if openDir.Clicked() {
									a.openCompileOutputDirAction()
								}
								cp := iconButtonSmall(c, "file-copy-line", "复制路径", "复制固件输出目录路径")
								if cp.Clicked() {
									a.copyTextValue("固件输出目录", res.OutputDir)
								}
							})
						}
						if len(res.Firmware) > 0 {
							ui.Column(c).FillWidth().Gap(4).Children(func() {
								ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
									textT(c, fmt.Sprintf("固件产物（%d 个）", len(res.Firmware))).FontSize(11).Bold().TextColor(p.Text2).SingleLine().Grow(1)
									flashBtn := primaryIconButton(c, "lightbulb-flash-line", "烧录固件…", "打开烧录窗口")
									if flashBtn.Clicked() {
										a.openFlashDialog()
									}
								})
								for _, art := range res.Firmware {
									art := art
									ui.Row(c).FillWidth().Height(30).Gap(8).AlignItems(ui.Center).Padding(2, 6).Radius(6).Background(p.Surface2).Border(1, p.Border).Children(func() {
										ui.Icon(c, remixIcon("hard-drive-2-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
										textT(c, art.Name).Font(monoFont).FontSize(11).TextColor(p.Text).SingleLine()
										badge(c, p, strings.ToUpper(art.Kind), p.Accent, p.AccentSoft)
										textT(c, formatFileSize(art.Bytes)).FontSize(10).TextColor(p.Text3).SingleLine()
										ui.Box(c).Grow(1)
										cp := iconButtonSmall(c, "file-copy-line", "复制路径", "复制固件路径")
										if cp.Clicked() {
											a.copyTextValue("固件路径", art.Path)
										}
									})
								}
							})
						}
						meta := fmt.Sprintf("编译器：%s（%s） · %d 个源文件 · %dms", res.Compiler, res.Toolchain, res.CheckedFiles, res.DurationMS)
						if len(res.Skipped) > 0 && len(res.Firmware) == 0 {
							meta = fmt.Sprintf("未编译（%s） · %dms", res.Toolchain, res.DurationMS)
						} else if len(res.Firmware) == 0 {
							meta = fmt.Sprintf("语法检查（%s） · %d 个源文件 · %dms", res.Toolchain, res.CheckedFiles, res.DurationMS)
						}
						if !isBrowserRuntime() {
							textT(c, meta).FontSize(10).TextColor(p.Text4).Wrap().Selectable()
						}
					})
					if res.OK && res.Size != nil {
						a.firmwareSizeCard(c, p, res.Size)
					}

					if len(res.Diagnostics) > 0 {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							textT(c, fmt.Sprintf("诊断（%d 条）", len(res.Diagnostics))).FontSize(11.5).Bold().TextColor(p.Text2).SingleLine().Grow(1)
							copyAll := iconButtonSmall(c, "clipboard-line", "复制全部", "复制全部编译诊断")
							if copyAll.Clicked() {
								a.copyTextValue("编译诊断", compileDiagnosticsText(res))
							}
						})
						for idx, diag := range res.Diagnostics {
							d := diag
							sevCol, sevBg, sevLabel := p.Text3, p.Surface3, "提示"
							switch d.Severity {
							case "error":
								sevCol, sevBg, sevLabel = p.Danger, p.DangerSoft, "错误"
							case "warning":
								sevCol, sevBg, sevLabel = p.Warn, p.WarnSoft, "警告"
							}
							diagCard := ui.Column(c).FillWidth().Padding(10, 12).Gap(4).Radius(9).Background(p.Surface2).Border(1, p.Border).Children(func() {
								ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
									badge(c, p, sevLabel, sevCol, sevBg)
									loc := fmt.Sprintf("%s:%d", d.File, d.Line)
									if d.Column > 0 {
										loc += fmt.Sprintf(":%d", d.Column)
									}
									textT(c, loc).FontSize(11).TextColor(p.Text2).SingleLine().Selectable()
									ui.Box(c).Grow(1)
									textT(c, fmt.Sprintf("#%d", idx+1)).FontSize(9.5).TextColor(p.Text4).SingleLine()
								})
								textT(c, d.Message).FontSize(11.6).TextColor(p.Text).Wrap().Selectable()
								if d.Mapped {
									ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
										target := "对应积木：" + d.BlockLabel
										if d.RoutineName != "" {
											target += " · 子程序：" + d.RoutineName
										}
										textT(c, target).FontSize(10.6).TextColor(p.Accent).SingleLine().Grow(1)
										jump := primaryIconButton(c, "layout-grid-line", "定位到积木", "定位到对应积木")
										if jump.Clicked() {
											a.jumpToBlock(d)
										}
									})
								} else {
									textT(c, "未映射到积木，请打开对应源码修改。").FontSize(10.2).TextColor(p.Text3).Wrap()
								}
							})
							diagCard.ContextMenu(func(m *ui.Menu) {
								if d.Mapped {
									if menuItem(m, "layout-grid-line", "定位到对应积木").Chosen() {
										a.jumpToBlock(d)
									}
								}
								if menuItem(m, "file-copy-line", "复制错误信息").Chosen() {
									a.copyTextValue("错误信息", d.Message)
								}
								loc := fmt.Sprintf("%s:%d", d.File, d.Line)
								if d.Column > 0 {
									loc += fmt.Sprintf(":%d", d.Column)
								}
								if menuItem(m, "file-code-line", "复制文件位置").Chosen() {
									a.copyTextValue("文件位置", loc)
								}
								if menuItem(m, "clipboard-line", "复制完整诊断").Chosen() {
									text := fmt.Sprintf("[%s] %s\n%s\n%s", sevLabel, loc, d.Message, widgetBlockText(d))
									a.copyTextValue("完整诊断", strings.TrimSpace(text))
								}
							})
						}
					} else if res.OK {
						ui.Column(c).FillWidth().Padding(14).Gap(4).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							if len(res.Firmware) > 0 {
								textT(c, "固件已生成，可烧录。").FontSize(11.5).TextColor(p.Text2).Wrap()
							} else {
								textT(c, "语法检查通过，未生成固件。").FontSize(11.5).TextColor(p.Text2).Wrap()
							}
						})
					}

					if strings.TrimSpace(res.Output) != "" {
						toggleIcon := "arrow-down-s-line"
						label := "编译器输出"
						if a.compileShowOutput {
							toggleIcon = "arrow-up-s-line"
							label = "收起输出"
						}
						toggle := iconButtonSmall(c, toggleIcon, label, "展开或收起编译器输出")
						if toggle.Clicked() {
							a.compileShowOutput = !a.compileShowOutput
						}
						if a.compileShowOutput {
							ui.Column(c).FillWidth().Padding(10, 12).Gap(4).Radius(8).Background(p.CodeBg).Border(1, p.Border).Children(func() {
								textT(c, res.Output).Font(monoFont).FontSize(10.2).TextColor(p.Text2).Wrap().Selectable()
							})
						}
					}
					if strings.TrimSpace(res.Command) != "" {
						textT(c, "命令："+res.Command).FontSize(9.6).TextColor(p.Text4).Wrap().Selectable()
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				if !isBrowserRuntime() {
					buildFlash := iconButton(c, "lightbulb-flash-line", "编译并烧录", "重新编译，成功后自动打开烧录并写入固件（F8）")
					if a.compileRunning {
						buildFlash = buildFlash.Disabled(true)
					}
					if buildFlash.Clicked() {
						a.startCompileAndFlash()
					}
				}
				closeBtn := iconButton(c, "close-line", "关闭", "关闭")
				if closeBtn.Clicked() {
					a.compileOpen = false
				}
			})
		})
	})
}
