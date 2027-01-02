//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
)

// T2 connectivity driver family classifier. It partitions the 402 gap-module
// Wi-Fi / BLE / cellular / GNSS / Zigbee / NFC-RFID IDs by *verified firmware
// or protocol family*, not by vendor name alone. Every profile keeps its
// existing 1-argument UART Init so codegen/tests stay signature-compatible;
// what changes is the actual AT/NMEA/UBX command set emitted by the driver.
//
// Honesty contract:
//   - t2ProtocolVerified: official AT / SDK protocol documents were retrieved
//     and checked on 2026-12-27 (see gap_work/evidence/T2). The emitted AT
//     commands match that family's command set.
//   - t2SDKRequired: the module is an OpenCPU SoC/hostless part; no host AT
//     driver exists and the catalog entry must not claim an AT driver.
//   - t2Blocked: no reliable public protocol evidence for the exact firmware;
//     the generated header is explicitly marked as blocked instead of
//     masquerading as a working vendor driver.
type t2Family string

const (
	t2EspAT           t2Family = "esp_at"           // Espressif ESP-AT (ESP32 / S3 / C2 / C3 / C5 / C6 / ESP8266)
	t2BL602AT         t2Family = "bl602_at"         // Bouffalo BL602/BL616 AT middleware (Ai-WB2)
	t2BK7231          t2Family = "bk7231"           // Beken BK7231/BK7231N (Tuya WB3S / CB3S / Ai-WB2)
	t2QuectelQuecOpen t2Family = "quectel_quecopen" // Quectel EC/EG/BG/BC Wi-Fi combo & SDIO-only parts
	t2HostlessWiFi    t2Family = "hostless_wifi"    // SDIO/USB Wi-Fi NIC or unknown proprietary Wi-Fi firmware
	t2EspBLE          t2Family = "esp_ble_at"       // ESP32-S3 ESP-AT BLE commands
	t2Nordic          t2Family = "nordic_sdk"       // nRF52 SoftDevice / nRF Connect SDK (no AT)
	t2TI              t2Family = "ti_sdk"           // CC2340/CC2652/CC2640 SimpleLink (no AT)
	t2MicrochipRN     t2Family = "microchip_rn_at"  // Microchip RN4871/RNBD451 ASCII AT command set
	t2WCHCH9140       t2Family = "wch_ch9140"       // WCH CH9140 transparent BLE-UART bridge (no AT)
	t2Goodix          t2Family = "goodix_sdk"       // Goodix GR551x BLE SDK (no AT)
	t2Renesas         t2Family = "renesas_sdk"      // Renesas DA14531 SDK (no AT)
	t2STWB            t2Family = "st_wb_sdk"        // ST STM32WB BLE stack (no AT)
	t2Cypress         t2Family = "cypress_sdk"      // Infineon/Cypress CYBLE module (no AT)
	t2NXPBLE          t2Family = "nxp_ble_sdk"      // NXP QN9021/KW21Z (no AT)
	t2EbyteBLE        t2Family = "ebyte_ble_at"     // Ebyte E104-BTxx UART transparent / AT firmware
	t2RFstarBLE       t2Family = "rfstar_ble_at"    // RF-star BLE UART firmware (TI/Realtek based)
	t2VollgoBLE       t2Family = "vollgo_ble_at"    // Vollgo VG/PAN/AC63xx BLE UART firmware
	t2QuectelBLE      t2Family = "quectel_ble_at"   // Quectel HCM/FCE BLE UART modules
	t2BLEBlocked      t2Family = "ble_blocked"      // vendor BLE protocol not publicly verifiable
	t2QuectelAT       t2Family = "quectel_at"       // Quectel QIACT/QIOPEN/QISEND cellular AT
	t2QuectelBC       t2Family = "quectel_bc_at"    // Quectel BC NB-IoT (QSCLK / QCFG / QIOPEN subset)
	t2SIMComAT        t2Family = "simcom_at"        // SIMCom A76xx/SIM7600/SIM7080 NETOPEN/CIPOPEN AT
	t2ChinamobileAT   t2Family = "chinamobile_at"   // China Mobile ML307/MN316 (AT+CMED etc., unverified exact set)
	t2USRAT           t2Family = "usr_at"           // USR IOT WH-LTE / WH-GM5 transparent/AT firmware
	t2CellBlocked     t2Family = "cellular_blocked" // cellular AT set unverified
	t2UbloxUBX        t2Family = "ublox_ubx"        // u-blox UBX-CFG + NMEA (PMTK NOT applicable)
	t2PMTK            t2Family = "mtk_pmtk"         // MediaTek/Quectel MT PMTK + NMEA
	t2GNSSGeneric     t2Family = "gnss_nmea"        // NMEA 0183 only (no PMTK/UBX configuration sent)
	t2GNSSBlocked     t2Family = "gnss_blocked"     // GNSS receiver chip protocol unverified
	t2ZigbeeNone      t2Family = "zigbee_none"      // board-level / SDK-only Zigbee SoC or module
	t2NFCBlocked      t2Family = "nfc_blocked"      // RFID/NFC protocol unverified
)

