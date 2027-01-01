package main

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func decodePDFVectorContentStreams(pdf []byte) [][]byte {
	var out [][]byte
	const marker = "/Filter /FlateDecode"
	for pos := 0; ; {
		idx := bytes.Index(pdf[pos:], []byte(marker))
		if idx < 0 {
			break
		}
		abs := pos + idx
		dictStart := bytes.LastIndex(pdf[:abs], []byte("<<"))
		if dictStart < 0 {
			break
		}
		dict := pdf[dictStart:abs]
		s := bytes.Index(pdf[abs:], []byte("stream\n"))
		if s < 0 {
			break
		}
		start := abs + s + len("stream\n")
		e := bytes.Index(pdf[start:], []byte("\nendstream"))
		if e < 0 {
			break
		}
		if !bytes.Contains(dict, []byte("/Length1")) {
			if zr, err := zlib.NewReader(bytes.NewReader(pdf[start : start+e])); err == nil {
				body, _ := io.ReadAll(zr)
				_ = zr.Close()
				if bytes.Contains(body, []byte("BT\n")) && bytes.Contains(body, []byte("Tj")) {
					out = append(out, body)
				}
			}
		}
		pos = start + e + 1
	}
	return out
}

func extraFile(files []ExportExtraFile, path string) *ExportExtraFile {
	for i := range files {
		if files[i].Path == path {
			return &files[i]
		}
	}
	return nil
}

func TestPinClockReportExtractionAndFormats(t *testing.T) {
	p := NewProject("report_demo", "STM32F103C8T6")
	main := p.Main()
	clock := p.AddBlock(main, "cfg.clock", 0, 0)
	clock.Params["source"] = "HSE"
	clock.Params["sysclk"] = "72000000"
	i2c := p.AddBlock(main, "i2c.init", 0, 0)
	i2c.Params["instance"] = "I2C1"
	i2c.Params["speed"] = "400000"
	i2c.Params["scl"] = "PB6"
	i2c.Params["sda"] = "PB7"
	spi := p.AddBlock(main, "spi.init", 0, 0)
	spi.Params["instance"] = "SPI1"
	spi.Params["sck"] = "PA5"
	spi.Params["mosi"] = "PA7"
	spi.Params["miso"] = "PA6"
	spi.Params["cs"] = "PA4"
	gpio := p.AddBlock(main, "gpio.init", 0, 0)
	gpio.Params["pin"] = "PA5" // conflicts with SPI1 SCK
	gpio.Params["mode"] = "推挽输出"
	bad := p.AddBlock(main, "gpio.write", 0, 0)
	bad.Params["pin"] = "PZ9"
	bad.Params["level"] = "高电平"

	r := BuildPinClockReport(p)
	if r.ChipName != "STM32F103C8T6" || r.MaxClockMHz != 72 {
		t.Fatalf("unexpected chip/max clock: %+v", r)
	}
	if len(r.Clocks) != 1 || r.Clocks[0].Source != "HSE" || r.Clocks[0].SysCLKHz != 72000000 {
		t.Fatalf("clock extraction failed: %+v", r.Clocks)
	}
	pins := map[string]bool{}
	for _, a := range r.Pins {
		pins[pinNorm(a.Pin)] = true
	}
	for _, want := range []string{"PB6", "PB7", "PA5", "PA7", "PA6", "PA4", "PZ9"} {
		if !pins[want] {
			t.Fatalf("pin %s missing from report pins: %+v", want, r.Pins)
		}
	}
	if len(r.Conflicts) != 1 || pinNorm(r.Conflicts[0].Pin) != "PA5" {
		t.Fatalf("expected PA5 conflict, got %+v", r.Conflicts)
	}
	if len(r.InvalidPins) != 1 || pinNorm(r.InvalidPins[0].Pin) != "PZ9" {
		t.Fatalf("expected PZ9 invalid pin warning, got %+v", r.InvalidPins)
	}

	txt := FormatPinClockReportTXT(p)
	for _, want := range []string{
		"TileMCU 引脚 / 时钟配置报告",
		"一、时钟配置",
		"二、引脚配置",
		"三、引脚复用与冲突检查",
		"冲突 1: 引脚 PA5",
		"PZ9 不属于当前芯片 STM32F103C8T6",
		"未使用引脚",
		"PC13",
		"HSE",
		"72 MHz",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("TXT report missing %q:\n%s", want, txt)
		}
	}

	pdf, err := BuildPinClockReportPDF(p)
	if err != nil {
		t.Fatalf("BuildPinClockReportPDF failed: %v", err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatalf("PDF missing header: %q", pdf[:min(len(pdf), 16)])
	}
	if loadReportSystemFont() != nil {
		// Desktop/system-font path: real vector PDF with embedded TrueType font.
		if !bytes.Contains(pdf, []byte("/Subtype /CIDFontType2")) || !bytes.Contains(pdf, []byte("/FontFile2")) {
			t.Fatalf("vector PDF missing embedded TrueType font objects")
		}
		if !bytes.Contains(pdf, []byte("/ToUnicode")) || !bytes.Contains(pdf, []byte("beginbfchar")) {
			t.Fatalf("vector PDF missing ToUnicode text mapping")
		}
		if bytes.Contains(pdf, []byte("/DCTDecode")) {
			t.Fatalf("vector PDF should not contain bitmap page images")
		}
		if !bytes.Contains(pdf, []byte("/ImLogo")) || !bytes.Contains(pdf, []byte("/Subtype /Image")) {
			t.Fatalf("vector PDF missing embedded TileMCU logo XObject")
		}
		streams := decodePDFVectorContentStreams(pdf)
		if len(streams) < 1 || !bytes.Contains(streams[0], []byte(" re ")) || !bytes.Contains(streams[0], []byte("Tj")) {
			t.Fatalf("vector PDF page content missing table/text drawing ops")
		}
	} else if !bytes.Contains(pdf, []byte("/Subtype /Image")) || !bytes.Contains(pdf, []byte("/DCTDecode")) {
		t.Fatalf("fallback PDF missing embedded image page objects")
	}
	if !bytes.HasSuffix(bytes.TrimSpace(pdf), []byte("%%EOF")) {
		t.Fatalf("PDF missing EOF marker")
	}
	if len(pdf) < 8000 {
		t.Fatalf("PDF unexpectedly small: %d bytes", len(pdf))
	}
}

