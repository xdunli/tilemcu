package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// searchDebounceDelay batches rapid keystrokes so a full-project scan only
	// runs once the user pauses, instead of on every character.
	searchDebounceDelay = 220 * time.Millisecond
	// searchPageSize bounds how many result rows are built per frame; more are
	// appended in batches as the user scrolls near the bottom.
	searchPageSize = 40
	// searchPreloadMargin starts loading the next batch before the list has
	// fully reached its end.
	searchPreloadMargin float32 = 360
)

func (a *App) searchOptions() SearchOptions {
	return SearchOptions{
		MatchCase:       a.searchMatchCase,
		IncludeRoutines: a.searchRoutines,
		IncludeBlocks:   a.searchBlocks,
		IncludeBusiness: a.searchBusiness,
		IncludeSources:  a.searchSources,
	}
}

func (a *App) refreshProjectSearch() {
	a.searchPending = false
	a.searchShown = 0
	a.searchScroll.Y = 0
	a.searchScroll.MaxY = 0
	if strings.TrimSpace(a.searchQuery) == "" {
		a.searchHits = nil
		a.searchTruncated = false
		return
	}
	a.searchHits, a.searchTruncated = SearchProject(a.proj, a.searchQuery, a.searchOptions())
	a.searchShown = min(searchPageSize, len(a.searchHits))
}

// scheduleSearchRefresh resets visible results immediately (so stale rows do
// not keep rendering while typing) and debounces the expensive project scan.
func (a *App) scheduleSearchRefresh() {
	a.searchGen++
	gen := a.searchGen
	a.searchPending = true
	a.searchHits = nil
	a.searchTruncated = false
	a.searchShown = 0
	if strings.TrimSpace(a.searchQuery) == "" {
		a.refreshProjectSearch()
		return
	}
	if a.win == nil {
		a.refreshProjectSearch()
		return
	}
	time.AfterFunc(searchDebounceDelay, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if gen != a.searchGen || !a.searchOpen {
				return
			}
			a.refreshProjectSearch()
			a.redraw()
		})
	})
}

// flushSearchRefresh runs the search immediately (Enter key) and cancels any
// debounce timer still pending.
func (a *App) flushSearchRefresh() {
	a.searchGen++
	a.refreshProjectSearch()
	a.redraw()
}

func (a *App) loadMoreSearchHits() {
	if a.searchShown < len(a.searchHits) {
		a.searchShown = min(a.searchShown+searchPageSize, len(a.searchHits))
	}
}

// searchShouldPreloadMore decides whether scrolling is close enough to the
// end of the result list to append the next batch.
func searchShouldPreloadMore(y, maxY float32) bool {
	return maxY > 0 && y+searchPreloadMargin >= maxY
}

func (a *App) openSearchDialog() {
	if a.dialogBusy {
		return
	}
	if a.sourceOpen && a.sourceDirty && !a.sourceReadOnly {
		a.saveSourceFile()
	}
	a.searchOpen = true
	a.searchGen++
	a.refreshProjectSearch()
}

func (a *App) syncOpenSourceBufferFromProject() {
	if !a.sourceOpen || a.sourceDirty || a.sourcePath == "" {
		return
	}
	if content, ok := a.proj.ExtraSources[a.sourcePath]; ok {
		a.sourceEdit = content
		return
	}
	if content, ok := a.proj.ImportedFiles[a.sourcePath]; ok {
		a.sourceEdit = content
	}
}

func (a *App) replaceAllSearchHits() {
	query := strings.TrimSpace(a.searchQuery)
	if query == "" {
		a.toast("请输入要查找的内容")
		return
	}
	a.refreshProjectSearch()
	if len(a.searchHits) == 0 {
		a.toast("没有可替换的匹配结果")
		return
	}
	if a.sourceOpen && a.sourceDirty && !a.sourceReadOnly {
		a.saveSourceFile()
	}
	a.pushUndoWithHistory("全局替换：" + query)
	res := ReplaceAllInProject(a.proj, query, a.searchReplace, a.searchOptions())
	if newID, ok := res.RoutineIDMap[a.curRoutineID]; ok && newID != "" {
		a.curRoutineID = newID
	}
	a.symDirty = true
	a.editSessionActive = false
	a.syncEditors()
	a.syncOpenSourceBufferFromProject()
	a.refreshProjectSearch()
	if res.Total == 0 {
		a.toast("没有发生替换")
		return
	}
	a.status = fmt.Sprintf("已替换 %d 处", res.Total)
}

