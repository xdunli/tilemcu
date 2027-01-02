package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// invitePosterState caches the last rendered poster so reopening the dialog
// is instant while the invite code is unchanged.
type invitePosterState struct {
	open        bool
	actionsOpen bool
	code        string
	png         []byte
	preview     *ui.Bitmap
	err         string
	generating  bool
	lastUpdated string
}

func (a *App) openInvitePoster(code string) {
	if a == nil {
		return
	}
	code = normalizeInviteCodeInput(code)
	if len(code) != 6 {
		a.toast("当前账号暂无可用邀请码，请稍后刷新重试")
		return
	}
	st := &a.cloud.poster
	if st.code == code && len(st.png) > 0 && st.preview != nil && st.err == "" {
		st.open = true
		a.redraw()
		return
	}
	// Show the dialog immediately with a loading state; rasterizing and
	// encoding a full-resolution poster takes a few hundred milliseconds.
	st.open = true
	st.code = code
	st.generating = true
	st.err = ""
	st.png = nil
	st.preview = nil
	a.redraw()
	render := func() ([]byte, *ui.Bitmap, string) {
		_, raw, err := renderInvitePoster(code)
		if err != nil {
			return nil, nil, err.Error()
		}
		preview, perr := ui.DecodeBitmapScaled(raw, 960)
		if perr != nil {
			return nil, nil, "预览海报失败：" + perr.Error()
		}
		return raw, preview, ""
	}
	if a.win == nil {
		raw, preview, errMsg := render()
		st.generating = false
		if errMsg != "" {
			st.err = errMsg
			return
		}
		st.png, st.preview = raw, preview
		return
	}
	go func() {
		// Let the loading frame paint (and yield on wasm) before the CPU-heavy
		// rasterization starts.
		time.Sleep(30 * time.Millisecond)
		raw, preview, errMsg := render()
		a.cloudApply(func() {
			if st.code != code {
				return
			}
			st.generating = false
			if errMsg != "" {
				st.png = nil
				st.preview = nil
				st.err = errMsg
				a.redraw()
				return
			}
			st.png = raw
			st.preview = preview
			st.err = ""
			a.redraw()
		})
	}()
}

func invitePosterFileName(code string) string {
	code = normalizeInviteCodeInput(code)
	if code == "" {
		code = "TileMCU"
	}
	return "TileMCU-邀请海报-" + code + ".png"
}

func (a *App) saveInvitePosterPNG() {
	st := &a.cloud.poster
	if len(st.png) == 0 {
		a.toast("海报尚未生成，请稍后再试")
		return
	}
	name := invitePosterFileName(st.code)
	if isBrowserRuntime() {
		if !browserDownloadFile(name, st.png, "image/png") {
			a.toast("保存海报失败：浏览器未允许下载文件")
			return
		}
		a.status = "邀请海报已下载：" + name
		a.toast("邀请海报已下载：" + name)
		return
	}
	if a.dialogBusy {
		return
	}
	data := append([]byte(nil), st.png...)
	a.dialogBusy = true
	a.redraw()
	go func() {
		chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "保存邀请海报",
			DefaultPath: filepath.Join(defaultExportDir(), name),
			ButtonLabel: "保存",
			Filters: []mygo.FileFilter{
				{Name: "PNG 图片 (*.png)", Extensions: []string{"png"}},
			},
		})
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.dialogBusy = false
			if err != nil {
				a.toast("保存海报对话框失败：" + err.Error())
				a.redraw()
				return
			}
			chosen = strings.TrimSpace(chosen)
			if chosen == "" {
				a.redraw()
				return
			}
			if filepath.Ext(chosen) == "" {
				chosen += ".png"
			}
			if err := writeOutputFile(chosen, data); err != nil {
				a.status = "保存邀请海报失败：" + err.Error()
				a.toast("保存邀请海报失败：" + err.Error())
				a.redraw()
				return
			}
			a.status = "邀请海报已保存：" + chosen
			a.toast("邀请海报已保存：" + chosen)
			a.redraw()
		})
	}()
}

