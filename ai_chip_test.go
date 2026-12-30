package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDetectChipFromPrompt(t *testing.T) {
	cases := []struct {
		prompt string
		want   string
	}{
		{"用 ESP8266 做一个 WiFi 温湿度采集工程", "ESP8266EX"},
		{"帮我做esp8266ex的工程", "ESP8266EX"},
		{"用 ESP-12F 模块点灯", "ESP8266EX"},
		{"基于 ESP32-C3 做 BLE 温湿度计", "ESP32-C3"},
		{"用 ESP32 S3 做摄像头工程", "ESP32-S3"},
		{"STM32F407VGT6 采集 ADC 并串口打印", "STM32F407VGT6"},
		{"GD32F303 做电机控制", "GD32F303CCT6"},
		{"STC32G12K128 驱动 OLED", "STC32G12K128"},
		{"STM32F103C8T6 蓝板点灯", "STM32F103C8T6"},
		{"用 ASR6601 做 LoRa 节点", "ASR6601"},
		{"用 TL3238E1 做 BLE 工程", "TL3238E1"},
		{"做个 LED 闪烁工程", ""},
	}
	for _, tc := range cases {
		got := DetectChipFromPrompt(tc.prompt)
		gotName := ""
		if got != nil {
			gotName = got.Name
		}
		if gotName != tc.want {
			t.Errorf("DetectChipFromPrompt(%q) = %q, want %q", tc.prompt, gotName, tc.want)
		}
	}
}

func TestResolveAIChipUsesPromptOverCurrent(t *testing.T) {
	if c := ResolveAIChip("做 ESP8266 的工程，每 2 秒翻转一次 LED", "STM32F103C8T6"); c == nil || c.Name != "ESP8266EX" {
		t.Fatalf("expected prompt chip ESP8266EX, got %#v", c)
	}
	if c := ResolveAIChip("PA5 接 LED 每 500ms 翻转", "STM32F103C8T6"); c == nil || c.Name != "STM32F103C8T6" {
		t.Fatalf("expected current chip STM32F103C8T6 when prompt names no chip, got %#v", c)
	}
	if c := ResolveAIChip("PA5 接 LED 每 500ms 翻转", "ESP32-C3"); c == nil || c.Name != "ESP32-C3" {
		t.Fatalf("expected current chip ESP32-C3, got %#v", c)
	}
}

