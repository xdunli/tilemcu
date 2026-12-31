package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func reproOledTranscriptProject() *Project {
	p := NewProject("blink-demo", "STM32F103C8T6")
	msgs := []AIChatMessage{
		{Role: "user", Kind: "text", Content: "用GD32显示撸狗"},
		{Role: "assistant", Kind: "card", Content: "好的，你想用 GD32 芯片做一个“撸狗”相关的工程。我先确认一下芯片型号：\n\n请选择 GD32 芯片型号",
			Card: &AIChatCard{Title: "GD32 芯片型号选择", Prompt: "请选择你要使用的 GD32 芯片型号", Options: []AIChatOption{
				{Label: "GD32F103C8T6", Value: "GD32F103C8T6"}, {Label: "GD32F103RCT6", Value: "GD32F103RCT6"},
			}}},
		{Role: "user", Kind: "choice", Content: "点击：GD32F103C8T6"},
		{Role: "assistant", Kind: "card", Content: "好的，芯片确定为 **GD32F103C8T6**。\n\n请选择外设和接口",
			Card: &AIChatCard{Title: "请选择外设和接口", Options: []AIChatOption{
				{Label: "OLED（I2C）", Value: "OLED:I2C"}, {Label: "OLED（SPI）", Value: "OLED:SPI"}, {Label: "LCD", Value: "LCD"},
			}}},
		{Role: "user", Kind: "choice", Content: "点击：OLED（I2C）（OLED:I2C）"},
		{Role: "assistant", Kind: "card", Content: "好的，外设确定为 **OLED（I2C）**。\n\n接下来确认显示内容：\n\n请选择显示内容",
			Card: &AIChatCard{Title: "请选择显示内容", Options: []AIChatOption{
				{Label: "123", Value: "123"}, {Label: "Hello", Value: "Hello"}, {Label: "时间", Value: "时间"},
			}}},
		{Role: "user", Kind: "text", Content: "撸狗"},
		{Role: "assistant", Kind: "card", Content: "好的，显示内容确定为 **“撸狗”**。\n\n接下来确认字库字号：\n\n请选择字库字号",
			Card: &AIChatCard{Title: "请选择字库字号", Options: []AIChatOption{
				{Label: "16x16 字库（清晰，中英文）", Value: "16x16"},
				{Label: "8x8 字库（紧凑小字）", Value: "8x8"},
				{Label: "8x16 字库（平衡）", Value: "8x16"},
			}}},
		{Role: "user", Kind: "choice", Content: "点击：16x16 字库（清晰，中英文）（16x16）"},
		{Role: "assistant", Kind: "card", Content: "好的，字库确定为 **16x16**。\n\n最后确认显示行号：\n\n**OLED 128x64 屏幕，16x16 字库一行可显示 8 个汉字，“撸狗”两个字显示在第 1 行。**\n\n请选择显示行号",
			Card: &AIChatCard{Title: "请选择显示行号", Options: []AIChatOption{
				{Label: "第 1 行", Value: "1"}, {Label: "第 2 行", Value: "2"},
			}}},
		{Role: "user", Kind: "choice", Content: "点击：撸狗”两个字显示在第 1 行"},
		{Role: "assistant", Kind: "card", Content: "好的，信息齐全：\n\n- **芯片**：GD32F103C8T6\n- **外设**：OLED（I2C）\n- **显示内容**：撸狗\n- **字库**：16x16\n- **行号**：第 1 行\n\n由于当前工程非空（blink-demo），需要先确认是否重建工程：\n\n**当前工程是 blink-demo（LED 闪烁），要新建“撸狗”OLED 显示工程，需要替换当前工程。**\n\n请选择操作方式",
			Card: &AIChatCard{Title: "请选择操作方式", Options: []AIChatOption{
				{Label: "芯片**：GD32F103C8T6", Value: "芯片**：GD32F103C8T6"},
				{Label: "外设**：OLED（I2C）", Value: "外设**：OLED（I2C）"},
			}}},
	}
	p.AIChat = msgs
	return p
}

