package main

import (
	"strings"
	"testing"
)

func TestBSPTemplateSupportsRTCTimedWake(t *testing.T) {
	for _, want := range []string{
		"HAL_RTC_SetAlarm_IT",
		"RTC_Alarm_IRQHandler",
		"__HAL_RCC_BKP_CLK_ENABLE",
		"bsp_low_power_rtc_arm",
		"while (!g_bsp_rtc_alarm_wake)",
	} {
		if !strings.Contains(bspSTM32Source, want) {
			t.Fatalf("bsp_stm32 template missing RTC low-power support: %s", want)
		}
	}
}
