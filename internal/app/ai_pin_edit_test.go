package app

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAIChatI2CPinChangeWithoutActionAppliesAndRecordsHistory(t *testing.T) {
	p := NewProject("i2c-pin-test", "STM32F103C8T6")
	r := p.Main()
	oled := p.AddBlock(r, "oled.init", 0, 0)
	oled.Label = "OLED 初始化"
	p.AIChat = append(p.AIChat, AIChatMessage{Role: "user", Content: "I2C改PA6PA7"})

	raw := `{"reply":"已把 I2C 的 SCL/SDA 引脚改为 PA6/PA7。"}`
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if !res.ProjectChanged {
		t.Fatalf("expected project change, got %+v", res)
	}
	if got := oled.Params["scl"]; got != "PA6" {
		t.Fatalf("scl=%q want PA6", got)
	}
	if got := oled.Params["sda"]; got != "PA7" {
		t.Fatalf("sda=%q want PA7", got)
	}
	if res.HistoryNodeID == "" {
		t.Fatal("expected operation history node id")
	}
	h := EnsureProjectHistory(p)
	last := h.Nodes[len(h.Nodes)-1]
	if !strings.Contains(last.Detail, "SCL=PA6") || !strings.Contains(last.Detail, "SDA=PA7") {
		t.Fatalf("history detail=%q missing pin change", last.Detail)
	}
}

func TestAIChatExtractI2CPinPhrases(t *testing.T) {
	cases := []struct {
		text     string
		scl, sda string
		ok       bool
	}{
		{"I2C改PA6PA7", "PA6", "PA7", true},
		{"把I2C的SCL/SDA改成PA6/PA7", "PA6", "PA7", true},
		{"I2C的SCL和SDA分别改为PA6和PA7", "PA6", "PA7", true},
		{"SCL=PA6，SDA=PA7", "PA6", "PA7", true},
		{"I2C现在接PB6和PB7，显示正常吗", "", "", false},
		{"OLED 用 SPI 就可以", "", "", false},
	}
	for _, tc := range cases {
		scl, sda, ok := aiExtractI2CPinChange(tc.text)
		if ok != tc.ok || scl != tc.scl || sda != tc.sda {
			t.Errorf("extract(%q) = %q,%q,%v; want %q,%q,%v", tc.text, scl, sda, ok, tc.scl, tc.sda, tc.ok)
		}
	}
}

func TestAIChatUpdateBlockPinAliasesAndCodegen(t *testing.T) {
	p := NewProject("i2c-pin-alias", "STM32F103C8T6")
	r := p.Main()
	oled := p.AddBlock(r, "oled.init", 0, 0)
	oled.Label = "OLED 初始化"
	p.AIChat = append(p.AIChat, AIChatMessage{Role: "user", Content: "调整引脚"})

	raw := `{"reply":"已修改引脚。","actions":[{"type":"update_block","blockId":"` + oled.ID + `","params":{"scl_pin":"PA6","sda_pin":"PA7"}}]}`
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if !res.ProjectChanged {
		t.Fatalf("expected project change, warnings/reply=%q", res.Reply)
	}
	if oled.Params["scl"] != "PA6" || oled.Params["sda"] != "PA7" {
		t.Fatalf("aliases not normalized: %#v", oled.Params)
	}
	if _, exists := oled.Params["scl_pin"]; exists {
		t.Fatal("scl_pin alias should not remain in block params")
	}
	if res.HistoryNodeID == "" {
		t.Fatal("expected history node for update_block")
	}

	gen := GenerateProject(p)
	byPath := map[string]string{}
	pinCall := false
	for _, f := range gen.Files {
		byPath[f.Path] = f.Content
		if strings.Contains(f.Content, `oled_set_pins("PA6", "PA7", "", "", "", "");`) {
			pinCall = true
		}
	}
	if !pinCall {
		t.Fatalf("generated C (%d files) missing oled_set_pins PA6/PA7", len(byPath))
	}
	if !strings.Contains(byPath["Core/Src/oled.c"], "tile_i2c_init(g_oled_bus, speed, g_oled_scl, g_oled_sda);") {
		t.Fatalf("oled.c still ignores configured I2C pins")
	}
}

func TestAIChatRejectsUnknownPinParam(t *testing.T) {
	p := NewProject("i2c-pin-invalid", "STM32F103C8T6")
	r := p.Main()
	oled := p.AddBlock(r, "oled.init", 0, 0)
	p.AIChat = append(p.AIChat, AIChatMessage{Role: "user", Content: "调整引脚"})

	raw := `{"reply":"已修改。","actions":[{"type":"update_block","blockId":"` + oled.ID + `","params":{"custom_pin":"PA6"}}]}`
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if res.ProjectChanged {
		t.Fatal("unknown pin param must not be treated as a successful modification")
	}
	if !strings.Contains(res.Reply, "不支持引脚参数") {
		t.Fatalf("reply=%q should explain rejected pin param", res.Reply)
	}
}

