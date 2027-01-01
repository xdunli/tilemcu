package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// uiLayoutChoiceButton renders one compact pill button used by the interface
// settings card (mode and show/fold choices).
func uiLayoutChoiceButton(c *ui.Context, p palette, label string, active bool, tip string) ui.Element {
	tip = T(tip)
	btn := ui.ButtonBase(c).Height(26).Padding(3, 9).Radius(7).Gap(3).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	if active {
		btn = btn.Background(p.AccentSoft).Border(1, p.Accent)
	} else {
		btn = btn.Background(p.Surface).Border(1, p.Border)
	}
	if !active && btn.Hovered() {
		btn = btn.Background(p.Hover)
	}
	btn = colorsOnly(btn)
	if tip != "" {
		btn = btn.Tooltip(tip)
	}
	btn.Children(func() {
		col := p.Text2
		if active {
			col = p.Accent
		}
		textT(c, label).FontSize(10.6).TextColor(col).SingleLine()
	})
	btn = pressState(btn, btn.Pressed(), 0.03)
	return btn
}

// uiLayoutSettingsCard is the "界面与按钮" section inside the settings modal.
// The common choices stay visible while per-button overrides are kept behind a
// compact expandable row to avoid cluttering the settings page.
func (a *App) uiLayoutSettingsCard(c *ui.Context, p palette) {
	if a.settingsToolbarPrefs == nil {
		a.settingsToolbarPrefs = map[string]string{}
	}
	if a.settingsPanelPrefs == nil {
		a.settingsPanelPrefs = map[string]string{}
	}
	ui.Column(c).FillWidth().Gap(8).Padding(12).Radius(12).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(26).Height(26).Radius(7).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("layout-grid-line")).FontSize(15).TextColor(p.Accent)
			})
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				textT(c, "界面与按钮").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
				textT(c, "选择界面模式，需要时再调整按钮排列").FontSize(10.2).TextColor(p.Text3).SingleLine()
			})
			if reset := iconButtonSmall(c, "refresh-line", "恢复默认", "恢复专业模式和自动按钮排列"); reset.Clicked() {
				a.resetLayoutSettingsDraft()
			}
		})

		// Interface mode preset.
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(7, 9).Radius(9).Background(p.Surface).Border(1, p.Border).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				textT(c, "界面模式").FontSize(11.2).Bold().TextColor(p.Text2).SingleLine()
				if a.settingsUIMode == uiModePro {
					textT(c, "专业：显示全部按钮和右侧面板").FontSize(10).TextColor(p.Text3).SingleLine()
				} else {
					textT(c, "简洁：只保留常用按钮，其余收进「更多」").FontSize(10).TextColor(p.Text3).SingleLine()
				}
			})
			for _, mode := range []struct {
				value, label, tip string
			}{
				{uiModeSimple, "简洁", "只保留常用按钮，其余收进「更多」"},
				{uiModePro, "专业", "显示全部按钮和右侧面板"},
			} {
				mode := mode
				active := a.settingsUIMode == mode.value
				btn := uiLayoutChoiceButton(c, p, mode.label, active, mode.tip)
				if btn.Clicked() {
					a.settingsUIMode = mode.value
				}
			}
		})

		// Per-button overrides are optional and collapsed by default.
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(7, 9).Radius(9).Background(p.Surface).Border(1, p.Border).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				textT(c, "按钮排列").FontSize(11.2).Bold().TextColor(p.Text2).SingleLine()
				textT(c, "调整顶部工具栏、画布工具栏和右侧面板按钮").FontSize(10).TextColor(p.Text3).SingleLine()
			})
			icon := "arrow-down-s-line"
			if a.settingsButtonsOpen {
				icon = "arrow-up-s-line"
			}
			btn := iconButtonSmall(c, icon, "自定义按钮排列", "展开或收起按钮排列设置")
			if btn.Clicked() {
				a.settingsButtonsOpen = !a.settingsButtonsOpen
			}
		})

		if !a.settingsButtonsOpen {
			textT(c, "按钮排列默认自动处理；只影响界面显示，收起的按钮仍可在「更多」中找到。").FontSize(10).TextColor(p.Text4).Wrap()
			return
		}

		choices := []struct{ value, label, tip string }{
			{layoutPrefAuto, "自动", "跟随界面模式和窗口宽度自动排列"},
			{layoutPrefShow, "显示", "始终显示在工具栏中"},
			{layoutPrefFold, "收起", "收进「更多」菜单"},
		}
		prefRow := func(title, hint, key string, store map[string]string) {
			cur := normalizeLayoutPref(store[key])
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(5, 8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
				textT(c, fitRunes(title, 20)).FontSize(10.8).TextColor(p.Text2).Grow(1).SingleLine()
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					for _, opt := range choices {
						opt := opt
						active := cur == opt.value
						btn := uiLayoutChoiceButton(c, p, opt.label, active, title+"："+opt.tip)
						if btn.Clicked() {
							if opt.value == layoutPrefAuto {
								delete(store, key)
							} else {
								store[key] = opt.value
							}
						}
					}
				})
			})
		}

		section := func(title string, specs []layoutButtonSpec, store map[string]string) {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				textT(c, title).FontSize(10.8).Bold().TextColor(p.Text3).SingleLine()
				textT(c, fmt.Sprintf("%d 项", len(specs))).FontSize(9.8).TextColor(p.Text4).SingleLine()
			})
			for _, sp := range specs {
				prefRow(sp.Label, sp.Hint, sp.ID, store)
			}
		}
		section("顶部工具栏", mainToolbarButtonSpecs, a.settingsToolbarPrefs)
		section("画布工具栏", canvasToolbarButtonSpecs, a.settingsToolbarPrefs)
		section("右侧面板模块", rightPanelSectionSpecs, a.settingsPanelPrefs)
	})
}
