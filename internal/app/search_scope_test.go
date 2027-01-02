package app

import (
	"strings"
	"testing"
)

func scopeSearchProject() *Project {
	p := NewProject("scope-demo", "STM32F103C8T6")
	main := p.Main()
	b := p.AddBlock(main, "uart.send", 0, 0)
	b.Label = "发送显示数据"
	b.Params["text"] = "显示刷新"
	call := p.AddBlock(main, "call.routine", 0, 100)
	call.Params["routine"] = "display_data"
	sub := p.AddRoutine("刷新 OLED 显示")
	sub.ID = "display_data"
	sub.Signature = "void display_data(void)"
	sub.SourceRef = "USER/main.c:42"
	sb := p.AddBlock(sub, "oled.show", 0, 0)
	sb.Label = "OLED 输出行"
	sb.Params["text"] = "Hello"
	p.ExtraSources = map[string]string{
		"USER/oled.c": "void oled_task(void) {\n    oled_clear();\n}\n",
		"USER/main.c": "int main(void) {\n    display_data();\n    return 0;\n}\n",
	}
	return p
}

func TestSearchRoutineMetadataAndSourcePaths(t *testing.T) {
	p := scopeSearchProject()
	opts := DefaultSearchOptions()

	// 子程序 C 函数名（ID）也可被搜索到，即使画布显示名是中文。
	hits, _ := SearchProject(p, "display_data", opts)
	foundRoutineID := false
	for _, h := range hits {
		if h.Kind == "routine" && h.RoutineID == "display_data" && strings.Contains(h.Preview, "函数名：display_data") {
			foundRoutineID = true
		}
	}
	if !foundRoutineID {
		t.Fatalf("routine ID hit missing: %+v", hits)
	}

	// C 签名与来源文件也可搜索。
	for _, query := range []string{"void display_data(void)", "USER/main.c:42"} {
		hits, _ = SearchProject(p, query, opts)
		found := false
		for _, h := range hits {
			if h.Kind == "routine" && h.RoutineID == "display_data" {
				found = true
			}
		}
		if !found {
			t.Errorf("routine metadata query %q did not hit subroutine: %+v", query, hits)
		}
	}

	// 源码文件名和源码内容都能搜到。
	hits, _ = SearchProject(p, "oled.c", opts)
	foundPath := false
	for _, h := range hits {
		if h.Kind == "source.path" && h.File == "USER/oled.c" {
			foundPath = true
		}
	}
	if !foundPath {
		t.Fatalf("source file path hit missing: %+v", hits)
	}
	hits, _ = SearchProject(p, "oled_clear", opts)
	foundContent := false
	for _, h := range hits {
		if h.Kind == "source" && h.File == "USER/oled.c" && h.Line == 2 {
			foundContent = true
		}
	}
	if !foundContent {
		t.Fatalf("source content hit missing: %+v", hits)
	}
}

func TestSearchRoutineBlocksAndSourcesAreIndependentScopes(t *testing.T) {
	p := scopeSearchProject()

	routineOnly := DefaultSearchOptions()
	routineOnly.IncludeRoutines = true
	routineOnly.IncludeBlocks = false
	routineOnly.IncludeBusiness = false
	routineOnly.IncludeSources = false
	hits, _ := SearchProject(p, "显示", routineOnly)
	if len(hits) != 1 || hits[0].Kind != "routine" || hits[0].RoutineID != "display_data" {
		t.Fatalf("routine-only search mismatch: %+v", hits)
	}

	blocksOnly := routineOnly
	blocksOnly.IncludeRoutines = false
	blocksOnly.IncludeBlocks = true
	hits, _ = SearchProject(p, "显示", blocksOnly)
	if len(hits) == 0 {
		t.Fatal("blocks-only search should hit block labels/params")
	}
	for _, h := range hits {
		if h.Kind == "routine" {
			t.Fatalf("blocks-only search should not include routine hit: %+v", h)
		}
	}

	// app.searchOptions maps the new 子程序 checkbox independently.
	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.searchRoutines = true
	a.searchBlocks = false
	a.searchBusiness = false
	a.searchSources = false
	so := a.searchOptions()
	if !so.IncludeRoutines || so.IncludeBlocks {
		t.Fatalf("searchOptions did not map routine/block flags: %+v", so)
	}
}

func TestReplaceRoutineNamesAndSources(t *testing.T) {
	p := scopeSearchProject()
	opts := DefaultSearchOptions()
	// 子程序内部标识 ID、C 签名也随文本替换一起改名，并同步更新 call.routine 引用。
	res := ReplaceAllInProject(p, "display_data", "show_data", opts)
	if res.Routines == 0 || p.RoutineByID("show_data") == nil || p.RoutineByID("display_data") != nil {
		t.Fatalf("routine ID/signature replacement failed: %+v", res)
	}
	if got := p.RoutineByID("show_data").Signature; got != "void show_data(void)" {
		t.Fatalf("routine signature not replaced: %q", got)
	}
	var call *Block
	for _, b := range p.Main().Blocks {
		if b != nil && b.Type == "call.routine" {
			call = b
		}
	}
	if call == nil || call.Params["routine"] != "show_data" {
		t.Fatalf("call.routine reference was not updated: %+v", call)
	}
	if res.RoutineIDMap["display_data"] != "show_data" {
		t.Fatalf("routine ID rename map missing: %+v", res.RoutineIDMap)
	}
	// Ensure source path hits are search-only and don't break single-hit replace.
	hits, _ := SearchProject(p, "oled.c", opts)
	for _, h := range hits {
		if h.Kind == "source.path" {
			if ReplaceSearchHit(p, "oled.c", "x.c", opts, h) {
				t.Fatal("source.path hit should not be replaceable")
			}
		}
	}
}
