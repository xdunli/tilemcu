//go:build !js

package main

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
)

// ---- code: generated code preview / extraction ----

type cliCodeFileInfo struct {
	Path    string `json:"path"`
	Bytes   int    `json:"bytes"`
	Lines   int    `json:"lines"`
	Content string `json:"content,omitempty"`
}

type cliCodeReport struct {
	OK         bool              `json:"ok"`
	Project    string            `json:"project"`
	Name       string            `json:"name"`
	Chip       string            `json:"chip"`
	FileCount  int               `json:"fileCount"`
	TotalBytes int               `json:"totalBytes"`
	Selected   string            `json:"selected,omitempty"`
	Content    string            `json:"content,omitempty"`
	Files      []cliCodeFileInfo `json:"files"`
}

func cliGeneratedCodeFiles(p *Project) ([]cliCodeFileInfo, []string) {
	gp := GenerateProject(p)
	if gp == nil || len(gp.Files) == 0 {
		return nil, nil
	}
	files := make([]cliCodeFileInfo, 0, len(gp.Files))
	paths := make([]string, 0, len(gp.Files))
	for _, f := range gp.Files {
		lineCount := 1
		if f.Content != "" {
			lineCount = strings.Count(f.Content, "\n") + 1
		}
		files = append(files, cliCodeFileInfo{
			Path: f.Path, Bytes: len(f.Content), Lines: lineCount, Content: f.Content,
		})
		paths = append(paths, f.Path)
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, paths
}

func cliPickGeneratedFile(files []cliCodeFileInfo, selector string) (int, error) {
	selector = strings.TrimSpace(strings.ReplaceAll(selector, "\\", "/"))
	if selector == "" {
		for i, f := range files {
			p := strings.ToLower(strings.ReplaceAll(f.Path, "\\", "/"))
			if p == "core/src/main.c" || p == "src/main.c" {
				return i, nil
			}
		}
		for i, f := range files {
			if strings.EqualFold(filepath.Base(f.Path), "main.c") {
				return i, nil
			}
		}
		for i, f := range files {
			if strings.EqualFold(filepath.Ext(f.Path), ".c") {
				return i, nil
			}
		}
		if len(files) > 0 {
			return 0, nil
		}
		return -1, fmt.Errorf("没有生成任何源文件")
	}
	sel := strings.ToLower(selector)
	exact := []int{}
	suffix := []int{}
	base := []int{}
	for i, f := range files {
		p := strings.ToLower(strings.ReplaceAll(f.Path, "\\", "/"))
		switch {
		case p == sel:
			exact = append(exact, i)
		case strings.HasSuffix(p, "/"+sel):
			suffix = append(suffix, i)
		case strings.EqualFold(filepath.Base(f.Path), selector):
			base = append(base, i)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = suffix
	}
	if len(pick) == 0 {
		pick = base
	}
	if len(pick) == 0 {
		return -1, fmt.Errorf("生成文件中找不到 %q；可用 --list 查看文件列表", selector)
	}
	if len(pick) > 1 {
		names := make([]string, 0, len(pick))
		for _, i := range pick {
			names = append(names, files[i].Path)
		}
		return -1, fmt.Errorf("文件 %q 匹配到多个结果：%s；请写出完整相对路径", selector, strings.Join(names, ", "))
	}
	return pick[0], nil
}

func cliRunCode(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"file": {name: "file", value: true}, "f": {name: "file", value: true},
		"list": {name: "list"}, "l": {name: "list"},
		"all": {name: "all"}, "a": {name: "all"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu code <工程.tilemcu> [--file 文件] [--list] [--all] [--json]")
	}
	if cliMaybeHelp(parsed, "code", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu code <工程.tilemcu> [--file 文件] [--list] [--all] [--json]")
	}
	projectPath := parsed.positionals[0]
	p, err := cliLoadProject(projectPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	files, _ := cliGeneratedCodeFiles(p)
	if len(files) == 0 {
		fmt.Fprintln(stderr, "错误：工程没有生成任何文件")
		return 1
	}
	report := cliCodeReport{OK: true, Project: projectPath, Name: p.Name, Chip: p.Chip, FileCount: len(files)}
	for i := range files {
		report.TotalBytes += files[i].Bytes
	}
	listOnly := parsed.set["list"] && !parsed.set["all"] && strings.TrimSpace(parsed.values["file"]) == ""
	showAll := parsed.set["all"]
	if showAll || listOnly {
		report.Files = make([]cliCodeFileInfo, len(files))
		for i, f := range files {
			if showAll {
				if parsed.set["json"] {
					report.Files[i] = f
				} else {
					meta := f
					meta.Content = ""
					report.Files[i] = meta
				}
			} else {
				meta := f
				meta.Content = ""
				report.Files[i] = meta
			}
		}
		if parsed.set["json"] {
			cliWriteJSON(stdout, report)
			return 0
		}
		if listOnly {
			tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "文件\t行数\t字节")
			for _, f := range files {
				fmt.Fprintf(tw, "%s\t%d\t%d\n", f.Path, f.Lines, f.Bytes)
			}
			_ = tw.Flush()
			fmt.Fprintf(stdout, "共 %d 个文件，%d 字节（工程：%s，%s）\n", len(files), report.TotalBytes, p.Name, p.Chip)
			return 0
		}
		for i, f := range files {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			fmt.Fprintf(stdout, "===== %s =====\n%s", f.Path, f.Content)
			if !strings.HasSuffix(f.Content, "\n") {
				fmt.Fprintln(stdout)
			}
		}
		return 0
	}

	selector := strings.TrimSpace(parsed.values["file"])
	idx, err := cliPickGeneratedFile(files, selector)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	selected := files[idx]
	report.Selected = selected.Path
	report.Content = selected.Content
	report.FileCount = len(files)
	report.Files = make([]cliCodeFileInfo, len(files))
	for i, f := range files {
		meta := f
		meta.Content = ""
		report.Files[i] = meta
	}
	if parsed.set["json"] {
		// Keep full content for the selected file in Content, omit duplicate
		// per-file content to keep automation output compact.
		cliWriteJSON(stdout, report)
		return 0
	}
	fmt.Fprint(stdout, selected.Content)
	if !strings.HasSuffix(selected.Content, "\n") {
		fmt.Fprintln(stdout)
	}
	return 0
}

// ---- search: search blocks / business code / sources from CLI ----

type cliSearchHit struct {
	Kind        string `json:"kind"`
	KindLabel   string `json:"kindLabel"`
	RoutineID   string `json:"routineId,omitempty"`
	RoutineName string `json:"routineName,omitempty"`
	BlockID     string `json:"blockId,omitempty"`
	BlockLabel  string `json:"blockLabel,omitempty"`
	ParamKey    string `json:"paramKey,omitempty"`
	File        string `json:"file,omitempty"`
	Line        int    `json:"line"`
	Column      int    `json:"column"`
	Preview     string `json:"preview"`
}

type cliSearchReport struct {
	OK        bool           `json:"ok"`
	Project   string         `json:"project"`
	Query     string         `json:"query"`
	Count     int            `json:"count"`
	Truncated bool           `json:"truncated,omitempty"`
	Hits      []cliSearchHit `json:"hits"`
}

func cliRunSearch(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"case": {name: "case"}, "c": {name: "case"},
		"no-blocks": {name: "no-blocks"}, "no-routines": {name: "no-routines"}, "no-code": {name: "no-code"}, "no-sources": {name: "no-sources"},
		"limit": {name: "limit", value: true},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu search <工程.tilemcu> <关键词...> [--case] [--no-blocks] [--no-code] [--no-sources] [--limit N] [--json]")
	}
	if cliMaybeHelp(parsed, "search", stdout) {
		return 0
	}
	if len(parsed.positionals) < 2 {
		return cliUsageError(stderr, "需要指定工程文件和搜索关键词", "tilemcu search <工程.tilemcu> <关键词...> [--json]")
	}
	projectPath := parsed.positionals[0]
	query := strings.TrimSpace(strings.Join(parsed.positionals[1:], " "))
	if query == "" {
		return cliUsageError(stderr, "搜索关键词不能为空", "tilemcu search <工程.tilemcu> <关键词...>")
	}
	p, err := cliLoadProject(projectPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	opts := DefaultSearchOptions()
	opts.MatchCase = parsed.set["case"]
	opts.IncludeRoutines = !parsed.set["no-routines"]
	opts.IncludeBlocks = !parsed.set["no-blocks"]
	opts.IncludeBusiness = !parsed.set["no-code"]
	opts.IncludeSources = !parsed.set["no-sources"]
	hits, truncated := SearchProject(p, query, opts)
	limit := 0
	if raw := strings.TrimSpace(parsed.values["limit"]); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return cliUsageError(stderr, "--limit 需要正整数", "tilemcu search <工程.tilemcu> <关键词...> [--limit N]")
		}
		limit = n
		if len(hits) > limit {
			hits = hits[:limit]
			truncated = true
		}
	}
	report := cliSearchReport{OK: true, Project: projectPath, Query: query, Count: len(hits), Truncated: truncated, Hits: make([]cliSearchHit, 0, len(hits))}
	for _, h := range hits {
		report.Hits = append(report.Hits, cliSearchHit{
			Kind: h.Kind, KindLabel: h.KindLabel(), RoutineID: h.RoutineID, RoutineName: h.RoutineName,
			BlockID: h.BlockID, BlockLabel: h.BlockLabel, ParamKey: h.ParamKey, File: h.File,
			Line: h.Line, Column: h.Column, Preview: h.Preview,
		})
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		return 0
	}
	if len(report.Hits) == 0 {
		fmt.Fprintf(stdout, "未找到匹配 %q 的内容\n", query)
		return 0
	}
	for i, h := range report.Hits {
		loc := h.File
		if h.RoutineName != "" {
			loc = "画布 " + h.RoutineName
			if h.BlockID != "" {
				loc += " / " + h.BlockID
			}
		}
		if h.Kind == "business" || h.Kind == "source" {
			loc = fmt.Sprintf("%s:%d:%d", h.File, h.Line, h.Column)
		} else if h.Kind == "source.path" {
			loc = h.File
		}
		fmt.Fprintf(stdout, "%3d. [%s] %s  %s\n", i+1, h.KindLabel, loc, h.Preview)
	}
	fmt.Fprintf(stdout, "\n共 %d 条匹配", report.Count)
	if report.Truncated {
		fmt.Fprint(stdout, "（结果已截断）")
	}
	fmt.Fprintln(stdout)
	return 0
}

