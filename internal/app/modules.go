package app

import (
	"strconv"
	"strings"
	"sync"
	"tilemcu/internal/catalog"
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

var (
	moduleIndexMu  sync.RWMutex
	moduleIndexLen int
	moduleIndexMap map[string]int
)

func ensureModuleIndex() map[string]int {
	n := len(moduleDB)
	moduleIndexMu.RLock()
	if moduleIndexMap != nil && moduleIndexLen == n {
		m := moduleIndexMap
		moduleIndexMu.RUnlock()
		return m
	}
	moduleIndexMu.RUnlock()

	moduleIndexMu.Lock()
	defer moduleIndexMu.Unlock()
	if moduleIndexMap != nil && moduleIndexLen == len(moduleDB) {
		return moduleIndexMap
	}
	idx := make(map[string]int, len(moduleDB)*3)
	// First pass: primary Name and Slug take precedence over Aliases.
	for i := range moduleDB {
		if k := strings.ToLower(strings.TrimSpace(moduleDB[i].Name)); k != "" {
			if _, ok := idx[k]; !ok {
				idx[k] = i
			}
		}
		if k := strings.ToLower(strings.TrimSpace(moduleDB[i].Slug)); k != "" {
			if _, ok := idx[k]; !ok {
				idx[k] = i
			}
		}
	}
	for i := range moduleDB {
		for _, a := range moduleDB[i].Aliases {
			if k := strings.ToLower(strings.TrimSpace(a)); k != "" {
				if _, ok := idx[k]; !ok {
					idx[k] = i
				}
			}
		}
	}
	moduleIndexMap = idx
	moduleIndexLen = len(moduleDB)
	return idx
}

func ModuleByName(name string) *ModuleSpec {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return nil
	}
	idx := ensureModuleIndex()
	if i, ok := idx[key]; ok && i < len(moduleDB) {
		return &moduleDB[i]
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

var (
	moduleNamesMu    sync.RWMutex
	moduleNamesDBLen int
	moduleNamesByCat map[string][]string
	moduleNamesAll   []string
)

// ModuleNamesForCategory returns the model names in a category. The catalog is
// static after init, so cache the derived name lists instead of scanning and
// allocating ~1.5k strings on every inspector frame.
func ModuleNamesForCategory(cat string) []string {
	n := len(moduleDB)
	moduleNamesMu.RLock()
	if moduleNamesByCat != nil && moduleNamesDBLen == n {
		if cached, ok := moduleNamesByCat[cat]; ok {
			moduleNamesMu.RUnlock()
			return cached
		}
	}
	moduleNamesMu.RUnlock()

	out := make([]string, 0, 16)
	for _, m := range moduleDB {
		if moduleCategoryMatches(cat, m.Category) {
			out = append(out, m.Name)
		}
	}
	moduleNamesMu.Lock()
	if moduleNamesByCat == nil || moduleNamesDBLen != n {
		moduleNamesByCat = make(map[string][]string, 16)
		moduleNamesDBLen = n
		moduleNamesAll = nil
	}
	if prev, ok := moduleNamesByCat[cat]; ok {
		moduleNamesMu.Unlock()
		return prev
	}
	moduleNamesByCat[cat] = out
	moduleNamesMu.Unlock()
	return out
}

func AllModuleNames() []string {
	n := len(moduleDB)
	moduleNamesMu.RLock()
	if moduleNamesAll != nil && moduleNamesDBLen == n {
		cached := moduleNamesAll
		moduleNamesMu.RUnlock()
		return cached
	}
	moduleNamesMu.RUnlock()

	out := make([]string, 0, len(moduleDB))
	for _, m := range moduleDB {
		out = append(out, m.Name)
	}
	moduleNamesMu.Lock()
	if moduleNamesDBLen != n || moduleNamesAll == nil {
		moduleNamesAll = out
	}
	cached := moduleNamesAll
	moduleNamesMu.Unlock()
	return cached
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
	// 阶段1：2596 缺口清单新增的 15 个模组分类
	case "zigbee":
		return "Zigbee / Thread / Matter"
	case "ble_soc":
		return "BLE SoC / 蓝牙模组"
	case "wifi6":
		return "WiFi 4/6/6E / HaLow"
	case "sub1g":
		return "Sub-1GHz FSK / OOK"
	case "cellular":
		return "蜂窝 4G/5G / RedCap"
	case "gnss_rtk":
		return "GNSS / RTK / 北斗"
	case "lorawan_node":
		return "LoRaWAN 节点模组"
	case "nfc_rfid":
		return "NFC / RFID 模组"
	case "uwb_chip":
		return "UWB 测距定位"
	case "satellite":
		return "卫星通信"
	case "storage_power":
		return "存储 / 安全 / 电源模组"
	case "camera":
		return "摄像头 / 视觉模组"
	case "display":
		return "显示模组"
	case "wired_bus":
		return "有线接口 / 工业总线"
	case "audio_voice":
		return "音频 / 语音模组"
	case "industrial_exec":
		return "工业 / 执行模组"
	}
	return "无线"
}

func ModulePrefix(m ModuleSpec) string {
	// Vendor-neutral C prefix; every model still gets its own driver header.
	return catalog.ModulePrefix(m)
}

func ModuleHeaderFile(m ModuleSpec) string {
	return strings.ToLower(m.Slug) + "_driver.h"
}

func moduleCategoryMatches(want, cat string) bool {
	want = strings.TrimSpace(want)
	if want == "" || want == "all" {
		return true
	}
	if !strings.Contains(want, ",") {
		return want == cat
	}
	for _, token := range strings.Split(want, ",") {
		if strings.TrimSpace(token) == cat {
			return true
		}
	}
	return false
}

var (
	moduleSeriesMu    sync.RWMutex
	moduleSeriesDBLen int
	moduleSeriesCache map[string][]string
)

// ModuleSeriesNames returns every model of a category (comma-separated
// categories such as "lora,lorawan" are supported).
func ModuleSeriesNames(cat string) []string {
	n := len(moduleDB)
	moduleSeriesMu.RLock()
	if moduleSeriesCache != nil && moduleSeriesDBLen == n {
		if cached, ok := moduleSeriesCache[cat]; ok {
			moduleSeriesMu.RUnlock()
			return cached
		}
	}
	moduleSeriesMu.RUnlock()

	out := make([]string, 0, 16)
	for _, m := range moduleDB {
		if moduleCategoryMatches(cat, m.Category) {
			out = append(out, m.Name)
		}
	}
	moduleSeriesMu.Lock()
	if moduleSeriesCache == nil || moduleSeriesDBLen != n {
		moduleSeriesCache = make(map[string][]string, 16)
		moduleSeriesDBLen = n
	}
	moduleSeriesCache[cat] = out
	moduleSeriesMu.Unlock()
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
	// 阶段1：2596 缺口清单新增分类的能力描述（阶段2 按 profile 补齐驱动操作集）
	case "zigbee":
		return sleep + "SPI/UART 初始化 / Zigbee·Thread·Matter 节点配置 / 入网与组播 / 报告属性读写 / 发送 / 接收 / 回调"
	case "ble_soc":
		return sleep + "UART/SPI 初始化 / BLE 广播与连接参数配置 / GATT 服务读写 / 发送 / 接收 / 收到消息回调 / 中断事件回调"
	case "wifi6":
		return sleep + "SDIO/SPI/UART 初始化 / WiFi 4·6·6E·HaLow 扫描与热点连接 / TCP·UDP·MQTT / 发送 / 接收 / URC 监听"
	case "sub1g":
		return sleep + "SPI/UART 初始化 / Sub-1GHz FSK·OOK·GFSK 频率与速率配置 / 发送 / 接收 / RSSI / 收到消息回调"
	case "cellular":
		return sleep + "UART 初始化 / AT 指令 / SIM 与注网 / CSQ 信号 / TCP·UDP·MQTT / 注网状态 URC / 低功耗模式"
	case "gnss_rtk":
		return sleep + "UART 初始化 / NMEA-0183 与 RTCM 差分接收 / 经纬度·UTC·卫星数·定位精度读取 / 回调"
	case "lorawan_node":
		return sleep + "SPI/UART 初始化 / LoRaWAN 参数配置 / OTAA·ABP 入网 / 上行发送 / 下行接收 / 收到消息回调"
	case "nfc_rfid":
		return sleep + "SPI/UART 初始化 / 寻卡与防冲突 / UID 与扇区读写 / NFC 标签读写 / 回调"
	case "uwb_chip":
		return sleep + "SPI/UART 初始化 / UWB 信道与天线配置 / 测距与定位 / 发送 / 接收 / 回调"
	case "satellite":
		return sleep + "UART 初始化 / AT 指令 / 短报文与卫星链路注册 / 发送 / 接收 / URC 监听"
	case "storage_power":
		return sleep + "I2C/SPI/GPIO 初始化 / FRAM·Flash 读写擦除 / 加密认证 / 电池充放电与电源路径管理 / 状态读取"
	case "camera":
		return sleep + "DCMI/SPI/UART 初始化 / 图像传感器寄存器配置 / 帧捕获 / 视觉识别结果读取 / 回调"
	case "display":
		return sleep + "SPI/I2C 初始化 / 显示控制器配置 / 显存刷新 / 局部刷新 / 背光与休眠控制"
	case "wired_bus":
		return sleep + "UART/SPI/USB 初始化 / USB-UART·CAN·RS485·以太网配置 / 帧发送 / 帧接收 / 中断回调"
	case "audio_voice":
		return sleep + "UART/I2S/SPI 初始化 / 音频编解码与功放配置 / 语音识别与播报 / 音量控制 / 回调"
	}
	return sleep + "初始化 / 发送 / 接收 / 指令 / 回调"
}
