package main

import (
	"strings"
	"testing"
)

func TestESP8266AlarmTemplateUsesUARTModule(t *testing.T) {
	tpl := TemplateByID("pro-iot-smoke-alarm-esp8266")
	if tpl == nil {
		t.Fatal("ESP8266 alarm template metadata missing")
	}
	p := tpl.Build()
	if p == nil {
		t.Fatal("template build returned nil")
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("main chip = %q, want STM32F103C8T6 (ESP8266 should stay a UART module)", p.Chip)
	}
	var hasESPInit, hasATJoin, hasTCPSend bool
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b == nil {
				continue
			}
			if b.Type == "component.init" && b.Params["component"] == "esp8266" && b.Params["model"] == "ESP-01S" && b.Params["bus"] == "USART2" {
				hasESPInit = true
			}
			if b.Type == "at.wifi_join" && b.Params["instance"] == "USART2" {
				hasATJoin = true
			}
			if b.Type == "at.tcp_send" && b.Params["instance"] == "USART2" {
				hasTCPSend = true
			}
		}
	}
	if !hasESPInit || !hasATJoin || !hasTCPSend {
		t.Fatalf("ESP8266 UART AT blocks incomplete: init=%v join=%v tcpSend=%v", hasESPInit, hasATJoin, hasTCPSend)
	}
	gen := GenerateProjectForTargetPreview(p)
	if gen == nil {
		t.Fatal("generated project nil")
	}
	var mainC string
	for _, f := range gen.Files {
		if strings.HasSuffix(f.Path, "main.c") {
			mainC = f.Content
			break
		}
	}
	if mainC == "" {
		t.Fatal("main.c not generated")
	}
	for _, want := range []string{
		`bsp_uart_init("USART2", 115200, "PA2", "PA3")`,
		`bsp_component_init_model(1, "ESP-01S"`,
		`bsp_at_wifi_join("USART2"`,
		`bsp_at_tcp_connect("USART2"`,
		`bsp_at_tcp_send("USART2"`,
	} {
		if !strings.Contains(mainC, want) {
			t.Fatalf("generated main.c missing %q (ESP-01S AT module wiring/payload)", want)
		}
	}
	for _, w := range gen.Warnings {
		if strings.Contains(w, "未知积木") || strings.Contains(w, "无法解析") {
			t.Fatalf("unexpected template warning: %s", w)
		}
	}
}

func TestESP8266FallbackPicksCombinedTemplateNotFireAlarm(t *testing.T) {
	p := screenshotFireAlarmHistoryProject()
	ctx := aiChatRecentUserContext(p) + "\n留空，保持串口输出内容即可"
	tpl := aiChatPickFallbackTemplate(ctx)
	if tpl == nil || tpl.ID != "pro-iot-smoke-alarm-esp8266" {
		id := ""
		if tpl != nil {
			id = tpl.ID
		}
		t.Fatalf("fallback template = %q, want pro-iot-smoke-alarm-esp8266 (must keep ESP8266 as AT module)", id)
	}
	built := tpl.Build()
	if built == nil || built.Chip != "STM32F103C8T6" {
		t.Fatalf("combined fallback must stay on STM32 main chip with ESP8266 as AT module: %+v", built)
	}
}

func TestAIChatPromptDocumentsESP8266DualRole(t *testing.T) {
	s := lazyChunkString(lazyAssetKindAIPrompts, "ai_chat_system")
	for _, want := range []string{
		"ESP8266 双角色",
		"UART AT 指令通信的 WiFi 模组",
		"ESP-01S",
		"USART2",
		"不能删除 ESP8266 模组或改成纯串口打印",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("ai_chat_system prompt missing %q", want)
		}
	}
}
