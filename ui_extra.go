package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ---- Live symbol table cache ----

func (a *App) symbolTable() *SymbolTable {
	if a.symCache == nil || a.symDirty {
		a.symCache = BuildSymbolTable(a.proj)
		a.symDirty = false
	}
	return a.symCache
}

// ---- Multi-selection helpers ----

func (a *App) isBlockSelected(id string) bool {
	if id == "" {
		return false
	}
	if a.selectedBlockIDs != nil && a.selectedBlockIDs[id] {
		return true
	}
	return a.selectedBlockID == id
}

func (a *App) selectedBlockSet() map[string]bool {
	set := map[string]bool{}
	for id, on := range a.selectedBlockIDs {
		if on && id != "" {
			set[id] = true
		}
	}
	if len(set) == 0 && a.selectedBlockID != "" {
		set[a.selectedBlockID] = true
	}
	return set
}

func (a *App) selectedBlockIDsInOrder() []string {
	r := a.currentRoutine()
	if r == nil {
		return nil
	}
	set := a.selectedBlockSet()
	ids := []string{}
	for _, b := range r.Blocks {
		if set[b.ID] {
			ids = append(ids, b.ID)
		}
	}
	return ids
}

func (a *App) toggleBlockSelection(id string) {
	if id == "" {
		return
	}
	if a.selectedBlockIDs == nil {
		a.selectedBlockIDs = map[string]bool{}
	}
	if a.selectedBlockID != "" {
		a.selectedBlockIDs[a.selectedBlockID] = true
	}
	if a.selectedBlockIDs[id] {
		delete(a.selectedBlockIDs, id)
		if a.selectedBlockID == id {
			a.selectedBlockID = ""
			if r := a.currentRoutine(); r != nil {
				for _, b := range r.Blocks {
					if a.selectedBlockIDs[b.ID] {
						a.selectedBlockID = b.ID
						break
					}
				}
			}
		}
	} else {
		a.selectedBlockIDs[id] = true
		a.selectedBlockID = id
	}
	a.selectedEdgeID = ""
	a.editSessionActive = false
	if a.selectedBlockID == "" {
		a.paramBufs = map[string]*string{}
		a.labelEdit = ""
	} else {
		a.refreshBlockBuffers()
	}
}

func (a *App) applyMarqueeSelection() {
	r := a.currentRoutine()
	if r == nil {
		return
	}
	minX, maxX := a.marqueeStartWX, a.marqueeCurWX
	if minX > maxX {
		minX, maxX = maxX, minX
	}
	minY, maxY := a.marqueeStartWY, a.marqueeCurWY
	if minY > maxY {
		minY, maxY = maxY, minY
	}
	next := map[string]bool{}
	if a.marqueeAdd {
		for id, on := range a.marqueeBase {
			if on {
				next[id] = true
			}
		}
	}
	chosen := []string{}
	for _, b := range r.Blocks {
		bx, by, bw, bh := blockBounds(b)
		hit := bx+bw >= minX && bx <= maxX && by+bh >= minY && by <= maxY
		if hit {
			if !next[b.ID] {
				chosen = append(chosen, b.ID)
			}
			next[b.ID] = true
		}
	}
	a.selectedBlockIDs = next
	a.selectedEdgeID = ""
	primary := a.selectedBlockID
	if primary == "" || !next[primary] {
		primary = ""
		if len(chosen) > 0 {
			primary = chosen[len(chosen)-1]
		} else {
			for _, b := range r.Blocks {
				if next[b.ID] {
					primary = b.ID
					break
				}
			}
		}
	}
	a.selectedBlockID = primary
	if primary == "" {
		a.paramBufs = map[string]*string{}
		a.labelEdit = ""
	} else {
		a.refreshBlockBuffers()
	}
}

// ---- Bulk block actions ----

