//go:build !js || codegen_worker

package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type dtChildNode struct {
	Name       string
	Compatible string
	Reg        string
	Props      []string
}

type dtBusConfig struct {
	Kind     string // i2c / spi / usart
	Instance string
	Pins     map[string]string // SCL/SDA/TX/RX/SCK/MOSI/MISO/CS -> pin
	SpeedHz  int
	Children []dtChildNode
}

func dtNodeLabel(instance string) string {
	s := strings.ToLower(strings.TrimSpace(instance))
	if strings.HasPrefix(s, "uart") {
		return "usart" + strings.TrimPrefix(s, "uart")
	}
	return s
}

func dtBusKey(kind, instance string) string {
	return strings.ToLower(strings.TrimSpace(kind)) + ":" + strings.ToUpper(strings.TrimSpace(instance))
}

func dtRegisterBus(m map[string]*dtBusConfig, order *[]string, kind, instance string) *dtBusConfig {
	instance = strings.TrimSpace(instance)
	if instance == "" {
		if kind == "i2c" {
			instance = "I2C1"
		} else if kind == "spi" {
			instance = "SPI1"
		} else {
			instance = "USART1"
		}
	}
	key := dtBusKey(kind, instance)
	if b, ok := m[key]; ok {
		return b
	}
	b := &dtBusConfig{Kind: kind, Instance: instance, Pins: map[string]string{}}
	m[key] = b
	*order = append(*order, key)
	return b
}

func parseAddrValue(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || pinIsEmpty(raw) {
		return "", ""
	}
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "0x"), "0X")
	n, err := strconv.ParseInt(raw, 16, 64)
	if err != nil {
		return "", ""
	}
	return fmt.Sprintf("0x%x", n), fmt.Sprintf("oled@%x", n)
}

func parsePositiveInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func oledCompatible(driver string, iface string) string {
	driver = strings.ToUpper(strings.TrimSpace(driver))
	switch driver {
	case "SH1106":
		return "sinowealth,sh1106-i2c"
	case "SSD1309":
		return "solomon,ssd1309fb-i2c"
	}
	if strings.EqualFold(iface, "SPI") {
		return "solomon,ssd1306fb-spi"
	}
	return "solomon,ssd1306fb-i2c"
}

func dtPinPortLine(pin string) (byte, int, bool) {
	up := pinNorm(pin)
	if len(up) >= 3 && up[0] == 'P' && up[1] >= 'A' && up[1] <= 'Z' {
		n, err := strconv.Atoi(up[2:])
		if err == nil && n >= 0 && n <= 15 {
			return up[1], n, true
		}
	}
	return 0, 0, false
}

// Common STM32MP15 pin alternate-function numbers used by the default
// Arduino-style pin map. Unknown pins fall back to AF0 with a TODO comment;
// the generated README tells the user to verify against the chip datasheet.
var dtCommonAF = map[string]int{
	"PA9:usart:TX": 7, "PA10:usart:RX": 7,
	"PA2:usart:TX": 7, "PA3:usart:RX": 7,
	"PB6:i2c:SCL": 4, "PB7:i2c:SDA": 4,
	"PB10:i2c:SCL": 4, "PB11:i2c:SDA": 4,
	"PA4:spi:CS": 5, "PA5:spi:SCK": 5, "PA6:spi:MISO": 5, "PA7:spi:MOSI": 5,
	"PB12:spi:CS": 5, "PB13:spi:SCK": 5, "PB14:spi:MISO": 5, "PB15:spi:MOSI": 5,
}

func dtAFValue(pin, busKind, signal string, explicit map[string]string) (string, bool) {
	pin = pinNorm(pin)
	signal = strings.ToUpper(strings.TrimSpace(signal))
	if raw := strings.TrimSpace(explicit[pin]); raw != "" {
		up := strings.ToUpper(raw)
		up = strings.TrimPrefix(up, "AF")
		if n, err := strconv.Atoi(up); err == nil && n >= 0 {
			return fmt.Sprintf("AF%d", n), true
		}
	}
	if n, ok := dtCommonAF[pin+":"+strings.ToLower(busKind)+":"+signal]; ok {
		return fmt.Sprintf("AF%d", n), true
	}
	return "AF0", false
}

