package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func modalCard(panel ui.Element, p palette, width, height float32) ui.Element {
	e := panel.Width(width).Height(height).MaxWidthPercent(94).MaxHeightPercent(92).Padding(0).Gap(0).Radius(14).
		Background(p.Surface).Border(1, p.BorderStrong).Shadow(0, 18, 54, 0, ui.RGBA(0, 0, 0, 0.32)).Clip()
	return e
}

func dialogHeader(c *ui.Context, p palette, iconName, title, hint string, close func()) {
	ui.Row(c).FillWidth().Shrink(0).Padding(14, 20, 8, 20).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Box(c).Width(36).Height(36).Radius(9).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon(iconName)).FontSize(20).TextColor(p.Accent)
		})
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(16).Bold().TextColor(p.Text).SingleLine()
			if hint != "" {
				ui.Text(c, hint).FontSize(11.3).TextColor(p.Text3).Wrap()
			}
		})
		closeBtn := iconOnlyButton(c, "close-line", "关闭")
		if closeBtn.Clicked() {
			close()
		}
	})
}

func dialogFooterRow(c *ui.Context, p palette, children func()) {
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
	ui.Row(c).FillWidth().Shrink(0).Padding(10, 20, 12, 20).Gap(8).AlignItems(ui.Center).Children(children)
}

// ================= Pinout dialog =================

type pinPadLayout struct {
	Name  string
	Pad   ui.Rect
	Label ui.Rect
	Click ui.Rect
	Left  bool
}

func layoutChipPins(pins []string, w, h float32) (ui.Rect, []pinPadLayout) {
	var body ui.Rect
	if len(pins) == 0 || w < 40 || h < 40 {
		return body, nil
	}
	n := len(pins)
	leftN := (n + 1) / 2
	rightN := n - leftN
	rows := leftN
	if rightN > rows {
		rows = rightN
	}
	topMargin := float32(26)
	bottomMargin := float32(22)
	rowH := (h - topMargin - bottomMargin) / float32(rows)
	if rowH > 22 {
		rowH = 22
	}
	if rowH < 9 {
		rowH = 9
	}
	totalH := rowH * float32(rows)
	bodyW := float32(150)
	if w < 540 {
		bodyW = w * 0.30
		if bodyW < 110 {
			bodyW = 110
		}
	}
	bodyH := totalH + 22
	if bodyH < 130 {
		bodyH = 130
	}
	body = ui.Rect{X: w/2 - bodyW/2, Y: (h - bodyH) / 2, W: bodyW, H: bodyH}
	padW, padH := float32(24), float32(8)
	pads := make([]pinPadLayout, 0, n)
	for i, name := range pins {
		left := i < leftN
		row := i
		if !left {
			row = i - leftN
		}
		rowTop := body.Y + 12 + float32(row)*rowH
		padY := rowTop + rowH/2 - padH/2
		var padX, labelX, clickX float32
		if left {
			padX = body.X - padW - 2
			clickX = body.X - 176
			if clickX < 0 {
				clickX = 0
			}
			labelX = padX - 8 - approxTextW(name, 10.5)
		} else {
			padX = body.X + body.W + 2
			clickX = body.X + body.W - 2
			labelX = padX + padW + 8
		}
		clickW := float32(178)
		if left && body.X < 178 {
			clickW = body.X
		}
		pads = append(pads, pinPadLayout{
			Name:  name,
			Pad:   ui.Rect{X: padX, Y: padY, W: padW, H: padH},
			Label: ui.Rect{X: labelX, Y: padY - 6, W: approxTextW(name, 10.5), H: 20},
			Click: ui.Rect{X: clickX, Y: rowTop, W: clickW, H: rowH},
			Left:  left,
		})
	}
	return body, pads
}

func approxTextW(s string, size float32) float32 {
	var r float32
	for _, ch := range s {
		if ch > 127 {
			r += size * 0.96
		} else {
			r += size * 0.58
		}
	}
	return r
}

func pinKindColor(kind string, p palette) ui.Color {
	switch kind {
	case "system":
		return ui.Hex("#a78bfa")
	case "power":
		return ui.Hex("#f87171")
	case "gnd":
		return ui.Hex("#94a3b8")
	default:
		return p.Accent
	}
}

