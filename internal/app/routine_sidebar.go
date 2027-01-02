package app

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

const routineAllFilesLabel = "全部文件"

// routineEffectiveOrder returns the base ordering value for a routine. A zero
// Order means the routine has never been manually ordered, so it falls after
// every explicitly ordered routine while preserving the project's native order.
func routineEffectiveOrder(r *Routine, origIndex, total int) int {
	if r.Order > 0 {
		return r.Order
	}
	return total + 1 + origIndex
}

// orderedRoutinesForSidebar returns a copy of routines in sidebar display order:
// pinned routines first, then by manual Order, with original project order as a
// stable tie-breaker.
func orderedRoutinesForSidebar(routines []*Routine) []*Routine {
	type sidebarEntry struct {
		r      *Routine
		orig   int
		effOrd int
	}
	entries := make([]sidebarEntry, 0, len(routines))
	total := len(routines)
	for i, r := range routines {
		if r == nil {
			continue
		}
		entries = append(entries, sidebarEntry{r: r, orig: i, effOrd: routineEffectiveOrder(r, i, total)})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].r.Pinned != entries[j].r.Pinned {
			return entries[i].r.Pinned
		}
		if entries[i].effOrd != entries[j].effOrd {
			return entries[i].effOrd < entries[j].effOrd
		}
		return entries[i].orig < entries[j].orig
	})
	out := make([]*Routine, len(entries))
	for i, e := range entries {
		out[i] = e.r
	}
	return out
}

// normalizeRoutineOrders rewrites Order to unique 1..N positions using the
// current base order (ignoring pinned grouping), so later reorder swaps can
// exchange positions cleanly without touching code generation order.
func normalizeRoutineOrders(routines []*Routine) {
	type orderEntry struct {
		r    *Routine
		orig int
		eff  int
	}
	entries := make([]orderEntry, 0, len(routines))
	total := len(routines)
	for i, r := range routines {
		if r == nil {
			continue
		}
		entries = append(entries, orderEntry{r: r, orig: i, eff: routineEffectiveOrder(r, i, total)})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].eff != entries[j].eff {
			return entries[i].eff < entries[j].eff
		}
		return entries[i].orig < entries[j].orig
	})
	for i, e := range entries {
		e.r.Order = i + 1
	}
}

func (a *App) routineSourceFiles() []string {
	if a.proj == nil {
		return nil
	}
	seen := map[string]bool{}
	files := []string{}
	for _, r := range a.proj.Routines {
		if r == nil || r.SourceRef == "" {
			continue
		}
		f := strings.Split(r.SourceRef, ":")[0]
		if f != "" && !seen[f] {
			seen[f] = true
			files = append(files, f)
		}
	}
	sort.Strings(files)
	return files
}

func routineMatchesFileFilter(r *Routine, files []string, filter string) bool {
	if r == nil || len(files) == 0 || filter == "" || filter == routineAllFilesLabel {
		return true
	}
	return strings.Split(r.SourceRef, ":")[0] == filter
}

// routineSidebarRoutines returns the routines currently visible in the sidebar
// (after source-file paging), in display order. It also repairs a stale file
// filter the same way the sidebar renderer always did.
func (a *App) routineSidebarRoutines() ([]*Routine, []string) {
	if a.proj == nil {
		return nil, nil
	}
	files := a.routineSourceFiles()
	if len(files) > 0 {
		valid := a.routineFileFilter == routineAllFilesLabel
		if !valid {
			for _, f := range files {
				if f == a.routineFileFilter {
					valid = true
					break
				}
			}
		}
		if !valid {
			a.routineFileFilter = routineAllFilesLabel
		}
	} else if a.routineFileFilter != "" {
		a.routineFileFilter = ""
	}
	ordered := orderedRoutinesForSidebar(a.proj.Routines)
	visible := make([]*Routine, 0, len(ordered))
	for _, r := range ordered {
		if !routineMatchesFileFilter(r, files, a.routineFileFilter) {
			continue
		}
		visible = append(visible, r)
	}
	return visible, files
}

