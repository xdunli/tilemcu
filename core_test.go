package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestModulesAndChips(t *testing.T) {
	mods := ListModules()
	if len(mods) < 200 {
		t.Fatalf("expected 200+ multi-vendor modules, got %d", len(mods))
	}
	cats := map[string]int{}
	vendors := map[string]bool{}
	for _, m := range mods {
		cats[m.Category]++
		vendors[m.Vendor] = true
	}
	for _, cat := range []string{"lora", "lora_uart", "lorawan", "wifi", "nbiot", "cat1", "gsm", "ble", "gnss", "g24", "rf433", "uwb"} {
		if cats[cat] == 0 {
			t.Fatalf("module category %s missing: %+v", cat, cats)
		}
	}
	for _, v := range []string{"安信可", "亿佰特", "HopeRF", "Dorji", "Nordic", "乐鑫", "移远", "中移物联", "芯讯通", "合宙", "u-blox", "中科微"} {
		if !vendors[v] {
			t.Fatalf("module vendor missing: %s", v)
		}
	}
	if len(cats) < 12 || cats["lora"] < 20 || cats["g24"] < 20 {
		t.Fatalf("unexpected module category counts: %+v", cats)
	}
	for _, want := range []string{"ASR6601", "TL3238E1", "STM32F103C8T6", "ESP32-C3", "ESP8266EX", "STC32G12K128", "PY32F030K18T"} {
		if ChipByName(want) == nil {
			t.Fatalf("chip missing: %s", want)
		}
	}
	if len(ChipNames()) < 25 {
		t.Fatalf("chip catalog too small: %d", len(ChipNames()))
	}
}

