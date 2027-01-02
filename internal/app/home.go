package app

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// 工程导览台（前台首页）——参考 WPS 首页的信息架构：顶部品牌+搜索+登录，
// 左侧工作区导航，右侧白色圆角内容卡片；所有列表明确区分本地硬盘与云端备份。

const homeSidebarWidth float32 = 222

func accentInk(p palette) ui.Color {
	if p.Dark {
		return ui.Hex("#08130f")
	}
	return ui.Hex("#ffffff")
}

func homeMutedBG(p palette) ui.Color {
	if p.Dark {
		return p.Surface2
	}
	return ui.Hex("#f7faf8")
}

func homeMatchesQuery(query string, fields ...string) bool {
	q := strings.TrimSpace(query)
	if q == "" {
		return true
	}
	return searchTextMatchesQuery(strings.Join(fields, " "), q)
}

func homeClampPercent(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func homeProgressBar(c *ui.Context, p palette, ratio float32, fg ui.Color) ui.Element {
	ratio = homeClampPercent(ratio)
	outer := ui.Box(c).FillWidth().Height(6).Radius(3).Background(p.Surface3).Clip()
	outer.Children(func() {
		if ratio > 0 {
			if ratio < 2 {
				ratio = 2
			}
			ui.Box(c).WidthPercent(ratio).Height(6).Radius(3).Background(fg)
		}
	})
	return outer
}

// ---- Top bar ----

func (a *App) homeSearchBox(c *ui.Context, p palette, width float32) {
	box := ui.Row(c).Height(38).Padding(0, 11).Gap(7).Radius(10).
		Background(p.Surface2).Border(1, p.Border).AlignItems(ui.Center)
	if width > 0 {
		box = box.Width(width)
	} else {
		box = box.FillWidth()
	}
	box.Children(func() {
		ui.Icon(c, remixIcon("search-line")).FontSize(15).TextColor(p.Text3).Shrink(0)
		input := ui.TextInput(c, &a.home.query).Grow(1).Height(30).FontSize(12.3).
			Background(p.Surface2).Border(0, ui.RGBA(0, 0, 0, 0)).
			Label("搜索工程").Placeholder("搜索工程名称、芯片或路径…")
		_ = input
		if strings.TrimSpace(a.home.query) != "" {
			clear := ui.ButtonBase(c).Width(24).Height(24).Padding(0).Radius(12).AlignItems(ui.Center).Justify(ui.Center).
				Cursor(ui.CursorPointer).Tooltip("清空搜索").Label("清空搜索")
			clear = hoverBg(clear, p.Hover, 12)
			if clear.Clicked() {
				a.home.query = ""
				a.redraw()
			}
			clear = pressState(clear, clear.Pressed(), 0.04)
			clear.Children(func() {
				ui.Icon(c, remixIcon("close-line")).FontSize(12.5).TextColor(p.Text3)
			})
		}
	})
}

func (a *App) homeThemeButton(c *ui.Context, p palette) {
	iconName, tip := "sun-line", "切换浅色主题"
	if !a.themeDark {
		iconName, tip = "moon-line", "切换深色主题"
	}
	btn := iconOnlyButton(c, iconName, tip)
	if btn.Clicked() {
		a.themeDark = !a.themeDark
		a.redraw()
	}
}

func (a *App) homeLoginButton(c *ui.Context, compact bool) {
	label := "登录 / 注册"
	iconName := "shield-keyhole-line"
	b := primaryButtonT(c, "").Height(36).Padding(0, 14).Radius(18).Gap(6).FontSize(12.3).
		Cursor(ui.CursorPointer).Label("登录 / 注册")
	if compact {
		b = b.Padding(0, 10).Height(32).Radius(16).FontSize(11.5)
		label = "登录"
	}
	if b.Clicked() {
		a.openAuthDialog("login")
	}
	b.Children(func() {
		ui.Icon(c, remixIcon(iconName)).FontSize(14.5).Shrink(0)
		textT(c, label).FontSize(12.3).Bold().SingleLine()
	})
}

func (a *App) homeAccountButton(c *ui.Context, p palette, compact bool) {
	u := a.cloud.user
	btn := ui.ButtonBase(c).Height(40).Padding(3, 10, 3, 4).Gap(8).Radius(20).
		Background(p.Surface2).Border(1, p.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label("用户中心：" + cloudUserDisplayName(u)).Tooltip("打开用户中心")
	if compact {
		btn = ui.ButtonBase(c).Width(36).Height(36).Padding(2).Radius(18).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer).Label("用户中心").Tooltip("打开用户中心")
	}
	if btn.Hovered() {
		btn = btn.Background(p.Hover)
	}
	if btn.Clicked() {
		a.openUserCenter(cloudTabProfile)
	}
	btn.Children(func() {
		avatar := ui.Box(c).Width(28).Height(28).Radius(14).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
		avatar.Children(func() {
			textT(c, cloudInitial(u.Nickname, u.Email)).FontSize(12.5).Bold().TextColor(accentInk(p)).SingleLine()
		})
		if compact {
			return
		}
		ui.Column(c).Gap(0).Shrink(0).Children(func() {
			textT(c, fitRunes(cloudUserDisplayName(u), 12)).FontSize(11.8).Bold().TextColor(p.Text).SingleLine()
			ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("cloud-line")).FontSize(9.5).TextColor(p.Success).Shrink(0)
				textT(c, "云备份已开启").FontSize(9.2).TextColor(p.Text3).SingleLine()
			})
		})
		ui.Icon(c, remixIcon("arrow-down-s-line")).FontSize(13).TextColor(p.Text3).Shrink(0)
	})
	btn = colorsOnly(btn)
	_ = pressState(btn, btn.Pressed(), 0.035)
}

func (a *App) homeTopBar(c *ui.Context, p palette, winW float32) {
	ui.Row(c).FillWidth().Height(62).Shrink(0).Padding(0, 20).Gap(14).AlignItems(ui.Center).Background(p.Surface).Children(func() {
		// 品牌：与编辑器页眉保持同一规则——原生桌面由窗口标题栏承担，移动端隐藏，
		// 仅网页桌面端显示左上角 LOGO 与标题。
		if showBrandLockup(winW) {
			if brandLogo != nil {
				ui.Image(c, brandLogo).Width(32).Height(32).Shrink(0).Tooltip("TileMCU")
			} else {
				ui.Box(c).Width(32).Height(32).Radius(9).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					textT(c, "T").FontSize(16).Bold().TextColor(accentInk(p))
				})
			}
			ui.Column(c).Gap(0).Shrink(0).Children(func() {
				textT(c, "TileMCU").FontSize(16.5).Bold().TextColor(p.Text).SingleLine()
				textT(c, "嵌入式项目工作台").FontSize(9.5).TextColor(p.Text3).SingleLine()
			})
		}
		if winW >= 1020 {
			searchW := winW * 0.30
			if searchW < 280 {
				searchW = 280
			}
			if searchW > 460 {
				searchW = 460
			}
			ui.Box(c).Width(10).Shrink(0)
			a.homeSearchBox(c, p, searchW)
		}
		ui.Box(c).Grow(1)
		if winW >= 1020 {
			a.homeThemeButton(c, p)
			a.homeAnnouncementButton(c, p, false)
			help := iconOnlyButton(c, "question-line", "上手指南")
			if help.Clicked() {
				a.guideOpen = true
			}
			ui.Box(c).Width(2).Shrink(0)
		}
		if a.cloud.hasSession {
			a.homeAccountButton(c, p, false)
			// 退出登录保留在顶栏（仅退出会话，不注销账号）；设置页内改为“注销账号”。
			logout := iconOnlyButton(c, "arrow-go-back-line", "退出登录")
			if logout.Clicked() {
				a.logoutCloud()
			}
		} else {
			a.homeLoginButton(c, false)
		}
	})
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
}

// ---- Sidebar ----

func (a *App) homeNavItem(c *ui.Context, p palette, section, iconName, label, count string) {
	active := a.home.section == section
	btn := ui.ButtonBase(c).FillWidth().Height(38).Padding(0, 10).Gap(9).Radius(9).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("导航：" + label)
	if active {
		btn = btn.Background(p.AccentSoft)
	} else if btn.Hovered() {
		btn = btn.Background(p.Hover)
	}
	if btn.Clicked() {
		a.homeSelectSection(section)
	}
	btn.Children(func() {
		col := p.Text2
		if active {
			col = p.Accent
		}
		ui.Icon(c, remixIcon(iconName)).FontSize(16).TextColor(col).Shrink(0)
		textT(c, label).FontSize(12.4).Bold().TextColor(col).Grow(1).SingleLine()
		if strings.TrimSpace(count) != "" {
			textT(c, count).FontSize(10.2).TextColor(p.Text4).Shrink(0).SingleLine()
		}
	})
	btn = colorsOnly(btn)
	_ = pressState(btn, btn.Pressed(), 0.03)
}

