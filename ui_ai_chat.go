package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// aiCanvasButton renders the floating AI assistant entry at the bottom-right
// corner of the visual block editor instead of the old top toolbar button.
func (a *App) aiCanvasButton(c *ui.Context, p palette) {
	btn := ui.ButtonBase(c).Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).
		Right(18).Bottom(16).Width(52).Height(52).Radius(26).
		Background(p.Accent).Border(2, p.Surface).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
		Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.35)).
		Tooltip("打开对话式 AI 工程助手（Ctrl+B）：逐轮确认芯片/外设/字库，可增删改块、创建子程序、切换芯片")
	if btn.Hovered() {
		btn = btn.Background(p.AccentHover)
	}
	if btn.Clicked() {
		a.aiOpen = !a.aiOpen
		a.redraw()
	}
	btn.Children(func() {
		ui.Column(c).Gap(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("robot-2-line")).FontSize(22).TextColor(ui.Hex("#ffffff"))
			ui.Text(c, "AI").FontSize(8.5).Bold().TextColor(ui.Hex("#ffffff")).SingleLine()
		})
	})
	btn = btn.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "robot-2-line", "打开对话式 AI 助手").Chosen() {
			a.aiOpen = true
			a.redraw()
		}
		if menuItem(m, "sparkling-line", "发送示例：用 ESP 做显示屏").Chosen() {
			a.aiOpen = true
			a.aiChatSend("用 ESP 做显示屏")
		}
		m.Separator()
		if menuItem(m, "robot-2-line", "打开 AI API 设置…").Chosen() {
			a.openAISettingsDialog()
		}
		if menuItem(m, "delete-bin-line", "清空当前工程对话记录").Disabled(len(a.proj.AIChat) == 0).Chosen() {
			a.markEdit()
			a.proj.AIChat = nil
			a.proj.AIChatFlow = &AIChatFlow{}
			a.aiInput = ""
			a.status = "已清空当前工程的 AI 对话记录"
		}
		if menuItem(m, "history-line", "打开设置查看操作历史").Chosen() {
			a.openSettingsDialog()
		}
	})
}

