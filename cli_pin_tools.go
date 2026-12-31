//go:build !js

package main

import (
	"fmt"
	"io"
	"strings"
)

func cliRunRemapPin(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"dry-run": {name: "dry-run"}, "n": {name: "dry-run"},
		"force": {name: "force"}, "f": {name: "force"},
		"strict": {name: "strict"},
		"json":   {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu remap-pin <工程.tilemcu> <旧引脚> <新引脚> [--dry-run] [--out 输出.tilemcu] [--force] [--strict] [--json]")
	}
	if cliMaybeHelp(parsed, "remap-pin", stdout) {
		return 0
	}
	if len(parsed.positionals) != 3 {
		return cliUsageError(stderr, "需要指定工程文件、旧引脚和新引脚", "tilemcu remap-pin <工程.tilemcu> <旧引脚> <新引脚> [--dry-run] [--out 输出.tilemcu] [--force] [--strict] [--json]")
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	from, to := pinNorm(parsed.positionals[1]), pinNorm(parsed.positionals[2])
	dryRun := cliBoolFlag(parsed, "dry-run")
	force := cliBoolFlag(parsed, "force")
	asJSON := cliBoolFlag(parsed, "json")

	res, err := RemapPinInProject(p, from, to)
	if err != nil {
		if asJSON {
			cliWriteJSON(stdout, map[string]interface{}{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(stderr, "错误："+err.Error())
		}
		return 1
	}
	wouldConflict := res.ErrorsAfter > res.ErrorsBefore
	if !dryRun && wouldConflict && !force {
		payload := map[string]interface{}{
			"ok": false, "path": path, "from": from, "to": to,
			"changes": res.Changes, "affected": res.Affected,
			"errorsBefore": res.ErrorsBefore, "errorsAfter": res.ErrorsAfter,
			"issuesAfter": res.IssuesAfter,
			"error":       "迁移会新增引脚冲突；可换一个空闲目标引脚，或加 --force 强制保存",
		}
		if asJSON {
			cliWriteJSON(stdout, payload)
		} else {
			fmt.Fprintf(stderr, "错误：迁移会新增 %d 个引脚冲突，未保存。\n", res.ErrorsAfter-res.ErrorsBefore)
			for _, msg := range res.IssuesAfter {
				fmt.Fprintln(stderr, "  - "+msg)
			}
			fmt.Fprintln(stderr, "可换一个空闲目标引脚，或加 --force 强制保存。")
		}
		return 1
	}
	savedPath := ""
	if !dryRun {
		outPath := strings.TrimSpace(parsed.values["out"])
		dest, _, err := cliSaveEditedProject(p, path, outPath, cliBoolFlag(parsed, "strict"))
		if err != nil {
			if asJSON {
				cliWriteJSON(stdout, map[string]interface{}{"ok": false, "error": err.Error()})
			} else {
				fmt.Fprintln(stderr, "错误："+err.Error())
			}
			return 1
		}
		savedPath = dest
	}
	if asJSON {
		payload := map[string]interface{}{
			"ok": true, "path": path, "from": from, "to": to,
			"dryRun": dryRun, "changes": res.Changes, "affected": res.Affected,
			"errorsBefore": res.ErrorsBefore, "errorsAfter": res.ErrorsAfter,
			"issuesAfter": res.IssuesAfter, "wouldConflict": wouldConflict,
		}
		if savedPath != "" {
			payload["output"] = savedPath
		}
		cliWriteJSON(stdout, payload)
		return 0
	}
	if res.Changes == 0 {
		fmt.Fprintf(stdout, "引脚 %s 在工程中未被使用，没有修改。\n", from)
		return 0
	}
	if dryRun {
		fmt.Fprintf(stdout, "预览：将修改 %d 处 %s → %s（未保存，共 %d 个变更前错误，%d 个变更后错误）\n", res.Changes, from, to, res.ErrorsBefore, res.ErrorsAfter)
	} else {
		fmt.Fprintf(stdout, "已将 %d 处 %s 迁移为 %s，保存到：%s（错误 %d → %d）\n", res.Changes, from, to, savedPath, res.ErrorsBefore, res.ErrorsAfter)
	}
	for _, ch := range res.Affected {
		fmt.Fprintf(stdout, "  [%s] %s · %s：%s → %s\n", ch.Routine, ch.Block, ch.Field, ch.Before, ch.After)
	}
	if wouldConflict {
		fmt.Fprintf(stdout, "注意：迁移后新增了 %d 个引脚冲突，请运行 tilemcu validate 检查。\n", res.ErrorsAfter-res.ErrorsBefore)
	}
	return 0
}

func cliRunTidy(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"dry-run": {name: "dry-run"}, "n": {name: "dry-run"},
		"no-pins":   {name: "no-pins"},
		"no-layout": {name: "no-layout"},
		"strict":    {name: "strict"},
		"json":      {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu tidy <工程.tilemcu> [--no-pins] [--no-layout] [--dry-run] [--out 输出.tilemcu] [--strict] [--json]")
	}
	if cliMaybeHelp(parsed, "tidy", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu tidy <工程.tilemcu> [--no-pins] [--no-layout] [--dry-run] [--out 输出.tilemcu] [--strict] [--json]")
	}
	fixPins := !cliBoolFlag(parsed, "no-pins")
	doLayout := !cliBoolFlag(parsed, "no-layout")
	if !fixPins && !doLayout {
		return cliUsageError(stderr, "--no-pins 和 --no-layout 不能同时使用", "tilemcu tidy <工程.tilemcu> [--no-pins] [--no-layout] [--dry-run] [--out 输出.tilemcu] [--strict] [--json]")
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	dryRun := cliBoolFlag(parsed, "dry-run")
	asJSON := cliBoolFlag(parsed, "json")
	before := cliValidateReportFor(p)
	res := TidyProject(p, fixPins, doLayout)
	savedPath := ""
	if !dryRun {
		outPath := strings.TrimSpace(parsed.values["out"])
		dest, _, err := cliSaveEditedProject(p, path, outPath, cliBoolFlag(parsed, "strict"))
		if err != nil {
			if asJSON {
				cliWriteJSON(stdout, map[string]interface{}{"ok": false, "error": err.Error(), "pinFixes": res.PinFixes, "layoutRoutines": res.LayoutRoutines})
			} else {
				fmt.Fprintln(stderr, "错误："+err.Error())
			}
			return 1
		}
		savedPath = dest
	}
	if asJSON {
		payload := map[string]interface{}{
			"ok": true, "path": path, "dryRun": dryRun,
			"structuralFixes": res.StructuralFixes,
			"pinFixes":        res.PinFixes, "layoutRoutines": res.LayoutRoutines,
			"errorsBefore": before.ErrorCount, "errorsAfter": res.RemainingErrors,
			"remainingIssues": res.RemainingIssues,
		}
		if savedPath != "" {
			payload["output"] = savedPath
		}
		cliWriteJSON(stdout, payload)
		return 0
	}
	prefix := "已整理"
	if dryRun {
		prefix = "预览：将整理"
	}
	fmt.Fprintf(stdout, "%s %d 个画布，修复 %d 项工程问题（流程/初始化 %d 项，引脚冲突 %d 处），错误 %d → %d",
		prefix, len(res.LayoutRoutines), res.StructuralFixes+len(res.PinFixes), res.StructuralFixes, len(res.PinFixes), before.ErrorCount, res.RemainingErrors)
	if savedPath != "" {
		fmt.Fprintf(stdout, "，保存到：%s", savedPath)
	} else {
		fmt.Fprint(stdout, "（未保存）")
	}
	fmt.Fprintln(stdout)
	for _, fx := range res.PinFixes {
		fmt.Fprintf(stdout, "  [%s] %s · %s：%s → %s\n", fx.Routine, fx.Block, fx.Field, fx.Before, fx.After)
	}
	return 0
}
