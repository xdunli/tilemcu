package main

import (
	"strconv"
	"strings"
)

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
	key := strings.TrimSpace(name)
	if key == "" {
		return nil
	}
	for i := range moduleDB {
		if strings.EqualFold(moduleDB[i].Name, key) || strings.EqualFold(moduleDB[i].Slug, key) {
			return &moduleDB[i]
		}
	}
	for i := range moduleDB {
		for _, a := range moduleDB[i].Aliases {
			if strings.EqualFold(a, key) {
				return &moduleDB[i]
			}
		}
	}
	return nil
}

// ModuleNamesMatching finds models by name, alias, vendor, chip or category.
func ModuleNamesMatching(query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	out := []string{}
	for _, m := range moduleDB {
		hay := strings.ToLower(m.Name + " " + m.Vendor + " " + m.VendorEN + " " + m.Category + " " + m.CategoryName + " " + m.Chip + " " + m.Interface + " " + m.Frequency + " " + m.Summary + " " + strings.Join(m.Aliases, " "))
		if strings.Contains(hay, q) {
			out = append(out, m.Name)
		}
	}
	return out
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
		return "LoRa (SPI)"
	case "lora_uart":
		return "LoRa AT (UART)"
	case "lorawan":
		return "LoRaWAN (UART)"
	case "g24":
		return "2.4G (SPI)"
	case "rf433":
		return "RF433"
	case "uwb":
		return "UWB"
	case "wifi":
		return "WiFi AT"
	case "nbiot":
		return "NB-IoT"
	case "cat1":
		return "4G Cat.1"
	case "gsm":
		return "GSM/GPRS"
	case "ble":
		return "蓝牙串口"
	case "gnss":
		return "GNSS"
	}
	return "无线"
}

func ModulePrefix(m ModuleSpec) string {
	// Vendor-neutral C prefix; every model still gets its own driver header.
	return "TileMCU_" + m.Slug
}

func ModuleHeaderFile(m ModuleSpec) string {
	return strings.ToLower(m.Slug) + "_driver.h"
}

// ModuleSeriesNames returns every model of a category.
func ModuleSeriesNames(cat string) []string {
	out := []string{}
	for _, m := range moduleDB {
		if m.Category == cat {
			out = append(out, m.Name)
		}
	}
	return out
}

func ModuleSeriesText(cat string) string {
	names := ModuleSeriesNames(cat)
	if len(names) == 0 {
		return ""
	}
	return strings.Join(names, " / ") + "（" + strconv.Itoa(len(names)) + " 款）"
}

// ModuleCapabilitySummary describes the operation set generated for a module
// category. Every operation is also emitted as a model-specific block.
func ModuleCapabilitySummary(cat string) string {
	sleep := "低功耗睡眠 / 深度睡眠 / 唤醒 / "
	switch cat {
	case "lora":
		return sleep + "SPI 初始化 / LoRa 参数配置（频率、带宽、扩频因子、编码率、功率、同步字、CRC、前导码）/ 进入接收 / 发送 / 接收 / 休眠待机 / RSSI·SNR / 收到消息回调 / 中断事件回调 / LoRaWAN 参数配置 / OTAA·ABP 入网 / 上行发送 / 下行接收"
	case "lora_uart":
		return sleep + "UART 初始化 / AT 配置 LoRa 参数 / 发送 / 接收 / AT 指令 / 休眠待机 / 收到消息回调 / 中断事件回调"
	case "lorawan":
		return sleep + "UART 初始化 / LoRaWAN 参数配置 / OTAA·ABP 入网 / 上行发送 / 下行接收 / AT 指令 / 发送 / 接收 / 收到消息回调 / 中断事件回调"
	case "wifi":
		return sleep + "UART 初始化 / AT 指令 / 连接热点 / TCP 连接 / TCP 发送 / MQTT 发布 / 串口发送 / 串口接收 / URC 监听 / 中断事件回调"
	case "nbiot", "cat1", "gsm":
		return sleep + "UART 初始化 / AT 指令 / 注网 / TCP 连接 / TCP 发送 / MQTT 发布 / 串口发送 / 串口接收 / URC 监听 / 中断事件回调"
	case "ble":
		return sleep + "UART 初始化 / AT 指令 / 串口发送 / 串口接收 / 收到消息回调 / 中断事件回调"
	case "gnss":
		return sleep + "UART 初始化 / NMEA 接收 / AT 指令 / 收到消息回调 / 中断事件回调"
	case "g24":
		return sleep + "SPI 初始化 / 寄存器配置指令 / 发送 / 接收 / 收到消息回调 / 中断事件回调"
	case "rf433":
		return sleep + "UART 初始化 / AT 指令 / 发送 / 接收 / 收到消息回调 / 中断事件回调"
	case "uwb":
		return sleep + "UART 初始化 / AT 指令 / 测距 / 发送 / 接收 / 收到消息回调 / 中断事件回调"
	}
	return sleep + "初始化 / 发送 / 接收 / 指令 / 回调"
}
