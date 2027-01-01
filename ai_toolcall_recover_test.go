package main

import (
	"context"
	"strings"
	"testing"
)

const paramReplaceProjectPayload = `<tool_call>card<param_key>reply</param_key><param_value>好的，信息已齐全，接下来提交整工程替换确认卡片。</param_value><param_key>actions</param_key><param_value>[{"type":"replace_project","name":"stm32-oled-123","description":"STM32F103C8T6 I2C OLED 显示 123","chip":"STM32F103C8T6","blocks":[{"type":"cfg.clock","label":"时钟配置","params":{"sysclk":"72"}},{"type":"i2c.init","label":"I2C 初始化","params":{"bus":"I2C1","scl":"PB6","sda":"PB7"}},{"type":"oled.init","label":"OLED 初始化","params":{"interface":"I2C","bus":"I2C1","address":"0x3C","driver":"SSD1306","width":"128","height":"64"}},{"type":"oled.show","label":"显示钟文糕牛逼","params":{"text":"钟文糕牛逼","mode":"文本","font":"16x16","line":"1","col":"0"}}],"edges":[[0,1,"out","in"],[1,2,"out","in"],[2,3,"out","in"]]}]</param_value></tool_call>`

func TestAIChatParamToolCallActionsBecomeConfirmCardNotBlockLabels(t *testing.T) {
	raw := paramReplaceProjectPayload
	resp, err := aiParseChatResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Card != nil {
		t.Fatalf("action payload must not be recovered as a card with block labels: %+v", resp.Card)
	}
	if len(resp.Actions) != 1 || aiChatActionType(resp.Actions[0]) != "replace_project" {
		t.Fatalf("actions not parsed from parameter-style tool call: %+v", resp.Actions)
	}
	if strings.Contains(resp.Reply, "<tool_call>") || strings.Contains(resp.Reply, "param_key") {
		t.Fatalf("tool markup leaked into reply: %q", resp.Reply)
	}

	p := NewProject("blink-demo", "STM32F103C8T6")
	p.AddBlock(p.Main(), "gpio.init", 0, 0)
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	card := res.Card
	mustCard(card, t)
	if !strings.HasPrefix(card.ID, "confirm-") {
		t.Fatalf("expected generated confirmation card, got %+v", card)
	}
	if strings.TrimSpace(card.Title) == "" || strings.TrimSpace(card.Prompt) == "" {
		t.Fatalf("confirmation card must explain the action, got %+v", card)
	}
	if !aiCardHas(card, "__confirm__") || !aiCardHas(card, "__save__") || !aiCardHas(card, "__cancel__") {
		t.Fatalf("confirmation card missing confirm/save/cancel, got %+v", card.Options)
	}
	for _, o := range card.Options {
		if o.Label == "时钟配置" || o.Label == "I2C 初始化" || o.Label == "OLED 初始化" || o.Label == "显示钟文糕牛逼" {
			t.Fatalf("block label rendered as a card button: %+v", card.Options)
		}
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Stage != "confirm" || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending confirmation flow not established: %+v", p.AIChatFlow)
	}
	oldBlocks := len(p.Main().Blocks)
	// Clicking confirm must execute without another LLM round-trip.
	res = AIChatChooseWithLLM(context.Background(), p, "__confirm__", testAICfg(), AIChatMeta{}, func(ctx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
		t.Fatalf("confirm click must not call the LLM")
		return "", nil
	})
	if !res.ProjectChanged || !res.Replaced {
		t.Fatalf("confirm click did not replace project: %+v (oldBlocks=%d)", res, oldBlocks)
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("chip = %q", p.Chip)
	}
	labels := map[string]bool{}
	types := map[string]bool{}
	var showText string
	var showLabel string
	for _, b := range p.Main().Blocks {
		types[b.Type] = true
		labels[BlockLabel(b, p)] = true
		if b.Type == "oled.show" {
			showText = b.Params["text"]
			showLabel = BlockLabel(b, p)
		}
	}
	for _, want := range []string{"cfg.clock", "i2c.init", "oled.init", "oled.show"} {
		if !types[want] {
			t.Fatalf("rebuilt project missing block type %q: %#v", want, types)
		}
	}
	if showText != "钟文糕牛逼" || !strings.Contains(showLabel, "钟文糕牛逼") {
		t.Fatalf("oled.show content not preserved: text=%q label=%q", showText, showLabel)
	}
	if !labels["时钟配置"] {
		t.Fatalf("custom cfg.clock label lost: %#v", labels)
	}
	if p.AIChatFlow != nil && p.AIChatFlow.Stage == "confirm" {
		t.Fatalf("confirm flow should be cleared after clicking confirm: %+v", p.AIChatFlow)
	}
}

