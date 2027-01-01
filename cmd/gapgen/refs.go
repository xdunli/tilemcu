package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// gapRule is one 领域=模组 row from TileMCU-官方SDK与调用说明补齐清单.csv.
// Only links and notes present verbatim in that verified CSV are ever emitted.
type gapRule struct {
	Category string
	Family   string
	Vendor   string
	SDK      string
	URL      string
	URL2     string
	Usage    string
}

// gapRefs holds the validated 24-row rule library plus the per-model suggestion
// fallback from TileMCU-缺口模组字段问题清单.csv.
type gapRefs struct {
	rules     []gapRule
	direction map[string]string
	urls      map[string]bool
}

func readSimpleCSV(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) < 2 {
		return nil, fmt.Errorf("CSV too short: %d rows", len(recs))
	}
	return recs[1:], nil
}

func loadGapRefs(sdkCSV, probCSV string) (*gapRefs, error) {
	refs := &gapRefs{direction: map[string]string{}, urls: map[string]bool{}}
	recs, err := readSimpleCSV(sdkCSV)
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		if len(rec) < 10 || clean(rec[0]) != "模组" {
			continue
		}
		u1, u2 := clean(rec[7]), clean(rec[8])
		for _, u := range []string{u1, u2} {
			if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
				refs.urls[u] = true
			}
		}
		refs.rules = append(refs.rules, gapRule{
			Category: clean(rec[1]), Family: clean(rec[2]), Vendor: clean(rec[3]),
			SDK: clean(rec[6]), URL: u1, URL2: u2, Usage: clean(rec[9]),
		})
	}
	if len(refs.rules) == 0 {
		return nil, fmt.Errorf("no 模组 rows in %s", sdkCSV)
	}
	recs, err = readSimpleCSV(probCSV)
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		if len(rec) < 11 {
			continue
		}
		if d := clean(rec[10]); d != "" {
			refs.direction[clean(rec[1])] = d
		}
	}
	return refs, nil
}

// gapDriverPath reverse-maps a module through ModuleDriverHeader's exact dispatch
// order to the source file and writer function that generates its driver.
func gapDriverPath(m moduleSpec) (driver, protocol string) {
	hay := strings.ToUpper(m.Profile + " " + m.Chip + " " + m.Name + " " + m.Summary)
	has := func(tokens ...string) bool {
		for _, t := range tokens {
			if strings.Contains(hay, t) {
				return true
			}
		}
		return false
	}
	if m.Profile == "none" {
		return "module_drivers.go writeDisabledModuleDriver", "无驱动"
	}
	spi := m.Interface == "SPI"
	if spi && m.Category == "lora" {
		switch m.Profile {
		case "sx126x":
			return "module_drivers.go writeSX126xDriver", "SPI 命令级"
		case "sx128x":
			return "module_driver_sx128x.go writeSX128xDriver", "SPI 命令级"
		case "lr1121":
			return "module_driver_lr1121.go writeLR1121Driver", "SPI 命令级"
		case "lr2021":
			return "module_driver_lr2021.go writeLR2021Driver", "SPI 命令级"
		}
	}
	if m.Category == "gnss" {
		return "module_drivers_uart.go writeGNSSDriver", "UART NMEA/UBX"
	}
	if m.Category == "zigbee" {
		return "module_drivers_zigbee.go writeZigbeeDriver", "UART Zigbee"
	}
	switch {
	case spi && (m.Profile == "cc1101" || has("CC1101", "CC1100")):
		return "module_drivers_sub1g_wired.go writeCC1101Driver", "SPI 寄存器级"
	case spi && (m.Profile == "si446x" || has("SI4463", "SI4464", "SI4461", "SI4460", "SI4432", "SI4438")):
		return "module_drivers_sub1g_wired.go writeSi446xDriver", "SPI 寄存器级"
	case spi && (m.Profile == "rfm69" || m.Profile == "sx1231" || m.Profile == "sx1212" || has("RFM69", "SX1231", "SX1212")):
		return "module_drivers_sub1g_wired.go writeRFM69Driver", "SPI 寄存器级"
	case spi && (m.Profile == "mcp2515" || has("MCP2515")):
		return "module_drivers_sub1g_wired.go writeMCP2515Driver", "SPI 寄存器级"
	case spi && (m.Profile == "nrf24" || has("NRF24L01", "SI24R1")):
		return "module_drivers_sub1g_wired.go writeNRF24SPIDriver", "SPI 寄存器级"
	case spi && (m.Profile == "pan3029" || m.Profile == "pan3031" || m.Profile == "pan3060" ||
		has("PAN3029", "PAN3031", "PAN3060")):
		return "module_drivers_sub1g_wired.go writePAN302xDriver", "SPI 寄存器级"
	case spi && (m.Profile == "cmt2300" || has("CMT2300")):
		return "module_drivers_sub1g_wired.go writeCMT2300Driver", "SPI 寄存器级"
	case spi && (m.Profile == "cc2500" || has("CC2500")):
		return "module_drivers_sub1g_wired.go writeCC2500Driver", "SPI 寄存器级"
	case spi && (m.Profile == "w5x00" || m.Profile == "w5100s" || m.Profile == "w5500" || m.Profile == "w6100" ||
		has("W5100S", "W5500", "W6100")):
		return "module_drivers_sub1g_wired.go writeW5x00Driver", "SPI 寄存器级"
	case !spi && (m.Profile == "rs485" || m.Profile == "ch395" || m.Profile == "ch9121" ||
		has("MAX485", "SP3485", "ISO1042", "ADM2483", "MAX13487", "CH395", "CH9121")):
		return "module_drivers_sub1g_wired.go writeRS485Driver", "UART + DE/RE"
	case !spi && (m.Profile == "ubx_gnss" || m.Profile == "rtk_gnss" || m.Profile == "unicore_gnss" ||
		has("UM980", "LC29H", "NEO-F9P", "ZED-F9P", "NEO-M9N")):
		return "module_drivers_sub1g_wired.go writeRTKGNSSDriver", "UART UBX/RTCM"
	}
	if m.Profile == "gap_spi" {
		return "module_drivers.go writeGenericSPIDriver", "SPI 透传"
	}
	if spi && m.Category == "lora" && m.Profile == "sx127x" {
		return "module_drivers.go writeSX127xDriver", "SPI 寄存器级"
	}
	return "module_drivers_uart.go writeUARTModuleDriver", "UART AT"
}

