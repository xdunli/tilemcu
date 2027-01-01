//go:build !js

package main

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// gapRefExtractBand independently mirrors the model-name → band contract enforced
// by cmd/gapgen.inferBandFromName. It is intentionally duplicated here so the test
// verifies the generated JSON against the intended rule (not against a helper that
// could hide a regression).
func gapRefExtractBand(name string) string {
	u := strings.ToUpper(strings.TrimSpace(name))
	for _, tok := range []string{"NRF9151", "NRF915", "EG915", "EG916", "EG912",
		"DP9900", "SK4400", "TX-9005", "JC4020"} {
		if strings.Contains(u, tok) {
			return ""
		}
	}
	if strings.Contains(u, "2.4G") || strings.Contains(u, "2.4S") || strings.Contains(u, "2G4") {
		return "2.4G"
	}
	labels := map[string]string{
		"315": "315", "400": "400", "433": "433", "470": "470", "490": "490",
		"580": "580", "868": "868", "900": "900", "915": "915", "923": "923", "2400": "2.4G",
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
		if label, ok := labels[u[i:j]]; ok {
			var prev, prev2 byte
			if i > 0 {
				prev = u[i-1]
			}
			if i > 1 {
				prev2 = u[i-2]
			}
			explicit := i == 0 || prev == '-' || prev == '_' || prev == '('
			sField := prev == 'S' && prev2 >= '0' && prev2 <= '9' && label != "2.4G"
			if explicit || sField {
				return label
			}
		}
		i = j
	}
	return ""
}

func gapModuleByName(t *testing.T, name string) ModuleSpec {
	t.Helper()
	for _, m := range gapModules() {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("gap module %q not found in catalog", name)
	return ModuleSpec{}
}

// TestGapFreqFillRepresentative pins the model-name → band fill for the
// representative models named in the task (and a handful of extra families).
func TestGapFreqFillRepresentative(t *testing.T) {
	want := map[string]string{
		"E22-900M22S":     "900",
		"E22-900M30S":     "900",
		"E22-900M33S":     "900",
		"E07-900MM10S":    "900",
		"E50-900NW20SX":   "900",
		"E52-400NW22S":    "400",
		"E29-400T22S":     "400",
		"VG3411S868N0S1":  "868",
		"VG4130S868N0S1":  "868",
		"VG3411S915N0S1":  "915",
		"VG2342S915N0M1":  "915",
		"VG3411S490N0S1":  "490",
		"VG6244S580X0M1":  "580",
		"Ra-08H(915)":     "915",
		"RF4432PRO-868":   "868",
		"LR68NA-C-915":    "915",
		"AN1312-UA-A-868": "868",
		"Far-T3_315":      "315",
		"SI24R1PATR2.4S":  "2.4G",
	}
	for name, band := range want {
		m := gapModuleByName(t, name)
		if m.Frequency != band {
			t.Errorf("%s: Frequency=%q, want %q", name, m.Frequency, band)
		}
	}
}

// TestGapFreqFillGuards verifies that chip/part-series numbers that merely look
// like a band are never mistaken for one. These must stay empty (or keep their
// own non-band label), never become 315/400/868/900/915.
func TestGapFreqFillGuards(t *testing.T) {
	type guard struct {
		name    string
		cat     string
		mustNot []string
	}
	guards := []guard{
		{"NRF9151-LACA-R", "sub1g", []string{"915", "900", "868"}},
		{"EG915NEUAC-N06-SNNSA", "cellular", []string{"915"}},
		{"EG915NEUAP-N06-SGNSA", "cellular", []string{"915"}},
		{"EG915UEUAC-N05-SNNSA", "cellular", []string{"915"}},
		{"DP9900LP-5V", "wired_bus", []string{"900"}},
		{"DP9900MTB-5V1.8A", "wired_bus", []string{"900"}},
		{"DP9900M-5V", "wired_bus", []string{"900"}},
		{"SK4400S", "wired_bus", []string{"400", "433"}},
		{"TX-9005-1.2A", "generic_at", []string{"900"}},
		{"JC4020B12HC1-B868", "generic_at", []string{"868"}},
	}
	for _, g := range guards {
		m := gapModuleByName(t, g.name)
		if m.Category != g.cat {
			t.Errorf("%s: Category=%q, want %q", g.name, m.Category, g.cat)
		}
		for _, bad := range g.mustNot {
			if m.Frequency == bad {
				t.Errorf("%s: Frequency=%q is fabricated from a chip/series number, must not be %q",
					g.name, m.Frequency, bad)
			}
		}
		// And the reference extractor must never pull a band out of these names.
		if got := gapRefExtractBand(g.name); got != "" {
			t.Errorf("%s: reference extractor returned %q, want empty", g.name, got)
		}
	}
}

// TestGapFreqFillAudit is the human-review checklist. For every gap module in the
// sub1g / lora buckets, it recomputes the name-derived band and:
//   - asserts gapgen filled exactly that band whenever the name carries a clear
//     band position (so the fill is both complete and consistent), and
//   - prints each name → band with the explicit context substring, so a reviewer
//     can spot-check that nothing was invented.
func TestGapFreqFillAudit(t *testing.T) {
	var filled []string
	for _, m := range gapModules() {
		if m.Category != "sub1g" && m.Category != "lora" {
			continue
		}
		band := gapRefExtractBand(m.Name)
		if band == "" {
			continue
		}
		// The name clearly carries a band: gapgen must have filled it to the same
		// band (it must not have left it empty, nor picked a different band).
		if m.Frequency != band {
			t.Errorf("%s: Frequency=%q, want %q (name-derived)", m.Name, m.Frequency, band)
		}
		ctx := gapBandContext(m.Name, band)
		filled = append(filled, m.Name+" -> "+band+"   ["+ctx+"]")
	}
	sort.Strings(filled)
	t.Logf("name-derived freq fills (%d):", len(filled))
	for _, line := range filled {
		t.Logf("  %s", line)
	}
	// Sanity floor: the task expects ~30-50 confident fills; guard against a
	// regression that silently drops them all.
	if len(filled) < 35 {
		t.Errorf("only %d name-derived fills, want >= 35", len(filled))
	}
}

// gapBandContext returns the substring of name that proves the band sits in an
// explicit position (e.g. "-900", "S868N", "(915)", "_315", "2.4S").
func gapBandContext(name, band string) string {
	u := strings.ToUpper(name)
	if band == "2.4G" {
		for _, tok := range []string{"2.4G", "2.4S"} {
			if i := strings.Index(u, tok); i >= 0 {
				return name[i : i+len(tok)]
			}
		}
		return "2.4?"
	}
	digits := band
	re := regexp.MustCompile(`[-_\(]?` + digits + `[A-Z0-9]?`)
	if m := re.FindString(u); m != "" {
		return m
	}
	return digits
}
