//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// platformLayout holds effective chip / toolchain details shared by all
// platform adapters.
type platformLayout struct {
	ProjectName string
	Chip        *ChipSpec
	Device      string
	Vendor      string
	Core        string
	CPUTag      string
	FlashKB     int
	RAMKB       int
	Sources     []string // relative C sources compiled into the generated project
	StartupGNU  string
	StartupASM  string
	LinkerLD    string
	LinkerSCT   string
	IsCortexM   bool
	RealSDK     bool
	SDKName     string
	DeviceMacro string
	Toolchain   string
}

func platformLayoutFor(p *Project, existing []GeneratedFile) platformLayout {
	chip := ChipByName(p.Chip)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	l := platformLayout{
		ProjectName: sanitizeFileBase(p.Name),
		Chip:        chip,
		Device:      keilDeviceName(chip),
		Vendor:      keilVendor(chip),
		Core:        chip.Core,
		FlashKB:     chip.FlashKB,
		RAMKB:       chip.RAMKB,
	}
	lowCore := strings.ToLower(chip.Core)
	l.IsCortexM = strings.Contains(lowCore, "cortex-m")
	l.CPUTag = keilCPUTag(chip.Core)
	if l.FlashKB <= 0 {
		l.FlashKB = 64
	}
	if l.RAMKB <= 0 {
		l.RAMKB = 20
	}
	if l.IsCortexM {
		l.StartupGNU = "Core/Startup/startup_gnu.s"
		l.StartupASM = "Core/Startup/startup_armasm.s"
		l.LinkerLD = "Core/Linker/generated_flash.ld"
		l.LinkerSCT = "Core/Linker/generated_flash.sct"
	}
	// Generated core sources first, in stable order.
	core := []string{}
	for _, f := range existing {
		if strings.HasPrefix(f.Path, "Core/Src/") && strings.HasSuffix(f.Path, ".c") {
			core = append(core, f.Path)
		}
	}
	sort.SliceStable(core, func(i, j int) bool {
		order := func(s string) int {
			switch {
			case strings.HasSuffix(s, "main.c"):
				return 0
			case strings.HasSuffix(s, "blocks.c"):
				return 1
			case strings.HasSuffix(s, "tile_platform.c"):
				return 2
			}
			return 3
		}
		if order(core[i]) != order(core[j]) {
			return order(core[i]) < order(core[j])
		}
		return core[i] < core[j]
	})
	l.Sources = append(l.Sources, core...)
	// Extra source files added in the "源码" tab must be compiled too — for
	// imported projects as well (path is relative to the TileMCU/ build root).
	extras := []string{}
	for rel := range p.ExtraSources {
		if strings.HasSuffix(strings.ToLower(rel), ".c") {
			clean, ok := safeRelPath(rel)
			if ok {
				if p.PreserveSourceTree {
					extras = append(extras, "../"+clean)
				} else {
					extras = append(extras, clean)
				}
			}
		}
	}
	sort.Strings(extras)
	l.Sources = append(l.Sources, extras...)

	// Folder-imported projects keep their original source tree as the source of
	// truth: every original .c file (except main.c, replaced by generated main)
	// is compiled as-is so file-scope globals/macros/includes are never lost.
	if p.PreserveSourceTree {
		orig := []string{}
		seenSrc := map[string]bool{}
		for _, s := range l.Sources {
			seenSrc[s] = true
		}
		selected := map[string]bool{}
		for _, s := range p.Settings.SelectedSources {
			if clean, ok := safeRelPath(s); ok && strings.HasSuffix(strings.ToLower(clean), ".c") {
				selected[clean] = true
			}
		}
		// If the imported IDE project lists its compiled source files, build only
		// those files; folders often contain alternative heap/port variants,
		// other-chip system files or example sources that must not be linked.
		useSelection := len(selected) > 0
		entryMain := importedEntryMainFiles(p)
		for rel := range p.ImportedFiles {
			clean, ok := safeRelPath(rel)
			if !ok || !strings.HasSuffix(strings.ToLower(clean), ".c") {
				continue
			}
			if useSelection && !selected[clean] {
				continue
			}
			base := strings.ToLower(filepath.Base(clean))
			if base == "main.c" || entryMain[clean] || strings.HasPrefix(clean, "TileMCU/") || strings.HasPrefix(clean, "extra/") {
				continue
			}
			low := strings.ToLower(clean)
			if strings.HasPrefix(low, "toolchain/") || strings.HasPrefix(low, "objects/") || strings.HasPrefix(low, "build/") {
				continue
			}
			src := "../" + clean
			if seenSrc[src] {
				continue
			}
			seenSrc[src] = true
			orig = append(orig, src)
		}
		sort.Strings(orig)
		l.Sources = append(l.Sources, orig...)
	}
	return l
}