func (a *App) homeSidebar(c *ui.Context, p palette) {
	ui.Column(c).Width(homeSidebarWidth).FillHeight().Padding(14, 13, 10, 13).Gap(9).Background(p.Surface).Children(func() {
		newBtn := primaryButtonT(c, "").FillWidth().Height(40).Radius(10).Gap(7).FontSize(12.8).
			Cursor(ui.CursorPointer).Label("新建工程")
		if newBtn.Clicked() {
			a.homeStartNew()
		}
		newBtn.Children(func() {
			ui.Icon(c, remixIcon("add-line")).FontSize(17).Shrink(0)
			textT(c, "新建工程").FontSize(12.8).Bold().SingleLine()
		})
		openBtn := buttonT(c, "").FillWidth().Height(38).Radius(10).Gap(7).FontSize(12.3).
			Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer).Label("打开工程")
		if openBtn.Hovered() {
			openBtn = openBtn.Background(p.Hover)
		}
		if openBtn.Clicked() {
			a.homeStartOpen()
		}
		openBtn.Children(func() {
			ui.Icon(c, remixIcon("folder-open-line")).FontSize(15.5).TextColor(p.Text2).Shrink(0)
			textT(c, "打开工程").FontSize(12.3).TextColor(p.Text2).SingleLine()
		})
		if a.home.hasActiveEditor && a.proj != nil {
			name := strings.TrimSpace(a.proj.Name)
			if name == "" {
				name = "未命名工程"
			}
			cont := ui.ButtonBase(c).FillWidth().Height(38).Padding(0, 10).Gap(7).Radius(10).
				Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.3)).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label("继续编辑当前工程").Tooltip("回到编辑器：" + a.proj.Name)
			if cont.Hovered() {
				cont = cont.Border(1, p.Accent)
			}
			if cont.Clicked() {
				a.enterEditor()
			}
			cont.Children(func() {
				ui.Icon(c, remixIcon("edit-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
				textT(c, "继续编辑 "+fitRunes(name, 8)).FontSize(11.8).Bold().TextColor(p.Accent).Grow(1).SingleLine()
				ui.Icon(c, remixIcon("arrow-right-s-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
			})
			cont = colorsOnly(cont)
			_ = pressState(cont, cont.Pressed(), 0.035)
		}

		ui.Row(c).FillWidth().Padding(7, 4, 0, 0).Children(func() {
			textT(c, "我的工程").FontSize(9.8).Bold().TextColor(p.Text4).LetterSpacing(0.7).SingleLine()
		})
		localCount := ""
		if n := len(a.recentProjects); n > 0 {
			localCount = fmt.Sprintf("%d", n)
		}
		cloudCount := ""
		if a.cloud.hasSession {
			if n := len(a.cloud.projects); n > 0 {
				cloudCount = fmt.Sprintf("%d", n)
			} else if a.cloud.projectsLoaded {
				cloudCount = "0"
			}
		}
		a.homeNavItem(c, p, homeSectionRecent, "history-line", "最近工程", "")
		a.homeNavItem(c, p, homeSectionLocal, "hard-drive-2-line", "本地工程", localCount)
		a.homeNavItem(c, p, homeSectionCloud, "cloud-line", "云端备份", cloudCount)
		inviteCount := ""
		if a.cloud.invite != nil && a.cloud.invite.RemainingUses > 0 {
			inviteCount = fmt.Sprintf("剩 %d 次", a.cloud.invite.RemainingUses)
		}
		a.homeNavItem(c, p, homeSectionInvite, "sparkling-line", "邀请好友", inviteCount)
		helpCount := ""
		if n := len(a.remote.config.Help.FAQs); n > 0 {
			helpCount = fmt.Sprintf("%d", n)
		}
		a.homeNavItem(c, p, homeSectionHelp, "question-line", "帮助与反馈", helpCount)

		ui.Box(c).Grow(1).FillWidth()

		// 未登录时只保留顶栏与内容区的登录入口，避免侧栏底部反复出现同一件事。
		if a.cloud.hasSession {
			card := ui.ButtonBase(c).FillWidth().Padding(10, 11).Radius(11).Gap(7).Column().
				AlignItems(ui.Start).Background(homeMutedBG(p)).Border(1, p.Border).
				Cursor(ui.CursorPointer).Label("工程备份份额").Tooltip("打开云端备份")
			if card.Hovered() {
				card = card.Background(p.Hover)
			}
			if card.Clicked() {
				a.openUserCenter(cloudTabCloud)
			}
			card.Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("cloud-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
					textT(c, "工程份额").FontSize(11.3).Bold().TextColor(p.Text).Grow(1).SingleLine()
					textT(c, "已开启").FontSize(9.6).TextColor(p.Success).SingleLine()
				})
				homeProgressBar(c, p, cloudProjectQuotaPercent(a.cloud.user), p.Accent)
				textT(c, fmt.Sprintf("%d / %d 个工程 · 剩余 %d 个", a.cloud.user.ProjectQuotaUsed, a.cloud.user.ProjectQuota, a.cloud.user.RemainingProjectSlots)).
					FontSize(9.8).TextColor(p.Text3).SingleLine()
			})
			card = colorsOnly(card)
			_ = pressState(card, card.Pressed(), 0.025)

			// 底部用户中心入口（仅已登录时显示）
			userBtn := ui.ButtonBase(c).FillWidth().Height(42).Padding(4, 8, 4, 4).Gap(8).Radius(10).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("用户中心")
			if userBtn.Hovered() {
				userBtn = userBtn.Background(p.Hover)
			}
			if userBtn.Clicked() {
				a.openUserCenter(cloudTabProfile)
			}
			userBtn.Children(func() {
				ui.Box(c).Width(30).Height(30).Radius(15).Background(p.Surface3).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					textT(c, cloudInitial(a.cloud.user.Nickname, a.cloud.user.Email)).FontSize(12).Bold().TextColor(p.Accent).SingleLine()
				})
				ui.Column(c).Grow(1).Gap(0).Children(func() {
					textT(c, fitRunes(cloudUserDisplayName(a.cloud.user), 11)).FontSize(11.7).Bold().TextColor(p.Text).SingleLine()
					textT(c, "用户中心与设置").FontSize(9.4).TextColor(p.Text3).SingleLine()
				})
				ui.Icon(c, remixIcon("arrow-right-s-line")).FontSize(14).TextColor(p.Text4).Shrink(0)
			})
			userBtn = colorsOnly(userBtn)
			_ = pressState(userBtn, userBtn.Pressed(), 0.025)
		}
	})
}

// ---- Main layout ----

func homeSectionMotionKey(section string, compact bool) string {
	mode := "desktop"
	if compact {
		mode = "compact"
	}
	return "home-section-" + mode + "-" + section
}

func (a *App) homeView(c *ui.Context, p palette, winW float32) {
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		a.homeTopBar(c, p, winW)
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			a.homeSidebar(c, p)
			ui.Box(c).Width(1).FillHeight().Shrink(0).Background(p.Border)
			ui.Column(c).Grow(1).FillHeight().Padding(14, 16, 16, 16).Children(func() {
				ui.Column(c).Grow(1).FillWidth().Background(p.Surface).Border(1, p.Border).
					Radius(16).Shadow(0, 4, 18, 0, ui.RGBA(0, 0, 0, 0.05)).Clip().
					Children(func() {
						motionPane(c, homeSectionMotionKey(a.home.section, false), func() {
							a.homeSectionContent(c, p, false)
						})
					})
			})
		})
	})
}

