package app

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

const chipPickerPageSize = 80

type chipPickerListCacheKey struct {
	query      string
	kind       string
	group      string
	page       int
	catalogLen int
	usageRev   uint64
	sdkRev     uint64
}

type chipPickerSideCacheKey struct {
	catalogLen int
	vendorLen  int
	coreLen    int
	familyLen  int
}

type chipPickerEntry struct {
	isHeader bool
	title    string
	hint     string
	brief    chipBrief
	tier     int8
	sdk      chipSDKSummary
	specText string
	meta     string
}

type chipPickerSideEntry struct {
	isHeader    bool
	icon        string
	label       string
	displayText string
	count       int
	countText   string
	kind        string
	groupID     string
}

func chipBriefSpecText(b chipBrief) string {
	specText := fmt.Sprintf("%s · %d脚", formatChipMemory(b.FlashKB, b.RAMKB), b.PinCount)
	if b.ClockMHz > 0 {
		specText = fmt.Sprintf("%dMHz · %s", b.ClockMHz, specText)
	}
	return specText
}

func chipBriefMeta(b chipBrief) string {
	meta := chipVendorLabel(b.Vendor) + " · " + b.CoreGroup
	if b.FamilyLabel != "" {
		meta += " · " + b.FamilyLabel
	}
	return meta
}

// buildChipPickerEntries precomputes the section headers and per-row display
// strings for one catalogue page. The picker rebuilds its list on every scroll
// frame, so doing this once per page instead of formatting 80 rows each frame
// removes a large amount of short-lived string allocation.
func buildChipPickerEntries(items []chipBrief) []chipPickerEntry {
	entries := make([]chipPickerEntry, 0, len(items)+2)
	lastTier := -1
	for _, b := range items {
		tier := chipPickerTierForBrief(b.Name)
		if tier != lastTier {
			if tier == 1 {
				entries = append(entries, chipPickerEntry{isHeader: true, title: "以下芯片需先下载支持包", hint: "下载完成后即可直接使用"})
			} else if tier == 2 {
				entries = append(entries, chipPickerEntry{isHeader: true, title: "以下芯片暂无支持包", hint: "已移到可用列表之外"})
			}
			lastTier = tier
		}
		entries = append(entries, chipPickerEntry{
			brief: b, tier: int8(tier), sdk: ChipSDKSummary(b.Name),
			specText: chipBriefSpecText(b), meta: chipBriefMeta(b),
		})
	}
	return entries
}

func (a *App) chipPickerCurrentName() string {
	if a.chipPickerTarget == "settings" {
		return a.settingsChip
	}
	return a.proj.Chip
}

// openChipPicker shows the searchable catalogue modal. target is "header" for
// the main toolbar chip button, or "settings" when opened from project
// settings (the chosen chip is staged into settingsChip until Apply).
func (a *App) openChipPicker(target string) {
	a.chipPickerOpen = true
	a.chipPickerTarget = target
	a.chipPickerQuery = ""
	// The picker opens directly in category mode with "常用" as the first
	// category; it shows curated chips until the user has usage history.
	a.chipPickerKind = chipPickerKindCommon
	a.chipPickerGroup = ""
	a.chipPickerPage = 0
	a.chipPickerChoice = chipPickDefault(a.chipPickerCurrentName())
}

func (a *App) closeChipPicker() {
	a.chipPickerOpen = false
}

func (a *App) confirmChipPicker() {
	name := strings.TrimSpace(a.chipPickerChoice)
	if name == "" || lookupChip(name) == nil {
		return
	}
	target := a.chipPickerTarget
	current := a.chipPickerCurrentName()
	a.chipPickerOpen = false
	if target == "settings" {
		// Staged only until project settings are applied/saved.
		a.settingsChip = name
		return
	}
	if strings.EqualFold(current, name) {
		// Confirming the already-active chip still refreshes its "常用"
		// recency position.
		recordChipUsage(name)
		return
	}
	a.applyChipChange(name)
}

func chipPickerGroupLabel(kind, id string) string {
	groups := chipVendorGroups
	switch kind {
	case chipPickerKindCore:
		groups = chipCoreGroups
	case chipPickerKindFamily:
		groups = chipFamilyGroups
	}
	for _, g := range groups {
		if g.ID == id {
			return g.Label
		}
	}
	if id == "" {
		return "全部"
	}
	return id
}

