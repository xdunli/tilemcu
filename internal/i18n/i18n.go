package i18n

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// DefaultLocale is the source language of the UI strings compiled into the
// application. All other languages are translated at runtime from external
// language files (never embedded in the binary or the WASM module).
const DefaultLocale = "zh-CN"

type LocaleSpec struct {
	Code       string
	NativeName string
	// EnglishName is only used in file metadata / diagnostics.
	EnglishName string
}

var SupportedLocales = []LocaleSpec{
	{Code: "zh-CN", NativeName: "简体中文", EnglishName: "Simplified Chinese"},
	{Code: "en", NativeName: "English", EnglishName: "English"},
	{Code: "fr", NativeName: "Français", EnglishName: "French"},
	{Code: "de", NativeName: "Deutsch", EnglishName: "German"},
	{Code: "es", NativeName: "Español", EnglishName: "Spanish"},
	{Code: "ja", NativeName: "日本語", EnglishName: "Japanese"},
}

// NormalizeLocale maps user/browser/persisted locale aliases to one of the
// supported canonical codes. Unknown values return "".
func NormalizeLocale(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	if s == "" {
		return ""
	}
	base := s
	if i := strings.IndexByte(base, '-'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "zh":
		return "zh-CN"
	case "en", "fr", "de", "es", "ja":
		return base
	}
	return ""
}

func LocaleNativeName(code string) string {
	code = NormalizeLocale(code)
	for _, spec := range SupportedLocales {
		if spec.Code == code {
			return spec.NativeName
		}
	}
	return "简体中文"
}

func LocaleCodeByNativeName(name string) string {
	name = strings.TrimSpace(name)
	for _, spec := range SupportedLocales {
		if spec.NativeName == name {
			return spec.Code
		}
	}
	return ""
}

// localePattern matches a source string containing printf-style placeholders
// (for example "已复制 %s") and turns the formatted runtime message back into
// the translated template.
type localePattern struct {
	re    *regexp.Regexp
	trans string
}

type LocaleBundle struct {
	Locale     string            `json:"locale"`
	Name       string            `json:"name"`
	NativeName string            `json:"nativeName"`
	Messages   map[string]string `json:"messages"`
	// Terms is a secondary phrase table used for dynamic messages that are not
	// listed verbatim in Messages. Longer terms win over shorter ones.
	Terms map[string]string `json:"terms"`

	patterns     []localePattern
	termsReplace *strings.Replacer
}

var activeLocale atomic.Pointer[LocaleBundle]

func ActiveLocaleCode() string {
	if b := activeLocale.Load(); b != nil && b.Locale != "" {
		return NormalizeLocale(b.Locale)
	}
	return DefaultLocale
}

func SetActiveLocaleBundle(code string, b *LocaleBundle) {
	canonical := NormalizeLocale(code)
	if canonical == "" {
		canonical = DefaultLocale
	}
	if canonical == DefaultLocale || b == nil {
		activeLocale.Store(nil)
		SyncMyGoLocale(canonical)
		return
	}
	activeLocale.Store(b)
	SyncMyGoLocale(canonical)
}

// T translates a UI string using the currently loaded external language
// bundle. With no bundle (zh-CN baseline or failed load) it returns s as-is.
func T(s string) string {
	if s == "" {
		return s
	}
	b := activeLocale.Load()
	if b == nil {
		return s
	}
	if v, ok := b.Messages[s]; ok && v != "" {
		return v
	}
	for _, p := range b.patterns {
		if m := p.re.FindStringSubmatch(s); m != nil {
			return applyLocalePattern(p.trans, m[1:])
		}
	}
	if b.termsReplace != nil {
		return b.termsReplace.Replace(s)
	}
	return s
}

// hasLocaleFormatVerb reports whether s contains a printf-style conversion
// verb other than a literal %%.
func hasLocaleFormatVerb(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '%' {
			i++
			continue
		}
		if _, _, ok := parseFormatVerbAt(s, i); ok {
			return true
		}
	}
	return false
}

// parseFormatVerbAt parses a printf conversion starting at s[i] == '%'. It
// returns the index just past the verb, whether there is a capture, and true
// for a valid conversion.
func parseFormatVerbAt(s string, i int) (next int, capture bool, ok bool) {
	if i >= len(s) || s[i] != '%' {
		return i, false, false
	}
	j := i + 1
	if j < len(s) && s[j] == '%' {
		return j + 1, false, true
	}
	for j < len(s) && strings.ContainsRune("#0- +", rune(s[j])) {
		j++
	}
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j < len(s) && s[j] == '.' {
		j++
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
	}
	if j >= len(s) {
		return i + 1, false, false
	}
	verb := s[j]
	switch verb {
	case 'v', 's', 'd', 'f', 'g', 'e', 'x', 'X', 'o', 'b', 't', 'c', 'p', 'U', 'q':
		return j + 1, true, true
	}
	return i + 1, false, false
}