func (a *App) deleteSelectedBlocks() {
	ids := a.selectedBlockIDsInOrder()
	if len(ids) == 0 {
		b, r := a.selectedBlock()
		if b == nil || r == nil {
			return
		}
		ids = []string{b.ID}
	}
	r := a.currentRoutine()
	a.pushUndo()
	for _, id := range ids {
		a.proj.RemoveBlock(r, id)
	}
	a.clearSelection()
	a.editSessionActive = false
	a.symDirty = true
	a.status = fmt.Sprintf("已删除 %d 个代码块", len(ids))
}

func (a *App) duplicateSelectedBlocks() {
	r := a.currentRoutine()
	ids := a.selectedBlockIDsInOrder()
	if len(ids) == 0 {
		b, _ := a.selectedBlock()
		if b == nil {
			return
		}
		ids = []string{b.ID}
	}
	a.pushUndo()
	oldToNew := map[string]string{}
	created := []*Block{}
	for _, id := range ids {
		nb := a.proj.DuplicateBlock(r, id)
		if nb == nil {
			continue
		}
		created = append(created, nb)
		oldToNew[id] = nb.ID
	}
	if len(created) == 0 {
		a.undo = a.undo[:len(a.undo)-1]
		a.syncDirtyFromBaseline()
		return
	}
	// Preserve edges between duplicated blocks.
	for _, e := range r.Edges {
		nf, ok1 := oldToNew[e.From]
		nt, ok2 := oldToNew[e.To]
		if ok1 && ok2 {
			a.proj.AddEdge(r, nf, e.FromPort, nt, e.ToPort)
		}
	}
	if len(created) > 1 {
		a.selectedBlockIDs = map[string]bool{}
		for _, nb := range created {
			a.selectedBlockIDs[nb.ID] = true
		}
		a.selectedBlockID = created[len(created)-1].ID
		a.selectedEdgeID = ""
		a.refreshBlockBuffers()
	} else {
		a.selectBlock(created[0].ID)
	}
	a.symDirty = true
	a.syncEditors()
	a.status = fmt.Sprintf("已复制 %d 个代码块", len(created))
}

// rotationFlowLabel names the side the block's input/head points to.
func rotationFlowLabel(rot int) string {
	switch normalizeRotation(rot) {
	case 1:
		return "头在上 · 向下流"
	case 2:
		return "头在右 · 向左流"
	case 3:
		return "头在下 · 向上流"
	default:
		return "头在左 · 向右流"
	}
}

// rotateBlockCW turns one block 90° clockwise around its center and keeps the
// card anchored in place by adjusting the top-left bounding-box coordinate.
func rotateBlockCW(b *Block) {
	if b == nil {
		return
	}
	oldW, oldH := blockSize(b)
	cx, cy := b.X+oldW/2, b.Y+oldH/2
	b.Rotation = normalizeRotation(normalizeRotation(b.Rotation) + 1)
	newW, newH := blockSize(b)
	b.X = clampBlockCoord(cx - newW/2)
	b.Y = clampBlockCoord(cy - newH/2)
}

// rotateSelectedBlocks is bound to Space while the canvas has focus and to the
// toolbar/context-menu rotate actions.
func (a *App) rotateSelectedBlocks() {
	r := a.currentRoutine()
	if r == nil {
		return
	}
	ids := a.selectedBlockIDsInOrder()
	if len(ids) == 0 {
		a.status = "先选中要旋转的代码块，再按空格"
		return
	}
	a.pushUndo()
	rotated := 0
	label := ""
	for _, id := range ids {
		b := r.BlockByID(id)
		if b == nil {
			continue
		}
		rotateBlockCW(b)
		rotated++
		if len(ids) == 1 {
			label = BlockLabel(b, a.proj)
		}
	}
	if rotated == 0 {
		a.undo = a.undo[:len(a.undo)-1]
		return
	}
	a.editSessionActive = false
	if rotated == 1 {
		b := r.BlockByID(ids[0])
		a.status = "已旋转代码块：" + label + "（" + rotationFlowLabel(b.Rotation) + "）"
	} else {
		a.status = fmt.Sprintf("已将 %d 个代码块顺时针旋转 90°", rotated)
	}
}

