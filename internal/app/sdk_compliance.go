//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// sdkModifiedFileNote records a TileMCU-adapted copy of a vendor template/file
// placed under Core/ so THIRD_PARTY_NOTICES.md documents every deviation while
// vendor source trees (Drivers/, SDK/) remain strictly unmodified.
type sdkModifiedFileNote struct {
	ExportPath     string
	BaseVendorFile string
	Changes        []string
}

// insertTileMCUModNotice preserves the vendor's entire leading comment header
// (including ASCII art logos such as Semtech's, copyright notices, and license
// blocks) verbatim at the top of the file, and inserts a concise
// [TileMCU Modification Notice] immediately below it.
//
// commentStyle must be "c" (for .c/.h/.ld/GNU .s using /* ... */) or
// "armasm" (for Keil ARM .s using ; ...).
func insertTileMCUModNotice(content, commentStyle, baseVendorFile string, pack *SDKPack, changes []string) string {
	if len(changes) == 0 || strings.TrimSpace(content) == "" {
		return content
	}
	if strings.Contains(content, "[TileMCU Modification Notice]") {
		return content
	}

	lineEnding := "\n"
	if strings.Contains(content, "\r\n") {
		lineEnding = "\r\n"
	}

	notice := formatTileMCUModNotice(commentStyle, baseVendorFile, pack, changes, lineEnding)
	insertPos := findVendorHeaderEnd(content, commentStyle)
	if insertPos <= 0 {
		return notice + lineEnding + content
	}

	prefix := strings.TrimRight(content[:insertPos], " \t\r\n")
	suffix := strings.TrimLeft(content[insertPos:], "\r\n")
	if suffix == "" {
		return prefix + lineEnding + lineEnding + notice + lineEnding
	}
	return prefix + lineEnding + lineEnding + notice + lineEnding + lineEnding + suffix
}

// appendTileMCUModNotice appends the modification notice after the vendor
// content. Use this for startup/linker scripts where the original vendor file
// must remain byte-for-byte at the top (and where inserting a comment inside a
// vector table/header would break prefix-based provenance checks).
func appendTileMCUModNotice(content, commentStyle, baseVendorFile string, pack *SDKPack, changes []string) string {
	if len(changes) == 0 || strings.TrimSpace(content) == "" {
		return content
	}
	if strings.Contains(content, "[TileMCU Modification Notice]") {
		return content
	}
	lineEnding := "\n"
	if strings.Contains(content, "\r\n") {
		lineEnding = "\r\n"
	}
	notice := formatTileMCUModNotice(commentStyle, baseVendorFile, pack, changes, lineEnding)
	trimmed := strings.TrimRight(content, " \t\r\n")
	return trimmed + lineEnding + lineEnding + notice + lineEnding
}

func formatTileMCUModNotice(commentStyle, baseVendorFile string, pack *SDKPack, changes []string, nl string) string {
	upstream := ""
	if pack != nil {
		upstream = pack.EffectiveUpstreamURL()
		if upstream == "" {
			upstream = strings.TrimSpace(pack.Name)
		}
		if v := strings.TrimSpace(pack.UpstreamVersion); v != "" {
			upstream += " (" + v + ")"
		}
	}

	lines := []string{
		"[TileMCU Modification Notice]",
	}
	if strings.TrimSpace(baseVendorFile) != "" {
		lines = append(lines, "Base vendor file : "+baseVendorFile)
	}
	if upstream != "" {
		lines = append(lines, "Upstream source  : "+upstream)
	}
	lines = append(lines, "Modifications    :")
	for _, ch := range changes {
		ch = strings.TrimSpace(ch)
		if ch != "" {
			lines = append(lines, "  - "+ch)
		}
	}
	lines = append(lines, "Note: Vendor header/copyright above is preserved verbatim; vendor files under Drivers/ and SDK/ are unmodified.")

	var b strings.Builder
	if commentStyle == "armasm" {
		b.WriteString("; ============================================================================")
		b.WriteString(nl)
		for _, ln := range lines {
			b.WriteString("; ")
			b.WriteString(ln)
			b.WriteString(nl)
		}
		b.WriteString("; ============================================================================")
		return b.String()
	}

	b.WriteString("/* ============================================================================")
	b.WriteString(nl)
	for _, ln := range lines {
		b.WriteString(" * ")
		b.WriteString(ln)
		b.WriteString(nl)
	}
	b.WriteString(" * ============================================================================ */")
	return b.String()
}

