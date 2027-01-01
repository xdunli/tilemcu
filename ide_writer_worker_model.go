//go:build ide_writer_worker

package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Slim project model used only by the lazy IDE writer WASM worker. The main
// module sends a JSON snapshot of the fields the writers need.

type ProjectSettings struct {
	TargetPlatform string
	Toolchain      string
	CStandard      string
	OptLevel       string
	FloatABI       string
	Defines        []string
	IncludePaths   []string
}

type Project struct {
	Name                   string
	Chip                   string
	BusinessCode           string
	Settings               ProjectSettings
	ResolvedIncludePaths   []string
	HasLegacyStdPeriphTree bool
	HasCompatHALHeader     bool
}

type ChipSpec struct {
	Name    string
	Core    string
	Vendor  string
	FlashKB int
	RAMKB   int
}

type GeneratedFile struct {
	Path    string
	Content string
}

type GeneratedProject struct {
	Files        []GeneratedFile
	DeviceMacro  string
	FamilyDefine string
}

type platformLayout struct {
	ProjectName string
	Device      string
	Vendor      string
	Core        string
	CPUTag      string
	FlashKB     int
	RAMKB       int
	Sources     []string
	IsCortexM   bool
	RealSDK     bool
	DeviceMacro string
	Toolchain   string
}

const DefaultChipName = "STM32F103C8T6"
const lazyAssetKindCodegenExtras = "codegen_extras"

var workerChip *ChipSpec
var workerExtraLayout platformLayout

func ChipByName(name string) *ChipSpec {
	if workerChip != nil && strings.EqualFold(workerChip.Name, name) {
		return workerChip
	}
	return nil
}

func buildIncludePaths(p *Project) []string {
	if p == nil {
		return nil
	}
	return p.ResolvedIncludePaths
}

func hasLegacyStdPeriphTree(p *Project) bool {
	return p != nil && p.HasLegacyStdPeriphTree
}

func importedHasCompatHALHeader(p *Project) bool {
	return p != nil && p.HasCompatHALHeader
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

func platformLayoutFor(p *Project, existing []GeneratedFile) platformLayout {
	return workerExtraLayout
}

func sanitizeFileBase(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "tilemcu_project"
	}
	return out
}

func cleanStringList(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range in {
		for _, part := range splitListField(v) {
			if part == "" || seen[part] {
				continue
			}
			seen[part] = true
			out = append(out, part)
		}
	}
	return out
}

func splitListField(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	out := []string{}
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func itoaSmall(n int) string {
	return fmt.Sprintf("%d", n)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;")
	return r.Replace(s)
}

func keilCompilePath(rel string) string {
	return "..\\" + strings.ReplaceAll(strings.TrimPrefix(rel, "./"), "/", "\\")
}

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

func lazyChunkString(kind, key string) string { return "" }

func safeRelPath(rel string) (string, bool) {
	clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "./")
	if clean == "" || strings.HasPrefix(clean, "/") {
		return "", false
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == ".." || seg == "" || seg == "." {
			return "", false
		}
	}
	return clean, true
}

var _ = filepath.Base