func chipPickerScopeName(kind, group string) string {
	switch kind {
	case chipPickerKindCommon:
		return "常用芯片（最近使用优先；未使用时显示精选）"
	case chipPickerKindCurated:
		return "精选芯片（手工校准引脚表）"
	case chipPickerKindVendor:
		if group == "" {
			return "全部厂商"
		}
		return "厂商 · " + chipPickerGroupLabel(kind, group)
	case chipPickerKindCore:
		if group == "" {
			return "全部内核"
		}
		return "内核 · " + chipPickerGroupLabel(kind, group)
	case chipPickerKindFamily:
		if group == "" {
			return "全部系列"
		}
		return "系列 · " + chipPickerGroupLabel(kind, group)
	}
	return "全部芯片"
}

// chipPickerSidebar is always visible now: categories are the primary
// navigation instead of a secondary filter behind top tabs. The first entry
// is "常用" and is the default view when the dialog opens.
func (a *App) chipPickerSidebar(c *ui.Context, p palette) {
	catalogLen := CatalogChipCount()
	ui.Column(c).Width(226).FillHeight().Shrink(0).Gap(4).Padding(0, 0, 4, 0).Children(func() {
		sideButton := func(iconName, label, displayText, countText string, active bool, onClick func()) {
			item := ui.ButtonBase(c).FillWidth().Height(31).Padding(3, 8).Radius(7).
				Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
			if active {
				item = item.Border(1, p.Accent).Background(p.AccentSoft)
			} else {
				hoverBg(item, p.Hover, 7)
			}
			if item.Clicked() && onClick != nil {
				onClick()
			}
			item.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					tc := p.Text2
					if active {
						tc = p.Accent
					}
					ui.Icon(c, remixIcon(iconName)).FontSize(13.5).TextColor(tc).Shrink(0)
					textT(c, displayText).FontSize(11.2).TextColor(tc).Grow(1).SingleLine().Tooltip(label)
					textT(c, countText).FontSize(10).TextColor(p.Text4).SingleLine()
				})
			})
		}
		selectKind := func(kind, group string) {
			a.chipPickerKind = kind
			a.chipPickerGroup = group
			a.chipPickerQuery = ""
			a.chipPickerPage = 0
			a.chipPickerChoice = ""
		}
		usageRev := atomic.LoadUint64(&chipUsageRevision)
		if a.chipPickerCommonCount <= 0 || a.chipPickerCommonRev != usageRev {
			commonCount := len(commonChipBriefs(loadChipUsageHistory()))
			if commonCount == 0 {
				commonCount = chipCommonLimit()
			}
			a.chipPickerCommonCount = commonCount
			a.chipPickerCommonRev = usageRev
		}
		commonCount := a.chipPickerCommonCount
		commonLabel, allLabel := "常用", "全部芯片"
		sideButton("history-line", commonLabel, fitRunes(commonLabel, 17), fmt.Sprintf("%d", commonCount), a.chipPickerKind == chipPickerKindCommon, func() {
			selectKind(chipPickerKindCommon, "")
		})
		sideButton("stack-line", allLabel, fitRunes(allLabel, 17), fmt.Sprintf("%d", catalogLen), a.chipPickerKind == chipPickerKindAll, func() {
			selectKind(chipPickerKindAll, "")
		})
		// Curated chips are merged into 常用 (shown until usage history grows).
		ui.Box(c).Width(1).FillWidth().Height(1).Background(p.Border)
		sideKey := chipPickerSideCacheKey{
			catalogLen: catalogLen,
			vendorLen:  len(chipVendorGroups),
			coreLen:    len(chipCoreGroups),
			familyLen:  len(chipFamilyGroups),
		}
		var sideEntries []chipPickerSideEntry
		if a.chipPickerSideValid && a.chipPickerSideKey == sideKey {
			sideEntries = a.chipPickerSideEntries
		} else {
			sideEntries = make([]chipPickerSideEntry, 0, len(chipVendorGroups)+len(chipCoreGroups)+len(chipFamilyGroups)+3)
			appendSection := func(iconName, title string, groups []ChipPickerGroup, kind, itemIcon string) {
				sideEntries = append(sideEntries, chipPickerSideEntry{
					isHeader: true, icon: iconName, label: fmt.Sprintf("%s · %d", title, len(groups)), kind: kind,
				})
				for _, g := range groups {
					sideEntries = append(sideEntries, chipPickerSideEntry{
						icon: itemIcon, label: g.Label, displayText: fitRunes(g.Label, 17),
						count: g.Count, countText: fmt.Sprintf("%d", g.Count), kind: kind, groupID: g.ID,
					})
				}
			}
			appendSection("folder-3-line", "厂商分类", chipVendorGroups, chipPickerKindVendor, "folder-3-line")
			appendSection("cpu-line", "内核分类", chipCoreGroups, chipPickerKindCore, "cpu-line")
			appendSection("node-tree", "系列分类", chipFamilyGroups, chipPickerKindFamily, "node-tree")
			a.chipPickerSideKey = sideKey
			a.chipPickerSideEntries = sideEntries
			a.chipPickerSideValid = true
		}
		a.chipPickerSideListState.Key = func(i int) any {
			e := sideEntries[i]
			if e.isHeader {
				return "hdr:" + e.kind
			}
			return e.kind + ":" + e.groupID
		}
		a.chipPickerSideListState.Label = func(i int) string { return sideEntries[i].label }
		ui.List(c.Key("chip-picker-sidebar"), &a.chipPickerSideListState, len(sideEntries), func(i int) {
			e := sideEntries[i]
			if e.isHeader {
				ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Padding(2, 6, 2, 2).Margin(4, 0, 0, 0).Children(func() {
					ui.Icon(c, remixIcon(e.icon)).FontSize(12.5).TextColor(p.Text4).Shrink(0)
					textT(c, e.label).FontSize(10).Bold().TextColor(p.Text4).SingleLine()
				})
				return
			}
			active := a.chipPickerKind == e.kind && a.chipPickerGroup == e.groupID
			sideButton(e.icon, e.label, e.displayText, e.countText, active, func() {
				selectKind(e.kind, e.groupID)
			})
		}).Grow(1).FillWidth().Gap(3).Padding(0, 0, 4, 0)
	})
}

