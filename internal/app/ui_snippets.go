package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func uiScrollZero() ui.ScrollState { return ui.ScrollState{} }

// snippetMenu adds an "插入代码片段" submenu to the canvas right-click menu.
func (a *App) snippetMenu(m *ui.Menu) {
	if len(a.snippets) == 0 {
		return
	}
	m.Submenu("插入代码片段", func(sm *ui.Menu) {
		sm.MaxWidth(420)
		limit := min(12, len(a.snippets))
		for _, s := range a.snippets[:limit] {
			s := s
			label := fitRunes(s.Name, 34)
			if len(s.Edges) > 0 {
				label += fmt.Sprintf("  (%d 块 · %d 线)", len(s.Blocks), len(s.Edges))
			} else {
				label += fmt.Sprintf("  (%d 块)", len(s.Blocks))
			}
			if menuItem(sm, "stack-line", label).Chosen() {
				if a.insertSnippet(s.ID, false, 0, 0) {
					a.toast("已插入代码片段：" + s.Name)
				}
			}
		}
		if len(a.snippets) > limit {
			sm.Separator()
			uiText := fmt.Sprintf("还有 %d 个片段，打开代码片段库查看…", len(a.snippets)-limit)
			if menuItem(sm, "stack-line", uiText).Chosen() {
				a.openSnippetLibrary()
			}
		}
	})
}

func (a *App) snippetSelectionSummary() (blocks, edges int, preview string) {
	r := a.proj.RoutineByID(a.snippetSaveRoutineID)
	if r == nil {
		return 0, 0, ""
	}
	chosen := map[string]bool{}
	for _, id := range a.snippetSaveIDs {
		chosen[id] = true
	}
	names := []string{}
	seenName := map[string]bool{}
	for _, b := range r.Blocks {
		if b == nil || !chosen[b.ID] {
			continue
		}
		blocks++
		name := snippetBlockName(b)
		if name != "" && !seenName[name] {
			seenName[name] = true
			names = append(names, name)
		}
	}
	for _, e := range r.Edges {
		if chosen[e.From] && chosen[e.To] {
			edges++
		}
	}
	preview = strings.Join(names, " · ")
	if len(names) > 4 {
		preview = strings.Join(names[:4], " · ") + fmt.Sprintf(" 等 %d 块", blocks)
	}
	if len([]rune(preview)) > 82 {
		preview = string([]rune(preview)[:81]) + "…"
	}
	return blocks, edges, preview
}

// snippetSaveDialog asks for a name/description before persisting the current
// canvas selection as a reusable block snippet.
func (a *App) snippetSaveDialog(c *ui.Context, p palette) {
	if !a.snippetSaveOpen {
		return
	}
	dialogBase(c, &a.snippetSaveOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, 560, 466)
		panel.Children(func() {
			dialogHeader(c, p, "stack-line", "保存为代码片段", "保存所选积木及内部连线，之后可在任意工程、任意子程序中快速插入。", a.cancelSnippetSaveDialog)
			ui.Column(c).Grow(1).FillWidth().Padding(6, 20, 8, 20).Gap(7).Children(func() {
				blocks, edges, preview := a.snippetSelectionSummary()
				ui.Column(c).FillWidth().Padding(10, 12).Gap(5).Radius(9).Background(p.Surface2).Border(1, p.Border).Children(func() {
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("stack-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
						textT(c, fmt.Sprintf("%d 个代码块 · %d 条内部连线", blocks, edges)).FontSize(11.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
						badge(c, p, a.proj.Chip, p.Accent, p.AccentSoft)
					})
					if preview != "" {
						textT(c, preview).FontSize(10.8).TextColor(p.Text3).SingleLine().Tooltip(preview)
					}
				})
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					textT(c, "片段名称").FontSize(10.8).TextColor(p.Text3).SingleLine()
					nameInput := ui.TextInput(c, &a.snippetSaveName).FillWidth().FontSize(13).Label(T("片段名称")).Placeholder(T("例如：OLED 初始化与显示"))
					nameInput.OnChange(func() { a.snippetSaveError = "" })
					nameInput.OnSubmit(func() { a.confirmSaveSnippet() })
				})
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					textT(c, "说明（可选）").FontSize(10.8).TextColor(p.Text3).SingleLine()
					descInput := ui.TextInput(c, &a.snippetSaveDesc).FillWidth().FontSize(12.5).Label(T("说明（可选）")).Placeholder(T("这个组合的用途或注意事项"))
					descInput.OnChange(func() { a.snippetSaveError = "" })
					descInput.OnSubmit(func() { a.confirmSaveSnippet() })
				})
				if a.snippetSaveError != "" {
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
						textT(c, a.snippetSaveError).FontSize(11).TextColor(p.Danger).Wrap().Grow(1)
					})
				}
			})
			dialogFooterRow(c, p, func() {
				textT(c, "保存后可搜索、插入并跨工程复用").FontSize(10.5).TextColor(p.Text3).Grow(1).SingleLine()
				cancel := iconButton(c, "close-line", "取消", "放弃保存")
				if cancel.Clicked() {
					a.cancelSnippetSaveDialog()
				}
				ok := primaryIconButton(c, "check-line", "保存片段", "将所选代码块保存为可复用片段")
				if ok.Clicked() {
					a.confirmSaveSnippet()
				}
			})
		})
	})
}