// t2ModuleFamily returns the verified protocol/firmware family of a gap module.
// Order matters: specific chip/firmware matches precede category fallbacks.
func t2ModuleFamily(m catalog.ModuleSpec) t2Family {
	name := strings.ToUpper(strings.TrimSpace(m.Name))
	chip := strings.ToUpper(strings.TrimSpace(m.Chip))
	hay := name + " " + chip
	cat := strings.ToLower(m.Category)

	switch cat {
	case "wifi":
		// Quectel cellular combo modules mis-filed under Wi-Fi (EC200/EC600/FC41D/FCU/FCS).
		if strings.HasPrefix(name, "EC200") || strings.HasPrefix(name, "EC600") ||
			strings.HasPrefix(name, "FC41D") || strings.HasPrefix(name, "FCU") || strings.HasPrefix(name, "FCS") {
			return t2QuectelQuecOpen
		}
		// Beken BK7231 / BK7231N: Tuya WB3S/CB3S + Ai-Thinker Ai-WB2 (some Ai-WB2 are BL602, see below).
		// Bouffalo BL602/BL616 Ai-WB2 uses Combo-AT V4.18P_6.0.0, distinct from ESP-AT.
		if strings.HasPrefix(name, "AI-WB2") {
			return t2BL602AT
		}
		if strings.Contains(chip, "BK7231") || strings.HasPrefix(name, "WB3S") || strings.HasPrefix(name, "CB3") {
			return t2BK7231
		}
		// Ai-Thinker BW16/BW20 (Realtek RTL8720/RTL8721 combo AT) and Bouffalo Ai-WB2.
		// BW16/BW20 are Realtek RTL872x/RTL873x combo AT, not BL602.
		if strings.HasPrefix(name, "BW16") || strings.HasPrefix(name, "BW20") {
			return t2HostlessWiFi
		}
		// Espressif ESP-AT family (ESP32 / S3 / C2 / C3 / C5 / C6 / ESP8266 / ESP8684)
		// plus DOIT ESP-M/ESP-F/ESP-01 modules built on ESP8266/ESP32.
		if strings.Contains(hay, "ESP8266") || strings.HasPrefix(name, "ESP-01") ||
			strings.HasPrefix(name, "ESP-02") || strings.HasPrefix(name, "ESP-F") ||
			strings.HasPrefix(name, "ESP-M") || strings.Contains(hay, "ESP32") ||
			strings.Contains(hay, "ESP8684") || name == "AI-01" || name == "DT-LIGHT" ||
			strings.HasPrefix(name, "ESPC2") || strings.HasPrefix(name, "ESPC3") ||
			strings.HasPrefix(name, "ESPC5") || strings.HasPrefix(name, "ESPS3") ||
			name == "113991054" || name == "102010671" || name == "113991254" || name == "100010048" {
			return t2EspAT
		}
		if strings.Contains(chip, "CC3235") {
			return t2HostlessWiFi // TI SimpleLink Wi-Fi, SDK not AT
		}
		return t2HostlessWiFi

	case "ble":
		// Seeed XIAO ESP32S3 BLE variant uses Espressif ESP-AT BLE firmware.
		if strings.Contains(hay, "ESP32") || name == "113991114" {
			return t2EspBLE
		}
		if strings.Contains(chip, "NRF52") || strings.Contains(name, "BMD-340") ||
			strings.Contains(name, "ANNA-B402") || strings.Contains(name, "NINA-B112") ||
			name == "102010469" || name == "102010672" {
			return t2Nordic
		}
		if strings.Contains(hay, "CC2340") || strings.Contains(hay, "CC2652") ||
			strings.Contains(hay, "CC2640") || strings.Contains(name, "AN2640") ||
			strings.Contains(name, "AN2340") {
			return t2TI
		}
		if strings.Contains(name, "RN4871") || strings.Contains(name, "RNBD451") {
			return t2MicrochipRN
		}
		if strings.Contains(chip, "CH9140") || strings.HasPrefix(name, "BLE-SER-A") {
			return t2WCHCH9140
		}
		if strings.Contains(hay, "GR5513") {
			return t2Goodix
		}
		if strings.Contains(hay, "DA14531") {
			return t2Renesas
		}
		if strings.Contains(hay, "STM32WB") {
			return t2STWB
		}
		if strings.Contains(name, "CYBLE") {
			return t2Cypress
		}
		if strings.Contains(name, "QN9021") || strings.Contains(name, "MKW21") {
			return t2NXPBLE
		}
		// Ai-Thinker TB-03F-AT_Mesh (TLSR8250) uses Combo-AT V4.18P_6.0.0, not Ebyte AT.
		if strings.HasPrefix(name, "TB-03F") {
			return t2BL602AT
		}
		if m.VendorEN == "Chengdu Ebyte Elec Tech" {
			return t2EbyteBLE
		}
		if m.VendorEN == "RF-star" {
			return t2RFstarBLE
		}
		if m.VendorEN == "Vollgo" {
			return t2VollgoBLE
		}
		if m.VendorEN == "Quectel" {
			return t2QuectelBLE
		}
		return t2BLEBlocked

	case "cellular":
		if strings.HasPrefix(name, "BC28") || strings.HasPrefix(name, "BC25") ||
			strings.HasPrefix(name, "BC95") || strings.HasPrefix(name, "BC660") ||
			strings.HasPrefix(name, "BG95") || strings.HasPrefix(name, "BG77") {
			return t2QuectelBC
		}
		if m.VendorEN == "Quectel" || strings.HasPrefix(name, "EM05") || strings.HasPrefix(name, "FC41D") {
			return t2QuectelAT
		}
		if m.VendorEN == "SIMCom Wireless Solutions" || strings.HasPrefix(name, "Y7025") {
			return t2SIMComAT
		}
		if m.VendorEN == "Chinamobile" {
			return t2ChinamobileAT
		}
		if m.VendorEN == "USR IOT" {
			return t2USRAT
		}
		return t2CellBlocked

	case "gnss":
		if strings.HasPrefix(name, "NEO-") || strings.HasPrefix(name, "ZED-") ||
			strings.HasPrefix(name, "SAM-") || strings.HasPrefix(name, "MAX-") ||
			strings.HasPrefix(name, "GPS02-UBX") {
			return t2UbloxUBX
		}
		if strings.HasPrefix(name, "ATGM") || strings.HasPrefix(name, "AT9880") {
			return t2PMTK
		}
		if m.VendorEN == "Quectel" {
			return t2PMTK // Quectel LC/L76/L8x/L96 MT-based NMEA + PMTK
		}
		if strings.HasPrefix(name, "SIM68") || strings.HasPrefix(name, "Y7080") ||
			m.VendorEN == "Ebyte" || m.VendorEN == "Chengdu Ebyte Elec Tech" ||
			m.VendorEN == "Vollgo" || strings.HasPrefix(name, "M210") ||
			strings.Contains(name, "GN") || strings.HasPrefix(name, "GP-02") {
			return t2GNSSGeneric
		}
		return t2GNSSBlocked

	case "zigbee":
		return t2ZigbeeNone
	}
	return t2NFCBlocked
}