func (a *App) homeMobile(c *ui.Context, p palette, winW float32) {
	ui.Column(c).Grow(1).FillWidth().Background(p.Bg).Children(func() {
		// 顶部栏
		ui.Row(c).FillWidth().Height(52).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.Surface).Children(func() {
			// 移动端隐藏品牌 LOGO，把顶部空间留给公告、主题与账号入口。
			ui.Box(c).Grow(1)
			a.homeAnnouncementButton(c, p, true)
			a.homeThemeButton(c, p)
			if a.cloud.hasSession {
				a.homeAccountButton(c, p, true)
			} else {
				a.homeLoginButton(c, true)
			}
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
		// 搜索栏
		ui.Column(c).FillWidth().Shrink(0).Padding(8, 12, 8, 12).Background(p.Surface).Children(func() {
			a.homeSearchBox(c, p, 0)
		})
		// 新建 / 打开
		ui.Row(c).FillWidth().Shrink(0).Padding(4, 12, 8, 12).Gap(8).Children(func() {
			newBtn := primaryButtonT(c, "").Grow(1).Height(38).Radius(10).Gap(6).FontSize(12.3).Cursor(ui.CursorPointer).Label("新建工程")
			if newBtn.Clicked() {
				a.homeStartNew()
			}
			newBtn.Children(func() {
				ui.Icon(c, remixIcon("add-line")).FontSize(16)
				textT(c, "新建工程").FontSize(12.3).Bold().SingleLine()
			})
			openBtn := buttonT(c, "").Grow(1).Height(38).Radius(10).Gap(6).FontSize(12.3).
				Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer).Label("打开工程")
			if openBtn.Clicked() {
				a.homeStartOpen()
			}
			openBtn.Children(func() {
				ui.Icon(c, remixIcon("folder-open-line")).FontSize(15).TextColor(p.Text2)
				textT(c, "打开工程").FontSize(12.3).TextColor(p.Text2).SingleLine()
			})
		})
		if a.home.hasActiveEditor && a.proj != nil {
			ui.Column(c).FillWidth().Shrink(0).Padding(0, 12, 8, 12).Children(func() {
				name := strings.TrimSpace(a.proj.Name)
				if name == "" {
					name = "未命名工程"
				}
				cont := ui.ButtonBase(c).FillWidth().Height(34).Padding(0, 10).Gap(6).Radius(9).
					Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.3)).AlignItems(ui.Center).Justify(ui.Center).
					Cursor(ui.CursorPointer).Label("继续编辑当前工程")
				if cont.Clicked() {
					a.enterEditor()
				}
				cont.Children(func() {
					ui.Icon(c, remixIcon("edit-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
					textT(c, "继续编辑："+fitRunes(name, 18)).FontSize(11.6).Bold().TextColor(p.Accent).SingleLine()
				})
				cont = colorsOnly(cont)
				_ = pressState(cont, cont.Pressed(), 0.03)
			})
		}
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
		// 横向分区标签
		ui.Row(c).FillWidth().Shrink(0).Padding(6, 10).Gap(5).Background(p.Surface).Children(func() {
			tabs := []struct{ section, label, icon string }{
				{homeSectionRecent, "最近", "time-line"},
				{homeSectionCloud, "云端", "cloud-line"},
				{homeSectionLocal, "本地", "hard-drive-2-line"},
				{homeSectionInvite, "邀请", "qr-scan-line"},
				{homeSectionHelp, "帮助", "question-line"},
			}
			for _, tb := range tabs {
				tb := tb
				active := a.home.section == tb.section
				b := ui.ButtonBase(c).Grow(1).Height(34).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
					Cursor(ui.CursorPointer).Label("导航：" + tb.label)
				if active {
					b = b.Background(p.AccentSoft)
				} else {
					hoverBg(b, p.Hover, 8)
				}
				if b.Clicked() {
					a.homeSelectSection(tb.section)
				}
				b.Children(func() {
					col := p.Text2
					if active {
						col = p.Accent
					}
					ui.Icon(c, remixIcon(tb.icon)).FontSize(13.5).TextColor(col).Shrink(0)
					textT(c, tb.label).FontSize(11.8).Bold().TextColor(col).SingleLine()
				})
				b = colorsOnly(b)
				_ = pressState(b, b.Pressed(), 0.03)
			}
		})
		ui.Column(c).Grow(1).FillWidth().Padding(8, 10, 10, 10).Children(func() {
			ui.Column(c).Grow(1).FillWidth().Background(p.Surface).Border(1, p.Border).Radius(14).Clip().Children(func() {
				motionPane(c, homeSectionMotionKey(a.home.section, true), func() {
					a.homeSectionContent(c, p, true)
				})
			})
		})
	})
}

func (a *App) homeSectionContent(c *ui.Context, p palette, compact bool) {
	switch a.home.section {
	case homeSectionCloud:
		a.homeCloudContent(c, p, compact)
	case homeSectionLocal:
		a.homeLocalContent(c, p, compact)
	case homeSectionInvite:
		a.homeInviteContent(c, p, compact)
	case homeSectionHelp:
		a.homeHelpContent(c, p, compact)
	default:
		a.homeRecentContent(c, p, compact)
	}
}

func (a *App) homeHelpContent(c *ui.Context, p palette, compact bool) {
	actions := func() {
		if a.cloud.hasSession {
			refresh := iconOnlyButton(c, "refresh-line", "刷新反馈")
			if refresh.Clicked() {
				a.loadFeedbackAsync()
			}
		}
	}
	a.homeSectionHeader(c, p, compact, "帮助与反馈", "常见问题与意见反馈。", actions)
	a.homeScrollColumn(c, p, compact, func() {
		a.cloudCenterFeedbackTab(c, p)
	})
}

func (a *App) homeSectionHeader(c *ui.Context, p palette, compact bool, title, subtitle string, actions func()) {
	row := ui.Row(c).FillWidth().Shrink(0).Gap(12).AlignItems(ui.Center)
	if compact {
		row = row.Padding(12, 14, 6, 14)
	} else {
		row = row.Padding(16, 22, 10, 22)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			titleSize := float32(21)
			subSize := float32(11.3)
			if compact {
				titleSize = 17
				subSize = 10.8
			}
			textT(c, title).FontSize(titleSize).Bold().TextColor(p.Text).SingleLine()
			if subtitle != "" {
				textT(c, subtitle).FontSize(subSize).TextColor(p.Text3).Wrap()
			}
		})
		if actions != nil {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Shrink(0).Children(actions)
		}
	})
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
}

func (a *App) homeScrollColumn(c *ui.Context, p palette, compact bool, children func()) {
	pad := [4]float32{18, 22, 20, 22}
	if compact {
		pad = [4]float32{12, 14, 16, 14}
	}
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(pad[0], pad[1], pad[2], pad[3]).Gap(11).Children(children)
	})
}

func (a *App) homeEmptyState(c *ui.Context, p palette, iconName, title, desc string, actions func()) {
	ui.Column(c).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Padding(34, 18, 40, 18).Gap(10).Children(func() {
		ui.Row(c).Width(68).Height(68).Radius(34).Background(p.Surface2).Border(1, p.Border).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, remixIcon(iconName)).FontSize(30).TextColor(p.Accent)
		})
		textT(c, title).FontSize(15.5).Bold().TextColor(p.Text).SingleLine()
		if desc != "" {
			ui.Box(c).MaxWidth(440).Children(func() {
				textT(c, desc).FontSize(11.5).TextColor(p.Text3).Wrap()
			})
		}
		if actions != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 0, 0, 0).Children(actions)
		}
	})
}

// ---- Recent projects section ----

type homeProjectItem struct {
	kind   string // "local" or "cloud"
	local  *RecentProjectEntry
	cloud  *CloudProject
	linked *CloudProject
	when   string
}

func (a *App) cloudLinkForRecentEntry(e RecentProjectEntry) (cloudProjectLink, bool) {
	if a.cloud.links == nil {
		return cloudProjectLink{}, false
	}
	if isBrowserRuntime() || strings.HasPrefix(e.Path, browserRecentProjectPathPref) {
		id := strings.TrimPrefix(e.Path, browserRecentProjectPathPref)
		link, ok := a.cloud.links["browser:"+id]
		return link, ok
	}
	key := "path:" + strings.ToLower(normalizeRecentPath(e.Path))
	link, ok := a.cloud.links[key]
	return link, ok
}

func parseCloudTimeSafe(iso string) time.Time {
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(iso)); err == nil {
		return t
	}
	return time.Time{}
}

func (a *App) homeRecentItems(query string) []homeProjectItem {
	cloudByID := map[string]CloudProject{}
	if a.cloud.hasSession {
		for _, cp := range a.cloud.projects {
			cloudByID[cp.ProjectID] = cp
		}
	}
	items := make([]homeProjectItem, 0, len(a.recentProjects)+len(a.cloud.projects))
	usedCloud := map[string]bool{}
	for i := range a.recentProjects {
		e := a.recentProjects[i]
		var linked *CloudProject
		if link, ok := a.cloudLinkForRecentEntry(e); ok {
			if cp, exists := cloudByID[link.ProjectID]; exists {
				cpCopy := cp
				linked = &cpCopy
				usedCloud[cp.ProjectID] = true
			}
		}
		if !homeMatchesQuery(query, e.Name, e.Chip, e.Path) {
			continue
		}
		entryCopy := e
		items = append(items, homeProjectItem{
			kind:   "local",
			local:  &entryCopy,
			linked: linked,
			when:   e.OpenedAt,
		})
	}
	if a.cloud.hasSession {
		for i := range a.cloud.projects {
			cp := a.cloud.projects[i]
			if usedCloud[cp.ProjectID] {
				continue
			}
			if !homeMatchesQuery(query, cp.Name, cp.Chip, cp.ProjectID, cp.Description) {
				continue
			}
			cpCopy := cp
			items = append(items, homeProjectItem{
				kind:  "cloud",
				cloud: &cpCopy,
				when:  cp.UpdatedAt,
			})
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		ti, tj := parseCloudTimeSafe(items[i].when), parseCloudTimeSafe(items[j].when)
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return items[i].when > items[j].when
	})
	return items
}

func projectLatestVersionName(p CloudProject) string {
	if len(p.Versions) == 0 {
		return "尚无备份"
	}
	for _, v := range p.Versions {
		if v.VersionID == p.LatestVersionID {
			return versionDisplayName(v)
		}
	}
	return versionDisplayName(p.Versions[len(p.Versions)-1])
}

func versionDisplayName(v CloudVersion) string {
	if l := strings.TrimSpace(v.Label); l != "" {
		return l
	}
	return formatCloudTime(v.CreatedAt)
}

