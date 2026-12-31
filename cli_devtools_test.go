//go:build !js

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cliTestComposeSpec(t *testing.T, dir, name string, spec map[string]interface{}) string {
	t.Helper()
	specPath := filepath.Join(dir, name+".spec.json")
	projPath := filepath.Join(dir, name+".tilemcu")
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLIForTest(t, "compose", specPath, projPath)
	if code != 0 {
		t.Fatalf("compose %s code=%d err=%q out=%s", name, code, errOut, out)
	}
	return projPath
}

func TestCLIFixAutoRepair(t *testing.T) {
	dir := t.TempDir()
	conflict := cliTestComposeSpec(t, dir, "conflict", map[string]interface{}{
		"name": "fix_demo",
		"chip": "STM32F103C8T6",
		"routines": []interface{}{
			map[string]interface{}{
				"id": "main", "name": "主程序",
				"blocks": []interface{}{
					map[string]interface{}{"id": "i2c", "type": "i2c.init", "params": map[string]interface{}{"instance": "I2C1", "scl": "PB6", "sda": "PB7"}},
					map[string]interface{}{"id": "led", "type": "gpio.init", "params": map[string]interface{}{"pin": "PB6"}},
				},
			},
		},
	})
	before, err := os.ReadFile(conflict)
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLIForTest(t, "validate", conflict, "--json")
	if code == 0 && strings.Contains(out, "\"errorCount\": 0") {
		t.Fatalf("conflict project should fail validation: %s", out)
	}
	_ = errOut

	code, out, errOut = runCLIForTest(t, "fix", conflict, "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("fix dry-run code=%d err=%q out=%s", code, errOut, out)
	}
	var dry cliFixReport
	if err := json.Unmarshal([]byte(out), &dry); err != nil {
		t.Fatalf("decode dry-run report: %v\n%s", err, out)
	}
	if !dry.DryRun || dry.Saved || dry.FixedCount == 0 || !dry.OK || dry.Remaining.ErrorCount != 0 {
		t.Fatalf("unexpected dry-run report: %+v", dry)
	}
	unchanged, _ := os.ReadFile(conflict)
	if string(unchanged) != string(before) {
		t.Fatalf("--dry-run must not modify project file")
	}

	code, out, errOut = runCLIForTest(t, "fix", conflict, "--json")
	if code != 0 {
		t.Fatalf("fix code=%d err=%q out=%s", code, errOut, out)
	}
	var rep cliFixReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode fix report: %v\n%s", err, out)
	}
	if rep.FixedCount == 0 || !rep.Saved || rep.OutputPath == "" || !rep.OK || rep.Remaining.ErrorCount != 0 {
		t.Fatalf("unexpected fix report: %+v", rep)
	}
	after, _ := os.ReadFile(conflict)
	if string(after) == string(before) {
		t.Fatalf("fix should save repaired project")
	}
	p, err := OpenProjectFile(conflict)
	if err != nil {
		t.Fatal(err)
	}
	if vr := cliValidateReportFor(p); vr.ErrorCount != 0 {
		t.Fatalf("repaired project still has errors: %+v", vr)
	}

	// A second fix is a no-op and does not rewrite the file.
	code, out, errOut = runCLIForTest(t, "fix", conflict, "--json")
	if code != 0 {
		t.Fatalf("second fix code=%d err=%q", code, errOut)
	}
	var noop cliFixReport
	if err := json.Unmarshal([]byte(out), &noop); err != nil {
		t.Fatal(err)
	}
	if noop.FixedCount != 0 || noop.Saved || !noop.OK {
		t.Fatalf("second fix should be a no-op: %+v", noop)
	}

	// Warning-level fixes are skipped by --errors-only and handled by default.
	warnPath := filepath.Join(dir, "warn.tilemcu")
	wp := NewProject("warn_demo", "STM32F103C8T6")
	wp.Main().Blocks = append(wp.Main().Blocks, &Block{
		ID: "b1", Type: "call.routine", Label: "调用不存在的子程序", Params: map[string]string{"routine": "missing"},
	})
	if _, _, err := SaveProjectFile(warnPath, wp); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLIForTest(t, "fix", warnPath, "--errors-only", "--json")
	if code != 0 {
		t.Fatalf("fix errors-only code=%d err=%q out=%s", code, errOut, out)
	}
	var warnOnly cliFixReport
	if err := json.Unmarshal([]byte(out), &warnOnly); err != nil {
		t.Fatal(err)
	}
	if warnOnly.FixedCount != 0 || !warnOnly.OK || warnOnly.Remaining.WarningCount == 0 {
		t.Fatalf("errors-only should leave warning untouched: %+v", warnOnly)
	}
	code, out, errOut = runCLIForTest(t, "fix", warnPath, "--json")
	if code != 0 {
		t.Fatalf("fix warn code=%d err=%q out=%s", code, errOut, out)
	}
	var warnFixed cliFixReport
	if err := json.Unmarshal([]byte(out), &warnFixed); err != nil {
		t.Fatal(err)
	}
	if warnFixed.FixedCount != 1 || !warnFixed.Fixes[0].Deleted || warnFixed.Remaining.WarningCount != 0 {
		t.Fatalf("warning fix unexpected: %+v", warnFixed)
	}

	code, _, errOut = runCLIForTest(t, "fix", filepath.Join(dir, "missing.tilemcu"))
	if code != 1 || !strings.Contains(errOut, "无法读取工程文件") {
		t.Fatalf("fix missing code=%d err=%q", code, errOut)
	}
}

