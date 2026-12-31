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
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type cliWatchTestEvent struct {
	Event      string          `json:"event"`
	Project    string          `json:"project"`
	Initial    bool            `json:"initial"`
	OK         *bool           `json:"ok"`
	DurationMS int64           `json:"durationMs"`
	IntervalMS int64           `json:"intervalMs"`
	DebounceMS int64           `json:"debounceMs"`
	Reason     string          `json:"reason"`
	Error      string          `json:"error"`
	Report     json.RawMessage `json:"report"`
}

func cliWatchTestEvents(t *testing.T, raw string) []cliWatchTestEvent {
	t.Helper()
	var events []cliWatchTestEvent
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev cliWatchTestEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("watch JSON line is not valid JSON: %v\nline=%s\nall=%s", err, line, raw)
		}
		events = append(events, ev)
	}
	return events
}

func cliWatchTestNewProject(t *testing.T, dir, name string) string {
	t.Helper()
	proj := filepath.Join(dir, name+".tilemcu")
	code, out, errOut := runCLIForTest(t, "new", "blink", proj)
	if code != 0 {
		t.Fatalf("new blink code=%d err=%q out=%s", code, errOut, out)
	}
	return proj
}

func cliWatchTestHasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func cliWatchTestArgValue(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

func cliWatchTestWait(t *testing.T, ch <-chan []string, what string) []string {
	t.Helper()
	select {
	case args := <-ch:
		return args
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		return nil
	}
}

func TestCLIWatchRebuildsOnSaveJSON(t *testing.T) {
	dir := t.TempDir()
	proj := cliWatchTestNewProject(t, dir, "watch_json")
	buildCh := make(chan []string, 8)
	var flashCalls atomic.Int32
	graph := cliRunGraph{
		Build: func(args []string, stdout, stderr io.Writer) int {
			buildCh <- append([]string(nil), args...)
			fmt.Fprint(stdout, `{"ok": true, "message": "编译成功", "firmware": [{"name": "app.bin", "path": "app.bin", "kind": "bin", "bytes": 1024}]}`)
			return 0
		},
		Flash: func(args []string, stdout, stderr io.Writer) int {
			flashCalls.Add(1)
			fmt.Fprint(stdout, `{"ok": true, "message": "烧录成功"}`)
			return 0
		},
		Monitor: func(args []string, stdout, stderr io.Writer) int {
			t.Errorf("monitor must not run in watch mode")
			return 1
		},
	}
	runner := func(args []string, stdout, stderr io.Writer) int {
		return cliRunRunWith(args, stdout, stderr, graph)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var outBuf, errBuf bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- cliRunWatchWith(ctx, []string{proj, "--json", "--interval", "20ms", "--debounce", "15ms"}, &outBuf, &errBuf, runner)
	}()
	first := cliWatchTestWait(t, buildCh, "initial build")
	if !cliWatchTestHasArg(first, "--json") || cliWatchTestHasArg(first, "--syntax-only") {
		t.Fatalf("initial build args wrong: %v", first)
	}
	if watchArgs := cliWatchRunArgs(cliWatchOptions{ProjectPath: proj, JSON: true}); !cliWatchTestHasArg(watchArgs, "--no-flash") || !cliWatchTestHasArg(watchArgs, "--json") {
		t.Fatalf("default watch args must include --no-flash/--json: %v", watchArgs)
	}
	// A saved change (even whitespace) must trigger another full run.
	raw, err := os.ReadFile(proj)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proj, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	second := cliWatchTestWait(t, buildCh, "rebuild after save")
	if !cliWatchTestHasArg(second, "--json") || cliWatchTestHasArg(second, "--syntax-only") {
		t.Fatalf("rebuild args wrong: %v", second)
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("watch exit code=%d err=%q out=%s", code, errBuf.String(), outBuf.String())
		}
	case <-time.After(4 * time.Second):
		t.Fatal("watch did not stop after cancel")
	}
	if flashCalls.Load() != 0 {
		t.Fatalf("watch without --flash must not flash, got %d calls", flashCalls.Load())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("unexpected stderr in JSON watch mode: %q", errBuf.String())
	}
	events := cliWatchTestEvents(t, outBuf.String())
	if len(events) < 4 {
		t.Fatalf("expected watching + 2 builds + stopped events, got %d: %+v", len(events), events)
	}
	if events[0].Event != "watching" || events[0].Project != proj || events[0].IntervalMS != 20 || events[0].DebounceMS != 15 {
		t.Fatalf("unexpected watching event: %+v", events[0])
	}
	var builds []cliWatchTestEvent
	for _, ev := range events {
		if ev.Event == "build" {
			builds = append(builds, ev)
		}
	}
	if len(builds) != 2 {
		t.Fatalf("expected 2 build events, got %d: %+v", len(builds), events)
	}
	if !builds[0].Initial || builds[1].Initial {
		t.Fatalf("only first build should be marked initial: %+v", builds)
	}
	for _, ev := range builds {
		if ev.OK == nil || !*ev.OK || len(ev.Report) == 0 || ev.Error != "" {
			t.Fatalf("unexpected build event: %+v (report=%s)", ev, string(ev.Report))
		}
		if !json.Valid(ev.Report) || !strings.Contains(string(ev.Report), `"ok":true`) {
			t.Fatalf("build event report not usable: %s", string(ev.Report))
		}
	}
	last := events[len(events)-1]
	if last.Event != "stopped" || last.Reason != "canceled" {
		t.Fatalf("expected stopped event, got %+v", last)
	}
}

