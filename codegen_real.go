package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var sdkEntryBranchRe = regexp.MustCompile(`bl\s+entry\b`)

// GenerateProjectForTarget returns a real vendor-SDK project when an external
// SDK pack (sdks/<pack>/manifest.json) matches the selected chip. For systems
// without an installed vendor pack it keeps the portable generator and adds an
// explicit warning so the UI/export never pretends a fake SDK is real HAL.
func GenerateProjectForTarget(p *Project) *GeneratedProject {
	chip := ChipByName(p.Chip)
	pack, targetKey, target, ok := ResolveSDKPackForChip(chip)
	if !ok || pack == nil {
		gp := GenerateProject(p)
		if !p.PreserveSourceTree {
			msg := "当前芯片 " + p.Chip + " 未找到已安装的厂商 SDK 插件（sdks/ 目录）；仅生成通用可移植骨架，未包含厂商 HAL"
			gp.Warnings = append([]string{msg}, gp.Warnings...)
		}
		return gp
	}
	base := GenerateProject(p)
	return applyRealSDKProject(p, base, pack, targetKey, target)
}

func renamePortableSymbols(s string) string {
	s = strings.ReplaceAll(s, "tile_", "bsp_")
	s = strings.ReplaceAll(s, "TILE_", "BSP_")
	s = strings.ReplaceAll(s, "bsp_platform.c", "bsp_stm32.c")
	return s
}

func fixRealBSPHeader(s string) string {
	old := "/* TileMCU 平台抽象层（Portable HAL）\n * 主机仿真实现见 bsp_stm32.c；移植到真实 MCU 时替换同名函数即可。\n */"
	neu := "/* bsp_hal.h - TileMCU STM32 HAL 板级支持层接口\n * 真实实现位于 Core/Src/bsp_stm32.c，直接调用 ST 官方 STM32 HAL 驱动。\n */"
	if strings.Contains(s, old) {
		return strings.Replace(s, old, neu, 1)
	}
	// Fallback for slightly different wording.
	if i := strings.Index(s, "*/"); i > 0 && strings.HasPrefix(s, "/*") {
		return "/* bsp_hal.h - TileMCU STM32 HAL 板级支持层接口\n * 真实实现位于 Core/Src/bsp_stm32.c，直接调用 ST 官方 STM32 HAL 驱动。\n */" + s[i+2:]
	}
	return s
}

func fixRealMainSource(src, halHeader string) string {
	src = renamePortableSymbols(src)
	if !strings.Contains(src, halHeader) {
		// Insert HAL include after the first #include line (or at the top).
		if idx := strings.Index(src, "#include"); idx >= 0 {
			lineEnd := strings.Index(src[idx:], "\n")
			if lineEnd >= 0 {
				pos := idx + lineEnd + 1
				src = src[:pos] + "#include \"" + halHeader + "\"\n" + src[pos:]
			} else {
				src = "#include \"" + halHeader + "\"\n" + src
			}
		} else {
			src = "#include \"" + halHeader + "\"\n" + src
		}
	}
	if !strings.Contains(src, "HAL_Init();") {
		if strings.Contains(src, "bsp_platform_init();") {
			src = strings.Replace(src,
				"bsp_platform_init();",
				"HAL_Init();\n    SystemClock_Config();\n    bsp_platform_init();", 1)
		} else if idx := strings.Index(src, "int main(void)"); idx >= 0 {
			brace := strings.Index(src[idx:], "{")
			if brace >= 0 {
				pos := idx + brace + 1
				src = src[:pos] + "\n    HAL_Init();\n    SystemClock_Config();\n" + src[pos:]
			}
		}
	}
	if !strings.Contains(src, "extern void SystemClock_Config(void);") {
		if strings.Contains(src, "SystemClock_Config();") {
			// Put the prototype after the include block so C99/C11 compilers
			// see the declaration before main().
			lines := strings.Split(src, "\n")
			insert := 0
			for i, ln := range lines {
				t := strings.TrimSpace(ln)
				if strings.HasPrefix(t, "#include") {
					insert = i + 1
				}
			}
			lines = append(lines[:insert], append([]string{"extern void SystemClock_Config(void);"}, lines[insert:]...)...)
			src = strings.Join(lines, "\n")
		}
	}
	// Bare-metal firmware must never return from main: keep the core alive.
	if strings.Contains(src, "while (1) { }") == false {
		if idx := strings.LastIndex(src, "return 0;"); idx >= 0 {
			src = src[:idx] + "while (1) { }\n    " + src[idx:]
		}
	}
	return src
}

