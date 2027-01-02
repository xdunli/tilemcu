package app

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// c51DeviceHeader returns the vendor SFR header from Keil C51's INC/STC
// directory for the selected 8051 chip.
func c51DeviceHeader(chipName string) string {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	switch {
	case strings.HasPrefix(up, "STC8051U"), strings.HasPrefix(up, "AI8051U"):
		return "STC8051U.H"
	case strings.HasPrefix(up, "STC32G"):
		return "STC32G144K246.H"
	case strings.HasPrefix(up, "STC8H"), strings.HasPrefix(up, "STC8G"), strings.HasPrefix(up, "STC8A"):
		return "STC8H.H"
	case strings.HasPrefix(up, "STC15"), strings.HasPrefix(up, "STC12"):
		if strings.HasPrefix(up, "STC12") {
			return "STC12C5A60S2.H"
		}
		return "STC15.H"
	case strings.HasPrefix(up, "STC89"), strings.HasPrefix(up, "STC90"):
		return "STC89C5xRC.H"
	case strings.HasPrefix(up, "AT89"):
		return "REG52.H"
	default:
		return "REG52.H"
	}
}

// c51TileHalHeader is the C51-compatible version of the TileMCU HAL header.
// Keil C51 does not ship C99 <stdint.h>/<stdbool.h>, so fixed-width types are
// declared here using C51 native types.

// c51PlatformSourceFor builds a real register-level 8051 BSP for Keil C51,
// using the selected STC/vendor SFR header rather than host simulation.
func c51PlatformSourceFor(chipName string) string {
	dev := c51DeviceHeader(chipName)
	src := strings.ReplaceAll(lazyChunkString(lazyAssetKindCodegenExtras, "c51PlatformTemplate"), "{{DEVICE_HEADER}}", dev)
	flags := ""
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(chipName)), "STC32G") {
		flags = "#define TILEMCU_CHIP_STC32G 1\n"
	}
	src = strings.ReplaceAll(src, "{{CHIP_FLAGS}}", flags)
	return src
}

