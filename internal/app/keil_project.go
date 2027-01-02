//go:build !js

package app

import (
	"fmt"
	"path/filepath"
	"strings"
)

// keilProjFile / keilProjGroup describe the file tree shared by the Keil
// .uvprojx and .uvoptx files so their group lists cannot drift apart.
type keilProjFile struct {
	Name     string
	Path     string
	FileType int
}

type keilProjGroup struct {
	Name  string
	Files []keilProjFile
}

func keilProjectGroups(l platformLayout, startupASM string) []keilProjGroup {
	var groups []keilProjGroup
	if startupASM != "" {
		groups = append(groups, keilProjGroup{
			Name: "Application/MDK-ARM",
			Files: []keilProjFile{{
				Name:     filepath.Base(startupASM),
				Path:     keilCompilePath(startupASM),
				FileType: 2,
			}},
		})
	}
	var srcs []keilProjFile
	for _, src := range l.Sources {
		srcs = append(srcs, keilProjFile{
			Name:     filepath.Base(src),
			Path:     keilCompilePath(src),
			FileType: 1,
		})
	}
	groups = append(groups, keilProjGroup{Name: "Application/User/Core", Files: srcs})
	hdrs := []string{"Core/Inc/blocks.h", "Core/Inc/bsp_hal.h", "Core/Inc/bsp_app_config.h", "Core/Inc/board_pins.h"}
	if l.RealSDK {
		hdrs = []string{"Core/Inc/blocks.h", "Core/Inc/bsp_hal.h", "Core/Inc/bsp_model_ids.h", "Core/Inc/board_pins.h", "Core/Inc/bsp_app_config.h"}
		if strings.HasPrefix(strings.ToUpper(l.DeviceMacro), "STM32") && len(l.DeviceMacro) >= 8 {
			fam := strings.ToLower(l.DeviceMacro[5:7])
			hdrs = append(hdrs, "Core/Inc/stm32"+fam+"xx_hal_conf.h")
		}
	}
	var hfiles []keilProjFile
	for _, hdr := range hdrs {
		hfiles = append(hfiles, keilProjFile{
			Name:     filepath.Base(hdr),
			Path:     keilCompilePath(hdr),
			FileType: 5,
		})
	}
	groups = append(groups, keilProjGroup{Name: "Application/User/Headers", Files: hfiles})
	return groups
}

// keilDFPPackID returns the Keil device family pack ID used by the Options for
// Target Device page. Only families whose pack layout is verified are filled;
// other targets keep an empty tag and rely on the installed pack.
func keilDFPPackID(device string) string {
	upper := strings.ToUpper(strings.TrimSpace(device))
	switch {
	case strings.HasPrefix(upper, "STM32F1"):
		return "Keil.STM32F1xx_DFP.2.4.1"
	default:
		return ""
	}
}

func keilSVDFile(device string) string {
	upper := strings.ToUpper(strings.TrimSpace(device))
	if strings.HasPrefix(upper, "STM32F103") {
		return "$$Device:" + device + "$SVD\\STM32F103xx.svd"
	}
	return ""
}

func keilFlashAlgorithm(device string) string {
	upper := strings.ToUpper(strings.TrimSpace(device))
	if strings.HasPrefix(upper, "STM32F103") {
		return "STM32F10x_128.FLM"
	}
	return ""
}

// xmlAttributeText escapes XML text nodes while keeping double quotes literal,
// matching what Keil itself writes for debugger driver option strings.
func xmlAttributeText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// keilCPUDll returns the Keil simulator/target CPU DLL names for a Cortex-M
// core so Options for Target -> Debug always has a valid CPU DLL.
func keilCPUDll(cpuTag string) (dllName, simArgs, dlgArgs string) {
	t := strings.ToUpper(strings.TrimSpace(cpuTag))
	switch {
	case strings.Contains(t, "CORTEX-M0"):
		return "SARMCM0.DLL", "", "-pCM0"
	case strings.Contains(t, "CORTEX-M4"):
		return "SARMCM4.DLL", "-REMAP", "-pCM4"
	case strings.Contains(t, "CORTEX-M7"):
		return "SARMCM7.DLL", "-REMAP", "-pCM7"
	case strings.Contains(t, "CORTEX-M33"):
		return "SARMCM33.DLL", "", "-pCM33"
	default:
		return "SARMCM3.DLL", "-REMAP", "-pCM3"
	}
}