func TestAIChatParamToolCallCardAndToolMarkupStripping(t *testing.T) {
	cardRaw := `<tool_call>card<param_key>reply</param_key><param_value>请选择字库尺寸。</param_value><param_key>title</param_key><param_value>选择字库尺寸</param_value><param_key>prompt</param_key><param_value>中英文点阵会自动生成并导入工程。</param_value><param_key>options</param_key><param_value>[{"label":"16x16 字库","value":"16x16"},{"label":"8x8 字库","value":"8x8"}]</param_value><param_key>allowInput</param_key><param_value>true</param_value></tool_call>`
	resp, err := aiParseChatResponse(cardRaw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Card == nil || resp.Card.Title != "选择字库尺寸" || len(resp.Card.Options) != 2 || !resp.Card.AllowInput {
		t.Fatalf("param-style card not recovered correctly: %+v", resp.Card)
	}
	if resp.Card.Options[0].Value != "16x16" || resp.Card.Options[1].Label != "8x8 字库" {
		t.Fatalf("card options = %+v", resp.Card.Options)
	}

	bogus := `我来帮你用 STM32 做 OLED 显示 123。当前工程芯片是 STM32F103C8T6，可以直接沿用。

先确认显示屏外设和接口：<tool_call>bash<param_key>command</param_key><param_value>echo "OLED display project setup"</param_value></tool_call>，然后继续：

请选择字库大小：<tool_call>bash<param_key>command</param_key><param_value>echo "OLED I2C setup - fontselection"</param_value></tool_call>`
	clean := aiStripChatContextArtifacts(bogus)
	for _, bad := range []string{"<tool_call", "</tool_call", "param_key", "param_value", "bash", "echo ", "fontselection"} {
		if strings.Contains(clean, bad) {
			t.Fatalf("tool markup or command leaked (%q) in %q", bad, clean)
		}
	}
	if !strings.Contains(clean, "STM32 做 OLED 显示 123") || !strings.Contains(clean, "请选择字库大小") {
		t.Fatalf("visible prose was lost while stripping tool markup: %q", clean)
	}
	if !aiChatNeedsJSONRetry(bogus) {
		t.Fatalf("broken bash tool call must trigger a JSON repair retry")
	}
	// Even if the repair retry also fails, the visible fallback must be clean
	// and still offer clickable choices for the final question.
	fallbackResp, err := aiParseChatResponse(bogus)
	if err != nil {
		t.Fatal(err)
	}
	if fallbackResp.Card == nil || len(fallbackResp.Card.Options) < 2 || fallbackResp.Card.Options[0].Value != "16x16" {
		t.Fatalf("font question fallback card missing: %+v", fallbackResp.Card)
	}
	if strings.Contains(fallbackResp.Reply, "<tool_call") || strings.Contains(fallbackResp.Reply, "param_key") {
		t.Fatalf("fallback reply leaked markup: %q", fallbackResp.Reply)
	}
}

func TestAIChatRetriesPlainConfirmationProseThenShowsRebuildCard(t *testing.T) {
	p := NewProject("blink-demo", "STM32F103C8T6")
	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		if call == 1 {
			return "好的，显示行号已确认为 **第 1 行**。\n\n信息已齐全，接下来确认是否重建当前工程。"
		}
		last := lastChatUser(messages)
		if !strings.Contains(last, "合法 JSON") || !strings.Contains(last, "proposal") {
			t.Fatalf("repair prompt should require structured proposal/card JSON, got: %s", last)
		}
		return `{"reply":"好的，确认后重建工程。","proposal":{"title":"重建工程（STM32 · OLED 显示 123）","summary":"芯片：STM32F103C8T6\n外设：OLED\n接口：I2C\n显示内容：123","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"stm32-oled-123","chip":"STM32F103C8T6","blocks":[{"type":"cfg.clock","label":"时钟配置"},{"type":"i2c.init","label":"I2C 初始化","params":{"bus":"I2C1","scl":"PB6","sda":"PB7"}},{"type":"oled.init","label":"OLED 初始化","params":{"interface":"I2C","bus":"I2C1","address":"0x3C","driver":"SSD1306","width":"128","height":"64"}},{"type":"oled.show","label":"显示 123","params":{"text":"123","mode":"文本","font":"16x16","line":"1","col":"0"}}],"edges":[[0,1,"out","in"],[1,2,"out","in"],[2,3,"out","in"]]}]}}`
	}}
	res := AIChatSendWithLLM(context.Background(), p, "确认", testAICfg(), AIChatMeta{}, script.fn)
	if script.calls != 2 {
		t.Fatalf("expected one repair retry for prose confirmation, calls=%d", script.calls)
	}
	if res.Card == nil || !aiCardHas(res.Card, "__confirm__") {
		t.Fatalf("expected high-risk confirmation card after repair, got %+v", res.Card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Stage != "confirm" || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending flow missing: %+v", p.AIChatFlow)
	}

	// A bogus bash tool-call answer gets the same repair path; the final
	// visible reply never contains markup.
	script2 := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		if call == 1 {
			return "先确认显示屏外设和接口：<tool_call>bash<param_key>command</param_key><param_value>echo \"OLED display project setup\"</param_value></tool_call>"
		}
		return `{"reply":"请选择字库尺寸。","card":{"title":"选择字库尺寸","prompt":"中英文点阵会自动生成并导入工程。","options":[{"label":"16x16 字库","value":"16x16"},{"label":"8x8 字库","value":"8x8"}],"allowInput":true}}`
	}}
	res2 := AIChatSendWithLLM(context.Background(), p, "用 STM32 做 OLED 显示 123", testAICfg(), AIChatMeta{}, script2.fn)
	if script2.calls != 2 {
		t.Fatalf("expected bash tool call repair retry, calls=%d", script2.calls)
	}
	if res2.Card == nil || len(res2.Card.Options) != 2 || res2.Card.Title != "选择字库尺寸" {
		t.Fatalf("repaired card not shown: %+v", res2.Card)
	}
	if strings.Contains(res2.Reply, "<tool_call") || strings.Contains(res2.Reply, "param_key") {
		t.Fatalf("tool markup leaked: %q", res2.Reply)
	}
}

