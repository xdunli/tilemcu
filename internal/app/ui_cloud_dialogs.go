package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// ---- Shared dialog widgets ----

func cloudFieldLabel(c *ui.Context, p palette, label, hint string) {
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		textT(c, label).FontSize(10.8).Bold().TextColor(p.Text2).SingleLine()
		if hint != "" {
			textT(c, hint).FontSize(9.6).TextColor(p.Text4).SingleLine()
		}
	})
}

func cloudTextField(c *ui.Context, p palette, value *string, placeholder string, password bool, onSubmit func(), label string) ui.Element {
	wrap := ui.Column(c).FillWidth().Gap(4)
	wrap.Children(func() {
		cloudFieldLabel(c, p, label, "")
		inp := ui.TextInput(c, value).FillWidth().Height(38).FontSize(12.4).
			Background(p.Surface2).Border(1, p.Border).Placeholder(placeholder)
		if password {
			inp.Password()
		}
		if onSubmit != nil {
			inp.OnSubmit(onSubmit)
		}
	})
	return wrap
}

func cloudDangerButton(c *ui.Context, p palette, iconName, label, tip string) ui.Element {
	tip = T(tip)
	b := primaryButtonT(c, "").Height(32).Gap(6).Padding(0, 10).Radius(7).FontSize(12).
		Background(p.Danger).Cursor(ui.CursorPointer)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b.Children(func() {
		ui.Icon(c, remixIcon(iconName)).FontSize(15).TextColor(ui.Hex("#ffffff")).Shrink(0)
		textT(c, label).FontSize(12).Bold().TextColor(ui.Hex("#ffffff")).SingleLine()
	})
	return colorsOnly(b)
}

func cloudSoftButton(c *ui.Context, p palette, iconName, label, tip string) ui.Element {
	tip = T(tip)
	b := buttonT(c, "").Height(32).Gap(6).Padding(0, 10).Radius(7).FontSize(12).
		Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	if b.Hovered() {
		b = b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Icon(c, remixIcon(iconName)).FontSize(15).TextColor(p.Text2).Shrink(0)
		textT(c, label).FontSize(12).TextColor(p.Text).SingleLine()
	})
	return colorsOnly(b)
}

// ---- Login / Register dialog ----

