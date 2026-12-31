package main

import "strings"

// ModuleSpec describes one wireless module supported by TileMCU. Every model
// has its own catalog entry and its own model-specific operation blocks, even
// when several models share a driver code path (SX1278 LoRa modules from
// different vendors, nRF24-compatible 2.4G modules, ESP-AT modules, etc).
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
	Aliases      []string
}

var moduleDB []ModuleSpec

func init() {
	moduleDB = buildModules()
}

func buildModules() []ModuleSpec {
	out := []ModuleSpec{}
	seen := map[string]bool{}
	add := func(vendor, vendorEN, dir, cat, catName, iface, chip, profile, freq, summary, aliasCSV string, names ...string) {
		for _, n := range names {
			if n == "" || seen[strings.ToLower(n)] {
				continue
			}
			seen[strings.ToLower(n)] = true
			var aliases []string
			for _, a := range strings.Split(aliasCSV, ",") {
				if a = strings.TrimSpace(a); a != "" {
					aliases = append(aliases, a)
				}
			}
			if chip != "" {
				aliases = append(aliases, chip)
			}
			out = append(out, ModuleSpec{
				Name: n, Slug: moduleSlug(n), Vendor: vendor, VendorEN: vendorEN,
				Category: cat, CategoryName: catName, Interface: iface, Chip: chip, Profile: profile,
				Frequency: freq, DriverDir: dir, Summary: summary, Aliases: aliases,
			})
		}
	}

	// ======================= 安信可 Ai-Thinker LoRa（SPI） =======================
	aiDir := `D:\Ai-Thinker-LoRa-Driver`
	loraSummary := "Semtech LoRa SPI 收发模块，寄存器级 SPI 配置参数、收发与中断回调"
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1278", "sx127x", "410-525MHz", loraSummary, "SX1278,LoRa 433", "Ra-01", "Ra-02")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1276", "sx127x", "803-930MHz", loraSummary, "SX1276,LoRa 868", "Ra-01H")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1268", "sx126x", "410-525MHz", "SX1268 LoRa SPI 模块，SPI 命令配置参数、收发与中断回调", "SX1268", "Ra-01S", "Ra-01S-P")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "LLCC68", "sx126x", "803-930MHz", "LLCC68 LoRa SPI 模块，SPI 命令配置参数、收发与中断回调", "LLCC68", "Ra-01SC", "Ra-01SC-P", "Ra-01SCH", "Ra-01SCH-P", "Ra-03SCH")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1262", "sx126x", "803-930MHz", "SX1262 LoRa SPI 模块，SPI 命令配置参数、收发与中断回调", "SX1262", "Ra-01SH", "Ra-01SH-P")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1278", "sx127x", "410-525MHz", loraSummary, "SX1278", "Ra-05", "Ra-05U")

	// ======================= 其他厂商 LoRa（SPI） =======================
	add("亿佰特", "EBYTE", `https://www.ebyte.com`, "lora", "LoRa", "SPI", "SX1278", "sx127x", "410-441MHz", "Ebyte E19 系列 SX1278 SPI 贴片 LoRa 模块", "SX1278,E19", "E19-433M20S2", "E19-433M30S", "E19-400M20S")
	add("亿佰特", "EBYTE", `https://www.ebyte.com`, "lora", "LoRa", "SPI", "SX1276", "sx127x", "868-915MHz", "Ebyte E19 系列 SX1276 SPI 贴片 LoRa 模块", "SX1276,E19", "E19-868M20S", "E19-868M30S", "E19-915M20S")
	add("HopeRF", "HopeRF", `https://www.hoperf.com`, "lora", "LoRa", "SPI", "SX1276", "sx127x", "433MHz", "HopeRF RFM96W SX1276 SPI LoRa 模块", "SX1276,RFM96", "RFM96W-433S2")
	add("HopeRF", "HopeRF", `https://www.hoperf.com`, "lora", "LoRa", "SPI", "SX1276", "sx127x", "868/915MHz", "HopeRF RFM95W SX1276 SPI LoRa 模块", "SX1276,RFM95", "RFM95W-868S2", "RFM95W-915S2")
	add("HopeRF", "HopeRF", `https://www.hoperf.com`, "lora", "LoRa", "SPI", "SX1278", "sx127x", "433MHz", "HopeRF RFM98W SX1278 SPI LoRa 模块", "SX1278,RFM98", "RFM98W-433S2")
	add("Dorji", "Dorji", `https://www.dorji.com`, "lora", "LoRa", "SPI", "SX1278", "sx127x", "433MHz", "Dorji DRF1278F SX1278 SPI LoRa 模块", "SX1278", "DRF1278F", "DRF1278F-433")
	add("Dorji", "Dorji", `https://www.dorji.com`, "lora", "LoRa", "SPI", "SX1276", "sx127x", "868MHz", "Dorji DRF1276G SX1276 SPI LoRa 模块", "SX1276", "DRF1276G", "DRF1276G-868")
	add("通用模组", "Generic", ``, "lora", "LoRa", "SPI", "SX1276/SX1278", "sx127x", "433/868/915MHz", "通用 SX1276/SX1278 SPI 裸模组，寄存器级控制", "SX1276,SX1278", "SX1276-Module", "SX1278-Module", "XL1278-SMT", "XL1276-SMT")

	// ======================= LoRaWAN AT 串口模组 =======================
	lorawanSummary := "LoRaWAN AT 模组，串口发送 AT 指令配置 OTAA/ABP 参数、入网、上下行与 URC 接收"
	add("安信可", "Ai-Thinker", `D:\Ai-Thinker-LoRa-Driver`, "lorawan", "LoRaWAN", "UART", "ASR6601", "lorawan_at", "410-525MHz / 803-930MHz", lorawanSummary, "ASR6601,LoRaWAN AT", "Ra-08", "Ra-08-P", "Ra-08H", "Ra-08H-P")
	add("安信可", "Ai-Thinker", `D:\Ai-Thinker-LoRa-Driver`, "lorawan", "LoRaWAN", "UART", "ASR6601", "lorawan_at", "470-510MHz", lorawanSummary, "ASR6601,LoRaWAN", "Ra-09", "Ra-09H")
	add("杭州利尔达", "Lierda", `https://www.lierda.com`, "lorawan", "LoRaWAN", "UART", "ASR6501", "lorawan_at", "470-510MHz", lorawanSummary, "ASR6501,LoRaWAN", "LSD4WN-2B51M90", "LSD4WN-2B61M90", "LSD4WN-2B71M90")
	add("门思科技", "Monester", `https://www.monester.com`, "lorawan", "LoRaWAN", "UART", "LoRaWAN", "lorawan_at", "470-510MHz", lorawanSummary, "LoRaWAN", "LM401-A", "LM401-C")

	// ======================= LoRa UART AT / 透传模组 =======================
	loraAtSummary := "串口 LoRa AT 模组，通过 UART AT 指令配置频率/SF/带宽/功率，支持定点和透传收发"
	add("亿佰特", "EBYTE", `https://www.ebyte.com`, "lora_uart", "LoRa AT", "UART", "SX1268/SX1262", "lora_at", "230/400/868/915MHz", loraAtSummary, "E22,LoRa AT",
		"E22-230T22S", "E22-230T30S", "E22-230T30D",
		"E22-400T22S", "E22-400T22D", "E22-400T30S", "E22-400T30D", "E22-400T33S",
		"E22-900T22S", "E22-900T22D", "E22-900T30S", "E22-900T30D")
	add("亿佰特", "EBYTE", `https://www.ebyte.com`, "lora_uart", "LoRa AT", "UART", "LLCC68", "lora_at", "433/868/915MHz", loraAtSummary, "E220,LoRa AT",
		"E220-400T22S", "E220-400T22D", "E220-400T30S", "E220-400T30D",
		"E220-900T22S", "E220-900T22D", "E220-868T22S", "E220-868T22D", "E220-230T22S")
	add("亿佰特", "EBYTE", `https://www.ebyte.com`, "lora_uart", "LoRa AT", "UART", "SX1278/SX1276", "lora_at", "433/868/915MHz", loraAtSummary, "E32,LoRa AT",
		"E32-433T20D", "E32-433T20S", "E32-433T30D", "E32-433T30S",
		"E32-868T20D", "E32-868T30D", "E32-915T20D", "E32-915T30D")
	add("捷迅科技", "DX-SMART", `https://www.dx-smart.com`, "lora_uart", "LoRa AT", "UART", "SX1278", "lora_at", "433/470MHz", loraAtSummary, "DX-LR", "DX-LR02", "DX-LR04", "DX-LR04-P")
	add("正点原子", "ALIENTEK", `https://www.alientek.com`, "lora_uart", "LoRa AT", "UART", "SX1278", "lora_at", "410-441MHz", loraAtSummary, "ATK-LORA", "ATK-LORA-01", "ATK-LORA-02")

	// ======================= 2.4GHz 专有协议（SPI） =======================
	nrfDir := `D:\Ai-Thinker-2.4G-Driver`
	g24Summary := "2.4GHz 专有协议收发模块（Nordic nRF24L01+ / SI24R1 / BK2425 / CI24R1 兼容），SPI 寄存器控制"
	add("安信可", "Ai-Thinker", nrfDir, "g24", "2.4G", "SPI", "SI24R1/BK2425", "nrf24", "2.4GHz ISM", g24Summary, "2.4G,nRF24",
		"NF-03", "NF-01-S", "NF-01-N", "NF-02-PA", "NF-02-SM", "NF-02-PE", "NF-04", "NF-04-MI", "NF-05", "NF-05-S", "BK2425", "CI24R1", "NRF24L01P", "SI24R1")
	add("Nordic", "Nordic", `https://www.nordicsemi.com`, "g24", "2.4G", "SPI", "nRF24L01+", "nrf24", "2.4GHz ISM", g24Summary, "nRF24L01+,2.4G", "NRF24L01+", "NRF24L01P+", "NRF2401", "NRF2401A")
	add("XL / 通用", "XL", ``, "g24", "2.4G", "SPI", "XL2400", "nrf24", "2.4GHz ISM", g24Summary, "XL2400,nRF24", "XL2400", "XL2400P", "XL2411", "XL2422")
	add("LT / 通用", "LT", ``, "g24", "2.4G", "SPI", "LT8920", "nrf24", "2.4GHz ISM", g24Summary, "LT8920,nRF24", "LT8920", "LT8920P")
	add("TI / AKM", "TI", `https://www.ti.com`, "g24", "2.4G", "SPI", "CC2500", "nrf24", "2.4GHz ISM", "2.4GHz SPI 收发模块（nRF24 兼容寄存器驱动）", "CC2500,A7105", "CC2500", "A7105")

	// ======================= WiFi AT 模组 =======================
	wifiSummary := "WiFi AT 串口模组，AT 检测/连接热点/TCP/UDP/MQTT/URC 接收"
	espDir := `https://docs.ai-thinker.com/esp8266`
	add("安信可", "Ai-Thinker", espDir, "wifi", "WiFi AT", "UART", "ESP8266EX", "wifi_at", "2.4GHz", wifiSummary, "ESP8266,ESP-AT,WiFi AT",
		"ESP-01", "ESP-01S", "ESP-01M", "ESP-01F", "ESP-01E", "ESP-07", "ESP-07S", "ESP-12E", "ESP-12F", "ESP-12S", "ESP-12N", "ESP-12H", "ESP-13", "ESP-14", "ESP8266MOD", "ESP-WROOM-02", "ESP-WROOM-02D", "ESP-WROOM-02U")
	add("乐鑫", "Espressif", `https://www.espressif.com`, "wifi", "WiFi AT", "UART", "ESP32", "wifi_at", "2.4GHz", "ESP-AT 固件 WiFi + BLE AT 模组，TCP/UDP/MQTT/HTTP/蓝牙", "ESP32,ESP-AT,WiFi AT",
		"ESP32-WROOM-32", "ESP32-WROOM-32D", "ESP32-WROOM-32E", "ESP32-WROOM-32UE", "ESP32-WROVER", "ESP32-WROVER-E", "ESP32-S2-WROOM", "ESP32-S3-WROOM-1", "ESP32-S3-WROOM-1U", "ESP32-C3-WROOM-02", "ESP32-C3-MINI-1", "ESP32-C6-WROOM-1", "ESP32-PICO-D4")

	// ======================= NB-IoT 模组 =======================
	nbSummary := "NB-IoT AT 串口模组，注网、CSQ 信号、TCP/UDP/MQTT、URC 接收"
	add("移远", "Quectel", `https://www.quectel.com`, "nbiot", "NB-IoT", "UART", "BC26", "modem_at", "B5/B8", nbSummary, "NB-IoT,Quectel", "BC26", "BC28", "BC260Y", "BC95-B5", "BC95-B8", "BC95-G", "BC35-G")
	add("中移物联", "China Mobile", `https://iot.10086.cn`, "nbiot", "NB-IoT", "UART", "M5311", "modem_at", "B3/B5/B8", nbSummary, "NB-IoT,OneMO", "M5311", "M5310-A", "M5313")
	add("芯讯通", "SIMCom", `https://www.simcom.com`, "nbiot", "NB-IoT", "UART", "SIM7020E", "modem_at", "B8", nbSummary, "NB-IoT,SIMCom", "SIM7020E", "SIM7020G", "SIM7000G", "SIM7080G")
	add("有方", "Neoway", `https://www.neoway.com`, "nbiot", "NB-IoT", "UART", "N21", "modem_at", "B5/B8", nbSummary, "NB-IoT,Neoway", "N21", "N27")

	// ======================= 4G Cat.1 模组 =======================
	cat1Summary := "4G Cat.1 AT 串口模组，SIM/注网/CSQ/TCP/UDP/MQTT/URC 接收"
	add("移远", "Quectel", `https://www.quectel.com`, "cat1", "4G Cat.1", "UART", "EC800M", "modem_at", "LTE Cat.1", cat1Summary, "4G Cat1,Quectel",
		"EC800M-CN", "EC800G-CN", "EC800E-CN", "EC800K-CN", "EC200U-CN", "EC200A-CN", "EC600S-CN", "EC600N-CN", "EC600M-CN")
	add("合宙", "LuatOS", `https://docs.openluat.com`, "cat1", "4G Cat.1", "UART", "Air780E", "modem_at", "LTE Cat.1", cat1Summary, "4G Cat1,Luat",
		"Air724UG", "Air724UG-NFM", "Air780E", "Air780EG", "Air780EP", "Air780EX", "Air795E")
	add("中移物联", "China Mobile", `https://iot.10086.cn`, "cat1", "4G Cat.1", "UART", "ML307R", "modem_at", "LTE Cat.1", cat1Summary, "4G Cat1,ML307", "ML307R-DC", "ML307R-DL", "ML307A-DSL", "ML307S-DC")
	add("芯讯通/移远", "SIMCom", `https://www.simcom.com`, "cat1", "4G Cat.1", "UART", "A7670C", "modem_at", "LTE Cat.1", cat1Summary, "4G Cat1,A7670,SIM7600",
		"A7670C-FASE", "A7670E-FASE", "A7680C", "SIM7600CE", "SIM7600G-H", "SIM7600E-H")

	// ======================= GSM / GPRS 模组 =======================
	gsmSummary := "GSM/GPRS AT 串口模组，短信/通话/TCP/UDP/HTTP/GPS 定位"
	add("芯讯通", "SIMCom", `https://www.simcom.com`, "gsm", "GSM/GPRS", "UART", "SIM800C", "modem_at", "2G GSM", gsmSummary, "GSM,GPRS,SIM800",
		"SIM800C", "SIM800L", "SIM800A", "SIM800F", "SIM900A", "SIM868", "SIM808")
	add("移远/合宙", "Quectel", `https://www.quectel.com`, "gsm", "GSM/GPRS", "UART", "MC20", "modem_at", "2G GSM", gsmSummary, "GSM,GPRS,GNSS",
		"MC20", "MC60", "A9", "A9G", "Air800", "Air202", "Air208")

	// ======================= 蓝牙串口模组 =======================
	bleSummary := "串口蓝牙 AT/透传模组，配置名称/波特率、主从连接、收发与接收中断"
	add("汇承", "HC", ``, "ble", "蓝牙串口", "UART", "HC-05", "ble_at", "2.4GHz BLE/SPP", bleSummary, "蓝牙,BLE,SPP", "HC-05", "HC-06", "HC-08", "HC-42", "HC-02", "BT04-A", "BT05", "DX-BT24", "DX-BT04", "BK8000L")
	add("JDY", "JDY", ``, "ble", "蓝牙串口", "UART", "JDY-31", "ble_at", "2.4GHz BLE", bleSummary, "蓝牙,BLE", "JDY-31", "JDY-32", "JDY-33", "JDY-08", "JDY-10")

	// ======================= GNSS / GPS 模组 =======================
	gnssSummary := "GNSS 定位模组，UART 输出 NMEA-0183，读取经纬度/UTC/卫星数"
	add("u-blox", "u-blox", `https://www.u-blox.com`, "gnss", "GNSS", "UART", "NEO-6M", "gnss", "1575.42MHz", gnssSummary, "GPS,GNSS,NMEA", "NEO-6M-0-001", "NEO-7M-0-000", "NEO-M8N-0-10", "NEO-M9N-00B", "ZED-F9P")
	add("中科微", "BDS", `http://www.icofchina.com`, "gnss", "GNSS", "UART", "ATGM336H", "gnss", "1575.42MHz", gnssSummary, "GPS,BDS,NMEA", "ATGM336H-5N", "ATGM332D-5N", "ATGM336H-6N")
	add("移远/通用", "Quectel", `https://www.quectel.com`, "gnss", "GNSS", "UART", "LC76G", "gnss", "1575.42MHz", gnssSummary, "GPS,GNSS,NMEA", "LC76G", "L76K", "L76X", "TAU1201", "BN-220", "BN-880")

	// ======================= RF433 / UWB（UART AT） =======================
	rf433Summary := "433MHz 串口 AT 透传模块"
	rfDir := `D:\Ai-Thinker-RF433-Driver`
	add("安信可", "Ai-Thinker", rfDir, "rf433", "RF433", "UART", "Ai-SG01", "rf433_at", "433MHz", rf433Summary, "433MHz,AT", "Ai-SG01", "Ai-SG01-P")
	uwbSummary := "UWB 高精度测距/定位模块（UART AT 指令）"
	uwbDir := `D:\Ai-Thinker-UWB-Driver`
	add("安信可", "Ai-Thinker", uwbDir, "uwb", "UWB", "UART", "BU03", "uwb_at", "3.5-6.5GHz", uwbSummary, "UWB,测距,AT", "BU01", "BU03", "BU04")

	return out
}