// adaptGeneratedForC51 swaps the portable host-simulation layer and ARM
// project file for Keil C51-compatible sources and a C51 .uvproj.
func adaptGeneratedForC51(p *Project, files []GeneratedFile) []GeneratedFile {
	out := make([]GeneratedFile, 0, len(files))
	var extraSources []string
	var extraHeaders []string
	var uvprojNames []string
	for _, f := range files {
		path := f.Path
		content := f.Content
		switch {
		case path == "Core/Inc/tile_hal.h":
			path = "Core/Inc/bsp_hal.h"
			content = strings.ReplaceAll(lazyChunkString(lazyAssetKindCodegenExtras, "c51TileHalHeader"), "TILE_HAL_H", "BSP_HAL_H")
		case path == "Core/Src/tile_platform.c":
			path = "Core/Src/bsp_8051.c"
			content = c51PlatformSourceFor(p.Chip)
		case strings.HasSuffix(strings.ToLower(path), ".h") || strings.HasSuffix(strings.ToLower(path), ".c"):
			content = stripC99HeadersForC51(content)
			content = strings.ReplaceAll(content, `"tile_hal.h"`, `"bsp_hal.h"`)
			content = renameC51ReservedIdents(content)
			if path == "Core/Src/oled_font.c" {
				// Keil C51 places unqualified const tables in DATA unless the
				// code memory space is explicit; 8x8/16x16 glyph tables are
				// far larger than internal RAM.
				content = strings.ReplaceAll(content, "static const uint8_t oled_font_", "static const uint8_t code oled_font_")
				content = strings.ReplaceAll(content, "\nconst oled_glyph_t oled_font_", "\nconst oled_glyph_t code oled_font_")
			}
			if path == "Core/Inc/oled_font.h" {
				content = strings.ReplaceAll(content, "extern const oled_glyph_t oled_font_", "extern const oled_glyph_t code oled_font_")
			}
			content = adaptSnprintfForC51(content)
			if (strings.Contains(content, "uint8_t") || strings.Contains(content, "uint32_t") || strings.Contains(content, "int32_t") || strings.Contains(content, "bool ")) &&
				!strings.Contains(content, "bsp_hal.h") {
				content = "#include \"bsp_hal.h\"\n" + content
			}
		case path == "Makefile" || path == "CMakeLists.txt":
			content = strings.ReplaceAll(content, "Core/Src/tile_platform.c", "Core/Src/bsp_8051.c")
		}
		if strings.HasPrefix(path, "MDK-ARM/") && strings.HasSuffix(strings.ToLower(path), ".uvprojx") {
			uvprojNames = append(uvprojNames, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
			continue
		}
		f.Path = path
		f.Content = content
		out = append(out, f)
		if strings.HasPrefix(path, "Core/Src/") && strings.HasSuffix(strings.ToLower(path), ".c") &&
			path != "Core/Src/main.c" && path != "Core/Src/blocks.c" && path != "Core/Src/bsp_8051.c" {
			extraSources = append(extraSources, path)
		}
		if strings.HasPrefix(path, "Core/Inc/") && strings.HasSuffix(strings.ToLower(path), ".h") {
			extraHeaders = append(extraHeaders, path)
		}
	}
	// Generate Keil .uvproj files in a second pass so source/header order in the
	// input never drops files that appear after the MDK project file.
	for _, name := range uvprojNames {
		out = append(out, GeneratedFile{Path: "MDK-ARM/" + name + ".uvproj", Content: c51UVProj(p, name, extraSources, extraHeaders)})
	}
	return out
}

var c51SnprintfRe = regexp.MustCompile(`snprintf\(\s*([A-Za-z_][A-Za-z0-9_]*(?:\[[^\]]*\])?)\s*,\s*(?:sizeof\s*\([^)]*\)|\(size_t\)\s*[A-Za-z_][A-Za-z0-9_]*|[0-9]+)\s*,\s*`)

// adaptSnprintfForC51 rewrites bounded snprintf calls to C51's sprintf
// (Keil C51 stdio.h has no snprintf prototype).
func adaptSnprintfForC51(s string) string {
	return c51SnprintfRe.ReplaceAllString(s, "sprintf($1, ")
}

// Keil C51 predates C99 inline and rejects function definitions containing
// `static inline`. Generated headers use inline helpers for host builds; on
// C51 translating them to plain `static` keeps them file-local without pulling
// in unsupported syntax.
var (
	c51StaticInlineRe = regexp.MustCompile(`\bstatic\s+inline\s+`)
	c51InlineRe       = regexp.MustCompile(`\binline\s+`)
)

func stripC99HeadersForC51(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		low := strings.ToLower(strings.TrimSpace(ln))
		if strings.HasPrefix(low, "#include") && (strings.Contains(low, "stdint.h") || strings.Contains(low, "stdbool.h")) {
			continue
		}
		out = append(out, ln)
	}
	s = strings.Join(out, "\n")
	s = c51StaticInlineRe.ReplaceAllString(s, "static ")
	s = c51InlineRe.ReplaceAllString(s, "")
	return s
}