func TestAIChatLooseCardNeverReadsActionBlockLabels(t *testing.T) {
	payload := `{"type":"replace_project","chip":"STM32F103C8T6","blocks":[{"type":"cfg.clock","label":"时钟配置"},{"type":"i2c.init","label":"I2C 初始化"},{"type":"oled.init","label":"OLED 初始化"},{"type":"oled.show","label":"显示钟文糕牛逼"}],"edges":[]}`
	if c := aiParseLooseCardText(payload, false); c != nil {
		t.Fatalf("action payload must not become a card: %+v", c)
	}
	if opts := aiLooseOptionsFromText(payload); len(opts) != 0 {
		t.Fatalf("block labels parsed as options: %+v", opts)
	}
	// A normal malformed card payload that has a real options array still parses.
	okPayload := `{"bad":true, "options":[{"label":"I2C","value":"I2C"},{"label":"SPI","value":"SPI"}]}`
	if opts := aiLooseOptionsFromText(okPayload); len(opts) != 2 || opts[0].Label != "I2C" {
		t.Fatalf("real options payload should still parse: %+v", opts)
	}
}

func TestAIChatParamToolCallProposalRecovered(t *testing.T) {
	raw := `<tool_call>proposal<param_key>title</param_key><param_value>替换工程：OLED</param_value><param_key>summary</param_key><param_value>STM32 + OLED</param_value><param_key>confirmLabel</param_key><param_value>确认替换</param_value><param_key>actions</param_key><param_value>[{"type":"replace_project","name":"oled-demo","chip":"STM32F103C8T6","blocks":[{"type":"oled.init","label":"OLED 初始化","params":{"interface":"I2C","bus":"I2C1","address":"0x3C","driver":"SSD1306","width":"128","height":"64"}}],"edges":[]}]</param_value></tool_call>`
	resp, err := aiParseChatResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Proposal == nil || len(resp.Proposal.Actions) != 1 || resp.Proposal.ConfirmLabel != "确认替换" {
		t.Fatalf("param-style proposal not recovered: %+v", resp)
	}
	if strings.Contains(resp.Reply, "<tool_call") || strings.Contains(resp.Reply, "param_key") {
		t.Fatalf("markup leaked: %q", resp.Reply)
	}
}
