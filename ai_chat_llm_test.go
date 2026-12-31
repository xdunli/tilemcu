package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func testAICfg() AIConfig {
	return AIConfig{Endpoint: "http://127.0.0.1:1/v1/chat/completions", APIKey: "test-key", Model: "test-model"}
}

type scriptedCompletion struct {
	calls        int
	lastMessages []map[string]string
	script       func(call int, messages []map[string]string) string
}

func (s *scriptedCompletion) fn(ctx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
	s.calls++
	s.lastMessages = messages
	return s.script(s.calls, messages), nil
}

func lastChatUser(messages []map[string]string) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i]["role"] == "user" {
			return messages[i]["content"]
		}
	}
	return ""
}

func aiJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func mustCard(card *AIChatCard, t *testing.T) {
	t.Helper()
	if card == nil {
		t.Fatalf("expected a card, got nil")
	}
}

func TestAIChatESPFlowViaRealLLMProtocol(t *testing.T) {
	p := NewDemoProject()
	oldChip := p.Chip
	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		system := messages[0]["content"]
		if call == 1 {
			if !strings.Contains(system, "本轮候选芯片") || !strings.Contains(system, "ESP8266EX") {
				t.Fatalf("system prompt should carry ESP candidate chips, got:\n%s", truncateText(system, 1200))
			}
			if !strings.Contains(system, "未保存") {
				t.Fatalf("dirty meta should be included in prompt")
			}
			return aiJSON(map[string]any{
				"reply": "ESP 系列有很多具体型号，请先选择要使用的完整型号。",
				"card": map[string]any{
					"title":  "请选择 ESP 具体型号",
					"prompt": "不同具体型号的 Flash/RAM 和外设不同，请选择完整型号：",
					"options": []map[string]any{
						{"label": "ESP8266EX", "value": "ESP8266EX", "description": "WiFi MCU · 4MB Flash"},
						{"label": "ESP32", "value": "ESP32", "description": "双核 WiFi/BT"},
						{"label": "ESP32-S3", "value": "ESP32-S3", "description": "双核 WiFi/BLE"},
					},
					"allowInput":  true,
					"placeholder": "输入完整型号",
				},
			})
		}
		last := lastChatUser(messages)
		switch call {
		case 2:
			if !strings.Contains(last, "ESP8266EX") {
				t.Fatalf("choice not sent back to LLM: %s", last)
			}
			return aiJSON(map[string]any{
				"reply": "ESP8266EX 已确认，要驱动哪种外设？",
				"card": map[string]any{
					"title":   "选择外设",
					"prompt":  "这个工程要使用什么外设？",
					"options": []map[string]any{{"label": "OLED", "value": "OLED"}, {"label": "LCD", "value": "LCD"}, {"label": "UART", "value": "UART"}},
				},
			})
		case 3:
			return aiJSON(map[string]any{
				"reply": "OLED 使用 I2C 还是 SPI 接口？",
				"card": map[string]any{
					"title":   "选择 OLED 接口",
					"prompt":  "请选择接口类型：",
					"options": []map[string]any{{"label": "I2C", "value": "I2C"}, {"label": "SPI", "value": "SPI"}},
				},
			})
		case 4:
			return aiJSON(map[string]any{
				"reply": "屏幕要显示什么内容？",
				"card": map[string]any{
					"title":       "输入显示内容",
					"prompt":      "选择常见内容，或直接输入自定义内容：",
					"options":     []map[string]any{{"label": "123", "value": "123"}, {"label": "XXX", "value": "XXX"}},
					"allowInput":  true,
					"placeholder": "自定义显示内容",
				},
			})
		case 5:
			if !strings.Contains(last, "123") {
				t.Fatalf("display content not sent to LLM: %s", last)
			}
			return aiJSON(map[string]any{
				"reply": "使用哪种字库？",
				"card": map[string]any{
					"title":   "选择字库尺寸",
					"prompt":  "中英文点阵会自动生成并导入工程：",
					"options": []map[string]any{{"label": "16x16", "value": "16x16"}, {"label": "8x8", "value": "8x8"}},
				},
			})
		case 6:
			return aiJSON(map[string]any{
				"reply": "显示在第几行？",
				"card": map[string]any{
					"title":   "选择显示行号",
					"prompt":  "16x16 字库可选 1-4 行：",
					"options": []map[string]any{{"label": "第 1 行", "value": "1"}, {"label": "第 2 行", "value": "2"}},
				},
			})
		case 7:
			return aiJSON(map[string]any{
				"reply": "信息已齐全：ESP8266EX + I2C OLED 显示 123。生成前请确认是否重建当前工程。",
				"proposal": map[string]any{
					"title":        "重建工程（ESP8266EX · OLED）",
					"summary":      "芯片：ESP8266EX\n外设：OLED\n接口：I2C\n显示内容：123\n字库：16x16\n显示行号：第 1 行",
					"confirmLabel": "确认生成工程",
					"actions": []map[string]any{{
						"type":        "replace_project",
						"name":        "esp8266_oled_123",
						"description": "ESP8266EX I2C OLED 显示 123",
						"chip":        "ESP8266EX",
						"blocks": []map[string]any{
							{"type": "oled.init", "label": "OLED 初始化（I2C）", "params": map[string]any{"interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306", "width": "128", "height": "64"}},
							{"type": "oled.show", "label": "OLED 显示：123", "params": map[string]any{"text": "123", "mode": "文本", "font": "16x16", "line": "1", "col": "0"}},
						},
						"edges": [][]any{{0, 1, "out", "in"}},
					}},
				},
			})
		}
		t.Fatalf("unexpected extra LLM call %d: %s", call, last)
		return "{}"
	}}
	meta := AIChatMeta{ProjectDirty: true}
	res := AIChatSendWithLLM(context.Background(), p, "用ESP做显示屏", testAICfg(), meta, script.fn)
	if res.ProjectChanged || p.Chip != oldChip {
		t.Fatalf("ESP request must not silently reuse current chip: chip=%s res=%+v", p.Chip, res)
	}
	card := aiLastCard(p)
	mustCard(card, t)
	if !aiCardHas(card, "ESP8266EX") || !card.AllowInput {
		t.Fatalf("expected clickable ESP model card with allowInput, got %+v", card)
	}
	if strings.Contains(strings.ToLower(card.Title), "stm32") {
		t.Fatalf("ESP card unexpectedly mentions STM32: %s", card.Title)
	}

	// Click through the card-driven multi-turn conversation.
	steps := []string{"ESP8266EX", "OLED", "I2C", "123", "16x16", "1"}
	for _, val := range steps {
		res = AIChatChooseWithLLM(context.Background(), p, val, testAICfg(), meta, script.fn)
	}
	card = aiLastCard(p)
	mustCard(card, t)
	if p.Chip != oldChip {
		t.Fatalf("chip changed before manual confirm: %s", p.Chip)
	}
	if !aiCardHas(card, "__confirm__") || !aiCardHas(card, "__save__") || !aiCardHas(card, "__cancel__") {
		t.Fatalf("expected high-risk confirm card, got %+v", card)
	}
	if !strings.Contains(card.Prompt, "未保存") || !strings.Contains(card.Prompt, "直接输入") {
		t.Fatalf("confirm card should mention unsaved changes and manual click, got: %s", card.Prompt)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Stage != "confirm" || p.AIChatFlow.Pending == nil {
		t.Fatalf("expected pending confirm flow, got %+v", p.AIChatFlow)
	}
	if p.AIChatFlow.Pending.Kind != "llm_actions" || len(p.AIChatFlow.Pending.Actions) != 1 {
		t.Fatalf("unexpected pending op: %+v", p.AIChatFlow.Pending)
	}
	if script.calls != 7 {
		t.Fatalf("LLM call count=%d want 7", script.calls)
	}

	// Typing "确认" must NOT execute, and must not call the LLM.
	callsBefore := script.calls
	res = AIChatSendWithLLM(context.Background(), p, "确认", testAICfg(), meta, script.fn)
	if script.calls != callsBefore {
		t.Fatalf("typed confirm should be intercepted locally without LLM call")
	}
	if p.Chip != oldChip || p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("typed confirm executed or cleared pending op: chip=%s flow=%+v res=%+v", p.Chip, p.AIChatFlow, res)
	}
	if !strings.Contains(res.Reply, "手动点击") {
		t.Fatalf("typed confirm reply should re-prompt manual click, got: %s", res.Reply)
	}

	// Save button only requests a save.
	res = AIChatChooseWithLLM(context.Background(), p, "__save__", testAICfg(), meta, script.fn)
	if !res.RequestSave || p.Chip != oldChip || p.AIChatFlow.Pending == nil {
		t.Fatalf("__save__ should request save without executing: res=%+v chip=%s", res, p.Chip)
	}

	// Clicking the confirm button executes the pending replace_project action.
	res = AIChatChooseWithLLM(context.Background(), p, "__confirm__", testAICfg(), meta, script.fn)
	if !res.ProjectChanged || !res.Replaced || p.Chip != "ESP8266EX" {
		t.Fatalf("confirm failed: chip=%s res=%+v", p.Chip, res)
	}
	if p.AIChatFlow != nil && p.AIChatFlow.Stage == "confirm" {
		t.Fatalf("pending flow should be cleared after confirm: %+v", p.AIChatFlow)
	}
	var initB, showB *Block
	for _, b := range p.Main().Blocks {
		switch b.Type {
		case "oled.init":
			initB = b
		case "oled.show":
			showB = b
		}
	}
	if initB == nil || showB == nil {
		t.Fatalf("generated ESP project missing OLED blocks: %+v", p.Main().Blocks)
	}
	if showB.Params["text"] != "123" || showB.Params["font"] != "16x16" || showB.Params["line"] != "1" {
		t.Fatalf("unexpected OLED show params: %+v", showB.Params)
	}
	if initB.Params["interface"] != "I2C" {
		t.Fatalf("unexpected OLED init params: %+v", initB.Params)
	}
	if p.History == nil || len(p.History.Nodes) < 2 {
		t.Fatalf("AI operation should be recorded in history: %+v", p.History)
	}
	last := p.History.Nodes[len(p.History.Nodes)-1]
	if last.Kind != "ai" {
		t.Fatalf("last history kind=%s want ai", last.Kind)
	}
	// Chat and history follow the project file round-trip.
	raw, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatalf("encode project: %v", err)
	}
	got, err := DecodeProjectFile(raw)
	if err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if len(got.AIChat) != len(p.AIChat) || len(got.AIChat) < 10 {
		t.Fatalf("chat not persisted with project: got %d want %d", len(got.AIChat), len(p.AIChat))
	}
	if got.History == nil || len(got.History.Nodes) < 2 {
		t.Fatalf("history not persisted: %+v", got.History)
	}
}

