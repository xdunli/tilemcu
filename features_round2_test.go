package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func searchTestProject() *Project {
	p := NewProject("search-demo", "STM32F103C8T6")
	p.BusinessCode = "static int status_led = 0;\nvoid helper_led_toggle(void) { status_led ^= 1; }\n"
	p.ExtraSources = map[string]string{
		"extra/display.c": "void oled_show_demo(void) {\n    oled_text(\"hello OLED\");\n}\n",
	}
	p.ImportedFiles = map[string]string{
		"Core/Src/legacy.c": "int legacy_led_task(void) {\n    return 42;\n}\n",
	}
	r := p.Main()
	r.Name = "led_controller"
	b1 := p.AddBlock(r, "gpio.init", 10, 20)
	b1.Label = "初始化状态 LED"
	b1.Params["pin"] = "PA5"
	b1.Params["mode"] = "推挽输出"
	b2 := p.AddBlock(r, "flow.delay", 250, 20)
	b2.Label = "LED 闪烁延时"
	b2.Params["ms"] = "500"
	p.AddEdge(r, b1.ID, "out", b2.ID, "in")
	sub := p.AddRoutine("OLED_Refresh")
	sb := p.AddBlock(sub, "oled.show", 10, 20)
	sb.Label = "OLED 显示 Hello"
	sb.Params["text"] = "Hello OLED 123"
	return p
}

func TestSearchProjectAllScopes(t *testing.T) {
	p := searchTestProject()
	hits, truncated := SearchProject(p, "oled", DefaultSearchOptions())
	if truncated || len(hits) == 0 {
		t.Fatalf("expected OLED hits, got %d truncated=%v", len(hits), truncated)
	}
	kinds := map[string]int{}
	foundRoutine := false
	for _, h := range hits {
		kinds[h.Kind]++
		if h.Kind == "routine" && h.RoutineName == "OLED_Refresh" {
			foundRoutine = true
		}
	}
	if !foundRoutine {
		t.Fatalf("routine name hit missing: %+v", hits)
	}
	if kinds["block.label"] == 0 || kinds["block.param"] == 0 || kinds["source"] == 0 {
		t.Fatalf("missing expected hit kinds: %+v (%+v)", kinds, hits)
	}
	// Case-insensitive search must find both "OLED" and "oled".
	found := 0
	for _, h := range hits {
		if h.Kind == "source" && h.File == "extra/display.c" && h.Line == 2 && h.Column > 0 {
			found++
		}
	}
	if found == 0 {
		t.Fatalf("source line/column hit missing: %+v", hits)
	}
	// 2026-12-26: case-sensitive search now includes block.param values, so the
	// lowercase "instance = oled" parameter is a legitimate hit. What must NOT
	// appear are case-sensitive hits against uppercase OLED labels/titles.
	opts := DefaultSearchOptions()
	opts.MatchCase = true
	opts.IncludeBusiness = false
	opts.IncludeSources = false
	opts.IncludeBlocks = true
	csHits, _ := SearchProject(p, "oled", opts)
	for _, h := range csHits {
		if h.Kind != "block.param" || strings.Contains(h.Preview, "OLED") {
			t.Fatalf("case-sensitive lowercase oled must not match uppercase OLED labels, got %+v", csHits)
		}
	}
	if len(csHits) == 0 {
		t.Fatalf("case-sensitive lowercase oled should still find the lowercase instance param, got %+v", csHits)
	}
	// Scope switches work independently.
	onlySrc := SearchOptions{IncludeSources: true}
	srcHits, _ := SearchProject(p, "legacy_led", onlySrc)
	if len(srcHits) != 1 || srcHits[0].Kind != "source" || srcHits[0].File != "Core/Src/legacy.c" {
		t.Fatalf("source-only search mismatch: %+v", srcHits)
	}
	onlyBiz := SearchOptions{IncludeBusiness: true}
	bizHits, _ := SearchProject(p, "status_led", onlyBiz)
	if len(bizHits) != 2 || bizHits[0].Kind != "business" || bizHits[0].Line != 1 || bizHits[1].Line != 2 {
		t.Fatalf("business-only search mismatch: %+v", bizHits)
	}
}