func TestBuildAIMessagesReflectsResolvedChip(t *testing.T) {
	msgs := buildAIMessages("用 ESP8266 做闪灯工程", "ESP8266EX")
	if len(msgs) != 2 {
		t.Fatalf("unexpected message count: %d", len(msgs))
	}
	sys := msgs[0]["content"]
	for _, want := range []string{
		`目标芯片为 ESP8266EX`,
		`"chip" 字段填写 "ESP8266EX"`,
		`GPIO0, GPIO1`,
		`<引脚>`,
	} {
		if !strings.Contains(sys, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
	if strings.Contains(sys, "目标芯片固定为") {
		t.Errorf("system prompt should not hard-code a fixed current chip")
	}
}

func TestParseAILayoutBusinessCodeOnlyCarriedForSameChip(t *testing.T) {
	raw := `{"name":"blink","description":"闪灯","chip":"ESP8266EX","blocks":[{"type":"gpio_init","params":{"pin":"GPIO2","mode":"推挽输出"}},{"type":"flow_loop","params":{"condition":"1"}}],"edges":[]}`
	existing := NewProject("old", "STM32F103C8T6")
	existing.BusinessCode = "/* old stm32 business code */"
	same, err := parseAILayout(raw, ChipByName("STM32F103C8T6"), existing)
	if err != nil {
		t.Fatalf("parseAILayout same chip failed: %v", err)
	}
	if !strings.Contains(same.Project.BusinessCode, "old stm32") {
		t.Fatalf("expected same-chip generation to retain business code")
	}
	other, err := parseAILayout(raw, ChipByName("ESP8266EX"), existing)
	if err != nil {
		t.Fatalf("parseAILayout cross chip failed: %v", err)
	}
	if other.Project.Chip != "ESP8266EX" {
		t.Fatalf("expected ESP8266EX project, got %s", other.Project.Chip)
	}
	if strings.Contains(other.Project.BusinessCode, "old stm32") {
		t.Fatalf("cross-chip generation must not carry old chip business code, got %q", other.Project.BusinessCode)
	}
}

func TestGenerateAILayoutSwitchesChipFromPromptEndToEnd(t *testing.T) {
	var receivedMessages []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []map[string]string `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		receivedMessages = req.Messages
		w.Header().Set("Content-Type", "application/json")
		content := `{"name":"esp8266_blink","description":"ESP8266 每 2 秒翻转 LED","chip":"ESP8266EX","blocks":[{"type":"gpio_init","params":{"pin":"PA5","mode":"推挽输出"}},{"type":"loop","params":{"condition":"1"}},{"type":"gpio_toggle","params":{"pin":"PA5"}},{"type":"delay","params":{"ms":2000}}],"edges":[[0,1],[1,2,"body"],[2,3]]}`
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
	defer srv.Close()

	current := NewProject("stm32_old", "STM32F103C8T6")
	cfg := AIConfig{Endpoint: srv.URL + "/v1/chat/completions", APIKey: "test-key", Model: "test-model"}
	res, err := GenerateAILayout(context.Background(), cfg, current.Chip, "用 ESP8266 做一个每 2 秒翻转 LED 的工程", current)
	if err != nil {
		t.Fatalf("GenerateAILayout failed: %v", err)
	}
	if res.Project.Chip != "ESP8266EX" {
		t.Fatalf("expected AI project chip ESP8266EX, got %s", res.Project.Chip)
	}
	if len(receivedMessages) < 2 {
		t.Fatalf("expected system+user messages, got %d", len(receivedMessages))
	}
	sys := receivedMessages[0]["content"]
	if !strings.Contains(sys, "目标芯片为 ESP8266EX") || strings.Contains(sys, "目标芯片为 STM32F103C8T6") {
		t.Fatalf("system prompt should target ESP8266EX, got snippet: %.160s", sys)
	}
	esp := ChipByName("ESP8266EX")
	for _, b := range res.Project.Main().Blocks {
		if b.Type == "gpio.init" || b.Type == "gpio.toggle" {
			pin := b.Params["pin"]
			if pin == "PA5" || !esp.HasPin(pin) {
				t.Fatalf("block %s pin %q was not normalized to ESP8266 pins", b.Type, pin)
			}
		}
	}
}

func TestUnsavedGuardAndBaseline(t *testing.T) {
	p := NewProject("dirty-demo", "STM32F103C8T6")
	a := &App{proj: p}
	a.markProjectSaved()
	if a.projectDirty {
		t.Fatalf("fresh saved project must be clean")
	}
	ran := 0
	a.guardUnsaved("测试操作", func() { ran++ })
	if ran != 1 || a.unsavedOpen {
		t.Fatalf("clean project should run action immediately")
	}

	a.pushUndo()
	p.Name = "changed"
	if !a.projectDirty {
		t.Fatalf("pushUndo/edit should mark project dirty")
	}
	a.guardUnsaved("替换工程", func() { ran += 10 })
	if a.unsavedOpen == false || ran != 1 {
		t.Fatalf("dirty project must open confirmation modal instead of running action")
	}
	a.cancelUnsavedAction()
	if a.unsavedOpen || a.unsavedLabel != "" || a.unsavedAction != nil || ran != 1 {
		t.Fatalf("cancel should close modal without running action")
	}

	a.guardUnsaved("替换工程", func() { ran += 100 })
	a.discardUnsavedAndContinue()
	if a.unsavedOpen || ran != 101 {
		t.Fatalf("discard should run pending action, ran=%d", ran)
	}

	a.markProjectSaved()
	if a.projectDirty {
		t.Fatalf("markProjectSaved must clear dirty flag")
	}
	a.markProjectUnsavedNew()
	if !a.projectDirty {
		t.Fatalf("markProjectUnsavedNew must set dirty flag")
	}
	a.syncDirtyFromBaseline()
	if !a.projectDirty {
		t.Fatalf("project without saved baseline must stay dirty")
	}
}
