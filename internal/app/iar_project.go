//go:build !js

package app

import (
	"fmt"
	"strings"
)

// IAR EWARM project generator. It emits the workspace (.eww), project (.ewp),
// IAR assembler startup file and IAR linker configuration (.icf) so the same
// unified project model can be opened and built in IAR Embedded Workbench.

func iarEscape(s string) string {
	return xmlEscape(s)
}

func iarDeviceMenu(l platformLayout) string {
	dev := strings.TrimSpace(l.Device)
	vendor := "ST"
	switch {
	case strings.Contains(strings.ToLower(l.Vendor), "st"):
		vendor = "ST"
	case strings.Contains(strings.ToLower(l.Vendor), "giga"):
		vendor = "GigaDevice"
	case strings.Contains(strings.ToLower(l.Vendor), "nxp"):
		vendor = "NXP"
	case strings.Contains(strings.ToLower(l.Vendor), "ti"), strings.Contains(strings.ToLower(l.Vendor), "texas"):
		vendor = "TexasInstruments"
	case strings.Contains(strings.ToLower(l.Vendor), "microchip"):
		vendor = "Microchip"
	}
	return dev + " " + vendor + " " + dev
}

func iarProjPath(rel string) string {
	clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "./")
	clean = strings.ReplaceAll(clean, "/", "\\")
	return "$PROJ_DIR$\\..\\" + clean
}

func iarSourceFileList(sources []string, startup string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	if strings.TrimSpace(startup) != "" {
		add(startup)
	}
	for _, s := range sources {
		if isGCCOnlySource(s) {
			continue
		}
		add(s)
	}
	return out
}

func iarStartupPath(l platformLayout) string {
	name := strings.ToLower(sanitizeFileBase(l.Device))
	if name == "" {
		name = "cortexm"
	}
	return "EWARM/startup_" + name + ".s"
}

func iarLinkerPath(l platformLayout) string {
	return "EWARM/" + sanitizeFileBase(l.ProjectName) + ".icf"
}

func iarWorkspaceFile(projectName string) string {
	base := sanitizeFileBase(projectName)
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!-- TileMCU generated IAR EWARM workspace -->\n")
	b.WriteString("<workspace>\n")
	b.WriteString("  <project>\n")
	b.WriteString("    <path>$WS_DIR$\\" + iarEscape(base) + ".ewp</path>\n")
	b.WriteString("  </project>\n")
	b.WriteString("  <batchBuild/>\n")
	b.WriteString("</workspace>\n")
	return b.String()
}

