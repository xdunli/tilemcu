//go:build !js

package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// cliRunJLC 提供不依赖外部 EDA 命令行工具的离线分析入口：
//
//	tilemcu eda analyze <EDA工程文件夹> [--target 目标芯片] [--out 报告.md] [--json]
//	tilemcu jlc analyze <EDA工程文件夹> ...（兼容别名）
//
// 自动识别嘉立创EDA专业版 .eprj3、标准版 JSON 与 KiCad .kicad_sch 工程；只读取工程文件、生成硬件资源规划与跨平台迁移报告，不修改原工程。
func cliRunJLC(args []string, stdout, stderr io.Writer) int {
	usage := "tilemcu eda analyze <工程文件夹> [--target 芯片] [--out 报告.md] [--json]"
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	if sub == "help" || sub == "--help" || sub == "-h" || sub == "-help" {
		fmt.Fprintln(stdout, usage)
		fmt.Fprintln(stdout, "")
		fmt.Fprintln(stdout, "读取嘉立创EDA专业版 .eprj3、标准版 JSON 原理图或 KiCad .kicad_sch 工程，输出引脚复用、时钟树、DMA/中断、RTOS 任务以及跨平台换型分析。")
		fmt.Fprintln(stdout, "不调用外部 EDA 命令行工具，不修改原理图与工程文件。")
		return 0
	}
	if sub != "analyze" && sub != "plan" && sub != "report" {
		return cliUsageError(stderr, "未知子命令："+args[0], usage)
	}
	parsed, err := parseCLIArgs(args[1:], map[string]cliFlagSpec{
		"target": {name: "target", value: true},
		"chip":   {name: "target", value: true},
		"out":    {name: "out", value: true},
		"o":      {name: "out", value: true},
		"json":   {name: "json"},
		"j":      {name: "json"},
		"help":   {name: "help"},
		"h":      {name: "help"},
	})
	if err != nil {
		return cliUsageError(stderr, err.Error(), usage)
	}
	if parsed.set["help"] {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if len(parsed.positionals) == 0 {
		return cliUsageError(stderr, "缺少 EDA 工程文件夹", usage)
	}
	folder := parsed.positionals[0]
	doc, proj, _, err := LoadEDAProjectFromFolder(folder)
	if err != nil {
		fmt.Fprintf(stderr, "分析失败：%v\n", err)
		return 1
	}
	target := strings.TrimSpace(parsed.values["target"])
	if target == "" {
		target = strings.ToUpper(strings.TrimSpace(proj.Chip))
	}
	plan := BuildJLCHardwarePlan(doc, proj)
	migration := AnalyzeJLCHardwareMigration(plan, target)
	report := RenderJLCHardwareReport(plan, migration)

	if parsed.set["json"] {
		payload := struct {
			OK        bool                  `json:"ok"`
			Project   map[string]any        `json:"project"`
			Plan      *JLCHardwarePlan      `json:"plan"`
			Migration *JLCHardwareMigration `json:"migration"`
			Report    string                `json:"report"`
		}{
			OK: true,
			Project: map[string]any{
				"name": doc.Name, "format": doc.Format, "mcuRef": doc.MCURef,
				"chip": doc.MCUChip, "sheets": doc.Sheets, "pcbCount": doc.PCBCount,
				"components": len(doc.Components), "nets": len(doc.Nets),
			},
			Plan: plan, Migration: migration, Report: report,
		}
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "生成 JSON 失败：%v\n", err)
			return 1
		}
		if out := strings.TrimSpace(parsed.values["out"]); out != "" {
			if dir := filepath.Dir(out); dir != "" && dir != "." {
				_ = os.MkdirAll(dir, 0o755)
			}
			if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
				fmt.Fprintf(stderr, "写入报告失败：%v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "JSON 报告已写入：%s\n", out)
			return 0
		}
		fmt.Fprintln(stdout, string(data))
		return 0
	}

	if out := strings.TrimSpace(parsed.values["out"]); out != "" {
		if dir := filepath.Dir(out); dir != "" && dir != "." {
			_ = os.MkdirAll(dir, 0o755)
		}
		if err := os.WriteFile(out, []byte(report), 0o644); err != nil {
			fmt.Fprintf(stderr, "写入报告失败：%v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "迁移报告已写入：%s\n", out)
		return 0
	}
	fmt.Fprint(stdout, report)
	return 0
}
