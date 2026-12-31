package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ---- Shared right-click menu helpers ----
//
// Every context menu in TileMCU uses the same PopoverMenus presentation, the
// same Remix icon language (menuItem) and the same wording/grouping helpers so
// right-click feels identical on the palette, canvas, lists and dialogs.

func (a *App) copyTextValue(label, value string) {
	if strings.TrimSpace(value) == "" {
		a.status = "没有可复制的内容：" + label
		return
	}
	mygo.Clipboard.WriteText(value)
	a.status = "已复制" + label
	a.toast("已复制" + label)
}

func (a *App) menuCopy(m *ui.Menu, label, value, iconName string) {
	if iconName == "" {
		iconName = "clipboard-line"
	}
	if menuItem(m, iconName, label).Disabled(strings.TrimSpace(value) == "").Chosen() {
		a.copyTextValue(label, value)
	}
}

func (a *App) openGuideFromMenu() {
	a.guideOpen = true
}

func (a *App) openRoutineSource(r *Routine) {
	if r == nil || r.SourceRef == "" {
		return
	}
	base := strings.Split(r.SourceRef, ":")[0]
	a.leftTab = 2
	if base == "" {
		return
	}
	if _, ok := a.proj.ImportedFiles[base]; ok {
		a.openSourceFile(base)
		return
	}
	for pth := range a.proj.ImportedFiles {
		norm := strings.ReplaceAll(pth, "\\", "/")
		if norm == base || strings.HasSuffix(norm, "/"+base) {
			a.openSourceFile(pth)
			return
		}
	}
	if _, ok := a.proj.ExtraSources[base]; ok {
		a.openSourceFile(base)
		return
	}
	a.toast("找不到原函数源码文件：" + base)
}

// ---- Rename dialog (routines / added source files / block labels) ----

func (a *App) openRenameDialog(kind, target, initial string) {
	a.renameOpen = true
	a.renameKind = kind
	a.renameTarget = target
	a.renameValue = initial
	a.renameError = ""
}

func (a *App) cancelRenameDialog() {
	a.renameOpen = false
	a.renameTarget = ""
	a.renameError = ""
}

func (a *App) renameTitle() (title, hint, iconName string) {
	switch a.renameKind {
	case "routine":
		return "重命名子程序画布", "只修改画布名称，不会改动已生成的 C 函数名或调用关系。", "function-line"
	case "source":
		return "重命名新增源码文件", "仅修改工程内 extra/ 下的文件名，不会写入或修改磁盘上的原文件。", "edit-line"
	case "block":
		return "重命名积木显示名称", "只修改画布上显示的名称，留空会恢复自动标题；不会改变积木类型与实际生成代码。", "edit-line"
	}
	return "重命名", "", "edit-line"
}

