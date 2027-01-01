//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func decodeJSONMap(t *testing.T, raw string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, raw)
	}
	return m
}

func TestCLIBlockCatalogAndDetail(t *testing.T) {
	code, out, errOut := runCLIForTest(t, "blocks", "oled", "--json")
	if code != 0 {
		t.Fatalf("blocks oled code=%d err=%q", code, errOut)
	}
	doc := decodeJSONMap(t, out)
	blocks, _ := doc["blocks"].([]interface{})
	if len(blocks) == 0 {
		t.Fatalf("expected oled blocks, got %s", out[:minInt(200, len(out))])
	}
	foundInvert := false
	foundImageCard := false
	for _, raw := range blocks {
		m := raw.(map[string]interface{})
		typ, _ := m["type"].(string)
		if typ == "oled.invert" {
			foundInvert = true
			if in, _ := m["inputCount"].(float64); in < 1 {
				t.Fatalf("oled.invert inputCount=%v", m["inputCount"])
			}
			if card, _ := m["card"].(map[string]interface{}); card == nil {
				t.Fatalf("oled.invert missing card")
			}
		}
		if typ == "oled.image" {
			foundImageCard = true
			card, _ := m["card"].(map[string]interface{})
			if card["editor"] != "oled-image-editor" || card["opensEditor"] != true {
				t.Fatalf("oled.image card=%v", card)
			}
		}
	}
	if !foundInvert || !foundImageCard {
		t.Fatalf("oled invert/image not found (invert=%v image=%v)", foundInvert, foundImageCard)
	}

	code, out, errOut = runCLIForTest(t, "block", "component.init", "--component", "esp8266", "--chip", "STM32F103C8T6", "--json")
	if code != 0 {
		t.Fatalf("block component.init code=%d err=%q", code, errOut)
	}
	detail := decodeJSONMap(t, out)
	params, _ := detail["params"].([]interface{})
	seen := map[string]map[string]interface{}{}
	for _, raw := range params {
		pm := raw.(map[string]interface{})
		key, _ := pm["key"].(string)
		seen[key] = pm
	}
	if seen["component"]["value"] != "esp8266" || seen["component"]["visible"] != true {
		t.Fatalf("component param=%v", seen["component"])
	}
	if seen["bus"]["value"] != "USART2" || seen["tx"]["value"] != "PA2" || seen["rx"]["value"] != "PA3" {
		t.Fatalf("UART params not resolved: bus=%v tx=%v rx=%v", seen["bus"], seen["tx"], seen["rx"])
	}
	opts, _ := seen["bus"]["options"].([]interface{})
	hasUSART2 := false
	for _, o := range opts {
		if o == "USART2" {
			hasUSART2 = true
		}
	}
	if !hasUSART2 {
		t.Fatalf("bus options should include USART2, got %v", opts)
	}

	code, out, _ = runCLIForTest(t, "block", "oled.invert", "--json")
	if code != 0 {
		t.Fatalf("block oled.invert code=%d", code)
	}
	detail = decodeJSONMap(t, out)
	for _, raw := range detail["params"].([]interface{}) {
		pm := raw.(map[string]interface{})
		if pm["key"] == "mode" {
			opts, _ := pm["options"].([]interface{})
			if len(opts) < 2 || opts[0] != "反色显示" {
				t.Fatalf("mode options=%v", opts)
			}
		}
	}
}

