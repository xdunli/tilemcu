package main

import (
	"strings"
	"testing"
)

func TestFixRealMainSourceKeepsUserLoopOnly(t *testing.T) {
	src := "int main(void)\n{\n    while (1) {\n        OLED_ShowString(0, 0, \"hi\");\n    }\n    return 0;\n}\n"
	out := fixRealMainSource(src, "stm32f1xx_hal.h")
	if strings.Contains(out, "while (1) { }") {
		t.Fatalf("empty while(1) was injected:\n%s", out)
	}
	if strings.Count(out, "while (1)") != 1 {
		t.Fatalf("expected exactly one user while loop, got %d:\n%s", strings.Count(out, "while (1)"), out)
	}
	if !strings.Contains(out, "OLED_ShowString") {
		t.Fatalf("user loop body lost:\n%s", out)
	}
}

func TestRealSDKMainHasNoTrailingEmptyWhile(t *testing.T) {
	p := NewProject("oled_loop_real", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	initB.Params["interface"] = "I2C"
	initB.Params["bus"] = "I2C1"
	initB.Params["address"] = "0x3C"
	initB.Params["driver"] = "SSD1306"
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "123"
	showB.Params["mode"] = "文本"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "1"
	loopB := p.AddBlock(main, "flow.loop", 0, 0)
	loopB.Params["condition"] = "1"
	delayB := p.AddBlock(main, "flow.delay", 0, 0)
	delayB.Params["ms"] = "500"
	p.AddEdge(main, initB.ID, "out", loopB.ID, "in")
	p.AddEdge(main, loopB.ID, "body", showB.ID, "in")
	p.AddEdge(main, showB.ID, "out", delayB.ID, "in")
	p.AutoLayout(main)

	gen := GenerateProjectForTarget(p)
	mainSrc := ""
	for _, f := range gen.Files {
		if f.Path == "Core/Src/main.c" {
			mainSrc = f.Content
		}
	}
	if mainSrc == "" {
		t.Fatalf("Core/Src/main.c missing from generated project")
	}
	if strings.Contains(mainSrc, "while (1) { }") {
		t.Fatalf("generated STM32 main contains trailing empty while(1):\n%s", mainSrc)
	}
	if strings.Count(mainSrc, "while (1)") != 1 {
		t.Fatalf("expected exactly one while(1) (the user's loop), got %d:\n%s", strings.Count(mainSrc, "while (1)"), mainSrc)
	}
	if !strings.Contains(strings.ToLower(mainSrc), "oled_show") {
		t.Fatalf("OLED display code missing from main:\n%s", mainSrc)
	}
}