func TestCLIWatchHumanModeContinuesAfterFailures(t *testing.T) {
	dir := t.TempDir()
	proj := cliWatchTestNewProject(t, dir, "watch_human")
	callCh := make(chan []string, 8)
	calls := 0
	runner := func(args []string, stdout, stderr io.Writer) int {
		callCh <- append([]string(nil), args...)
		calls++
		if calls == 1 {
			fmt.Fprintln(stderr, "模拟：编译失败，未找到 arm-none-eabi-gcc")
			return 1
		}
		fmt.Fprintln(stdout, "模拟：编译成功")
		return 0
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var outBuf, errBuf bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- cliRunWatchWith(ctx, []string{proj, "--interval", "20ms", "--debounce", "15ms"}, &outBuf, &errBuf, runner)
	}()
	first := cliWatchTestWait(t, callCh, "initial human build")
	if !cliWatchTestHasArg(first, "--no-flash") {
		t.Fatalf("default watch should pass --no-flash: %v", first)
	}
	raw, err := os.ReadFile(proj)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proj, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	cliWatchTestWait(t, callCh, "human rebuild after failure")
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("watch exit code=%d", code)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("watch did not stop after cancel")
	}
	text := outBuf.String()
	for _, want := range []string{"正在监听", "初始构建", "构建失败", "继续监听", "检测到修改", "构建通过", "监听结束"} {
		if !strings.Contains(text, want) {
			t.Fatalf("human watch output missing %q:\n%s", want, text)
		}
	}
	if !strings.Contains(errBuf.String(), "模拟：编译失败") {
		t.Fatalf("runner stderr was not forwarded: %q", errBuf.String())
	}
}

