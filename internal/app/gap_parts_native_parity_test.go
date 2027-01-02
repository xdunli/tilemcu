package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func normalizeTSVText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// loadJSONParts reads one browser parts catalog JSON asset.
func loadJSONParts(t *testing.T, path string) []PartSpec {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var out []PartSpec
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return out
}

// TestGapPartsNativeTSVParityWithJSON guards the embedded native TSVs against
// drifting from the browser JSON chunks. The current on-disk snapshot is
// 7500 + 9000 + 12060 + 10049 = 38609 rows; v3 is the 19-column base TSV
// (12,060 rows incl. 436 modules + 252 sensors + 130 MCUs) parsed by
// parseGapPartsV3TSV with the same normalized PartSpec fields.
func TestGapPartsNativeTSVParityWithJSON(t *testing.T) {
	batch1 := loadJSONParts(t, "assets/lazy/gap_parts.json")
	batch2 := loadJSONParts(t, "assets/lazy/gap_parts_v2.json")
	batch3 := loadJSONParts(t, "assets/lazy/gap_parts_v3.json")
	batch4 := loadJSONParts(t, "assets/lazy/gap_parts_v4.json")
	if len(batch1) != 7500 || len(batch2) != 9000 || len(batch3) != 12060 || len(batch4) != 10049 {
		t.Fatalf("parts JSON lengths batch1=%d batch2=%d batch3=%d batch4=%d, want 7500 / 9000 / 12060 / 10049", len(batch1), len(batch2), len(batch3), len(batch4))
	}
	const wantTotal = 7500 + 9000 + 12060 + 10049 // 38609
	if got := len(ListParts()); got != wantTotal {
		t.Fatalf("ListParts()=%d, want %d", got, wantTotal)
	}
	check := func(label string, got, want []PartSpec) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: native=%d json=%d", label, len(got), len(want))
		}
		diffs := 0
		for i := range want {
			w, g := want[i], got[i]
			eqText := func(a, b string) bool { return normalizeTSVText(a) == normalizeTSVText(b) }
			if w.Name != g.Name || w.Domain != g.Domain || w.Category != g.Category ||
				w.Subcategory != g.Subcategory || w.Vendor != g.Vendor || w.Package != g.Package ||
				!eqText(w.Interface, g.Interface) || !eqText(w.KeyParams, g.KeyParams) ||
				w.PriceUSD != g.PriceUSD || w.Stock != g.Stock || w.LCSC != g.LCSC ||
				w.Preferred != g.Preferred || w.Priority != g.Priority ||
				!eqText(w.OfficialSDK, g.OfficialSDK) || !eqText(w.OfficialURL, g.OfficialURL) ||
				!eqText(w.Datasheet, g.Datasheet) || !eqText(w.DriverDir, g.DriverDir) ||
				!eqText(w.UsageNote, g.UsageNote) || w.NeedsSDK != g.NeedsSDK {
				if diffs < 10 {
					t.Errorf("%s part[%d] %q differs: native=%+v json=%+v", label, i, w.Name, g, w)
				}
				diffs++
			}
		}
		if diffs > 0 {
			t.Fatalf("%s native TSV differs from JSON in %d parts", label, diffs)
		}
	}
	check("batch1", parseGapPartsTSV(gapPartsCatalogTSV), batch1)
	check("batch2", parseGapPartsTSV(gapPartsV2TSV), batch2)
	check("batch3", parseGapPartsV3TSV(gapPartsV3TSV), batch3)
	check("batch4", parseGapPartsV4TSV(gapPartsV4TSV), batch4)
}