func TestCLIDiffStructural(t *testing.T) {
	dir := t.TempDir()
	aPath := cliTestComposeSpec(t, dir, "diff_a", map[string]interface{}{
		"name": "diff_a", "chip": "STM32F103C8T6", "target": "keil",
		"routines": []interface{}{
			map[string]interface{}{
				"id": "main", "name": "主程序",
				"blocks": []interface{}{
					map[string]interface{}{"id": "oled", "type": "oled.init", "params": map[string]interface{}{"interface": "I2C", "bus": "I2C1"}},
					map[string]interface{}{"id": "show", "type": "oled.show", "params": map[string]interface{}{"text": "Hi", "font": "16x16"}},
				},
				"edges": []interface{}{[]interface{}{"oled", "show"}},
			},
		},
		"variables": []interface{}{map[string]interface{}{"name": "count", "type": "int", "init": "0"}},
	})
	bPath := filepath.Join(dir, "diff_b.tilemcu")
	raw, err := os.ReadFile(aPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"update-block", bPath, "show", "--param", "text=Hello"},
		{"add-block", bPath, "flow.delay", "--id", "delay", "--param", "ms=100"},
		{"connect", bPath, "show:out", "delay:in"},
		{"add-var", bPath, "temp", "--type", "float", "--init", "0.0"},
		{"add-routine", bPath, "--id", "sub_flow", "--name", "子流程"},
		{"set-project", bPath, "--name", "diff_b", "--target", "cmake"},
	} {
		code, out, errOut := runCLIForTest(t, args...)
		if code != 0 {
			t.Fatalf("%v code=%d err=%q out=%s", args, code, errOut, out)
		}
	}

	code, out, errOut := runCLIForTest(t, "diff", aPath, bPath, "--json")
	if code != 0 {
		t.Fatalf("diff code=%d err=%q out=%s", code, errOut, out)
	}
	var rep cliDiffReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode diff: %v\n%s", err, out)
	}
	if rep.Same || rep.Counts["total"] == 0 {
		t.Fatalf("expected diff: %+v", rep)
	}
	if rep.Counts["settings"] < 2 || rep.Counts["routines"] < 1 || rep.Counts["blocks"] < 1 ||
		rep.Counts["params"] < 1 || rep.Counts["edges"] < 1 || rep.Counts["variables"] < 1 {
		t.Fatalf("missing diff categories: %v", rep.Counts)
	}
	foundText := false
	for _, c := range rep.Changes {
		if c.Kind == "param_changed" && c.Field == "text" && c.Before == "Hi" && c.After == "Hello" {
			foundText = true
		}
	}
	if !foundText {
		t.Fatalf("text param change missing: %+v", rep.Changes)
	}

	code, out, _ = runCLIForTest(t, "diff", aPath, aPath, "--json")
	if code != 0 {
		t.Fatalf("same diff code=%d", code)
	}
	var same cliDiffReport
	if err := json.Unmarshal([]byte(out), &same); err != nil {
		t.Fatal(err)
	}
	if !same.Same || same.Counts["total"] != 0 || len(same.Changes) != 0 {
		t.Fatalf("identical projects reported different: %+v", same)
	}
	code, out, _ = runCLIForTest(t, "diff", aPath, bPath, "--exit-code", "--json")
	if code != 1 || !strings.Contains(out, "\"same\": false") {
		t.Fatalf("diff --exit-code code=%d out=%s", code, out[:minInt(200, len(out))])
	}
	code, _, _ = runCLIForTest(t, "diff", aPath, aPath, "--exit-code")
	if code != 0 {
		t.Fatalf("same --exit-code should return 0, got %d", code)
	}
	code, out, _ = runCLIForTest(t, "diff", aPath, bPath)
	if code != 0 || !strings.Contains(out, "发现") || !strings.Contains(out, "Hello") {
		t.Fatalf("diff text code=%d out=%s", code, out)
	}
	code, _, errOut = runCLIForTest(t, "diff", aPath)
	if code != 2 || !strings.Contains(errOut, "两个工程文件") {
		t.Fatalf("diff missing arg code=%d err=%q", code, errOut)
	}
}

