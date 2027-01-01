package main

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
// drifting from the browser JSON chunks. Both first-batch (7,500) and
// second-batch (9,000) parts must expose identical fields, including
// datasheet/driverDir and the verified reference fields.
func TestGapPartsNativeTSVParityWithJSON(t *testing.T) {
	batch1 := loadJSONParts(t, "assets/lazy/gap_parts.json")
	batch2 := loadJSONParts(t, "assets/lazy/gap_parts_v2.json")
	if len(batch1) != 7500 || len(batch2) != 9000 {
		t.Fatalf("parts JSON lengths batch1=%d batch2=%d, want 7500 / 9000", len(batch1), len(batch2))
	}
	if got := len(ListParts()); got != 16500 {
		t.Fatalf("ListParts()=%d, want 16500", got)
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
	check("batch1", parseGapPartsTSV(gapPartsTSV), batch1)
	check("batch2", parseGapPartsTSV(gapPartsV2TSV), batch2)
}

// TestGapPartsReferenceFieldsAreHonest ensures placeholder marketplace links
// are never presented as official URLs or datasheets, and every part marks its
// real driver status (ported path or explicit unsupported reason).
func TestGapPartsReferenceFieldsAreHonest(t *testing.T) {
	urls, sdks, _ := loadGapPartRefCSVLinks(t)
	for _, p := range ListParts() {
		if p.DriverDir == "" {
			t.Errorf("part %q has empty driverDir", p.Name)
		}
		if strings.Contains(strings.ToLower(p.Datasheet), "lcsc.com") {
			t.Errorf("part %q uses LCSC product page as datasheet", p.Name)
		}
		if strings.Contains(strings.ToLower(p.OfficialURL), "lcsc.com") {
			t.Errorf("part %q uses LCSC product page as officialUrl", p.Name)
		}
		if p.OfficialURL != "" {
			for _, u := range strings.Split(p.OfficialURL, " ; ") {
				if !urls[u] {
					t.Errorf("part %q officialUrl not in verified CSV: %q", p.Name, u)
				}
			}
		}
		if p.OfficialSDK != "" && !strings.HasPrefix(p.OfficialSDK, "不需要 SDK") &&
			!strings.HasPrefix(p.OfficialSDK, "不适用") && !strings.HasPrefix(p.OfficialSDK, "未核对") && !sdks[p.OfficialSDK] {
			t.Errorf("part %q officialSdk is neither verified CSV nor explicit not-applicable/not-checked marker: %q", p.Name, p.OfficialSDK)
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