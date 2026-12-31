package main

import (
	"fmt"
	"path/filepath"
	"sort"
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
	c.SetTheme(p.uiTheme())
	c.SetMenuPresentation(ui.PopoverMenus)

	if a.pendingToast != "" {
		msg := a.pendingToast
		a.pendingToast = ""
		c.Toast(msg)
	}

	// Global shortcuts.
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
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyM) && !a.anyModalOpen() {
		a.openSerialDialog()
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
	}

	root := ui.Column(c).Fill().Background(p.Bg).Font(uiFont).FontSize(13).TextColor(p.Text)
	root.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if d := a.paletteDrag; d != nil && d.Moved {
			label := fitRunes(d.Label, 18)
			w := float32(len([]rune(label)))*12.5 + 34
			dr := ui.Rect{X: d.WinX + 14, Y: d.WinY + 12, W: w, H: 34}
			pt.Shadow(dr, 8, 0, 6, 16, 0, ui.RGBA(0, 0, 0, 0.32))
			pt.Fill(dr, p.Accent, 8)
			pt.Text(dr.X+14, dr.Y+8, label, 12, ui.Hex("#ffffff"))
		}
	})
	root.Children(func() {
		a.header(c, p)
		if a.busyText != "" {
			ui.Row(c).FillWidth().Height(28).Shrink(0).Padding(0, 14).Gap(8).AlignItems(ui.Center).Background(p.AccentSoft).Children(func() {
				ui.Box(c).Width(7).Height(7).Radius(4).Background(p.Accent)
				ui.Text(c, a.busyText).FontSize(11.5).TextColor(p.Accent).SingleLine().Grow(1)
				ui.Text(c, "请稍候…").FontSize(11).TextColor(p.Text3).SingleLine()
			})
		}
		// Body: left palette / center workspace / right inspector.
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			a.leftSidebar(c, p)
			ui.Box(c).Width(1).FillHeight().Background(p.Border)
			a.centerArea(c, p)
			ui.Box(c).Width(1).FillHeight().Background(p.Border)
			a.rightPanel(c, p)
		})
		a.statusBar(c, p)
	})

	a.pinoutDialog(c, p)
	a.sourceDialog(c, p)
	a.guideDialog(c, p)
	a.settingsDialog(c, p)
	a.templateDialog(c, p)
	a.versionDialog(c, p)
	a.compileDialog(c, p)
	a.exportDialog(c, p)
	a.unsavedDialog(c, p)
	a.chipPickerDialog(c, p)
	a.renameDialog(c, p)
	a.aiSettingsDialog(c, p)
	a.searchDialog(c, p)
	a.commandPaletteDialog(c, p)
	a.flashDialog(c, p)
	a.serialDialog(c, p)
}

// ---- Header ----

func (a *App) header(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Height(50).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.Surface).Children(func() {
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
				Tooltip("TileMCU · 右键查看快捷菜单")
		} else {
			brandIcon = ui.Box(c).Width(32).Height(32).Radius(8).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, "T").FontSize(16).Bold().TextColor(ui.Hex("#ffffff"))
			})
		}
		brandIcon = brandIcon.ContextMenu(brandMenu)
		titleCol := ui.Column(c).Gap(0).Shrink(0).ContextMenu(brandMenu).Children(func() {
			ui.Text(c, "TileMCU").FontSize(14).Bold().TextColor(p.Text).SingleLine()
			ui.Text(c, "图形化 MCU 开发 · 上手指南").FontSize(9.5).TextColor(p.Text3).SingleLine()
		})
		_ = titleCol

		nameInput := ui.TextInput(c, &a.projectNameEdit).Width(190).FontSize(12).Label("工程名称")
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
		if a.projectDirty {
			badge(c, p, "● 未保存", p.Warn, p.WarnSoft)
		}

		chipCount := CatalogChipCount()
		chipTip := fmt.Sprintf("目标芯片：%s\n点击打开芯片选择器：共 %d 款芯片，支持搜索与按厂商 / 内核 / 系列分类筛选", a.proj.Chip, chipCount)
		chipBtn := iconButton(c, "cpu-line", "芯片 · "+fitRunes(a.proj.Chip, 18)+"  ▾", chipTip)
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

		ui.Box(c).Grow(1)

		undoBtn := iconOnlyButton(c, "arrow-go-back-line", "撤销上一步（Ctrl+Z）")
		if len(a.undo) == 0 {
			undoBtn = undoBtn.Disabled(true)
		}
		if undoBtn.Clicked() {
			a.undoAction()
		}
		redoBtn := iconOnlyButton(c, "arrow-go-forward-line", "重做（Ctrl+Shift+Z / Ctrl+Y）")
		if len(a.redo) == 0 {
			redoBtn = redoBtn.Disabled(true)
		}
		if redoBtn.Clicked() {
			a.redoAction()
		}

		a.projectMenu(c)
		impFile := iconButton(c, "file-upload-line", "导入", "文件级导入：选择单个 .c/.h 文件，解析为可视化块与原生 C 代码块")
		if impFile.Clicked() && !a.dialogBusy {
			a.startImportFile()
		}
		aiSetBtn := iconButton(c, "robot-2-line", "AI 设置", "AI API 设置：接口地址 / 模型 / API Key（对话式 AI 助手使用真实大模型；设置保存在本机）")
		if aiSetBtn.Clicked() {
			a.openAISettingsDialog()
		}
		settingsBtn := iconOnlyButton(c, "settings-3-line", "工程设置：芯片、目标平台、工具链、优化等级、宏、头文件路径、链接脚本与启动文件")
		if settingsBtn.Clicked() {
			a.openSettingsDialog()
		}
		compileBtn := iconButton(c, "terminal-box-line", "编译", "编译固件：在临时沙箱构建并输出可烧录的 .elf/.bin/.hex 到固件目录，不会改动导出目录和源码")
		if compileBtn.Clicked() && !a.dialogBusy {
			a.startCompile()
		}
		compileBtn = compileBtn.ContextMenu(func(m *ui.Menu) {
			if menuItem(m, "terminal-box-line", "编译固件（输出 .elf/.bin/.hex）").Disabled(a.dialogBusy).Chosen() {
				a.startCompile()
			}
			if menuItem(m, "lightbulb-flash-line", "烧录固件（使用上次编译产物）…").Chosen() {
				a.openFlashDialog()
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
		expTip := "导出完整可编译 C 工程（Ctrl+E）；首次点击可选择目标平台与目录"
		if strings.TrimSpace(a.proj.ExportDir) != "" {
			expTip = "一键更新上次导出目录：" + a.proj.ExportDir + "（目标：" + ExportTargetLabel(EffectiveExportTarget(a.proj)) + "，Ctrl+E）。点击右侧 ▾ 可切换目标或目录"
		}
		exp := iconButton(c, "export-line", "导出", expTip)
		if exp.Clicked() && !a.dialogBusy {
			a.startExport()
		}
		expCfg := iconOnlyButton(c, "arrow-down-s-line", "导出设置：选择导出目标（Keil / CMake / 裸机 Makefile）与导出目录")
		if expCfg.Clicked() && !a.dialogBusy {
			a.openExportDialog()
		}
		expMenu := func(m *ui.Menu) {
			if menuItem(m, "export-line", "一键更新导出（"+ExportTargetLabel(EffectiveExportTarget(a.proj))+"）").Disabled(a.dialogBusy).Chosen() {
				a.startExport()
			}
			if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
				a.openExportDialog()
			}
			m.Separator()
			if menuItem(m, "folder-3-line", "复制上次导出目录").Disabled(strings.TrimSpace(a.proj.ExportDir) == "").Chosen() {
				a.copyTextValue("导出目录", a.proj.ExportDir)
			}
		}
		exp = exp.ContextMenu(expMenu)
		expCfg = expCfg.ContextMenu(expMenu)
		pinBtn := iconOnlyButton(c, "map-pin-line", "引脚图：查看芯片引脚图、占用情况并一键修复冲突")
		if pinBtn.Clicked() {
			a.openPinout("")
		}
		guideBtn := iconOnlyButton(c, "book-open-line", "上手指南：查看软件使用指南")
		if guideBtn.Clicked() {
			a.guideOpen = true
		}
		themeIcon, themeTip := "moon-line", "当前浅色主题 · 点击切换深色"
		if a.themeDark {
			themeIcon, themeTip = "sun-line", "当前深色主题 · 点击切换浅色"
		}
		themeBtn := iconOnlyButton(c, themeIcon, themeTip)
		if themeBtn.Clicked() {
			a.themeDark = !a.themeDark
		}
		themeBtn = themeBtn.ContextMenu(func(m *ui.Menu) {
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
	})
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
}

// routineInfoBar renders a slim strip above the canvas so every main/subroutine
// canvas visibly carries its C signature, source file:line and file-scope
// declaration summary (headers / macros / typedefs / globals / prototypes).
func (a *App) routineInfoBar(c *ui.Context, p palette) {
	r := a.currentRoutine()
	if r == nil {
		return
	}
	ctxInfo, srcFile := fileContextForRoutine(a.proj, r)
	sig := strings.TrimSpace(r.Signature)
	if sig == "" && r.ID == a.proj.MainRoutine {
		sig = "int main(void)"
	}
	if sig == "" {
		sig = r.Name + "()"
	}
	ui.Row(c).FillWidth().Height(26).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.Surface2).Children(func() {
		kind := "子程序"
		if r.ID == a.proj.MainRoutine {
			kind = "主程序"
		}
		ui.Icon(c, remixIcon("code-s-line")).FontSize(12).TextColor(p.Accent).Shrink(0)
		ui.Text(c, kind+"签名："+fitRunes(sig, 64)).Font(monoFont).FontSize(10.6).TextColor(p.Text2).Shrink(0).SingleLine().
			Tooltip("原始函数签名：" + sig)
		if r.SourceRef != "" {
			ui.Text(c, "· 来源 "+fitRunes(r.SourceRef, 46)).Font(monoFont).FontSize(10.5).TextColor(p.Text3).Shrink(0).SingleLine().
				Tooltip("源码位置（文件:行）：" + r.SourceRef)
		}
		if ctxInfo != nil && ctxInfo.SymbolCount() > 0 {
			summary := fmt.Sprintf("· %s：头文件 %d / 宏 %d / 类型 %d / 全局变量 %d / 原型 %d",
				fitRunes(srcFile, 28), len(ctxInfo.Includes), len(ctxInfo.Macros), len(ctxInfo.Typedefs), len(ctxInfo.Globals), len(ctxInfo.Prototypes))
			ui.Text(c, fitRunes(summary, 96)).FontSize(10.2).TextColor(p.Text3).Grow(1).SingleLine().
				Tooltip("该源文件作用域声明统计：头文件 " + itoa(len(ctxInfo.Includes)) + "，宏 " + itoa(len(ctxInfo.Macros)) + "，类型 " + itoa(len(ctxInfo.Typedefs)) + "，全局变量 " + itoa(len(ctxInfo.Globals)) + "，函数原型 " + itoa(len(ctxInfo.Prototypes)))
		} else {
			ui.Box(c).Grow(1)
		}
	})
}

