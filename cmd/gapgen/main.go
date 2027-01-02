// Command gapgen regenerates the 10,000-row real-device gap catalog assets from
// TileMCU-真实器件缺口清单-10000.csv. It is idempotent: run
//
//	go run ./cmd/gapgen [-csv <path>] [-out <tilemcu root>]
//
// Outputs:
//   - assets/parts-gap.tsv          7500 parts (4000 chips + 3500 components)
//   - assets/lazy/gap_modules.json  1000 module entries (ModuleSpec)
//   - assets/lazy/gap_sensors.json  1500 sensors grouped by 二级分类 (ComponentSpec)
//
// All generated data files are embedded in native builds and kept in sync with
// the browser lazy-chunk mechanism; no giant Go string constants are emitted.
package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const (
	defaultCSV             = `gap-catalog/TileMCU-真实器件缺口清单-10000.csv`
	defaultSDKCSV          = `gap-catalog/TileMCU-官方SDK与调用说明补齐清单.csv`
	defaultProbCSV         = `gap-catalog/TileMCU-缺口模组字段问题清单.csv`
	defaultSensorFamilyCSV = `gap-catalog/TileMCU-缺口传感器家族说明.csv`
	defaultSensorModelCSV  = `gap-catalog/TileMCU-缺口传感器型号明细-含SDK建议.csv`
	defaultPartDescCSV     = `gap-catalog/TileMCU-缺口芯片与元器件分类说明.csv`
	defaultCommunityCSV    = `gap-catalog/TileMCU-社区开源资料核验清单.csv`
)

type row struct {
	Seq, Domain, Cat1, Cat2, Name, Vendor, Package, Iface, Params, Price, Stock, LCSC, LibType, Priority string
}

type partSpec struct {
	Name        string  `json:"name"`
	Domain      string  `json:"domain"`
	Category    string  `json:"category"`
	Subcategory string  `json:"subcategory"`
	Vendor      string  `json:"vendor"`
	Package     string  `json:"package"`
	Interface   string  `json:"interface"`
	KeyParams   string  `json:"keyParams"`
	PriceUSD    float64 `json:"priceUSD"`
	Stock       int     `json:"stock"`
	LCSC        string  `json:"lcsc"`
	Preferred   bool    `json:"preferred"`
	Priority    string  `json:"priority"`
	OfficialSDK string  `json:"officialSdk"`
	OfficialURL string  `json:"officialUrl"`
	Datasheet   string  `json:"datasheet"`
	DriverDir   string  `json:"driverDir"`
	UsageNote   string  `json:"usageNote"`
	NeedsSDK    bool    `json:"needsSdk"`
}

type moduleSpec struct {
	Name         string   `json:"Name"`
	Slug         string   `json:"Slug"`
	Vendor       string   `json:"Vendor"`
	VendorEN     string   `json:"VendorEN"`
	Category     string   `json:"Category"`
	CategoryName string   `json:"CategoryName"`
	Interface    string   `json:"Interface"`
	Chip         string   `json:"Chip"`
	Profile      string   `json:"Profile"`
	Frequency    string   `json:"Frequency"`
	DriverDir    string   `json:"DriverDir"`
	Summary      string   `json:"Summary"`
	OfficialSDK  string   `json:"OfficialSDK,omitempty"`
	OfficialURL  string   `json:"OfficialURL,omitempty"`
	UsageNote    string   `json:"UsageNote,omitempty"`
	Protocol     string   `json:"Protocol,omitempty"`
	Aliases      []string `json:"Aliases,omitempty"`
}

type sensorFamily struct {
	ID            string `json:"ID"`
	Group         string `json:"Group"`
	Name          string `json:"Name"`
	Interface     string `json:"Interface"`
	Models        string `json:"Models"`
	Summary       string `json:"Summary"`
	OfficialSDK   string `json:"OfficialSDK,omitempty"`
	OfficialURL   string `json:"OfficialURL,omitempty"`
	UsageNote     string `json:"UsageNote,omitempty"`
	CanInit       bool   `json:"CanInit"`
	CanRead       bool   `json:"CanRead"`
	CanWrite      bool   `json:"CanWrite"`
	DefaultBus    string `json:"DefaultBus"`
	DefaultPin    string `json:"DefaultPin"`
	DefaultPin2   string `json:"DefaultPin2"`
	DefaultAddr   string `json:"DefaultAddr"`
	ReadChannels  string `json:"ReadChannels"`
	WriteChannels string `json:"WriteChannels"`
}

// sensorRef combines the identical per-family reference columns of the two
// verified sensor CSV checklists (family summary + 1501 model details).
type sensorRef struct {
	OfficialSDK string
	OfficialURL string
	UsageNote   string
}

var (
	csvPath             = flag.String("csv", defaultCSV, "path to the 10,000-row gap CSV")
	sdkCSVPath          = flag.String("sdk-csv", defaultSDKCSV, "path to the official SDK / usage checklist CSV")
	probCSVPath         = flag.String("prob-csv", defaultProbCSV, "path to the 1000-row module field issue CSV")
	sensorFamilyCSVPath = flag.String("sensor-family-csv", defaultSensorFamilyCSV, "path to the 32-family sensor reference CSV")
	sensorModelCSVPath  = flag.String("sensor-model-csv", defaultSensorModelCSV, "path to the 1501-model sensor reference CSV")
	partDescCSVPath     = flag.String("part-desc-csv", defaultPartDescCSV, "path to the 184-row part category description CSV")
	communityCSVPath    = flag.String("community-csv", defaultCommunityCSV, "path to the 142-row verified community/open-source reference CSV")
	outDir              = flag.String("out", ".", "TileMCU project root")
	profileUnknown      int
)

func main() {
	flag.Parse()
	rows, err := readCSV(*csvPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gapgen:", err)
		os.Exit(1)
	}
	if len(rows) != 10000 {
		fmt.Fprintf(os.Stderr, "gapgen: expected 10000 rows, got %d\n", len(rows))
		os.Exit(1)
	}
	refs, err := loadGapRefs(*sdkCSVPath, *probCSVPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gapgen:", err)
		os.Exit(1)
	}
	sensorRefs, err := loadSensorRefs(*sensorFamilyCSVPath, *sensorModelCSVPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gapgen:", err)
		os.Exit(1)
	}
	partRefs, err := loadPartRefs(*sdkCSVPath, *partDescCSVPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gapgen:", err)
		os.Exit(1)
	}
	community, err := loadCommunityRefs(*communityCSVPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gapgen:", err)
		os.Exit(1)
	}

	var parts []partSpec
	var mods []moduleSpec
	sensorGroups := map[string][]row{}
	var sensorOrder []string

	for _, r := range rows {
		switch r.Domain {
		case "芯片", "元器件":
			p := makePart(r)
			fillPartRef(&p, partRefs)
			community.applyPart(&p)
			parts = append(parts, p)
		case "模组":
			m := makeModule(r)
			fillGapModuleRef(&m, refs)
			community.applyModule(&m)
			mods = append(mods, m)
		case "传感器":
			if _, ok := sensorGroups[r.Cat2]; !ok {
				sensorOrder = append(sensorOrder, r.Cat2)
			}
			sensorGroups[r.Cat2] = append(sensorGroups[r.Cat2], r)
		default:
			fmt.Fprintf(os.Stderr, "gapgen: unknown domain %q at row %s\n", r.Domain, r.Seq)
			os.Exit(1)
		}
	}
	var families []sensorFamily
	for i, cat2 := range sensorOrder {
		family := makeSensorFamily(cat2, sensorGroups[cat2], i+1, sensorRefs)
		community.applySensor(&family)
		families = append(families, family)
	}

	if err := writePartsTSV(filepath.Join(*outDir, "assets", "parts-gap.tsv"), parts); err != nil {
		fatal(err)
	}
	if err := writeJSON(filepath.Join(*outDir, "assets", "lazy", "gap_parts.json"), parts); err != nil {
		fatal(err)
	}
	if err := writeJSON(filepath.Join(*outDir, "assets", "lazy", "gap_modules.json"), mods); err != nil {
		fatal(err)
	}
	if err := writeJSON(filepath.Join(*outDir, "assets", "lazy", "gap_sensors.json"), families); err != nil {
		fatal(err)
	}
	reportStats(mods)
	reportRefStats(mods)
	reportSensorRefStats(families)
	reportPartRefStats(parts)
	communityStats(community, mods, families, parts)
	fmt.Printf("gapgen: parts=%d modules=%d sensorFamilies=%d sensors=%d genericProfileFallback=%d\n",
		len(parts), len(mods), len(families), 1500, profileUnknown)
}

