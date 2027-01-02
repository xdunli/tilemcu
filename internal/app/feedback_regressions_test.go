package app

import (
	"os"
	"strings"
	"testing"
)

func TestFeedbackCH32V303TimerDS18B20AndKeyBackground(t *testing.T) {
	p := NewProject("ch32v303_feedback", "CH32V303CBT6")
	p.Settings.TargetPlatform = "mounriver"
	r := p.Main()
	k := p.AddBlock(r, "key.init", 0, 0)
	k.Params["index"] = "0"
	k.Params["pin"] = "PA0"
	ds := p.AddBlock(r, "component.init", 0, 80)
	ds.Params["component"] = "ds18b20"
	ds.Params["instance"] = "ds1"
	ds.Params["model"] = "DS18B20"
	ds.Params["pin"] = "PA1"
	ds.Params["bus"] = "GPIO"
	rd := p.AddBlock(r, "component.read", 0, 160)
	rd.Params["component"] = "ds18b20"
	rd.Params["instance"] = "ds1"
	rd.Params["channel"] = "temperature_x10"
	rd.Params["variable"] = "temp_x10"

	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	bsp := files["Core/Src/bsp_arch.c"]
	if bsp == "" {
		t.Fatalf("missing bsp_arch.c; files=%v", mapKeys(files))
	}
	for _, want := range []string{
		"static void ch32v_systick_poll(void)",
		"CH32V_SYSTICK_CTRL = 5u;",
		"void bsp_arch_timer_init(void)",
		"static uint32_t ch32v_millis(void)",
		"unsigned bsp_millis(void)\n{\n    ch32v_systick_poll();\n    return (unsigned)g_ch32v_tick_ms;\n}",
		"bsp_background_tick();",
	} {
		if !strings.Contains(bsp, want) {
			t.Errorf("CH32V bsp_arch.c missing %q", want)
		}
	}
	foundBackground := false
	for _, c := range files {
		if strings.Contains(c, "bsp_background_register(bsp_key_scan);") || strings.Contains(c, "tile_background_register(tile_key_scan);") {
			foundBackground = true
			break
		}
	}
	if !foundBackground {
		t.Errorf("CH32V export missing key background hook registration")
	}
	if strings.Contains(bsp, "__WEAK void bsp_arch_timer_init(void) { }") {
		t.Errorf("CH32V export still contains empty bsp_arch_timer_init()")
	}
	if strings.Contains(bsp, "bsp_delay_ms(750)") {
		lines := strings.Split(bsp, "\n")
		for i, ln := range lines {
			if strings.Contains(ln, "bsp_delay_ms(750)") {
				start := i - 12
				if start < 0 {
					start = 0
				}
				end := i + 4
				if end > len(lines) {
					end = len(lines)
				}
				t.Errorf("CH32V export still blocks 750ms:\n%s", strings.Join(lines[start:end], "\n"))
			}
		}
	}
	if !strings.Contains(bsp, "g_ds18b20_cache") {
		t.Errorf("CH32V export missing cached DS18B20 conversion")
	}
	if _, err := os.Stat(riscvTestCompilerPath()); err == nil {
		dir := t.TempDir()
		writeGeneratedProject(t, dir, gp)
		_, errs, _ := compileRiscvExportedProject(p, dir)
		if len(errs) > 0 {
			t.Fatalf("CH32V303 MounRiver export failed real RISC-V compile/link:\n%s", strings.Join(errs, "\n"))
		}
	}
}

func TestFeedbackUARTFormatBufferAutoSizeAndGuard(t *testing.T) {
	format := "TURB=%d,DSMAX=%d,T1=%.1f,T2=%.1f,T3=%.1f,T4=%.1f,T5=%.1f,pH=%.1f,DO=%.1f,EC=%d,NTU=%d,LVL=%d,A=%d,B=%d,C=%d,D=%d,E=%d,F=%d,G=%d,H=%d,I=%d,J=%d,K=%d,L=%d\r\n"
	args := make([]string, 0, 24)
	for i := 0; i < 24; i++ {
		args = append(args, "v")
	}
	got := uartFormatBufferSize(format, args)
	if got < 193 {
		t.Fatalf("uart format buffer=%d, want >= 193", got)
	}

	p := NewProject("uart_fmt_feedback", "CH32V303CBT6")
	p.Settings.TargetPlatform = "mounriver"
	r := p.Main()
	u := p.AddBlock(r, "uart.init", 0, 0)
	u.Params["instance"] = "USART1"
	send := p.AddBlock(r, "uart.send", 0, 80)
	send.Params["instance"] = "USART1"
	send.Params["data"] = format
	send.Params["args"] = strings.Join(args, ",")
	files := targetFileMap(GenerateProjectForTarget(p))
	main := files["Core/Src/main.c"]
	if main == "" {
		t.Fatalf("missing main.c")
	}
	if strings.Contains(main, "char fmt_buf[192]") {
		t.Fatalf("uart.send still uses fixed 192-byte buffer")
	}
	if !strings.Contains(main, "int fmt_len = snprintf(fmt_buf, sizeof(fmt_buf),") {
		t.Errorf("uart.send missing snprintf length check")
	}
	if !strings.Contains(main, "[UART_FMT_OVERFLOW]") {
		t.Errorf("uart.send missing overflow fallback")
	}
}

func TestFeedbackReportGPIOConflictAndCH32VClock(t *testing.T) {
	p := NewProject("report_feedback", "CH32V303CBT6")
	p.Settings.TargetPlatform = "mounriver"
	r := p.Main()
	a := p.AddBlock(r, "gpio.init", 0, 0)
	a.Params["pin"] = "PA1"
	a.Params["mode"] = "推挽输出"
	b := p.AddBlock(r, "gpio.write", 0, 80)
	b.Params["pin"] = "PA1"
	b.Params["level"] = "1"
	c := p.AddBlock(r, "gpio.read", 0, 160)
	c.Params["pin"] = "PA1"
	c.Params["variable"] = "pin_val"

	rep := BuildPinClockReport(p)
	if len(rep.Conflicts) != 0 {
		t.Fatalf("gpio.init+gpio.write+gpio.read on same pin reported %d conflicts: %+v", len(rep.Conflicts), rep.Conflicts)
	}
	if rep.DefaultClockMHz != 8 {
		t.Fatalf("CH32V default clock=%d, want 8", rep.DefaultClockMHz)
	}
	txt := FormatPinClockReportTXT(p)
	if strings.Contains(txt, "沿用芯片默认/最高") {
		t.Fatalf("clock report still claims nominal max as actual clock:\n%s", txt)
	}
	if !strings.Contains(txt, "实际默认主频 8 MHz") {
		t.Fatalf("clock report missing real 8 MHz default:\n%s", txt)
	}
}