// ---- Left sidebar ----

func (a *App) leftSidebar(c *ui.Context, p palette) {
	srcCount := len(a.sourcePathsForUI())
	ui.Column(c).Width(284).FillHeight().Shrink(0).Background(p.Surface).Padding(10).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(4).Children(func() {
			tabs := []struct {
				idx         int
				icon, label string
			}{
				{0, "dashboard-line", "积木"},
				{1, "function-line", fmt.Sprintf("子程序 %d", len(a.proj.Routines))},
				{2, "file-code-line", fmt.Sprintf("源码 %d", srcCount)},
			}
			for _, tb := range tabs {
				tb := tb
				active := a.leftTab == tb.idx
				btn := ui.ButtonBase(c).Grow(1).Height(30).Padding(3, 4).Gap(4).Radius(7).AlignItems(ui.Center).Justify(ui.Center).
					Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
				if active {
					btn = btn.Background(p.AccentSoft).Border(1, p.Accent)
				} else if btn.Hovered() {
					btn = btn.Background(p.Hover)
				}
				if btn.Clicked() {
					a.leftTab = tb.idx
				}
				btn.Children(func() {
					col := p.Text2
					if active {
						col = p.Accent
					}
					ui.Icon(c, remixIcon(tb.icon)).FontSize(13).Shrink(0).TextColor(col)
					ui.Text(c, tb.label).FontSize(10.6).TextColor(col).SingleLine()
				})
				btn = btn.ContextMenu(func(m *ui.Menu) {
					tabLabel := []string{"积木库", "子程序与函数画布", "源码文件"}[tb.idx]
					if menuItem(m, "layout-grid-line", "切换到「"+tabLabel+"」").Chosen() {
						a.leftTab = tb.idx
					}
					m.Separator()
					switch tb.idx {
					case 0:
						if menuItem(m, "close-circle-line", "清空积木搜索").Disabled(a.paletteSearch == "").Chosen() {
							a.paletteSearch = ""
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
			}
		})

		switch a.leftTab {
		case 0:
			a.paletteTab(c, p)
		case 1:
			a.routinesTab(c, p)
		default:
			a.sourcesTab(c, p)
		}
	})
}

func (a *App) paletteTab(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Height(32).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Icon(c, remixIcon("search-line")).FontSize(14).TextColor(p.Text3).Shrink(0)
		ui.TextInput(c, &a.paletteSearch).Grow(1).FontSize(12).Label("搜索积木").Placeholder("搜索积木 / 无线模块…")
		if a.paletteSearch != "" {
			clear := iconButtonSmall(c, "close-circle-line", "", "清空搜索")
			if clear.Clicked() {
				a.paletteSearch = ""
			}
		}
	})
	query := strings.ToLower(strings.TrimSpace(a.paletteSearch))
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		col := ui.Column(c).FillWidth().Gap(4).Padding(0, 2, 12, 2)
		col = col.Children(func() {
			if query != "" {
				shown := 0
				results := a.paletteSearchFor(query)
				modelResults := results.modelResults
				if len(modelResults) > 0 {
					sectionLabel(c, p, "stack-line", "型号专属积木 · 按型号命中", fmt.Sprintf("%d 个", len(modelResults)))
					for _, def := range modelResults {
						cat := "module:" + def.FamilyID
						sub := def.FamilyName + " · " + def.FamilyIface + " · " + def.Description
						if def.ModelKind == "component" {
							if cs := ComponentByID(def.FamilyID); cs != nil {
								cat = "component:" + cs.Group
							}
							sub = def.FamilyName + " · " + def.FamilyIface + " · 型号专属积木，固定型号 " + def.ModelName
						} else {
							sub = def.ModelVendor + " · " + def.FamilyIface + " · " + def.Description
						}
						a.paletteItem(c, p, def.Type, "", def.Name, sub, cat)
						shown++
					}
				}
				for _, def := range results.blocks {
					sub := def.Category + " · " + blockDescription(def)
					a.paletteItem(c, p, def.Type, "", def.Name, sub, def.Category)
					shown++
				}
				for _, m := range results.modules {
					a.paletteModelGroup(c, p, m)
					shown++
				}
				for _, cs := range results.components {
					a.paletteComponentItem(c, p, cs)
					shown++
				}
				if shown == 0 {
					emptyHint := "没有匹配的积木、模块或元器件。试试搜索“Ra-01”“E22-400T22S”“ESP-01S”“MQ-2”“DHT11”“HC-SR501”。"
					ui.Text(c, emptyHint).FontSize(11.5).TextColor(p.Text3).Wrap().Padding(6, 8)
				}
				return
			}
			atHint := "AT 指令工程完整链路：串口接收中断 / URC 监听 → AT 指令收发 → WiFi 连接 → TCP 连接/发送 → MQTT 发布；适用于 ESP8266 / ESP32 AT、NB-IoT、4G Cat.1、GSM、蓝牙 AT 与 LoRa 串口模组。"
			cats := []struct {
				title  string
				cat    string
				icon   string
				hint   string
				filter func(string) bool
			}{
				{CatBasic, CatBasic, "flow-chart", "", nil},
				{CatPeripheral, CatPeripheral, "cpu-line", "", func(t string) bool {
					return !isWirelessOpType(t) && !isATOpType(t) && !isComponentOpType(t)
				}},
				{"无线模块操作（LoRa / LoRaWAN / 监听 / 中断）", CatPeripheral, "radar-line", "LoRa / LoRaWAN 参数配置、进入接收、休眠、RSSI/SNR、入网、上下行收发，以及收到消息与模块中断回调；配合下方模组组件使用，可在属性面板切换同系列任意型号。", isWirelessOpType},
				{"串口接收中断与 AT 指令", CatPeripheral, "terminal-box-line", atHint, isATOpType},
				{"传感器与元器件通用操作", CatPeripheral, "sensor-line", "以下 4 个通用积木配合下方「传感器与元器件库」使用；选中积木后在右侧属性面板可切换器件并查看全部兼容型号。", isComponentOpType},
				{CatTool, CatTool, "tools-line", "", nil},
				{CatConfig, CatConfig, "settings-3-line", "", nil},
				{CatNative, CatNative, "braces-line", "", nil},
			}
			for _, cat := range cats {
				hasAny := false
				for _, def := range blockDefs {
					if !def.Hidden && def.Category == cat.cat && (cat.filter == nil || cat.filter(def.Type)) {
						hasAny = true
						break
					}
				}
				if !hasAny {
					continue
				}
				sectionLabel(c, p, cat.icon, cat.title, "")
				if cat.hint != "" {
					ui.Text(c, cat.hint).FontSize(10.3).TextColor(p.Text4).Wrap().Padding(2, 8, 4, 4)
				}
				for _, def := range blockDefs {
					if def.Hidden || def.Category != cat.cat || (cat.filter != nil && !cat.filter(def.Type)) {
						continue
					}
					sub := blockDescription(def)
					if isWirelessOpType(def.Type) {
						sub = "通用无线操作积木 · " + sub
					}
					a.paletteItem(c, p, def.Type, "", def.Name, sub, def.Category)
				}
			}
			// Multi-vendor wireless module library, every model expands to its own blocks.
			modCats := []string{"lora", "lora_uart", "lorawan", "wifi", "nbiot", "cat1", "gsm", "ble", "gnss", "g24", "rf433", "uwb"}
			modHints := map[string]string{
				"lora":      "SPI 接口（SX127x / SX126x / LLCC68 / RFM9x / E22 / DRF 等）：初始化后直接接「LoRa 参数配置 → 进入接收 / 发送 → 收到消息回调」，全部通过 SPI 寄存器与命令控制。",
				"lora_uart": "UART / AT 接口 LoRa 模组：通过串口 AT 指令配置频率、扩频因子、功率，支持收发、休眠与回调。",
				"lorawan":   "LoRaWAN 模组（Ra-08 / E220 / LM401 等）：参数配置 → OTAA/ABP 入网 → 上行发送 / 下行接收。",
				"wifi":      "乐鑫 / 安信可 ESP 系列 WiFi AT 模组：串口初始化 → AT 指令 / 连接热点 / TCP / MQTT / URC 监听。",
				"nbiot":     "移远 / 中移 / 芯讯通 / 有方 NB-IoT 模组：串口初始化 → AT 指令 / 注网 / TCP / MQTT / URC。",
				"cat1":      "4G Cat.1 模组：移远 / 合宙 / 中移 / 芯讯通，串口 AT 控制。",
				"gsm":       "GSM / GPRS 模组：SIMCom / 移远 / 合宙。",
				"ble":       "蓝牙串口 / BLE AT 模组：HC / JDY / DX 系列。",
				"gnss":      "GNSS 定位模组：u-blox / 中科微 / 移远 / BN 系列，NMEA 接收与配置。",
				"g24":       "2.4G SPI 模组（nRF24L01 / XL2400 / LT8920 / CC2500 / A7105 等）：SPI 寄存器配置与收发。",
				"rf433":     "RF433 无线串口模组：AT 指令与透传收发。",
				"uwb":       "UWB 模组：AT 测距与收发。",
			}
			visibleModules := ListModules()
			for _, cat := range modCats {
				mods := make([]ModuleSpec, 0)
				for _, m := range visibleModules {
					if m.Category == cat {
						mods = append(mods, m)
					}
				}
				if len(mods) == 0 {
					continue
				}
				badgeText := fmt.Sprintf("%d 款", len(mods))
				sectionLabel(c, p, moduleIconName(cat), ModuleCategoryLabel(cat)+" 模组 · 型号专属积木", badgeText)
				for _, m := range mods {
					a.paletteModelGroup(c, p, m)
				}
			}
			// Component / sensor / actuator / display library.
			components := ListComponents()
			if len(components) > 0 {
				sectionLabel(c, p, "sensor-line", "传感器与元器件库 · 按具体型号", fmt.Sprintf("%d 类 · 点开型号拿专属积木", len(components)))
				ui.Text(c, "每个元器件族都可展开：第一项为通用初始化，下面列出该族适用型号的专属积木（如「DHT11 读取温度」「MQ-2 读取气体浓度」「HC-SR501 人体感应」），支持按型号搜索。").FontSize(10.2).TextColor(p.Text4).Wrap().Padding(2, 8, 4, 2)
				groups := []string{}
				for _, group := range ComponentGroups() {
					for _, cs := range components {
						if cs.Group == group {
							groups = append(groups, group)
							break
						}
					}
				}
				for _, group := range groups {
					sectionLabel(c, p, componentGroupIconName(group), group, "")
					for _, cs := range components {
						if cs.Group != group {
							continue
						}
						a.paletteComponentFamily(c, p, cs)
					}
				}
			}
ui.Text(c, fmt.Sprintf("现有 %d 个多厂商无线模组（%d 个独立型号）、%d 类元器件/传感器与 %d 个型号专属积木，均支持搜索结果直达。", len(ListModules()), totalModelBlockModels(), len(components), ModelBlockCount())).FontSize(10.3).TextColor(p.Text4).Wrap().Padding(6, 6, 8, 6)
			
		})
		col = col.ContextMenu(func(m *ui.Menu) {
			if menuItem(m, "search-line", "聚焦搜索框并清空关键词").Disabled(a.paletteSearch == "").Chosen() {
				a.paletteSearch = ""
			}
			if menuItem(m, "arrow-up-s-line", "折叠已展开的型号 / 元器件分组").Disabled(a.paletteExpanded == "").Chosen() {
				a.paletteExpanded = ""
			}
			m.Separator()
			if menuItem(m, "book-open-line", "打开上手指南").Chosen() {
				a.guideOpen = true
			}
			if menuItem(m, "layout-grid-line", "打开可视化画布").Chosen() {
				a.centerTab = 0
			}
		})
	})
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
		ui.Text(c, title).FontSize(11).Bold().TextColor(p.Text3).SingleLine()
		if badge != "" {
			ui.Text(c, badge).FontSize(9.5).TextColor(p.Text4).Padding(1, 5).Radius(6).Background(p.Surface2).SingleLine()
		}
	})
}

