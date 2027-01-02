package app

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// PartSpec describes one searchable part/material from the 10,000-row real
// device gap catalog. Non-MCU chips and passive/discrete components live here,
// never in the MCU-only chipCatalogEntry or the module/component drivers.
// classifyGapPart fills per-item triage fields without inventing evidence:
// only rows that actually need a programmable driver (NeedsSDK) are marked
// blocked_unported, and every blocked row names its exact model, vendor, bus,
// LCSC id and the missing official material. Rows that need no MCU register
// driver (passives/discretes/peripheral ICs) are marked no_sdk_required.
func classifyGapPart(p *PartSpec) {
	if p == nil || p.TypeClass != "" && p.DriverStatus != "" && p.OfficialDocStatus != "" {
		return
	}
	official := strings.TrimSpace(p.OfficialURL)
	lcscOnly := strings.HasPrefix(strings.ToLower(official), "https://www.lcsc.com/") ||
		strings.HasPrefix(strings.ToLower(official), "http://www.lcsc.com/")
	docHint := "仅有 LCSC 商品页线索（" + official + "），未取得原厂官方 DataSheet/SDK"
	if !lcscOnly && official != "" {
		docHint = "仅登记资料链接（" + official + "），尚未逐项核对原厂 SDK/寄存器序列"
	} else if !lcscOnly && strings.TrimSpace(p.LCSC) != "" {
		docHint = "仅有 LCSC 商品页线索（https://www.lcsc.com/product-detail/" + strings.TrimSpace(p.LCSC) + ".html），未取得原厂官方 DataSheet/SDK"
	}
	if strings.TrimSpace(p.Datasheet) != "" {
		docHint += "；已登记第三方 datasheet 线索 " + p.Datasheet
	}
	p.OfficialDocStatus = docHint
	switch {
	case p.Domain == "元器件":
		p.TypeClass = "无源或无SDK器件"
		if strings.Contains(p.Category, "开关") || strings.Contains(p.Category, "继电器") || strings.Contains(p.Category, "连接器") {
			p.TypeClass = "无源或无SDK器件（机电/连接器）"
		}
		p.DriverStatus = "no_sdk_required"
		p.BlockedReason = ""
	case p.NeedsSDK:
		if strings.Contains(p.Category, "主控") {
			p.TypeClass = "MCU/SoC（有源芯片）"
		} else {
			p.TypeClass = "有源芯片（需专用驱动）"
		}
		p.DriverStatus = "blocked_unported"
		iface := strings.TrimSpace(p.Interface)
		if iface == "" || strings.HasPrefix(iface, "待核实") {
			iface = "接口待核实（原始目录未标注总线）"
		}
		p.BlockedReason = fmt.Sprintf("blocked: %s（%s，%s，%s）专用驱动未移植；%s；缺少该型号原厂初始化序列、寄存器/命令帧、时序/CRC 与错误返回核对，未接入 BSP 和代码生成链路",
			p.Name, p.Vendor, iface, p.LCSC, docHint)
	default:
		p.TypeClass = "纯参数/外围芯片（无 MCU 寄存器接口）"
		p.DriverStatus = "no_sdk_required"
		p.BlockedReason = ""
	}
}

var (
	partsOnce             sync.Once
	partsDB               []PartSpec
	partsIdx              map[string]int
	gapPartsCatalogData   []PartSpec
	gapPartsV2CatalogData []PartSpec
	gapPartsV3CatalogData []PartSpec
	gapPartsV4CatalogData []PartSpec
)

// reindexParts rebuilds the name->index lookup after partsDB changes.
func reindexParts() {
	partsIdx = make(map[string]int, len(partsDB))
	for i := range partsDB {
		partsIdx[strings.ToLower(partsDB[i].Name)] = i
	}
}

// applyGapPartsData installs the first-batch parts catalog slice and rebuilds
// the combined lookup index. Browser builds use it when the gap_parts lazy
// chunk is applied; native builds live off the embedded TSV. It is also used
// by tests that simulate the browser chunk.
func applyGapPartsData(parts []PartSpec) {
	for i := range parts {
		classifyGapPart(&parts[i])
	}
	gapPartsCatalogData = parts
	rebuildGapPartsCombined()
}

