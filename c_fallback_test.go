package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func confirmAIProposal(t *testing.T, p *Project, raw string) AIChatResult {
	t.Helper()
	res := AIChatApplyCompletion(p, raw, AIChatMeta{})
	if res.ProjectChanged {
		return res
	}
	if res.Card == nil {
		t.Fatalf("proposal did not create confirmation card: %+v", res)
	}
	res = AIChatChooseWithLLM(context.Background(), p, "__confirm__", AIConfig{}, AIChatMeta{}, nil)
	if !res.ProjectChanged {
		t.Fatalf("confirm did not apply proposal: %+v", res)
	}
	return res
}

func TestAIUnknownBlocksFallbackToNativeC(t *testing.T) {
	p := NewProject("old", "STM32F103C8T6")
	raw := `{"reply":"已生成带原生 C 扩展的工程。","proposal":{"title":"替换工程：C 兜底示例","summary":"STM32F103C8T6 + Ra-01SC + 原生 C 扩展","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"c-fallback-demo","chip":"STM32F103C8T6","blocks":[` +
		`{"type":"module.init","label":"Ra-01SC 初始化","params":{"module":"Ra-01SC","spi":"SPI1","cs":"PA4","irq":"PB0","rst_n":"PB1","sck":"PA5","mosi":"PA7","miso":"PA6"}},` +
		`{"type":"vendor.raw_cad_poll","label":"自定义 CAD 轮询","code":"int cad_value = custom_cad_poll(); (void)cad_value;"},` +
		`{"type":"vendor.magic_global","label":"全局辅助变量","global_code":"static int g_magic = 0;"},` +
		`{"type":"vendor.magic_func","label":"自定义检测函数","signature":"static int custom_cad_poll(void)","code":"return 1;"},` +
		`{"type":"c_code","label":"直接写寄存器","code":"g_magic += 1;"}` +
		`],"edges":[[0,1,"out","in"],[1,2,"out","in"],[2,3,"out","in"],[3,4,"out","in"]]}]}}`
	res := confirmAIProposal(t, p, raw)
	if !strings.Contains(res.Summary, "自动转为原生 C 代码") {
		t.Fatalf("summary should mention automatic C fallback: %q", res.Summary)
	}
	var types []string
	var blocks []*Block
	for _, b := range p.Main().Blocks {
		types = append(types, b.Type)
		blocks = append(blocks, b)
	}
	wantTypes := []string{"module.init", "code.custom", "code.global", "code.function", "code.custom"}
	if len(types) != len(wantTypes) {
		t.Fatalf("block types=%v want %v", types, wantTypes)
	}
	for i, want := range wantTypes {
		if types[i] != want {
			t.Fatalf("block[%d] type=%q want %q (all=%v)", i, types[i], want, types)
		}
	}
	if blocks[1].Params["code"] != "int cad_value = custom_cad_poll(); (void)cad_value;" {
		t.Fatalf("inline C code=%q", blocks[1].Params["code"])
	}
	if blocks[2].Params["code"] != "static int g_magic = 0;" {
		t.Fatalf("global C code=%q", blocks[2].Params["code"])
	}
	if blocks[3].Params["signature"] != "static int custom_cad_poll(void)" || blocks[3].Params["code"] != "return 1;" {
		t.Fatalf("function block params=%+v", blocks[3].Params)
	}
	if blocks[4].Params["code"] != "g_magic += 1;" || blocks[4].Label != "直接写寄存器" {
		t.Fatalf("c_code alias block=%+v label=%q", blocks[4].Params, blocks[4].Label)
	}
	gp := GenerateProject(p)
	for _, w := range gp.Warnings {
		if strings.Contains(w, "未知块类型") || strings.Contains(w, "跳过未知块类型") {
			t.Fatalf("unexpected unknown block warning: %s", w)
		}
	}
	files := map[string]string{}
	for _, f := range gp.Files {
		files[f.Path] = f.Content
	}
	main := files["Core/Src/main.c"]
	blocksC := files["Core/Src/blocks.c"]
	if !strings.Contains(main, "int cad_value = custom_cad_poll();") {
		t.Errorf("main.c missing inline C statement:\n%s", main)
	}
	if !strings.Contains(main, "g_magic += 1;") || !strings.Contains(main, "static int g_magic = 0;") {
		t.Errorf("main.c missing global/inline fallback C code")
	}
	if !strings.Contains(blocksC, "int custom_cad_poll(void)") || !strings.Contains(blocksC, "return 1;") {
		t.Errorf("blocks.c missing generated custom function:\n%s", blocksC)
	}
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc != "" {
		dir := t.TempDir()
		writeGeneratedProject(t, dir, gp)
		out := filepath.Join(dir, "c_fallback_sim.exe")
		cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
			"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out)
		cmd.Dir = dir
		if dump, err := cmd.CombinedOutput(); err != nil {
			msg := string(dump)
			if len(msg) > 6000 {
				msg = msg[:6000]
			}
			t.Fatalf("C fallback project host compile failed: %v\n%s", err, msg)
		}
	}
}