func iarProjectFile(p *Project, l platformLayout, sources []string, startupPath, icfPath string) string {
	s := p.Settings
	name := sanitizeFileBase(l.ProjectName)
	if name == "" {
		name = "tilemcu_project"
	}
	defines := cleanStringList(s.Defines)
	includes := buildIncludePaths(p)
	optLevel := 0
	switch s.OptLevel {
	case "-O1":
		optLevel = 1
	case "-O2":
		optLevel = 2
	case "-O3":
		optLevel = 3
	case "-Os", "-Oz":
		optLevel = 4
	}
	cStd := "--c11"
	switch s.CStandard {
	case "c99":
		cStd = "--c99"
	case "gnu11":
		cStd = "--c11"
	}
	linkerIcf := "$PROJ_DIR$\\" + strings.ReplaceAll(strings.TrimPrefix(icfPath, "EWARM/"), "/", "\\")
	if !strings.HasPrefix(icfPath, "EWARM/") {
		linkerIcf = iarProjPath(icfPath)
	}
	files := iarSourceFileList(sources, startupPath)

	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!-- TileMCU generated IAR Embedded Workbench project -->\n")
	b.WriteString("<project>\n")
	b.WriteString("  <fileVersion>3</fileVersion>\n")

	for _, cfg := range []struct {
		name   string
		debug  int
		outDir string
	}{{"Debug", 1, "Debug"}, {"Release", 0, "Release"}} {
		b.WriteString("  <configuration>\n")
		b.WriteString("    <name>" + cfg.name + "</name>\n")
		b.WriteString("    <toolchain>\n      <name>ARM</name>\n    </toolchain>\n")
		b.WriteString(fmt.Sprintf("    <debug>%d</debug>\n", cfg.debug))
		// General settings.
		b.WriteString("    <settings>\n      <name>General</name>\n      <archiveVersion>3</archiveVersion>\n      <data>\n")
		b.WriteString("        <version>35</version>\n        <wantNonLocal>1</wantNonLocal>\n")
		b.WriteString(fmt.Sprintf("        <debug>%d</debug>\n", cfg.debug))
		b.WriteString("        <option>\n          <name>ExePath</name>\n          <state>" + cfg.outDir + "\\Exe</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>ObjPath</name>\n          <state>" + cfg.outDir + "\\Obj</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>ListPath</name>\n          <state>" + cfg.outDir + "\\List</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>GEndianMode</name>\n          <state>0</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>Input description</name>\n          <state>None</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>Output description</name>\n          <state>None</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>GOutputBinary</name>\n          <state>0</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>OGCoreOrChip</name>\n          <state>1</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>OGChipSelectEditMenu</name>\n          <state>" + iarEscape(iarDeviceMenu(l)) + "</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>OGChipSelect</name>\n          <state>" + iarEscape(l.Device) + "</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>GRuntimeLibSelect</name>\n          <state>0</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>GRuntimeLibSelectSlave</name>\n          <state>0</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>RTDescription</name>\n          <state>Normal</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>OGProductVersion</name>\n          <state>9.30.1.31228</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>OGLastSavedByProductVersion</name>\n          <state>9.30.1.31228</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>GeneralEnableMisra</name>\n          <state>0</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>FPU</name>\n          <state>0</state>\n        </option>\n")
		b.WriteString("      </data>\n    </settings>\n")

		// ICCARM compiler settings.
		b.WriteString("    <settings>\n      <name>ICCARM</name>\n      <archiveVersion>2</archiveVersion>\n      <data>\n")
		b.WriteString("        <version>35</version>\n        <wantNonLocal>1</wantNonLocal>\n")
		b.WriteString(fmt.Sprintf("        <debug>%d</debug>\n", cfg.debug))
		b.WriteString("        <option>\n          <name>CCDefines</name>\n")
		for _, d := range defines {
			b.WriteString("          <state>" + iarEscape(d) + "</state>\n")
		}
		b.WriteString("        </option>\n")
		b.WriteString("        <option>\n          <name>CCIncludePath2</name>\n")
		for _, inc := range includes {
			clean := strings.TrimPrefix(strings.ReplaceAll(inc, "\\", "/"), "./")
			if clean == "" {
				continue
			}
			if strings.HasPrefix(clean, "../") {
				clean = "../" + clean
			}
			b.WriteString("          <state>" + iarEscape(iarProjPath(clean)) + "</state>\n")
		}
		b.WriteString("        </option>\n")
		b.WriteString("        <option>\n          <name>CCMiscControls</name>\n          <state>" + iarEscape(cStd) + "</state>\n        </option>\n")
		b.WriteString(fmt.Sprintf("        <option>\n          <name>CCOptLevel</name>\n          <state>%d</state>\n        </option>\n", optLevel))
		b.WriteString("        <option>\n          <name>CCDiagSuppress</name>\n        </option>\n")
		b.WriteString("        <option>\n          <name>CCWarn</name>\n          <state>1</state>\n        </option>\n")
		b.WriteString("      </data>\n    </settings>\n")

		// Assembler settings (startup file is assembled by IASMARM).
		b.WriteString("    <settings>\n      <name>IASMARM</name>\n      <archiveVersion>2</archiveVersion>\n      <data>\n")
		b.WriteString("        <version>35</version>\n        <wantNonLocal>1</wantNonLocal>\n")
		b.WriteString(fmt.Sprintf("        <debug>%d</debug>\n", cfg.debug))
		b.WriteString("        <option>\n          <name>ASMDiagSuppress</name>\n        </option>\n")
		b.WriteString("      </data>\n    </settings>\n")

		// Linker settings.
		b.WriteString("    <settings>\n      <name>ILINK</name>\n      <archiveVersion>2</archiveVersion>\n      <data>\n")
		b.WriteString("        <version>21</version>\n        <wantNonLocal>1</wantNonLocal>\n")
		b.WriteString(fmt.Sprintf("        <debug>%d</debug>\n", cfg.debug))
		b.WriteString("        <option>\n          <name>IlinkOutputFile</name>\n          <state>${PROJECT_NAME}.out</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>IlinkIcfFile</name>\n          <state>" + iarEscape(linkerIcf) + "</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>IlinkIcfOverride</name>\n          <state>1</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>IlinkMapFile</name>\n          <state>${PROJECT_NAME}.map</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>IlinkEntry</name>\n          <state>__iar_program_start</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>IlinkAdditionalLibs</name>\n        </option>\n")
		b.WriteString("      </data>\n    </settings>\n")

		b.WriteString("    <settings>\n      <name>OBJCOPY</name>\n      <archiveVersion>0</archiveVersion>\n      <data>\n")
		b.WriteString("        <version>1</version>\n        <wantNonLocal>1</wantNonLocal>\n")
		b.WriteString(fmt.Sprintf("        <debug>%d</debug>\n", cfg.debug))
		b.WriteString("        <option>\n          <name>OOCOutputFormat</name>\n          <state>3</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>OOCCommandLineProducer</name>\n          <state>1</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>OOCObjCopyEnable</name>\n          <state>0</state>\n        </option>\n")
		b.WriteString("      </data>\n    </settings>\n")

		b.WriteString("    <settings>\n      <name>C-SPY</name>\n      <archiveVersion>2</archiveVersion>\n      <data>\n")
		b.WriteString("        <version>29</version>\n        <wantNonLocal>1</wantNonLocal>\n")
		b.WriteString(fmt.Sprintf("        <debug>%d</debug>\n", cfg.debug))
		b.WriteString("        <option>\n          <name>OCDynDriverList</name>\n          <state>STLINK_ID</state>\n        </option>\n")
		b.WriteString("        <option>\n          <name>OCRunToMain</name>\n          <state>1</state>\n        </option>\n")
		b.WriteString("      </data>\n    </settings>\n")
		b.WriteString("  </configuration>\n")
	}

	// Project file list.
	for _, f := range files {
		b.WriteString("  <file>\n    <name>" + iarEscape(iarProjPath(f)) + "</name>\n  </file>\n")
	}
	b.WriteString("</project>\n")
	return b.String()
}

