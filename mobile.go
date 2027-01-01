package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Narrow screens (phones and portrait tablets) switch from the three-column
// desktop IDE to a single-pane workspace driven by a bottom tab bar.
const mobileLayoutBreakpoint float32 = 900

func isMobileLayoutWidth(winW float32) bool {
	return winW > 0 && winW < mobileLayoutBreakpoint
}

// sortGeneratedPaths puts the files users open most often first, then sorts the
// rest, matching the desktop generated-code browser ordering.
func sortGeneratedPaths(paths []string) {
	preferred := []string{"Core/Src/main.c", "Core/Src/blocks.c", "Core/Inc/board_pins.h", "Core/Inc/blocks.h",
		"Core/Inc/tile_app_config.h", "Makefile", "CMakeLists.txt", "README.md"}
	present := map[string]bool{}
	for _, p := range paths {
		present[p] = true
	}
	ordered := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, p := range preferred {
		if present[p] {
			ordered = append(ordered, p)
			seen[p] = true
		}
	}
	rest := make([]string, 0, len(paths))
	for _, p := range paths {
		if !seen[p] {
			rest = append(rest, p)
		}
	}
	sort.Strings(rest)
	ordered = append(ordered, rest...)
	copy(paths, ordered)
}

func (a *App) mobilePaneName() string {
	pane := strings.TrimSpace(a.mobilePane)
	if pane == "" {
		pane = "workspace"
	}
	if pane == "ai" && !a.aiOpen {
		return "workspace"
	}
	switch pane {
	case "workspace", "blocks", "props", "ai":
		return pane
	default:
		return "workspace"
	}
}

func (a *App) mobileActiveTab() string {
	switch a.mobilePaneName() {
	case "blocks":
		return "blocks"
	case "props":
		return "props"
	case "ai":
		return "ai"
	}
	if a.centerTab == 1 {
		return "code"
	}
	// Business code also lives in the code workspace; keep the nav highlight on
	// the code tab so the active pane is always obvious.
	if a.centerTab == 2 {
		return "code"
	}
	return "canvas"
}

func (a *App) mobileMoreMenuItems(m *ui.Menu) {
	m.MaxWidth(320)
	if menuItem(m, "arrow-go-back-line", "撤销").Disabled(len(a.undo) == 0).Chosen() {
		a.undoAction()
	}
	if menuItem(m, "arrow-go-forward-line", "重做").Disabled(len(a.redo) == 0).Chosen() {
		a.redoAction()
	}
	m.Separator()
	if menuItem(m, "folder-open-line", "打开工程 (.tilemcu)…").Disabled(a.dialogBusy).Chosen() {
		a.startOpenProject()
	}
	if menuItem(m, "file-add-line", "新建 / 选择模板…").Disabled(a.dialogBusy).Chosen() {
		a.startTemplates()
	}
	if menuItem(m, "save-line", "保存工程").Disabled(a.dialogBusy).Chosen() {
		a.startSaveProject(false)
	}
	if menuItem(m, "file-copy-line", "另存为…").Disabled(a.dialogBusy).Chosen() {
		a.startSaveProject(true)
	}
	m.Separator()
	if menuItem(m, "cpu-line", "选择芯片…").Disabled(a.dialogBusy).Chosen() {
		a.openChipPicker("header")
	}
	if menuItem(m, "map-pin-line", "引脚图").Chosen() {
		a.openPinout("")
	}
	if menuItem(m, "settings-3-line", "工程设置").Chosen() {
		a.openSettingsDialog()
	}
	if menuItem(m, "search-line", "工程搜索与替换…").Disabled(a.dialogBusy).Chosen() {
		a.openSearchDialog()
	}
	m.Separator()
	if menuItem(m, "file-upload-line", "导入单个 C/H 文件…").Disabled(a.dialogBusy).Chosen() {
		a.startImportFile()
	}
	if menuItem(m, "folder-3-line", "导入工程文件夹…").Disabled(a.dialogBusy).Chosen() {
		a.startImport()
	}
	m.Separator()
	if menuItem(m, "terminal-box-line", "编译固件").Disabled(a.dialogBusy).Chosen() {
		a.startCompile()
	}
	if menuItem(m, "export-line", "导出工程").Disabled(a.dialogBusy).Chosen() {
		a.startExport()
	}
	if menuItem(m, "settings-5-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
		a.openExportDialog()
	}
	m.Separator()
	if menuItem(m, "robot-2-line", "AI 工程助手").Chosen() {
		a.openAIPane()
	}
	if menuItem(m, "robot-2-line", "AI 设置…").Chosen() {
		a.openAISettingsDialog()
	}
	if menuItem(m, "book-open-line", "上手指南").Chosen() {
		a.guideOpen = true
	}
	themeLabel := "切换为深色主题"
	if a.themeDark {
		themeLabel = "切换为浅色主题"
	}
	if menuItem(m, "palette-line", themeLabel).Chosen() {
		a.themeDark = !a.themeDark
	}
	if a.isSimpleMode() {
		if menuItem(m, "equalizer-line", "切换到专业模式").Chosen() {
			a.setUIMode(uiModePro)
		}
	} else {
		if menuItem(m, "equalizer-line", "切换到简洁模式").Chosen() {
			a.setUIMode(uiModeSimple)
		}
	}
	m.Separator()
	if menuItem(m, "download-2-line", "安装到手机桌面（App）").Chosen() {
		a.installToHomeAction()
	}
}

