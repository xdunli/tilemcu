package main

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Template sharing works in two layers:
//
//  1. Every template carries a stable, six-character share code. Built-in
//     preset codes are derived deterministically from the template ID so they
//     stay identical across desktop/browser builds and app updates. Personal
//     ("我的模板") codes are generated with crypto/rand and persisted in
//     user_templates.json. Built-in codes always start with a letter, personal
//     codes always start with a digit, so the two namespaces can never collide
//     even before the browser has fetched the lazy template catalogue.
//
//  2. A built-in template link is short (https://go.tilemcu.com/?tpl=CODE).
//     A personal template link also embeds a gzip+base64url snapshot in the URL
//     fragment (#td=...), which never reaches the static server and lets the
//     recipient open the template on another device without any backend.
const (
	templateShareBaseURL           = "https://go.tilemcu.com/"
	templateShareCodeLen           = 6
	templateShareMaxPayloadChars   = 16000
	templateShareMaxDecodedBytes   = maxUserTemplateBytes
	templateSharePayloadVersion    = 1
	templateShareAlphabet          = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	templateShareLetterAlphabet    = "ABCDEFGHJKMNPQRSTUVWXYZ"
	templateShareDigitAlphabet     = "23456789"
	templateShareBuiltinHashDomain = "tilemcu-template-share-v1:"
)

// TemplateShareTarget is the parsed share information carried by a URL.
type TemplateShareTarget struct {
	Code    string
	Payload string
}

type templateShareIndex struct {
	key    uint64
	byID   map[string]string
	byCode map[string]string
}

var (
	templateShareIndexMu    sync.Mutex
	templateShareIndexCache *templateShareIndex

	templateShareRandomReader io.Reader = rand.Reader
)

// normalizeTemplateShareCode canonicalises user-entered / pasted codes.
// Returns "" when the value cannot be a six-character TileMCU share code.
func normalizeTemplateShareCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	code = strings.TrimPrefix(code, "#")
	code = strings.TrimPrefix(code, "ID")
	code = strings.TrimSpace(code)
	if len(code) != templateShareCodeLen {
		return ""
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(templateShareAlphabet, rune(code[i])) {
			return ""
		}
	}
	return code
}

func isBuiltinTemplateShareCode(code string) bool {
	code = normalizeTemplateShareCode(code)
	return code != "" && strings.ContainsRune(templateShareLetterAlphabet, rune(code[0]))
}

func isUserTemplateShareCode(code string) bool {
	code = normalizeTemplateShareCode(code)
	return code != "" && strings.ContainsRune(templateShareDigitAlphabet, rune(code[0]))
}

// deriveTemplateShareCode turns a seed into a deterministic six-character code.
// firstAlphabet restricts the leading character so built-in and personal code
// namespaces stay disjoint; attempt > 0 is used to resolve collisions.
func deriveTemplateShareCode(firstAlphabet, seed string, attempt int) string {
	input := templateShareBuiltinHashDomain + seed
	if attempt > 0 {
		input = fmt.Sprintf("%s#%d", input, attempt)
	}
	sum := sha256.Sum256([]byte(input))
	var out [templateShareCodeLen]byte
	first := int(binary.BigEndian.Uint32(sum[:4]) % uint32(len(firstAlphabet)))
	out[0] = firstAlphabet[first]
	rest := binary.BigEndian.Uint32(sum[4:8])
	for i := 1; i < templateShareCodeLen; i++ {
		out[i] = templateShareAlphabet[int(rest)%len(templateShareAlphabet)]
		rest /= uint32(len(templateShareAlphabet))
	}
	return string(out[:])
}

