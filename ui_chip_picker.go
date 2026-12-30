package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

const chipPickerPageSize = 80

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
	ui.Column(c).Width(226).FillHeight().Shrink(0).Gap(4).Padding(0, 0, 4, 0).Children(func() {
		sideButton := func(label string, count int, active bool, onClick func()) {
			item := ui.ButtonBase(c).FillWidth().Height(30).Padding(3, 8).Radius(7).
				Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
			if active {
				item = item.Border(1, p.Accent).Background(p.AccentSoft)
			} else if item.Hovered() {
				item = item.Background(p.Hover)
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
					ui.Text(c, fitRunes(label, 22)).FontSize(11.2).TextColor(tc).Grow(1).SingleLine().Tooltip(label)
					ui.Text(c, fmt.Sprintf("%d", count)).FontSize(10).TextColor(p.Text4).SingleLine()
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
		commonCount := len(commonChipBriefs(loadChipUsageHistory()))
		if commonCount == 0 {
			commonCount = chipCommonLimit()
		}
		sideButton("常用", commonCount, a.chipPickerKind == chipPickerKindCommon, func() {
			selectKind(chipPickerKindCommon, "")
		})
		sideButton("全部芯片", CatalogChipCount(), a.chipPickerKind == chipPickerKindAll, func() {
			selectKind(chipPickerKindAll, "")
		})
		sideButton("精选芯片", len(chipDB), a.chipPickerKind == chipPickerKindCurated, func() {
			selectKind(chipPickerKindCurated, "")
		})
		ui.Box(c).Width(1).FillWidth().Height(1).Background(p.Border)
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(3).Padding(0, 0, 4, 0).Children(func() {
				section := func(title string, groups []ChipPickerGroup, kind string) {
					ui.Text(c, fmt.Sprintf("%s · %d", title, len(groups))).FontSize(10).Bold().TextColor(p.Text4).SingleLine().Padding(2, 6, 2, 2).Margin(4, 0, 0, 0)
					for _, g := range groups {
						g := g
						active := a.chipPickerKind == kind && a.chipPickerGroup == g.ID
						sideButton(g.Label, g.Count, active, func() {
							selectKind(kind, g.ID)
						})
					}
				}
				section("厂商分类", chipVendorGroups, chipPickerKindVendor)
				section("内核分类", chipCoreGroups, chipPickerKindCore)
				section("系列分类", chipFamilyGroups, chipPickerKindFamily)
			})
		})
	})
}

func (a *App) chipPickerRow(c *ui.Context, p palette, b chipBrief, currentName string) {
	selected := strings.EqualFold(a.chipPickerChoice, b.Name)
	isCurrent := strings.EqualFold(currentName, b.Name)
	row := ui.ButtonBase(c).FillWidth().Height(49).Padding(7, 10).Radius(8).
		Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
	if selected {
		row = row.Border(1, p.Accent).Background(p.AccentSoft)
	} else if row.Hovered() {
		row = row.Background(p.Hover)
	}
	if row.Clicked() {
		a.chipPickerChoice = b.Name
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Text(c, b.Name).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
						if isCurrent {
							badge(c, p, "当前", p.Text2, p.Surface)
						}
						if b.Curated {
							badge(c, p, "精选", p.Accent, p.AccentSoft)
						}
					})
				})
				meta := chipVendorLabel(b.Vendor) + " · " + b.CoreGroup
				if b.FamilyLabel != "" {
					meta += " · " + b.FamilyLabel
				}
				ui.Text(c, meta).FontSize(10.2).TextColor(p.Text3).SingleLine().Tooltip(meta)
			})
			ui.Column(c).Shrink(0).Gap(1).AlignItems(ui.End).Children(func() {
				spec := fmt.Sprintf("%s · %d脚", formatChipMemory(b.FlashKB, b.RAMKB), b.PinCount)
				if b.ClockMHz > 0 {
					spec = fmt.Sprintf("%dMHz · %s", b.ClockMHz, spec)
				}
				ui.Text(c, spec).FontSize(10.2).TextColor(p.Text4).SingleLine()
				if selected {
					ui.Text(c, "✓ 已选中").FontSize(10).TextColor(p.Accent).SingleLine()
				}
			})
		})
	})
}

