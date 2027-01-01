package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestProjectFileRoundTripAndVersioning(t *testing.T) {
	p := NewDemoProject()
	p.Name = "版本测试"
	p.BusinessCode = "static int helper_value = 42;\n"
	p.Settings.OptLevel = "-O2"
	raw, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(raw), TileMCUFileFormat) {
		t.Fatalf("wrapper format marker missing")
	}
	got, err := DecodeProjectFile(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Name != p.Name || got.Chip != p.Chip || got.Settings.OptLevel != "-O2" {
		t.Fatalf("roundtrip mismatch: %+v", got)
	}
	if len(got.Routines) != len(p.Routines) || got.TotalBlocks() != p.TotalBlocks() {
		t.Fatalf("routine/block count mismatch: %d/%d", len(got.Routines), got.TotalBlocks())
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "demo.tilemcu")
	if _, changed, err := SaveProjectFile(path, p); err != nil || !changed {
		t.Fatalf("first save: changed=%v err=%v", changed, err)
	}
	// Saving identical content should be a no-op without snapshot.
	if snap, changed, err := SaveProjectFile(path, p); err != nil || changed || snap != "" {
		t.Fatalf("identical save should not change: snap=%q changed=%v err=%v", snap, changed, err)
	}
	// Modify and save -> previous content archived.
	p2 := p.DeepCopy()
	p2.BusinessCode = "static int helper_value = 99;\n"
	snap, changed, err := SaveProjectFile(path, p2)
	if err != nil || !changed || snap == "" {
		t.Fatalf("second save should create snapshot: snap=%q changed=%v err=%v", snap, changed, err)
	}
	versions := ListProjectVersions(path)
	if len(versions) != 1 {
		t.Fatalf("want 1 version, got %d", len(versions))
	}
	old, err := OpenProjectFile(versions[0].Path)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	if old.BusinessCode != p.BusinessCode {
		t.Fatalf("snapshot content mismatch: %q", old.BusinessCode)
	}
	// Manual backup + pruning cap.
	for i := 0; i < maxProjectVersionNum+3; i++ {
		if _, err := BackupProjectVersion(path, p2); err != nil {
			t.Fatalf("backup %d: %v", i, err)
		}
	}
	if got := len(ListProjectVersions(path)); got != maxProjectVersionNum {
		t.Fatalf("version prune: want %d, got %d", maxProjectVersionNum, got)
	}
	// Extension is appended when omitted.
	noExt := filepath.Join(dir, "noext")
	if got := EnsureTileMCUExtension(noExt); got != noExt+".tilemcu" {
		t.Fatalf("extension: %s", got)
	}
	// Corrupt file should error, not panic.
	if _, err := DecodeProjectFile([]byte("{not json")); err == nil {
		t.Fatalf("expected error for corrupt file")
	}
}

func TestTemplatesGenerateAndCompile(t *testing.T) {
	hostGCC := findCompiler("gcc")
	for _, tpl := range ListProjectTemplates() {
		tpl := tpl
		t.Run(tpl.ID, func(t *testing.T) {
			p := tpl.Build()
			if p == nil || p.Main() == nil {
				t.Fatalf("template returned empty project")
			}
			gp := GenerateProject(p)
			for _, f := range gp.Files {
				if strings.Contains(f.Content, "/*@tile:") {
					t.Fatalf("%s leaks hidden tile marker", f.Path)
				}
			}
			if tpl.ID != "blank" && p.TotalBlocks() == 0 {
				t.Fatalf("template should contain blocks")
			}
			if hostGCC == nil {
				return
			}
			res := CompileProject(p, "gcc")
			if res == nil || !res.OK {
				t.Fatalf("template failed syntax check: %+v", res)
			}
		})
	}
}

func TestChipGD32AndClassicESP32(t *testing.T) {
	cases := map[string]string{
		"GD32F103C8T6":                "GD32F103C8T6",
		"gd32f303cct6":                "GD32F303CCT6",
		"GD32F407VET6 board":          "GD32F407VET6",
		"ESP32-WROOM-32 module":       "ESP32",
		"ESP32 classic devkit":        "ESP32",
		"ESP32-S3 devkit":             "ESP32-S3",
		"ESP32-C3 supermini":          "ESP32-C3",
		"ESP32-C6 devkit":             "ESP32-C6",
		"stm32f103c8t6 bluepill":      DefaultChipName,
		"unrelated text no chip here": "",
	}
	for text, want := range cases {
		got := DetectChipFromText(text)
		gotName := ""
		if got != nil {
			gotName = got.Name
		}
		if gotName != want {
			t.Errorf("DetectChipFromText(%q)=%q, want %q", text, gotName, want)
		}
	}
}