func (a *App) copyInvitePosterImage() {
	st := &a.cloud.poster
	if len(st.png) == 0 {
		a.toast("海报尚未生成，请稍后再试")
		return
	}
	if isBrowserRuntime() {
		a.toast("浏览器版请点击「保存 PNG 海报」下载图片")
		return
	}
	if err := mygo.Clipboard.WriteImage(st.png); err != nil {
		a.toast("复制海报图片失败：" + err.Error())
		return
	}
	a.toast("邀请海报图片已复制到剪贴板")
}

func (a *App) copyInvitePosterLink() {
	code := ""
	if a.cloud.invite != nil {
		code = a.cloud.invite.Code
	}
	if normalizeInviteCodeInput(code) == "" {
		code = a.cloud.poster.code
	}
	link := invitePosterLink(code)
	a.copyTextValue("邀请链接", link)
	a.toast("已复制带邀请码的注册链接")
}

func invitePosterSizeLabel() string {
	return fmt.Sprintf("%d×%d", posterWidth, posterHeight)
}

func invitePosterPreviewHeight(width float32) float32 {
	return (width-24)*float32(posterHeight)/float32(posterWidth) + 24
}

func (a *App) invitePosterPreview(c *ui.Context, p palette, st *invitePosterState, width, height float32) {
	box := ui.Box(c).Width(width).Height(height).Radius(20).Background(ui.Hex("#081d16")).
		Border(1, p.Border).Shadow(0, 18, 42, 0, ui.RGBA(0, 0, 0, 0.36)).
		AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Clip().
		Label("邀请海报预览图")
	posterMenu := func(m *ui.Menu) {
		ready := len(st.png) > 0 && !st.generating
		if menuItem(m, "save-line", "保存 PNG 海报").Disabled(!ready).Chosen() {
			a.saveInvitePosterPNG()
		}
		if !isBrowserRuntime() {
			if menuItem(m, "clipboard-line", "复制海报图片").Disabled(!ready).Chosen() {
				a.copyInvitePosterImage()
			}
		}
		if menuItem(m, "file-copy-line", "复制注册链接").Chosen() {
			a.copyInvitePosterLink()
		}
	}
	box = box.ContextMenu(posterMenu)
	longPressed := box.LongPressed()
	box.Children(func() {
		if st.preview != nil {
			imgW := width - 24
			imgH := imgW * float32(posterHeight) / float32(posterWidth)
			if imgH > height-24 {
				imgH = height - 24
				imgW = imgH * float32(posterWidth) / float32(posterHeight)
			}
			img := ui.Image(c, st.preview).Width(imgW).Height(imgH).Radius(12).
				Shadow(0, 8, 18, 0, ui.RGBA(0, 0, 0, 0.35)).ContextMenu(posterMenu)
			if img.LongPressed() {
				longPressed = true
			}
			return
		}
		if st.generating {
			ui.Column(c).Gap(10).AlignItems(ui.Center).Children(func() {
				loadingSpinner(c, p.Accent, 24, "正在生成海报")
				textT(c, "正在生成海报…").FontSize(11).TextColor(p.Text3).SingleLine()
			})
			return
		}
		ui.Icon(c, remixIcon("qr-scan-line")).FontSize(42).TextColor(p.Accent)
	})
	if longPressed && len(st.png) > 0 && !st.generating {
		st.actionsOpen = true
	}
}