type cliRunStubState struct {
	buildArgs   []string
	flashArgs   []string
	monitorArgs []string
	buildCalls  int
	flashCalls  int
	monCalls    int
}

func cliRunStubGraph(state *cliRunStubState, buildOK, flashOK, monOK bool) cliRunGraph {
	return cliRunGraph{
		Build: func(args []string, stdout, stderr io.Writer) int {
			state.buildCalls++
			state.buildArgs = append([]string(nil), args...)
			if !buildOK {
				fmt.Fprint(stdout, `{"ok": false, "message": "编译失败"}`)
				return 1
			}
			fmt.Fprint(stdout, `{"ok": true, "message": "编译成功", "firmware": [{"name": "app.bin", "path": "app.bin", "kind": "bin", "bytes": 1024}]}`)
			return 0
		},
		Flash: func(args []string, stdout, stderr io.Writer) int {
			state.flashCalls++
			state.flashArgs = append([]string(nil), args...)
			if !flashOK {
				fmt.Fprint(stdout, `{"ok": false, "message": "未检测到 ST-LINK"}`)
				return 1
			}
			fmt.Fprint(stdout, `{"ok": true, "message": "烧录成功", "tool": "ST-LINK", "toolId": "stlink"}`)
			return 0
		},
		Monitor: func(args []string, stdout, stderr io.Writer) int {
			state.monCalls++
			state.monitorArgs = append([]string(nil), args...)
			if !monOK {
				fmt.Fprint(stdout, `{"ok": false, "error": "打开串口失败"}`)
				return 1
			}
			fmt.Fprint(stdout, `{"ok": true, "port": "COM3", "reason": "eof", "bytesRead": 12, "text": "state ok\n"}`)
			return 0
		},
	}
}

func cliTestHasArgPair(args []string, flag, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == value {
			return true
		}
	}
	return false
}

