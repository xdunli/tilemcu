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

func TestAIChatDoesNotLeakCardOptionHintIntoPrompt(t *testing.T) {
	p := NewDemoProject()
	p.AIChat = []AIChatMessage{
		{Role: "user", Content: "用 STM32 做 OLED 显示"},
		{Role: "assistant", Content: "请确认显示内容", Kind: "card", Card: &AIChatCard{
			Title: "确认显示内容",
			Options: []AIChatOption{
				{Label: "时间", Value: "时间"},
				{Label: "温湿度", Value: "温湿度"},
			},
		}},
		{Role: "user", Content: "点击：时间", Kind: "choice"},
	}
	for _, msg := range AIChatBuildRequestMessages(p, AIChatMeta{}) {
		if strings.Contains(msg["content"], "上一条卡片选项") {
			t.Fatalf("internal card-option hint leaked into request messages: %q", msg["content"])
		}
	}
}

func TestAIChatRecoversCardFromEchoedOptionsPlainText(t *testing.T) {
	p := NewProject("test", "STM32F103C8T6")
	raw := "外设与接口已确认：OLED（I2C，SSD1306）。接下来确认显示内容：\n\n[上一条卡片选项: 时间 / 温湿度 / 自定义文本 / 计数器 / 其他]"
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if res.Card == nil {
		t.Fatalf("expected a recovered card, got reply %q", res.Reply)
	}
	if strings.Contains(res.Reply, "上一条卡片选项") {
		t.Fatalf("internal hint leaked into visible reply: %q", res.Reply)
	}
	want := []string{"时间", "温湿度", "自定义文本", "计数器", "其他"}
	if len(res.Card.Options) != len(want) {
		t.Fatalf("options = %#v, want %v", res.Card.Options, want)
	}
	for i, label := range want {
		if res.Card.Options[i].Label != label {
			t.Fatalf("option %d = %q, want %q", i, res.Card.Options[i].Label, label)
		}
	}
	if !res.Card.AllowInput {
		t.Fatalf("recovered card should allow custom input")
	}
	last := p.AIChat[len(p.AIChat)-1]
	if last.Kind != "card" || last.Card == nil {
		t.Fatalf("assistant message did not persist clickable card: %+v", last)
	}
	// Confirm/cancel markers with internal values must survive recovery.
	confirm := "接下来确认操作：[上一条卡片选项: 确认替换(__confirm__) / 取消(__cancel__)]"
	res2 := AIChatApplyCompletion(p, confirm, AIChatMeta{})
	if res2.Card == nil || len(res2.Card.Options) != 2 || res2.Card.Options[0].Value != "__confirm__" || res2.Card.Options[1].Value != "__cancel__" {
		t.Fatalf("confirm option values not recovered: %#v", res2.Card)
	}
}

func TestAIChatRecoversCardFromPlainNumberedQuestion(t *testing.T) {
	p := NewProject("test", "STM32F103C8T6")
	raw := "OLED 已确认（I2C，SSD1306）。请选择显示内容：\n1. 时间\n2. 温湿度\n3. 自定义文本\n4. 计数器\n5. 其他"
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if res.Card == nil {
		t.Fatalf("expected numbered options to become a card, got reply %q", res.Reply)
	}
	if len(res.Card.Options) != 5 || res.Card.Options[0].Label != "时间" || res.Card.Options[4].Label != "其他" {
		t.Fatalf("options = %#v", res.Card.Options)
	}
	if strings.Contains(res.Reply, "1. 时间") {
		t.Fatalf("plain option list should be removed from reply after card recovery: %q", res.Reply)
	}
	if !strings.Contains(res.Reply, "OLED 已确认") {
		t.Fatalf("context text should be preserved: %q", res.Reply)
	}
}

func TestAIChatStripsEchoedHintFromValidJSONReply(t *testing.T) {
	raw := `{"reply":"接下来确认显示内容：[上一条卡片选项: 时间 / 温湿度 / 其他]","card":{"title":"确认显示内容","options":["时间","温湿度","自定义文本","计数器","其他"],"allowInput":true}}`
	resp, err := aiParseChatResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Card == nil || len(resp.Card.Options) != 5 {
		t.Fatalf("explicit card missing: %#v", resp.Card)
	}
	if strings.Contains(resp.Reply, "上一条卡片选项") {
		t.Fatalf("echoed hint leaked from JSON reply: %q", resp.Reply)
	}
	if !strings.Contains(resp.Reply, "接下来确认显示内容") {
		t.Fatalf("reply context lost: %q", resp.Reply)
	}
}

func TestAIChatRecoversPureJSONToolCallCard(t *testing.T) {
	raw := `{"name":"card","arguments":{"title":"确认显示内容","prompt":"OLED 已确认，接下来显示什么？","options":[{"label":"时间","value":"时间"},{"label":"温湿度","value":"温湿度"},{"label":"其他","value":"其他"}],"allowInput":true}}`
	resp, err := aiParseChatResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Card == nil || len(resp.Card.Options) != 3 || resp.Card.Options[0].Label != "时间" {
		t.Fatalf("pure JSON tool call card not recovered: %#v", resp.Card)
	}
	if strings.Contains(resp.Reply, `"arguments"`) || strings.Contains(resp.Reply, "{") {
		t.Fatalf("raw JSON leaked into reply: %q", resp.Reply)
	}
}

