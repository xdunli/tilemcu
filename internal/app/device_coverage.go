//go:build !js

package app

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DeviceCoverageSummary is the machine-readable payload behind the coverage
// dashboard. It is generated from the live chip catalog + external device DB
// so the numbers cannot drift from what the editor actually knows.
type DeviceCoverageSummary struct {
	GeneratedAt       string                 `json:"generatedAt"`
	DBSchemaVersion   int                    `json:"dbSchemaVersion"`
	DBUpdated         string                 `json:"dbUpdated"`
	CatalogModels     int                    `json:"catalogModels"`
	CuratedModels     int                    `json:"curatedModels"`
	VendorCount       int                    `json:"vendorCount"`
	StatusCounts      map[string]int         `json:"statusCounts"`
	StatusDefinitions map[string]string      `json:"statusDefinitions"`
	TargetFamilies    []CoverageFamilyBucket `json:"targetFamilies"`
	Vendors           []CoverageVendorBucket `json:"vendors"`
}

type CoverageFamilyBucket struct {
	Label     string         `json:"label"`
	Total     int            `json:"total"`
	Curated   int            `json:"curated"`
	Statuses  map[string]int `json:"statuses"`
	Examples  []string       `json:"examples,omitempty"`
	MatchHint string         `json:"matchHint,omitempty"`
}

type CoverageVendorBucket struct {
	Vendor   string         `json:"vendor"`
	Total    int            `json:"total"`
	Curated  int            `json:"curated"`
	Statuses map[string]int `json:"statuses"`
}

var deviceStatusDefinitions = map[string]string{
	DeviceStatusVerified:      "已用生成工程+工具链编译/测试验证（有证据记录）",
	DeviceStatusPorted:        "有真实 BSP/导出模板与架构支持，等待目标板硬件验证",
	DeviceStatusSelectionOnly: "仅有型号/选型目录参数，不能据此声称驱动已移植",
	DeviceStatusUnsupported:   "无公开 datasheet/SDK 或明确不支持，禁止编造驱动",
}

func coverageStatusForBrief(b chipBrief) string {
	if rec, ok := deviceDBRecordFor(b.Name); ok {
		if rec.Status == DeviceStatusPorted || rec.Status == DeviceStatusVerified {
			return rec.Status
		}
	}
	if b.Curated {
		if c := chipByName[strings.ToLower(strings.TrimSpace(b.Name))]; c != nil && c.SupportStatus != "" {
			return c.SupportStatus
		}
		return DeviceStatusPorted
	}
	return DeviceStatusSelectionOnly
}

type targetFamilySpec struct {
	Label     string
	MatchHint string
	match     func(chipBrief) bool
}

func nameHasAny(prefixes ...string) func(chipBrief) bool {
	return func(b chipBrief) bool {
		up := strings.ToUpper(strings.TrimSpace(b.Name))
		for _, p := range prefixes {
			if strings.HasPrefix(up, p) {
				return true
			}
		}
		return false
	}
}