// buildIncludePaths returns include directories relative to the generated
// TileMCU/ build root. For folder-imported projects the original project
// include paths (e.g. Source/pan312x) are prefixed with ../ because the
// preserved source tree lives at the export root.
func buildIncludePaths(p *Project) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(v string) {
		v = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(v, "\\", "/"), "./"))
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	if p != nil {
		for _, inc := range p.Settings.IncludePaths {
			clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(inc), "\\", "/"), "./")
			if p.PreserveSourceTree && clean != ".." && !strings.HasPrefix(clean, "Core/") && !strings.HasPrefix(clean, "drivers") && !strings.HasPrefix(clean, "../") {
				add("../" + clean)
			} else {
				add(clean)
			}
		}
		if p.PreserveSourceTree {
			// The imported project root itself may hold headers referenced by
			// original sources (e.g. stm32f10x_conf.h / stm32_eval.h).
			add("..")
			// Also make header directories alongside original sources resolvable
			// even when the Keil file did not list each one.
			for rel := range p.ImportedFiles {
				clean, ok := safeRelPath(rel)
				if !ok || !strings.HasSuffix(strings.ToLower(clean), ".h") {
					continue
				}
				dir := filepath.ToSlash(filepath.Dir(clean))
				if dir == "." || dir == "" {
					continue
				}
				if strings.HasPrefix(strings.ToLower(dir), "toolchain/") || strings.HasPrefix(clean, "TileMCU/") {
					continue
				}
				add("../" + dir)
			}
		}
		for rel := range p.ExtraSources {
			if !strings.HasSuffix(strings.ToLower(rel), ".c") && !strings.HasSuffix(strings.ToLower(rel), ".h") {
				continue
			}
			clean, ok := safeRelPath(rel)
			if !ok {
				continue
			}
			dir := filepath.ToSlash(filepath.Dir(clean))
			if dir == "." || dir == "" {
				continue
			}
			if p.PreserveSourceTree {
				add("../" + dir)
			} else {
				add(dir)
			}
		}
	}
	add("Core/Inc")
	add("drivers")
	return out
}

func keilDeviceName(chip *ChipSpec) string {
	if chip == nil {
		return "STM32F103C8"
	}
	n := chip.Name
	upper := strings.ToUpper(n)
	if (strings.HasPrefix(upper, "STM32") || strings.HasPrefix(upper, "GD32")) && len(n) > 9 {
		// STM32F103C8T6 / GD32F103C8T6 -> drop package suffix (-T6)
		return n[:len(n)-2]
	}
	return n
}

func keilVendor(chip *ChipSpec) string {
	if chip == nil {
		return "STMicroelectronics"
	}
	v := strings.ToLower(chip.Vendor)
	switch {
	case strings.Contains(v, "st"), strings.Contains(strings.ToLower(chip.Name), "stm32"):
		return "STMicroelectronics"
	case strings.Contains(v, "gigadevice"), strings.Contains(strings.ToLower(chip.Name), "gd32"):
		return "GigaDevice"
	case strings.Contains(v, "espressif"), strings.Contains(strings.ToLower(chip.Name), "esp"):
		return "Espressif Systems"
	case strings.Contains(v, "asr"), strings.Contains(strings.ToLower(chip.Name), "asr"):
		return "ASR Microelectronics"
	case strings.Contains(v, "telink"), strings.Contains(strings.ToLower(chip.Name), "tl"):
		return "Telink Semiconductor"
	case strings.Contains(v, "stc"):
		return "STC"
	}
	return chip.Vendor
}

func keilCPUTag(core string) string {
	c := strings.ToLower(strings.ReplaceAll(core, " ", ""))
	c = strings.TrimPrefix(c, "arm")
	switch {
	case strings.Contains(c, "cortex-m0plus") || strings.Contains(c, "cortex-m0+"):
		return "Cortex-M0+"
	case strings.Contains(c, "cortex-m0"):
		return "Cortex-M0"
	case strings.Contains(c, "cortex-m3"):
		return "Cortex-M3"
	case strings.Contains(c, "cortex-m4"):
		return "Cortex-M4"
	case strings.Contains(c, "cortex-m7"):
		return "Cortex-M7"
	case strings.Contains(c, "cortex-m33"):
		return "Cortex-M33"
	case strings.Contains(c, "cortex-m23"):
		return "Cortex-M23"
	case strings.Contains(c, "cortex-m55"):
		return "Cortex-M55"
	}
	return "Cortex-M3"
}

func gccCPUFlag(core string) string {
	c := strings.ToLower(strings.ReplaceAll(core, " ", ""))
	c = strings.TrimPrefix(c, "arm")
	switch {
	case strings.Contains(c, "cortex-m0plus") || strings.Contains(c, "cortex-m0+"):
		return "cortex-m0plus"
	case strings.Contains(c, "cortex-m0"):
		return "cortex-m0"
	case strings.Contains(c, "cortex-m4"):
		return "cortex-m4"
	case strings.Contains(c, "cortex-m7"):
		return "cortex-m7"
	case strings.Contains(c, "cortex-m33"):
		return "cortex-m33"
	case strings.Contains(c, "cortex-m23"):
		return "cortex-m23"
	case strings.Contains(c, "cortex-m55"):
		return "cortex-m55"
	}
	return "cortex-m3"
}