// reportStats prints metadata coverage so regressions in chip/frequency/profile
// inference are visible immediately after a regeneration.
func reportStats(mods []moduleSpec) {
	chipEmpty, freqEmpty := 0, 0
	byProfile := map[string]int{}
	byIfaceProfile := map[string]int{}
	byChip := map[string]int{}
	for _, m := range mods {
		if m.Chip == "" {
			chipEmpty++
		} else {
			byChip[m.Chip]++
		}
		if m.Frequency == "" {
			freqEmpty++
		}
		byProfile[m.Profile]++
		byIfaceProfile[m.Category+"|"+m.Interface+"|"+m.Profile]++
	}
	fmt.Printf("gapgen: metadata chipEmpty=%d freqEmpty=%d of %d modules\n", chipEmpty, freqEmpty, len(mods))
	fmt.Printf("gapgen: profile distribution=")
	profiles := make([]string, 0, len(byProfile))
	for p := range byProfile {
		profiles = append(profiles, p)
	}
	sort.Strings(profiles)
	for _, p := range profiles {
		fmt.Printf("%s=%d ", p, byProfile[p])
	}
	fmt.Printf("\n")
	fmt.Printf("gapgen: (cat|iface|profile) distribution=\n")
	keys := make([]string, 0, len(byIfaceProfile))
	for k := range byIfaceProfile {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-40s %d\n", k, byIfaceProfile[k])
	}
	fmt.Printf("gapgen: top chips=")
	type cv struct {
		c string
		n int
	}
	var cvs []cv
	for c, n := range byChip {
		cvs = append(cvs, cv{c, n})
	}
	sort.Slice(cvs, func(i, j int) bool { return cvs[i].n > cvs[j].n })
	for i, x := range cvs {
		if i >= 12 {
			break
		}
		fmt.Printf("%s=%d ", x.c, x.n)
	}
	fmt.Printf("\n")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "gapgen:", err)
	os.Exit(1)
}

func readCSV(path string) ([]row, error) {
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
	header := recs[0][0]
	header = strings.TrimPrefix(header, "\ufeff")
	if header != "序号" {
		return nil, fmt.Errorf("unexpected CSV header: %q", header)
	}
	out := make([]row, 0, len(recs)-1)
	for i, rec := range recs[1:] {
		if len(rec) < 14 {
			return nil, fmt.Errorf("row %d has only %d columns", i+2, len(rec))
		}
		out = append(out, row{
			Seq: clean(rec[0]), Domain: clean(rec[1]), Cat1: clean(rec[2]), Cat2: clean(rec[3]),
			Name: clean(rec[4]), Vendor: clean(rec[5]), Package: clean(rec[6]), Iface: clean(rec[7]),
			Params: clean(rec[8]), Price: clean(rec[9]), Stock: clean(rec[10]),
			LCSC: clean(rec[11]), LibType: clean(rec[12]), Priority: clean(rec[13]),
		})
	}
	return out, nil
}

func clean(s string) string { return strings.TrimSpace(s) }

func toFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func toInt(s string) int {
	s = strings.ReplaceAll(s, ",", "")
	v, _ := strconv.Atoi(s)
	return v
}

func makePart(r row) partSpec {
	return partSpec{
		Name: r.Name, Domain: r.Domain, Category: r.Cat1, Subcategory: r.Cat2,
		Vendor:    normalizePartTextPlaceholder(r.Vendor, "待核实（厂商未记录）"),
		Package:   normalizePartTextPlaceholder(r.Package, "待核实（封装未记录）"),
		Interface: normalizePartInterface(r.Iface, r.Cat1, r.Cat2),
		KeyParams: normalizePartTextPlaceholder(r.Params, "待核实（参数未记录）"),
		PriceUSD:  toFloat(r.Price), Stock: toInt(r.Stock), LCSC: r.LCSC,
		Preferred: strings.EqualFold(r.LibType, "preferred"), Priority: r.Priority,
	}
}

func normalizePartTextPlaceholder(s, fallback string) string {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" || s == "--" {
		return fallback
	}
	return s
}

// normalizePartInterface converts the raw LCSC/JLC attribute blob in the
// 接口协议 column (for example "Interface=SPI", "Output Type=CMOS",
// "SPI/UART/RF") into a controlled interface vocabulary. It never guesses a
// digital bus for a part whose record did not state one: such rows fall back to
// an explicit non-bus class or "待核实（原始记录未标注接口）".
func normalizePartInterface(raw, cat1, cat2 string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "²", "2")
	s = strings.ReplaceAll(s, "接口类型=", "INTERFACE=")
	// Bus/protocol tokens in deterministic output order. Word-boundary matching
	// keeps "RFID" from being misread as "RF" and "CANTX" from being read as CAN.
	type busRule struct {
		label string
		words []string
	}
	rules := []busRule{
		{"SPI", []string{"SPI", "QSPI", "OSPI", "QPI"}},
		{"I2C", []string{"I2C", "IIC", "SMBUS"}},
		{"UART", []string{"UART", "USART"}},
		{"RS485", []string{"RS485", "RS-485"}},
		{"RS422", []string{"RS422", "RS-422"}},
		{"RS232", []string{"RS232", "RS-232"}},
		{"CAN", []string{"CAN", "CANFD", "CAN-FD"}},
		{"USB", []string{"USB"}},
		{"I2S", []string{"I2S"}},
		{"1-Wire", []string{"1-WIRE", "1WIRE", "ONE-WIRE", "ONEWIRE"}},
		{"SDIO", []string{"SDIO"}},
		{"Ethernet", []string{"ETHERNET", "MII", "RMII", "RGMII"}},
		{"PCIe", []string{"PCIE", "PCI-E"}},
		{"MIPI", []string{"MIPI"}},
		{"LVDS", []string{"LVDS"}},
		{"Parallel", []string{"PARALLEL"}},
		{"ADC", []string{"ADC"}},
		{"DAC", []string{"DAC"}},
		{"PWM", []string{"PWM"}},
		{"GPIO", []string{"GPIO"}},
		{"JTAG", []string{"JTAG"}},
		{"SWD", []string{"SWD"}},
		{"RF", []string{"RF"}},
		{"RSD", []string{"RSD"}},
	}
	var found []string
	for _, rule := range rules {
		for _, word := range rule.words {
			if containsASCIIWord(s, word) {
				found = append(found, rule.label)
				break
			}
		}
	}
	if len(found) > 0 {
		return strings.Join(found, "/")
	}

	if cat1 == "物理连接器" {
		return "物理连接器"
	}
	if cat1 == "连接器" {
		return "物理连接器"
	}
	switch cat1 {
	case "开关", "继电器":
		return "GPIO"
	case "分立器件", "二极管", "功率半导体":
		return "无总线（分立功率）"
	case "保护器件":
		return "无总线（保护）"
	case "滤波与磁性", "滤波与 EMI":
		return "无总线（滤波磁性）"
	case "射频元件":
		return "无总线（射频）"
	case "光电器件":
		return "无总线（光电）"
	case "音频与振动":
		if strings.Contains(cat2, "麦克风") {
			return "模拟"
		}
		if strings.Contains(cat2, "振动马达") {
			return "PWM"
		}
		return "PWM/模拟"
	case "无源器件":
		if strings.Contains(cat2, "晶体") || strings.Contains(cat2, "晶振") {
			return "无总线（时钟）"
		}
		return "无源"
	case "逻辑器件":
		return "GPIO"
	case "模拟信号链":
		return "模拟"
	case "数据采集":
		if strings.Contains(strings.ToUpper(cat2), "DAC") {
			return "DAC"
		}
		if strings.Contains(strings.ToUpper(cat2), "ADC") {
			return "ADC"
		}
		return "模拟"
	case "隔离芯片", "隔离与光耦":
		return "无总线（隔离）"
	case "电机驱动":
		return "GPIO/PWM"
	case "电源管理 PMIC":
		if strings.Contains(cat2, "复位") {
			return "无总线（电源复位）"
		}
		return "无总线（电源）"
	case "主控芯片":
		return "GPIO"
	}
	return "待核实（原始记录未标注接口）"
}

