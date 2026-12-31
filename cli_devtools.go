//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ---- fix: auto-apply existing validation FixActions ----

type cliFixApplied struct {
	Issue     string `json:"issue"`
	Severity  string `json:"severity"`
	Action    string `json:"action"`
	Routine   string `json:"routine,omitempty"`
	Block     string `json:"block,omitempty"`
	BlockType string `json:"blockType,omitempty"`
	Param     string `json:"param,omitempty"`
	Before    string `json:"before,omitempty"`
	After     string `json:"after,omitempty"`
	Deleted   bool   `json:"deleted,omitempty"`
}

type cliFixReport struct {
	OK         bool                `json:"ok"`
	Path       string              `json:"path"`
	Saved      bool                `json:"saved"`
	OutputPath string              `json:"outputPath,omitempty"`
	DryRun     bool                `json:"dryRun,omitempty"`
	FixedCount int                 `json:"fixedCount"`
	Fixes      []cliFixApplied     `json:"fixes"`
	Remaining  cliValidationReport `json:"remaining"`
}

func cliFindFixBlock(p *Project, routineID, blockID string) (*Routine, *Block) {
	if p == nil || strings.TrimSpace(blockID) == "" {
		return nil, nil
	}
	if routineID != "" {
		if r := p.RoutineByID(routineID); r != nil {
			for _, b := range r.Blocks {
				if b != nil && b.ID == blockID {
					return r, b
				}
			}
		}
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b != nil && b.ID == blockID {
				return r, b
			}
		}
	}
	return nil, nil
}

func cliFixActionTarget(p *Project, fx FixAction) (routineID, blockID, blockType, before string, ok bool) {
	r, b := cliFindFixBlock(p, fx.RoutineID, fx.BlockID)
	if r == nil || b == nil {
		return "", "", "", "", false
	}
	if !fx.Delete && strings.TrimSpace(fx.ParamKey) == "" {
		return "", "", "", "", false
	}
	before = ""
	if fx.ParamKey != "" && b.Params != nil {
		before = b.Params[fx.ParamKey]
	}
	return r.ID, b.ID, b.Type, before, true
}

func cliApplyFixAction(p *Project, fx FixAction) bool {
	r, b := cliFindFixBlock(p, fx.RoutineID, fx.BlockID)
	if r == nil || b == nil {
		return false
	}
	if fx.Delete {
		return p.RemoveBlock(r, b.ID)
	}
	if strings.TrimSpace(fx.ParamKey) == "" {
		return false
	}
	if b.Params == nil {
		b.Params = map[string]string{}
	}
	b.Params[fx.ParamKey] = fx.NewValue
	return true
}

func cliAutoFixProject(p *Project, errorsOnly bool) []cliFixApplied {
	applied := []cliFixApplied{}
	blocked := map[string]bool{}
	for iter := 0; iter < 256; iter++ {
		progress := false
		for _, issue := range ValidateProject(p) {
			sev := strings.ToLower(strings.TrimSpace(issue.Severity))
			if sev == "" {
				sev = "warn"
			}
			if errorsOnly && sev != "error" {
				continue
			}
			if len(issue.Fixes) == 0 {
				continue
			}
			for _, fx := range issue.Fixes {
				key := strings.Join([]string{issue.Message, fx.Label, fx.RoutineID, fx.BlockID, fx.ParamKey, fx.NewValue, strconv.FormatBool(fx.Delete)}, "|")
				if blocked[key] {
					continue
				}
				routineID, blockID, blockType, before, ok := cliFixActionTarget(p, fx)
				if !ok || !cliApplyFixAction(p, fx) {
					blocked[key] = true
					continue
				}
				item := cliFixApplied{
					Issue:     issue.Message,
					Severity:  sev,
					Action:    fx.Label,
					Routine:   routineID,
					Block:     blockID,
					BlockType: blockType,
					Deleted:   fx.Delete,
				}
				if fx.Delete {
					item.Before = blockType
					item.After = ""
				} else {
					item.Param = fx.ParamKey
					item.Before = before
					item.After = fx.NewValue
				}
				applied = append(applied, item)
				progress = true
				break
			}
			if progress {
				break
			}
		}
		if !progress {
			break
		}
	}
	return applied
}