func (a *App) applyRenameDialog() {
	val := strings.TrimSpace(a.renameValue)
	if val == "" {
		a.renameError = "名称不能为空"
		return
	}
	switch a.renameKind {
	case "routine":
		r := a.proj.RoutineByID(a.renameTarget)
		if r == nil {
			a.renameError = "目标子程序不存在"
			return
		}
		for _, other := range a.proj.Routines {
			if other.ID != r.ID && strings.EqualFold(strings.TrimSpace(other.Name), val) {
				a.renameError = "已存在同名子程序：" + val
				return
			}
		}
		if r.Name == val {
			a.cancelRenameDialog()
			return
		}
		a.pushUndo()
		r.Name = val
		if a.curRoutineID == r.ID {
			a.routineNameEdit = val
		}
		a.syncEditors()
		a.editSessionActive = false
		a.status = "已重命名子程序画布：" + val
	case "source":
		oldPath := a.renameTarget
		content, ok := a.proj.ExtraSources[oldPath]
		if !ok {
			a.renameError = "只能重命名工程内新增的源码文件"
			return
		}
		name := filepath.Base(strings.ReplaceAll(val, "\\", "/"))
		if name != val || name == "." || name == "" {
			a.renameError = "文件名不能包含路径分隔符"
			return
		}
		if strings.ContainsAny(name, `:*?"<>|`) {
			a.renameError = "文件名包含非法字符"
			return
		}
		newPath := "extra/" + name
		if newPath == oldPath {
			a.cancelRenameDialog()
			return
		}
		if _, exists := a.proj.ExtraSources[newPath]; exists {
			a.renameError = "已存在同名源码文件：" + newPath
			return
		}
		if _, exists := a.proj.ImportedFiles[newPath]; exists {
			a.renameError = "与导入源码重名：" + newPath
			return
		}
		files := cloneStrMap(a.proj.ExtraSources)
		delete(files, oldPath)
		files[newPath] = content
		a.pushUndo()
		a.proj.ExtraSources = files
		if a.sourcePath == oldPath {
			a.sourcePath = newPath
		}
		a.status = "已重命名新增源码文件：" + oldPath + " → " + newPath
	case "block":
		r := a.currentRoutine()
		var b *Block
		if r != nil {
			b = r.BlockByID(a.renameTarget)
		}
		if b == nil {
			a.renameError = "目标积木不存在或不在当前画布"
			return
		}
		if strings.TrimSpace(b.Label) == val {
			a.cancelRenameDialog()
			return
		}
		a.pushUndo()
		b.Label = val
		a.refreshBlockBuffersKeepLabel()
		a.editSessionActive = false
		a.status = "已重命名积木显示名称：" + val
	default:
		a.renameError = "未知的重命名目标"
		return
	}
	a.cancelRenameDialog()
}

func (a *App) renameDialog(c *ui.Context, p palette) {
	if !a.renameOpen {
		return
	}
	title, hint, iconName := a.renameTitle()
	ui.DialogBase(c, &a.renameOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 520, 255)
		panel.Children(func() {
			dialogHeader(c, p, iconName, title, hint, a.cancelRenameDialog)
			ui.Column(c).Grow(1).FillWidth().Padding(8, 20, 8, 20).Gap(8).Children(func() {
				in := ui.TextInput(c, &a.renameValue).FillWidth().FontSize(13).Label("名称").Placeholder("输入新的名称")
				in.OnChange(func() {
					a.renameError = ""
				})
				if a.renameError != "" {
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
						ui.Text(c, a.renameError).FontSize(11).TextColor(p.Danger).Wrap().Grow(1)
					})
				}
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "按 Esc 取消，点击确定应用修改").FontSize(10.5).TextColor(p.Text3).Grow(1).SingleLine()
				cancel := iconButton(c, "close-line", "取消", "放弃修改")
				if cancel.Clicked() {
					a.cancelRenameDialog()
				}
				ok := primaryIconButton(c, "check-line", "确定", "应用新名称")
				if ok.Clicked() {
					a.applyRenameDialog()
				}
			})
		})
	})
}

// ---- Routine list actions ----

func (a *App) duplicateRoutineAction(id string) {
	src := a.proj.RoutineByID(id)
	if src == nil {
		return
	}
	a.pushUndo()
	nr := a.proj.AddRoutine(uniqueRoutineName(a.proj, src.Name+" 副本"))
	oldToNew := map[string]string{}
	for _, b := range src.Blocks {
		nb := *b
		nb.ID = a.proj.NextBlockID()
		nb.Params = cloneStrMap(b.Params)
		nr.Blocks = append(nr.Blocks, &nb)
		oldToNew[b.ID] = nb.ID
	}
	for _, e := range src.Edges {
		ne := e
		ne.ID = a.proj.NextEdgeID(nr)
		if nid, ok := oldToNew[e.From]; ok {
			ne.From = nid
		}
		if nid, ok := oldToNew[e.To]; ok {
			ne.To = nid
		}
		nr.Edges = append(nr.Edges, ne)
	}
	a.selectRoutine(nr.ID)
	a.symDirty = true
	a.pendingFit = true
	a.editSessionActive = false
	a.status = fmt.Sprintf("已复制子程序画布：%s → %s（%d 个块）", src.Name, nr.Name, len(nr.Blocks))
}

