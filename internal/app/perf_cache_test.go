package app

import (
	"strings"
	"testing"
)

func TestProjectCachesReuseAndInvalidate(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	gen1 := a.generatedProjectForUI()
	if gen1 == nil || len(gen1.Files) == 0 {
		t.Fatal("generated preview should not be empty")
	}
	if gen2 := a.generatedProjectForUI(); gen2 != gen1 {
		t.Fatal("generated preview should reuse cached result while project is unchanged")
	}
	issues1 := a.projectIssuesForUI()
	if issues2 := a.projectIssuesForUI(); len(issues1) > 0 && len(issues2) > 0 && &issues1[0] != &issues2[0] {
		t.Fatal("project issues should reuse cached slice while project is unchanged")
	}
	paths1 := a.sourcePathsForUI()
	if paths2 := a.sourcePathsForUI(); len(paths1) > 0 && len(paths2) > 0 && &paths1[0] != &paths2[0] {
		t.Fatal("source path list should reuse cached slice while project is unchanged")
	}

	a.proj.Name += " 缓存失效测试"
	a.markEdit()
	if gen3 := a.generatedProjectForUI(); gen3 == gen1 {
		t.Fatal("generated preview cache must invalidate after markEdit")
	}
	issues3 := a.projectIssuesForUI()
	if len(issues1) > 0 && len(issues3) > 0 && &issues1[0] == &issues3[0] {
		t.Fatal("project issues cache must invalidate after markEdit")
	}
	paths3 := a.sourcePathsForUI()
	if len(paths1) > 0 && len(paths3) > 0 && &paths1[0] == &paths3[0] {
		t.Fatal("source paths cache must invalidate after markEdit")
	}
}

func TestChipSDKSummaryMatchesCatalog(t *testing.T) {
	cases := []struct {
		name      string
		wantLabel string
	}{
		{"STM32F103C8T6", "厂商 HAL"},
		{"STC8H8K64U", "Keil C51"},
		{"CH32V307VCT6", "RISC-V GCC"},
	}
	for _, tc := range cases {
		if tc.name == "STM32F103C8T6" && !hasLocalSDKPack("stm32f1-hal") {
			continue
		}
		s := ChipSDKSummary(tc.name)
		if !s.OK {
			t.Fatalf("%s should resolve to a device support package", tc.name)
		}
		if s.PackName == "" || s.Label == "" {
			t.Fatalf("%s has incomplete SDK summary: %+v", tc.name, s)
		}
		if tc.wantLabel != "" && s.Label != tc.wantLabel {
			t.Fatalf("%s SDK label=%q want %q (pack=%s)", tc.name, s.Label, tc.wantLabel, s.PackName)
		}
		if again := ChipSDKSummary(tc.name); again != s {
			t.Fatalf("%s cached SDK summary changed: %+v vs %+v", tc.name, again, s)
		}
	}
	if hasLocalSDKPack("stm32f1-hal") {
		if s := ChipSDKSummary("STM32F103C8T6"); s.PackID == "" || s.Target == "" {
			t.Fatalf("SDK summary should expose pack id and target for tooltips: %+v", s)
		}
	}
}

func TestPaletteSearchCacheStable(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	d1 := a.paletteSearchFor("Ra-01")
	if d1 == nil || len(d1.modelResults) == 0 {
		t.Fatal("expected model-specific blocks for Ra-01")
	}
	if d2 := a.paletteSearchFor("  ra-01 "); d2 != d1 {
		t.Fatal("palette search should reuse cached result for equivalent query")
	}
	if d3 := a.paletteSearchFor("ESP32"); d3 == d1 {
		t.Fatal("palette search cache should refresh when query changes")
	}
}

func TestCodePreviewHighlightCache(t *testing.T) {
	content := "int main(void) {\n\t// hello\n\treturn 0;\n}\n"
	pal := palette{}
	lines1, _, trunc1 := highlightedPreviewLines(content, "Core/Src/main.c", 1200, pal)
	lines2, _, trunc2 := highlightedPreviewLines(content, "Core/Src/main.c", 1200, pal)
	if trunc1 || trunc2 || len(lines1) != 5 || len(lines1) != len(lines2) {
		t.Fatalf("unexpected preview lines: n=%d/%d trunc=%v/%v", len(lines1), len(lines2), trunc1, trunc2)
	}
	if &lines1[0] != &lines2[0] {
		t.Fatal("highlighted preview should reuse cached tokenized lines")
	}
	foundNBSP := false
	for _, line := range lines1 {
		for _, tk := range line.tokens {
			if strings.ContainsRune(tk.Text, '\u00a0') {
				foundNBSP = true
			}
		}
	}
	if !foundNBSP {
		t.Fatal("indented line should contain non-breaking spaces for preview alignment")
	}
	lines3, _, _ := highlightedPreviewLines(content+"\nint extra;\n", "Core/Src/main.c", 1200, pal)
	if len(lines3) != 7 {
		t.Fatalf("edited content should recompute preview, got %d lines", len(lines3))
	}
}

func BenchmarkFilterChipPickerSearchCached(b *testing.B) {
	filterChipPicker("STM32", chipPickerKindAll, "", 1, chipPickerPageSize)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		filterChipPicker("STM32", chipPickerKindAll, "", 1, chipPickerPageSize)
	}
}

func BenchmarkFilterChipPickerSearchUncached(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		filterChipPickerUncached("STM32", chipPickerKindAll, "", 1, chipPickerPageSize)
	}
}

func BenchmarkCommonChipBriefs(b *testing.B) {
	history := loadChipUsageHistory()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		commonChipBriefs(history)
	}
}

func BenchmarkPaletteSearchCached(b *testing.B) {
	a := newApp()
	a.dismissModeHint()
	a.paletteSearchFor("Ra-01")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.paletteSearchFor("Ra-01")
	}
}

func BenchmarkGeneratedProjectCached(b *testing.B) {
	a := newApp()
	a.dismissModeHint()
	a.generatedProjectForUI()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.generatedProjectForUI()
	}
}

func BenchmarkChipSDKSummaryCached(b *testing.B) {
	ChipSDKSummary("STM32F103C8T6")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ChipSDKSummary("STM32F103C8T6")
	}
}
