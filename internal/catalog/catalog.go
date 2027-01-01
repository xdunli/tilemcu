package catalog

import "strings"

const DefaultChipName = "STM32F103C8T6"

// ChipSpec describes an MCU supported by the native editor and code generator.
type ChipSpec struct {
	Name       string
	Vendor     string
	Core       string
	Family     string
	Package    string
	FlashKB    int
	RAMKB      int
	Pins       []string
	UART       []string
	I2C        []string
	SPI        []string
	Timers     []string
	ADC        []string
	Note       string
	Popular    bool
	HasPWM     bool
	HasEXTI    bool
	HasRadio   bool
	DefaultBus map[string]string
	// SupportStatus is the external device DB grade: verified, ported,
	// selection_only or unsupported. Empty on legacy curated chips is treated
	// as ported.
	SupportStatus string
}

func (c *ChipSpec) PinNames() []string {
	if c == nil {
		return nil
	}
	return c.Pins
}

func (c *ChipSpec) HasPin(pin string) bool {
	if c == nil {
		return false
	}
	for _, p := range c.Pins {
		if strings.EqualFold(p, pin) {
			return true
		}
	}
	return false
}

func (c *ChipSpec) DefaultPinFor(key string) string {
	if c == nil || len(c.Pins) == 0 {
		return ""
	}
	find := func(cands ...string) string {
		for _, cand := range cands {
			if c.HasPin(cand) {
				return cand
			}
		}
		return ""
	}
	switch key {
	case "tx":
		if p := find("PA9", "PA2", "GPIO4", "P1.0"); p != "" {
			return p
		}
	case "rx":
		if p := find("PA10", "PA3", "GPIO5", "P1.1"); p != "" {
			return p
		}
	case "scl":
		if p := find("PB6", "PA5", "GPIO8", "P1.2"); p != "" {
			return p
		}
	case "sda":
		if p := find("PB7", "PA6", "GPIO9", "P1.3"); p != "" {
			return p
		}
	case "sck", "sclk":
		if p := find("PA5", "PA6", "GPIO6", "P1.2"); p != "" {
			return p
		}
	case "mosi":
		if p := find("PA7", "PA8", "GPIO7", "P1.3"); p != "" {
			return p
		}
	case "miso":
		if p := find("PA6", "PA9", "GPIO5", "P1.4"); p != "" {
			return p
		}
	case "cs":
		if p := find("PA4", "PA8", "GPIO7", "P1.5"); p != "" {
			return p
		}
	case "irq":
		if p := find("PB0", "PA0", "GPIO8", "P1.6"); p != "" {
			return p
		}
	case "rst", "rst_n":
		if p := find("PB1", "PA1", "GPIO9", "P1.7"); p != "" {
			return p
		}
	case "led":
		if p := find("PA5", "PB5", "GPIO2", "P1.0"); p != "" {
			return p
		}
	case "pin":
		if p := find("PA0", "PB0", "GPIO1", "P1.0"); p != "" {
			return p
		}
	}
	return c.Pins[0]
}

func (c *ChipSpec) OptionsForParam(key, category string) []string {
	if c == nil {
		return nil
	}
	switch key {
	case "instance":
		switch category {
		case "uart":
			return c.UART
		case "i2c":
			return c.I2C
		case "spi":
			return c.SPI
		case "timer":
			return c.Timers
		case "adc":
			return c.ADC
		}
	case "led":
		return []string{"PA5", "PB0", "PA1", "GPIO2", "GPIO8", "P1.0"}
	case "rst_n":
		return c.Pins
	case "tx", "rx", "scl", "sda", "sck", "mosi", "miso", "cs", "irq", "rst":
		return c.Pins
	}
	return nil
}

func (c *ChipSpec) PinNote(pin string) string {
	common := map[string]string{
		"PA13": "SWDIO 调试接口", "PA14": "SWCLK 调试接口", "PA15": "JTDI（可复用 GPIO）",
		"PB3": "JTDO（可复用 GPIO）", "PB4": "NJTRST（可复用 GPIO）",
		"PA9": "USART1_TX（默认串口发送）", "PA10": "USART1_RX（默认串口接收）",
		"PA5": "SPI1_SCK / 常用板载 LED", "PA6": "SPI1_MISO", "PA7": "SPI1_MOSI",
		"PB6": "I2C1_SCL", "PB7": "I2C1_SDA",
		"PA0": "WKUP / TIM2_CH1 / ADC_IN0", "PA1": "TIM2_CH2 / ADC_IN1",
		"PA2": "USART2_TX", "PA3": "USART2_RX", "PA4": "SPI1_NSS / DAC_OUT1",
		"PC13": "板载 LED（BluePill）/ 侵入检测", "PF0": "OSC_IN 晶振", "PF1": "OSC_OUT 晶振",
		"GPIO0": "BOOT 模式引脚", "GPIO2": "常用板载 LED", "GPIO20": "UART0_RX（部分型号）", "GPIO21": "UART0_TX（部分型号）",
		"GPIO8": "ESP32-C3 常用板载 LED / I2C SDA（部分型号）",
	}
	if n, ok := common[strings.ToUpper(pin)]; ok {
		return n
	}
	if strings.HasPrefix(pin, "P") && strings.Contains(pin, ".") {
		return "8051 通用 I/O（可复用外设）"
	}
	if c.HasRadio && (strings.HasPrefix(pin, "PA") || strings.HasPrefix(pin, "PB")) {
		return "通用 I/O / 片上射频外设复用"
	}
	return "通用 I/O（支持复用外设）"
}

