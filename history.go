package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ProjectTimeline is a persisted, branching operation history stored inside the
// .tilemcu project itself. Every node owns a compact content snapshot (without
// nested history/chat); future nodes are kept after a rollback so the user can
// move forward again until a new edit starts a fresh branch.
type ProjectTimeline struct {
	Nodes   []HistoryNode `json:"nodes,omitempty"`
	Current string        `json:"current,omitempty"`
	NextSeq int           `json:"nextSeq,omitempty"`
}

type HistoryNode struct {
	ID       string `json:"id"`
	Parent   string `json:"parent,omitempty"`
	Kind     string `json:"kind"` // init, manual, ai, system
	Label    string `json:"label"`
	Detail   string `json:"detail,omitempty"`
	At       string `json:"at"`
	Snapshot string `json:"snapshot"`
}

// ProjectContentSnapshot serializes the editable project without history or AI
// chat, preventing recursive snapshot growth and keeping nodes compact.
func ProjectContentSnapshot(p *Project) string {
	if p == nil {
		return ""
	}
	shallow := *p
	shallow.History = nil
	shallow.AIChat = nil
	shallow.AIChatFlow = nil
	// Large imported maps are immutable and preserved separately across history.
	shallow.ImportedFiles = nil
	shallow.ImportedBin = nil
	shallow.ImportedRaw = nil
	shallow.ImportedEncoding = nil
	shallow.ExtraSources = nil
	shallow.ImportNotes = nil
	raw, _ := json.Marshal(&shallow)
	return string(raw)
}

func shortHistoryTime() string {
	return time.Now().Format("15:04:05")
}

func historyKindLabel(kind string) string {
	switch kind {
	case "init":
		return "初始状态"
	case "ai":
		return "AI 助手"
	case "manual":
		return "人工操作"
	case "system":
		return "系统"
	default:
		return "操作"
	}
}

// EnsureProjectHistory initializes the timeline with the initial project state.
func EnsureProjectHistory(p *Project) *ProjectTimeline {
	if p == nil {
		return nil
	}
	if p.History == nil {
		p.History = &ProjectTimeline{}
	}
	h := p.History
	if len(h.Nodes) == 0 {
		h.NextSeq = 1
		id := "h1"
		h.NextSeq = 2
		h.Nodes = []HistoryNode{{
			ID: id, Kind: "init", Label: "初始状态", At: shortHistoryTime(),
			Snapshot: ProjectContentSnapshot(p),
		}}
		h.Current = id
	}
	// Keep the sequence strictly ahead of every existing node id. A restored
	// draft or an older build may carry a stale/duplicated NextSeq; allocating
	// an id that already exists creates a self-referential parent link and can
	// make later history walks run forever.
	maxSeq := 0
	for i := range h.Nodes {
		id := h.Nodes[i].ID
		if len(id) > 1 && id[0] == 'h' {
			if n, err := strconv.Atoi(id[1:]); err == nil && n > maxSeq {
				maxSeq = n
			}
		}
	}
	if h.NextSeq <= maxSeq {
		h.NextSeq = maxSeq + 1
	}
	if h.NextSeq <= 0 {
		h.NextSeq = len(h.Nodes) + 1
	}
	if h.Current == "" || historyNodeIndex(h, h.Current) < 0 {
		h.Current = h.Nodes[len(h.Nodes)-1].ID
	}
	return h
}

// nextHistoryNodeID allocates a fresh unique hN id for the timeline.
func nextHistoryNodeID(h *ProjectTimeline) string {
	if h == nil {
		return ""
	}
	for {
		h.NextSeq++
		if h.NextSeq <= 0 {
			h.NextSeq = 1
		}
		id := fmt.Sprintf("h%d", h.NextSeq)
		if historyNodeIndex(h, id) < 0 {
			return id
		}
	}
}

func historyNodeIndex(h *ProjectTimeline, id string) int {
	if h == nil {
		return -1
	}
	for i := range h.Nodes {
		if h.Nodes[i].ID == id {
			return i
		}
	}
	return -1
}