func TestAIChatRebuildReproAffirmativeRecoversAndExecutes(t *testing.T) {
	p := reproOledTranscriptProject()
	// Simulate the exact broken old transcript where card-12/14 had leaked
	// bullet options; inference must still read the confirmed values.
	flow, ok := aiInferOledFlowFromChat(p)
	if !ok {
		t.Fatalf("inference failed for repro transcript")
	}
	if flow.Chip != "GD32F103C8T6" || flow.Interface != "I2C" || flow.Content != "撸狗" || flow.Font != "16x16" || flow.Line != "1" {
		t.Fatalf("unexpected inferred flow: %+v", flow)
	}

	calls := 0
	complete := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		calls++
		t.Fatalf("completion must not be called when confirming rebuild; messages=%d", len(msgs))
		return "", nil
	}
	res := AIChatSendWithLLM(context.Background(), p, "好", testAICfg(), AIChatMeta{}, complete)
	if calls != 0 {
		t.Fatalf("LLM used for affirmative rebuild: calls=%d", calls)
	}
	if res.Card == nil || len(res.Card.Options) == 0 || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("expected manual confirmation card, got %+v", res.Card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Stage != "confirm" || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending proposal not persisted: %+v", p.AIChatFlow)
	}

	res = AIChatChooseWithLLM(context.Background(), p, "__confirm__", testAICfg(), AIChatMeta{}, complete)
	if calls != 0 {
		t.Fatalf("LLM used for clicking confirm: calls=%d", calls)
	}
	if !res.ProjectChanged || !res.Replaced {
		t.Fatalf("confirm did not replace project: %+v", res)
	}
	if p.Chip != "GD32F103C8T6" {
		t.Fatalf("chip not replaced: %s", p.Chip)
	}
	main := p.Main()
	var initBlk, showBlk *Block
	for _, b := range main.Blocks {
		switch b.Type {
		case "oled.init":
			initBlk = b
		case "oled.show":
			showBlk = b
		}
	}
	if initBlk == nil || showBlk == nil {
		t.Fatalf("OLED blocks missing after rebuild: %+v", main.Blocks)
	}
	if initBlk.Params["interface"] != "I2C" {
		t.Fatalf("OLED interface=%v want I2C", initBlk.Params["interface"])
	}
	if showBlk.Params["text"] != "撸狗" || showBlk.Params["font"] != "16x16" || showBlk.Params["line"] != "1" {
		t.Fatalf("OLED show params mismatch: %+v", showBlk.Params)
	}
	if len(main.Edges) == 0 {
		t.Fatalf("OLED init -> show edge missing")
	}
	gen := GenerateProject(p)
	if len(gen.Files) == 0 {
		t.Fatalf("project generation produced no files")
	}
}

func TestAIChatRebuildBrokenCardClickRecoversWithoutLLM(t *testing.T) {
	p := reproOledTranscriptProject()
	calls := 0
	complete := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		calls++
		t.Fatalf("completion must not be called for broken rebuild card click")
		return "", nil
	}
	res := AIChatChooseWithLLM(context.Background(), p, "芯片**：GD32F103C8T6", testAICfg(), AIChatMeta{}, complete)
	if calls != 0 {
		t.Fatalf("LLM called %d times", calls)
	}
	if res.Card == nil || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("expected confirm card, got %+v", res.Card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending op missing")
	}
}