// builtinTemplateShareIndexFor builds (or reuses) the deterministic code index
// for the supplied template list. The cache key hashes the sorted ID set so a
// test or future dynamic catalogue cannot observe stale codes.
func builtinTemplateShareIndexFor(list []ProjectTemplate) *templateShareIndex {
	if len(list) == 0 {
		return &templateShareIndex{byID: map[string]string{}, byCode: map[string]string{}}
	}
	ids := make([]string, 0, len(list))
	for i := range list {
		id := strings.TrimSpace(list[i].ID)
		if id != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	h := fnv.New64a()
	for _, id := range ids {
		_, _ = h.Write([]byte(id))
		_, _ = h.Write([]byte{0})
	}
	key := h.Sum64()
	templateShareIndexMu.Lock()
	if templateShareIndexCache != nil && templateShareIndexCache.key == key && len(templateShareIndexCache.byID) == len(ids) {
		idx := templateShareIndexCache
		templateShareIndexMu.Unlock()
		return idx
	}
	templateShareIndexMu.Unlock()

	idx := &templateShareIndex{
		key:    key,
		byID:   make(map[string]string, len(ids)),
		byCode: make(map[string]string, len(ids)),
	}
	for _, id := range ids {
		for attempt := 0; ; attempt++ {
			code := deriveTemplateShareCode(templateShareLetterAlphabet, id, attempt)
			if _, exists := idx.byCode[code]; exists {
				continue
			}
			idx.byID[id] = code
			idx.byCode[code] = id
			break
		}
	}
	templateShareIndexMu.Lock()
	templateShareIndexCache = idx
	templateShareIndexMu.Unlock()
	return idx
}

// builtinTemplateShareIndex returns the code index for the active built-in
// catalogue. On the browser build it is empty until the lazy project_templates
// chunk has been fetched, which callers handle by waiting for that chunk.
func builtinTemplateShareIndex() *templateShareIndex {
	if len(presetProjectTemplateMeta) > 0 {
		return builtinTemplateShareIndexFor(presetProjectTemplateMeta)
	}
	catalog := lazyTemplateCatalog()
	if len(catalog) > 0 {
		return builtinTemplateShareIndexFor(catalog)
	}
	return builtinTemplateShareIndexFor(nil)
}

func builtinTemplateShareCodeByID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	return builtinTemplateShareIndex().byID[id]
}

// applyBuiltinTemplateShareCodes fills ShareCode on a built-in template list.
func applyBuiltinTemplateShareCodes(list []ProjectTemplate) {
	if len(list) == 0 {
		return
	}
	idx := builtinTemplateShareIndexFor(list)
	for i := range list {
		if code, ok := idx.byID[strings.TrimSpace(list[i].ID)]; ok {
			list[i].ShareCode = code
		}
	}
}

// templateShareCode resolves the six-character code for a template value from
// either the picker catalogue or an adapter that has not filled ShareCode yet.
func templateShareCode(t ProjectTemplate) string {
	if code := normalizeTemplateShareCode(t.ShareCode); code != "" {
		return code
	}
	if ProjectTemplateIsUserTemplate(t) {
		id := UserTemplateIDFromTemplate(t)
		for _, u := range LoadUserProjectTemplates() {
			if u.ID == id {
				if code := normalizeTemplateShareCode(u.ShareCode); code != "" {
					return code
				}
			}
		}
		return ""
	}
	return builtinTemplateShareCodeByID(t.ID)
}

// generateUniqueUserTemplateShareCode creates a random code in the personal
// namespace (leading digit) that is not already present in used.
func generateUniqueUserTemplateShareCode(used map[string]bool) string {
	for attempt := 0; attempt < 512; attempt++ {
		var buf [templateShareCodeLen]byte
		if _, err := io.ReadFull(templateShareRandomReader, buf[:]); err != nil {
			// Extremely unlikely fallback: mix time + attempt into a code that
			// still goes through the same uniqueness check.
			sum := sha256.Sum256([]byte(fmt.Sprintf("tilemcu-user-share:%d:%d:%d", time.Now().UnixNano(), attempt, len(used))))
			copy(buf[:], sum[:templateShareCodeLen])
		}
		var out [templateShareCodeLen]byte
		out[0] = templateShareDigitAlphabet[int(buf[0])%len(templateShareDigitAlphabet)]
		for i := 1; i < templateShareCodeLen; i++ {
			out[i] = templateShareAlphabet[int(buf[i])%len(templateShareAlphabet)]
		}
		code := string(out[:])
		if !used[code] {
			used[code] = true
			return code
		}
	}
	// Deterministic last resort if a broken random source keeps colliding.
	for n := 0; ; n++ {
		code := deriveTemplateShareCode(templateShareDigitAlphabet, fmt.Sprintf("user-fallback:%d:%d", time.Now().UnixNano(), n), 0)
		if !used[code] {
			used[code] = true
			return code
		}
	}
}

