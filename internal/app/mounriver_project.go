//go:build !js

package app

import (
	"fmt"
	"hash/fnv"
	"path/filepath"
	"strings"
)

// MounRiver Studio (MRS2/MRS3) project generator for RISC-V chips (CH32V etc).
//
// MRS uses an Eclipse CDT managed-build RISC-V project layout:
//   .project      Eclipse project description
//   .cproject     GNU MCU Eclipse RISC-V managed build configuration
//   .template     WCH-Link download / target settings
//   <name>.wvproj marker file opened by MRS (MRS2/3 uses the filename as project name)
//
// The generated sources remain in the normal TileMCU layout (Core/, drivers/, extra/);
// the .cproject sourceEntries and include paths point directly at those folders.

const (
	mrsConfigID     = "ilg.gnumcueclipse.managedbuild.cross.riscv.config.elf.release.1008047074"
	mrsToolchainID  = "ilg.gnumcueclipse.managedbuild.cross.riscv.toolchain.elf.release.231146001"
	mrsTargetPlatID = "ilg.gnumcueclipse.managedbuild.cross.riscv.targetPlatform.1944008784"
	mrsBuilderID    = "ilg.gnumcueclipse.managedbuild.cross.riscv.builder.1421508906"
	mrsAsmID        = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.assembler.1244756189"
	mrsAsmInputID   = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.assembler.input.126366858"
	mrsAsmIncID     = "ilg.gnumcueclipse.managedbuild.cross.riscv.option.assembler.include.paths.1034038285"
	mrsCCompID      = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.c.compiler.1731377187"
	mrsCCompInputID = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.c.compiler.input.2036806839"
	mrsCIncID       = "ilg.gnumcueclipse.managedbuild.cross.riscv.option.c.compiler.include.paths.1567947810"
	mrsCDefsID      = "ilg.gnumcueclipse.managedbuild.cross.riscv.option.c.compiler.defs.177116515"
	mrsCStdID       = "ilg.gnumcueclipse.managedbuild.cross.riscv.option.c.compiler.std.2020844713"
	mrsCppCompID    = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.cpp.compiler.1610882921"
	mrsCLinkID      = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.c.linker.1620074387"
	mrsCLinkInputID = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.c.linker.input.1859223768"
	mrsCppLinkID    = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.cpp.linker.1947503520"
	mrsArchiverID   = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.archiver.1292785366"
	mrsFlashID      = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.createflash.1801165667"
	mrsListingID    = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.createlisting.1356766765"
	mrsPrintSizeID  = "ilg.gnumcueclipse.managedbuild.cross.riscv.tool.printsize.712424314"
	mrsOptBase      = "ilg.gnumcueclipse.managedbuild.cross.riscv.option."
)

func mounRiverOptionName(sc string) string {
	switch strings.TrimPrefix(sc, mrsOptBase) {
	case "addtools.createflash":
		return "Create flash image"
	case "addtools.createlisting":
		return "Create extended listing"
	case "addtools.printsize":
		return "Print size"
	case "optimization.level":
		return "Optimization level"
	case "optimization.messagelength":
		return "Message length (-fmessage-length)"
	case "optimization.signedchar":
		return "Signed char (-fsigned-char)"
	case "optimization.functionsections":
		return "Function sections (-ffunction-sections)"
	case "optimization.datasections":
		return "Data sections (-fdata-sections)"
	case "optimization.nocommon":
		return "No common unitialized (-fno-common)"
	case "target.isa.base":
		return "Architecture"
	case "target.abi.integer":
		return "Integer ABI"
	case "target.isa.multiply":
		return "Multiply extension (RVM)"
	case "target.isa.compressed":
		return "Compressed extension (RVC)"
	case "target.isa.atomic":
		return "Atomic extension (RVA)"
	case "target.isa.xw":
		return "Extra Compressed extension (RVXW)"
	case "target.saverestore":
		return "Small prologue/epilogue (-msave-restore)"
	case "command.prefix":
		return "Prefix"
	case "command.c":
		return "C compiler"
	case "command.cpp":
		return "C++ compiler"
	case "command.ar":
		return "Archiver"
	case "command.objcopy":
		return "Hex/Bin converter"
	case "command.objdump":
		return "Listing generator"
	case "command.size":
		return "Size command"
	case "command.make":
		return "Build command"
	case "command.rm":
		return "Remove command"
	case "warnings.unused":
		return "Warn on various unused elements (-Wunused)"
	case "warnings.uninitialized":
		return "Warn on uninitialized variables (-Wuninitialised)"
	case "assembler.usepreprocessor":
		return "Use preprocessor"
	case "c.compiler.std":
		return "Language standard"
	case "c.linker.gcsections", "cpp.linker.gcsections":
		return "Remove unused sections (-Xlinker --gc-sections)"
	case "c.linker.nostart", "cpp.linker.nostart":
		return "Do not use standard start files (-nostartfiles)"
	case "c.linker.usenewlibnano", "cpp.linker.usenewlibnano":
		return "Use newlib-nano (--specs=nano.specs)"
	case "c.linker.useprintffloat", "cpp.linker.useprintffloat":
		return "Use float with printf (-u _printf_float)"
	case "c.linker.usenewlibnosys":
		return "Do not use syscalls (--specs=nosys.specs)"
	case "createlisting.source":
		return "Display source (--source|-S)"
	case "createlisting.allheaders":
		return "Display all headers (--all-headers|-x)"
	case "createlisting.demangle":
		return "Demangle names (--demangle|-C)"
	case "createlisting.linenumbers":
		return "Display line numbers (--line-numbers|-l)"
	case "createlisting.wide":
		return "Wide lines (--wide|-w)"
	case "createlisting.disassemble":
		return "Disassemble (--disassemble|-d)"
	}
	return ""
}