func cliRunFix(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"dry-run":     {name: "dry-run"},
		"errors-only": {name: "errors-only"},
		"out":         {name: "out", value: true}, "o": {name: "out", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu fix <工程.tilemcu> [--dry-run] [--errors-only] [--out 输出.tilemcu]")
	}
	if cliMaybeHelp(parsed, "fix", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu fix <工程.tilemcu> [--dry-run] [--errors-only]")
	}
	path := strings.TrimSpace(parsed.positionals[0])
	p, err := cliLoadProject(path)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	absPath := path
	if abs, err := filepath.Abs(path); err == nil {
		absPath = abs
	}
	dryRun := cliBoolFlag(parsed, "dry-run")
	errorsOnly := cliBoolFlag(parsed, "errors-only")
	outPath := strings.TrimSpace(parsed.values["out"])
	fixes := cliAutoFixProject(p, errorsOnly)
	remaining := cliValidateReportFor(p)
	report := cliFixReport{
		OK:         remaining.ErrorCount == 0,
		Path:       absPath,
		DryRun:     dryRun,
		FixedCount: len(fixes),
		Fixes:      fixes,
		Remaining:  remaining,
	}
	if !dryRun && (len(fixes) > 0 || outPath != "") {
		dest, _, err := cliSaveEditedProject(p, absPath, outPath, false)
		if err != nil {
			fmt.Fprintln(stderr, "错误：保存修复后的工程失败："+err.Error())
			return 1
		}
		report.Saved = true
		report.OutputPath = dest
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}
	if dryRun {
		fmt.Fprintf(stdout, "模拟修复：%s\n", absPath)
	} else {
		fmt.Fprintf(stdout, "修复工程：%s\n", absPath)
	}
	if len(fixes) == 0 {
		fmt.Fprintln(stdout, "没有可自动修复的问题。")
	} else {
		for i, fx := range fixes {
			detail := ""
			if fx.Deleted {
				detail = fmt.Sprintf("删除积木 %s（%s）", fx.Block, fx.BlockType)
			} else {
				detail = fmt.Sprintf("积木 %s 参数 %s：%q → %q", fx.Block, fx.Param, fx.Before, fx.After)
			}
			fmt.Fprintf(stdout, "  %d. [%s] %s\n      动作：%s（%s）\n", i+1, strings.ToUpper(fx.Severity), fx.Issue, fx.Action, detail)
		}
	}
	fmt.Fprintf(stdout, "共修复 %d 处；剩余错误 %d，警告 %d。\n", len(fixes), remaining.ErrorCount, remaining.WarningCount)
	if report.Saved {
		fmt.Fprintf(stdout, "已保存：%s\n", report.OutputPath)
	} else if dryRun && len(fixes) > 0 {
		fmt.Fprintln(stdout, "（--dry-run 未保存工程）")
	}
	if report.OK {
		return 0
	}
	return 1
}

// ---- diff: structural project comparison ----

type cliDiffChange struct {
	Kind    string `json:"kind"`
	Scope   string `json:"scope"`
	Routine string `json:"routine,omitempty"`
	Block   string `json:"block,omitempty"`
	Field   string `json:"field,omitempty"`
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
	Message string `json:"message"`
}

type cliDiffReport struct {
	A       string          `json:"a"`
	B       string          `json:"b"`
	Same    bool            `json:"same"`
	Counts  map[string]int  `json:"counts"`
	Changes []cliDiffChange `json:"changes"`
}

func cliDiffQuote(s string) string {
	if s == "" {
		return `""`
	}
	return strconv.Quote(s)
}

func cliDiffStringSlice(v []string) string {
	return strings.Join(v, ", ")
}