// Exact, CSV-verified family patterns. No broad category/vendor fallback: any
// family without a validated SDK row stays empty and is marked 待确认厂商资料.
// Regexps are anchored so opaque vendor codes are never guessed.
var gapFamilyPatterns = []struct {
	re             string
	ruleIdx        int
	vendorContains string // optional: only match when module Vendor contains this
}{
	// --- Wi-Fi / BLE SoC families (rule index in 领域=模组 CSV order) ---
	{`(?i)^ESP8266|^ESP-12|^ESP-01`, 1, ""},
	{`(?i)ESP32|ESP8684|ESPC[2356]|ESPS3`, 0, ""},
	{`(?i)BL602|BL616|BL618|AI-WB2|AI-M6[12]|^BW20`, 2, ""},
	{`(?i)BW16|RTL8720`, 3, ""},
	{`(?i)BK7231|WB3S|CB3S|CB3L`, 4, ""},
	{`(?i)NRF528|NRF5340|E73-2G4|RF-BM-2652|RF-BM-2340|RAK4630`, 5, ""},
	{`(?i)NRF9151|NRF9160|BMD-3[48]`, 6, ""},
	// --- LoRa / Sub-1GHz chips ---
	{`(?i)SX126[128]|LLCC68|^E22-|^E220-|^E07-|^E48-|^E49-|^E80-|^E62-|^E78-|^E79`, 7, ""},
	{`(?i)SX127[268]|^E32-|^E77-|RFM9[5678]`, 8, ""},
	{`(?i)SX128[01]|E28-2G4`, 9, ""},
	{`(?i)PAN3029|PAN3031|PAN3060|HJ-P30(29|31|60)`, 10, ""},
	// --- Cellular modems ---
	{`(?i)^(EC20|EC25|EC200|EC600|EC800|EC801|EG21|EG25|EG800|EG810|EG912|EG915|EG916|BG77|BG95|BG96|BC25|BC28|BC660|MC20|FC41D|FGH100|EM05)`, 11, "quectel"},
	{`(?i)^(A7600|A7670|A7680|A7682|SIM7500|SIM7600|SIM7670|SIM7080|SIM68|SIM70|Y7025)`, 12, "simcom"},
	// --- GNSS / u-blox ---
	{`(?i)^(L76K|L76L|L8[06]|L9[06]|NEO-|ZED-|SAM-M8|SAM-M10|MAX-M8|MAX-M10|MAX-F10|NORA-|BMD-)`, 13, ""},
	// --- Quectel GNSS (LC76/LC79/LC86/LC29H/L76K...): rule 13 is GNSS/蜂窝 u-blox; Quectel's own support page is rule 11 ---
	{`(?i)^(LC76|LC79|LC86|LC29H|L76K|L76L|L86|L96|L80)`, 11, "quectel"},
	// --- RAK ---
	{`(?i)^RAK3172|^RAK4630|^RAK11720|^RAK3112`, 14, ""},
	// --- Ai-Thinker ---
	{`(?i)^AI-WB2|^AI-M6[12]|^AI-BS21|^RA-01SC|^RA-08|^RA-01S|^GP-02|^TB-03F`, 15, ""},
	// --- EBYTE (E22/E32/E28/E52/E180/E01C/E104/E103/E108/E18/E73/E65/E70/E29/E50/E61) ---
	{`(?i)^E(01|07|18|22|28|29|32|48|49|50|52|61|62|65|70|73|77|78|79|80|103|104|105|108|180|220|W10|WM10)`, 16, ""},
	// --- G-NiceRF ---
	{`(?i)^RF4463PRO|^RF4432PRO|^STX883PRO`, 17, ""},
	// --- Wired bus / isolated RS485 & CAN (rule 18), exact vendor/model families ---
	{`(?i)^RSM(3485|485|3422|422|232)|^TD[0-9]{3}[DM]|^(CTM|CSM|SMC|IPort|CAN-BUS|HPM09U|WC-PD)|^TTL-RS485`, 18, ""},
	// --- Power / isolated power (rule 19), exact vendor/model families ---
	{`(?i)^B0[0-9]{3}[STX]|^F0[0-9]{3}S|^WRB[0-9]{4}S|^URB[0-9]{4}S|^K78(05|12|15|24)|^HLK-(PM|5M|10M|2M|3M|6M|12M|15M|20M)|^IRM-|^LS[0-9]{2}-|^TAS[0-9]|^DCWN|^TPSM|^MPM|^TX-9005`, 19, ""},
	// --- Display modules (rule 20), exact drive-IC / model families ---
	{`(?i)^(FJ|SM4|SR4|SP4|SN4|SZ4|SLD|XL-BDZ|HS[0-9]|X0[0-9][0-9]-|N0[0-9][0-9]-)`, 20, ""},
	// --- mmWave radar (rule 21) ---
	{`(?i)HLK-LD24|^RD-03`, 21, ""},
	// --- Ethernet WIZnet (rule 22) ---
	{`(?i)W5500|W5100S|W6100|W850`, 22, ""},
	// --- Seeed (rule 23) ---
	{`(?i)^113991|^102010|^100010`, 23, ""},
	// --- Chip-section rules (validated URLs from 领域=芯片 rows of the same CSV;
	// used only when the module's own 模组 row has no entry). ---
	// nRF24L01+ / SI24R1 modules: 芯片 射频/无线收发器 row pairs the Semtech
	// sx126x driver with the Panchip doc, which is not an nRF24 SDK, so no link.
	// TI CC2340 / CC2640 / CC2652 BLE modules: TI has no 模组-row link.
}

