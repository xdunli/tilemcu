package main

import (
	"strings"
	"testing"
)

func TestUWBKeychainTemplateBuildGenerateAndCompile(t *testing.T) {
	var found *ProjectTemplate
	for i := range presetProjectTemplateMeta {
		if presetProjectTemplateMeta[i].ID == "ux-lib-uwb-keychain" {
			found = &presetProjectTemplateMeta[i]
			break
		}
	}
	if found == nil {
		t.Fatal("示例库缺少 UWB 测距钥匙扣模板 (ux-lib-uwb-keychain)")
	}
	if found.Name != "UWB 测距钥匙扣" || found.Chip != "STM32F103C8T6" {
		t.Fatalf("unexpected meta: %+v", *found)
	}
	p := found.Build()
	if p == nil || p.Main() == nil {
		t.Fatal("build UWB keychain template failed")
	}
	if p.TotalBlocks() < 20 {
		t.Fatalf("blocks=%d too few", p.TotalBlocks())
	}
	gp := GenerateProject(p)
	if len(gp.Files) == 0 {
		t.Fatal("generated no files")
	}
	joined := ""
	for _, f := range gp.Files {
		if strings.Contains(f.Content, "/*@tile:") {
			t.Fatalf("leaks hidden tile marker in %s", f.Path)
		}
		joined += f.Content
	}
	for _, needle := range []string{"UWB测距钥匙扣", "距离%4dmm", "状态靠近", "信号丢失", "状态安全", "USART2"} {
		if !strings.Contains(joined, needle) {
			t.Errorf("generated code missing %q", needle)
		}
	}
	if findCompiler("gcc") == nil {
		t.Log("host gcc unavailable; skip compile check")
		return
	}
	if res := CompileProject(p, "gcc"); res == nil || !res.OK {
		t.Fatalf("UWB keychain template failed syntax check: %+v", res)
	}
}