func TestAIChatApplyCompletionRecoversPlainRebuildProse(t *testing.T) {
	p := reproOledTranscriptProject()
	p.AIChat = p.AIChat[:len(p.AIChat)-1] // drop the broken old assistant card
	raw := `好的，信息齐全：

- **芯片**：GD32F103C8T6
- **外设**：OLED（I2C）
- **显示内容**：撸狗
- **字库**：16x16
- **行号**：第 1 行

由于当前工程非空（blink-demo），需要先确认是否重建工程：

**当前工程是 blink-demo（LED 闪烁），要新建“撸狗”OLED 显示工程，需要替换当前工程。**

请选择操作方式`
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if res.Card == nil {
		t.Fatalf("plain rebuild confirmation should recover a real card, got reply=%q", res.Reply)
	}
	if len(res.Card.Options) == 0 || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("expected confirm option, got %+v", res.Card.Options)
	}
	for _, o := range res.Card.Options {
		if strings.Contains(o.Label, "**") || strings.Contains(o.Label, "芯片") || strings.Contains(o.Label, "外设") {
			t.Fatalf("summary bullet leaked into options: %+v", res.Card.Options)
		}
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending proposal missing after plain prose recovery")
	}
}

func TestAIChatPlainBulletsNoLongerBecomeOptions(t *testing.T) {
	card12 := "好的，字库确定为 **16x16**。\n\n最后确认显示行号：\n\n**OLED 128x64 屏幕，16x16 字库一行可显示 8 个汉字，“撸狗”两个字显示在第 1 行。**\n\n请选择显示行号"
	_, card := aiNormalizePlainReply(card12)
	if card != nil {
		for _, o := range card.Options {
			if strings.Contains(o.Label, "**") || strings.Contains(o.Label, "OLED 128x64") || strings.Contains(o.Label, "个字") {
				t.Fatalf("explanation leaked into line options: %+v", card.Options)
			}
		}
	}
	card14 := "好的，信息齐全：\n\n- **芯片**：GD32F103C8T6\n- **外设**：OLED（I2C）\n- **显示内容**：撸狗\n- **字库**：16x16\n- **行号**：第 1 行\n\n由于当前工程非空（blink-demo），需要先确认是否重建工程：\n\n请选择操作方式"
	_, card = aiNormalizePlainReply(card14)
	if card != nil {
		for _, o := range card.Options {
			if strings.Contains(o.Label, "**") {
				t.Fatalf("summary bullet leaked into options: %+v", card.Options)
			}
		}
	}
}

func TestAIChatPendingConfirmAffirmativeDoesNotLeakToLLM(t *testing.T) {
	p := reproOledTranscriptProject()
	// Build the pending proposal first via affirmative interception.
	noLLM := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		t.Fatalf("LLM must not be called while pending confirmation is active")
		return "", nil
	}
	_ = AIChatSendWithLLM(context.Background(), p, "好", testAICfg(), AIChatMeta{}, noLLM)
	res := AIChatSendWithLLM(context.Background(), p, "好", testAICfg(), AIChatMeta{}, noLLM)
	if res.Card == nil || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("text confirmation must re-prompt button card, got %+v", res)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending op was lost after text confirmation")
	}
}

func TestAIChatProposalHasRealBlocksAndEdges(t *testing.T) {
	p := reproOledTranscriptProject()
	res := AIChatApplyCompletion(p, "请选择操作方式：重建还是取消？", AIChatMeta{})
	if res.Card == nil || p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("proposal not built: %+v", res)
	}
	op := p.AIChatFlow.Pending
	if op.Kind != "llm_actions" || len(op.Actions) != 1 {
		t.Fatalf("unexpected pending op: %+v", op)
	}
	raw, _ := json.Marshal(op.Actions[0]["blocks"])
	if !strings.Contains(string(raw), "oled.init") || !strings.Contains(string(raw), "oled.show") || !strings.Contains(string(raw), "撸狗") {
		t.Fatalf("replace action blocks missing OLED content: %s", raw)
	}
}

