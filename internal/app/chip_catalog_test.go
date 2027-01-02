package app

import (
	"strings"
	"testing"
)

func TestFullChipCatalogCoverage(t *testing.T) {
	total := CatalogChipCount()
	curated, catalogCount, vendors := CatalogStats()
	if total < 10000 {
		t.Fatalf("full catalogue should contain 10k+ chips, got %d (curated %d, catalog %d)", total, curated, catalogCount)
	}
	if catalogCount < 10300 {
		t.Fatalf("catalog rows too small: %d", catalogCount)
	}
	if vendors < 50 {
		t.Fatalf("vendor groups too small: %d", vendors)
	}
	names := ChipNames()
	if len(names) != total {
		t.Fatalf("ChipNames len=%d, want %d", len(names), total)
	}
	seen := map[string]bool{}
	for _, n := range names {
		low := strings.ToLower(n)
		if seen[low] {
			t.Fatalf("duplicate chip name in catalogue: %s", n)
		}
		seen[low] = true
	}
	for _, want := range []string{
		"STM32F103C8T6", "ESP8266EX", "CH32F103C8T6", "STM32L476RETX",
		"K32L2A31VLH1A", "ESP32C6", "STM32F411CEUX",
	} {
		if ChipByName(want) == nil {
			t.Fatalf("chip %s missing from catalogue", want)
		}
	}
}

func TestVendorGroupsMergedWithoutDuplicates(t *testing.T) {
	seenLabels := map[string]string{}
	for _, g := range chipVendorGroups {
		if prev, ok := seenLabels[g.Label]; ok && prev != g.ID {
			t.Fatalf("duplicate vendor group label %q: ids %q and %q", g.Label, prev, g.ID)
		}
		seenLabels[g.Label] = g.ID
	}
	var stc *ChipPickerGroup
	for i := range chipVendorGroups {
		if strings.Contains(chipVendorGroups[i].Label, "宏晶") || strings.Contains(chipVendorGroups[i].Label, "STC") {
			if stc != nil {
				t.Fatalf("multiple STC vendor groups: %q (%d) and %q (%d)", stc.Label, stc.Count, chipVendorGroups[i].Label, chipVendorGroups[i].Count)
			}
			stc = &chipVendorGroups[i]
		}
	}
	if stc == nil || stc.Count < 100 {
		t.Fatalf("expected merged STC vendor group with full catalog, got %+v", stc)
	}
	if _, total, _, _ := filterChipPicker("宏景科技", chipPickerKindAll, "", 1, 20); total == 0 {
		t.Fatal("search alias 宏景科技 should resolve to STC chips")
	}
	if _, total, _, _ := filterChipPicker("宏晶", chipPickerKindAll, "", 1, 20); total == 0 {
		t.Fatal("search alias 宏晶 should resolve to STC chips")
	}
}

func hasString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestCatalogChipMaterialization(t *testing.T) {
	wch := ChipByName("CH32F103C8T6")
	if wch == nil {
		t.Fatal("CH32F103C8T6 should resolve to WCH catalogue entry")
	}
	if wch.Vendor != "WCH" || len(wch.Pins) < 32 || len(wch.UART) == 0 || wch.UART[0] != "USART1" {
		t.Fatalf("unexpected WCH entry: %+v pins=%d uart=%v", wch, len(wch.Pins), wch.UART)
	}
	if wch.DefaultBus["instance.uart"] != "USART1" {
		t.Fatalf("default UART bus not selected: %v", wch.DefaultBus)
	}

	stm := ChipByName("STM32L476RETX")
	if stm == nil {
		t.Fatal("STM32L476RETX should resolve to CubeMX catalogue entry")
	}
	if stm.Package != "LQFP64" || len(stm.Pins) != 49 || stm.FlashKB != 512 || stm.RAMKB != 128 {
		t.Fatalf("unexpected STM32L476RETX spec: pkg=%s pins=%d flash=%d ram=%d", stm.Package, len(stm.Pins), stm.FlashKB, stm.RAMKB)
	}
	if stm.Pins[0] != "PA0" || !hasString(stm.UART, "USART1") || !hasString(stm.Timers, "TIM1") {
		t.Fatalf("unexpected STM32L476RETX pins/peripherals: %v %v %v", stm.Pins[:4], stm.UART, stm.Timers)
	}
	if ChipByName("STM32L476RETX") != stm {
		t.Fatal("catalog ChipByName should cache the materialized spec")
	}
	if ChipByName("stm32l476retx") != stm {
		t.Fatal("ChipByName should be case-insensitive")
	}

	esp := ChipByName("ESP32C6")
	if esp == nil || len(esp.Pins) != 30 || !esp.HasRadio || esp.UART[0] != "UART0" {
		t.Fatalf("unexpected ESP32C6 catalogue spec: %+v pins=%d uart=%v", esp, len(esp.Pins), esp.UART)
	}
	if !strings.HasPrefix(esp.Note, "ESP32 / ESP8266") {
		t.Fatalf("unexpected catalogue note: %s", esp.Note)
	}
}

