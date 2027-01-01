package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

const (
	sidebarDividerWidth      float32 = 18
	leftSidebarDefaultWidth  float32 = 284
	simpleLeftSidebarWidth   float32 = 236
	rightSidebarDefaultWidth float32 = 336
	leftSidebarMinWidth      float32 = 180
	leftSidebarMaxWidth      float32 = 480
	rightSidebarMinWidth     float32 = 220
	rightSidebarMaxWidth     float32 = 560
)

func clampSidebarWidth(v, minW, maxW float32) float32 {
	if v < minW {
		return minW
	}
	if v > maxW {
		return maxW
	}
	return v
}

func (a *App) effectiveLeftSidebarWidth() float32 {
	if a.leftSidebarWidth <= 0 {
		if a.isSimpleMode() {
			return simpleLeftSidebarWidth
		}
		return leftSidebarDefaultWidth
	}
	// Fresh simple-mode workspaces use a narrower palette so the canvas gets
	// the space; an explicit resize is preserved as-is.
	if a.isSimpleMode() && a.leftSidebarWidth == leftSidebarDefaultWidth {
		return simpleLeftSidebarWidth
	}
	return clampSidebarWidth(a.leftSidebarWidth, leftSidebarMinWidth, leftSidebarMaxWidth)
}

func (a *App) effectiveRightSidebarWidth() float32 {
	if a.rightSidebarWidth <= 0 {
		return rightSidebarDefaultWidth
	}
	return clampSidebarWidth(a.rightSidebarWidth, rightSidebarMinWidth, rightSidebarMaxWidth)
}

// sidebarDivider renders the draggable boundary between a sidebar and the
// center workspace. The collapse/expand pill is drawn at the vertical center
// of the boundary; dragging anywhere on the strip resizes the sidebar, while a
// click without movement toggles collapsed state.
func (a *App) sidebarDivider(c *ui.Context, p palette, left bool) {
	collapsed := a.leftSidebarCollapsed
	sideName := "左侧栏"
	if !left {
		collapsed = a.rightSidebarCollapsed
		sideName = "右侧栏"
	}
	action := "收起"
	if collapsed {
		action = "展开"
	}
	label := action + sideName
	tip := fmt.Sprintf("拖拽调整%s宽度；点击%s%s", sideName, action, sideName)

	div := ui.Box(c).Width(sidebarDividerWidth).FillHeight().Shrink(0).
		Background(p.Bg).Cursor(ui.CursorResizeEW).Label(label).Tooltip(tip)

	side := 1
	if !left {
		side = 2
	}
	dragged := a.sidebarDragSide == side
	if dx, _, held := div.Dragged(); held && dx != 0 {
		a.sidebarDragSide = side
		dragged = true
		if left && !a.leftSidebarCollapsed {
			a.leftSidebarWidth = clampSidebarWidth(a.effectiveLeftSidebarWidth()+dx, leftSidebarMinWidth, leftSidebarMaxWidth)
		} else if !left && !a.rightSidebarCollapsed {
			a.rightSidebarWidth = clampSidebarWidth(a.effectiveRightSidebarWidth()-dx, rightSidebarMinWidth, rightSidebarMaxWidth)
		}
	} else if !held && a.sidebarDragSide == side {
		a.sidebarDragSide = 0
	}

	if div.Clicked() && !dragged {
		if left {
			a.leftSidebarCollapsed = !a.leftSidebarCollapsed
			if a.leftSidebarCollapsed {
				a.status = "已收起左侧栏（点击边界箭头可展开）"
			} else {
				a.status = "已展开左侧栏（拖拽边界可调整宽度）"
			}
		} else {
			a.rightSidebarCollapsed = !a.rightSidebarCollapsed
			if a.rightSidebarCollapsed {
				a.status = "已收起右侧栏（点击边界箭头可展开）"
			} else {
				a.status = "已展开右侧栏（拖拽边界可调整宽度）"
			}
		}
	}

	collapsed = a.leftSidebarCollapsed
	if !left {
		collapsed = a.rightSidebarCollapsed
	}
	iconName := "arrow-left-s-line"
	if !left {
		iconName = "arrow-right-s-line"
	}
	if collapsed {
		if left {
			iconName = "arrow-right-s-line"
		} else {
			iconName = "arrow-left-s-line"
		}
	}
	hovered := div.Hovered()

	div.Draw(func(pt *ui.Painter, r ui.Rect) {
		lineColor := p.Border
		if dragged {
			lineColor = p.Accent
		} else if hovered {
			lineColor = p.BorderStrong
		}

		pillW := float32(14)
		pillH := float32(46)
		pr := ui.Rect{
			X: r.X + (r.W-pillW)/2,
			Y: r.Y + (r.H-pillH)/2,
			W: pillW,
			H: pillH,
		}

		// Leave a gap in the separator around the pill button. Previously the
		// hover/drag accent line ran across the translucent button background
		// and was visible through the button.
		lineX := r.X + r.W/2
		const pillGap = float32(8)
		if top := pr.Y - pillGap; top > r.Y {
			pt.Line(lineX, r.Y, lineX, top, 1, lineColor)
		}
		if bottom := pr.Y + pr.H + pillGap; bottom < r.Y+r.H {
			pt.Line(lineX, bottom, lineX, r.Y+r.H, 1, lineColor)
		}

		// Paint an opaque base first, then layer the soft accent tint on top so
		// the pill stays solid and nothing behind it bleeds through.
		pt.Fill(pr, p.Surface, 6)
		border := p.Border
		fg := p.Text3
		if hovered || dragged {
			pt.Fill(pr, p.AccentSoft, 6)
			border = p.Accent
			fg = p.Accent
		}
		pt.Stroke(pr, border, 6, 1)
		iconSize := float32(11)
		ir := ui.Rect{
			X: pr.X + (pr.W-iconSize)/2,
			Y: pr.Y + (pr.H-iconSize)/2,
			W: iconSize,
			H: iconSize,
		}
		pt.Icon(remixIcon(iconName), ir, fg)
	})
}