func compileLocalePattern(key, trans string) (*localePattern, bool) {
	var re strings.Builder
	re.WriteString("^")
	groups := 0
	for i := 0; i < len(key); {
		if key[i] == '%' {
			if next, capture, ok := parseFormatVerbAt(key, i); ok {
				if capture {
					re.WriteString("(.+?)")
					groups++
				} else {
					re.WriteString("%")
				}
				i = next
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(key[i:])
		re.WriteString(regexp.QuoteMeta(string(r)))
		i += size
	}
	if groups == 0 {
		// Only literal %% in the source, which is an exact string anyway.
		return nil, false
	}
	re.WriteString("$")
	compiled, err := regexp.Compile(re.String())
	if err != nil {
		return nil, false
	}
	return &localePattern{re: compiled, trans: trans}, true
}

func applyLocalePattern(trans string, groups []string) string {
	var out strings.Builder
	gi := 0
	for i := 0; i < len(trans); {
		if trans[i] == '%' {
			if next, capture, ok := parseFormatVerbAt(trans, i); ok {
				if capture {
					if gi < len(groups) {
						out.WriteString(groups[gi])
						gi++
					}
					i = next
					continue
				}
				out.WriteByte('%')
				i = next
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(trans[i:])
		out.WriteRune(r)
		i += size
	}
	return out.String()
}

// LoadLocaleBundleFromBytes validates and compiles one external language file.
func LoadLocaleBundleFromBytes(requestedLocale string, raw []byte) (*LocaleBundle, error) {
	canonical := NormalizeLocale(requestedLocale)
	if canonical == "" {
		return nil, fmt.Errorf("不支持的语言代码：%s", requestedLocale)
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	if text == "" {
		return nil, errors.New("语言文件内容为空")
	}
	var b LocaleBundle
	if err := json.Unmarshal([]byte(text), &b); err != nil {
		return nil, fmt.Errorf("语言文件格式错误：%w", err)
	}
	declared := NormalizeLocale(b.Locale)
	if declared != "" && declared != canonical {
		return nil, fmt.Errorf("语言文件声明为 %s，与请求的 %s 不一致", declared, canonical)
	}
	b.Locale = canonical
	if strings.TrimSpace(b.NativeName) == "" {
		b.NativeName = LocaleNativeName(canonical)
	}
	if strings.TrimSpace(b.Name) == "" {
		b.Name = b.NativeName
	}
	if b.Messages == nil {
		b.Messages = map[string]string{}
	}
	// Build printf-template patterns; more specific keys (longer literal
	// source strings) are checked first.
	type patternEntry struct {
		key string
		val string
	}
	var entries []patternEntry
	for k, v := range b.Messages {
		if k == "" || v == "" || !hasLocaleFormatVerb(k) {
			continue
		}
		entries = append(entries, patternEntry{key: k, val: v})
	}
	sort.Slice(entries, func(i, j int) bool {
		if len(entries[i].key) != len(entries[j].key) {
			return len(entries[i].key) > len(entries[j].key)
		}
		return entries[i].key < entries[j].key
	})
	for _, e := range entries {
		if p, ok := compileLocalePattern(e.key, e.val); ok {
			b.patterns = append(b.patterns, *p)
		}
	}
	// Compile phrase table, longest source term first.
	if len(b.Terms) > 0 {
		keys := make([]string, 0, len(b.Terms))
		for k, v := range b.Terms {
			if k != "" && v != "" {
				keys = append(keys, k)
			}
		}
		sort.Slice(keys, func(i, j int) bool {
			ri, rj := utf8.RuneCountInString(keys[i]), utf8.RuneCountInString(keys[j])
			if ri != rj {
				return ri > rj
			}
			return keys[i] < keys[j]
		})
		pairs := make([]string, 0, len(keys)*2)
		for _, k := range keys {
			pairs = append(pairs, k, b.Terms[k])
		}
		b.termsReplace = strings.NewReplacer(pairs...)
	}
	return &b, nil
}

// ResetActiveLocale restores the baseline locale state (used by tests).
func ResetActiveLocale() {
	activeLocale.Store(nil)
	SyncMyGoLocale(DefaultLocale)
}