// findVendorHeaderEnd returns the byte offset immediately after all consecutive
// leading comment blocks (logos, copyright banners, file headers) at the top
// of content. Returns 0 if the file does not start with a comment.
func findVendorHeaderEnd(content, commentStyle string) int {
	n := len(content)
	i := 0
	// Skip UTF-8 BOM if present.
	if strings.HasPrefix(content, "\xef\xbb\xbf") {
		i = 3
	}

	lastCommentEnd := 0
	for i < n {
		// Skip whitespace and blank lines between consecutive header comments.
		wsStart := i
		for i < n && (content[i] == ' ' || content[i] == '\t' || content[i] == '\r' || content[i] == '\n') {
			i++
		}
		if i >= n {
			break
		}

		if commentStyle == "armasm" {
			if content[i] == ';' {
				for i < n && content[i] != '\n' {
					i++
				}
				if i < n && content[i] == '\n' {
					i++
				}
				lastCommentEnd = i
				continue
			}
			_ = wsStart
			break
		}

		// C / LD / GNU assembly comments: /* ... */, // ..., @ ..., # ... (only # comment, not #include/#define/#ifndef)
		if i+1 < n && content[i] == '/' && content[i+1] == '*' {
			end := strings.Index(content[i+2:], "*/")
			if end < 0 {
				return n
			}
			i = i + 2 + end + 2
			// Consume trailing spaces and newline on the closing line.
			for i < n && (content[i] == ' ' || content[i] == '\t') {
				i++
			}
			if i < n && content[i] == '\r' {
				i++
			}
			if i < n && content[i] == '\n' {
				i++
			}
			lastCommentEnd = i
			continue
		}
		if (i+1 < n && content[i] == '/' && content[i+1] == '/') || content[i] == '@' {
			for i < n && content[i] != '\n' {
				i++
			}
			if i < n && content[i] == '\n' {
				i++
			}
			lastCommentEnd = i
			continue
		}
		break
	}
	return lastCommentEnd
}

var (
	reHALCall   = regexp.MustCompile(`\bHAL_([A-Z][A-Z0-9]+)_`)
	reLLCall    = regexp.MustCompile(`\bLL_([A-Z][A-Z0-9]+)_`)
	reHALHandle = regexp.MustCompile(`\b([A-Z][A-Z0-9]+)_HandleTypeDef\b`)
	reHALInc    = regexp.MustCompile(`stm32[a-z0-9]+xx_(hal|ll)_([a-z0-9_]+)\.h`)
	reHALFile   = regexp.MustCompile(`^stm32[a-z0-9]+xx_(hal|ll)(?:_([a-z0-9_]+))?\.c$`)
)

// halCoreModules are always retained for STM32 HAL projects because HAL_Init,
// SystemClock_Config, NVIC, SysTick, Flash wait states, and GPIO/DMA helpers
// depend on them across STM32 families.
var halCoreModules = []string{
	"",
	"cortex",
	"rcc",
	"rcc_ex",
	"pwr",
	"pwr_ex",
	"flash",
	"flash_ex",
	"flash_ramfunc",
	"gpio",
	"gpio_ex",
	"dma",
	"dma_ex",
	"exti",
}