func TestReplaceAllAndSingleHit(t *testing.T) {
	p := searchTestProject()
	opts := DefaultSearchOptions()
	res := ReplaceAllInProject(p, "OLED", "TFT", opts)
	if res.Total == 0 || res.Blocks == 0 || res.Source == 0 {
		t.Fatalf("replace counts unexpected: %+v", res)
	}
	hits, _ := SearchProject(p, "OLED", opts)
	if len(hits) != 0 {
		t.Fatalf("OLED should be fully replaced, still: %+v", hits)
	}
	// Case-insensitive replacement keeps occurrences of any case.
	res2 := ReplaceAllInProject(p, "tft", "LCD", SearchOptions{MatchCase: false, IncludeBlocks: true, IncludeSources: true, IncludeBusiness: true})
	if res2.Total == 0 {
		t.Fatalf("case-insensitive replace did not touch anything: %+v", res2)
	}
	// Single-hit replacement only changes the targeted line.
	multi := NewProject("single", "STM32F103C8T6")
	multi.BusinessCode = "int foo = 1;\nint bar = foo + 1;\n"
	hitList, _ := SearchProject(multi, "foo", SearchOptions{IncludeBusiness: true})
	if len(hitList) != 2 {
		t.Fatalf("want 2 business hits, got %+v", hitList)
	}
	changed := ReplaceSearchHit(multi, "foo", "baz", SearchOptions{IncludeBusiness: true}, hitList[1])
	if !changed {
		t.Fatal("single hit replace returned false")
	}
	if multi.BusinessCode != "int foo = 1;\nint bar = baz + 1;\n" {
		t.Fatalf("single line replace wrong: %q", multi.BusinessCode)
	}
	// Empty replacement deletes text.
	ReplaceAllInProject(multi, "baz", "", SearchOptions{IncludeBusiness: true})
	if strings.Contains(multi.BusinessCode, "baz") {
		t.Fatalf("empty replacement failed: %q", multi.BusinessCode)
	}
}

func TestBlockClipboardCopyPasteAndCut(t *testing.T) {
	p := searchTestProject()
	main := p.Main()
	ids := []string{}
	for _, b := range main.Blocks {
		ids = append(ids, b.ID)
	}
	a := &App{proj: p, curRoutineID: main.ID, zoom: 1, paramBufs: map[string]*string{}}
	a.selectedBlockIDs = map[string]bool{ids[0]: true, ids[1]: true}
	if n := a.copySelectedBlocks(false); n != 2 {
		t.Fatalf("copy count=%d, want 2", n)
	}
	if a.clipboard == nil || len(a.clipboard.Blocks) != 2 || len(a.clipboard.Edges) != 1 {
		t.Fatalf("clipboard should hold 2 blocks and 1 internal edge: %+v", a.clipboard)
	}
	// Paste into another routine preserves labels, params and the internal edge.
	sub := p.AddRoutine("paste_target")
	a.curRoutineID = sub.ID
	a.clearSelection()
	if n := a.pasteClipboard(true, 200, 120); n != 2 {
		t.Fatalf("paste count=%d, want 2", n)
	}
	if len(sub.Blocks) != 2 || len(sub.Edges) != 1 {
		t.Fatalf("pasted routine mismatch: %d blocks, %d edges", len(sub.Blocks), len(sub.Edges))
	}
	byLabel := map[string]*Block{}
	for _, b := range sub.Blocks {
		byLabel[b.Label] = b
	}
	initB, delayB := byLabel["初始化状态 LED"], byLabel["LED 闪烁延时"]
	if initB == nil || delayB == nil {
		t.Fatalf("pasted labels/params lost: %+v", sub.Blocks)
	}
	if initB.Params["pin"] != "PA5" || delayB.Params["ms"] != "500" {
		t.Fatalf("pasted params mismatch: %+v %+v", initB.Params, delayB.Params)
	}
	if sub.Edges[0].From != initB.ID || sub.Edges[0].To != delayB.ID {
		t.Fatalf("pasted edge not remapped: %+v", sub.Edges[0])
	}
	// Cut removes the original blocks from the main routine.
	a.curRoutineID = main.ID
	a.selectedBlockIDs = map[string]bool{ids[0]: true, ids[1]: true}
	a.cutSelectedBlocks()
	if len(main.Blocks) != 0 {
		t.Fatalf("cut should remove both blocks, left %d", len(main.Blocks))
	}
	if a.clipboard == nil || len(a.clipboard.Blocks) != 2 {
		t.Fatalf("cut should fill clipboard")
	}
	// Paste back to main works after cut.
	a.pasteClipboard(false, 0, 0)
	if len(main.Blocks) != 2 || len(main.Edges) != 1 {
		t.Fatalf("paste after cut failed: %d blocks %d edges", len(main.Blocks), len(main.Edges))
	}
}

