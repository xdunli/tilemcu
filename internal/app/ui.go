package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) currentPalette() palette {
	if a.themeDark {
		return darkPalette()
	}
	return lightPalette()
}

func (a *App) view(c *ui.Context) {
	if !a.serialPanelOpen && a.serialDev != nil {
		a.closeSerialPort()
	}
	p := a.currentPalette()
	c.SetTheme(p.Theme())
	c.SetMenuPresentation(ui.PopoverMenus)
	if a.onboarding.active {
		if a.onboarding.targets == nil {
			a.onboarding.targets = make(map[string]ui.Rect, 16)
		} else {
			clear(a.onboarding.targets)
		}
		a.syncOnboardingProgress()
	}

	if a.pendingToast != "" {
		msg := a.pendingToast
		a.pendingToast = ""
		c.Toast(T(msg))
	}

	// Global shortcuts.
	if a.homeOpen {
		if !a.anyModalOpen() && (c.Shortcut(ui.Cmd|ui.Shift, ui.KeyO) || c.Shortcut(ui.Cmd, ui.KeyO)) {
			a.homeStartOpen()
		}
	} else {
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) || c.Shortcut(ui.Cmd, ui.KeyY) {
			a.redoAction()
		} else if c.Shortcut(ui.Cmd, ui.KeyZ) {
			a.undoAction()
		}
		if c.Shortcut(ui.Cmd, ui.KeyO) && !a.anyModalOpen() {
			a.startImport()
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyO) && !a.anyModalOpen() {
			a.startOpenProject()
		}
		if c.Shortcut(ui.Cmd, ui.KeyE) && !a.anyModalOpen() {
			a.startExport()
		}
		if c.Shortcut(ui.Cmd, ui.KeyB) && !a.anyModalOpen() {
			a.openAIModal()
		}
		if c.Shortcut(ui.Cmd, ui.KeyK) && !a.anyModalOpen() {
			a.openChipPicker("header")
		}
		if c.Shortcut(ui.Cmd, ui.KeyF) && !a.anyModalOpen() {
			a.openSearchDialog()
		}
		if c.Shortcut(ui.Cmd, ui.KeyH) && !a.anyModalOpen() {
			a.openSearchDialog()
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyP) && !a.anyModalOpen() {
			a.openCommandPalette()
		}
		if c.Shortcut(ui.Cmd, ui.KeyP) && !a.anyModalOpen() {
			a.openCommandPalette()
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyI) && !a.anyModalOpen() {
			a.openQuickInsertPalette()
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyM) && !a.anyModalOpen() {
			a.openSerialDialog()
		}
		if c.Shortcut(0, ui.KeyF7) && !a.anyModalOpen() {
			a.startCompile()
		}
		if c.Shortcut(0, ui.KeyF8) && !a.anyModalOpen() {
			a.triggerBuildFlashShortcut()
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyS) && !a.anyModalOpen() {
			a.startSaveProject(true)
		} else if c.Shortcut(ui.Cmd, ui.KeyS) {
			if a.sourceOpen {
				if !a.sourceReadOnly {
					a.saveSourceFile()
				}
			} else if !a.anyModalOpen() {
				a.startSaveProject(false)
			}
		}
		// Delete / Backspace removes the focused canvas selection. Focused text
		// fields consume these keys first, so editing a parameter never deletes a
		// block. Guarded by the modal check so dialogs keep their own editing keys.
		if !a.anyModalOpen() && a.linkFromID != "" && c.Shortcut(0, ui.KeyEscape) {
			a.clearLinkState()
			a.status = "已取消端点连线"
		}
		if !a.anyModalOpen() && (c.Shortcut(0, ui.KeyDelete) || c.Shortcut(0, ui.KeyBackspace)) {
			a.deleteSelectionAction()
		}
		// Block clipboard shortcuts only on the canvas and while a text field is
		// not focused, so editing parameter/source text keeps normal edit keys.
		if !a.anyModalOpen() && a.centerTab == 0 && !c.FocusTakesText() {
			if c.Shortcut(ui.Cmd, ui.KeyC) {
				a.copySelectedBlocks(false)
			}
			if c.Shortcut(ui.Cmd, ui.KeyX) {
				a.cutSelectedBlocks()
			}
			if c.Shortcut(ui.Cmd, ui.KeyV) {
				a.pasteClipboard(false, 0, 0)
			}
			if c.Shortcut(ui.Cmd, ui.KeyD) {
				a.duplicateSelectedBlock()
			}
			if c.Shortcut(ui.Cmd, ui.KeyA) {
				a.selectAllCanvasBlocks()
			}
			if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyL) {
				a.connectSelectedBlocks()
			}
			if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyK) {
				a.selectSimilarBlocksAction()
			}
		}
	}

	root := ui.Column(c).Fill().Background(p.Bg).Font(uiFont).FontSize(13).TextColor(p.Text)
	root.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if d := a.paletteDrag; d != nil && d.Moved {
			label := fitRunes(d.Label, 18)
			w := float32(len([]rune(label)))*12.5 + 34
			dr := ui.Rect{X: d.WinX + 14, Y: d.WinY + 12, W: w, H: 34}
			pt.Shadow(dr, 8, 0, 6, 16, 0, ui.RGBA(0, 0, 0, 0.32))
			pt.Fill(dr, paletteAccent(d.Type, d.Module, d.Category, p), 8)
			pt.Text(dr.X+14, dr.Y+8, label, 12, ui.Hex("#ffffff"))
		}
	})
	// Large blocking selectors cover the editor on desktop; rebuilding the whole
	// palette/canvas/inspector tree behind an opaque dimmed backdrop only burns
	// frame time. Keep the background shell empty while such a selector is open
	// (unless onboarding is highlighting editor targets).
	skipBackground := !a.homeOpen && !a.onboarding.active && (a.chipPickerOpen || a.templateOpen)
	if !skipBackground {
		root.Children(func() {
			winW, _ := c.Size()
			if a.homeOpen {
				if isMobileLayoutWidth(winW) {
					a.homeMobile(c, p, winW)
				} else {
					a.windowTitleBar(c, p)
					a.homeView(c, p, winW)
				}
				return
			}
			if isMobileLayoutWidth(winW) {
				a.mobileHeader(c, p)
				a.mobileMain(c, p)
				a.mobileStatusStrip(c, p)
				a.mobileNavBar(c, p)
				a.sdkDownloadCorner(c, p)
				return
			}
			a.windowTitleBar(c, p)
			a.header(c, p)
			if a.busyText != "" {
				ui.Row(c).FillWidth().Height(28).Shrink(0).Padding(0, 14).Gap(8).AlignItems(ui.Center).Background(p.AccentSoft).Children(func() {
					loadingSpinner(c, p.Accent, 15, "正在处理："+a.busyText)
					textT(c, a.busyText).FontSize(11.5).TextColor(p.Accent).SingleLine().Grow(1)
					textT(c, "请稍候…").FontSize(11).TextColor(p.Text3).SingleLine()
				})
			}
			// Body: left palette / center workspace / right inspector with
			// collapsible and resizable sidebars.
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				if !a.leftSidebarCollapsed {
					a.leftSidebar(c, p)
				}
				a.sidebarDivider(c, p, true)
				a.centerArea(c, p)
				if a.isSimpleMode() {
					if a.rightSidebarVisible() {
						a.rightPanel(c, p)
					}
				} else {
					a.sidebarDivider(c, p, false)
					if !a.rightSidebarCollapsed {
						a.rightPanel(c, p)
					}
				}
			})
			a.statusBar(c, p)
			a.sdkDownloadCorner(c, p)
		})
	}

	if a.homeOpen {
		// 导览台只需要与工程打开/新建、引导、未保存确认和用户系统相关的弹窗。
		a.guideDialog(c, p)
		a.templateDialog(c, p)
		a.templateSaveDialog(c, p)
		a.browserUnsupportedDialog(c, p)
		a.cloudAuthDialog(c, p)
		a.cloudUserCenterDialog(c, p)
		a.cloudDeactivateDialog(c, p)
		a.invitePosterDialog(c, p)
		a.cloudConfirmDialog(c, p)
		a.remoteUpdateDialog(c, p)
		a.remoteChangelogDialog(c, p)
		a.remoteAnnouncementDialog(c, p)
		a.cloudLegalDialog(c, p)
		a.remoteAnnouncementCenterDialog(c, p)
		// 未保存确认弹窗必须最后渲染，才能盖在可能触发 guardUnsaved 的
		// 用户中心 / 云端恢复弹窗之上，避免确认框被遮挡。
		a.unsavedDialog(c, p)
		a.renderOnboardingUI(c, p)
		return
	}

	a.pinoutDialog(c, p)
	a.sourceDialog(c, p)
	a.guideDialog(c, p)
	a.settingsDialog(c, p)
	a.templateDialog(c, p)
	a.templateSaveDialog(c, p)
	a.versionDialog(c, p)
	a.compileDialog(c, p)
	a.exportDialog(c, p)
	a.chipPickerDialog(c, p)
	a.renameDialog(c, p)
	a.batchParamDialog(c, p)
	a.batchPinDialog(c, p)
	a.aiSettingsDialog(c, p)
	a.oledImageDialog(c, p)
	a.pixelArtDialog(c, p)
	a.searchDialog(c, p)
	a.commandPaletteDialog(c, p)
	a.snippetSaveDialog(c, p)
	a.snippetLibraryDialog(c, p)
	a.flashDialog(c, p)
	a.serialDialog(c, p)
	a.mobileCodePickerDialog(c, p)
	a.mobileContextDialog(c, p)
	a.browserUnsupportedDialog(c, p)
	a.cloudAuthDialog(c, p)
	a.cloudUserCenterDialog(c, p)
	a.cloudDeactivateDialog(c, p)
	a.invitePosterDialog(c, p)
	a.cloudConfirmDialog(c, p)
	a.remoteUpdateDialog(c, p)
	a.remoteChangelogDialog(c, p)
	a.remoteAnnouncementDialog(c, p)
	a.cloudLegalDialog(c, p)
	a.remoteAnnouncementCenterDialog(c, p)
	a.hardwareReviewDialog(c, p)
	// 未保存确认弹窗最后渲染，保证盖在触发它的云端弹窗之上。
	a.unsavedDialog(c, p)
	a.renderOnboardingUI(c, p)
}

// ---- Header ----

