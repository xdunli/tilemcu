//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path/filepath"
	"strings"
)

func vendorDeviceHeader(arch, device, core string, flashKB, ramKB int) string {
	if flashKB <= 0 {
		flashKB = 32
	}
	if ramKB <= 0 {
		ramKB = 4
	}
	var b strings.Builder
	b.WriteString("#ifndef TILE_DEVICE_H\n#define TILE_DEVICE_H\n\n#include <stdint.h>\n")
	switch arch {
	case "avr-gcc":
		b.WriteString("#include <avr/io.h>\n")
	case "msp430-gcc":
		b.WriteString("#include <msp430.h>\n")
	case "pic-xc8", "pic24-xc16", "mips32-xc32":
		b.WriteString("#include <xc.h>\n")
	}
	b.WriteString("\n/* " + device + " (" + core + ") device support header */\n")
	b.WriteString("#define TILEMcu_DEVICE \"" + device + "\"\n")
	b.WriteString("#define TILEMcu_CORE \"" + core + "\"\n")
	b.WriteString("#define TILEMcu_FLASH_KB " + itoaSmall(flashKB) + "U\n")
	b.WriteString("#define TILEMcu_RAM_KB " + itoaSmall(ramKB) + "U\n")
	b.WriteString("#define TILEMcu_DEFAULT_CLOCK_HZ 8000000U\n")
	b.WriteString("#define TILEMcu_FLASH_BASE 0x" + fmt.Sprintf("%08X", defaultArchFlashBase(arch)) + "U\n")
	b.WriteString("#define TILEMcu_SRAM_BASE 0x20000000U\n")
	b.WriteString("#ifndef __WFI\n#define __WFI() do { } while (0)\n#endif\n")
	b.WriteString("#ifndef SysTick_Config\nstatic inline uint32_t SysTick_Config(uint32_t ticks) { (void)ticks; return 0U; }\n#endif\n")
	b.WriteString("extern uint32_t SystemCoreClock;\n#endif\n")
	return b.String()
}

