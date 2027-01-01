// Command gapv3 builds the third real-device parts catalog batch (gap_parts_v3)
// from the live-enriched expansion ledger (D:\tilemcu-gap-catalog\ledger\expansion).
//
// It is deterministic and idempotent:
//
//	go run ./cmd/gapv3
//
// Inputs (read-only, live snapshot accessed 2026-12-28):
//   - N_EXPANSION/items.jsonl      live pcbparts/JLCPCB search+get_part results
//     for 12,060 real LCSC parts (fields/stock/price/keyParams/boundary).
//   - enriched_live.jsonl          per-LCSC live enrichment: specs map + actual
//     datasheet PDF link (LCSC-hosted / vendor PDF) + LCSC product page.
//   - raw_cat_*.jsonl              raw LCSC category attribute snapshot (specs).
//   - assets/lazy/gap_parts.json / gap_parts_v2.json (+ modules/sensors) are
//     read only to guarantee no duplicate model name with previous batches.
//
// Outputs:
//   - assets/lazy/gap_parts_v3.json   11,242 PartSpec rows (chips + components)
//   - assets/parts-gap-v3.tsv         byte-for-byte same rows, 23 columns
//   - notes/gap_v3_status.csv         per-model status ledger (10 columns)
//
// Honesty rules enforced here:
//   - Domain vocabulary is reused verbatim from the existing catalog (芯片/元器件).
//   - No parameter, address, register or SDK URL is invented; every row keeps the
//     LCSC/JLCPCB snapshot parameters and a verifiable datasheet/document entry.
//   - A chip gets needsSdk=true + driverStatus=blocked_unported unless the record
//     proves it is a non-programmable hardware peripheral. Nothing is marked as a
//     ported driver (no fake drivers).
package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	defaultItems    = `D:\tilemcu-gap-catalog\ledger\expansion\N_EXPANSION\items.jsonl`
	defaultEnriched = `D:\tilemcu-gap-catalog\ledger\expansion\enriched_live.jsonl`
	defaultRawGlob  = `D:\tilemcu-gap-catalog\ledger\expansion\raw_cat_*.jsonl`
	defaultLimit    = 11242

	// accessDate is the observation date of the LCSC/JLCPCB live snapshot and
	// of the curl verification recorded in officialUrl/officialDocStatus.
	accessDate = "2026-12-28"
)

// verifiedVendorDocs are the manufacturer-hosted datasheet PDFs whose URLs
// returned HTTP 200 (application/pdf) to `curl -sI` on 2026-12-28. Every other
// vendor-hosted URL falls back to the JLCPCB snapshot PDF mirror.
var verifiedVendorDocs = map[string]bool{
	"https://www.nxp.com/docs/en/data-sheet/BGA2869.pdf":                                 true,
	"https://www.nxp.com/docs/en/data-sheet/PCA82C251.pdf":                               true,
	"https://www.nxp.com/docs/en/data-sheet/TJA1043.pdf":                                 true,
	"https://www.nxp.com/docs/en/data-sheet/TJA1044.pdf":                                 true,
	"https://www.nxp.com/docs/en/data-sheet/TJA1057.pdf":                                 true,
	"https://www.nxp.com/docs/en/data-sheet/TJA1052I.pdf":                                true,
	"https://www.microcrystal.com/fileadmin/Media/Products/RTC/Datasheet/RV-8263-C8.pdf": true,
	"https://www.everlighteurope.com/custom/files/datasheets/DPC-0000014.pdf":            true,
	"https://www.ti.com.cn/cn/lit/ds/symlink/pga849.pdf":                                 true,
	"https://www.ti.com.cn/cn/lit/ds/symlink/tmux121.pdf?ts=1737423580644&ref_url=https%253A%252F%252Fwww.ti.com.cn%252Fsitesearch%252Fzh-cn%252Fdocs%252Funiversalsearch.tsp%253FlangPref%253Dzh-CN%2526nr%253D5%2526searchTerm%253DTMUX121NKGR": true,
}

type itemRow struct {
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
	OfficialSdk string  `json:"officialSdk"`
	OfficialURL string  `json:"officialUrl"`
	Datasheet   string  `json:"datasheet"`
	DriverDir   string  `json:"driverDir"`
	UsageNote   string  `json:"usageNote"`
	NeedsSDK    bool    `json:"needsSdk"`
	Type        string  `json:"type"`
	Boundary    string  `json:"boundary"`
}

type enrichedRow struct {
	LCSC        string            `json:"lcsc"`
	Model       string            `json:"model"`
	Category    string            `json:"category"`
	Subcategory string            `json:"subcategory"`
	Specs       map[string]string `json:"specs"`
	Datasheet   string            `json:"datasheet"`
	LCSCURL     string            `json:"lcsc_url"`
	Stock       int               `json:"stock"`
	Price       float64           `json:"price"`
	Preferred   bool              `json:"preferred"`
}

type rawRow struct {
	LCSC      string            `json:"lcsc"`
	Model     string            `json:"model"`
	Category  string            `json:"category"`
	Subcat    string            `json:"subcategory"`
	Specs     map[string]string `json:"specs"`
	Stock     int               `json:"stock"`
	Price     float64           `json:"price"`
	Preferred bool              `json:"preferred"`
}

// partV3 mirrors main.PartSpec field names/types/order with all triage fields
// always emitted (no omitempty) so JSON and TSV hold identical 23 columns.
type partV3 struct {
	Name              string  `json:"name"`
	Domain            string  `json:"domain"`
	Category          string  `json:"category"`
	Subcategory       string  `json:"subcategory"`
	Vendor            string  `json:"vendor"`
	Package           string  `json:"package"`
	Interface         string  `json:"interface"`
	KeyParams         string  `json:"keyParams"`
	PriceUSD          float64 `json:"priceUSD"`
	Stock             int     `json:"stock"`
	LCSC              string  `json:"lcsc"`
	Preferred         bool    `json:"preferred"`
	Priority          string  `json:"priority"`
	OfficialSDK       string  `json:"officialSdk"`
	OfficialURL       string  `json:"officialUrl"`
	Datasheet         string  `json:"datasheet"`
	DriverDir         string  `json:"driverDir"`
	UsageNote         string  `json:"usageNote"`
	NeedsSDK          bool    `json:"needsSdk"`
	TypeClass         string  `json:"typeClass"`
	DriverStatus      string  `json:"driverStatus"`
	BlockedReason     string  `json:"blockedReason"`
	OfficialDocStatus string  `json:"officialDocStatus"`
}