func (a *App) header(c *ui.Context, p palette) {
	winW, _ := c.Size()
	ui.Row(c).FillWidth().Height(50).Shrink(0).Padding(0, 12).Gap(toolbarGap).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		// Desktop windows already show the brand mark and title in the custom
		// title bar, so the header skips the large logo there; the web build
		// has no custom title bar and keeps it.
		showBrand := showBrandLockup(winW)
		fixedW := float32(0)
		fixedCount := 0
		if showBrand {
			fixedW = 32 + 64 // brand logo + title column
			fixedCount = 2
		}
		addFixed := func(w float32) {
			fixedW += w
			fixedCount++
		}
		if showBrand {
			brandMenu := func(m *ui.Menu) {
				if menuItem(m, "book-open-line", "打开上手指南").Chosen() {
					a.guideOpen = true
				}
				if menuItem(m, "settings-3-line", "打开工程设置…").Chosen() {
					a.openSettingsDialog()
				}
				if menuItem(m, "map-pin-line", "打开引脚图…").Chosen() {
					a.openPinout("")
				}
				m.Separator()
				themeLabel := "切换为深色主题"
				if a.themeDark {
					themeLabel = "切换为浅色主题"
				}
				if menuItem(m, "palette-line", themeLabel).Chosen() {
					a.themeDark = !a.themeDark
				}
			}
			// Original old Tauri M-circuit brand logo (SVG vector, identical to the old
			// desktop app). Keep this asset untouched instead of substituting a generic
			// Remix CPU glyph.
			var brandIcon ui.Element
			if brandLogo != nil {
				brandIcon = ui.Image(c, brandLogo).Width(32).Height(32).
					Tooltip("TileMCU")
			} else {
				brandIcon = ui.Box(c).Width(32).Height(32).Radius(8).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					textT(c, "T").FontSize(16).Bold().TextColor(ui.Hex("#ffffff"))
				})
			}
			brandIcon = brandIcon.ContextMenu(brandMenu)
			titleCol := ui.Column(c).Gap(0).Shrink(0).ContextMenu(brandMenu).Children(func() {
				textT(c, "TileMCU").FontSize(14).Bold().TextColor(p.Text).SingleLine()
				textT(c, "拖拽一下 开发如此简单").FontSize(9.5).TextColor(p.Text3).SingleLine()
			})
			_ = titleCol
		}

		// 返回工程导览台 + 账号入口（顶部工具栏统一使用 32px 标准按钮）
		homeBtn := iconButton(c, "dashboard-line", "导览台", "返回工程导览台")
		if homeBtn.Clicked() {
			a.returnToHome()
		}
		addFixed(textButtonW("导览台", 12))
		acctTip := "登录 / 注册"
		if a.cloud.hasSession {
			acctTip = "用户中心（" + cloudUserDisplayName(a.cloud.user) + "）"
		}
		acctBtn := iconOnlyButton(c, "shield-keyhole-line", acctTip)
		if acctBtn.Clicked() && !a.dialogBusy {
			if a.cloud.hasSession {
				a.openUserCenter(cloudTabProfile)
			} else {
				a.openAuthDialog("login")
			}
		}
		addFixed(iconOnlyButtonW())

		nameW := float32(190)
		showName := winW >= 760
		if winW < 980 {
			nameW = 140
		}
		if showName {
			if a.uiMode == uiModePro {
				nameInput := ui.TextInput(c, &a.projectNameEdit).Width(nameW).FontSize(12).Label(T("工程名称"))
				nameInput.OnChange(func() {
					v := strings.TrimSpace(a.projectNameEdit)
					if v == "" {
						a.projectNameEdit = a.proj.Name
						return
					}
					if v != a.proj.Name {
						a.markEdit()
						a.proj.Name = v
						a.projectNameEdit = v
					}
				})
				addFixed(nameW)
			} else {
				// Simple mode: show the project name as a quiet text button instead
				// of an always-visible input field; click to rename.
				shownName := a.proj.Name
				if strings.TrimSpace(shownName) == "" {
					shownName = "未命名工程"
				}
				shownName = fitRunes(shownName, 16)
				nameBtn := ui.ButtonBase(c).Height(30).Padding(3, 8).Radius(7).
					Background(p.Surface).Border(1, p.Border).AlignItems(ui.Center).Gap(4).
					Cursor(ui.CursorPointer).Tooltip("工程名称（点击重命名）")
				if nameBtn.Hovered() {
					nameBtn = nameBtn.Background(p.Hover)
				}
				if nameBtn.Clicked() {
					a.openRenameDialog("project", a.proj.Name, a.proj.Name)
				}
				nameBtn.Children(func() {
					ui.Icon(c, remixIcon("edit-line")).FontSize(12).TextColor(p.Text3).Shrink(0)
					textT(c, shownName).FontSize(11.8).TextColor(p.Text2).SingleLine()
				})
				addFixed(approxTextW(shownName, 11.8) + 34)
			}
		}
		chipCount := CatalogChipCount()
		chipTip := "切换芯片"
		if chipCatalogLoaded.Load() {
			chipTip = fmt.Sprintf("切换芯片（共 %d 款）", chipCount)
		}
		chipLimit := 18
		if winW < 1040 {
			chipLimit = 12
		}
		chipLabel := "芯片 · " + fitRunes(a.proj.Chip, chipLimit) + "  ▾"
		if a.uiMode != uiModePro {
			chipLabel = fitRunes(a.proj.Chip, chipLimit) + "  ▾"
		}
		chipBtn := iconButton(c, "cpu-line", chipLabel, chipTip)
		if chipBtn.Clicked() && !a.dialogBusy {
			a.openChipPicker("header")
		}
		chipBtn = chipBtn.ContextMenu(func(m *ui.Menu) {
			if menuItem(m, "cpu-line", "打开芯片选择器…").Disabled(a.dialogBusy).Chosen() {
				a.openChipPicker("header")
			}
			if menuItem(m, "map-pin-line", "打开引脚图…").Chosen() {
				a.openPinout("")
			}
			if menuItem(m, "settings-3-line", "打开工程设置…").Chosen() {
				a.openSettingsDialog()
			}
			m.Separator()
			if menuItem(m, "clipboard-line", "复制芯片型号").Chosen() {
				a.copyTextValue("芯片型号", a.proj.Chip)
			}
		})
		if a.onboarding.active {
			if bx, by := chipBtn.LocalToWindow(0, 0); by > 0 {
				a.recordOnboardingTarget("chip-button", ui.Rect{X: bx, Y: by, W: approxTextWidth(chipLabel, 12) + 42, H: 34})
			}
		}
		addFixed(textButtonW(chipLabel, 12))

		ui.Box(c).Grow(1)
		fixedCount++ // flexible spacer
		actionsAvail := winW - 24 - fixedW - toolbarGap*float32(fixedCount-1)

		expTip := "导出 C 工程（Ctrl+E）"
		if isBrowserRuntime() {
			expTip = "下载工程 ZIP（Ctrl+E）"
		} else if strings.TrimSpace(a.proj.ExportDir) != "" {
			expTip = "导出到 " + a.proj.ExportDir + "（" + ExportTargetLabel(EffectiveExportTarget(a.proj)) + "）"
		}
		expMenu := func(m *ui.Menu) {
			if menuItem(m, "export-line", "一键更新导出（"+ExportTargetLabel(EffectiveExportTarget(a.proj))+"）").Disabled(a.dialogBusy).Chosen() {
				a.startExport()
			}
			if isBrowserRuntime() {
				if menuItem(m, "file-download-line", "下载源码压缩包（ZIP，可重新导入还原）").Disabled(a.dialogBusy).Chosen() {
					a.startExportSourceCode()
				}
			}
			if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
				a.openExportDialog()
			}
			if !isBrowserRuntime() {
				if menuItem(m, "archive-line", "打包 ZIP 工程包（到当前导出目录）").Disabled(a.dialogBusy).Chosen() {
					a.startExportZip()
				}
			}
			m.Separator()
			if menuItem(m, "folder-open-line", "打开上次导出目录").Disabled(a.currentExportDir() == "").Chosen() {
				a.openLastExportDirAction()
			}
			if menuItem(m, "folder-3-line", "复制上次导出目录").Disabled(a.currentExportDir() == "").Chosen() {
				a.copyTextValue("导出目录", a.currentExportDir())
			}
		}
		themeIcon, themeTip := "moon-line", "切换深色主题"
		if a.themeDark {
			themeIcon, themeTip = "sun-line", "切换浅色主题"
		}
		actions := []overflowAction{
			{
				id: "undo", width: iconOnlyButtonW(), icon: "arrow-go-back-line", label: "撤销",
				disabled: len(a.undo) == 0,
				render: func() {
					btn := iconOnlyButton(c, "arrow-go-back-line", "撤销（Ctrl+Z）")
					if len(a.undo) == 0 {
						btn = btn.Disabled(true)
					}
					if btn.Clicked() {
						a.undoAction()
					}
				},
				run: a.undoAction,
			},
			{
				id: "redo", width: iconOnlyButtonW(), icon: "arrow-go-forward-line", label: "重做",
				disabled: len(a.redo) == 0,
				render: func() {
					btn := iconOnlyButton(c, "arrow-go-forward-line", "重做（Ctrl+Shift+Z / Ctrl+Y）")
					if len(a.redo) == 0 {
						btn = btn.Disabled(true)
					}
					if btn.Clicked() {
						a.redoAction()
					}
				},
				run: a.redoAction,
			},
			{
				id: "open", width: textButtonW("打开", 12) + 2, icon: "folder-open-line", label: "打开工程",
				disabled: a.dialogBusy,
				render: func() {
					btn := primaryIconButton(c, "folder-open-line", "打开", "打开工程（.tilemcu，Ctrl+Shift+O）").Label(T("顶部打开工程"))
					if btn.Clicked() && !a.dialogBusy {
						a.startOpenProject()
					}
				},
				run: func() {
					if !a.dialogBusy {
						a.startOpenProject()
					}
				},
			},
			{
				id: "project", width: 68, icon: "folder-3-line", label: "工程",
				render:  func() { a.projectMenu(c) },
				submenu: a.projectMenuItems,
			},
			{
				id: "pinout", width: textButtonW("引脚", 12), icon: "map-pin-line", label: "引脚图",
				render: func() {
					btn := iconButton(c, "map-pin-line", "引脚", "引脚图")
					if btn.Clicked() {
						a.openPinout("")
					}
				},
				run: func() { a.openPinout("") },
			},
			{
				id: "review", width: textButtonW("审查", 12), icon: "shield-check-line", label: "硬件安全审查 / 换型 ECO",
				disabled: a.dialogBusy,
				render: func() {
					btn := iconButton(c, "shield-check-line", "审查", "AI 硬件安全审查 · 换型 ECO（可自动修复与复验）")
					if btn.Clicked() && !a.dialogBusy {
						a.openHardwareReview()
					}
				},
				run: func() { a.openHardwareReview() },
			},
			{
				id: "settings", width: textButtonW("设置", 12), icon: "settings-3-line", label: "工程设置",
				render: func() {
					btn := iconButton(c, "settings-3-line", "设置", "工程设置")
					if btn.Clicked() {
						a.openSettingsDialog()
					}
				},
				run: func() { a.openSettingsDialog() },
			},
			{
				id: "compile", width: textButtonW("编译", 12), icon: "terminal-box-line", label: "编译固件",
				disabled: a.dialogBusy,
				render: func() {
					btn := iconButton(c, "terminal-box-line", "编译", "编译固件（F7）")
					if btn.Clicked() && !a.dialogBusy {
						a.startCompile()
					}
					_ = btn.ContextMenu(func(m *ui.Menu) {
						if menuItem(m, "terminal-box-line", "编译固件（输出 .elf/.bin/.hex，F7）").Disabled(a.dialogBusy).Chosen() {
							a.startCompile()
						}
						if menuItem(m, "lightbulb-flash-line", "编译并烧录（成功后自动写入芯片，F8）").Disabled(a.dialogBusy).Chosen() {
							a.startCompileAndFlash()
						}
						if menuItem(m, "lightbulb-flash-line", "烧录固件（使用上次编译产物）…").Chosen() {
							a.openFlashDialog()
						}
						if menuItem(m, "folder-3-line", "打开固件输出目录").Chosen() {
							a.openCompileOutputDirAction()
						}
						if menuItem(m, "terminal-box-line", "串口监视器（查看日志 / 发送指令）…").Chosen() {
							a.openSerialDialog()
						}
						if menuItem(m, "settings-3-line", "打开工程设置（编译器 / 工具链）…").Chosen() {
							a.openSettingsDialog()
						}
						m.Separator()
						if menuItem(m, "clipboard-line", "复制目标芯片型号").Chosen() {
							a.copyTextValue("芯片型号", a.proj.Chip)
						}
					})
				},
				run: func() {
					if !a.dialogBusy {
						a.startCompile()
					}
				},
			},
			{
				id: "export", width: textButtonW("导出", 12), icon: "export-line", label: "导出工程",
				disabled: a.dialogBusy,
				render: func() {
					btn := iconButton(c, "export-line", "导出", expTip)
					if a.onboarding.active {
						if bx, by := btn.LocalToWindow(0, 0); by > 0 {
							a.recordOnboardingTarget("export-button", ui.Rect{X: bx, Y: by, W: approxTextWidth("导出", 12) + 42, H: 34})
						}
					}
					if btn.Clicked() && !a.dialogBusy {
						a.startExport()
					}
					_ = btn.ContextMenu(expMenu)
				},
				run: func() {
					if !a.dialogBusy {
						a.startExport()
					}
				},
			},
			{
				width: iconOnlyButtonW(), icon: "book-open-line", label: "上手指南", id: "guide",
				render: func() {
					btn := iconOnlyButton(c, "book-open-line", "上手指南")
					if btn.Clicked() {
						a.guideOpen = true
					}
				},
				run: func() { a.guideOpen = true },
			},
			{
				width: iconOnlyButtonW(), icon: themeIcon, label: themeTip, id: "theme",
				render: func() {
					btn := iconOnlyButton(c, themeIcon, themeTip)
					if btn.Clicked() {
						a.themeDark = !a.themeDark
					}
					_ = btn.ContextMenu(func(m *ui.Menu) {
						if menuItem(m, "palette-line", themeTip).Chosen() {
							a.themeDark = !a.themeDark
						}
						if menuItem(m, "settings-3-line", "打开工程设置…").Chosen() {
							a.openSettingsDialog()
						}
						m.Separator()
						if menuItem(m, "book-open-line", "打开上手指南").Chosen() {
							a.guideOpen = true
						}
					})
				},
				run: func() { a.themeDark = !a.themeDark },
			},
		}
		if a.uiMode != uiModePro {
			actions = append(actions,
				overflowAction{
					id: "simple_templates", icon: "file-add-line", label: "新建工程 / 模板…",
					disabled: a.dialogBusy,
					run:      func() { a.startTemplates() },
				},
				overflowAction{
					id: "simple_save", icon: "save-3-line", label: "保存工程",
					disabled: a.dialogBusy,
					run:      func() { a.startSaveProject(false) },
				},
				overflowAction{
					id: "simple_routines", icon: "function-line", label: "子程序画布",
					run: func() {
						a.leftTab = 1
						a.leftSidebarCollapsed = false
						a.mobilePane = "blocks"
					},
				},
				overflowAction{
					id: "simple_sources", icon: "file-code-line", label: "源码文件",
					run: func() {
						a.leftTab = 2
						a.leftSidebarCollapsed = false
						a.mobilePane = "blocks"
					},
				},
				overflowAction{
					id: "simple_info", icon: "table-line", label: "变量与引脚",
					run: func() {
						a.clearSelection()
						a.simpleInfoPanelOpen = true
						a.rightSidebarCollapsed = false
					},
				},
				overflowAction{
					id: "simple_mode_toggle", icon: "equalizer-line", label: "切换到专业模式",
					run: func() { a.setUIMode(uiModePro) },
				},
			)
			// Put the beginner actions first in 更多, with the classic toolbar
			// commands (撤销/工程/导出/设置…) after them.
			if n := 6; len(actions) > n {
				base := actions[:len(actions)-n]
				lead := actions[len(actions)-n:]
				actions = append(append([]overflowAction{}, lead...), base...)
			}
		}
		visible, overflow := splitOverflowActionsWithPrefs(actionsAvail, actions, a.effectiveToolbarPrefs())
		renderOverflowActionLists(c, visible, overflow)
	})
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
}

// routineInfoBar renders a slim strip above the canvas with the current
// routine signature and optional source location.
func (a *App) routineInfoBar(c *ui.Context, p palette) {
	r := a.currentRoutine()
	if r == nil {
		return
	}
	winW, _ := c.Size()
	mobile := isMobileLayoutWidth(winW)
	sig := strings.TrimSpace(r.Signature)
	if sig == "" && r.ID == a.proj.MainRoutine {
		sig = "int main(void)"
	}
	if sig == "" {
		sig = r.Name + "()"
	}
	if mobile {
		ui.Row(c).FillWidth().Height(24).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).Background(p.Surface2).Children(func() {
			kind := "子程序"
			if r.ID == a.proj.MainRoutine {
				kind = "主程序"
			}
			ui.Icon(c, remixIcon("code-s-line")).FontSize(11.5).TextColor(p.Accent).Shrink(0)
			sigShort := fitRunes(sig, 30)
			if r.SourceRef != "" && winW >= 360 {
				sigShort += " · " + fitRunes(r.SourceRef, 14)
			}
			textT(c, kind+":"+sigShort).Font(monoFont).FontSize(10.2).TextColor(p.Text2).Grow(1).SingleLine().
				Tooltip("原始函数签名：" + sig)
		})
		return
	}
	ui.Row(c).FillWidth().Height(26).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.Surface2).Children(func() {
		kind := "子程序"
		if r.ID == a.proj.MainRoutine {
			kind = "主程序"
		}
		ui.Icon(c, remixIcon("code-s-line")).FontSize(12).TextColor(p.Accent).Shrink(0)
		textT(c, kind+"签名："+fitRunes(sig, 64)).Font(monoFont).FontSize(10.6).TextColor(p.Text2).Shrink(0).SingleLine().
			Tooltip("原始函数签名：" + sig)
		if r.SourceRef != "" {
			textT(c, "· 来源 "+fitRunes(r.SourceRef, 46)).Font(monoFont).FontSize(10.5).TextColor(p.Text3).Shrink(0).SingleLine().
				Tooltip("源码位置：" + r.SourceRef)
		}
		ui.Box(c).Grow(1)
	})
}

// ---- Left sidebar ----

func (a *App) leftSidebar(c *ui.Context, p palette) {
	a.leftSidebarWith(c, p, a.effectiveLeftSidebarWidth(), false)
}

func (a *App) leftSidebarMobile(c *ui.Context, p palette) {
	a.leftSidebarWith(c, p, 0, true)
}

func (a *App) leftSidebarWith(c *ui.Context, p palette, width float32, mobile bool) {
	srcCount := len(a.sourcePathsForUI())
	col := ui.Column(c).FillHeight().Background(p.Surface).Padding(10).Gap(8)
	if mobile {
		col = col.Grow(1).FillWidth()
	} else {
		col = col.Key("left-sidebar-pane").Width(width).Shrink(0).Transition(sidebarTransition(true))
	}
	col.Children(func() {
		hideDesktopTabs := !mobile && a.isSimpleMode()
		if hideDesktopTabs {
			// Simple desktop starts with just the block palette; 子程序 / 源码 are
			// one click away under 更多 and show a small back row when opened.
			if a.leftTab != 0 {
				title := "子程序"
				if a.leftTab == 2 {
					title = "源码"
				}
				ui.Row(c).FillWidth().Shrink(0).Height(30).Gap(6).AlignItems(ui.Center).Children(func() {
					back := iconButtonSmall(c, "arrow-left-line", "返回积木", "回到常用积木面板")
					if back.Clicked() {
						a.leftTab = 0
						a.paletteExpanded = ""
					}
					textT(c, title).FontSize(12).Bold().TextColor(p.Text2).Grow(1).SingleLine()
				})
			}
		} else {
			ui.Row(c).FillWidth().Shrink(0).Gap(2).Padding(2).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
				subTabLabel := fmt.Sprintf("子程序 %d", len(a.proj.Routines))
				srcTabLabel := fmt.Sprintf("源码 %d", srcCount)
				if a.uiMode != uiModePro {
					subTabLabel, srcTabLabel = "子程序", "源码"
				}
				tabs := []struct {
					idx         int
					icon, label string
				}{
					{0, "dashboard-line", "积木"},
					{1, "function-line", subTabLabel},
					{2, "file-code-line", srcTabLabel},
				}
				tabH := float32(28)
				if mobile {
					tabH = 34
				}
				for _, tb := range tabs {
					tb := tb
					active := a.leftTab == tb.idx
					btn := ui.ButtonBase(c).Grow(1).Height(tabH).Padding(3, 4).Gap(4).Radius(7).AlignItems(ui.Center).Justify(ui.Center).
						Background(p.Surface2).Cursor(ui.CursorPointer)
					if active {
						activeBg := p.Surface
						if a.themeDark {
							activeBg = p.Surface3
						}
						btn = btn.Background(activeBg).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.20))
					} else {
						hoverBg(btn, p.Hover, 7)
					}
					if btn.Clicked() {
						a.leftTab = tb.idx
					}
					btn = colorsOnly(btn)
					btn.Children(func() {
						col := p.Text2
						if active {
							col = p.Accent
						}
						ui.Icon(c, remixIcon(tb.icon)).FontSize(13).Shrink(0).TextColor(col)
						textT(c, tb.label).FontSize(10.6).TextColor(col).SingleLine()
					})
					btn = pressState(btn, btn.Pressed(), 0.03)
					btn = btn.ContextMenu(func(m *ui.Menu) {
						tabLabel := []string{"积木库", "子程序与函数画布", "源码文件"}[tb.idx]
						if menuItem(m, "layout-grid-line", "切换到「"+tabLabel+"」").Chosen() {
							a.leftTab = tb.idx
						}
						m.Separator()
						switch tb.idx {
						case 0:
							if menuItem(m, "close-circle-line", "清空积木搜索").Disabled(a.paletteSearch == "" && a.paletteSearchDraft == "").Chosen() {
								a.clearPaletteSearch()
							}
							if menuItem(m, "arrow-up-s-line", "折叠已展开的型号分组").Disabled(a.paletteExpanded == "").Chosen() {
								a.paletteExpanded = ""
							}
						case 1:
							if menuItem(m, "add-line", "新建子程序画布").Chosen() {
								a.addRoutineAction()
							}
						case 2:
							if menuItem(m, "folder-open-line", "添加源码文件…").Disabled(a.dialogBusy).Chosen() {
								a.startAddSourceFiles()
							}
							if menuItem(m, "file-add-line", "新建 .c 文件").Chosen() {
								a.createNewSourceFile()
							}
						}
						m.Separator()
						if menuItem(m, "book-open-line", "打开上手指南").Chosen() {
							a.guideOpen = true
						}
					})
					_ = btn
				}
			})
		}
		motionPane(c, fmt.Sprintf("left-pane-%d", a.leftTab), func() {
			switch a.leftTab {
			case 0:
				a.paletteTab(c, p)
			case 1:
				a.routinesTab(c, p)
			default:
				a.sourcesTab(c, p)
			}
		})
	})
}

// applyPaletteSearch commits the draft query. Typing alone never triggers the
// expensive palette search; only the Search button or Enter calls this.
func (a *App) applyPaletteSearch() {
	a.paletteSearch = strings.TrimSpace(a.paletteSearchDraft)
	a.paletteSearchDraft = a.paletteSearch
}

func (a *App) clearPaletteSearch() {
	a.paletteSearch = ""
	a.paletteSearchDraft = ""
}

func (a *App) paletteTab(c *ui.Context, p palette) {
	searchRow := ui.Row(c).FillWidth().Height(32).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).Radius(8).Children(func() {
		if a.uiMode == uiModePro {
			snippetBtn := iconOnlyButton(c, "stack-line", "代码片段库（保存 / 插入常用积木组合）")
			if snippetBtn.Clicked() {
				a.openSnippetLibrary()
			}
		}
		searchHint := "输入关键词，点搜索或回车（支持拼音 / 首字母）"
		if a.uiMode != uiModePro {
			searchHint = "搜索积木（拼音 / 首字母）"
		}
		inp := ui.TextInput(c, &a.paletteSearchDraft).Grow(1).FontSize(12).Label(T("搜索积木")).Placeholder(T(searchHint))
		inp.OnSubmit(func() { a.applyPaletteSearch() })
		if a.paletteSearchDraft != "" || a.paletteSearch != "" {
			clear := iconOnlyButton(c, "close-circle-line", "清除搜索并恢复完整积木库")
			if clear.Clicked() {
				a.clearPaletteSearch()
			}
		}
		search := iconOnlyButton(c, "search-line", "搜索积木（Enter）")
		if search.Clicked() {
			a.applyPaletteSearch()
		}
	})
	if a.onboarding.active {
		if bx, by := searchRow.LocalToWindow(0, 0); by > 0 {
			w := float32(a.effectiveLeftSidebarWidth()) - 20
			if w < 160 {
				w = 260
			}
			a.recordOnboardingTarget("palette-search", ui.Rect{X: bx, Y: by, W: w, H: 34})
		}
	}
	query := strings.ToLower(strings.TrimSpace(a.paletteSearch))
	a.renderPaletteList(c, p, query)
}

func totalModelBlockModels() int {
	seen := map[string]bool{}
	for _, m := range ListModules() {
		seen[m.Name] = true
	}
	return len(seen)
}

func countModulesInCategory(cat string) int {
	n := 0
	for _, m := range ListModules() {
		if m.Category == cat {
			n++
		}
	}
	return n
}

func totalModuleSeriesModels() int {
	n := 0
	for _, cat := range []string{"lora", "g24", "rf433", "uwb"} {
		n += len(ModuleSeriesNames(cat))
	}
	return n
}

func sectionLabel(c *ui.Context, p palette, iconName, title, badge string) {
	ui.Row(c).FillWidth().Padding(6, 6, 4, 2).Gap(5).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon(iconName)).FontSize(13).TextColor(p.Text3).Shrink(0)
		textT(c, title).FontSize(11).Bold().TextColor(p.Text3).SingleLine()
		if badge != "" {
			textT(c, badge).FontSize(9.5).TextColor(p.Text4).Padding(1, 5).Radius(6).Background(p.Surface2).SingleLine()
		}
	})
}