// ---- replace: project-wide text replacement with scope control ----

type cliReplaceReport struct {
	OK          bool                 `json:"ok"`
	File        string               `json:"file"`
	OutputPath  string               `json:"outputPath,omitempty"`
	DryRun      bool                 `json:"dryRun,omitempty"`
	Query       string               `json:"query"`
	Replacement string               `json:"replacement"`
	Total       int                  `json:"total"`
	Routines    int                  `json:"routines"`
	Blocks      int                  `json:"blocks"`
	Code        int                  `json:"code"`
	Sources     int                  `json:"sources"`
	Validation  *cliValidationReport `json:"validation,omitempty"`
}

func cliRunReplace(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"case": {name: "case"}, "c": {name: "case"},
		"blocks": {name: "blocks"}, "routines": {name: "routines"}, "code": {name: "code"}, "sources": {name: "sources"},
		"dry-run": {name: "dry-run"}, "strict": {name: "strict"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu replace <工程.tilemcu> <查找文本> <替换文本> [--out 输出.tilemcu] [--dry-run] [--json]")
	}
	if cliMaybeHelp(parsed, "replace", stdout) {
		return 0
	}
	if len(parsed.positionals) != 3 {
		return cliUsageError(stderr, "需要指定工程文件、查找文本和替换文本", "tilemcu replace <工程.tilemcu> <查找文本> <替换文本> [--out 输出.tilemcu]")
	}
	projectPath, query, replacement := parsed.positionals[0], parsed.positionals[1], parsed.positionals[2]
	if strings.TrimSpace(query) == "" {
		return cliUsageError(stderr, "查找文本不能为空", "tilemcu replace <工程.tilemcu> <查找文本> <替换文本>")
	}
	p, err := cliLoadProject(projectPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	opts := SearchOptions{MatchCase: parsed.set["case"]}
	if parsed.set["blocks"] || parsed.set["routines"] || parsed.set["code"] || parsed.set["sources"] {
		opts.IncludeRoutines = parsed.set["routines"]
		opts.IncludeBlocks = parsed.set["blocks"]
		opts.IncludeBusiness = parsed.set["code"]
		opts.IncludeSources = parsed.set["sources"]
	} else {
		opts = SearchOptions{MatchCase: parsed.set["case"], IncludeRoutines: true, IncludeBlocks: true, IncludeBusiness: true, IncludeSources: true}
	}
	changed := ReplaceAllInProject(p, query, replacement, opts)
	report := cliReplaceReport{
		OK: true, File: projectPath, DryRun: parsed.set["dry-run"], Query: query, Replacement: replacement,
		Total: changed.Total, Routines: changed.Routines, Blocks: changed.Blocks, Code: changed.Code, Sources: changed.Source,
	}
	validation := cliValidateReportFor(p)
	report.Validation = &validation
	if !report.DryRun && report.Total > 0 {
		dest, rep, saveErr := cliSaveEditedProject(p, projectPath, parsed.values["out"], parsed.set["strict"])
		report.Validation = &rep
		if saveErr != nil {
			fmt.Fprintln(stderr, "错误："+saveErr.Error())
			return 1
		}
		report.OutputPath = dest
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		return 0
	}
	if report.DryRun {
		fmt.Fprintf(stdout, "模拟替换 %q → %q：共 %d 处（子程序 %d / 积木 %d / 业务代码 %d / 源码 %d），未保存\n",
			query, replacement, report.Total, report.Routines, report.Blocks, report.Code, report.Sources)
		return 0
	}
	if report.Total == 0 {
		fmt.Fprintf(stdout, "没有找到 %q，工程未改动：%s\n", query, projectPath)
		return 0
	}
	fmt.Fprintf(stdout, "替换完成 %q → %q：共 %d 处（子程序 %d / 积木 %d / 业务代码 %d / 源码 %d）\n",
		query, replacement, report.Total, report.Routines, report.Blocks, report.Code, report.Sources)
	if report.OutputPath != "" {
		fmt.Fprintf(stdout, "已保存：%s\n", report.OutputPath)
	}
	return 0
}

// ---- rename-var: project-wide variable rename ----

type cliRenameVarReport struct {
	OK         bool                 `json:"ok"`
	File       string               `json:"file"`
	OutputPath string               `json:"outputPath,omitempty"`
	DryRun     bool                 `json:"dryRun,omitempty"`
	Old        string               `json:"old"`
	New        string               `json:"new"`
	Variables  int                  `json:"variables"`
	Params     int                  `json:"params"`
	Code       int                  `json:"code"`
	Sources    int                  `json:"sources"`
	Total      int                  `json:"total"`
	Validation *cliValidationReport `json:"validation,omitempty"`
}

// cliCountVariableRenameRefs uses the same reference rules as the variable
// panel rename so CLI statistics match what gets updated.
func cliCountVariableRenameRefs(p *Project, oldName string) (vars, params, code, sources int) {
	if p == nil || oldName == "" {
		return
	}
	probe := oldName + "__cli_probe__"
	for _, v := range p.Variables {
		if v.Name == oldName {
			vars++
		}
		if _, n := replaceCIdentTokens(v.Init, oldName, probe); n > 0 {
			vars += n
		}
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Params == nil {
				continue
			}
			for k, v := range b.Params {
				if !variableRenameParamMayHoldReference(b.Type, k, v, oldName) {
					continue
				}
				if _, n := replaceCIdentTokens(v, oldName, probe); n > 0 {
					params += n
				}
			}
		}
	}
	if _, n := replaceCIdentTokens(p.BusinessCode, oldName, probe); n > 0 {
		code += n
	}
	for _, content := range p.ExtraSources {
		if _, n := replaceCIdentTokens(content, oldName, probe); n > 0 {
			sources += n
		}
	}
	return
}

