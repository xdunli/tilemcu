package main

import "strings"

import (
	"fmt"
	"time"
)

// ---- Shared AI data structures (main WASM + AI worker) ----

type AIChatOption struct {
	Label       string `json:"label"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

type AIChatCard struct {
	ID          string         `json:"id,omitempty"`
	Title       string         `json:"title,omitempty"`
	Prompt      string         `json:"prompt,omitempty"`
	Options     []AIChatOption `json:"options,omitempty"`
	AllowInput  bool           `json:"allowInput,omitempty"`
	Placeholder string         `json:"placeholder,omitempty"`
}

type AIChatMessage struct {
	ID      string      `json:"id,omitempty"`
	Role    string      `json:"role"` // user / assistant
	Content string      `json:"content"`
	At      string      `json:"at,omitempty"`
	Kind    string      `json:"kind,omitempty"` // text / card / confirm
	Card    *AIChatCard `json:"card,omitempty"`
}

type AIChatPendingOp struct {
	ID           string           `json:"id,omitempty"`
	Kind         string           `json:"kind"`
	Title        string           `json:"title"`
	Summary      string           `json:"summary"`
	ConfirmLabel string           `json:"confirmLabel,omitempty"`
	RoutineID    string           `json:"routineId,omitempty"`
	BlockIDs     []string         `json:"blockIds,omitempty"`
	ChipName     string           `json:"chipName,omitempty"`
	Actions      []map[string]any `json:"actions,omitempty"`
}

type AIChatFlow struct {
	Stage        string           `json:"stage,omitempty"` // chip_family, chip_part, peripheral, interface, content, font, line, confirm
	RawPrompt    string           `json:"rawPrompt,omitempty"`
	Intent       string           `json:"intent,omitempty"`
	Family       string           `json:"family,omitempty"`
	ChipQuery    string           `json:"chipQuery,omitempty"`
	Chip         string           `json:"chip,omitempty"`
	Peripheral   string           `json:"peripheral,omitempty"`
	Interface    string           `json:"interface,omitempty"`
	Content      string           `json:"content,omitempty"`
	ContentAsked bool             `json:"contentAsked,omitempty"`
	Font         string           `json:"font,omitempty"`
	Line         string           `json:"line,omitempty"`
	DelayMS      int              `json:"delayMs,omitempty"`
	Pending      *AIChatPendingOp `json:"pending,omitempty"`
}

type AIChatMeta struct {
	ProjectDirty bool   `json:"projectDirty,omitempty"`
	ProjectPath  string `json:"projectPath,omitempty"`
}

type AIChatResult struct {
	Reply           string      `json:"reply,omitempty"`
	ProjectChanged  bool        `json:"projectChanged,omitempty"`
	Replaced        bool        `json:"replaced,omitempty"`
	RoutineID       string      `json:"routineId,omitempty"`
	HistoryNodeID   string      `json:"historyNodeId,omitempty"`
	NeedsSave       bool        `json:"needsSave,omitempty"`
	RequestSave     bool        `json:"requestSave,omitempty"`
	NeedsAISettings bool        `json:"needsAiSettings,omitempty"`
	Card            *AIChatCard `json:"card,omitempty"`
	Summary         string      `json:"summary,omitempty"`
}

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

func aiNow() string { return time.Now().Format("15:04:05") }

func aiAppendMessage(p *Project, role, content, kind string, card *AIChatCard) *AIChatMessage {
	if p == nil {
		return nil
	}
	msg := AIChatMessage{
		ID:      fmt.Sprintf("msg-%d", len(p.AIChat)+1),
		Role:    role,
		Content: content,
		At:      aiNow(),
		Kind:    kind,
		Card:    card,
	}
	if kind == "" {
		kind = "text"
		msg.Kind = kind
	}
	p.AIChat = append(p.AIChat, msg)
	return &p.AIChat[len(p.AIChat)-1]
}

// EnsureAIChatGreeting keeps a stable greeting available without polluting the
// persisted transcript or dirty state.
func AIChatGreeting() string {
	return "你好，直接说需求即可，例如「用 STM32 做 OLED 显示 123」。我会先确认型号与细节，再生成可编辑工程。"
}

// aiChatChoiceLabelLite resolves the clicked card option label using the card
// carried on the latest assistant message. The browser main WASM keeps only
// this lightweight helper; the full plain-reply recovery lives in the AI worker.
func aiChatChoiceLabelLite(p *Project, value string) string {
	if p != nil {
		for i := len(p.AIChat) - 1; i >= 0; i-- {
			m := p.AIChat[i]
			if m.Role != "assistant" {
				continue
			}
			if m.Card != nil {
				for _, opt := range m.Card.Options {
					if opt.Value == value {
						return opt.Label
					}
				}
			}
			break
		}
	}
	return value
}
func aiAssistantIsFailedReply(m *AIChatMessage) bool {
	if m == nil || m.Role != "assistant" || m.Card != nil {
		return false
	}
	for _, kw := range []string{"AI 请求失败：", "AI 请求失败:", "本次 AI 请求的原始返回", "AI 返回了空内容", "请求 AI 接口失败"} {
		if strings.Contains(m.Content, kw) {
			return true
		}
	}
	return false
}