func (a *App) paletteItem(c *ui.Context, p palette, kind, presetModule, label, sub, category string) {
	a.paletteItemSized(c, p, kind, presetModule, label, sub, category, false, "")
}

// paletteCompactItem is the calm simple-mode row: just icon + block name, no
// description paragraph, so a first-time user sees a short scannable list.
func (a *App) paletteCompactItem(c *ui.Context, p palette, kind, presetModule, label, sub, category string) {
	a.paletteItemSized(c, p, kind, presetModule, label, sub, category, true, "")
}

func (a *App) paletteItemSized(c *ui.Context, p palette, kind, presetModule, label, sub, category string, compact bool, highlightQuery string) {
	kindL, modL, labelL, catL := kind, presetModule, label, category
	accent := paletteAccent(kind, presetModule, category, p)
	item := ui.ButtonBase(c).FillWidth().Shrink(0).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Tooltip(paletteItemTooltip(label))
	if compact {
		item = item.Height(34).Padding(4, 8).Gap(8).Radius(7)
		hoverBg(item, p.Hover, 7)
	} else {
		item = item.Height(44).Padding(6, 8).Gap(8).Radius(8)
		hoverBg(item, p.Hover, 8)
	}
	// Capture the palette row origin while the element is alive this pass; input
	// callbacks run after the build and must not touch expired Elements.
	bx, by := item.LocalToWindow(0, 0)
	if a.onboarding.active && kindL == "gpio.toggle" && by > 0 {
		rowH := float32(44)
		if compact {
			rowH = 34
		}
		w := float32(a.effectiveLeftSidebarWidth()) - 24
		if w < 160 {
			w = 260
		}
		a.recordOnboardingTarget("palette-toggle", ui.Rect{X: bx, Y: by, W: w, H: rowH})
	}
	item = item.HandleInput(func(ev ui.InputEvent) bool {
		return a.paletteInput(bx, by, kindL, modL, labelL, catL, ev)
	})
	iconName := paletteIconName(kind, presetModule, category)
	item.Children(func() {
		boxSize, iconSize := float32(30), float32(16)
		if compact {
			boxSize, iconSize = 22, 14
		}
		ui.Box(c).Width(boxSize).Height(boxSize).Radius(7).Background(accent.Alpha(0.14)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon(iconName)).FontSize(iconSize).TextColor(accent)
		})
		if compact {
			searchHighlightElement(c, p, labelL, highlightQuery, 12.2, p.Text, false).Grow(1).SingleLine()
		} else {
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				searchHighlightElement(c, p, labelL, highlightQuery, 12.5, p.Text, false).SingleLine()
				subText := fitRunes(sub, 34)
				searchHighlightElement(c, p, subText, highlightQuery, 10.2, p.Text3, false).SingleLine()
			})
		}
		if a.isPaletteFavorite(kindL, modL) {
			ui.Icon(c, remixIcon("star-line")).FontSize(13).TextColor(p.Warn).Shrink(0)
		}
		ui.Icon(c, remixIcon("add-line")).FontSize(14).TextColor(p.Text4).Shrink(0)
	})
	item = item.ContextMenu(func(m *ui.Menu) {
		a.paletteItemMenu(m, kindL, modL, labelL, sub, catL)
	})
}

func (a *App) paletteModuleItem(c *ui.Context, p palette, m ModuleSpec) {
	sub := fmt.Sprintf("%s · %s · 芯片 %s · 频段 %s", m.CategoryName, m.Interface, moduleChipForDisplay(nil, &m), moduleFreqForDisplay(nil, &m))
	// Reuse paletteItem with preset module and per-module color category name.
	a.paletteItem(c, p, "module.init", m.Name, m.Name+" 模块组件", sub, "module:"+m.Category)
}

func (a *App) paletteComponentItem(c *ui.Context, p palette, cs ComponentSpec) {
	modelList := strings.Split(cs.Models, " / ")
	sub := fmt.Sprintf("%s · 全部 %d 款：%s", cs.Interface, len(modelList), cs.Models)
	a.paletteItem(c, p, "component.init", cs.ID, cs.Name, sub, "component:"+cs.Group)
}

// paletteExpandHeader renders an expandable model/family row. Click folds or
// unfolds the model-specific blocks beneath it; only one group stays open so
// long multi-vendor lists remain manageable.
func (a *App) paletteExpandHeader(c *ui.Context, p palette, key, iconName, title, sub, accentKey, badgeText string, extraMenu func(m *ui.Menu)) bool {
	return a.paletteExpandHeaderQuery(c, p, key, iconName, title, sub, accentKey, badgeText, extraMenu, "")
}

func (a *App) paletteExpandHeaderQuery(c *ui.Context, p palette, key, iconName, title, sub, accentKey, badgeText string, extraMenu func(m *ui.Menu), highlightQuery string) bool {
	expanded := a.paletteExpanded == key
	accent := categoryColor(accentKey, p)
	row := ui.ButtonBase(c).FillWidth().Height(48).Shrink(0).Padding(6, 8).Gap(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).Border(1, p.Border).Background(p.Surface2)
	if expanded {
		row = row.Border(1, p.Accent).Background(p.AccentSoft)
	} else {
		hoverBg(row, p.Hover, 8)
	}
	if row.Clicked() {
		if expanded {
			a.paletteExpanded = ""
		} else {
			a.paletteExpanded = key
		}
	}
	row = colorsOnly(row)
	row.Children(func() {
		ui.Box(c).Width(30).Height(30).Radius(8).Background(accent.Alpha(0.14)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon(iconName)).FontSize(16).TextColor(accent)
		})
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
				searchHighlightElement(c, p, fitRunes(title, 22), highlightQuery, 12.5, p.Text, true).SingleLine()
				if badgeText != "" {
					textT(c, badgeText).FontSize(9.5).TextColor(p.Text3).Padding(1, 5).Radius(6).Background(p.Surface).SingleLine()
				}
			})
			searchHighlightElement(c, p, fitRunes(sub, 36), highlightQuery, 10.2, p.Text3, false).SingleLine()
		})
		chev := ui.Icon(c, remixIcon("arrow-down-s-line")).FontSize(16).TextColor(p.Text3).Shrink(0)
		pose := ui.Pose{}
		if expanded {
			pose.Rotate = 180
		}
		chev.AnimatePose(pose, chevronSpring)
	})
	row = pressState(row, row.Pressed(), 0.02)
	if extraMenu != nil {
		row = row.ContextMenu(extraMenu)
	}
	return expanded
}

// expandedBody animates a freshly unfolded model/family block list in as one
// group instead of popping rows into the palette.
func expandedBody(c *ui.Context, key string, build func()) {
	ui.Column(c).Key(key).FillWidth().Gap(4).Transition(ui.ElementTransition{
		Duration:     motionBase,
		Ease:         ui.EaseOut,
		Colors:       true,
		ExitDuration: -1,
		Enter:        &ui.Motion{Y: -4},
	}).Children(build)
}

// paletteModelGroup renders one wireless module model; expanding it shows the
// model's own init / config / send / receive / callback blocks.
func (a *App) paletteModelGroup(c *ui.Context, p palette, m ModuleSpec) {
	key := "mod:" + m.Name
	expandedNow := a.paletteExpanded == key
	var defs []*BlockDef
	if expandedNow {
		defs = ModelBlocksForModule(m.Name)
	}
	sub := fmt.Sprintf("%s · %s", m.Vendor, m.Interface)
	badge := m.Interface
	if expandedNow {
		sub = fmt.Sprintf("%s · %s", m.Vendor, m.Interface)
		badge = fmt.Sprintf("%d", len(defs))
	}
	menu := func(menu *ui.Menu) {
		toggleLabel := "展开 " + m.Name + " 的全部专属积木"
		toggleIcon := "arrow-down-s-line"
		if a.paletteExpanded == key {
			toggleLabel = "收起 " + m.Name + " 的专属积木"
			toggleIcon = "arrow-up-s-line"
		}
		if menuItem(menu, toggleIcon, toggleLabel).Chosen() {
			if a.paletteExpanded == key {
				a.paletteExpanded = ""
			} else {
				a.paletteExpanded = key
			}
		}
		initType := ""
		for _, d := range defs {
			if d.OpType == "module.init" {
				initType = d.Type
				break
			}
		}
		if menuItem(menu, "add-line", "添加「"+m.Name+" 初始化」到画布中心").Disabled(initType == "").Chosen() {
			a.addPaletteBlock(initType, "", m.Name+" 初始化", "module:"+m.Category, 0, 0, true)
		}
		menu.Separator()
		if menuItem(menu, "clipboard-line", "复制型号名称").Chosen() {
			a.copyTextValue("型号名称", m.Name)
		}
		if menuItem(menu, "cpu-line", "复制厂商 / 芯片 / 接口信息").Chosen() {
			a.copyTextValue("型号信息", fmt.Sprintf("%s · %s · %s · %s", m.Name, m.Vendor, moduleChipForDisplay(nil, &m), m.Interface))
		}
		if menuItem(menu, "information-line", "查看型号说明").Chosen() {
			a.status = m.Name + " · " + m.Summary
			a.toast(fitRunes(m.Name+"："+m.Summary, 96))
		}
		if menuItem(menu, "radar-line", "只显示该系列模组").Chosen() {
			a.paletteSearchDraft = m.Name
			a.applyPaletteSearch()
		}
	}
	expanded := a.paletteExpandHeader(c, p, key, moduleIconName(m.Category), m.Name, sub, "module:"+m.Category, badge, menu)
	if !expanded {
		return
	}
	expandedBody(c, key+":body", func() {
		for _, def := range defs {
			desc := def.Description
			if def.OpType == "module.init" {
				desc = "接在程序开头"
			}
			a.paletteItem(c, p, def.Type, "", def.Name, desc, "module:"+m.Category)
		}
	})
}

// paletteComponentFamily renders one component family; expanding it lists the
// generic entry plus every concrete model's own blocks.
func (a *App) paletteComponentFamily(c *ui.Context, p palette, cs ComponentSpec) {
	key := "fam:" + cs.ID
	expandedNow := a.paletteExpanded == key
	var defs []*BlockDef
	if expandedNow {
		defs = ModelBlocksForFamily(cs.ID)
	}
	modelList := strings.Split(cs.Models, " / ")
	sub := cs.Models
	if cs.Group == BoardComponentGroup {
		sub = "直焊上板 · " + sub
	}
	if expandedNow {
		sub = fmt.Sprintf("%s · %d 块", sub, len(defs))
	}
	menu := func(menu *ui.Menu) {
		toggleLabel := "展开 " + cs.Name + " 的全部型号积木"
		toggleIcon := "arrow-down-s-line"
		if a.paletteExpanded == key {
			toggleLabel = "收起 " + cs.Name + " 的型号积木"
			toggleIcon = "arrow-up-s-line"
		}
		if menuItem(menu, toggleIcon, toggleLabel).Chosen() {
			if a.paletteExpanded == key {
				a.paletteExpanded = ""
			} else {
				a.paletteExpanded = key
			}
		}
		if menuItem(menu, "add-line", "添加「通用 · "+cs.Name+" 初始化」到画布中心").Chosen() {
			a.addPaletteBlock("component.init", cs.ID, "通用 · "+cs.Name+" 初始化", "component:"+cs.Group, 0, 0, true)
		}
		menu.Separator()
		if menuItem(menu, "clipboard-line", "复制全部型号清单").Chosen() {
			a.copyTextValue("型号清单", cs.Models)
		}
		if menuItem(menu, "file-copy-line", "复制元器件族名称").Chosen() {
			a.copyTextValue("元器件族名称", cs.Name)
		}
		if menuItem(menu, "information-line", "查看族说明").Chosen() {
			detail := cs.Summary
			if cs.MountNote != "" {
				detail += "；直焊装配：" + cs.MountNote
			}
			a.status = cs.Name + " · " + detail
			a.toast(fitRunes(cs.Name+"："+detail, 120))
		}
	}
	expanded := a.paletteExpandHeader(c, p, key, componentIconName(cs), cs.Name, sub, "family:"+cs.ID, fmt.Sprintf("%d 款", len(modelList)), menu)
	if !expanded {
		return
	}
	expandedBody(c, key+":body", func() {
		if cs.MountNote != "" {
			textT(c, "直焊装配："+cs.MountNote).FontSize(10).TextColor(p.Text3).Wrap().Padding(4, 6)
		}
		a.paletteItem(c, p, "component.init", cs.ID, "通用 · "+cs.Name+" 初始化", fmt.Sprintf("通用入口 · %d 款兼容型号", len(modelList)), "component:"+cs.Group)
		for _, def := range defs {
			desc := def.ModelName + " · " + def.Description
			a.paletteItem(c, p, def.Type, "", def.Name, desc, "component:"+cs.Group)
		}
	})
}

func (a *App) routinesTab(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("node-tree")).FontSize(14).TextColor(p.Text3).Shrink(0)
		textT(c, "主程序与子程序").FontSize(11).TextColor(p.Text3).Grow(1).SingleLine()
		newBtn := iconButtonCompact(c, "add-line", "新建子程序", "创建一个新的子程序画布，可在主画布用「调用子程序」调用")
		if newBtn.Clicked() {
			a.addRoutineAction()
		}
	})
	// Source files referenced by routines for per-file paging.
	visible, files := a.routineSidebarRoutines()
	if len(files) > 0 {
		opts := append([]string{routineAllFilesLabel}, files...)
		ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Select(c, &a.routineFileFilter, opts).Grow(1).FontSize(11).Label(T("按源码文件分页"))
		})
	}
	if len(files) > 0 {
		textT(c, fmt.Sprintf("当前文件 %d / %d 个子程序画布", len(visible), len(a.proj.Routines))).FontSize(10.5).TextColor(p.Text3).Shrink(0).SingleLine()
	}
	ui.Box(c).Grow(1).FillWidth().Children(func() {
		if a.routineRevealID != "" {
			for i, r := range visible {
				if r.ID == a.routineRevealID {
					a.routineListState.ScrollTo(i, ui.Center)
					break
				}
			}
			a.routineRevealID = ""
		}
		a.routineListState.Key = func(i int) any {
			if i < len(visible) {
				return visible[i].ID
			}
			return "imported-banner"
		}
		a.routineListState.Label = func(i int) string {
			if i < len(visible) {
				return visible[i].Name
			}
			return "已导入工程"
		}
		totalRows := len(visible)
		if a.proj.ImportedFrom != "" {
			totalRows++
		}
		ui.List(c.Key("routines-list"), &a.routineListState, totalRows, func(i int) {
			if i >= len(visible) {
				ui.Column(c).FillWidth().Padding(8, 10).Gap(4).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
					textT(c, "已导入工程").FontSize(11).Bold().TextColor(p.Text2).SingleLine()
				})
				return
			}
			routine := visible[i]
			selected := routine.ID == a.curRoutineID
			canMoveUp := i > 0 && visible[i-1].Pinned == routine.Pinned
			canMoveDown := i+1 < len(visible) && visible[i+1].Pinned == routine.Pinned
			row := ui.Row(c).FillWidth().Shrink(0).Gap(4).AlignItems(ui.Center).Children(func() {
				a.routinePinButton(c, p, routine)
				main := ui.ButtonBase(c).Grow(1).Padding(8, 9).Gap(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if selected {
					main = main.Background(p.AccentSoft)
				} else {
					hoverBg(main, p.Hover, 8)
				}
				if main.Clicked() {
					a.selectRoutine(routine.ID)
					if routine.Imported {
						a.status = "导入函数画布：" + routine.Name + "（源码 " + routine.SourceRef + "）"
					}
				}
				main.Children(func() {
					col := p.Accent
					routineIcon := "function-line"
					if routine.ID == a.proj.MainRoutine {
						col = p.Success
						routineIcon = "play-circle-line"
					} else if routine.Imported {
						col = p.Warn
						routineIcon = "file-code-line"
					}
					ui.Box(c).Width(28).Height(28).Radius(7).Background(col.Alpha(0.14)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
						ui.Icon(c, remixIcon(routineIcon)).FontSize(15).TextColor(col)
					})
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							textT(c, fitRunes(routine.Name, 18)).FontSize(12.5).TextColor(p.Text).SingleLine()
							if routine.ID == a.proj.MainRoutine {
								badge(c, p, "主程序", p.Success, p.SuccessSoft)
							}
							if routine.Imported {
								badge(c, p, "导入", p.Warn, p.WarnSoft)
							}
						})
						meta := fmt.Sprintf("%d 个块 · %d 条连线", len(routine.Blocks), len(routine.Edges))
						if routine.SourceRef != "" {
							meta = routine.SourceRef + " · " + meta
						}
						textT(c, meta).FontSize(10).TextColor(p.Text3).SingleLine()
					})
				})
				if routine.ID != a.proj.MainRoutine {
					del := iconButtonSmall(c, "delete-bin-line", "", "删除子程序画布")
					if del.Clicked() {
						a.deleteRoutineAction(routine.ID)
					}
				}
			})
			row = row.ContextMenu(func(m *ui.Menu) {
				if menuItem(m, "layout-grid-line", "打开此画布").Chosen() {
					a.selectRoutine(routine.ID)
					a.centerTab = 0
					if routine.Imported {
						a.status = "导入函数画布：" + routine.Name + "（源码 " + routine.SourceRef + "）"
					}
				}
				if menuItem(m, "edit-line", "重命名画布…").Chosen() {
					a.openRenameDialog("routine", routine.ID, routine.Name)
				}
				if menuItem(m, "file-copy-line", "复制为新子程序").Chosen() {
					a.duplicateRoutineAction(routine.ID)
				}
				if menuItem(m, "clipboard-line", "复制子程序名称").Chosen() {
					a.copyTextValue("子程序名称", routine.Name)
				}
				if routine.SourceRef != "" {
					if menuItem(m, "file-code-line", "查看原函数源码").Chosen() {
						a.openRoutineSource(routine)
					}
				}
				m.Separator()
				if routine.Pinned {
					if menuItem(m, "star-fill", "取消置顶").Chosen() {
						a.setRoutinePinned(routine.ID, false)
					}
				} else {
					if menuItem(m, "star-line", "置顶").Chosen() {
						a.setRoutinePinned(routine.ID, true)
					}
				}
				if menuItem(m, "arrow-up-s-line", "上移一位").Disabled(!canMoveUp).Chosen() {
					a.moveRoutineAction(routine.ID, -1)
				}
				if menuItem(m, "arrow-down-s-line", "下移一位").Disabled(!canMoveDown).Chosen() {
					a.moveRoutineAction(routine.ID, 1)
				}
				m.Separator()
				if menuItem(m, "delete-bin-line", "删除子程序画布").Danger().Disabled(routine.ID == a.proj.MainRoutine).Chosen() {
					a.deleteRoutineAction(routine.ID)
				}
			})
			_ = row
		}).Fill().TrackScroll(&a.routineScroll).Gap(5).Padding(0, 2, 52, 2)
		a.routineLocateButton(c, p)
	})
}

