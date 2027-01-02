package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestRewriteOneDecimalFloatFormat(t *testing.T) {
	fmtOut, args, decls, converted, unresolved := rewriteOneDecimalFloatFormat(
		"Temp:%.1fC PH:%.1f",
		[]string{"temp_x10 / 10.0f", "ph_val"},
	)
	if !converted || unresolved {
		t.Fatalf("converted=%v unresolved=%v, want true/false", converted, unresolved)
	}
	if fmtOut != "Temp:%s%d.%dC PH:%s%d.%d" {
		t.Fatalf("format=%q", fmtOut)
	}
	if len(args) != 6 || len(decls) != 4 {
		t.Fatalf("args=%v decls=%v", args, decls)
	}
	if strings.Contains(fmtOut, "%.1f") {
		t.Fatalf("rewritten format still contains float conversion: %q", fmtOut)
	}
	if !strings.Contains(strings.Join(decls, "\n"), "tile_fmt_float_x10((float)(temp_x10 / 10.0f))") {
		t.Fatalf("temp_x10 declaration not generated: %v", decls)
	}

	// Other precision / float conversions must stay untouched and be reported.
	_, _, _, _, unresolved = rewriteOneDecimalFloatFormat("V=%.2f", []string{"v"})
	if !unresolved {
		t.Fatalf("expected %%.2f to be reported as unresolved float printf")
	}
	if !generatedFilesNeedPrintfFloat([]GeneratedFile{{Path: "Core/Src/main.c", Content: `snprintf(b, n, "%.2f", v);`}}) {
		t.Fatalf("expected %%.2f source to need -u _printf_float")
	}
	if generatedFilesNeedPrintfFloat([]GeneratedFile{{Path: "Core/Src/main.c", Content: `snprintf(b, n, "%s%d.%d", s, a, f);`}}) {
		t.Fatalf("integer %%s%%d.%%d format should not need -u _printf_float")
	}
}

