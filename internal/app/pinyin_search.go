package app

import (
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// searchTextRange is a half-open range of rune indexes in a display string.
type searchTextRange struct {
	start int
	end   int
}

var searchQueryReplacer = strings.NewReplacer("u:", "v", "ü", "v", "'", "", "’", "", "‘", "")

// searchQueryTokens normalizes a user search query into lowercase tokens.
// It accepts literal text, full pinyin, pinyin initials, mixed pinyin/Latin
// queries, apostrophes (xi'an) and the common ü spellings (lv / lu: / lü).
func searchQueryTokens(query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	q = searchQueryReplacer.Replace(q)
	return strings.Fields(q)
}

// searchTextMatchesQuery reports whether every query token matches the text.
// Matching supports literal substrings, full pinyin, pinyin initials and
// polyphonic characters. Empty queries match everything.
func searchTextMatchesQuery(text, query string) bool {
	return searchTokensMatchText(text, searchQueryTokens(query))
}

func searchTokensMatchText(text string, tokens []string) bool {
	if len(tokens) == 0 {
		return true
	}
	lower := strings.ToLower(text)
	for _, tok := range tokens {
		if tok == "" {
			continue
		}
		if !searchTokenMatchesText(lower, tok) {
			return false
		}
	}
	return true
}

func searchTokenMatchesText(lowerText, token string) bool {
	if token == "" {
		return true
	}
	// Literal substring is by far the most common case and avoids any
	// per-character work for English model names, pin names and Chinese text.
	if strings.Contains(lowerText, token) {
		return true
	}
	// Pinyin matching only makes sense for tokens that contain Latin letters
	// and text that contains at least one CJK ideograph.
	if !tokenHasASCIIAlpha(token) {
		return false
	}
	q0, _ := utf8.DecodeRuneInString(token)
	if !pinyinStartCandidate(lowerText, q0) {
		return false
	}
	// Match directly over the UTF-8 display string without converting the
	// whole label to []rune: chip/model search text is often 100-300 bytes
	// long, and allocating a rune slice per candidate caused tens of MB of
	// garbage per keystroke. The query is tiny, so stack storage covers it.
	var qBuf [64]rune
	q := qBuf[:0]
	for _, r := range token {
		q = append(q, r)
	}
	for i := 0; i < len(lowerText); {
		r, size := decodeSearchRune(lowerText, i)
		// Cheap start filter: a match can only begin with a literal, a CJK
		// rune that has a pinyin reading, or a separator preceding one.
		if r < 0x80 {
			if r != q[0] && !isSearchSkippableRune(r) {
				i += size
				continue
			}
		} else if _, isCJK := pinyinDict[r]; !isCJK && r != q[0] && !isSearchSkippableRune(r) {
			i += size
			continue
		}
		if end := pinyinDFSString(lowerText, i, q, 0, nil); end > i {
			return true
		}
		i += size
	}
	return false
}

func decodeSearchRune(s string, i int) (rune, int) {
	if c := s[i]; c < 0x80 {
		return rune(c), 1
	}
	return utf8.DecodeRuneInString(s[i:])
}

// pinyinDFSString is the allocation-free counterpart of pinyinDFS used by
// passive search matches. ti is a byte offset into text; qi indexes query runes.
func pinyinDFSString(text string, ti int, q []rune, qi int, failed map[int]bool) int {
	if qi == len(q) {
		return ti
	}
	if ti >= len(text) {
		return -1
	}
	key := 0
	if failed != nil {
		key = ti*(len(q)+1) + qi
		if failed[key] {
			return -1
		}
	}
	r, size := decodeSearchRune(text, ti)
	// Skip whitespace and common separators between fields so a compact
	// query like stm32dianchi still matches "STM32 电池管理".
	if isSearchSkippableRune(r) {
		if end := pinyinDFSString(text, ti+size, q, qi, failed); end >= 0 {
			return end
		}
	}
	if r == q[qi] {
		if end := pinyinDFSString(text, ti+size, q, qi+1, failed); end >= 0 {
			return end
		}
	}
	if r >= 0x80 {
		if readings, ok := pinyinDict[r]; ok {
			for rest := readings; rest != ""; {
				py := rest
				if comma := strings.IndexByte(rest, ','); comma >= 0 {
					py = rest[:comma]
					rest = rest[comma+1:]
				} else {
					rest = ""
				}
				if py == "" {
					continue
				}
				if qi+len(py) <= len(q) && runesEqualASCII(q, qi, py) {
					if end := pinyinDFSString(text, ti+size, q, qi+len(py), failed); end >= 0 {
						return end
					}
				}
				if q[qi] == rune(py[0]) {
					if end := pinyinDFSString(text, ti+size, q, qi+1, failed); end >= 0 {
						return end
					}
				}
				rem := len(q) - qi
				if rem > 0 && rem <= len(py) && runesEqualASCII(q, qi, py[:rem]) {
					return ti + size
				}
			}
		}
	}
	if failed != nil {
		failed[key] = true
	}
	return -1
}

// pinyinStartCandidate scans a lower-cased display string once without
// allocating a rune slice and reports whether it contains a CJK reading and
// at least one rune that could start a pinyin match for q0. Most chip/model
// labels are long ASCII strings with a Chinese vendor suffix; rejecting them
// here avoids converting the whole string to []rune for every keystroke.
func pinyinStartCandidate(text string, q0 rune) bool {
	ensurePinyinDict()
	hasCJK := false
	possible := false
	q0ASCII := q0 < 0x80
	for _, r := range text {
		if r < 0x80 {
			if r == q0 {
				possible = true
			}
			continue
		}
		readings, ok := pinyinDict[r]
		if !ok {
			if r == q0 {
				possible = true
			}
			continue
		}
		hasCJK = true
		if r == q0 {
			possible = true
		} else if q0ASCII && !possible {
			for rest := readings; rest != ""; {
				if rest[0] == byte(q0) {
					possible = true
					break
				}
				comma := strings.IndexByte(rest, ',')
				if comma < 0 {
					break
				}
				rest = rest[comma+1:]
			}
		}
		if hasCJK && possible {
			return true
		}
	}
	return hasCJK && possible
}

// searchTokenRanges finds all non-overlapping matches of one normalized token
// in text and returns rune ranges to highlight. A literal occurrence wins so
// code-like searches do not accidentally highlight unrelated CJK readings.
func searchTokenRanges(text, token string) []searchTextRange {
	if token == "" || text == "" {
		return nil
	}
	lower := []rune(strings.ToLower(text))
	q := []rune(strings.ToLower(token))
	if len(q) == 0 {
		return nil
	}
	var literal []searchTextRange
	for i := 0; i+len(q) <= len(lower); {
		if runeSlicesEqualAt(lower, q, i) {
			literal = append(literal, searchTextRange{start: i, end: i + len(q)})
			i += len(q)
			continue
		}
		i++
	}
	if len(literal) > 0 {
		return literal
	}
	if !tokenHasASCIIAlpha(token) || !textHasCJK(string(lower)) {
		return nil
	}
	var out []searchTextRange
	var failed map[int]bool
	for i := 0; i < len(lower); {
		if end, ok := pinyinMatchAt(lower, q, i, failed); ok && end > i {
			out = append(out, searchTextRange{start: i, end: end})
			i = end
			continue
		}
		i++
	}
	return out
}

// searchHighlightRanges combines matches for all query tokens and merges
// overlapping/adjacent ranges. Returned ranges are sorted by start position.
func searchHighlightRanges(text, query string) []searchTextRange {
	if text == "" || strings.TrimSpace(query) == "" {
		return nil
	}
	key := searchHighlightMemoKey{text: text, query: query}
	searchHighlightMemoMu.RLock()
	cached, ok := searchHighlightMemo[key]
	searchHighlightMemoMu.RUnlock()
	if ok {
		return cached
	}
	ranges := computeSearchHighlightRanges(text, query)
	searchHighlightMemoMu.Lock()
	if len(searchHighlightMemo) >= searchHighlightMemoLimit {
		clear(searchHighlightMemo)
	}
	searchHighlightMemo[key] = ranges
	searchHighlightMemoMu.Unlock()
	return ranges
}

type searchHighlightMemoKey struct {
	text  string
	query string
}

const searchHighlightMemoLimit = 1024

var (
	searchHighlightMemoMu sync.RWMutex
	searchHighlightMemo   = make(map[searchHighlightMemoKey][]searchTextRange, 128)
)

// computeSearchHighlightRanges builds highlight ranges without caching.
// Callers must treat the returned slice as read-only; searchHighlightRanges
// memoizes it because dialogs and the palette re-highlight the same visible
// labels on every scroll/hover frame.
func computeSearchHighlightRanges(text, query string) []searchTextRange {
	tokens := searchQueryTokens(query)
	if len(tokens) == 0 {
		return nil
	}
	var ranges []searchTextRange
	for _, tok := range tokens {
		ranges = append(ranges, searchTokenRanges(text, tok)...)
	}
	if len(ranges) == 0 {
		return nil
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].start != ranges[j].start {
			return ranges[i].start < ranges[j].start
		}
		return ranges[i].end < ranges[j].end
	})
	merged := ranges[:1]
	for _, rg := range ranges[1:] {
		last := &merged[len(merged)-1]
		if rg.start <= last.end {
			if rg.end > last.end {
				last.end = rg.end
			}
			continue
		}
		merged = append(merged, rg)
	}
	return merged
}

