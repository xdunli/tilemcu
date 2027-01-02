package app

import (
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// ---------- File tree ----------

type fileTreeNode struct {
	Name     string
	Path     string
	IsDir    bool
	Children []*fileTreeNode
	childMap map[string]*fileTreeNode
	Count    int
}

func newFileTreeDir(name, path string) *fileTreeNode {
	return &fileTreeNode{Name: name, Path: path, IsDir: true, childMap: map[string]*fileTreeNode{}}
}

func buildFileTree(paths []string, preferred []string) []*fileTreeNode {
	root := newFileTreeDir("", "")
	for _, p := range paths {
		p = strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/")
		if p == "" {
			continue
		}
		parts := strings.Split(p, "/")
		cur := root
		for i, part := range parts {
			if part == "" {
				continue
			}
			last := i == len(parts)-1
			childPath := part
			if cur.Path != "" {
				childPath = cur.Path + "/" + part
			}
			if last {
				f := &fileTreeNode{Name: part, Path: p, IsDir: false}
				cur.Children = append(cur.Children, f)
				continue
			}
			next, ok := cur.childMap[part]
			if !ok {
				next = newFileTreeDir(part, childPath)
				cur.childMap[part] = next
				cur.Children = append(cur.Children, next)
			}
			cur = next
		}
	}
	prefRank := map[string]int{}
	for i, p := range preferred {
		prefRank[p] = i
	}
	var sortNode func(n *fileTreeNode) int
	sortNode = func(n *fileTreeNode) int {
		sort.SliceStable(n.Children, func(i, j int) bool {
			a, b := n.Children[i], n.Children[j]
			if a.IsDir != b.IsDir {
				return a.IsDir // folders first
			}
			if !a.IsDir {
				ra, oka := prefRank[a.Path]
				rb, okb := prefRank[b.Path]
				if oka || okb {
					if !oka {
						ra = 1 << 20
					}
					if !okb {
						rb = 1 << 20
					}
					if ra != rb {
						return ra < rb
					}
				}
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		})
		if !n.IsDir {
			return 1
		}
		total := 0
		for _, ch := range n.Children {
			total += sortNode(ch)
		}
		n.Count = total
		return total
	}
	sortNode(root)
	return root.Children
}

type fileTreeRow struct {
	Node  *fileTreeNode
	Depth int
}

func flattenFileTree(nodes []*fileTreeNode, collapsed map[string]bool, keyPrefix string, depth int, out *[]fileTreeRow) {
	for _, n := range nodes {
		*out = append(*out, fileTreeRow{Node: n, Depth: depth})
		if n.IsDir {
			if !collapsed[keyPrefix+n.Path] {
				flattenFileTree(n.Children, collapsed, keyPrefix, depth+1, out)
			}
		}
	}
}

func fileIconForName(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.HasSuffix(low, ".c"):
		return "file-code-line"
	case strings.HasSuffix(low, ".h"):
		return "file-text-line"
	case strings.HasSuffix(low, ".cpp") || strings.HasSuffix(low, ".hpp"):
		return "file-code-line"
	case strings.HasSuffix(low, ".s") || strings.HasSuffix(low, ".asm") || strings.HasSuffix(low, ".a51"):
		return "braces-line"
	case strings.HasSuffix(low, ".md"):
		return "book-open-line"
	case strings.HasSuffix(low, ".json"):
		return "braces-line"
	case strings.HasSuffix(low, ".ld") || strings.HasSuffix(low, ".sct"):
		return "node-tree"
	case strings.Contains(low, "makefile") || strings.Contains(low, "cmake"):
		return "tools-line"
	case strings.HasSuffix(low, ".uvprojx") || strings.HasSuffix(low, ".uvproj"):
		return "cpu-line"
	}
	return "file-text-line"
}

// ---------- Syntax highlighting ----------

type codeHighlightState struct {
	inBlockComment bool
	inFence        bool
}

func codeLangForPath(path string) string {
	low := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
	base := low
	if i := strings.LastIndex(low, "/"); i >= 0 {
		base = low[i+1:]
	}
	switch {
	case strings.HasSuffix(base, ".c") || strings.HasSuffix(base, ".h") || strings.HasSuffix(base, ".cpp") || strings.HasSuffix(base, ".hpp") || strings.HasSuffix(base, ".cc"):
		return "c"
	case strings.HasSuffix(base, ".s") || strings.HasSuffix(base, ".asm") || strings.HasSuffix(base, ".a51"):
		return "asm"
	case strings.HasSuffix(base, ".ld") || strings.HasSuffix(base, ".lds") || strings.HasSuffix(base, ".sct"):
		return "ld"
	case strings.HasSuffix(base, ".json") || strings.HasSuffix(base, ".tilemcu"):
		return "json"
	case strings.HasSuffix(base, ".md"):
		return "md"
	case base == "makefile" || strings.Contains(base, "makefile") || strings.HasSuffix(base, ".mk"):
		return "make"
	case base == "cmakelists.txt" || strings.HasSuffix(base, ".cmake"):
		return "cmake"
	case strings.HasSuffix(base, ".txt"):
		return "c"
	}
	return "c"
}

type codeTokKind int

const (
	ctPlain codeTokKind = iota
	ctKeyword
	ctType
	ctString
	ctComment
	ctNumber
	ctPreproc
	ctFunc
	ctPunct
)

type codeToken struct {
	Text string
	Kind codeTokKind
}

func syntaxColor(p palette, k codeTokKind) ui.Color {
	if p.Dark {
		switch k {
		case ctKeyword:
			return ui.Hex("#c792ea")
		case ctType:
			return ui.Hex("#82aaff")
		case ctString:
			return ui.Hex("#c3e88d")
		case ctComment:
			return ui.Hex("#62758f")
		case ctNumber:
			return ui.Hex("#f78c6c")
		case ctPreproc:
			return ui.Hex("#ff9cac")
		case ctFunc:
			return ui.Hex("#82aaff")
		case ctPunct:
			return ui.Hex("#7f90a8")
		}
		return p.Text2
	}
	switch k {
	case ctKeyword:
		return ui.Hex("#7c3aed")
	case ctType:
		return ui.Hex("#2563eb")
	case ctString:
		return ui.Hex("#15803d")
	case ctComment:
		return ui.Hex("#8a98ad")
	case ctNumber:
		return ui.Hex("#b45309")
	case ctPreproc:
		return ui.Hex("#be185d")
	case ctFunc:
		return ui.Hex("#1d4ed8")
	case ctPunct:
		return ui.Hex("#5d6b80")
	}
	return p.Text2
}

var codeCKeywords = map[string]bool{
	"auto": true, "break": true, "case": true, "const": true, "continue": true, "default": true,
	"do": true, "else": true, "enum": true, "extern": true, "for": true, "goto": true, "if": true,
	"inline": true, "register": true, "restrict": true, "return": true, "sizeof": true, "static": true,
	"struct": true, "switch": true, "typedef": true, "union": true, "volatile": true, "while": true,
	"_Static_assert": true, "_Alignof": true, "_Alignas": true, "_Atomic": true, "_Bool": true,
	"true": true, "false": true, "NULL": true, "asm": true, "__asm": true, "__inline": true,
	"__attribute__": true, "__irq": true, "__interrupt": true, "__packed": true, "using": true,
}

var codeCTypes = map[string]bool{
	"void": true, "char": true, "short": true, "int": true, "long": true, "float": true, "double": true,
	"signed": true, "unsigned": true, "size_t": true, "ssize_t": true, "uint8_t": true, "uint16_t": true,
	"uint32_t": true, "uint64_t": true, "int8_t": true, "int16_t": true, "int32_t": true, "int64_t": true,
	"bool": true, "u8": true, "u16": true, "u32": true, "s8": true, "s16": true, "s32": true,
	"HAL_StatusTypeDef": true, "GPIO_TypeDef": true, "I2C_HandleTypeDef": true, "UART_HandleTypeDef": true,
	"SPI_HandleTypeDef": true, "TIM_HandleTypeDef": true, "ADC_HandleTypeDef": true,
}

var codeMakeKeywords = map[string]bool{
	"all": true, "clean": true, "flash": true, "size": true, "sim": true, "run": true, ".PHONY": true,
}

func codeIsIdentStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func codeIsIdentPart(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func appendCodeToken(toks *[]codeToken, text string, kind codeTokKind) {
	if text == "" {
		return
	}
	if len(*toks) > 0 && (*toks)[len(*toks)-1].Kind == kind {
		(*toks)[len(*toks)-1].Text += text
		return
	}
	*toks = append(*toks, codeToken{Text: text, Kind: kind})
}

func tokenizeCLine(line string, st *codeHighlightState) []codeToken {
	toks := []codeToken{}
	i := 0
	if st.inBlockComment {
		if end := strings.Index(line, "*/"); end >= 0 {
			appendCodeToken(&toks, line[:end+2], ctComment)
			st.inBlockComment = false
			i = end + 2
		} else {
			appendCodeToken(&toks, line, ctComment)
			return toks
		}
	}
	// Preprocessor directives: highlight # + directive, then tokenize the rest.
	if strings.TrimSpace(line[i:]) != "" && strings.HasPrefix(strings.TrimLeft(line[i:], " \t"), "#") {
		lead := len(line[i:]) - len(strings.TrimLeft(line[i:], " \t"))
		if lead > 0 {
			appendCodeToken(&toks, line[i:i+lead], ctPlain)
			i += lead
		}
		appendCodeToken(&toks, "#", ctPreproc)
		i++
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			appendCodeToken(&toks, line[i:i+1], ctPlain)
			i++
		}
		start := i
		for i < len(line) && ((line[i] >= 'a' && line[i] <= 'z') || (line[i] >= 'A' && line[i] <= 'Z') || line[i] == '_') {
			i++
		}
		appendCodeToken(&toks, line[start:i], ctPreproc)
	}
	for i < len(line) {
		c := line[i]
		if c == '/' && i+1 < len(line) && line[i+1] == '/' {
			appendCodeToken(&toks, line[i:], ctComment)
			break
		}
		if c == '/' && i+1 < len(line) && line[i+1] == '*' {
			if end := strings.Index(line[i+2:], "*/"); end >= 0 {
				appendCodeToken(&toks, line[i:i+2+end+2], ctComment)
				i += 2 + end + 2
				continue
			}
			appendCodeToken(&toks, line[i:], ctComment)
			st.inBlockComment = true
			break
		}
		if c == '"' || c == '\'' {
			q := c
			start := i
			i++
			for i < len(line) {
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				if line[i] == q {
					i++
					break
				}
				i++
			}
			appendCodeToken(&toks, line[start:i], ctString)
			continue
		}
		r, sz := utf8.DecodeRuneInString(line[i:])
		if unicode.IsDigit(r) || (c == '.' && i+1 < len(line) && line[i+1] >= '0' && line[i+1] <= '9') {
			start := i
			i += sz
			for i < len(line) {
				r2, s2 := utf8.DecodeRuneInString(line[i:])
				if unicode.IsLetter(r2) || unicode.IsDigit(r2) || r2 == '_' || r2 == '.' {
					i += s2
					continue
				}
				break
			}
			appendCodeToken(&toks, line[start:i], ctNumber)
			continue
		}
		if codeIsIdentStart(r) {
			start := i
			i += sz
			for i < len(line) {
				r2, s2 := utf8.DecodeRuneInString(line[i:])
				if !codeIsIdentPart(r2) {
					break
				}
				i += s2
			}
			word := line[start:i]
			kind := ctPlain
			if codeCKeywords[word] {
				kind = ctKeyword
			} else if codeCTypes[word] || strings.HasSuffix(word, "_t") || strings.HasSuffix(word, "_TypeDef") || strings.HasSuffix(word, "_HandleTypeDef") {
				kind = ctType
			} else {
				// Function call / declaration: identifier followed by '('.
				j := i
				for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
					j++
				}
				if j < len(line) && line[j] == '(' {
					kind = ctFunc
				}
			}
			appendCodeToken(&toks, word, kind)
			continue
		}
		if r == ' ' || r == '\t' {
			start := i
			i += sz
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctPlain)
			continue
		}
		if strings.ContainsRune("{}[]();,.:?!=+-*/%&|^~<>@#\\", r) {
			appendCodeToken(&toks, line[i:i+sz], ctPunct)
			i += sz
			continue
		}
		appendCodeToken(&toks, line[i:i+sz], ctPlain)
		i += sz
	}
	return toks
}