func (a *App) installToHomeAction() {
	if !isBrowserRuntime() {
		a.status = "桌面版无需安装"
		a.toast("手机浏览器中可「添加到主屏幕」")
		return
	}
	if browserInstallAppPrompt() {
		a.status = "已弹出安装提示"
		return
	}
	a.status = "请在浏览器菜单选择「添加到主屏幕」"
	a.toast("请从浏览器菜单「添加到主屏幕」")
}

func (a *App) mobileHeader(c *ui.Context, p palette) {
	winW, _ := c.Size()
	ui.Row(c).FillWidth().Height(48).Shrink(0).Padding(0, 8).Gap(6).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		if brandLogo != nil {
			ui.Image(c, brandLogo).Width(26).Height(26).Shrink(0).Tooltip(T("TileMCU · 拖拽一下 开发如此简单"))
		} else {
			ui.Box(c).Width(26).Height(26).Radius(7).Shrink(0).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				textT(c, "T").FontSize(14).Bold().TextColor(ui.Hex("#ffffff"))
			})
		}
		if winW >= 370 {
			textT(c, "TileMCU").FontSize(13.5).Bold().TextColor(p.Text).Shrink(0).SingleLine()
		}
		projLabel := strings.TrimSpace(a.proj.Name)
		if projLabel == "" {
			projLabel = "未命名工程"
		}
		projLabel = fitRunes(projLabel, 16)
		if a.projectDirty {
			projLabel = "● " + projLabel
		}
		projBtn := ui.MenuButton(c, projLabel, a.projectMenuItems).Grow(1).Height(34).Padding(4, 8).Radius(8).FontSize(12).
			Background(p.Surface2).Border(1, p.Border).Tooltip("工程菜单：" + a.proj.Name)
		_ = projBtn
		openBtn := buttonT(c, "").Gap(4).Height(34).Padding(4, 8).Radius(8).FontSize(12).
			Cursor(ui.CursorPointer).Shrink(0).Background(p.AccentSoft).Border(1, p.Accent).
			Label("顶部打开工程").Tooltip(T("打开工程文件（.tilemcu）"))
		if openBtn.Clicked() && !a.dialogBusy {
			a.startOpenProject()
		}
		openBtn.Children(func() {
			ui.Icon(c, remixIcon("folder-open-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "打开").FontSize(12).TextColor(p.Accent).SingleLine()
		})
		if !a.isSimpleMode() {
			undo := iconOnlyButton(c, "arrow-go-back-line", "撤销（Ctrl+Z）").Width(34).Height(34).Radius(8)
			if len(a.undo) == 0 {
				undo = undo.Disabled(true)
			}
			if undo.Clicked() {
				a.undoAction()
			}
		}
		more := ui.MenuButton(c, "更多", a.mobileMoreMenuItems).Height(34).Padding(4, 9).Radius(8).FontSize(12).
			Background(p.Surface2).Border(1, p.Border).Label(T("移动端更多菜单"))
		_ = more
	})
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
}

