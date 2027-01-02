package app

import (
	"github.com/egoist/mygo/ui"
)

// assetLoadingView renders the placeholder shown in the code tab while a
// browser asset chunk (template/support files or HZK16 font) is loading, with
// an animated spinner and an explicit retry button if the fetch failed.
func (a *App) assetLoadingView(c *ui.Context, p palette, kind, label string) {
	ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Padding(20).Children(func() {
		if err := lazyAssetError(kind); err != nil {
			textT(c, "加载"+label+"失败").FontSize(14).Bold().TextColor(p.Text)
			textT(c, err.Error()).FontSize(12).TextColor(p.Text3).Wrap()
			btn := buttonT(c, "").Gap(6).Padding(6, 14).Radius(7).Cursor(ui.CursorPointer)
			if btn.Clicked() {
				a.retryBrowserAsset(kind)
			}
			btn.Children(func() {
				ui.Icon(c, remixIcon("refresh-line")).FontSize(14).Shrink(0)
				textT(c, "重试加载").FontSize(12).SingleLine()
			})
			return
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			loadingSpinner(c, p.Accent, 18, "正在加载"+label)
			textT(c, "正在加载"+label+"…").FontSize(13).TextColor(p.Text3)
		})
	})
}