func tokenizeSimpleLine(line, lang string, st *codeHighlightState) []codeToken {
	toks := []codeToken{}
	switch lang {
	case "md":
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			st.inFence = !st.inFence
			appendCodeToken(&toks, line, ctString)
			return toks
		}
		if st.inFence {
			appendCodeToken(&toks, line, ctString)
			return toks
		}
		if strings.HasPrefix(trim, "#") {
			appendCodeToken(&toks, line, ctKeyword)
			return toks
		}
		// Inline `code` spans.
		inCode := false
		start := 0
		for i := 0; i < len(line); i++ {
			if line[i] == '`' {
				kind := ctPlain
				if inCode {
					kind = ctString
				}
				appendCodeToken(&toks, line[start:i], kind)
				appendCodeToken(&toks, "`", ctPunct)
				start = i + 1
				inCode = !inCode
			}
		}
		appendCodeToken(&toks, line[start:], ctPlain)
		if len(trim) > 0 && (strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* ")) {
			toks = append([]codeToken{{Text: trim[:1], Kind: ctPunct}}, toks...)
			if len(toks) > 1 && strings.HasPrefix(toks[1].Text, trim[:1]) {
				toks[1].Text = strings.TrimPrefix(toks[1].Text, trim[:1])
			}
		}
		return toks
	case "json":
		return tokenizeJSONLine(line)
	case "asm":
		return tokenizeAsmLine(line, st)
	case "ld":
		return tokenizeLDLine(line, st)
	}
	// Makefile / CMake share a comment + string + variable style tokenizer.
	commentChar := '#'
	for i := 0; i < len(line); {
		c := line[i]
		if c == byte(commentChar) {
			appendCodeToken(&toks, line[i:], ctComment)
			break
		}
		if c == '"' {
			start := i
			i++
			for i < len(line) {
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				if line[i] == '"' {
					i++
					break
				}
				i++
			}
			appendCodeToken(&toks, line[start:i], ctString)
			continue
		}
		if c == '$' && i+1 < len(line) && (line[i+1] == '(' || line[i+1] == '{') {
			open := line[i+1]
			close := byte(')')
			if open == '{' {
				close = '}'
			}
			start := i
			depth := 0
			for i < len(line) {
				if line[i] == open {
					depth++
				} else if line[i] == close {
					depth--
					if depth == 0 {
						i++
						break
					}
				}
				i++
			}
			appendCodeToken(&toks, line[start:i], ctPreproc)
			continue
		}
		if c == ' ' || c == '\t' {
			start := i
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctPlain)
			continue
		}
		start := i
		for i < len(line) {
			ch := line[i]
			if ch == ' ' || ch == '\t' || ch == '#' || ch == '$' || ch == '"' {
				break
			}
			i++
		}
		word := line[start:i]
		kind := ctPlain
		if lang == "cmake" {
			low := strings.ToLower(word)
			switch low {
			case "set", "project", "add_executable", "target_include_directories", "target_compile_definitions", "target_link_options", "target_compile_options", "cmake_minimum_required", "if", "endif", "foreach", "endforeach", "option":
				kind = ctKeyword
			case "on", "off", "true", "false", "private", "public", "language", "languages", "c", "asm":
				kind = ctType
			}
		} else {
			if codeMakeKeywords[word] || strings.HasSuffix(word, ":") {
				kind = ctKeyword
			} else if strings.Contains(word, ":=") || strings.HasSuffix(word, "=") || strings.HasPrefix(word, "-") {
				kind = ctPreproc
			}
		}
		appendCodeToken(&toks, word, kind)
	}
	return toks
}