// BuildBuiltinTemplateShareLink returns the short share URL for a built-in code.
func BuildBuiltinTemplateShareLink(code string) (string, error) {
	code = normalizeTemplateShareCode(code)
	if code == "" {
		return "", fmt.Errorf("模板缺少有效的六位分享码")
	}
	return templateShareBaseURL + "?tpl=" + url.QueryEscape(code), nil
}

func buildShareURLWithPayload(code, payload string) string {
	link := templateShareBaseURL + "?tpl=" + url.QueryEscape(code)
	if payload != "" {
		link += "#td=" + url.QueryEscape(payload)
	}
	return link
}

type sharedTemplatePayload struct {
	Version     int      `json:"v"`
	ShareCode   string   `json:"s"`
	Name        string   `json:"n"`
	Description string   `json:"d,omitempty"`
	Chip        string   `json:"c,omitempty"`
	Project     *Project `json:"p"`
}

// EncodeUserTemplateSharePayload serialises a personal template snapshot into
// a compact gzip+base64url string suitable for a URL fragment.
func EncodeUserTemplateSharePayload(u UserProjectTemplate) (string, error) {
	name, err := sanitizeUserTemplateName(u.Name)
	if err != nil {
		return "", err
	}
	desc, err := sanitizeUserTemplateDesc(u.Description)
	if err != nil {
		return "", err
	}
	code := normalizeTemplateShareCode(u.ShareCode)
	if !isUserTemplateShareCode(code) {
		return "", fmt.Errorf("模板缺少有效的分享码，请重新保存模板后再分享")
	}
	cp, err := cloneProjectForUserTemplate(u.Project)
	if err != nil {
		return "", err
	}
	cp.Name = name
	if desc != "" {
		cp.Description = desc
	}
	chip := strings.TrimSpace(u.Chip)
	if chip == "" {
		chip = strings.TrimSpace(cp.Chip)
	}
	payload := sharedTemplatePayload{
		Version:     templateSharePayloadVersion,
		ShareCode:   code,
		Name:        name,
		Description: desc,
		Chip:        chip,
		Project:     cp,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	if len(raw) > templateShareMaxDecodedBytes {
		return "", fmt.Errorf("工程内容过大（%s），无法生成分享链接", formatFileSize(int64(len(raw))))
	}
	var compressed bytes.Buffer
	zw, err := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := zw.Write(raw); err != nil {
		_ = zw.Close()
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(compressed.Bytes())
	if len(encoded) > templateShareMaxPayloadChars {
		return "", fmt.Errorf("模板内容较大（压缩后 %s），无法放入分享链接；可通过导出工程文件分享", formatFileSize(int64(len(encoded))))
	}
	return encoded, nil
}

// UserTemplateShareLink builds a self-contained share URL for a personal
// template (short code in the query + snapshot payload in the fragment).
func UserTemplateShareLink(u UserProjectTemplate) (string, error) {
	code := normalizeTemplateShareCode(u.ShareCode)
	if !isUserTemplateShareCode(code) {
		return "", fmt.Errorf("模板缺少有效的分享码，请重新保存模板后再分享")
	}
	payload, err := EncodeUserTemplateSharePayload(u)
	if err != nil {
		return "", err
	}
	return buildShareURLWithPayload(code, payload), nil
}

// UserTemplateFromSharePayload decodes and validates a #td=... payload into a
// one-off ProjectTemplate. The snapshot is deep-copied, so building/using it
// never mutates the decoded data. If wantCode is non-empty it must match the
// payload's embedded code (guards against mismatched/truncated links).
func UserTemplateFromSharePayload(encoded, wantCode string) (ProjectTemplate, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return ProjectTemplate{}, fmt.Errorf("分享链接缺少模板内容")
	}
	if len(encoded) > templateShareMaxPayloadChars+1024 {
		return ProjectTemplate{}, fmt.Errorf("分享链接内容过长，无法解析")
	}
	compressed, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return ProjectTemplate{}, fmt.Errorf("模板分享数据编码无效")
	}
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return ProjectTemplate{}, fmt.Errorf("模板分享数据压缩格式无效")
	}
	defer zr.Close()
	raw, err := io.ReadAll(io.LimitReader(zr, templateShareMaxDecodedBytes+1))
	if err != nil {
		return ProjectTemplate{}, fmt.Errorf("读取模板分享数据失败：%w", err)
	}
	if len(raw) > templateShareMaxDecodedBytes {
		return ProjectTemplate{}, fmt.Errorf("分享链接中的模板内容过大")
	}
	var payload sharedTemplatePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ProjectTemplate{}, fmt.Errorf("模板分享数据格式无效")
	}
	if payload.Version != templateSharePayloadVersion {
		return ProjectTemplate{}, fmt.Errorf("不支持的分享模板版本（%d）", payload.Version)
	}
	name, err := sanitizeUserTemplateName(payload.Name)
	if err != nil {
		return ProjectTemplate{}, fmt.Errorf("分享模板名称无效：%w", err)
	}
	desc, err := sanitizeUserTemplateDesc(payload.Description)
	if err != nil {
		return ProjectTemplate{}, fmt.Errorf("分享模板说明无效：%w", err)
	}
	if payload.Project == nil {
		return ProjectTemplate{}, fmt.Errorf("分享链接中缺少工程内容")
	}
	cp, err := cloneProjectForUserTemplate(payload.Project)
	if err != nil {
		return ProjectTemplate{}, fmt.Errorf("分享模板工程内容无效：%w", err)
	}
	payloadCode := normalizeTemplateShareCode(payload.ShareCode)
	want := normalizeTemplateShareCode(wantCode)
	if payloadCode == "" || !isUserTemplateShareCode(payloadCode) {
		return ProjectTemplate{}, fmt.Errorf("分享模板缺少有效分享码")
	}
	if want != "" && want != payloadCode {
		return ProjectTemplate{}, fmt.Errorf("分享链接校验失败：模板码与模板内容不一致")
	}
	cp.Name = name
	if desc != "" {
		cp.Description = desc
	}
	chip := strings.TrimSpace(payload.Chip)
	if chip == "" {
		chip = strings.TrimSpace(cp.Chip)
	}
	u := UserProjectTemplate{
		ID:          "shared-" + payloadCode,
		Name:        name,
		Description: desc,
		Chip:        chip,
		ShareCode:   payloadCode,
		Project:     cp,
	}
	pt := UserProjectTemplateToProjectTemplate(u)
	pt.ID = "shared-" + payloadCode
	pt.Badge = "分享模板"
	pt.ShareCode = payloadCode
	return pt, nil
}