// TestGapPartsReferenceFieldsAreHonest ensures placeholder marketplace links
// are never presented as official URLs, and every part marks its real driver
// status (ported path or explicit unsupported reason).
// `datasheet` may bind a downloadable PDF/document copy (including a
// datasheet mirror snapshot); LCSC product-detail HTML pages are not
// datasheets and must never appear there.
// `officialUrl` remains restricted to the verified official-link CSV.
func TestGapPartsReferenceFieldsAreHonest(t *testing.T) {
	urls, sdks, _ := loadGapPartRefCSVLinks(t)
	// Verified community/open-source references (every URL/evidence checked 200)
	// are also allowed in officialUrl / officialSdk when no official link exists.
	if rows := readCommunityCSV(t); len(rows) > 0 {
		for _, r := range rows {
			if r["scope"] != "part" {
				continue
			}
			if r["communityUrl"] != "" {
				urls[r["communityUrl"]] = true
			}
			if r["communitySdk"] != "" {
				sdks[r["communitySdk"]] = true
			}
		}
	}
	isVerifiedDatasheet := func(u string) bool {
		lu := strings.ToLower(strings.TrimSpace(u))
		if lu == "" {
			return true
		}
		if strings.Contains(lu, "/product-detail/") || strings.HasSuffix(lu, ".html") {
			return false
		}
		return strings.Contains(lu, ".pdf") ||
			strings.Contains(lu, "/datasheet/") ||
			strings.Contains(lu, "pcbparts.dev/mcp/datasheet/c") ||
			strings.Contains(lu, "documentview/productdocument") ||
			strings.Contains(lu, "topics_file_download") ||
			strings.Contains(lu, "controller=attachment")
	}
	for _, p := range ListParts() {
		if p.DriverDir == "" {
			t.Errorf("part %q has empty driverDir", p.Name)
		}
		if p.Datasheet != "" && !isVerifiedDatasheet(p.Datasheet) && !urls[p.Datasheet] {
			t.Errorf("part %q datasheet is neither a verified PDF/document source nor official CSV URL: %q", p.Name, p.Datasheet)
		}
		if p.OfficialURL != "" {
			for _, u := range strings.Split(p.OfficialURL, " ; ") {
				u = strings.TrimSpace(u)
				if u == "" {
					continue
				}
				if !strings.HasPrefix(u, "http") {
					// Explicit "no public vendor URL" statement (batch3) is honest only
					// when it names the checked source / missing item.
					if !strings.Contains(u, "无原厂公开URL") && !strings.Contains(u, "已查证来源=") && !strings.Contains(u, "缺失=") {
						t.Errorf("part %q officialUrl has non-URL non-statement text: %q", p.Name, u)
					}
					continue
				}
				lu := strings.ToLower(u)
				if strings.Contains(lu, "lcsc.com") || strings.Contains(lu, "pcbparts.dev") {
					t.Errorf("part %q exposes distributor/mirror URL as officialUrl: %q", p.Name, u)
				}
				if !urls[u] && !(u == p.Datasheet && isVerifiedDatasheet(u)) {
					t.Errorf("part %q officialUrl not in verified official/community CSV or bound vendor document: %q", p.Name, u)
				}
			}
		}
		if p.OfficialSDK != "" && !strings.HasPrefix(p.OfficialSDK, "不需要 SDK") &&
			!strings.HasPrefix(p.OfficialSDK, "无需 MCU SDK") && !strings.HasPrefix(p.OfficialSDK, "未取得（需") &&
			!strings.HasPrefix(p.OfficialSDK, "不适用") && !strings.HasPrefix(p.OfficialSDK, "未核对") &&
			!strings.HasPrefix(p.OfficialSDK, "复用 TileMCU") && !sdks[p.OfficialSDK] {
			t.Errorf("part %q officialSdk is neither verified CSV nor explicit not-applicable/not-checked/pending marker: %q", p.Name, p.OfficialSDK)
		}
	}
}

func TestParseGapPartsTSV19Columns(t *testing.T) {
	row := "P19\t芯片\t主控芯片\t微控制器 MCU/MPU/SoC\tVendor\tQFN-32\tI2C\tPARAM\t1.5\t10\tC123\t1\tP0\tSDK-X\thttps://example.invalid/sdk\thttps://example.invalid/ds.pdf\t未移植（仅选型/库存；无专用驱动）\tNote\t1\n"
	header := "name\tdomain\tcategory\tsubcategory\tvendor\tpackage\tinterface\tkeyParams\tpriceUSD\tstock\tlcsc\tpreferred\tpriority\tofficialSdk\tofficialUrl\tdatasheet\tdriverDir\tusageNote\tneedsSdk\n"
	got := parseGapPartsTSV(header + row)
	if len(got) != 1 {
		t.Fatalf("parsed=%d, want 1", len(got))
	}
	p := got[0]
	if p.OfficialSDK != "SDK-X" || p.OfficialURL != "https://example.invalid/sdk" ||
		p.Datasheet != "https://example.invalid/ds.pdf" ||
		p.DriverDir != "未移植（仅选型/库存；无专用驱动）" ||
		p.UsageNote != "Note" || !p.NeedsSDK {
		t.Fatalf("19-column parse mismatch: %+v", p)
	}
}
