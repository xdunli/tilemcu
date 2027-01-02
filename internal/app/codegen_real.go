//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var sdkEntryBranchRe = regexp.MustCompile(`bl\s+entry\b`)

var reSTM32FileFamily = regexp.MustCompile(`^stm32([a-z])([0-9])xx_`)
var reSTM32F1Density = regexp.MustCompile(`STM32F1[0-9]{2}[A-Z]([0-9A-Z])`)

// legacySPLDensityDefine returns the StdPeriph device family macro that the
// imported Keil project may rely on the IDE to supply implicitly.
func legacySPLDensityDefine(chip string) string {
	up := strings.ToUpper(strings.TrimSpace(chip))
	if strings.Contains(up, "STM32F105") || strings.Contains(up, "STM32F107") {
		return "STM32F10X_CL"
	}
	m := reSTM32F1Density.FindStringSubmatch(up)
	if len(m) < 2 {
		return ""
	}
	switch m[1] {
	case "4", "6":
		return "STM32F10X_LD"
	case "8", "B":
		return "STM32F10X_MD"
	case "C", "D", "E":
		return "STM32F10X_HD"
	case "F", "G":
		return "STM32F10X_XL"
	}
	return ""
}

// GenerateProjectForTarget returns a concrete vendor-SDK / architecture
// device-support project matched to the selected chip. Export never emits the
// legacy fake platform layer.
func GenerateProjectForTarget(p *Project) *GeneratedProject {
	return generateProjectForTarget(p, true)
}

// GenerateProjectForTargetPreview is used by the code preview UI on the main
// browser event loop. It never starts a network download; if the chip's SDK
// pack is not in memory yet the preview is generated from the available core
// files and refreshed after the background pack download finishes.
func GenerateProjectForTargetPreview(p *Project) *GeneratedProject {
	return generateProjectForTarget(p, false)
}

func generateProjectForTarget(p *Project, allowPackFetch bool) *GeneratedProject {
	gp := generateProjectForTargetBase(p, allowPackFetch)
	if gp != nil {
		applyExtraIDEProject(p, gp)
	}
	return gp
}

func generateProjectForTargetBase(p *Project, allowPackFetch bool) *GeneratedProject {
	chip := ChipByName(p.Chip)
	pack, targetKey, target, ok := ResolveSDKPackForChip(chip)
	if (!ok || pack == nil) && !isBrowserRuntime() && chip != nil {
		if err := ensureDesktopRemoteSDKIndexCached(); err == nil {
			pack, targetKey, target, ok = ResolveSDKPackForChip(chip)
		}
	}
	if !ok || pack == nil {
		base := GenerateProject(p)
		chip := ChipByName(p.Chip)
		if chip != nil && strings.Contains(strings.ToLower(chip.Core), "cortex-m") {
			return applyCMSISFallbackProjectOpts(p, base, chip, allowPackFetch)
		}
		if chip != nil && (chipIs8051(chip.Core) || strings.Contains(strings.ToUpper(chip.Name), "STC") || strings.Contains(strings.ToUpper(chip.Name), "8051")) {
			base.RealSDK = true
			base.SDKID = "keil-c51-sfr"
			base.SDKName = "Keil C51 设备支持"
			base.HALHeader = c51DeviceHeader(chip.Name)
			return base
		}
		if !p.PreserveSourceTree {
			base.RealSDK = true
			base.SDKID = "device-support"
			base.SDKName = "MCU 设备支持"
			base.HALHeader = "device.h"
		}
		return base
	}
	// Every resolved real-SDK target replaces the portable host platform with
	// its own BSP except the 8051 adapter, which rewrites tile_platform.c into
	// bsp_8051.c. Skip the expensive portable template pruning for the rest.
	skipHostPlatform := strings.ToLower(strings.TrimSpace(pack.Arch)) != "c51-sfr"
	base := generateProjectInternal(p, skipHostPlatform)
	switch strings.ToLower(strings.TrimSpace(pack.Arch)) {
	case "cmsis-dfp":
		return applyDFPSDKProjectOpts(p, base, pack, targetKey, target, allowPackFetch)
	case "c51-sfr":
		return applyC51SDKProject(p, base, pack, targetKey, target)
	case "xtensa-gcc":
		if isESPIDFChip(p.Chip) {
			return applyESPIDFProject(p, base, pack, targetKey, target)
		}
		return applyVendorArchProject(p, base, pack, targetKey, target)
	case "riscv-gcc":
		if isESPIDFChip(p.Chip) {
			return applyESPIDFProject(p, base, pack, targetKey, target)
		}
		return applyRiscVGCCProject(p, base, pack, targetKey, target)
	case "arm-a-gcc":
		return applyArmAGCCProject(p, base, pack, targetKey, target)
	}
	if strings.TrimSpace(pack.Arch) != "" {
		return applyVendorArchProject(p, base, pack, targetKey, target)
	}
	return applyRealSDKProjectOpts(p, base, pack, targetKey, target, allowPackFetch)
}

func renamePortableSymbols(s string) string {
	s = strings.ReplaceAll(s, "tile_", "bsp_")
	s = strings.ReplaceAll(s, "TILE_", "BSP_")
	s = strings.ReplaceAll(s, "bsp_platform.c", "bsp_stm32.c")
	return s
}

func fixRealBSPHeader(s string) string {
	neu := "/* bsp_hal.h - STM32 HAL 板级支持层接口 */"
	if i := strings.Index(s, "*/"); i > 0 && strings.HasPrefix(s, "/*") {
		return neu + s[i+2:]
	}
	return s
}

func fixRealMainSource(src, halHeader string, legacySPL ...bool) string {
	legacy := len(legacySPL) > 0 && legacySPL[0]
	skipCompatHALInit := len(legacySPL) > 1 && legacySPL[1]
	src = renamePortableSymbols(src)
	if legacy {
		// Imported StdPeriph projects bring their own device header
		// (stm32f10x.h + core_cm3.h), which cannot coexist with the HAL device
		// header in the same translation unit. Declare only the two HAL entry
		// points provided by bsp_stm32.c instead of including the HAL header.
		decl := []string{}
		if !skipCompatHALInit && !strings.Contains(src, "extern int HAL_Init(void);") {
			decl = append(decl, "extern int HAL_Init(void);")
		}
		if !strings.Contains(src, "extern void SystemClock_Config(void);") {
			decl = append(decl, "extern void SystemClock_Config(void);")
		}
		if len(decl) > 0 {
			lines := strings.Split(src, "\n")
			// Insert after the first #include (the generated bsp_hal.h include),
			// never after the last one: imported files often have #includes inside
			// #if blocks near the top, which would hide the declarations.
			insert := 0
			for i, ln := range lines {
				if strings.HasPrefix(strings.TrimSpace(ln), "#include") {
					insert = i + 1
					break
				}
			}
			lines = append(lines[:insert], append(decl, lines[insert:]...)...)
			src = strings.Join(lines, "\n")
		}
	} else if !strings.Contains(src, halHeader) {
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
					break
				}
			}
			lines = append(lines[:insert], append([]string{"extern void SystemClock_Config(void);"}, lines[insert:]...)...)
			src = strings.Join(lines, "\n")
		}
	}
	src = fixGCCFileScopeConstInts(src)
	// The main routine's own loop blocks (e.g. while (1) { OLED_Show...; })
	// already keep the firmware alive. Do not append an extra empty while(1)
	// before return 0; that duplicated loop is dead code and confused users.
	return src
}

var reFileScopeConstInt = regexp.MustCompile(`^(\s*)const\s+int\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*([^;]+);(.*)$`)