func badge(c *ui.Context, p palette, text string, fg, bg ui.Color) {
	textT(c, text).FontSize(9.5).TextColor(fg).Background(bg).Padding(1, 5).Radius(5).SingleLine()
}

func (a *App) sourcesTab(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Shrink(0).Gap(6).Children(func() {
		addBtn := iconButtonCompact(c, "folder-open-line", "添加文件", "添加 .c / .h 源码").Grow(1)
		if addBtn.Clicked() && !a.dialogBusy {
			a.startAddSourceFiles()
		}
		newBtn := iconButtonCompact(c, "file-add-line", "新建 .c", "新建 .c 文件").Grow(1)
		if newBtn.Clicked() {
			a.createNewSourceFile()
		}
		exportBtn := iconButtonCompact(c, "file-download-line", "备份", "将源码文件打包备份为 ZIP").Grow(1)
		if exportBtn.Clicked() && !a.dialogBusy {
			a.startExportUserSourcesZip()
		}
	})
	paths := a.sourcePathsForUI()
	if len(paths) == 0 {
		ui.Column(c).Grow(1).FillWidth().Padding(10, 12).Gap(8).Children(func() {
			textT(c, "还没有源码文件").FontSize(12.5).Bold().TextColor(p.Text2)
		})
		return
	}
	if a.treeCollapsed == nil {
		a.treeCollapsed = map[string]bool{}
	}
	textT(c, fmt.Sprintf("%d 个源码文件", len(paths))).FontSize(10.8).TextColor(p.Text3).Wrap()
	if a.sourceTreeCacheRows == nil || a.sourceTreeCacheProj != a.proj || a.sourceTreeCacheRev != a.projectRev || a.sourceTreeCacheCollapse != a.treeCollapseRev {
		tree := buildFileTree(paths, nil)
		rows := make([]fileTreeRow, 0, len(paths))
		flattenFileTree(tree, a.treeCollapsed, "src:", 0, &rows)
		a.sourceTreeCacheProj = a.proj
		a.sourceTreeCacheRev = a.projectRev
		a.sourceTreeCacheCollapse = a.treeCollapseRev
		a.sourceTreeCacheRows = rows
	}
	rows := a.sourceTreeCacheRows
	a.sourceTreeListState.Key = func(i int) any { return rows[i].Node.Path }
	a.sourceTreeListState.Label = func(i int) string { return rows[i].Node.Name }
	ui.List(c.Key("sources-list"), &a.sourceTreeListState, len(rows), func(i int) {
		row := rows[i]
		n := row.Node
		pp := n.Path
		indent := float32(row.Depth * 14)
		if n.IsDir {
			key := "src:" + pp
			collapsed := a.treeCollapsed[key]
			btn := ui.ButtonBase(c).FillWidth().Height(28).Shrink(0).Padding(3, 6).Radius(5).Cursor(ui.CursorPointer).Tooltip(pp)
			hoverBg(btn, p.Hover, 5)
			if btn.Clicked() {
				a.treeCollapsed[key] = !collapsed
				a.treeCollapseRev++
			}
			btn.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					if indent > 0 {
						ui.Box(c).Width(indent).Shrink(0)
					}
					chev := "arrow-down-s-line"
					if collapsed {
						chev = "arrow-right-s-line"
					}
					ui.Icon(c, remixIcon(chev)).FontSize(13).TextColor(p.Text3).Shrink(0)
					folderIcon := "folder-open-line"
					if collapsed {
						folderIcon = "folder-3-line"
					}
					ui.Icon(c, remixIcon(folderIcon)).FontSize(14).TextColor(p.Accent).Shrink(0)
					textT(c, n.Name).FontSize(11.3).Bold().TextColor(p.Text2).SingleLine().Grow(1)
					badge(c, p, fmt.Sprintf("%d", n.Count), p.Text3, p.Surface2)
				})
			})
			btn.ContextMenu(func(m *ui.Menu) {
				label := "折叠文件夹"
				if collapsed {
					label = "展开文件夹"
				}
				if menuItem(m, "folder-3-line", label).Chosen() {
					a.treeCollapsed[key] = !collapsed
					a.treeCollapseRev++
				}
				if menuItem(m, "clipboard-line", "复制文件夹路径").Chosen() {
					a.copyTextValue("源码文件夹路径", pp)
				}
			})
			return
		}
		_, isExtra := a.proj.ExtraSources[pp]
		_, isText := a.proj.ImportedFiles[pp]
		_, isBin := a.proj.ImportedBin[pp]
		tag := "原工程"
		tagCol := p.Text3
		if isExtra {
			tag = "新增"
			tagCol = p.Accent
		} else if isBin {
			tag = "二进制"
			tagCol = p.Warn
		} else if !isText {
			tag = "文件"
		}
		btn := ui.ButtonBase(c).FillWidth().Height(32).Shrink(0).Padding(4, 6).Radius(6).Cursor(ui.CursorPointer).Tooltip(pp)
		hoverBg(btn, p.Hover, 6)
		if btn.Clicked() {
			a.openSourceFile(pp)
		}
		btn.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				if indent > 0 {
					ui.Box(c).Width(indent).Shrink(0)
				}
				ui.Icon(c, remixIcon(fileIconForName(n.Name))).FontSize(14).TextColor(tagCol).Shrink(0)
				textT(c, n.Name).FontSize(11.3).TextColor(p.Text2).SingleLine().Grow(1)
				textT(c, tag).FontSize(9.2).TextColor(tagCol).Shrink(0)
			})
		})
		btn = btn.ContextMenu(func(m *ui.Menu) {
			if menuItem(m, "edit-line", "打开 / 编辑此源码").Chosen() {
				a.openSourceFile(pp)
			}
			if isExtra {
				if menuItem(m, "edit-line", "重命名新增文件…").Chosen() {
					a.openRenameDialog("source", pp, strings.TrimPrefix(pp, "extra/"))
				}
			}
			m.Separator()
			if menuItem(m, "clipboard-line", "复制相对路径").Chosen() {
				a.copyTextValue("源码相对路径", pp)
			}
			if menuItem(m, "file-copy-line", "复制文件名").Chosen() {
				a.copyTextValue("源码文件名", filepath.Base(pp))
			}
			content := a.sourceContentForCopy(pp)
			if menuItem(m, "braces-line", "复制文件内容").Disabled(content == "").Chosen() {
				a.copyTextValue("文件内容", content)
			}
			m.Separator()
			if menuItem(m, "delete-bin-line", "从工程移除引用（不删除磁盘文件，可撤销）").Danger().Chosen() {
				a.removeSourceReferenceAction(pp)
			}
		})
	}).Grow(1).FillWidth().Gap(2).Padding(0, 4, 10, 4)
}

// ---- Center area ----

func (a *App) centerArea(c *ui.Context, p palette) {
	if a.canvasOccludedByHeavyDialog() {
		// Full-window pickers/browsers hide the editor behind their dim
		// backdrop; skip rebuilding and painting the code/canvas body while
		// they are open so scrolling 10k chips or 800 templates stays smooth.
		ui.Box(c).Grow(1).FillHeight().Background(p.Bg)
		return
	}
	ui.Column(c).Grow(1).FillHeight().Background(p.Bg).Children(func() {
		a.centerToolbar(c, p)
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
		if !a.isSimpleMode() {
			ui.Row(c).FillWidth().Height(40).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).Background(p.Bg).Children(func() {
				tabs := []struct {
					idx         int
					icon, label string
				}{
					{0, "layout-grid-line", "可视化画布"},
					{1, "code-s-line", "生成代码"},
					{2, "file-code-line", "业务代码"},
				}
				for _, tb := range tabs {
					tb := tb
					active := a.centerTab == tb.idx
					btn := ui.ButtonBase(c).Height(30).Padding(4, 10).Gap(5).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Background(p.Bg)
					if active {
						btn = btn.Background(p.AccentSoft)
					} else if btn.Hovered() {
						btn = btn.Background(p.Hover)
					}
					if btn.Clicked() {
						a.centerTab = tb.idx
						if tb.idx == 1 {
							a.retrySDKSupportOnDemand(true)
						}
					}
					btn = colorsOnly(btn)
					btn.Children(func() {
						col := p.Text2
						if active {
							col = p.Accent
						}
						ui.Icon(c, remixIcon(tb.icon)).FontSize(14).Shrink(0).TextColor(col)
						textT(c, tb.label).FontSize(12).TextColor(col).SingleLine()
					})
					btn = pressState(btn, btn.Pressed(), 0.03)
					if a.onboarding.active && tb.idx == 1 {
						if bx, by := btn.LocalToWindow(0, 0); by > 0 {
							a.recordOnboardingTarget("code-tab", ui.Rect{X: bx, Y: by, W: approxTextWidth("生成代码", 12) + 42, H: 30})
						}
					}
					btn = btn.ContextMenu(func(m *ui.Menu) {
						if menuItem(m, tb.icon, "切换到「"+tb.label+"」").Chosen() {
							a.centerTab = tb.idx
							if tb.idx == 1 {
								a.retrySDKSupportOnDemand(true)
							}
						}
						switch tb.idx {
						case 0:
							m.Separator()
							if menuItem(m, "fullscreen-line", "适应画布").Chosen() {
								a.requestFit()
							}
							if menuItem(m, "flow-chart", "自动布局").Chosen() {
								a.autoLayoutAction()
							}
							if menuItem(m, "arrow-up-s-line", "折叠左侧已展开分组").Disabled(a.paletteExpanded == "").Chosen() {
								a.paletteExpanded = ""
							}
						case 1:
							m.Separator()
							if menuItem(m, "clipboard-line", "复制当前生成文件内容").Chosen() {
								gen := a.generatedProjectForUI()
								if gen != nil {
									for _, f := range gen.Files {
										if f.Path == a.genFile {
											a.copyTextValue("生成文件内容", f.Content)
											return
										}
									}
								}
								a.status = "当前没有可复制的生成文件"
							}
							if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
								a.openExportDialog()
							}
						case 2:
							m.Separator()
							if menuItem(m, "clipboard-line", "复制业务代码").Chosen() {
								a.copyTextValue("业务代码", a.proj.BusinessCode)
							}
						}
					})
					_ = btn
				}
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			if a.centerTab == 0 {
				a.routineInfoBar(c, p)
			}
		}
		switch a.centerTab {
		case 0:
			canvasEl := a.canvasView(c, p)
			_ = canvasEl
		case 1:
			motionPane(c, "center-code", func() { a.codeTab(c, p) })
		default:
			motionPane(c, "center-business", func() { a.businessTab(c, p) })
		}
	})
}

func (a *App) mobileCenterMenuItems(m *ui.Menu, r *Routine) {
	m.MaxWidth(320)
	if a.centerTab == 0 {
		sel := a.selectedBlockSet()
		if len(sel) > 0 {
			n := len(sel)
			dupLabel, delLabel := "复制块", "删除块"
			if n > 1 {
				dupLabel = fmt.Sprintf("复制 %d 块", n)
				delLabel = fmt.Sprintf("删除 %d 块", n)
			}
			if menuItem(m, "file-copy-line", dupLabel).Chosen() {
				a.duplicateSelectedBlock()
			}
			if menuItem(m, "delete-bin-line", delLabel).Chosen() {
				a.deleteSelectedBlock()
			}
			if menuItem(m, "function-line", "封装模块").Chosen() {
				a.encapsulateSelected()
			}
			if menuItem(m, "clockwise-line", "旋转 90°").Chosen() {
				a.rotateSelectedBlocks()
			}
			m.Separator()
		}
		if ne := a.selectedEdgeCount(); ne > 0 {
			label := "删除连线"
			if ne > 1 {
				label = fmt.Sprintf("删除 %d 条连线", ne)
			}
			if menuItem(m, "delete-bin-line", label).Chosen() {
				a.deleteSelectedEdges()
			}
			m.Separator()
		}
		if menuItem(m, "fullscreen-line", "适应画布").Chosen() {
			a.requestFit()
		}
		if menuItem(m, "flow-chart", "自动布局").Chosen() {
			a.autoLayoutAction()
		}
		if menuItem(m, "zoom-in-line", "放大画布").Chosen() {
			w, h := a.canvasW, a.canvasH
			if w <= 0 || h <= 0 {
				w, h = 800, 600
			}
			a.zoomBy(1.18, w/2, h/2)
		}
		if menuItem(m, "zoom-out-line", "缩小画布").Chosen() {
			w, h := a.canvasW, a.canvasH
			if w <= 0 || h <= 0 {
				w, h = 800, 600
			}
			a.zoomBy(0.85, w/2, h/2)
		}
		if menuItem(m, "restart-line", "重置缩放为 100%").Chosen() {
			w, h := a.canvasW, a.canvasH
			if w <= 0 || h <= 0 {
				w, h = 800, 600
			}
			a.zoomBy(1/a.zoom, w/2, h/2)
		}
		m.Separator()
		if menuItem(m, "shape-line", "全选当前画布代码块").Chosen() {
			a.selectAllCanvasBlocks()
		}
		if menuItem(m, "close-circle-line", "取消选择").Disabled(len(sel) == 0 && a.selectedEdgeCount() == 0).Chosen() {
			a.clearSelection()
		}
		if menuItem(m, "add-line", "新建子程序画布…").Chosen() {
			a.addRoutineAction()
		}
		a.snippetMenu(m)
		if menuItem(m, "map-pin-line", "打开引脚图…").Chosen() {
			a.openPinout("")
		}
		if menuItem(m, "lightbulb-flash-line", "命令面板…").Disabled(a.dialogBusy).Chosen() {
			a.openCommandPalette()
		}
		return
	}
	if a.centerTab == 1 {
		if menuItem(m, "clipboard-line", "复制当前生成文件内容").Chosen() {
			gen := a.generatedProjectForUI()
			if gen != nil {
				for _, f := range gen.Files {
					if f.Path == a.genFile {
						a.copyTextValue("生成文件内容", f.Content)
						return
					}
				}
			}
			a.status = "当前没有可复制的生成文件"
		}
		if menuItem(m, "file-download-line", "导出源码压缩包").Disabled(a.dialogBusy).Chosen() {
			a.startExportSourceCode()
		}
		if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
			a.openExportDialog()
		}
		if menuItem(m, "search-line", "工程搜索与替换…").Disabled(a.dialogBusy).Chosen() {
			a.openSearchDialog()
		}
		return
	}
	if menuItem(m, "clipboard-line", "复制业务代码").Chosen() {
		a.copyTextValue("业务代码", a.proj.BusinessCode)
	}
	if menuItem(m, "search-line", "工程搜索与替换…").Disabled(a.dialogBusy).Chosen() {
		a.openSearchDialog()
	}
}

// simpleCenterToolbar replaces the old toolbar + three-tab row + signature bar
// in simple mode with one calm strip: current canvas name, two primary actions
// (代码 / 画布), contextual copy/delete buttons, and a 更多 menu.
func (a *App) simpleCenterToolbar(c *ui.Context, p palette, mobile bool) {
	r := a.currentRoutine()
	height := float32(44)
	if mobile {
		height = 42
	}
	ui.Row(c).FillWidth().Height(height).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		title := r.Name
		titleIcon := "layout-grid-line"
		if a.centerTab == 1 {
			title = "生成代码"
			titleIcon = "code-s-line"
		} else if a.centerTab == 2 {
			title = "业务代码"
			titleIcon = "file-code-line"
		}
		if mobile && a.centerTab == 0 {
			title = fitRunes(title, 12)
		} else if !mobile {
			title = fitRunes(title, 18)
		}
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Tooltip("当前画布").Children(func() {
			ui.Icon(c, remixIcon(titleIcon)).FontSize(14).TextColor(p.Accent).Shrink(0)
			textT(c, title).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
		})
		ui.Box(c).Grow(1)
		if a.centerTab == 0 {
			if blocks := a.selectedBlockSet(); len(blocks) > 0 {
				dup := iconOnlyButton(c, "file-copy-line", "复制代码块").Height(30).Width(30).Radius(7).Label(T("复制代码块")).Padding(4)
				if dup.Clicked() {
					a.duplicateSelectedBlock()
				}
				del := iconOnlyButton(c, "delete-bin-line", "删除代码块").Height(30).Width(30).Radius(7).Label(T("删除代码块")).Padding(4)
				if del.Clicked() {
					a.deleteSelectedBlock()
				}
			} else if a.selectedEdgeCount() > 0 {
				del := iconOnlyButton(c, "delete-bin-line", "删除连线").Height(30).Width(30).Radius(7).Label(T("删除连线")).Padding(4)
				if del.Clicked() {
					a.deleteSelectedEdges()
				}
			}
			code := iconButton(c, "code-s-line", "代码", "查看生成的 C 代码").Height(30).Radius(7).Padding(4, 8)
			if code.Clicked() {
				a.centerTab = 1
				a.retrySDKSupportOnDemand(true)
			}
		} else {
			canvas := iconButton(c, "layout-grid-line", "画布", "返回可视化积木画布").Height(30).Radius(7).Padding(4, 8)
			if canvas.Clicked() {
				a.centerTab = 0
			}
		}
		more := ui.MenuButton(c, "更多", func(m *ui.Menu) { a.simpleCenterMenuItems(m, r) }).
			Height(30).Padding(4, 8).Radius(7).Border(1, p.Border).Background(p.Surface2).
			FontSize(11.5).Label(T("画布与代码操作菜单")).Tooltip(T("画布 / 代码操作"))
		_ = more
	})
}

