package main

import "strings"

// Disabled blocks stay on the canvas with all their wires intact, but code
// generation skips their statement and continues from the block's normal
// continuation port. This makes it safe to temporarily mute a block while
// debugging without deleting it or manually re-wiring the chain.

// hasBlockOutputPort reports whether def declares an output port with id.
func hasBlockOutputPort(def *BlockDef, id string) bool {
	if def == nil {
		return false
	}
	for _, p := range def.Outputs {
		if p.ID == id {
			return true
		}
	}
	return false
}

// disabledBlockBypassPort returns the output port that continues the flow
// after a disabled block is skipped.
//   - statement blocks: their usual "out" port
//   - ISR/registration blocks with an "out" plus callback ports: "out"
//   - flow.if / flow.switch: "next" (branch bodies are skipped with the block)
//   - flow.loop / flow.for: "exit" (loop body is skipped with the block)
//   - other single-output blocks: that sole output
func disabledBlockBypassPort(b *Block) (string, bool) {
	if b == nil {
		return "", false
	}
	def := BlockDefByType(b.Type)
	if def == nil {
		return "", false
	}
	if hasBlockOutputPort(def, "out") {
		return "out", true
	}
	base := blockBaseType(b.Type)
	switch base {
	case "flow.if", "flow.switch":
		if hasBlockOutputPort(def, "next") {
			return "next", true
		}
		return "", false
	case "flow.loop", "flow.for":
		if hasBlockOutputPort(def, "exit") {
			return "exit", true
		}
		return "", false
	}
	if len(def.Outputs) == 1 {
		return def.Outputs[0].ID, true
	}
	return "", false
}

// markSkippedOutputs marks every block reachable from the disabled block's
// non-bypassed output ports as reached, so the unreachable-block fallback in
// emitRoutineBody does not emit a muted branch as top-level code.
func (g *genCtx) markSkippedOutputs(r *Routine, blockID, keepPort string) {
	if r == nil || blockID == "" {
		return
	}
	seen := map[string]bool{blockID: true}
	queue := []string{}
	enqueue := func(from string, skipKeep bool) {
		for _, e := range r.Edges {
			if e.From != from {
				continue
			}
			if skipKeep && e.FromPort == keepPort {
				continue
			}
			if seen[e.To] {
				continue
			}
			seen[e.To] = true
			g.reached[e.To] = true
			queue = append(queue, e.To)
		}
	}
	enqueue(blockID, true)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		enqueue(id, false)
	}
}

func disabledCommentLabel(b *Block, proj *Project) string {
	label := ""
	if b != nil {
		label = BlockLabel(b, proj)
	}
	label = strings.ReplaceAll(label, "*/", "* /")
	label = strings.ReplaceAll(strings.TrimSpace(label), "\n", " ")
	if label == "" {
		label = "积木"
	}
	return label
}

// disabledBlockCodeComment returns the generated-code marker for a muted block.
func disabledBlockCodeComment(b *Block, proj *Project, pad string) string {
	return pad + "/* 已禁用积木：" + disabledCommentLabel(b, proj) + "（已跳过执行） */\n"
}
