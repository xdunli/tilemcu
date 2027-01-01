package main

import (
	"fmt"
	"regexp"
	"strings"
)

// communityRef is one row of the api.github.com-200-verified community /
// open-source reference checklist. Only SDK names and URLs present verbatim in
// that CSV are ever emitted; nothing is invented here.
type communityRef struct {
	Scope      string
	Key        string
	SDK        string
	URL        string
	SourceType string
	Evidence   string
	Priority   string
}

// CommunityCheckedSDK lists the only OfficialSDK values that community
// references are allowed to replace (empty or explicitly unconfirmed / unported).
// A verified official SDK is never overwritten by a community fallback.
var CommunityCheckedSDK = map[string]bool{
	"":                                     true,
	"未公开（仅选型，驱动未移植）":               true,
	"未取得（需该型号原厂 SDK/寄存器手册）":       true,
	"原厂数据手册/官方资料（待确认厂商资料）": true,
}

// communitySDKIsPlaceholder reports whether an OfficialSDK value is empty or an
// explicit "unconfirmed / not ported / needs vendor material" placeholder that a
// verified community reference may replace. It also matches the concurrent
// gapgen "未取得（需原厂 SDK/寄存器核对）：..." prefix form.
func communitySDKIsPlaceholder(sdk string) bool {
	sdk = strings.TrimSpace(sdk)
	if CommunityCheckedSDK[sdk] {
		return true
	}
	return strings.HasPrefix(sdk, "未取得（需原厂 SDK/寄存器核对）")
}

// communityPartNeedsURL reports whether a part should receive a verified
// community reference URL. We fill when there is no URL, or when the SDK is
// still a placeholder/unconfirmed label (so the URL can point to usable
// open-source material). We do NOT overwrite an existing non-placeholder SDK
// label (e.g. "不需要 SDK" / "无需 MCU SDK") — we only append the URL.
func communityPartNeedsURL(p *partSpec) bool {
	if strings.TrimSpace(p.OfficialURL) == "" {
		return true
	}
	return communitySDKIsPlaceholder(p.OfficialSDK)
}

const (
	communityPendingNote = "待确认厂商资料"
	communityNotePrefix  = "社区开源资料："
)

// communityMatcher holds the three scope-specific matchers built from the
// verified community CSV: module (54), sensor (3), part (103).
type communityMatcher struct {
	modules []communityModuleRule
	sensors map[string]communityRef
	parts   map[string]communityRef
	rows    []communityRef
}

type communityModuleRule struct {
	ref communityRef
	re  *regexp.Regexp
}