func iarStartupSource(l platformLayout) string {
	handlers := []string{"NMI_Handler", "HardFault_Handler", "MemManage_Handler", "BusFault_Handler", "UsageFault_Handler", "SVC_Handler", "DebugMon_Handler", "PendSV_Handler", "SysTick_Handler"}
	irqs := []string{"WWDG_IRQHandler", "PVD_IRQHandler", "TAMPER_IRQHandler", "RTC_IRQHandler", "FLASH_IRQHandler", "RCC_IRQHandler", "EXTI0_IRQHandler", "EXTI1_IRQHandler", "EXTI2_IRQHandler", "EXTI3_IRQHandler", "EXTI4_IRQHandler", "DMA1_Channel1_IRQHandler", "DMA1_Channel2_IRQHandler", "DMA1_Channel3_IRQHandler", "DMA1_Channel4_IRQHandler", "DMA1_Channel5_IRQHandler", "DMA1_Channel6_IRQHandler", "DMA1_Channel7_IRQHandler", "ADC1_2_IRQHandler", "USB_HP_CAN1_TX_IRQHandler", "USB_LP_CAN1_RX0_IRQHandler", "CAN1_RX1_IRQHandler", "CAN1_SCE_IRQHandler", "EXTI9_5_IRQHandler", "TIM1_BRK_IRQHandler", "TIM1_UP_IRQHandler", "TIM1_TRG_COM_IRQHandler", "TIM1_CC_IRQHandler", "TIM2_IRQHandler", "TIM3_IRQHandler", "TIM4_IRQHandler", "I2C1_EV_IRQHandler", "I2C1_ER_IRQHandler", "I2C2_EV_IRQHandler", "I2C2_ER_IRQHandler", "SPI1_IRQHandler", "SPI2_IRQHandler", "USART1_IRQHandler", "USART2_IRQHandler", "USART3_IRQHandler", "EXTI15_10_IRQHandler", "RTC_Alarm_IRQHandler", "USBWakeUp_IRQHandler"}
	var b strings.Builder
	b.WriteString("; TileMCU generated IAR EWARM startup for " + l.Device + " (Cortex-M)\n")
	b.WriteString("        MODULE  ?cstartup\n\n")
	b.WriteString("        SECTION CSTACK:DATA:NOROOT(3)\n\n")
	b.WriteString("        SECTION .intvec:CODE:NOROOT(2)\n\n")
	b.WriteString("        EXTERN  __iar_program_start\n")
	b.WriteString("        EXTERN  SystemInit\n")
	b.WriteString("        PUBLIC  __vector_table\n\n")
	b.WriteString("        DATA\n")
	b.WriteString("__vector_table\n")
	b.WriteString("        DCD     sfe(CSTACK)\n")
	b.WriteString("        DCD     Reset_Handler\n")
	b.WriteString("        DCD     NMI_Handler\n")
	b.WriteString("        DCD     HardFault_Handler\n")
	b.WriteString("        DCD     MemManage_Handler\n")
	b.WriteString("        DCD     BusFault_Handler\n")
	b.WriteString("        DCD     UsageFault_Handler\n")
	// Cortex-M core vector table reserves words 7..10.
	b.WriteString("        DCD     0\n        DCD     0\n        DCD     0\n        DCD     0\n")
	b.WriteString("        DCD     SVC_Handler\n")
	b.WriteString("        DCD     DebugMon_Handler\n")
	b.WriteString("        DCD     0\n")
	b.WriteString("        DCD     PendSV_Handler\n")
	b.WriteString("        DCD     SysTick_Handler\n")
	for _, h := range irqs {
		b.WriteString("        DCD     " + h + "\n")
	}
	b.WriteString("\n        THUMB\n        PUBWEAK Reset_Handler\n        SECTION .text:CODE:REORDER:NOROOT(2)\n")
	b.WriteString("Reset_Handler\n")
	b.WriteString("        LDR     R0, =SystemInit\n")
	b.WriteString("        BLX     R0\n")
	b.WriteString("        LDR     R0, =__iar_program_start\n")
	b.WriteString("        BX      R0\n")
	for _, h := range append(handlers, irqs...) {
		b.WriteString("\n        PUBWEAK " + h + "\n        SECTION .text:CODE:REORDER:NOROOT(2)\n")
		b.WriteString(h + "\n        B       " + h + "\n")
	}
	b.WriteString("\n        END\n")
	return b.String()
}

