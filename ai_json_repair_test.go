package main

import (
	"context"
	"strings"
	"testing"
)

func TestSanitizeLLMJSONCommonModelGlitches(t *testing.T) {
	raw := "{\"reply\":\"第一行\n第二行\t\\\"保留\\\"\",\"params\":{\"sync\":0x12,\"ratio\":+3.5,\"neg\":-0x10,\"nan\":NaN,\"inf\":Infinity},\"items\":[1,2,],}"
	cleaned := sanitizeLLMJSON(raw)
	obj, err := decodeJSONObject(cleaned)
	if err != nil {
		t.Fatalf("decode cleaned JSON: %v", err)
	}
	if got := jsonScalarToString(obj["reply"]); !strings.Contains(got, "第一行\n第二行") || !strings.Contains(got, `"保留"`) {
		t.Fatalf("string content changed: %q", got)
	}
	params, _ := obj["params"].(map[string]any)
	if got := jsonScalarToString(params["sync"]); got != "18" {
		t.Fatalf("hex sync = %q, want 18", got)
	}
	if got := jsonScalarToString(params["neg"]); got != "-16" {
		t.Fatalf("neg hex = %q, want -16", got)
	}
	if params["nan"] != nil || params["inf"] != nil {
		t.Fatalf("NaN/Infinity should become null: %#v %#v", params["nan"], params["inf"])
	}
	// Valid strings must not be rewritten by the sanitizer or comma stripper.
	keep := `{"reply":"code {sync:0x12, } 和 ,} 保持原样"}`
	obj2, err := decodeJSONObject(keep)
	if err != nil {
		t.Fatalf("valid JSON failed: %v", err)
	}
	if got := jsonScalarToString(obj2["reply"]); got != "code {sync:0x12, } 和 ,} 保持原样" {
		t.Fatalf("valid string modified: %q", got)
	}
}

func TestAIChatHexProposalStillBuildsConfirmCard(t *testing.T) {
	raw := `{"reply":"好的，STC89C52RC + Ra-01SC LoRa pingpong 测试固件。\n\n- **芯片**：STC89C52RC\n- **无线模组**：Ra-01SC\n\n由于替换整个工程属于高危操作，需要你确认后才会执行：","card":{"title":"LoRa PingPong 测试固件确认","prompt":"是否确认替换当前工程？","options":[{"label":"确认替换","value":"confirm"},{"label":"取消","value":"cancel"}]},"proposal":{"title":"替换工程：LoRa PingPong 测试固件","summary":"芯片：STC89C52RC\n无线模组：Ra-01SC","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"lora-pingpong","description":"STC89C52RC + Ra-01SC LoRa pingpong 测试固件","chip":"STC89C52RC","blocks":[{"type":"gpio.init","label":"LED初始化","params":{"pin":"PA5","mode":"推挽输出"}},{"type":"lora.config","label":"LoRa 参数配置","params":{"module":"Ra-01SC","frequency":433.0,"bandwidth":125,"sf":9,"sync":0x12,"crc":"开启"}},{"type":"flow.delay","label":"延时 500ms","params":{"ms":"500"}}],"edges":[[0,1,"out","in"],[1,2,"out","in"]]}]}}`
	resp, err := aiParseChatResponse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if resp.Proposal == nil || len(resp.Proposal.Actions) != 1 {
		t.Fatalf("proposal not parsed: %#v", resp.Proposal)
	}
	if resp.Card == nil || resp.Card.Title != "LoRa PingPong 测试固件确认" {
		t.Fatalf("card not parsed: %#v", resp.Card)
	}
	p := NewDemoProject()
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if strings.HasPrefix(strings.TrimSpace(res.Reply), "{") {
		t.Fatalf("raw JSON leaked into reply: %q", res.Reply)
	}
	if res.Card == nil || !strings.Contains(res.Card.Title, "确认") {
		t.Fatalf("confirmation card missing: %#v", res.Card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Stage != "confirm" || p.AIChatFlow.Pending == nil {
		t.Fatalf("pending confirmation not created: %#v", p.AIChatFlow)
	}
	// Clicking the confirmation button must actually replace the project.
	done := AIChatChooseWithLLM(context.Background(), p, "__confirm__", AIConfig{}, AIChatMeta{}, nil)
	if !done.ProjectChanged || !done.Replaced {
		t.Fatalf("confirm did not replace project: changed=%v replaced=%v reply=%q", done.ProjectChanged, done.Replaced, done.Reply)
	}
	if p.Chip != "STC89C52RC" {
		t.Fatalf("chip after confirm = %q, want STC89C52RC", p.Chip)
	}
	if p.Main() == nil || len(p.Main().Blocks) < 3 || len(p.Main().Edges) < 2 {
		t.Fatalf("replaced project has too few blocks: %#v", p.Main())
	}
}
