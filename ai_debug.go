package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

// AI 请求/返回诊断记录会随 .tilemcu 工程文件一起保存到 project.aiDebug。
// 目的：当 AI 对话失败时，用户只需保存并把工程文件发给开发者，就能看到
// 真实的页面地址、代理尝试、HTTP 状态、接口原始返回和错误信息，不再靠猜。
// 注意：绝不写入 API Key / Authorization 请求头。

const (
	aiDebugMaxTurns    = 20
	aiDebugMaxResponse = 120000
	aiDebugMaxBody     = 4000
	aiDebugMaxTail     = 2000
)

type AIDebugAttempt struct {
	Transport  string `json:"transport,omitempty"` // browser-proxy / browser-php-proxy / desktop-http / browser-direct
	Path       string `json:"path,omitempty"`
	URL        string `json:"url,omitempty"`
	Mode       int    `json:"mode,omitempty"`
	Status     int    `json:"status,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	Body       string `json:"body,omitempty"`
	Error      string `json:"error,omitempty"`
	Note       string `json:"note,omitempty"`
}

type AIDebugCall struct {
	Index         int              `json:"index"`
	At            string           `json:"at,omitempty"`
	DurationMs    int64            `json:"durationMs,omitempty"`
	Model         string           `json:"model,omitempty"`
	Endpoint      string           `json:"endpoint,omitempty"`
	ConfigSource  string           `json:"configSource,omitempty"`
	MessagesCount int              `json:"messagesCount,omitempty"`
	RequestTail   string           `json:"requestTail,omitempty"`
	RawResponse   string           `json:"rawResponse,omitempty"`
	Error         string           `json:"error,omitempty"`
	Attempts      []AIDebugAttempt `json:"attempts,omitempty"`
}

type AIDebugTurn struct {
	At           string        `json:"at,omitempty"`
	Kind         string        `json:"kind,omitempty"`    // send / choose
	Runtime      string        `json:"runtime,omitempty"` // browser / desktop
	Page         string        `json:"page,omitempty"`
	UserInput    string        `json:"userInput,omitempty"`
	ConfigSource string        `json:"configSource,omitempty"` // builtin / user / env / custom
	Model        string        `json:"model,omitempty"`
	Endpoint     string        `json:"endpoint,omitempty"`
	Calls        []AIDebugCall `json:"calls,omitempty"`
	Reply        string        `json:"reply,omitempty"`
	Error        string        `json:"error,omitempty"`
	DurationMs   int64         `json:"durationMs,omitempty"`
}

type aiDebugAttemptsKey struct{}

type aiDebugAttemptCollector struct {
	mu   sync.Mutex
	list []AIDebugAttempt
}

func (c *aiDebugAttemptCollector) add(a AIDebugAttempt) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = append(c.list, a)
}

func (c *aiDebugAttemptCollector) snapshot() []AIDebugAttempt {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.list) == 0 {
		return nil
	}
	out := make([]AIDebugAttempt, len(c.list))
	copy(out, c.list)
	return out
}

// aiDebugRecordAttempt 把一次底层 HTTP/fetch 尝试记录到当前 AI 调用上下文中。
// 没有 recorder 上下文（例如其它非对话 AI 调用）时安全地忽略。
func aiDebugRecordAttempt(ctx context.Context, a AIDebugAttempt) {
	if ctx == nil {
		return
	}
	c, _ := ctx.Value(aiDebugAttemptsKey{}).(*aiDebugAttemptCollector)
	if c == nil {
		return
	}
	a.URL = aiDebugSanitizeURL(a.URL)
	a.Error = aiDebugTruncate(strings.TrimSpace(a.Error), 4000)
	a.Body = aiDebugTruncate(strings.TrimSpace(a.Body), aiDebugMaxBody)
	c.add(a)
}

func aiDebugLastUserInput(p *Project) (kind, input string) {
	kind = "send"
	if p == nil {
		return kind, ""
	}
	for i := len(p.AIChat) - 1; i >= 0; i-- {
		m := p.AIChat[i]
		if m.Role != "user" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(m.Kind), "choice") {
			kind = "choose"
		}
		return kind, strings.TrimSpace(m.Content)
	}
	return kind, ""
}

func aiDebugNow() string {
	return time.Now().Format("2006-01-02T15:04:05.000Z07:00")
}

func aiDebugRuntime() string {
	if isBrowserRuntime() {
		return "browser"
	}
	return "desktop"
}

func aiDebugConfigSource(cfg AIConfig) string {
	if aiBuiltinProxy(NormalizeAIConfig(cfg)) {
		return "builtin"
	}
	return "custom"
}

func aiDebugSanitizeEndpoint(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		if i := strings.IndexAny(raw, "?#"); i >= 0 {
			raw = raw[:i]
		}
		return aiDebugTruncate(raw, 500)
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return aiDebugTruncate(u.String(), 500)
}

func aiDebugSanitizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	return aiDebugSanitizeEndpoint(raw)
}

func aiDebugTruncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "\n...[已截断]"
}

func aiDebugBodySnippet(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	return aiDebugTruncate(strings.TrimSpace(string(body)), aiDebugMaxBody)
}

func aiDebugErrString(err error) string {
	if err == nil {
		return ""
	}
	return aiDebugTruncate(strings.TrimSpace(err.Error()), 4000)
}

func aiDebugRequestTail(messages []map[string]string) string {
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if strings.TrimSpace(m["content"]) == "" {
			continue
		}
		role := strings.TrimSpace(m["role"])
		if role != "" {
			return aiDebugTruncate("["+role+"] "+m["content"], aiDebugMaxTail)
		}
		return aiDebugTruncate(m["content"], aiDebugMaxTail)
	}
	return ""
}

func aiDebugScrubText(s, key string) string {
	key = strings.TrimSpace(key)
	if len(key) >= 6 && s != "" && strings.Contains(s, key) {
		s = strings.ReplaceAll(s, key, "***")
	}
	return s
}

type aiDebugRecorder struct {
	mu      sync.Mutex
	turn    AIDebugTurn
	started time.Time
	apiKey  string
}

func newAIDebugRecorder(kind, input string, cfg AIConfig) *aiDebugRecorder {
	return newAIDebugRecorderWithSource(kind, input, cfg, aiDebugConfigSource(cfg))
}

func newAIDebugRecorderWithSource(kind, input string, cfg AIConfig, source string) *aiDebugRecorder {
	cfg = NormalizeAIConfig(cfg)
	if strings.TrimSpace(source) == "" {
		source = aiDebugConfigSource(cfg)
	}
	return &aiDebugRecorder{
		started: time.Now(),
		apiKey:  cfg.APIKey,
		turn: AIDebugTurn{
			At:           aiDebugNow(),
			Kind:         kind,
			Runtime:      aiDebugRuntime(),
			Page:         aiDebugSanitizeURL(browserPageURL()),
			UserInput:    aiDebugTruncate(strings.TrimSpace(input), aiDebugMaxTail),
			ConfigSource: source,
			Model:        cfg.Model,
			Endpoint:     aiDebugSanitizeEndpoint(cfg.Endpoint),
		},
	}
}

// wrap 包装一次 completion 调用链：无论调用几次（首次 + JSON 修复重试 + 未知块重试），
// 每次模型原始返回、错误、耗时、底层 HTTP 尝试都会分别保存在 Calls 中。
func (r *aiDebugRecorder) wrap(complete aiChatCompletionFunc) aiChatCompletionFunc {
	if r == nil {
		return complete
	}
	if complete == nil {
		complete = aiChatDefaultCompletion
	}
	return func(ctx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
		cfg = NormalizeAIConfig(cfg)
		collector := &aiDebugAttemptCollector{}
		callCtx := context.WithValue(ctx, aiDebugAttemptsKey{}, collector)
		started := time.Now()
		raw, err := complete(callCtx, cfg, messages)

		r.mu.Lock()
		call := AIDebugCall{
			Index:         len(r.turn.Calls) + 1,
			At:            aiDebugNow(),
			DurationMs:    time.Since(started).Milliseconds(),
			Model:         cfg.Model,
			Endpoint:      aiDebugSanitizeEndpoint(cfg.Endpoint),
			ConfigSource:  r.turn.ConfigSource,
			MessagesCount: len(messages),
			RequestTail:   aiDebugRequestTail(messages),
			RawResponse:   aiDebugTruncate(raw, aiDebugMaxResponse),
			Error:         aiDebugErrString(err),
			Attempts:      collector.snapshot(),
		}
		r.turn.Calls = append(r.turn.Calls, call)
		r.mu.Unlock()
		return raw, err
	}
}

func (r *aiDebugRecorder) scrubLocked() {
	key := r.apiKey
	t := &r.turn
	t.UserInput = aiDebugScrubText(t.UserInput, key)
	t.Reply = aiDebugScrubText(t.Reply, key)
	t.Error = aiDebugScrubText(t.Error, key)
	for i := range t.Calls {
		c := &t.Calls[i]
		c.RequestTail = aiDebugScrubText(c.RequestTail, key)
		c.RawResponse = aiDebugScrubText(c.RawResponse, key)
		c.Error = aiDebugScrubText(c.Error, key)
		for j := range c.Attempts {
			a := &c.Attempts[j]
			a.URL = aiDebugScrubText(a.URL, key)
			a.Body = aiDebugScrubText(a.Body, key)
			a.Error = aiDebugScrubText(a.Error, key)
			a.Note = aiDebugScrubText(a.Note, key)
		}
	}
}

// finish 将本轮完整诊断写入工程的 aiDebug 字段（保留最近 aiDebugMaxTurns 轮）。
func (r *aiDebugRecorder) finish(p *Project, res AIChatResult, err error) {
	if r == nil || p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.turn.DurationMs = time.Since(r.started).Milliseconds()
	r.turn.Reply = aiDebugTruncate(res.Reply, 8000)
	if err != nil {
		r.turn.Error = aiDebugErrString(err)
	} else if strings.TrimSpace(r.turn.Error) == "" && len(r.turn.Calls) > 0 {
		last := r.turn.Calls[len(r.turn.Calls)-1]
		if last.Error != "" && len(r.turn.Calls) == 1 {
			r.turn.Error = last.Error
		}
	}
	r.scrubLocked()
	appendAIDebugTurn(p, r.turn)
}

func (r *aiDebugRecorder) finishFailure(p *Project, errText string) {
	if r == nil || p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.turn.DurationMs = time.Since(r.started).Milliseconds()
	r.turn.Error = aiDebugTruncate(strings.TrimSpace(errText), 8000)
	r.turn.Reply = r.turn.Error
	r.scrubLocked()
	appendAIDebugTurn(p, r.turn)
}

func appendAIDebugTurn(p *Project, turn AIDebugTurn) {
	if p == nil {
		return
	}
	p.AIDebug = append(p.AIDebug, turn)
	if len(p.AIDebug) > aiDebugMaxTurns {
		trimmed := make([]AIDebugTurn, aiDebugMaxTurns)
		copy(trimmed, p.AIDebug[len(p.AIDebug)-aiDebugMaxTurns:])
		p.AIDebug = trimmed
	}
}

func aiBrowserProxyMissingError(pageURL string, attempts []AIDebugAttempt) error {
	pageURL = aiDebugSanitizeURL(pageURL)
	lowerPage := strings.ToLower(pageURL)
	var b strings.Builder
	b.WriteString(errAIBrowserProxyMissing.Error())
	b.WriteString("（")
	if strings.HasPrefix(lowerPage, "file://") {
		b.WriteString("当前页面是 file:// 直接打开，浏览器无法访问本地 AI 代理；请运行 tilemcu.exe --headless 并打开它输出的 http://localhost:8080 地址（端口被占用会自动顺延），或改用桌面版")
	} else if pageURL != "" {
		b.WriteString("当前页面 " + pageURL + " 的同源 AI 代理不可用；如果是 python -m http.server 等纯静态服务器，请改用 tilemcu.exe --headless 启动的本地服务（提供 /api/ai/chat）或部署支持 PHP 的 ai-proxy.php，或改用桌面版")
	} else {
		b.WriteString("未检测到可用的同源 AI 代理；请使用 tilemcu.exe --headless 启动的本地服务或部署 ai-proxy.php，或改用桌面版")
	}
	if detail := aiDebugAttemptsSummary(attempts); detail != "" {
		b.WriteString("；尝试结果：" + detail)
	}
	b.WriteString("；详细请求/返回诊断已写入工程 aiDebug 字段）")
	return errors.New(b.String())
}

func aiDebugAttemptsSummary(attempts []AIDebugAttempt) string {
	var parts []string
	seen := map[string]bool{}
	for _, a := range attempts {
		label := strings.TrimSpace(a.Path)
		if label == "" {
			label = strings.TrimSpace(a.URL)
		}
		if label == "" {
			continue
		}
		var result string
		if a.Status > 0 {
			result = fmt.Sprintf("HTTP %d", a.Status)
		} else if e := strings.TrimSpace(a.Error); e != "" {
			result = e
			if len([]rune(result)) > 80 {
				result = string([]rune(result)[:80]) + "…"
			}
		} else {
			continue
		}
		item := label + "→" + result
		if !seen[item] {
			seen[item] = true
			parts = append(parts, item)
		}
	}
	return strings.Join(parts, "，")
}