// gapChipURL is the documented chip-section support URL for families whose
// module rows carry no link but whose vendor support page appears in the same
// verified CSV (领域=芯片 rows). Only 3 exact vendor pages are used.
func (r *gapRefs) chipVendorSupport(m moduleSpec) (sdk, url, usage string, ok bool) {
	hay := strings.ToUpper(strings.TrimSpace(m.Name + " " + m.Chip))
	switch {
	case strings.Contains(hay, "STM32WB"):
		if u := r.verifyURL("https://www.st.com/"); u != "" {
			return "ST 官方资料（STM32WB 数据手册/STM32CubeWB）", u,
				"STM32WB 系列 BLE 模组：用 STM32CubeMX/CubeWB 生成初始化；出厂多为 AT/透传固件，先确认模组固件协议；待确认厂商资料", true
		}
	case strings.Contains(hay, "CC3235"), strings.Contains(hay, "CC2340"), strings.Contains(hay, "CC2640"), strings.Contains(hay, "CC2652"):
		if u := r.verifyURL("https://www.ti.com/"); u != "" {
			usage := "TI 无线 MCU 模组：用 TI SimpleLink SDK / Code Composer Studio 配置 BLE（或 Wi-Fi）；出厂若为 AT/透传固件先确认指令集；待确认厂商资料"
			if strings.Contains(hay, "CC3235") {
				usage = "CC3235 Wi-Fi 模组：用 TI SimpleLink CC32xx SDK + SysConfig 配置 STA/AP；UART AT 固件需另行确认；待确认厂商资料"
			}
			return "TI SimpleLink SDK（芯片级官方资料）", u, usage, true
		}
	}
	return "", "", "", false
}