func mounRiverOptionNum(superClass string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(superClass))
	return 100000000 + int(h.Sum32()%899999999)
}

func mounRiverOptLevelSuffix(opt string) string {
	switch strings.TrimSpace(opt) {
	case "-O0":
		return "none"
	case "-O1":
		return "optimize"
	case "-O2":
		return "more"
	case "-O3":
		return "most"
	case "-Os", "-Oz":
		return "size"
	}
	return "none"
}

func mounRiverCStdSuffix(std string) string {
	switch strings.ToLower(strings.TrimSpace(std)) {
	case "c99":
		return "c99"
	case "c11":
		return "c11"
	case "gnu11":
		return "gnu11"
	}
	return "gnu11"
}

func mounRiverWorkspaceQuote(rel string) string {
	clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "./")
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" {
		return ""
	}
	return "\"${workspace_loc:/${ProjName}/" + clean + "}\""
}

func mounRiverIncludeValue(rel string) string {
	clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "./")
	if clean == "" {
		return ""
	}
	if filepath.IsAbs(clean) {
		return "\"" + clean + "\""
	}
	return mounRiverWorkspaceQuote(clean)
}

func mounRiverLinkerValue(rel string) string {
	clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "./")
	if clean == "" {
		clean = "Core/Linker/generated_flash.ld"
	}
	if filepath.IsAbs(clean) {
		return "\"" + clean + "\""
	}
	return mounRiverWorkspaceQuote(clean)
}

// mounRiverSourceExcludes lists folders that must stay out of the MRS managed
// build. The export folder may also contain optional extra packages (wasm,
// rt-thread) or projects left behind after switching targets in the same
// folder; those must not be discovered as MounRiver sources, otherwise MRS
// generates subdir.mk rules for them with the wrong include paths.
func mounRiverSourceExcludes() string {
	return strings.Join([]string{
		"obj",
		"wasm",
		"rt-thread",
		"MDK-ARM",
		"EWARM",
		"cmake",
		".settings",
		".vscode",
		".pio",
		".git",
		"Setup",
		"reports",
		".tilemcu_versions",
	}, "|")
}