// ParseTemplateShareLink extracts tpl / template / td share parameters from a
// URL query or fragment. It returns found=false for unrelated URLs, and a
// non-nil error only when share parameters are present but malformed.
func ParseTemplateShareLink(rawURL string) (TemplateShareTarget, bool, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return TemplateShareTarget{}, false, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		if strings.Contains(rawURL, "tpl=") || strings.Contains(rawURL, "template=") || strings.Contains(rawURL, "td=") {
			return TemplateShareTarget{}, true, fmt.Errorf("模板分享链接格式无效")
		}
		return TemplateShareTarget{}, false, nil
	}
	q := u.Query()
	frags, _ := url.ParseQuery(strings.TrimPrefix(u.Fragment, "#"))
	firstNonEmpty := func(values ...string) string {
		for _, v := range values {
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	rawCode := firstNonEmpty(q.Get("tpl"), q.Get("template"), frags.Get("tpl"), frags.Get("template"))
	payload := firstNonEmpty(q.Get("td"), frags.Get("td"))
	if rawCode == "" && payload == "" {
		return TemplateShareTarget{}, false, nil
	}
	code := ""
	if rawCode != "" {
		code = normalizeTemplateShareCode(rawCode)
		if code == "" {
			return TemplateShareTarget{}, true, fmt.Errorf("模板分享码「%s」格式不正确（应为 6 位字母和数字）", rawCode)
		}
	}
	return TemplateShareTarget{Code: code, Payload: payload}, true, nil
}

// StripTemplateShareParams removes share parameters from a URL so the address
// bar can be cleaned after the shared template has been loaded (refreshing the
// page should not repeatedly replace the project being edited).
func StripTemplateShareParams(rawURL string) (string, bool) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL, false
	}
	changed := false
	q := u.Query()
	for _, key := range []string{"tpl", "template", "td"} {
		if q.Has(key) {
			q.Del(key)
			changed = true
		}
	}
	if changed {
		u.RawQuery = q.Encode()
	}
	if u.Fragment != "" {
		if frags, err := url.ParseQuery(strings.TrimPrefix(u.Fragment, "#")); err == nil {
			fragChanged := false
			for _, key := range []string{"tpl", "template", "td"} {
				if frags.Has(key) {
					frags.Del(key)
					fragChanged = true
				}
			}
			if fragChanged {
				changed = true
				u.RawFragment = ""
				if len(frags) == 0 {
					u.Fragment = ""
				} else {
					u.Fragment = frags.Encode()
				}
			}
		}
	}
	if !changed {
		return rawURL, false
	}
	return u.String(), true
}