func (a *App) paletteItem(c *ui.Context, p palette, kind, presetModule, label, sub, category string) {
	kindL, modL, labelL, catL := kind, presetModule, label, category
	accent := categoryColor(category, p)
	item := ui.ButtonBase(c).FillWidth().Height(44).Shrink(0).Padding(6, 8).Gap(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Tooltip(label + "\n" + sub + "\n点击添加到当前画布中心，或直接拖到画布指定位置")
	if item.Hovered() {
		item = item.Background(p.Hover)
	}
	// Capture the palette row origin while the element is alive this pass; input
	// callbacks run after the build and must not touch expired Elements.
	bx, by := item.LocalToWindow(0, 0)
	item = item.HandleInput(func(ev ui.InputEvent) bool {
		return a.paletteInput(bx, by, kindL, modL, labelL, catL, ev)
	})
	iconName := paletteIconName(kind, presetModule, category)
	item.Children(func() {
		ui.Box(c).Width(30).Height(30).Radius(8).Background(accent.Alpha(0.14)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon(iconName)).FontSize(16).TextColor(accent)
		})
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, labelL).FontSize(12.5).TextColor(p.Text).SingleLine()
			ui.Text(c, fitRunes(sub, 34)).FontSize(10.2).TextColor(p.Text3).SingleLine()
		})
		ui.Icon(c, remixIcon("add-line")).FontSize(14).TextColor(p.Text4).Shrink(0)
	})
	item = item.ContextMenu(func(m *ui.Menu) {
		a.paletteItemMenu(m, kindL, modL, labelL, sub, catL)
	})
}

func (a *App) paletteModuleItem(c *ui.Context, p palette, m ModuleSpec) {
	sub := fmt.Sprintf("%s · %s · %s", m.CategoryName, m.Interface, m.Summary)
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
	expanded := a.paletteExpanded == key
	accent := categoryColor(accentKey, p)
	row := ui.ButtonBase(c).FillWidth().Height(48).Shrink(0).Padding(6, 8).Gap(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).Border(1, p.Border).Background(p.Surface2)
	if expanded {
		row = row.Border(1, p.Accent).Background(p.AccentSoft)
	} else if row.Hovered() {
		row = row.Background(p.Hover)
	}
	if row.Clicked() {
		if expanded {
			a.paletteExpanded = ""
		} else {
			a.paletteExpanded = key
		}
	}
	row.Children(func() {
		ui.Box(c).Width(30).Height(30).Radius(8).Background(accent.Alpha(0.14)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon(iconName)).FontSize(16).TextColor(accent)
		})
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Text(c, fitRunes(title, 22)).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
				if badgeText != "" {
					ui.Text(c, badgeText).FontSize(9.5).TextColor(p.Text3).Padding(1, 5).Radius(6).Background(p.Surface).SingleLine()
				}
			})
			ui.Text(c, fitRunes(sub, 36)).FontSize(10.2).TextColor(p.Text3).SingleLine()
		})
		chevron := "arrow-down-s-line"
		if expanded {
			chevron = "arrow-up-s-line"
		}
		ui.Icon(c, remixIcon(chevron)).FontSize(16).TextColor(p.Text3).Shrink(0)
	})
	if extraMenu != nil {
		row = row.ContextMenu(extraMenu)
	}
	return expanded
}