// collectNeededHALModules scans all generated project sources, user sources,
// and imported sources to determine the exact set of STM32 HAL/LL driver
// modules required by the project.
func collectNeededHALModules(p *Project, generated []GeneratedFile) map[string]bool {
	needed := make(map[string]bool, 24)
	for _, m := range halCoreModules {
		needed[m] = true
	}

	addMod := func(mod string) {
		mod = strings.ToLower(strings.TrimSpace(mod))
		if mod == "" {
			return
		}
		needed[mod] = true
		if strings.HasSuffix(mod, "ex") && !strings.HasSuffix(mod, "_ex") && len(mod) > 2 {
			base := strings.TrimSuffix(mod, "ex")
			needed[base] = true
			needed[base+"_ex"] = true
		} else if !strings.HasSuffix(mod, "_ex") {
			needed[mod+"_ex"] = true
		}
		switch mod {
		case "sd", "mmc":
			needed["ll_sdmmc"] = true
		case "pcd", "hcd", "usb":
			needed["pcd"] = true
			needed["pcd_ex"] = true
			needed["hcd"] = true
			needed["ll_usb"] = true
		case "nor", "nand", "sram", "sdram", "pccard":
			needed["ll_fsmc"] = true
			needed["ll_fmc"] = true
		case "uart", "usart", "irda", "smartcard":
			needed["uart"] = true
			needed["uart_ex"] = true
			needed["usart"] = true
			needed["usart_ex"] = true
		case "spi", "i2s":
			needed["spi"] = true
			needed["spi_ex"] = true
			needed["i2s"] = true
			needed["i2s_ex"] = true
		case "tim":
			needed["tim"] = true
			needed["tim_ex"] = true
		case "adc":
			needed["adc"] = true
			needed["adc_ex"] = true
		case "dac":
			needed["dac"] = true
			needed["dac_ex"] = true
		case "i2c", "smbus":
			needed["i2c"] = true
			needed["i2c_ex"] = true
		case "rtc":
			needed["rtc"] = true
			needed["rtc_ex"] = true
		case "nvic", "systick":
			needed["cortex"] = true
		}
	}

	scanText := func(src string) {
		if src == "" {
			return
		}
		for _, m := range reHALCall.FindAllStringSubmatch(src, -1) {
			addMod(m[1])
		}
		for _, m := range reLLCall.FindAllStringSubmatch(src, -1) {
			addMod("ll_" + m[1])
			addMod(m[1])
		}
		for _, m := range reHALHandle.FindAllStringSubmatch(src, -1) {
			addMod(m[1])
		}
		for _, m := range reHALInc.FindAllStringSubmatch(strings.ToLower(src), -1) {
			if m[1] == "ll" {
				addMod("ll_" + m[2])
			} else {
				addMod(m[2])
			}
		}
	}

	for _, f := range generated {
		low := strings.ToLower(f.Path)
		if strings.HasSuffix(low, ".c") || strings.HasSuffix(low, ".h") {
			scanText(f.Content)
		}
	}
	if p != nil {
		scanText(p.BusinessCode)
		for rel, content := range p.ExtraSources {
			low := strings.ToLower(rel)
			if strings.HasSuffix(low, ".c") || strings.HasSuffix(low, ".h") {
				scanText(content)
			}
		}
		for rel, content := range p.ImportedFiles {
			low := strings.ToLower(rel)
			if strings.HasSuffix(low, ".c") || strings.HasSuffix(low, ".h") {
				scanText(content)
			}
		}
	}
	return needed
}

// halSourceModuleName extracts the normalized HAL/LL module key from a vendor
// STM32 HAL/LL source filename (e.g. "stm32f1xx_hal_uart.c" -> ("uart", true),
// "stm32f1xx_hal.c" -> ("", true), "stm32f1xx_ll_usb.c" -> ("ll_usb", true)).
// Returns ("", false) for non-HAL/LL files (e.g. system_stm32f1xx.c).
func halSourceModuleName(rel string) (string, bool) {
	base := strings.ToLower(path.Base(strings.ReplaceAll(rel, "\\", "/")))
	if strings.HasSuffix(base, "_template.c") {
		return "", false
	}
	m := reHALFile.FindStringSubmatch(base)
	if len(m) != 3 {
		return "", false
	}
	if m[1] == "ll" {
		if m[2] == "" {
			return "ll", true
		}
		return "ll_" + m[2], true
	}
	return m[2], true
}

// pruneHALConfTemplate disables unused HAL_<MOD>_MODULE_ENABLED defines in a
// vendor stm32xxxx_hal_conf_template.h copy while preserving the vendor header
// and all remaining structure verbatim. Returns the updated content and the
// list of disabled module names.
func pruneHALConfTemplate(template string, needed map[string]bool) (string, []string) {
	reModDef := regexp.MustCompile(`^(\s*)#define\s+HAL_([A-Z0-9_]+)_MODULE_ENABLED\b(.*)$`)
	lineEnding := "\n"
	if strings.Contains(template, "\r\n") {
		lineEnding = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(template, "\r\n", "\n"), "\n")
	disabled := []string{}
	for i, ln := range lines {
		m := reModDef.FindStringSubmatch(ln)
		if len(m) != 4 {
			continue
		}
		mod := strings.ToLower(m[2])
		if mod == "" || mod == "module" || needed[mod] {
			continue
		}
		lines[i] = m[1] + "/* #define HAL_" + m[2] + "_MODULE_ENABLED */" + m[3]
		disabled = append(disabled, m[2])
	}
	sort.Strings(disabled)
	return strings.Join(lines, lineEnding), disabled
}

