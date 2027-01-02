package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMounRiverProjectCH32V307(t *testing.T) {
	p := NewProject("mrs_demo", "CH32V307VCT6")
	p.Settings.TargetPlatform = "mounriver"
	p.Settings.OptLevel = "-O2"
	p.Settings.CStandard = "c11"
	p.Settings.Defines = []string{"FOO", "BAR=2"}
	p.Settings.IncludePaths = []string{"custom/inc"}
	main := p.Main()
	p.AddBlock(main, "gpio.init", 0, 0)

	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	for _, want := range []string{
		".project", ".cproject", ".template", ".launch", "mrs_demo.wvproj",
		"Core/Src/main.c", "Core/Startup/gcc/startup_riscv.s", "Core/Linker/generated_flash.ld",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("mounriver export missing %s; files=%v", want, mapKeys(files))
		}
	}
	if files["mrs_demo.wvproj"] != "" {
		t.Fatalf("MRS2/3 .wvproj must be an empty marker file, got %q", files["mrs_demo.wvproj"])
	}
	for _, unwanted := range []string{
		"Makefile", "CMakeLists.txt", "cmake/arm-none-eabi-gcc.cmake",
		"MDK-ARM/mrs_demo.uvprojx", "EWARM/mrs_demo.ewp",
		".settings/org.eclipse.core.resources.prefs",
	} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("mounriver-only export should not contain %s; files=%v", unwanted, mapKeys(files))
		}
	}
	for _, path := range []string{"MDK-ARM/mrs_demo.uvprojx", "EWARM/mrs_demo.ewp"} {
		for f := range files {
			if strings.HasPrefix(f, path) {
				t.Fatalf("mounriver export leaked %s", f)
			}
		}
	}
	for _, path := range []string{"Makefile", "CMakeLists.txt"} {
		if _, ok := files[path]; ok {
			t.Fatalf("mounriver export leaked %s", path)
		}
	}
	if strings.Contains(files["README.md"], "arm-none-eabi-gcc") && !strings.Contains(files["README.md"], "MounRiver Studio") {
		t.Fatalf("README should describe MounRiver Studio, got:\n%s", files["README.md"])
	}

	projectXML := files[".project"]
	cprojXML := files[".cproject"]
	launchXML := files[".launch"]
	assertWellFormedXML(t, ".project", projectXML)
	assertWellFormedXML(t, ".cproject", cprojXML)
	assertWellFormedXML(t, ".launch", launchXML)
	for _, want := range []string{
		"<name>mrs_demo</name>",
		"org.eclipse.cdt.core.cnature",
		"org.eclipse.cdt.managedbuilder.core.managedBuildNature",
		"org.eclipse.cdt.managedbuilder.core.ScannerConfigNature",
		"*.wvproj",
	} {
		if !strings.Contains(projectXML, want) {
			t.Fatalf(".project missing %q:\n%s", want, projectXML)
		}
	}
	for _, want := range []string{
		"<!-- TileMCU generated MounRiver Studio project -->",
		"ilg.gnumcueclipse.managedbuild.cross.riscv.config.elf.release.1008047074",
		"GNU MCU RISC-V GCC",
		"riscv-none-embed-",
		"GNU RISC-V Cross C Compiler",
		"target.arch.rv32i",
		"abi.integer.ilp32",
		"target.isa.xw",
		"value=\"true\" valueType=\"boolean\"",
		"FOO", "BAR=2",
		"Core/Inc", "custom/inc", "drivers", "extra",
		"Core/Linker/generated_flash.ld",
		"c.compiler.std.c11",
		"optimization.level.more",
	} {
		if !strings.Contains(cprojXML, want) {
			t.Fatalf(".cproject missing %q:\n%s", want, cprojXML)
		}
	}
	if !strings.Contains(cprojXML, "&quot;${workspace_loc:/${ProjName}/Core/Linker/generated_flash.ld}&quot;") {
		t.Fatalf(".cproject linker script should reference workspace path, got:\n%s", cprojXML)
	}
	optIDRe := regexp.MustCompile(`<option[^>]*\bid="([^"]+)"`)
	seenOpt := map[string]bool{}
	for _, m := range optIDRe.FindAllStringSubmatch(cprojXML, -1) {
		if seenOpt[m[1]] {
			t.Fatalf("duplicate option id in .cproject: %s", m[1])
		}
		seenOpt[m[1]] = true
	}
	if len(seenOpt) < 20 {
		t.Fatalf("expected full MRS option set, got only %d option elements", len(seenOpt))
	}

	template := files[".template"]
	for _, want := range []string{
		"Mcu Type=CH32V30x",
		"Target Path=obj/mrs_demo.hex",
		"Address=0x08000000",
		"Vendor=WCH",
		"Link=WCH-Link",
		"Toolchain=RISC-V",
		"Series=CH32V307",
		"RTOS=NoneOS",
		"MCU=CH32V307VCT6",
		"PeripheralVersion=1.4",
		"TempratureScope=CH32V307VCT6{-40℃~85℃}",
	} {
		if !strings.Contains(template, want) {
			t.Fatalf(".template missing %q:\n%s", want, template)
		}
	}
	for _, want := range []string{
		"com.mounriver.debug.gdbjtag.openocd.launchConfigurationType",
		"PROGRAM_NAME",
		"obj\\mrs_demo.elf",
		"PROJECT_ATTR",
		"value=\"mrs_demo\"",
		"MAPPED_RESOURCE_PATHS",
		"value=\"/mrs_demo\"",
		"${eclipse_home}template/wizard/WCH/RISC-V/CH32V307/NoneOS/CH32V307xx.svd",
	} {
		if !strings.Contains(launchXML, want) {
			t.Fatalf(".launch missing %q:\n%s", want, launchXML)
		}
	}
	linkerScript := files["Core/Linker/generated_flash.ld"]
	if !strings.Contains(linkerScript, "KEEP(*(SORT_NONE(.init)))") {
		t.Fatalf("RISC-V linker script should keep .init with valid syntax:\n%s", linkerScript)
	}
	if !strings.Contains(linkerScript, "FLASH (rx)  : ORIGIN = 0x00000000") {
		t.Fatalf("CH32V linker script must link at 0x00000000 (WCH-Link rejects HEX offsets >= 0x08000000):\n%s", linkerScript)
	}
	if strings.Contains(linkerScript, "ORIGIN = 0x08000000") {
		t.Fatalf("CH32V linker script must not use ARM flash alias 0x08000000:\n%s", linkerScript)
	}
}

