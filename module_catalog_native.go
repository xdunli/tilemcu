//go:build !js

package main

import "strings"

func buildModules() []ModuleSpec {
	out := []ModuleSpec{}
	seen := map[string]bool{}
	seenSlug := map[string]bool{}
	add := func(vendor, vendorEN, dir, cat, catName, iface, chip, profile, freq, summary, aliasCSV string, names ...string) {
		for _, n := range names {
			if n == "" || seen[strings.ToLower(n)] {
				continue
			}
			seen[strings.ToLower(n)] = true
			seenSlug[strings.ToLower(moduleSlug(n))] = true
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
	aiDir := ""
	loraSummary := "Semtech LoRa SPI 收发模块，寄存器级 SPI 配置参数、收发与中断回调"
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1278", "sx127x", "410-525MHz", loraSummary, "SX1278,LoRa 433", "Ra-01", "Ra-02")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1276", "sx127x", "803-930MHz", loraSummary, "SX1276,LoRa 868", "Ra-01H")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1268", "sx126x", "410-525MHz", "SX1268 LoRa SPI 模块，SPI 命令配置参数、收发与中断回调", "SX1268", "Ra-01S", "Ra-01S-P")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "LLCC68", "sx126x", "410-525MHz", "LLCC68 LoRa SPI 模块（410-525MHz 低频段），SPI 命令配置参数、收发与中断回调", "LLCC68,LoRa 470", "Ra-01SC", "Ra-01SC-P")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "LLCC68", "sx126x", "803-930MHz", "LLCC68 LoRa SPI 模块（803-930MHz 高频段），SPI 命令配置参数、收发与中断回调", "LLCC68,LoRa 868", "Ra-01SCH", "Ra-01SCH-P", "Ra-03SCH")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1262", "sx126x", "803-930MHz", "SX1262 LoRa SPI 模块，SPI 命令配置参数、收发与中断回调", "SX1262", "Ra-01SH", "Ra-01SH-P")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "SX1281", "sx128x", "2400-2500MHz", "SX1281 2.4GHz LoRa/FLRC SPI 模组，支持 200/400/800/1600kHz 带宽，需 BUSY/DIO1/RST 控制。", "SX1281", "Ra-05", "Ra-05U")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "LR1121", "lr1121", "470-510MHz / 2400-2500MHz", "LR1121 双频 LoRa/FSK SPI 模组（Sub-GHz + 2.4GHz），Sub-G 最大 22dBm、2.4G 最大 13dBm，支持 LoRa/FSK/GFSK/LR-FHSS。", "LR1121,LR11xx,LoRa 2.4G,双频 LoRa", "Ra-11")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "LR1121", "lr1121", "860-930MHz / 2400-2500MHz", "LR1121 双频 LoRa/FSK SPI 模组（868MHz 高频段 + 2.4GHz），Sub-G 最大 22dBm、2.4G 最大 13dBm。", "LR1121,LR11xx,LoRa 2.4G,双频 LoRa", "Ra-11H")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "LR2021", "lr2021", "470-510MHz / 2400-2500MHz", "LR2021 双频多调制 SPI 模组（Sub-GHz + 2.4GHz），支持 LoRa/FLRC/LR-FHSS/FSK/GFSK/OOK/BPSK 等，Sub-G 最大 22dBm、2.4G 最大 12dBm。", "LR2021,LR20xx,LoRa 2.4G,双频 LoRa", "Ra-20")
	add("安信可", "Ai-Thinker", aiDir, "lora", "LoRa", "SPI", "LR2021", "lr2021", "860-930MHz / 2400-2500MHz", "LR2021 双频多调制 SPI 模组（868MHz 高频段 + 2.4GHz），支持 LoRa/FLRC/LR-FHSS/FSK 等，Sub-G 最大 22dBm、2.4G 最大 12dBm。", "LR2021,LR20xx,LoRa 2.4G,双频 LoRa", "Ra-20H")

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
	ra08Summary := "ASR6601CB LoRaWAN MCU 模组，官方 linkwan_ica_at 固件：AT+CJOINMODE/CDEVEUI/CAPPKEY/CJOIN/DTRX 上下行，AT+DRX? 取下行"
	ra08hSummary := "ASR6601CB LoRaWAN MCU 模组（803-930MHz），官方 linkwan_ica_at 固件：AT+CJOINMODE/CDEVEUI/CAPPKEY/CJOIN/DTRX 上下行，AT+DRX? 取下行"
	ra09Summary := "STM32WLE5CCU6 LoRaWAN MCU 模组，适配官方 LoRaWAN_AT_Slave 固件（AT+DEUI/APPEUI/APPKEY、AT+JOIN、AT+SEND=port:ack:hex、+EVT 下行 URC）；同仓库 UART_To_LoRa 工程为 AT+CTX 透传固件"
	ra09hSummary := "STM32WLE5CCU6 LoRaWAN MCU 模组（803-930MHz），适配官方 LoRaWAN_AT_Slave 固件（AT+DEUI/APPEUI/APPKEY、AT+JOIN、AT+SEND=port:ack:hex、+EVT 下行 URC）；同仓库 UART_To_LoRa 工程为 AT+CTX 透传固件"
	add("安信可", "Ai-Thinker", "", "lorawan", "LoRaWAN", "UART", "ASR6601CB", "lorawan_at", "410-525MHz", ra08Summary, "ASR6601CB,LoRaWAN AT", "Ra-08", "Ra-08-P")
	add("安信可", "Ai-Thinker", "", "lorawan", "LoRaWAN", "UART", "ASR6601CB", "lorawan_at", "803-930MHz", ra08hSummary, "ASR6601CB,LoRaWAN AT", "Ra-08H", "Ra-08H-P")
	add("安信可", "Ai-Thinker", "", "lorawan", "LoRaWAN", "UART", "STM32WLE5CCU6", "lorawan_at", "470-510MHz", ra09Summary, "STM32WLE5,LoRaWAN AT", "Ra-09")
	add("安信可", "Ai-Thinker", "", "lorawan", "LoRaWAN", "UART", "STM32WLE5CCU6", "lorawan_at", "803-930MHz", ra09hSummary, "STM32WLE5,LoRaWAN AT", "Ra-09H")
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
	nrfDir := ""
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

	// ======================= RF433（PAN3120 Sub-1G SPI） =======================
	rf433Summary := "RF433 Sub-1G 无线收发模块（PAN3120 SPI，490.3MHz 2FSK 50kbps，可变包长最大 64 字节 + CRC16；Ai-SG01-P 带可配置 GC1131 前端控制脚 CPS/CSD，芯片侧按官方固件采用 DCDC 0402 供电并限幅 -5dBm）"
	rfDir := ""
	add("安信可", "Ai-Thinker", rfDir, "rf433", "RF433", "SPI", "PAN3120", "pan3120", "470-510MHz", rf433Summary, "RF433,PAN3120,Sub-1G,SPI", "Ai-SG01", "Ai-SG01-P")
	uwbSummary := "UWB 高精度测距/定位模块（UART AT 指令）"
	uwbDir := ""
	add("安信可", "Ai-Thinker", uwbDir, "uwb", "UWB", "UART", "BU03", "uwb_at", "3.5-6.5GHz", uwbSummary, "UWB,测距,AT", "BU01", "BU03", "BU04")
	// ======================= 安信可官方文档精准补全（2026-12-26） =======================
	// updated 2026-12-26: d:/docs/docs/zh/nearlink/sle-bs21/index.md
	// Ai-BS21-32S（BS21，BLE5.4/SLE1.0，2.4GHz）官方提供 ComboAT 固件（2530 号，
	// 2530_bs21_ComboAT_V0.0.10_sle.fwpkg）与《bs21 模组combo通用指令 v4.18p_0.0.3》，
	// UART AT 协议复用现有 ble_at profile。
	add("安信可", "Ai-Thinker", "", "ble", "蓝牙串口", "UART", "BS21", "ble_at", "2.4GHz (BLE5.4/SLE1.0)",
		"BS21 BLE5.4/SLE1.0 星闪双模串口模组，官方 ComboAT 固件走 UART AT 指令，复用 ble_at 驱动", "BS21,Ai-BS21,SLE1.0,NearLink", "Ai-BS21-32S")

	// updated 2026-12-26: d:/docs/docs/zh/wifi/wb2/index.md
	// Ai-WB2 系列（BL602/BL616，Wi-Fi 802.11b/g/n + BLE5.0），官方 ComboAT/AT 固件
	// 沿用安信可 V4.18 AT 指令集（AT+WJAP/AT+CIPSTART 等），归类 wifi_at。
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "BL602", "wifi_at", "2.4GHz (802.11b/g/n + BLE5.0)",
		"BL602 Wi-Fi+BLE5.0 模组，官方 ComboAT/AT 常规固件，UART AT 配网与 TCP/UDP/MQTT", "BL602,Ai-WB2,WiFi AT",
		"Ai-WB2-01F", "Ai-WB2-01M", "Ai-WB2-01S", "Ai-WB2-05W", "Ai-WB2-07S", "Ai-WB2-12F", "Ai-WB2-M1", "Ai-WB2-M1-I")

	// updated 2026-12-26: d:/docs/docs/zh/wifi/wb3/index.md
	// Ai-WB3 系列（LN882H，Wi-Fi 802.11b/g/n + BLE5.1），官方 2106 号 AT 通用固件与
	// 2326 号 ComboAT 中间件固件，UART AT 复用 wifi_at。
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "LN882H", "wifi_at", "2.4GHz (802.11b/g/n + BLE5.1)",
		"LN882H Wi-Fi+BLE5.1 模组，通用 AT 指令与 ComboAT 中间件固件，UART AT 配网与联网", "LN882H,LN882,Ai-WB3,WiFi AT",
		"Ai-WB3-01C", "Ai-WB3-12F")

	// updated 2026-12-26: d:/docs/docs/zh/wifi/ai_m61/index.md
	// Ai-M61 系列（BL618，Wi-Fi 6 802.11b/g/n/ax + BLE5.3），2910 号 BL618_AT 常规固件，
	// 支持通用 AT 指令，UART AT 复用 wifi_at。
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "BL618", "wifi_at", "2.4GHz (802.11b/g/n/ax + BLE5.3)",
		"BL618 Wi-Fi 6 + BLE5.3 音视频模组，官方 BL618_AT 常规固件，UART AT 配网与联网", "BL618,Ai-M61,WiFi 6 AT",
		"Ai-M61-32S", "Ai-M61-32SU")

	// updated 2026-12-26: d:/docs/docs/zh/wifi/ai_m62/index.md
	// Ai-M62 系列（BL616，Wi-Fi 6 + BLE5.3），2915 号 BL616_AT 常规固件与 2329 号 ComboAT
	// 固件，UART AT 复用 wifi_at；Ai-M62-CBS 为 SDIO/USB 从设备固件，不纳入 AT。
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "BL616", "wifi_at", "2.4GHz (802.11b/g/n/ax + BLE5.3)",
		"BL616 Wi-Fi 6 + BLE5.3 模组，官方 BL616_AT 与 ComboAT 常规固件，UART AT 配网与联网", "BL616,Ai-M62,WiFi 6 AT",
		"Ai-M62-07S", "Ai-M62-12F", "Ai-M62-13", "Ai-M62-13U", "Ai-M62-32S", "Ai-M62-M2-I", "Ai-M62-M01L")

	// updated 2026-12-26: d:/docs/docs/zh/wifi/ai_m64/index.md
	// Ai-M64 系列（BL616CL，Wi-Fi 6 + BLE5.3），3603/3644 号 AT 中间件常规固件，UART AT 复用 wifi_at。
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "BL616CL", "wifi_at", "2.4GHz (802.11b/g/n/ax + BLE5.3)",
		"BL616CL Wi-Fi 6 + BLE5.3 低功耗模组，官方 AT 中间件常规固件，UART AT 配网与联网", "BL616CL,Ai-M64,WiFi 6 AT",
		"Ai-M64P-32S", "Ai-M64L-12F", "Ai-M64L-32S")

	// updated 2026-12-26: d:/docs/docs/zh/wifi/ai_m65/index.md
	// Ai-M65 系列（BL618DG，双频 Wi-Fi 6 + BT/BLE5.3 + 802.15.4），文档标注通用 AT 指令、
	// AT 中间件常规固件正在上传；当前仅登记已发布规格书的 Ai-M65P-32S，待固件发布后验证 AT 命令集。
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "BL618DG", "wifi_at", "2.4/5GHz (802.11a/b/g/n/ac/ax + BT/BLE5.3)",
		"BL618DG 双频 Wi-Fi 6 + BT/BLE5.3 模组，通用 AT 指令可快速上手，UART AT 配网与联网", "BL618DG,Ai-M65,WiFi 6 AT",
		"Ai-M65P-32S")

	// updated 2026-12-26: d:/docs/docs/zh/wifi/tg/index.md
	// TG-12F（TG7100C，2.4GHz Wi-Fi 802.11b/g/n + BLE5.0，直连天猫精灵），官方 AT 指令集
	// v1.4.0 与 1271 号 AT 透传常规固件，UART AT 复用 wifi_at。
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "TG7100C", "wifi_at", "2.4GHz (802.11b/g/n + BLE5.0)",
		"TG7100C 天猫精灵直连 Wi-Fi+BLE 模组，官方 tg7100c_at 指令集与 AT 透传固件", "TG7100C,TG-12F,天猫精灵,WiFi AT", "TG-12F")

	// updated 2026-12-26: d:/docs/docs/zh/wifi/rtl87xx/index.md, bw16/index.md, bw20/index.md, bw60/index.md
	// Realtek RTL8720DN(BW16)、RTL8711(BW20)、RTL8711FA(BW60) 双频 Wi-Fi + BLE，
	// 官方 Combo-AT / AT 中间件固件（BW16 3174 号、BW60 3739 号），UART AT 复用 wifi_at。
	// BW16 采用 Realtek RTL8720DN 双频 Wi-Fi+BLE5.0 SoC（BW16 官方规格书）。
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "RTL8720DN", "wifi_at", "2.4/5GHz (802.11a/b/g/n + BLE5.0)",
		"RTL8720DN 双频 Wi-Fi+BLE5.0 模组，官方 Combo-AT 中间件固件，UART AT 配网与联网", "RTL8720DN,BW16,WiFi AT", "BW16")
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "RTL8711", "wifi_at", "2.4/5GHz (802.11a/b/g/n + BLE5.0)",
		"RTL8711 双频 Wi-Fi+BLE5.0 模组，出厂 Combo-AT 中间件固件，UART AT 配网与联网", "RTL8711,BW20,WiFi AT", "BW20")
	add("安信可", "Ai-Thinker", "", "wifi", "WiFi AT", "UART", "RTL8711FA", "wifi_at", "2.4/5GHz (802.11a/b/g/n/ac/ax + BLE5.4)",
		"RTL8711FA 双频 Wi-Fi 6 + BLE5.4 模组，官方 AT 中间件常规固件（3739 号），UART AT 配网与联网", "RTL8711FA,BW60,WiFi 6 AT", "BW60-12F")

	// updated 2026-12-26: d:/docs/docs/zh/bt/blue_tooth/index.md
	// TB 系列（Telink TLSR8250/TLSR8258，BLE5.0 + SIG Mesh），官方 BLE AT 固件
	// 3426/3684 号与 Combo 通用 AT 指令 V4.18P_6.0.0，UART AT 复用 ble_at。
	add("安信可", "Ai-Thinker", "", "ble", "蓝牙串口", "UART", "TLSR8250", "ble_at", "2.4GHz (BLE5.0/SIG Mesh)",
		"TLSR8250 BLE5.0/SIG Mesh 模组，官方 BLE AT/ComboAT 固件，UART AT 配主从与收发", "TLSR8250,TLSR8258,TB,ble_at",
		"TB-02", "TB-03F", "TB-04", "TB-05")

	// updated 2026-12-26: d:/docs/docs/zh/bt/blue_tooth_pb/index.md
	// PB 系列（PHY6252/PHY6222，BLE5.4），官方 3436/3599 号 Combo-AT 固件与
	// Combo 通用 AT 指令 V4.18P_6.0.0，UART AT 复用 ble_at。
	add("安信可", "Ai-Thinker", "", "ble", "蓝牙串口", "UART", "PHY6252", "ble_at", "2.4GHz (BLE5.4)",
		"PHY6252 BLE5.4 模组，官方 Combo-AT 固件支持自定义 GATT UUID 透传，UART AT 复用 ble_at", "PHY6252,PB-03,ble_at",
		"PB-03", "PB-03F", "PB-03M")
	add("安信可", "Ai-Thinker", "", "ble", "蓝牙串口", "UART", "PHY6222", "ble_at", "2.4GHz (BLE5.4)",
		"PHY6222 BLE5.4 模组，官方 3599 号 Combo-AT 固件（V329），UART AT 复用 ble_at", "PHY6222,PB-04,ble_at", "PB-04")

	// updated 2026-12-26: d:/docs/docs/dist/Ra-12L/index.md, Ra-12HL/index.md, Ra-12HS/index.md
	// Ra-12L/Ra-12HL：TL3238E1 + SX1262，LoRaWAN Class A/C OTAA/ABP，官方 AT 常规固件
	// （3833 号 CN470 / 3834 号 EU868）与 LoRaWAN AT 命令说明 V1.1.1，归类 lorawan_at。
	// Ra-12HS：TL3238E1 + LLCC68，Amazon Sidewalk 协议而非 LoRaWAN，归入现有 AT profile
	// 会生成错误的 LoRaWAN 入网流程，列入“待实现新驱动”，暂不添加。
	add("安信可", "Ai-Thinker", "", "lorawan", "LoRaWAN", "UART", "TL3238E1+SX1262", "lorawan_at", "470-510MHz",
		"TL3238E1+SX1262 BLE6.1/LoRaWAN 双模模组，3833 号 CN470 AT 固件与 LoRaWAN AT 命令 V1.1.1",
		"TL3238E1,SX1262,Ra-12,CN470", "Ra-12L")
	add("安信可", "Ai-Thinker", "", "lorawan", "LoRaWAN", "UART", "TL3238E1+SX1262", "lorawan_at", "860-930MHz",
		"TL3238E1+SX1262 BLE6.1/LoRaWAN 双模模组，3834 号 EU868 AT 固件与 LoRaWAN AT 命令 V1.1.1",
		"TL3238E1,SX1262,Ra-12,EU868", "Ra-12HL")

	// ======================= 星闪 NearLink（已确认 UART ComboAT 固件的型号） =======================
	// updated 2026-12-26: d:/docs/docs/zh/nearlink/sle-bs21/index.md
	// Ai-BS21-32S 基于 BS21（BLE5.4/SLE1.0），官方 2530 号 ComboAT 固件与 bs21 模组 combo 通用指令 v4.18p_0.0.3；
	// 复用真实 ble_at（UART AT）profile，避免虚构未实现的 nearlink_at 驱动。
	// Ai-WS1-CBS/CBE 见汇报「阶段2 需实现新驱动」：官方文档仅提供 SDIO2.0/USB2.0 从设备 + Linux/Android
	// WS73 SDK，无 AT 固件/AT 指令集，不能强加 UART AT profile。
	// AiPi-SLE-Dongle 见汇报「待确认」：官方文档只有 USB HID 出厂固件与烧录串口，无 AT 指令集。

	// ======================= 毫米波雷达（UART 串口协议，复用现有 AT profile） =======================
	// updated 2026-12-26: d:/docs/docs/zh/radar/rd-6x/index.md
	// Rd-60/Rd-61 为 60GHz 毫米波雷达（58~64GHz，1T3R），官方明确「通过 UART Shell 指令实现离线参数配置」，
	// 2978/2973/2967 号常规固件；按 UART 串口命令复用 uwb_at（测距/AT）profile。
	add("安信可", "Ai-Thinker", "", "uwb", "UWB", "UART", "60GHz Radar SoC", "uwb_at", "58-64GHz",
		"Rd-60/Rd-61 60GHz 毫米波雷达模组，UART Shell 指令配置与 FFT/点云输出，1T3R，最远 8m",
		"Rd-60,Rd-61,60GHz,毫米波雷达", "Rd-60", "Rd-61")

	// updated 2026-12-26: d:/docs/docs/zh/radar/rd-03/Rd-03_V2/index.md, Rd-03D_V2/index.md, Rd-03E/index.md, Rd-03H/index.md
	// Rd-03 系列（S1KM0000 / S3KM111L / ICL1122，24GHz K 波段 FMCW），官方配套「串口协议」/「串口智能调参」
	// 与可视化配置工具；按 UART 串口协议复用 uwb_at profile。
	add("安信可", "Ai-Thinker", "", "uwb", "UWB", "UART", "S1KM0000", "uwb_at", "24GHz K-band (FMCW)",
		"S1KM0000 24GHz FMCW 人体存在/微动雷达模组，UART 串口协议配置感应距离与灵敏度",
		"S1KM0000,Rd-03,24GHz,人体存在雷达", "Rd-03_V2", "Rd-03H")
	add("安信可", "Ai-Thinker", "", "uwb", "UWB", "UART", "S3KM111L", "uwb_at", "24GHz K-band (FMCW)",
		"S3KM111L 24GHz FMCW 雷达模组，支持人体测距与手势识别，UART 串口协议上报目标距离与手势状态",
		"S3KM111L,Rd-03E,24GHz,测距雷达", "Rd-03E")
	add("安信可", "Ai-Thinker", "", "uwb", "UWB", "UART", "ICL1122", "uwb_at", "24GHz K-band (FMCW)",
		"ICL1122 24GHz FMCW 多目标轨迹雷达模组，1T2R，UART 串口调参并上报测速/测距数据",
		"ICL1122,Rd-03D_V2,24GHz,轨迹雷达", "Rd-03D_V2")

	// updated 2026-12-26: d:/docs/docs/zh/radar/rd-100/index.md, Rd-101A/index.md, Rd-103A/index.md
	// Rd-101A/Rd-103A 基于矽典微 ICL111A，24GHz K 波段人体存在/微动感应，官方提供 Rd-101A/Rd-103A 串口通讯协议，
	// 按 UART 串口协议复用 uwb_at profile。
	add("安信可", "Ai-Thinker", "", "uwb", "UWB", "UART", "ICL111A", "uwb_at", "24GHz K-band",
		"ICL111A 24GHz 人体存在/微动雷达模组，UART 串口通讯协议配置感应距离/灵敏度与无人延时",
		"ICL111A,Rd-101A,Rd-103A,24GHz", "Rd-101A", "Rd-103A")

	// updated 2026-12-26: d:/docs/docs/zh/radar/rd-01/index.md, rd-04/index.md
	// Rd-01（S3KM111L + Wi-Fi&BLE，2088 号通用透传 / 2407 号 BLE 透传固件，串口通讯协议）按 ble_at 复用；
	// Rd-04（XBR818，10.525GHz X 波段）官方文档未给出 UART AT 指令集，列入「待确认」，暂不添加。
	add("安信可", "Ai-Thinker", "", "ble", "蓝牙串口", "UART", "S3KM111L", "ble_at", "10.525GHz / 2.4GHz (Wi-Fi+BLE+雷达)",
		"S3KM111L 24GHz 人体存在雷达 + Wi-Fi/BLE 透传模组，官方通用透传/BLE 透传固件与串口通讯协议",
		"S3KM111L,Rd-01,存在检测雷达", "Rd-01")

	// updated 2026-12-26: d:/docs/docs/zh/rf433/si4432/index.md
	// SI4432 为 Silicon Labs SI4432 SPI 裸芯片（410-525MHz / 240~960MHz，FSK/GFSK/OOK，1.2~128kbps），
	// 与现有 PAN3120 寄存器驱动不兼容；BS01（Si4463）同样无驱动，二者列入「阶段2 需实现新驱动」，暂不添加。

	// 阶段1：2596 缺口清单模组全量落地（与 gap_catalog_completeness_test.go 对应）
	for _, m := range gapCatalogModules {
		if seen[strings.ToLower(m.Name)] {
			continue
		}
		seen[strings.ToLower(m.Name)] = true
		out = append(out, m)
	}
	// 10,000 缺口目录：追加 1000 条模组（去重 seen，保持原有顺序）
	for _, m := range gapPartsModules {
		key := strings.ToLower(m.Name)
		slug := strings.ToLower(m.Slug)
		if seen[key] || seenSlug[slug] {
			continue
		}
		seen[key] = true
		seenSlug[slug] = true
		out = append(out, m)
	}
	// 第二批 10,000 真实器件：追加 500 条硬件模组（电源/显示/工业执行，Profile=none）
	out = appendGapBatch2Modules(out)
	return out
}
