//go:build !js

package app

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Extra preview/lightweight IDE export targets added on top of the original
// Keil / CMake / Makefile / IAR / STM32CubeIDE / MounRiver / source targets.
// They reuse the generated sources, startup/linker and unified project model
// rather than converting or re-importing user source code.

func jsonPretty(v interface{}) string {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "{}\n"
	}
	return string(raw) + "\n"
}

func uniqueSortedStrings(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(strings.ReplaceAll(s, "\\", "/"))
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func collectProjectSources(files []GeneratedFile, target string) []string {
	out := []string{}
	for _, f := range files {
		fp := strings.ReplaceAll(f.Path, "\\", "/")
		low := strings.ToLower(fp)
		if !strings.HasSuffix(low, ".c") {
			continue
		}
		if strings.HasPrefix(fp, "MDK-ARM/") || strings.HasPrefix(fp, "EWARM/") || strings.HasPrefix(fp, "cmake/") ||
			strings.HasPrefix(fp, ".vscode/") || strings.HasPrefix(fp, ".settings/") || strings.HasPrefix(fp, "Setup/") {
			continue
		}
		base := strings.ToLower(path.Base(fp))
		if strings.HasSuffix(base, "_template.c") {
			continue
		}
		if target == "platformio" || target == "ses" {
			if base == "syscalls_gcc.c" || base == "tilemcu_cmsis_gcc.c" || base == "tilemcu_armcc_libio.c" {
				continue
			}
		}
		out = append(out, fp)
	}
	sort.Strings(out)
	return out
}

func collectProjectHeaderDirs(files []GeneratedFile, p *Project) []string {
	dirs := []string{"Core/Inc", "drivers", "extra"}
	for _, f := range files {
		fp := strings.ReplaceAll(f.Path, "\\", "/")
		low := strings.ToLower(fp)
		if !strings.HasSuffix(low, ".h") {
			continue
		}
		if strings.HasPrefix(fp, "MDK-ARM/") || strings.HasPrefix(fp, "EWARM/") || strings.HasPrefix(fp, "cmake/") ||
			strings.HasPrefix(fp, ".vscode/") || strings.HasPrefix(fp, ".settings/") || strings.HasPrefix(fp, "Setup/") {
			continue
		}
		dir := path.Dir(fp)
		if dir == "." || dir == "" {
			continue
		}
		if strings.HasPrefix(dir, "Core/Inc") || strings.HasPrefix(dir, "drivers") || strings.HasPrefix(dir, "Drivers") ||
			strings.HasPrefix(dir, "SDK") || strings.HasPrefix(dir, "extra") || strings.HasPrefix(dir, "CMSIS") {
			dirs = append(dirs, dir)
		}
	}
	if p != nil {
		for _, inc := range p.Settings.IncludePaths {
			clean := strings.TrimSpace(strings.ReplaceAll(inc, "\\", "/"))
			clean = strings.TrimPrefix(clean, "./")
			if clean != "" {
				dirs = append(dirs, clean)
			}
		}
	}
	return uniqueSortedStrings(dirs)
}

func collectProjectDefines(p *Project, gen *GeneratedProject, files []GeneratedFile) []string {
	defs := []string{}
	if p != nil {
		defs = append(defs, p.Settings.Defines...)
	}
	if gen != nil {
		defs = append(defs, gen.DeviceMacro, gen.FamilyDefine)
	}
	hasSTM32HAL := false
	for _, f := range files {
		fp := strings.ToLower(strings.ReplaceAll(f.Path, "\\", "/"))
		if fp == "core/src/bsp_stm32.c" || strings.Contains(fp, "_hal_") {
			hasSTM32HAL = true
			break
		}
	}
	if hasSTM32HAL {
		defs = append(defs, "USE_HAL_DRIVER")
	}
	if projectIsAVRProject(p) {
		defs = append(defs, "F_CPU=8000000UL")
	}
	out := []string{}
	seen := map[string]bool{}
	for _, d := range defs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		key := strings.ToUpper(d)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	return out
}

func replaceOrAppendGeneratedFile(files []GeneratedFile, gf GeneratedFile) []GeneratedFile {
	for i := range files {
		if files[i].Path == gf.Path {
			files[i].Content = gf.Content
			return files
		}
	}
	return append(files, gf)
}

// applyExtraIDEProject post-processes the generated real-SDK project for the
// new IDE targets. It is called once from generateProjectForTarget so every
// SDK/architecture branch gets the same extra-IDE output.

func applyExtraIDEProject(p *Project, gen *GeneratedProject) {
	if p == nil || gen == nil {
		return
	}
	target := effectiveExportTargetKey(p)
	if !isExtraIDETarget(target) {
		return
	}
	if target == "arduino" {
		if exportTargetUnavailableReason(p, target) != "" {
			return
		}
		layout := platformLayoutFor(p, gen.Files)
		files, readme := arduinoProjectFiles(p, gen, layout)
		if len(files) == 0 {
			return
		}
		if readme != "" {
			files = append(files, GeneratedFile{Path: "README.md", Content: readme})
		}
		gen.Files = files
		return
	}
	gen.Files = filterRealTargetFiles(gen.Files, target)
	layout := platformLayoutFor(p, gen.Files)

	if target == "vscode" && projectIs8051Chip(p) {
		uvPath := "MDK-ARM/" + layout.ProjectName + ".uvproj"
		found := false
		for _, f := range gen.Files {
			if f.Path == uvPath {
				found = true
				break
			}
		}
		if !found {
			var c51Sources, c51Headers []string
			for _, f := range gen.Files {
				if strings.HasPrefix(f.Path, "Core/Src/") && strings.HasSuffix(strings.ToLower(f.Path), ".c") &&
					f.Path != "Core/Src/main.c" && f.Path != "Core/Src/blocks.c" && f.Path != "Core/Src/bsp_8051.c" {
					c51Sources = append(c51Sources, f.Path)
				}
				if strings.HasPrefix(f.Path, "Core/Inc/") && strings.HasSuffix(strings.ToLower(f.Path), ".h") {
					c51Headers = append(c51Headers, f.Path)
				}
			}
			sort.Strings(c51Sources)
			sort.Strings(c51Headers)
			gen.Files = append(gen.Files, GeneratedFile{Path: uvPath, Content: c51UVProj(p, layout.ProjectName, c51Sources, c51Headers)})
		}
	}

	var extra []GeneratedFile
	var readme string
	switch target {
	case "vscode":
		extra, readme = vscodeProjectFiles(p, gen, layout)
	case "eclipse-cdt":
		extra, readme = eclipseCDTProjectFiles(p, gen, layout)
	case "platformio":
		extra, readme = platformIOProjectFiles(p, gen, layout)
	case "ses":
		extra, readme = sesProjectFiles(p, gen, layout)
	case "microchipstudio":
		extra, readme = microchipStudioProjectFiles(p, gen, layout)
	}
	for _, f := range extra {
		gen.Files = append(gen.Files, f)
	}
	if readme != "" {
		gen.Files = replaceOrAppendGeneratedFile(gen.Files, GeneratedFile{Path: "README.md", Content: readme})
	}
}

func extraIDECommonHeader(p *Project) string {
	chip := ChipByName(p.Chip)
	name, core := p.Chip, ""
	if chip != nil {
		name = chip.Name
		core = chip.Core
	}
	s := "# " + p.Name + "\n\n- 目标芯片：" + name
	if core != "" {
		s += "（内核 " + core + "）"
	}
	return s + "\n- 由 TileMCU 统一工程模型生成；修改工程请回到 TileMCU 重新导出，而不是手改导出目录中的生成文件。\n\n"
}

// ---------------- VS Code / C/C++ (Cortex-Debug) ----------------

func vscodeProjectFiles(p *Project, gen *GeneratedProject, layout platformLayout) ([]GeneratedFile, string) {
	incDirs := collectProjectHeaderDirs(gen.Files, p)
	defs := collectProjectDefines(p, gen, gen.Files)
	isC51 := projectIs8051Chip(p)
	core := layout.Core
	compilerPath := ""
	switch {
	case isC51:
		compilerPath = ""
	case chipIsCortexM(core):
		compilerPath = "arm-none-eabi-gcc"
	case projectIsAVRProject(p):
		compilerPath = "avr-gcc"
	case projectIsRISCVChip(p):
		compilerPath = "riscv-none-embed-gcc"
	case strings.Contains(strings.ToLower(core+p.Chip), "xtensa") || strings.Contains(strings.ToUpper(p.Chip), "ESP32"):
		compilerPath = "xtensa-esp32-elf-gcc"
	case strings.Contains(strings.ToLower(core+p.Chip), "msp430"):
		compilerPath = "msp430-elf-gcc"
	}
	includesVSCode := []string{}
	if isC51 {
		includesVSCode = append(includesVSCode, "C:/Keil_v5/C51/INC")
	}
	for _, d := range incDirs {
		if strings.HasPrefix(d, "/") || (len(d) > 1 && d[1] == ':') {
			includesVSCode = append(includesVSCode, d)
		} else {
			includesVSCode = append(includesVSCode, "${workspaceFolder}/"+d)
		}
	}
	includesVSCode = append(includesVSCode, "${workspaceFolder}/**")
	includesVSCode = uniqueSortedStrings(includesVSCode)
	cStandard := strings.TrimSpace(p.Settings.CStandard)
	if cStandard == "" {
		cStandard = "c11"
	}
	cppProps := map[string]interface{}{
		"configurations": []interface{}{
			map[string]interface{}{
				"name":             "TileMCU",
				"includePath":      includesVSCode,
				"defines":          defs,
				"compilerPath":     compilerPath,
				"cStandard":        cStandard,
				"intelliSenseMode": "${default}",
				"browse": map[string]interface{}{
					"path":                          includesVSCode,
					"limitSymbolsToIncludedHeaders": true,
				},
			},
		},
		"version": 4,
	}
	buildLabel := "TileMCU: 编译"
	tasks := []interface{}{}
	if isC51 {
		buildLabel = "TileMCU: 编译 (Keil C51)"
		uv := "MDK-ARM/" + layout.ProjectName + ".uvproj"
		tasks = append(tasks,
			map[string]interface{}{
				"label":          buildLabel,
				"type":           "shell",
				"command":        "UV4.exe",
				"args":           []string{"-b", uv, "-o", "build_log.txt"},
				"options":        map[string]interface{}{"cwd": "${workspaceFolder}"},
				"group":          map[string]interface{}{"kind": "build", "isDefault": true},
				"problemMatcher": []string{},
				"presentation":   map[string]interface{}{"reveal": "always", "panel": "shared"},
			},
			map[string]interface{}{
				"label":          "TileMCU: 烧录 (Keil C51)",
				"type":           "shell",
				"command":        "UV4.exe",
				"args":           []string{"-f", uv, "-o", "flash_log.txt"},
				"options":        map[string]interface{}{"cwd": "${workspaceFolder}"},
				"problemMatcher": []string{},
				"presentation":   map[string]interface{}{"reveal": "always", "panel": "shared"},
			},
		)
	} else {
		hasMakefile := false
		makeContent := ""
		for _, f := range gen.Files {
			if f.Path == "Makefile" {
				hasMakefile = true
				makeContent = f.Content
				break
			}
		}
		if hasMakefile {
			tasks = append(tasks, map[string]interface{}{
				"label":          buildLabel,
				"type":           "shell",
				"command":        "make",
				"args":           []string{"all"},
				"options":        map[string]interface{}{"cwd": "${workspaceFolder}"},
				"group":          map[string]interface{}{"kind": "build", "isDefault": true},
				"problemMatcher": []string{"$gcc"},
				"presentation":   map[string]interface{}{"reveal": "always", "panel": "shared"},
			})
			tasks = append(tasks, map[string]interface{}{
				"label":          "TileMCU: 清理",
				"type":           "shell",
				"command":        "make",
				"args":           []string{"clean"},
				"options":        map[string]interface{}{"cwd": "${workspaceFolder}"},
				"problemMatcher": []string{},
			})
			if strings.Contains(makeContent, "sim:") {
				tasks = append(tasks, map[string]interface{}{
					"label":          "TileMCU: 主机仿真",
					"type":           "shell",
					"command":        "make",
					"args":           []string{"sim"},
					"options":        map[string]interface{}{"cwd": "${workspaceFolder}"},
					"problemMatcher": []string{"$gcc"},
				})
			}
			if strings.Contains(makeContent, "\nflash:") || strings.HasPrefix(makeContent, "flash:") {
				tasks = append(tasks, map[string]interface{}{
					"label":          "TileMCU: 烧录",
					"type":           "shell",
					"command":        "make",
					"args":           []string{"flash"},
					"options":        map[string]interface{}{"cwd": "${workspaceFolder}"},
					"problemMatcher": []string{},
				})
			}
		}
	}
	tasksJSON := map[string]interface{}{
		"version": "2.0.0",
		"tasks":   tasks,
	}

	launches := []interface{}{}
	if !isC51 && chipIsCortexM(core) {
		elfPath := "${workspaceFolder}/" + layout.ProjectName + ".elf"
		for _, f := range gen.Files {
			if f.Path == "Makefile" && strings.Contains(f.Content, "$(BUILD_DIR)/$(PROJECT).elf") {
				elfPath = "${workspaceFolder}/build/" + layout.ProjectName + ".elf"
				break
			}
		}
		cfg := map[string]interface{}{
			"name":            "Cortex-Debug (OpenOCD / ST-Link)",
			"type":            "cortex-debug",
			"request":         "launch",
			"cwd":             "${workspaceFolder}",
			"executable":      elfPath,
			"runToEntryPoint": "main",
			"preLaunchTask":   buildLabel,
		}
		upChip := strings.ToUpper(p.Chip)
		if strings.HasPrefix(upChip, "STM32") {
			cfg["servertype"] = "openocd"
			cfg["configFiles"] = []string{"interface/stlink.cfg", vscodeOpenOCDTarget(p.Chip)}
		} else {
			cfg["servertype"] = "jlink"
			cfg["device"] = layout.Device
			cfg["interface"] = "swd"
		}
		launches = append(launches, cfg)
	}
	launchJSON := map[string]interface{}{
		"version":        "0.2.0",
		"configurations": launches,
	}
	settingsJSON := map[string]interface{}{
		"files.associations":               map[string]string{"*.h": "c", "*.s": "asm"},
		"C_Cpp.default.cStandard":          cStandard,
		"C_Cpp.intelliSenseEngineFallback": "enabled",
	}
	recommendations := []string{"ms-vscode.cpptools"}
	if !isC51 {
		recommendations = append(recommendations, "ms-vscode.makefile-tools")
	}
	if !isC51 && chipIsCortexM(core) {
		recommendations = append(recommendations, "marus25.cortex-debug")
	}
	extensionsJSON := map[string]interface{}{
		"recommendations": recommendations,
	}

	files := []GeneratedFile{
		{Path: ".vscode/c_cpp_properties.json", Content: jsonPretty(cppProps)},
		{Path: ".vscode/tasks.json", Content: jsonPretty(tasksJSON)},
		{Path: ".vscode/launch.json", Content: jsonPretty(launchJSON)},
		{Path: ".vscode/settings.json", Content: jsonPretty(settingsJSON)},
		{Path: ".vscode/extensions.json", Content: jsonPretty(extensionsJSON)},
	}

	var b strings.Builder
	b.WriteString(extraIDECommonHeader(p))
	b.WriteString("## VS Code 工程\n\n")
	if isC51 {
		b.WriteString("- 已生成 `.vscode/`（C/C++ IntelliSense、Keil C51 编译/烧录任务）与 `MDK-ARM/" + layout.ProjectName + ".uvproj`（Keil C51 工程）。\n")
		b.WriteString("- 需要本机已安装 Keil C51（uVision）并把 `UV4.exe` 加入 PATH；若未加入，把 `.vscode/tasks.json` 里的 `UV4.exe` 改成实际路径（常见 `C:/Keil_v5/UV4/UV4.exe`）。\n")
		b.WriteString("- 用 VS Code 打开本目录，按 `Ctrl+Shift+B` 执行「" + buildLabel + "」，或运行「TileMCU: 烧录 (Keil C51)」下载。\n")
	} else {
		b.WriteString("- 已生成 `.vscode/c_cpp_properties.json`（头文件路径/宏，自动带厂商 SDK 目录）、`.vscode/tasks.json`（make all / clean" + map[bool]string{true: " / sim / flash", false: ""}[strings.Contains(makefileOrEmpty(gen.Files), "sim:")] + "）、`.vscode/launch.json` 与推荐扩展。\n")
		b.WriteString("- 用 VS Code 打开本目录，按 `Ctrl+Shift+B` 执行「" + buildLabel + "」，终端执行 `make flash` 或任务「TileMCU: 烧录」。\n")
		if chipIsCortexM(core) {
			b.WriteString("- 调试：安装 Cortex-Debug 扩展并连接 ST-Link / J-Link；`launch.json` 已给出 OpenOCD / J-Link 启动配置，按 F5 即可调试 `" + layout.ProjectName + ".elf`。\n")
		}
	}
	b.WriteString("- 未安装 GNU make 时请先安装（Windows 可用 MSYS2 / STM32CubeIDE 自带 make，或在 PATH 中配置 `make`）。\n")
	return files, b.String()
}

func makefileOrEmpty(files []GeneratedFile) string {
	for _, f := range files {
		if f.Path == "Makefile" {
			return f.Content
		}
	}
	return ""
}

func vscodeOpenOCDTarget(chip string) string {
	up := strings.ToLower(chip)
	switch {
	case strings.Contains(up, "stm32f0"):
		return "target/stm32f0x.cfg"
	case strings.Contains(up, "stm32f1"):
		return "target/stm32f1x.cfg"
	case strings.Contains(up, "stm32f2"):
		return "target/stm32f2x.cfg"
	case strings.Contains(up, "stm32f3"):
		return "target/stm32f3x.cfg"
	case strings.Contains(up, "stm32f4"):
		return "target/stm32f4x.cfg"
	case strings.Contains(up, "stm32f7"):
		return "target/stm32f7x.cfg"
	case strings.Contains(up, "stm32g0"):
		return "target/stm32g0x.cfg"
	case strings.Contains(up, "stm32g4"):
		return "target/stm32g4x.cfg"
	case strings.Contains(up, "stm32h7"):
		return "target/stm32h7x.cfg"
	case strings.Contains(up, "stm32l0"):
		return "target/stm32l0.cfg"
	case strings.Contains(up, "stm32l1"):
		return "target/stm32l1.cfg"
	case strings.Contains(up, "stm32l4"):
		return "target/stm32l4x.cfg"
	case strings.Contains(up, "stm32wb"):
		return "target/stm32wbx.cfg"
	}
	return "target/stm32f1x.cfg"
}

// ---------------- Eclipse CDT / MCUXpresso / e2 studio / RT-Thread Studio / CCS ----------------

func eclipseID(seed string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	return fmt.Sprintf("%d", h.Sum32())
}

func eclipseCDTProjectFiles(p *Project, gen *GeneratedProject, layout platformLayout) ([]GeneratedFile, string) {
	name := layout.ProjectName
	xmlName := c51XMLEscape(name)
	cfgID := "tilemcu.eclipse.config." + eclipseID(name+"cfg")
	folderID := "tilemcu.eclipse.folder." + eclipseID(name+"folder")
	toolID := "tilemcu.eclipse.toolchain." + eclipseID(name+"tool")
	platID := "tilemcu.eclipse.platform." + eclipseID(name+"plat")
	projectXML := `<?xml version="1.0" encoding="UTF-8"?>
<projectDescription>
  <name>` + xmlName + `</name>
  <comment>TileMCU generated Eclipse CDT Makefile project</comment>
  <projects></projects>
  <buildSpec>
    <buildCommand>
      <name>org.eclipse.cdt.make.core.makeBuilder</name>
      <arguments>
        <dictionary>
          <key>org.eclipse.cdt.make.core.enableFullBuild</key>
          <value>true</value>
          <key>org.eclipse.cdt.make.core.enableCleanBuild</key>
          <value>true</value>
          <key>org.eclipse.cdt.make.core.enableAutoBuild</key>
          <value>false</value>
          <key>org.eclipse.cdt.make.core.buildCommand</key>
          <value>make</value>
          <key>org.eclipse.cdt.make.core.cleanCommand</key>
          <value>make clean</value>
        </dictionary>
      </arguments>
    </buildCommand>
    <buildCommand>
      <name>org.eclipse.cdt.make.core.ScannerConfigBuilder</name>
      <arguments><dictionary/></arguments>
    </buildCommand>
  </buildSpec>
  <natures>
    <nature>org.eclipse.cdt.core.cnature</nature>
    <nature>org.eclipse.cdt.core.ccnature</nature>
    <nature>org.eclipse.cdt.make.core.makeNature</nature>
    <nature>org.eclipse.cdt.make.core.ScannerConfigNature</nature>
  </natures>
</projectDescription>
`
	cprojectXML := `<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<!-- TileMCU generated Eclipse CDT Makefile project -->
<cproject storage_type_id="org.eclipse.cdt.core.XmlProjectDescriptionStorage">
  <storageModule moduleId="org.eclipse.cdt.core.settings">
    <cconfiguration id="` + cfgID + `">
      <storageModule buildConfiguration="Default" configurationName="Default" internalBuilderVersion="0.0.1" cleanCommand="make clean" sourceEntries="[]"/>
      <storageModule moduleId="cdtBuildSystem" version="4.0.0">
        <configuration artifactName="` + xmlName + `" buildProperties="" description="TileMCU generated Eclipse CDT Makefile project" id="` + cfgID + `" name="Default" parent="org.eclipse.cdt.build.core.prefbase.cfg">
          <folderInfo id="` + folderID + `" name="/" resourcePath="">
            <toolChain id="` + toolID + `" name="No ToolChain" resourceTypeBasedDiscovery="false" superClass="org.eclipse.cdt.build.core.prefbase.toolchain">
              <targetPlatform id="` + platID + `" name="No Target" superClass="org.eclipse.cdt.build.core.prefbase.targetplatform"/>
            </toolChain>
          </folderInfo>
        </configuration>
      </storageModule>
      <storageModule moduleId="org.eclipse.cdt.make.core.buildtargets"/>
    </cconfiguration>
  </storageModule>
  <storageModule moduleId="org.eclipse.cdt.core.LanguageSettingsProviders"/>
</cproject>
`
	prefs := "# TileMCU generated Eclipse CDT Makefile project\neclipse.preferences.version=1\nindexer/indexerId=org.eclipse.cdt.core.fastIndexer\n"
	resPrefs := "eclipse.preferences.version=1\nencoding/<project>=UTF-8\n"
	files := []GeneratedFile{
		{Path: ".project", Content: projectXML},
		{Path: ".cproject", Content: cprojectXML},
		{Path: ".settings/org.eclipse.cdt.core.prefs", Content: prefs},
		{Path: ".settings/org.eclipse.core.resources.prefs", Content: resPrefs},
	}
	var b strings.Builder
	b.WriteString(extraIDECommonHeader(p))
	b.WriteString("## Eclipse CDT 系 IDE 工程\n\n")
	b.WriteString("- 已生成 `.project` + `.cproject`（Eclipse CDT Existing Code / Makefile 工程）+ `Makefile` + GNU 启动/链接文件。\n")
	b.WriteString("- 可直接导入：Eclipse CDT、NXP MCUXpresso IDE、Renesas e² studio、RT-Thread Studio、TI Code Composer Studio (CCS)。\n")
	b.WriteString("- 在 IDE 中执行 File → Import → Existing Projects into Workspace 并选择本目录；编译命令为 `make`（确保 `make` 在 PATH，或在项目属性 C/C++ Build 中指定 IDE 自带 make）。\n")
	b.WriteString("- 若需要编辑/调试配置：MCUXpresso / e² studio / CCS 中可继续添加各自的调试配置；本工程已包含厂商 SDK 与 GNU 链接脚本。\n")
	b.WriteString("- 也可以把本目录当作通用 Makefile 工程，在命令行执行 `make` / `make clean`。\n")
	return files, b.String()
}

// ---------------- PlatformIO (VSCode + pio CLI) ----------------

func platformIOMcuName(chip string) string {
	s := strings.ToLower(strings.TrimSpace(chip))
	s = strings.ReplaceAll(s, "-", "")
	if strings.HasPrefix(s, "stm32") && len(s) > 11 {
		s = s[:11]
	}
	return s
}

func platformIOProjectFiles(p *Project, gen *GeneratedProject, layout platformLayout) ([]GeneratedFile, string) {
	platform, board, framework, _ := platformIOProfile(p)
	envName := sanitizeFileBase(p.Name)
	if envName == "" {
		envName = "tilemcu"
	}
	envName = strings.ToLower(strings.ReplaceAll(envName, "-", "_"))
	defs := collectProjectDefines(p, gen, gen.Files)
	incDirs := collectProjectHeaderDirs(gen.Files, p)
	incDirs = append([]string{"Core/Inc", "drivers", "extra"}, incDirs...)
	incDirs = uniqueSortedStrings(incDirs)
	flashKB := layout.FlashKB
	if flashKB <= 0 {
		flashKB = 64
	}
	ramKB := layout.RAMKB
	if ramKB <= 0 {
		ramKB = 20
	}
	isSTM32Like := platform == "ststm32"
	isAVR := platform == "atmelavr"

	var b strings.Builder
	b.WriteString("; TileMCU generated PlatformIO project\n")
	b.WriteString("; 用法：VSCode 安装 PlatformIO IDE 扩展，或安装 pio CLI 后在本目录执行 `pio run` / `pio run -t upload`\n")
	b.WriteString("[platformio]\n")
	b.WriteString("src_dir = .\n")
	b.WriteString("default_envs = " + envName + "\n\n")
	b.WriteString("[env:" + envName + "]\n")
	b.WriteString("platform = " + platform + "\n")
	b.WriteString("board = " + board + "\n")
	if framework != "" {
		b.WriteString("framework = " + framework + "\n")
	}
	mcu := platformIOMcuName(p.Chip)
	if mcu != "" {
		b.WriteString("board_build.mcu = " + mcu + "\n")
	}
	if isAVR {
		b.WriteString("board_build.f_cpu = 16000000L\n")
	} else if isSTM32Like {
		fcpu := "72000000L"
		up := strings.ToUpper(p.Chip)
		if strings.Contains(up, "STM32F4") || strings.Contains(up, "STM32F7") {
			fcpu = "168000000L"
		} else if strings.Contains(up, "STM32F0") || strings.Contains(up, "STM32G0") {
			fcpu = "48000000L"
		}
		b.WriteString("board_build.f_cpu = " + fcpu + "\n")
	}
	b.WriteString(fmt.Sprintf("board_upload.maximum_size = %d\n", flashKB*1024))
	b.WriteString(fmt.Sprintf("board_upload.maximum_ram_size = %d\n", ramKB*1024))
	if isSTM32Like {
		b.WriteString("upload_protocol = stlink\n")
		b.WriteString("debug_tool = stlink\n")
	}
	if isAVR {
		b.WriteString("upload_protocol = usbasp\n")
	} else if platform == "timsp430" {
		b.WriteString("upload_protocol = ti_launchpad\n")
	}
	b.WriteString("monitor_speed = 115200\n")
	b.WriteString("build_flags =\n")
	b.WriteString("    -std=gnu11\n")
	b.WriteString("    -Wall -Wextra -Wno-unused-parameter\n")
	for _, d := range defs {
		b.WriteString("    -D" + d + "\n")
	}
	for _, inc := range incDirs {
		if inc == "." || inc == "" || strings.HasPrefix(inc, "..") {
			continue
		}
		if isSTM32Like && (strings.HasPrefix(inc, "Drivers") || strings.HasPrefix(inc, "CMSIS")) {
			// PlatformIO stm32cube supplies its own HAL/CMSIS include paths;
			// keep only project headers so versions cannot mix.
			continue
		}
		b.WriteString("    -I" + inc + "\n")
	}
	b.WriteString("build_src_filter =\n")
	b.WriteString("    +<Core/Src/>\n")
	b.WriteString("    +<extra/>\n")
	b.WriteString("    -<Core/Startup/>\n")
	b.WriteString("    -<Core/Linker/>\n")
	b.WriteString("    -<MDK-ARM/>\n")
	b.WriteString("    -<EWARM/>\n")
	b.WriteString("    -<cmake/>\n")
	if isSTM32Like {
		// PlatformIO's stm32cube framework already compiles the ST HAL sources;
		// compile only the application/BSP sources in Core/Src.
		b.WriteString("    -<Drivers/>\n")
		b.WriteString("    -<CMSIS/>\n")
	} else {
		b.WriteString("    +<Drivers/>\n")
		b.WriteString("    +<drivers/>\n")
	}
	b.WriteString("    -<Core/Src/syscalls_gcc.c>\n")
	b.WriteString("    -<Core/Src/tilemcu_cmsis_gcc.c>\n")
	b.WriteString("    -<Core/Src/tilemcu_armcc_libio.c>\n")
	if isSTM32Like {
		// PlatformIO's stm32cube framework also supplies system_stm32xx.c, so
		// exclude generated system_*.c to avoid duplicate SystemInit symbols.
		b.WriteString("    -<Core/Src/system_*.c>\n")
	}
	ini := b.String()
	files := []GeneratedFile{{Path: "platformio.ini", Content: ini}}
	var rb strings.Builder
	rb.WriteString(extraIDECommonHeader(p))
	rb.WriteString("## PlatformIO 工程（VS Code + PlatformIO IDE / pio CLI）\n\n")
	rb.WriteString("- 已生成 `platformio.ini`，平台：`" + platform + "`，板卡：`" + board + "`")
	if framework != "" {
		rb.WriteString("，框架：`" + framework + "`")
	}
	rb.WriteString("。\n")
	rb.WriteString("- 用法：VSCode 安装 PlatformIO IDE 扩展后打开本目录；或命令行执行 `pio run`、`pio run -t upload`、`pio device monitor`。\n")
	if isSTM32Like {
		rb.WriteString("- STM32 使用 PlatformIO 自带 `stm32cube` 框架，HAL 驱动由框架提供，`build_src_filter` 已排除仓库内 `Drivers/` 与启动/链接文件，避免重复符号；`Core/Src/bsp_stm32.c`、`main.c`、`blocks.c` 正常参与编译。\n")
		rb.WriteString("- `board_build.mcu` / `board_build.f_cpu` 已按当前芯片覆盖；如果下载或时钟不对，可在 `platformio.ini` 中改成更贴近开发板的 board 或调整 `board_build.f_cpu`。\n")
	} else if isAVR {
		rb.WriteString("- AVR 使用 `atmelavr` 裸机编译（无 Arduino 框架），`board_build.mcu` 已按当前芯片覆盖；直接编译 `Core/Src` 中的 main.c 与控制代码。\n")
		rb.WriteString("- 如使用 USBasp 以外的下载器，请修改 `upload_protocol`（例如 `arduino`、`avrisp2`）。\n")
	} else {
		rb.WriteString("- 其他平台请按芯片手册调整 `platform` / `board` / `upload_protocol`。\n")
	}
	return files, rb.String()
}

// ---------------- SEGGER Embedded Studio (ARM Cortex-M) ----------------

func sesArchitecture(core string) string {
	low := strings.ToLower(core)
	switch {
	case strings.Contains(low, "cortex-m0+"):
		return "v6M"
	case strings.Contains(low, "cortex-m0"):
		return "v6M"
	case strings.Contains(low, "cortex-m1"):
		return "v6M"
	case strings.Contains(low, "cortex-m3"):
		return "v7M"
	case strings.Contains(low, "cortex-m4"):
		return "v7EM"
	case strings.Contains(low, "cortex-m7"):
		return "v7EM"
	case strings.Contains(low, "cortex-m23"):
		return "v8M"
	case strings.Contains(low, "cortex-m33"):
		return "v8M"
	case strings.Contains(low, "cortex-m55"):
		return "v8.1M"
	}
	return "v7M"
}

func sesCoreType(core string) string {
	low := strings.ToLower(core)
	for _, c := range []string{"Cortex-M0+", "Cortex-M0", "Cortex-M3", "Cortex-M4", "Cortex-M7", "Cortex-M23", "Cortex-M33", "Cortex-M55"} {
		if strings.Contains(low, strings.ToLower(c)) {
			return c
		}
	}
	return "Cortex-M3"
}

func sesICF(layout platformLayout) string {
	flash := layout.FlashKB
	if flash <= 0 {
		flash = 64
	}
	ram := layout.RAMKB
	if ram <= 0 {
		ram = 20
	}
	return `/* TileMCU generated SEGGER Embedded Studio linker script */
define memory mem with size = 4G;
define region FLASH_region = mem:[from 0x08000000 size 0x` + fmt.Sprintf("%08X", flash*1024) + `];
define region RAM_region   = mem:[from 0x20000000 size 0x` + fmt.Sprintf("%08X", ram*1024) + `];

define block CSTACK with alignment = 8, size = 1024 { };
define block HEAP   with alignment = 8, size = 512  { };

initialize by copy { readwrite };
do not initialize { section .noinit };

place at address mem:0x08000000 { readonly section .intvec };
place in FLASH_region { readonly };
place in RAM_region { readwrite, block CSTACK, block HEAP };
`
}

func sesProjectFiles(p *Project, gen *GeneratedProject, layout platformLayout) ([]GeneratedFile, string) {
	flash := layout.FlashKB
	if flash <= 0 {
		flash = 64
	}
	ram := layout.RAMKB
	if ram <= 0 {
		ram = 20
	}
	defs := collectProjectDefines(p, gen, gen.Files)
	incDirs := collectProjectHeaderDirs(gen.Files, p)
	// SES resolves include paths relative to the project directory.
	cleanIncs := []string{}
	for _, d := range incDirs {
		if strings.HasPrefix(d, "..") || strings.HasPrefix(d, "/") || (len(d) > 1 && d[1] == ':') {
			continue
		}
		cleanIncs = append(cleanIncs, d)
	}
	cleanIncs = uniqueSortedStrings(cleanIncs)
	sources := collectProjectSources(gen.Files, "ses")
	groups := map[string][]string{}
	order := []string{}
	for _, src := range sources {
		g := "Source"
		switch {
		case strings.HasPrefix(src, "Core/Src/"):
			g = "Core/Src"
		case strings.HasPrefix(src, "Drivers/"):
			g = "Drivers"
		case strings.HasPrefix(src, "SDK/"):
			g = "SDK"
		case strings.HasPrefix(src, "extra/"):
			g = "extra"
		}
		if _, ok := groups[g]; !ok {
			order = append(order, g)
		}
		groups[g] = append(groups[g], src)
	}
	sort.Strings(order)
	for i := range order {
		sort.Strings(groups[order[i]])
	}
	device := layout.Device
	if device == "" {
		device = p.Chip
	}
	core := layout.Core
	arch := sesArchitecture(core)
	coreType := sesCoreType(core)
	defineAttr := c51XMLEscape(strings.Join(defs, ";"))
	incAttr := c51XMLEscape(strings.Join(cleanIncs, ";"))
	flashHex := fmt.Sprintf("0x%08X", flash*1024)
	ramHex := fmt.Sprintf("0x%08X", ram*1024)
	var b strings.Builder
	b.WriteString("<!DOCTYPE CrossStudio_Project_File>\n")
	b.WriteString("<!-- TileMCU generated SEGGER Embedded Studio project -->\n")
	b.WriteString(`<solution Name="` + c51XMLEscape(layout.ProjectName) + `" target="8" version="2">` + "\n")
	b.WriteString(`  <configuration Name="Debug" c_preprocessor_definitions="DEBUG" gcc_debugging_level="Level 3" gcc_optimization_level="None" />` + "\n")
	b.WriteString(`  <configuration Name="Release" c_preprocessor_definitions="NDEBUG" gcc_debugging_level="Level 2" gcc_omit_frame_pointer="Yes" gcc_optimization_level="Level 2 balanced" />` + "\n")
	b.WriteString(`  <project Name="` + c51XMLEscape(layout.ProjectName) + `">` + "\n")
	b.WriteString(`    <configuration Name="Common" arm_architecture="` + arch + `" arm_compiler_variant="SEGGER" arm_core_type="` + coreType + `" arm_endian="Little" arm_linker_heap_size="512" arm_linker_process_stack_size="0" arm_linker_stack_size="1024" arm_linker_variant="SEGGER" arm_rtl_variant="SEGGER" arm_target_device_name="` + c51XMLEscape(device) + `" arm_target_interface_type="SWD" debug_target_connection="J-Link" c_preprocessor_definitions="` + defineAttr + `" c_user_include_directories="` + incAttr + `" link_linker_script_file="Setup/SEGGER_Flash.icf" linker_output_format="hex" linker_section_placements_segments="FLASH1 RX 0x08000000 ` + flashHex + `;RAM1 RWX 0x20000000 ` + ramHex + `" project_type="Executable" />` + "\n")
	b.WriteString(`    <folder Name="Startup">` + "\n")
	b.WriteString(`      <file file_name="$(StudioDir)/samples/SEGGER_THUMB_Startup.s" />` + "\n")
	b.WriteString(`    </folder>` + "\n")
	for _, g := range order {
		b.WriteString(`    <folder Name="` + c51XMLEscape(g) + `">` + "\n")
		for _, src := range groups[g] {
			b.WriteString(`      <file file_name="` + c51XMLEscape(src) + `" />` + "\n")
		}
		b.WriteString(`    </folder>` + "\n")
	}
	b.WriteString("  </project>\n")
	b.WriteString("</solution>\n")
	emProject := b.String()
	files := []GeneratedFile{
		{Path: layout.ProjectName + ".emProject", Content: emProject},
		{Path: "Setup/SEGGER_Flash.icf", Content: sesICF(layout)},
	}
	var rb strings.Builder
	rb.WriteString(extraIDECommonHeader(p))
	rb.WriteString("## SEGGER Embedded Studio (SES)\n\n")
	rb.WriteString("- 已生成 `" + layout.ProjectName + ".emProject`（根工程文件）与 `Setup/SEGGER_Flash.icf`（链接脚本）。\n")
	rb.WriteString("- 用 SEGGER Embedded Studio 打开 `" + layout.ProjectName + ".emProject`，选择 Debug 或 Release 直接 Build（F7）；默认 J-Link + SWD 调试。\n")
	rb.WriteString("- 启动文件使用 SES 内置 `$(StudioDir)/samples/SEGGER_THUMB_Startup.s`，因此导出时已排除 GNU 专用 syscalls/CMSIS 兼容文件，避免与 SES 运行库冲突。\n")
	rb.WriteString("- 若目标芯片不在 SES 内置设备列表中，请在 Project Options → Debug → Target Device 中选择同系列设备，并将 Linker 的 `linker_section_placements_segments` 改为实际 Flash/RAM 地址与大小。\n")
	return files, rb.String()
}

// ---------------- Microchip Studio / Atmel Studio 7 (AVR) ----------------

func deterministicGUID(seed string) string {
	sum := md5.Sum([]byte(seed))
	h := strings.ToUpper(hex.EncodeToString(sum[:16]))
	return "{" + h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32] + "}"
}