func TestRecentProjectsPersistence(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	for i := 0; i < maxRecentProjects+3; i++ {
		name := "proj" + string(rune('A'+i))
		RecordRecentProject(RecentProjectEntry{Path: filepath.Join("D:\\work", name+".tilemcu"), Name: name, Chip: "STM32F103C8T6", Blocks: i + 1})
	}
	// Re-opening an existing path moves it to the top and de-duplicates.
	RecordRecentProject(RecentProjectEntry{Path: filepath.Join("D:\\work", "projC.tilemcu"), Name: "projC", Chip: "STM32F103C8T6", Blocks: 99})
	list := LoadRecentProjects()
	if len(list) != maxRecentProjects {
		t.Fatalf("recent cap mismatch: %d", len(list))
	}
	if list[0].Name != "projC" || list[0].Blocks != 99 {
		t.Fatalf("recent dedupe/move-to-front failed: %+v", list[0])
	}
	seen := map[string]int{}
	for _, e := range list {
		seen[strings.ToLower(e.Path)]++
	}
	for _, n := range seen {
		if n != 1 {
			t.Fatalf("duplicate recent path: %+v", list)
		}
	}
	if err := ClearRecentProjects(); err != nil {
		t.Fatalf("clear recent: %v", err)
	}
	if got := LoadRecentProjects(); len(got) != 0 {
		t.Fatalf("recent list should be empty after clear: %+v", got)
	}
}

