package app

import (
	"strconv"
	"strings"
	"sync"
)

// ComponentSpec describes a sensor, actuator, display, storage or AT-command
// module supported by the generic component blocks. Compatible models that
// share the same driver path are listed exhaustively in Models — never reduced
// to a single representative part.
// BoardComponentGroup is the palette group for bare chips that are soldered
// directly onto the PCB (no ready-made breakout module). The group name is UI
// metadata and stays in the web shell; its family rows live in the external
// core_catalog chunk.
const BoardComponentGroup = "芯片上板"

var componentDB []ComponentSpec

func init() {
	if len(componentDB) == 0 {
		componentDB = buildComponents()
	}
}

// componentDefaultInterface picks coherent default bus/pins for the primary
// interface of a component family.
func componentPrimaryInterface(c ComponentSpec) string {
	iface := strings.ToUpper(strings.TrimSpace(c.Interface))
	first := iface
	for _, sep := range []string{"/", "·"} {
		if idx := strings.Index(first, sep); idx >= 0 {
			first = strings.TrimSpace(first[:idx])
		}
	}
	return first
}

func componentDefaultInterface(c ComponentSpec) (bus, pin, pin2, addr string) {
	first := componentPrimaryInterface(c)
	addr = "-"
	switch {
	case strings.Contains(first, "I2C"):
		return "I2C1", "PB6", "PB7", "0x3C"
	case strings.Contains(first, "SPI"):
		return "SPI1", "PA6", "", "-"
	case strings.Contains(first, "UART"):
		return "USART2", "PA2", "PA3", "-"
	case strings.Contains(first, "PWM"):
		return "TIM3", "PA6", "", "-"
	case strings.Contains(first, "ADC"), strings.Contains(first, "模拟"), strings.Contains(first, "电化学"):
		return "ADC1", "PA0", "", "-"
	}
	return "GPIO", "PA0", "", "-"
}

// componentModelDefaults carries verified per-model defaults where one family
// mixes protocols or I2C addresses. Official datasheet evidence:
//
//	SCD4x 0x62 (Sensirion CD_DS_SCD4x), SCD30 0x61;
//	AS7343 0x39; LTR-308 0x53; LTR-303/329 0x29;
//	SFM3505 0x2E; SDP810/800 0x25, SDP811/801 0x26;
//	ADS1248/1247/1246/1231/1232 are SPI (CS on PA6), not GPIO/ADC.
//
// Families whose interface starts with 模拟/电化学 are normalized to ADC in
// componentDefaultInterface so analog parts never silently fall into GPIO/I2C.
type componentModelDefaults struct {
	bus, pin, pin2, addr string
}

