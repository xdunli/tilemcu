//go:build !js || ai_worker

package main

import (
	"fmt"
	"strings"
)

// aiChatCompletionIsDeadEnd reports whether the model returned nothing that
// can move the conversation forward (for example a bare "好的。" after the user
// clicked a card). Such replies must be retried and, if they persist, replaced
// with a deterministic local proposal instead of leaving the UI stuck.
func aiChatCompletionIsDeadEnd(raw string) bool {
	resp, err := aiParseChatResponse(raw)
	if err != nil {
		return aiReplyIsBareAck(raw) || aiReplyIsNonActionableAck(raw)
	}
	if resp == nil {
		return aiReplyIsBareAck(raw) || aiReplyIsNonActionableAck(raw)
	}
	if resp.Card != nil || resp.Proposal != nil || len(resp.Actions) > 0 {
		return false
	}
	return aiReplyIsBareAck(resp.Reply) || aiReplyIsBareAck(raw) ||
		aiReplyIsNonActionableAck(resp.Reply) || aiReplyIsNonActionableAck(raw) ||
		aiReplyClaimsProjectGeneration(resp.Reply) || aiReplyClaimsProjectGeneration(raw)
}

func aiChatRecentUserContext(p *Project) string {
	if p == nil {
		return ""
	}
	var parts []string
	start := len(p.AIChat) - 16
	if start < 0 {
		start = 0
	}
	for _, m := range p.AIChat[start:] {
		if m.Role == "user" {
			parts = append(parts, strings.TrimSpace(m.Content))
		}
	}
	return strings.Join(parts, "\n")
}

// aiChatPickFallbackTemplate matches the conversation requirements to a real,
// compilable built-in template. It is a deterministic safety net for when the
// remote model returns a non-actionable acknowledgment.
func aiChatPickFallbackTemplate(text string) *ProjectTemplate {
	low := strings.ToLower(text)
	type rule struct {
		keys []string
		id   string
	}
	hasAny := func(keys ...string) bool {
		for _, k := range keys {
			if strings.Contains(low, k) {
				return true
			}
		}
		return false
	}
	// ESP8266 作为 STM32 主控的 UART AT WiFi 模组 + 烟雾/报警组合需求，
	// 必须命中带 ESP-01S AT 积木的组合模板，不能被普通 fire-alarm 抢先匹配。
	if hasAny("esp8266", "esp-01", "esp01", "wifi", "联网") &&
		hasAny("烟雾", "smoke", "mq-2", "mq2", "火灾", "防火", "fire", "报警", "alarm") {
		if tpl := TemplateByID("pro-iot-smoke-alarm-esp8266"); tpl != nil {
			return tpl
		}
	}
	rules := []rule{
		{[]string{"示波器", "oscilloscope", "波形采集", "波形显示", "fft", "频谱"}, "oscilloscope-oled"},
		{[]string{"功耗仪", "功率计", "电能", "功率因数", "powermeter", "power meter"}, "power-meter"},
		{[]string{"傅里叶", "fourier", "谐波合成"}, "fourier-synthesis"},
		{[]string{"波形发生器", "信号发生器", "正弦波", "余弦波", "三角波", "锯齿波", "方波", "dds"}, "waveform-generator"},
		{[]string{"动态pwm", "pwm调频", "pwm调宽", "调频调光"}, "pwm-dynamic"},
		{[]string{"防火", "火灾", "烟雾", "fire", "smoke", "报警系统"}, "fire-alarm"},
		{[]string{"温湿度", "dht11", "dht22", "am2302"}, "dht11-oled"},
		{[]string{"超声波", "测距", "hc-sr04", "ultrasonic"}, "ultrasonic-oled"},
		{[]string{"舵机", "servo", "sg90"}, "servo-sweep"},
		{[]string{"继电器", "relay"}, "relay-timer"},
		{[]string{"mpu6050", "imu", "姿态", "陀螺仪", "加速度"}, "imu-monitor"},
		{[]string{"esp8266", "wifi", "无线热点", "tcp", "at指令", "at 指令"}, "esp8266-at-wifi"},
		{[]string{"呼吸灯", "pwm", "调光"}, "pwm-breathing"},
		{[]string{"土壤", "灌溉", "浇水", "soil"}, "smart-irrigation"},
		{[]string{"多路", "多实例", "两个dht", "双dht", "max6675", "共享spi"}, "multi-sensor-spi"},
		{[]string{"lora", "ra-01", "cad", "无线唤醒"}, "lora-cad-wakeup"},
		{[]string{"oled", "显示屏", "屏幕", "显示"}, "oled-counter"},
		{[]string{"uart", "串口"}, "uart"},
		{[]string{"adc", "采样"}, "adc"},
		{[]string{"spi"}, "spi"},
		{[]string{"i2c"}, "i2c"},
		{[]string{"led", "闪灯", "闪烁", "gpio"}, "blink"},
	}
	for _, r := range rules {
		for _, k := range r.keys {
			if strings.Contains(low, k) {
				if tpl := TemplateByID(r.id); tpl != nil {
					return tpl
				}
			}
		}
	}
	return nil
}

