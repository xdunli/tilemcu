package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTemplateLibraryCategoriesAndKeepalive(t *testing.T) {
	all := ListProjectTemplates()
	if len(all) < 300 {
		t.Fatalf("template library too small: got %d want >= 300", len(all))
	}
	seen := map[string]bool{}
	byCat := map[string][]string{}
	for _, tpl := range all {
		if tpl.ID == "" || tpl.Name == "" || tpl.Description == "" || tpl.Chip == "" {
			t.Fatalf("incomplete template metadata: %+v", tpl)
		}
		if seen[tpl.ID] {
			t.Fatalf("duplicate template id: %s", tpl.ID)
		}
		seen[tpl.ID] = true
		cat := TemplateCategoryOf(tpl)
		valid := false
		for _, c := range TemplateCategoryOrder {
			if c == cat {
				valid = true
				break
			}
		}
		if !valid || cat == TemplateCategoryAll {
			t.Fatalf("template %s has invalid category %q", tpl.ID, cat)
		}
		byCat[cat] = append(byCat[cat], tpl.ID)
	}
	for _, cat := range TemplateCategoryOrder[1:] {
		if len(byCat[cat]) == 0 {
			t.Errorf("category %q has no templates", cat)
		}
		if got, want := len(TemplatesByCategory(all, cat)), len(byCat[cat]); got != want {
			t.Errorf("TemplatesByCategory(%q)=%d want %d", cat, got, want)
		}
	}
	if len(TemplatesByCategory(all, TemplateCategoryAll)) != len(all) {
		t.Errorf("all category should return every template")
	}
	categoryMins := map[string]int{
		TemplateCategoryBasics:   14,
		TemplateCategorySensors:  120,
		TemplateCategoryControl:  35,
		TemplateCategoryWireless: 30,
		TemplateCategorySignal:   30,
		TemplateCategoryProjects: 70,
	}
	for cat, wantMin := range categoryMins {
		if len(byCat[cat]) < wantMin {
			t.Errorf("category %q has %d templates, want >= %d", cat, len(byCat[cat]), wantMin)
		}
	}
	for _, id := range []string{
		"basics-cooperative-timestamps",
		"sensor-sht30-alarm-oled", "sensor-fc28-control", "sensor-max30102-telemetry",
		"ctrl-fan-temperature-3speed", "ctrl-dual-relay-interlock-button",
		"wireless-lora-pingpong-470", "wireless-lora-multi-node-cad", "wireless-rfid-rc522-access",
		"signal-wave-sine-1k", "signal-fourier-square-5", "signal-oscilloscope-scope-256-5k",
		"signal-power-meter-mains-2000", "pro-environment-hub", "pro-fish-tank-support",
	} {
		if TemplateByID(id) == nil {
			t.Errorf("expanded catalog template %q missing", id)
		}
	}

	// The attached LoRa CAD channel keep-alive project must be shipped as a
	// real, buildable template with the same core blocks.
	tpl := TemplateByID("lora-channel-keepalive")
	if tpl == nil {
		t.Fatal("lora-channel-keepalive template missing")
	}
	if TemplateCategoryOf(*tpl) != TemplateCategoryWireless {
		t.Fatalf("keepalive template category=%q", TemplateCategoryOf(*tpl))
	}
	p := tpl.Build()
	if p == nil {
		t.Fatal("lora-channel-keepalive build returned nil")
	}
	var blocks, edges int
	hasCAD, hasSleep, hasIf, hasRecv := false, false, false, false
	for _, r := range p.Routines {
		blocks += len(r.Blocks)
		edges += len(r.Edges)
		for _, b := range r.Blocks {
			switch b.Type {
			case "lora.cad":
				hasCAD = true
			case "power.lowpower":
				hasSleep = true
			case "flow.if":
				hasIf = true
			case "module.recv":
				hasRecv = true
			}
		}
	}
	if blocks != 19 || edges != 18 {
		t.Fatalf("keepalive template blocks=%d edges=%d want 19/18", blocks, edges)
	}
	if !hasCAD || !hasSleep || !hasIf || !hasRecv {
		t.Fatalf("keepalive missing core blocks cad=%v sleep=%v if=%v recv=%v", hasCAD, hasSleep, hasIf, hasRecv)
	}
	gp := GenerateProject(p)
	if len(gp.Files) == 0 {
		t.Fatal("keepalive generated no files")
	}
	foundCAD, foundSerial := false, false
	for _, f := range gp.Files {
		if strings.Contains(f.Content, "tilemcu_lora_cad") || strings.Contains(f.Content, "LoRaCAD") || strings.Contains(f.Content, "cad_start") {
			foundCAD = true
		}
		if strings.Contains(f.Content, "USART1") || strings.Contains(f.Content, "tilemcu_uart") || strings.Contains(f.Content, "bsp_uart") {
			foundSerial = true
		}
	}
	if !foundCAD {
		t.Errorf("keepalive generated code missing CAD runtime reference")
	}
	if !foundSerial {
		t.Errorf("keepalive generated code missing serial status output")
	}
}

