package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The remote model sometimes answers the final "is it OK to rebuild the
// current project?" step with plain prose such as "请选择操作方式" and forgets
// to return the options or a proposal. These helpers rebuild an actionable
// OLED project proposal deterministically from the conversation so the user
// always gets a real confirmation card instead of an empty/leaked-bullet card.

func aiReplyRequestsRebuildConfirmation(reply string) bool {
	low := strings.ToLower(strings.TrimSpace(reply))
	if low == "" {
		return false
	}
	hasRebuild := strings.Contains(low, "重建") || strings.Contains(low, "替换当前") || strings.Contains(low, "替换掉当前")
	if !hasRebuild {
		return false
	}
	for _, kw := range []string{
		"请选择操作方式", "操作方式", "是否重建", "确认是否重建", "需要先确认", "需要替换当前",
		"要重建", "重建当前工程", "重建工程", "替换当前工程", "替换当前工程", "选择重建",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func aiIsAffirmativeReply(text string) bool {
	s := strings.ToLower(strings.TrimSpace(text))
	s = strings.Trim(s, " \t\r\n。.!！,，~～")
	switch s {
	case "好", "好的", "好呀", "好吧", "可以", "行", "行吧", "嗯", "嗯嗯", "是", "是的",
		"对", "对的", "没问题", "同意", "确认", "确定", "继续", "开始", "开始吧",
		"生成", "生成吧", "重建", "重建工程", "重建当前工程", "替换", "替换当前工程",
		"确认替换", "确认重建", "确认生成", "确认生成工程", "重新生成", "重新生成工程",
		"ok", "okay", "yes", "y", "go", "sure":
		return true
	}
	if utf8.RuneCountInString(s) <= 12 {
		for _, prefix := range []string{"确认", "确定", "好的", "可以", "没问题", "重建工程", "替换当前"} {
			if strings.HasPrefix(s, prefix) {
				return true
			}
		}
	}
	return false
}

func aiLastAssistantMessage(p *Project) *AIChatMessage {
	if p == nil {
		return nil
	}
	for i := len(p.AIChat) - 1; i >= 0; i-- {
		if p.AIChat[i].Role == "assistant" {
			return &p.AIChat[i]
		}
	}
	return nil
}

func aiAssistantAsksRebuild(m *AIChatMessage) bool {
	if m == nil {
		return false
	}
	var b strings.Builder
	b.WriteString(m.Content)
	if m.Card != nil {
		b.WriteString("\n")
		b.WriteString(m.Card.Title)
		b.WriteString("\n")
		b.WriteString(m.Card.Prompt)
		for _, opt := range m.Card.Options {
			b.WriteString("\n")
			b.WriteString(opt.Label)
			b.WriteString(" ")
			b.WriteString(opt.Value)
		}
	}
	low := strings.ToLower(b.String())
	if strings.Contains(low, "__confirm__") {
		return true
	}
	if aiReplyRequestsRebuildConfirmation(low) {
		return true
	}
	if strings.Contains(low, "重建") || strings.Contains(low, "替换当前") || strings.Contains(low, "替换掉当前") {
		for _, kw := range []string{"确认", "是否", "选择", "操作方式", "需要"} {
			if strings.Contains(low, kw) {
				return true
			}
		}
	}
	return false
}

func aiCleanContentCandidate(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "点击：") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "点击："))
		s = strings.TrimSpace(strings.TrimPrefix(s, "点击:"))
		// A clicked option is usually "标签（值）"; keep the human-facing label.
		if idx := strings.LastIndex(s, "（"); idx > 0 && strings.HasSuffix(s, "）") {
			inner := strings.TrimSpace(s[idx+len("（") : len(s)-len("）")])
			if strings.HasPrefix(inner, "__") && strings.HasSuffix(inner, "__") {
				s = strings.TrimSpace(s[:idx])
			}
		}
	} else if strings.HasPrefix(s, "点击:") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "点击:"))
	}
	s = strings.Trim(s, " \t\r\n`*\"“”'‘’「」『』")
	s = strings.TrimRight(s, "。.!！?？,，;；")
	if utf8.RuneCountInString(s) > 32 {
		s = string([]rune(s)[:32])
	}
	return strings.TrimSpace(s)
}

