package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func newSnippetTestApp(t *testing.T) (*App, *Project, *Routine, *Block, *Block) {
	t.Helper()
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	p := NewProject("snippet-test", "STM32F103C8T6")
	r := p.Main()
	b1 := p.AddBlock(r, "flow.delay", 40, 60)
	if b1 == nil {
		t.Fatal("failed to add flow.delay block 1")
	}
	b2 := p.AddBlock(r, "flow.delay", 260, 80)
	if b2 == nil {
		t.Fatal("failed to add flow.delay block 2")
	}
	b1.Params["ms"] = "500"
	b2.Params["ms"] = "1000"
	if edge := p.AddEdge(r, b1.ID, "out", b2.ID, "in"); edge == nil {
		t.Fatal("failed to connect snippet blocks")
	}
	a := &App{
		proj:             p,
		curRoutineID:     r.ID,
		symDirty:         true,
		zoom:             1,
		paramBufs:        map[string]*string{},
		selectedBlockIDs: map[string]bool{b1.ID: true, b2.ID: true},
		selectedBlockID:  b2.ID,
	}
	return a, p, r, b1, b2
}

func TestBlockSnippetSaveLoadInsertAndDelete(t *testing.T) {
	a, p, _, _, _ := newSnippetTestApp(t)
	a.openSnippetSaveDialog()
	if !a.snippetSaveOpen {
		t.Fatal("save snippet dialog should open")
	}
	if len(a.snippetSaveIDs) != 2 {
		t.Fatalf("expected 2 selected ids, got %d", len(a.snippetSaveIDs))
	}
	a.snippetSaveName = "延时组合"
	a.snippetSaveDesc = "两个阻塞延时串联"
	a.confirmSaveSnippet()
	if a.snippetSaveOpen {
		t.Fatalf("save snippet dialog should close, error=%q", a.snippetSaveError)
	}
	if len(a.snippets) != 1 {
		t.Fatalf("expected 1 snippet, got %d", len(a.snippets))
	}
	s := a.snippets[0]
	if s.Name != "延时组合" || s.Description != "两个阻塞延时串联" {
		t.Fatalf("unexpected snippet metadata: %+v", s)
	}
	if s.Chip != "STM32F103C8T6" {
		t.Fatalf("expected chip recorded, got %q", s.Chip)
	}
	if len(s.Blocks) != 2 || len(s.Edges) != 1 {
		t.Fatalf("expected 2 blocks and 1 internal edge, got %d blocks, %d edges", len(s.Blocks), len(s.Edges))
	}
	if s.Blocks[0].X != 0 || s.Blocks[0].Y != 0 {
		t.Fatalf("snippet coordinates should be top-left relative, got %v,%v", s.Blocks[0].X, s.Blocks[0].Y)
	}
	if s.Blocks[0].ID != "b1" || s.Blocks[1].ID != "b2" {
		t.Fatalf("snippet block ids should be normalized (b1/b2), got %q/%q", s.Blocks[0].ID, s.Blocks[1].ID)
	}
	if s.Edges[0].From != s.Blocks[0].ID || s.Edges[0].To != s.Blocks[1].ID {
		t.Fatalf("snippet edge should reference normalized ids: %+v", s.Edges[0])
	}

	// Persisted library is readable in a fresh process.
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TILEMCU_CONFIG_DIR"), "snippets.json"))
	if err != nil {
		t.Fatalf("snippets.json was not written: %v", err)
	}
	if !strings.Contains(string(raw), "延时组合") {
		t.Fatalf("saved snippet file does not contain name: %s", string(raw))
	}
	loaded := LoadBlockSnippets()
	if len(loaded) != 1 || loaded[0].Name != "延时组合" || len(loaded[0].Blocks) != 2 {
		t.Fatalf("reloaded snippets mismatch: %+v", loaded)
	}

	// Insert into another routine: block ids are fresh, internal wire restored,
	// relative spacing kept and parameters normalized/copied.
	r2 := p.AddRoutine("second")
	if r2 == nil {
		t.Fatal("failed to add routine")
	}
	a.curRoutineID = r2.ID
	a.clearSelection()
	beforeHistory := len(p.History.Nodes)
	if !a.insertSnippet(s.ID, true, 300, 400) {
		t.Fatal("insertSnippet returned false")
	}
	if len(r2.Blocks) != 2 {
		t.Fatalf("expected 2 inserted blocks, got %d", len(r2.Blocks))
	}
	if len(r2.Edges) != 1 {
		t.Fatalf("expected 1 restored edge, got %d", len(r2.Edges))
	}
	nb0, nb1 := r2.Blocks[0], r2.Blocks[1]
	if nb0.ID == s.Blocks[0].ID || nb1.ID == s.Blocks[1].ID {
		t.Fatalf("inserted blocks should get fresh ids, got %q/%q", nb0.ID, nb1.ID)
	}
	if nb0.X != 300 || nb0.Y != 400 || nb1.X != 520 || nb1.Y != 420 {
		t.Fatalf("inserted layout mismatch: (%v,%v) (%v,%v)", nb0.X, nb0.Y, nb1.X, nb1.Y)
	}
	if nb0.Params["ms"] != "500" || nb1.Params["ms"] != "1000" {
		t.Fatalf("inserted params mismatch: %+v / %+v", nb0.Params, nb1.Params)
	}
	if r2.Edges[0].From != nb0.ID || r2.Edges[0].To != nb1.ID {
		t.Fatalf("restored edge does not map to inserted blocks: %+v", r2.Edges[0])
	}
	if !a.isBlockSelected(nb0.ID) || !a.isBlockSelected(nb1.ID) {
		t.Fatalf("inserted blocks should be selected")
	}
	if len(p.History.Nodes) <= beforeHistory {
		t.Fatalf("insert snippet should create a history node")
	}
	curNode := HistoryNodeByID(p, p.History.Current)
	if curNode == nil || !strings.Contains(curNode.Label, "插入代码片段") {
		t.Fatalf("history label mismatch: %+v", curNode)
	}
	if !strings.Contains(a.status, "延时组合") {
		t.Fatalf("status should mention snippet name: %q", a.status)
	}

	// Search matches name, description and block type/labels.
	if got := a.filteredSnippets("延时组合"); len(got) != 1 {
		t.Fatalf("filterSnippets by name got %d", len(got))
	}
	if got := a.filteredSnippets("串联"); len(got) != 1 {
		t.Fatalf("filterSnippets by description got %d", len(got))
	}
	if got := a.filteredSnippets("flow.delay"); len(got) != 1 {
		t.Fatalf("filterSnippets by block type got %d", len(got))
	}
	if got := a.filteredSnippets("不存在"); len(got) != 0 {
		t.Fatalf("filterSnippets should not match unrelated query")
	}

	if !a.deleteBlockSnippet(s.ID) {
		t.Fatal("deleteBlockSnippet returned false")
	}
	if len(a.snippets) != 0 {
		t.Fatalf("snippet library should be empty after delete")
	}
	if len(LoadBlockSnippets()) != 0 {
		t.Fatalf("deleted snippet still present on disk")
	}
}

