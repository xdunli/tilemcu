package app

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Third batch (gap_parts_v3) of the real-device parts catalog.
//
// The on-disk v3 snapshot (assets/lazy/gap_parts_v3.json / assets/parts-gap-v3.tsv)
// has 12,060 rows: 2,841 chips + 8,401 components (the 11,242 parts-domain
// rows) plus 436 modules + 252 sensors + 130 MCUs (818 ledger rows). The TSV
// uses the 19-column base schema shared with parts-gap.tsv; the JSON also
// carries enrichment keys (type/status/official_doc_status/official_sdk/
// default_*/blocked_reason). All 12,060 rows are unique by name and LCSC
// (no duplicates inside v3 or across v1/v2/v4).
//
// Nothing in this file synthesizes a driver, an address or an SDK link: the
// triage fields are normalized 1:1 from the JSON status semantics
// (blocked -> blocked_unported, verified -> runtime_supported,
// no_sdk_required -> no_sdk_required; type -> typeClass). A 23-column older
// writer is still accepted by parseGapPartsV3TSV.

// gapPartsV3Columns is the optional 23-column layout (19 base columns +
// 4 per-item triage columns). The current on-disk TSV only has the first 19.
var gapPartsV3Columns = []string{
	"name", "domain", "category", "subcategory", "vendor", "package", "interface",
	"keyParams", "priceUSD", "stock", "lcsc", "preferred", "priority",
	"officialSdk", "officialUrl", "datasheet", "driverDir", "usageNote", "needsSdk",
	"typeClass", "driverStatus", "blockedReason", "officialDocStatus",
}

const gapPartsV3BaseColumnCount = 19

const gapPartsV3AccessDate = "2026-12-28"

// gapPartsV3TypeClass mirrors the JSON `type` field of the current snapshot
// (verified: 8,401 无源或无SDK器件 + 2,841 有源芯片 + 436 模组 + 252 传感器 + 130 MCU).
func gapPartsV3TypeClass(domain string) string {
	switch strings.TrimSpace(domain) {
	case "芯片":
		return "有源芯片"
	case "元器件":
		return "无源或无SDK器件"
	case "模组", "传感器", "MCU":
		return strings.TrimSpace(domain)
	default:
		return ""
	}
}

// normalizeGapPartsV3Row fills the triage fields deterministically when the
// 19-column v3 TSV/JSON snapshot does not carry explicit triage columns.
// DriverStatus is derived exactly from the snapshot's status semantics:
// NeedsSDK=true -> blocked_unported (JSON status=blocked); NeedsSDK=false and
// OfficialSDK=="不需要 SDK" -> no_sdk_required; the remaining verified rows
// (reusing an existing TileMCU driver, or verified MCU models) ->
// runtime_supported. BlockedReason keeps the JSON's per-model text when
// present; the TSV path supplies an explicit generic missing-SDK statement.
func normalizeGapPartsV3Row(p *PartSpec) {
	if p == nil {
		return
	}
	if strings.TrimSpace(p.TypeClass) == "" {
		p.TypeClass = gapPartsV3TypeClass(p.Domain)
	}
	if strings.TrimSpace(p.DriverStatus) == "" {
		switch {
		case p.NeedsSDK:
			p.DriverStatus = "blocked_unported"
		case strings.TrimSpace(p.OfficialSDK) == "不需要 SDK":
			p.DriverStatus = "no_sdk_required"
		default:
			p.DriverStatus = "runtime_supported"
		}
	}
	if strings.TrimSpace(p.OfficialDocStatus) == "" {
		p.OfficialDocStatus = "datasheet_linked"
	}
	if p.DriverStatus == "blocked_unported" && strings.TrimSpace(p.BlockedReason) == "" {
		p.BlockedReason = fmt.Sprintf("%s（%s，%s，%s）：专用驱动未移植；缺少原厂 SDK/寄存器手册及初始化序列/命令帧/时序核对（资料访问日期 %s）",
			p.Name, p.Vendor, p.LCSC, p.Interface, gapPartsV3AccessDate)
	}
	if p.DriverStatus == "no_sdk_required" {
		p.BlockedReason = ""
	}
}

