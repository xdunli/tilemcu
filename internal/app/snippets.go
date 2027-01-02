package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// BlockSnippet is a named, reusable cluster of blocks plus the internal wires
// between them. Snippets live in the per-user config directory (or browser
// localStorage) so one saved combination can be inserted into any project.
type BlockSnippet struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Chip        string   `json:"chip,omitempty"`
	CreatedAt   string   `json:"createdAt,omitempty"`
	Blocks      []*Block `json:"blocks"`
	Edges       []Edge   `json:"edges,omitempty"`
}

type blockSnippetFile struct {
	Version  int            `json:"version"`
	Snippets []BlockSnippet `json:"snippets"`
}

const (
	blockSnippetsConfigName = "snippets.json"
	maxBlockSnippets        = 200
	maxSnippetNameRunes     = 48
	maxSnippetDescRunes     = 160
)

func blockSnippetsPath() string {
	return filepath.Join(tileMCUConfigDir(), blockSnippetsConfigName)
}

// LoadBlockSnippets reads the persisted snippet library. Missing, corrupt or
// partially invalid files fall back to the valid entries instead of failing.
func LoadBlockSnippets() []BlockSnippet {
	var raw []byte
	if isBrowserRuntime() {
		b, ok := browserConfigGet(blockSnippetsConfigName)
		if !ok {
			return nil
		}
		raw = b
	} else {
		var err error
		raw, err = os.ReadFile(blockSnippetsPath())
		if err != nil {
			return nil
		}
	}
	var file blockSnippetFile
	if err := json.Unmarshal(raw, &file); err != nil {
		// Accept a bare array as a fallback for hand-edited/imported files.
		var bare []BlockSnippet
		if json.Unmarshal(raw, &bare) != nil {
			return nil
		}
		file.Snippets = bare
	}
	return sanitizeBlockSnippets(file.Snippets)
}

func SaveBlockSnippets(list []BlockSnippet) error {
	list = sanitizeBlockSnippets(list)
	if len(list) > maxBlockSnippets {
		list = list[:maxBlockSnippets]
	}
	raw, err := json.MarshalIndent(blockSnippetFile{Version: 1, Snippets: list}, "", "  ")
	if err != nil {
		return err
	}
	if isBrowserRuntime() {
		return browserConfigSet(blockSnippetsConfigName, raw)
	}
	path := blockSnippetsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// sanitizeBlockSnippets drops unusable entries and repairs duplicate ids,
// missing params and dangling internal edges.
func sanitizeBlockSnippets(list []BlockSnippet) []BlockSnippet {
	out := make([]BlockSnippet, 0, len(list))
	seenIDs := map[string]bool{}
	for i := range list {
		s := list[i]
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			continue
		}
		if utf8.RuneCountInString(s.Name) > maxSnippetNameRunes {
			s.Name = string([]rune(s.Name)[:maxSnippetNameRunes])
		}
		if s.ID == "" || seenIDs[s.ID] {
			s.ID = nextBlockSnippetID(out, seenIDs)
		}
		seenIDs[s.ID] = true
		blocks := make([]*Block, 0, len(s.Blocks))
		usedBlockIDs := map[string]bool{}
		oldToNew := map[string]string{}
		for _, src := range s.Blocks {
			if src == nil || strings.TrimSpace(src.Type) == "" {
				continue
			}
			var nb *Block
			if src.ID != "" && !usedBlockIDs[src.ID] {
				nb = cloneSnippetBlock(src, src.ID)
			} else {
				nb = cloneSnippetBlock(src, fmt.Sprintf("b%d", len(blocks)+1))
			}
			if usedBlockIDs[nb.ID] {
				continue
			}
			usedBlockIDs[nb.ID] = true
			if src.ID != "" {
				if _, exists := oldToNew[src.ID]; !exists {
					oldToNew[src.ID] = nb.ID
				}
			}
			blocks = append(blocks, nb)
		}
		if len(blocks) == 0 {
			continue
		}
		edges := make([]Edge, 0, len(s.Edges))
		for _, e := range s.Edges {
			from, ok1 := oldToNew[e.From]
			to, ok2 := oldToNew[e.To]
			if !ok1 || !ok2 || from == to {
				continue
			}
			if e.FromPort == "" {
				e.FromPort = "out"
			}
			if e.ToPort == "" {
				e.ToPort = "in"
			}
			edges = append(edges, Edge{
				ID:       fmt.Sprintf("e%d", len(edges)+1),
				From:     from,
				FromPort: e.FromPort,
				To:       to,
				ToPort:   e.ToPort,
			})
		}
		s.Blocks = blocks
		s.Edges = edges
		out = append(out, s)
		if len(out) >= maxBlockSnippets {
			break
		}
	}
	return out
}