func TestBlockSnippetValidationDuplicateNameAndEmptySelection(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	p := NewProject("snippet-validation", "STM32F103C8T6")
	r := p.Main()
	b := p.AddBlock(r, "flow.delay", 0, 0)
	if b == nil {
		t.Fatal("failed to add block")
	}
	a := &App{proj: p, curRoutineID: r.ID, selectedBlockIDs: map[string]bool{}, paramBufs: map[string]*string{}}
	a.openSnippetSaveDialog()
	if a.snippetSaveOpen {
		t.Fatal("dialog should not open without selection")
	}
	if !strings.Contains(a.status, "选中") {
		t.Fatalf("empty selection should explain what to do, status=%q", a.status)
	}

	a.selectedBlockIDs[b.ID] = true
	a.openSnippetSaveDialog()
	if !a.snippetSaveOpen {
		t.Fatal("dialog should open with a selected block")
	}
	a.snippetSaveName = "   "
	a.confirmSaveSnippet()
	if a.snippetSaveError == "" || a.snippetSaveOpen != true {
		t.Fatalf("empty name should be rejected, error=%q open=%v", a.snippetSaveError, a.snippetSaveOpen)
	}
	a.snippetSaveName = "延时 500ms"
	a.confirmSaveSnippet()
	if len(a.snippets) != 1 {
		t.Fatalf("first save failed: %s", a.snippetSaveError)
	}

	// Saving another snippet with the same name (case/space insensitive) fails
	// without modifying the stored library.
	a.openSnippetSaveDialog()
	a.snippetSaveName = "延时 500ms"
	a.confirmSaveSnippet()
	if a.snippetSaveError == "" || !strings.Contains(a.snippetSaveError, "同名") {
		t.Fatalf("duplicate name should be rejected, error=%q", a.snippetSaveError)
	}
	if len(a.snippets) != 1 || len(LoadBlockSnippets()) != 1 {
		t.Fatalf("duplicate save must not change library")
	}
}