var (
	gapPartsV3Mu   sync.RWMutex
	gapPartsV3Data []PartSpec
	gapPartsV3Idx  map[string]int
)

// parseGapPartsV3TSV parses assets/parts-gap-v3.tsv by header column name.
// The current on-disk file has 19 base columns; optional typeClass/driverStatus/
// blockedReason/officialDocStatus columns (23-column older writer) are honored
// when present. Quoted CSV cells are decoded by encoding/csv.
func parseGapPartsV3TSV(raw string) []PartSpec {
	out := []PartSpec{}
	r := csv.NewReader(strings.NewReader(raw))
	r.Comma = '\t'
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	cols := make(map[string]int, len(gapPartsV3Columns))
	for i, name := range gapPartsV3Columns {
		cols[name] = i
	}
	headerSeen := false
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		if len(rec) == 0 {
			continue
		}
		if !headerSeen && len(rec) > 1 && strings.TrimSpace(rec[0]) == "name" {
			cols = make(map[string]int, len(rec))
			for i, name := range rec {
				cols[strings.TrimSpace(name)] = i
			}
			headerSeen = true
			continue
		}
		if len(rec) < gapPartsV3BaseColumnCount {
			continue
		}
		get := func(name string) string {
			if i, ok := cols[name]; ok && i >= 0 && i < len(rec) {
				return rec[i]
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
			TypeClass: get("typeClass"), DriverStatus: get("driverStatus"),
			BlockedReason: get("blockedReason"), OfficialDocStatus: get("officialDocStatus"),
		}
		// Fill the triage fields from the actual v3 status/type semantics when
		// the 19-column snapshot has no explicit triage columns.
		normalizeGapPartsV3Row(&p)
		out = append(out, p)
	}
	return out
}

// parseGapPartsV3JSON decodes the v3 browser JSON chunk: a bare []PartSpec
// array or a {"parts":[...]} wrapper. Rows are normalized exactly like the TSV
// path so both formats expose the same PartSpec view.
func parseGapPartsV3JSON(raw []byte) ([]PartSpec, error) {
	var parts []PartSpec
	if err := json.Unmarshal(raw, &parts); err != nil || len(parts) == 0 {
		var wrapped struct {
			Parts []PartSpec `json:"parts"`
		}
		if err := json.Unmarshal(raw, &wrapped); err != nil || len(wrapped.Parts) == 0 {
			return nil, errors.New("gap_parts_v3 JSON 内容为空或格式不正确")
		}
		parts = wrapped.Parts
	}
	for i := range parts {
		normalizeGapPartsV3Row(&parts[i])
	}
	return parts, nil
}