// encapsulateSelected wraps the selected blocks into a new subroutine routine
// and replaces them on the current canvas with a single "调用子程序" block.
func (a *App) encapsulateSelected() {
	r := a.currentRoutine()
	if r == nil {
		return
	}
	ids := a.selectedBlockIDsInOrder()
	if len(ids) == 0 {
		a.toast("请先框选或按住 Ctrl 点击选中要封装的代码块")
		return
	}
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	blocks := []*Block{}
	var minX, minY, maxX, maxY float32
	first := true
	for _, b := range r.Blocks {
		if !selected[b.ID] {
			continue
		}
		blocks = append(blocks, b)
		bx, by, bw, bh := blockBounds(b)
		if first {
			minX, minY, maxX, maxY = bx, by, bx+bw, by+bh
			first = false
		} else {
			if bx < minX {
				minX = bx
			}
			if by < minY {
				minY = by
			}
			if bx+bw > maxX {
				maxX = bx + bw
			}
			if by+bh > maxY {
				maxY = by + bh
			}
		}
	}
	if len(blocks) == 0 {
		return
	}
	internalEdges := []Edge{}
	incoming := []Edge{}
	outgoing := []Edge{}
	for _, e := range r.Edges {
		fromSel := selected[e.From]
		toSel := selected[e.To]
		switch {
		case fromSel && toSel:
			internalEdges = append(internalEdges, e)
		case !fromSel && toSel:
			incoming = append(incoming, e)
		case fromSel && !toSel:
			outgoing = append(outgoing, e)
		}
	}
	// Unique subroutine ID / C function name / display name.
	n := 1
	for {
		if a.proj.RoutineByID(fmt.Sprintf("module_%d", n)) == nil {
			break
		}
		n++
	}
	routineID := fmt.Sprintf("module_%d", n)
	funcName := fmt.Sprintf("tile_module_%d", n)
	for a.proj.RoutineByName("封装模块 "+fmt.Sprintf("%d", n)) != nil {
		n++
		routineID = fmt.Sprintf("module_%d", n)
		funcName = fmt.Sprintf("tile_module_%d", n)
	}
	displayName := fmt.Sprintf("封装模块 %d", n)

	a.pushUndo()
	// Remove selected blocks (and all incident edges) from the source routine.
	for _, b := range blocks {
		a.proj.RemoveBlock(r, b.ID)
	}
	// Build the encapsulated subroutine.
	sub := &Routine{
		ID:        routineID,
		Name:      displayName,
		Signature: fmt.Sprintf("void %s(void)", funcName),
		Blocks:    blocks,
		Edges:     []Edge{},
	}
	a.proj.Routines = append(a.proj.Routines, sub)
	for _, e := range internalEdges {
		a.proj.AddEdge(sub, e.From, e.FromPort, e.To, e.ToPort)
	}
	a.proj.AutoLayout(sub)
	// Replace the selected region with a call block.
	callX := maxX + 70
	callY := minY + (maxY-minY-blockHeight)/2
	call := a.proj.AddBlock(r, "call.routine", callX, callY)
	if call == nil {
		return
	}
	call.Params["routine"] = sub.ID
	call.Label = "调用 " + displayName
	for _, e := range incoming {
		a.proj.AddEdge(r, e.From, e.FromPort, call.ID, "in")
	}
	for _, e := range outgoing {
		a.proj.AddEdge(r, call.ID, "out", e.To, e.ToPort)
	}
	a.selectBlock(call.ID)
	a.symDirty = true
	a.editSessionActive = false
	a.syncEditors()
	msg := fmt.Sprintf("已将 %d 个代码块封装为子程序「%s」", len(blocks), displayName)
	if len(outgoing) > 1 {
		msg += fmt.Sprintf("（注意：有 %d 条出口连线，生成时“调用子程序”块只沿第一条继续）", len(outgoing))
	}
	a.status = msg
	a.toast(msg)
	a.requestFit()
}