// RenderPlatformFiles produces build-system files for the configured target
// platforms (keil / cmake / makefile / all).
func RenderPlatformFiles(p *Project, g *genCtx, existing []GeneratedFile) []GeneratedFile {
	p.EnsureSettings()
	l := platformLayoutFor(p, existing)
	out := []GeneratedFile{}
	emitted := map[string]bool{}
	add := func(path, content string) {
		clean, ok := safeRelPath(path)
		if !ok || emitted[clean] {
			return
		}
		emitted[clean] = true
		out = append(out, GeneratedFile{Path: clean, Content: content})
	}
	// Custom startup/linker files that came from an imported project live at the
	// export root, outside TileMCU/; copy them into the generated tree so the
	// exported project is self-contained.
	importedAsset := func(custom, destDir string) string {
		custom = strings.TrimSpace(custom)
		if custom == "" {
			return ""
		}
		clean, ok := safeRelPath(custom)
		if !ok {
			return custom
		}
		if content, exists := p.ImportedFiles[clean]; exists {
			dest := destDir + "/" + filepath.Base(clean)
			add(dest, content)
			return dest
		}
		return custom
	}

	needKeil := p.TargetEnabled("keil")
	needIAR := p.TargetEnabled("iar")
	needExtraGNU := extraTargetNeedsGNU(p)
	needGNU := p.TargetEnabled("cmake") || p.TargetEnabled("makefile") || p.TargetEnabled("stm32cubeide") || p.TargetEnabled("source") || needExtraGNU
	startupCustom := strings.TrimSpace(p.Settings.StartupFile)
	linkerCustom := strings.TrimSpace(p.Settings.LinkerScript)
	keilStartup := ""
	keilScatter := ""
	gnuStartup := ""
	gnuLinker := ""
	if l.IsCortexM {
		if needKeil {
			if startupCustom != "" {
				keilStartup = importedAsset(startupCustom, "Core/Startup")
				if keilStartup == l.StartupASM {
					add(l.StartupASM, keilStartupSource(l))
				}
			} else {
				keilStartup = l.StartupASM
				add(l.StartupASM, keilStartupSource(l))
			}
			if strings.HasSuffix(strings.ToLower(linkerCustom), ".sct") {
				keilScatter = importedAsset(linkerCustom, "Core/Linker")
			} else {
				keilScatter = l.LinkerSCT
				add(l.LinkerSCT, keilScatterFile(l))
			}
		}
		if needGNU {
			if startupCustom != "" {
				// GNU toolchains need GNU-syntax startup; always emit our own for
				// Cortex-M unless the user explicitly points at the GNU template.
				if strings.EqualFold(startupCustom, l.StartupGNU) {
					gnuStartup = l.StartupGNU
					add(l.StartupGNU, gnuStartupSource(l))
				} else if strings.Contains(strings.ToLower(filepath.Base(startupCustom)), "gnu") {
					gnuStartup = importedAsset(startupCustom, "Core/Startup")
					if gnuStartup == l.StartupGNU {
						add(l.StartupGNU, gnuStartupSource(l))
					}
				} else {
					gnuStartup = l.StartupGNU
					add(l.StartupGNU, gnuStartupSource(l))
				}
			} else {
				gnuStartup = l.StartupGNU
				add(l.StartupGNU, gnuStartupSource(l))
			}
			if strings.HasSuffix(strings.ToLower(linkerCustom), ".ld") {
				gnuLinker = importedAsset(linkerCustom, "Core/Linker")
				if gnuLinker == l.LinkerLD {
					add(l.LinkerLD, gnuLinkerScript(l))
				}
			} else {
				gnuLinker = l.LinkerLD
				add(l.LinkerLD, gnuLinkerScript(l))
			}
		}
	} else {
		if needKeil {
			keilStartup = importedAsset(startupCustom, "Core/Startup")
		}
		if needGNU {
			gnuStartup = importedAsset(startupCustom, "Core/Startup")
			gnuLinker = importedAsset(linkerCustom, "Core/Linker")
		}
	}
	if p.TargetEnabled("cmake") {
		add("CMakeLists.txt", cmakeListsFor(p, l, gnuStartup, gnuLinker))
		add("cmake/arm-none-eabi-gcc.cmake", toolchainGNU)
		add("cmake/armclang.cmake", toolchainArmclang)
		add("cmake/armcc5.cmake", toolchainArmcc5)
	}
	if p.TargetEnabled("makefile") || needExtraGNU {
		add("Makefile", makefileFor(p, l, gnuStartup, gnuLinker))
	}
	if p.TargetEnabled("stm32cubeide") && l.IsCortexM {
		for _, f := range cubeIDEProjectFiles(p, l, gnuLinker) {
			add(f.Path, f.Content)
		}
	}
	if needIAR && l.IsCortexM {
		for _, f := range iarProjectFiles(p, l, l.Sources) {
			add(f.Path, f.Content)
		}
	}
	if needKeil {
		// For a folder-imported non-Cortex-M Keil project (e.g. 8051/C51), the
		// original .uvproj is preserved and is the real toolchain project.
		// Generating an ARM MDK-ARM uvprojx for it would only produce a bogus
		// ARM target that fails to compile.
		origKeil := p.PreserveSourceTree && !l.IsCortexM && originalKeilProjectFile(p.ImportedFiles) != ""
		if !origKeil {
			uv := keilUVProjX(p, l, keilStartup, keilScatter)
			add("MDK-ARM/"+l.ProjectName+".uvprojx", uv)
			add("MDK-ARM/"+l.ProjectName+".uvoptx", keilUVOptX(p, l, keilStartup))
		}
	}
	return out
}

