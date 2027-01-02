package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const reproLoRaProposal = `{"type":"replace_project","name":"lora-pingpong","description":"STC89C52RC + Ra-01SC LoRa pingpong 测试固件","chip":"STC89C52RC","blocks":[{"type":"gpio.init","label":"LED初始化","params":{"pin":"PA5","mode":"推挽输出"}},{"type":"module.init","label":"LoRa 模块初始化","params":{"module":"Ra-01SC","spi":"SPI1","cs":"PA4","irq":"PB0","rst_n":"PB1","ce":"PB2","sck":"PA5","mosi":"PA7","miso":"PA6"}},{"type":"lora.config","label":"LoRa 参数配置","params":{"module":"Ra-01SC","frequency":433.0,"bandwidth":125,"sf":9,"cr":"4/7","power":17,"sync":18,"crc":"开启","preamble":8}},{"type":"flow.loop","label":"主循环","params":{"condition":"1"}},{"type":"module.send","label":"发送 ping","params":{"module":"Ra-01SC","data":"ping"}},{"type":"lora.start_receive","label":"等待接收","params":{"module":"Ra-01SC","mode":"单次接收(超时)","timeout_ms":3000}},{"type":"module.recv","label":"读取接收数据","params":{"module":"Ra-01SC","variable":"rx_len"}},{"type":"gpio.toggle","label":"翻转 LED","params":{"pin":"PA5"}},{"type":"flow.delay","label":"延时 500ms","params":{"ms":500}},{"type":"module.send","label":"发送 pong","params":{"module":"Ra-01SC","data":"pong"}},{"type":"lora.start_receive","label":"等待接收","params":{"module":"Ra-01SC","mode":"单次接收(超时)","timeout_ms":3000}},{"type":"module.recv","label":"读取接收数据","params":{"module":"Ra-01SC","variable":"rx_len2"}},{"type":"gpio.toggle","label":"翻转 LED","params":{"pin":"PA5"}},{"type":"flow.delay","label":"延时 500ms","params":{"ms":500}}],"edges":[[0,1,"out","in"],[1,2,"out","in"],[2,3,"out","in"],[3,4,"body","in"],[4,5,"out","in"],[5,6,"out","in"],[6,7,"out","in"],[7,8,"out","in"],[8,9,"out","in"],[9,10,"out","in"],[10,11,"out","in"],[11,12,"out","in"],[12,13,"out","in"]]}`

func TestReproAIChatConfirmUIFlow(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	a.proj = NewDemoProject()
	a.aiCfg = AIConfig{Endpoint: "http://127.0.0.1:9/v1/chat/completions", APIKey: "k", Model: "m"}
	a.aiOpen = true

	raw := `{"reply":"好的，确认后执行。","proposal":{"title":"替换工程：LoRa PingPong 测试固件","summary":"芯片：STC89C52RC","confirmLabel":"确认替换","actions":[` + reproLoRaProposal + `]}}`
	res := AIChatApplyCompletion(a.proj, raw, a.aiChatMeta())
	if res.Card == nil {
		t.Fatalf("expected confirmation card: %+v", res)
	}
	a.applyAIChatResult(res)

	tt := ui.NewTester(a.view, 1440, 900)
	tt.Move(150, 520)
	if err := tt.Click("确认替换"); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	tt.Move(150, 520)
	tt.Scroll(150, 520, 0, 160)
	tt.Move(600, 420)

	if got := a.proj.Name; got != "lora_pingpong" {
		t.Fatalf("project not replaced, name=%q", got)
	}
	// After replacing, cached pin occupancy and issue results must describe the
	// new STC89C52RC project instead of the old STM32 blink demo.
	uses := a.pinUsesForUI()
	if len(uses) == 0 {
		t.Fatalf("expected pin uses after rebuild")
	}
	for _, u := range uses {
		if strings.HasPrefix(u.Pin, "PA") {
			t.Fatalf("stale STM32 pin use leaked after AI rebuild: %+v", u)
		}
	}
	issues := a.projectIssuesForUI()
	if len(issues) != 0 {
		t.Fatalf("unexpected issues after AI rebuild: %+v", issues)
	}
	gen := a.generatedProjectForUI()
	foundChip := false
	for _, f := range gen.Files {
		if strings.Contains(f.Content, "STC89C52RC") {
			foundChip = true
			break
		}
	}
	if !foundChip {
		t.Fatalf("generated code cache not refreshed after AI rebuild")
	}
}

func TestReproLoRaProposalParses(t *testing.T) {
	var action aiChatAction
	if err := json.Unmarshal([]byte(reproLoRaProposal), &action); err != nil {
		t.Fatal(err)
	}
	p := NewDemoProject()
	if _, _, _, _, err := aiExecuteReplaceProject(p, action); err != nil {
		t.Fatal(err)
	}
}

// Page-level regression for the blink-demo repro: the real App chat entry
// (not just AIChatSendWithLLM) must intercept "好", build a deterministic
// confirmation card, preview without touching the project, and then replace
// the project when the confirm button is clicked.
func TestReproAIChatPageAffirmativePreviewConfirm(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	a.proj = reproOledTranscriptProject()
	a.aiCfg = AIConfig{Endpoint: "http://127.0.0.1:9/v1/chat/completions", APIKey: "k", Model: "m"}
	a.aiOpen = true

	a.aiChatSendInner("好")
	if a.proj.AIChatFlow == nil || a.proj.AIChatFlow.Stage != "confirm" || a.proj.AIChatFlow.Pending == nil {
		t.Fatalf("page send did not create deterministic pending proposal: %+v", a.proj.AIChatFlow)
	}
	if a.proj.AIChatFlow.Pending.Actions[0]["type"] != "replace_project" {
		t.Fatalf("unexpected pending action: %+v", a.proj.AIChatFlow.Pending.Actions)
	}

	a.aiChatChooseInner("__preview__")
	if a.proj.Name != "blink-demo" || len(a.proj.Main().Blocks) != 0 {
		t.Fatalf("preview changed real project: name=%q blocks=%d", a.proj.Name, len(a.proj.Main().Blocks))
	}
	lastPreview := ""
	for i := len(a.proj.AIChat) - 1; i >= 0; i-- {
		if a.proj.AIChat[i].Role == "assistant" {
			lastPreview = a.proj.AIChat[i].Content
			break
		}
	}
	if !strings.Contains(lastPreview, "预览（尚未修改当前工程）") || !strings.Contains(lastPreview, "生成文件") {
		t.Fatalf("preview reply missing details: %q", lastPreview)
	}
	if a.proj.AIChatFlow == nil || a.proj.AIChatFlow.Pending == nil {
		t.Fatalf("preview cleared pending operation")
	}

	tt := ui.NewTester(a.view, 1440, 900)
	if err := tt.Click("确认替换"); err != nil {
		t.Fatalf("click confirm after page preview: %v", err)
	}
	if got := a.proj.Chip; got != "GD32F103C8T6" {
		t.Fatalf("chip not replaced from blink-demo: %q", got)
	}
	foundShow := false
	for _, b := range a.proj.Main().Blocks {
		if b.Type == "oled.show" && b.Params["text"] == "撸狗" && b.Params["font"] == "16x16" && b.Params["line"] == "1" {
			foundShow = true
		}
	}
	if !foundShow {
		t.Fatalf("OLED show block not created: %+v", a.proj.Main().Blocks)
	}
	gen := a.generatedProjectForUI()
	if len(gen.Files) == 0 {
		t.Fatalf("generated project empty after page rebuild")
	}
}