func iarLinkerScript(l platformLayout) string {
	flashKB := l.FlashKB
	if flashKB <= 0 {
		flashKB = 64
	}
	ramKB := l.RAMKB
	if ramKB <= 0 {
		ramKB = 20
	}
	var b strings.Builder
	b.WriteString("/* TileMCU generated IAR linker configuration for " + l.Device + " (" + itoaSmall(flashKB) + "KB Flash / " + itoaSmall(ramKB) + "KB RAM) */\n")
	b.WriteString("/*###ICF### Section handled by ICF editor, don't touch! ****/\n")
	b.WriteString("/*-Editor annotation file-*/\n")
	b.WriteString("/* IcfEditorFile=\"$TOOLKIT_DIR$\\config\\ide\\IcfEditor\\cortex_v1_0.xml\" */\n")
	b.WriteString("/*-Specials-*/\n")
	b.WriteString("define symbol __ICFEDIT_intvec_start__ = 0x08000000;\n")
	b.WriteString("/*-Memory Regions-*/\n")
	b.WriteString("define symbol __ICFEDIT_region_ROM_start__ = 0x08000000;\n")
	b.WriteString(fmt.Sprintf("define symbol __ICFEDIT_region_ROM_end__   = 0x08000000 + %dK - 1;\n", flashKB))
	b.WriteString("define symbol __ICFEDIT_region_RAM_start__ = 0x20000000;\n")
	b.WriteString(fmt.Sprintf("define symbol __ICFEDIT_region_RAM_end__   = 0x20000000 + %dK - 1;\n", ramKB))
	b.WriteString("/*-Sizes-*/\n")
	b.WriteString("define symbol __ICFEDIT_size_cstack__ = 0x400;\n")
	b.WriteString("define symbol __ICFEDIT_size_heap__   = 0x200;\n")
	b.WriteString("/**** End of ICF editor section. ###ICF###*/\n\n")
	b.WriteString("define memory mem with size = 4G;\n")
	b.WriteString("define region ROM_region = mem:[from __ICFEDIT_region_ROM_start__ to __ICFEDIT_region_ROM_end__];\n")
	b.WriteString("define region RAM_region = mem:[from __ICFEDIT_region_RAM_start__ to __ICFEDIT_region_RAM_end__];\n\n")
	b.WriteString("define block CSTACK with alignment = 8, size = __ICFEDIT_size_cstack__ { };\n")
	b.WriteString("define block HEAP with alignment = 8, size = __ICFEDIT_size_heap__ { };\n\n")
	b.WriteString("initialize by copy { readwrite };\n")
	b.WriteString("do not initialize { section .noinit };\n\n")
	b.WriteString("place at address mem:__ICFEDIT_intvec_start__ { readonly section .intvec };\n")
	b.WriteString("place in ROM_region { readonly };\n")
	b.WriteString("place in RAM_region { readwrite, block CSTACK, block HEAP };\n")
	return b.String()
}

func iarProjectFiles(p *Project, l platformLayout, sources []string) []GeneratedFile {
	startup := iarStartupPath(l)
	icf := iarLinkerPath(l)
	name := sanitizeFileBase(l.ProjectName)
	if name == "" {
		name = "tilemcu_project"
	}
	return []GeneratedFile{
		{Path: "EWARM/" + name + ".eww", Content: iarWorkspaceFile(name)},
		{Path: "EWARM/" + name + ".ewp", Content: iarProjectFile(p, l, sources, startup, icf)},
		{Path: startup, Content: iarStartupSource(l)},
		{Path: icf, Content: iarLinkerScript(l)},
	}
}
