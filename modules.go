package main

import (
	"strings"
)

// ModuleSpec describes one Ai-Thinker wireless module supported as a component.
type ModuleSpec struct {
	Name         string
	Slug         string // C identifier suffix, e.g. Ra_01
	Category     string // lora, g24, rf433, uwb
	CategoryName string
	Interface    string // SPI or UART
	Frequency    string
	DriverDir    string
	Summary      string
}

var moduleDB []ModuleSpec

func init() {
	moduleDB = buildModules()
}

func buildModules() []ModuleSpec {
	out := []ModuleSpec{}
	add := func(dir, cat, catName, iface, freq, summary string, names ...string) {
		for _, n := range names {
			out = append(out, ModuleSpec{
				Name: n, Slug: moduleSlug(n), Category: cat, CategoryName: catName,
				Interface: iface, Frequency: freq, DriverDir: dir, Summary: summary,
			})
		}
	}
	loraDir := `D:\Ai-Thinker-LoRa-Driver`
	add(loraDir, "lora", "LoRa", "SPI", "410-525MHz / 803-930MHz", "SX127x / SX126x 系列 LoRa 收发模块",
		"Ra-01", "Ra-01H", "Ra-01S", "Ra-01S-P", "Ra-01SC", "Ra-01SC-P", "Ra-01SCH", "Ra-01SCH-P",
		"Ra-01SH", "Ra-01SH-P", "Ra-02", "Ra-03SCH", "Ra-05", "Ra-05U")
	add(`D:\Ai-Thinker-2.4G-Driver`, "g24", "2.4G", "SPI", "2.4GHz ISM", "2.4G 专有协议收发模块（NF 系列 / SI24R1 / BK2425 / CI24R1 / NRF24L01+ 同驱动）",
		"NF-03", "NF-01-S", "NF-01-N", "NF-02-PA", "NF-02-SM", "NF-02-PE",
		"NF-04", "NF-04-MI", "NF-05", "NF-05-S",
		"BK2425", "CI24R1", "NRF24L01P", "SI24R1")
	add(`D:\Ai-Thinker-RF433-Driver`, "rf433", "RF433", "UART", "433MHz", "433MHz 串口 AT 透传模块",
		"Ai-SG01", "Ai-SG01-P")
	add(`D:\Ai-Thinker-UWB-Driver`, "uwb", "UWB", "UART", "3.5-6.5GHz", "UWB 高精度测距/定位模块（AT 指令）",
		"BU01", "BU03", "BU04")
	return out
}