func keilUVProjX(p *Project, l platformLayout, startupASM, linkerSCT string) string {
	s := p.Settings
	ac6 := s.Toolchain != "armcc5"
	uAC6 := 0
	pCC := "5060960::V5.06 update 6 (build 750)::ARMCC"
	if ac6 {
		uAC6 = 1
		pCC = "6160000::V6.16::ARMCLANG"
	}
	// AC6's <Optim> values follow Keil's dropdown order: 1..4 are -O0..-O3,
	// 5 is -Ofast, 6 is -Os balanced and 7 is -Oz image size. Mapping -Os to 4
	// silently produced an -O3 build and made size-optimized projects overflow
	// 64 KB flash. AC5 keeps the legacy 1..4 scale.
	optim := 1
	if ac6 {
		switch s.OptLevel {
		case "-O1":
			optim = 2
		case "-O2":
			optim = 3
		case "-O3":
			optim = 4
		case "-Os":
			optim = 6
		case "-Oz":
			optim = 7
		default:
			optim = 1
		}
	} else {
		switch s.OptLevel {
		case "-O1":
			optim = 2
		case "-O2":
			optim = 3
		case "-O3", "-Os", "-Oz":
			optim = 4
		default:
			optim = 1
		}
	}
	inc := []string{}
	for _, path := range buildIncludePaths(p) {
		clean := strings.ReplaceAll(path, "\\", "/")
		if filepath.IsAbs(clean) {
			inc = append(inc, clean)
		} else {
			inc = append(inc, keilCompilePath(clean))
		}
	}
	for _, extra := range []string{"Core\\Inc", "drivers"} {
		found := false
		for _, e := range inc {
			if strings.EqualFold(e, "..\\"+extra) {
				found = true
			}
		}
		if !found {
			inc = append(inc, "..\\"+extra)
		}
	}
	defines := strings.Join(s.Defines, ",")
	flashBytes := l.FlashKB * 1024
	if flashBytes <= 0 {
		flashBytes = 0x10000
	}
	ramBytes := l.RAMKB * 1024
	if ramBytes <= 0 {
		ramBytes = 0x5000
	}
	cpu := fmt.Sprintf("IRAM(0x20000000-0x%08X) IROM(0x8000000-0x%X) CLOCK(8000000) CPUTYPE(\"%s\")", 0x20000000+ramBytes-1, 0x08000000+flashBytes-1, l.CPUTag)
	isARMv8M := strings.Contains(l.CPUTag, "M23") || strings.Contains(l.CPUTag, "M33") || strings.Contains(l.CPUTag, "M55") || strings.Contains(l.CPUTag, "M85")
	if l.IsCortexM && isARMv8M {
		cpu += " TZ"
	}
	misc := ""
	if ac6 {
		if s.CStandard == "c11" || s.CStandard == "gnu11" {
			misc = "-std=c11"
		}
		if l.RealSDK {
			misc = strings.TrimSpace(misc + " -Wno-unused-parameter")
		}
	}
	// ARM Compiler 5 selects C99 through <uC99>1</uC99>; it does not understand
	// ARMCLANG/GCC-style -std=c11 or -Wno-unused-parameter in MiscControls
	// (uVision turns them into invalid armcc options such as -td=c11 and
	// -no-unused-parameter). Keep MiscControls empty for armcc5.
	dll, simArgs, dlgArgs := keilCPUDll(l.CPUTag)
	packID := keilDFPPackID(l.Device)
	svd := keilSVDFile(l.Device)
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\" ?>\n")
	b.WriteString("<Project xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\" xsi:noNamespaceSchemaLocation=\"project_projx.xsd\">\n")
	b.WriteString("  <SchemaVersion>2.1</SchemaVersion>\n")
	b.WriteString("  <Header>### uVision Project, (C) Keil Software - generated by TileMCU</Header>\n")
	b.WriteString("  <Targets>\n    <Target>\n")
	b.WriteString("      <TargetName>" + xmlEscape(l.ProjectName) + "</TargetName>\n")
	b.WriteString("      <ToolsetNumber>0x4</ToolsetNumber>\n      <ToolsetName>ARM-ADS</ToolsetName>\n")
	b.WriteString("      <pCCUsed>" + xmlEscape(pCC) + "</pCCUsed>\n")
	b.WriteString(fmt.Sprintf("      <uAC6>%d</uAC6>\n", uAC6))
	b.WriteString("      <TargetOption>\n        <TargetCommonOption>\n")
	b.WriteString("          <Device>" + xmlEscape(l.Device) + "</Device>\n")
	b.WriteString("          <Vendor>" + xmlEscape(l.Vendor) + "</Vendor>\n")
	b.WriteString("          <PackID>" + xmlEscape(packID) + "</PackID>\n")
	b.WriteString("          <PackURL>https://www.keil.com/pack/</PackURL>\n")
	b.WriteString("          <Cpu>" + xmlEscape(cpu) + "</Cpu>\n")
	b.WriteString("          <FlashUtilSpec></FlashUtilSpec>\n")
	b.WriteString("          <StartupFile></StartupFile>\n")
	b.WriteString("          <FlashDriverDll></FlashDriverDll>\n")
	b.WriteString("          <DeviceId>0</DeviceId>\n")
	b.WriteString("          <RegisterFile></RegisterFile>\n")
	b.WriteString("          <MemoryEnv></MemoryEnv>\n")
	b.WriteString("          <Cmp></Cmp>\n          <Asm></Asm>\n          <Linker></Linker>\n          <OHString></OHString>\n")
	b.WriteString("          <InfinionOptionDll></InfinionOptionDll>\n          <SLE66CMisc></SLE66CMisc>\n          <SLE66AMisc></SLE66AMisc>\n          <SLE66LinkerMisc></SLE66LinkerMisc>\n")
	b.WriteString("          <SFDFile>" + xmlEscape(svd) + "</SFDFile>\n")
	b.WriteString("          <bCustSvd>0</bCustSvd>\n          <UseEnv>0</UseEnv>\n          <BinPath></BinPath>\n          <IncludePath></IncludePath>\n          <LibPath></LibPath>\n          <RegisterFilePath></RegisterFilePath>\n          <DBRegisterFilePath></DBRegisterFilePath>\n")
	b.WriteString("          <TargetStatus>\n            <Error>0</Error>\n            <ExitCodeStop>0</ExitCodeStop>\n            <ButtonStop>0</ButtonStop>\n            <NotGenerated>0</NotGenerated>\n            <InvalidFlash>1</InvalidFlash>\n          </TargetStatus>\n")
	b.WriteString("          <OutputDirectory>.\\Objects\\</OutputDirectory>\n")
	b.WriteString("          <OutputName>" + xmlEscape(l.ProjectName) + "</OutputName>\n")
	b.WriteString("          <CreateExecutable>1</CreateExecutable>\n          <CreateLib>0</CreateLib>\n          <CreateHexFile>1</CreateHexFile>\n          <DebugInformation>1</DebugInformation>\n          <BrowseInformation>1</BrowseInformation>\n")
	b.WriteString("          <ListingPath>.\\Listings\\</ListingPath>\n          <HexFormatSelection>1</HexFormatSelection>\n          <Merge32K>0</Merge32K>\n          <CreateBatchFile>0</CreateBatchFile>\n")
	b.WriteString("          <BeforeCompile>\n            <RunUserProg1>0</RunUserProg1>\n            <RunUserProg2>0</RunUserProg2>\n            <UserProg1Name></UserProg1Name>\n            <UserProg2Name></UserProg2Name>\n            <UserProg1Dos16Mode>0</UserProg1Dos16Mode>\n            <UserProg2Dos16Mode>0</UserProg2Dos16Mode>\n            <nStopU1X>0</nStopU1X>\n            <nStopU2X>0</nStopU2X>\n          </BeforeCompile>\n")
	b.WriteString("          <BeforeMake>\n            <RunUserProg1>0</RunUserProg1>\n            <RunUserProg2>0</RunUserProg2>\n            <UserProg1Name></UserProg1Name>\n            <UserProg2Name></UserProg2Name>\n            <UserProg1Dos16Mode>0</UserProg1Dos16Mode>\n            <UserProg2Dos16Mode>0</UserProg2Dos16Mode>\n            <nStopB1X>0</nStopB1X>\n            <nStopB2X>0</nStopB2X>\n          </BeforeMake>\n")
	b.WriteString("          <AfterMake>\n            <RunUserProg1>0</RunUserProg1>\n            <RunUserProg2>0</RunUserProg2>\n            <UserProg1Name></UserProg1Name>\n            <UserProg2Name></UserProg2Name>\n            <UserProg1Dos16Mode>0</UserProg1Dos16Mode>\n            <UserProg2Dos16Mode>0</UserProg2Dos16Mode>\n            <nStopA1X>0</nStopA1X>\n            <nStopA2X>0</nStopA2X>\n          </AfterMake>\n")
	b.WriteString("          <SelectedForBatchBuild>1</SelectedForBatchBuild>\n          <SVCSIdString></SVCSIdString>\n        </TargetCommonOption>\n")
	b.WriteString("        <CommonProperty>\n          <UseCPPCompiler>0</UseCPPCompiler>\n          <RVCTCodeConst>0</RVCTCodeConst>\n          <RVCTZI>0</RVCTZI>\n          <RVCTOtherData>0</RVCTOtherData>\n          <ModuleSelection>0</ModuleSelection>\n          <IncludeInBuild>1</IncludeInBuild>\n          <AlwaysBuild>0</AlwaysBuild>\n          <GenerateAssemblyFile>0</GenerateAssemblyFile>\n          <AssembleAssemblyFile>0</AssembleAssemblyFile>\n          <PublicsOnly>0</PublicsOnly>\n          <StopOnExitCode>3</StopOnExitCode>\n          <CustomArgument></CustomArgument>\n          <IncludeLibraryModules></IncludeLibraryModules>\n          <ComprImg>0</ComprImg>\n        </CommonProperty>\n")
	b.WriteString("        <DllOption>\n")
	b.WriteString("          <SimDllName>" + xmlEscape(dll) + "</SimDllName>\n")
	b.WriteString("          <SimDllArguments>" + xmlEscape(simArgs) + "</SimDllArguments>\n")
	b.WriteString("          <SimDlgDll>DCM.DLL</SimDlgDll>\n")
	b.WriteString("          <SimDlgDllArguments>" + xmlEscape(dlgArgs) + "</SimDlgDllArguments>\n")
	b.WriteString("          <TargetDllName>" + xmlEscape(dll) + "</TargetDllName>\n")
	b.WriteString("          <TargetDllArguments></TargetDllArguments>\n")
	b.WriteString("          <TargetDlgDll>TCM.DLL</TargetDlgDll>\n")
	b.WriteString("          <TargetDlgDllArguments>" + xmlEscape(dlgArgs) + "</TargetDlgDllArguments>\n")
	b.WriteString("        </DllOption>\n")
	b.WriteString("        <DebugOption>\n          <OPTHX>\n            <HexSelection>1</HexSelection>\n            <HexRangeLowAddress>0</HexRangeLowAddress>\n            <HexRangeHighAddress>0</HexRangeHighAddress>\n            <HexOffset>0</HexOffset>\n            <Oh166RecLen>16</Oh166RecLen>\n          </OPTHX>\n        </DebugOption>\n")
	flashDll := "BIN\\UL2CM3.DLL"
	if isARMv8M {
		flashDll = "BIN\\UL2V8M.DLL"
	}
	b.WriteString("        <Utilities>\n          <Flash1>\n            <UseTargetDll>1</UseTargetDll>\n            <UseExternalTool>0</UseExternalTool>\n            <RunIndependent>0</RunIndependent>\n            <UpdateFlashBeforeDebugging>1</UpdateFlashBeforeDebugging>\n            <Capability>1</Capability>\n            <DriverSelection>4101</DriverSelection>\n          </Flash1>\n          <bUseTDR>1</bUseTDR>\n          <Flash2>" + flashDll + "</Flash2>\n          <Flash3></Flash3>\n          <Flash4></Flash4>\n          <pFcarmOut></pFcarmOut>\n          <pFcarmGrp></pFcarmGrp>\n          <pFcArmRoot></pFcArmRoot>\n          <FcArmLst>0</FcArmLst>\n        </Utilities>\n")
	b.WriteString("        <TargetArmAds>\n          <ArmAdsMisc>\n")
	b.WriteString("            <GenerateListings>0</GenerateListings>\n            <asHll>1</asHll>\n            <asAsm>1</asAsm>\n            <asMacX>1</asMacX>\n            <asSyms>1</asSyms>\n            <asFals>1</asFals>\n            <asDbgD>1</asDbgD>\n            <asForm>1</asForm>\n            <ldLst>0</ldLst>\n            <ldmm>1</ldmm>\n            <ldXref>1</ldXref>\n            <BigEnd>0</BigEnd>\n            <AdsALst>1</AdsALst>\n            <AdsACrf>1</AdsACrf>\n            <AdsANop>0</AdsANop>\n            <AdsANot>0</AdsANot>\n            <AdsLLst>1</AdsLLst>\n            <AdsLmap>1</AdsLmap>\n            <AdsLcgr>1</AdsLcgr>\n            <AdsLsym>1</AdsLsym>\n            <AdsLszi>1</AdsLszi>\n            <AdsLtoi>1</AdsLtoi>\n            <AdsLsun>1</AdsLsun>\n            <AdsLven>1</AdsLven>\n            <AdsLsxf>1</AdsLsxf>\n            <RvctClst>0</RvctClst>\n            <GenPPlst>0</GenPPlst>\n")
	b.WriteString("            <AdsCpuType>\"" + xmlEscape(l.CPUTag) + "\"</AdsCpuType>\n")
	b.WriteString("            <RvctDeviceName></RvctDeviceName>\n            <mOS>0</mOS>\n            <uocRom>0</uocRom>\n            <uocRam>0</uocRam>\n")
	if l.IsCortexM {
		b.WriteString("            <hadIROM>1</hadIROM>\n            <hadIRAM>1</hadIRAM>\n")
	}
	b.WriteString("            <hadXRAM>0</hadXRAM>\n            <uocXRam>0</uocXRam>\n            <RvdsVP>0</RvdsVP>\n            <RvdsMve>0</RvdsMve>\n            <RvdsCdeCp>0</RvdsCdeCp>\n            <nBranchProt>0</nBranchProt>\n            <hadIRAM2>0</hadIRAM2>\n            <hadIROM2>0</hadIROM2>\n")
	b.WriteString("            <StupSel>8</StupSel>\n            <useUlib>1</useUlib>\n            <EndSel>0</EndSel>\n            <uLtcg>0</uLtcg>\n            <nSecure>0</nSecure>\n            <RoSelD>3</RoSelD>\n            <RwSelD>4</RwSelD>\n            <CodeSel>0</CodeSel>\n            <OptFeed>0</OptFeed>\n")
	b.WriteString("            <NoZi1>0</NoZi1>\n            <NoZi2>0</NoZi2>\n            <NoZi3>0</NoZi3>\n            <NoZi4>0</NoZi4>\n            <NoZi5>0</NoZi5>\n            <Ro1Chk>0</Ro1Chk>\n            <Ro2Chk>0</Ro2Chk>\n            <Ro3Chk>0</Ro3Chk>\n            <Ir1Chk>1</Ir1Chk>\n            <Ir2Chk>0</Ir2Chk>\n            <Ra1Chk>0</Ra1Chk>\n            <Ra2Chk>0</Ra2Chk>\n            <Ra3Chk>0</Ra3Chk>\n            <Im1Chk>1</Im1Chk>\n            <Im2Chk>0</Im2Chk>\n")
	if l.IsCortexM {
		b.WriteString(keilOnChipMemoriesXML(l))
	}
	b.WriteString("          </ArmAdsMisc>\n          <Cads>\n            <interw>1</interw>\n")
	b.WriteString(fmt.Sprintf("            <Optim>%d</Optim>\n", optim))
	b.WriteString("            <oTime>0</oTime>\n            <SplitLS>0</SplitLS>\n            <OneElfS>1</OneElfS>\n            <Strict>0</Strict>\n            <EnumInt>0</EnumInt>\n            <PlainCh>0</PlainCh>\n            <Ropi>0</Ropi>\n            <Rwpi>0</Rwpi>\n            <wLevel>1</wLevel>\n            <uThumb>0</uThumb>\n            <uSurpInc>0</uSurpInc>\n            <uC99>1</uC99>\n            <uGnu>0</uGnu>\n            <useXO>0</useXO>\n            <v6Lang>3</v6Lang>\n            <v6LangP>3</v6LangP>\n            <vShortEn>1</vShortEn>\n            <vShortWch>1</vShortWch>\n            <v6Lto>0</v6Lto>\n            <v6WtE>0</v6WtE>\n            <v6Rtti>0</v6Rtti>\n")
	if l.RealSDK {
		b.WriteString("            <uLib>1</uLib>\n")
	}
	b.WriteString("            <VariousControls>\n              <MiscControls>" + xmlEscape(misc) + "</MiscControls>\n")
	b.WriteString("              <Define>" + xmlEscape(defines) + "</Define>\n              <Undefine></Undefine>\n")
	b.WriteString("              <IncludePath>" + xmlEscape(strings.Join(inc, ";")) + "</IncludePath>\n")
	b.WriteString("            </VariousControls>\n          </Cads>\n")
	b.WriteString("          <Aads>\n            <interw>1</interw>\n            <Ropi>0</Ropi>\n            <Rwpi>0</Rwpi>\n            <thumb>0</thumb>\n            <SplitLS>0</SplitLS>\n            <SwStkChk>0</SwStkChk>\n            <NoWarn>0</NoWarn>\n            <uSurpInc>0</uSurpInc>\n            <useXO>0</useXO>\n            <ClangAsOpt>1</ClangAsOpt>\n            <VariousControls>\n              <MiscControls></MiscControls>\n              <Define></Define>\n              <Undefine></Undefine>\n              <IncludePath></IncludePath>\n            </VariousControls>\n          </Aads>\n")
	umf := 1
	useFile := 0
	scatterPath := ""
	if strings.TrimSpace(linkerSCT) != "" {
		// Use the generated scatter file instead of the Target dialog layout.
		// useFile=1 is what actually makes the linker consume <ScatterFile>;
		// leaving it 0 while umfTarg=0 gives the linker no memory layout and
		// produces L6406E "No space in execution regions" for every section.
		umf = 0
		useFile = 1
		scatterPath = keilCompilePath(linkerSCT)
	}
	b.WriteString(fmt.Sprintf("          <LDads>\n            <umfTarg>%d</umfTarg>\n            <Ropi>0</Ropi>\n            <Rwpi>0</Rwpi>\n            <noStLib>0</noStLib>\n            <RepFail>1</RepFail>\n            <useFile>%d</useFile>\n            <TextAddressRange></TextAddressRange>\n            <DataAddressRange></DataAddressRange>\n            <pXoBase></pXoBase>\n", umf, useFile))
	b.WriteString(fmt.Sprintf("            <ScatterFile>%s</ScatterFile>\n", xmlEscape(scatterPath)))
	b.WriteString("            <IncludeLibs></IncludeLibs>\n            <IncludeLibsPath></IncludeLibsPath>\n            <Misc></Misc>\n            <LinkerInputFile></LinkerInputFile>\n            <DisabledWarnings></DisabledWarnings>\n          </LDads>\n")
	b.WriteString("        </TargetArmAds>\n      </TargetOption>\n      <Groups>\n")
	for _, g := range keilProjectGroups(l, startupASM) {
		b.WriteString("        <Group>\n          <GroupName>" + xmlEscape(g.Name) + "</GroupName>\n          <Files>\n")
		for _, f := range g.Files {
			b.WriteString("            <File>\n")
			b.WriteString("              <FileName>" + xmlEscape(f.Name) + "</FileName>\n")
			b.WriteString(fmt.Sprintf("              <FileType>%d</FileType>\n", f.FileType))
			b.WriteString("              <FilePath>" + xmlEscape(f.Path) + "</FilePath>\n")
			b.WriteString("            </File>\n")
		}
		b.WriteString("          </Files>\n        </Group>\n")
	}
	b.WriteString("      </Groups>\n    </Target>\n  </Targets>\n</Project>\n")
	return b.String()
}

