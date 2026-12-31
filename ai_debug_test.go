package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAIDebugRecordsEveryCompletionRawResponse(t *testing.T) {
	p := NewProject("ai-debug-raw", "STM32F103C8T6")
	cfg := AIConfig{
		Endpoint: "https://api.example.test/v1/chat/completions?token=secret-url-token",
		APIKey:   "super-secret-key-123",
		Model:    "demo-model",
	}
	calls := 0
	complete := func(ctx context.Context, c AIConfig, msgs []map[string]string) (string, error) {
		calls++
		if calls == 1 {
			return "好的。", nil
		}
		return `{"reply":"请选择显示内容","card":{"title":"显示内容","options":[{"label":"时间","value":"时间"},{"label":"温湿度","value":"温湿度"}]}}`, nil
	}
	res := AIChatSendWithLLM(context.Background(), p, "OLED 显示什么？", cfg, AIChatMeta{}, complete)
	if calls < 2 {
		t.Fatalf("expected JSON repair call, calls=%d", calls)
	}
	if res.Card == nil {
		t.Fatalf("expected recovered card, reply=%q", res.Reply)
	}
	if len(p.AIDebug) != 1 {
		t.Fatalf("expected 1 aiDebug turn, got %d", len(p.AIDebug))
	}
	turn := p.AIDebug[0]
	if turn.Kind != "send" || turn.Runtime != "desktop" || turn.UserInput != "OLED 显示什么？" {
		t.Fatalf("unexpected turn metadata: %+v", turn)
	}
	if turn.ConfigSource != "custom" || turn.Model != "demo-model" {
		t.Fatalf("unexpected config metadata: %+v", turn)
	}
	if strings.Contains(turn.Endpoint, "token=") || !strings.Contains(turn.Endpoint, "/v1/chat/completions") {
		t.Fatalf("endpoint should strip query: %q", turn.Endpoint)
	}
	if len(turn.Calls) < 2 {
		t.Fatalf("expected every completion call recorded, got %+v", turn.Calls)
	}
	if turn.Calls[0].RawResponse != "好的。" {
		t.Fatalf("first raw response lost: %+v", turn.Calls[0])
	}
	if !strings.Contains(turn.Calls[1].RawResponse, "请选择显示内容") {
		t.Fatalf("second raw response lost: %+v", turn.Calls[1])
	}
	if strings.TrimSpace(turn.Calls[0].RequestTail) == "" {
		t.Fatalf("request tail should be recorded: %+v", turn.Calls[0])
	}
	if turn.Reply == "" {
		t.Fatalf("final visible reply should be recorded")
	}
	raw, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"aiDebug"`) {
		t.Fatalf("aiDebug field missing from encoded project")
	}
	if strings.Contains(string(raw), "super-secret-key-123") {
		t.Fatalf("API key leaked into project file")
	}
}

func TestAIDebugRecordsHTTPErrorBodyAttemptsAndScrubsKey(t *testing.T) {
	oldBackoff := aiRetryBackoffBase
	aiRetryBackoffBase = 0
	defer func() { aiRetryBackoffBase = oldBackoff }()
	const key = "super-secret-key-123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":{"message":"upstream exploded, echoed key ` + key + `"}}`))
	}))
	defer srv.Close()

	p := NewProject("ai-debug-http", "STM32F103C8T6")
	cfg := AIConfig{Endpoint: srv.URL + "/v1/chat/completions?api_key=url-leak", APIKey: key, Model: "demo-model"}
	complete := func(ctx context.Context, c AIConfig, msgs []map[string]string) (string, error) {
		return callAIChat(ctx, c, msgs)
	}
	res := AIChatSendWithLLM(context.Background(), p, "生成工程", cfg, AIChatMeta{}, complete)
	if !strings.Contains(res.Reply, "HTTP 502") {
		t.Fatalf("expected HTTP error reply, got %q", res.Reply)
	}
	if !strings.Contains(res.Reply, "aiDebug") {
		t.Fatalf("error reply should mention aiDebug diagnostics: %q", res.Reply)
	}
	if len(p.AIDebug) != 1 || len(p.AIDebug[0].Calls) != 1 {
		t.Fatalf("expected one call in aiDebug, got %+v", p.AIDebug)
	}
	call := p.AIDebug[0].Calls[0]
	if call.Error == "" || len(call.Attempts) != 10 {
		t.Fatalf("expected error and ten retried HTTP attempts for 502, got %+v", call)
	}
	att := call.Attempts[0]
	if att.Status != 502 || att.Transport != "desktop-http" {
		t.Fatalf("unexpected attempt: %+v", att)
	}
	if !strings.Contains(att.Body, "upstream exploded") {
		t.Fatalf("attempt body should retain raw upstream error, got %q", att.Body)
	}
	debugRaw, err := json.Marshal(p.AIDebug)
	if err != nil {
		t.Fatal(err)
	}
	debugText := string(debugRaw)
	if strings.Contains(debugText, key) {
		t.Fatalf("API key leaked in aiDebug JSON")
	}
	if strings.Contains(debugText, "url-leak") {
		t.Fatalf("endpoint query leaked in aiDebug JSON")
	}
	allRaw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(allRaw), "***") {
		t.Fatalf("expected scrubbed placeholder in serialized diagnostics")
	}
}