func HistoryNodeByID(p *Project, id string) *HistoryNode {
	if p == nil || p.History == nil {
		return nil
	}
	if idx := historyNodeIndex(p.History, id); idx >= 0 {
		return &p.History.Nodes[idx]
	}
	return nil
}

// SyncProjectHistory refreshes the current node's snapshot to match the live
// project. It must be called before starting another edit or saving.
func SyncProjectHistory(p *Project) {
	h := EnsureProjectHistory(p)
	if h == nil || h.Current == "" {
		return
	}
	idx := historyNodeIndex(h, h.Current)
	if idx < 0 {
		return
	}
	snap := ProjectContentSnapshot(p)
	if snap != "" {
		h.Nodes[idx].Snapshot = snap
	}
}

func historyNodeExists(h *ProjectTimeline, id string) bool {
	return historyNodeIndex(h, id) >= 0
}

// historyPruneDescendants removes all nodes that are descendants of the current
// node, i.e. a discarded forward branch after the user edits from a rollback.
func historyPruneDescendants(h *ProjectTimeline) {
	if h == nil || h.Current == "" {
		return
	}
	removed := map[string]bool{}
	changed := true
	for changed {
		changed = false
		for _, n := range h.Nodes {
			if n.ID == h.Current || removed[n.ID] {
				continue
			}
			if n.Parent == h.Current || removed[n.Parent] {
				removed[n.ID] = true
				changed = true
			}
		}
	}
	if len(removed) == 0 {
		return
	}
	kept := make([]HistoryNode, 0, len(h.Nodes))
	for _, n := range h.Nodes {
		if !removed[n.ID] {
			kept = append(kept, n)
		}
	}
	h.Nodes = kept
}

// BeginHistoryEdit finalizes the previous node and starts a new pending node.
// If the timeline is currently parked on an older node after a rollback, the
// discarded future branch is pruned here (a new edit forks a new branch).
func BeginHistoryEdit(p *Project, label string) {
	h := EnsureProjectHistory(p)
	if h == nil {
		return
	}
	SyncProjectHistory(p)
	historyPruneDescendants(h)
	parent := h.Current
	if strings.TrimSpace(label) == "" {
		label = "手动编辑"
	}
	id := nextHistoryNodeID(h)
	n := HistoryNode{
		ID: id, Parent: parent, Kind: "manual", Label: label, At: shortHistoryTime(),
		Snapshot: ProjectContentSnapshot(p),
	}
	h.Nodes = append(h.Nodes, n)
	h.Current = id
}

// RecordHistoryNode appends a completed operation node for AI/system actions.
// Callers finalize the previous node (SyncProjectHistory) before mutating the
// project so the parent node keeps its pre-operation snapshot.
func RecordHistoryNode(p *Project, kind, label, detail string) string {
	if p == nil {
		return ""
	}
	h := EnsureProjectHistory(p)
	historyPruneDescendants(h)
	parent := h.Current
	id := nextHistoryNodeID(h)
	if strings.TrimSpace(label) == "" {
		label = historyKindLabel(kind)
	}
	h.Nodes = append(h.Nodes, HistoryNode{
		ID: id, Parent: parent, Kind: kind, Label: label, Detail: detail,
		At: shortHistoryTime(), Snapshot: ProjectContentSnapshot(p),
	})
	h.Current = id
	return id
}

func applyProjectSnapshot(p *Project, snap string) bool {
	if p == nil || strings.TrimSpace(snap) == "" {
		return false
	}
	tmp, err := projectFromJSON(snap)
	if err != nil || tmp == nil {
		return false
	}
	oldHistory := p.History
	oldChat := p.AIChat
	oldFlow := p.AIChatFlow
	oldFiles, oldBin, oldRaw, oldEnc, oldExtra, oldNotes := p.ImportedFiles, p.ImportedBin, p.ImportedRaw, p.ImportedEncoding, p.ExtraSources, p.ImportNotes
	oldImportedFrom := p.ImportedFrom
	*p = *tmp
	p.History = oldHistory
	p.AIChat = oldChat
	p.AIChatFlow = oldFlow
	p.ImportedFiles, p.ImportedBin, p.ImportedRaw, p.ImportedEncoding, p.ExtraSources, p.ImportNotes = oldFiles, oldBin, oldRaw, oldEnc, oldExtra, oldNotes
	p.ImportedFrom = oldImportedFrom
	p.EnsureSettings()
	return true
}