func cloneSnippetBlock(src *Block, id string) *Block {
	nb := &Block{
		ID:       id,
		Type:     src.Type,
		Label:    src.Label,
		X:        src.X,
		Y:        src.Y,
		Params:   map[string]string{},
		Rotation: src.Rotation,
		Disabled: src.Disabled,
	}
	for k, v := range src.Params {
		nb.Params[k] = v
	}
	return nb
}

func nextBlockSnippetID(existing []BlockSnippet, extra map[string]bool) string {
	maxSeq := 0
	check := func(id string) {
		if len(id) > 1 && id[0] == 's' {
			if v, err := strconv.Atoi(id[1:]); err == nil && v > maxSeq {
				maxSeq = v
			}
		}
	}
	for i := range existing {
		check(existing[i].ID)
	}
	for id := range extra {
		check(id)
	}
	return fmt.Sprintf("s%d", maxSeq+1)
}

// buildSnippetFromSelection captures selected blocks with top-left-relative
// coordinates and only the wires whose both endpoints are selected.
func buildSnippetFromSelection(p *Project, r *Routine, ids []string, name, desc string) *BlockSnippet {
	if p == nil || r == nil || len(ids) == 0 {
		return nil
	}
	chosen := map[string]bool{}
	for _, id := range ids {
		chosen[id] = true
	}
	blocks := make([]*Block, 0, len(ids))
	minX, minY := float32(0), float32(0)
	first := true
	oldToNew := map[string]string{}
	for _, b := range r.Blocks {
		if b == nil || !chosen[b.ID] {
			continue
		}
		if first || b.X < minX {
			minX = b.X
		}
		if first || b.Y < minY {
			minY = b.Y
		}
		first = false
		nb := cloneSnippetBlock(b, fmt.Sprintf("b%d", len(blocks)+1))
		oldToNew[b.ID] = nb.ID
		blocks = append(blocks, nb)
	}
	if len(blocks) == 0 {
		return nil
	}
	for _, b := range blocks {
		b.X -= minX
		b.Y -= minY
	}
	edges := make([]Edge, 0)
	for _, e := range r.Edges {
		nf, ok1 := oldToNew[e.From]
		nt, ok2 := oldToNew[e.To]
		if !ok1 || !ok2 || nf == nt {
			continue
		}
		edges = append(edges, Edge{
			ID:       fmt.Sprintf("e%d", len(edges)+1),
			From:     nf,
			FromPort: e.FromPort,
			To:       nt,
			ToPort:   e.ToPort,
		})
	}
	return &BlockSnippet{
		Name:        strings.TrimSpace(name),
		Description: strings.TrimSpace(desc),
		Chip:        p.Chip,
		CreatedAt:   time.Now().Format("2006-01-02 15:04"),
		Blocks:      blocks,
		Edges:       edges,
	}
}

func snippetBlockName(b *Block) string {
	if b == nil {
		return ""
	}
	if def := BlockDefByType(b.Type); def != nil {
		if b.Label != "" && b.Label != def.Name {
			return b.Label
		}
		return def.Name
	}
	if b.Label != "" {
		return b.Label
	}
	return b.Type
}