func componentModelOverride(model string) (componentModelDefaults, bool) {
	u := strings.ToUpper(strings.TrimSpace(model))
	if u == "" {
		return componentModelDefaults{}, false
	}
	has := func(prefixes ...string) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(u, p) {
				return true
			}
		}
		return false
	}
	i2c := func(addr string) (componentModelDefaults, bool) {
		return componentModelDefaults{bus: "I2C1", pin: "PB6", pin2: "PB7", addr: addr}, true
	}
	switch {
	case has("HSCDTD008A"):
		return i2c("0x0C")
	case has("MMC3630"):
		return i2c("0x30")
	case has("BH1730", "VEML6031"):
		return i2c("0x29")
	case has("APDS-9253"):
		return i2c("0x52")
	case has("BH1721"):
		return i2c("0x23")
	case has("MT6701"):
		return i2c("0x06")
	case has("AS5601", "AS5600"):
		return i2c("0x36")
	case has("LIS2DUX12"):
		return i2c("0x19")
	case has("ADXL355"):
		return i2c("0x1D")
	case has("AIS2IH"):
		return i2c("0x19")
	case has("LSM6DSV16X"), has("LSM6DSVTR"), has("LSM6DSV32X"):
		return i2c("0x6A")
	case has("ADXL312"):
		return i2c("0x53")
	case has("LSM303AGR"):
		return i2c("0x19")
	case has("LIS2HH12"):
		return i2c("0x1D")
	case has("IIS2DLPC"):
		return i2c("0x19")
	case has("KX134"):
		return i2c("0x1E")
	case has("MXC6655", "MXC4005"):
		return i2c("0x15")
	case strings.HasPrefix(u, "BMA253") && !strings.Contains(u, "-MS"):
		return i2c("0x19")
	case has("STTS22H"):
		return i2c("0x3C")
	case has("STTS751"):
		return i2c("0x3B")
	case has("ENS210"):
		return i2c("0x43")
	case has("GXHTV4", "GXHT4"):
		return i2c("0x44")
	case has("AM2108", "DHT30"):
		return i2c("0x38")
	case has("HIH8131"):
		return i2c("0x27")
	case has("ADS1248", "ADS1247", "ADS1246", "ADS1231", "ADS1232"):
		return componentModelDefaults{bus: "SPI1", pin: "PA6", addr: "-"}, true
	case has("SCD40", "SCD41", "SCD42", "SCD43"):
		return i2c("0x62")
	case has("SCD30"):
		return i2c("0x61")
	case has("AS7343", "AS7341"):
		return i2c("0x39")
	case has("LTR-308", "LTR308"):
		return i2c("0x53")
	case has("LTR-553", "LTR556", "LTR-559"):
		return i2c("0x23")
	case has("LTR-507"):
		return i2c("0x23")
	case has("LTR-329", "LTR329", "LTR-303", "LTR303"):
		return i2c("0x29")
	case has("SFM3505"):
		return i2c("0x2E")
	case has("SDP811", "SDP801"):
		return i2c("0x26")
	case has("SDP810", "SDP800"):
		return i2c("0x25")
	case has("VEML7700", "VEML6030", "VEML6035"):
		return i2c("0x10")
	case has("OPT3001", "OPT3002", "OPT3004", "OPT3006"):
		return i2c("0x44")
	case has("VCNL4040", "VCNL4020"):
		return i2c("0x60")
	case has("TMP117", "TMP102", "LM75"):
		return i2c("0x48")
	case has("MCP9700", "TMP235", "TMP236", "TMP36", "TMP35", "TMP37", "LM35", "LM50", "LM60",
		"LM61", "LM20", "LM335", "LM235", "LMT85", "TC1046", "TC1047", "KTY"):
		return componentModelDefaults{bus: "ADC1", pin: "PA0", addr: "-"}, true
	case strings.HasPrefix(u, "T117") && strings.Contains(u, "-OW"):
		return componentModelDefaults{bus: "GPIO", pin: "PA0", addr: "-"}, true
	case strings.HasPrefix(u, "MTS4") && !strings.Contains(u, "-OW"):
		return componentModelDefaults{bus: "I2C1", pin: "PB6", pin2: "PB7", addr: "-"}, true
	case has("TMP1075", "TMP112", "TMP116", "TMP119", "TMP100", "TMP101", "TMP175", "TMP275",
		"TMP75", "TMP432", "TMP461", "LM73", "PCT2075", "NCT75", "STLM75", "NST175", "GXT310",
		"M117", "T117", "GX103", "GX21M15", "SGM452"):
		return componentModelDefaults{bus: "I2C1", pin: "PB6", pin2: "PB7", addr: "-"}, true
	case has("AHT10", "AHT20", "AHT21"):
		return i2c("0x38")
	case has("BME280", "BMP280", "BME680", "BME688"):
		return i2c("0x76")
	case has("SHT20", "SHT21", "SHT25"):
		return i2c("0x40")
	case has("STS40-CD1B"):
		return i2c("0x46")
	case has("STS40-BD1B"):
		return i2c("0x45")
	case has("STS40-AD1B", "STS40"):
		return i2c("0x44")
	case has("GXHT30", "GXHT31", "GXHT40", "GXHT4", "FHT30", "FHT31"):
		return i2c("0x44")
	case has("GXHTC3", "FHTC3"):
		return i2c("0x70")
	case has("LPS22", "LPS25H", "LPS27HHW", "LPS28DFW", "LPS33HW", "LPS35HW"):
		return i2c("0x5C")
	case has("BMP384", "BMP388", "BMP390"):
		return i2c("0x76")
	case has("LSM6DS3", "LSM6DSL", "LSM6DSM", "LSM6DSO", "LSM6DSR", "ASM330LHH", "ISM330DHCX"):
		return i2c("0x6A")
	case has("LIS2DH"):
		return i2c("0x18")
	case has("ADXL345", "ADXL343"):
		return i2c("0x53")
	case has("KXTJ3"):
		return i2c("0x0E")
	case has("TLV493D"):
		return i2c("0x3E")
	case has("AK09918"):
		return i2c("0x0C")
	case has("HLK-LD2410"):
		return componentModelDefaults{bus: "USART1", pin: "PA9", pin2: "PA10", addr: "-"}, true
	case has("SHT30", "SHT31", "SHT35", "SHT40", "SHT41", "SHT45", "HDC302", "HDC312"):
		return i2c("0x44")
	case has("HDC1080", "HDC2010", "HDC2080"):
		return i2c("0x40")
	case has("SGP40", "SGP41"):
		return i2c("0x59")
	case has("SHTC3"):
		return i2c("0x70")
	case has("SEN50", "SEN54", "SEN55"):
		return i2c("0x69")
	case has("SEN63", "SEN65", "SEN66"):
		return i2c("0x6B")
	case has("PCF8563", "BM8563", "PCF8523", "PCF85163", "BM85163") || has("LK8563", "GM8563", "TD8563T", "GC8563", "JSM8563", "AIP8563", "BLX8563", "PCF8563"):
		return i2c("0x51")
	case has("DS3231", "DS1307", "DS1337", "DS1339", "MCP7940", "ISL1208"):
		return i2c("0x68")
	case has("ADS1115", "ADS1110"):
		return i2c("0x48")
	case has("MCP4725A1"):
		return i2c("0x61")
	case has("MCP4725A2"):
		return i2c("0x62")
	case has("MCP4725"):
		return i2c("0x60")
	case has("SC16IS7"):
		return i2c("0x4D")
	case has("W25Q", "W25X", "GD25Q", "MX25L", "MX25R", "MX25V", "P25Q", "P25D", "PY25Q", "ZD25W", "BY25Q", "BY25D", "FM25Q", "IS25LP", "MAX7219", "MCP2515"):
		return componentModelDefaults{bus: "SPI1", pin: "PA4", addr: "-"}, true
	}
	return componentModelDefaults{}, false
}

