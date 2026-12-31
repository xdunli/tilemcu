package main

import (
	"context"
	"strings"
	"testing"
)

const malformedCardToolCall = `你选择了ESP8266EX。接下来确认外设和接口:<tool_call>function_call<param_key>name<param_key><param_value>card</param_value><param_key>arguments</param_key><param_value>{"title":“外设与接口选择",'prompt':"请选择显示屏外设和接口类型","options":[("label":"OLED(12C)""description':"SSD1306 OLED 屏幕,I2C 接口"),{"label':'OLED(SPI)',“description”:"SSD1306 OLED屏幕,SPI接口"},{label":"OLED (12C)+串口","description":'OLED屏幕+串口调试"),{"label":"OLED(SPI)+串口","description":'OLED屏幕+串口调试")],allowlnput":true,'placeholder":"或输入其他外设/接口组合"}</param_value></tool call>`

const malformedQuestionToolCall = `信息已齐全，我来为你生成OLED显示屏工程:
*芯片:**外设**:OLED**接口**:I2C**字库**:16x16
STM32F103C8T6
*显示内容**:钟文糕nB
-林行号*:1
由于当前工程非空且你未明确说"新建/重建”，我先和你确认操作方式:<tool_call>question<param_key>questions</param_key><param_value>[('header':"操作方式","options'["description":"用新的OLED显示屏工程替换当前工程(高危，需确认)"，"label':"重建当前工程"),{description”:"保留当前工程，在主程序上继续添加OLED显示积木"，"label":在当前工程上继续添加"),{"description":"不执行任何操作"，'label":"取消"],"question":"当前工程非空，你希望如何处理?"}</param_value></tool call>`

func TestAIChatRecoversMalformedToolCallCard(t *testing.T) {
	p := NewProject("test", "STM32F103C8T6")
	p.AIChat = append(p.AIChat, AIChatMessage{Role: "user", Content: "用ESP8266EX做OLED显示"})
	res := AIChatApplyCompletion(p, malformedCardToolCall, AIChatMeta{})
	card := res.Card
	mustCard(card, t)
	if card.Title != "外设与接口选择" {
		t.Fatalf("card title = %q", card.Title)
	}
	if card.Prompt != "请选择显示屏外设和接口类型" {
		t.Fatalf("card prompt = %q", card.Prompt)
	}
	if len(card.Options) != 4 {
		t.Fatalf("options = %#v", card.Options)
	}
	if card.Options[0].Label != "OLED(12C)" || !strings.Contains(card.Options[0].Description, "SSD1306") {
		t.Fatalf("first option parsed wrong: %+v", card.Options[0])
	}
	if card.Options[1].Label != "OLED(SPI)" {
		t.Fatalf("second option label = %q", card.Options[1].Label)
	}
	if !card.AllowInput {
		t.Fatalf("allowInput should be recovered from allowlnput typo")
	}
	if p.AIChat[len(p.AIChat)-1].Kind != "card" || p.AIChat[len(p.AIChat)-1].Card == nil {
		t.Fatalf("assistant message not stored as card: %+v", p.AIChat[len(p.AIChat)-1])
	}
	if strings.Contains(res.Reply, "<tool_call>") || strings.Contains(res.Reply, "param_key") {
		t.Fatalf("raw tool markup leaked into reply: %q", res.Reply)
	}
}

func TestAIChatRecoversMalformedQuestionToolCall(t *testing.T) {
	p := NewProject("test", "STM32F103C8T6")
	p.AIChat = append(p.AIChat, AIChatMessage{Role: "user", Content: "用STM32做OLED"})
	res := AIChatApplyCompletion(p, malformedQuestionToolCall, AIChatMeta{})
	card := res.Card
	mustCard(card, t)
	if card.Title != "操作方式" {
		t.Fatalf("question card title = %q", card.Title)
	}
	if !strings.Contains(card.Prompt, "当前工程非空") {
		t.Fatalf("question card prompt = %q", card.Prompt)
	}
	if len(card.Options) < 3 {
		t.Fatalf("question options = %#v", card.Options)
	}
	if card.Options[0].Label != "重建当前工程" {
		t.Fatalf("first option = %+v", card.Options[0])
	}
	if !strings.Contains(card.Options[0].Description, "替换当前工程") {
		t.Fatalf("first option description = %+v", card.Options[0])
	}
	foundCancel := false
	for _, o := range card.Options {
		if o.Label == "取消" {
			foundCancel = true
		}
	}
	if !foundCancel {
		t.Fatalf("cancel option missing: %#v", card.Options)
	}
}

func TestAIChatRecoversStandardToolCallCard(t *testing.T) {
	raw := `<tool_call>{"name":"card","arguments":{"title":"请选择接口","prompt":"OLED 用 I2C 还是 SPI？","options":[{"label":"I2C","value":"I2C","description":"4 针"},{"label":"SPI","value":"SPI"}]}}</tool_call>`
	resp, err := aiParseChatResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Card == nil || len(resp.Card.Options) != 2 || resp.Card.Options[0].Value != "I2C" {
		t.Fatalf("standard tool call card not recovered: %+v", resp.Card)
	}
}

func TestAIChatRetriesOnceWhenModelEmitsBrokenToolCall(t *testing.T) {
	p := NewProject("test", "STM32F103C8T6")
	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		if call == 1 {
			return `<tool_call>function_call<param_key>name</param_key><param_value>card</param_value><param_key>arguments</param_key><param_value>not-json</param_value></tool_call>`
		}
		last := lastChatUser(messages)
		if !strings.Contains(last, "合法 JSON") {
			t.Fatalf("repair message missing: %s", last)
		}
		return `{"reply":"请选择外设","card":{"title":"选择外设","prompt":"要驱动什么外设？","options":[{"label":"OLED","value":"OLED"},{"label":"LCD","value":"LCD"}]}}`
	}}
	res := AIChatSendWithLLM(context.Background(), p, "用ESP做显示屏", testAICfg(), AIChatMeta{}, script.fn)
	if script.calls != 2 {
		t.Fatalf("expected one repair retry, calls=%d", script.calls)
	}
	if res.Card == nil || len(res.Card.Options) != 2 {
		t.Fatalf("retry card not shown: %+v", res.Card)
	}
}