func (a *App) replaceSingleSearchHit(hit SearchHit) {
	query := strings.TrimSpace(a.searchQuery)
	if query == "" {
		return
	}
	if a.sourceOpen && a.sourceDirty && !a.sourceReadOnly {
		a.saveSourceFile()
	}
	a.pushUndoWithHistory("替换匹配项：" + query)
	if !ReplaceSearchHit(a.proj, query, a.searchReplace, a.searchOptions(), hit) {
		a.status = "该匹配项已经不存在，请重新搜索"
		a.refreshProjectSearch()
		return
	}
	if hit.Kind == "routine" && hit.RoutineID != "" && a.proj.RoutineByID(hit.RoutineID) == nil && a.curRoutineID == hit.RoutineID {
		if main := a.proj.Main(); main != nil {
			a.curRoutineID = main.ID
		}
	}
	a.symDirty = true
	a.editSessionActive = false
	a.syncEditors()
	a.syncOpenSourceBufferFromProject()
	a.refreshProjectSearch()
	a.status = "已替换匹配项：" + query + " → " + a.searchReplace
}

func (a *App) jumpToSearchHit(hit SearchHit) {
	switch hit.Kind {
	case "routine", "block.label", "block.param":
		r := a.proj.RoutineByID(hit.RoutineID)
		if r == nil {
			a.toast("目标子程序不存在")
			return
		}
		a.curRoutineID = r.ID
		a.centerTab = 0
		a.searchOpen = false
		a.editSessionActive = false
		a.clearSelection()
		if b := r.BlockByID(hit.BlockID); b != nil {
			a.selectedBlockID = b.ID
			a.selectedBlockIDs = map[string]bool{b.ID: true}
			a.selectedEdgeID = ""
			a.selectedEdgeIDs = map[string]bool{}
			a.refreshBlockBuffers()
			a.pendingFit = false
			if a.canvasW > 0 && a.canvasH > 0 {
				cx, cy := blockCenter(b)
				a.panX = a.canvasW/2 - cx*a.zoom
				a.panY = a.canvasH/2 - cy*a.zoom
			}
			a.status = fmt.Sprintf("已定位到搜索命中：%s · %s", r.Name, BlockLabel(b, a.proj))
		} else {
			a.pendingFit = true
			a.syncEditors()
			a.status = "已定位到子程序：" + r.Name
		}
	case "business":
		a.centerTab = 2
		a.searchOpen = false
		a.editSessionActive = false
		a.syncEditors()
		a.status = fmt.Sprintf("已定位到业务代码第 %d 行", hit.Line)
	case "source.path":
		a.searchOpen = false
		a.openSourceFile(hit.File)
		a.status = "已打开源码 " + hit.File
	case "source":
		path := hit.File
		a.searchOpen = false
		_ = path
		a.openSourceFile(path)
		a.status = fmt.Sprintf("已打开源码 %s（命中第 %d 行）", path, hit.Line)
	}
	a.redraw()
}

func searchKindIcon(kind string) string {
	switch kind {
	case "routine":
		return "function-line"
	case "block.param":
		return "settings-3-line"
	case "business":
		return "file-code-line"
	case "source":
		return "file-list-line"
	case "source.path":
		return "file-line"
	default:
		return "layout-grid-line"
	}
}

