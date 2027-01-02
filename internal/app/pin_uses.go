package app

import "strings"

type PinUse struct {
	Pin         string
	RoutineID   string
	RoutineName string
	BlockID     string
	BlockLabel  string
	Field       string
	Role        string
	Category    string
}

func collectPinUses(p *Project) []PinUse {
	uses := []PinUse{}
	addPin := func(r *Routine, b *Block, field, role, cat, pin string) {
		pin = strings.TrimSpace(pin)
		if pin == "" || pin == "-" {
			return
		}
		uses = append(uses, PinUse{
			Pin: pin, RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID,
			BlockLabel: BlockLabel(b, p), Field: field, Role: role, Category: cat,
		})
	}
	add := func(r *Routine, b *Block, field, role, cat string) {
		addPin(r, b, field, role, cat, b.Params[field])
	}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Disabled {
				continue
			}
			bt := b.Type
			if blockBaseType(bt) == "module.init" {
				bt = "module.init"
			}
			switch bt {
			case "gpio.init":
				add(r, b, "pin", "GPIO 初始化", "gpio")
			case "gpio.write":
				add(r, b, "pin", "GPIO 输出", "gpio")
			case "gpio.toggle":
				add(r, b, "pin", "GPIO 翻转", "gpio")
			case "gpio.read":
				add(r, b, "pin", "GPIO 读取", "gpio")
			case "pwm.output", "pwm.update":
				add(r, b, "pin", "PWM 输出", "pwm")
			case "wave.start", "wave.update":
				add(r, b, "pin", "波形发生器输出", "pwm")
			case "exti.attach":
				add(r, b, "pin", "外部中断", "exti")
			case "uart.init":
				add(r, b, "tx", "UART TX", "uart")
				add(r, b, "rx", "UART RX", "uart")
			case "i2c.init":
				add(r, b, "scl", "I2C SCL", "i2c")
				add(r, b, "sda", "I2C SDA", "i2c")
			case "spi.init":
				add(r, b, "sck", "SPI SCK", "spi")
				add(r, b, "mosi", "SPI MOSI", "spi")
				add(r, b, "miso", "SPI MISO", "spi")
				add(r, b, "cs", "SPI CS", "spi")
			case "module.init":
				m := ModuleByName(b.Params["module"])
				if m != nil && m.Interface == "SPI" {
					add(r, b, "cs", "模块 CS", "module")
					add(r, b, "irq", "模块 IRQ", "module")
					add(r, b, "rst_n", "模块 RST", "module")
					if isPan3120PModule(m) {
						addPin(r, b, "cps", "GC1131 CPS 前端控制", "module", pan3120GcPin(b, "cps"))
						addPin(r, b, "csd", "GC1131 CSD 前端使能", "module", pan3120GcPin(b, "csd"))
					}
				}
			case "component.init":
				if c := ComponentByID(ComponentIDFromChoice(b.Params["component"])); c != nil {
					role := c.Name + " · " + c.Interface
					tx := strings.TrimSpace(b.Params["tx"])
					rx := strings.TrimSpace(b.Params["rx"])
					scl := strings.TrimSpace(b.Params["scl"])
					sda := strings.TrimSpace(b.Params["sda"])
					bus := strings.ToUpper(strings.TrimSpace(b.Params["bus"]))
					switch {
					case (tx != "" && tx != "-") || (rx != "" && rx != "-"):
						add(r, b, "tx", role+" TX", "uart")
						add(r, b, "rx", role+" RX", "uart")
					case (scl != "" && scl != "-") || (sda != "" && sda != "-"):
						add(r, b, "scl", role+" SCL", "i2c")
						add(r, b, "sda", role+" SDA", "i2c")
					case strings.HasPrefix(bus, "SPI") ||
						strings.TrimSpace(b.Params["sck"]) != "" || strings.TrimSpace(b.Params["mosi"]) != "" ||
						strings.TrimSpace(b.Params["miso"]) != "" || strings.TrimSpace(b.Params["cs"]) != "":
						// SPI 器件的 pin 是片选，sck/mosi/miso 与 spi.init 属于同一总线
						// 共享信号；使用 spi 分类避免把正常复用误报为引脚冲突。
						add(r, b, "sck", role+" SPI SCK", "spi")
						add(r, b, "mosi", role+" SPI MOSI", "spi")
						add(r, b, "miso", role+" SPI MISO", "spi")
						add(r, b, "pin", role+" SPI CS", "spi")
					default:
						add(r, b, "pin", role, "component")
						add(r, b, "pin2", role+" 引脚2", "component")
						add(r, b, "pin3", role+" 引脚3", "component")
						add(r, b, "pin4", role+" 引脚4", "component")
					}
				} else {
					add(r, b, "pin", "元器件引脚", "component")
				}
			case "oled.init":
				iface := strings.ToUpper(strings.TrimSpace(b.Params["interface"]))
				if iface == "SPI" {
					add(r, b, "sck", "OLED SPI SCK", "spi")
					add(r, b, "mosi", "OLED SPI MOSI", "spi")
					add(r, b, "miso", "OLED SPI MISO", "spi")
					add(r, b, "cs", "OLED SPI CS", "spi")
				} else {
					add(r, b, "scl", "OLED I2C SCL", "i2c")
					add(r, b, "sda", "OLED I2C SDA", "i2c")
				}
			case "component.sleep", "component.deep_sleep", "component.wake":
				role := "元器件低功耗控制引脚"
				if c := ComponentByID(ComponentIDFromChoice(b.Params["component"])); c != nil {
					role = c.Name + " · 低功耗"
				}
				add(r, b, "pin", role, "component")
			case "power.lowpower":
				add(r, b, "wake_pin", "MCU 低功耗唤醒引脚", "gpio")
			}
		}
	}
	return uses
}