func (a *App) simpleCenterMenuItems(m *ui.Menu, r *Routine) {
	m.MaxWidth(320)
	switch a.centerTab {
	case 0:
		if a.selectedBlockCount() > 0 {
			if menuItem(m, "file-copy-line", "复制所选代码块").Chosen() {
				a.duplicateSelectedBlock()
			}
			if menuItem(m, "delete-bin-line", "删除所选代码块").Chosen() {
				a.deleteSelectedBlock()
			}
			m.Separator()
		} else if a.selectedEdgeCount() > 0 {
			if menuItem(m, "delete-bin-line", "删除所选连线（保留积木）").Chosen() {
				a.deleteSelectedEdges()
			}
			m.Separator()
		}
		if menuItem(m, "fullscreen-line", "适应画布").Chosen() {
			a.requestFit()
		}
		if menuItem(m, "flow-chart", "自动布局").Chosen() {
			a.autoLayoutAction()
		}
		if menuItem(m, "zoom-in-line", "放大画布").Chosen() {
			a.zoomBy(1.18, a.canvasW/2, a.canvasH/2)
		}
		if menuItem(m, "zoom-out-line", "缩小画布").Chosen() {
			a.zoomBy(0.85, a.canvasW/2, a.canvasH/2)
		}
		m.Separator()
		if menuItem(m, "search-line", "工程搜索与替换…").Chosen() {
			a.openSearchDialog()
		}
		if menuItem(m, "command-line", "命令面板…").Chosen() {
			a.openCommandPalette()
		}
		if menuItem(m, "close-circle-line", "取消选择").Disabled(a.selectedBlockCount() == 0 && a.selectedEdgeCount() == 0).Chosen() {
			a.clearSelection()
		}
	case 1:
		if menuItem(m, "clipboard-line", "复制当前生成文件内容").Chosen() {
			gen := a.generatedProjectForUI()
			if gen != nil {
				for _, f := range gen.Files {
					if f.Path == a.genFile {
						a.copyTextValue("生成文件内容", f.Content)
						return
					}
				}
			}
			a.status = "当前没有可复制的生成文件"
		}
		if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
			a.openExportDialog()
		}
	default:
		if menuItem(m, "clipboard-line", "复制业务代码").Chosen() {
			a.copyTextValue("业务代码", a.proj.BusinessCode)
		}
	}
	m.Separator()
	if menuItem(m, "book-open-line", "打开上手指南").Chosen() {
		a.guideOpen = true
	}
	if menuItem(m, "equalizer-line", "切换到专业模式").Chosen() {
		a.setUIMode(uiModePro)
	}
}

func (a *App) mobileCenterToolbar(c *ui.Context, p palette) {
	if a.isSimpleMode() {
		a.simpleCenterToolbar(c, p, true)
		return
	}
	r := a.currentRoutine()
	ui.Row(c).FillWidth().Height(46).Shrink(0).Padding(0, 8).Gap(6).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		routine := r
		nameIn := ui.TextInput(c, &a.routineNameEdit).Width(102).FontSize(12.2).Label(T("画布名称"))
		nameIn.OnChange(func() {
			name := strings.TrimSpace(a.routineNameEdit)
			if name == "" {
				a.routineNameEdit = routine.Name
				return
			}
			if name == routine.Name {
				a.routineNameEdit = name
				return
			}
			for _, other := range a.proj.Routines {
				if other.ID != routine.ID && other.Name == name {
					a.routineNameEdit = routine.Name
					a.toast("已存在同名子程序：" + name)
					return
				}
			}
			a.markEdit()
			routine.Name = name
			a.routineNameEdit = name
		})
		chipLabel := a.proj.Chip
		if chip := ChipByName(a.proj.Chip); chip != nil {
			chipLabel = chip.Name
		}
		chipBtn := ui.ButtonBase(c).Grow(1).Height(34).Padding(4, 8).Gap(5).Radius(8).
			Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer).
			Label("当前芯片：" + chipLabel).Tooltip(T("点击切换芯片"))
		if chipBtn.Hovered() {
			chipBtn = chipBtn.Background(p.Hover)
		}
		if chipBtn.Clicked() && !a.dialogBusy {
			a.openChipPicker("header")
		}
		chipBtn.Children(func() {
			ui.Icon(c, remixIcon("cpu-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
			textT(c, chipLabel).FontSize(10.8).TextColor(p.Text2).Grow(1).SingleLine()
		})
		_ = chipBtn
		searchBtn := iconOnlyButton(c, "search-line", "工程搜索与替换").Width(34).Height(34).Radius(8).
			Border(1, p.Border).Background(p.Surface2).Label(T("搜索工程"))
		if searchBtn.Clicked() && !a.dialogBusy {
			a.openSearchDialog()
		}
		more := ui.MenuButton(c, "操作", func(m *ui.Menu) { a.mobileCenterMenuItems(m, routine) }).
			Height(34).Padding(4, 7).Radius(8).Border(1, p.Border).Background(p.Surface2).
			FontSize(11.5).Label(T("画布与代码操作菜单")).Tooltip(T("画布 / 代码操作"))
		_ = more
	})
}

func (a *App) centerToolbar(c *ui.Context, p palette) {
	r := a.currentRoutine()
	winW, _ := c.Size()
	if isMobileLayoutWidth(winW) {
		a.mobileCenterToolbar(c, p)
		return
	}
	if a.isSimpleMode() {
		a.simpleCenterToolbar(c, p, false)
		return
	}
	centerW := a.centerAvailableWidth(winW)
	ui.Row(c).FillWidth().Height(46).Shrink(0).Padding(0, 10).Gap(toolbarGap).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		routine := r
		nameW := float32(150)
		if centerW < 430 {
			nameW = 104
		}
		fixedW := nameW
		fixedCount := 1
		if a.uiMode == uiModePro {
			nameIn := ui.TextInput(c, &a.routineNameEdit).Width(nameW).FontSize(12.5).Label(T("画布名称"))
			nameIn.OnChange(func() {
				name := strings.TrimSpace(a.routineNameEdit)
				if name == "" {
					a.routineNameEdit = routine.Name
					return
				}
				if name == routine.Name {
					a.routineNameEdit = name
					return
				}
				for _, other := range a.proj.Routines {
					if other.ID != routine.ID && other.Name == name {
						a.routineNameEdit = routine.Name
						a.toast("已存在同名子程序：" + name)
						return
					}
				}
				a.markEdit()
				routine.Name = name
				a.routineNameEdit = name
			})
		} else {
			// Simple mode: the canvas name is a quiet label instead of an input box.
			// Rename subroutines from the left "子程序" list context menu.
			shownRoutine := fitRunes(routine.Name, 14)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Tooltip("当前画布名称").Children(func() {
				ui.Icon(c, remixIcon("layout-grid-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
				textT(c, shownRoutine).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
			})
			fixedW = approxTextW(shownRoutine, 12.5) + 20
		}
		addFixed := func(w float32) {
			fixedW += w
			fixedCount++
		}
		chip := ChipByName(a.proj.Chip)
		if chip != nil && centerW >= 380 && a.uiMode == uiModePro {
			chipLabel := fmt.Sprintf("%s · %s · %s", chip.Name, chip.Core, chip.Package)
			if centerW < 940 {
				chipLabel = chip.Name
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("cpu-line")).FontSize(13).TextColor(p.Text3).Shrink(0)
				textT(c, chipLabel).FontSize(11).TextColor(p.Text3).SingleLine().Tooltip(chip.Note)
			})
			addFixed(19 + approxTextW(chipLabel, 11))
		}
		ui.Box(c).Grow(1)
		fixedCount++ // flexible spacer
		actionsAvail := centerW - 20 - fixedW - toolbarGap*float32(fixedCount-1)
		if actionsAvail < 0 {
			actionsAvail = 0
		}

		if a.centerTab != 0 {
			actions := []overflowAction{
				{
					width: compactButtonW("导出源码"), icon: "file-download-line", label: "导出源码",
					disabled: a.dialogBusy,
					render: func() {
						expSrc := iconButtonCompact(c, "file-download-line", "导出源码", sourceExportTip())
						if expSrc.Clicked() && !a.dialogBusy {
							a.startExportSourceCode()
						}
					},
					run: func() {
						if !a.dialogBusy {
							a.startExportSourceCode()
						}
					},
				},
			}
			visible, overflow := splitOverflowActions(actionsAvail, actions)
			renderOverflowActions(c, actions, visible, overflow)
			return
		}

		actions := make([]overflowAction, 0, 16)
		if b, _ := a.selectedBlock(); b != nil {
			n := a.selectedBlockCount()
			dupLabel, delLabel := "复制块", "删除块"
			if n > 1 {
				dupLabel = fmt.Sprintf("复制 %d 块", n)
				delLabel = fmt.Sprintf("删除 %d 块", n)
			}
			actions = append(actions, overflowAction{
				id: "block_duplicate", width: compactButtonW(dupLabel), icon: "file-copy-line", label: dupLabel,
				render: func() {
					dup := iconButtonCompact(c, "file-copy-line", dupLabel, "复制选中的代码块（多选时保留块间连线，也可用右键菜单）")
					if dup.Clicked() {
						a.duplicateSelectedBlock()
					}
				},
				run: func() { a.duplicateSelectedBlock() },
			})
			actions = append(actions, overflowAction{
				id: "block_delete", width: compactButtonW(delLabel), icon: "delete-bin-line", label: delLabel,
				render: func() {
					del := iconButtonCompact(c, "delete-bin-line", delLabel, "删除选中的代码块")
					if del.Clicked() {
						a.deleteSelectedBlock()
					}
				},
				run: func() { a.deleteSelectedBlock() },
			})
			if ne := a.selectedEdgeCount(); ne > 0 {
				edgeDelLabel := "删除连线"
				if ne > 1 {
					edgeDelLabel = fmt.Sprintf("删除 %d 条线", ne)
				}
				actions = append(actions, overflowAction{
					id: "block_edge_delete", width: compactButtonW(edgeDelLabel), icon: "delete-bin-line", label: edgeDelLabel,
					render: func() {
						edgeDel := iconButtonCompact(c, "delete-bin-line", edgeDelLabel, "只删除所选连线")
						if edgeDel.Clicked() {
							a.deleteSelectedEdges()
						}
					},
					run: func() { a.deleteSelectedEdges() },
				})
			}
			actions = append(actions, overflowAction{
				id: "block_encapsulate", width: compactButtonW("封装模块"), icon: "function-line", label: "封装模块",
				render: func() {
					wrap := iconButtonCompact(c, "function-line", "封装模块", "封装为子程序并替换为调用块")
					if wrap.Clicked() {
						a.encapsulateSelected()
					}
				},
				run: func() { a.encapsulateSelected() },
			})
			actions = append(actions, overflowAction{
				id: "block_rotate", width: compactButtonW("旋转 90°"), icon: "clockwise-line", label: "旋转 90°",
				render: func() {
					rotBtn := iconButtonCompact(c, "clockwise-line", "旋转 90°", "旋转 90°（空格）")
					if rotBtn.Clicked() {
						a.rotateSelectedBlocks()
					}
				},
				run: func() { a.rotateSelectedBlocks() },
			})
			muteLabel, muteIcon, muteTip := "禁用", "close-circle-line", "禁用所选积木：保留连线，生成代码时自动跳过并旁路"
			if a.selectionAllBlocksDisabled() {
				muteLabel, muteIcon, muteTip = "启用", "play-circle-line", "重新启用所选积木"
			}
			actions = append(actions, overflowAction{
				id: "block_mute", width: compactButtonW(muteLabel), icon: muteIcon, label: muteLabel,
				render: func() {
					muteBtn := iconButtonCompact(c, muteIcon, muteLabel, muteTip)
					if muteBtn.Clicked() {
						a.toggleSelectedBlocksDisabled()
					}
				},
				run: func() { a.toggleSelectedBlocksDisabled() },
			})
		} else if ne := a.selectedEdgeCount(); ne > 0 {
			label := "删除连线"
			if ne > 1 {
				label = fmt.Sprintf("删除 %d 条连线", ne)
			}
			actions = append(actions, overflowAction{
				id: "edge_delete", width: compactButtonW(label), icon: "delete-bin-line", label: label,
				render: func() {
					del := iconButtonCompact(c, "delete-bin-line", label, "删除选中的连线（不删除代码块）")
					if del.Clicked() {
						a.deleteSelectedEdges()
					}
				},
				run: func() { a.deleteSelectedEdges() },
			})
		}

		doZoomOut := func() {
			w, h := a.canvasW, a.canvasH
			if w <= 0 {
				w, h = 800, 600
			}
			a.zoomBy(0.85, w/2, h/2)
		}
		doZoomIn := func() {
			w, h := a.canvasW, a.canvasH
			if w <= 0 {
				w, h = 800, 600
			}
			a.zoomBy(1.18, w/2, h/2)
		}
		zoomLabel := fmt.Sprintf("%d%%", int(a.zoom*100+0.5))
		actions = append(actions,
			overflowAction{
				id: "canvas_search", width: iconOnlyButtonW(), icon: "search-line", label: "工程搜索与替换",
				disabled: a.dialogBusy,
				render: func() {
					searchBtn := iconOnlyButton(c, "search-line", "工程搜索与替换（Ctrl+F）")
					if searchBtn.Clicked() && !a.dialogBusy {
						a.openSearchDialog()
					}
				},
				run: func() {
					if !a.dialogBusy {
						a.openSearchDialog()
					}
				},
			},
			overflowAction{
				id: "canvas_command", width: iconOnlyButtonW(), icon: "lightbulb-flash-line", label: "命令面板",
				disabled: a.dialogBusy,
				render: func() {
					cmdBtn := iconOnlyButton(c, "lightbulb-flash-line", "命令面板（Ctrl+Shift+P）")
					if cmdBtn.Clicked() && !a.dialogBusy {
						a.openCommandPalette()
					}
				},
				run: func() {
					if !a.dialogBusy {
						a.openCommandPalette()
					}
				},
			},
			overflowAction{
				id: "canvas_zoom_out", width: iconOnlyButtonW(), icon: "zoom-out-line", label: "缩小",
				render: func() {
					zoomOut := iconOnlyButton(c, "zoom-out-line", "缩小")
					if zoomOut.Clicked() {
						doZoomOut()
					}
				},
				run: doZoomOut,
			},
		)
		if a.uiMode == uiModePro {
			actions = append(actions, overflowAction{
				width: 42, icon: "zoom-in-line", label: "当前缩放 " + zoomLabel,
				noMenu: true,
				render: func() {
					textT(c, zoomLabel).FontSize(11.5).TextColor(p.Text2).Width(42).SingleLine().ContentTransition(numberContentTransition())
				},
			})
		}
		actions = append(actions,
			overflowAction{
				id: "canvas_zoom_fit", width: compactButtonW("适应"), icon: "fullscreen-line", label: "适应画布",
				render: func() {
					fit := iconButtonCompact(c, "fullscreen-line", "适应", "缩放到适合当前画布全部代码块")
					if fit.Clicked() {
						a.requestFit()
					}
				},
				run: func() { a.requestFit() },
			},
			overflowAction{
				id: "canvas_zoom_in", width: iconOnlyButtonW(), icon: "zoom-in-line", label: "放大",
				render: func() {
					zoomIn := iconOnlyButton(c, "zoom-in-line", "放大")
					if zoomIn.Clicked() {
						doZoomIn()
					}
				},
				run: doZoomIn,
			},
			overflowAction{
				id: "canvas_auto_layout", width: compactButtonW("自动布局"), icon: "flow-chart", label: "自动布局",
				render: func() {
					layout := iconButtonCompact(c, "flow-chart", "自动布局", "按连线拓扑自动整理当前画布")
					if layout.Clicked() {
						a.autoLayoutAction()
					}
				},
				run: func() { a.autoLayoutAction() },
			},
		)
		visible, overflow := splitOverflowActionsWithPrefs(actionsAvail, actions, a.effectiveToolbarPrefs())
		renderOverflowActionLists(c, visible, overflow)
	})
}

func (a *App) canvasOccludedByHeavyDialog() bool {
	// Full-size pickers cover almost the entire canvas; while one is open
	// (or springing in) skip the block/wire paint behind its dim backdrop so
	// wheel and animation frames stay light.
	return a.chipPickerOpen || a.templateOpen
}

func (a *App) canvasView(c *ui.Context, p palette) ui.Element {
	// Same keyed transition as the code / business panes so switching the
	// center tab slides instead of hard-cutting in either direction.
	wrap := ui.Box(c).Key("center-canvas").Transition(paneTransition()).Grow(1).FillWidth().Background(p.CanvasBg)
	wrap.Children(func() {
		winW, _ := c.Size()
		mobile := isMobileLayoutWidth(winW)
		canvas := ui.Box(c).Fill().Background(p.CanvasBg).Clip().Focusable()
		if a.onboarding.active {
			leftW := a.effectiveLeftSidebarWidth()
			rightW := a.effectiveRightSidebarWidth()
			if a.isSimpleMode() && !a.rightSidebarVisible() {
				rightW = 0
			}
			if a.leftSidebarCollapsed {
				leftW = 0
			}
			if a.rightSidebarCollapsed && !a.isSimpleMode() {
				rightW = 0
			}
			cx := leftW + 5
			cy := float32(97)
			if mobile {
				cx, cy = 0, 116
			}
			cw := winW - cx - rightW - 6
			if cw < 200 {
				cw = 200
			}
			if _, h := c.Size(); h > 0 {
				ch := h - cy - 36
				if ch > 120 {
					a.recordOnboardingTarget("center-area", ui.Rect{X: cx, Y: cy, W: cw, H: ch})
				}
			}
		}
		canvas = canvas.Draw(func(pt *ui.Painter, r ui.Rect) {
			if a.canvasOccludedByHeavyDialog() {
				pt.Fill(r, p.CanvasBg, 0)
				return
			}
			a.drawCanvas(pt, r, p)
		}).HandleInput(func(ev ui.InputEvent) bool {
			return a.canvasInput(ev)
		})
		// Space rotates the selected block(s) only while the canvas has focus,
		// so typing spaces in text fields is never hijacked.
		if !a.anyModalOpen() && canvas.Shortcut(0, ui.KeySpace) {
			a.rotateSelectedBlocks()
		}
		if mobile {
			// Mark the canvas as pointer-tracking so mygo's touch layer hands
			// pointermove to the canvas instead of treating a finger drag as a
			// scroll pan and cancelling the press: moving before the long-press
			// timeout drags a block, holding still opens the mobile action sheet.
			_, _, _ = canvas.PointerPosition()
		}
		// Per-finger touches power pinch-to-zoom on phones (canvas_pinch.go).
		// On a wide touchscreen window the canvas also has to claim pointer
		// tracking once fingers are present, just as it does in mobile layout.
		touches := canvas.Touches()
		if !mobile && len(touches) > 0 {
			_, _, _ = canvas.PointerPosition()
		}
		a.updateCanvasPinch(touches)
		if mobile && !a.anyModalOpen() && !a.pinchActive && !a.pinchLatch && canvas.LongPressed() {
			a.mobileContextOpen = true
		}
		canvas.ContextMenu(func(m *ui.Menu) {
			// 右键按下时 canvasInput 已经把光标下的代码块/连线选中；
			// 菜单打开期间这个构建回调每帧都会重跑，不能在这里按当前指针
			// 位置重新选，否则鼠标划过菜单项会误选菜单下方的代码块。
			if menuItem(m, "fullscreen-line", "适应画布").Chosen() {
				a.requestFit()
			}
			if menuItem(m, "flow-chart", "自动布局").Chosen() {
				a.autoLayoutAction()
			}
			a.snippetMenu(m)
			m.Separator()
			selCount := a.selectedBlockCount()
			a.canvasSelectionMenu(m)
			if menuItem(m, "shape-line", "全选当前画布代码块").Chosen() {
				a.selectAllCanvasBlocks()
			}
			if menuItem(m, "close-circle-line", "取消选择").Disabled(selCount == 0 && a.selectedEdgeCount() == 0).Chosen() {
				a.clearSelection()
			}
			m.Separator()
			if menuItem(m, "add-line", "新建子程序画布…").Chosen() {
				a.addRoutineAction()
			}
			if menuItem(m, "robot-2-line", "打开对话式 AI 助手…").Chosen() {
				a.openAIPane()
				a.redraw()
			}
			if menuItem(m, "map-pin-line", "打开引脚图…").Chosen() {
				a.openPinout("")
			}
			if menuItem(m, "clipboard-line", "复制当前画布摘要").Chosen() {
				r := a.currentRoutine()
				if r != nil {
					a.copyTextValue("画布摘要", fmt.Sprintf("%s · %d 个代码块 · %d 条连线", r.Name, len(r.Blocks), len(r.Edges)))
				}
			}
		})
		if mobile {
			a.mobileCanvasControls(c, p)
		} else {
			a.aiCanvasButton(c, p)
			a.aiChatPanel(c, p)
		}
	})
	return wrap
}

