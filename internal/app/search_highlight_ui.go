package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// searchHighlightBackground returns the shared inline highlight color for
// search matches. It works on both light and dark palettes because it blends
// the warning/accent hue with transparency.
func searchHighlightBackground(p palette) ui.Color {
	return p.Warn.Alpha(0.32)
}

func buildHighlightSpans(text string, ranges []searchTextRange, p palette) []ui.Span {
	runes := []rune(text)
	bg := searchHighlightBackground(p)
	spans := make([]ui.Span, 0, len(ranges)*2+1)
	pos := 0
	for _, rg := range ranges {
		if rg.start < pos {
			rg.start = pos
		}
		if rg.end > len(runes) {
			rg.end = len(runes)
		}
		if rg.start >= rg.end {
			continue
		}
		if rg.start > pos {
			spans = append(spans, ui.Span{Text: string(runes[pos:rg.start])})
		}
		spans = append(spans, ui.Span{
			Text:       string(runes[rg.start:rg.end]),
			Background: bg,
			Radius:     3,
			Color:      p.Text,
		})
		pos = rg.end
	}
	if pos < len(runes) {
		spans = append(spans, ui.Span{Text: string(runes[pos:])})
	}
	return spans
}

// searchHighlightElement renders text with pinyin/literal search matches
// highlighted. If nothing matches it falls back to a normal Text element.
func searchHighlightElement(c *ui.Context, p palette, text, query string, fontSize float32, color ui.Color, bold bool) ui.Element {
	ranges := searchHighlightRanges(text, query)
	if len(ranges) == 0 {
		e := textT(c, text).FontSize(fontSize).TextColor(color)
		if bold {
			e = e.Bold()
		}
		return e
	}
	e := ui.RichText(c, buildHighlightSpans(text, ranges, p)...).FontSize(fontSize).TextColor(color)
	if bold {
		e = e.Bold()
	}
	return e
}

// literalHighlightElement highlights exact literal occurrences (used by the
// project search/replace dialog where replacement must stay text-exact).
func literalHighlightElement(c *ui.Context, p palette, text, query string, caseSensitive bool, fontSize float32, color ui.Color, mono bool) ui.Element {
	ranges := searchLiteralRanges(text, query, caseSensitive)
	if len(ranges) == 0 {
		e := textT(c, text).FontSize(fontSize).TextColor(color)
		if mono {
			e = e.Font(monoFont)
		}
		return e
	}
	e := ui.RichText(c, buildHighlightSpans(text, ranges, p)...).FontSize(fontSize).TextColor(color)
	if mono {
		e = e.Font(monoFont)
	}
	return e
}

// searchQueryDisplay trims a query for compact UI hints; kept in one place so
// tooltips and highlights never show a leading/trailing space artifact.
func searchQueryDisplay(query string) string {
	return strings.TrimSpace(query)
}