func dtPinMuxExpr(pin, busKind, signal string, explicit map[string]string) (string, bool) {
	port, line, ok := dtPinPortLine(pin)
	if !ok {
		return "", false
	}
	af, known := dtAFValue(pin, busKind, signal, explicit)
	expr := fmt.Sprintf("STM32_PINMUX('%c', %d, %s)", port, line, af)
	if !known {
		expr += " /* TODO: 请按 STM32MP 数据手册确认 AF */"
	}
	return expr, true
}

func collectDeviceTreeModel(p *Project) ([]*dtBusConfig, map[string]string, []string, []string) {
	buses := map[string]*dtBusConfig{}
	var order []string
	explicitAF := map[string]string{}
	var componentComments []string
	seenComponent := map[string]bool{}

	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, raw := range r.Blocks {
			if raw == nil {
				continue
			}
			b := expandModelBlock(raw)
			if b == nil {
				b = raw
			}
			switch b.Type {
			case "i2c.init":
				bus := dtRegisterBus(buses, &order, "i2c", b.Params["instance"])
				bus.Pins["SCL"] = strings.TrimSpace(b.Params["scl"])
				bus.Pins["SDA"] = strings.TrimSpace(b.Params["sda"])
				if spd := parsePositiveInt(b.Params["speed"]); spd > 0 {
					bus.SpeedHz = spd
				}
			case "spi.init":
				bus := dtRegisterBus(buses, &order, "spi", b.Params["instance"])
				bus.Pins["SCK"] = strings.TrimSpace(b.Params["sck"])
				bus.Pins["MOSI"] = strings.TrimSpace(b.Params["mosi"])
				bus.Pins["MISO"] = strings.TrimSpace(b.Params["miso"])
				bus.Pins["CS"] = strings.TrimSpace(b.Params["cs"])
			case "uart.init":
				bus := dtRegisterBus(buses, &order, "usart", b.Params["instance"])
				bus.Pins["TX"] = strings.TrimSpace(b.Params["tx"])
				bus.Pins["RX"] = strings.TrimSpace(b.Params["rx"])
				if baud := parsePositiveInt(b.Params["baud"]); baud > 0 {
					bus.SpeedHz = baud
				}
			case "oled.init":
				iface := strings.ToUpper(strings.TrimSpace(b.Params["interface"]))
				if iface == "" {
					iface = "I2C"
				}
				kind := strings.ToLower(iface)
				if kind != "i2c" {
					kind = "spi"
				}
				busName := strings.TrimSpace(b.Params["bus"])
				if busName == "" {
					if kind == "i2c" {
						busName = "I2C1"
					} else {
						busName = "SPI1"
					}
				}
				bus := dtRegisterBus(buses, &order, kind, busName)
				if kind == "i2c" {
					if v := strings.TrimSpace(b.Params["scl"]); v != "" {
						bus.Pins["SCL"] = v
					}
					if v := strings.TrimSpace(b.Params["sda"]); v != "" {
						bus.Pins["SDA"] = v
					}
				} else {
					for _, k := range []string{"sck", "mosi", "miso", "cs"} {
						if v := strings.TrimSpace(b.Params[k]); v != "" {
							bus.Pins[strings.ToUpper(k)] = v
						}
					}
				}
				driver := strings.TrimSpace(b.Params["driver"])
				if driver == "" {
					driver = "SSD1306"
				}
				width := parsePositiveInt(b.Params["width"])
				if width == 0 {
					width = 128
				}
				height := parsePositiveInt(b.Params["height"])
				if height == 0 {
					height = 64
				}
				child := dtChildNode{Compatible: oledCompatible(driver, iface)}
				if kind == "i2c" {
					reg, name := parseAddrValue(b.Params["address"])
					if reg == "" {
						reg, name = "0x3c", "oled@3c"
					}
					child.Name = name
					child.Reg = reg
				} else {
					child.Name = "oled@0"
					child.Reg = "0"
					child.Props = append(child.Props, "spi-max-frequency = <10000000>;")
				}
				child.Props = append(child.Props, fmt.Sprintf("solomon,width = <%d>;", width), fmt.Sprintf("solomon,height = <%d>;", height))
				bus.Children = append(bus.Children, child)
			case "component.init":
				id := strings.TrimSpace(b.Params["component"])
				bus := strings.TrimSpace(b.Params["bus"])
				pin := strings.TrimSpace(b.Params["pin"])
				addr := strings.TrimSpace(b.Params["address"])
				line := fmt.Sprintf("%s: bus=%s, pin=%s, address=%s", dash(id), dash(bus), dash(pin), dash(addr))
				if !seenComponent[line] {
					seenComponent[line] = true
					componentComments = append(componentComments, line)
				}
			case "cfg.pinmux":
				pin := strings.TrimSpace(b.Params["pin"])
				af := strings.TrimSpace(b.Params["af"])
				if pin != "" && af != "" {
					explicitAF[pinNorm(pin)] = af
				}
			}
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i] < order[j] })
	out := make([]*dtBusConfig, 0, len(order))
	for _, key := range order {
		out = append(out, buses[key])
	}
	return out, explicitAF, componentComments, order
}