func snippetBlockSummary(s BlockSnippet, limit int) string {
	if limit <= 0 {
		limit = 4
	}
	names := make([]string, 0, limit+1)
	seen := map[string]bool{}
	for _, b := range s.Blocks {
		name := snippetBlockName(b)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
		if len(names) >= limit {
			break
		}
	}
	if len(names) == 0 {
		return "空片段"
	}
	out := strings.Join(names, " · ")
	if len(s.Blocks) > len(names) {
		out += fmt.Sprintf(" 等 %d 块", len(s.Blocks))
	}
	return out
}

func snippetMatchesQuery(s BlockSnippet, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	var sb strings.Builder
	sb.WriteString(s.Name)
	sb.WriteString(" ")
	sb.WriteString(s.Description)
	sb.WriteString(" ")
	sb.WriteString(s.Chip)
	for _, b := range s.Blocks {
		sb.WriteString(" ")
		sb.WriteString(b.Type)
		sb.WriteString(" ")
		if def := BlockDefByType(b.Type); def != nil {
			sb.WriteString(def.Name)
			sb.WriteString(" ")
		}
		lb := snippetBlockName(b)
		if lb != "" {
			sb.WriteString(lb)
			sb.WriteString(" ")
		}
	}
	return strings.Contains(strings.ToLower(sb.String()), q)
}

func (a *App) filteredSnippets(query string) []BlockSnippet {
	if a == nil {
		return nil
	}
	out := make([]BlockSnippet, 0, len(a.snippets))
	for _, s := range a.snippets {
		if snippetMatchesQuery(s, query) {
			out = append(out, s)
		}
	}
	return out
}

func (a *App) defaultSnippetName() string {
	r := a.currentRoutine()
	ids := a.selectedBlockIDsInOrder()
	base := "代码片段"
	if r != nil && len(ids) > 0 {
		if b := r.BlockByID(ids[0]); b != nil {
			base = snippetBlockName(b)
		}
		if len(ids) > 1 {
			base = fmt.Sprintf("%s 等 %d 块", base, len(ids))
		}
	}
	base = fitRunes(base, 30)
	exists := func(name string) bool {
		for _, s := range a.snippets {
			if strings.EqualFold(strings.TrimSpace(s.Name), name) {
				return true
			}
		}
		return false
	}
	if !exists(base) {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s (%d)", base, i)
		if !exists(cand) {
			return cand
		}
	}
}

// openSnippetSaveDialog starts the "save selection as snippet" modal.
func (a *App) openSnippetSaveDialog() {
	if a == nil || a.dialogBusy {
		return
	}
	r := a.currentRoutine()
	ids := a.selectedBlockIDsInOrder()
	if r == nil || len(ids) == 0 {
		a.status = "先在画布中选中要保存的代码块"
		a.toast("先在画布中选中要保存的代码块（可框选多个）")
		return
	}
	a.snippetSaveRoutineID = r.ID
	a.snippetSaveIDs = append([]string(nil), ids...)
	a.snippetSaveName = a.defaultSnippetName()
	a.snippetSaveDesc = ""
	a.snippetSaveError = ""
	a.snippetOpen = false
	a.snippetSaveOpen = true
	a.redraw()
}

func (a *App) cancelSnippetSaveDialog() {
	a.snippetSaveOpen = false
	a.snippetSaveError = ""
}

