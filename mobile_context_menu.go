package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// mobileContextDialog is the touch-friendly action sheet opened by holding a
// finger still on the canvas. mygo's LongPressed API is used instead of the
// desktop right-click menu so phones get large tap targets that fit the screen
// width, and block deletion is always one tap away.
func (a *App) mobileContextDialog(c *ui.Context, p palette) {
	if !a.mobileContextOpen {
		return
	}
	selCount := len(a.selectedBlockSet())
	edgeCount := len(a.selectedEdgeSet())
	hint := "当前没有选中代码块"
	if selCount == 1 {
		label := "代码块"
		if r := a.currentRoutine(); r != nil {
			if ids := a.selectedBlockIDsInOrder(); len(ids) > 0 {
				if b := r.BlockByID(ids[0]); b != nil {
					label = BlockLabel(b, a.proj)
				}
			}
		}
		hint = "已选代码块：" + label
	} else if selCount > 1 {
		hint = fmt.Sprintf("已选 %d 个代码块", selCount)
	}
	if edgeCount > 0 {
		if selCount > 0 {
			hint += fmt.Sprintf("，另有 %d 条连线", edgeCount)
		} else {
			hint = fmt.Sprintf("已选 %d 条连线（代码块保留）", edgeCount)
		}
	}

	// Count actions first so the sheet height hugs its content.
	actionCount := 1 // 取消
	actionCount++    // 代码片段库
	if selCount > 0 {
		actionCount += 6 // 编辑属性 / 旋转 / 禁用启用 / 复制 / 保存片段 / 删除
		if selCount == 1 {
			actionCount++ // 重命名
		}
	}
	if edgeCount > 0 {
		actionCount++
	}
	if selCount == 0 && edgeCount == 0 {
		actionCount++ // 全选
	}

	ui.DialogBase(c, &a.mobileContextOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.5))
		modalCard(c, panel, p, 344, 118+float32(actionCount)*54)
		panel.Children(func() {
			dialogHeader(c, p, "more-2-line", "长按操作", hint, func() {
				a.mobileContextOpen = false
			})
			ui.Column(c).FillWidth().Grow(1).Padding(8, 16, 14, 16).Gap(8).Children(func() {
				action := func(icon, label string, danger bool, fn func()) {
					b := buttonT(c, "").FillWidth().Height(46).Shrink(0).Padding(6, 12).Radius(10).Gap(10).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("长按操作：" + label)
					textColor := p.Text
					iconColor := p.Accent
					if danger {
						b = b.Background(p.DangerSoft).Border(1, p.Danger)
						textColor = p.Danger
						iconColor = p.Danger
					} else {
						b = b.Background(p.Surface2).Border(1, p.Border)
					}
					b.Children(func() {
						iconElem(c, icon, 17).TextColor(iconColor)
						textT(c, label).FontSize(13.5).TextColor(textColor).SingleLine()
					})
					if b.Clicked() {
						a.mobileContextOpen = false
						if fn != nil {
							fn()
						}
					}
				}

				if selCount > 0 {
					action("settings-3-line", "编辑所选代码块属性", false, func() {
						a.mobilePane = "props"
						a.status = "已切换到属性页"
					})
					action("clockwise-line", "旋转所选 90°", false, func() {
						a.rotateSelectedBlocks()
					})
					if a.selectionAllBlocksDisabled() {
						action("play-circle-line", "启用所选积木", false, func() {
							a.toggleSelectedBlocksDisabled()
						})
					} else {
						action("close-circle-line", "禁用所选积木（跳过生成）", false, func() {
							a.toggleSelectedBlocksDisabled()
						})
					}
					if selCount == 1 {
						action("edit-line", "重命名显示名称…", false, func() {
							ids := a.selectedBlockIDsInOrder()
							if len(ids) > 0 {
								if r := a.currentRoutine(); r != nil {
									if b := r.BlockByID(ids[0]); b != nil {
										a.openRenameDialog("block", b.ID, b.Label)
									}
								}
							}
						})
					}
					dupLabel := "复制所选代码块（副本）"
					delLabel := "删除所选代码块"
					if selCount > 1 {
						dupLabel = fmt.Sprintf("复制所选 %d 个代码块（副本）", selCount)
						delLabel = fmt.Sprintf("删除所选 %d 个代码块", selCount)
					}
					action("file-copy-line", dupLabel, false, func() {
						a.duplicateSelectedBlock()
					})
					action("stack-line", "保存为代码片段…", false, func() {
						a.openSnippetSaveDialog()
					})
					action("delete-bin-line", delLabel, true, func() {
						a.deleteSelectedBlock()
					})
				}
				if edgeCount > 0 {
					label := "删除所选连线（保留代码块）"
					if edgeCount > 1 {
						label = fmt.Sprintf("删除所选 %d 条连线（保留代码块）", edgeCount)
					}
					action("link-unlink", label, true, func() {
						a.deleteSelectedEdges()
					})
				}
				if selCount == 0 && edgeCount == 0 {
					action("checkbox-multiple-line", "全选当前画布代码块", false, func() {
						a.selectAllCanvasBlocks()
					})
				}
				action("stack-line", "打开代码片段库…", false, func() {
					a.openSnippetLibrary()
				})
				action("close-line", "取消", false, nil)
			})
		})
	})
}