func TestBlockSnippetSanitizeRepairsFile(t *testing.T) {
	file := blockSnippetFile{
		Version: 1,
		Snippets: []BlockSnippet{
			{
				ID: "s1", Name: "坏连线",
				Blocks: []*Block{
					{ID: "x", Type: "flow.delay", Params: map[string]string{"ms": "100"}},
					{ID: "y", Type: "flow.delay", Params: map[string]string{"ms": "200"}},
					{ID: "x", Type: "flow.delay", Params: map[string]string{"ms": "300"}},
					nil,
				},
				Edges: []Edge{
					{From: "missing", To: "x"},
					{From: "x", To: "x"},
					{From: "x", To: "y", FromPort: "out", ToPort: "in"},
				},
			},
			{ID: "s1", Name: "重复 ID", Blocks: []*Block{{ID: "a", Type: "flow.loop"}}},
			{ID: "s9", Name: "   "},
		},
	}
	list := sanitizeBlockSnippets(file.Snippets)
	if len(list) != 2 {
		t.Fatalf("expected 2 valid snippets, got %d", len(list))
	}
	if list[0].ID != "s1" || list[1].ID == "s1" || list[1].ID == "" {
		t.Fatalf("duplicate snippet ids should be reassigned: %q / %q", list[0].ID, list[1].ID)
	}
	if len(list[0].Blocks) != 3 {
		t.Fatalf("nil blocks should be dropped, duplicate ids should get fresh ids, got %d", len(list[0].Blocks))
	}
	if len(list[0].Edges) != 1 {
		t.Fatalf("dangling/self edges should be dropped, got %d", len(list[0].Edges))
	}
	if list[0].Edges[0].ID != "e1" || list[0].Edges[0].From != list[0].Blocks[0].ID || list[0].Edges[0].To != list[0].Blocks[1].ID {
		t.Fatalf("edge ids/endpoints not normalized: %+v blocks=%q,%q", list[0].Edges[0], list[0].Blocks[0].ID, list[0].Blocks[1].ID)
	}
	if list[0].Blocks[2].ID == "" || list[0].Blocks[2].ID == list[0].Blocks[0].ID {
		t.Fatalf("duplicate block id was not reassigned: %+v", list[0].Blocks[2])
	}
}

func TestBlockSnippetQuickInsertEntry(t *testing.T) {
	a, _, _, _, _ := newSnippetTestApp(t)
	a.snippets = []BlockSnippet{{
		ID:          "s1",
		Name:        "PWM 呼吸灯",
		Description: "占空比渐变",
		Blocks:      []*Block{{ID: "b1", Type: "flow.delay", X: 0, Y: 0, Params: map[string]string{"ms": "300"}}},
	}}
	a.commandInsertOnly = true
	entries := a.quickInsertEntries("呼吸")
	if len(entries) == 0 || entries[0].SnippetID != "s1" {
		t.Fatalf("matching snippet should rank first in quick insert, got %+v", entries)
	}
	a.commandInsertOnly = false
	for _, e := range a.quickInsertEntries("呼吸") {
		if e.SnippetID != "" {
			t.Fatalf("normal command palette should show snippets as commands, not duplicate insert rows: %+v", e)
		}
	}
	// Command palette list contains the direct insert command.
	found := false
	for _, cmd := range a.quickCommandList() {
		if cmd.ID == "snippet:s1" && strings.Contains(cmd.Title, "PWM 呼吸灯") {
			found = true
		}
	}
	if !found {
		t.Fatalf("quick command list missing snippet insert command")
	}
	// Insert through quick insert entry at a double-click point.
	a.commandInsertOnly = true
	a.insertQuickEntry(entries[0], true, 110, 220)
	if a.commandOpen {
		t.Fatalf("quick insert should close command palette")
	}
	if len(a.proj.Main().Blocks) == 0 {
		t.Fatalf("quick insert did not add block")
	}
	last := a.proj.Main().Blocks[len(a.proj.Main().Blocks)-1]
	if last.X != 110 || last.Y != 220 || last.Params["ms"] != "300" {
		t.Fatalf("quick-inserted snippet position/params mismatch: %+v", last)
	}
}