func tokenizeJSONLine(line string) []codeToken {
	toks := []codeToken{}
	for i := 0; i < len(line); {
		c := line[i]
		if c == '"' {
			start := i
			i++
			for i < len(line) {
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				if line[i] == '"' {
					i++
					break
				}
				i++
			}
			j := i
			for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
				j++
			}
			kind := ctString
			if j < len(line) && line[j] == ':' {
				kind = ctType
			}
			appendCodeToken(&toks, line[start:i], kind)
			continue
		}
		if c == ' ' || c == '\t' {
			start := i
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctPlain)
			continue
		}
		if (c >= '0' && c <= '9') || c == '-' {
			start := i
			i++
			for i < len(line) && ((line[i] >= '0' && line[i] <= '9') || line[i] == '.' || line[i] == 'e' || line[i] == 'E' || line[i] == '-' || line[i] == '+') {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctNumber)
			continue
		}
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' {
			start := i
			i++
			for i < len(line) && ((line[i] >= 'a' && line[i] <= 'z') || (line[i] >= 'A' && line[i] <= 'Z') || (line[i] >= '0' && line[i] <= '9') || line[i] == '_') {
				i++
			}
			w := line[start:i]
			kind := ctPlain
			if w == "true" || w == "false" || w == "null" {
				kind = ctKeyword
			}
			appendCodeToken(&toks, w, kind)
			continue
		}
		if strings.ContainsRune("{}[],:", rune(c)) {
			appendCodeToken(&toks, line[i:i+1], ctPunct)
			i++
			continue
		}
		appendCodeToken(&toks, line[i:i+1], ctPlain)
		i++
	}
	return toks
}

