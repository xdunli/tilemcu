package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

type paletteRowKind uint8

const (
	paletteRowSection paletteRowKind = iota
	paletteRowItem
	paletteRowCompactItem
	paletteRowSnippet
	paletteRowSnippetMore
	paletteRowModelHeader
	paletteRowCompFamilyHeader
	paletteRowCompItem
	paletteRowMountNote
	paletteRowFoldSimple
	paletteRowExpandAllSimple
	paletteRowEmptyHint
)

type paletteRowEntry struct {
	kind       paletteRowKind
	key        string
	icon       string
	title      string
	badge      string
	blockType  string
	module     string
	label      string
	sub        string
	category   string
	snippet    BlockSnippet
	modSpec    ModuleSpec
	compSpec   ComponentSpec
	modDefs    []*BlockDef
	modelCount int
}

type paletteRowsCacheKey struct {
	query            string
	uiMode           string
	paletteSimpleAll bool
	paletteExpanded  string
	snippetCount     int
	favCount         int
	blockDefCount    int
	moduleCount      int
	compCount        int
	uiDataRev        uint64
}

func (a *App) paletteRowsForUI(query string) []paletteRowEntry {
	key := paletteRowsCacheKey{
		query:            query,
		uiMode:           a.uiMode,
		paletteSimpleAll: a.paletteSimpleAll,
		paletteExpanded:  a.paletteExpanded,
		snippetCount:     len(a.snippets),
		favCount:         len(a.favoriteBlocks),
		blockDefCount:    len(blockDefs),
		moduleCount:      len(moduleDB),
		compCount:        len(componentDB),
		uiDataRev:        a.uiDataRev,
	}
	if a.paletteRowsCache != nil && a.paletteRowsKey == key {
		return a.paletteRowsCache
	}
	rows := a.buildPaletteRows(query)
	a.paletteRowsKey = key
	a.paletteRowsCache = rows
	return rows
}