func TestMounRiverProjectCH32V003RV32EC(t *testing.T) {
	p := NewProject("mrs_v003", "CH32V003F4P6")
	p.Settings.TargetPlatform = "mounriver"
	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	cproj := files[".cproject"]
	assertWellFormedXML(t, ".cproject", cproj)
	for _, want := range []string{
		"target.arch.rv32e",
		"abi.integer.ilp32e",
	} {
		if !strings.Contains(cproj, want) {
			t.Fatalf("CH32V003 .cproject missing %q:\n%s", want, cproj)
		}
	}
	for _, want := range []string{
		"target.isa.multiply",
		"target.isa.atomic",
		"target.isa.compressed",
	} {
		if !strings.Contains(cproj, want) {
			t.Fatalf("CH32V003 .cproject missing %q:\n%s", want, cproj)
		}
	}
	for _, pattern := range []string{
		`option id="[^"]*target\.isa\.multiply\.[0-9]+"[^>]*value="false"`,
		`option id="[^"]*target\.isa\.atomic\.[0-9]+"[^>]*value="false"`,
		`option id="[^"]*target\.isa\.compressed\.[0-9]+"[^>]*value="true"`,
		`option id="[^"]*target\.isa\.xw\.[0-9]+"[^>]*value="true"`,
	} {
		if !regexp.MustCompile(pattern).MatchString(cproj) {
			t.Fatalf("CH32V003 .cproject missing option matching %q:\n%s", pattern, cproj)
		}
	}
	tpl := files[".template"]
	for _, want := range []string{"Mcu Type=CH32V00x", "Series=CH32V003", "MCU=CH32V003F4P6"} {
		if !strings.Contains(tpl, want) {
			t.Fatalf("CH32V003 .template missing %q:\n%s", want, tpl)
		}
	}
	if files["mrs_v003.wvproj"] != "" {
		t.Fatalf(".wvproj should be empty")
	}
}