func TestTemplateDialogLeftCategoriesRightTemplates(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	a.templateOpen = true
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	for _, want := range []string{"模板分类", TemplateCategoryAll, TemplateCategoryBasics, TemplateCategorySensors, TemplateCategoryControl, TemplateCategoryWireless, TemplateCategorySignal, TemplateCategoryProjects, "使用此模板"} {
		if !tt.HasText(want) {
			found := false
			for _, txt := range tt.Texts() {
				if strings.Contains(txt, want) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("template dialog missing %q", want)
			}
		}
	}
	// Click the left-side "通信与无线" category and verify the right pane is
	// filtered to wireless templates while the sidebar stays visible.
	if err := tt.Click(TemplateCategoryWireless); err != nil {
		t.Fatalf("click wireless category: %v", err)
	}
	tt.Frame()
	if a.templateCategory != TemplateCategoryWireless {
		t.Fatalf("category click did not switch templateCategory: got %q want %q", a.templateCategory, TemplateCategoryWireless)
	}
	if !tt.HasText("LoRa 信道保活（CAD 信道活动检测 + 串口状态 + 低功耗唤醒）") {
		// Long card titles may be truncated by SingleLine, so check substrings too.
		found := false
		for _, txt := range tt.Texts() {
			if strings.Contains(txt, "LoRa 信道保活") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("wireless category should show keepalive template; texts=%v", tt.Texts())
		}
	}
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "PA5 推挽输出 + 主循环翻转 LED") {
			t.Errorf("wireless category should not show basic LED template card: %q", txt)
		}
	}
	if !tt.HasText("模板分类") {
		t.Errorf("desktop category sidebar should remain visible")
	}
}

func TestTemplateSearchQuery(t *testing.T) {
	all := ListProjectTemplates()
	if got := filterTemplatesByQuery(all, ""); len(got) != len(all) {
		t.Fatalf("empty query should return all %d templates, got %d", len(all), len(got))
	}
	dht := filterTemplatesByQuery(all, "dht22")
	if len(dht) < 5 {
		t.Fatalf("DHT22 search too small: %d", len(dht))
	}
	for _, tpl := range dht {
		hay := strings.ToLower(tpl.Name + " " + tpl.Description + " " + tpl.Badge + " " + tpl.ID)
		if !strings.Contains(hay, "dht22") {
			t.Fatalf("unexpected DHT22 match: %s", tpl.ID)
		}
	}
	if gate := filterTemplatesByQuery(all, "门禁"); len(gate) < 4 {
		t.Fatalf("门禁 search should match access-control templates, got %d", len(gate))
	}
	if none := filterTemplatesByQuery(all, "绝对不存在的模板关键词xyz"); len(none) != 0 {
		t.Fatalf("unexpected matches: %d", len(none))
	}
}

func countTemplateUseButtons(tt *ui.Tester) int {
	n := 0
	for _, txt := range tt.Texts() {
		if txt == "使用此模板" {
			n++
		}
	}
	return n
}

