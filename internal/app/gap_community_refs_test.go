package app

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

var gapCommunityRefsCSV = testDataPath("gap-catalog/TileMCU-社区开源资料核验清单.csv")

func readCommunityCSV(t *testing.T) []map[string]string {
	t.Helper()
	f, err := os.Open(gapCommunityRefsCSV)
	if err != nil {
		t.Skipf("optional community CSV unavailable: %v", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read community CSV: %v", err)
	}
	if len(recs) < 2 {
		t.Fatalf("community CSV too short: %d rows", len(recs))
	}
	head := recs[0]
	out := make([]map[string]string, 0, len(recs)-1)
	for _, rec := range recs[1:] {
		row := map[string]string{}
		for i, h := range head {
			h = strings.TrimPrefix(strings.TrimSpace(h), "\ufeff")
			if i < len(rec) {
				row[h] = strings.TrimSpace(rec[i])
			}
		}
		if row["scope"] == "" && row["key"] == "" {
			continue
		}
		out = append(out, row)
	}
	return out
}

func TestGapCommunityRefsCSVVerified(t *testing.T) {
	rows := readCommunityCSV(t)
	if len(rows) < 142 {
		t.Fatalf("community CSV rows = %d, want >= 142", len(rows))
	}
	byScope := map[string]int{}
	for i, row := range rows {
		byScope[row["scope"]]++
		ev := row["evidence"]
		if !strings.Contains(ev, "200") {
			t.Fatalf("row %d (%s/%s) evidence missing 200: %q", i+2, row["scope"], row["key"], ev)
		}
		if row["communitySdk"] == "" || row["communityUrl"] == "" {
			t.Fatalf("row %d (%s/%s) missing sdk/url", i+2, row["scope"], row["key"])
		}
		if !strings.HasPrefix(row["communityUrl"], "http") {
			t.Fatalf("row %d (%s/%s) bad url: %q", i+2, row["scope"], row["key"], row["communityUrl"])
		}
	}
	if byScope["module"] < 36 || byScope["sensor"] != 3 || byScope["part"] < 103 {
		t.Fatalf("community CSV scopes = %v, want module>=36 sensor==3 part>=103", byScope)
	}
	t.Logf("community refs: total=%d scopes=%v", len(rows), byScope)
}

func TestGapCommunityRefsNoPending(t *testing.T) {
	modsRaw, err := os.ReadFile("assets/lazy/gap_modules.json")
	if err != nil {
		t.Fatalf("read gap_modules.json: %v", err)
	}
	var mods []map[string]any
	if err := json.Unmarshal(modsRaw, &mods); err != nil {
		t.Fatalf("parse gap_modules.json: %v", err)
	}
	pending, noURL := 0, 0
	for _, m := range mods {
		note, _ := m["UsageNote"].(string)
		url, _ := m["OfficialURL"].(string)
		if strings.Contains(note, "待确认厂商资料") {
			pending++
		}
		if strings.TrimSpace(url) == "" {
			noURL++
		}
	}
	if pending != 0 {
		t.Fatalf("gap_modules pending 待确认厂商资料 = %d, want 0", pending)
	}
	if noURL != 0 {
		t.Fatalf("gap_modules OfficialURL empty = %d, want 0", noURL)
	}

	sensorsRaw, err := os.ReadFile("assets/lazy/gap_sensors.json")
	if err != nil {
		t.Fatalf("read gap_sensors.json: %v", err)
	}
	var sensors []map[string]any
	if err := json.Unmarshal(sensorsRaw, &sensors); err != nil {
		t.Fatalf("parse gap_sensors.json: %v", err)
	}
	for _, s := range sensors {
		url, _ := s["OfficialURL"].(string)
		if strings.TrimSpace(url) == "" {
			t.Fatalf("sensor %v missing OfficialURL", s["ID"])
		}
	}
	t.Logf("community refs applied: modules=%d noPending/noURL, sensors=%d with URL", len(mods), len(sensors))
}