func (a *App) cloudAuthDialog(c *ui.Context, p palette) {
	if !a.cloud.authOpen {
		return
	}
	winW, _ := c.Size()
	wide := winW >= 880
	register := a.cloud.authMode == "register"
	forgot := a.cloud.authMode == "forgot"
	requireCode := register && a.remoteRequiresEmailCode()
	dialogBase(c, &a.cloud.authOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 840, 600)
		panel.Children(func() {
			ui.Row(c).FillHeight().FillWidth().Children(func() {
				if wide {
					// 左侧品牌视觉区：按登录/注册/找回密码展示对应的产品价值。
					headline, tagline := "欢迎回来", "继续你的嵌入式项目"
					features := []struct{ icon, title, sub string }{
						{"cloud-line", "云端备份", "工程与历史版本自动同步"},
						{"smartphone-line", "多设备继续", "换一台设备也能接着做"},
						{"cpu-line", "多芯片支持", "从 STM32、ESP32 到 CH32、GD32"},
					}
					switch {
					case register:
						headline, tagline = "开始你的项目", "从拖积木到生成固件，一站式完成"
						features = []struct{ icon, title, sub string }{
							{"stack-line", "拖拽积木编程", "自由拼接代码块，自动生成清晰 C 代码"},
							{"cpu-line", "多芯片工程导出", "覆盖常见 MCU，一键导出可用工程"},
							{"cloud-line", "云端备份同步", "工程自动保存，多设备无缝继续"},
							{"file-code-line", "完整代码与业务逻辑", "积木、源码与导出工程始终一致"},
						}
					case forgot:
						headline, tagline = "找回账号", "通过邮箱验证码重置密码"
						features = []struct{ icon, title, sub string }{
							{"shield-check-line", "安全验证", "验证码仅用于本次密码重置"},
							{"stack-line", "快速恢复", "重置后即可用新密码登录"},
							{"cloud-line", "数据无忧", "云端工程与本地文件不受影响"},
						}
					}
					brandCol := ui.Column(c).Width(308).FillHeight().Padding(28, 28, 22, 28).Gap(13).
						Gradient(ui.Hex("#12805e"), ui.Hex("#0a3529"), 145)
					brandCol.Children(func() {
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Width(42).Height(42).Radius(12).Background(ui.RGBA(255, 255, 255, 0.92)).
								AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
								if brandLogo != nil {
									ui.Image(c, brandLogo).Width(29).Height(29)
								} else {
									textT(c, "T").FontSize(21).Bold().TextColor(ui.Hex("#0f7a57")).SingleLine()
								}
							})
							ui.Column(c).Grow(1).Gap(1).Children(func() {
								textT(c, "TileMCU").FontSize(15.5).Bold().TextColor(ui.Hex("#ffffff")).SingleLine()
								textT(c, "嵌入式项目工作台").FontSize(9.6).TextColor(ui.RGBA(255, 255, 255, 0.66)).SingleLine()
							})
						})
						ui.Box(c).Height(6)
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							textT(c, headline).FontSize(22).Bold().TextColor(ui.Hex("#ffffff")).SingleLine()
							textT(c, tagline).FontSize(11.2).TextColor(ui.RGBA(255, 255, 255, 0.74)).Wrap()
						})
						ui.Box(c).Height(2)
						ui.Column(c).FillWidth().Gap(13).Children(func() {
							for _, f := range features {
								f := f
								ui.Row(c).FillWidth().Gap(11).AlignItems(ui.Center).Children(func() {
									ui.Box(c).Width(34).Height(34).Radius(10).Background(ui.RGBA(255, 255, 255, 0.13)).
										AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
										ui.Icon(c, remixIcon(f.icon)).FontSize(17).TextColor(ui.Hex("#ffffff"))
									})
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										textT(c, f.title).FontSize(12.2).Bold().TextColor(ui.Hex("#ffffff")).SingleLine()
										textT(c, f.sub).FontSize(10).TextColor(ui.RGBA(255, 255, 255, 0.7)).Wrap()
									})
								})
							}
						})
						ui.Box(c).Grow(1)
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("shield-check-line")).FontSize(13.5).TextColor(ui.RGBA(255, 255, 255, 0.82)).Shrink(0)
							textT(c, "账号与云端数据均受到保护").FontSize(10).TextColor(ui.RGBA(255, 255, 255, 0.72)).SingleLine()
						})
					})
				}
				// 右侧表单区
				formCol := ui.Column(c).Grow(1).FillHeight().Padding(20, 24, 20, 24).Gap(10)
				formCol.Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						// 顶部登录/注册/找回密码使用等宽分段 + 独立高亮块。高亮块
						// 保留稳定节点并用弹簧 X 位移动画滑动，切换时不再整块闪跳。
						dialogW := float32(840)
						if winW < 880 {
							dialogW = winW * 0.94
							if dialogW > 840 {
								dialogW = 840
							}
						}
						formW := dialogW - 48
						if wide {
							formW -= 308
						}
						tabW := (formW - 6 - 4) / 3
						if tabW < 72 {
							tabW = 72
						}
						tabIdx := 0
						if register {
							tabIdx = 1
						} else if forgot {
							tabIdx = 2
						}
						authTab := func(label, iconName string, active bool, onClick func()) {
							b := ui.ButtonBase(c).Width(tabW).Height(34).Padding(0, 10).Gap(5).Radius(8).
								AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Label(label)
							hovered := b.Hovered()
							pressed := b.Pressed()
							if !active && hovered {
								b = b.Background(p.Hover)
							}
							if b.Clicked() {
								onClick()
							}
							b.Children(func() {
								col := p.Text2
								if active {
									col = p.Accent
								}
								ui.Icon(c, remixIcon(iconName)).FontSize(13).TextColor(col).Shrink(0)
								textT(c, label).FontSize(12.2).Bold().TextColor(col).SingleLine()
							})
							b = colorsOnly(b)
							b = pressHoverState(b, pressed, hovered, 0.025)
						}
						ui.Row(c).Height(40).Padding(3).Radius(11).Background(p.Surface2).Gap(2).AlignItems(ui.Center).Children(func() {
							indicator := ui.Box(c).Key("auth-tab-indicator").Absolute().Left(3).Top(3).
								Width(tabW).Height(34).Radius(8).Background(p.Surface).Border(1, p.Border).IgnoreInput(true)
							indicator = colorsOnly(indicator)
							_ = indicator.AnimatePose(ui.Pose{X: float32(tabIdx) * (tabW + 2)}, chevronSpring)
							authTab("登录", "shield-keyhole-line", a.cloud.authMode == "login", func() { a.switchAuthMode("login") })
							authTab("注册", "file-add-line", register, func() { a.switchAuthMode("register") })
							authTab("找回密码", "question-line", forgot, func() { a.switchAuthMode("forgot") })
						})
						ui.Box(c).Grow(1)
						closeBtn := iconOnlyButton(c, "close-line", "关闭登录窗口")
						if closeBtn.Clicked() {
							a.closeAuthDialog()
						}
					})

					title, subtitle := "欢迎回来", "登录以同步你的工程与备份。"
					switch {
					case register:
						title, subtitle = "创建账号", "开启云端备份，多设备继续你的项目。"
					case forgot:
						title, subtitle = "找回密码", "通过注册邮箱验证码重置密码。"
					}
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						textT(c, title).FontSize(20).Bold().TextColor(p.Text).SingleLine()
						textT(c, subtitle).FontSize(11).TextColor(p.Text3).Wrap()
					})

					if a.cloud.authNotice != "" && a.cloud.authError == "" {
						ui.Row(c).FillWidth().Padding(8, 10).Gap(7).Radius(8).
							Background(p.WarnSoft).Border(1, alphaColor(p.Warn, 0.35)).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("information-line")).FontSize(14).TextColor(p.Warn).Shrink(0)
							textT(c, a.cloud.authNotice).FontSize(10.9).TextColor(p.Text).Grow(1).Wrap()
						})
					}
					if a.cloud.authError != "" {
						ui.Row(c).FillWidth().Padding(8, 10).Gap(7).Radius(8).
							Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.4)).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Danger).Shrink(0)
							textT(c, a.cloud.authError).FontSize(10.9).TextColor(p.Text).Grow(1).Wrap()
						})
					}

					ui.Scroll(c).Grow(1).FillWidth().Children(func() {
						ui.Column(c).FillWidth().Gap(9).Children(func() {
							cloudTextField(c, p, &a.cloud.authEmail, "name@example.com", false, a.submitAuth, "邮箱")
							if forgot || requireCode {
								ui.Column(c).FillWidth().Gap(4).Children(func() {
									cloudFieldLabel(c, p, "验证码", "")
									ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
										inp := ui.TextInput(c, &a.cloud.authEmailCode).Grow(1).Height(38).FontSize(12.4).
											Background(p.Surface2).Border(1, p.Border).Placeholder("输入邮箱验证码").Label("邮箱验证码")
										inp.OnSubmit(a.submitAuth)
										label := "发送验证码"
										if a.cloud.authCodeSending {
											label = "发送中…"
										} else if remain := a.authCodeCooldownRemaining(); remain > 0 {
											label = fmt.Sprintf("%d 秒后重发", remain)
										}
										btn := cloudSoftButton(c, p, "mail-send-line", label, "发送验证码到邮箱")
										if a.cloud.authCodeSending || a.authCodeCooldownRemaining() > 0 {
											btn = btn.Disabled(true)
										}
										if btn.Clicked() && !a.cloud.authCodeSending && a.authCodeCooldownRemaining() == 0 {
											a.sendAuthEmailCode()
										}
									})
									if a.cloud.authCodeInfo != "" {
										textT(c, a.cloud.authCodeInfo).FontSize(10).TextColor(p.Success).Wrap()
									}
								})
							}
							passwordPlaceholder := registerText(register, "设置密码（至少 8 位）", "输入密码")
							passwordLabel := "密码"
							if forgot {
								passwordLabel = "新密码"
								passwordPlaceholder = "设置新密码（至少 8 位）"
							}
							cloudTextField(c, p, &a.cloud.authPassword, passwordPlaceholder, true, a.submitAuth, passwordLabel)
							textT(c, "至少 8 位，建议混合使用字母、数字和符号。").FontSize(9.6).TextColor(p.Text4).Wrap()
							if register {
								cloudTextField(c, p, &a.cloud.authNickname, "怎么称呼你", false, a.submitAuth, "昵称（选填）")
								if a.cloud.authInviteLocked && strings.TrimSpace(a.cloud.authInviteCode) != "" {
									ui.Column(c).FillWidth().Gap(4).Children(func() {
										cloudFieldLabel(c, p, "邀请码", "已通过邀请链接自动填入")
										ui.Row(c).FillWidth().Height(38).Padding(0, 12).Gap(7).Radius(8).
											Background(p.Surface2).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
											ui.Icon(c, remixIcon("lock-line")).FontSize(14).TextColor(p.Text3).Shrink(0)
											textT(c, strings.ToUpper(strings.TrimSpace(a.cloud.authInviteCode))).Font(monoFont).
												FontSize(12.4).Bold().TextColor(p.Text2).Grow(1).SingleLine()
											textT(c, "不可修改").FontSize(9.8).TextColor(p.Text4).Shrink(0).SingleLine()
										})
									})
								} else {
									cloudTextField(c, p, &a.cloud.authInviteCode, "好友分享的邀请码", false, a.submitAuth, "邀请码（选填）")
								}
								// 协议同意：注册必须勾选；标题可点击查看云端下发的完整协议/隐私政策。
								ui.Row(c).FillWidth().Gap(2).AlignItems(ui.Center).Children(func() {
									cb := checkboxT(c, &a.cloud.authAgreed, "我已阅读并同意")
									_ = cb
									legalLink := func(label string, kind string) {
										link := ui.ButtonBase(c).Padding(1, 3).Radius(5).Cursor(ui.CursorPointer).Label("查看" + label)
										hovered := link.Hovered()
										if hovered {
											link = link.Background(p.Hover)
										}
										if link.Clicked() {
											a.openCloudLegal(kind)
										}
										link.Children(func() {
											textT(c, label).FontSize(10.2).Bold().TextColor(p.Accent).SingleLine()
										})
										link = colorsOnly(link)
										link = pressHoverState(link, link.Pressed(), hovered, 0.03)
									}
									legalLink("《用户协议》", "agreement")
									textT(c, "和").FontSize(10.2).TextColor(p.Text3).Shrink(0).SingleLine()
									legalLink("《隐私政策》", "privacy")
								})
							}
						})
					})

					submitLabel := "登录"
					busyLabel := "正在登录…"
					submitIcon := "shield-keyhole-line"
					if register {
						submitLabel = "注册并登录"
						busyLabel = "正在创建账号…"
					}
					if forgot {
						submitLabel = "重置密码"
						busyLabel = "正在重置密码…"
						submitIcon = "lock-password-line"
					}
					btn := primaryButtonT(c, "").FillWidth().Height(42).Radius(10).Gap(7).FontSize(13).
						Cursor(ui.CursorPointer).Label(submitLabel)
					if a.cloud.authBusy {
						btn = btn.Disabled(true)
					}
					if register && !a.cloud.authAgreed {
						btn = btn.Disabled(true)
					}
					if btn.Clicked() && !a.cloud.authBusy {
						a.submitAuth()
					}
					btn.Children(func() {
						if a.cloud.authBusy {
							loadingSpinner(c, accentInk(p), 16, busyLabel)
							textT(c, busyLabel).FontSize(13).Bold().SingleLine()
						} else {
							ui.Icon(c, remixIcon(submitIcon)).FontSize(16).Shrink(0)
							textT(c, submitLabel).FontSize(13).Bold().SingleLine()
						}
					})

					textLink := func(label string, onClick func()) {
						link := ui.ButtonBase(c).Padding(2, 4).Radius(5).Cursor(ui.CursorPointer).Label(label)
						hovered := link.Hovered()
						if hovered {
							link = link.Background(p.Hover)
						}
						if link.Clicked() {
							onClick()
						}
						link.Children(func() {
							textT(c, label).FontSize(10.8).Bold().TextColor(p.Accent).SingleLine()
						})
						link = colorsOnly(link)
						link = pressHoverState(link, link.Pressed(), hovered, 0.03)
					}
					ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						switch {
						case register:
							textT(c, "已经有账号？").FontSize(10.8).TextColor(p.Text3).SingleLine()
							textLink("直接登录", func() { a.switchAuthMode("login") })
						case forgot:
							textT(c, "想起密码了？").FontSize(10.8).TextColor(p.Text3).SingleLine()
							textLink("返回登录", func() { a.switchAuthMode("login") })
						default:
							textLink("忘记密码？", func() { a.switchAuthMode("forgot") })
							textT(c, "·").FontSize(10.8).TextColor(p.Text4).SingleLine()
							textT(c, "还没有账号？").FontSize(10.8).TextColor(p.Text3).SingleLine()
							textLink("立即注册", func() { a.switchAuthMode("register") })
						}
					})
				})
			})
		})
	})
	if !a.cloud.authOpen {
		a.cloud.authPassword = ""
		a.cloud.authEmailCode = ""
		a.cloud.authError = ""
		a.cloud.authBusy = false
	}
}

