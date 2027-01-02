package app

import "github.com/egoist/mygo/ui"

// simpleCoreBlockTypes is the everyday set shown in simple mode. It stays
// broad enough (50+ blocks) that most projects never need to expand the full
// library; everything else remains reachable via search or the expand button.
var simpleCoreBlockTypes = []string{
	// 基础控制与工具（最常用的排在最前，首屏即可直接点选）
	"flow.delay",
	"flow.loop",
	"flow.if",
	"flow.switch",
	"flow.for",
	"flow.set",
	"var.define",
	"math.op",
	// GPIO 与按键输入
	"gpio.init",
	"gpio.write",
	"gpio.toggle",
	"gpio.read",
	// 模拟、PWM、波形与测量（首屏优先展示，新手最常用）
	"adc.read",
	"pwm.output",
	"wave.start",
	"scope.capture",
	"power.init",
	// 通信总线
	"i2c.init",
	"uart.init",
	// OLED 显示
	"oled.init",
	// 其余常用基础控制
	"flow.break",
	"flow.continue",
	"flow.add",
	"flow.return",
	"call.routine",
	"var.array",
	"bit.op",
	"string.op",
	"time.millis",
	// 模拟、PWM、波形与测量（其余）
	"pwm.update",
	"pwm.stop",
	"pwm.dynamic",
	"wave.update",
	"wave.stop",
	"fourier.coeff",
	"fuzzy_pid.step",
	"relay.hysteresis",
	"scope.measure",
	"scope.metric",
	"scope.fft",
	"scope.plot_oled",
	"scope.uart_dump",
	"power.measure",
	"power.metric",
	"power.reset",
	// GPIO 扩展与按键
	"exti.attach",
	"key.init",
	"key.scan",
	"key.read",
	"key.combo",
	"keypad.init",
	"keypad.scan",
	"keypad.read",
	// 通信总线（其余）
	"uart.send",
	"uart.recv",
	"i2c.write",
	"i2c.read",
	"spi.init",
	"spi.transfer",
	"dma.init",
	// OLED 显示（其余）
	"oled.clear",
	"oled.show",
	"oled.invert",
	"oled.power",
	"oled.contrast",
	"oled.font_ascii",
	"oled.font_chars",
	"oled.font_pixel",
	"oled.image",
	// 无刷电机
	"bldc.init",
	"bldc.sixstep_hall",
	"bldc.esc_throttle",
	// 常用驱动与模块
	"stepper.move",
	"power.lowpower",
	"module.init",
	"module.send",
	"module.recv",
	"module.command",
	"component.init",
	"component.read",
	"component.write",
	// 原生 C 代码
	"code.custom",
	"code.raw",
	"code.function",
}

// simplePaletteContent renders the calm, beginner-friendly block palette:
// favorites (if any), the everyday blocks in compact rows, and one button that
// reveals the full library. Search at the top always searches every block.
func (a *App) simplePaletteContent(c *ui.Context, p palette) {
	if favs := a.favoritePaletteEntries(); len(favs) > 0 {
		sectionLabel(c, p, "star-line", "我的常用", "")
		for _, fav := range favs {
			a.paletteCompactItem(c, p, fav.Type, fav.Module, fav.Label, fav.Hint, fav.Category)
		}
	}

	sectionLabel(c, p, "sparkling-line", "常用功能", "")

	// One clear exit to the full library, kept above the long everyday list so
	// it stays reachable without scrolling to the bottom.
	allBtn := ui.ButtonBase(c).FillWidth().Height(36).Padding(4, 10).Radius(9).
		Background(p.Surface2).Border(1, p.Border).AlignItems(ui.Center).Gap(8).
		Cursor(ui.CursorPointer).Tooltip("展开后可以看到无线模组、传感器、工具等全部积木")
	if allBtn.Hovered() {
		allBtn = allBtn.Background(p.Hover)
	}
	if allBtn.Clicked() {
		a.paletteSimpleAll = true
		a.paletteExpanded = ""
	}
	allBtn = colorsOnly(allBtn)
	allBtn.Children(func() {
		ui.Icon(c, remixIcon("apps-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		textT(c, "展开全部积木库").FontSize(12).Bold().TextColor(p.Text2).Grow(1).SingleLine()
		ui.Icon(c, remixIcon("arrow-right-s-line")).FontSize(16).TextColor(p.Text3).Shrink(0)
	})
	allBtn = pressState(allBtn, allBtn.Pressed(), 0.03)
	_ = allBtn

	shown := 0
	for _, t := range simpleCoreBlockTypes {
		def := BlockDefByType(t)
		if def == nil || def.Hidden {
			continue
		}
		a.paletteCompactItem(c, p, def.Type, "", def.Name, blockDescription(def), def.Category)
		shown++
	}
	// Defensive fallback if a block id ever gets renamed upstream.
	if shown == 0 {
		limit := 0
		for _, def := range blockDefs {
			if def == nil || def.Hidden || def.Category != CatBasic {
				continue
			}
			a.paletteCompactItem(c, p, def.Type, "", def.Name, blockDescription(def), def.Category)
			limit++
			if limit >= 8 {
				break
			}
		}
	}
}