func (c *ChipSpec) KindOfPin(pin string) string {
	if strings.EqualFold(pin, "PF0") || strings.EqualFold(pin, "PF1") || strings.EqualFold(pin, "PA13") || strings.EqualFold(pin, "PA14") {
		return "system"
	}
	if strings.HasPrefix(pin, "GPIO") {
		return "gpio"
	}
	if strings.Contains(pin, ".") {
		return "gpio"
	}
	return "gpio"
}

type ModuleSpec struct {
	Name         string
	Slug         string // C identifier suffix, e.g. Ra_01
	Vendor       string // 安信可 / 亿佰特 / 乐鑫 / 移远 ...
	VendorEN     string // Ai-Thinker / EBYTE / Espressif ...
	Category     string // lora, lora_uart, lorawan, g24, rf433, uwb, wifi, nbiot, cat1, gsm, ble, gnss
	CategoryName string
	Interface    string // SPI or UART
	Chip         string // SX1278 / SX1262 / LLCC68 / ASR6601 / ESP8266 / nRF24L01+ ...
	Profile      string // sx127x / sx126x / nrf24 / lora_at / lorawan_at / wifi_at / modem_at / ble_at / gnss / rf433_at / uwb_at
	Frequency    string
	DriverDir    string
	Summary      string
	OfficialSDK  string
	OfficialURL  string
	UsageNote    string
	Protocol     string
	Aliases      []string
}

type ComponentSpec struct {
	ID            string
	Name          string
	Group         string
	Interface     string
	Models        string // complete model / alias list, ' / ' or '、' separated
	Summary       string
	MountNote     string // optional direct-solder assembly note (芯片上板)
	OfficialSDK   string // official SDK / datasheet reference suggestion
	OfficialURL   string // official datasheet or vendor documentation link
	UsageNote     string // protocol / address / calibration usage hint
	DefaultBus    string
	DefaultPin    string
	DefaultPin2   string // optional second pin (I2C SDA / UART RX / multi-pin actuator)
	DefaultPin3   string // optional third pin (3-pin actuator)
	DefaultAddr   string
	ReadChannels  string
	WriteChannels string
	CanInit       bool
	CanRead       bool
	CanWrite      bool
}

type PartSpec struct {
	Name        string  `json:"name"`
	Domain      string  `json:"domain"`
	Category    string  `json:"category"`
	Subcategory string  `json:"subcategory"`
	Vendor      string  `json:"vendor"`
	Package     string  `json:"package"`
	Interface   string  `json:"interface"`
	KeyParams   string  `json:"keyParams"`
	PriceUSD    float64 `json:"priceUSD"`
	Stock       int     `json:"stock"`
	LCSC        string  `json:"lcsc"`
	Preferred   bool    `json:"preferred"`
	Priority    string  `json:"priority"`
	OfficialSDK string  `json:"officialSdk"`
	OfficialURL string  `json:"officialUrl"`
	Datasheet   string  `json:"datasheet"`
	DriverDir   string  `json:"driverDir"`
	UsageNote   string  `json:"usageNote"`
	NeedsSDK    bool    `json:"needsSdk"`

	// Per-item triage fields (see classifyGapPart). They make the "type",
	// "driver status", "blocked reason" and "official-doc status" explicit for
	// every catalog row instead of aggregating blocked reasons by family.
	TypeClass         string `json:"typeClass,omitempty"`
	DriverStatus      string `json:"driverStatus,omitempty"`
	BlockedReason     string `json:"blockedReason,omitempty"`
	OfficialDocStatus string `json:"officialDocStatus,omitempty"`
}

// ModulePrefix returns the C identifier prefix for a module.
func ModulePrefix(m ModuleSpec) string {
	return "TileMCU_" + m.Slug
}