func targetMCUFamilies() []targetFamilySpec {
	return []targetFamilySpec{
		{"NXP i.MX RT", "MIMXRT*", nameHasAny("MIMXRT")},
		{"NXP LPC", "LPC*", nameHasAny("LPC")},
		{"TI MSPM0", "MSPM0*", nameHasAny("MSPM0")},
		{"TI MSP430", "MSP430*", nameHasAny("MSP430")},
		{"TI TM4C", "TM4C*", nameHasAny("TM4C")},
		{"Nordic nRF52", "nRF52*", nameHasAny("NRF52")},
		{"Nordic nRF53", "nRF53*", nameHasAny("NRF53")},
		{"Nordic nRF91", "nRF91*", nameHasAny("NRF91")},
		{"Raspberry Pi RP2040/RP2350", "RP2040/RP2350*", nameHasAny("RP2040", "RP2350")},
		{"AVR ATmega/ATtiny", "ATMEGA*/ATTINY*", nameHasAny("ATMEGA", "ATTINY")},
		{"Microchip SAMD", "ATSAMD*/SAMD*", nameHasAny("ATSAMD", "SAMD")},
		{"Microchip PIC", "PIC*", nameHasAny("PIC")},
		{"Renesas RA", "R7FA*", nameHasAny("R7FA")},
		{"Renesas RX", "R5F5*/RX*", func(b chipBrief) bool {
			return nameHasAny("R5F5")(b) || strings.Contains(strings.ToUpper(b.Core), "RX")
		}},
		{"Renesas RL78", "RL78/R5F1*", func(b chipBrief) bool {
			return nameHasAny("R5F1")(b) || strings.Contains(strings.ToUpper(b.Core), "RL78")
		}},
		{"Infineon XMC", "XMC*", nameHasAny("XMC")},
		{"Infineon PSoC", "CY8C*", func(b chipBrief) bool {
			return nameHasAny("CY8C")(b) || strings.Contains(strings.ToUpper(b.FamilyLabel), "PSOC")
		}},
		{"WCH CH32V", "CH32V*", nameHasAny("CH32V")},
		{"WCH CH32F", "CH32F*", nameHasAny("CH32F")},
		{"Nuvoton M0/M4", "M031/M480 等", func(b chipBrief) bool {
			return strings.Contains(strings.ToLower(b.Vendor), "nuvoton")
		}},
		{"GD32 其他系列", "GD32*", nameHasAny("GD32")},
		{"APM32", "APM32*", nameHasAny("APM32")},
		{"HC32", "HC32*", nameHasAny("HC32")},
		{"MM32", "MM32*", nameHasAny("MM32")},
		{"N32", "N32*", nameHasAny("N32")},
		{"BL602/BL808", "BL602/BL808*", nameHasAny("BL602", "BL808")},
		{"WinnerMicro W806", "W806*", nameHasAny("W806")},
	}
}

func BuildDeviceCoverageSummary() DeviceCoverageSummary {
	ensureChipCatalogReady()
	db := loadDeviceDB()
	summary := DeviceCoverageSummary{
		GeneratedAt:       time.Now().Format("2006-01-02"),
		DBSchemaVersion:   db.SchemaVersion,
		DBUpdated:         db.Updated,
		StatusCounts:      map[string]int{},
		StatusDefinitions: deviceStatusDefinitions,
	}
	for _, s := range validDeviceStatuses {
		summary.StatusCounts[s] = 0
	}
	vendorMap := map[string]*CoverageVendorBucket{}
	seen := map[string]bool{}
	for _, b := range chipBriefs {
		key := strings.ToLower(strings.TrimSpace(b.Name))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		summary.CatalogModels++
		if b.Curated {
			summary.CuratedModels++
		}
		status := coverageStatusForBrief(b)
		summary.StatusCounts[status]++
		v := strings.TrimSpace(b.Vendor)
		if v == "" {
			v = "Unknown"
		}
		vb := vendorMap[v]
		if vb == nil {
			vb = &CoverageVendorBucket{Vendor: v, Statuses: map[string]int{}}
			vendorMap[v] = vb
		}
		vb.Total++
		if b.Curated {
			vb.Curated++
		}
		vb.Statuses[status]++
	}
	summary.VendorCount = len(vendorMap)
	for _, vb := range vendorMap {
		summary.Vendors = append(summary.Vendors, *vb)
	}
	sort.Slice(summary.Vendors, func(i, j int) bool {
		if summary.Vendors[i].Total != summary.Vendors[j].Total {
			return summary.Vendors[i].Total > summary.Vendors[j].Total
		}
		return summary.Vendors[i].Vendor < summary.Vendors[j].Vendor
	})

	specs := targetMCUFamilies()
	summary.TargetFamilies = make([]CoverageFamilyBucket, 0, len(specs))
	for _, spec := range specs {
		bucket := CoverageFamilyBucket{Label: spec.Label, MatchHint: spec.MatchHint, Statuses: map[string]int{}}
		for _, b := range chipBriefs {
			if !spec.match(b) {
				continue
			}
			bucket.Total++
			if b.Curated {
				bucket.Curated++
			}
			status := coverageStatusForBrief(b)
			bucket.Statuses[status]++
			if len(bucket.Examples) < 4 && !coverageHasString(bucket.Examples, b.Name) {
				bucket.Examples = append(bucket.Examples, b.Name)
			}
		}
		summary.TargetFamilies = append(summary.TargetFamilies, bucket)
	}
	return summary
}