func gnuStartupSource(l platformLayout) string {
	cpu := gccCPUFlag(l.Core)
	handlers := []string{"NMI_Handler", "HardFault_Handler", "MemManage_Handler", "BusFault_Handler", "UsageFault_Handler", "SVC_Handler", "DebugMon_Handler", "PendSV_Handler", "SysTick_Handler"}
	irqs := []string{"WWDG_IRQHandler", "PVD_IRQHandler", "TAMPER_IRQHandler", "RTC_IRQHandler", "FLASH_IRQHandler", "RCC_IRQHandler", "EXTI0_IRQHandler", "EXTI1_IRQHandler", "EXTI2_IRQHandler", "EXTI3_IRQHandler", "EXTI4_IRQHandler", "DMA1_Channel1_IRQHandler", "DMA1_Channel2_IRQHandler", "DMA1_Channel3_IRQHandler", "DMA1_Channel4_IRQHandler", "DMA1_Channel5_IRQHandler", "DMA1_Channel6_IRQHandler", "DMA1_Channel7_IRQHandler", "ADC1_2_IRQHandler", "USB_HP_CAN1_TX_IRQHandler", "USB_LP_CAN1_RX0_IRQHandler", "CAN1_RX1_IRQHandler", "CAN1_SCE_IRQHandler", "EXTI9_5_IRQHandler", "TIM1_BRK_IRQHandler", "TIM1_UP_IRQHandler", "TIM1_TRG_COM_IRQHandler", "TIM1_CC_IRQHandler", "TIM2_IRQHandler", "TIM3_IRQHandler", "TIM4_IRQHandler", "I2C1_EV_IRQHandler", "I2C1_ER_IRQHandler", "I2C2_EV_IRQHandler", "I2C2_ER_IRQHandler", "SPI1_IRQHandler", "SPI2_IRQHandler", "USART1_IRQHandler", "USART2_IRQHandler", "USART3_IRQHandler", "EXTI15_10_IRQHandler", "RTC_Alarm_IRQHandler", "USBWakeUp_IRQHandler"}
	var b strings.Builder
	b.WriteString("/* TileMCU generated GNU startup for " + l.Device + " (Cortex-M) */\n")
	b.WriteString(".syntax unified\n")
	b.WriteString(".cpu " + cpu + "\n")
	b.WriteString(".thumb\n\n")
	b.WriteString(".global g_pfnVectors\n.global Reset_Handler\n\n")
	b.WriteString(".section .isr_vector,\"a\",%progbits\ng_pfnVectors:\n")
	b.WriteString("  .word _estack\n  .word Reset_Handler\n")
	b.WriteString("  .word NMI_Handler\n  .word HardFault_Handler\n  .word MemManage_Handler\n  .word BusFault_Handler\n  .word UsageFault_Handler\n")
	b.WriteString("  .word 0\n  .word 0\n  .word 0\n  .word 0\n")
	b.WriteString("  .word SVC_Handler\n  .word DebugMon_Handler\n  .word 0\n  .word PendSV_Handler\n  .word SysTick_Handler\n")
	for _, h := range irqs {
		b.WriteString("  .word " + h + "\n")
	}
	b.WriteString("\n.section .text.Reset_Handler\n.weak Reset_Handler\n.type Reset_Handler, %function\nReset_Handler:\n  ldr r0, =_estack\n  mov sp, r0\n  bl main\n  b .\n.size Reset_Handler, .-Reset_Handler\n\n")
	b.WriteString(".section .text.Default_Handler,\"ax\",%progbits\nDefault_Handler:\n  b Default_Handler\n")
	for _, h := range append(handlers, irqs...) {
		b.WriteString("\n.weak " + h + "\n.thumb_set " + h + ",Default_Handler\n")
	}
	return b.String()
}

// cortexMDefaultStackBytes picks the default main-stack reservation for
// generated Cortex-M projects. The generated OLED/BSP code at -O0 can use more
// than 1 KB of stack, so devices with enough RAM (>=16 KB) get a 2 KB stack;
// tiny-RAM parts keep the conservative 1 KB default.
func cortexMDefaultStackBytes(ramKB int) int {
	if ramKB >= 16 {
		return 0x800
	}
	return 0x400
}

var (
	armStartupStackRe = regexp.MustCompile(`(?im)^(\s*Stack_Size\s+EQU\s+)0x0*400\b`)
	gnuLinkerStackRe  = regexp.MustCompile(`(?im)(_Min_Stack_Size\s*=\s*)0x0*400\b`)
)

// tuneCortexMStartupStack raises ST/vendor ARM startup files copied from an SDK
// pack from their 1 KB default to the same 2 KB stack used by generated
// startups on devices with enough RAM.
func tuneCortexMStartupStack(content string, ramKB int) string {
	if cortexMDefaultStackBytes(ramKB) <= 0x400 {
		return content
	}
	return armStartupStackRe.ReplaceAllString(content, "${1}0x00000800")
}

// tuneGNULinkerStack keeps copied GCC linker scripts in sync with the raised
// default stack reservation.
func tuneGNULinkerStack(content string, ramKB int) string {
	if cortexMDefaultStackBytes(ramKB) <= 0x400 {
		return content
	}
	return gnuLinkerStackRe.ReplaceAllString(content, "${1}0x800")
}

