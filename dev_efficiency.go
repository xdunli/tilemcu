package main

import (
	"fmt"
	"strings"
	"time"
)

// compileAIFixPrompt builds a compact, self-contained repair request for the
// conversational AI assistant. The prompt carries the compiler diagnostics and
// the TileMCU block mapping so the model can locate the faulty blocks without
// the user having to copy error logs by hand.
func compileAIFixPrompt(p *Project, res *CompileResult) string {
	if res == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("当前工程编译没有通过，请分析下面的编译诊断并直接修复 TileMCU 工程。\n")
	b.WriteString("要求：先定位根因，再做最小必要修改；保持现有功能、芯片型号和已分配引脚不变；修复后检查代码生成与引脚冲突。\n\n")
	if p != nil {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = "未命名工程"
		}
		tool := strings.TrimSpace(p.Settings.Toolchain)
		b.WriteString("工程：" + name + "\n")
		b.WriteString("芯片：" + strings.TrimSpace(p.Chip) + "\n")
		if tool != "" {
			b.WriteString("工具链：" + tool + "\n")
		}
	}
	if strings.TrimSpace(res.Compiler) != "" || strings.TrimSpace(res.Toolchain) != "" {
		b.WriteString("编译器：" + strings.TrimSpace(res.Compiler))
		if strings.TrimSpace(res.Toolchain) != "" {
			b.WriteString(" / " + strings.TrimSpace(res.Toolchain))
		}
		b.WriteString("\n")
	}
	b.WriteString(fmt.Sprintf("结果：%d 个错误，%d 个警告\n", res.Errors, res.Warnings))
	if msg := strings.TrimSpace(res.Message); msg != "" {
		b.WriteString("摘要：" + truncateRunes(msg, 500) + "\n")
	}

	// List errors first, then warnings; cap the list so the prompt stays within
	// a reasonable context budget even for a broken generated project.
	diagnostics := make([]CompileDiagnostic, 0, len(res.Diagnostics))
	for _, d := range res.Diagnostics {
		if strings.EqualFold(d.Severity, "error") {
			diagnostics = append(diagnostics, d)
		}
	}
	for _, d := range res.Diagnostics {
		if !strings.EqualFold(d.Severity, "error") {
			diagnostics = append(diagnostics, d)
		}
	}
	const maxDiagnostics = 16
	if len(diagnostics) > 0 {
		b.WriteString("\n诊断：\n")
		for i, d := range diagnostics {
			if i >= maxDiagnostics {
				b.WriteString(fmt.Sprintf("… 其余 %d 条已省略\n", len(diagnostics)-maxDiagnostics))
				break
			}
			sev := "提示"
			switch strings.ToLower(strings.TrimSpace(d.Severity)) {
			case "error":
				sev = "错误"
			case "warning":
				sev = "警告"
			}
			loc := strings.TrimSpace(d.File)
			if loc == "" {
				loc = "未知位置"
			}
			if d.Line > 0 {
				loc += fmt.Sprintf(":%d", d.Line)
				if d.Column > 0 {
					loc += fmt.Sprintf(":%d", d.Column)
				}
			}
			fmt.Fprintf(&b, "%d. [%s] %s %s", i+1, sev, loc, truncateRunes(strings.TrimSpace(d.Message), 600))
			if d.Mapped {
				target := "积木「" + strings.TrimSpace(d.BlockLabel) + "」"
				if strings.TrimSpace(d.RoutineName) != "" {
					target += "（子程序：" + strings.TrimSpace(d.RoutineName) + "）"
				}
				b.WriteString(" → " + target)
			}
			b.WriteString("\n")
		}
	} else if tail := strings.TrimSpace(res.Output); tail != "" {
		b.WriteString("\n编译器输出（末尾）：\n" + truncateTailRunes(tail, 1600) + "\n")
	}
	b.WriteString("\n请直接给出并应用修复。")
	return b.String()
}