// aiInferOledFlowFromChat extracts the confirmed OLED setup from the visible
// transcript (chip, interface, display content, font size, line number).
func aiInferOledFlowFromChat(p *Project) (AIChatFlow, bool) {
	flow := AIChatFlow{Peripheral: "OLED", Interface: "I2C", Font: "16x16", Line: "1"}
	if p == nil || len(p.AIChat) == 0 {
		return flow, false
	}
	msgs := p.AIChat
	if len(msgs) > 40 {
		msgs = msgs[len(msgs)-40:]
	}
	oledMentioned := false
	screenMentioned := false
	content := ""
	awaitingContent := false

	lineRe := regexp.MustCompile(`第\s*([1-9])\s*行`)
	showRe := regexp.MustCompile(`(?:显示(?:内容|文字)?|屏幕上(?:写|显示))\s*[：:]?\s*[“"'「]?([^，。,.!！?？\s]{1,20})`)

	for _, m := range msgs {
		text := strings.TrimSpace(m.Content)
		if text == "" {
			continue
		}
		low := strings.ToLower(text)
		if strings.Contains(low, "oled") {
			oledMentioned = true
		}
		if (strings.Contains(low, "屏幕") || strings.Contains(low, "显示屏")) && !strings.Contains(low, "串口") {
			screenMentioned = true
		}
		if m.Kind == "card" && m.Card != nil {
			cardText := strings.ToLower(m.Card.Title + " " + m.Card.Prompt)
			for _, opt := range m.Card.Options {
				cardText += " " + strings.ToLower(opt.Label) + " " + strings.ToLower(opt.Value)
			}
			if strings.Contains(cardText, "oled") {
				oledMentioned = true
			}
			if (strings.Contains(cardText, "屏幕") || strings.Contains(cardText, "显示屏")) && !strings.Contains(cardText, "串口") {
				screenMentioned = true
			}
		}
		if m.Role == "user" {
			if _, _, exact := aiParseChipFromText(text); exact != "" {
				flow.Chip = exact
			}
			upper := strings.ToUpper(text)
			if strings.Contains(upper, "OLED:SPI") || (strings.Contains(upper, "SPI") && strings.Contains(upper, "OLED")) {
				flow.Interface = "SPI"
			} else if strings.Contains(upper, "OLED:I2C") || (strings.Contains(upper, "I2C") && strings.Contains(upper, "OLED")) {
				flow.Interface = "I2C"
			}
			for _, fs := range []string{"16x16", "8x16", "8x8"} {
				if strings.Contains(low, fs) {
					flow.Font = fs
				}
			}
			if m := lineRe.FindStringSubmatch(text); len(m) == 2 {
				flow.Line = m[1]
			}
			if isChoice := strings.HasPrefix(text, "点击：") || strings.HasPrefix(text, "点击:"); isChoice {
				if awaitingContent {
					cand := aiCleanContentCandidate(text)
					clow := strings.ToLower(cand)
					if cand != "" && clow != "自定义" && clow != "自定义文本" && clow != "其他" && clow != "其它" {
						if !strings.Contains(clow, "字库") && !strings.Contains(clow, "行") && !strings.Contains(clow, "oled") {
							content = cand
						}
					}
					awaitingContent = false
				}
				continue
			}
			if awaitingContent {
				cand := aiCleanContentCandidate(text)
				if cand != "" {
					content = cand
				}
				awaitingContent = false
				continue
			}
			if content == "" {
				if m := showRe.FindStringSubmatch(text); len(m) == 2 {
					cand := strings.TrimSpace(strings.Trim(m[1], "`*\"“”'‘’「」"))
					for _, stop := range []string{"内容", "方案", "屏", "oled", "什么", "中文", "英文", "行号", "字库", "第"} {
						if strings.Contains(strings.ToLower(cand), stop) {
							cand = ""
							break
						}
					}
					if cand != "" {
						content = cand
					}
				}
			}
			continue
		}
		if m.Role == "assistant" {
			// Only a real content question arms the next user answer.
			asksContent := (strings.Contains(low, "请选择显示内容") || strings.Contains(low, "请选择要显示") ||
				strings.Contains(low, "显示什么") || strings.Contains(low, "显示内容：\n")) &&
				!strings.Contains(low, "确定为") && !strings.Contains(low, "已确定")
			if !asksContent && m.Card != nil {
				ct := strings.ToLower(m.Card.Title + " " + m.Card.Prompt)
				if strings.Contains(ct, "显示内容") && !strings.Contains(ct, "确定") {
					asksContent = true
				}
			}
			awaitingContent = asksContent
		}
	}
	if flow.Chip == "" || content == "" || !(oledMentioned || screenMentioned) {
		return flow, false
	}
	flow.Content = content
	if flow.Interface == "" {
		flow.Interface = "I2C"
	}
	if flow.Font == "" {
		flow.Font = "16x16"
	}
	if flow.Line == "" {
		flow.Line = "1"
	}
	return flow, true
}

