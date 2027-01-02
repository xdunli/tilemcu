package app

import (
	"strings"
	"testing"
)

func TestPruneBSPKeepsSameNameConditionalCalls(t *testing.T) {
	src := `
static int bsp_low_power_rtc_init(void) { return 1; }
#if defined(STM32F1)
static int bsp_low_power_rtc_arm(void) { return bsp_low_power_rtc_init(); }
#else
static int bsp_low_power_rtc_arm(void) { return 0; }
#endif
static int bsp_truly_unused(void) { return 7; }
void bsp_mcu_low_power_enter(void) { (void)bsp_low_power_rtc_arm(); }
`
	out := pruneBSPUnreachableStaticFunctions(src)
	if !strings.Contains(out, "bsp_low_power_rtc_arm(void)") {
		t.Fatalf("reachable RTC arm was pruned:\n%s", out)
	}
	if !strings.Contains(out, "bsp_low_power_rtc_init(void)") {
		t.Fatalf("RTC init called from #if branch was wrongly pruned:\n%s", out)
	}
	if strings.Contains(out, "bsp_truly_unused(void)") {
		t.Fatalf("unused static helper should still be pruned:\n%s", out)
	}
}

func TestSTM32KeilExportKeepsRTCArmDependency(t *testing.T) {
	p := NewProject("rtc-prune-keil", "STM32F103C8T6")
	files := targetFileMap(GenerateProjectForTarget(p))
	bsp := files["Core/Src/bsp_stm32.c"]
	if bsp == "" {
		t.Fatal("generated STM32 project missing Core/Src/bsp_stm32.c")
	}
	if !strings.Contains(bsp, "bsp_low_power_rtc_arm(") {
		t.Fatal("generated bsp_stm32.c missing bsp_low_power_rtc_arm")
	}
	if !strings.Contains(bsp, "bsp_low_power_rtc_init(") {
		t.Fatal("generated bsp_stm32.c kept bsp_low_power_rtc_arm but pruned bsp_low_power_rtc_init")
	}
	// The generated RTC arm call must have a definition or declaration in the
	// same translation unit; this is the Keil AC6 undeclared-function guard.
	if idx := strings.Index(bsp, "bsp_low_power_rtc_arm("); idx >= 0 {
		// call site is not a static prototype when pruning succeeded; ensure the
		// helper prototype/definition exists somewhere before the call or in a
		// conditional branch that stays compiled.
		if !strings.Contains(bsp, "static int bsp_low_power_rtc_init(void)") &&
			!strings.Contains(bsp, "int bsp_low_power_rtc_init(void)") {
			t.Fatal("generated bsp_stm32.c has no bsp_low_power_rtc_init declaration/definition")
		}
	}
}