var codeAsmKeywords = map[string]bool{
	"mov": true, "movs": true, "ldr": true, "str": true, "ldm": true, "stm": true, "add": true,
	"sub": true, "mul": true, "and": true, "orr": true, "eor": true, "bic": true, "cmp": true,
	"b": true, "bl": true, "bx": true, "blx": true, "beq": true, "bne": true, "cbz": true, "cbnz": true,
	"push": true, "pop": true, "nop": true, "wfi": true, "svc": true, "mrs": true, "msr": true,
	"lsl": true, "lsr": true, "asr": true, "r0": true, "r1": true, "r2": true, "r3": true, "r4": true,
	"r5": true, "r6": true, "r7": true, "r8": true, "r9": true, "r10": true, "r11": true, "r12": true,
	"sp": true, "lr": true, "pc": true, "section": true, "global": true, "word": true, "weak": true,
}

func tokenizeAsmLine(line string, st *codeHighlightState) []codeToken {
	toks := []codeToken{}
	for i := 0; i < len(line); {
		c := line[i]
		if c == '@' || c == ';' {
			appendCodeToken(&toks, line[i:], ctComment)
			break
		}
		if c == '/' && i+1 < len(line) && line[i+1] == '/' {
			appendCodeToken(&toks, line[i:], ctComment)
			break
		}
		if c == ' ' || c == '\t' {
			start := i
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctPlain)
			continue
		}
		if c == '.' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' {
			start := i
			i++
			for i < len(line) && ((line[i] >= 'a' && line[i] <= 'z') || (line[i] >= 'A' && line[i] <= 'Z') || (line[i] >= '0' && line[i] <= '9') || line[i] == '_' || line[i] == '.') {
				i++
			}
			word := line[start:i]
			kind := ctPlain
			low := strings.ToLower(word)
			if strings.HasPrefix(word, ".") {
				kind = ctPreproc
			} else if codeAsmKeywords[low] {
				kind = ctKeyword
			}
			appendCodeToken(&toks, word, kind)
			continue
		}
		if c >= '0' && c <= '9' {
			start := i
			for i < len(line) && ((line[i] >= '0' && line[i] <= '9') || (line[i] >= 'a' && line[i] <= 'f') || (line[i] >= 'A' && line[i] <= 'F') || line[i] == 'x' || line[i] == 'X') {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctNumber)
			continue
		}
		appendCodeToken(&toks, line[i:i+1], ctPunct)
		i++
	}
	return toks
}

