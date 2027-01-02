package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ---- Cloud-controlled UI (update capsule/dialog, announcements, legal, about) ----

func remoteTextLines(c *ui.Context, p palette, text string, size float32, color ui.Color, selectable bool) {
	_ = p
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			ui.Box(c).Height(5)
			continue
		}
		if selectable {
			textT(c, line).FontSize(size).TextColor(color).Wrap().LineHeight(1.52).Selectable()
		} else {
			textT(c, line).FontSize(size).TextColor(color).Wrap().LineHeight(1.52)
		}
	}
}

func (a *App) homeAnnouncementButton(c *ui.Context, p palette, compact bool) {
	if a == nil || len(a.remote.announcements) == 0 {
		return
	}
	n := len(a.remote.announcements)
	tip := fmt.Sprintf("公告中心（%d 条生效公告）", n)
	btn := ui.ButtonBase(c).Height(32).Padding(0, 9).Radius(16).Gap(4).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label(tip).Tooltip(tip)
	if btn.Hovered() {
		btn = btn.Background(p.Hover)
	}
	if btn.Clicked() {
		a.openAnnouncementCenter()
	}
	btn.Children(func() {
		ui.Icon(c, remixIcon("inbox-line")).FontSize(15.5).TextColor(p.Text2).Shrink(0)
		if !compact {
			textT(c, fmt.Sprintf("%d", n)).FontSize(10).Bold().TextColor(p.Accent).SingleLine()
		}
	})
	btn = colorsOnly(btn)
	_ = pressState(btn, btn.Pressed(), 0.04)
}

// updateCapsule renders the small "new version" pill beside the logo in the
// desktop custom title bar. Clicking it opens the update dialog.
func (a *App) updateCapsule(c *ui.Context, p palette) {
	if a == nil || isBrowserRuntime() || !a.remote.capsuleVisible {
		return
	}
	upd := a.remote.config.Update
	if upd == nil || !upd.Available || strings.TrimSpace(upd.LatestVersion) == "" {
		return
	}
	label := "新版本 v" + strings.TrimSpace(upd.LatestVersion)
	tip := "发现新版本 v" + strings.TrimSpace(upd.LatestVersion) + "，点击查看更新内容"
	btn := ui.ButtonBase(c).Height(20).Padding(0, 8).Radius(10).Gap(3).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.45)).
		Label(tip).Tooltip(tip).TabStop(false)
	if btn.Hovered() {
		btn = btn.Background(p.Accent)
	}
	if btn.Clicked() {
		a.remote.updateDialogOpen = true
		a.redraw()
	}
	textCol := p.Accent
	if btn.Hovered() {
		textCol = accentInk(p)
	}
	btn.Children(func() {
		ui.Icon(c, remixIcon("arrow-up-s-line")).FontSize(11).TextColor(textCol).Shrink(0)
		textT(c, label).FontSize(9.8).Bold().TextColor(textCol).SingleLine()
	})
	btn = colorsOnly(btn)
	_ = pressState(btn, btn.Pressed(), 0.04)
}