func TestDemoGenerateAndCompile(t *testing.T) {
	p := NewDemoProject()
	gp := GenerateProject(p)
	if len(gp.Files) < 8 {
		t.Fatalf("expected generated files, got %d", len(gp.Files))
	}
	byPath := map[string]string{}
	dir := t.TempDir()
	for _, f := range gp.Files {
		byPath[f.Path] = f.Content
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mainSrc := byPath["Core/Src/main.c"]
	if !strings.Contains(mainSrc, "int main(void)") || !strings.Contains(mainSrc, "PA5") {
		t.Fatalf("generated main.c missing expected content:\n%s", mainSrc[:minInt(len(mainSrc), 1200)])
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra",
		"-I", filepath.Join(dir, "Core", "Inc"),
		"-I", filepath.Join(dir, "drivers"),
		filepath.Join(dir, "Core", "Src", "main.c"),
		filepath.Join(dir, "Core", "Src", "blocks.c"),
		filepath.Join(dir, "Core", "Src", "tile_platform.c"),
		"-o", filepath.Join(dir, "demo.exe"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc build generated demo failed: %v\n%s", err, string(out))
	}
}

func TestAutoLayoutPlacesRootsFirst(t *testing.T) {
	p := NewDemoProject()
	main := p.Main()
	var initX, loopX float32
	for _, b := range main.Blocks {
		switch b.Type {
		case "gpio.init":
			initX = b.X
		case "flow.loop":
			loopX = b.X
		}
	}
	if initX < 0 || loopX < 0 || !(initX < loopX) {
		t.Fatalf("auto layout placed root incorrectly: init x=%.0f loop x=%.0f", initX, loopX)
	}
}

func TestImportMessyPingPongProject(t *testing.T) {
	src := `D:\Ai-Thinker-LoRa-Driver\Ra-01\STM32F103C8T6-PingPong`
	st, err := os.Stat(src)
	if err != nil || !st.IsDir() {
		t.Skip("sample messy project folder not present")
	}
	p, report, err := ImportProjectFromFolder(src)
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	if report.FilesKept == 0 {
		t.Fatalf("expected preserved files, got report %+v", report)
	}
	if report.Functions == 0 || len(p.Routines) < 2 {
		t.Fatalf("expected extracted functions and subroutine canvases, report=%+v routines=%d", report, len(p.Routines))
	}
	if len(p.ImportedFiles) == 0 {
		t.Fatalf("expected original text files preserved")
	}
	mainRoutine := p.Main()
	if len(mainRoutine.Blocks) == 0 {
		t.Fatalf("main routine should contain imported main business block")
	}
	// Find an imported subroutine and make sure its source is retained.
	foundFunc := false
	for _, r := range p.Routines {
		if r.Imported {
			foundFunc = true
			if r.SourceRef == "" {
				t.Fatalf("imported routine %s missing source ref", r.ID)
			}
			base := strings.Split(r.SourceRef, ":")[0]
			if _, ok := p.ImportedFiles[base]; !ok {
				if _, ok2 := p.ImportedBin[base]; !ok2 {
					// source path might be stored with different relative form
					found := false
					for pth := range p.ImportedFiles {
						if strings.HasSuffix(strings.ReplaceAll(pth, "\\", "/"), "/"+base) || pth == base {
							found = true
							break
						}
					}
					if !found {
						keys := []string{}
						for k := range p.ImportedFiles {
							keys = append(keys, k)
						}
						if len(keys) > 12 {
							keys = keys[:12]
						}
						t.Fatalf("imported routine %s source %s not retained; keys sample=%v", r.ID, base, keys)
					}
				}
			}
		}
	}
	if !foundFunc {
		t.Fatalf("expected imported function subroutines, report=%+v", report)
	}
	// Export to a fresh folder: originals preserved + TileMCU generated folder.
	dest := filepath.Join(t.TempDir(), "exported")
	res, err := ExportProject(p, dest)
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}
	if res.Preserved == 0 {
		t.Fatalf("export preserved no original files")
	}
	if _, err := os.Stat(filepath.Join(dest, "TileMCU", "Core", "Src", "main.c")); err != nil {
		t.Fatalf("generated main.c missing after export: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "TileMCU", "project.tilemcu.json")); err != nil {
		t.Fatalf("project.tilemcu.json missing after export: %v", err)
	}
	// Re-import the exported folder (should detect TileMCU project JSON).
	p2, report2, err := ImportProjectFromFolder(dest)
	if err != nil {
		t.Fatalf("re-import exported failed: %v", err)
	}
	if report2.Mode == "" || len(p2.Routines) != len(p.Routines) {
		t.Fatalf("re-import mismatch: mode=%q routines=%d vs %d", report2.Mode, len(p2.Routines), len(p.Routines))
	}
	if p2.TotalBlocks() != p.TotalBlocks() {
		t.Fatalf("re-import blocks mismatch: %d vs %d", p2.TotalBlocks(), p.TotalBlocks())
	}
	if len(p2.ImportedFiles) != len(p.ImportedFiles) {
		t.Fatalf("re-import imported files mismatch: %d vs %d", len(p2.ImportedFiles), len(p.ImportedFiles))
	}
}

func TestAILayoutJSONParsing(t *testing.T) {
	raw := "```json\n" + `{
		"name": "led_blink_ai",
		"description": "PA5 LED 闪烁并串口打印",
		"blocks": [
			{"type": "gpio_init", "params": {"pin": "PA5", "mode": "推挽输出"}},
			{"type": "loop", "params": {"condition": "1"}},
			{"type": "gpio_toggle", "params": {"pin": "PA5"}},
			{"type": "delay", "params": {"ms": 500}},
			{"type": "uart_init", "params": {"instance": "USART1", "tx": "PA9", "rx": "PA10"}},
			{"type": "module_init", "params": {"module": "Ra-01", "spi": "SPI1", "cs": "PA4", "irq": "PB0", "rst_n": "PB1"}}
		],
		"edges": [[0, 1], [1, 2, "body"], [2, 3], [1, 4, "body"], [4, 5]]
	}` + "\n```"
	chip := ChipByName("STM32F103C8T6")
	res, err := parseAILayout(raw, chip, nil)
	if err != nil {
		t.Fatalf("parseAILayout failed: %v", err)
	}
	if res.BlockCount != 6 || res.EdgeCount != 5 {
		t.Fatalf("unexpected AI layout counts: blocks=%d edges=%d warnings=%v", res.BlockCount, res.EdgeCount, res.Warnings)
	}
	if res.Project == nil || len(res.Project.Routines) != 1 {
		t.Fatalf("AI project not created properly")
	}
	// 6 blocks should have unique positions after auto layout.
	seen := map[[2]int]bool{}
	for _, b := range res.Project.Main().Blocks {
		k := [2]int{int(b.X), int(b.Y)}
		if seen[k] {
			t.Fatalf("duplicate block position after AI layout: %v", k)
		}
		seen[k] = true
	}
	// Generated code must contain the UART init and LoRa module init.
	gp := GenerateProject(res.Project)
	foundMod := false
	foundUart := false
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" {
			if strings.Contains(f.Content, "tile_uart_init") {
				foundUart = true
			}
			if strings.Contains(f.Content, "module_init") || strings.Contains(f.Content, "Ra_01") || strings.Contains(f.Content, "ra_01") {
				foundMod = true
			}
		}
	}
	if !foundUart {
		t.Fatalf("AI generated code missing uart init")
	}
	if !foundMod {
		t.Fatalf("AI generated code missing module init")
	}
}

