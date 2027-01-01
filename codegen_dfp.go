//go:build !js || codegen_worker

package main

import (
	"path/filepath"
	"sort"
	"strings"
)

func dfpIsCortexM(core string) bool {
	return strings.Contains(strings.ToLower(core), "cortex-m")
}

func dfpPackFileWanted(rel string) bool {
	low := strings.ToLower(rel)
	for _, ext := range []string{".h", ".c", ".s", ".inc", ".ld", ".sct", ".icf", ".pdsc"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return (strings.Contains(low, "license") || strings.Contains(low, "readme")) &&
		(strings.HasSuffix(low, ".txt") || strings.HasSuffix(low, ".md"))
}

// dfpCopyPack copies the real vendor device-support files from a harvested
// CMSIS-Pack DFP into the generated project under SDK/<pack-id>/. In the
// browser build the pack archive is downloaded on demand and read from memory.
func dfpCopyPack(pack *SDKPack) ([]GeneratedFile, error) {
	return dfpCopyPackOpts(pack, true)
}

func dfpCopyPackOpts(pack *SDKPack, allowPackFetch bool) ([]GeneratedFile, error) {
	out := []GeneratedFile{}
	if pack == nil || pack.ID == cmsisGeneratedPackID || sdkPackUsesSynthesizedSupport(pack) {
		return out, nil
	}
	if sdkPackIsVirtual(pack) && !allowPackFetch && !virtualSDKPackLoaded(pack.ID) {
		return out, nil
	}
	entries, err := sdkPackListFilesOpts(pack, allowPackFetch)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		rel := e.Rel
		if rel == "manifest.json" || !dfpPackFileWanted(rel) {
			continue
		}
		data, err := sdkPackReadFileOpts(pack, rel, allowPackFetch)
		if err != nil {
			return nil, err
		}
		out = append(out, GeneratedFile{Path: "SDK/" + pack.ID + "/" + rel, Content: string(data)})
	}
	return out, nil
}

func dfpCollectCMSISFilesFromPackOpts(pack *SDKPack, allowPackFetch bool) []GeneratedFile {
	out := []GeneratedFile{}
	if pack == nil || pack.ID == cmsisGeneratedPackID || sdkPackUsesSynthesizedSupport(pack) {
		return out
	}
	if sdkPackIsVirtual(pack) && !allowPackFetch && !virtualSDKPackLoaded(pack.ID) {
		return out
	}
	entries, err := sdkPackListFilesOpts(pack, allowPackFetch)
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, root := range []string{"Drivers/CMSIS/Include/", "CMSIS/Include/"} {
		for _, e := range entries {
			rel := e.Rel
			if !strings.HasPrefix(rel, root) {
				continue
			}
			name := rel[len(root):]
			if name == "" || strings.Contains(name, "/") || !strings.HasSuffix(strings.ToLower(name), ".h") || seen[name] {
				continue
			}
			data, err := sdkPackReadFileOpts(pack, rel, allowPackFetch)
			if err != nil {
				continue
			}
			seen[name] = true
			out = append(out, GeneratedFile{Path: "CMSIS/Include/" + name, Content: string(data)})
		}
	}
	return out
}

func dfpCMSISFilesForOpts(pack *SDKPack, allowPackFetch bool) []GeneratedFile {
	if pack != nil && pack.ID != cmsisGeneratedPackID {
		if out := dfpCollectCMSISFilesFromPackOpts(pack, allowPackFetch); len(out) > 0 {
			return out
		}
	}
	return dfpCMSISFilesOpts(allowPackFetch)
}

func dfpCMSISFilesFor(pack *SDKPack) []GeneratedFile {
	return dfpCMSISFilesForOpts(pack, true)
}

func dfpCMSISFiles() []GeneratedFile {
	return dfpCMSISFilesOpts(true)
}

func dfpCMSISFilesOpts(allowPackFetch bool) []GeneratedFile {
	if isBrowserRuntime() {
		core := &SDKPack{ID: cmsisCorePackID, Name: "ARM CMSIS"}
		return dfpCollectCMSISFilesFromPackOpts(core, allowPackFetch)
	}
	for _, pack := range LoadSDKPacks() {
		if out := dfpCollectCMSISFilesFromPackOpts(pack, allowPackFetch); len(out) > 0 {
			return out
		}
	}
	return []GeneratedFile{}
}