func (a *App) buildPaletteRows(query string) []paletteRowEntry {
	rows := make([]paletteRowEntry, 0, 128)
	if query == "" && a.uiMode != uiModePro {
		if !a.paletteSimpleAll {
			if favs := a.favoritePaletteEntries(); len(favs) > 0 {
				rows = append(rows, paletteRowEntry{
					kind: paletteRowSection, key: "sec:simple-fav",
					icon: "star-line", title: "我的常用",
				})
				for _, fav := range favs {
					rows = append(rows, paletteRowEntry{
						kind: paletteRowCompactItem, key: "sfav:" + fav.Type + ":" + fav.Module,
						blockType: fav.Type, module: fav.Module, label: fav.Label, sub: fav.Hint, category: fav.Category,
					})
				}
			}
			rows = append(rows, paletteRowEntry{
				kind: paletteRowSection, key: "sec:simple-core",
				icon: "sparkling-line", title: "常用功能",
			})
			rows = append(rows, paletteRowEntry{
				kind: paletteRowExpandAllSimple, key: "btn:expand-all-simple",
				label: "展开全部积木库",
			})
			shown := 0
			for _, t := range simpleCoreBlockTypes {
				def := BlockDefByType(t)
				if def == nil || def.Hidden {
					continue
				}
				rows = append(rows, paletteRowEntry{
					kind: paletteRowCompactItem, key: "score:" + def.Type,
					blockType: def.Type, label: def.Name, sub: blockDescription(def), category: def.Category,
				})
				shown++
			}
			if shown == 0 {
				limit := 0
				for _, def := range blockDefs {
					if def == nil || def.Hidden || def.Category != CatBasic {
						continue
					}
					rows = append(rows, paletteRowEntry{
						kind: paletteRowCompactItem, key: "sfb:" + def.Type,
						blockType: def.Type, label: def.Name, sub: blockDescription(def), category: def.Category,
					})
					limit++
					if limit >= 8 {
						break
					}
				}
			}
			return rows
		}
		rows = append(rows, paletteRowEntry{
			kind: paletteRowFoldSimple, key: "btn:fold-simple",
			label: "收起，只看常用功能",
		})
	}

	if query == "" {
		if favs := a.favoritePaletteEntries(); len(favs) > 0 {
			rows = append(rows, paletteRowEntry{
				kind: paletteRowSection, key: "sec:fav",
				icon: "star-line", title: "常用积木", badge: fmt.Sprintf("%d 个", len(favs)),
			})
			for _, fav := range favs {
				rows = append(rows, paletteRowEntry{
					kind: paletteRowItem, key: "fav:" + fav.Type + ":" + fav.Module,
					blockType: fav.Type, module: fav.Module, label: fav.Label, sub: fav.Hint, category: fav.Category,
				})
			}
		}
	}

	if query != "" {
		shown := 0
		results := a.paletteSearchFor(query)
		if matched := a.filteredSnippets(query); len(matched) > 0 {
			rows = append(rows, paletteRowEntry{
				kind: paletteRowSection, key: "sec:q-snip",
				icon: "stack-line", title: "我的代码片段", badge: fmt.Sprintf("%d 个", len(matched)),
			})
			for _, sn := range matched {
				rows = append(rows, paletteRowEntry{
					kind: paletteRowSnippet, key: "qsnip:" + sn.ID, label: sn.Name, snippet: sn,
				})
				shown++
			}
		}
		if len(results.modelResults) > 0 {
			rows = append(rows, paletteRowEntry{
				kind: paletteRowSection, key: "sec:q-model",
				icon: "stack-line", title: "型号专属积木", badge: fmt.Sprintf("%d 个", len(results.modelResults)),
			})
			for _, def := range results.modelResults {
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
				rows = append(rows, paletteRowEntry{
					kind: paletteRowItem, key: "qmodblk:" + def.Type,
					blockType: def.Type, label: def.Name, sub: sub, category: cat,
				})
				shown++
			}
		}
		for _, def := range results.blocks {
			sub := def.Category + " · " + blockDescription(def)
			rows = append(rows, paletteRowEntry{
				kind: paletteRowItem, key: "qblk:" + def.Type,
				blockType: def.Type, label: def.Name, sub: sub, category: def.Category,
			})
			shown++
		}
		for _, m := range results.modules {
			rows = a.appendPaletteModelGroupRows(rows, m)
			shown++
		}
		for _, cs := range results.components {
			dc := cs
			modelCount := strings.Count(dc.Models, " / ") + 1
			if strings.TrimSpace(dc.Models) == "" {
				modelCount = 0
			}
			sub := fmt.Sprintf("%s · 全部 %d 款：%s", dc.Interface, modelCount, dc.Models)
			rows = append(rows, paletteRowEntry{
				kind: paletteRowCompItem, key: "qcomp:" + dc.ID,
				blockType: "component.init", module: dc.ID, label: dc.Name, sub: sub, category: "component:" + dc.Group,
				compSpec: dc,
			})
			shown++
		}
		if shown == 0 {
			emptyHint := "没有匹配结果，换个关键词试试"
			rows = append(rows, paletteRowEntry{
				kind: paletteRowEmptyHint, key: "q:empty", label: emptyHint,
			})
		}
		return rows
	}

	if len(a.snippets) > 0 {
		rows = append(rows, paletteRowEntry{
			kind: paletteRowSection, key: "sec:snip",
			icon: "stack-line", title: "我的代码片段", badge: fmt.Sprintf("%d 个", len(a.snippets)),
		})
		limit := min(3, len(a.snippets))
		for _, sn := range a.snippets[:limit] {
			rows = append(rows, paletteRowEntry{
				kind: paletteRowSnippet, key: "snip:" + sn.ID, label: sn.Name, snippet: sn,
			})
		}
		if len(a.snippets) > limit {
			rows = append(rows, paletteRowEntry{
				kind: paletteRowSnippetMore, key: "snip:more",
				label: fmt.Sprintf("查看全部 %d 个代码片段…", len(a.snippets)),
			})
		}
	}

	cats := []struct {
		title  string
		cat    string
		icon   string
		filter func(string) bool
	}{
		{CatBasic, CatBasic, "flow-chart", nil},
		{CatPeripheral, CatPeripheral, "cpu-line", func(t string) bool {
			return !isWirelessOpType(t) && !isATOpType(t) && !isComponentOpType(t)
		}},
		{"无线模块操作", CatPeripheral, "radar-line", isWirelessOpType},
		{"串口中断与 AT 指令", CatPeripheral, "terminal-box-line", isATOpType},
		{"传感器通用操作", CatPeripheral, "sensor-line", isComponentOpType},
		{CatSignal, CatSignal, "waveform-line", nil},
		{CatTool, CatTool, "tools-line", nil},
		{CatConfig, CatConfig, "settings-3-line", nil},
		{CatNative, CatNative, "braces-line", nil},
	}
	for ci, cat := range cats {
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
		rows = append(rows, paletteRowEntry{
			kind: paletteRowSection, key: fmt.Sprintf("sec:cat:%d", ci),
			icon: cat.icon, title: cat.title,
		})
		for _, def := range blockDefs {
			if def.Hidden || def.Category != cat.cat || (cat.filter != nil && !cat.filter(def.Type)) {
				continue
			}
			sub := blockDescription(def)
			if isWirelessOpType(def.Type) {
				sub = "通用操作 · " + sub
			}
			rows = append(rows, paletteRowEntry{
				kind: paletteRowItem, key: "blk:" + def.Type,
				blockType: def.Type, label: def.Name, sub: sub, category: def.Category,
			})
		}
	}

	// Wireless modules grouped by category.
	modCats := []string{"lora", "lora_uart", "lorawan", "wifi", "nbiot", "cat1", "gsm", "ble", "gnss", "g24", "rf433", "uwb"}
	visibleModules := ListModules()
	byModCat := make(map[string][]ModuleSpec, len(modCats))
	for _, m := range visibleModules {
		byModCat[m.Category] = append(byModCat[m.Category], m)
	}
	for _, cat := range modCats {
		mods := byModCat[cat]
		if len(mods) == 0 {
			continue
		}
		badgeText := fmt.Sprintf("%d 款", len(mods))
		rows = append(rows, paletteRowEntry{
			kind: paletteRowSection, key: "sec:mod:" + cat,
			icon: moduleIconName(cat), title: ModuleCategoryLabel(cat) + " 模组", badge: badgeText,
		})
		for _, m := range mods {
			rows = a.appendPaletteModelGroupRows(rows, m)
		}
	}

	// Component / sensor / actuator / display library.
	components := ListComponents()
	if len(components) > 0 {
		rows = append(rows, paletteRowEntry{
			kind: paletteRowSection, key: "sec:comp-root",
			icon: "sensor-line", title: "传感器与元器件库", badge: fmt.Sprintf("%d 类", len(components)),
		})
		byGroup := make(map[string][]ComponentSpec, 16)
		for _, cs := range components {
			byGroup[cs.Group] = append(byGroup[cs.Group], cs)
		}
		for _, group := range ComponentGroups() {
			list := byGroup[group]
			if len(list) == 0 {
				continue
			}
			rows = append(rows, paletteRowEntry{
				kind: paletteRowSection, key: "sec:comp:" + group,
				icon: componentGroupIconName(group), title: group,
			})
			for _, cs := range list {
				rows = a.appendPaletteCompFamilyRows(rows, cs)
			}
		}
	}
	return rows
}