func (a *App) codeTab(c *ui.Context, p palette) {
	gen := a.generatedProjectForUI()
	if gen == nil {
		message := "暂无可生成代码"
		if a.generatedPreviewLoading() {
			message = "正在生成代码预览…"
		} else if msg := a.generatedPreviewFailure(); msg != "" {
			message = "代码生成失败：" + msg
		}
		ui.Column(c).Grow(1).FillWidth().Padding(20).Children(func() {
			textT(c, message).FontSize(13).TextColor(p.Text3)
		})
		return
	}
	idx := a.codeTabIndexForUI(gen)
	byPath := idx.byPath
	paths := idx.paths
	warnings := idx.warnings
	// Preferred ordering: main.c first, then blocks, board pin map, build scripts.
	preferred := codeTabPreferredPaths
	if len(paths) == 0 {
		ui.Column(c).Grow(1).FillWidth().Padding(20).Children(func() {
			textT(c, "暂无可生成代码").FontSize(13).TextColor(p.Text3)
		})
		return
	}
	if a.genFile == "" {
		a.genFile = paths[0]
	}
	if _, ok := byPath[a.genFile]; !ok {
		a.genFile = paths[0]
	}
	winW, _ := c.Size()
	if isMobileLayoutWidth(winW) {
		a.mobileCodeTab(c, p, paths, byPath, warnings)
		return
	}
	filterText := strings.ToLower(strings.TrimSpace(a.genFilter))
	visiblePaths := paths
	if filterText != "" {
		visiblePaths = make([]string, 0, len(paths))
		currentVisible := false
		for _, pp := range paths {
			if strings.Contains(strings.ToLower(pp), filterText) {
				visiblePaths = append(visiblePaths, pp)
				if pp == a.genFile {
					currentVisible = true
				}
			}
		}
		if !currentVisible && len(visiblePaths) > 0 {
			a.genFile = visiblePaths[0]
		}
	}
	ui.Row(c).Grow(1).FillWidth().Children(func() {
		// File list.
		ui.Column(c).Width(236).FillHeight().Shrink(0).Background(p.Surface).Children(func() {
			ui.Row(c).FillWidth().Shrink(0).Padding(8, 10, 4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("file-list-line")).FontSize(14).TextColor(p.Text3).Shrink(0)
				countText := fmt.Sprintf("生成文件 %d 个", len(paths))
				if filterText != "" {
					countText = fmt.Sprintf("匹配 %d / %d 个文件", len(visiblePaths), len(paths))
				}
				textT(c, countText).FontSize(11).Bold().TextColor(p.Text3).Grow(1).SingleLine()
			})
			ui.Row(c).FillWidth().Shrink(0).Padding(0, 8, 6, 8).Gap(4).AlignItems(ui.Center).Children(func() {
				search := ui.TextInput(c, &a.genFilter).Grow(1).FontSize(11.2).Label(T("筛选生成文件")).Placeholder(T("筛选路径，如 main / hal / Makefile"))
				search.OnChange(func() {})
				if a.genFilter != "" {
					clear := ui.ButtonBase(c).Width(22).Height(22).Shrink(0).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(T("清空筛选"))
					if clear.Hovered() {
						clear = clear.Background(p.Hover)
					}
					if clear.Clicked() {
						a.genFilter = ""
					}
					clear.Children(func() {
						ui.Icon(c, remixIcon("close-line")).FontSize(13).TextColor(p.Text3)
					})
				}
			})
			if a.treeCollapsed == nil {
				a.treeCollapsed = map[string]bool{}
			}
			if a.genTreeCacheRows == nil || a.genTreeCacheProj != a.proj || a.genTreeCacheRev != a.projectRev || a.genTreeCacheCollapse != a.treeCollapseRev || a.genTreeCacheFilter != filterText {
				rows := make([]fileTreeRow, 0, len(visiblePaths))
				if filterText != "" {
					for _, pp := range visiblePaths {
						rows = append(rows, fileTreeRow{Node: &fileTreeNode{Name: pp, Path: pp}, Depth: 0})
					}
				} else {
					tree := buildFileTree(paths, preferred)
					flattenFileTree(tree, a.treeCollapsed, "gen:", 0, &rows)
				}
				a.genTreeCacheProj = a.proj
				a.genTreeCacheRev = a.projectRev
				a.genTreeCacheCollapse = a.treeCollapseRev
				a.genTreeCacheFilter = filterText
				a.genTreeCacheRows = rows
			}
			rows := a.genTreeCacheRows
			if filterText != "" && len(rows) == 0 {
				ui.Column(c).Grow(1).FillWidth().Padding(18, 10).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("search-line")).FontSize(22).TextColor(alphaColor(p.Text3, 0.7)).Shrink(0)
					textT(c, "没有匹配的生成文件").FontSize(11.5).TextColor(p.Text3).SingleLine()
				})
			} else {
				a.genTreeListState.Key = func(i int) any { return rows[i].Node.Path }
				a.genTreeListState.Label = func(i int) string { return rows[i].Node.Name }
				ui.List(c.Key("gen-files-list"), &a.genTreeListState, len(rows), func(i int) {
					row := rows[i]
					n := row.Node
					pp := n.Path
					indent := float32(row.Depth * 12)
					if n.IsDir {
						key := "gen:" + pp
						collapsed := a.treeCollapsed[key]
						item := ui.ButtonBase(c).FillWidth().Height(28).Shrink(0).Padding(3, 6).Radius(6).Cursor(ui.CursorPointer).Tooltip(pp + " · 文件夹（点击折叠/展开）")
						hoverBg(item, p.Hover, 6)
						if item.Clicked() {
							a.treeCollapsed[key] = !collapsed
							a.treeCollapseRev++
						}
						item.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
								if indent > 0 {
									ui.Box(c).Width(indent).Shrink(0)
								}
								chev := "arrow-down-s-line"
								if collapsed {
									chev = "arrow-right-s-line"
								}
								ui.Icon(c, remixIcon(chev)).FontSize(13).TextColor(p.Text3).Shrink(0)
								folderIcon := "folder-open-line"
								if collapsed {
									folderIcon = "folder-3-line"
								}
								ui.Icon(c, remixIcon(folderIcon)).FontSize(14).TextColor(p.Text3).Shrink(0)
								textT(c, n.Name).FontSize(11).Bold().TextColor(p.Text2).SingleLine().Grow(1)
								textT(c, fmt.Sprintf("%d", n.Count)).FontSize(9.2).TextColor(p.Text4).Shrink(0)
							})
						})
						item = item.ContextMenu(func(m *ui.Menu) {
							label := "折叠文件夹"
							if collapsed {
								label = "展开文件夹"
							}
							if menuItem(m, "folder-3-line", label).Chosen() {
								a.treeCollapsed[key] = !collapsed
								a.treeCollapseRev++
							}
							if menuItem(m, "clipboard-line", "复制文件夹路径").Chosen() {
								a.copyTextValue("生成文件夹路径", pp)
							}
						})
						return
					}
					selected := pp == a.genFile
					item := ui.ButtonBase(c).FillWidth().Height(30).Shrink(0).Padding(4, 6).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(pp)
					if selected {
						item = item.Background(p.AccentSoft)
					} else {
						hoverBg(item, p.Hover, 6)
					}
					if item.Clicked() {
						a.genFile = pp
					}
					item.Children(func() {
						fileIcon := fileIconForName(n.Name)
						iconCol := p.Text3
						if selected {
							iconCol = p.Accent
						}
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
							if indent > 0 {
								ui.Box(c).Width(indent).Shrink(0)
							}
							ui.Icon(c, remixIcon(fileIcon)).FontSize(14).TextColor(iconCol).Shrink(0)
							textT(c, n.Name).FontSize(11).TextColor(p.Text2).SingleLine().Grow(1)
						})
					})
					item = item.ContextMenu(func(m *ui.Menu) {
						if menuItem(m, "file-text-line", "查看此生成文件").Chosen() {
							a.genFile = pp
						}
						m.Separator()
						if menuItem(m, "file-copy-line", "复制文件路径").Chosen() {
							a.copyTextValue("生成文件路径", pp)
						}
						if menuItem(m, "clipboard-line", "复制文件内容").Chosen() {
							a.copyTextValue("生成文件内容", byPath[pp])
						}
						if menuItem(m, "information-line", "复制文件摘要").Chosen() {
							content := byPath[pp]
							a.copyTextValue("生成文件摘要", fmt.Sprintf("%s · %d 行 · %d 字节", pp, strings.Count(content, "\n")+1, len(content)))
						}
						m.Separator()
						if menuItem(m, "file-download-line", "下载此生成文件").Chosen() {
							a.downloadGeneratedFile(pp)
						}
						if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
							a.openExportDialog()
						}
					})
				}).Grow(1).FillWidth().Gap(2).Padding(0, 8, 12, 8)
			}
		})
		ui.Box(c).Width(1).FillHeight().Background(p.Border)
		// Code view.
		ui.Column(c).Grow(1).FillHeight().Background(p.CodeBg).Children(func() {
			ui.Row(c).FillWidth().Height(34).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.Surface2).Children(func() {
				textT(c, a.genFile).Font(monoFont).FontSize(11.5).TextColor(p.Text2).SingleLine().Grow(1)
				textT(c, fmt.Sprintf("%d 行", strings.Count(byPath[a.genFile], "\n")+1)).FontSize(10.5).TextColor(p.Text3).SingleLine()
				copyBtn := iconButtonSmall(c, "file-copy-line", "复制全文", "复制当前生成文件内容到剪贴板")
				if copyBtn.Clicked() {
					mygo.Clipboard.WriteText(byPath[a.genFile])
					a.status = "已复制 " + a.genFile
					a.toast("已复制 " + a.genFile)
				}
			})
			if len(warnings) > 0 {
				ui.Row(c).FillWidth().Shrink(0).Padding(5, 12).Gap(6).AlignItems(ui.Center).Background(p.WarnSoft).Children(func() {
					ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Warn).Shrink(0)
					textT(c, fmt.Sprintf("生成提示（%d）：%s", len(warnings), warnings[0])).FontSize(10.8).TextColor(p.Warn).Wrap()
				})
			}
			content := byPath[a.genFile]
			codePreviewList(c.Key("code-preview:"+a.genFile), &a.codePreviewListState, p, content, a.genFile, 1200)
		})
	})
}

func (a *App) businessTab(c *ui.Context, p palette) {
	ui.Column(c).Fill().Padding(14).Gap(8).Background(p.Bg).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("file-code-line")).FontSize(17).TextColor(p.Accent).Shrink(0)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				textT(c, "工程级业务代码（C 语言）").FontSize(13).Bold().TextColor(p.Text)
				textT(c, "写入 main.c 用户代码区").FontSize(11).TextColor(p.Text3).Wrap()
			})
			openSrc := iconButtonCompact(c, "file-code-line", "打开源码页", "管理工程里的独立 .c / .h 源码文件")
			if openSrc.Clicked() {
				a.leftTab = 2
			}
		})
		content := a.proj.BusinessCode
		if content == "" {
			content = "/* 暂无业务代码 */"
		}
		ui.Column(c).Grow(1).FillWidth().Background(p.CodeBg).Radius(8).Border(1, p.Border).Children(func() {
			codePreviewList(c.Key("business-preview"), &a.businessPreviewListState, p, content, "business.c", 2000)
		})
	})
}

// ---- Right panel ----

func (a *App) rightPanel(c *ui.Context, p palette) {
	a.rightPanelWith(c, p, a.effectiveRightSidebarWidth(), false)
}

func (a *App) rightPanelMobile(c *ui.Context, p palette) {
	a.rightPanelWith(c, p, 0, true)
}

func (a *App) rightPanelWith(c *ui.Context, p palette, width float32, mobile bool) {
	if a.onboarding.active && !mobile && width > 0 {
		winW, winH := c.Size()
		if winW > 0 && winH > 0 {
			y := float32(84)
			h := winH - y - 34
			if h > 80 {
				a.recordOnboardingTarget("right-panel", ui.Rect{X: winW - width, Y: y, W: width, H: h})
			}
		}
	}
	col := ui.Column(c).FillHeight().Background(p.Surface).Padding(12).Gap(8)
	if mobile {
		col = col.Grow(1).FillWidth()
	} else {
		col = col.Key("right-panel-pane").Width(width).Shrink(0).Transition(sidebarTransition(false))
	}
	col.Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("settings-3-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			if a.uiMode != uiModePro && !mobile {
				textT(c, "属性").FontSize(12.8).Bold().TextColor(p.Text).Grow(1).SingleLine()
				closeBtn := iconOnlyButton(c, "close-line", "关闭属性面板")
				if closeBtn.Clicked() {
					a.simpleInfoPanelOpen = false
					a.clearSelection()
					a.redraw()
				}
				return
			}
			textT(c, "属性与工程体检").FontSize(12.8).Bold().TextColor(p.Text).Grow(1).SingleLine()
			issues := a.projectIssuesForUI()
			errs, warns, infos := 0, 0, 0
			for _, is := range issues {
				switch is.Severity {
				case "error":
					errs++
				case "warn":
					warns++
				default:
					infos++
				}
			}
			if errs > 0 {
				iconBadge(c, "error-warning-line", fmt.Sprintf("%d 个错误", errs), p.Danger, p.DangerSoft)
			} else if warns > 0 {
				iconBadge(c, "error-warning-line", fmt.Sprintf("%d 个警告", warns), p.Warn, p.WarnSoft)
			} else if infos > 0 {
				iconBadge(c, "information-line", fmt.Sprintf("%d 条建议", infos), p.Accent, p.AccentSoft)
			} else {
				iconBadge(c, "check-line", "体检通过", p.Success, p.SuccessSoft)
			}
		})
		showVars := a.effectivePanelPref("panel_vars") == layoutPrefShow
		showPins := a.effectivePanelPref("panel_pins") == layoutPrefShow
		showIssues := a.effectivePanelPref("panel_issues") == layoutPrefShow
		foldedCount := 0
		for _, show := range []bool{showVars, showPins, showIssues} {
			if !show {
				foldedCount++
			}
		}
		if mobile {
			a.rightPanelMobileList(c, p, showVars, showPins, showIssues, foldedCount)
			return
		}
		if a.isSimpleMode() {
			a.rightPanelSimpleContent(c, p, showVars, showPins, showIssues)
			return
		}
		// Desktop: upper inspector pane + lower tabbed pane (variables / pin
		// usage), split by a draggable Photoshop-style divider.
		showVarsPane := showVars || a.rightPanelMoreOpen
		showPinsPane := showPins || a.rightPanelMoreOpen
		if showVarsPane || showPinsPane {
			if a.rightPanelBottomHeight <= 0 {
				a.rightPanelBottomHeight = rightPanelBottomDefaultHeight
			}
			ui.SplitVertical(c, &a.rightPanelBottomHeight, func() {
				a.rightPanelTopPane(c, p, showVars, showPins, showIssues, foldedCount)
			}, func() {
				a.rightPanelBottomPane(c, p, showVarsPane, showPinsPane)
			}).SplitSecond().SplitGap(rightPanelSplitGap).SplitLimits(ui.SplitLimits{
				FirstMin:  rightPanelTopMinHeight,
				SecondMin: rightPanelBottomMinHeight,
			}).SplitReset(rightPanelBottomDefaultHeight).Grow(1).FillWidth()
			return
		}
		a.rightPanelTopPane(c, p, showVars, showPins, showIssues, foldedCount)
	})
}

// rightPanelSimpleContent is the on-demand simple-mode inspector: it appears
// only after selecting a block/edge, or when the user opens 变量与引脚 from
// 更多. It deliberately omits the project health / model-list sections.
func (a *App) rightPanelSimpleContent(c *ui.Context, p palette, showVars, showPins, showIssues bool) {
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(12).Padding(0, 2, 14, 2).Children(func() {
			if selBlock, _ := a.selectedBlock(); selBlock == nil && a.selectedEdgeCount() == 0 {
				if a.simpleInfoPanelOpen {
					a.variableSection(c, p)
					a.pinUsageSection(c, p)
				}
				return
			}
			if a.selectedBlockCount() > 1 {
				ui.Column(c).FillWidth().Padding(8, 10).Gap(3).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
					textT(c, fmt.Sprintf("已选择 %d 个代码块", a.selectedBlockCount())).FontSize(11.5).Bold().TextColor(p.Text2).SingleLine()
				})
			}
			a.inspectorSection(c, p)
			if len(a.aiWarnings) > 0 {
				a.aiWarningsSection(c, p)
			}
		})
	})
}