var codeLDKeywords = map[string]bool{
	"MEMORY": true, "SECTIONS": true, "ENTRY": true, "ORIGIN": true, "LENGTH": true, "ALIGN": true,
	"KEEP": true, "PROVIDE": true, "REGION_ALIAS": true, "NOLOAD": true, "AT": true,
	"or": true, "ORG": true, "LEN": true, "origin": true, "length": true,
}

func tokenizeLDLine(line string, st *codeHighlightState) []codeToken {
	// LD uses C-style /* */ comments; strip first when needed.
	if st.inBlockComment {
		if end := strings.Index(line, "*/"); end >= 0 {
			st.inBlockComment = false
			rest := tokenizeLDLine(line[end+2:], st)
			return append([]codeToken{{Text: line[:end+2], Kind: ctComment}}, rest...)
		}
		return []codeToken{{Text: line, Kind: ctComment}}
	}
	if idx := strings.Index(line, "/*"); idx >= 0 {
		left := tokenizeLDLine(line[:idx], st)
		if end := strings.Index(line[idx+2:], "*/"); end >= 0 {
			left = append(left, codeToken{Text: line[idx : idx+2+end+2], Kind: ctComment})
			left = append(left, tokenizeLDLine(line[idx+2+end+2:], st)...)
			return left
		}
		st.inBlockComment = true
		left = append(left, codeToken{Text: line[idx:], Kind: ctComment})
		return left
	}
	toks := []codeToken{}
	for i := 0; i < len(line); {
		c := line[i]
		if c == ' ' || c == '\t' {
			start := i
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctPlain)
			continue
		}
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '.' {
			start := i
			i++
			for i < len(line) && ((line[i] >= 'a' && line[i] <= 'z') || (line[i] >= 'A' && line[i] <= 'Z') || (line[i] >= '0' && line[i] <= '9') || line[i] == '_' || line[i] == '.' || line[i] == '-') {
				i++
			}
			word := line[start:i]
			kind := ctPlain
			if codeLDKeywords[word] {
				kind = ctKeyword
			} else if strings.HasPrefix(word, ".") {
				kind = ctPreproc
			}
			appendCodeToken(&toks, word, kind)
			continue
		}
		if c >= '0' && c <= '9' {
			start := i
			for i < len(line) && ((line[i] >= '0' && line[i] <= '9') || (line[i] >= 'a' && line[i] <= 'f') || (line[i] >= 'A' && line[i] <= 'F') || line[i] == 'x' || line[i] == 'X' || line[i] == 'K' || line[i] == 'M') {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctNumber)
			continue
		}
		if c == '"' {
			start := i
			i++
			for i < len(line) && line[i] != '"' {
				i++
			}
			if i < len(line) {
				i++
			}
			appendCodeToken(&toks, line[start:i], ctString)
			continue
		}
		appendCodeToken(&toks, line[i:i+1], ctPunct)
		i++
	}
	return toks
}

