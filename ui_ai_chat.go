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
		if menuItem(m, "sparkling-line", "发送示例：用 STM32 做 OLED 显示 123").Chosen() {
			a.aiOpen = true
			a.aiChatSend("用 STM32 做 OLED 显示 123")
		}
		m.Separator()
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
				ui.Text(c, "AI 工程助手 · 对话式").FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
				ui.Text(c, "芯片 "+a.proj.Chip+" · 对话随工程文件保存").FontSize(9.6).TextColor(p.Text3).SingleLine()
			})
			settingsBtn := iconOnlyButton(c, "settings-3-line", "AI 接口设置（API 地址 / 模型 / Key）")
			if settingsBtn.Clicked() {
				a.openSettingsDialog()
			}
			closeBtn := iconOnlyButton(c, "close-line", "收起 AI 助手（对话仍保留在工程中）")
			if closeBtn.Clicked() {
				a.aiOpen = false
			}
		})
		if a.projectDirty {
			ui.Row(c).FillWidth().Shrink(0).Padding(5, 10).Gap(6).AlignItems(ui.Center).Background(p.WarnSoft).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Warn).Shrink(0)
				ui.Text(c, "当前工程有未保存修改：生成/切换芯片等高危操作会先提醒并由你点击确认。").FontSize(9.8).TextColor(p.Warn).Wrap()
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
						"用 STM32 做 OLED 显示 123",
						"用 8051 做 OLED 显示 XXX",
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
								isActive := i == lastIdx && (a.proj.AIChatFlow == nil || a.proj.AIChatFlow.Stage != "")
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
				if (send.Clicked() || submitted) && strings.TrimSpace(a.aiInput) != "" {
					a.aiChatSend(a.aiInput)
				}
			})
		})
	})
}