// ---- Project settings draft ----

func cloneProjectSettings(s ProjectSettings) ProjectSettings {
	out := s
	out.Defines = append([]string{}, s.Defines...)
	out.IncludePaths = append([]string{}, s.IncludePaths...)
	out.Libraries = append([]string{}, s.Libraries...)
	return out
}

func (a *App) fillSettingsFields() {
	a.settingsDefines = joinListField(a.settingsDraft.Defines)
	a.settingsIncludes = joinListField(a.settingsDraft.IncludePaths)
	a.settingsLibraries = joinListField(a.settingsDraft.Libraries)
	a.settingsLinker = a.settingsDraft.LinkerScript
	a.settingsStartup = a.settingsDraft.StartupFile
}

func (a *App) openSettingsDialog() {
	if a.proj.Settings.TargetPlatform == "" {
		a.proj.EnsureSettings()
	}
	a.settingsDraft = cloneProjectSettings(a.proj.Settings)
	a.settingsChip = a.proj.Chip
	a.fillSettingsFields()
	a.settingsOpen = true
}

func (a *App) resetSettingsDraft() {
	chip := a.settingsChip
	if ChipByName(chip) == nil {
		chip = a.proj.Chip
	}
	a.settingsDraft = DefaultProjectSettings(chip)
	a.fillSettingsFields()
}

func (a *App) applySettingsDraft() {
	a.settingsDraft.Defines = splitListField(a.settingsDefines)
	a.settingsDraft.IncludePaths = splitListField(a.settingsIncludes)
	a.settingsDraft.Libraries = splitListField(a.settingsLibraries)
	a.settingsDraft.LinkerScript = strings.TrimSpace(a.settingsLinker)
	a.settingsDraft.StartupFile = strings.TrimSpace(a.settingsStartup)
	s := cloneProjectSettings(a.settingsDraft)
	p := a.proj
	chipChanged := false
	if ChipByName(a.settingsChip) != nil && a.settingsChip != p.Chip {
		chipChanged = true
	}
	a.markEdit()
	if chipChanged {
		p.Chip = a.settingsChip
		p.NormalizeForChip()
		a.clearSelection()
		recordChipUsage(a.settingsChip)
	}
	p.Settings = s
	p.NormalizeSettings()
	a.settingsOpen = false
	a.symDirty = true
	a.syncEditors()
	a.status = fmt.Sprintf("工程设置已应用：芯片=%s，平台=%s，编译器=%s，标准=%s，优化=%s", p.Chip, p.Settings.TargetPlatform, p.Settings.Toolchain, p.Settings.CStandard, p.Settings.OptLevel)
	a.toast("工程设置已应用，导出时将只生成当前目标平台工程")
}

// ---- Single-file import ----

func (a *App) startImportFile() {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	if isBrowserRuntime() {
		go func() {
			base, raw, err := browserPickSingleFile(".c,.h,.cpp,.hpp,.cc,.hh")
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("选择源文件失败：" + err.Error())
					return
				}
				if base == "" || len(raw) == 0 {
					return
				}
				a.beginImportFileData(base, raw)
			})
		}()
		return
	}
	dir := a.lastImportDir
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择要导入的单个 C / H 源文件（文件级导入）",
			DefaultPath: dir,
			Filters: []mygo.FileFilter{
				{Name: "C / C++ 源文件与头文件", Extensions: []string{"c", "h", "cpp", "hpp", "cc", "hh"}},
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
			a.beginImportFile(chosen)
		})
	}()
}

func (a *App) beginImportFile(chosen string) {
	chosen = strings.TrimSpace(chosen)
	if chosen == "" {
		return
	}
	a.guardUnsaved("导入单个 C/H 文件（会替换当前工程）", func() {
		a.startImportFileParse(chosen)
	})
}

