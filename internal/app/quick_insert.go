package app

import (
	"fmt"
	"sort"
	"strings"
)

const paletteFavoriteSep = "\x1f"

func paletteFavoriteKey(kind, module string) string {
	return strings.TrimSpace(kind) + paletteFavoriteSep + strings.TrimSpace(module)
}

func (a *App) isPaletteFavorite(kind, module string) bool {
	if a == nil || a.favoriteBlocks == nil {
		return false
	}
	return a.favoriteBlocks[paletteFavoriteKey(kind, module)]
}

func loadFavoriteBlockKeys() map[string]bool {
	prefs := loadUIPreferences()
	out := map[string]bool{}
	for _, key := range prefs.FavoriteBlocks {
		if strings.TrimSpace(key) != "" {
			out[key] = true
		}
	}
	return out
}

func (a *App) saveFavoriteBlockPrefs() {
	prefs := loadUIPreferences()
	keys := make([]string, 0, len(a.favoriteBlocks))
	for key, on := range a.favoriteBlocks {
		if on {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	prefs.FavoriteBlocks = keys
	if err := saveUIPreferences(prefs); err != nil {
		a.status = "保存常用积木失败：" + err.Error()
	}
}

func (a *App) togglePaletteFavorite(kind, module, label string) {
	if a.favoriteBlocks == nil {
		a.favoriteBlocks = map[string]bool{}
	}
	key := paletteFavoriteKey(kind, module)
	if a.favoriteBlocks[key] {
		delete(a.favoriteBlocks, key)
		a.status = "已取消收藏：" + label
	} else {
		a.favoriteBlocks[key] = true
		a.status = "已收藏到常用积木：" + label
	}
	a.uiDataRev++
	a.saveFavoriteBlockPrefs()
}

// QuickInsertEntry describes one insertable palette item shown in the quick
// insert / command palette results.
type QuickInsertEntry struct {
	Type      string
	Module    string
	Label     string
	Hint      string
	Icon      string
	Category  string
	SnippetID string
}

func (a *App) quickInsertEntries(rawQuery string) []QuickInsertEntry {
	query := strings.ToLower(strings.TrimSpace(rawQuery))
	if query == "" {
		return nil
	}
	res := a.paletteSearchFor(query)
	out := make([]QuickInsertEntry, 0, 32)
	seen := map[string]bool{}
	add := func(e QuickInsertEntry) {
		key := paletteFavoriteKey(e.Type, e.Module)
		if e.SnippetID != "" {
			key = "snippet" + paletteFavoriteSep + e.SnippetID
		}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, e)
	}
	// Saved block snippets are the fastest way to drop a whole pattern in one
	// step, so matching snippets rank above individual blocks in quick insert.
	// Smart-wiring modes skip snippets because a spliced block must fit between
	// two existing ports.
	if a.commandInsertOnly && !a.smartWireInsertActive() {
		for _, s := range a.filteredSnippets(query) {
			hint := snippetBlockSummary(s, 3)
			if strings.TrimSpace(s.Description) != "" {
				hint = s.Description + " · " + hint
			}
			add(QuickInsertEntry{
				SnippetID: s.ID,
				Label:     "片段 · " + s.Name,
				Hint:      hint,
				Icon:      "stack-line",
				Category:  "snippet",
			})
		}
	}
	for _, def := range res.blocks {
		if def == nil {
			continue
		}
		add(QuickInsertEntry{
			Type:     def.Type,
			Label:    def.Name,
			Hint:     def.Category + " · " + blockDescription(def),
			Icon:     paletteIconName(def.Type, "", def.Category),
			Category: def.Category,
		})
	}
	for _, def := range res.modelResults {
		if def == nil {
			continue
		}
		family := def.FamilyName
		if family == "" {
			family = "型号专属"
		}
		hint := family + " · " + def.FamilyIface
		if def.ModelName != "" {
			hint += " · " + def.ModelName
		}
		add(QuickInsertEntry{
			Type:     def.Type,
			Label:    def.Name,
			Hint:     hint,
			Icon:     "cpu-line",
			Category: CatPeripheral,
		})
	}
	for _, cs := range res.components {
		dc := cs
		add(QuickInsertEntry{
			Type:     "component.init",
			Module:   dc.ID,
			Label:    dc.Name,
			Hint:     dc.Group + " · " + dc.Interface + " · " + dc.Models,
			Icon:     componentGroupIconName(dc.Group),
			Category: "component:" + dc.Group,
		})
	}
	for _, m := range res.modules {
		add(QuickInsertEntry{
			Type:     "module.init",
			Module:   m.Name,
			Label:    m.Name + " 模块组件",
			Hint:     m.CategoryName + " · " + m.Interface + " · " + m.Summary,
			Icon:     moduleIconName(m.Category),
			Category: "module:" + m.Category,
		})
	}
	out = a.smartWireFilterEntries(out)
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

// favoritePaletteEntries resolves saved favorite keys back to palette rows in
// a stable order so the palette can show a 常用积木 section at the top.
func (a *App) favoritePaletteEntries() []QuickInsertEntry {
	if len(a.favoriteBlocks) == 0 {
		return nil
	}
	keys := make([]string, 0, len(a.favoriteBlocks))
	for key, on := range a.favoriteBlocks {
		if on {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	out := make([]QuickInsertEntry, 0, len(keys))
	for _, key := range keys {
		parts := strings.SplitN(key, paletteFavoriteSep, 2)
		if len(parts) != 2 {
			continue
		}
		kind, module := parts[0], parts[1]
		if kind == "component.init" {
			cs := ComponentByID(module)
			if cs == nil {
				continue
			}
			dc := *cs
			out = append(out, QuickInsertEntry{
				Type:     "component.init",
				Module:   dc.ID,
				Label:    dc.Name,
				Hint:     dc.Group + " · " + dc.Interface,
				Icon:     componentGroupIconName(dc.Group),
				Category: "component:" + dc.Group,
			})
			continue
		}
		def := BlockDefByType(kind)
		if def == nil || def.Hidden {
			continue
		}
		out = append(out, QuickInsertEntry{
			Type:     def.Type,
			Label:    def.Name,
			Hint:     def.Category + " · " + blockDescription(def),
			Icon:     paletteIconName(def.Type, module, def.Category),
			Category: def.Category,
		})
	}
	return out
}

// insertQuickEntry adds one quick-insert result to the canvas. When usePos is
// true the block is placed at the supplied world position (e.g. double-click
// point); otherwise it lands at the viewport center with a small cascade.
func (a *App) insertQuickEntry(e QuickInsertEntry, usePos bool, wx, wy float32) {
	edgeID, afterID := a.wireInsertEdgeID, a.wireInsertAfterID
	a.resetSmartWireInsertTarget()
	if e.SnippetID != "" {
		a.commandOpen = false
		a.centerTab = 0
		a.insertSnippet(e.SnippetID, usePos, wx, wy)
		a.redraw()
		return
	}
	if e.Type == "" {
		return
	}
	smartWire := edgeID != "" || afterID != ""
	if smartWire {
		if _, _, ok := wireableBlockPorts(BlockDefByType(e.Type)); !ok {
			a.toast("这个积木不能自动串联，请换一个顺序积木")
			return
		}
	}
	a.commandOpen = false
	a.centerTab = 0
	a.addPaletteBlock(e.Type, e.Module, e.Label, e.Category, wx, wy, !usePos)
	if smartWire {
		r := a.currentRoutine()
		b, _ := a.selectedBlock()
		a.finishQuickInsertSmartWire(r, b, edgeID, afterID)
		a.redraw()
		return
	}
	a.redraw()
}

func (a *App) openQuickInsertPalette() {
	if a.dialogBusy || a.anyModalOpen() {
		return
	}
	a.resetSmartWireInsertTarget()
	a.commandOpen = true
	a.commandQuery = ""
	a.commandActive = 0
	a.commandLastQuery = ""
	a.commandScroll.Y = 0
	a.commandInsertOnly = true
	a.commandInsertUsePos = false
}

func (a *App) openQuickInsertPaletteAt(wx, wy float32) {
	if a.dialogBusy || a.anyModalOpen() {
		return
	}
	a.resetSmartWireInsertTarget()
	a.commandOpen = true
	a.commandQuery = ""
	a.commandActive = 0
	a.commandLastQuery = ""
	a.commandScroll.Y = 0
	a.commandInsertOnly = true
	a.commandInsertUsePos = true
	a.commandInsertWX, a.commandInsertWY = wx, wy
}

// runFirstCommandPaletteResult triggers the first visible command or quick
// insert entry, so Enter works without reaching for the mouse.
func (a *App) runFirstCommandPaletteResult() bool {
	rows := a.commandPaletteRows(a.commandQuery)
	if len(rows) == 0 {
		return false
	}
	idx := a.commandPaletteActiveIndex(len(rows))
	return a.runCommandPaletteRow(rows[idx])
}

func quickInsertHint(e QuickInsertEntry) string {
	if e.Hint != "" && strings.Contains(e.Hint, "自动接线") {
		return e.Hint
	}
	return fmt.Sprintf("%s · 点击或回车插入到画布", e.Hint)
}