func microchipStudioProjectFiles(p *Project, gen *GeneratedProject, layout platformLayout) ([]GeneratedFile, string) {
	name := layout.ProjectName
	guid := deterministicGUID(name + p.Chip)
	device := strings.TrimSpace(p.Chip)
	if device == "" {
		device = "ATmega328P"
	}
	sourceList := collectProjectSources(gen.Files, "microchipstudio")
	incDirs := collectProjectHeaderDirs(gen.Files, p)
	incDirsWin := []string{}
	seenInc := map[string]bool{}
	for _, d := range incDirs {
		if strings.HasPrefix(d, "..") || strings.HasPrefix(d, "/") || (len(d) > 1 && d[1] == ':') {
			continue
		}
		w := `$(ProjectDir)` + strings.ReplaceAll(d, "/", `\`)
		key := strings.ToLower(w)
		if seenInc[key] {
			continue
		}
		seenInc[key] = true
		incDirsWin = append(incDirsWin, w)
	}
	defs := collectProjectDefines(p, gen, gen.Files)
	defsWin := make([]string, 0, len(defs))
	for _, d := range defs {
		defsWin = append(defsWin, c51XMLEscape(d))
	}
	projXML := "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n"
	projXML += "<!-- TileMCU generated Microchip Studio project -->\n"
	projXML += `<Project DefaultTargets="Build" xmlns="http://schemas.microsoft.com/developer/msbuild/2003" ToolsVersion="14.0">` + "\n"
	projXML += "  <PropertyGroup>\n"
	projXML += "    <SchemaVersion>2.0</SchemaVersion>\n"
	projXML += "    <ProjectVersion>7.0</ProjectVersion>\n"
	projXML += "    <ToolchainName>com.Atmel.AVRGCC8.C</ToolchainName>\n"
	projXML += "    <ProjectGuid>" + guid + "</ProjectGuid>\n"
	projXML += "    <avrdevice>" + c51XMLEscape(device) + "</avrdevice>\n"
	projXML += "    <avrdeviceseries>none</avrdeviceseries>\n"
	projXML += "    <OutputType>Executable</OutputType>\n"
	projXML += "    <Language>C</Language>\n"
	projXML += "    <OutputFileName>$(MSBuildProjectName)</OutputFileName>\n"
	projXML += "    <OutputFileExtension>.elf</OutputFileExtension>\n"
	projXML += "    <OutputDirectory>$(MSBuildProjectDirectory)\\$(Configuration)</OutputDirectory>\n"
	projXML += "    <AssemblyName>" + c51XMLEscape(name) + "</AssemblyName>\n"
	projXML += "    <Name>" + c51XMLEscape(name) + "</Name>\n"
	projXML += "    <RootNamespace>" + c51XMLEscape(name) + "</RootNamespace>\n"
	projXML += "    <ToolchainFlavour>Native</ToolchainFlavour>\n"
	projXML += "    <KeepTimersRunning>true</KeepTimersRunning>\n"
	projXML += "    <OverrideVtor>false</OverrideVtor>\n"
	projXML += "    <CacheFlash>true</CacheFlash>\n"
	projXML += "    <ProgFlashFromRam>true</ProgFlashFromRam>\n"
	projXML += "    <avrgcc.compiler.directories.IncludePaths>" + c51XMLEscape(strings.Join(incDirsWin, ";")) + "</avrgcc.compiler.directories.IncludePaths>\n"
	projXML += "    <avrgcc.compiler.symbols.DefinedSymbols>" + strings.Join(defsWin, ";") + "</avrgcc.compiler.symbols.DefinedSymbols>\n"
	projXML += "  </PropertyGroup>\n"
	projXML += "  <ItemGroup>\n"
	for _, src := range sourceList {
		projXML += `    <Compile Include="` + c51XMLEscape(strings.ReplaceAll(src, "/", `\`)) + `" />` + "\n"
	}
	projXML += "  </ItemGroup>\n"
	projXML += "  <ItemGroup>\n"
	headerCount := 0
	for _, f := range gen.Files {
		fp := strings.ReplaceAll(f.Path, "\\", "/")
		if !strings.HasSuffix(strings.ToLower(fp), ".h") {
			continue
		}
		if strings.HasPrefix(fp, "MDK-ARM/") || strings.HasPrefix(fp, "EWARM/") || strings.HasPrefix(fp, "SDK/") {
			continue
		}
		if headerCount >= 200 {
			break
		}
		projXML += `    <None Include="` + c51XMLEscape(strings.ReplaceAll(fp, "/", `\`)) + `" />` + "\n"
		headerCount++
	}
	projXML += "  </ItemGroup>\n"
	projXML += `  <Import Project="$(AVRSTUDIO_EXST)\bin\AVRStudio.Foundation.targets" Condition="Exists('$(AVRSTUDIO_EXST)\bin\AVRStudio.Foundation.targets')" />` + "\n"
	projXML += `  <Import Project="$(AVRSTUDIO_EXST)\bin\AVRStudio.AVR.Targets.targets" Condition="Exists('$(AVRSTUDIO_EXST)\bin\AVRStudio.AVR.Targets.targets')" />` + "\n"
	projXML += "</Project>\n"
	atsln := "Microsoft Visual Studio Solution File, Format Version 12.00\n"
	atsln += "# TileMCU generated Microchip Studio project\n"
	atsln += "# Atmel Studio 7 (Version: 7.0.2542 - )\n"
	atsln += "VisualStudioVersion = 14.0.25420.1\n"
	atsln += "MinimumVisualStudioVersion = 10.0.40219.1\n"
	atsln += `Project("{54F8121A-6DE2-4A00-8D36-8C3B1B0E4A3B}") = "` + name + `", "` + name + `.cproj", "` + guid + `"` + "\n"
	atsln += "EndProject\n"
	atsln += "Global\n"
	atsln += "\tGlobalSection(SolutionConfigurationPlatforms) = preSolution\n"
	atsln += "\t\tDebug|AVR = Debug|AVR\n"
	atsln += "\t\tRelease|AVR = Release|AVR\n"
	atsln += "\tEndGlobalSection\n"
	atsln += "\tGlobalSection(ProjectConfigurationPlatforms) = postSolution\n"
	atsln += "\t\t" + guid + ".Debug|AVR.ActiveCfg = Debug|AVR\n"
	atsln += "\t\t" + guid + ".Debug|AVR.Build.0 = Debug|AVR\n"
	atsln += "\t\t" + guid + ".Release|AVR.ActiveCfg = Release|AVR\n"
	atsln += "\t\t" + guid + ".Release|AVR.Build.0 = Release|AVR\n"
	atsln += "\tEndGlobalSection\n"
	atsln += "\tGlobalSection(SolutionProperties) = preSolution\n"
	atsln += "\t\tHideSolutionNode = FALSE\n"
	atsln += "\tEndGlobalSection\n"
	atsln += "EndGlobal\n"
	files := []GeneratedFile{
		{Path: name + ".atsln", Content: atsln},
		{Path: name + ".cproj", Content: projXML},
	}
	var rb strings.Builder
	rb.WriteString(extraIDECommonHeader(p))
	rb.WriteString("## Microchip Studio / Atmel Studio 7（AVR）工程\n\n")
	rb.WriteString("- 已生成 `" + name + ".atsln` + `" + name + ".cproj`（AVR-GCC 8，芯片 `" + device + "`）。\n")
	rb.WriteString("- 用 Microchip Studio 7 打开 `" + name + ".atsln`，选择 Debug / Release 后 Build（F7）即可；生成固件为 `" + name + ".elf` / `.hex`。\n")
	rb.WriteString("- `.cproj` 已写入 `Core/Inc`、`drivers`、`extra` 等头文件路径与 `F_CPU` 宏；如果本机 AVR-GCC 版本不同，可在 Project Properties → Toolchain 中切换 AVR/GNU C Compiler。\n")
	rb.WriteString("- 已排除 Makefile / CMake 等非 Microchip Studio 文件，工程目录保持干净。\n")
	return files, rb.String()
}

// ---------------- Arduino IDE (STM32duino sketch) ----------------

var arduinoIncludeLineRe = regexp.MustCompile(`(?m)^(\s*#\s*include\s*")([^"]+)(")`)

func arduinoBoardHint(p *Project) string {
	up := strings.ToUpper(strings.TrimSpace(p.Chip))
	if projectIsESP8266ArduinoChip(p) {
		return "Boards Manager 安装 esp8266 核心（esp8266:esp8266 3.1.2+）→ 选择 NodeMCU 1.0 (ESP-12E Module)（FQBN: esp8266:esp8266:nodemcuv2），Arduino CLI 可直接用 --fqbn esp8266:esp8266:nodemcuv2 编译"
	}
	if strings.HasPrefix(up, "STM32F4") {
		return "Boards Manager 安装 STMicroelectronics 的「STM32 MCU based boards」核心 → 选择 Generic STM32F4 series → Board part number 选 F407VE / F407VET6（或与当前芯片同 Flash/RAM 容量的 F407 型号）"
	}
	return "Boards Manager 安装 STMicroelectronics 的「STM32 MCU based boards」核心 → 选择 Generic STM32F1 series → Board part number 选与当前芯片同容量/封装的型号（STM32F103C8T6 常用 BluePill F103C8）"
}

func arduinoSketchSourceAllowed(fp string) bool {
	low := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(fp), "\\", "/"))
	if low == "" {
		return false
	}
	ext := path.Ext(low)
	if ext != ".c" && ext != ".h" && ext != ".cpp" && ext != ".hpp" {
		return false
	}
	for _, pref := range []string{
		"mdk-arm/", "ewarm/", ".vscode/", ".settings/", "setup/", "cmake/",
		"core/startup/", "core/linker/",
	} {
		if strings.HasPrefix(low, pref) {
			return false
		}
	}
	switch path.Base(low) {
	case "syscalls_gcc.c", "tilemcu_cmsis_gcc.c", "tilemcu_armcc_libio.c":
		return false
	}
	if strings.Contains(path.Base(low), "_template.") {
		return false
	}
	return true
}

func arduinoUniqueFlatName(preferred, ext string, used map[string]bool) string {
	base := preferred
	if base == "" {
		base = "tilemcu"
	}
	name := base + ext
	for i := 2; used[strings.ToLower(name)]; i++ {
		name = fmt.Sprintf("%s_%d%s", base, i, ext)
	}
	used[strings.ToLower(name)] = true
	return name
}

// arduinoProjectFiles flattens the generated C/H tree into a real Arduino
// sketch folder.
//
// STM32F1/F4 keeps TileMCU's bare-metal main.c entry and relies on the
// STM32duino core for startup/linker scripts (setup/loop stay empty).
//
// ESP8266EX uses the esp8266 Arduino core as the real runtime: it
// removes the fake CMSIS vendor BSP (bsp_arch.c/device.h/device_support.c),
// supplies a real Arduino setup()/loop() entry calling TileMCU's main(), and
// replaces the ESP8266 native network stubs with the real ESP8266WiFi /
// WiFiClient / WiFiUDP / ESP8266HTTPClient implementation.
func arduinoProjectFiles(p *Project, gen *GeneratedProject, layout platformLayout) ([]GeneratedFile, string) {
	if projectIsESP8266ArduinoChip(p) {
		return esp8266ArduinoProjectFiles(p, gen)
	}
	sketchName := arduinoSketchName(p)
	sketchDir := sketchName

	type flatCandidate struct {
		origPath string
		origDir  string
		base     string
		content  string
		outName  string
	}
	var cands []flatCandidate
	seenPair := map[string]bool{}
	for _, f := range gen.Files {
		fp := strings.ReplaceAll(strings.TrimSpace(f.Path), "\\", "/")
		if !arduinoSketchSourceAllowed(fp) {
			continue
		}
		// STM32duino core already ships the ST HAL/CMSIS implementation
		// (SrcWrapper + CMSIS headers) and system_stm32xxxx.c. Pulling our
		// vendored Drivers/ copies too would define HAL_* twice at link time.
		if arduinoSTM32FamilyDefine(p) != "" {
			low := strings.ToLower(fp)
			if strings.HasPrefix(fp, "Drivers/") ||
				(strings.HasPrefix(fp, "Core/Inc/") && strings.HasSuffix(low, "_hal_conf.h")) ||
				(strings.HasPrefix(fp, "Core/Src/") && strings.HasPrefix(strings.ToLower(path.Base(fp)), "system_stm32")) {
				continue
			}
		}
		base := path.Base(fp)
		pairKey := strings.ToLower(base) + "\x00" + f.Content
		if seenPair[pairKey] {
			continue
		}
		seenPair[pairKey] = true
		dir := strings.ToLower(path.Dir(fp))
		if dir == "." {
			dir = ""
		}
		cands = append(cands, flatCandidate{
			origPath: fp,
			origDir:  dir,
			base:     base,
			content:  f.Content,
		})
	}
	if len(cands) == 0 {
		return nil, ""
	}
	// Detect basenames with differing contents: rename each with a path prefix
	// so Arduino's flat sketch directory never has colliding files.
	baseCount := map[string]int{}
	for _, c := range cands {
		baseCount[strings.ToLower(c.base)]++
	}
	used := map[string]bool{}
	for i := range cands {
		c := &cands[i]
		ext := path.Ext(c.base)
		stem := strings.TrimSuffix(c.base, ext)
		// Prefix flat header filenames so Arduino's sketch folder (which is on
		// the include path before the STM32duino core) cannot shadow core
		// headers such as stm32f1xx_hal_conf.h or stm32f1xx_hal.h.
		if ext == ".h" || ext == ".hpp" {
			stem = "tilemcu_" + stem
		}
		lowerBase := strings.ToLower(c.base)
		if baseCount[lowerBase] == 1 {
			c.outName = arduinoUniqueFlatName(stem, ext, used)
			continue
		}
		prefix := sanitizeFileBase(strings.ReplaceAll(c.origDir, "/", "_"))
		c.outName = arduinoUniqueFlatName(prefix+"_"+sanitizeFileBase(stem), ext, used)
	}
	localByDirBase := map[string]string{}
	firstByBase := map[string]string{}
	for _, c := range cands {
		key := c.origDir + "/" + strings.ToLower(c.base)
		if _, exists := localByDirBase[key]; !exists {
			localByDirBase[key] = c.outName
		}
		lb := strings.ToLower(c.base)
		if _, exists := firstByBase[lb]; !exists {
			firstByBase[lb] = c.outName
		}
	}
	files := make([]GeneratedFile, 0, len(cands)+1)
	for _, c := range cands {
		content := arduinoIncludeLineRe.ReplaceAllStringFunc(c.content, func(line string) string {
			m := arduinoIncludeLineRe.FindStringSubmatch(line)
			if len(m) != 4 {
				return line
			}
			inc := strings.ReplaceAll(strings.TrimSpace(m[2]), "\\", "/")
			base := path.Base(inc)
			lb := strings.ToLower(base)
			if renamed, ok := localByDirBase[c.origDir+"/"+lb]; ok {
				return m[1] + renamed + m[3]
			}
			if renamed, ok := firstByBase[lb]; ok {
				return m[1] + renamed + m[3]
			}
			return line
		})
		if fam := arduinoSTM32FamilyDefine(p); fam != "" {
			if strings.EqualFold(c.base, "bsp_stm32.c") {
				content = stm32ArduinoBSPForExport(content)
			}
			content = fam + content
		}
		files = append(files, GeneratedFile{Path: sketchDir + "/" + c.outName, Content: content})
	}
	chip := ChipByName(p.Chip)
	chipName, core := p.Chip, ""
	if chip != nil {
		chipName, core = chip.Name, chip.Core
	}
	var ino strings.Builder
	ino.WriteString("/*\n")
	ino.WriteString(" * " + p.Name + " - TileMCU Arduino IDE sketch\n")
	ino.WriteString(" * Chip: " + chipName)
	if core != "" {
		ino.WriteString(" (" + core + ")")
	}
	ino.WriteString("\n *\n")
	ino.WriteString(" * 本工程沿用 TileMCU 生成的 HAL/BSP 与 main.c 入口，Arduino IDE 只通过\n")
	ino.WriteString(" * STM32duino 板卡核心提供启动文件、链接脚本和 C 运行库，因此 setup()/loop()\n")
	ino.WriteString(" * 保持为空属于正常现象，应用逻辑在 main.c / blocks.c 中运行。\n")
	ino.WriteString(" */\n")
	ino.WriteString("#include <Arduino.h>\n\n")
	ino.WriteString("void setup() {\n  /* TileMCU 应用入口在 main.c 的 main()，此处保持为空。 */\n}\n\n")
	ino.WriteString("void loop() {\n  /* main() 内的 TileMCU 主循环不会返回，这里不会被执行。 */\n}\n")
	if arduinoSTM32FamilyDefine(p) != "" {
		files = append(files, GeneratedFile{Path: sketchDir + "/bsp_stm32_arduino_glue.cpp", Content: stm32ArduinoBSPGlueSource})
	}
	files = append(files, GeneratedFile{Path: sketchDir + "/" + sketchName + ".ino", Content: ino.String()})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })

	var rb strings.Builder
	rb.WriteString(extraIDECommonHeader(p))
	rb.WriteString("## Arduino IDE 工程（STM32duino Sketch）\n\n")
	rb.WriteString("- 打开方式：用 Arduino IDE 打开 `" + sketchDir + "/" + sketchName + ".ino`（文件夹名与 `.ino` 同名，可直接打开）。\n")
	rb.WriteString("- 开发板核心：" + arduinoBoardHint(p) + "。\n")
	rb.WriteString("- 说明：已将 `Core/Src`、`Core/Inc`、`drivers` 等项目源码扁平化放进 Sketch 目录，头文件统一加 `tilemcu_` 前缀避免与 STM32duino 核心同名头文件冲突；已排除 `Core/Startup`、`Core/Linker`、Keil/IAR/CMake/Makefile 配置、与核心冲突的 `syscalls_gcc.c` / `tilemcu_cmsis_gcc.c`、HAL `*_template.c/.h` 模板文件，以及 `Drivers/` 下的 ST HAL/CMSIS 源码与 `*_hal_conf.h`/`system_stm32*.c`（直接复用 STM32duino 核心自带 HAL，避免重复符号）。\n")
	rb.WriteString("- 工程保留 TileMCU 生成的 `main()` 入口与 `bsp_stm32.c`，STM32duino 核心负责提供启动文件、链接脚本与 HAL 实现；`setup()/loop()` 为空是预期设计，业务代码请继续在 TileMCU 中修改后重新导出。\n")
	rb.WriteString("- 上传：根据开发板选择 ST-Link 或串口下载；若 Flash/RAM 识别不对，请在开发板菜单选择与芯片容量一致的 Board part number。\n")
	return files, rb.String()
}