func (a *App) inspectorSection(c *ui.Context, p palette) {
	b, r := a.selectedBlock()
	if b != nil && r != nil {
		def := BlockDefByType(b.Type)
		if def == nil {
			return
		}
		simple := a.isSimpleMode()
		blockCard := ui.Column(c).FillWidth().Gap(7).Padding(10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
			blockCol := blockColorForBlock(b, def, p)
			ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(26).Height(26).Radius(7).Background(blockCol.Alpha(0.16)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon(blockIconForBlock(b))).FontSize(15).TextColor(blockCol)
				})
				textT(c, def.Name).FontSize(13).Bold().TextColor(p.Text).SingleLine().Grow(1)
			})
			textT(c, blockDescription(def)).FontSize(11).TextColor(p.Text3).Wrap()
			// Label override (advanced; kept out of the calm simple-mode inspector).
			if !simple {
				ui.Column(c).Gap(3).Children(func() {
					textT(c, "显示名称").FontSize(10.8).TextColor(p.Text3).SingleLine()
					lbl := ui.TextInput(c, &a.labelEdit).FillWidth().FontSize(12).Label(T("显示名称")).Placeholder(BlockLabel(&Block{Type: b.Type, Params: b.Params}, a.proj))
					lbl.OnChange(func() {
						v := a.labelEdit
						if v != b.Label {
							a.markEdit()
							b.Label = v
						}
					})
				})
			}
			chip := ChipByName(a.proj.Chip)
			for _, pd := range a.visibleParams(b) {
				pd := pd
				buf := a.paramBuffer(b, pd)
				ui.Column(c).FillWidth().Gap(3).Children(func() {
					if pd.Kind != "checkbox" {
						textT(c, pd.Label).FontSize(10.8).TextColor(p.Text3).SingleLine()
					}
					switch pd.Kind {
					case "checkbox":
						chk := a.paramCheckBuffer(b, pd)
						cb := checkboxT(c, chk, pd.Label).FontSize(12)
						cb.OnChange(func() {
							val := boolParamValue(*chk)
							*buf = val
							key := b.ID + ":" + pd.Key + ":check"
							if a.paramCheckModel == nil {
								a.paramCheckModel = map[string]string{}
							}
							a.paramCheckModel[key] = val
							a.markEdit()
							a.applyParamChange(b, pd, val)
						})
					case "select", "pin", "module", "routine", "component":
						opts := a.optionList(pd, chip)
						cur := *buf
						has := false
						for _, o := range opts {
							if o == cur {
								has = true
								break
							}
						}
						if cur != "" && !has {
							opts = append([]string{cur}, opts...)
						}
						if len(opts) == 0 {
							opts = []string{""}
						}
						sel := ui.Select(c, buf, opts).FillWidth().FontSize(12).Label(T(pd.Label))
						sel.OnChange(func() {
							val := *buf
							a.markEdit()
							a.applyParamChange(b, pd, val)
							a.refreshBlockBuffersKeepLabel()
						})
					case "variable":
						in := ui.TextInput(c, buf).FillWidth().FontSize(12).Label(pd.Label).Placeholder(T("变量名"))
						in.OnChange(func() {
							val := *buf
							a.markEdit()
							a.applyParamChange(b, pd, val)
							if pb := a.varPickBuffer(b, pd); pb != nil {
								*pb = ""
							}
						})
						candidates := a.variableCandidatesForUI()
						if len(candidates) > 0 {
							pick := a.varPickBuffer(b, pd)
							const manualLabel = "手动输入 / 自定义"
							opts := append([]string{manualLabel}, candidates...)
							if *pick == "" {
								*pick = manualLabel
							}
							sel := ui.Select(c, pick, opts).FillWidth().FontSize(11.5).Label(T("选择已声明变量"))
							sel.OnChange(func() {
								val := *pick
								if val != "" && val != manualLabel {
									*buf = val
									a.markEdit()
									a.applyParamChange(b, pd, val)
								}
							})
						}
						if hint := variableDisplayHint(a.proj, *buf); hint != "" {
							textT(c, hint).FontSize(10).TextColor(p.Text4).Wrap()
						}
					case "code":
						area := ui.TextArea(c, buf).FillWidth().Height(84).Font(monoFont).FontSize(12).Label(T(pd.Label))
						area.OnChange(func() {
							val := *buf
							a.markEdit()
							a.applyParamChange(b, pd, val)
						})
					default:
						if pd.Multiline {
							height := float32(96)
							if n := strings.Count(strings.ReplaceAll(*buf, "\r\n", "\n"), "\n") + 1; n > 4 {
								height = 96 + float32(n-4)*18
								if height > 200 {
									height = 200
								}
							}
							area := ui.TextArea(c, buf).FillWidth().Height(height).FontSize(12).Label(T(pd.Label))
							area.OnChange(func() {
								val := *buf
								a.markEdit()
								a.applyParamChange(b, pd, val)
							})
							break
						}
						in := ui.TextInput(c, buf).FillWidth().FontSize(12).Label(T(pd.Label)).Placeholder(pd.Placeholder)
						in.OnChange(func() {
							val := *buf
							a.markEdit()
							a.applyParamChange(b, pd, val)
						})
					}
					if pd.Help != "" {
						textT(c, pd.Help).FontSize(10).TextColor(p.Text4).Wrap()
					}
				})
			}
			if msg := oled8x8ChineseWarning(b); msg != "" {
				ui.Row(c).FillWidth().Padding(7, 8).Gap(6).Radius(8).Background(p.WarnSoft).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Warn).Shrink(0)
					textT(c, msg).FontSize(10.5).TextColor(p.Warn).Wrap().Grow(1)
				})
			}
			if oledEffectiveShowBlock(b) != nil {
				a.inspectorOLEDTextPreview(c, p, b)
			}
			if b.Type == "oled.image" {
				a.inspectorOLEDImageSection(c, p, b)
			}
			if b.Type == "oled.font_pixel" {
				a.inspectorOLEDPixelFontSection(c, p, b)
			}
			if !simple {
				switch {
				case strings.HasPrefix(b.Type, "component."):
					if help := componentHelpText(b.Params["component"]); help != "" {
						ui.Column(c).FillWidth().Gap(3).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
							textT(c, "兼容型号 / 通道").FontSize(10.8).Bold().TextColor(p.Text2)
							textT(c, help).FontSize(10.5).TextColor(p.Text3).Wrap()
						})
					}
				default:
					if isWirelessOpType(b.Type) || b.Type == "module.init" {
						if m := ModuleByName(b.Params["module"]); m != nil {
							series := ModuleSeriesNames(m.Category)
							if len(series) > 0 {
								ui.Column(c).FillWidth().Gap(3).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
									textT(c, fmt.Sprintf("同系列型号（%d）", len(series))).FontSize(10.8).Bold().TextColor(p.Text2)
									textT(c, strings.Join(series, " / ")).FontSize(10.5).TextColor(p.Text3).Wrap()
								})
							}
						}
					}
				}
			}
			if !simple {
				if a.selectedBlockCount() == 1 && blockIsBridgeable(r, b.ID) {
					bridge := iconButtonCompact(c, "git-commit-line", "删除并自动接回前后连线", "删除这个积木，同时把前后积木重新连起来").FillWidth()
					if bridge.Clicked() {
						a.deleteSelectedWithBridge()
					}
				}
				if a.selectedBlockCount() == 1 && blockIsWireable(b) {
					attach := iconButtonCompact(c, "flow-chart", "在所选后接一个积木…", "搜索并添加积木，自动接在它的后面").FillWidth()
					if attach.Clicked() {
						a.openQuickInsertPaletteAfterBlock(b.ID)
					}
				}
				if a.selectedBlockCount() > 1 {
					batch := iconButtonCompact(c, "equalizer-line", fmt.Sprintf("批量设置 %d 个积木的公共参数…", a.selectedBlockCount()), "一次修改所选积木共有的参数").FillWidth()
					if batch.Clicked() {
						a.openBatchParamDialog()
					}
					pins := iconButtonCompact(c, "map-pin-line", "批量分配互不冲突的空闲引脚…", "按画布顺序为所选积木自动分配空闲引脚").FillWidth()
					if pins.Clicked() {
						a.openBatchPinDialog()
					}
				} else {
					n := a.similarBlockCountForUI(r, b.ID)
					similar := iconButtonCompact(c, "shape-line", fmt.Sprintf("选择同类积木（%d）", n), "选中本画布中与当前积木同型号 / 同类型的全部积木").FillWidth()
					if similar.Clicked() {
						a.selectSimilarBlocksAction()
					}
				}
			}
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				dupLabel, delLabel := "复制代码块", "删除代码块"
				if a.selectedBlockCount() > 1 {
					dupLabel, delLabel = "复制所选", "删除所选"
				}
				dup := iconButtonCompact(c, "file-copy-line", dupLabel, "复制选中的代码块").Grow(1)
				if dup.Clicked() {
					a.duplicateSelectedBlock()
				}
				del := iconButtonCompact(c, "delete-bin-line", delLabel, "删除选中的代码块").Grow(1)
				if del.Clicked() {
					a.deleteSelectedBlock()
				}
			})
		})
		blockCard.ContextMenu(func(m *ui.Menu) {
			if menuItem(m, "map-pin-line", "定位并适应到该代码块").Chosen() {
				a.gotoBlock(r.ID, b.ID)
				a.requestFit()
			}
			if menuItem(m, "edit-line", "重命名显示名称…").Chosen() {
				a.openRenameDialog("block", b.ID, b.Label)
			}
			m.Separator()
			if menuItem(m, "file-copy-line", "复制积木标题").Chosen() {
				a.copyTextValue("积木标题", BlockLabel(b, a.proj))
			}
			if menuItem(m, "code-line", "复制积木类型标识").Chosen() {
				a.copyTextValue("积木类型标识", b.Type)
			}
			if menuItem(m, "clipboard-line", "复制全部参数").Chosen() {
				a.copyTextValue("积木参数", blockParamsSummary(b))
			}
			m.Separator()
			if menuItem(m, "file-copy-line", "复制所选代码块").Chosen() {
				a.duplicateSelectedBlock()
			}
			if menuItem(m, "stack-line", "保存为代码片段…").Chosen() {
				a.openSnippetSaveDialog()
			}
			if menuItem(m, "shape-line", "选择同类积木（Ctrl+Shift+K）").Chosen() {
				a.selectSimilarBlocksAction()
			}
			if a.selectedBlockCount() > 1 {
				if menuItem(m, "map-pin-line", "批量分配空闲引脚…").Chosen() {
					a.openBatchPinDialog()
				}
				if menuItem(m, "equalizer-line", "批量设置公共参数…").Chosen() {
					a.openBatchParamDialog()
				}
			}
			if a.selectedBlockCount() == 1 && blockIsWireable(b) {
				if menuItem(m, "flow-chart", "在所选后接一个积木…（自动接线）").Chosen() {
					a.openQuickInsertPaletteAfterBlock(b.ID)
				}
			}
			if a.selectedBlockCount() == 1 && blockIsBridgeable(r, b.ID) {
				if menuItem(m, "git-commit-line", "删除所选并自动接回连线").Chosen() {
					a.deleteSelectedWithBridge()
				}
			}
			if menuItem(m, "delete-bin-line", "删除所选代码块").Danger().Chosen() {
				a.deleteSelectedBlock()
			}
		})
		return
	}
	if a.selectedEdgeCount() > 0 {
		route := a.currentRoutine()
		if route == nil {
			return
		}
		nEdges := len(a.selectedEdgeIDsInOrder())
		focusID := a.selectedEdgeID
		if focusID == "" {
			for _, e := range route.Edges {
				if a.isEdgeSelected(e.ID) {
					focusID = e.ID
					break
				}
			}
		}
		for _, e := range route.Edges {
			if e.ID != focusID {
				continue
			}
			fb, tb := route.BlockByID(e.From), route.BlockByID(e.To)
			fromName, toName := "?", "?"
			if fb != nil {
				fromName = BlockLabel(fb, a.proj)
			}
			if tb != nil {
				toName = BlockLabel(tb, a.proj)
			}
			edgeTitle := "已选中连线"
			delLabel := "删除这条连线"
			if nEdges > 1 {
				edgeTitle = fmt.Sprintf("已选中 %d 条连线", nEdges)
				delLabel = fmt.Sprintf("删除这 %d 条连线（保留代码块）", nEdges)
			}
			edgeCard := ui.Column(c).FillWidth().Gap(8).Padding(10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("git-commit-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
					textT(c, edgeTitle).FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
				})
				textT(c, fromName+"  ·["+e.FromPort+"]→  "+toName+"  ·["+e.ToPort+"]").FontSize(11.5).TextColor(p.Text2).Wrap()
				if nEdges == 1 && !a.isSimpleMode() {
					insert := primaryIconButton(c, "add-line", "在连线中插入积木…", "在两端积木之间插入新积木并自动接线").FillWidth()
					if insert.Clicked() {
						a.openQuickInsertPaletteForEdge(e.ID)
					}
				}
				del := iconButtonCompact(c, "delete-bin-line", delLabel, "删除选中的连线，不删除代码块").FillWidth()
				if del.Clicked() {
					a.deleteSelectedEdges()
				}
			})
			edgeInfo := fmt.Sprintf("%s [%s] → %s [%s]", fromName, e.FromPort, toName, e.ToPort)
			edgeCard.ContextMenu(func(m *ui.Menu) {
				if menuItem(m, "clipboard-line", "复制连线信息").Chosen() {
					a.copyTextValue("连线信息", edgeInfo)
				}
				if fb != nil {
					if menuItem(m, "map-pin-line", "定位到起点代码块").Chosen() {
						a.gotoBlock(route.ID, fb.ID)
					}
				}
				if tb != nil {
					if menuItem(m, "map-pin-line", "定位到终点代码块").Chosen() {
						a.gotoBlock(route.ID, tb.ID)
					}
				}
				if nEdges == 1 {
					if menuItem(m, "add-line", "在连线中插入积木…（自动接线）").Chosen() {
						a.openQuickInsertPaletteForEdge(e.ID)
					}
				}
				m.Separator()
				if menuItem(m, "delete-bin-line", "删除这条连线").Danger().Chosen() {
					a.deleteSelectedEdge()
				}
			})
			return
		}
	}

	// No selection: show current routine and project summary.
	route := a.currentRoutine()
	routeCard := ui.Column(c).FillWidth().Gap(7).Padding(10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("layout-grid-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "当前画布").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
			if route.Imported {
				badge(c, p, "导入函数", p.Warn, p.WarnSoft)
			} else if route.ID == a.proj.MainRoutine {
				badge(c, p, "主程序", p.Success, p.SuccessSoft)
			} else {
				badge(c, p, "子程序", p.Accent, p.AccentSoft)
			}
		})
		textT(c, route.Name).FontSize(13).TextColor(p.Text).SingleLine()
		if a.uiMode == uiModePro {
			if sig := strings.TrimSpace(route.Signature); sig != "" {
				textT(c, "函数签名："+sig).Font(monoFont).FontSize(10.4).TextColor(p.Text2).Wrap()
			} else if route.ID == a.proj.MainRoutine {
				textT(c, "函数签名：int main(void)").Font(monoFont).FontSize(10.4).TextColor(p.Text2).Wrap()
			}
			textT(c, fmt.Sprintf("%d 个代码块 · %d 条连线", len(route.Blocks), len(route.Edges))).FontSize(11).TextColor(p.Text3).SingleLine()
		} else {
			if len(route.Blocks) == 0 {
				textT(c, "从左侧把积木拖到这里，或点右下角 AI 生成").FontSize(11).TextColor(p.Text3).Wrap()
			} else {
				textT(c, "点击画布中的积木，可在这里修改它的参数").FontSize(11).TextColor(p.Text3).Wrap()
			}
		}
		if route.SourceRef != "" && a.uiMode == uiModePro {
			textT(c, "来源："+route.SourceRef).FontSize(10.8).TextColor(p.Text3).Wrap()
			src := iconButtonCompact(c, "file-code-line", "查看原函数源码", "打开该子程序对应的原始 C 源码文件")
			if src.Clicked() {
				base := strings.Split(route.SourceRef, ":")[0]
				a.leftTab = 2
				if base != "" {
					if _, ok := a.proj.ImportedFiles[base]; ok {
						a.openSourceFile(base)
					} else {
						for pth := range a.proj.ImportedFiles {
							if strings.HasSuffix(strings.ReplaceAll(pth, "\\", "/"), "/"+base) || pth == base {
								a.openSourceFile(pth)
								break
							}
						}
					}
				}
			}
		}
	})
	routeCard.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "layout-grid-line", "打开可视化画布").Chosen() {
			a.centerTab = 0
		}
		if menuItem(m, "edit-line", "重命名画布…").Chosen() {
			a.openRenameDialog("routine", route.ID, route.Name)
		}
		if menuItem(m, "flow-chart", "自动布局当前画布").Chosen() {
			a.autoLayoutAction()
		}
		if menuItem(m, "fullscreen-line", "适应画布").Chosen() {
			a.requestFit()
		}
		m.Separator()
		if menuItem(m, "clipboard-line", "复制画布摘要").Chosen() {
			a.copyTextValue("画布摘要", fmt.Sprintf("%s · %d 个代码块 · %d 条连线 · %s", route.Name, len(route.Blocks), len(route.Edges), a.proj.Chip))
		}
		if route.SourceRef != "" {
			if menuItem(m, "file-code-line", "查看原函数源码").Chosen() {
				a.openRoutineSource(route)
			}
		}
	})
	if a.uiMode != uiModePro {
		return
	}
	chip := ChipByName(a.proj.Chip)
	if chip == nil {
		return
	}
	infoCard := ui.Column(c).FillWidth().Gap(5).Padding(10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("information-line")).FontSize(15).TextColor(p.Text3).Shrink(0)
			textT(c, "工程信息").FontSize(12).Bold().TextColor(p.Text2).Grow(1).SingleLine()
		})
		kvRow(c, p, "工程名", a.proj.Name)
		kvRow(c, p, "目标芯片", chip.Name)
		sdkInfo := chipSDKSummaryFastForChip(chip)
		if sdkInfo.OK {
			kvRow(c, p, "设备支持包", sdkInfo.PackName)
		} else {
			kvRow(c, p, "设备支持包", "标准设备支持")
		}
		kvRow(c, p, "内核 / 封装", chip.Core+" · "+chip.Package)
		kvRow(c, p, "存储", fmt.Sprintf("%dKB Flash · %dKB RAM", chip.FlashKB, chip.RAMKB))
		kvRow(c, p, "画布 / 代码块", fmt.Sprintf("%d 个画布 · %d 个块", len(a.proj.Routines), a.proj.TotalBlocks()))
		kvRow(c, p, "源码文件", fmt.Sprintf("%d 个", len(a.sourcePathsForUI())))
		if a.proj.ImportedFrom != "" {
			textT(c, "导入源："+a.proj.ImportedFrom).FontSize(10.5).TextColor(p.Text4).Wrap()
		}
	})
	infoCard.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "settings-3-line", "打开工程设置…").Disabled(a.dialogBusy).Chosen() {
			a.openSettingsDialog()
		}
		if menuItem(m, "cpu-line", "打开芯片选择器…").Disabled(a.dialogBusy).Chosen() {
			a.openChipPicker("toolbar")
		}
		if menuItem(m, "map-pin-line", "打开引脚图…").Chosen() {
			a.openPinout("")
		}
		m.Separator()
		if menuItem(m, "file-copy-line", "复制工程名").Chosen() {
			a.copyTextValue("工程名", a.proj.Name)
		}
		if menuItem(m, "cpu-line", "复制芯片型号").Chosen() {
			a.copyTextValue("芯片型号", a.proj.Chip)
		}
		if menuItem(m, "clipboard-line", "复制工程摘要").Chosen() {
			a.copyTextValue("工程摘要", fmt.Sprintf("%s · %s · %s · %dKB Flash / %dKB RAM", a.proj.Name, chip.Name, chip.Core, chip.FlashKB, chip.RAMKB))
		}
	})
}