func TestPinClockReportPDFStructure(t *testing.T) {
	p := NewProject("pdf_structure", "STM32F103C8T6")
	main := p.Main()
	for i := 0; i < 60; i++ {
		b := p.AddBlock(main, "gpio.init", 0, 0)
		b.Params["pin"] = fmt.Sprintf("P%s%d", []string{"A", "B", "C"}[i%3], i%12)
		b.Params["mode"] = "推挽输出"
		// Add an invalid pin too so warnings and multiple pages are exercised.
	}
	pdf, err := BuildPinClockReportPDF(p)
	if err != nil {
		t.Fatalf("BuildPinClockReportPDF failed: %v", err)
	}
	startIdx := bytes.LastIndex(pdf, []byte("startxref\n"))
	if startIdx < 0 {
		t.Fatalf("missing startxref")
	}
	rest := string(pdf[startIdx+len("startxref\n"):])
	nl := strings.IndexByte(rest, '\n')
	xrefPos, err := strconv.Atoi(strings.TrimSpace(rest[:nl]))
	if err != nil || xrefPos <= 0 || xrefPos >= len(pdf) {
		t.Fatalf("bad startxref %q: %v", rest[:nl], err)
	}
	if !bytes.HasPrefix(pdf[xrefPos:], []byte("xref\n0 ")) {
		t.Fatalf("startxref does not point to xref table: %q", pdf[xrefPos:xrefPos+24])
	}
	headerEnd := bytes.IndexByte(pdf[xrefPos:], '\n')
	lineEnd := bytes.IndexByte(pdf[xrefPos+headerEnd+1:], '\n')
	countLine := string(pdf[xrefPos+headerEnd+1 : xrefPos+headerEnd+1+lineEnd])
	var objCount int
	if _, err := fmt.Sscanf(countLine, "0 %d", &objCount); err != nil {
		t.Fatalf("bad xref subsection header %q: %v", countLine, err)
	}
	// Validate every in-use xref offset actually points at its object header.
	entryStart := xrefPos + headerEnd + 1 + lineEnd + 1
	for i := 1; i < objCount; i++ {
		off := entryStart + i*20
		if off+20 > len(pdf) {
			t.Fatalf("xref truncated at object %d", i)
		}
		entry := string(pdf[off : off+20])
		objOff, err := strconv.Atoi(strings.TrimSpace(entry[:10]))
		if err != nil || objOff <= 0 || objOff >= len(pdf) {
			t.Fatalf("bad xref offset for object %d: %q", i, entry)
		}
		want := fmt.Sprintf("%d 0 obj\n", i)
		if !bytes.HasPrefix(pdf[objOff:], []byte(want)) {
			t.Fatalf("object %d offset points to %q, want %q", i, pdf[objOff:min(len(pdf), objOff+20)], want)
		}
	}
	pageRe := regexp.MustCompile(`/Count (\d+)`)
	m := pageRe.FindSubmatch(pdf)
	if m == nil {
		t.Fatalf("missing /Pages /Count")
	}
	pageCount, _ := strconv.Atoi(string(m[1]))
	if pageCount < 2 {
		t.Fatalf("expected multi-page PDF for 60 pins, got %d page(s)", pageCount)
	}
	if loadReportSystemFont() != nil {
		// Vector PDF: every page content stream must decode and draw text.
		if bytes.Contains(pdf, []byte("/DCTDecode")) {
			t.Fatalf("vector PDF unexpectedly contains JPEG page images")
		}
		streams := decodePDFVectorContentStreams(pdf)
		if len(streams) != pageCount {
			t.Fatalf("PDF has %d vector page streams but /Count says %d", len(streams), pageCount)
		}
		for i, body := range streams {
			if !bytes.Contains(body, []byte("Tj")) {
				t.Fatalf("vector page %d has no text drawing", i+1)
			}
		}
		return
	}
	// Fallback raster PDF: every page image must decode as a 1240x1754 JPEG.
	streamMarker := []byte("stream\n")
	imgMarker := []byte("/Filter /DCTDecode")
	imgCount := 0
	for pos := 0; ; {
		idx := bytes.Index(pdf[pos:], imgMarker)
		if idx < 0 {
			break
		}
		abs := pos + idx
		s := bytes.Index(pdf[abs:], streamMarker)
		if s < 0 {
			t.Fatalf("image object missing stream")
		}
		start := abs + s + len(streamMarker)
		e := bytes.Index(pdf[start:], []byte("\nendstream"))
		if e < 0 {
			t.Fatalf("image stream missing endstream")
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(pdf[start : start+e]))
		if err != nil {
			t.Fatalf("page image %d is not a valid JPEG: %v", imgCount, err)
		}
		if cfg.Width != reportPageW || cfg.Height != reportPageH {
			t.Fatalf("page image size %dx%d, want %dx%d", cfg.Width, cfg.Height, reportPageW, reportPageH)
		}
		imgCount++
		pos = start + e
	}
	if imgCount != pageCount {
		t.Fatalf("PDF has %d image pages but /Count says %d", imgCount, pageCount)
	}
}

