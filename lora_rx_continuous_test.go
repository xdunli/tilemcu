package main

import (
	"strings"
	"testing"
)

func loraGeneratedMainText(t *testing.T, p *Project) string {
	t.Helper()
	gp := GenerateProject(p)
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" {
			return f.Content
		}
	}
	t.Fatalf("generated project missing Core/Src/main.c")
	return ""
}

func TestLoraDriversContinuousRxAndGrace(t *testing.T) {
	sx126xCases := []struct {
		model string
		want  []string
	}{
		{
			model: "Ra-01S",
			want: []string{
				"LoraSetRxWaitMs",
				"LoraSetRxGraceMs",
				"__P___g_rx_wait = (timeout_ms > 0) ? timeout_ms : 0;",
				"!(irq & (0x0002 | 0x0200 | 0x0020 | 0x0040))",
				"(irq & (0x0004 | 0x0010))",
				"__P___g_rx_wait == 0 || waited < __P___g_rx_wait",
			},
		},
		{
			model: "Ra-01SC",
			want: []string{
				"LoraSetRxWaitMs",
				"LoraSetRxGraceMs",
				"__P___g_rx_wait = (timeout_ms > 0) ? timeout_ms : 0;",
				"!(irq & (0x0002 | 0x0200 | 0x0020 | 0x0040))",
				"(irq & (0x0004 | 0x0010))",
				"__P___g_rx_wait == 0 || waited < __P___g_rx_wait",
			},
		},
		{
			model: "Ra-01",
			want: []string{
				"LoraSetRxWaitMs",
				"LoraSetRxGraceMs",
				"__P___g_rx_wait = (timeout_ms > 0) ? timeout_ms : 0;",
				"!(irq & (0x40 | 0x80))",
				"(irq & 0x10)",
			},
		},
		{
			model: "Ra-11",
			want: []string{
				"LoraSetRxWaitMs",
				"LoraSetRxGraceMs",
				"__P___g_rx_wait = (timeout_ms > 0) ? timeout_ms : 0;",
				"term = (1UL << 3) | (1UL << 10) | (1UL << 6) | (1UL << 7);",
				"active = (1UL << 4) | (1UL << 5);",
			},
		},
		{
			model: "Ra-20",
			want: []string{
				"LoraSetRxWaitMs",
				"LoraSetRxGraceMs",
				"__P___g_rx_wait = (timeout_ms > 0) ? timeout_ms : 0;",
				"term = (1UL << 18) | (1UL << 21) | (1UL << 9) | (1UL << 22);",
				"active = (1UL << 5) | (1UL << 6);",
			},
		},
	}
	for _, tc := range sx126xCases {
		m := ModuleByName(tc.model)
		if m == nil {
			t.Fatalf("module %s not found", tc.model)
		}
		prefix := ModulePrefix(*m)
		h := ModuleDriverHeader(*m)
		for _, want := range tc.want {
			want = strings.ReplaceAll(want, "__P__", prefix)
			if !strings.Contains(h, want) {
				t.Errorf("%s driver missing %q", tc.model, want)
			}
		}
		guard := "if (timeout_ms <= 0 && " + prefix + "_g_rx_continuous) {"
		if !strings.Contains(h, guard) {
			t.Errorf("%s driver missing continuous-RX restart guard %q", tc.model, guard)
		}
	}

	multi := loraMultiDriverHeaderSource()
	for _, want := range []string{
		"int rx_wait_ms;",
		"int rx_grace_ms;",
		"int rx_continuous;",
		"tilemcu_lora_set_rx_wait_ms",
		"tilemcu_lora_set_rx_grace_ms",
		"!(q & (0x0002 | 0x0200 | 0x0020 | 0x0040))",
		"(q & (0x0004 | 0x0010))",
		"!(irq & (0x40 | 0x80))",
		"(irq & 0x10)",
		"if (irq[1] & 0x80) { /* CAD Done = IRQ bit7 */",
		"int detected = (irq[0] & 0x01) ? 1 : 0; /* CAD Detected = IRQ bit8 */",
		"rx_event = (irq[1] & 0x02) ? 1 : 0; /* RxDone = IRQ bit1 */",
		"c->rx_continuous = 0;",
	} {
		if !strings.Contains(multi, want) {
			t.Errorf("multi-instance LoRa driver missing %q", want)
		}
	}
}

func TestLoraStartReceiveCustomRxConfigCodegen(t *testing.T) {
	// Default continuous receive: no setter emitted, zero-timeout continuous RX.
	p := NewProject("rx-default", "STM32F103C8T6")
	blocks := loraBaseBlocks("Ra-01", "lora_main")
	blocks = append(blocks, &Block{Type: "lora.start_receive", Params: map[string]string{
		"module": "Ra-01", "instance": "lora_main", "mode": "连续接收",
	}})
	for i, b := range blocks {
		b.ID = "b" + string(rune('1'+i))
	}
	p.Main().Blocks = append(p.Main().Blocks, blocks...)
	mainC := loraGeneratedMainText(t, p)
	if !strings.Contains(mainC, "_LoraStartReceive(0);") {
		t.Errorf("default continuous receive should call _LoraStartReceive(0)")
	}
	if strings.Contains(mainC, "_LoraSetRxWaitMs(") || strings.Contains(mainC, "_LoraSetRxGraceMs(") {
		t.Errorf("default continuous receive should not emit custom setter calls")
	}

	// Custom wait/grace: setter calls emitted after StartReceive.
	p2 := NewProject("rx-custom", "STM32F103C8T6")
	blocks2 := loraBaseBlocks("Ra-01", "lora_main")
	blocks2 = append(blocks2, &Block{Type: "lora.start_receive", Params: map[string]string{
		"module": "Ra-01", "instance": "lora_main", "mode": "连续接收",
		"wait_ms": "80", "grace_ms": "1500",
	}})
	for i, b := range blocks2 {
		b.ID = "b" + string(rune('1'+i))
	}
	p2.Main().Blocks = append(p2.Main().Blocks, blocks2...)
	mainC2 := loraGeneratedMainText(t, p2)
	for _, want := range []string{
		"_LoraStartReceive(0);",
		"_LoraSetRxWaitMs(80);",
		"_LoraSetRxGraceMs(1500);",
	} {
		if !strings.Contains(mainC2, want) {
			t.Errorf("custom RX codegen missing %q", want)
		}
	}

	// Two same-model LoRa modules select the shared multi-instance driver.
	p3 := NewProject("rx-multi", "STM32F103C8T6")
	blocks3 := loraBaseBlocks("Ra-01", "lora_a")
	blocks3 = append(blocks3, loraBaseBlocks("Ra-01", "lora_b")...)
	blocks3 = append(blocks3, &Block{Type: "lora.start_receive", Params: map[string]string{
		"module": "Ra-01", "instance": "lora_a", "mode": "连续接收",
		"wait_ms": "120", "grace_ms": "2000",
	}})
	for i, b := range blocks3 {
		b.ID = "b" + string(rune('1'+i))
	}
	p3.Main().Blocks = append(p3.Main().Blocks, blocks3...)
	mainC3 := loraGeneratedMainText(t, p3)
	for _, want := range []string{
		`tilemcu_lora_start_receive("lora_a", 0);`,
		`tilemcu_lora_set_rx_wait_ms("lora_a", 120);`,
		`tilemcu_lora_set_rx_grace_ms("lora_a", 2000);`,
	} {
		if !strings.Contains(mainC3, want) {
			t.Errorf("multi-instance custom RX codegen missing %q", want)
		}
	}
}