func (a *App) pinoutDialog(c *ui.Context, p palette) {
	if !a.pinoutOpen {
		return
	}
	chip := ChipByName(a.proj.Chip)
	if chip == nil {
		return
	}
	// Choose a sensible default selected pin.
	if a.pinoutPin == "" || !chip.HasPin(a.pinoutPin) {
		uses := a.pinUsesForUI()
		issues := a.projectIssuesForUI()
		picked := ""
		for _, is := range issues {
			if is.Severity == "error" && strings.HasPrefix(is.Message, "引脚 ") {
				fields := strings.Fields(is.Message)
				if len(fields) >= 2 && chip.HasPin(fields[1]) {
					picked = fields[1]
					break
				}
			}
		}
		if picked == "" {
			for _, u := range uses {
				if chip.HasPin(u.Pin) {
					picked = u.Pin
					break
				}
			}
		}
		if picked == "" {
			picked = chip.Pins[0]
		}
		a.pinoutPin = picked
	}

	ui.DialogBase(c, &a.pinoutOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 960, 650)
		panel.Children(func() {
			dialogHeader(c, p, "map-pin-line", "引脚图 · "+chip.Name,
				fmt.Sprintf("%s · %s · %d 个引脚 · 点击左侧引脚查看说明、占用与冲突修复方案（左大图，右信息）", chip.Package, chip.Core, len(chip.Pins)),
				func() { a.pinoutOpen = false })
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				// Left: large pin diagram.
				ui.Column(c).Grow(1).FillHeight().Padding(12).Gap(8).Children(func() {
					ui.Row(c).FillWidth().Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
						legendItem(c, p, "未占用", p.Surface2, p.Accent, false)
						legendItem(c, p, "已占用", p.Success, p.Success, true)
						legendItem(c, p, "冲突", p.Danger, p.Danger, true)
						legendItem(c, p, "系统/晶振", ui.Hex("#a78bfa"), ui.Hex("#a78bfa"), true)
						ui.Box(c).Grow(1)
						ui.Text(c, "引脚图仅显示当前目标芯片的可用引脚").FontSize(10.3).TextColor(p.Text4).SingleLine()
					})
					diagram := ui.Box(c).Grow(1).FillWidth().Background(p.CanvasBg).Border(1, p.Border).Radius(10).Clip()
					diagram = diagram.Draw(func(pt *ui.Painter, r ui.Rect) {
						a.drawPinout(pt, r, p)
					}).HandleInput(func(ev ui.InputEvent) bool {
						if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
							for name, rect := range a.pinoutRects {
								if ev.X >= rect.X && ev.X <= rect.X+rect.W && ev.Y >= rect.Y && ev.Y <= rect.Y+rect.H {
									a.pinoutPin = name
									return true
								}
							}
						}
						return false
					})
					_ = diagram
				})
				ui.Box(c).Width(1).FillHeight().Background(p.Border)
				// Right: details for selected pin.
				ui.Column(c).Width(318).FillHeight().Shrink(0).Background(p.Surface2).Padding(14).Gap(10).Children(func() {
					ui.Scroll(c).Grow(1).FillWidth().Children(func() {
						ui.Column(c).FillWidth().Gap(10).Padding(0, 2, 12, 2).Children(func() {
							a.pinoutDetails(c, p, chip, a.pinoutPin)
						})
					})
					ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "共 "+fmt.Sprintf("%d", len(chip.Pins))+" 个引脚").FontSize(10.5).TextColor(p.Text4).Grow(1).SingleLine()
						done := primaryIconButton(c, "check-line", "完成", "关闭引脚图")
						if done.Clicked() {
							a.pinoutOpen = false
						}
					})
				})
			})
		})
	})
}

func legendItem(c *ui.Context, p palette, label string, bg, fg ui.Color, filled bool) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		dot := ui.Box(c).Width(10).Height(10).Radius(3).Border(1, fg)
		if filled {
			dot = dot.Background(bg)
		}
		_ = dot
		ui.Text(c, label).FontSize(10).TextColor(p.Text3).SingleLine()
	})
}

func (a *App) drawPinout(pt *ui.Painter, r ui.Rect, p palette) {
	if r.W < 40 || r.H < 40 {
		return
	}
	chip := ChipByName(a.proj.Chip)
	if chip == nil {
		return
	}
	uses := a.pinUsesForUI()
	useCount := map[string]int{}
	for _, u := range uses {
		useCount[u.Pin]++
	}
	conflicts := map[string]bool{}
	for _, is := range a.projectIssuesForUI() {
		if is.Severity == "error" && strings.HasPrefix(is.Message, "引脚 ") {
			fields := strings.Fields(is.Message)
			if len(fields) >= 2 {
				conflicts[fields[1]] = true
			}
		}
	}
	selected := a.pinoutPin
	body, pads := layoutChipPins(chip.Pins, r.W, r.H)
	rects := make(map[string]ui.Rect, len(pads))
	pt.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
		pt.Fill(ui.Rect{X: 0, Y: 0, W: r.W, H: r.H}, p.CanvasBg, 0)
		// Soft glow behind the chip body.
		pt.Fill(ui.Rect{X: body.X - 10, Y: body.Y - 10, W: body.W + 20, H: body.H + 20}, alphaColor(p.Accent, 0.06), 18)
		pt.Fill(body, p.Surface2, 12)
		pt.Stroke(body, p.BorderStrong, 12, 1.6)
		// Pin-1 marker.
		notch := ui.Path{}
		notch.Circle(body.X+14, body.Y+14, 4)
		pt.StrokePath(&notch, 1.4, p.Text4)

		name := fitRunes(chip.Name, int((body.W-18)/(13*0.62)))
		nameSize := float32(13.5)
		if approxTextW(name, nameSize) > body.W-16 {
			nameSize = 11.5
		}
		pt.Text(body.X+(body.W-approxTextW(name, nameSize))/2, body.Y+body.H/2-20, name, nameSize, p.Text)
		sub := fitRunes(chip.Core, int((body.W-14)/(9.5*0.62)))
		pt.Text(body.X+(body.W-approxTextW(sub, 9.5))/2, body.Y+body.H/2+2, sub, 9.5, p.Text3)
		sub2 := fitRunes(chip.Package, int((body.W-14)/(9.2*0.62)))
		pt.Text(body.X+(body.W-approxTextW(sub2, 9.2))/2, body.Y+body.H/2+18, sub2, 9.2, p.Text4)

		for _, pad := range pads {
			rects[pad.Name] = pad.Click
			col := pinKindColor(chip.KindOfPin(pad.Name), p)
			used := useCount[pad.Name] > 0
			conflict := conflicts[pad.Name]
			if conflict {
				col = p.Danger
			} else if used && chip.KindOfPin(pad.Name) == "gpio" {
				col = p.Success
			}
			if used || conflict {
				pt.Fill(pad.Pad, col, 3)
			} else {
				pt.Fill(pad.Pad, p.CanvasBg, 3)
				pt.Stroke(pad.Pad, col, 3, 1.4)
			}
			labelCol := p.Text2
			if used {
				labelCol = p.Text
			}
			if conflict {
				labelCol = p.Danger
			}
			if pad.Name == selected {
				ring := ui.Rect{X: pad.Pad.X - 4, Y: pad.Pad.Y - 5, W: pad.Pad.W + 8, H: pad.Pad.H + 10}
				pt.Stroke(ring, p.Accent, 5, 2)
				labelCol = p.Accent
			}
			pt.Text(pad.Label.X, pad.Label.Y, pad.Name, 10.5, labelCol)
			if conflict {
				var tri ui.Path
				cx := pad.Pad.X - 7
				if pad.Left {
					// marker sits between label and pad
					cx = pad.Pad.X - 8
				} else {
					cx = pad.Pad.X + pad.Pad.W + 4
				}
				tri.MoveTo(cx, pad.Pad.Y+4)
				tri.LineTo(cx+6, pad.Pad.Y-2)
				tri.LineTo(cx+6, pad.Pad.Y+10)
				tri.Close()
				pt.FillPath(&tri, p.Danger)
			}
		}
	})
	a.pinoutRects = rects
}