// paletteModelGroup renders one wireless module model; expanding it shows the
// model's own init / config / send / receive / callback blocks.
func (a *App) paletteModelGroup(c *ui.Context, p palette, m ModuleSpec) {
	key := "mod:" + m.Name
	defs := ModelBlocksForModule(m.Name)
	sub := fmt.Sprintf("%s · %s · %s · %d 个型号专属积木", m.Vendor, m.Chip, m.Interface, len(defs))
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
			a.copyTextValue("型号信息", fmt.Sprintf("%s · %s · %s · %s", m.Name, m.Vendor, m.Chip, m.Interface))
		}
		if menuItem(menu, "information-line", "查看型号说明").Chosen() {
			a.status = m.Name + " · " + m.Summary
			a.toast(fitRunes(m.Name+"："+m.Summary, 96))
		}
		if menuItem(menu, "radar-line", "只显示该系列模组").Chosen() {
			a.paletteSearch = m.Name
		}
	}
	expanded := a.paletteExpandHeader(c, p, key, moduleIconName(m.Category), m.Name, sub, "module:"+m.Category, fmt.Sprintf("%d", len(defs)), menu)
	if !expanded {
		return
	}
	for _, def := range defs {
		desc := def.Description
		if def.OpType == "module.init" {
			desc = "先拖入初始化块并接在程序开头，再把下方参数配置/收发/回调积木接在它后面"
		}
		a.paletteItem(c, p, def.Type, "", def.Name, desc, "module:"+m.Category)
	}
}

// paletteComponentFamily renders one component family; expanding it lists the
// generic entry plus every concrete model's own blocks.
func (a *App) paletteComponentFamily(c *ui.Context, p palette, cs ComponentSpec) {
	key := "fam:" + cs.ID
	rawDefs := ModelBlocksForFamily(cs.ID)
	defs := make([]*BlockDef, 0, len(rawDefs))
	for _, def := range rawDefs {
		defs = append(defs, def)
	}
	modelList := strings.Split(cs.Models, " / ")
	sub := fmt.Sprintf("%s · %s · %d 个型号专属积木", cs.Interface, cs.Models, len(defs))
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
			a.status = cs.Name + " · " + cs.Summary
			a.toast(fitRunes(cs.Name+"："+cs.Summary, 96))
		}
	}
	expanded := a.paletteExpandHeader(c, p, key, componentIconName(cs), cs.Name, sub, "component:"+cs.Group, fmt.Sprintf("%d 款", len(modelList)), menu)
	if !expanded {
		return
	}
	a.paletteItem(c, p, "component.init", cs.ID, "通用 · "+cs.Name+" 初始化", fmt.Sprintf("全部 %d 款兼容型号通用入口，拖入后在属性面板选择型号", len(modelList)), "component:"+cs.Group)
	for _, def := range defs {
		desc := def.ModelName + " · " + def.Description
		a.paletteItem(c, p, def.Type, "", def.Name, desc, "component:"+cs.Group)
	}
}

func (a *App) routinesTab(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("node-tree")).FontSize(14).TextColor(p.Text3).Shrink(0)
		ui.Text(c, "主程序与函数子程序画布").FontSize(11).TextColor(p.Text3).Grow(1).SingleLine()
		newBtn := iconButtonCompact(c, "add-line", "新建子程序", "创建一个新的子程序画布，可在主画布用「调用子程序」调用")
		if newBtn.Clicked() {
			a.addRoutineAction()
		}
	})
	// Collect source files referenced by routines for per-file paging.
	fileSet := map[string]bool{}
	files := []string{}
	for _, r := range a.proj.Routines {
		if r.SourceRef == "" {
			continue
		}
		f := strings.Split(r.SourceRef, ":")[0]
		if f != "" && !fileSet[f] {
			fileSet[f] = true
			files = append(files, f)
		}
	}
	sort.Strings(files)
	const allFilesLabel = "全部文件"
	if len(files) > 0 {
		if a.routineFileFilter == "" || (a.routineFileFilter != allFilesLabel && !fileSet[a.routineFileFilter]) {
			a.routineFileFilter = allFilesLabel
		}
		opts := append([]string{allFilesLabel}, files...)
		ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Select(c, &a.routineFileFilter, opts).Grow(1).FontSize(11).Label("按源码文件分页")
		})
	} else if a.routineFileFilter != "" {
		a.routineFileFilter = ""
	}
	shown := 0
	for _, r := range a.proj.Routines {
		if len(files) > 0 && a.routineFileFilter != allFilesLabel && a.routineFileFilter != "" {
			if strings.Split(r.SourceRef, ":")[0] != a.routineFileFilter {
				continue
			}
		}
		shown++
	}
	if len(files) > 0 {
		ui.Text(c, fmt.Sprintf("当前文件 %d / %d 个子程序画布", shown, len(a.proj.Routines))).FontSize(10.5).TextColor(p.Text3).Shrink(0).SingleLine()
	}
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(5).Padding(0, 2, 10, 2).Children(func() {
			for _, r := range a.proj.Routines {
				if len(files) > 0 && a.routineFileFilter != allFilesLabel && a.routineFileFilter != "" {
					if strings.Split(r.SourceRef, ":")[0] != a.routineFileFilter {
						continue
					}
				}
				routine := r
				selected := routine.ID == a.curRoutineID
				row := ui.Row(c).FillWidth().Shrink(0).Gap(4).AlignItems(ui.Center).Children(func() {
					main := ui.ButtonBase(c).Grow(1).Padding(8, 9).Gap(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if selected {
						main = main.Background(p.AccentSoft)
					} else if main.Hovered() {
						main = main.Background(p.Hover)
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
								ui.Text(c, fitRunes(routine.Name, 18)).FontSize(12.5).TextColor(p.Text).SingleLine()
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
							ui.Text(c, meta).FontSize(10).TextColor(p.Text3).SingleLine()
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
					if menuItem(m, "delete-bin-line", "删除子程序画布").Danger().Disabled(routine.ID == a.proj.MainRoutine).Chosen() {
						a.deleteRoutineAction(routine.ID)
					}
				})
				_ = row
			}
			if a.proj.ImportedFrom != "" {
				ui.Column(c).FillWidth().Padding(8, 10).Gap(4).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
					ui.Text(c, "已导入工程").FontSize(11).Bold().TextColor(p.Text2).SingleLine()
					ui.Text(c, "每个识别出的 C 函数都会成为这里的子程序画布，可单独查看调用链、改参数、连线；原始源码完整保留在「源码」页。").FontSize(10.5).TextColor(p.Text3).Wrap()
				})
			}
		})
	})
}

func badge(c *ui.Context, p palette, text string, fg, bg ui.Color) {
	ui.Text(c, text).FontSize(9.5).TextColor(fg).Background(bg).Padding(1, 5).Radius(5).SingleLine()
}

func (a *App) sourcesTab(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Shrink(0).Gap(6).Children(func() {
		addBtn := iconButtonCompact(c, "folder-open-line", "添加文件", "从磁盘添加 .c / .h 等源码文件到工程").Grow(1)
		if addBtn.Clicked() && !a.dialogBusy {
			a.startAddSourceFiles()
		}
		newBtn := iconButtonCompact(c, "file-add-line", "新建 .c", "新建一个独立业务 C 文件（导出时随工程输出）").Grow(1)
		if newBtn.Clicked() {
			a.createNewSourceFile()
		}
	})
	paths := a.sourcePathsForUI()
	if len(paths) == 0 {
		ui.Column(c).Grow(1).FillWidth().Padding(10, 12).Gap(8).Children(func() {
			ui.Text(c, "还没有源码文件").FontSize(12.5).Bold().TextColor(p.Text2)
			ui.Text(c, "• 导入 Keil / C 工程：原工程全部源码会自动保存在这里，可逐文件查看与编辑。\n• 点击上方「添加文件」把已有 .c / .h 加入工程。\n• 点击「新建 .c」添加自己的业务模块，导出时自动写回 extra/ 目录。\n• 中间「业务代码」页可编写 main.c 用户代码区的工程级代码。").FontSize(11.5).TextColor(p.Text3).Wrap()
		})
		return
	}
	if a.treeCollapsed == nil {
		a.treeCollapsed = map[string]bool{}
	}
	ui.Text(c, fmt.Sprintf("已保留 %d 个源码文件：按目录树展开，点击文件查看 / 编辑。", len(paths))).FontSize(10.8).TextColor(p.Text3).Wrap()
	tree := buildFileTree(paths, nil)
	rows := []fileTreeRow{}
	flattenFileTree(tree, a.treeCollapsed, "src:", 0, &rows)
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(2).Padding(0, 4, 10, 4).Children(func() {
			for _, row := range rows {
				n := row.Node
				pp := n.Path
				indent := float32(row.Depth * 14)
				if n.IsDir {
					key := "src:" + pp
					collapsed := a.treeCollapsed[key]
					btn := ui.ButtonBase(c).FillWidth().Height(28).Shrink(0).Padding(3, 6).Radius(5).Cursor(ui.CursorPointer).Tooltip(pp + " · 文件夹（点击折叠/展开）")
					if btn.Hovered() {
						btn = btn.Background(p.Hover)
					}
					if btn.Clicked() {
						a.treeCollapsed[key] = !collapsed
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
							ui.Text(c, n.Name).FontSize(11.3).Bold().TextColor(p.Text2).SingleLine().Grow(1)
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
						}
						if menuItem(m, "clipboard-line", "复制文件夹路径").Chosen() {
							a.copyTextValue("源码文件夹路径", pp)
						}
					})
					continue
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
				if btn.Hovered() {
					btn = btn.Background(p.Hover)
				}
				if btn.Clicked() {
					a.openSourceFile(pp)
				}
				btn.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
						if indent > 0 {
							ui.Box(c).Width(indent).Shrink(0)
						}
						ui.Icon(c, remixIcon(fileIconForName(n.Name))).FontSize(14).TextColor(tagCol).Shrink(0)
						ui.Text(c, n.Name).FontSize(11.3).TextColor(p.Text2).SingleLine().Grow(1)
						ui.Text(c, tag).FontSize(9.2).TextColor(tagCol).Shrink(0)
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
			}
		})
	})
}

