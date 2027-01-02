//go:build !js

package app

import (
	"fmt"
	"io"
	"strings"
)

type cliReviewFixReport struct {
	Changed   bool     `json:"changed"`
	AppliedN  int      `json:"appliedCount"`
	Applied   []string `json:"applied,omitempty"`
	Skipped   []string `json:"skipped,omitempty"`
	Output    string   `json:"outputPath,omitempty"`
	Remaining int      `json:"remainingIssues"`
}

type cliReviewPayload struct {
	OK   bool                 `json:"ok"`
	File string               `json:"file"`
	Report *HardwareReviewReport `json:"report"`
	Fix  *cliReviewFixReport  `json:"fix,omitempty"`
}

func cliRunReview(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"fix": {name: "fix"}, "f": {name: "fix"},
		"json": {name: "json"}, "j": {name: "json"},
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"strict": {name: "strict"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu review <工程.tilemcu> [--fix] [--out 输出.tilemcu] [--json] [--strict]")
	}
	if cliMaybeHelp(parsed, "review", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu review <工程.tilemcu> [--fix] [--out 输出.tilemcu] [--json] [--strict]")
	}
	path := parsed.positionals[0]
	p, err := cliLoadProject(path)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	report := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	var fixRep *cliReviewFixReport
	if parsed.set["fix"] {
		res := ApplyHardwareReviewFixes(p)
		report = res.Report
		fixRep = &cliReviewFixReport{Changed: res.Changed, AppliedN: res.AppliedN, Applied: res.Applied, Skipped: res.Skipped, Remaining: len(res.Report.Findings)}
		if res.Changed {
			dest, _, saveErr := cliSaveEditedProject(p, path, parsed.values["out"], parsed.set["strict"])
			if saveErr != nil {
				fmt.Fprintln(stderr, "错误："+saveErr.Error())
				return 1
			}
			fixRep.Output = dest
		}
	}
	ok := report != nil && report.Summary.Errors == 0
	if parsed.set["json"] {
		cliWriteJSON(stdout, cliReviewPayload{OK: ok, File: path, Report: report, Fix: fixRep})
	} else {
		fmt.Fprint(stdout, RenderHardwareReviewMarkdown(report))
		if fixRep != nil {
			fmt.Fprintf(stdout, "\n自动修复：应用 %d 项", fixRep.AppliedN)
			if fixRep.Output != "" {
				fmt.Fprintf(stdout, "，已保存：%s", fixRep.Output)
			}
			fmt.Fprintln(stdout)
			for _, a := range fixRep.Applied {
				fmt.Fprintln(stdout, "  ✓ "+a)
			}
			for _, s := range fixRep.Skipped {
				fmt.Fprintln(stdout, "  - 跳过："+s)
			}
		}
	}
	if ok {
		return 0
	}
	return 1
}

func cliRunECO(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"to": {name: "to", value: true}, "t": {name: "to", value: true},
		"apply": {name: "apply"},
		"json":  {name: "json"}, "j": {name: "json"},
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"strict": {name: "strict"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu eco <工程.tilemcu> --to <目标芯片> [--apply] [--out 输出.tilemcu] [--json] [--strict]")
	}
	if cliMaybeHelp(parsed, "eco", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu eco <工程.tilemcu> --to <目标芯片> [--apply] [--out 输出.tilemcu] [--json] [--strict]")
	}
	target := strings.TrimSpace(parsed.values["to"])
	if target == "" {
		return cliUsageError(stderr, "缺少 --to <目标芯片>", "tilemcu eco <工程.tilemcu> --to <目标芯片> [--apply] [--out 输出.tilemcu] [--json] [--strict]")
	}
	path := parsed.positionals[0]
	p, err := cliLoadProject(path)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	plan, next, err := PlanHardwareECO(p, target)
	if err != nil {
		if parsed.set["json"] {
			cliWriteJSON(stdout, map[string]any{"ok": false, "file": path, "error": err.Error()})
		} else {
			fmt.Fprintln(stderr, "错误："+err.Error())
		}
		return 1
	}
	outputPath := ""
	if parsed.set["apply"] {
		if !plan.Compatible {
			if parsed.set["json"] {
				cliWriteJSON(stdout, map[string]any{"ok": false, "file": path, "plan": plan})
			} else {
				fmt.Fprint(stdout, RenderHardwareECOMarkdown(plan))
				fmt.Fprintln(stderr, "错误：换型预检未通过，未应用改版。")
			}
			return 1
		}
		dest, _, saveErr := cliSaveEditedProject(next, path, parsed.values["out"], parsed.set["strict"])
		if saveErr != nil {
			fmt.Fprintln(stderr, "错误："+saveErr.Error())
			return 1
		}
		outputPath = dest
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, map[string]any{"ok": plan.Compatible, "file": path, "applied": parsed.set["apply"], "outputPath": outputPath, "plan": plan})
	} else {
		fmt.Fprint(stdout, RenderHardwareECOMarkdown(plan))
		if outputPath != "" {
			fmt.Fprintf(stdout, "\n已应用改版并保存：%s\n", outputPath)
		}
	}
	if !plan.Compatible {
		return 1
	}
	return 0
}