type candidate struct {
	item    itemRow
	specs   map[string]string
	dsURL   string
	dsKind  string
	page    string
	cnCat   string
	cnSub   string
	iface   string
	ifSrc   string
	needs   bool
	tier    int // 0 = explicit interface evidence, 1 = feature scan, 2 = class default, 3 = component rule
	specCnt int
}

var (
	flagItems    = flag.String("items", defaultItems, "N_EXPANSION/items.jsonl from the live expansion ledger")
	flagEnriched = flag.String("enriched", defaultEnriched, "enriched_live.jsonl (specs + datasheet link per LCSC)")
	flagRawGlob  = flag.String("raw-glob", defaultRawGlob, "raw_cat_*.jsonl glob for LCSC attribute specs")
	flagOut      = flag.String("out", ".", "TileMCU repository root")
	flagLimit    = flag.Int("limit", defaultLimit, "total rows to emit (clamped to 4000..6000)")
	flagStrict   = flag.Bool("strict", true, "fail if any category key has no Chinese classification mapping")
)

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gapv3:", err)
		os.Exit(1)
	}
}

func run() error {
	root := *flagOut
	limit := *flagLimit
	if limit < 4000 {
		limit = 4000
	}
	if limit > 11242 {
		limit = 11242
	}

	items, err := readItems(*flagItems)
	if err != nil {
		return err
	}
	enriched, err := readEnriched(*flagEnriched)
	if err != nil {
		return err
	}
	rawSpecs, err := readRawSpecs(*flagRawGlob)
	if err != nil {
		return err
	}
	existing := readExistingNames(root)

	// 1) Filter to parts-domain rows (芯片/元器件) that are not already in the
	// shipped batches and carry complete identity fields.
	var pool []itemRow
	seenName := map[string]bool{}
	seenLCSC := map[string]bool{}
	for _, it := range items {
		if it.Type != "有源芯片" && it.Type != "无源或无SDK器件" {
			continue
		}
		name := strings.TrimSpace(it.Name)
		lcsc := strings.TrimSpace(it.LCSC)
		if name == "" || lcsc == "" || strings.TrimSpace(it.Vendor) == "" ||
			strings.TrimSpace(it.Package) == "" || strings.TrimSpace(it.KeyParams) == "" {
			continue
		}
		key := strings.ToLower(name)
		if existing[key] || seenName[key] || seenLCSC[lcsc] {
			continue
		}
		seenName[key] = true
		seenLCSC[lcsc] = true
		it.Name, it.LCSC = name, lcsc
		pool = append(pool, it)
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i].Name < pool[j].Name })

	var chips, comps []*candidate
	missingMap := map[string]int{}
	for _, it := range pool {
		l1l2, ok := categoryMAP[it.Category+"\x00"+it.Subcategory]
		if !ok {
			if *flagStrict {
				missingMap[it.Category+" | "+it.Subcategory]++
				continue
			}
			l1l2 = [2]string{fallbackCategory(it.Category), it.Subcategory}
		}
		c := &candidate{item: it, cnCat: l1l2[0], cnSub: l1l2[1]}
		if e, ok := enriched[it.LCSC]; ok && len(e.Specs) > 0 {
			c.specs = e.Specs
		} else if e, ok := enriched[it.LCSC]; ok {
			c.specs = e.Specs
		}
		if len(c.specs) == 0 {
			c.specs = rawSpecs[it.LCSC]
		}
		c.specCnt = len(c.specs)
		c.page = "https://www.lcsc.com/product-detail/" + it.LCSC + ".html"
		// Datasheet entry: prefer a real PDF/datasheet link from the live
		// enrichment, else the JLCPCB snapshot PDF mirror bound in items.jsonl.
		if e, ok := enriched[it.LCSC]; ok {
			if u := strings.TrimSpace(e.Datasheet); isDocumentLink(u) {
				kind := kindOfDocURL(u)
				// A vendor-hosted link is only kept when it was curl-verified
				// (HTTP 200 application/pdf); otherwise use the mirror below.
				if kind != "原厂官方 PDF 链接" || verifiedVendorDocs[u] {
					c.dsURL, c.dsKind = u, kind
				}
			}
		}
		if c.dsURL == "" {
			if u := strings.TrimSpace(it.Datasheet); isDocumentLink(u) {
				c.dsURL, c.dsKind = u, kindOfDocURL(u)
			}
		}
		if it.Type == "有源芯片" {
			c.iface, c.ifSrc, c.tier = classifyChipInterface(c.specs, it.Category, it.Subcategory, c.cnSub)
			c.needs = chipNeedsSdk(c.iface, c.cnSub)
			chips = append(chips, c)
		} else {
			c.iface, c.ifSrc, c.tier = componentInterface(c.cnCat, c.cnSub), "类目规则", 3
			c.needs = false
			comps = append(comps, c)
		}
	}
	if len(missingMap) > 0 {
		keys := make([]string, 0, len(missingMap))
		for k := range missingMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return fmt.Errorf("unmapped LCSC category keys: %v", keys)
	}

	// 2) Select: all chips, plus components to reach the requested limit with
	// proportional per-category quotas (deterministic tie-breaking).
	remaining := limit - len(chips)
	if remaining < 0 {
		return fmt.Errorf("chips alone (%d) exceed limit %d", len(chips), limit)
	}
	selectedComps := selectComponents(comps, remaining)

	out := make([]partV3, 0, len(chips)+len(selectedComps))
	for _, c := range chips {
		out = append(out, buildPart(c))
	}
	for _, c := range selectedComps {
		if c.item.Type != "有源芯片" && c.item.Type != "无源或无SDK器件" {
			return fmt.Errorf("gapv3: non-parts type %q leaked into parts catalog: %s", c.item.Type, c.item.Name)
		}
		out = append(out, buildPart(c))
	}
	// Deterministic final ordering: domain (chips first), Chinese category,
	// subcategory, model name.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Domain != out[j].Domain {
			return out[i].Domain == "芯片"
		}
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		if out[i].Subcategory != out[j].Subcategory {
			return out[i].Subcategory < out[j].Subcategory
		}
		return out[i].Name < out[j].Name
	})

	if err := os.MkdirAll(filepath.Join(root, "assets", "lazy"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(root, "assets", "lazy", "gap_parts_v3.json"), out); err != nil {
		return err
	}
	if err := writeTSV(filepath.Join(root, "assets", "parts-gap-v3.tsv"), out); err != nil {
		return err
	}
	if err := writeStatusCSV(filepath.Join(root, "notes", "gap_v3_status.csv"), out); err != nil {
		return err
	}

	printStats(out)
	return nil
}

