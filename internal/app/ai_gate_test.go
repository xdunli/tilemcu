package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestAIGateProtocolVectorMatchesEdgeFunction(t *testing.T) {
	body := []byte(`{"hello":"世界"}`)
	if got := aiGateBodyDigestHex(body); got != "24466f368343e7f19ff9812f46cd548b45100e1dd244815a5549c2c853b331dd" {
		t.Fatalf("body digest = %s", got)
	}
	sum := sha256.Sum256(aiGatePowInput("protocol-vector", body, "1a"))
	if got := hex.EncodeToString(sum[:]); got != "7482e7e168e50b9014d2ef26de0542dc75d739cc98bdbff099e1ede4935db21f" {
		t.Fatalf("pow digest = %s (protocol mismatch with edge function)", got)
	}
}

func TestAIGatePoWSolveAndVerify(t *testing.T) {
	body := []byte(`{"model":"Xing4.1-Preview","messages":[{"role":"user","content":"hi"}]}`)
	const token = "signed-challenge-token"
	const difficulty = 10
	nonce, err := solveAIGatePoW(context.Background(), token, body, difficulty)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if !verifyAIGatePoW(body, token, nonce, difficulty) {
		t.Fatalf("verification failed for nonce %q", nonce)
	}
	if verifyAIGatePoW([]byte(`{"tampered":true}`), token, nonce, difficulty) {
		t.Fatalf("proof must be bound to the exact body")
	}
	if verifyAIGatePoW(body, "another-token", nonce, difficulty) {
		t.Fatalf("proof must be bound to the signed challenge")
	}
	if verifyAIGatePoW(body, token, "xyz", difficulty) {
		t.Fatalf("non-hex nonce must be rejected")
	}
	if verifyAIGatePoW(body, token, nonce, 0) {
		t.Fatalf("zero difficulty must be rejected")
	}
	// Odd-length lowercase hex nonces are valid (Go emits them via %x).
	if nonce != strings.ToLower(nonce) {
		t.Fatalf("nonce must be lowercase hex: %q", nonce)
	}
}

func TestAIGateSolveHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := solveAIGatePoW(ctx, "token", []byte("body"), 16); err == nil {
		t.Fatalf("expected cancellation error")
	}
}

func TestAIGateRequiredAndChallengeURL(t *testing.T) {
	cases := []struct {
		endpoint string
		apiKey   string
		viaProxy bool
		want     bool
	}{
		{DefaultAIProxyEndpoint, "", true, true},
		{DefaultAIProxyEndpoint, "user-key", true, false},
		{"http://127.0.0.1:8080/api/ai/chat", "", true, false},
		{"http://localhost:8080/api/ai/chat", "", true, false},
		{DefaultAIProxyEndpoint, "", false, false},
	}
	for _, tc := range cases {
		if got := aiGateRequired(tc.endpoint, tc.apiKey, tc.viaProxy); got != tc.want {
			t.Fatalf("aiGateRequired(%q, %q, %v) = %v, want %v", tc.endpoint, tc.apiKey, tc.viaProxy, got, tc.want)
		}
	}
	got, err := aiGateChallengeURL("https://go.tilemcu.com/api/ai/chat?x=1")
	if err != nil || got != "https://go.tilemcu.com/api/ai/challenge" {
		t.Fatalf("challenge url = %q err=%v", got, err)
	}
}

func TestAIGateParseChallenge(t *testing.T) {
	token, diff, err := aiGateParseChallenge([]byte(`{"v":1,"challenge":"abc.def","difficulty":14}`))
	if err != nil || token != "abc.def" || diff != 14 {
		t.Fatalf("parse valid challenge: token=%q diff=%d err=%v", token, diff, err)
	}
	for _, bad := range []string{
		`not-json`,
		`{"v":2,"challenge":"abc","difficulty":14}`,
		`{"v":1,"challenge":"","difficulty":14}`,
		`{"v":1,"challenge":"abc","difficulty":0}`,
		`{"v":1,"challenge":"abc","difficulty":25}`,
	} {
		if _, _, err := aiGateParseChallenge([]byte(bad)); err == nil {
			t.Fatalf("expected invalid challenge for %s", bad)
		}
	}
}

func TestBuiltinProxyDoesNotNeedKeyOrEmbedKey(t *testing.T) {
	cfg := builtinAIConfig()
	if cfg.APIKey != "" {
		t.Fatalf("built-in config must not embed an API key")
	}
	if !aiBuiltinProxy(cfg) {
		t.Fatalf("built-in config should route through the built-in proxy")
	}
	if aiNeedsAPIKey(cfg) {
		t.Fatalf("built-in proxy should not require a user key")
	}
}

func TestAIBuiltinRequiresCloudLogin(t *testing.T) {
	oldToken := aiCloudAuthToken()
	setAICloudAuthToken("")
	defer setAICloudAuthToken(oldToken)
	_, err := callAIChat(context.Background(), builtinAIConfig(), []map[string]string{{"role": "user", "content": "hi"}})
	if err == nil || !strings.Contains(err.Error(), "请先登录") {
		t.Fatalf("expected login required error, got %v", err)
	}
}

func TestAIDesktopProxyRetriesWithGate(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	oldToken := aiCloudAuthToken()
	setAICloudAuthToken("test-cloud-token")
	defer setAICloudAuthToken(oldToken)
	proxy := newGateTestProxy(t)
	defer proxy.Close()
	withGateTestProxy(t, proxy.URL+"/api/ai/chat")
	oldBase := aiRetryBackoffBase
	aiRetryBackoffBase = 0
	defer func() { aiRetryBackoffBase = oldBase }()

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	content, err := callAIDesktopChat(ctx, builtinAIConfig(), []map[string]string{{"role": "user", "content": "hi"}})
	if err != nil {
		t.Fatalf("desktop proxy chat: %v", err)
	}
	if content != "OK" {
		t.Fatalf("content = %q", content)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("desktop proxy chat took too long")
	}
}
