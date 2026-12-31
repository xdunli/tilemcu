package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveAIGenerate calls the configured endpoint for real. It only runs when
// TILEMCU_LIVE_AI=1 is set, so the normal test suite stays offline and fast.
func TestLiveAIGenerate(t *testing.T) {
	if os.Getenv("TILEMCU_LIVE_AI") != "1" {
		t.Skip("set TILEMCU_LIVE_AI=1 to call the configured AI endpoint")
	}
	cfg := LoadAIConfig()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	res, err := GenerateAILayout(ctx, cfg, "STM32F103C8T6",
		"用 PA5 每 500ms 翻转 LED，同时用 Ra-01 LoRa 模块每 2 秒通过 USART1 发送一次状态", NewDemoProject())
	if err != nil {
		t.Fatalf("live AI generate failed: %v", err)
	}
	if res.Project == nil || res.BlockCount < 3 {
		t.Fatalf("unexpected AI layout: %+v", res)
	}
	t.Logf("AI plan=%s blocks=%d edges=%d warnings=%v", res.PlanName, res.BlockCount, res.EdgeCount, res.Warnings)
	gp := GenerateProject(res.Project)
	joined := ""
	for _, f := range gp.Files {
		joined += f.Path + "\n" + f.Content + "\n"
	}
	if !strings.Contains(joined, "PA5") {
		t.Fatalf("generated project from AI layout does not mention PA5")
	}
}