func TestAIBrowserProxyMissingRecordsAttemptsAndExplainsStaticServer(t *testing.T) {
	const key = "super-secret-key-123"
	p := NewProject("ai-debug-proxy", "STM32F103C8T6")
	cfg := AIConfig{Endpoint: "http://127.0.0.1:8774/api/ai/chat", APIKey: key, Model: "demo-model"}
	fakePost := func(ctx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool) (int, []byte, error) {
		return 501, []byte("<!DOCTYPE HTML><html><body>Unsupported method POST</body></html>"), nil
	}
	complete := func(ctx context.Context, c AIConfig, msgs []map[string]string) (string, error) {
		return callAIBrowserChatWith(ctx, c, msgs, "http://127.0.0.1:8774/index.html", fakePost, func(path string) string {
			return "http://127.0.0.1:8774" + path
		})
	}
	res := AIChatSendWithLLM(context.Background(), p, "继续生成工程", cfg, AIChatMeta{}, complete)
	if !strings.Contains(res.Reply, "HTTP 501") || !strings.Contains(res.Reply, "aiDebug") {
		t.Fatalf("proxy missing error should include attempt result and aiDebug hint, got %q", res.Reply)
	}
	if !strings.Contains(res.Reply, "tilemcu.exe --headless") {
		t.Fatalf("proxy missing error should explain how to start the real server: %q", res.Reply)
	}
	if len(p.AIDebug) != 1 || len(p.AIDebug[0].Calls) != 1 {
		t.Fatalf("expected one aiDebug call, got %+v", p.AIDebug)
	}
	call := p.AIDebug[0].Calls[0]
	if len(call.Attempts) != 2 {
		t.Fatalf("expected attempts for both proxy paths, got %+v", call.Attempts)
	}
	if call.Attempts[0].Path != "/api/ai/chat" || call.Attempts[0].Status != 501 {
		t.Fatalf("unexpected first attempt: %+v", call.Attempts[0])
	}
	if call.Attempts[1].Path != "ai-proxy.php" || call.Attempts[1].Transport != "browser-php-proxy" {
		t.Fatalf("unexpected second attempt: %+v", call.Attempts[1])
	}
	if !strings.Contains(call.Attempts[0].Body, "Unsupported method POST") {
		t.Fatalf("response body should be recorded for diagnosis: %+v", call.Attempts[0])
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), key) {
		t.Fatalf("API key leaked into project diagnostics")
	}
}