// applyGapPartsV2Data installs the second 9,000-row real-device catalog chunk.
// It is kept separate from the first 7,500-row asset so legacy count tests and
// the original browser chunk remain stable.
func applyGapPartsV2Data(parts []PartSpec) {
	for i := range parts {
		classifyGapPart(&parts[i])
	}
	gapPartsV2CatalogData = parts
	rebuildGapPartsCombined()
}

// applyGapPartsV4Data installs the fourth real-device catalog chunk (N_EXPANSION_V4).
func applyGapPartsV4Data(parts []PartSpec) {
	for i := range parts {
		classifyGapPart(&parts[i])
	}
	gapPartsV4CatalogData = parts
	rebuildGapPartsCombined()
}

func rebuildGapPartsCombined() {
	merged := make([]PartSpec, 0, len(gapPartsCatalogData)+len(gapPartsV2CatalogData)+len(gapPartsV3CatalogData)+len(gapPartsV4CatalogData))
	merged = append(merged, gapPartsCatalogData...)
	merged = append(merged, gapPartsV2CatalogData...)
	merged = append(merged, gapPartsV3CatalogData...)
	merged = append(merged, gapPartsV4CatalogData...)
	partsDB = merged
	reindexParts()
}

// gapPartsColumns is the legacy positional layout used when a TSV has no
// header row. Header-bearing files resolve columns by name so 13/17/19-column
// variants all stay backward compatible.
var gapPartsColumns = map[string]int{
	"name": 0, "domain": 1, "category": 2, "subcategory": 3, "vendor": 4,
	"package": 5, "interface": 6, "keyParams": 7, "priceUSD": 8, "stock": 9,
	"lcsc": 10, "preferred": 11, "priority": 12, "officialSdk": 13,
	"officialUrl": 14, "datasheet": 15, "driverDir": 16, "usageNote": 17,
	"needsSdk": 18,
}

// parseGapPartsRecords streams TSV records without the per-field/per-row
// allocations of encoding/csv for the common unquoted case. Fields are sliced
// directly out of raw (embedded immutable string); only quoted lines fall back
// to encoding/csv so tabs/quotes/newlines inside cells stay aligned.
func parseGapPartsRecords(raw string, fn func(rec []string)) {
	fields := make([]string, 0, 24)
	for len(raw) > 0 {
		lineEnd := strings.IndexByte(raw, '\n')
		var line string
		if lineEnd < 0 {
			line, raw = raw, ""
		} else {
			line, raw = raw[:lineEnd], raw[lineEnd+1:]
		}
		// A quoted cell may legally contain embedded newlines. Join physical
		// lines until the quote count is balanced again (rare fallback path).
		for strings.Count(line, "\"")%2 != 0 && len(raw) > 0 {
			nextEnd := strings.IndexByte(raw, '\n')
			if nextEnd < 0 {
				line += "\n" + raw
				raw = ""
			} else {
				line += "\n" + raw[:nextEnd]
				raw = raw[nextEnd+1:]
			}
		}
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if line == "" {
			continue
		}
		if strings.IndexByte(line, '"') < 0 {
			fields = fields[:0]
			rest := line
			for {
				if i := strings.IndexByte(rest, '\t'); i >= 0 {
					fields = append(fields, rest[:i])
					rest = rest[i+1:]
					continue
				}
				fields = append(fields, rest)
				break
			}
			fn(fields)
			continue
		}
		r := csv.NewReader(strings.NewReader(line))
		r.Comma = '\t'
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		if rec, err := r.Read(); err == nil && len(rec) > 0 {
			fn(rec)
		}
	}
}

func parseGapPartsTSV(raw string) []PartSpec {
	return parseGapPartsTSVInto(make([]PartSpec, 0, strings.Count(raw, "\n")+1), raw)
}

