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
	// Restored from the old Tauri build (public/theme.css dark tokens).
	return palette{
		Dark:         true,
		Bg:           ui.Hex("#070b12"),
		Surface:      ui.Hex("#0b1220"),
		Surface2:     ui.Hex("#0e1727"),
		Surface3:     ui.Hex("#162034"),
		Hover:        ui.Hex("#162034"),
		Text:         ui.Hex("#e8f0ff"),
		Text2:        ui.Hex("#b8c6db"),
		Text3:        ui.Hex("#7f90a8"),
		Text4:        ui.Hex("#55647a"),
		Border:       ui.Hex("#1b2940"),
		BorderStrong: ui.Hex("#2a3c57"),
		Accent:       ui.Hex("#127f4e"),
		AccentHover:  ui.Hex("#17a368"),
		AccentSoft:   ui.Hex("#127f4e").Alpha(0.22),
		CanvasBg:     ui.Hex("#070b12"),
		CanvasGrid:   ui.Hex("#162034"),
		CanvasDot:    ui.Hex("#20304a"),
		CodeBg:       ui.Hex("#0b1220"),
		Danger:       ui.Hex("#ff5d7a"),
		DangerSoft:   ui.Hex("#ff5d7a").Alpha(0.14),
		Success:      ui.Hex("#3ddc97"),
		SuccessSoft:  ui.Hex("#3ddc97").Alpha(0.14),
		Warn:         ui.Hex("#f5a524"),
		WarnSoft:     ui.Hex("#f5a524").Alpha(0.14),
		Edge:         ui.Hex("#33445f"),
		EdgeSelected: ui.Hex("#127f4e"),
	}
}

func lightPalette() palette {
	// Restored from the old Tauri build (public/theme.css light tokens).
	return palette{
		Bg:           ui.Hex("#eef2f8"),
		Surface:      ui.Hex("#ffffff"),
		Surface2:     ui.Hex("#f2f6fc"),
		Surface3:     ui.Hex("#e2eaf6"),
		Hover:        ui.Hex("#e2eaf6"),
		Text:         ui.Hex("#0b1220"),
		Text2:        ui.Hex("#334155"),
		Text3:        ui.Hex("#5d6b80"),
		Text4:        ui.Hex("#8a98ad"),
		Border:       ui.Hex("#d6e0ee"),
		BorderStrong: ui.Hex("#b9c8dd"),
		Accent:       ui.Hex("#127f4e"),
		AccentHover:  ui.Hex("#0f6b41"),
		AccentSoft:   ui.Hex("#127f4e").Alpha(0.12),
		CanvasBg:     ui.Hex("#eef2f8"),
		CanvasGrid:   ui.Hex("#d7e0ee"),
		CanvasDot:    ui.Hex("#b6c5da"),
		CodeBg:       ui.Hex("#f7f9fc"),
		Danger:       ui.Hex("#d33a4b"),
		DangerSoft:   ui.Hex("#d33a4b").Alpha(0.10),
		Success:      ui.Hex("#127f4e"),
		SuccessSoft:  ui.Hex("#127f4e").Alpha(0.10),
		Warn:         ui.Hex("#b45309"),
		WarnSoft:     ui.Hex("#b45309").Alpha(0.10),
		Edge:         ui.Hex("#9fb0c6"),
		EdgeSelected: ui.Hex("#127f4e"),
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
		t.AccentText = ui.Hex("#04110f")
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
	// Old Tauri block category palette (dark / light tokens from theme.css).
	oldBlock := func(darkHex, lightHex string) ui.Color {
		if p.Dark {
			return ui.Hex(darkHex)
		}
		return ui.Hex(lightHex)
	}
	if strings.HasPrefix(cat, "component:") {
		switch strings.TrimPrefix(cat, "component:") {
		case "通信模组":
			return oldBlock("#c084fc", "#7c3aed")
		case "传感器":
			return oldBlock("#3ddc97", "#127f4e")
		case "执行器与显示":
			return oldBlock("#f5a524", "#b45309")
		case "存储与接口":
			return oldBlock("#22d3ee", "#0e7490")
		}
		return p.Accent
	}
	if strings.HasPrefix(cat, "module:") {
		cat = strings.TrimPrefix(cat, "module:")
	}
	switch cat {
	case CatBasic, "控制流程":
		return oldBlock("#a78bfa", "#7c3aed")
	case CatPeripheral, "GPIO / 外设", "通信总线":
		return oldBlock("#5aa2ff", "#2563eb")
	case CatTool:
		return oldBlock("#22d3ee", "#0e7490")
	case CatConfig:
		return oldBlock("#f472b6", "#be185d")
	case CatNative, "自定义代码":
		return oldBlock("#fb923c", "#c2410c")
	case "无线模块":
		return oldBlock("#c084fc", "#7c3aed")
	}
	if cat == "lora" {
		return oldBlock("#c084fc", "#7c3aed")
	}
	if cat == "g24" {
		return oldBlock("#5aa2ff", "#2563eb")
	}
	if cat == "rf433" {
		return oldBlock("#f5a524", "#b45309")
	}
	if cat == "uwb" {
		return oldBlock("#4ade80", "#15803d")
	}
	return p.Accent
}

func alphaColor(c ui.Color, a float32) ui.Color {
	c.A = uint8(float32(c.A) * a)
	return c
}