func coverageHasString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// WriteDeviceCoverageReport writes docs/device-coverage.html and
// docs/device-coverage.json. The dashboard is a pure static page (no external
// JS/CDN) so it works offline and in CI artifacts.
func WriteDeviceCoverageReport(outDir string) (DeviceCoverageSummary, error) {
	summary := BuildDeviceCoverageSummary()
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return summary, err
	}
	raw, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return summary, err
	}
	if err := os.WriteFile(filepath.Join(outDir, "device-coverage.json"), append(raw, '\n'), 0o644); err != nil {
		return summary, err
	}
	htmlDoc := renderDeviceCoverageHTML(summary)
	if err := os.WriteFile(filepath.Join(outDir, "device-coverage.html"), []byte(htmlDoc), 0o644); err != nil {
		return summary, err
	}
	return summary, nil
}

func renderDeviceCoverageHTML(s DeviceCoverageSummary) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"zh-CN\"><head><meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">\n")
	b.WriteString("<title>TileMCU 器件覆盖率看板</title>\n<style>")
	b.WriteString(":root{--bg:#0d1424;--card:#151f35;--line:#263654;--text:#e2ebfa;--muted:#8fa7c9;--accent:#54b7ff;--ok:#27c48b;--warn:#f0b429;--bad:#f0566c}")
	b.WriteString("*{box-sizing:border-box}body{margin:0;padding:28px;background:var(--bg);color:var(--text);font:14px/1.55 system-ui,-apple-system,'Segoe UI',sans-serif}")
	b.WriteString("h1{margin:0 0 6px;font-size:26px}h2{margin:28px 0 12px;font-size:18px}.sub{color:var(--muted);margin-bottom:20px}")
	b.WriteString(".cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px}.card{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:14px}")
	b.WriteString(".card .k{color:var(--muted);font-size:12px}.card .v{font-size:24px;font-weight:700;margin-top:4px}")
	b.WriteString(".table-wrap{overflow:auto;border:1px solid var(--line);border-radius:10px;background:var(--card)}table{width:100%;border-collapse:collapse;font-size:13px}")
	b.WriteString("th,td{padding:9px 12px;text-align:left;border-bottom:1px solid var(--line);white-space:nowrap}th{color:var(--muted);font-weight:600;background:#111a2d;position:sticky;top:0}")
	b.WriteString("tr:last-child td{border-bottom:0}.pill{display:inline-block;padding:1px 8px;border-radius:999px;font-size:12px;margin-right:4px;border:1px solid var(--line)}")
	b.WriteString(".s-verified{color:#8ff0c8}.s-ported{color:#8bd3ff}.s-selection_only{color:#ffd780}.s-unsupported{color:#ff9aa9}")
	b.WriteString(".note{margin-top:12px;color:var(--muted);font-size:12px}.examples{color:var(--muted);white-space:normal;max-width:420px}")
	b.WriteString("</style></head><body>\n")
	b.WriteString("<h1>TileMCU 器件覆盖率看板</h1>\n")
	b.WriteString(fmt.Sprintf("<div class=\"sub\">生成日期 %s · 外部器件数据库 schema v%d · 更新 %s · 状态口径：verified &gt; ported &gt; selection_only &gt; unsupported</div>\n",
		html.EscapeString(s.GeneratedAt), s.DBSchemaVersion, html.EscapeString(s.DBUpdated)))
	b.WriteString("<div class=\"cards\">\n")
	cards := []struct{ k, v string }{
		{"目录总型号", fmt.Sprintf("%d", s.CatalogModels)},
		{"已纳入固件支持（curated）", fmt.Sprintf("%d", s.CuratedModels)},
		{"目录厂商数", fmt.Sprintf("%d", s.VendorCount)},
		{"ported / verified", fmt.Sprintf("%d / %d", s.StatusCounts[DeviceStatusPorted], s.StatusCounts[DeviceStatusVerified])},
		{"selection_only", fmt.Sprintf("%d", s.StatusCounts[DeviceStatusSelectionOnly])},
		{"unsupported", fmt.Sprintf("%d", s.StatusCounts[DeviceStatusUnsupported])},
	}
	for _, c := range cards {
		b.WriteString(fmt.Sprintf("<div class=\"card\"><div class=\"k\">%s</div><div class=\"v\">%s</div></div>\n", html.EscapeString(c.k), html.EscapeString(c.v)))
	}
	b.WriteString("</div>\n")

	b.WriteString("<h2>目标 MCU 家族覆盖</h2>\n<div class=\"table-wrap\"><table><thead><tr><th>家族</th><th>匹配规则</th><th>目录型号</th><th>curated</th><th>状态分布</th><th>示例</th></tr></thead><tbody>\n")
	for _, f := range s.TargetFamilies {
		var pills strings.Builder
		for _, st := range validDeviceStatuses {
			if n := f.Statuses[st]; n > 0 {
				pills.WriteString(fmt.Sprintf("<span class=\"pill s-%s\">%s %d</span>", st, st, n))
			}
		}
		ex := strings.Join(f.Examples, ", ")
		if len(ex) > 180 {
			ex = ex[:180] + "…"
		}
		b.WriteString(fmt.Sprintf("<tr><td>%s</td><td>%s</td><td>%d</td><td>%d</td><td>%s</td><td class=\"examples\">%s</td></tr>\n",
			html.EscapeString(f.Label), html.EscapeString(f.MatchHint), f.Total, f.Curated, pills.String(), html.EscapeString(ex)))
	}
	b.WriteString("</tbody></table></div>\n<div class=\"note\">说明：目录型号为 10,000+ 选型目录条目，只有 curated 且状态为 ported/verified 的型号才会进入固件支持列表；selection_only 仅代表“能搜到/能选型”，不代表驱动已移植。</div>\n")

	b.WriteString("<h2>厂商覆盖（按目录型号数排序）</h2>\n<div class=\"table-wrap\"><table><thead><tr><th>厂商</th><th>目录型号</th><th>curated</th><th>状态分布</th></tr></thead><tbody>\n")
	for _, v := range s.Vendors {
		var pills strings.Builder
		for _, st := range validDeviceStatuses {
			if n := v.Statuses[st]; n > 0 {
				pills.WriteString(fmt.Sprintf("<span class=\"pill s-%s\">%s %d</span>", st, st, n))
			}
		}
		b.WriteString(fmt.Sprintf("<tr><td>%s</td><td>%d</td><td>%d</td><td>%s</td></tr>\n",
			html.EscapeString(v.Vendor), v.Total, v.Curated, pills.String()))
	}
	b.WriteString("</tbody></table></div>\n")

	b.WriteString("<h2>状态定义</h2>\n<div class=\"table-wrap\"><table><thead><tr><th>状态</th><th>数量</th><th>含义</th></tr></thead><tbody>\n")
	for _, st := range validDeviceStatuses {
		b.WriteString(fmt.Sprintf("<tr><td>%s</td><td>%d</td><td>%s</td></tr>\n", st, s.StatusCounts[st], html.EscapeString(s.StatusDefinitions[st])))
	}
	b.WriteString("</tbody></table></div>\n</body></html>\n")
	return b.String()
}
