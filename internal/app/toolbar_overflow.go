package app

import (
	"github.com/egoist/mygo/ui"
)

const (
	toolbarGap       float32 = 8
	toolbarMoreWidth float32 = 68
)

// overflowAction is one toolbar button that can either be rendered in place or,
// when the window is too narrow, folded into the trailing "更多" menu.
type overflowAction struct {
	id       string
	width    float32
	icon     string
	label    string
	disabled bool
	noMenu   bool // non-action readouts (like zoom %) disappear instead of entering 更多
	render   func()
	run      func()
	submenu  func(*ui.Menu)
}

func iconOnlyButtonW() float32 {
	// Fixed 32x32 icon-only square plus border/hit buffer.
	return 36
}

func textButtonW(label string, fontSize float32) float32 {
	label = T(label)
	// padding 10*2 + 15px icon + 6px gap + text + borders/buffer.
	return 45 + approxTextW(label, fontSize)
}

func compactButtonW(label string) float32 {
	label = T(label)
	// padding 8*2 + 13.5px icon + 5px gap + text + borders/buffer.
	return 39 + approxTextW(label, 11.5)
}

// centerAvailableWidth returns the workspace width between the two sidebars
// (including their drag dividers and current collapsed state).
func (a *App) centerAvailableWidth(winW float32) float32 {
	if isMobileLayoutWidth(winW) {
		return winW
	}
	w := winW
	w -= sidebarDividerWidth
	if !a.leftSidebarCollapsed {
		w -= a.effectiveLeftSidebarWidth()
	}
	if a.rightSidebarOpen() {
		if !a.isSimpleMode() {
			w -= sidebarDividerWidth
		}
		w -= a.effectiveRightSidebarWidth()
	}
	if w < 0 {
		return 0
	}
	return w
}

// splitOverflowActions returns how many leading actions fit in avail width.
// Every action costs toolbarGap+width; if not all fit, one extra toolbar button
// ("更多") is reserved at the end for the rest.
func splitOverflowActions(avail float32, actions []overflowAction) (int, bool) {
	if len(actions) == 0 {
		return 0, false
	}
	total := float32(0)
	for _, it := range actions {
		total += toolbarGap + it.width
	}
	if total <= avail {
		return len(actions), false
	}
	for k := len(actions) - 1; k >= 0; k-- {
		w := toolbarGap + toolbarMoreWidth
		for i := 0; i < k; i++ {
			w += toolbarGap + actions[i].width
		}
		if w <= avail {
			return k, true
		}
	}
	return 0, true
}

func renderOverflowActions(c *ui.Context, actions []overflowAction, visible int, overflow bool) {
	if visible > len(actions) {
		visible = len(actions)
	}
	shown := actions[:visible]
	hidden := []overflowAction{}
	if overflow && visible < len(actions) {
		hidden = actions[visible:]
	}
	renderOverflowActionLists(c, shown, hidden)
}

func overflowActionPref(prefs map[string]string, id string) string {
	if prefs == nil || id == "" {
		return layoutPrefAuto
	}
	return normalizeLayoutPref(prefs[id])
}

func overflowActionIsMenuItem(it overflowAction) bool {
	if it.noMenu {
		return false
	}
	return it.submenu != nil || it.label != ""
}

// splitOverflowActionsWithPrefs splits toolbar actions into foreground and
// "更多" menu groups while honoring per-button show / fold / auto preferences.
// Explicit "show" buttons are kept in front as long as they physically fit;
// explicit "fold" buttons always go to the menu; "auto" buttons fill the
// remaining width. Original button order is preserved.
func splitOverflowActionsWithPrefs(avail float32, actions []overflowAction, prefs map[string]string) (shown, hidden []overflowAction) {
	n := len(actions)
	if n == 0 {
		return nil, nil
	}
	// Compact bit mask avoids allocating a bool slice on every toolbar frame.
	// Toolbars have a few dozen actions at most; keep a slice fallback for
	// unusually large action lists.
	var mask uint64
	var flags []bool
	if n <= 64 {
		for i, it := range actions {
			if overflowActionPref(prefs, it.id) == layoutPrefFold {
				mask |= 1 << uint(i)
			}
		}
	} else {
		flags = make([]bool, n)
		for i, it := range actions {
			if overflowActionPref(prefs, it.id) == layoutPrefFold {
				flags[i] = true
			}
		}
	}
	isHidden := func(i int) bool {
		if flags != nil {
			return flags[i]
		}
		return mask&(1<<uint(i)) != 0
	}
	setHidden := func(i int) {
		if flags != nil {
			flags[i] = true
			return
		}
		mask |= 1 << uint(i)
	}
	hasHiddenMenuItem := func() bool {
		for i, it := range actions {
			if isHidden(i) && overflowActionIsMenuItem(it) {
				return true
			}
		}
		return false
	}
	fits := func() bool {
		total := float32(0)
		count := 0
		for i, it := range actions {
			if isHidden(i) {
				continue
			}
			total += toolbarGap + it.width
			count++
		}
		if count == 0 {
			return true
		}
		if hasHiddenMenuItem() {
			total += toolbarGap + toolbarMoreWidth
		}
		return total <= avail
	}
	for !fits() {
		idx := -1
		// First trim auto buttons from the end, then forced-show buttons only
		// as a last resort so the toolbar never overflows narrow windows.
		for i := n - 1; i >= 0; i-- {
			if isHidden(i) {
				continue
			}
			if overflowActionPref(prefs, actions[i].id) != layoutPrefShow {
				idx = i
				break
			}
		}
		if idx < 0 {
			for i := n - 1; i >= 0; i-- {
				if !isHidden(i) {
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			break
		}
		setHidden(idx)
	}
	shownCount := 0
	for i := range actions {
		if !isHidden(i) {
			shownCount++
		}
	}
	if shownCount == n {
		return actions, nil
	}
	if shownCount == 0 {
		return nil, actions
	}
	// One backing array for both halves avoids two growing append buffers per
	// frame while preserving original order inside shown and hidden groups.
	out := make([]overflowAction, n)
	si, hi := 0, shownCount
	for i, it := range actions {
		if isHidden(i) {
			out[hi] = it
			hi++
		} else {
			out[si] = it
			si++
		}
	}
	return out[:shownCount], out[shownCount:]
}

func renderOverflowActionLists(c *ui.Context, shown, hidden []overflowAction) {
	for _, it := range shown {
		if it.render != nil {
			it.render()
		}
	}
	menuActions := make([]overflowAction, 0, len(hidden))
	for _, it := range hidden {
		if overflowActionIsMenuItem(it) {
			menuActions = append(menuActions, it)
		}
	}
	if len(menuActions) == 0 {
		return
	}
	mb := ui.MenuButton(c, "更多", func(m *ui.Menu) {
		m.MaxWidth(340)
		for _, it := range menuActions {
			if it.submenu != nil {
				if it.label != "" {
					m.Submenu(it.label, it.submenu)
				}
				continue
			}
			item := menuItem(m, it.icon, it.label)
			if it.disabled {
				item.Disabled(true)
			}
			if item.Chosen() && it.run != nil {
				it.run()
			}
		}
	})
	_ = mb
}
