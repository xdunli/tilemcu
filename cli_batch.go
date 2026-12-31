//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"text/tabwriter"
	"time"
)

// The batch command applies the same project engine as the single-project
// commands to a folder (or an explicit list) of .tilemcu files. It is meant
// for example libraries, CI checks and agents that maintain many projects at
// once: one scan discovers the files, a small worker pool processes them and
// the result is available as both readable text and stable JSON.

var cliBatchCommandSpec = cliCommandSpec{
	name: "batch", aliases: []string{"bulk"},
	usage:   "tilemcu batch <validate|fix|export|build> [目录或工程...] [--jobs N] [--fail-fast] [--out 目录] [--json]",
	summary: "批量校验、一键修复、导出或编译整个目录中的全部 .tilemcu 工程。",
	details: []string{
		"动作：validate 校验 / fix 自动修复 / export 导出工程 / build 编译固件",
		"目录会递归扫描（跳过 .git、node_modules 等目录）；不传路径时默认扫描当前目录",
		"多个路径可用空格或通配符传入；结果按工程路径稳定排序",
		"--jobs, -J       并发任务数（validate/fix/export 默认 4，build 默认 2，均不超过 CPU 核数）",
		"--fail-fast      遇到第一个失败后不再派发剩余工程（退出码仍为 1）",
		"--out, -o        输出根目录：export 必填；fix 指定时把修复后的工程复制到该目录，不覆盖原工程",
		"export 还支持 --target / --zip / --no-reports / --no-pin-txt / --no-pin-pdf / --with-devicetree / --with-wasm / --with-rtthread",
		"fix 还支持 --dry-run / --errors-only",
		"build 还支持 --syntax-only / --compiler / --verbose",
		"--json, -j       输出结构化 JSON（含每个工程的路径、状态、错误/警告、输出位置与耗时）",
	},
	examples: []string{
		"tilemcu batch validate D:\\examples",
		"tilemcu batch validate . --jobs 8 --json",
		"tilemcu batch export D:\\examples --out D:\\exports --target keil",
		"tilemcu batch build D:\\examples --syntax-only --jobs 4",
	},
}

func init() {
	cliCommandSpecs = append(cliCommandSpecs, cliBatchCommandSpec)
}

type cliBatchFile struct {
	Path string // absolute project path
	Root string // directory the relative output path is based on
	Rel  string // path relative to Root (used for --out layouts)
}

type cliBatchItem struct {
	Path         string              `json:"path"`
	Name         string              `json:"name,omitempty"`
	Chip         string              `json:"chip,omitempty"`
	OK           bool                `json:"ok"`
	Skipped      bool                `json:"skipped,omitempty"`
	Status       string              `json:"status"` // ok / failed / skipped
	Message      string              `json:"message,omitempty"`
	ErrorCount   int                 `json:"errorCount"`
	WarningCount int                 `json:"warningCount"`
	FixedCount   int                 `json:"fixedCount,omitempty"`
	Fixes        []cliFixApplied     `json:"fixes,omitempty"`
	Generated    int                 `json:"generatedFiles,omitempty"`
	OutputPath   string              `json:"outputPath,omitempty"`
	Saved        bool                `json:"saved,omitempty"`
	Issues       []cliIssue          `json:"issues,omitempty"`
	Warnings     []string            `json:"warnings,omitempty"`
	Diagnostics  []CompileDiagnostic `json:"diagnostics,omitempty"`
	Firmware     []FirmwareArtifact  `json:"firmware,omitempty"`
	Toolchain    string              `json:"toolchain,omitempty"`
	Output       string              `json:"output,omitempty"`
	DurationMS   int64               `json:"durationMs"`
}

type cliBatchReport struct {
	Action     string         `json:"action"`
	OK         bool           `json:"ok"`
	Total      int            `json:"total"`
	Passed     int            `json:"passed"`
	Failed     int            `json:"failed"`
	Skipped    int            `json:"skipped"`
	Jobs       int            `json:"jobs"`
	OutDir     string         `json:"outDir,omitempty"`
	DurationMS int64          `json:"durationMs"`
	Items      []cliBatchItem `json:"items"`
}

func cliBatchActionLabel(action string) string {
	switch action {
	case "validate", "check":
		return "校验"
	case "fix", "autofix":
		return "修复"
	case "export":
		return "导出"
	case "build", "compile":
		return "构建"
	}
	return action
}