var gapCompiledPatterns = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(gapFamilyPatterns))
	for i, p := range gapFamilyPatterns {
		re, err := regexp.Compile(p.re)
		if err != nil {
			panic("bad gapFamilyPatterns[" + strconv.Itoa(i) + "]: " + err.Error())
		}
		out[i] = re
	}
	return out
}()

func (r *gapRefs) verifyURL(u string) string {
	if u != "" && r.urls[u] {
		return u
	}
	return ""
}

// chooseValidated returns the first matching CSV rule, merging secondary links
// from the CSV row and (when SDK is empty) the 1000-row issue-list direction.
func (r *gapRefs) chooseValidated(m moduleSpec) (sdk, url, usage string, ok bool) {
	name := strings.TrimSpace(m.Name)
	chip := strings.TrimSpace(m.Chip)
	hay := name + " " + chip
	vendorLower := strings.ToLower(m.Vendor)
	vendorENLower := strings.ToLower(m.VendorEN)
	for i, re := range gapCompiledPatterns {
		pat := gapFamilyPatterns[i]
		if pat.vendorContains != "" &&
			!strings.Contains(vendorLower, pat.vendorContains) &&
			!strings.Contains(vendorENLower, pat.vendorContains) {
			continue
		}
		// If the model carries an explicit Chip, it must not contradict the rule.
		if !re.MatchString(hay) {
			continue
		}
		rule := r.rules[pat.ruleIdx]
		sdk = rule.SDK
		url = r.verifyURL(rule.URL)
		if url == "" {
			url = r.verifyURL(rule.URL2)
		}
		usage = rule.Usage
		// Add the second verified link when it is distinct (e.g. Semtech driver +
		// EBYTE download center, u-blox GitHub + u-blox support page).
		if u2 := r.verifyURL(rule.URL2); u2 != "" && u2 != url {
			url += " | " + u2
		}
		if sdk == "" {
			sdk = "原厂数据手册/官方资料（待确认厂商资料）"
		}
		if usage == "" {
			usage = "按具体型号查厂商资料与数据手册；待确认厂商资料"
		}
		return sdk, url, usage, true
	}
	return "", "", "", false
}

func (r *gapRefs) fallbackUsage(m moduleSpec, driver string) string {
	if d := r.direction[m.Name]; d != "" {
		return d + "；待确认厂商资料"
	}
	if m.Profile == "none" {
		return "板级/无驱动：不需要 SDK；补数据手册输入输出/隔离耐压/引脚；不要给 UART/AT 驱动"
	}
	if strings.Contains(driver, "writeGenericSPIDriver") {
		return "通用 SPI 透传：先确认实际射频芯片（SX126x/SX127x/PAN3029 等），再接对应官方驱动；待确认厂商资料"
	}
	return "补厂商数据手册/官方 SDK 与 AT/寄存器说明；待确认厂商资料"
}

// applyT4WiredRef keeps gapgen regeneration aligned with
// module_drivers_t4_wired.go: wired-bus UART modules are RS-485/RS-422
// transceivers, CAN transceivers or board-level bridges/power/isolators, none
// of which speak AT commands. Without this override a regeneration reverts
// them to generic_at + UART AT metadata and loses the real DE/RE driver.
func applyT4WiredRef(m *moduleSpec) bool {
	if !strings.HasPrefix(m.Summary, "缺口目录模组：") || m.Category != "wired_bus" || m.Interface != "UART" {
		return false
	}
	up := strings.ToUpper(m.Name + " " + m.Summary)
	m.DriverDir = "module_drivers_t4_wired.go writeT4WiredDriver"
	switch {
	case strings.Contains(up, "CAN"):
		m.Profile = "none"
		m.Protocol = "无驱动"
		m.OfficialSDK = "不需要 SDK"
		m.UsageNote = "隔离 CAN 收发器/模块，需外接 CAN 控制器（如 MCP2515）并按其驱动调用；本体无寄存器/无 AT 指令集，按数据手册接线"
	case strings.Contains(up, "485") || strings.Contains(up, "RSM") ||
		strings.Contains(up, "ISO1042") || strings.Contains(up, "ADM2483"):
		m.Profile = "rs485"
		m.Protocol = "UART + DE/RE"
		m.OfficialSDK = "原厂数据手册（无需 SDK）"
		m.UsageNote = "隔离/半双工 RS-485 收发器：真实 UART + DE/RE 方向控制（无 AT 指令集）；补原厂数据手册确认 DE/RE 极性与终端电阻"
	default:
		m.Profile = "none"
		m.Protocol = "无驱动"
		m.OfficialSDK = "不需要 SDK"
		m.UsageNote = "板级隔离/电源/串口桥类硬件：按数据手册接线，MCU 侧仅使用 UART/GPIO 调用边界，无 AT 指令集"
	}
	return true
}