func (a *App) appendPaletteModelGroupRows(rows []paletteRowEntry, m ModuleSpec) []paletteRowEntry {
	key := "mod:" + m.Name
	expanded := a.paletteExpanded == key
	var defs []*BlockDef
	if expanded {
		defs = ModelBlocksForModule(m.Name)
	}
	sub := m.Vendor + " · " + m.Interface
	badge := m.Interface
	if expanded {
		badge = fmt.Sprintf("%d", len(defs))
	}
	rows = append(rows, paletteRowEntry{
		kind: paletteRowModelHeader, key: key,
		label: m.Name, sub: sub, badge: badge, modSpec: m, modDefs: defs,
	})
	if expanded {
		cat := "module:" + m.Category
		for _, def := range defs {
			desc := def.Description
			if def.OpType == "module.init" {
				desc = "接在程序开头"
			}
			rows = append(rows, paletteRowEntry{
				kind: paletteRowItem, key: key + ":" + def.Type,
				blockType: def.Type, label: def.Name, sub: desc, category: cat,
			})
		}
	}
	return rows
}

func (a *App) appendPaletteCompFamilyRows(rows []paletteRowEntry, cs ComponentSpec) []paletteRowEntry {
	key := "fam:" + cs.ID
	expanded := a.paletteExpanded == key
	var defs []*BlockDef
	if expanded {
		rawDefs := ModelBlocksForFamily(cs.ID)
		defs = make([]*BlockDef, 0, len(rawDefs))
		for _, def := range rawDefs {
			defs = append(defs, def)
		}
	}
	modelCount := 0
	if strings.TrimSpace(cs.Models) != "" {
		modelCount = strings.Count(cs.Models, " / ") + 1
	}
	sub := cs.Models
	if cs.Group == BoardComponentGroup {
		sub = "直焊上板 · " + sub
	}
	if expanded {
		sub = fmt.Sprintf("%s · %d 块", sub, len(defs))
	}
	rows = append(rows, paletteRowEntry{
		kind: paletteRowCompFamilyHeader, key: key,
		label: cs.Name, sub: sub, badge: fmt.Sprintf("%d 款", modelCount),
		compSpec: cs, modelCount: modelCount,
	})
	if expanded {
		if cs.MountNote != "" {
			rows = append(rows, paletteRowEntry{
				kind: paletteRowMountNote, key: key + ":note",
				label: "直焊装配：" + cs.MountNote,
			})
		}
		cat := "component:" + cs.Group
		rows = append(rows, paletteRowEntry{
			kind: paletteRowItem, key: key + ":generic",
			blockType: "component.init", module: cs.ID,
			label: "通用 · " + cs.Name + " 初始化",
			sub:   fmt.Sprintf("通用入口 · %d 款兼容型号", modelCount), category: cat,
		})
		for _, def := range defs {
			rows = append(rows, paletteRowEntry{
				kind: paletteRowItem, key: key + ":" + def.Type,
				blockType: def.Type, label: def.Name, sub: def.ModelName + " · " + def.Description, category: cat,
			})
		}
	}
	return rows
}