// ValidateGapPartsV3 checks the catalog invariants shared by the JSON asset,
// the TSV asset and the embedded native copy.
func ValidateGapPartsV3(parts []PartSpec) error {
	if len(parts) == 0 {
		return errors.New("gap_parts_v3: empty catalog")
	}
	names := make(map[string]bool, len(parts))
	lcscs := make(map[string]bool, len(parts))
	for i := range parts {
		p := &parts[i]
		name := strings.TrimSpace(p.Name)
		if name == "" {
			return fmt.Errorf("gap_parts_v3[%d]: empty name", i)
		}
		key := strings.ToLower(name)
		if names[key] {
			return fmt.Errorf("gap_parts_v3: duplicate name %q", p.Name)
		}
		names[key] = true
		if p.LCSC != "" {
			if lcscs[p.LCSC] {
				return fmt.Errorf("gap_parts_v3: duplicate lcsc %q", p.LCSC)
			}
			lcscs[p.LCSC] = true
		}
		switch p.Domain {
		case "芯片", "元器件", "模组", "传感器", "MCU":
		default:
			return fmt.Errorf("gap_parts_v3 %s: unsupported domain %q", p.Name, p.Domain)
		}
		for field, val := range map[string]string{
			"category": p.Category, "subcategory": p.Subcategory, "vendor": p.Vendor,
			"package": p.Package, "interface": p.Interface, "keyParams": p.KeyParams,
			"lcsc": p.LCSC, "priority": p.Priority, "officialSdk": p.OfficialSDK,
			"driverDir": p.DriverDir, "usageNote": p.UsageNote,
			"typeClass": p.TypeClass, "driverStatus": p.DriverStatus,
			"officialDocStatus": p.OfficialDocStatus,
		} {
			if strings.TrimSpace(val) == "" {
				return fmt.Errorf("gap_parts_v3 %s: empty %s", p.Name, field)
			}
		}
		if p.Datasheet == "" {
			return fmt.Errorf("gap_parts_v3 %s: missing datasheet/document entry", p.Name)
		}
		if !strings.HasPrefix(p.Datasheet, "https://") {
			return fmt.Errorf("gap_parts_v3 %s: datasheet must be an https document link, got %q", p.Name, p.Datasheet)
		}
		lu := strings.ToLower(p.Datasheet)
		if strings.Contains(lu, "/product-detail/") || strings.HasSuffix(lu, ".html") {
			return fmt.Errorf("gap_parts_v3 %s: datasheet must be a document link, got %q", p.Name, p.Datasheet)
		}
		// The current 19-column v3 snapshot leaves officialUrl empty (all rows
		// carry the datasheet/document link instead). A non-empty officialUrl
		// from the older 23-column writer keeps its stricter URL/statement check.
		ou := strings.TrimSpace(p.OfficialURL)
		if ou != "" {
			if strings.HasPrefix(ou, "https://") {
				luo := strings.ToLower(ou)
				if strings.Contains(luo, "lcsc.com") || strings.Contains(luo, "pcbparts.dev") {
					return fmt.Errorf("gap_parts_v3 %s: officialUrl exposes distributor/mirror link %q", p.Name, p.OfficialURL)
				}
				if ou != p.Datasheet {
					return fmt.Errorf("gap_parts_v3 %s: officialUrl URL must equal the verified datasheet URL", p.Name)
				}
			} else {
				for _, want := range []string{"无原厂公开URL", "已查证来源=", "缺失=", "访问日期 " + gapPartsV3AccessDate} {
					if !strings.Contains(ou, want) {
						return fmt.Errorf("gap_parts_v3 %s: officialUrl statement missing %q: %q", p.Name, want, ou)
					}
				}
			}
		}
		switch p.DriverStatus {
		case "blocked_unported":
			if !p.NeedsSDK {
				return fmt.Errorf("gap_parts_v3 %s: blocked_unported requires needsSdk=true", p.Name)
			}
			if strings.TrimSpace(p.BlockedReason) == "" {
				return fmt.Errorf("gap_parts_v3 %s: blocked_unported requires blockedReason", p.Name)
			}
		case "no_sdk_required":
			if p.NeedsSDK {
				return fmt.Errorf("gap_parts_v3 %s: no_sdk_required requires needsSdk=false", p.Name)
			}
			if strings.TrimSpace(p.BlockedReason) != "" {
				return fmt.Errorf("gap_parts_v3 %s: no_sdk_required must not carry blockedReason", p.Name)
			}
			if p.Domain == "元器件" && !strings.Contains(p.TypeClass, "无源或无SDK器件") {
				return fmt.Errorf("gap_parts_v3 %s: component typeClass %q inconsistent", p.Name, p.TypeClass)
			}
		case "runtime_supported":
			if p.NeedsSDK {
				return fmt.Errorf("gap_parts_v3 %s: runtime_supported requires needsSdk=false", p.Name)
			}
			if strings.TrimSpace(p.BlockedReason) != "" {
				return fmt.Errorf("gap_parts_v3 %s: runtime_supported must not carry blockedReason", p.Name)
			}
		default:
			return fmt.Errorf("gap_parts_v3 %s: unexpected driverStatus %q", p.Name, p.DriverStatus)
		}
		if p.Domain == "元器件" && p.DriverStatus != "no_sdk_required" {
			return fmt.Errorf("gap_parts_v3 %s: component must be no_sdk_required", p.Name)
		}
		// Mechanical switch / relay class must resolve to GPIO and never to a
		// serial bus (analog sensors are not part of the parts catalog).
		if p.Domain == "元器件" && (p.Category == "开关" || p.Category == "继电器") && p.Interface != "GPIO" {
			return fmt.Errorf("gap_parts_v3 %s: switch/relay interface=%q, want GPIO", p.Name, p.Interface)
		}
		if strings.Contains(p.Subcategory, "传感器") && strings.HasPrefix(p.Subcategory, "模拟") && !strings.HasPrefix(p.Interface, "ADC") {
			return fmt.Errorf("gap_parts_v3 %s: analog sensor interface=%q, want ADC prefix", p.Name, p.Interface)
		}
	}
	return nil
}