func TestAICodeFunctionWholeDefinitionSplit(t *testing.T) {
	p := NewProject("old2", "STM32F103C8T6")
	raw := `{"reply":"ok","proposal":{"title":"函数块","summary":"函数块","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"fn-split","chip":"STM32F103C8T6","blocks":[{"type":"code.function","label":"add1","params":{"code":"static int add1(int x)\n{\n    return x + 1;\n}"}}],"edges":[]}]}}`
	confirmAIProposal(t, p, raw)
	r := p.Main()
	if len(r.Blocks) != 1 {
		t.Fatalf("blocks=%d", len(r.Blocks))
	}
	b := r.Blocks[0]
	if b.Type != "code.function" {
		t.Fatalf("type=%s", b.Type)
	}
	if strings.TrimSpace(b.Params["signature"]) != "static int add1(int x)" {
		t.Fatalf("signature=%q", b.Params["signature"])
	}
	if strings.TrimSpace(b.Params["code"]) != "return x + 1;" {
		t.Fatalf("body=%q", b.Params["code"])
	}
}

func TestSplitCFunctionDefinitionRejectsControlFlow(t *testing.T) {
	if _, _, ok := splitCFunctionDefinition("if (x) { y = 1; }"); ok {
		t.Fatal("control statement misidentified as function")
	}
	sig, body, ok := splitCFunctionDefinition("static int foo(int a)\n{\n  if (a) { return 1; }\n  return 0;\n}")
	if !ok || sig != "static int foo(int a)" || !strings.Contains(body, "return 0;") {
		t.Fatalf("split failed: sig=%q body=%q ok=%v", sig, body, ok)
	}
}

func TestAIHasCFallbackPromptRules(t *testing.T) {
	p := NewProject("prompt-check", "STM32F103C8T6")
	msgs := AIChatBuildRequestMessages(p, AIChatMeta{})
	sys := msgs[0]["content"]
	for _, want := range []string{"能力兜底", "code.custom", "code.global", "code.function", "禁止返回“不支持/做不了”"} {
		if !strings.Contains(sys, want) {
			t.Errorf("AI prompt missing C fallback rule %q", want)
		}
	}
}

func TestNativeCBlockMentionsDriverHeader(t *testing.T) {
	p := NewProject("native-driver", "STM32F103C8T6")
	mod := ModuleByName("Ra-01SC")
	if mod == nil {
		t.Fatal("Ra-01SC module missing")
	}
	prefix := ModulePrefix(*mod)
	b := p.AddBlock(p.Main(), "code.custom", 0, 0)
	b.Params["code"] = "int cad = " + prefix + "_LoRaCAD(20);"
	gp := GenerateProject(p)
	wantPath := "drivers/" + ModuleHeaderFile(*mod)
	for _, f := range gp.Files {
		if f.Path == wantPath {
			if !strings.Contains(f.Content, "static int "+prefix+"_LoRaCAD") {
				t.Fatalf("driver header %s missing CAD helper", wantPath)
			}
			return
		}
	}
	t.Fatalf("native C driver reference did not emit %s", wantPath)
}