// setRoutinePinned pins or unpins a routine in the sidebar. Pinned routines are
// grouped above unpinned ones while keeping their relative manual order.
func (a *App) setRoutinePinned(id string, pinned bool) {
	if a.proj == nil {
		return
	}
	r := a.proj.RoutineByID(id)
	if r == nil || r.Pinned == pinned {
		return
	}
	a.pushUndo()
	r.Pinned = pinned
	a.routineRevealID = id
	if pinned {
		a.status = "已置顶子程序：" + r.Name
	} else {
		a.status = "已取消置顶子程序：" + r.Name
	}
}

func (a *App) toggleRoutinePinned(id string) {
	if a.proj == nil {
		return
	}
	r := a.proj.RoutineByID(id)
	if r == nil {
		return
	}
	a.setRoutinePinned(id, !r.Pinned)
}

// moveRoutineAction moves a routine one slot up (-1) or down (+1) among the
// currently visible routines with the same pinned state. Pinned and unpinned
// groups never mix through movement; use pin/unpin to change groups.
func (a *App) moveRoutineAction(id string, delta int) bool {
	if a.proj == nil || delta == 0 {
		return false
	}
	visible, _ := a.routineSidebarRoutines()
	idx := -1
	for i, r := range visible {
		if r.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	j := idx + delta
	if j < 0 || j >= len(visible) {
		return false
	}
	target, other := visible[idx], visible[j]
	if target == nil || other == nil || target.Pinned != other.Pinned {
		return false
	}
	a.pushUndo()
	normalizeRoutineOrders(a.proj.Routines)
	target.Order, other.Order = other.Order, target.Order
	a.routineRevealID = id
	if delta < 0 {
		a.status = "已上移子程序：" + target.Name
	} else {
		a.status = "已下移子程序：" + target.Name
	}
	return true
}

// requestRoutineLocate asks the routines sidebar to scroll the given routine
// into view. If the current source-file page hides it, switch back to all files.
func (a *App) requestRoutineLocate(id string) {
	if a.proj == nil {
		return
	}
	r := a.proj.RoutineByID(id)
	if r == nil {
		return
	}
	files := a.routineSourceFiles()
	if len(files) > 0 && a.routineFileFilter != "" && a.routineFileFilter != routineAllFilesLabel &&
		!routineMatchesFileFilter(r, files, a.routineFileFilter) {
		a.routineFileFilter = routineAllFilesLabel
	}
	a.routineRevealID = id
	a.status = "已定位当前子程序：" + r.Name
}

// routineLocateButton renders the circular "locate current routine" button at
// the bottom-right corner of the routines list.
func (a *App) routineLocateButton(c *ui.Context, p palette) {
	btn := ui.ButtonBase(c).Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).
		Right(10).Bottom(10).Width(34).Height(34).Radius(17).
		Background(p.Surface).Border(1, p.BorderStrong).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
		Tooltip("定位当前子程序").
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.22))
	if btn.Hovered() {
		btn = btn.Background(p.AccentSoft).Border(1, p.Accent)
	}
	if btn.Clicked() {
		a.requestRoutineLocate(a.curRoutineID)
	}
	btn.Children(func() {
		ui.Icon(c, remixIcon("crosshair-2-line")).FontSize(16).TextColor(p.Accent)
	})
	btn = colorsOnly(btn)
	_ = pressState(btn, btn.Pressed(), 0.04)
}

// routinePinButton renders the star toggle placed in front of each routine row.
func (a *App) routinePinButton(c *ui.Context, p palette, r *Routine) {
	tip := "置顶子程序"
	if r.Pinned {
		tip = "取消置顶"
	}
	btn := ui.ButtonBase(c).Width(28).Height(28).Radius(14).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
		Shrink(0).Tooltip(tip)
	if r.Pinned {
		btn = btn.Background(p.WarnSoft)
	} else {
		hoverBg(btn, p.Hover, 14)
	}
	if btn.Clicked() {
		a.toggleRoutinePinned(r.ID)
	}
	btn.Children(func() {
		col := p.Text3
		icon := "star-line"
		if r.Pinned {
			col = p.Warn
			icon = "star-fill"
		}
		ui.Icon(c, remixIcon(icon)).FontSize(15).TextColor(col)
	})
}