func (a *App) localProjectRow(c *ui.Context, p palette, e RecentProjectEntry, compact bool) {
	var linked *CloudProject
	if a.cloud.hasSession {
		if link, ok := a.cloudLinkForRecentEntry(e); ok {
			for i := range a.cloud.projects {
				if a.cloud.projects[i].ProjectID == link.ProjectID {
					cp := a.cloud.projects[i]
					linked = &cp
					break
				}
			}
		}
	}
	row := ui.Row(c).FillWidth().Padding(11, 13).Gap(11).Radius(12).
		Background(homeMutedBG(p)).Border(1, p.Border).AlignItems(ui.Center)
	row = hoverBg(row, p.Hover, 12)
	row.Children(func() {
		ui.Box(c).Width(42).Height(42).Radius(11).Background(p.Surface3).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon("hard-drive-2-line")).FontSize(20).TextColor(p.Text2)
		})
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				searchHighlightElement(c, p, fitRunes(e.Name, 34), a.home.query, 13.2, p.Text, true).SingleLine().Tooltip(e.Name)
				if strings.TrimSpace(e.Chip) != "" {
					iconBadge(c, "cpu-line", e.Chip, p.Text2, p.Surface3)
				}
				iconBadge(c, "hard-drive-2-line", "本地", p.Text3, p.Surface3)
				if linked != nil {
					iconBadge(c, "cloud-line", "已云备份", p.Success, p.SuccessSoft)
				}
			})
			sub := fmt.Sprintf("%d 个代码块 · 上次打开 %s", e.Blocks, formatCloudRelative(e.OpenedAt))
			if linked != nil {
				sub += " · 云端 " + fmt.Sprintf("%d 个版本", linked.VersionCount)
			}
			if compact {
				textT(c, fmt.Sprintf("%d 个代码块 · %s", e.Blocks, formatCloudRelative(e.OpenedAt))).
					FontSize(10.4).TextColor(p.Text3).SingleLine()
			} else {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					textT(c, sub).FontSize(10.6).TextColor(p.Text3).SingleLine().Tooltip(e.Path)
					if !isBrowserRuntime() && strings.TrimSpace(e.Path) != "" {
						textT(c, fitRunes(e.Path, 46)).FontSize(10.1).TextColor(p.Text4).SingleLine().Tooltip(e.Path)
					}
				})
			}
		})
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
			open := primaryIconButton(c, "folder-open-line", "打开", "打开此工程")
			if open.Clicked() {
				entry := e
				a.guardUnsaved("打开工程「"+e.Name+"」（会替换当前工程）", func() {
					a.openRecentProject(entry)
				})
			}
			remove := iconOnlyButton(c, "close-line", "从最近列表隐藏（不会删除工程）")
			if remove.Clicked() {
				a.removeRecentProject(e.Path)
			}
		})
	})
}

func (a *App) homeRecentContent(c *ui.Context, p palette, compact bool) {
	actions := func() {
		refresh := iconOnlyButton(c, "refresh-line", "刷新工程列表")
		if refresh.Clicked() {
			a.reloadRecentProjects()
			if a.cloud.hasSession {
				a.refreshCloudAsync(false)
			}
			a.redraw()
		}
		newBtn := iconButtonCompact(c, "add-line", "新建工程", "从模板新建工程")
		if newBtn.Clicked() {
			a.homeStartNew()
		}
		jlcBtn := iconButtonCompact(c, "cpu-line", "导入EDA", "解析嘉立创EDA .eprj3 / 标准版 JSON 或 KiCad .kicad_sch 工程并生成初始化积木")
		if jlcBtn.Clicked() {
			a.startJLCImport()
		}
	}
	a.homeSectionHeader(c, p, compact, "最近工程", "继续上次的工作，或新建一个工程。", actions)
	a.homeScrollColumn(c, p, compact, func() {
		// 未登录：云备份引导横幅
		if !a.cloud.hasSession {
			banner := ui.Row(c).FillWidth().Padding(14, 16).Gap(13).Radius(13).
				Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.22)).AlignItems(ui.Center)
			banner.Children(func() {
				ui.Box(c).Width(42).Height(42).Radius(12).Background(p.Surface).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon("cloud-line")).FontSize(21).TextColor(p.Accent)
				})
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					textT(c, "开启云备份，让工程跟着你走").FontSize(13.2).Bold().TextColor(p.Text).SingleLine()
					textT(c, "登录后自动同步工程与历史版本，换设备也能接着做。").FontSize(10.9).TextColor(p.Text3).Wrap()
				})
				login := primaryIconButton(c, "shield-keyhole-line", "登录 / 注册", "登录或注册 TileMCU 账号")
				if login.Clicked() {
					a.openAuthDialog("login")
				}
			})
		} else if a.cloud.projectsError != "" {
			a.homeErrorStrip(c, p, a.cloud.projectsError, func() { a.refreshCloudAsync(true) })
		}

		items := a.homeRecentItems(a.home.query)
		if len(items) == 0 {
			if strings.TrimSpace(a.home.query) != "" {
				a.homeEmptyState(c, p, "search-line", "没有找到匹配的工程",
					"换个关键词试试，或清空搜索查看全部最近工程。",
					func() {
						clear := iconButton(c, "close-line", "清空搜索", "清空搜索关键词")
						if clear.Clicked() {
							a.home.query = ""
							a.redraw()
						}
					})
			} else {
				a.homeEmptyState(c, p, "folder-open-line", "暂无打开记录",
					"新建工程或打开本地文件，打开过的工程会显示在这里。",
					func() {
						newBtn := primaryIconButton(c, "add-line", "新建工程", "从模板新建工程")
						if newBtn.Clicked() {
							a.homeStartNew()
						}
						openBtn := iconButton(c, "folder-open-line", "打开工程", "打开本地工程")
						if openBtn.Clicked() {
							a.homeStartOpen()
						}
					})
			}
			return
		}
		if !compact {
			textT(c, fmt.Sprintf("共 %d 个工程", len(items))).FontSize(10.6).TextColor(p.Text4).SingleLine()
		}
		for _, it := range items {
			item := it
			if item.kind == "local" && item.local != nil {
				a.localProjectRow(c, p, *item.local, compact)
				continue
			}
			if item.cloud != nil {
				a.homeRecentCloudRow(c, p, *item.cloud, compact)
			}
		}
		if a.home.query != "" {
			textT(c, fmt.Sprintf("当前搜索：「%s」 · 共 %d 个结果", a.home.query, len(items))).FontSize(10.4).TextColor(p.Text4).SingleLine()
		}
	})
}

func (a *App) homeRecentCloudRow(c *ui.Context, p palette, cp CloudProject, compact bool) {
	row := ui.Row(c).FillWidth().Padding(11, 13).Gap(11).Radius(12).
		Background(homeMutedBG(p)).Border(1, p.Border).AlignItems(ui.Center)
	row = hoverBg(row, p.Hover, 12)
	row.Children(func() {
		ui.Box(c).Width(42).Height(42).Radius(11).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon("cloud-line")).FontSize(20).TextColor(p.Accent)
		})
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				searchHighlightElement(c, p, fitRunes(cp.Name, 34), a.home.query, 13.2, p.Text, true).SingleLine().Tooltip(cp.Name)
				if strings.TrimSpace(cp.Chip) != "" {
					iconBadge(c, "cpu-line", cp.Chip, p.Text2, p.Surface3)
				}
				iconBadge(c, "cloud-line", "云端", p.Accent, p.AccentSoft)
			})
			sub := fmt.Sprintf("最近更新 %s · %d 个备份版本 · %s", formatCloudRelative(cp.UpdatedAt), cp.VersionCount, formatFileSize(cp.TotalBytes))
			if compact {
				sub = fmt.Sprintf("%d 个版本 · %s", cp.VersionCount, formatCloudRelative(cp.UpdatedAt))
			}
			textT(c, sub).FontSize(10.6).TextColor(p.Text3).SingleLine().Tooltip(cp.ProjectID)
		})
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
			latest, ok := cloudLatestVersion(cp)
			if ok {
				if a.cloud.restoringID == latest.VersionID {
					loadingSpinner(c, p.Accent, 15, "正在恢复云端工程")
				} else {
					restore := primaryIconButton(c, "file-download-line", "恢复", "恢复最新云端版本到编辑器")
					if restore.Clicked() {
						a.requestRestoreCloudBackup(cp, latest)
					}
				}
			}
			more := iconOnlyButton(c, "more-2-line", "查看云端版本")
			if more.Clicked() {
				a.openUserCenter(cloudTabCloud)
				if a.cloud.expandedProjects == nil {
					a.cloud.expandedProjects = map[string]bool{}
				}
				a.cloud.expandedProjects[cp.ProjectID] = true
				a.redraw()
			}
		})
	})
}

func cloudLatestVersion(p CloudProject) (CloudVersion, bool) {
	if len(p.Versions) == 0 {
		return CloudVersion{}, false
	}
	for _, v := range p.Versions {
		if v.VersionID == p.LatestVersionID {
			return v, true
		}
	}
	return p.Versions[len(p.Versions)-1], true
}

func (a *App) homeErrorStrip(c *ui.Context, p palette, msg string, retry func()) {
	strip := ui.Row(c).FillWidth().Padding(9, 12).Gap(8).Radius(9).
		Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.35)).AlignItems(ui.Center)
	strip.Children(func() {
		ui.Icon(c, remixIcon("error-warning-line")).FontSize(15).TextColor(p.Danger).Shrink(0)
		textT(c, msg).FontSize(11).TextColor(p.Text).Grow(1).Wrap()
		if retry != nil {
			btn := iconButtonSmall(c, "refresh-line", "重试", "重新加载")
			if btn.Clicked() {
				retry()
			}
		}
	})
}