func fixDFPMainSource(src string) string {
	src = renamePortableSymbols(src)
	if !strings.Contains(src, "bsp_vendor.h") {
		lines := strings.Split(src, "\n")
		insert := -1
		for i, ln := range lines {
			if strings.HasPrefix(strings.TrimSpace(ln), "#include") {
				insert = i + 1
				break
			}
		}
		if insert >= 0 {
			lines = append(lines[:insert], append([]string{"#include \"bsp_vendor.h\""}, lines[insert:]...)...)
			src = strings.Join(lines, "\n")
		} else {
			src = "#include \"bsp_vendor.h\"\n" + src
		}
	}
	return src
}

func fixDFPBSPHeader(s string) string {
	neu := "/* bsp_hal.h - CMSIS 板级支持层接口 */"
	if i := strings.Index(s, "*/"); i > 0 && strings.HasPrefix(s, "/*") {
		return neu + s[i+2:]
	}
	return s
}

func dfpReadme(p *Project, l platformLayout, pack *SDKPack, targetKey string, target SDKTarget, gccStartup, linkerPath string) string {
	var b strings.Builder
	b.WriteString("# " + p.Name + "\n\n")
	b.WriteString("目标芯片：**" + l.Device + "**（" + l.Vendor + "），当前导出目标：**" + ExportTargetLabel(effectiveExportTargetKey(p)) + "**\n\n")
	if pack.ID == cmsisGeneratedPackID || (pack != nil && strings.EqualFold(pack.HalFamily, "cmsis-catalog")) {
		b.WriteString("工程采用 ARM CMSIS 标准设备接口与 Cortex-M 启动层，可直接编译生成固件。\n\n")
		b.WriteString("- 设备层：`Core/Inc/device.h`、`Core/Src/system_device.c`\n")
		b.WriteString("- CMSIS 内核头文件：`CMSIS/Include/`\n")
		b.WriteString("- 启动文件：" + gccStartup + "（GNU） / EWARM/startup_*.s（IAR）\n")
		b.WriteString("- 链接脚本：" + linkerPath + "（GNU） / EWARM/" + l.ProjectName + ".icf（IAR）\n")
		b.WriteString("- 板级支持层：`Core/Src/bsp_cmsis.c`，外设寄存器操作通过 `bsp_hw_*` 钩子实现。\n\n")
		b.WriteString("## 构建\n\n```bash\nmake -j      # GNU Arm GCC\n```\n\n或使用 Keil MDK 打开 `MDK-ARM/" + l.ProjectName + ".uvprojx`，IAR EWARM 打开 `EWARM/" + l.ProjectName + ".eww`，STM32CubeIDE 打开根目录 `.project`。\n")
		return b.String()
	}
	b.WriteString("厂商设备支持包：**" + pack.Name + "**，设备宏 `" + targetKey + "`。\n\n")
	b.WriteString("工程已包含厂商官方设备头文件、系统初始化源码、启动文件与厂商驱动库，全部位于 `SDK/" + pack.ID + "/`，不使用主机仿真平台层。\n\n")
	b.WriteString("- 设备头文件：" + target.Header + "\n")
	if target.Defines != "" {
		b.WriteString("- 厂商预定义宏：" + target.Defines + "\n")
	}
	b.WriteString("- CMSIS 内核头文件：`CMSIS/Include/`\n")
	b.WriteString("- 启动文件：" + gccStartup + "（GNU） / EWARM/startup_*.s（IAR）\n")
	b.WriteString("- 链接脚本：" + linkerPath + "（GNU） / EWARM/" + l.ProjectName + ".icf（IAR）\n")
	b.WriteString("- 板级支持层：`Core/Src/bsp_cmsis.c`，外设引脚映射可通过覆盖 `bsp_hw_*` 弱函数实现。\n\n")
	b.WriteString("## 构建\n\n")
	b.WriteString("```bash\nmake -j      # GNU Arm GCC\n```\n\n")
	b.WriteString("或使用 Keil MDK 打开 `MDK-ARM/" + l.ProjectName + ".uvprojx`，IAR EWARM 打开 `EWARM/" + l.ProjectName + ".eww`，STM32CubeIDE 打开根目录 `.project`（Eclipse 工程）；导出目标为「仅源码」时不含任何 IDE 工程文件。\n")
	return b.String()
}