func TestAIChatHighRiskActionsRequireManualConfirm(t *testing.T) {
	p := NewProject("stm32_oled", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "123"
	p.AddEdge(main, initB.ID, "out", showB.ID, "in")

	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		switch call {
		case 1:
			// LLM mistakenly puts both high-risk and low-risk actions in actions.
			return aiJSON(map[string]any{
				"reply": "可以更新描述并切换芯片。",
				"actions": []map[string]any{
					{"type": "update_project_meta", "description": "切换前的描述"},
					{"type": "switch_chip", "chip": "ESP8266EX"},
				},
			})
		case 2:
			return aiJSON(map[string]any{
				"reply":   "已修改显示内容。",
				"actions": []map[string]any{{"type": "update_block", "blockId": showB.ID, "params": map[string]any{"text": "456"}}},
			})
		}
		t.Fatalf("unexpected call %d", call)
		return "{}"
	}}
	meta := AIChatMeta{ProjectDirty: true}
	res := AIChatSendWithLLM(context.Background(), p, "把芯片换成 ESP8266EX", testAICfg(), meta, script.fn)
	if !res.ProjectChanged || p.Description != "切换前的描述" {
		t.Fatalf("low-risk action should execute immediately: res=%+v desc=%s", res, p.Description)
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("high-risk switch_chip executed without manual click: %s", p.Chip)
	}
	card := aiLastCard(p)
	mustCard(card, t)
	if !aiCardHas(card, "__confirm__") {
		t.Fatalf("missing confirm card: %+v", card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil || p.AIChatFlow.Pending.Kind != "llm_actions" {
		t.Fatalf("expected llm_actions pending op, got %+v", p.AIChatFlow)
	}
	beforeNodes := len(p.History.Nodes)
	res = AIChatChooseWithLLM(context.Background(), p, "__confirm__", testAICfg(), meta, script.fn)
	if !res.ProjectChanged || p.Chip != "ESP8266EX" {
		t.Fatalf("switch_chip confirm failed: chip=%s res=%+v", p.Chip, res)
	}
	if len(p.History.Nodes) <= beforeNodes {
		t.Fatalf("confirm did not add history node: before=%d now=%d", beforeNodes, len(p.History.Nodes))
	}

	// Low-risk update_block executes directly and can be rolled back from history.
	prevCurrent := p.History.Current
	res = AIChatSendWithLLM(context.Background(), p, "修改显示内容改为 456", testAICfg(), meta, script.fn)
	if showB.Params["text"] != "456" {
		t.Fatalf("update_block failed: %+v", showB.Params)
	}
	if !RestoreHistoryNode(p, prevCurrent) {
		t.Fatalf("rollback after AI update failed")
	}
}

func TestAIChat8051NeverFallsBackToSTM32(t *testing.T) {
	p := NewProject("old", "STM32F103C8T6")
	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		system := messages[0]["content"]
		if call == 1 {
			if !strings.Contains(system, "STC89C52RC") {
				t.Fatalf("8051 candidate list should include concrete STC parts:\n%s", truncateText(system, 1500))
			}
			return aiJSON(map[string]any{
				"reply": "8051 有很多具体型号，请选择：",
				"card": map[string]any{
					"title":      "选择 8051 具体型号",
					"prompt":     "请选择完整型号：",
					"options":    []map[string]any{{"label": "STC89C52RC", "value": "STC89C52RC"}, {"label": "STC8H8K64U", "value": "STC8H8K64U"}},
					"allowInput": true,
				},
			})
		}
		return aiJSON(map[string]any{
			"reply": "将用 STC89C52RC 生成 OLED 工程，请确认。",
			"proposal": map[string]any{
				"title":   "重建工程（8051 · OLED）",
				"summary": "芯片：STC89C52RC · OLED I2C · 显示 XXX · 16x16 · 第 1 行",
				"actions": []map[string]any{{
					"type": "replace_project", "name": "stc_oled_xxx", "chip": "STC89C52RC",
					"blocks": []map[string]any{
						{"type": "oled.init", "params": map[string]any{"interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306", "width": "128", "height": "64"}},
						{"type": "oled.show", "params": map[string]any{"text": "XXX", "mode": "文本", "font": "16x16", "line": "1", "col": "0"}},
					},
					"edges": [][]any{{0, 1, "out", "in"}},
				}},
			},
		})
	}}
	res := AIChatSendWithLLM(context.Background(), p, "用8051做OLED显示XXX", testAICfg(), AIChatMeta{}, script.fn)
	if res.ProjectChanged || p.Chip != "STM32F103C8T6" {
		t.Fatalf("8051 request should ask first and not touch STM32: chip=%s res=%+v", p.Chip, res)
	}
	card := aiLastCard(p)
	mustCard(card, t)
	if !aiCardHas(card, "STC89C52RC") || strings.Contains(strings.ToLower(card.Title), "stm32") {
		t.Fatalf("bad 8051 card: %+v", card)
	}
	AIChatChooseWithLLM(context.Background(), p, "STC89C52RC", testAICfg(), AIChatMeta{}, script.fn)
	AIChatChooseWithLLM(context.Background(), p, "__confirm__", testAICfg(), AIChatMeta{}, script.fn)
	if p.Chip != "STC89C52RC" {
		t.Fatalf("8051 project chip=%s want STC89C52RC", p.Chip)
	}
	for _, b := range p.Main().Blocks {
		if b.Type == "oled.show" && b.Params["text"] != "XXX" {
			t.Fatalf("8051 OLED content changed: %+v", b.Params)
		}
	}
	gen := GenerateProject(p)
	for _, f := range gen.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			if strings.Contains(f.Content, "RTC") || strings.Contains(f.Content, "oled_show_time") {
				t.Fatalf("unexpected RTC/time display in generated file %s", f.Path)
			}
		}
	}
}