func (a *App) homeInfoStrip(c *ui.Context, p palette, iconName, msg string, fg, bg ui.Color) {
	strip := ui.Row(c).FillWidth().Padding(9, 12).Gap(8).Radius(9).
		Background(bg).Border(1, alphaColor(fg, 0.28)).AlignItems(ui.Center)
	strip.Children(func() {
		ui.Icon(c, remixIcon(iconName)).FontSize(15).TextColor(fg).Shrink(0)
		textT(c, msg).FontSize(11).TextColor(p.Text).Grow(1).Wrap()
	})
}

// ---- Local projects section ----

func (a *App) homeLocalContent(c *ui.Context, p palette, compact bool) {
	actions := func() {
		openBtn := primaryIconButton(c, "folder-open-line", "打开本地工程", "打开 .tilemcu 文件")
		if openBtn.Clicked() {
			a.homeStartOpen()
		}
		if !compact {
			refresh := iconOnlyButton(c, "refresh-line", "刷新本地工程列表")
			if refresh.Clicked() {
				a.reloadRecentProjects()
				a.redraw()
			}
		}
	}
	a.homeSectionHeader(c, p, compact, "本地工程", "保存在这台设备上的工程文件。", actions)
	a.homeScrollColumn(c, p, compact, func() {
		q := a.home.query
		list := make([]RecentProjectEntry, 0, len(a.recentProjects))
		for _, e := range a.recentProjects {
			if homeMatchesQuery(q, e.Name, e.Chip, e.Path) {
				list = append(list, e)
			}
		}
		if len(list) == 0 {
			if strings.TrimSpace(q) != "" {
				a.homeEmptyState(c, p, "search-line", "本地工程中没有匹配项", "可以切换到「云端备份」或「最近工程」继续搜索。", nil)
			} else {
				a.homeEmptyState(c, p, "hard-drive-2-line", "还没有本地工程记录",
					"打开或新建工程，保存到本地后会显示在这里。",
					func() {
						openBtn := primaryIconButton(c, "folder-open-line", "打开本地工程", "打开 .tilemcu 文件")
						if openBtn.Clicked() {
							a.homeStartOpen()
						}
						newBtn := iconButton(c, "add-line", "从模板新建", "从模板新建工程")
						if newBtn.Clicked() {
							a.homeStartNew()
						}
					})
			}
			return
		}
		for _, e := range list {
			a.localProjectRow(c, p, e, compact)
		}
		if !isBrowserRuntime() {
			textT(c, "从最近列表移除记录，不会删除本地文件。").FontSize(10.4).TextColor(p.Text4).Wrap()
		}
	})
}

// ---- Cloud backup section ----

func cloudStatCard(c *ui.Context, p palette, iconName, label, value, sub string, ratio float32, showBar bool) {
	card := ui.Column(c).Grow(1).Padding(11, 13).Gap(5).Radius(11).
		Background(homeMutedBG(p)).Border(1, p.Border)
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon(iconName)).FontSize(14).TextColor(p.Accent).Shrink(0)
			textT(c, label).FontSize(10.5).TextColor(p.Text3).SingleLine()
		})
		textT(c, value).FontSize(16.5).Bold().TextColor(p.Text).SingleLine().Tooltip(value)
		if showBar {
			homeProgressBar(c, p, ratio, p.Accent)
		}
		if sub != "" {
			textT(c, sub).FontSize(9.8).TextColor(p.Text3).SingleLine().Tooltip(sub)
		}
	})
}

func (a *App) cloudStatsRow(c *ui.Context, p palette) {
	u := a.cloud.user
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			cloudStatCard(c, p, "stack-line", "工程份额", fmt.Sprintf("%d / %d", u.ProjectQuotaUsed, u.ProjectQuota),
				fmt.Sprintf("剩余 %d 个 · 回收站 %d 个", u.RemainingProjectSlots, u.TrashProjectCount), cloudProjectQuotaPercent(u), true)
			cloudStatCard(c, p, "cloud-line", "云端工程", fmt.Sprintf("%d 个", u.ProjectCount), "", 0, false)
			cloudStatCard(c, p, "history-line", "备份版本", fmt.Sprintf("%d 个", u.BackupCount),
				fmt.Sprintf("共占用 %s", formatFileSize(u.UsedBytes)), 0, false)
		})
		threshold := float32(a.remoteBackupPolicy().QuotaWarnPercent)
		if threshold <= 0 {
			threshold = 80
		}
		projectPct := cloudProjectQuotaPercent(u)
		projectFull := u.ProjectQuotaUsed >= u.ProjectQuota
		if projectFull || u.ProjectQuotaWarning == "full" {
			quotaMsg := fmt.Sprintf("工程备份份额已用完（%d / %d）：新建或备份新工程会失败。邀请好友可获得更多份额，或到回收站彻底删除不再需要的旧工程。", u.ProjectQuotaUsed, u.ProjectQuota)
			if u.ProjectQuota <= 0 {
				quotaMsg = "当前没有云端工程份额（0 / 0）：使用邀请码注册可获得工程份额；也可以邀请好友注册，或到回收站彻底删除不再需要的旧工程。"
			}
			ui.Row(c).FillWidth().Padding(8, 10).Gap(7).Radius(8).Background(p.DangerSoft).
				Border(1, alphaColor(p.Danger, 0.4)).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Danger).Shrink(0)
				textT(c, quotaMsg).
					FontSize(10.4).TextColor(p.Text).Grow(1).Wrap()
			})
		} else if u.ProjectQuotaWarning == "critical" || u.ProjectQuotaWarning == "warning" || projectPct >= threshold {
			ui.Row(c).FillWidth().Padding(8, 10).Gap(7).Radius(8).Background(p.WarnSoft).
				Border(1, alphaColor(p.Warn, 0.35)).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Warn).Shrink(0)
				textT(c, fmt.Sprintf("工程份额已使用 %.0f%%（%d / %d），邀请好友注册可增加工程备份份额。", projectPct, u.ProjectQuotaUsed, u.ProjectQuota)).
					FontSize(10.4).TextColor(p.Text).Grow(1).Wrap()
			})
		} else if u.QuotaWarning == "full" || cloudQuotaPercent(u) >= 99.5 {
			ui.Row(c).FillWidth().Padding(8, 10).Gap(7).Radius(8).Background(p.DangerSoft).
				Border(1, alphaColor(p.Danger, 0.4)).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Danger).Shrink(0)
				textT(c, "云端存储空间已达物理上限：新备份会上传失败，请清理部分历史版本或联系管理员。").FontSize(10.4).TextColor(p.Text).Grow(1).Wrap()
			})
		}
	})
}

func (a *App) cloudBackupActionButton(c *ui.Context, p palette, compact bool) {
	if !a.cloudHasBackupSource() {
		return
	}
	if a.cloud.backupBusy {
		row := ui.Row(c).Height(30).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			loadingSpinner(c, p.Accent, 14, "正在备份到云端")
			textT(c, "正在备份…").FontSize(11).TextColor(p.Accent).SingleLine()
		})
		_ = row
		return
	}
	label := "备份当前工程"
	if compact {
		label = "备份"
	}
	btn := primaryIconButton(c, "cloud-line", label, "把当前工程备份到云端")
	if btn.Clicked() {
		a.backupCurrentProjectToCloud(false)
	}
}