func keilStartupSource(l platformLayout) string {
	handlers := []string{"NMI_Handler", "HardFault_Handler", "MemManage_Handler", "BusFault_Handler", "UsageFault_Handler", "SVC_Handler", "DebugMon_Handler", "PendSV_Handler", "SysTick_Handler"}
	irqs := []string{"WWDG_IRQHandler", "PVD_IRQHandler", "TAMPER_IRQHandler", "RTC_IRQHandler", "FLASH_IRQHandler", "RCC_IRQHandler", "EXTI0_IRQHandler", "EXTI1_IRQHandler", "EXTI2_IRQHandler", "EXTI3_IRQHandler", "EXTI4_IRQHandler", "DMA1_Channel1_IRQHandler", "DMA1_Channel2_IRQHandler", "DMA1_Channel3_IRQHandler", "DMA1_Channel4_IRQHandler", "DMA1_Channel5_IRQHandler", "DMA1_Channel6_IRQHandler", "DMA1_Channel7_IRQHandler", "ADC1_2_IRQHandler", "USB_HP_CAN1_TX_IRQHandler", "USB_LP_CAN1_RX0_IRQHandler", "CAN1_RX1_IRQHandler", "CAN1_SCE_IRQHandler", "EXTI9_5_IRQHandler", "TIM1_BRK_IRQHandler", "TIM1_UP_IRQHandler", "TIM1_TRG_COM_IRQHandler", "TIM1_CC_IRQHandler", "TIM2_IRQHandler", "TIM3_IRQHandler", "TIM4_IRQHandler", "I2C1_EV_IRQHandler", "I2C1_ER_IRQHandler", "I2C2_EV_IRQHandler", "I2C2_ER_IRQHandler", "SPI1_IRQHandler", "SPI2_IRQHandler", "USART1_IRQHandler", "USART2_IRQHandler", "USART3_IRQHandler", "EXTI15_10_IRQHandler", "RTC_Alarm_IRQHandler", "USBWakeUp_IRQHandler"}
	var b strings.Builder
	b.WriteString("; TileMCU generated ARMASM startup for " + l.Device + "\n")
	b.WriteString(fmt.Sprintf("Stack_Size      EQU     0x%08X\n\n", cortexMDefaultStackBytes(l.RAMKB)))
	b.WriteString("                AREA    STACK, NOINIT, READWRITE, ALIGN=3\nStack_Mem       SPACE   Stack_Size\n__initial_sp\n\n")
	b.WriteString("Heap_Size       EQU     0x00000200\n\n")
	b.WriteString("                AREA    HEAP, NOINIT, READWRITE, ALIGN=3\n__heap_base\nHeap_Mem        SPACE   Heap_Size\n__heap_limit\n\n")
	b.WriteString("                AREA    RESET, DATA, READONLY\n                EXPORT  __Vectors\n__Vectors       DCD     __initial_sp\n                DCD     Reset_Handler\n")
	b.WriteString("                DCD     NMI_Handler\n                DCD     HardFault_Handler\n                DCD     MemManage_Handler\n                DCD     BusFault_Handler\n                DCD     UsageFault_Handler\n")
	b.WriteString("                DCD     0\n                DCD     0\n                DCD     0\n                DCD     0\n")
	b.WriteString("                DCD     SVC_Handler\n                DCD     DebugMon_Handler\n                DCD     0\n                DCD     PendSV_Handler\n                DCD     SysTick_Handler\n")
	for _, h := range irqs {
		b.WriteString("                DCD     " + h + "\n")
	}
	b.WriteString("\n                AREA    |.text|, CODE, READONLY\n")
	b.WriteString("Reset_Handler   PROC\n                EXPORT  Reset_Handler             [WEAK]\n                IMPORT  __main\n                LDR     R0, =__main\n                BX      R0\n                ENDP\n")
	for _, h := range append(handlers, irqs...) {
		b.WriteString(h + " PROC\n                EXPORT  " + h + " [WEAK]\n                B       .\n                ENDP\n")
	}
	b.WriteString("\n                IF      :DEF:__MICROLIB\n                EXPORT  __initial_sp\n                EXPORT  __heap_base\n                EXPORT  __heap_limit\n                ELSE\n")
	b.WriteString("                IMPORT  __use_two_region_memory\n                EXPORT  __user_initial_stackheap\n")
	b.WriteString("__user_initial_stackheap\n                LDR     R0, =Heap_Mem\n                LDR     R1, =(Stack_Mem + Stack_Size)\n                LDR     R2, =(Heap_Mem + Heap_Size)\n                LDR     R3, =Stack_Mem\n                BX      LR\n                ALIGN\n                ENDIF\n")
	b.WriteString("                END\n")
	return b.String()
}

