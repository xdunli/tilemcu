package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Some OpenAI-compatible models occasionally emit raw tool-call markup
// (<tool_call>function_call ... <param_key>name...</param_key> or Qwen-style
// <tool_call>{"name":"card","arguments":{...}}</tool_call>) instead of the
// strict JSON object requested by the system prompt. The chat UI must still
// turn those payloads into clickable cards rather than showing raw markup.

func aiLooksLikeToolCallText(raw string) bool {
	low := strings.ToLower(raw)
	return strings.Contains(low, "<tool_call") ||
		strings.Contains(low, "<tool call") ||
		strings.Contains(low, "</tool_call") ||
		strings.Contains(low, "</tool call") ||
		strings.Contains(low, "function_call") ||
		strings.Contains(low, "<param_key>") ||
		strings.Contains(low, "<param_value>")
}

func aiIsLooseQuoteByte(s string, i int) (int, bool) {
	if i >= len(s) {
		return 0, false
	}
	if s[i] == '"' || s[i] == '\'' {
		return 1, true
	}
	for _, q := range []string{"“", "”", "‘", "’"} {
		if strings.HasPrefix(s[i:], q) {
			return len(q), true
		}
	}
	return 0, false
}

// aiExtractBalancedSpan returns the substring starting at start (which must be
// open) through its matching close. Quotes are intentionally ignored here:
// this helper is only used to salvage malformed tool-call payloads whose
// quote styles are already inconsistent (mixing " ' “ ”), so relying on quote
// state would truncate the span at the first bad quote.
func aiExtractBalancedSpan(s string, start int, open, close byte) string {
	if start < 0 || start >= len(s) || s[start] != open {
		return ""
	}
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

func aiReadLooseScalar(rest string) string {
	rest = strings.TrimLeft(rest, " \t\r\n")
	if rest == "" {
		return ""
	}
	if qlen, ok := aiIsLooseQuoteByte(rest, 0); ok {
		body := rest[qlen:]
		for i := 0; i < len(body); {
			if i > 0 && body[i-1] == '\\' {
				_, sz := utf8.DecodeRuneInString(body[i:])
				i += sz
				continue
			}
			if _, isQ := aiIsLooseQuoteByte(body, i); isQ {
				return strings.TrimSpace(body[:i])
			}
			_, sz := utf8.DecodeRuneInString(body[i:])
			if sz <= 0 {
				break
			}
			i += sz
		}
		// Unterminated quote: stop at a structural delimiter or newline.
		for i := 0; i < len(body); i++ {
			switch body[i] {
			case '\n', '\r', '}', ']', ')':
				return strings.TrimSpace(body[:i])
			}
		}
		return strings.TrimSpace(body)
	}
	end := len(rest)
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case ',', ';', '}', ']', ')', '\n', '\r':
			end = i
			i = len(rest)
		case '"', '\'':
			if i > 0 {
				end = i
				i = len(rest)
			}
		}
	}
	return strings.TrimSpace(rest[:end])
}

type aiLooseFieldMatch struct {
	Pos   int
	End   int
	Value string
}

func aiLooseFieldMatches(text, key string) []aiLooseFieldMatch {
	// Quotes before the colon are allowed because some models emit keys like
	// "label': or “prompt”. Do not consume an opening quote after the colon:
	// aiReadLooseScalar needs to see it so commas/parentheses inside the value
	// stay part of that quoted string.
	pat := `(?i)(?:^|[^A-Za-z0-9_])` + regexp.QuoteMeta(key) + `[\s"'“”‘’]*[:：=]\s*`
	re := regexp.MustCompile(pat)
	locs := re.FindAllStringIndex(text, -1)
	out := make([]aiLooseFieldMatch, 0, len(locs))
	for _, loc := range locs {
		v := aiReadLooseScalar(text[loc[1]:])
		end := loc[1] + len(v)
		if end > len(text) {
			end = len(text)
		}
		out = append(out, aiLooseFieldMatch{Pos: loc[0], End: end, Value: v})
	}
	return out
}

func aiLooseField(text, key string) string {
	ms := aiLooseFieldMatches(text, key)
	if len(ms) == 0 {
		return ""
	}
	return ms[0].Value
}

func aiLooseBoolField(text, key string) bool {
	pat := `(?i)(?:^|[^A-Za-z0-9_])` + regexp.QuoteMeta(key) + `[\s"'“”‘’]*[:：=][\s"'“”‘’]*(true|false|1|0|yes|no|是|否)`
	m := regexp.MustCompile(pat).FindStringSubmatch(text)
	if len(m) < 2 {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(m[1])) {
	case "true", "1", "yes", "是":
		return true
	}
	return false
}