// applyDFPSDKProject builds a generated project backed by a real vendor
// CMSIS-Pack DFP (device header + system source + startup vectors + drivers).
func applyDFPSDKProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget) *GeneratedProject {
	return applyDFPSDKProjectOpts(p, base, pack, targetKey, target, true)
}

func applyDFPSDKProjectOpts(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget, allowPackFetch bool) *GeneratedProject {
	chip := ChipByName(p.Chip)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	layout := platformLayoutFor(p, base.Files)
	layout.RealSDK = true
	layout.Chip = chip
	layout.Device = targetKey
	if target.Device != "" {
		layout.Device = target.Device
	}
	layout.Vendor = keilVendor(chip)
	layout.Core = chip.Core
	if target.Core != "" {
		layout.Core = target.Core
	}
	layout.IsCortexM = dfpIsCortexM(layout.Core)
	if target.FlashKB > 0 {
		layout.FlashKB = target.FlashKB
	}
	if target.RAMKB > 0 {
		layout.RAMKB = target.RAMKB
	}
	if layout.FlashKB <= 0 {
		layout.FlashKB = 64
	}
	if layout.RAMKB <= 0 {
		layout.RAMKB = 20
	}
	layout.CPUTag = keilCPUTag(layout.Core)
	layout.SDKName = pack.Name
	layout.DeviceMacro = targetKey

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
			path == "Core/Src/tile_platform.c", path == "README.md", path == "blocks_schema.json":
			return true
		case strings.HasPrefix(path, "Core/Startup/"), strings.HasPrefix(path, "Core/Linker/"),
			strings.HasPrefix(path, "cmake/"), strings.HasPrefix(path, "MDK-ARM/"),
			strings.HasPrefix(path, "EWARM/"), path == ".project", path == ".cproject",
			strings.HasPrefix(path, ".settings/"), path == "Makefile", path == "CMakeLists.txt":
			return true
		}
		return false
	}

	origMain := ""
	for _, f := range base.Files {
		if strings.HasPrefix(f.Path, "SDK/") || strings.HasPrefix(f.Path, "CMSIS/") {
			continue
		}
		if skipPortable(f.Path) {
			continue
		}
		path := strings.ReplaceAll(f.Path, "tile_", "bsp_")
		if path == "Core/Src/main.c" {
			origMain = f.Content
			add(path, fixDFPMainSource(f.Content))
			continue
		}
		add(path, renamePortableSymbols(f.Content))
	}
	if !emitted["Core/Src/main.c"] {
		add("Core/Src/main.c", "#include \"bsp_vendor.h\"\n#include \"bsp_hal.h\"\nint main(void)\n{\n    bsp_platform_init();\n    while (1) { }\n}\n")
	}
	_ = origMain
	add("Core/Inc/bsp_hal.h", fixDFPBSPHeader(renamePortableSymbols(lazyChunkString(lazyAssetKindCodegenTemplates, "tileHalHeader"))))
	add("Core/Inc/bsp_model_ids.h", renamePortableSymbols(mustBaseFile(base, "Core/Inc/tile_model_ids.h")))
	add("Core/Inc/bsp_app_config.h", renamePortableSymbols(mustBaseFile(base, "Core/Inc/tile_app_config.h")))
	vendorHdr := "#ifndef BSP_VENDOR_H\n#define BSP_VENDOR_H\n/* Official vendor device header from " + pack.Name + " */\n"
	if pack.ID == cmsisGeneratedPackID || target.Header == "device.h" || (pack != nil && strings.EqualFold(pack.HalFamily, "cmsis-catalog")) {
		vendorHdr += "#include \"device.h\"\n"
	} else if strings.TrimSpace(target.Header) != "" {
		vendorHdr += "#include \"" + filepath.Base(target.Header) + "\"\n"
	} else if strings.EqualFold(strings.TrimSpace(pack.Vendor), "NXP") || strings.HasPrefix(strings.ToLower(pack.ID), "nxp-") {
		// NXP MCUXpresso DFP 的 manifest 未记录 target.Header；统一由
		// fsl_device_registers.h 引入具体型号寄存器头与 CMSIS core 头。
		vendorHdr += "#include \"fsl_device_registers.h\"\n"
	}
	vendorHdr += "#endif\n"
	add("Core/Inc/bsp_vendor.h", vendorHdr)
	if pack.ID == cmsisGeneratedPackID || target.Header == "device.h" || (pack != nil && strings.EqualFold(pack.HalFamily, "cmsis-catalog")) {
		add("Core/Inc/device.h", cmsisGeneratedDeviceHeader(layout.CPUTag))
		add("Core/Src/system_device.c", cmsisGeneratedSystemSource)
	}
	add("Core/Inc/RTE_Components.h", "#ifndef RTE_COMPONENTS_H\n#define RTE_COMPONENTS_H\n/* CMSIS-Pack RTE component selection (all standard peripherals enabled) */\n#define RTE_DEVICE_STDPERIPHERALS_ADC\n#define RTE_DEVICE_STDPERIPH_ADC\n#define RTE_DEVICE_STDPERIPHERALS_BKP\n#define RTE_DEVICE_STDPERIPH_BKP\n#define RTE_DEVICE_STDPERIPHERALS_CAN\n#define RTE_DEVICE_STDPERIPH_CAN\n#define RTE_DEVICE_STDPERIPHERALS_CRC\n#define RTE_DEVICE_STDPERIPH_CRC\n#define RTE_DEVICE_STDPERIPH_DAC\n#define RTE_DEVICE_STDPERIPH_DMA\n#define RTE_DEVICE_STDPERIPHERALS_DMA\n#define RTE_DEVICE_STDPERIPH_EXTI\n#define RTE_DEVICE_STDPERIPHERALS_EXTI\n#define RTE_DEVICE_STDPERIPH_FLASH\n#define RTE_DEVICE_STDPERIPH_GPIO\n#define RTE_DEVICE_STDPERIPHERALS_GPIO\n#define RTE_DEVICE_STDPERIPH_I2C\n#define RTE_DEVICE_STDPERIPHERALS_I2C\n#define RTE_DEVICE_STDPERIPH_IWDG\n#define RTE_DEVICE_STDPERIPH_PWR\n#define RTE_DEVICE_STDPERIPH_RCC\n#define RTE_DEVICE_STDPERIPH_RTC\n#define RTE_DEVICE_STDPERIPHERALS_RTC\n#define RTE_DEVICE_STDPERIPH_SPI\n#define RTE_DEVICE_STDPERIPHERALS_SPI\n#define RTE_DEVICE_STDPERIPH_TIM\n#define RTE_DEVICE_STDPERIPH_TIMER\n#define RTE_DEVICE_STDPERIPHERALS_TIMER\n#define RTE_DEVICE_STDPERIPH_USART\n#define RTE_DEVICE_STDPERIPHERALS_USART\n#define RTE_DEVICE_STDPERIPH_WWDG\n#define RTE_DEVICE_STDPERIPH_RCU\n#define RTE_DEVICE_STDPERIPHERALS_RCU\n#define RTE_DEVICE_STDPERIPH_FMC\n#define RTE_DEVICE_STDPERIPH_PMU\n#define RTE_DEVICE_STDPERIPH_MISC\n#define RTE_DEVICE_STDPERIPH_DBG\n#define RTE_DEVICE_STDPERIPH_ENET\n#define RTE_DEVICE_STDPERIPH_EXMC\n#define RTE_DEVICE_STDPERIPH_SDIO\n#define RTE_DEVICE_STDPERIPHERALS_FWDGT\n#define RTE_DEVICE_STDPERIPHERALS_WWDGT\n#define RTE_DEVICE_STDPERIPH_LCD\n#endif\n")
	add("Core/Src/bsp_cmsis.c", bspCMSISSource)
	add("Core/Src/syscalls_gcc.c", lazyChunkString(lazyAssetKindCodegenTemplates, "realGCCSyscallsSource"))

	sdkFiles, err := dfpCopyPackOpts(pack, allowPackFetch)
	if err != nil {
		if isBrowserRuntime() || sdkPackIsVirtual(pack) {
			fallback := applyCMSISFallbackProjectOpts(p, base, chip, allowPackFetch)
			fallback.Warnings = []string{"芯片支持包加载失败，已回退到 ARM CMSIS 标准工程：" + err.Error()}
			return fallback
		}
		base.Warnings = append([]string{"厂商 SDK 导出失败：" + err.Error()}, base.Warnings...)
		return base
	}
	for _, f := range sdkFiles {
		add(f.Path, f.Content)
	}
	for _, f := range dfpCMSISFilesForOpts(pack, allowPackFetch) {
		add(f.Path, f.Content)
	}

	// Startup files.
	gccStartup := "Core/Startup/gcc/startup_generic.s"
	if strings.TrimSpace(target.GCCStartup) != "" {
		if data, err := sdkPackReadFileOpts(pack, target.GCCStartup, allowPackFetch); err == nil {
			gccStartup = "Core/Startup/gcc/" + filepath.Base(target.GCCStartup)
			add(gccStartup, string(data))
		}
	}
	if !emitted[gccStartup] {
		add(gccStartup, gnuStartupSource(layout))
	}
	armStartup := "Core/Startup/arm/startup_generic.s"
	if strings.TrimSpace(target.ARMStartup) != "" {
		if data, err := sdkPackReadFileOpts(pack, target.ARMStartup, allowPackFetch); err == nil {
			armStartup = "Core/Startup/arm/" + filepath.Base(target.ARMStartup)
			add(armStartup, tuneCortexMStartupStack(string(data), layout.RAMKB))
		}
	}
	if !emitted[armStartup] {
		add(armStartup, keilStartupSource(layout))
	}
	linkerPath := "Core/Linker/generated_flash.ld"
	if strings.TrimSpace(target.Linker) != "" {
		if data, err := sdkPackReadFileOpts(pack, target.Linker, allowPackFetch); err == nil {
			linkerPath = "Core/Linker/" + filepath.Base(target.Linker)
			add(linkerPath, tuneGNULinkerStack(string(data), layout.RAMKB))
		}
	}
	if !emitted[linkerPath] {
		add(linkerPath, gnuLinkerScript(layout))
	}
	scatterPath := "Core/Linker/generated_flash.sct"
	add(scatterPath, keilScatterFile(layout))

	// Defines.
	defines := []string{}
	seenDef := map[string]bool{}
	addDef := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" || seenDef[strings.ToUpper(d)] {
			return
		}
		seenDef[strings.ToUpper(d)] = true
		defines = append(defines, d)
	}
	for _, d := range strings.Fields(target.Defines) {
		addDef(d)
	}
	for _, d := range p.Settings.Defines {
		addDef(d)
	}
	if strings.EqualFold(strings.TrimSpace(pack.Vendor), "NXP") || strings.HasPrefix(strings.ToLower(pack.ID), "nxp-") {
		// NXP MCUXpresso device headers select the exact part through CPU_<型号>.
		addDef("CPU_" + chip.Name)
	}

	// Include directories.
	includes := []string{"Core/Inc", "CMSIS/Include"}
	for _, inc := range pack.IncludeDirs {
		inc = strings.Trim(strings.ReplaceAll(inc, "\\", "/"), "/")
		if inc == "" {
			continue
		}
		includes = append(includes, "SDK/"+pack.ID+"/"+inc)
	}
	if target.Header != "" && target.Header != "device.h" {
		inc := "SDK/" + pack.ID + "/" + strings.TrimSuffix(filepath.ToSlash(filepath.Dir(target.Header)), ".")
		includes = append(includes, inc)
	}
	if p.PreserveSourceTree {
		includes = append(includes, buildIncludePaths(p)...)
	}
	seenInc := map[string]bool{}
	cleanIncludes := []string{}
	for _, inc := range includes {
		inc = strings.TrimRight(strings.TrimSpace(inc), "/")
		if inc == "" || seenInc[inc] {
			continue
		}
		seenInc[inc] = true
		cleanIncludes = append(cleanIncludes, inc)
	}

	// Source selection: generated core + vendor system init (real DFP source).
	coreSources := []string{}
	vendorSources := []string{}
	for _, f := range out {
		if !strings.HasSuffix(strings.ToLower(f.Path), ".c") {
			continue
		}
		if f.Path == "Core/Src/syscalls_gcc.c" {
			continue
		}
		if strings.HasPrefix(f.Path, "SDK/") {
			baseName := strings.ToLower(filepath.Base(f.Path))
			if strings.HasPrefix(baseName, "system_") || strings.Contains(baseName, "system_") {
				vendorSources = append(vendorSources, f.Path)
			}
			continue
		}
		if strings.HasPrefix(f.Path, "Core/Src/") {
			coreSources = append(coreSources, f.Path)
		}
	}
	sort.SliceStable(coreSources, func(i, j int) bool {
		order := func(s string) int {
			switch filepath.Base(s) {
			case "main.c":
				return 0
			case "blocks.c":
				return 1
			case "bsp_cmsis.c":
				return 2
			}
			return 3
		}
		if order(coreSources[i]) != order(coreSources[j]) {
			return order(coreSources[i]) < order(coreSources[j])
		}
		return coreSources[i] < coreSources[j]
	})
	sort.Strings(vendorSources)
	allSources := append(append([]string{}, coreSources...), vendorSources...)
	layout.Sources = allSources

	work := p.DeepCopy()
	work.Settings.IncludePaths = append([]string{}, cleanIncludes...)
	work.Settings.Defines = append([]string{}, defines...)
	if work.Settings.Toolchain == "" {
		work.Settings.Toolchain = "armcc6"
	}
	layout.Toolchain = work.Settings.Toolchain
	gnuCoreSources := append(append([]string{}, coreSources...), "Core/Src/syscalls_gcc.c")
	add("Makefile", realMakefile(work, layout, gccStartup, linkerPath, gnuCoreSources, vendorSources, defines, cleanIncludes, nil))
	add("CMakeLists.txt", realCMakeLists(work, layout, gccStartup, linkerPath, gnuCoreSources, vendorSources, defines, cleanIncludes, nil))
	add("cmake/arm-none-eabi-gcc.cmake", toolchainGNU)
	add("cmake/armclang.cmake", toolchainArmclang)
	add("MDK-ARM/"+layout.ProjectName+".uvprojx", keilUVProjX(work, layout, armStartup, scatterPath))
	add("MDK-ARM/"+layout.ProjectName+".uvoptx", keilUVOptX(work, layout, armStartup))
	iarSources := []string{}
	for _, src := range allSources {
		if !isGCCOnlySource(src) {
			iarSources = append(iarSources, src)
		}
	}
	for _, f := range iarProjectFiles(work, layout, iarSources) {
		add(f.Path, f.Content)
	}
	for _, f := range cubeIDEProjectFiles(work, layout, linkerPath) {
		add(f.Path, f.Content)
	}
	add("README.md", dfpReadme(p, layout, pack, targetKey, target, gccStartup, linkerPath))

	targetPlatform := effectiveExportTargetKey(p)
	return &GeneratedProject{
		Files:        filterRealTargetFiles(out, targetPlatform),
		Warnings:     append([]string{}, base.Warnings...),
		Routines:     base.Routines,
		Blocks:       base.Blocks,
		Variables:    base.Variables,
		UsedMods:     base.UsedMods,
		Spans:        base.Spans,
		RealSDK:      true,
		SDKID:        pack.ID,
		SDKName:      pack.Name,
		DeviceMacro:  targetKey,
		FamilyDefine: target.Defines,
		HALHeader:    filepath.Base(target.Header),
	}
}