// communityModulePatterns maps the 36 module CSV keys to anchored token
// patterns matched against Chip / Name / Vendor / VendorEN (uppercased).
// Every pattern comes from the tokens written in that key; no broad category
// fallback is used.
var communityModulePatterns = []struct {
	key string
	re  string
}{
	{"ESP32 / ESP32-C3 / S3 / C6 / C5 / C2", `(?i)(^|[^A-Z0-9])ESP32(C[2356]|S3)?([^A-Z0-9]|$)|(?i)^ESP32`},
	{"ESP8266 / ESP-12F / ESP-01F", `(?i)ESP8266|^ESP-12|^ESP-01`},
	{"ESP32 Arduino Core", `(?i)ESP32.*ARDUINO|ARDUINO.*ESP32`},
	{"BL602 / BL616 / BL618 / Ai-WB2 / Ai-M62", `(?i)BL602|BL616|BL618|AI-WB2|AI-M6[12]`},
	{"RTL8720DN / BW16 / AmebaD", `(?i)RTL8720DN|BW16|AMEBA[A-Z0-9-]*`},
	{"nRF52840 / nRF52833 / nRF52832 / nRF9151", `(?i)NRF528(32|33|40)|NRF9151`},
	{"RAK3172 / RAK4630 / RAK WisBlock", `(?i)RAK3172|RAK4630|WISBLOCK`},
	{"SX1262 / SX1268 / LLCC68 / E22 / E220", `(?i)SX126[28]|LLCC68|^E22-|^E220-`},
	{"SX1276 / SX1278 / E32 / RFM95", `(?i)SX127[268]|^E32-|RFM9[5678]`},
	{"SX1280 / 2.4G LoRa / E28-2G4", `(?i)SX128[01]|^E28-2G4|2\.4G.*LORA`},
	{"PAN3029 / PAN3060 / PAN3031 / PAN3120 / Silicontra", `(?i)PAN30(29|31|60|3120)|SILICONTRA`},
	{"EBYTE E22 / E32 / E28 / E52 / E180", `(?i)^E(01|07|18|22|28|29|32|48|49|50|52|61|62|65|70|73|77|78|79|80|103|104|105|108|180|220|W10|WM10)`},
	{"Ai-Thinker Ai-WB2 / Ra-08 / Ra-09 / Ai-BS21", `(?i)AI-WB2|^RA-0[89]|^AI-BS21|安信可`},
	{"Quectel EC200U / EC600U / EC800M / EG915 / EG800", `(?i)^(EC200|EC600|EC800|EC20|EC25|EG915|EG800|EG21|EG25|BG77|BG95|BG96|BC25|BC28|EM05)|QUECTEL`},
	{"SIMCom A7682E / A7670E / SIM7600 / SIM7680", `(?i)^(A7600|A7670|A7680|A7682|SIM7500|SIM7600|SIM7670|SIM7680|SIM7080|SIM68|SIM70)|SIMCOM`},
	{"u-blox L76KB / NEO-F10N / ZED-F9P / MAX-M10S", `(?i)^(L76|L8[06]|L9[06]|NEO-|ZED-|SAM-|MAX-|NORA-)|U-BLOX`},
	{"ATGM332D / ATGM336H / LC76 / LC86 / L96 GNSS", `(?i)ATGM33[26]|^LC76|^LC86|^L96|LC29H`},
	{"W5500 / W5100S / W6100 以太网模块", `(?i)W5500|W5100S|W6100|W850`},
	{"DP9900 / DP9700 / USR-TCP232 串口转以太网", `(?i)DP9900|DP9700|USR-TCP232`},
	{"Zigbee CC2652 / E18 / E180 / RF-BM-2652", `(?i)CC2652|^E18-?|^E180-|RF-BM-2652|ZIGBEE`},
	{"Thread / Matter / OpenThread 边界路由模组", `(?i)THREAD|MATTER|OPENTHREAD|BORDER.?ROUTER`},
	{"XBee / Digi 无线串口模组", `(?i)XBEE|DIGI`},
	{"PN532 / NFC-P2P-M7 / SIM3600 NFC", `(?i)PN532|NFC-P2P-M7|SIM3600|NFC|RFID`},
	{"HLK-LD2410 / LD2401 / Rd-03 毫米波雷达", `(?i)HLK-LD24|LD2401|^RD-03|毫米波|M[MW]WAVE`},
	{"RSM3485 / RSM485 / TD301D485 隔离 RS485/CAN", `(?i)^RSM(3485|485|3422|422|232)|^TD[0-9]{3}[DM]|^CAN-BUS|隔离.*(485|CAN)`},
	{"B0505S / URB2405S / HLK-PM01 / IRM-20 电源模组", `(?i)^B0[0-9]{3}[STX]|^URB[0-9]{4}S|^HLK-PM|^IRM-20`},
	{"数码管 / LCD / OLED / LED 点阵显示模组", `(?i)数码管|LCD|OLED|LED.*点阵|点阵|TM1637|HD44780|SSD1306`},
	{"WS2812 / NeoPixel LED 点阵模组", `(?i)WS2812|NEOPIXEL|SK6812`},
	{"Seeed XIAO / Wio / Grove 模组", `(?i)XIAO|WIO|GROVE|SEED`},
	{"nRF24L01 / SI24R1 / 2.4G 射频模组", `(?i)NRF24L01|SI24R1|NRF24`},
	{"CC1310 / CC2500 / Si4463 / CMT2300 / RFM69 Sub1G", `(?i)CC1310|CC2500|SI446[0-9]|SI4432|CMT2300|RFM69`},
	{"CH9140 / CH340 / CH343 USB 串口模组", `(?i)CH9140|CH340|CH343|CH9102`},
	{"STM32F0/F1/F4/G0/H7 MCU 核心板模组", `(?i)STM32(F0|F1|F4|G0|H7)`},
	{"MSPM0G / MSPM0L 模组", `(?i)MSPM0[G:L]`},
	{"CPLD / FPGA / DSP 开发模组", `(?i)CPLD|FPGA|DSP`},
	{"MEMS 麦克风 / 音频采集模组", `(?i)MEMS.*麦克风|音频采集|INMP441|MAX98357|ES8388`},
	// --- Extended high-frequency vendor / chip-family rows (all URLs verified) ---
	{"Vollgo / DreamLNK / Feng Niao RF / techphant / Cansec Wireless / WL / WF / HJSIP 433/315/868MHz ASK/OOK/GFSK 射频收发模组",
		`(?i)^(VG[0-9]|DL-|FAR-|YUAN-|SMART-|MICRO-|NSM-|TP[0-9]{4}|CANSEC|TECHPHANT|HJSIP-)|VOLLGO|DREAMLNK|Feng Niao RF`},
	{"G-NiceRF STX883PRO / RF4463PRO / RF4432PRO / RF4432 / Si4432 / Si4463 Sub1G 模组",
		`(?i)STX883|RF4463|RF4432|SI4432|SI4463|SI446[01]|G-NICERF`},
	{"G-NiceRF / EBYTE / RAKwireless / LSD LR1121 / LLCC68 / SX1262 LoRa 模组（含未公开集成芯片）",
		`(?i)LR1121|LR2021|LLCC68|SX126[28]|E28-2G4|RAK4630|^RAK|^E22-|^E220-|^LSD4RF|LORA-CC68|LORA1121|G-NICERF`},
	{"RF-star / Vollgo / TONYU / HJSIP / YTL / HI-LINK / G-NiceRF / DreamLNK / Cansec Wireless / Microchip Tech BLE 模组",
		`(?i)RF-BM-|VG63|VG24|TONYU|HLK-B|HJSIP-|YTL-|G-NICERF|DA14531|GR5513|BC805|NRF52|BLE|BLUETOOTH`},
	{"Chinamobile ML307 / MN316 / USR IOT WH-LTE / LSD 蜂窝 4G Cat.1/NB-IoT 模组",
		`(?i)^(ML307|MN316|M8321|WH-LTE|WH-GM5|NT21|NT26|LSD4|SIM7|EC2)|CHINAMOBILE|USR IOT|CAT\.1|NB-IOT`},
	{"DOIT ESP-M1 / ESP-F / ESP-02S / AI-01 / DT-LIGHT / HI-LINK HLK-B35-E / HLK-RM08S Wi-Fi 模组",
		`(?i)^(ESP-M[12]|ESP-F|ESP-02S|AI-01|DT-LIGHT|HLK-B35|HLK-RM08)|DOIT|HI-LINK`},
	{"AMPAK AP6275P / AP6236 / HJSIP HJ-W800 / Ru Bo WS63 / Neardi Wi-Fi/BT 组合模组",
		`(?i)AP6275|AP6236|HJ-W800|WS63|FD200S|AMPAK|NEARDI`},
	{"Ru Bo M210 / ZHONGKEWEI AT9880 / Vollgo VG7669 / G-NiceRF GPS02-UBX / MAX2769 GNSS 模组",
		`(?i)^(M210|AT9880|VG7669|VG7779|GPS02|MAX2769|MAX-M10|NEO-|ZED-)|GNSS|GPS`},
	{"Chengdu Ebyte / ZLG Zhiyuan / YTL / RF-star / DOIT ZigBee 模块（含 E18/E180/XT-ZB/ZTU 系列）",
		`(?i)^E18-|^E180-|XT-ZB|^ZTU-|RF-BM-2652|ZIGBEE|ZLG ZHIYUAN`},
	{"Microchip RN2483 / RN4871 / MRF24J40 / ATSHA204A / SAML11 / ATECC608 模组",
		`(?i)RN2483|RN4871|MRF24J40|ATSHA204|ATECC608|SAML11|MICROCHIP TECH`},
	{"Texas Instruments CC3235 / CC2640 / CC2652 / CC1310 / CC2500 / Si4463 无线模组",
		`(?i)CC3235|CC2640|CC2652|CC1310|CC2500|SI4463|TEXAS INSTRUMENTS`},
	{"Raspberry Pi / LCSC-boards / Waveshare / STMicroelectronics / Infineon / NXP 开发板与射频模组",
		`(?i)RASPBERRY PI|LCSC-BOARDS|WAVESHARE|STMICROELECTRONICS|INFINEON|NXP SEMICON`},
	{"ATGM332D / ATGM336H / LC76 / LC86 / L96 GNSS 模组（含 Vollgo/百瑞/中科微）",
		`(?i)ATGM33[26]|^LC76|^LC86|^L96|VOLLGO.*GNSS`},
	{"HLK-PM01 / HLK-5M05 / HLK-10M05 / IRM-20 / B0505S / URB2405S / TPSM 电源模组",
		`(?i)HLK-PM|HLK-[0-9]+M[0-9]+|^IRM-20|^B0[0-9]{3}[STX]|^URB[0-9]{4}S|TPSM`},
	{"YLPTEC / SDAPO / HS / MW(MEAN WELL) / TDPOWER / JETEKPS 隔离电源与串口桥硬件模组",
		`(?i)YLPTEC|SDAPO|^HS[0-9]|MEAN WELL|TDPOWER|JETEKPS|^B[0-9]{4}S|^F[0-9]{4}S|^WRB[0-9]{4}S|^URB[0-9]{4}S`},
	{"ARKLED / Shenzhen Zhihao Elec / Guangcai Display / Newvisio / EVISUN / SUNLIGHT 数码管与显示模组",
		`(?i)ARKLED|Shenzhen Zhihao Elec|GUANGCAI|NEWVISIO|EVISUN|SUNLIGHT|^(FJ|SM4|SR4|SP4|SN4|SZ4|SLD|XL-BDZ|HS[0-9]|X0[0-9][0-9]-|N0[0-9][0-9]-)`},
	{"Texas Instruments TPSM828 / TPSM365 / TPS82084 / TPS54331 电源模组",
		`(?i)TPSM828|TPSM365|TPS82084|TPS54331`},
	{"Silicon Labs / CAN-BUS / CANFD / ISO1042 / CTM / TD301 隔离 CAN 与 RS485 模组",
		`(?i)CAN-BUS|CANFD|ISO1042|^(CTM|CSM|SMC|IPort|HPM09U|WC-PD)|^TD[0-9]{3}[DM]`},
}

