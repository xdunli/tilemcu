package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMyGoLocaleFor(t *testing.T) {
	cases := map[string]string{
		"zh-CN": "zh-Hans",
		"zh-TW": "zh-Hans",
		"ja":    "ja",
		"en":    "en",
		"fr":    "en",
		"":      "zh-Hans",
	}
	for code, want := range cases {
		if got := mygoLocaleFor(code); got != want {
			t.Errorf("mygoLocaleFor(%q) = %q, want %q", code, got, want)
		}
	}
}

// TestTextInputContextMenuChinese 确认 MyGo 自带的文本输入框右键菜单已接入
// 简体中文翻译包，不会在中文界面里出现 Copy / Select All 等英文项。
func TestTextInputContextMenuChinese(t *testing.T) {
	value := "hello"
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).FillWidth().Padding(20).Children(func() {
			ui.TextInput(c, &value).Label("名称").Width(200)
		})
	}, 400, 200)
	tt.SetLocale("zh-Hans")
	rect, ok := tt.Find("名称")
	if !ok {
		t.Fatal("找不到测试文本框")
	}
	tt.RightClickAt(rect.X+rect.W-4, rect.Y+rect.H/2)
	menu := tt.Menu()
	if len(menu) == 0 {
		t.Fatal("右键菜单没有打开")
	}
	seen := map[string]bool{}
	for _, item := range menu {
		seen[item] = true
	}
	for _, want := range []string{"全选", "复制"} {
		if !seen[want] {
			t.Fatalf("右键菜单缺少中文项 %q，实际菜单：%v", want, menu)
		}
	}
	for _, english := range []string{"Copy", "Select All", "Paste"} {
		if seen[english] {
			t.Fatalf("右键菜单仍包含英文项 %q，实际菜单：%v", english, menu)
		}
	}
}
