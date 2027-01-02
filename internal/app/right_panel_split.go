package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	rightPanelTabVars = iota
	rightPanelTabPins
)

const (
	rightPanelBottomDefaultHeight float32 = 260
	rightPanelTopMinHeight        float32 = 140
	rightPanelBottomMinHeight     float32 = 120
	rightPanelSplitGap            float32 = 8
)

// rightPanelMobileList keeps the phone/narrow layout as one scrollable column:
// inspector, optional issue card, and the variable / pin sections in sequence.
func (a *App) rightPanelMobileList(c *ui.Context, p palette, showVars, showPins, showIssues bool, foldedCount int) {
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(12).Padding(0, 2, 14, 2).Children(func() {
			if len(a.selectedBlockSet()) > 1 {
				ui.Column(c).FillWidth().Padding(8, 10).Gap(3).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
					textT(c, "已选择 "+strconv.Itoa(len(a.selectedBlockSet()))+" 个代码块").FontSize(11.5).Bold().TextColor(p.Text2).SingleLine()
				})
			}
			a.inspectorSection(c, p)
			if showVars {
				a.variableSection(c, p)
			}
			if showPins {
				a.pinUsageSection(c, p)
			}
			if showIssues {
				a.issueSection(c, p)
			}
			if foldedCount > 0 {
				a.rightPanelMoreToggle(c, p, showVars, showPins, showIssues)
				if a.rightPanelMoreOpen {
					if !showVars {
						a.variableSection(c, p)
					}
					if !showPins {
						a.pinUsageSection(c, p)
					}
					if !showIssues {
						a.issueSection(c, p)
					}
				}
			}
			if len(a.aiWarnings) > 0 {
				a.aiWarningsSection(c, p)
			}
		})
	})
}

// rightPanelTopPane is the upper half of the desktop right panel. It owns the
// inspector, issue report, AI warnings, and the pinned fold/unfold toggle.
func (a *App) rightPanelTopPane(c *ui.Context, p palette, showVars, showPins, showIssues bool, foldedCount int) {
	ui.Column(c).FillHeight().FillWidth().Gap(6).Children(func() {
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(12).Padding(0, 2, 10, 2).Children(func() {
				a.inspectorSection(c, p)
				if showIssues || a.rightPanelMoreOpen {
					a.issueSection(c, p)
				}
				if len(a.aiWarnings) > 0 {
					a.aiWarningsSection(c, p)
				}
			})
		})
		if foldedCount > 0 {
			a.rightPanelMoreToggle(c, p, showVars, showPins, showIssues)
		}
	})
}

// rightPanelMoreToggle renders the shared expand/collapse button. When the
// desktop tabs unfold, the newly revealed kind becomes the active lower tab.
func (a *App) rightPanelMoreToggle(c *ui.Context, p palette, showVars, showPins, showIssues bool) {
	expandLabel := "展开变量与引脚信息"
	switch {
	case !showVars && !showPins:
		expandLabel = "展开变量与引脚信息"
	case !showVars:
		expandLabel = "展开变量管理"
	case !showPins:
		expandLabel = "展开引脚占用"
	default:
		expandLabel = "展开工程体检"
	}
	label := expandLabel
	icon := "arrow-down-s-line"
	if a.rightPanelMoreOpen {
		label = strings.Replace(expandLabel, "展开", "收起", 1)
		icon = "arrow-up-s-line"
	}
	moreBtn := ui.ButtonBase(c).FillWidth().Height(32).Shrink(0).Padding(4, 10).Radius(8).
		Background(p.Surface2).Border(1, p.Border).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Tooltip(T("在设置 → 界面与按钮 → 右侧面板模块里可以调整显示方式"))
	if moreBtn.Hovered() {
		moreBtn = moreBtn.Background(p.Hover)
	}
	if moreBtn.Clicked() {
		a.rightPanelMoreOpen = !a.rightPanelMoreOpen
		if a.rightPanelMoreOpen {
			switch {
			case !showVars && showPins:
				a.rightPanelBottomTab = rightPanelTabVars
			case showVars && !showPins:
				a.rightPanelBottomTab = rightPanelTabPins
			case !showVars && !showPins && a.rightPanelBottomTab != rightPanelTabPins:
				a.rightPanelBottomTab = rightPanelTabVars
			}
		}
	}
	moreBtn = colorsOnly(moreBtn)
	moreBtn = pressState(moreBtn, moreBtn.Pressed(), 0.02)
	moreBtn.Children(func() {
		ui.Icon(c, remixIcon(icon)).FontSize(13).TextColor(p.Text3).Shrink(0)
		textT(c, label).FontSize(10.8).TextColor(p.Text2).SingleLine()
	})
}