// ---- Center area ----

func (a *App) centerArea(c *ui.Context, p palette) {
	ui.Column(c).Grow(1).FillHeight().Background(p.Bg).Children(func() {
		a.centerToolbar(c, p)
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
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
				btn := ui.ButtonBase(c).Height(28).Padding(3, 10).Gap(5).Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if active {
					btn = btn.Background(p.AccentSoft).Border(1, p.Accent)
				} else if btn.Hovered() {
					btn = btn.Background(p.Hover)
				}
				if btn.Clicked() {
					a.centerTab = tb.idx
				}
				btn.Children(func() {
					col := p.Text2
					if active {
						col = p.Accent
					}
					ui.Icon(c, remixIcon(tb.icon)).FontSize(14).Shrink(0).TextColor(col)
					ui.Text(c, tb.label).FontSize(12).TextColor(col).SingleLine()
				})
				btn = btn.ContextMenu(func(m *ui.Menu) {
					if menuItem(m, tb.icon, "切换到「"+tb.label+"」").Chosen() {
						a.centerTab = tb.idx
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
						if menuItem(m, "refresh-line", "恢复业务代码为模板注释").Chosen() {
							a.markEdit()
							a.proj.BusinessCode = "/* 在这里编写文件作用域的业务代码（全局变量、辅助函数等）。 */\n"
							a.businessEdit = a.proj.BusinessCode
							a.editSessionActive = false
							a.status = "业务代码区已恢复模板内容"
						}
					}
				})
			}
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
		if a.centerTab == 0 {
			a.routineInfoBar(c, p)
		}
		switch a.centerTab {
		case 0:
			a.canvasView(c, p)
		case 1:
			a.codeTab(c, p)
		default:
			a.businessTab(c, p)
		}
	})
}

func (a *App) centerToolbar(c *ui.Context, p palette) {
	r := a.currentRoutine()
	ui.Row(c).FillWidth().Height(46).Shrink(0).Padding(0, 10).Gap(8).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		routine := r
		nameIn := ui.TextInput(c, &a.routineNameEdit).Width(150).FontSize(12.5).Label("画布名称")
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
		chip := ChipByName(a.proj.Chip)
		if chip != nil {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("cpu-line")).FontSize(13).TextColor(p.Text3).Shrink(0)
				ui.Text(c, fmt.Sprintf("%s · %s · %s", chip.Name, chip.Core, chip.Package)).FontSize(11).TextColor(p.Text3).SingleLine().Tooltip(chip.Note)
			})
		}
		ui.Box(c).Grow(1)

		if a.centerTab != 0 {
			tip := "修改画布与业务代码后，这里的生成结果会实时刷新"
			if a.centerTab == 1 {
				tip = "只读预览全部生成文件 · 导出工程可得到完整可编译 C 工程"
			}
			ui.Text(c, tip).FontSize(11).TextColor(p.Text3).SingleLine()
			return
		}

		if b, _ := a.selectedBlock(); b != nil {
			n := len(a.selectedBlockSet())
			dupLabel, delLabel := "复制块", "删除块"
			if n > 1 {
				dupLabel = fmt.Sprintf("复制 %d 块", n)
				delLabel = fmt.Sprintf("删除 %d 块", n)
			}
			dup := iconButtonCompact(c, "file-copy-line", dupLabel, "复制选中的代码块（多选时保留块间连线，也可用右键菜单）")
			if dup.Clicked() {
				a.duplicateSelectedBlock()
			}
			del := iconButtonCompact(c, "delete-bin-line", delLabel, "删除选中的代码块")
			if del.Clicked() {
				a.deleteSelectedBlock()
			}
			wrap := iconButtonCompact(c, "function-line", "封装模块", "把所选代码块封装成新的 C 子程序，并在画布上替换为一个“调用子程序”块")
			if wrap.Clicked() {
				a.encapsulateSelected()
			}
			rotBtn := iconButtonCompact(c, "clockwise-line", "旋转 90°", "把选中代码块顺时针旋转 90°（快捷键：空格），可循环切换四个方向")
			if rotBtn.Clicked() {
				a.rotateSelectedBlocks()
			}
		} else if a.selectedEdgeID != "" {
			del := iconButtonCompact(c, "delete-bin-line", "删除连线", "删除选中的连线")
			if del.Clicked() {
				a.deleteSelectedEdge()
			}
		}

		searchBtn := iconOnlyButton(c, "search-line", "工程搜索与替换（Ctrl+F）")
		if searchBtn.Clicked() && !a.dialogBusy {
			a.openSearchDialog()
		}
		cmdBtn := iconOnlyButton(c, "lightbulb-flash-line", "命令面板（Ctrl+Shift+P）")
		if cmdBtn.Clicked() && !a.dialogBusy {
			a.openCommandPalette()
		}
		zoomOut := iconOnlyButton(c, "zoom-out-line", "缩小")
		if zoomOut.Clicked() {
			w, h := a.canvasW, a.canvasH
			if w <= 0 {
				w, h = 800, 600
			}
			a.zoomBy(0.85, w/2, h/2)
		}
		ui.Text(c, fmt.Sprintf("%d%%", int(a.zoom*100+0.5))).FontSize(11.5).TextColor(p.Text2).Width(42).SingleLine()
		zoomIn := iconOnlyButton(c, "zoom-in-line", "放大")
		if zoomIn.Clicked() {
			w, h := a.canvasW, a.canvasH
			if w <= 0 {
				w, h = 800, 600
			}
			a.zoomBy(1.18, w/2, h/2)
		}
		fit := iconButtonCompact(c, "fullscreen-line", "适应", "缩放到适合当前画布全部代码块")
		if fit.Clicked() {
			a.requestFit()
		}
		layout := iconButtonCompact(c, "flow-chart", "自动布局", "按连线拓扑自动整理当前画布")
		if layout.Clicked() {
			a.autoLayoutAction()
		}
	})
}