func TestCLIRunPipeline(t *testing.T) {
	dir := t.TempDir()
	projectPath := filepath.Join(dir, "blink.tilemcu")
	if code, out, errOut := runCLIForTest(t, "new", "blink", projectPath, "--force"); code != 0 {
		t.Fatalf("new blink code=%d err=%q out=%s", code, errOut, out)
	}

	var state cliRunStubState
	graph := cliRunStubGraph(&state, true, true, true)
	code, out, errOut := runCLIForTestWithRunner(t, graph, "run", projectPath, "--json")
	if code != 0 {
		t.Fatalf("run success code=%d err=%q out=%s", code, errOut, out)
	}
	var rep cliRunReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode run report: %v\n%s", err, out)
	}
	if !rep.OK || rep.Build == nil || !rep.Build.OK || rep.Flash == nil || !rep.Flash.OK || state.buildCalls != 1 || state.flashCalls != 1 || state.monCalls != 0 {
		t.Fatalf("unexpected run report=%+v state=%+v", rep, state)
	}
	if !strings.Contains(strings.Join(state.buildArgs, " "), "--json") {
		t.Fatalf("build args missing --json: %v", state.buildArgs)
	}
	if len(rep.Stages) != 3 {
		t.Fatalf("stages=%+v", rep.Stages)
	}

	// --syntax-only builds only and skips both flash and monitor.
	state = cliRunStubState{}
	graph = cliRunStubGraph(&state, true, true, true)
	code, out, errOut = runCLIForTestWithRunner(t, graph, "run", projectPath, "--syntax-only", "--monitor", "--json")
	if code != 0 {
		t.Fatalf("run syntax-only code=%d err=%q out=%s", code, errOut, out)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.OK || state.flashCalls != 0 || state.monCalls != 1 {
		t.Fatalf("syntax-only flow state=%+v rep=%+v", state, rep)
	}
	if !strings.Contains(strings.Join(state.buildArgs, " "), "--syntax-only") {
		t.Fatalf("build args missing --syntax-only: %v", state.buildArgs)
	}
	skipFound := false
	for _, st := range rep.Stages {
		if st.Name == "flash" && st.Skipped {
			skipFound = true
		}
	}
	if !skipFound {
		t.Fatalf("flash stage should be skipped: %+v", rep.Stages)
	}

	// --no-flash with monitor passes monitor baud/duration/output through.
	state = cliRunStubState{}
	graph = cliRunStubGraph(&state, true, true, true)
	code, out, errOut = runCLIForTestWithRunner(t, graph, "run", projectPath, "--no-flash", "--monitor", "--monitor-baud", "9600", "--duration", "2s", "--monitor-output", "uart.log", "--json")
	if code != 0 {
		t.Fatalf("run no-flash monitor code=%d err=%q out=%s", code, errOut, out)
	}
	if state.flashCalls != 0 || state.monCalls != 1 {
		t.Fatalf("no-flash should skip flash: %+v", state)
	}
	if !cliTestHasArgPair(state.monitorArgs, "--baud", "9600") || !cliTestHasArgPair(state.monitorArgs, "--duration", "2s") || !cliTestHasArgPair(state.monitorArgs, "--output", "uart.log") {
		t.Fatalf("monitor args=%v", state.monitorArgs)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Monitor == nil {
		t.Fatalf("monitor result missing: %+v", rep)
	}

	// Build failure stops before flash/monitor.
	state = cliRunStubState{}
	graph = cliRunStubGraph(&state, false, true, true)
	code, out, _ = runCLIForTestWithRunner(t, graph, "run", projectPath, "--monitor", "--json")
	if code != 1 {
		t.Fatalf("build failure code=%d out=%s", code, out)
	}
	if state.buildCalls != 1 || state.flashCalls != 0 || state.monCalls != 0 {
		t.Fatalf("build failure state=%+v", state)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.OK || rep.Build == nil || rep.Build.OK || rep.Error != "编译失败" {
		t.Fatalf("build failure report=%+v", rep)
	}

	// Flash failure stops before monitor.
	state = cliRunStubState{}
	graph = cliRunStubGraph(&state, true, false, true)
	code, out, _ = runCLIForTestWithRunner(t, graph, "run", projectPath, "--monitor", "--json")
	if code != 1 {
		t.Fatalf("flash failure code=%d out=%s", code, out)
	}
	if state.flashCalls != 1 || state.monCalls != 0 {
		t.Fatalf("flash failure state=%+v", state)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.OK || rep.Flash == nil || rep.Flash.OK || rep.Error != "未检测到 ST-LINK" {
		t.Fatalf("flash failure report=%+v", rep)
	}

	// Monitor failure is reported in the combined JSON.
	state = cliRunStubState{}
	graph = cliRunStubGraph(&state, true, true, false)
	code, out, _ = runCLIForTestWithRunner(t, graph, "run", projectPath, "--no-flash", "--monitor", "--json")
	if code != 1 || state.monCalls != 1 {
		t.Fatalf("monitor failure code=%d state=%+v out=%s", code, state, out)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.OK || rep.Error != "串口监视失败" {
		t.Fatalf("monitor failure report=%+v", rep)
	}

	// Validation errors abort before build and point to `tilemcu fix`.
	conflict := cliTestComposeSpec(t, dir, "run_conflict", map[string]interface{}{
		"name": "run_conflict", "chip": "STM32F103C8T6",
		"routines": []interface{}{
			map[string]interface{}{
				"id": "main", "name": "主程序",
				"blocks": []interface{}{
					map[string]interface{}{"id": "i2c", "type": "i2c.init", "params": map[string]interface{}{"instance": "I2C1", "scl": "PB6", "sda": "PB7"}},
					map[string]interface{}{"id": "led", "type": "gpio.init", "params": map[string]interface{}{"pin": "PB6"}},
				},
			},
		},
	})
	state = cliRunStubState{}
	graph = cliRunStubGraph(&state, true, true, true)
	code, out, _ = runCLIForTestWithRunner(t, graph, "run", conflict, "--json")
	if code != 1 || state.buildCalls != 0 || state.flashCalls != 0 {
		t.Fatalf("validation failure code=%d state=%+v out=%s", code, state, out)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.OK || rep.Validation.ErrorCount == 0 || rep.Error == "" {
		t.Fatalf("validation failure report=%+v", rep)
	}
	code, _, errOut = runCLIForTestWithRunner(t, graph, "run", conflict)
	if code != 1 || !strings.Contains(errOut, "tilemcu fix") {
		t.Fatalf("validation failure text code=%d err=%q", code, errOut)
	}

	// Text mode forwards build/flash logs.
	state = cliRunStubState{}
	textGraph := cliRunGraph{
		Build:   func(args []string, stdout, stderr io.Writer) int { fmt.Fprintln(stdout, "BUILD-LOG"); return 0 },
		Flash:   func(args []string, stdout, stderr io.Writer) int { fmt.Fprintln(stdout, "FLASH-LOG"); return 0 },
		Monitor: func(args []string, stdout, stderr io.Writer) int { return 0 },
	}
	code, out, errOut = runCLIForTestWithRunner(t, textGraph, "run", projectPath)
	if code != 0 || !strings.Contains(out, "校验通过") || !strings.Contains(out, "BUILD-LOG") || !strings.Contains(out, "FLASH-LOG") {
		t.Fatalf("run text code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runCLIForTestWithRunner(t, graph, "run")
	if code != 2 || !strings.Contains(errOut, "一个工程文件") {
		t.Fatalf("run missing arg code=%d err=%q", code, errOut)
	}
}

func runCLIForTestWithRunner(t *testing.T, graph cliRunGraph, args ...string) (int, string, string) {
	t.Helper()
	if len(args) == 0 || args[0] != "run" {
		t.Fatalf("runner helper only supports run, got %v", args)
	}
	var out, err bytesBuffer
	code := cliRunRunWith(args[1:], &out, &err, graph)
	return code, out.String(), err.String()
}

type bytesBuffer struct {
	buf []byte
}

func (b *bytesBuffer) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *bytesBuffer) String() string { return string(b.buf) }
