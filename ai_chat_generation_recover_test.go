package main

import (
	"context"
	"strings"
	"testing"
)

func screenshotFireAlarmHistoryProject() *Project {
	p := NewProject("fire-alarm-chat", "STM32F103C8T6")
	p.AIChat = []AIChatMessage{
		{Role: "user", Content: "系统以 STM32F103 为主控，MQ-2 采集烟雾/可燃气体浓度，DHT11 采温湿度并对 MQ-2 做温度补偿；PIR 检测人员状态；OLED 显示浓度、阈值、人员状态、温湿度及联网状态；按键可设置轻度/重度报警阈值并支持本地消音确认；超阈值按等级触发蜂鸣器/警鸣器与灯光，并通过 ESP8266 将报警数据及状态上传，同时接收远程阈值修改/消音指令，实现物联网双向交互"},
		{Role: "assistant", Content: "我来帮你搭建这个完整的物联网烟雾报警系统。先确认几个关键信息", Kind: "card", Card: &AIChatCard{
			Title: "ESP8266型号", Prompt: "ESP8266 无线模组具体用哪个型号？",
			Options: []AIChatOption{
				{Label: "ESP-01S", Value: "ESP-01S"}, {Label: "ESP-01", Value: "ESP-01"},
				{Label: "ESP-01M", Value: "ESP-01M"}, {Label: "ESP-01F", Value: "ESP-01F"},
			},
			AllowInput: true,
		}},
	}
	return p
}

func TestAIChatRetriesPlainGenerationPromiseIntoProposal(t *testing.T) {
	p := screenshotFireAlarmHistoryProject()
	plain := `{"reply":"好的，OLED 显示内容留空，报警数据通过串口输出即可。我现在直接生成完整工程"}`
	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		if call == 1 {
			return plain
		}
		last := lastChatUser(messages)
		if !strings.Contains(last, "proposal") || !strings.Contains(last, "完整 blocks") || !strings.Contains(last, "直接生成") {
			t.Fatalf("retry instruction must explicitly demand the missing proposal payload: %s", last)
		}
		return `{"reply":"已准备好智能防火报警系统完整工程方案，请点击确认替换当前工程。","proposal":{"title":"重建工程：智能防火报警系统","summary":"STM32F103C8T6 烟雾温度报警与串口输出","confirmLabel":"确认替换","actions":[{"type":"replace_project","name":"fire_alarm","chip":"STM32F103C8T6","blocks":[{"type":"gpio.init","label":"报警 LED","params":{"pin":"PC13","mode":"推挽输出"}}]}]}}`
	}}
	res := AIChatSendWithLLM(context.Background(), p, "留空，保持串口输出内容即可", testAICfg(), AIChatMeta{}, script.fn)
	if script.calls != 2 {
		t.Fatalf("plain generation promise should trigger exactly one JSON retry, calls=%d", script.calls)
	}
	if res.Card == nil || len(res.Card.Options) == 0 || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("expected confirmation card after retry, got reply=%q card=%+v", res.Reply, res.Card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil || p.AIChatFlow.Pending.Kind != "llm_actions" {
		t.Fatalf("generated proposal was not stored as pending op: %+v", p.AIChatFlow)
	}
	last := p.AIChat[len(p.AIChat)-1]
	if last.Kind != "card" || last.Card == nil {
		t.Fatalf("assistant message must persist the generated card, got %+v", last)
	}
}

func TestAIChatPlainGenerationPromiseNeverEndsWithoutActionablePayload(t *testing.T) {
	p := screenshotFireAlarmHistoryProject()
	plain := `{"reply":"好的，OLED 显示内容留空，报警数据通过串口输出即可。我现在直接生成完整工程"}`
	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		return plain
	}}
	res := AIChatSendWithLLM(context.Background(), p, "留空，保持串口输出内容即可", testAICfg(), AIChatMeta{}, script.fn)
	if script.calls < 2 {
		t.Fatalf("promise-only reply must be retried, calls=%d", script.calls)
	}
	if res.Card == nil || len(res.Card.Options) == 0 || res.Card.Options[0].Value != "__confirm__" {
		t.Fatalf("promise-only reply must fall back to actionable confirmation/proposal, got reply=%q card=%+v", res.Reply, res.Card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("fallback proposal should be stored for confirmation: %+v", p.AIChatFlow)
	}
	if strings.Contains(res.Reply, "我现在直接生成完整工程") {
		t.Fatalf("raw promise text must not be shown as the final dead-end reply: %q", res.Reply)
	}
}

func TestAIProjectGenerationClaimDetection(t *testing.T) {
	for _, s := range []string{
		"好的，OLED 显示内容留空，报警数据通过串口输出即可。我现在直接生成完整工程",
		"已为你生成工程，请查收",
		"现在开始生成完整工程",
	} {
		if !aiReplyClaimsProjectGeneration(s) {
			t.Fatalf("expected generation claim detection for %q", s)
		}
	}
	for _, s := range []string{
		"请描述你想要的工程功能",
		"当前工程使用 STM32F103C8T6，OLED 接 I2C1",
	} {
		if aiReplyClaimsProjectGeneration(s) {
			t.Fatalf("false positive generation claim for %q", s)
		}
	}
}
