//go:build !js

package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"tilemcu/internal/cli"
)

// The desktop build exposes a script-friendly CLI for the same project model,
// code generator, exporter and build sandbox that back the GUI. CLI commands
// never mutate the user's source files or export folders except for the
// explicit destination chosen by the caller.

type cliFlagSpec struct {
	name  string
	value bool
}

// needsCLIConsole reports whether args are a CLI/headless invocation that needs
// stdio attached to the parent terminal on Windows (as opposed to a GUI launch
// or opening a project/file from Explorer). Keep this in sync with the dispatch
// in runCLIWithIO.
func needsCLIConsole(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "-gen-lora-pingpong", "-gen-radio-pingpong":
		return true
	}
	if hasHeadlessFlag(args) {
		return true
	}
	cmd := strings.ToLower(strings.TrimSpace(args[0]))
	if cmd == "serve" || cmd == "web" {
		return true
	}
	if st, err := os.Stat(args[0]); err == nil && st != nil {
		return false
	}
	pathLike := strings.ContainsAny(args[0], `/\`) || isTileProjectFile(args[0]) ||
		isImportableSourceFile(args[0]) || strings.HasSuffix(strings.ToLower(args[0]), ".json")
	if pathLike && !strings.HasPrefix(args[0], "-") {
		return false
	}
	return true
}

func runCLI(args []string) int {
	return runCLIWithIO(args, os.Stdout, os.Stderr)
}

// runCLIWithIO returns -1 when args should be handled by the GUI or the
// legacy headless flag parser, otherwise it returns the process exit code.
func runCLIWithIO(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return -1
	}
	// Keep `--headless` / `--web` / `--serve` handled by runHeadless so all
	// existing launch scripts keep working exactly as before.
	if hasHeadlessFlag(args) {
		return -1
	}
	cmd := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch cmd {
	case "help", "--help", "-help", "-h", "/?":
		return cliRunHelp(rest, stdout, stderr)
	case "version", "--version", "-version":
		return cliRunVersion(rest, stdout, stderr)
	case "templates", "template", "list", "ls":
		return cliRunTemplates(rest, stdout, stderr)
	case "blocks":
		return cliRunBlocks(rest, stdout, stderr)
	case "block", "get-block":
		return cliRunBlock(rest, stdout, stderr)
	case "components":
		return cliRunComponents(rest, stdout, stderr)
	case "component":
		return cliRunComponent(rest, stdout, stderr)
	case "modules":
		return cliRunModules(rest, stdout, stderr)
	case "module":
		return cliRunModule(rest, stdout, stderr)
	case "parts":
		return cliRunParts(rest, stdout, stderr)
	case "chips":
		return cliRunChips(rest, stdout, stderr)
	case "chip":
		return cliRunChip(rest, stdout, stderr)
	case "cards":
		return cliRunCards(rest, stdout, stderr)
	case "targets":
		return cliRunTargets(rest, stdout, stderr)
	case "manifest", "schema":
		return cliRunManifest(rest, stdout, stderr)
	case "init":
		return cliRunInit(rest, stdout, stderr)
	case "inspect", "describe":
		return cliRunInspect(rest, stdout, stderr)
	case "endpoints":
		return cliRunEndpoints(rest, stdout, stderr)
	case "edges":
		return cliRunEdges(rest, stdout, stderr)
	case "add-block":
		return cliRunAddBlock(rest, stdout, stderr)
	case "update-block", "set-block":
		return cliRunUpdateBlock(rest, stdout, stderr)
	case "remove-block", "delete-block":
		return cliRunRemoveBlock(rest, stdout, stderr)
	case "connect":
		return cliRunConnect(rest, stdout, stderr)
	case "disconnect":
		return cliRunDisconnect(rest, stdout, stderr)
	case "add-routine":
		return cliRunAddRoutine(rest, stdout, stderr)
	case "remove-routine":
		return cliRunRemoveRoutine(rest, stdout, stderr)
	case "vars":
		return cliRunVars(rest, stdout, stderr)
	case "add-var":
		return cliRunAddVar(rest, stdout, stderr)
	case "remove-var":
		return cliRunRemoveVar(rest, stdout, stderr)
	case "set-project":
		return cliRunSetProject(rest, stdout, stderr)
	case "layout":
		return cliRunLayout(rest, stdout, stderr)
	case "compose", "from-json", "gen":
		return cliRunCompose(rest, stdout, stderr)
	case "apply":
		return cliRunApply(rest, stdout, stderr)
	case "new", "create":
		return cliRunNew(rest, stdout, stderr)
	case "info", "show":
		return cliRunInfo(rest, stdout, stderr)
	case "validate", "check":
		return cliRunValidate(rest, stdout, stderr)
	case "fix", "autofix":
		return cliRunFix(rest, stdout, stderr)
	case "remap-pin", "move-pin":
		return cliRunRemapPin(rest, stdout, stderr)
	case "tidy", "tidy-project":
		return cliRunTidy(rest, stdout, stderr)
	case "diff", "compare":
		return cliRunDiff(rest, stdout, stderr)
	case "code", "preview-code":
		return cliRunCode(rest, stdout, stderr)
	case "search", "find":
		return cliRunSearch(rest, stdout, stderr)
	case "replace":
		return cliRunReplace(rest, stdout, stderr)
	case "rename-var", "rename-variable":
		return cliRunRenameVar(rest, stdout, stderr)
	case "audit", "health":
		return cliRunAudit(rest, stdout, stderr)
	case "review", "hardware-review":
		return cliRunReview(rest, stdout, stderr)
	case "eco", "hardware-eco":
		return cliRunECO(rest, stdout, stderr)
	case "batch", "bulk":
		return cliRunBatch(rest, stdout, stderr)
	case "pinout", "wiring", "pinmap":
		return cliRunPinout(rest, stdout, stderr)
	case "size", "firmware-size":
		return cliRunSize(rest, stdout, stderr)
	case "export":
		return cliRunExport(rest, stdout, stderr)
	case "build", "compile":
		return cliRunBuild(rest, stdout, stderr)
	case "run", "flash-run":
		return cliRunRun(rest, stdout, stderr)
	case "watch":
		return cliRunWatch(rest, stdout, stderr)
	case "import":
		return cliRunImport(rest, stdout, stderr)
	case "jlc", "eda":
		return cliRunJLC(rest, stdout, stderr)
	case "flash":
		return cliRunFlash(rest, stdout, stderr)
	case "monitor", "serial":
		return cliRunMonitor(rest, stdout, stderr)
	case "doctor", "env":
		return cliRunDoctor(rest, stdout, stderr)
	case "device-coverage":
		return cliRunDeviceCoverage(rest, stdout, stderr)
	case "device-import":
		return cliRunDeviceImport(rest, stdout, stderr)
	case "serve", "web":
		return runHeadless(append([]string{"--headless"}, rest...))
	}
	// An existing file/folder argument keeps the old "open in GUI" behavior.
	if st, err := os.Stat(args[0]); err == nil && st != nil {
		return -1
	}
	pathLike := strings.ContainsAny(args[0], `/\`) || isTileProjectFile(args[0]) ||
		isImportableSourceFile(args[0]) || strings.HasSuffix(strings.ToLower(args[0]), ".json")
	if pathLike && !strings.HasPrefix(args[0], "-") {
		return -1
	}
	fmt.Fprintf(stderr, "未知命令或选项：%s\n\n%s", args[0], cliRootHelpText())
	return 2
}

func cliRootHelpText() string { return cli.RootHelpText() }

func cliFindCommand(name string) *cli.CommandSpec { return cli.FindCommand(name) }

func cliCommandHelpText(spec *cli.CommandSpec) string { return cli.CommandHelpText(spec) }

func cliRunHelp(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"help": {name: "help"}, "h": {name: "help"},
	})
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu help [命令]")
	}
	if parsed.set["help"] {
		fmt.Fprint(stdout, cliRootHelpText())
		return 0
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprint(stdout, cliRootHelpText())
		return 0
	}
	name := parsed.positionals[0]
	if name == "help" {
		fmt.Fprint(stdout, cliRootHelpText())
		return 0
	}
	spec := cliFindCommand(name)
	if spec == nil {
		fmt.Fprintf(stderr, "未知命令：%s\n\n%s", name, cliRootHelpText())
		return 2
	}
	fmt.Fprint(stdout, cliCommandHelpText(spec))
	return 0
}

func cliVersionInfo() map[string]string { return cli.VersionInfo(appVersion) }

func cliRunVersion(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"help": {name: "help"}, "h": {name: "help"},
	})
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu version [--json]")
	}
	if parsed.set["help"] {
		fmt.Fprint(stdout, cliCommandHelpText(cliFindCommand("version")))
		return 0
	}
	info := cliVersionInfo()
	if parsed.set["json"] {
		cliWriteJSON(stdout, info)
		return 0
	}
	ver := info["version"]
	if info["revision"] != "" {
		ver += " (" + info["revision"] + ")"
	}
	fmt.Fprintf(stdout, "TileMCU %s\nGo: %s\n平台: %s/%s\n", ver, info["go"], info["os"], info["arch"])
	return 0
}

func cliUsageError(stderr io.Writer, message, usage string) int {
	return cli.UsageError(stderr, message, usage)
}

func cliWriteJSON(w io.Writer, v interface{}) { cli.WriteJSON(w, v) }

type cliParsedArgs struct {
	positionals []string
	values      map[string]string
	multi       map[string][]string
	set         map[string]bool
}

// parseCLIArgs keeps the historical package-local parsed type while the
// argument parser itself lives in internal/cli.
func parseCLIArgs(args []string, specs map[string]cliFlagSpec) (*cliParsedArgs, error) {
	converted := make(map[string]cli.FlagSpec, len(specs))
	for k, v := range specs {
		converted[k] = cli.FlagSpec{Name: v.name, Value: v.value}
	}
	parsed, err := cli.ParseArgs(args, converted)
	if err != nil {
		return nil, err
	}
	return &cliParsedArgs{
		positionals: parsed.Positionals,
		values:      parsed.Values,
		multi:       parsed.Multi,
		set:         parsed.Set,
	}, nil
}

func cliHelpFlagSpecs() map[string]cliFlagSpec {
	return map[string]cliFlagSpec{
		"help": {name: "help"}, "h": {name: "help"},
	}
}

func cliWithHelp(specs map[string]cliFlagSpec) map[string]cliFlagSpec {
	out := map[string]cliFlagSpec{}
	for k, v := range cliHelpFlagSpecs() {
		out[k] = v
	}
	for k, v := range specs {
		out[k] = v
	}
	return out
}

func cliMaybeHelp(parsed *cliParsedArgs, command string, stdout io.Writer) bool {
	if !parsed.set["help"] {
		return false
	}
	if spec := cliFindCommand(command); spec != nil {
		fmt.Fprint(stdout, cliCommandHelpText(spec))
	} else {
		fmt.Fprint(stdout, cliRootHelpText())
	}
	return true
}

type cliTemplateInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Badge       string `json:"badge,omitempty"`
	Chip        string `json:"chip"`
	Description string `json:"description,omitempty"`
}

func cliTemplateToInfo(t ProjectTemplate) cliTemplateInfo {
	return cliTemplateInfo{
		ID:          t.ID,
		Name:        t.Name,
		Category:    TemplateCategoryOf(t),
		Badge:       t.Badge,
		Chip:        t.Chip,
		Description: t.Description,
	}
}

func cliTemplateMatches(t ProjectTemplate, terms []string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		t.ID, t.Name, t.Badge, t.Chip, t.Description, TemplateCategoryOf(t),
	}, "\n"))
	for _, term := range terms {
		term = strings.ToLower(strings.TrimSpace(term))
		if term != "" && !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func cliRunTemplates(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"full": {name: "full"}, "f": {name: "full"},
		"category": {name: "category", value: true}, "c": {name: "category", value: true},
		"chip": {name: "chip", value: true},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu templates [关键词...] [--category 分类] [--chip 芯片]")
	}
	if cliMaybeHelp(parsed, "templates", stdout) {
		return 0
	}
	terms := append([]string{}, parsed.positionals...)
	category := strings.TrimSpace(parsed.values["category"])
	chipFilter := strings.ToLower(strings.TrimSpace(parsed.values["chip"]))
	all := ListProjectTemplates()
	filtered := make([]ProjectTemplate, 0, len(all))
	for _, t := range all {
		if category != "" && category != TemplateCategoryAll && !strings.EqualFold(category, "all") {
			if TemplateCategoryOf(t) != category {
				continue
			}
		}
		if chipFilter != "" && !strings.Contains(strings.ToLower(t.Chip), chipFilter) {
			continue
		}
		if len(terms) > 0 && !cliTemplateMatches(t, terms) {
			continue
		}
		filtered = append(filtered, t)
	}
	if parsed.set["json"] {
		items := make([]cliTemplateInfo, 0, len(filtered))
		for _, t := range filtered {
			items = append(items, cliTemplateToInfo(t))
		}
		cliWriteJSON(stdout, items)
		return 0
	}
	if len(filtered) == 0 {
		fmt.Fprintln(stdout, "没有匹配的模板。")
		return 0
	}
	fmt.Fprintf(stdout, "共 %d 个模板：\n", len(filtered))
	groups := map[string][]ProjectTemplate{}
	for _, t := range filtered {
		cat := TemplateCategoryOf(t)
		groups[cat] = append(groups[cat], t)
	}
	order := append([]string{}, TemplateCategoryOrder...)
	seen := map[string]bool{}
	for _, cat := range order {
		seen[cat] = true
	}
	for cat := range groups {
		if !seen[cat] {
			order = append(order, cat)
		}
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	for _, cat := range order {
		items := groups[cat]
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(tw, "\n[%s]（%d 个）\n", cat, len(items))
		fmt.Fprintln(tw, "  ID\t芯片\t名称")
		for _, t := range items {
			fmt.Fprintf(tw, "  %s\t%s\t%s\n", t.ID, t.Chip, t.Name)
			if parsed.set["full"] && strings.TrimSpace(t.Description) != "" {
				fmt.Fprintf(tw, "  \t\t%s\n", t.Description)
			}
		}
	}
	_ = tw.Flush()
	return 0
}

func cliFindTemplate(query string) (*ProjectTemplate, []ProjectTemplate, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil, fmt.Errorf("缺少模板 ID 或名称")
	}
	all := ListProjectTemplates()
	for i := range all {
		if strings.EqualFold(all[i].ID, q) || strings.EqualFold(all[i].Name, q) {
			t := all[i]
			return &t, nil, nil
		}
	}
	matches := make([]ProjectTemplate, 0, 4)
	for _, t := range all {
		if strings.Contains(strings.ToLower(t.ID), q) ||
			strings.Contains(strings.ToLower(t.Name), q) ||
			strings.Contains(strings.ToLower(t.Badge), q) {
			matches = append(matches, t)
		}
	}
	if len(matches) == 1 {
		t := matches[0]
		return &t, nil, nil
	}
	if len(matches) > 1 {
		limit := len(matches)
		if limit > 10 {
			limit = 10
		}
		ids := make([]string, 0, limit)
		for i := 0; i < limit; i++ {
			ids = append(ids, matches[i].ID)
		}
		return nil, matches, fmt.Errorf("模板名称不唯一，请使用完整模板 ID：%s", strings.Join(ids, "、"))
	}
	return nil, nil, fmt.Errorf("未找到模板 %q；运行 `tilemcu templates %s` 查看可用模板", query, query)
}

type cliProjectSummary struct {
	Path         string     `json:"path,omitempty"`
	Name         string     `json:"name"`
	Description  string     `json:"description,omitempty"`
	Chip         string     `json:"chip"`
	Core         string     `json:"core,omitempty"`
	Target       string     `json:"target"`
	TargetLabel  string     `json:"targetLabel"`
	Toolchain    string     `json:"toolchain,omitempty"`
	CStandard    string     `json:"cStandard,omitempty"`
	OptLevel     string     `json:"optLevel,omitempty"`
	Routines     int        `json:"routines"`
	Subroutines  int        `json:"subroutines"`
	Blocks       int        `json:"blocks"`
	Variables    int        `json:"variables"`
	Imported     bool       `json:"imported"`
	ErrorCount   int        `json:"errorCount"`
	WarningCount int        `json:"warningCount"`
	Issues       []cliIssue `json:"issues,omitempty"`
}

type cliIssue struct {
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

func cliSummarizeProject(p *Project, path string) cliProjectSummary {
	p.EnsureSettings()
	target := EffectiveExportTarget(p)
	core := ""
	if chip := ChipByName(p.Chip); chip != nil {
		core = chip.Core
	}
	routines := len(p.Routines)
	blocks := 0
	for _, r := range p.Routines {
		if r != nil {
			blocks += len(r.Blocks)
		}
	}
	rawIssues := ValidateProject(p)
	issues := make([]cliIssue, 0, len(rawIssues))
	errCount, warnCount := 0, 0
	for _, is := range rawIssues {
		sev := strings.ToLower(strings.TrimSpace(is.Severity))
		if sev == "" {
			sev = "warn"
		}
		if sev == "error" {
			errCount++
		} else if sev == "warn" || sev == "warning" {
			warnCount++
		}
		issues = append(issues, cliIssue{Severity: sev, Message: is.Message})
	}
	absPath := path
	if path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			absPath = abs
		}
	}
	return cliProjectSummary{
		Path:         absPath,
		Name:         p.Name,
		Description:  p.Description,
		Chip:         p.Chip,
		Core:         core,
		Target:       target,
		TargetLabel:  ExportTargetLabel(target),
		Toolchain:    p.Settings.Toolchain,
		CStandard:    p.Settings.CStandard,
		OptLevel:     p.Settings.OptLevel,
		Routines:     routines,
		Subroutines:  maxInt(routines-1, 0),
		Blocks:       blocks,
		Variables:    len(p.Variables),
		Imported:     p.ImportedFrom != "" || len(p.ImportedFiles) > 0 || len(p.ExtraSources) > 0,
		ErrorCount:   errCount,
		WarningCount: warnCount,
		Issues:       issues,
	}
}

func cliLoadProject(path string) (*Project, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("缺少工程文件路径")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取工程文件 %s：%w", path, err)
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s 是文件夹；请指定 .tilemcu 工程文件", path)
	}
	p, err := OpenProjectFile(path)
	if err != nil {
		return nil, fmt.Errorf("打开工程失败：%w", err)
	}
	return p, nil
}

func cliRunNew(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"out": {name: "out", value: true}, "o": {name: "out", value: true}, "output": {name: "out", value: true},
		"name": {name: "name", value: true}, "n": {name: "name", value: true},
		"target": {name: "target", value: true}, "t": {name: "target", value: true},
		"force": {name: "force"}, "f": {name: "force"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu new <模板ID或名称> [输出.tilemcu]")
	}
	if cliMaybeHelp(parsed, "new", stdout) {
		return 0
	}
	if len(parsed.positionals) == 0 {
		return cliUsageError(stderr, "缺少模板 ID 或名称", "tilemcu new <模板ID或名称> [输出.tilemcu]")
	}
	if len(parsed.positionals) > 2 {
		return cliUsageError(stderr, "位置参数过多", "tilemcu new <模板ID或名称> [输出.tilemcu]")
	}
	tpl, matches, err := cliFindTemplate(parsed.positionals[0])
	if err != nil {
		if len(matches) > 0 {
			fmt.Fprintf(stderr, "找到 %d 个匹配模板：\n", len(matches))
			for _, t := range matches {
				fmt.Fprintf(stderr, "  %s\t%s\t%s\n", t.ID, t.Chip, t.Name)
			}
			fmt.Fprintf(stderr, "\n错误：%s\n", err.Error())
			return 2
		}
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	build := tpl.Build
	if build == nil {
		build = func() *Project { return buildPresetTemplateProject(tpl.ID) }
	}
	p := build()
	if p == nil {
		fmt.Fprintf(stderr, "错误：模板 %s 构建失败（模板资源缺失或尚未加载）\n", tpl.ID)
		return 1
	}
	p.EnsureSettings()
	if name := strings.TrimSpace(parsed.values["name"]); name != "" {
		p.Name = name
	}
	if targetArg := strings.TrimSpace(parsed.values["target"]); targetArg != "" {
		target := canonicalExportTarget(targetArg)
		if target == "" {
			fmt.Fprintf(stderr, "错误：不支持的导出目标 %q；运行 `tilemcu export --list-targets` 查看支持列表\n", targetArg)
			return 2
		}
		p.Settings.TargetPlatform = target
	}
	outPath := strings.TrimSpace(parsed.values["out"])
	if len(parsed.positionals) == 2 {
		if outPath != "" {
			return cliUsageError(stderr, "输出路径重复指定（位置参数与 --out）", "tilemcu new <模板ID或名称> [输出.tilemcu]")
		}
		outPath = parsed.positionals[1]
	}
	if outPath == "" {
		outPath = safeFileName(p.Name) + TileMCUFileExtension
	}
	outPath = EnsureTileMCUExtension(outPath)
	if abs, err := filepath.Abs(outPath); err == nil {
		outPath = abs
	}
	if _, err := os.Stat(outPath); err == nil && !parsed.set["force"] {
		fmt.Fprintf(stderr, "错误：文件已存在：%s（加 --force 可覆盖，旧版本会保留快照）\n", outPath)
		return 1
	}
	snapshot, _, err := SaveProjectFile(outPath, p)
	if err != nil {
		fmt.Fprintln(stderr, "错误：保存工程失败："+err.Error())
		return 1
	}
	summary := cliSummarizeProject(p, outPath)
	if parsed.set["json"] {
		out := struct {
			cliProjectSummary
			TemplateID   string `json:"templateId"`
			TemplateName string `json:"templateName"`
			Snapshot     string `json:"snapshot,omitempty"`
		}{
			cliProjectSummary: summary,
			TemplateID:        tpl.ID,
			TemplateName:      tpl.Name,
			Snapshot:          snapshot,
		}
		cliWriteJSON(stdout, out)
		return 0
	}
	fmt.Fprintf(stdout, "已创建工程：%s\n", outPath)
	fmt.Fprintf(stdout, "模板：%s（%s）\n", tpl.Name, tpl.ID)
	fmt.Fprintf(stdout, "工程名：%s\n芯片：%s\n目标平台：%s\n", p.Name, p.Chip, ExportTargetLabel(summary.Target))
	fmt.Fprintf(stdout, "画布：%d 个（%d 个子程序），积木：%d 个\n", summary.Routines, summary.Subroutines, summary.Blocks)
	if snapshot != "" {
		fmt.Fprintf(stdout, "旧版本快照：%s\n", snapshot)
	}
	return 0
}

func cliRunInfo(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu info <工程.tilemcu>")
	}
	if cliMaybeHelp(parsed, "info", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu info <工程.tilemcu>")
	}
	p, err := cliLoadProject(parsed.positionals[0])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	summary := cliSummarizeProject(p, parsed.positionals[0])
	if parsed.set["json"] {
		cliWriteJSON(stdout, summary)
		return 0
	}
	fmt.Fprintf(stdout, "工程：%s\n", summary.Name)
	fmt.Fprintf(stdout, "文件：%s\n", summary.Path)
	if summary.Core != "" {
		fmt.Fprintf(stdout, "芯片：%s（%s）\n", summary.Chip, summary.Core)
	} else {
		fmt.Fprintf(stdout, "芯片：%s\n", summary.Chip)
	}
	fmt.Fprintf(stdout, "目标平台：%s（%s）\n", summary.TargetLabel, summary.Target)
	fmt.Fprintf(stdout, "构建设置：%s / %s / %s\n", summary.Toolchain, summary.CStandard, summary.OptLevel)
	fmt.Fprintf(stdout, "画布：%d 个（%d 个子程序），积木：%d 个，变量：%d 个\n",
		summary.Routines, summary.Subroutines, summary.Blocks, summary.Variables)
	if summary.Imported {
		fmt.Fprintln(stdout, "来源：导入工程（保留原始源码树）")
	}
	if summary.ErrorCount > 0 {
		fmt.Fprintf(stdout, "校验：%d 个错误，%d 个警告\n", summary.ErrorCount, summary.WarningCount)
		for _, issue := range summary.Issues {
			if issue.Severity == "error" {
				fmt.Fprintf(stdout, "  [ERROR] %s\n", issue.Message)
			}
		}
	} else if summary.WarningCount > 0 {
		fmt.Fprintf(stdout, "校验：通过（%d 个警告）\n", summary.WarningCount)
	} else {
		fmt.Fprintln(stdout, "校验：通过")
	}
	if summary.Description != "" {
		fmt.Fprintf(stdout, "描述：%s\n", summary.Description)
	}
	return 0
}

type cliValidateReport struct {
	Path         string     `json:"path"`
	Name         string     `json:"name"`
	Chip         string     `json:"chip"`
	Target       string     `json:"target"`
	TargetLabel  string     `json:"targetLabel"`
	OK           bool       `json:"ok"`
	ErrorCount   int        `json:"errorCount"`
	WarningCount int        `json:"warningCount"`
	Issues       []cliIssue `json:"issues"`
	Warnings     []string   `json:"warnings,omitempty"`
	Generated    int        `json:"generatedFiles"`
	Routines     int        `json:"routines"`
	Blocks       int        `json:"blocks"`
}

func cliRunValidate(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu validate <工程.tilemcu>")
	}
	if cliMaybeHelp(parsed, "validate", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu validate <工程.tilemcu>")
	}
	p, err := cliLoadProject(parsed.positionals[0])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	target := EffectiveExportTarget(work)
	report := cliValidateReport{
		Path:        parsed.positionals[0],
		Name:        work.Name,
		Chip:        work.Chip,
		Target:      target,
		TargetLabel: ExportTargetLabel(target),
		Issues:      []cliIssue{},
		Routines:    len(work.Routines),
		Blocks:      cliCountBlocks(work),
	}
	if abs, err := filepath.Abs(report.Path); err == nil {
		report.Path = abs
	}
	if rawTarget := strings.TrimSpace(work.Settings.TargetPlatform); rawTarget != "" && canonicalExportTarget(rawTarget) == "" {
		report.ErrorCount++
		report.Issues = append(report.Issues, cliIssue{Severity: "error", Message: "目标平台无效：" + rawTarget})
	}
	for _, is := range ValidateProject(work) {
		sev := strings.ToLower(strings.TrimSpace(is.Severity))
		if sev == "" {
			sev = "warn"
		}
		if sev == "error" {
			report.ErrorCount++
		} else if sev == "warn" || sev == "warning" {
			sev = "warn"
			report.WarningCount++
		}
		report.Issues = append(report.Issues, cliIssue{Severity: sev, Message: is.Message})
	}
	if reason := exportTargetUnavailableReason(work, target); reason != "" {
		report.ErrorCount++
		report.Issues = append(report.Issues, cliIssue{Severity: "error", Message: reason})
	}
	if report.ErrorCount == 0 {
		gen := GenerateProjectForTarget(work)
		if gen != nil {
			report.Generated = len(gen.Files)
			report.Warnings = append(report.Warnings, gen.Warnings...)
		}
	}
	report.WarningCount += len(report.Warnings)
	report.OK = report.ErrorCount == 0
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
	} else {
		fmt.Fprintf(stdout, "校验工程：%s\n", report.Path)
		fmt.Fprintf(stdout, "工程：%s（%s）\n目标平台：%s\n", report.Name, report.Chip, report.TargetLabel)
		for _, issue := range report.Issues {
			fmt.Fprintf(stdout, "  [%s] %s\n", strings.ToUpper(issue.Severity), issue.Message)
		}
		for _, warning := range report.Warnings {
			fmt.Fprintf(stdout, "  [WARN] %s\n", warning)
		}
		if report.OK {
			fmt.Fprintf(stdout, "通过：未发现错误（生成文件 %d 个，%d 条警告）\n", report.Generated, report.WarningCount)
		} else {
			fmt.Fprintf(stdout, "失败：发现 %d 个错误，%d 条警告\n", report.ErrorCount, report.WarningCount)
		}
	}
	if !report.OK {
		return 1
	}
	return 0
}

func cliCountBlocks(p *Project) int {
	total := 0
	if p == nil {
		return 0
	}
	for _, r := range p.Routines {
		if r != nil {
			total += len(r.Blocks)
		}
	}
	return total
}

type cliExportTargetInfo struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func cliSupportedTargets() []cliExportTargetInfo {
	out := make([]cliExportTargetInfo, 0, len(validTargetPlatforms))
	for _, key := range validTargetPlatforms {
		out = append(out, cliExportTargetInfo{Key: key, Label: ExportTargetLabel(key)})
	}
	return out
}

type cliExportReport struct {
	OK          bool     `json:"ok"`
	Dest        string   `json:"dest"`
	Archive     bool     `json:"archive"`
	Target      string   `json:"target"`
	TargetLabel string   `json:"targetLabel"`
	Prefix      string   `json:"prefix,omitempty"`
	FileCount   int      `json:"fileCount"`
	Files       []string `json:"files,omitempty"`
	Bytes       int      `json:"bytes"`
	Routines    int      `json:"routines"`
	Blocks      int      `json:"blocks"`
	Preserved   int      `json:"preserved,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

func cliRunExport(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"target": {name: "target", value: true}, "t": {name: "target", value: true},
		"out": {name: "out", value: true}, "o": {name: "out", value: true}, "output": {name: "out", value: true},
		"zip":          {name: "zip"},
		"list-targets": {name: "list-targets"}, "list": {name: "list-targets"},
		"no-reports":      {name: "no-reports"},
		"no-pin-txt":      {name: "no-pin-txt"},
		"no-pin-pdf":      {name: "no-pin-pdf"},
		"with-devicetree": {name: "with-devicetree"},
		"with-wasm":       {name: "with-wasm"},
		"with-rtthread":   {name: "with-rtthread"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu export <工程.tilemcu> [输出目录] [--target 平台]")
	}
	if cliMaybeHelp(parsed, "export", stdout) {
		return 0
	}
	if parsed.set["list-targets"] {
		targets := cliSupportedTargets()
		if parsed.set["json"] {
			cliWriteJSON(stdout, targets)
			return 0
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "目标标识\t说明")
		for _, t := range targets {
			fmt.Fprintf(tw, "%s\t%s\n", t.Key, t.Label)
		}
		_ = tw.Flush()
		return 0
	}
	if len(parsed.positionals) == 0 {
		return cliUsageError(stderr, "缺少工程文件", "tilemcu export <工程.tilemcu> [输出目录] [--target 平台]")
	}
	if len(parsed.positionals) > 2 {
		return cliUsageError(stderr, "位置参数过多", "tilemcu export <工程.tilemcu> [输出目录] [--target 平台]")
	}
	projectPath := parsed.positionals[0]
	p, err := cliLoadProject(projectPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	absProject := projectPath
	if abs, err := filepath.Abs(projectPath); err == nil {
		absProject = abs
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	target := EffectiveExportTarget(work)
	if targetArg := strings.TrimSpace(parsed.values["target"]); targetArg != "" {
		target = canonicalExportTarget(targetArg)
		if target == "" {
			fmt.Fprintf(stderr, "错误：不支持的导出目标 %q；运行 `tilemcu export --list-targets` 查看支持列表\n", targetArg)
			return 2
		}
	}
	if reason := exportTargetUnavailableReason(work, target); reason != "" {
		fmt.Fprintln(stderr, "错误："+reason)
		return 1
	}
	work.Settings.TargetPlatform = target
	opts := ExportOptionsForProject(work)
	if parsed.set["no-reports"] {
		opts.PinClockTXT = false
		opts.PinClockPDF = false
	}
	if parsed.set["no-pin-txt"] {
		opts.PinClockTXT = false
	}
	if parsed.set["no-pin-pdf"] {
		opts.PinClockPDF = false
	}
	if parsed.set["with-devicetree"] {
		opts.DeviceTree = true
	}
	if parsed.set["with-wasm"] {
		opts.WasmSim = true
	}
	if parsed.set["with-rtthread"] {
		opts.RTThread = true
	}

	destArg := strings.TrimSpace(parsed.values["out"])
	if len(parsed.positionals) == 2 {
		if destArg != "" {
			return cliUsageError(stderr, "输出路径重复指定（位置参数与 --out）", "tilemcu export <工程.tilemcu> [输出目录]")
		}
		destArg = parsed.positionals[1]
	}
	zipMode := parsed.set["zip"] || strings.EqualFold(filepath.Ext(destArg), ".zip")

	if zipMode {
		arc, err := BuildExportArchiveWithOptions(work, opts)
		if err != nil {
			fmt.Fprintln(stderr, "错误：导出失败："+err.Error())
			return 1
		}
		dest := destArg
		if dest == "" {
			dest = arc.Filename
		} else if !strings.EqualFold(filepath.Ext(dest), ".zip") {
			dest = filepath.Join(dest, arc.Filename)
		}
		if abs, err := filepath.Abs(dest); err == nil {
			dest = abs
		}
		if err := cliWriteFileAtomic(dest, arc.Data); err != nil {
			fmt.Fprintln(stderr, "错误：写入 ZIP 失败："+err.Error())
			return 1
		}
		res := arc.Result
		report := cliExportReport{
			OK:          true,
			Dest:        dest,
			Archive:     true,
			Target:      target,
			TargetLabel: ExportTargetLabel(target),
			Files:       res.Files,
			FileCount:   len(res.Files),
			Bytes:       len(arc.Data),
			Routines:    res.Routines,
			Blocks:      res.Blocks,
			Preserved:   res.Preserved,
			Warnings:    res.Warnings,
		}
		if parsed.set["json"] {
			cliWriteJSON(stdout, report)
			return 0
		}
		fmt.Fprintf(stdout, "导出完成（ZIP）：%s\n", report.Dest)
		fmt.Fprintf(stdout, "目标平台：%s（%s）\n", report.TargetLabel, report.Target)
		fmt.Fprintf(stdout, "文件：%d 个，大小：%d 字节\n", report.FileCount, report.Bytes)
		for _, wmsg := range report.Warnings {
			fmt.Fprintln(stdout, "警告："+wmsg)
		}
		return 0
	}

	dest := destArg
	if dest == "" {
		if remembered := LoadRememberedExportDir(absProject, p.Name); strings.TrimSpace(remembered) != "" {
			dest = remembered
		} else if strings.TrimSpace(p.ExportDir) != "" {
			dest = p.ExportDir
		} else {
			dest = filepath.Join(filepath.Dir(absProject), safeFileName(p.Name)+"_export")
			fmt.Fprintf(stdout, "未指定输出目录，使用默认目录：%s\n", dest)
		}
	}
	res, err := ExportProjectWithOptions(work, dest, opts)
	if err != nil {
		fmt.Fprintln(stderr, "错误：导出失败："+err.Error())
		return 1
	}
	report := cliExportReport{
		OK:          true,
		Dest:        res.Dest,
		Target:      target,
		TargetLabel: ExportTargetLabel(target),
		Prefix:      res.Prefix,
		Files:       res.Files,
		FileCount:   len(res.Files),
		Bytes:       res.Bytes,
		Routines:    res.Routines,
		Blocks:      res.Blocks,
		Preserved:   res.Preserved,
		Warnings:    res.Warnings,
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		return 0
	}
	fmt.Fprintf(stdout, "导出完成：%s\n", report.Dest)
	fmt.Fprintf(stdout, "目标平台：%s（%s）\n", report.TargetLabel, report.Target)
	fmt.Fprintf(stdout, "文件：%d 个，大小：%d 字节，积木：%d 个\n", report.FileCount, report.Bytes, report.Blocks)
	for _, wmsg := range report.Warnings {
		fmt.Fprintln(stdout, "警告："+wmsg)
	}
	return 0
}

func cliWriteFileAtomic(path string, data []byte) error {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type cliBuildReport struct {
	OK          bool                `json:"ok"`
	Message     string              `json:"message"`
	Toolchain   string              `json:"toolchain,omitempty"`
	Compiler    string              `json:"compiler,omitempty"`
	TargetChip  string              `json:"targetChip,omitempty"`
	ProjectTool string              `json:"projectToolchain,omitempty"`
	Command     string              `json:"command,omitempty"`
	Output      string              `json:"output,omitempty"`
	Diagnostics []CompileDiagnostic `json:"diagnostics,omitempty"`
	Errors      int                 `json:"errors"`
	Warnings    int                 `json:"warnings"`
	DurationMS  int64               `json:"durationMs"`
	Checked     int                 `json:"checkedFiles"`
	OutputDir   string              `json:"outputDir,omitempty"`
	Skipped     []string            `json:"skipped,omitempty"`
	Firmware    []FirmwareArtifact  `json:"firmware,omitempty"`
	Size        *FirmwareSizeReport `json:"size,omitempty"`
}

func cliValidCompiler(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		return "", true
	case "arm-none-eabi-gcc", "arm-gcc", "armgcc":
		return "arm-none-eabi-gcc", true
	case "riscv64-unknown-elf-gcc", "riscv", "riscv-gcc":
		return "riscv64-unknown-elf-gcc", true
	case "c51", "keil-c51":
		return "c51", true
	case "gcc", "host-gcc":
		return "gcc", true
	case "armclang", "armcc6":
		return "armclang", true
	}
	return "", false
}

func cliRunBuild(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"syntax-only": {name: "syntax-only"},
		"compiler":    {name: "compiler", value: true}, "c": {name: "compiler", value: true},
		"verbose": {name: "verbose"}, "v": {name: "verbose"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu build <工程.tilemcu> [--syntax-only] [--compiler 工具链]")
	}
	if cliMaybeHelp(parsed, "build", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu build <工程.tilemcu> [--syntax-only]")
	}
	p, err := cliLoadProject(parsed.positionals[0])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	preferred, ok := cliValidCompiler(parsed.values["compiler"])
	if !ok {
		fmt.Fprintf(stderr, "错误：不支持的编译器 %q\n", parsed.values["compiler"])
		return 2
	}
	if parsed.set["syntax-only"] && preferred == "" {
		preferred = "gcc"
	}
	if !parsed.set["json"] {
		mode := "构建固件"
		if parsed.set["syntax-only"] || preferred == "gcc" || preferred == "armclang" {
			mode = "语法检查"
		}
		fmt.Fprintf(stdout, "开始%s：%s（%s）\n", mode, p.Name, p.Chip)
	}
	res := CompileProject(p, preferred)
	if res == nil {
		fmt.Fprintln(stderr, "错误：编译没有返回结果")
		return 1
	}
	report := cliBuildReport{
		OK:          res.OK,
		Message:     res.Message,
		Toolchain:   res.Toolchain,
		Compiler:    res.Compiler,
		TargetChip:  res.TargetChip,
		ProjectTool: res.ProjectTool,
		Command:     res.Command,
		Output:      res.Output,
		Diagnostics: res.Diagnostics,
		Errors:      res.Errors,
		Warnings:    res.Warnings,
		DurationMS:  res.DurationMS,
		Checked:     res.CheckedFiles,
		OutputDir:   res.OutputDir,
		Skipped:     res.Skipped,
		Firmware:    res.Firmware,
		Size:        res.Size,
	}
	if parsed.set["json"] {
		if !parsed.set["verbose"] && report.OK {
			report.Output = ""
		}
		cliWriteJSON(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}
	fmt.Fprintf(stdout, "结果：%s\n", report.Message)
	if report.Toolchain != "" {
		fmt.Fprintf(stdout, "工具链：%s", report.Toolchain)
		if report.Compiler != "" {
			fmt.Fprintf(stdout, "（%s）", report.Compiler)
		}
		fmt.Fprintln(stdout)
	}
	fmt.Fprintf(stdout, "检查文件：%d 个，错误：%d，警告：%d，耗时：%d ms\n",
		report.Checked, report.Errors, report.Warnings, report.DurationMS)
	for _, d := range report.Diagnostics {
		loc := d.File
		if d.Line > 0 {
			loc += fmt.Sprintf(":%d", d.Line)
			if d.Column > 0 {
				loc += fmt.Sprintf(":%d", d.Column)
			}
		}
		if loc == "" {
			loc = "<build>"
		}
		fmt.Fprintf(stdout, "  [%s] %s %s\n", strings.ToUpper(d.Severity), loc, d.Message)
		if d.RoutineName != "" || d.BlockLabel != "" {
			fmt.Fprintf(stdout, "      子程序：%s  积木：%s\n", d.RoutineName, d.BlockLabel)
		}
	}
	for _, art := range report.Firmware {
		fmt.Fprintf(stdout, "固件：%s（%s，%d 字节）\n", art.Path, art.Kind, art.Bytes)
	}
	if report.OutputDir != "" && len(report.Firmware) > 0 {
		fmt.Fprintf(stdout, "固件目录：%s\n", report.OutputDir)
	}
	if report.Size != nil && report.Size.HasUsage() {
		fmt.Fprintln(stdout, FormatFirmwareSizeReport(report.Size))
	}
	if parsed.set["verbose"] || (!report.OK && len(report.Diagnostics) == 0) {
		if strings.TrimSpace(report.Output) != "" {
			fmt.Fprintln(stdout, "编译输出：")
			fmt.Fprintln(stdout, report.Output)
		}
	}
	if report.OK {
		return 0
	}
	return 1
}

type cliImportReport struct {
	Path     string            `json:"path"`
	Mode     string            `json:"mode,omitempty"`
	Chip     string            `json:"chip"`
	Kept     int               `json:"filesKept"`
	Funcs    int               `json:"functions"`
	Routines int               `json:"routines"`
	Blocks   int               `json:"blocks"`
	Modules  []string          `json:"modules,omitempty"`
	Notes    []string          `json:"notes,omitempty"`
	Summary  cliProjectSummary `json:"project"`
}

func cliRunImport(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"out": {name: "out", value: true}, "o": {name: "out", value: true}, "output": {name: "out", value: true},
		"name": {name: "name", value: true}, "n": {name: "name", value: true},
		"force": {name: "force"}, "f": {name: "force"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu import <文件夹|源码文件> [-o 输出.tilemcu]")
	}
	if cliMaybeHelp(parsed, "import", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要指定一个工程文件夹或源码文件", "tilemcu import <文件夹|源码文件> [-o 输出.tilemcu]")
	}
	input := parsed.positionals[0]
	st, err := os.Stat(input)
	if err != nil {
		fmt.Fprintln(stderr, "错误：无法读取输入路径："+err.Error())
		return 1
	}
	var p *Project
	var report *ImportReport
	if st.IsDir() {
		if folderLooksLikeEDAProject(input) {
			p, report, err = ImportEDAProjectFromFolder(input)
		} else {
			p, report, err = ImportProjectFromFolder(input)
		}
	} else if isTileProjectFile(input) {
		p, err = OpenProjectFile(input)
		if err == nil {
			report = &ImportReport{Mode: "TileMCU 工程文件", Chip: p.Chip, FilesKept: len(p.ImportedFiles) + len(p.ImportedBin)}
		}
	} else if strings.HasSuffix(strings.ToLower(input), ".json") {
		// 单个嘉立创EDA标准版 JSON 原理图与 TileMCU 工程同为 .json：先识别 EDA 原理图特征，再按 TileMCU 工程打开。
		raw, readErr := os.ReadFile(input)
		if readErr != nil {
			err = readErr
		} else if easyedaStdLooksLikeJSON(raw) {
			name := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
			p, report, err = ImportEDAProjectFromFiles(name, []ImportInput{{Path: filepath.Base(input), Data: raw}})
		} else {
			p, err = OpenProjectFile(input)
			if err == nil {
				report = &ImportReport{Mode: "TileMCU 工程文件", Chip: p.Chip, FilesKept: len(p.ImportedFiles) + len(p.ImportedBin)}
			}
		}
	} else if isEDAProjectFile(input) {
		p, report, err = ImportEDAProjectFromFolder(input)
	} else if isImportableSourceFile(input) {
		p, report, err = ImportSourceFile(input)
	} else {
		fmt.Fprintln(stderr, "错误：不支持的导入文件类型；请拖入工程文件夹或 .c/.h/.cpp/.ino 等源码文件")
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "错误：导入失败："+err.Error())
		return 1
	}
	if p == nil {
		fmt.Fprintln(stderr, "错误：导入没有生成工程")
		return 1
	}
	p.EnsureSettings()
	if name := strings.TrimSpace(parsed.values["name"]); name != "" {
		p.Name = name
	}
	outPath := strings.TrimSpace(parsed.values["out"])
	if outPath == "" {
		outPath = safeFileName(p.Name) + TileMCUFileExtension
	}
	outPath = EnsureTileMCUExtension(outPath)
	if abs, err := filepath.Abs(outPath); err == nil {
		outPath = abs
	}
	if _, err := os.Stat(outPath); err == nil && !parsed.set["force"] {
		fmt.Fprintf(stderr, "错误：文件已存在：%s（加 --force 可覆盖）\n", outPath)
		return 1
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(stderr, "错误：创建输出目录失败："+err.Error())
			return 1
		}
	}
	if _, _, err := SaveProjectFile(outPath, p); err != nil {
		fmt.Fprintln(stderr, "错误：保存工程失败："+err.Error())
		return 1
	}
	summary := cliSummarizeProject(p, outPath)
	mode := ""
	kept, funcs, routines := 0, 0, len(p.Routines)
	modules := []string{}
	notes := []string{}
	if report != nil {
		mode = report.Mode
		kept = report.FilesKept
		funcs = report.Functions
		if report.Routines > 0 {
			routines = report.Routines
		}
		modules = append(modules, report.Modules...)
		notes = append(notes, report.Notes...)
	}
	if parsed.set["json"] {
		out := cliImportReport{
			Path:     outPath,
			Mode:     mode,
			Chip:     p.Chip,
			Kept:     kept,
			Funcs:    funcs,
			Routines: routines,
			Blocks:   summary.Blocks,
			Modules:  modules,
			Notes:    notes,
			Summary:  summary,
		}
		cliWriteJSON(stdout, out)
		return 0
	}
	fmt.Fprintf(stdout, "已导入并保存：%s\n", outPath)
	fmt.Fprintf(stdout, "工程：%s（%s）\n", p.Name, p.Chip)
	if mode != "" {
		fmt.Fprintf(stdout, "导入模式：%s\n", mode)
	}
	fmt.Fprintf(stdout, "保留文件：%d 个，识别函数：%d 个，子程序：%d 个，积木：%d 个\n",
		kept, funcs, routines, summary.Blocks)
	if len(modules) > 0 {
		fmt.Fprintf(stdout, "识别模块：%s\n", strings.Join(modules, "、"))
	}
	for _, note := range notes {
		fmt.Fprintln(stdout, "说明："+note)
	}
	return 0
}

type cliFlashReport struct {
	OK       bool   `json:"ok"`
	Message  string `json:"message"`
	Tool     string `json:"tool,omitempty"`
	ToolID   string `json:"toolId,omitempty"`
	Chip     string `json:"chip,omitempty"`
	Firmware string `json:"firmware,omitempty"`
	Command  string `json:"command,omitempty"`
	Output   string `json:"output,omitempty"`
}

func cliRunFlash(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"chip":       {name: "chip", value: true},
		"tool":       {name: "tool", value: true},
		"port":       {name: "port", value: true},
		"baud":       {name: "baud", value: true},
		"firmware":   {name: "firmware", value: true},
		"list-tools": {name: "list-tools"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu flash <固件文件|工程.tilemcu> --chip 芯片")
	}
	if cliMaybeHelp(parsed, "flash", stdout) {
		return 0
	}
	if parsed.set["list-tools"] {
		tools := DetectFlashTools()
		if parsed.set["json"] {
			cliWriteJSON(stdout, tools)
			return 0
		}
		if len(tools) == 0 {
			fmt.Fprintln(stdout, "未检测到烧录工具。支持 STM32CubeProgrammer、ST-LINK Utility、st-flash、OpenOCD、pyOCD、esptool；也可用环境变量 TILEMCU_FLASH_TOOL 指定工具路径。")
			return 0
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\t名称\t路径")
		for _, t := range tools {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", t.ID, t.Name, t.Path)
		}
		_ = tw.Flush()
		return 0
	}
	artArg := strings.TrimSpace(parsed.values["firmware"])
	if artArg == "" && len(parsed.positionals) == 1 {
		artArg = parsed.positionals[0]
	} else if len(parsed.positionals) > 1 || (len(parsed.positionals) == 1 && artArg != "") {
		return cliUsageError(stderr, "需要且只能指定一个固件文件或工程文件", "tilemcu flash <固件文件|工程.tilemcu> --chip 芯片")
	}
	if artArg == "" {
		return cliUsageError(stderr, "缺少固件文件或工程文件", "tilemcu flash <固件文件|工程.tilemcu> --chip 芯片")
	}
	chipName := strings.TrimSpace(parsed.values["chip"])
	var art FirmwareArtifact
	if isTileProjectFile(artArg) {
		p, err := cliLoadProject(artArg)
		if err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		if chipName == "" {
			chipName = p.Chip
		}
		base := sanitizeFileBase(p.Name)
		dir := firmwareOutputDir(p)
		for _, ext := range []string{".bin", ".hex", ".elf"} {
			cand := filepath.Join(dir, base+ext)
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				art = FirmwareArtifact{Name: filepath.Base(cand), Path: cand, Kind: strings.TrimPrefix(ext, "."), Bytes: st.Size()}
				break
			}
		}
		if art.Path == "" {
			fmt.Fprintf(stderr, "错误：在 %s 找不到 %s 的已编译固件，请先运行 `tilemcu build %s`\n", dir, p.Name, artArg)
			return 1
		}
	} else {
		st, err := os.Stat(artArg)
		if err != nil {
			fmt.Fprintf(stderr, "错误：无法读取固件文件 %s：%v\n", artArg, err)
			return 1
		}
		if st.IsDir() {
			fmt.Fprintf(stderr, "错误：%s 是文件夹，请指定具体固件文件\n", artArg)
			return 1
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(artArg)), ".")
		art = FirmwareArtifact{Name: filepath.Base(artArg), Path: artArg, Kind: ext, Bytes: st.Size()}
	}
	if chipName == "" {
		fmt.Fprintln(stderr, "错误：请用 --chip 指定目标芯片（例如 --chip STM32F103C8T6）")
		return 2
	}
	req := FlashRequest{
		Artifact: art,
		Chip:     chipName,
		ToolID:   strings.TrimSpace(parsed.values["tool"]),
		Port:     strings.TrimSpace(parsed.values["port"]),
		Baud:     strings.TrimSpace(parsed.values["baud"]),
	}
	res := FlashFirmware(req)
	report := cliFlashReport{
		OK:       res.OK,
		Message:  res.Message,
		Tool:     res.Tool,
		ToolID:   res.ToolID,
		Chip:     chipName,
		Firmware: art.Path,
		Command:  res.Command,
		Output:   res.Output,
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}
	fmt.Fprintf(stdout, "固件：%s\n芯片：%s\n", art.Path, chipName)
	if report.Tool != "" {
		fmt.Fprintf(stdout, "烧录工具：%s（%s）\n", report.Tool, report.ToolID)
	}
	if report.Command != "" {
		fmt.Fprintf(stdout, "命令：%s\n", report.Command)
	}
	fmt.Fprintf(stdout, "结果：%s\n", report.Message)
	if strings.TrimSpace(report.Output) != "" {
		fmt.Fprintln(stdout, "输出：")
		fmt.Fprintln(stdout, strings.TrimSpace(report.Output))
	}
	if report.OK {
		return 0
	}
	return 1
}

type cliDoctorCompiler struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Family string `json:"family"`
	Path   string `json:"path"`
	BinDir string `json:"binDir,omitempty"`
	UV4    string `json:"uv4,omitempty"`
}