func (a *App) pinoutDetails(c *ui.Context, p palette, chip *ChipSpec, pin string) {
	if pin == "" {
		ui.Text(c, "点击左侧引脚查看详细信息").FontSize(12).TextColor(p.Text3)
		return
	}
	kind := chip.KindOfPin(pin)
	kindLabel := "通用 I/O"
	if kind == "system" {
		kindLabel = "系统 / 晶振 / 调试"
	}
	// Header card.
	pinCard := ui.Column(c).FillWidth().Gap(5).Padding(10).Radius(10).Background(p.Surface).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, pin).Font(monoFont).FontSize(20).Bold().TextColor(p.Accent).SingleLine().Grow(1)
			badge(c, p, kindLabel, p.Text2, p.Surface2)
		})
		ui.Text(c, chip.PinNote(pin)).FontSize(11.5).TextColor(p.Text2).Wrap()
	})
	pinCard.ContextMenu(func(m *ui.Menu) {
		if menuItem(m, "map-pin-line", "复制引脚名").Chosen() {
			a.copyTextValue("引脚名", pin)
		}
		if menuItem(m, "clipboard-line", "复制引脚说明").Chosen() {
			a.copyTextValue("引脚说明", fmt.Sprintf("%s · %s · %s", chip.Name, pin, chip.PinNote(pin)))
		}
	})

	uses := []PinUse{}
	for _, u := range a.pinUsesForUI() {
		if u.Pin == pin {
			uses = append(uses, u)
		}
	}
	// Pin-specific issues (conflicts).
	issues := []Issue{}
	for _, is := range a.projectIssuesForUI() {
		if is.Severity == "error" && strings.HasPrefix(is.Message, "引脚 "+pin+" ") {
			issues = append(issues, is)
		}
	}

	if len(issues) > 0 {
		ui.Column(c).FillWidth().Gap(6).Padding(9).Radius(9).Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.45)).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(14).TextColor(p.Danger).Shrink(0)
				ui.Text(c, "检测到引脚冲突").FontSize(11.8).Bold().TextColor(p.Danger).SingleLine()
			})
			for _, is := range issues {
				ui.Text(c, is.Message).FontSize(10.8).TextColor(p.Text).Wrap()
				for _, fix := range is.Fixes {
					fix := fix
					fg := p.Accent
					if fix.Delete {
						fg = p.Danger
					}
					btn := ui.ButtonBase(c).FillWidth().Padding(5, 8).Gap(6).Radius(6).AlignItems(ui.Center).Background(p.Surface).Border(1, p.BorderStrong).Cursor(ui.CursorPointer)
					if btn.Hovered() {
						btn = btn.Background(p.AccentSoft).Border(1, p.Accent)
					}
					if btn.Clicked() {
						a.applyFix(fix)
					}
					btn.Children(func() {
						ui.Icon(c, remixIcon("tools-line")).FontSize(12).TextColor(fg).Shrink(0)
						ui.Text(c, "修复").FontSize(10).Bold().TextColor(fg).Shrink(0)
						ui.Text(c, fix.Label).FontSize(11).TextColor(p.Text2).Grow(1).SingleLine().Tooltip(fix.Label)
					})
				}
			}
		})
	}

	ui.Text(c, fmt.Sprintf("该引脚被使用 %d 次", len(uses))).FontSize(11.8).Bold().TextColor(p.Text2).SingleLine()
	if len(uses) == 0 {
		ui.Text(c, "该引脚当前未被框图占用。可在画布上添加 GPIO、总线或无线模块初始化积木，并在右侧属性检查器里选择此引脚。").FontSize(11).TextColor(p.Text3).Wrap()
		return
	}
	for _, u := range uses {
		use := u
		useCard := ui.Column(c).FillWidth().Gap(3).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, use.Role).FontSize(11.5).Bold().TextColor(p.Text2).Grow(1).SingleLine()
				if use.Category == "gpio" {
					badge(c, p, "可共享 GPIO", p.Success, p.SuccessSoft)
				} else {
					badge(c, p, "独占外设", p.Accent, p.AccentSoft)
				}
			})
			ui.Text(c, use.RoutineName+" · "+use.BlockLabel).FontSize(10.6).TextColor(p.Text3).Wrap()
			if use.BlockID != "" {
				loc := iconButtonSmall(c, "layout-grid-line", "在画布定位此代码块", "关闭引脚图并定位到对应代码块")
				if loc.Clicked() {
					a.pinoutOpen = false
					a.gotoBlock(use.RoutineID, use.BlockID)
				}
			}
		})
		useCard.ContextMenu(func(m *ui.Menu) {
			if use.BlockID != "" {
				if menuItem(m, "layout-grid-line", "在画布定位此代码块").Chosen() {
					a.pinoutOpen = false
					a.gotoBlock(use.RoutineID, use.BlockID)
				}
			}
			if menuItem(m, "clipboard-line", "复制引脚占用信息").Chosen() {
				a.copyTextValue("引脚占用信息", fmt.Sprintf("%s · %s · %s / %s", pin, use.Role, use.RoutineName, use.BlockLabel))
			}
		})
	}
}