func kvRow(c *ui.Context, p palette, k, v string) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		textT(c, k).FontSize(10.8).TextColor(p.Text3).Width(94).SingleLine()
		textT(c, v).FontSize(11).TextColor(p.Text2).Grow(1).SingleLine()
	})
}

func (a *App) pinUsageSection(c *ui.Context, p palette) {
	uses := a.pinUsesForUI()
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("map-pin-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		textT(c, "引脚占用").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		textT(c, fmt.Sprintf("%d 处", len(uses))).FontSize(10.5).TextColor(p.Text3).SingleLine()
	})
	a.pinUsageListWithUses(c, p, uses)
}

// pinUsageList renders only the pin occupancy rows, used by the desktop
// right-panel tab that already provides the tab label and count.
func (a *App) pinUsageList(c *ui.Context, p palette) {
	a.pinUsageListWithUses(c, p, a.pinUsesForUI())
}

func (a *App) renderPinUsageRow(c *ui.Context, p palette, use PinUse) {
	row := ui.ButtonBase(c).FillWidth().Height(32).Shrink(0).Padding(4, 6).Gap(8).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("点击定位到「" + use.RoutineName + " / " + use.BlockLabel + "」")
	hoverBg(row, p.Hover, 6)
	if row.Clicked() {
		a.gotoBlock(use.RoutineID, use.BlockID)
	}
	row = row.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "map-pin-line", "定位到代码块").Chosen() {
			a.gotoBlock(use.RoutineID, use.BlockID)
		}
		m.Separator()
		if menuItem(m, "clipboard-line", "复制引脚名").Chosen() {
			a.copyTextValue("引脚名", use.Pin)
		}
		if menuItem(m, "file-copy-line", "复制占用描述").Chosen() {
			a.copyTextValue("引脚占用描述", fmt.Sprintf("%s · %s · %s / %s", use.Pin, use.Role, use.RoutineName, use.BlockLabel))
		}
	})
	row.Children(func() {
		textT(c, use.Pin).Font(monoFont).FontSize(11).Bold().TextColor(p.Accent).Width(62).SingleLine()
		ui.Column(c).Grow(1).Gap(0).Children(func() {
			textT(c, use.Role).FontSize(11).TextColor(p.Text2).SingleLine()
			textT(c, use.RoutineName+" · "+use.BlockLabel).FontSize(9.8).TextColor(p.Text3).SingleLine()
		})
	})
}

func (a *App) pinUsageVirtualList(c *ui.Context, p palette) {
	uses := a.pinUsesForUI()
	if len(uses) == 0 {
		ui.Column(c).Grow(1).FillWidth().Padding(10).Children(func() {
			textT(c, "暂无引脚占用").FontSize(11).TextColor(p.Text3).SingleLine()
		})
		return
	}
	a.pinUseListState.Key = func(i int) any {
		u := uses[i]
		return u.RoutineID + ":" + u.BlockID + ":" + u.Pin + ":" + u.Role
	}
	a.pinUseListState.Label = func(i int) string { return uses[i].Pin + " " + uses[i].Role }
	ui.List(c.Key("pin-usage-list"), &a.pinUseListState, len(uses), func(i int) {
		a.renderPinUsageRow(c, p, uses[i])
	}).Grow(1).FillWidth().Gap(3).Padding(10)
}

func (a *App) pinUsageListWithUses(c *ui.Context, p palette, uses []PinUse) {
	if len(uses) == 0 {
		textT(c, "暂无引脚占用").FontSize(11).TextColor(p.Text3).SingleLine()
		return
	}
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		for _, u := range uses {
			a.renderPinUsageRow(c, p, u)
		}
	})
}

func (a *App) issueSection(c *ui.Context, p palette) {
	issues := a.projectIssuesForUI()
	if len(issues) == 0 {
		return
	}
	var errs, warns, infos, fixable int
	if a.issueStatsProj != a.proj || a.issueStatsRev != a.projectRev {
		for _, is := range issues {
			switch is.Severity {
			case "error":
				errs++
			case "warn":
				warns++
			default:
				infos++
			}
			if issueHasAutoFix(is) {
				fixable++
			}
		}
		a.issueStatsProj = a.proj
		a.issueStatsRev = a.projectRev
		a.issueStatsErrs, a.issueStatsWarns, a.issueStatsInfos, a.issueStatsFixable = errs, warns, infos, fixable
	} else {
		errs, warns, infos, fixable = a.issueStatsErrs, a.issueStatsWarns, a.issueStatsInfos, a.issueStatsFixable
	}
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("shield-check-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		textT(c, "修复建议").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		reviewBtn := iconButton(c, "shield-check-line", "安全审查", "扫描引脚约束、5V/ADC 裕量、总线冲突、功率驱动与供电预算")
		if reviewBtn.Clicked() {
			a.openHardwareReview()
		}
		if fixable > 0 {
			fixAllBtn := buttonT(c, "").Gap(4).Padding(3, 7).Radius(6).FontSize(10.5).Background(p.AccentSoft).TextColor(p.Accent).Cursor(ui.CursorPointer).Tooltip(T("自动补齐初始化/字库、串联断链并迁移冲突引脚，不删除积木"))
			if fixAllBtn.Clicked() {
				a.autoFixAllProjectIssues()
			}
			fixAllBtn.Children(func() {
				ui.Icon(c, remixIcon("magic-line")).FontSize(12).TextColor(p.Accent).Shrink(0)
				textT(c, "一键修复").FontSize(10.5).TextColor(p.Accent).SingleLine()
			})
		}
		if errs > 0 {
			iconBadge(c, "error-warning-line", fmt.Sprintf("错误 %d", errs), p.Danger, p.DangerSoft)
		}
		if warns > 0 {
			iconBadge(c, "error-warning-line", fmt.Sprintf("警告 %d", warns), p.Warn, p.WarnSoft)
		}
		if infos > 0 {
			iconBadge(c, "information-line", fmt.Sprintf("建议 %d", infos), p.Accent, p.AccentSoft)
		}
	})
	// Keep the health panel calm on large projects: show the most important
	// few issues first and load the rest on demand. Building two dozen issue
	// cards (with wrapped text, badges and fix buttons) on every frame was a
	// measurable chunk of idle frame time for large graphs.
	const issueDefaultPage = 8
	shown := a.issueShown
	if shown <= 0 {
		shown = issueDefaultPage
	}
	if shown > len(issues) {
		shown = len(issues)
	}
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		for _, issue := range issues[:shown] {
			iss := issue
			bg := p.Surface2
			border := p.Border
			fg := p.Text3
			tag := issueTag(iss)
			if iss.Severity == "error" {
				bg = p.DangerSoft
				border = alphaColor(p.Danger, 0.45)
				fg = p.Danger
			} else if iss.Severity == "warn" {
				bg = p.WarnSoft
				border = alphaColor(p.Warn, 0.4)
				fg = p.Warn
			} else {
				bg = p.AccentSoft
				border = alphaColor(p.Accent, 0.28)
				fg = p.Accent
			}
			issueCard := ui.Column(c).FillWidth().Gap(6).Padding(8).Radius(8).Background(bg).Border(1, border).Children(func() {
				issueIcon := "information-line"
				if iss.Severity == "error" || iss.Severity == "warn" {
					issueIcon = "error-warning-line"
				}
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon(issueIcon)).FontSize(12.5).TextColor(fg).Shrink(0)
					textT(c, tag).FontSize(10).Bold().TextColor(fg).Shrink(0).SingleLine()
					if strings.HasPrefix(iss.Message, "引脚 ") {
						pinBtn := buttonT(c, "").Padding(2, 6).Radius(5).Cursor(ui.CursorPointer).Tooltip(T("在引脚图中定位")).Children(func() {
							ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, remixIcon("map-pin-line")).FontSize(11).Shrink(0)
								textT(c, "看引脚图").FontSize(10).SingleLine()
							})
						})
						if pinBtn.Clicked() {
							fields := strings.Fields(iss.Message)
							pin := ""
							if len(fields) >= 2 {
								pin = fields[1]
							}
							a.openPinout(pin)
						}
					}
				})
				textT(c, iss.Message).FontSize(11.3).TextColor(p.Text).Wrap()
				if len(iss.Fixes) > 0 {
					for _, fix := range iss.Fixes {
						fix := fix
						fgFix := p.Accent
						if fix.Delete {
							fgFix = p.Danger
						}
						fb := ui.ButtonBase(c).FillWidth().Padding(5, 8).Gap(6).Radius(6).AlignItems(ui.Center).Background(p.Surface).Border(1, p.BorderStrong).Cursor(ui.CursorPointer).Tooltip(fix.Label)
						if fb.Hovered() {
							fb = fb.Background(p.AccentSoft).Border(1, p.Accent)
						}
						if fb.Clicked() {
							a.applyFix(fix)
						}
						fb.Children(func() {
							ui.Icon(c, remixIcon("tools-line")).FontSize(11.5).TextColor(fgFix).Shrink(0)
							textT(c, fix.Label).FontSize(11.2).TextColor(p.Text2).Grow(1).SingleLine()
						})
					}
				}
			})
			issueCard.ContextMenu(func(m *ui.Menu) {
				if menuItem(m, "clipboard-line", "复制问题与修复方案").Chosen() {
					text := "[" + tag + "] " + iss.Message
					for _, fix := range iss.Fixes {
						text += "\n- " + fix.Label
					}
					a.copyTextValue("问题与修复方案", text)
				}
				if len(iss.Fixes) > 0 {
					first := iss.Fixes[0]
					iconName := "tools-line"
					if first.Delete {
						iconName = "delete-bin-line"
					}
					if menuItem(m, iconName, "应用修复："+first.Label).Chosen() {
						a.applyFix(first)
					}
				}
				if strings.HasPrefix(iss.Message, "引脚 ") {
					fields := strings.Fields(iss.Message)
					if len(fields) >= 2 {
						pin := fields[1]
						if menuItem(m, "map-pin-line", "打开引脚图定位 "+pin).Chosen() {
							a.openPinout(pin)
						}
					}
				}
			})
		}
		if len(issues) > shown {
			rem := len(issues) - shown
			moreBtn := iconButtonCompact(c, "arrow-down-s-line", fmt.Sprintf("展开更多建议（还有 %d 条）", rem), "展开后续体检建议").FillWidth()
			if moreBtn.Clicked() {
				a.issueShown = shown + 50
			}
		}
	})
}

func (a *App) aiWarningsSection(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("robot-2-line")).FontSize(15).TextColor(p.Warn).Shrink(0)
		textT(c, "上次 AI 生成提示").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		clear := iconButtonSmall(c, "close-line", "清除", "清除 AI 生成提示")
		if clear.Clicked() {
			a.aiWarnings = nil
		}
	})
	ui.Column(c).FillWidth().Gap(3).Padding(8, 10).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
		for _, w := range a.aiWarnings {
			textT(c, "• "+w).FontSize(10.8).TextColor(p.Text3).Wrap()
		}
	})
}

// ---- Status bar ----

func (a *App) statusBar(c *ui.Context, p palette) {
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
	ui.Row(c).FillWidth().Height(28).Shrink(0).Padding(0, 12).Gap(12).AlignItems(ui.Center).Background(p.Surface).Children(func() {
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
			loadingSpinner(c, col, 14, "正在处理："+a.busyText)
		} else {
			ui.Icon(c, remixIcon(statusIcon)).FontSize(13).TextColor(col).Shrink(0)
		}
		msg := a.status
		if a.busyText != "" {
			msg = a.busyText
		}
		textT(c, msg).FontSize(11).TextColor(p.Text2).Grow(1).SingleLine().Tooltip(msg).ContentTransition(statusContentTransition())
		if a.autoSaveNotice != "" {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("history-line")).FontSize(12.5).TextColor(p.Accent).Shrink(0)
				textT(c, a.autoSaveNotice).FontSize(10.5).Bold().TextColor(p.Accent).SingleLine()
			})
		}
		if !a.isSimpleMode() {
			if a.projectDirty {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon("error-warning-line")).FontSize(12.5).TextColor(p.Warn).Shrink(0)
					textT(c, "未保存 · Ctrl+S 保存").FontSize(10.5).Bold().TextColor(p.Warn).SingleLine()
				})
			} else if strings.TrimSpace(a.projectPath) != "" {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon("check-line")).FontSize(12.5).TextColor(p.Success).Shrink(0)
					textT(c, "已保存").FontSize(10.5).TextColor(p.Success).SingleLine().Tooltip(a.projectPath)
				})
			} else {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon("file-text-line")).FontSize(12.5).TextColor(p.Text4).Shrink(0)
					textT(c, "示例工程").FontSize(10.5).TextColor(p.Text4).SingleLine().Tooltip(T("Ctrl+S 保存为 .tilemcu"))
				})
			}
		} else if a.projectDirty {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				textT(c, "● 未保存").FontSize(10.5).Bold().TextColor(p.Warn).SingleLine().Tooltip(T("Ctrl+S 保存"))
			})
		}
		if a.uiMode == uiModePro {
			totalEdges := 0
			for _, r := range a.proj.Routines {
				totalEdges += len(r.Edges)
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("cpu-line")).FontSize(12.5).TextColor(p.Text3).Shrink(0)
				textT(c, fmt.Sprintf("芯片 %s · %d 画布 · %d 块 · %d 连线", a.proj.Chip, len(a.proj.Routines), a.proj.TotalBlocks(), totalEdges)).FontSize(10.5).TextColor(p.Text3).SingleLine()
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("zoom-in-line")).FontSize(12.5).TextColor(p.Text3).Shrink(0)
				textT(c, fmt.Sprintf("缩放 %d%%", int(a.zoom*100+0.5))).FontSize(10.5).TextColor(p.Text3).SingleLine().ContentTransition(numberContentTransition())
			})
			if a.proj.ImportedFrom != "" {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon("folder-open-line")).FontSize(12.5).TextColor(p.Warn).Shrink(0)
					textT(c, "含原工程源码").FontSize(10.5).TextColor(p.Warn).SingleLine()
				})
			}
		}
	})
}

// ---- Action helpers ----

func (a *App) addRoutineAction() {
	n := 1
	for {
		name := fmt.Sprintf("子程序%d", n)
		exists := false
		for _, r := range a.proj.Routines {
			if r.Name == name {
				exists = true
				break
			}
		}
		if !exists {
			a.pushUndo()
			id := fmt.Sprintf("routine_%d", len(a.proj.Routines)+1)
			for a.proj.RoutineByID(id) != nil {
				id += "_x"
			}
			nr := &Routine{ID: id, Name: name, Blocks: []*Block{}, Edges: []Edge{}}
			a.proj.Routines = append(a.proj.Routines, nr)
			a.curRoutineID = nr.ID
			a.clearSelection()
			a.pendingFit = true
			a.syncEditors()
			a.editSessionActive = false
			a.status = "已新建子程序画布：" + name
			return
		}
		n++
	}
}

func (a *App) deleteRoutineAction(id string) {
	if id == a.proj.MainRoutine || a.proj.RoutineByID(id) == nil {
		return
	}
	var target *Routine
	for _, r := range a.proj.Routines {
		if r.ID == id {
			target = r
			break
		}
	}
	if target == nil {
		return
	}
	name := target.Name
	a.pushUndo()
	out := make([]*Routine, 0, len(a.proj.Routines)-1)
	for _, r := range a.proj.Routines {
		if r.ID != id {
			out = append(out, r)
		}
	}
	a.proj.Routines = out
	// Remove call blocks pointing to the deleted routine.
	for _, r := range a.proj.Routines {
		for _, b := range r.Blocks {
			if b.Type == "call.routine" && b.Params["routine"] == id {
				b.Params["routine"] = ""
			}
		}
	}
	if a.curRoutineID == id {
		a.curRoutineID = a.proj.MainRoutine
		a.clearSelection()
		a.pendingFit = true
	}
	a.syncEditors()
	a.editSessionActive = false
	a.status = "已删除子程序画布：" + name
}

func (a *App) gotoBlock(routineID, blockID string) {
	if a.proj.RoutineByID(routineID) == nil {
		return
	}
	if a.curRoutineID != routineID {
		a.curRoutineID = routineID
		a.syncEditors()
		a.pendingFit = true
	}
	a.centerTab = 0
	a.selectBlock(blockID)
	if b, _ := a.selectedBlock(); b != nil {
		a.status = "已定位代码块：" + BlockLabel(b, a.proj)
	}
}