func (a *App) confirmSaveSnippet() {
	if a == nil || a.proj == nil {
		return
	}
	name := strings.TrimSpace(a.snippetSaveName)
	desc := strings.TrimSpace(a.snippetSaveDesc)
	if name == "" {
		a.snippetSaveError = "请输入片段名称"
		return
	}
	if utf8.RuneCountInString(name) > maxSnippetNameRunes {
		a.snippetSaveError = fmt.Sprintf("片段名称最多 %d 个字", maxSnippetNameRunes)
		return
	}
	if utf8.RuneCountInString(desc) > maxSnippetDescRunes {
		a.snippetSaveError = fmt.Sprintf("说明最多 %d 个字", maxSnippetDescRunes)
		return
	}
	for _, s := range a.snippets {
		if strings.EqualFold(strings.TrimSpace(s.Name), name) {
			a.snippetSaveError = "已存在同名片段，请换一个名称"
			return
		}
	}
	if len(a.snippets) >= maxBlockSnippets {
		a.snippetSaveError = fmt.Sprintf("代码片段库已满（最多 %d 个）", maxBlockSnippets)
		return
	}
	r := a.proj.RoutineByID(a.snippetSaveRoutineID)
	if r == nil {
		a.snippetSaveError = "原来的子程序画布已不存在，无法保存所选代码块"
		return
	}
	s := buildSnippetFromSelection(a.proj, r, a.snippetSaveIDs, name, desc)
	if s == nil || len(s.Blocks) == 0 {
		a.snippetSaveError = "所选代码块已不存在"
		return
	}
	s.ID = nextBlockSnippetID(a.snippets, nil)
	next := append([]BlockSnippet{*s}, a.snippets...)
	if err := SaveBlockSnippets(next); err != nil {
		a.snippetSaveError = "保存失败：" + err.Error()
		return
	}
	a.snippets = next
	a.uiDataRev++
	a.snippetSaveOpen = false
	a.snippetSaveError = ""
	a.status = fmt.Sprintf("已保存代码片段「%s」：%d 个代码块、%d 条连线", s.Name, len(s.Blocks), len(s.Edges))
	a.toast("已保存代码片段：" + s.Name)
	a.redraw()
}

func (a *App) openSnippetLibrary() {
	if a == nil || a.dialogBusy {
		return
	}
	a.snippets = LoadBlockSnippets()
	a.uiDataRev++
	a.snippetOpen = true
	a.snippetQuery = ""
	a.snippetScroll = uiScrollZero()
	a.snippetDeleteID = ""
	a.redraw()
}

func (a *App) deleteBlockSnippet(id string) bool {
	if a == nil || id == "" {
		return false
	}
	old := append([]BlockSnippet(nil), a.snippets...)
	next := make([]BlockSnippet, 0, len(old))
	found := false
	for _, s := range old {
		if s.ID == id {
			found = true
			continue
		}
		next = append(next, s)
	}
	if !found {
		return false
	}
	if err := SaveBlockSnippets(next); err != nil {
		a.toast("删除代码片段失败：" + err.Error())
		return false
	}
	a.snippets = next
	a.uiDataRev++
	if a.snippetDeleteID == id {
		a.snippetDeleteID = ""
	}
	a.status = "已删除代码片段"
	a.redraw()
	return true
}

// insertSnippet places a snippet on the current routine canvas. Internal
// wires are remapped to freshly allocated ids and chip-specific parameters are
// normalized for the active chip.
func (a *App) insertSnippet(id string, hasPos bool, wx, wy float32) bool {
	if a == nil || a.proj == nil {
		return false
	}
	var s *BlockSnippet
	for i := range a.snippets {
		if a.snippets[i].ID == id {
			s = &a.snippets[i]
			break
		}
	}
	if s == nil {
		a.toast("代码片段不存在或已被删除")
		return false
	}
	r := a.currentRoutine()
	if r == nil {
		return false
	}
	status := fmt.Sprintf("已插入代码片段「%s」：%d 个代码块", s.Name, len(s.Blocks))
	n := a.insertBlockCluster(s.Blocks, s.Edges, hasPos, wx, wy, "插入代码片段："+s.Name, status)
	if n == 0 {
		a.status = "插入代码片段失败：没有可用代码块"
		return false
	}
	a.snippetOpen = false
	a.redraw()
	return true
}
