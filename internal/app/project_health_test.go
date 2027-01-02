package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func healthIssueByTag(issues []Issue, tag string) *Issue {
	for i := range issues {
		if issues[i].Tag == tag {
			return &issues[i]
		}
	}
	return nil
}

func healthIssueContaining(issues []Issue, needle string) *Issue {
	for i := range issues {
		if strings.Contains(issues[i].Message, needle) {
			return &issues[i]
		}
	}
	return nil
}

func TestAuditProjectFixesOLEDInitFontAndOrder(t *testing.T) {
	p := NewProject("oled-health", "STM32F103C8T6")
	main := p.Main()
	show := p.AddBlock(main, "oled.show", 420, 120)
	show.Params["text"] = "Hello"

	issues := AuditProject(p)
	if healthIssueContaining(issues, "缺少 OLED 初始化") == nil {
		t.Fatalf("expected missing OLED init issue, got %+v", issues)
	}
	if healthIssueContaining(issues, "字库") == nil {
		t.Fatalf("expected missing OLED font issue, got %+v", issues)
	}

	res := AutoFixProjectHealth(p)
	if res.StructuralFixes < 2 {
		t.Fatalf("expected at least 2 structural fixes, got %+v", res)
	}
	anchor := oledInitAnchorBlock(main)
	if anchor == nil {
		t.Fatal("OLED init block was not inserted")
	}
	fontCount, showCount := 0, 0
	for _, b := range main.Blocks {
		if isOLEDFontConfigType(b.Type) {
			fontCount++
		}
		if oledEffectiveShowBlock(b) != nil {
			showCount++
		}
	}
	if fontCount != 1 || showCount != 1 {
		t.Fatalf("expected 1 font + 1 show, got font=%d show=%d", fontCount, showCount)
	}
	cur := anchor.ID
	seenFont, seenShow := false, false
	visited := map[string]bool{}
	for cur != "" && !visited[cur] {
		visited[cur] = true
		b := main.BlockByID(cur)
		if b == nil {
			break
		}
		if isOLEDFontConfigType(b.Type) && !seenShow {
			seenFont = true
		}
		if oledEffectiveShowBlock(b) != nil && !seenFont {
			t.Fatalf("OLED show appears before font after auto fix")
		}
		if oledEffectiveShowBlock(b) != nil {
			seenShow = true
		}
		next := ""
		for _, e := range main.Edges {
			if e.From == cur && e.FromPort == "out" {
				next = e.To
				break
			}
		}
		cur = next
	}
	if !seenFont || !seenShow {
		t.Fatalf("expected font before show in chain, font=%v show=%v", seenFont, seenShow)
	}
	if healthIssueContaining(AuditProject(p), "OLED") != nil {
		t.Fatalf("OLED health issues should be resolved after fix: %+v", AuditProject(p))
	}

	// Force the font behind the display and verify the order fix restores it.
	fontID, showID := "", ""
	for _, b := range main.Blocks {
		if isOLEDFontConfigType(b.Type) {
			fontID = b.ID
		}
		if oledEffectiveShowBlock(b) != nil {
			showID = b.ID
		}
	}
	main.Edges = nil
	p.AddEdge(main, anchor.ID, "out", showID, "in")
	p.AddEdge(main, showID, "out", fontID, "in")
	orderIssue := healthIssueByTag(AuditProject(p), "OLED 流程")
	if orderIssue == nil || len(orderIssue.Fixes) == 0 {
		t.Fatalf("expected OLED order issue, got %+v", AuditProject(p))
	}
	if !applyStructuralFix(p, orderIssue.Fixes[0]) {
		t.Fatal("OLED order fix returned false")
	}
	if !oledFontOrderReady(main) {
		t.Fatal("OLED font order should be fixed")
	}
}

func TestAuditProjectFixesMissingModuleAndComponentInit(t *testing.T) {
	p := NewProject("init-health", "STM32F103C8T6")
	main := p.Main()
	send := p.AddBlock(main, "module.send", 300, 120)
	send.Params["module"] = "Ra-01SC"
	send.Params["data"] = "ping"
	read := p.AddBlock(main, "component.read", 660, 120)
	read.Params["component"] = "dht"
	read.Params["model"] = "DHT11"
	p.AddEdge(main, send.ID, "out", read.ID, "in")

	issues := AuditProject(p)
	if healthIssueContaining(issues, "Ra-01SC") == nil {
		t.Fatalf("expected missing module init issue, got %+v", issues)
	}
	if healthIssueContaining(issues, "DHT11") == nil {
		t.Fatalf("expected missing component init issue, got %+v", issues)
	}
	res := AutoFixProjectHealth(p)
	if res.StructuralFixes < 2 {
		t.Fatalf("expected 2 structural fixes, got %+v", res)
	}
	hasModuleInit, hasComponentInit := false, false
	for _, b := range main.Blocks {
		switch b.Type {
		case "module.init":
			if strings.EqualFold(strings.TrimSpace(b.Params["module"]), "Ra-01SC") {
				hasModuleInit = true
			}
		case "component.init":
			if strings.EqualFold(strings.TrimSpace(b.Params["component"]), "dht") || strings.EqualFold(strings.TrimSpace(b.Params["model"]), "DHT11") {
				hasComponentInit = true
			}
		}
	}
	if !hasModuleInit || !hasComponentInit {
		t.Fatalf("missing inserted init blocks: module=%v component=%v", hasModuleInit, hasComponentInit)
	}
	if healthIssueByTag(AuditProject(p), "缺少初始化") != nil {
		t.Fatalf("missing init issues should be resolved: %+v", AuditProject(p))
	}
	for _, b := range main.Blocks {
		if b.Type == "module.init" && b.Label == "" {
			t.Fatal("inserted module init should have a readable label")
		}
	}
}