func mounRiverProjectFile(l platformLayout) string {
	name := l.ProjectName
	if name == "" {
		name = "tilemcu_project"
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!-- TileMCU generated MounRiver Studio project -->\n")
	b.WriteString("<projectDescription>\n")
	b.WriteString("  <name>" + xmlEscape(name) + "</name>\n")
	b.WriteString("  <comment>TileMCU generated MounRiver Studio project</comment>\n")
	b.WriteString("  <projects>\n  </projects>\n")
	b.WriteString("  <buildSpec>\n")
	b.WriteString("    <buildCommand>\n")
	b.WriteString("      <name>org.eclipse.cdt.managedbuilder.core.genmakebuilder</name>\n")
	b.WriteString("      <triggers>clean,full,incremental,</triggers>\n")
	b.WriteString("      <arguments>\n      </arguments>\n")
	b.WriteString("    </buildCommand>\n")
	b.WriteString("    <buildCommand>\n")
	b.WriteString("      <name>org.eclipse.cdt.managedbuilder.core.ScannerConfigBuilder</name>\n")
	b.WriteString("      <triggers>full,incremental,</triggers>\n")
	b.WriteString("      <arguments>\n      </arguments>\n")
	b.WriteString("    </buildCommand>\n")
	b.WriteString("  </buildSpec>\n")
	b.WriteString("  <natures>\n")
	b.WriteString("    <nature>org.eclipse.cdt.core.cnature</nature>\n")
	b.WriteString("    <nature>org.eclipse.cdt.managedbuilder.core.managedBuildNature</nature>\n")
	b.WriteString("    <nature>org.eclipse.cdt.managedbuilder.core.ScannerConfigNature</nature>\n")
	b.WriteString("  </natures>\n")
	b.WriteString("  <filteredResources>\n")
	b.WriteString("    <filter>\n")
	b.WriteString("      <id>1735000000000</id>\n")
	b.WriteString("      <name></name>\n")
	b.WriteString("      <type>22</type>\n")
	b.WriteString("      <matcher>\n")
	b.WriteString("        <id>org.eclipse.ui.ide.multiFilter</id>\n")
	b.WriteString("        <arguments>1.0-name-matches-false-false-*.wvproj</arguments>\n")
	b.WriteString("      </matcher>\n")
	b.WriteString("    </filter>\n")
	b.WriteString("  </filteredResources>\n")
	b.WriteString("</projectDescription>\n")
	return b.String()
}

func mounRiverCProjectFile(p *Project, l platformLayout, linkerPath, march, abi string, includes, defines []string, usePrintfFloat ...bool) string {
	printfFloat := len(usePrintfFloat) > 0 && usePrintfFloat[0]
	name := l.ProjectName
	if name == "" {
		name = "tilemcu_project"
	}
	optSuffix := mounRiverOptLevelSuffix(p.Settings.OptLevel)
	cStdSuffix := mounRiverCStdSuffix(p.Settings.CStandard)
	base := "rv32i"
	intABI := "ilp32"
	mul, atom, compressed := true, true, true
	if strings.HasPrefix(strings.ToLower(march), "rv32e") || strings.Contains(strings.ToLower(abi), "ilp32e") {
		base = "rv32e"
		intABI = "ilp32e"
		mul = strings.Contains(strings.ToLower(march), "m")
		atom = strings.Contains(strings.ToLower(march), "a")
		compressed = strings.Contains(strings.ToLower(march), "c")
	} else {
		mul = strings.Contains(strings.ToLower(march), "m")
		atom = strings.Contains(strings.ToLower(march), "a")
		compressed = strings.Contains(strings.ToLower(march), "c")
	}
	isWCH := strings.Contains(strings.ToUpper(l.Device+" "+p.Chip+" "+l.Vendor), "CH32") || strings.Contains(strings.ToUpper(l.Vendor), "WCH")
	linkerVal := mounRiverLinkerValue(linkerPath)
	opt := func(sc, val, typ string) string {
		superClass := mrsOptBase + strings.TrimPrefix(sc, mrsOptBase)
		id := fmt.Sprintf("%s.%d", superClass, mounRiverOptionNum(superClass))
		namePart := ""
		if nm := mounRiverOptionName(superClass); nm != "" {
			namePart = " name=\"" + xmlEscape(nm) + "\""
		}
		if val == "" {
			return fmt.Sprintf("              <option id=\"%s\"%s superClass=\"%s\" useByScannerDiscovery=\"false\"/>\n", id, namePart, superClass)
		}
		if typ == "" {
			typ = "string"
		}
		return fmt.Sprintf("              <option id=\"%s\"%s superClass=\"%s\" useByScannerDiscovery=\"false\" value=\"%s\" valueType=\"%s\"/>\n", id, namePart, superClass, xmlEscape(val), typ)
	}
	boolOpt := func(sc string, v bool) string {
		if v {
			return opt(sc, "true", "boolean")
		}
		return opt(sc, "false", "boolean")
	}

	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\"?>\n")
	b.WriteString("<?fileVersion 4.0.0?>\n")
	b.WriteString("<!-- TileMCU generated MounRiver Studio project -->\n")
	b.WriteString("<cproject storage_type_id=\"org.eclipse.cdt.core.XmlProjectDescriptionStorage\">\n")
	b.WriteString("  <storageModule moduleId=\"org.eclipse.cdt.core.settings\">\n")
	b.WriteString("    <cconfiguration id=\"" + mrsConfigID + "\">\n")
	b.WriteString("      <storageModule buildSystemId=\"org.eclipse.cdt.managedbuilder.core.configurationDataProvider\" id=\"" + mrsConfigID + "\" moduleId=\"org.eclipse.cdt.core.settings\" name=\"obj\">\n")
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
	b.WriteString("        <configuration artifactName=\"${ProjName}\" buildArtefactType=\"org.eclipse.cdt.build.core.buildArtefactType.exe\" buildProperties=\"org.eclipse.cdt.build.core.buildArtefactType=org.eclipse.cdt.build.core.buildArtefactType.exe,org.eclipse.cdt.build.core.buildType=org.eclipse.cdt.build.core.buildType.release\" cleanCommand=\"${cross_rm} -rf\" description=\"TileMCU generated MounRiver Studio project\" id=\"" + mrsConfigID + "\" name=\"obj\" parent=\"ilg.gnumcueclipse.managedbuild.cross.riscv.config.elf.release\">\n")
	b.WriteString("          <folderInfo id=\"" + mrsConfigID + ".\" name=\"/\" resourcePath=\"\">\n")
	b.WriteString("            <toolChain id=\"" + mrsToolchainID + "\" name=\"RISC-V Cross GCC\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.toolchain.elf.release\">\n")
	b.WriteString(opt("addtools.createflash", "true", "boolean"))
	b.WriteString(opt("addtools.createlisting", "true", "boolean"))
	b.WriteString(opt("addtools.printsize", "true", "boolean"))
	b.WriteString(opt("optimization.level", mrsOptBase+"optimization.level."+optSuffix, "enumerated"))
	b.WriteString(opt("optimization.messagelength", "true", "boolean"))
	b.WriteString(opt("optimization.signedchar", "true", "boolean"))
	b.WriteString(opt("optimization.functionsections", "true", "boolean"))
	b.WriteString(opt("optimization.datasections", "true", "boolean"))
	b.WriteString(opt("optimization.nocommon", "true", "boolean"))
	b.WriteString("              <option id=\"" + mrsOptBase + "debugging.level.1204865254\" name=\"Debug level\" superClass=\"" + mrsOptBase + "debugging.level\" useByScannerDiscovery=\"true\"/>\n")
	b.WriteString("              <option id=\"" + mrsOptBase + "debugging.format.867779652\" name=\"Debug format\" superClass=\"" + mrsOptBase + "debugging.format\" useByScannerDiscovery=\"true\"/>\n")
	b.WriteString(opt("target.isa.base", mrsOptBase+"target.arch."+base, "enumerated"))
	b.WriteString(opt("target.abi.integer", mrsOptBase+"abi.integer."+intABI, "enumerated"))
	b.WriteString(boolOpt("target.isa.multiply", mul))
	b.WriteString(boolOpt("target.isa.compressed", compressed))
	b.WriteString(boolOpt("target.isa.atomic", atom))
	b.WriteString(boolOpt("target.isa.xw", isWCH))
	b.WriteString(boolOpt("target.saverestore", base != "rv32e"))
	b.WriteString(opt("toolchain.name", "GNU MCU RISC-V GCC", "string"))
	b.WriteString(opt("command.prefix", "riscv-none-embed-", "string"))
	b.WriteString(opt("command.c", "gcc", "string"))
	b.WriteString(opt("command.cpp", "g++", "string"))
	b.WriteString(opt("command.ar", "ar", "string"))
	b.WriteString(opt("command.objcopy", "objcopy", "string"))
	b.WriteString(opt("command.objdump", "objdump", "string"))
	b.WriteString(opt("command.size", "size", "string"))
	b.WriteString(opt("command.make", "make", "string"))
	b.WriteString(opt("command.rm", "rm", "string"))
	b.WriteString(opt("toolchain.id", "512258282", "string"))
	b.WriteString(boolOpt("warnings.unused", true))
	b.WriteString(boolOpt("warnings.uninitialized", true))
	b.WriteString("              <targetPlatform archList=\"all\" binaryParser=\"org.eclipse.cdt.core.ELF\" id=\"" + mrsTargetPlatID + "\" isAbstract=\"false\" osList=\"all\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.targetPlatform\"/>\n")
	b.WriteString("              <builder buildPath=\"${workspace_loc:/" + xmlEscape(name) + "}/obj\" id=\"" + mrsBuilderID + "\" keepEnvironmentInBuildfile=\"false\" managedBuildOn=\"true\" name=\"GNU Make 构建器\" parallelBuildOn=\"true\" parallelizationNumber=\"optimal\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.builder\"/>\n")

	// Assembler.
	b.WriteString("              <tool id=\"" + mrsAsmID + "\" name=\"GNU RISC-V Cross Assembler\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.assembler\">\n")
	b.WriteString(opt("assembler.usepreprocessor", "true", "boolean"))
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"false\" id=\"" + mrsAsmIncID + "\" name=\"Include paths (-I)\" superClass=\"" + mrsOptBase + "assembler.include.paths\" useByScannerDiscovery=\"true\" valueType=\"includePath\">\n")
	for _, inc := range includes {
		if v := mounRiverIncludeValue(inc); v != "" {
			b.WriteString("                  <listOptionValue builtIn=\"false\" value=\"" + xmlEscape(v) + "\"/>\n")
		}
	}
	b.WriteString("                </option>\n")
	b.WriteString("                <inputType id=\"" + mrsAsmInputID + "\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.assembler.input\"/>\n")
	b.WriteString("              </tool>\n")

	// C compiler.
	b.WriteString("              <tool id=\"" + mrsCCompID + "\" name=\"GNU RISC-V Cross C Compiler\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.c.compiler\">\n")
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"false\" id=\"" + mrsCIncID + "\" name=\"Include paths (-I)\" superClass=\"" + mrsOptBase + "c.compiler.include.paths\" useByScannerDiscovery=\"true\" valueType=\"includePath\">\n")
	for _, inc := range includes {
		if v := mounRiverIncludeValue(inc); v != "" {
			b.WriteString("                  <listOptionValue builtIn=\"false\" value=\"" + xmlEscape(v) + "\"/>\n")
		}
	}
	b.WriteString("                </option>\n")
	b.WriteString(opt("c.compiler.std", mrsOptBase+"c.compiler.std."+cStdSuffix, "enumerated"))
	if len(defines) == 0 {
		b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"true\" id=\"" + mrsCDefsID + "\" name=\"Defined symbols (-D)\" superClass=\"" + mrsOptBase + "c.compiler.defs\" useByScannerDiscovery=\"true\" valueType=\"definedSymbols\"/>\n")
	} else {
		b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"false\" id=\"" + mrsCDefsID + "\" name=\"Defined symbols (-D)\" superClass=\"" + mrsOptBase + "c.compiler.defs\" useByScannerDiscovery=\"true\" valueType=\"definedSymbols\">\n")
		for _, d := range defines {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			b.WriteString("                  <listOptionValue builtIn=\"false\" value=\"" + xmlEscape(d) + "\"/>\n")
		}
		b.WriteString("                </option>\n")
	}
	b.WriteString("                <inputType id=\"" + mrsCCompInputID + "\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.c.compiler.input\"/>\n")
	b.WriteString("              </tool>\n")

	// C++ compiler (kept minimal so MRS UI stays complete).
	b.WriteString("              <tool id=\"" + mrsCppCompID + "\" name=\"GNU RISC-V Cross C++ Compiler\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.cpp.compiler\"/>\n")

	// C linker.
	b.WriteString("              <tool id=\"" + mrsCLinkID + "\" name=\"GNU RISC-V Cross C Linker\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.c.linker\">\n")
	b.WriteString(opt("c.linker.gcsections", "true", "boolean"))
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"true\" id=\"" + mrsOptBase + "c.linker.paths.2057340378\" name=\"Library search path (-L)\" superClass=\"" + mrsOptBase + "c.linker.paths\" useByScannerDiscovery=\"false\" valueType=\"libPaths\"/>\n")
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"false\" id=\"" + mrsOptBase + "c.linker.scriptfile.1390103472\" name=\"Script files (-T)\" superClass=\"" + mrsOptBase + "c.linker.scriptfile\" useByScannerDiscovery=\"false\" valueType=\"stringList\">\n")
	b.WriteString("                  <listOptionValue builtIn=\"false\" value=\"" + xmlEscape(linkerVal) + "\"/>\n")
	b.WriteString("                </option>\n")
	b.WriteString(opt("c.linker.nostart", "true", "boolean"))
	b.WriteString(opt("c.linker.usenewlibnano", "true", "boolean"))
	b.WriteString(boolOpt("c.linker.useprintffloat", printfFloat))
	b.WriteString(opt("c.linker.usenewlibnosys", "true", "boolean"))
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"true\" id=\"" + mrsOptBase + "c.linker.otherobjs.16994550\" name=\"Other objects\" superClass=\"" + mrsOptBase + "c.linker.otherobjs\" useByScannerDiscovery=\"false\" valueType=\"userObjs\"/>\n")
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"true\" id=\"" + mrsOptBase + "c.linker.flags.1125808200\" name=\"Linker flags (-Xlinker [option])\" superClass=\"" + mrsOptBase + "c.linker.flags\" useByScannerDiscovery=\"false\" valueType=\"stringList\"/>\n")
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"false\" id=\"" + mrsOptBase + "c.linker.libs.1275229956\" name=\"Libraries (-l)\" superClass=\"" + mrsOptBase + "c.linker.libs\" useByScannerDiscovery=\"false\" valueType=\"libs\">\n")
	b.WriteString("                  <listOptionValue builtIn=\"false\" value=\"m\"/>\n")
	b.WriteString("                </option>\n")
	b.WriteString("                <inputType id=\"" + mrsCLinkInputID + "\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.c.linker.input\">\n")
	b.WriteString("                  <additionalInput kind=\"additionalinputdependency\" paths=\"$(USER_OBJS)\"/>\n")
	b.WriteString("                  <additionalInput kind=\"additionalinput\" paths=\"$(LIBS)\"/>\n")
	b.WriteString("                </inputType>\n")
	b.WriteString("              </tool>\n")

	// C++ linker.
	b.WriteString("              <tool id=\"" + mrsCppLinkID + "\" name=\"GNU RISC-V Cross C++ Linker\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.cpp.linker\">\n")
	b.WriteString(opt("cpp.linker.gcsections", "true", "boolean"))
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"true\" id=\"" + mrsOptBase + "cpp.linker.paths.1029177148\" name=\"Library search path (-L)\" superClass=\"" + mrsOptBase + "cpp.linker.paths\" useByScannerDiscovery=\"false\" valueType=\"libPaths\"/>\n")
	b.WriteString("                <option IS_BUILTIN_EMPTY=\"false\" IS_VALUE_EMPTY=\"false\" id=\"" + mrsOptBase + "cpp.linker.scriptfile.1751226764\" name=\"Script files (-T)\" superClass=\"" + mrsOptBase + "cpp.linker.scriptfile\" useByScannerDiscovery=\"false\" valueType=\"stringList\">\n")
	b.WriteString("                  <listOptionValue builtIn=\"false\" value=\"" + xmlEscape(linkerVal) + "\"/>\n")
	b.WriteString("                </option>\n")
	b.WriteString(opt("cpp.linker.nostart", "true", "boolean"))
	b.WriteString(opt("cpp.linker.usenewlibnano", "true", "boolean"))
	b.WriteString(boolOpt("cpp.linker.useprintffloat", printfFloat))
	b.WriteString("              </tool>\n")

	b.WriteString("              <tool id=\"" + mrsArchiverID + "\" name=\"GNU RISC-V Cross Archiver\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.archiver\"/>\n")
	b.WriteString("              <tool id=\"" + mrsFlashID + "\" name=\"GNU RISC-V Cross Create Flash Image\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.createflash\"/>\n")
	b.WriteString("              <tool id=\"" + mrsListingID + "\" name=\"GNU RISC-V Cross Create Listing\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.createlisting\">\n")
	b.WriteString(opt("createlisting.source", "false", "boolean"))
	b.WriteString(opt("createlisting.allheaders", "true", "boolean"))
	b.WriteString(opt("createlisting.demangle", "true", "boolean"))
	b.WriteString(opt("createlisting.linenumbers", "false", "boolean"))
	b.WriteString(opt("createlisting.wide", "false", "boolean"))
	b.WriteString(opt("createlisting.disassemble", "true", "boolean"))
	b.WriteString("              </tool>\n")
	b.WriteString("              <tool id=\"" + mrsPrintSizeID + "\" name=\"GNU RISC-V Cross Print Size\" superClass=\"ilg.gnumcueclipse.managedbuild.cross.riscv.tool.printsize\">\n")
	b.WriteString("                <option id=\"" + mrsOptBase + "printsize.format.1404031980\" name=\"Size format\" superClass=\"" + mrsOptBase + "printsize.format\" useByScannerDiscovery=\"false\"/>\n")
	b.WriteString("              </tool>\n")
	b.WriteString("            </toolChain>\n")
	b.WriteString("          </folderInfo>\n")
	b.WriteString("          <sourceEntries>\n")
	b.WriteString("            <entry excluding=\"" + xmlEscape(mounRiverSourceExcludes()) + "\" flags=\"VALUE_WORKSPACE_PATH|RESOLVED\" kind=\"sourcePath\" name=\"\"/>\n")
	b.WriteString("          </sourceEntries>\n")
	b.WriteString("        </configuration>\n")
	b.WriteString("      </storageModule>\n")
	b.WriteString("      <storageModule moduleId=\"org.eclipse.cdt.core.externalSettings\"/>\n")
	b.WriteString("      <storageModule moduleId=\"ilg.gnumcueclipse.managedbuild.packs\"/>\n")
	b.WriteString("    </cconfiguration>\n")
	b.WriteString("  </storageModule>\n")
	b.WriteString("  <storageModule moduleId=\"cdtBuildSystem\" version=\"4.0.0\">\n")
	b.WriteString("    <project id=\"999.ilg.gnumcueclipse.managedbuild.cross.riscv.target.elf.275846018\" name=\"Executable file\" projectType=\"ilg.gnumcueclipse.managedbuild.cross.riscv.target.elf\"/>\n")
	b.WriteString("  </storageModule>\n")
	b.WriteString("  <storageModule moduleId=\"scannerConfiguration\">\n")
	b.WriteString("    <autodiscovery enabled=\"true\" problemReportingEnabled=\"true\" selectedProfileId=\"\"/>\n")
	b.WriteString("    <scannerConfigBuildInfo instanceId=\"" + mrsConfigID + ";" + mrsConfigID + ".;" + mrsCCompID + ";" + mrsCCompInputID + "\">\n")
	b.WriteString("      <autodiscovery enabled=\"true\" problemReportingEnabled=\"true\" selectedProfileId=\"\"/>\n")
	b.WriteString("    </scannerConfigBuildInfo>\n")
	b.WriteString("  </storageModule>\n")
	b.WriteString("  <storageModule moduleId=\"org.eclipse.cdt.core.LanguageSettingsProviders\"/>\n")
	b.WriteString("  <storageModule moduleId=\"org.eclipse.cdt.make.core.buildtargets\"/>\n")
	b.WriteString("</cproject>\n")
	return b.String()
}

