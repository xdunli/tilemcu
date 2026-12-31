package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) batchParamDialog(c *ui.Context, p palette) {
	if !a.batchParamOpen {
		return
	}
	ui.DialogBase(c, &a.batchParamOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			dialogHeader(c, p, "equalizer-line", "批量设置公共参数",
				fmt.Sprintf("已选 %d 个积木；勾选要统一修改的参数，未勾选的参数保持不变。", len(a.batchParamIDs)),
				a.cancelBatchParamDialog)
			ui.Column(c).Grow(1).FillWidth().Padding(8, 20, 8, 20).Gap(8).Children(func() {
				textT(c, fmt.Sprintf("仅列出所有所选积木共同拥有的参数，共 %d 项。", len(a.batchParamFields))).
					FontSize(10.8).TextColor(p.Text3).SingleLine()
				ui.Scroll(c).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Gap(7).Padding(0, 2, 6, 2).Children(func() {
						for i := range a.batchParamFields {
							i := i
							f := a.batchParamFields[i]
							buf := a.batchParamBuffers[f.Key]
							if buf == nil {
								buf = new(string)
								a.batchParamBuffers[f.Key] = buf
							}
							ui.Column(c).FillWidth().Gap(5).Padding(7, 9).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
								ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
									cb := checkboxT(c, &a.batchParamChecked[i], f.Label).FontSize(11.8)
									_ = cb
									if f.Mixed {
										badge(c, p, "当前值不统一", p.Warn, p.WarnSoft)
									}
									ui.Box(c).Grow(1)
									textT(c, f.Key).Font(monoFont).FontSize(9.8).TextColor(p.Text4).SingleLine()
								})
								if !a.batchParamChecked[i] {
									cur := f.Value
									if f.Mixed {
										cur = "当前值不统一，勾选后可统一设置"
									} else if strings.TrimSpace(cur) == "" {
										cur = "当前值为空 / 使用默认值"
									} else {
										cur = "当前值：" + cur
									}
									textT(c, fitRunes(cur, 58)).FontSize(10.2).TextColor(p.Text3).SingleLine()
									return
								}
								if isBatchSelectKind(f.Kind) && len(f.Options) > 0 {
									opts := append([]string(nil), f.Options...)
									cur := *buf
									has := false
									for _, o := range opts {
										if o == cur {
											has = true
											break
										}
									}
									if cur != "" && !has {
										opts = append([]string{cur}, opts...)
									}
									if cur == "" && len(opts) > 0 {
										*buf = opts[0]
									}
									ui.Select(c, buf, opts).FillWidth().FontSize(12).Label(f.Label)
								} else if f.Kind == "checkbox" {
									if a.batchParamChecks == nil {
										a.batchParamChecks = map[string]*bool{}
									}
									chk := a.batchParamChecks[f.Key]
									if chk == nil {
										chk = new(bool)
										*chk = parseBoolParam(*buf)
										a.batchParamChecks[f.Key] = chk
									}
									cb := checkboxT(c, chk, f.Label).FontSize(12)
									cb.OnChange(func() {
										*buf = boolParamValue(*chk)
									})
								} else if f.Kind == "code" {
									ui.TextArea(c, buf).FillWidth().Height(68).Font(monoFont).FontSize(11.5).Label(f.Label)
								} else {
									ui.TextInput(c, buf).FillWidth().FontSize(12).Label(f.Label).Placeholder(f.Def.Placeholder)
								}
								if f.Def.Help != "" {
									textT(c, f.Def.Help).FontSize(10).TextColor(p.Text4).Wrap()
								}
							})
						}
					})
				})
				if a.batchParamError != "" {
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
						textT(c, a.batchParamError).FontSize(11).TextColor(p.Danger).Wrap().Grow(1)
					})
				}
			})
			dialogFooterRow(c, p, func() {
				textT(c, "将应用到所选的全部积木").FontSize(10.5).TextColor(p.Text3).SingleLine()
				ui.Box(c).Grow(1)
				cancel := iconButton(c, "close-line", "取消", "不做修改")
				if cancel.Clicked() {
					a.cancelBatchParamDialog()
				}
				ok := primaryIconButton(c, "check-line", "应用到所选", "把勾选的参数值写入所有所选积木")
				if ok.Clicked() {
					a.confirmBatchParams()
				}
			})
		})
	})
}
