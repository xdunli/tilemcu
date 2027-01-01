package app

import (
	"context"
	"strings"
	"testing"
)

const dirtyWarningReply = "好的。\n\n⚠ 当前工程有未保存修改，建议先保存再确认执行。"

func TestDirtyWarningPlainReplyRetriesIntoConfirmCard(t *testing.T) {
	p := NewProject("oled-dirty", "STM32F103C8T6")
	aiAppendMessage(p, "user", "用 STM32 做 OLED 显示 123", "text", nil)
	aiAppendMessage(p, "assistant",
		"已准备方案。\n\n⚠ 当前工程有未保存修改，建议先保存再确认执行。\n\n待确认操作：重建工程",
		"card", &AIChatCard{Title: "确认重建工程", Options: []AIChatOption{{Label: "确认替换", Value: "__confirm__"}}})

	// App-generated suffix lines must not be replayed to the model, otherwise it
	// learns to answer with the warning line alone.
	msgs := AIChatBuildRequestMessages(p, AIChatMeta{ProjectDirty: true})
	for _, m := range msgs {
		if m["role"] == "assistant" {
			if strings.Contains(m["content"], "待确认操作：") || strings.Contains(m["content"], "当前工程有未保存修改") {
				t.Fatalf("assistant history leaked app-generated suffix: %q", m["content"])
			}
		}
	}

	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		if call == 1 {
			return dirtyWarningReply
		}
		last := lastChatUser(messages)
		if !strings.Contains(last, "proposal") || !strings.Contains(last, "card") {
			t.Fatalf("dirty-warning repair must demand JSON card/proposal, got: %s", last)
		}
		return `{"reply":"好的。","proposal":{"title":"重建工程：OLED 显示 123","summary":"STM32F103C8T6 + I2C OLED","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"oled_123","chip":"STM32F103C8T6","blocks":[{"type":"i2c.init","params":{"bus":"I2C1","scl":"PB6","sda":"PB7"}},{"type":"oled.init","params":{"interface":"I2C","bus":"I2C1","address":"0x3C","driver":"SSD1306","width":"128","height":"64"}},{"type":"oled.show","params":{"text":"123","mode":"文本","font":"16x16","line":"1","col":"0"}}],"edges":[[0,1,"out","in"],[1,2,"out","in"]]}]}}`
	}}
	meta := AIChatMeta{ProjectDirty: true}
	res := AIChatSendWithLLM(context.Background(), p, "确认并重建工程", testAICfg(), meta, script.fn)
	if script.calls != 2 {
		t.Fatalf("dirty warning text must trigger one JSON retry, calls=%d", script.calls)
	}
	if res.Card == nil || len(res.Card.Options) < 3 || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("expected confirmation card, reply=%q card=%+v", res.Reply, res.Card)
	}
	if aiReplyIsBareAck(res.Reply) || strings.TrimSpace(res.Reply) == "好的。" {
		t.Fatalf("bare ack must not be shown with the confirm card: %q", res.Reply)
	}
	if !strings.Contains(res.Reply, "待确认操作：重建工程：OLED 显示 123") ||
		!strings.Contains(res.Reply, "当前工程有未保存修改") {
		t.Fatalf("reply should explain pending op and dirty warning: %q", res.Reply)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Stage != "confirm" || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending proposal missing: %+v", p.AIChatFlow)
	}
	lastMsg := p.AIChat[len(p.AIChat)-1]
	if lastMsg.Card == nil || lastMsg.Kind != "card" {
		t.Fatalf("last message must persist clickable confirm card: %+v", lastMsg)
	}
}

func TestDirtyWarningDeadEndStillShowsExecutableCard(t *testing.T) {
	p := NewProject("oled-dirty-fallback", "STM32F103C8T6")
	alwaysWarn := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		return dirtyWarningReply, nil
	}
	meta := AIChatMeta{ProjectDirty: true}
	res := AIChatSendWithLLM(context.Background(), p, "用 STM32 做 OLED 显示 123", testAICfg(), meta, alwaysWarn)
	if res.Card == nil || len(res.Card.Options) == 0 {
		t.Fatalf("dead-end dirty warning must still produce clickable card, reply=%q", res.Reply)
	}
	if strings.TrimSpace(res.Reply) == dirtyWarningReply || strings.TrimSpace(res.Reply) == "好的。" {
		t.Fatalf("dead-end dirty warning must be replaced, got: %q", res.Reply)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("expected fallback proposal pending op, flow=%+v", p.AIChatFlow)
	}
	confirmed, handled := aiChatHandleSpecialChoice(p, "__confirm__", meta)
	if !handled || !confirmed.ProjectChanged || confirmed.Card != nil {
		t.Fatalf("fallback confirmation click should execute and replace project: handled=%v changed=%v reply=%q", handled, confirmed.ProjectChanged, confirmed.Reply)
	}
	if p.Main() == nil || len(p.Main().Blocks) == 0 {
		t.Fatalf("fallback project has no blocks")
	}
}

func TestDirtyWarningWithoutTemplateShowsRecoveryCard(t *testing.T) {
	p := NewProject("unmatched-dirty", "STM32F103C8T6")
	alwaysWarn := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		return dirtyWarningReply, nil
	}
	res := AIChatSendWithLLM(context.Background(), p, "帮我看看这个工程还能怎么优化命名", testAICfg(), AIChatMeta{ProjectDirty: true}, alwaysWarn)
	if res.Card == nil || len(res.Card.Options) == 0 || res.Card.Options[0].Value != "重新生成可执行方案" {
		t.Fatalf("expected recovery card when no template matches, reply=%q card=%+v", res.Reply, res.Card)
	}
	if p.AIChatFlow != nil && p.AIChatFlow.Stage == "confirm" {
		t.Fatalf("recovery card must not lock flow in confirm stage: %+v", p.AIChatFlow)
	}
}

func TestDirtyProposalValidWithBareAckReplyGetsClearMessage(t *testing.T) {
	p := NewProject("bare-proposal", "STM32F103C8T6")
	raw := `{"reply":"好的。","proposal":{"title":"重建工程：OLED 显示","summary":"STM32F103C8T6","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"oled_x","chip":"STM32F103C8T6","blocks":[{"type":"oled.init","params":{"interface":"I2C"}}],"edges":[]}]}}`
	res := AIChatApplyCompletion(p, raw, AIChatMeta{ProjectDirty: true})
	if res.Card == nil || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("expected confirm card, got %+v", res.Card)
	}
	if aiReplyIsBareAck(res.Reply) || !strings.Contains(res.Reply, "待确认方案") {
		t.Fatalf("bare ack with proposal should be replaced by clear pending message: %q", res.Reply)
	}
	if !strings.Contains(res.Reply, "待确认操作：") || !strings.Contains(res.Reply, "未保存修改") {
		t.Fatalf("reply missing pending op or dirty warning: %q", res.Reply)
	}
	if last := p.AIChat[len(p.AIChat)-1]; last.Card == nil {
		t.Fatalf("persisted message lost card: %+v", last)
	}
}