func (a *App) removeSourceReferenceAction(path string) {
	_, isExtra := a.proj.ExtraSources[path]
	_, isImp := a.proj.ImportedFiles[path]
	_, isBin := a.proj.ImportedBin[path]
	if !isExtra && !isImp && !isBin {
		return
	}
	a.pushUndo()
	if isExtra {
		delete(a.proj.ExtraSources, path)
	}
	if isImp {
		delete(a.proj.ImportedFiles, path)
	}
	if isBin {
		delete(a.proj.ImportedBin, path)
	}
	if a.sourceOpen && a.sourcePath == path {
		a.sourceOpen = false
		a.sourceDirty = false
	}
	a.symDirty = true
	a.editSessionActive = false
	a.status = "已从工程移除源码引用（不删除磁盘文件，可撤销）：" + path
}

func widgetBlockText(d CompileDiagnostic) string {
	if !d.Mapped {
		return "未映射到积木（位于业务代码区、全局原生代码或头文件）"
	}
	s := "对应积木：" + d.BlockLabel
	if d.RoutineName != "" {
		s += " · 子程序：" + d.RoutineName
	}
	return s
}

func blockParamsSummary(b *Block) string {
	if b == nil {
		return ""
	}
	keys := make([]string, 0, len(b.Params))
	for k := range b.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteString("类型: " + b.Type + "\n")
	if b.Label != "" {
		sb.WriteString("显示名称: " + b.Label + "\n")
	}
	for _, k := range keys {
		sb.WriteString(k + " = " + b.Params[k] + "\n")
	}
	return strings.TrimSpace(sb.String())
}

func symbolNamesList(list []Symbol) []string {
	names := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, s := range list {
		if s.Name == "" || seen[s.Name] {
			continue
		}
		seen[s.Name] = true
		names = append(names, s.Name)
	}
	sort.Strings(names)
	return names
}

func (a *App) sourceContentForCopy(path string) string {
	if c, ok := a.proj.ExtraSources[path]; ok {
		return c
	}
	if c, ok := a.proj.ImportedFiles[path]; ok {
		return c
	}
	if _, ok := a.proj.ImportedBin[path]; ok {
		return a.proj.ImportedBin[path]
	}
	return ""
}

// ---- Palette right-click menu ----

// paletteItemMenu builds the context menu shared by every palette block row.
func (a *App) paletteItemMenu(m *ui.Menu, kind, presetModule, label, sub, category string) {
	if menuItem(m, "add-line", "添加到当前画布中心").Chosen() {
		a.addPaletteBlock(kind, presetModule, label, category, 0, 0, true)
	}
	if menuItem(m, "layout-grid-line", "打开可视化画布查看").Chosen() {
		a.centerTab = 0
	}
	m.Separator()
	if menuItem(m, "file-copy-line", "复制积木名称").Chosen() {
		a.copyTextValue("积木名称", label)
	}
	if menuItem(m, "code-line", "复制积木类型标识").Chosen() {
		a.copyTextValue("积木类型标识", kind)
	}
	if def := BlockDefByType(kind); def != nil {
		if def.ModelName != "" {
			if menuItem(m, "clipboard-line", "复制固定型号").Chosen() {
				a.copyTextValue("固定型号", def.ModelName)
			}
		}
	}
	if sub != "" {
		if menuItem(m, "information-line", "查看积木说明").Chosen() {
			a.status = label + " · " + sub
			a.toast(fitRunes(label+"："+sub, 96))
		}
	}
}