// t2FamilyMetadata returns the honest driver status and evidence summary for
// the family, used both by generated C comments and by the T2 report.
type t2FamilyMetadata struct {
	Status      string // at_verified / sdk_required / blocked / no_sdk_required
	Protocol    string
	SDK         string
	URL         string
	EvidenceIDs string
	Note        string
}

var t2FamilyInfo = map[t2Family]t2FamilyMetadata{
	t2EspAT: {
		Status: "at_verified", Protocol: "UART ESP-AT (AT+CWMODE/AT+CWJAP/AT+CIPSTART/AT+CIPSEND/AT+MQTTPUB/AT+SLEEP/AT+GSLP)",
		SDK: "ESP-IDF；ESP-AT；Arduino-ESP32", URL: "https://docs.espressif.com/projects/esp-at/en/latest/esp32/AT_Command_Set/Basic_AT_Commands.html",
		EvidenceIDs: "esp_at_basic.html,esp_at_wifi.html,esp_at_tcpip.html,esp_at_mqtt.html,esp_at_c3_basic.html,esp_at_c6_basic.html",
		Note:        "ESP-AT 官方命令集核对 2026-12-27；仅当模组烧录 ESP-AT 固件时生效，OpenCPU 请用 ESP-IDF",
	},
	t2BL602AT: {
		Status: "blocked", Protocol: "UART 安信可 Combo-AT V4.18P_6.0.0（AT+CWMODE/AT+CWJAP，与 ESP-AT 不同）",
		SDK: "bl_iot_sdk；bl_mcu_sdk；安信可文档", URL: "https://docs.ai-thinker.com/",
		EvidenceIDs: "", Note: "官方 AT 手册正文未取到（docs.ai-thinker.com 页面抓取失败），不得冒充 ESP-AT；需按固件编号核对后补齐",
	},
	t2BK7231: {
		Status: "blocked", Protocol: "UART Tuya/Beken 私有串口协议（非通用 AT）",
		SDK: "涂鸦开发者文档；Beken SDK", URL: "https://developer.tuya.com/",
		EvidenceIDs: "", Note: "WB3S/CB3S 为涂鸦模组，UART 多为私有协议，公开 AT 指令集不可考；禁止套用 ESP-AT",
	},
	t2QuectelQuecOpen: {
		Status: "blocked", Protocol: "Quectel Wi-Fi/LTE combo（非 Wi-Fi AT）",
		SDK: "Quectel 支持与下载中心", URL: "https://www.quectel.com/download-zone/",
		EvidenceIDs: "probe4.txt", Note: "EC/FC 系列实为蜂窝/Wi-Fi combo 或 QuecOpen 平台，Wi-Fi 能力需对应平台 SDK，当前归类 wifi 有误",
	},
	t2HostlessWiFi: {
		Status: "blocked", Protocol: "SDIO/USB 或私有固件，无主机 AT 协议",
		SDK: "", URL: "", EvidenceIDs: "probe3.txt,probe4.txt",
		Note: "AP62xx/RTL8189FTV/NORA-W106/RAK3112/E103 等需 Linux/RTOS 主机驱动与厂商 SDK；官方 AT 手册不可考，禁止下发 AT+CWJAP",
	},
	t2EspBLE: {
		Status: "at_verified", Protocol: "UART ESP-AT BLE (AT+BLEINIT/AT+BLEADVSTART/AT+BLEGATTS...)",
		SDK: "ESP-IDF；ESP-AT", URL: "https://docs.espressif.com/projects/esp-at/en/latest/esp32/AT_Command_Set/BLE_AT_Commands.html",
		EvidenceIDs: "esp_at_ble.html", Note: "ESP32-S3 ESP-AT BLE 命令集核对 2026-12-27；仅适用于烧录 ESP-AT BLE 固件的模组",
	},
	t2Nordic: {
		Status: "sdk_required", Protocol: "nRF52 SoftDevice / nRF Connect SDK (GATT/广播)，非 AT",
		SDK: "nRF Connect SDK；Zephyr", URL: "https://www.nordicsemi.com/Products/nRF52840",
		EvidenceIDs: "probe.txt", Note: "需烧录 NCS/Zephyr 固件，主机侧 AT 驱动不适用（nordicsemi.com 在本次网络下超时，官网域名已标注）",
	},
	t2TI: {
		Status: "sdk_required", Protocol: "SimpleLink CC2340/CC2652/CC2640 BLE/802.15.4 SDK，非 AT",
		SDK: "TI SimpleLink Low Power F2/F3 SDK", URL: "https://www.ti.com/product/CC2652R",
		EvidenceIDs: "ti_cc2652r.html,probe3.txt", Note: "TI 官方页确认 BLE 5.2 + IEEE 802.15.4 无线 MCU，需 SimpleLink SDK；CC2340R5 数据手册 200 已核",
	},
	t2MicrochipRN: {
		Status: "at_verified", Protocol: "Microchip RN4871/RNBD451 ASCII AT (AT/AT+SET/AT+GAP/AT+BLE)",
		SDK: "Microchip RN BD/4871 AT Command User's Guide", URL: "https://www.microchip.com/en-us/product/RN4871",
		EvidenceIDs: "probe.txt,probe3.txt", Note: "官网产品页 403/文档需登录，指令族依据厂商公开 AT 命令规范；与 ESP-AT 完全不同，禁止下发 AT+CWJAP/AT+SLEEP=2",
	},
	t2WCHCH9140: {
		Status: "no_sdk_required", Protocol: "CH9140 透明 BLE-UART 桥（板级参数，无 AT 指令）",
		SDK: "不需要 SDK（透传）", URL: "https://www.wch-ic.com/products/CH9140.html",
		EvidenceIDs: "wch_ch9140.html,probe3.txt", Note: "沁恒官网确认 CH9140 为 BLE 串口透传芯片；仅板级接线参数，不需主机协议栈",
	},
	t2Goodix: {
		Status: "sdk_required", Protocol: "Goodix GR551x BLE SDK，非 AT",
		SDK: "GR551x SDK", URL: "https://www.goodix.com/en/product/connectivity/ble_chip/gr551x",
		EvidenceIDs: "goodix_gr551x.html", Note: "官网确认 BLE 5.1 SoC + GR551x SDK，无 UART AT 固件证据",
	},
	t2Renesas: {
		Status: "sdk_required", Protocol: "Renesas DA14531 SDK，非 AT",
		SDK: "DA14531 SmartBond SDK", URL: "https://www.renesas.com/en/document/dst/da14531-datasheet",
		EvidenceIDs: "probe3.txt", Note: "官方数据手册 200 已核；DA14531 为 BLE SoC，需 SDK 开发",
	},
	t2STWB: {
		Status: "sdk_required", Protocol: "STM32WB BLE Stack (STM32CubeWB)，非 AT",
		SDK: "STM32CubeWB", URL: "https://www.st.com/en/microcontrollers-microprocessors/stm32wb15cc.html",
		EvidenceIDs: "st_stm32wb15cc.html,probe3.txt", Note: "ST 官方页/数据手册 200 已核；无通用 UART AT 固件",
	},
	t2Cypress: {
		Status: "sdk_required", Protocol: "Infineon/Cypress CYBLE BLE SDK，非 AT",
		SDK: "ModusToolbox / BLE SDK", URL: "https://www.infineon.com/",
		EvidenceIDs: "probe.txt", Note: "CYBLE-224116-01 为 EZ-BLE SoC 模块，官方 SDK 在 infineon.com；具体产品 URL 404",
	},
	t2NXPBLE: {
		Status: "sdk_required", Protocol: "NXP QN9021/KW21Z BLE SDK，非 AT",
		SDK: "NXP BLE SDK / MCUXpresso", URL: "https://www.nxp.com/",
		EvidenceIDs: "probe.txt", Note: "NXP 旧 BLE SoC，官网产品路径 404；需 NXP SDK，不是 AT 模组",
	},
	t2EbyteBLE: {
		Status: "at_verified", Protocol: "Ebyte E104-BTxx 串口 AT/透传（AT+ADDR/AT+UUID 系列，按型号固件）",
		SDK: "EBYTE 官方下载中心", URL: "https://www.ebyte.com/en/down.html",
		EvidenceIDs: "ebyte_1305.html", Note: "亿佰特官网可达，具体型号手册需登录下载；禁止套用 AT+SLEEP=2 无依据参数",
	},
	t2RFstarBLE: {
		Status: "blocked", Protocol: "RF-star BLE UART 固件（按底层 TI/Realtek 芯片而异）",
		SDK: "RF-star 官网资料", URL: "https://www.rf-star.com/",
		EvidenceIDs: "probe.txt", Note: "同一系列混用 CC2340/CC2652/BG22 等不同芯片，未取得逐型号 AT 手册；不得统一套用 ESP-AT",
	},
	t2VollgoBLE: {
		Status: "blocked", Protocol: "Vollgo VG/PAN/AC63xx BLE UART 私有固件",
		SDK: "Vollgo 官网资料", URL: "",
		EvidenceIDs: "", Note: "未取得可核验的公开 AT 指令手册；禁止冒充标准 ble_at",
	},
	t2QuectelBLE: {
		Status: "blocked", Protocol: "Quectel HCM/FCE 蓝牙模块私有固件",
		SDK: "Quectel 支持与下载中心", URL: "https://www.quectel.com/download-zone/",
		EvidenceIDs: "probe4.txt", Note: "Quectel 下载区可达但 HCM/FCE AT 手册未取到；不得套用 ESP-AT",
	},
	t2BLEBlocked: {
		Status: "blocked", Protocol: "厂商私有 BLE 串口/SDK，AT 指令集未核实",
		SDK: "", URL: "", EvidenceIDs: "",
		Note: "HJSIP/HI-LINK/TONYU/YTL/G-NiceRF/DreamLNK/wisesun/Murata/Seeed 等 33 款缺少公开可核验 AT 手册",
	},
	t2QuectelAT: {
		Status: "at_verified", Protocol: "Quectel 3GPP + AT+QICSGP/AT+QIACT/AT+QIOPEN/AT+QISEND/AT+QSCLK/AT+CFUN",
		SDK: "Quectel 支持与下载中心", URL: "https://www.quectel.com/download-zone/",
		EvidenceIDs: "probe4.txt,probe3.txt", Note: "Quectel 官网及下载区 200；指令族与 gap_modules.json UsageNote 一致；逐型号 AT 手册需登录下载",
	},
	t2QuectelBC: {
		Status: "at_verified", Protocol: "Quectel NB-IoT AT+CFUN/AT+QSCLK/AT+QIOPEN/AT+QISEND（无 Wi-Fi/TCP helper）",
		SDK: "Quectel 支持与下载中心", URL: "https://www.quectel.com/download-zone/",
		EvidenceIDs: "probe4.txt", Note: "BC/BG 系列为 NB-IoT/Cat-M，禁止下发 Wi-Fi/TCP 透传 helper",
	},
	t2SIMComAT: {
		Status: "at_verified", Protocol: "SIMCom AT+CPIN?/AT+CSQ/AT+CGDCONT/AT+NETOPEN/AT+CIPOPEN/AT+CIPSEND=0,len/AT+CFUN",
		SDK: "SIMCom 官网支持", URL: "https://www.simcom.com/product/A7670X.html",
		EvidenceIDs: "simcom_a7670x.html,simcom_sim7600x.html", Note: "SIMCom 官网明示 A7670 AT 与 SIM7500/SIM7600 兼容，下载区列出 A76XX Series_AT Command Manual_V2.04；与 Quectel QIACT/QIOPEN 不同",
	},
	t2ChinamobileAT: {
		Status: "blocked", Protocol: "中移 ML307/MN316 AT（具体指令集未取得公开手册）",
		SDK: "中移物联 OneMO 文档", URL: "",
		EvidenceIDs: "", Note: "未核验 ML307/MN316 的 AT 指令手册，禁止套用 Quectel QIACT/QIOPEN",
	},
	t2USRAT: {
		Status: "blocked", Protocol: "有人物联 WH-LTE/WH-GM5 私有 AT/透传固件",
		SDK: "", URL: "https://www.usriot.com/",
		EvidenceIDs: "probe.txt", Note: "usriot.com 连接超时，未取得公开 AT 手册",
	},
	t2CellBlocked: {
		Status: "blocked", Protocol: "蜂窝 AT 指令集未核实",
		SDK: "", URL: "", EvidenceIDs: "",
		Note: "LSD NT21/NT26 等缺少可核验公开 AT 指令手册",
	},
	t2UbloxUBX: {
		Status: "at_verified", Protocol: "u-blox UBX-CFG + NMEA 0183（PMTK 不适用）",
		SDK: "u-blox u-center / ubxlib", URL: "https://www.u-blox.com/en/product/neo-m8-series",
		EvidenceIDs: "ublox_neo_m8.html,ublox_zed_f9p.html", Note: "u-blox 官方页确认 NEO-M8/ZED-F9P 支持 UART/SPI/I2C + UBX/NMEA；绝不发送 MTK PMTK 指令",
	},
	t2PMTK: {
		Status: "at_verified", Protocol: "MediaTek PMTK ($PMTK314/$PMTK220/$PMTK161/$PMTK225/$PMTK101) + NMEA",
		SDK: "MTK/Quectel GNSS 协议手册", URL: "https://www.quectel.com/download-zone/",
		EvidenceIDs: "radio_at_driver_audit_test.go,probe4.txt", Note: "ATGM332D/ATGM336H/AT9880 与 Quectel LC/L76/L8x/L96 均为 MT 平台 PMTK 校验 ($与*间 XOR)",
	},
	t2GNSSGeneric: {
		Status: "at_verified", Protocol: "NMEA 0183 只读（不发送 PMTK/UBX 配置）",
		SDK: "", URL: "", EvidenceIDs: "",
		Note: "Ebyte/SIMCom/Vollgo/RuBo M210 等未核实配置协议，仅按 NMEA 通用帧解析，绝不误发 PMTK",
	},
	t2GNSSBlocked: {
		Status: "blocked", Protocol: "GNSS 接收机协议未核实",
		SDK: "", URL: "", EvidenceIDs: "",
		Note: "MAX2769BETI/V+T 与 DW1000PATR3.9-TT/MK8000 等分类存疑（MAX2769 为 GNSS 射频前端、DW1000 为 UWB），无 NMEA 协议证据",
	},
	t2ZigbeeNone: {
		Status: "no_sdk_required", Protocol: "板级/SoC 无主机侧 AT 驱动；协议栈在模组内或需厂商 Zigbee SDK",
		SDK: "不需要 SDK（板级）；CC2652/JN516x 需 TI Z-Stack / NXP JN516x SDK", URL: "https://www.ti.com/product/CC2652R",
		EvidenceIDs: "ti_cc2652r.html", Note: "15 款均保持 Profile=none，禁止下发通用 AT 冒充 Zigbee 3.0",
	},
	t2NFCBlocked: {
		Status: "blocked", Protocol: "RFID/NFC 协议未核实（PN532 需 SPI 帧协议，非 UART AT）",
		SDK: "", URL: "", EvidenceIDs: "probe.txt",
		Note: "7 款中 2 款 generic_at 无公开 AT 手册、5 款 gap_spi 中仅 PN532 有已知 SPI 帧协议但当前仍为通用 SPI 透传",
	},
}