func (a *App) remoteUpdateDialog(c *ui.Context, p palette) {
	if a == nil || isBrowserRuntime() || !a.remote.updateDialogOpen || a.remote.config.Update == nil {
		return
	}
	upd := *a.remote.config.Update
	forced := upd.Force || upd.BelowMinimumVersion
	open := true
	dialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 660, 620)
		panel.Children(func() {
			title := strings.TrimSpace(upd.Title)
			if title == "" {
				title = "发现新版本"
			}
			hint := fmt.Sprintf("当前版本 v%s → 最新版本 v%s", strings.TrimSpace(appVersion), strings.TrimSpace(upd.LatestVersion))
			var closeFn func()
			if !forced {
				closeFn = func() { a.closeUpdateDialog() }
			}
			dialogHeader(c, p, "rocket-line", title, hint, closeFn)
			ui.Row(c).FillWidth().Padding(0, 20, 6, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				badge(c, p, "v"+strings.TrimSpace(upd.LatestVersion), p.Accent, p.AccentSoft)
				if forced {
					badge(c, p, "强制更新", p.Danger, p.DangerSoft)
				} else {
					badge(c, p, "可选更新", p.Success, p.SuccessSoft)
				}
				if strings.TrimSpace(upd.PublishedAt) != "" {
					textT(c, "发布于 "+formatCloudTime(upd.PublishedAt)).FontSize(10).TextColor(p.Text4).SingleLine()
				}
			})
			if forced {
				ui.Row(c).FillWidth().Padding(0, 20, 8, 20).Children(func() {
					msg := "请更新到新版本后继续使用。"
					if upd.BelowMinimumVersion && strings.TrimSpace(upd.MinSupportedVersion) != "" {
						msg = fmt.Sprintf("当前版本低于最低支持版本 v%s，请安装新版本后继续使用。", strings.TrimSpace(upd.MinSupportedVersion))
					}
					ui.Row(c).FillWidth().Padding(8, 10).Gap(7).Radius(8).Background(p.DangerSoft).
						Border(1, alphaColor(p.Danger, 0.35)).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Danger).Shrink(0)
						textT(c, msg).FontSize(10.5).TextColor(p.Text).Grow(1).Wrap()
					})
				})
			}
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(2, 20, 12, 20).Gap(4).Children(func() {
					textT(c, "更新内容").FontSize(11).Bold().TextColor(p.Text2).SingleLine()
					notes := strings.TrimSpace(upd.ReleaseNotes)
					if notes == "" {
						notes = "本次更新带来新的功能与问题修复，建议及时下载体验。"
					}
					remoteTextLines(c, p, notes, 11.2, p.Text2, true)
					if upd.FileSizeBytes > 0 {
						textT(c, "安装包大小 "+formatFileSize(upd.FileSizeBytes)+" · 下载后会自动校验完整性").FontSize(10).TextColor(p.Text3).Wrap()
					}
					if len(upd.Mirrors) > 0 {
						ui.Box(c).Height(4)
						textT(c, "下载镜像").FontSize(10.4).Bold().TextColor(p.Text2).SingleLine()
						ui.Row(c).FillWidth().Gap(6).Children(func() {
							for _, mirror := range upd.Mirrors {
								mirror := mirror
								if normalizeRemoteExternalURL(mirror.URL) == "" {
									continue
								}
								label := strings.TrimSpace(mirror.Label)
								if label == "" {
									label = "镜像"
								}
								mb := cloudSoftButton(c, p, "server-line", label, mirror.URL)
								if mb.Clicked() {
									a.openUpdateMirror(mirror.URL)
								}
							}
						})
					}
					if a.remote.updateDownloadNote != "" {
						noteColor := p.Text2
						bg := homeMutedBG(p)
						icon := "information-line"
						if a.remote.updateDownloadOK {
							noteColor = p.Success
							bg = p.SuccessSoft
							icon = "check-line"
						} else if strings.Contains(a.remote.updateDownloadNote, "失败") {
							noteColor = p.Danger
							bg = p.DangerSoft
							icon = "error-warning-line"
						}
						ui.Row(c).FillWidth().Padding(8, 10).Gap(7).Radius(8).Background(bg).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon(icon)).FontSize(14).TextColor(noteColor).Shrink(0)
							textT(c, a.remote.updateDownloadNote).FontSize(10.2).TextColor(p.Text).Grow(1).Wrap().Selectable()
						})
					}
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Padding(2, 0, 0, 0).Children(func() {
						if len(upd.Changelog) > 0 || strings.TrimSpace(upd.ChangelogURL) != "" {
							logBtn := cloudSoftButton(c, p, "article-line", "全部版本", "查看历史版本更新内容")
							if logBtn.Clicked() {
								a.openUpdateChangelog()
							}
						}
					})
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				if forced {
					if a.win != nil {
						exit := cloudSoftButton(c, p, "close-line", "退出应用", "退出 TileMCU，安装新版本后再打开")
						if exit.Clicked() && a.win != nil {
							a.win.Close()
						}
					}
				} else {
					later := cloudSoftButton(c, p, "close-line", "稍后再说", "暂不更新，左上角会保留更新入口")
					if later.Clicked() {
						a.closeUpdateDialog()
					}
				}
				verifyLabel := "下载安装包"
				if a.remote.updateDownloading {
					verifyLabel = "正在下载…"
				} else if a.remote.updateDownloadOK {
					verifyLabel = "重新下载"
				}
				verify := iconButton(c, "shield-check-line", verifyLabel, "下载安装包并校验完整性")
				if a.remote.updateDownloading || strings.TrimSpace(upd.DownloadURL) == "" {
					verify = verify.Disabled(true)
				}
				if verify.Clicked() && !a.remote.updateDownloading {
					a.startUpdateDownload(upd.DownloadURL)
				}
				dl := primaryIconButton(c, "global-line", "浏览器下载", "在浏览器打开安装包下载页面")
				if dl.Clicked() {
					a.openUpdateDownload()
				}
			})
		})
	})
	if !open && !forced {
		a.closeUpdateDialog()
	}
}