func registerText(isRegister bool, reg, login string) string {
	if isRegister {
		return reg
	}
	return login
}

// ---- User center dialog ----

func (a *App) cloudCenterTabItem(c *ui.Context, p palette, tab, iconName, label string) {
	active := a.cloud.userCenterTab == tab
	btn := ui.ButtonBase(c).FillWidth().Height(40).Padding(0, 11).Gap(9).Radius(9).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("用户中心：" + label)
	hovered := btn.Hovered()
	if active {
		btn = btn.Background(p.AccentSoft)
	} else if hovered {
		btn = btn.Background(p.Hover)
	}
	if btn.Clicked() {
		a.selectUserCenterTab(tab)
	}
	btn.Children(func() {
		col := p.Text2
		if active {
			col = p.Accent
		}
		ui.Icon(c, remixIcon(iconName)).FontSize(16).TextColor(col).Shrink(0)
		textT(c, label).FontSize(12.3).Bold().TextColor(col).Grow(1).SingleLine()
		if active {
			ui.Icon(c, remixIcon("arrow-right-s-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
		}
	})
	btn = colorsOnly(btn)
	_ = pressHoverState(btn, btn.Pressed(), hovered, 0.02)
}

func cloudInfoRow(c *ui.Context, p palette, label, value string, copyable bool, app *App) {
	row := ui.Row(c).FillWidth().Padding(8, 10).Gap(10).Radius(8).Background(homeMutedBG(p)).AlignItems(ui.Center)
	row.Children(func() {
		textT(c, label).FontSize(10.8).TextColor(p.Text3).Width(92).Shrink(0).SingleLine()
		textT(c, value).FontSize(11.4).TextColor(p.Text).Grow(1).Wrap().Selectable()
		if copyable {
			btn := iconOnlyButton(c, "clipboard-line", "复制"+label)
			if btn.Clicked() {
				app.copyTextValue(label, value)
				app.toast("已复制" + label)
			}
		}
	})
}

func (a *App) userCenterTitle() (string, string) {
	switch a.cloud.userCenterTab {
	case cloudTabCloud:
		return "云备份", "管理云端工程、备份版本与自动备份。"
	case cloudTabTrash:
		return "回收站", "已删除的云端内容可在这里恢复或彻底删除。"
	case cloudTabInvite:
		return "邀请码", "分享邀请码，查看邀请记录。"
	case cloudTabAccount:
		return "账号信息", "查看账号信息与登录记录。"
	case cloudTabSecurity:
		return "账号安全", "修改登录密码，保护账号安全。"
	case cloudTabFeedback:
		return "帮助与反馈", "查看常见问题，或向我们提交反馈。"
	default:
		return "个人资料", "修改昵称，查看账号与工程备份份额。"
	}
}

func (a *App) cloudUserCenterTabContent(c *ui.Context, p palette, compact bool) {
	switch a.cloud.userCenterTab {
	case cloudTabCloud:
		a.cloudCenterCloudTab(c, p, compact)
	case cloudTabTrash:
		a.cloudCenterTrashTab(c, p)
	case cloudTabInvite:
		a.inviteContentBody(c, p, compact)
	case cloudTabAccount:
		a.cloudCenterAccountTab(c, p)
	case cloudTabSecurity:
		a.cloudCenterSecurityTab(c, p)
	case cloudTabFeedback:
		a.cloudCenterFeedbackTab(c, p)
	default:
		a.cloudCenterProfileTab(c, p)
	}
}

func (a *App) cloudCenterProfileTab(c *ui.Context, p palette) {
	u := a.cloud.user
	// 身份卡片
	card := ui.Row(c).FillWidth().Padding(14, 16).Gap(14).Radius(12).
		Background(homeMutedBG(p)).Border(1, p.Border).AlignItems(ui.Center)
	card.Children(func() {
		ui.Box(c).Width(56).Height(56).Radius(28).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			textT(c, cloudInitial(u.Nickname, u.Email)).FontSize(23).Bold().TextColor(accentInk(p)).SingleLine()
		})
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			textT(c, cloudUserDisplayName(u)).FontSize(16).Bold().TextColor(p.Text).SingleLine()
			textT(c, u.Email).FontSize(11.2).TextColor(p.Text3).SingleLine()
		})
		ui.Column(c).AlignItems(ui.End).Gap(4).Shrink(0).Children(func() {
			if u.EmailVerified {
				iconBadge(c, "mail-check-line", "邮箱已验证", p.Success, p.SuccessSoft)
			} else {
				iconBadge(c, "mail-line", "邮箱未验证", p.Warn, p.WarnSoft)
			}
			textT(c, "注册于 "+formatCloudTime(u.CreatedAt)).FontSize(9.8).TextColor(p.Text4).SingleLine()
		})
	})

	// 昵称设置
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("edit-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "资料设置").FontSize(13).Bold().TextColor(p.Text).Grow(1).SingleLine()
		})
		cloudFieldLabel(c, p, "昵称", "会显示在用户中心与邀请记录中")
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			inp := ui.TextInput(c, &a.cloud.nicknameDraft).Grow(1).Height(38).FontSize(12.4).
				Background(p.Surface2).Border(1, p.Border).Placeholder("输入新昵称").Label("昵称")
			inp.OnSubmit(a.saveCloudProfile)
			save := primaryIconButton(c, "save-line", "保存修改", "保存个人资料")
			if a.cloud.profileSaving {
				save = save.Disabled(true)
			}
			if save.Clicked() && !a.cloud.profileSaving {
				a.saveCloudProfile()
			}
			if a.cloud.profileSaving {
				loadingSpinner(c, p.Accent, 15, "正在保存资料")
			}
		})
		if a.cloud.profileError != "" {
			a.homeErrorStrip(c, p, a.cloud.profileError, nil)
		} else if a.cloud.profileMsg != "" {
			a.homeInfoStrip(c, p, "check-line", a.cloud.profileMsg, p.Success, p.SuccessSoft)
		}
		textT(c, "邮箱为登录账号，暂不支持修改。").FontSize(10).TextColor(p.Text4).Wrap()
	})

	// 云端概览
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("cloud-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "云端工程概览").FontSize(13).Bold().TextColor(p.Text).Grow(1).SingleLine()
			btn := iconButtonCompact(c, "arrow-right-s-line", "管理云备份", "打开云备份标签页")
			if btn.Clicked() {
				a.cloud.userCenterTab = cloudTabCloud
				a.refreshCloudAsync(false)
				a.redraw()
			}
		})
		a.cloudStatsRow(c, p)
	})
}

