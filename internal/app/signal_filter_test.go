package app

import (
	"strings"
	"testing"
)

func TestSignalFilterBlocksRegisteredAndUI(t *testing.T) {
	for _, typ := range []string{"adc.read", "signal.filter", "component.read"} {
		if BlockDefByType(typ) == nil {
			t.Fatalf("block not registered: %s", typ)
		}
	}
	adcDef := BlockDefByType("adc.read")
	if adcDef == nil {
		t.Fatal("adc.read definition missing")
	}
	hasFilter, hasAlpha := false, false
	for _, pd := range adcDef.Params {
		if pd.Key == "filter_mode" {
			hasFilter = true
		}
		if pd.Key == "filter_alpha" {
			hasAlpha = true
		}
	}
	if !hasFilter || !hasAlpha {
		t.Fatalf("adc.read missing filter params: filter=%v alpha=%v", hasFilter, hasAlpha)
	}

	// Model-specific analog component read blocks must expose the same filter.
	ph := ComponentByID("ph")
	if ph == nil {
		t.Fatal("ph component missing")
	}
	if !componentIsAnalogFamily(*ph) {
		t.Fatal("ph should be detected as an analog ADC component family")
	}
	def := componentOpDef(*ph, "PH-4502C", "ph-4502c", compOpSpec{Key: "read_ph", OpType: "component.read", Suffix: "读取 pH 值", Value: "ph"})
	if def == nil {
		t.Fatal("PH component read def missing")
	}
	modelHasFilter := false
	for _, pd := range def.Params {
		if pd.Key == "filter_mode" {
			modelHasFilter = true
		}
	}
	if !modelHasFilter {
		t.Fatal("analog model-specific component.read missing filter_mode")
	}

	// Digital generic component.read must stay free of analog filter params.
	a := &App{}
	dhtBlock := &Block{Type: "component.read", Params: map[string]string{"component": "dht"}}
	for _, pd := range a.visibleParams(dhtBlock) {
		if pd.Key == "filter_mode" || pd.Key == "filter_alpha" {
			t.Fatalf("digital component.read should not expose %s", pd.Key)
		}
	}
	phBlock := &Block{Type: "component.read", Params: map[string]string{"component": "ph"}}
	seenFilter := false
	for _, pd := range a.visibleParams(phBlock) {
		if pd.Key == "filter_mode" {
			seenFilter = true
		}
		if pd.Key == "filter_alpha" {
			t.Fatal("filter_alpha should stay hidden while filter is off")
		}
	}
	if !seenFilter {
		t.Fatal("analog component.read should expose filter_mode")
	}
	phBlock.Params["filter_mode"] = "工业抗工频（16次×2ms 去极值 + EMA）"
	seenAlpha := false
	for _, pd := range a.visibleParams(phBlock) {
		if pd.Key == "filter_alpha" {
			seenAlpha = true
		}
	}
	if !seenAlpha {
		t.Fatal("filter_alpha should appear for industrial EMA mode")
	}

	// Standalone filter UI exposes alpha only for EMA and threshold only for deadband.
	emaBlock := &Block{Type: "signal.filter", Params: map[string]string{"mode": "一阶低通 EMA"}}
	seenAlpha, seenThreshold := false, false
	for _, pd := range a.visibleParams(emaBlock) {
		if pd.Key == "alpha" {
			seenAlpha = true
		}
		if pd.Key == "threshold" {
			seenThreshold = true
		}
	}
	if !seenAlpha || seenThreshold {
		t.Fatalf("EMA standalone params wrong: alpha=%v threshold=%v", seenAlpha, seenThreshold)
	}
	deadBlock := &Block{Type: "signal.filter", Params: map[string]string{"mode": "死区防抖"}}
	seenAlpha, seenThreshold = false, false
	for _, pd := range a.visibleParams(deadBlock) {
		if pd.Key == "alpha" {
			seenAlpha = true
		}
		if pd.Key == "threshold" {
			seenThreshold = true
		}
	}
	if seenAlpha || !seenThreshold {
		t.Fatalf("deadband standalone params wrong: alpha=%v threshold=%v", seenAlpha, seenThreshold)
	}
}

func TestSignalFilterCodegenIsOptIn(t *testing.T) {
	p := NewProject("filter-off", "STM32F103C8T6")
	main := p.Main()
	b := p.AddBlock(main, "adc.read", 0, 0)
	b.Params["instance"] = "ADC1"
	b.Params["channel"] = "0"
	b.Params["variable"] = "adc_value"
	files := targetFileMap(GenerateProjectForTarget(p))
	blocks := files["Core/Src/blocks.c"]
	mainC := files["Core/Src/main.c"]
	if strings.Contains(blocks+mainC, "tile_filter_") || strings.Contains(blocks+mainC, "bsp_filter_") || strings.Contains(blocks+mainC, "filter_states") {
		t.Fatalf("filter-off project must emit zero filter code:\n%s", mainC)
	}
	if !strings.Contains(mainC, `tile_adc_read("ADC1", 0)`) && !strings.Contains(mainC, `bsp_adc_read("ADC1", 0)`) {
		t.Fatalf("legacy ADC call changed when filter is off:\n%s", mainC)
	}
}

