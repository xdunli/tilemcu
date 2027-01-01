package main

import (
	"strconv"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestUARTStringLitGBKDecodesBackToChinese(t *testing.T) {
	lit := uartStringLit("[状态] LoRa 模组初始化完成\r\n", "")
	if strings.Contains(lit, "状态") {
		t.Fatalf("GBK literal must not contain raw UTF-8 Chinese: %s", lit)
	}
	raw, err := strconv.Unquote(lit)
	if err != nil {
		t.Fatalf("generated literal is not a valid C string: %v (%s)", err, lit)
	}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes([]byte(raw))
	if err != nil {
		t.Fatalf("decode GBK bytes: %v", err)
	}
	if string(decoded) != "[状态] LoRa 模组初始化完成\r\n" {
		t.Fatalf("round trip = %q", string(decoded))
	}
}

func TestUARTStringLitUTF8Option(t *testing.T) {
	lit := uartStringLit("状态 UTF-8", "UTF-8")
	if lit != strconv.Quote("状态 UTF-8") {
		t.Fatalf("UTF-8 literal = %s", lit)
	}
}

func TestUARTStringLitASCIIStaysReadable(t *testing.T) {
	lit := uartStringLit("Hello TileMCU\r\n", "")
	if lit != `"Hello TileMCU\r\n"` {
		t.Fatalf("ASCII literal changed: %s", lit)
	}
}

func TestUARTSendDefaultCheckboxesAppendCRLF(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	b := p.AddBlock(r, "uart.send", 0, 0)
	if b == nil {
		t.Fatal("add uart.send failed")
	}
	if b.Params["cr"] != "1" || b.Params["lf"] != "1" {
		t.Fatalf("default checkbox params cr=%q lf=%q, want 1/1", b.Params["cr"], b.Params["lf"])
	}
	if b.Params["data"] != "Hello TileMCU" {
		t.Fatalf("default uart data = %q, want plain text without embedded newline", b.Params["data"])
	}
	mainSrc := generatedMainSource(t, p)
	if !strings.Contains(mainSrc, `"Hello TileMCU\r\n"`) {
		t.Fatalf("expected single CRLF escape in generated main.c:\n%s", mainSrc)
	}
	if strings.Contains(mainSrc, `\\r\\n`) {
		t.Fatalf("generated main.c double-escaped CRLF:\n%s", mainSrc)
	}
}

func TestUARTSendCheckboxCombinations(t *testing.T) {
	cases := []struct {
		name string
		cr   string
		lf   string
		want string
	}{
		{"none", "0", "0", `"Hi"`},
		{"cr", "1", "0", `"Hi\r"`},
		{"lf", "0", "1", `"Hi\n"`},
		{"both", "1", "1", `"Hi\r\n"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewDemoProject()
			r := p.Main()
			b := p.AddBlock(r, "uart.send", 0, 0)
			b.Params["data"] = "Hi"
			b.Params["cr"] = tc.cr
			b.Params["lf"] = tc.lf
			b.Params["tail"] = ""
			mainSrc := generatedMainSource(t, p)
			if !strings.Contains(mainSrc, `tile_uart_send("USART1", `+tc.want+`);`) {
				t.Fatalf("want %s in main.c:\n%s", tc.want, mainSrc)
			}
		})
	}
}

func TestUARTSendLiteralEscapesAreNotDoubleEscaped(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	b := p.AddBlock(r, "uart.send", 0, 0)
	b.Params["data"] = `Temp: %dC\r\n`
	b.Params["args"] = "temp"
	b.Params["cr"] = "0"
	b.Params["lf"] = "0"
	b.Params["tail"] = `END\t`
	mainSrc := generatedMainSource(t, p)
	if !strings.Contains(mainSrc, `snprintf(fmt_buf, sizeof(fmt_buf), "Temp: %dC\r\nEND\t", temp);`) {
		t.Fatalf("literal \\r\\n/\\t should become single C escapes:\n%s", mainSrc)
	}
	if strings.Contains(mainSrc, `\\r\\n`) || strings.Contains(mainSrc, `\\t`) {
		t.Fatalf("generated main.c double-escaped user text:\n%s", mainSrc)
	}
}

func TestUARTSendEscapedBackslashStaysLiteral(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	b := p.AddBlock(r, "uart.send", 0, 0)
	b.Params["data"] = `literal \\r\\n`
	b.Params["cr"] = "0"
	b.Params["lf"] = "0"
	b.Params["tail"] = ""
	mainSrc := generatedMainSource(t, p)
	if !strings.Contains(mainSrc, `"literal \\r\\n"`) {
		t.Fatalf("typed escaped backslashes should remain literal characters on the wire:\n%s", mainSrc)
	}
}

func TestUARTSendLegacyTrailingNewlineMigratesToCheckboxes(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	b := p.AddBlock(r, "uart.send", 0, 0)
	b.Params["data"] = "old\r\n"
	delete(b.Params, "cr")
	delete(b.Params, "lf")
	p.NormalizeForChip()
	mainSrc := generatedMainSource(t, p)
	if b.Params["data"] != "old" || b.Params["cr"] != "1" || b.Params["lf"] != "1" {
		t.Fatalf("legacy migration got data=%q cr=%q lf=%q", b.Params["data"], b.Params["cr"], b.Params["lf"])
	}
	if !strings.Contains(mainSrc, `"old\r\n"`) || strings.Contains(mainSrc, `\\r\\n`) {
		t.Fatalf("legacy newline must migrate without duplicating in main.c:\n%s", mainSrc)
	}
}

func TestUARTSendLegacyLiteralNewlineMigratesToCheckboxes(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	b := p.AddBlock(r, "uart.send", 0, 0)
	b.Params["data"] = `old\r\n`
	delete(b.Params, "cr")
	delete(b.Params, "lf")
	p.NormalizeForChip()
	mainSrc := generatedMainSource(t, p)
	if b.Params["data"] != "old" || b.Params["cr"] != "1" || b.Params["lf"] != "1" {
		t.Fatalf("legacy literal migration got data=%q cr=%q lf=%q", b.Params["data"], b.Params["cr"], b.Params["lf"])
	}
	if !strings.Contains(mainSrc, `"old\r\n"`) || strings.Contains(mainSrc, `\\r\\n`) {
		t.Fatalf("legacy literal newline must become one C CRLF escape:\n%s", mainSrc)
	}
}

func TestUARTSendCheckboxDoesNotDuplicateTypedTrailingNewline(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	b := p.AddBlock(r, "uart.send", 0, 0)
	b.Params["data"] = `Hello\r\n`
	b.Params["cr"] = "1"
	b.Params["lf"] = "1"
	b.Params["tail"] = ""
	mainSrc := generatedMainSource(t, p)
	if !strings.Contains(mainSrc, `tile_uart_send("USART1", "Hello\r\n");`) {
		t.Fatalf("expected one CRLF after Hello:\n%s", mainSrc)
	}
	if strings.Contains(mainSrc, `\r\n\r\n`) || strings.Contains(mainSrc, `\\r\\n`) {
		t.Fatalf("typed newline plus checked CR/LF was duplicated:\n%s", mainSrc)
	}
}

func generatedMainSource(t *testing.T, p *Project) string {
	t.Helper()
	gen := GenerateProject(p)
	for _, f := range gen.Files {
		if f.Path == "Core/Src/main.c" {
			return f.Content
		}
	}
	t.Fatal("generated project missing Core/Src/main.c")
	return ""
}

func TestUARTFormatSpecPositions(t *testing.T) {
	if n := len(uartFormatSpecPositions("进度 100% done")); n != 0 {
		t.Fatalf("plain percent text misdetected: %d specifiers", n)
	}
	if n := len(uartFormatSpecPositions("100%% 完成")); n != 0 {
		t.Fatalf("%%%% must be treated as literal: %d specifiers", n)
	}
	if n := len(uartFormatSpecPositions("a=%d b=%02X c=%ld")); n != 3 {
		t.Fatalf("want 3 specifiers, got %d", n)
	}
}

func TestGeneratedUARTSendUsesGBKByDefault(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	r.Blocks = []*Block{{
		ID:    "b1",
		Type:  "uart.send",
		Label: "串口输出",
		Params: map[string]string{
			"instance": "USART1",
			"data":     "[状态] 初始化完成",
		},
	}}
	gen := GenerateProject(p)
	var mainSrc string
	for _, f := range gen.Files {
		if f.Path == "Core/Src/main.c" {
			mainSrc = f.Content
		}
	}
	if mainSrc == "" {
		t.Fatal("generated project missing Core/Src/main.c")
	}
	if strings.Contains(mainSrc, "初始化完成") {
		t.Fatalf("main.c should emit GBK escapes instead of raw UTF-8 Chinese:\n%s", mainSrc)
	}
	if !strings.Contains(mainSrc, `tile_uart_send("USART1", "`) {
		t.Fatalf("missing uart send call:\n%s", mainSrc)
	}
}

func TestUARTSendFormatAutoInfersVariable(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	r.Blocks = []*Block{
		{ID: "b1", Type: "flow.set", Label: "设置", Params: map[string]string{"variable": "rx_len", "value": "5"}},
		{ID: "b2", Type: "uart.send", Label: "串口输出", Params: map[string]string{
			"instance": "USART1",
			"data":     "[状态] 接收完成，rx_len = %d",
		}},
	}
	gen := GenerateProject(p)
	var mainSrc, header string
	for _, f := range gen.Files {
		if f.Path == "Core/Src/main.c" {
			mainSrc = f.Content
		}
		if f.Path == "Core/Inc/blocks.h" {
			header = f.Content
		}
	}
	if !strings.Contains(mainSrc, `snprintf(fmt_buf, sizeof(fmt_buf),`) || !strings.Contains(mainSrc, `, rx_len);`) {
		t.Fatalf("expected snprintf with inferred rx_len:\n%s", mainSrc)
	}
	if !strings.Contains(header, "#include <stdio.h>") {
		t.Fatalf("blocks.h must include stdio.h when snprintf is used:\n%s", header)
	}
	if len(gen.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", gen.Warnings)
	}
}

func TestUARTSendFormatExplicitArgs(t *testing.T) {
	p := NewDemoProject()
	r := p.Main()
	r.Blocks = []*Block{{
		ID: "b1", Type: "uart.send", Label: "串口输出",
		Params: map[string]string{"instance": "USART1", "data": "count=%d snr=%d", "args": "a, b"},
	}}
	gen := GenerateProject(p)
	var mainSrc string
	for _, f := range gen.Files {
		if f.Path == "Core/Src/main.c" {
			mainSrc = f.Content
		}
	}
	if !strings.Contains(mainSrc, `, a, b);`) {
		t.Fatalf("expected explicit args a, b:\n%s", mainSrc)
	}
}