func (a *App) canvasView(c *ui.Context, p palette) {
	wrap := ui.Box(c).Grow(1).FillWidth().Background(p.CanvasBg)
	wrap.Children(func() {
		canvas := ui.Box(c).Fill().Background(p.CanvasBg).Clip().Focusable()
		canvas = canvas.Draw(func(pt *ui.Painter, r ui.Rect) {
			a.drawCanvas(pt, r, p)
		}).HandleInput(func(ev ui.InputEvent) bool {
			return a.canvasInput(ev)
		})
		// Space rotates the selected block(s) only while the canvas has focus,
		// so typing spaces in text fields is never hijacked.
		if !a.anyModalOpen() && canvas.Shortcut(0, ui.KeySpace) {
			a.rotateSelectedBlocks()
		}
		canvas.ContextMenu(func(m *ui.Menu) {
			if px, py, ok := canvas.PointerPosition(); ok {
				a.selectCanvasAtLocal(px, py)
			}
			if menuItem(m, "fullscreen-line", "适应画布").Chosen() {
				a.requestFit()
			}
			if menuItem(m, "flow-chart", "自动布局").Chosen() {
				a.autoLayoutAction()
			}
			m.Separator()
			selCount := len(a.selectedBlockSet())
			a.canvasSelectionMenu(m)
			if menuItem(m, "shape-line", "全选当前画布代码块").Chosen() {
				a.selectAllCanvasBlocks()
			}
			if menuItem(m, "close-circle-line", "取消选择").Disabled(selCount == 0 && a.selectedEdgeID == "").Chosen() {
				a.clearSelection()
			}
			m.Separator()
			if menuItem(m, "add-line", "新建子程序画布…").Chosen() {
				a.addRoutineAction()
			}
			if menuItem(m, "robot-2-line", "打开对话式 AI 助手…").Chosen() {
				a.aiOpen = true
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
		a.aiCanvasButton(c, p)
		a.aiChatPanel(c, p)
	})
}

func (a *App) codeTab(c *ui.Context, p palette) {
	gen := a.generatedProjectForUI()
	if gen == nil {
		ui.Column(c).Grow(1).FillWidth().Padding(20).Children(func() {
			ui.Text(c, "暂无可生成代码").FontSize(13).TextColor(p.Text3)
		})
		return
	}
	byPath := map[string]string{}
	order := []string{}
	warnings := []string{}
	if gen != nil {
		for _, f := range gen.Files {
			byPath[f.Path] = f.Content
			order = append(order, f.Path)
		}
		warnings = gen.Warnings
	}
	// Preferred ordering: main.c first, then blocks, board pin map, build scripts.
	preferred := []string{"Core/Src/main.c", "Core/Src/blocks.c", "Core/Inc/board_pins.h", "Core/Inc/blocks.h",
		"Core/Inc/tile_app_config.h", "Makefile", "CMakeLists.txt", "README.md"}
	paths := []string{}
	seen := map[string]bool{}
	for _, pth := range preferred {
		if _, ok := byPath[pth]; ok {
			paths = append(paths, pth)
			seen[pth] = true
		}
	}
	sort.Strings(order)
	for _, pth := range order {
		if !seen[pth] {
			paths = append(paths, pth)
			seen[pth] = true
		}
	}
	if len(paths) == 0 {
		ui.Column(c).Grow(1).FillWidth().Padding(20).Children(func() {
			ui.Text(c, "暂无可生成代码").FontSize(13).TextColor(p.Text3)
		})
		return
	}
	if a.genFile == "" {
		a.genFile = paths[0]
	}
	if _, ok := byPath[a.genFile]; !ok {
		a.genFile = paths[0]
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
				ui.Text(c, countText).FontSize(11).Bold().TextColor(p.Text3).Grow(1).SingleLine()
			})
			ui.Row(c).FillWidth().Shrink(0).Padding(0, 8, 6, 8).Gap(4).AlignItems(ui.Center).Children(func() {
				search := ui.TextInput(c, &a.genFilter).Grow(1).FontSize(11.2).Label("筛选生成文件").Placeholder("筛选路径，如 main / hal / Makefile")
				search.OnChange(func() {})
				if a.genFilter != "" {
					clear := ui.ButtonBase(c).Width(22).Height(22).Shrink(0).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("清空筛选")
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
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				if a.treeCollapsed == nil {
					a.treeCollapsed = map[string]bool{}
				}
				rows := []fileTreeRow{}
				if filterText != "" {
					for _, pp := range visiblePaths {
						rows = append(rows, fileTreeRow{Node: &fileTreeNode{Name: pp, Path: pp}, Depth: 0})
					}
				} else {
					tree := buildFileTree(paths, preferred)
					flattenFileTree(tree, a.treeCollapsed, "gen:", 0, &rows)
				}
				if filterText != "" && len(rows) == 0 {
					ui.Column(c).FillWidth().Padding(18, 10).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("search-line")).FontSize(22).TextColor(alphaColor(p.Text3, 0.7)).Shrink(0)
						ui.Text(c, "没有匹配的生成文件").FontSize(11.5).TextColor(p.Text3).SingleLine()
					})
				}
				ui.Column(c).FillWidth().Gap(2).Padding(0, 8, 12, 8).Children(func() {
					for _, row := range rows {
						n := row.Node
						pp := n.Path
						indent := float32(row.Depth * 12)
						if n.IsDir {
							key := "gen:" + pp
							collapsed := a.treeCollapsed[key]
							item := ui.ButtonBase(c).FillWidth().Height(28).Shrink(0).Padding(3, 6).Radius(6).Cursor(ui.CursorPointer).Tooltip(pp + " · 文件夹（点击折叠/展开）")
							if item.Hovered() {
								item = item.Background(p.Hover)
							}
							if item.Clicked() {
								a.treeCollapsed[key] = !collapsed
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
									ui.Text(c, n.Name).FontSize(11).Bold().TextColor(p.Text2).SingleLine().Grow(1)
									ui.Text(c, fmt.Sprintf("%d", n.Count)).FontSize(9.2).TextColor(p.Text4).Shrink(0)
								})
							})
							item = item.ContextMenu(func(m *ui.Menu) {
								label := "折叠文件夹"
								if collapsed {
									label = "展开文件夹"
								}
								if menuItem(m, "folder-3-line", label).Chosen() {
									a.treeCollapsed[key] = !collapsed
								}
								if menuItem(m, "clipboard-line", "复制文件夹路径").Chosen() {
									a.copyTextValue("生成文件夹路径", pp)
								}
							})
							continue
						}
						selected := pp == a.genFile
						item := ui.ButtonBase(c).FillWidth().Height(30).Shrink(0).Padding(4, 6).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(pp)
						if selected {
							item = item.Background(p.AccentSoft)
						} else if item.Hovered() {
							item = item.Background(p.Hover)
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
								ui.Text(c, n.Name).FontSize(11).TextColor(p.Text2).SingleLine().Grow(1)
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
							if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
								a.openExportDialog()
							}
						})
					}
				})
			})
		})
		ui.Box(c).Width(1).FillHeight().Background(p.Border)
		// Code view.
		ui.Column(c).Grow(1).FillHeight().Background(p.CodeBg).Children(func() {
			ui.Row(c).FillWidth().Height(34).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.Surface2).Children(func() {
				ui.Text(c, a.genFile).Font(monoFont).FontSize(11.5).TextColor(p.Text2).SingleLine().Grow(1)
				ui.Text(c, fmt.Sprintf("%d 行 · 只读预览", strings.Count(byPath[a.genFile], "\n")+1)).FontSize(10.5).TextColor(p.Text3).SingleLine()
				copyBtn := iconButtonSmall(c, "file-copy-line", "复制全文", "复制当前生成文件内容到剪贴板")
				if copyBtn.Clicked() {
					mygo.Clipboard.WriteText(byPath[a.genFile])
					a.status = "已复制生成文件内容：" + a.genFile
					a.toast("已复制 " + a.genFile + " 到剪贴板")
				}
			})
			if len(warnings) > 0 {
				ui.Row(c).FillWidth().Shrink(0).Padding(5, 12).Gap(6).AlignItems(ui.Center).Background(p.WarnSoft).Children(func() {
					ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Warn).Shrink(0)
					ui.Text(c, fmt.Sprintf("生成提示（%d）：%s", len(warnings), warnings[0])).FontSize(10.8).TextColor(p.Warn).Wrap()
				})
			}
			content := byPath[a.genFile]
			ui.ScrollBoth(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).Padding(10, 12, 16, 12).Gap(0).Children(func() {
					codePreviewView(c, p, content, a.genFile, 1200)
				})
			})
		})
	})
}

func (a *App) businessTab(c *ui.Context, p palette) {
	ui.Column(c).Fill().Padding(14).Gap(8).Background(p.Bg).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("file-code-line")).FontSize(17).TextColor(p.Accent).Shrink(0)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "工程级业务代码（C 语言）").FontSize(13).Bold().TextColor(p.Text)
				ui.Text(c, "写入生成工程 main.c 的用户代码区，适合全局变量、辅助函数、状态机；与画布生成的流程一起编译。").FontSize(11).TextColor(p.Text3).Wrap()
			})
			previewIcon := "code-line"
			previewLabel := "高亮预览"
			previewTip := "切换到只读语法高亮预览"
			if a.businessPreview {
				previewIcon = "edit-line"
				previewLabel = "编辑"
				previewTip = "切换到代码编辑模式"
			}
			prevBtn := iconButtonCompact(c, previewIcon, previewLabel, previewTip)
			if prevBtn.Clicked() {
				if a.businessPreview {
					a.proj.BusinessCode = a.businessEdit
				}
				a.businessPreview = !a.businessPreview
			}
			openSrc := iconButtonCompact(c, "file-code-line", "打开源码页", "管理工程里的独立 .c / .h 源码文件")
			if openSrc.Clicked() {
				a.leftTab = 2
			}
		})
		if a.businessPreview {
			content := a.businessEdit
			if content == "" {
				content = "/* 暂无业务代码 */"
			}
			ui.Column(c).Grow(1).FillWidth().Background(p.CodeBg).Radius(8).Border(1, p.Border).Children(func() {
				ui.ScrollBoth(c).Grow(1).FillWidth().Children(func() {
					ui.Column(c).Padding(12).Gap(0).Children(func() {
						codePreviewView(c, p, content, "business.c", 2000)
					})
				})
			})
		} else {
			ta := ui.TextArea(c, &a.businessEdit).Grow(1).FillWidth().Font(monoFont).FontSize(12.5).Background(p.CodeBg).TextColor(p.Text).Padding(12).Label("业务代码")
			ta.OnChange(func() {
				if a.businessEdit != a.proj.BusinessCode {
					a.markEdit()
					a.proj.BusinessCode = a.businessEdit
				}
			})
		}
		ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "提示：可在「源码」页添加额外的 .c/.h 文件；在画布添加「自定义 C 代码」块可写局部语句。").FontSize(10.6).TextColor(p.Text4).Grow(1).Wrap()
			reset := iconButtonCompact(c, "refresh-line", "恢复模板注释", "把业务代码区恢复为空白模板")
			if reset.Clicked() {
				a.markEdit()
				a.proj.BusinessCode = "/* 在这里编写文件作用域的业务代码（全局变量、辅助函数等）。 */\n"
				a.businessEdit = a.proj.BusinessCode
				a.editSessionActive = false
				a.status = "业务代码区已恢复模板内容"
			}
		})
	})
}

