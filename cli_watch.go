//go:build !js

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ---- watch: keep a dev loop running while the project file changes ----

const (
	cliWatchDefaultInterval = 300 * time.Millisecond
	cliWatchDefaultDebounce = 300 * time.Millisecond
)

type cliWatchRunner func(args []string, stdout, stderr io.Writer) int

type cliWatchOptions struct {
	ProjectPath string
	JSON        bool
	Flash       bool
	SyntaxOnly  bool
	Verbose     bool
	Compiler    string
	Tool        string
	Port        string
	Baud        string
	Interval    time.Duration
	Debounce    time.Duration
	Duration    time.Duration
}

type cliWatchEvent struct {
	Event      string          `json:"event"`
	Time       string          `json:"time"`
	Project    string          `json:"project,omitempty"`
	Initial    bool            `json:"initial,omitempty"`
	OK         *bool           `json:"ok,omitempty"`
	DurationMS int64           `json:"durationMs,omitempty"`
	IntervalMS int64           `json:"intervalMs,omitempty"`
	DebounceMS int64           `json:"debounceMs,omitempty"`
	Reason     string          `json:"reason,omitempty"`
	Error      string          `json:"error,omitempty"`
	Report     json.RawMessage `json:"report,omitempty"`
}

// cliRunWatch implements `tilemcu watch`: it builds once, then watches the
// .tilemcu file and re-runs validate -> build (-> flash when requested) after
// each saved change. Failed builds never stop the loop.
func cliRunWatch(args []string, stdout, stderr io.Writer) int {
	return cliRunWatchWith(context.Background(), args, stdout, stderr, cliRunWatchDefaultRunner)
}

func cliRunWatchDefaultRunner(args []string, stdout, stderr io.Writer) int {
	return cliRunRunWith(args, stdout, stderr, cliRunDefaultGraph)
}