// snippetLibraryDialog lists saved snippets with search, insert and delete.
func (a *App) snippetLibraryDialog(c *ui.Context, p palette) {
	if !a.snippetOpen {
		return
	}
	dialogBase(c, &a.snippetOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			dialogHeader(c, p, "stack-line", "代码片段库", "把常用积木组合保存一次，在任意工程、任意子程序里随时插入。", func() { a.snippetOpen = false })
			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 10, 20).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					q := ui.TextInput(c, &a.snippetQuery).Grow(1).FontSize(12.5).Label(T("搜索代码片段")).Placeholder(T("搜索名称、说明或包含的积木"))
					q.OnChange(func() { a.snippetDeleteID = "" })
					saveSel := primaryIconButton(c, "stack-line", "保存当前所选", "把当前画布选中的积木保存为新片段")
					if len(a.selectedBlockIDsInOrder()) == 0 {
						saveSel = saveSel.Disabled(true)
					}
					if saveSel.Clicked() {
						a.openSnippetSaveDialog()
					}
				})
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Scroll(c).TrackScroll(&a.snippetScroll).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(10, 20, 14, 20).Gap(8).Children(func() {
					if len(a.snippets) == 0 {
						ui.Column(c).FillWidth().Padding(22).Gap(7).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Icon(c, remixIcon("stack-line")).FontSize(26).TextColor(p.Text3)
							textT(c, "还没有代码片段").FontSize(13).Bold().TextColor(p.Text).SingleLine()
							textT(c, "在画布中选中若干积木（可框选），右键选择「保存为代码片段…」，或点击右上角「保存当前所选」。").FontSize(11.5).TextColor(p.Text3).Wrap()
						})
						return
					}
					filtered := a.filteredSnippets(a.snippetQuery)
					if len(filtered) == 0 {
						ui.Column(c).FillWidth().Padding(22).Gap(5).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							textT(c, "没有匹配「"+a.snippetQuery+"」的代码片段").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
							textT(c, "换一个关键词，或清空搜索查看全部片段。").FontSize(11.2).TextColor(p.Text3).Wrap()
						})
						return
					}
					for _, s := range filtered {
						s := s
						row := ui.Column(c).FillWidth().Padding(10, 12).Gap(6).Radius(10).Background(p.Surface2).Border(1, p.Border)
						if a.snippetDeleteID == s.ID {
							row = row.Border(1, p.Danger)
						}
						row = row.Children(func() {
							ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Width(32).Height(32).Radius(8).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
									ui.Icon(c, remixIcon("stack-line")).FontSize(16).TextColor(p.Accent)
								})
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
										searchHighlightElement(c, p, fitRunes(s.Name, 36), a.snippetQuery, 12.6, p.Text, true).SingleLine().Tooltip(s.Name)
										badge(c, p, fmt.Sprintf("%d 块", len(s.Blocks)), p.Accent, p.AccentSoft)
										if len(s.Edges) > 0 {
											badge(c, p, fmt.Sprintf("%d 连线", len(s.Edges)), p.Text2, p.Surface)
										}
										if s.Chip != "" {
											textT(c, s.Chip).FontSize(9.8).TextColor(p.Text3).SingleLine()
										}
									})
									if strings.TrimSpace(s.Description) != "" {
										searchHighlightElement(c, p, s.Description, a.snippetQuery, 10.9, p.Text2, false).SingleLine().Tooltip(s.Description)
									}
									searchHighlightElement(c, p, snippetBlockSummary(s, 5), a.snippetQuery, 10.2, p.Text3, false).SingleLine()
								})
								insert := primaryIconButton(c, "add-line", "插入", "插入到当前画布中心位置")
								if insert.Clicked() {
									if a.insertSnippet(s.ID, false, 0, 0) {
										a.toast("已插入代码片段：" + s.Name)
									}
								}
								delLabel, delTip := "删除", "删除这个代码片段"
								if a.snippetDeleteID == s.ID {
									delLabel, delTip = "确认删除", "再次点击确认删除（不可恢复）"
								}
								del := iconButtonSmall(c, "delete-bin-line", delLabel, delTip)
								if del.Clicked() {
									if a.snippetDeleteID == s.ID {
										a.deleteBlockSnippet(s.ID)
									} else {
										a.snippetDeleteID = s.ID
										a.redraw()
									}
								}
							})
							if a.snippetDeleteID == s.ID {
								textT(c, "再次点击「确认删除」即可移除该片段，此操作不可撤销。").FontSize(10.2).TextColor(p.Danger).Wrap()
							}
						})
						row.ContextMenu(func(m *ui.Menu) {
							if menuItem(m, "add-line", "插入到当前画布").Chosen() {
								if a.insertSnippet(s.ID, false, 0, 0) {
									a.toast("已插入代码片段：" + s.Name)
								}
							}
							if menuItem(m, "file-copy-line", "复制片段摘要").Chosen() {
								a.copyTextValue("代码片段摘要", s.Name+"\n"+snippetBlockSummary(s, 8))
							}
							m.Separator()
							if menuItem(m, "delete-bin-line", "删除这个代码片段").Danger().Chosen() {
								a.deleteBlockSnippet(s.ID)
							}
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				text := fmt.Sprintf("共 %d 个代码片段", len(a.snippets))
				if strings.TrimSpace(a.snippetQuery) != "" {
					text = fmt.Sprintf("匹配 %d / %d 个代码片段", len(a.filteredSnippets(a.snippetQuery)), len(a.snippets))
				}
				textT(c, text).FontSize(10.8).TextColor(p.Text3).Grow(1).SingleLine()
				closeBtn := iconButton(c, "close-line", "关闭", "关闭代码片段库")
				if closeBtn.Clicked() {
					a.snippetOpen = false
				}
			})
		})
	})
}

