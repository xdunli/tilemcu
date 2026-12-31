package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultAIEndpoint      = "https://go.tilemcu.com/api/ai/chat"
	DefaultAIModel         = "Xing4.1-Preview"
	DefaultAIProxyEndpoint = "https://go.tilemcu.com/api/ai/chat"
)

// aiProxyEndpoint is a variable so tests can point built-in proxy flows at a
// local httptest server; production always uses DefaultAIProxyEndpoint.
var aiProxyEndpoint = DefaultAIProxyEndpoint

// Built-in AI traffic is always relayed through the protected same-origin /
// EdgeOne proxy. Neither browser WASM nor desktop binaries embed the upstream
// API key; the key only lives in the server-side proxy environment.

// AIConfig stores customizable OpenAI-compatible chat-completions settings.
type AIConfig struct {
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"apiKey"`
	Model    string `json:"model"`
}

type AIBlockPlan struct {
	Type   string
	Label  string
	Params map[string]string
}

type AIPlan struct {
	Name        string
	Description string
	Blocks      []AIBlockPlan
	Edges       [][4]any
}

type AILayoutResult struct {
	Project     *Project
	PlanName    string
	Description string
	Summary     string
	Warnings    []string
	Raw         string
	BlockCount  int
	EdgeCount   int
}

func NormalizeAIConfig(c AIConfig) AIConfig {
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.Model = strings.TrimSpace(c.Model)
	if c.Endpoint == "" {
		c.Endpoint = DefaultAIEndpoint
	}
	if c.Model == "" {
		c.Model = DefaultAIModel
	}
	return c
}

func aiUserConfigPath() string {
	return filepath.Join(tileMCUConfigDir(), "ai.json")
}

// builtinAIConfig returns the service configuration shipped with the app. It
// carries no API key: both the browser and desktop clients relay built-in AI
// requests through DefaultAIProxyEndpoint, whose server-side environment holds
// the real upstream key.
func builtinAIConfig() AIConfig {
	return NormalizeAIConfig(AIConfig{Endpoint: DefaultAIEndpoint, Model: DefaultAIModel})
}

func normalizeCustomAIConfig(cfg AIConfig) AIConfig {
	cfg = AIConfig{
		Endpoint: strings.TrimSpace(cfg.Endpoint),
		APIKey:   strings.TrimSpace(cfg.APIKey),
		Model:    strings.TrimSpace(cfg.Model),
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = DefaultAIEndpoint
	}
	if cfg.Model == "" {
		cfg.Model = DefaultAIModel
	}
	return cfg
}

func readSavedUserAIConfig() (AIConfig, bool) {
	var raw []byte
	if isBrowserRuntime() {
		b, ok := browserConfigGet("ai.json")
		if !ok {
			return AIConfig{}, false
		}
		raw = b
	} else {
		var err error
		raw, err = os.ReadFile(aiUserConfigPath())
		if err != nil {
			return AIConfig{}, false
		}
	}
	var saved AIConfig
	if json.Unmarshal(raw, &saved) != nil {
		return AIConfig{}, false
	}
	saved = AIConfig{
		Endpoint: strings.TrimSpace(saved.Endpoint),
		APIKey:   strings.TrimSpace(saved.APIKey),
		Model:    strings.TrimSpace(saved.Model),
	}
	if saved.Endpoint == "" && saved.APIKey == "" && saved.Model == "" {
		return AIConfig{}, false
	}
	return saved, true
}

func aiConfigSame(a, b AIConfig) bool {
	return strings.EqualFold(strings.TrimSpace(a.Endpoint), strings.TrimSpace(b.Endpoint)) &&
		strings.EqualFold(strings.TrimSpace(a.Model), strings.TrimSpace(b.Model)) &&
		strings.TrimSpace(a.APIKey) == strings.TrimSpace(b.APIKey)
}

// userAIConfigDraft returns only the user's own override values for editing in
// the settings dialog. The built-in endpoint, model and key are never placed
// into the draft, so they cannot be rendered back or saved into ai.json.
func userAIConfigDraft() AIConfig {
	builtin := builtinAIConfig()
	saved, ok := readSavedUserAIConfig()
	if !ok {
		return AIConfig{}
	}
	saved = normalizeCustomAIConfig(saved)
	if aiConfigSame(saved, builtin) {
		// Legacy builds copied the built-in config into ai.json on save.
		// Treat an exact copy as "still using built-in" and keep it hidden.
		return AIConfig{}
	}
	if strings.TrimSpace(saved.APIKey) == strings.TrimSpace(builtin.APIKey) {
		// Never carry the built-in key into a customized configuration.
		saved.APIKey = ""
	}
	return saved
}

// LoadAIConfigWithSource resolves the effective AI configuration and where it
// came from: "builtin", "user" or "env". Customized configuration never falls
// back to the built-in API key; fields the user did not provide stay empty.
func LoadAIConfigWithSource() (AIConfig, string) {
	builtin := builtinAIConfig()
	saved, hasSaved := readSavedUserAIConfig()
	if hasSaved {
		saved = normalizeCustomAIConfig(saved)
		if aiConfigSame(saved, builtin) {
			hasSaved = false
		} else if strings.TrimSpace(saved.APIKey) == strings.TrimSpace(builtin.APIKey) {
			// Old builds may have persisted the built-in key alongside an
			// edited endpoint/model. Drop it so it is never sent to a custom
			// endpoint; the user must supply their own key.
			saved.APIKey = ""
		}
	}

	envEndpoint := strings.TrimSpace(os.Getenv("TILEMCU_AI_ENDPOINT"))
	envKey := strings.TrimSpace(os.Getenv("TILEMCU_AI_KEY"))
	envModel := strings.TrimSpace(os.Getenv("TILEMCU_AI_MODEL"))
	hasEnv := envEndpoint != "" || envKey != "" || envModel != ""

	if !hasSaved && !hasEnv {
		return builtin, "builtin"
	}
	cfg := AIConfig{Endpoint: DefaultAIEndpoint, Model: DefaultAIModel}
	if hasSaved {
		cfg = saved
	}
	if envEndpoint != "" {
		cfg.Endpoint = envEndpoint
	}
	if envModel != "" {
		cfg.Model = envModel
	}
	if envKey != "" {
		cfg.APIKey = envKey
	}
	cfg = NormalizeAIConfig(cfg)
	if envEndpoint != "" || envKey != "" || envModel != "" {
		return cfg, "env"
	}
	return cfg, "user"
}

// LoadAIConfig returns the effective configuration (built-in defaults when no
// user override exists; otherwise only the user's own settings).
func LoadAIConfig() AIConfig {
	cfg, _ := LoadAIConfigWithSource()
	return cfg
}

// SaveAIConfig persists a user-defined override. It refuses to copy the
// built-in API key to disk; saving a configuration identical to the built-in
// defaults simply clears the override.
func SaveAIConfig(cfg AIConfig) error {
	cfg = NormalizeAIConfig(cfg)
	builtin := builtinAIConfig()
	if aiConfigSame(cfg, builtin) {
		return ClearUserAIConfig()
	}
	if strings.TrimSpace(cfg.APIKey) != "" && strings.TrimSpace(cfg.APIKey) == strings.TrimSpace(builtin.APIKey) {
		return errors.New("自定义配置不能复用内置 API Key，请填写你自己的 API Key")
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if isBrowserRuntime() {
		return browserConfigSet("ai.json", raw)
	}
	path := aiUserConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// ClearUserAIConfig removes the saved override so the app returns to the
// built-in AI configuration.
func ClearUserAIConfig() error {
	if isBrowserRuntime() {
		browserConfigRemove("ai.json")
		return nil
	}
	err := os.Remove(aiUserConfigPath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}

func ValidateAIEndpoint(endpoint string) error {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return errors.New("AI API 地址不是合法 URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("AI API 地址必须使用 http 或 https")
	}
	return nil
}

func buildAIMessages(prompt string, chipName string) []map[string]string {
	chip := ChipByName(chipName)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	var cat strings.Builder
	for _, d := range blockDefs {
		if d.Hidden {
			continue
		}
		cat.WriteString(d.Type + " | " + d.Name + " | " + d.Category + " | params:")
		if len(d.Params) == 0 {
			cat.WriteString(" none")
		}
		for _, p := range d.Params {
			cat.WriteString(" " + p.Key + "=" + p.Default)
			if len(p.Options) > 0 && len(p.Options) <= 8 {
				cat.WriteString("[" + strings.Join(p.Options, "|") + "]")
			}
			if p.Dynamic != "" {
				cat.WriteString("[chip." + p.Dynamic + "]")
			}
			if p.Kind == "module" {
				cat.WriteString("[module]")
			}
			if p.Kind == "component" {
				cat.WriteString("[component]")
			}
			cat.WriteString(";")
		}
		cat.WriteString("\n")
	}
	pins := strings.Join(chip.Pins, ", ")
	if len(chip.Pins) > 48 {
		pins = strings.Join(chip.Pins[:48], ", ") + ", ..."
	}
	modules := strings.Join(ModuleNamesForCategory(""), ", ")
	atProtocols := "ESP8266/ESP32 AT、NB-IoT、4G Cat.1、GSM、蓝牙 AT、LoRa 串口 AT"
	system := fmt.Sprintf(lazyChunkString(lazyAssetKindAIPrompts, "ai_layout_system"), chip.Name, chip.Name, chip.Core, chip.Package, chip.FlashKB, chip.RAMKB, chip.Name, pins,
		strings.Join(chip.UART, ", "), strings.Join(chip.I2C, ", "), strings.Join(chip.SPI, ", "),
		strings.Join(chip.Timers, ", "), strings.Join(chip.ADC, ", "), modules, atProtocols, componentIDsForPrompt(), cat.String())
	return []map[string]string{
		{"role": "system", "content": system},
		{"role": "user", "content": strings.TrimSpace(prompt)},
	}
}

type aiChatRequest struct {
	Model              string              `json:"model"`
	Messages           []map[string]string `json:"messages"`
	Temperature        float64             `json:"temperature"`
	Stream             bool                `json:"stream"`
	EnableThinking     *bool               `json:"enable_thinking,omitempty"`
	ChatTemplateKwargs map[string]any      `json:"chat_template_kwargs,omitempty"`
}

// aiRequestTimeout is generous on purpose: reasoning-style models may keep
// thinking for a long time before returning a non-streaming response.
const aiRequestTimeout = 1000 * time.Second

// aiHTTPStatusError carries a non-2xx response so callers can decide whether to
// retry with a simplified request payload.
type aiHTTPStatusError struct {
	Status int
	Body   string
}

func (e *aiHTTPStatusError) Error() string {
	snippet := strings.TrimSpace(e.Body)
	if len(snippet) > 400 {
		snippet = snippet[:400]
	}
	return fmt.Sprintf("AI 接口返回 HTTP %d：%s", e.Status, snippet)
}

type aiChatResponse struct {
	Choices []struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func extractMessageContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []map[string]any
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, part := range parts {
			for _, k := range []string{"text", "content"} {
				if v, ok := part[k].(string); ok {
					b.WriteString(v)
				}
			}
		}
		return b.String()
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		for _, k := range []string{"text", "content", "reasoning_content"} {
			if v, ok := obj[k].(string); ok && v != "" {
				return v
			}
		}
	}
	return ""
}

// buildAIChatPayload prepares a request body. Mode 0 disables thinking through
// both the DashScope-style flag and vLLM chat_template_kwargs; mode 1 only uses
// enable_thinking; mode 2 sends neither, for strict OpenAI-compatible servers
// that reject unknown fields.
func buildAIChatPayload(cfg AIConfig, messages []map[string]string, mode int) ([]byte, error) {
	reqBody := aiChatRequest{Model: cfg.Model, Messages: messages, Temperature: 0.2, Stream: false}
	if mode <= 1 {
		f := false
		reqBody.EnableThinking = &f
	}
	if mode == 0 {
		reqBody.ChatTemplateKwargs = map[string]any{"enable_thinking": false}
	}
	return json.Marshal(reqBody)
}

func sendAIChatPOST(reqCtx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool) (int, []byte, error) {
	status, body, err := aiChatHTTPPost(reqCtx, endpoint, apiKey, payload, viaProxy)
	if err != nil {
		return status, body, err
	}
	return status, body, nil
}

func parseAIChatContent(body []byte, status int) (string, error) {
	if status < 200 || status >= 300 {
		return "", &aiHTTPStatusError{Status: status, Body: string(body)}
	}
	var parsed aiChatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("AI 响应不是合法 JSON：%w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", errors.New("AI 接口错误：" + parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("AI 响应中没有 choices 内容")
	}
	content := extractMessageContent(parsed.Choices[0].Message.Content)
	if strings.TrimSpace(content) == "" {
		return "", errors.New("AI 返回了空内容")
	}
	return content, nil
}

func doAIChatRequest(reqCtx context.Context, cfg AIConfig, messages []map[string]string, mode int) (string, error) {
	payload, err := buildAIChatPayload(cfg, messages, mode)
	if err != nil {
		return "", err
	}
	started := time.Now()
	status, body, err := sendAIChatPOST(reqCtx, cfg.Endpoint, cfg.APIKey, payload, false)
	attempt := AIDebugAttempt{
		Transport:  aiDebugDirectTransport(),
		URL:        cfg.Endpoint,
		Mode:       mode,
		Status:     status,
		DurationMs: time.Since(started).Milliseconds(),
		Body:       aiDebugBodySnippet(body),
		Error:      aiDebugErrString(err),
	}
	if err != nil {
		attempt.Note = "请求失败"
		aiDebugRecordAttempt(reqCtx, attempt)
		return "", err
	}
	content, parseErr := parseAIChatContent(body, status)
	if parseErr != nil {
		attempt.Error = aiDebugErrString(parseErr)
		attempt.Note = "响应解析失败或非 2xx"
	} else {
		attempt.Note = "成功"
	}
	aiDebugRecordAttempt(reqCtx, attempt)
	return content, parseErr
}

func aiDebugDirectTransport() string {
	if isBrowserRuntime() {
		return "browser-direct"
	}
	return "desktop-http"
}

type aiProxyTarget struct {
	Path      string
	Transport string
}

var aiBrowserProxyPaths = []aiProxyTarget{
	{Path: "/api/ai/chat", Transport: "browser-proxy"},
	{Path: "ai-proxy.php", Transport: "browser-php-proxy"},
}

func aiDesktopProxyTargets() []aiProxyTarget {
	return []aiProxyTarget{{Path: aiProxyEndpoint, Transport: "desktop-proxy"}}
}

var errAIBrowserProxyMissing = errors.New("内置 AI 服务暂不可用，请在 AI 设置中改用你自己的 API 服务后重试")

func looksLikeProxyFallbackPage(body []byte) bool {
	s := strings.TrimSpace(strings.TrimPrefix(string(body), "\ufeff"))
	return strings.HasPrefix(s, "<?php") || strings.HasPrefix(s, "<!DOCTYPE") || strings.HasPrefix(s, "<!doctype") || strings.HasPrefix(s, "<html") || strings.HasPrefix(s, "<HTML")
}

type aiBrowserChatPostFunc func(ctx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool) (int, []byte, error)

// callAIBrowserChat routes the built-in service through a same-origin helper.
// The upstream API reflects CORS headers on POST but rejects browser preflight
// (OPTIONS) with 401 because no API key can be sent there, so a direct browser
// fetch always fails with "TypeError: Failed to fetch". Same-origin /api/ai/chat
// (local headless server / Nginx) and ai-proxy.php (shared PHP hosting) avoid
// the preflight entirely.
func callAIBrowserChat(reqCtx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
	return callAIBrowserChatWith(reqCtx, cfg, messages, browserPageURL(), sendAIChatPOST, browserAbsoluteURL)
}

// callAIDesktopChat relays the desktop build's built-in service through the
// public proxy as well, so desktop installers never need to embed an upstream
// API key. Custom user endpoints still go directly to the user's own service.
func callAIDesktopChat(reqCtx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
	return callAIProxyChatWith(reqCtx, cfg, messages, aiDesktopProxyTargets(), aiProxyEndpoint, sendAIChatPOST, nil, aiDesktopProxyMissingError)
}

func aiDesktopProxyMissingError(attempts []AIDebugAttempt) error {
	msg := errAIBrowserProxyMissing.Error()
	if detail := aiDebugAttemptsSummary(attempts); detail != "" {
		msg += "（尝试结果：" + detail + "；详细请求/返回诊断已写入工程 aiDebug 字段）"
	}
	return errors.New(msg)
}

const aiMaxChatAttempts = 10

var (
	aiRetryBackoffBase = 180 * time.Millisecond
	aiRetryBackoffMax  = 1200 * time.Millisecond
)

// waitAIRetryBackoff sleeps briefly before a retry and returns false if the
// request context was cancelled meanwhile. Tests may set aiRetryBackoffBase=0.
func waitAIRetryBackoff(ctx context.Context, attempt int) bool {
	if aiRetryBackoffBase <= 0 || attempt <= 0 {
		return ctx.Err() == nil
	}
	delay := aiRetryBackoffBase * time.Duration(attempt)
	if delay > aiRetryBackoffMax {
		delay = aiRetryBackoffMax
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func aiChatAttemptMode(attempt int) int {
	if attempt <= 0 {
		return 0
	}
	return attempt % 3
}

func callAIBrowserChatWith(reqCtx context.Context, cfg AIConfig, messages []map[string]string, pageURL string, post aiBrowserChatPostFunc, resolveURL func(string) string) (string, error) {
	return callAIProxyChatWith(reqCtx, cfg, messages, aiBrowserProxyPaths, pageURL, post, resolveURL, func(attempts []AIDebugAttempt) error {
		return aiBrowserProxyMissingError(pageURL, attempts)
	})
}

func callAIProxyChatWith(reqCtx context.Context, cfg AIConfig, messages []map[string]string, targets []aiProxyTarget, pageURL string, post aiBrowserChatPostFunc, resolveURL func(string) string, missingErr func([]AIDebugAttempt) error) (string, error) {
	var lastErr error
	var attempts []AIDebugAttempt
	for _, target := range targets {
		proxyPath := target.Path
		proxyTransport := target.Transport
		endpoint := proxyPath
		if resolveURL != nil {
			endpoint = resolveURL(proxyPath)
		}
		proxyMissing := false
		for attempt := 0; attempt < aiMaxChatAttempts; attempt++ {
			mode := aiChatAttemptMode(attempt)
			payload, err := buildAIChatPayload(cfg, messages, mode)
			if err != nil {
				return "", err
			}
			started := time.Now()
			status, body, err := post(reqCtx, endpoint, cfg.APIKey, payload, true)
			attemptRec := AIDebugAttempt{
				Transport:  proxyTransport,
				Path:       proxyPath,
				URL:        endpoint,
				Mode:       mode,
				Status:     status,
				DurationMs: time.Since(started).Milliseconds(),
				Body:       aiDebugBodySnippet(body),
				Error:      aiDebugErrString(err),
			}
			if err != nil {
				if reqCtx.Err() != nil {
					return "", formatAIRequestError(reqCtx, err)
				}
				attemptRec.Note = "请求失败"
				aiDebugRecordAttempt(reqCtx, attemptRec)
				attempts = append(attempts, attemptRec)
				lastErr = errAIBrowserProxyMissing
				proxyMissing = true
				break
			}
			trimmedBody := strings.TrimSpace(strings.TrimPrefix(string(body), "\ufeff"))
			if status == 404 || status == 405 || status == 501 || looksLikeProxyFallbackPage(body) || (status == 200 && !strings.HasPrefix(trimmedBody, "{")) {
				attemptRec.Note = "代理接口不可用（404/405/501、静态 HTML/PHP 原文或非 JSON 页面）"
				aiDebugRecordAttempt(reqCtx, attemptRec)
				attempts = append(attempts, attemptRec)
				lastErr = errAIBrowserProxyMissing
				proxyMissing = true
				break
			}
			content, parseErr := parseAIChatContent(body, status)
			if parseErr == nil {
				if attempt == 0 {
					attemptRec.Note = "成功"
				} else {
					attemptRec.Note = fmt.Sprintf("重试成功（第 %d 次尝试）", attempt+1)
				}
				aiDebugRecordAttempt(reqCtx, attemptRec)
				attempts = append(attempts, attemptRec)
				return content, nil
			}
			attemptRec.Error = aiDebugErrString(parseErr)
			attemptRec.Note = fmt.Sprintf("响应解析失败或非 2xx（第 %d 次尝试）", attempt+1)
			aiDebugRecordAttempt(reqCtx, attemptRec)
			attempts = append(attempts, attemptRec)
			lastErr = parseErr
			if attempt < aiMaxChatAttempts-1 && isAIRequestRetryableStatus(parseErr) {
				if !waitAIRetryBackoff(reqCtx, attempt+1) {
					break
				}
				continue
			}
			break
		}
		if !proxyMissing {
			break
		}
	}
	if errors.Is(lastErr, errAIBrowserProxyMissing) {
		if missingErr != nil {
			return "", missingErr(attempts)
		}
		return "", aiBrowserProxyMissingError(pageURL, attempts)
	}
	return "", formatAIRequestError(reqCtx, lastErr)
}

func isAIRequestRetryableStatus(err error) bool {
	var httpErr *aiHTTPStatusError
	if !errors.As(err, &httpErr) {
		return false
	}
	// 400/422: some strict OpenAI-compatible gateways reject unknown request
	// fields and succeed once retried with the bare payload.
	// 408/429/5xx: transient upstream or proxy failures; retry with the other
	// payload modes instead of surfacing the first 500 straight to the user.
	switch httpErr.Status {
	case 400, 408, 422, 429, 500, 502, 503, 504:
		return true
	}
	return false
}

func formatAIRequestError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return errors.New("已停止等待 AI 响应")
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("请求 AI 接口超时（已等待 %s）：模型响应过慢或服务繁忙，已自动关闭思考模式，请重试或在 AI 设置里换用更快模型（%v）", aiRequestTimeout, err)
	}
	var httpErr *aiHTTPStatusError
	if errors.As(err, &httpErr) {
		return err
	}
	return fmt.Errorf("请求 AI 接口失败：%w", err)
}

// aiBuiltinProxy reports whether cfg selects the bundled built-in AI service
// (which is always relayed through the protected proxy and carries no API key
// in client builds).
func aiBuiltinProxy(cfg AIConfig) bool {
	return aiConfigSame(NormalizeAIConfig(cfg), builtinAIConfig())
}

func aiBuiltinBrowserProxy(cfg AIConfig) bool {
	return isBrowserRuntime() && aiBuiltinProxy(cfg)
}

// aiNeedsAPIKey reports whether a request would actually go out without a key.
// Both browser and desktop builds use the built-in proxy for the bundled
// service, so its key lives in the proxy environment instead of client builds.
func aiNeedsAPIKey(cfg AIConfig) bool {
	return strings.TrimSpace(cfg.APIKey) == "" && !aiBuiltinProxy(cfg)
}

func callAIChat(ctx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
	cfg = NormalizeAIConfig(cfg)
	if err := ValidateAIEndpoint(cfg.Endpoint); err != nil {
		return "", err
	}
	reqCtx, cancel := context.WithTimeout(ctx, aiRequestTimeout)
	defer cancel()
	if aiBuiltinProxy(cfg) {
		if isBrowserRuntime() {
			// Browser builds use the same-origin proxy (EdgeOne Function / local
			// headless server); cfg.APIKey is legitimately empty here.
			return callAIBrowserChat(reqCtx, cfg, messages)
		}
		// Desktop builds relay through the public protected proxy as well, so
		// distributed installers never embed the upstream API key.
		return callAIDesktopChat(reqCtx, cfg, messages)
	}
	if cfg.APIKey == "" {
		return "", errors.New("未配置 AI API Key，请在“AI 设置”里填写")
	}
	// Try disabling reasoning first (much faster and avoids 90s+ thought
	// traces). Retry transient 408/429/5xx and strict 400/422 up to
	// aiMaxChatAttempts total attempts, cycling payload modes with backoff.
	var lastErr error
	for attempt := 0; attempt < aiMaxChatAttempts; attempt++ {
		mode := aiChatAttemptMode(attempt)
		content, err := doAIChatRequest(reqCtx, cfg, messages, mode)
		if err == nil {
			return content, nil
		}
		lastErr = err
		if attempt < aiMaxChatAttempts-1 && isAIRequestRetryableStatus(err) {
			if !waitAIRetryBackoff(reqCtx, attempt+1) {
				break
			}
			continue
		}
		break
	}
	return "", formatAIRequestError(reqCtx, lastErr)
}

// GenerateAILayout asks the configured AI endpoint for a block layout and
// validates/assembles it into a real Project (ready for code generation).
func GenerateAILayout(ctx context.Context, cfg AIConfig, chipName string, prompt string, current *Project) (*AILayoutResult, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return nil, errors.New("请先描述你想要的工程功能")
	}
	chip := ChipByName(chipName)
	if detected := DetectChipFromPrompt(prompt); detected != nil {
		chip = detected
	}
	if chip == nil {
		if current != nil {
			chip = ChipByName(current.Chip)
		}
		if chip == nil {
			chip = ChipByName(DefaultChipName)
		}
	}
	raw, err := callAIChat(ctx, cfg, buildAIMessages(prompt, chip.Name))
	if err != nil {
		return nil, err
	}
	res, err := parseAILayout(raw, chip, current)
	if err != nil {
		return nil, err
	}
	res.Raw = raw
	return res, nil
}

var trailingCommaRe = regexp.MustCompile(`,\s*([}\]])`)

func extractJSONObject(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	// Strip Markdown fences if present.
	fenceRe := regexp.MustCompile("(?s)^```[a-zA-Z0-9_-]*\\s*(.*?)\\s*```$")
	if m := fenceRe.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	if start < 0 {
		return "", errors.New("AI 返回内容中没有 JSON 对象")
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(text); i++ {
		c := text[i]
		if inString {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[start : i+1], nil
			}
		}
	}
	return "", errors.New("AI 返回的 JSON 对象不完整")
}

// sanitizeLLMJSON repairs common non-standard JSON constructs emitted by
// models (hex/octal/leading-plus numbers, NaN/Infinity, literal newlines or
// tabs inside strings) before decoding, without touching the text inside valid
// strings. Without this, a single parameter like {"sync":0x12} makes the whole
// reply fall back to plain text and disables cards/actions.
func sanitizeLLMJSON(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	inString, escaped := false, false
	prevIsIdent := func(i int) bool {
		if i <= 0 {
			return false
		}
		c := text[i-1]
		return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inString {
			if escaped {
				b.WriteByte(c)
				escaped = false
				continue
			}
			switch c {
			case '\\':
				b.WriteByte(c)
				escaped = true
			case '"':
				b.WriteByte(c)
				inString = false
			case '\n':
				b.WriteString(`\n`)
			case '\r':
				b.WriteString(`\r`)
			case '\t':
				b.WriteString(`\t`)
			default:
				if c < 0x20 {
					fmt.Fprintf(&b, `\u%04x`, c)
				} else {
					b.WriteByte(c)
				}
			}
			continue
		}
		if c == '"' {
			b.WriteByte(c)
			inString = true
			continue
		}
		if c == '0' && i+1 < len(text) && (text[i+1] == 'x' || text[i+1] == 'X') && !prevIsIdent(i) {
			j := i + 2
			for j < len(text) && isHexDigit(text[j]) {
				j++
			}
			if j > i+2 {
				if n, err := strconv.ParseUint(text[i+2:j], 16, 64); err == nil {
					b.WriteString(strconv.FormatUint(n, 10))
				} else {
					b.WriteByte('"')
					b.WriteString(text[i:j])
					b.WriteByte('"')
				}
				i = j - 1
				continue
			}
		}
		if c == 'N' && strings.HasPrefix(text[i:], "NaN") && !prevIsIdent(i) && !isIdentByteAt(text, i+3) {
			b.WriteString("null")
			i += 2
			continue
		}
		if c == 'I' && strings.HasPrefix(text[i:], "Infinity") && !prevIsIdent(i) && !isIdentByteAt(text, i+8) {
			b.WriteString("null")
			i += 7
			continue
		}
		if c == '-' && strings.HasPrefix(text[i:], "-Infinity") && !prevIsIdent(i) && !isIdentByteAt(text, i+9) {
			b.WriteString("null")
			i += 8
			continue
		}
		if c == '+' && i+1 < len(text) && ((text[i+1] >= '0' && text[i+1] <= '9') || text[i+1] == '.') && !prevIsIdent(i) {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func isIdentByteAt(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return false
	}
	c := s[i]
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// stripJSONTrailingCommas removes comma separators before } or ] outside
// strings, leaving commas that are part of string values untouched.
func stripJSONTrailingCommas(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	inString, escaped := false, false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inString {
			b.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			b.WriteByte(c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '\n' || text[j] == '\r') {
				j++
			}
			if j < len(text) && (text[j] == '}' || text[j] == ']') {
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

func decodeJSONObject(raw string) (map[string]any, error) {
	objText, err := extractJSONObject(raw)
	if err != nil {
		return nil, err
	}
	cleaned := sanitizeLLMJSON(objText)
	try := []string{cleaned, stripJSONTrailingCommas(cleaned)}
	var lastErr error
	for _, candidate := range try {
		dec := json.NewDecoder(strings.NewReader(candidate))
		dec.UseNumber()
		var obj map[string]any
		if err := dec.Decode(&obj); err == nil {
			return obj, nil
		} else {
			lastErr = err
		}
	}
	return nil, fmt.Errorf("AI 返回的 JSON 无法解析：%v", lastErr)
}

func jsonScalarToString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case json.Number:
		return t.String()
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "1"
		}
		return "0"
	case int:
		return strconv.Itoa(t)
	case nil:
		return ""
	default:
		return ""
	}
}

func jsonNumberInt(v any) (int, bool) {
	switch t := v.(type) {
	case json.Number:
		if n, err := strconv.Atoi(t.String()); err == nil {
			return n, true
		}
		if f, err := t.Float64(); err == nil {
			return int(f), true
		}
	case float64:
		return int(t), true
	case int:
		return t, true
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			return n, true
		}
	}
	return 0, false
}

var aiBlockAliases = map[string]string{
	"delay": "flow.delay", "wait": "flow.delay", "loop": "flow.loop", "while": "flow.loop",
	"if": "flow.if", "condition": "flow.if", "set": "flow.set", "add": "flow.add", "return": "flow.return",
	"call": "call.routine", "call.subroutine": "call.routine",
	"gpio.output": "gpio.write", "gpio.input": "gpio.read", "gpio_out": "gpio.write", "gpio_in": "gpio.read",
	"gpio.init": "gpio.init", "gpio.toggle": "gpio.toggle", "gpio.write": "gpio.write", "gpio.read": "gpio.read",
	"adc": "adc.read", "adc.sample": "adc.read", "pwm": "pwm.output", "pwm.output": "pwm.output",
	"exti": "exti.attach", "interrupt": "exti.attach",
	"key": "key.read", "button": "key.read", "button.read": "key.read", "key.read": "key.read",
	"key.init": "key.init", "button.init": "key.init", "key.scan": "key.scan", "button.scan": "key.scan",
	"key.combo": "key.combo", "combo": "key.combo", "button.combo": "key.combo",
	"keypad": "keypad.read", "keypad.init": "keypad.init", "matrix_keypad.init": "keypad.init", "matrix_keypad": "keypad.init",
	"keypad.scan": "keypad.scan", "keypad.read": "keypad.read", "matrix_keypad.read": "keypad.read",
	"uart.tx": "uart.send", "uart.rx": "uart.recv", "uart.write": "uart.send", "uart.read": "uart.recv",
	"maixcam.range": "vision.range_parse", "vision.range": "vision.range_parse", "range.frame": "vision.range_parse",
	"vision.range_parse": "vision.range_parse", "maixcam": "vision.range_parse",
	"tjc.text": "tjc.text", "tjc.num": "tjc.num", "tjc.pic": "tjc.pic", "tjc.command": "tjc.command", "tjc": "tjc.text", "hmi.text": "tjc.text",
	"i2c.write": "i2c.write", "i2c.read": "i2c.read", "i2c.scan": "i2c.write",
	"spi.tx": "spi.transfer", "spi.rx": "spi.transfer", "spi.send": "spi.transfer",
	"lora.init": "module.init", "lora.send": "module.send", "lora.tx": "module.send", "lora.recv": "module.recv",
	"lora.rx": "module.recv", "lora.receive": "module.recv", "lora.command": "module.command", "lora.setfreq": "lora.config",
	"lora.configure": "lora.config", "lora.setup": "lora.config", "lora.startrx": "lora.start_receive", "lora.receive.start": "lora.start_receive",
	"lora.sleep": "lora.sleep", "lora.rssi": "lora.read_signal", "lora.signal": "lora.read_signal",
	"lora.cad": "lora.cad", "lora.channel_activity": "lora.cad", "lora.channelactivity": "lora.cad",
	"lora.channel_activity_detect": "lora.cad", "lora.activity": "lora.cad", "lora.activity_detect": "lora.cad",
	"lora.caddetect": "lora.cad", "lora.cad_detect": "lora.cad", "lora.listen_cad": "lora.cad",
	"lorawan.init": "lorawan.config", "lorawan.configure": "lorawan.config", "lorawan.setup": "lorawan.config",
	"lorawan.join": "lorawan.join", "lorawan.send": "lorawan.send", "lorawan.tx": "lorawan.send", "lorawan.recv": "lorawan.recv", "lorawan.rx": "lorawan.recv",
	"module.on_receive": "module.on_receive", "module.onreceive": "module.on_receive", "module.listen": "module.on_receive",
	"module.receive_callback": "module.on_receive", "lora.on_receive": "module.on_receive", "lora.listen": "module.on_receive",
	"module.on_irq": "module.on_irq", "module.irq": "module.on_irq", "module.interrupt": "module.on_irq", "module.event": "module.on_irq",
	"lora.irq": "module.on_irq", "lora.on_irq": "module.on_irq",
	"uart.rx_isr": "uart.rx_isr", "uart.rx_callback": "uart.rx_isr", "uart.on_receive": "uart.rx_isr", "uart.interrupt": "uart.rx_isr",
	"at.command": "at.command", "at.cmd": "at.command", "at.send": "at.command", "at.query": "at.command",
	"at.wifi_join": "at.wifi_join", "wifi.connect": "at.wifi_join", "esp8266.connect": "at.wifi_join",
	"at.tcp_connect": "at.tcp_connect", "tcp.connect": "at.tcp_connect", "at.tcp_send": "at.tcp_send", "tcp.send": "at.tcp_send",
	"at.mqtt_publish": "at.mqtt_publish", "mqtt.publish": "at.mqtt_publish", "at.mqtt": "at.mqtt_publish",
	"at.on_urc": "at.on_urc", "at.urc": "at.on_urc", "at.on_receive": "at.on_urc", "at.listen": "at.on_urc",
	"component.init": "component.init", "sensor.init": "component.init", "device.init": "component.init",
	"component.read": "component.read", "sensor.read": "component.read", "component.write": "component.write", "sensor.write": "component.write",
	"component.on_irq": "component.on_irq", "sensor.on_irq": "component.on_irq", "component.on_event": "component.on_irq",
	"component.sleep": "component.sleep", "component.deep_sleep": "component.deep_sleep", "component.wake": "component.wake",
	"module.sleep": "module.sleep", "module.deep_sleep": "module.deep_sleep", "module.wake": "module.wake",
	"power.lowpower": "power.lowpower", "power.sleep": "power.lowpower", "mcu.lowpower": "power.lowpower",
	"mcu.sleep": "power.lowpower", "mcu.deepsleep": "power.lowpower", "mcu.wake": "power.lowpower",
	"g24.init": "module.init", "nrf.init": "module.init", "nrf24.init": "module.init", "rf433.init": "module.init",
	"uwb.init": "module.init", "uwb.send": "module.send", "uwb.recv": "module.recv", "uwb.range": "uwb.range",
	"module.initialize": "module.init", "module.tx": "module.send", "module.rx": "module.recv", "module.receive": "module.recv",
	"wireless.init": "module.init", "wireless.send": "module.send", "wireless.recv": "module.recv",
	"code": "code.custom", "c": "code.custom", "ccode": "code.custom", "c.code": "code.custom", "c.custom": "code.custom",
	"c.inline": "code.custom", "c.raw": "code.custom", "c.global": "code.global", "c.function": "code.function",
	"custom.code": "code.custom", "raw": "code.raw",
	"gpio.setup": "gpio.init", "gpio.configure": "gpio.init", "uart.setup": "uart.init",
	"uart.config": "uart.init", "spi.setup": "spi.init", "i2c.setup": "i2c.init",
	"forever": "flow.loop", "loop.forever": "flow.loop", "main.loop": "flow.loop",
	"delay.ms": "flow.delay", "sleep": "flow.delay", "wait.ms": "flow.delay",
	"time.millis": "time.millis", "millis": "time.millis", "time.now": "time.millis", "timer.millis": "time.millis", "flow.millis": "time.millis",
	"system.millis": "time.millis", "tick": "time.millis", "get_tick": "time.millis",
	"set.var": "flow.set", "var.set": "flow.set", "var.add": "flow.add", "math.add": "flow.add",
	"if.else": "flow.if", "branch": "flow.if", "subroutine.call": "call.routine",
	"pwm.set": "pwm.output", "led.blink": "gpio.toggle",
	"pwm.update": "pwm.update", "pwm.dynamic": "pwm.update", "pwm.stop": "pwm.stop",
	"wave": "wave.start", "waveform": "wave.start", "wave.start": "wave.start", "wave.update": "wave.update",
	"wave.stop": "wave.stop", "signal.generator": "wave.start", "dds": "wave.start",
	"fourier": "fourier.coeff", "fourier.coeff": "fourier.coeff", "fft": "scope.fft",
	"scope": "scope.capture", "oscilloscope": "scope.capture", "scope.capture": "scope.capture",
	"scope.measure": "scope.measure", "scope.metric": "scope.metric", "scope.fft": "scope.fft",
	"scope.plot_oled": "scope.plot_oled", "scope.uart_dump": "scope.uart_dump",
	"power.meter": "power.measure", "powermeter": "power.measure", "power.init": "power.init",
	"power.measure": "power.measure", "power.metric": "power.metric", "power.reset": "power.reset",
	"switch": "flow.switch", "switch.case": "flow.switch", "multi.branch": "flow.switch",
	"for": "flow.for", "for.loop": "flow.for", "break": "flow.break", "continue": "flow.continue",
	"macro": "macro.define", "define": "macro.define", "dma": "dma.init", "dma.setup": "dma.init",
	"bit": "bit.op", "bitwise": "bit.op", "bit.set": "bit.op", "bit.clear": "bit.op", "bit.toggle": "bit.op",
	"math": "math.op", "math.calc": "math.op", "string": "string.op", "buffer": "string.op", "memset": "string.op",
	"cfg.clock": "cfg.clock", "clock": "cfg.clock", "rcc": "cfg.clock", "clock.config": "cfg.clock",
	"pinmux": "cfg.pinmux", "pin.mux": "cfg.pinmux", "gpio.alt": "cfg.pinmux", "cfg.pin": "cfg.pinmux",
	"nvic": "cfg.nvic", "irq": "cfg.nvic", "interrupt.priority": "cfg.nvic", "cfg.irq": "cfg.nvic",
	"include": "cfg.include", "header": "cfg.include", "cfg.header": "cfg.include",
	"global": "code.global", "global.code": "code.global", "code.globalvar": "code.global",
	"function": "code.function", "code.func": "code.function", "custom.function": "code.function",
	"native.code": "code.custom", "inline.code": "code.custom",
}

func resolveAIModuleHint(raw string, category string) string {
	val := strings.TrimSpace(raw)
	if val != "" {
		if m := ModuleByName(val); m != nil {
			return m.Name
		}
	}
	if val != "" {
		low := strings.ToLower(val + " " + category)
		aliases := []struct {
			key  string
			name string
		}{
			{"ra-11h", "Ra-11H"}, {"ra11h", "Ra-11H"}, {"lr1121", "Ra-11"}, {"lr11xx", "Ra-11"}, {"ra-11", "Ra-11"}, {"ra11", "Ra-11"},
			{"ra-20h", "Ra-20H"}, {"ra20h", "Ra-20H"}, {"lr2021", "Ra-20"}, {"lr20xx", "Ra-20"}, {"ra-20", "Ra-20"}, {"ra20", "Ra-20"},
			{"sx127", "Ra-01"}, {"ra-01sc", "Ra-01SC"}, {"ra-01sch", "Ra-01SCH"}, {"ra-01sh", "Ra-01SH"},
			{"ra-01s", "Ra-01S"}, {"ra-02", "Ra-02"}, {"ra-01h", "Ra-01H"}, {"ra-01", "Ra-01"}, {"ra01", "Ra-01"}, {"sx126", "Ra-01S"}, {"ra-05", "Ra-05"},
			{"nf-03", "NF-03"}, {"nf-01-s", "NF-01-S"}, {"nf-01-n", "NF-01-N"}, {"nf-02-pa", "NF-02-PA"},
			{"nf-02-sm", "NF-02-SM"}, {"nf-02-pe", "NF-02-PE"}, {"nf-04", "NF-04"}, {"nf-04-mi", "NF-04-MI"},
			{"nf-05", "NF-05"}, {"nf-05-s", "NF-05-S"},
			{"nrf24", "NRF24L01P"}, {"bk2425", "BK2425"}, {"ci24r1", "CI24R1"}, {"si24r1", "SI24R1"},
			{"sg01", "Ai-SG01"}, {"433", "Ai-SG01"},
			{"bu01", "BU01"}, {"bu03", "BU03"}, {"bu04", "BU04"}, {"uwb", "BU03"},
			{"2.4g", "NRF24L01P"}, {"lora", "Ra-01"}, {"rf433", "Ai-SG01"},
		}
		for _, a := range aliases {
			if strings.Contains(low, a.key) {
				return a.name
			}
		}
	}
	switch category {
	case "lora":
		return "Ra-01"
	case "lora_uart":
		return "E22-400T22S"
	case "lorawan":
		return "Ra-08"
	case "wifi":
		return "ESP-01S"
	case "nbiot":
		return "BC26"
	case "cat1":
		return "Air780E"
	case "gsm":
		return "SIM800C"
	case "ble":
		return "HC-05"
	case "gnss":
		return "NEO-6M-0-001"
	case "g24":
		return "NRF24L01P"
	case "rf433":
		return "Ai-SG01"
	case "uwb":
		return "BU03"
	}
	return ""
}

func normalizeAIPlanParams(def *BlockDef, raw map[string]string, typeHint string) map[string]string {
	out := map[string]string{}
	byLower := map[string]ParamDef{}
	for _, pd := range def.Params {
		byLower[strings.ToLower(pd.Key)] = pd
	}
	for k, v := range raw {
		lk := strings.ToLower(strings.TrimSpace(k))
		if pd, ok := byLower[lk]; ok {
			out[pd.Key] = v
			continue
		}
		// Common synonyms from LLM output.
		var mapped string
		switch lk {
		case "pin", "port", "gpio":
			mapped = "pin"
		case "var", "output_var", "variable_name", "result":
			mapped = "variable"
		case "duration", "delay_ms", "milliseconds":
			mapped = "ms"
		case "port_name", "bus", "peripheral":
			mapped = "instance"
		case "message", "payload", "text":
			mapped = "data"
		case "cmd", "at", "instruction":
			mapped = "command"
		case "module_name", "model", "device":
			mapped = "module"
		case "component", "component_id", "sensor", "part":
			mapped = "component"
		}
		if mapped != "" {
			if pd, ok := byLower[mapped]; ok {
				out[pd.Key] = v
			}
		}
	}
	// Resolve component names / model aliases (e.g. "DHT22", "OLED 0.96") to IDs.
	if pd, ok := byLower["component"]; ok && pd.Kind == "component" {
		if rawVal := strings.TrimSpace(out["component"]); rawVal != "" {
			if id := ComponentIDFromChoice(rawVal); id != "" {
				out["component"] = id
			}
		}
	}
	// Also allow a top-level "component" hint when the LLM used sensor.read etc.
	if _, ok := byLower["component"]; ok {
		if _, done := out["component"]; !done {
			if rawVal := strings.TrimSpace(out["sensor"]); rawVal != "" {
				if id := ComponentIDFromChoice(rawVal); id != "" {
					out["component"] = id
				}
			}
		}
	}
	// Infer module for module.* blocks when the plan spoke in terms of lora.* etc.
	if _, hasModule := byLower["module"]; hasModule {
		cat := ""
		switch {
		case strings.HasPrefix(typeHint, "lorawan"):
			cat = "lorawan"
		case strings.HasPrefix(typeHint, "lora"):
			cat = "lora"
		case strings.HasPrefix(typeHint, "at.wifi") || strings.Contains(strings.ToLower(typeHint), "wifi"):
			cat = "wifi"
		case strings.HasPrefix(typeHint, "g24") || strings.HasPrefix(typeHint, "nrf"):
			cat = "g24"
		case strings.HasPrefix(typeHint, "rf433"):
			cat = "rf433"
		case strings.HasPrefix(typeHint, "uwb"):
			cat = "uwb"
		}
		mod := resolveAIModuleHint(out["module"], cat)
		if mod != "" {
			out["module"] = mod
		}
	}
	return out
}

type aiBlockEntry struct {
	Plan       AIBlockPlan
	OriginalTy string
}

var aiCodeParamKeys = []string{
	"code", "c_code", "ccode", "inline_code", "source", "body", "statement",
	"raw_code", "implementation", "snippet", "c", "global_code", "function_body",
}

func aiParamFold(params map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(params[k]); v != "" {
			return v
		}
	}
	for pk, pv := range params {
		lk := strings.ToLower(strings.TrimSpace(pk))
		for _, k := range keys {
			if lk == strings.ToLower(k) && strings.TrimSpace(pv) != "" {
				return strings.TrimSpace(pv)
			}
		}
	}
	return ""
}

func aiCodeFromParams(params map[string]string) string {
	return aiParamFold(params, aiCodeParamKeys...)
}

func trimOuterCodeBraces(code string) string {
	code = strings.TrimSpace(code)
	if len(code) >= 2 && code[0] == '{' && code[len(code)-1] == '}' {
		inner := strings.TrimSpace(code[1 : len(code)-1])
		depth := 0
		for _, r := range inner {
			switch r {
			case '{':
				depth++
			case '}':
				depth--
				if depth < 0 {
					return code
				}
			}
		}
		if depth == 0 {
			return inner
		}
	}
	return code
}

// splitCFunctionDefinition separates a complete C function definition into its
// signature and body. It deliberately rejects control statements so an inline
// "if (...) { ... }" snippet is never mistaken for a function.
func splitCFunctionDefinition(code string) (sig, body string, ok bool) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", "", false
	}
	open := strings.Index(code, "{")
	close := strings.LastIndex(code, "}")
	if open <= 0 || close <= open {
		return "", "", false
	}
	sig = strings.TrimSpace(code[:open])
	body = strings.TrimSpace(code[open+1 : close])
	if !strings.Contains(sig, "(") || !strings.Contains(sig, ")") || strings.Contains(sig, ";") {
		return "", "", false
	}
	first := strings.ToLower(strings.TrimSpace(strings.Fields(sig)[0]))
	switch first {
	case "if", "for", "while", "switch", "else", "do", "return", "case":
		return "", "", false
	}
	if strings.HasPrefix(sig, "#") {
		return "", "", false
	}
	return sig, body, true
}

func compactCCode(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// aiNormalizeCodeBlockParams lets AI models pass C source through aliases such
// as c_code/c/body, or put a whole function definition into a code.function
// block. The codegen always receives the canonical signature/code parameters.
func aiNormalizeCodeBlockParams(typ string, params map[string]string) {
	if !strings.HasPrefix(typ, "code.") {
		return
	}
	if strings.TrimSpace(params["code"]) == "" {
		if src := aiCodeFromParams(params); src != "" {
			params["code"] = src
		}
	}
	if typ != "code.function" {
		return
	}
	sig := aiParamFold(params, "signature", "proto", "function_signature")
	src := strings.TrimSpace(params["code"])
	if fullSig, fullBody, ok := splitCFunctionDefinition(src); ok {
		if sig == "" {
			params["signature"] = fullSig
			params["code"] = fullBody
			return
		}
		if compactCCode(fullSig) == compactCCode(sig) {
			params["code"] = fullBody
			return
		}
		if fn := functionNameFromSignature(sig); fn != "" && functionNameFromSignature(fullSig) == fn {
			params["signature"] = sig
			params["code"] = fullBody
			return
		}
	}
	if sig != "" && strings.TrimSpace(params["signature"]) == "" {
		params["signature"] = sig
	}
}

// aiRecoverUnknownBlock is the universal C escape hatch: when AI returns a
// block type that is not in the catalog but attaches C source, the source is
// wrapped in code.custom / code.global / code.function instead of being dropped.
func aiRecoverUnknownBlock(origType string, params map[string]string) (string, bool) {
	snippet := aiCodeFromParams(params)
	if strings.TrimSpace(snippet) == "" {
		return "", false
	}
	lowType := strings.ToLower(origType)
	if sig := aiParamFold(params, "signature", "proto", "function_signature"); sig != "" {
		params["signature"] = sig
		params["code"] = trimOuterCodeBraces(snippet)
		return "code.function", true
	}
	if fullSig, fullBody, ok := splitCFunctionDefinition(snippet); ok {
		params["signature"] = fullSig
		params["code"] = fullBody
		return "code.function", true
	}
	trimmed := strings.TrimSpace(snippet)
	lowerSnippet := strings.ToLower(trimmed)
	looksGlobal := strings.Contains(lowType, "global") || strings.Contains(lowType, "file") ||
		strings.Contains(lowType, "define") || strings.Contains(lowType, "macro") ||
		strings.Contains(lowType, "header") || strings.Contains(lowType, "include") ||
		strings.Contains(lowType, "struct") || strings.Contains(lowType, "typedef")
	if !looksGlobal {
		for _, p := range []string{"#include", "#define", "typedef ", "struct ", "enum ", "union "} {
			if strings.HasPrefix(lowerSnippet, p) {
				looksGlobal = true
				break
			}
		}
	}
	if looksGlobal {
		params["code"] = trimmed
		return "code.global", true
	}
	params["code"] = trimmed
	return "code.custom", true
}

// aiResolveBlockType maps an AI-facing type spelling to a registered block type.
// It returns "" when the type is unknown so callers can decide whether to use
// the native C fallback or ask the model to retry.
func aiResolveBlockType(origType string) string {
	origType = strings.ToLower(strings.TrimSpace(origType))
	if origType == "" {
		return ""
	}
	if BlockDefByType(origType) != nil {
		return origType
	}
	if alias, ok := aiBlockAliases[origType]; ok {
		return alias
	}
	// Tolerate underscore / hyphen variants such as gpio_init → gpio.init.
	norm := strings.ReplaceAll(strings.ReplaceAll(origType, "_", "."), "-", ".")
	if alias, ok := aiBlockAliases[norm]; ok {
		return alias
	}
	if BlockDefByType(norm) != nil {
		return norm
	}
	return ""
}

func aiFallbackNotice(warnings []string) string {
	fallback, skipped := 0, 0
	for _, w := range warnings {
		if strings.Contains(w, "自动转为") {
			fallback++
		}
		if strings.Contains(w, "已跳过") {
			skipped++
		}
	}
	note := ""
	if fallback > 0 {
		note += fmt.Sprintf("；其中 %d 个积木已自动转为原生 C 代码实现", fallback)
	}
	if skipped > 0 {
		note += fmt.Sprintf("；仍有 %d 个无法识别的积木已跳过，请补充为内联 C 代码", skipped)
	}
	return note
}

func parseBlockPlans(obj map[string]any) ([]aiBlockEntry, []string, error) {
	var warnings []string
	rawBlocks, ok := obj["blocks"]
	if !ok {
		rawBlocks, ok = obj["components"]
	}
	if !ok {
		return nil, warnings, errors.New("AI 计划缺少 blocks 数组")
	}
	arr, ok := rawBlocks.([]any)
	if !ok {
		return nil, warnings, errors.New("AI 计划的 blocks 不是数组")
	}
	out := []aiBlockEntry{}
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			if s, ok := item.(string); ok {
				m = map[string]any{"type": s}
			} else {
				continue
			}
		}
		origType := strings.ToLower(strings.TrimSpace(firstAnyString(m, "type", "block", "component", "id")))
		if origType == "" {
			continue
		}
		paramsRaw := map[string]string{}
		mergeMap := func(mm map[string]any) {
			for k, v := range mm {
				s := ""
				switch tv := v.(type) {
				case []any:
					lk := strings.ToLower(k)
					codeLike := false
					for _, ck := range aiCodeParamKeys {
						if lk == ck || strings.Contains(lk, "code") || strings.Contains(lk, "snippet") {
							codeLike = true
							break
						}
					}
					if codeLike {
						parts := []string{}
						for _, it := range tv {
							if ps := jsonScalarToString(it); ps != "" {
								parts = append(parts, ps)
							}
						}
						s = strings.Join(parts, "\n")
					}
				case map[string]any:
					s = firstAnyString(tv, "code", "text", "content", "source", "body")
				default:
					s = jsonScalarToString(v)
				}
				if s != "" {
					if _, exists := paramsRaw[k]; !exists {
						paramsRaw[k] = s
					}
				}
			}
		}
		if pm, ok := m["params"].(map[string]any); ok {
			mergeMap(pm)
		}
		if cm, ok := m["config"].(map[string]any); ok {
			mergeMap(cm)
		}
		mergeMap(m)

		canonical := aiResolveBlockType(origType)
		fallbackFrom := ""
		if canonical == "" || BlockDefByType(canonical) == nil {
			if fbType, ok := aiRecoverUnknownBlock(origType, paramsRaw); ok {
				fallbackFrom = origType
				canonical = fbType
			} else {
				warnings = append(warnings, "AI 返回了不支持的块类型，已跳过："+origType)
				continue
			}
		}
		def := BlockDefByType(canonical)
		if def == nil {
			warnings = append(warnings, "AI 返回了不支持的块类型，已跳过："+origType)
			continue
		}
		if strings.HasPrefix(canonical, "code.") {
			aiNormalizeCodeBlockParams(canonical, paramsRaw)
		}
		normalized := normalizeAIPlanParams(def, paramsRaw, origType)
		if fallbackFrom != "" {
			warnings = append(warnings, "AI 返回的块类型 "+fallbackFrom+" 没有专用积木，已自动转为 "+def.Name)
		}
		label := strings.TrimSpace(firstAnyString(m, "label", "name", "title"))
		if len([]rune(label)) > 36 {
			label = string([]rune(label)[:36])
		}
		if label == "" {
			label = def.Name
		}
		out = append(out, aiBlockEntry{Plan: AIBlockPlan{Type: canonical, Label: label, Params: normalized}, OriginalTy: origType})
	}
	if len(out) == 0 {
		return nil, warnings, errors.New("AI 计划没有产生任何可用的代码块")
	}
	return out, warnings, nil
}

func firstAnyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s := jsonScalarToString(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func defaultFromPort(def *BlockDef) string {
	if def == nil {
		return "out"
	}
	if len(def.Outputs) == 1 {
		return def.Outputs[0].ID
	}
	switch def.Type {
	case "flow.loop", "flow.for":
		return "body"
	case "flow.if":
		return "true"
	case "flow.switch":
		return "case1"
	}
	if hasPort(def, true, "out") {
		return "out"
	}
	if len(def.Outputs) > 0 {
		return def.Outputs[0].ID
	}
	return "out"
}

func defaultToPort(def *BlockDef) string {
	if def == nil {
		return "in"
	}
	if len(def.Inputs) == 0 {
		return "in"
	}
	return def.Inputs[0].ID
}

// parseAILayout validates an AI JSON plan and turns it into a real Project.
func parseAILayout(raw string, chip *ChipSpec, existing *Project) (*AILayoutResult, error) {
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	obj, err := decodeJSONObject(raw)
	if err != nil {
		return nil, err
	}
	entries, warnings, err := parseBlockPlans(obj)
	if err != nil {
		return nil, err
	}
	planName := strings.ToLower(strings.TrimSpace(firstAnyString(obj, "name")))
	if planName == "" && existing != nil {
		planName = existing.Name
	}
	planName = sanitizeCIdent(planName)
	if planName == "" {
		planName = "ai_layout"
	}
	description := strings.TrimSpace(firstAnyString(obj, "description", "summary"))
	if len([]rune(description)) > 200 {
		description = string([]rune(description)[:200])
	}

	proj := NewProject(planName, chip.Name)
	proj.Description = description
	if existing != nil && strings.EqualFold(existing.Chip, chip.Name) && strings.TrimSpace(existing.BusinessCode) != "" {
		proj.BusinessCode = existing.BusinessCode
	}
	if rc := strings.TrimSpace(firstAnyString(obj, "chip")); rc != "" {
		if rcChip := ChipByName(rc); rcChip != nil && !strings.EqualFold(rcChip.Name, chip.Name) {
			warnings = append(warnings, fmt.Sprintf("AI 返回的 chip 为 %s，与本次目标芯片 %s 不一致，已强制按目标芯片生成", rcChip.Name, chip.Name))
		}
	}
	main := proj.Main()
	created := make([]*Block, len(entries))
	rawIndexToBlock := make([]*Block, len(entries))
	for i, ent := range entries {
		prov := &Block{
			ID: proj.NextBlockID(), Type: ent.Plan.Type, Label: ent.Plan.Label,
			X: float32(90 + (i%4)*280), Y: float32(80 + (i/4)*170), Params: ent.Plan.Params,
		}
		NormalizeBlockParams(prov, chip, proj, main)
		main.Blocks = append(main.Blocks, prov)
		created[i] = prov
		rawIndexToBlock[i] = prov
	}

	// Parse edges.
	edgesRaw, _ := obj["edges"]
	if edgesRaw == nil {
		edgesRaw = obj["links"]
	}
	edgeCount := 0
	if edgeList, ok := edgesRaw.([]any); ok {
		for _, e := range edgeList {
			var fromIdx, toIdx int
			var fromPort, toPort string
			var fromOK, toOK bool
			switch ev := e.(type) {
			case []any:
				if len(ev) >= 2 {
					fromIdx, fromOK = jsonNumberInt(ev[0])
					toIdx, toOK = jsonNumberInt(ev[1])
				}
				if len(ev) >= 3 {
					if s, ok := ev[2].(string); ok {
						fromPort = s
					}
				}
				if len(ev) >= 4 {
					if s, ok := ev[3].(string); ok {
						toPort = s
					}
				}
				// Support [from, fromPort, to] form.
				if len(ev) == 3 {
					if _, ok := ev[1].(string); ok {
						if idx, ok2 := jsonNumberInt(ev[2]); ok2 {
							fromPort = jsonScalarToString(ev[1])
							toIdx = idx
							toOK = true
						}
					}
				}
			case map[string]any:
				fromIdx, fromOK = jsonNumberInt(ev["from"])
				if !fromOK {
					fromIdx, fromOK = jsonNumberInt(ev["source"])
				}
				toIdx, toOK = jsonNumberInt(ev["to"])
				if !toOK {
					toIdx, toOK = jsonNumberInt(ev["target"])
				}
				fromPort = firstAnyString(ev, "fromPort", "from_port", "sourcePort", "source_port", "outPort")
				toPort = firstAnyString(ev, "toPort", "to_port", "targetPort", "target_port", "inPort")
			default:
				continue
			}
			if !fromOK || !toOK || fromIdx == toIdx || fromIdx < 0 || toIdx < 0 || fromIdx >= len(rawIndexToBlock) || toIdx >= len(rawIndexToBlock) {
				if len(edgeList) <= 40 {
					warnings = append(warnings, fmt.Sprintf("已忽略无效连线 [%v, %v]", fromIdx, toIdx))
				}
				continue
			}
			fb, tb := rawIndexToBlock[fromIdx], rawIndexToBlock[toIdx]
			if fb == nil || tb == nil {
				continue
			}
			fdef, tdef := BlockDefByType(fb.Type), BlockDefByType(tb.Type)
			if fromPort == "" {
				fromPort = defaultFromPort(fdef)
			}
			if toPort == "" {
				toPort = defaultToPort(tdef)
			}
			if !hasPort(fdef, true, fromPort) {
				fromPort = defaultFromPort(fdef)
			}
			if !hasPort(tdef, false, toPort) {
				toPort = defaultToPort(tdef)
			}
			if edge := proj.AddEdge(main, fb.ID, fromPort, tb.ID, toPort); edge != nil {
				edgeCount++
			}
		}
	}

	if edgeCount > 0 && normalizeOLEDFontBlockOrder(proj, main) {
		edgeCount = len(main.Edges)
	}

	if edgeCount == 0 && len(main.Blocks) > 1 {
		// Stack vertically so an unlinked plan still executes top-to-bottom.
		for i, b := range main.Blocks {
			b.X = 90
			b.Y = float32(70 + i*130)
		}
		warnings = append(warnings, "AI 未提供有效连线，已按块顺序从上到下生成主流程")
	} else {
		proj.AutoLayout(main)
	}

	// Browser UI callbacks must not block on the lazy codegen worker; the
	// project itself is still validated and the code tab refreshes its preview
	// asynchronously right after the AI layout is applied.
	gen := generateProjectForAILayout(proj)
	if gen != nil {
		for _, w := range gen.Warnings {
			found := false
			for _, e := range warnings {
				if e == w {
					found = true
					break
				}
			}
			if !found {
				warnings = append(warnings, w)
			}
		}
	}
	summary := fmt.Sprintf("AI 已生成版图：%d 个代码块、%d 条连线（芯片 %s）", len(main.Blocks), edgeCount, chip.Name)
	if planName != "" {
		summary = "「" + planName + "」" + summary
	}
	return &AILayoutResult{
		Project: proj, PlanName: planName, Description: description, Summary: summary,
		Warnings: warnings, BlockCount: len(main.Blocks), EdgeCount: edgeCount,
	}, nil
}