func TestParseKeilProjectConfigAndImport(t *testing.T) {
	uv := `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>
<Project xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <Targets>
    <Target>
      <TargetName>DemoFw</TargetName>
      <ToolsetName>ARM-ADS</ToolsetName>
      <pCCUsed>5060422::V5.06 update 4 (build 422)::ARMCC</pCCUsed>
      <TargetOption>
        <TargetCommonOption>
          <Device>STM32F103C8</Device>
          <Vendor>STMicroelectronics</Vendor>
          <Cpu>IRAM(0x20000000,0x5000) IROM(0x08000000,0x10000) CPUTYPE("Cortex-M3")</Cpu>
        </TargetCommonOption>
        <TargetArmAds>
          <Cads>
            <Optim>1</Optim>
            <uC99>0</uC99>
            <VariousControls>
              <Define>STM32F10X_MD,USE_STDPERIPH_DRIVER</Define>
              <IncludePath>..\USER;..\CORE;Drivers\Inc</IncludePath>
            </VariousControls>
          </Cads>
          <LDads>
            <ScatterFile>..\demo.sct</ScatterFile>
          </LDads>
        </TargetArmAds>
      </TargetOption>
    </Target>
  </Targets>
</Project>`
	files := map[string]string{
		"MDKProject/Demo.uvprojx": uv,
		"demo.sct":                "LR_IROM1 0x08000000 0x10000 { }",
		"USER/main.c":             "int main(void) { return 0; }\n",
	}
	cfg := ParseKeilProjectConfig(files)
	if !cfg.Found {
		t.Fatalf("keil config not parsed")
	}
	if cfg.TargetName != "DemoFw" || cfg.Device != "STM32F103C8" {
		t.Fatalf("target/device mismatch: %+v", cfg)
	}
	if cfg.Toolchain != "armcc5" {
		t.Fatalf("toolchain: want armcc5, got %s", cfg.Toolchain)
	}
	if cfg.OptLevel != "-O0" || cfg.CStandard != "c11" {
		t.Fatalf("flags mismatch: %+v", cfg)
	}
	if len(cfg.Defines) != 2 || cfg.Defines[0] != "STM32F10X_MD" {
		t.Fatalf("defines: %+v", cfg.Defines)
	}
	wantInc := map[string]bool{"USER": true, "CORE": true, "Drivers/Inc": true}
	for _, p := range cfg.IncludePaths {
		delete(wantInc, p)
	}
	if len(wantInc) > 0 {
		t.Fatalf("include paths missing: %v (got %v)", wantInc, cfg.IncludePaths)
	}
	if cfg.ScatterFile != "demo.sct" {
		t.Fatalf("scatter: got %q", cfg.ScatterFile)
	}
	if chip := KeilDeviceToChip(cfg.Device); chip == nil || chip.Name != DefaultChipName {
		t.Fatalf("device mapping failed: %+v", chip)
	}

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "MDKProject"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "USER"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "MDKProject", "Demo.uvprojx"), []byte(uv), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "USER", "main.c"), []byte("int main(void) { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	proj, report, err := ImportProjectFromFolder(dir)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if proj.Settings.Toolchain != "armcc5" || proj.Settings.OptLevel != "-O0" {
		t.Fatalf("imported settings mismatch: %+v", proj.Settings)
	}
	if proj.Settings.TargetPlatform != "keil" {
		t.Fatalf("keil import should select keil export target, got %q", proj.Settings.TargetPlatform)
	}
	if proj.Chip != DefaultChipName {
		t.Fatalf("imported chip mismatch: %s", proj.Chip)
	}
	found := false
	for _, d := range proj.Settings.Defines {
		if d == "USE_STDPERIPH_DRIVER" {
			found = true
		}
	}
	if !found {
		t.Fatalf("imported defines missing USE_STDPERIPH_DRIVER: %v", proj.Settings.Defines)
	}
	joinedNotes := strings.Join(report.Notes, " | ")
	if !strings.Contains(joinedNotes, "已读取 Keil 工程配置") {
		t.Fatalf("import notes should mention Keil config: %s", joinedNotes)
	}
}

