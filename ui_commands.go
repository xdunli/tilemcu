package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

type QuickCommand struct {
	ID       string
	Title    string
	Hint     string
	Icon     string
	Shortcut string
}

func (a *App) quickCommandList() []QuickCommand {
	cmds := []QuickCommand{
		{ID: "search", Title: "工程搜索与替换", Hint: "在积木、业务代码和源码文件中查找 / 替换", Icon: "search-line", Shortcut: "Ctrl+F"},
		{ID: "new-template", Title: "新建工程 / 选择模板…", Hint: "空白、闪灯、串口、I2C、SPI、ADC、LoRa、UWB 等模板", Icon: "file-add-line"},
		{ID: "open", Title: "打开工程 (.tilemcu)…", Hint: "从磁盘打开工程文件", Icon: "folder-open-line", Shortcut: "Ctrl+Shift+O"},
		{ID: "save", Title: "保存工程", Hint: "保存到当前工程路径", Icon: "save-line", Shortcut: "Ctrl+S"},
		{ID: "save-as", Title: "另存为…", Hint: "保存为新的 .tilemcu 文件", Icon: "file-copy-line", Shortcut: "Ctrl+Shift+S"},
		{ID: "import-folder", Title: "导入工程文件夹…", Hint: "导入 Keil / C / CMake 等已有工程", Icon: "folder-open-line", Shortcut: "Ctrl+O"},
		{ID: "import-file", Title: "导入单个 C/H 文件…", Hint: "把单个源文件逆向为可视化积木", Icon: "file-upload-line"},
		{ID: "export", Title: "导出完整可编译工程", Hint: "按上次目录 / 目标平台导出", Icon: "export-line", Shortcut: "Ctrl+E"},
		{ID: "export-settings", Title: "导出设置…", Hint: "选择导出目标（Keil / CMake / Makefile）与目录", Icon: "settings-3-line"},
		{ID: "compile", Title: "编译固件…", Hint: "在临时沙箱输出 .elf/.bin/.hex，不覆盖导出目录", Icon: "terminal-box-line"},
		{ID: "flash", Title: "烧录固件…", Hint: "用 STM32CubeProgrammer / ST-LINK / st-flash / OpenOCD 烧录上次编译结果", Icon: "lightbulb-flash-line"},
		{ID: "serial", Title: "打开串口监视器", Hint: "查看本机 COM 串口日志、发送文本或 AT 指令", Icon: "terminal-box-line", Shortcut: "Ctrl+Shift+M"},
		{ID: "pinout", Title: "打开引脚图…", Hint: "查看芯片引脚占用与冲突修复", Icon: "map-pin-line"},
		{ID: "settings", Title: "工程设置…", Hint: "芯片、目标平台、工具链、优化等级、宏和链接脚本", Icon: "settings-3-line"},
		{ID: "versions", Title: "版本历史 / 快照…", Hint: "查看与恢复历史工程版本", Icon: "history-line"},
		{ID: "ai", Title: "打开对话式 AI 助手", Hint: "用自然语言添加、删除、修改积木或生成工程", Icon: "robot-2-line", Shortcut: "Ctrl+B"},
		{ID: "layout", Title: "自动布局当前画布", Hint: "按连线拓扑整理当前子程序画布", Icon: "flow-chart"},
		{ID: "fit", Title: "适应画布", Hint: "缩放到显示当前画布全部代码块", Icon: "fullscreen-line"},
		{ID: "add-routine", Title: "新建子程序画布", Hint: "创建一个新的 C 函数级画布", Icon: "add-line"},
		{ID: "duplicate", Title: "复制所选代码块", Hint: "保留块间连线复制当前选择", Icon: "file-copy-line", Shortcut: "Ctrl+D"},
		{ID: "select-all", Title: "全选当前画布代码块", Hint: "选择当前画布全部积木", Icon: "shape-line", Shortcut: "Ctrl+A"},
		{ID: "theme", Title: "切换深浅主题", Hint: "在浅色和深色界面之间切换", Icon: "moon-line"},
		{ID: "guide", Title: "打开上手指南", Hint: "查看快捷键与完整使用说明", Icon: "book-open-line"},
	}
	for _, r := range a.proj.Routines {
		if r == nil {
			continue
		}
		cmds = append(cmds, QuickCommand{
			ID:    "routine:" + r.ID,
			Title: "跳转到子程序：" + r.Name,
			Hint:  fmt.Sprintf("函数级画布 · %d 个积木", len(r.Blocks)),
			Icon:  "function-line",
		})
	}
	for _, path := range a.allSourcePaths() {
		cmds = append(cmds, QuickCommand{
			ID:    "source:" + path,
			Title: "打开源码：" + path,
			Hint:  "在源码编辑器 / 语法高亮预览中打开",
			Icon:  "file-code-line",
		})
	}
	return cmds
}