func gnuLinkerScript(l platformLayout) string {
	return fmt.Sprintf(`/* TileMCU generated GNU linker script for %s (%dKB Flash / %dKB RAM) */
ENTRY(Reset_Handler)

_estack = 0x20000000 + %dK;
_Min_Heap_Size = 0x200;
_Min_Stack_Size = 0x%X;

MEMORY
{
  FLASH (rx)  : ORIGIN = 0x08000000, LENGTH = %dK
  RAM   (xrw) : ORIGIN = 0x20000000, LENGTH = %dK
}

SECTIONS
{
  .isr_vector :
  {
    . = ALIGN(4);
    KEEP(*(.isr_vector))
    . = ALIGN(4);
  } >FLASH

  .text :
  {
    . = ALIGN(4);
    *(.text)
    *(.text*)
    *(.rodata)
    *(.rodata*)
    . = ALIGN(4);
    _etext = .;
  } >FLASH

  _sidata = LOADADDR(.data);
  .data :
  {
    . = ALIGN(4);
    _sdata = .;
    *(.data)
    *(.data*)
    . = ALIGN(4);
    _edata = .;
  } >RAM AT> FLASH

  .bss :
  {
    . = ALIGN(4);
    _sbss = .;
    *(.bss)
    *(.bss*)
    *(COMMON)
    . = ALIGN(4);
    _ebss = .;
  } >RAM

  ._user_heap_stack :
  {
    . = ALIGN(8);
    PROVIDE(end = .);
    PROVIDE(_end = .);
    . = . + _Min_Heap_Size;
    . = . + _Min_Stack_Size;
    . = ALIGN(8);
  } >RAM
}
`, l.Device, l.FlashKB, l.RAMKB, l.RAMKB, cortexMDefaultStackBytes(l.RAMKB), l.FlashKB, l.RAMKB)
}

func keilScatterFile(l platformLayout) string {
	return fmt.Sprintf(`; TileMCU generated Keil scatter file for %s
LR_IROM1 0x08000000 0x%08X  {    ; load region size_region
  ER_IROM1 0x08000000 0x%08X  {  ; load address = execution address
   *.o (RESET, +First)
   *(InRoot$$Sections)
   .ANY (+RO)
   .ANY (+XO)
  }
  RW_IRAM1 0x20000000 0x%08X  {  ; RW data
   .ANY (+RW +ZI)
  }
}
`, l.Device, l.FlashKB*1024, l.FlashKB*1024, l.RAMKB*1024)
}

const toolchainGNU = `# CMake toolchain: GNU Arm Embedded (arm-none-eabi-gcc)
set(CMAKE_SYSTEM_NAME Generic)
set(CMAKE_SYSTEM_PROCESSOR arm)
set(CMAKE_C_COMPILER arm-none-eabi-gcc)
set(CMAKE_ASM_COMPILER arm-none-eabi-gcc)
set(CMAKE_CXX_COMPILER arm-none-eabi-g++)
set(CMAKE_TRY_COMPILE_TARGET_TYPE STATIC_LIBRARY)
set(CMAKE_EXECUTABLE_SUFFIX ".elf")
`

const toolchainArmclang = `# CMake toolchain: Arm Compiler 6 (armclang)
set(CMAKE_SYSTEM_NAME Generic)
set(CMAKE_SYSTEM_PROCESSOR arm)
set(CMAKE_C_COMPILER armclang)
set(CMAKE_ASM_COMPILER armasm)
set(CMAKE_TRY_COMPILE_TARGET_TYPE STATIC_LIBRARY)
set(CMAKE_EXECUTABLE_SUFFIX ".axf")
`

const toolchainArmcc5 = `# CMake toolchain: Arm Compiler 5 (armcc)
# 说明：Keil MDK 工程已由平台适配层单独生成（MDK-ARM/*.uvprojx）；
# 如使用 CMake 交叉构建，建议在工程设置中切换到 armclang (ARMCC6) 或 GNU Arm GCC。
set(CMAKE_SYSTEM_NAME Generic)
set(CMAKE_SYSTEM_PROCESSOR arm)
set(CMAKE_C_COMPILER armcc)
set(CMAKE_ASM_COMPILER armasm)
set(CMAKE_TRY_COMPILE_TARGET_TYPE STATIC_LIBRARY)
set(CMAKE_EXECUTABLE_SUFFIX ".axf")
`

func cFlagList(p *Project, l platformLayout) []string {
	s := p.Settings
	flags := []string{}
	if l.IsCortexM && s.Toolchain != "armcc6" && s.Toolchain != "armcc5" {
		flags = append(flags, "-mcpu="+gccCPUFlag(l.Core), "-mthumb", "-ffunction-sections", "-fdata-sections")
		if s.FloatABI != "soft" {
			flags = append(flags, "-mfloat-abi="+s.FloatABI)
		}
	}
	flags = append(flags, "-std="+s.CStandard, gccOptFlag(s.OptLevel), "-Wall", "-Wextra")
	return flags
}

// gccOptFlag maps size-optimization levels that GCC targets do not accept
// (armclang's -Oz) onto GCC's -Os equivalent.
func gccOptFlag(opt string) string {
	if strings.TrimSpace(opt) == "-Oz" {
		return "-Os"
	}
	return opt
}

// openOCDTargetCfg maps the selected chip to its OpenOCD target script instead
// of hardcoding target/stm32f1x.cfg for every Cortex-M part.
func openOCDTargetCfg(device string) string {
	d := strings.ToLower(strings.TrimSpace(device))
	prefixes := []string{
		"stm32f0", "stm32f1", "stm32f2", "stm32f3", "stm32f4", "stm32f7",
		"stm32l0", "stm32l1", "stm32l4", "stm32l5", "stm32g0", "stm32g4",
		"stm32h7", "stm32wb", "stm32wl", "stm32u5", "stm32c0", "stm32c5",
		"stm32n6", "gd32f1", "gd32f3", "gd32f4",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(d, p) {
			return "target/" + p + "x.cfg"
		}
	}
	return ""
}