func cliRunRenameVar(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"sources": {name: "sources"},
		"dry-run": {name: "dry-run"}, "strict": {name: "strict"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu rename-var <工程.tilemcu> <旧变量名> <新变量名> [--sources] [--out 输出.tilemcu] [--json]")
	}
	if cliMaybeHelp(parsed, "rename-var", stdout) {
		return 0
	}
	if len(parsed.positionals) != 3 {
		return cliUsageError(stderr, "需要指定工程文件、旧变量名和新变量名", "tilemcu rename-var <工程.tilemcu> <旧变量名> <新变量名>")
	}
	projectPath, oldName, newName := parsed.positionals[0], strings.TrimSpace(parsed.positionals[1]), strings.TrimSpace(parsed.positionals[2])
	if oldName == "" || newName == "" {
		return cliUsageError(stderr, "旧变量名和新变量名都不能为空", "tilemcu rename-var <工程.tilemcu> <旧变量名> <新变量名>")
	}
	if oldName == newName {
		fmt.Fprintln(stderr, "错误：新变量名与原变量名相同")
		return 1
	}
	p, err := cliLoadProject(projectPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	if err := validateProjectVariableRename(p, oldName, newName); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	vars, params, code, sources := cliCountVariableRenameRefs(p, oldName)
	if _, err := renameProjectVariable(p, oldName, newName); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	if parsed.set["sources"] {
		for path, content := range p.ImportedFiles {
			if next, n := replaceCIdentTokens(content, oldName, newName); n > 0 {
				p.ImportedFiles[path] = next
				sources += n
			}
		}
	}
	total := vars + params + code + sources
	report := cliRenameVarReport{
		OK: true, File: projectPath, DryRun: parsed.set["dry-run"],
		Old: oldName, New: newName, Variables: vars, Params: params,
		Code: code, Sources: sources, Total: total,
	}
	validation := cliValidateReportFor(p)
	report.Validation = &validation
	if !report.DryRun {
		dest, rep, saveErr := cliSaveEditedProject(p, projectPath, parsed.values["out"], parsed.set["strict"])
		report.Validation = &rep
		if saveErr != nil {
			fmt.Fprintln(stderr, "错误："+saveErr.Error())
			return 1
		}
		report.OutputPath = dest
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		return 0
	}
	prefix := "变量重命名完成"
	if report.DryRun {
		prefix = "模拟变量重命名"
	}
	fmt.Fprintf(stdout, "%s %s → %s：声明/初值 %d 处，积木参数 %d 处，业务代码 %d 处，源码 %d 处，共 %d 处\n",
		prefix, oldName, newName, vars, params, code, sources, total)
	if report.DryRun {
		fmt.Fprintln(stdout, "未保存工程（去掉 --dry-run 应用修改）")
	} else if report.OutputPath != "" {
		fmt.Fprintf(stdout, "已保存：%s\n", report.OutputPath)
	}
	return 0
}