func highlightCodeLine(line, lang string, st *codeHighlightState) []codeToken {
	switch lang {
	case "c":
		return tokenizeCLine(line, st)
	case "make", "cmake", "md":
		return tokenizeSimpleLine(line, lang, st)
	default:
		return tokenizeSimpleLine(line, lang, st)
	}
}

// codeTextRanges turns the same C/asm/linker tokenizer used by the read-only
// preview into TextRanges for an editable TextArea. Start/End are rune offsets
// into content, so the highlight stays aligned across tabs and non-ASCII text
// such as the Chinese comments common in business code.
type codeRangeCacheEntry struct {
	valid   bool
	content string
	lang    string
	dark    bool
	ranges  []ui.TextRange
}

var codeRangeCacheMu sync.Mutex
var codeRangeCache codeRangeCacheEntry

const codeLiveHighlightMaxBytes = 400 << 10

func codeTextRanges(content, path string, p palette) []ui.TextRange {
	if content == "" || len(content) > codeLiveHighlightMaxBytes {
		return nil
	}
	lang := codeLangForPath(path)
	codeRangeCacheMu.Lock()
	if codeRangeCache.valid && codeRangeCache.content == content && codeRangeCache.lang == lang && codeRangeCache.dark == p.Dark {
		ranges := codeRangeCache.ranges
		codeRangeCacheMu.Unlock()
		return ranges
	}
	codeRangeCacheMu.Unlock()

	ranges := buildCodeTextRanges(content, lang, p)
	codeRangeCacheMu.Lock()
	codeRangeCache = codeRangeCacheEntry{valid: true, content: content, lang: lang, dark: p.Dark, ranges: ranges}
	codeRangeCacheMu.Unlock()
	return ranges
}