func sdkCopyFiles(pack *SDKPack, target SDKTarget, deviceMacro string, layout platformLayout, gp *GeneratedProject) ([]GeneratedFile, error) {
	out := []GeneratedFile{}
	// Vendor Drivers/ directory: real ST HAL and CMSIS headers/sources.
	driversDir := filepath.Join(pack.Dir, "Drivers")
	if _, err := os.Stat(driversDir); err == nil {
		err = filepath.WalkDir(driversDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(pack.Dir, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			low := strings.ToLower(d.Name())
			if !(strings.HasSuffix(low, ".h") || strings.HasSuffix(low, ".c") || strings.HasPrefix(low, "license")) {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out = append(out, GeneratedFile{Path: rel, Content: string(data)})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	// Device system source (system_stm32f1xx.c / system_stm32f4xx.c).
	if strings.TrimSpace(pack.SystemSrc) != "" {
		srcPath := filepath.Join(pack.Dir, filepath.FromSlash(pack.SystemSrc))
		if data, err := os.ReadFile(srcPath); err == nil {
			out = append(out, GeneratedFile{Path: "Core/Src/" + filepath.Base(pack.SystemSrc), Content: string(data)})
		} else {
			return nil, fmt.Errorf("SDK %s 缺少系统文件 %s: %w", pack.Name, pack.SystemSrc, err)
		}
	}
	// HAL configuration template copied as the project's real config header.
	confBase := "stm32" + strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(pack.HalFamily), "stm32"), "xx") + "xx_hal_conf.h"
	confTemplate := filepath.Join(pack.Dir, filepath.FromSlash(pack.HalInc), strings.TrimSuffix(confBase, ".h")+"_template.h")
	if data, err := os.ReadFile(confTemplate); err == nil {
		out = append(out, GeneratedFile{Path: "Core/Inc/" + confBase, Content: string(data)})
	} else {
		return nil, fmt.Errorf("SDK %s 缺少 HAL 配置模板: %w", pack.Name, err)
	}
	// Startup + linker from the SDK pack.
	if strings.TrimSpace(target.GCCStartup) != "" {
		path := filepath.Join(pack.Dir, filepath.FromSlash(target.GCCStartup))
		if data, err := os.ReadFile(path); err == nil {
			// ST's GNU startup templates branch to a CRC-provided `entry`
			// alias; in a standalone project the C entry point is `main`.
			content := string(data)
			content = sdkEntryBranchRe.ReplaceAllString(content, "bl main")
			out = append(out, GeneratedFile{Path: "Core/Startup/gcc/" + filepath.Base(target.GCCStartup), Content: content})
		} else {
			return nil, fmt.Errorf("SDK %s 缺少 GCC 启动文件 %s: %w", pack.Name, target.GCCStartup, err)
		}
	}
	if strings.TrimSpace(target.ARMStartup) != "" {
		path := filepath.Join(pack.Dir, filepath.FromSlash(target.ARMStartup))
		if data, err := os.ReadFile(path); err == nil {
			out = append(out, GeneratedFile{Path: "Core/Startup/arm/" + filepath.Base(target.ARMStartup), Content: string(data)})
		} else {
			return nil, fmt.Errorf("SDK %s 缺少 ARM 启动文件 %s: %w", pack.Name, target.ARMStartup, err)
		}
	}
	linkerPath := "Core/Linker/generated_flash.ld"
	linkerContent := gnuLinkerScript(layout)
	if strings.TrimSpace(target.Linker) != "" {
		path := filepath.Join(pack.Dir, filepath.FromSlash(target.Linker))
		if data, err := os.ReadFile(path); err == nil {
			out = append(out, GeneratedFile{Path: "Core/Linker/" + filepath.Base(target.Linker), Content: string(data)})
			linkerPath = "Core/Linker/" + filepath.Base(target.Linker)
		} else {
			return nil, fmt.Errorf("SDK %s 缺少链接脚本 %s: %w", pack.Name, target.Linker, err)
		}
	}
	_ = linkerPath
	_ = linkerContent
	return out, nil
}

func applyRealSDKProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget) *GeneratedProject {
	chip := ChipByName(p.Chip)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	layout := platformLayoutFor(p, base.Files)
	layout.RealSDK = true
	layout.Chip = chip
	layout.Device = keilDeviceName(chip)
	layout.Vendor = keilVendor(chip)
	layout.Core = chip.Core
	layout.FlashKB = chip.FlashKB
	if layout.FlashKB <= 0 {
		layout.FlashKB = 64
	}
	layout.RAMKB = chip.RAMKB
	if layout.RAMKB <= 0 {
		layout.RAMKB = 20
	}
	layout.IsCortexM = true
	layout.CPUTag = keilCPUTag(chip.Core)
	layout.SDKName = pack.Name
	layout.DeviceMacro = targetKey

	// Folder-imported projects keep their own user C files as the application
	// source of truth; bring them into the real-SDK build alongside generated
	// Core files (skipping vendor HAL/startup files that the SDK pack provides).
	origUserSources := []string{}
	if p.PreserveSourceTree {
		for _, src := range layout.Sources {
			if !strings.HasPrefix(src, "../") {
				continue
			}
			low := strings.ToLower(src)
			if strings.Contains(low, "/drivers/") || strings.Contains(low, "/cmsis/") ||
				strings.Contains(low, "/middlewares/") || strings.Contains(low, "/startup") ||
				strings.Contains(low, "system_stm32") {
				continue
			}
			if strings.HasSuffix(low, ".c") {
				origUserSources = append(origUserSources, src)
			}
		}
	}

	halHeader := "stm32" + strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(pack.HalFamily), "stm32"), "xx") + "xx_hal.h"
	if strings.EqualFold(pack.HalFamily, "stm32f1xx") {
		halHeader = "stm32f1xx_hal.h"
	} else if strings.EqualFold(pack.HalFamily, "stm32f4xx") {
		halHeader = "stm32f4xx_hal.h"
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
			path == "Core/Src/tile_platform.c", path == "README.md", path == "blocks_schema.json":
			return true
		case strings.HasPrefix(path, "Core/Startup/"), strings.HasPrefix(path, "Core/Linker/"),
			strings.HasPrefix(path, "cmake/"), strings.HasPrefix(path, "MDK-ARM/"),
			path == "Makefile", path == "CMakeLists.txt":
			return true
		}
		return false
	}

	origMain := ""
	realMain := ""
	for _, f := range base.Files {
		if skipPortable(f.Path) {
			continue
		}
		path := strings.ReplaceAll(f.Path, "tile_", "bsp_")
		if path == "Core/Src/main.c" {
			origMain = f.Content
			realMain = fixRealMainSource(f.Content, halHeader)
			add(path, realMain)
			continue
		}
		content := renamePortableSymbols(f.Content)
		if path == "Core/Inc/bsp_hal.h" {
			content = fixRealBSPHeader(content)
		}
		add(path, content)
	}
	// If main.c was not in base (defensive), add a minimal one.
	if !emitted["Core/Src/main.c"] {
		add("Core/Src/main.c", "#include \""+halHeader+"\"\n#include \"bsp_hal.h\"\nint main(void)\n{\n    HAL_Init();\n    SystemClock_Config();\n    bsp_platform_init();\n    while (1) { }\n}\n")
	}
	// BSP source and regenerated portable headers.
	add("Core/Inc/bsp_hal.h", fixRealBSPHeader(renamePortableSymbols(tileHalHeader)))
	add("Core/Inc/bsp_model_ids.h", renamePortableSymbols(mustBaseFile(base, "Core/Inc/tile_model_ids.h")))
	add("Core/Inc/bsp_app_config.h", renamePortableSymbols(mustBaseFile(base, "Core/Inc/tile_app_config.h")))
	add("Core/Src/bsp_stm32.c", bspSTM32Source)
	add("Core/Src/syscalls_gcc.c", realGCCSyscallsSource)
	// SDK files.
	sdkFiles, err := sdkCopyFiles(pack, target, targetKey, layout, base)
	if err != nil {
		base.Warnings = append([]string{"SDK 导出失败：" + err.Error()}, base.Warnings...)
		return base
	}
	for _, f := range sdkFiles {
		add(f.Path, f.Content)
	}
	// Determine linker path and startup path in export.
	linkerPath := "Core/Linker/generated_flash.ld"
	if strings.TrimSpace(target.Linker) != "" {
		linkerPath = "Core/Linker/" + filepath.Base(target.Linker)
	} else {
		add(linkerPath, gnuLinkerScript(layout))
	}
	gccStartup := "Core/Startup/gcc/startup_" + strings.ToLower(strings.TrimPrefix(targetKey, "STM32"))
	if strings.TrimSpace(target.GCCStartup) != "" {
		gccStartup = "Core/Startup/gcc/" + filepath.Base(target.GCCStartup)
	}
	armStartup := "Core/Startup/arm/startup_" + strings.ToLower(strings.TrimPrefix(targetKey, "STM32"))
	if strings.TrimSpace(target.ARMStartup) != "" {
		armStartup = "Core/Startup/arm/" + filepath.Base(target.ARMStartup)
	}
	scatterPath := "Core/Linker/generated_flash.sct"
	add(scatterPath, keilScatterFile(layout))

	// Collect sources and build options.
	coreSources := []string{}
	halSources := []string{}
	for _, f := range out {
		if !strings.HasSuffix(strings.ToLower(f.Path), ".c") {
			continue
		}
		if f.Path == "Core/Src/syscalls_gcc.c" {
			continue // GNU newlib retarget only; Keil uses MicroLIB
		}
		if strings.HasPrefix(f.Path, "Drivers/") {
			if strings.HasSuffix(strings.ToLower(f.Path), "_template.c") {
				continue
			}
			halSources = append(halSources, f.Path)
		} else if strings.HasPrefix(f.Path, "Core/Src/") {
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
			case "bsp_stm32.c":
				return 2
			}
			return 3
		}
		if order(coreSources[i]) != order(coreSources[j]) {
			return order(coreSources[i]) < order(coreSources[j])
		}
		return coreSources[i] < coreSources[j]
	})
	sort.Strings(halSources)
	coreSources = append(coreSources, origUserSources...)
	allSources := append(append([]string{}, coreSources...), halSources...)
	layout.Sources = allSources
	gnuCoreSources := append(append([]string{}, coreSources...), "Core/Src/syscalls_gcc.c")

	familyDefine := pack.FamilyDefine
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
	addDef("USE_HAL_DRIVER")
	addDef(targetKey)
	addDef(familyDefine)
	for _, d := range p.Settings.Defines {
		addDef(d)
	}
	includes := []string{
		"Core/Inc", "drivers",
		pack.HalInc, pack.HalInc + "/Legacy", pack.DeviceInc, pack.CMSISInc,
	}
	if p.PreserveSourceTree {
		// Keep the original project's include directories resolvable from
		// TileMCU/ (they point at ../Source etc. in the export root).
		includes = append(includes, buildIncludePaths(p)...)
	}
	seenInc := map[string]bool{}
	cleanIncludes := []string{}
	for _, inc := range includes {
		inc = strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(inc), "\\", "/"), "/")
		if inc == "" || seenInc[inc] {
			continue
		}
		seenInc[inc] = true
		cleanIncludes = append(cleanIncludes, inc)
	}

	// Build files generated from the unified project model.
	work := p.DeepCopy()
	work.Settings.IncludePaths = append([]string{}, cleanIncludes...)
	work.Settings.Defines = append([]string{}, defines...)
	if work.Settings.Toolchain == "" {
		work.Settings.Toolchain = "armcc6"
	}
	layout.Toolchain = work.Settings.Toolchain
	add("Makefile", realMakefile(work, layout, gccStartup, linkerPath, gnuCoreSources, halSources, defsList(defines), cleanIncludes))
	add("CMakeLists.txt", realCMakeLists(work, layout, gccStartup, linkerPath, gnuCoreSources, halSources, defines, cleanIncludes))
	add("cmake/arm-none-eabi-gcc.cmake", toolchainGNU)
	add("cmake/armclang.cmake", toolchainArmclang)
	uv := keilUVProjX(work, layout, armStartup, scatterPath)
	add("MDK-ARM/"+layout.ProjectName+".uvprojx", uv)
	add("README.md", realSDKReadme(p, layout, pack, targetKey, target, gccStartup, linkerPath, scatterPath))

	targetPlatform := "keil"
	switch strings.ToLower(strings.TrimSpace(p.Settings.TargetPlatform)) {
	case "cmake":
		targetPlatform = "cmake"
	case "makefile":
		targetPlatform = "makefile"
	}
	res := &GeneratedProject{
		Files:        filterRealTargetFiles(out, targetPlatform),
		Warnings:     append([]string{}, base.Warnings...),
		Routines:     base.Routines,
		Blocks:       base.Blocks,
		Variables:    base.Variables,
		UsedMods:     base.UsedMods,
		Spans:        adjustRealMainSpans(base.Spans, origMain, realMain),
		RealSDK:      true,
		SDKID:        pack.ID,
		SDKName:      pack.Name,
		DeviceMacro:  targetKey,
		FamilyDefine: familyDefine,
		HALHeader:    halHeader,
	}
	return res
}