func cmsisGeneratedDeviceHeader(cpuTag string) string {
	h := "core_cm3.h"
	switch cpuTag {
	case "Cortex-M0+":
		h = "core_cm0plus.h"
	case "Cortex-M0":
		h = "core_cm0.h"
	case "Cortex-M23":
		h = "core_cm23.h"
	case "Cortex-M33":
		h = "core_cm33.h"
	case "Cortex-M55":
		h = "core_cm55.h"
	case "Cortex-M7":
		h = "core_cm7.h"
	case "Cortex-M4":
		h = "core_cm4.h"
	}
	return "#ifndef TILE_DEVICE_H\n#define TILE_DEVICE_H\n" +
		"#include <stdint.h>\n" +
		"typedef enum {\n" +
		"  NonMaskableInt_IRQn = -14,\n  HardFault_IRQn = -13,\n  MemoryManagement_IRQn = -12,\n" +
		"  BusFault_IRQn = -11,\n  UsageFault_IRQn = -10,\n  SVCall_IRQn = -5,\n  DebugMonitor_IRQn = -4,\n" +
		"  PendSV_IRQn = -2,\n  SysTick_IRQn = -1,\n  TILE_IRQn_END = 0\n} IRQn_Type;\n" +
		"#ifndef __NVIC_PRIO_BITS\n#define __NVIC_PRIO_BITS 3U\n#endif\n" +
		"#ifndef __FPU_PRESENT\n#define __FPU_PRESENT 0U\n#endif\n" +
		"#ifndef __MPU_PRESENT\n#define __MPU_PRESENT 0U\n#endif\n" +
		"#ifndef __VTOR_PRESENT\n#define __VTOR_PRESENT 1U\n#endif\n" +
		"#ifndef __DSP_PRESENT\n#define __DSP_PRESENT 0U\n#endif\n" +
		"#ifndef __Vendor_SysTickConfig\n#define __Vendor_SysTickConfig 0U\n#endif\n" +
		"#include \"" + h + "\"\n" +
		"extern uint32_t SystemCoreClock;\n" +
		"extern void SystemInit(void);\n" +
		"extern void SystemCoreClockUpdate(void);\n" +
		"#endif\n"
}