func parseGapPartsTSVInto(out []PartSpec, raw string) []PartSpec {
	cols := gapPartsColumns
	headerSeen := false
	parseGapPartsRecords(raw, func(f []string) {
		if len(f) == 0 {
			return
		}
		if !headerSeen && f[0] == "name" && len(f) > 1 {
			cols = map[string]int{}
			for i, name := range f {
				cols[strings.TrimSpace(name)] = i
			}
			headerSeen = true
			return
		}
		if len(f) < 13 {
			return
		}
		get := func(name string) string {
			if i, ok := cols[name]; ok && i >= 0 && i < len(f) {
				return f[i]
			}
			return ""
		}
		price, _ := strconv.ParseFloat(get("priceUSD"), 64)
		stock, _ := strconv.Atoi(get("stock"))
		p := PartSpec{
			Name: get("name"), Domain: get("domain"), Category: get("category"),
			Subcategory: get("subcategory"), Vendor: get("vendor"), Package: get("package"),
			Interface: get("interface"), KeyParams: get("keyParams"),
			PriceUSD: price, Stock: stock, LCSC: get("lcsc"),
			Preferred: get("preferred") == "1", Priority: get("priority"),
			OfficialSDK: get("officialSdk"), OfficialURL: get("officialUrl"),
			Datasheet: get("datasheet"), DriverDir: get("driverDir"),
			UsageNote: get("usageNote"), NeedsSDK: get("needsSdk") == "1",
			// Optional per-item triage columns: present in parts-gap-v2.tsv so
			// native and browser builds expose identical status/reasons; older
			// TSVs omit them and fall back to classifyGapPart below.
			TypeClass: get("typeClass"), DriverStatus: get("driverStatus"),
			BlockedReason: get("blockedReason"), OfficialDocStatus: get("officialDocStatus"),
		}
		classifyGapPart(&p)
		out = append(out, p)
	})
	return out
}

// ListParts returns the complete read-only parts catalog.
func ListParts() []PartSpec {
	loadPartsCatalog()
	return partsDB
}

// PartByName resolves an exact part name (case-insensitive).
func PartByName(name string) *PartSpec {
	loadPartsCatalog()
	key := strings.ToLower(strings.TrimSpace(name))
	if i, ok := partsIdx[key]; ok {
		return &partsDB[i]
	}
	return nil
}

// CountPartsByDomain returns the number of parts in each domain.
func CountPartsByDomain() map[string]int {
	loadPartsCatalog()
	out := map[string]int{}
	for _, p := range partsDB {
		out[p.Domain]++
	}
	return out
}

// SearchParts filters by free-text query plus optional domain/category filters.
// All query tokens must appear in the searchable text (case-insensitive).
func SearchParts(query, domain, category string) []PartSpec {
	loadPartsCatalog()
	tokens := strings.Fields(strings.ToLower(query))
	dom := strings.ToLower(strings.TrimSpace(domain))
	cat := strings.ToLower(strings.TrimSpace(category))
	out := []PartSpec{}
	for _, p := range partsDB {
		if dom != "" && !strings.Contains(strings.ToLower(p.Domain), dom) {
			continue
		}
		if cat != "" && !strings.Contains(strings.ToLower(p.Category+" "+p.Subcategory), cat) {
			continue
		}
		if len(tokens) > 0 {
			hay := strings.ToLower(strings.Join([]string{
				p.Name, p.Vendor, p.Category, p.Subcategory, p.Package,
				p.Interface, p.KeyParams, p.LCSC, p.Priority,
			}, " "))
			ok := true
			for _, tok := range tokens {
				if !strings.Contains(hay, tok) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// PartCategories returns the sorted distinct category names in the parts catalog.
func PartCategories() []string {
	loadPartsCatalog()
	seen := map[string]bool{}
	out := []string{}
	for _, p := range partsDB {
		if !seen[p.Category] {
			seen[p.Category] = true
			out = append(out, p.Category)
		}
	}
	sort.Strings(out)
	return out
}

// loadGapPartsJSONData loads an optional external JSON override for browser
// lazy-chunk integration (assets/lazy/gap_parts.json when present). Native
// builds embed parts-gap.tsv and never need the external file.
func loadGapPartsJSONData(path string) ([]PartSpec, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []PartSpec
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}