func (a *App) invitePosterControls(c *ui.Context, p palette, st *invitePosterState, wide bool) {
	code := strings.ToUpper(strings.TrimSpace(st.code))
	if code == "" && a.cloud.invite != nil {
		code = strings.ToUpper(strings.TrimSpace(a.cloud.invite.Code))
	}
	link := invitePosterLink(code)

	// Invite code block: mirrors the tiles burned into the poster.
	codeCard := ui.Column(c).FillWidth().Padding(14, 16).Gap(9).Radius(13).
		Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.32))
	codeCard.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("qr-scan-line")).FontSize(16).TextColor(p.Accent).Shrink(0)
			textT(c, "海报上的专属邀请码").FontSize(11.4).Bold().TextColor(p.Accent).Grow(1).SingleLine()
			iconBadge(c, "check-line", "已自动写入", p.Success, p.SuccessSoft)
		})
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			for _, r := range code {
				ui.Box(c).Width(42).Height(46).Radius(9).Background(p.Surface).Border(1, p.Border).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					textT(c, string(r)).FontSize(23).Bold().TextColor(p.Text).SingleLine()
				})
			}
			ui.Box(c).Grow(1)
		})
		textT(c, "好友注册时填写该邀请码，邀请关系会自动记在你的名下。").FontSize(10.6).TextColor(p.Text3).Wrap()
	})

	// Feature recap.
	features := ui.Column(c).FillWidth().Gap(8).Children(func() {
		textT(c, "海报里包含什么").FontSize(12).Bold().TextColor(p.Text).SingleLine()
		for _, line := range []string{
			"TileMCU 品牌主视觉，PC 与手机界面同框展示",
			"大字号邀请码，截图转发也能看清",
			"带邀请码的注册二维码，扫码后自动填入邀请码",
		} {
			ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, remixIcon("check-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
				textT(c, line).FontSize(11).TextColor(p.Text2).Grow(1).Wrap()
			})
		}
	})
	_ = features

	// Registration link block.
	linkCard := ui.Column(c).FillWidth().Padding(11, 13).Gap(5).Radius(10).Background(homeMutedBG(p)).Border(1, p.Border)
	linkCard.Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("global-line")).FontSize(14).TextColor(p.Text3).Shrink(0)
			textT(c, "带邀请码的注册链接").FontSize(10.6).Bold().TextColor(p.Text2).Grow(1).SingleLine()
		})
		textT(c, link).FontSize(10.6).TextColor(p.Text).Selectable().Wrap()
	})

	// Actions.
	actions := ui.Column(c).FillWidth().Gap(8).Children(func() {
		saveBtn := primaryIconButton(c, "save-line", "保存 PNG 海报", "保存 "+invitePosterSizeLabel()+" PNG 到本地")
		if a.dialogBusy || st.generating || len(st.png) == 0 {
			saveBtn = saveBtn.Disabled(true)
		}
		if saveBtn.Clicked() && !a.dialogBusy {
			a.saveInvitePosterPNG()
		}
		secondary := ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if !isBrowserRuntime() {
				copyImg := iconButton(c, "clipboard-line", "复制海报图片", "把 PNG 海报图片复制到剪贴板")
				if st.generating || len(st.png) == 0 {
					copyImg = copyImg.Disabled(true)
				}
				if copyImg.Clicked() {
					a.copyInvitePosterImage()
				}
			}
			copyLink := iconButton(c, "file-copy-line", "复制注册链接", "复制带邀请码的注册链接")
			if copyLink.Clicked() {
				a.copyInvitePosterLink()
			}
		})
		_ = secondary
		note := invitePosterSizeLabel() + " PNG，可直接发朋友圈、群聊或社区。"
		if isBrowserRuntime() {
			note = "浏览器版点击「保存 PNG 海报」即可下载；桌面版还支持一键复制图片。"
		}
		textT(c, note).FontSize(10.2).TextColor(p.Text4).Wrap()
	})
	_ = actions
}