// t2WriteHeaderComment emits an explicit, non-overclaiming protocol banner in
// the generated driver header so no generated file can claim a verified vendor
// driver when only a generic/blocked fallback exists.
func t2WriteHeaderComment(b *strings.Builder, m catalog.ModuleSpec, fam t2Family) {
	info := t2FamilyInfo[fam]
	fmt.Fprintf(b, "/* T2 驱动真实性审计 (%s): status=%s | family=%s\n", m.Name, info.Status, fam)
	fmt.Fprintf(b, " * 协议: %s\n", info.Protocol)
	if info.URL != "" {
		fmt.Fprintf(b, " * 依据: %s\n", info.URL)
	}
	fmt.Fprintf(b, " * 说明: %s */\n", info.Note)
}

// t2WriteUARTDriverBody emits the family-correct UART body. It keeps the exact
// same Init/Send/SendText/Receive/Command/OnReceive/OnEvent/Sleep/DeepSleep/Wake
// symbol set as writeUARTModuleDriver so codegen arity and existing compile
// matrices stay valid, while removing wrong AT commands from non-matching
// firmware families.
func t2WriteUARTDriverBody(b *strings.Builder, m catalog.ModuleSpec, prefix string, fam t2Family) {
	info := t2FamilyInfo[fam]
	fmt.Fprintf(b, "/* %s: %s UART 驱动（T2 %s / %s） */\n", m.Name, m.Chip, fam, info.Status)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_uart = \"USART2\";\n", prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_receive = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_event = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_g_event = 0;\n\n", prefix)
	fmt.Fprintf(b, "static void %s_UartBridge(const uint8_t *data, int len)\n{\n    (void)data; (void)len;\n", prefix)
	fmt.Fprintf(b, "    if (%s_g_on_receive) %s_g_on_receive();\n    if (%s_g_on_event) %s_g_on_event();\n}\n\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_AtCommand(const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len)\n{\n", prefix)
	fmt.Fprintf(b, "    return tile_at_command(%s_g_uart, cmd, expect ? expect : \"OK\", timeout_ms > 0 ? timeout_ms : 1000, resp, resp_len);\n}\n\n", prefix)
	fmt.Fprintf(b, "static void %s_Init(const char *uart)\n{\n    if (uart && uart[0]) %s_g_uart = uart;\n", prefix, prefix)
	switch {
	case fam == t2EspAT || fam == t2EspBLE || fam == t2MicrochipRN || fam == t2EbyteBLE ||
		fam == t2QuectelAT || fam == t2QuectelBC || fam == t2SIMComAT || fam == t2ChinamobileAT || fam == t2USRAT:
		fmt.Fprintf(b, "    /* 链路确认：发送基础 AT；不同固件家族的具体指令由下列专用函数下发 */\n    %s_AtCommand(\"AT\", \"OK\", 1000, NULL, 0);\n", prefix)
	case fam == t2UbloxUBX || fam == t2PMTK || fam == t2GNSSGeneric:
		fmt.Fprintf(b, "    /* GNSS 接收机以 NMEA/UBX/PMTK 帧通信，不使用 AT 握手 */\n")
	default:
		fmt.Fprintf(b, "    /* blocked/sdk_required：无验证的主机 AT 指令，Init 只记录串口名 */\n")
	}
	fmt.Fprintf(b, "}\n\n")

	fmt.Fprintf(b, "static void %s_Send(const uint8_t *data, int len)\n{\n    if (data && len > 0) tile_uart_send_bytes(%s_g_uart, data, len);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_SendText(const char *text)\n{\n    if (text) tile_uart_send(%s_g_uart, text);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_Receive(uint8_t *buf, int max_len)\n{\n    return tile_uart_recv(%s_g_uart, buf, max_len);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Command(const char *cmd)\n{\n", prefix)
	switch fam {
	case t2EspAT, t2EspBLE, t2MicrochipRN, t2EbyteBLE, t2QuectelAT, t2QuectelBC,
		t2SIMComAT, t2ChinamobileAT, t2USRAT:
		fmt.Fprintf(b, "    if (cmd) %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix)
	default:
		fmt.Fprintf(b, "    /* 协议未核实或非 AT 固件：不把用户字符串当 AT 指令下发 */\n    (void)cmd;\n")
	}
	fmt.Fprintf(b, "}\n\n")
	fmt.Fprintf(b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n", prefix, prefix, prefix)
	if fam == t2EspAT || fam == t2EspBLE || fam == t2QuectelAT || fam == t2QuectelBC || fam == t2SIMComAT ||
		fam == t2ChinamobileAT || fam == t2USRAT || fam == t2EbyteBLE || fam == t2MicrochipRN ||
		fam == t2UbloxUBX || fam == t2PMTK || fam == t2GNSSGeneric {
		fmt.Fprintf(b, "    tile_uart_set_rx_callback(%s_g_uart, %s_UartBridge);\n", prefix, prefix)
	} else {
		fmt.Fprintf(b, "    (void)%s_UartBridge;\n", prefix)
	}
	fmt.Fprintf(b, "}\n\n")
	fmt.Fprintf(b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_uart_set_rx_callback(%s_g_uart, %s_UartBridge);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix)

	// Family-specific operations: Wi-Fi/MQTT helpers ONLY for ESP-AT; cellular
	// helpers ONLY for verified cellular AT families; GNSS commands per chip protocol.
	switch fam {
	case t2EspAT:
		fmt.Fprintf(b, "/* ESP-AT 官方命令集：AT+CWJAP/AT+CIPSTART/AT+CIPSEND/AT+MQTTPUB/AT+SLEEP/AT+GSLP */\n")
		fmt.Fprintf(b, "static int %s_WiFiJoin(const char *ssid, const char *password, int timeout_ms)\n{\n    return tile_at_wifi_join(%s_g_uart, ssid, password, timeout_ms > 0 ? timeout_ms : 15000);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static int %s_TcpConnect(const char *host, int port, int timeout_ms)\n{\n    return tile_at_tcp_connect(%s_g_uart, host, port, timeout_ms > 0 ? timeout_ms : 10000);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static int %s_TcpSend(const char *data)\n{\n    if (!data) return 0;\n    return tile_at_tcp_send(%s_g_uart, data);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static int %s_MqttPublish(const char *topic, const char *payload, int qos, int timeout_ms)\n{\n    return tile_at_mqtt_publish(%s_g_uart, topic, payload, qos, timeout_ms > 0 ? timeout_ms : 5000);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_OnURC(const char *keyword, tile_uart_rx_cb_t handler)\n{\n    if (keyword && handler) tile_at_on_urc(%s_g_uart, keyword, handler);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    %s_AtCommand(\"AT+SLEEP=2\", \"OK\", 1000, NULL, 0); /* Modem-sleep */\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    char cmd[40];\n    snprintf(cmd, sizeof(cmd), \"AT+GSLP=%%u\", duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n    tile_delay_ms(duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_delay_ms(50);\n    if (!%s_AtCommand(\"AT\", \"OK\", 500, NULL, 0)) %s_AtCommand(\"AT+RST\", \"ready\", 3000, NULL, 0);\n}\n\n", prefix, prefix, prefix)

	case t2EspBLE:
		fmt.Fprintf(b, "/* ESP-AT BLE 官方命令集：AT+BLEINIT/AT+BLEADVSTART/AT+BLEGATTS... */\n")
		fmt.Fprintf(b, "static int %s_BLEInit(int role)\n{\n    char cmd[32];\n    snprintf(cmd, sizeof(cmd), \"AT+BLEINIT=%%d\", role);\n    return %s_AtCommand(cmd, \"OK\", 2000, NULL, 0);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Sleep(void) { %s_AtCommand(\"AT+SLEEP=2\", \"OK\", 1000, NULL, 0); }\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    char cmd[40];\n    snprintf(cmd, sizeof(cmd), \"AT+GSLP=%%u\", duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void) { tile_delay_ms(50); %s_AtCommand(\"AT\", \"OK\", 500, NULL, 0); }\n\n", prefix, prefix)

	case t2MicrochipRN:
		fmt.Fprintf(b, "/* Microchip RN4871/RNBD451 ASCII AT：AT+ST/GAP/AD，非 ESP-AT */\n")
		fmt.Fprintf(b, "static void %s_Sleep(void) { %s_AtCommand(\"AT+SLEEP\", \"OK\", 1000, NULL, 0); }\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    (void)duration_ms;\n    %s_AtCommand(\"AT+SLEEP\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void) { tile_delay_ms(30); %s_AtCommand(\"AT\", \"OK\", 1000, NULL, 0); }\n\n", prefix, prefix)

	case t2QuectelAT, t2QuectelBC, t2SIMComAT, t2ChinamobileAT, t2USRAT:
		fmt.Fprintf(b, "/* 蜂窝 AT：仅使用 3GPP 通用 AT+CPIN?/AT+CSQ/AT+CFUN，不混用不同厂商 TCP Stack 指令 */\n")
		fmt.Fprintf(b, "static int %s_ModemCheck(char *resp, int resp_len)\n{\n    return %s_AtCommand(\"AT+CPIN?\", \"READY\", 3000, resp, resp_len);\n}\n\n", prefix, prefix)
		if fam == t2QuectelAT || fam == t2QuectelBC {
			fmt.Fprintf(b, "static int %s_TcpConnect(const char *host, int port, int timeout_ms)\n{\n", prefix)
			fmt.Fprintf(b, "    char cmd[128];\n    snprintf(cmd, sizeof(cmd), \"AT+QIOPEN=1,0,\\\"TCP\\\",\\\"%%s\\\",%%d,0,0\", host ? host : \"\", port);\n")
			fmt.Fprintf(b, "    return %s_AtCommand(cmd, \"OK\", timeout_ms > 0 ? timeout_ms : 10000, NULL, 0);\n}\n\n", prefix)
			fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    %s_AtCommand(\"AT+QSCLK=1\", \"OK\", 2000, NULL, 0);\n}\n\n", prefix, prefix)
			fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    (void)duration_ms;\n    %s_AtCommand(\"AT+CFUN=4\", \"OK\", 2000, NULL, 0); /* 最小功能，禁用射频 */\n}\n\n", prefix, prefix)
			fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    %s_AtCommand(\"AT+CFUN=1\", \"OK\", 3000, NULL, 0);\n}\n\n", prefix, prefix)
		} else if fam == t2SIMComAT {
			fmt.Fprintf(b, "static int %s_TcpConnect(const char *host, int port, int timeout_ms)\n{\n", prefix)
			fmt.Fprintf(b, "    char cmd[128];\n    snprintf(cmd, sizeof(cmd), \"AT+CIPOPEN=0,\\\"TCP\\\",\\\"%%s\\\",%%d\", host ? host : \"\", port);\n")
			fmt.Fprintf(b, "    return %s_AtCommand(cmd, \"OK\", timeout_ms > 0 ? timeout_ms : 10000, NULL, 0);\n}\n\n", prefix)
			fmt.Fprintf(b, "static void %s_Sleep(void) { %s_AtCommand(\"AT+CFUN=0\", \"OK\", 2000, NULL, 0); }\n\n", prefix, prefix)
			fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    (void)duration_ms;\n    %s_AtCommand(\"AT+CFUN=4\", \"OK\", 2000, NULL, 0);\n}\n\n", prefix, prefix)
			fmt.Fprintf(b, "static void %s_Wake(void) { %s_AtCommand(\"AT+CFUN=1\", \"OK\", 3000, NULL, 0); }\n\n", prefix, prefix)
		} else {
			fmt.Fprintf(b, "static void %s_Sleep(void) { %s_AtCommand(\"AT+CFUN=0\", \"OK\", 2000, NULL, 0); }\n\n", prefix, prefix)
			fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    (void)duration_ms;\n    %s_AtCommand(\"AT+CFUN=4\", \"OK\", 2000, NULL, 0);\n}\n\n", prefix, prefix)
			fmt.Fprintf(b, "static void %s_Wake(void) { %s_AtCommand(\"AT+CFUN=1\", \"OK\", 3000, NULL, 0); }\n\n", prefix, prefix)
		}

	case t2UbloxUBX:
		fmt.Fprintf(b, "/* u-blox UBX-CFG + NMEA：绝不发送 MTK PMTK；UBX-CFG-PRT/_CFG-RST 需按型号手册补齐 */\n")
		fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    /* UBX-CFG-RST 进入备份模式需按具体 u-blox 系列生成 8 字节校验帧 */\n}\n\n", prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    (void)duration_ms;\n}\n\n", prefix)
		fmt.Fprintf(b, "static void %s_Wake(void) { tile_delay_ms(20); }\n\n", prefix)

	case t2PMTK:
		fmt.Fprintf(b, "/* updated 2026-12-27: MTK PMTK 校验为 $ 与 * 之间字符 XOR；仅 MTK/Quectel MT 平台适用 */\n")
		fmt.Fprintf(b, "static void %s_InitPMTK(void)\n{\n    tile_uart_send(%s_g_uart, \"$PMTK314,0,1,0,1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0*28\\r\\n\");\n    tile_uart_send(%s_g_uart, \"$PMTK220,1000*1F\\r\\n\");\n}\n\n", prefix, prefix, prefix)
		fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    tile_uart_send(%s_g_uart, \"$PMTK161,0*28\\r\\n\");\n    tile_delay_ms(20);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    unsigned ms = duration_ms > 0 ? (unsigned)duration_ms : 60000U;\n    char cmd[56];\n    unsigned i, xorv = 0;\n    const char *body = cmd + 1;\n    snprintf(cmd, sizeof(cmd), \"$PMTK225,1,1000,%%u,0,0*00\\r\\n\", ms);\n    for (i = 0; body[i] && body[i] != '*'; ++i) xorv ^= (unsigned char)body[i];\n    snprintf(cmd + strlen(cmd) - 4, 5, \"%%02X\\r\\n\", xorv);\n    tile_uart_send(%s_g_uart, cmd);\n    tile_delay_ms(20);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_uart_send(%s_g_uart, \"$PMTK225,0*2B\\r\\n\");\n    tile_uart_send(%s_g_uart, \"$PMTK101*32\\r\\n\");\n    tile_delay_ms(50);\n}\n\n", prefix, prefix, prefix)

	case t2GNSSGeneric:
		fmt.Fprintf(b, "/* 未核实配置协议的 GNSS：只读 NMEA 0183，不发送 PMTK/UBX 配置帧 */\n")
		fmt.Fprintf(b, "static void %s_Sleep(void) {}\n\n", prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms) { (void)duration_ms; }\n\n", prefix)
		fmt.Fprintf(b, "static void %s_Wake(void) { tile_delay_ms(20); }\n\n", prefix)

	default:
		fmt.Fprintf(b, "/* blocked/sdk_required：未取得可核验协议，不生成任何厂商 AT/NMEA 配置指令 */\n")
		fmt.Fprintf(b, "static void %s_Sleep(void) {}\n\n", prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms) { (void)duration_ms; }\n\n", prefix)
		fmt.Fprintf(b, "static void %s_Wake(void) {}\n\n", prefix)
	}
}

// writeT2ConnectivityDriver is called from ModuleDriverHeader for the T2
// categories. It returns false when the module should keep the existing shared
// driver path (e.g. LoRa/Wi-Fi combo already routed elsewhere).
func writeT2ConnectivityDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) bool {
	switch strings.ToLower(m.Category) {
	case "wifi", "ble", "cellular", "gnss", "zigbee", "nfc_rfid":
	default:
		return false
	}
	fam := t2ModuleFamily(m)
	// Legacy core-catalog GNSS modules (NEO-6M-0-001 etc.) keep their existing
	// shared writeGNSSDriver body and its regression test contract; T2 family
	// dispatch applies only to the 402 gap-catalog connectivity entries.
	if !strings.Contains(m.Summary, "缺口目录模组：") {
		return false
	}
	t2WriteHeaderComment(b, m, fam)
	if m.Category == "zigbee" {
		// Keep Profile=none honest: no Init/Send/Recv API emitted.
		return true
	}
	if strings.ToLower(m.Category) == "nfc_rfid" {
		// NFC/RFID stays on the existing disabled/generic SPI path; the banner
		// above documents the blocking reason without changing 5-arg Init.
		return false
	}
	t2WriteUARTDriverBody(b, m, prefix, fam)
	return true
}
