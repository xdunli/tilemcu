//go:build !js

package app

import (
	"strings"
	"testing"
)

// TestT7ActiveChipFamiliesWired checks the 9 new T7 active-chip component
// families are present in componentDB with the selected gap_catalog models.
func TestT7ActiveChipFamiliesWired(t *testing.T) {
	want := map[string]int{
		"t7_eeprom": 58, "t7_spi_nor": 56, "t7_io_expand": 26, "t7_rtc": 38,
		"t7_adc": 3, "t7_dac": 3, "t7_can": 5, "t7_uart_bridge": 2, "t7_sevenseg": 3,
		"t7_rf_sx126x": 3, "t7_rf_sx127x": 1, "t7_rf_sx128x": 2, "t7_rf_si446x": 4,
		"t7_rf_nrf24": 1, "t7_rf_cc2500": 1, "t7_rf_cc1101": 1,
	}
	total := 0
	byID := map[string]ComponentSpec{}
	for _, c := range ListComponents() {
		byID[c.ID] = c
	}
	for id, n := range want {
		c, ok := byID[id]
		if !ok {
			t.Fatalf("missing component family %s", id)
		}
		models := strings.Split(c.Models, " / ")
		if len(models) != n {
			t.Errorf("%s has %d models, want %d (%q)", id, len(models), n, c.Models)
		}
		total += len(models)
	}
	if total != 207 {
		t.Fatalf("T7 wired component models total = %d, want 207 (194 prior + 13 RF transceiver models)", total)
	}
}

// TestT7ActiveChipsGeneratedProjectBuilds builds a real STM32F103 project
// containing init/read/write blocks for every T7 active-chip family, forcing
// the BSP template's T7 dispatch and helper code through the compiler.
func TestT7ActiveChipsGeneratedProjectBuilds(t *testing.T) {
	if findCompiler("arm-none-eabi-gcc") == nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := NewProject("t7_active_build", "STM32F103C8T6")
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	main := p.Main()
	items := []struct{ comp, model, channel, value string }{
		{"t7_eeprom", "AT24C02C-SSHM-T", "value", "0x55"},
		{"t7_spi_nor", "W25Q128JVPIQ", "status", ""},
		{"t7_io_expand", "PCA9555PW(UMW)", "value", "1"},
		{"t7_rtc", "PCF8563T(UMW)", "second", ""},
		{"t7_adc", "ADS1115IDGSR", "value", ""},
		{"t7_dac", "MCP4725A0T-E/CH", "", "1000"},
		{"t7_can", "MCP2515-I/ST", "status", ""},
		{"t7_uart_bridge", "SC16IS752IPW,128", "", "0x03"},
		{"t7_sevenseg", "MAX7219EWG+T", "", "5"},
		{"t7_rf_sx126x", "SX1262IMLTRT", "status", "433"},
		{"t7_rf_sx127x", "SX1276IMLTRT", "version", "14"},
		{"t7_rf_sx128x", "SX1280IMLTRT", "status", "0"},
		{"t7_rf_si446x", "SI4463-C2A-GMR", "part", "1"},
		{"t7_rf_nrf24", "NRF24L01P-R", "status", "2440"},
		{"t7_rf_cc2500", "CC2500RGPR", "part", "0"},
		{"t7_rf_cc1101", "CC1101RGPR", "part", "0"},
	}
	var prev string
	for i, it := range items {
		b := p.AddBlock(main, "component.init", 0, float32(i))
		b.Params["component"] = it.comp
		b.Params["model"] = it.model
		if prev != "" {
			p.AddEdge(main, prev, "out", b.ID, "in")
		}
		prev = b.ID
		if it.channel != "" {
			rb := p.AddBlock(main, "component.read", 0, float32(i))
			rb.Params["component"] = it.comp
			rb.Params["model"] = it.model
			rb.Params["channel"] = it.channel
			rb.Params["variable"] = "t7_val"
			p.AddEdge(main, prev, "out", rb.ID, "in")
			prev = rb.ID
		}
		if it.value != "" {
			wb := p.AddBlock(main, "component.write", 0, float32(i))
			wb.Params["component"] = it.comp
			wb.Params["model"] = it.model
			wb.Params["channel"] = it.channel
			wb.Params["value"] = it.value
			p.AddEdge(main, prev, "out", wb.ID, "in")
			prev = wb.ID
		}
	}
	gp := GenerateProjectForTarget(p)
	bsp := generatedFileContent(gp, "Core/Src/bsp_stm32.c")
	for _, want := range []string{
		"bsp_t7_active_chip_init(", "bsp_t7_active_chip_read(", "bsp_t7_active_chip_write(",
		"BSP_COMP_ID_T7_EEPROM", "BSP_COMP_ID_T7_SEVENSEG",
	} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("generated bsp_stm32.c missing T7 marker %q", want)
		}
	}
	fwBase := t.TempDir()
	t.Setenv("TILEMCU_FIRMWARE_DIR", fwBase)
	res := CompileProject(p, "auto")
	if res == nil || !res.OK {
		t.Fatalf("T7 active-chip firmware build failed: %+v\n%s", res, func() string {
			if res == nil {
				return ""
			}
			return res.Output
		}())
	}
}