// aiChatPanel renders the floating conversational assistant attached to the
// bottom-right of the canvas, above the floating AI button.
func (a *App) aiChatPanel(c *ui.Context, p palette) {
	if !a.aiOpen {
		return
	}
	panel := ui.Column(c).Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).
		Right(18).Bottom(76).Width(404).Height(574).
		Background(p.Surface).Border(1, p.BorderStrong).Radius(14).
		Shadow(0, 18, 54, 0, ui.RGBA(0, 0, 0, 0.38)).Clip()
	panel.Children(func() {
		// Header
		ui.Row(c).FillWidth().Shrink(0).Padding(10, 12).Gap(8).AlignItems(ui.Center).Background(p.Surface2).Children(func() {
			ui.Box(c).Width(28).Height(28).Radius(8).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("robot-2-line")).FontSize(16).TextColor(ui.Hex("#ffffff"))
			})
			ui.Column(c).Grow(1).Gap(0).Children(func() {
				subtitle := "芯片 " + a.proj.Chip + " · 对话随工程文件保存"
				if a.aiChatBusy {
					subtitle = "AI 正在思考… · 芯片 " + a.proj.Chip
				}
				ui.Text(c, "AI 工程助手 · 对话式").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
				ui.Text(c, subtitle).FontSize(9.6).TextColor(p.Text3).SingleLine()
			})
			settingsBtn := iconButton(c, "robot-2-line", "AI 设置", "打开 AI API 设置（接口地址 / 模型 / API Key）")
			if settingsBtn.Clicked() {
				a.openAISettingsDialog()
			}
			closeBtn := iconOnlyButton(c, "close-line", "收起 AI 助手（对话仍保留在工程中）")
			if closeBtn.Clicked() {
				a.aiOpen = false
			}
		})
		if strings.TrimSpace(a.aiCfg.APIKey) == "" {
			ui.Row(c).FillWidth().Shrink(0).Padding(6, 10).Gap(6).AlignItems(ui.Center).Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.35)).Children(func() {
				ui.Icon(c, remixIcon("key-2-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
				ui.Text(c, "尚未配置 AI API Key：对话式助手需要真实大模型才能工作。").FontSize(9.8).TextColor(p.Danger).Grow(1).Wrap()
				setup := iconButton(c, "settings-3-line", "去设置", "打开 AI API 设置")
				if setup.Clicked() {
					a.openAISettingsDialog()
				}
			})
		}
		if a.projectDirty {
			ui.Row(c).FillWidth().Shrink(0).Padding(5, 10).Gap(6).AlignItems(ui.Center).Background(p.WarnSoft).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Warn).Shrink(0)
				ui.Text(c, "当前工程有未保存修改：生成/切换芯片等高危操作会先提醒并由你点击确认。").FontSize(9.8).TextColor(p.Warn).Wrap()
			})
		}
		if a.aiChatBusy {
			ui.Row(c).FillWidth().Shrink(0).Padding(5, 10).Gap(6).AlignItems(ui.Center).Background(p.AccentSoft).Children(func() {
				ui.Icon(c, remixIcon("loader-4-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
				ui.Text(c, "AI 正在理解你的需求并规划动作，请稍候…").FontSize(9.8).TextColor(p.Accent).Wrap()
			})
		}

		// Conversation stream
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(10, 10).Gap(8).Children(func() {
				msgs := a.proj.AIChat
				if len(msgs) == 0 {
					ui.Column(c).FillWidth().Gap(6).Padding(8, 10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						ui.Text(c, AIChatGreeting()).FontSize(11).TextColor(p.Text2).Wrap()
					})
					ui.Text(c, "试试这样说：").FontSize(10.5).Bold().TextColor(p.Text3).SingleLine()
					examples := []string{
						"用 ESP 做显示屏",
						"用 8051 做 OLED 显示 XXX",
						"用 STM32 做 OLED 显示 123",
						"我要轮播，创建数组{123,456,789}，延时5秒",
					}
					for _, ex := range examples {
						text := ex
						chip := ui.ButtonBase(c).FillWidth().Padding(5, 9).Radius(8).Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer)
						if chip.Hovered() {
							chip = chip.Background(p.AccentSoft).Border(1, p.Accent)
						}
						if chip.Clicked() {
							a.aiChatSend(text)
						}
						chip.Children(func() {
							ui.Text(c, text).FontSize(10.5).TextColor(p.Text2).SingleLine()
						})
					}
					return
				}
				start := 0
				if len(msgs) > 40 {
					start = len(msgs) - 40
				}
				lastIdx := len(msgs) - 1
				for i := start; i < len(msgs); i++ {
					msg := msgs[i]
					isUser := msg.Role == "user"
					bubble := ui.Column(c).FillWidth().Gap(4).Padding(7, 9).Radius(10).Border(1, p.Border)
					if isUser {
						bubble = bubble.Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.35))
					} else {
						bubble = bubble.Background(p.Surface2)
					}
					bubble.Children(func() {
						role := "AI 助手"
						if isUser {
							role = "你"
						}
						ui.Text(c, role+" · "+msg.At).FontSize(9.2).TextColor(p.Text3).SingleLine()
						ui.Text(c, msg.Content).FontSize(11).TextColor(p.Text).Wrap().Selectable()
						if msg.Card != nil {
							card := msg.Card
							cardBox := ui.Column(c).FillWidth().Gap(5).Padding(8, 9).Radius(8).Background(p.Surface).Border(1, p.BorderStrong)
							if msg.Kind == "confirm" || strings.HasPrefix(card.ID, "confirm-") {
								cardBox = cardBox.Border(1, p.Warn).Background(p.WarnSoft)
							}
							cardBox.Children(func() {
								if card.Title != "" {
									ui.Text(c, card.Title).FontSize(11.2).Bold().TextColor(p.Text).Wrap()
								}
								if card.Prompt != "" {
									ui.Text(c, card.Prompt).FontSize(10.3).TextColor(p.Text2).Wrap()
								}
								isActive := i == lastIdx && !a.aiChatBusy
								if len(card.Options) > 0 {
									ui.Row(c).FillWidth().Gap(5).Wrap().Children(func() {
										for _, opt := range card.Options {
											o := opt
											ob := ui.ButtonBase(c).Padding(5, 9).Radius(7).Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer)
											if o.Value == "__confirm__" {
												ob = ob.Background(p.Accent).Border(1, p.Accent)
											}
											if ob.Hovered() && isActive {
												if o.Value == "__confirm__" {
													ob = ob.Background(p.AccentHover)
												} else {
													ob = ob.Background(p.AccentSoft).Border(1, p.Accent)
												}
											}
											if !isActive {
												ob = ob.Disabled(true)
											}
											if ob.Clicked() && isActive {
												a.aiChatChoose(o.Value)
											}
											ob.Children(func() {
												col := p.Text
												if o.Value == "__confirm__" {
													col = ui.Hex("#ffffff")
												} else if !isActive {
													col = p.Text3
												}
												ui.Text(c, o.Label).FontSize(10.3).Bold().TextColor(col).SingleLine()
											})
										}
									})
								}
								if card.AllowInput && isActive {
									ui.Text(c, "也可直接在下方输入框回复（"+firstNonEmpty(card.Placeholder, "输入内容")+"）").FontSize(9.5).TextColor(p.Text3).Wrap()
								}
							})
						}
					})
				}
			})
		})

		// Input area
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
		ui.Column(c).FillWidth().Shrink(0).Padding(8, 10, 10, 10).Gap(6).Children(func() {
			input := ui.TextInput(c, &a.aiInput).FillWidth().FontSize(11.5).Label("发送给 AI 助手").
				Placeholder("描述需求，例如：用 STM32 做 OLED 显示 123；或回答卡片问题")
			submitted := input.Submitted()
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Enter 发送 · 高危操作必须点击卡片").FontSize(9.3).TextColor(p.Text4).Grow(1).SingleLine()
				clearBtn := iconButtonCompact(c, "delete-bin-line", "清空对话", "清空当前工程的 AI 对话记录（不会改变画布）")
				if clearBtn.Clicked() && len(a.proj.AIChat) > 0 {
					a.markEdit()
					a.proj.AIChat = nil
					a.proj.AIChatFlow = &AIChatFlow{}
					a.aiInput = ""
				}
				send := primaryIconButton(c, "send-plane-2-line", "发送", "发送给对话式 AI 助手")
				if a.aiChatBusy {
					send = send.Disabled(true)
				}
				if (send.Clicked() || submitted) && !a.aiChatBusy && strings.TrimSpace(a.aiInput) != "" {
					a.aiChatSend(a.aiInput)
				}
			})
		})
	})
}

