//go:build !js

package main

import (
	"fmt"
	"io"
	"strings"
)

type cliAuditIssue struct {
	Severity string   `json:"severity"`
	Tag      string   `json:"tag,omitempty"`
	Message  string   `json:"message"`
	Fixes    []string `json:"fixes,omitempty"`
}

type cliAuditReport struct {
	OK              bool                 `json:"ok"`
	File            string               `json:"file"`
	OutputPath      string               `json:"outputPath,omitempty"`
	DryRun          bool                 `json:"dryRun,omitempty"`
	Fixed           bool                 `json:"fixed,omitempty"`
	StructuralFixes int                  `json:"structuralFixes,omitempty"`
	PinFixes        []PinFixApplied      `json:"pinFixes,omitempty"`
	IssueCount      int                  `json:"issueCount"`
	ErrorCount      int                  `json:"errorCount"`
	WarningCount    int                  `json:"warningCount"`
	InfoCount       int                  `json:"infoCount"`
	Issues          []cliAuditIssue      `json:"issues,omitempty"`
	RemainingErrors int                  `json:"remainingErrors,omitempty"`
	RemainingIssues int                  `json:"remainingIssues,omitempty"`
	Validation      *cliValidationReport `json:"validation,omitempty"`
}

func cliAuditIssuesFor(issues []Issue) ([]cliAuditIssue, int, int, int) {
	out := make([]cliAuditIssue, 0, len(issues))
	errs, warns, infos := 0, 0, 0
	for _, is := range issues {
		sev := strings.ToLower(strings.TrimSpace(is.Severity))
		if sev == "" {
			sev = "warn"
		}
		switch sev {
		case "error":
			errs++
		case "info":
			infos++
		default:
			warns++
			if sev != "warn" {
				sev = "warn"
			}
		}
		item := cliAuditIssue{Severity: sev, Tag: is.Tag, Message: is.Message}
		for _, fx := range is.Fixes {
			if strings.TrimSpace(fx.Label) != "" {
				item.Fixes = append(item.Fixes, fx.Label)
			}
		}
		out = append(out, item)
	}
	return out, errs, warns, infos
}

func cliRunAudit(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"fix": {name: "fix"}, "f": {name: "fix"},
		"dry-run": {name: "dry-run"},
		"out":     {name: "out", value: true}, "o": {name: "out", value: true},
		"strict": {name: "strict"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu audit <工程.tilemcu> [--fix] [--dry-run] [--out 输出.tilemcu] [--json]")
	}
	if cliMaybeHelp(parsed, "audit", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu audit <工程.tilemcu> [--fix] [--dry-run] [--out 输出.tilemcu] [--json]")
	}
	projectPath := parsed.positionals[0]
	p, err := cliLoadProject(projectPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	initial := AuditProject(p)
	initialItems, errs, warns, infos := cliAuditIssuesFor(initial)
	report := cliAuditReport{
		OK: errs == 0, File: projectPath, IssueCount: len(initialItems),
		ErrorCount: errs, WarningCount: warns, InfoCount: infos, Issues: initialItems,
	}
	if parsed.set["fix"] {
		work := p
		if parsed.set["dry-run"] {
			work = p.DeepCopy()
		}
		fixRes := AutoFixProjectHealth(work)
		report.Fixed = true
		report.StructuralFixes = fixRes.StructuralFixes
		report.PinFixes = fixRes.PinFixes
		report.RemainingErrors = fixRes.RemainingErrors
		report.RemainingIssues = fixRes.RemainingIssues
		report.DryRun = parsed.set["dry-run"]
		if !parsed.set["dry-run"] && (fixRes.StructuralFixes > 0 || len(fixRes.PinFixes) > 0) {
			dest, rep, saveErr := cliSaveEditedProject(work, projectPath, parsed.values["out"], parsed.set["strict"])
			report.Validation = &rep
			if saveErr != nil {
				fmt.Fprintln(stderr, "错误："+saveErr.Error())
				return 1
			}
			report.OutputPath = dest
		} else {
			validation := cliValidateReportFor(work)
			report.Validation = &validation
		}
		remaining := AuditProject(work)
		remainingItems, rErrs, rWarns, rInfos := cliAuditIssuesFor(remaining)
		report.Issues = remainingItems
		report.IssueCount = len(remainingItems)
		report.ErrorCount = rErrs
		report.WarningCount = rWarns
		report.InfoCount = rInfos
		report.OK = rErrs == 0
		if parsed.set["json"] {
			cliWriteJSON(stdout, report)
			if report.OK {
				return 0
			}
			return 1
		}
		mode := "工程体检修复完成"
		if report.DryRun {
			mode = "模拟工程体检修复"
		}
		fmt.Fprintf(stdout, "%s：结构修复 %d 处，引脚修复 %d 处", mode, report.StructuralFixes, len(report.PinFixes))
		if report.OutputPath != "" {
			fmt.Fprintf(stdout, "，已保存：%s", report.OutputPath)
		} else {
			fmt.Fprint(stdout, "（未保存）")
		}
		fmt.Fprintln(stdout)
		cliPrintAuditIssues(stdout, report.Issues, report.ErrorCount, report.WarningCount, report.InfoCount)
		if report.OK {
			return 0
		}
		return 1
	}
	validation := cliValidateReportFor(p)
	report.Validation = &validation
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}
	cliPrintAuditIssues(stdout, report.Issues, report.ErrorCount, report.WarningCount, report.InfoCount)
	if report.OK {
		return 0
	}
	return 1
}

func cliPrintAuditIssues(w io.Writer, issues []cliAuditIssue, errs, warns, infos int) {
	if len(issues) == 0 {
		fmt.Fprintln(w, "工程体检通过：未发现校验或结构问题。")
		return
	}
	for _, is := range issues {
		tag := ""
		if is.Tag != "" {
			tag = "[" + is.Tag + "] "
		}
		fmt.Fprintf(w, "  [%s] %s%s\n", strings.ToUpper(is.Severity), tag, is.Message)
		if len(is.Fixes) > 0 {
			fmt.Fprintf(w, "       可用修复：%s\n", strings.Join(is.Fixes, "；"))
		}
	}
	fmt.Fprintf(w, "汇总：%d 个问题（错误 %d，警告 %d，提示 %d）\n", len(issues), errs, warns, infos)
	if errs > 0 {
		fmt.Fprintln(w, "提示：运行 `tilemcu audit <工程> --fix` 可自动补齐可处理的初始化/字库/连线/引脚问题。")
	}
}
