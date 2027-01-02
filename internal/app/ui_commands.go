package app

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
		{ID: "search", Title: "工程搜索与替换", Hint: "积木、业务代码与源码", Icon: "search-line", Shortcut: "Ctrl+F"},
		{ID: "snippets", Title: "打开代码片段库…", Hint: "保存并复用常用积木组合", Icon: "stack-line"},
		{ID: "save-snippet", Title: "保存所选为代码片段…", Hint: "把当前选中的积木存成可复用组合", Icon: "stack-line"},
		{ID: "quick-insert", Title: "快速插入积木…", Hint: "搜索积木、传感器并直接放入画布", Icon: "add-line", Shortcut: "Ctrl+Shift+I"},
		{ID: "smart-wire", Title: "在所选处插入积木（自动接线）…", Hint: "选中连线=插入到连线中；选中积木=接在它后面", Icon: "flow-chart"},
		{ID: "delete-bridge", Title: "删除所选并自动接回连线", Hint: "仅普通顺序积木，保留前后链路", Icon: "git-commit-line"},
		{ID: "new-template", Title: "新建工程 / 选择模板…", Hint: "空白工程或预设模板", Icon: "file-add-line"},
		{ID: "save-template", Title: "保存当前工程为我的模板…", Hint: "在模板库「我的模板」中复用当前工程", Icon: "bookmark-line"},
		{ID: "open", Title: "打开工程 (.tilemcu)…", Hint: "打开本地工程文件", Icon: "folder-open-line", Shortcut: "Ctrl+Shift+O"},
		{ID: "save", Title: "保存工程", Hint: "保存到当前路径", Icon: "save-line", Shortcut: "Ctrl+S"},
		{ID: "save-as", Title: "另存为…", Hint: "保存为新文件", Icon: "file-copy-line", Shortcut: "Ctrl+Shift+S"},
		{ID: "import-folder", Title: "导入工程文件夹…", Hint: "Keil / C / CMake 等已有工程", Icon: "folder-open-line", Shortcut: "Ctrl+O"},
		{ID: "import-file", Title: "导入单个 C/H 文件…", Hint: "逆向为可视化积木", Icon: "file-upload-line"},
		{ID: "export", Title: "导出完整可编译工程", Hint: "按上次目录与目标导出", Icon: "export-line", Shortcut: "Ctrl+E"},
		{ID: "export-settings", Title: "导出设置…", Hint: "选择目标平台与目录", Icon: "settings-3-line"},
		{ID: "export-zip", Title: "打包 ZIP 工程包", Hint: "导出当前目标到导出目录的 ZIP 文件", Icon: "archive-line"},
		{ID: "open-export-dir", Title: "打开导出目录", Hint: "在文件管理器中查看导出的工程", Icon: "folder-open-line"},
		{ID: "compile", Title: "编译固件…", Hint: "输出 .elf / .bin / .hex", Icon: "terminal-box-line", Shortcut: "F7"},
		{ID: "build-flash", Title: "编译并烧录（一键联调）", Hint: "编译成功后自动打开烧录并写入芯片", Icon: "lightbulb-flash-line", Shortcut: "F8"},
		{ID: "compile-output-dir", Title: "打开固件输出目录", Hint: "查看 .elf / .bin / .hex 产物", Icon: "folder-3-line"},
		{ID: "flash", Title: "烧录固件…", Hint: "烧录上次编译结果", Icon: "lightbulb-flash-line"},
		{ID: "serial", Title: "打开串口监视器", Hint: "查看本机串口日志", Icon: "terminal-box-line", Shortcut: "Ctrl+Shift+M"},
		{ID: "pinout", Title: "打开引脚图…", Hint: "引脚占用与冲突", Icon: "map-pin-line"},
		{ID: "fix-health", Title: "一键修复工程体检问题", Hint: "补齐初始化/字库、串联断链并迁移冲突引脚", Icon: "magic-line"},
		{ID: "hardware-review", Title: "AI 硬件安全审查", Hint: "跨芯片引脚约束、5V/ADC 裕量、总线冲突与供电预算扫描", Icon: "shield-check-line"},
		{ID: "hardware-eco", Title: "AI 辅助工程改版（换型 ECO）", Hint: "主控换型、引脚重映射、外设实例联动与前后复验", Icon: "swap-box-line"},
		{ID: "connect-selected", Title: "串联所选代码块", Hint: "按画布顺序自动连成一条流程", Icon: "link", Shortcut: "Ctrl+Shift+L"},
		{ID: "fix-pins", Title: "一键修复全部引脚冲突", Hint: "自动把冲突引脚迁移到空闲引脚，不删除积木", Icon: "tools-line"},
		{ID: "tidy-project", Title: "一键整理整个工程", Hint: "修复工程问题、引脚冲突并自动布局全部画布", Icon: "magic-line"},
		{ID: "copy-pinout", Title: "复制接线清单（Markdown）", Hint: "按当前工程引脚占用生成接线表", Icon: "clipboard-line"},
		{ID: "copy-pinout-csv", Title: "复制接线清单（CSV）", Hint: "可直接粘贴到 Excel / 表格", Icon: "file-copy-line"},
		{ID: "settings", Title: "工程设置…", Hint: "芯片、平台与工具链", Icon: "settings-3-line"},
		{ID: "versions", Title: "版本历史 / 快照…", Hint: "查看与恢复历史版本", Icon: "history-line"},
		{ID: "ai", Title: "打开对话式 AI 助手", Hint: "用自然语言修改工程", Icon: "robot-2-line", Shortcut: "Ctrl+B"},
		{ID: "layout", Title: "自动布局当前画布", Hint: "按连线整理积木", Icon: "flow-chart"},
		{ID: "fit", Title: "适应画布", Hint: "显示全部积木", Icon: "fullscreen-line"},
		{ID: "add-routine", Title: "新建子程序画布", Hint: "新增 C 函数画布", Icon: "add-line"},
		{ID: "duplicate", Title: "复制所选代码块", Hint: "连同连线一起复制", Icon: "file-copy-line", Shortcut: "Ctrl+D"},
		{ID: "batch-params", Title: "批量设置公共参数…", Hint: "多选积木后统一修改共同参数", Icon: "equalizer-line"},
		{ID: "select-similar", Title: "选择同类积木", Hint: "一键选中与当前积木同型号 / 同类型的全部积木", Icon: "shape-line", Shortcut: "Ctrl+Shift+K"},
		{ID: "batch-pins", Title: "批量分配空闲引脚…", Hint: "为多选的同类积木顺序分配互不冲突的空闲引脚", Icon: "map-pin-line"},
		{ID: "select-all", Title: "全选当前画布代码块", Hint: "选择全部积木", Icon: "shape-line", Shortcut: "Ctrl+A"},
		{ID: "theme", Title: "切换深浅主题", Hint: "深色 / 浅色", Icon: "moon-line"},
		{ID: "guide", Title: "打开上手指南", Hint: "使用说明与快捷键", Icon: "book-open-line"},
	}
	for _, s := range a.snippets {
		hint := fmt.Sprintf("代码片段 · %d 个代码块", len(s.Blocks))
		if strings.TrimSpace(s.Description) != "" {
			hint = s.Description + " · " + hint
		}
		cmds = append(cmds, QuickCommand{
			ID:    "snippet:" + s.ID,
			Title: "插入片段：" + s.Name,
			Hint:  hint,
			Icon:  "stack-line",
		})
	}
	for _, r := range a.proj.Routines {
		if r == nil {
			continue
		}
		cmds = append(cmds, QuickCommand{
			ID:    "routine:" + r.ID,
			Title: "跳转到子程序：" + r.Name,
			Hint:  fmt.Sprintf("%d 个积木", len(r.Blocks)),
			Icon:  "function-line",
		})
	}
	for _, path := range a.sourcePathsForUI() {
		cmds = append(cmds, QuickCommand{
			ID:    "source:" + path,
			Title: "打开源码：" + path,
			Hint:  "源码编辑器",
			Icon:  "file-code-line",
		})
	}
	// Templates are searchable directly from the palette so users can jump from
	// "I need a greenhouse project" to a working graph without opening the
	// template browser first.
	for _, t := range ListProjectTemplates() {
		if strings.TrimSpace(t.ID) == "" || strings.TrimSpace(t.Name) == "" {
			continue
		}
		hintParts := make([]string, 0, 3)
		if desc := strings.TrimSpace(t.Description); desc != "" {
			hintParts = append(hintParts, fitRunes(desc, 34))
		}
		if cat := TemplateCategoryOf(t); cat != "" {
			hintParts = append(hintParts, cat)
		}
		if chip := strings.TrimSpace(t.Chip); chip != "" {
			hintParts = append(hintParts, chip)
		}
		if len(hintParts) == 0 {
			hintParts = append(hintParts, "预设模板")
		}
		cmds = append(cmds, QuickCommand{
			ID:    "template:" + t.ID,
			Title: "用模板新建：" + t.Name,
			Hint:  strings.Join(hintParts, " · "),
			Icon:  "file-add-line",
		})
	}
	// Recently opened projects are one keystroke away; matching works on both
	// the project name and its path.
	const maxRecentCommands = 8
	for i, entry := range a.recentProjects {
		if i >= maxRecentCommands {
			break
		}
		if strings.TrimSpace(entry.Path) == "" {
			continue
		}
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			name = entry.Path
		}
		cmds = append(cmds, QuickCommand{
			ID:    "recent:" + entry.Path,
			Title: "打开最近工程：" + name,
			Hint:  entry.Path,
			Icon:  "history-line",
		})
	}
	return cmds
}