func aiChatReplaceActionFromProject(built *Project, description string) (aiChatAction, *Project) {
	if built == nil || built.Main() == nil || len(built.Main().Blocks) == 0 {
		return nil, nil
	}
	main := built.Main()
	index := map[string]int{}
	blocks := make([]any, 0, len(main.Blocks))
	for i, b := range main.Blocks {
		params := map[string]any{}
		for k, v := range b.Params {
			params[k] = v
		}
		blocks = append(blocks, map[string]any{
			"type":   b.Type,
			"label":  b.Label,
			"params": params,
		})
		index[b.ID] = i
	}
	edges := make([]any, 0, len(main.Edges))
	for _, e := range main.Edges {
		fi, fok := index[e.From]
		ti, tok := index[e.To]
		if !fok || !tok {
			continue
		}
		edges = append(edges, []any{fi, ti, e.FromPort, e.ToPort})
	}
	if strings.TrimSpace(description) == "" {
		description = built.Description
	}
	action := aiChatAction{
		"type":        "replace_project",
		"name":        built.Name,
		"description": description,
		"chip":        built.Chip,
		"blocks":      blocks,
		"edges":       edges,
	}
	return action, built
}

func aiChatOledReplaceAction(flow AIChatFlow) (aiChatAction, *Project) {
	flowCopy := flow
	built := aiBuildProjectFromFlow(nil, &flowCopy, true)
	return aiChatReplaceActionFromProject(built, "")
}

// aiProjectPinSummary formats a compact, deduplicated pin list for proposal
// cards and previews so the user can verify wiring before replacing the project.
func aiProjectPinSummary(built *Project, limit int) string {
	if built == nil {
		return "引脚：无"
	}
	if limit <= 0 {
		limit = 12
	}
	uses := collectPinUses(built)
	seen := map[string]bool{}
	parts := make([]string, 0, limit)
	for _, u := range uses {
		pin := strings.TrimSpace(u.Pin)
		label := strings.TrimSpace(u.Role)
		if pin == "" || label == "" {
			continue
		}
		key := strings.ToUpper(pin) + "|" + label
		if seen[key] {
			continue
		}
		seen[key] = true
		parts = append(parts, pin+" "+label)
		if len(parts) >= limit {
			break
		}
	}
	if len(parts) == 0 {
		return "引脚：无显式引脚占用"
	}
	text := "引脚占用：" + strings.Join(parts, "、")
	if len(uses) > limit {
		text += fmt.Sprintf(" 等 %d 项", len(uses))
	}
	return text
}

func aiChatReplaceProposalResult(p *Project, meta AIChatMeta, title, summary, reply string, action aiChatAction) (AIChatResult, bool) {
	if action == nil {
		return AIChatResult{}, false
	}
	if p != nil && strings.TrimSpace(p.Name) != "" {
		summary += "\n将替换当前工程：" + p.Name
	}
	summary += "\n替换前会自动保留当前工程快照（可在操作历史中恢复）。"
	prop := &aiChatProposal{
		Title:        title,
		Summary:      summary,
		ConfirmLabel: "确认替换",
		Actions:      []aiChatAction{action},
	}
	op, card := aiBuildPendingProposal(p, prop, meta)
	if op == nil {
		return AIChatResult{}, false
	}
	reply += "\n\n请点击下方「确认替换」按钮重建当前工程；直接输入文字不会执行。"
	reply += "\n\n待确认操作：" + op.Title
	res := AIChatResult{Summary: firstLine(reply), NeedsSave: meta.ProjectDirty}
	return aiChatFinalize(p, reply, card, "", res), true
}

func aiChatRebuildChip(p *Project) string {
	if p != nil {
		for i := len(p.AIChat) - 1; i >= 0; i-- {
			if p.AIChat[i].Role != "user" {
				continue
			}
			if _, _, exact := aiParseChipFromText(p.AIChat[i].Content); exact != "" && lookupChip(exact) != nil {
				return exact
			}
		}
		if lookupChip(p.Chip) != nil {
			return p.Chip
		}
	}
	return "STM32F103C8T6"
}