func TestMounRiverExcludesWasmAndRTThreadExtraSources(t *testing.T) {
	p := NewProject("water-quality-box", "CH32V307VCT6")
	p.Settings.TargetPlatform = "mounriver"
	dir := t.TempDir()
	if _, err := ExportProjectWithOptions(p, dir, ExportOptions{PinClockTXT: true, WasmSim: true, RTThread: true}); err != nil {
		t.Fatalf("export mounriver with extras: %v", err)
	}
	for _, rel := range []string{
		".cproject",
		"wasm/Core/Src/main.c",
		"rt-thread/applications/tilemcu_app.c",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected exported file %s: %v", rel, err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".cproject"))
	if err != nil {
		t.Fatalf("read .cproject: %v", err)
	}
	re := regexp.MustCompile(`<entry\s+excluding="([^"]+)"[^>]*kind="sourcePath"\s+name=""/>`)
	m := re.FindStringSubmatch(string(raw))
	if len(m) != 2 {
		t.Fatalf(".cproject missing sourceEntries exclusion entry:\n%s", string(raw))
	}
	excluded := strings.Split(m[1], "|")
	have := map[string]bool{}
	for _, e := range excluded {
		have[e] = true
	}
	for _, want := range []string{
		"obj", "wasm", "rt-thread", "MDK-ARM", "EWARM", "cmake",
		".settings", ".vscode", ".pio", ".git", "Setup", "reports",
	} {
		if !have[want] {
			t.Fatalf("MRS sourceEntries must exclude %q, got %q", want, m[1])
		}
	}
	for _, keep := range []string{"Core", "drivers", "extra"} {
		if have[keep] {
			t.Fatalf("MRS sourceEntries must keep %q in build, got %q", keep, m[1])
		}
	}
}

func TestMounRiverReexportClearsStaleObjBuildCache(t *testing.T) {
	p := NewProject("water-quality-box", "CH32V303CBT6")
	p.Settings.TargetPlatform = "mounriver"
	dir := t.TempDir()
	if _, err := ExportProjectWithOptions(p, dir, ExportOptions{WasmSim: true, RTThread: true}); err != nil {
		t.Fatalf("first export: %v", err)
	}
	stale := filepath.Join(dir, "obj", "rt-thread", "applications", "subdir.mk")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("stale rule"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ExportProjectWithOptions(p, dir, ExportOptions{WasmSim: true, RTThread: true}); err != nil {
		t.Fatalf("re-export: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "obj")); !os.IsNotExist(err) {
		t.Fatalf("re-export should remove stale MRS obj/ cache, stat err=%v", err)
	}
}

func TestArchLinkerFlashBaseDefaultAndCustom(t *testing.T) {
	p := NewProject("water-quality-box", "CH32V303CBT6")
	p.Settings.TargetPlatform = "mounriver"
	files := targetFileMap(GenerateProjectForTarget(p))
	linker := files["Core/Linker/generated_flash.ld"]
	if !strings.Contains(linker, "FLASH (rx)  : ORIGIN = 0x00000000,") {
		t.Fatalf("CH32V303CBT6 default flash origin wrong:\n%s", linker)
	}
	for _, want := range []string{"*(.sdata)", "*(.sdata.*)", "*(.sdata2.*)", "*(.sbss)", "*(.sbss*)", "__global_pointer$"} {
		if !strings.Contains(linker, want) {
			t.Fatalf("RISC-V linker script missing small-data section %q:\n%s", want, linker)
		}
	}
	p.Settings.FlashBase = "0x00004000"
	files = targetFileMap(GenerateProjectForTarget(p))
	linker = files["Core/Linker/generated_flash.ld"]
	if !strings.Contains(linker, "FLASH (rx)  : ORIGIN = 0x00004000") {
		t.Fatalf("custom FlashBase not applied:\n%s", linker)
	}
	if !strings.Contains(files["Core/Inc/device.h"], "TILEMcu_FLASH_BASE 0x00004000U") {
		t.Fatalf("custom FlashBase not reflected in device.h:\n%s", files["Core/Inc/device.h"])
	}
	p.Settings.FlashBase = "not-an-address"
	files = targetFileMap(GenerateProjectForTarget(p))
	if !strings.Contains(files["Core/Linker/generated_flash.ld"], "ORIGIN = 0x00000000") {
		t.Fatalf("invalid FlashBase should fall back to RISC-V default:\n%s", files["Core/Linker/generated_flash.ld"])
	}
}

func TestMounRiverProjectRejectsNonRISCVChip(t *testing.T) {
	p := NewProject("mrs_bad", "STM32F103C8T6")
	p.Settings.TargetPlatform = "mounriver"
	dir := t.TempDir()
	if _, err := ExportProject(p, dir); err == nil || !strings.Contains(err.Error(), "RISC-V") {
		t.Fatalf("expected non-RISC-V target rejection, got %v", err)
	}
	if _, err := BuildExportArchive(p); err == nil || !strings.Contains(err.Error(), "RISC-V") {
		t.Fatalf("expected archive non-RISC-V target rejection, got %v", err)
	}
	// Normalization aliases.
	for _, alias := range []string{"mounriver-studio", "MounRiver Studio", "MRS", "mrs2", "mrs3"} {
		if got := canonicalExportTarget(alias); got != "mounriver" {
			t.Fatalf("canonicalExportTarget(%q)=%q, want mounriver", alias, got)
		}
	}
	if got := ExportTargetLabel("mounriver"); !strings.Contains(got, "MounRiver Studio") {
		t.Fatalf("label=%q", got)
	}
}

func TestMounRiverExportSwitchPreservesOldTarget(t *testing.T) {
	p := NewProject("mrs_preserve", "CH32V307VCT6")
	dir := t.TempDir()
	p.Settings.TargetPlatform = "makefile"
	if _, err := ExportProject(p, dir); err != nil {
		t.Fatalf("export makefile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Makefile")); err != nil {
		t.Fatalf("makefile not written: %v", err)
	}
	p.Settings.TargetPlatform = "mounriver"
	if _, err := ExportProject(p, dir); err != nil {
		t.Fatalf("export mounriver failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".cproject")); err != nil {
		t.Fatalf("MRS .cproject not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".template")); err != nil {
		t.Fatalf("MRS .template not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "mrs_preserve.wvproj")); err != nil {
		t.Fatalf("MRS .wvproj not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Makefile")); err != nil {
		t.Fatalf("old Makefile should be preserved when switching to MounRiver: %v", err)
	}
	p.Settings.TargetPlatform = "makefile"
	if _, err := ExportProject(p, dir); err != nil {
		t.Fatalf("export makefile again failed: %v", err)
	}
	for _, preserved := range []string{".project", ".cproject", ".template", ".launch", "mrs_preserve.wvproj"} {
		if _, err := os.Stat(filepath.Join(dir, preserved)); err != nil {
			t.Fatalf("old MounRiver file %s should be preserved when leaving MounRiver: %v", preserved, err)
		}
	}
}

func TestCH32VExportUsesRealHardwareBSPHooks(t *testing.T) {
	p := NewProject("water-quality-box", "CH32V303CBT6")
	p.Settings.TargetPlatform = "mounriver"
	files := targetFileMap(GenerateProjectForTarget(p))
	bsp := files["Core/Src/bsp_arch.c"]
	for _, want := range []string{
		"CH32V30x real hardware hooks",
		"void bsp_hw_gpio_init(const char *pin, const char *mode)",
		"void bsp_hw_i2c_write_bytes(",
		"void bsp_hw_uart_init(",
		"int bsp_hw_adc_read(",
		"BSP_COMP_ID_DS18B20",
		"ch32v_ds18b20_read_x10",
		"CH32V_USART1_BASE",
		"CH32V_ADC1_BASE",
	} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("CH32V bsp_arch.c missing hardware hook %q", want)
		}
	}
	if strings.Contains(bsp, "ch32v_hw_uart_write") {
		t.Fatalf("unexpected placeholder in CH32V bsp_arch.c")
	}
	// GD32VF103 is also riscv-gcc but uses the generic weak-hook layer.
	gd := NewProject("gd32-generic", "GD32VF103C8T6")
	gd.Settings.TargetPlatform = "mounriver"
	gdFiles := targetFileMap(GenerateProjectForTarget(gd))
	if strings.Contains(gdFiles["Core/Src/bsp_arch.c"], "CH32V30x real hardware hooks") {
		t.Fatalf("GD32VF103 must keep generic weak hooks")
	}
}

func TestCH32VRealHardwareP0Fixes(t *testing.T) {
	p := NewProject("water-quality-box", "CH32V303CBT6")
	p.Settings.TargetPlatform = "mounriver"
	files := targetFileMap(GenerateProjectForTarget(p))

	linker := files["Core/Linker/generated_flash.ld"]
	if !strings.Contains(linker, "_estack = ORIGIN(RAM) + LENGTH(RAM);") ||
		strings.Contains(linker, "_estack = ORIGIN(RAM) + LENGTH(RAM) - 4") {
		t.Fatalf("CH32V linker _estack must be 16-byte aligned at RAM end:\n%s", linker)
	}
	startup := files["Core/Startup/gcc/startup_riscv.s"]
	for _, want := range []string{
		".option norelax",
		"la gp, __global_pointer$",
		"la sp, _eusrstack",
	} {
		if !strings.Contains(startup, want) {
			t.Fatalf("CH32V startup missing %q:\n%s", want, startup)
		}
	}
	cproj := files[".cproject"]
	for _, opt := range []string{
		"ilg.gnumcueclipse.managedbuild.cross.riscv.option.c.linker.useprintffloat",
		"ilg.gnumcueclipse.managedbuild.cross.riscv.option.cpp.linker.useprintffloat",
	} {
		if !regexp.MustCompile(`option id="` + regexp.QuoteMeta(opt) + `\.\d+"[^>]*value="false" valueType="boolean"`).MatchString(cproj) {
			t.Fatalf("CH32V .cproject should disable float printf option %q:\n%s", opt, cproj)
		}
	}
	bsp := files["Core/Src/bsp_arch.c"]
	for _, want := range []string{
		"#if defined(__GNUC__) && !defined(__ARMCC_VERSION)",
		`__attribute__((optimize("O2")))`,
		"static CH32V_OPT_O2 void ch32v_gpio_config",
		"static CH32V_OPT_O2 int ch32v_ds18b20_reset",
		"static CH32V_OPT_O2 void ch32v_ds18b20_write_byte",
		"static CH32V_OPT_O2 int ch32v_ds18b20_read_bit",
		"while (loops--)",
		"samptr = &adc[4];",
		"samptr = &adc[3];",
		"adc[0] = ~0x02u;",
		"ch32v_ow_begin(pin, &ow)",
		"ch32v_ow_low(ow);",
		"ch32v_delay_us(750);",
		"ch32v_ow_high(ow);",
		"ch32v_delay_us(2);",
		"ch32v_delay_us(12);",
		"ch32v_ow_release(ow);",
		"ch32v_gpio_config(ow->port, ow->bit, 0x3u);",
		"ch32v_gpio_config(ow->port, ow->bit, 0x8u);",
	} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("CH32V bsp_arch.c missing P0 fix %q", want)
		}
	}
	if strings.Contains(bsp, "volatile uint32_t loops") {
		t.Fatal("CH32V delay loop counter must not be volatile")
	}
}