func cliRunWatchWith(ctx context.Context, args []string, stdout, stderr io.Writer, runner cliWatchRunner) int {
	opts, usage, err := cliParseWatchArgs(args, stdout)
	if err != nil {
		return cliUsageError(stderr, err.Error(), usage)
	}
	if usage == "" {
		return 0 // --help
	}
	absPath := opts.ProjectPath
	if abs, e := filepath.Abs(opts.ProjectPath); e == nil {
		absPath = abs
	}
	opts.ProjectPath = absPath
	st, err := os.Stat(absPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误：无法读取工程文件："+err.Error())
		return 1
	}
	if st.IsDir() {
		fmt.Fprintln(stderr, "错误：watch 需要指定 .tilemcu 工程文件，而不是目录")
		return 1
	}
	baseline := cliWatchFileSig(st)
	jsonMode := opts.JSON
	writeEvent := func(ev cliWatchEvent) {
		ev.Time = time.Now().Format("15:04:05")
		ev.Project = opts.ProjectPath
		raw, e := json.Marshal(ev)
		if e == nil {
			_, _ = fmt.Fprintln(stdout, string(raw))
		}
	}
	runOnce := func(initial bool) {
		start := time.Now()
		if jsonMode {
			runArgs := cliWatchRunArgs(opts)
			var outBuf, errBuf bytes.Buffer
			code := runner(runArgs, &outBuf, &errBuf)
			elapsed := time.Since(start)
			ev := cliWatchEvent{
				Event:      "build",
				Initial:    initial,
				DurationMS: elapsed.Milliseconds(),
			}
			ok := code == 0
			ev.OK = &ok
			raw := bytes.TrimSpace(outBuf.Bytes())
			if len(raw) > 0 && json.Valid(raw) {
				var compact bytes.Buffer
				if json.Compact(&compact, raw) == nil {
					ev.Report = json.RawMessage(compact.Bytes())
				}
				if !ok {
					var summary struct {
						Error string `json:"error"`
					}
					if json.Unmarshal(raw, &summary) == nil {
						ev.Error = summary.Error
					}
				}
			} else if !ok {
				ev.Error = cliWatchFirstLine(errBuf.String())
				if ev.Error == "" {
					ev.Error = cliWatchFirstLine(string(raw))
				}
			}
			if !ok {
				if ev.Error == "" {
					ev.Error = "构建失败"
				}
			} else {
				ev.Error = ""
			}
			writeEvent(ev)
			return
		}
		if initial {
			fmt.Fprintf(stdout, "初始构建（%s）…\n", opts.ProjectPath)
		} else {
			fmt.Fprintf(stdout, "\n[%s] 检测到修改，重新校验并编译…\n", time.Now().Format("15:04:05"))
		}
		runArgs := cliWatchRunArgs(opts)
		code := runner(runArgs, stdout, stderr)
		elapsed := time.Since(start)
		if code == 0 {
			fmt.Fprintf(stdout, "[%s] 构建通过（%.1fs），等待下次修改…\n", time.Now().Format("15:04:05"), elapsed.Seconds())
		} else {
			fmt.Fprintf(stdout, "[%s] 构建失败（%.1fs），继续监听，修改保存后自动重试…\n", time.Now().Format("15:04:05"), elapsed.Seconds())
		}
	}

	if jsonMode {
		writeEvent(cliWatchEvent{
			Event:      "watching",
			IntervalMS: opts.Interval.Milliseconds(),
			DebounceMS: opts.Debounce.Milliseconds(),
		})
	} else {
		fmt.Fprintf(stdout, "正在监听：%s\n保存工程文件后自动重新校验并编译%s，Ctrl+C 停止。\n", opts.ProjectPath, cliWatchFlashLabel(opts))
	}

	// Build once right away so the user gets feedback without touching the file.
	runOnce(true)

	ticker := time.NewTicker(opts.Interval)
	defer ticker.Stop()
	var durationC <-chan time.Time
	if opts.Duration > 0 {
		timer := time.NewTimer(opts.Duration)
		defer timer.Stop()
		durationC = timer.C
	}
	lastStatErr := ""
	stop := func(reason string) int {
		if jsonMode {
			writeEvent(cliWatchEvent{Event: "stopped", Reason: reason})
		} else {
			fmt.Fprintf(stdout, "\n监听结束（%s）。\n", cliWatchReasonLabel(reason))
		}
		return 0
	}
	for {
		select {
		case <-ctx.Done():
			return stop("canceled")
		case <-durationC:
			return stop("duration")
		case <-ticker.C:
			info, err := os.Stat(opts.ProjectPath)
			if err != nil {
				msg := "无法读取工程文件：" + err.Error()
				if msg != lastStatErr {
					lastStatErr = msg
					if jsonMode {
						writeEvent(cliWatchEvent{Event: "error", Error: msg})
					} else {
						fmt.Fprintln(stderr, "警告："+msg)
					}
				}
				continue
			}
			lastStatErr = ""
			sig := cliWatchFileSig(info)
			if sig == baseline {
				continue
			}
			// Wait for the writer to settle so one save triggers one build.
			if opts.Debounce > 0 {
				t := time.NewTimer(opts.Debounce)
				select {
				case <-ctx.Done():
					t.Stop()
					return stop("canceled")
				case <-durationC:
					t.Stop()
					return stop("duration")
				case <-t.C:
				}
			}
			info, err = os.Stat(opts.ProjectPath)
			if err != nil {
				msg := "无法读取工程文件：" + err.Error()
				if msg != lastStatErr {
					lastStatErr = msg
					if jsonMode {
						writeEvent(cliWatchEvent{Event: "error", Error: msg})
					} else {
						fmt.Fprintln(stderr, "警告："+msg)
					}
				}
				baseline = sig
				continue
			}
			baseline = cliWatchFileSig(info)
			runOnce(false)
		}
	}
}

func cliWatchRunArgs(opts cliWatchOptions) []string {
	args := []string{opts.ProjectPath}
	if opts.SyntaxOnly {
		args = append(args, "--syntax-only")
	}
	if strings.TrimSpace(opts.Compiler) != "" {
		args = append(args, "--compiler", strings.TrimSpace(opts.Compiler))
	}
	if opts.Verbose {
		args = append(args, "--verbose")
	}
	if opts.Flash && !opts.SyntaxOnly {
		if strings.TrimSpace(opts.Tool) != "" {
			args = append(args, "--tool", strings.TrimSpace(opts.Tool))
		}
		if strings.TrimSpace(opts.Port) != "" {
			args = append(args, "--port", strings.TrimSpace(opts.Port))
		}
		if strings.TrimSpace(opts.Baud) != "" {
			args = append(args, "--baud", strings.TrimSpace(opts.Baud))
		}
	} else {
		args = append(args, "--no-flash")
	}
	if opts.JSON {
		args = append(args, "--json")
	}
	return args
}