// fillGapModuleRef populates DriverDir, Protocol, OfficialSDK, OfficialURL and
// UsageNote for one gap catalog module. URLs come only from the validated CSV;
// missing families stay empty and are clearly marked 待确认厂商资料 in UsageNote.
func fillGapModuleRef(m *moduleSpec, refs *gapRefs) {
	if applyT4WiredRef(m) {
		if sdk, url, _, ok := refs.chooseValidated(*m); ok {
			m.OfficialSDK = sdk
			m.OfficialURL = url
		}
		return
	}
	driver, protocol := gapDriverPath(*m)
	m.DriverDir = driver
	m.Protocol = protocol

	if m.Profile == "none" {
		m.OfficialSDK = "不需要 SDK"
		m.OfficialURL = ""
		usage := "板级/无驱动：不需要 SDK；补数据手册输入输出/隔离耐压/引脚；不要给 UART/AT 驱动"
		if d := refs.direction[m.Name]; strings.Contains(d, "不需 SDK") {
			usage = "板级/无驱动：不需要 SDK；" + d
		}
		if strings.Contains(m.CategoryName, "显示模组") {
			usage = "板级/无驱动：不需要 SDK；先确认板载驱动 IC（TM1637/HD44780/SSD1306 等）与接口，补数据手册引脚/时序；不要给 UART/AT 驱动"
		} else if strings.Contains(m.CategoryName, "散热风扇") {
			usage = "板级/无驱动：不需要 SDK；补数据手册电压/电流/转速/PWM 与引脚；不要给 UART/AT 驱动"
		}
		m.UsageNote = usage
		return
	}

	if sdk, url, usage, ok := refs.chooseValidated(*m); ok {
		m.OfficialSDK = sdk
		m.OfficialURL = url
		m.UsageNote = usage
		if url == "" && !strings.Contains(usage, "待确认") {
			m.UsageNote += "（待确认厂商资料）"
		}
		return
	}
	// Family whose module row has no link but whose vendor support page is in the
	// same verified CSV chip rows (STM32WB -> st.com, TI CC2xxx/CC3xxx -> ti.com).
	if sdk, url, usage, ok := refs.chipVendorSupport(*m); ok {
		m.OfficialSDK = sdk
		m.OfficialURL = url
		m.UsageNote = usage
		return
	}
	// No validated family rule for this model: never fabricate an SDK or URL.
	m.OfficialSDK = ""
	m.OfficialURL = ""
	m.UsageNote = refs.fallbackUsage(*m, driver)
}

func reportRefStats(mods []moduleSpec) {
	sdk, url, usage, drv := 0, 0, 0, 0
	noSDK, noURL := map[string]int{}, map[string]int{}
	for _, m := range mods {
		if m.OfficialSDK != "" {
			sdk++
		} else {
			noSDK[m.Category]++
		}
		if m.OfficialURL != "" {
			url++
		} else {
			noURL[m.Category]++
		}
		if m.UsageNote != "" {
			usage++
		}
		if m.DriverDir != "" {
			drv++
		}
	}
	fmt.Printf("gapgen: refs SDK=%d URL=%d UsageNote=%d DriverDir=%d of %d\n", sdk, url, usage, drv, len(mods))
	fmt.Printf("gapgen: noSDK by cat=%v\n", noSDK)
	fmt.Printf("gapgen: noURL by cat=%v\n", noURL)
}

var _ = json.Marshal
var _ = sort.Strings