func TestTemplateDialogPagedLoading(t *testing.T) {
	if templatePageSizeDesktop != 12 || templatePageSizeMobile != 8 {
		t.Fatalf("unexpected template page sizes: desktop=%d mobile=%d", templatePageSizeDesktop, templatePageSizeMobile)
	}
	if got := templateNextBatchCount(0, 321, 12); got != 12 {
		t.Fatalf("first batch = %d want 12", got)
	}
	if got := templateNextBatchCount(12, 321, 12); got != 24 {
		t.Fatalf("second batch = %d want 24", got)
	}
	if got := templateNextBatchCount(320, 321, 12); got != 321 {
		t.Fatalf("last batch must clamp to total, got %d", got)
	}

	a := newApp()
	a.dismissModeHint()
	a.templateOpen = true
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if got := countTemplateUseButtons(tt); got != templatePageSizeDesktop {
		t.Fatalf("initial rendered cards = %d want %d", got, templatePageSizeDesktop)
	}
	if !tt.HasText("加载更多") {
		t.Fatalf("first page should expose load-more button, texts=%v", tt.Texts())
	}
	if a.templateShown != 0 {
		t.Fatalf("default first page should keep templateShown at 0 (derived), got %d", a.templateShown)
	}
	// Simulate the scroll position nearing the bottom: the next batch must be
	// appended automatically on the following frame.
	a.templateScroll.Y = 600
	a.templateScroll.MaxY = 600
	tt.Frame()
	if got := countTemplateUseButtons(tt); got != 2*templatePageSizeDesktop {
		t.Fatalf("after scroll preload cards = %d want %d", got, 2*templatePageSizeDesktop)
	}
	if a.templateShown != 24 {
		t.Fatalf("templateShown = %d want 24", a.templateShown)
	}

	// Switching category must rewind to the first batch instead of building
	// all cards in the new category at once.
	if err := tt.Click(TemplateCategoryWireless); err != nil {
		t.Fatalf("click wireless category: %v", err)
	}
	tt.Frame()
	wantCards := templateVisibleCount(len(TemplatesByCategory(ListProjectTemplates(), TemplateCategoryWireless)), 0, templatePageSizeDesktop)
	if got := countTemplateUseButtons(tt); got != wantCards {
		t.Fatalf("wireless first page cards = %d want %d", got, wantCards)
	}
}

func TestMobileTemplateDialogPagedLoading(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	a.templateOpen = true
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if got := countTemplateUseButtons(tt); got != templatePageSizeMobile {
		t.Fatalf("mobile initial rendered cards = %d want %d", got, templatePageSizeMobile)
	}
	if !tt.HasText("加载更多") {
		t.Fatalf("mobile first page should expose load-more button")
	}
}

func TestTemplateSearchDebouncePendingAndFlush(t *testing.T) {
	if templateSearchDebounceDelay < 150*time.Millisecond || templateSearchDebounceDelay > 600*time.Millisecond {
		t.Fatalf("unexpected template search debounce delay: %v", templateSearchDebounceDelay)
	}
	a := newApp()
	a.dismissModeHint()
	a.templateOpen = true
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()

	// Simulate a debounce timer that is still pending: the list must keep the
	// previous result batch and show a pending indicator instead of filtering
	// on every keystroke.
	a.templateQuery = "DHT22"
	a.templateQueryPending = true
	tt.Frame()
	if a.templateAppliedQuery != "" {
		t.Fatalf("pending query must not be applied yet: %q", a.templateAppliedQuery)
	}
	if got := countTemplateUseButtons(tt); got != templatePageSizeDesktop {
		t.Fatalf("pending search should still show first batch, got %d cards", got)
	}
	foundPending := false
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "正在筛选") {
			foundPending = true
			break
		}
	}
	if !foundPending {
		t.Fatalf("pending search indicator missing")
	}

	a.flushTemplateFilter()
	tt.Frame()
	want := len(filterTemplatesByQuery(ListProjectTemplates(), "DHT22"))
	if a.templateAppliedQuery != "DHT22" {
		t.Fatalf("flushed query = %q want DHT22", a.templateAppliedQuery)
	}
	wantCards := templateVisibleCount(want, 0, templatePageSizeDesktop)
	if got := countTemplateUseButtons(tt); got != wantCards {
		t.Fatalf("filtered cards = %d want %d", got, wantCards)
	}

	// Clearing the search must rewind to a clean first page. This also guards
	// against a stale frame overwriting the paging reset with the old result
	// count (which previously produced non-page-aligned batches such as 47).
	if err := tt.Click("清空"); err != nil {
		t.Fatalf("click clear template search: %v", err)
	}
	tt.Frame()
	if a.templateQuery != "" || a.templateAppliedQuery != "" {
		t.Fatalf("clear did not reset query: input=%q applied=%q", a.templateQuery, a.templateAppliedQuery)
	}
	if got := countTemplateUseButtons(tt); got != templatePageSizeDesktop {
		t.Fatalf("after clearing search rendered cards = %d want %d", got, templatePageSizeDesktop)
	}
	if a.templateShown != 0 {
		t.Fatalf("after clearing search templateShown = %d want 0", a.templateShown)
	}
	a.templateScroll.Y = 600
	a.templateScroll.MaxY = 600
	tt.Frame()
	if got := countTemplateUseButtons(tt); got != 2*templatePageSizeDesktop {
		t.Fatalf("after clearing search and scrolling cards = %d want %d", got, 2*templatePageSizeDesktop)
	}
}