func (a *App) renderPaletteList(c *ui.Context, p palette, query string) {
	rows := a.paletteRowsForUI(query)
	a.paletteListState.Key = func(i int) any { return rows[i].key }
	a.paletteListState.Label = func(i int) string {
		if rows[i].label != "" {
			return rows[i].label
		}
		return rows[i].title
	}
	list := ui.List(c.Key("palette-list"), &a.paletteListState, len(rows), func(i int) {
		r := rows[i]
		switch r.kind {
		case paletteRowSection:
			sectionLabel(c, p, r.icon, r.title, r.badge)
		case paletteRowItem:
			a.paletteItem(c, p, r.blockType, r.module, r.label, r.sub, r.category)
		case paletteRowCompactItem:
			a.paletteCompactItem(c, p, r.blockType, r.module, r.label, r.sub, r.category)
		case paletteRowSnippet:
			a.snippetPaletteItem(c, p, r.snippet)
		case paletteRowSnippetMore:
			more := iconButtonSmall(c, "stack-line", r.label, "打开代码片段库")
			if more.Clicked() {
				a.openSnippetLibrary()
			}
		case paletteRowModelHeader:
			a.renderPaletteModelHeader(c, p, r)
		case paletteRowCompFamilyHeader:
			a.renderPaletteCompFamilyHeader(c, p, r)
		case paletteRowCompItem:
			a.paletteItem(c, p, r.blockType, r.module, r.label, r.sub, r.category)
		case paletteRowMountNote:
			textT(c, r.label).FontSize(10).TextColor(p.Text3).Wrap().Padding(4, 6)
		case paletteRowFoldSimple:
			foldBack := iconButtonSmall(c, "arrow-up-s-line", r.label, "回到常用功能列表；搜索仍可找到全部积木")
			if foldBack.Clicked() {
				a.paletteSimpleAll = false
				a.paletteExpanded = ""
			}
		case paletteRowExpandAllSimple:
			allBtn := ui.ButtonBase(c).FillWidth().Height(36).Padding(4, 10).Radius(9).
				Background(p.Surface2).Border(1, p.Border).AlignItems(ui.Center).Gap(8).
				Cursor(ui.CursorPointer).Tooltip("展开后可以看到无线模组、传感器、工具等全部积木")
			hoverBg(allBtn, p.Hover, 9)
			if allBtn.Clicked() {
				a.paletteSimpleAll = true
				a.paletteExpanded = ""
			}
			allBtn = colorsOnly(allBtn)
			allBtn.Children(func() {
				ui.Icon(c, remixIcon("apps-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
				textT(c, "展开全部积木库").FontSize(12).Bold().TextColor(p.Text2).Grow(1).SingleLine()
				ui.Icon(c, remixIcon("arrow-right-s-line")).FontSize(16).TextColor(p.Text3).Shrink(0)
			})
			allBtn = pressState(allBtn, allBtn.Pressed(), 0.03)
			_ = allBtn
		case paletteRowEmptyHint:
			textT(c, r.label).FontSize(11.5).TextColor(p.Text3).Wrap().Padding(6, 8)
		}
	}).Grow(1).FillWidth().Gap(4).Padding(0, 2, 12, 2)
	list.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "search-line", "清空搜索关键词").Disabled(a.paletteSearch == "" && a.paletteSearchDraft == "").Chosen() {
			a.clearPaletteSearch()
		}
		if menuItem(m, "arrow-up-s-line", "折叠已展开的型号 / 元器件分组").Disabled(a.paletteExpanded == "").Chosen() {
			a.paletteExpanded = ""
		}
		m.Separator()
		if menuItem(m, "book-open-line", "打开上手指南").Chosen() {
			a.guideOpen = true
		}
		if menuItem(m, "stack-line", "打开代码片段库…").Chosen() {
			a.openSnippetLibrary()
		}
		if menuItem(m, "layout-grid-line", "打开可视化画布").Chosen() {
			a.centerTab = 0
		}
	})
}

func (a *App) renderPaletteModelHeader(c *ui.Context, p palette, r paletteRowEntry) {
	m := r.modSpec
	key := r.key
	defs := r.modDefs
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
		if initType == "" {
			for _, d := range ModelBlocksForModule(m.Name) {
				if d.OpType == "module.init" {
					initType = d.Type
					break
				}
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
	a.paletteExpandHeader(c, p, key, moduleIconName(m.Category), r.label, r.sub, "module:"+m.Category, r.badge, menu)
}

func (a *App) renderPaletteCompFamilyHeader(c *ui.Context, p palette, r paletteRowEntry) {
	cs := r.compSpec
	key := r.key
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
	a.paletteExpandHeader(c, p, key, componentIconName(cs), r.label, r.sub, "family:"+cs.ID, r.badge, menu)
}

// hoverBg paints a hover fill in the element's Draw callback so moving the
// pointer across list/sidebar rows only repaints the hovered row instead of
// triggering a full view rebuild on every hover transition.
func hoverBg(e ui.Element, col ui.Color, radius float32) ui.Element {
	return e.Draw(func(pt *ui.Painter, r ui.Rect) {
		if e.Valid() && e.Hovered() {
			pt.Fill(r, col, radius)
		}
	})
}