func TestCMakeConfigParsing(t *testing.T) {
	files := map[string]string{
		"CMakeLists.txt": `cmake_minimum_required(VERSION 3.16)
project(fw C)
set(CMAKE_C_STANDARD 99)
add_definitions(-DUSE_HAL_DRIVER -DSTM32F103xB)
include_directories(USER CORE/Inc)
target_compile_options(fw PRIVATE -mcpu=cortex-m3 -Wall)
set(CMAKE_EXE_LINKER_FLAGS "-T${CMAKE_CURRENT_SOURCE_DIR}/linker.ld")
`,
		"linker.ld": "MEMORY { FLASH (rx) : ORIGIN = 0x08000000, LENGTH = 64K }",
	}
	cfg := ParseCMakeProjectConfig(files)
	if !cfg.Found {
		t.Fatalf("cmake config not found")
	}
	if cfg.CStandard != "c99" || cfg.Toolchain != "gnu" {
		t.Fatalf("cmake flags mismatch: %+v", cfg)
	}
	if len(cfg.Defines) != 2 || len(cfg.IncludePaths) != 2 {
		t.Fatalf("cmake defines/includes mismatch: %+v", cfg)
	}
	if cfg.LinkerScript != "linker.ld" {
		t.Fatalf("cmake linker: got %q", cfg.LinkerScript)
	}
	cmProj := NewProject("cmake-fw", "STM32F103C8T6")
	ApplyCMakeConfigToProject(cmProj, cfg)
	if cmProj.Settings.TargetPlatform != "cmake" || cmProj.Settings.CStandard != "c99" {
		t.Fatalf("cmake settings not applied: %+v", cmProj.Settings)
	}
}

func TestExportOnlySelectedTargetPreservesOldFiles(t *testing.T) {
	dir := t.TempDir()
	p := NewDemoProject()
	p.Settings.TargetPlatform = "keil"
	res, err := ExportProject(p, dir)
	if err != nil {
		t.Fatalf("keil export: %v", err)
	}
	if res.Target != "keil" {
		t.Fatalf("target=%q", res.Target)
	}
	for _, want := range []string{"MDK-ARM/blink-demo.uvprojx", "Core/Linker/generated_flash.sct", "Core/Startup/arm/startup_stm32f103xb.s", "Drivers/STM32F1xx_HAL_Driver/Inc/stm32f1xx_hal.h", ".tilemcu-export.json"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(want))); err != nil {
			t.Fatalf("keil export missing %s: %v", want, err)
		}
	}
	for _, unwanted := range []string{"CMakeLists.txt", "Makefile", "Core/Startup/gcc/startup_stm32f103xb.s", "Core/Linker/generated_flash.ld"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(unwanted))); !os.IsNotExist(err) {
			t.Fatalf("keil export should not write %s", unwanted)
		}
	}
	uv, _ := os.ReadFile(filepath.Join(dir, "MDK-ARM", "blink-demo.uvprojx"))
	if !strings.Contains(string(uv), "<umfTarg>0</umfTarg>") || !strings.Contains(string(uv), "<OnChipMemories>") {
		t.Fatalf("keil project missing scatter/memory config:\n%s", uv)
	}

	// Switch target to CMake and re-export into the same directory; old Keil
	// artifacts must be preserved for comparison/testing, while CMake files are
	// written and no Makefile should appear.
	p.Settings.TargetPlatform = "cmake"
	res, err = ExportProject(p, dir)
	if err != nil {
		t.Fatalf("cmake export: %v", err)
	}
	if res.Target != "cmake" {
		t.Fatalf("target=%q", res.Target)
	}
	for _, want := range []string{"CMakeLists.txt", "cmake/arm-none-eabi-gcc.cmake", "Core/Startup/gcc/startup_stm32f103xb.s", "Core/Linker/STM32F103XB_FLASH.ld"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(want))); err != nil {
			t.Fatalf("cmake export missing %s: %v", want, err)
		}
	}
	for _, preserved := range []string{"MDK-ARM/blink-demo.uvprojx", "Core/Startup/arm/startup_stm32f103xb.s", "Core/Linker/generated_flash.sct"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(preserved))); err != nil {
			t.Fatalf("old Keil file should be preserved after target switch: %s (%v)", preserved, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Makefile")); !os.IsNotExist(err) {
		t.Fatalf("CMake export should not create Makefile")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, ".tilemcu-export.json"))
	if err != nil || !strings.Contains(string(manifest), `"target": "cmake"`) {
		t.Fatalf("manifest not updated: %v %s", err, manifest)
	}
}