func cliWatchFlashLabel(opts cliWatchOptions) string {
	if !opts.Flash || opts.SyntaxOnly {
		return "（不烧录，需要自动烧录请加 --flash）"
	}
	return "并在通过后烧录"
}

func cliWatchReasonLabel(reason string) string {
	switch reason {
	case "duration":
		return "已达到指定时长"
	case "canceled":
		return "已停止"
	default:
		return reason
	}
}

func cliWatchFileSig(info os.FileInfo) string {
	return strconv.FormatInt(info.ModTime().UnixNano(), 10) + ":" + strconv.FormatInt(info.Size(), 10)
}

func cliWatchFirstLine(s string) string {
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func cliWatchParseMillis(raw, flag string, def time.Duration) (time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return def, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if f <= 0 {
			return 0, fmt.Errorf("%s 必须大于 0", flag)
		}
		return time.Duration(f * float64(time.Millisecond)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("无效的 %s %q（示例：300ms / 1s）", flag, raw)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s 必须大于 0", flag)
	}
	return d, nil
}

func cliWatchParseDebounce(raw string) (time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return cliWatchDefaultDebounce, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if f < 0 {
			return 0, fmt.Errorf("--debounce 不能为负数")
		}
		return time.Duration(f * float64(time.Millisecond)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("无效的 --debounce %q（示例：300ms / 0.5s）", raw)
	}
	if d < 0 {
		return 0, fmt.Errorf("--debounce 不能为负数")
	}
	return d, nil
}

// cliParseWatchArgs returns usage == "" only when --help was printed and the
// caller should exit 0.
func cliParseWatchArgs(args []string, stdout io.Writer) (cliWatchOptions, string, error) {
	const usage = "tilemcu watch <工程.tilemcu> [--flash] [--syntax-only] [--interval 300ms] [--debounce 300ms] [--duration 10m] [--json]"
	var opts cliWatchOptions
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"flash":       {name: "flash"},
		"syntax-only": {name: "syntax-only"},
		"verbose":     {name: "verbose"}, "v": {name: "verbose"},
		"compiler": {name: "compiler", value: true}, "c": {name: "compiler", value: true},
		"tool":     {name: "tool", value: true},
		"port":     {name: "port", value: true},
		"baud":     {name: "baud", value: true},
		"interval": {name: "interval", value: true},
		"debounce": {name: "debounce", value: true},
		"duration": {name: "duration", value: true},
	}))
	if err != nil {
		return opts, usage, err
	}
	if cliMaybeHelp(parsed, "watch", stdout) {
		return opts, "", nil
	}
	if len(parsed.positionals) != 1 {
		return opts, usage, fmt.Errorf("需要且只能指定一个工程文件")
	}
	opts.ProjectPath = strings.TrimSpace(parsed.positionals[0])
	opts.JSON = cliBoolFlag(parsed, "json")
	opts.Flash = cliBoolFlag(parsed, "flash")
	opts.SyntaxOnly = cliBoolFlag(parsed, "syntax-only")
	opts.Verbose = cliBoolFlag(parsed, "verbose")
	opts.Compiler = strings.TrimSpace(parsed.values["compiler"])
	opts.Tool = strings.TrimSpace(parsed.values["tool"])
	opts.Port = strings.TrimSpace(parsed.values["port"])
	opts.Baud = strings.TrimSpace(parsed.values["baud"])
	opts.Interval, err = cliWatchParseMillis(parsed.values["interval"], "--interval", cliWatchDefaultInterval)
	if err != nil {
		return opts, usage, err
	}
	opts.Debounce, err = cliWatchParseDebounce(parsed.values["debounce"])
	if err != nil {
		return opts, usage, err
	}
	opts.Duration, err = cliParseMonitorDuration(parsed.values["duration"])
	if err != nil {
		return opts, usage, err
	}
	return opts, usage, nil
}
