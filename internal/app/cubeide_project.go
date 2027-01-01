//go:build !js

package app

import (
	"fmt"
	"path/filepath"
	"strings"
)

// STM32CubeIDE / Eclipse CDT managed-build project generator.
// It emits .project, .cproject and .settings so the exported source tree can be
// opened directly via File -> Open Projects from File System / Import Existing
// Project in STM32CubeIDE, using ST's GNU Arm GCC managed build.

func cubeIDEProjectFile(l platformLayout) string {
	name := l.ProjectName
	if name == "" {
		name = "tilemcu_project"
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!-- TileMCU generated STM32CubeIDE project -->\n")
	b.WriteString("<projectDescription>\n")
	b.WriteString("  <name>" + xmlEscape(name) + "</name>\n")
	b.WriteString("  <comment>TileMCU generated STM32CubeIDE project</comment>\n")
	b.WriteString("  <projects/>\n")
	b.WriteString("  <buildSpec>\n")
	b.WriteString("    <buildCommand>\n")
	b.WriteString("      <name>org.eclipse.cdt.managedbuilder.core.genmakebuilder</name>\n")
	b.WriteString("      <triggers>clean,full,incremental,</triggers>\n")
	b.WriteString("      <arguments>\n        <dictionary>\n")
	b.WriteString("          <key>org.eclipse.cdt.make.core.cleanBuildTarget</key><value>clean</value>\n")
	b.WriteString("          <key>org.eclipse.cdt.make.core.enableFullBuild</key><value>true</value>\n")
	b.WriteString("          <key>org.eclipse.cdt.make.core.enableCleanBuild</key><value>true</value>\n")
	b.WriteString("          <key>org.eclipse.cdt.make.core.enableAutoBuild</key><value>false</value>\n")
	b.WriteString("          <key>org.eclipse.cdt.make.core.fullBuildTarget</key><value>all</value>\n")
	b.WriteString("          <key>org.eclipse.cdt.make.core.build.location</key><value>${workspace_loc:/" + xmlEscape(name) + "/Debug}</value>\n")
	b.WriteString("        </dictionary>\n      </arguments>\n")
	b.WriteString("    </buildCommand>\n")
	b.WriteString("    <buildCommand>\n")
	b.WriteString("      <name>org.eclipse.cdt.managedbuilder.core.ScannerConfigBuilder</name>\n")
	b.WriteString("      <triggers>full,incremental,</triggers>\n")
	b.WriteString("      <arguments/>\n")
	b.WriteString("    </buildCommand>\n")
	b.WriteString("  </buildSpec>\n")
	b.WriteString("  <natures>\n")
	b.WriteString("    <nature>com.st.stm32cube.ide.mcu.MCUProjectNature</nature>\n")
	b.WriteString("    <nature>org.eclipse.cdt.core.cnature</nature>\n")
	b.WriteString("    <nature>org.eclipse.cdt.managedbuilder.core.managedBuildNature</nature>\n")
	b.WriteString("    <nature>com.st.stm32cube.ide.mcu.MCUManagedBuildNature</nature>\n")
	b.WriteString("    <nature>org.eclipse.cdt.core.ccnature</nature>\n")
	b.WriteString("    <nature>org.eclipse.cdt.managedbuilder.core.ScannerConfigNature</nature>\n")
	b.WriteString("  </natures>\n")
	b.WriteString("</projectDescription>\n")
	return b.String()
}

func cubeIDESettingsPrefs() string {
	return "# TileMCU generated STM32CubeIDE settings\neclipse.preferences.version=1\nencoding/<project>=UTF-8\n"
}

func cubeIDECPUValue(core string) string {
	c := strings.ToLower(strings.ReplaceAll(core, " ", ""))
	c = strings.TrimPrefix(c, "arm")
	switch {
	case strings.Contains(c, "cortex-m0plus"):
		return "cortexm0plus"
	case strings.Contains(c, "cortex-m0"):
		return "cortexm0"
	case strings.Contains(c, "cortex-m4"):
		return "cortexm4"
	case strings.Contains(c, "cortex-m7"):
		return "cortexm7"
	case strings.Contains(c, "cortex-m33"):
		return "cortexm33"
	case strings.Contains(c, "cortex-m23"):
		return "cortexm23"
	case strings.Contains(c, "cortex-m55"):
		return "cortexm55"
	}
	return "cortexm3"
}

func cubeIDEOptValue(opt string) string {
	switch opt {
	case "-O0":
		return "com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.optimization.level.value.none"
	case "-O1":
		return "com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.optimization.level.value.o1"
	case "-O2":
		return "com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.optimization.level.value.o2"
	case "-O3":
		return "com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.optimization.level.value.o3"
	case "-Os", "-Oz":
		return "com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.optimization.level.value.os"
	}
	return "com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.optimization.level.value.none"
}

func cubeIDEIncludeValue(inc string) string {
	clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(inc), "\\", "/"), "./")
	if clean == "" {
		return ""
	}
	if filepath.IsAbs(clean) {
		return clean
	}
	if strings.HasPrefix(clean, "../") {
		return "../" + clean
	}
	return "../" + clean
}