// installGapPartsV3 validates and installs the in-memory catalog snapshot.
func installGapPartsV3(parts []PartSpec) error {
	cp := make([]PartSpec, len(parts))
	copy(cp, parts)
	for i := range cp {
		normalizeGapPartsV3Row(&cp[i])
	}
	if err := ValidateGapPartsV3(cp); err != nil {
		return err
	}
	idx := make(map[string]int, len(cp))
	for i := range cp {
		idx[strings.ToLower(strings.TrimSpace(cp[i].Name))] = i
	}
	gapPartsV3Mu.Lock()
	gapPartsV3Data = cp
	gapPartsV3Idx = idx
	gapPartsV3Mu.Unlock()
	return nil
}

// ApplyGapPartsV3JSON installs the v3 catalog from a JSON chunk (browser lazy
// chunk / test fixture). The native build uses the embedded TSV through
// ensureGapPartsV3Loaded instead.
func ApplyGapPartsV3JSON(raw []byte) error {
	parts, err := parseGapPartsV3JSON(raw)
	if err != nil {
		return err
	}
	return installGapPartsV3(parts)
}

// GapPartsV3Catalog returns the loaded v3 catalog rows in file order.
func GapPartsV3Catalog() []PartSpec {
	ensureGapPartsV3Loaded()
	gapPartsV3Mu.RLock()
	defer gapPartsV3Mu.RUnlock()
	if len(gapPartsV3Data) == 0 {
		return nil
	}
	out := make([]PartSpec, len(gapPartsV3Data))
	copy(out, gapPartsV3Data)
	return out
}

// GapPartsV3ByName resolves an exact v3 model name (case-insensitive).
func GapPartsV3ByName(name string) *PartSpec {
	ensureGapPartsV3Loaded()
	gapPartsV3Mu.RLock()
	defer gapPartsV3Mu.RUnlock()
	if i, ok := gapPartsV3Idx[strings.ToLower(strings.TrimSpace(name))]; ok {
		p := gapPartsV3Data[i]
		return &p
	}
	return nil
}

// GapPartsV3Search filters the v3 catalog by free-text tokens plus optional
// domain/category filters, mirroring SearchParts.
func GapPartsV3Search(query, domain, category string) []PartSpec {
	rows := GapPartsV3Catalog()
	tokens := strings.Fields(strings.ToLower(query))
	dom := strings.ToLower(strings.TrimSpace(domain))
	cat := strings.ToLower(strings.TrimSpace(category))
	out := []PartSpec{}
	for _, p := range rows {
		if dom != "" && !strings.Contains(strings.ToLower(p.Domain), dom) {
			continue
		}
		if cat != "" && !strings.Contains(strings.ToLower(p.Category+" "+p.Subcategory), cat) {
			continue
		}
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
		if ok {
			out = append(out, p)
		}
	}
	return out
}

// GapPartsV3CountByDomain returns the v3 row count per domain.
func GapPartsV3CountByDomain() map[string]int {
	out := map[string]int{}
	for _, p := range GapPartsV3Catalog() {
		out[p.Domain]++
	}
	return out
}

// GapPartsV3CountByDriverStatus returns the v3 row count per triage status.
func GapPartsV3CountByDriverStatus() map[string]int {
	out := map[string]int{}
	for _, p := range GapPartsV3Catalog() {
		out[p.DriverStatus]++
	}
	return out
}

// GapPartsV3Categories returns the sorted distinct Chinese category names.
func GapPartsV3Categories() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range GapPartsV3Catalog() {
		if !seen[p.Category] {
			seen[p.Category] = true
			out = append(out, p.Category)
		}
	}
	sort.Strings(out)
	return out
}