func TestAIChatRecoversCardFromInlineOptions(t *testing.T) {
	resp, err := aiParseChatResponse("外设与接口已确认：OLED（I2C，SSD1306）。接下来请确认显示内容：时间 / 温湿度 / 自定义文本 / 计数器 / 其他")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Card == nil || len(resp.Card.Options) != 5 {
		t.Fatalf("inline options card not recovered: %#v reply=%q", resp.Card, resp.Reply)
	}
	if resp.Card.Options[2].Label != "自定义文本" {
		t.Fatalf("options = %#v", resp.Card.Options)
	}
}

func TestAIChatRetriesPlainTextPendingConfirmationIntoCard(t *testing.T) {
	p := NewProject("weather-oled", "STM32F103C8T6")
	plain := "明白，我不会只回复“做不到”。针对“今天天气”，我给你一个可编译、可执行的 STM32F103C8T6 + OLED 工程方案：通过网络天气 API 获取天气文本并显示到 OLED 第二行；网络获取部分用原生 C 代码积木兜底，OLED 显示用真实积木。\n\n待确认操作：重建工程：OLED 显示天气（STM32F103C8T6）"
	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		if call == 1 {
			return plain
		}
		last := lastChatUser(messages)
		if !strings.Contains(last, "proposal") || !strings.Contains(last, "待确认操作") {
			t.Fatalf("repair message must explicitly demand a JSON proposal: %s", last)
		}
		return `{"reply":"已准备好 OLED 显示天气工程方案。","proposal":{"title":"重建工程：OLED 显示天气（STM32F103C8T6）","summary":"STM32F103C8T6 + I2C OLED 显示天气","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"weather_oled","chip":"STM32F103C8T6","blocks":[{"type":"gpio.init","label":"LED","params":{"pin":"PC13","mode":"推挽输出"}}]}]}}`
	}}
	res := AIChatSendWithLLM(context.Background(), p, "今天天气", testAICfg(), AIChatMeta{}, script.fn)
	if script.calls != 2 {
		t.Fatalf("plain-text pending confirmation must trigger one JSON retry, calls=%d", script.calls)
	}
	if res.Card == nil || len(res.Card.Options) < 2 || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("expected confirmation card after retry, got reply=%q card=%+v", res.Reply, res.Card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending proposal was not stored: %+v", p.AIChatFlow)
	}
	lastMsg := p.AIChat[len(p.AIChat)-1]
	if lastMsg.Kind != "card" || lastMsg.Card == nil {
		t.Fatalf("assistant message must persist card kind: %+v", lastMsg)
	}
	if !strings.Contains(res.Reply, "待确认操作：重建工程：OLED 显示天气（STM32F103C8T6）") {
		t.Fatalf("reply should mention the real pending op: %q", res.Reply)
	}
}

func TestAIChatPlainPendingConfirmationFallsBackToRecoveryCard(t *testing.T) {
	p := NewProject("weather-recover", "STM32F103C8T6")
	plain := "我先给出方案说明。\n\n待确认操作：重建工程：OLED 显示天气（STM32F103C8T6）"
	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		return plain
	}}
	res := AIChatSendWithLLM(context.Background(), p, "今天天气", testAICfg(), AIChatMeta{}, script.fn)
	if res.Card == nil || len(res.Card.Options) == 0 || res.Card.Options[0].Value != "重新生成可执行方案" {
		t.Fatalf("expected recovery card when JSON retry exhausts, got reply=%q card=%+v", res.Reply, res.Card)
	}
	if p.AIChatFlow != nil && p.AIChatFlow.Stage == "confirm" {
		t.Fatalf("recovery card must not lock the flow in confirm stage: %+v", p.AIChatFlow)
	}
	lastMsg := p.AIChat[len(p.AIChat)-1]
	if lastMsg.Kind != "card" || lastMsg.Card == nil {
		t.Fatalf("recovery card must be persisted as clickable card: %+v", lastMsg)
	}
	if strings.Contains(res.Reply, "待确认操作：") {
		t.Fatalf("fake pending line must be stripped when no real pending op exists: %q", res.Reply)
	}
}

func TestAIChatHistoryStripsAppGeneratedPendingOpSuffix(t *testing.T) {
	p := NewProject("history-strip", "STM32F103C8T6")
	aiAppendMessage(p, "assistant", "方案已准备好。\n\n待确认操作：重建工程：OLED 显示天气（STM32F103C8T6）", "card", &AIChatCard{
		Title:   "确认重建工程",
		Options: []AIChatOption{{Label: "确认执行", Value: "__confirm__"}},
	})
	msgs := AIChatBuildRequestMessages(p, AIChatMeta{})
	for _, m := range msgs {
		if m["role"] == "assistant" && strings.Contains(m["content"], "待确认操作：") {
			t.Fatalf("assistant history sent to model must not include app-generated pending suffix: %q", m["content"])
		}
	}
	if !strings.Contains(p.AIChat[0].Content, "待确认操作：") {
		t.Fatalf("stored user-visible transcript should stay unchanged")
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