func TestCH32V303M61FeedbackExportFixes(t *testing.T) {
	p := NewProject("ch32v303_m61_feedback", "CH32V303CBT6")
	p.Settings.TargetPlatform = "mounriver"
	r := p.Main()

	vd := p.AddBlock(r, "var.define", 0, 0)
	vd.Params["name"] = "temp_x10"
	vd.Params["type"] = "float"
	vd.Params["init"] = "253.0f"
	vp := p.AddBlock(r, "var.define", 0, 60)
	vp.Params["name"] = "ph_val"
	vp.Params["type"] = "float"
	vp.Params["init"] = "72.0f"

	ui := p.AddBlock(r, "uart.init", 0, 120)
	ui.Params["instance"] = "USART2"
	ui.Params["tx"] = "PA2"
	ui.Params["rx"] = "PA3"
	ui.Params["baud"] = "115200"

	oi := p.AddBlock(r, "oled.init", 0, 180)
	oi.Params["interface"] = "I2C"
	oi.Params["bus"] = "I2C1"
	oi.Params["address"] = "0x3C"

	os1 := p.AddBlock(r, "oled.show", 0, 240)
	os1.Params["text"] = "Temp:%.1fC"
	os1.Params["args"] = "temp_x10 / 10.0f"
	os1.Params["line"] = "1"
	os2 := p.AddBlock(r, "oled.show", 0, 300)
	os2.Params["text"] = "PH:%.1f"
	os2.Params["args"] = "ph_val"
	os2.Params["line"] = "2"

	us := p.AddBlock(r, "uart.send", 0, 360)
	us.Params["instance"] = "USART2"
	us.Params["data"] = "TURB=%.1f,PH=%.1f\r\n"
	us.Params["args"] = "temp_x10 / 10.0f, ph_val"

	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	mainC := files["Core/Src/main.c"]
	if mainC == "" {
		t.Fatalf("missing main.c")
	}
	for _, want := range []string{
		"Temp:%s%d.%dC",
		"PH:%s%d.%d",
		"TURB=%s%d.%d,PH=%s%d.%d",
		"bsp_fmt_float_x10((float)(temp_x10 / 10.0f))",
		"bsp_fmt_float_x10((float)(ph_val))",
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("main.c missing integerized one-decimal formatting %q", want)
		}
	}
	if strings.Contains(mainC, "Temp:%.1fC") || strings.Contains(mainC, "PH:%.1f") {
		t.Errorf("main.c still emits float printf conversion for OLED display")
	}
	if !strings.Contains(files["Core/Inc/blocks.h"], "bsp_fmt_float_x10") {
		t.Errorf("blocks.h missing bsp_fmt_float_x10 helper")
	}
	mk := files["Makefile"]
	if strings.Contains(mk, "-u _printf_float") {
		t.Errorf("Makefile still links -u _printf_float for integer-only display project:\n%s", mk)
	}
	cproj := files[".cproject"]
	for _, opt := range []string{
		"ilg.gnumcueclipse.managedbuild.cross.riscv.option.c.linker.useprintffloat",
		"ilg.gnumcueclipse.managedbuild.cross.riscv.option.cpp.linker.useprintffloat",
	} {
		if !regexp.MustCompile(`option id="` + regexp.QuoteMeta(opt) + `\.\d+"[^>]*value="false" valueType="boolean"`).MatchString(cproj) {
			t.Errorf(".cproject should disable float printf option %q", opt)
		}
	}

	linker := files["Core/Linker/generated_flash.ld"]
	for _, want := range []string{
		".init :",
		"KEEP(*(SORT_NONE(.init)))",
		".vector :",
		"ALIGN(64)",
		"KEEP(*(.vector))",
		"_eusrstack",
	} {
		if !strings.Contains(linker, want) {
			t.Errorf("linker script missing %q", want)
		}
	}
	startup := files["Core/Startup/gcc/startup_riscv.s"]
	for _, want := range []string{
		".section .vector",
		"_vector_base:",
		"la t0, _vector_base",
		"ori t0, t0, 3",
		"csrw mtvec, t0",
		"csrw mstatus, t0",
		"csrw 0x804, t0",
		".word USART1_IRQHandler",
		".word USART2_IRQHandler",
		".word USART3_IRQHandler",
		"Default_IRQHandler:",
		"la sp, _eusrstack",
	} {
		if !strings.Contains(startup, want) {
			t.Errorf("CH32V30x startup missing %q", want)
		}
	}
	vectorLines := vectorTableWordLines(startup)
	for name, wantIdx := range map[string]int{
		"USART1_IRQHandler": 53,
		"USART2_IRQHandler": 54,
		"USART3_IRQHandler": 55,
	} {
		gotIdx := -1
		for i, line := range vectorLines {
			if strings.TrimSpace(line) == ".word "+name {
				gotIdx = i
				break
			}
		}
		if gotIdx != wantIdx {
			t.Errorf("vector entry %s index=%d, want %d", name, gotIdx, wantIdx)
		}
	}
	if len(vectorLines) < 16+88 {
		t.Errorf("CH32V30x vector table has %d entries, want at least %d", len(vectorLines), 16+88)
	}

	bsp := files["Core/Src/bsp_arch.c"]
	for _, want := range []string{
		"#define CH32V_UART_RX_BUF_SIZE 1024u",
		"#define CH32V_PFIC_IENR ((volatile uint32_t *)0xE000E100UL)",
		"static const uint8_t irqns[3] = {37u, 38u, 39u};",
		"0x2000u | 0x0008u | 0x0004u | 0x0020u",
		"void USART1_IRQHandler(void)",
		"void USART2_IRQHandler(void)",
		"void USART3_IRQHandler(void)",
		"ch32v_uart_rx_push(slot, byte);",
		"g_ch32v_uart_rx_head[slot]",
		"g_ch32v_uart_rx_tail[slot]",
		"g_ch32v_uart_rx_buf[slot]",
		"sr & 0x08u",
	} {
		if !strings.Contains(bsp, want) {
			t.Errorf("CH32V bsp_arch.c missing UART IRQ ring-buffer code %q", want)
		}
	}
	if !strings.Contains(bsp, "RXNEIE") && !strings.Contains(bsp, "0x0020u") {
		t.Errorf("CH32V UART init missing RXNEIE")
	}

	// Re-exporting the same in-memory project must stay integerized (old block
	// parameters with %.1f must not restore the float printf code path).
	gp2 := GenerateProjectForTarget(p)
	files2 := targetFileMap(gp2)
	if strings.Contains(files2["Core/Src/main.c"], "Temp:%.1fC") || strings.Contains(files2["Makefile"], "-u _printf_float") {
		t.Errorf("re-export reverted to float printf code path")
	}

	if _, err := os.Stat(riscvTestCompilerPath()); err == nil {
		dir := t.TempDir()
		writeGeneratedProject(t, dir, gp)
		_, errs, _ := compileRiscvExportedProject(p, dir)
		if len(errs) > 0 {
			t.Fatalf("CH32V303 real RISC-V compile/link failed:\n%s", strings.Join(errs, "\n"))
		}
		verifyCH32V303VectorELF(t, dir)
	}
}