// containsASCIIWord reports whether word occurs in s with non-ASCII-alphanumeric
// boundaries on both sides, so Chinese text adjacent to a Latin token still matches.
func containsASCIIWord(s, word string) bool {
	if word == "" {
		return false
	}
	isWordByte := func(b byte) bool {
		return (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z')
	}
	from := 0
	for {
		idx := strings.Index(s[from:], word)
		if idx < 0 {
			return false
		}
		start := from + idx
		end := start + len(word)
		leftOK := start == 0 || !isWordByte(s[start-1])
		rightOK := end == len(s) || !isWordByte(s[end])
		if leftOK && rightOK {
			return true
		}
		from = start + 1
		if from >= len(s) {
			return false
		}
	}
}

// writePartsTSV writes an embed-friendly TSV. Tab/newline sanitization is only
// applied to free-text columns that never hold the model name; Name is verbatim.
func writePartsTSV(path string, parts []partSpec) error {
	var b strings.Builder
	b.WriteString("name\tdomain\tcategory\tsubcategory\tvendor\tpackage\tinterface\tkeyParams\tpriceUSD\tstock\tlcsc\tpreferred\tpriority\tofficialSdk\tofficialUrl\tdatasheet\tdriverDir\tusageNote\tneedsSdk\n")
	for _, p := range parts {
		b.WriteString(p.Name)
		b.WriteByte('\t')
		for _, field := range []string{
			p.Domain, p.Category, p.Subcategory, p.Vendor, p.Package,
			p.Interface, p.KeyParams,
		} {
			b.WriteString(tsvCell(field))
			b.WriteByte('\t')
		}
		b.WriteString(strconv.FormatFloat(p.PriceUSD, 'f', -1, 64))
		b.WriteByte('\t')
		b.WriteString(strconv.Itoa(p.Stock))
		b.WriteByte('\t')
		b.WriteString(tsvCell(p.LCSC))
		b.WriteByte('\t')
		if p.Preferred {
			b.WriteString("1")
		} else {
			b.WriteString("0")
		}
		b.WriteByte('\t')
		for _, field := range []string{
			tsvCell(p.Priority), tsvCell(p.OfficialSDK), tsvCell(p.OfficialURL),
			tsvCell(p.Datasheet), tsvCell(p.DriverDir), tsvCell(p.UsageNote),
		} {
			b.WriteString(field)
			b.WriteByte('\t')
		}
		if p.NeedsSDK {
			b.WriteString("1")
		} else {
			b.WriteString("0")
		}
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0644)
}

func tsvCell(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.ReplaceAll(s, "\t", " ")
}

// rawInterfaceTokens collects every whitespace/comma/slash/paren-delimited token
// found in the CSV 接口协议 column (e.g. "UART、SPI, I2C", "Interface Type=SPI",
// "Output interface=CAN Interface", "UART/SPI/RF"). It also inspects the boolean
// "Interface Type=..." key/value syntax but keeps every token so callers can
// decide SPI > I2C > UART precedence.
func rawInterfaceTokens(raw string) map[string]bool {
	toks := map[string]bool{}
	addTok := func(t string) {
		u := strings.ToUpper(strings.TrimSpace(t))
		if u == "" {
			return
		}
		switch {
		case strings.Contains(u, "UART"), strings.Contains(u, "TTL"), strings.Contains(u, "RS232"),
			strings.Contains(u, "RS485"), strings.Contains(u, "RS-485"):
			toks["UART"] = true
		case strings.Contains(u, "CAN"):
			toks["CAN"] = true
		case strings.Contains(u, "SDIO"):
			toks["SDIO"] = true
		case strings.Contains(u, "I2C"), strings.Contains(u, "IIC"):
			toks["I2C"] = true
		case strings.Contains(u, "I2S"):
			toks["I2S"] = true
		case strings.Contains(u, "SPI"):
			toks["SPI"] = true
		case strings.Contains(u, "USB"):
			toks["USB"] = true
		case strings.Contains(u, "GPIO"), strings.Contains(u, "PWM"), strings.Contains(u, "ADC"),
			strings.Contains(u, "DAC"):
			toks["GPIO"] = true
		case strings.Contains(u, "RF"):
			toks["RF"] = true
		case strings.Contains(u, "PCIE"):
			toks["PCIE"] = true
		}
	}
	if raw == "" || raw == "-" {
		return toks
	}
	// Strip key= prefixes ("Interface Type=SPI", "Output interface=CAN Interface",
	// "Output Port=UART(TTL)") so the value tokens are classified.
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == '/' }) {
		seg := clean(part)
		if idx := strings.Index(seg, "="); idx >= 0 {
			seg = seg[idx+1:]
		}
		for _, tok := range strings.FieldsFunc(seg, func(r rune) bool {
			return r == '、' || r == ',' || r == '，' || r == '/' || r == ' ' || r == '(' || r == ')'
		}) {
			addTok(tok)
		}
	}
	return toks
}

// splitToInterface derives the primary physical interface for electrical/module
// entries from the 接口协议 column. SPI > I2C > UART precedence; pure power/display
// entries with no serial semantics collapse to GPIO.
func splitToInterface(raw string, cat2 string) string {
	toks := rawInterfaceTokens(raw)
	if toks["SPI"] {
		return "SPI"
	}
	if toks["I2C"] {
		return "I2C"
	}
	if toks["UART"] {
		return "UART"
	}
	if toks["CAN"] {
		return "CAN"
	}
	if toks["SDIO"] {
		return "SDIO"
	}
	if toks["USB"] {
		return "USB"
	}
	if toks["GPIO"] {
		return "GPIO"
	}
	// Fall back by category when the interface column carries no explicit bus.
	switch cat2 {
	case "散热风扇", "LED 数码管", "LED 点阵", "隔离电源模块", "DC-DC 电源模块",
		"AC-DC 电源模块", "电源模块/开关电源":
		return "GPIO"
	}
	return ""
}