func (a *App) cloudCenterCloudTab(c *ui.Context, p palette, compact bool) {
	if !a.cloud.hasSession {
		a.homeEmptyState(c, p, "cloud-line", "请先登录", "登录后即可管理云端工程与备份版本。", func() {
			btn := primaryIconButton(c, "shield-keyhole-line", "登录 / 注册", "登录或注册")
			if btn.Clicked() {
				a.cloud.userCenterOpen = false
				a.openAuthDialog("login")
			}
		})
		return
	}
	a.cloudStatsRow(c, p)
	// 备份当前工程卡片
	backupCard := ui.Column(c).FillWidth().Padding(13, 14).Gap(9).Radius(12).
		Background(homeMutedBG(p)).Border(1, p.Border)
	backupCard.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("cloud-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "备份当前工程").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		})
		if a.cloudHasBackupSource() && a.proj != nil {
			textT(c, fmt.Sprintf("当前工程：%s · %s", a.proj.Name, a.proj.Chip)).
				FontSize(10.7).TextColor(p.Text3).Wrap()
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				inp := ui.TextInput(c, &a.cloud.backupLabel).Grow(1).Height(36).FontSize(12).
					Background(p.Surface).Border(1, p.Border).Placeholder("版本备注（选填）").Label("版本备注")
				inp.OnSubmit(func() { a.backupCurrentProjectToCloud(false) })
				if a.cloud.backupBusy {
					loadingSpinner(c, p.Accent, 15, "正在备份")
					textT(c, "正在备份…").FontSize(11).TextColor(p.Accent).SingleLine()
				} else {
					btn := primaryIconButton(c, "cloud-line", "上传新版本", "把当前工程作为一个新版本备份到云端")
					if btn.Clicked() {
						a.backupCurrentProjectToCloud(false)
					}
				}
			})
		} else {
			textT(c, "当前没有打开的工程。请先回到导览台打开或新建工程。").FontSize(10.8).TextColor(p.Text3).Wrap()
			row := ui.Row(c).Gap(8).Children(func() {
				btn := iconButton(c, "folder-open-line", "返回导览台", "关闭用户中心并回到导览台")
				if btn.Clicked() {
					a.cloud.userCenterOpen = false
					a.redraw()
				}
			})
			_ = row
		}
		if a.cloud.backupConflict {
			ui.Row(c).FillWidth().Padding(9, 11).Gap(8).Radius(9).
				Background(p.WarnSoft).Border(1, alphaColor(p.Warn, 0.4)).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Warn).Shrink(0)
				textT(c, a.cloud.backupError).FontSize(10.5).TextColor(p.Text).Grow(1).Wrap()
				overwrite := iconButtonSmall(c, "cloud-line", "强制覆盖", "忽略版本冲突，用当前工程覆盖云端最新版本")
				if overwrite.Clicked() {
					a.backupCurrentProjectToCloud(true)
				}
			})
		} else if a.cloud.backupError != "" {
			a.homeErrorStrip(c, p, a.cloud.backupError, nil)
		} else if a.cloud.backupMsg != "" && !a.cloud.backupBusy {
			a.homeInfoStrip(c, p, "check-line", a.cloud.backupMsg, p.Success, p.SuccessSoft)
		}
		cb := checkboxT(c, &a.cloud.autoBackup, "保存时自动备份到云端").FontSize(11)
		cb.OnChange(func() {
			a.saveCloudLinks()
			a.redraw()
		})
		policy := a.remoteBackupPolicy()
		if a.remote.loaded && !policy.AutoBackupEnabled {
			textT(c, "自动备份当前已关闭，仍可手动上传新版本。").FontSize(9.8).TextColor(p.Text4).Wrap()
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			trashBtn := cloudSoftButton(c, p, "delete-bin-6-line", fmt.Sprintf("回收站（工程 %d · 版本 %d）", a.cloud.user.TrashProjectCount, a.cloud.user.TrashBackupCount), "打开云端回收站，恢复或彻底删除工程与备份版本")
			if trashBtn.Clicked() {
				a.selectUserCenterTab(cloudTabTrash)
			}
			if policy.TrashRetentionDays > 0 {
				textT(c, fmt.Sprintf("已删除内容保留 %d 天，可恢复。", policy.TrashRetentionDays)).FontSize(9.8).TextColor(p.Text4).SingleLine()
			}
		})
	})

	// 云端工程列表
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("cloud-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		textT(c, fmt.Sprintf("云端工程（%d）", len(a.cloud.projects))).FontSize(13).Bold().TextColor(p.Text).Grow(1).SingleLine()
		refresh := iconButtonCompact(c, "refresh-line", "刷新", "刷新云端工程")
		if refresh.Clicked() {
			a.refreshCloudAsync(true)
		}
	})
	if a.cloud.refreshError != "" {
		a.homeErrorStrip(c, p, a.cloud.refreshError, func() { a.refreshCloudAsync(true) })
	}
	if a.cloud.projectsError != "" {
		a.homeErrorStrip(c, p, a.cloud.projectsError, func() { a.refreshCloudAsync(true) })
	}
	if a.cloud.projectsLoading && !a.cloud.projectsLoaded {
		ui.Row(c).FillWidth().Padding(18, 0).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			loadingSpinner(c, p.Accent, 16, "正在加载云端工程")
			textT(c, "正在加载云端工程…").FontSize(11).TextColor(p.Text3).SingleLine()
		})
		return
	}
	if len(a.cloud.projects) == 0 {
		ui.Row(c).FillWidth().Padding(16, 14).Gap(8).Radius(10).Background(homeMutedBG(p)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("cloud-line")).FontSize(17).TextColor(p.Text3).Shrink(0)
			textT(c, "云端还没有工程，上传第一个备份后会显示在这里。").FontSize(10.8).TextColor(p.Text3).Grow(1).Wrap()
		})
		return
	}
	for _, cp := range a.cloud.projects {
		a.homeCloudProjectCard(c, p, cp, compact)
	}
}