func buildCodeTextRanges(content, lang string, p palette) []ui.TextRange {
	lines := strings.Split(content, "\n")
	st := &codeHighlightState{}
	ranges := make([]ui.TextRange, 0, len(lines)*8)
	lineStart := 0 // rune offset of the current line
	for li, line := range lines {
		toks := highlightCodeLine(line, lang, st)
		before := len(ranges)
		bytePos, runePos := 0, 0
		ok := true
		for _, tk := range toks {
			if tk.Text == "" {
				continue
			}
			// Some simple tokenizers rewrite markdown bullets; only style a
			// line when every token still maps back to its exact source slice.
			if bytePos+len(tk.Text) > len(line) || line[bytePos:bytePos+len(tk.Text)] != tk.Text {
				ok = false
				break
			}
			n := utf8.RuneCountInString(tk.Text)
			if tk.Kind != ctPlain && n > 0 {
				start := lineStart + runePos
				ranges = append(ranges, ui.TextRange{Start: start, End: start + n, Color: syntaxColor(p, tk.Kind)})
			}
			bytePos += len(tk.Text)
			runePos += n
		}
		if !ok || bytePos != len(line) {
			ranges = ranges[:before]
		}
		lineStart += utf8.RuneCountInString(line)
		if li < len(lines)-1 {
			lineStart++ // the '\n' between lines
		}
	}
	return ranges
}

type codePreviewTokenLine struct {
	lineNo string
	tokens []codeToken
	spans  []ui.Span
}

type codePreviewCacheEntry struct {
	valid     bool
	path      string
	content   string
	maxLines  int
	dark      bool
	lines     []codePreviewTokenLine
	maxCols   int
	truncated bool
}

var codePreviewCacheMu sync.Mutex
var codePreviewCache codePreviewCacheEntry

func highlightedPreviewLines(content, path string, maxLines int, p palette) ([]codePreviewTokenLine, int, bool) {
	codePreviewCacheMu.Lock()
	if codePreviewCache.valid && codePreviewCache.path == path && codePreviewCache.maxLines == maxLines && codePreviewCache.dark == p.Dark && codePreviewCache.content == content {
		lines, maxCols, truncated := codePreviewCache.lines, codePreviewCache.maxCols, codePreviewCache.truncated
		codePreviewCacheMu.Unlock()
		return lines, maxCols, truncated
	}
	codePreviewCacheMu.Unlock()

	rawLines := strings.Split(content, "\n")
	truncated := false
	if len(rawLines) > maxLines {
		rawLines = rawLines[:maxLines]
		truncated = true
	}
	lang := codeLangForPath(path)
	st := &codeHighlightState{}
	lines := make([]codePreviewTokenLine, 0, len(rawLines))
	maxCols := 0
	for li, line := range rawLines {
		disp := strings.ReplaceAll(line, "\t", "    ")
		if cols := utf8.RuneCountInString(disp); cols > maxCols {
			maxCols = cols
		}
		toks := highlightCodeLine(disp, lang, st)
		out := make([]codeToken, 0, len(toks))
		spans := make([]ui.Span, 0, len(toks))
		for _, tk := range toks {
			if tk.Text == "" {
				continue
			}
			txt := strings.ReplaceAll(tk.Text, " ", "\u00a0")
			out = append(out, codeToken{Text: txt, Kind: tk.Kind})
			spans = append(spans, ui.Span{Text: txt, Color: syntaxColor(p, tk.Kind), Font: monoFont, Size: 12.2})
		}
		lines = append(lines, codePreviewTokenLine{lineNo: fmtLineNo(li + 1), tokens: out, spans: spans})
	}
	codePreviewCacheMu.Lock()
	codePreviewCache = codePreviewCacheEntry{valid: true, path: path, content: content, maxLines: maxLines, dark: p.Dark, lines: lines, maxCols: maxCols, truncated: truncated}
	codePreviewCacheMu.Unlock()
	return lines, maxCols, truncated
}

