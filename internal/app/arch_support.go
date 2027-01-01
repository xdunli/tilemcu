//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// chipArchKind classifies catalog chips that are not Cortex-M into the
// architecture support family used for SDK pack generation.
func chipArchKind(chip *ChipSpec) string {
	if chip == nil {
		return ""
	}
	low := strings.ToLower(chip.Core)
	switch {
	case strings.Contains(low, "cortex-m"), strings.Contains(low, "star-mc1"):
		return "cortex-m"
	case chipIs8051(chip.Core), strings.Contains(low, "motor engine"), strings.Contains(low, "mcs-51"):
		return "c51-sfr"
	case strings.Contains(low, "cortex-a"):
		return "arm-a-gcc"
	case strings.Contains(low, "risc-v"), strings.Contains(low, "riscv"):
		return "riscv-gcc"
	case strings.Contains(low, "stm8"):
		return "stm8-sdcc"
	case strings.Contains(low, "avr"):
		return "avr-gcc"
	case strings.Contains(low, "msp430"):
		return "msp430-gcc"
	case strings.Contains(low, "pic24"):
		return "pic24-xc16"
	case strings.Contains(low, "pic"):
		return "pic-xc8"
	case strings.Contains(low, "rl78"):
		return "rl78-ccrl"
	case strings.Contains(low, "rxv") || low == "rx":
		return "rx-ccrx"
	case strings.Contains(low, "xtensa"):
		return "xtensa-gcc"
	case strings.Contains(low, "mips32"):
		return "mips32-xc32"
	case strings.Contains(low, "xt804"):
		return "csky-elf"
	case strings.Contains(low, "telink"):
		return "telink-tmcu"
	case strings.HasPrefix(low, "jl ") || strings.Contains(low, "jie") || strings.Contains(low, "dsp") && strings.Contains(low, "jl"):
		return "jl-domain"
	case strings.Contains(low, "fppa") || strings.Contains(low, "padauk"):
		return "padauk-fppa"
	case strings.Contains(low, "kungfu"):
		return "kungfu-8bit"
	case strings.Contains(low, "8-bit risc"):
		return "risc8-vendor"
	}
	return "vendor-arch"
}

// applyC51SDKProject attaches a Keil C51 device-support pack to a generated
// 8051 project. base is already translated to C51 sources by GenerateProject.
func applyC51SDKProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget) *GeneratedProject {
	chip := ChipByName(p.Chip)
	if chip == nil {
		chip = &ChipSpec{Name: p.Chip}
	}
	base.RealSDK = true
	base.SDKID = pack.ID
	base.SDKName = pack.Name
	base.DeviceMacro = targetKey
	if target.Device != "" {
		base.DeviceMacro = target.Device
	}
	base.HALHeader = target.Header
	if base.HALHeader == "" {
		base.HALHeader = c51DeviceHeader(chip.Name)
	}
	base.FamilyDefine = target.Defines
	return base
}

func renameArchPortableSymbols(s string) string {
	s = strings.ReplaceAll(s, "tile_", "bsp_")
	s = strings.ReplaceAll(s, "TILE_", "BSP_")
	s = strings.ReplaceAll(s, "tilePlatformSource", "bspPlatformSource")
	return s
}

