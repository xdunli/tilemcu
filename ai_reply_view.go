package main

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var aiSummaryBulletLineRe = regexp.MustCompile(`^\s*(?:[-*•·]|(?:\d{1,2}[.、)）]))\s*\*\*[^*]{1,24}\*\*\s*[:：]`)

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
