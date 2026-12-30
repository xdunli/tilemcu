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
	add(`D:\Ai-Thinker-2.4G-Driver`, "g24", "2.4G", "SPI", "2.4GHz ISM", "2.4G 专有协议收发模块",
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

// ModuleDriverHeader renders a self-contained, compilable stub driver header.
// It keeps the exported project buildable out of the box; replace bodies with
// the real Ai-Thinker driver source from m.DriverDir when targeting hardware.
func ModuleDriverHeader(m ModuleSpec) string {
	prefix := ModulePrefix(m)
	var b strings.Builder
	b.WriteString("/*\n")
	b.WriteString(" * " + m.Name + " (" + m.CategoryName + ") generated driver stub\n")
	b.WriteString(" * Interface: " + m.Interface + " | Band: " + m.Frequency + "\n")
	b.WriteString(" * Official reference project: " + m.DriverDir + "\\" + m.Name + "\n")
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
	if m.Category == "uwb" {
		b.WriteString("static inline int " + prefix + "_Range(void)\n{\n")
		b.WriteString("    tile_trace(\"" + m.Name + " range\");\n    return 0;\n}\n\n")
	}
	b.WriteString("#endif /* TILE_DRIVER_" + strings.ToUpper(m.Slug) + "_H */\n")
	return b.String()
}