func TestAIChatMissingKeyReturnsSettingsHint(t *testing.T) {
	p := NewProject("p", "STM32F103C8T6")
	res := AIChatSendWithLLM(context.Background(), p, "用ESP做显示屏", AIConfig{Endpoint: "https://example.invalid/v1", APIKey: ""}, AIChatMeta{}, func(ctx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
		t.Fatalf("completion should not be called without API key")
		return "{}", nil
	})
	if !res.NeedsAISettings || !strings.Contains(res.Reply, "AI 设置") {
		t.Fatalf("missing key should hint AI settings: %+v", res)
	}
	last := p.AIChat[len(p.AIChat)-1]
	if last.Role != "assistant" || !strings.Contains(last.Content, "AI API Key") {
		t.Fatalf("missing key reply not appended: %+v", last)
	}
}

func TestAIChatAddBlocksRoutineAndLayoutActions(t *testing.T) {
	p := NewProject("oled", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "123"
	p.AddEdge(main, initB.ID, "out", showB.ID, "in")

	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		switch call {
		case 1:
			return aiJSON(map[string]any{
				"reply": "已在 OLED 后面加了一个 500ms 延时并整理布局。",
				"actions": []map[string]any{
					{"type": "add_blocks", "afterBlockId": showB.ID, "blocks": []map[string]any{{"type": "flow.delay", "params": map[string]any{"ms": "500"}}}},
					{"type": "layout"},
				},
			})
		case 2:
			return aiJSON(map[string]any{
				"reply": "已创建 blink 子程序并接在 OLED 后面。",
				"actions": []map[string]any{{
					"type": "add_routine", "name": "blink_twice", "signature": "void blink_twice(void)",
					"attachAfterOled": true,
					"blocks": []map[string]any{
						{"type": "gpio.toggle", "params": map[string]any{"pin": "PC13"}},
						{"type": "flow.delay", "params": map[string]any{"ms": "100"}},
					},
				}},
			})
		case 3:
			return `{"reply":"这是普通自然语言回复，不包含 JSON 动作。"}`
		}
		return `{"reply":"ok"}`
	}}
	res := AIChatSendWithLLM(context.Background(), p, "在OLED显示后面加一个500ms延时", testAICfg(), AIChatMeta{}, script.fn)
	if !res.ProjectChanged {
		t.Fatalf("add_blocks should change project: %+v", res)
	}
	var delay *Block
	for _, b := range p.Main().Blocks {
		if b.Type == "flow.delay" {
			delay = b
		}
	}
	if delay == nil || delay.Params["ms"] != "500" {
		t.Fatalf("added delay block missing/wrong: %+v", delay)
	}
	wiredAfterOLED := false
	for _, e := range p.Main().Edges {
		if e.From == showB.ID && e.FromPort == "out" && e.To == delay.ID {
			wiredAfterOLED = true
		}
	}
	if !wiredAfterOLED {
		t.Fatalf("added block not wired after OLED: %+v", p.Main().Edges)
	}
	res = AIChatSendWithLLM(context.Background(), p, "创建一个 blink_twice 子程序并自动接在 OLED 后面", testAICfg(), AIChatMeta{}, script.fn)
	if !res.ProjectChanged || res.RoutineID != "blink_twice" {
		t.Fatalf("add_routine result=%+v", res)
	}
	r := p.RoutineByID("blink_twice")
	if r == nil || len(r.Blocks) != 2 || r.Signature != "void blink_twice(void)" {
		t.Fatalf("add_routine wrong: %+v", r)
	}
	var callB *Block
	for _, b := range p.Main().Blocks {
		if b.Type == "call.routine" && b.Params["routine"] == r.ID {
			callB = b
		}
	}
	if callB == nil {
		t.Fatalf("add_routine did not auto-wire call after OLED: %+v", p.Main().Blocks)
	}
	// Plain text reply without JSON still shows up as an assistant message.
	res = AIChatSendWithLLM(context.Background(), p, "随便聊聊", testAICfg(), AIChatMeta{}, script.fn)
	if res.ProjectChanged || !strings.Contains(res.Reply, "普通自然语言回复") {
		t.Fatalf("plain reply handling failed: %+v", res)
	}
}