func (a *App) cloudCenterTrashTab(c *ui.Context, p palette) {
	if !a.cloud.hasSession {
		a.homeEmptyState(c, p, "delete-bin-6-line", "请先登录", "登录后即可查看云端回收站。", func() {
			btn := primaryIconButton(c, "shield-keyhole-line", "登录 / 注册", "登录或注册")
			if btn.Clicked() {
				a.cloud.userCenterOpen = false
				a.openAuthDialog("login")
			}
		})
		return
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("delete-bin-6-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		textT(c, "已删除的云端内容").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		if a.cloud.trashLoading {
			loadingSpinner(c, p.Accent, 14, "正在加载回收站")
		}
		refresh := iconButtonCompact(c, "refresh-line", "刷新回收站", "刷新云端回收站")
		if refresh.Clicked() {
			a.loadCloudTrashAsync()
		}
	})
	policy := a.remoteBackupPolicy()
	if policy.TrashRetentionDays > 0 {
		textT(c, "回收站内容保留 "+fmt.Sprintf("%d", policy.TrashRetentionDays)+" 天，过期后自动清理。").FontSize(10).TextColor(p.Text4).Wrap()
	}
	if a.cloud.trashError != "" {
		a.homeErrorStrip(c, p, a.cloud.trashError, func() { a.loadCloudTrashAsync() })
	}
	if a.cloud.trashLoading && !a.cloud.trashLoaded {
		ui.Row(c).FillWidth().Padding(18, 0).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			loadingSpinner(c, p.Accent, 16, "正在加载云端回收站")
			textT(c, "正在加载云端回收站…").FontSize(11).TextColor(p.Text3).SingleLine()
		})
		return
	}
	if len(a.cloud.trashProjects) == 0 && len(a.cloud.trashVersions) == 0 {
		ui.Row(c).FillWidth().Padding(16, 14).Gap(8).Radius(10).Background(homeMutedBG(p)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("delete-bin-6-line")).FontSize(17).TextColor(p.Text3).Shrink(0)
			textT(c, "回收站是空的。删除的内容会暂存在这里。").FontSize(10.8).TextColor(p.Text3).Grow(1).Wrap()
		})
		return
	}
	if len(a.cloud.trashProjects) > 0 {
		textT(c, fmt.Sprintf("已删除的工程（%d）", len(a.cloud.trashProjects))).FontSize(11.5).Bold().TextColor(p.Text2).SingleLine()
		for _, item := range a.cloud.trashProjects {
			item := item
			card := ui.Row(c).FillWidth().Padding(10, 12).Gap(10).Radius(10).Background(homeMutedBG(p)).Border(1, p.Border).AlignItems(ui.Center)
			card.Children(func() {
				ui.Box(c).Width(36).Height(36).Radius(9).Background(p.DangerSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon("delete-bin-line")).FontSize(16).TextColor(p.Danger)
				})
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					textT(c, fitRunes(item.Name, 28)).FontSize(12).Bold().TextColor(p.Text).SingleLine().Tooltip(item.Name)
					textT(c, fmt.Sprintf("删除于 %s · %d 个版本 · 占用 %s", formatCloudTime(item.DeletedAt), item.VersionCount, formatFileSize(item.TotalBytes))).
						FontSize(9.8).TextColor(p.Text3).SingleLine()
				})
				if a.cloud.trashBusyID == "restore:"+item.ProjectID {
					loadingSpinner(c, p.Accent, 14, "正在恢复工程")
				} else {
					rb := cloudSoftButton(c, p, "arrow-go-back-line", "恢复", "把工程恢复到云端工程列表")
					if rb.Clicked() {
						a.restoreTrashProject(item.ProjectID)
					}
				}
				if a.cloud.trashBusyID == "purge:"+item.ProjectID {
					loadingSpinner(c, p.Danger, 14, "正在彻底删除工程")
				} else {
					db := iconButtonSmall(c, "delete-bin-2-line", "彻底删除", "永久删除该工程及其全部备份版本")
					if db.Clicked() {
						a.confirmPurgeTrashProject(item)
					}
				}
			})
		}
	}
	if len(a.cloud.trashVersions) > 0 {
		textT(c, fmt.Sprintf("已删除的备份版本（%d）", len(a.cloud.trashVersions))).FontSize(11.5).Bold().TextColor(p.Text2).SingleLine()
		for _, item := range a.cloud.trashVersions {
			item := item
			card := ui.Row(c).FillWidth().Padding(10, 12).Gap(10).Radius(10).Background(homeMutedBG(p)).Border(1, p.Border).AlignItems(ui.Center)
			card.Children(func() {
				ui.Icon(c, remixIcon("history-line")).FontSize(15).TextColor(p.Text3).Shrink(0)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					label := strings.TrimSpace(item.Label)
					if label == "" {
						label = formatCloudTime(item.CreatedAt)
					}
					textT(c, fmt.Sprintf("%s · %s", fitRunes(item.ProjectName, 18), fitRunes(label, 20))).FontSize(11.6).Bold().TextColor(p.Text).SingleLine()
					textT(c, fmt.Sprintf("删除于 %s · %s", formatCloudTime(item.DeletedAt), formatFileSize(item.SizeBytes))).FontSize(9.8).TextColor(p.Text3).SingleLine()
				})
				if a.cloud.trashBusyID == "restore:"+item.VersionID {
					loadingSpinner(c, p.Accent, 14, "正在恢复备份版本")
				} else {
					rb := cloudSoftButton(c, p, "arrow-go-back-line", "恢复", "把备份版本恢复到所属云端工程")
					if rb.Clicked() {
						a.restoreTrashBackup(item.ProjectID, item.VersionID)
					}
				}
				if a.cloud.trashBusyID == "purge:"+item.VersionID {
					loadingSpinner(c, p.Danger, 14, "正在彻底删除备份版本")
				} else {
					db := iconButtonSmall(c, "delete-bin-2-line", "彻底删除", "永久删除该备份版本")
					if db.Clicked() {
						a.confirmPurgeTrashBackup(item)
					}
				}
			})
		}
	}
}

func (a *App) cloudCenterSecurityTab(c *ui.Context, p palette) {
	u := a.cloud.user
	ui.Row(c).FillWidth().Padding(10, 12).Gap(10).Radius(10).Background(homeMutedBG(p)).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("lock-password-line")).FontSize(16).TextColor(p.Accent).Shrink(0)
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			textT(c, "登录邮箱："+u.Email).FontSize(11.6).Bold().TextColor(p.Text).SingleLine()
			verify := "邮箱未验证"
			if u.EmailVerified {
				verify = "邮箱已验证"
			}
			textT(c, verify).FontSize(9.9).TextColor(p.Text3).Wrap()
		})
	})
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("shield-keyhole-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "修改登录密码").FontSize(13).Bold().TextColor(p.Text).Grow(1).SingleLine()
		})
		cloudTextField(c, p, &a.cloud.pwCurrent, "输入当前登录密码", true, nil, "当前密码")
		cloudTextField(c, p, &a.cloud.pwNew, "设置新密码（至少 8 位）", true, nil, "新密码")
		cloudTextField(c, p, &a.cloud.pwConfirm, "再次输入新密码", true, nil, "确认新密码")
		if a.cloud.pwError != "" {
			a.homeErrorStrip(c, p, a.cloud.pwError, nil)
		} else if a.cloud.pwMsg != "" {
			a.homeInfoStrip(c, p, "check-line", a.cloud.pwMsg, p.Success, p.SuccessSoft)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			save := primaryIconButton(c, "save-line", "修改密码", "保存新密码")
			if a.cloud.pwSaving {
				save = save.Disabled(true)
			}
			if save.Clicked() && !a.cloud.pwSaving {
				a.changeCloudPassword()
			}
			if a.cloud.pwSaving {
				loadingSpinner(c, p.Accent, 15, "正在修改密码")
				textT(c, "正在修改密码…").FontSize(11).TextColor(p.Accent).SingleLine()
			}
			ui.Box(c).Grow(1)
		})
		textT(c, "忘记当前密码？请退出登录后使用「找回密码」。").FontSize(9.8).TextColor(p.Text4).Wrap()
	})
}