// inferChip extracts a plausible chip family from the model name and the
// 关键参数 column. Rules are ordered most-specific first. Returns "" when the
// family cannot be determined confidently.
func inferChip(name, params string) string {
	hay := strings.ToUpper(name + " " + params)
	type rule struct {
		needle string
		chip   string
	}
	// Newest / longest tokens first so e.g. SX1268 wins over SX12.
	rules := []rule{
		{"SX1268", "SX1268"}, {"SX1262", "SX1262"}, {"SX1261", "SX1261"}, {"LLCC68", "LLCC68"},
		{"SX1278", "SX1278"}, {"SX1276", "SX1276"}, {"SX1272", "SX1272"},
		{"SX1280", "SX1280"}, {"SX1281", "SX1281"},
		{"LORA1278", "SX1278"}, {"LORA1276", "SX1276"}, {"LORA1262", "SX1262"}, {"LORA1268", "SX1268"},
		{"RA-01SC", "SX1262"}, {"RA-01SH", "SX1262"}, {"RA-01S", "SX1268"},
		{"RA-02", "SX1278"}, {"RA-01", "SX1278"}, {"RA-08", "ASR6601"},
		{"E28-2G4", "SX1280"},
		{"E22-", "SX1262"}, {"E220-", "SX1262"}, {"E32-", "SX1278"}, {"E80-", "SX1262"},
		{"E48-", "SX1262"}, {"E49-", "SX1262"}, {"E62-", "SX1262"}, {"E77-", "SX1278"},
		{"E78-", "SX1262"}, {"E79", "SX1262"}, {"E01", "nRF24L01"}, {"E07", "LLCC68"},
		{"E19-", "LLCC68"},
		{"SI4463", "Si4463"}, {"SI4464", "Si4464"}, {"SI4461", "Si4461"}, {"SI4460", "Si4460"},
		{"SI4438", "Si4438"}, {"SI4432", "Si4432"},
		{"PAN3029", "PAN3029"}, {"PAN3031", "PAN3031"}, {"PAN3060", "PAN3060"}, {"PAN3120", "PAN3120"},
		// HJ-P30xx_* 型号名（型号串不带完整 PANxxx，仅在 "HJ-P3029"/"HJ-P3060" 里出现
		// P3029/P3060）——补上精确芯片，使 profile/驱动体芯片名可辨识（PAN3029x/PAN3060）。
		{"HJ-P3029", "PAN3029"}, {"HJ-P3031", "PAN3031"}, {"HJ-P3060", "PAN3060"}, {"HJ-P3120", "PAN3120"},
		{"SI24R1", "SI24R1"}, {"CMT2300", "CMT2300"}, {"CMT2110", "CMT2110"}, {"CMT2150", "CMT2150"},
		{"CMT2219", "CMT2219"}, {"CMT2250", "CMT2250"},
		{"CC1101", "CC1101"}, {"CC1100", "CC1100"}, {"CC1120", "CC1120"}, {"CC1200", "CC1200"},
		{"CC1310", "CC1310"}, {"CC2500", "CC2500"}, {"CC2530", "CC2530"}, {"CC2640", "CC2640"},
		{"CC3235", "CC3235"},
		{"RFM69", "RFM69"}, {"RFM95", "SX1276"}, {"RFM96", "SX1278"}, {"RFM97", "SX1276"}, {"RFM98", "SX1278"},
		{"SX1231", "SX1231"},
		{"NRF24", "nRF24L01"}, {"RF2401", "nRF24L01"}, {"RF24", "nRF24L01"},
		{"NRF52", "nRF52"}, {"NRF5340", "nRF5340"}, {"NRF52840", "nRF52840"}, {"NRF52833", "nRF52833"},
		{"NRF52832", "nRF52832"}, {"NRF52810", "nRF52810"}, {"NRF9151", "nRF9151"},
		{"ESP32-C6", "ESP32-C6"}, {"ESP32-C5", "ESP32-C5"}, {"ESP32-C3", "ESP32-C3"},
		{"ESP32-S3", "ESP32-S3"}, {"ESP32-S2", "ESP32-S2"}, {"ESP32-H2", "ESP32-H2"},
		{"ESP32", "ESP32"}, {"ESP8266", "ESP8266"}, {"ESP8684", "ESP8684"},
		{"ESPC6", "ESP32-C6"}, {"ESPC5", "ESP32-C5"}, {"ESPC3", "ESP32-C3"}, {"ESPC2", "ESP32-C2"},
		{"ESPS3", "ESP32-S3"},
		{"WB3S", "BK7231"}, {"CB3S", "BK7231"}, {"CB3L", "BK7231"}, {"WB2", "BK7231"},
		{"BL602", "BL602"}, {"BL616", "BL616"}, {"BL618", "BL618"},
		{"EC800", "EC800"}, {"EC801", "EC800"}, {"EC600", "EC600"}, {"EC200", "EC200"},
		{"EC20C", "EC20"}, {"EC25", "EC25"}, {"EG916", "EG916"}, {"EG915", "EG915"},
		{"EG912", "EG912"}, {"EG810", "EG810"}, {"EG800", "EG800"}, {"EG21", "EG21"},
		{"EG25", "EG25"}, {"BC660", "BC660"}, {"BC805", "BC805"}, {"BC28", "BC28"}, {"BG95", "BG95"},
		{"BG77", "BG77"}, {"ML307", "ML307"}, {"MN316", "MN316"}, {"NT21", "NT21"}, {"NT26", "NT26"},
		{"SIM800", "SIM800"}, {"SIM7600", "SIM7600"}, {"SIM7070", "SIM7070"}, {"SIM7080", "SIM7080"},
		{"SIM7670", "SIM7670"}, {"SIM68", "SIM68"}, {"A7670", "A7670"}, {"A7680", "A7680"}, {"A7682", "A7682"},
		{"A7600", "A7600"}, {"A7676", "A7670"}, {"MC20", "MC20"}, {"MC60", "MC60"}, {"Y7025", "Y7025"},
		{"WH-GM5", "WH-GM5"}, {"WH-LTE", "WH-LTE"},
		{"JN5161", "JN5161"}, {"JN5168", "JN5168"}, {"JN5169", "JN5169"}, {"JN5189", "JN5189"},
		{"EFR32MG21", "EFR32MG21"}, {"EFR32MG12", "EFR32MG12"}, {"EFR32MG13", "EFR32MG13"},
		{"EFR32MG1", "EFR32MG1"}, {"EFR32MG24", "EFR32MG24"},
		{"TLSR8258", "TLSR8258"}, {"TLSR8250", "TLSR8250"}, {"TLSR8253", "TLSR8253"}, {"TLSR8232", "TLSR8232"},
		{"DA14531", "DA14531"}, {"DA14585", "DA14585"}, {"DA14695", "DA14695"},
		{"PHY6222", "PHY6222"}, {"PHY6252", "PHY6252"}, {"GR5513", "GR5513"}, {"ST17H66", "ST17H66"},
		{"RF-BM-2652", "CC2652"}, {"CC2652", "CC2652"}, {"CC2640", "CC2640"},
		{"MCP2515", "MCP2515"}, {"W5500", "W5500"}, {"W5100S", "W5100S"}, {"W6100", "W6100"},
		{"DP1435", "DP1435"}, {"DP6100", "DP6100"}, {"DP9700", "DP9700"}, {"DP9900", "DP9900"},
		{"CH340", "CH340"}, {"CH343", "CH343"}, {"CP2102", "CP2102"},
		{"FT232", "FT232"}, {"PL2303", "PL2303"},
		{"WIZ850", "W5500"},
		{"NEO-F9P", "NEO-F9P"}, {"ZED-F9P", "ZED-F9P"}, {"NEO-M9N", "NEO-M9N"},
		{"NEO-F10N", "NEO-F10N"}, {"MAX-M10", "MAX-M10"}, {"MAX-M8", "MAX-M8"}, {"MAX-F10", "MAX-F10"},
		{"SAM-M10Q", "SAM-M10Q"}, {"SAM-M8Q", "SAM-M8Q"}, {"NEO-M8", "NEO-M8"},
		{"UM980", "UM980"}, {"LC29H", "LC29H"},
		{"L76K", "L76K"}, {"L76L", "L76L"}, {"L86", "L86"}, {"L96", "L96"}, {"L80", "L80"},
		{"ATGM336H", "ATGM336H"}, {"ATGM332D", "ATGM332D"}, {"LC86", "LC86"}, {"LC79", "LC79"}, {"LC76", "LC76"},
		{"AT9880", "AT9880"}, {"M210", "M210"}, {"Y7080", "Y7080"},
		{"PN532", "PN532"}, {"MFRC522", "MFRC522"}, {"RC522", "MFRC522"},
		{"NFC-P2P", "PN532"},
		{"A7682E", "A7682E"},
		{"AN1312", "AN1312"}, {"FGH100", "FGH100"},
	}
	for _, r := range rules {
		if r.chip == "" {
			continue
		}
		// Short tokens (<=5 chars) require a left word boundary so a substring
		// such as "MC20" inside "RMC20452T" cannot misclassify a 2.4GHz RF part,
		// while genuine family prefixes (EC800 -> EC800MCNGB) still match because
		// that boundary is the token's own start.
		if len(r.needle) <= 5 {
			if !hasLeftToken(hay, r.needle) {
				continue
			}
		} else if !strings.Contains(hay, r.needle) {
			continue
		}
		return r.chip
	}
	// Fall back to structured "Utilized IC / Part" / "Chip:" fields which often
	// name the exact silicon even when the model name is an opaque vendor code.
	upper := strings.ToUpper(params)
	for _, key := range []string{"UTILIZED IC / PART", "UTILIZED IC", "IC / PART", "CHIP:", "芯片:"} {
		if idx := strings.Index(upper, key); idx >= 0 {
			val := params[idx+len(key):]
			if i := strings.IndexAny(val, ":：;；,，"); i == 0 {
				val = val[1:]
			}
			val = strings.TrimLeft(val, ":： ")
			if i := strings.IndexAny(val, ";；,，、"); i >= 0 {
				val = val[:i]
			}
			val = strings.TrimSpace(val)
			if val != "" && len(val) <= 24 && !strings.EqualFold(val, "Chip") {
				return val
			}
		}
	}
	return ""
}

// containsToken reports whether needle occurs in upper-case hay bounded on both
// sides by non-alphanumeric characters (or string edges). Used only where a
// following character is expected (e.g. enumerating a space/comma separated
// Structured "Utilized IC" field), never for family-prefix model codes.
func containsToken(hay, needle string) bool {
	for off := 0; off < len(hay); {
		idx := strings.Index(hay[off:], needle)
		if idx < 0 {
			return false
		}
		start := off + idx
		end := start + len(needle)
		leftOK := start == 0 || !isAlnumByte(hay[start-1])
		rightOK := end == len(hay) || !isAlnumByte(hay[end])
		if leftOK && rightOK {
			return true
		}
		off = start + 1
	}
	return false
}

// hasLeftToken reports whether needle occurs in upper-case hay with a
// non-alphanumeric character (or string start) immediately before it. The
// trailing side is intentionally open so family-prefix model codes still match
// their longer part numbers (EC800 -> EC800MCNGB). This is exactly what rejects
// "MC20" embedded in "RMC20452T" (preceded by the letter 'R').
func hasLeftToken(hay, needle string) bool {
	for off := 0; off < len(hay); {
		idx := strings.Index(hay[off:], needle)
		if idx < 0 {
			return false
		}
		start := off + idx
		if start == 0 || !isAlnumByte(hay[start-1]) {
			return true
		}
		off = start + 1
	}
	return false
}