// esp8266ArduinoProjectFiles builds the ESP8266 native (Arduino WiFi) sketch.
// The generated C sources keep TileMCU's block logic (main / blocks / variables)
// and call tile_esp8266_*; the .ino + runtime provide real Arduino WiFi, TCP,
// UDP, HTTP and MQTT frames.
func esp8266ArduinoProjectFiles(p *Project, gen *GeneratedProject) ([]GeneratedFile, string) {
	sketchName := arduinoSketchName(p)
	sketchDir := sketchName
	skip := map[string]bool{
		"Core/Src/bsp_arch.c":          true,
		"Core/Src/device_support.c":    true,
		"Core/Inc/device.h":            true,
		"Core/Src/tile_esp8266_port.c": true,
		"Core/Src/bsp_esp8266_port.c":  true,
	}
	files := []GeneratedFile{}
	// Rename generated .c sources to .cpp for ESP8266 Arduino: Arduino C++
	// headers (Arduino.h / ESP8266WiFi.h / ArduinoJson.h / String) can then be
	// used from custom C blocks and businessCode without C/C++ split errors.
	cppName := func(name string) string {
		if strings.HasSuffix(name, ".c") {
			return strings.TrimSuffix(name, ".c") + ".cpp"
		}
		return name
	}
	for _, f := range gen.Files {
		fp := strings.ReplaceAll(strings.TrimSpace(f.Path), "\\", "/")
		if !arduinoSketchSourceAllowed(fp) || skip[fp] {
			continue
		}
		content := f.Content
		if strings.HasSuffix(fp, "bsp_hal.h") || strings.HasSuffix(fp, "tile_hal.h") {
			content = strings.Replace(content, "#ifndef BSP_HAL_H",
				"#ifndef BSP_HAL_H\n#ifdef __cplusplus\nextern \"C\" {\n#endif", 1)
			content = strings.Replace(content, "#endif /* BSP_HAL_H */",
				"#ifdef __cplusplus\n}\n#endif\n#endif /* BSP_HAL_H */", 1)
			content += "\n#include \"tilemcu_esp8266_runtime.h\"\n"
		}
		if p != nil && strings.TrimSpace(p.BusinessCode) != "" &&
			(strings.HasSuffix(fp, "bsp_app_config.h") || strings.HasSuffix(fp, "tile_app_config.h")) {
			guard := "\n/* ===== 用户工程业务代码（随 .cpp 编译单元共享） ===== */\n"
			body := strings.TrimSpace(strings.ReplaceAll(p.BusinessCode, "bsp_esp8266_", "tile_esp8266_")) + "\n"
			// C++17 inline variables avoid ODR multiple-definition when the
			// config header is included by several .cpp translation units.
			// Only file-scope definitions may receive inline: struct fields and
			// function locals (brace depth > 0) must stay untouched.
			body = inlineESP8266BusinessGlobals(body)
			content = strings.Replace(content, "#endif /* BSP_APP_CONFIG_H */",
				guard+body+"\n#endif /* BSP_APP_CONFIG_H */", 1)
			if !strings.Contains(content, guard) {
				content += guard + body
			}
		}
		if strings.HasSuffix(fp, "main.c") || strings.HasSuffix(fp, "main.cpp") {
			startMark := "/* ===== 用户业务代码（文件作用域，可在软件「业务代码」页编辑） ===== */"
			endMark := "/* ===== 用户业务代码结束 ===== */"
			if i := strings.Index(content, startMark); i >= 0 {
				if j := strings.Index(content[i+len(startMark):], endMark); j >= 0 {
					end := i + len(startMark) + j + len(endMark)
					content = content[:i] + "/* 业务代码已移至 bsp_app_config.h（供所有 .cpp 共享） */\n" + content[end:]
				}
			}
			// Arduino's setup() calls main() once; a bare `return;` inside an
			// int-returning main() (at any nesting level) is invalid C++. Only
			// rewrite statements inside main() itself, never other functions.
			content, _ = patchMainFunctionBody(content,
				regexp.MustCompile(`(?m)^[ \t]*int[ \t]+main[ \t]*\([ \t]*(?:void)?[ \t]*\)`),
				nil, "return;", "return 0;")
		}
		// ESP8266EX uses applyVendorArchProject's bsp_ naming, so
		// rename bsp_esp8266_* back to tile_esp8266_* to match the Arduino
		// runtime's C entry points (tile_esp8266_*).
		if strings.HasPrefix(fp, "Core/Src/") || strings.HasPrefix(fp, "Core/Inc/") {
			content = strings.ReplaceAll(content, "bsp_esp8266_", "tile_esp8266_")
		}
		// The flattened port header keeps its bsp_esp8266_port.h filename (the
		// sketch file list is keyed by path.Base), while its declarations use
		// tile_esp8266_* symbols. Keep blocks.h pointing at that actual file.
		content = strings.ReplaceAll(content,
			`#include "tile_esp8266_port.h"`,
			`#include "bsp_esp8266_port.h"`)
		files = append(files, GeneratedFile{Path: sketchDir + "/" + cppName(path.Base(fp)), Content: content})
	}
	// Real ESP8266 Arduino implementation of tile_esp8266_* (C++ for WiFiClient /
	// HTTPClient), included as a header by the .ino so Arduino's auto-prototype
	// generator never sees it and the sketch compiles as a single translation unit.
	files = append(files, GeneratedFile{
		Path:    sketchDir + "/tilemcu_esp8266_runtime.h",
		Content: esp8266ArduinoRuntimeHeader,
	})
	files = append(files, GeneratedFile{
		Path:    sketchDir + "/tilemcu_esp8266_runtime.cpp",
		Content: esp8266ArduinoRuntimeSource + esp8266ArduinoBSPHooksSource,
	})
	// Reuse the pruned component BSP (sensor/OLED drivers and dispatcher) as a
	// C translation unit; the Arduino runtime above owns the platform HAL.
	if bsp := esp8266ComponentBSPForExport(p); bsp != "" {
		files = append(files, GeneratedFile{
			Path:    sketchDir + "/bsp_components.c",
			Content: bsp,
		})
	}
	var ino strings.Builder
	ino.WriteString("/*\n")
	ino.WriteString(" * " + p.Name + " - TileMCU ESP8266 原生网络 Arduino IDE sketch\n")
	ino.WriteString(" * Chip: ESP8266EX (Xtensa L106) · esp8266:esp8266 核心\n")
	ino.WriteString(" *\n")
	ino.WriteString(" * 本 sketch 使用 ESP8266WiFi / WiFiClient / WiFiUDP / ESP8266HTTPClient 提供\n")
	ino.WriteString(" * 真实联网实现，与宿主 MCU 通过 UART 控制外挂模组的 AT 层、以及 ESP32 的\n")
	ino.WriteString(" * ESP-IDF 层完全独立。TileMCU 生成的 main() 在 setup() 中调用一次。\n")
	ino.WriteString(" */\n")
	ino.WriteString("#include <Arduino.h>\n")
	ino.WriteString("#include \"tilemcu_esp8266_runtime.h\"\n")
	ino.WriteString("\n")
	ino.WriteString("extern int main(void);\n\n")
	ino.WriteString("void setup() {\n")
	ino.WriteString("  delay(200);\n")
	ino.WriteString("  (void)main();\n")
	ino.WriteString("}\n\n")
	ino.WriteString("void loop() {\n")
	ino.WriteString("  delay(1000);\n")
	ino.WriteString("}\n")
	files = append(files, GeneratedFile{Path: sketchDir + "/" + sketchName + ".ino", Content: ino.String()})

	var rb strings.Builder
	rb.WriteString(extraIDECommonHeader(p))
	rb.WriteString("## Arduino IDE 工程（ESP8266 原生 / Arduino WiFi Sketch）\n\n")
	rb.WriteString("- 打开方式：用 Arduino IDE 打开 `" + sketchDir + "/" + sketchName + ".ino`（文件夹名与 `.ino` 同名）。\n")
	rb.WriteString("- 开发板核心：" + arduinoBoardHint(p) + "。\n")
	rb.WriteString("- 本工程为 ESP8266 原生网络层（`esp8266.*` 积木 → `tile_esp8266_*` / Arduino WiFi），与 AT 指令层（`at.*`，宿主 MCU 经 UART 控制外挂模组）和 ESP-IDF 层（`wifi.sta_connect` / `http.request`，ESP32）相互独立。\n")
	rb.WriteString("- 已排除 CMSIS 假平台层（`bsp_arch.c` / `device_support.c` / `device.h`），由 `setup()` 调用 TileMCU 的 `main()`；`tilemcu_esp8266_runtime.h` 提供 `WiFi.begin`、`WiFiClient`、`WiFiUDP`、`ESP8266HTTPClient` 与极简 MQTT 3.1.1 PUBLISH 帧的真实实现。\n")
	rb.WriteString("- 上传：根据开发板选择串口或 OTA 下载；也可用 Arduino CLI 编译：`arduino-cli compile --fqbn esp8266:esp8266:nodemcuv2 --warnings all " + sketchDir + "`。\n")
	return files, rb.String()
}