func blockModelName(b *Block) string {
	if b == nil {
		return ""
	}
	if m := strings.TrimSpace(b.Params["model"]); m != "" {
		return m
	}
	if def := BlockDefByType(b.Type); def != nil && def.ModelKind == "component" && def.ModelName != "" {
		return def.ModelName
	}
	return ""
}

// uartPinsForBus returns the default STM32F1 TX/RX pins for a USART instance.
func uartPinsForBus(bus string) (tx, rx string) {
	switch strings.ToUpper(strings.TrimSpace(bus)) {
	case "USART1", "UART1":
		return "PA9", "PA10"
	case "USART3", "UART3":
		return "PB10", "PB11"
	default:
		return "PA2", "PA3"
	}
}

func ListComponents() []ComponentSpec { return componentDB }

var (
	componentIndexMu  sync.RWMutex
	componentIndexLen int
	componentIndexMap map[string]int
)

func ensureComponentIndex() map[string]int {
	n := len(componentDB)
	componentIndexMu.RLock()
	if componentIndexMap != nil && componentIndexLen == n {
		m := componentIndexMap
		componentIndexMu.RUnlock()
		return m
	}
	componentIndexMu.RUnlock()

	componentIndexMu.Lock()
	defer componentIndexMu.Unlock()
	if componentIndexMap != nil && componentIndexLen == len(componentDB) {
		return componentIndexMap
	}
	idx := make(map[string]int, len(componentDB))
	for i := range componentDB {
		if _, ok := idx[componentDB[i].ID]; !ok {
			idx[componentDB[i].ID] = i
		}
	}
	componentIndexMap = idx
	componentIndexLen = len(componentDB)
	return idx
}