func cliBatchNormalizeAction(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "validate", "check", "校验":
		return "validate"
	case "fix", "autofix", "修复":
		return "fix"
	case "export", "导出":
		return "export"
	case "build", "compile", "构建":
		return "build"
	}
	return ""
}

func cliBatchAbs(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

func cliBatchSkipDir(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".svn", ".hg", "node_modules", "vendor", ".idea", ".vscode", "__pycache__":
		return true
	}
	return strings.HasPrefix(name, ".") // hidden build/cache folders
}

// cliBatchDiscover expands directories, files and glob patterns into a stable,
// de-duplicated list of absolute .tilemcu paths.
func cliBatchDiscover(inputs []string) ([]cliBatchFile, []string) {
	var found []cliBatchFile
	var problems []string
	seen := map[string]bool{}
	addFile := func(path, root, rel string) {
		abs := cliBatchAbs(path)
		if !strings.EqualFold(filepath.Ext(abs), ".tilemcu") {
			problems = append(problems, fmt.Sprintf("%s 不是 .tilemcu 工程文件", path))
			return
		}
		if seen[abs] {
			return
		}
		seen[abs] = true
		found = append(found, cliBatchFile{Path: abs, Root: cliBatchAbs(root), Rel: filepath.Clean(rel)})
	}
	var scanDir func(dir string)
	scanDir = func(dir string) {
		absDir := cliBatchAbs(dir)
		_ = filepath.WalkDir(absDir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				problems = append(problems, fmt.Sprintf("无法读取 %s：%v", path, err))
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if path != absDir && cliBatchSkipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(d.Name()), ".tilemcu") {
				return nil
			}
			rel, err := filepath.Rel(absDir, path)
			if err != nil {
				rel = filepath.Base(path)
			}
			addFile(path, absDir, rel)
			return nil
		})
	}
	for _, raw := range inputs {
		input := strings.TrimSpace(raw)
		if input == "" {
			continue
		}
		if strings.ContainsAny(input, "*?[") {
			matches, err := filepath.Glob(input)
			if err != nil {
				problems = append(problems, fmt.Sprintf("无效的通配符 %q：%v", input, err))
				continue
			}
			if len(matches) == 0 {
				problems = append(problems, fmt.Sprintf("%q 没有匹配任何文件", input))
				continue
			}
			for _, m := range matches {
				if st, err := os.Stat(m); err == nil && st.IsDir() {
					scanDir(m)
				} else {
					parent := filepath.Dir(m)
					addFile(m, parent, filepath.Base(m))
				}
			}
			continue
		}
		st, err := os.Stat(input)
		if err != nil {
			problems = append(problems, fmt.Sprintf("无法读取 %s：%v", input, err))
			continue
		}
		if st.IsDir() {
			scanDir(input)
			continue
		}
		parent := filepath.Dir(input)
		addFile(input, parent, filepath.Base(input))
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Path < found[j].Path })
	return found, problems
}

func cliBatchUniqueDest(root string, rel string, used map[string]int, suffix string) string {
	rel = strings.TrimSuffix(rel, filepath.Ext(rel))
	base := filepath.Join(root, rel+suffix)
	key := strings.ToLower(filepath.Clean(base))
	n := used[key]
	used[key] = n + 1
	if n == 0 {
		return base
	}
	return filepath.Join(root, fmt.Sprintf("%s-%d%s", rel, n+1, suffix))
}

func cliBatchApplyFixFlags(opts *ExportOptions, parsed *cliParsedArgs) {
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
}