func TestAIBrowserProxyMissingFilePageExplainsFileProtocol(t *testing.T) {
	p := NewProject("ai-debug-file", "STM32F103C8T6")
	cfg := AIConfig{Endpoint: "https://api.example.test/v1/chat/completions", APIKey: "test-key-123", Model: "demo-model"}
	fakePost := func(ctx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool) (int, []byte, error) {
		return 0, nil, errors.New("Failed to fetch")
	}
	complete := func(ctx context.Context, c AIConfig, msgs []map[string]string) (string, error) {
		return callAIBrowserChatWith(ctx, c, msgs, "file:///D:/tilemcu/web/index.html", fakePost, func(path string) string { return "null" + path })
	}
	res := AIChatSendWithLLM(context.Background(), p, "你好", cfg, AIChatMeta{}, complete)
	if !strings.Contains(res.Reply, "file://") || !strings.Contains(res.Reply, "Failed to fetch") {
		t.Fatalf("file:// error should explain direct-open and fetch failure, got %q", res.Reply)
	}
	if len(p.AIDebug) != 1 || len(p.AIDebug[0].Calls[0].Attempts) != 2 {
		t.Fatalf("expected two failed attempts recorded, got %+v", p.AIDebug)
	}
	if p.AIDebug[0].Calls[0].Attempts[0].Error != "Failed to fetch" {
		t.Fatalf("fetch error not recorded: %+v", p.AIDebug[0].Calls[0].Attempts[0])
	}
}

func TestAIBrowserProxySuccessRecordsRawResponse(t *testing.T) {
	p := NewProject("ai-debug-proxy-ok", "STM32F103C8T6")
	cfg := AIConfig{Endpoint: "http://127.0.0.1:8080/api/ai/chat", APIKey: "test-key-123", Model: "demo-model"}
	fakePost := func(ctx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool) (int, []byte, error) {
		return 200, []byte(`{"choices":[{"message":{"content":"{\"reply\":\"请选择显示内容\",\"card\":{\"title\":\"显示内容\",\"options\":[{\"label\":\"时间\",\"value\":\"时间\"},{\"label\":\"温湿度\",\"value\":\"温湿度\"}]}}"}}]}`), nil
	}
	complete := func(ctx context.Context, c AIConfig, msgs []map[string]string) (string, error) {
		return callAIBrowserChatWith(ctx, c, msgs, "http://127.0.0.1:8080/", fakePost, func(path string) string {
			return "http://127.0.0.1:8080" + path
		})
	}
	_ = AIChatSendWithLLM(context.Background(), p, "测试", cfg, AIChatMeta{}, complete)
	if len(p.AIDebug) != 1 || len(p.AIDebug[0].Calls) != 1 {
		t.Fatalf("expected recorded turn, got %+v", p.AIDebug)
	}
	call := p.AIDebug[0].Calls[0]
	if !strings.Contains(call.RawResponse, "请选择显示内容") {
		t.Fatalf("raw model response should be recorded: %+v", call)
	}
	if len(call.Attempts) != 1 || call.Attempts[0].Status != 200 || call.Attempts[0].Note != "成功" {
		t.Fatalf("successful proxy attempt not recorded: %+v", call.Attempts)
	}
}

func TestAIDebugPersistsInProjectFileAndKeepsRecentTurns(t *testing.T) {
	p := NewProject("ai-debug-persist", "STM32F103C8T6")
	cfg := AIConfig{Endpoint: "https://api.example.test/v1/chat/completions", APIKey: "test-key-123", Model: "demo-model"}
	for i := 0; i < aiDebugMaxTurns+3; i++ {
		rec := newAIDebugRecorder("send", "hello", cfg)
		rec.finish(p, AIChatResult{Reply: "reply"}, nil)
	}
	if len(p.AIDebug) != aiDebugMaxTurns {
		t.Fatalf("expected latest %d turns, got %d", aiDebugMaxTurns, len(p.AIDebug))
	}
	raw, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeProjectFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.AIDebug) != aiDebugMaxTurns {
		t.Fatalf("aiDebug not preserved after roundtrip: %d", len(decoded.AIDebug))
	}
	if decoded.AIDebug[len(decoded.AIDebug)-1].Reply != "reply" {
		t.Fatalf("decoded aiDebug content mismatch: %+v", decoded.AIDebug[len(decoded.AIDebug)-1])
	}
}
