package app

import (
	"os"
	"strings"
	"testing"
)

// TestGapSensorHardwareBSPDispatch guards the real STM32 BSP path: the browser
// tile_platform.c has GAP_* dispatch, but STM32 exports replace that file with
// templates/bsp_stm32.c. Without these branches every gap sensor silently fell
// through to bsp_gpio_read(g_comp_pin).
func TestGapSensorHardwareBSPDispatch(t *testing.T) {
	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{
		"/* === BSP-GAP-SENSOR-DRIVER-CORE",
		"static int bsp_gap_sensor_read(int driver_id, const char *md, const char *ch)",
		"bsp_gap_sensor_init(driver_id);",
		"return bsp_gap_sensor_read(driver_id, md, ch);",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("templates/bsp_stm32.c missing %q", want)
		}
	}
	if !strings.Contains(src, "case BSP_COMP_ID_GAP_OPTICAL_SPECTRUM:") ||
		!strings.Contains(src, "case BSP_COMP_ID_GAP_PARTS_S32:") {
		t.Error("templates/bsp_stm32.c missing gap family case coverage")
	}
}
