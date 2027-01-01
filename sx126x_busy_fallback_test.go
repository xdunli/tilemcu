package main

import (
	"strings"
	"testing"
)

func TestSX126xHasBusyFallbackTiming(t *testing.T) {
	mod := ModuleByName("Ra-01SC")
	if mod == nil {
		t.Fatal("Ra-01SC module not found")
	}
	h := ModuleDriverHeader(*mod)
	for _, want := range []string{
		"tile_delay_ms(1);",
		"BUSY 引脚未接时用保守延时等待芯片完成当前命令",
		"tile_delay_ms(5); /* 等待芯片镜像校准完成",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("Ra-01SC driver missing %q", want)
		}
	}

	// SX127x 没有 BUSY 引脚，不应被注入 SX126x 的保守等待。
	if mod127 := ModuleByName("Ra-01"); mod127 != nil {
		h127 := ModuleDriverHeader(*mod127)
		if strings.Contains(h127, "BUSY 引脚未接时用保守延时等待芯片完成当前命令") {
			t.Error("SX127x driver should not contain SX126x BUSY fallback delay")
		}
	}
}