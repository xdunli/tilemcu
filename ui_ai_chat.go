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
		Tooltip("对话式 AI 工程助手（Ctrl+B）")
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
			textT(c, "AI").FontSize(8.5).Bold().TextColor(ui.Hex("#ffffff")).SingleLine()
		})
	})
	btn = btn.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "robot-2-line", "打开对话式 AI 助手").Chosen() {
			a.openAIPane()
			a.redraw()
		}
		if menuItem(m, "sparkling-line", "发送示例：用 ESP 做显示屏").Chosen() {
			a.openAIPane()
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
	a.aiChatPanelWith(c, p, false)
}

func (a *App) aiChatPanelWith(c *ui.Context, p palette, mobile bool) {
	if !a.aiOpen {
		return
	}
	panel := ui.Column(c)
	if mobile {
		panel = panel.Grow(1).FillWidth().Background(p.Surface)
	} else {
		panel = panel.Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).
			Right(18).Bottom(76).Width(404).Height(574).
			Background(p.Surface).Border(1, p.BorderStrong).Radius(14).
			Shadow(0, 18, 54, 0, ui.RGBA(0, 0, 0, 0.38)).Clip()
	}
	panel.Children(func() {
		// Header
		ui.Row(c).FillWidth().Shrink(0).Padding(10, 12).Gap(8).AlignItems(ui.Center).Background(p.Surface2).Children(func() {
			ui.Box(c).Width(28).Height(28).Radius(8).Background(p.Accent).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon("robot-2-line")).FontSize(16).TextColor(ui.Hex("#ffffff"))
			})
			ui.Column(c).Grow(1).Gap(0).Children(func() {
				textT(c, "AI 工程助手").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
				textT(c, "芯片 "+a.proj.Chip).FontSize(9.6).TextColor(p.Text3).SingleLine()
			})
			var settingsBtn ui.Element
			if mobile {
				settingsBtn = iconOnlyButton(c, "robot-2-line", "AI 设置")
			} else {
				settingsBtn = iconButton(c, "robot-2-line", "AI 设置", "AI API 设置")
			}
			if settingsBtn.Clicked() {
				a.openAISettingsDialog()
			}
			closeBtn := iconOnlyButton(c, "close-line", "收起 AI 助手（对话仍保留在工程中）")
			if closeBtn.Clicked() {
				a.aiOpen = false
				if mobile {
					a.mobilePane = "workspace"
				}
			}
		})
		if aiNeedsAPIKey(a.aiCfg) {
			ui.Row(c).FillWidth().Shrink(0).Padding(5, 10).Gap(6).AlignItems(ui.Center).Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.35)).Children(func() {
				ui.Icon(c, remixIcon("key-2-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
				textT(c, "未配置 API Key").FontSize(9.8).TextColor(p.Danger).Grow(1).SingleLine()
				setup := iconButton(c, "settings-3-line", "去设置", "AI API 设置")
				if setup.Clicked() {
					a.openAISettingsDialog()
				}
			})
		}

		// Conversation stream
		ui.Scroll(c).Grow(1).FillWidth().TrackScroll(&a.aiChatScroll).Children(func() {
			ui.Column(c).FillWidth().Padding(10, 10).Gap(8).Children(func() {
				msgs := a.proj.AIChat
				if len(msgs) == 0 {
					ui.Column(c).FillWidth().Gap(6).Padding(8, 10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						textT(c, AIChatGreeting()).FontSize(11).TextColor(p.Text2).Wrap()
					})
					examples := []string{
						"用 ESP 做显示屏",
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
							textT(c, text).FontSize(10.5).TextColor(p.Text2).SingleLine()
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
					displayContent := msg.Content
					msgCard := msg.Card
					if !isUser {
						// Repair older saved replies that contain internal card-option
						// hints or plain-text option lists without a card object.
						cleaned, recovered := aiNormalizePlainReply(displayContent)
						if cleaned != "" {
							displayContent = cleaned
						}
						if msgCard == nil && recovered != nil {
							msgCard = recovered
						}
						// Older builds could misparse action block labels as bare
						// card buttons (no title, no prompt, ID card-recovered). Do
						// not keep showing those dead buttons.
						if msgCard != nil && msgCard.ID == "card-recovered" &&
							strings.TrimSpace(msgCard.Title) == "" && strings.TrimSpace(msgCard.Prompt) == "" {
							msgCard = nil
						}
						// Older saved turns may end with a text-only promise such as
						// “我现在直接生成完整工程” but no proposal/card. Give that stale
						// message a clickable recovery card instead of forcing the user
						// to type another message manually.
						if msgCard == nil && i == lastIdx && !a.aiChatBusy && aiReplyClaimsProjectGeneration(displayContent) {
							msgCard = &AIChatCard{
								ID:     "card-regen-generation-" + msg.ID,
								Title:  "上一条回复缺少工程方案",
								Prompt: "当前工程没有改动，点击下方按钮补发完整方案。",
								Options: []AIChatOption{
									{Label: "重新生成", Value: "重新生成可执行方案", Description: "直接返回完整积木和确认卡片"},
									{Label: "取消", Value: "__cancel__"},
								},
							}
						}
						// Saved conversations can end with an HTTP error notice (e.g. the
						// upstream 500 from the blink-demo repro). Offer a local recovery
						// button instead of leaving the user with a dead text bubble.
						if msgCard == nil && i == lastIdx && !a.aiChatBusy && aiAssistantIsFailedReply(&msg) && !strings.Contains(displayContent, "未配置") {
							msgCard = &AIChatCard{
								ID:     "card-regen-failed-" + msg.ID,
								Title:  "上一条请求失败，可本地重建",
								Prompt: "当前工程没有改动，点击按钮生成可执行方案。",
								Options: []AIChatOption{
									{Label: "重新生成", Value: "重新生成可执行方案"},
									{Label: "取消", Value: "__cancel__"},
								},
							}
						}
					}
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
						textT(c, role+" · "+msg.At).FontSize(9.2).TextColor(p.Text3).SingleLine()
						if isUser {
							textT(c, displayContent).FontSize(11).TextColor(p.Text).Wrap().Selectable()
						} else {
							aiChatMarkdownView(c, p, displayContent)
						}
						if msgCard != nil {
							card := msgCard
							cardBox := ui.Column(c).FillWidth().Gap(5).Padding(8, 9).Radius(8).Background(p.Surface).Border(1, p.BorderStrong)
							if msg.Kind == "confirm" || strings.HasPrefix(card.ID, "confirm-") {
								cardBox = cardBox.Border(1, p.Warn).Background(p.WarnSoft)
							}
							cardBox.Children(func() {
								if card.Title != "" {
									ui.RichText(c, mdInlineSpans(card.Title, p, 11.2, true)...).Wrap()
								}
								if card.Prompt != "" {
									ui.RichText(c, mdInlineSpans(card.Prompt, p, 10.3, false)...).Wrap()
								}
								isActive := i == lastIdx && !a.aiChatBusy
								if !isActive {
									hint := "已过期"
									if i == lastIdx && a.aiChatBusy {
										hint = "处理中…"
									}
									textT(c, hint).FontSize(9.2).TextColor(p.Text3).SingleLine()
								}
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
												textT(c, o.Label).FontSize(10.3).Bold().TextColor(col).SingleLine()
											})
										}
									})
								}
								if card.AllowInput && isActive {
									textT(c, "或直接输入回复").FontSize(9.5).TextColor(p.Text3).SingleLine()
								}
							})
						}
					})
				}
				if a.aiChatBusy {
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Padding(8, 10).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						loadingSpinner(c, p.Accent, 14, "思考中")
						textT(c, "思考中…").FontSize(10.3).TextColor(p.Text2).Grow(1).SingleLine()
					})
				}
			})
		})

		// Input area
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
		ui.Column(c).FillWidth().Shrink(0).Padding(8, 10, 10, 10).Gap(5).Children(func() {
			input := ui.TextInput(c, &a.aiInput).FillWidth().FontSize(11.5).Label(T("发送给 AI 助手")).
				Placeholder("输入需求…")
			submitted := input.Submitted()
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				hint := "Enter 发送"
				if mobile {
					hint = ""
				}
				textT(c, hint).FontSize(9.3).TextColor(p.Text4).Grow(1).SingleLine()
				clearBtn := iconButtonCompact(c, "delete-bin-line", "清空对话", "清空当前对话")
				if clearBtn.Clicked() && len(a.proj.AIChat) > 0 {
					a.markEdit()
					a.proj.AIChat = nil
					a.proj.AIChatFlow = &AIChatFlow{}
					a.aiInput = ""
				}
				send := primaryIconButton(c, "send-plane-2-line", "发送", "发送")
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
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			aiSettingsSubtitle := "配置仅保存在本机。"
			aiKeyTooltip := "保存在 " + aiUserConfigPath()
			if isBrowserRuntime() {
				aiSettingsSubtitle = "配置仅保存在当前浏览器。"
				aiKeyTooltip = "仅保存在当前浏览器"
			}
			dialogHeader(c, p, "robot-2-line", "AI API 设置",
				aiSettingsSubtitle,
				nil)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 12, 20).Gap(10).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						textT(c, "当前状态").FontSize(11.5).Bold().TextColor(p.Text2).SingleLine()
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
						textT(c, "API 地址").FontSize(10.8).TextColor(p.Text3).SingleLine()
						ui.TextInput(c, &a.aiDraft.Endpoint).FillWidth().Font(monoFont).FontSize(11.5).Label(T("API 地址")).
							Placeholder("https://…/v1/chat/completions").Tooltip(T("OpenAI 兼容接口地址"))
					})
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							textT(c, "模型").FontSize(10.8).TextColor(p.Text3).SingleLine()
							ui.TextInput(c, &a.aiDraft.Model).FillWidth().Font(monoFont).FontSize(11.5).Label(T("模型名称")).
								Placeholder("deepseek-chat / qwen-plus")
						})
						ui.Column(c).Grow(1.4).Gap(3).Children(func() {
							textT(c, "API Key").FontSize(10.8).TextColor(p.Text3).SingleLine()
							keyInput := ui.TextInput(c, &a.aiDraft.APIKey).FillWidth().Font(monoFont).FontSize(11.5).Label(T("API Key")).
								Placeholder(T("你自己的 API Key")).Tooltip(T(aiKeyTooltip))
							keyInput.Password()
						})
					})
					if strings.TrimSpace(a.aiCfg.APIKey) == "" && !(a.aiSource == "builtin" || a.aiSource == "") {
						textT(c, "缺少 API Key。").FontSize(10.4).TextColor(p.Warn).Wrap()
					}
					if a.aiError != "" {
						ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.45)).Children(func() {
							textT(c, "AI 设置错误").FontSize(11.2).Bold().TextColor(p.Danger).SingleLine()
							textT(c, a.aiError).FontSize(10.8).TextColor(p.Text).Wrap()
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				textT(c, "留空保存恢复内置服务").FontSize(9.8).TextColor(p.Text4).Grow(1).SingleLine()
				reset := iconButton(c, "refresh-line", "清空自定义", "清空自定义配置")
				if reset.Clicked() {
					a.aiDraft = AIConfig{}
					a.aiError = ""
				}
				closeBtn := iconButton(c, "close-line", "关闭", "关闭")
				if closeBtn.Clicked() {
					a.aiSettingsOpen = false
				}
				save := primaryIconButton(c, "save-line", "保存设置", "保存设置")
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