func TestAuditProjectConnectsBrokenLoopBodyAndTidyUsesIt(t *testing.T) {
	p := NewProject("flow-health", "STM32F103C8T6")
	main := p.Main()
	loop := p.AddBlock(main, "flow.loop", 100, 120)
	loop.Params["condition"] = "1"
	toggle := p.AddBlock(main, "gpio.toggle", 420, 120)
	toggle.Params["pin"] = "PC13"

	issues := AuditProject(p)
	flowIssue := healthIssueByTag(issues, "流程断链")
	if flowIssue == nil || len(flowIssue.Fixes) == 0 {
		t.Fatalf("expected connectable flow issue, got %+v", issues)
	}
	if flowIssue.Fixes[0].Op != fixOpConnectChains {
		t.Fatalf("unexpected fix op %q", flowIssue.Fixes[0].Op)
	}
	res := TidyProject(p, true, false)
	if res.StructuralFixes == 0 {
		t.Fatalf("TidyProject should apply structural fixes, got %+v", res)
	}
	found := false
	for _, e := range main.Edges {
		if e.From == loop.ID && e.FromPort == "body" && e.To == toggle.ID && e.ToPort == "in" {
			found = true
		}
	}
	if !found {
		t.Fatalf("loop body should be connected to toggle, edges=%+v", main.Edges)
	}
	if len(routineFlowRoots(main)) != 1 {
		t.Fatalf("expected single connected chain after fix, roots=%d", len(routineFlowRoots(main)))
	}
	if healthIssueByTag(AuditProject(p), "流程断链") != nil {
		t.Fatalf("flow issue should be resolved: %+v", AuditProject(p))
	}
}

func TestConnectSelectedBlocksActionAndShortcutMetadata(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	p := NewProject("wire-selected", "STM32F103C8T6")
	a.proj = p
	main := p.Main()
	a.curRoutineID = main.ID
	b1 := p.AddBlock(main, "flow.delay", 100, 300)
	b1.Params["ms"] = "100"
	b2 := p.AddBlock(main, "flow.delay", 360, 120)
	b2.Params["ms"] = "200"
	b3 := p.AddBlock(main, "flow.delay", 620, 120)
	b3.Params["ms"] = "300"
	// Deliberately select out of canvas order; the action should sort by X.
	a.selectedBlockIDs = map[string]bool{b1.ID: true, b2.ID: true, b3.ID: true}
	a.selectedBlockID = b2.ID
	a.connectSelectedBlocks()

	has := func(from, to string) bool {
		for _, e := range main.Edges {
			if e.From == from && e.FromPort == "out" && e.To == to && e.ToPort == "in" {
				return true
			}
		}
		return false
	}
	if !has(b1.ID, b2.ID) || !has(b2.ID, b3.ID) {
		t.Fatalf("selected blocks were not chained in X order: edges=%+v", main.Edges)
	}
	if !strings.Contains(a.status, "已串联 3 个代码块") {
		t.Fatalf("unexpected status: %q", a.status)
	}
	foundShortcut := false
	for _, cmd := range a.quickCommandList() {
		if cmd.ID == "connect-selected" && strings.Contains(cmd.Shortcut, "Ctrl+Shift+L") {
			foundShortcut = true
		}
	}
	if !foundShortcut {
		t.Fatal("command palette should expose connect-selected with Ctrl+Shift+L")
	}
}

func TestHealthPanelOneClickFix(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	p := NewProject("panel-health", "STM32F103C8T6")
	main := p.Main()
	show := p.AddBlock(main, "oled.show", 300, 120)
	show.Params["text"] = "Hi"
	a.proj = p
	a.curRoutineID = main.ID
	a.invalidateProjectCaches()

	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("缺少初始化") || !tt.HasText("缺少字库") {
		t.Fatalf("health panel should show missing OLED init/font")
	}
	if _, ok := tt.Find("一键修复"); !ok {
		t.Fatal("health panel should show one-click fix button")
	}
	if err := tt.Click("一键修复"); err != nil {
		t.Fatalf("click one-click fix: %v", err)
	}
	tt.Frame()
	if tag := healthIssueByTag(AuditProject(a.proj), "缺少初始化"); tag != nil {
		t.Fatalf("missing init should be fixed after clicking one-click fix: %+v", tag)
	}
	if tag := healthIssueByTag(AuditProject(a.proj), "缺少字库"); tag != nil {
		t.Fatalf("missing font should be fixed after clicking one-click fix: %+v", tag)
	}
	if !strings.Contains(a.status, "已自动修复") {
		t.Fatalf("unexpected status after health fix: %q", a.status)
	}
}
