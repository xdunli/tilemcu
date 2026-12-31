package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) searchOptions() SearchOptions {
	return SearchOptions{
		MatchCase:       a.searchMatchCase,
		IncludeBlocks:   a.searchBlocks,
		IncludeBusiness: a.searchBusiness,
		IncludeSources:  a.searchSources,
	}
}

func (a *App) refreshProjectSearch() {
	if strings.TrimSpace(a.searchQuery) == "" {
		a.searchHits = nil
		a.searchTruncated = false
		return
	}
	a.searchHits, a.searchTruncated = SearchProject(a.proj, a.searchQuery, a.searchOptions())
}

func (a *App) openSearchDialog() {
	if a.dialogBusy {
		return
	}
	if a.sourceOpen && a.sourceDirty && !a.sourceReadOnly {
		a.saveSourceFile()
	}
	a.searchOpen = true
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
	a.symDirty = true
	a.editSessionActive = false
	a.syncEditors()
	a.syncOpenSourceBufferFromProject()
	a.refreshProjectSearch()
	if res.Total == 0 {
		a.toast("没有发生替换")
		return
	}
	a.status = fmt.Sprintf("已替换 %d 处（积木 %d、业务代码 %d、源码 %d）", res.Total, res.Blocks, res.Code, res.Source)
	a.toast(fmt.Sprintf("已全部替换 %d 处", res.Total))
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
	default:
		return "layout-grid-line"
	}
}

func (a *App) searchDialog(c *ui.Context, p palette) {
	if !a.searchOpen {
		return
	}
	ui.DialogBase(c, &a.searchOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 900, 680)
		panel.Children(func() {
			dialogHeader(c, p, "search-line", "工程搜索与替换",
				"搜索范围覆盖全部子程序名、积木标题、积木参数、业务代码和工程源码文件（Ctrl+F 打开，Ctrl+H 可直接聚焦替换）。",
				func() { a.searchOpen = false })
			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 10, 20).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					q := ui.TextInput(c, &a.searchQuery).Grow(1).FontSize(12.5).Label("查找内容")
					q.OnChange(func() { a.refreshProjectSearch() })
					mc := ui.Checkbox(c, &a.searchMatchCase, "区分大小写")
					mc.OnChange(func() { a.refreshProjectSearch() })
				})
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					r := ui.TextInput(c, &a.searchReplace).Grow(1).FontSize(12.5).Label("替换为（留空即删除匹配文本）")
					_ = r
					replaceAll := primaryIconButton(c, "arrow-left-right-line", "全部替换", "把当前范围内所有匹配文本替换为右侧内容（可撤销）")
					if strings.TrimSpace(a.searchQuery) == "" || len(a.searchHits) == 0 {
						replaceAll = replaceAll.Disabled(true)
					}
					if replaceAll.Clicked() {
						a.replaceAllSearchHits()
					}
				})
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
					cb := ui.Checkbox(c, &a.searchBlocks, "积木")
					cb.OnChange(func() { a.refreshProjectSearch() })
					cb = ui.Checkbox(c, &a.searchBusiness, "业务代码")
					cb.OnChange(func() { a.refreshProjectSearch() })
					cb = ui.Checkbox(c, &a.searchSources, "源码文件")
					cb.OnChange(func() { a.refreshProjectSearch() })
					ui.Box(c).Grow(1)
					summary := "输入关键词开始搜索"
					if strings.TrimSpace(a.searchQuery) != "" {
						summary = fmt.Sprintf("找到 %d 处匹配", len(a.searchHits))
						if a.searchTruncated {
							summary += "（结果超过 500 条，仅显示前 500 条）"
						}
					}
					ui.Text(c, summary).FontSize(11).TextColor(p.Text3).SingleLine()
				})
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(10, 20, 14, 20).Gap(7).Children(func() {
					if strings.TrimSpace(a.searchQuery) == "" {
						ui.Column(c).FillWidth().Padding(18).Gap(5).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Text(c, "在工程中查找任何内容").FontSize(13).Bold().TextColor(p.Text).SingleLine()
							ui.Text(c, "例如：搜索某个引脚 PA5、延时参数 500、OLED 文本、函数名、宏名或某个型号字符串。点击结果可直接跳到对应积木或源码位置；替换可单条执行，也可一键全部替换。").FontSize(11.2).TextColor(p.Text3).Wrap()
						})
						return
					}
					if len(a.searchHits) == 0 {
						ui.Column(c).FillWidth().Padding(18).Gap(4).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Text(c, "没有找到匹配内容：「"+a.searchQuery+"」").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
							ui.Text(c, "可以检查大小写选项，或打开更多搜索范围（积木 / 业务代码 / 源码文件）。").FontSize(11).TextColor(p.Text3).Wrap()
						})
						return
					}
					for _, hit := range a.searchHits {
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
						}
						row := ui.Column(c).FillWidth().Padding(8, 10).Gap(4).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, remixIcon(searchKindIcon(h.Kind))).FontSize(14).TextColor(p.Accent).Shrink(0)
								badge(c, p, h.KindLabel(), p.Accent, p.AccentSoft)
								ui.Text(c, title).FontSize(11.5).Bold().TextColor(p.Text).SingleLine().Grow(1).Tooltip(title)
								jump := iconButtonSmall(c, "map-pin-line", "定位", "跳转到这个匹配位置")
								if jump.Clicked() {
									a.jumpToSearchHit(h)
								}
								if strings.TrimSpace(a.searchQuery) != "" {
									rep := iconButtonSmall(c, "arrow-left-right-line", "替换此项", "只替换这一条匹配")
									if rep.Clicked() {
										a.replaceSingleSearchHit(h)
									}
								}
							})
							ui.Text(c, h.Preview).Font(monoFont).FontSize(11).TextColor(p.Text2).Wrap().Selectable()
							if h.Kind == "block.param" || h.Kind == "block.label" {
								ui.Text(c, fmt.Sprintf("来源：%s / %s", h.RoutineName, h.BlockLabel)).FontSize(9.8).TextColor(p.Text4).SingleLine()
							}
						})
						row.ContextMenu(func(m *ui.Menu) {
							if menuItem(m, "map-pin-line", "定位到匹配位置").Chosen() {
								a.jumpToSearchHit(h)
							}
							if menuItem(m, "arrow-left-right-line", "替换这一项").Chosen() {
								a.replaceSingleSearchHit(h)
							}
							if menuItem(m, "file-copy-line", "复制匹配行").Chosen() {
								a.copyTextValue("匹配内容", h.Preview)
							}
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "替换操作会记录撤销点，可随时 Ctrl+Z 回退；不会改动磁盘上的原文直到保存 / 导出。").FontSize(10.4).TextColor(p.Text3).SingleLine().Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭搜索窗口")
				if closeBtn.Clicked() {
					a.searchOpen = false
				}
			})
		})
	})
}