func (a *App) remoteChangelogDialog(c *ui.Context, p palette) {
	if a == nil || !a.remote.changelogOpen {
		return
	}
	entries := a.remote.config.UpdateChangelog.Changelog
	if len(entries) == 0 && a.remote.config.Update != nil {
		entries = a.remote.config.Update.Changelog
	}
	changelogURL := a.remote.config.UpdateChangelog.ChangelogURL
	latest := strings.TrimSpace(a.remote.config.UpdateChangelog.LatestVersion)
	if changelogURL == "" && a.remote.config.Update != nil {
		changelogURL = a.remote.config.Update.ChangelogURL
	}
	if latest == "" && a.remote.config.Update != nil {
		latest = strings.TrimSpace(a.remote.config.Update.LatestVersion)
	}
	open := true
	dialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 660, 620)
		panel.Children(func() {
			hint := "按版本查看历史更新内容"
			if latest != "" {
				hint = "最新版本 v" + latest + " · 按版本查看历史更新内容"
			}
			dialogHeader(c, p, "article-line", "更新日志", hint, func() { a.closeUpdateChangelog() })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 14, 20).Gap(10).Children(func() {
					if len(entries) == 0 {
						ui.Row(c).FillWidth().Padding(22, 18).Gap(8).Radius(10).Background(homeMutedBG(p)).
							AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("article-line")).FontSize(18).TextColor(p.Text3).Shrink(0)
							textT(c, "暂无更新说明，可前往官网查看更新日志。").FontSize(11).TextColor(p.Text3).Wrap()
						})
					}
					for _, entry := range entries {
						entry := entry
						card := ui.Column(c).FillWidth().Padding(12, 14).Gap(5).Radius(12).Background(homeMutedBG(p)).Border(1, p.Border)
						card.Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								badge(c, p, "v"+strings.TrimSpace(strings.TrimPrefix(entry.Version, "v")), p.Accent, p.AccentSoft)
								if strings.TrimSpace(entry.Date) != "" {
									textT(c, entry.Date).FontSize(10).TextColor(p.Text4).SingleLine()
								}
								ui.Box(c).Grow(1)
								if normalizeRemoteExternalURL(entry.URL) != "" {
									openBtn := iconButtonSmall(c, "global-line", "详情", "在浏览器打开该版本更新说明")
									if openBtn.Clicked() {
										a.openUpdateMirror(entry.URL)
									}
								}
							})
							if strings.TrimSpace(entry.Notes) != "" {
								remoteTextLines(c, p, entry.Notes, 11, p.Text2, true)
							}
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				if normalizeRemoteExternalURL(changelogURL) != "" {
					webBtn := cloudSoftButton(c, p, "global-line", "打开网页版更新日志", "在浏览器打开独立更新日志页")
					if webBtn.Clicked() {
						a.openUpdateMirror(changelogURL)
					}
				}
				ui.Box(c).Grow(1)
				closeBtn := primaryIconButton(c, "check-line", "关闭", "关闭更新日志")
				if closeBtn.Clicked() {
					a.closeUpdateChangelog()
				}
			})
		})
	})
	if !open {
		a.remote.changelogOpen = false
	}
}