// fixGCCFileScopeConstInts rewrites file-scope `const int N = 5;` declarations
// to macros so they can be used as array bounds under GCC (ARMCC accepts a
// const-qualified variable there as an extension; C11 does not).
func fixGCCFileScopeConstInts(src string) string {
	if !strings.Contains(src, "const") || !strings.Contains(src, "int") {
		return src
	}
	lines := strings.Split(src, "\n")
	depth := 0
	blockComment := false
	for i, line := range lines {
		if depth == 0 && !blockComment {
			if m := reFileScopeConstInt.FindStringSubmatch(line); len(m) == 5 {
				expr := strings.TrimSpace(m[3])
				rest := m[4]
				lines[i] = m[1] + "#define " + m[2] + " (" + expr + ")" + rest
				continue
			}
		}
		inString := byte(0)
		escaped := false
		for j := 0; j < len(line); j++ {
			c := line[j]
			if blockComment {
				if c == '*' && j+1 < len(line) && line[j+1] == '/' {
					blockComment = false
					j++
				}
				continue
			}
			if inString != 0 {
				if escaped {
					escaped = false
				} else if c == '\\' {
					escaped = true
				} else if c == inString {
					inString = 0
				}
				continue
			}
			if c == '/' && j+1 < len(line) {
				if line[j+1] == '/' {
					break
				}
				if line[j+1] == '*' {
					blockComment = true
					j++
					continue
				}
			}
			if c == '"' || c == '\'' {
				inString = c
				continue
			}
			if c == '{' {
				depth++
			} else if c == '}' && depth > 0 {
				depth--
			}
		}
	}
	return strings.Join(lines, "\n")
}

func collectImportedConstInts(files map[string]string) map[string]string {
	values := map[string]string{}
	for _, text := range files {
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(strings.TrimSpace(line), "extern") {
				continue
			}
			if m := reFileScopeConstInt.FindStringSubmatch(line); len(m) == 5 {
				name := strings.TrimSpace(m[2])
				expr := strings.TrimSpace(m[3])
				if name != "" && expr != "" {
					values[name] = expr
				}
			}
		}
	}
	return values
}

var reExternConstInt = regexp.MustCompile(`^(\s*)extern\s+const\s+int\s+([A-Za-z_][A-Za-z0-9_]*)\s*;(.*)$`)

func fixGCCExternConstInts(src string, values map[string]string) string {
	if len(values) == 0 || !strings.Contains(src, "extern") {
		return src
	}
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		m := reExternConstInt.FindStringSubmatch(line)
		if len(m) != 4 {
			continue
		}
		if expr, ok := values[m[2]]; ok {
			lines[i] = m[1] + "#define " + m[2] + " (" + expr + ")" + m[3]
		}
	}
	return strings.Join(lines, "\n")
}

// stripPutcharFunctionDef removes the duplicate retarget putchar definition
// from the generated imported_main.c copy; the generated Core/Src/main.c
// already keeps the original definition for the same project.
func stripPutcharFunctionDef(src string) string {
	if !strings.Contains(src, "PUTCHAR_PROTOTYPE") && !strings.Contains(src, "__io_putchar") {
		return src
	}
	lines := strings.Split(src, "\n")
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		isDef := trimmed == "PUTCHAR_PROTOTYPE" ||
			(strings.HasPrefix(trimmed, "int __io_putchar(") && !strings.HasSuffix(trimmed, ";"))
		if !isDef {
			out = append(out, lines[i])
			continue
		}
		// Skip the function body following this macro/signature.
		depth := 0
		seenBrace := false
		for i < len(lines) {
			for _, r := range lines[i] {
				if r == '{' {
					depth++
					seenBrace = true
				} else if r == '}' && depth > 0 {
					depth--
				}
			}
			i++
			if seenBrace && depth == 0 {
				break
			}
		}
		i--
		out = append(out, "/* retarget putchar is defined in Core/Src/main.c */")
	}
	return strings.Join(out, "\n")
}

type sdkCopyReport struct {
	LegalFiles    []string
	KeptModules   []string
	PrunedModules []string
	ModNotes      []sdkModifiedFileNote
}

func sdkCopyFilesOpts(pack *SDKPack, target SDKTarget, deviceMacro string, layout platformLayout, gp *GeneratedProject, neededHAL map[string]bool, allowPackFetch bool) ([]GeneratedFile, *sdkCopyReport, error) {
	out := []GeneratedFile{}
	report := &sdkCopyReport{}
	if sdkPackUsesSynthesizedSupport(pack) {
		return out, report, nil
	}
	if sdkPackIsVirtual(pack) && !allowPackFetch && !virtualSDKPackLoaded(pack.ID) {
		return out, report, nil
	}
	entries, err := sdkPackListFilesOpts(pack, allowPackFetch)
	if err != nil {
		return nil, nil, err
	}
	keptModSet := map[string]bool{}
	prunedModSet := map[string]bool{}
	seenOutPath := map[string]bool{}
	// Vendor Drivers/ directory (real ST HAL and CMSIS headers/sources) plus
	// all vendor license/notice/metadata files preserved verbatim.
	for _, e := range entries {
		rel := e.Rel
		legal := isSDKLegalFile(rel)
		inDrivers := strings.HasPrefix(rel, "Drivers/")
		if !inDrivers && !legal {
			continue
		}
		if inDrivers && !legal {
			low := strings.ToLower(path.Base(rel))
			if !(strings.HasSuffix(low, ".h") || strings.HasSuffix(low, ".c")) {
				continue
			}
			// On-demand HAL/LL .c pruning: skip unused peripheral driver .c files
			// while keeping original vendor paths, headers, and used sources intact.
			if neededHAL != nil && strings.HasSuffix(low, ".c") {
				if mod, isHAL := halSourceModuleName(rel); isHAL {
					modLabel := mod
					if modLabel == "" {
						modLabel = "hal"
					}
					if !neededHAL[mod] {
						prunedModSet[modLabel] = true
						continue
					}
					keptModSet[modLabel] = true
				}
			}
		}
		data, rerr := sdkPackReadFileOpts(pack, rel, allowPackFetch)
		if rerr != nil {
			return nil, nil, rerr
		}
		exportPath := rel
		if !inDrivers && legal {
			exportPath = "Drivers/" + rel
		}
		if seenOutPath[exportPath] {
			continue
		}
		seenOutPath[exportPath] = true
		if legal {
			report.LegalFiles = append(report.LegalFiles, exportPath)
		}
		out = append(out, GeneratedFile{Path: exportPath, Content: bytesToStringNoCopy(data)})
	}
	for m := range keptModSet {
		report.KeptModules = append(report.KeptModules, m)
	}
	for m := range prunedModSet {
		report.PrunedModules = append(report.PrunedModules, m)
	}
	sort.Strings(report.KeptModules)
	sort.Strings(report.PrunedModules)

	// Device system source (system_stm32f1xx.c / system_stm32f4xx.c), copied verbatim.
	if strings.TrimSpace(pack.SystemSrc) != "" {
		data, rerr := sdkPackReadFileOpts(pack, pack.SystemSrc, allowPackFetch)
		if rerr != nil {
			return nil, nil, fmt.Errorf("SDK %s 缺少系统文件 %s: %w", pack.Name, pack.SystemSrc, rerr)
		}
		out = append(out, GeneratedFile{Path: "Core/Src/" + path.Base(pack.SystemSrc), Content: bytesToStringNoCopy(data)})
	}
	// HAL configuration template copied as the project's real config header.
	confBase := "stm32" + strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(pack.HalFamily), "stm32"), "xx") + "xx_hal_conf.h"
	confRel := path.Join(pack.HalInc, strings.TrimSuffix(confBase, ".h")+"_template.h")
	data, rerr := sdkPackReadFileOpts(pack, confRel, allowPackFetch)
	if rerr != nil {
		return nil, nil, fmt.Errorf("SDK %s 缺少 HAL 配置模板: %w", pack.Name, rerr)
	}
	confContent := bytesToStringNoCopy(data)
	if neededHAL != nil {
		var disabled []string
		confContent, disabled = pruneHALConfTemplate(confContent, neededHAL)
		if len(disabled) > 0 {
			change := fmt.Sprintf("Disabled %d unused HAL_*_MODULE_ENABLED macros to match pruned Drivers/ sources", len(disabled))
			confContent = insertTileMCUModNotice(confContent, "c", confRel, pack, []string{change})
			report.ModNotes = append(report.ModNotes, sdkModifiedFileNote{
				ExportPath:     "Core/Inc/" + confBase,
				BaseVendorFile: confRel,
				Changes:        []string{change},
			})
		}
	}
	out = append(out, GeneratedFile{Path: "Core/Inc/" + confBase, Content: confContent})
	// Startup + linker from the SDK pack.
	if strings.TrimSpace(target.GCCStartup) != "" {
		data, rerr := sdkPackReadFileOpts(pack, target.GCCStartup, allowPackFetch)
		if rerr != nil {
			return nil, nil, fmt.Errorf("SDK %s 缺少 GCC 启动文件 %s: %w", pack.Name, target.GCCStartup, rerr)
		}
		orig := bytesToStringNoCopy(data)
		// ST's GNU startup templates branch to a CRC-provided `entry`
		// alias; in a standalone project the C entry point is `main`.
		content := sdkEntryBranchRe.ReplaceAllString(orig, "bl main")
		exportPath := "Core/Startup/gcc/" + path.Base(target.GCCStartup)
		if content != orig {
			change := "Replaced standalone startup branch target `bl entry` with `bl main`"
			content = appendTileMCUModNotice(content, "c", target.GCCStartup, pack, []string{change})
			report.ModNotes = append(report.ModNotes, sdkModifiedFileNote{
				ExportPath:     exportPath,
				BaseVendorFile: target.GCCStartup,
				Changes:        []string{change},
			})
		}
		out = append(out, GeneratedFile{Path: exportPath, Content: content})
	}
	if strings.TrimSpace(target.ARMStartup) != "" {
		data, rerr := sdkPackReadFileOpts(pack, target.ARMStartup, allowPackFetch)
		if rerr != nil {
			return nil, nil, fmt.Errorf("SDK %s 缺少 ARM 启动文件 %s: %w", pack.Name, target.ARMStartup, rerr)
		}
		orig := bytesToStringNoCopy(data)
		tuned := tuneCortexMStartupStack(orig, layout.RAMKB)
		exportPath := "Core/Startup/arm/" + path.Base(target.ARMStartup)
		if tuned != orig {
			change := fmt.Sprintf("Tuned Stack_Size for target MCU RAM (%d KB)", layout.RAMKB)
			tuned = appendTileMCUModNotice(tuned, "armasm", target.ARMStartup, pack, []string{change})
			report.ModNotes = append(report.ModNotes, sdkModifiedFileNote{
				ExportPath:     exportPath,
				BaseVendorFile: target.ARMStartup,
				Changes:        []string{change},
			})
		}
		out = append(out, GeneratedFile{
			Path:    exportPath,
			Content: tuned,
		})
	}
	linkerPath := "Core/Linker/generated_flash.ld"
	linkerContent := gnuLinkerScript(layout)
	if strings.TrimSpace(target.Linker) != "" {
		data, rerr := sdkPackReadFileOpts(pack, target.Linker, allowPackFetch)
		if rerr != nil {
			return nil, nil, fmt.Errorf("SDK %s 缺少链接脚本 %s: %w", pack.Name, target.Linker, rerr)
		}
		orig := bytesToStringNoCopy(data)
		tuned := tuneGNULinkerStack(orig, layout.RAMKB)
		exportPath := "Core/Linker/" + path.Base(target.Linker)
		if tuned != orig {
			change := fmt.Sprintf("Tuned _Min_Stack_Size for target MCU RAM (%d KB)", layout.RAMKB)
			tuned = insertTileMCUModNotice(tuned, "c", target.Linker, pack, []string{change})
			report.ModNotes = append(report.ModNotes, sdkModifiedFileNote{
				ExportPath:     exportPath,
				BaseVendorFile: target.Linker,
				Changes:        []string{change},
			})
		}
		out = append(out, GeneratedFile{
			Path:    exportPath,
			Content: tuned,
		})
		linkerPath = exportPath
	}
	_ = linkerPath
	_ = linkerContent
	return out, report, nil
}

func applyRealSDKProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget) *GeneratedProject {
	return applyRealSDKProjectOpts(p, base, pack, targetKey, target, true)
}

func applyRealSDKProjectOpts(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget, allowPackFetch bool) *GeneratedProject {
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
	legacySPL := hasLegacyStdPeriphTree(p)
	prebuiltLibs := projectPrebuiltLibs(p)
	useGCCFreeRTOSPort := importedUsesARMCCFreeRTOSPort(p) && strings.Contains(strings.ToLower(chip.Core), "m3")
	halCompat := importedHasCompatHALHeader(p)
	chipFamily := ""
	if m := reSTM32Family.FindStringSubmatch(strings.ToLower(p.Chip)); len(m) > 1 {
		chipFamily = m[1] + m[2]
	}
	useSPLF1Fallback := usesSPLF1Fallback(p)
	if p.PreserveSourceTree {
		for _, src := range layout.Sources {
			if !strings.HasPrefix(src, "../") {
				continue
			}
			low := strings.ToLower(src)
			base := filepath.Base(low)
			cleanRel := strings.TrimPrefix(filepath.ToSlash(src), "../")
			if importedEntryMainFiles(p)[cleanRel] ||
				strings.Contains(low, "/drivers/") || strings.Contains(low, "/cmsis/") ||
				strings.Contains(low, "/middlewares/") || strings.Contains(low, "/startup") ||
				strings.Contains(low, "system_stm32") ||
				strings.HasPrefix(base, "core_cm") ||
				base == "syscalls.c" ||
				(!halCompat && (base == "stm32f10x_flash.c" || base == "stm32f10x_flash_ex.c")) ||
				(useGCCFreeRTOSPort && base == "port.c" && strings.Contains(low, "freertos")) ||
				(!halCompat && strings.Contains(low, "_fwlib/") && strings.HasSuffix(base, "_flash.c")) {
				continue
			}
			if chipFamily != "" {
				if fm := reSTM32FileFamily.FindStringSubmatch(base); len(fm) > 1 && fm[1]+fm[2] != chipFamily {
					continue
				}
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
	if useSPLF1Fallback {
		if err := addLegacySPLF1Fallback(origUserSources, allowPackFetch, add); err != nil {
			base.Warnings = append(base.Warnings, "未加载外部 STM32F10x 标准外设库支持包（st-spl-f1）："+err.Error())
		}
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
	realMain := ""
	for _, f := range base.Files {
		if skipPortable(f.Path) {
			continue
		}
		path := strings.ReplaceAll(f.Path, "tile_", "bsp_")
		if path == "Core/Src/main.c" {
			origMain = f.Content
			realMain = fixRealMainSource(f.Content, halHeader, legacySPL, importedHasCompatHALHeader(p))
			if p.PreserveSourceTree {
				realMain = stripStaticForFuncs(realMain, allImportedStaticHelperNames(p))
				realMain = stripStaticGlobalLines(realMain)
			}
			add(path, realMain)
			continue
		}
		content := renamePortableSymbols(f.Content)
		if path == "Core/Inc/bsp_hal.h" {
			content = fixRealBSPHeader(content)
		}
		if path == "Core/Inc/bsp_app_config.h" && p.PreserveSourceTree {
			content = stripImportedHeaderIncludes(content, p)
		}
		if path == "Core/Inc/blocks.h" {
			content = pruneImportedRoutinePrototypes(content, p)
		}
		add(path, content)
	}
	// If main.c was not in base (defensive), add a minimal one.
	if !emitted["Core/Src/main.c"] {
		add("Core/Src/main.c", "#include \""+halHeader+"\"\n#include \"bsp_hal.h\"\nint main(void)\n{\n    HAL_Init();\n    SystemClock_Config();\n    bsp_platform_init();\n    while (1) { }\n}\n")
	}
	// BSP source and regenerated portable headers.
	add("Core/Inc/bsp_hal.h", fixRealBSPHeader(renamePortableSymbols(lazyChunkString(lazyAssetKindCodegenTemplates, "tileHalHeader"))))
	add("Core/Inc/bsp_model_ids.h", renamePortableSymbols(mustBaseFile(base, "Core/Inc/tile_model_ids.h")))
	appConfig := renamePortableSymbols(mustBaseFile(base, "Core/Inc/tile_app_config.h"))
	if p.PreserveSourceTree {
		appConfig = stripImportedHeaderIncludes(appConfig, p)
	}
	add("Core/Inc/bsp_app_config.h", appConfig)
	if halCompat {
		// Projects with their own hal_compat shim target StdPeriph directly;
		// compiling the real HAL driver alongside the shim duplicates every
		// HAL symbol. Keep the shim and add only a tiny BSP entry stub.
		add("Core/Src/tilemcu_bsp_compat.c", realGCCCompatBSPStub)
	} else {
		add("Core/Src/bsp_stm32.c", bspSTM32SourceForProject(p))
		add("Core/Src/syscalls_gcc.c", lazyChunkString(lazyAssetKindCodegenTemplates, "realGCCSyscallsSource"))
	}
	if legacySPL || halCompat {
		add("Core/Inc/tilemcu_legacy_compat.h", lazyChunkString(lazyAssetKindCodegenTemplates, "realGCCLegacyCompatHeader"))
	}
	add("Core/Src/tilemcu_cmsis_gcc.c", lazyChunkString(lazyAssetKindCodegenTemplates, "realGCCCMSISIntrinsics"))
	if len(prebuiltLibs) > 0 {
		add("Core/Src/tilemcu_armcc_libio.c", lazyChunkString(lazyAssetKindCodegenTemplates, "realGCCARMCCLibCompat"))
	}
	if useGCCFreeRTOSPort {
		// ARMCC/Keil FreeRTOS ports use __asm void { ... } blocks that GCC
		// cannot parse. Load the official FreeRTOS GCC Cortex-M3 port from the
		// external freertos-kernel-cm3 SDK pack (never embedded in TileMCU)
		// while preserving its vendor license files verbatim.
		if portC, portmacroH, legalFiles, _, err := loadExternalFreeRTOSCM3Port(allowPackFetch); err == nil {
			add("Core/Inc/portmacro.h", portmacroH)
			add("Core/Src/freertos_port_gcc.c", portC)
			for rel, content := range legalFiles {
				add("Drivers/freertos-kernel-cm3/"+rel, content)
			}
		} else {
			base.Warnings = append(base.Warnings, "未加载外部 FreeRTOS GCC 移植支持包（freertos-kernel-cm3）："+err.Error())
		}
	}
	// Folder-imported projects: original main.c is excluded from the build so
	// its main() does not collide with the generated main(). Keep a build-only
	// copy with main renamed so helper functions/globals in that file remain
	// available to the generated block code.
	if p.PreserveSourceTree {
		constIntValues := collectImportedConstInts(p.ImportedFiles)
		for i, m := range importedMainBuildSources(p) {
			m = fixGCCFileScopeConstInts(m)
			m = fixGCCExternConstInts(m, constIntValues)
			m = stripPutcharFunctionDef(m)
			name := "Core/Src/imported_main.c"
			if i > 0 {
				name = fmt.Sprintf("Core/Src/imported_main_%d.c", i+1)
			}
			add(name, m)
		}
	}
	// SDK files (with on-demand HAL driver pruning while preserving all vendor
	// headers, licenses, directory layout, and unmodified source files).
	neededHAL := collectNeededHALModules(p, out)
	sdkFiles, sdkReport, err := sdkCopyFilesOpts(pack, target, targetKey, layout, base, neededHAL, allowPackFetch)
	if err != nil {
		if isBrowserRuntime() || sdkPackIsVirtual(pack) {
			fallback := applyCMSISFallbackProjectOpts(p, base, chip, allowPackFetch)
			fallback.Warnings = []string{"芯片支持包加载失败，已回退到 ARM CMSIS 标准工程：" + err.Error()}
			return fallback
		}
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
		if f.Path == "Core/Src/tilemcu_armcc_libio.c" {
			continue // GNU link compatibility only; Keil already has the ARM runtime
		}
		if strings.HasPrefix(f.Path, "Drivers/") {
			if strings.HasSuffix(strings.ToLower(f.Path), "_template.c") {
				continue
			}
			if legacySPL && strings.Contains(strings.ToLower(filepath.Base(f.Path)), "hal_flash") {
				// Legacy StdPeriph projects use SPL flash routines; compiling the
				// HAL flash module as well duplicates FLASH_WaitForLastOperation.
				continue
			}
			if !halCompat {
				halSources = append(halSources, f.Path)
			}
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
	if halCompat {
		// hal_compat projects provide their own newlib retarget (e.g. _write in bsp_uart.c).
		gnuCoreSources = append([]string{}, coreSources...)
	}
	if len(prebuiltLibs) > 0 {
		gnuCoreSources = append(gnuCoreSources, "Core/Src/tilemcu_armcc_libio.c")
	}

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
	if legacySPL || halCompat {
		addDef("USE_STDPERIPH_DRIVER")
		if d := legacySPLDensityDefine(p.Chip); d != "" {
			addDef(d)
		}
	}
	for _, d := range p.Settings.Defines {
		addDef(d)
	}
	includes := []string{
		"Core/Inc", "Drivers",
		pack.HalInc, pack.HalInc + "/Legacy", pack.DeviceInc, pack.CMSISInc,
	}
	if p.PreserveSourceTree {
		// Keep the original project's include directories resolvable from
		// TileMCU/ (they point at ../Source etc. in the export root).
		includes = append(includes, buildIncludePaths(p)...)
	}
	if useSPLF1Fallback {
		// Appended last so project-local headers always win; lets legacy
		// StdPeriph projects whose shared Libraries folder was not part of the
		// imported folder still resolve stm32f10x*.h and the driver sources.
		includes = append(includes, "Core/Inc/spl")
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
	add("Makefile", realMakefile(work, layout, gccStartup, linkerPath, gnuCoreSources, halSources, defsList(defines), cleanIncludes, prebuiltLibs))
	add("CMakeLists.txt", realCMakeLists(work, layout, gccStartup, linkerPath, gnuCoreSources, halSources, defines, cleanIncludes, prebuiltLibs))
	add("cmake/arm-none-eabi-gcc.cmake", toolchainGNU)
	add("cmake/armclang.cmake", toolchainArmclang)
	uv := keilUVProjX(work, layout, armStartup, scatterPath)
	add("MDK-ARM/"+layout.ProjectName+".uvprojx", uv)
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
	add("README.md", realSDKReadme(p, layout, pack, targetKey, target, gccStartup, linkerPath, scatterPath))
	if sdkReport != nil {
		add("THIRD_PARTY_NOTICES.md", buildThirdPartyNotices(pack, sdkReport.LegalFiles, sdkReport.KeptModules, sdkReport.PrunedModules, sdkReport.ModNotes))
	}

	targetPlatform := effectiveExportTargetKey(p)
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
	target = canonicalExportTarget(target)
	if target == "" {
		target = "keil"
	}
	isIARPath := func(p string) bool { return strings.HasPrefix(p, "EWARM/") }
	isCubeIDEFile := func(p string) bool {
		return p == ".project" || p == ".cproject" || strings.HasPrefix(p, ".settings/")
	}
	isMRSFile := func(p string) bool {
		return p == ".template" || strings.HasSuffix(strings.ToLower(p), ".wvproj")
	}
	isGNUOnly := func(p string) bool {
		return strings.HasPrefix(p, "Core/Startup/gcc/") ||
			(strings.HasPrefix(p, "Core/Linker/") && strings.HasSuffix(strings.ToLower(p), ".ld"))
	}
	isKeilOnly := func(p string) bool {
		return strings.HasPrefix(p, "MDK-ARM/") ||
			strings.HasPrefix(p, "Core/Startup/arm/") ||
			(strings.HasPrefix(p, "Core/Linker/") && strings.HasSuffix(strings.ToLower(p), ".sct"))
	}
	out := make([]GeneratedFile, 0, len(files))
	for _, f := range files {
		p := f.Path
		if isMRSFile(p) && target != "mounriver" {
			continue
		}
		switch target {
		case "keil":
			if p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") ||
				isGNUOnly(p) || isIARPath(p) || isCubeIDEFile(p) {
				continue
			}
		case "cmake":
			if isKeilOnly(p) || isIARPath(p) || isCubeIDEFile(p) || p == "Makefile" {
				continue
			}
		case "makefile":
			if isKeilOnly(p) || isIARPath(p) || isCubeIDEFile(p) ||
				p == "CMakeLists.txt" || strings.HasPrefix(p, "cmake/") {
				continue
			}
		case "iar":
			if isKeilOnly(p) || isCubeIDEFile(p) || isGNUOnly(p) ||
				p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") ||
				isGCCOnlySource(p) {
				continue
			}
		case "stm32cubeide":
			if isKeilOnly(p) || isIARPath(p) ||
				p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") {
				continue
			}
		case "mounriver":
			if isKeilOnly(p) || isIARPath(p) ||
				p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") ||
				strings.HasPrefix(p, ".settings/") {
				continue
			}
		case "platformio":
			if isKeilOnly(p) || isIARPath(p) || isCubeIDEFile(p) ||
				p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") || isGNUOnly(p) {
				continue
			}
		case "vscode", "eclipse-cdt":
			if isKeilOnly(p) || isIARPath(p) || isCubeIDEFile(p) ||
				p == "CMakeLists.txt" || strings.HasPrefix(p, "cmake/") {
				continue
			}
		case "ses", "microchipstudio":
			if isKeilOnly(p) || isIARPath(p) || isCubeIDEFile(p) ||
				p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") || isGNUOnly(p) {
				continue
			}
		case "arduino":
			if isKeilOnly(p) || isIARPath(p) || isCubeIDEFile(p) ||
				p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") ||
				strings.HasPrefix(p, ".vscode/") || strings.HasPrefix(p, ".settings/") || strings.HasPrefix(p, "Setup/") {
				continue
			}
		case "source":
			if isKeilOnly(p) || isIARPath(p) || isCubeIDEFile(p) ||
				p == "CMakeLists.txt" || p == "Makefile" || strings.HasPrefix(p, "cmake/") {
				continue
			}
		}
		out = append(out, f)
	}
	return out
}

func defsList(defs []string) []string { return defs }

// projectPrebuiltLibs returns imported .lib/.a archives to pass to the linker.
// Paths are relative to the TileMCU/ build directory.
func projectPrebuiltLibs(p *Project) []string {
	if p == nil {
		return nil
	}
	out := []string{}
	for rel := range p.ImportedBin {
		low := strings.ToLower(rel)
		if !strings.HasSuffix(low, ".lib") && !strings.HasSuffix(low, ".a") {
			continue
		}
		clean, ok := safeRelPath(rel)
		if !ok {
			continue
		}
		if p.PreserveSourceTree {
			clean = "../" + clean
		}
		out = append(out, clean)
	}
	sort.Strings(out)
	return out
}

// importedUsesARMCCFreeRTOSPort reports whether an imported FreeRTOS project
// uses the Keil/ARMCC assembly port (which arm-none-eabi-gcc cannot compile).
func importedUsesARMCCFreeRTOSPort(p *Project) bool {
	if p == nil || !p.PreserveSourceTree {
		return false
	}
	for rel, text := range p.ImportedFiles {
		low := strings.ToLower(filepath.ToSlash(rel))
		if path.Base(low) != "portmacro.h" || !strings.Contains(low, "freertos") {
			continue
		}
		if strings.Contains(text, "__asm") && !strings.Contains(text, "__GNUC__") &&
			(strings.Contains(text, "__forceinline") || strings.Contains(text, "__asm void") || strings.Contains(text, "__CC_ARM")) {
			return true
		}
	}
	return false
}

var reImportedMainDef = regexp.MustCompile(`(?m)^([ \t]*(?:int|void)[ \t\r\n]+)main([ \t\r\n]*\([^;{}]*\)[ \t\r\n]*\{)`)

// renameImportedMainDefinition turns the imported file's main() into a helper
// function while leaving every other function/global intact.
func renameImportedMainDefinition(src string) (string, bool) {
	m := reImportedMainDef.FindStringSubmatchIndex(src)
	if m == nil {
		return "", false
	}
	out := src[:m[0]] + src[m[2]:m[3]] + "tilemcu_imported_main" + src[m[4]:m[5]] + src[m[1]:]
	return out, true
}

// staticImportedHelperNames returns file-scope static helper function names
// defined in an imported main.c. Their definitions live in the build-only
// imported_main.c copy, so they must lose internal linkage there and in the
// generated main.c prototypes whenever generated main/block code calls them.
func staticImportedHelperNames(src string) map[string]bool {
	names := map[string]bool{}
	for _, f := range ExtractCFunctions(src) {
		if f.Name == "" || f.Name == "main" {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(f.Signature), "static ") {
			names[f.Name] = true
		}
	}
	return names
}

func importedEntryMainFiles(p *Project) map[string]bool {
	files := map[string]bool{}
	if p == nil {
		return files
	}
	for rel := range p.ImportedFiles {
		clean := filepath.ToSlash(rel)
		if path.Base(strings.ToLower(clean)) == "main.c" {
			files[clean] = true
		}
	}
	if main := p.Main(); main != nil && strings.TrimSpace(main.SourceRef) != "" {
		rel := filepath.ToSlash(strings.SplitN(main.SourceRef, ":", 2)[0])
		if _, ok := p.ImportedFiles[rel]; ok {
			files[rel] = true
		}
	}
	return files
}

func allImportedStaticHelperNames(p *Project) map[string]bool {
	names := map[string]bool{}
	if p == nil {
		return names
	}
	entry := importedEntryMainFiles(p)
	for rel, src := range p.ImportedFiles {
		clean := filepath.ToSlash(rel)
		if !entry[clean] {
			continue
		}
		for n := range staticImportedHelperNames(src) {
			names[n] = true
		}
	}
	return names
}

// stripStaticForFuncs removes the leading 'static' keyword from declarations
// and definitions that mention any of the given function names.
func stripStaticForFuncs(src string, names map[string]bool) string {
	if len(names) == 0 || src == "" {
		return src
	}
	quoted := make([]string, 0, len(names))
	for n := range names {
		quoted = append(quoted, regexp.QuoteMeta(n))
	}
	callRe := regexp.MustCompile(`\b(?:` + strings.Join(quoted, "|") + `)\s*\(`)
	lines := strings.Split(src, "\n")
	for i, ln := range lines {
		trimmed := strings.TrimLeft(ln, " \t")
		if !strings.HasPrefix(trimmed, "static ") || !callRe.MatchString(trimmed) {
			continue
		}
		idx := strings.Index(ln, "static")
		if idx < 0 {
			continue
		}
		rest := strings.TrimLeft(ln[idx+len("static"):], " \t")
		lines[i] = ln[:idx] + rest
	}
	return strings.Join(lines, "\n")
}

// importedMainBuildSources returns build-only copies of imported main.c files
// (main renamed, helpers exposed, globals extern'd).
func importedMainBuildSources(p *Project) []string {
	if p == nil {
		return nil
	}
	keys := make([]string, 0, len(p.ImportedFiles))
	for rel := range p.ImportedFiles {
		keys = append(keys, rel)
	}
	sort.Strings(keys)
	entry := importedEntryMainFiles(p)
	out := []string{}
	for _, rel := range keys {
		clean := filepath.ToSlash(rel)
		low := strings.ToLower(clean)
		if !entry[clean] || strings.HasPrefix(low, "tilemcu/") || strings.HasPrefix(low, "extra/") {
			continue
		}
		orig := p.ImportedFiles[rel]
		helpers := staticImportedHelperNames(orig)
		built := shrinkLocalHeaderGlobals(orig, p)
		renamed, ok := renameImportedMainDefinition(built)
		if !ok {
			continue
		}
		built = externifyImportedGlobals(renamed)
		built = stripStaticForFuncs(built, helpers)
		out = append(out, "/* build-only copy of "+clean+": helper functions kept, main renamed, file-scope vars extern'd */\n"+built+"\n")
	}
	return out
}

// addLegacySPLF1Fallback copies the external STM32F10x StdPeriph pack into the
// generated project when the imported folder did not carry its own Library
// tree. Sources already present in the imported project are never duplicated,
// and all vendor license/notice files are preserved verbatim.
func addLegacySPLF1Fallback(origUserSources []string, allowPackFetch bool, add func(string, string)) error {
	incFiles, srcFiles, legalFiles, _, err := loadExternalSPLF1Files(allowPackFetch)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for _, src := range origUserSources {
		existing[strings.ToLower(filepath.Base(strings.ReplaceAll(src, "\\", "/")))] = true
	}
	incNames := make([]string, 0, len(incFiles))
	for name := range incFiles {
		incNames = append(incNames, name)
	}
	sort.Strings(incNames)
	for _, name := range incNames {
		add("Core/Inc/spl/"+name, incFiles[name])
	}
	srcNames := make([]string, 0, len(srcFiles))
	for name := range srcFiles {
		srcNames = append(srcNames, name)
	}
	sort.Strings(srcNames)
	for _, name := range srcNames {
		low := strings.ToLower(name)
		if existing[low] {
			continue
		}
		existing[low] = true
		add("Core/Src/spl/"+name, srcFiles[name])
	}
	legalPaths := make([]string, 0, len(legalFiles))
	for rel := range legalFiles {
		legalPaths = append(legalPaths, rel)
	}
	sort.Strings(legalPaths)
	for _, rel := range legalPaths {
		add("Drivers/st-spl-f1/"+rel, legalFiles[rel])
	}
	return nil
}

// stripImportedHeaderIncludes removes quoted includes of imported project
// headers from the shared generated app-config header. Those headers may
// define globals (legacy Keil style) and are already included by generated
// main.c's business preamble, so repeating them in every TU duplicates data.
func stripImportedHeaderIncludes(src string, p *Project) string {
	if p == nil {
		return src
	}
	bases := map[string]bool{}
	for rel := range p.ImportedFiles {
		low := strings.ToLower(filepath.ToSlash(rel))
		if strings.HasSuffix(low, ".h") && !strings.HasPrefix(low, "tilemcu/") && !strings.HasPrefix(low, "extra/") {
			bases[strings.ToLower(filepath.Base(low))] = true
		}
	}
	reInc := regexp.MustCompile(`^\s*#\s*include\s*"([^"]+)"`)
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		if m := reInc.FindStringSubmatch(ln); len(m) == 2 && bases[strings.ToLower(filepath.Base(m[1]))] {
			out = append(out, "/* TileMCU: \""+m[1]+"\" included by generated main.c */")
			continue
		}
		out = append(out, ln)
	}
	return strings.Join(out, "\n")
}

// shrinkLocalHeaderGlobals replaces quoted local-header includes in a
// build-only translation unit with the header body where file-scope variable
// definitions are downgraded to extern declarations. The generated main.c
// remains the single owner of those definitions, avoiding duplicate symbols
// for legacy Keil projects whose headers define shared globals.
func shrinkLocalHeaderGlobals(src string, p *Project) string {
	if p == nil {
		return src
	}
	byBase := map[string]string{}
	for rel := range p.ImportedFiles {
		clean := filepath.ToSlash(rel)
		low := strings.ToLower(clean)
		if !strings.HasSuffix(low, ".h") || strings.HasPrefix(low, "tilemcu/") || strings.HasPrefix(low, "extra/") {
			continue
		}
		base := strings.ToLower(filepath.Base(clean))
		if _, exists := byBase[base]; exists {
			byBase[base] = "" // ambiguous basename: leave include untouched
		} else {
			byBase[base] = rel
		}
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	reInc := regexp.MustCompile(`^\s*#\s*include\s*"([^"]+)"`)
	for _, ln := range lines {
		m := reInc.FindStringSubmatch(ln)
		if len(m) != 2 {
			out = append(out, ln)
			continue
		}
		rel := byBase[strings.ToLower(filepath.Base(m[1]))]
		if rel == "" {
			out = append(out, ln)
			continue
		}
		hdr := p.ImportedFiles[rel]
		ext := externifyImportedGlobals(hdr)
		if ext == hdr {
			out = append(out, ln)
			continue
		}
		out = append(out, "/* TileMCU: local header \""+m[1]+"\" inlined with shared globals extern'd */")
		out = append(out, ext)
	}
	return strings.Join(out, "\n")
}

var reProtoIdent = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

var importedProtoPrimitiveTypes = map[string]bool{
	"void": true, "char": true, "short": true, "int": true, "long": true,
	"float": true, "double": true, "signed": true, "unsigned": true,
	"const": true, "volatile": true, "restrict": true, "static": true,
	"extern": true, "inline": true, "register": true,
	"int8_t": true, "uint8_t": true, "int16_t": true, "uint16_t": true,
	"int32_t": true, "uint32_t": true, "int64_t": true, "uint64_t": true,
	"int_least8_t": true, "uint_least8_t": true, "int_least16_t": true, "uint_least16_t": true,
	"int_least32_t": true, "uint_least32_t": true, "int_least64_t": true, "uint_least64_t": true,
	"int_fast8_t": true, "uint_fast8_t": true, "int_fast16_t": true, "uint_fast16_t": true,
	"int_fast32_t": true, "uint_fast32_t": true, "int_fast64_t": true, "uint_fast64_t": true,
	"intptr_t": true, "uintptr_t": true, "intmax_t": true, "uintmax_t": true,
	"size_t": true, "ssize_t": true, "ptrdiff_t": true, "bool": true, "_Bool": true,
}

// importedProtoSignatureSafe reports whether a prototype uses only builtin /
// standard integer types. Prototypes mentioning project-specific typedefs are
// skipped: their declaring header already covers the definition in the
// original source tree, while blocks.h cannot know include order.
func importedProtoSignatureSafe(sig string) bool {
	s := strings.TrimSpace(sig)
	lp := strings.Index(s, "(")
	rp := strings.LastIndex(s, ")")
	if lp < 0 || rp <= lp {
		return false
	}
	head := s[:lp]
	name := functionNameFromSignature(s)
	if name == "" {
		return false
	}
	// Remove trailing function name from the return type tokens.
	head += " "
	head = strings.Replace(head, name, " ", 1)
	for _, tok := range reProtoIdent.FindAllString(head, -1) {
		if !importedProtoPrimitiveTypes[tok] {
			return false
		}
	}
	params := s[lp+1 : rp]
	if strings.ContainsAny(params, "()") {
		return false
	}
	for _, p := range strings.Split(params, ",") {
		p = strings.TrimSpace(p)
		if p == "" || p == "void" {
			continue
		}
		p = strings.TrimSuffix(p, "...")
		if strings.TrimSpace(p) == "" || strings.Contains(p, "...") {
			continue
		}
		toks := reProtoIdent.FindAllString(p, -1)
		if len(toks) == 0 {
			continue
		}
		if len(toks) == 1 {
			if !importedProtoPrimitiveTypes[toks[0]] {
				return false
			}
			continue
		}
		// All identifiers except a trailing parameter name must be known types.
		for _, tok := range toks[:len(toks)-1] {
			if !importedProtoPrimitiveTypes[tok] {
				return false
			}
		}
		last := toks[len(toks)-1]
		if !importedProtoPrimitiveTypes[last] {
			// Treat the last token as a parameter name only if a real type token
			// appears before it (const/volatile alone do not count).
			hasType := false
			for _, tok := range toks[:len(toks)-1] {
				if importedProtoPrimitiveTypes[tok] && tok != "const" && tok != "volatile" && tok != "restrict" && tok != "static" && tok != "extern" && tok != "inline" && tok != "register" {
					hasType = true
					break
				}
			}
			if !hasType {
				return false
			}
		}
	}
	return true
}

var reStaticImportedFunc = regexp.MustCompile(`(?m)\bstatic\s+[^;={}\n]*?\b([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

func importedStaticFunctionNames(p *Project) map[string]bool {
	out := map[string]bool{}
	if p == nil {
		return out
	}
	for _, src := range p.ImportedFiles {
		for _, m := range reStaticImportedFunc.FindAllStringSubmatch(src, -1) {
			if len(m) == 2 {
				out[m[1]] = true
			}
		}
	}
	return out
}

// pruneImportedRoutinePrototypes removes declarations in blocks.h for imported
// functions whose signatures reference unknown project types or conflict with
// another overload/declaration of the same name. The original headers already
// provide the real declarations for imported translation units.
func pruneImportedRoutinePrototypes(header string, p *Project) string {
	if p == nil {
		return header
	}
	sigsByName := map[string]map[string]bool{}
	for _, r := range p.Routines {
		if !r.Imported {
			continue
		}
		sig := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(r.Signature), ";"))
		if sig == "" {
			continue
		}
		name := functionNameFromSignature(sig)
		if name == "" {
			continue
		}
		if sigsByName[name] == nil {
			sigsByName[name] = map[string]bool{}
		}
		sigsByName[name][sig] = true
	}
	staticFuncs := importedStaticFunctionNames(p)
	lines := strings.Split(header, "\n")
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "/* 原始源码提供定义：") && i+1 < len(lines) {
			sig := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(lines[i+1]), ";"))
			name := functionNameFromSignature(sig)
			if len(sigsByName[name]) > 1 || !importedProtoSignatureSafe(sig) || staticFuncs[name] {
				i++ // drop both comment and prototype line
				continue
			}
			out = append(out, lines[i], lines[i+1])
			i++
			continue
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

// externifyImportedGlobals converts non-static file-scope variable definitions
// in a build-only copy of an imported main.c into extern declarations. The
// generated main.c already carries those definitions in BusinessCode, so
// keeping them in both translation units would cause multiple-definition link
// errors. Helper functions in the copy still see the shared definitions.
func importedExternDecl(stmt string) (string, bool) {
	clean := strings.TrimSpace(stripCComments(stmt))
	clean = strings.TrimSpace(strings.TrimSuffix(clean, ";"))
	if clean == "" || strings.HasPrefix(clean, "#") ||
		strings.HasPrefix(clean, "typedef ") || strings.HasPrefix(clean, "extern ") ||
		strings.HasPrefix(clean, "using ") || strings.Contains(clean, "(") {
		return "", false
	}
	declPart := clean
	if eq := strings.Index(clean, "="); eq >= 0 {
		declPart = strings.TrimSpace(clean[:eq])
	} else if strings.ContainsAny(clean, "{}") {
		// struct/union/enum type definition with a variable after the closing brace
		return "", false
	}
	declPart = strings.TrimSpace(declPart)
	if strings.HasPrefix(declPart, "static ") {
		declPart = strings.TrimSpace(strings.TrimPrefix(declPart, "static "))
	}
	if declPart == "" || strings.ContainsAny(declPart, "{}=,()") {
		return "", false
	}
	return "extern " + declPart + ";", true
}

func externifyImportedGlobals(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	n := len(src)
	var out strings.Builder
	lastCopy := 0
	stmtStart := 0
	for i := 0; i < n; {
		c := src[i]
		if i+1 < n && c == '/' && src[i+1] == '/' {
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < n && c == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < n {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		if preprocLineAt(src, i) {
			i = skipPreprocLine(src, i)
			stmtStart = i
			continue
		}
		if c == '{' {
			if _, _, isFn := parseFuncHeader(src[stmtStart:i]); isFn {
				closeIdx, found := findMatchingBrace(src, i)
				if !found {
					break
				}
				i = closeIdx + 1
				stmtStart = i
				continue
			}
			// Brace initializer (or struct/union body) inside a top-level
			// declaration: skip over it but keep scanning for the final ';'.
			closeIdx, found := findMatchingBrace(src, i)
			if !found {
				break
			}
			i = closeIdx + 1
			continue
		}
		if c == ';' {
			stmt := src[stmtStart : i+1]
			if repl, ok := importedExternDecl(stmt); ok {
				out.WriteString(src[lastCopy:stmtStart])
				out.WriteString(repl)
				lastCopy = i + 1
			}
			i++
			stmtStart = i
			continue
		}
		if c == '}' {
			i++
			stmtStart = i
			continue
		}
		i++
	}
	out.WriteString(src[lastCopy:])
	return out.String()
}

// stripStaticGlobalLines removes the leading static keyword from file-scope
// variable definitions in the generated main.c so that imported_main.c's
// extern declarations share a single instance instead of duplicating RAM.
func stripStaticGlobalLines(src string) string {
	lines := strings.Split(src, "\n")
	for i, ln := range lines {
		if !strings.HasPrefix(ln, "static ") {
			continue
		}
		if strings.Contains(ln, "(") {
			continue // function prototype (handled separately)
		}
		lines[i] = strings.TrimLeft(strings.TrimPrefix(ln, "static"), " \t")
	}
	return strings.Join(lines, "\n")
}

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

func realMakefile(p *Project, l platformLayout, startup, linker string, coreSources, halSources, defines, includes, prebuiltLibs []string) string {
	cpu := gccCPUFlag(l.Core)
	libArgs := ""
	if len(prebuiltLibs) > 0 {
		libArgs = " -Wl,--start-group " + strings.Join(prebuiltLibs, " ") + " -Wl,--end-group"
	}
	var b strings.Builder
	b.WriteString("# TileMCU real vendor SDK project - GNU Arm Embedded Makefile\n")
	b.WriteString("# SDK: " + l.SDKName + " | Chip: " + l.Device + " | Macro: " + l.DeviceMacro + "\n")
	b.WriteString("PROJECT := " + l.ProjectName + "\n")
	b.WriteString("CC = arm-none-eabi-gcc\n")
	b.WriteString("OBJCOPY = arm-none-eabi-objcopy\n")
	b.WriteString("SIZE = arm-none-eabi-size\n")
	commonFlag := "-fcommon"
	if len(prebuiltLibs) > 0 {
		// With an external prebuilt archive, a local tentative global (common)
		// would let the linker pull a duplicate archive member; make local
		// definitions strong so only genuinely missing objects come from .lib.
		commonFlag = "-fno-common"
	}
	b.WriteString("CFLAGS := -mcpu=" + cpu + " -mthumb -std=" + p.Settings.CStandard + " " + gccOptFlag(p.Settings.OptLevel) + " -Wall -Wextra -Wno-unused-parameter -Wno-error=implicit-function-declaration -Wno-error=int-conversion " + commonFlag + " -ffunction-sections -fdata-sections")
	if hasLegacyStdPeriphTree(p) || importedHasCompatHALHeader(p) {
		b.WriteString(" -include Core/Inc/tilemcu_legacy_compat.h")
	}
	b.WriteString(" -D" + strings.Join(defines, " -D") + "\n")
	incArgs := make([]string, 0, len(includes))
	for _, inc := range includes {
		incArgs = append(incArgs, "-I"+quoteBuildPath(inc))
	}
	b.WriteString("INCLUDES := " + strings.Join(incArgs, " ") + "\n")
	b.WriteString("CORE_SRC := " + quoteBuildPathList(coreSources) + "\n")
	b.WriteString("HAL_SRC := " + quoteBuildPathList(halSources) + "\n")
	b.WriteString("ASM_SRC := " + quoteBuildPath(startup) + "\n")
	b.WriteString("LDSCRIPT := " + quoteBuildPath(linker) + "\n")
	b.WriteString("LDFLAGS := -mcpu=" + cpu + " -mthumb -T $(LDSCRIPT) -Wl,--gc-sections -Wl,-Map=$(PROJECT).map -Wl,--no-warn-rwx-segments -specs=nano.specs -specs=nosys.specs -lm\n\n")
	b.WriteString("all: $(PROJECT).elf $(PROJECT).bin\n\n")
	b.WriteString("$(PROJECT).elf: $(CORE_SRC) $(HAL_SRC) $(ASM_SRC) $(LDSCRIPT)\n\t$(CC) $(CFLAGS) $(INCLUDES) -x assembler-with-cpp $(ASM_SRC) -x none $(CORE_SRC) $(HAL_SRC)" + libArgs + " $(LDFLAGS) -o $@\n\t$(SIZE) $@\n\n")
	b.WriteString("$(PROJECT).bin: $(PROJECT).elf\n\t$(OBJCOPY) -O binary $< $@\n\n")
	b.WriteString("clean:\n\t-$(RM) $(PROJECT).elf $(PROJECT).bin $(PROJECT).map\n")
	b.WriteString("size: all\n\t$(SIZE) $(PROJECT).elf\n")
	b.WriteString("flash: all\n\tst-flash write $(PROJECT).bin 0x08000000\n")
	return b.String()
}

// quoteBuildPath wraps GNU make/CMake arguments containing spaces (vendor
// SDK include directories such as "Board Support/Common/Include") so the
// generated Makefile does not split one -I path into several arguments.
func quoteBuildPath(s string) string {
	if s == "" || !strings.ContainsAny(s, " \t\"'$") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

func quoteBuildPathList(items []string) string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, quoteBuildPath(it))
	}
	return strings.Join(out, " ")
}

func cmakeQuoteArg(s string) string {
	if s == "" || !strings.ContainsAny(s, " \t\"") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

func prefixAll(items []string, prefix string) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, prefix+it)
	}
	return out
}

func realCMakeLists(p *Project, l platformLayout, startup, linker string, coreSources, halSources, defines, includes, prebuiltLibs []string) string {
	var b strings.Builder
	b.WriteString("# TileMCU real vendor SDK project (CMake + GNU Arm GCC)\n")
	b.WriteString("cmake_minimum_required(VERSION 3.16)\n")
	b.WriteString("set(CMAKE_TOOLCHAIN_FILE \"${CMAKE_CURRENT_SOURCE_DIR}/cmake/arm-none-eabi-gcc.cmake\" CACHE STRING \"toolchain\" FORCE)\n")
	b.WriteString("project(" + l.ProjectName + " LANGUAGES C ASM)\n")
	b.WriteString("set(CMAKE_C_STANDARD 11)\n")
	b.WriteString("set(MCU_FLAGS -mcpu=" + gccCPUFlag(l.Core) + " -mthumb)\n")
	compatFlag := ""
	if hasLegacyStdPeriphTree(p) || importedHasCompatHALHeader(p) {
		compatFlag = " -include ${CMAKE_CURRENT_SOURCE_DIR}/Core/Inc/tilemcu_legacy_compat.h"
	}
	commonFlag := "-fcommon"
	if len(prebuiltLibs) > 0 {
		commonFlag = "-fno-common"
	}
	b.WriteString("set(CMAKE_C_FLAGS \"${MCU_FLAGS} -O2 -Wall -Wextra -Wno-unused-parameter -Wno-error=implicit-function-declaration -Wno-error=int-conversion " + commonFlag + " " + strings.TrimSpace(compatFlag) + " -ffunction-sections -fdata-sections\")\n")
	b.WriteString("set(CMAKE_ASM_FLAGS \"${MCU_FLAGS} -x assembler-with-cpp\")\n")
	b.WriteString("set(PROJECT_SOURCES\n")
	for _, s := range append(append([]string{}, coreSources...), halSources...) {
		b.WriteString("    " + cmakeQuoteArg(s) + "\n")
	}
	b.WriteString("    " + cmakeQuoteArg(startup) + "\n")
	b.WriteString(")\n")
	b.WriteString("add_executable(${PROJECT_NAME} ${PROJECT_SOURCES})\n")
	b.WriteString("target_include_directories(${PROJECT_NAME} PRIVATE\n")
	for _, inc := range includes {
		b.WriteString("    " + cmakeQuoteArg("${CMAKE_CURRENT_SOURCE_DIR}/"+inc) + "\n")
	}
	b.WriteString(")\n")
	for _, d := range defines {
		b.WriteString("target_compile_definitions(${PROJECT_NAME} PRIVATE " + d + ")\n")
	}
	b.WriteString("target_link_options(${PROJECT_NAME} PRIVATE -T ${CMAKE_CURRENT_SOURCE_DIR}/" + linker + " -Wl,--gc-sections -Wl,-Map=${CMAKE_BINARY_DIR}/${PROJECT_NAME}.map -Wl,--no-warn-rwx-segments -specs=nano.specs -specs=nosys.specs)\n")
	if len(prebuiltLibs) > 0 {
		b.WriteString("target_link_libraries(${PROJECT_NAME} PRIVATE -Wl,--start-group")
		for _, lib := range prebuiltLibs {
			b.WriteString(" ${CMAKE_CURRENT_SOURCE_DIR}/" + lib)
		}
		b.WriteString(" -Wl,--end-group m)\n")
	} else {
		b.WriteString("target_link_libraries(${PROJECT_NAME} PRIVATE m)\n")
	}
	return b.String()
}

func realSDKReadme(p *Project, l platformLayout, pack *SDKPack, deviceMacro string, target SDKTarget, gccStartup, linkerPath, scatterPath string) string {
	var b strings.Builder
	b.WriteString("# " + p.Name + "\n\n")
	b.WriteString("目标平台：**厂商 SDK 工程**。\n\n")
	b.WriteString("- 芯片：" + p.Chip + "（CMSIS 宏 `" + deviceMacro + "`，内核 " + l.Core + "）\n")
	b.WriteString("- SDK 插件：" + pack.Name + "（" + pack.ID + "）\n")
	b.WriteString("- SDK 来源：" + pack.Source + "\n")
	b.WriteString("- SDK 许可：" + pack.License + "\n")
	b.WriteString("- 板级支持：" + "Core/Src/bsp_stm32.c，直接调用 ST 官方 HAL（HAL_GPIO/HAL_UART/HAL_I2C/HAL_SPI/HAL_ADC/HAL_TIM 等）\n")
	b.WriteString("- 启动文件：" + gccStartup + "（GNU） / Core/Startup/arm/（Keil ARMCLANG） / EWARM/startup_*.s（IAR）\n")
	b.WriteString("- 链接脚本：" + linkerPath + "（GNU） / Core/Linker/*.sct（Keil） / EWARM/" + l.ProjectName + ".icf（IAR）\n")
	b.WriteString("- 当前导出目标：" + ExportTargetLabel(effectiveExportTargetKey(p)) + "\n\n")
	b.WriteString("## 目录\n\n")
	b.WriteString("- `Core/Src/main.c`：初始化 HAL、SystemClock_Config()、BSP 与外设逻辑；主循环不会返回。\n")
	b.WriteString("- `Core/Src/blocks.c`：积木生成的业务代码，调用 `bsp_hal.h` 接口。\n")
	b.WriteString("- `Core/Src/bsp_stm32.c`：真实 STM32 HAL BSP 实现（GPIO/EXTI/UART 中断/AT 指令/I2C/SPI/ADC/PWM）。\n")
	b.WriteString("- `Core/Inc/stm32*_hal_conf.h`：ST 官方 HAL 配置。\n")
	b.WriteString("- `Drivers/STM32*_HAL_Driver/`：ST 官方 HAL 驱动源码与头文件。\n")
	b.WriteString("- `Drivers/CMSIS/`：ARM CMSIS Core 与 ST 设备头文件。\n")
	b.WriteString("- `MDK-ARM/" + l.ProjectName + ".uvprojx`：Keil MDK ARMCLANG（AC6）工程，显式指定 scatter 文件并写入 IROM/IRAM 内存布局。\n")
	b.WriteString("- `CMakeLists.txt` + `cmake/arm-none-eabi-gcc.cmake`：GNU Arm GCC CMake 工程。\n")
	b.WriteString("- `Makefile`：GNU Arm GCC 命令行构建（也可自行修改 Make，独立于任何 IDE）。\n")
	b.WriteString("- `EWARM/" + l.ProjectName + ".eww` + `.ewp` + `EWARM/" + l.ProjectName + ".icf`：IAR Embedded Workbench 工程，含芯片选择、宏、IncludePath、启动文件和链接配置。\n")
	b.WriteString("- `.project` + `.cproject` + `.settings/`：STM32CubeIDE（Eclipse 结构）托管构建工程，使用 ST 的 MCU ARM GCC 工具链。\n")
	b.WriteString("- `.project` + `.cproject` + `.template` + `" + l.ProjectName + ".wvproj`：MounRiver Studio 2/3 面向 RISC-V 的 Eclipse CDT 工程（仅当导出目标为 MounRiver Studio 时生成）。\n")
	b.WriteString("- 若导出目标为「仅源码」，只保留 `Core/`、`Drivers/`、`Core/Startup/gcc/` 与 `Core/Linker/*.ld`，不包含任何 IDE 或构建工程文件，可直接导入 VSCode + STM32VSCode 等环境。\n\n")
	b.WriteString("## 编译\n\n")
	b.WriteString("GNU Arm GCC：`make`（生成工程根目录下的 `" + l.ProjectName + ".elf` 与 `.bin`）。\n\n")
	b.WriteString("CMake：`cmake -S . -B build -G \"Unix Makefiles\" && cmake --build build`。\n\n")
	b.WriteString("Keil MDK：打开 `MDK-ARM/" + l.ProjectName + ".uvprojx`，编译器选 ARM Compiler 6（armclang），直接 Build。\n\n")
	b.WriteString("IAR EWARM：打开 `EWARM/" + l.ProjectName + ".eww`，选择 Debug 或 Release 配置，直接 Make。\n\n")
	b.WriteString("STM32CubeIDE：通过 File → Open Projects from File System 打开本工程目录（`.project` + `.cproject`），选择 Debug/Release 直接 Build。\n\n")
	b.WriteString("MounRiver Studio（RISC-V）：在 MRS2 / MRS3 中直接打开 `" + l.ProjectName + ".wvproj`，选择 Release 直接 Build，生成 `obj/" + l.ProjectName + ".hex` 后用 WCH-Link 下载。\n\n")
	b.WriteString("> 若在导出目录之外新增了 SDK 插件，可放在可执行文件同级的 `sdks/` 目录，或在环境变量 `TILEMCU_SDK_DIR` 指定目录；导出时 TileMCU 会自动拷贝真实 HAL/CMSIS 到工程内。\n")
	return b.String()
}

const realGCCCompatBSPStub = `/* Minimal platform entry for projects that ship their own HAL compatibility shim. */
#include "bsp_hal.h"
void bsp_platform_init(void) { }
`