func TestAIChatRepairRetriesCapabilityRefusal(t *testing.T) {
	calls := 0
	var retryPrompt string
	complete := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		calls++
		retryPrompt = msgs[len(msgs)-1]["content"]
		return `{"reply":"已用原生 C 兜底生成 CAD 唤醒例程。","card":{"title":"CAD 唤醒","options":[{"label":"重建工程","value":"__confirm__"}]}}`, nil
	}
	raw := `{"reply":"抱歉，当前积木库不支持该功能，无法实现。"}`
	out := aiChatCompletionWithRepair(context.Background(), testAICfg(), []map[string]string{{"role": "user", "content": "用 RA-01SC 做 CAD 无线唤醒例程"}}, raw, complete)
	if calls != 1 {
		t.Fatalf("capability refusal should trigger one retry, calls=%d", calls)
	}
	if !strings.Contains(retryPrompt, "code.custom") || !strings.Contains(retryPrompt, "不要拒绝") {
		t.Fatalf("capability retry prompt missing C fallback instructions: %s", retryPrompt)
	}
	if !strings.Contains(out, "CAD 唤醒") || strings.Contains(out, "无法实现") {
		t.Fatalf("expected repaired response, got %s", out)
	}
}

func TestAIChatRepairRetriesUnknownBlockWithoutC(t *testing.T) {
	calls := 0
	var retryPrompt string
	bad := `{"reply":"好的","proposal":{"title":"未知块","summary":"未知块","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"x","chip":"STM32F103C8T6","blocks":[{"type":"lora.magic_wakeup","label":"魔法唤醒","params":{"module":"Ra-01SC"}}],"edges":[]}]}}`
	complete := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		calls++
		retryPrompt = msgs[len(msgs)-1]["content"]
		return `{"reply":"好的","proposal":{"title":"C 兜底","summary":"C 兜底","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"x","chip":"STM32F103C8T6","blocks":[{"type":"code.custom","label":"C 兜底 CAD","params":{"code":"volatile int cad = 0; (void)cad;"}}],"edges":[]}]}}`, nil
	}
	out := aiChatCompletionWithRepair(context.Background(), testAICfg(), []map[string]string{{"role": "user", "content": "用 RA-01SC 做无线唤醒"}}, bad, complete)
	if calls != 1 {
		t.Fatalf("unknown block without C should trigger one retry, calls=%d", calls)
	}
	if !strings.Contains(retryPrompt, "lora.magic_wakeup") || !strings.Contains(retryPrompt, "params.code") {
		t.Fatalf("unknown-block retry prompt missing details: %s", retryPrompt)
	}
	if strings.Contains(out, "lora.magic_wakeup") || !strings.Contains(out, "code.custom") {
		t.Fatalf("expected repaired response with code.custom, got %s", out)
	}
	if len(aiUnknownBlocksInCompletion(out)) != 0 {
		t.Fatalf("repaired response still has unknown blocks: %v", aiUnknownBlocksInCompletion(out))
	}
}

func TestAIChatRepairDetectsCodeFenceReply(t *testing.T) {
	raw := "{\"reply\":\"可以这样写：\\n```c\\nvoid foo(void) { }\\n```\"}"
	if !aiChatReplyNeedsCapabilityRetry(raw) {
		t.Fatal("code-fence-only reply should be converted via capability retry")
	}
	if aiChatReplyNeedsCapabilityRetry(`{"reply":"好的，已按你的要求生成。"}`) {
		t.Fatal("normal reply should not trigger capability retry")
	}
}

func TestAIChatRepairNoRetryForNormalReply(t *testing.T) {
	calls := 0
	complete := func(ctx context.Context, cfg AIConfig, msgs []map[string]string) (string, error) {
		calls++
		return `{"reply":"你好"}`, nil
	}
	raw := `{"reply":"你好，需要我做什么功能？"}`
	out := aiChatCompletionWithRepair(context.Background(), testAICfg(), []map[string]string{{"role": "user", "content": "你好"}}, raw, complete)
	if calls != 0 {
		t.Fatalf("normal reply should not trigger repair retry, calls=%d", calls)
	}
	if out != raw {
		t.Fatalf("normal reply was modified: %s", out)
	}
}