func TestDeviceTreeSnippetsForSTM32MP(t *testing.T) {
	p := NewProject("mpu_demo", "STM32MP131AAEX")
	main := p.Main()
	i2c := p.AddBlock(main, "i2c.init", 0, 0)
	i2c.Params["instance"] = "I2C1"
	i2c.Params["speed"] = "400000"
	i2c.Params["scl"] = "PB6"
	i2c.Params["sda"] = "PB7"
	oled := p.AddBlock(main, "oled.init", 0, 0)
	oled.Params["interface"] = "I2C"
	oled.Params["bus"] = "I2C1"
	oled.Params["address"] = "0x3C"
	oled.Params["driver"] = "SSD1306"
	oled.Params["width"] = "128"
	oled.Params["height"] = "64"
	uart := p.AddBlock(main, "uart.init", 0, 0)
	uart.Params["instance"] = "USART1"
	uart.Params["tx"] = "PA9"
	uart.Params["rx"] = "PA10"
	uart.Params["baud"] = "115200"

	if !IsSTM32MPProject(p) {
		t.Fatalf("STM32MP131AAEX should be detected as STM32MP project")
	}
	opts := ExportOptionsForProject(p)
	if !opts.DeviceTree {
		t.Fatalf("default options for STM32MP should enable DeviceTree")
	}
	files, warns := buildExportExtras(p, opts, "")
	if len(warns) > 0 {
		t.Fatalf("unexpected STM32MP extras warnings: %v", warns)
	}
	mainPath := "dts/tilemcu-mpu_demo.dtsi"
	pinctrlPath := "dts/tilemcu-mpu_demo-pinctrl.dtsi"
	mf := extraFile(files, mainPath)
	pf := extraFile(files, pinctrlPath)
	if mf == nil || pf == nil {
		t.Fatalf("missing dts files; got %v", extraPaths(files))
	}
	dts := string(mf.Data)
	for _, want := range []string{
		"#include <dt-bindings/pinctrl/stm32-pinfunc.h>",
		"#include \"tilemcu-mpu_demo-pinctrl.dtsi\"",
		"&i2c1 {",
		"clock-frequency = <400000>;",
		"pinctrl-0 = <&tilemcu_i2c1_pins>;",
		"oled@3c {",
		"compatible = \"solomon,ssd1306fb-i2c\";",
		"reg = <0x3c>;",
		"solomon,width = <128>;",
		"solomon,height = <64>;",
		"&usart1 {",
		"pinctrl-0 = <&tilemcu_usart1_pins>;",
	} {
		if !strings.Contains(dts, want) {
			t.Fatalf("main dtsi missing %q:\n%s", want, dts)
		}
	}
	pinctrl := string(pf.Data)
	for _, want := range []string{
		"&pinctrl {",
		"tilemcu_i2c1_pins: tilemcu-i2c1-pins {",
		"STM32_PINMUX('B', 6, AF4)",
		"STM32_PINMUX('B', 7, AF4)",
		"tilemcu_usart1_pins: tilemcu-usart1-pins {",
		"STM32_PINMUX('A', 9, AF7)",
		"STM32_PINMUX('A', 10, AF7)",
	} {
		if !strings.Contains(pinctrl, want) {
			t.Fatalf("pinctrl dtsi missing %q:\n%s", want, pinctrl)
		}
	}
	if extraFile(files, "dts/README.md") == nil {
		t.Fatalf("missing dts README")
	}

	// Non-MPU chips must not produce device-tree files.
	nonMPU := NewProject("mcu_demo", "STM32F103C8T6")
	dtFiles, dtWarn := buildDeviceTreeSnippets(nonMPU, "")
	if len(dtFiles) != 0 || len(dtWarn) == 0 {
		t.Fatalf("non-MPU should skip dts with a warning, files=%v warns=%v", extraPaths(dtFiles), dtWarn)
	}
}

