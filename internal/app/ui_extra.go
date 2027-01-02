package app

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
	if len(a.selectedBlockIDs) > 0 && a.selectedBlockIDs[id] {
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

// selectedBlockCount is the allocation-free counterpart of
// len(selectedBlockSet()) for hot view code.
func (a *App) selectedBlockCount() int {
	n := 0
	for id, on := range a.selectedBlockIDs {
		if on && id != "" {
			n++
		}
	}
	if n == 0 && a.selectedBlockID != "" {
		return 1
	}
	return n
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

func (a *App) isEdgeSelected(id string) bool {
	if id == "" {
		return false
	}
	if a.selectedEdgeIDs != nil && a.selectedEdgeIDs[id] {
		return true
	}
	return a.selectedEdgeID == id
}

func (a *App) selectedEdgeSet() map[string]bool {
	set := map[string]bool{}
	for id, on := range a.selectedEdgeIDs {
		if on && id != "" {
			set[id] = true
		}
	}
	if len(set) == 0 && a.selectedEdgeID != "" {
		set[a.selectedEdgeID] = true
	}
	return set
}

// selectedEdgeCount is the allocation-free counterpart of
// len(selectedEdgeSet()) for hot view code.
func (a *App) selectedEdgeCount() int {
	n := 0
	for id, on := range a.selectedEdgeIDs {
		if on && id != "" {
			n++
		}
	}
	if n == 0 && a.selectedEdgeID != "" {
		return 1
	}
	return n
}

func (a *App) selectedEdgeIDsInOrder() []string {
	r := a.currentRoutine()
	if r == nil {
		return nil
	}
	set := a.selectedEdgeSet()
	ids := []string{}
	for _, e := range r.Edges {
		if set[e.ID] {
			ids = append(ids, e.ID)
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
	a.editSessionActive = false
	if a.selectedBlockID == "" {
		a.paramBufs = map[string]*string{}
		a.labelEdit = ""
	} else {
		a.refreshBlockBuffers()
	}
}

// toggleEdgeSelection adds/removes one wire while keeping other selected wires
// (and any selected blocks) intact. Used by Ctrl+click on a wire.
func (a *App) toggleEdgeSelection(id string) {
	if id == "" {
		return
	}
	if a.selectedEdgeIDs == nil {
		a.selectedEdgeIDs = map[string]bool{}
	}
	if a.selectedEdgeID != "" {
		a.selectedEdgeIDs[a.selectedEdgeID] = true
	}
	if a.selectedEdgeIDs[id] {
		delete(a.selectedEdgeIDs, id)
		if a.selectedEdgeID == id {
			a.selectedEdgeID = ""
			if r := a.currentRoutine(); r != nil {
				for _, e := range r.Edges {
					if a.selectedEdgeIDs[e.ID] {
						a.selectedEdgeID = e.ID
						break
					}
				}
			}
		}
	} else {
		a.selectedEdgeIDs[id] = true
		a.selectedEdgeID = id
	}
	a.editSessionActive = false
	n := a.selectedEdgeCount()
	if n == 0 {
		a.status = "已取消选择连线"
	} else {
		a.status = fmt.Sprintf("已选中 %d 条连线 · Del 仅删线", n)
	}
}

// edgeChainSet returns every wire reachable upstream and downstream from the
// wire startID, following the directed block chain from head to tail.
func edgeChainSet(r *Routine, startID string) map[string]bool {
	set := map[string]bool{}
	if r == nil || startID == "" {
		return set
	}
	startIdx := -1
	for i := range r.Edges {
		if r.Edges[i].ID == startID {
			startIdx = i
			break
		}
	}
	if startIdx < 0 {
		return set
	}
	start := r.Edges[startIdx]
	set[start.ID] = true

	// Walk upstream: incoming wires to the current block, then their sources.
	seen := map[string]bool{start.From: true}
	queue := []string{start.From}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range r.Edges {
			if e.To == cur {
				set[e.ID] = true
				if !seen[e.From] {
					seen[e.From] = true
					queue = append(queue, e.From)
				}
			}
		}
	}
	// Walk downstream: outgoing wires from the current block, then their targets.
	seen = map[string]bool{start.To: true}
	queue = []string{start.To}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range r.Edges {
			if e.From == cur {
				set[e.ID] = true
				if !seen[e.To] {
					seen[e.To] = true
					queue = append(queue, e.To)
				}
			}
		}
	}
	return set
}

// selectEdgeChain replaces the selection with the entire wire chain containing
// id (chain head to chain tail). Used by Shift+click on a wire.
func (a *App) selectEdgeChain(id string) {
	r := a.currentRoutine()
	if r == nil {
		return
	}
	chain := edgeChainSet(r, id)
	if len(chain) == 0 {
		a.selectEdge(id)
		return
	}
	a.clearSelection()
	a.selectedEdgeIDs = chain
	a.selectedEdgeID = id
	a.editSessionActive = false
	a.status = fmt.Sprintf("已选中整条链路：%d 条连线 · Del 仅删线", len(chain))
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
	nextEdges := map[string]bool{}
	if a.marqueeAdd {
		for id, on := range a.marqueeBase {
			if on {
				next[id] = true
			}
		}
		for id, on := range a.marqueeBaseEdges {
			if on {
				nextEdges[id] = true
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
	for _, e := range r.Edges {
		if edgeCurveHitsRect(r, e, minX, minY, maxX, maxY) {
			nextEdges[e.ID] = true
		}
	}
	a.selectedBlockIDs = next
	a.selectedEdgeIDs = nextEdges
	if len(nextEdges) == 0 {
		a.selectedEdgeID = ""
	}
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
	if primary != "" {
		a.selectedEdgeID = ""
	} else if len(nextEdges) > 0 {
		edgePrimary := a.selectedEdgeID
		if edgePrimary == "" || !nextEdges[edgePrimary] {
			edgePrimary = ""
			for _, e := range r.Edges {
				if nextEdges[e.ID] {
					edgePrimary = e.ID
					break
				}
			}
		}
		a.selectedEdgeID = edgePrimary
	}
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
		a.selectedEdgeIDs = map[string]bool{}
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
		a.toast("请先选中要封装的代码块")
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
	a.settingsFlashBase = a.settingsDraft.FlashBase
	a.settingsStartup = a.settingsDraft.StartupFile
}

func (a *App) openSettingsDialog() {
	if a.proj.Settings.TargetPlatform == "" {
		a.proj.EnsureSettings()
	}
	a.settingsDraft = cloneProjectSettings(a.proj.Settings)
	a.settingsChip = a.proj.Chip
	a.fillSettingsFields()
	a.beginLayoutSettingsDraft()
	a.settingsTab = settingsTabProject
	a.settingsButtonsOpen = false
	a.settingsLanguageChoice = localeNativeName(a.uiLanguage)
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
	a.settingsDraft.FlashBase = strings.TrimSpace(a.settingsFlashBase)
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
	if err := a.applyLayoutSettingsDraft(); err != nil {
		a.toast("界面设置保存失败：" + err.Error())
	}
	a.settingsOpen = false
	a.symDirty = true
	a.syncEditors()
	a.status = fmt.Sprintf("工程设置已应用 · %s · %s · %s", p.Chip, p.Settings.TargetPlatform, a.uiModeLabel())
	a.toast("设置已应用")
}

// ---- Single-file import ----

func (a *App) startImportFile() {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	if isBrowserRuntime() {
		promise, err := browserStartSingleFilePick(".c,.h,.cpp,.hpp,.cc,.hh")
		if err != nil {
			a.dialogBusy = false
			a.toast("选择源文件失败：" + err.Error())
			return
		}
		go func() {
			base, raw, err := browserAwaitSingleFilePick(promise)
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
		a.status = fmt.Sprintf("已导入 %s · %d 函数 · %d 图形块 · %d 原生块", base, report.Functions, report.PatternBlocks, report.FallbackBlocks)
		a.toast("已导入 " + base)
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
			textT(c, "实时符号表").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
			iconBadge(c, "node-tree", fmt.Sprintf("%d 项", sym.SymbolCount()), p.Accent, p.AccentSoft)
		})
		textT(c, fmt.Sprintf("变量 %d · 函数 %d · 子程序 %d · 宏 %d · 模块 %d · 引脚 %d", len(sym.Variables), len(sym.Functions), len(sym.Routines), len(sym.Macros), len(sym.Modules), len(sym.Pins))).FontSize(10.6).TextColor(p.Text3).Wrap()
		row := func(label, value string) {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				textT(c, label).FontSize(10).TextColor(p.Text4).SingleLine()
				textT(c, value).FontSize(10.6).TextColor(p.Text2).Wrap().Selectable()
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
			textT(c, "头文件："+strings.Join(sym.Includes, " ")).FontSize(10.2).TextColor(p.Text4).Wrap()
		}
		if len(sym.Conflicts) > 0 {
			textT(c, "提示："+strings.Join(sym.Conflicts, "；")).FontSize(10.2).TextColor(p.Warn).Wrap()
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
	a.settingsTab = normalizeSettingsTab(a.settingsTab)
	winW, _ := c.Size()
	mobile := isMobileLayoutWidth(winW)
	narrow := mobile || winW < 720
	dialogBase(c, &a.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			hint := "左侧选择分类，右侧修改选项"
			if mobile {
				hint = "选择分类后修改选项"
			}
			dialogHeader(c, p, "settings-3-line", "工程设置 · 统一工程模型", hint,
				func() { a.settingsOpen = false })
			if mobile {
				a.settingsCategorySelect(c, p)
				ui.Scroll(c).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Padding(8, 12, 12, 12).Gap(10).Children(func() {
						a.settingsActivePane(c, p, true)
					})
				})
			} else {
				ui.Row(c).Grow(1).FillWidth().Children(func() {
					a.settingsCategoryNav(c, p)
					ui.Box(c).Width(1).FillHeight().Shrink(0).Background(p.Border)
					ui.Scroll(c).Grow(1).FillHeight().Children(func() {
						ui.Column(c).FillWidth().Padding(12, 18, 14, 18).Gap(10).Children(func() {
							a.settingsActivePane(c, p, narrow)
						})
					})
				})
			}
			dialogFooterRow(c, p, func() {
				switch a.settingsTab {
				case settingsTabProject:
					reset := iconButton(c, "refresh-line", "恢复默认", "恢复当前芯片的默认工程设置")
					if reset.Clicked() {
						a.resetSettingsDraft()
					}
				case settingsTabInterface:
					reset := iconButton(c, "refresh-line", "恢复默认", "恢复专业模式和自动按钮排列")
					if reset.Clicked() {
						a.resetLayoutSettingsDraft()
					}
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
