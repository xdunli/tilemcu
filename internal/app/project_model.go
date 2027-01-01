package app

import (
	"strings"
)

// ProjectSettings is the IDE-agnostic project abstraction layer. It describes
// how the unified project model is rendered by platform adapters (Keil MDK/C51,
// CMake, bare-metal Makefile, IAR EWARM, STM32CubeIDE, MounRiver Studio,
// PlatformIO, VS Code, SEGGER Embedded Studio, Eclipse CDT, Microchip Studio,
// Arduino IDE, source-only).
type ProjectSettings struct {
	TargetPlatform  string   `json:"targetPlatform"` // keil, cmake, makefile, iar, stm32cubeide, mounriver, platformio, vscode, ses, eclipse-cdt, microchipstudio, arduino, source (single active export target)
	Toolchain       string   `json:"toolchain"`      // armcc6, armcc5, gnu
	CStandard       string   `json:"cStandard"`      // c11, c99, gnu11
	OptLevel        string   `json:"optLevel"`       // -O0, -O1, -O2, -O3, -Os, -Oz
	FloatABI        string   `json:"floatAbi"`       // soft, softfp, hard
	Defines         []string `json:"defines,omitempty"`
	IncludePaths    []string `json:"includePaths,omitempty"`
	LinkerScript    string   `json:"linkerScript,omitempty"`
	FlashBase       string   `json:"flashBase,omitempty"` // optional FLASH ORIGIN override, e.g. 0x00000000 / 0x08000000; empty = architecture default
	StartupFile     string   `json:"startupFile,omitempty"`
	Libraries       []string `json:"libraries,omitempty"`
	SelectedSources []string `json:"selectedSources,omitempty"`
}

var (
	validTargetPlatforms = []string{"keil", "cmake", "makefile", "iar", "stm32cubeide", "mounriver", "platformio", "vscode", "ses", "eclipse-cdt", "microchipstudio", "arduino", "source"}
	validToolchains      = []string{"armcc6", "armcc5", "gnu", "c51"}
	validCStandards      = []string{"c11", "c99", "gnu11"}
	validOptLevels       = []string{"-O0", "-O1", "-O2", "-O3", "-Os", "-Oz"}
	validFloatABIs       = []string{"soft", "softfp", "hard"}
)

func DefaultProjectSettings(chipName string) ProjectSettings {
	chip := ChipByName(chipName)
	core := ""
	if chip != nil {
		core = chip.Core
	}
	libs := []string{}
	if strings.Contains(core, "Cortex-M") {
		libs = append(libs, "cmsis")
	}
	// Small-flash MCUs (for example STM32F103C8T6 with 64 KB) need maximum
	// image-size reduction by default; Keil AC6 maps -Oz to the -Oz tier.
	opt := "-Os"
	if chip != nil && chip.FlashKB > 0 && chip.FlashKB <= 64 {
		opt = "-Oz"
	}
	return ProjectSettings{
		TargetPlatform: "keil",
		Toolchain:      "armcc6",
		CStandard:      "c11",
		OptLevel:       opt,
		FloatABI:       "soft",
		Defines:        []string{"TILEMCU_GENERATED"},
		IncludePaths:   []string{"Core/Inc", "drivers"},
		Libraries:      libs,
	}
}

// EnsureSettings fills an absent or partial settings block with safe defaults.
func (p *Project) EnsureSettings() {
	if p == nil {
		return
	}
	def := DefaultProjectSettings(p.Chip)
	if p.Settings.TargetPlatform == "" {
		p.Settings.TargetPlatform = def.TargetPlatform
	}
	if p.Settings.Toolchain == "" {
		p.Settings.Toolchain = def.Toolchain
	}
	if p.Settings.CStandard == "" {
		p.Settings.CStandard = def.CStandard
	}
	if p.Settings.OptLevel == "" {
		p.Settings.OptLevel = def.OptLevel
	}
	if p.Settings.FloatABI == "" {
		p.Settings.FloatABI = def.FloatABI
	}
	if len(p.Settings.Defines) == 0 {
		p.Settings.Defines = def.Defines
	}
	if len(p.Settings.IncludePaths) == 0 {
		p.Settings.IncludePaths = def.IncludePaths
	}
	if p.Settings.Libraries == nil {
		p.Settings.Libraries = def.Libraries
	}
	p.NormalizeSettings()
}

func normalizeChoice(val string, allowed []string, def string) string {
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimSpace(val), a) {
			return a
		}
	}
	return def
}

func (p *Project) NormalizeSettings() {
	if p == nil {
		return
	}
	s := &p.Settings
	if c := canonicalExportTarget(s.TargetPlatform); c != "" {
		s.TargetPlatform = c
	} else {
		s.TargetPlatform = "keil"
	}
	s.Toolchain = normalizeChoice(s.Toolchain, validToolchains, "armcc6")
	s.CStandard = normalizeChoice(s.CStandard, validCStandards, "c11")
	s.OptLevel = normalizeChoice(s.OptLevel, validOptLevels, DefaultProjectSettings(p.Chip).OptLevel)
	s.FloatABI = normalizeChoice(s.FloatABI, validFloatABIs, "soft")
	s.Defines = cleanStringList(s.Defines)
	s.IncludePaths = cleanStringList(s.IncludePaths)
	s.Libraries = cleanStringList(s.Libraries)
	s.LinkerScript = strings.TrimSpace(s.LinkerScript)
	s.FlashBase = strings.TrimSpace(s.FlashBase)
	s.StartupFile = strings.TrimSpace(s.StartupFile)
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

func parseListField(s string) []string {
	return cleanStringList(splitListField(s))
}

func joinListField(list []string) string {
	return strings.Join(list, ", ")
}

// TargetEnabled reports whether a platform adapter should emit files. Only one
// target platform is active per project; legacy "all" values are normalized to
// "keil" by NormalizeSettings so exports never dump every build system at once.
func (p *Project) TargetEnabled(platform string) bool {
	t := p.Settings.TargetPlatform
	if t == "" || t == "all" {
		t = "keil"
	}
	return t == platform
}