// snippetPaletteItem is the one-click insert row shown under "我的代码片段"
// when searching the block palette.
func (a *App) snippetPaletteItem(c *ui.Context, p palette, s BlockSnippet, highlightQuery string) {
	sid := s.ID
	sub := snippetBlockSummary(s, 3)
	if strings.TrimSpace(s.Description) != "" {
		sub = s.Description + " · " + sub
	}
	item := ui.ButtonBase(c).FillWidth().Height(44).Shrink(0).Padding(6, 8).Gap(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Tooltip("我的代码片段\n点击插入到当前画布")
	item = hoverBg(item, p.Hover, 8)
	if item.Clicked() {
		if a.insertSnippet(sid, false, 0, 0) {
			a.toast("已插入代码片段：" + s.Name)
		}
	}
	item.Children(func() {
		ui.Box(c).Width(30).Height(30).Radius(8).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon("stack-line")).FontSize(15).TextColor(p.Accent)
		})
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			searchHighlightElement(c, p, "片段 · "+fitRunes(s.Name, 26), highlightQuery, 12.5, p.Text, true).SingleLine()
			searchHighlightElement(c, p, fitRunes(sub, 38), highlightQuery, 10.2, p.Text3, false).SingleLine()
		})
		ui.Icon(c, remixIcon("add-line")).FontSize(14).TextColor(p.Text4).Shrink(0)
	})
	item = pressState(item, item.Pressed(), 0.025)
	_ = item
	item.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "add-line", "插入到当前画布").Chosen() {
			if a.insertSnippet(sid, false, 0, 0) {
				a.toast("已插入代码片段：" + s.Name)
			}
		}
		if menuItem(m, "file-copy-line", "复制片段摘要").Chosen() {
			a.copyTextValue("代码片段摘要", s.Name+"\n"+snippetBlockSummary(s, 8))
		}
		if menuItem(m, "stack-line", "打开代码片段库…").Chosen() {
			a.openSnippetLibrary()
		}
	})
}