// searchLiteralRanges finds literal occurrences of query in text. It is used
// by the project search/replace dialog where pinyin matching would surprise
// users because replacement operates on exact source text.
func searchLiteralRanges(text, query string, caseSensitive bool) []searchTextRange {
	query = strings.TrimSpace(query)
	if query == "" || text == "" {
		return nil
	}
	runes := []rune(text)
	q := []rune(query)
	if !caseSensitive {
		runes = []rune(strings.ToLower(text))
		q = []rune(strings.ToLower(query))
	}
	if len(q) == 0 {
		return nil
	}
	var out []searchTextRange
	for i := 0; i+len(q) <= len(runes); {
		if runeSlicesEqualAt(runes, q, i) {
			out = append(out, searchTextRange{start: i, end: i + len(q)})
			i += len(q)
			continue
		}
		i++
	}
	return out
}

func runeSlicesEqualAt(hay, needle []rune, at int) bool {
	if at < 0 || at+len(needle) > len(hay) {
		return false
	}
	for i := range needle {
		if hay[at+i] != needle[i] {
			return false
		}
	}
	return true
}

func runesEqualASCII(q []rune, qi int, s string) bool {
	if qi < 0 || qi+len(s) > len(q) || len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if q[qi+i] != rune(s[i]) {
			return false
		}
	}
	return true
}