func aiNearestLooseValue(items []aiLooseFieldMatch, pos int, used map[int]bool) string {
	best := -1
	bestDist := 1 << 30
	for i, it := range items {
		if used[i] || strings.TrimSpace(it.Value) == "" {
			continue
		}
		d := it.Pos - pos
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			best = i
		}
	}
	if best >= 0 {
		used[best] = true
		return items[best].Value
	}
	return ""
}

func aiLooseOptionsFromText(text string) []AIChatOption {
	labels := aiLooseFieldMatches(text, "label")
	descs := aiLooseFieldMatches(text, "description")
	values := aiLooseFieldMatches(text, "value")
	out := []AIChatOption{}
	seen := map[string]bool{}
	for i, lm := range labels {
		label := strings.TrimSpace(lm.Value)
		if label == "" || seen[strings.ToLower(label)] {
			continue
		}
		seen[strings.ToLower(label)] = true
		// Models emit options either as {label, value, description} or (for
		// broken tool calls) description first then label; either way the
		// i-th occurrence of each field belongs to the i-th option.
		val := ""
		if len(values) == len(labels) {
			val = strings.TrimSpace(values[i].Value)
		} else if len(values) > i {
			val = strings.TrimSpace(values[i].Value)
		}
		if val == "" {
			val = label
		}
		desc := ""
		if len(descs) > i {
			desc = strings.TrimSpace(descs[i].Value)
		}
		out = append(out, AIChatOption{Label: label, Value: val, Description: desc})
	}
	return out
}

func aiParseLooseCardText(text string, question bool) *AIChatCard {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	// First try standard JSON whenever the payload happens to be decodable.
	if obj, err := decodeJSONObject(text); err == nil {
		if nested, ok := obj["arguments"].(map[string]any); ok {
			if c := aiParseCardMap(nested); c != nil {
				return c
			}
		}
		if qs, ok := obj["questions"].([]any); ok && len(qs) > 0 {
			if q0, ok := qs[0].(map[string]any); ok {
				if c := aiParseCardMap(q0); c != nil {
					if c.Title == "" {
						c.Title = strings.TrimSpace(firstAnyString(q0, "header"))
					}
					if c.Prompt == "" {
						c.Prompt = strings.TrimSpace(firstAnyString(q0, "question"))
					}
					return c
				}
			}
		}
		if c := aiParseCardMap(obj); c != nil {
			return c
		}
	}
	// Heuristic tolerant field extraction for malformed/quoted JSON.
	title := aiLooseField(text, "title")
	if title == "" {
		title = aiLooseField(text, "header")
	}
	prompt := aiLooseField(text, "prompt")
	if prompt == "" {
		prompt = aiLooseField(text, "question")
	}
	if prompt == "" {
		prompt = aiLooseField(text, "message")
	}
	placeholder := aiLooseField(text, "placeholder")
	allowInput := aiLooseBoolField(text, "allowInput") || aiLooseBoolField(text, "allow_input") ||
		aiLooseBoolField(text, "allowinput") || aiLooseBoolField(text, "allowlnput")
	opts := aiLooseOptionsFromText(text)
	if question && (allowInput == false) && strings.Contains(strings.ToLower(text), "allow") {
		allowInput = aiLooseBoolField(text, "allow_input")
	}
	if title == "" && prompt == "" && len(opts) == 0 {
		return nil
	}
	return &AIChatCard{
		Title:       strings.TrimSpace(title),
		Prompt:      strings.TrimSpace(prompt),
		Options:     opts,
		AllowInput:  allowInput,
		Placeholder: strings.TrimSpace(placeholder),
	}
}

func aiToolCallProse(raw string) string {
	idx := len(raw)
	low := strings.ToLower(raw)
	for _, marker := range []string{"<tool_call", "<tool call", "function_call", "<param_key>"} {
		if p := strings.Index(low, marker); p >= 0 && p < idx {
			idx = p
		}
	}
	prose := strings.TrimSpace(raw[:idx])
	prose = strings.TrimRight(prose, " \t\r\n:：-—")
	return strings.TrimSpace(prose)
}

