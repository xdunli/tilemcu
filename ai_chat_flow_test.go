package main

import (
	"context"
	"strings"
	"testing"
)

func TestAIChatBareAckRetriesAndRecoversJSON(t *testing.T) {
	p := NewProject("ack-retry", "STM32F103C8T6")
	calls := 0
	complete := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		calls++
		if calls == 1 {
			return "好的。", nil
		}
		return `{"reply":"请选择要显示的工程功能","card":{"title":"功能选择","prompt":"你想生成哪类工程？","options":[{"label":"LED 闪烁","value":"blink"},{"label":"OLED 显示","value":"oled"}]}}`, nil
	}
	cfg := AIConfig{Endpoint: "https://example.invalid/v1/chat/completions", APIKey: "test-key", Model: "test-model"}
	res := AIChatSendWithLLM(context.Background(), p, "帮我做一个STM32工程", cfg, AIChatMeta{}, complete)
	if calls < 2 {
		t.Fatalf("expected bare acknowledgment to trigger JSON retry, calls=%d", calls)
	}
	if res.Card == nil || len(res.Card.Options) < 2 {
		t.Fatalf("expected recovered JSON card, got reply=%q card=%+v", res.Reply, res.Card)
	}
	if strings.TrimSpace(res.Reply) == "好的。" {
		t.Fatalf("bare acknowledgment must not be returned as final reply")
	}
}

func TestAIChatCardClickDeadEndFallsBackToFireAlarmProposal(t *testing.T) {
	p := NewProject("click-dead-end", "STM32F103C8T6")
	cfg := AIConfig{Endpoint: "https://example.invalid/v1/chat/completions", APIKey: "test-key", Model: "test-model"}
	calls := 0
	firstComplete := func(ctx context.Context, c AIConfig, msgs []map[string]string) (string, error) {
		calls++
		return `{"reply":"好的。","card":{"title":"智能防火报警系统设计","prompt":"请选择检测与显示配置","options":[{"label":"烟雾 + 温度 + OLED 显示","value":"smoke_temp_oled"}],"allowInput":true}}`, nil
	}
	r1 := AIChatSendWithLLM(context.Background(), p, "基于stm32智能防火报警设计", cfg, AIChatMeta{}, firstComplete)
	if r1.Card == nil || len(r1.Card.Options) == 0 {
		t.Fatalf("first turn should show option card, got %+v", r1)
	}
	alwaysAck := func(ctx context.Context, c AIConfig, msgs []map[string]string) (string, error) {
		return "好的。", nil
	}
	r2 := AIChatChooseWithLLM(context.Background(), p, "smoke_temp_oled", cfg, AIChatMeta{}, alwaysAck)
	if strings.TrimSpace(r2.Reply) == "好的。" {
		t.Fatalf("clicking a card must not end with a bare acknowledgment")
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("dead-end click should fall back to a pending template proposal, reply=%q card=%+v", r2.Reply, r2.Card)
	}
	if r2.Card == nil || len(r2.Card.Options) == 0 || r2.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("fallback should show confirmation card, got %+v", r2.Card)
	}
	confirmRes, handled := aiChatHandleSpecialChoice(p, "__confirm__", AIChatMeta{})
	if !handled || !confirmRes.ProjectChanged {
		t.Fatalf("confirming fallback proposal should replace project: handled=%v changed=%v reply=%q", handled, confirmRes.ProjectChanged, confirmRes.Reply)
	}
	if p.Main() == nil || len(p.Main().Blocks) < 6 {
		t.Fatalf("fire alarm fallback project should contain real blocks, got %d", len(p.Main().Blocks))
	}
	foundOLED, foundSmoke, foundBuzzer := false, false, false
	for _, b := range p.Main().Blocks {
		switch b.Type {
		case "oled.init", "oled.show":
			foundOLED = true
		case "component.read":
			if b.Params["component"] == "mq_gas" {
				foundSmoke = true
			}
		case "component.write":
			if b.Params["component"] == "buzzer" {
				foundBuzzer = true
			}
		}
	}
	if !foundOLED || !foundSmoke || !foundBuzzer {
		t.Fatalf("fallback project missing expected fire alarm blocks: oled=%v smoke=%v buzzer=%v", foundOLED, foundSmoke, foundBuzzer)
	}
}

func TestAIChatJSONFirstCardParseAndTemplateChoice(t *testing.T) {
	p := NewProject("json-card", "STM32F103C8T6")
	raw := "```json\n{\"reply\":\"请选择外设\",\"card\":{\"title\":\"外设选择\",\"prompt\":\"选择显示屏接口\",\"options\":[{\"label\":\"OLED（I2C）\",\"value\":\"OLED:I2C\",\"description\":\"SSD1306\"},{\"label\":\"OLED（SPI）\",\"value\":\"OLED:SPI\"}]}}\n```"
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if res.Card == nil || len(res.Card.Options) != 2 || res.Card.Options[0].Value != "OLED:I2C" {
		t.Fatalf("JSON-first card parse failed: reply=%q card=%+v", res.Reply, res.Card)
	}
	// The card click path with a model dead-end must still recover via the
	// template picker/special choice rather than sticking.
	aiAppendMessage(p, "assistant", "请选择预设工程", "card", &AIChatCard{Title: "选择", Options: []AIChatOption{{Label: "LED 闪烁", Value: "__template__:blink"}}})
	clicked, handled := aiChatHandleSpecialChoice(p, "__template__:blink", AIChatMeta{})
	if !handled || p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("__template__ special choice should create a pending proposal, handled=%v reply=%q", handled, clicked.Reply)
	}
	if clicked.Card == nil || clicked.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("template choice should show confirm card, got %+v", clicked.Card)
	}
}

func TestAIChatPreventsBareAckAfterXMLToolCallIsDeadEnd(t *testing.T) {
	p := NewProject("xml-dead-end", "STM32F103C8T6")
	aiAppendMessage(p, "user", "做一个智能防火报警系统", "text", nil)
	res := AIChatApplyCompletion(p, "好的。", AIChatMeta{})
	if strings.TrimSpace(res.Reply) == "好的。" {
		t.Fatalf("dead-end plain reply must be replaced by local fallback")
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("expected fire alarm proposal fallback, reply=%q", res.Reply)
	}
}
