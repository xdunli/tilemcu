package app

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBuiltinTemplateShareCodesStableUniqueAndResolvable(t *testing.T) {
	all := ListProjectTemplates()
	if len(all) == 0 {
		t.Fatalf("built-in template catalogue is empty")
	}
	seen := make(map[string]string, len(all))
	for _, tpl := range all {
		code := tpl.ShareCode
		if !isBuiltinTemplateShareCode(code) {
			t.Fatalf("template %q got invalid built-in share code %q", tpl.ID, code)
		}
		if prev, dup := seen[code]; dup {
			t.Fatalf("duplicate share code %s shared by %q and %q", code, prev, tpl.ID)
		}
		seen[code] = tpl.ID
		if got := builtinTemplateShareCodeByID(tpl.ID); got != code {
			t.Fatalf("template %q code mismatch: list=%q index=%q", tpl.ID, code, got)
		}
	}
	// Codes must not depend on catalogue order and must stay stable.
	reversed := make([]ProjectTemplate, len(all))
	for i := range all {
		reversed[len(all)-1-i] = all[i]
	}
	idx := builtinTemplateShareIndexFor(reversed)
	for _, tpl := range all {
		if idx.byID[tpl.ID] != tpl.ShareCode {
			t.Fatalf("reversed catalogue changed code for %q: %q vs %q", tpl.ID, idx.byID[tpl.ID], tpl.ShareCode)
		}
	}
	// Every code resolves to its template.
	for _, tpl := range []ProjectTemplate{all[0], all[len(all)/2], all[len(all)-1]} {
		resolved, err := ResolveTemplateShareCode(tpl.ShareCode)
		if err != nil {
			t.Fatalf("resolve %s (%s): %v", tpl.ID, tpl.ShareCode, err)
		}
		if resolved.ID != tpl.ID || resolved.ShareCode != tpl.ShareCode {
			t.Fatalf("resolve mismatch: got %+v, want id=%q code=%q", resolved, tpl.ID, tpl.ShareCode)
		}
	}
	// Share code participates in template search.
	filtered := filterTemplatesByQuery(all, all[0].ShareCode)
	found := false
	for _, tpl := range filtered {
		if tpl.ID == all[0].ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("searching by share code %q did not find template %q", all[0].ShareCode, all[0].ID)
	}
	link, err := BuildBuiltinTemplateShareLink(all[0].ShareCode)
	if err != nil {
		t.Fatal(err)
	}
	if link != "https://go.tilemcu.com/?tpl="+all[0].ShareCode {
		t.Fatalf("unexpected built-in share link: %q", link)
	}
}