// rightPanelBottomPane is the Photoshop-style lower panel: a compact tab bar
// for 用户变量 / 引脚占用 with the active list scrolling below it.
func (a *App) rightPanelBottomPane(c *ui.Context, p palette, showVars, showPins bool) {
	active := a.effectiveRightPanelBottomTab(showVars, showPins)
	varCount := 0
	if a.proj != nil {
		if a.varsNormProj != a.proj || a.varsNormRev != a.projectRev {
			a.proj.NormalizeVariables()
			a.varsNormProj = a.proj
			a.varsNormRev = a.projectRev
		}
		varCount = len(a.proj.Variables)
	}
	pinCount := 0
	if showPins {
		pinCount = len(a.pinUsesForUI())
	}
	ui.Column(c).FillHeight().FillWidth().Background(p.Surface).Border(1, p.Border).Radius(10).Clip().Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(4).Padding(4).Background(p.Surface2).Children(func() {
			if showVars {
				a.rightPanelBottomTabButton(c, p, rightPanelTabVars, "code-line", "用户变量", varCount, active)
			}
			if showPins {
				a.rightPanelBottomTabButton(c, p, rightPanelTabPins, "map-pin-line", "引脚占用", pinCount, active)
			}
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
		paneKey := "right-panel-bottom-vars"
		if active == rightPanelTabPins {
			paneKey = "right-panel-bottom-pins"
		}
		motionPane(c, paneKey, func() {
			if active == rightPanelTabPins {
				a.pinUsageVirtualList(c, p)
				return
			}
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(10).Gap(8).Children(func() {
					a.variableSectionBody(c, p)
				})
			})
		})
	})
}

func (a *App) effectiveRightPanelBottomTab(showVars, showPins bool) int {
	tab := a.rightPanelBottomTab
	if tab != rightPanelTabPins {
		tab = rightPanelTabVars
	}
	if tab == rightPanelTabVars && !showVars && showPins {
		return rightPanelTabPins
	}
	if tab == rightPanelTabPins && !showPins && showVars {
		return rightPanelTabVars
	}
	return tab
}

func (a *App) rightPanelBottomTabButton(c *ui.Context, p palette, tab int, iconName, label string, count, active int) {
	selected := tab == active
	btn := ui.ButtonBase(c).Grow(1).Height(30).Shrink(0).Padding(3, 8).Gap(6).Radius(7).
		AlignItems(ui.Center).Justify(ui.Center).Background(p.Surface2).Cursor(ui.CursorPointer).
		Label(label).Tooltip(label)
	if selected {
		activeBg := p.Surface
		if a.themeDark {
			activeBg = p.Surface3
		}
		btn = btn.Background(activeBg).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.18))
	} else {
		hoverBg(btn, p.Hover, 7)
	}
	if btn.Clicked() {
		a.rightPanelBottomTab = tab
	}
	btn = colorsOnly(btn)
	btn = pressState(btn, btn.Pressed(), 0.03)
	btn.Children(func() {
		fg := p.Text2
		if selected {
			fg = p.Accent
		}
		ui.Icon(c, remixIcon(iconName)).FontSize(13).TextColor(fg).Shrink(0)
		textT(c, label).FontSize(11).TextColor(fg).SingleLine()
		if count > 0 {
			badgeBg := p.Surface
			badgeFg := p.Text3
			if selected {
				badgeBg = p.AccentSoft
				badgeFg = p.Accent
			}
			ui.Row(c).Padding(1, 5).Radius(99).Background(badgeBg).Children(func() {
				textT(c, strconv.Itoa(count)).FontSize(9.2).Bold().TextColor(badgeFg).SingleLine()
			})
		}
	})
}
