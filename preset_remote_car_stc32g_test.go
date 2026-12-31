package main

import (
	"strings"
	"testing"
)

func TestRemoteCarSTC32GTemplateBuildsAndGenerates(t *testing.T) {
	tpl := TemplateByID("remote-car-line-track-obstacle-avoid-temperature-stc32g")
	if tpl == nil {
		t.Fatal("remote-car STC32G template missing from ListProjectTemplates")
	}
	if tpl.Category != TemplateCategoryProjects {
		t.Fatalf("category = %q, want %q", tpl.Category, TemplateCategoryProjects)
	}
	p := tpl.Build()
	if p == nil || p.Main() == nil {
		t.Fatal("remote-car STC32G template did not build")
	}
	if p.Chip != "STC32G12K128" {
		t.Fatalf("chip = %q, want STC32G12K128", p.Chip)
	}
	if len(p.Variables) < 20 {
		t.Fatalf("expected pre-created variables, got %d", len(p.Variables))
	}
	haveVar := map[string]bool{}
	for _, v := range p.Variables {
		haveVar[v.Name] = true
	}
	for _, want := range []string{"car_state", "state", "cmd", "pwm", "uart_cmd", "distance_cm", "temp_x10", "adc_raw", "voltage_mv", "now_ms"} {
		if !haveVar[want] {
			t.Errorf("missing variable %s", want)
		}
	}
	if issues := ValidateProject(p); len(issues) > 0 {
		for _, issue := range issues {
			if issue.Severity == "error" {
				t.Errorf("template validation error: %s", issue.Message)
			}
		}
	}

	var allParams strings.Builder
	blockTypes := map[string]int{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			blockTypes[b.Type]++
			if b.Type == "code.custom" || b.Type == "code.global" {
				t.Errorf("template must not use C fallback block: %s", b.Type)
			}
			for _, v := range b.Params {
				allParams.WriteString(v)
				allParams.WriteByte(',')
			}
		}
	}
	for _, pin := range []string{"P0.1", "P1.3", "P4.0", "P4.7", "P4.5", "P4.4", "P3.6", "P3.7", "P1.4", "P1.5", "P1.6", "P1.7", "P4.1", "P4.2", "P4.3", "P3.2", "P0.6"} {
		if !strings.Contains(allParams.String(), pin) {
			t.Errorf("template missing pin %s", pin)
		}
	}
	for _, typ := range []string{"gpio.init", "component.init", "component.read", "oled.init", "oled.show", "uart.init", "uart.rx_isr", "adc.read", "pwm.dynamic", "pwm.stop", "flow.if"} {
		if blockTypes[typ] == 0 {
			t.Errorf("template missing native block type %s", typ)
		}
	}

	if got := filterTemplatesByQuery(ListProjectTemplates(), "循迹"); len(got) == 0 {
		t.Error("search 循迹 did not find the STC32G remote-car template")
	}

	gp := GenerateProject(p)
	if gp == nil || len(gp.Files) == 0 {
		t.Fatal("GenerateProject returned no files")
	}
	var mainC, blocksC, bspC string
	for _, f := range gp.Files {
		switch f.Path {
		case "Core/Src/main.c", "main.c":
			mainC = f.Content
		case "Core/Src/blocks.c", "blocks.c":
			blocksC = f.Content
		case "Core/Src/bsp_hal.c", "Core/Src/bsp_8051.c", "bsp_hal.c", "bsp_8051.c":
			bspC = f.Content
		}
		if strings.Contains(f.Content, "#include \"bsp_hal.h\"") && strings.HasSuffix(strings.ToLower(f.Path), ".c") {
			// remember any generated C file that already includes the HAL header
		}
	}
	if mainC == "" {
		// Print generated paths to ease diagnosing C51 layouts.
		for _, f := range gp.Files {
			t.Logf("generated file: %s", f.Path)
		}
		t.Fatal("generated project missing main.c")
	}
	if blocksC == "" {
		t.Fatal("generated project missing blocks.c")
	}
	if bspC == "" {
		t.Fatal("generated project missing bsp_hal.c")
	}
	joined := mainC + "\n" + blocksC + "\n" + bspC
	for _, token := range []string{"P4.7", "P1.3", "P4.0", "UART1", "19200", "ADC"} {
		if !strings.Contains(joined, token) {
			t.Errorf("generated C missing expected token %q", token)
		}
	}
	if !strings.Contains(blocksC, "bsp_hal.h") && strings.Contains(blocksC, "uint32_t") {
		t.Error("blocks.c uses uint32_t without including bsp_hal.h")
	}

	if c51 := findKeilC51(); c51 != nil {
		res := CompileProject(p, "c51")
		if res == nil || !res.OK {
			msg := ""
			if res != nil {
				msg = res.Message + "\n" + res.Output
			}
			for _, f := range gp.Files {
				if strings.HasSuffix(f.Path, "blocks.h") || strings.HasSuffix(f.Path, "bsp_8051.c") {
					lines := strings.Split(f.Content, "\n")
					n := 45
					if len(lines) < n {
						n = len(lines)
					}
					t.Logf("---- %s ----\n%s", f.Path, strings.Join(lines[:n], "\n"))
				}
			}
			t.Errorf("Keil C51 compile failed: %s", msg)
		}
	} else {
		t.Log("Keil C51 not found; skipped compile check")
	}
}