func mounRiverChipInfo(p *Project, l platformLayout) (mcuName, mcuType, series string) {
	mcuName = strings.TrimSpace(p.Chip)
	if mcuName == "" {
		mcuName = strings.TrimSpace(l.Device)
	}
	if mcuName == "" {
		mcuName = "CH32V307"
	}
	up := strings.ToUpper(mcuName)
	if strings.HasPrefix(up, "CH32V") {
		digits := ""
		for _, r := range up[5:] {
			if r >= '0' && r <= '9' {
				digits += string(r)
			} else {
				break
			}
		}
		if len(digits) >= 3 {
			series = "CH32V" + digits[:3]
			mcuType = "CH32V" + digits[:2] + "x"
			return mcuName, mcuType, series
		}
	}
	return mcuName, mcuName, mcuName
}

func mounRiverTemplateFile(p *Project, l platformLayout) string {
	mcuName, mcuType, series := mounRiverChipInfo(p, l)
	vendor := "WCH"
	if !strings.Contains(strings.ToUpper(mcuName), "CH32V") && !strings.Contains(strings.ToUpper(p.Chip), "WCH") {
		if v := strings.TrimSpace(l.Vendor); v != "" {
			vendor = v
		}
	}
	flashKB := l.FlashKB
	if flashKB <= 0 {
		flashKB = 64
	}
	ramKB := l.RAMKB
	if ramKB <= 0 {
		ramKB = 20
	}
	var b strings.Builder
	b.WriteString("Mcu Type=" + mcuType + "\r\n")
	b.WriteString("Target Path=obj/" + l.ProjectName + ".hex\r\n")
	b.WriteString("Address=0x08000000\r\n")
	b.WriteString("Erase All=true\r\n")
	b.WriteString("Program=true\r\n")
	b.WriteString("Verify=true\r\n")
	b.WriteString("Reset=true\r\n\r\n")
	b.WriteString("Vendor=" + vendor + "\r\n")
	b.WriteString("Link=WCH-Link\r\n")
	b.WriteString("Toolchain=RISC-V\r\n")
	b.WriteString("Series=" + series + "\r\n")
	b.WriteString("RTOS=NoneOS\r\n")
	b.WriteString("MCU=" + mcuName + "\r\n")
	b.WriteString("PeripheralVersion=1.4\r\n")
	b.WriteString("TempratureScope=" + mcuName + "{-40℃~85℃}\r\n")
	b.WriteString(fmt.Sprintf("Description=TileMCU generated MounRiver Studio project. Flash: %dKB, SRAM: %dKB.\r\n", flashKB, ramKB))
	return b.String()
}