func makefileFor(p *Project, l platformLayout, startupGNU, linkerLD string) string {
	s := p.Settings
	flags := cFlagList(p, l)
	defines := []string{}
	for _, d := range s.Defines {
		defines = append(defines, "-D"+d)
	}
	imports := buildIncludePaths(p)
	includes := []string{}
	for _, inc := range imports {
		includes = append(includes, "-I"+inc)
	}
	cc := "arm-none-eabi-gcc"
	sim := "gcc"
	if s.Toolchain == "armcc6" {
		cc = "armclang"
	} else if s.Toolchain == "armcc5" {
		cc = "armcc"
	}
	src := strings.Join(l.Sources, " ")
	asm := ""
	if startupGNU != "" && strings.HasSuffix(strings.ToLower(startupGNU), ".s") && !strings.Contains(strings.ToLower(startupGNU), ".sct") {
		asm = startupGNU
	}
	ldflags := ""
	if linkerLD != "" && strings.HasSuffix(strings.ToLower(linkerLD), ".ld") {
		ldflags = "-T " + linkerLD + " -Wl,--gc-sections -nostartfiles"
	}
	libs := []string{}
	for _, lib := range s.Libraries {
		if strings.EqualFold(lib, "cmsis") {
			continue
		}
		libs = append(libs, lib)
	}
	var b strings.Builder
	b.WriteString("# TileMCU generated project - bare-metal GNU Arm GCC Makefile\n")
	b.WriteString("# Platform: " + s.TargetPlatform + " | Toolchain: " + cc + " | Chip: " + l.Device + "\n")
	b.WriteString("PROJECT := " + l.ProjectName + "\n")
	b.WriteString("CC ?= " + cc + "\n")
	b.WriteString("SIM_CC ?= " + sim + "\n")
	b.WriteString("BUILD_DIR := build\n")
	b.WriteString("CFLAGS ?= " + strings.Join(flags, " ") + "\n")
	b.WriteString("DEFINES := " + strings.Join(defines, " ") + "\n")
	b.WriteString("INCLUDES := " + strings.Join(includes, " ") + "\n")
	b.WriteString("SRC := " + src + "\n")
	if asm != "" {
		b.WriteString("ASM_SRC := " + asm + "\n")
	}
	b.WriteString("LDFLAGS := " + ldflags + " " + strings.Join(libs, " ") + "\n")
	b.WriteString("\n.PHONY: all sim run clean flash\n")
	b.WriteString("all: $(BUILD_DIR)/$(PROJECT).elf\n\n")
	b.WriteString("$(BUILD_DIR)/$(PROJECT).elf: $(SRC) $(ASM_SRC)\n")
	b.WriteString("\t@mkdir -p $(BUILD_DIR)\n")
	b.WriteString("\t$(CC) $(CFLAGS) $(DEFINES) $(INCLUDES) $(SRC) $(ASM_SRC) $(LDFLAGS) -o $@\n\n")
	b.WriteString("# Host simulation build (no startup/linker script, uses tile_platform.c)\n")
	b.WriteString("sim:\n\t@mkdir -p $(BUILD_DIR)\n\t$(SIM_CC) -std=" + s.CStandard + " -Wall -Wextra " + strings.Join(includes, " ") + " $(SRC) -o $(BUILD_DIR)/$(PROJECT)_sim\n\n")
	b.WriteString("run: sim\n\t./$(BUILD_DIR)/$(PROJECT)_sim\n\n")
	targetCfg := openOCDTargetCfg(l.Device)
	if targetCfg != "" {
		b.WriteString("TARGET_CFG ?= " + targetCfg + "\n")
	} else {
		b.WriteString("TARGET_CFG ?=\n")
	}
	b.WriteString("flash: $(BUILD_DIR)/$(PROJECT).elf\n\t@test -n \"$(TARGET_CFG)\" || { echo \"请设置 TARGET_CFG 为对应芯片的 OpenOCD target 配置\"; exit 1; }\n\topenocd -f interface/stlink.cfg -f $(TARGET_CFG) -c \"program $< verify reset exit\"\n\n")
	b.WriteString("clean:\n\trm -rf $(BUILD_DIR)\n")
	return b.String()
}

