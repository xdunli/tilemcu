//go:build !js

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

func cliRunPinout(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"format": {name: "format", value: true}, "f": {name: "format", value: true},
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"json": {name: "json"}, "j": {name: "json"},
		"csv": {name: "csv"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu pinout <工程.tilemcu> [--format md|csv|json] [-o 输出文件]")
	}
	if cliMaybeHelp(parsed, "pinout", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu pinout <工程.tilemcu> [--format md|csv|json] [-o 输出文件]")
	}
	outPath := strings.TrimSpace(parsed.values["out"])
	format := strings.ToLower(strings.TrimSpace(parsed.values["format"]))
	if parsed.set["json"] {
		format = "json"
	} else if parsed.set["csv"] {
		format = "csv"
	}
	if format == "" && outPath != "" {
		switch strings.ToLower(filepath.Ext(outPath)) {
		case ".csv":
			format = "csv"
		case ".json":
			format = "json"
		}
	}
	switch format {
	case "", "md", "markdown":
		format = "md"
	case "csv", "json":
	default:
		return cliUsageError(stderr, "不支持的输出格式："+format, "tilemcu pinout <工程.tilemcu> [--format md|csv|json] [-o 输出文件]")
	}
	p, err := cliLoadProject(parsed.positionals[0])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	report := BuildPinoutReport(p)
	var payload []byte
	switch format {
	case "json":
		payload, err = json.MarshalIndent(report, "", "  ")
		if err == nil {
			payload = append(payload, '\n')
		}
	case "csv":
		payload = []byte(FormatPinoutCSV(report))
	default:
		payload = []byte(BuildPinoutMarkdown(p))
	}
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	if outPath != "" {
		if err := cliWriteFileAtomic(outPath, payload); err != nil {
			fmt.Fprintln(stderr, "写入接线清单失败："+err.Error())
			return 1
		}
		absOut := outPath
		if abs, err := filepath.Abs(outPath); err == nil {
			absOut = abs
		}
		if parsed.set["json"] {
			cliWriteJSON(stdout, map[string]interface{}{
				"ok":            true,
				"output":        absOut,
				"format":        format,
				"usedPins":      report.UsedPinCount,
				"conflictCount": report.ConflictCount,
				"report":        report,
			})
		} else {
			fmt.Fprintf(stdout, "已导出接线清单：%s（%d 个引脚，%d 个冲突，格式 %s）\n", absOut, report.UsedPinCount, report.ConflictCount, format)
		}
		return 0
	}
	if _, err := stdout.Write(payload); err != nil {
		fmt.Fprintln(stderr, "输出失败："+err.Error())
		return 1
	}
	return 0
}