// buildThirdPartyNotices generates THIRD_PARTY_NOTICES.md for an exported
// project, documenting the official upstream SDK origin, preserved vendor
// licenses, build-time driver pruning, and any TileMCU-adapted files in Core/.
func buildThirdPartyNotices(pack *SDKPack, legalFiles, keptModules, prunedModules []string, modNotes []sdkModifiedFileNote) string {
	var b strings.Builder
	b.WriteString("# Third-Party Software Notices\n\n")
	b.WriteString("This project was exported by **TileMCU** and incorporates unmodified vendor SDK files under their original licenses.\n\n")

	if pack != nil {
		b.WriteString("## Vendor SDK Origin\n\n")
		b.WriteString("- **SDK Name**: " + pack.Name + "\n")
		b.WriteString("- **Pack ID**: `" + pack.ID + "`\n")
		if strings.TrimSpace(pack.Vendor) != "" {
			b.WriteString("- **Vendor**: " + pack.Vendor + "\n")
		}
		if strings.TrimSpace(pack.UpstreamVersion) != "" {
			b.WriteString("- **Version**: " + pack.UpstreamVersion + "\n")
		}
		if u := pack.EffectiveUpstreamURL(); u != "" {
			b.WriteString("- **Official Upstream URL**: " + u + "\n")
		}
		if strings.TrimSpace(pack.UpstreamSHA256) != "" {
			b.WriteString("- **Upstream Archive SHA-256**: `" + pack.UpstreamSHA256 + "`\n")
		}
		if strings.TrimSpace(pack.License) != "" {
			b.WriteString("- **License**: " + pack.License + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## Preservation Policy\n\n")
	b.WriteString("- All vendor source files under `Drivers/` or `SDK/` are copied **verbatim** without modifying vendor copyright headers, directory layout, or API/function names.\n")
	b.WriteString("- All vendor license, notice, and package metadata files included in the pack are preserved verbatim below.\n\n")

	if len(legalFiles) > 0 {
		sortedLegal := append([]string(nil), legalFiles...)
		sort.Strings(sortedLegal)
		b.WriteString("## Preserved Vendor License & Metadata Files\n\n")
		for _, lf := range sortedLegal {
			b.WriteString("- `" + lf + "`\n")
		}
		b.WriteString("\n")
	}

	if len(keptModules) > 0 || len(prunedModules) > 0 {
		b.WriteString("## On-Demand Driver Pruning (Build & Export Size Control)\n\n")
		b.WriteString("To reduce exported project size and build time without altering vendor source code, TileMCU includes only the vendor driver `.c` modules used by this project and enables linker section garbage collection (`-ffunction-sections -fdata-sections -Wl,--gc-sections` / Keil `One ELF Section per Function`).\n\n")
		if len(keptModules) > 0 {
			sortedKept := append([]string(nil), keptModules...)
			sort.Strings(sortedKept)
			b.WriteString("- **Included HAL/LL modules (" + fmt.Sprintf("%d", len(sortedKept)) + ")**: `" + strings.Join(sortedKept, "`, `") + "`\n")
		}
		if len(prunedModules) > 0 {
			sortedPruned := append([]string(nil), prunedModules...)
			sort.Strings(sortedPruned)
			b.WriteString("- **Omitted unused HAL/LL `.c` modules (" + fmt.Sprintf("%d", len(sortedPruned)) + ")**: `" + strings.Join(sortedPruned, "`, `") + "`\n")
		}
		b.WriteString("\n")
	}

	if len(modNotes) > 0 {
		b.WriteString("## TileMCU Project-Level Adaptations (`Core/`)\n\n")
		b.WriteString("The following project configuration/startup/linker files under `Core/` were adapted from vendor templates. Each file retains the original vendor header verbatim at the top, followed by a `[TileMCU Modification Notice]` block:\n\n")
		for _, note := range modNotes {
			b.WriteString("- `" + note.ExportPath + "` (based on `" + note.BaseVendorFile + "`):\n")
			for _, ch := range note.Changes {
				b.WriteString("  - " + ch + "\n")
			}
		}
		b.WriteString("\n")
	}

	return b.String()
}