// ResolveTemplateShareCode looks up a six-character code in the built-in
// catalogue and then in the local personal templates.
func ResolveTemplateShareCode(code string) (ProjectTemplate, error) {
	normalized := normalizeTemplateShareCode(code)
	if normalized == "" {
		return ProjectTemplate{}, fmt.Errorf("模板分享码格式不正确（应为 6 位字母和数字）")
	}
	if isBuiltinTemplateShareCode(normalized) {
		idx := builtinTemplateShareIndex()
		if id, ok := idx.byCode[normalized]; ok {
			if t := TemplateByID(id); t != nil {
				t.ShareCode = normalized
				return *t, nil
			}
		}
	}
	if isUserTemplateShareCode(normalized) {
		for _, u := range LoadUserProjectTemplates() {
			if normalizeTemplateShareCode(u.ShareCode) == normalized {
				pt := UserProjectTemplateToProjectTemplate(u)
				pt.ShareCode = normalized
				return pt, nil
			}
		}
	}
	return ProjectTemplate{}, fmt.Errorf("未找到模板分享码「%s」对应的模板，请确认链接完整或模板仍存在", normalized)
}

// ResolveTemplateShareTarget turns a parsed link target into a ProjectTemplate.
func ResolveTemplateShareTarget(target TemplateShareTarget) (ProjectTemplate, error) {
	if strings.TrimSpace(target.Payload) != "" {
		return UserTemplateFromSharePayload(target.Payload, target.Code)
	}
	return ResolveTemplateShareCode(target.Code)
}

// TemplateShareLinkForTemplate builds the public share URL for a template
// chosen in the picker (built-in or personal).
func (a *App) TemplateShareLinkForTemplate(t ProjectTemplate) (string, error) {
	if ProjectTemplateIsUserTemplate(t) {
		id := UserTemplateIDFromTemplate(t)
		find := func(list []UserProjectTemplate) (UserProjectTemplate, bool) {
			for _, u := range list {
				if u.ID == id {
					return u, true
				}
			}
			// The card's ShareCode is a reliable fallback if the local id changed
			// while the picker was open.
			code := normalizeTemplateShareCode(t.ShareCode)
			if code != "" {
				for _, u := range list {
					if normalizeTemplateShareCode(u.ShareCode) == code {
						return u, true
					}
				}
			}
			return UserProjectTemplate{}, false
		}
		if u, ok := find(a.userTemplates); ok {
			return UserTemplateShareLink(u)
		}
		if u, ok := find(LoadUserProjectTemplates()); ok {
			return UserTemplateShareLink(u)
		}
		return "", fmt.Errorf("模板不存在或已被删除")
	}
	code := templateShareCode(t)
	if code == "" {
		return "", fmt.Errorf("模板缺少有效的六位分享码")
	}
	return BuildBuiltinTemplateShareLink(code)
}
