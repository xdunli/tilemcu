//go:build js && codegen_worker

package app

import (
	"path"
	"strings"
)

var activeIDEWriterCapture *ideWriterCapture

func beginIDEWriterCapture() *ideWriterCapture {
	c := &ideWriterCapture{}
	activeIDEWriterCapture = c
	return c
}

func endIDEWriterCapture() {
	activeIDEWriterCapture = nil
}

func snapshotIDEProject(p *Project) ideProjectSnapshot {
	if p == nil {
		return ideProjectSnapshot{}
	}
	return ideProjectSnapshot{
		Name:         p.Name,
		Chip:         p.Chip,
		BusinessCode: p.BusinessCode,
		Settings: ideProjectSettingsSnapshot{
			TargetPlatform: p.Settings.TargetPlatform,
			Toolchain:      p.Settings.Toolchain,
			CStandard:      p.Settings.CStandard,
			OptLevel:       p.Settings.OptLevel,
			FloatABI:       p.Settings.FloatABI,
			Defines:        append([]string{}, p.Settings.Defines...),
			IncludePaths:   append([]string{}, p.Settings.IncludePaths...),
		},
		ResolvedIncludePaths:   buildIncludePaths(p),
		HasLegacyStdPeriphTree: hasLegacyStdPeriphTree(p),
		HasCompatHALHeader:     importedHasCompatHALHeader(p),
	}
}

func snapshotIDELayout(l platformLayout) ideLayoutSnapshot {
	return ideLayoutSnapshot{
		ProjectName: l.ProjectName,
		Device:      l.Device,
		Vendor:      l.Vendor,
		Core:        l.Core,
		CPUTag:      l.CPUTag,
		FlashKB:     l.FlashKB,
		RAMKB:       l.RAMKB,
		Sources:     append([]string{}, l.Sources...),
		IsCortexM:   l.IsCortexM,
		RealSDK:     l.RealSDK,
		DeviceMacro: l.DeviceMacro,
		Toolchain:   l.Toolchain,
	}
}

func recordIDEWriterJob(kind string, p *Project, l platformLayout, mutate func(*ideWriterJob)) {
	if activeIDEWriterCapture == nil {
		return
	}
	job := ideWriterJob{
		Kind:    kind,
		Project: snapshotIDEProject(p),
		Layout:  snapshotIDELayout(l),
	}
	if mutate != nil {
		mutate(&job)
	}
	activeIDEWriterCapture.Jobs = append(activeIDEWriterCapture.Jobs, job)
}

// Worker-side stand-ins for the native-only IDE project writers. The codegen
// worker records the writer inputs; the main module passes them to the lazy
// ide_writer worker when exporting.
func keilUVProjX(p *Project, l platformLayout, startupASM, linkerSCT string) string {
	recordIDEWriterJob("keil_proj", p, l, func(j *ideWriterJob) {
		j.StartupASM = startupASM
		j.LinkerSCT = linkerSCT
	})
	return ""
}

func keilUVOptX(p *Project, l platformLayout, startupASM string) string {
	recordIDEWriterJob("keil_opt", p, l, func(j *ideWriterJob) {
		j.StartupASM = startupASM
	})
	return ""
}

func iarProjectFiles(p *Project, l platformLayout, sources []string) []GeneratedFile {
	recordIDEWriterJob("iar", p, l, func(j *ideWriterJob) {
		j.Sources = append([]string{}, sources...)
	})
	return nil
}

func cubeIDEProjectFiles(p *Project, l platformLayout, linkerPath string) []GeneratedFile {
	recordIDEWriterJob("cubeide", p, l, func(j *ideWriterJob) {
		j.LinkerPath = linkerPath
	})
	return nil
}

func mounRiverProjectFiles(p *Project, l platformLayout, linkerPath, march, abi string, includes, defines []string, usePrintfFloat ...bool) []GeneratedFile {
	recordIDEWriterJob("mounriver", p, l, func(j *ideWriterJob) {
		j.LinkerPath = linkerPath
		j.March = march
		j.ABI = abi
		j.Includes = append([]string{}, includes...)
		j.Defines = append([]string{}, defines...)
	})
	return nil
}

func applyExtraIDEProject(p *Project, gen *GeneratedProject) {
	if activeIDEWriterCapture == nil || p == nil || gen == nil {
		return
	}
	target := effectiveExportTargetKey(p)
	if !isExtraIDETarget(target) {
		return
	}
	proj := snapshotIDEProject(p)
	layout := snapshotIDELayout(platformLayoutFor(p, gen.Files))
	if target == "arduino" && projectIsESP8266ArduinoChip(p) {
		activeIDEWriterCapture.ESP8266ComponentBSP = esp8266ArduinoComponentBSP(p)
	}
	if target == "arduino" && arduinoSTM32FamilyDefine(p) != "" {
		for _, f := range gen.Files {
			fp := strings.ReplaceAll(strings.TrimSpace(f.Path), "\\", "/")
			if strings.EqualFold(path.Base(fp), "bsp_stm32.c") {
				activeIDEWriterCapture.STM32ArduinoBSP = adaptSTM32ArduinoBSP(f.Content)
				break
			}
		}
	}
	activeIDEWriterCapture.ExtraIDE = true
	activeIDEWriterCapture.ExtraProject = &proj
	activeIDEWriterCapture.ExtraLayout = &layout
}