// ---- Right panel ----

func (a *App) rightPanel(c *ui.Context, p palette) {
	ui.Column(c).Width(336).FillHeight().Shrink(0).Background(p.Surface).Padding(12).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("settings-3-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			ui.Text(c, "属性与工程体检").FontSize(12.8).Bold().TextColor(p.Text).Grow(1).SingleLine()
			issues := a.projectIssuesForUI()
			errs := 0
			for _, is := range issues {
				if is.Severity == "error" {
					errs++
				}
			}
			if errs > 0 {
				iconBadge(c, "error-warning-line", fmt.Sprintf("%d 个冲突", errs), p.Danger, p.DangerSoft)
			} else {
				iconBadge(c, "check-line", "无引脚冲突", p.Success, p.SuccessSoft)
			}
		})
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(12).Padding(0, 2, 14, 2).Children(func() {
				a.inspectorSection(c, p)
				a.pinUsageSection(c, p)
				a.issueSection(c, p)
				a.symbolSection(c, p)
				if len(a.aiWarnings) > 0 {
					a.aiWarningsSection(c, p)
				}
			})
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
		blockCard := ui.Column(c).FillWidth().Gap(7).Padding(10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
			blockCol := categoryColor(def.Category, p)
			ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(26).Height(26).Radius(7).Background(blockCol.Alpha(0.16)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon(blockIconForBlock(b))).FontSize(15).TextColor(blockCol)
				})
				ui.Text(c, def.Name).FontSize(13).Bold().TextColor(p.Text).SingleLine().Grow(1)
				ui.Text(c, "代码块").FontSize(10).TextColor(p.Text4).SingleLine()
			})
			ui.Text(c, blockDescription(def)).FontSize(11).TextColor(p.Text3).Wrap()
			// Label override.
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "显示名称（留空使用自动标题）").FontSize(10.8).TextColor(p.Text3).SingleLine()
				lbl := ui.TextInput(c, &a.labelEdit).FillWidth().FontSize(12).Label("显示名称").Placeholder(BlockLabel(&Block{Type: b.Type, Params: b.Params}, a.proj))
				lbl.OnChange(func() {
					v := a.labelEdit
					if v != b.Label {
						a.markEdit()
						b.Label = v
					}
				})
			})
			chip := ChipByName(a.proj.Chip)
			for _, pd := range a.visibleParams(b) {
				pd := pd
				buf := a.paramBuffer(b, pd)
				ui.Column(c).FillWidth().Gap(3).Children(func() {
					ui.Text(c, pd.Label).FontSize(10.8).TextColor(p.Text3).SingleLine()
					switch pd.Kind {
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
						sel := ui.Select(c, buf, opts).FillWidth().FontSize(12).Label(pd.Label)
						sel.OnChange(func() {
							val := *buf
							a.markEdit()
							a.applyParamChange(b, pd, val)
							a.refreshBlockBuffersKeepLabel()
						})
					case "code":
						area := ui.TextArea(c, buf).FillWidth().Height(84).Font(monoFont).FontSize(12).Label(pd.Label)
						area.OnChange(func() {
							val := *buf
							a.markEdit()
							a.applyParamChange(b, pd, val)
						})
					default:
						in := ui.TextInput(c, buf).FillWidth().FontSize(12).Label(pd.Label).Placeholder(pd.Placeholder)
						in.OnChange(func() {
							val := *buf
							a.markEdit()
							a.applyParamChange(b, pd, val)
						})
					}
					if pd.Help != "" {
						ui.Text(c, pd.Help).FontSize(10).TextColor(p.Text4).Wrap()
					}
				})
			}
			switch {
			case strings.HasPrefix(b.Type, "component."):
				if help := componentHelpText(b.Params["component"]); help != "" {
					ui.Column(c).FillWidth().Gap(3).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
						ui.Text(c, "全部兼容型号 / 通道说明").FontSize(10.8).Bold().TextColor(p.Text2)
						ui.Text(c, help).FontSize(10.5).TextColor(p.Text3).Wrap()
					})
				}
			default:
				if isWirelessOpType(b.Type) || b.Type == "module.init" {
				}
			}
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				dupLabel, delLabel := "复制代码块", "删除代码块"
				if len(a.selectedBlockSet()) > 1 {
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
			if menuItem(m, "delete-bin-line", "删除所选代码块").Danger().Chosen() {
				a.deleteSelectedBlock()
			}
		})
		return
	}
	if a.selectedEdgeID != "" {
		route := a.currentRoutine()
		for _, e := range route.Edges {
			if e.ID != a.selectedEdgeID {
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
			edgeCard := ui.Column(c).FillWidth().Gap(8).Padding(10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("git-commit-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
					ui.Text(c, "已选中连线").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
				})
				ui.Text(c, fromName+"  ·["+e.FromPort+"]→  "+toName+"  ·["+e.ToPort+"]").FontSize(11.5).TextColor(p.Text2).Wrap()
				del := iconButtonCompact(c, "delete-bin-line", "删除这条连线", "删除当前选中的连线").FillWidth()
				if del.Clicked() {
					a.deleteSelectedEdge()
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
			ui.Text(c, "当前画布").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
			if route.Imported {
				badge(c, p, "导入函数", p.Warn, p.WarnSoft)
			} else if route.ID == a.proj.MainRoutine {
				badge(c, p, "主程序", p.Success, p.SuccessSoft)
			} else {
				badge(c, p, "子程序", p.Accent, p.AccentSoft)
			}
		})
		ui.Text(c, route.Name).FontSize(13).TextColor(p.Text).SingleLine()
		if sig := strings.TrimSpace(route.Signature); sig != "" {
			ui.Text(c, "函数签名："+sig).Font(monoFont).FontSize(10.4).TextColor(p.Text2).Wrap()
		} else if route.ID == a.proj.MainRoutine {
			ui.Text(c, "函数签名：int main(void)").Font(monoFont).FontSize(10.4).TextColor(p.Text2).Wrap()
		}
		ui.Text(c, fmt.Sprintf("%d 个代码块 · %d 条连线", len(route.Blocks), len(route.Edges))).FontSize(11).TextColor(p.Text3).SingleLine()
		if route.SourceRef != "" {
			ui.Text(c, "来源："+route.SourceRef).FontSize(10.8).TextColor(p.Text3).Wrap()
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
		if ctxInfo, _ := fileContextForRoutine(a.proj, route); ctxInfo != nil && ctxInfo.SymbolCount() > 0 {
			ui.Column(c).FillWidth().Gap(3).Padding(7, 8).Radius(7).Background(p.Surface).Border(1, p.Border).Children(func() {
				ui.Text(c, fmt.Sprintf("文件作用域  ·  头文件 %d / 宏 %d / 类型 %d / 全局变量 %d / 原型 %d",
					len(ctxInfo.Includes), len(ctxInfo.Macros), len(ctxInfo.Typedefs), len(ctxInfo.Globals), len(ctxInfo.Prototypes))).FontSize(10.2).Bold().TextColor(p.Text2).Wrap()
				if len(ctxInfo.Globals) > 0 {
					ui.Text(c, "全局变量："+strings.Join(ctxInfo.Globals, "、")).FontSize(10).TextColor(p.Text3).Wrap()
				}
				if len(ctxInfo.Typedefs) > 0 {
					ui.Text(c, "类型："+strings.Join(ctxInfo.Typedefs, "、")).FontSize(10).TextColor(p.Text3).Wrap()
				}
				if len(ctxInfo.Macros) > 0 {
					ui.Text(c, "宏："+strings.Join(ctxInfo.Macros, "、")).FontSize(10).TextColor(p.Text3).Wrap()
				}
				if len(ctxInfo.Includes) > 0 {
					ui.Text(c, "头文件："+strings.Join(ctxInfo.Includes, "  ")).FontSize(9.8).TextColor(p.Text4).Wrap()
				}
			})
		}
		ui.Text(c, "点击画布上的代码块可编辑参数；从右侧输出端口拖到另一块左侧输入端口即可连线。").FontSize(10.5).TextColor(p.Text4).Wrap()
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
	chip := ChipByName(a.proj.Chip)
	if chip == nil {
		return
	}
	infoCard := ui.Column(c).FillWidth().Gap(5).Padding(10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("information-line")).FontSize(15).TextColor(p.Text3).Shrink(0)
			ui.Text(c, "工程信息").FontSize(12).Bold().TextColor(p.Text2).Grow(1).SingleLine()
		})
		kvRow(c, p, "工程名", a.proj.Name)
		kvRow(c, p, "目标芯片", chip.Name)
		sdkInfo := ChipSDKSummary(chip.Name)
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
			ui.Text(c, "导入源："+a.proj.ImportedFrom).FontSize(10.5).TextColor(p.Text4).Wrap()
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
		ui.Text(c, k).FontSize(10.8).TextColor(p.Text3).Width(94).SingleLine()
		ui.Text(c, v).FontSize(11).TextColor(p.Text2).Grow(1).SingleLine()
	})
}