func TestPinConflictFixSuggestions(t *testing.T) {
	p := NewProject("conflict", "STM32F103C8T6")
	r := p.Main()
	g := p.AddBlock(r, "gpio.init", 0, 0)
	g.Params["pin"] = "PA5"
	pwm := p.AddBlock(r, "pwm.output", 0, 0)
	pwm.Params["pin"] = "PA5"
	p.AddEdge(r, g.ID, "out", pwm.ID, "in")
	issues := ValidateProject(p)
	foundConflict := false
	for _, is := range issues {
		if is.Severity == "error" && strings.Contains(is.Message, "PA5") {
			foundConflict = true
			if len(is.Fixes) == 0 {
				t.Fatalf("conflict issue has no fix suggestions: %+v", is)
			}
			// Apply first pin-change fix and verify conflict disappears.
			fix := is.Fixes[0]
			if fix.Delete {
				// deleting conflicting pwm also resolves
				p.RemoveBlock(r, fix.BlockID)
			} else {
				pwm.Params[fix.ParamKey] = fix.NewValue
			}
			break
		}
	}
	if !foundConflict {
		t.Fatalf("expected PA5 conflict issue, got %+v", issues)
	}
	again := ValidateProject(p)
	for _, is := range again {
		if is.Severity == "error" && strings.Contains(is.Message, "PA5") {
			t.Fatalf("fix did not resolve conflict: %+v", is)
		}
	}
}

func TestUndoSnapshotRoundTrip(t *testing.T) {
	p := NewDemoProject()
	p.BusinessCode = "int biz_counter = 3;\n"
	a := &App{proj: p, curRoutineID: p.MainRoutine, aiCfg: LoadAIConfig(), paramBufs: map[string]*string{}, zoom: 1}
	a.pushUndo()
	a.proj.Name = "changed"
	a.proj.Main().Blocks = nil
	data := a.currentEntry()
	a.restoreEntry(a.undo[0])
	if a.proj.Name != "blink-demo" || len(a.proj.Main().Blocks) == 0 {
		t.Fatalf("undo restore failed: name=%s blocks=%d", a.proj.Name, len(a.proj.Main().Blocks))
	}
	if a.proj.BusinessCode != "int biz_counter = 3;\n" {
		t.Fatalf("business code lost in snapshot: %q", a.proj.BusinessCode)
	}
	// Mutating after restore must not mutate snapshot entry data.
	a.proj.Main().Blocks[0].Label = "mutated"
	if strings.Contains(data.data, "mutated") {
		t.Fatalf("snapshot data unexpectedly mutated")
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