func ComponentByID(id string) *ComponentSpec {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		return nil
	}
	idx := ensureComponentIndex()
	if i, ok := idx[key]; ok && i < len(componentDB) {
		return &componentDB[i]
	}
	return nil
}

// ComponentChoiceLabel is the human-readable select option used by the
// inspector; parameters store the stable component ID while the UI resolves it
// to this label.
func ComponentChoiceLabel(c ComponentSpec) string {
	return c.Name + " [" + c.ID + "]"
}

func ComponentLabelByID(id string) string {
	if c := ComponentByID(id); c != nil {
		return ComponentChoiceLabel(*c)
	}
	return ""
}

// ComponentIDFromChoice resolves an ID or a full select label back to the
// canonical component ID.
func ComponentIDFromChoice(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if c := ComponentByID(raw); c != nil {
		return c.ID
	}
	lower := strings.ToLower(raw)
	choiceTokenEqual := func(text, token string) bool {
		for _, part := range strings.FieldsFunc(text, func(r rune) bool {
			return r == '/' || r == '|' || r == '、' || r == ',' || r == '，' || r == ';' || r == '；'
		}) {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
		return false
	}
	// 1) Exact ID / Name / dropdown label.
	for _, c := range componentDB {
		if strings.ToLower(c.Name) == lower || strings.ToLower(ComponentChoiceLabel(c)) == lower {
			return c.ID
		}
	}
	// 2) Exact token in the display name (e.g. "水泵" => pump, "水位传感器" => liquid_level).
	// board_dht carries bare-chip names like "DHT11 / DHT22 / AM2302 直焊温湿度裸片";
	// a bare model token such as "DHT22" must resolve to the "dht" module family
	// (step 4) instead of the direct-solder family. Only explicit bare-chip
	// labels (裸片/直焊/SMD/TO-92/直插/贴片) may hit board_dht here.
	for _, c := range componentDB {
		if c.ID == "board_dht" && !isBareChipLabel(raw) {
			continue
		}
		if choiceTokenEqual(c.Name, raw) {
			return c.ID
		}
	}
	// 3) Display name contains the requested keyword.
	for _, c := range componentDB {
		if c.ID == "board_dht" && !isBareChipLabel(raw) {
			continue
		}
		if strings.Contains(strings.ToLower(c.Name), lower) {
			return c.ID
		}
	}
	// 4) Exact model token match in compatibility lists.
	// Single-bus DHTxx models (DHT11/DHT22/AM2302...) belong to the "dht"
	// module family first; the "board_dht" bare-chip family is resolved by its
	// explicit "直焊裸片" labels so adding extra DHT models to I2C/temperature
	// lists never steals the canonical "dht" resolution.
	for _, c := range componentDB {
		if (c.ID == "dht" || c.ID == "board_dht") && choiceTokenEqual(c.Models, raw) {
			return "dht"
		}
	}
	for _, c := range componentDB {
		if c.ID == "dht" || c.ID == "board_dht" {
			continue
		}
		if choiceTokenEqual(c.Models, raw) {
			return c.ID
		}
	}
	// 5) Tolerate pasted model names inside the compatibility list.
	for _, c := range componentDB {
		if strings.Contains(strings.ToLower(c.Models), lower) {
			return c.ID
		}
	}
	return ""
}

func isBareChipLabel(raw string) bool {
	for _, token := range []string{"裸片", "直焊", "SMD", "TO-92", "直插", "贴片"} {
		if strings.Contains(strings.ToUpper(raw), token) {
			return true
		}
	}
	return false
}

var (
	componentOptionsMu    sync.Mutex
	componentOptionsLen   int
	componentOptionsCache []string
)

func ComponentOptions() []string {
	n := len(componentDB)
	componentOptionsMu.Lock()
	if componentOptionsCache != nil && componentOptionsLen == n {
		cached := componentOptionsCache
		componentOptionsMu.Unlock()
		return cached
	}
	componentOptionsMu.Unlock()

	out := make([]string, 0, len(componentDB))
	byGroup := map[string][]string{}
	groupOrder := []string{}
	for _, c := range componentDB {
		if _, ok := byGroup[c.Group]; !ok {
			groupOrder = append(groupOrder, c.Group)
		}
		byGroup[c.Group] = append(byGroup[c.Group], ComponentChoiceLabel(c))
	}
	for _, g := range groupOrder {
		out = append(out, byGroup[g]...)
	}
	componentOptionsMu.Lock()
	if componentOptionsCache == nil || componentOptionsLen != n {
		componentOptionsCache = out
		componentOptionsLen = n
	}
	cached := componentOptionsCache
	componentOptionsMu.Unlock()
	return cached
}

// ComponentHelpText is shown in the inspector under component parameters and
// in tooltips: it always lists every compatible model, never an abbreviated
// subset.
func ComponentHelpText(id string) string {
	c := ComponentByID(id)
	if c == nil {
		return ""
	}
	models := strings.Split(c.Models, "/")
	text := "支持型号（全部 " + itoa(len(models)) + " 款）：" + c.Models + "\n接口：" + c.Interface + " · " + c.Summary
	if c.OfficialSDK != "" {
		text += "\n官方SDK/资料：" + c.OfficialSDK
	}
	if c.OfficialURL != "" {
		text += "\n官方链接：" + c.OfficialURL
	}
	if c.UsageNote != "" {
		text += "\n调用要点：" + c.UsageNote
	}
	if c.MountNote != "" {
		text += "\n直焊装配：" + c.MountNote
	}
	return text + "\n读取通道示例：" + c.ReadChannels + "\n写入通道示例：" + c.WriteChannels
}

// SearchComponents finds component families by ID, name, group, summary,
// reference fields or any compatible model name (case-insensitive). Used by the
// palette search.
func SearchComponents(query string) []ComponentSpec {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return componentDB
	}
	tokens := strings.Fields(q)
	out := []ComponentSpec{}
	for _, c := range componentDB {
		hay := strings.ToLower(c.ID + " " + c.Name + " " + c.Group + " " + c.Interface + " " + c.Models + " " + c.Summary + " " + c.OfficialSDK + " " + c.OfficialURL + " " + c.UsageNote)
		ok := true
		for _, tok := range tokens {
			if !strings.Contains(hay, tok) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
		}
	}
	return out
}

// ComponentGroups returns the ordered group names in the component catalogue.
func ComponentGroups() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, c := range componentDB {
		if !seen[c.Group] {
			seen[c.Group] = true
			out = append(out, c.Group)
		}
	}
	return out
}

func componentHelpText(id string) string {
	c := ComponentByID(id)
	if c == nil {
		return ""
	}
	models := len(strings.Split(c.Models, "/"))
	text := "支持型号（全部 " + strconv.Itoa(models) + " 款）：" + c.Models + "\n接口：" + c.Interface + " · " + c.Summary
	if c.MountNote != "" {
		text += "\n直焊装配：" + c.MountNote
	}
	return text + "\n读取通道示例：" + c.ReadChannels + "\n写入通道示例：" + c.WriteChannels
}

func componentIDsForPrompt() string {
	comps := ListComponents()
	ids := make([]string, 0, len(comps))
	for _, cs := range comps {
		ids = append(ids, cs.ID)
	}
	return strings.Join(ids, ", ")
}