// ================= AI dialog =================

func (a *App) aiDialog(c *ui.Context, p palette) {
	if !a.aiOpen {
		return
	}
	ui.DialogBase(c, &a.aiOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 800, 700)
		panel.Children(func() {
			dialogHeader(c, p, "robot-2-line", "AI 生成版图",
				"用中文描述想要的工程功能，AI 返回积木与连线并自动排版。需求里写明芯片（如 ESP8266 / ESP32-S3 / STM32F407）会自动切换目标芯片；未写明则沿用当前工程芯片。",
				func() { a.aiOpen = false })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 12, 20).Gap(10).Children(func() {
					ui.Text(c, "功能描述").FontSize(11.8).Bold().TextColor(p.Text2).SingleLine()
					ta := ui.TextArea(c, &a.aiPrompt).FillWidth().Height(112).FontSize(12.5).Label("功能描述").
						Placeholder("例如：PA5 接 LED，上电初始化后每 500ms 翻转一次；同时用 USART1 每 1 秒打印一次 counter 计数。")
					_ = ta
					ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
						examples := []string{
							"PA5 接 LED，每 500ms 翻转一次",
							"用 ESP8266 做一个每 2 秒翻转 GPIO2 LED 的工程",
							"PA0 采集 ADC，并通过 USART1 每秒打印电压值",
							"用 Ra-01 LoRa 模块初始化并每 2 秒发送一次 hello",
							"初始化 BU03 UWB 模块并循环测距，通过串口打印距离",
						}
						for _, ex := range examples {
							text := ex
							chip := ui.ButtonBase(c).Padding(5, 9).Radius(13).Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer).Tooltip("点击填入示例描述")
							if chip.Hovered() {
								chip = chip.Background(p.AccentSoft).Border(1, p.Accent)
							}
							if chip.Clicked() {
								a.aiPrompt = text
							}
							chip.Children(func() {
								ui.Text(c, text).FontSize(10.8).TextColor(p.Text2).SingleLine()
								chip = chip.ContextMenu(func(m *ui.Menu) {
									if menuItem(m, "edit-line", "填入此示例描述").Chosen() {
										a.aiPrompt = text
									}
									m.Separator()
									if menuItem(m, "clipboard-line", "复制示例描述").Chosen() {
										a.copyTextValue("示例描述", text)
									}
								})
							})
						}
					})
					ui.Text(c, "目标芯片："+a.proj.Chip+"。AI 会根据需求描述自动识别芯片并切换。").FontSize(10.8).TextColor(p.Text3).Wrap()
					if detected := DetectChipFromPrompt(a.aiPrompt); detected != nil {
						if detected.Name != a.proj.Chip {
							ui.Text(c, "已识别需求芯片："+detected.Name+"（生成时会从 "+a.proj.Chip+" 切换为该芯片并新建未保存工程）").FontSize(10.8).Bold().TextColor(p.Accent).Wrap()
						} else {
							ui.Text(c, "已识别需求芯片："+detected.Name+"（与当前工程芯片一致）").FontSize(10.8).TextColor(p.Success).Wrap()
						}
					} else {
						ui.Text(c, "未在需求中指定芯片时沿用当前工程芯片；例如写「做 ESP8266 的工程」会自动切换为 ESP8266EX。").FontSize(10.5).TextColor(p.Text3).Wrap()
					}
					ui.Text(c, "生成结果会作为新的未保存工程替换当前画布（Ctrl+Z 可撤销）；如果当前工程有未保存修改，点击生成时会先弹出保存确认。").FontSize(10.5).TextColor(p.Text3).Wrap()
					if a.projectDirty {
						ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.WarnSoft).Border(1, alphaColor(p.Warn, 0.45)).Children(func() {
							ui.Text(c, "当前工程有未保存修改：生成前会询问「保存并继续 / 不保存，继续 / 取消」。").FontSize(10.8).TextColor(p.Warn).Wrap()
						})
					}

					// Custom API configuration.
					ui.Column(c).FillWidth().Gap(8).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "AI 接口设置（可自定义）").FontSize(12).Bold().TextColor(p.Text2).Grow(1).SingleLine()
							switch {
							case a.aiSource == "builtin" || a.aiSource == "":
								badge(c, p, "使用内置 AI 服务", p.Success, p.SuccessSoft)
							case strings.TrimSpace(a.aiCfg.APIKey) == "":
								badge(c, p, "自定义配置 · 未填写 Key", p.Warn, p.WarnSoft)
							default:
								badge(c, p, "使用自定义配置", p.Accent, p.AccentSoft)
							}
						})
						ui.Text(c, "留空并使用内置服务；填写并保存后只使用你自己的接口与 API Key，不会复用内置密钥。").FontSize(10.5).TextColor(p.Text3).Wrap()
						ui.Text(c, "API 地址（完整 chat/completions URL）").FontSize(10.5).TextColor(p.Text3).SingleLine()
						ui.TextInput(c, &a.aiDraft.Endpoint).FillWidth().Font(monoFont).FontSize(11.5).Label("API 地址").Placeholder("https://your-api.example.com/v1/chat/completions")
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							ui.Column(c).Grow(1).Gap(3).Children(func() {
								ui.Text(c, "模型名称").FontSize(10.5).TextColor(p.Text3).SingleLine()
								ui.TextInput(c, &a.aiDraft.Model).FillWidth().Font(monoFont).FontSize(11.5).Label("模型名称").Placeholder("例如 deepseek-chat / qwen-plus")
							})
							ui.Column(c).Grow(1.5).Gap(3).Children(func() {
								ui.Text(c, "API Key").FontSize(10.5).TextColor(p.Text3).SingleLine()
								keyInput := ui.TextInput(c, &a.aiDraft.APIKey).FillWidth().Font(monoFont).FontSize(11.5).Label("API Key").Placeholder("输入你自己的 API Key")
								keyInput.Password()
							})
						})
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							saveBtn := iconButtonSmall(c, "save-line", "保存为默认设置", "写入本机用户配置；全部留空保存则恢复内置服务")
							if saveBtn.Clicked() {
								a.saveAISettings()
							}
							resetBtn := iconButtonSmall(c, "refresh-line", "清空自定义", "清空自定义字段，保存后恢复使用内置 AI 服务")
							if resetBtn.Clicked() {
								a.aiDraft = AIConfig{}
								a.aiError = ""
							}
							ui.Text(c, "保存位置："+aiUserConfigPath()).FontSize(9.8).TextColor(p.Text4).Grow(1).SingleLine().Tooltip(aiUserConfigPath())
						})
					})
					if a.aiError != "" {
						ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.DangerSoft).Border(1, alphaColor(p.Danger, 0.45)).Children(func() {
							ui.Text(c, "生成失败").FontSize(11.5).Bold().TextColor(p.Danger).SingleLine()
							ui.Text(c, a.aiError).FontSize(11).TextColor(p.Text).Wrap()
						})
					}
					if a.aiSummary != "" {
						ui.Text(c, a.aiSummary).FontSize(10.8).TextColor(p.Text3).Wrap()
					}
				})
			})
			dialogFooterRow(c, p, func() {
				if a.aiGenerating {
					ui.Text(c, "AI 正在生成版图，请稍候…").FontSize(11.5).TextColor(p.Accent).Grow(1).SingleLine()
					stop := iconButton(c, "close-circle-line", "停止等待", "停止等待 AI 返回")
					if stop.Clicked() {
						a.cancelAIGeneration()
					}
					return
				}
				ui.Text(c, "快捷键 Ctrl+B 打开本窗口").FontSize(10.5).TextColor(p.Text4).Grow(1).SingleLine()
				cancel := iconButton(c, "close-line", "取消", "关闭 AI 版图弹窗")
				if cancel.Clicked() {
					a.aiOpen = false
				}
				genBtn := primaryIconButton(c, "sparkling-line", "生成版图", "调用 AI 生成积木版图（Ctrl+Enter）")
				if genBtn.Clicked() {
					a.runAILayout()
				}
			})
		})
	})
}