// aiRecoverToolCallResponse converts common tool-call markup into the same
// parsed response shape as the standard JSON protocol.
func aiRecoverToolCallResponse(raw string) *aiChatParsedResponse {
	if !aiLooksLikeToolCallText(raw) {
		return nil
	}
	low := strings.ToLower(raw)
	tool := ""
	// Parameter-style wrapper: <param_value>card</param_value>.
	for _, name := range []string{"card", "question", "proposal", "actions"} {
		re := regexp.MustCompile(`(?i)<param_value>\s*` + name + `\s*</param_value>`)
		if re.MatchString(raw) {
			tool = name
			break
		}
	}
	// Standard/Qwen-style wrapper: <tool_call>{"name":"card","arguments":{...}}.
	if tool == "" {
		for _, name := range []string{"card", "question", "proposal", "actions"} {
			if regexp.MustCompile(`(?i)["']name["']\s*:\s*["']` + name + `["']`).MatchString(raw) {
				tool = name
				break
			}
		}
	}
	if tool == "" && strings.Contains(low, "questions") {
		tool = "question"
	}
	if tool == "" {
		tool = "card"
	}

	argsText := ""
	// 1) Standard tool call object containing an arguments object.
	if idx := strings.Index(raw, "{"); idx >= 0 {
		if span := aiExtractBalancedSpan(raw, idx, '{', '}'); span != "" {
			if obj, err := decodeJSONObject(span); err == nil {
				if inner, ok := obj["arguments"].(map[string]any); ok {
					if b, err := json.Marshal(inner); err == nil {
						argsText = string(b)
					}
				} else if inner, ok := obj["parameters"].(map[string]any); ok {
					if b, err := json.Marshal(inner); err == nil {
						argsText = string(b)
					}
				} else if _, hasQuestions := obj["questions"]; hasQuestions {
					if b, err := json.Marshal(obj); err == nil {
						argsText = string(b)
					}
				} else if _, hasTitle := obj["title"]; hasTitle {
					argsText = span
				} else if cardObj, ok := obj["card"].(map[string]any); ok {
					if b, err := json.Marshal(cardObj); err == nil {
						argsText = string(b)
					}
				}
			}
		}
	}
	// 2) Parameter-style wrapper: arguments followed by <param_value>{...}.
	if argsText == "" {
		if loc := regexp.MustCompile(`(?i)arguments`).FindStringIndex(raw); loc != nil {
			if idx := strings.Index(raw[loc[1]:], "{"); idx >= 0 {
				span := aiExtractBalancedSpan(raw, loc[1]+idx, '{', '}')
				if span != "" {
					argsText = span
				}
			}
		}
	}
	// 3) Last resort: parse loose fields from the whole payload (handles
	// question-style payloads that omit braces around options).
	if argsText == "" {
		argsText = raw
	}

	if tool == "card" || tool == "question" {
		card := aiParseLooseCardText(argsText, tool == "question")
		if card == nil {
			// The balanced slice may have stopped before later options; retry
			// against the entire payload.
			card = aiParseLooseCardText(raw, tool == "question")
		}
		if card != nil {
			if card.ID == "" {
				card.ID = "card-recovered"
			}
			reply := aiToolCallProse(raw)
			if reply == "" {
				reply = card.Prompt
			}
			if reply == "" {
				reply = card.Title
			}
			return &aiChatParsedResponse{Reply: reply, Card: card, Raw: raw}
		}
	}
	return nil
}

// aiChatNeedsJSONRetry reports whether the completion failed both strict JSON
// decoding and local tool-call recovery, so the caller should ask the model
// once more for a valid JSON object.
func aiChatNeedsJSONRetry(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if aiLooksLikeToolCallText(raw) {
		resp, _ := aiParseChatResponse(raw)
		return resp == nil || (resp.Card == nil && len(resp.Actions) == 0 && resp.Proposal == nil)
	}
	if _, err := decodeJSONObject(raw); err == nil {
		return false
	}
	low := strings.ToLower(raw)
	return strings.Contains(low, `"card"`) || strings.Contains(low, `"proposal"`) ||
		strings.Contains(low, `"actions"`) || strings.Contains(low, `"reply"`)
}

func aiChatCompletionWithRepair(ctx context.Context, cfg AIConfig, messages []map[string]string, raw string, complete aiChatCompletionFunc) string {
	if complete == nil || !aiChatNeedsJSONRetry(raw) {
		return raw
	}
	correction := append([]map[string]string{}, messages...)
	correction = append(correction,
		map[string]string{"role": "assistant", "content": truncateText(raw, 2000)},
		map[string]string{"role": "user", "content": "上一次回复不是合法 JSON，包含无效的 tool call/XML 或引号错误。不要调用任何工具，只返回一个合法 JSON 对象：必须使用英文双引号、字段之间用逗号，key 只能是 reply / card / actions / proposal。禁止输出 <tool_call>、function_call、<param_key> 等标记。"},
	)
	raw2, err := complete(ctx, cfg, correction)
	if err == nil && strings.TrimSpace(raw2) != "" {
		return raw2
	}
	return raw
}