// pinyinMatchAt tries to match q starting at text rune index start.
//
// Each CJK rune may consume:
//   - one literal rune (for Chinese literal queries),
//   - a complete pinyin syllable (one of its polyphonic readings),
//   - that syllable's initial letter (pinyin initials: y y f m q),
//   - or, for the final query runes, a prefix of a syllable so incremental
//     typing works ("fen" matches 蜂, "fengm" matches 蜂鸣).
//
// Non-CJK runes match literally. DFS backtracks over polyphonic options.
func pinyinMatchAt(t, q []rune, start int, failed map[int]bool) (int, bool) {
	if start >= len(t) || len(q) == 0 {
		return start, false
	}
	ensurePinyinDict()
	end := pinyinDFS(t, q, start, 0, failed)
	if end < 0 {
		return 0, false
	}
	return end, true
}

// pinyinDFS is a package-level function (not a closure) so matching allocates
// nothing on the hot path. failed may be nil when memoization is not needed.
func pinyinDFS(t, q []rune, ti, qi int, failed map[int]bool) int {
	if qi == len(q) {
		return ti
	}
	if ti >= len(t) {
		return -1
	}
	key := 0
	if failed != nil {
		key = ti*(len(q)+1) + qi
		if failed[key] {
			return -1
		}
	}
	r := t[ti]
	// Skip whitespace and common separators between fields so a compact
	// query like stm32dianchi still matches "STM32 电池管理".
	if isSearchSkippableRune(r) {
		if end := pinyinDFS(t, q, ti+1, qi, failed); end >= 0 {
			return end
		}
	}
	if r == q[qi] {
		if end := pinyinDFS(t, q, ti+1, qi+1, failed); end >= 0 {
			return end
		}
	}
	if r >= 0x80 {
		if readings, ok := pinyinDict[r]; ok {
			for rest := readings; rest != ""; {
				py := rest
				if comma := strings.IndexByte(rest, ','); comma >= 0 {
					py = rest[:comma]
					rest = rest[comma+1:]
				} else {
					rest = ""
				}
				if py == "" {
					continue
				}
				// Full syllable.
				if qi+len(py) <= len(q) && runesEqualASCII(q, qi, py) {
					if end := pinyinDFS(t, q, ti+1, qi+len(py), failed); end >= 0 {
						return end
					}
				}
				// Initial letter.
				if q[qi] == rune(py[0]) {
					if end := pinyinDFS(t, q, ti+1, qi+1, failed); end >= 0 {
						return end
					}
				}
				// Incremental typing: the rest of the query is a prefix of
				// this syllable and ends here.
				rem := len(q) - qi
				if rem > 0 && rem <= len(py) && runesEqualASCII(q, qi, py[:rem]) {
					return ti + 1
				}
			}
		}
	}
	if failed != nil {
		failed[key] = true
	}
	return -1
}

func isSearchSkippableRune(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '·', '/', '\\', '-', '—', '_', ':', '：', ',', '，', '、', ';', '；', '|', '(', ')', '（', '）', '[', ']', '【', '】', '•', '+':
		return true
	}
	return false
}

func tokenHasASCIIAlpha(token string) bool {
	for i := 0; i < len(token); i++ {
		c := token[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			return true
		}
	}
	return false
}

func textHasCJK(s string) bool {
	// Fast byte reject for pure-ASCII strings (most model names and paths).
	nonASCII := false
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			nonASCII = true
			break
		}
	}
	if !nonASCII {
		return false
	}
	ensurePinyinDict()
	for _, r := range s {
		if r < 0x80 {
			continue
		}
		if _, ok := pinyinDict[r]; ok {
			return true
		}
	}
	return false
}