// ================= Source file dialog =================

func (a *App) sourceIsExtra(path string) bool {
	_, ok := a.proj.ExtraSources[path]
	return ok
}

func (a *App) sourceDialog(c *ui.Context, p palette) {
	if !a.sourceOpen {
		return
	}
	path := a.sourcePath
	isExtra := a.sourceIsExtra(path)
	_, isImported := a.proj.ImportedFiles[path]
	_, isBin := a.proj.ImportedBin[path]
	changed := false
	if !isBin && !a.sourceReadOnly {
		if v, ok := a.proj.ExtraSources[path]; ok {
			changed = v != a.sourceEdit
		} else if v, ok := a.proj.ImportedFiles[path]; ok {
			changed = v != a.sourceEdit
		}
	}
	hint := "可在此直接编辑源码并保存；导出时按原路径写回。"
	if isExtra {
		hint = "新增源码文件：保存后会随工程导出到 extra/ 目录，并自动加入 Makefile 编译。"
	} else if isImported {
		hint = "原工程源码：修改后导出时会写回原相对路径；Ctrl+S 可快速保存。"
	} else if isBin {
		hint = "该文件不是 UTF-8 文本（如 Keil 工程、二进制/GBK 文件），已按 Base64 原样保留，导出时原样写回，此处只读。"
	}
	ui.DialogBase(c, &a.sourceOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 1000, 720)
		panel.Children(func() {
			dialogHeader(c, p, "file-code-line", path, hint, func() { a.sourceOpen = false })
			ui.Row(c).FillWidth().Shrink(0).Padding(0, 20, 8, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				if isExtra {
					badge(c, p, "新增源码", p.Accent, p.AccentSoft)
				} else if isImported {
					badge(c, p, "原工程源码", p.Warn, p.WarnSoft)
				} else if isBin {
					badge(c, p, "非 UTF-8 / 只读", p.Text3, p.Surface2)
				}
				if changed {
					badge(c, p, "● 有未保存修改", p.Warn, p.WarnSoft)
				}
				ui.Box(c).Grow(1)
				lines := strings.Count(a.sourceEdit, "\n") + 1
				ui.Text(c, fmt.Sprintf("%d 行 · %d 字符", lines, len([]rune(a.sourceEdit)))).FontSize(10.5).TextColor(p.Text3).SingleLine()
				if !isBin && !a.sourceReadOnly {
					prevIcon := "code-line"
					prevLabel := "高亮预览"
					if a.sourcePreview {
						prevIcon = "edit-line"
						prevLabel = "编辑"
					}
					toggle := iconButtonCompact(c, prevIcon, prevLabel, "切换语法高亮预览 / 代码编辑")
					if toggle.Clicked() {
						a.sourcePreview = !a.sourcePreview
						if !a.sourcePreview {
							a.sourceStart = true
						}
					}
				}
			})
			if isBin || a.sourceReadOnly {
				ui.Box(c).Grow(1).FillWidth().Background(p.CodeBg).Clip().Children(func() {
					ui.ScrollBoth(c).Fill().Children(func() {
						ui.Text(c, a.sourceEdit).Font(monoFont).FontSize(12.2).TextColor(p.Text3).Padding(12).Wrap()
					})
				})
			} else if a.sourcePreview {
				ui.Box(c).Grow(1).FillWidth().Background(p.CodeBg).Clip().Children(func() {
					ui.ScrollBoth(c).Fill().Children(func() {
						ui.Column(c).Padding(12).Gap(0).Children(func() {
							codePreviewView(c, p, a.sourceEdit, path, 5000)
						})
					})
				})
			} else {
				area := ui.TextArea(c, &a.sourceEdit).Grow(1).FillWidth().Font(monoFont).FontSize(12.5).Padding(12).Background(p.CodeBg).TextColor(p.Text).Label("源码内容")
				if a.sourceStart {
					// mygo puts the initial caret at the end; show source files from line 1.
					area = area.SetTextSelection(0, 0)
					a.sourceStart = false
				}
				area.OnChange(func() {
					a.sourceDirty = true
				})
			}
			dialogFooterRow(c, p, func() {
				if isExtra {
					del := iconButton(c, "delete-bin-line", "从工程移除", "从工程中删除这个新增源码文件（可撤销）")
					if del.Clicked() {
						a.deleteExtraSourceFile(path)
					}
				}
				ui.Box(c).Grow(1)
				if isBin {
					ui.Text(c, "二进制 / 非 UTF-8 文件不可编辑，导出时原样保留").FontSize(10.8).TextColor(p.Text4).SingleLine()
					return
				}
				closeBtn := iconButton(c, "close-line", "关闭", "关闭源码窗口")
				if closeBtn.Clicked() {
					a.sourceOpen = false
				}
				saveBtn := primaryIconButton(c, "save-line", "保存修改", "保存当前源码修改")
				if !changed {
					saveBtn = saveBtn.Disabled(true)
				}
				if saveBtn.Clicked() && changed {
					a.saveSourceFile()
				}
			})
		})
	})
}