func fallbackCategory(en string) string {
	switch en {
	case "Resistors", "Capacitors", "Inductors, Coils, Chokes", "Crystals, Oscillators, Resonators":
		return "无源器件"
	case "Diodes":
		return "二极管"
	case "Transistors/Thyristors":
		return "分立器件"
	case "Circuit Protection":
		return "保护器件"
	case "Optoelectronics":
		return "光电器件"
	case "Switches":
		return "开关"
	case "Relays":
		return "继电器"
	case "Connectors", "Industrial control electrical":
		return "连接器"
	default:
		return "其他"
	}
}

// ---------- input readers ----------

func readItems(path string) ([]itemRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open items: %w", err)
	}
	defer f.Close()
	var out []itemRow
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r itemRow
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("parse items line: %w", err)
		}
		out = append(out, r)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func readEnriched(path string) (map[string]enrichedRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open enriched: %w", err)
	}
	defer f.Close()
	out := map[string]enrichedRow{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r enrichedRow
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("parse enriched line: %w", err)
		}
		if r.LCSC != "" {
			out[r.LCSC] = r
		}
	}
	return out, sc.Err()
}

func readRawSpecs(glob string) (map[string]map[string]string, error) {
	files, err := filepath.Glob(glob)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no raw_cat files match %q", glob)
	}
	sort.Strings(files)
	out := map[string]map[string]string{}
	for _, fp := range files {
		f, err := os.Open(fp)
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var r rawRow
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				f.Close()
				return nil, fmt.Errorf("parse %s: %w", fp, err)
			}
			if r.LCSC != "" && len(r.Specs) > 0 {
				if _, ok := out[r.LCSC]; !ok {
					out[r.LCSC] = r.Specs
				}
			}
		}
		ferr := sc.Err()
		f.Close()
		if ferr != nil {
			return nil, ferr
		}
	}
	return out, nil
}

func readExistingNames(root string) map[string]bool {
	names := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			names[s] = true
		}
	}
	for _, fn := range []string{"gap_parts.json", "gap_parts_v2.json"} {
		raw, err := os.ReadFile(filepath.Join(root, "assets", "lazy", fn))
		if err != nil {
			continue
		}
		var rows []struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &rows) == nil {
			for _, r := range rows {
				add(r.Name)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "assets", "lazy", "gap_modules.json"))
	if err == nil {
		var rows []struct {
			Name string `json:"Name"`
		}
		if json.Unmarshal(raw, &rows) == nil {
			for _, r := range rows {
				add(r.Name)
			}
		}
	}
	raw, err = os.ReadFile(filepath.Join(root, "assets", "lazy", "gap_sensors.json"))
	if err == nil {
		var rows []struct {
			Models string `json:"Models"`
		}
		if json.Unmarshal(raw, &rows) == nil {
			for _, r := range rows {
				for _, m := range strings.Split(r.Models, " / ") {
					add(m)
				}
			}
		}
	}
	return names
}

// ---------- datasheet link helpers ----------

func isDocumentLink(u string) bool {
	lu := strings.ToLower(strings.TrimSpace(u))
	if lu == "" {
		return false
	}
	if strings.Contains(lu, "/product-detail/") || strings.HasSuffix(lu, ".html") {
		return false
	}
	return strings.Contains(lu, ".pdf") || strings.Contains(lu, "/datasheet/") ||
		strings.Contains(lu, "controller=attachment") || strings.Contains(lu, "topics_file_download")
}

func kindOfDocURL(u string) string {
	lu := strings.ToLower(u)
	switch {
	case strings.Contains(lu, "pcbparts.dev/mcp/datasheet/"):
		return "JLCPCB 快照 PDF 镜像"
	case strings.Contains(lu, "lcsc.com/"):
		return "LCSC 托管 PDF 直链"
	default:
		return "原厂官方 PDF 链接"
	}
}

// ---------- interface classification ----------

const unknownIface = "待核实（原始记录未标注接口）"

type tokenRule struct {
	label string
	re    *regexp.Regexp
}

// tokenOrder is the deterministic output order of interface tokens.
var tokenOrder = []string{
	"I2C", "SPI", "UART", "CAN", "USB", "I2S", "1-Wire", "SDIO", "Ethernet",
	"RS485", "RS232", "RS422", "LVDS", "MIPI", "PCIe", "Parallel",
	"PWM", "GPIO", "JTAG", "SWD", "RSD", "HDQ",
}