const cmsisGeneratedSystemSource = `#include "device.h"

uint32_t SystemCoreClock = 8000000U;

__WEAK void SystemInit(void)
{
    SystemCoreClock = 8000000U;
}

__WEAK void SystemCoreClockUpdate(void)
{
}
`

// applyCMSISFallbackProject generates a standards-based Cortex-M project for
// catalog devices whose vendor pack is not available locally. It uses the real
// ARM CMSIS core headers, real vector table/startup code and a real linker
// script, and never emits the host simulation platform layer.
func applyCMSISFallbackProject(p *Project, base *GeneratedProject, chip *ChipSpec) *GeneratedProject {
	return applyCMSISFallbackProjectOpts(p, base, chip, true)
}

func applyCMSISFallbackProjectOpts(p *Project, base *GeneratedProject, chip *ChipSpec, allowPackFetch bool) *GeneratedProject {
	pack := &SDKPack{
		ID:      cmsisGeneratedPackID,
		Name:    "ARM CMSIS",
		Arch:    "cmsis-dfp",
		Vendor:  chip.Vendor,
		Series:  "",
		Targets: map[string]SDKTarget{},
	}
	target := SDKTarget{
		Device:  chip.Name,
		Header:  "device.h",
		Core:    chip.Core,
		FlashKB: chip.FlashKB,
		RAMKB:   chip.RAMKB,
	}
	pack.HalFamily = "cmsis-catalog"
	gp := applyDFPSDKProjectOpts(p, base, pack, chip.Name, target, allowPackFetch)
	gp.Warnings = append([]string{"当前型号未匹配到厂商外设库，已生成 ARM CMSIS 标准 Cortex-M 工程（内核头、启动文件、链接脚本齐全，可直接编译）"}, gp.Warnings...)
	return gp
}

func dfpSDKSummary() (packs, targets int) {
	for _, p := range LoadSDKPacks() {
		if strings.EqualFold(p.Arch, "cmsis-dfp") {
			packs++
			targets += len(p.Targets)
		}
	}
	return
}