func cliDiffAdd(report *cliDiffReport, c cliDiffChange) {
	report.Changes = append(report.Changes, c)
	report.Counts["total"]++
	switch c.Scope {
	case "setting":
		report.Counts["settings"]++
	case "routine":
		report.Counts["routines"]++
	case "block":
		report.Counts["blocks"]++
	case "param":
		report.Counts["params"]++
	case "edge":
		report.Counts["edges"]++
	case "variable":
		report.Counts["variables"]++
	}
}

func cliDiffBlockLabel(b *Block) string {
	if b == nil {
		return ""
	}
	if strings.TrimSpace(b.Label) != "" {
		return b.Label
	}
	return b.Type
}

func cliDiffProject(aPath string, a *Project, bPath string, b *Project) cliDiffReport {
	report := cliDiffReport{
		A:       aPath,
		B:       bPath,
		Counts:  map[string]int{"total": 0, "settings": 0, "routines": 0, "blocks": 0, "params": 0, "edges": 0, "variables": 0},
		Changes: []cliDiffChange{},
	}
	addSetting := func(field, label, before, after string) {
		if before == after {
			return
		}
		cliDiffAdd(&report, cliDiffChange{
			Kind: "setting_changed", Scope: "setting", Field: field, Before: before, After: after,
			Message: fmt.Sprintf("%s：%s → %s", label, cliDiffQuote(before), cliDiffQuote(after)),
		})
	}
	addSetting("name", "工程名称", a.Name, b.Name)
	addSetting("description", "工程说明", a.Description, b.Description)
	addSetting("chip", "芯片", a.Chip, b.Chip)
	addSetting("mainRoutine", "主画布", a.MainRoutine, b.MainRoutine)
	addSetting("targetPlatform", "导出目标", a.Settings.TargetPlatform, b.Settings.TargetPlatform)
	addSetting("toolchain", "工具链", a.Settings.Toolchain, b.Settings.Toolchain)
	addSetting("cStandard", "C 标准", a.Settings.CStandard, b.Settings.CStandard)
	addSetting("optLevel", "优化等级", a.Settings.OptLevel, b.Settings.OptLevel)
	addSetting("floatAbi", "浮点 ABI", a.Settings.FloatABI, b.Settings.FloatABI)
	addSetting("linkerScript", "链接脚本", a.Settings.LinkerScript, b.Settings.LinkerScript)
	addSetting("startupFile", "启动文件", a.Settings.StartupFile, b.Settings.StartupFile)
	addSetting("defines", "宏定义", cliDiffStringSlice(a.Settings.Defines), cliDiffStringSlice(b.Settings.Defines))
	addSetting("includePaths", "头文件路径", cliDiffStringSlice(a.Settings.IncludePaths), cliDiffStringSlice(b.Settings.IncludePaths))
	addSetting("libraries", "库", cliDiffStringSlice(a.Settings.Libraries), cliDiffStringSlice(b.Settings.Libraries))

	routinesA := map[string]*Routine{}
	routinesB := map[string]*Routine{}
	routineIDs := map[string]bool{}
	for _, r := range a.Routines {
		if r != nil {
			routinesA[r.ID] = r
			routineIDs[r.ID] = true
		}
	}
	for _, r := range b.Routines {
		if r != nil {
			routinesB[r.ID] = r
			routineIDs[r.ID] = true
		}
	}
	routineOrder := make([]string, 0, len(routineIDs))
	for id := range routineIDs {
		routineOrder = append(routineOrder, id)
	}
	sort.Strings(routineOrder)
	for _, rid := range routineOrder {
		ra, rb := routinesA[rid], routinesB[rid]
		if ra == nil {
			cliDiffAdd(&report, cliDiffChange{
				Kind: "routine_added", Scope: "routine", Routine: rid,
				After: rb.Name, Message: fmt.Sprintf("新增子程序 %s（%s）", rid, rb.Name),
			})
			continue
		}
		if rb == nil {
			cliDiffAdd(&report, cliDiffChange{
				Kind: "routine_removed", Scope: "routine", Routine: rid,
				Before: ra.Name, Message: fmt.Sprintf("删除子程序 %s（%s）", rid, ra.Name),
			})
			continue
		}
		if ra.Name != rb.Name {
			cliDiffAdd(&report, cliDiffChange{
				Kind: "routine_changed", Scope: "routine", Routine: rid, Field: "name",
				Before: ra.Name, After: rb.Name,
				Message: fmt.Sprintf("子程序 %s 名称：%s → %s", rid, cliDiffQuote(ra.Name), cliDiffQuote(rb.Name)),
			})
		}
		blocksA := map[string]*Block{}
		blocksB := map[string]*Block{}
		blockIDs := map[string]bool{}
		for _, blk := range ra.Blocks {
			if blk != nil {
				blocksA[blk.ID] = blk
				blockIDs[blk.ID] = true
			}
		}
		for _, blk := range rb.Blocks {
			if blk != nil {
				blocksB[blk.ID] = blk
				blockIDs[blk.ID] = true
			}
		}
		blockOrder := make([]string, 0, len(blockIDs))
		for id := range blockIDs {
			blockOrder = append(blockOrder, id)
		}
		sort.Strings(blockOrder)
		for _, bid := range blockOrder {
			ba, bb := blocksA[bid], blocksB[bid]
			if ba == nil {
				cliDiffAdd(&report, cliDiffChange{
					Kind: "block_added", Scope: "block", Routine: rid, Block: bid, After: bb.Type,
					Message: fmt.Sprintf("子程序 %s 新增积木 %s（%s，%s）", rid, bid, cliDiffBlockLabel(bb), bb.Type),
				})
				continue
			}
			if bb == nil {
				cliDiffAdd(&report, cliDiffChange{
					Kind: "block_removed", Scope: "block", Routine: rid, Block: bid, Before: ba.Type,
					Message: fmt.Sprintf("子程序 %s 删除积木 %s（%s，%s）", rid, bid, cliDiffBlockLabel(ba), ba.Type),
				})
				continue
			}
			if ba.Type != bb.Type {
				cliDiffAdd(&report, cliDiffChange{
					Kind: "block_changed", Scope: "block", Routine: rid, Block: bid, Field: "type",
					Before: ba.Type, After: bb.Type,
					Message: fmt.Sprintf("积木 %s 类型：%s → %s", bid, ba.Type, bb.Type),
				})
			}
			if ba.Label != bb.Label {
				cliDiffAdd(&report, cliDiffChange{
					Kind: "block_changed", Scope: "block", Routine: rid, Block: bid, Field: "label",
					Before: ba.Label, After: bb.Label,
					Message: fmt.Sprintf("积木 %s 标签：%s → %s", bid, cliDiffQuote(ba.Label), cliDiffQuote(bb.Label)),
				})
			}
			if ba.Type == bb.Type {
				keys := map[string]bool{}
				for k := range ba.Params {
					keys[k] = true
				}
				for k := range bb.Params {
					keys[k] = true
				}
				keyOrder := make([]string, 0, len(keys))
				for k := range keys {
					keyOrder = append(keyOrder, k)
				}
				sort.Strings(keyOrder)
				for _, k := range keyOrder {
					va, vb := ba.Params[k], bb.Params[k]
					if va == vb {
						continue
					}
					cliDiffAdd(&report, cliDiffChange{
						Kind: "param_changed", Scope: "param", Routine: rid, Block: bid, Field: k,
						Before: va, After: vb,
						Message: fmt.Sprintf("子程序 %s 积木 %s 参数 %s：%s → %s", rid, bid, k, cliDiffQuote(va), cliDiffQuote(vb)),
					})
				}
			}
		}
		edgeKey := func(e Edge) string {
			return e.From + "\x00" + e.FromPort + "\x00" + e.To + "\x00" + e.ToPort
		}
		edgesA := map[string]Edge{}
		edgesB := map[string]Edge{}
		for _, e := range ra.Edges {
			edgesA[edgeKey(e)] = e
		}
		for _, e := range rb.Edges {
			edgesB[edgeKey(e)] = e
		}
		edgeKeys := map[string]bool{}
		for k := range edgesA {
			edgeKeys[k] = true
		}
		for k := range edgesB {
			edgeKeys[k] = true
		}
		edgeOrder := make([]string, 0, len(edgeKeys))
		for k := range edgeKeys {
			edgeOrder = append(edgeOrder, k)
		}
		sort.Strings(edgeOrder)
		for _, k := range edgeOrder {
			ea, oka := edgesA[k]
			eb, okb := edgesB[k]
			ref := func(e Edge) string { return e.From + ":" + e.FromPort + " → " + e.To + ":" + e.ToPort }
			if !oka {
				cliDiffAdd(&report, cliDiffChange{
					Kind: "edge_added", Scope: "edge", Routine: rid, After: ref(eb),
					Message: fmt.Sprintf("子程序 %s 新增连线 %s", rid, ref(eb)),
				})
			} else if !okb {
				cliDiffAdd(&report, cliDiffChange{
					Kind: "edge_removed", Scope: "edge", Routine: rid, Before: ref(ea),
					Message: fmt.Sprintf("子程序 %s 删除连线 %s", rid, ref(ea)),
				})
			}
		}
	}

	varsA := map[string]VarDef{}
	varsB := map[string]VarDef{}
	varNames := map[string]bool{}
	for _, v := range a.Variables {
		varsA[v.Name] = v
		varNames[v.Name] = true
	}
	for _, v := range b.Variables {
		varsB[v.Name] = v
		varNames[v.Name] = true
	}
	varOrder := make([]string, 0, len(varNames))
	for name := range varNames {
		varOrder = append(varOrder, name)
	}
	sort.Strings(varOrder)
	for _, name := range varOrder {
		va, oka := varsA[name]
		vb, okb := varsB[name]
		if !oka {
			cliDiffAdd(&report, cliDiffChange{
				Kind: "variable_added", Scope: "variable", After: name,
				Message: fmt.Sprintf("新增变量 %s（%s，初值 %s）", name, vb.Type, vb.Init),
			})
			continue
		}
		if !okb {
			cliDiffAdd(&report, cliDiffChange{
				Kind: "variable_removed", Scope: "variable", Before: name,
				Message: fmt.Sprintf("删除变量 %s", name),
			})
			continue
		}
		varField := func(field, label, before, after string) {
			if before == after {
				return
			}
			cliDiffAdd(&report, cliDiffChange{
				Kind: "variable_changed", Scope: "variable", Field: field, Before: before, After: after,
				Message: fmt.Sprintf("变量 %s %s：%s → %s", name, label, cliDiffQuote(before), cliDiffQuote(after)),
			})
		}
		varField("type", "类型", va.Type, vb.Type)
		varField("init", "初值", va.Init, vb.Init)
		varField("comment", "注释", va.Comment, vb.Comment)
	}
	report.Same = len(report.Changes) == 0
	return report
}

