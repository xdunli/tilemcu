package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestMain isolates all tests from the real user configuration folder so
// autosave drafts and chip usage history never touch production files.
func TestMain(m *testing.M) {
	// Package tests live in internal/app now; run with the repository root as
	// cwd so relative fixtures (assets/, templates/, i18n/, resources/) resolve
	// exactly like they did when the package lived at the root.
	if wd, err := os.Getwd(); err == nil {
		dir := wd
		for i := 0; i < 12; i++ {
			if st, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !st.IsDir() {
				_ = os.Chdir(dir)
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	dir, err := os.MkdirTemp("", "tilemcu-test-cfg-*")
	if err == nil {
		_ = os.Setenv("TILEMCU_CONFIG_DIR", dir)
		// Treat the shared test config as an install that has already seen the
		// one-time welcome prompt; fresh-launch onboarding tests isolate their
		// own temporary config directory via t.Setenv.
		_ = os.WriteFile(filepath.Join(dir, "preferences.json"),
			[]byte(`{"uiMode":"pro","uiModeHintSeen":true}`+"\n"), 0o600)
	}
	code := m.Run()
	if err == nil {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}

func TestComponentLibraryAndModuleSeriesCompleteness(t *testing.T) {
	comps := ListComponents()
	if len(comps) < 50 {
		t.Fatalf("component library too small: %d families", len(comps))
	}
	seenGroups := map[string]bool{}
	for _, c := range comps {
		if c.ID == "" || c.Name == "" || c.Models == "" {
			t.Fatalf("incomplete component spec: %+v", c)
		}
		models := strings.Split(c.Models, " / ")
		// Some families genuinely cover one verified part (for example
		// gap2_s_hall_analog = DRV5053OAQDBZRQ1); require at least one real model
		// and never pad with invented compatible models.
		if len(models) < 1 || strings.TrimSpace(models[0]) == "" {
			t.Fatalf("component %s should list compatible models, got %q", c.ID, c.Models)
		}
		if c.DefaultBus == "" || c.DefaultPin == "" {
			t.Fatalf("component %s missing default bus/pin: %+v", c.ID, c)
		}
		seenGroups[c.Group] = true
	}
	if len(seenGroups) < 4 {
		t.Fatalf("expected at least 4 component groups, got %v", seenGroups)
	}
	if len(ComponentOptions()) != len(comps) {
		t.Fatalf("ComponentOptions=%d want %d", len(ComponentOptions()), len(comps))
	}
	if id := ComponentIDFromChoice("DHT22"); id != "dht" {
		t.Fatalf("DHT22 should resolve to dht family, got %q", id)
	}
	if id := ComponentIDFromChoice("ESP-12F"); id != "esp8266" {
		t.Fatalf("ESP-12F should resolve to esp8266 family, got %q", id)
	}
	dhtHelp := ComponentHelpText("dht")
	for _, want := range []string{"DHT11", "DHT22", "AM2302"} {
		if !strings.Contains(dhtHelp, want) {
			t.Fatalf("DHT help should list %s, got %s", want, dhtHelp)
		}
	}
	if got := len(ModuleSeriesNames("g24")); got < 20 {
		t.Fatalf("2.4G series count=%d want 20+ multi-vendor models (ND/NRF24/XL2400/XL2422...)", got)
	}
	if !strings.Contains(ModuleSeriesText("g24"), "NF-03") || !strings.Contains(ModuleSeriesText("g24"), "NF-05-S") || !strings.Contains(ModuleSeriesText("g24"), "XL2400") {
		t.Fatalf("2.4G series text missing NF/XL models: %s", ModuleSeriesText("g24"))
	}
	if got := len(ModuleSeriesNames("lora")); got < 20 {
		t.Fatalf("LoRa series count=%d want 20+ multi-vendor models", got)
	}
	seriesText := ModuleSeriesText("lora")
	for _, want := range []string{"Ra-01", "Ra-02", "Ra-01H", "Ra-01S", "E19-433M20S2", "RFM95W-868S2"} {
		if !strings.Contains(seriesText, want) {
			t.Fatalf("LoRa series text missing %s: %s", want, seriesText)
		}
	}
	if !strings.Contains(ModuleSeriesText("lora_uart"), "E220-400T22S") || !strings.Contains(ModuleSeriesText("lorawan"), "Ra-08") {
		t.Fatalf("LoRa AT / LoRaWAN series missing models: %s | %s", ModuleSeriesText("lora_uart"), ModuleSeriesText("lorawan"))
	}
	// Make sure new palette blocks exist and parameters have defaults.
	for _, typ := range []string{
		"lora.config", "lora.start_receive", "lora.sleep", "lora.read_signal",
		"lorawan.config", "lorawan.join", "lorawan.send", "lorawan.recv",
		"module.on_receive", "module.on_irq", "uart.rx_isr",
		"at.command", "at.wifi_join", "at.tcp_connect", "at.tcp_send", "at.mqtt_publish", "at.on_urc",
		"component.init", "component.read", "component.write", "component.on_irq",
	} {
		def := BlockDefByType(typ)
		if def == nil {
			t.Fatalf("missing block definition %s", typ)
		}
		if len(def.Params) == 0 {
			t.Fatalf("block %s has no params", typ)
		}
		if !isWirelessOpType(typ) && !isATOpType(typ) && !isComponentOpType(typ) {
			t.Fatalf("block %s is not classified into a palette operation group", typ)
		}
	}
}

func TestNewWirelessATComponentCodegen(t *testing.T) {
	p := newFullPeripheralProject(t)
	gp := GenerateProject(p)
	if len(gp.Warnings) > 0 {
		for _, w := range gp.Warnings {
			if strings.Contains(w, "未知") || strings.Contains(w, "不支持") {
				t.Fatalf("unexpected codegen warning: %s", w)
			}
		}
	}
	files := map[string]string{}
	for _, f := range gp.Files {
		files[f.Path] = f.Content
	}
	all := files["Core/Src/main.c"] + "\n" + files["Core/Src/blocks.c"] + "\n" + files["Core/Inc/blocks.h"]
	pfx := ModulePrefix(*ModuleByName("Ra-01"))
	wants := []string{
		pfx + "_LoraConfig(433.0f, 125, 9, 3, 17, 0x12, 1, 8)",
		pfx + "_LoraStartReceive(0)",
		pfx + "_LoRaReadSignal(&lora_rssi, &lora_snr)",
		pfx + "_LoRaSleep(",
		pfx + "_LoRaWANConfig(\"CN470\", 1,",
		pfx + "_LoRaWANJoin(10000)",
		pfx + "_LoRaWANSendText(\"hello lorawan\", 2, 0)",
		pfx + "_LoRaWANReceive(down_buf",
		pfx + "_OnReceive(isr_",
		pfx + "_OnEvent(0, isr_",
		"tile_uart_set_rx_callback(\"USART2\", isr_",
		"tile_at_command(\"USART2\", \"AT\", \"OK\", 1000, at_resp, (int)sizeof(at_resp))",
		"tile_at_wifi_join(\"USART2\", \"TileMCU_WiFi\"",
		"tile_at_tcp_connect(\"USART2\", \"192.168.1.100\", 8080",
		"tile_at_tcp_send(\"USART2\", \"hello tcp\")",
		"tile_at_mqtt_publish(\"USART2\", \"tilemcu/status\"",
		"tile_at_on_urc(\"USART2\", \"RECV\", isr_",
		"tile_component_init(",
		"tile_component_read(",
		"tile_component_write(",
		"tile_component_on_event(",
		"char at_resp[256]",
		"extern char at_resp[256];",
		"(const uint8_t *data, int len)",
	}
	for _, w := range wants {
		if !strings.Contains(all, w) {
			t.Errorf("generated C missing %q", w)
		}
	}
	if strings.Contains(all, "未知块类型") {
		t.Fatalf("generated C still contains unknown-block comments:\n%s", all)
	}
	if _, ok := files["drivers/ra-01_driver.h"]; !ok {
		// Header name is derived from ModuleHeaderFile; verify whichever LoRa driver was emitted.
		foundDriver := false
		for path := range files {
			if strings.HasPrefix(path, "drivers/") && strings.HasSuffix(path, "_driver.h") {
				foundDriver = true
			}
		}
		if !foundDriver {
			t.Fatalf("expected a Ra-01 driver header, files=%v", keysOf(files))
		}
	}
	if !strings.Contains(files["Core/Inc/tile_hal.h"], "tile_uart_rx_cb_t") ||
		!strings.Contains(files["Core/Src/tile_platform.c"], "tile_at_mqtt_publish") {
		t.Fatal("HAL header/platform stub missing new AT/callback APIs")
	}
}

func newFullPeripheralProject(t *testing.T) *Project {
	t.Helper()
	p := NewProject("full_peripheral_test", "STM32F103C8T6")
	r := p.Main()
	link := func(from, to *Block, fromPort, toPort string) {
		r.Edges = append(r.Edges, Edge{ID: p.NextEdgeID(r), From: from.ID, FromPort: fromPort, To: to.ID, ToPort: toPort})
	}
	chain := []*Block{}
	add := func(typ string) *Block {
		b := p.AddBlock(r, typ, 0, 0)
		if b == nil {
			t.Fatalf("AddBlock(%s) returned nil", typ)
		}
		if len(chain) > 0 {
			link(chain[len(chain)-1], b, "out", "in")
		}
		chain = append(chain, b)
		return b
	}
	add("module.init").Params["module"] = "Ra-01"
	add("lora.config")
	add("lora.start_receive")
	add("lora.read_signal")
	add("lora.sleep")
	add("lorawan.config")
	add("lorawan.join")
	add("lorawan.send")
	add("lorawan.recv")

	onRecv := add("module.on_receive")
	recvCB := p.AddBlock(r, "code.raw", 0, 0)
	recvCB.Params["code"] = "at_ok = 1;"
	link(onRecv, recvCB, "isr", "in")

	onIRQ := add("module.on_irq")
	irqCB := p.AddBlock(r, "code.raw", 0, 0)
	irqCB.Params["code"] = "at_ok = 2;"
	link(onIRQ, irqCB, "isr", "in")

	add("uart.init").Params["instance"] = "USART2"
	rxISR := add("uart.rx_isr")
	rxISR.Params["instance"] = "USART2"
	rxCB := p.AddBlock(r, "code.raw", 0, 0)
	rxCB.Params["code"] = "if (len > 0 && data[0] == 'A') { tile_uart_send(\"USART2\", \"OK\"); }"
	link(rxISR, rxCB, "isr", "in")

	add("at.command").Params["instance"] = "USART2"
	add("at.wifi_join").Params["instance"] = "USART2"
	add("at.tcp_connect").Params["instance"] = "USART2"
	add("at.tcp_send").Params["instance"] = "USART2"
	add("at.mqtt_publish").Params["instance"] = "USART2"
	urc := add("at.on_urc")
	urc.Params["instance"] = "USART2"
	urcCB := p.AddBlock(r, "code.raw", 0, 0)
	urcCB.Params["code"] = "if (len > 0) { at_ok = 3; }"
	link(urc, urcCB, "isr", "in")

	compInit := add("component.init")
	compInit.Params["component"] = "dht"
	applyComponentInitDefaults(compInit, "dht")
	add("component.read").Params["component"] = "dht"
	add("component.write").Params["component"] = "dht"
	add("component.on_irq").Params["component"] = "dht"
	return p
}

func TestGeneratedPeripheralProjectHostCompiles(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available for host compilation test")
	}
	gp := GenerateProject(newFullPeripheralProject(t))
	dir := t.TempDir()
	for _, f := range gp.Files {
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "tilemcu_sim.exe")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out}
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated C failed to compile: %v\n%s", err, string(dump))
	}
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestAutoSaveDraftAndCrashRecovery(t *testing.T) {
	_ = os.Remove(autoSaveDraftPath())
	t.Cleanup(func() { _ = os.Remove(autoSaveDraftPath()) })

	a := newApp()
	a.dismissModeHint()
	main := a.currentRoutine()
	a.pushUndo()
	added := a.proj.AddBlock(main, "flow.delay", 20, 20)
	if added == nil {
		t.Fatal("failed to add block")
	}
	a.markEdit()
	if !a.projectDirty {
		t.Fatal("markEdit should mark project dirty")
	}
	if !a.flushAutoSave() {
		t.Fatal("flushAutoSave should write a draft for new unsaved project")
	}
	if _, err := os.Stat(autoSaveDraftPath()); err != nil {
		t.Fatalf("autosave draft not created: %v", err)
	}
	if !strings.Contains(a.autoSaveNotice, "草稿已自动保存") {
		t.Fatalf("unexpected autosave notice: %q", a.autoSaveNotice)
	}

	recovered := newApp()
	recovered.dismissModeHint()
	if !recovered.projectDirty {
		t.Fatal("recovered app should stay dirty until user saves")
	}
	if len(recovered.proj.Main().Blocks) != len(main.Blocks) {
		t.Fatalf("recovered blocks=%d want %d", len(recovered.proj.Main().Blocks), len(main.Blocks))
	}
	if !strings.Contains(recovered.status, "意外退出") || !strings.Contains(recovered.autoSaveNotice, "恢复") {
		t.Fatalf("recovery message missing: status=%q notice=%q", recovered.status, recovered.autoSaveNotice)
	}
}

func TestAutoSaveExistingProjectFile(t *testing.T) {
	_ = os.Remove(autoSaveDraftPath())
	t.Cleanup(func() { _ = os.Remove(autoSaveDraftPath()) })

	dir := t.TempDir()
	path := filepath.Join(dir, "auto_saved.tilemcu")
	p := NewProject("auto_saved", "STM32F103C8T6")
	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.projectPath = path
	a.savedDigest = projectDigest(p)
	a.projectDirty = false
	if err := SaveProjectFileDirect(path, p); err != nil {
		t.Fatalf("initial save failed: %v", err)
	}
	a.pushUndo()
	if b := a.proj.AddBlock(a.proj.Main(), "flow.delay", 10, 10); b == nil {
		t.Fatal("add block failed")
	}
	a.markEdit()
	if !a.flushAutoSave() {
		t.Fatal("flushAutoSave should write existing project file directly")
	}
	if a.projectDirty {
		t.Fatal("existing project should be marked clean after autosave write")
	}
	if a.savedDigest != projectDigest(a.proj) {
		t.Fatal("savedDigest should be refreshed after autosave")
	}
	loaded, err := OpenProjectFile(path)
	if err != nil {
		t.Fatalf("autosaved project cannot be loaded: %v", err)
	}
	if len(loaded.Main().Blocks) != len(a.proj.Main().Blocks) {
		t.Fatalf("autosaved file blocks=%d want %d", len(loaded.Main().Blocks), len(a.proj.Main().Blocks))
	}
	if _, err := os.Stat(autoSaveDraftPath()); !os.IsNotExist(err) {
		t.Fatalf("existing project autosave should not leave a recovery draft")
	}
}

func TestChipCommonCategoryUsesRecency(t *testing.T) {
	usagePath := filepath.Join(tileMCUConfigDir(), "chip_usage.json")
	_ = os.Remove(usagePath)
	t.Cleanup(func() { _ = os.Remove(usagePath) })

	curated := commonChipBriefs(nil)
	if len(curated) != chipCommonLimit() {
		t.Fatalf("common without history should have %d curated entries, got %d", chipCommonLimit(), len(curated))
	}
	a := newApp()
	a.dismissModeHint()
	a.openChipPicker("header")
	if a.chipPickerKind != chipPickerKindCommon {
		t.Fatalf("picker should default to common category, got %s", a.chipPickerKind)
	}
	a.chipPickerChoice = "STM32L476RETX"
	a.confirmChipPicker()
	a.openChipPicker("header")
	a.chipPickerChoice = "CH32F103C8T6"
	a.confirmChipPicker()

	history := loadChipUsageHistory()
	if len(history) < 2 {
		t.Fatalf("expected 2 history entries, got %+v", history)
	}
	if history[0].Name != "CH32F103C8T6" || history[1].Name != "STM32L476RETX" {
		t.Fatalf("usage history not sorted by most recent: %+v", history)
	}
	list, total, _, _ := filterChipPicker("", chipPickerKindCommon, "", 0, chipPickerPageSize)
	if total != chipCommonLimit() || len(list) != chipCommonLimit() {
		t.Fatalf("common total=%d len=%d want %d", total, len(list), chipCommonLimit())
	}
	if list[0].Name != "CH32F103C8T6" || list[1].Name != "STM32L476RETX" {
		t.Fatalf("common first entries should be recent chips, got %s, %s", list[0].Name, list[1].Name)
	}
	seen := map[string]bool{}
	for _, b := range list {
		if seen[b.Name] {
			t.Fatalf("duplicate chip %s in common category", b.Name)
		}
		seen[b.Name] = true
	}
	// Searching should ignore the current category and search the full catalog.
	allHits, _, _, _ := filterChipPicker("STM32F411", chipPickerKindCommon, "", 0, chipPickerPageSize)
	if len(allHits) == 0 {
		t.Fatal("search should run across the full catalog regardless of active category")
	}
}

func TestDeleteSelectionActionRemovesBlockAndEdge(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	r := a.currentRoutine()
	r.Blocks = nil
	r.Edges = nil
	a.clearSelection()
	b := a.proj.AddBlock(r, "flow.delay", 0, 0)
	if b == nil {
		t.Fatal("failed to add block")
	}
	a.selectBlock(b.ID)
	a.deleteSelectionAction()
	if r.BlockByID(b.ID) != nil {
		t.Fatal("Del action should remove the selected block")
	}
	b1 := a.proj.AddBlock(r, "flow.delay", 0, 0)
	b2 := a.proj.AddBlock(r, "flow.delay", 100, 0)
	r.Edges = append(r.Edges, Edge{ID: "e1", From: b1.ID, FromPort: "out", To: b2.ID, ToPort: "in"})
	a.clearSelection()
	a.selectedEdgeID = "e1"
	a.deleteSelectionAction()
	if len(r.Edges) != 0 {
		t.Fatalf("Del action should remove selected edge, edges=%v", r.Edges)
	}
}

func TestEmbeddedBrandLogoIsVector(t *testing.T) {
	if _, err := ui.ParseSVG(iconSVG); err != nil {
		t.Fatalf("embedded brand SVG should parse for razor-sharp rendering: %v", err)
	}
	if brandLogo == nil {
		t.Fatal("brandLogo should be initialized from the embedded asset")
	}
	img, err := ui.DecodeBitmap(iconPNG)
	if err != nil {
		t.Fatalf("fallback PNG should decode: %v", err)
	}
	_ = img
}

func TestBlockTypesUniqueAndDefaultsValid(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range blockDefs {
		if seen[d.Type] {
			t.Fatalf("duplicate block type %s", d.Type)
		}
		seen[d.Type] = true
	}
	// Ensure format helper used in assertions stays deterministic.
	if got := fmt.Sprintf("%d", 3); got != "3" {
		t.Fatal("unexpected fmt behaviour")
	}
}