func dtSanitizeComment(s string) string {
	s = strings.ReplaceAll(s, "*/", "* /")
	s = strings.TrimSpace(s)
	return s
}

func dtSlug(p *Project) string {
	slug := strings.TrimSpace(sanitizeFileBase(p.Name))
	if slug == "" || slug == "." {
		slug = "tilemcu"
	}
	return slug
}

func dtPinSignalOrder(kind string) []string {
	switch kind {
	case "i2c":
		return []string{"SCL", "SDA"}
	case "spi":
		return []string{"SCK", "MOSI", "MISO", "CS"}
	default:
		return []string{"TX", "RX"}
	}
}

func dtGroupName(instance string) string {
	inst := strings.ToLower(strings.TrimSpace(instance))
	inst = strings.ReplaceAll(inst, "-", "_")
	return "tilemcu_" + inst + "_pins"
}

func dtPinsForBus(b *dtBusConfig) []string {
	var pins []string
	seen := map[string]bool{}
	for _, sig := range dtPinSignalOrder(b.Kind) {
		pin := pinNorm(b.Pins[sig])
		if pin == "" || pinIsEmpty(pin) || seen[pin] {
			continue
		}
		if _, _, ok := dtPinPortLine(pin); !ok {
			continue
		}
		seen[pin] = true
		pins = append(pins, pin)
	}
	return pins
}