var tokenRules = []tokenRule{
	{"I2C", regexp.MustCompile(`\bI2C\b|\bIIC\b|\bSMB[Uu]s\b`)},
	{"SPI", regexp.MustCompile(`\bSPI\b|\bQSPI\b|\bOSPI\b`)},
	{"UART", regexp.MustCompile(`\bUART\b|\bUSART\b`)},
	{"CAN", regexp.MustCompile(`\bCAN\b|\bCAN-?FD\b`)},
	{"USB", regexp.MustCompile(`\bUSB\b`)},
	{"I2S", regexp.MustCompile(`\bI2S\b`)},
	{"1-Wire", regexp.MustCompile(`\b1-?Wire\b|\bOne-?Wire\b`)},
	{"SDIO", regexp.MustCompile(`\bSDIO\b`)},
	{"Ethernet", regexp.MustCompile(`\bEthernet\b|\bMII\b|\bRMII\b|\bRGMII\b`)},
	{"RS485", regexp.MustCompile(`\bRS-?485\b`)},
	{"RS232", regexp.MustCompile(`\bRS-?232\b`)},
	{"RS422", regexp.MustCompile(`\bRS-?422\b`)},
	{"LVDS", regexp.MustCompile(`\bLVDS\b`)},
	{"MIPI", regexp.MustCompile(`\bMIPI\b`)},
	{"PCIe", regexp.MustCompile(`\bPCIe\b|\bPCI-E\b`)},
	{"Parallel", regexp.MustCompile(`\bParallel\b`)},
	{"JTAG", regexp.MustCompile(`\bJTAG\b`)},
	{"SWD", regexp.MustCompile(`\bSWD\b`)},
	{"RSD", regexp.MustCompile(`\bRSD\b`)},
	{"HDQ", regexp.MustCompile(`\bHDQ\b`)},
	{"PWM", regexp.MustCompile(`\bPWM\b`)},
	{"GPIO", regexp.MustCompile(`\bGPIO\b`)},
}

func scanTokens(text string) []string {
	set := map[string]bool{}
	for _, rule := range tokenRules {
		if rule.re.MatchString(text) {
			set[rule.label] = true
		}
	}
	return orderedTokens(set)
}

func orderedTokens(set map[string]bool) []string {
	var out []string
	for _, t := range tokenOrder {
		if set[t] {
			out = append(out, t)
		}
	}
	return out
}

func isAnalogSwitch(enSub string) bool {
	return enSub == "Analog Switches, Multiplexers" || enSub == "Analog Switches - Special Purpose"
}

// classifyChipInterface derives the host interface of a chip only from what the
// record states: explicit Interface attributes first, then uppercase protocol
// tokens found in the LCSC attribute text (excluding the unrelated
// "Reference Type = Parallel" field), then class-level non-bus control labels.
func classifyChipInterface(specs map[string]string, enCat, enSub, cnSub string) (iface, src string, tier int) {
	keys := make([]string, 0, len(specs))
	for k := range specs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	explicit := map[string]bool{}
	for _, k := range keys {
		kl := strings.ToLower(strings.TrimSpace(k))
		if !strings.Contains(kl, "interface") {
			continue
		}
		v := strings.TrimSpace(specs[k])
		if v == "" || v == "-" || v == "--" {
			continue
		}
		found := scanTokens(v)
		for _, t := range found {
			explicit[t] = true
		}
		if len(found) == 0 {
			vl := strings.ToLower(v)
			switch {
			case strings.Contains(vl, "serial port"):
				explicit["UART"] = true
			case strings.Contains(vl, "3-wire"):
				explicit["自定义串行"] = true
			case strings.Contains(vl, "differential output"):
				explicit["模拟"] = true
			case strings.EqualFold(strings.TrimSpace(v), "IO"):
				explicit["GPIO"] = true
			}
		}
	}
	if len(explicit) > 0 {
		toks := orderedTokens(explicit)
		if len(toks) > 0 {
			return strings.Join(toks, "/"), "接口属性", 0
		}
	}
	// Analog switch/multiplexer ICs are steered by logic control pins unless an
	// explicit register bus (e.g. I2C bus mux) was declared above.
	if isAnalogSwitch(enSub) {
		return "GPIO", "类目默认（模拟开关控制引脚）", 1
	}
	scan := map[string]bool{}
	for _, k := range keys {
		if strings.EqualFold(strings.TrimSpace(k), "Reference Type") {
			continue
		}
		for _, t := range scanTokens(specs[k]) {
			scan[t] = true
		}
	}
	if len(scan) > 0 {
		return strings.Join(orderedTokens(scan), "/"), "规格文本扫描", 1
	}
	if d, ok := chipInterfaceDefault(enCat, enSub); ok {
		return d, "类目默认", 2
	}
	return unknownIface, "未标注", 2
}

func chipInterfaceDefault(enCat, enSub string) (string, bool) {
	switch enCat {
	case "Power Management (PMIC)":
		if strings.Contains(enSub, "Surge Protection") {
			return "无总线（保护）", true
		}
		return "无总线（电源）", true
	case "Amplifiers/Comparators":
		return "模拟", true
	case "Logic":
		return "GPIO", true
	case "Silicon Carbide (SiC) Devices", "Gallium Nitride (GaN) Devices":
		return "无总线（分立功率）", true
	case "Optoisolators", "Signal Isolation Devices":
		return "无总线（隔离）", true
	case "RF and Wireless":
		switch enSub {
		case "Balun", "Duplexers", "RF Attenuators", "RF Detectors", "RF Directional Coupler",
			"RF Power Splitters / Combiners", "RF Mixers", "RF Amplifiers", "Low Noise Amplifiers (LNA) - RF":
			return "无总线（射频）", true
		}
	case "LED Drivers":
		if enSub == "LED Drivers" || enSub == "Lighting Drivers & Controllers" {
			return "PWM", true
		}
	case "Motor Driver ICs":
		if enSub == "Gate Drivers" || enSub == "Brushed DC Motor Drivers" {
			return "GPIO/PWM", true
		}
	case "Clock/Timing":
		if strings.Contains(enSub, "555") {
			return "无总线（时钟）", true
		}
	case "Interface":
		switch enSub {
		case "CAN Transceivers":
			return "CAN", true
		case "RS-485 / RS-422 ICs":
			return "UART/RS485", true
		case "RS232 ICs":
			return "UART/RS232", true
		case "USB Converters", "USB HUB Controllers":
			return "USB", true
		case "Ethernet Controllers", "Ethernet Transceivers", "Ethernet Switches":
			return "Ethernet", true
		}
	}
	return "", false
}