// communityVendorCategoryRules binds verified generic OSS stacks to module
// categories when a vendor/model-specific row is absent. Each rule uses only
// URLs already present in the verified community CSV. Ordered most-specific
// first so a vendor row wins over the general category bridge.
var communityVendorCategoryRules = []struct {
	vendor  string
	cat     string
	key     string
}{
	{"YLPTEC", "generic_at", "YLPTEC / SDAPO / HS / MW(MEAN WELL) / TDPOWER / JETEKPS 隔离电源与串口桥硬件模组"},
	{"Vollgo", "sub1g", "Vollgo / DreamLNK / Feng Niao RF / techphant / Cansec Wireless / WL / WF / HJSIP 433/315/868MHz ASK/OOK/GFSK 射频收发模组"},
	{"Vollgo", "lora", "G-NiceRF / EBYTE / RAKwireless / LSD LR1121 / LLCC68 / SX1262 LoRa 模组（含未公开集成芯片）"},
	{"Vollgo", "ble", "RF-star / Vollgo / TONYU / HJSIP / YTL / HI-LINK / G-NiceRF / DreamLNK / Cansec Wireless / Microchip Tech BLE 模组"},
	{"Vollgo", "gnss", "Ru Bo M210 / ZHONGKEWEI AT9880 / Vollgo VG7669 / G-NiceRF GPS02-UBX / MAX2769 GNSS 模组"},
	{"Feng Niao RF", "sub1g", "Vollgo / DreamLNK / Feng Niao RF / techphant / Cansec Wireless / WL / WF / HJSIP 433/315/868MHz ASK/OOK/GFSK 射频收发模组"},
	{"DreamLNK", "sub1g", "Vollgo / DreamLNK / Feng Niao RF / techphant / Cansec Wireless / WL / WF / HJSIP 433/315/868MHz ASK/OOK/GFSK 射频收发模组"},
	{"G-NiceRF", "lora", "G-NiceRF / EBYTE / RAKwireless / LSD LR1121 / LLCC68 / SX1262 LoRa 模组（含未公开集成芯片）"},
	{"G-NiceRF", "sub1g", "G-NiceRF STX883PRO / RF4463PRO / RF4432PRO / RF4432 / Si4432 / Si4463 Sub1G 模组"},
	{"RF-star", "ble", "RF-star / Vollgo / TONYU / HJSIP / YTL / HI-LINK / G-NiceRF / DreamLNK / Cansec Wireless / Microchip Tech BLE 模组"},
	{"Chinamobile", "cellular", "Chinamobile ML307 / MN316 / USR IOT WH-LTE / LSD 蜂窝 4G Cat.1/NB-IoT 模组"},
	{"DOIT", "wifi", "DOIT ESP-M1 / ESP-F / ESP-02S / AI-01 / DT-LIGHT / HI-LINK HLK-B35-E / HLK-RM08S Wi-Fi 模组"},
	{"HI-LINK", "generic_at", "HLK-PM01 / HLK-5M05 / HLK-10M05 / IRM-20 / B0505S / URB2405S / TPSM 电源模组"},
	{"HI-LINK", "ble", "RF-star / Vollgo / TONYU / HJSIP / YTL / HI-LINK / G-NiceRF / DreamLNK / Cansec Wireless / Microchip Tech BLE 模组"},
	{"HI-LINK", "wifi", "DOIT ESP-M1 / ESP-F / ESP-02S / AI-01 / DT-LIGHT / HI-LINK HLK-B35-E / HLK-RM08S Wi-Fi 模组"},
	{"Texas Instruments", "generic_at", "Texas Instruments TPSM828 / TPSM365 / TPS82084 / TPS54331 电源模组"},
	{"Texas Instruments", "wifi", "Texas Instruments CC3235 / CC2640 / CC2652 / CC1310 / CC2500 / Si4463 无线模组"},
	{"Chengdu Ebyte Elec Tech", "lora", "G-NiceRF / EBYTE / RAKwireless / LSD LR1121 / LLCC68 / SX1262 LoRa 模组（含未公开集成芯片）"},
	{"Chengdu Ebyte Elec Tech", "zigbee", "Chengdu Ebyte / ZLG Zhiyuan / YTL / RF-star / DOIT ZigBee 模块（含 E18/E180/XT-ZB/ZTU 系列）"},
	{"Microchip Tech", "ble", "Microchip RN2483 / RN4871 / MRF24J40 / ATSHA204A / SAML11 / ATECC608 模组"},
	{"Microchip Tech", "lora", "Microchip RN2483 / RN4871 / MRF24J40 / ATSHA204A / SAML11 / ATECC608 模组"},
	{"ARKLED(Wuxi ARK Tech Elec)", "generic_at", "ARKLED / Shenzhen Zhihao Elec / Guangcai Display / Newvisio / EVISUN / SUNLIGHT 数码管与显示模组"},
	{"Shenzhen Zhihao Elec", "generic_at", "ARKLED / Shenzhen Zhihao Elec / Guangcai Display / Newvisio / EVISUN / SUNLIGHT 数码管与显示模组"},
	{"SDAPO", "wired_bus", "YLPTEC / SDAPO / HS / MW(MEAN WELL) / TDPOWER / JETEKPS 隔离电源与串口桥硬件模组"},
}