func TestOLEDConfiguredI2CPinsGenerateAndCompile(t *testing.T) {
	p := NewProject("oled-pins-build", "STM32F103C8T6")
	r := p.Main()
	init := p.AddBlock(r, "oled.init", 0, 0)
	init.Label = "OLED 初始化"
	init.Params["interface"] = "I2C"
	init.Params["bus"] = "I2C1"
	init.Params["address"] = "0x3C"
	init.Params["driver"] = "SSD1306"
	init.Params["scl"] = "PA6"
	init.Params["sda"] = "PA7"
	show := p.AddBlock(r, "oled.show", 0, 0)
	show.Label = "显示文本"
	show.Params["text"] = "OK"
	show.Params["line"] = "0"
	p.AddEdge(r, init.ID, "out", show.ID, "in")
	NormalizeBlockParams(init, lookupChip(p.Chip), p, r)
	NormalizeBlockParams(show, lookupChip(p.Chip), p, r)

	gp := GenerateProject(p)
	dir, byPath := writeGeneratedFiles(t, gp)
	if !strings.Contains(byPath["Core/Src/main.c"]+byPath["Core/Src/blocks.c"], `oled_set_pins("PA6", "PA7", "", "", "", "");`) {
		t.Fatal("configured OLED pins were not emitted into generated C")
	}
	if !strings.Contains(byPath["Core/Src/oled.c"], "tile_i2c_init(g_oled_bus, speed, g_oled_scl, g_oled_sda);") {
		t.Fatal("generated OLED driver ignores configured SCL/SDA")
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	srcs := []string{"-std=c11", "-Wall", "-Wextra", "-I", filepath.Join(dir, "Core", "Inc"), "-I", filepath.Join(dir, "drivers")}
	for path := range byPath {
		if strings.HasPrefix(path, "Core/Src/") && strings.HasSuffix(path, ".c") {
			srcs = append(srcs, filepath.Join(dir, filepath.FromSlash(path)))
		}
	}
	exe := filepath.Join(dir, "oled_pins_test.exe")
	cmd := exec.Command(gcc, append(srcs, "-o", exe)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc build failed: %v\n%s", err, string(out))
	}
}

func TestRa01SCFactsAndNoNoisyGeneratedComments(t *testing.T) {
	mod := ModuleByName("Ra-01SC")
	if mod == nil {
		t.Fatal("Ra-01SC missing")
	}
	if mod.Frequency != "410-525MHz" {
		t.Fatalf("Ra-01SC frequency=%q want 410-525MHz", mod.Frequency)
	}
	if mod.Chip != "LLCC68" {
		t.Fatalf("Ra-01SC chip=%q want LLCC68", mod.Chip)
	}
	header := ModuleDriverHeader(*mod)
	for _, bad := range []string{`D:\`, "官方资料/参考工程", "所有操作均生成具体 HAL", "移植到真实 MCU", "不应产生编译告警", "外设访问通过板级支持层"} {
		if strings.Contains(header, bad) {
			t.Fatalf("driver header contains unwanted text %q:\n%s", bad, header)
		}
	}
	if !strings.Contains(header, "410-525MHz") {
		t.Fatalf("driver header missing low-band frequency:\n%s", header)
	}
	for _, s := range LoRaPingPongSpecs() {
		if s.Module == "Ra-01S" && s.Chip != "SX1268" {
			t.Fatalf("Ra-01S chip=%q want SX1268", s.Chip)
		}
		if s.Module == "Ra-01SC" && (s.FreqMHz != "470.5" || s.Chip != "LLCC68") {
			t.Fatalf("Ra-01SC spec=%+v", s)
		}
	}
	tpl := TemplateByID("lora-cad-wakeup")
	if tpl == nil {
		t.Fatal("lora-cad-wakeup template missing")
	}
	for _, b := range tpl.Build().Main().Blocks {
		if b.Type == "lora.config" {
			if got := b.Params["frequency"]; got != "470.5" {
				t.Fatalf("Ra-01SC CAD template frequency=%q want 470.5", got)
			}
		}
	}

	p := NewProject("clean-codegen", "STM32F103C8T6")
	r := p.Main()
	init := p.AddBlock(r, "module.init", 0, 0)
	init.Params["module"] = "Ra-01SC"
	gen := GenerateProject(p)
	for _, f := range gen.Files {
		if !strings.HasSuffix(f.Path, ".c") && !strings.HasSuffix(f.Path, ".h") && !strings.HasSuffix(f.Path, ".md") {
			continue
		}
		for _, bad := range []string{
			`D:\`, "官方资料/参考工程", "所有操作均生成具体 HAL", "移植到真实 MCU",
			"不应产生编译告警", "外设访问通过板级支持层", "自动生成的流程函数",
			"自动生成的函数与变量声明", "由 TileMCU 生成", "Generated by TileMCU",
			"TileMCU real STM32", "TileMCU 平台抽象层", "TileMCU 主机仿真平台层",
		} {
			if strings.Contains(f.Content, bad) {
				t.Fatalf("generated %s still contains %q", f.Path, bad)
			}
		}
	}
}

func TestHistoryNodeCopyText(t *testing.T) {
	txt := historyNodeCopyText(HistoryNode{
		Kind: "ai", Label: "AI 助手：改引脚", Detail: "修改 I2C 引脚：SCL=PA6，SDA=PA7", At: "12:30:00",
	})
	for _, want := range []string{"AI 助手：改引脚", "SCL=PA6", "SDA=PA7", "12:30:00"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("copy text missing %q: %q", want, txt)
		}
	}
}