func filterRealTargetFiles(files []GeneratedFile, target string) []GeneratedFile {
	out := make([]GeneratedFile, 0, len(files))
	for _, f := range files {
		p := f.Path
		switch target {
		case "keil":
			if p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") ||
				strings.HasPrefix(p, "Core/Startup/gcc/") || (strings.HasPrefix(p, "Core/Linker/") && strings.HasSuffix(p, ".ld")) {
				continue
			}
		case "cmake":
			if strings.HasPrefix(p, "MDK-ARM/") || p == "Makefile" || strings.HasPrefix(p, "Core/Startup/arm/") ||
				p == "Core/Linker/generated_flash.sct" {
				continue
			}
		case "makefile":
			if strings.HasPrefix(p, "MDK-ARM/") || p == "CMakeLists.txt" || strings.HasPrefix(p, "cmake/") ||
				strings.HasPrefix(p, "Core/Startup/arm/") || p == "Core/Linker/generated_flash.sct" {
				continue
			}
		}
		out = append(out, f)
	}
	return out
}

func defsList(defs []string) []string { return defs }

// adjustRealMainSpans keeps compile diagnostics mapped to blocks after the
// real-SDK pass inserts HAL includes/init lines into Core/Src/main.c. Each old
// line is aligned to the next identical new line; inserted lines shift all
// following spans, while blocks.c is unchanged line-for-line.
func adjustRealMainSpans(spans []BlockSpan, oldMain, newMain string) []BlockSpan {
	out := make([]BlockSpan, 0, len(spans))
	if oldMain == "" || newMain == "" || oldMain == newMain {
		return append(out, spans...)
	}
	oldLines := strings.Split(oldMain, "\n")
	newLines := strings.Split(newMain, "\n")
	// lineMap maps a 1-based old line to a 1-based new line.
	lineMap := make([]int, len(oldLines)+2)
	j := 0
	for i, old := range oldLines {
		lineMap[i+1] = -1
		for k := j; k < len(newLines) && k < j+24; k++ {
			if newLines[k] == old {
				j = k + 1
				lineMap[i+1] = k + 1
				break
			}
		}
		if lineMap[i+1] < 0 {
			// The old line was rewritten in place (e.g. bsp_platform_init()).
			// Keep it attached to the current insertion point.
			lineMap[i+1] = j + 1
			if lineMap[i+1] > len(newLines) {
				lineMap[i+1] = len(newLines)
			}
		}
	}
	lineMap[len(oldLines)+1] = len(newLines)
	mapLine := func(n int) int {
		if n <= 0 {
			return 1
		}
		if n >= len(lineMap) {
			return len(newLines)
		}
		if lineMap[n] > 0 {
			return lineMap[n]
		}
		return len(newLines)
	}
	for _, s := range spans {
		if s.File != "Core/Src/main.c" {
			out = append(out, s)
			continue
		}
		ns := s
		ns.StartLine = mapLine(s.StartLine)
		ns.EndLine = mapLine(s.EndLine)
		if ns.EndLine < ns.StartLine {
			ns.EndLine = ns.StartLine
		}
		out = append(out, ns)
	}
	return out
}

