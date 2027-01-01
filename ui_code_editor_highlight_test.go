package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func codeRangeRuneIndex(t *testing.T, content, sub string) int {
	t.Helper()
	byteIdx := strings.Index(content, sub)
	if byteIdx < 0 {
		t.Fatalf("substring %q not found in test content", sub)
	}
	return len([]rune(content[:byteIdx]))
}

func codeRangeByStart(ranges []ui.TextRange, start int) (ui.TextRange, bool) {
	for _, r := range ranges {
		if r.Start == start {
			return r, true
		}
	}
	return ui.TextRange{}, false
}

func TestCodeTextRangesCBusinessCodeOffsetsAndKinds(t *testing.T) {
	p := lightPalette()
	content := "// 中文注释\n" +
		"#include <stdio.h>\n" +
		"\n" +
		"int main(void) {\n" +
		"\tconst char *msg = \"你好\";\n" +
		"\tif (count >= 10) {\n" +
		"\t\treturn 0x2A; /* block\n" +
		"\t\tstill comment */\n" +
		"\t}\n" +
		"}\n"
	ranges := codeTextRanges(content, "business.c", p)
	if len(ranges) == 0 {
		t.Fatal("expected syntax ranges for C business code")
	}
	runes := []rune(content)
	seenText := map[string]ui.Color{}
	for _, r := range ranges {
		if r.Start < 0 || r.End > len(runes) || r.Start >= r.End {
			t.Fatalf("range out of bounds or empty: %+v (runes=%d)", r, len(runes))
		}
		text := string(runes[r.Start:r.End])
		if strings.TrimSpace(text) == "" {
			t.Fatalf("range should not cover only whitespace: %+v text=%q", r, text)
		}
		seenText[text] = r.Color
	}
	check := func(sub string, kind codeTokKind) {
		t.Helper()
		start := codeRangeRuneIndex(t, content, sub)
		r, ok := codeRangeByStart(ranges, start)
		if !ok {
			t.Fatalf("no highlight range for %q at rune %d", sub, start)
		}
		if got := string(runes[r.Start:r.End]); got != sub {
			t.Fatalf("range at %d covers %q, want %q", start, got, sub)
		}
		if want := syntaxColor(p, kind); r.Color != want {
			t.Fatalf("range %q color=%v, want %v (%v)", sub, r.Color, want, kind)
		}
	}
	check("int", ctType)
	check("main", ctFunc)
	check("const", ctKeyword)
	check("char", ctType)
	check("#include", ctPreproc)
	check("\"你好\"", ctString)
	check("if", ctKeyword)
	check("10", ctNumber)
	check("return", ctKeyword)
	check("0x2A", ctNumber)
	check("/* block", ctComment)
	check("// 中文注释", ctComment)
	// A block comment continued on the next line keeps that line's leading
	// whitespace inside the comment token; the visible text still matches.
	stillStart := codeRangeRuneIndex(t, content, "\t\tstill comment */")
	if r, ok := codeRangeByStart(ranges, stillStart); !ok || string(runes[r.Start:r.End]) != "\t\tstill comment */" || r.Color != syntaxColor(p, ctComment) {
		t.Fatalf("multiline comment continuation range mismatch: %+v", r)
	}
	if _, ok := seenText["count"]; ok {
		t.Fatalf("plain identifier count must not have a colored range: %+v", seenText)
	}
	for text := range seenText {
		if strings.TrimSpace(text) == "" {
			t.Fatalf("whitespace-only range should be skipped: %q", text)
		}
	}
	// The same content in dark mode gets the dark token colors, and the cache
	// must distinguish the two palettes.
	darkRanges := codeTextRanges(content, "business.c", darkPalette())
	startInt := codeRangeRuneIndex(t, content, "int")
	darkInt, ok := codeRangeByStart(darkRanges, startInt)
	if !ok || darkInt.Color != syntaxColor(darkPalette(), ctType) {
		t.Fatalf("dark type range wrong: %+v", darkInt)
	}
	if darkInt.Color == syntaxColor(p, ctType) {
		t.Fatal("dark and light keyword colors should differ")
	}
}

func TestCodeTextRangesCRLFAndTabsStayAligned(t *testing.T) {
	content := "int x = 1;\r\n// 注释\r\n\treturn 0;\r\n"
	ranges := codeTextRanges(content, "demo.c", darkPalette())
	runes := []rune(content)
	for _, r := range ranges {
		if r.Start < 0 || r.End > len(runes) || r.Start >= r.End {
			t.Fatalf("bad range %+v for runes=%d", r, len(runes))
		}
	}
	oneStart := len([]rune("int x = "))
	r, ok := codeRangeByStart(ranges, oneStart)
	if !ok || string(runes[r.Start:r.End]) != "1" {
		t.Fatalf("number 1 range mismatch: %+v", r)
	}
	retStart := len([]rune("int x = 1;\r\n// 注释\r\n\t"))
	r, ok = codeRangeByStart(ranges, retStart)
	if !ok || string(runes[r.Start:r.End]) != "return" {
		t.Fatalf("return after CRLF+tab mismatch: %+v", r)
	}
	if r.Color != syntaxColor(darkPalette(), ctKeyword) {
		t.Fatalf("return should be keyword colored, got %v", r.Color)
	}
}

func TestCodeTextRangesSkipsOversizedContent(t *testing.T) {
	huge := strings.Repeat("// line\n", 70000) // > 400 KiB
	if got := codeTextRanges(huge, "business.c", lightPalette()); got != nil {
		t.Fatalf("oversized content should skip live highlighting, got %d ranges", len(got))
	}
}