func TestCLISmallCatalogCommands(t *testing.T) {
	code, out, errOut := runCLIForTest(t, "components", "dht", "--json")
	if code != 0 || !strings.Contains(out, "dht") {
		t.Fatalf("components code=%d err=%q", code, errOut)
	}
	code, out, errOut = runCLIForTest(t, "component", "dht", "--chip", "STM32F103C8T6", "--json")
	if code != 0 {
		t.Fatalf("component dht code=%d err=%q", code, errOut)
	}
	comp := decodeJSONMap(t, out)
	if comp["id"] != "dht" || comp["modelCount"].(float64) < 1 || comp["initTemplate"] == nil {
		t.Fatalf("component detail=%v", comp)
	}
	code, out, errOut = runCLIForTest(t, "modules", "Ra-01", "--json")
	if code != 0 || !strings.Contains(out, "Ra-01") {
		t.Fatalf("modules code=%d err=%q", code, errOut)
	}
	code, out, errOut = runCLIForTest(t, "module", "Ra-01", "--json")
	if code != 0 || !strings.Contains(out, "module.init") {
		t.Fatalf("module detail code=%d err=%q out=%s", code, errOut, out[:minInt(200, len(out))])
	}
	code, out, errOut = runCLIForTest(t, "chips", "STM32F103C8", "--json")
	if code != 0 || !strings.Contains(out, "STM32F103C8T6") {
		t.Fatalf("chips search code=%d err=%q out=%s", code, errOut, out[:minInt(200, len(out))])
	}
	code, out, errOut = runCLIForTest(t, "chip", "STM32F103C8T6", "--json")
	if code != 0 {
		t.Fatalf("chip detail code=%d err=%q", code, errOut)
	}
	chip := decodeJSONMap(t, out)
	if chip["name"] != "STM32F103C8T6" || len(chip["pins"].([]interface{})) == 0 {
		t.Fatalf("chip detail=%v", chip)
	}
	code, out, errOut = runCLIForTest(t, "cards", "--json")
	if code != 0 || !strings.Contains(out, "oled-image-editor") || !strings.Contains(out, "pixel-art-editor") {
		t.Fatalf("cards code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "targets", "--chip", "STM32F103C8T6", "--json")
	if code != 0 || !strings.Contains(out, "\"mounriver\"") || !strings.Contains(out, "\"available\": false") {
		t.Fatalf("targets code=%d err=%q out=%s", code, errOut, out[:minInt(300, len(out))])
	}
}

func TestCLIManifestCoreOnly(t *testing.T) {
	dir := t.TempDir()
	outFile := filepath.Join(dir, "manifest.json")
	code, out, errOut := runCLIForTest(t, "manifest", "--out", outFile)
	if code != 0 {
		t.Fatalf("manifest code=%d err=%q", code, errOut)
	}
	info, err := os.Stat(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > 8*1024*1024 {
		t.Fatalf("default manifest is too large: %d bytes", info.Size())
	}
	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeJSONMap(t, string(raw))
	if doc["modelBlocksIncluded"] != false {
		t.Fatalf("manifest should not include model blocks by default: %v", doc["modelBlocksIncluded"])
	}
	counts, _ := doc["counts"].(map[string]interface{})
	if counts["modelBlocksIncluded"].(float64) != 0 {
		t.Fatalf("counts=%v", counts)
	}
	if !strings.Contains(out, "已写入 manifest") {
		t.Fatalf("manifest output=%q", out)
	}
}

func TestCLIComposeEditEndpointsAndStrict(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "spec.json")
	projectPath := filepath.Join(dir, "app.tilemcu")
	spec := map[string]interface{}{
		"name":        "agent_headless_oled",
		"description": "compose + edit test",
		"chip":        "STM32F103C8T6",
		"target":      "keil",
		"routines": []interface{}{
			map[string]interface{}{
				"id": "main", "name": "主程序",
				"blocks": []interface{}{
					map[string]interface{}{"id": "oled", "type": "oled.init", "params": map[string]interface{}{"interface": "I2C", "bus": "I2C1", "address": "0x3C"}},
					map[string]interface{}{"id": "show", "type": "oled.show", "params": map[string]interface{}{"text": "Hello", "font": "16x16", "line": "1"}},
					map[string]interface{}{"id": "inv", "type": "oled.invert", "params": map[string]interface{}{"mode": "反色显示"}},
					map[string]interface{}{"id": "loop", "type": "flow.loop"},
					map[string]interface{}{"type": "flow.delay", "params": map[string]interface{}{"ms": "500"}},
				},
				"edges": []interface{}{
					[]interface{}{"oled", "show"},
					map[string]interface{}{"from": "show", "fromPort": "out", "to": "inv", "toPort": "in"},
					"inv->loop",
					[]interface{}{"loop", 4, "body", "in"},
				},
			},
		},
		"variables": []interface{}{
			map[string]interface{}{"name": "count", "type": "int", "init": "0"},
		},
	}
	raw, _ := json.MarshalIndent(spec, "", "  ")
	if err := os.WriteFile(specPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLIForTest(t, "compose", specPath, projectPath, "--strict", "--json")
	if code != 0 {
		t.Fatalf("compose code=%d err=%q out=%s", code, errOut, out[:minInt(300, len(out))])
	}
	doc := decodeJSONMap(t, out)
	if doc["ok"] != true {
		t.Fatalf("compose doc=%v", doc)
	}
	val := doc["validation"].(map[string]interface{})
	if val["errorCount"].(float64) != 0 || val["warningCount"].(float64) != 0 {
		t.Fatalf("compose validation=%v", val)
	}
	counts := doc["counts"].(map[string]interface{})
	if counts["blocks"].(float64) != 5 || counts["edges"].(float64) != 4 || counts["variables"].(float64) != 1 {
		t.Fatalf("compose counts=%v", counts)
	}
	if _, err := os.Stat(projectPath); err != nil {
		t.Fatalf("composed project missing: %v", err)
	}

	code, out, errOut = runCLIForTest(t, "inspect", projectPath, "--json")
	if code != 0 {
		t.Fatalf("inspect code=%d err=%q", code, errOut)
	}
	insp := decodeJSONMap(t, out)
	routines := insp["routines"].([]interface{})
	mainRoutine := routines[0].(map[string]interface{})
	blocks := mainRoutine["blocks"].([]interface{})
	if len(blocks) != 5 {
		t.Fatalf("inspect blocks=%d", len(blocks))
	}
	show := blocks[1].(map[string]interface{})
	input0 := show["inputs"].([]interface{})[0].(map[string]interface{})
	if input0["connected"] != true || input0["peerBlock"] != "oled" || input0["peerPort"] != "out" {
		t.Fatalf("show input endpoint=%v", input0)
	}
	output0 := show["outputs"].([]interface{})[0].(map[string]interface{})
	if output0["connected"] != true || output0["peerBlock"] != "inv" {
		t.Fatalf("show output endpoint=%v", output0)
	}
	if len(show["paramDefs"].([]interface{})) == 0 {
		t.Fatalf("inspect block missing paramDefs")
	}

	code, out, errOut = runCLIForTest(t, "endpoints", projectPath, "--block", "show", "--json")
	if code != 0 || !strings.Contains(out, "\"peerBlock\": \"oled\"") {
		t.Fatalf("endpoints code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "endpoints", projectPath, "--free", "--json")
	if code != 0 || !strings.Contains(out, "\"connected\": false") {
		t.Fatalf("free endpoints code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "edges", projectPath, "--json")
	if code != 0 || !strings.Contains(out, "\"fromPortName\": \"输出\"") {
		t.Fatalf("edges code=%d err=%q out=%s", code, errOut, out)
	}

	// Incremental edit: add block, connect it, update params, then reject an
	// invalid param without corrupting the saved project.
	code, out, errOut = runCLIForTest(t, "add-block", projectPath, "flow.delay", "--id", "tail", "--param", "ms=250", "--json")
	if code != 0 || !strings.Contains(out, "\"id\": \"tail\"") {
		t.Fatalf("add-block code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "connect", projectPath, "inv:out", "tail:in", "--json")
	if code != 0 || !strings.Contains(out, "\"toPort\": \"in\"") {
		t.Fatalf("connect code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "update-block", projectPath, "show", "--param", "text=Updated", "--param", "align=居中", "--json")
	if code != 0 || !strings.Contains(out, "\"text\": \"Updated\"") {
		t.Fatalf("update-block code=%d err=%q out=%s", code, errOut, out)
	}
	before, _ := os.ReadFile(projectPath)
	code, _, errOut = runCLIForTest(t, "update-block", projectPath, "show", "--param", "align=不存在的对齐", "--json")
	if code == 0 || !strings.Contains(errOut, "无效") {
		t.Fatalf("invalid update should fail, code=%d err=%q", code, errOut)
	}
	after, _ := os.ReadFile(projectPath)
	if !bytes.Equal(before, after) {
		t.Fatalf("failed update must not modify project file")
	}
	code, out, errOut = runCLIForTest(t, "add-routine", projectPath, "--name", "闪烁两次", "--id", "blink_twice", "--json")
	if code != 0 || !strings.Contains(out, "\"id\": \"blink_twice\"") {
		t.Fatalf("add-routine code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "add-var", projectPath, "temp_str", "--type", "float", "--init", "0.0", "--json")
	if code != 0 || !strings.Contains(out, "\"name\": \"temp_str\"") {
		t.Fatalf("add-var code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "set-project", projectPath, "--target", "cmake", "--description", "updated by cli", "--json")
	if code != 0 || !strings.Contains(out, "\"targetPlatform\": \"cmake\"") {
		t.Fatalf("set-project code=%d err=%q out=%s", code, errOut, out[:minInt(300, len(out))])
	}
	code, out, errOut = runCLIForTest(t, "layout", projectPath, "--json")
	if code != 0 || !strings.Contains(out, "\"ok\": true") {
		t.Fatalf("layout code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "disconnect", projectPath, "--from", "show:out", "--to", "inv:in", "--json")
	if code != 0 || !strings.Contains(out, "\"removed\"") {
		t.Fatalf("disconnect code=%d err=%q out=%s", code, errOut, out)
	}
	code, out, errOut = runCLIForTest(t, "validate", projectPath, "--json")
	if code != 0 || !strings.Contains(out, "\"ok\": true") {
		t.Fatalf("validate code=%d err=%q out=%s", code, errOut, out)
	}

	// Strict compose: duplicate pin conflict must be rejected and not saved.
	badSpecPath := filepath.Join(dir, "bad.json")
	badPath := filepath.Join(dir, "bad.tilemcu")
	badSpec := map[string]interface{}{
		"name": "bad_pins", "chip": "STM32F103C8T6",
		"blocks": []interface{}{
			map[string]interface{}{"type": "i2c.init", "params": map[string]interface{}{"instance": "I2C1", "scl": "PB6", "sda": "PB7"}},
			map[string]interface{}{"type": "gpio.init", "params": map[string]interface{}{"pin": "PB6"}},
		},
	}
	raw, _ = json.Marshal(badSpec)
	_ = os.WriteFile(badSpecPath, raw, 0o644)
	code, out, errOut = runCLIForTest(t, "compose", badSpecPath, badPath, "--strict", "--json")
	if code == 0 || !strings.Contains(out, "\"ok\": false") {
		t.Fatalf("strict conflict compose should fail: code=%d err=%q out=%s", code, errOut, out)
	}
	if _, err := os.Stat(badPath); !os.IsNotExist(err) {
		t.Fatalf("strict failure should not create project file: %v", err)
	}
}

func TestCLIInitAndApplyBatch(t *testing.T) {
	dir := t.TempDir()
	projectPath := filepath.Join(dir, "batch.tilemcu")
	code, out, errOut := runCLIForTest(t, "init", projectPath, "--name", "batch_demo", "--chip", "STM32F103C8T6", "--json")
	if code != 0 || !strings.Contains(out, "\"ok\": true") {
		t.Fatalf("init code=%d err=%q out=%s", code, errOut, out)
	}
	actions := map[string]interface{}{
		"actions": []interface{}{
			map[string]interface{}{
				"type": "add_blocks", "routine": "main",
				"blocks": []interface{}{
					map[string]interface{}{"id": "oled", "type": "oled.init", "params": map[string]interface{}{"interface": "I2C", "bus": "I2C1", "address": "0x3C"}},
					map[string]interface{}{"id": "show", "type": "oled.show", "params": map[string]interface{}{"text": "Batch", "font": "16x16"}},
				},
				"edges": []interface{}{
					map[string]interface{}{"from": "oled", "fromPort": "out", "to": "show", "toPort": "in"},
				},
			},
			map[string]interface{}{"type": "update_block", "block": "show", "params": map[string]interface{}{"align": "居中"}},
			map[string]interface{}{"type": "add_routine", "name": "子流程", "id": "sub_flow"},
			map[string]interface{}{"type": "add_blocks", "routine": "sub_flow", "blocks": []interface{}{map[string]interface{}{"id": "sub_delay", "type": "flow.delay", "params": map[string]interface{}{"ms": "100"}}}},
			map[string]interface{}{"type": "add_variables", "variables": []interface{}{map[string]interface{}{"name": "count", "type": "int", "init": "0"}}},
			map[string]interface{}{"type": "set_project", "name": "batch_updated", "target": "cmake"},
			map[string]interface{}{"type": "auto_layout", "routine": "main"},
		},
	}
	actionsPath := filepath.Join(dir, "actions.json")
	raw, _ := json.Marshal(actions)
	_ = os.WriteFile(actionsPath, raw, 0o644)
	code, out, errOut = runCLIForTest(t, "apply", projectPath, actionsPath, "--strict", "--json")
	if code != 0 {
		t.Fatalf("apply code=%d err=%q out=%s", code, errOut, out[:minInt(300, len(out))])
	}
	doc := decodeJSONMap(t, out)
	if doc["ok"] != true || doc["applied"].(float64) != 7 {
		t.Fatalf("apply doc=%v", doc)
	}
	counts := doc["counts"].(map[string]interface{})
	if counts["blocks"].(float64) != 3 || counts["edges"].(float64) != 1 || counts["routines"].(float64) != 2 || counts["variables"].(float64) != 1 {
		t.Fatalf("apply counts=%v", counts)
	}
	code, out, _ = runCLIForTest(t, "inspect", projectPath, "--json")
	if code != 0 || !strings.Contains(out, "\"name\": \"batch_updated\"") {
		t.Fatalf("inspect after apply code=%d out=%s", code, out[:minInt(300, len(out))])
	}

	// A failing batch must not modify the original project and must not leave
	// a partial output file.
	before, _ := os.ReadFile(projectPath)
	badActions := []interface{}{
		map[string]interface{}{"type": "add_blocks", "blocks": []interface{}{map[string]interface{}{"id": "ok_delay", "type": "flow.delay"}}},
		map[string]interface{}{"type": "update_block", "block": "show", "params": map[string]interface{}{"align": "不存在"}},
	}
	badActionsPath := filepath.Join(dir, "bad_actions.json")
	raw, _ = json.Marshal(badActions)
	_ = os.WriteFile(badActionsPath, raw, 0o644)
	outPath := filepath.Join(dir, "should_not_exist.tilemcu")
	code, out, errOut = runCLIForTest(t, "apply", projectPath, badActionsPath, "--out", outPath, "--json")
	if code == 0 || !strings.Contains(out, "\"saved\": false") {
		t.Fatalf("failing apply should not save: code=%d err=%q out=%s", code, errOut, out)
	}
	after, _ := os.ReadFile(projectPath)
	if !bytes.Equal(before, after) {
		t.Fatalf("failing apply modified original project")
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("failing apply wrote partial output file")
	}

	// Disconnect all safety: calling without edge/from/to must not delete edges.
	code, _, errOut = runCLIForTest(t, "disconnect", projectPath)
	if code == 0 || !strings.Contains(errOut, "不能无参数删除全部") {
		t.Fatalf("disconnect without filter should be rejected: code=%d err=%q", code, errOut)
	}
}

func TestCLIRemoveBlockAndRoutineAndVars(t *testing.T) {
	dir := t.TempDir()
	projectPath := filepath.Join(dir, "rm.tilemcu")
	code, _, errOut := runCLIForTest(t, "init", projectPath, "--chip", "STM32F103C8T6")
	if code != 0 {
		t.Fatalf("init code=%d err=%q", code, errOut)
	}
	for _, args := range [][]string{
		{"add-block", projectPath, "oled.init", "--id", "oled", "--param", "interface=I2C", "--param", "bus=I2C1"},
		{"add-block", projectPath, "oled.show", "--id", "show", "--param", "text=hi"},
		{"connect", projectPath, "oled", "show"},
		{"add-var", projectPath, "count", "--type", "int", "--init", "0"},
		{"remove-var", projectPath, "count"},
		{"remove-block", projectPath, "oled", "--json"},
	} {
		code, out, errOut := runCLIForTest(t, args...)
		if code != 0 {
			t.Fatalf("%v code=%d err=%q out=%s", args, code, errOut, out)
		}
	}
	code, out, errOut := runCLIForTest(t, "edges", projectPath, "--json")
	if code != 0 || !strings.Contains(out, "\"total\": 0") {
		t.Fatalf("removing block should delete connected edges: code=%d err=%q out=%s", code, errOut, out)
	}
	// Main routine cannot be removed.
	code, _, errOut = runCLIForTest(t, "remove-routine", projectPath, "main")
	if code == 0 || !strings.Contains(errOut, "主程序") {
		t.Fatalf("removing main should fail: code=%d err=%q", code, errOut)
	}
}