func vectorTableWordLines(startup string) []string {
	lines := strings.Split(startup, "\n")
	out := []string{}
	in := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "_vector_base:" {
			in = true
			continue
		}
		if !in {
			continue
		}
		if strings.HasPrefix(trim, ".section") || strings.HasPrefix(trim, ".text") {
			break
		}
		if strings.HasPrefix(trim, ".word") {
			out = append(out, trim)
		}
	}
	return out
}

func verifyCH32V303VectorELF(t *testing.T, dir string) {
	t.Helper()
	compiler := riscvTestCompilerPath()
	binDir := filepath.Dir(compiler)
	objdump := filepath.Join(binDir, "riscv-none-embed-objdump.exe")
	nm := filepath.Join(binDir, "riscv-none-embed-nm.exe")
	elf := filepath.Join(dir, "obj", "firmware.elf")
	if _, err := os.Stat(elf); err != nil {
		t.Fatalf("compiled ELF missing: %v", err)
	}
	out, err := exec.Command(objdump, "-h", elf).CombinedOutput()
	if err != nil {
		t.Fatalf("objdump -h failed: %v\n%s", err, out)
	}
	reVector := regexp.MustCompile(`(?m)^\s*\d+\s+\.vector\s+([0-9a-fA-F]+)\s+([0-9a-fA-F]+)\s+([0-9a-fA-F]+)`)
	m := reVector.FindStringSubmatch(string(out))
	if len(m) != 4 {
		t.Fatalf("objdump output missing .vector section:\n%s", out)
	}
	size, _ := strconv.ParseUint(m[1], 16, 64)
	vma, _ := strconv.ParseUint(m[2], 16, 64)
	if vma%64 != 0 {
		t.Errorf(".vector VMA=0x%x is not 64-byte aligned", vma)
	}
	if size < 16*4+88*4 {
		t.Errorf(".vector size=%d, want >= %d", size, 16*4+88*4)
	}
	nmOut, err := exec.Command(nm, elf).CombinedOutput()
	if err != nil {
		t.Fatalf("nm failed: %v\n%s", err, nmOut)
	}
	symbols := map[string]string{}
	for _, line := range strings.Split(string(nmOut), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 {
			symbols[fields[2]] = strings.ToLower(fields[0])
		}
	}
	for _, sym := range []string{"_vector_base", "USART1_IRQHandler", "USART2_IRQHandler", "USART3_IRQHandler"} {
		if symbols[sym] == "" {
			t.Errorf("ELF missing symbol %s", sym)
		}
	}
	if symbols["_vector_base"] != "" {
		base, _ := strconv.ParseUint(symbols["_vector_base"], 16, 64)
		if base != vma {
			t.Errorf("_vector_base=0x%x != .vector VMA 0x%x", base, vma)
		}
	}
}