func (a *App) homeCloudContent(c *ui.Context, p palette, compact bool) {
	actions := func() {
		if a.cloud.hasSession {
			a.cloudBackupActionButton(c, p, compact)
		}
		refresh := iconOnlyButton(c, "refresh-line", "刷新云端工程")
		if refresh.Clicked() {
			if a.cloud.hasSession {
				a.refreshCloudAsync(true)
			}
			a.redraw()
		}
	}
	a.homeSectionHeader(c, p, compact, "云端备份", "工程与历史版本自动同步，换设备也能继续。", actions)
	a.homeScrollColumn(c, p, compact, func() {
		if !a.cloud.hasSession {
			a.cloudFeatureCards(c, p, compact)
			a.homeEmptyState(c, p, "cloud-line", "登录后开启云备份",
				"工程保存后自动同步到云端，保留历史版本，换设备也能接着做。",
				func() {
					login := primaryIconButton(c, "shield-keyhole-line", "登录", "登录已有账号")
					if login.Clicked() {
						a.openAuthDialog("login")
					}
					reg := iconButton(c, "add-line", "注册新账号", "注册 TileMCU 账号")
					if reg.Clicked() {
						a.openAuthDialog("register")
					}
				})
			return
		}
		a.cloudStatsRow(c, p)
		// 自动备份开关
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			cb := checkboxT(c, &a.cloud.autoBackup, "保存时自动备份到云端")
			cb.FontSize(11).OnChange(func() {
				a.saveCloudLinks()
				a.redraw()
			})
			ui.Box(c).Grow(1)
			if a.cloud.backupMsg != "" && !a.cloud.backupBusy {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("check-line")).FontSize(12.5).TextColor(p.Success).Shrink(0)
					textT(c, a.cloud.backupMsg).FontSize(10.4).TextColor(p.Success).SingleLine()
				})
			}
		})
		if a.cloud.backupBusy {
			a.cloudBackupProgressStrip(c, p)
		}
		if a.cloud.backupConflict {
			strip := ui.Row(c).FillWidth().Padding(10, 12).Gap(8).Radius(10).
				Background(p.WarnSoft).Border(1, alphaColor(p.Warn, 0.4)).AlignItems(ui.Center)
			strip.Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(15).TextColor(p.Warn).Shrink(0)
				textT(c, a.cloud.backupError).FontSize(10.9).TextColor(p.Text).Grow(1).Wrap()
				overwrite := iconButtonSmall(c, "cloud-line", "强制覆盖", "忽略版本冲突，用当前工程覆盖云端最新版本")
				if overwrite.Clicked() {
					a.backupCurrentProjectToCloud(true)
				}
			})
		} else if a.cloud.backupError != "" {
			a.homeErrorStrip(c, p, a.cloud.backupError, nil)
		}
		if a.cloud.refreshError != "" {
			a.homeErrorStrip(c, p, a.cloud.refreshError, func() { a.refreshCloudAsync(true) })
		}
		if a.cloud.projectsError != "" {
			a.homeErrorStrip(c, p, a.cloud.projectsError, func() { a.refreshCloudAsync(true) })
		}
		if a.cloud.projectsLoading && !a.cloud.projectsLoaded {
			ui.Row(c).FillWidth().Padding(24, 0).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				loadingSpinner(c, p.Accent, 18, "正在加载云端工程")
				textT(c, "正在加载云端工程…").FontSize(11.5).TextColor(p.Text3).SingleLine()
			})
			return
		}
		if len(a.cloud.projects) == 0 {
			desc := "还没有云端工程。打开或新建一个工程后，点击「备份当前工程」。"
			if a.cloud.projectsLoaded {
				desc = "云端空间还是空的。打开或新建一个工程后，点击「备份当前工程」。"
			}
			a.homeEmptyState(c, p, "cloud-line", "暂无云端工程", desc,
				func() {
					if a.cloudHasBackupSource() {
						backup := primaryIconButton(c, "cloud-line", "备份当前工程", "把当前工程备份到云端")
						if backup.Clicked() {
							a.backupCurrentProjectToCloud(false)
						}
					}
					openBtn := iconButton(c, "folder-open-line", "打开本地工程", "打开本地工程")
					if openBtn.Clicked() {
						a.homeStartOpen()
					}
					newBtn := iconButton(c, "add-line", "新建工程", "从模板新建工程")
					if newBtn.Clicked() {
						a.homeStartNew()
					}
				})
			return
		}
		for _, cp := range a.cloud.projects {
			a.homeCloudProjectCard(c, p, cp, compact)
		}
	})
}

func (a *App) cloudFeatureCards(c *ui.Context, p palette, compact bool) {
	if compact {
		return
	}
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		features := []struct{ icon, title, desc string }{
			{"save-line", "自动云备份", "保存后自动上传，无需手动传文件。"},
			{"history-line", "多版本历史", "每次备份保留一个版本，随时恢复。"},
			{"smartphone-line", "跨设备继续", "在其他设备登录，恢复后接着做。"},
		}
		for _, f := range features {
			f := f
			card := ui.Column(c).Grow(1).Padding(12, 13).Gap(5).Radius(11).
				Background(homeMutedBG(p)).Border(1, p.Border)
			card.Children(func() {
				ui.Box(c).Width(32).Height(32).Radius(9).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, remixIcon(f.icon)).FontSize(16).TextColor(p.Accent)
				})
				textT(c, f.title).FontSize(12).Bold().TextColor(p.Text).SingleLine()
				textT(c, f.desc).FontSize(10.3).TextColor(p.Text3).Wrap()
			})
		}
	})
}

func (a *App) cloudBackupProgressStrip(c *ui.Context, p palette) {
	strip := ui.Row(c).FillWidth().Padding(9, 12).Gap(8).Radius(9).
		Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.25)).AlignItems(ui.Center)
	strip.Children(func() {
		loadingSpinner(c, p.Accent, 15, "正在备份当前工程到云端")
		textT(c, "正在备份当前工程到云端…").FontSize(11.2).TextColor(p.Accent).Grow(1).SingleLine()
	})
}

func (a *App) homeCloudProjectCard(c *ui.Context, p palette, cp CloudProject, compact bool) {
	expanded := a.cloud.expandedProjects != nil && a.cloud.expandedProjects[cp.ProjectID]
	card := ui.Column(c).FillWidth().Background(homeMutedBG(p)).Border(1, p.Border).Radius(12).Clip()
	card.Children(func() {
		row := ui.Row(c).FillWidth().Padding(11, 13).Gap(11).AlignItems(ui.Center)
		row = hoverBg(row, p.Surface3, 0)
		row.Children(func() {
			ui.Box(c).Width(42).Height(42).Radius(11).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("cloud-line")).FontSize(20).TextColor(p.Accent)
			})
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					searchHighlightElement(c, p, fitRunes(cp.Name, 32), a.home.query, 13.2, p.Text, true).SingleLine().Tooltip(cp.Name)
					if strings.TrimSpace(cp.Chip) != "" {
						iconBadge(c, "cpu-line", cp.Chip, p.Text2, p.Surface3)
					}
					iconBadge(c, "cloud-line", "云端", p.Accent, p.AccentSoft)
				})
				sub := fmt.Sprintf("%d 个版本 · 最近更新 %s · 占用 %s", cp.VersionCount, formatCloudRelative(cp.UpdatedAt), formatFileSize(cp.TotalBytes))
				textT(c, sub).FontSize(10.5).TextColor(p.Text3).SingleLine().Tooltip(cp.ProjectID)
				if !compact && strings.TrimSpace(cp.Description) != "" {
					searchHighlightElement(c, p, fitRunes(cp.Description, 56), a.home.query, 10.2, p.Text4, false).SingleLine().Tooltip(cp.Description)
				}
			})
			ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
				latest, ok := cloudLatestVersion(cp)
				if ok {
					if a.cloud.restoringID == latest.VersionID {
						row := ui.Row(c).Gap(5).AlignItems(ui.Center).Padding(0, 6).Children(func() {
							loadingSpinner(c, p.Accent, 14, "正在恢复云端版本")
							textT(c, "恢复中…").FontSize(11).TextColor(p.Accent).SingleLine()
						})
						_ = row
					} else {
						restore := primaryIconButton(c, "file-download-line", "恢复", "恢复最新云端版本（"+projectLatestVersionName(cp)+"）")
						if restore.Clicked() {
							a.requestRestoreCloudBackup(cp, latest)
						}
					}
				}
				toggle := iconButtonCompact(c, "history-line", fmt.Sprintf("版本 %d", cp.VersionCount), "查看或收起备份版本")
				if toggle.Clicked() {
					if a.cloud.expandedProjects == nil {
						a.cloud.expandedProjects = map[string]bool{}
					}
					a.cloud.expandedProjects[cp.ProjectID] = !expanded
					a.redraw()
				}
				if a.cloud.deletingID == cp.ProjectID {
					loadingSpinner(c, p.Danger, 14, "正在删除云端工程")
				} else {
					del := iconOnlyButton(c, "delete-bin-line", "删除云端工程")
					if del.Clicked() {
						a.confirmDeleteCloudProject(cp)
					}
				}
			})
		})
		if expanded {
			ui.Box(c).FillWidth().Height(1).Background(p.Border)
			ui.Column(c).FillWidth().Padding(8, 12, 10, 12).Gap(6).Background(p.Surface).Children(func() {
				if cp.TrashVersionCount > 0 {
					textT(c, fmt.Sprintf("回收站中还有 %d 个已删除版本（%s），可在用户中心 → 回收站恢复。", cp.TrashVersionCount, formatFileSize(cp.TrashBytes))).
						FontSize(9.8).TextColor(p.Text4).Wrap()
				}
				if len(a.cloud.compareFromID) > 0 || a.cloud.compareToID != "" {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("git-compare-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
						hint := "选择两个版本进行对比：点击版本右侧的「对比」按钮。"
						if a.cloud.compareFromID != "" && a.cloud.compareToID != "" {
							hint = "正在对比所选两个版本。"
						} else if a.cloud.compareFromID != "" {
							hint = "已选择基准版本，再选一个版本进行对比。"
						}
						textT(c, hint).FontSize(9.8).TextColor(p.Text3).Grow(1).Wrap()
						clear := iconButtonSmall(c, "close-line", "取消对比", "清除版本对比选择")
						if clear.Clicked() {
							a.cloud.compareFromID = ""
							a.cloud.compareToID = ""
							a.cloud.diffData = nil
							a.cloud.diffError = ""
							a.redraw()
						}
					})
				}
				if len(cp.Versions) == 0 {
					textT(c, "这个云端工程还没有备份版本。").FontSize(10.8).TextColor(p.Text3).SingleLine()
					return
				}
				versions := make([]CloudVersion, 0, len(cp.Versions))
				for i := len(cp.Versions) - 1; i >= 0; i-- {
					versions = append(versions, cp.Versions[i])
				}
				for _, v := range versions {
					v := v
					selectedFrom := a.cloud.compareFromID == v.VersionID
					selectedTo := a.cloud.compareToID == v.VersionID
					vr := ui.Row(c).FillWidth().Padding(7, 9).Gap(8).Radius(8).Background(homeMutedBG(p)).AlignItems(ui.Center)
					if selectedFrom || selectedTo {
						vr = vr.Background(p.AccentSoft)
					}
					vr.Children(func() {
						ui.Icon(c, remixIcon("history-line")).FontSize(14).TextColor(p.Text3).Shrink(0)
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								textT(c, fitRunes(versionDisplayName(v), 28)).FontSize(11.4).Bold().TextColor(p.Text).SingleLine()
								if v.VersionID == cp.LatestVersionID {
									iconBadge(c, "check-line", "最新", p.Success, p.SuccessSoft)
								}
								if selectedFrom {
									iconBadge(c, "git-compare-line", "基准", p.Accent, p.AccentSoft)
								}
								if selectedTo {
									iconBadge(c, "git-compare-line", "对比", p.Accent, p.AccentSoft)
								}
							})
							meta := fmt.Sprintf("%s · %s", formatCloudTime(v.CreatedAt), formatFileSize(v.SizeBytes))
							textT(c, meta).FontSize(9.8).TextColor(p.Text3).SingleLine().Tooltip(v.VersionID)
						})
						cmp := iconButtonSmall(c, "git-compare-line", "对比", "选择此版本参与对比（可对比任意两个版本）")
						if cmp.Clicked() {
							a.toggleCompareVersion(cp, v.VersionID)
						}
						if a.cloud.rollbackID == v.VersionID {
							loadingSpinner(c, p.Accent, 14, "正在回滚到此版本")
						} else if v.VersionID != cp.LatestVersionID {
							rollback := iconButtonSmall(c, "arrow-go-back-line", "回滚", "把此历史版本复制为新的最新版本（不删除其他版本）")
							if rollback.Clicked() {
								a.confirmRollbackCloudVersion(cp, v)
							}
						}
						if a.cloud.restoringID == v.VersionID {
							loadingSpinner(c, p.Accent, 14, "正在恢复此版本")
						} else {
							rb := iconButtonSmall(c, "file-download-line", "恢复此版本", "把这个历史版本恢复到编辑器")
							if rb.Clicked() {
								a.requestRestoreCloudBackup(cp, v)
							}
						}
						if a.cloud.deletingID == v.VersionID {
							loadingSpinner(c, p.Danger, 13, "正在删除备份版本")
						} else {
							db := iconButtonSmall(c, "delete-bin-line", "", "删除这个备份版本（移入回收站）")
							if db.Clicked() {
								a.confirmDeleteCloudBackup(cp, v)
							}
						}
					})
				}
				if a.cloud.diffBusy {
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Padding(6, 4).Children(func() {
						loadingSpinner(c, p.Accent, 14, "正在对比版本")
						textT(c, "正在对比两个版本的内容差异…").FontSize(10.4).TextColor(p.Text3).SingleLine()
					})
				} else if a.cloud.diffError != "" {
					a.homeErrorStrip(c, p, "版本对比失败："+a.cloud.diffError, nil)
				} else if diff := a.cloud.diffData; diff != nil && diff.ProjectID == cp.ProjectID {
					a.cloudDiffPanel(c, p, *diff)
				}
			})
		}
	})
}