func cliRunDiff(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"exit-code": {name: "exit-code"},
		"json":      {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu diff <工程A.tilemcu> <工程B.tilemcu> [--exit-code] [--json]")
	}
	if cliMaybeHelp(parsed, "diff", stdout) {
		return 0
	}
	if len(parsed.positionals) != 2 {
		return cliUsageError(stderr, "需要且只能指定两个工程文件", "tilemcu diff <工程A.tilemcu> <工程B.tilemcu> [--exit-code] [--json]")
	}
	pathA, pathB := parsed.positionals[0], parsed.positionals[1]
	a, err := cliLoadProject(pathA)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	b, err := cliLoadProject(pathB)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	absA, absB := pathA, pathB
	if abs, e := filepath.Abs(pathA); e == nil {
		absA = abs
	}
	if abs, e := filepath.Abs(pathB); e == nil {
		absB = abs
	}
	report := cliDiffProject(absA, a, absB, b)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, report)
	} else if report.Same {
		fmt.Fprintf(stdout, "两个工程结构一致：%s ↔ %s\n", absA, absB)
	} else {
		fmt.Fprintf(stdout, "比较：%s ↔ %s\n", absA, absB)
		fmt.Fprintf(stdout, "发现 %d 处差异（设置 %d / 子程序 %d / 积木 %d / 参数 %d / 连线 %d / 变量 %d）：\n",
			report.Counts["total"], report.Counts["settings"], report.Counts["routines"], report.Counts["blocks"],
			report.Counts["params"], report.Counts["edges"], report.Counts["variables"])
		for _, c := range report.Changes {
			fmt.Fprintf(stdout, "  - %s\n", c.Message)
		}
		if cliBoolFlag(parsed, "exit-code") {
			fmt.Fprintln(stdout, "（结构不同，退出码 1）")
		}
	}
	if cliBoolFlag(parsed, "exit-code") && !report.Same {
		return 1
	}
	return 0
}

