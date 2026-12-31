package main

import (
	"strings"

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
	return palette{
		Dark:         true,
		Bg:           ui.Hex("#0b0f14"),
		Surface:      ui.Hex("#11161d"),
		Surface2:     ui.Hex("#161d26"),
		Surface3:     ui.Hex("#1c2531"),
		Hover:        ui.Hex("#202b39"),
		Text:         ui.Hex("#e8eef6"),
		Text2:        ui.Hex("#bcc8d6"),
		Text3:        ui.Hex("#8492a3"),
		Text4:        ui.Hex("#5a6778"),
		Border:       ui.Hex("#222d3a"),
		BorderStrong: ui.Hex("#324052"),
		Accent:       ui.Hex("#5b9dff"),
		AccentHover:  ui.Hex("#7db3ff"),
		AccentSoft:   ui.Hex("#5b9dff").Alpha(0.16),
		CanvasBg:     ui.Hex("#090d12"),
		CanvasGrid:   ui.Hex("#151d27"),
		CanvasDot:    ui.Hex("#253141"),
		CodeBg:       ui.Hex("#0c1118"),
		Danger:       ui.Hex("#ff6b73"),
		DangerSoft:   ui.Hex("#ff6b73").Alpha(0.14),
		Success:      ui.Hex("#3ddc97"),
		SuccessSoft:  ui.Hex("#3ddc97").Alpha(0.14),
		Warn:         ui.Hex("#f6b94d"),
		WarnSoft:     ui.Hex("#f6b94d").Alpha(0.14),
		Edge:         ui.Hex("#6f8db5"),
		EdgeSelected: ui.Hex("#5b9dff"),
	}
}

func lightPalette() palette {
	return palette{
		Bg:           ui.Hex("#f3f6fa"),
		Surface:      ui.Hex("#ffffff"),
		Surface2:     ui.Hex("#f0f4f8"),
		Surface3:     ui.Hex("#e6ecf3"),
		Hover:        ui.Hex("#e7eef6"),
		Text:         ui.Hex("#17212c"),
		Text2:        ui.Hex("#3b4a5c"),
		Text3:        ui.Hex("#667587"),
		Text4:        ui.Hex("#93a0af"),
		Border:       ui.Hex("#dce3eb"),
		BorderStrong: ui.Hex("#c5d0dc"),
		Accent:       ui.Hex("#2563eb"),
		AccentHover:  ui.Hex("#1d4fd0"),
		AccentSoft:   ui.Hex("#2563eb").Alpha(0.10),
		CanvasBg:     ui.Hex("#eef3f8"),
		CanvasGrid:   ui.Hex("#dde6f0"),
		CanvasDot:    ui.Hex("#b9c7d8"),
		CodeBg:       ui.Hex("#f7f9fc"),
		Danger:       ui.Hex("#d93a44"),
		DangerSoft:   ui.Hex("#d93a44").Alpha(0.10),
		Success:      ui.Hex("#16935f"),
		SuccessSoft:  ui.Hex("#16935f").Alpha(0.10),
		Warn:         ui.Hex("#b87412"),
		WarnSoft:     ui.Hex("#b87412").Alpha(0.10),
		Edge:         ui.Hex("#7f93ab"),
		EdgeSelected: ui.Hex("#2563eb"),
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
	t.AccentText = ui.Hex("#ffffff")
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
		t.Inverse = ui.Hex("#26303d")
		t.InverseText = ui.Hex("#f2f6fb")
	} else {
		t.Inverse = ui.Hex("#1c2530")
		t.InverseText = ui.Hex("#f8fafc")
	}
	t.Scrollbar = p.Text3.Alpha(0.42)
	t.ScrollbarWidth = 7
	return t
}

func categoryColor(cat string, p palette) ui.Color {
	if strings.HasPrefix(cat, "component:") {
		switch strings.TrimPrefix(cat, "component:") {
		case "通信模组":
			return ui.Hex("#c084fc")
		case "传感器":
			return ui.Hex("#3ddc97")
		case "执行器与显示":
			return ui.Hex("#f6b94d")
		case "存储与接口":
			return ui.Hex("#38bdf8")
		}
		return p.Accent
	}
	if strings.HasPrefix(cat, "module:") {
		cat = strings.TrimPrefix(cat, "module:")
	}
	switch cat {
	case CatBasic, "控制流程":
		return ui.Hex("#f6b94d")
	case CatPeripheral, "GPIO / 外设", "通信总线":
		return ui.Hex("#3ddc97")
	case CatTool:
		return ui.Hex("#38bdf8")
	case CatConfig:
		return ui.Hex("#f472b6")
	case CatNative, "自定义代码":
		return ui.Hex("#fb923c")
	case "无线模块":
		return ui.Hex("#c084fc")
	}
	if cat == "lora" {
		return ui.Hex("#c084fc")
	}
	if cat == "g24" {
		return ui.Hex("#60a5fa")
	}
	if cat == "rf433" {
		return ui.Hex("#f59e0b")
	}
	if cat == "uwb" {
		return ui.Hex("#34d399")
	}
	return p.Accent
}

func alphaColor(c ui.Color, a float32) ui.Color {
	c.A = uint8(float32(c.A) * a)
	return c
}