func TestFlashToolDetectionAndCommands(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "st-flash.exe")
	if err := os.WriteFile(fake, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TILEMCU_FLASH_TOOL", fake)
	t.Setenv("TILEMCU_FLASH_TOOL_KIND", "stflash")
	tools := DetectFlashTools()
	found := false
	for _, tool := range tools {
		if tool.ID == "stflash" && tool.Path == fake {
			found = true
		}
	}
	if !found {
		t.Fatalf("env override flash tool not detected: %+v", tools)
	}
	bin := FirmwareArtifact{Name: "fw.bin", Path: filepath.Join(dir, "fw.bin"), Kind: "bin"}
	hex := FirmwareArtifact{Name: "fw.hex", Path: filepath.Join(dir, "fw.hex"), Kind: "hex"}
	elf := FirmwareArtifact{Name: "fw.elf", Path: filepath.Join(dir, "fw.elf"), Kind: "elf"}

	args, err := BuildFlashArgs(FlashTool{ID: "stm32cube", Path: "STM32_Programmer_CLI.exe"}, bin, "STM32F103C8T6", "", "")
	if err != nil || strings.Join(args, " ") != "-c port=SWD -w "+bin.Path+" 0x08000000 -v -rst" {
		t.Fatalf("stm32cube bin args: %v err=%v", args, err)
	}
	args, err = BuildFlashArgs(FlashTool{ID: "stm32cube", Path: "STM32_Programmer_CLI.exe"}, hex, "STM32F103C8T6", "", "")
	if err != nil || strings.Contains(strings.Join(args, " "), "0x08000000") {
		t.Fatalf("stm32cube hex should not pass load address: %v err=%v", args, err)
	}
	args, err = BuildFlashArgs(FlashTool{ID: "stflash", Path: "st-flash.exe"}, bin, "STM32F103C8T6", "", "")
	if err != nil || strings.Join(args, " ") != "--reset write "+bin.Path+" 0x08000000" {
		t.Fatalf("st-flash args: %v err=%v", args, err)
	}
	if _, err := BuildFlashArgs(FlashTool{ID: "stflash", Path: "st-flash.exe"}, hex, "STM32F103C8T6", "", ""); err == nil {
		t.Fatal("st-flash must reject .hex")
	}
	args, err = BuildFlashArgs(FlashTool{ID: "openocd", Path: "openocd.exe"}, elf, "STM32F407VET6", "", "")
	if err != nil {
		t.Fatalf("openocd args err: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "target/stm32f4x.cfg") || !strings.Contains(joined, "program "+elf.Path+" verify reset exit") {
		t.Fatalf("openocd args wrong: %s", joined)
	}
	args, err = BuildFlashArgs(FlashTool{ID: "esptool", Path: "esptool.exe"}, bin, "ESP32-S3", "COM7", "921600")
	if err != nil {
		t.Fatalf("esptool args err: %v", err)
	}
	joined = strings.Join(args, " ")
	if !strings.Contains(joined, "--chip esp32s3 --port COM7 --baud 921600 write_flash 0x0") {
		t.Fatalf("esptool args wrong: %s", joined)
	}
	if _, err := BuildFlashArgs(FlashTool{ID: "esptool", Path: "esptool.exe"}, bin, "ESP32-S3", "", "460800"); err == nil {
		t.Fatal("esptool without port must fail")
	}
	// Missing artifact must fail rather than pretending success.
	res := FlashFirmware(FlashRequest{Artifact: FirmwareArtifact{Name: "missing.bin", Path: filepath.Join(dir, "missing.bin"), Kind: "bin"}, Chip: "STM32F103C8T6", ToolID: "stflash"})
	if res.OK || res.Message == "" {
		t.Fatalf("missing artifact must report failure: %+v", res)
	}
}

func TestQuickCommandCatalogAndActions(t *testing.T) {
	a := &App{proj: NewDemoProject(), curRoutineID: "main", zoom: 1, paramBufs: map[string]*string{}}
	seen := map[string]bool{}
	for _, cmd := range a.quickCommandList() {
		if cmd.ID == "" || cmd.Title == "" {
			t.Fatalf("invalid quick command: %+v", cmd)
		}
		if seen[cmd.ID] {
			t.Fatalf("duplicate quick command id: %s", cmd.ID)
		}
		seen[cmd.ID] = true
	}
	for _, id := range []string{"search", "command-palette-missing"} {
		got := a.runQuickCommand(id)
		if id == "command-palette-missing" && got {
			t.Fatal("unknown command should return false")
		}
		if id == "search" && (!got || !a.searchOpen) {
			t.Fatalf("search command should open search dialog: got=%v open=%v", got, a.searchOpen)
		}
	}
	a.searchOpen = false
	beforeTheme := a.themeDark
	if !a.runQuickCommand("theme") || a.themeDark == beforeTheme {
		t.Fatal("theme command should toggle dark theme")
	}
	a.curRoutineID = a.proj.MainRoutine
	if !a.runQuickCommand("select-all") || len(a.selectedBlockIDs) == 0 {
		t.Fatal("select-all command should select canvas blocks")
	}
}
