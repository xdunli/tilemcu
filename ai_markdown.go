package main

import (
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// mdInline is one styled run of inline Markdown text.
type mdInline struct {
	text   string
	bold   bool
	code   bool
	italic bool
	link   bool
}

// parseMarkdownInline turns lightweight Markdown into styled runs while
// keeping plain C operators (for example "a * b") intact.
func parseMarkdownInline(s string) []mdInline {
	out := []mdInline{}
	var buf strings.Builder
	bold, italic, code := false, false, false
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		out = append(out, mdInline{text: buf.String(), bold: bold, italic: italic, code: code})
		buf.Reset()
	}
	runes := []rune(s)
	for i := 0; i < len(runes); {
		if code {
			if runes[i] == '`' {
				flush()
				code = false
				i++
				continue
			}
			buf.WriteRune(runes[i])
			i++
			continue
		}
		rest := string(runes[i:])
		switch {
		case strings.HasPrefix(rest, "**"):
			flush()
			bold = !bold
			i += 2
		case strings.HasPrefix(rest, "__"):
			flush()
			bold = !bold
			i += 2
		case strings.HasPrefix(rest, "~~"):
			flush()
			i += 2
		case runes[i] == '`':
			flush()
			code = true
			i++
		case runes[i] == '\\' && i+1 < len(runes):
			buf.WriteRune(runes[i+1])
			i += 2
		case runes[i] == '*' && i+1 < len(runes) && runes[i+1] != ' ' && runes[i+1] != '*' && strings.Contains(string(runes[i+1:]), "*"):
			flush()
			italic = !italic
			i++
		case runes[i] == '[':
			if closeLabel := strings.IndexByte(string(runes[i:]), ']'); closeLabel > 0 {
				after := i + closeLabel + 1
				if after < len(runes) && runes[after] == '(' {
					if closeURL := strings.IndexByte(string(runes[after:]), ')'); closeURL > 0 {
						flush()
						label := string(runes[i+1 : i+closeLabel])
						if label != "" {
							out = append(out, mdInline{text: label, bold: bold, italic: italic, link: true})
						}
						i = after + closeURL + 1
						continue
					}
				}
			}
			buf.WriteRune(runes[i])
			i++
		default:
			buf.WriteRune(runes[i])
			i++
		}
	}
	flush()
	return out
}

func mdInlineSpans(text string, p palette, size float32, forceBold bool) []ui.Span {
	parts := parseMarkdownInline(text)
	spans := make([]ui.Span, 0, len(parts))
	for _, part := range parts {
		if part.text == "" {
			continue
		}
		sp := ui.Span{Text: part.text, Color: p.Text, Size: size}
		if forceBold || part.bold {
			sp.Weight = 700
		}
		if part.italic {
			sp.Italic = true
		}
		if part.link {
			sp.Color = p.Accent
			sp.Underline = true
		}
		if part.code {
			sp.Font = monoFont
			sp.Size = size - 0.3
			sp.Color = p.Accent
			sp.Background = p.Surface
			sp.Radius = 4
			sp.PaddingX = 3
			sp.PaddingY = 1
			sp.Text = strings.ReplaceAll(sp.Text, " ", "\u00a0")
		}
		spans = append(spans, sp)
	}
	if len(spans) == 0 {
		spans = append(spans, ui.Span{Text: " ", Color: p.Text, Size: size})
	}
	return spans
}

func markdownHeadingLevel(line string) (int, string) {
	t := strings.TrimLeft(line, " ")
	n := 0
	for n < len(t) && n < 6 && t[n] == '#' {
		n++
	}
	if n > 0 && n < len(t) && t[n] == ' ' {
		return n, strings.TrimSpace(t[n+1:])
	}
	return 0, line
}

func markdownBulletText(line string) (string, bool) {
	t := strings.TrimLeft(line, " ")
	for _, prefix := range []string{"- ", "* ", "+ ", "• "} {
		if strings.HasPrefix(t, prefix) {
			return "• " + strings.TrimPrefix(t, prefix), true
		}
	}
	return line, false
}

func markdownHR(line string) bool {
	t := strings.TrimSpace(line)
	if len(t) < 3 {
		return false
	}
	ch := t[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(t); i++ {
		if t[i] == ch {
			count++
		} else if t[i] != ' ' {
			return false
		}
	}
	return count >= 3
}

// aiChatMarkdownView renders assistant Markdown (bold, inline code, headings,
// lists, fenced code blocks, links) as selectable rich text instead of raw
// markers like **ESP8266EX**.
func aiChatMarkdownView(c *ui.Context, p palette, content string) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	parent := ui.Column(c).FillWidth().Gap(3).Selectable().CopyData(func(parts []ui.SelectedText) transfer.Data {
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			runes := []rune(part.Text)
			start, end := part.Start, part.End
			if start < 0 {
				start = 0
			}
			if end > len(runes) {
				end = len(runes)
			}
			if start > end {
				start, end = end, start
			}
			if start > len(runes) {
				start = len(runes)
			}
			if end < 0 {
				end = 0
			}
			out = append(out, strings.ReplaceAll(string(runes[start:end]), "\u00a0", " "))
		}
		return transfer.TextData(strings.Join(out, "\n"))
	})
	parent.Children(func() {
		inCode := false
		codeLines := []string{}
		flushCode := func() {
			if len(codeLines) == 0 {
				return
			}
			ui.Column(c).FillWidth().Gap(2).Padding(7, 8).Radius(7).Background(p.Surface).Border(1, p.Border).Children(func() {
				for _, cl := range codeLines {
					txt := strings.ReplaceAll(cl, "\t", "    ")
					txt = strings.ReplaceAll(txt, " ", "\u00a0")
					if txt == "" {
						txt = " "
					}
					ui.RichText(c, ui.Span{Text: txt, Font: monoFont, Size: 10.5, Color: p.Text2}).Wrap()
				}
			})
			codeLines = nil
		}
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "```") {
				if inCode {
					flushCode()
					inCode = false
				} else {
					inCode = true
					codeLines = nil
				}
				continue
			}
			if inCode {
				codeLines = append(codeLines, line)
				continue
			}
			if trimmed == "" {
				ui.Box(c).Height(3).Shrink(0)
				continue
			}
			if markdownHR(line) {
				ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
				continue
			}
			if level, rest := markdownHeadingLevel(line); level > 0 {
				size := float32(11.5)
				if level == 1 {
					size = 12.8
				} else if level == 2 {
					size = 12.1
				}
				ui.RichText(c, mdInlineSpans(rest, p, size, true)...).Wrap()
				continue
			}
			if bullet, ok := markdownBulletText(line); ok {
				ui.RichText(c, mdInlineSpans(bullet, p, 11, false)...).Wrap()
				continue
			}
			ui.RichText(c, mdInlineSpans(line, p, 11, false)...).Wrap()
		}
		if inCode {
			flushCode()
		}
	})
}