type cliDoctorReport struct {
	Version     string              `json:"version"`
	Revision    string              `json:"revision,omitempty"`
	Go          string              `json:"go"`
	OS          string              `json:"os"`
	Arch        string              `json:"arch"`
	ConfigDir   string              `json:"configDir,omitempty"`
	Compilers   []cliDoctorCompiler `json:"compilers"`
	Make        string              `json:"make,omitempty"`
	FlashTools  []FlashTool         `json:"flashTools"`
	WebDir      string              `json:"webDir,omitempty"`
	WebDirError string              `json:"webDirError,omitempty"`
}

func cliRunDoctor(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu doctor [--json]")
	}
	if cliMaybeHelp(parsed, "doctor", stdout) {
		return 0
	}
	ver := cliVersionInfo()
	report := cliDoctorReport{
		Version:    ver["version"],
		Revision:   ver["revision"],
		Go:         ver["go"],
		OS:         ver["os"],
		Arch:       ver["arch"],
		ConfigDir:  tileMCUConfigDir(),
		Compilers:  []cliDoctorCompiler{},
		FlashTools: DetectFlashTools(),
	}
	for _, c := range DetectCompilers() {
		if c == nil {
			continue
		}
		report.Compilers = append(report.Compilers, cliDoctorCompiler{
			Key: c.Key, Label: c.Label, Family: c.Family, Path: c.Path, BinDir: c.BinDir, UV4: c.UV4,
		})
	}
	report.Make = findMakeTool()
	if dir, err := resolveWebDir(""); err != nil {
		report.WebDirError = err.Error()
	} else {
		report.WebDir = dir
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		return 0
	}
	verLine := report.Version
	if report.Revision != "" {
		verLine += " (" + report.Revision + ")"
	}
	fmt.Fprintf(stdout, "TileMCU 环境检测\n")
	fmt.Fprintf(stdout, "版本：%s  Go：%s  平台：%s/%s\n", verLine, report.Go, report.OS, report.Arch)
	fmt.Fprintf(stdout, "配置目录：%s\n", report.ConfigDir)
	fmt.Fprintln(stdout, "\n编译器：")
	if len(report.Compilers) == 0 {
		fmt.Fprintln(stdout, "  未检测到可用编译器（可设置 TILEMCU_ARM_GCC 等环境变量或把编译器加入 PATH）")
	} else {
		for _, c := range report.Compilers {
			fmt.Fprintf(stdout, "  ✓ %-24s %s\n", c.Key, c.Path)
		}
	}
	fmt.Fprintln(stdout, "\n构建辅助：")
	if report.Make != "" {
		fmt.Fprintf(stdout, "  make: %s\n", report.Make)
	} else {
		fmt.Fprintln(stdout, "  make: 未检测到（固件构建需要 mingw32-make / make）")
	}
	fmt.Fprintln(stdout, "\n烧录工具：")
	if len(report.FlashTools) == 0 {
		fmt.Fprintln(stdout, "  未检测到（支持 STM32CubeProgrammer / ST-LINK / st-flash / OpenOCD / pyOCD / esptool）")
	} else {
		for _, t := range report.FlashTools {
			fmt.Fprintf(stdout, "  ✓ %-12s %s（%s）\n", t.ID, t.Name, t.Path)
		}
	}
	fmt.Fprintln(stdout, "\nWeb / WASM 资源：")
	if report.WebDir != "" {
		fmt.Fprintf(stdout, "  %s\n", report.WebDir)
	} else {
		fmt.Fprintf(stdout, "  未找到：%s\n", report.WebDirError)
	}
	return 0
}
