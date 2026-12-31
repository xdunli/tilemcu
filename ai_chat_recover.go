package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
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

var aiLooseOptionsStartRe = regexp.MustCompile(`(?is)(?:^|[^A-Za-z0-9_])(?:options|choices)[\s"'“”‘’]*[:：=]?\s*\[`)

// aiTextLooksLikeActionPayload reports whether a payload carries project
// actions/blocks instead of card options. Block objects also contain "label"
// fields, so loose card recovery must never scan those labels as buttons.
func aiTextLooksLikeActionPayload(low string) bool {
	for _, kw := range []string{
		`"blocks"`, `'blocks'`, `blocks:`, `blocks=`, `"blocks"`, `"actions"`, `'actions'`,
		`actions:`, `actions=`, `"proposal"`, `'proposal'`, `proposal:`, `proposal=`,
		`replace_project`, `add_blocks`, `update_block`, `delete_blocks`,
		`<param_key>actions`, `<param_key>proposal`, `<param_key>blocks`,
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func aiLooseOptionsRegion(text string) string {
	low := strings.ToLower(text)
	search := 0
	best := ""
	for {
		rel := aiLooseOptionsStartRe.FindStringIndex(low[search:])
		if rel == nil {
			break
		}
		start := search + rel[1] - 1 // points at '['
		if start >= 0 && start < len(text) && text[start] == '[' {
			if span := aiExtractBalancedSpan(text, start, '[', ']'); span != "" {
				best = span
			}
		}
		next := search + rel[1]
		if next <= search {
			break
		}
		search = next
	}
	return best
}

func aiLooseOptionsFromText(text string) []AIChatOption {
	scope := text
	if span := aiLooseOptionsRegion(text); span != "" {
		scope = span
	} else if aiTextLooksLikeActionPayload(strings.ToLower(text)) {
		return nil
	}
	labels := aiLooseFieldMatches(scope, "label")
	descs := aiLooseFieldMatches(scope, "description")
	values := aiLooseFieldMatches(scope, "value")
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
			if c := aiParseCardMap(nested); c != nil && !aiMapLooksLikeActionPayload(nested) {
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
		if c := aiParseCardMap(obj); c != nil && !aiMapLooksLikeActionPayload(obj) {
			return c
		}
	}
	if aiTextLooksLikeActionPayload(strings.ToLower(text)) && aiLooseOptionsRegion(text) == "" {
		return nil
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

var (
	aiEchoedCardOptionsRe = regexp.MustCompile(`(?s)[\[【]\s*上一条卡片选项\s*[:：]\s*([^\]】]+)[\]】]`)
	aiPlainOptionLineRe   = regexp.MustCompile(`(?s)^\s*(?:[-*•·]|(?:\d{1,2}|[A-Za-z])[.、)）]|[（(]\s*(?:\d{1,2}|[A-Za-z])\s*[)）])\s*(.+?)\s*$`)
	aiToolCallBlockRe     = regexp.MustCompile(`(?is)<\s*(?:tool_call|tool[\s_]+call|function_call)\b[^>]*>.*?<\s*/\s*(?:tool_call|tool[\s_]+call|function_call)\s*>`)
	aiToolCallSelfCloseRe = regexp.MustCompile(`(?is)<\s*(?:tool_call|tool[\s_]+call|function_call)\b[^>]*/\s*>`)
	aiToolCallUnclosedRe  = regexp.MustCompile(`(?is)<\s*(?:tool_call|tool[\s_]+call|function_call)\b.*$`)
	aiParamKeyBlockRe     = regexp.MustCompile(`(?is)<\s*param_key\b[^>]*>.*?<\s*/\s*param_key\s*>`)
	aiParamValueBlockRe   = regexp.MustCompile(`(?is)<\s*param_value\b[^>]*>.*?<\s*/\s*param_value\s*>`)
	aiParamStrayTagRe     = regexp.MustCompile(`(?is)<\s*/?\s*(?:param_key|param_value|parameter|tool_call|tool[\s_]+call|function_call)\b[^>]*>`)
)

// aiStripToolCallMarkup removes leaked XML-style tool-call markup from text
// shown to the user. Some OpenAI-compatible models emit
// <tool_call>bash<param_key>command</param_key><param_value>...</param_value>
// </tool_call> inside a normal prose answer; those internal calls are never
// valid TileMCU actions and must not be displayed.
func aiStripToolCallMarkup(s string) string {
	if s == "" {
		return s
	}
	low := strings.ToLower(s)
	if !strings.Contains(low, "tool_call") && !strings.Contains(low, "tool call") &&
		!strings.Contains(low, "function_call") && !strings.Contains(low, "param_key") &&
		!strings.Contains(low, "param_value") {
		return s
	}
	s = aiToolCallBlockRe.ReplaceAllString(s, "")
	s = aiToolCallSelfCloseRe.ReplaceAllString(s, "")
	s = aiToolCallUnclosedRe.ReplaceAllString(s, "")
	s = aiParamKeyBlockRe.ReplaceAllString(s, "")
	s = aiParamValueBlockRe.ReplaceAllString(s, "")
	s = aiParamStrayTagRe.ReplaceAllString(s, "")
	// Removing an inline call often leaves doubled punctuation such as "：，".
	s = regexp.MustCompile(`[ \t]+([，。！？；：、,.!?;:])`).ReplaceAllString(s, "$1")
	s = regexp.MustCompile(`([：:])[，,；;]+`).ReplaceAllString(s, "$1")
	s = regexp.MustCompile(`([，,；;])[，,；;]+`).ReplaceAllString(s, "$1")
	s = regexp.MustCompile(`([，,；;])[。！？]`).ReplaceAllString(s, "$1")
	s = regexp.MustCompile(`([。！？])[，,；;]+`).ReplaceAllString(s, "$1")
	s = regexp.MustCompile(`\n[ \t]+\n`).ReplaceAllString(s, "\n\n")
	s = regexp.MustCompile(`\n{3,}`).ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// aiStripChatContextArtifacts removes internal prompt annotations and leaked
// tool-call markup that models echo back into their visible reply (for
// example the old "[上一条卡片选项: ...]" history hint). Users must never see
// these artifacts.
func aiStripChatContextArtifacts(s string) string {
	s = aiStripToolCallMarkup(s)
	if strings.Contains(s, "上一条卡片选项") {
		s = aiEchoedCardOptionsRe.ReplaceAllString(s, "")
		lines := strings.Split(s, "\n")
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "上一条卡片选项") {
				continue
			}
			kept = append(kept, line)
		}
		s = strings.Join(kept, "\n")
	}
	s = regexp.MustCompile(`\n{3,}`).ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func aiOptionsFromListText(text string) []AIChatOption {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	parts := regexp.MustCompile(`\s*[/／|｜]\s*`).Split(text, -1)
	if len(parts) < 2 {
		parts = regexp.MustCompile(`\s*[、，,]\s*`).Split(text, -1)
	}
	out := []AIChatOption{}
	seen := map[string]bool{}
	pairRe := regexp.MustCompile(`^(.+?)[（(]([^()（）]+)[)）]$`)
	for _, p := range parts {
		label := strings.TrimSpace(strings.Trim(p, " \t\r\n[]【】。；;"))
		label = strings.Trim(label, "`*\"“”")
		value := label
		if m := pairRe.FindStringSubmatch(label); len(m) == 3 {
			inner := strings.TrimSpace(m[2])
			if strings.HasPrefix(inner, "__") && strings.HasSuffix(inner, "__") ||
				inner == "confirm" || inner == "cancel" || inner == "save" {
				label = strings.TrimSpace(m[1])
				value = inner
			}
		}
		if label == "" || utf8.RuneCountInString(label) > 40 {
			continue
		}
		key := strings.ToLower(label)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, AIChatOption{Label: label, Value: value})
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func aiCardTitleFromReply(reply string) string {
	reply = strings.TrimSpace(reply)
	if reply == "" {
		return "请选择"
	}
	lines := strings.Split(reply, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	for _, sep := range []string{"。", "！", "？", "\n"} {
		if idx := strings.LastIndex(last, sep); idx >= 0 && idx+len(sep) < len(last) {
			last = strings.TrimSpace(last[idx+len(sep):])
		}
	}
	last = strings.Trim(last, " \t\r\n:：,，-—")
	if n := utf8.RuneCountInString(last); n >= 2 && n <= 30 {
		return last
	}
	return "请选择"
}

func aiPlainReplyAsksQuestion(low string) bool {
	if strings.Contains(low, "?") || strings.Contains(low, "？") {
		return true
	}
	for _, kw := range []string{"请选择", "选择", "请确认", "确认", "请提供", "请回复", "哪一个", "哪种", "什么", "输入"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

var aiSummaryBulletLineRe = regexp.MustCompile(`^\s*(?:[-*•·]|(?:\d{1,2}[.、)）]))\s*\*\*[^*]{1,24}\*\*\s*[:：]`)

func aiPlainOptionLabel(line string) (string, bool) {
	trim := strings.TrimSpace(line)
	if trim == "" || aiSummaryBulletLineRe.MatchString(trim) {
		return "", false
	}
	m := aiPlainOptionLineRe.FindStringSubmatch(line)
	if len(m) <= 1 {
		return "", false
	}
	label := strings.TrimSpace(strings.Trim(m[1], "`*\"“” "))
	if label == "" || utf8.RuneCountInString(label) > 40 {
		return "", false
	}
	// Bold field summaries such as "**芯片**：GD32..." or a whole bold
	// paragraph are explanations, never clickable answers.
	if strings.Contains(label, "**") || strings.Contains(strings.ToLower(trim), "上一条卡片选项") {
		return "", false
	}
	return label, true
}

func aiTrailingListOptions(reply string) []AIChatOption {
	lines := strings.Split(reply, "\n")
	end := len(lines) - 1
	for end >= 0 && strings.TrimSpace(lines[end]) == "" {
		end--
	}
	if end < 0 {
		return nil
	}
	// Support an option list followed by a trailing prompt line, but only if
	// that prompt is immediately preceded by an actual option line.
	if _, ok := aiPlainOptionLabel(lines[end]); !ok {
		prompt := strings.TrimSpace(lines[end])
		if prompt == "" || strings.Contains(prompt, "**") || utf8.RuneCountInString(prompt) > 40 ||
			!aiPlainReplyAsksQuestion(strings.ToLower(prompt)) {
			return nil
		}
		end--
		for end >= 0 && strings.TrimSpace(lines[end]) == "" {
			end--
		}
		if end < 0 {
			return nil
		}
		if _, ok := aiPlainOptionLabel(lines[end]); !ok {
			return nil
		}
	}
	collected := []string{}
	for i := end; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			break
		}
		label, ok := aiPlainOptionLabel(lines[i])
		if !ok {
			break
		}
		collected = append(collected, label)
	}
	// Restore original top-to-bottom order.
	for i, j := 0, len(collected)-1; i < j; i, j = i+1, j-1 {
		collected[i], collected[j] = collected[j], collected[i]
	}
	if len(collected) < 2 {
		return nil
	}
	out := make([]AIChatOption, 0, len(collected))
	seen := map[string]bool{}
	for _, label := range collected {
		key := strings.ToLower(label)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, AIChatOption{Label: label, Value: label})
	}
	return out
}

func aiInlineOptions(reply string) []AIChatOption {
	// Only whitespace on the same line may follow the colon: a newline starts
	// an explanation paragraph (often bold), not an inline option list.
	re := regexp.MustCompile(`(?:请选择|可选|选项|选择|确认|请回复|输入)[^。\n：:]{0,24}[：:][ \t]*([^\n。]+)`)
	matches := re.FindAllStringSubmatch(reply, -1)
	for i := len(matches) - 1; i >= 0; i-- {
		if len(matches[i]) < 2 {
			continue
		}
		candidate := strings.TrimSpace(matches[i][1])
		if candidate == "" || strings.Contains(candidate, "**") {
			continue
		}
		if opts := aiOptionsFromListText(candidate); len(opts) >= 2 {
			return opts
		}
	}
	return nil
}

func aiStripTrailingOptionLines(reply string) string {
	lines := strings.Split(reply, "\n")
	cut := len(lines)
	for i := len(lines) - 1; i >= 0; i-- {
		trim := strings.TrimSpace(lines[i])
		if trim == "" {
			continue
		}
		if aiPlainOptionLineRe.MatchString(lines[i]) {
			cut = i
			continue
		}
		break
	}
	out := strings.TrimSpace(strings.Join(lines[:cut], "\n"))
	if out == "" {
		return "请选择："
	}
	return out
}

// aiNormalizePlainReply strips leaked prompt annotations and reconstructs a
// clickable card when a model answers with a plain-text question/options list
// instead of the requested JSON card.
func aiReplyLastQuestionText(reply string) string {
	s := strings.TrimSpace(reply)
	if idx := strings.LastIndex(s, "\n\n"); idx >= 0 {
		s = strings.TrimSpace(s[idx+2:])
	}
	parts := regexp.MustCompile(`[。！？\n]+`).Split(s, -1)
	for i := len(parts) - 1; i >= 0; i-- {
		t := strings.TrimSpace(strings.Trim(parts[i], " \t\r\n-*•·"))
		if t != "" {
			return t
		}
	}
	return s
}

// aiFallbackQuestionOptions provides clickable answers for the most common
// OLED setup questions when a model forgets the card JSON entirely. It only
// inspects the final question sentence to avoid re-asking details that were
// already confirmed earlier in the reply.
func aiFallbackQuestionOptions(reply string) []AIChatOption {
	tail := strings.ToLower(aiReplyLastQuestionText(reply))
	hasAsk := strings.Contains(tail, "请选择") || strings.Contains(tail, "选择") ||
		strings.Contains(tail, "哪") || strings.HasSuffix(tail, "：") || strings.HasSuffix(tail, ":") ||
		strings.Contains(tail, "?") || strings.Contains(tail, "？")
	if !hasAsk {
		return nil
	}
	switch {
	case strings.Contains(tail, "字库"):
		return []AIChatOption{
			{Label: "16x16 字库（清晰，中英文）", Value: "16x16"},
			{Label: "8x8 字库（紧凑小字，中文可能看不清）", Value: "8x8"},
			{Label: "8x16 字库（平衡）", Value: "8x16"},
		}
	case strings.Contains(tail, "行号"):
		return []AIChatOption{
			{Label: "第 1 行", Value: "1"},
			{Label: "第 2 行", Value: "2"},
			{Label: "第 3 行", Value: "3"},
			{Label: "第 4 行", Value: "4"},
		}
	case strings.Contains(tail, "外设") || strings.Contains(tail, "接口") || strings.Contains(tail, "显示屏"):
		return []AIChatOption{
			{Label: "OLED（I2C）", Value: "OLED:I2C"},
			{Label: "OLED（SPI）", Value: "OLED:SPI"},
			{Label: "LCD", Value: "LCD"},
			{Label: "串口屏", Value: "UART"},
		}
	case strings.Contains(tail, "显示内容") || strings.Contains(tail, "显示什么"):
		return []AIChatOption{
			{Label: "123", Value: "123"},
			{Label: "Hello", Value: "Hello"},
			{Label: "时间", Value: "时间"},
			{Label: "温湿度", Value: "温湿度"},
		}
	}
	return nil
}

func aiReplyClaimsPendingConfirmation(reply string) bool {
	if strings.TrimSpace(reply) == "" {
		return false
	}
	for _, kw := range []string{
		"待确认操作：", "待确认操作:", "待确认：", "待确认:",
		"请点击下方确认", "点击下方确认卡片", "点击卡片上的确认",
	} {
		if strings.Contains(reply, kw) {
			return true
		}
	}
	return false
}

// aiStripPendingConfirmationClaim removes a text-only “待确认操作：…” line that
// some models imitate from assistant history. The app appends that line only
// after it has stored a real pending proposal; in plain prose it is misleading.
func aiStripPendingConfirmationClaim(reply string) string {
	lines := strings.Split(reply, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "待确认操作：") || strings.HasPrefix(t, "待确认操作:") {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// aiStripPendingOpHistorySuffix removes app-generated trailing confirmation and
// unsaved-warning lines before replaying assistant history to the model, so the
// model does not learn to imitate them as plain prose.
func aiStripPendingOpHistorySuffix(content string) string {
	lines := strings.Split(strings.TrimRight(content, "\r\n"), "\n")
	for len(lines) > 0 {
		t := strings.TrimSpace(lines[len(lines)-1])
		if t == "" {
			lines = lines[:len(lines)-1]
			continue
		}
		if strings.HasPrefix(t, "待确认操作：") || strings.HasPrefix(t, "待确认操作:") ||
			(strings.HasPrefix(t, "⚠") && strings.Contains(t, "当前工程有未保存修改")) {
			lines = lines[:len(lines)-1]
			continue
		}
		break
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func aiNormalizePlainReply(reply string) (string, *AIChatCard) {
	raw := strings.TrimSpace(reply)
	if raw == "" {
		return "", nil
	}
	if m := aiEchoedCardOptionsRe.FindStringSubmatch(raw); len(m) > 1 {
		if opts := aiOptionsFromListText(m[1]); len(opts) >= 2 {
			cleaned := aiStripChatContextArtifacts(raw)
			if cleaned == "" {
				cleaned = "请选择："
			}
			card := &AIChatCard{
				Title:       aiCardTitleFromReply(cleaned),
				Options:     opts,
				AllowInput:  true,
				Placeholder: "或直接输入其他内容",
			}
			return cleaned, card
		}
	}
	cleaned := aiStripChatContextArtifacts(raw)
	if cleaned == "" {
		return "", nil
	}
	if !aiPlainReplyAsksQuestion(strings.ToLower(cleaned)) {
		return cleaned, nil
	}
	opts := aiTrailingListOptions(cleaned)
	if len(opts) >= 2 {
		cleaned = aiStripTrailingOptionLines(cleaned)
	} else {
		opts = aiInlineOptions(cleaned)
	}
	if len(opts) < 2 {
		opts = aiFallbackQuestionOptions(cleaned)
	}
	if len(opts) < 2 {
		return cleaned, nil
	}
	card := &AIChatCard{
		Title:       aiCardTitleFromReply(cleaned),
		Options:     opts,
		AllowInput:  true,
		Placeholder: "或直接输入其他内容",
	}
	return cleaned, card
}

func aiToolCallProse(raw string) string {
	idx := len(raw)
	found := false
	low := strings.ToLower(raw)
	for _, marker := range []string{"<tool_call", "<tool call", "function_call", "<param_key>"} {
		if p := strings.Index(low, marker); p >= 0 && p < idx {
			idx = p
			found = true
		}
	}
	if !found {
		return ""
	}
	prose := strings.TrimSpace(raw[:idx])
	prose = strings.TrimRight(prose, " \t\r\n:：-—")
	return strings.TrimSpace(prose)
}

func aiIsToolCallPayload(raw string, obj map[string]any) bool {
	if aiLooksLikeToolCallText(raw) {
		return true
	}
	if obj == nil {
		return false
	}
	for _, key := range []string{"arguments", "parameters", "function_call", "function", "tool_calls"} {
		if _, ok := obj[key]; ok {
			return true
		}
	}
	if name, _ := obj["name"].(string); name != "" {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "card", "question", "proposal", "actions":
			return true
		}
	}
	return false
}

func aiTrimCodeFence(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		} else {
			s = strings.TrimPrefix(s, "```")
		}
		if idx := strings.LastIndex(s, "```"); idx >= 0 {
			s = s[:idx]
		}
	}
	return strings.TrimSpace(s)
}

func aiDecodeJSONValueAny(s string) (any, bool) {
	s = aiTrimCodeFence(s)
	if s == "" {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	return v, true
}

func aiParamScalarValue(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
		if v, ok := aiDecodeJSONValueAny(s); ok {
			return v
		}
	}
	switch strings.ToLower(s) {
	case "true":
		return true
	case "false":
		return false
	}
	if !strings.HasPrefix(strings.ToLower(s), "0x") {
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			return json.Number(s)
		}
	}
	return s
}

func aiParamBoolValue(s string) (bool, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, "\"'“”‘’")
	switch s {
	case "true", "1", "yes", "是":
		return true, true
	case "false", "0", "no", "否":
		return false, true
	}
	return false, false
}

func aiKnownActionTool(name string) string {
	t := aiChatActionType(aiChatAction{"type": name})
	switch t {
	case "replace_project", "switch_chip", "add_blocks", "update_block", "delete_blocks",
		"add_routine", "delete_routine", "create_loop_display", "layout", "update_project_meta":
		return t
	}
	return ""
}

func aiMapLooksLikeResponse(obj map[string]any) bool {
	if obj == nil {
		return false
	}
	for _, k := range []string{"reply", "message", "content", "answer", "card", "question_card", "actions", "proposal", "proposed_actions", "questions"} {
		if _, ok := obj[k]; ok {
			return true
		}
	}
	return false
}

func aiMapLooksLikeActionPayload(obj map[string]any) bool {
	if obj == nil {
		return false
	}
	if _, ok := obj["options"]; ok {
		return false
	}
	if _, ok := obj["choices"]; ok {
		return false
	}
	if _, ok := obj["blocks"]; ok {
		return true
	}
	if _, ok := obj["actions"]; ok {
		return true
	}
	if _, ok := obj["proposal"]; ok {
		return true
	}
	if _, ok := obj["edges"]; ok {
		if _, hasType := obj["type"]; hasType {
			return true
		}
	}
	return aiKnownActionTool(firstAnyString(obj, "type", "action", "kind", "op")) != ""
}

// aiParseParamToolCall parses XML-ish parameter tool calls such as
// <tool_call>card<param_key>title</param_key><param_value>...</param_value>
// </tool_call> or <tool_call>bash<param_key>command</param_key>...
// The parser is deliberately tolerant of the missing </param_key> seen in the
// wild, but keeps keys to a single tag so nested/duplicate <param_key> markers
// cannot swallow the following parameters.
func aiParseParamToolCall(raw string) (string, map[string]string, bool) {
	low := strings.ToLower(raw)
	if !strings.Contains(low, "<param_key>") || !strings.Contains(low, "<param_value>") {
		return "", nil, false
	}
	tool := ""
	if idx := strings.Index(low, "<tool_call"); idx >= 0 {
		rest := raw[idx+len("<tool_call"):]
		if gt := strings.IndexByte(rest, '>'); gt >= 0 {
			rest = rest[gt+1:]
			if cut := strings.IndexAny(rest, "<{"); cut >= 0 {
				rest = rest[:cut]
			}
			tool = strings.TrimSpace(strings.Trim(rest, " \t\r\n:：\"'`"))
		}
	}
	if m := regexp.MustCompile(`(?i)^[A-Za-z_][A-Za-z0-9_\-]*$`).FindString(tool); m == "" {
		tool = ""
	} else {
		tool = strings.ToLower(m)
	}
	re := regexp.MustCompile(`(?is)<param_key>\s*([^<]+?)\s*</param_key>\s*<param_value>\s*(.*?)\s*</param_value>`)
	matches := re.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return tool, nil, false
	}
	params := map[string]string{}
	for _, m := range matches {
		key := strings.Trim(strings.TrimSpace(m[1]), "\"'`“”‘’ :：")
		key = strings.ToLower(key)
		if key == "" {
			continue
		}
		params[key] = strings.TrimSpace(m[2])
	}
	if len(params) == 0 {
		return tool, nil, false
	}
	return tool, params, true
}

func aiActionFromParams(tool string, params map[string]string) aiChatAction {
	act := aiChatAction{"type": tool}
	for k, v := range params {
		lk := strings.ToLower(strings.TrimSpace(k))
		switch lk {
		case "reply", "message", "content", "answer", "type", "title", "summary", "confirmlabel", "confirm_label", "confirmtext", "confirm_text":
			continue
		}
		act[k] = aiParamScalarValue(v)
	}
	return act
}

func aiFirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func aiCardMapFromParams(params map[string]string) map[string]any {
	card := map[string]any{}
	if v := strings.TrimSpace(aiFirstNonEmpty(params["title"], params["header"])); v != "" {
		card["title"] = v
	}
	if v := strings.TrimSpace(aiFirstNonEmpty(params["prompt"], params["question"], params["message"], params["text"])); v != "" {
		card["prompt"] = v
	}
	if v := strings.TrimSpace(aiFirstNonEmpty(params["placeholder"], params["inputplaceholder"], params["input_placeholder"])); v != "" {
		card["placeholder"] = v
	}
	for _, k := range []string{"allowinput", "allow_input", "allowtext", "allow_text"} {
		if v, ok := params[k]; ok {
			if b, ok := aiParamBoolValue(v); ok {
				card["allowInput"] = b
				break
			}
		}
	}
	for _, k := range []string{"options", "choices"} {
		if v, ok := params[k]; ok && strings.TrimSpace(v) != "" {
			if val, ok := aiDecodeJSONValueAny(v); ok {
				card[k] = val
			} else {
				opts := aiOptionsFromListText(v)
				if len(opts) == 0 {
					// Tolerate a single option/value line by splitting it.
					opts = aiTrailingListOptions("请选择：\n" + v)
				}
				if len(opts) >= 2 {
					items := make([]any, 0, len(opts))
					for _, o := range opts {
						items = append(items, map[string]any{"label": o.Label, "value": o.Value, "description": o.Description})
					}
					card[k] = items
				}
			}
			break
		}
	}
	return card
}

func aiQuestionParamToCardMap(v string) map[string]any {
	val, ok := aiDecodeJSONValueAny(v)
	if !ok {
		return nil
	}
	var q map[string]any
	switch t := val.(type) {
	case []any:
		if len(t) > 0 {
			q, _ = t[0].(map[string]any)
		}
	case map[string]any:
		if arr, ok := t["questions"].([]any); ok && len(arr) > 0 {
			q, _ = arr[0].(map[string]any)
		} else {
			q = t
		}
	}
	if q == nil {
		return nil
	}
	card := map[string]any{}
	if v := strings.TrimSpace(firstAnyString(q, "header", "title")); v != "" {
		card["title"] = v
	}
	if v := strings.TrimSpace(firstAnyString(q, "question", "prompt", "message")); v != "" {
		card["prompt"] = v
	}
	for _, k := range []string{"options", "choices"} {
		if v, ok := q[k]; ok {
			card[k] = v
			break
		}
	}
	for _, k := range []string{"allowInput", "allow_input", "placeholder"} {
		if v, ok := q[k]; ok {
			card[k] = v
		}
	}
	if len(card) == 0 {
		return nil
	}
	return card
}

func aiResponseFromSynth(raw, prose string, synth map[string]any) *aiChatParsedResponse {
	if len(synth) == 0 {
		return nil
	}
	if prose != "" {
		if cur, ok := synth["reply"]; !ok || strings.TrimSpace(jsonScalarToString(cur)) == "" {
			synth["reply"] = prose
		}
	}
	// A bare reply has no structure to preserve; let the plain-reply path
	// clean any surrounding prose/tool-call markup itself.
	_, hasCard := synth["card"]
	_, hasCardQ := synth["question_card"]
	_, hasActions := synth["actions"]
	_, hasProposal := synth["proposal"]
	_, hasProposed := synth["proposed_actions"]
	if !hasCard && !hasCardQ && !hasActions && !hasProposal && !hasProposed {
		return nil
	}
	b, err := json.Marshal(synth)
	if err != nil {
		return nil
	}
	resp, err := aiParseChatResponse(string(b))
	if err != nil || resp == nil {
		return nil
	}
	resp.Raw = raw
	resp.Reply = aiStripChatContextArtifacts(resp.Reply)
	return resp
}

func aiResponseFromSingleAction(raw, prose string, act aiChatAction) *aiChatParsedResponse {
	if act == nil {
		return nil
	}
	if t := aiChatActionType(act); t != "" {
		act["type"] = t
	}
	synth := map[string]any{}
	if prose != "" {
		synth["reply"] = prose
	}
	if aiIsHighRiskAction(act) {
		prop := map[string]any{"actions": []any{map[string]any(act)}}
		if confirm := strings.TrimSpace(firstAnyString(map[string]any(act), "confirmLabel", "confirm_label", "confirmText", "confirm_text")); confirm != "" {
			prop["confirmLabel"] = confirm
		}
		synth["proposal"] = prop
	} else {
		synth["actions"] = []any{map[string]any(act)}
	}
	return aiResponseFromSynth(raw, prose, synth)
}

func aiSynthResponseFromParamToolCall(raw, tool string, params map[string]string) *aiChatParsedResponse {
	normTool := strings.ToLower(strings.TrimSpace(tool))
	knownTool := normTool == "card" || normTool == "question" || normTool == "proposal" ||
		normTool == "actions" || normTool == "function_call" || aiKnownActionTool(normTool) != ""
	_, hasArgs := params["arguments"]
	_, hasOptions := params["options"]
	if _, ok := params["choices"]; ok {
		hasOptions = true
	}
	_, hasQuestions := params["questions"]
	_, hasActions := params["actions"]
	_, hasProposal := params["proposal"]
	actionTypeParam := aiKnownActionTool(params["type"])
	hasBlocks := params["blocks"] != ""
	hasCardFields := hasOptions || params["title"] != "" || params["header"] != "" || params["prompt"] != "" ||
		params["question"] != "" || hasQuestions
	if !knownTool && !hasArgs && !hasActions && !hasProposal && !hasBlocks && !hasCardFields && actionTypeParam == "" {
		return nil
	}
	prose := aiToolCallProse(raw)

	// Standard tool-call wrapper: arguments carries a JSON object/array.
	if arg, ok := params["arguments"]; ok {
		val, ok := aiDecodeJSONValueAny(arg)
		if !ok {
			return nil
		}
		switch t := val.(type) {
		case map[string]any:
			if aiMapLooksLikeResponse(t) {
				if _, has := t["reply"]; !has && prose != "" {
					t["reply"] = prose
				}
				return aiResponseFromSynth(raw, "", t)
			}
			if actType := aiKnownActionTool(firstAnyString(t, "type", "action", "kind", "op")); actType != "" {
				act := aiChatAction(t)
				act["type"] = actType
				return aiResponseFromSingleAction(raw, prose, act)
			}
			if inner, ok := t["action"].(map[string]any); ok {
				act := aiChatAction(inner)
				if actType := aiKnownActionTool(firstAnyString(act, "type", "action", "kind", "op")); actType != "" {
					act["type"] = actType
					return aiResponseFromSingleAction(raw, prose, act)
				}
			}
			if c := aiParseCardMap(t); c != nil {
				if c.ID == "" {
					c.ID = "card-recovered"
				}
				reply := aiFirstNonEmpty(prose, c.Prompt, c.Title)
				return &aiChatParsedResponse{Reply: reply, Card: c, Raw: raw}
			}
		case []any:
			if normTool == "actions" || normTool == "proposal" || aiKnownActionTool(normTool) != "" {
				synth := map[string]any{"reply": prose}
				if normTool == "proposal" {
					synth["proposal"] = map[string]any{"actions": t}
				} else {
					synth["actions"] = t
				}
				return aiResponseFromSynth(raw, "", synth)
			}
		}
		return nil
	}

	synth := map[string]any{}
	if reply := strings.TrimSpace(aiFirstNonEmpty(params["reply"], params["message"], params["content"], params["answer"])); reply != "" {
		synth["reply"] = reply
	} else if prose != "" {
		synth["reply"] = prose
	}

	// Proposal payload.
	if propRaw, ok := params["proposal"]; ok {
		if val, ok := aiDecodeJSONValueAny(propRaw); ok {
			if m, ok := val.(map[string]any); ok {
				synth["proposal"] = m
			}
		}
	}

	// Explicit actions parameter.
	var actionsVal any
	if actRaw, ok := params["actions"]; ok {
		if val, ok := aiDecodeJSONValueAny(actRaw); ok {
			actionsVal = val
		}
	}

	actType := actionTypeParam
	if actType == "" && hasBlocks {
		actType = aiKnownActionTool(normTool)
		if actType == "" && params["chip"] != "" {
			actType = "replace_project"
		}
	}

	if _, hasProp := synth["proposal"]; !hasProp {
		if normTool == "proposal" || (params["summary"] != "" && actionsVal != nil) {
			prop := map[string]any{}
			if v := strings.TrimSpace(aiFirstNonEmpty(params["title"], params["header"])); v != "" {
				prop["title"] = v
			}
			if v := strings.TrimSpace(aiFirstNonEmpty(params["summary"], params["description"])); v != "" {
				prop["summary"] = v
			}
			if v := strings.TrimSpace(aiFirstNonEmpty(params["confirmlabel"], params["confirm_label"], params["confirmtext"], params["confirm_text"])); v != "" {
				prop["confirmLabel"] = v
			}
			if actionsVal != nil {
				switch t := actionsVal.(type) {
				case []any:
					prop["actions"] = t
				case map[string]any:
					prop["actions"] = []any{t}
				}
			} else if actType != "" {
				act := aiActionFromParams(actType, params)
				prop["actions"] = []any{map[string]any(act)}
			}
			if len(prop) > 0 {
				synth["proposal"] = prop
			}
		} else if actType != "" {
			act := aiActionFromParams(actType, params)
			return aiResponseFromSingleAction(raw, prose, act)
		} else if actionsVal != nil {
			switch t := actionsVal.(type) {
			case []any:
				synth["actions"] = t
			case map[string]any:
				if aiMapLooksLikeResponse(t) {
					if _, has := t["reply"]; !has && prose != "" {
						t["reply"] = prose
					}
					return aiResponseFromSynth(raw, "", t)
				}
				if at := aiKnownActionTool(firstAnyString(t, "type", "action", "kind", "op")); at != "" {
					act := aiChatAction(t)
					act["type"] = at
					return aiResponseFromSingleAction(raw, prose, act)
				}
				synth["actions"] = []any{t}
			}
		}
	}

	// Question-style parameters.
	if normTool == "question" || hasQuestions {
		if qRaw, ok := params["questions"]; ok {
			cardMap := aiQuestionParamToCardMap(qRaw)
			if cardMap == nil {
				// Let the tolerant loose parser handle broken quote styles.
				return nil
			}
			synth["card"] = cardMap
		}
	}
	if _, hasCard := synth["card"]; !hasCard {
		_, hasSynthActions := synth["actions"]
		hasProposalNow := false
		if pv, ok := synth["proposal"].(map[string]any); ok && len(pv) > 0 {
			hasProposalNow = true
		}
		if !hasProposalNow && !hasSynthActions && (normTool == "card" || normTool == "question" || hasOptions || params["title"] != "" || params["prompt"] != "" || params["header"] != "" || params["question"] != "") {
			cardMap := aiCardMapFromParams(params)
			if len(cardMap) > 0 {
				synth["card"] = cardMap
			}
		}
	}
	return aiResponseFromSynth(raw, prose, synth)
}

// aiRecoverToolCallResponse converts common tool-call markup into the same
// parsed response shape as the standard JSON protocol.
func aiRecoverToolCallResponse(raw string) *aiChatParsedResponse {
	raw = strings.TrimSpace(raw)
	if !aiLooksLikeToolCallText(raw) {
		obj, err := decodeJSONObject(raw)
		if err != nil || !aiIsToolCallPayload(raw, obj) {
			return nil
		}
	}
	// Parameter-style tool calls (<tool_call>card<param_key>...).
	if pTool, params, ok := aiParseParamToolCall(raw); ok {
		if resp := aiSynthResponseFromParamToolCall(raw, pTool, params); resp != nil {
			return resp
		}
		if pTool != "card" && pTool != "question" && pTool != "function_call" &&
			pTool != "proposal" && pTool != "actions" && aiKnownActionTool(pTool) == "" {
			// Unknown/tool-runner calls (for example bash echo) are not
			// TileMCU cards or actions; do not feed their labels into the
			// loose card parser.
			return nil
		}
		if pTool == "function_call" && strings.TrimSpace(params["arguments"]) == "" {
			return nil
		}
	}
	low := strings.ToLower(raw)
	tool := ""
	nameHint := ""
	if obj, err := decodeJSONObject(raw); err == nil {
		nameHint = strings.ToLower(strings.TrimSpace(firstAnyString(obj, "name", "tool")))
	}
	if nameHint == "" {
		if m := regexp.MustCompile(`(?i)["']name["']\s*:\s*["']([^"']+)["']`).FindStringSubmatch(raw); len(m) > 1 {
			nameHint = strings.ToLower(strings.TrimSpace(m[1]))
		}
	}
	if kt := aiKnownActionTool(nameHint); kt != "" {
		tool = kt
	}
	// Parameter-style wrapper: <param_value>card</param_value>.
	for _, name := range []string{"card", "question", "proposal", "actions"} {
		if tool != "" {
			break
		}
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
				switch inner := obj["arguments"].(type) {
				case map[string]any:
					if b, err := json.Marshal(inner); err == nil {
						argsText = string(b)
					}
				case string:
					if _, ok := aiDecodeJSONValueAny(inner); ok {
						argsText = inner
					}
				}
				if argsText == "" {
					if inner, ok := obj["parameters"].(map[string]any); ok {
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

	prose := aiToolCallProse(raw)
	if argsText != "" {
		if obj, err := decodeJSONObject(argsText); err == nil {
			if aiMapLooksLikeResponse(obj) {
				if _, hasReply := obj["reply"]; !hasReply && prose != "" {
					obj["reply"] = prose
				}
				if resp := aiResponseFromSynth(raw, "", obj); resp != nil {
					return resp
				}
			}
			actType := aiKnownActionTool(firstAnyString(obj, "type", "action", "kind", "op"))
			if actType == "" && aiMapLooksLikeActionPayload(obj) {
				actType = aiKnownActionTool(tool)
				if actType == "" && obj["chip"] != nil {
					actType = "replace_project"
				}
			}
			if actType != "" {
				act := aiChatAction(obj)
				act["type"] = actType
				return aiResponseFromSingleAction(raw, prose, act)
			}
			if _, hasCard := obj["card"]; hasCard || aiMapLooksLikeActionPayload(obj) {
				// Already covered by the response/action branches above.
			} else if c := aiParseCardMap(obj); c != nil {
				if c.ID == "" {
					c.ID = "card-recovered"
				}
				reply := aiFirstNonEmpty(prose, c.Prompt, c.Title)
				return &aiChatParsedResponse{Reply: reply, Card: c, Raw: raw}
			}
		}
	}

	if kt := aiKnownActionTool(tool); kt != "" {
		if obj, err := decodeJSONObject(argsText); err == nil {
			act := aiChatAction(obj)
			act["type"] = kt
			return aiResponseFromSingleAction(raw, prose, act)
		}
		return nil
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
			reply := prose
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
func aiReplyIsBareAck(text string) bool {
	s := strings.ToLower(strings.TrimSpace(text))
	s = strings.Trim(s, " \t\r\n。.!！,，:：~～")
	switch s {
	case "", "好的", "好", "好滴", "收到", "已收到", "明白", "明白了", "了解", "了解了",
		"知道了", "可以", "行", "没问题", "嗯", "嗯嗯", "ok", "okay", "yes":
		return true
	}
	return false
}

// aiReplyIsNonActionableAck recognizes replies that only combine a bare
// acknowledgment with app-generated warning suffixes (for example
// "好的。\n⚠ 当前工程有未保存修改，建议先保存再确认执行。") or a fake
// "待确认操作：…" line. Such replies contain no action, card or proposal and
// must never be shown as the final answer to an actionable request.
// aiReplyClaimsProjectGeneration recognizes text-only replies that promise to
// generate/rebuild the project (or claim it has already happened) without
// returning a proposal/card/actions. Models sometimes end a clarification turn
// with “我现在直接生成完整工程” and omit the JSON payload; that must never be
// shown as a final dead-end reply.
func aiReplyClaimsProjectGeneration(text string) bool {
	s := strings.ToLower(strings.TrimSpace(text))
	if s == "" {
		return false
	}
	for _, phrase := range []string{
		"直接生成完整工程", "直接生成工程", "直接重建工程", "直接替换当前工程",
		"现在直接生成", "现在开始生成", "现在生成工程", "现在生成完整",
		"马上生成工程", "马上生成完整", "立即生成工程", "立即生成完整",
		"正在生成完整工程", "正在生成工程", "这就生成", "这就为你生成",
		"为你生成完整工程", "帮你生成完整工程", "我来生成完整工程",
		"开始生成完整工程", "开始生成工程",
		"已生成完整工程", "工程已生成", "已为你生成工程", "已为你生成完整工程",
		"已经生成完整工程", "新工程已创建", "已创建新工程",
	} {
		if strings.Contains(s, phrase) {
			return true
		}
	}
	return false
}

func aiReplyIsNonActionableAck(text string) bool {
	s := strings.TrimSpace(text)
	if s == "" {
		return false
	}
	lines := strings.Split(s, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		t := strings.TrimSpace(line)
		t = strings.Trim(t, "*")
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "待确认操作：") || strings.HasPrefix(t, "待确认操作:") {
			continue
		}
		if strings.Contains(t, "当前工程有未保存修改") {
			continue
		}
		if strings.HasPrefix(t, "⚠") && strings.Contains(t, "未保存") {
			continue
		}
		kept = append(kept, t)
	}
	rest := strings.TrimSpace(strings.Join(kept, " "))
	if rest == "" {
		return true
	}
	return aiReplyIsBareAck(rest)
}

func aiChatNeedsJSONRetry(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if aiLooksLikeToolCallText(raw) {
		rec := aiRecoverToolCallResponse(raw)
		if rec == nil {
			// No structured action/card could be recovered from the markup
			// (for example a bogus <tool_call>bash echo). Ask the model once
			// for clean JSON; plain-reply fallback remains a last resort.
			return true
		}
		resp, _ := aiParseChatResponse(raw)
		if resp == nil || (resp.Card == nil && len(resp.Actions) == 0 && resp.Proposal == nil) {
			return true
		}
		// A recovered card with no visible question/title is almost always a
		// misparse of some other payload (for example block labels). Ask the
		// model once for a clean JSON object instead of showing fake buttons.
		if resp.Card != nil && strings.TrimSpace(resp.Card.Title) == "" &&
			strings.TrimSpace(resp.Card.Prompt) == "" && len(resp.Card.Options) > 0 {
			return true
		}
		return false
	}
	if obj, err := decodeJSONObject(raw); err == nil {
		if aiIsToolCallPayload(raw, obj) {
			resp, _ := aiParseChatResponse(raw)
			return resp == nil || (resp.Card == nil && len(resp.Actions) == 0 && resp.Proposal == nil && strings.TrimSpace(resp.Reply) == "")
		}
		// 模型可能返回合法 JSON 但只有 {"reply":"好的。"}，既不提问也不提交
		// 下一步；对卡片点击场景这是死路，必须要求它继续推进。
		if resp, _ := aiParseChatResponse(raw); resp != nil &&
			resp.Card == nil && resp.Proposal == nil && len(resp.Actions) == 0 &&
			(aiReplyIsBareAck(resp.Reply) || aiReplyIsBareAck(raw) ||
				aiReplyIsNonActionableAck(resp.Reply) || aiReplyIsNonActionableAck(raw) ||
				aiReplyClaimsProjectGeneration(resp.Reply) || aiReplyClaimsProjectGeneration(raw)) {
			return true
		}
		return false
	}
	low := strings.ToLower(raw)
	if strings.Contains(low, `"card"`) || strings.Contains(low, `"proposal"`) ||
		strings.Contains(low, `"actions"`) || strings.Contains(low, `"reply"`) {
		return true
	}
	// Inspect the raw prose itself. aiParseChatResponse() normalizes plain
	// replies into synthetic cards, so checking its Card afterwards would hide
	// the fact that the model ignored the JSON-first format and skip the
	// repair retry entirely.
	plain := aiStripChatContextArtifacts(raw)
	if strings.TrimSpace(plain) == "" {
		return false
	}
	if aiReplyIsBareAck(plain) || aiReplyIsNonActionableAck(plain) ||
		aiReplyClaimsProjectGeneration(plain) || aiReplyClaimsPendingConfirmation(plain) {
		return true
	}
	// Only force a JSON repair round for high-signal finalization failures:
	// bare/non-actionable acknowledgments, claimed project generation, pending
	// confirmation text without a proposal, or model prose that asks the user
	// to confirm replacing/rebuilding the project. Early clarification
	// questions are handled locally by aiNormalizePlainReply without paying for
	// a second model request on every ordinary question step.
	plainLow := strings.ToLower(plain)
	for _, kw := range []string{
		"信息已齐全", "提交整工程", "重建当前工程", "重建工程", "确认重建",
		"待确认操作", "请选择操作方式", "操作方式", "确认是否重建", "是否重建",
		"需要替换当前", "替换当前工程", "确认卡片", "点击下方确认", "下方确认卡片",
		"点击卡片上的确认", "未保存修改", "先保存再确认", "建议先保存",
	} {
		if strings.Contains(plainLow, kw) {
			return true
		}
	}
	return false
}

func aiRawBlockHasC(m map[string]any) bool {
	check := func(mm map[string]any) bool {
		for k, v := range mm {
			lk := strings.ToLower(strings.TrimSpace(k))
			if lk == "" || lk == "type" || lk == "label" || lk == "name" || lk == "title" ||
				lk == "id" || lk == "block" || lk == "params" || lk == "config" || lk == "blocks" ||
				lk == "components" || lk == "edges" || lk == "links" {
				continue
			}
			codeLike := lk == "c" || lk == "source" || lk == "body" || lk == "statement" ||
				lk == "signature" || lk == "proto" || strings.Contains(lk, "code") || strings.Contains(lk, "snippet")
			if !codeLike {
				continue
			}
			if jsonScalarToString(v) != "" {
				return true
			}
			if arr, ok := v.([]any); ok && len(arr) > 0 {
				return true
			}
		}
		return false
	}
	if check(m) {
		return true
	}
	if pm, ok := m["params"].(map[string]any); ok && check(pm) {
		return true
	}
	if cm, ok := m["config"].(map[string]any); ok && check(cm) {
		return true
	}
	return false
}

func aiCollectUnknownBlocks(node any, out *[]string, seen map[string]bool) {
	switch n := node.(type) {
	case []any:
		for _, it := range n {
			aiCollectUnknownBlocks(it, out, seen)
		}
	case map[string]any:
		if blocksVal, ok := n["blocks"].([]any); ok {
			for _, it := range blocksVal {
				m, ok := it.(map[string]any)
				if !ok {
					continue
				}
				typ := strings.ToLower(strings.TrimSpace(firstAnyString(m, "type", "block", "component", "id")))
				if typ == "" || aiResolveBlockType(typ) != "" || aiRawBlockHasC(m) {
					continue
				}
				if !seen[typ] {
					seen[typ] = true
					*out = append(*out, typ)
				}
			}
		}
		for k, v := range n {
			if k == "blocks" {
				continue
			}
			aiCollectUnknownBlocks(v, out, seen)
		}
	}
}

// aiUnknownBlocksInCompletion finds block types the model invented without
// attaching C source. Those would be dropped by the parser, so the repair pass
// asks the model to either use a real block or provide code for the fallback.
func aiUnknownBlocksInCompletion(raw string) []string {
	obj, err := decodeJSONObject(raw)
	if err != nil {
		return nil
	}
	var out []string
	aiCollectUnknownBlocks(obj, &out, map[string]bool{})
	return out
}

func aiChatReplyNeedsCapabilityRetry(raw string) bool {
	resp, _ := aiParseChatResponse(raw)
	if resp == nil || resp.Card != nil || len(resp.Actions) > 0 || resp.Proposal != nil {
		return false
	}
	low := strings.ToLower(resp.Reply)
	if strings.TrimSpace(low) == "" {
		return false
	}
	if strings.Contains(low, "```c") || strings.Contains(low, "```cpp") || strings.Contains(low, "```arduino") {
		return true
	}
	for _, kw := range []string{
		"不支持", "无法实现", "无法完成", "做不了", "不能实现", "没有对应", "没有相关",
		"没有现成", "无法直接", "无法生成", "无法提供", "能力有限", "超出当前", "无法满足", "不能做到",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func aiChatCompletionWithRepair(ctx context.Context, cfg AIConfig, messages []map[string]string, raw string, complete aiChatCompletionFunc) string {
	if complete == nil {
		return raw
	}
	if aiChatNeedsJSONRetry(raw) {
		plainPending := aiReplyClaimsPendingConfirmation(raw)
		plainGeneration := aiReplyClaimsProjectGeneration(raw) && !strings.Contains(raw, `"proposal"`) && !strings.Contains(raw, `"card"`) && !strings.Contains(raw, `"actions"`)
		plainDirtyWarning := !plainPending && strings.Contains(raw, "未保存修改") &&
			!strings.Contains(raw, `"proposal"`) && !strings.Contains(raw, `"card"`) && !strings.Contains(raw, `"actions"`)
		for attempt := 0; attempt < 2; attempt++ {
			instruction := "上一次回复不是可推进流程的合法 JSON（例如只回复了“好的。”或输出了无效 tool call/XML/引号错误）。不要调用任何工具，只返回一个合法 JSON 对象：必须使用英文双引号、字段之间用逗号，key 只能是 reply / card / actions / proposal。禁止输出 <tool_call>、function_call、<param_key>、<param_value> 等标记。非常重要：如果用户消息以“点击：”开头，说明用户已经点选上一张卡片，你必须在这一次回复里立即推进到下一步——信息还需要确认就返回下一张 card（至少 2 个可点击选项）；信息已经齐全就直接返回 proposal（其中 actions 包含 replace_project 和真实 blocks），由界面弹出确认卡片；绝对禁止只回复“好的。”“收到。”或任何不带 card/actions/proposal 的空确认。只有普通聊天才允许只返回 reply。"
			if plainGeneration {
				instruction = "上一次回复只用文字说“我现在直接生成完整工程/开始生成”之类的话，却没有返回任何 proposal 或 actions，所以界面没有生成工程、也没有确认卡片。不要只描述计划或重复承诺。请立即返回一个合法 JSON 对象：信息已经齐全就直接返回 proposal 对象（包含 title、summary、confirmLabel，以及 actions 里带 replace_project、完整 blocks 和 edges 的真实积木工程；若当前工程非空但用户已明确要重建，也直接返回 proposal，由界面弹出高危确认卡片）；信息确实还不齐全才返回 card（至少 2 个可点击选项）。只返回这个 JSON 对象，禁止 Markdown 代码围栏、禁止 <tool_call> 或 XML 标记、禁止只回复纯文字。特别提醒：当前工程是 STM32/8051 等主控且需求里包含 ESP8266/WiFi 联网时，ESP8266 是 UART AT WiFi 模组（默认 ESP-01S，用 USART2 PA2/PA3 与 uart.init + component.init(component=\"esp8266\") + at.wifi_join/at.tcp_connect/at.tcp_send 积木），不要把主芯片换成 ESP8266EX，也不要因为用户选了“留空/默认”就删除 ESP8266 联网功能。"
			}
			if plainPending {
				instruction = "上一次回复只是普通文字，却在结尾写了“待确认操作：…”/“重建工程：…”，但没有返回任何 JSON proposal，所以界面不会出现确认卡片。不要模仿历史消息里的“待确认操作：”后缀，也不要只描述计划。请立即返回一个合法 JSON 对象，并且必须包含 proposal 对象：{\"reply\":\"...\",\"proposal\":{\"title\":\"重建工程：...\",\"summary\":\"...\",\"confirmLabel\":\"确认替换\",\"actions\":[{\"type\":\"replace_project\",\"name\":\"...\",\"chip\":\"STM32F103C8T6\",\"blocks\":[...],\"edges\":[...]}]}}；blocks 必须是积木目录里真实存在的类型和参数。只返回这个 JSON 对象，禁止 Markdown 代码围栏、禁止 <tool_call> 或 XML 标记、禁止只回复纯文字。"
			}
			if plainDirtyWarning {
				instruction = "上一次回复只包含“好的。”和“当前工程有未保存修改”之类的提醒文字，没有返回 card / actions / proposal，所以界面没有确认卡片、什么也不能执行。界面会在存在待确认操作时自动追加未保存提醒；你不要模仿历史消息里的提醒后缀，也不要只重复提醒或只回复“好的。”。请立即返回一个合法 JSON 对象：信息还需要确认就返回 card（至少 2 个可点击选项）；信息已经齐全就直接返回 proposal（actions 中包含 replace_project 和真实 blocks），界面会自动渲染确认卡片。禁止 Markdown 代码围栏、禁止 <tool_call> 或 XML 标记、禁止只回复纯文字。"
			}
			correction := append([]map[string]string{}, messages...)
			correction = append(correction,
				map[string]string{"role": "assistant", "content": truncateText(raw, 2000)},
				map[string]string{"role": "user", "content": instruction},
			)
			raw2, err := complete(ctx, cfg, correction)
			if err == nil && strings.TrimSpace(raw2) != "" {
				raw = raw2
				plainPending = aiReplyClaimsPendingConfirmation(raw)
				plainGeneration = aiReplyClaimsProjectGeneration(raw) && !strings.Contains(raw, `"proposal"`) && !strings.Contains(raw, `"card"`) && !strings.Contains(raw, `"actions"`)
				plainDirtyWarning = !plainPending && strings.Contains(raw, "未保存修改") &&
					!strings.Contains(raw, `"proposal"`) && !strings.Contains(raw, `"card"`) && !strings.Contains(raw, `"actions"`)
				if !aiChatNeedsJSONRetry(raw) {
					break
				}
			}
		}
	}
	if unknown := aiUnknownBlocksInCompletion(raw); len(unknown) > 0 {
		correction := append([]map[string]string{}, messages...)
		correction = append(correction,
			map[string]string{"role": "assistant", "content": truncateText(raw, 2000)},
			map[string]string{"role": "user", "content": "上一次回复使用了积木库中不存在的块类型且没有提供 C 代码：" + strings.Join(unknown, "、") + "。不要放弃生成，也不要只解释限制：请改用最接近的真实积木类型，或为这些块提供 params.code（完整的原生 C 语句，可直接调用 tile_hal.h 的 tile_* 接口、芯片 SDK/HAL 或已生成驱动头函数）；也可以直接改用 code.custom / code.global / code.function 积木。只返回一个合法 JSON 对象。"},
		)
		raw2, err := complete(ctx, cfg, correction)
		if err == nil && strings.TrimSpace(raw2) != "" && len(aiUnknownBlocksInCompletion(raw2)) < len(unknown) {
			raw = raw2
		}
	}
	if aiChatReplyNeedsCapabilityRetry(raw) {
		correction := append([]map[string]string{}, messages...)
		correction = append(correction,
			map[string]string{"role": "assistant", "content": truncateText(raw, 2000)},
			map[string]string{"role": "user", "content": "不要拒绝、不要只说做不到。任何积木库没有的功能都必须用原生 C 代码积木兜底：(1) 用 module.init / cfg.pinmux / gpio.init 等真实积木完成初始化；(2) 用 code.custom 的 params.code 写具体 C 语句调用 tile_hal.h、芯片 SDK/HAL 或驱动头函数（必要时加 code.global 声明变量/辅助代码、code.function 写完整函数）；(3) 需要新建/替换工程时返回包含真实积木和 C 兜底积木的 proposal。请重新给出完整、可编译的可执行方案，仍然只返回一个合法 JSON 对象。"},
		)
		raw2, err := complete(ctx, cfg, correction)
		if err == nil && strings.TrimSpace(raw2) != "" && !aiChatNeedsJSONRetry(raw2) && !aiChatReplyNeedsCapabilityRetry(raw2) {
			raw = raw2
		}
	}
	return raw
}