func (a *App) mobileMain(c *ui.Context, p palette) {
	ui.Column(c).Grow(1).FillWidth().Background(p.Bg).Children(func() {
		switch pane := a.mobilePaneName(); pane {
		case "blocks":
			motionPane(c, "mobile-blocks", func() { a.leftSidebarMobile(c, p) })
		case "props":
			motionPane(c, "mobile-props", func() { a.rightPanelMobile(c, p) })
		case "ai":
			motionPane(c, "mobile-ai", func() { a.aiChatPanelWith(c, p, true) })
		default:
			a.centerArea(c, p)
		}
	})
}

func (a *App) mobileStatusStrip(c *ui.Context, p palette) {
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
	ui.Row(c).FillWidth().Height(24).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		col := p.Accent
		statusIcon := "information-line"
		if a.busyText != "" {
			col = p.Warn
		} else if strings.Contains(a.status, "失败") || strings.Contains(a.status, "错误") || strings.Contains(a.status, "冲突") {
			col = p.Danger
			statusIcon = "error-warning-line"
		} else if strings.Contains(a.status, "已保存") || strings.Contains(a.status, "完成") || strings.Contains(a.status, "恢复") {
			col = p.Success
			statusIcon = "check-line"
		}
		if a.busyText != "" {
			loadingSpinner(c, col, 12, "正在处理："+a.busyText)
		} else {
			ui.Icon(c, remixIcon(statusIcon)).FontSize(12).TextColor(col).Shrink(0)
		}
		msg := a.status
		if a.busyText != "" {
			msg = "正在处理：" + a.busyText
		}
		if strings.TrimSpace(msg) == "" {
			msg = "就绪"
		}
		textT(c, msg).FontSize(10.3).TextColor(p.Text2).Grow(1).SingleLine().Tooltip(msg).ContentTransition(statusContentTransition())
		if a.projectDirty {
			textT(c, "● 未保存").FontSize(9.6).Bold().TextColor(p.Warn).Shrink(0).SingleLine()
		} else if strings.TrimSpace(a.projectPath) != "" {
			textT(c, "已保存").FontSize(9.6).TextColor(p.Success).Shrink(0).SingleLine()
		}
	})
}

func (a *App) mobileNavBar(c *ui.Context, p palette) {
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
	ui.Row(c).FillWidth().Height(56).Shrink(0).Padding(4, 4).Gap(2).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		tabs := []struct {
			key, icon, label string
		}{
			{"blocks", "dashboard-line", "积木"},
			{"canvas", "layout-grid-line", "画布"},
			{"code", "code-s-line", "代码"},
			{"props", "settings-3-line", "属性"},
			{"ai", "robot-2-line", "AI"},
		}
		activeKey := a.mobileActiveTab()
		for _, tb := range tabs {
			tb := tb
			active := activeKey == tb.key
			btn := ui.ButtonBase(c).Grow(1).Height(48).Padding(3, 4).Gap(2).Radius(10).
				Column().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Label("底部导航：" + tb.label).Tooltip("切换到「" + tb.label + "」")
			if active {
				btn = btn.Background(p.AccentSoft)
			} else if btn.Hovered() {
				btn = btn.Background(p.Hover)
			}
			if btn.Clicked() {
				switch tb.key {
				case "blocks":
					a.mobilePane = "blocks"
				case "canvas":
					a.mobilePane = "workspace"
					a.centerTab = 0
				case "code":
					a.mobilePane = "workspace"
					a.centerTab = 1
				case "props":
					a.mobilePane = "props"
				case "ai":
					a.openAIPane()
				}
			}
			btn = colorsOnly(btn)
			btn.Children(func() {
				col := p.Text2
				if active {
					col = p.Accent
				}
				if tb.key == "ai" && a.aiChatBusy {
					loadingSpinner(c, p.Accent, 16, "AI 正在思考")
				} else {
					ui.Icon(c, remixIcon(tb.icon)).FontSize(18).TextColor(col).Shrink(0)
				}
				textT(c, tb.label).FontSize(10.3).TextColor(col).SingleLine()
			})
			pose := ui.Pose{}
			if active {
				pose.Y = -1
			}
			if btn.Pressed() {
				pose.Scale = 0.94
			}
			btn = btn.AnimatePose(pose, pressSpring)
			_ = btn
		}
	})
}

