package main

import (
	"github.com/egoist/mygo/ui"
)

// uiLanguageSettingsCard is the "界面语言" section inside the settings modal.
// Choosing a language loads its JSON pack from outside the app/WASM and saves
// the preference immediately.
func (a *App) uiLanguageSettingsCard(c *ui.Context, p palette) {
	labels := make([]string, 0, len(supportedLocales))
	for _, spec := range supportedLocales {
		labels = append(labels, spec.NativeName)
	}
	if localeCodeByNativeName(a.settingsLanguageChoice) == "" {
		a.settingsLanguageChoice = localeNativeName(a.uiLanguage)
	}
	ui.Column(c).FillWidth().Gap(8).Padding(12).Radius(12).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(26).Height(26).Radius(7).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("global-line")).FontSize(15).TextColor(p.Accent)
			})
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				textT(c, "界面语言").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
				textT(c, "选择后立即生效并自动保存").FontSize(10.2).TextColor(p.Text3).SingleLine()
			})
			reload := iconButtonSmall(c, "refresh-line", "重新加载", "重新从外部加载当前语言的 JSON 文件")
			reload = reload.Disabled(a.languageLoading)
			if reload.Clicked() {
				a.requestLanguage(a.uiLanguage, true)
			}
		})
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			textT(c, "显示语言").FontSize(11).TextColor(p.Text3).Width(72).Shrink(0).SingleLine()
			sel := ui.Select(c, &a.settingsLanguageChoice, labels).Grow(1).FontSize(12).Label(T("显示语言"))
			sel = sel.Disabled(a.languageLoading)
			sel.OnChange(func() { a.onSettingsLanguageChanged() })
		})
		textT(c, "简体中文为内置基准，其余 5 种语言来自外部 i18n 目录").FontSize(9.8).TextColor(p.Text4).Wrap()
		if a.languageLoading {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("loader-4-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
				textT(c, "正在从外部加载语言文件…").FontSize(10.4).TextColor(p.Text2).SingleLine()
			})
		} else if a.languageError != "" {
			textT(c, "语言文件加载失败："+a.languageError).FontSize(10.4).TextColor(p.Danger).Wrap().Selectable()
		}
	})
}