func cubeIDELinkerValue(linker string) string {
	clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(linker), "\\", "/"), "./")
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "../") {
		return "../" + clean
	}
	if filepath.IsAbs(clean) {
		return clean
	}
	return "${workspace_loc:/${ProjName}/" + clean + "}"
}

func cubeIDECompilerFlags(p *Project) string {
	s := p.Settings
	flags := []string{}
	std := s.CStandard
	if std == "" {
		std = "c11"
	}
	flags = append(flags, "-std="+std)
	flags = append(flags, "-Wall", "-Wextra", "-Wno-unused-parameter")
	if hasLegacyStdPeriphTree(p) || importedHasCompatHALHeader(p) {
		flags = append(flags, "-include", "../Core/Inc/tilemcu_legacy_compat.h")
	}
	return strings.Join(flags, " ")
}

func cubeIDECProjectFile(p *Project, l platformLayout, linkerPath string) string {
	s := p.Settings
	name := l.ProjectName
	if name == "" {
		name = "tilemcu_project"
	}
	defines := cleanStringList(s.Defines)
	includes := []string{}
	seen := map[string]bool{}
	for _, inc := range buildIncludePaths(p) {
		v := cubeIDEIncludeValue(inc)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		includes = append(includes, v)
	}
	cpu := cubeIDECPUValue(l.Core)
	fpu := "fpvzero"
	abi := "soft"
	if s.FloatABI == "softfp" || s.FloatABI == "hard" {
		switch cpu {
		case "cortexm4":
			fpu, abi = "fpv4spd16", s.FloatABI
		case "cortexm7", "cortexm33":
			fpu, abi = "fpv5spd16", s.FloatABI
		}
	}
	opt := cubeIDEOptValue(s.OptLevel)
	flags := cubeIDECompilerFlags(p)
	linker := cubeIDELinkerValue(linkerPath)
	if linker == "" {
		linker = "${workspace_loc:/${ProjName}/Core/Linker/generated_flash.ld}"
	}
	linkerFlags := "-Wl,--gc-sections -Wl,-Map=${ProjName}.map -Wl,--no-warn-rwx-segments -specs=nano.specs -specs=nosys.specs -lm"

	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\"?>\n")
	b.WriteString("<?fileVersion 4.0.0?>\n")
	b.WriteString("<!-- TileMCU generated STM32CubeIDE project -->\n")
	b.WriteString("<cproject storage_type_id=\"org.eclipse.cdt.core.XmlProjectDescriptionStorage\">\n")
	b.WriteString("  <storageModule moduleId=\"org.eclipse.cdt.core.settings\">\n")

	configs := []struct {
		kind    string // debug / release
		cfgName string
		baseID  int
	}{
		{"debug", "Debug", 1100},
		{"release", "Release", 1200},
	}

	for _, cfg := range configs {
		cfgID := fmt.Sprintf("com.st.stm32cube.ide.mcu.gnu.managedbuild.config.exe.%s.%d", cfg.kind, cfg.baseID)
		toolchainID := fmt.Sprintf("com.st.stm32cube.ide.mcu.gnu.managedbuild.toolchain.exe.%s.%d", cfg.kind, cfg.baseID+1)
		asmID := fmt.Sprintf("com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler.%d", cfg.baseID+2)
		ccID := fmt.Sprintf("com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.%d", cfg.baseID+10)
		ldID := fmt.Sprintf("com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.%d", cfg.baseID+20)
		ocID := fmt.Sprintf("com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.objcopy.bin.%d", cfg.baseID+30)
		buildProps := "org.eclipse.cdt.build.core.buildArtefactType=org.eclipse.cdt.build.core.buildArtefactType.exe,org.eclipse.cdt.build.core.buildType=org.eclipse.cdt.build.core.buildType." + cfg.kind

		b.WriteString("    <cconfiguration id=\"" + cfgID + "\">\n")
		b.WriteString("      <storageModule buildSystemId=\"org.eclipse.cdt.managedbuilder.core.configurationDataProvider\" id=\"" + cfgID + "\" itemsPerPage=\"1\" moduleId=\"org.eclipse.cdt.core.settings\" name=\"" + cfg.cfgName + "\">\n")
		b.WriteString("        <externalSettings/>\n")
		b.WriteString("        <extensions>\n")
		for _, ext := range []struct{ id, point string }{
			{"org.eclipse.cdt.core.ELF", "org.eclipse.cdt.core.BinaryParser"},
			{"org.eclipse.cdt.core.GASErrorParser", "org.eclipse.cdt.core.ErrorParser"},
			{"org.eclipse.cdt.core.GmakeErrorParser", "org.eclipse.cdt.core.ErrorParser"},
			{"org.eclipse.cdt.core.GLDErrorParser", "org.eclipse.cdt.core.ErrorParser"},
			{"org.eclipse.cdt.core.CWDLocator", "org.eclipse.cdt.core.ErrorParser"},
			{"org.eclipse.cdt.core.GCCErrorParser", "org.eclipse.cdt.core.ErrorParser"},
		} {
			b.WriteString("          <extension id=\"" + ext.id + "\" point=\"" + ext.point + "\"/>\n")
		}
		b.WriteString("        </extensions>\n")
		b.WriteString("      </storageModule>\n")
		b.WriteString("      <storageModule moduleId=\"cdtBuildSystem\" version=\"4.0.0\">\n")
		b.WriteString("        <configuration artifactExtension=\"elf\" artifactName=\"${ProjName}\" buildArtefactType=\"org.eclipse.cdt.build.core.buildArtefactType.exe\" buildProperties=\"" + buildProps + "\" cleanCommand=\"rm -rf\" description=\"TileMCU generated\" id=\"" + cfgID + "\" name=\"" + cfg.cfgName + "\" parent=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.config.exe." + cfg.kind + "\">\n")
		b.WriteString("          <folderInfo id=\"" + cfgID + ".\" name=\"/\" resourcePath=\"\">\n")
		b.WriteString("            <toolChain id=\"" + toolchainID + "\" name=\"MCU ARM GCC\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.toolchain.exe." + cfg.kind + "\">\n")
		b.WriteString(fmt.Sprintf("              <option id=\"com.st.stm32cube.ide.mcu.option.internal.toolchain.type.%d\" name=\"Internal Toolchain\" superClass=\"com.st.stm32cube.ide.mcu.option.internal.toolchain.type\" value=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.option.toolchain.arm\" valueType=\"string\"/>\n", cfg.baseID+2))
		b.WriteString(fmt.Sprintf("              <targetPlatform archList=\"all\" binaryParser=\"org.eclipse.cdt.core.ELF\" id=\"cdt.managedbuild.targetPlatform.gnu.cross.%d\" isAbstract=\"false\" osList=\"all\" superClass=\"cdt.managedbuild.targetPlatform.gnu.cross\"/>\n", cfg.baseID+3))
		b.WriteString(fmt.Sprintf("              <builder buildPath=\"${workspace_loc:/%s/%s}\" id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.builder.%d\" keepEnvironmentInBuildfile=\"false\" managedBuildOn=\"true\" name=\"Gnu Make Builder\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.builder\"/>\n", xmlEscape(name), cfg.cfgName, cfg.baseID+4))

		// Assembler.
		b.WriteString("              <tool id=\"" + asmID + "\" name=\"MCU GCC Assembler\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler\">\n")
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler.option.debuglevel.%d\" name=\"Debug level\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler.option.debuglevel\" useByScannerDiscovery=\"false\" value=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler.option.debuglevel.value.g3\" valueType=\"enumerated\"/>\n", cfg.baseID+5))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler.option.definedsymbols.%d\" name=\"Define symbols (-D)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler.option.definedsymbols\" useByScannerDiscovery=\"false\" valueType=\"definedSymbols\"/>\n", cfg.baseID+6))
		b.WriteString("                <inputType id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler.input." + fmt.Sprintf("%d", cfg.baseID+7) + "\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.assembler.input\"/>\n")
		b.WriteString("              </tool>\n")

		// C compiler.
		b.WriteString("              <tool id=\"" + ccID + "\" name=\"MCU GCC Compiler\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler\">\n")
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.optimization.level.%d\" name=\"Optimization level\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.optimization.level\" useByScannerDiscovery=\"false\" value=\"%s\" valueType=\"enumerated\"/>\n", cfg.baseID+11, opt))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.debuglevel.%d\" name=\"Debug level\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.debuglevel\" useByScannerDiscovery=\"false\" value=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.debuglevel.value.g3\" valueType=\"enumerated\"/>\n", cfg.baseID+12))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.ffunction.%d\" name=\"Place functions in their own sections (-ffunction-sections)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.ffunction\" useByScannerDiscovery=\"false\" value=\"true\" valueType=\"boolean\"/>\n", cfg.baseID+13))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.fdata.%d\" name=\"Place data in their own sections (-fdata-sections)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.fdata\" useByScannerDiscovery=\"false\" value=\"true\" valueType=\"boolean\"/>\n", cfg.baseID+14))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.definedsymbols.%d\" name=\"Define symbols (-D)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.definedsymbols\" useByScannerDiscovery=\"false\" valueType=\"definedSymbols\">\n", cfg.baseID+15))
		for _, d := range defines {
			b.WriteString("                  <listOptionValue builtIn=\"false\" value=\"" + xmlEscape(d) + "\"/>\n")
		}
		b.WriteString("                </option>\n")
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.includepaths.%d\" name=\"Include paths (-I)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.includepaths\" useByScannerDiscovery=\"false\" valueType=\"includePath\">\n", cfg.baseID+16))
		for _, inc := range includes {
			b.WriteString("                  <listOptionValue builtIn=\"false\" value=\"" + xmlEscape(inc) + "\"/>\n")
		}
		b.WriteString("                </option>\n")
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.mcpu.%d\" name=\"MCU CPU (-mcpu)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.mcpu\" useByScannerDiscovery=\"false\" value=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.mcpu.value.%s\" valueType=\"enumerated\"/>\n", cfg.baseID+17, cpu))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.fpu.%d\" name=\"Floating point unit\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.fpu\" useByScannerDiscovery=\"false\" value=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.fpu.value.%s\" valueType=\"enumerated\"/>\n", cfg.baseID+18, fpu))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.floatabi.%d\" name=\"Floating point ABI\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.floatabi\" useByScannerDiscovery=\"false\" value=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.floatabi.value.%s\" valueType=\"enumerated\"/>\n", cfg.baseID+19, abi))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.otherflags.%d\" name=\"Other flags\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.otherflags\" useByScannerDiscovery=\"false\" value=\"%s\" valueType=\"string\"/>\n", cfg.baseID+20, xmlEscape(flags)))
		b.WriteString("                <inputType id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.input.c." + fmt.Sprintf("%d", cfg.baseID+21) + "\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.input.c\"/>\n")
		b.WriteString("              </tool>\n")

		// Linker.
		b.WriteString("              <tool id=\"" + ldID + "\" name=\"MCU GCC Linker\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker\">\n")
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.option.script.%d\" name=\"Linker Script (-T)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.option.script\" useByScannerDiscovery=\"false\" value=\"%s\" valueType=\"string\"/>\n", cfg.baseID+22, xmlEscape(linker)))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.option.gc.%d\" name=\"Discard unused sections (-Wl,--gc-sections)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.option.gc\" useByScannerDiscovery=\"false\" value=\"true\" valueType=\"boolean\"/>\n", cfg.baseID+23))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.option.misc.%d\" name=\"Linker flags\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.option.misc\" useByScannerDiscovery=\"false\" value=\"%s\" valueType=\"string\"/>\n", cfg.baseID+24, xmlEscape(linkerFlags)))
		b.WriteString("                <inputType id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.input." + fmt.Sprintf("%d", cfg.baseID+25) + "\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.linker.input\"/>\n")
		b.WriteString("              </tool>\n")

		// Post-build binary/hex output.
		b.WriteString("              <tool id=\"" + ocID + "\" name=\"MCU/MPU Post build outputs\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.objcopy.bin\">\n")
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.objcopy.bin.option.convert.%d\" name=\"Convert to binary file (-O binary)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.objcopy.bin.option.convert\" useByScannerDiscovery=\"false\" value=\"true\" valueType=\"boolean\"/>\n", cfg.baseID+31))
		b.WriteString(fmt.Sprintf("                <option id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.objcopy.bin.option.convert.hex.%d\" name=\"Convert to Intel Hex file (-O ihex)\" superClass=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.objcopy.bin.option.convert.hex\" useByScannerDiscovery=\"false\" value=\"true\" valueType=\"boolean\"/>\n", cfg.baseID+32))
		b.WriteString("              </tool>\n")

		b.WriteString("            </toolChain>\n")
		b.WriteString("          </folderInfo>\n")
		b.WriteString("          <sourceEntries>\n")
		b.WriteString("            <entry excluding=\"Debug|Release\" flags=\"VALUE_WORKSPACE_PATH|RESOLVED\" kind=\"sourcePath\" name=\"\"/>\n")
		b.WriteString("          </sourceEntries>\n")
		b.WriteString("        </configuration>\n")
		b.WriteString("      </storageModule>\n")
		b.WriteString("      <storageModule moduleId=\"org.eclipse.cdt.core.externalSettings\"/>\n")
		b.WriteString("    </cconfiguration>\n")
	}

	b.WriteString("  </storageModule>\n")
	b.WriteString("  <storageModule moduleId=\"cdtBuildSystem\" version=\"4.0.0\">\n")
	b.WriteString("    <project id=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.project." + xmlEscape(name) + "\" name=\"" + xmlEscape(name) + "\" projectType=\"com.st.stm32cube.ide.mcu.gnu.managedbuild.projectType.exe\"/>\n")
	b.WriteString("  </storageModule>\n")
	b.WriteString("  <storageModule moduleId=\"org.eclipse.cdt.core.LanguageSettingsProviders\"/>\n")
	b.WriteString("</cproject>\n")
	return b.String()
}

func cubeIDEProjectFiles(p *Project, l platformLayout, linkerPath string) []GeneratedFile {
	return []GeneratedFile{
		{Path: ".project", Content: cubeIDEProjectFile(l)},
		{Path: ".cproject", Content: cubeIDECProjectFile(p, l, linkerPath)},
		{Path: ".settings/org.eclipse.core.resources.prefs", Content: cubeIDESettingsPrefs()},
	}
}