func cliBatchValidateOne(f cliBatchFile) cliBatchItem {
	item := cliBatchItem{Path: f.Path}
	p, err := cliLoadProject(f.Path)
	if err != nil {
		item.Message = err.Error()
		item.ErrorCount = 1
		return item
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	item.Name = work.Name
	item.Chip = work.Chip
	target := EffectiveExportTarget(work)
	if raw := strings.TrimSpace(work.Settings.TargetPlatform); raw != "" && canonicalExportTarget(raw) == "" {
		item.ErrorCount++
		item.Issues = append(item.Issues, cliIssue{Severity: "error", Message: "目标平台无效：" + raw})
	}
	rep := cliValidationReportForBatch(work)
	item.Issues = append(item.Issues, rep.Issues...)
	item.ErrorCount += rep.ErrorCount
	item.WarningCount = rep.WarningCount
	if reason := exportTargetUnavailableReason(work, target); reason != "" {
		item.ErrorCount++
		item.Issues = append(item.Issues, cliIssue{Severity: "error", Message: reason})
	}
	if item.ErrorCount == 0 {
		gen := GenerateProjectForTarget(work)
		if gen != nil {
			item.Generated = len(gen.Files)
			item.Warnings = append(item.Warnings, gen.Warnings...)
		}
	}
	item.WarningCount += len(item.Warnings)
	item.OK = item.ErrorCount == 0
	if item.OK {
		item.Message = fmt.Sprintf("通过（生成 %d 个文件，%d 条警告）", item.Generated, item.WarningCount)
	} else {
		item.Message = fmt.Sprintf("发现 %d 个错误，%d 条警告", item.ErrorCount, item.WarningCount)
	}
	return item
}

// cliValidationReportForBatch mirrors cliValidateReportFor but starts with an
// explicitly non-nil Issues slice so JSON always carries an array.
func cliValidationReportForBatch(p *Project) cliValidationReport {
	rep := cliValidateReportFor(p)
	if rep.Issues == nil {
		rep.Issues = []cliIssue{}
	}
	return rep
}

func cliBatchFixOne(f cliBatchFile, outDir, singleOut string, dryRun, errorsOnly bool) cliBatchItem {
	item := cliBatchItem{Path: f.Path}
	p, err := cliLoadProject(f.Path)
	if err != nil {
		item.Message = err.Error()
		item.ErrorCount = 1
		return item
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	item.Name = work.Name
	item.Chip = work.Chip
	fixes := cliAutoFixProject(work, errorsOnly)
	remaining := cliValidationReportForBatch(work)
	item.FixedCount = len(fixes)
	item.Fixes = fixes
	item.ErrorCount = remaining.ErrorCount
	item.WarningCount = remaining.WarningCount
	item.Issues = remaining.Issues
	dest := ""
	if outDir != "" {
		dest = filepath.Join(outDir, f.Rel)
	} else if singleOut != "" {
		dest = singleOut
	}
	if !dryRun && (len(fixes) > 0 || dest != "") {
		if dest != "" {
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				item.Message = "创建输出目录失败：" + err.Error()
				item.ErrorCount++
				return item
			}
		}
		saved, _, err := cliSaveEditedProject(work, f.Path, dest, false)
		if err != nil {
			item.Message = "保存修复后的工程失败：" + err.Error()
			item.ErrorCount++
			return item
		}
		item.Saved = true
		item.OutputPath = saved
	}
	item.OK = item.ErrorCount == 0
	if item.OK {
		if item.Saved {
			item.Message = fmt.Sprintf("修复 %d 处，已保存到 %s", item.FixedCount, item.OutputPath)
		} else if dryRun {
			item.Message = fmt.Sprintf("模拟修复 %d 处（未保存）", item.FixedCount)
		} else {
			item.Message = fmt.Sprintf("修复 %d 处，剩余错误 0", item.FixedCount)
		}
	} else {
		item.Message = fmt.Sprintf("已修复 %d 处，仍剩 %d 个错误、%d 条警告", item.FixedCount, item.ErrorCount, item.WarningCount)
	}
	return item
}

func cliBatchExportOne(f cliBatchFile, dest string, targetOverride string, zipMode, verbose bool, parsed *cliParsedArgs) cliBatchItem {
	item := cliBatchItem{Path: f.Path}
	p, err := cliLoadProject(f.Path)
	if err != nil {
		item.Message = err.Error()
		item.ErrorCount = 1
		return item
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	item.Name = work.Name
	item.Chip = work.Chip
	target := EffectiveExportTarget(work)
	if targetOverride != "" {
		target = targetOverride
	}
	if target == "" || canonicalExportTarget(target) == "" {
		item.Message = "不支持的导出目标：" + targetOverride
		item.ErrorCount = 1
		return item
	}
	if reason := exportTargetUnavailableReason(work, target); reason != "" {
		item.Message = reason
		item.ErrorCount = 1
		return item
	}
	work.Settings.TargetPlatform = target
	opts := ExportOptionsForProject(work)
	cliBatchApplyFixFlags(&opts, parsed)
	if zipMode {
		arc, err := BuildExportArchiveWithOptions(work, opts)
		if err != nil {
			item.Message = "导出失败：" + err.Error()
			item.ErrorCount = 1
			return item
		}
		if err := cliWriteFileAtomic(dest, arc.Data); err != nil {
			item.Message = "写入 ZIP 失败：" + err.Error()
			item.ErrorCount = 1
			return item
		}
		item.OutputPath = dest
		item.Generated = len(arc.Result.Files)
		item.Warnings = arc.Result.Warnings
		item.WarningCount = len(item.Warnings)
	} else {
		res, err := ExportProjectWithOptions(work, dest, opts)
		if err != nil {
			item.Message = "导出失败：" + err.Error()
			item.ErrorCount = 1
			return item
		}
		item.OutputPath = res.Dest
		item.Generated = len(res.Files)
		item.Warnings = res.Warnings
		item.WarningCount = len(item.Warnings)
	}
	item.OK = true
	item.Message = fmt.Sprintf("已导出 %d 个文件（%s）", item.Generated, ExportTargetLabel(target))
	return item
}

func cliBatchBuildOne(f cliBatchFile, preferred string, syntaxOnly, verbose bool) cliBatchItem {
	item := cliBatchItem{Path: f.Path}
	p, err := cliLoadProject(f.Path)
	if err != nil {
		item.Message = err.Error()
		item.ErrorCount = 1
		return item
	}
	item.Name = p.Name
	item.Chip = p.Chip
	pref := preferred
	if syntaxOnly && pref == "" {
		pref = "gcc"
	}
	res := CompileProject(p, pref)
	if res == nil {
		item.Message = "编译没有返回结果"
		item.ErrorCount = 1
		return item
	}
	item.OK = res.OK
	item.Message = res.Message
	item.ErrorCount = res.Errors
	item.WarningCount = res.Warnings
	item.Diagnostics = res.Diagnostics
	item.Firmware = res.Firmware
	item.Toolchain = res.Toolchain
	if verbose {
		item.Output = res.Output
	}
	if !item.OK && item.ErrorCount == 0 {
		item.ErrorCount = 1
	}
	return item
}

func cliRunBatch(args []string, stdout, stderr io.Writer) int {
	specs := cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"jobs": {name: "jobs", value: true}, "J": {name: "jobs", value: true},
		"fail-fast": {name: "fail-fast"},
		"out":       {name: "out", value: true}, "o": {name: "out", value: true}, "output": {name: "out", value: true},
		"target": {name: "target", value: true}, "t": {name: "target", value: true},
		"zip":             {name: "zip"},
		"no-reports":      {name: "no-reports"},
		"no-pin-txt":      {name: "no-pin-txt"},
		"no-pin-pdf":      {name: "no-pin-pdf"},
		"with-devicetree": {name: "with-devicetree"},
		"with-wasm":       {name: "with-wasm"},
		"with-rtthread":   {name: "with-rtthread"},
		"dry-run":         {name: "dry-run"},
		"errors-only":     {name: "errors-only"},
		"syntax-only":     {name: "syntax-only"},
		"compiler":        {name: "compiler", value: true}, "c": {name: "compiler", value: true},
		"verbose": {name: "verbose"}, "v": {name: "verbose"},
	})
	parsed, err := parseCLIArgs(args, specs)
	if err != nil {
		return cliUsageError(stderr, err.Error(), cliBatchCommandSpec.usage)
	}
	if cliMaybeHelp(parsed, "batch", stdout) {
		return 0
	}
	if len(parsed.positionals) == 0 {
		return cliUsageError(stderr, "缺少批处理动作（validate / fix / export / build）", cliBatchCommandSpec.usage)
	}
	action := cliBatchNormalizeAction(parsed.positionals[0])
	if action == "" {
		return cliUsageError(stderr, fmt.Sprintf("不支持的批处理动作 %q（可选 validate / fix / export / build）", parsed.positionals[0]), cliBatchCommandSpec.usage)
	}

	preferred, ok := cliValidCompiler(parsed.values["compiler"])
	if !ok {
		fmt.Fprintf(stderr, "错误：不支持的编译器 %q\n", parsed.values["compiler"])
		return 2
	}
	targetOverride := ""
	if targetArg := strings.TrimSpace(parsed.values["target"]); targetArg != "" {
		targetOverride = canonicalExportTarget(targetArg)
		if targetOverride == "" {
			fmt.Fprintf(stderr, "错误：不支持的导出目标 %q；运行 `tilemcu export --list-targets` 查看支持列表\n", targetArg)
			return 2
		}
	}
	if action != "export" && targetOverride != "" {
		return cliUsageError(stderr, "--target 只适用于 batch export", cliBatchCommandSpec.usage)
	}
	outArg := strings.TrimSpace(parsed.values["out"])
	zipMode := parsed.set["zip"]
	if zipMode && action != "export" {
		return cliUsageError(stderr, "--zip 只适用于 batch export", cliBatchCommandSpec.usage)
	}
	if action == "export" && outArg == "" {
		return cliUsageError(stderr, "batch export 需要 --out <输出根目录>", cliBatchCommandSpec.usage)
	}
	if action == "export" && strings.EqualFold(filepath.Ext(outArg), ".zip") {
		return cliUsageError(stderr, "batch export 的 --out 必须是目录；批量压缩请使用 --zip 并给出输出目录", cliBatchCommandSpec.usage)
	}

	jobs := 0
	if rawJobs := strings.TrimSpace(parsed.values["jobs"]); rawJobs != "" {
		n, err := strconv.Atoi(rawJobs)
		if err != nil || n < 1 {
			return cliUsageError(stderr, "--jobs 必须是大于 0 的整数", cliBatchCommandSpec.usage)
		}
		jobs = n
	}
	if jobs == 0 {
		cpus := runtime.NumCPU()
		if action == "build" {
			jobs = cpus / 2
			if jobs < 1 {
				jobs = 1
			}
			if jobs > 2 {
				jobs = 2
			}
		} else {
			jobs = cpus
			if jobs < 1 {
				jobs = 1
			}
			if jobs > 4 {
				jobs = 4
			}
		}
	}
	if jobs > 64 {
		jobs = 64
	}
	if jobs > len(parsed.positionals)+8 && jobs > runtime.NumCPU()*2 {
		jobs = runtime.NumCPU() * 2
		if jobs < 1 {
			jobs = 1
		}
	}

	inputs := parsed.positionals[1:]
	if len(inputs) == 0 {
		inputs = []string{"."}
	}
	files, discoverProblems := cliBatchDiscover(inputs)
	absOut := ""
	if outArg != "" {
		absOut = cliBatchAbs(outArg)
		if action == "export" {
			if err := os.MkdirAll(absOut, 0o755); err != nil {
				fmt.Fprintln(stderr, "错误：无法创建输出目录："+err.Error())
				return 1
			}
		}
	}
	singleOut := ""
	if action == "fix" && absOut != "" && len(files) == 1 && strings.EqualFold(filepath.Ext(absOut), ".tilemcu") {
		singleOut = absOut
		absOut = ""
		if err := os.MkdirAll(filepath.Dir(singleOut), 0o755); err != nil {
			fmt.Fprintln(stderr, "错误：无法创建输出目录："+err.Error())
			return 1
		}
	}

	dests := map[string]string{}
	if action == "export" {
		used := map[string]int{}
		for _, f := range files {
			if zipMode {
				dests[f.Path] = cliBatchUniqueDest(absOut, f.Rel, used, ".zip")
			} else {
				dests[f.Path] = cliBatchUniqueDest(absOut, f.Rel, used, "")
			}
		}
		for _, dest := range dests {
			parent := filepath.Dir(dest)
			if !zipMode {
				parent = dest
			}
			if err := os.MkdirAll(parent, 0o755); err != nil {
				fmt.Fprintln(stderr, "错误：无法创建输出目录："+err.Error())
				return 1
			}
		}
	}

	started := time.Now()
	items := make([]cliBatchItem, len(files))
	startMsg := "批量" + cliBatchActionLabel(action) + "："
	if len(files) > 0 && !parsed.set["json"] {
		startMsg += fmt.Sprintf("共 %d 个工程", len(files))
		if absOut != "" {
			startMsg += "，输出目录：" + absOut
		}
		fmt.Fprintln(stdout, startMsg)
	}

	failFast := parsed.set["fail-fast"]
	dryRun := parsed.set["dry-run"]
	errorsOnly := parsed.set["errors-only"]
	syntaxOnly := parsed.set["syntax-only"]
	verbose := parsed.set["verbose"]
	var failedFlag atomic.Bool
	if len(files) > 0 {
		if jobs > len(files) {
			jobs = len(files)
		}
		indexCh := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < jobs; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range indexCh {
					f := files[idx]
					if failFast && failedFlag.Load() {
						items[idx] = cliBatchItem{Path: f.Path, Skipped: true, Status: "skipped", Message: "前面已有失败，--fail-fast 跳过"}
						continue
					}
					itemStart := time.Now()
					var item cliBatchItem
					switch action {
					case "validate":
						item = cliBatchValidateOne(f)
					case "fix":
						item = cliBatchFixOne(f, absOut, singleOut, dryRun, errorsOnly)
					case "export":
						item = cliBatchExportOne(f, dests[f.Path], targetOverride, zipMode, verbose, parsed)
					case "build":
						item = cliBatchBuildOne(f, preferred, syntaxOnly, verbose)
					}
					item.Path = f.Path
					item.DurationMS = time.Since(itemStart).Milliseconds()
					if item.OK {
						item.Status = "ok"
					} else if item.Skipped {
						item.Status = "skipped"
					} else {
						item.Status = "failed"
					}
					if !item.OK && !item.Skipped {
						failedFlag.Store(true)
					}
					items[idx] = item
				}
			}()
		}
		for idx := range files {
			if failFast && failedFlag.Load() {
				f := files[idx]
				items[idx] = cliBatchItem{Path: f.Path, Skipped: true, Status: "skipped", Message: "前面已有失败，--fail-fast 跳过"}
				continue
			}
			indexCh <- idx
		}
		close(indexCh)
		wg.Wait()
	}

	report := cliBatchReport{
		Action:     action,
		Jobs:       jobs,
		OutDir:     absOut,
		Total:      len(files),
		Items:      items,
		DurationMS: time.Since(started).Milliseconds(),
	}
	if report.Items == nil {
		report.Items = []cliBatchItem{}
	}
	for _, item := range report.Items {
		switch {
		case item.Skipped:
			report.Skipped++
		case item.OK:
			report.Passed++
		default:
			report.Failed++
		}
	}
	report.OK = report.Failed == 0 && len(discoverProblems) == 0 && len(files) > 0

	if parsed.set["json"] {
		// Discovery problems are reported in stderr even in JSON mode so stdout
		// stays a single valid JSON document for scripts.
		for _, msg := range discoverProblems {
			fmt.Fprintln(stderr, "警告："+msg)
		}
		if len(files) == 0 {
			report.OK = false
		}
		cliWriteJSON(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}

	if len(discoverProblems) > 0 {
		for _, msg := range discoverProblems {
			fmt.Fprintln(stderr, "警告："+msg)
		}
	}
	if len(files) == 0 {
		fmt.Fprintln(stderr, "没有找到可处理的 .tilemcu 工程文件。")
		return 1
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	for _, item := range report.Items {
		tag := "[OK]"
		if item.Skipped {
			tag = "[SKIP]"
		} else if !item.OK {
			tag = "[FAIL]"
		}
		name := item.Name
		if strings.TrimSpace(name) == "" {
			name = filepath.Base(item.Path)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", tag, name, item.Message)
		if item.ErrorCount > 0 || item.WarningCount > 0 {
			fmt.Fprintf(tw, "\t\t路径：%s（错误 %d，警告 %d，耗时 %d ms）\n", item.Path, item.ErrorCount, item.WarningCount, item.DurationMS)
		} else {
			fmt.Fprintf(tw, "\t\t路径：%s（耗时 %d ms）\n", item.Path, item.DurationMS)
		}
	}
	_ = tw.Flush()
	summary := fmt.Sprintf("批量%s完成：共 %d 个工程，通过 %d 个，失败 %d 个", cliBatchActionLabel(action), report.Total, report.Passed, report.Failed)
	if report.Skipped > 0 {
		summary += fmt.Sprintf("，跳过 %d 个", report.Skipped)
	}
	summary += fmt.Sprintf("，并发 %d，耗时 %.2fs", report.Jobs, float64(report.DurationMS)/1000.0)
	fmt.Fprintln(stdout, summary)
	if report.OK {
		return 0
	}
	return 1
}
