package main

import (
	"strings"
	"testing"
)

func TestSTC32GSmartLockerTemplate(t *testing.T) {
	p := buildSTC32GSmartLockerTemplate()
	if p == nil || p.Chip != "STC32G12K128" {
		t.Fatalf("unexpected template: %+v", p)
	}
	// Must be built entirely from native blocks, no code.raw/custom fallback.
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if strings.HasPrefix(b.Type, "code.") {
				t.Fatalf("template must not rely on native C code blocks, found %s", b.Type)
			}
		}
	}
	gp := GenerateProject(p)
	if gp == nil {
		t.Fatal("GenerateProject returned nil")
	}
	byPath := map[string]string{}
	for _, f := range gp.Files {
		byPath[f.Path] = f.Content
	}
	mainSrc := byPath["Core/Src/main.c"]
	blocksSrc := byPath["Core/Src/blocks.c"]
	all := mainSrc + "\n" + blocksSrc
	for _, want := range []string{
		`tile_locker_step("P1.7", "P2.0", "P5.4", &B1Open);`,
		`tile_locker_step("P1.0", "P2.7", "P5.4", &B6Open);`,
		`tile_adc_read("ADC1", 3)`,
		`4095 - light_raw`,
		`tile_component_read_model(13, "DHT11", "temperature");`,
		`tile_component_read_model(13, "DHT11", "temperature_dec");`,
		`tile_component_read_model(13, "DHT11", "humidity");`,
		`tile_component_read_model(13, "DHT11", "humidity_dec");`,
		`温度:%02d.%d℃`,
		`湿度:%02d.%d%%`,
		`W%02d%dS%02d%dG%04d`,
		`databuf[0] == 49`,
		`databuf[0] == 55`,
		`tile_gpio_toggle("P6.6");`,
		`tile_uart_set_rx_callback`,
		`now_ms = tile_millis();`,
		"}\n            if (B1Open != 0) {",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("generated project missing %q", want)
		}
	}
	if _, ok := byPath["Core/Src/tile_locker.c"]; !ok {
		t.Fatal("missing generated tile_locker.c")
	}
	if _, ok := byPath["Core/Inc/tile_locker.h"]; !ok {
		t.Fatal("missing generated tile_locker.h")
	}
	uv := byPath["MDK-ARM/stc32g-smart-locker.uvproj"]
	if uv == "" {
		for path, content := range byPath {
			if strings.HasSuffix(path, ".uvproj") {
				uv = content
				break
			}
		}
	}
	for _, want := range []string{"tile_locker.c", "oled.c", "oled_font.c", "bsp_8051.c"} {
		if !strings.Contains(uv, want) {
			t.Errorf("C51 uvproj missing %s", want)
		}
	}
	bsp := byPath["Core/Src/bsp_8051.c"]
	for _, want := range []string{"#define TILEMCU_CHIP_STC32G 1", "case 5: return (unsigned char)((P5", "c51_dht_read", "ADC_CONTR", "uart1_isr"} {
		if !strings.Contains(bsp, want) {
			t.Errorf("C51 BSP missing %q", want)
		}
	}
	t.Logf("warnings: %v, blocks=%d, files=%d", gp.Warnings, gp.Blocks, len(gp.Files))
}