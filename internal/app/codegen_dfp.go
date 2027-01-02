//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func dfpIsCortexM(core string) bool {
	return strings.Contains(strings.ToLower(core), "cortex-m")
}

func dfpPackFileWanted(rel string) bool {
	if isSDKLegalFile(rel) {
		return true
	}
	low := strings.ToLower(rel)
	for _, ext := range []string{".h", ".c", ".s", ".inc", ".ld", ".sct", ".icf"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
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

// dfpCollectCMSISDSPFilesFromPackOpts reuses the official CMSIS-DSP headers
// bundled with a local DFP (for example the Artery AT32 pack) when a vendor
// device header includes <arm_math.h> for its __CLZ/__REV helpers. The files
// are copied verbatim; nothing is fabricated. Only header files are needed.
func dfpCollectCMSISDSPFilesFromPackOpts(pack *SDKPack, allowPackFetch bool) []GeneratedFile {
	out := []GeneratedFile{}
	if pack == nil || sdkPackUsesSynthesizedSupport(pack) {
		return out
	}
	if sdkPackIsVirtual(pack) && !allowPackFetch && !virtualSDKPackLoaded(pack.ID) {
		return out
	}
	entries, err := sdkPackListFilesOpts(pack, allowPackFetch)
	if err != nil {
		return out
	}
	for _, root := range []string{"drivers/cmsis/dsp/include/", "cmsis/dsp/include/"} {
		for _, e := range entries {
			rel := e.Rel
			if !strings.HasPrefix(strings.ToLower(rel), root) {
				continue
			}
			name := rel[len(root):]
			if name == "" || !strings.HasSuffix(strings.ToLower(name), ".h") {
				continue
			}
			data, err := sdkPackReadFileOpts(pack, rel, allowPackFetch)
			if err != nil {
				continue
			}
			out = append(out, GeneratedFile{Path: "CMSIS/DSP/Include/" + name, Content: string(data)})
		}
		if len(out) > 0 {
			return out
		}
	}
	return out
}

func dfpCMSISDSPFilesOpts(allowPackFetch bool) []GeneratedFile {
	for _, pack := range LoadSDKPacks() {
		if out := dfpCollectCMSISDSPFilesFromPackOpts(pack, allowPackFetch); len(out) > 0 {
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

// dfpFilterSystemSources picks the vendor system_*.c matching the selected
// GCC startup family. Puya PY32F0xx-style packs ship one system file for every
// sub-family; compiling all of them defines SystemInit/SystemCoreClock multiple
// times and pulls in unrelated register macros. When no unambiguous match
// exists the original list is returned unchanged.
func dfpFilterSystemSources(sources []string, gccStartup string, hints ...string) []string {
	sys := make([]string, 0, len(sources))
	for _, s := range sources {
		if strings.HasPrefix(strings.ToLower(filepath.Base(s)), "system_") && strings.HasSuffix(strings.ToLower(s), ".c") {
			sys = append(sys, s)
		}
	}
	if len(sys) <= 1 {
		return sources
	}
	stem := strings.ToLower(strings.TrimSuffix(filepath.Base(gccStartup), filepath.Ext(gccStartup)))
	// Vendor GCC startup files carry prefixes such as startup_arm_startup_
	// (Nordic) and toolchain suffixes such as _keil/_gcc/_iar (SinoWealth).
	for i := 0; i < 3; i++ {
		changed := false
		for _, pre := range []string{"startup_", "arm_startup_"} {
			if strings.HasPrefix(stem, pre) {
				stem = strings.TrimPrefix(stem, pre)
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	for _, suf := range []string{"_keil", "_gcc", "_iar", "_arm", "_ac5", "_ac6"} {
		stem = strings.TrimSuffix(stem, suf)
	}
	core := strings.TrimRight(stem, "x")
	if len(core) < 4 {
		return sources
	}
	devNorm := ""
	if len(hints) > 0 {
		devNorm = reNonAlnumLower.ReplaceAllString(strings.ToLower(strings.TrimSpace(hints[0])), "")
	}
	dirHint := ""
	if len(hints) > 1 {
		d := strings.ToLower(filepath.ToSlash(filepath.Dir(strings.TrimSpace(hints[1]))))
		d = strings.Trim(d, "/")
		for _, suf := range []string{"/include", "/inc"} {
			d = strings.TrimSuffix(d, suf)
		}
		d = strings.Trim(d, "/")
		if strings.Count(d, "/") >= 1 {
			dirHint = "/" + d + "/"
		}
	}
	type candidate struct {
		path  string
		score int
	}
	best := candidate{}
	for _, s := range sys {
		b := strings.ToLower(strings.TrimSuffix(filepath.Base(s), filepath.Ext(s)))
		name := strings.TrimPrefix(b, "system_")
		score := 0
		if devNorm != "" && reNonAlnumLower.ReplaceAllString(name, "") == devNorm {
			score = 130
		}
		switch {
		case name == stem:
			if score < 100 {
				score = 100
			}
		case name == core:
			if score < 95 {
				score = 95
			}
		case len(name) >= 4 && strings.HasPrefix(stem, name):
			if v := 85 + len(name); v > score {
				score = v
			}
		case len(name) >= 4 && strings.HasPrefix(name, core):
			if v := 75 + len(name); v > score {
				score = v
			}
		default:
			gen := core
			if len(gen) > 6 {
				gen = gen[:6]
			}
			// Generic vendor name such as system_<family>xx.c.
			if (name == gen || name == gen+"xx") && score < 60+len(name) {
				score = 60 + len(name)
			}
		}
		if dirHint != "" && strings.Contains(strings.ToLower(filepath.ToSlash(s)), dirHint) {
			score += 40
		}
		if score == 0 {
			continue
		}
		if score > best.score || (score == best.score && (len(s) < len(best.path) || (len(s) == len(best.path) && s < best.path))) {
			best = candidate{path: s, score: score}
		}
	}
	if best.path == "" {
		return sources
	}
	out := make([]string, 0, len(sources)-len(sys)+1)
	for _, s := range sources {
		if !strings.HasPrefix(strings.ToLower(filepath.Base(s)), "system_") || strings.HasSuffix(strings.ToLower(s), ".c") == false {
			out = append(out, s)
		}
	}
	out = append(out, best.path)
	return out
}

var reNonAlnumLower = regexp.MustCompile(`[^a-z0-9]+`)

var (
	reSCCUpdateInline = regexp.MustCompile(`(?m)^\s*(?:static|__STATIC_INLINE|__INLINE)[^\n;]*\bSystemCoreClockUpdate\s*\(`)
	reSCCDecl         = regexp.MustCompile(`(?m)\bextern\s+(?:volatile\s+|__IO\s+|__IOM\s+)*(?:uint32_t|uint32|unsigned\s+int|unsigned\s+long)\s+SystemCoreClock\b`)
	reSCCMacro        = regexp.MustCompile(`(?m)^\s*#\s*define\s+SystemCoreClock\s+([A-Za-z_][A-Za-z0-9_]*)\s*$`)
	reSCCDefGeneric   = regexp.MustCompile(`(?m)^\s*(?:volatile\s+|__IO\s+)*(?:uint32_t|uint32|unsigned\s+int|unsigned\s+long)\s+SystemCoreClock\b\s*(?:=|;|\[)`)
)

// dfpAdaptBSPCMSSource adjusts the generic CMSIS BSP glue for vendor DFPs
// whose system headers behave differently from the STM32/CMSIS default:
//   - Silicon Labs system_*.h defines SystemCoreClockUpdate as a static inline
//     function, so the template's weak definition would be a redefinition.
//   - Some vendor headers never declare SystemCoreClock at all (ADI ADuCM302x/
//     ADuCM355, MindMotion, Megawin, Infineon TLE98xx, SinoWealth SH3xF2xx).
//     A weak fallback definition is emitted only when the DFP provides none, so
//     vendor-strong definitions still win at link time.
func dfpAdaptBSPCMSSource(src string, files []GeneratedFile) string {
	hasInlineUpdate := false
	hasDecl := false
	hasDef := false
	macroTarget := ""
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "SDK/") {
			continue
		}
		low := strings.ToLower(f.Path)
		if strings.HasSuffix(low, ".h") {
			if reSCCUpdateInline.MatchString(f.Content) {
				hasInlineUpdate = true
			}
			if reSCCDecl.MatchString(f.Content) {
				hasDecl = true
			}
			if m := reSCCMacro.FindStringSubmatch(f.Content); len(m) == 2 && macroTarget == "" {
				macroTarget = m[1]
			}
		}
		if strings.HasSuffix(low, ".c") {
			if reSCCDefGeneric.MatchString(f.Content) {
				hasDef = true
			}
			if macroTarget != "" {
				reMacroDef := regexp.MustCompile(`(?m)^\s*(?:volatile\s+|__IO\s+)*(?:uint32_t|uint32|unsigned\s+int|unsigned\s+long|uint32_t)\s+` + regexp.QuoteMeta(macroTarget) + `\b\s*(?:=|;|\[)`)
				if reMacroDef.MatchString(f.Content) {
					hasDef = true
				}
			}
		}
	}
	if hasInlineUpdate {
		src = strings.Replace(src, "extern void SystemCoreClockUpdate(void);\n", "", 1)
		src = strings.Replace(src, "__WEAK void SystemCoreClockUpdate(void)\n{\n}\n", "", 1)
	}
	if macroTarget == "" {
		decl := ""
		if !hasDecl {
			decl += "extern uint32_t SystemCoreClock;\n"
		}
		if !hasDef {
			decl += "__WEAK uint32_t SystemCoreClock = 0U;\n"
		}
		if decl != "" {
			marker := "extern void SystemInit(void);\n"
			src = strings.Replace(src, marker, marker+decl, 1)
		}
	}
	return src
}

var (
	reVendorCFuncDef = regexp.MustCompile(`(?m)^[A-Za-z_][A-Za-z0-9_ \t\*]*\b([A-Za-z_][A-Za-z0-9_]*)[ \t]*\([^;{}]*\)[ \t\r\n]*\{`)
	reVendorCCall    = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)[ \t]*\(`)
)

// dfpVendorSourceClosure includes vendor driver sources that define functions
// called directly by the vendor system_*.c (for example Holtek's
// system_ht32f491x3.c calls crm_auto_step_mode_enable from ht32f491x3_crm.c).
// Only unambiguous definitions inside non-system SDK sources are added.
func dfpVendorSourceClosure(files []GeneratedFile, vendorSources []string) []string {
	defs := map[string][]string{}
	content := map[string]string{}
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "SDK/") || !strings.HasSuffix(strings.ToLower(f.Path), ".c") {
			continue
		}
		content[f.Path] = f.Content
		if strings.HasPrefix(strings.ToLower(filepath.Base(f.Path)), "system_") {
			continue
		}
		for _, m := range reVendorCFuncDef.FindAllStringSubmatch(f.Content, -1) {
			if len(m) == 2 {
				defs[m[1]] = append(defs[m[1]], f.Path)
			}
		}
	}
	if len(defs) == 0 {
		return vendorSources
	}
	selected := map[string]bool{}
	out := append([]string{}, vendorSources...)
	for _, s := range vendorSources {
		selected[s] = true
	}
	for pass := 0; pass < 3; pass++ {
		added := false
		for _, src := range append([]string{}, out...) {
			body, ok := content[src]
			if !ok {
				continue
			}
			for _, m := range reVendorCCall.FindAllStringSubmatch(body, -1) {
				if len(m) != 2 {
					continue
				}
				paths := defs[m[1]]
				if len(paths) != 1 || selected[paths[0]] {
					continue
				}
				selected[paths[0]] = true
				out = append(out, paths[0])
				added = true
			}
		}
		if !added {
			break
		}
	}
	sort.Strings(out)
	return out
}

func dfpSDKHasIdentifier(files []GeneratedFile, ident string) bool {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(ident) + `\b`)
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "SDK/") {
			continue
		}
		low := strings.ToLower(f.Path)
		if (strings.HasSuffix(low, ".c") || strings.HasSuffix(low, ".h")) && re.MatchString(f.Content) {
			return true
		}
	}
	return false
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
	rteSrc := "#ifndef RTE_COMPONENTS_H\n#define RTE_COMPONENTS_H\n/* CMSIS-Pack RTE component selection (all standard peripherals enabled) */\n#define RTE_DEVICE_STDPERIPHERALS_ADC\n#define RTE_DEVICE_STDPERIPH_ADC\n#define RTE_DEVICE_STDPERIPHERALS_BKP\n#define RTE_DEVICE_STDPERIPH_BKP\n#define RTE_DEVICE_STDPERIPHERALS_CAN\n#define RTE_DEVICE_STDPERIPH_CAN\n#define RTE_DEVICE_STDPERIPHERALS_CRC\n#define RTE_DEVICE_STDPERIPH_CRC\n#define RTE_DEVICE_STDPERIPH_DAC\n#define RTE_DEVICE_STDPERIPH_DMA\n#define RTE_DEVICE_STDPERIPHERALS_DMA\n#define RTE_DEVICE_STDPERIPH_EXTI\n#define RTE_DEVICE_STDPERIPHERALS_EXTI\n#define RTE_DEVICE_STDPERIPH_FLASH\n#define RTE_DEVICE_STDPERIPH_GPIO\n#define RTE_DEVICE_STDPERIPHERALS_GPIO\n#define RTE_DEVICE_STDPERIPH_I2C\n#define RTE_DEVICE_STDPERIPHERALS_I2C\n#define RTE_DEVICE_STDPERIPH_IWDG\n#define RTE_DEVICE_STDPERIPH_PWR\n#define RTE_DEVICE_STDPERIPH_RCC\n#define RTE_DEVICE_STDPERIPH_RTC\n#define RTE_DEVICE_STDPERIPHERALS_RTC\n#define RTE_DEVICE_STDPERIPH_SPI\n#define RTE_DEVICE_STDPERIPHERALS_SPI\n#define RTE_DEVICE_STDPERIPH_TIM\n#define RTE_DEVICE_STDPERIPH_TIMER\n#define RTE_DEVICE_STDPERIPHERALS_TIMER\n#define RTE_DEVICE_STDPERIPH_USART\n#define RTE_DEVICE_STDPERIPHERALS_USART\n#define RTE_DEVICE_STDPERIPH_WWDG\n#define RTE_DEVICE_STDPERIPH_RCU\n#define RTE_DEVICE_STDPERIPHERALS_RCU\n#define RTE_DEVICE_STDPERIPH_FMC\n#define RTE_DEVICE_STDPERIPHERALS_FMC\n#define RTE_DEVICE_STDPERIPH_PMU\n#define RTE_DEVICE_STDPERIPHERALS_PMU\n#define RTE_DEVICE_STDPERIPH_MISC\n#define RTE_DEVICE_STDPERIPHERALS_MISC\n#define RTE_DEVICE_STDPERIPH_DBG\n#define RTE_DEVICE_STDPERIPH_ENET\n#define RTE_DEVICE_STDPERIPH_EXMC\n#define RTE_DEVICE_STDPERIPH_SDIO\n#define RTE_DEVICE_STDPERIPHERALS_FWDGT\n#define RTE_DEVICE_STDPERIPHERALS_WWDGT\n#define RTE_DEVICE_STDPERIPH_LCD\n#endif\n"
	// GD32E50x_DFP ships a template gd32e50x_libopt.h that includes
	// "gd32e50x_rtc" without the .h suffix; omit the RTC RTE switch for that
	// pack so the vendor device header still compiles with GNU Arm GCC.
	if strings.EqualFold(pack.ID, "gigadevice-gd32e50x-dfp") {
		lines := strings.Split(rteSrc, "\n")
		filtered := lines[:0]
		for _, ln := range lines {
			if strings.Contains(ln, "RTE_DEVICE_STDPERIPH_RTC") || strings.Contains(ln, "RTE_DEVICE_STDPERIPHERALS_RTC") {
				continue
			}
			filtered = append(filtered, ln)
		}
		rteSrc = strings.Join(filtered, "\n")
	}
	add("Core/Inc/RTE_Components.h", rteSrc)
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
	// Some vendor device headers include <arm_math.h> for CMSIS __CLZ/__REV
	// helpers. Reuse the official CMSIS-DSP headers shipped by a local DFP so
	// the real vendor header compiles unchanged.
	needCMSISDSP := false
	for _, f := range out {
		if strings.HasPrefix(f.Path, "SDK/") && strings.HasSuffix(strings.ToLower(f.Path), ".h") && strings.Contains(f.Content, "arm_math.h") {
			needCMSISDSP = true
			break
		}
	}
	if needCMSISDSP {
		for _, f := range dfpCMSISDSPFilesOpts(allowPackFetch) {
			add(f.Path, f.Content)
		}
	}
	add("Core/Src/bsp_cmsis.c", dfpAdaptBSPCMSSource(pruneBSPForProject(bspCMSISSource, p), out))

	// Startup files.
	dfpModNotes := []sdkModifiedFileNote{}
	gccStartup := "Core/Startup/gcc/startup_generic.s"
	gccStartupData := ""
	if strings.TrimSpace(target.GCCStartup) != "" {
		if data, err := sdkPackReadFileOpts(pack, target.GCCStartup, allowPackFetch); err == nil {
			gccStartup = "Core/Startup/gcc/" + filepath.Base(target.GCCStartup)
			gccStartupData = string(data)
		}
	}
	if gccStartupData != "" {
		// Many vendor system_*.c sources (Silicon Labs, ADI ADuCM355) set VTOR
		// from __Vectors/__vector_table while the harvested GCC startup exports
		// the same real vector table as g_pfnVectors. Add aliases only for the
		// identifiers actually referenced by the vendor sources.
		if strings.Contains(gccStartupData, "g_pfnVectors") {
			alias := ""
			addedIdents := []string{}
			for _, ident := range []string{"__Vectors", "__vector_table"} {
				if !strings.Contains(gccStartupData, ident) && dfpSDKHasIdentifier(out, ident) {
					alias += "\n/* Compatibility alias: vendor SystemInit() references " + ident + ". */\n.global " + ident + "\n" + ident + " = g_pfnVectors\n"
					addedIdents = append(addedIdents, ident)
				}
			}
			if alias != "" {
				change := "Added vector table compatibility symbol alias(es): " + strings.Join(addedIdents, ", ")
				gccStartupData = appendTileMCUModNotice(gccStartupData+alias, "c", target.GCCStartup, pack, []string{change})
				dfpModNotes = append(dfpModNotes, sdkModifiedFileNote{
					ExportPath:     gccStartup,
					BaseVendorFile: target.GCCStartup,
					Changes:        []string{change},
				})
			}
		}
		add(gccStartup, gccStartupData)
	}
	if !emitted[gccStartup] {
		add(gccStartup, gnuStartupSource(layout))
	}
	armStartup := "Core/Startup/arm/startup_generic.s"
	if strings.TrimSpace(target.ARMStartup) != "" {
		if data, err := sdkPackReadFileOpts(pack, target.ARMStartup, allowPackFetch); err == nil {
			armStartup = "Core/Startup/arm/" + filepath.Base(target.ARMStartup)
			orig := string(data)
			tuned := tuneCortexMStartupStack(orig, layout.RAMKB)
			if tuned != orig {
				change := fmt.Sprintf("Tuned Stack_Size for target MCU RAM (%d KB)", layout.RAMKB)
				tuned = appendTileMCUModNotice(tuned, "armasm", target.ARMStartup, pack, []string{change})
				dfpModNotes = append(dfpModNotes, sdkModifiedFileNote{
					ExportPath:     armStartup,
					BaseVendorFile: target.ARMStartup,
					Changes:        []string{change},
				})
			}
			add(armStartup, tuned)
		}
	}
	if !emitted[armStartup] {
		add(armStartup, keilStartupSource(layout))
	}
	linkerPath := "Core/Linker/generated_flash.ld"
	if strings.TrimSpace(target.Linker) != "" {
		if data, err := sdkPackReadFileOpts(pack, target.Linker, allowPackFetch); err == nil {
			linkerPath = "Core/Linker/" + filepath.Base(target.Linker)
			orig := string(data)
			tuned := tuneGNULinkerStack(orig, layout.RAMKB)
			if tuned != orig {
				change := fmt.Sprintf("Tuned _Min_Stack_Size for target MCU RAM (%d KB)", layout.RAMKB)
				tuned = insertTileMCUModNotice(tuned, "c", target.Linker, pack, []string{change})
				dfpModNotes = append(dfpModNotes, sdkModifiedFileNote{
					ExportPath:     linkerPath,
					BaseVendorFile: target.Linker,
					Changes:        []string{change},
				})
			}
			add(linkerPath, tuned)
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
		if d == "" || seenDef[d] {
			return
		}
		// C preprocessor macros are case-sensitive: APM32E030X8 and APM32E030x8
		// are distinct and both are needed for the vendor startup/header pair.
		seenDef[d] = true
		defines = append(defines, d)
	}
	for _, d := range strings.Fields(target.Defines) {
		addDef(d)
	}
	// Some vendor DFPs declare the device-selection macro only in their device
	// name (Puya PY32F0xx/L0xx/F4xx etc. have an empty <compile define="...">),
	// so the vendor header's `#if defined(PY32F030x8)` chain never matched.
	if len(strings.Fields(target.Defines)) == 0 && strings.TrimSpace(target.Device) != "" &&
		target.Header != "" && target.Header != "device.h" {
		addDef(strings.TrimSpace(target.Device))
	}
	// Geehy APM32E030_DFP 1.0.x pdsc spells the selection macro uppercase
	// (APM32E030X8) while its own apm32e030.h checks lowercase (APM32E030x8).
	if strings.HasPrefix(strings.ToLower(pack.ID), "geehy-apm32e030") && strings.HasPrefix(target.Device, "APM32E030") && len(target.Device) >= 11 {
		addDef("APM32E030x" + string(target.Device[len(target.Device)-1]))
	}
	// APM32F0xx / APM32E030 headers use the lowercase-x density macro
	// (APM32F030x8) while their PDSC records the uppercase form.
	if strings.HasPrefix(strings.ToLower(pack.ID), "geehy-apm32f0xx") || strings.HasPrefix(strings.ToLower(pack.ID), "geehy-apm32e030") {
		for _, d := range append([]string{}, defines...) {
			if strings.HasPrefix(d, "APM32F0") || strings.HasPrefix(d, "APM32E030") {
				if i := strings.LastIndex(d, "X"); i > 0 {
					addDef(d[:i] + "x" + d[i+1:])
				}
			}
		}
	}
	// GD32E50x_DFP records the density macro as GD32E50x_HD while the vendor
	// header checks the uppercase GD32E50X_HD spelling.
	if strings.EqualFold(pack.ID, "gigadevice-gd32e50x-dfp") {
		for _, d := range append([]string{}, defines...) {
			if strings.Contains(d, "x") && strings.HasPrefix(d, "GD32E50") {
				addDef(strings.Replace(d, "x", "X", 1))
			}
		}
	}
	if strings.EqualFold(pack.ID, "gigadevice-gd32e50x-dfp") {
		// The vendor gd32e50x.h guards its register map with both the density
		// macro (GD32E50X_HD/XD/CL) and the family macro GD32E50X, but the PDSC
		// only records the density macro.
		addDef("GD32E50X=_LIBOPT_H") /* matches vendor libopt #define GD32E50X _LIBOPT_H */
	}
	for _, d := range p.Settings.Defines {
		addDef(d)
	}
	if strings.EqualFold(strings.TrimSpace(pack.Vendor), "NXP") || strings.HasPrefix(strings.ToLower(pack.ID), "nxp-") {
		// NXP MCUXpresso device headers select the exact part through
		// CPU_<part>, and multi-core parts additionally require a core-specific
		// macro such as CPU_K32L3A60VPJ1A_cm0plus.
		addDef("CPU_" + chip.Name)
		coreSuffix := ""
		switch strings.ToLower(strings.TrimSpace(chip.Core)) {
		case "cortex-m0":
			coreSuffix = "cm0"
		case "cortex-m0+":
			coreSuffix = "cm0plus"
		case "cortex-m3":
			coreSuffix = "cm3"
		case "cortex-m4", "arm cortex-m4", "arm cortex-m4f":
			coreSuffix = "cm4"
		case "cortex-m7":
			coreSuffix = "cm7"
		case "cortex-m33", "arm cortex-m33":
			coreSuffix = "cm33"
		}
		if coreSuffix != "" {
			addDef("CPU_" + chip.Name + "_" + coreSuffix)
		}
	}

	// Include directories.
	includes := []string{"Core/Inc", "CMSIS/Include"}
	if needCMSISDSP {
		includes = append(includes, "CMSIS/DSP/Include")
	}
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
	vendorSources = dfpFilterSystemSources(vendorSources, gccStartup, target.Device, target.Header)
	vendorSources = dfpVendorSourceClosure(out, vendorSources)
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
	dfpLegalFiles := []string{}
	for _, f := range out {
		if strings.HasPrefix(f.Path, "SDK/") && isSDKLegalFile(f.Path) {
			dfpLegalFiles = append(dfpLegalFiles, f.Path)
		}
	}
	add("THIRD_PARTY_NOTICES.md", buildThirdPartyNotices(pack, dfpLegalFiles, nil, nil, dfpModNotes))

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