func archBSPC(arch string, chip *ChipSpec, p *Project) string {
	s := bspCMSISSource
	s = strings.Replace(s, `#include "bsp_vendor.h"`, `#include "device.h"`, 1)
	s = strings.Replace(s, `(void)SysTick_Config(SystemCoreClock / 1000U);`, `bsp_arch_timer_init();`, 1)
	if idx := strings.Index(s, "void bsp_platform_init(void)"); idx >= 0 {
		s = s[:idx] + "__WEAK void bsp_arch_timer_init(void) { }\n\n" + s[idx:]
	}
	oldDelay := "void bsp_delay_ms(unsigned ms)\n{\n    uint32_t start = g_bsp_ticks;\n    while ((g_bsp_ticks - start) < ms) {\n        __WFI();\n    }\n}"
	delayAttr := ""
	delayVar := "volatile uint32_t n"
	if arch == "riscv-gcc" {
		// MounRiver defaults to -O0 for fresh projects; the calibrated busy
		// loop otherwise runs 3-4x slow at 8 MHz. GCC-only (not ARMCC/Keil).
		delayAttr = "#if defined(__GNUC__) && !defined(__ARMCC_VERSION)\n__attribute__((optimize(\"O2\")))\n#endif\n"
		delayVar = "uint32_t n"
	}
	newDelay := delayAttr + "void bsp_delay_ms(unsigned ms)\n{\n    while (ms--) {\n        " + delayVar + " = (SystemCoreClock / 4000U) + 1U;\n        while (n--) { __asm__ volatile(\"nop\"); }\n        bsp_wave_tick_hook();\n    }\n}\n\nvoid bsp_arch_tick_irq(void)\n{\n    g_bsp_ticks++;\n    bsp_wave_tick_hook();\n}"
	if strings.Contains(s, oldDelay) {
		s = strings.Replace(s, oldDelay, newDelay, 1)
	}
	if arch == "riscv-gcc" && !strings.Contains(s, "bsp_wave_tick_hook(void);") {
		s = strings.Replace(s, `#include "bsp_hal.h"`, "#include \"bsp_hal.h\"\nvoid bsp_wave_tick_hook(void);", 1)
	}
	if arch == "riscv-gcc" && chip != nil && strings.HasPrefix(strings.ToUpper(chip.Name), "CH32V") {
		s = applyCH32VHardwareHooks(s)
	}
	s = pruneBSPForProject(s, p)
	return s
}

// archBSPSoftSource returns the portable software/algorithmic BSP addendum for
// non-Cortex-M GCC exports. The generated bsp_hal.h declares the full TileMCU
// HAL (including the DDS waveform, oscilloscope, power meter, car and ESP-IDF
// style APIs), while bsp_arch.c only implements the CMSIS-compatible subset.
// Keeping the software layer in a separate translation unit avoids duplicate
// symbol definitions and keeps the weak hardware hooks overridable.
func archBSPSoftSource() string {
	return renameArchPortableSymbols(bspRiscvSoftSource)
}

func archDeviceHeader(arch, device, core string, flashKB, ramKB int, clockHz int, flashBase uint32) string {
	if clockHz <= 0 {
		clockHz = 8000000
	}
	coreGuard := strings.NewReplacer("-", "_", " ", "_", ".", "_").Replace(strings.ToUpper(core))
	var b strings.Builder
	b.WriteString("#ifndef TILE_DEVICE_H\n#define TILE_DEVICE_H\n\n#include <stdint.h>\n\n")
	b.WriteString("/* TileMCU generated " + arch + " device support header for " + device + " */\n")
	b.WriteString(fmt.Sprintf("#define TILEMcu_DEVICE \"%s\"\n", device))
	b.WriteString(fmt.Sprintf("#define TILEMcu_CORE \"%s\"\n", core))
	b.WriteString(fmt.Sprintf("#define TILEMcu_CORE_GUARD %s\n", coreGuard))
	b.WriteString(fmt.Sprintf("#define TILEMcu_FLASH_KB %dU\n", maxInt(flashKB, 16)))
	b.WriteString(fmt.Sprintf("#define TILEMcu_RAM_KB %dU\n", maxInt(ramKB, 8)))
	b.WriteString(fmt.Sprintf("#define TILEMcu_DEFAULT_CLOCK_HZ %dU\n", clockHz))
	b.WriteString(fmt.Sprintf("#define TILEMcu_FLASH_BASE 0x%08XU\n", flashBase))
	b.WriteString("#define TILEMcu_SRAM_BASE 0x20000000U\n")
	if arch == "arm-a-gcc" {
		b.WriteString("#define __WFI() __asm__ volatile(\"wfi\")\n")
		b.WriteString("static inline uint32_t SysTick_Config(uint32_t ticks) { (void)ticks; return 0U; }\n")
	} else {
		b.WriteString("#define __WFI() __asm__ volatile(\"wfi\")\n")
		b.WriteString("static inline uint32_t SysTick_Config(uint32_t ticks) { (void)ticks; return 0U; }\n")
	}
	b.WriteString("extern uint32_t SystemCoreClock;\nextern void SystemInit(void);\nextern void SystemCoreClockUpdate(void);\n#endif\n")
	return b.String()
}