func cloudFeedbackStatusLabel(status string) string {
	switch status {
	case "processing":
		return "处理中"
	case "resolved":
		return "已解决"
	case "closed":
		return "已关闭"
	default:
		return "待处理"
	}
}

func (a *App) cloudCenterFeedbackTab(c *ui.Context, p palette) {
	// FAQ / 帮助中心（云控内容）
	faqs := a.remote.config.Help.FAQs
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("question-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, fmt.Sprintf("常见问题（%d）", len(faqs))).FontSize(13).Bold().TextColor(p.Text).Grow(1).SingleLine()
		})
		if len(faqs) == 0 {
			textT(c, "暂时没有常见问题，可以在下方直接反馈，或到「关于」页面联系我们。").FontSize(10.5).TextColor(p.Text3).Wrap()
		}
		if a.remote.faqOpen == nil {
			a.remote.faqOpen = map[string]bool{}
		}
		for i, faq := range faqs {
			faq := faq
			key := strings.TrimSpace(faq.ID)
			if key == "" {
				key = fmt.Sprintf("faq-%d", i)
			}
			open := a.remote.faqOpen[key]
			card := ui.Column(c).FillWidth().Padding(9, 11).Gap(5).Radius(9).Background(homeMutedBG(p)).Border(1, p.Border)
			card.Children(func() {
				row := ui.ButtonBase(c).FillWidth().Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("查看 FAQ：" + faq.Question)
				if row.Clicked() {
					a.remote.faqOpen[key] = !open
					a.redraw()
				}
				row.Children(func() {
					iconName := "add-line"
					if open {
						iconName = "subtract-line"
					}
					ui.Icon(c, remixIcon(iconName)).FontSize(13).TextColor(p.Accent).Shrink(0)
					if strings.TrimSpace(faq.Category) != "" {
						badge(c, p, faq.Category, p.Text2, p.Surface3)
					}
					textT(c, faq.Question).FontSize(11.4).Bold().TextColor(p.Text).Grow(1).Wrap()
				})
				if open {
					remoteTextLines(c, p, faq.Answer, 10.6, p.Text2, true)
				}
			})
		}
	})

	// 诊断日志上报
	ui.Column(c).FillWidth().Padding(11, 13).Gap(7).Radius(11).Background(homeMutedBG(p)).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("bug-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "日志与诊断").FontSize(12.3).Bold().TextColor(p.Text).Grow(1).SingleLine()
			btn := cloudSoftButton(c, p, "upload-cloud-line", "上传诊断信息", "上传最近的应用日志，帮助我们排查问题")
			if a.cloud.diagSending {
				btn = btn.Disabled(true)
			}
			if btn.Clicked() && !a.cloud.diagSending {
				a.sendManualDiagnosticReport()
			}
		})
		textT(c, "遇到闪退或异常时，可以上传最近的应用日志，帮助我们定位问题。日志不包含你的工程源码。").FontSize(10).TextColor(p.Text3).Wrap()
		if a.cloud.diagMsg != "" {
			a.homeInfoStrip(c, p, "check-line", a.cloud.diagMsg, p.Success, p.SuccessSoft)
		}
	})

	// 反馈工单
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("feedback-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		textT(c, "意见反馈").FontSize(13).Bold().TextColor(p.Text).Grow(1).SingleLine()
		if a.cloud.hasSession {
			refresh := iconButtonCompact(c, "refresh-line", "刷新反馈", "刷新我的反馈")
			if refresh.Clicked() {
				a.loadFeedbackAsync()
			}
		}
	})
	if a.cloud.fbError != "" {
		a.homeErrorStrip(c, p, a.cloud.fbError, nil)
	}
	if a.cloud.fbMsg != "" {
		a.homeInfoStrip(c, p, "check-line", a.cloud.fbMsg, p.Success, p.SuccessSoft)
	}
	if !a.cloud.hasSession {
		textT(c, "登录后即可提交反馈并查看回复。").FontSize(10.5).TextColor(p.Text3).Wrap()
		return
	}
	ui.Column(c).FillWidth().Padding(11, 13).Gap(8).Radius(11).Background(homeMutedBG(p)).Border(1, p.Border).Children(func() {
		cloudFieldLabel(c, p, "反馈分类", "如：功能建议 / 问题反馈 / 云备份 / 账号")
		ui.TextInput(c, &a.cloud.fbCategory).FillWidth().Height(36).FontSize(12).Background(p.Surface).Border(1, p.Border).Placeholder("例如 功能建议").Label("反馈分类")
		cloudFieldLabel(c, p, "标题", "")
		ui.TextInput(c, &a.cloud.fbTitle).FillWidth().Height(36).FontSize(12).Background(p.Surface).Border(1, p.Border).Placeholder("一句话概括问题").Label("反馈标题")
		cloudFieldLabel(c, p, "详细描述", "复现步骤、现象、期望结果等")
		ui.TextArea(c, &a.cloud.fbContent).FillWidth().Height(96).FontSize(11.3).Background(p.Surface).Border(1, p.Border).Padding(8).Placeholder("请描述你遇到的问题或建议…").Label("反馈内容")
		cloudFieldLabel(c, p, "联系方式（选填）", "QQ / 微信 / 邮箱")
		ui.TextInput(c, &a.cloud.fbContact).FillWidth().Height(36).FontSize(12).Background(p.Surface).Border(1, p.Border).Placeholder("方便我们联系你（选填）").Label("联系方式")
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			send := primaryIconButton(c, "send-plane-line", "提交反馈", "提交反馈（会附带最近的应用日志）")
			if a.cloud.fbSending {
				send = send.Disabled(true)
			}
			if send.Clicked() && !a.cloud.fbSending {
				a.submitCloudFeedback()
			}
			if a.cloud.fbSending {
				loadingSpinner(c, p.Accent, 15, "正在提交反馈")
				textT(c, "正在提交反馈…").FontSize(11).TextColor(p.Accent).SingleLine()
			}
			textT(c, "提交时会附带应用版本与最近日志，不会上传工程源码。").FontSize(9.6).TextColor(p.Text4).Grow(1).SingleLine()
		})
	})

	// 我的工单列表
	if a.cloud.fbLoading && !a.cloud.fbLoaded {
		ui.Row(c).FillWidth().Padding(12, 4).Gap(8).AlignItems(ui.Center).Children(func() {
			loadingSpinner(c, p.Accent, 15, "正在加载反馈")
			textT(c, "正在加载反馈…").FontSize(10.8).TextColor(p.Text3).SingleLine()
		})
	}
	for _, tk := range a.cloud.fbTickets {
		tk := tk
		card := ui.Column(c).FillWidth().Padding(10, 12).Gap(6).Radius(10).Background(homeMutedBG(p)).Border(1, p.Border)
		card.Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				textT(c, fitRunes(tk.Title, 30)).FontSize(11.8).Bold().TextColor(p.Text).Grow(1).SingleLine().Tooltip(tk.Title)
				badge(c, p, cloudFeedbackStatusLabel(tk.Status), p.Accent, p.AccentSoft)
				textT(c, formatCloudRelative(tk.UpdatedAt)).FontSize(9.5).TextColor(p.Text4).Shrink(0).SingleLine()
			})
			textT(c, fmt.Sprintf("#%s · %s", tk.ID, tk.Category)).FontSize(9.5).TextColor(p.Text4).SingleLine().Selectable()
			remoteTextLines(c, p, tk.Content, 10.4, p.Text2, true)
			for _, reply := range tk.Replies {
				who := "我"
				if reply.AuthorType == "admin" {
					who = "TileMCU 团队"
				}
				ui.Column(c).FillWidth().Padding(7, 8).Gap(2).Radius(7).Background(p.Surface).Border(1, p.Border).Children(func() {
					textT(c, who+" · "+formatCloudTime(reply.CreatedAt)).FontSize(9.4).TextColor(p.Text3).SingleLine()
					remoteTextLines(c, p, reply.Message, 10.4, p.Text, true)
				})
			}
			if tk.Status != "closed" {
				if a.cloud.replyTargetID == tk.ID {
					ui.Column(c).FillWidth().Gap(5).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							inp := ui.TextInput(c, &a.cloud.replyDraftText).Grow(1).Height(34).FontSize(11.2).
								Background(p.Surface).Border(1, p.Border).Placeholder("补充说明…").Label("回复反馈")
							inp.OnSubmit(func() { a.replyCloudFeedback(tk.ID) })
							if a.cloud.replyBusy == tk.ID {
								loadingSpinner(c, p.Accent, 14, "正在发送回复")
							} else {
								btn := iconButtonSmall(c, "send-plane-line", "发送", "发送回复")
								if btn.Clicked() {
									a.replyCloudFeedback(tk.ID)
								}
							}
							cancel := iconButtonSmall(c, "close-line", "取消", "取消回复")
							if cancel.Clicked() {
								a.cloud.replyTargetID = ""
								a.cloud.replyDraftText = ""
								a.redraw()
							}
						})
					})
				} else {
					replyBtn := cloudSoftButton(c, p, "chat-3-line", "回复", "补充说明或回复")
					if replyBtn.Clicked() {
						a.cloud.replyTargetID = tk.ID
						a.cloud.replyDraftText = ""
						a.redraw()
					}
				}
			}
		})
	}
}