// componentInterface maps the existing catalog's non-bus component vocabulary.
func componentInterface(cnCat, cnSub string) string {
	isClock := strings.Contains(cnSub, "晶振") || strings.Contains(cnSub, "晶体") || strings.Contains(cnSub, "谐振器")
	isMagnetic := strings.Contains(cnSub, "电感") || strings.Contains(cnSub, "变压器") || strings.Contains(cnSub, "互感器")
	switch cnCat {
	case "开关", "继电器":
		return "GPIO"
	case "连接器":
		return "物理连接器"
	case "保护器件":
		return "无总线（保护）"
	case "分立器件", "二极管", "功率半导体":
		return "无总线（分立功率）"
	case "光电器件":
		return "无总线（光电）"
	case "滤波与磁性":
		return "无总线（滤波磁性）"
	case "音频与振动":
		if strings.Contains(cnSub, "麦克风") {
			return "模拟"
		}
		return "GPIO/PWM"
	case "无源器件":
		if isClock {
			return "无总线（时钟）"
		}
		if isMagnetic {
			return "无总线（滤波磁性）"
		}
		return "无源"
	}
	return "无源"
}

var realBusTokens = map[string]bool{
	"I2C": true, "SPI": true, "UART": true, "CAN": true, "USB": true, "I2S": true,
	"1-Wire": true, "SDIO": true, "Ethernet": true, "RS485": true, "RS232": true,
	"RS422": true, "LVDS": true, "MIPI": true, "PCIe": true, "JTAG": true,
	"SWD": true, "RSD": true, "HDQ": true,
}

// hardwarePassThrough families expose bus signals but have no MCU-visible
// configuration registers, so they never need an SDK/driver.
var hardwarePassThrough = map[string]bool{
	"电平转换器": true, "RS485 / RS422 收发器": true, "RS232 收发器": true,
	"CAN 收发器": true, "隔离 CAN/RS485/I2C/SPI": true, "数字隔离器": true,
	"隔离 DI/DO": true, "隔离放大器": true, "信号缓冲/中继/分配": true,
	"LVDS 接口": true, "模拟开关/多路复用器": true,
}

// intrinsicProgrammable families are register/bus programmable by definition;
// even without a bus token in the snapshot they stay blocked_unported until a
// real driver is ported (never guessed).
var intrinsicProgrammable = map[string]bool{
	"EEPROM": true, "NOR Flash": true, "NAND Flash": true, "FRAM": true,
	"SRAM": true, "SDRAM": true, "DDR SDRAM": true, "PSRAM": true, "eMMC": true,
	"字库芯片": true, "ADC 模数转换器": true, "DAC 数模转换器": true,
	"专用 ADC/DAC": true, "数字电位器": true, "模拟前端 AFE": true,
	"电能计量 IC": true, "直接数字合成 DDS": true, "触摸屏控制器": true,
	"实时时钟 RTC": true, "专用时钟/定时 IC": true, "时钟与数据恢复/重定时 CDR": true,
	"时钟发生器/PLL/频率合成": true, "LCD 驱动 IC": true, "OLED 驱动 IC": true,
	"数码管驱动 IC": true, "CAN 控制器": true, "I/O 扩展器": true,
	"以太网控制器": true, "以太网收发器/PHY": true, "以太网交换芯片": true,
	"USB Hub 控制器": true, "USB 转串口/桥接": true, "UART 接口": true,
	"专用接口 IC": true, "串行器/解串器 SerDes": true, "安全认证/加密 IC": true,
	"音频接口 IC": true, "RF 收发器 IC": true, "RFID 芯片": true,
	"RF 调制解调器": true, "RF 杂项 IC": true, "RF 开关": true,
	"微控制器 MCU/MPU/SoC": true, "CPLD / FPGA": true, "DSP / DSC": true,
}

func chipNeedsSdk(iface, cnSub string) bool {
	toks := map[string]bool{}
	for _, t := range strings.Split(iface, "/") {
		toks[strings.TrimSpace(t)] = true
	}
	if intrinsicProgrammable[cnSub] {
		return true
	}
	if cnSub == "模拟开关/多路复用器" && (toks["I2C"] || toks["SPI"]) {
		// I2C/SPI bus multiplexers such as PCA9545 have real registers.
		return true
	}
	hasBus := false
	for t := range toks {
		if realBusTokens[t] {
			hasBus = true
			break
		}
	}
	if hasBus && !hardwarePassThrough[cnSub] {
		return true
	}
	return false
}

// ---------- selection ----------

type compKey struct{ cat, sub string }

func selectComponents(comps []*candidate, quota int) []*candidate {
	if quota <= 0 {
		return nil
	}
	if quota >= len(comps) {
		return comps
	}
	bySub := map[string][]*candidate{}
	keyOf := func(c *candidate) string { return c.cnCat + "\x00" + c.cnSub }
	for _, c := range comps {
		k := keyOf(c)
		bySub[k] = append(bySub[k], c)
	}
	keys := make([]string, 0, len(bySub))
	total := 0
	for k := range bySub {
		keys = append(keys, k)
		total += len(bySub[k])
	}
	sort.Strings(keys)
	// Deterministic quality ordering inside each subcategory: preferred LCSC
	// hosted/vendor PDF first, then richer specs, then larger stock, then name.
	for _, k := range keys {
		list := bySub[k]
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			aReal := a.dsKind == "LCSC 托管 PDF 直链" || a.dsKind == "原厂/第三方 PDF 链接"
			bReal := b.dsKind == "LCSC 托管 PDF 直链" || b.dsKind == "原厂/第三方 PDF 链接"
			if aReal != bReal {
				return aReal
			}
			if a.specCnt != b.specCnt {
				return a.specCnt > b.specCnt
			}
			if a.item.Stock != b.item.Stock {
				return a.item.Stock > b.item.Stock
			}
			return a.item.Name < b.item.Name
		})
	}
	// Largest-remainder proportional quotas across the 67 component
	// subcategories so passives, discretes, connectors and switches are all
	// represented instead of letting one large subcategory crowd out others.
	type share struct {
		key  string
		base int
		rem  float64
	}
	shares := make([]share, 0, len(keys))
	used := 0
	for _, k := range keys {
		exact := float64(quota) * float64(len(bySub[k])) / float64(total)
		base := int(exact)
		if base > len(bySub[k]) {
			base = len(bySub[k])
		}
		shares = append(shares, share{k, base, exact - float64(base)})
		used += base
	}
	sort.SliceStable(shares, func(i, j int) bool {
		if shares[i].rem != shares[j].rem {
			return shares[i].rem > shares[j].rem
		}
		return shares[i].key < shares[j].key
	})
	left := quota - used
	for i := 0; left > 0 && i < len(shares); i++ {
		if shares[i].base < len(bySub[shares[i].key]) {
			shares[i].base++
			left--
		}
	}
	// Restore deterministic key order for output.
	sort.Slice(shares, func(i, j int) bool { return shares[i].key < shares[j].key })
	var out []*candidate
	for _, sh := range shares {
		if sh.base <= 0 {
			continue
		}
		out = append(out, bySub[sh.key][:sh.base]...)
	}
	return out
}