// renameC51ReservedIdents renames identifiers that are valid C99 names but
// reserved memory-space keywords in Keil C51. In particular generated UART RX
// callbacks declare `const uint8_t *data`, while `data` is a C51 data-memory
// qualifier; left unchanged C51 rejects `void isr(const uint8_t *data, int len)`.
func renameC51ReservedIdents(s string) string {
	isIdentStart := func(c byte) bool {
		return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
	}
	isIdentChar := func(c byte) bool {
		return isIdentStart(c) || (c >= '0' && c <= '9')
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '"' || c == '\'':
			q := c
			b.WriteByte(c)
			i++
			for i < len(s) {
				ch := s[i]
				b.WriteByte(ch)
				i++
				if ch == '\\' && i < len(s) {
					b.WriteByte(s[i])
					i++
				} else if ch == q {
					break
				}
			}
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			j := i
			for j < len(s) && s[j] != '\n' {
				j++
			}
			b.WriteString(s[i:j])
			i = j
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			j := i + 2
			for j+1 < len(s) && !(s[j] == '*' && s[j+1] == '/') {
				j++
			}
			if j+1 < len(s) {
				j += 2
			}
			b.WriteString(s[i:j])
			i = j
		case isIdentStart(c):
			j := i + 1
			for j < len(s) && isIdentChar(s[j]) {
				j++
			}
			word := s[i:j]
			if word == "data" {
				b.WriteString("databuf")
			} else {
				b.WriteString(word)
			}
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

func c51XMLEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// c51UVProj renders a Keil uVision MCS-51 project for C51 devices.
func c51UVProj(p *Project, name string, extraSources, extraHeaders []string) string {
	chip := ChipByName(p.Chip)
	dev := p.Chip
	regfile := c51DeviceHeader(p.Chip)
	flash := 8192
	xram := 0
	if chip != nil {
		if chip.FlashKB > 0 && chip.FlashKB <= 64 {
			flash = chip.FlashKB * 1024
		}
		if strings.HasPrefix(strings.ToUpper(p.Chip), "STC") || strings.Contains(p.Chip, "STC8051") {
			// STC8/STC15/STC89 families expose xdata in the device database;
			// keep a conservative default for the generated project.
			xram = 256
		}
	}
	if chip != nil && chip.RAMKB > 0 && chip.RAMKB <= 64 {
		xram = chip.RAMKB * 1024
	}
	if flash < 1 {
		flash = 8192
	}
	iromEnd := flash - 1
	cpu := fmt.Sprintf("IRAM(0-0xFF) IROM(0-0x%X) CLOCK(12000000)", iromEnd)
	if xram > 0 {
		cpu = fmt.Sprintf("IRAM(0-0xFF) XRAM(0-0x%X) IROM(0-0x%X) CLOCK(12000000)", xram-1, iromEnd)
	}
	inc := `.\Core\Inc;.\drivers`
	var extraSrcXML strings.Builder
	for _, s := range extraSources {
		winPath := `.\` + strings.ReplaceAll(s, "/", `\`)
		extraSrcXML.WriteString("\n            <File><FileName>" + c51XMLEscape(filepath.Base(s)) + "</FileName><FileType>1</FileType><FilePath>" + c51XMLEscape(winPath) + "</FilePath></File>")
	}
	var extraHdrXML strings.Builder
	seenHeader := map[string]bool{"bsp_hal.h": true, "blocks.h": true, "board_pins.h": true, "tile_app_config.h": true}
	for _, h := range extraHeaders {
		base := filepath.Base(h)
		if seenHeader[base] {
			continue
		}
		seenHeader[base] = true
		winPath := `.\` + strings.ReplaceAll(h, "/", `\`)
		extraHdrXML.WriteString("\n            <File><FileName>" + c51XMLEscape(base) + "</FileName><FileType>5</FileType><FilePath>" + c51XMLEscape(winPath) + "</FilePath></File>")
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>
<Project xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:noNamespaceSchemaLocation="project_proj.xsd">
  <SchemaVersion>1.1</SchemaVersion>
  <Header>### uVision Project, (C) Keil Software - generated by TileMCU</Header>
  <Targets>
    <Target>
      <TargetName>` + c51XMLEscape(name) + `</TargetName>
      <ToolsetNumber>0x0</ToolsetNumber>
      <ToolsetName>MCS-51</ToolsetName>
      <uAC6>0</uAC6>
      <TargetOption>
        <TargetCommonOption>
          <Device>` + c51XMLEscape(dev) + `</Device>
          <Vendor>STC</Vendor>
          <Cpu>` + c51XMLEscape(cpu) + `</Cpu>
          <StartupFile>"LIB\STARTUP.A51" ("Standard 8051 Startup Code")</StartupFile>
          <RegisterFile>` + c51XMLEscape(regfile) + `</RegisterFile>
          <IncludePath>` + inc + `</IncludePath>
          <RegisterFilePath>STC\</RegisterFilePath>
          <DBRegisterFilePath>STC\</DBRegisterFilePath>
          <OutputDirectory>.\Objects\</OutputDirectory>
          <OutputName>` + c51XMLEscape(name) + `</OutputName>
          <CreateExecutable>1</CreateExecutable>
          <CreateLib>0</CreateLib>
          <CreateHexFile>1</CreateHexFile>
          <DebugInformation>1</DebugInformation>
          <BrowseInformation>1</BrowseInformation>
          <ListingPath>.\Listings\</ListingPath>
        </TargetCommonOption>
        <CommonProperty>
          <UseCPPCompiler>0</UseCPPCompiler>
          <IncludeInBuild>1</IncludeInBuild>
          <AlwaysBuild>0</AlwaysBuild>
          <StopOnExitCode>3</StopOnExitCode>
          <ComprImg>1</ComprImg>
        </CommonProperty>
        <DllOption>
          <SimDllName>S8051.DLL</SimDllName>
          <SimDlgDll>DP51.DLL</SimDlgDll>
          <TargetDllName>S8051.DLL</TargetDllName>
          <TargetDlgDll>TP51.DLL</TargetDlgDll>
        </DllOption>
        <DebugOption>
          <OPTHX><HexSelection>0</HexSelection><HexRangeLowAddress>0</HexRangeLowAddress><HexRangeHighAddress>0</HexRangeHighAddress><HexOffset>0</HexOffset><Oh166RecLen>16</Oh166RecLen></OPTHX>
          <Simulator><UseSimulator>1</UseSimulator><LoadApplicationAtStartup>1</LoadApplicationAtStartup><RunToMain>1</RunToMain></Simulator>
          <Target><UseTarget>0</UseTarget></Target>
        </DebugOption>
        <Utilities>
          <Flash1><UseTargetDll>0</UseTargetDll><UseExternalTool>0</UseExternalTool><RunIndependent>0</RunIndependent><UpdateFlashBeforeDebugging>0</UpdateFlashBeforeDebugging><Capability>0</Capability><DriverSelection>-1</DriverSelection></Flash1>
          <bUseTDR>0</bUseTDR>
        </Utilities>
        <Target51>
          <Target51Misc>
            <MemoryModel>2</MemoryModel>
            <RTOS>0</RTOS>
            <RomSize>2</RomSize>
            <HadIRAM>1</HadIRAM>
            <HadXRAM>` + c51Ternary(xram > 0, "1", "0") + `</HadXRAM>
            <HadIROM>1</HadIROM>
          </Target51Misc>
          <C51>
            <RegisterColoring>1</RegisterColoring>
            <VariablesInOrder>0</VariablesInOrder>
            <IntegerPromotion>1</IntegerPromotion>
            <UseInterruptVector>1</UseInterruptVector>
            <Fuzzy>3</Fuzzy>
            <Optimize>8</Optimize>
            <WarningLevel>1</WarningLevel>
            <SizeSpeed>1</SizeSpeed>
            <ObjectExtend>1</ObjectExtend>
            <VariousControls>
              <MiscControls></MiscControls>
              <Define></Define>
              <Undefine></Undefine>
              <IncludePath>` + inc + `</IncludePath>
            </VariousControls>
          </C51>
          <Ax51><VariousControls><MiscControls></MiscControls><Define></Define><Undefine></Undefine><IncludePath></IncludePath></VariousControls></Ax51>
          <LD51><VariousControls><MiscControls></MiscControls></VariousControls></LD51>
        </Target51>
      </TargetOption>
      <Groups>
        <Group>
          <GroupName>Application/User/Core</GroupName>
          <Files>
            <File><FileName>main.c</FileName><FileType>1</FileType><FilePath>.\Core\Src\main.c</FilePath></File>
            <File><FileName>blocks.c</FileName><FileType>1</FileType><FilePath>.\Core\Src\blocks.c</FilePath></File>
            <File><FileName>bsp_8051.c</FileName><FileType>1</FileType><FilePath>.\Core\Src\bsp_8051.c</FilePath></File>` + extraSrcXML.String() + `
          </Files>
        </Group>
        <Group>
          <GroupName>Application/Headers</GroupName>
          <Files>
            <File><FileName>bsp_hal.h</FileName><FileType>5</FileType><FilePath>.\Core\Inc\bsp_hal.h</FilePath></File>
            <File><FileName>blocks.h</FileName><FileType>5</FileType><FilePath>.\Core\Inc\blocks.h</FilePath></File>
            <File><FileName>board_pins.h</FileName><FileType>5</FileType><FilePath>.\Core\Inc\board_pins.h</FilePath></File>
            <File><FileName>tile_app_config.h</FileName><FileType>5</FileType><FilePath>.\Core\Inc\tile_app_config.h</FilePath></File>` + extraHdrXML.String() + `
          </Files>
        </Group>
      </Groups>
    </Target>
  </Targets>
</Project>
`
}

func c51Ternary(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