// selectCanvasAtLocal selects the block or edge under a canvas-local pointer
// position. It runs while the canvas context menu builds, because mygo opens
// context menus before custom input handlers see the secondary-button press.
func (a *App) selectCanvasAtLocal(lx, ly float32) {
	route := a.currentRoutine()
	if route == nil {
		return
	}
	wx, wy := a.screenToWorld(lx, ly)
	if b := a.hitBlockAt(route, wx, wy); b != nil {
		if !a.isBlockSelected(b.ID) || len(a.selectedBlockSet()) > 1 || a.selectedEdgeID != "" {
			a.selectBlock(b.ID)
		}
		return
	}
	if eid := a.hitEdgeAt(route, wx, wy); eid != "" {
		if a.selectedEdgeID != eid || len(a.selectedBlockSet()) > 0 {
			a.selectEdge(eid)
			a.refreshBlockBuffers()
		}
		return
	}
	if len(a.selectedBlockSet()) > 0 || a.selectedEdgeID != "" {
		a.clearSelection()
		a.refreshBlockBuffers()
	}
}

// selectAllCanvasBlocks selects every block on the current routine canvas.
func (a *App) selectAllCanvasBlocks() {
	r := a.currentRoutine()
	if r == nil || len(r.Blocks) == 0 {
		a.status = "当前画布没有可选择的代码块"
		return
	}
	set := map[string]bool{}
	ids := make([]string, 0, len(r.Blocks))
	for _, b := range r.Blocks {
		set[b.ID] = true
		ids = append(ids, b.ID)
	}
	a.selectedBlockIDs = set
	a.selectedBlockID = ids[len(ids)-1]
	a.selectedEdgeID = ""
	a.editSessionActive = false
	a.refreshBlockBuffers()
	a.status = fmt.Sprintf("已全选当前画布的 %d 个代码块", len(ids))
}

// canvasBlockMenu builds the block-specific section of the canvas menu.
func (a *App) canvasSelectionMenu(m *ui.Menu) {
	selCount := len(a.selectedBlockSet())
	dupTitle := "复制所选代码块"
	delTitle := "删除所选"
	if selCount > 1 {
		dupTitle = fmt.Sprintf("复制所选 %d 个代码块", selCount)
		delTitle = fmt.Sprintf("删除所选 %d 个代码块", selCount)
	}
	if menuItem(m, "clockwise-line", "旋转所选 90°（空格）").Disabled(selCount == 0).Chosen() {
		a.rotateSelectedBlocks()
	}
	if selCount == 1 {
		if menuItem(m, "edit-line", "重命名显示名称…").Chosen() {
			ids := a.selectedBlockIDsInOrder()
			if len(ids) > 0 {
				if r := a.currentRoutine(); r != nil {
					if b := r.BlockByID(ids[0]); b != nil {
						a.openRenameDialog("block", b.ID, b.Label)
					}
				}
			}
		}
	}
	if menuItem(m, "file-copy-line", "复制到块剪贴板（Ctrl+C）").Disabled(selCount == 0).Chosen() {
		a.copySelectedBlocks(false)
	}
	if menuItem(m, "delete-bin-line", "剪切所选代码块（Ctrl+X）").Disabled(selCount == 0).Chosen() {
		a.cutSelectedBlocks()
	}
	pasteLabel := "粘贴块剪贴板（Ctrl+V）"
	if a.clipboard != nil && len(a.clipboard.Blocks) > 0 {
		pasteLabel = fmt.Sprintf("粘贴 %d 个代码块（Ctrl+V）", len(a.clipboard.Blocks))
	}
	if menuItem(m, "file-add-line", pasteLabel).Disabled(a.clipboard == nil || len(a.clipboard.Blocks) == 0).Chosen() {
		a.pasteClipboard(false, 0, 0)
	}
	m.Separator()
	if menuItem(m, "file-copy-line", dupTitle+"（副本）").Disabled(selCount == 0).Chosen() {
		a.duplicateSelectedBlock()
	}
	if menuItem(m, "function-line", "封装所选为子程序（C 函数）").Disabled(selCount == 0).Chosen() {
		a.encapsulateSelected()
	}
	if menuItem(m, "delete-bin-line", delTitle).Danger().Disabled(selCount == 0 && a.selectedEdgeID == "").Chosen() {
		if selCount > 0 {
			a.deleteSelectedBlock()
		} else if a.selectedEdgeID != "" {
			a.deleteSelectedEdge()
		}
	}
}