// ================= Guide dialog =================

func (a *App) guideDialog(c *ui.Context, p palette) {
	if !a.guideOpen {
		return
	}
	sections := []struct {
		title string
		body  string
	}{
		{"1. 可视化画布：拖动代码块与连线",
			"从左侧「积木」点击（添加到画布中心）或直接拖到画布指定位置；按住代码块拖动可移动，连线从块右侧输出圆点拖到另一个块左侧输入圆点。\n选中代码块或连线后，可在顶部工具栏复制 / 删除，或右键画布使用菜单；右侧检查器可修改引脚、端口、模块、条件等全部参数。\n空白处左键拖动 = 框选多个代码块（按住 Ctrl/Shift 点击可增减选择，Alt+左键拖动平移）；多选后可整体拖动、批量复制/删除，或点工具栏「封装模块」/右键「封装所选为子程序」，把一组块自动封装成新的 C 函数并用一个调用块替换。滚轮平移画布，Ctrl+滚轮缩放。"},
		{"2. 子程序（函数级画布）",
			"左侧「子程序」页签列出主程序与所有子程序，可点「新建子程序」创建函数画布；在主画布里添加「调用子程序」积木并选择目标子程序即可调用，双击画布上的调用块可直接展开目标子程序画布。\n导入工程时，解析出的每个 C 函数都会自动成为独立的子程序画布，不会全部塞进 main；左侧顶部提供「按源码文件分页」下拉框，可按原 C 文件筛选子程序画布，大工程更清爽。"},
		{"3. 写业务代码与添加源码文件",
			"中间「业务代码」页签：编写工程级 C 代码（全局变量、辅助函数、状态机等），会写入生成工程 main.c 的用户代码区。\n左侧「源码」页签：点「添加文件」把已有 .c/.h 加入工程，或点「新建 .c」创建独立业务文件；点击任意文件可编辑并保存，导出时自动输出。\n左侧「积木」分 5 大类：基础语法（if/switch/for/while/break/continue/函数/宏）、外设驱动（GPIO/UART/I2C/SPI/定时器/ADC/DMA/外部中断）、工具逻辑（延时/位运算/数学/字符串）、工程配置（时钟/引脚复用/中断优先级/头文件）、原生 C 代码（内联语句/全局变量/自定义函数）。每类块由 JSON Schema 描述，导出时同步输出 blocks_schema.json。\n画布「自定义 C 代码」积木：在流程中插入局部 C 语句；「导入函数」块保留原函数源码。"},
		{"3b. 右侧实时符号表",
			"修改画布或业务代码后，右侧「实时符号表」会自动刷新：列出全部变量/缓冲区、函数、子程序、宏、无线模块、头文件和引脚占用，并提示命名冲突。\n原生 C 代码块可以直接引用图形块定义的变量，图形块也可以调用原生 C 代码块定义的函数。"},
		{"4. 无线模块组件（Ai-Thinker 全系列）",
			"左侧「积木」底部的模块组件覆盖 23 个模块：LoRa 14 个（Ra-01 / Ra-01S / Ra-02 / Ra-05 等）、2.4G 4 个（BK2425 / CI24R1 / NRF24L01P / SI24R1）、RF433 2 个（Ai-SG01 系列）、UWB 3 个（BU01 / BU03 / BU04）。\n点击或拖入即添加「无线模块初始化」代码块并自动选中对应模块；再配「无线发送」「无线接收」「无线指令」「UWB 测距」使用。导出工程自动生成对应驱动头文件。"},
		{"5. 对话式 AI 工程助手（右下角 AI 图标）",
			"点击积木编辑器右下角的 AI 图标（或按 Ctrl+B）打开对话式 AI 面板。用中文描述需求，例如「用 STM32 显示 123」或「用 8051 做 OLED 显示 XXX」：助手会逐轮弹出选择卡片确认具体芯片（如 F103C 下的 STM32F103C8T6 / C6T6）、外设（OLED / LCD / 串口）、接口（SPI / I2C）、显示内容、字库（8x8 / 16x16）与行号，再生成工程。\n生成、删除、切换芯片等操作会先弹出高危确认卡，必须手动点击按钮才会执行；对话记录和待确认状态随 .tilemcu 工程文件一起保存。OLED 工程会自动生成并导入 8x8 / 16x16 中英文字库；还可以继续让助手创建 loop_display_numbers 轮播子程序、增删改块、切换芯片或自动布局。每次人工编辑与 AI 操作都会在设置 →「操作历史」留下可回退/前进的节点。"},
		{"6. 引脚图弹窗与冲突修复",
			"点击顶部「引脚图」打开小窗弹窗：左边大图显示芯片全部引脚（按占用 / 冲突 / 系统着色），右边显示所选引脚的说明、占用位置和修复方案，左右同时可见。\n右侧「工程体检与修复」会列出所有引脚冲突、无效调用、重复初始化，并给出可点击执行的修复按钮（例如改到空闲引脚或删除冲突块），点击即可修改并保留撤销记录。"},
		{"7. 导入工程 / 导出完整工程",
			"「工程 ▾ → 导入工程文件夹」支持 Keil / C 工程文件夹（如 STM32F103C8T6-PingPong）：自动识别芯片、Ai-Thinker 模块线索，完整保留原工程所有文本/非文本文件，把 C 函数拆分成子程序画布并识别 main；还会读取 Keil .uvprojx 或 CMakeLists.txt 里的目标芯片、工具链（armcc5/armcc6/GNU）、优化等级、C 标准、宏定义、头文件路径与分散加载/链接脚本并自动填入工程设置。\n「导入文件」是文件级导入：选择任意单个 .c/.h，C 函数会被逆向解析成图形块（if/while/for/switch/延时/GPIO/UART/调用子程序，并识别 HAL_GPIO_WritePin / HAL_GPIO_TogglePin / HAL_UART_Transmit / HAL_GPIO_Init 单引脚初始化），无法识别的语句自动用 C 代码块无损保留，保证导出语义不变。\n「导出工程」按统一工程模型输出：可在顶部「工程设置」选择目标平台（Keil MDK-ARM / CMake / 裸机 Makefile）、工具链（armcc5 / armcc6 / arm-none-eabi-gcc）、优化等级、C 标准、浮点选项、宏定义、头文件路径、链接脚本、启动文件和依赖库；自动生成启动文件、链接脚本并自动匹配芯片资源，导入工程会保留全部原文件与原目录结构。"},
		{"7b. 工程设置弹窗（统一工程模型）",
			"点击顶部「工程设置」打开弹窗：集中配置工程名、芯片、目标平台、工具链、C 标准、优化等级、浮点 ABI、宏定义、头文件路径、链接脚本/分散加载文件、启动文件与依赖库。\n保存后立即应用到代码生成与导出：Keil 输出 .uvprojx 并正确写入 armcc5/armcc6、优化等级、宏与包含路径；CMake 输出 CMakeLists.txt 与交叉编译工具链文件；裸机 Makefile 适配 GNU ARM GCC / armclang。"},
		{"7c. 工程文件、模板与版本管理",
			"顶部「工程 ▾」菜单：新建工程可选择 8 个内置模板（空白 / 闪灯 / 串口 / I2C / SPI / ADC / LoRa Ra-01 / UWB BU03），一键生成可编译示例；打开 / 保存 / 另存为使用单文件 .tilemcu 工程（兼容旧 project.tilemcu.json），也可以把 .tilemcu 文件直接拖进窗口打开。\n每次覆盖保存前，上一版会自动归档到工程同目录的 .tilemcu_versions/ 下（保留最近 12 份）；「版本历史 / 快照」里可查看每份归档的大小与时间、手动立即快照、或一键恢复旧版本。"},
		{"7d. 本地编译检查、错误定位与真实烧录",
			"点击顶部「编译」按钮，弹出编译检查窗：自动探测本机的 armclang（Keil MDK AC6）、arm-none-eabi-gcc 与主机 gcc，也可手动指定编译器。Cortex-M 芯片会在临时沙箱用 GNU Arm GCC 链接生成真实可烧录固件（.elf/.bin/.hex），不会改动导出目录和源码。\n编译器报错/警告会解析成诊断卡片，并根据隐藏源映射自动定位到对应的子程序与积木；点击「定位到积木」会切换画布、居中选择并高亮该积木。\n固件编译成功后可在结果卡片或「工程 ▾ → 烧录固件」打开烧录窗，调用本机已安装的真实烧录工具（STM32CubeProgrammer / ST-LINK Utility / st-flash / OpenOCD / pyOCD / esptool）写入芯片，并原样显示工具输出；不会伪造烧录成功。"},
		{"7e. 全局搜索替换、块剪贴板、最近工程与命令面板",
			"工程搜索（Ctrl+F / Ctrl+H）：覆盖全部子程序名、积木标题、积木参数、业务代码与工程源码文件，可切换范围与区分大小写；点击结果跳到积木或源码位置，支持单条替换和一键全部替换，替换可 Ctrl+Z 回退。\n积木剪贴板：画布上 Ctrl+C 复制、Ctrl+X 剪切、Ctrl+V 粘贴、Ctrl+D 原地复制副本、Ctrl+A 全选；右键菜单也有对应入口。复制多个块会保留块间连线，可以跨子程序粘贴。\n最近打开的工程：保存或打开过的 .tilemcu 会记录在「工程 ▾ → 最近打开的工程」中，最多 10 个，可一键清空记录。\n命令面板（Ctrl+P / Ctrl+Shift+P）：输入关键词筛选全部命令，也可以直接输入子程序名或源码文件名快速跳转。"},
		{"7f. 串口监视器：查看日志与发送指令",
			"按 Ctrl+Shift+M，或在「工程 ▾ → 串口监视器」/ 命令面板中打开。选择本机 COM 端口与波特率（默认 115200，8N1），点击「打开串口」后实时显示 MCU 通过 UART 发来的数据；在底部输入框输入文本或 AT 指令，按回车或点击「发送」即可发送（可选无行尾 / CRLF / LF / CR 行尾）。\n支持刷新串口列表、复制日志、清空日志与收发字节计数；关闭窗口会自动释放串口。串口监视器在桌面版可用，浏览器环境会提示不可用。"},
		{"8. 快捷键与常用操作",
			"Ctrl+Z 撤销 · Ctrl+Shift+Z / Ctrl+Y 重做 · Ctrl+S 保存当前源码或工程 · Ctrl+Shift+S 另存为工程 · Ctrl+Shift+O 打开 .tilemcu 工程 · Ctrl+O 导入工程文件夹 · Ctrl+E 导出工程 · Ctrl+F / Ctrl+H 工程搜索与替换 · Ctrl+P / Ctrl+Shift+P 命令面板与快速跳转 · Ctrl+Shift+M 串口监视器 · Ctrl+B 对话式 AI 助手 · Ctrl+K 搜索芯片。\n画布快捷键：Ctrl+C / Ctrl+X / Ctrl+V 复制剪切粘贴积木（保留连线，可跨子程序）、Ctrl+D 原地复制所选、Ctrl+A 全选、Delete/Backspace 删除所选、空格旋转 90°。\n切换芯片：点击顶部芯片按钮（或 Ctrl+K）打开搜索弹窗，内置 1 万余款 MCU（STM32CubeMX 全量 + 厂商目录 + 精选型号），支持型号/中文厂商名搜索和按厂商、内核、系列分类筛选，切换后引脚与总线选项自动适配。\n深色 / 浅色主题可在右上角切换；画布采用虚拟绘制，只渲染视口内的积木与连线，拖拽与缩放保持流畅。"},
	}
	ui.DialogBase(c, &a.guideOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(panel, p, 780, 720)
		panel.Children(func() {
			dialogHeader(c, p, "book-open-line", "上手指南 · TileMCU（测试用例上手指南）",
				"覆盖 5 大类积木、双向转换引擎（图形 ↔ C，逆向无法识别时以 C 代码块保留）、实时符号表、多选框选/封装子程序、统一工程模型与 Keil/CMake/Makefile 导出、文件级与工程级导入。",
				func() { a.guideOpen = false })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 14, 20).Gap(10).Children(func() {
					for _, sec := range sections {
						s := sec
						ui.Column(c).FillWidth().Gap(4).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Text(c, s.title).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
							ui.Text(c, s.body).FontSize(11.3).TextColor(p.Text2).Wrap()
						})
					}
					ui.Column(c).FillWidth().Gap(6).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
						ui.Text(c, "已有工程里已经使用的其他品牌模组仍可正常打开、校验和生成代码，不会被改动。").FontSize(10.5).TextColor(p.Text3).Wrap()
					})
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "提示：右上角随时可再次打开本指南").FontSize(10.8).TextColor(p.Text4).Grow(1).SingleLine()
				ok := primaryIconButton(c, "check-line", "知道了，开始使用", "关闭上手指南")
				if ok.Clicked() {
					a.guideOpen = false
				}
			})
		})
	})
}
