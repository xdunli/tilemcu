package main

import (
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// PartSpec describes one searchable part/material from the 10,000-row real
// device gap catalog. Non-MCU chips and passive/discrete components live here,
// never in the MCU-only chipCatalogEntry or the module/component drivers.
type PartSpec struct {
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

var gapPartsTSV = gapPartsCatalogTSV

var (
	partsOnce             sync.Once
	partsDB               []PartSpec
	partsIdx              map[string]int
	gapPartsCatalogData   []PartSpec
	gapPartsV2CatalogData []PartSpec
)

func init() { loadPartsCatalog() }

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
	gapPartsCatalogData = parts
	rebuildGapPartsCombined()
}

// applyGapPartsV2Data installs the second 9,000-row real-device catalog chunk.
// It is kept separate from the first 7,500-row asset so legacy count tests and
// the original browser chunk remain stable.
func applyGapPartsV2Data(parts []PartSpec) {
	gapPartsV2CatalogData = parts
	rebuildGapPartsCombined()
}

func rebuildGapPartsCombined() {
	merged := make([]PartSpec, 0, len(gapPartsCatalogData)+len(gapPartsV2CatalogData))
	merged = append(merged, gapPartsCatalogData...)
	merged = append(merged, gapPartsV2CatalogData...)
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

func parseGapPartsTSV(raw string) []PartSpec {
	out := []PartSpec{}
	cols := gapPartsColumns
	headerSeen := false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if !headerSeen && f[0] == "name" && len(f) > 1 {
			cols = map[string]int{}
			for i, name := range f {
				cols[strings.TrimSpace(name)] = i
			}
			headerSeen = true
			continue
		}
		if len(f) < 13 {
			continue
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
		}
		out = append(out, p)
	}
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