func codePreviewCopyData(parts []ui.SelectedText) transfer.Data {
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
		s := string(runes[start:end])
		s = strings.ReplaceAll(s, "\u00a0", " ")
		out = append(out, s)
	}
	return transfer.TextData(strings.Join(out, "\n"))
}

// codePreviewList renders syntax-highlighted, selectable code using a
// virtualized ui.List so large C/header files only build visible lines per
// frame while supporting both vertical and horizontal scrolling.
func codePreviewList(c *ui.Context, state *ui.ListState, p palette, content, path string, maxLines int) {
	if maxLines <= 0 {
		maxLines = 1200
	}
	lines, maxCols, truncated := highlightedPreviewLines(content, path, maxLines, p)
	totalRows := len(lines)
	if truncated {
		totalRows++
	}
	rowW := float32(maxCols)*7.8 + 80
	if rowW < 300 {
		rowW = 300
	}
	ui.List(c, state, totalRows, func(i int) {
		if i >= len(lines) {
			textT(c, fmtPreviewTruncated(maxLines)).FontSize(11).TextColor(p.Text3).Padding(4, 0).Unselectable()
			return
		}
		spans := lines[i].spans
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			textT(c, lines[i].lineNo).Width(42).Font(monoFont).FontSize(11.3).TextColor(p.Text4).SingleLine().Unselectable()
			if len(spans) == 0 {
				ui.RichText(c, ui.Span{Text: " ", Color: p.Text2}).Font(monoFont).FontSize(12.2).SingleLine()
				return
			}
			ui.RichText(c, spans...).Font(monoFont).FontSize(12.2).TextColor(p.Text2).SingleLine()
		})
	}).Grow(1).FillWidth().Gap(4).Padding(10, 12, 16, 12).RowWidth(rowW).Selectable().CopyData(codePreviewCopyData)
}

// codePreviewView renders syntax-highlighted, selectable code with line numbers.
// A Selectable container shares one text selection across all lines; CopyData
// converts display non-breaking spaces back to ordinary spaces so copied C code
// is valid and line numbers are never included.
func codePreviewView(c *ui.Context, p palette, content, path string, maxLines int) {
	if maxLines <= 0 {
		maxLines = 1200
	}
	lines, _, truncated := highlightedPreviewLines(content, path, maxLines, p)
	ui.Column(c).Gap(4).FillWidth().Selectable().CopyData(codePreviewCopyData).Children(func() {
		for i, line := range lines {
			lineNo := i + 1
			spans := line.spans
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				textT(c, fmtLineNo(lineNo)).Width(42).Font(monoFont).FontSize(11.3).TextColor(p.Text4).SingleLine().Unselectable()
				if len(spans) == 0 {
					ui.RichText(c, ui.Span{Text: " ", Color: p.Text2}).Font(monoFont).FontSize(12.2).SingleLine()
					return
				}
				ui.RichText(c, spans...).Font(monoFont).FontSize(12.2).TextColor(p.Text2).SingleLine()
			})
		}
		if truncated {
			textT(c, fmtPreviewTruncated(maxLines)).FontSize(11).TextColor(p.Text3).Padding(4, 0).Unselectable()
		}
	})
}

func fmtLineNo(n int) string {
	s := "    " + itoaSimple(n)
	if len(s) > 4 {
		s = s[len(s)-4:]
	}
	return s
}

func itoaSimple(n int) string {
	if n == 0 {
		return "0"
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func fmtPreviewTruncated(max int) string {
	return "… 仅预览前 " + itoaSimple(max) + " 行，完整文件请导出工程或打开源码查看。"
}