// RegisterGapPartsV3IntoPartsCatalog appends the installed v3 rows into the
// process-wide parts catalog (partsDB) after de-duplicating model names, then
// rebuilds the name index used by PartByName/ListParts. It is an explicit
// integration hook and is intentionally NOT called from init(): the legacy
// 7,500 + 9,000 row count assertions stay valid until a caller opts in.
func RegisterGapPartsV3IntoPartsCatalog() (int, error) {
	rows := GapPartsV3Catalog()
	if len(rows) == 0 {
		return 0, errors.New("gap_parts_v3: catalog empty")
	}
	loadPartsCatalog()
	existing := make(map[string]bool, len(partsDB))
	for i := range partsDB {
		existing[strings.ToLower(strings.TrimSpace(partsDB[i].Name))] = true
	}
	added := 0
	for _, p := range rows {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if existing[key] {
			continue
		}
		existing[key] = true
		partsDB = append(partsDB, p)
		added++
	}
	reindexParts()
	return added, nil
}

// Third batch (gap_parts_v4) of the real-device parts catalog.
//
// The v4 batch keeps the exact PartSpec schema of gap_parts.json /
// gap_parts_v2.json and adds the four per-item triage fields to both the JSON
// asset and the TSV so the two files are byte-value identical. Nothing in this
// file synthesizes a driver, an address or an SDK link: rows are either
// no_sdk_required (passive / discrete / hardware peripheral, BOM only) or
// blocked_unported (programmable interface chip without a verified ported
// driver, with its exact per-model blocked reason).

// gapPartsV4Columns is the 23-column layout of assets/parts-gap-v4.tsv. The
// first 19 columns are byte-compatible with parts-gap.tsv / parts-gap-v2.tsv;
// the last 4 carry the per-item triage fields.
var gapPartsV4Columns = []string{
	"name", "domain", "category", "subcategory", "vendor", "package", "interface",
	"keyParams", "priceUSD", "stock", "lcsc", "preferred", "priority",
	"officialSdk", "officialUrl", "datasheet", "driverDir", "usageNote", "needsSdk",
	"typeClass", "driverStatus", "blockedReason", "officialDocStatus",
}

const gapPartsV4AccessDate = "2026-12-28"

var (
	gapPartsV4Mu   sync.RWMutex
	gapPartsV4Data []PartSpec
	gapPartsV4Idx  map[string]int
)

// parseGapPartsV4TSV parses assets/parts-gap-v4.tsv by header column name,
// preserving all 23 fields including the triage columns. Quoted CSV cells are
// decoded by encoding/csv (the generator writes the TSV with a tab writer), so
// tabs/quotes inside keyParams or usageNote never shift columns.
func parseGapPartsV4TSV(raw string) []PartSpec {
	out := []PartSpec{}
	r := csv.NewReader(strings.NewReader(raw))
	r.Comma = '\t'
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	cols := make(map[string]int, len(gapPartsV4Columns))
	for i, name := range gapPartsV4Columns {
		cols[name] = i
	}
	headerSeen := false
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		if len(rec) == 0 {
			continue
		}
		if !headerSeen && len(rec) > 1 && strings.TrimSpace(rec[0]) == "name" {
			cols = make(map[string]int, len(rec))
			for i, name := range rec {
				cols[strings.TrimSpace(name)] = i
			}
			headerSeen = true
			continue
		}
		if len(rec) < len(gapPartsV4Columns) {
			continue
		}
		get := func(name string) string {
			if i, ok := cols[name]; ok && i >= 0 && i < len(rec) {
				return rec[i]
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
			TypeClass: get("typeClass"), DriverStatus: get("driverStatus"),
			BlockedReason: get("blockedReason"), OfficialDocStatus: get("officialDocStatus"),
		}
		// No-op when the triage columns are present; fills them only if a row
		// was produced by an older 19-column writer.
		classifyGapPart(&p)
		out = append(out, p)
	}
	return out
}