// aiSettingsDialog is the explicit, always-visible AI API configuration modal
// (endpoint / model / API key). It is opened from the main toolbar and from the
// conversational assistant panel header.
func (a *App) aiSettingsDialog(c *ui.Context, p palette) {
	if !a.aiSettingsOpen {
		return
	}
	ui.DialogBase(c, &a.aiSettingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 660, 470)
		panel.Children(func() {
			dialogHeader(c, p, "robot-2-line", "AI API 设置",
				"内置 AI 服务开箱即用；填写并保存自己的 API 地址、模型与 API Key 后，将只使用你的配置，不再调用内置服务。配置只保存在本机用户目录，不会随工程文件导出或上传。",
				func() { a.aiSettingsOpen = false })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 12, 20).Gap(10).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "当前状态").FontSize(11.5).Bold().TextColor(p.Text2).SingleLine()
						switch {
						case a.aiSource == "builtin" || a.aiSource == "":
							badge(c, p, "正在使用内置 AI 服务", p.Success, p.SuccessSoft)
						case a.aiSource == "env":
							if strings.TrimSpace(a.aiCfg.APIKey) == "" {
								badge(c, p, "环境变量配置 · 未填写 API Key", p.Warn, p.WarnSoft)
							} else {
								badge(c, p, "环境变量覆盖 · 已配置", p.Accent, p.AccentSoft)
							}
						default:
							if strings.TrimSpace(a.aiCfg.APIKey) == "" {
								badge(c, p, "自定义配置 · 未填写 API Key", p.Warn, p.WarnSoft)
							} else {
								badge(c, p, "正在使用自定义 AI 配置", p.Accent, p.AccentSoft)
							}
						}
					})
					ui.Column(c).FillWidth().Gap(3).Children(func() {
						ui.Text(c, "API 地址（完整 chat/completions URL）").FontSize(10.8).TextColor(p.Text3).SingleLine()
						ui.TextInput(c, &a.aiDraft.Endpoint).FillWidth().Font(monoFont).FontSize(11.5).Label("API 地址").
							Placeholder("https://your-api.example.com/v1/chat/completions").Tooltip("填写你自己的 OpenAI 兼容 chat/completions 接口地址")
					})
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, "模型名称").FontSize(10.8).TextColor(p.Text3).SingleLine()
							ui.TextInput(c, &a.aiDraft.Model).FillWidth().Font(monoFont).FontSize(11.5).Label("模型名称").
								Placeholder("例如 deepseek-chat / qwen-plus").Tooltip("填写你自己的模型名称")
						})
						ui.Column(c).Grow(1.4).Gap(3).Children(func() {
							ui.Text(c, "API Key").FontSize(10.8).TextColor(p.Text3).SingleLine()
							keyInput := ui.TextInput(c, &a.aiDraft.APIKey).FillWidth().Font(monoFont).FontSize(11.5).Label("API Key").
								Placeholder("输入你自己的 API Key").Tooltip("仅保存在本机 " + aiUserConfigPath())
							keyInput.Password()
						})
					})
					switch {
					case a.aiSource == "builtin" || a.aiSource == "":
						ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Text(c, "当前使用内置 AI 服务，无需填写即可使用。只要填写任意一项并保存，就会切换为你自己的自定义配置；自定义配置不会读取或复用内置密钥。").FontSize(10.4).TextColor(p.Text3).Wrap()
						})
					case strings.TrimSpace(a.aiCfg.APIKey) == "":
						ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.WarnSoft).Border(1, alphaColor(p.Warn, 0.45)).Children(func() {
							ui.Text(c, "当前为自定义配置，但尚未填写你自己的 API Key。自定义配置不会使用内置密钥，请在下方填写后保存并重新打开本窗口。").FontSize(10.4).TextColor(p.Warn).Wrap()
						})
					default:
						ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Text(c, "当前使用你保存的自定义配置，内置密钥不会发送到你的接口。全部留空并保存可清除自定义配置，恢复使用内置 AI 服务。").FontSize(10.4).TextColor(p.Text3).Wrap()
						})
					}
					ui.Text(c, "提示：AI 助手会读取当前工程积木与对话上下文，并返回 JSON 动作；替换工程、切换芯片、删除积木等高危动作必须由你点击确认卡片后才会执行。").FontSize(10.5).TextColor(p.Text3).Wrap()
					if a.aiError != "" {
						ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.45)).Children(func() {
							ui.Text(c, "AI 设置错误").FontSize(11.2).Bold().TextColor(p.Danger).SingleLine()
							ui.Text(c, a.aiError).FontSize(10.8).TextColor(p.Text).Wrap()
						})
					}
					ui.Text(c, "自定义配置保存位置："+aiUserConfigPath()).FontSize(9.8).TextColor(p.Text4).SingleLine().Tooltip(aiUserConfigPath())
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "全部留空并保存 = 恢复内置 AI 服务").FontSize(9.8).TextColor(p.Text4).Grow(1).SingleLine()
				reset := iconButton(c, "refresh-line", "清空自定义", "清空下面填写的内容；点击保存后恢复使用内置 AI 服务")
				if reset.Clicked() {
					a.aiDraft = AIConfig{}
					a.aiError = ""
				}
				closeBtn := iconButton(c, "close-line", "关闭", "关闭 AI 设置")
				if closeBtn.Clicked() {
					a.aiSettingsOpen = false
				}
				save := primaryIconButton(c, "save-line", "保存设置", "保存 AI 接口设置并立即用于对话式 AI 助手")
				if save.Clicked() {
					a.saveAISettings()
					if a.aiError == "" {
						a.aiSettingsOpen = false
						a.redraw()
					}
				}
			})
		})
	})
}