func (a *App) beginImportFileData(base string, raw []byte) {
	base = strings.TrimSpace(base)
	if base == "" {
		return
	}
	a.guardUnsaved("导入单个 C/H 文件（会替换当前工程）", func() {
		a.startImportFileDataParse(base, raw)
	})
}

func (a *App) startImportFileParse(chosen string) {
	a.dialogBusy = true
	a.lastImportDir = filepath.Dir(chosen)
	a.busyText = "正在解析源文件：" + filepath.Base(chosen) + " …"
	a.status = "正在把单个源文件转换为可视化块…"
	go func() {
		proj, report, err := ImportSourceFile(chosen)
		a.finishSingleFileImport(filepath.Base(chosen), proj, report, err)
	}()
}

func (a *App) startImportFileDataParse(base string, raw []byte) {
	a.dialogBusy = true
	a.busyText = "正在解析源文件：" + base + " …"
	a.status = "正在把单个源文件转换为可视化块…"
	go func() {
		proj, report, err := ImportSourceFileFromMemory(base, raw)
		a.finishSingleFileImport(base, proj, report, err)
	}()
}

func (a *App) finishSingleFileImport(base string, proj *Project, report *ImportReport, err error) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		a.busyText = ""
		a.dialogBusy = false
		if err != nil {
			a.status = "导入文件失败：" + err.Error()
			a.toast("导入文件失败：" + err.Error())
			return
		}
		a.pushUndo()
		a.proj = proj
		a.projectPath = ""
		a.markProjectUnsavedNew()
		a.syncRememberedExportDir()
		a.symDirty = true
		a.curRoutineID = proj.MainRoutine
		a.clearSelection()
		a.pendingFit = true
		a.centerTab = 0
		a.leftTab = 1
		a.editSessionActive = false
		a.syncEditors()
		a.status = fmt.Sprintf("单文件导入完成：%s，函数 %d 个 / 子程序 %d 个，图形块 %d，原生兜底 %d（尚未保存，Ctrl+S 保存）", base, report.Functions, report.Routines, report.PatternBlocks, report.FallbackBlocks)
		a.toast(fmt.Sprintf("已导入文件「%s」：%d 个函数，%d 个图形块，%d 个原生兜底块（未保存，Ctrl+S 保存）", base, report.Functions, report.PatternBlocks, report.FallbackBlocks))
	})
}

// ---- Symbol panel (right sidebar) ----

func symbolNames(list []Symbol, max int) string {
	if len(list) == 0 {
		return "（无）"
	}
	names := []string{}
	seen := map[string]bool{}
	for _, s := range list {
		if s.Name == "" || seen[s.Name] {
			continue
		}
		seen[s.Name] = true
		names = append(names, s.Name)
	}
	sort.Strings(names)
	if len(names) > max {
		rest := len(names) - max
		names = append(names[:max], fmt.Sprintf("… +%d", rest))
	}
	return strings.Join(names, "、")
}