func TestBlockSnippetInsertWithoutPointerAvoidsOverlap(t *testing.T) {
	a, _, r, _, _ := newSnippetTestApp(t)
	a.openSnippetSaveDialog()
	a.snippetSaveName = "重叠测试"
	a.confirmSaveSnippet()
	if len(a.snippets) != 1 {
		t.Fatalf("save failed: %s", a.snippetSaveError)
	}
	oldCount := len(r.Blocks)
	if !a.insertSnippet(a.snippets[0].ID, false, 0, 0) {
		t.Fatal("insertSnippet without pointer returned false")
	}
	if len(r.Blocks) != oldCount*2 {
		t.Fatalf("expected %d blocks after insert, got %d", oldCount*2, len(r.Blocks))
	}
	oldBlocks := r.Blocks[:oldCount]
	newBlocks := r.Blocks[oldCount:]
	for _, nb := range newBlocks {
		nw, nh := blockSize(nb)
		for _, ob := range oldBlocks {
			ow, oh := blockSize(ob)
			if nb.X < ob.X+ow && nb.X+nw > ob.X && nb.Y < ob.Y+oh && nb.Y+nh > ob.Y {
				t.Fatalf("inserted block %+v overlaps existing block %+v", nb, ob)
			}
		}
	}
}

func TestBlockSnippetDialogsRenderSmoke(t *testing.T) {
	_, p, r, b1, _ := newSnippetTestApp(t)
	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.curRoutineID = r.ID
	a.selectedBlockID = b1.ID
	a.selectedBlockIDs = map[string]bool{b1.ID: true}
	a.paramBufs = map[string]*string{}
	render := func() {
		defer func() {
			if rec := recover(); rec != nil {
				t.Fatalf("snippet dialog render panicked: %v", rec)
			}
		}()
		tt := ui.NewTester(a.view, 1280, 800)
		tt.Move(640, 400)
		tt.Move(180, 400)
	}
	// Empty library.
	a.snippets = nil
	a.openSnippetLibrary()
	render()
	// Library with real snippets + active delete confirmation.
	a.snippets = []BlockSnippet{
		{ID: "s1", Name: "延时组合", Description: "两个阻塞延时串联", Chip: "STM32F103C8T6", Blocks: []*Block{
			{ID: "b1", Type: "flow.delay", Params: map[string]string{"ms": "500"}},
			{ID: "b2", Type: "flow.delay", Params: map[string]string{"ms": "1000"}},
		}, Edges: []Edge{{From: "b1", FromPort: "out", To: "b2", ToPort: "in"}}},
	}
	a.snippetOpen = true
	a.snippetDeleteID = "s1"
	a.snippetQuery = ""
	render()
	a.snippetQuery = "不存在"
	render()
	// Save dialog.
	a.openSnippetSaveDialog()
	render()
}

func TestBlockSnippetFileRoundTripDoesNotMutateInput(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	list := []BlockSnippet{{
		ID: "s1", Name: "组合",
		Blocks: []*Block{{ID: "orig", Type: "flow.delay", X: 12, Y: 18, Params: map[string]string{"ms": "10"}}},
	}}
	raw, _ := json.Marshal(blockSnippetFile{Version: 1, Snippets: list})
	if err := SaveBlockSnippets(list); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	data, err := os.ReadFile(blockSnippetsPath())
	if err != nil {
		t.Fatalf("read snippets file: %v", err)
	}
	if len(data) == 0 || len(raw) == 0 {
		t.Fatal("unexpected empty data")
	}
	loaded := LoadBlockSnippets()
	if len(loaded) != 1 || loaded[0].Blocks[0].ID != "orig" {
		t.Fatalf("valid block ids should be preserved, got %+v", loaded)
	}
	loaded[0].Blocks[0].ID = "changed"
	loaded[0].Blocks[0].Params["ms"] = "999"
	if list[0].Blocks[0].ID != "orig" || list[0].Blocks[0].Params["ms"] != "10" {
		t.Fatalf("SaveBlockSnippets/LoadBlockSnippets must not share block maps with caller")
	}
}