func (a *App) searchDialog(c *ui.Context, p palette) {
	if !a.searchOpen {
		return
	}
	dialogBase(c, &a.searchOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			dialogHeader(c, p, "search-line", "工程搜索与替换", "", func() { a.searchOpen = false })
			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 10, 20).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					q := ui.TextInput(c, &a.searchQuery).Grow(1).FontSize(12.5).Label(T("查找内容"))
					q.OnChange(func() { a.scheduleSearchRefresh() })
					q.OnSubmit(func() { a.flushSearchRefresh() })
					mc := checkboxT(c, &a.searchMatchCase, "区分大小写")
					mc.OnChange(func() { a.scheduleSearchRefresh() })
				})
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					r := ui.TextInput(c, &a.searchReplace).Grow(1).FontSize(12.5).Label(T("替换为（留空删除）"))
					_ = r
					replaceAll := primaryIconButton(c, "arrow-left-right-line", "全部替换", "全部替换（可撤销）")
					if strings.TrimSpace(a.searchQuery) == "" || len(a.searchHits) == 0 {
						replaceAll = replaceAll.Disabled(true)
					}
					if replaceAll.Clicked() {
						a.replaceAllSearchHits()
					}
				})
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
					cb := checkboxT(c, &a.searchRoutines, "子程序")
					cb.OnChange(func() { a.scheduleSearchRefresh() })
					cb = checkboxT(c, &a.searchBlocks, "积木")
					cb.OnChange(func() { a.scheduleSearchRefresh() })
					cb = checkboxT(c, &a.searchBusiness, "业务代码")
					cb.OnChange(func() { a.scheduleSearchRefresh() })
					cb = checkboxT(c, &a.searchSources, "源码文件")
					cb.OnChange(func() { a.scheduleSearchRefresh() })
					ui.Box(c).Grow(1)
					summary := "输入关键词开始搜索"
					if strings.TrimSpace(a.searchQuery) != "" {
						if a.searchPending {
							summary = "正在搜索…"
						} else {
							summary = fmt.Sprintf("找到 %d 处匹配", len(a.searchHits))
							if a.searchTruncated {
								summary += "（仅保留前 500 条）"
							}
						}
					}
					textT(c, summary).FontSize(11).TextColor(p.Text3).SingleLine()
				})
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Scroll(c).TrackScroll(&a.searchScroll).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(10, 20, 14, 20).Gap(7).Children(func() {
					if strings.TrimSpace(a.searchQuery) == "" {
						return
					}
					if a.searchPending {
						ui.Column(c).FillWidth().Padding(18).Gap(4).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							textT(c, "正在搜索「"+a.searchQuery+"」…").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
						})
						return
					}
					if len(a.searchHits) == 0 {
						ui.Column(c).FillWidth().Padding(18).Gap(4).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							textT(c, "没有找到匹配内容：「"+a.searchQuery+"」").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
						})
						return
					}
					shown := a.searchShown
					if shown <= 0 || shown > len(a.searchHits) {
						shown = min(searchPageSize, len(a.searchHits))
					}
					if len(a.searchHits) > shown && searchShouldPreloadMore(a.searchScroll.Y, a.searchScroll.MaxY) {
						shown = min(shown+searchPageSize, len(a.searchHits))
					}
					a.searchShown = shown
					for _, hit := range a.searchHits[:shown] {
						h := hit
						title := h.RoutineName
						switch h.Kind {
						case "routine":
							title = "子程序 · " + h.RoutineName
						case "block.label":
							title = fmt.Sprintf("%s · %s", h.RoutineName, h.BlockLabel)
						case "block.param":
							title = fmt.Sprintf("%s · %s · %s", h.RoutineName, h.BlockLabel, h.ParamKey)
						case "business":
							title = fmt.Sprintf("业务代码 · 第 %d 行", h.Line)
						case "source":
							title = fmt.Sprintf("%s:%d", h.File, h.Line)
						case "source.path":
							title = h.File
						}
						row := ui.Column(c).FillWidth().Padding(8, 10).Gap(4).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, remixIcon(searchKindIcon(h.Kind))).FontSize(14).TextColor(p.Accent).Shrink(0)
								badge(c, p, h.KindLabel(), p.Accent, p.AccentSoft)
								literalHighlightElement(c, p, title, a.searchQuery, a.searchMatchCase, 11.5, p.Text, false).Bold().SingleLine().Grow(1).Tooltip(title)
								jump := iconButtonSmall(c, "map-pin-line", "定位", "跳转到这个匹配位置")
								if jump.Clicked() {
									a.jumpToSearchHit(h)
								}
								if strings.TrimSpace(a.searchQuery) != "" && h.Kind != "source.path" {
									rep := iconButtonSmall(c, "arrow-left-right-line", "替换此项", "只替换这一条匹配")
									if rep.Clicked() {
										a.replaceSingleSearchHit(h)
									}
								}
							})
							literalHighlightElement(c, p, h.Preview, a.searchQuery, a.searchMatchCase, 11, p.Text2, true).Wrap().Selectable()
							if h.Kind == "block.param" || h.Kind == "block.label" {
								textT(c, fmt.Sprintf("来源：%s / %s", h.RoutineName, h.BlockLabel)).FontSize(9.8).TextColor(p.Text4).SingleLine()
							}
						})
						row.ContextMenu(func(m *ui.Menu) {
							if menuItem(m, "map-pin-line", "定位到匹配位置").Chosen() {
								a.jumpToSearchHit(h)
							}
							if menuItem(m, "arrow-left-right-line", "替换这一项").Disabled(h.Kind == "source.path").Chosen() {
								a.replaceSingleSearchHit(h)
							}
							if menuItem(m, "file-copy-line", "复制匹配行").Chosen() {
								a.copyTextValue("匹配内容", h.Preview)
							}
						})
					}
					if len(a.searchHits) > shown {
						ui.Row(c).FillWidth().Padding(6, 4).Gap(10).AlignItems(ui.Center).Children(func() {
							textT(c, fmt.Sprintf("已显示 %d / %d 条", shown, len(a.searchHits))).FontSize(10.8).TextColor(p.Text3).Grow(1).SingleLine()
							more := iconButton(c, "arrow-down-s-line", "加载更多", "立即加载下一批搜索结果")
							if more.Clicked() {
								a.loadMoreSearchHits()
							}
						})
					} else if len(a.searchHits) > searchPageSize {
						textT(c, fmt.Sprintf("共 %d 条匹配", len(a.searchHits))).FontSize(10.5).TextColor(p.Text3).SingleLine()
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭")
				if closeBtn.Clicked() {
					a.searchOpen = false
				}
			})
		})
	})
}