func TestHALReversePatterns(t *testing.T) {
	proj := NewProject("reverse-hal", "STM32F103C8T6")
	r := proj.Main()
	body := `HAL_GPIO_WritePin(GPIOA, GPIO_PIN_5, GPIO_PIN_SET);
HAL_GPIO_TogglePin(GPIOC, GPIO_PIN_13);
HAL_UART_Transmit(&huart1, (uint8_t *)"hello", 5, 100);
GPIO_InitTypeDef GPIO_InitStruct = {0};
GPIO_InitStruct.Pin = GPIO_PIN_5;
GPIO_InitStruct.Mode = GPIO_MODE_OUTPUT_PP;
GPIO_InitStruct.Pull = GPIO_NOPULL;
GPIO_InitStruct.Speed = GPIO_SPEED_FREQ_LOW;
HAL_GPIO_Init(GPIOA, &GPIO_InitStruct);
GPIO_InitTypeDef GPIO_InitStruct2 = {0};
GPIO_InitStruct2.Pin = GPIO_PIN_0 | GPIO_PIN_1;
GPIO_InitStruct2.Mode = GPIO_MODE_INPUT;
GPIO_InitStruct2.Pull = GPIO_PULLUP;
HAL_GPIO_Init(GPIOB, &GPIO_InitStruct2);
`
	stats := ParseImportedBody(proj, r, body, map[string]string{})
	byType := map[string][]*Block{}
	for _, b := range r.Blocks {
		byType[b.Type] = append(byType[b.Type], b)
	}
	if len(byType["gpio.write"]) != 1 || byType["gpio.write"][0].Params["pin"] != "PA5" || byType["gpio.write"][0].Params["level"] != "高电平" {
		t.Fatalf("HAL_GPIO_WritePin not matched: %+v", byType["gpio.write"])
	}
	if len(byType["gpio.toggle"]) != 1 || byType["gpio.toggle"][0].Params["pin"] != "PC13" {
		t.Fatalf("HAL_GPIO_TogglePin not matched: %+v", byType["gpio.toggle"])
	}
	if len(byType["uart.send"]) != 1 || byType["uart.send"][0].Params["instance"] != "USART1" || byType["uart.send"][0].Params["data"] != "hello" {
		t.Fatalf("HAL_UART_Transmit not matched: %+v", byType["uart.send"])
	}
	if len(byType["gpio.init"]) != 1 || byType["gpio.init"][0].Params["pin"] != "PA5" || byType["gpio.init"][0].Params["mode"] != "推挽输出" {
		t.Fatalf("HAL_GPIO_Init pattern not matched: %+v", byType["gpio.init"])
	}
	if stats.Matched != 4 {
		t.Fatalf("matched=%d, want 4", stats.Matched)
	}
	if stats.Fallback == 0 {
		t.Fatalf("ambiguous multi-pin init must fall back to native code")
	}
	for _, b := range r.Blocks {
		if b.Type == "gpio.init" && b.Params["pin"] == "PB0" {
			t.Fatalf("multi-pin init must not be partially converted")
		}
	}
}

func TestCompileProjectMapsErrorToBlock(t *testing.T) {
	if findCompiler("gcc") == nil {
		t.Skip("host gcc not available")
	}
	// Clean project passes.
	demo := NewDemoProject()
	res := CompileProject(demo, "gcc")
	if res == nil {
		t.Fatalf("nil result")
	}
	if !res.OK {
		t.Fatalf("demo should pass gcc syntax check: %+v", res)
	}
	for _, d := range res.Diagnostics {
		if d.Severity == "error" {
			t.Fatalf("unexpected error diagnostic: %+v", d)
		}
	}

	// Broken native block maps back to its block.
	p := NewProject("broken", "STM32F103C8T6")
	main := p.Main()
	bad := p.AddBlock(main, "code.raw", 100, 100)
	bad.Label = "故意写错的代码块"
	bad.Params["code"] = "int broken = ;"
	res = CompileProject(p, "gcc")
	if res == nil {
		t.Fatalf("nil result")
	}
	if res.OK || res.Errors == 0 {
		t.Fatalf("broken project should fail: %+v", res)
	}
	mapped := false
	for _, d := range res.Diagnostics {
		if d.Severity == "error" && d.Mapped && d.BlockID == bad.ID && d.RoutineID == main.ID {
			mapped = true
		}
	}
	if !mapped {
		t.Fatalf("error not mapped to block %s: %+v\noutput:\n%s", bad.ID, res.Diagnostics, res.Output)
	}
}

func TestRememberedExportDir(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	if err := SaveRememberedExportDir("", "mq2_co2_monitor", `D:\out\mq2`); err != nil {
		t.Fatalf("save remembered dir: %v", err)
	}
	if got := LoadRememberedExportDir("", "mq2_co2_monitor"); got != `D:\out\mq2` {
		t.Fatalf("remembered dir=%q", got)
	}
	if err := SaveRememberedExportDir(`D:\proj\a.tilemcu`, "a", `D:\out\a`); err != nil {
		t.Fatalf("save path dir: %v", err)
	}
	if got := LoadRememberedExportDir(`D:\proj\a.tilemcu`, "ignored-name"); got != `D:\out\a` {
		t.Fatalf("remembered path dir=%q", got)
	}
}