func isAlnumByte(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// inferFrequency extracts a band token (433 / 470 / 868 / 915 / 2.4G / 5G /
// NB-IoT / GNSS ...) from the model name and 关键参数.
func inferFrequency(name, params string) string {
	hay := strings.ToUpper(name + " " + params)
	// GNSS / NB-IoT / cellular shorthand.
	if strings.Contains(hay, "GNSS") || strings.Contains(hay, "GPS") || strings.Contains(hay, "BEIDOU") ||
		strings.Contains(hay, "GLONASS") || strings.Contains(hay, "1.57542GHZ") || strings.Contains(hay, "1.561098GHZ") ||
		strings.Contains(hay, "1.17645GHZ") {
		return "GNSS"
	}
	if strings.Contains(hay, "NB-IOT") || strings.Contains(hay, "NB IOT") {
		return "NB-IoT"
	}
	// Cellular band shorthand.
	if strings.Contains(hay, "LTE") || strings.Contains(hay, "CAT.1") || strings.Contains(hay, "CAT 1") ||
		strings.Contains(hay, "FDD") || strings.Contains(hay, "TDD-LTE") {
		return "LTE"
	}
	// 5G / Wi-Fi 5GHz.
	if strings.Contains(hay, "5GHZ") || strings.Contains(hay, "5G ") || strings.Contains(hay, "5G、") ||
		strings.Contains(hay, "5G频段") || strings.Contains(hay, "WIFI 5") {
		return "5G"
	}
	if strings.Contains(hay, "2.4GHZ") || strings.Contains(hay, "2.4G ") || strings.Contains(hay, "2.4G、") ||
		strings.Contains(hay, "2.4G_") || strings.Contains(hay, "2.484GHZ") || strings.Contains(hay, "2.483GHZ") ||
		strings.Contains(hay, "2G4") || strings.Contains(hay, "2400") || strings.Contains(hay, "240X") {
		return "2.4G"
	}
	// Sub-GHz sub-bands.
	for _, band := range []struct {
		tokens []string
		label  string
	}{
		{[]string{"915MHZ", "915M"}, "915"},
		{[]string{"868MHZ", "868M"}, "868"},
		{[]string{"490MHZ", "490M"}, "490"},
		{[]string{"470MHZ", "470M"}, "470"},
		{[]string{"433MHZ", "433M", "433"}, "433"},
		{[]string{"315MHZ", "315M"}, "315"},
		{[]string{"850MHZ", "850M"}, "850"},
		{[]string{"960MHZ", "960M"}, "960"},
	} {
		for _, t := range band.tokens {
			if strings.Contains(hay, t) {
				return band.label
			}
		}
	}
	return ""
}

// freqBandLabels maps a numeric band run (as it appears verbatim in a model name)
// to the Frequency label used across gap_modules.json. The model-name "900" stays
// "900" (the catalog never rewrites it to 915), and 2400 becomes "2.4G". 240 is
// deliberately absent: "S240N"-style codes are not confident 2.4GHz evidence, so
// those stay empty rather than being fabricated.
var freqBandLabels = map[string]string{
	"315": "315", "400": "400", "433": "433", "470": "470",
	"490": "490", "580": "580", "868": "868", "900": "900",
	"915": "915", "923": "923", "2400": "2.4G",
}

// chipSeriesNumberTokens are substrings that read like a frequency band
// (915/868/900/...) but are really silicon or part-series numbers. A model name
// containing one of these must never have its band inferred from those digits,
// or it would be pure fabrication: Nordic nRF9151, Quectel EG915/EG916/EG912,
// DP9900 wired modules, SK4400S, the TX-9005 bridge, and JC4020xx fans (whose
// "...-B868" is a part suffix, not a band).
var chipSeriesNumberTokens = []string{
	"NRF9151", "NRF915", "EG915", "EG916", "EG912",
	"DP9900", "SK4400", "TX-9005", "JC4020",
}

// isChipSeriesNumber reports whether the upper-cased model name embeds a chip or
// part-series number that must not be mistaken for a frequency band.
func isChipSeriesNumber(upperName string) bool {
	for _, tok := range chipSeriesNumberTokens {
		if strings.Contains(upperName, tok) {
			return true
		}
	}
	return false
}

// inferBandFromName extracts a frequency band from a model name ONLY when the
// digits sit in an unambiguous band position: directly after a "-", "_" or "("
// separator, at the very start of the name, or as the "<digits>S<band>..." family
// code of parts like VG3411S868N0S1. It never reads chip/part
// series numbers (nRF9151, EG915, DP9900, ...) and never invents a band from stray
// digits such as the 2401 in RF2401F20 or the 9151 in NRF9151. Callers restrict
// this to Category sub1g/lora and only when Frequency is still empty.
func inferBandFromName(name string) string {
	u := strings.ToUpper(strings.TrimSpace(name))
	if isChipSeriesNumber(u) {
		return ""
	}
	// Explicit 2.4GHz markers only (SI24R1PATR2.4S); never inferred from bare
	// "24"/"2401"/"24K6", which are series digits, not bands.
	if strings.Contains(u, "2.4G") || strings.Contains(u, "2.4S") {
		return "2.4G"
	}
	n := len(u)
	for i := 0; i < n; {
		if u[i] < '0' || u[i] > '9' {
			i++
			continue
		}
		j := i
		for j < n && u[j] >= '0' && u[j] <= '9' {
			j++
		}
		if label, ok := freqBandLabels[u[i:j]]; ok {
			var prev, prev2 byte
			if i > 0 {
				prev = u[i-1]
			}
			if i > 1 {
				prev2 = u[i-2]
			}
			explicitPos := i == 0 || prev == '-' || prev == '_' || prev == '('
			// <digits>S<band>... family-code field (e.g. VG3411S868N0S1,
			// VGdd79S915X0M2, VG6244S580X0M1): the S is immediately preceded by the
			// part-number digits, so a leading letter (e.g. "TS400") cannot trigger
			// it. The S240N style stays out because 240 is not a legal label.
			familyField := prev == 'S' && prev2 >= '0' && prev2 <= '9' && label != "2.4G"
			if explicitPos || familyField {
				return label
			}
		}
		i = j
	}
	return ""
}

// isLoRaChip reports whether a SPI chip is a Semtech LoRa transceiver that has a
// real 5-arg SPI driver under Category==lora (sx126x / sx127x). Used to promote
// mis-filed sub1g LoRa modules into the lora namespace so they reuse the existing
// register-level drivers instead of the generic gap_spi passthrough.
func isLoRaChip(chip string) bool {
	u := strings.ToUpper(chip)
	for _, c := range []string{"SX1262", "SX1268", "LLCC68", "SX1276", "SX1278", "SX1272", "SX1261"} {
		if strings.Contains(u, c) {
			return true
		}
	}
	return false
}

// inferRFFrequency is the final freq fill for sub1g / lora modules whose Frequency
// is still empty after the short-hand and chip-family passes. It only reads the
// model name (never the chip name and never free-text params) and only accepts
// digits in an explicit band position, so it stays honest: anything ambiguous is
// left empty rather than guessed.
func inferRFFrequency(name, cat string) string {
	if cat != "sub1g" && cat != "lora" {
		return ""
	}
	return inferBandFromName(name)
}

// inferChipFrequency fills an empty Frequency from the chip family's typical band
// ONLY when the model name (or 关键参数) explicitly names a band, or the chip has a
// single well-known band (CMT2300 default 433, CC2500 2.4G). Never invents bands.
func inferChipFrequency(name, params, chip, cat string) string {
	hay := strings.ToUpper(name + " " + params)
	switch strings.ToUpper(chip) {
	case "CC2500":
		return "2.4G" // TI CC2500 是 2400-2483.5MHz 2.4GHz 收发器
	case "CMT2300":
		// CMT2300A 覆盖 127MHz~1.02GHz；型号名/参数明确带频段才填，否则默认 433。
		for _, b := range []struct {
			tok, label string
		}{{"868", "868"}, {"915", "915"}, {"433", "433"}} {
			if strings.Contains(hay, b.tok) {
				return b.label
			}
		}
		return "433"
	case "PAN3029", "PAN3060", "PAN3031":
		for _, b := range []struct {
			tok, label string
		}{{"915", "915"}, {"868", "868"}, {"490", "490"}, {"433", "433"}} {
			if strings.Contains(hay, b.tok) {
				return b.label
			}
		}
		return ""
	case "SX1262", "SX1268", "LLCC68", "SX1276", "SX1278":
		// LoRa 模块型号常带频段（E48-433M20S / E49-400M20S / E07-900MM10S /
		// SX1262S915N0S1 等），仅在型号名明确含频段时填，不臆造。
		for _, b := range []struct {
			tok, label string
		}{{"915", "915"}, {"868", "868"}, {"490", "490"}, {"470", "470"}, {"433", "433"}, {"400", "400"}} {
			if strings.Contains(hay, b.tok) {
				return b.label
			}
		}
		return ""
	}
	return ""
}

// moduleCategory maps a CSV 二级分类 to the existing TileMCU module category
// namespace (so ModuleCategoryLabel / ModuleCapabilitySummary keep working) and
// returns the coarse category plus display name. Interface/Profile are derived
// separately in makeModule so the physical interface controls driver shape.
func moduleCategory(r row) (cat, catName string) {
	catName = r.Cat1 + " / " + r.Cat2
	switch r.Cat2 {
	case "Wi-Fi 模块":
		return "wifi", "WiFi AT（缺口目录）"
	case "LoRa 模块":
		return "lora", "LoRa（缺口目录）"
	case "蓝牙模块":
		return "ble", "蓝牙串口（缺口目录）"
	case "蜂窝 2G/3G/4G/5G 模块":
		return "cellular", "蜂窝模组（缺口目录）"
	case "GNSS 定位模块":
		return "gnss", "GNSS（缺口目录）"
	case "ZigBee 模块":
		return "zigbee", "Zigbee（缺口目录）"
	case "RFID 模块":
		return "nfc_rfid", "NFC / RFID（缺口目录）"
	case "RS485 总线模块", "CAN 总线模块", "RS232 总线模块", "USB 转换模块":
		return "wired_bus", "有线总线 / 接口（缺口目录）"
	case "以太网模块":
		return "wired_bus", "以太网模块（缺口目录）"
	case "射频模块":
		// The upstream CSV files some cellular modems under 射频模块; promote them
		// back to the cellular namespace here so they get the real AT modem driver.
		if isCellularModel(r.Name, r.Params) {
			return "cellular", "蜂窝模组（缺口目录）"
		}
		// Likewise promote Quectel LCxx / L96 GNSS modules filed under 射频模块.
		if isGNSSModel(r.Name, r.Params) {
			return "gnss", "GNSS（缺口目录）"
		}
		return "sub1g", "射频模组（缺口目录）"
	case "DC-DC 电源模块", "AC-DC 电源模块", "隔离电源模块", "电源模块/开关电源",
		"LED 数码管", "LCD 显示屏", "OLED 显示屏", "LED 点阵", "散热风扇":
		return "generic_at", catName
	}
	profileUnknown++
	return "generic_at", catName
}

// cellularFamilyTokens lists validated cellular modem family prefixes. Matching
// is anchored at the start of the model name (with word boundaries on short
// tokens) and only applied within the 射频模块 CSV bucket, so GNSS/Wi-Fi/BLE
// entries from the same vendors keep their own classification.
var cellularFamilyTokens = []string{
	"EC20", "EC25", "EC200", "EC600", "EC800", "EC801",
	"EG21", "EG25", "EG800", "EG810", "EG912", "EG915", "EG916",
	"RM500", "RM520", "RM530",
	"BG77", "BG95", "BG96", "BG770", "BC25", "BC28", "BC66", "BC95", "BC660", "BC805",
	"SIM7500", "SIM7600", "SIM7670", "SIM7070", "SIM7080", "SIM7090",
	"A7600", "A7670", "A7676", "A7680", "A7682",
	"Air724", "Air780", "Air810",
	"ML307", "MN316", "M8321", "NT21", "NT26",
	"MC20", "MC60", "WH-GM5", "WH-LTE", "Y7025", "FC41D", "EM05",
}

// isCellularModel reports whether a 射频模块 CSV row is actually a cellular
// modem. Check the model name first (anchored), then the "Utilized IC / Part"
// field with whole-token boundaries.
func isCellularModel(name, params string) bool {
	upperName := strings.TrimSpace(strings.ToUpper(name))
	upperParams := strings.ToUpper(params)
	for _, tok := range cellularFamilyTokens {
		if strings.HasPrefix(upperName, tok) {
			return true
		}
		if containsToken(upperParams, tok) {
			return true
		}
	}
	for _, key := range []string{"UTILIZED IC / PART", "UTILIZED IC", "IC / PART", "CHIP:", "芯片:"} {
		upper := strings.ToUpper(params)
		idx := strings.Index(upper, key)
		if idx < 0 {
			continue
		}
		val := strings.TrimSpace(params[idx+len(key):])
		if i := strings.IndexAny(val, ";；,，、"); i >= 0 {
			val = val[:i]
		}
		val = strings.TrimSpace(strings.TrimLeft(val, ":： "))
		val = strings.ToUpper(val)
		for _, tok := range cellularFamilyTokens {
			if strings.HasPrefix(val, tok) && (len(val) == len(tok) || !isAlnumByte(val[len(tok)])) {
				return true
			}
		}
	}
	return false
}

var gnssFamilyTokens = []string{
	"LC76", "LC79", "LC86", "L76K", "L76L", "L80", "L86", "L96",
	"NEO-", "ZED-", "SAM-", "MAX-M8", "MAX-M10", "MAX-F10", "ATGM",
}

// isGNSSModel reports whether a 射频模块 CSV row is actually a GNSS receiver.
func isGNSSModel(name, params string) bool {
	upper := strings.TrimSpace(strings.ToUpper(name))
	for _, tok := range gnssFamilyTokens {
		if strings.HasPrefix(upper, tok) {
			return true
		}
	}
	return strings.Contains(strings.ToUpper(params), "UTILIZED IC / PART") &&
		strings.Contains(strings.ToUpper(params), "GNSS")
}

// deriveProfile picks the driver profile for a gap module from its category,
// physical interface and inferred chip family. This is the authoritative mapping
// that keeps ModuleDriverHeader / codegen / block generation consistent and
// compile-safe: every profile here is one whose driver Init signature matches
// what codegen emits for the module's Interface.
func deriveProfile(cat, iface, chip, name, cat2 string) string {
	chipU := strings.ToUpper(chip)
	nameU := strings.ToUpper(name)
	_ = cat2
	switch cat {
	case "lora":
		if iface != "SPI" {
			return "none" // LoRa AT盘点暂不提供独立驱动（避免 LoRa 类 sleep 语义错配）
		}
		if strings.Contains(chipU, "LR1121") || strings.Contains(nameU, "LR1121") ||
			strings.Contains(nameU, "LORA1121") {
			return "lr1121"
		}
		if strings.Contains(chipU, "LR2021") || strings.Contains(nameU, "LR2021") ||
			strings.Contains(nameU, "LORA2021") {
			return "lr2021"
		}
		if strings.Contains(chipU, "PAN3029") || strings.Contains(nameU, "P3029") {
			return "pan3029"
		}
		if strings.Contains(chipU, "PAN3031") || strings.Contains(nameU, "P3031") {
			return "pan3031"
		}
		if strings.Contains(chipU, "PAN3060") || strings.Contains(nameU, "P3060") {
			return "pan3060"
		}
		if strings.Contains(chipU, "SX1278") || strings.Contains(chipU, "SX1276") ||
			strings.Contains(chipU, "SX1272") || strings.Contains(chipU, "RFM95") || strings.Contains(chipU, "RFM96") {
			return "sx127x"
		}
		if strings.Contains(chipU, "SX128") {
			return "sx128x"
		}
		if strings.Contains(chipU, "SX1262") || strings.Contains(chipU, "SX1268") ||
			strings.Contains(chipU, "SX1261") || strings.Contains(chipU, "LLCC68") {
			return "sx126x"
		}
		return "gap_spi"
	case "sub1g":
		if iface == "I2C" {
			return "none"
		}
		if iface != "SPI" {
			return "generic_at" // UART/AT 串口射频模组
		}
		switch {
		case strings.Contains(chipU, "SI446"), strings.Contains(chipU, "SI443"):
			return "si446x"
		case strings.Contains(chipU, "CC1101"), strings.Contains(chipU, "CC1100"):
			return "cc1101"
		case strings.Contains(chipU, "SX1231"), strings.Contains(chipU, "RFM69"):
			return "rfm69"
		case strings.Contains(chipU, "MCP2515"):
			return "mcp2515"
		case strings.Contains(chipU, "PAN3029"):
			return "pan3029"
		case strings.Contains(chipU, "PAN3031"):
			return "pan3031"
		case strings.Contains(chipU, "PAN3060"):
			return "pan3060"
		case strings.Contains(chipU, "PAN3120"):
			return "gap_spi"
		case strings.Contains(chipU, "CMT2300"):
			return "cmt2300"
		case strings.Contains(chipU, "CC2500"):
			return "cc2500"
		case strings.Contains(chipU, "NRF24L01"), strings.Contains(chipU, "SI24R1"):
			return "nrf24"
		}
		return "gap_spi"
	case "nfc_rfid":
		if iface == "I2C" {
			return "none"
		}
		if iface == "SPI" {
			return "gap_spi"
		}
		return "generic_at"
	case "wifi":
		return "wifi_at"
	case "ble":
		return "ble_at"
	case "cellular":
		return "modem_at"
	case "gnss":
		return "gnss"
	case "wired_bus":
		switch {
		case strings.Contains(chipU, "MCP2515"):
			return "mcp2515"
		case strings.Contains(chipU, "W5500"), strings.Contains(chipU, "W5100S"),
			strings.Contains(chipU, "W6100"):
			return "w5x00"
		}
		return "generic_at"
	}
	return "none"
}

func makeModule(r row) moduleSpec {
	cat, catName := moduleCategory(r)
	name := r.Name
	params := r.Params

	var iface string
	switch cat {
	case "wifi", "ble", "cellular", "gnss", "zigbee":
		iface = "UART"
	case "lora":
		if rawInterfaceTokens(r.Iface)["SPI"] || len(rawInterfaceTokens(r.Iface)) == 0 {
			iface = "SPI"
		} else {
			iface = "UART"
		}
	case "generic_at":
		iface = "GPIO" // 电源 / 显示 / 风扇等无串口语义
	case "wired_bus":
		chipHint := strings.ToUpper(inferChip(name, params))
		if strings.Contains(chipHint, "MCP2515") || strings.Contains(chipHint, "W5500") ||
			strings.Contains(chipHint, "W5100S") || strings.Contains(chipHint, "W6100") {
			iface = "SPI"
		} else {
			iface = "UART"
		}
	default: // sub1g / nfc_rfid
		iface = splitToInterface(r.Iface, r.Cat2)
		if iface == "" {
			iface = "UART"
		}
	}

	chip := inferChip(name, params)
	freq := inferFrequency(name, params)
	if freq == "" {
		switch cat {
		case "wifi", "ble", "zigbee":
			freq = "2.4G"
		case "gnss":
			freq = "GNSS"
		}
	}
	if freq == "" && chip != "" {
		freq = inferChipFrequency(name, params, chip, cat)
	}
	if freq == "" {
		freq = inferRFFrequency(name, cat)
	}
	// Never guess an undocumented chip or band. Mark the gap explicitly so the
	// catalog fields stay non-empty without fabricating hardware facts.
	if chip == "" {
		chip = "未公开（模组集成芯片）"
	}
	if freq == "" {
		if cat == "generic_at" || cat == "wired_bus" {
			freq = "不适用（非射频模组）"
		} else {
			freq = "未公开（模组厂未标注频段）"
		}
	}
	if iface == "SPI" && isLoRaChip(chip) {
		cat = "lora"
		catName = "LoRa（缺口目录）"
	}
	profile := deriveProfile(cat, iface, chip, name, r.Cat2)

	var aliases []string
	if cat == "lora" {
		aliases = append(aliases, "LoRa", "LoRa "+name)
	}
	summary := "缺口目录模组：" + r.Cat2 + " · " + name + " · " + r.Vendor
	if r.Package != "" {
		summary += " · " + r.Package
	}
	return moduleSpec{
		Name: name, Slug: moduleSlug(name), Vendor: r.Vendor, VendorEN: r.Vendor,
		Category: cat, CategoryName: catName, Interface: iface, Chip: chip,
		Profile: profile, Frequency: freq, DriverDir: "", Summary: summary,
		Aliases: aliases,
	}
}

// moduleSlug mirrors moduleSlug() in modules.go, plus a deterministic numeric
// suffix to guarantee C-identifier uniqueness across all 1000 new modules.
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
	s := strings.Trim(b.String(), "_")
	if s == "" {
		return "GapModule"
	}
	if s[0] >= '0' && s[0] <= '9' {
		s = "Gap_" + s
	}
	return s
}