// ---------- field composition ----------

func buildPart(c *candidate) partV3 {
	p := partV3{
		Name:        c.item.Name,
		Domain:      domainOf(c.item.Type),
		Category:    c.cnCat,
		Subcategory: c.cnSub,
		Vendor:      strings.TrimSpace(c.item.Vendor),
		Package:     strings.TrimSpace(c.item.Package),
		Interface:   c.iface,
		KeyParams:   c.item.KeyParams,
		PriceUSD:    c.item.PriceUSD,
		Stock:       c.item.Stock,
		LCSC:        c.item.LCSC,
		Preferred:   c.item.Preferred,
		Priority:    "P1",
	}
	if p.Preferred {
		p.Priority = "P0"
	}
	if c.dsURL != "" {
		p.Datasheet = c.dsURL
	}
	if c.needs {
		p.NeedsSDK = true
		p.TypeClass = "有源芯片（需专用驱动）"
		p.DriverStatus = "blocked_unported"
		p.OfficialSDK = "未核对官方 SDK 寄存器实现（仅 LCSC/JLCPCB 参数快照）"
		p.DriverDir = "未移植（仅选型/库存，无专用驱动）"
		bind := docBindClause(c)
		p.OfficialDocStatus = bind + "；原厂官方 SDK/寄存器手册未取得（未移植）"
		missing := missingChecks(c.cnCat, c.cnSub)
		p.OfficialURL = officialURLText(c, p, "原厂官方《"+c.cnSub+"》数据手册中的"+missing+"章节，以及原厂 SDK/BSP 驱动源码文件名与版本（未取得、未逐份核对）")
		p.BlockedReason = fmt.Sprintf("blocked: %s（%s，%s，%s，%s）专用驱动未移植；%s；缺失=%s 原厂官方《%s》数据手册中的%s章节及原厂 SDK/BSP 驱动源码文件名与版本（未取得、未逐份核对）；缺少该型号初始化序列、寄存器/命令帧、时序/CRC 与错误返回核对，未接入 BSP 和代码生成链路",
			p.Name, p.Vendor, p.Interface, p.LCSC, p.Package, bind, p.Vendor, c.cnSub, missing)
	} else {
		p.NeedsSDK = false
		p.DriverStatus = "no_sdk_required"
		p.OfficialSDK = "不适用（无 MCU 可编程接口）"
		if p.Domain == "元器件" {
			p.TypeClass = "无源或无SDK器件"
			if strings.Contains(p.Category, "开关") || strings.Contains(p.Category, "继电器") || strings.Contains(p.Category, "连接器") {
				p.TypeClass = "无源或无SDK器件（机电/连接器）"
			}
			p.DriverDir = "无源/分立/机电/连接器（无需 MCU 驱动）"
		} else {
			p.TypeClass = "纯参数/外围芯片（无 MCU 寄存器接口）"
			p.DriverDir = "有源外围芯片（无需 MCU 寄存器驱动）"
		}
		p.BlockedReason = ""
		p.OfficialDocStatus = docBindClause(c) + "；无 MCU 寄存器驱动需求"
		p.OfficialURL = officialURLText(c, p, "无（不适用：无 MCU 可编程接口，无需原厂 SDK/寄存器表/AT 手册）")
	}
	p.UsageNote = usageNoteFor(p, c)
	return p
}

// officialURLText fills PartSpec.OfficialURL without fabricating a vendor URL:
// a curl-verified vendor-hosted PDF is used verbatim; every other row carries
// the explicit "no public vendor URL; source + missing material" statement
// required by the controller.
func officialURLText(c *candidate, p partV3, missing string) string {
	if p.Datasheet != "" && c.dsKind == "原厂官方 PDF 链接" {
		return p.Datasheet
	}
	src := p.Datasheet
	kind := c.dsKind
	if src == "" {
		src = c.page
		kind = "LCSC 商品/资料页（分销商页面）"
	}
	return "无原厂公开URL；已查证来源=" + src + "（" + kind + "，访问日期 " + accessDate + "）；缺失=" + missing
}

func domainOf(itemType string) string {
	if itemType == "有源芯片" {
		return "芯片"
	}
	return "元器件"
}

// docBindClause returns the v2-style datasheet binding phrase including URL.
func docBindClause(c *candidate) string {
	if c.dsURL == "" {
		return "未取得公开数据手册 PDF（仅有 LCSC 商品/资料页线索：" + c.page + "，访问日期 " + accessDate + "）"
	}
	kind := c.dsKind
	if kind == "原厂官方 PDF 链接" {
		kind = "原厂官方 PDF 链接，curl HEAD 200 application/pdf 核验"
	}
	return "数据手册 PDF 已绑定（" + kind + "）：" + c.dsURL + "（访问日期 " + accessDate + "）"
}