func (a *App) symbolSection(c *ui.Context, p palette) {
	sym := a.symbolTable()
	if sym == nil {
		return
	}
	symCard := ui.Column(c).FillWidth().Gap(6).Padding(10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("braces-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			ui.Text(c, "实时符号表").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
			iconBadge(c, "node-tree", fmt.Sprintf("%d 项", sym.SymbolCount()), p.Accent, p.AccentSoft)
		})
		ui.Text(c, fmt.Sprintf("变量 %d · 函数 %d · 子程序 %d · 宏 %d · 模块 %d · 引脚 %d", len(sym.Variables), len(sym.Functions), len(sym.Routines), len(sym.Macros), len(sym.Modules), len(sym.Pins))).FontSize(10.6).TextColor(p.Text3).Wrap()
		row := func(label, value string) {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				ui.Text(c, label).FontSize(10).TextColor(p.Text4).SingleLine()
				ui.Text(c, value).FontSize(10.6).TextColor(p.Text2).Wrap().Selectable()
			})
		}
		row("变量 / 缓冲区", symbolNames(sym.Variables, 12))
		row("函数", symbolNames(sym.Functions, 10))
		row("子程序", symbolNames(sym.Routines, 10))
		if len(sym.Macros) > 0 {
			row("宏定义", symbolNames(sym.Macros, 12))
		}
		if len(sym.Modules) > 0 {
			row("无线模块", symbolNames(sym.Modules, 10))
		}
		if len(sym.Includes) > 0 {
			ui.Text(c, "头文件："+strings.Join(sym.Includes, " ")).FontSize(10.2).TextColor(p.Text4).Wrap()
		}
		if len(sym.Conflicts) > 0 {
			ui.Text(c, "提示："+strings.Join(sym.Conflicts, "；")).FontSize(10.2).TextColor(p.Warn).Wrap()
		}
	})
	symCard.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "refresh-line", "刷新实时符号表").Chosen() {
			a.symDirty = true
			a.status = "已刷新实时符号表"
		}
		m.Separator()
		if menuItem(m, "clipboard-line", "复制变量 / 缓冲区清单").Chosen() {
			a.copyTextValue("变量 / 缓冲区", strings.Join(symbolNamesList(sym.Variables), ", "))
		}
		if menuItem(m, "file-copy-line", "复制函数清单").Chosen() {
			a.copyTextValue("函数", strings.Join(symbolNamesList(sym.Functions), ", "))
		}
		if menuItem(m, "function-line", "复制子程序清单").Chosen() {
			a.copyTextValue("子程序", strings.Join(symbolNamesList(sym.Routines), ", "))
		}
		if menuItem(m, "clipboard-line", "复制完整符号摘要").Chosen() {
			a.copyTextValue("符号摘要", fmt.Sprintf("变量 %d · 函数 %d · 子程序 %d · 宏 %d · 模块 %d · 引脚 %d", len(sym.Variables), len(sym.Functions), len(sym.Routines), len(sym.Macros), len(sym.Modules), len(sym.Pins)))
		}
	})
}

// ---- Settings dialog ----