func (a *App) chipPickerDialog(c *ui.Context, p palette) {
	if !a.chipPickerOpen {
		return
	}
	ui.DialogBase(c, &a.chipPickerOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.50))
		modalCard(panel, p, 1020, 690)
		panel.Children(func() {
			totalAll := CatalogChipCount()
			curatedN, catalogN, vendorN := CatalogStats()
			_ = catalogN
			dialogHeader(c, p, "选择目标芯片",
				fmt.Sprintf("共 %d 款芯片（%d 款精选 + STM32CubeMX 6.17 全量目录，覆盖 %d 个厂商分类）。左侧直接按分类浏览，第一个分类「常用」未使用时展示精选，使用过的芯片会按上次使用时间排序并逐步替换精选；搜索框会自动搜索全库。", totalAll, curatedN, vendorN),
				a.closeChipPicker)

			ui.Row(c).FillWidth().Shrink(0).Padding(0, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				search := ui.TextInput(c, &a.chipPickerQuery).Grow(1).FontSize(12.5).Label("搜索芯片").
					Placeholder("输入型号或厂商，例如 ESP8266、STM32F103、STM32L4、兆易、乐鑫、沁恒、NXP…")
				search.OnChange(func() {
					a.chipPickerPage = 0
					a.chipPickerChoice = ""
				})
				if a.chipPickerQuery != "" {
					clear := ui.Button(c, "清空").Padding(4, 10).Radius(7).FontSize(11).Cursor(ui.CursorPointer).Tooltip("清空搜索关键词")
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
			items, total, pages, page := filterChipPicker(a.chipPickerQuery, filterKind, filterGroup, a.chipPickerPage, chipPickerPageSize)
			a.chipPickerPage = page

			ui.Row(c).Grow(1).FillWidth().Padding(4, 20, 4, 20).Gap(12).Children(func() {
				a.chipPickerSidebar(c, p)
				ui.Box(c).Width(1).FillHeight().Background(p.Border)
				ui.Column(c).Grow(1).FillHeight().Gap(6).Children(func() {
					summary := fmt.Sprintf("%s · 匹配 %d 款", chipPickerScopeName(filterKind, filterGroup), total)
					if query != "" {
						summary = fmt.Sprintf("全库搜索（跨分类） · 匹配 %d 款 · 关键词“%s”", total, query)
					}
					if total > 0 {
						first := page*chipPickerPageSize + 1
						last := first + len(items) - 1
						summary += fmt.Sprintf(" · 当前显示第 %d–%d 款", first, last)
					}
					ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, summary).FontSize(10.8).TextColor(p.Text3).Grow(1).SingleLine().Tooltip(summary)
						if a.chipPickerChoice != "" {
							ui.Text(c, "已选："+fitRunes(a.chipPickerChoice, 24)).FontSize(10.8).TextColor(p.Accent).SingleLine().Shrink(0)
						}
					})
					ui.Scroll(c).Grow(1).FillWidth().Children(func() {
						ui.Column(c).FillWidth().Gap(4).Padding(0, 0, 4, 0).Children(func() {
							if len(items) == 0 {
								ui.Column(c).FillWidth().Padding(34, 18).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Text(c, "没有找到匹配的芯片").FontSize(14).Bold().TextColor(p.Text2).SingleLine()
									ui.Text(c, "试试型号前缀（如 STM32F4、ESP32、GD32）、厂商中文名（兆易 / 乐鑫 / 沁恒 / 宏晶 / 雅特力）；搜索会自动覆盖全部 10,000+ 款芯片，不局限于当前左侧分类。").FontSize(11.2).TextColor(p.Text3).Wrap()
								})
								return
							}
							currentName := a.chipPickerCurrentName()
							for _, b := range items {
								a.chipPickerRow(c, p, b, currentName)
							}
						})
					})
				})
			})

			dialogFooterRow(c, p, func() {
				choice := strings.TrimSpace(a.chipPickerChoice)
				choiceText := "尚未选择芯片 · 点击列表中的一款芯片"
				if choice != "" {
					if chip := lookupChip(choice); chip != nil {
						choiceText = fmt.Sprintf("已选择：%s · %s · %s · %s", chip.Name, chip.Vendor, chip.Core, formatChipMemory(chip.FlashKB, chip.RAMKB))
					}
				}
				ui.Text(c, choiceText).FontSize(10.8).TextColor(p.Text2).Grow(1).SingleLine().Tooltip(choiceText)
				prev := ui.Button(c, "‹ 上一页").Padding(4, 9).Radius(7).FontSize(11).Cursor(ui.CursorPointer)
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
				ui.Text(c, pageLabel).FontSize(10.8).TextColor(p.Text3).Width(54).SingleLine()
				next := ui.Button(c, "下一页 ›").Padding(4, 9).Radius(7).FontSize(11).Cursor(ui.CursorPointer)
				if pages == 0 || page >= pages-1 {
					next = next.Disabled(true)
				}
				if next.Clicked() && page < pages-1 {
					a.chipPickerPage = page + 1
					a.chipPickerChoice = ""
				}
				cancel := ui.Button(c, "取消").Padding(5, 13).Radius(7).FontSize(11.8).Cursor(ui.CursorPointer)
				if cancel.Clicked() {
					a.closeChipPicker()
				}
				confirmLabel := "使用此芯片"
				if a.chipPickerTarget == "settings" {
					confirmLabel = "设为工程芯片"
				}
				confirm := ui.PrimaryButton(c, confirmLabel).Padding(5, 15).Radius(7).FontSize(11.8).Cursor(ui.CursorPointer)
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