func TestAIChatBrowserProxyRetriesHTTP500AndSucceeds(t *testing.T) {
	calls := 0
	fakePost := func(ctx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool) (int, []byte, error) {
		calls++
		if calls == 1 {
			return 500, []byte(`{"path":"/aipaas/lm/api/plan/v1/chat/completions","code":"10019999","message":"内部错误，请联系管理员"}`), nil
		}
		return 200, []byte(`{"choices":[{"message":{"content":"{\"reply\":\"恢复成功\"}"}}]}`), nil
	}
	content, err := callAIBrowserChatWith(context.Background(), testAICfg(), []map[string]string{{"role": "user", "content": "hi"}},
		"http://127.0.0.1:8080/", fakePost, func(path string) string { return "http://127.0.0.1:8080" + path })
	if err != nil {
		t.Fatalf("HTTP 500 should be retried and succeed: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 attempts (500 then 200), got %d", calls)
	}
	if !strings.Contains(content, "恢复成功") {
		t.Fatalf("unexpected content: %q", content)
	}
}

func TestAIChatSavedHTTP500TranscriptRecoversOnRetry(t *testing.T) {
	p := reproOledTranscriptProject()
	// Append the failed turn exactly as persisted in the user's blink-demo.tilemcu.
	p.AIChat = append(p.AIChat,
		AIChatMessage{Role: "user", Kind: "text", Content: "好"},
		AIChatMessage{Role: "assistant", Kind: "text", Content: "AI 请求失败：AI 接口返回 HTTP 500：{\"message\":\"内部错误，请联系管理员\"}\n\n本次 AI 请求的原始返回、HTTP 状态与代理尝试已记录到工程 aiDebug 字段。"},
	)
	calls := 0
	complete := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		calls++
		t.Fatalf("retry after saved HTTP 500 must not call the LLM")
		return "", nil
	}
	res := AIChatSendWithLLM(context.Background(), p, "好", testAICfg(), AIChatMeta{}, complete)
	if calls != 0 {
		t.Fatalf("LLM called %d times", calls)
	}
	if res.Card == nil || len(res.Card.Options) == 0 || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("saved failed transcript did not recover a confirm card: %+v", res)
	}
}

func TestAIChatGenericRebuildUartConfirmAndSnapshot(t *testing.T) {
	p := NewProject("old-demo", "STM32F103C8T6")
	p.AIChat = []AIChatMessage{
		{Role: "user", Kind: "text", Content: "用STM32F103C8T6做串口输出Hello"},
		{Role: "assistant", Kind: "text", Content: "由于当前工程非空，需要先确认是否重建工程，请选择操作方式"},
	}
	noLLM := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		t.Fatalf("LLM must not be called for deterministic UART rebuild")
		return "", nil
	}
	res := AIChatSendWithLLM(context.Background(), p, "好", testAICfg(), AIChatMeta{}, noLLM)
	if res.Card == nil || p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("UART rebuild proposal missing: %+v", res)
	}
	hasPreview := false
	for _, opt := range res.Card.Options {
		if opt.Value == "__preview__" {
			hasPreview = true
		}
	}
	if hasPreview {
		t.Fatalf("proposal card should not expose deprecated preview option: %+v", res.Card.Options)
	}
	if !strings.Contains(res.Card.Prompt, "引脚占用") {
		t.Fatalf("proposal should show pin summary: %q", res.Card.Prompt)
	}
	raw, _ := json.Marshal(p.AIChatFlow.Pending.Actions[0]["blocks"])
	if !strings.Contains(string(raw), "uart.init") || !strings.Contains(string(raw), "uart.send") || !strings.Contains(string(raw), "Hello") {
		t.Fatalf("UART blocks not built: %s", raw)
	}

	// The old "预览生成文件" button was removed because it only repeated a text
	// summary without showing an actual preview; confirm directly.
	before := len(p.Main().Blocks)
	rawPreview, _ := json.Marshal(p.AIChatFlow.Pending.Actions[0]["blocks"])
	if !strings.Contains(string(rawPreview), "uart.send") {
		t.Fatalf("pending proposal blocks missing: %s", rawPreview)
	}
	if len(p.Main().Blocks) != before || p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending proposal modified project or cleared pending op")
	}

	res = AIChatChooseWithLLM(context.Background(), p, "__confirm__", testAICfg(), AIChatMeta{}, noLLM)
	if !res.ProjectChanged || !res.Replaced {
		t.Fatalf("confirm did not replace project: %+v", res)
	}
	foundSend := false
	for _, b := range p.Main().Blocks {
		if b.Type == "uart.send" && strings.Contains(b.Params["data"], "Hello") {
			foundSend = true
		}
	}
	if !foundSend {
		t.Fatalf("UART send block missing after confirm: %+v", p.Main().Blocks)
	}
	if !strings.Contains(res.Reply, "替换前快照") {
		t.Fatalf("reply should mention automatic pre-replace snapshot: %q", res.Reply)
	}
}