func (a *App) cloudCenterAccountTab(c *ui.Context, p palette) {
	u := a.cloud.user
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("shield-check-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "账号与登录记录").FontSize(13).Bold().TextColor(p.Text).Grow(1).SingleLine()
		})
		cloudInfoRow(c, p, "用户 ID", emptyDash(u.UserID), true, a)
		cloudInfoRow(c, p, "邮箱", u.Email, true, a)
		cloudInfoRow(c, p, "昵称", cloudUserDisplayName(u), false, a)
		verify := "未验证"
		if u.EmailVerified {
			verify = "已验证"
		}
		cloudInfoRow(c, p, "邮箱状态", verify, false, a)
		cloudInfoRow(c, p, "注册时间", formatCloudTime(u.CreatedAt), false, a)
		cloudInfoRow(c, p, "最近登录", formatCloudTime(u.LastLoginAt), false, a)
		if ip := emptyDash(u.LastLoginIP); ip != "—" {
			cloudInfoRow(c, p, "最近登录 IP", ip, false, a)
		}
		cloudInfoRow(c, p, "我的邀请码", emptyDash(u.InviteCode), true, a)
		if strings.TrimSpace(u.InvitedByCode) != "" {
			cloudInfoRow(c, p, "邀请人", fmt.Sprintf("用户 %s（邀请码 %s）", u.InvitedByUserID, u.InvitedByCode), false, a)
		} else {
			cloudInfoRow(c, p, "邀请人", "无（独立注册）", false, a)
		}
		quotaLine := fmt.Sprintf("%d / %d 个工程（回收站占 %d 个）· 剩余 %d 个", u.ProjectQuotaUsed, u.ProjectQuota, u.TrashProjectCount, u.RemainingProjectSlots)
		if u.InviteBonusProjects > 0 {
			quotaLine += fmt.Sprintf(" · 邀请奖励 +%d", u.InviteBonusProjects)
		}
		cloudInfoRow(c, p, "工程备份份额", quotaLine, false, a)
		cloudInfoRow(c, p, "累计云端占用", fmt.Sprintf("%s（物理上限 %s）", formatFileSize(u.UsedBytes), formatFileSize(u.QuotaBytes)), false, a)
	})

	ui.Column(c).FillWidth().Padding(13, 14).Gap(8).Radius(12).
		Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.3)).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("user-forbid-line")).FontSize(15).TextColor(p.Danger).Shrink(0)
			textT(c, "注销账号").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		})
		textT(c, "注销后账号会被停用并退出所有设备，云端工程数据仍保留备查；邮箱会被释放，可用同一邮箱、昵称和密码重新注册一个全新账号。").FontSize(10.6).TextColor(p.Text3).Wrap()
		row := ui.Row(c).Gap(8).Children(func() {
			deactivate := cloudDangerButton(c, p, "user-forbid-line", "注销账号", "注销当前账号（停用并释放邮箱）")
			if deactivate.Clicked() {
				a.openCloudDeactivateDialog()
			}
		})
		_ = row
	})
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func (a *App) cloudUserCenterDialog(c *ui.Context, p palette) {
	if !a.cloud.userCenterOpen {
		return
	}
	winW, _ := c.Size()
	wide := winW >= 880
	dialogBase(c, &a.cloud.userCenterOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 960, 640)
		panel.Children(func() {
			ui.Column(c).FillHeight().FillWidth().Children(func() {
				if !wide {
					// 窄屏：顶部标题 + 横向标签
					title, _ := a.userCenterTitle()
					ui.Row(c).FillWidth().Height(48).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(homeMutedBG(p)).Children(func() {
						ui.Icon(c, remixIcon("shield-keyhole-line")).FontSize(17).TextColor(p.Accent).Shrink(0)
						textT(c, title).FontSize(14.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
						closeBtn := iconOnlyButton(c, "close-line", "关闭用户中心")
						if closeBtn.Clicked() {
							a.closeUserCenter()
						}
					})
					ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
					ui.Row(c).FillWidth().Shrink(0).Padding(6, 8).Gap(4).Background(p.Surface).Children(func() {
						tabs := []struct{ tab, label, icon string }{
							{cloudTabProfile, "资料", "fingerprint-line"},
							{cloudTabCloud, "云端", "cloud-line"},
							{cloudTabTrash, "回收站", "delete-bin-line"},
							{cloudTabInvite, "邀请", "qr-scan-line"},
							{cloudTabAccount, "账号", "settings-3-line"},
							{cloudTabSecurity, "安全", "shield-check-line"},
							{cloudTabFeedback, "反馈", "send-plane-2-line"},
						}
						for _, tb := range tabs {
							tb := tb
							active := a.cloud.userCenterTab == tb.tab
							b := ui.ButtonBase(c).Grow(1).Height(32).Padding(0, 4).Gap(4).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
								Cursor(ui.CursorPointer).Label("用户中心：" + tb.label)
							hovered := b.Hovered()
							if active {
								b = b.Background(p.AccentSoft)
							} else if hovered {
								b = b.Background(p.Hover)
							}
							if b.Clicked() {
								a.selectUserCenterTab(tb.tab)
							}
							b.Children(func() {
								col := p.Text2
								if active {
									col = p.Accent
								}
								ui.Icon(c, remixIcon(tb.icon)).FontSize(12.5).TextColor(col).Shrink(0)
								textT(c, tb.label).FontSize(11.2).Bold().TextColor(col).SingleLine()
							})
							b = colorsOnly(b)
							_ = pressHoverState(b, b.Pressed(), hovered, 0.025)
						}
					})
					ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
					ui.Scroll(c).Grow(1).FillWidth().Children(func() {
						ui.Column(c).Key("user-center-tab-mobile-"+a.cloud.userCenterTab).FillWidth().Padding(10, 12, 14, 12).Gap(10).
							Transition(paneTransition()).Children(func() {
							a.cloudUserCenterTabContent(c, p, true)
						})
					})
					return
				}
				// 宽屏：左侧用户导航 + 右侧内容
				ui.Row(c).FillHeight().FillWidth().Children(func() {
					u := a.cloud.user
					ui.Column(c).Width(218).FillHeight().Padding(14, 16, 12, 16).Gap(7).Background(homeMutedBG(p)).Children(func() {
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Padding(0, 0, 10, 0).Children(func() {
							ui.Box(c).Width(44).Height(44).Radius(22).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
								textT(c, cloudInitial(u.Nickname, u.Email)).FontSize(18).Bold().TextColor(accentInk(p)).SingleLine()
							})
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								textT(c, fitRunes(cloudUserDisplayName(u), 11)).FontSize(13).Bold().TextColor(p.Text).SingleLine().Tooltip(cloudUserDisplayName(u))
								textT(c, fitRunes(u.Email, 22)).FontSize(9.8).TextColor(p.Text3).SingleLine().Tooltip(u.Email)
							})
						})
						textT(c, "账号中心").FontSize(9.6).Bold().TextColor(p.Text4).LetterSpacing(0.7).SingleLine()
						a.cloudCenterTabItem(c, p, cloudTabProfile, "edit-line", "个人资料")
						a.cloudCenterTabItem(c, p, cloudTabCloud, "cloud-line", "云备份")
						a.cloudCenterTabItem(c, p, cloudTabTrash, "delete-bin-6-line", "回收站")
						a.cloudCenterTabItem(c, p, cloudTabInvite, "sparkling-line", "邀请码")
						a.cloudCenterTabItem(c, p, cloudTabAccount, "shield-check-line", "账号信息")
						a.cloudCenterTabItem(c, p, cloudTabSecurity, "lock-password-line", "账号安全")
						a.cloudCenterTabItem(c, p, cloudTabFeedback, "feedback-line", "帮助与反馈")
						ui.Box(c).Grow(1).FillWidth()
						ui.Box(c).FillWidth().Height(1).Background(p.Border)
						logout := ui.ButtonBase(c).FillWidth().Height(36).Padding(0, 10).Gap(8).Radius(8).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("注销账号")
						logoutHovered := logout.Hovered()
						if logoutHovered {
							logout = logout.Background(p.DangerSoft)
						}
						if logout.Clicked() {
							a.openCloudDeactivateDialog()
						}
						logout.Children(func() {
							ui.Icon(c, remixIcon("user-forbid-line")).FontSize(15).TextColor(p.Danger).Shrink(0)
							textT(c, "注销账号").FontSize(12).Bold().TextColor(p.Danger).Grow(1).SingleLine()
						})
						logout = colorsOnly(logout)
						_ = pressHoverState(logout, logout.Pressed(), logoutHovered, 0.025)
					})
					ui.Box(c).Width(1).FillHeight().Shrink(0).Background(p.Border)
					ui.Column(c).Grow(1).FillHeight().Children(func() {
						title, subtitle := a.userCenterTitle()
						ui.Row(c).FillWidth().Shrink(0).Padding(14, 20, 10, 20).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								textT(c, title).FontSize(17).Bold().TextColor(p.Text).SingleLine()
								textT(c, subtitle).FontSize(10.8).TextColor(p.Text3).Wrap()
							})
							closeBtn := iconOnlyButton(c, "close-line", "关闭用户中心")
							if closeBtn.Clicked() {
								a.closeUserCenter()
							}
						})
						ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
						ui.Scroll(c).Grow(1).FillWidth().Children(func() {
							ui.Column(c).Key("user-center-tab-"+a.cloud.userCenterTab).FillWidth().Padding(12, 20, 18, 20).Gap(12).
								Transition(paneTransition()).Children(func() {
								a.cloudUserCenterTabContent(c, p, false)
							})
						})
					})
				})
			})
		})
	})
}

