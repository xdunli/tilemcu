package app

import (
	"strings"
	"testing"
)

func TestPinyinSearchMatchesFullInitialsAndMixed(t *testing.T) {
	cases := []struct {
		text, query string
		want        bool
	}{
		{"有源蜂鸣器", "有源", true},
		{"有源蜂鸣器", "youyuan", true},
		{"有源蜂鸣器", "youyuanfengmingqi", true},
		{"有源蜂鸣器", "yyfmq", true},
		{"有源蜂鸣器", "fengming", true},
		{"蜂鸣器鸣叫", "fengm", true},   // incremental final syllable
		{"有源蜂鸣器鸣叫", "yyfmq", true}, // mixed full-only and initials
		{"STM32 电池管理", "stm32dianchi", true},
		{"电池", "dc", true},
		{"充电区热失控预警系统", "chongdianqu", true}, // 重 chong reading
		{"重置按钮", "chongzhi", true},
		{"重置按钮", "zhongzhi", true}, // 重 zhong reading
		{"调试串口", "tiaoshi", true},  // 调 tiao reading
		{"调度器", "diaodu", true},    // 调 diao reading
		{"运行状态", "xing", true},     // 行 xing reading
		{"行列扫描", "hanglie", true},  // 行 hang reading
		{"音乐播放", "yinyue", true},   // 乐 yue reading
		{"绿色通道", "lvse", true},     // ü written as v
		{"绿色通道", "lüse", true},     // literal ü
		{"有源蜂鸣器", "zzz", false},
		{"LED 灯", "led", true},
		{"PA6", "pb6", false},
	}
	for _, tc := range cases {
		if got := searchTextMatchesQuery(tc.text, tc.query); got != tc.want {
			t.Errorf("searchTextMatchesQuery(%q, %q)=%v want %v", tc.text, tc.query, got, tc.want)
		}
	}
}

func TestPinyinSearchHighlightRanges(t *testing.T) {
	check := func(text, query string, want [][2]int) {
		t.Helper()
		gotRanges := searchHighlightRanges(text, query)
		if len(gotRanges) != len(want) {
			t.Fatalf("highlight %q in %q = %v, want %v", query, text, gotRanges, want)
		}
		for i, rg := range gotRanges {
			if rg.start != want[i][0] || rg.end != want[i][1] {
				t.Fatalf("highlight %q in %q = %v, want %v", query, text, gotRanges, want)
			}
		}
	}
	check("有源蜂鸣器", "yyfmq", [][2]int{{0, 5}})
	check("有源蜂鸣器", "youyuan", [][2]int{{0, 2}})
	check("有源蜂鸣器", "fengming", [][2]int{{2, 4}})
	check("重置按钮", "chongzhi", [][2]int{{0, 2}})
	check("STM32 电池管理", "stm32dianchi", [][2]int{{0, 8}})
	check("LED 指示灯", "led", [][2]int{{0, 3}})
	check("有源蜂鸣器", "", nil)
}

func TestPinyinPaletteSearchAndModelBlocks(t *testing.T) {
	a := newApp()
	a.dismissModeHint()

	// Full pinyin, initials, polyphone and mixed queries all reach the palette.
	for _, q := range []string{"fengmingqi", "fmq", "youyuan", "youyuanfmq"} {
		res := a.paletteSearchFor(q)
		found := false
		for _, cs := range res.components {
			if strings.Contains(cs.Name, "蜂鸣器") {
				found = true
				break
			}
		}
		if !found {
			for _, def := range res.blocks {
				if strings.Contains(def.Name, "蜂鸣器") {
					found = true
					break
				}
			}
		}
		if !found {
			t.Errorf("palette pinyin query %q did not find buzzer components/blocks", q)
		}
	}

	// Model-specific blocks must also be searchable by pinyin.
	for _, q := range []string{"fengmingqi", "yyfmq"} {
		found := false
		for _, def := range SearchModelBlocks(q) {
			if def != nil && (strings.Contains(def.Name, "蜂鸣器") || strings.Contains(def.FamilyName, "蜂鸣器")) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("SearchModelBlocks(%q) missing buzzer model blocks", q)
		}
	}

	// Quick insert uses the same pinyin-aware palette search.
	entries := a.quickInsertEntries("yyfmq")
	found := false
	for _, e := range entries {
		if strings.Contains(e.Label, "蜂鸣器") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("quickInsertEntries(yyfmq) missing 蜂鸣器 entry")
	}

	// Polyphone: 重 can be read chong or zhong in the component library.
	for _, q := range []string{"chongzhi", "zhongzhi"} {
		res := a.paletteSearchFor(q)
		if len(res.components) == 0 && len(res.blocks) == 0 && len(res.modelResults) == 0 {
			t.Errorf("palette polyphone query %q returned no matches", q)
		}
	}
}

func TestPinyinTemplateAndChipSearch(t *testing.T) {
	templates := ListProjectTemplates()
	got := filterTemplatesByQuery(templates, "dianchi")
	if len(got) == 0 {
		t.Fatal("template pinyin search dianchi returned no templates")
	}
	if gotFmq := filterTemplatesByQuery(templates, "yyfmq"); len(gotFmq) == 0 {
		// Not all template libraries contain a buzzer template; use a phrase
		// that is guaranteed by an existing Chinese template name instead.
		gotGate := filterTemplatesByQuery(templates, "menjin")
		if len(gotGate) == 0 {
			t.Fatal("template pinyin search menjin returned no templates")
		}
	}
	// Chip picker vendor label 意法半导体 (STMicroelectronics) via pinyin/initials.
	items, total, _, _ := filterChipPicker("yifa", chipPickerKindAll, "", 0, 20)
	if total == 0 || len(items) == 0 {
		t.Fatal("chip picker pinyin search yifa returned no ST chips")
	}
	if _, chipTotal, _, _ := filterChipPicker("stm32f103", chipPickerKindAll, "", 0, 20); chipTotal == 0 {
		t.Fatal("chip picker literal search stm32f103 returned no chips")
	}
}
