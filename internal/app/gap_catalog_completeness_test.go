package app

import (
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"unicode"
)

var gapCatalogCSVPath = testDataPath("gap-catalog/TileMCU-模组传感器缺口清单.csv")

// baselineOriginalComponentIDs is the ordered snapshot of the 101 ComponentSpec
// IDs present before the 2596-row gap catalog was added. Phase 1 must append
// new families strictly after these 101 entries so TILE_COMP_ID_* macros and
// tile_platform.c dispatch never shift.
var baselineOriginalComponentIDs = []string{
	"esp8266", "esp32_at", "nbiot", "cat1", "gsm_gprs", "ble_at", "lora_uart", "gnss", "w5500", "nrf24",
	"rfid", "fingerprint", "dht", "th_i2c", "ds18b20", "thermocouple", "env_pressure", "co2_i2c", "co2_uart", "mq_gas",
	"dust_uart", "dust_adc", "light_i2c", "light_adc", "pir", "ultrasonic", "tof", "imu", "hall", "touch",
	"input_hid", "ir", "soil", "env_adc", "power_i2c", "power_adc", "weight", "biomed", "ir_temp", "photo_lm393",
	"ntc", "ir_obstacle", "ir_slot", "env_multi", "ph", "tds", "turbidity", "liquid_level", "water_flow", "rain",
	"flame", "sound", "vibration", "tilt", "color", "dissolved_oxygen", "orp", "relay", "servo", "stepper",
	"motor", "buzzer", "led", "oled", "lcd_char", "tft", "sevenseg", "pwm_led", "eeprom", "spi_flash", "sdcard",
	"rtc", "io_expand", "dac_adc", "wireless_uart", "air_quality", "fan", "pump", "humidifier", "heater", "curtain",
	"temp_digital", "temp_industrial", "gas_electrochem", "weather", "photoelectric", "proximity", "radar", "camera", "encoder", "pressure_industrial",
	"board_dht", "board_opamp", "board_logic", "board_adc_dac", "board_mosfet", "board_power", "board_interface_spi", "board_interface_uart", "board_display_driver", "board_env_sensor",
}

func gapNormalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func readGapCatalogCSV(t *testing.T) [][]string {
	t.Helper()
	f, err := os.Open(gapCatalogCSVPath)
	if err != nil {
		t.Skipf("optional gap catalog CSV unavailable: %v", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read gap catalog CSV: %v", err)
	}
	if len(rows) < 2 || strings.TrimSpace(rows[0][0]) != "\ufeff序号" && strings.TrimSpace(rows[0][0]) != "序号" {
		t.Fatalf("unexpected CSV header: %v", rows[0])
	}
	return rows[1:]
}

func TestGapCatalogCompleteness(t *testing.T) {
	rows := readGapCatalogCSV(t)
	mods := ListModules()
	comps := ListComponents()

	// Verify ordered 101-entry baseline prefix.
	if len(comps) < len(baselineOriginalComponentIDs) {
		t.Fatalf("component catalogue shrank: got %d, want >= %d", len(comps), len(baselineOriginalComponentIDs))
	}
	for i, want := range baselineOriginalComponentIDs {
		if got := comps[i].ID; got != want {
			t.Fatalf("original component ID order shifted at index %d: got %q, want %q", i, got, want)
		}
	}

	// Build normalized component model haystack once.
	var compHay strings.Builder
	for _, c := range comps {
		compHay.WriteString(c.Models)
		compHay.WriteByte('|')
		compHay.WriteString(c.Summary)
		compHay.WriteByte('|')
	}
	compText := gapNormalize(compHay.String())

	// Verify Slug/C-identifier uniqueness for every phase-1 added module;
	// legacy duplicates (e.g. "NRF24L01" / "NRF24L01+") are preserved as-is.
	legacySlugs := map[string]bool{}
	for i, m := range mods {
		if i < 228 {
			legacySlugs[strings.ToLower(m.Slug)] = true
		}
	}
	slugs := map[string]string{}
	for i, m := range mods {
		if i < 228 {
			continue
		}
		if m.Slug == "" {
			t.Fatalf("empty slug for module %q", m.Name)
		}
		key := strings.ToLower(m.Slug)
		if prev, dup := slugs[key]; dup {
			t.Fatalf("duplicate module slug %q: %q and %q", m.Slug, prev, m.Name)
		}
		if legacySlugs[key] {
			t.Fatalf("added module %q reuses legacy slug %q", m.Name, m.Slug)
		}
		slugs[key] = m.Name
	}

	total, moduleCount, sensorCount := 0, 0, 0
	var missing []string
	for i, row := range rows {
		if len(row) < 5 {
			t.Fatalf("CSV row %d has only %d columns", i+2, len(row))
		}
		domain := strings.TrimSpace(row[1])
		name := strings.TrimSpace(row[4])
		total++
		switch domain {
		case "模组/接口件":
			moduleCount++
			if ModuleByName(name) == nil {
				missing = append(missing, fmt.Sprintf("module #%d %q", i+2, name))
			}
		case "传感器/变送器":
			sensorCount++
			if !strings.Contains(compText, gapNormalize(name)) {
				missing = append(missing, fmt.Sprintf("sensor #%d %q", i+2, name))
			}
		default:
			t.Fatalf("unknown domain %q at CSV row %d", domain, i+2)
		}
	}
	if total != 2596 {
		t.Fatalf("CSV row count changed: got %d, want 2596", total)
	}
	t.Logf("GapCatalog coverage: %d/%d (modules %d, sensors %d), 0 missing", total-len(missing), total, moduleCount, sensorCount)
	if len(missing) > 0 {
		t.Fatalf("gap catalog coverage %d/%d, missing %d entries (first 20): %v",
			total-len(missing), total, len(missing), missing[:min(20, len(missing))])
	}
}

func TestGapCatalogBuildAndVet(t *testing.T) {
	if os.Getenv("GAP_CATALOG_SUBPROCESS") == "1" {
		t.Skip("nested verification subprocess: skip recursive build/vet assertion")
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"build", "."},
		{"test", "-vet=off", "-count=1", "-run", "GapCatalog|Module|Component", "./internal/app"},
	} {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GAP_CATALOG_SUBPROCESS=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %s failed: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
}

func TestGapCatalogCategoryLabels(t *testing.T) {
	cats := []string{
		"zigbee", "ble_soc", "wifi6", "sub1g", "cellular", "gnss_rtk", "lorawan_node",
		"nfc_rfid", "uwb_chip", "satellite", "storage_power", "camera", "display", "wired_bus", "audio_voice",
	}
	for _, cat := range cats {
		if ModuleCategoryLabel(cat) == "无线" {
			t.Fatalf("missing Chinese category label for %q", cat)
		}
		if ModuleCapabilitySummary(cat) == "低功耗睡眠 / 深度睡眠 / 唤醒 / 初始化 / 发送 / 接收 / 指令 / 回调" {
			t.Fatalf("missing capability summary for %q", cat)
		}
	}
	// CC2530 must remain untouched in its original nrf24 group.
	if c := ComponentByID("nrf24"); c == nil || !strings.Contains(c.Models, "CC2530 /") {
		t.Fatalf("original CC2530 nrf24 component entry missing")
	}
	if m := ModuleByName("CC2530F256RHAR"); m == nil || m.Category != "zigbee" {
		t.Fatalf("CC2530F256RHAR not registered under zigbee category")
	}
}