func TestSignalFilterCodegenAndHostCompile(t *testing.T) {
	p := NewProject("filter-on", "STM32F103C8T6")
	main := p.Main()
	prev := ""
	add := func(typ string, params map[string]string) *Block {
		b := p.AddBlock(main, typ, 0, 0)
		for k, v := range params {
			b.Params[k] = v
		}
		if prev != "" {
			p.AddEdge(main, prev, "out", b.ID, "in")
		}
		prev = b.ID
		return b
	}
	add("adc.read", map[string]string{
		"instance": "ADC1", "channel": "0", "variable": "raw_fast",
		"filter_mode": "快速去极值（8次无延时）",
	})
	add("adc.read", map[string]string{
		"instance": "ADC1", "channel": "7", "variable": "raw_ph",
		"filter_mode": "工业抗工频（16次×2ms 去极值 + EMA）", "filter_alpha": "0.25",
	})
	add("signal.filter", map[string]string{
		"variable": "filt_ema", "value": "raw_ph", "mode": "一阶低通 EMA", "alpha": "0.20",
	})
	add("signal.filter", map[string]string{
		"variable": "filt_dead", "value": "raw_ph", "mode": "死区防抖", "threshold": "1.5",
	})
	add("signal.filter", map[string]string{
		"variable": "filt_mean", "value": "raw_fast", "mode": "去极值均值",
	})
	gp := GenerateProject(p)
	files := targetFileMap(gp)
	blocks := files["Core/Src/blocks.c"]
	mainC := files["Core/Src/main.c"]
	if blocks == "" {
		t.Fatal("generated blocks.c missing")
	}
	for _, want := range []string{
		`raw_fast = tile_adc_read_filtered("ADC1", 0, 1, 0.20f, &g_tile_filter_states[0]);`,
		`raw_ph = tile_adc_read_filtered("ADC1", 7, 2, 0.25f, &g_tile_filter_states[1]);`,
		`filt_ema = tile_filter_ema((float)(raw_ph), 0.20f, &g_tile_filter_states[2]);`,
		`filt_dead = tile_filter_deadband((float)(raw_ph), 1.5f, &g_tile_filter_states[3]);`,
		`tile_filter_trimmed(filt_s_`,
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated main.c missing %q:\n%s", want, mainC)
		}
	}
	for _, want := range []string{
		`tile_filter_state_t g_tile_filter_states[4];`,
		`(void)tile_adc_read(instance, ch);`,
		`n = (mode == 1) ? 8 : 16;`,
		`delay_ms = (mode == 1) ? 0 : 2;`,
	} {
		if !strings.Contains(blocks, want) {
			t.Errorf("generated blocks.c missing %q", want)
		}
	}
	if !strings.Contains(files["Core/Inc/blocks.h"], "extern tile_filter_state_t g_tile_filter_states[4];") {
		t.Errorf("generated blocks.h missing extern filter state declaration")
	}
	if strings.Count(blocks, "float tile_adc_read_filtered(") != 1 {
		t.Errorf("filter runtime should be emitted once, got %d", strings.Count(blocks, "float tile_adc_read_filtered("))
	}
	compileGeneratedHost(t, gp)
}

func TestAnalogComponentReadFilterCodegen(t *testing.T) {
	p := NewProject("ph-filter", "STM32F103C8T6")
	main := p.Main()
	b := p.AddBlock(main, "component.read", 0, 0)
	b.Params["component"] = "ph"
	b.Params["model"] = "PH-4502C"
	b.Params["instance"] = "ph1"
	b.Params["channel"] = "ph"
	b.Params["variable"] = "ph_raw"
	b.Params["filter_mode"] = "工业抗工频（16次×2ms 去极值 + EMA）"
	b.Params["filter_alpha"] = "0.20"
	files := targetFileMap(GenerateProjectForTarget(p))
	blocks := files["Core/Src/blocks.c"]
	mainC := files["Core/Src/main.c"]
	if !strings.Contains(mainC, "bsp_component_read_filtered(") {
		t.Fatalf("analog component read did not generate filtered call:\n%s", mainC)
	}
	if !strings.Contains(blocks, "bsp_component_raw_once(") {
		t.Fatalf("component filter runtime missing raw-once helper:\n%s", blocks)
	}
	if !strings.Contains(blocks, "bsp_delay_ms((unsigned)delay_ms);") {
		t.Fatalf("industrial mode must include 2ms inter-sample delay:\n%s", blocks)
	}
}