// compileDiagnosticsText renders all compiler diagnostics into a compact
// plain-text block for pasting into an issue, chat or AI prompt.
func compileDiagnosticsText(res *CompileResult) string {
	if res == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "编译结果：%d 个错误，%d 个警告", res.Errors, res.Warnings)
	if strings.TrimSpace(res.Compiler) != "" {
		b.WriteString(" · " + strings.TrimSpace(res.Compiler))
	}
	b.WriteString("\n")
	for _, d := range res.Diagnostics {
		sev := "提示"
		switch strings.ToLower(strings.TrimSpace(d.Severity)) {
		case "error":
			sev = "错误"
		case "warning":
			sev = "警告"
		}
		loc := strings.TrimSpace(d.File)
		if loc == "" {
			loc = "未知位置"
		}
		if d.Line > 0 {
			loc += fmt.Sprintf(":%d", d.Line)
			if d.Column > 0 {
				loc += fmt.Sprintf(":%d", d.Column)
			}
		}
		fmt.Fprintf(&b, "[%s] %s %s", sev, loc, strings.TrimSpace(d.Message))
		if d.Mapped {
			target := strings.TrimSpace(d.BlockLabel)
			if strings.TrimSpace(d.RoutineName) != "" {
				target = strings.TrimSpace(d.RoutineName) + " / " + target
			}
			if target != "" {
				b.WriteString("（" + target + "）")
			}
		}
		b.WriteString("\n")
	}
	if len(res.Diagnostics) == 0 && strings.TrimSpace(res.Message) != "" {
		b.WriteString(strings.TrimSpace(res.Message) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return string(r[:1])
	}
	return string(r[:max-1]) + "…"
}

func truncateTailRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return "…" + string(r[len(r)-max+1:])
}

// pipelineFlashPlan decides whether "compile and flash" can start flashing
// immediately after a successful build. Tools other than esptool address the
// debug probe directly; esptool additionally needs a serial port, which is
// auto-filled only when exactly one port is present.
func pipelineFlashPlan(tools []FlashTool, preferredPort string, detectedPorts []string) (auto bool, port string) {
	if len(tools) == 0 {
		return false, strings.TrimSpace(preferredPort)
	}
	port = strings.TrimSpace(preferredPort)
	if tools[0].ID != "esptool" {
		return true, port
	}
	if port == "" && len(detectedPorts) == 1 {
		port = strings.TrimSpace(detectedPorts[0])
	}
	if port == "" {
		return false, ""
	}
	return true, port
}

// compileResultHasFirmware reports whether a compile result contains at least
// one flashable artifact on disk.
func compileResultHasFirmware(res *CompileResult) bool {
	if res == nil || !res.OK {
		return false
	}
	for _, art := range res.Firmware {
		if strings.TrimSpace(art.Path) != "" {
			return true
		}
	}
	return false
}

func serialLogExportName(now time.Time) string {
	if now.IsZero() {
		now = time.Now()
	}
	return "serial-" + now.Format("20060102-150405") + ".log"
}

// serialLogExportContent adds a short header with the connection context so a
// saved log can still be understood after the serial monitor is closed.
func serialLogExportContent(port string, baud string, connected bool, data string) string {
	var b strings.Builder
	b.WriteString("# TileMCU 串口日志\n")
	if strings.TrimSpace(port) != "" {
		b.WriteString("# 串口：" + strings.TrimSpace(port))
		if strings.TrimSpace(baud) != "" {
			b.WriteString(" @ " + strings.TrimSpace(baud))
		}
		b.WriteString("\n")
	}
	if connected {
		b.WriteString("# 状态：保存时仍连接\n")
	} else {
		b.WriteString("# 状态：未连接\n")
	}
	b.WriteString("\n")
	b.WriteString(data)
	if data != "" && !strings.HasSuffix(data, "\n") {
		b.WriteString("\n")
	}
	return b.String()
}