func TestExportKeilBuildsWithUV4IfAvailable(t *testing.T) {
	candidates := []string{
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Keil_v5", "UV4", "UV4.exe"),
		`C:\Keil_v5\UV4\UV4.exe`,
		`D:\Keil_v5\UV4\UV4.exe`,
	}
	uv := ""
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			uv = c
			break
		}
	}
	if uv == "" {
		t.Skip("Keil UV4 not installed")
	}
	dir := t.TempDir()
	p := NewDemoProject()
	p.Settings.TargetPlatform = "keil"
	if _, err := ExportProject(p, dir); err != nil {
		t.Fatalf("export: %v", err)
	}
	uvproj := filepath.Join(dir, "MDK-ARM", sanitizeFileBase(p.Name)+".uvprojx")
	logPath := filepath.Join(dir, "keil_build.log")
	cmd := exec.Command(uv, "-b", uvproj, "-j0", "-o", logPath)
	_ = cmd.Run() // exit code 1 means warnings only; inspect the log below
	logRaw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read UV4 log: %v", err)
	}
	log := string(logRaw)
	if !strings.Contains(log, "0 Error(s)") || strings.Contains(log, "Error:") || strings.Contains(log, "Target not created") {
		t.Fatalf("Keil UV4 build failed:\n%s", log)
	}
	if !strings.Contains(log, "Program Size:") {
		t.Fatalf("Keil UV4 build did not produce an image:\n%s", log)
	}
}

func TestCallAIChatDisablesThinking(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if v, ok := body["enable_thinking"].(bool); !ok || v {
			t.Errorf("first attempt should send enable_thinking=false, got %#v", body["enable_thinking"])
		}
		kw, _ := body["chat_template_kwargs"].(map[string]any)
		if v, ok := kw["enable_thinking"].(bool); !ok || v {
			t.Errorf("first attempt should send chat_template_kwargs.enable_thinking=false, got %#v", body["chat_template_kwargs"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{\"name\":\"ok\"}"}}]}`))
	}))
	defer server.Close()
	cfg := AIConfig{Endpoint: server.URL, APIKey: "test-key", Model: "test-model"}
	content, err := callAIChat(context.Background(), cfg, []map[string]string{{"role": "user", "content": "hi"}})
	if err != nil {
		t.Fatalf("callAIChat: %v", err)
	}
	if content != `{"name":"ok"}` || atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("unexpected content=%q calls=%d", content, calls)
	}
}

func TestCallAIChatFallsBackForStrictProvider(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		raw := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(raw)
		body := string(raw)
		if strings.Contains(body, "enable_thinking") || strings.Contains(body, "chat_template_kwargs") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Unrecognized request argument supplied: enable_thinking"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"fallback-ok"}}]}`))
	}))
	defer server.Close()
	cfg := AIConfig{Endpoint: server.URL, APIKey: "test-key", Model: "strict-model"}
	content, err := callAIChat(context.Background(), cfg, []map[string]string{{"role": "user", "content": "hi"}})
	if err != nil {
		t.Fatalf("callAIChat fallback: %v", err)
	}
	if content != "fallback-ok" || atomic.LoadInt32(&calls) != 3 {
		t.Fatalf("unexpected content=%q calls=%d", content, calls)
	}
}

func TestFormatAIRequestErrorTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 1)
	defer cancel()
	<-ctx.Done()
	err := formatAIRequestError(ctx, ctx.Err())
	if err == nil || !strings.Contains(err.Error(), "超时") || !strings.Contains(err.Error(), "关闭思考模式") {
		t.Fatalf("unexpected timeout message: %v", err)
	}
}

func TestArmCompilersIfAvailable(t *testing.T) {
	if !hasLocalSDKPack("stm32f1-hal") {
		t.Skip("local stm32f1-hal SDK pack is not installed")
	}
	t.Setenv("TILEMCU_FIRMWARE_DIR", t.TempDir())
	demo := NewDemoProject()
	for _, key := range []string{"armclang", "arm-none-eabi-gcc"} {
		if findCompiler(key) == nil {
			continue
		}
		res := CompileProject(demo, key)
		if res == nil || res.Compiler == "" {
			t.Fatalf("%s: empty result", key)
		}
		if !res.OK {
			t.Fatalf("%s failed on demo: %+v\noutput:\n%s\ncmd: %s", key, res, res.Output, res.Command)
		}
	}
}