func extraPaths(files []ExportExtraFile) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func TestAdaptMainForRTThread(t *testing.T) {
	src := `#include "bsp_hal.h"
#include "blocks.h"

int helper_keep(void)
{
    return 1;
}

int main(void)
{
    HAL_Init();
    SystemClock_Config();
    bsp_platform_init();
    while (1) {
        bsp_gpio_toggle("PA5");
    }
    return 0;
}
`
	got, ok := adaptMainForRTThread(src)
	if !ok {
		t.Fatalf("adaptMainForRTThread failed to find main")
	}
	for _, want := range []string{
		"#include <rtthread.h>",
		"int helper_keep(void)",
		"static void tilemcu_thread_entry(void *parameter)",
		"/* RT-Thread BSP 负责板级初始化，已跳过: HAL_Init(); */",
		"/* RT-Thread BSP 负责板级初始化，已跳过: SystemClock_Config(); */",
		"return;",
		"static int tilemcu_app_init(void)",
		"rt_thread_create(\"tilemcu\", tilemcu_thread_entry, RT_NULL",
		"INIT_APP_EXPORT(tilemcu_app_init);",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("adapted main missing %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"int main(void)", "return 0;"} {
		if strings.Contains(got, bad) {
			t.Fatalf("adapted main still contains %q:\n%s", bad, got)
		}
	}
}

func TestWASMExportFilesAndNativeCompile(t *testing.T) {
	p := NewProject("wasm_sim_demo", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "gpio.init", 0, 0)
	initB.Params["pin"] = "PA5"
	initB.Params["mode"] = "推挽输出"
	writeB := p.AddBlock(main, "gpio.write", 0, 0)
	writeB.Params["pin"] = "PA5"
	writeB.Params["level"] = "高电平"
	p.AddEdge(main, initB.ID, "out", writeB.ID, "in")

	files, warns := buildWASMExportFiles(p, "")
	if len(warns) > 0 {
		t.Fatalf("unexpected WASM warnings: %v", warns)
	}
	for _, path := range []string{
		"wasm/Makefile", "wasm/build_emscripten.bat", "wasm/serve.bat", "wasm/serve.py", "wasm/index.html", "wasm/README.md",
		"wasm/Core/Inc/tile_hal.h", "wasm/Core/Src/main.c", "wasm/Core/Src/tile_platform.c",
	} {
		if extraFile(files, path) == nil {
			t.Fatalf("missing WASM file %s; got %v", path, extraPaths(files))
		}
	}
	platform := string(extraFile(files, "wasm/Core/Src/tile_platform.c").Data)
	if !strings.Contains(platform, "emscripten.h") || !strings.Contains(platform, "emscripten_sleep(") {
		t.Fatalf("WASM platform source not patched for Asyncify sleep:\n%s", platform)
	}
	makefile := string(extraFile(files, "wasm/Makefile").Data)
	if !strings.Contains(makefile, "emcc") || !strings.Contains(makefile, "-sASYNCIFY") {
		t.Fatalf("WASM Makefile missing Emscripten flags:\n%s", makefile)
	}
	html := string(extraFile(files, "wasm/index.html").Data)
	if !strings.Contains(html, "TileMCUModule") || !strings.Contains(html, "tilemcu_sim.js") {
		t.Fatalf("WASM index.html missing loader glue")
	}
	buildBat := string(extraFile(files, "wasm/build_emscripten.bat").Data)
	if !strings.Contains(buildBat, "emcc") || !strings.Contains(buildBat, "-sASYNCIFY") {
		t.Fatalf("build_emscripten.bat missing Emscripten flags:\n%s", buildBat)
	}
	if !strings.Contains(buildBat, "emsdk.bat install latest") || !strings.Contains(buildBat, "git clone") {
		t.Fatalf("build_emscripten.bat missing automatic emsdk bootstrap:\n%s", buildBat)
	}
	serveBat := string(extraFile(files, "wasm/serve.bat").Data)
	if !strings.Contains(serveBat, "serve.py") {
		t.Fatalf("serve.bat missing auto-port launcher:\n%s", serveBat)
	}
	servePy := string(extraFile(files, "wasm/serve.py").Data)
	for _, want := range []string{"DEFAULT_PORT = 8080", "for port in range(start_port, 65536)", `("127.0.0.1", port)`} {
		if !strings.Contains(servePy, want) {
			t.Fatalf("serve.py missing %q:\n%s", want, servePy)
		}
	}
	if strings.Contains(makefile, "http.server 8080") || !strings.Contains(makefile, "python3 serve.py") {
		t.Fatalf("WASM Makefile serve target should use auto-port serve.py:\n%s", makefile)
	}

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available; skipped native compile check")
	}
	dir := t.TempDir()
	for _, f := range files {
		rel := strings.TrimPrefix(f.Path, "wasm/")
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var srcs []string
	entries, err := os.ReadDir(filepath.Join(dir, "Core", "Src"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".c") {
			srcs = append(srcs, filepath.Join(dir, "Core", "Src", e.Name()))
		}
	}
	outBin := filepath.Join(dir, "sim_native")
	args := append([]string{"-std=c11", "-O0", "-I" + filepath.Join(dir, "Core", "Inc"), "-I" + filepath.Join(dir, "drivers")}, srcs...)
	args = append(args, "-o", outBin)
	cmd := exec.Command(gcc, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("WASM simulation sources failed to compile natively: %v\n%s", err, out)
	}
	run := exec.Command(outBin)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("native simulation failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "[gpio] write PA5 = 1") {
		t.Fatalf("native simulation output missing GPIO write log:\n%s", out)
	}
}

func TestWASMVisualSimulationExport(t *testing.T) {
	p := NewProject("wasm_visual_demo", "STM32F103C8T6")
	p.Variables = []VarDef{{Name: "temperature", Type: "float", Init: "25"}}
	main := p.Main()
	initB := p.AddBlock(main, "gpio.init", 0, 0)
	initB.Params["pin"] = "PA5"
	oledB := p.AddBlock(main, "oled.init", 0, 0)
	oledB.Params["interface"] = "I2C"
	oledB.Params["bus"] = "I2C1"
	oledB.Params["width"] = "96"
	oledB.Params["height"] = "40"
	oledB.Params["driver"] = "SSD1306"

	files, warns := buildWASMExportFiles(p, "")
	if len(warns) > 0 {
		t.Fatalf("unexpected WASM warnings: %v", warns)
	}
	html := string(extraFile(files, "wasm/index.html").Data)
	for _, want := range []string{"虚拟开发板", "虚拟 OLED", "串口终端", "变量监视", "tile_sim_set_paused", "tile_sim_var_count", "tilemcu_sim.js", `"width":96`, `"height":40`, "temperature"} {
		if !strings.Contains(html, want) {
			t.Fatalf("WASM visual dashboard missing %q", want)
		}
	}
	if strings.Contains(html, "__TILEMCU_SIM_CONFIG__") {
		t.Fatalf("WASM index config placeholder was not replaced")
	}
	mainSrc := string(extraFile(files, "wasm/Core/Src/main.c").Data)
	if strings.Contains(mainSrc, "while (1) {") && !strings.Contains(mainSrc, "tile_sim_cooperate(1);") {
		t.Fatalf("WASM main.c loop missing cooperative simulation hook:\n%s", mainSrc)
	}
	if patched := patchWASMMainSource("int main(void) { while (1) { work(); } }"); !strings.Contains(patched, "tile_sim_cooperate(1);") {
		t.Fatalf("patchWASMMainSource did not instrument infinite loop: %s", patched)
	}
	platform := string(extraFile(files, "wasm/Core/Src/tile_platform.c").Data)
	for _, want := range []string{"tile_sim_set_paused", "tile_sim_step", "tile_sim_get_time", "[uart-tx]", "EMSCRIPTEN_KEEPALIVE"} {
		if !strings.Contains(platform, want) {
			t.Fatalf("WASM platform source missing %q", want)
		}
	}
	hal := string(extraFile(files, "wasm/Core/Inc/tile_hal.h").Data)
	if !strings.Contains(hal, "int tile_sim_cooperate(int from_loop);") {
		t.Fatalf("WASM tile_hal.h missing cooperative hook declaration")
	}
	varsSrc := string(extraFile(files, "wasm/Core/Src/tile_sim_vars.c").Data)
	for _, want := range []string{"tile_sim_var_count", "tile_sim_var_get", "tile_sim_var_set", "temperature"} {
		if !strings.Contains(varsSrc, want) {
			t.Fatalf("WASM variable bridge missing %q:\n%s", want, varsSrc)
		}
	}
	makefile := string(extraFile(files, "wasm/Makefile").Data)
	if !strings.Contains(makefile, "UTF8ToString") {
		t.Fatalf("WASM Makefile missing UTF8ToString runtime method")
	}
}

func TestExportOptionsFolderArchiveAndCleanup(t *testing.T) {
	p := NewDemoProject()
	p.Name = "extras_demo"
	p.Settings.TargetPlatform = "makefile"
	opts := ExportOptions{PinClockTXT: true, PinClockPDF: true, WasmSim: true, RTThread: true}
	dest := t.TempDir()
	res, err := ExportProjectWithOptions(p, dest, opts)
	if err != nil {
		t.Fatalf("ExportProjectWithOptions failed: %v", err)
	}
	mustExist := []string{
		"reports/pin-clock-report.txt",
		"reports/pin-clock-report.pdf",
		"wasm/Makefile",
		"wasm/index.html",
		"wasm/Core/Src/tile_platform.c",
		"rt-thread/README.md",
		"rt-thread/applications/tilemcu_app.c",
		"rt-thread/tilemcu/SConscript",
		"rt-thread/tilemcu/Core/Src/blocks.c",
	}
	for _, rel := range mustExist {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("missing exported file %s: %v (result files: %v)", rel, err, res.Files)
		}
	}
	pdf, err := os.ReadFile(filepath.Join(dest, "reports", "pin-clock-report.pdf"))
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatalf("exported PDF invalid: %v", err)
	}
	rtApp, _ := os.ReadFile(filepath.Join(dest, "rt-thread", "applications", "tilemcu_app.c"))
	if !strings.Contains(string(rtApp), "INIT_APP_EXPORT(tilemcu_app_init);") || strings.Contains(string(rtApp), "int main(void)") {
		t.Fatalf("exported RT-Thread app was not adapted:\n%s", rtApp)
	}
	// RT-Thread package must not copy vendor CMSIS/HAL trees into the BSP.
	for _, f := range res.Files {
		if strings.Contains(f, "rt-thread/tilemcu/drivers/CMSIS") || strings.Contains(f, "rt-thread/tilemcu/drivers/STM32") {
			t.Fatalf("RT-Thread export should not include vendor SDK tree: %s", f)
		}
	}

	archive, err := BuildExportArchiveWithOptions(p, opts)
	if err != nil {
		t.Fatalf("BuildExportArchiveWithOptions failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(archive.Data), int64(len(archive.Data)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	zipFiles := map[string]bool{}
	for _, f := range zr.File {
		zipFiles[f.Name] = true
	}
	for _, rel := range mustExist {
		if !zipFiles[rel] {
			t.Fatalf("archive missing %s", rel)
		}
	}

	// Re-export without extras into the same folder: manifest cleanup must remove them.
	if _, err := ExportProjectWithOptions(p, dest, ExportOptions{}); err != nil {
		t.Fatalf("cleanup export failed: %v", err)
	}
	for _, rel := range []string{"reports/pin-clock-report.txt", "reports/pin-clock-report.pdf", "wasm/Makefile", "rt-thread/README.md"} {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("stale extra file %s was not removed after re-export without extras", rel)
		}
	}
	// Manifest must still be valid JSON after storing extras.
	rawManifest, err := os.ReadFile(filepath.Join(dest, exportManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var m exportManifest
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
}

func TestExportDialogIconsExist(t *testing.T) {
	for _, name := range []string{"file-text-line", "file-download-line", "git-branch-line", "global-line", "cpu-line"} {
		if !hasRemixIcon(name) {
			t.Fatalf("export dialog icon %q is missing", name)
		}
	}
}