// buildDeviceTreeSnippets creates partial Linux device tree fragments for
// STM32MP projects. Files are returned relative to prefix.
func buildDeviceTreeSnippets(p *Project, prefix string) ([]ExportExtraFile, []string) {
	if p == nil {
		return nil, []string{"没有工程，无法生成 Linux 设备树片段"}
	}
	if !IsSTM32MPProject(p) {
		return nil, []string{"当前芯片不是 STM32MP 系列，已跳过 Linux 设备树片段（仅 MPU 系列支持）"}
	}
	buses, explicitAF, components, _ := collectDeviceTreeModel(p)
	slug := dtSlug(p)
	pinctrlName := "tilemcu-" + slug + "-pinctrl.dtsi"
	mainName := "tilemcu-" + slug + ".dtsi"
	var warnings []string

	// --- pinctrl dtsi ---
	var pin strings.Builder
	pin.WriteString("/*\n")
	pin.WriteString(" * TileMCU 生成的 STM32MP 引脚复用片段（部分）\n")
	pin.WriteString(" * 工程: " + dtSanitizeComment(p.Name) + "\n")
	pin.WriteString(" * 芯片: " + dtSanitizeComment(p.Chip) + "\n")
	pin.WriteString(" * 说明: AF 编号为常见引脚参考值；标有 TODO 的引脚请按具体 STM32MP\n")
	pin.WriteString(" *       芯片数据手册 / STM32CubeMX 核对后再用于实际硬件。\n")
	pin.WriteString(" */\n")
	pin.WriteString("&pinctrl {\n")
	groupCount := 0
	var pinBody strings.Builder
	for _, bus := range buses {
		pins := dtPinsForBus(bus)
		if len(pins) == 0 {
			continue
		}
		var exprs []string
		for _, signal := range dtPinSignalOrder(bus.Kind) {
			pinName := pinNorm(bus.Pins[signal])
			if pinName == "" {
				continue
			}
			expr, ok := dtPinMuxExpr(pinName, bus.Kind, signal, explicitAF)
			if ok {
				exprs = append(exprs, expr)
			}
		}
		if len(exprs) == 0 {
			warnings = append(warnings, "设备树引脚组 "+bus.Instance+" 没有可用的 STM32 引脚，已跳过")
			continue
		}
		group := dtGroupName(bus.Instance)
		pinBody.WriteString(fmt.Sprintf("    %s: tilemcu-%s-pins {\n", group, strings.ToLower(strings.TrimSpace(bus.Instance))))
		pinBody.WriteString("        pins {\n")
		pinBody.WriteString("            pinmux = <" + strings.Join(exprs, ", ") + ">;\n")
		pinBody.WriteString("        };\n")
		pinBody.WriteString("    };\n")
		groupCount++
	}
	if groupCount == 0 {
		// Collect explicit cfg.pinmux assignments as a simple GPIO group.
		var exprs []string
		keys := make([]string, 0, len(explicitAF))
		for pin := range explicitAF {
			keys = append(keys, pin)
		}
		sort.Slice(keys, func(i, j int) bool { return pinLess(keys[i], keys[j]) })
		for _, pin := range keys {
			expr, ok := dtPinMuxExpr(pin, "gpio", "", explicitAF)
			if ok {
				exprs = append(exprs, expr)
			}
		}
		if len(exprs) > 0 {
			pinBody.WriteString("    tilemcu_gpio_pins: tilemcu-gpio-pins {\n        pins {\n")
			pinBody.WriteString("            pinmux = <" + strings.Join(exprs, ", ") + ">;\n")
			pinBody.WriteString("        };\n    };\n")
			groupCount++
		}
	}
	if groupCount == 0 {
		pin.WriteString("    /* 当前工程未发现可映射到 STM32MP pinctrl 的引脚配置 */\n")
	} else {
		pin.WriteString(pinBody.String())
	}
	pin.WriteString("};\n")

	// --- main dtsi ---
	var main strings.Builder
	main.WriteString("/*\n")
	main.WriteString(" * TileMCU 生成的 STM32MP Linux 设备树片段（部分）\n")
	main.WriteString(" * 工程: " + dtSanitizeComment(p.Name) + "\n")
	main.WriteString(" * 芯片: " + dtSanitizeComment(p.Chip) + "\n")
	main.WriteString(" * 说明: 仅包含 TileMCU 已配置的 I2C / SPI / UART 及 OLED 节点片段。\n")
	main.WriteString(" *       该文件不是完整板级 DTS，请合并到对应板卡的 .dts/.dtsi 后由\n")
	main.WriteString(" *       Linux 内核 DTC 编译（make dtbs）。时钟、电源、复位与引脚复用\n")
	main.WriteString(" *       请结合板级原理图和 STM32MP 参考手册核对。\n")
	main.WriteString(" */\n")
	main.WriteString("#include <dt-bindings/pinctrl/stm32-pinfunc.h>\n")
	main.WriteString("#include \"" + pinctrlName + "\"\n\n")
	if len(buses) == 0 {
		main.WriteString("/* 当前工程没有 I2C / SPI / UART 初始化积木，未生成外设节点。 */\n")
	} else {
		for _, bus := range buses {
			label := dtNodeLabel(bus.Instance)
			group := dtGroupName(bus.Instance)
			main.WriteString("&" + label + " {\n")
			main.WriteString("    status = \"okay\";\n")
			hasPins := len(dtPinsForBus(bus)) > 0
			if hasPins {
				main.WriteString("    pinctrl-names = \"default\";\n")
				main.WriteString("    pinctrl-0 = <&" + group + ">;\n")
			}
			switch bus.Kind {
			case "i2c":
				if bus.SpeedHz > 0 {
					main.WriteString(fmt.Sprintf("    clock-frequency = <%d>;\n", bus.SpeedHz))
				}
				if len(bus.Children) > 0 {
					main.WriteString("    #address-cells = <1>;\n    #size-cells = <0>;\n")
				}
			case "spi":
				if len(bus.Children) > 0 {
					main.WriteString("    #address-cells = <1>;\n    #size-cells = <0>;\n")
				}
			}
			for _, child := range bus.Children {
				main.WriteString("\n    " + child.Name + " {\n")
				main.WriteString("        compatible = \"" + child.Compatible + "\";\n")
				if child.Reg != "" {
					main.WriteString("        reg = <" + child.Reg + ">;\n")
				}
				for _, prop := range child.Props {
					main.WriteString("        " + prop + "\n")
				}
				main.WriteString("    };\n")
			}
			main.WriteString("};\n\n")
		}
	}
	if len(components) > 0 {
		main.WriteString("/*\n * 工程中的其他元器件（未自动生成设备树节点，请按实际驱动补充）：\n")
		for _, c := range components {
			main.WriteString(" * - " + dtSanitizeComment(c) + "\n")
		}
		main.WriteString(" */\n")
	}

	readme := fmt.Sprintf(`# STM32MP Linux 设备树片段

- 工程：%s
- 芯片：%s
- 生成方式：TileMCU 按可视化工程中的 I2C / SPI / UART / OLED 配置生成的部分设备树片段

## 文件

- `+"`%s`"+`：外设节点片段（&i2c / &spi / &usart 及 OLED 子节点）
- `+"`%s`"+`：pinctrl 引脚复用片段（&pinctrl 引脚组）

## 合并方法

1. 将两个 .dtsi 文件复制到板级 Linux 内核 DTS 目录（与板级 .dts 同级，或加入 Makefile 的 dtb 依赖）。
2. 在板级 .dts 文件末尾加入：`+"`#include \"%s\"`"+`。
3. 确认板级 DTS 已定义/包含 `+"`&pinctrl`"+` 以及对应总线节点，且引脚没有被其它外设占用。
4. 在内核源码树执行 `+"`make dtbs`"+` 验证编译。

## 注意事项

- 本导出只包含 TileMCU 工程里已配置的总线与 OLED 片段，不包含电源、时钟树、PMIC、DDR 等板级配置。
- AF 编号为常见 STM32MP15 引脚参考值，未匹配的引脚使用 AF0 并带 TODO 注释；实际使用前必须按具体 STM32MP 型号的数据手册和板级原理图核对。
- 工程中其他传感器/模组只以注释列出，需按对应 Linux 驱动 binding 手动补充节点。
`, dtSanitizeComment(p.Name), dtSanitizeComment(p.Chip), mainName, pinctrlName, mainName)

	files := []ExportExtraFile{
		{Path: prefix + "dts/" + mainName, Data: []byte(main.String())},
		{Path: prefix + "dts/" + pinctrlName, Data: []byte(pin.String())},
		{Path: prefix + "dts/README.md", Data: []byte(readme)},
	}
	return files, warnings
}