func cloudDiffValueText(v any) string {
	if v == nil {
		return "—"
	}
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) == "" {
			return `""`
		}
		return t
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprintf("%v", t)
		}
		return string(b)
	}
}

func cloudDiffKindLabel(kind string) string {
	switch kind {
	case "added":
		return "新增"
	case "removed":
		return "删除"
	case "changed":
		return "修改"
	default:
		return kind
	}
}

func (a *App) cloudDiffPanel(c *ui.Context, p palette, diff CloudBackupDiff) {
	box := ui.Column(c).FillWidth().Padding(10, 11).Gap(6).Radius(9).
		Background(homeMutedBG(p)).Border(1, alphaColor(p.Accent, 0.3))
	box.Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("git-compare-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
			textT(c, fmt.Sprintf("版本对比：%s → %s", versionDisplayName(diff.From), versionDisplayName(diff.To))).
				FontSize(11.2).Bold().TextColor(p.Text).Grow(1).SingleLine()
		})
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			badge(c, p, fmt.Sprintf("新增 %d", diff.Summary.Added), p.Success, p.SuccessSoft)
			badge(c, p, fmt.Sprintf("删除 %d", diff.Summary.Removed), p.Danger, p.DangerSoft)
			badge(c, p, fmt.Sprintf("修改 %d", diff.Summary.Changed), p.Warn, p.WarnSoft)
			badge(c, p, fmt.Sprintf("未变 %d", diff.Summary.Unchanged), p.Text2, p.Surface3)
			if diff.Summary.Truncated {
				textT(c, fmt.Sprintf("差异项过多，仅展示前 %d 条", diff.Summary.EntryCount)).FontSize(9.6).TextColor(p.Text4).SingleLine()
			}
		})
		if len(diff.Entries) == 0 {
			textT(c, "两个版本内容完全一致。").FontSize(10.4).TextColor(p.Text3).SingleLine()
			return
		}
		shown := len(diff.Entries)
		if shown > 24 {
			shown = 24
		}
		for _, entry := range diff.Entries[:shown] {
			entry := entry
			ui.Column(c).FillWidth().Padding(6, 7).Gap(2).Radius(6).Background(p.Surface).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					textT(c, cloudDiffKindLabel(entry.Kind)).FontSize(9.6).Bold().TextColor(p.Accent).Shrink(0).SingleLine()
					textT(c, entry.Path).FontSize(10).TextColor(p.Text).Grow(1).SingleLine().Selectable().Tooltip(entry.Path)
				})
				if entry.Kind != "added" {
					textT(c, "旧："+fitRunes(cloudDiffValueText(entry.Before), 110)).FontSize(9.5).TextColor(p.Text3).Wrap().Selectable()
				}
				if entry.Kind != "removed" {
					textT(c, "新："+fitRunes(cloudDiffValueText(entry.After), 110)).FontSize(9.5).TextColor(p.Text2).Wrap().Selectable()
				}
			})
		}
		if len(diff.Entries) > shown {
			textT(c, fmt.Sprintf("还有 %d 条差异未展开显示。", len(diff.Entries)-shown)).FontSize(9.6).TextColor(p.Text4).SingleLine()
		}
	})
}

// ---- Invite section ----

func inviteShareText(code string) string {
	return "来用 TileMCU 拖积木做单片机工程吧！注册时填写我的邀请码：" + code
}

func inviteLadderText(rewards CloudInviteRewards) string {
	parts := make([]string, 0, len(rewards.InviterLadder))
	for _, n := range rewards.InviterLadder {
		parts = append(parts, fmt.Sprintf("%d", n))
	}
	return strings.Join(parts, "、")
}