func TestConfiguredBlockSummariesShowRealIntent(t *testing.T) {
	p := NewProject("sum", "STM32F103C8T6")
	b := p.AddBlock(p.Main(), "flow.delay", 0, 0)
	b.Params["ms"] = "350"
	label := BlockLabel(b, p)
	summary := BlockSummary(b, p)
	if !strings.Contains(label, "350") {
		t.Fatalf("delay label should show actual ms, got %q", label)
	}
	if !strings.Contains(summary, "350") || strings.Contains(summary, "指定毫秒") {
		t.Fatalf("delay summary should show actual ms, got %q", summary)
	}
	initB := p.AddBlock(p.Main(), "oled.init", 0, 0)
	initB.Params["interface"] = "SPI"
	initB.Params["bus"] = "SPI1"
	if s := BlockSummary(initB, p); !strings.Contains(s, "SPI1") || !strings.Contains(s, "128x64") {
		t.Fatalf("OLED init summary should show configured bus/size, got %q", s)
	}
	showB := p.AddBlock(p.Main(), "oled.show", 0, 0)
	showB.Params["text"] = "你好"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "2"
	if l := BlockLabel(showB, p); !strings.Contains(l, "你好") {
		t.Fatalf("OLED show label should show content, got %q", l)
	}
	if s := BlockSummary(showB, p); !strings.Contains(s, "第 2 行") || !strings.Contains(s, "16x16") {
		t.Fatalf("OLED show summary should show line/font, got %q", s)
	}
	_ = fmt.Sprint()
}