// chipPickerSectionHeader separates the immediately usable chips from those
// that need a support-pack download or have no support pack at all.
func (a *App) chipPickerSectionHeader(c *ui.Context, p palette, title, hint string) {
	ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(6).Padding(8, 2, 2, 2).Children(func() {
		ui.Box(c).Width(3).Height(13).Radius(2).Background(p.Warn).Shrink(0)
		textT(c, title).FontSize(10.8).Bold().TextColor(p.Text2).SingleLine()
		if hint != "" {
			textT(c, hint).FontSize(9.8).TextColor(p.Text3).SingleLine().Grow(1)
		}
	})
}

func (a *App) chipPickerRow(c *ui.Context, p palette, e *chipPickerEntry, currentName string) {
	winW, _ := c.Size()
	mobile := isMobileLayoutWidth(winW)
	b := e.brief
	selected := strings.EqualFold(a.chipPickerChoice, b.Name)
	isCurrent := strings.EqualFold(currentName, b.Name)
	sdk := e.sdk
	specText := e.specText
	meta := e.meta
	rowH, rowPadV, rowPadH := float32(49), float32(7), float32(10)
	if mobile {
		rowH, rowPadV, rowPadH = 61, 6, 8
	}
	row := ui.ButtonBase(c).FillWidth().Height(rowH).Padding(rowPadV, rowPadH).Radius(8).
		Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
	if selected {
		row = row.Border(1, p.Accent).Background(p.AccentSoft)
	} else {
		hoverBg(row, p.Hover, 8)
	}
	if row.Clicked() {
		a.chipPickerChoice = b.Name
	}
	if mobile {
		row.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Box(c).Width(28).Height(28).Radius(7).Background(alphaColor(p.Accent, 0.12)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon("cpu-line")).FontSize(15).TextColor(p.Accent)
				})
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					searchHighlightElement(c, p, b.Name, a.chipPickerQuery, 12.2, p.Text, true).Grow(1).SingleLine()
					searchHighlightElement(c, p, meta, a.chipPickerQuery, 9.8, p.Text3, false).SingleLine().Tooltip(meta)
					searchHighlightElement(c, p, specText, a.chipPickerQuery, 9.6, p.Text4, false).SingleLine().Tooltip(specText)
				})
				ui.Box(c).Width(30).Height(30).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					if selected {
						ui.Icon(c, remixIcon("check-circle-fill")).FontSize(17).TextColor(p.Accent)
					} else if isCurrent {
						ui.Icon(c, remixIcon("check-line")).FontSize(16).TextColor(p.Text3)
					} else if sdk.OK && sdk.Ready {
						ui.Icon(c, remixIcon("shield-check-line")).FontSize(15).TextColor(p.Success).
							Tooltip(sdk.PackName + " · " + sdk.Label)
					} else if sdk.OK {
						ui.Icon(c, remixIcon("file-download-line")).FontSize(15).TextColor(p.Warn).
							Tooltip("需下载支持包 · " + sdk.PackName + " · " + sdk.Label)
					}
				})
			})
		})
		row = row.ContextMenu(func(m *ui.Menu) {
			if menuItem(m, "check-line", "确认使用此芯片并关闭").Chosen() {
				a.chipPickerChoice = b.Name
				a.confirmChipPicker()
			}
			if menuItem(m, "radio-button-line", "仅选中（不关闭弹窗）").Chosen() {
				a.chipPickerChoice = b.Name
			}
			m.Separator()
			if menuItem(m, "file-copy-line", "复制芯片型号").Chosen() {
				a.copyTextValue("芯片型号", b.Name)
			}
			if menuItem(m, "cpu-line", "复制厂商 / 内核 / 封装信息").Chosen() {
				a.copyTextValue("芯片信息", fmt.Sprintf("%s · %s · %s · %s · %d脚 · %s · %dMHz", b.Name, chipVendorLabel(b.Vendor), b.CoreGroup, b.FamilyLabel, b.PinCount, formatChipMemory(b.FlashKB, b.RAMKB), b.ClockMHz))
			}
			vendorLabel := chipVendorLabel(b.Vendor)
			if vendorLabel != "" {
				if menuItem(m, "search-line", "搜索该厂商全部芯片："+vendorLabel).Chosen() {
					a.chipPickerQuery = vendorLabel
					a.chipPickerPage = 0
					a.chipPickerChoice = ""
				}
			}
			if b.FamilyLabel != "" {
				if menuItem(m, "node-tree", "搜索该系列："+b.FamilyLabel).Chosen() {
					a.chipPickerQuery = b.FamilyLabel
					a.chipPickerPage = 0
					a.chipPickerChoice = ""
				}
			}
			m.Separator()
			if menuItem(m, "information-line", "查看芯片详情摘要").Chosen() {
				a.status = fmt.Sprintf("%s · %s · %s · %dKB Flash / %dKB RAM · %dMHz", b.Name, vendorLabel, b.CoreGroup, b.FlashKB, b.RAMKB, b.ClockMHz)
				a.toast(fitRunes(b.Name+" · "+vendorLabel+" · "+formatChipMemory(b.FlashKB, b.RAMKB), 96))
			}
		})
		return
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Width(30).Height(30).Radius(8).Background(alphaColor(p.Accent, 0.12)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("cpu-line")).FontSize(16).TextColor(p.Accent)
			})
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						searchHighlightElement(c, p, b.Name, a.chipPickerQuery, 12.5, p.Text, true).SingleLine()
						if isCurrent {
							iconBadge(c, "check-line", "当前", p.Text2, p.Surface)
						}
						if b.Curated {
							iconBadge(c, "sparkling-line", "精选", p.Accent, p.AccentSoft)
						}
					})
				})
				searchHighlightElement(c, p, meta, a.chipPickerQuery, 10.2, p.Text3, false).SingleLine().Tooltip(meta)
			})
			ui.Column(c).Shrink(0).Gap(1).AlignItems(ui.End).Children(func() {
				searchHighlightElement(c, p, specText, a.chipPickerQuery, 10.2, p.Text4, false).SingleLine()
				if selected {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("check-line")).FontSize(11).TextColor(p.Accent).Shrink(0)
						textT(c, "已选中").FontSize(10).TextColor(p.Accent).SingleLine()
					})
				} else if sdk.OK && sdk.Ready {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("shield-check-line")).FontSize(10.5).TextColor(p.Success).Shrink(0)
						textT(c, "设备包就绪").FontSize(10).TextColor(p.Success).SingleLine()
					}).Tooltip(sdk.PackName + " · " + sdk.Label)
				} else if sdk.OK {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("file-download-line")).FontSize(10.5).TextColor(p.Warn).Shrink(0)
						textT(c, "需下载支持包").FontSize(10).TextColor(p.Warn).SingleLine()
					}).Tooltip(sdk.PackName + " · " + sdk.Label)
				} else {
					textT(c, "暂不支持").FontSize(10).TextColor(p.Text4).SingleLine()
				}
			})
		})
	})
	row = row.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "check-line", "确认使用此芯片并关闭").Chosen() {
			a.chipPickerChoice = b.Name
			a.confirmChipPicker()
		}
		if menuItem(m, "radio-button-line", "仅选中（不关闭弹窗）").Chosen() {
			a.chipPickerChoice = b.Name
		}
		m.Separator()
		if menuItem(m, "file-copy-line", "复制芯片型号").Chosen() {
			a.copyTextValue("芯片型号", b.Name)
		}
		if menuItem(m, "cpu-line", "复制厂商 / 内核 / 封装信息").Chosen() {
			a.copyTextValue("芯片信息", fmt.Sprintf("%s · %s · %s · %s · %d脚 · %s · %dMHz", b.Name, chipVendorLabel(b.Vendor), b.CoreGroup, b.FamilyLabel, b.PinCount, formatChipMemory(b.FlashKB, b.RAMKB), b.ClockMHz))
		}
		vendorLabel := chipVendorLabel(b.Vendor)
		if vendorLabel != "" {
			if menuItem(m, "search-line", "搜索该厂商全部芯片："+vendorLabel).Chosen() {
				a.chipPickerQuery = vendorLabel
				a.chipPickerPage = 0
				a.chipPickerChoice = ""
			}
		}
		if b.FamilyLabel != "" {
			if menuItem(m, "node-tree", "搜索该系列："+b.FamilyLabel).Chosen() {
				a.chipPickerQuery = b.FamilyLabel
				a.chipPickerPage = 0
				a.chipPickerChoice = ""
			}
		}
		m.Separator()
		if menuItem(m, "information-line", "查看芯片详情摘要").Chosen() {
			a.status = fmt.Sprintf("%s · %s · %s · %dKB Flash / %dKB RAM · %dMHz", b.Name, vendorLabel, b.CoreGroup, b.FlashKB, b.RAMKB, b.ClockMHz)
			a.toast(fitRunes(b.Name+" · "+vendorLabel+" · "+formatChipMemory(b.FlashKB, b.RAMKB), 96))
		}
	})
}