func TestUserTemplateShareCodePersistAndLegacyBackfill(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())

	codes := map[string]bool{}
	var templates []UserProjectTemplate
	for i := 0; i < 3; i++ {
		p := NewProject("工程", "STM32F103C8T6")
		u, _, err := SaveCurrentProjectAsUserTemplate(p, "模板"+string(rune('A'+i)), "")
		if err != nil {
			t.Fatalf("save template %d: %v", i, err)
		}
		if !isUserTemplateShareCode(u.ShareCode) {
			t.Fatalf("saved template got invalid share code %q", u.ShareCode)
		}
		if codes[u.ShareCode] {
			t.Fatalf("duplicate user share code %q", u.ShareCode)
		}
		codes[u.ShareCode] = true
		templates = append(templates, u)
	}
	loaded := LoadUserProjectTemplates()
	if len(loaded) != 3 {
		t.Fatalf("expected 3 loaded templates, got %d", len(loaded))
	}
	for i := range loaded {
		if loaded[i].ShareCode != templates[i].ShareCode {
			t.Fatalf("template %d code changed after reload: %q -> %q", i, templates[i].ShareCode, loaded[i].ShareCode)
		}
	}

	// A legacy file without shareCode must be backfilled and persisted so the
	// same template keeps a stable link across reloads.
	legacyPath := userTemplatesPath()
	legacyProject := NewProject("旧工程", "STM32F103C8T6")
	raw, err := json.Marshal(userTemplateFile{Version: 1, Templates: []UserProjectTemplate{{
		ID: "ut1", Name: "旧模板", Description: "旧说明", Chip: "STM32F103C8T6", Project: legacyProject,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	first := LoadUserProjectTemplates()
	if len(first) != 1 || !isUserTemplateShareCode(first[0].ShareCode) {
		t.Fatalf("legacy backfill failed: %+v", first)
	}
	code := first[0].ShareCode
	persisted, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	var stored userTemplateFile
	if err := json.Unmarshal(persisted, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored.Templates) != 1 || stored.Templates[0].ShareCode != code {
		t.Fatalf("backfilled share code was not persisted: %+v", stored.Templates)
	}
	second := LoadUserProjectTemplates()
	if len(second) != 1 || second[0].ShareCode != code {
		t.Fatalf("backfilled code changed across reloads: %q -> %+v", code, second)
	}

	// Invalid, colliding and built-in-form user codes are repaired.
	conflictProject := NewProject("冲突", "STM32F103C8T6")
	conflictRaw, err := json.Marshal(userTemplateFile{Version: 1, Templates: []UserProjectTemplate{
		{ID: "ut1", ShareCode: "234567", Name: "一", Project: conflictProject},
		{ID: "ut2", ShareCode: "234567", Name: "二", Project: conflictProject},
		{ID: "ut3", ShareCode: "ABCDEF", Name: "三", Project: conflictProject},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, conflictRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	repaired := LoadUserProjectTemplates()
	if len(repaired) != 3 {
		t.Fatalf("expected 3 repaired templates, got %d", len(repaired))
	}
	seen := map[string]bool{}
	for _, u := range repaired {
		if !isUserTemplateShareCode(u.ShareCode) {
			t.Fatalf("repaired template has invalid code %q", u.ShareCode)
		}
		if seen[u.ShareCode] {
			t.Fatalf("repaired user share codes still collide: %+v", repaired)
		}
		seen[u.ShareCode] = true
	}
}

func TestUserTemplateSharePayloadRoundTripAndValidation(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())

	p := NewProject("分享测试工程", "STM32F103C8T6")
	p.Description = "原始工程描述"
	p.Variables = []VarDef{{Name: "temp_c", Type: "float", Init: "1.5"}}
	p.Routines[0].Blocks = append(p.Routines[0].Blocks, &Block{
		ID: "b1", Type: "gpio.init", Label: "LED 初始化",
		X: 12, Y: 24, Params: map[string]string{"pin": "PA5"},
	})
	u, _, err := SaveCurrentProjectAsUserTemplate(p, "可分享模板", "跨设备导入用")
	if err != nil {
		t.Fatalf("save template: %v", err)
	}
	if !isUserTemplateShareCode(u.ShareCode) {
		t.Fatalf("unexpected share code %q", u.ShareCode)
	}
	link, err := UserTemplateShareLink(u)
	if err != nil {
		t.Fatalf("build user share link: %v", err)
	}
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "go.tilemcu.com" || parsed.Query().Get("tpl") != u.ShareCode {
		t.Fatalf("unexpected share URL: %s", link)
	}
	if !strings.Contains(link, "#td=") {
		t.Fatalf("user share link missing #td payload: %s", link)
	}

	target, found, parseErr := ParseTemplateShareLink(link)
	if parseErr != nil || !found {
		t.Fatalf("parse share link: found=%v err=%v", found, parseErr)
	}
	if target.Code != u.ShareCode || strings.TrimSpace(target.Payload) == "" {
		t.Fatalf("unexpected parsed target: %+v", target)
	}
	pt, err := ResolveTemplateShareTarget(target)
	if err != nil {
		t.Fatalf("resolve share target: %v", err)
	}
	if pt.Name != "可分享模板" || pt.Description != "跨设备导入用" || pt.Chip != "STM32F103C8T6" || pt.ShareCode != u.ShareCode {
		t.Fatalf("unexpected shared template metadata: %+v", pt)
	}
	if pt.ID != "shared-"+u.ShareCode || pt.Badge != "分享模板" {
		t.Fatalf("unexpected shared template identity: %+v", pt)
	}
	built := pt.Build()
	if built == nil || built.Name != "可分享模板" || built.Description != "跨设备导入用" {
		t.Fatalf("unexpected built shared project: %+v", built)
	}
	if len(built.Routines) != 1 || len(built.Routines[0].Blocks) != 1 || built.Routines[0].Blocks[0].Params["pin"] != "PA5" {
		t.Fatalf("shared project lost blocks: %+v", built.Routines)
	}
	if len(built.Variables) != 1 || built.Variables[0].Name != "temp_c" {
		t.Fatalf("shared project lost variables: %+v", built.Variables)
	}
	// Mutation isolation: building twice must not leak edits.
	built.Routines[0].Blocks[0].Params["pin"] = "PB12"
	builtAgain := pt.Build()
	if builtAgain.Routines[0].Blocks[0].Params["pin"] != "PA5" {
		t.Fatalf("shared template snapshot was mutated through built project")
	}

	// Stripping share params must remove both query code and fragment payload,
	// while preserving unrelated query/fragment parameters.
	stripped, changed := StripTemplateShareParams(link)
	if !changed {
		t.Fatalf("share params were not detected")
	}
	strippedURL, err := url.Parse(stripped)
	if err != nil {
		t.Fatal(err)
	}
	if strippedURL.Query().Has("tpl") || strings.Contains(stripped, "td=") {
		t.Fatalf("share params still present after strip: %s", stripped)
	}
	keepURL := "https://go.tilemcu.com/?foo=1&tpl=" + u.ShareCode + "#bar=2&td=abc"
	cleaned, changed := StripTemplateShareParams(keepURL)
	if !changed || !strings.Contains(cleaned, "foo=1") || !strings.Contains(cleaned, "bar=2") || strings.Contains(cleaned, "tpl=") || strings.Contains(cleaned, "td=") {
		t.Fatalf("unexpected cleaned URL: %s", cleaned)
	}

	// Mismatched link code vs payload code must be rejected.
	wrongTarget := target
	wrongTarget.Code = "234567"
	if wrongTarget.Code == target.Code {
		wrongTarget.Code = "234568"
	}
	if _, err := ResolveTemplateShareTarget(wrongTarget); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("expected code mismatch error, got %v", err)
	}
	// Truncated / garbage payloads must fail cleanly.
	if _, err := ResolveTemplateShareTarget(TemplateShareTarget{Code: u.ShareCode, Payload: "not-a-valid-payload"}); err == nil {
		t.Fatalf("garbage payload should fail")
	}
	truncated := target
	truncated.Payload = target.Payload[:len(target.Payload)/2]
	if _, err := ResolveTemplateShareTarget(truncated); err == nil {
		t.Fatalf("truncated payload should fail")
	}
}

func TestUserTemplateSharePayloadTooLarge(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	p := NewProject("大工程", "STM32F103C8T6")
	var sb strings.Builder
	seed := []byte("tilemcu-share-size-test")
	for i := 0; i < 900; i++ {
		sum := sha256.Sum256(seed)
		sb.WriteString(base64.RawStdEncoding.EncodeToString(sum[:]))
		seed = append([]byte(nil), sum[:]...)
	}
	p.ImportedFiles = map[string]string{"big.c": sb.String()}
	u := UserProjectTemplate{
		ID: "ut1", ShareCode: "234567", Name: "大工程", Project: p, Chip: "STM32F103C8T6",
	}
	if _, err := EncodeUserTemplateSharePayload(u); err == nil {
		t.Fatalf("oversized template payload should not fit in a share link")
	} else if !strings.Contains(err.Error(), "分享链接") {
		t.Fatalf("unexpected oversized error: %v", err)
	}
}

func TestParseTemplateShareLinkVariants(t *testing.T) {
	if _, found, err := ParseTemplateShareLink("https://go.tilemcu.com/"); found || err != nil {
		t.Fatalf("plain URL should not be a share link: found=%v err=%v", found, err)
	}
	target, found, err := ParseTemplateShareLink("https://go.tilemcu.com/?tpl=abc234")
	if err != nil || !found || target.Code != "ABC234" || target.Payload != "" {
		t.Fatalf("query tpl parse failed: %+v found=%v err=%v", target, found, err)
	}
	target, found, err = ParseTemplateShareLink("https://go.tilemcu.com/#tpl=234abc&td=eyJ2IjoxfQ")
	if err != nil || !found || target.Code != "234ABC" || target.Payload != "eyJ2IjoxfQ" {
		t.Fatalf("hash share parse failed: %+v found=%v err=%v", target, found, err)
	}
	target, found, err = ParseTemplateShareLink("https://go.tilemcu.com/?template=ABC234#td=payload")
	if err != nil || !found || target.Code != "ABC234" || target.Payload != "payload" {
		t.Fatalf("template alias parse failed: %+v found=%v err=%v", target, found, err)
	}
	if _, found, err := ParseTemplateShareLink("https://go.tilemcu.com/?tpl=short"); !found || err == nil {
		t.Fatalf("malformed code should be reported: found=%v err=%v", found, err)
	}
}

func TestTemplateShareAppApplyAndPickerDisplay(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.projectDirty = false
	a.proj = NewProject("源工程", "STM32F103C8T6")
	a.proj.Routines[0].Blocks = append(a.proj.Routines[0].Blocks, &Block{
		ID: "b1", Type: "gpio.init", X: 1, Y: 2, Params: map[string]string{"pin": "PA5"},
	})

	// Built-in picker template link.
	all := a.templateCatalogForUI()
	var builtin ProjectTemplate
	for _, tpl := range all {
		if !ProjectTemplateIsUserTemplate(tpl) {
			builtin = tpl
			break
		}
	}
	if builtin.ID == "" {
		t.Fatal("no built-in template available")
	}
	builtinLink, err := a.TemplateShareLinkForTemplate(builtin)
	if err != nil {
		t.Fatalf("builtin share link: %v", err)
	}
	if !strings.Contains(builtinLink, "?tpl="+builtin.ShareCode) {
		t.Fatalf("unexpected builtin share link: %s", builtinLink)
	}
	// Opening a built-in code-only link directly applies the template.
	codeApp := newApp()
	codeApp.dismissModeHint()
	codeApp.projectDirty = false
	codeApp.templateOpen = true
	codeApp.consumeTemplateShareTarget(TemplateShareTarget{Code: builtin.ShareCode})
	if codeApp.templateOpen {
		t.Fatalf("template picker should close after applying built-in share code")
	}
	if codeApp.proj == nil || !strings.Contains(codeApp.status, builtin.ShareCode) {
		t.Fatalf("built-in share code was not applied: status=%q proj=%+v", codeApp.status, codeApp.proj)
	}

	// Personal template: save, reload, resolve link in another app instance.
	u, _, err := SaveCurrentProjectAsUserTemplate(a.proj, "我的分享模板", "给同事用")
	if err != nil {
		t.Fatalf("save user template: %v", err)
	}
	a.reloadUserTemplates()
	var userTpl ProjectTemplate
	for _, tpl := range a.templateCatalogForUI() {
		if tpl.ID == "user-"+u.ID {
			userTpl = tpl
			break
		}
	}
	if userTpl.ShareCode != u.ShareCode {
		t.Fatalf("picker card missing share code: %+v want %q", userTpl, u.ShareCode)
	}
	userLink, err := a.TemplateShareLinkForTemplate(userTpl)
	if err != nil {
		t.Fatalf("user share link: %v", err)
	}
	target, found, err := ParseTemplateShareLink(userLink)
	if err != nil || !found {
		t.Fatalf("parse user share link: found=%v err=%v", found, err)
	}
	other := newApp()
	other.dismissModeHint()
	other.userTemplates = nil
	other.templateOpen = true
	other.consumeTemplateShareTarget(target)
	if other.templateOpen {
		t.Fatalf("template picker should close after applying share template")
	}
	if other.proj == nil || other.proj.Name != "我的分享模板" {
		t.Fatalf("shared template was not applied: %+v", other.proj)
	}
	if !strings.Contains(other.status, u.ShareCode) {
		t.Fatalf("apply status missing share code: %q", other.status)
	}

	// Code-only personal link resolves locally too.
	resolved, err := ResolveTemplateShareCode(u.ShareCode)
	if err != nil || resolved.ID != "user-"+u.ID {
		t.Fatalf("resolve local user share code: %+v err=%v", resolved, err)
	}

	// Template picker shows the six-character ID on cards, at desktop and mobile widths.
	a.templateOpen = true
	a.templateCategory = TemplateCategoryMine
	a.templateAppliedQuery = ""
	a.templateShown = 0
	for _, size := range [][2]int{{1180, 800}, {390, 844}} {
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		foundCode := false
		for _, text := range tt.Texts() {
			if strings.Contains(text, "ID "+u.ShareCode) {
				foundCode = true
				break
			}
		}
		if !foundCode {
			t.Fatalf("template card at %dx%d missing share code %q; texts=%v", size[0], size[1], u.ShareCode, tt.Texts())
		}
	}
}