func (a *App) remoteAnnouncementDialog(c *ui.Context, p palette) {
	ann := a.remote.announcementCurrent
	if a == nil || ann == nil {
		return
	}
	current := *ann
	forced := current.Force
	open := true
	dialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 580, 480)
		panel.Children(func() {
			iconName := "inbox-line"
			if current.Level == "warning" || current.Level == "important" {
				iconName = "error-warning-line"
			}
			var closeFn func()
			if !forced {
				closeFn = func() { a.dismissAnnouncement(current) }
			}
			dialogHeader(c, p, iconName, current.Title, "", closeFn)
			ui.Row(c).FillWidth().Padding(0, 20, 6, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				if forced {
					badge(c, p, "重要公告", p.Danger, p.DangerSoft)
				} else {
					badge(c, p, "公告", p.Accent, p.AccentSoft)
				}
				if strings.TrimSpace(current.UpdatedAt) != "" {
					textT(c, "发布时间 "+formatCloudTime(current.UpdatedAt)).FontSize(10).TextColor(p.Text4).SingleLine()
				}
			})
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(2, 20, 12, 20).Gap(3).Children(func() {
					remoteTextLines(c, p, current.Content, 11.5, p.Text2, true)
				})
			})
			dialogFooterRow(c, p, func() {
				if strings.TrimSpace(current.ButtonURL) != "" && normalizeRemoteExternalURL(current.ButtonURL) != "" {
					label := strings.TrimSpace(current.ButtonText)
					if label == "" {
						label = "查看详情"
					}
					linkBtn := cloudSoftButton(c, p, "global-line", label, current.ButtonURL)
					if linkBtn.Clicked() {
						a.reportAnnouncementEvent(current, "clicked")
						if !openRemoteExternalURL(current.ButtonURL) {
							a.toast("链接无效或无法打开")
						}
					}
				}
				ui.Box(c).Grow(1)
				ok := primaryIconButton(c, "check-line", "我知道了", "关闭公告")
				if ok.Clicked() {
					a.dismissAnnouncement(current)
				}
			})
		})
	})
	if !open && !forced {
		a.dismissAnnouncement(current)
	}
}

func (a *App) remoteAnnouncementCenterDialog(c *ui.Context, p palette) {
	if a == nil || !a.remote.announcementCenterOpen {
		return
	}
	closeCenter := func() {
		a.remote.announcementCenterOpen = false
		a.redraw()
	}
	open := true
	dialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 680, 600)
		panel.Children(func() {
			dialogHeader(c, p, "inbox-line", "公告中心", fmt.Sprintf("当前有 %d 条生效中的公告", len(a.remote.announcements)), closeCenter)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 14, 20).Gap(10).Children(func() {
					if len(a.remote.announcements) == 0 {
						ui.Row(c).FillWidth().Padding(22, 18).Gap(8).Radius(10).Background(homeMutedBG(p)).
							AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("inbox-line")).FontSize(18).TextColor(p.Text3).Shrink(0)
							textT(c, "暂无公告").FontSize(11.2).TextColor(p.Text3).SingleLine()
						})
						return
					}
					for _, item := range a.remote.announcements {
						item := item
						card := ui.Column(c).FillWidth().Padding(12, 14).Gap(6).Radius(12).
							Background(homeMutedBG(p)).Border(1, p.Border)
						card.Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								textT(c, item.Title).FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
								if item.Force {
									badge(c, p, "重要", p.Danger, p.DangerSoft)
								}
								if strings.TrimSpace(item.UpdatedAt) != "" {
									textT(c, formatCloudTime(item.UpdatedAt)).FontSize(9.6).TextColor(p.Text4).Shrink(0).SingleLine()
								}
							})
							remoteTextLines(c, p, item.Content, 10.8, p.Text2, true)
							if strings.TrimSpace(item.ButtonURL) != "" && normalizeRemoteExternalURL(item.ButtonURL) != "" {
								label := strings.TrimSpace(item.ButtonText)
								if label == "" {
									label = "查看详情"
								}
								b := cloudSoftButton(c, p, "global-line", label, item.ButtonURL)
								if b.Clicked() {
									a.reportAnnouncementEvent(item, "clicked")
									if !openRemoteExternalURL(item.ButtonURL) {
										a.toast("链接无效或无法打开")
									}
								}
							}
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				closeBtn := primaryIconButton(c, "check-line", "关闭", "关闭公告中心")
				if closeBtn.Clicked() {
					closeCenter()
				}
			})
		})
	})
	if !open {
		a.remote.announcementCenterOpen = false
	}
}