func (a *App) chipPickerMobileMenu(c *ui.Context, p palette, filterKind, filterGroup string) {
	label := "全部"
	switch filterKind {
	case chipPickerKindCommon:
		label = "常用"
	case chipPickerKindCurated:
		label = "精选"
	case chipPickerKindVendor:
		label = "厂商"
	case chipPickerKindCore:
		label = "内核"
	case chipPickerKindFamily:
		label = "系列"
	}
	if filterGroup != "" && filterKind != chipPickerKindAll && filterKind != chipPickerKindCommon {
		label = chipPickerGroupLabel(filterKind, filterGroup)
	}
	selectKind := func(kind, group string) {
		a.chipPickerKind = kind
		a.chipPickerGroup = group
		a.chipPickerQuery = ""
		a.chipPickerPage = 0
		a.chipPickerChoice = ""
	}
	mb := ui.MenuButton(c, fitRunes("分类："+label, 10), func(m *ui.Menu) {
		m.MaxWidth(280)
		if menuItem(m, "history-line", "常用芯片").Chosen() {
			selectKind(chipPickerKindCommon, "")
		}
		if menuItem(m, "stack-line", "全部芯片 ("+fmt.Sprintf("%d", CatalogChipCount())+")").Chosen() {
			selectKind(chipPickerKindAll, "")
		}
		m.Separator()
		m.Submenu("按厂商分类", func(mm *ui.Menu) {
			for _, g := range chipVendorGroups {
				g := g
				if menuItem(mm, "folder-3-line", fmt.Sprintf("%s (%d)", g.Label, g.Count)).Chosen() {
					selectKind(chipPickerKindVendor, g.ID)
				}
			}
		})
		m.Submenu("按内核分类", func(mm *ui.Menu) {
			for _, g := range chipCoreGroups {
				g := g
				if menuItem(mm, "cpu-line", fmt.Sprintf("%s (%d)", g.Label, g.Count)).Chosen() {
					selectKind(chipPickerKindCore, g.ID)
				}
			}
		})
		m.Submenu("按系列分类", func(mm *ui.Menu) {
			for _, g := range chipFamilyGroups {
				g := g
				if menuItem(mm, "node-tree", fmt.Sprintf("%s (%d)", g.Label, g.Count)).Chosen() {
					selectKind(chipPickerKindFamily, g.ID)
				}
			}
		})
	}).Height(34).Padding(4, 8).Radius(8).FontSize(11.3).Border(1, p.Border).Background(p.Surface2).Shrink(0)
	_ = mb
}