func mustBaseFile(gp *GeneratedProject, path string) string {
	for _, f := range gp.Files {
		if f.Path == path {
			return f.Content
		}
	}
	return ""
}

func realMakefile(p *Project, l platformLayout, startup, linker string, coreSources, halSources, defines, includes []string) string {
	cpu := gccCPUFlag(l.Core)
	var b strings.Builder
	b.WriteString("# TileMCU real vendor SDK project - GNU Arm Embedded Makefile\n")
	b.WriteString("# SDK: " + l.SDKName + " | Chip: " + l.Device + " | Macro: " + l.DeviceMacro + "\n")
	b.WriteString("PROJECT := " + l.ProjectName + "\n")
	b.WriteString("CC = arm-none-eabi-gcc\n")
	b.WriteString("OBJCOPY = arm-none-eabi-objcopy\n")
	b.WriteString("SIZE = arm-none-eabi-size\n")
	b.WriteString("CFLAGS := -mcpu=" + cpu + " -mthumb -std=" + p.Settings.CStandard + " " + p.Settings.OptLevel + " -Wall -Wextra -Wno-unused-parameter -ffunction-sections -fdata-sections")
	b.WriteString(" -D" + strings.Join(defines, " -D") + "\n")
	b.WriteString("INCLUDES := " + strings.Join(prefixAll(includes, "-I"), " ") + "\n")
	b.WriteString("CORE_SRC := " + strings.Join(coreSources, " ") + "\n")
	b.WriteString("HAL_SRC := " + strings.Join(halSources, " ") + "\n")
	b.WriteString("ASM_SRC := " + startup + "\n")
	b.WriteString("LDSCRIPT := " + linker + "\n")
	b.WriteString("LDFLAGS := -mcpu=" + cpu + " -mthumb -T $(LDSCRIPT) -Wl,--gc-sections -Wl,-Map=$(PROJECT).map -Wl,--no-warn-rwx-segments -specs=nano.specs -specs=nosys.specs\n\n")
	b.WriteString("all: $(PROJECT).elf $(PROJECT).bin\n\n")
	b.WriteString("$(PROJECT).elf: $(CORE_SRC) $(HAL_SRC) $(ASM_SRC) $(LDSCRIPT)\n\t$(CC) $(CFLAGS) $(INCLUDES) $(CORE_SRC) $(HAL_SRC) -x assembler-with-cpp $(ASM_SRC) $(LDFLAGS) -o $@\n\t$(SIZE) $@\n\n")
	b.WriteString("$(PROJECT).bin: $(PROJECT).elf\n\t$(OBJCOPY) -O binary $< $@\n\n")
	b.WriteString("clean:\n\t-$(RM) $(PROJECT).elf $(PROJECT).bin $(PROJECT).map\n")
	b.WriteString("size: all\n\t$(SIZE) $(PROJECT).elf\n")
	b.WriteString("flash: all\n\tst-flash write $(PROJECT).bin 0x08000000\n")
	return b.String()
}