func (a *App) openCommandPalette() {
	if a.dialogBusy {
		return
	}
	a.resetSmartWireInsertTarget()
	a.commandOpen = true
	a.commandQuery = ""
	a.commandActive = 0
	a.commandLastQuery = ""
	a.commandScroll = ui.ScrollState{}
	a.commandInsertOnly = false
	a.commandInsertUsePos = false
}

func (a *App) runQuickCommand(id string) bool {
	a.commandOpen = false
	switch id {
	case "search":
		a.openSearchDialog()
	case "snippets":
		a.openSnippetLibrary()
	case "save-snippet":
		a.openSnippetSaveDialog()
	case "quick-insert":
		a.openQuickInsertPalette()
	case "smart-wire":
		if !a.openQuickInsertSmartForSelection() {
			a.toast("先选中一条连线或一个普通顺序积木，再使用自动接线插入")
		}
	case "delete-bridge":
		a.deleteSelectedWithBridge()
	case "new-template":
		a.startTemplates()
	case "save-template":
		a.openTemplateSaveDialog(false)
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
	case "export-zip":
		a.startExportZip()
	case "open-export-dir":
		a.openLastExportDirAction()
	case "compile":
		a.startCompile()
	case "build-flash":
		a.startCompileAndFlash()
	case "compile-output-dir":
		a.openCompileOutputDirAction()
	case "flash":
		a.openFlashDialog()
	case "serial":
		a.openSerialDialog()
	case "pinout":
		a.openPinout("")
	case "fix-health":
		a.autoFixAllProjectIssues()
	case "hardware-review":
		a.openHardwareReview()
	case "hardware-eco":
		a.openHardwareECO()
	case "connect-selected":
		a.connectSelectedBlocks()
	case "fix-pins":
		a.autoFixAllPinConflicts()
	case "tidy-project":
		a.tidyProjectAction()
	case "copy-pinout":
		a.copyPinMapMarkdown()
	case "copy-pinout-csv":
		a.copyPinMapCSV()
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
	case "batch-params":
		a.openBatchParamDialog()
	case "select-similar":
		a.selectSimilarBlocksAction()
	case "batch-pins":
		a.openBatchPinDialog()
	case "select-all":
		a.centerTab = 0
		a.selectAllCanvasBlocks()
	case "theme":
		a.themeDark = !a.themeDark
	case "guide":
		a.guideOpen = true
	default:
		if strings.HasPrefix(id, "snippet:") {
			sid := strings.TrimPrefix(id, "snippet:")
			a.insertSnippet(sid, false, 0, 0)
			return true
		}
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
		if strings.HasPrefix(id, "template:") {
			tid := strings.TrimPrefix(id, "template:")
			t := TemplateByID(tid)
			if t == nil {
				return false
			}
			a.newFromTemplate(*t)
			return true
		}
		if strings.HasPrefix(id, "recent:") {
			path := strings.TrimPrefix(id, "recent:")
			if strings.TrimSpace(path) == "" {
				return false
			}
			a.beginOpenProject(path)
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
	if a.commandLastQuery != a.commandQuery {
		a.commandActive = 0
		a.commandLastQuery = a.commandQuery
		a.commandScroll.Y = 0
	}
	var rows []commandPaletteRow
	if a.cmdPaletteCacheValid &&
		a.cmdPaletteCacheQuery == a.commandQuery &&
		a.cmdPaletteCacheInsert == a.commandInsertOnly &&
		a.cmdPaletteCacheProjRev == a.projectRev &&
		a.cmdPaletteCacheWireEdge == a.wireInsertEdgeID &&
		a.cmdPaletteCacheWireBlk == a.wireInsertAfterID &&
		a.cmdPaletteCacheSnips == len(a.snippets) &&
		a.cmdPaletteCacheRecents == len(a.recentProjects) &&
		a.cmdPaletteCacheDataRev == a.uiDataRev &&
		a.cmdPaletteCacheSDKRev == currentChipSDKSummaryRev() {
		rows = a.cmdPaletteCacheRows
	} else {
		rows = a.commandPaletteRows(a.commandQuery)
		a.cmdPaletteCacheValid = true
		a.cmdPaletteCacheQuery = a.commandQuery
		a.cmdPaletteCacheInsert = a.commandInsertOnly
		a.cmdPaletteCacheProjRev = a.projectRev
		a.cmdPaletteCacheWireEdge = a.wireInsertEdgeID
		a.cmdPaletteCacheWireBlk = a.wireInsertAfterID
		a.cmdPaletteCacheSnips = len(a.snippets)
		a.cmdPaletteCacheRecents = len(a.recentProjects)
		a.cmdPaletteCacheDataRev = a.uiDataRev
		a.cmdPaletteCacheSDKRev = currentChipSDKSummaryRev()
		a.cmdPaletteCacheRows = rows
	}
	activeIdx := a.commandPaletteActiveIndex(len(rows))
	dialogBase(c, &a.commandOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			if c.Shortcut(0, ui.KeyDown) {
				a.moveCommandPaletteActive(1, len(rows))
				a.redraw()
			}
			if c.Shortcut(0, ui.KeyUp) {
				a.moveCommandPaletteActive(-1, len(rows))
				a.redraw()
			}
			if c.Shortcut(0, ui.KeyEscape) {
				a.commandOpen = false
				a.redraw()
			}
			title := "命令面板"
			hint := "输入命令、模板、最近工程或积木名称，↑↓ 选择，回车执行"
			iconName := "lightbulb-flash-line"
			placeholder := "搜索命令、模板、工程或直接插入积木（支持拼音 / 首字母）…"
			if a.commandInsertOnly {
				title = "快速插入积木"
				hint = "搜索积木 / 传感器 / 模组，支持拼音与首字母，↑↓ 选择，回车或点击插入到画布"
				iconName = "add-line"
				placeholder = "输入名称搜索积木，如 OLED、YYFMQ、DHT11…"
			}
			if a.wireInsertEdgeID != "" {
				title = "在连线中插入积木"
				edgeDesc := a.smartWireEdgeLabel(a.currentRoutine(), a.wireInsertEdgeID)
				hint = "选择顺序积木，插入后自动接在连线两端之间并保留前后接线"
				if edgeDesc != "" {
					hint = "当前连线：" + edgeDesc + " · 选择顺序积木后自动接入"
				}
				iconName = "flow-chart"
				placeholder = "搜索要插入到这条连线中的积木…"
			} else if a.wireInsertAfterID != "" {
				title = "在所选后接积木"
				afterDesc := a.smartWireAfterLabel(a.wireInsertAfterID)
				hint = "选择顺序积木，添加后自动接在当前链路中"
				if afterDesc != "" {
					hint = "接在「" + afterDesc + "」之后 · 选择顺序积木后自动接线"
				}
				iconName = "flow-chart"
				placeholder = "搜索要接在后面的积木…"
			}
			dialogHeader(c, p, iconName, title, hint, func() { a.commandOpen = false })
			ui.Row(c).FillWidth().Shrink(0).Padding(4, 20, 10, 20).Children(func() {
				inp := ui.TextInput(c, &a.commandQuery).FillWidth().FontSize(12.5).Label(T("搜索")).Placeholder(placeholder)
				inp.OnSubmit(func() {
					if a.runFirstCommandPaletteResult() {
						a.redraw()
					}
				})
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			q := strings.ToLower(strings.TrimSpace(a.commandQuery))
			renderCommand := func(cmd QuickCommand, active bool, idx int) {
				btn := ui.ButtonBase(c).FillWidth().Height(46).Padding(6, 10).Gap(10).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if active {
					btn = btn.Background(p.AccentSoft)
				} else {
					hoverBg(btn, p.Hover, 8)
				}
				if btn.Clicked() {
					a.commandActive = idx
					a.runQuickCommand(cmd.ID)
					a.redraw()
				}
				btn.Children(func() {
					ui.Icon(c, remixIcon(cmd.Icon)).FontSize(16).TextColor(p.Accent).Shrink(0)
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						searchHighlightElement(c, p, cmd.Title, a.commandQuery, 12.3, p.Text, true).SingleLine()
						searchHighlightElement(c, p, cmd.Hint, a.commandQuery, 10.2, p.Text3, false).SingleLine()
					})
					if cmd.Shortcut != "" {
						badge(c, p, cmd.Shortcut, p.Text3, p.Surface2)
					}
				})
			}
			renderInsert := func(e QuickInsertEntry, active bool, idx int) {
				btn := ui.ButtonBase(c).FillWidth().Height(46).Padding(6, 10).Gap(10).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if active {
					btn = btn.Background(p.AccentSoft)
				} else {
					hoverBg(btn, p.Hover, 8)
				}
				if btn.Clicked() {
					a.commandActive = idx
					a.insertQuickEntry(e, a.commandInsertOnly && a.commandInsertUsePos, a.commandInsertWX, a.commandInsertWY)
				}
				btn.Children(func() {
					iconName := e.Icon
					if iconName == "" {
						iconName = "add-line"
					}
					ui.Box(c).Width(30).Height(30).Radius(8).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
						ui.Icon(c, remixIcon(iconName)).FontSize(15).TextColor(p.Accent)
					})
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						searchHighlightElement(c, p, e.Label, a.commandQuery, 12.3, p.Text, true).SingleLine()
						hint := a.smartWireEntryHint(e)
						searchHighlightElement(c, p, hint, a.commandQuery, 10.2, p.Text3, false).SingleLine()
					})
					badge(c, p, "插入", p.Accent, p.AccentSoft)
				})
			}
			if len(rows) == 0 {
				msg := "没有匹配的命令或积木"
				if a.commandInsertOnly && q == "" {
					msg = "输入关键词搜索可插入的积木、传感器与无线模组"
				} else if a.commandInsertOnly {
					msg = "没有匹配的积木，换个关键词试试"
				}
				ui.Column(c).Grow(1).FillWidth().Padding(26, 20).Children(func() {
					textT(c, msg).FontSize(11.5).TextColor(p.Text3).SingleLine()
				})
			} else {
				type cmdDisplayRow struct {
					isHeader bool
					icon     string
					title    string
					badge    string
					rowIdx   int
				}
				insertTotal := 0
				templateTotal := 0
				for _, row := range rows {
					switch row.section {
					case "insert":
						insertTotal++
					case "template":
						templateTotal++
					}
				}
				display := make([]cmdDisplayRow, 0, len(rows)+2)
				insertHeaderShown := false
				templateHeaderShown := false
				for i, row := range rows {
					if !a.commandInsertOnly && row.section == "insert" && !insertHeaderShown {
						display = append(display, cmdDisplayRow{isHeader: true, icon: "add-line", title: "插入积木到画布", badge: fmt.Sprintf("%d 个结果", insertTotal)})
						insertHeaderShown = true
					}
					if !a.commandInsertOnly && row.section == "template" && !templateHeaderShown {
						display = append(display, cmdDisplayRow{isHeader: true, icon: "book-open-line", title: "模板库", badge: fmt.Sprintf("%d 个结果", templateTotal)})
						templateHeaderShown = true
					}
					display = append(display, cmdDisplayRow{rowIdx: i})
				}
				ui.List(c.Key("cmd-palette-list"), &a.cmdPaletteListState, len(display), func(i int) {
					d := display[i]
					if d.isHeader {
						sectionLabel(c, p, d.icon, d.title, d.badge)
						return
					}
					row := rows[d.rowIdx]
					active := d.rowIdx == activeIdx
					if row.command {
						renderCommand(row.cmd, active, d.rowIdx)
						return
					}
					renderInsert(row.insert, active, d.rowIdx)
				}).TrackScroll(&a.commandScroll).Grow(1).FillWidth().Padding(8, 14, 12, 14).Gap(4)
			}
			dialogFooterRow(c, p, func() {
				textT(c, "↑↓ 选择 · Enter 执行 · Esc 关闭").FontSize(10.5).TextColor(p.Text3).SingleLine().Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭命令面板")
				if closeBtn.Clicked() {
					a.commandOpen = false
				}
			})
		})
	})
}