func (a *App) mobileCanvasControls(c *ui.Context, p palette) {
	zoomStep := func(factor float32) {
		w, h := a.canvasW, a.canvasH
		if w <= 0 || h <= 0 {
			w, h = 800, 600
		}
		a.zoomBy(factor, w/2, h/2)
	}
	ui.Row(c).Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).Right(10).Bottom(12).
		Padding(4).Gap(2).Radius(12).Background(p.Surface).Border(1, p.Border).
		Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.28)).AlignItems(ui.Center).Children(func() {
		btn := func(iconName, label string, tip string, onClick func()) {
			b := ui.ButtonBase(c).Width(34).Height(34).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
				Cursor(ui.CursorPointer).Label(label).Tooltip(tip)
			if b.Hovered() {
				b = b.Background(p.Hover)
			}
			if b.Clicked() && onClick != nil {
				onClick()
			}
			b.Children(func() {
				ui.Icon(c, remixIcon(iconName)).FontSize(17).TextColor(p.Text2)
			})
			_ = b
		}
		btn("zoom-out-line", "缩小画布", "缩小画布", func() { zoomStep(0.85) })
		ui.Box(c).Width(42).Height(34).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			textT(c, fmt.Sprintf("%d%%", int(a.zoom*100+0.5))).FontSize(10.5).TextColor(p.Text2).SingleLine().ContentTransition(numberContentTransition())
		})
		btn("zoom-in-line", "放大画布", "放大画布", func() { zoomStep(1.18) })
		ui.Box(c).Width(1).Height(20).Background(p.Border).Margin(2, 0)
		btn("fullscreen-line", "适应画布", "缩放到适合当前画布全部代码块", func() { a.requestFit() })
	})
}

func (a *App) mobileCodeTab(c *ui.Context, p palette, paths []string, byPath map[string]string, warnings []string) {
	content := byPath[a.genFile]
	lineCount := strings.Count(content, "\n") + 1
	ui.Column(c).Grow(1).FillWidth().Background(p.CodeBg).Children(func() {
		ui.Row(c).FillWidth().Height(44).Shrink(0).Padding(0, 8).Gap(6).AlignItems(ui.Center).Background(p.Surface).Children(func() {
			pick := ui.ButtonBase(c).Grow(1).Height(34).Padding(4, 9).Gap(6).Radius(8).
				Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer).
				Label("选择生成文件").Tooltip(T("切换要查看的生成文件"))
			if pick.Hovered() {
				pick = pick.Background(p.Hover)
			}
			if pick.Clicked() {
				a.mobileFileSearch = ""
				a.mobileFilePickerOpen = true
			}
			pick.Children(func() {
				ui.Icon(c, remixIcon("file-list-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
				textT(c, a.genFile).Font(monoFont).FontSize(10.6).TextColor(p.Text).Grow(1).SingleLine()
				textT(c, fmt.Sprintf("%d 个文件", len(paths))).FontSize(9.5).TextColor(p.Text3).Shrink(0).SingleLine()
			})
			_ = pick
			copyBtn := iconOnlyButton(c, "file-copy-line", "复制当前生成文件全文").Width(34).Height(34).Radius(8).Border(1, p.Border).Background(p.Surface2).Label(T("复制生成文件"))
			if copyBtn.Clicked() {
				mygo.Clipboard.WriteText(content)
				a.status = "已复制生成文件内容：" + a.genFile
				a.toast("已复制 " + a.genFile + " 到剪贴板")
			}
			exportBtn := iconOnlyButton(c, "file-download-line", sourceExportTip()).Width(34).Height(34).Radius(8).Border(1, p.Border).Background(p.Surface2).Label(T("导出源码压缩包"))
			if exportBtn.Clicked() && !a.dialogBusy {
				a.startExportSourceCode()
			}
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
		if len(warnings) > 0 {
			ui.Row(c).FillWidth().Shrink(0).Padding(5, 10).Gap(6).AlignItems(ui.Center).Background(p.WarnSoft).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Warn).Shrink(0)
				textT(c, fmt.Sprintf("生成提示（%d）：%s", len(warnings), warnings[0])).FontSize(10.5).TextColor(p.Warn).Wrap()
			})
		}
		ui.Row(c).FillWidth().Height(26).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).Background(p.CodeBg).Children(func() {
			ui.Icon(c, remixIcon("code-s-line")).FontSize(12).TextColor(p.Text3).Shrink(0)
			textT(c, fmt.Sprintf("%d 行 · 可选中复制", lineCount)).FontSize(10).TextColor(p.Text3).Grow(1).SingleLine()
		})
		ui.ScrollBoth(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Padding(8, 10, 16, 10).Gap(0).Children(func() {
				codePreviewView(c, p, content, a.genFile, 1200)
			})
		})
	})
}