func (a *App) pinUsageSection(c *ui.Context, p palette) {
	uses := a.pinUsesForUI()
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("map-pin-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		ui.Text(c, "引脚占用").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		ui.Text(c, fmt.Sprintf("%d 处", len(uses))).FontSize(10.5).TextColor(p.Text3).SingleLine()
	})
	if len(uses) == 0 {
		ui.Text(c, "当前框图还没有使用引脚。加入 GPIO / 串口 / SPI / 无线模块初始化等积木后，这里会列出每个引脚和所属代码块。").FontSize(11).TextColor(p.Text3).Wrap()
		return
	}
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		for _, u := range uses {
			use := u
			row := ui.ButtonBase(c).FillWidth().Height(32).Shrink(0).Padding(4, 6).Gap(8).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("点击定位到「" + use.RoutineName + " / " + use.BlockLabel + "」")
			if row.Hovered() {
				row = row.Background(p.Hover)
			}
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
				ui.Text(c, use.Pin).Font(monoFont).FontSize(11).Bold().TextColor(p.Accent).Width(62).SingleLine()
				ui.Column(c).Grow(1).Gap(0).Children(func() {
					ui.Text(c, use.Role).FontSize(11).TextColor(p.Text2).SingleLine()
					ui.Text(c, use.RoutineName+" · "+use.BlockLabel).FontSize(9.8).TextColor(p.Text3).SingleLine()
				})
			})
		}
	})
}

func (a *App) issueSection(c *ui.Context, p palette) {
	issues := a.projectIssuesForUI()
	errs, warns := 0, 0
	for _, is := range issues {
		if is.Severity == "error" {
			errs++
		} else if is.Severity == "warn" {
			warns++
		}
	}
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("shield-check-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		ui.Text(c, "工程体检与修复").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		if errs > 0 {
			iconBadge(c, "error-warning-line", fmt.Sprintf("冲突 %d", errs), p.Danger, p.DangerSoft)
		}
		if warns > 0 {
			iconBadge(c, "error-warning-line", fmt.Sprintf("警告 %d", warns), p.Warn, p.WarnSoft)
		}
	})
	if len(issues) == 0 {
		ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.SuccessSoft).Border(1, alphaColor(p.Success, 0.35)).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("shield-check-line")).FontSize(15).TextColor(p.Success).Shrink(0)
				ui.Text(c, "工程检查通过").FontSize(11.5).Bold().TextColor(p.Success).SingleLine()
			})
			ui.Text(c, "未发现引脚冲突、无效子程序调用或重复模块初始化。可以继续添加代码块，或导出工程编译。").FontSize(10.8).TextColor(p.Text2).Wrap()
		})
		return
	}
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		for _, issue := range issues {
			iss := issue
			bg := p.Surface2
			border := p.Border
			fg := p.Text3
			tag := "提示"
			if iss.Severity == "error" {
				bg = p.DangerSoft
				border = alphaColor(p.Danger, 0.45)
				fg = p.Danger
				tag = "引脚冲突"
			} else if iss.Severity == "warn" {
				bg = p.WarnSoft
				border = alphaColor(p.Warn, 0.4)
				fg = p.Warn
				tag = "警告"
			}
			issueCard := ui.Column(c).FillWidth().Gap(6).Padding(8).Radius(8).Background(bg).Border(1, border).Children(func() {
				issueIcon := "information-line"
				if iss.Severity == "error" || iss.Severity == "warn" {
					issueIcon = "error-warning-line"
				}
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon(issueIcon)).FontSize(12.5).TextColor(fg).Shrink(0)
					ui.Text(c, tag).FontSize(10).Bold().TextColor(fg).Shrink(0).SingleLine()
					if strings.HasPrefix(iss.Message, "引脚 ") {
						pinBtn := ui.Button(c, "").Padding(2, 6).Radius(5).Cursor(ui.CursorPointer).Tooltip("打开引脚图并定位到该引脚查看修复方案").Children(func() {
							ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, remixIcon("map-pin-line")).FontSize(11).Shrink(0)
								ui.Text(c, "看引脚图").FontSize(10).SingleLine()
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
				ui.Text(c, iss.Message).FontSize(11.3).TextColor(p.Text).Wrap()
				if len(iss.Fixes) > 0 {
					ui.Text(c, "可执行修复方案：").FontSize(10.3).TextColor(p.Text3).SingleLine()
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
							ui.Text(c, "修复").FontSize(10).Bold().TextColor(fgFix).Shrink(0).SingleLine()
							ui.Text(c, fix.Label).FontSize(11.2).TextColor(p.Text2).Grow(1).SingleLine()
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
	})
}

func (a *App) aiWarningsSection(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("robot-2-line")).FontSize(15).TextColor(p.Warn).Shrink(0)
		ui.Text(c, "上次 AI 生成提示").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		clear := iconButtonSmall(c, "close-line", "清除", "清除 AI 生成提示")
		if clear.Clicked() {
			a.aiWarnings = nil
		}
	})
	ui.Column(c).FillWidth().Gap(3).Padding(8, 10).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
		for _, w := range a.aiWarnings {
			ui.Text(c, "• "+w).FontSize(10.8).TextColor(p.Text3).Wrap()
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
			statusIcon = "loader-4-line"
		} else if strings.Contains(a.status, "失败") || strings.Contains(a.status, "错误") || strings.Contains(a.status, "冲突") {
			col = p.Danger
			statusIcon = "error-warning-line"
		} else if strings.Contains(a.status, "已保存") || strings.Contains(a.status, "完成") || strings.Contains(a.status, "恢复") {
			col = p.Success
			statusIcon = "check-line"
		}
		ui.Icon(c, remixIcon(statusIcon)).FontSize(13).TextColor(col).Shrink(0)
		msg := a.status
		if a.busyText != "" {
			msg = a.busyText
		}
		ui.Text(c, msg).FontSize(11).TextColor(p.Text2).Grow(1).SingleLine().Tooltip(msg)
		if a.autoSaveNotice != "" {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("history-line")).FontSize(12.5).TextColor(p.Accent).Shrink(0)
				ui.Text(c, a.autoSaveNotice).FontSize(10.5).Bold().TextColor(p.Accent).SingleLine().
					Tooltip("自动保存已开启：编辑停止约 0.8 秒后自动写入工程文件，新工程写入崩溃恢复草稿；意外退出后下次启动会自动恢复")
			})
		}
		if a.projectDirty {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(12.5).TextColor(p.Warn).Shrink(0)
				ui.Text(c, "未保存 · Ctrl+S 保存").FontSize(10.5).Bold().TextColor(p.Warn).SingleLine().
					Tooltip("当前工程有尚未写入磁盘的修改，关闭或替换工程前会提醒保存；自动保存草稿已同步写入恢复目录")
			})
		} else if strings.TrimSpace(a.projectPath) != "" {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("check-line")).FontSize(12.5).TextColor(p.Success).Shrink(0)
				ui.Text(c, "已保存").FontSize(10.5).TextColor(p.Success).SingleLine().Tooltip(a.projectPath)
			})
		} else {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("file-text-line")).FontSize(12.5).TextColor(p.Text4).Shrink(0)
				ui.Text(c, "示例工程").FontSize(10.5).TextColor(p.Text4).SingleLine().Tooltip("当前为内置示例工程；编辑后按 Ctrl+S 保存为 .tilemcu")
			})
		}
		totalEdges := 0
		for _, r := range a.proj.Routines {
			totalEdges += len(r.Edges)
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon("cpu-line")).FontSize(12.5).TextColor(p.Text3).Shrink(0)
			ui.Text(c, fmt.Sprintf("芯片 %s · %d 画布 · %d 块 · %d 连线", a.proj.Chip, len(a.proj.Routines), a.proj.TotalBlocks(), totalEdges)).FontSize(10.5).TextColor(p.Text3).SingleLine()
		})
		ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon("zoom-in-line")).FontSize(12.5).TextColor(p.Text3).Shrink(0)
			ui.Text(c, fmt.Sprintf("缩放 %d%%", int(a.zoom*100+0.5))).FontSize(10.5).TextColor(p.Text3).SingleLine()
		})
		if a.proj.ImportedFrom != "" {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("folder-open-line")).FontSize(12.5).TextColor(p.Warn).Shrink(0)
				ui.Text(c, "含原工程源码").FontSize(10.5).TextColor(p.Warn).SingleLine()
			})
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