func TestChipPickerSearchAndClassification(t *testing.T) {
	items, total, pages, page := filterChipPicker("STM32F411CEU6", chipPickerKindAll, "", 0, chipPickerPageSize)
	if total == 0 || page != 0 || pages < 1 {
		t.Fatalf("orderable STM32F411CEU6 should match CubeMX wildcard part, got total=%d pages=%d", total, pages)
	}
	found := false
	for _, it := range items {
		if it.Name == "STM32F411CEU6" {
			found = true
		}
	}
	if !found {
		t.Fatalf("STM32F411CEU6 not found while searching STM32F411CEU6; got %v", items[0].Name)
	}

	items, total, _, _ = filterChipPicker("兆易", chipPickerKindAll, "", 0, 20)
	if total < 700 {
		t.Fatalf("Chinese vendor search 兆易 should match GigaDevice catalogue, got %d", total)
	}
	for _, it := range items {
		if it.Vendor != "GigaDevice" {
			t.Fatalf("兆易 search returned non-GigaDevice vendor %q (%s)", it.Vendor, it.Name)
		}
	}
	if items[0].Name != "GD32F103C8T6" {
		t.Fatalf("curated GigaDevice should rank first for 兆易, got %s", items[0].Name)
	}

	items, total, _, _ = filterChipPicker("乐鑫", chipPickerKindAll, "", 0, 20)
	if total == 0 {
		t.Fatal("Chinese vendor search 乐鑫 returned no results")
	}
	if !strings.Contains(items[0].Vendor, "Espressif") {
		t.Fatalf("乐鑫 top result should be Espressif, got %s / %s", items[0].Name, items[0].Vendor)
	}

	items, total, pages, _ = filterChipPicker("", chipPickerKindVendor, "GigaDevice", 1, chipPickerPageSize)
	if total < 700 || pages < 2 || len(items) == 0 || len(items) > chipPickerPageSize {
		t.Fatalf("GigaDevice vendor filter: total=%d pages=%d len=%d", total, pages, len(items))
	}
	for _, it := range items {
		if it.Vendor != "GigaDevice" {
			t.Fatalf("vendor filter leaked %s from %s", it.Name, it.Vendor)
		}
	}

	items, total, _, _ = filterChipPicker("", chipPickerKindCore, "RISC-V", 0, chipPickerPageSize)
	if total < 100 {
		t.Fatalf("RISC-V core filter too small: %d", total)
	}
	for _, it := range items {
		if it.CoreGroup != "RISC-V" {
			t.Fatalf("core filter leaked %s with group %s", it.Name, it.CoreGroup)
		}
	}

	items, total, _, _ = filterChipPicker("", chipPickerKindCurated, "", 0, chipPickerPageSize)
	if total != CuratedChipCount() || len(items) != CuratedChipCount() {
		t.Fatalf("curated filter total=%d len=%d want %d", total, len(items), CuratedChipCount())
	}
	for _, it := range items {
		if !it.Curated {
			t.Fatalf("curated filter leaked %s", it.Name)
		}
	}

	// 2026-12-26: default picker sorts by SDK availability tier first
	// (usable-now > needs-download > unsupported), then curated order.
	// The first entries are curated chips with immediately usable SDK support
	// (STM32F407VET6 / STM32F407VGT6 / STM32F103C8T6), not a fixed single part.
	first, total, pages, _ := filterChipPicker("", chipPickerKindAll, "", 0, chipPickerPageSize)
	if len(first) == 0 || !first[0].Curated || chipPickerTier(first[0].Name) != 0 {
		t.Fatalf("default picker should start with ready curated chips, got %+v", first[0])
	}
	_, _, pages2, lastPage := filterChipPicker("", chipPickerKindAll, "", 99999, chipPickerPageSize)
	if pages2 != pages || lastPage != pages-1 {
		t.Fatalf("out-of-range page should clamp to %d, got %d (pages=%d)", pages-1, lastPage, pages2)
	}
	if total != CatalogChipCount() {
		t.Fatalf("all filter total=%d want %d", total, CatalogChipCount())
	}

	empty, total, pages, _ := filterChipPicker("this-model-does-not-exist-xyz", chipPickerKindAll, "", 0, chipPickerPageSize)
	if total != 0 || len(empty) != 0 || pages != 0 {
		t.Fatalf("no-match search should be empty, got total=%d pages=%d len=%d", total, pages, len(empty))
	}
}