func archSystemSource(clockHz int) string {
	if clockHz <= 0 {
		clockHz = 8000000
	}
	return fmt.Sprintf(`#include "device.h"

uint32_t SystemCoreClock = %dU;

__attribute__((weak)) void SystemInit(void)
{
    SystemCoreClock = %dU;
}

__attribute__((weak)) void SystemCoreClockUpdate(void)
{
}
`, clockHz, clockHz)
}

func riscvMArchForChip(chip *ChipSpec) (arch, abi string) {
	up := strings.ToUpper(chip.Core + " " + chip.Name + " " + chip.Vendor)
	if strings.Contains(strings.ToLower(chip.Core), "rv32e") || strings.Contains(up, "CH32V00") ||
		strings.Contains(up, "RV32EC") || strings.Contains(up, "CH32L103") {
		return "rv32ec", "ilp32e"
	}
	return "rv32imac", "ilp32"
}

const riscvStartupSource = `/* TileMCU generated RISC-V GCC startup */
.section .init, "ax", @progbits
.globl _start
_start:
    .option push
    .option norelax
    la gp, __global_pointer$
    .option pop
    la sp, _estack
    la t0, _bss_start
    la t1, _bss_end
1:
    bgeu t0, t1, 2f
    sw zero, 0(t0)
    addi t0, t0, 4
    j 1b
2:
    la t0, _sidata
    la t1, _sdata
    la t2, _edata
3:
    bgeu t1, t2, 4f
    lw a3, 0(t0)
    sw a3, 0(t1)
    addi t0, t0, 4
    addi t1, t1, 4
    j 3b
4:
    call main
5:
    j 5b
`

const armAStartupSource = `/* TileMCU generated ARM Cortex-A GCC startup */
.syntax unified
.arm
.section .vectors, "a", %progbits
.global _vectors
_vectors:
    .word _estack
    .word Reset_Handler
    .rept 62
    .word Default_Handler
    .endr

.section .text.Reset_Handler, "ax", %progbits
.global Reset_Handler
.type Reset_Handler, %function
Reset_Handler:
    ldr sp, =_estack
    bl main
1:
    b 1b
.size Reset_Handler, .-Reset_Handler

.section .text.Default_Handler, "ax", %progbits
Default_Handler:
    b Default_Handler
`

// defaultArchFlashBase returns the reset-time flash mapping used by each
// architecture. WCH CH32V (and RISC-V targets using the arch support pack)
// execute and link from 0x00000000; WCH-Link rejects HEX records starting at
// 0x08000000. ARM Cortex-A exports keep the 0x08000000 flash alias.
func defaultArchFlashBase(arch string) uint32 {
	if arch == "riscv-gcc" {
		return 0x00000000
	}
	return 0x08000000
}

// parseArchFlashBase accepts hex (0x... / 0x optional) or decimal addresses.
func parseArchFlashBase(raw string) (uint32, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	lower := strings.ToLower(raw)
	base := 10
	if strings.HasPrefix(lower, "0x") {
		lower = strings.TrimPrefix(lower, "0x")
		base = 16
	} else if strings.ContainsAny(lower, "abcdef") {
		base = 16
	}
	v, err := strconv.ParseUint(lower, base, 32)
	if err != nil {
		return 0, false
	}
	return uint32(v), true
}

func resolveArchFlashBase(arch, custom string) uint32 {
	if v, ok := parseArchFlashBase(custom); ok {
		return v
	}
	return defaultArchFlashBase(arch)
}