func prefixAll(items []string, prefix string) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, prefix+it)
	}
	return out
}

func realCMakeLists(p *Project, l platformLayout, startup, linker string, coreSources, halSources, defines, includes []string) string {
	var b strings.Builder
	b.WriteString("# TileMCU real vendor SDK project (CMake + GNU Arm GCC)\n")
	b.WriteString("cmake_minimum_required(VERSION 3.16)\n")
	b.WriteString("set(CMAKE_TOOLCHAIN_FILE \"${CMAKE_CURRENT_SOURCE_DIR}/cmake/arm-none-eabi-gcc.cmake\" CACHE STRING \"toolchain\" FORCE)\n")
	b.WriteString("project(" + l.ProjectName + " LANGUAGES C ASM)\n")
	b.WriteString("set(CMAKE_C_STANDARD 11)\n")
	b.WriteString("set(MCU_FLAGS -mcpu=" + gccCPUFlag(l.Core) + " -mthumb)\n")
	b.WriteString("set(CMAKE_C_FLAGS \"${MCU_FLAGS} -O2 -Wall -Wextra -Wno-unused-parameter -ffunction-sections -fdata-sections\")\n")
	b.WriteString("set(CMAKE_ASM_FLAGS \"${MCU_FLAGS} -x assembler-with-cpp\")\n")
	b.WriteString("set(PROJECT_SOURCES\n")
	for _, s := range append(append([]string{}, coreSources...), halSources...) {
		b.WriteString("    " + s + "\n")
	}
	b.WriteString("    " + startup + "\n")
	b.WriteString(")\n")
	b.WriteString("add_executable(${PROJECT_NAME} ${PROJECT_SOURCES})\n")
	b.WriteString("target_include_directories(${PROJECT_NAME} PRIVATE\n")
	for _, inc := range includes {
		b.WriteString("    ${CMAKE_CURRENT_SOURCE_DIR}/" + inc + "\n")
	}
	b.WriteString(")\n")
	for _, d := range defines {
		b.WriteString("target_compile_definitions(${PROJECT_NAME} PRIVATE " + d + ")\n")
	}
	b.WriteString("target_link_options(${PROJECT_NAME} PRIVATE -T ${CMAKE_CURRENT_SOURCE_DIR}/" + linker + " -Wl,--gc-sections -Wl,-Map=${CMAKE_BINARY_DIR}/${PROJECT_NAME}.map -Wl,--no-warn-rwx-segments -specs=nano.specs -specs=nosys.specs)\n")
	return b.String()
}