func TestCatalogPromptAndKeilDetection(t *testing.T) {
	if c := DetectChipFromPrompt("用 STM32F411CEU6 做一个数据采集板，串口每秒上报"); c == nil || c.Name != "STM32F411CEUX" {
		t.Fatalf("prompt should detect catalogue STM32F411CEUX via F411CEU6 alias, got %+v", c)
	}
	if c := DetectChipFromText("target board STM32L476RET6 with UART1"); c == nil || c.Name != "STM32L476RETX" {
		t.Fatalf("import chip detection should find catalog part, got %+v", c)
	}
	if c := KeilDeviceToChip("STM32L476RE"); c == nil || c.Name != "STM32L476RETX" {
		t.Fatalf("Keil prefix mapping should find catalog part, got %+v", c)
	}
	if c := KeilDeviceToChip("STM32F103C8"); c == nil || c.Name != "STM32F103C8T6" {
		t.Fatalf("Keil prefix mapping should prefer curated STM32F103C8T6, got %+v", c)
	}
	if c := DetectChipFromPrompt("做 ESP8266 的工程，接 DHT11"); c == nil || c.Name != "ESP8266EX" {
		t.Fatalf("ESP8266 prompt must keep resolving to curated ESP8266EX, got %+v", c)
	}
}

func TestChipPickerConfirmFlow(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	oldChip := a.proj.Chip
	a.openChipPicker("header")
	if !a.chipPickerOpen || a.chipPickerKind != chipPickerKindCommon || a.chipPickerChoice != oldChip {
		t.Fatalf("unexpected picker initial state: open=%v kind=%s choice=%s", a.chipPickerOpen, a.chipPickerKind, a.chipPickerChoice)
	}
	a.chipPickerChoice = "STM32L476RETX"
	a.confirmChipPicker()
	if a.chipPickerOpen {
		t.Fatal("picker should close after confirm")
	}
	if a.proj.Chip != "STM32L476RETX" {
		t.Fatalf("header picker confirm should switch project chip, got %s", a.proj.Chip)
	}
	if ChipByName(a.proj.Chip) == nil {
		t.Fatal("project chip should resolve after switching")
	}

	// From project settings the picker only stages settingsChip until Apply.
	a.settingsChip = "ESP32C6"
	a.openChipPicker("settings")
	if a.chipPickerChoice != "ESP32C6" {
		t.Fatalf("settings picker should start with staged chip, got %q", a.chipPickerChoice)
	}
	a.chipPickerChoice = "CH32F103C8T6"
	a.confirmChipPicker()
	if a.chipPickerOpen || a.settingsChip != "CH32F103C8T6" {
		t.Fatalf("settings picker did not stage chip: open=%v settingsChip=%s", a.chipPickerOpen, a.settingsChip)
	}
	if a.proj.Chip != "STM32L476RETX" {
		t.Fatalf("settings picker must not switch project before Apply, got %s", a.proj.Chip)
	}
}

func TestCoreGroupsAndPinSynthesis(t *testing.T) {
	cases := map[string]string{
		"ARM Cortex-M4":      "Cortex-M4",
		"Arm Cortex-M4F":     "Cortex-M4",
		"Cortex-M0+":         "Cortex-M0+",
		"RISC-V 32-bit":      "RISC-V",
		"RISC-V dual-core":   "RISC-V",
		"Xtensa LX6 双核":      "Xtensa",
		"增强型 1T 8051":        "8051",
		"Arm China STAR-MC1": "STAR-MC1",
		"AVR megaAVR":        "AVR",
	}
	for in, want := range cases {
		if got := chipCoreGroup(in); got != want {
			t.Errorf("chipCoreGroup(%q)=%q want %q", in, got, want)
		}
	}
	stc := catalogPins("stc", "40")
	if len(stc) != 40 || stc[0] != "P3.1" || stc[1] != "P3.0" {
		t.Fatalf("unexpected STC pin order: len=%d head=%v", len(stc), stc[:4])
	}
	if got := len(catalogPins("arm", "500")); got != 176 {
		t.Fatalf("arm pins should clamp to 176, got %d", got)
	}
	if got := len(catalogPins("esp", "100")); got != 64 {
		t.Fatalf("esp pins should clamp to 64, got %d", got)
	}
	if got := len(stm32BasePinNames(100)); got != 80 {
		t.Fatalf("100-pin STM32 base pins should be 80, got %d", got)
	}
}

func BenchmarkFilterChipPickerAll(b *testing.B) {
	for i := 0; i < b.N; i++ {
		filterChipPicker("", chipPickerKindAll, "", 0, chipPickerPageSize)
	}
}

func BenchmarkFilterChipPickerQuery(b *testing.B) {
	for i := 0; i < b.N; i++ {
		filterChipPicker("stm32f4", chipPickerKindAll, "", 0, chipPickerPageSize)
	}
}