func (a *App) mobileCodePickerDialog(c *ui.Context, p palette) {
	if !a.mobileFilePickerOpen {
		return
	}
	gen := a.generatedProjectForUI()
	paths := []string{}
	if gen != nil {
		for _, f := range gen.Files {
			paths = append(paths, f.Path)
		}
		sortGeneratedPaths(paths)
	}
	ui.DialogBase(c, &a.mobileFilePickerOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.52))
		modalCard(c, panel, p, 420, 620)
		panel.Children(func() {
			dialogHeader(c, p, "file-list-line", "选择生成文件", fmt.Sprintf("共 %d 个文件", len(paths)), func() {
				a.mobileFilePickerOpen = false
			})
			ui.Row(c).FillWidth().Shrink(0).Padding(4, 14, 8, 14).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("search-line")).FontSize(14).TextColor(p.Text3).Shrink(0)
				ui.TextInput(c, &a.mobileFileSearch).Grow(1).FontSize(12).Label(T("筛选生成文件")).Placeholder(T("筛选路径，如 main / hal / Makefile"))
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			query := strings.ToLower(strings.TrimSpace(a.mobileFileSearch))
			shown := 0
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(6, 8, 12, 8).Gap(3).Children(func() {
					for _, pp := range paths {
						if query != "" && !strings.Contains(strings.ToLower(pp), query) {
							continue
						}
						shown++
						filePath := pp
						active := pp == a.genFile
						row := ui.ButtonBase(c).FillWidth().Height(44).Shrink(0).Padding(6, 9).Radius(8).
							Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
						if active {
							row = row.Border(1, p.Accent).Background(p.AccentSoft)
						} else if row.Hovered() {
							row = row.Background(p.Hover)
						}
						if row.Clicked() {
							a.genFile = filePath
							a.mobileFilePickerOpen = false
							a.mobilePane = "workspace"
							a.centerTab = 1
						}
						row.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
								ui.Icon(c, remixIcon(fileIconForName(pp))).FontSize(15).TextColor(p.Accent).Shrink(0)
								textT(c, pp).Font(monoFont).FontSize(11.3).TextColor(p.Text).Grow(1).SingleLine()
								if active {
									iconBadge(c, "check-line", "当前", p.Accent, p.AccentSoft)
								}
							})
						})
					}
					if shown == 0 {
						ui.Column(c).FillWidth().Padding(20, 14).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("search-line")).FontSize(22).TextColor(p.Text3).Shrink(0)
							textT(c, "没有匹配的生成文件").FontSize(12).TextColor(p.Text3).SingleLine()
						})
					}
				})
			})
		})
	})
}