// parseGapPartsV4JSON decodes the v4 browser JSON chunk: a bare []PartSpec
// array or a {"parts":[...]} wrapper.
func parseGapPartsV4JSON(raw []byte) ([]PartSpec, error) {
	var parts []PartSpec
	if err := json.Unmarshal(raw, &parts); err == nil && len(parts) > 0 {
		return parts, nil
	}
	var wrapped struct {
		Parts []PartSpec `json:"parts"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil && len(wrapped.Parts) > 0 {
		return wrapped.Parts, nil
	}
	return nil, errors.New("gap_parts_v4 JSON 内容为空或格式不正确")
}

// ValidateGapPartsV4 checks the catalog invariants shared by the JSON asset,
// the TSV asset and the embedded native copy.
func ValidateGapPartsV4(parts []PartSpec) error {
	if len(parts) == 0 {
		return errors.New("gap_parts_v4: empty catalog")
	}
	names := make(map[string]bool, len(parts))
	lcscs := make(map[string]bool, len(parts))
	for i := range parts {
		p := &parts[i]
		name := strings.TrimSpace(p.Name)
		if name == "" {
			return fmt.Errorf("gap_parts_v4[%d]: empty name", i)
		}
		key := strings.ToLower(name)
		if names[key] {
			return fmt.Errorf("gap_parts_v4: duplicate name %q", p.Name)
		}
		names[key] = true
		if p.LCSC != "" {
			if lcscs[p.LCSC] {
				return fmt.Errorf("gap_parts_v4: duplicate lcsc %q", p.LCSC)
			}
			lcscs[p.LCSC] = true
		}
		if p.Domain != "芯片" && p.Domain != "元器件" {
			return fmt.Errorf("gap_parts_v4 %s: unsupported domain %q", p.Name, p.Domain)
		}
		for field, val := range map[string]string{
			"category": p.Category, "subcategory": p.Subcategory, "vendor": p.Vendor,
			"package": p.Package, "interface": p.Interface, "keyParams": p.KeyParams,
			"lcsc": p.LCSC, "priority": p.Priority, "officialSdk": p.OfficialSDK,
			"officialUrl": p.OfficialURL,
			"driverDir":   p.DriverDir, "usageNote": p.UsageNote,
			"typeClass": p.TypeClass, "driverStatus": p.DriverStatus,
			"officialDocStatus": p.OfficialDocStatus,
		} {
			if strings.TrimSpace(val) == "" {
				return fmt.Errorf("gap_parts_v4 %s: empty %s", p.Name, field)
			}
		}
		if p.Datasheet == "" {
			return fmt.Errorf("gap_parts_v4 %s: missing datasheet/document entry", p.Name)
		}
		lu := strings.ToLower(p.Datasheet)
		if strings.Contains(lu, "/product-detail/") || strings.HasSuffix(lu, ".html") {
			return fmt.Errorf("gap_parts_v4 %s: datasheet must be a document link, got %q", p.Name, p.Datasheet)
		}
		// officialUrl is either a curl-verified vendor-hosted PDF URL or the
		// explicit "no public vendor URL; source + missing material" statement.
		ou := strings.TrimSpace(p.OfficialURL)
		if strings.HasPrefix(ou, "https://") {
			luo := strings.ToLower(ou)
			if strings.Contains(luo, "lcsc.com") || strings.Contains(luo, "pcbparts.dev") {
				return fmt.Errorf("gap_parts_v4 %s: officialUrl exposes distributor/mirror link %q", p.Name, p.OfficialURL)
			}
			if ou != p.Datasheet {
				return fmt.Errorf("gap_parts_v4 %s: officialUrl URL must equal the verified datasheet URL", p.Name)
			}
		} else {
			for _, want := range []string{"无原厂公开URL", "已查证来源=", "缺失=", "访问日期 " + gapPartsV4AccessDate} {
				if !strings.Contains(ou, want) {
					return fmt.Errorf("gap_parts_v4 %s: officialUrl statement missing %q: %q", p.Name, want, ou)
				}
			}
		}
		if !strings.Contains(p.OfficialDocStatus, "访问日期 "+gapPartsV4AccessDate) {
			return fmt.Errorf("gap_parts_v4 %s: officialDocStatus lacks access date", p.Name)
		}
		if strings.HasPrefix(p.OfficialURL, "无原厂公开URL") {
			want := "缺失="
			if p.DriverStatus == "blocked_unported" {
				if !strings.Contains(p.BlockedReason, want) || !strings.Contains(p.BlockedReason, "SDK") {
					return fmt.Errorf("gap_parts_v4 %s: blockedReason lacks explicit missing-material / SDK statement", p.Name)
				}
			}
		}
		switch p.DriverStatus {
		case "blocked_unported":
			if !p.NeedsSDK {
				return fmt.Errorf("gap_parts_v4 %s: blocked_unported requires needsSdk=true", p.Name)
			}
			if strings.TrimSpace(p.BlockedReason) == "" {
				return fmt.Errorf("gap_parts_v4 %s: blocked_unported requires blockedReason", p.Name)
			}
			for _, want := range []string{p.Name, p.Vendor, p.LCSC, "专用驱动未移植", "原厂"} {
				if want != "" && !strings.Contains(p.BlockedReason, want) {
					return fmt.Errorf("gap_parts_v4 %s: blockedReason missing %q", p.Name, want)
				}
			}
			if !strings.Contains(p.TypeClass, "需专用驱动") {
				return fmt.Errorf("gap_parts_v4 %s: typeClass %q inconsistent with blocked_unported", p.Name, p.TypeClass)
			}
			for _, want := range []string{"原厂官方《", "访问日期 " + gapPartsV4AccessDate, "缺失=", "SDK"} {
				if !strings.Contains(p.BlockedReason, want) {
					return fmt.Errorf("gap_parts_v4 %s: blockedReason lacks exact missing official document/section/SDK details (%q)", p.Name, want)
				}
			}
		case "no_sdk_required":
			if p.NeedsSDK {
				return fmt.Errorf("gap_parts_v4 %s: no_sdk_required requires needsSdk=false", p.Name)
			}
			if strings.TrimSpace(p.BlockedReason) != "" {
				return fmt.Errorf("gap_parts_v4 %s: no_sdk_required must not carry blockedReason", p.Name)
			}
			if p.Domain == "元器件" && !strings.Contains(p.TypeClass, "无源或无SDK器件") {
				return fmt.Errorf("gap_parts_v4 %s: component typeClass %q inconsistent", p.Name, p.TypeClass)
			}
			if p.Domain == "芯片" && !strings.Contains(p.TypeClass, "纯参数/外围芯片") {
				return fmt.Errorf("gap_parts_v4 %s: chip typeClass %q inconsistent with no_sdk_required", p.Name, p.TypeClass)
			}
		default:
			return fmt.Errorf("gap_parts_v4 %s: unexpected driverStatus %q", p.Name, p.DriverStatus)
		}
		if p.Domain == "元器件" && p.DriverStatus != "no_sdk_required" {
			return fmt.Errorf("gap_parts_v4 %s: component must be no_sdk_required", p.Name)
		}
		// Mechanical switch / relay class must resolve to GPIO and never to a
		// serial bus (analog sensors are not part of the parts catalog).
		if p.Domain == "元器件" && (p.Category == "开关" || p.Category == "继电器") && p.Interface != "GPIO" {
			return fmt.Errorf("gap_parts_v4 %s: switch/relay interface=%q, want GPIO", p.Name, p.Interface)
		}
		if strings.Contains(p.Subcategory, "传感器") && strings.HasPrefix(p.Subcategory, "模拟") && !strings.HasPrefix(p.Interface, "ADC") {
			return fmt.Errorf("gap_parts_v4 %s: analog sensor interface=%q, want ADC prefix", p.Name, p.Interface)
		}
	}
	return nil
}

// installGapPartsV4 validates and installs the in-memory catalog snapshot.
func installGapPartsV4(parts []PartSpec) error {
	if err := ValidateGapPartsV4(parts); err != nil {
		return err
	}
	cp := make([]PartSpec, len(parts))
	copy(cp, parts)
	idx := make(map[string]int, len(cp))
	for i := range cp {
		classifyGapPart(&cp[i])
		idx[strings.ToLower(strings.TrimSpace(cp[i].Name))] = i
	}
	gapPartsV4Mu.Lock()
	gapPartsV4Data = cp
	gapPartsV4Idx = idx
	gapPartsV4Mu.Unlock()
	return nil
}

// ApplyGapPartsV4JSON installs the v4 catalog from a JSON chunk (browser lazy
// chunk / test fixture). The native build uses the embedded TSV through
// ensureGapPartsV4Loaded instead.
func ApplyGapPartsV4JSON(raw []byte) error {
	parts, err := parseGapPartsV4JSON(raw)
	if err != nil {
		return err
	}
	return installGapPartsV4(parts)
}

// GapPartsV4Catalog returns the loaded v4 catalog rows in file order.
func GapPartsV4Catalog() []PartSpec {
	ensureGapPartsV4Loaded()
	gapPartsV4Mu.RLock()
	defer gapPartsV4Mu.RUnlock()
	if len(gapPartsV4Data) == 0 {
		return nil
	}
	out := make([]PartSpec, len(gapPartsV4Data))
	copy(out, gapPartsV4Data)
	return out
}

// GapPartsV4ByName resolves an exact v4 model name (case-insensitive).
func GapPartsV4ByName(name string) *PartSpec {
	ensureGapPartsV4Loaded()
	gapPartsV4Mu.RLock()
	defer gapPartsV4Mu.RUnlock()
	if i, ok := gapPartsV4Idx[strings.ToLower(strings.TrimSpace(name))]; ok {
		p := gapPartsV4Data[i]
		return &p
	}
	return nil
}

// GapPartsV4Search filters the v4 catalog by free-text tokens plus optional
// domain/category filters, mirroring SearchParts.
func GapPartsV4Search(query, domain, category string) []PartSpec {
	rows := GapPartsV4Catalog()
	tokens := strings.Fields(strings.ToLower(query))
	dom := strings.ToLower(strings.TrimSpace(domain))
	cat := strings.ToLower(strings.TrimSpace(category))
	out := []PartSpec{}
	for _, p := range rows {
		if dom != "" && !strings.Contains(strings.ToLower(p.Domain), dom) {
			continue
		}
		if cat != "" && !strings.Contains(strings.ToLower(p.Category+" "+p.Subcategory), cat) {
			continue
		}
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
		if ok {
			out = append(out, p)
		}
	}
	return out
}

// GapPartsV4CountByDomain returns the v4 row count per domain.
func GapPartsV4CountByDomain() map[string]int {
	out := map[string]int{}
	for _, p := range GapPartsV4Catalog() {
		out[p.Domain]++
	}
	return out
}

// GapPartsV4CountByDriverStatus returns the v4 row count per triage status.
func GapPartsV4CountByDriverStatus() map[string]int {
	out := map[string]int{}
	for _, p := range GapPartsV4Catalog() {
		out[p.DriverStatus]++
	}
	return out
}

// GapPartsV4Categories returns the sorted distinct Chinese category names.
func GapPartsV4Categories() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range GapPartsV4Catalog() {
		if !seen[p.Category] {
			seen[p.Category] = true
			out = append(out, p.Category)
		}
	}
	sort.Strings(out)
	return out
}

// RegisterGapPartsV4IntoPartsCatalog appends the installed v4 rows into the
// process-wide parts catalog (partsDB) after de-duplicating model names, then
// rebuilds the name index used by PartByName/ListParts. It is an explicit
// integration hook and is intentionally NOT called from init(): the legacy
// 7,500 + 9,000 row count assertions stay valid until a caller opts in.
func RegisterGapPartsV4IntoPartsCatalog() (int, error) {
	rows := GapPartsV4Catalog()
	if len(rows) == 0 {
		return 0, errors.New("gap_parts_v4: catalog empty")
	}
	loadPartsCatalog()
	existing := make(map[string]bool, len(partsDB))
	for i := range partsDB {
		existing[strings.ToLower(strings.TrimSpace(partsDB[i].Name))] = true
	}
	added := 0
	for _, p := range rows {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if existing[key] {
			continue
		}
		existing[key] = true
		partsDB = append(partsDB, p)
		added++
	}
	reindexParts()
	return added, nil
}
