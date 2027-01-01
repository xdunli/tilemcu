package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestGapSensorRefCoverage asserts the structured reference fields (official SDK,
// official URL, usage note) landed on all 32 gap-catalog sensor families, and
// that the old template Summary was replaced with practical guidance.
func TestGapSensorRefCoverage(t *testing.T) {
	families := gapPartsSensorFamilies
	if len(families) != 32 {
		t.Fatalf("gap sensor families = %d, want 32", len(families))
	}
	sdk, url, usage, summary := 0, 0, 0, 0
	noSDK, noURL, noUsage := []string{}, []string{}, []string{}
	for _, c := range families {
		if strings.TrimSpace(c.OfficialSDK) != "" {
			sdk++
		} else {
			noSDK = append(noSDK, c.ID)
		}
		if strings.TrimSpace(c.OfficialURL) != "" {
			url++
		} else {
			noURL = append(noURL, c.ID)
		}
		if strings.TrimSpace(c.UsageNote) != "" {
			usage++
		} else {
			noUsage = append(noUsage, c.ID)
		}
		if !strings.HasPrefix(c.Summary, "10,000 真实器件缺口目录：") &&
			strings.Contains(c.Summary, "款") && (strings.Contains(c.Summary, c.UsageNote[:min(len(c.UsageNote), 12)]) || strings.Contains(c.Summary, "官方资料")) {
			summary++
		}
	}
	t.Logf("gap sensor refs: OfficialSDK=%d/32 OfficialURL=%d/32 UsageNote=%d/32 PracticalSummary=%d/32",
		sdk, url, usage, summary)
	t.Logf("families without official URL: %v", noURL)
	if sdk != 32 {
		t.Errorf("OfficialSDK coverage %d/32, want 32; missing: %v", sdk, noSDK)
	}
	if url < 29 {
		t.Errorf("OfficialURL coverage %d/32 < 29; missing: %v", url, noURL)
	}
	if usage != 32 {
		t.Errorf("UsageNote coverage %d/32, want 32; missing: %v", usage, noUsage)
	}
	if summary != 32 {
		t.Errorf("practical Summary coverage %d/32, want 32 (old template sentence remains)", summary)
	}
}

// TestGapSensorRefSparklines checks that the generated gap_sensors.json carries
// the same fields as the decoded ComponentSpec list (native decoder parity).
func TestGapSensorRefSparklines(t *testing.T) {
	raw, err := os.ReadFile("assets/lazy/gap_sensors.json")
	if err != nil {
		t.Fatalf("read gap_sensors.json: %v", err)
	}
	var decoded []struct {
		ID          string `json:"ID"`
		OfficialSDK string `json:"OfficialSDK"`
		OfficialURL string `json:"OfficialURL"`
		UsageNote   string `json:"UsageNote"`
		Summary     string `json:"Summary"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal gap_sensors.json: %v", err)
	}
	if len(decoded) != 32 {
		t.Fatalf("gap_sensors.json families = %d, want 32", len(decoded))
	}
	byID := map[string]ComponentSpec{}
	for _, c := range gapPartsSensorFamilies {
		byID[c.ID] = c
	}
	for _, d := range decoded {
		c, ok := byID[d.ID]
		if !ok {
			t.Errorf("decoded family %q not found in componentDB", d.ID)
			continue
		}
		if c.Summary != d.Summary || c.OfficialSDK != d.OfficialSDK || c.OfficialURL != d.OfficialURL || c.UsageNote != d.UsageNote {
			t.Errorf("%s: decoded ComponentSpec reference fields differ from gap_sensors.json", d.ID)
		}
	}
}

func gapSensorRefByID(t *testing.T, id string) ComponentSpec {
	t.Helper()
	for _, c := range gapPartsSensorFamilies {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("sensor family %q not found", id)
	return ComponentSpec{}
}

// TestGapSensorRefSpots asserts the CSV-provided protocol / conversion / bus
// guidance is visible on the representative families.
func TestGapSensorRefSpots(t *testing.T) {
	cases := []struct {
		id                 string
		wantIface, wantBus string
		wantInSummary      []string
		wantInNote         []string
	}{
		{
			id: "gap_parts_s25", wantIface: "ADC", wantBus: "ADC1",
			wantInSummary: []string{"光敏电阻", "分压", "ADC"},
			wantInNote:    []string{"分压", "ADC", "暗阻", "亮阻"},
		},
		{
			id: "gap_parts_s26", wantIface: "ADC", wantBus: "ADC1",
			wantInSummary: []string{"NTC 热敏电阻", "B 值公式", "Steinhart-Hart"},
			wantInNote:    []string{"1/T=1/T0+ln(R/R0)/B", "Steinhart-Hart"},
		},
		{
			id: "gap_parts_s28", wantIface: "GPIO", wantBus: "GPIO",
			wantInSummary: []string{"霍尔开关", "高低电平", "GPIO"},
			wantInNote:    []string{"高低电平", "GPIO"},
		},
		{
			id: "gap_parts_s9", wantIface: "I2C", wantBus: "I2C1",
			wantInSummary: []string{"环境光传感器", "lux"},
			wantInNote:    []string{"lux", "AS7341"},
		},
		{
			id: "gap_parts_s17", wantIface: "none", wantBus: "GPIO",
			wantInSummary: []string{"图像传感器", "DVP", "SCCB", "共 21 款型号"},
			wantInNote:    []string{"DVP", "SCCB"},
		},
	}
	for _, tc := range cases {
		c := gapSensorRefByID(t, tc.id)
		if c.Interface != tc.wantIface || c.DefaultBus != tc.wantBus {
			t.Errorf("%s Interface/DefaultBus = %q/%q, want %q/%q", tc.id, c.Interface, c.DefaultBus, tc.wantIface, tc.wantBus)
		}
		for _, needle := range tc.wantInSummary {
			if !strings.Contains(c.Summary, needle) {
				t.Errorf("%s Summary missing %q: %q", tc.id, needle, c.Summary)
			}
		}
		for _, needle := range tc.wantInNote {
			if !strings.Contains(c.UsageNote, needle) {
				t.Errorf("%s UsageNote missing %q: %q", tc.id, needle, c.UsageNote)
			}
		}
		if c.OfficialSDK == "" {
			t.Errorf("%s OfficialSDK empty", tc.id)
		}
		t.Logf("%s spot: iface=%s bus=%s | SDK=%q | URL=%q | Summary=%q",
			tc.id, c.Interface, c.DefaultBus, c.OfficialSDK, c.OfficialURL, c.Summary)
	}
}

// TestGapSensorRefCLIViews checks that the CLI component JSON/text view surfaces
// the new fields, and that inspector help text includes them.
func TestGapSensorRefCLIViews(t *testing.T) {
	c := gapSensorRefByID(t, "gap_parts_s26")
	view := cliComponentViewFor(c, true)
	if view.OfficialSDK != c.OfficialSDK || view.OfficialURL != c.OfficialURL || view.UsageNote != c.UsageNote {
		t.Errorf("cliComponentViewFor(%s) dropped reference fields", c.ID)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"officialSdk"`, `"officialUrl"`, `"usageNote"`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("cliComponentView JSON missing %s", key)
		}
	}
	help := ComponentHelpText(c.ID)
	for _, needle := range []string{"官方SDK/资料：", "官方链接：", "调用要点：", "Steinhart-Hart"} {
		if !strings.Contains(help, needle) {
			t.Errorf("ComponentHelpText(%s) missing %q", c.ID, needle)
		}
	}
	var out strings.Builder
	if code := cliRunComponent([]string{c.ID}, &out, &out); code != 0 {
		t.Fatalf("cliRunComponent(%s) = %d", c.ID, code)
	}
	for _, needle := range []string{"官方SDK/资料：" + c.OfficialSDK, "官方链接：" + c.OfficialURL, "调用要点：" + c.UsageNote} {
		if !strings.Contains(out.String(), needle) {
			t.Errorf("cliRunComponent(%s) text missing %q", c.ID, needle)
		}
	}
	t.Logf("cli component view: officialSdk/officialUrl/usageNote present in JSON + detail text")
}