// missingChecks names the exact unverified official material for each part
// family. It never claims a register map or address that was not verified.
func missingChecks(cnCat, cnSub string) string {
	switch cnSub {
	case "EEPROM":
		return "写使能/页写/随机读命令帧、字地址宽度、ACK polling 与写周期时序（tWR）"
	case "NOR Flash":
		return "JEDEC ID/读/写使能/扇区擦除/页编程命令集、状态寄存器 WIP 位与擦写时序"
	case "字库芯片":
		return "字库索引/读取命令帧、字地址宽度与总线时序"
	case "RF 开关":
		return "射频通道控制真值表/控制引脚或寄存器映射、切换时序与适用频段"
	case "RF 收发器 IC":
		return "射频寄存器映射、频率/调制配置与 FIFO/中断状态时序"
	case "RFID 芯片":
		return "命令帧/寄存器映射、防冲突与存储区读写时序"
	case "实时时钟 RTC":
		return "BCD 时间寄存器映射、起振控制位、写保护与晶振负载"
	}
	switch cnCat {
	case "存储器":
		return "擦写/读取命令集、地址宽度、状态寄存器与写周期时序"
	case "数据采集":
		return "配置寄存器映射、基准/量程、转换时序与数据就绪标志"
	case "时钟与定时":
		return "分频/配置寄存器、锁定状态位与输出选择时序"
	case "接口芯片":
		return "寄存器映射/命令帧、地址与方向/速率配置、中断与错误标志"
	case "电源管理 PMIC":
		return "控制寄存器/协议状态机、默认 I2C 地址、充放电/PD 配置与保护标志时序"
	case "电机驱动":
		return "配置寄存器、电流/细分/使能参数与故障标志"
	case "显示与 LED 驱动":
		return "配置/显示数据寄存器、亮度/刷新时序"
	case "逻辑器件":
		return "控制/方向寄存器与配置时序"
	case "射频芯片":
		return "频率/增益配置寄存器、状态机与校准时序"
	case "模拟信号链":
		return "配置寄存器与转换时序"
	}
	return "初始化序列、寄存器/命令帧、时序/CRC 与错误返回"
}

func usageNoteFor(p partV3, c *candidate) string {
	var base string
	if p.DriverStatus == "blocked_unported" {
		base = "可编程接口芯片：仅完成 LCSC/JLCPCB 参数与型号登记；尚未逐份核对原厂数据手册中的寄存器/初始化序列/时序，不得生成猜测性驱动；使用前请按官方数据手册实现并补充协议测试。"
	} else if p.Domain == "元器件" {
		base = compUsageBase(p.Category, p.Subcategory)
		if b := strings.TrimSpace(c.item.Boundary); b != "" {
			base += " " + b
		}
	} else {
		base = chipUsageBase(p.Category, p.Subcategory)
	}
	note := base + " LCSC 商品/资料页（分销商页面，非原厂数据手册）：" + c.page
	if p.Datasheet != "" {
		note += "；第三方资料线索（仅选型参考，非原厂官方数据手册）：" + p.Datasheet + "（访问日期 " + accessDate + "）"
	}
	return note
}

func compUsageBase(cat, sub string) string {
	switch cat {
	case "无源器件":
		if strings.Contains(sub, "晶振") || strings.Contains(sub, "晶体") || strings.Contains(sub, "谐振器") {
			return "时钟器件：按数据手册负载电容、ESR、驱动电平选择并与 MCU OSC 引脚匹配；无需软件驱动。"
		}
		return "无源器件：按容值/阻值/感值、精度、耐压、温漂与封装选型并加入 BOM；无软件驱动。"
	case "开关":
		return "开关/编码器：机械触点或编码输出，MCU 直接 GPIO 读取（编码器可用外部中断/定时器解码），无需寄存器驱动。"
	case "继电器":
		return "机电/固态继电器：按线圈电压/触点容量/驱动电流设计驱动三极管或 MOSFET；MCU 用 GPIO/PWM 控制，无寄存器驱动。"
	case "连接器":
		return "连接器/卡座：按间距、针数、电流/耐压与封装选型，PCB 封装与结构配合使用；无可编程接口。"
	case "保护器件":
		return "保护器件：按关断电压/钳位电压/通流/结电容选型并靠近端口布置；无软件驱动。"
	case "分立器件", "二极管":
		return "分立/功率器件：按数据手册耐压、电流、导通损耗、导通压降与封装选型；无软件驱动。"
	case "光电器件":
		return "光电器件：按正向压降/电流/波长选型，MCU 通过限流电阻+GPIO/PWM 或恒流驱动控制；无寄存器驱动。"
	case "滤波与磁性":
		return "滤波与磁性器件：按阻抗@频率/额定电流/直流电阻与封装选型，靠近干扰源或接口布置；无软件驱动。"
	case "音频与振动":
		return "声学/振动器件：按额定电压/阻抗/驱动方式设计 MOS/三极管驱动或运放/MEMS 采集电路；无寄存器驱动。"
	case "射频元件":
		return "射频无源件：按频段、阻抗/驻波与接口选型，PCB 射频走线匹配；无需软件驱动。"
	}
	return "参数/封装/极性按数据手册；无主机侧寄存器驱动。"
}