func (a *App) settingsDialog(c *ui.Context, p palette) {
	if !a.settingsOpen {
		return
	}
	ui.DialogBase(c, &a.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 760, 700)
		panel.Children(func() {
			dialogHeader(c, p, "settings-3-line", "工程设置 · 统一工程模型",
				"设置统一工程模型信息；导出时只生成当前选定的一个目标平台（Keil / CMake / 裸机 Makefile），并自动带编译器、宏、头文件路径、链接脚本与启动文件。",
				func() { a.settingsOpen = false })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 12, 20).Gap(10).Children(func() {
					// Selects in 2-column rows.
					selectCell := func(label, hint string, bind *string, opts []string) {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, label).FontSize(11).TextColor(p.Text3).SingleLine()
							ui.Select(c, bind, opts).FillWidth().FontSize(12).Label(label)
							if hint != "" {
								ui.Text(c, hint).FontSize(9.8).TextColor(p.Text4).Wrap()
							}
						})
					}
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, "目标芯片 chip").FontSize(11).TextColor(p.Text3).SingleLine()
							chipBtn := iconButton(c, "cpu-line", fitRunes(a.settingsChip, 26)+"  ▾", "打开芯片选择器：搜索 1 万+ MCU，按厂商 / 内核 / 系列分类筛选").FillWidth()
							if chipBtn.Clicked() {
								a.openChipPicker("settings")
							}
							ui.Text(c, "点击弹窗搜索选择；切换芯片后会按新芯片引脚表自动校正积木引脚").FontSize(9.8).TextColor(p.Text4).Wrap()
						})
						selectCell("目标平台 target", "每次只导出所选的一个目标：keil / cmake / makefile", &a.settingsDraft.TargetPlatform, validTargetPlatforms)
					})
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						selectCell("工具链 toolchain", "armcc6(AC6) / armcc5(AC5) / gnu(gcc) / c51(C51)", &a.settingsDraft.Toolchain, validToolchains)
						selectCell("C 标准", "c11 / c99 / gnu11", &a.settingsDraft.CStandard, validCStandards)
					})
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						selectCell("优化等级", "-O0 调试 … -Os 体积优化", &a.settingsDraft.OptLevel, validOptLevels)
						selectCell("浮点 ABI", "soft / softfp / hard", &a.settingsDraft.FloatABI, validFloatABIs)
					})
					ui.Text(c, "时钟配置：在画布拖入「时钟树配置」积木块设置时钟源（HSI/HSE/PLL）与主频，生成到 main() 开头；也可以在「业务代码」或内联 C 代码块里调用自定义 SystemClock_Config。Cortex-M 芯片未填写启动文件/链接脚本时，导出会自动生成通用 startup 与 .ld/.sct 模板；自定义填写后则使用你的文件路径。").FontSize(10.8).TextColor(p.Text3).Wrap()
					ui.Text(c, "宏定义（逗号或换行分隔）").FontSize(11).TextColor(p.Text3).SingleLine()
					ui.TextInput(c, &a.settingsDefines).FillWidth().FontSize(12).Label("宏定义").Placeholder("TILEMCU_GENERATED, USE_HAL_DRIVER")
					ui.Text(c, "头文件路径（逗号或换行分隔）").FontSize(11).TextColor(p.Text3).SingleLine()
					ui.TextInput(c, &a.settingsIncludes).FillWidth().FontSize(12).Label("头文件路径").Placeholder("Core/Inc, drivers")
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, "链接脚本路径（留空自动生成）").FontSize(11).TextColor(p.Text3).SingleLine()
							ui.TextInput(c, &a.settingsLinker).FillWidth().FontSize(12).Label("链接脚本路径").Placeholder("Core/Linker/generated_flash.ld")
						})
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, "启动文件路径（留空自动生成）").FontSize(11).TextColor(p.Text3).SingleLine()
							ui.TextInput(c, &a.settingsStartup).FillWidth().FontSize(12).Label("启动文件路径").Placeholder("Core/Startup/startup_armasm.s")
						})
					})
					ui.Text(c, "依赖库（逗号或换行分隔，如 cmsis、对应 HAL 库）").FontSize(11).TextColor(p.Text3).SingleLine()
					ui.TextInput(c, &a.settingsLibraries).FillWidth().FontSize(12).Label("依赖库").Placeholder("cmsis")
					ui.Column(c).FillWidth().Gap(4).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						ui.Text(c, "平台适配输出说明").FontSize(11.5).Bold().TextColor(p.Text2).SingleLine()
						ui.Text(c, "• Keil MDK-ARM：生成 MDK-ARM/<工程名>.uvprojx、startup_armasm.s 与 .sct 分散加载文件，支持 armcc5 / armcc6（AC6）切换、优化等级、宏与 IncludePath。").FontSize(10.8).TextColor(p.Text2).Wrap()
						ui.Text(c, "• CMake：生成 CMakeLists.txt、cmake/ 工具链文件、startup_gnu.s 与 .ld 链接脚本。").FontSize(10.8).TextColor(p.Text2).Wrap()
						ui.Text(c, "• 裸机 Makefile：生成 GNU Arm GCC Makefile（含 host `make sim` 仿真目标）、startup_gnu.s 与 .ld 链接脚本。").FontSize(10.8).TextColor(p.Text2).Wrap()
						ui.Text(c, "• 每次导出只输出当前目标对应的文件；在「导出设置」切换目标再次导出时，会自动清理上一次目标留在导出目录里的旧构建文件。").FontSize(10.8).TextColor(p.Text2).Wrap()
						ui.Text(c, "• 同时导出 blocks_schema.json（全部积木定义）与 Core/Inc/tile_app_config.h（宏与头文件去重结果）。").FontSize(10.8).TextColor(p.Text2).Wrap()
					})

					// Operation history timeline: every manual edit and AI operation has a node.
					SyncProjectHistory(a.proj)
					branch := HistoryBranchNodes(a.proj)
					curID := ""
					if a.proj.History != nil {
						curID = a.proj.History.Current
					}
					curIdx := -1
					for i, n := range branch {
						if n.ID == curID {
							curIdx = i
							break
						}
					}
					ui.Column(c).FillWidth().Gap(7).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("history-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
							ui.Text(c, "操作历史 · 可溯源回退 / 前进").FontSize(12).Bold().TextColor(p.Text).Grow(1).SingleLine()
							if HistoryCanForward(a.proj) {
								badge(c, p, "可前进", p.Accent, p.AccentSoft)
							} else {
								badge(c, p, "最新", p.Success, p.SuccessSoft)
							}
							fwd := iconButtonSmall(c, "arrow-right-line", "前进一步", "沿历史前进到较新的节点")
							if fwd.Clicked() {
								a.historyForward()
							}
						})
						ui.Text(c, "人工编辑和 AI 操作都会留下节点，随 .tilemcu 工程文件保存。回退后如果没有新修改，可以再前进回最新；如果回退后又编辑或让 AI 改工程，会丢弃旧的前进分支并生成新节点。").FontSize(10.2).TextColor(p.Text3).Wrap()
						if len(branch) == 0 {
							ui.Text(c, "暂无历史节点").FontSize(10.8).TextColor(p.Text4).SingleLine()
						}
						for idx, node := range branch {
							n := node
							isCur := n.ID == curID
							isFuture := curIdx >= 0 && idx > curIdx
							row := ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(6, 8).Radius(8).Background(p.Surface).Border(1, p.Border)
							if isCur {
								row = row.Border(1, p.Accent).Background(p.AccentSoft)
							} else if isFuture {
								row = row.Border(1, alphaColor(p.Accent, 0.35))
							}
							row.Children(func() {
								ui.Text(c, fmt.Sprintf("%02d", idx+1)).FontSize(10).TextColor(p.Text3).Width(20).SingleLine()
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
										badge(c, p, historyKindLabel(n.Kind), p.Text2, p.Surface3)
										ui.Text(c, n.Label).FontSize(11).Bold().TextColor(p.Text).SingleLine()
										if isCur {
											badge(c, p, "当前", p.Accent, p.Surface)
										} else if isFuture {
											badge(c, p, "未来分支", p.Warn, p.WarnSoft)
										}
									})
									detail := n.At
									if n.Detail != "" {
										detail += " · " + fitRunes(n.Detail, 54)
									}
									ui.Text(c, detail).FontSize(9.6).TextColor(p.Text3).SingleLine()
								})
								if !isCur {
									btnLabel := "回退到此"
									btnIcon := "arrow-go-back-line"
									if isFuture {
										btnLabel = "前进到此"
										btnIcon = "arrow-go-forward-line"
									}
									btn := iconButtonSmall(c, btnIcon, btnLabel, "切换工程内容到该历史节点")
									if btn.Clicked() {
										a.historyRestoreTo(n.ID)
									}
								}
							})
						}
					})
				})
			})
			dialogFooterRow(c, p, func() {
				reset := iconButton(c, "refresh-line", "恢复默认", "恢复当前芯片的默认工程设置")
				if reset.Clicked() {
					a.resetSettingsDraft()
				}
				ui.Box(c).Grow(1)
				cancel := iconButton(c, "close-line", "取消", "放弃修改并关闭工程设置")
				if cancel.Clicked() {
					a.settingsOpen = false
				}
				save := primaryIconButton(c, "save-line", "保存并应用", "保存工程设置并应用到当前工程")
				if save.Clicked() {
					a.applySettingsDraft()
				}
			})
		})
	})
}
