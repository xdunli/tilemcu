package main

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const maxSearchHits = 500

// SearchOptions controls which parts of a project a text search covers.
type SearchOptions struct {
	MatchCase       bool
	IncludeRoutines bool
	IncludeBlocks   bool
	IncludeBusiness bool
	IncludeSources  bool
}

func DefaultSearchOptions() SearchOptions {
	return SearchOptions{IncludeRoutines: true, IncludeBlocks: true, IncludeBusiness: true, IncludeSources: true}
}

// SearchHit locates one textual match in a project. Line and Column are
// 1-based; block hits use Line=1 and Column relative to the preview text.
type SearchHit struct {
	Kind        string // routine, block.label, block.param, business, source
	RoutineID   string
	RoutineName string
	BlockID     string
	BlockLabel  string
	ParamKey    string
	File        string
	Line        int
	Column      int
	Preview     string
}

func (h SearchHit) KindLabel() string {
	switch h.Kind {
	case "routine":
		return "子程序"
	case "block.label":
		return "积木标题"
	case "block.param":
		if h.ParamKey != "" {
			return "积木参数 · " + h.ParamKey
		}
		return "积木参数"
	case "business":
		return "业务代码"
	case "source":
		return "源码文件"
	case "source.path":
		return "源码文件名"
	default:
		return "匹配"
	}
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func foldASCII(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

// indexFoldASCII is a zero-allocation case-insensitive index for ASCII
// needles. UTF-8 continuation bytes are always >= 0x80, so folding only ASCII
// bytes cannot create false matches inside multibyte characters.
func indexFoldASCII(s, q string) int {
	if q == "" {
		return 0
	}
	n := len(q)
	first := foldASCII(q[0])
	for i := 0; i+n <= len(s); i++ {
		if foldASCII(s[i]) != first {
			continue
		}
		ok := true
		for j := 1; j < n; j++ {
			if foldASCII(s[i+j]) != foldASCII(q[j]) {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

func searchIndex(s, query string, matchCase bool) (int, bool) {
	if query == "" {
		return -1, false
	}
	if matchCase {
		i := strings.Index(s, query)
		return i, i >= 0
	}
	if isASCII(query) {
		i := indexFoldASCII(s, query)
		return i, i >= 0
	}
	low := strings.ToLower(s)
	idx := strings.Index(low, strings.ToLower(query))
	return idx, idx >= 0
}

func runeColumn(s string, byteIndex int) int {
	if byteIndex <= 0 {
		return 1
	}
	if byteIndex > len(s) {
		byteIndex = len(s)
	}
	return utf8.RuneCountInString(s[:byteIndex]) + 1
}

func searchPreview(text string) string {
	text = strings.ReplaceAll(text, "\r", "")
	text = strings.ReplaceAll(text, "\t", " ")
	text = strings.TrimSpace(text)
	const limit = 180
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit-1]) + "…"
}

func searchLines(content, query string, matchCase bool, kind, file string, out *[]SearchHit, truncated *bool) {
	start := 0
	for lineNo := 1; start <= len(content); lineNo++ {
		if len(*out) >= maxSearchHits {
			*truncated = true
			return
		}
		line := content[start:]
		if nl := strings.IndexByte(line, '\n'); nl >= 0 {
			line = line[:nl]
		}
		line = strings.TrimSuffix(line, "\r")
		if pos, ok := searchIndex(line, query, matchCase); ok {
			*out = append(*out, SearchHit{
				Kind:    kind,
				File:    file,
				Line:    lineNo,
				Column:  runeColumn(line, pos),
				Preview: searchPreview(line),
			})
		}
		nl := strings.IndexByte(content[start:], '\n')
		if nl < 0 {
			break
		}
		start += nl + 1
	}
}

// SearchProject scans blocks, routines, business code and all project source
// files. Results are deterministic and capped at maxSearchHits.
func SearchProject(p *Project, query string, opts SearchOptions) ([]SearchHit, bool) {
	if p == nil {
		return nil, false
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, false
	}
	hits := []SearchHit{}
	truncated := false
	add := func(h SearchHit) bool {
		if len(hits) >= maxSearchHits {
			truncated = true
			return false
		}
		hits = append(hits, h)
		return true
	}

	if opts.IncludeRoutines {
		for _, r := range p.Routines {
			if r == nil {
				continue
			}
			if len(hits) >= maxSearchHits {
				truncated = true
				break
			}
			type routineField struct {
				label string
				text  string
			}
			fields := []routineField{}
			if name := strings.TrimSpace(r.Name); name != "" {
				fields = append(fields, routineField{"名称", name})
			}
			if id := strings.TrimSpace(r.ID); id != "" && id != strings.TrimSpace(r.Name) {
				fields = append(fields, routineField{"函数名", id})
			}
			if sig := strings.TrimSpace(r.Signature); sig != "" {
				fields = append(fields, routineField{"签名", sig})
			}
			if ref := strings.TrimSpace(r.SourceRef); ref != "" {
				fields = append(fields, routineField{"来源", ref})
			}
			for _, field := range fields {
				pos, ok := searchIndex(field.text, query, opts.MatchCase)
				if !ok {
					continue
				}
				preview := field.text
				if len(fields) > 1 {
					preview = field.label + "：" + field.text
				}
				add(SearchHit{
					Kind:        "routine",
					RoutineID:   r.ID,
					RoutineName: r.Name,
					Line:        1,
					Column:      runeColumn(field.text, pos),
					Preview:     searchPreview(preview),
				})
				break
			}
		}
	}

	if opts.IncludeBlocks {
		for _, r := range p.Routines {
			if r == nil {
				continue
			}
			if len(hits) >= maxSearchHits {
				truncated = true
				break
			}
			for _, b := range r.Blocks {
				if b == nil {
					continue
				}
				if len(hits) >= maxSearchHits {
					truncated = true
					break
				}
				label := BlockLabel(b, p)
				if b.Label != "" {
					label = b.Label
				}
				if pos, ok := searchIndex(label, query, opts.MatchCase); ok {
					add(SearchHit{
						Kind:        "block.label",
						RoutineID:   r.ID,
						RoutineName: r.Name,
						BlockID:     b.ID,
						BlockLabel:  label,
						Line:        1,
						Column:      runeColumn(label, pos),
						Preview:     searchPreview(label),
					})
				}
				keys := make([]string, 0, len(b.Params))
				for k := range b.Params {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					val := b.Params[k]
					pos, ok := searchIndex(val, query, opts.MatchCase)
					if !ok {
						continue
					}
					preview := searchPreview(k + " = " + val)
					h := SearchHit{
						Kind:        "block.param",
						RoutineID:   r.ID,
						RoutineName: r.Name,
						BlockID:     b.ID,
						BlockLabel:  label,
						ParamKey:    k,
						Line:        1,
						Preview:     preview,
					}
					if pos >= 0 {
						h.Column = runeColumn(val, pos)
					}
					if !add(h) {
						break
					}
				}
			}
		}
	}

	if opts.IncludeBusiness && len(hits) < maxSearchHits {
		searchLines(p.BusinessCode, query, opts.MatchCase, "business", "业务代码", &hits, &truncated)
	}

	if opts.IncludeSources && len(hits) < maxSearchHits {
		paths := make([]string, 0, len(p.ImportedFiles)+len(p.ExtraSources))
		seen := map[string]bool{}
		for path := range p.ImportedFiles {
			if !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
		}
		for path := range p.ExtraSources {
			if !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
		}
		sort.Strings(paths)
		for _, path := range paths {
			if pos, ok := searchIndex(path, query, opts.MatchCase); ok {
				if !add(SearchHit{
					Kind:    "source.path",
					File:    path,
					Column:  runeColumn(path, pos),
					Preview: path,
				}) {
					break
				}
			}
			content, ok := p.ExtraSources[path]
			if !ok {
				content = p.ImportedFiles[path]
			}
			if strings.ContainsRune(content, 0) {
				continue
			}
			searchLines(content, query, opts.MatchCase, "source", path, &hits, &truncated)
			if truncated || len(hits) >= maxSearchHits {
				truncated = true
				break
			}
		}
	}
	return hits, truncated
}

func replaceAllText(s, query, replacement string, matchCase bool) (string, int) {
	if query == "" || s == "" {
		return s, 0
	}
	if matchCase {
		n := strings.Count(s, query)
		if n == 0 {
			return s, 0
		}
		return strings.ReplaceAll(s, query, replacement), n
	}
	re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return s, 0
	}
	idx := re.FindAllStringIndex(s, -1)
	if len(idx) == 0 {
		return s, 0
	}
	return re.ReplaceAllStringFunc(s, func(string) string { return replacement }), len(idx)
}

type ReplaceResult struct {
	Total        int
	Routines     int
	Blocks       int
	Code         int
	Source       int
	RoutineIDMap map[string]string `json:"-"`
}

func rewriteRoutineIDRefs(p *Project, oldID, newID string) {
	if p == nil || oldID == "" || newID == "" || oldID == newID {
		return
	}
	if p.MainRoutine == oldID {
		p.MainRoutine = newID
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b != nil && b.Type == "call.routine" && b.Params != nil && b.Params["routine"] == oldID {
				b.Params["routine"] = newID
			}
		}
	}
}

func routineIDInUse(p *Project, id string, except *Routine) bool {
	for _, r := range p.Routines {
		if r != nil && r != except && r.ID == id {
			return true
		}
	}
	return false
}

// ReplaceAllInProject replaces every occurrence of query in the selected
// project scopes and returns how many replacements were made per category.
func ReplaceAllInProject(p *Project, query, replacement string, opts SearchOptions) ReplaceResult {
	res := ReplaceResult{}
	if p == nil {
		return res
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return res
	}
	if opts.IncludeRoutines {
		res.RoutineIDMap = map[string]string{}
		for _, r := range p.Routines {
			if r == nil {
				continue
			}
			if next, n := replaceAllText(r.Name, query, replacement, opts.MatchCase); n > 0 {
				r.Name = next
				res.Routines += n
				res.Total += n
			}
			if next, n := replaceAllText(r.ID, query, replacement, opts.MatchCase); n > 0 && strings.TrimSpace(next) != "" && !routineIDInUse(p, next, r) {
				oldID := r.ID
				r.ID = next
				rewriteRoutineIDRefs(p, oldID, next)
				if res.RoutineIDMap == nil {
					res.RoutineIDMap = map[string]string{}
				}
				res.RoutineIDMap[oldID] = next
				res.Routines += n
				res.Total += n
			}
			if next, n := replaceAllText(r.Signature, query, replacement, opts.MatchCase); n > 0 {
				r.Signature = next
				res.Routines += n
				res.Total += n
			}
		}
	}
	if opts.IncludeBlocks {
		for _, r := range p.Routines {
			if r == nil {
				continue
			}
			for _, b := range r.Blocks {
				if b == nil {
					continue
				}
				if next, n := replaceAllText(b.Label, query, replacement, opts.MatchCase); n > 0 {
					b.Label = next
					res.Blocks += n
					res.Total += n
				}
				keys := make([]string, 0, len(b.Params))
				for k := range b.Params {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					if next, n := replaceAllText(b.Params[k], query, replacement, opts.MatchCase); n > 0 {
						b.Params[k] = next
						res.Blocks += n
						res.Total += n
					}
				}
			}
		}
	}
	if opts.IncludeBusiness {
		if next, n := replaceAllText(p.BusinessCode, query, replacement, opts.MatchCase); n > 0 {
			p.BusinessCode = next
			res.Code += n
			res.Total += n
		}
	}
	if opts.IncludeSources {
		replaceMap := func(m map[string]string) {
			for path, content := range m {
				if strings.ContainsRune(content, 0) {
					continue
				}
				if next, n := replaceAllText(content, query, replacement, opts.MatchCase); n > 0 {
					m[path] = next
					res.Source += n
					res.Total += n
				}
			}
		}
		replaceMap(p.ExtraSources)
		replaceMap(p.ImportedFiles)
	}
	return res
}

func replaceOnLine(content, query, replacement string, line int, matchCase bool) (string, bool) {
	if line < 1 {
		line = 1
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if line > len(lines) {
		return content, false
	}
	next, n := replaceAllText(lines[line-1], query, replacement, matchCase)
	if n == 0 {
		return content, false
	}
	lines[line-1] = next
	return strings.Join(lines, "\n"), true
}

// ReplaceSearchHit replaces matching text only in the target referenced by a
// single SearchHit (one block label/param, one business line, one source line,
// or one routine name). It returns true when something changed.
func ReplaceSearchHit(p *Project, query, replacement string, opts SearchOptions, hit SearchHit) bool {
	if p == nil || strings.TrimSpace(query) == "" {
		return false
	}
	switch hit.Kind {
	case "routine":
		r := p.RoutineByID(hit.RoutineID)
		if r == nil {
			return false
		}
		changed := false
		if next, n := replaceAllText(r.Name, query, replacement, opts.MatchCase); n > 0 {
			r.Name = next
			changed = true
		}
		if next, n := replaceAllText(r.ID, query, replacement, opts.MatchCase); n > 0 && strings.TrimSpace(next) != "" && !routineIDInUse(p, next, r) {
			oldID := r.ID
			r.ID = next
			rewriteRoutineIDRefs(p, oldID, next)
			changed = true
		}
		if next, n := replaceAllText(r.Signature, query, replacement, opts.MatchCase); n > 0 {
			r.Signature = next
			changed = true
		}
		return changed
	case "block.label":
		r, b, _ := p.FindBlock(hit.BlockID)
		if b == nil || r == nil {
			return false
		}
		next, n := replaceAllText(b.Label, query, replacement, opts.MatchCase)
		if n == 0 {
			return false
		}
		b.Label = next
		return true
	case "block.param":
		r, b, _ := p.FindBlock(hit.BlockID)
		if b == nil || r == nil || b.Params == nil {
			return false
		}
		val, ok := b.Params[hit.ParamKey]
		if !ok {
			return false
		}
		next, n := replaceAllText(val, query, replacement, opts.MatchCase)
		if n == 0 {
			return false
		}
		b.Params[hit.ParamKey] = next
		return true
	case "business":
		next, ok := replaceOnLine(p.BusinessCode, query, replacement, hit.Line, opts.MatchCase)
		if ok {
			p.BusinessCode = next
		}
		return ok
	case "source":
		if content, ok := p.ExtraSources[hit.File]; ok {
			next, changed := replaceOnLine(content, query, replacement, hit.Line, opts.MatchCase)
			if changed {
				p.ExtraSources[hit.File] = next
			}
			return changed
		}
		if content, ok := p.ImportedFiles[hit.File]; ok {
			next, changed := replaceOnLine(content, query, replacement, hit.Line, opts.MatchCase)
			if changed {
				p.ImportedFiles[hit.File] = next
			}
			return changed
		}
	}
	return false
}