func TestSTM32DS18B20OneWireModeConfigAndDriver(t *testing.T) {
	p := NewProject("ds18b20-pp", "STM32F103C8T6")
	main := p.Main()
	init := p.AddBlock(main, "component.init", 0, 0)
	init.Params["component"] = "ds18b20"
	init.Params["model"] = "DS18B20"
	init.Params["pin"] = "PA0"
	init.Params["onewire_mode"] = "推挽+上拉输入（裸探头推荐）"
	read := p.AddBlock(main, "component.read", 0, 0)
	read.Params["component"] = "ds18b20"
	read.Params["model"] = "DS18B20"
	read.Params["channel"] = "temperature"
	read.Params["variable"] = "water_temp"
	read.Params["onewire_mode"] = "推挽+上拉输入（裸探头推荐）"
	p.AddEdge(main, init.ID, "out", read.ID, "in")
	files := targetFileMap(GenerateProjectForTarget(p))
	cfg := files["Core/Inc/bsp_app_config.h"]
	if !strings.Contains(cfg, "#define BSP_DS18B20_PP_MODE 1") || !strings.Contains(cfg, "#define BSP_DS18B20_OD_PULLUP 1") {
		t.Fatalf("push-pull DS18B20 mode not exported to bsp_app_config.h:\n%s", cfg)
	}
	bsp := files["Core/Src/bsp_stm32.c"]
	for _, want := range []string{
		`#include "bsp_app_config.h"`,
		"bsp_ds18b20_high_pp(",
		"bsp_ds18b20_reset(",
		"bsp_ds18b20_delay_us(12);",
	} {
		if !strings.Contains(bsp, want) {
			t.Errorf("exported bsp_stm32.c missing %q", want)
		}
	}

	// Default mode must be open-drain + internal pull-up.
	p2 := NewProject("ds18b20-od", "STM32F103C8T6")
	init2 := p2.AddBlock(p2.Main(), "component.init", 0, 0)
	init2.Params["component"] = "ds18b20"
	init2.Params["model"] = "DS18B20"
	files2 := targetFileMap(GenerateProjectForTarget(p2))
	cfg2 := files2["Core/Inc/bsp_app_config.h"]
	if !strings.Contains(cfg2, "#define BSP_DS18B20_PP_MODE 0") || !strings.Contains(cfg2, "#define BSP_DS18B20_OD_PULLUP 1") {
		t.Fatalf("default DS18B20 mode should be open-drain + pull-up:\n%s", cfg2)
	}
	if strings.Contains(bsp, "bsp_ds18b20_high_pp(") && !strings.Contains(bsp, "bsp_dwt_enable();") {
		t.Fatal("exported DS18B20 driver must enable DWT before reading CYCCNT")
	}
}

func TestCH32VFilterExportUsesRenamedBSPHelpers(t *testing.T) {
	p := NewProject("ch32v-filter", "CH32V307VCT6")
	p.Settings.TargetPlatform = "mounriver"
	main := p.Main()
	b := p.AddBlock(main, "adc.read", 0, 0)
	b.Params["instance"] = "ADC1"
	b.Params["channel"] = "0"
	b.Params["variable"] = "ph_raw"
	b.Params["filter_mode"] = "工业抗工频（16次×2ms 去极值 + EMA）"
	b.Params["filter_alpha"] = "0.20"
	files := targetFileMap(GenerateProjectForTarget(p))
	mainC := files["Core/Src/main.c"]
	blocks := files["Core/Src/blocks.c"]
	header := files["Core/Inc/blocks.h"]
	if !strings.Contains(mainC, "bsp_adc_read_filtered(") {
		t.Fatalf("CH32V main.c did not rename filtered ADC call:\n%s", mainC)
	}
	if !strings.Contains(blocks, "float bsp_adc_read_filtered(") || !strings.Contains(header, "bsp_adc_read_filtered(") {
		t.Fatalf("CH32V filter runtime/prototype mismatch; header:\n%s", header)
	}
	if strings.Contains(mainC+blocks+header, "tile_filter_") || strings.Contains(mainC+blocks+header, "tile_adc_read_filtered") {
		t.Fatalf("CH32V export leaked portable tile_ filter symbol")
	}
}

func TestSTM32DS18B20PushPullFirmwareBuilds(t *testing.T) {
	if findCompiler("arm-none-eabi-gcc") == nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := NewProject("ds18b20-fw-build", "STM32F103C8T6")
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	main := p.Main()
	init := p.AddBlock(main, "component.init", 0, 0)
	init.Params["component"] = "ds18b20"
	init.Params["model"] = "DS18B20"
	init.Params["pin"] = "PA0"
	init.Params["onewire_mode"] = "推挽+上拉输入（裸探头推荐）"
	read := p.AddBlock(main, "component.read", 0, 0)
	read.Params["component"] = "ds18b20"
	read.Params["model"] = "DS18B20"
	read.Params["channel"] = "temperature"
	read.Params["variable"] = "water_temp"
	read.Params["onewire_mode"] = "推挽+上拉输入（裸探头推荐）"
	p.AddEdge(main, init.ID, "out", read.ID, "in")
	t.Setenv("TILEMCU_FIRMWARE_DIR", t.TempDir())
	res := CompileProject(p, "auto")
	if res == nil || !res.OK {
		out := ""
		if res != nil {
			out = res.Output
		}
		t.Fatalf("STM32 DS18B20 push-pull firmware build failed: %+v\n%s", res, out)
	}
}