func archLinkerScript(chip *ChipSpec, arch string, flashBaseOverride ...uint32) string {
	flash := chip.FlashKB
	if flash <= 0 {
		flash = 64
	}
	ram := chip.RAMKB
	if ram <= 0 {
		ram = 20
	}
	flashBase := defaultArchFlashBase(arch)
	if len(flashBaseOverride) > 0 {
		flashBase = flashBaseOverride[0]
	}
	entry := "_start"
	vec := "KEEP(*(.init))"
	archLine := ""
	if arch == "arm-a-gcc" {
		entry = "Reset_Handler"
		vec = "KEEP(*(.vectors))"
		archLine = "OUTPUT_ARCH(arm)\n"
	} else if arch == "riscv-gcc" {
		archLine = "OUTPUT_ARCH(riscv)\n"
	}
	return fmt.Sprintf(`/* TileMCU generated GNU linker script for %s (%s) */
%sENTRY(%s)
_estack = ORIGIN(RAM) + LENGTH(RAM);

MEMORY
{
  FLASH (rx)  : ORIGIN = 0x%08X, LENGTH = %dK
  RAM   (rwx) : ORIGIN = 0x20000000, LENGTH = %dK
}

SECTIONS
{
  .text :
  {
    %s
    *(.text)
    *(.text*)
    *(.rodata)
    *(.rodata*)
    . = ALIGN(4);
  } >FLASH

  _sidata = LOADADDR(.data);
  .data :
  {
    _sdata = .;
    *(.data)
    *(.data*)
    *(.gnu.linkonce.r.*)
    *(.gnu.linkonce.d.*)
    . = ALIGN(8);
    PROVIDE(__global_pointer$ = . + 0x800);
    *(.sdata)
    *(.sdata.*)
    *(.sdata2.*)
    *(.gnu.linkonce.s.*)
    . = ALIGN(8);
    *(.srodata.cst16)
    *(.srodata.cst8)
    *(.srodata.cst4)
    *(.srodata.cst2)
    *(.srodata)
    *(.srodata.*)
    . = ALIGN(4);
    _edata = .;
  } >RAM AT> FLASH

  .bss :
  {
    _bss_start = .;
    *(.sbss)
    *(.sbss*)
    *(.gnu.linkonce.sb.*)
    *(.bss)
    *(.bss*)
    *(.gnu.linkonce.b.*)
    *(COMMON)
    . = ALIGN(4);
    _bss_end = .;
    end = .;
    _end = .;
  } >RAM
}
`, chip.Name, chip.Core, archLine, entry, flashBase, flash, ram, vec)
}

func riscvMakefile(projectName, march, abi, ldscript string, defines, includes []string) string {
	if ldscript == "" {
		ldscript = "Core/Linker/generated_flash.ld"
	}
	var b strings.Builder
	b.WriteString("# TileMCU RISC-V GCC project\n")
	b.WriteString("PROJECT := " + projectName + "\n")
	b.WriteString("CC = riscv64-unknown-elf-gcc\n")
	b.WriteString("OBJCOPY = riscv64-unknown-elf-objcopy\n")
	b.WriteString("SIZE = riscv64-unknown-elf-size\n")
	b.WriteString("ARCH_FLAGS ?= -march=" + march + " -mabi=" + abi + "\n")
	b.WriteString("CFLAGS := $(ARCH_FLAGS) -std=gnu11 -Os -ffunction-sections -fdata-sections -Wall -Wextra -Wno-unused-parameter -Wno-error=implicit-function-declaration -Wno-error=int-conversion")
	for _, d := range defines {
		b.WriteString(" -D" + d)
	}
	b.WriteString("\nINCLUDES := " + strings.Join(prefixAll(includes, "-I"), " ") + "\n")
	b.WriteString("SRC := $(wildcard Core/Src/*.c)\n")
	b.WriteString("STARTUP := Core/Startup/gcc/startup_riscv.s\nLDSCRIPT := " + ldscript + "\n\n")
	b.WriteString("all: $(PROJECT).elf $(PROJECT).bin\n\n")
	b.WriteString("$(PROJECT).elf: $(SRC) $(STARTUP) $(LDSCRIPT)\n\t$(CC) $(CFLAGS) $(INCLUDES) -x assembler-with-cpp $(STARTUP) -x none $(SRC) $(ARCH_FLAGS) -T $(LDSCRIPT) -nostartfiles -Wl,--gc-sections -Wl,-Map=$(PROJECT).map -specs=nano.specs -specs=nosys.specs -u _printf_float -lm -o $@\n\t$(SIZE) $@\n\n")
	b.WriteString("$(PROJECT).bin: $(PROJECT).elf\n\t$(OBJCOPY) -O binary $< $@\n\n")
	b.WriteString("clean:\n\t-$(RM) $(PROJECT).elf $(PROJECT).bin $(PROJECT).map\n")
	return b.String()
}

