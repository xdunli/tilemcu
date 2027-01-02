package app

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHeadlessFlagDetection(t *testing.T) {
	if !hasHeadlessFlag([]string{"--headless"}) || !hasHeadlessFlag([]string{"--no-open", "--web"}) || !hasHeadlessFlag([]string{"--serve", "--port", "9000"}) {
		t.Fatalf("headless flags not detected")
	}
	if hasHeadlessFlag([]string{"my.tilemcu"}) || hasHeadlessFlag(nil) {
		t.Fatalf("headless mode must require an explicit flag")
	}
}

func TestHeadlessServerServesBrowserBundle(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>tilemcu-web-test</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wasm_exec.js"), []byte("// loader"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, webEntryFile), []byte("\x00asm\x01\x00\x00\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotDir, err := resolveWebDir(dir)
	if err != nil || filepath.Clean(gotDir) != filepath.Clean(dir) {
		t.Fatalf("resolveWebDir=%q err=%v", gotDir, err)
	}
	h := newWebHandler(dir, filepath.Join(dir, webEntryFile))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "tilemcu-web-test") {
		t.Fatalf("index status=%d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("index content-type=%q", ct)
	}

	badHostReq := httptest.NewRequest(http.MethodGet, "/", nil)
	badHostReq.Host = "evil.example.com:8080"
	badHostRec := httptest.NewRecorder()
	h.ServeHTTP(badHostRec, badHostReq)
	if badHostRec.Code != http.StatusForbidden {
		t.Fatalf("rebinding host status=%d, want 403", badHostRec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/"+webEntryFile, nil)
	req.Host = "localhost:8080"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	if rec.Code != http.StatusOK || len(body) < 8 || rec.Header().Get("Content-Type") != "application/wasm" {
		t.Fatalf("wasm status=%d ct=%q len=%d", rec.Code, rec.Header().Get("Content-Type"), len(body))
	}

	req = httptest.NewRequest(http.MethodGet, "/wasm_exec.js", nil)
	req.Host = "127.0.0.1:8080"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "loader") {
		t.Fatalf("wasm_exec status=%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("wasm_exec content-type=%q", ct)
	}
}

func TestHeadlessListenPicksFreePort(t *testing.T) {
	ln, port, err := listenHeadless("127.0.0.1", 0)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	if port <= 0 {
		t.Fatalf("expected ephemeral port, got %d", port)
	}
}

func TestHeadlessDefaultPortAndAutoIncrement(t *testing.T) {
	if defaultWebPort != 8080 {
		t.Fatalf("default web port=%d, want 8080", defaultWebPort)
	}
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupy port: %v", err)
	}
	defer occupied.Close()
	busyPort := occupied.Addr().(*net.TCPAddr).Port
	ln, got, err := listenHeadless("127.0.0.1", busyPort)
	if err != nil {
		t.Fatalf("listenHeadless(%d) should fall back to next free port: %v", busyPort, err)
	}
	defer ln.Close()
	if got == busyPort {
		t.Fatalf("listenHeadless returned occupied port %d", busyPort)
	}
	if got <= busyPort {
		t.Fatalf("expected fallback port > %d, got %d", busyPort, got)
	}
}

func TestWebAIProxyTimeoutCoversClientBudget(t *testing.T) {
	if webAIProxyTimeout <= aiRequestTimeout {
		t.Fatalf("proxy timeout %s must be longer than client budget %s", webAIProxyTimeout, aiRequestTimeout)
	}
}

func withGateTestProxy(t *testing.T, endpoint string) {
	t.Helper()
	oldEndpoint := aiProxyEndpoint
	oldForce := aiGateForceForTest
	aiProxyEndpoint = endpoint
	aiGateForceForTest = true
	t.Cleanup(func() {
		aiProxyEndpoint = oldEndpoint
		aiGateForceForTest = oldForce
	})
}

func newGateTestProxy(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if got := r.Header.Get("Authorization"); got != "Bearer test-cloud-token" {
			t.Errorf("built-in proxy must forward cloud account token, got %q", got)
			http.Error(w, "missing cloud auth", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case aiGateChallengePath:
			if r.Method != http.MethodGet || r.Header.Get(aiGateClientHeader) != aiGateClientDesktop {
				t.Errorf("challenge request method=%s client=%q", r.Method, r.Header.Get(aiGateClientHeader))
				http.Error(w, "bad challenge request", http.StatusForbidden)
				return
			}
			_, _ = io.WriteString(w, `{"v":1,"challenge":"test-challenge","difficulty":8}`)
		case aiGateChatPath:
			if r.Method != http.MethodPost || r.Header.Get(aiGateClientHeader) != aiGateClientDesktop {
				t.Errorf("chat request method=%s client=%q", r.Method, r.Header.Get(aiGateClientHeader))
				http.Error(w, "bad chat request", http.StatusForbidden)
				return
			}
			body, _ := io.ReadAll(r.Body)
			token := r.Header.Get(aiGateHeaderName)
			pow := r.Header.Get(aiGatePowHeaderName)
			if token != "test-challenge" || !verifyAIGatePoW(body, token, pow, 8) {
				t.Errorf("invalid gate headers token=%q pow=%q", token, pow)
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"error":{"message":"内置 AI 校验失败"}}`)
				return
			}
			if got := r.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("proxy Content-Type=%q", got)
			}
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestWebAIProxyForwardsSuccessAndWritesLog(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())

	proxy := newGateTestProxy(t)
	defer proxy.Close()
	withGateTestProxy(t, proxy.URL+"/api/ai/chat")

	req := httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(`{"model":"test-model","messages":[]}`))
	req.Header.Set("Authorization", "Bearer test-cloud-token")
	rec := httptest.NewRecorder()
	handleWebAIProxy(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"content":"OK"`) {
		t.Fatalf("proxy status=%d body=%q", rec.Code, rec.Body.String())
	}
	logBytes, err := os.ReadFile(aiProxyLogPath())
	if err != nil {
		t.Fatalf("expected AI proxy log file at %s: %v", aiProxyLogPath(), err)
	}
	logText := string(logBytes)
	if !strings.Contains(logText, "代理完成") || !strings.Contains(logText, "status=200") || !strings.Contains(logText, "test-model") {
		t.Fatalf("unexpected AI proxy log: %s", logText)
	}
	if strings.Contains(logText, "test-key") || strings.Contains(logText, "test-cloud-token") {
		t.Fatalf("AI proxy log leaked credential: %s", logText)
	}

	unauthReq := httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(`{"model":"test-model","messages":[]}`))
	unauthRec := httptest.NewRecorder()
	handleWebAIProxy(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("proxy without login status=%d body=%q", unauthRec.Code, unauthRec.Body.String())
	}
}

func TestWebAIProxyConnectionFailureIsLoggedWithReason(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := proxy.URL + "/api/ai/chat"
	proxy.Close()
	withGateTestProxy(t, deadURL)

	req := httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(`{"model":"test-model","messages":[]}`))
	req.Header.Set("Authorization", "Bearer test-cloud-token")
	rec := httptest.NewRecorder()
	handleWebAIProxy(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("proxy status=%d body=%q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "内置 AI 服务暂时不可用") || !strings.Contains(rec.Body.String(), "ai.log") {
		t.Fatalf("proxy error should include cause/log hint, got %q", rec.Body.String())
	}
	logBytes, err := os.ReadFile(aiProxyLogPath())
	if err != nil {
		t.Fatalf("expected AI proxy log file: %v", err)
	}
	if !strings.Contains(string(logBytes), "代理请求失败") || !strings.Contains(string(logBytes), "elapsed=") {
		t.Fatalf("unexpected AI proxy failure log: %s", logBytes)
	}
}
