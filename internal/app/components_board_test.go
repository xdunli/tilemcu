package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoardComponentCatalogAndMountNotes(t *testing.T) {
	groups := ComponentGroups()
	foundGroup := false
	for _, g := range groups {
		if g == BoardComponentGroup {
			foundGroup = true
			break
		}
	}
	if !foundGroup {
		t.Fatalf("component groups missing %q: %v", BoardComponentGroup, groups)
	}

	families := 0
	models := 0
	for _, c := range ListComponents() {
		if c.Group != BoardComponentGroup {
			continue
		}
		families++
		list := componentModelList(c)
		models += len(list)
		if len(list) < 10 && !strings.HasPrefix(c.ID, "t7_") {
			// t7_* active-chip families intentionally list only the exact
			// catalog models wired to their verified family runtime; several
			// families (e.g. DAC/CAN/UART bridge) legitimately have <10.
			t.Fatalf("board family %s has too few models: %d", c.ID, len(list))
		}
		if strings.TrimSpace(c.MountNote) == "" {
			t.Fatalf("board family %s missing direct-solder mount note", c.ID)
		}
		if strings.TrimSpace(c.DefaultBus) == "" || strings.TrimSpace(c.DefaultPin) == "" || strings.TrimSpace(c.DefaultAddr) == "" {
			t.Fatalf("board family %s missing defaults: bus=%q pin=%q addr=%q", c.ID, c.DefaultBus, c.DefaultPin, c.DefaultAddr)
		}
		seen := map[string]bool{}
		for _, m := range list {
			key := strings.ToLower(m)
			if seen[key] {
				t.Fatalf("board family %s has duplicate model %q", c.ID, m)
			}
			seen[key] = true
		}
		defs := ModelBlocksForFamily(c.ID)
		if len(defs) == 0 {
			t.Fatalf("board family %s produced no model blocks", c.ID)
		}
		initSeen := map[string]bool{}
		for _, d := range defs {
			if d.OpType == "component.sleep" || d.OpType == "component.deep_sleep" || d.OpType == "component.wake" {
				t.Fatalf("board family %s should not expose power-management model blocks: %s", c.ID, d.Name)
			}
			if d.OpType == "component.init" {
				initSeen[d.ModelName] = true
			}
		}
		for _, m := range list {
			if !initSeen[m] {
				t.Fatalf("board family %s missing init block for model %s", c.ID, m)
			}
		}
	}
	if families < 10 {
		t.Fatalf("expected at least 10 direct-solder families, got %d", families)
	}
	if models < 600 {
		t.Fatalf("expected at least 600 direct-solder models, got %d", models)
	}

	dht := ComponentByID("board_dht")
	if dht == nil {
		t.Fatal("board_dht family missing")
	}
	if dht.DefaultBus != "GPIO" || dht.DefaultPin != "PA0" {
		t.Fatalf("board_dht defaults = %s/%s, want GPIO/PA0", dht.DefaultBus, dht.DefaultPin)
	}
	help := ComponentHelpText("board_dht")
	for _, want := range []string{"DHT11 直焊裸片", "直焊装配：", "上拉", "读取通道示例"} {
		if !strings.Contains(help, want) {
			t.Fatalf("board_dht help missing %q:\n%s", want, help)
		}
	}
	spiAdc := ComponentByID("board_adc_dac")
	if spiAdc == nil || spiAdc.DefaultBus != "SPI1" || spiAdc.DefaultPin != "PA4" {
		t.Fatalf("board_adc_dac defaults wrong: %+v", spiAdc)
	}
	env := ComponentByID("board_env_sensor")
	if env == nil || env.DefaultBus != "I2C1" || env.DefaultPin != "PB6" || env.DefaultPin2 != "PB7" || env.DefaultAddr != "0x76" {
		t.Fatalf("board_env_sensor defaults wrong: %+v", env)
	}
	uart := ComponentByID("board_interface_uart")
	if uart == nil || uart.DefaultBus != "USART2" || uart.DefaultPin != "PA2" || uart.DefaultPin2 != "PA3" {
		t.Fatalf("board_interface_uart defaults wrong: %+v", uart)
	}

	// Palette search and model-block search must surface the direct-solder entry.
	foundSearch := false
	for _, c := range SearchComponents("DHT11 直焊裸片") {
		if c.ID == "board_dht" {
			foundSearch = true
			break
		}
	}
	if !foundSearch {
		t.Fatal("SearchComponents did not find board_dht for DHT11 直焊裸片")
	}
	defNames := map[string]bool{}
	for _, d := range SearchModelBlocks("DHT11 直焊裸片") {
		defNames[d.Name] = true
	}
	for _, want := range []string{"DHT11 直焊裸片 初始化", "DHT11 直焊裸片 读取温度", "DHT11 直焊裸片 设置报警阈值"} {
		if !defNames[want] {
			t.Fatalf("SearchModelBlocks missing %q", want)
		}
	}
	view := cliComponentViewFor(*dht, false)
	if view.MountNote == "" || view.MountNote != dht.MountNote {
		t.Fatalf("CLI component view must expose mountNote: %+v", view)
	}
}

func TestBoardComponentBlocksGenerateAndCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}

	p := NewProject("board_chip_test", "STM32F103C8T6")
	r := p.Main()
	link := func(from, to *Block, fromPort, toPort string) {
		r.Edges = append(r.Edges, Edge{ID: p.NextEdgeID(r), From: from.ID, FromPort: fromPort, To: to.ID, ToPort: toPort})
	}
	var chain []*Block
	addDef := func(def *BlockDef) *Block {
		if def == nil {
			t.Fatal("nil block def")
		}
		b := p.AddBlock(r, def.Type, 0, 0)
		if b == nil {
			t.Fatalf("AddBlock(%s) failed", def.Type)
		}
		if len(chain) > 0 {
			link(chain[len(chain)-1], b, "out", "in")
		}
		chain = append(chain, b)
		return b
	}
	findFamilyBlock := func(familyID, name string) *BlockDef {
		for _, d := range ModelBlocksForFamily(familyID) {
			if d != nil && d.Name == name {
				return d
			}
		}
		t.Fatalf("family %s missing block named %q", familyID, name)
		return nil
	}

	// One representative chain per direct-solder family.
	reps := []struct {
		family string
		model  string
		read   string
		write  string
	}{
		{"board_dht", "DHT11 直焊裸片", "读取温度", "设置报警阈值"},
		{"board_opamp", "LM358", "读取模拟电压", "设置比较阈值"},
		{"board_logic", "74HC595", "读取端口状态", "设置输出电平"},
		{"board_adc_dac", "ADS1262", "读取原始码值", "输出数值"},
		{"board_mosfet", "AO3400", "", "设置 PWM 占空比"},
		{"board_power", "AMS1117-3.3", "", "使能 / 软启动"},
		{"board_interface_spi", "MCP2515", "读取芯片 ID", "写寄存器 / 配置"},
		{"board_interface_uart", "CH340C", "读取接收字节", "发送字符串"},
		{"board_display_driver", "MAX7219", "读取亮度", "显示数字"},
		{"board_env_sensor", "BME688", "读取温度", "设置报警阈值"},
	}
	for _, rep := range reps {
		defs := map[string]*BlockDef{}
		for _, d := range ModelBlocksForFamily(rep.family) {
			if d != nil && d.ModelName == rep.model {
				defs[d.OpType+"|"+d.Name] = d
			}
		}
		var initDef *BlockDef
		for k, d := range defs {
			if strings.HasPrefix(k, "component.init|") {
				initDef = d
				break
			}
		}
		if initDef == nil {
			t.Fatalf("no init block for %s / %s", rep.family, rep.model)
		}
		addDef(initDef)
		if rep.read != "" {
			addDef(findFamilyBlock(rep.family, rep.model+" "+rep.read))
		}
		if rep.write != "" {
			addDef(findFamilyBlock(rep.family, rep.model+" "+rep.write))
		}
	}
	// Generic family init (no explicit model) must generate too.
	generic := p.AddBlock(r, "component.init", 0, 0)
	if generic == nil {
		t.Fatal("generic component.init add failed")
	}
	generic.Params["component"] = "board_env_sensor"
	link(chain[len(chain)-1], generic, "out", "in")
	chain = append(chain, generic)

	gp := GenerateProject(p)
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
	ids := byPath["Core/Inc/tile_model_ids.h"]
	for _, want := range []string{
		"TILE_COMP_ID_BOARD_DHT", "TILE_COMP_ID_BOARD_OPAMP", "TILE_COMP_ID_BOARD_LOGIC",
		"TILE_COMP_ID_BOARD_ADC_DAC", "TILE_COMP_ID_BOARD_MOSFET", "TILE_COMP_ID_BOARD_POWER",
		"TILE_COMP_ID_BOARD_INTERFACE_SPI", "TILE_COMP_ID_BOARD_INTERFACE_UART",
		"TILE_COMP_ID_BOARD_DISPLAY_DRIVER", "TILE_COMP_ID_BOARD_ENV_SENSOR",
	} {
		if !strings.Contains(ids, "#define "+want+" ") {
			t.Fatalf("tile_model_ids.h missing %s", want)
		}
	}
	mainC := byPath["Core/Src/main.c"]
	for _, want := range []string{
		"DHT11 直焊裸片", "LM358", "74HC595", "ADS1262", "AO3400", "AMS1117-3.3",
		"MCP2515", "CH340C", "MAX7219", "BME688", "tile_component_init(",
	} {
		if !strings.Contains(mainC, want) {
			t.Fatalf("main.c missing generated call for %s; main.c=\n%s", want, mainC)
		}
	}
	plat := byPath["Core/Src/tile_platform.c"]
	for _, want := range []string{
		"case TILE_COMP_ID_BOARD_DHT:", "case TILE_COMP_ID_BOARD_OPAMP:", "case TILE_COMP_ID_BOARD_LOGIC:",
		"case TILE_COMP_ID_BOARD_ADC_DAC:", "case TILE_COMP_ID_BOARD_MOSFET:", "case TILE_COMP_ID_BOARD_POWER:",
		"case TILE_COMP_ID_BOARD_INTERFACE_SPI:", "case TILE_COMP_ID_BOARD_INTERFACE_UART:",
		"case TILE_COMP_ID_BOARD_DISPLAY_DRIVER:", "case TILE_COMP_ID_BOARD_ENV_SENSOR:",
	} {
		if !strings.Contains(plat, want) {
			t.Fatalf("tile_platform.c missing runtime branch %s", want)
		}
	}
	out := filepath.Join(dir, "board_chip_sim.exe")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out}
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated board-chip C failed to compile: %v\n%s", err, string(dump))
	}
}