func realSDKReadme(p *Project, l platformLayout, pack *SDKPack, deviceMacro string, target SDKTarget, gccStartup, linkerPath, scatterPath string) string {
	var b strings.Builder
	b.WriteString("# " + p.Name + "\n\n")
	b.WriteString("由 TileMCU 导出的 **真实厂商 SDK 工程**（不是主机仿真/替代层）。\n\n")
	b.WriteString("- 芯片：" + p.Chip + "（CMSIS 宏 `" + deviceMacro + "`，内核 " + l.Core + "）\n")
	b.WriteString("- SDK 插件：" + pack.Name + "（" + pack.ID + "）\n")
	b.WriteString("- SDK 来源：" + pack.Source + "\n")
	b.WriteString("- SDK 许可：" + pack.License + "\n")
	b.WriteString("- 板级支持：" + "Core/Src/bsp_stm32.c，直接调用 ST 官方 HAL（HAL_GPIO/HAL_UART/HAL_I2C/HAL_SPI/HAL_ADC/HAL_TIM 等）\n")
	b.WriteString("- 启动文件：" + gccStartup + "（GNU） / Core/Startup/arm/（Keil ARMCLANG）\n")
	b.WriteString("- 链接脚本：" + linkerPath + "\n\n")
	b.WriteString("## 目录\n\n")
	b.WriteString("- `Core/Src/main.c`：初始化 HAL、SystemClock_Config()、BSP 与外设逻辑；主循环不会返回。\n")
	b.WriteString("- `Core/Src/blocks.c`：积木生成的业务代码，调用 `bsp_hal.h` 接口。\n")
	b.WriteString("- `Core/Src/bsp_stm32.c`：真实 STM32 HAL BSP 实现（GPIO/EXTI/UART 中断/AT 指令/I2C/SPI/ADC/PWM）。\n")
	b.WriteString("- `Core/Inc/stm32*_hal_conf.h`：ST 官方 HAL 配置。\n")
	b.WriteString("- `Drivers/STM32*_HAL_Driver/`：ST 官方 HAL 驱动源码与头文件。\n")
	b.WriteString("- `Drivers/CMSIS/`：ARM CMSIS Core 与 ST 设备头文件。\n")
	b.WriteString("- `MDK-ARM/" + l.ProjectName + ".uvprojx`：Keil MDK ARMCLANG（AC6）工程，显式指定 scatter 文件并写入 IROM/IRAM 内存布局。\n")
	b.WriteString("- `CMakeLists.txt` + `cmake/arm-none-eabi-gcc.cmake`：GNU Arm GCC CMake 工程。\n")
	b.WriteString("- `Makefile`：GNU Arm GCC 命令行构建。\n\n")
	b.WriteString("## 编译\n\n")
	b.WriteString("GNU Arm GCC：`make`（生成工程根目录下的 `" + l.ProjectName + ".elf` 与 `.bin`）。\n\n")
	b.WriteString("CMake：`cmake -S . -B build -G \"Unix Makefiles\" && cmake --build build`。\n\n")
	b.WriteString("Keil MDK：打开 `MDK-ARM/" + l.ProjectName + ".uvprojx`，编译器选 ARM Compiler 6（armclang），直接 Build。\n\n")
	b.WriteString("> 若在导出目录之外新增了 SDK 插件，可放在可执行文件同级的 `sdks/` 目录，或在环境变量 `TILEMCU_SDK_DIR` 指定目录；导出时 TileMCU 会自动拷贝真实 HAL/CMSIS 到工程内。\n")
	return b.String()
}