func TestAIChatGenericRebuildTemplateFromTranscript(t *testing.T) {
	p := NewProject("old-demo", "STM32F103C8T6")
	p.AIChat = []AIChatMessage{
		{Role: "user", Kind: "text", Content: "用STM32F103C8T6做DHT11温湿度OLED显示"},
		{Role: "assistant", Kind: "text", Content: "当前工程非空，需要替换当前工程，请选择操作方式"},
	}
	noLLM := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		t.Fatalf("LLM must not be called for template fallback rebuild")
		return "", nil
	}
	res := AIChatSendWithLLM(context.Background(), p, "好", testAICfg(), AIChatMeta{}, noLLM)
	if res.Card == nil || p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("template rebuild proposal missing: %+v", res)
	}
	raw, _ := json.Marshal(p.AIChatFlow.Pending.Actions[0])
	if !strings.Contains(string(raw), "replace_project") || !strings.Contains(strings.ToLower(string(raw)), "dht11") {
		t.Fatalf("expected DHT11 template proposal, got: %s", raw)
	}
	if !strings.Contains(res.Reply, "温湿度") && !strings.Contains(res.Reply, "模板") {
		t.Fatalf("unexpected template reply: %q", res.Reply)
	}
}

func TestAIChatStaleCardChoiceRejectedLocally(t *testing.T) {
	p := NewProject("test", "STM32F103C8T6")
	p.AIChat = []AIChatMessage{
		{Role: "assistant", Kind: "card", Content: "请选择外设",
			Card: &AIChatCard{Title: "外设选择", Options: []AIChatOption{{Label: "OLED（I2C）", Value: "OLED:I2C"}}}},
		{Role: "user", Kind: "choice", Content: "点击：OLED（I2C）（OLED:I2C）"},
		{Role: "assistant", Kind: "card", Content: "请选择行号",
			Card: &AIChatCard{Title: "行号选择", Options: []AIChatOption{{Label: "第 1 行", Value: "1"}}}},
	}
	calls := 0
	complete := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		calls++
		return `{"reply":"不应被调用"}`, nil
	}
	res := AIChatChooseWithLLM(context.Background(), p, "OLED:I2C", testAICfg(), AIChatMeta{}, complete)
	if calls != 0 {
		t.Fatalf("stale card click reached LLM: calls=%d", calls)
	}
	if !strings.Contains(res.Reply, "过期") && !strings.Contains(res.Reply, "失效") {
		t.Fatalf("stale card reply should explain expiry: %q", res.Reply)
	}
}

func TestAIChatClarificationPlainTextSkipsJSONRepair(t *testing.T) {
	if aiChatNeedsJSONRetry("请选择外设和接口类型：OLED I2C 还是 OLED SPI？") {
		t.Fatalf("plain clarification question should not force another JSON repair call")
	}
	if !aiChatNeedsJSONRetry("确认后请回复“好”，我会重建当前工程。") {
		t.Fatalf("final confirmation prose should still request a structured retry")
	}
}