func mounRiverLaunchFile(p *Project, l platformLayout) string {
	name := l.ProjectName
	if name == "" {
		name = "tilemcu_project"
	}
	mcuName, _, series := mounRiverChipInfo(p, l)
	svdPath := ""
	if strings.HasPrefix(strings.ToUpper(mcuName), "CH32V") {
		svdPath = fmt.Sprintf("${eclipse_home}template/wizard/WCH/RISC-V/%s/NoneOS/%sxx.svd", series, series)
	}
	programName := "obj\\" + name + ".elf"
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" ?>\r\n")
	b.WriteString("<launchConfiguration type=\"com.mounriver.debug.gdbjtag.openocd.launchConfigurationType\">\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.doContinue\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.doDebugInRam\" value=\"false\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.doFirstReset\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.doGdbServerAllocateConsole\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.doGdbServerAllocateTelnetConsole\" value=\"false\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.doSecondReset\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.doStartGdbCLient\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.doStartGdbServer\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"com.mounriver.debug.gdbjtag.openocd.enableSemihosting\" value=\"false\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.firstResetType\" value=\"init\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbClientOtherCommands\" value=\"set mem inaccessible-by-default off&#xD;&#xA;set architecture riscv:rv32&#xD;&#xA;set remotetimeout unlimited\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbClientOtherOptions\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbServerConnectionAddress\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbServerExecutable\" value=\"${eclipse_home}toolchain/OpenOCD/bin/${openocd_executable}\" />\r\n")
	b.WriteString("  <intAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbServerGdbPortNumber\" value=\"3333\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbServerLog\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbServerOther\" value=\"-f &quot;${eclipse_home}toolchain/OpenOCD/bin/wch-riscv.cfg&quot;\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbServerTclPortNumber\" value=\"6666\" />\r\n")
	b.WriteString("  <intAttribute key=\"com.mounriver.debug.gdbjtag.openocd.gdbServerTelnetPortNumber\" value=\"4444\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.otherInitCommands\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.otherRunCommands\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.openocd.secondResetType\" value=\"halt\" />\r\n")
	b.WriteString("  <stringAttribute key=\"com.mounriver.debug.gdbjtag.svdPath\" value=\"" + xmlEscape(svdPath) + "\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.imageFileName\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.imageOffset\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.ipAddress\" value=\"localhost\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.jtagDevice\" value=\"GNU MCU OpenOCD\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.loadImage\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.loadSymbols\" value=\"true\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.pcRegister\" value=\"\" />\r\n")
	b.WriteString("  <intAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.portNumber\" value=\"3333\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.setPcRegister\" value=\"false\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.setResume\" value=\"false\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.setStopAt\" value=\"true\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.stopAt\" value=\"handle_reset\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.symbolsFileName\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.symbolsOffset\" value=\"\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.useFileForImage\" value=\"false\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.useFileForSymbols\" value=\"false\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.useProjBinaryForImage\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.useProjBinaryForSymbols\" value=\"true\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.debug.gdbjtag.core.useRemoteTarget\" value=\"true\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.dsf.gdb.DEBUG_NAME\" value=\"${eclipse_home}toolchain/RISC-V Embedded GCC/bin/riscv-none-embed-gdb.exe\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.dsf.gdb.UPDATE_THREADLIST_ON_SUSPEND\" value=\"false\" />\r\n")
	b.WriteString("  <intAttribute key=\"org.eclipse.cdt.launch.ATTR_BUILD_BEFORE_LAUNCH_ATTR\" value=\"2\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.launch.COREFILE_PATH\" value=\"\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.launch.PROGRAM_NAME\" value=\"" + xmlEscape(programName) + "\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.launch.PROJECT_ATTR\" value=\"" + xmlEscape(name) + "\" />\r\n")
	b.WriteString("  <booleanAttribute key=\"org.eclipse.cdt.launch.PROJECT_BUILD_CONFIG_AUTO_ATTR\" value=\"true\" />\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.cdt.launch.PROJECT_BUILD_CONFIG_ID_ATTR\" value=\"\" />\r\n")
	b.WriteString("  <listAttribute key=\"org.eclipse.debug.core.MAPPED_RESOURCE_PATHS\">\r\n")
	b.WriteString("    <listEntry value=\"/" + xmlEscape(name) + "\" />\r\n")
	b.WriteString("  </listAttribute>\r\n")
	b.WriteString("  <listAttribute key=\"org.eclipse.debug.core.MAPPED_RESOURCE_TYPES\">\r\n")
	b.WriteString("    <listEntry value=\"4\" />\r\n")
	b.WriteString("  </listAttribute>\r\n")
	b.WriteString("  <stringAttribute key=\"org.eclipse.dsf.launch.MEMORY_BLOCKS\" value=\"&lt;?xml version=&quot;1.0&quot; encoding=&quot;UTF-8&quot; standalone=&quot;no&quot;?&gt;&#xD;&#xA;&lt;memoryBlockExpressionList context=&quot;Context string&quot;/&gt;&#xD;&#xA;\" />\r\n")
	b.WriteString("  <stringAttribute key=\"process_factory_id\" value=\"org.eclipse.cdt.dsf.gdb.GdbProcessFactory\" />\r\n")
	b.WriteString("</launchConfiguration>\r\n")
	return b.String()
}

func mounRiverProjectFiles(p *Project, l platformLayout, linkerPath, march, abi string, includes, defines []string, usePrintfFloat ...bool) []GeneratedFile {
	name := l.ProjectName
	if name == "" {
		name = "tilemcu_project"
	}
	return []GeneratedFile{
		{Path: ".project", Content: mounRiverProjectFile(l)},
		{Path: ".cproject", Content: mounRiverCProjectFile(p, l, linkerPath, march, abi, includes, defines, usePrintfFloat...)},
		{Path: ".template", Content: mounRiverTemplateFile(p, l)},
		{Path: ".launch", Content: mounRiverLaunchFile(p, l)},
		{Path: name + ".wvproj", Content: ""},
	}
}
