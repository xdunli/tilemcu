package main

import (
	"strings"
	"testing"
)

func testPinToolsTemplate(t *testing.T) *Project {
	t.Helper()
	tpl := TemplateByID("charging-zone-gas-warning")
	if tpl == nil {
		t.Fatal("missing template charging-zone-gas-warning")
	}
	p := tpl.Build()
	if p == nil {
		t.Fatal("template build returned nil project")
	}
	return p
}

func testFreeGPIOPin(t *testing.T, p *Project) string {
	t.Helper()
	chip := ChipByName(p.Chip)
	if chip == nil {
		t.Fatalf("unknown chip %s", p.Chip)
	}
	used := map[string]bool{}
	for _, u := range collectPinUses(p) {
		used[u.Pin] = true
	}
	for _, pin := range chip.Pins {
		if chip.KindOfPin(pin) == "gpio" && !used[pin] {
			return pin
		}
	}
	t.Fatalf("no free GPIO pin on %s", chip.Name)
	return ""
}

func TestRemapPinInProjectReplacesAllReferences(t *testing.T) {
	p := testPinToolsTemplate(t)
	uses := collectPinUses(p)
	if len(uses) == 0 {
		t.Fatal("template should use at least one pin")
	}
	from := uses[0].Pin
	to := testFreeGPIOPin(t, p)
	beforeErrors := countProjectErrors(ValidateProject(p))
	res, err := RemapPinInProject(p, from, to)
	if err != nil {
		t.Fatalf("remap failed: %v", err)
	}
	if res.Changes == 0 {
		t.Fatalf("expected changes remapping %s -> %s", from, to)
	}
	for _, u := range collectPinUses(p) {
		if u.Pin == from {
			t.Fatalf("pin %s still referenced by %s / %s after remap", from, u.RoutineName, u.BlockLabel)
		}
	}
	foundTarget := false
	for _, u := range collectPinUses(p) {
		if u.Pin == to {
			foundTarget = true
			break
		}
	}
	if !foundTarget {
		t.Fatalf("target pin %s not referenced after remap", to)
	}
	if res.ErrorsAfter > beforeErrors {
		t.Fatalf("remap to free pin should not add conflicts: before=%d after=%d %v", beforeErrors, res.ErrorsAfter, res.IssuesAfter)
	}
	if res.ErrorsBefore != beforeErrors {
		t.Fatalf("errorsBefore=%d want %d", res.ErrorsBefore, beforeErrors)
	}
}

func TestRemapPinRejectsInvalidTarget(t *testing.T) {
	p := testPinToolsTemplate(t)
	uses := collectPinUses(p)
	if len(uses) == 0 {
		t.Fatal("template should use at least one pin")
	}
	from := uses[0].Pin
	if _, err := RemapPinInProject(p, from, "NOT_A_PIN"); err == nil {
		t.Fatal("expected unknown target pin error")
	}
	if _, err := RemapPinInProject(p, from, from); err == nil {
		t.Fatal("expected identical pin error")
	}
	chip := ChipByName(p.Chip)
	for _, pin := range chip.Pins {
		if chip.KindOfPin(pin) == "system" {
			if _, err := RemapPinInProject(p, from, pin); err == nil {
				t.Fatalf("system pin %s should be rejected as remap target", pin)
			}
			break
		}
	}
}

func TestAutoFixPinConflictsRepairsInjectedConflict(t *testing.T) {
	base := testPinToolsTemplate(t)
	baseUses := collectPinUses(base)
	if len(baseUses) < 2 {
		t.Fatalf("template needs at least two used pins, got %d", len(baseUses))
	}
	var p *Project
	var conflictBefore int
	found := false
	for i := 0; i < len(baseUses) && !found; i++ {
		for j := 0; j < len(baseUses); j++ {
			if i == j || baseUses[i].Pin == baseUses[j].Pin {
				continue
			}
			probe := base.DeepCopy()
			res, err := RemapPinInProject(probe, baseUses[i].Pin, baseUses[j].Pin)
			if err != nil {
				continue
			}
			if res.ErrorsAfter > res.ErrorsBefore {
				p = probe
				conflictBefore = res.ErrorsAfter
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("could not inject a pin conflict for auto-fix test")
	}
	applied, remaining := AutoFixPinConflicts(p)
	if len(applied) == 0 {
		t.Fatalf("expected auto-fix to repair injected conflict (errors=%d)", conflictBefore)
	}
	if remaining >= conflictBefore {
		t.Fatalf("auto-fix should reduce errors: before=%d after=%d applied=%v", conflictBefore, remaining, applied)
	}
	for _, fx := range applied {
		if strings.TrimSpace(fx.BlockID) == "" || strings.TrimSpace(fx.Field) == "" || fx.Before == fx.After {
			t.Fatalf("unexpected fix record: %+v", fx)
		}
	}
}

func TestPinMapMarkdownAndCSV(t *testing.T) {
	p := testPinToolsTemplate(t)
	rows := ProjectPinMapRows(p)
	if len(rows) == 0 {
		t.Fatal("expected pin map rows")
	}
	pin := rows[0].Pin
	md := PinMapMarkdown(p)
	for _, want := range []string{"引脚接线清单", "| 引脚 |", pin, p.Chip} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
	// Rows should be sorted by port name then pin number.
	for i := 1; i < len(rows); i++ {
		pi, ni, si := pinPortLine(rows[i-1].Pin)
		pj, nj, sj := pinPortLine(rows[i].Pin)
		if pi > pj || (pi == pj && (ni > nj || (ni == nj && si > sj))) {
			t.Fatalf("rows not sorted: %s before %s", rows[i-1].Pin, rows[i].Pin)
		}
	}
	csvText := PinMapCSV(p)
	if !strings.Contains(csvText, "引脚,占用类型,模块/信号,画布,积木") || !strings.Contains(csvText, pin) {
		t.Fatalf("unexpected csv:\n%s", csvText)
	}
}

func TestTidyProjectLayoutsAllRoutines(t *testing.T) {
	p := testPinToolsTemplate(t)
	res := TidyProject(p, true, true)
	if len(res.LayoutRoutines) != len(p.Routines) {
		t.Fatalf("layout routines=%d want %d", len(res.LayoutRoutines), len(p.Routines))
	}
}