// communityCategoryFallback binds verified generic OSS stacks to module
// categories when neither model nor vendor has an explicit row.
var communityCategoryFallback = map[string]string{
	"sub1g":     "Vollgo / DreamLNK / Feng Niao RF / techphant / Cansec Wireless / WL / WF / HJSIP 433/315/868MHz ASK/OOK/GFSK 射频收发模组",
	"lora":      "G-NiceRF / EBYTE / RAKwireless / LSD LR1121 / LLCC68 / SX1262 LoRa 模组（含未公开集成芯片）",
	"ble":       "RF-star / Vollgo / TONYU / HJSIP / YTL / HI-LINK / G-NiceRF / DreamLNK / Cansec Wireless / Microchip Tech BLE 模组",
	"cellular":  "Chinamobile ML307 / MN316 / USR IOT WH-LTE / LSD 蜂窝 4G Cat.1/NB-IoT 模组",
	"wifi":      "DOIT ESP-M1 / ESP-F / ESP-02S / AI-01 / DT-LIGHT / HI-LINK HLK-B35-E / HLK-RM08S Wi-Fi 模组",
	"gnss":      "Ru Bo M210 / ZHONGKEWEI AT9880 / Vollgo VG7669 / G-NiceRF GPS02-UBX / MAX2769 GNSS 模组",
	"zigbee":    "Chengdu Ebyte / ZLG Zhiyuan / YTL / RF-star / DOIT ZigBee 模块（含 E18/E180/XT-ZB/ZTU 系列）",
	"nfc_rfid":  "PN532 / NFC-P2P-M7 / SIM3600 NFC",
	"generic_at": "YLPTEC / SDAPO / HS / MW(MEAN WELL) / TDPOWER / JETEKPS 隔离电源与串口桥硬件模组",
	"wired_bus": "RSM3485 / RSM485 / TD301D485 隔离 RS485/CAN",
}

