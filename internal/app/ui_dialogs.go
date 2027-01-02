package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Standard size for substantive desktop dialogs: larger than the previous
// 700-900px panels so they do not look lost in the window, but still leaving
// visible space around the edges (modalCard also caps at 94%x92%). Tiny
// prompts such as the browser download guide or rename/unsaved alerts keep
// their original compact size.
const (
	standardDialogW float32 = 1120
	standardDialogH float32 = 780
)

func modalCard(c *ui.Context, panel ui.Element, p palette, width, height float32) ui.Element {
	e := panel.Width(width).Height(height).MaxWidthPercent(94).MaxHeightPercent(92).Padding(0).Gap(0).Radius(16).
		Background(p.Surface).Border(1, p.BorderStrong).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.30)).Clip()
	return dialogEnter(c, e)
}

func dialogHeader(c *ui.Context, p palette, iconName, title, hint string, close func()) {
	ui.Row(c).FillWidth().Shrink(0).Padding(14, 20, 8, 20).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Box(c).Width(36).Height(36).Radius(9).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, remixIcon(iconName)).FontSize(20).TextColor(p.Accent)
		})
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			textT(c, title).FontSize(16).Bold().TextColor(p.Text).SingleLine()
			if hint != "" {
				textT(c, hint).FontSize(11.3).TextColor(p.Text3).Wrap()
			}
		})
		if close != nil {
			closeBtn := iconOnlyButton(c, "close-line", "关闭")
			if closeBtn.Clicked() {
				close()
			}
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
		bodyW = w * 0.34
		if bodyW < 118 {
			bodyW = 118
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

	winW, winH := c.Size()
	mobile := isMobileLayoutWidth(winW)
	dialogBase(c, &a.pinoutOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			hint := fmt.Sprintf("%s · %s · %d 引脚", chip.Package, chip.Core, len(chip.Pins))
			dialogHeader(c, p, "map-pin-line", "引脚图 · "+chip.Name, hint,
				func() { a.pinoutOpen = false })
			if mobile {
				ui.Column(c).Grow(1).FillWidth().Children(func() {
					ui.Row(c).FillWidth().Shrink(0).Padding(0, 12, 6, 12).Gap(10).AlignItems(ui.Center).Children(func() {
						legendItem(c, p, "未占用", p.Surface2, p.Accent, false)
						legendItem(c, p, "已占用", p.Success, p.Success, true)
						legendItem(c, p, "冲突", p.Danger, p.Danger, true)
						legendItem(c, p, "系统/晶振", ui.Hex("#a78bfa"), ui.Hex("#a78bfa"), true)
					})
					diagramH := winH * 0.36
					if diagramH < 170 {
						diagramH = 170
					}
					if diagramH > 320 {
						diagramH = 320
					}
					diagram := ui.Box(c).FillWidth().Height(diagramH).Shrink(0).Margin(0, 12, 0, 12).
						Background(p.CanvasBg).Border(1, p.Border).Radius(10).Clip()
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
					ui.Box(c).FillWidth().Height(6).Shrink(0)
					ui.Column(c).Grow(1).FillWidth().Background(p.Surface2).Padding(10, 12).Gap(6).Children(func() {
						ui.Scroll(c).Grow(1).FillWidth().Children(func() {
							ui.Column(c).FillWidth().Gap(10).Padding(0, 2, 8, 2).Children(func() {
								a.pinoutDetails(c, p, chip, a.pinoutPin)
							})
						})
						ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
							textT(c, "共 "+fmt.Sprintf("%d", len(chip.Pins))+" 个引脚").FontSize(10.5).TextColor(p.Text4).Grow(1).SingleLine()
							copyBtn := iconButtonSmall(c, "clipboard-line", "复制接线表", "复制 Markdown 格式接线清单")
							if copyBtn.Clicked() {
								a.copyPinMapMarkdown()
							}
							done := primaryIconButton(c, "check-line", "完成", "关闭引脚图").Height(34).Padding(5, 14)
							if done.Clicked() {
								a.pinoutOpen = false
							}
						})
					})
				})
				return
			}
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				// Left: large pin diagram.
				ui.Column(c).Grow(1).FillHeight().Padding(12).Gap(8).Children(func() {
					ui.Row(c).FillWidth().Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
						legendItem(c, p, "未占用", p.Surface2, p.Accent, false)
						legendItem(c, p, "已占用", p.Success, p.Success, true)
						legendItem(c, p, "冲突", p.Danger, p.Danger, true)
						legendItem(c, p, "系统/晶振", ui.Hex("#a78bfa"), ui.Hex("#a78bfa"), true)
						ui.Box(c).Grow(1)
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
						textT(c, "共 "+fmt.Sprintf("%d", len(chip.Pins))+" 个引脚").FontSize(10.5).TextColor(p.Text4).Grow(1).SingleLine()
						copyBtn := iconButtonSmall(c, "clipboard-line", "复制接线表", "复制 Markdown 格式接线清单")
						if copyBtn.Clicked() {
							a.copyPinMapMarkdown()
						}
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
		textT(c, label).FontSize(10).TextColor(p.Text3).SingleLine()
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
		textT(c, "点击引脚查看详情").FontSize(12).TextColor(p.Text3)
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
			textT(c, pin).Font(monoFont).FontSize(20).Bold().TextColor(p.Accent).SingleLine().Grow(1)
			badge(c, p, kindLabel, p.Text2, p.Surface2)
		})
		textT(c, chip.PinNote(pin)).FontSize(11.5).TextColor(p.Text2).Wrap()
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
				textT(c, "检测到引脚冲突").FontSize(11.8).Bold().TextColor(p.Danger).Grow(1).SingleLine()
			})
			for _, is := range issues {
				textT(c, is.Message).FontSize(10.8).TextColor(p.Text).Wrap()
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
						textT(c, fix.Label).FontSize(11).TextColor(p.Text2).Grow(1).SingleLine().Tooltip(fix.Label)
					})
				}
			}
			fixAll := buttonT(c, "").FillWidth().Gap(5).Padding(5, 8).Radius(6).FontSize(10.8).Background(p.Surface).Border(1, p.BorderStrong).TextColor(p.Danger).Cursor(ui.CursorPointer).Tooltip(T("自动把冲突引脚迁移到空闲引脚，不删除积木"))
			if fixAll.Clicked() {
				a.autoFixAllPinConflicts()
			}
			fixAll.Children(func() {
				ui.Icon(c, remixIcon("magic-line")).FontSize(12).TextColor(p.Danger).Shrink(0)
				textT(c, "一键修复全部冲突").FontSize(10.8).TextColor(p.Danger).SingleLine()
			})
		})
	}

	if len(uses) > 0 {
		remapCard := ui.Column(c).FillWidth().Gap(6).Padding(9).Radius(9).Background(p.Surface).Border(1, p.Border).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("arrow-left-right-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
				textT(c, "批量迁移引脚 "+pin).FontSize(11.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
			})
			textT(c, "把全工程所有积木中对该引脚的引用统一替换为目标引脚。").FontSize(10.3).TextColor(p.Text3).Wrap()
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &a.pinRemapTo).Grow(1).Font(monoFont).FontSize(11.5).Label(T("目标引脚")).Placeholder(T("如 PA4"))
				remapBtn := buttonT(c, "").Gap(4).Padding(5, 10).Radius(6).FontSize(10.8).Background(p.AccentSoft).TextColor(p.Accent).Cursor(ui.CursorPointer).Tooltip("把全工程的 " + pin + " 迁移到输入的目标引脚")
				if remapBtn.Clicked() {
					a.applyPinRemap(pin, a.pinRemapTo)
				}
				remapBtn.Children(func() {
					ui.Icon(c, remixIcon("arrow-left-right-line")).FontSize(12).TextColor(p.Accent).Shrink(0)
					textT(c, "迁移").FontSize(10.8).TextColor(p.Accent).SingleLine()
				})
			})
		})
		_ = remapCard
	}

	if len(uses) == 0 {
		textT(c, "该引脚未被占用").FontSize(11).TextColor(p.Text3).Wrap()
		return
	}
	textT(c, fmt.Sprintf("该引脚被使用 %d 次", len(uses))).FontSize(11.8).Bold().TextColor(p.Text2).SingleLine()
	for _, u := range uses {
		use := u
		useCard := ui.Column(c).FillWidth().Gap(3).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				textT(c, use.Role).FontSize(11.5).Bold().TextColor(p.Text2).Grow(1).SingleLine()
				if use.Category == "gpio" {
					badge(c, p, "可共享 GPIO", p.Success, p.SuccessSoft)
				} else {
					badge(c, p, "独占外设", p.Accent, p.AccentSoft)
				}
			})
			textT(c, use.RoutineName+" · "+use.BlockLabel).FontSize(10.6).TextColor(p.Text3).Wrap()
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
	dialogBase(c, &a.sourceOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			dialogHeader(c, p, "file-code-line", path, "", func() { a.sourceOpen = false })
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
				textT(c, fmt.Sprintf("%d 行 · %d 字符", lines, len([]rune(a.sourceEdit)))).FontSize(10.5).TextColor(p.Text3).SingleLine()
				if !isBin && !a.sourceReadOnly {
					prevIcon := "code-line"
					prevLabel := "预览"
					if a.sourcePreview {
						prevIcon = "edit-line"
						prevLabel = "编辑"
					}
					toggle := iconButtonCompact(c, prevIcon, prevLabel, "切换带行号的只读预览 / 代码编辑")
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
						textT(c, a.sourceEdit).Font(monoFont).FontSize(12.2).TextColor(p.Text3).Padding(12).Wrap()
					})
				})
			} else if a.sourcePreview {
				ui.Column(c).Grow(1).FillWidth().Background(p.CodeBg).Clip().Children(func() {
					codePreviewList(c.Key("source-dialog-preview:"+path), &a.sourceDialogListState, p, a.sourceEdit, path, 5000)
				})
			} else {
				area := ui.TextArea(c, &a.sourceEdit).Grow(1).FillWidth().Font(monoFont).FontSize(12.5).Padding(12).Background(p.CodeBg).TextColor(p.Text).Label(T("源码内容"))
				if ranges := codeTextRanges(a.sourceEdit, path, p); len(ranges) > 0 {
					area = area.TextRanges(ranges...)
				}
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
			"从左侧「积木」点击（添加到画布中心）或直接拖到画布指定位置；按住代码块拖动可移动，连线从块右侧输出圆点拖到另一个块左侧输入圆点。\n选中代码块或连线后，可在顶部工具栏复制 / 删除，或右键画布使用菜单；右侧检查器可修改引脚、端口、模块、条件等全部参数。\n空白处左键拖动 = 框选多个代码块和连线（按住 Ctrl/Shift 可累加框选，Alt+左键拖动平移）；连线还支持 Ctrl+点击逐条增减多选、Shift+点击选中从链路头到链路尾的整条链条；多选连线后按 Del 或点「删除连线」只删线不删块。多选代码块后可整体拖动、批量复制/删除，或点工具栏「封装模块」/右键「封装所选为子程序」，把一组块自动封装成新的 C 函数并用一个调用块替换。滚轮平移画布，Ctrl+滚轮缩放。"},
		{"2. 子程序（函数级画布）",
			"左侧「子程序」页签列出主程序与所有子程序，可点「新建子程序」创建函数画布；在主画布里添加「调用子程序」积木并选择目标子程序即可调用，双击画布上的调用块可直接展开目标子程序画布。\n导入工程的每个 C 函数会生成独立子程序画布；可用左侧「按源码文件分页」按原文件筛选。"},
		{"3. 写业务代码与添加源码文件",
			"中间「业务代码」页签：编写工程级 C 代码（全局变量、辅助函数、状态机等），会写入生成工程 main.c 的用户代码区。\n左侧「源码」页签：点「添加文件」把已有 .c/.h 加入工程，或点「新建 .c」创建独立业务文件；点击任意文件可编辑并保存，导出时自动输出。\n左侧「积木」覆盖基础语法、外设驱动、工具逻辑、工程配置与原生 C 代码。\n画布「自定义 C 代码」积木：在流程中插入局部 C 语句；「导入函数」块保留原函数源码。"},
		{"4. 无线模块组件",
			"左侧积木底部的模块库覆盖 LoRa、LoRaWAN、Wi-Fi、NB-IoT、4G、蓝牙、GNSS、2.4G、RF433、UWB 等常见模组。\n点击或拖入即添加初始化积木；再配参数配置、发送、接收与回调积木使用，导出工程会自动生成对应驱动。"},
		{"5. 对话式 AI 工程助手（右下角 AI 图标）",
			"点击积木编辑器右下角的 AI 图标（或按 Ctrl+B）打开 AI 面板。用中文描述需求，例如「用 STM32 显示 123」，助手会逐轮确认芯片、外设、接口与显示内容，再生成完整工程。\n生成、删除、切换芯片等操作会先显示确认卡，必须点击确认后才会执行；对话记录随工程保存。每次人工编辑与 AI 操作都会记录在操作历史中，可回退或前进。"},
		{"5b. 预设模板库",
			"「工程 ▾ → 新建工程」提供数百个预设模板，覆盖基础外设、无线通信、传感器、控制系统与完整小项目；支持左侧分类、右侧选择、搜索与分批加载。\n所有模板均由真实积木与参数构成，新建后可直接生成代码、导出工程或继续编辑。"},
		{"6. 引脚图弹窗与冲突修复",
			"点击顶部「引脚图」打开：左侧显示芯片引脚（按占用 / 冲突 / 系统着色），右侧显示所选引脚说明、占用位置与修复方案。\n右侧「属性与工程体检」会列出引脚冲突、无效调用、重复初始化，以及缺少 OLED 初始化/字库、OLED 字库顺序、缺少模组/元器件初始化、流程断链等问题。可逐项修复，也可点「一键修复」自动补齐并串联（Ctrl+Z 可撤销）；多选积木后按 Ctrl+Shift+L 还能一键串联成流程。"},
		{"7. 导入工程 / 导出完整工程",
			"「工程 ▾ → 导入工程文件夹」支持 Keil / C 工程，自动识别芯片、工具链与工程配置，保留原文件并把 C 函数拆成子程序画布。\n「导入文件」支持单个 .c/.h，可识别的语句转为积木，其余用原生 C 代码块保留。\n「导出工程」按工程设置生成对应平台工程与启动/链接文件；导出对话框可勾选附加报告。\n导出下拉菜单支持「打包 ZIP 工程包」和「打开上次导出目录」，无需手动在资源管理器中查找。"},
		{"7b. 工程设置",
			"顶部「工程设置」配置芯片、目标平台、工具链、优化等级、C 标准、浮点 ABI、宏、头文件路径、启动/链接文件与依赖库。"},
		{"7c. 工程文件与版本历史",
			"「工程 ▾」可新建（模板库）、打开、保存、另存为 .tilemcu；也可把 .tilemcu 拖进窗口打开。\n覆盖保存前自动归档上一版，可在「版本历史 / 快照」恢复；启动时恢复上次工程，异常退出则恢复自动草稿。\n网页版不支持本机版本快照，点击时会提示下载桌面客户端。"},
		{"7d. 编译、错误定位与烧录",
			"顶部「编译」自动探测本机工具链，Cortex-M 可生成 .elf / .bin / .hex，不修改导出目录与源码；F7 编译，F8 编译并烧录。\n诊断会映射到积木，点击「定位到积木」即可跳转；编译失败时可点「AI 分析并修复」把错误与积木映射发给 AI 助手自动排查。\n「编译并烧录」会在编译成功后自动打开烧录窗口并写入固件；烧录完成后可直接打开串口监视器，固件目录也可一键在文件管理器中打开。\n网页版不支持本地编译、烧录与打开本机目录；点击这些功能会弹出统一提示，并可一键前往 www.tilemcu.com 下载桌面客户端。"},
		{"7e. 搜索替换、剪贴板与命令面板",
			"Ctrl+F / Ctrl+H 全局搜索替换：覆盖子程序、积木、业务代码与源码，支持单条与全部替换。\n画布支持 Ctrl+C/X/V、Ctrl+D、Ctrl+A 与右键菜单，跨子程序粘贴保留连线；「工程 ▾ → 最近打开的工程」保留最近 10 个。\nCtrl+P / Ctrl+Shift+P 打开命令面板，搜索命令、跳转子程序/源码，也可直接输入积木名插入；Ctrl+Shift+I 或双击画布空白处打开「快速插入积木」，回车/点击即放置。\n左侧积木右键可收藏到「常用积木」；多选积木后右键「对齐与分布」可左/右/顶/底对齐、居中及等距分布。\n选中若干积木后右键「保存为代码片段…」，可在「代码片段库」中跨工程复用；在积木搜索框、Ctrl+P 命令面板或 Ctrl+Shift+I 快速插入中搜索片段名即可整组插入。"},
		{"7f. 串口监视器",
			"Ctrl+Shift+M 打开串口监视器：选择 COM 口与波特率（默认 115200 8N1），实时查看日志并发送文本或 AT 指令，支持行尾选择、复制、保存日志到文件与清空。\n关闭窗口自动释放串口。浏览器版在 Chrome / Edge（HTTPS 或 localhost）中通过 Web Serial 使用；不支持时同样会弹出桌面客户端下载提示。"},
		{"8. 快捷键",
			"通用：Ctrl+Z 撤销 · Ctrl+Shift+Z / Ctrl+Y 重做 · Ctrl+S 保存 · Ctrl+Shift+S 另存为 · Ctrl+Shift+O 打开 · Ctrl+O 导入文件夹 · Ctrl+E 导出 · Ctrl+F / Ctrl+H 搜索替换 · Ctrl+P / Ctrl+Shift+P 命令面板 · Ctrl+Shift+I 快速插入积木 · Ctrl+Shift+M 串口监视器 · Ctrl+B AI 助手 · Ctrl+K 切换芯片 · F7 编译 · F8 编译并烧录。\n画布：Ctrl+C/X/V 复制剪切粘贴 · Ctrl+D 复制所选 · Ctrl+A 全选 · Delete/Backspace 删除 · 空格旋转 90°；双击空白处快速插入积木；Ctrl+点击多选连线，Shift+点击选整条链路。"},
	}
	dialogBase(c, &a.guideOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			dialogHeader(c, p, "book-open-line", "上手指南 · TileMCU",
				"从拖拽积木到编译导出",
				func() { a.guideOpen = false })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 14, 20).Gap(10).Children(func() {
					for _, sec := range sections {
						s := sec
						ui.Column(c).FillWidth().Gap(4).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							textT(c, s.title).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
							textT(c, s.body).FontSize(11.3).TextColor(p.Text2).Wrap()
						})
					}
					ui.Column(c).FillWidth().Gap(6).Padding(10, 12).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
					})
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				tour := primaryIconButton(c, "magic-line", "开始新手引导", "用遮罩引导一步步做一个 LED 闪烁项目")
				if tour.Clicked() {
					a.guideOpen = false
					a.startOnboarding(false)
				}
				ok := buttonT(c, "").Gap(6).Padding(6, 12).Radius(7).FontSize(12).Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer)
				if ok.Hovered() {
					ok = ok.Background(p.Hover)
				}
				if ok.Clicked() {
					a.guideOpen = false
				}
				ok.Children(func() {
					ui.Icon(c, remixIcon("check-line")).FontSize(14).TextColor(p.Text2).Shrink(0)
					textT(c, "知道了，开始使用").FontSize(12).TextColor(p.Text).SingleLine()
				})
			})
		})
	})
}