// aiChatRebuildContext collects recent user turns (including clicked option
// labels) so deterministic fallback can infer requirements without relying on
// the remote model returning a structured proposal.
func aiChatRebuildContext(p *Project) string {
	if p == nil {
		return ""
	}
	start := len(p.AIChat) - 30
	if start < 0 {
		start = 0
	}
	parts := make([]string, 0, 16)
	for _, m := range p.AIChat[start:] {
		if m.Role != "user" {
			continue
		}
		if t := strings.TrimSpace(m.Content); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

var aiChatSendContentRe = regexp.MustCompile(`(?:发送|输出|打印|显示)\s*[「“"]?([^，。,.，；;！!\s」”"]+)`)

func aiInferUartFlowFromChat(p *Project) (AIChatFlow, bool) {
	ctx := aiChatRebuildContext(p)
	low := strings.ToLower(ctx)
	if !aiContainsAny(low, "uart", "串口", "串行") {
		return AIChatFlow{}, false
	}
	// OLED/屏幕 requests are handled by the richer OLED builder/templates.
	if aiContainsAny(low, "oled", "显示屏", "屏幕") {
		return AIChatFlow{}, false
	}
	flow := AIChatFlow{Chip: aiChatRebuildChip(p), Peripheral: "UART"}
	content := ""
	if p != nil {
		for i := len(p.AIChat) - 1; i >= 0; i-- {
			m := &p.AIChat[i]
			if m.Role != "user" {
				continue
			}
			text := strings.TrimSpace(m.Content)
			if strings.HasPrefix(text, "点击：") || strings.HasPrefix(text, "点击:") {
				cand := aiCleanContentCandidate(text)
				clow := strings.ToLower(cand)
				if cand != "" && !aiContainsAny(clow, "stm32", "gd32", "stc", "esp", "uart", "串口", "oled", "屏幕", "lcd", "spi", "i2c", "确认", "取消", "预览", "重建", "工程") {
					content = cand
					break
				}
				continue
			}
			if m := aiChatSendContentRe.FindStringSubmatch(text); len(m) == 2 {
				cand := strings.TrimSpace(strings.Trim(m[1], "`*\"“”'「」"))
				if cand != "" && !aiContainsAny(strings.ToLower(cand), "工程", "项目", "外设", "接口", "内容", "什么") {
					content = cand
					break
				}
			}
		}
	}
	if content == "" {
		content = aiDetectContent(ctx)
	}
	if content == "" {
		content = "Hello"
	}
	flow.Content = content
	return flow, true
}

func aiChatUartReplaceAction(flow AIChatFlow) (aiChatAction, *Project) {
	flowCopy := flow
	built := aiBuildProjectFromFlow(nil, &flowCopy, false)
	return aiChatReplaceActionFromProject(built, "")
}

func aiChatStrongFallbackTemplate(ctx string) *ProjectTemplate {
	tpl := aiChatPickFallbackTemplate(ctx)
	if tpl == nil {
		return nil
	}
	switch tpl.ID {
	case "oled-counter", "uart", "blink", "spi", "i2c", "adc":
		return nil
	}
	return tpl
}

var aiChatTemplateSearchTokens = []string{
	"温湿度", "温度", "湿度", "光照", "气压", "烟雾", "燃气", "土壤", "水位", "水质", "心率", "血氧",
	"称重", "电子秤", "时钟", "万年历", "录音", "超声波", "测距", "舵机", "继电器", "水泵", "风扇",
	"窗帘", "步进电机", "电机", "小车", "红外", "按键", "编码器", "指纹", "门禁", "rfid", "ic卡",
	"电流", "电压", "功率", "示波器", "波形", "信号发生器", "频谱", "傅里叶", "pwm", "adc", "dac",
	"spi", "i2c", "uart", "can", "rs485", "modbus", "蓝牙", "wifi", "lora", "nb-iot", "zigbee",
	"nrf24", "2.4g", "433", "uwb", "gps", "北斗", "充电", "电池", "太阳能", "oled", "lcd", "lvgl",
	"机械臂", "云台", "温控", "液位", "倒车", "防丢", "气象站", "温室", "大棚", "食用菌", "实验室",
	"工业", "物联网", "智能家居",
}

// aiChatSearchTemplateByContext is the last-resort template matcher for
// peripherals that do not have a hand-written rule. It scores template
// metadata against requirement keywords from the conversation.
func aiChatSearchTemplateByContext(ctx string) *ProjectTemplate {
	low := strings.ToLower(ctx)
	if low == "" {
		return nil
	}
	bestID := ""
	bestScore := 0
	for _, token := range aiChatTemplateSearchTokens {
		if !strings.Contains(low, token) {
			continue
		}
		for _, tpl := range ListProjectTemplates() {
			if tpl.ID == "blank" {
				continue
			}
			name := strings.ToLower(tpl.Name)
			desc := strings.ToLower(tpl.Description)
			score := 0
			if strings.Contains(name, token) {
				score += 3
			}
			if strings.Contains(desc, token) {
				score += 1
			}
			if strings.ToLower(tpl.Badge) != "" && strings.Contains(strings.ToLower(tpl.Badge), token) {
				score += 2
			}
			if score > bestScore {
				bestScore = score
				bestID = tpl.ID
			}
		}
	}
	if bestID == "" {
		return nil
	}
	return TemplateByID(bestID)
}

// aiChatGenericRebuildProposalResult builds a deterministic replace_project
// proposal from the transcript for OLED, UART, and template-backed peripherals.
// It always ends at a manual confirmation card; nothing is replaced yet.
func aiChatGenericRebuildProposalResult(p *Project, meta AIChatMeta) (AIChatResult, bool) {
	if p == nil {
		return AIChatResult{}, false
	}
	ctx := aiChatRebuildContext(p)

	// 1) Specialized peripherals/projects with a matching built-in template
	// (DHT11, LoRa, oscilloscope, fire alarm, PWM, servo, etc.). Generic display
	// templates are skipped so the content-aware OLED builder below can run.
	if tpl := aiChatStrongFallbackTemplate(ctx); tpl != nil {
		return aiChatTemplateProposalResult(p, meta, tpl), true
	}

	// 2) OLED custom display content.
	if flow, ok := aiInferOledFlowFromChat(p); ok {
		action, built := aiChatOledReplaceAction(flow)
		if action != nil && built != nil {
			summary := fmt.Sprintf("芯片：%s\n外设：OLED\n接口：%s\n显示内容：%s\n字库：%s\n显示行号：第 %s 行\n%s",
				flow.Chip, flow.Interface, flow.Content, flow.Font, flow.Line, aiProjectPinSummary(built, 12))
			title := "重建工程（" + flow.Chip + " · OLED 显示）"
			reply := fmt.Sprintf("已根据对话整理好完整工程方案：%s + OLED（%s）显示「%s」，%s 字库，第 %s 行。",
				flow.Chip, flow.Interface, flow.Content, flow.Font, flow.Line)
			if res, ok := aiChatReplaceProposalResult(p, meta, title, summary, reply, action); ok {
				return res, true
			}
		}
	}

	// 3) UART / serial output project.
	if flow, ok := aiInferUartFlowFromChat(p); ok {
		action, built := aiChatUartReplaceAction(flow)
		if action != nil && built != nil {
			summary := fmt.Sprintf("芯片：%s\n外设：UART 串口\n输出内容：%s\n%s",
				flow.Chip, flow.Content, aiProjectPinSummary(built, 12))
			title := "重建工程（" + flow.Chip + " · UART 串口输出）"
			reply := fmt.Sprintf("已根据对话整理好完整工程方案：%s + UART 串口，输出「%s」。", flow.Chip, flow.Content)
			if res, ok := aiChatReplaceProposalResult(p, meta, title, summary, reply, action); ok {
				return res, true
			}
		}
	}

	// 4) Any fallback template (LED blink, etc.).
	if tpl := aiChatPickFallbackTemplate(ctx); tpl != nil {
		return aiChatTemplateProposalResult(p, meta, tpl), true
	}
	if tpl := aiChatSearchTemplateByContext(ctx); tpl != nil {
		return aiChatTemplateProposalResult(p, meta, tpl), true
	}
	return AIChatResult{}, false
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

func aiLastActionableAssistantBeforeCurrent(p *Project) *AIChatMessage {
	if p == nil {
		return nil
	}
	for i := len(p.AIChat) - 1; i >= 0; i-- {
		m := &p.AIChat[i]
		if m.Role != "assistant" {
			continue
		}
		if aiAssistantIsFailedReply(m) {
			continue
		}
		return m
	}
	return nil
}

// aiChatAffirmativeRebuildResult intercepts text such as "好" after the model
// asked whether to rebuild, so the user gets a real confirmation card without
// another fragile model round trip (and without losing the request to a 500).
func aiChatAffirmativeRebuildResult(p *Project, text string, meta AIChatMeta) (AIChatResult, bool) {
	if p == nil || !aiIsAffirmativeReply(text) {
		return AIChatResult{}, false
	}
	if flow := p.AIChatFlow; flow != nil && flow.Stage == "confirm" && flow.Pending != nil {
		return AIChatResult{}, false
	}
	// The current user message has already been appended; look at the latest
	// actionable assistant turn, skipping failed HTTP-error notices so a saved
	// project that previously hit HTTP 500 can still recover on "好".
	prev := aiLastActionableAssistantBeforeCurrent(p)
	if !aiAssistantAsksRebuild(prev) {
		return AIChatResult{}, false
	}
	// 2026-12-26: dirty projects must reach the LLM so it produces a real
	// proposal/card (and plain dirty-warning replies get one JSON repair retry).
	// A local deterministic proposal here would skip that repair and show a
	// canned card without calling the model at all.
	if meta.ProjectDirty {
		return AIChatResult{}, false
	}
	return aiChatGenericRebuildProposalResult(p, meta)
}

func aiChatLatestActionableCard(p *Project) (*AIChatMessage, *AIChatCard) {
	msg := aiLastActionableAssistantBeforeCurrent(p)
	if msg == nil {
		return nil, nil
	}
	if msg.Card != nil {
		return msg, msg.Card
	}
	if _, rec := aiNormalizePlainReply(msg.Content); rec != nil {
		return msg, rec
	}
	return msg, nil
}

func aiChatChoiceMatchesLatestCard(p *Project, value string) bool {
	_, card := aiChatLatestActionableCard(p)
	if card == nil {
		return true
	}
	if strings.HasPrefix(value, "__") {
		return false
	}
	for _, opt := range card.Options {
		if opt.Value == value || opt.Label == value {
			return true
		}
	}
	// Cards with a free-input field accept arbitrary text only when there are
	// no fixed options; UI free text normally goes through Send, not Choose.
	return len(card.Options) == 0 && card.AllowInput
}

// aiChatChoiceRebuildResult handles clicks on old/broken rebuild cards whose
// options were parsed from prose bullets: any click on such a card advances to
// the deterministic confirmation proposal instead of sending garbage to the LLM.
func aiChatChoiceRebuildResult(p *Project, value string, meta AIChatMeta) (AIChatResult, bool) {
	if p == nil || strings.HasPrefix(value, "__") {
		return AIChatResult{}, false
	}
	if flow := p.AIChatFlow; flow != nil && flow.Stage == "confirm" && flow.Pending != nil {
		return AIChatResult{}, false
	}
	if value == "重新生成可执行方案" {
		return aiChatGenericRebuildProposalResult(p, meta)
	}
	prev := aiLastActionableAssistantBeforeCurrent(p)
	if !aiAssistantAsksRebuild(prev) {
		return AIChatResult{}, false
	}
	return aiChatGenericRebuildProposalResult(p, meta)
}

// aiChatPreflightSend centralizes local interception shared by the synchronous
// API and the real UI send path. It assumes the user message is already
// appended to p.AIChat.
func aiChatPreflightSend(p *Project, text string, meta AIChatMeta) (AIChatResult, bool) {
	if res, ok := aiChatAffirmativeRebuildResult(p, text, meta); ok {
		return res, true
	}
	if res, handled := AIChatHandlePendingText(p, text, meta); handled {
		return res, true
	}
	return AIChatResult{}, false
}

// aiChatPreflightChoice centralizes manual-confirm, stale-card rejection and
// deterministic recovery shared by AIChatChooseWithLLM and the real UI path.
func aiChatPreflightChoice(p *Project, value string, meta AIChatMeta) (AIChatResult, bool) {
	if res, handled := aiChatHandleSpecialChoice(p, value, meta); handled {
		return res, true
	}
	if !aiChatChoiceMatchesLatestCard(p, value) {
		reply := "这张卡片已过期或选项已失效，请使用最新卡片；本次点击没有发送给 AI，当前工程未改动。"
		res := aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply, NeedsSave: meta.ProjectDirty})
		return res, true
	}
	if res, ok := aiChatChoiceRebuildResult(p, value, meta); ok {
		return res, true
	}
	return AIChatResult{}, false
}