func (a *App) chipPickerDialog(c *ui.Context, p palette) {
	if !a.chipPickerOpen {
		return
	}
	// The picker is a 10k-chip catalogue modal; skip enter/press springs so
	// opening, selecting and confirming never stack multi-second full-frame
	// rebuilds on slow software-rendered or high-DPI machines.
	prevMotion := isDialogMotionSuspended()
	setDialogMotionSuspended(true)
	defer setDialogMotionSuspended(prevMotion)
	winW, _ := c.Size()
	mobile := isMobileLayoutWidth(winW)
	dialogBase(c, &a.chipPickerOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.50))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			totalAll := CatalogChipCount()
			hint := fmt.Sprintf("共 %d 款芯片", totalAll)
			dialogHeader(c, p, "cpu-line", "选择目标芯片", hint, a.closeChipPicker)

			searchPad := float32(20)
			if mobile {
				searchPad = 12
			}
			ui.Row(c).FillWidth().Shrink(0).Padding(0, searchPad).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("search-line")).FontSize(16).TextColor(p.Text3).Shrink(0)
				placeholder := "搜索型号或厂商，支持拼音与首字母，如 yifa / STM32F103"
				if mobile {
					placeholder = "搜索型号或厂商"
				}
				search := ui.TextInput(c, &a.chipPickerQuery).Grow(1).FontSize(12.5).Label(T("搜索芯片")).
					Placeholder(placeholder)
				search.OnChange(func() {
					a.chipPickerPage = 0
					a.chipPickerChoice = ""
				})
				if a.onboarding.active {
					if bx, by := search.LocalToWindow(0, 0); by > 0 {
						sw := float32(840) - 64
						if mobile {
							sw = winW - 32
						}
						if sw < 200 {
							sw = 200
						}
						a.recordOnboardingTarget("chip-search", ui.Rect{X: bx, Y: by, W: sw, H: 38})
					}
				}
				if a.chipPickerQuery != "" {
					clear := iconButtonSmall(c, "close-circle-line", "清空", "清空搜索关键词")
					if clear.Clicked() {
						a.chipPickerQuery = ""
						a.chipPickerPage = 0
						a.chipPickerChoice = ""
					}
				}
			})

			query := strings.TrimSpace(a.chipPickerQuery)
			filterKind, filterGroup := a.chipPickerKind, a.chipPickerGroup
			if query != "" {
				// Free-text search always spans the whole catalogue so a
				// chip outside "常用" is reachable without switching category.
				filterKind, filterGroup = chipPickerKindAll, ""
			}
			usageRev := atomic.LoadUint64(&chipUsageRevision)
			sdkRev := currentChipSDKSummaryRev()
			catCount := CatalogChipCount()
			var items []chipBrief
			var total, pages, page int
			if a.chipPickerCacheValid &&
				a.chipPickerCacheQuery == a.chipPickerQuery &&
				a.chipPickerCacheKind == filterKind &&
				a.chipPickerCacheGroup == filterGroup &&
				a.chipPickerCachePage == a.chipPickerPage &&
				a.chipPickerCacheCatalogLen == catCount &&
				a.chipPickerCacheUsageRev == usageRev &&
				a.chipPickerCacheSDKRev == sdkRev {
				items = a.chipPickerCacheItems
				total = a.chipPickerCacheTotal
				pages = a.chipPickerCachePages
				page = a.chipPickerCacheOutPage
			} else {
				items, total, pages, page = filterChipPicker(a.chipPickerQuery, filterKind, filterGroup, a.chipPickerPage, chipPickerPageSize)
				a.chipPickerCacheValid = true
				a.chipPickerCacheQuery = a.chipPickerQuery
				a.chipPickerCacheKind = filterKind
				a.chipPickerCacheGroup = filterGroup
				a.chipPickerCachePage = a.chipPickerPage
				a.chipPickerCacheCatalogLen = catCount
				a.chipPickerCacheUsageRev = usageRev
				a.chipPickerCacheSDKRev = sdkRev
				a.chipPickerCacheItems = items
				a.chipPickerCacheTotal = total
				a.chipPickerCachePages = pages
				a.chipPickerCacheOutPage = page
			}
			a.chipPickerPage = page

			if mobile {
				ui.Row(c).FillWidth().Shrink(0).Padding(4, 12).Gap(6).AlignItems(ui.Center).Children(func() {
					a.chipPickerMobileMenu(c, p, filterKind, filterGroup)
					summary := fmt.Sprintf("匹配 %d 款", total)
					if query != "" {
						summary = fmt.Sprintf("匹配 %d 款 · “%s”", total, query)
					}
					textT(c, summary).FontSize(10.6).TextColor(p.Text3).Grow(1).SingleLine().Tooltip(summary)
				})
			}

			bodyStart := func() {
				if len(items) == 0 {
					ui.Column(c).Grow(1).FillWidth().Padding(34, 18).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("search-line")).FontSize(34).TextColor(alphaColor(p.Text3, 0.75)).Shrink(0)
						textT(c, "没有找到匹配的芯片").FontSize(14).Bold().TextColor(p.Text2).SingleLine()
					})
					return
				}
				currentName := a.chipPickerCurrentName()
				rowKey := chipPickerListCacheKey{
					query: a.chipPickerQuery, kind: filterKind, group: filterGroup, page: page,
					catalogLen: catCount, usageRev: usageRev, sdkRev: sdkRev,
				}
				var entries []chipPickerEntry
				if a.chipPickerRowsValid && a.chipPickerRowsKey == rowKey {
					entries = a.chipPickerRows
				} else {
					entries = buildChipPickerEntries(items)
					a.chipPickerRowsKey = rowKey
					a.chipPickerRows = entries
					a.chipPickerRowsValid = true
				}
				a.chipPickerListState.Key = func(i int) any {
					if entries[i].isHeader {
						return "hdr:" + entries[i].title
					}
					return entries[i].brief.Name
				}
				a.chipPickerListState.Label = func(i int) string {
					if entries[i].isHeader {
						return entries[i].title
					}
					return entries[i].brief.Name
				}
				ui.List(c.Key("chip-picker-list"), &a.chipPickerListState, len(entries), func(i int) {
					e := &entries[i]
					if e.isHeader {
						a.chipPickerSectionHeader(c, p, e.title, e.hint)
						return
					}
					a.chipPickerRow(c, p, e, currentName)
				}).Grow(1).FillWidth().Gap(4).Padding(0, 0, 4, 0)
			}
			if mobile {
				ui.Column(c).Grow(1).FillWidth().Padding(4, 12, 4, 12).Gap(4).Children(bodyStart)
			} else {
				ui.Row(c).Grow(1).FillWidth().Padding(4, 20, 4, 20).Gap(12).Children(func() {
					a.chipPickerSidebar(c, p)
					ui.Box(c).Width(1).FillHeight().Background(p.Border)
					ui.Column(c).Grow(1).FillHeight().Gap(6).Children(func() {
						summary := fmt.Sprintf("%s · %d 款", chipPickerScopeName(filterKind, filterGroup), total)
						if query != "" {
							summary = fmt.Sprintf("搜索“%s” · %d 款", query, total)
						}
						if total > 0 {
							first := page*chipPickerPageSize + 1
							last := first + len(items) - 1
							summary += fmt.Sprintf(" · 第 %d–%d 款", first, last)
						}
						ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
							scopeIcon := "stack-line"
							switch filterKind {
							case chipPickerKindCommon:
								scopeIcon = "history-line"
							case chipPickerKindCurated:
								scopeIcon = "sparkling-line"
							case chipPickerKindVendor:
								scopeIcon = "folder-3-line"
							case chipPickerKindCore:
								scopeIcon = "cpu-line"
							case chipPickerKindFamily:
								scopeIcon = "node-tree"
							}
							if query != "" {
								scopeIcon = "search-line"
							}
							ui.Icon(c, remixIcon(scopeIcon)).FontSize(13.5).TextColor(p.Text3).Shrink(0)
							textT(c, summary).FontSize(10.8).TextColor(p.Text3).Grow(1).SingleLine().Tooltip(summary)
							if a.chipPickerChoice != "" {
								ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
									ui.Icon(c, remixIcon("check-line")).FontSize(12).TextColor(p.Accent).Shrink(0)
									textT(c, "已选："+fitRunes(a.chipPickerChoice, 24)).FontSize(10.8).TextColor(p.Accent).SingleLine()
								})
							}
						})
						bodyStart()
					})
				})
			}

			if mobile {
				ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
				ui.Column(c).FillWidth().Shrink(0).Padding(8, 12, 10, 12).Gap(6).Children(func() {
					choice := strings.TrimSpace(a.chipPickerChoice)
					choiceText := "尚未选择芯片"
					if choice != "" {
						if chip := lookupChip(choice); chip != nil {
							choiceText = fmt.Sprintf("已选：%s · %s · %s", chip.Name, chip.Vendor, chip.Core)
						}
					}
					textT(c, choiceText).FontSize(10.5).TextColor(p.Text2).SingleLine().Tooltip(choiceText)
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						prev := iconOnlyButton(c, "arrow-left-s-line", "上一页芯片").Width(32).Height(34).Radius(8).Border(1, p.Border).Background(p.Surface2).Label(T("上一页芯片"))
						if page <= 0 {
							prev = prev.Disabled(true)
						}
						if prev.Clicked() && page > 0 {
							a.chipPickerPage = page - 1
							a.chipPickerChoice = ""
						}
						pageLabel := fmt.Sprintf("%d / %d", page+1, pages)
						if pages == 0 {
							pageLabel = "0 / 0"
						}
						ui.Box(c).Grow(1).Height(34).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							textT(c, pageLabel).FontSize(10.8).TextColor(p.Text3).SingleLine()
						})
						next := iconOnlyButton(c, "arrow-right-s-line", "下一页芯片").Width(32).Height(34).Radius(8).Border(1, p.Border).Background(p.Surface2).Label(T("下一页芯片"))
						if pages == 0 || page >= pages-1 {
							next = next.Disabled(true)
						}
						if next.Clicked() && page < pages-1 {
							a.chipPickerPage = page + 1
							a.chipPickerChoice = ""
						}
						cancel := iconOnlyButton(c, "close-line", "关闭芯片选择器").Width(32).Height(34).Radius(8).Border(1, p.Border).Background(p.Surface2).Label(T("关闭芯片选择器"))
						if cancel.Clicked() {
							a.closeChipPicker()
						}
						confirmLabel := "使用此芯片"
						if a.chipPickerTarget == "settings" {
							confirmLabel = "设为工程芯片"
						}
						confirm := primaryIconButton(c, "check-line", confirmLabel, "确认选择并应用芯片").Height(34).Radius(8)
						if choice == "" || lookupChip(choice) == nil {
							confirm = confirm.Disabled(true)
						}
						if confirm.Clicked() {
							a.confirmChipPicker()
						}
					})
				})
				return
			}
			dialogFooterRow(c, p, func() {
				choice := strings.TrimSpace(a.chipPickerChoice)
				choiceText := "尚未选择芯片"
				if choice != "" {
					if chip := lookupChip(choice); chip != nil {
						choiceText = fmt.Sprintf("已选择：%s · %s · %s · %s", chip.Name, chip.Vendor, chip.Core, formatChipMemory(chip.FlashKB, chip.RAMKB))
					}
					if sdk := ChipSDKSummary(choice); sdk.OK {
						choiceText += " · " + sdk.PackName
						if sdk.Ready {
							choiceText += "（已就绪）"
						} else {
							choiceText += "（需下载）"
						}
					}
				}
				textT(c, choiceText).FontSize(10.8).TextColor(p.Text2).Grow(1).SingleLine().Tooltip(choiceText)
				prev := iconButtonSmall(c, "arrow-left-s-line", "上一页", "上一页芯片")
				if page <= 0 {
					prev = prev.Disabled(true)
				}
				if prev.Clicked() && page > 0 {
					a.chipPickerPage = page - 1
					a.chipPickerChoice = ""
				}
				pageLabel := fmt.Sprintf("%d / %d", page+1, pages)
				if pages == 0 {
					pageLabel = "0 / 0"
				}
				textT(c, pageLabel).FontSize(10.8).TextColor(p.Text3).Width(54).SingleLine()
				next := iconButtonSmall(c, "arrow-right-s-line", "下一页", "下一页芯片")
				if pages == 0 || page >= pages-1 {
					next = next.Disabled(true)
				}
				if next.Clicked() && page < pages-1 {
					a.chipPickerPage = page + 1
					a.chipPickerChoice = ""
				}
				cancel := iconButton(c, "close-line", "取消", "关闭芯片选择器")
				if cancel.Clicked() {
					a.closeChipPicker()
				}
				confirmLabel := "使用此芯片"
				if a.chipPickerTarget == "settings" {
					confirmLabel = "设为工程芯片"
				}
				confirm := primaryIconButton(c, "check-line", confirmLabel, "确认选择并应用芯片")
				if choice == "" || lookupChip(choice) == nil {
					confirm = confirm.Disabled(true)
				}
				if confirm.Clicked() {
					a.confirmChipPicker()
				}
			})
		})
	})
}