func (a *App) inviteCodeCard(c *ui.Context, p palette, inv CloudInviteInfo, compact bool) {
	card := ui.Column(c).FillWidth().Padding(18, 18).Gap(12).Radius(14).
		Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.3))
	codeRow := func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
			code := strings.ToUpper(strings.TrimSpace(inv.Code))
			boxW := float32(34)
			if compact {
				boxW = 32
			}
			for _, r := range code {
				ui.Box(c).Width(boxW).Height(42).Radius(8).Background(p.Surface).Border(1, p.Border).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					textT(c, string(r)).FontSize(21).Bold().TextColor(p.Text).SingleLine()
				})
			}
		})
	}
	titleAndDesc := func() {
		textT(c, "我的专属邀请码").FontSize(11).Bold().TextColor(p.Accent).SingleLine()
		rewardDesc := "分享给好友，注册时填写即可。"
		if len(inv.Rewards.InviterLadder) > 0 {
			rewardDesc = fmt.Sprintf("好友填写你的邀请码注册：好友得 +%d 个工程份额；你按邀请顺序依次得 +%s 个工程份额。",
				inv.Rewards.InviteeProjects, inviteLadderText(inv.Rewards))
			if inv.RemainingUses > 0 {
				rewardDesc += fmt.Sprintf("当前第 %d 次邀请可得 +%d。", inv.UsedCount+1, inv.Rewards.NextInviterReward)
			} else {
				rewardDesc += "邀请码使用次数已用完。"
			}
			rewardDesc += fmt.Sprintf("每个邀请码最多使用 %d 次。", inv.MaxUses)
		} else if inv.Rewards.InviterProjects > 0 || inv.Rewards.InviteeProjects > 0 {
			rewardDesc = fmt.Sprintf("好友填写你的邀请码注册：你得 +%d 个工程份额，好友得 +%d 个工程份额。每个邀请码最多使用 %d 次。",
				inv.Rewards.InviterProjects, inv.Rewards.InviteeProjects, inv.MaxUses)
		}
		textT(c, rewardDesc).FontSize(10.6).TextColor(p.Text3).Wrap()
	}
	card.Children(func() {
		if compact {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Column(c).FillWidth().Gap(3).Children(titleAndDesc)
				codeRow()
			})
		} else {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(titleAndDesc)
				codeRow()
			})
		}
		usage := fmt.Sprintf("已使用 %d / %d 次 · 剩余 %d 次", inv.UsedCount, inv.MaxUses, inv.RemainingUses)
		usage += fmt.Sprintf(" · 我的工程份额 %d / %d", a.cloud.user.ProjectQuotaUsed, inv.ProjectQuota)
		buttons := func() {
			copyBtn := primaryIconButton(c, "clipboard-line", "复制邀请码", "复制邀请码")
			if copyBtn.Clicked() {
				a.copyTextValue("邀请码", inv.Code)
				a.toast("已复制邀请码：" + inv.Code)
			}
			shareBtn := iconButton(c, "file-copy-line", "复制邀请语", "复制带邀请码的邀请语")
			if shareBtn.Clicked() {
				a.copyTextValue("邀请语", inviteShareText(inv.Code))
				a.toast("已复制邀请语")
			}
			var posterBtn ui.Element
			if compact {
				posterBtn = iconOnlyButton(c, "qr-scan-line", "生成带我的邀请码的宣传海报")
			} else {
				posterBtn = iconButton(c, "qr-scan-line", "生成邀请海报", "生成带我的专属邀请码的宣传海报")
			}
			if posterBtn.Clicked() {
				a.openInvitePoster(inv.Code)
			}
		}
		if compact {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				buttons()
				ui.Box(c).Grow(1)
			})
			textT(c, usage).FontSize(10.6).TextColor(p.Text2).SingleLine()
		} else {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				buttons()
				ui.Box(c).Grow(1)
				textT(c, usage).FontSize(10.6).TextColor(p.Text2).SingleLine()
			})
		}
		// 用量进度
		pct := float32(0)
		if inv.MaxUses > 0 {
			pct = float32(inv.UsedCount) / float32(inv.MaxUses) * 100
		}
		homeProgressBar(c, p, pct, p.Accent)
	})
}

func (a *App) inviteContentBody(c *ui.Context, p palette, compact bool) {
	if !a.cloud.hasSession {
		a.homeEmptyState(c, p, "sparkling-line", "登录后查看你的邀请码",
			"登录后即可查看并分享你的专属邀请码。",
			func() {
				login := primaryIconButton(c, "shield-keyhole-line", "登录", "登录已有账号")
				if login.Clicked() {
					a.openAuthDialog("login")
				}
				reg := iconButton(c, "add-line", "注册新账号", "注册 TileMCU 账号")
				if reg.Clicked() {
					a.openAuthDialog("register")
				}
			})
		return
	}
	if a.cloud.inviteLoading && !a.cloud.inviteLoaded {
		ui.Row(c).FillWidth().Padding(24, 0).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			loadingSpinner(c, p.Accent, 18, "正在加载邀请信息")
			textT(c, "正在加载邀请信息…").FontSize(11.5).TextColor(p.Text3).SingleLine()
		})
		return
	}
	if a.cloud.inviteError != "" && a.cloud.invite == nil {
		a.homeErrorStrip(c, p, a.cloud.inviteError, func() { a.refreshCloudAsync(true) })
	}
	if a.cloud.invite == nil {
		return
	}
	inv := *a.cloud.invite
	if inv.Disabled {
		a.homeErrorStrip(c, p, "当前邀请码已停用。", nil)
	}
	a.inviteCodeCard(c, p, inv, compact)

	// 邀请记录 + 邀请关系
	buildInvitees := func() {
		col := ui.Column(c)
		if compact {
			col = col.FillWidth()
		} else {
			col = col.Grow(1.3)
		}
		left := col.Padding(12, 14).Gap(8).Radius(12).Background(homeMutedBG(p)).Border(1, p.Border)
		left.Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("history-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
				textT(c, fmt.Sprintf("我邀请的好友（%d）", len(inv.Invitees))).FontSize(12).Bold().TextColor(p.Text).Grow(1).SingleLine()
			})
			if len(inv.Invitees) == 0 {
				textT(c, "先把你的邀请码分享给好友吧。").FontSize(10.8).TextColor(p.Text3).Wrap()
				return
			}
			for _, person := range inv.Invitees {
				person := person
				ui.Row(c).FillWidth().Padding(4, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(26).Height(26).Radius(13).Background(p.Surface3).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
						textT(c, cloudInitial(person.Nickname, "")).FontSize(10.5).Bold().TextColor(p.Accent).SingleLine()
					})
					ui.Column(c).Grow(1).Gap(0).Children(func() {
						textT(c, fitRunes(person.Nickname, 20)).FontSize(11.2).Bold().TextColor(p.Text).SingleLine()
						textT(c, person.UserID).FontSize(9.4).TextColor(p.Text4).SingleLine().Tooltip(person.UserID)
					})
					if person.InviterRewardProjects > 0 {
						badge(c, p, fmt.Sprintf("+%d 份额", person.InviterRewardProjects), p.Success, p.SuccessSoft)
					}
					textT(c, formatCloudRelative(person.RegisteredAt)).FontSize(9.6).TextColor(p.Text3).SingleLine()
				})
			}
		})
	}
	buildRelation := func() {
		col := ui.Column(c)
		if compact {
			col = col.FillWidth()
		} else {
			col = col.Grow(1)
		}
		right := col.Padding(12, 14).Gap(8).Radius(12).Background(homeMutedBG(p)).Border(1, p.Border)
		right.Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("shield-check-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
				textT(c, "我的邀请关系").FontSize(12).Bold().TextColor(p.Text).Grow(1).SingleLine()
			})
			if inv.InvitedBy != nil {
				who := inv.InvitedBy.Nickname
				if strings.TrimSpace(who) == "" {
					who = inv.InvitedBy.UserID
				}
				if inv.Rewards.InviteeProjects > 0 {
					textT(c, fmt.Sprintf("你由「%s」邀请加入（已获得 +%d 个工程份额奖励）", who, inv.Rewards.InviteeProjects)).FontSize(11.2).TextColor(p.Text).Wrap()
				} else {
					textT(c, "你由「"+who+"」邀请加入").FontSize(11.2).TextColor(p.Text).Wrap()
				}
				textT(c, "邀请码："+inv.InvitedBy.Code).FontSize(10.4).TextColor(p.Text3).SingleLine()
			} else {
				textT(c, "你目前还没有邀请人。注册时没填邀请码也可以在这里补填一次，双方都会获得工程份额奖励。").FontSize(10.8).TextColor(p.Text3).Wrap()
				cloudTextField(c, p, &a.cloud.inviteClaimCode, "输入好友发来的 6 位邀请码", false, a.claimCloudInviteCode, "补填邀请码")
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					btn := primaryIconButton(c, "gift-line", "补填邀请码", "补填好友的邀请码并领取工程份额")
					if a.cloud.inviteClaiming {
						btn = btn.Disabled(true)
					}
					if btn.Clicked() && !a.cloud.inviteClaiming {
						a.claimCloudInviteCode()
					}
					if a.cloud.inviteClaiming {
						loadingSpinner(c, p.Accent, 14, "正在补填邀请码")
						textT(c, "正在提交…").FontSize(10.5).TextColor(p.Text3).SingleLine()
					}
				})
				if a.cloud.inviteClaimMsg != "" {
					textT(c, a.cloud.inviteClaimMsg).FontSize(10.6).Bold().TextColor(p.Success).Wrap()
				}
				if a.cloud.inviteClaimErr != "" {
					textT(c, a.cloud.inviteClaimErr).FontSize(10.6).TextColor(p.Danger).Wrap()
				}
			}
			textT(c, fmt.Sprintf("当前工程备份份额：%d / %d（其中邀请奖励 +%d）", a.cloud.user.ProjectQuotaUsed, a.cloud.user.ProjectQuota, a.cloud.user.InviteBonusProjects)).
				FontSize(10.3).TextColor(p.Text2).Wrap()
		})
	}
	if compact {
		ui.Column(c).FillWidth().Gap(11).Children(func() {
			buildInvitees()
			buildRelation()
		})
	} else {
		ui.Row(c).FillWidth().Gap(11).AlignItems(ui.Start).Children(func() {
			buildInvitees()
			buildRelation()
		})
	}
}

func (a *App) homeInviteContent(c *ui.Context, p palette, compact bool) {
	actions := func() {
		if a.cloud.hasSession {
			refresh := iconOnlyButton(c, "refresh-line", "刷新邀请记录")
			if refresh.Clicked() {
				a.refreshCloudAsync(true)
				a.redraw()
			}
		}
	}
	a.homeSectionHeader(c, p, compact, "邀请好友", "分享邀请码，邀请好友一起用 TileMCU。", actions)
	a.homeScrollColumn(c, p, compact, func() {
		a.inviteContentBody(c, p, compact)
	})
}

// Keep fmt used in non-debug builds where some branches are optimized out.
var _ = fmt.Sprintf
