package ui

import (
	"sync"

	myui "github.com/egoist/mygo/ui"
)

const UIFont = "Microsoft YaHei"
const MonoFont = "Consolas"

type Palette struct {
	Dark                            bool
	Bg, Surface, Surface2, Surface3 myui.Color
	Hover                           myui.Color
	Text, Text2, Text3, Text4       myui.Color
	Border, BorderStrong            myui.Color
	Accent, AccentHover, AccentSoft myui.Color
	CanvasBg, CanvasGrid, CanvasDot myui.Color
	CodeBg                          myui.Color
	Danger, DangerSoft              myui.Color
	Success, SuccessSoft            myui.Color
	Warn, WarnSoft                  myui.Color
	Edge, EdgeSelected              myui.Color
}

func DarkPalette() Palette {
	// 低饱和炭黑底，仅保留很淡的墨绿倾向，避免大面积绿色。
	return Palette{
		Dark:         true,
		Bg:           myui.Hex("#0b0e0d"),
		Surface:      myui.Hex("#121615"),
		Surface2:     myui.Hex("#171c1a"),
		Surface3:     myui.Hex("#1f2724"),
		Hover:        myui.Hex("#1f2724"),
		Text:         myui.Hex("#eef2f0"),
		Text2:        myui.Hex("#c0cac5"),
		Text3:        myui.Hex("#8b9791"),
		Text4:        myui.Hex("#616c67"),
		Border:       myui.Hex("#252e2b"),
		BorderStrong: myui.Hex("#37433e"),
		Accent:       myui.Hex("#5dc8a8"),
		AccentHover:  myui.Hex("#75d5b8"),
		AccentSoft:   myui.Hex("#5dc8a8").Alpha(0.13),
		CanvasBg:     myui.Hex("#0b0e0d"),
		CanvasGrid:   myui.Hex("#161c1a"),
		CanvasDot:    myui.Hex("#222d29"),
		CodeBg:       myui.Hex("#0d1110"),
		Danger:       myui.Hex("#ff6b7f"),
		DangerSoft:   myui.Hex("#ff6b7f").Alpha(0.14),
		Success:      myui.Hex("#5dc8a8"),
		SuccessSoft:  myui.Hex("#5dc8a8").Alpha(0.13),
		Warn:         myui.Hex("#f4b740"),
		WarnSoft:     myui.Hex("#f4b740").Alpha(0.14),
		Edge:         myui.Hex("#3d4d46"),
		EdgeSelected: myui.Hex("#5dc8a8"),
	}
}

func LightPalette() Palette {
	// 对齐官网浅色配色（浅薄荷灰底 + 白卡片 + 墨绿强调色）。
	return Palette{
		Bg:           myui.Hex("#f3f7f4"),
		Surface:      myui.Hex("#ffffff"),
		Surface2:     myui.Hex("#eef5f0"),
		Surface3:     myui.Hex("#e7f2ec"),
		Hover:        myui.Hex("#e7f2ec"),
		Text:         myui.Hex("#0d1f18"),
		Text2:        myui.Hex("#33483f"),
		Text3:        myui.Hex("#64776e"),
		Text4:        myui.Hex("#93a59c"),
		Border:       myui.Hex("#dde7e1"),
		BorderStrong: myui.Hex("#c4d4cb"),
		Accent:       myui.Hex("#0f7a57"),
		AccentHover:  myui.Hex("#0a5540"),
		AccentSoft:   myui.Hex("#0f7a57").Alpha(0.12),
		CanvasBg:     myui.Hex("#eef5f0"),
		CanvasGrid:   myui.Hex("#d8e4dd"),
		CanvasDot:    myui.Hex("#b8ccc1"),
		CodeBg:       myui.Hex("#f7faf8"),
		Danger:       myui.Hex("#d33a4b"),
		DangerSoft:   myui.Hex("#d33a4b").Alpha(0.10),
		Success:      myui.Hex("#0f7a57"),
		SuccessSoft:  myui.Hex("#0f7a57").Alpha(0.10),
		Warn:         myui.Hex("#b45309"),
		WarnSoft:     myui.Hex("#b45309").Alpha(0.10),
		Edge:         myui.Hex("#a6b9af"),
		EdgeSelected: myui.Hex("#0f7a57"),
	}
}

// paletteThemeCache keeps the framework Theme for each palette. Building a
// fresh Theme (and copying all its maps/slices) on every UI frame is pure
// garbage: the palette is a comparable value and the finished Theme is only
// read by the framework, so one immutable instance per palette is enough.
var paletteThemeCache sync.Map

func (p Palette) Theme() *myui.Theme {
	if cached, ok := paletteThemeCache.Load(p); ok {
		return cached.(*myui.Theme)
	}
	var t *myui.Theme
	if p.Dark {
		t = myui.DarkTheme()
	} else {
		t = myui.LightTheme()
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
		t.AccentText = myui.Hex("#08130f")
	} else {
		t.AccentText = myui.Hex("#ffffff")
	}
	t.Danger = p.Danger
	t.Warning = p.Warn
	t.Success = p.Success
	t.Selection = p.Accent.Alpha(0.24)
	t.Focus = p.Accent
	t.Radius = 8
	t.Spacing = 3.5
	t.FontSize = 13
	t.Font = UIFont
	if p.Dark {
		t.Inverse = myui.Hex("#1e2925")
		t.InverseText = myui.Hex("#eef2f0")
	} else {
		t.Inverse = myui.Hex("#0d1f18")
		t.InverseText = myui.Hex("#f3f7f4")
	}
	t.Scrollbar = p.Text3.Alpha(0.42)
	t.ScrollbarWidth = 7
	paletteThemeCache.Store(p, t)
	return t
}

// AlphaColor scales a color's alpha channel by a factor.
func AlphaColor(c myui.Color, a float32) myui.Color {
	c.A = uint8(float32(c.A) * a)
	return c
}