func keilUVOptX(p *Project, l platformLayout, startupASM string) string {
	algo := keilFlashAlgorithm(l.Device)
	flashBytes := l.FlashKB * 1024
	if flashBytes <= 0 {
		flashBytes = 0x10000
	}
	flashFlags := ""
	if algo != "" {
		base := strings.TrimSuffix(algo, ".FLM")
		flashFlags = fmt.Sprintf(" -FN1 -FF0%s -FS08000000 -FL0%X -FP0($$Device:%s$Flash\\%s)", base, flashBytes, l.Device, algo)
	}
	stlinkName := "-U-O142 -O2254 -S0 -C0 -N00(\"ARM CoreSight SW-DP\") -D00(2BA01477) -L00(0) -TO18 -TC10000000 -TP21 -TDS8007 -TDT0 -TDC1F -TIEFFFFFFFF -TIP8 -FO7 -FD20000000 -FC800" + flashFlags
	ul2Name := "-S0 -C0 -P0 -FD20000000 -FC1000" + flashFlags
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\" ?>\n")
	b.WriteString("<ProjectOpt xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\" xsi:noNamespaceSchemaLocation=\"project_optx.xsd\">\n")
	b.WriteString("  <SchemaVersion>1.0</SchemaVersion>\n  <Header>### uVision Project, (C) Keil Software</Header>\n")
	b.WriteString("  <Extensions>\n    <cExt>*.c</cExt>\n    <aExt>*.s*; *.src; *.a*</aExt>\n    <oExt>*.obj; *.o</oExt>\n    <lExt>*.lib</lExt>\n    <tExt>*.txt; *.h; *.inc; *.md</tExt>\n    <pExt>*.plm</pExt>\n    <CppX>*.cpp</CppX>\n    <nMigrate>0</nMigrate>\n  </Extensions>\n")
	b.WriteString("  <DaveTm>\n    <dwLowDateTime>0</dwLowDateTime>\n    <dwHighDateTime>0</dwHighDateTime>\n  </DaveTm>\n")
	b.WriteString("  <Target>\n    <TargetName>" + xmlEscape(l.ProjectName) + "</TargetName>\n    <ToolsetNumber>0x4</ToolsetNumber>\n    <ToolsetName>ARM-ADS</ToolsetName>\n    <TargetOption>\n")
	b.WriteString("      <CLKADS>8000000</CLKADS>\n      <OPTTT>\n        <gFlags>1</gFlags>\n        <BeepAtEnd>1</BeepAtEnd>\n        <RunSim>0</RunSim>\n        <RunTarget>1</RunTarget>\n        <RunAbUc>0</RunAbUc>\n      </OPTTT>\n")
	b.WriteString("      <OPTHX>\n        <HexSelection>1</HexSelection>\n        <FlashByte>65535</FlashByte>\n        <HexRangeLowAddress>0</HexRangeLowAddress>\n        <HexRangeHighAddress>0</HexRangeHighAddress>\n        <HexOffset>0</HexOffset>\n      </OPTHX>\n")
	b.WriteString("      <OPTLEX>\n        <PageWidth>79</PageWidth>\n        <PageLength>66</PageLength>\n        <TabStop>8</TabStop>\n        <ListingPath></ListingPath>\n      </OPTLEX>\n")
	b.WriteString("      <ListingPage>\n        <CreateCListing>1</CreateCListing>\n        <CreateAListing>1</CreateAListing>\n        <CreateLListing>1</CreateLListing>\n        <CreateIListing>0</CreateIListing>\n        <AsmCond>1</AsmCond>\n        <AsmSymb>1</AsmSymb>\n        <AsmXref>0</AsmXref>\n        <CCond>1</CCond>\n        <CCode>0</CCode>\n        <CListInc>0</CListInc>\n        <CSymb>0</CSymb>\n        <LinkerCodeListing>0</LinkerCodeListing>\n      </ListingPage>\n")
	b.WriteString("      <OPTXL>\n        <LMap>1</LMap>\n        <LComments>1</LComments>\n        <LGenerateSymbols>1</LGenerateSymbols>\n        <LLibSym>1</LLibSym>\n        <LLines>1</LLines>\n        <LLocSym>1</LLocSym>\n        <LPubSym>1</LPubSym>\n        <LXref>0</LXref>\n        <LExpSel>0</LExpSel>\n      </OPTXL>\n")
	b.WriteString("      <OPTFL>\n        <tvExp>1</tvExp>\n        <tvExpOptDlg>0</tvExpOptDlg>\n        <IsCurrentTarget>1</IsCurrentTarget>\n      </OPTFL>\n      <CpuCode>18</CpuCode>\n")
	b.WriteString("      <DebugOpt>\n        <uSim>0</uSim>\n        <uTrg>1</uTrg>\n        <sLdApp>1</sLdApp>\n        <sGomain>1</sGomain>\n        <sRbreak>1</sRbreak>\n        <sRwatch>1</sRwatch>\n        <sRmem>1</sRmem>\n        <sRfunc>1</sRfunc>\n        <sRbox>1</sRbox>\n        <tLdApp>1</tLdApp>\n        <tGomain>1</tGomain>\n        <tRbreak>1</tRbreak>\n        <tRwatch>1</tRwatch>\n        <tRmem>1</tRmem>\n        <tRfunc>1</tRfunc>\n        <tRbox>1</tRbox>\n        <tRtrace>1</tRtrace>\n        <sRSysVw>1</sRSysVw>\n        <tRSysVw>1</tRSysVw>\n        <sRunDeb>0</sRunDeb>\n        <sLrtime>0</sLrtime>\n        <bEvRecOn>1</bEvRecOn>\n        <bSchkAxf>0</bSchkAxf>\n        <bTchkAxf>0</bTchkAxf>\n        <nTsel>6</nTsel>\n        <sDll></sDll>\n        <sDllPa></sDllPa>\n        <sDlgDll></sDlgDll>\n        <sDlgPa></sDlgPa>\n        <sIfile></sIfile>\n        <tDll></tDll>\n        <tDllPa></tDllPa>\n        <tDlgDll></tDlgDll>\n        <tDlgPa></tDlgPa>\n        <tIfile></tIfile>\n        <pMon>STLink\\ST-LINKIII-KEIL_SWO.dll</pMon>\n      </DebugOpt>\n")
	b.WriteString("      <TargetDriverDllRegistry>\n")
	b.WriteString("        <SetRegEntry>\n          <Number>0</Number>\n          <Key>UL2CM3</Key>\n          <Name>" + xmlAttributeText(ul2Name) + "</Name>\n        </SetRegEntry>\n")
	b.WriteString("        <SetRegEntry>\n          <Number>0</Number>\n          <Key>ST-LINKIII-KEIL_SWO</Key>\n          <Name>" + xmlAttributeText(stlinkName) + "</Name>\n        </SetRegEntry>\n")
	b.WriteString("      </TargetDriverDllRegistry>\n")
	b.WriteString("      <Breakpoint/>\n      <Tracepoint>\n        <THDelay>0</THDelay>\n      </Tracepoint>\n")
	b.WriteString("      <DebugFlag>\n        <trace>0</trace>\n        <periodic>1</periodic>\n        <aLwin>1</aLwin>\n        <aCover>0</aCover>\n        <aSer1>0</aSer1>\n        <aSer2>0</aSer2>\n        <aPa>0</aPa>\n        <viewmode>1</viewmode>\n        <vrSel>0</vrSel>\n        <aSym>0</aSym>\n        <aTbox>0</aTbox>\n        <AscS1>0</AscS1>\n        <AscS2>0</AscS2>\n        <AscS3>0</AscS3>\n        <aSer3>0</aSer3>\n        <eProf>0</eProf>\n        <aLa>0</aLa>\n        <aPa1>0</aPa1>\n        <AscS4>0</AscS4>\n        <aSer4>0</aSer4>\n        <StkLoc>1</StkLoc>\n        <TrcWin>0</TrcWin>\n        <newCpu>0</newCpu>\n        <uProt>0</uProt>\n      </DebugFlag>\n")
	b.WriteString("      <DebugDescription>\n        <Enable>1</Enable>\n        <EnableFlashSeq>1</EnableFlashSeq>\n        <EnableLog>0</EnableLog>\n        <Protocol>2</Protocol>\n        <DbgClock>10000000</DbgClock>\n      </DebugDescription>\n")
	b.WriteString("    </TargetOption>\n  </Target>\n")
	fileNo := 1
	for gi, g := range keilProjectGroups(l, startupASM) {
		b.WriteString("  <Group>\n    <GroupName>" + xmlEscape(g.Name) + "</GroupName>\n    <tvExp>1</tvExp>\n    <tvExpOptDlg>0</tvExpOptDlg>\n    <cbSel>0</cbSel>\n    <RteFlg>0</RteFlg>\n")
		for _, f := range g.Files {
			b.WriteString("    <File>\n")
			b.WriteString(fmt.Sprintf("      <GroupNumber>%d</GroupNumber>\n      <FileNumber>%d</FileNumber>\n      <FileType>%d</FileType>\n", gi+1, fileNo, f.FileType))
			b.WriteString("      <tvExp>0</tvExp>\n      <tvExpOptDlg>0</tvExpOptDlg>\n      <bDave2>0</bDave2>\n")
			b.WriteString("      <PathWithFileName>" + xmlEscape(strings.ReplaceAll(f.Path, "\\", "/")) + "</PathWithFileName>\n")
			b.WriteString("      <FilenameWithoutPath>" + xmlEscape(f.Name) + "</FilenameWithoutPath>\n")
			b.WriteString("      <RteFlg>0</RteFlg>\n      <bShared>0</bShared>\n    </File>\n")
			fileNo++
		}
		b.WriteString("  </Group>\n")
	}
	b.WriteString("</ProjectOpt>\n")
	return b.String()
}

