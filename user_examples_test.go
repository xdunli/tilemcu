package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestUserExamplesCoverageAndBuild(t *testing.T) {
	have := map[string]ProjectTemplate{}
	dups := 0
	for _, tpl := range presetProjectTemplateMeta {
		k := ueNormalizeTitle(tpl.Name)
		if _, ok := have[k]; ok {
			dups++
		}
		have[k] = tpl
	}
	missing := []string{}
	for _, title := range ueProjectTitles {
		if _, ok := have[ueNormalizeTitle(title)]; !ok {
			missing = append(missing, title)
		}
	}
	ueCount := 0
	warnTemplates := 0
	for _, tpl := range presetProjectTemplateMeta {
		if !strings.HasPrefix(tpl.ID, "ue-") {
			continue
		}
		ueCount++
		p := tpl.Build()
		if p == nil {
			t.Fatalf("template %s (%s) built nil project", tpl.ID, tpl.Name)
		}
		if ueBlockCount(p) < 20 {
			t.Errorf("template %s (%s) too few blocks: %d", tpl.ID, tpl.Name, ueBlockCount(p))
		}
		gp := GenerateProject(p)
		if len(gp.Files) == 0 {
			t.Fatalf("template %s (%s) generated no files", tpl.ID, tpl.Name)
		}
		joined := ""
		for _, f := range gp.Files {
			joined += f.Path + ":" + fmt.Sprint(len(f.Content)) + " "
		}
		if len(gp.Warnings) > 0 {
			warnTemplates++
			if warnTemplates <= 10 {
				t.Logf("template %s warnings: %v", tpl.ID, gp.Warnings)
			}
		}
		if ueCount <= 3 {
			t.Logf("sample %s: blocks=%d files=%s", tpl.ID, ueBlockCount(p), joined)
		}
	}
	t.Logf("titles=%d ueTemplates=%d have=%d duplicateNames=%d warnTemplates=%d missing=%d", len(ueProjectTitles), ueCount, len(have), dups, warnTemplates, len(missing))
	if len(missing) > 0 {
		t.Errorf("missing titles: %v", missing[:minIntUE(len(missing), 10)])
	}
	if ueCount == 0 {
		t.Errorf("no ue templates registered")
	}
}

func TestExportUserExamplesToDRoot(t *testing.T) {
	if os.Getenv("TILEMCU_EXPORT_UE") != "1" {
		t.Skip("set TILEMCU_EXPORT_UE=1 to export .tilemcu files")
	}
	bad := regexp.MustCompile(`[\\/:*?"<>|]`)
	exported, skipped := 0, 0
	for i := range presetProjectTemplateMeta {
		tpl := &presetProjectTemplateMeta[i]
		if !strings.HasPrefix(tpl.ID, "ue-") {
			continue
		}
		p := tpl.Build()
		if p == nil {
			t.Fatalf("%s built nil", tpl.ID)
		}
		p.Name = tpl.Name
		data, err := EncodeProjectFile(p)
		if err != nil {
			t.Fatalf("%s encode: %v", tpl.Name, err)
		}
		name := strings.TrimRight(strings.TrimSpace(bad.ReplaceAllString(tpl.Name, "_")), ". ")
		path := filepath.Join(`D:\`, name+".tilemcu")
		if _, err := os.Stat(path); err == nil {
			skipped++
			continue
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		exported++
	}
	t.Logf("exported=%d skippedExisting=%d", exported, skipped)
}

func TestUserExamplesVariableReferences(t *testing.T) {
	identRe := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	for i := range presetProjectTemplateMeta {
		tpl := &presetProjectTemplateMeta[i]
		if !strings.HasPrefix(tpl.ID, "ue-") {
			continue
		}
		p := tpl.Build()
		readVars := map[string]bool{}
		for _, r := range p.Routines {
			for _, b := range r.Blocks {
				if b.Type == "component.read" {
					readVars[b.Params["variable"]] = true
				}
			}
		}
		for _, r := range p.Routines {
			for _, b := range r.Blocks {
				checkExpr := func(where, expr string) {
					if strings.TrimSpace(expr) == "" {
						return
					}
					if _, err := strconv.Atoi(strings.TrimSpace(expr)); err == nil {
						return
					}
					for _, id := range identRe.FindAllString(expr, -1) {
						switch id {
						case "abs", "min", "max", "if", "else":
							continue
						}
						if !readVars[id] {
							t.Errorf("%s %s: %s references undeclared variable %q (expr=%q, reads=%v)", tpl.ID, tpl.Name, where, id, expr, readVars)
							return
						}
					}
				}
				switch b.Type {
				case "flow.if":
					checkExpr("flow.if", b.Params["condition"])
				case "oled.show":
					if b.Params["mode"] == "数字" {
						checkExpr("oled.show", b.Params["text"])
					}
				}
			}
		}
	}
}

func TestUserExamplesRealCompileSamples(t *testing.T) {
	keys := []string{"智能温控风扇", "智能花盆养护", "心率血氧检测手环", "石化厂区有害气体", "五子棋", "智能看护猫窝", "地方特色美食"}
	for _, key := range keys {
		var found *ProjectTemplate
		for i := range presetProjectTemplateMeta {
			tpl := &presetProjectTemplateMeta[i]
			if strings.Contains(tpl.Name, key) {
				found = tpl
				break
			}
		}
		if found == nil {
			t.Errorf("no template found for %q", key)
			continue
		}
		p := found.Build()
		res := CompileProject(p, "arm-none-eabi-gcc")
		t.Logf("%s -> ok=%v errors=%d warnings=%d tool=%s msg=%s", found.Name, res.OK, res.Errors, res.Warnings, res.Toolchain, res.Message)
		if !res.OK || res.Errors > 0 {
			diags := []string{}
			for i, d := range res.Diagnostics {
				if i >= 8 {
					break
				}
				diags = append(diags, fmt.Sprintf("%s:%d %s", d.File, d.Line, d.Message))
			}
			t.Errorf("%s compile failed: %v | %s", found.Name, res.Message, strings.Join(diags, "; "))
		}
	}
}

func minIntUE(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func ueBlockCount(p *Project) int {
	n := 0
	for _, r := range p.Routines {
		n += len(r.Blocks)
	}
	return n
}