func armAMakefile(projectName, cpu, ldscript string, defines, includes []string) string {
	if ldscript == "" {
		ldscript = "Core/Linker/generated_flash.ld"
	}
	var b strings.Builder
	b.WriteString("# TileMCU ARM Cortex-A GCC project\n")
	b.WriteString("PROJECT := " + projectName + "\n")
	b.WriteString("CC = arm-none-eabi-gcc\n")
	b.WriteString("OBJCOPY = arm-none-eabi-objcopy\n")
	b.WriteString("SIZE = arm-none-eabi-size\n")
	b.WriteString("CPU_FLAGS ?= -mcpu=" + cpu + " -marm\n")
	b.WriteString("CFLAGS := $(CPU_FLAGS) -std=gnu11 -Os -ffunction-sections -fdata-sections -Wall -Wextra -Wno-unused-parameter -Wno-error=implicit-function-declaration -Wno-error=int-conversion")
	for _, d := range defines {
		b.WriteString(" -D" + d)
	}
	b.WriteString("\nINCLUDES := " + strings.Join(prefixAll(includes, "-I"), " ") + "\n")
	b.WriteString("SRC := $(wildcard Core/Src/*.c)\n")
	b.WriteString("STARTUP := Core/Startup/gcc/startup_arm_a.s\nLDSCRIPT := " + ldscript + "\n\n")
	b.WriteString("all: $(PROJECT).elf $(PROJECT).bin\n\n")
	b.WriteString("$(PROJECT).elf: $(SRC) $(STARTUP) $(LDSCRIPT)\n\t$(CC) $(CFLAGS) $(INCLUDES) -x assembler-with-cpp $(STARTUP) -x none $(SRC) $(CPU_FLAGS) -T $(LDSCRIPT) -nostartfiles -Wl,--gc-sections -Wl,-Map=$(PROJECT).map -Wl,--no-warn-rwx-segments -specs=nano.specs -specs=nosys.specs -lm -o $@\n\t$(SIZE) $@\n\n")
	b.WriteString("$(PROJECT).bin: $(PROJECT).elf\n\t$(OBJCOPY) -O binary $< $@\n\n")
	b.WriteString("clean:\n\t-$(RM) $(PROJECT).elf $(PROJECT).bin $(PROJECT).map\n")
	return b.String()
}

func archProjectReadme(p *Project, arch, packName, toolchain, linker string, gp *GeneratedProject) string {
	if linker == "" {
		linker = "Core/Linker/generated_flash.ld"
	}
	var b strings.Builder
	b.WriteString("# " + p.Name + "\n\n")
	b.WriteString("由 TileMCU 导出的 " + arch + " 设备支持工程。\n\n")
	b.WriteString("- 芯片：" + p.Chip + "\n")
	b.WriteString("- SDK/设备支持：" + packName + "\n")
	b.WriteString("- 工具链：" + toolchain + "\n")
	b.WriteString("- 启动文件：`Core/Startup/gcc/`\n")
	b.WriteString("- 链接脚本：`" + linker + "`\n")
	b.WriteString("- 外设访问层：`Core/Src/bsp_arch.c`（弱硬件钩子可覆盖）\n\n")
	b.WriteString("## 编译\n\n在工程根目录执行 `make -j`，产物为工程根目录下的 `.elf` 和 `.bin`。\n")
	return b.String()
}

func applyArchGCCProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget, arch string) *GeneratedProject {
	chip := ChipByName(p.Chip)
	if chip == nil {
		chip = &ChipSpec{Name: p.Chip, Core: target.Core, FlashKB: target.FlashKB, RAMKB: target.RAMKB}
	}
	layout := platformLayoutFor(p, base.Files)
	layout.RealSDK = true
	layout.Chip = chip
	layout.Device = targetKey
	if target.Device != "" {
		layout.Device = target.Device
	}
	layout.Vendor = chip.Vendor
	layout.Core = chip.Core
	if target.Core != "" {
		layout.Core = target.Core
	}
	layout.IsCortexM = false
	layout.FlashKB = chip.FlashKB
	if target.FlashKB > 0 {
		layout.FlashKB = target.FlashKB
	}
	layout.RAMKB = chip.RAMKB
	if target.RAMKB > 0 {
		layout.RAMKB = target.RAMKB
	}
	if layout.FlashKB <= 0 {
		layout.FlashKB = 64
	}
	if layout.RAMKB <= 0 {
		layout.RAMKB = 20
	}
	layout.SDKName = pack.Name
	layout.DeviceMacro = layout.Device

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
	flashBase := resolveArchFlashBase(arch, p.Settings.FlashBase)
	add("Core/Inc/device.h", archDeviceHeader(arch, layout.Device, layout.Core, layout.FlashKB, layout.RAMKB, 8000000, flashBase))
	add("Core/Src/system_device.c", archSystemSource(8000000))
	add("Core/Src/bsp_arch.c", archBSPC(arch, chip, p))
	add("Core/Src/bsp_soft.c", archBSPSoftSource())
	startup := "Core/Startup/gcc/startup_riscv.s"
	linker := "Core/Linker/generated_flash.ld"
	linkerContent := archLinkerScript(chip, arch, flashBase)
	if custom := strings.TrimSpace(p.Settings.LinkerScript); custom != "" {
		if clean, ok := safeRelPath(custom); ok {
			if content, exists := p.ImportedFiles[clean]; exists && strings.TrimSpace(content) != "" {
				linker = "Core/Linker/" + filepath.Base(clean)
				linkerContent = content
			}
		}
	}
	add(linker, linkerContent)
	defines := []string{strings.ToUpper(strings.TrimRight(layout.DeviceMacro, "xX"))}
	for _, d := range strings.Fields(target.Defines) {
		defines = append(defines, d)
	}
	for _, d := range p.Settings.Defines {
		defines = append(defines, d)
	}
	seenDef := map[string]bool{}
	cleanDefs := []string{}
	for _, d := range defines {
		d = strings.TrimSpace(d)
		if d == "" || seenDef[strings.ToUpper(d)] {
			continue
		}
		seenDef[strings.ToUpper(d)] = true
		cleanDefs = append(cleanDefs, d)
	}
	includes := []string{"Core/Inc", "drivers", "extra"}
	cpu := ""
	march, abi := "", ""
	toolchainDesc := ""
	if arch == "arm-a-gcc" {
		startup = "Core/Startup/gcc/startup_arm_a.s"
		add(startup, armAStartupSource)
		cpu = archCPUForName(layout.Core)
		add("Makefile", armAMakefile(layout.ProjectName, cpu, linker, cleanDefs, includes))
		toolchainDesc = "GNU Arm Embedded GCC (" + cpu + ")"
	} else {
		add(startup, riscvStartupSource)
		march, abi = riscvMArchForChip(chip)
		add("Makefile", riscvMakefile(layout.ProjectName, march, abi, linker, cleanDefs, includes))
		toolchainDesc = "RISC-V GCC (" + march + "/" + abi + ")"
	}
	targetPlatform := effectiveExportTargetKey(p)
	isMounRiver := arch == "riscv-gcc" && targetPlatform == "mounriver"
	readme := archProjectReadme(p, arch, pack.Name, toolchainDesc, linker, nil)
	if isMounRiver {
		// MounRiver Studio (MRS2/MRS3) RISC-V project files.
		mrsIncludes := append([]string{}, includes...)
		seenInc := map[string]bool{}
		for _, inc := range mrsIncludes {
			seenInc[strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(inc, "\\", "/"), "./"))] = true
		}
		for _, inc := range cleanStringList(p.Settings.IncludePaths) {
			key := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(inc, "\\", "/"), "./"))
			if key == "" || seenInc[key] {
				continue
			}
			seenInc[key] = true
			mrsIncludes = append(mrsIncludes, inc)
		}
		readme = mounRiverReadme(p, layout, march, abi)
		for _, f := range mounRiverProjectFiles(p, layout, linker, march, abi, mrsIncludes, cleanDefs) {
			add(f.Path, f.Content)
		}
	}
	add("README.md", readme)
	_ = layout
	_ = targetKey
	if isMounRiver {
		out = filterRealTargetFiles(out, "mounriver")
	} else if targetPlatform == "source" {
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
		DeviceMacro:  layout.DeviceMacro,
		FamilyDefine: target.Defines,
		HALHeader:    "device.h",
	}
}

func archCPUForName(core string) string {
	low := strings.ToLower(core)
	for _, c := range []string{"cortex-a5", "cortex-a7", "cortex-a9", "cortex-a15", "cortex-a17"} {
		if strings.Contains(low, c) {
			return c
		}
	}
	return "cortex-a7"
}

func applyRiscVGCCProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget) *GeneratedProject {
	return applyArchGCCProject(p, base, pack, targetKey, target, "riscv-gcc")
}

func applyArmAGCCProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget) *GeneratedProject {
	return applyArchGCCProject(p, base, pack, targetKey, target, "arm-a-gcc")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