// ---- run: validate + build + flash (+ optional serial monitor) ----

type cliRunStage struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Skipped bool   `json:"skipped,omitempty"`
	Message string `json:"message,omitempty"`
}

type cliRunReport struct {
	OK         bool                `json:"ok"`
	Project    string              `json:"project"`
	Name       string              `json:"name"`
	Chip       string              `json:"chip"`
	Validation cliValidationReport `json:"validation"`
	Build      *cliBuildReport     `json:"build,omitempty"`
	Flash      *cliFlashReport     `json:"flash,omitempty"`
	Monitor    interface{}         `json:"monitor,omitempty"`
	Stages     []cliRunStage       `json:"stages"`
	Error      string              `json:"error,omitempty"`
}

type cliRunGraph struct {
	Build   func(args []string, stdout, stderr io.Writer) int
	Flash   func(args []string, stdout, stderr io.Writer) int
	Monitor func(args []string, stdout, stderr io.Writer) int
}

var cliRunDefaultGraph = cliRunGraph{
	Build:   cliRunBuild,
	Flash:   cliRunFlash,
	Monitor: cliRunMonitor,
}

func cliRunFirstLine(s string) string {
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func cliRunRun(args []string, stdout, stderr io.Writer) int {
	return cliRunRunWith(args, stdout, stderr, cliRunDefaultGraph)
}

func cliRunRunWith(args []string, stdout, stderr io.Writer, graph cliRunGraph) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"no-flash":    {name: "no-flash"},
		"syntax-only": {name: "syntax-only"},
		"compiler":    {name: "compiler", value: true}, "c": {name: "compiler", value: true},
		"verbose": {name: "verbose"}, "v": {name: "verbose"},
		"tool":             {name: "tool", value: true},
		"port":             {name: "port", value: true},
		"baud":             {name: "baud", value: true},
		"monitor":          {name: "monitor"},
		"monitor-port":     {name: "monitor-port", value: true},
		"monitor-baud":     {name: "monitor-baud", value: true},
		"monitor-encoding": {name: "monitor-encoding", value: true},
		"monitor-output":   {name: "monitor-output", value: true},
		"duration":         {name: "duration", value: true},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu run <工程.tilemcu> [--no-flash] [--syntax-only] [--tool 工具] [--port 串口] [--monitor] [--json]")
	}
	if cliMaybeHelp(parsed, "run", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu run <工程.tilemcu>")
	}
	projectPath := strings.TrimSpace(parsed.positionals[0])
	p, err := cliLoadProject(projectPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	absPath := projectPath
	if abs, e := filepath.Abs(projectPath); e == nil {
		absPath = abs
	}
	jsonMode := cliBoolFlag(parsed, "json")
	report := cliRunReport{
		Project: absPath,
		Name:    p.Name,
		Chip:    p.Chip,
		Stages:  []cliRunStage{},
	}
	validation := cliValidateReportFor(p)
	report.Validation = validation
	if validation.ErrorCount > 0 {
		report.Stages = append(report.Stages, cliRunStage{Name: "validate", OK: false, Message: fmt.Sprintf("发现 %d 个错误", validation.ErrorCount)})
		report.Error = fmt.Sprintf("工程校验未通过（%d 个错误）", validation.ErrorCount)
		if jsonMode {
			cliWriteJSON(stdout, report)
		} else {
			fmt.Fprintf(stderr, "校验未通过：%s（%s），存在 %d 个错误：\n", p.Name, p.Chip, validation.ErrorCount)
			for _, is := range validation.Issues {
				if strings.EqualFold(is.Severity, "error") {
					fmt.Fprintf(stderr, "  [ERROR] %s\n", is.Message)
				}
			}
			fmt.Fprintf(stderr, "提示：可先运行 `tilemcu fix %s` 自动修复，再重新运行。\n", projectPath)
		}
		return 1
	}
	report.Stages = append(report.Stages, cliRunStage{Name: "validate", OK: true})
	if !jsonMode {
		fmt.Fprintf(stdout, "校验通过：%s（%s，%d 个警告）\n", p.Name, p.Chip, validation.WarningCount)
	}

	buildArgs := []string{projectPath}
	if cliBoolFlag(parsed, "syntax-only") {
		buildArgs = append(buildArgs, "--syntax-only")
	}
	if strings.TrimSpace(parsed.values["compiler"]) != "" {
		buildArgs = append(buildArgs, "--compiler", strings.TrimSpace(parsed.values["compiler"]))
	}
	if cliBoolFlag(parsed, "verbose") {
		buildArgs = append(buildArgs, "--verbose")
	}
	if jsonMode {
		buildArgs = append(buildArgs, "--json")
	}
	var buildOut, buildErr bytes.Buffer
	buildCode := graph.Build(buildArgs, &buildOut, &buildErr)
	buildStage := cliRunStage{Name: "build", OK: buildCode == 0}
	if jsonMode {
		raw := bytes.TrimSpace(buildOut.Bytes())
		if len(raw) > 0 {
			var br cliBuildReport
			if err := json.Unmarshal(raw, &br); err == nil {
				report.Build = &br
				if !br.OK {
					buildStage.Message = br.Message
				}
			} else {
				buildStage.Message = cliRunFirstLine(string(buildErr.Bytes()))
				if buildStage.Message == "" {
					buildStage.Message = cliRunFirstLine(string(raw))
				}
			}
		} else {
			buildStage.Message = cliRunFirstLine(string(buildErr.Bytes()))
		}
	} else {
		_, _ = stdout.Write(buildOut.Bytes())
		_, _ = stderr.Write(buildErr.Bytes())
	}
	report.Stages = append(report.Stages, buildStage)
	if buildCode != 0 {
		report.OK = false
		report.Error = buildStage.Message
		if report.Error == "" {
			report.Error = "构建失败"
		}
		if jsonMode {
			cliWriteJSON(stdout, report)
		}
		return 1
	}

	skipFlash := cliBoolFlag(parsed, "no-flash") || cliBoolFlag(parsed, "syntax-only")
	if skipFlash {
		reason := "已指定 --no-flash"
		if cliBoolFlag(parsed, "syntax-only") {
			reason = "语法检查模式跳过烧录"
		}
		report.Stages = append(report.Stages, cliRunStage{Name: "flash", OK: true, Skipped: true, Message: reason})
		if !jsonMode {
			fmt.Fprintf(stdout, "跳过烧录：%s\n", reason)
		}
	} else {
		flashArgs := []string{projectPath}
		if strings.TrimSpace(parsed.values["tool"]) != "" {
			flashArgs = append(flashArgs, "--tool", strings.TrimSpace(parsed.values["tool"]))
		}
		if strings.TrimSpace(parsed.values["port"]) != "" {
			flashArgs = append(flashArgs, "--port", strings.TrimSpace(parsed.values["port"]))
		}
		if strings.TrimSpace(parsed.values["baud"]) != "" {
			flashArgs = append(flashArgs, "--baud", strings.TrimSpace(parsed.values["baud"]))
		}
		if jsonMode {
			flashArgs = append(flashArgs, "--json")
		}
		var fOut, fErr bytes.Buffer
		flashCode := graph.Flash(flashArgs, &fOut, &fErr)
		flashStage := cliRunStage{Name: "flash", OK: flashCode == 0}
		if jsonMode {
			raw := bytes.TrimSpace(fOut.Bytes())
			if len(raw) > 0 {
				var fr cliFlashReport
				if err := json.Unmarshal(raw, &fr); err == nil {
					report.Flash = &fr
					if !fr.OK {
						flashStage.Message = fr.Message
					}
				} else {
					flashStage.Message = cliRunFirstLine(string(fErr.Bytes()))
					if flashStage.Message == "" {
						flashStage.Message = cliRunFirstLine(string(raw))
					}
				}
			} else {
				flashStage.Message = cliRunFirstLine(string(fErr.Bytes()))
			}
		} else {
			_, _ = stdout.Write(fOut.Bytes())
			_, _ = stderr.Write(fErr.Bytes())
		}
		report.Stages = append(report.Stages, flashStage)
		if flashCode != 0 {
			report.OK = false
			report.Error = flashStage.Message
			if report.Error == "" {
				report.Error = "烧录失败"
			}
			if jsonMode {
				cliWriteJSON(stdout, report)
			}
			return 1
		}
	}

	if cliBoolFlag(parsed, "monitor") {
		monArgs := []string{}
		monPort := strings.TrimSpace(parsed.values["monitor-port"])
		if monPort == "" {
			monPort = strings.TrimSpace(parsed.values["port"])
		}
		if monPort != "" {
			monArgs = append(monArgs, "--port", monPort)
		}
		monBaud := strings.TrimSpace(parsed.values["monitor-baud"])
		if monBaud == "" {
			monBaud = "115200"
		}
		monArgs = append(monArgs, "--baud", monBaud)
		if strings.TrimSpace(parsed.values["monitor-encoding"]) != "" {
			monArgs = append(monArgs, "--encoding", strings.TrimSpace(parsed.values["monitor-encoding"]))
		}
		if strings.TrimSpace(parsed.values["monitor-output"]) != "" {
			monArgs = append(monArgs, "--output", strings.TrimSpace(parsed.values["monitor-output"]))
		}
		if strings.TrimSpace(parsed.values["duration"]) != "" {
			monArgs = append(monArgs, "--duration", strings.TrimSpace(parsed.values["duration"]))
		}
		if jsonMode {
			monArgs = append(monArgs, "--json")
			var mOut, mErr bytes.Buffer
			monCode := graph.Monitor(monArgs, &mOut, &mErr)
			monStage := cliRunStage{Name: "monitor", OK: monCode == 0}
			raw := bytes.TrimSpace(mOut.Bytes())
			if len(raw) > 0 {
				var mv interface{}
				if err := json.Unmarshal(raw, &mv); err == nil {
					report.Monitor = mv
				} else if monCode != 0 {
					monStage.Message = cliRunFirstLine(string(mErr.Bytes()))
					if monStage.Message == "" {
						monStage.Message = cliRunFirstLine(string(raw))
					}
				}
			} else if monCode != 0 {
				monStage.Message = cliRunFirstLine(string(mErr.Bytes()))
			}
			report.Stages = append(report.Stages, monStage)
			if monCode != 0 {
				report.Error = monStage.Message
				if report.Error == "" {
					report.Error = "串口监视失败"
				}
				cliWriteJSON(stdout, report)
				return 1
			}
		} else {
			monCode := graph.Monitor(monArgs, stdout, stderr)
			monStage := cliRunStage{Name: "monitor", OK: monCode == 0}
			report.Stages = append(report.Stages, monStage)
			if monCode != 0 {
				report.Error = "串口监视失败"
				return 1
			}
		}
	}

	report.OK = true
	if jsonMode {
		cliWriteJSON(stdout, report)
	}
	return 0
}