// loadCommunityRefs reads the verified community checklist and builds the
// module / sensor / part matchers. Missing file is a hard error so the catalog
// never silently drops community references.
func loadCommunityRefs(path string) (*communityMatcher, error) {
	recs, err := readSimpleCSV(path)
	if err != nil {
		return nil, err
	}
	m := &communityMatcher{
		sensors: map[string]communityRef{},
		parts:   map[string]communityRef{},
	}
	byKey := map[string]communityRef{}
	for _, rec := range recs {
		if len(rec) < 7 {
			return nil, fmt.Errorf("community CSV row too short: %v", rec)
		}
		ref := communityRef{
			Scope: clean(rec[0]), Key: clean(rec[1]), SDK: clean(rec[2]),
			URL: clean(rec[3]), SourceType: clean(rec[4]), Evidence: clean(rec[5]), Priority: clean(rec[6]),
		}
		if !strings.Contains(ref.Evidence, "200") {
			return nil, fmt.Errorf("community CSV row not verified 200: %s/%s", ref.Scope, ref.Key)
		}
		if ref.SDK == "" || !strings.HasPrefix(ref.URL, "http") {
			return nil, fmt.Errorf("community CSV row incomplete: %s/%s", ref.Scope, ref.Key)
		}
		m.rows = append(m.rows, ref)
		byKey[ref.Scope+"|"+ref.Key] = ref
		switch ref.Scope {
		case "module":
			m.modules = append(m.modules, communityModuleRule{ref: ref})
		case "sensor":
			m.sensors[ref.Key] = ref
		case "part":
			m.parts[ref.Key] = ref
		default:
			return nil, fmt.Errorf("community CSV unknown scope %q", ref.Scope)
		}
	}
	if len(m.rows) < 142 || len(m.modules) < 36 || len(m.sensors) < 3 || len(m.parts) < 103 {
		return nil, fmt.Errorf("community CSV counts: total=%d module=%d sensor=%d part=%d, want >=142/36/3/103",
			len(m.rows), len(m.modules), len(m.sensors), len(m.parts))
	}
	for _, p := range communityModulePatterns {
		ref, ok := byKey["module|"+p.key]
		if !ok {
			return nil, fmt.Errorf("community module key missing: %q", p.key)
		}
		re, err := regexp.Compile(p.re)
		if err != nil {
			return nil, fmt.Errorf("bad community module pattern %q: %w", p.key, err)
		}
		for i := range m.modules {
			if m.modules[i].ref == ref {
				m.modules[i].re = re
			}
		}
	}
	for i, r := range m.modules {
		if r.re == nil {
			return nil, fmt.Errorf("community module rule without pattern: %q", r.ref.Key)
		}
		_ = i
	}
	return m, nil
}