// sensorFamilyDefault describes the honest default interface/bus of a gap
// sensor family, derived from the physical quantity of the vast majority of its
// models rather than from the first token of the CSV "接口协议" string (which is
// often the generic blanket "I2C/SPI/UART/ADC/GPIO" for passive analog devices).
// The bus/pin/addr values match componentDefaultInterface() in components.go so
// dropping a default component.init block generates a coherent ADC/GPIO/I2C/SPI
// init that agrees with tile_gap_family_base() in tilePlatformSource.
type sensorFamilyDefault struct {
	Interface string // canonical family interface (written to gap_sensors.json)
	Bus       string // DefaultBus
	Pin       string // DefaultPin
	Pin2      string // DefaultPin2
	Addr      string // DefaultAddr
}

var sensorFamilyDefaults = map[string]sensorFamilyDefault{
	// ===== 纯模拟量 (ADC1 / PA0) =====
	"gap_parts_s13": {"ADC", "ADC1", "PA0", "", "-"}, // 超声波收发器: 模拟回波
	"gap_parts_s25": {"ADC", "ADC1", "PA0", "", "-"}, // 光敏电阻 GL55xx: 纯模拟分压
	"gap_parts_s26": {"ADC", "ADC1", "PA0", "", "-"}, // NTC 热敏电阻: 纯模拟分压
	"gap_parts_s27": {"ADC", "ADC1", "PA0", "", "-"}, // PTC 热敏电阻: 纯模拟分压
	"gap_parts_s29": {"ADC", "ADC1", "PA0", "", "-"}, // 电流传感器 ACS712/CC69xx: 模拟霍尔输出
	"gap_parts_s30": {"ADC", "ADC1", "PA0", "", "-"}, // 线性霍尔 DRV5055: 模拟电压输出
	// ===== 数字开关 (GPIO 输入, 与 tile_gap_switch 一致) =====
	"gap_parts_s12": {"GPIO", "GPIO", "PA0", "", "-"}, // 振动: SW 系列滚珠/弹簧开关数字通断, 与 tile_gap_switch 读取一致(旧值 ADC1 自相矛盾)
	"gap_parts_s14": {"GPIO", "GPIO", "PA0", "", "-"}, // 人体感应 PIR/BISS0001: 数字触发
	"gap_parts_s21": {"GPIO", "GPIO", "PA0", "", "-"}, // 浮球液位开关: 通断数字量
	"gap_parts_s23": {"GPIO", "GPIO", "PA0", "", "-"}, // 触摸传感器 TTP/SC/PT: 触摸数字量
	"gap_parts_s28": {"GPIO", "GPIO", "PA0", "", "-"}, // 霍尔开关 SS/AH/DRV5032: 开关数字量
	// ===== 无单 ADC 可读 (仅占位, 需专用采集 SDK) =====
	"gap_parts_s17": {"none", "GPIO", "PA0", "", "-"}, // 图像传感器: MIPI/DVP/CCD 需专用采集 SDK, 单 ADC 读不出帧, 仅占位不采集
	// ===== 1-Wire 单总线 =====
	"gap_parts_s6": {"1-Wire", "GPIO", "PA0", "", "-"}, // 温度 DS18B20: 1-Wire 走 GPIO 引脚
	// ===== 混合族主接口 (按族内实际型号选数字总线) =====
	"gap_parts_s5":  {"I2C", "I2C1", "PB6", "PB7", "0x61"}, // PM2.5: 仅 SEN50/SEN63C (I2C/SPI 数字), 主接口 I2C
	"gap_parts_s19": {"I2C", "I2C1", "PB6", "PB7", "0x57"}, // 心率: MAX3010x/PPG I2C 为主
	"gap_parts_s20": {"SPI", "SPI1", "PA6", "", "-"},       // 光纤/激光: 编码 SPI 为主
	"gap_parts_s22": {"I2C", "I2C1", "PB6", "PB7", "0x40"}, // 气体流量: Sensirion SFM3xxx I2C
	"gap_parts_s24": {"I2C", "I2C1", "PB6", "PB7", "0x2A"}, // 专用(混合): LDC/VL53/TMF 等数字 I2C 为主, 与其它混合族(I2C)规则一致
	// ===== 数字总线 / 1-Wire (保留实际主总线) =====
	"gap_parts_s1":  {"I2C", "I2C1", "PB6", "PB7", "0x44"}, // 温湿度: SHT/HDC I2C 主接口
	"gap_parts_s2":  {"I2C", "I2C1", "PB6", "PB7", "0x3C"}, // 传感器模块(混合): I2C 主接口
	"gap_parts_s3":  {"I2C", "I2C1", "PB6", "PB7", "0x61"}, // 气体: SCD4x/SEN5x I2C 主接口
	"gap_parts_s4":  {"I2C", "I2C1", "PB6", "PB7", "0x58"}, // VOC: SGP40/SGP41 I2C
	"gap_parts_s7":  {"I2C", "I2C1", "PB6", "PB7", "0x76"}, // 压力: BMP/MS56/LPS I2C
	"gap_parts_s8":  {"I2C", "I2C1", "PB6", "PB7", "0x40"}, // 差压: Sensirion SDP8xx I2C
	"gap_parts_s9":  {"I2C", "I2C1", "PB6", "PB7", "0x23"}, // 环境光: BH1750/LTR I2C
	"gap_parts_s10": {"I2C", "I2C1", "PB6", "PB7", "0x68"}, // 加速度计: I2C 主接口 (可切 SPI)
	"gap_parts_s11": {"I2C", "I2C1", "PB6", "PB7", "0x29"}, // 位置: ToF/磁角度, I2C 主接口
	"gap_parts_s15": {"I2C", "I2C1", "PB6", "PB7", "0x2A"}, // 电容传感 IC: FDC/AD715x I2C
	"gap_parts_s16": {"I2C", "I2C1", "PB6", "PB7", "0x60"}, // 接近: VCNL/SX932x I2C
	"gap_parts_s18": {"SPI", "SPI1", "PA6", "", "-"},       // 力/称重: HX711/ADS1248 数字接口
	"gap_parts_s31": {"I2C", "I2C1", "PB6", "PB7", "0x3C"}, // 磁角度: 混合角度 IC, I2C 主接口
	"gap_parts_s32": {"I2C", "I2C1", "PB6", "PB7", "0x1E"}, // 3D 磁: TMAG5273/BMM I2C
}