func moduleSlug(name string) string {
	var b strings.Builder
	for i, r := range name {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9' && i > 0)
		if ok {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

func ListModules() []ModuleSpec { return moduleDB }

func ModuleByName(name string) *ModuleSpec {
	for i := range moduleDB {
		if strings.EqualFold(moduleDB[i].Name, name) {
			return &moduleDB[i]
		}
	}
	return nil
}

func ModuleNamesForCategory(cat string) []string {
	out := []string{}
	for _, m := range moduleDB {
		if cat == "" || m.Category == cat {
			out = append(out, m.Name)
		}
	}
	return out
}

func AllModuleNames() []string {
	out := make([]string, 0, len(moduleDB))
	for _, m := range moduleDB {
		out = append(out, m.Name)
	}
	return out
}

func ModuleCategoryLabel(cat string) string {
	switch cat {
	case "lora":
		return "LoRa"
	case "g24":
		return "2.4G"
	case "rf433":
		return "RF433"
	case "uwb":
		return "UWB"
	}
	return "无线"
}

func ModulePrefix(m ModuleSpec) string {
	return "AiThinker_" + m.Slug
}

func ModuleHeaderFile(m ModuleSpec) string {
	return strings.ToLower(m.Slug) + "_driver.h"
}

// ModuleSeriesNames returns every model sharing the same generated driver
// family (same category/interface/code path). Palette rows and block help text
// show this complete list instead of hiding variants behind one example model.
func ModuleSeriesNames(cat string) []string {
	out := []string{}
	for _, m := range moduleDB {
		if m.Category == cat {
			out = append(out, m.Name)
		}
	}
	return out
}

// ModuleSeriesText lists all models of a module family on one line, e.g.
// "Ra-01 / Ra-01H / ...（14 款）". The models are never abbreviated: only the
// UI truncates visually, while full text remains in the tooltip/inspector.
func ModuleSeriesText(cat string) string {
	names := ModuleSeriesNames(cat)
	if len(names) == 0 {
		return ""
	}
	return strings.Join(names, " / ") + "（" + itoa(len(names)) + " 款同驱动系列）"
}

// ModuleCapabilitySummary describes the generated operation set available for
// a module category, shown in palette tooltips/inspector help.
func ModuleCapabilitySummary(cat string) string {
	switch cat {
	case "lora":
		return "初始化 / LoRa 参数配置（频率、带宽、扩频因子、编码率、功率、同步字、CRC、前导码）/ 进入接收监听 / 发送 / 接收 / 休眠待机 / RSSI·SNR / 中断与收到消息回调 / LoRaWAN 参数配置 / OTAA·ABP 入网 / 上行发送 / 下行接收 / 收发与入网事件回调"
	case "g24":
		return "初始化 / 发送 / 接收 / 指令配置 / 收到消息回调 / 模块中断事件回调"
	case "rf433":
		return "初始化 / AT 指令 / 发送 / 接收 / 收到消息回调 / 模块中断事件回调"
	case "uwb":
		return "初始化 / AT 指令 / 测距 / 发送 / 接收 / 收到消息回调 / 模块中断事件回调"
	}
	return "初始化 / 发送 / 接收 / 指令 / 回调"
}

// ModuleDriverHeader renders a self-contained, compilable stub driver header.
// It keeps the exported project buildable out of the box; replace bodies with
// the real Ai-Thinker driver source from m.DriverDir when targeting hardware.
func ModuleDriverHeader(m ModuleSpec) string {
	prefix := ModulePrefix(m)
	var b strings.Builder
	b.WriteString("/*\n")
	b.WriteString(" * " + m.Name + " (" + m.CategoryName + ") generated driver stub\n")
	b.WriteString(" * Interface: " + m.Interface + " | Band: " + m.Frequency + "\n")
	b.WriteString(" * Same-driver series: " + strings.Join(ModuleSeriesNames(m.Category), ", ") + "\n")
	b.WriteString(" * Official reference project: " + m.DriverDir + "\\" + m.Name + "\n")
	b.WriteString(" * Capabilities: " + ModuleCapabilitySummary(m.Category) + "\n")
	b.WriteString(" * The inline stubs below keep this exported project buildable on a host.\n")
	b.WriteString(" * Replace them with the real Ai-Thinker driver for hardware deployment.\n")
	b.WriteString(" */\n")
	b.WriteString("#ifndef TILE_DRIVER_" + strings.ToUpper(m.Slug) + "_H\n")
	b.WriteString("#define TILE_DRIVER_" + strings.ToUpper(m.Slug) + "_H\n\n")
	b.WriteString("#include \"tile_hal.h\"\n\n")
	if m.Interface == "SPI" {
		b.WriteString("static inline void " + prefix + "_Init(const char *spi, const char *cs, const char *irq, const char *rst)\n{\n")
		b.WriteString("    (void)spi; (void)cs; (void)irq; (void)rst;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " init (" + m.Interface + ")\");\n}\n\n")
	} else {
		b.WriteString("static inline void " + prefix + "_Init(const char *uart)\n{\n")
		b.WriteString("    (void)uart;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " init (" + m.Interface + ")\");\n}\n\n")
	}
	b.WriteString("static inline void " + prefix + "_Send(const uint8_t *data, int len)\n{\n")
	b.WriteString("    (void)data; (void)len;\n")
	b.WriteString("    tile_trace(\"" + m.Name + " send\");\n}\n\n")
	b.WriteString("static inline void " + prefix + "_SendText(const char *text)\n{\n")
	b.WriteString("    (void)text;\n")
	b.WriteString("    tile_trace(\"" + m.Name + " send text\");\n}\n\n")
	b.WriteString("static inline int " + prefix + "_Receive(uint8_t *buf, int max_len)\n{\n")
	b.WriteString("    (void)buf; (void)max_len;\n")
	b.WriteString("    tile_trace(\"" + m.Name + " receive\");\n    return 0;\n}\n\n")
	b.WriteString("static inline void " + prefix + "_Command(const char *cmd)\n{\n")
	b.WriteString("    (void)cmd;\n")
	b.WriteString("    tile_trace(\"" + m.Name + " command\");\n}\n\n")
	// Interrupt / event callbacks are shared by every module family.
	b.WriteString("typedef void (*" + prefix + "_Callback)(void);\n")
	b.WriteString("static inline void " + prefix + "_OnReceive(" + prefix + "_Callback handler)\n{\n")
	b.WriteString("    (void)handler;\n")
	b.WriteString("    tile_trace(\"" + m.Name + " on receive callback\");\n}\n\n")
	b.WriteString("static inline void " + prefix + "_OnEvent(int event, " + prefix + "_Callback handler)\n{\n")
	b.WriteString("    (void)event; (void)handler;\n")
	b.WriteString("    tile_trace(\"" + m.Name + " on event callback\");\n}\n\n")
	if m.Category == "uwb" {
		b.WriteString("static inline int " + prefix + "_Range(void)\n{\n")
		b.WriteString("    tile_trace(\"" + m.Name + " range\");\n    return 0;\n}\n\n")
	}
	if m.Category == "lora" {
		b.WriteString("/* ---- LoRa physical layer configuration & control ---- */\n")
		b.WriteString("static inline void " + prefix + "_LoraConfig(float freq_mhz, int bw_khz, int sf, int cr, int power_dbm, int sync_word, int crc_on, int preamble)\n{\n")
		b.WriteString("    (void)freq_mhz; (void)bw_khz; (void)sf; (void)cr; (void)power_dbm; (void)sync_word; (void)crc_on; (void)preamble;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " LoRa config\");\n}\n\n")
		b.WriteString("static inline void " + prefix + "_LoraStartReceive(int timeout_ms)\n{\n")
		b.WriteString("    (void)timeout_ms;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " LoRa start receive\");\n}\n\n")
		b.WriteString("static inline void " + prefix + "_LoRaSleep(int sleep)\n{\n")
		b.WriteString("    (void)sleep;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " LoRa sleep/standby\");\n}\n\n")
		b.WriteString("static inline void " + prefix + "_LoRaReadSignal(int *rssi_dbm, int *snr_db)\n{\n")
		b.WriteString("    if (rssi_dbm) { *rssi_dbm = -120; }\n")
		b.WriteString("    if (snr_db) { *snr_db = 0; }\n")
		b.WriteString("    tile_trace(\"" + m.Name + " LoRa read RSSI/SNR\");\n}\n\n")
		b.WriteString("/* ---- LoRaWAN stack configuration, join, uplink/downlink ---- */\n")
		b.WriteString("static inline void " + prefix + "_LoRaWANConfig(const char *region, int activation, const char *dev_eui, const char *join_eui, const char *app_key, const char *dev_addr, const char *nwk_skey, const char *app_skey, int adr_on, const char *data_rate)\n{\n")
		b.WriteString("    (void)region; (void)activation; (void)dev_eui; (void)join_eui; (void)app_key; (void)dev_addr; (void)nwk_skey; (void)app_skey; (void)adr_on; (void)data_rate;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " LoRaWAN config\");\n}\n\n")
		b.WriteString("static inline int " + prefix + "_LoRaWANJoin(int timeout_ms)\n{\n")
		b.WriteString("    (void)timeout_ms;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " LoRaWAN join\");\n    return 1;\n}\n\n")
		b.WriteString("static inline int " + prefix + "_LoRaWANSendText(const char *text, int port, int confirmed)\n{\n")
		b.WriteString("    (void)text; (void)port; (void)confirmed;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " LoRaWAN send uplink\");\n    return 1;\n}\n\n")
		b.WriteString("static inline int " + prefix + "_LoRaWANReceive(uint8_t *buf, int max_len)\n{\n")
		b.WriteString("    (void)buf; (void)max_len;\n")
		b.WriteString("    tile_trace(\"" + m.Name + " LoRaWAN receive downlink\");\n    return 0;\n}\n\n")
	}
	b.WriteString("#endif /* TILE_DRIVER_" + strings.ToUpper(m.Slug) + "_H */\n")
	return b.String()
}