func cmakeListsFor(p *Project, l platformLayout, startupGNU, linkerLD string) string {
	s := p.Settings
	toolchainFile := "arm-none-eabi-gcc.cmake"
	if s.Toolchain == "armcc6" {
		toolchainFile = "armclang.cmake"
	} else if s.Toolchain == "armcc5" {
		toolchainFile = "armcc5.cmake"
	}
	srcList := []string{}
	for _, f := range l.Sources {
		srcList = append(srcList, "    "+f)
	}
	if startupGNU != "" {
		srcList = append(srcList, "    ${CMAKE_CURRENT_SOURCE_DIR}/"+startupGNU)
	}
	defs := []string{}
	for _, d := range s.Defines {
		defs = append(defs, d)
	}
	incs := buildIncludePaths(p)
	flags := cFlagList(p, l)
	extraLink := ""
	if linkerLD != "" && strings.HasSuffix(strings.ToLower(linkerLD), ".ld") {
		extraLink = "    target_link_options(${PROJECT_NAME} PRIVATE -T ${CMAKE_CURRENT_SOURCE_DIR}/" + linkerLD + " -Wl,--gc-sections -nostartfiles)"
	}
	var b strings.Builder
	b.WriteString("# TileMCU generated project (CMake adapter)\n")
	b.WriteString("cmake_minimum_required(VERSION 3.16)\n")
	b.WriteString("# Target platform: " + s.TargetPlatform + " | Toolchain: " + s.Toolchain + "\n")
	b.WriteString("if(NOT DEFINED CMAKE_TOOLCHAIN_FILE AND NOT DEFINED TILEMCU_HOST_BUILD)\n")
	b.WriteString("    set(CMAKE_TOOLCHAIN_FILE ${CMAKE_CURRENT_SOURCE_DIR}/cmake/" + toolchainFile + ")\nendif()\n")
	b.WriteString("project(" + l.ProjectName + " C ASM)\n")
	b.WriteString("set(CMAKE_C_STANDARD 11)\nset(CMAKE_C_STANDARD_REQUIRED ON)\n\n")
	b.WriteString("set(TILEMCU_SOURCES\n" + strings.Join(srcList, "\n") + "\n)\n\n")
	b.WriteString("add_executable(${PROJECT_NAME} ${TILEMCU_SOURCES})\n")
	b.WriteString("target_compile_options(${PROJECT_NAME} PRIVATE " + strings.Join(flags, " ") + ")\n")
	if len(defs) > 0 {
		b.WriteString("target_compile_definitions(${PROJECT_NAME} PRIVATE " + strings.Join(defs, " ") + ")\n")
	}
	b.WriteString("target_include_directories(${PROJECT_NAME} PRIVATE " + strings.Join(incs, " ") + ")\n")
	if extraLink != "" {
		b.WriteString(extraLink + "\n")
	}
	b.WriteString("\n# Host simulation executable for quick logic verification (cmake -DTILEMCU_HOST_BUILD=ON)\n")
	b.WriteString("option(TILEMCU_HOST_BUILD \"Build host simulation target\" OFF)\n")
	simSources := []string{"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c"}
	for _, s := range l.Sources {
		if strings.HasSuffix(s, "tile_key.c") || strings.HasSuffix(s, "tile_vision.c") || strings.HasSuffix(s, "tile_tds.c") || strings.HasSuffix(s, "tile_tjc.c") || strings.HasSuffix(s, "tile_rf24.c") {
			simSources = append(simSources, s)
		}
	}
	b.WriteString("if(TILEMCU_HOST_BUILD)\n")
	b.WriteString("    add_executable(${PROJECT_NAME}_sim " + strings.Join(simSources, " ") + ")\n")
	b.WriteString("    target_include_directories(${PROJECT_NAME}_sim PRIVATE " + strings.Join(incs, " ") + ")\nendif()\n")
	return b.String()
}

// keilOnChipMemoriesXML writes the Options-for-Target memory layout (IROM/IRAM
// and OCR regions). Without it Keil reports "no default Read/Write range
// selected" and cannot generate or locate a scatter description.
func keilOnChipMemoriesXML(l platformLayout) string {
	flashKB, ramKB := l.FlashKB, l.RAMKB
	if flashKB <= 0 {
		flashKB = 64
	}
	if ramKB <= 0 {
		ramKB = 20
	}
	flash := fmt.Sprintf("0x%X", flashKB*1024)
	ram := fmt.Sprintf("0x%X", ramKB*1024)
	zero := func(tag string, typ int) string {
		return fmt.Sprintf("              <%s>\n                <Type>%d</Type>\n                <StartAddress>0x0</StartAddress>\n                <Size>0x0</Size>\n              </%s>\n", tag, typ, tag)
	}
	var b strings.Builder
	b.WriteString("            <OnChipMemories>\n")
	for i := 1; i <= 6; i++ {
		b.WriteString(zero(fmt.Sprintf("Ocm%d", i), 0))
	}
	b.WriteString(fmt.Sprintf("              <IRAM>\n                <Type>0</Type>\n                <StartAddress>0x20000000</StartAddress>\n                <Size>%s</Size>\n              </IRAM>\n", ram))
	b.WriteString(fmt.Sprintf("              <IROM>\n                <Type>1</Type>\n                <StartAddress>0x8000000</StartAddress>\n                <Size>%s</Size>\n              </IROM>\n", flash))
	b.WriteString(zero("XRAM", 0))
	for _, tag := range []string{"OCR_RVCT1", "OCR_RVCT2", "OCR_RVCT3"} {
		b.WriteString(zero(tag, 1))
	}
	b.WriteString(fmt.Sprintf("              <OCR_RVCT4>\n                <Type>1</Type>\n                <StartAddress>0x8000000</StartAddress>\n                <Size>%s</Size>\n              </OCR_RVCT4>\n", flash))
	b.WriteString(zero("OCR_RVCT5", 1))
	for _, tag := range []string{"OCR_RVCT6", "OCR_RVCT7", "OCR_RVCT8"} {
		b.WriteString(zero(tag, 0))
	}
	b.WriteString(fmt.Sprintf("              <OCR_RVCT9>\n                <Type>0</Type>\n                <StartAddress>0x20000000</StartAddress>\n                <Size>%s</Size>\n              </OCR_RVCT9>\n", ram))
	b.WriteString(zero("OCR_RVCT10", 0))
	b.WriteString("            </OnChipMemories>\n")
	return b.String()
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;")
	return r.Replace(s)
}

func keilCompilePath(rel string) string {
	return "..\\" + strings.ReplaceAll(strings.TrimPrefix(rel, "./"), "/", "\\")
}