// readSensorRefCSV reads one of the two validated sensor reference CSVs,
// returning the deduplicated per-family OfficialSDK / OfficialURL / UsageNote.
// Every row in a family carries the same family-level reference columns, so
// aggregating by 家族ID and keeping unique non-empty values never fabricates
// per-model data that the CSV does not provide.
func readSensorRefCSV(path string) (map[string]sensorRef, error) {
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
		return nil, fmt.Errorf("sensor ref CSV too short: %d rows", len(recs))
	}
	header := make(map[string]int, len(recs[0]))
	for i, h := range recs[0] {
		header[strings.TrimPrefix(strings.TrimSpace(h), "\ufeff")] = i
	}
	cols := []string{"家族ID", "建议补充官方SDK/资料", "官方链接1", "官方链接2", "调用/学习要点"}
	idx := map[string]int{}
	for _, c := range cols {
		i, ok := header[c]
		if !ok {
			return nil, fmt.Errorf("sensor ref CSV missing column %q", c)
		}
		idx[c] = i
	}
	out := map[string]sensorRef{}
	get := func(rec []string, col string) string {
		i := idx[col]
		if i >= len(rec) {
			return ""
		}
		return clean(rec[i])
	}
	for _, rec := range recs[1:] {
		id := get(rec, "家族ID")
		if id == "" {
			continue
		}
		ref := out[id]
		u1, u2 := get(rec, "官方链接1"), get(rec, "官方链接2")
		urls := []string{}
		for _, u := range []string{u1, u2} {
			if u != "" && !containsString(urls, u) {
				urls = append(urls, u)
			}
		}
		if sdk := get(rec, "建议补充官方SDK/资料"); sdk != "" && !strings.Contains(ref.OfficialSDK, sdk) {
			if ref.OfficialSDK != "" {
				ref.OfficialSDK += "；" + sdk
			} else {
				ref.OfficialSDK = sdk
			}
		}
		if url := strings.Join(urls, " ; "); url != "" {
			ref.OfficialURL = url
		}
		if note := get(rec, "调用/学习要点"); note != "" && !strings.Contains(ref.UsageNote, note) {
			if ref.UsageNote != "" {
				ref.UsageNote += "；" + note
			} else {
				ref.UsageNote = note
			}
		}
		out[id] = ref
	}
	return out, nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// loadSensorRefs merges the 32-family checklist with the 1501-model detail
