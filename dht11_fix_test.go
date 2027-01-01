package main

import (
	"strings"
	"testing"
)

func TestDHT11EmptyInstancesAlignWithInit(t *testing.T) {
	p := NewProject("dht-align", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "component.init", 0, 0)
	initB.Params["component"] = "dht"
	initB.Params["model"] = "DHT11"
	initB.Params["pin"] = "PB10"
	initB.Params["instance"] = ""
	readT := p.AddBlock(main, "component.read", 0, 0)
	readT.Params["component"] = "dht"
	readT.Params["model"] = "DHT11"
	readT.Params["channel"] = "temperature"
	readT.Params["variable"] = "temp"
	readT.Params["instance"] = ""
	readH := p.AddBlock(main, "component.read", 0, 0)
	readH.Params["component"] = "dht"
	readH.Params["model"] = "DHT11"
	readH.Params["channel"] = "humidity"
	readH.Params["variable"] = "hum"
	readH.Params["instance"] = ""
	p.AddEdge(main, initB.ID, "out", readT.ID, "in")
	p.AddEdge(main, readT.ID, "out", readH.ID, "in")

	gp := GenerateProjectForTarget(p)
	blocks := generatedFileContent(gp, "Core/Src/blocks.c")
	if blocks == "" {
		t.Fatal("generated blocks.c missing")
	}
	if strings.Contains(blocks, "bsp_component_select(1)") {
		t.Fatalf("empty DHT instances selected slot 1 instead of init slot 0:\n%s", blocks)
	}
	if !strings.Contains(blocks, "bsp_component_select(0)") {
		mainC := generatedFileContent(gp, "Core/Src/main.c")
		if !strings.Contains(mainC, "bsp_component_select(0)") {
			t.Fatalf("DHT blocks did not select slot 0:\nblocks.c:\n%s\nmain.c:\n%s", blocks, mainC)
		}
	}
}

func TestDHT11GeneratedProjectBuilds(t *testing.T) {
	if findCompiler("arm-none-eabi-gcc") == nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := NewProject("dht_build", "STM32F103C8T6")
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	main := p.Main()
	initB := p.AddBlock(main, "component.init", 0, 0)
	initB.Params["component"] = "dht"
	initB.Params["model"] = "DHT11"
	initB.Params["pin"] = "PB10"
	readT := p.AddBlock(main, "component.read", 0, 0)
	readT.Params["component"] = "dht"
	readT.Params["model"] = "DHT11"
	readT.Params["channel"] = "temperature"
	readT.Params["variable"] = "temp"
	p.AddEdge(main, initB.ID, "out", readT.ID, "in")
	gp := GenerateProjectForTarget(p)
	bsp := generatedFileContent(gp, "Core/Src/bsp_stm32.c")
	for _, want := range []string{
		"bsp_dht_wait_level_reg",
		"bsp_dht_read_raw",
		"g_comp_cur->dht_valid",
		"1000u",
		"2000u",
	} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("generated BSP missing DHT fix marker %q", want)
		}
	}
	fwBase := t.TempDir()
	t.Setenv("TILEMCU_FIRMWARE_DIR", fwBase)
	res := CompileProject(p, "auto")
	if res == nil || !res.OK {
		t.Fatalf("DHT project firmware build failed: %+v\n%s", res, func() string {
			if res == nil {
				return ""
			}
			return res.Output
		}())
	}
}

func TestOLEDFormatNumericRunes(t *testing.T) {
	got := oledFormatNumericRunes("Temp: %d C")
	if !strings.Contains(got, "0123456789") || !strings.Contains(got, "-.+") {
		t.Fatalf("numeric format runes = %q", got)
	}
	hex := oledFormatNumericRunes("ID: %02X")
	if !strings.Contains(hex, "abcdef") || !strings.Contains(hex, "ABCDEF") {
		t.Fatalf("hex format runes = %q", hex)
	}
	if got := oledFormatNumericRunes("plain %s text"); got != "" {
		t.Fatalf("non-numeric format should not add runes, got %q", got)
	}
}

func TestOLEDFormattedValueAddsDigitsEvenWithFontBlock(t *testing.T) {
	p := NewProject("oled-format", "STM32F103C8T6")
	main := p.Main()
	fontBlock := p.AddBlock(main, "oled.font_chars", 0, 0)
	fontBlock.Params["chars"] = "温度湿度"
	initB := p.AddBlock(main, "oled.init", 0, 0)
	show := p.AddBlock(main, "oled.show", 0, 0)
	show.Params["text"] = "Temp: %d C"
	show.Params["args"] = "temp"
	show.Params["font"] = "16x16"
	show.Params["mode"] = "文本"
	p.AddEdge(main, initB.ID, "out", show.ID, "in")

	byFont, _ := oledGlyphRuneSet(p)
	runes := byFont["16"]
	for _, ch := range "0123456789-.+" {
		if !runes[ch] {
			t.Fatalf("formatted numeric rune %q missing even with font block: %v", ch, runes)
		}
	}
}