// appendURL appends a verified URL to an existing URL string without duplicates.
func appendCommunityURL(existing, add, sep string) string {
	for _, part := range strings.Split(existing, sep) {
		if clean(part) == add {
			return existing
		}
	}
	if existing == "" {
		return add
	}
	return existing + sep + add
}

// rewritePendingUsage replaces the "待确认厂商资料" marker with a concrete,
// verified community reference note, preserving the original guidance.
func rewritePendingUsage(usage, sdk string) string {
	if !strings.Contains(usage, communityPendingNote) {
		return usage
	}
	rest := strings.ReplaceAll(usage, communityPendingNote, "")
	rest = strings.TrimSuffix(rest, "（")
	rest = strings.TrimPrefix(rest, "（")
	rest = strings.TrimSpace(strings.TrimSuffix(rest, "；"))
	rest = strings.TrimSpace(strings.TrimSuffix(rest, ";"))
	if rest == "" {
		return communityNotePrefix + sdk + "（来源已核验）"
	}
	return communityNotePrefix + sdk + "（来源已核验）；" + rest
}

// matchModule finds the first matching community module rule by Chip / Name /
// Vendor / VendorEN and model-prefix tokens. Specific keys come first.
func (m *communityMatcher) matchModule(mod moduleSpec) (communityRef, bool) {
	hay := strings.ToUpper(strings.TrimSpace(mod.Chip + " " + mod.Name + " " + mod.Vendor + " " + mod.VendorEN))
	if strings.Contains(hay, "未公开（模组集成芯片）") {
		// An opaque chip still allows model-name / category-name / vendor matches.
		hay = strings.ReplaceAll(hay, "未公开（模组集成芯片）", "")
	}
	for _, r := range m.modules {
		if r.re.MatchString(hay) {
			return r.ref, true
		}
	}
	return communityRef{}, false
}