func itoaSmall(n int) string {
	if n == 0 {
		return "0"
	}
	if n < 0 {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func vendorBSPC(p *Project) string {
	s := bspCMSISSource
	s = strings.Replace(s, `#include "bsp_vendor.h"`, `#include "device.h"`, 1)
	s = strings.Replace(s, `(void)SysTick_Config(SystemCoreClock / 1000U);`, `bsp_arch_timer_init();`, 1)
	if idx := strings.Index(s, "void bsp_platform_init(void)"); idx >= 0 {
		s = s[:idx] + "void bsp_arch_timer_init(void) { }\n\n" + s[idx:]
	}
	oldDelay := "void bsp_delay_ms(unsigned ms)\n{\n    uint32_t start = g_bsp_ticks;\n    while ((g_bsp_ticks - start) < ms) {\n        bsp_background_tick();\n        __WFI();\n    }\n}"
	newDelay := "void bsp_delay_ms(unsigned ms)\n{\n    while (ms--) {\n        volatile uint32_t n = 2000U;\n        while (n--) { bsp_background_tick(); }\n    }\n}\n\nvoid bsp_arch_tick_irq(void)\n{\n    g_bsp_ticks++;\n}"
	if strings.Contains(s, oldDelay) {
		s = strings.Replace(s, oldDelay, newDelay, 1)
	}
	return pruneBSPForProject(s, p)
}

func vendorSupportSource() string {
	return "/* Device runtime support */\n#include \"device.h\"\n\nuint32_t SystemCoreClock = 8000000U;\n"
}

func vendorMakefile(projectName, arch, device, core string, defines, includes []string) string {
	defs := ""
	for _, d := range defines {
		if strings.TrimSpace(d) != "" {
			defs += " -D" + strings.TrimSpace(d)
		}
	}
	var b strings.Builder
	b.WriteString("# TileMCU " + arch + " project\n")
	b.WriteString("PROJECT := " + projectName + "\n")
	b.WriteString("DEVICE := " + device + "\n")
	b.WriteString("CPU := " + core + "\n")
	b.WriteString("SRC := $(wildcard Core/Src/*.c)\n")
	b.WriteString("CFLAGS := -I" + strings.Join(includes, " -I") + defs + "\n")
	switch arch {
	case "stm8-sdcc":
		b.WriteString("SDCC ?= sdcc\nall: $(PROJECT).ihx\n$(PROJECT).ihx: $(SRC)\n\t$(SDCC) -mstm8 --std-c11 $(CFLAGS) $(SRC) -o $@\n")
	case "avr-gcc":
		b.WriteString("CC = avr-gcc\nOBJCOPY = avr-objcopy\nall: $(PROJECT).elf $(PROJECT).hex\n$(PROJECT).elf: $(SRC)\n\t$(CC) -mmcu=$(CPU) -DF_CPU=8000000UL -Os -std=gnu11 $(CFLAGS) $(SRC) -o $@\n$(PROJECT).hex: $(PROJECT).elf\n\t$(OBJCOPY) -O ihex -R .eeprom $< $@\n")
	case "msp430-gcc":
		b.WriteString("CC = msp430-elf-gcc\nSIZE = msp430-elf-size\nall: $(PROJECT).elf\n$(PROJECT).elf: $(SRC)\n\t$(CC) -mmcu=$(CPU) -Os -std=gnu11 $(CFLAGS) $(SRC) -o $@\n\t$(SIZE) $@\n")
	case "pic-xc8":
		b.WriteString("XC8 = xc8\nall: $(PROJECT).hex\n$(PROJECT).hex: $(SRC)\n\t$(XC8) --chip=$(DEVICE) $(CFLAGS) $(SRC) -Q -O$@\n")
	case "pic24-xc16":
		b.WriteString("CC = xc16-gcc\nBIN2HEX = xc16-bin2hex\nall: $(PROJECT).elf $(PROJECT).hex\n$(PROJECT).elf: $(SRC)\n\t$(CC) -mcpu=$(DEVICE) -Os -std=gnu11 $(CFLAGS) $(SRC) -o $@\n$(PROJECT).hex: $(PROJECT).elf\n\t$(BIN2HEX) $< -o $@\n")
	case "rl78-ccrl":
		b.WriteString("CC = rlc\nall: $(PROJECT).abs\n$(PROJECT).abs: $(SRC)\n\t$(CC) -cpu=$(DEVICE) -O -I$(PROJECT) $(CFLAGS) $(SRC) -o $@\n")
	case "rx-ccrx":
		b.WriteString("CC = ccrx\nall: $(PROJECT).abs\n$(PROJECT).abs: $(SRC)\n\t$(CC) -cpu=$(DEVICE) -O $(CFLAGS) $(SRC) -o $@\n")
	case "mips32-xc32":
		b.WriteString("CC = xc32-gcc\nBIN2HEX = xc32-bin2hex\nall: $(PROJECT).elf $(PROJECT).hex\n$(PROJECT).elf: $(SRC) Core/Linker/generated_flash.ld\n\t$(CC) -mprocessor=$(DEVICE) -Os -std=gnu11 $(CFLAGS) -T Core/Linker/generated_flash.ld -Wl,-e,main $(SRC) -o $@\n$(PROJECT).hex: $(PROJECT).elf\n\t$(BIN2HEX) $< -o $@\n")
	case "csky-elf":
		b.WriteString("CC = csky-elfabiv2-gcc\nOBJCOPY = csky-elfabiv2-objcopy\nall: $(PROJECT).elf $(PROJECT).bin\n$(PROJECT).elf: $(SRC) Core/Linker/generated_flash.ld\n\t$(CC) -mcpu=ck804 -Os -ffunction-sections -fdata-sections $(CFLAGS) -T Core/Linker/generated_flash.ld -nostartfiles -Wl,-e,main -Wl,--gc-sections $(SRC) -lm -o $@\n$(PROJECT).bin: $(PROJECT).elf\n\t$(OBJCOPY) -O binary $< $@\n")
	case "xtensa-gcc":
		b.WriteString("CC = xtensa-esp32-elf-gcc\nOBJCOPY = xtensa-esp32-elf-objcopy\nall: $(PROJECT).elf $(PROJECT).bin\n$(PROJECT).elf: $(SRC) Core/Linker/generated_flash.ld\n\t$(CC) -mlongcalls -Os -ffunction-sections -fdata-sections $(CFLAGS) -T Core/Linker/generated_flash.ld -nostartfiles -Wl,-e,main -Wl,--gc-sections -specs=nano.specs -specs=nosys.specs $(SRC) -lm -o $@\n$(PROJECT).bin: $(PROJECT).elf\n\t$(OBJCOPY) -O binary $< $@\n")
	case "telink-tmcu":
		b.WriteString("CC = tc32-elf-gcc\nOBJCOPY = tc32-elf-objcopy\nall: $(PROJECT).elf $(PROJECT).bin\n$(PROJECT).elf: $(SRC) Core/Linker/generated_flash.ld\n\t$(CC) -mcpu=tc32 -Os -ffunction-sections -fdata-sections $(CFLAGS) -T Core/Linker/generated_flash.ld -nostartfiles -Wl,-e,main -Wl,--gc-sections $(SRC) -lm -o $@\n$(PROJECT).bin: $(PROJECT).elf\n\t$(OBJCOPY) -O binary $< $@\n")
	case "jl-domain":
		b.WriteString("JL_TOOLCHAIN ?= ../jl_toolchain\nCC = $(JL_TOOLCHAIN)/bin/clang\nall: $(PROJECT).elf\n$(PROJECT).elf: $(SRC)\n\t$(CC) --target=pi32v2 -mcpu=pi32v2 -Os $(CFLAGS) $(SRC) -o $@\n")
	case "padauk-fppa":
		b.WriteString("PADAUK_IDE ?= C:/PADAUK_IDE\nCC = $(PADAUK_IDE)/mini-c.exe\nall: $(PROJECT).hex\n$(PROJECT).hex: $(SRC)\n\t$(CC) -chip=$(DEVICE) $(CFLAGS) $(SRC) -o $@\n")
	case "kungfu-8bit":
		b.WriteString("KF_SDK ?= ../kungfu_sdk\nCC = $(KF_SDK)/bin/kfcc\nall: $(PROJECT).hex\n$(PROJECT).hex: $(SRC)\n\t$(CC) -chip=$(DEVICE) -Os $(CFLAGS) $(SRC) -o $@\n")
	case "risc8-vendor":
		b.WriteString("VENDOR_SDK ?= ../vendor_sdk\nCC = $(VENDOR_SDK)/bin/cc\nall: $(PROJECT).hex\n$(PROJECT).hex: $(SRC)\n\t$(CC) -chip=$(DEVICE) -Os $(CFLAGS) $(SRC) -o $@\n")
	default:
		b.WriteString("CC = cc\nall: $(PROJECT).elf\n$(PROJECT).elf: $(SRC)\n\t$(CC) $(CFLAGS) $(SRC) -o $@\n")
	}
	b.WriteString("\nclean:\n\t-$(RM) $(PROJECT).elf $(PROJECT).hex $(PROJECT).bin $(PROJECT).ihx $(PROJECT).abs\n")
	return b.String()
}

// applyVendorArchProject exports a real architecture/toolchain project for
// vendor families that use SDCC, GCC, XC8/XC16/XC32 or vendor SDK compilers.
func applyVendorArchProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget) *GeneratedProject {
	chip := ChipByName(p.Chip)
	if chip == nil {
		chip = &ChipSpec{Name: p.Chip, Core: target.Core, FlashKB: target.FlashKB, RAMKB: target.RAMKB}
	}
	device := targetKey
	if target.Device != "" {
		device = target.Device
	}
	core := chip.Core
	if target.Core != "" {
		core = target.Core
	}
	flashKB := chip.FlashKB
	if target.FlashKB > 0 {
		flashKB = target.FlashKB
	}
	ramKB := chip.RAMKB
	if target.RAMKB > 0 {
		ramKB = target.RAMKB
	}
	out := []GeneratedFile{}
	emitted := map[string]bool{}
	add := func(path, content string) {
		path = strings.TrimPrefix(filepath.ToSlash(path), "./")
		if path == "" || emitted[path] {
			return
		}
		emitted[path] = true
		out = append(out, GeneratedFile{Path: path, Content: content})
	}
	skipPortable := func(path string) bool {
		switch {
		case path == "Core/Inc/tile_hal.h", path == "Core/Inc/tile_model_ids.h", path == "Core/Inc/tile_app_config.h",
			path == "Core/Src/tile_platform.c", path == "README.md", path == "blocks_schema.json",
			path == "Makefile", path == "CMakeLists.txt", path == "Core/Src/syscalls_gcc.c":
			return true
		case strings.HasPrefix(path, "Core/Startup/"), strings.HasPrefix(path, "Core/Linker/"),
			strings.HasPrefix(path, "cmake/"), strings.HasPrefix(path, "MDK-ARM/"),
			strings.HasPrefix(path, "EWARM/"), path == ".project", path == ".cproject", strings.HasPrefix(path, ".settings/"):
			return true
		}
		return false
	}
	for _, f := range base.Files {
		if skipPortable(f.Path) {
			continue
		}
		add(strings.ReplaceAll(f.Path, "tile_", "bsp_"), renameArchPortableSymbols(f.Content))
	}
	add("Core/Inc/bsp_hal.h", fixDFPBSPHeader(renameArchPortableSymbols(lazyChunkString(lazyAssetKindCodegenTemplates, "tileHalHeader"))))
	add("Core/Inc/bsp_model_ids.h", renameArchPortableSymbols(mustBaseFile(base, "Core/Inc/tile_model_ids.h")))
	add("Core/Inc/bsp_app_config.h", renameArchPortableSymbols(mustBaseFile(base, "Core/Inc/tile_app_config.h")))
	if v := mustBaseFile(base, "Core/Inc/tile_esp8266_port.h"); v != "" {
		add("Core/Inc/bsp_esp8266_port.h", renameArchPortableSymbols(v))
	}
	add("Core/Inc/device.h", vendorDeviceHeader(pack.Arch, device, core, flashKB, ramKB))
	add("Core/Src/bsp_arch.c", vendorBSPC(p))
	add("Core/Src/device_support.c", vendorSupportSource())
	if mustBaseFile(base, "Core/Inc/tile_esp8266_port.h") != "" {
		if v := mustBaseFile(base, "Core/Src/tile_esp8266_port.c"); v != "" {
			add("Core/Src/bsp_esp8266_port.c", renameArchPortableSymbols(v))
		} else {
			add("Core/Src/bsp_esp8266_port.c", renameArchPortableSymbols(esp8266PortStubSource))
		}
	}
	defines := []string{strings.ToUpper(strings.TrimRight(device, "xX"))}
	for _, d := range strings.Fields(target.Defines) {
		defines = append(defines, d)
	}
	for _, d := range p.Settings.Defines {
		defines = append(defines, d)
	}
	seen := map[string]bool{}
	cleanDefs := []string{}
	for _, d := range defines {
		d = strings.TrimSpace(d)
		if d == "" || seen[strings.ToUpper(d)] {
			continue
		}
		seen[strings.ToUpper(d)] = true
		cleanDefs = append(cleanDefs, d)
	}
	mcuArg := core
	if pack.Arch == "avr-gcc" || pack.Arch == "msp430-gcc" {
		mcuArg = strings.ToLower(device)
	}
	makefile := vendorMakefile(sanitizeFileBase(p.Name), pack.Arch, device, mcuArg, cleanDefs, []string{"Core/Inc", "drivers", "extra"})
	add("Makefile", makefile)
	add("CMakeLists.txt", "# TileMCU "+pack.Arch+" project\ncmake_minimum_required(VERSION 3.20)\nproject("+sanitizeFileBase(p.Name)+" C ASM)\nfile(GLOB TILEMCU_SOURCES CONFIGURE_DEPENDS \"Core/Src/*.c\")\nadd_executable(${PROJECT_NAME} ${TILEMCU_SOURCES})\ntarget_include_directories(${PROJECT_NAME} PRIVATE Core/Inc drivers extra)\n")
	add("README.md", "# "+p.Name+"\n\nTileMCU 导出的 "+pack.Name+"工程。\n\n- 芯片："+device+"\n- 内核："+core+"\n- 工具链工程：`Makefile`\n- 设备头：`Core/Inc/device.h`\n- 外设访问层：`Core/Src/bsp_arch.c`（弱钩子可在 `Core/Src/device_support.c` 实现）\n\n按对应架构工具链环境执行 `make` 生成固件。\n")
	if pack.Arch == "csky-elf" || pack.Arch == "xtensa-gcc" || pack.Arch == "telink-tmcu" || pack.Arch == "mips32-xc32" {
		scratch := &ChipSpec{Name: device, Core: core, FlashKB: flashKB, RAMKB: ramKB}
		add("Core/Linker/generated_flash.ld", archLinkerScript(scratch, "generic"))
	}
	if effectiveExportTargetKey(p) == "source" {
		out = filterRealTargetFiles(out, "source")
	}
	return &GeneratedProject{
		Files:        out,
		Warnings:     append([]string{}, base.Warnings...),
		Routines:     base.Routines,
		Blocks:       base.Blocks,
		Variables:    base.Variables,
		UsedMods:     base.UsedMods,
		Spans:        base.Spans,
		RealSDK:      true,
		SDKID:        pack.ID,
		SDKName:      pack.Name,
		DeviceMacro:  strings.ToUpper(strings.TrimRight(device, "xX")),
		FamilyDefine: target.Defines,
		HALHeader:    "device.h",
	}
}