func aiChatTemplateReplaceAction(tpl *ProjectTemplate) (aiChatAction, *Project) {
	if tpl == nil || tpl.Build == nil {
		return nil, nil
	}
	built := tpl.Build()
	if built == nil || built.Main() == nil {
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
	action := aiChatAction{
		"type":        "replace_project",
		"name":        built.Name,
		"description": tpl.Description,
		"chip":        built.Chip,
		"blocks":      blocks,
		"edges":       edges,
	}
	return action, built
}

func aiChatTemplateProposalResult(p *Project, meta AIChatMeta, tpl *ProjectTemplate) AIChatResult {
	if tpl == nil {
		return aiChatFinalize(p, "没有找到匹配的预设工程模板，请换一种描述再试。", nil, "text", AIChatResult{})
	}
	action, built := aiChatTemplateReplaceAction(tpl)
	if action == nil || built == nil {
		if isBrowserRuntime() && !lazyStringChunkLoaded(lazyAssetKindProjectTemplates) {
			requestLazyAsset(lazyAssetKindProjectTemplates, nil)
			return aiChatFinalize(p, "预设模板资源正在加载，请稍后重试。", nil, "text", AIChatResult{})
		}
		return aiChatFinalize(p, "预设模板构建失败，请选择其他模板。", nil, "text", AIChatResult{})
	}
	summary := fmt.Sprintf("模板：%s\n芯片：%s\n积木：%d 个\n%s\n%s", tpl.Name, built.Chip, len(built.Main().Blocks), tpl.Description, aiProjectPinSummary(built, 16))
	prop := &aiChatProposal{
		Title:        "确认重建工程：" + tpl.Name,
		Summary:      summary,
		ConfirmLabel: "确认替换",
		Actions:      []aiChatAction{action},
	}
	op, card := aiBuildPendingProposal(p, prop, meta)
	reply := fmt.Sprintf("已根据你的选择生成「%s」完整积木方案（%s，%d 个积木）。请点击下方「确认替换」按钮替换当前工程；确认后即可在画布中查看、编辑并导出代码。", tpl.Name, built.Chip, len(built.Main().Blocks))
	if op != nil {
		reply += "\n\n待确认操作：" + op.Title
	}
	res := AIChatResult{Summary: firstLine(reply), NeedsSave: meta.ProjectDirty}
	r := aiChatFinalize(p, reply, card, "", res)
	return r
}

// aiChatLocalFallbackResult turns a dead-end LLM reply into either a concrete
// template proposal (matched from the conversation) or a clickable template
// picker card, so the conversation never stops at a bare "好的。" or a text-only
// unsaved-warning reply.
func aiChatLocalFallbackResult(p *Project, meta AIChatMeta, raw string) (AIChatResult, bool) {
	if p == nil {
		return AIChatResult{}, false
	}
	if flow := p.AIChatFlow; flow != nil && flow.Stage == "confirm" && flow.Pending != nil {
		card := aiReconfirmCard(flow.Pending)
		reply := "请继续点击下方确认卡片上的按钮，直接文字确认不会执行高危操作。"
		return aiChatFinalize(p, reply, card, "confirm", AIChatResult{Reply: reply, Card: card, NeedsSave: meta.ProjectDirty}), true
	}
	ctx := aiChatRecentUserContext(p)
	if res, ok := aiChatGenericRebuildProposalResult(p, meta); ok {
		return res, true
	}
	if tpl := aiChatPickFallbackTemplate(ctx); tpl != nil {
		return aiChatTemplateProposalResult(p, meta, tpl), true
	}
	if !templateCatalogAvailable() {
		if isBrowserRuntime() {
			requestLazyAsset(lazyAssetKindProjectTemplates, nil)
		}
		reply := "预设模板目录正在加载，请稍后重试。"
		return aiChatFinalize(p, reply, nil, "text", AIChatResult{Reply: reply, NeedsSave: meta.ProjectDirty}), true
	}
	lastUser := ""
	lastAssistantHadCard := false
	for i := len(p.AIChat) - 1; i >= 0; i-- {
		m := p.AIChat[i]
		if lastUser == "" && m.Role == "user" {
			lastUser = strings.TrimSpace(m.Content)
		}
		if m.Role == "assistant" {
			lastAssistantHadCard = m.Card != nil
			break
		}
	}
	needsRecovery := strings.HasPrefix(lastUser, "点击：") || lastAssistantHadCard ||
		strings.Contains(raw, "未保存") || aiReplyClaimsPendingConfirmation(raw) ||
		aiReplyClaimsProjectGeneration(raw) || aiReplyIsNonActionableAck(raw)
	if !needsRecovery {
		return AIChatResult{}, false
	}
	opts := []AIChatOption{{Label: "重新生成可执行方案", Value: "重新生成可执行方案", Description: "让 AI 重新返回带 card / proposal 的合法 JSON 方案"}}
	for _, item := range []struct {
		id, label, desc string
	}{
		{"fire-alarm", "智能防火报警系统", "MQ-2 烟雾 + DHT11 温度 + OLED + 蜂鸣器联动报警"},
		{"dht11-oled", "温湿度 OLED 显示", "DHT11 采集温湿度并在 SSD1306 OLED 显示"},
		{"ultrasonic-oled", "超声波测距显示", "HC-SR04 测距 + OLED 显示"},
		{"esp8266-at-wifi", "ESP8266 AT 联网", "USART1 AT 指令连接 WiFi 与 TCP"},
		{"lora", "LoRa 点对点收发", "Ra-01 + 串口调试"},
		{"blink", "LED 闪烁入门", "GPIO + 循环 + 延时"},
	} {
		if TemplateByID(item.id) == nil {
			continue
		}
		opts = append(opts, AIChatOption{Label: item.label, Value: "__template__:" + item.id, Description: item.desc})
	}
	card := &AIChatCard{
		Title:       "方案缺少可执行卡片",
		Prompt:      "上一条 AI 回复只给了文字（例如“好的。”或未保存提醒），没有返回可执行的 card / proposal，所以当前工程没有改动、也没有可点击的确认按钮。点击「重新生成可执行方案」让 AI 重试，或直接选择一个预设模板生成完整积木工程。",
		Options:     opts,
		AllowInput:  true,
		Placeholder: "输入更具体的功能、芯片或外设需求",
	}
	reply := "上一条回复没有返回可执行方案，已为你生成重试与预设模板选项；当前工程未被修改。"
	if meta.ProjectDirty {
		reply += "\n\n⚠ 当前工程有未保存修改，建议先保存再继续（不影响重新生成方案）。"
	}
	return aiChatFinalize(p, reply, card, "card", AIChatResult{Reply: reply, Card: card, NeedsSave: meta.ProjectDirty}), true
}