// checklist, asserting both agree on 家族ID / column schema before use.
func loadSensorRefs(familyPath, modelPath string) (map[string]sensorRef, error) {
	fam, err := readSensorRefCSV(familyPath)
	if err != nil {
		return nil, err
	}
	models, err := readSensorRefCSV(modelPath)
	if err != nil {
		return nil, err
	}
	if len(fam) != 32 || len(models) != 32 {
		return nil, fmt.Errorf("sensor ref family count mismatch: family=%d model=%d, want 32", len(fam), len(models))
	}
	out := make(map[string]sensorRef, len(fam))
	for id, f := range fam {
		m, ok := models[id]
		if !ok {
			return nil, fmt.Errorf("sensor ref family %q missing from model detail CSV", id)
		}
		// Both CSVs carry identical family-level text; prefer the family summary
		// and fall back to the model detail if a field is ever empty.
		if m.OfficialSDK != "" && f.OfficialSDK == "" {
			f.OfficialSDK = m.OfficialSDK
		}
		if m.OfficialURL != "" && f.OfficialURL == "" {
			f.OfficialURL = m.OfficialURL
		}
		if m.UsageNote != "" && f.UsageNote == "" {
			f.UsageNote = m.UsageNote
		}
		out[id] = f
	}
	return out, nil
}

func reportSensorRefStats(families []sensorFamily) {
	sdk, url, usage := 0, 0, 0
	for _, f := range families {
		if f.OfficialSDK != "" {
			sdk++
		}
		if f.OfficialURL != "" {
			url++
		}
		if f.UsageNote != "" {
			usage++
		}
	}
	fmt.Printf("gapgen: sensor refs SDK=%d URL=%d UsageNote=%d of %d\n", sdk, url, usage, len(families))
}

func makeSensorFamily(cat2 string, items []row, idx int, refs map[string]sensorRef) sensorFamily {
	if len(items) == 1 {
		items = append(items, items[0])
	}
	models := make([]string, 0, len(items))
	ifaceSet := map[string]bool{}
	var ifaceOrder []string
	for _, r := range items {
		models = append(models, r.Name)
		iface := sensorIface(r)
		if iface != "" && !ifaceSet[iface] {
			ifaceSet[iface] = true
			ifaceOrder = append(ifaceOrder, iface)
		}
	}
	iface := "I2C / SPI / 模拟"
	if len(ifaceOrder) > 0 {
		iface = strings.Join(ifaceOrder, " / ")
	}
	id := "gap_parts_s" + strconv.Itoa(idx)
	def, ok := sensorFamilyDefaults[id]
	if ok {
		iface = def.Interface
	}
	ref := refs[id]
	ifaceHint := iface
	if def.Bus != "" {
		ifaceHint = def.Bus
	}
	summary := cat2 + " " + strconv.Itoa(len(items)) + " 款（" + ifaceHint + "）："
	if ref.UsageNote != "" {
		// Keep the summary practical without repeating the entire usage note.
		note := ref.UsageNote
		if i := strings.IndexAny(note, "；;"); i > 0 {
			note = note[:i]
		}
		summary += note
	} else if ref.OfficialSDK != "" {
		summary += "官方资料见 " + ref.OfficialSDK
	}
	summary += "；共 " + strconv.Itoa(len(items)) + " 款型号"
	canInit, canRead := true, true
	readChannels := "value / raw / temperature / humidity / pressure / distance / current / voltage"
	writeChannels := "value / on_off / angle / speed / color / text"
	if id == "gap_parts_s17" {
		// 图像传感器（MIPI/DVP/CCD）需要专用采集 SDK 与帧缓冲，当前 BSP
		// 仅保留目录占位、无法初始化或读取像素；不要对外宣称可读。
		canInit, canRead = false, false
		readChannels, writeChannels = "", ""
	}
	return sensorFamily{
		ID: id, Group: "缺口目录传感器 / " + cat2, Name: cat2 + "（缺口目录）",
		Interface: iface, Models: strings.Join(models, " / "),
		Summary:     summary,
		OfficialSDK: ref.OfficialSDK, OfficialURL: ref.OfficialURL, UsageNote: ref.UsageNote,
		CanInit: canInit, CanRead: canRead, CanWrite: false,
		DefaultBus: def.Bus, DefaultPin: def.Pin, DefaultPin2: def.Pin2, DefaultAddr: def.Addr,
		ReadChannels:  readChannels,
		WriteChannels: writeChannels,
	}
}

func sensorIface(r row) string {
	raw := strings.ToUpper(r.Iface)
	for _, tok := range []string{"I2C", "SPI", "UART", "1-WIRE", "SMBUS", "PWM", "ADC", "RS-485", "GPIO"} {
		if strings.Contains(raw, tok) {
			switch tok {
			case "1-WIRE":
				return "1-Wire"
			case "RS-485":
				return "RS485"
			default:
				return tok
			}
		}
	}
	return ""
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0644)
}

var _ = unicode.IsSpace