func chipUsageBase(cat, sub string) string {
	switch cat {
	case "电源管理 PMIC":
		return "电源管理外围芯片：按数据手册 Vin/Vout/Iout、反馈电阻/电感/电容设计，MCU 仅按需接 EN/PG GPIO；无寄存器驱动。"
	case "模拟信号链":
		return "模拟信号链芯片：按数据手册增益/带宽/失调/噪声与供电设计外围阻容网络；MCU 仅通过 ADC/DAC/PWM/GPIO 引脚接入；无寄存器驱动。"
	case "逻辑器件":
		return "数字逻辑/电平接口芯片：硬件连线实现逻辑与电平转换，无需 MCU 寄存器驱动（必要时由 GPIO/PWM 控制）。"
	case "隔离与光耦", "隔离芯片":
		return "隔离/光耦/栅极驱动芯片：按数据手册偏置、去耦与隔离爬电距离设计，MCU 侧通过 PWM/GPIO 控制；无寄存器驱动。"
	case "功率半导体":
		return "分立/功率器件：按数据手册耐压、电流、导通损耗与栅极驱动要求选型；无软件驱动。"
	case "电机驱动":
		return "电机/线圈驱动芯片：MCU 通过 PWM、方向/使能/电流采样引脚控制，无寄存器驱动；按数据手册配置限流与续流器件。"
	case "时钟与定时":
		return "时钟/定时外围芯片：按数据手册外部元件/引脚设定；无通用 MCU 寄存器驱动。"
	case "显示与 LED 驱动":
		return "显示/LED 驱动外围芯片：按数据手册设定电流/亮度/PWM 调光；MCU 仅按需接 PWM/EN/GPIO；无寄存器驱动。"
	case "射频芯片":
		return "射频外围芯片：按数据手册频段/阻抗匹配与供电去耦设计，MCU 侧按需接 GPIO/控制引脚；无寄存器驱动。"
	case "数据采集":
		return "数据采集外围芯片：按数据手册模拟输入/基准/滤波设计；无寄存器驱动。"
	}
	return "硬件外围芯片：按数据手册电气参数与引脚连接使用，无 MCU 寄存器驱动。"
}

// ---------- writers ----------

func writeJSON(path string, parts []partV3) error {
	raw, err := json.MarshalIndent(parts, "", " ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}

var tsvHeader = []string{
	"name", "domain", "category", "subcategory", "vendor", "package", "interface",
	"keyParams", "priceUSD", "stock", "lcsc", "preferred", "priority",
	"officialSdk", "officialUrl", "datasheet", "driverDir", "usageNote", "needsSdk",
	"typeClass", "driverStatus", "blockedReason", "officialDocStatus",
}

func bool01(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func writeTSV(path string, parts []partV3) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Comma = '\t'
	if err := w.Write(tsvHeader); err != nil {
		return err
	}
	for _, p := range parts {
		row := []string{
			p.Name, p.Domain, p.Category, p.Subcategory, p.Vendor, p.Package,
			p.Interface, p.KeyParams, strconv.FormatFloat(p.PriceUSD, 'f', -1, 64),
			strconv.Itoa(p.Stock), p.LCSC, bool01(p.Preferred), p.Priority,
			p.OfficialSDK, p.OfficialURL, p.Datasheet, p.DriverDir, p.UsageNote,
			bool01(p.NeedsSDK), p.TypeClass, p.DriverStatus, p.BlockedReason,
			p.OfficialDocStatus,
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func writeStatusCSV(path string, parts []partV3) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.UseCRLF = false
	header := []string{"型号", "厂家", "类别", "类型判断", "接口", "默认总线/引脚/地址", "Profile/驱动目录", "状态", "官方资料URL", "确切阻塞原因"}
	if err := w.Write(header); err != nil {
		return err
	}
	for _, p := range parts {
		cat := p.Category + " / " + p.Subcategory
		if p.Domain == "元器件" {
			cat = "元器件 / " + cat
		} else {
			cat = "芯片 / " + cat
		}
		url := p.Datasheet
		if url == "" {
			url = "https://www.lcsc.com/product-detail/" + p.LCSC + ".html"
		}
		row := []string{
			p.Name, p.Vendor, cat, p.TypeClass, p.Interface,
			defaultBusPinAddr(p), p.DriverDir, p.DriverStatus, url, p.BlockedReason,
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func defaultBusPinAddr(p partV3) string {
	if p.DriverStatus != "blocked_unported" {
		return "-（无 MCU 寄存器接口）"
	}
	iface := p.Interface
	has := func(tok string) bool {
		for _, t := range strings.Split(iface, "/") {
			if strings.TrimSpace(t) == tok {
				return true
			}
		}
		return false
	}
	switch {
	case has("I2C"):
		return "I2C1 / PB6(SDA),PB7(SCL) / 地址待核实（以原厂数据手册为准）"
	case has("SPI"):
		return "SPI1 / PA6(CS),PA5(SCK),PA7(MOSI) / 地址以数据手册为准"
	case has("USB"):
		return "USB / PA11(DM),PA12(DP) / -"
	case has("UART") || has("RS485") || has("RS232") || has("RS422"):
		return "USART2 / PA2(TX),PA3(RX) / -"
	case has("CAN"):
		return "CAN / 由外置 CAN 收发器连接 / -"
	case has("1-Wire"):
		return "GPIO / PA0 / -"
	case has("I2S"):
		return "I2S1 / PA4(WS),PA5(CK),PA6(SD) / -"
	case has("PWM"):
		return "TIM3 / PA6 / -"
	case has("GPIO"):
		return "GPIO / PA0 / -"
	case has("自定义串行"):
		return "GPIO / PA0,PA1,PA2 / -"
	}
	return "待核实（接口未标注）/ - / -"
}

func printStats(parts []partV3) {
	var chips, comps, blocked, noSdk, pdfLCSC, pdfMirror, pdfVendor, noPDF int
	cats := map[string]int{}
	for _, p := range parts {
		if p.Domain == "芯片" {
			chips++
		} else {
			comps++
		}
		switch p.DriverStatus {
		case "blocked_unported":
			blocked++
		case "no_sdk_required":
			noSdk++
		}
		cats[p.Category]++
		switch {
		case p.Datasheet == "":
			noPDF++
		case strings.Contains(p.OfficialDocStatus, "LCSC 托管 PDF 直链"):
			pdfLCSC++
		case strings.Contains(p.OfficialDocStatus, "JLCPCB 快照 PDF 镜像"):
			pdfMirror++
		default:
			pdfVendor++
		}
	}
	fmt.Printf("gapv3: wrote %d parts (chips=%d components=%d) blocked_unported=%d no_sdk_required=%d\n",
		len(parts), chips, comps, blocked, noSdk)
	fmt.Printf("gapv3: datasheet LCSC-hosted=%d jlcpcb-mirror=%d vendor/other=%d none=%d\n",
		pdfLCSC, pdfMirror, pdfVendor, noPDF)
	keys := make([]string, 0, len(cats))
	for k := range cats {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-22s %d\n", k, cats[k])
	}
}
