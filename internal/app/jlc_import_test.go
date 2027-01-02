//go:build !js

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var jlcTestProjectDir = testDataPath("jlc-eda/Demo")

func TestJLCEDAImportDemoRealCompile(t *testing.T) {
	root := jlcTestProjectDir
	arm := filepath.Join(os.Getenv("TILEMCU_ARM_TOOLCHAIN"), "bin", "arm-none-eabi-gcc.exe")
	makeTool := findMakeTool()
	if _, err := os.Stat(root); err != nil {
		t.Skip("Demo 示例工程不存在")
	}
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	proj, _, err := ImportJLCEDAProjectFromFolder(root)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	proj.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(proj)
	if !gen.RealSDK {
		t.Fatalf("expected real SDK project, warnings=%v", gen.Warnings)
	}
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gen)
	env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd := exec.Command(makeTool, "-j4")
	cmd.Dir = dir
	cmd.Env = env
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("real export build failed: %v\n%s", err, string(dump))
	}
}

func TestJLCEDAImportDemoProject(t *testing.T) {
	root := jlcTestProjectDir
	if _, err := os.Stat(root); err != nil {
		t.Skip("Demo 示例工程不存在，跳过真实工程回归")
	}
	proj, report, err := ImportJLCEDAProjectFromFolder(root)
	if err != nil {
		t.Fatalf("ImportJLCEDAProjectFromFolder: %v", err)
	}
	if report == nil || report.Mode != "嘉立创EDA工程" {
		t.Fatalf("unexpected report: %+v", report)
	}
	if proj.Chip != "STM32F103C8T6" {
		t.Fatalf("chip = %q, want STM32F103C8T6", proj.Chip)
	}
	if len(proj.ImportNotes) == 0 || !strings.Contains(strings.Join(proj.ImportNotes, " "), "STM32F103C8T6") {
		t.Fatalf("import notes missing MCU detection: %v", proj.ImportNotes)
	}
	main := proj.Main()
	if main == nil || len(main.Blocks) == 0 {
		t.Fatal("no generated blocks")
	}
	got := map[string]string{}
	for _, b := range main.Blocks {
		t.Logf("block %s %q params=%v", b.Type, b.Label, b.Params)
		if b.Type == "component.init" {
			got[b.Params["component"]+":"+b.Params["pin"]] = b.Params["model"]
		}
	}
	want := map[string]string{
		"dht:PA0":     "DHT11",
		"mq_gas:PA1":  "MQ-7",
		"mq_gas:PA4":  "MQ-135",
		"mq_gas:PA5":  "MQ-2",
		"flame:PA6":   "YG1006",
		"pir:PB0":     "HC-SR501",
		"buzzer:PB12": "有源蜂鸣器",
		"relay:PB9":   "继电器模块",
		"relay:PB11":  "继电器模块",
	}
	for key, model := range want {
		if got[key] != model {
			t.Errorf("missing init %s=%s, got=%v", key, model, got)
		}
	}
	// UART2 必须按 ESP 的 RXD/TXD 反查为 PA2=TX / PA3=RX。
	foundUART2 := false
	foundOLED := false
	keyCount := 0
	for _, b := range main.Blocks {
		switch b.Type {
		case "uart.init":
			if b.Params["instance"] == "USART2" {
				foundUART2 = true
				if b.Params["tx"] != "PA2" || b.Params["rx"] != "PA3" {
					t.Errorf("USART2 pins = tx %s rx %s, want PA2/PA3", b.Params["tx"], b.Params["rx"])
				}
			}
		case "oled.init":
			foundOLED = true
			if b.Params["scl"] != "PB6" || b.Params["sda"] != "PB7" {
				t.Errorf("OLED pins = scl %s sda %s", b.Params["scl"], b.Params["sda"])
			}
		case "key.init":
			keyCount++
		}
	}
	if !foundUART2 {
		t.Error("missing USART2 init for ESP8266 module")
	}
	if !foundOLED {
		t.Error("missing OLED init")
	}
	if keyCount != 4 {
		t.Errorf("key.init count = %d, want 4 (K1-K4)", keyCount)
	}
	for _, issue := range ValidateProject(proj) {
		if issue.Severity == "error" {
			t.Errorf("generated project validation error: %s", issue.Message)
		}
	}
	gp := GenerateProject(proj)
	foundMain := false
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" {
			foundMain = true
			for _, want := range []string{
				`tile_uart_init("USART2"`,
				`"PA2", "PA3"`,
				`oled_set_pins("PB6", "PB7"`,
				`tile_component_init_model(`,
				`"DHT11", "PA0", "GPIO"`,
				`"MQ-7", "PA1", "ADC1"`,
				`"MQ-135", "PA4", "ADC1"`,
				`"MQ-2", "PA5", "ADC1"`,
				`"YG1006", "PA6", "ADC1"`,
				`"HC-SR501", "PB0", "GPIO"`,
				`tile_key_init(0, "PA8"`,
				`while (1)`,
			} {
				if !strings.Contains(f.Content, want) {
					t.Errorf("generated main.c missing %q", want)
				}
			}
		}
	}
	if !foundMain {
		t.Fatal("generated project missing Core/Src/main.c")
	}
}