func TestCLIWatchFlashAndSyntaxForwarding(t *testing.T) {
	t.Run("flash", func(t *testing.T) {
		dir := t.TempDir()
		proj := cliWatchTestNewProject(t, dir, "watch_flash")
		buildCh := make(chan []string, 4)
		flashCh := make(chan []string, 4)
		graph := cliRunGraph{
			Build: func(args []string, stdout, stderr io.Writer) int {
				buildCh <- append([]string(nil), args...)
				fmt.Fprint(stdout, `{"ok": true, "message": "编译成功"}`)
				return 0
			},
			Flash: func(args []string, stdout, stderr io.Writer) int {
				flashCh <- append([]string(nil), args...)
				fmt.Fprint(stdout, `{"ok": true, "message": "烧录成功", "tool": "ST-LINK", "toolId": "stlink"}`)
				return 0
			},
			Monitor: func(args []string, stdout, stderr io.Writer) int { return 1 },
		}
		runner := func(args []string, stdout, stderr io.Writer) int {
			return cliRunRunWith(args, stdout, stderr, graph)
		}
		var outBuf, errBuf bytes.Buffer
		code := cliRunWatchWith(context.Background(), []string{
			proj, "--json", "--flash", "--tool", "stlink", "--port", "COM7", "--baud", "115200",
			"--interval", "20ms", "--debounce", "10ms", "--duration", "120ms",
		}, &outBuf, &errBuf, runner)
		if code != 0 {
			t.Fatalf("watch --flash code=%d err=%q out=%s", code, errBuf.String(), outBuf.String())
		}
		buildArgs := cliWatchTestWait(t, buildCh, "flash build")
		flashArgs := cliWatchTestWait(t, flashCh, "flash call")
		if cliWatchTestHasArg(buildArgs, "--no-flash") {
			t.Fatalf("--flash must not pass --no-flash: %v", buildArgs)
		}
		if cliWatchTestArgValue(flashArgs, "--tool") != "stlink" || cliWatchTestArgValue(flashArgs, "--port") != "COM7" || cliWatchTestArgValue(flashArgs, "--baud") != "115200" {
			t.Fatalf("flash flags not forwarded: %v", flashArgs)
		}
		events := cliWatchTestEvents(t, outBuf.String())
		last := events[len(events)-1]
		if last.Event != "stopped" || last.Reason != "duration" {
			t.Fatalf("expected duration stop, got %+v", last)
		}
	})
	t.Run("syntax-only", func(t *testing.T) {
		dir := t.TempDir()
		proj := cliWatchTestNewProject(t, dir, "watch_syntax")
		buildCh := make(chan []string, 4)
		var flashCalls atomic.Int32
		graph := cliRunGraph{
			Build: func(args []string, stdout, stderr io.Writer) int {
				buildCh <- append([]string(nil), args...)
				fmt.Fprint(stdout, `{"ok": true, "message": "语法检查通过"}`)
				return 0
			},
			Flash: func(args []string, stdout, stderr io.Writer) int {
				flashCalls.Add(1)
				return 0
			},
			Monitor: func(args []string, stdout, stderr io.Writer) int { return 1 },
		}
		runner := func(args []string, stdout, stderr io.Writer) int {
			return cliRunRunWith(args, stdout, stderr, graph)
		}
		var outBuf, errBuf bytes.Buffer
		code := cliRunWatchWith(context.Background(), []string{
			proj, "--json", "--flash", "--syntax-only", "--interval", "20ms", "--duration", "80ms",
		}, &outBuf, &errBuf, runner)
		if code != 0 {
			t.Fatalf("watch --syntax-only code=%d err=%q", code, errBuf.String())
		}
		buildArgs := cliWatchTestWait(t, buildCh, "syntax build")
		if !cliWatchTestHasArg(buildArgs, "--syntax-only") || !cliWatchTestHasArg(buildArgs, "--json") {
			t.Fatalf("syntax-only args wrong: %v", buildArgs)
		}
		watchArgs := cliWatchRunArgs(cliWatchOptions{ProjectPath: proj, Flash: true, SyntaxOnly: true, JSON: true})
		if !cliWatchTestHasArg(watchArgs, "--syntax-only") || !cliWatchTestHasArg(watchArgs, "--no-flash") {
			t.Fatalf("syntax-only watch args must force --no-flash: %v", watchArgs)
		}
		if flashCalls.Load() != 0 {
			t.Fatalf("syntax-only must skip flash, got %d calls", flashCalls.Load())
		}
	})
}

func TestCLIWatchUsageAndHelp(t *testing.T) {
	code, out, errOut := runCLIForTest(t, "watch")
	if code != 2 || !strings.Contains(errOut, "工程文件") {
		t.Fatalf("watch missing project code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "watch", "a.tilemcu", "b.tilemcu")
	if code != 2 || !strings.Contains(errOut, "一个工程文件") {
		t.Fatalf("watch extra project code=%d err=%q", code, errOut)
	}
	code, out, errOut = runCLIForTest(t, "watch", "a.tilemcu", "--interval", "0")
	if code != 2 || !strings.Contains(errOut, "--interval") {
		t.Fatalf("watch bad interval code=%d err=%q", code, errOut)
	}
	code, out, errOut = runCLIForTest(t, "watch", "a.tilemcu", "--debounce", "abc")
	if code != 2 || !strings.Contains(errOut, "--debounce") {
		t.Fatalf("watch bad debounce code=%d err=%q", code, errOut)
	}
	code, out, errOut = runCLIForTest(t, "watch", "a.tilemcu", "--duration", "nope")
	if code != 2 || !strings.Contains(errOut, "--duration") {
		t.Fatalf("watch bad duration code=%d err=%q", code, errOut)
	}
	missing := filepath.Join(t.TempDir(), "missing.tilemcu")
	code, out, errOut = runCLIForTest(t, "watch", missing)
	if code != 1 || !strings.Contains(errOut, "无法读取工程文件") {
		t.Fatalf("watch missing file code=%d err=%q out=%s", code, errOut, out)
	}
	dir := t.TempDir()
	code, out, errOut = runCLIForTest(t, "watch", dir)
	if code != 1 || !strings.Contains(errOut, "工程文件") {
		t.Fatalf("watch directory code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "watch", "--help")
	if code != 0 || !strings.Contains(out, "tilemcu watch") || !strings.Contains(out, "--flash") {
		t.Fatalf("watch help code=%d out=%s err=%q", code, out, errOut)
	}
}