// ---- Account deactivation confirm dialog ----

func (a *App) cloudDeactivateDialog(c *ui.Context, p palette) {
	if !a.cloud.deactivateOpen {
		return
	}
	dialogBase(c, &a.cloud.deactivateOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 470, 330)
		panel.Children(func() {
			dialogHeader(c, p, "user-forbid-line", "注销账号", "停用当前账号并释放邮箱", func() {
				a.closeCloudDeactivateDialog()
			})
			ui.Column(c).Grow(1).FillWidth().Padding(4, 20, 10, 20).Gap(10).Children(func() {
				ui.Row(c).FillWidth().Padding(10, 12).Gap(8).Radius(9).Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.3)).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("error-warning-line")).FontSize(15).TextColor(p.Danger).Shrink(0)
					textT(c, "注销不是删除账号：旧账号会被禁用且无法再登录，云端工程与备份仍保留在旧账号中；邮箱会被释放，可用同一邮箱重新注册全新账号。").FontSize(10.6).TextColor(p.Text2).Grow(1).Wrap().LineHeight(1.45)
				})
				cloudFieldLabel(c, p, "当前密码", "请输入当前登录密码以确认是本人操作")
				cloudTextField(c, p, &a.cloud.deactivatePassword, "输入当前登录密码", true, a.submitCloudDeactivate, "当前密码")
				if a.cloud.deactivateError != "" {
					a.homeErrorStrip(c, p, a.cloud.deactivateError, nil)
				}
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				cancel := iconButton(c, "close-line", "取消", "取消注销")
				if a.cloud.deactivateBusy {
					cancel = cancel.Disabled(true)
				}
				if cancel.Clicked() && !a.cloud.deactivateBusy {
					a.closeCloudDeactivateDialog()
				}
				deactivate := cloudDangerButton(c, p, "user-forbid-line", "确认注销账号", "确认注销并停用当前账号")
				if a.cloud.deactivateBusy {
					deactivate = deactivate.Disabled(true)
					loadingSpinner(c, p.Danger, 14, "正在注销账号")
				}
				if deactivate.Clicked() && !a.cloud.deactivateBusy {
					a.submitCloudDeactivate()
				}
			})
		})
	})
}

// ---- Confirm dialog ----

func (a *App) cloudConfirmDialog(c *ui.Context, p palette) {
	if !a.cloud.confirmOpen {
		return
	}
	dialogBase(c, &a.cloud.confirmOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 460, 248)
		panel.Children(func() {
			iconName := "error-warning-line"
			if !a.cloud.confirmDanger {
				iconName = "information-line"
			}
			dialogHeader(c, p, iconName, a.cloud.confirmTitle, "", func() {
				a.closeCloudConfirm()
			})
			ui.Column(c).Grow(1).FillWidth().Padding(4, 20, 12, 20).Children(func() {
				textT(c, a.cloud.confirmMessage).FontSize(11.5).TextColor(p.Text2).Wrap().LineHeight(1.5)
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				cancel := iconButton(c, "close-line", "取消", "取消操作")
				if cancel.Clicked() {
					a.closeCloudConfirm()
				}
				if a.cloud.confirmDanger {
					confirm := cloudDangerButton(c, p, "delete-bin-line", a.cloud.confirmLabel, a.cloud.confirmTitle)
					if confirm.Clicked() {
						a.runCloudConfirm()
					}
				} else {
					confirm := primaryIconButton(c, "check-line", a.cloud.confirmLabel, a.cloud.confirmTitle)
					if confirm.Clicked() {
						a.runCloudConfirm()
					}
				}
			})
		})
	})
	if !a.cloud.confirmOpen {
		a.cloud.confirmAction = nil
	}
}

// only referenced to keep time imported for future formatters in this file.
var _ = time.Now
