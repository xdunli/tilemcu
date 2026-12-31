package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func loraCADTemplateText(t *testing.T) string {
	t.Helper()
	tpl := TemplateByID("lora-cad-wakeup")
	if tpl == nil {
		t.Fatal("missing lora-cad-wakeup template")
	}
	p := tpl.Build()
	if p == nil {
		t.Fatal("template build returned nil")
	}
	gp := GenerateProject(p)
	if len(gp.Warnings) > 0 {
		for _, w := range gp.Warnings {
			if strings.Contains(w, "未知") || strings.Contains(w, "不支持") {
				t.Fatalf("unexpected codegen warning: %s", w)
			}
		}
	}
	var all strings.Builder
	for _, f := range gp.Files {
		all.WriteString(f.Path)
		all.WriteByte('\n')
		all.WriteString(f.Content)
		all.WriteByte('\n')
	}
	return all.String()
}

func TestLoRaCADTemplateAndCodegen(t *testing.T) {
	if BlockDefByType("lora.cad") == nil {
		t.Fatal("lora.cad block is not registered")
	}
	tpl := TemplateByID("lora-cad-wakeup")
	if tpl == nil {
		t.Fatal("missing LoRa CAD template")
	}
	p := tpl.Build()
	var cadBlocks int
	for _, b := range p.Main().Blocks {
		if b.Type == "lora.cad" {
			cadBlocks++
			if b.Params["module"] != "Ra-01SC" {
				t.Fatalf("CAD block module=%q want Ra-01SC", b.Params["module"])
			}
		}
	}
	if cadBlocks != 1 {
		t.Fatalf("template CAD blocks=%d want 1", cadBlocks)
	}
	all := loraCADTemplateText(t)
	prefix := ModulePrefix(*ModuleByName("Ra-01SC"))
	for _, want := range []string{
		"lora_cad_detected = " + prefix + "_LoRaCAD(20);",
		"static int " + prefix + "_LoRaCAD(int timeout_ms)",
		prefix + "_LoRaCAD",
		"SetCad",
		prefix + "_LoraConfig(470.5f,",
		prefix + "_LoraStartReceive(1000)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("generated LoRa CAD template missing %q", want)
		}
	}
	if !strings.Contains(all, "0x88") {
		t.Errorf("LLCC68/SX126x CAD driver missing SetCad opcode 0x88")
	}
	if strings.Contains(all, "%!") {
		t.Errorf("generated C contains fmt artifacts (missing/wrong printf args)")
	}
}

func TestLoRaCADTemplateHostCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	tpl := TemplateByID("lora-cad-wakeup")
	if tpl == nil {
		t.Fatal("missing LoRa CAD template")
	}
	gp := GenerateProject(tpl.Build())
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "lora_cad_sim.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		msg := string(dump)
		if len(msg) > 6000 {
			msg = msg[:6000]
		}
		t.Fatalf("LoRa CAD template host compile failed: %v\n%s", err, msg)
	}
}

func TestAICADChipPromptAndAlias(t *testing.T) {
	p := NewProject("cad-test", "STM32F103C8T6")
	msgs := AIChatBuildRequestMessages(p, AIChatMeta{})
	if len(msgs) == 0 || msgs[0]["role"] != "system" {
		t.Fatalf("unexpected AI messages: %+v", msgs)
	}
	sys := msgs[0]["content"]
	for _, want := range []string{"lora.cad", "信道活动检测", "RA-01SC", "410–525MHz", "470.5MHz"} {
		if !strings.Contains(sys, want) {
			t.Errorf("AI system prompt missing CAD guidance %q", want)
		}
	}
	if got := resolveAIModuleHint("安信可 RA-01SC 模组", "lora"); got != "Ra-01SC" {
		t.Fatalf("resolveAIModuleHint(Ra-01SC)=%q want Ra-01SC", got)
	}
	raw := `{"reply":"已生成 Ra-01SC CAD 低功耗唤醒例程。","proposal":{"title":"替换工程：LoRa CAD 无线唤醒","summary":"芯片：STM32F103C8T6\n模组：Ra-01SC\n低功耗信道活动检测","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"lora-cad-wakeup","chip":"STM32F103C8T6","blocks":[{"type":"module.init","label":"Ra-01SC 初始化","params":{"module":"Ra-01SC","spi":"SPI1","cs":"PA4","irq":"PB0","rst_n":"PB1","sck":"PA5","mosi":"PA7","miso":"PA6"}},{"type":"lora.config","label":"LoRa 参数配置","params":{"module":"Ra-01SC","frequency":470.5,"bandwidth":125,"sf":9,"cr":"4/7","power":17,"sync":"0x12","crc":"开启","preamble":8}},{"type":"lora.channel_activity","label":"CAD 信道活动检测","params":{"module":"Ra-01SC","timeout_ms":20,"result_var":"lora_cad_detected"}}],"edges":[[0,1,"out","in"],[1,2,"out","in"]]}]}}`
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if !res.ProjectChanged {
		if res.Card == nil || !strings.Contains(res.Reply+res.Summary, "LoRa CAD") {
			t.Fatalf("CAD proposal did not open confirmation card: %+v", res)
		}
		res = AIChatChooseWithLLM(context.Background(), p, "__confirm__", AIConfig{}, AIChatMeta{}, nil)
	}
	if !res.ProjectChanged {
		t.Fatalf("CAD proposal did not change project: %+v", res)
	}
	var cad *Block
	for _, b := range p.Main().Blocks {
		if b.Type == "lora.cad" {
			cad = b
		}
	}
	if cad == nil {
		t.Fatalf("lora.channel_activity alias was not mapped to lora.cad; blocks=%v", p.Main().Blocks)
	}
	if cad.Params["result_var"] != "lora_cad_detected" {
		t.Fatalf("CAD result_var=%q", cad.Params["result_var"])
	}
	if strings.Contains(res.Reply+res.Summary, "不支持的块类型") {
		t.Fatalf("alias produced unsupported-block warning: %s / %s", res.Reply, res.Summary)
	}
	gp := GenerateProject(p)
	for _, f := range gp.Files {
		if strings.Contains(f.Content, "_LoRaCAD(20)") {
			return
		}
	}
	t.Fatalf("generated project missing _LoRaCAD(20) call; files=%v", len(gp.Files))
}