// RestoreHistoryNode rolls the project content to the given node, preserving
// forward nodes for redo/forward navigation.
func RestoreHistoryNode(p *Project, id string) bool {
	h := EnsureProjectHistory(p)
	if h == nil {
		return false
	}
	SyncProjectHistory(p)
	idx := historyNodeIndex(h, id)
	if idx < 0 {
		return false
	}
	if !applyProjectSnapshot(p, h.Nodes[idx].Snapshot) {
		return false
	}
	h.Current = id
	return true
}

func historyCurrentIndex(h *ProjectTimeline) int {
	if h == nil {
		return -1
	}
	return historyNodeIndex(h, h.Current)
}

// HistoryChildren returns direct children of the current node in chronological
// order. A rollback keeps exactly the future path available for forward moves.
func HistoryChildren(p *Project) []HistoryNode {
	if p == nil || p.History == nil {
		return nil
	}
	out := []HistoryNode{}
	for _, n := range p.History.Nodes {
		if n.Parent == p.History.Current {
			out = append(out, n)
		}
	}
	return out
}

func HistoryCanForward(p *Project) bool {
	return len(HistoryChildren(p)) > 0
}

func HistoryCanBack(p *Project) bool {
	if p == nil || p.History == nil {
		return false
	}
	n := HistoryNodeByID(p, p.History.Current)
	return n != nil && n.Parent != ""
}

// HistoryForward moves to the most recent child of the current node.
func HistoryForward(p *Project) bool {
	children := HistoryChildren(p)
	if len(children) == 0 {
		return false
	}
	return RestoreHistoryNode(p, children[len(children)-1].ID)
}

// HistoryAtLatest reports whether there is no discarded forward branch.
func HistoryAtLatest(p *Project) bool {
	return !HistoryCanForward(p)
}

// HistoryAncestors returns the ordered chain from root to the current node.
func HistoryAncestors(p *Project) []string {
	if p == nil || p.History == nil {
		return nil
	}
	h := p.History
	byID := map[string]HistoryNode{}
	for _, n := range h.Nodes {
		byID[n.ID] = n
	}
	chain := []string{}
	cur := h.Current
	seen := map[string]bool{}
	for cur != "" && !seen[cur] {
		seen[cur] = true
		chain = append(chain, cur)
		n, ok := byID[cur]
		if !ok {
			break
		}
		cur = n.Parent
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

// HistoryBranchNodes lists the active branch nodes (root..current..latest
// future path) in chronological order. Off-branch nodes are omitted.
func HistoryBranchNodes(p *Project) []HistoryNode {
	if p == nil || p.History == nil {
		return nil
	}
	h := p.History
	byID := map[string]HistoryNode{}
	children := map[string][]HistoryNode{}
	for _, n := range h.Nodes {
		byID[n.ID] = n
		if n.Parent != "" {
			children[n.Parent] = append(children[n.Parent], n)
		}
	}
	anc := HistoryAncestors(p)
	out := []HistoryNode{}
	for _, id := range anc {
		if n, ok := byID[id]; ok {
			out = append(out, n)
		}
	}
	cur := h.Current
	seen := map[string]bool{}
	for cur != "" && !seen[cur] {
		seen[cur] = true
		ch := children[cur]
		if len(ch) == 0 {
			break
		}
		next := ch[len(ch)-1]
		if seen[next.ID] {
			break
		}
		out = append(out, next)
		cur = next.ID
	}
	return out
}
