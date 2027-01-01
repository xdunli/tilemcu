package main

import (
	"github.com/egoist/mygo/ui"
)

const uiFont = "Microsoft YaHei"
const monoFont = "Consolas"

type palette struct {
	Dark                            bool
	Bg, Surface, Surface2, Surface3 ui.Color
	Hover                           ui.Color
	Text, Text2, Text3, Text4       ui.Color
	Border, BorderStrong            ui.Color
	Accent, AccentHover, AccentSoft ui.Color
	CanvasBg, CanvasGrid, CanvasDot ui.Color
	CodeBg                          ui.Color
	Danger, DangerSoft              ui.Color
	Success, SuccessSoft            ui.Color
	Warn, WarnSoft                  ui.Color
	Edge, EdgeSelected              ui.Color
}

func darkPalette() palette {
	// 低饱和炭黑底，仅保留很淡的墨绿倾向，避免大面积绿色。
	return palette{
		Dark:         true,
		Bg:           ui.Hex("#0b0e0d"),
		Surface:      ui.Hex("#121615"),
		Surface2:     ui.Hex("#171c1a"),
		Surface3:     ui.Hex("#1f2724"),
		Hover:        ui.Hex("#1f2724"),
		Text:         ui.Hex("#eef2f0"),
		Text2:        ui.Hex("#c0cac5"),
		Text3:        ui.Hex("#8b9791"),
		Text4:        ui.Hex("#616c67"),
		Border:       ui.Hex("#252e2b"),
		BorderStrong: ui.Hex("#37433e"),
		Accent:       ui.Hex("#5dc8a8"),
		AccentHover:  ui.Hex("#75d5b8"),
		AccentSoft:   ui.Hex("#5dc8a8").Alpha(0.13),
		CanvasBg:     ui.Hex("#0b0e0d"),
		CanvasGrid:   ui.Hex("#161c1a"),
		CanvasDot:    ui.Hex("#222d29"),
		CodeBg:       ui.Hex("#0d1110"),
		Danger:       ui.Hex("#ff6b7f"),
		DangerSoft:   ui.Hex("#ff6b7f").Alpha(0.14),
		Success:      ui.Hex("#5dc8a8"),
		SuccessSoft:  ui.Hex("#5dc8a8").Alpha(0.13),
		Warn:         ui.Hex("#f4b740"),
		WarnSoft:     ui.Hex("#f4b740").Alpha(0.14),
		Edge:         ui.Hex("#3d4d46"),
		EdgeSelected: ui.Hex("#5dc8a8"),
	}
}

func lightPalette() palette {
	// 对齐官网浅色配色（浅薄荷灰底 + 白卡片 + 墨绿强调色）。
	return palette{
		Bg:           ui.Hex("#f3f7f4"),
		Surface:      ui.Hex("#ffffff"),
		Surface2:     ui.Hex("#eef5f0"),
		Surface3:     ui.Hex("#e7f2ec"),
		Hover:        ui.Hex("#e7f2ec"),
		Text:         ui.Hex("#0d1f18"),
		Text2:        ui.Hex("#33483f"),
		Text3:        ui.Hex("#64776e"),
		Text4:        ui.Hex("#93a59c"),
		Border:       ui.Hex("#dde7e1"),
		BorderStrong: ui.Hex("#c4d4cb"),
		Accent:       ui.Hex("#0f7a57"),
		AccentHover:  ui.Hex("#0a5540"),
		AccentSoft:   ui.Hex("#0f7a57").Alpha(0.12),
		CanvasBg:     ui.Hex("#eef5f0"),
		CanvasGrid:   ui.Hex("#d8e4dd"),
		CanvasDot:    ui.Hex("#b8ccc1"),
		CodeBg:       ui.Hex("#f7faf8"),
		Danger:       ui.Hex("#d33a4b"),
		DangerSoft:   ui.Hex("#d33a4b").Alpha(0.10),
		Success:      ui.Hex("#0f7a57"),
		SuccessSoft:  ui.Hex("#0f7a57").Alpha(0.10),
		Warn:         ui.Hex("#b45309"),
		WarnSoft:     ui.Hex("#b45309").Alpha(0.10),
		Edge:         ui.Hex("#a6b9af"),
		EdgeSelected: ui.Hex("#0f7a57"),
	}
}

func (p palette) uiTheme() *ui.Theme {
	var t *ui.Theme
	if p.Dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = p.Bg
	t.Surface = p.Surface2
	t.SurfaceHover = p.Hover
	t.SurfacePressed = p.Surface3
	t.Border = p.Border
	t.Text = p.Text
	t.TextMuted = p.Text3
	t.Accent = p.Accent
	t.AccentHover = p.AccentHover
	t.AccentPressed = p.AccentHover
	t.InactiveAccent = p.Accent
	if p.Dark {
		t.AccentText = ui.Hex("#08130f")
	} else {
		t.AccentText = ui.Hex("#ffffff")
	}
	t.Danger = p.Danger
	t.Warning = p.Warn
	t.Success = p.Success
	t.Selection = p.Accent.Alpha(0.24)
	t.Focus = p.Accent
	t.Radius = 8
	t.Spacing = 3.5
	t.FontSize = 13
	t.Font = uiFont
	if p.Dark {
		t.Inverse = ui.Hex("#1e2925")
		t.InverseText = ui.Hex("#eef2f0")
	} else {
		t.Inverse = ui.Hex("#0d1f18")
		t.InverseText = ui.Hex("#f3f7f4")
	}
	t.Scrollbar = p.Text3.Alpha(0.42)
	t.ScrollbarWidth = 7
	return t
}

func categoryColor(cat string, p palette) ui.Color {
	return resolveColorKey(cat, p)
}

func alphaColor(c ui.Color, a float32) ui.Color {
	c.A = uint8(float32(c.A) * a)
	return c
}