const realGCCSyscallsSource = `/* Minimal newlib syscall retarget for GNU Arm GCC (bare-metal STM32). */
#include <sys/stat.h>
#include <errno.h>
#include <stddef.h>

extern char end;
extern char _estack;
static char *g_heap_end;

void *_sbrk(int incr)
{
    char *prev;
    if (!g_heap_end) g_heap_end = &end;
    if (g_heap_end + incr > &_estack - 0x400) {
        errno = ENOMEM;
        return (void *)-1;
    }
    prev = g_heap_end;
    g_heap_end += incr;
    return prev;
}

int _close(int fd) { (void)fd; return -1; }
int _fstat(int fd, struct stat *st) { (void)fd; if (st) st->st_mode = S_IFCHR; return 0; }
int _isatty(int fd) { (void)fd; return 1; }
int _lseek(int fd, int ptr, int dir) { (void)fd; (void)ptr; (void)dir; return 0; }
int _read(int fd, char *ptr, int len) { (void)fd; (void)ptr; (void)len; return 0; }
int _write(int fd, char *ptr, int len) { (void)fd; (void)ptr; return len; }
int _kill(int pid, int sig) { (void)pid; (void)sig; errno = EINVAL; return -1; }
int _getpid(void) { return 1; }
void _exit(int status) { (void)status; while (1) { } }
`