func (a *App) cloudLegalDialog(c *ui.Context, p palette) {
	if a == nil || !a.remote.legalOpen {
		return
	}
	view := a.remote.legalView
	if view != "privacy" {
		view = "agreement"
	}
	doc := a.remoteLegalDoc(view)
	open := true
	dialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 720, 640)
		panel.Children(func() {
			hint := "版本 " + doc.Version
			if strings.TrimSpace(doc.UpdatedAt) != "" {
				hint += " · 更新于 " + formatCloudTime(doc.UpdatedAt)
			}
			dialogHeader(c, p, "scales-3-line", doc.Title, hint, func() { a.closeCloudLegal() })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(2, 22, 14, 22).Gap(3).Children(func() {
					remoteTextLines(c, p, doc.Content, 11.2, p.Text2, true)
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				closeBtn := primaryIconButton(c, "check-line", "我已阅读并关闭", "关闭协议窗口")
				if closeBtn.Clicked() {
					a.closeCloudLegal()
				}
			})
		})
	})
	if !open {
		a.remote.legalOpen = false
	}
}

func (a *App) remoteAboutContactCard(c *ui.Context, p palette, contact CloudAboutContact) {
	card := ui.Column(c).FillWidth().Padding(13, 14).Gap(8).Radius(12).
		Background(homeMutedBG(p)).Border(1, p.Border)
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("inbox-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, contact.Title).FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		})
		if strings.TrimSpace(contact.GroupNumber) != "" {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				textT(c, "群号："+strings.TrimSpace(contact.GroupNumber)).FontSize(11.2).TextColor(p.Text).Grow(1).Wrap().Selectable()
				cp := iconButtonSmall(c, "file-copy-line", "复制群号", "复制群号")
				if cp.Clicked() {
					a.copyTextValue("群号", strings.TrimSpace(contact.GroupNumber))
					a.toast("已复制群号")
				}
			})
		}
		if strings.TrimSpace(contact.Text) != "" {
			remoteTextLines(c, p, contact.Text, 10.8, p.Text2, true)
		}
		if raw := strings.TrimSpace(contact.ImageURL); raw != "" {
			imgURL := remoteImageURLAllowed(raw)
			if imgURL == "" {
				textT(c, "图片地址无效："+raw).FontSize(10).TextColor(p.Text4).Wrap()
			} else {
				st := a.ensureRemoteImage(imgURL)
				ui.Box(c).Width(168).Height(168).Radius(10).Background(p.Surface).Border(1, p.Border).
					Clip().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					if st != nil && st.img != nil {
						ui.Image(c, st.img).Width(168).Height(168)
					} else if st != nil && st.loading {
						ui.Column(c).Gap(6).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							loadingSpinner(c, p.Accent, 16, "正在加载图片")
							textT(c, "图片加载中…").FontSize(9.8).TextColor(p.Text3).SingleLine()
						})
					} else {
						ui.Column(c).Gap(6).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("error-warning-line")).FontSize(18).TextColor(p.Text3)
							textT(c, "图片加载失败").FontSize(9.8).TextColor(p.Text3).SingleLine()
						})
					}
				})
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					viewBtn := iconButtonSmall(c, "global-line", "查看大图", "在浏览器打开图片")
					if viewBtn.Clicked() {
						if !openRemoteExternalURL(imgURL) {
							a.toast("无法打开图片链接")
						}
					}
					cpImg := iconButtonSmall(c, "file-copy-line", "复制图片链接", "复制图片地址")
					if cpImg.Clicked() {
						a.copyTextValue("图片链接", imgURL)
						a.toast("已复制图片链接")
					}
					if st != nil && st.failed {
						retry := iconButtonSmall(c, "refresh-line", "重试", "重新加载图片")
						if retry.Clicked() {
							delete(a.remote.images, imgURL)
							a.redraw()
						}
					}
				})
			}
		}
		if strings.TrimSpace(contact.LinkURL) != "" {
			label := strings.TrimSpace(contact.LinkLabel)
			if label == "" {
				label = "打开链接"
			}
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				openBtn := cloudSoftButton(c, p, "global-line", label, contact.LinkURL)
				if openBtn.Clicked() {
					if !openRemoteExternalURL(contact.LinkURL) {
						a.toast("链接无效或无法打开")
					}
				}
				cpLink := iconButtonSmall(c, "file-copy-line", "复制链接", "复制链接地址")
				if cpLink.Clicked() {
					a.copyTextValue(label, strings.TrimSpace(contact.LinkURL))
					a.toast("已复制链接")
				}
			})
		}
	})
}

