package app

import (
	"os"
	"strings"
	"testing"
)

func TestSTM32F1SPIMisoConfiguredAsInput(t *testing.T) {
	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{
		"#if defined(BSP_FAMILY_F1)",
		"bsp_gpio_init((miso && miso[0]) ? miso : def_miso, BSP_GPIO_IN_PULLUP);",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("bsp_stm32.c missing STM32F1 MISO input config: %q", want)
		}
	}
}