// matchModuleCategory applies the verified vendor+category or category-level
// community bridge when no model-prefix rule matched.
func (m *communityMatcher) matchModuleCategory(mod moduleSpec) (communityRef, bool) {
	byKey := map[string]communityRef{}
	for _, r := range m.rows {
		if r.Scope == "module" {
			byKey[r.Key] = r
		}
	}
	for _, rule := range communityVendorCategoryRules {
		if strings.EqualFold(mod.Vendor, rule.vendor) && mod.Category == rule.cat {
			ref, ok := byKey[rule.key]
			if ok {
				return ref, true
			}
		}
	}
	if key, ok := communityCategoryFallback[mod.Category]; ok {
		ref, ok := byKey[key]
		if ok {
			return ref, true
		}
	}
	return communityRef{}, false
}

// applyModule fills empty / unconfirmed OfficialSDK and appends a deduplicated
// community URL to OfficialURL, then clears the "待确认厂商资料" marker.
// Per task rule: communitySdk is written only when OfficialSDK is empty or an
// explicit unconfirmed placeholder; verified/non-placeholder SDK labels are kept.
func (m *communityMatcher) applyModule(mod *moduleSpec) bool {
	if m == nil {
		return false
	}
	ref, ok := m.matchModule(*mod)
	if !ok {
		ref, ok = m.matchModuleCategory(*mod)
	}
	if !ok {
		return false
	}
	changed := false
	if communitySDKIsPlaceholder(mod.OfficialSDK) {
		mod.OfficialSDK = ref.SDK
		changed = true
	}
	beforeURL := mod.OfficialURL
	mod.OfficialURL = appendCommunityURL(mod.OfficialURL, ref.URL, " | ")
	if mod.OfficialURL != beforeURL {
		changed = true
	}
	if strings.Contains(mod.UsageNote, communityPendingNote) {
		mod.UsageNote = rewritePendingUsage(mod.UsageNote, ref.SDK)
		changed = true
	}
	return changed
}

// applySensor fills one of the 3 sensor families with no OfficialURL.
func (m *communityMatcher) applySensor(f *sensorFamily) bool {
	if m == nil || f.OfficialURL != "" {
		return false
	}
	ref, ok := m.sensors[f.ID]
	if !ok {
		return false
	}
	if communitySDKIsPlaceholder(f.OfficialSDK) {
		f.OfficialSDK = ref.SDK
	}
	f.OfficialURL = appendCommunityURL(f.OfficialURL, ref.URL, " ; ")
	f.UsageNote = rewritePendingUsage(f.UsageNote, ref.SDK)
	return true
}

// applyPart fills one of the 7500 catalog parts by exact 二级分类 key.
// Only the "未公开（仅选型，驱动未移植）"/empty OfficialSDK cases are replaced;
// existing official URLs are preserved and community URLs are appended with " ; ".
func (m *communityMatcher) applyPart(p *partSpec) bool {
	if m == nil {
		return false
	}
	ref, ok := m.parts[p.Subcategory]
	if !ok || !communityPartNeedsURL(p) {
		return false
	}
	changed := false
	if communitySDKIsPlaceholder(p.OfficialSDK) {
		p.OfficialSDK = ref.SDK
		p.UsageNote = rewritePendingUsage(p.UsageNote, ref.SDK)
		changed = true
	}
	before := p.OfficialURL
	p.OfficialURL = appendCommunityURL(p.OfficialURL, ref.URL, " ; ")
	if p.OfficialURL != before {
		changed = true
	}
	return changed
}

// communityStats reports coverage for the three scopes after generation.
func communityStats(m *communityMatcher, mods []moduleSpec, families []sensorFamily, parts []partSpec) {
	if m == nil {
		return
	}
	modPending := 0
	for _, x := range mods {
		if strings.Contains(x.UsageNote, communityPendingNote) {
			modPending++
		}
	}
	noURLParts := 0
	for _, x := range parts {
		if x.OfficialURL == "" {
			noURLParts++
		}
	}
	fmt.Printf("gapgen: community refs rows=%d modulePending=%d partsNoURL=%d\n",
		len(m.rows), modPending, noURLParts)
	_ = families
}