// armcc5EscapeNonASCIILiterals rewrites UTF-8 bytes inside C string and
// character literals as octal escapes. Arm Compiler 5 does not accept
// multibyte characters in literals (warning #870-D and cascading syntax
// errors), while the octal escapes preserve the exact UTF-8 byte sequence at
// runtime. Comments are left untouched.
func armcc5EscapeNonASCIILiterals(src string) string {
	if !strings.ContainsFunc(src, func(r rune) bool { return r > 0x7f }) {
		return src
	}
	var b strings.Builder
	b.Grow(len(src) + 64)
	n := len(src)
	for i := 0; i < n; {
		c := src[i]
		if c == '/' && i+1 < n && src[i+1] == '/' {
			j := i + 2
			for j < n && src[j] != '\n' {
				j++
			}
			b.WriteString(src[i:j])
			i = j
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			j := i + 2
			for j+1 < n && !(src[j] == '*' && src[j+1] == '/') {
				j++
			}
			if j+1 < n {
				j += 2
			} else {
				j = n
			}
			b.WriteString(src[i:j])
			i = j
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			b.WriteByte(c)
			i++
			for i < n {
				ch := src[i]
				if ch == '\\' && i+1 < n {
					b.WriteByte(ch)
					b.WriteByte(src[i+1])
					i += 2
					continue
				}
				if ch == quote {
					b.WriteByte(ch)
					i++
					break
				}
				if ch >= 0x80 {
					const digits = "01234567"
					b.WriteByte('\\')
					b.WriteByte(digits[(ch>>6)&7])
					b.WriteByte(digits[(ch>>3)&7])
					b.WriteByte(digits[ch&7])
					i++
					continue
				}
				if ch == '\n' {
					b.WriteByte(ch)
					i++
					break
				}
				b.WriteByte(ch)
				i++
			}
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

// armcc5EscapeGeneratedSources converts non-ASCII string literals in the
// generated C sources written for an armcc5 Keil project.
func armcc5EscapeGeneratedSources(gen *GeneratedProject) {
	if gen == nil {
		return
	}
	for i := range gen.Files {
		p := strings.ReplaceAll(gen.Files[i].Path, "\\", "/")
		low := strings.ToLower(p)
		if strings.HasPrefix(low, "drivers/") {
			continue
		}
		if !strings.HasSuffix(low, ".c") && !strings.HasSuffix(low, ".h") {
			continue
		}
		gen.Files[i].Content = armcc5EscapeNonASCIILiterals(gen.Files[i].Content)
	}
}