func (a *App) openCommandPalette() {
	if a.dialogBusy {
		return
	}
	a.commandOpen = true
	a.commandQuery = ""
}

func (a *App) runQuickCommand(id string) bool {
	a.commandOpen = false
	switch id {
	case "search":
		a.openSearchDialog()
	case "new-template":
		a.startTemplates()
	case "open":
		a.startOpenProject()
	case "save":
		a.startSaveProject(false)
	case "save-as":
		a.startSaveProject(true)
	case "import-folder":
		a.startImport()
	case "import-file":
		a.startImportFile()
	case "export":
		a.startExport()
	case "export-settings":
		a.openExportDialog()
	case "compile":
		a.startCompile()
	case "flash":
		a.openFlashDialog()
	case "serial":
		a.openSerialDialog()
	case "pinout":
		a.openPinout("")
	case "settings":
		a.openSettingsDialog()
	case "versions":
		a.startVersions()
	case "ai":
		a.openAIModal()
	case "layout":
		a.centerTab = 0
		a.autoLayoutAction()
	case "fit":
		a.centerTab = 0
		a.requestFit()
	case "add-routine":
		a.addRoutineAction()
	case "duplicate":
		a.duplicateSelectedBlock()
	case "select-all":
		a.centerTab = 0
		a.selectAllCanvasBlocks()
	case "theme":
		a.themeDark = !a.themeDark
	case "guide":
		a.guideOpen = true
	default:
		if strings.HasPrefix(id, "routine:") {
			rid := strings.TrimPrefix(id, "routine:")
			r := a.proj.RoutineByID(rid)
			if r == nil {
				return false
			}
			a.selectRoutine(rid)
			a.centerTab = 0
			a.pendingFit = true
			a.status = "已打开子程序画布：" + r.Name
			return true
		}
		if strings.HasPrefix(id, "source:") {
			path := strings.TrimPrefix(id, "source:")
			a.openSourceFile(path)
			return true
		}
		return false
	}
	return true
}

func (a *App) commandPaletteDialog(c *ui.Context, p palette) {
	if !a.commandOpen {
		return
	}
	ui.DialogBase(c, &a.commandOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 680, 620)
		panel.Children(func() {
			dialogHeader(c, p, "lightbulb-flash-line", "命令面板",
				"输入关键词筛选并点击执行，也可以直接输入子程序名或源码文件名快速跳转。快捷键 Ctrl+Shift+P 可随时呼出。",
				func() { a.commandOpen = false })
			ui.Row(c).FillWidth().Shrink(0).Padding(4, 20, 10, 20).Children(func() {
				ui.TextInput(c, &a.commandQuery).FillWidth().FontSize(12.5).Label("搜索命令")
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			q := strings.ToLower(strings.TrimSpace(a.commandQuery))
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(8, 14, 12, 14).Gap(4).Children(func() {
					shown := 0
					for _, cmd := range a.quickCommandList() {
						cmd := cmd
						hay := strings.ToLower(cmd.Title + " " + cmd.Hint + " " + cmd.ID)
						if q != "" && !strings.Contains(hay, q) {
							continue
						}
						shown++
						if shown > 20 {
							break
						}
						btn := ui.ButtonBase(c).FillWidth().Height(46).Padding(6, 10).Gap(10).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if btn.Hovered() {
							btn = btn.Background(p.Hover)
						}
						if btn.Clicked() {
							a.runQuickCommand(cmd.ID)
						}
						btn.Children(func() {
							ui.Icon(c, remixIcon(cmd.Icon)).FontSize(16).TextColor(p.Accent).Shrink(0)
							ui.Column(c).Grow(1).Gap(1).Children(func() {
								ui.Text(c, cmd.Title).FontSize(12.3).Bold().TextColor(p.Text).SingleLine()
								ui.Text(c, cmd.Hint).FontSize(10.2).TextColor(p.Text3).SingleLine().Wrap()
							})
							if cmd.Shortcut != "" {
								badge(c, p, cmd.Shortcut, p.Text3, p.Surface2)
							}
						})
					}
					if shown == 0 {
						ui.Column(c).FillWidth().Padding(18).Children(func() {
							ui.Text(c, "没有匹配的命令，换个关键词试试。").FontSize(11.5).TextColor(p.Text3).SingleLine()
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "提示：Ctrl+F 工程搜索 · Ctrl+Shift+P 命令面板 · Ctrl+C/X/V 复制剪切粘贴积木 · Ctrl+D 复制所选").FontSize(10.3).TextColor(p.Text3).SingleLine().Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭命令面板")
				if closeBtn.Clicked() {
					a.commandOpen = false
				}
			})
		})
	})
}
