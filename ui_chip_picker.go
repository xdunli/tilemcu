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
		sideButton := func(iconName, label string, count int, active bool, onClick func()) {
			item := ui.ButtonBase(c).FillWidth().Height(31).Padding(3, 8).Radius(7).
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
					ui.Icon(c, remixIcon(iconName)).FontSize(13.5).TextColor(tc).Shrink(0)
					ui.Text(c, fitRunes(label, 17)).FontSize(11.2).TextColor(tc).Grow(1).SingleLine().Tooltip(label)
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
		sideButton("history-line", "常用", commonCount, a.chipPickerKind == chipPickerKindCommon, func() {
			selectKind(chipPickerKindCommon, "")
		})
		sideButton("stack-line", "全部芯片", CatalogChipCount(), a.chipPickerKind == chipPickerKindAll, func() {
			selectKind(chipPickerKindAll, "")
		})
		sideButton("sparkling-line", "精选芯片", len(chipDB), a.chipPickerKind == chipPickerKindCurated, func() {
			selectKind(chipPickerKindCurated, "")
		})
		ui.Box(c).Width(1).FillWidth().Height(1).Background(p.Border)
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(3).Padding(0, 0, 4, 0).Children(func() {
				section := func(iconName, title string, groups []ChipPickerGroup, kind, itemIcon string) {
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Padding(2, 6, 2, 2).Margin(4, 0, 0, 0).Children(func() {
						ui.Icon(c, remixIcon(iconName)).FontSize(12.5).TextColor(p.Text4).Shrink(0)
						ui.Text(c, fmt.Sprintf("%s · %d", title, len(groups))).FontSize(10).Bold().TextColor(p.Text4).SingleLine()
					})
					for _, g := range groups {
						g := g
						active := a.chipPickerKind == kind && a.chipPickerGroup == g.ID
						sideButton(itemIcon, g.Label, g.Count, active, func() {
							selectKind(kind, g.ID)
						})
					}
				}
				section("folder-3-line", "厂商分类", chipVendorGroups, chipPickerKindVendor, "folder-3-line")
				section("cpu-line", "内核分类", chipCoreGroups, chipPickerKindCore, "cpu-line")
				section("node-tree", "系列分类", chipFamilyGroups, chipPickerKindFamily, "node-tree")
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
			ui.Box(c).Width(30).Height(30).Radius(8).Background(alphaColor(p.Accent, 0.12)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("cpu-line")).FontSize(16).TextColor(p.Accent)
			})
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Text(c, b.Name).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
						if isCurrent {
							iconBadge(c, "check-line", "当前", p.Text2, p.Surface)
						}
						if b.Curated {
							iconBadge(c, "sparkling-line", "精选", p.Accent, p.AccentSoft)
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
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("check-line")).FontSize(11).TextColor(p.Accent).Shrink(0)
						ui.Text(c, "已选中").FontSize(10).TextColor(p.Accent).SingleLine()
					})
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
			dialogHeader(c, p, "cpu-line", "选择目标芯片",
				fmt.Sprintf("共 %d 款芯片（%d 款精选 + STM32CubeMX 6.17 全量目录，覆盖 %d 个厂商分类）。左侧直接按分类浏览，第一个分类「常用」未使用时展示精选，使用过的芯片会按上次使用时间排序并逐步替换精选；搜索框会自动搜索全库。", totalAll, curatedN, vendorN),
				a.closeChipPicker)

			ui.Row(c).FillWidth().Shrink(0).Padding(0, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("search-line")).FontSize(16).TextColor(p.Text3).Shrink(0)
				search := ui.TextInput(c, &a.chipPickerQuery).Grow(1).FontSize(12.5).Label("搜索芯片").
					Placeholder("输入型号或厂商，例如 ESP8266、STM32F103、STM32L4、兆易、乐鑫、沁恒、NXP…")
				search.OnChange(func() {
					a.chipPickerPage = 0
					a.chipPickerChoice = ""
				})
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
						ui.Text(c, summary).FontSize(10.8).TextColor(p.Text3).Grow(1).SingleLine().Tooltip(summary)
						if a.chipPickerChoice != "" {
							ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
								ui.Icon(c, remixIcon("check-line")).FontSize(12).TextColor(p.Accent).Shrink(0)
								ui.Text(c, "已选："+fitRunes(a.chipPickerChoice, 24)).FontSize(10.8).TextColor(p.Accent).SingleLine()
							})
						}
					})
					ui.Scroll(c).Grow(1).FillWidth().Children(func() {
						ui.Column(c).FillWidth().Gap(4).Padding(0, 0, 4, 0).Children(func() {
							if len(items) == 0 {
								ui.Column(c).FillWidth().Padding(34, 18).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, remixIcon("search-line")).FontSize(34).TextColor(alphaColor(p.Text3, 0.75)).Shrink(0)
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
				ui.Text(c, pageLabel).FontSize(10.8).TextColor(p.Text3).Width(54).SingleLine()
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