// cloudAboutPane replaces the old static about card with cloud-controlled
// content while preserving the built-in defaults when offline.
func (a *App) cloudAboutPane(c *ui.Context, p palette) {
	about := a.remoteAboutInfo()
	license := strings.TrimSpace(about.License)
	if license == "" {
		license = "AGPL-3.0"
	}
	ui.Column(c).FillWidth().Gap(6).Padding(14).Radius(12).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("information-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "关于 "+about.Title).FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
			badge(c, p, license, p.Success, p.SuccessSoft)
		})
		if strings.TrimSpace(about.Description) != "" {
			textT(c, about.Description).FontSize(10.8).TextColor(p.Text2).Wrap()
		}
		if strings.TrimSpace(about.Content) != "" {
			remoteTextLines(c, p, about.Content, 10.6, p.Text2, true)
		}
		for _, link := range about.Links {
			link := link
			if strings.TrimSpace(link.Label) == "" || strings.TrimSpace(link.URL) == "" {
				continue
			}
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				textT(c, link.Label+"："+link.URL).FontSize(10.8).TextColor(p.Accent).Grow(1).Wrap().Selectable()
				cp := iconButtonSmall(c, "file-copy-line", "复制", "复制"+link.Label)
				if cp.Clicked() {
					a.copyTextValue(link.Label, link.URL)
					a.toast("已复制" + link.Label)
				}
				open := iconButtonSmall(c, "global-line", "打开", "在浏览器打开"+link.Label)
				if open.Clicked() {
					if !openRemoteExternalURL(link.URL) {
						a.toast("链接无效或无法打开")
					}
				}
			})
		}
		ui.Box(c).FillWidth().Height(1).Background(p.Border)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			textT(c, "当前版本 v"+strings.TrimSpace(appVersion)).FontSize(10.6).TextColor(p.Text2).Shrink(0).SingleLine()
			if isBrowserRuntime() {
				badge(c, p, "网页版自动最新", p.Success, p.SuccessSoft)
				ui.Box(c).Grow(1)
			} else {
				if a.remote.checking {
					loadingSpinner(c, p.Accent, 14, "正在检查更新")
				}
				check := cloudSoftButton(c, p, "refresh-line", "检查更新", "立即从云端检查是否有新版本")
				if a.remote.checking {
					check = check.Disabled(true)
				}
				if check.Clicked() && !a.remote.checking {
					a.checkForUpdatesManual()
				}
				ui.Box(c).Grow(1)
				if a.remote.checkNote != "" {
					noteColor := p.Text3
					if strings.Contains(a.remote.checkNote, "失败") {
						noteColor = p.Danger
					} else if strings.Contains(a.remote.checkNote, "发现新版本") {
						noteColor = p.Accent
					}
					textT(c, a.remote.checkNote).FontSize(10).TextColor(noteColor).Shrink(0).SingleLine()
				}
			}
		})
		textT(c, about.Copyright).FontSize(10.2).TextColor(p.Text3).Wrap()
	})
	for _, contact := range about.Contacts {
		contact := contact
		a.remoteAboutContactCard(c, p, contact)
	}
}