func (a *App) invitePosterDialog(c *ui.Context, p palette) {
	if a == nil {
		return
	}
	st := &a.cloud.poster
	if !st.open {
		return
	}
	winW, winH := c.Size()
	wide := winW >= 920 && winH >= 640
	dialogBase(c, &st.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.56))
		if wide {
			modalCard(c, panel, p, 980, 720)
		} else {
			modalCard(c, panel, p, 440, 760)
		}
		panel.Children(func() {
			hint := "带专属邀请码的宣传海报，保存后即可分享。"
			if st.code != "" {
				hint = "邀请码 " + strings.ToUpper(st.code) + " 已加入海报，保存后即可分享。"
			}
			dialogHeader(c, p, "qr-scan-line", "邀请海报", hint, func() {
				st.open = false
				st.actionsOpen = false
				a.redraw()
			})
			if st.err != "" && st.preview == nil {
				ui.Column(c).Grow(1).FillWidth().Padding(28, 24).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("error-warning-line")).FontSize(34).TextColor(p.Danger)
					textT(c, "海报生成失败").FontSize(14).Bold().TextColor(p.Text).SingleLine()
					textT(c, st.err).FontSize(11).TextColor(p.Text2).Wrap()
					retry := primaryIconButton(c, "refresh-line", "重新生成", "重试生成邀请海报")
					if retry.Clicked() {
						a.openInvitePoster(st.code)
					}
				})
			} else if wide {
				ui.Row(c).Grow(1).FillWidth().Padding(6, 20, 6, 20).Gap(22).AlignItems(ui.Center).Children(func() {
					a.invitePosterPreview(c, p, st, 388, invitePosterPreviewHeight(388))
					ui.Column(c).Grow(1).FillHeight().Gap(13).Padding(2, 4, 2, 4).Children(func() {
						a.invitePosterControls(c, p, st, true)
					})
				})
			} else {
				ui.Scroll(c).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Padding(10, 16, 14, 16).Gap(14).AlignItems(ui.Center).Children(func() {
						a.invitePosterPreview(c, p, st, 320, invitePosterPreviewHeight(320))
						ui.Column(c).FillWidth().Gap(13).Children(func() {
							a.invitePosterControls(c, p, st, false)
						})
					})
				})
			}
			dialogFooterRow(c, p, func() {
				textT(c, "PNG "+invitePosterSizeLabel()+" · 二维码已携带你的邀请码").FontSize(10.2).TextColor(p.Text3).SingleLine()
				ui.Box(c).Grow(1)
				closeBtn := primaryIconButton(c, "check-line", "完成", "关闭邀请海报")
				if closeBtn.Clicked() {
					st.open = false
					st.actionsOpen = false
					a.redraw()
				}
			})
		})
	})
	if !st.open {
		return
	}
	a.invitePosterTouchActions(c, p, st)
}

// invitePosterTouchActions is the touch-friendly sheet opened by long-pressing
// the poster preview. Desktop right-click uses the native ContextMenu instead.
func (a *App) invitePosterTouchActions(c *ui.Context, p palette, st *invitePosterState) {
	if !st.actionsOpen {
		return
	}
	ready := len(st.png) > 0 && !st.generating
	count := 2 // 保存 PNG / 取消
	if !isBrowserRuntime() {
		count++ // 复制海报图片
	}
	count++ // 复制注册链接
	dialogBase(c, &st.actionsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.55))
		modalCard(c, panel, p, 344, 118+float32(count)*54)
		panel.Children(func() {
			dialogHeader(c, p, "qr-scan-line", "海报操作", "保存图片，或复制带邀请码的注册链接", func() {
				st.actionsOpen = false
			})
			ui.Column(c).FillWidth().Grow(1).Padding(8, 16, 14, 16).Gap(8).Children(func() {
				action := func(icon, label string, disabled bool, fn func()) {
					b := buttonT(c, "").FillWidth().Height(46).Shrink(0).Padding(6, 12).Radius(10).Gap(10).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("长按海报："+label).
						Background(p.Surface2).Border(1, p.Border)
					if disabled {
						b = b.Disabled(true)
					}
					b.Children(func() {
						iconElem(c, icon, 17).TextColor(p.Accent)
						textT(c, label).FontSize(13.5).TextColor(p.Text).SingleLine()
					})
					if b.Clicked() && !disabled {
						st.actionsOpen = false
						if fn != nil {
							fn()
						}
					}
				}
				action("save-line", "保存 PNG 到本地…", !ready, a.saveInvitePosterPNG)
				if !isBrowserRuntime() {
					action("clipboard-line", "复制海报图片", !ready, a.copyInvitePosterImage)
				}
				action("file-copy-line", "复制注册链接", false, a.copyInvitePosterLink)
				action("close-line", "取消", false, nil)
			})
		})
	})
}
