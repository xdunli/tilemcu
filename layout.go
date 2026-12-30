package main

import "sort"

const (
	layoutStartX     float32 = 60
	layoutStartY     float32 = 70
	layoutAlongStep  float32 = 260 // distance between layers along the flow direction
	layoutAcrossStep float32 = 150 // distance between branch lanes across the flow
	layoutBandGap    float32 = 80  // vertical gap between two flow units (rows)
)

// layoutDirectionCycle assigns flow directions to successive flow units:
// 0 = head left / flow right, 2 = head right / flow left, 1 = head top /
// flow down, 3 = head bottom / flow up. Two units therefore face opposite
// horizontal directions, four cover all four directions, and eight put two
// units in each direction.
var layoutDirectionCycle = [...]int{0, 2, 1, 3}

type layoutAdjEdge struct {
	to   string
	port string
}

func layoutIsLoopBlock(t string) bool {
	return t == "flow.loop" || t == "flow.for"
}

func layoutBlockLess(a, b *Block) bool {
	if a == nil || b == nil {
		return a != nil
	}
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	if a.X != b.X {
		return a.X < b.X
	}
	return a.ID < b.ID
}

func layoutSortedBlocks(blocks []*Block) []*Block {
	out := append([]*Block(nil), blocks...)
	sort.SliceStable(out, func(i, j int) bool { return layoutBlockLess(out[i], out[j]) })
	return out
}

// layoutTraversalOrder walks the graph from roots in output-port order so
// branch rows and flow units stay in a stable, meaningful order before layout.
func layoutTraversalOrder(r *Routine) []*Block {
	valid := map[string]*Block{}
	for _, b := range r.Blocks {
		valid[b.ID] = b
	}
	outgoing := map[string][]layoutAdjEdge{}
	indeg := map[string]int{}
	for _, b := range r.Blocks {
		indeg[b.ID] = 0
	}
	for _, e := range r.Edges {
		if valid[e.From] == nil || valid[e.To] == nil {
			continue
		}
		outgoing[e.From] = append(outgoing[e.From], layoutAdjEdge{to: e.To, port: e.FromPort})
		indeg[e.To]++
	}
	portRank := func(srcID, port string) int {
		src := valid[srcID]
		if src == nil {
			return 0
		}
		if def := BlockDefByType(src.Type); def != nil {
			for i, o := range def.Outputs {
				if o.ID == port {
					return i
				}
			}
		}
		return 99
	}
	for src := range outgoing {
		edges := outgoing[src]
		sort.SliceStable(edges, func(i, j int) bool {
			ri, rj := portRank(src, edges[i].port), portRank(src, edges[j].port)
			if ri != rj {
				return ri < rj
			}
			return layoutBlockLess(valid[edges[i].to], valid[edges[j].to])
		})
		outgoing[src] = edges
	}
	roots := []*Block{}
	for _, b := range layoutSortedBlocks(r.Blocks) {
		if indeg[b.ID] == 0 {
			roots = append(roots, b)
		}
	}
	visited := map[string]bool{}
	order := []*Block{}
	queue := append([]string{}, blockIDs(roots)...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		cur := valid[id]
		if cur == nil {
			continue
		}
		visited[id] = true
		order = append(order, cur)
		for _, ae := range outgoing[id] {
			if !visited[ae.to] {
				queue = append(queue, ae.to)
			}
		}
	}
	// Remaining blocks are in cycles with no indegree-zero entry; append them
	// deterministically, then walk their outgoing edges so cycles stay together.
	for _, b := range layoutSortedBlocks(r.Blocks) {
		if visited[b.ID] {
			continue
		}
		local := []string{b.ID}
		for len(local) > 0 {
			id := local[0]
			local = local[1:]
			if visited[id] {
				continue
			}
			cur := valid[id]
			if cur == nil {
				continue
			}
			visited[id] = true
			order = append(order, cur)
			for _, ae := range outgoing[id] {
				if !visited[ae.to] {
					local = append(local, ae.to)
				}
			}
		}
	}
	return order
}

func blockIDs(blocks []*Block) []string {
	out := make([]string, 0, len(blocks))
	for _, b := range blocks {
		out = append(out, b.ID)
	}
	return out
}

// layoutWeakComponents groups blocks connected by edges (optionally skipping
// some edges). Block order inside each component follows orderIdx.
func layoutWeakComponents(blocks []*Block, edges []Edge, skip map[int]bool, orderIdx map[string]int) [][]*Block {
	valid := map[string]*Block{}
	for _, b := range blocks {
		valid[b.ID] = b
	}
	und := map[string][]string{}
	for i, e := range edges {
		if skip != nil && skip[i] {
			continue
		}
		if valid[e.From] == nil || valid[e.To] == nil {
			continue
		}
		und[e.From] = append(und[e.From], e.To)
		und[e.To] = append(und[e.To], e.From)
	}
	visited := map[string]bool{}
	out := [][]*Block{}
	sorted := layoutSortedBlocks(blocks)
	if orderIdx != nil {
		sort.SliceStable(sorted, func(i, j int) bool {
			oi, oki := orderIdx[sorted[i].ID]
			oj, okj := orderIdx[sorted[j].ID]
			if oki != okj {
				return oki
			}
			if oi != oj {
				return oi < oj
			}
			return layoutBlockLess(sorted[i], sorted[j])
		})
	}
	for _, b := range sorted {
		if visited[b.ID] {
			continue
		}
		comp := []*Block{}
		queue := []string{b.ID}
		visited[b.ID] = true
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if cur := valid[id]; cur != nil {
				comp = append(comp, cur)
			}
			for _, nb := range und[id] {
				if !visited[nb] {
					visited[nb] = true
					queue = append(queue, nb)
				}
			}
		}
		if orderIdx != nil {
			sort.SliceStable(comp, func(i, j int) bool {
				oi, oki := orderIdx[comp[i].ID]
				oj, okj := orderIdx[comp[j].ID]
				if oki != okj {
					return oki
				}
				if oi != oj {
					return oi < oj
				}
				return layoutBlockLess(comp[i], comp[j])
			})
		} else {
			comp = layoutSortedBlocks(comp)
		}
		out = append(out, comp)
	}
	if orderIdx != nil {
		sort.SliceStable(out, func(i, j int) bool {
			mi, mj := len(orderIdx)+1, len(orderIdx)+1
			for _, b := range out[i] {
				if idx, ok := orderIdx[b.ID]; ok && idx < mi {
					mi = idx
				}
			}
			for _, b := range out[j] {
				if idx, ok := orderIdx[b.ID]; ok && idx < mj {
					mj = idx
				}
			}
			return mi < mj
		})
	}
	return out
}

// layoutFlowUnits splits a routine into flow units: each loop gets its own
// unit (later loops cut off from the first loop's unit), and each disconnected
// chain is its own unit. Each unit is laid out as one horizontal/vertical flow
// band, and the next unit starts on the next row below.
func layoutFlowUnits(r *Routine, ordered []*Block) [][]*Block {
	orderIdx := map[string]int{}
	for i, b := range ordered {
		orderIdx[b.ID] = i
	}
	initial := layoutWeakComponents(ordered, r.Edges, nil, orderIdx)
	units := [][]*Block{}
	for _, comp := range initial {
		compSet := map[string]bool{}
		for _, b := range comp {
			compSet[b.ID] = true
		}
		loops := []*Block{}
		for _, b := range comp {
			if layoutIsLoopBlock(b.Type) {
				loops = append(loops, b)
			}
		}
		sort.SliceStable(loops, func(i, j int) bool { return orderIdx[loops[i].ID] < orderIdx[loops[j].ID] })
		if len(loops) <= 1 {
			units = append(units, comp)
			continue
		}
		// Keep the first loop together with the prefix chain leading into it;
		// cut every later loop's incoming edges so it starts its own row.
		skip := map[int]bool{}
		for i, e := range r.Edges {
			if !compSet[e.From] || !compSet[e.To] || e.To == loops[0].ID {
				continue
			}
			if target := r.BlockByID(e.To); target != nil && layoutIsLoopBlock(target.Type) {
				skip[i] = true
			}
		}
		if len(skip) == 0 {
			units = append(units, comp)
			continue
		}
		sub := layoutWeakComponents(comp, r.Edges, skip, orderIdx)
		units = append(units, sub...)
	}
	sort.SliceStable(units, func(i, j int) bool {
		mi, mj := len(orderIdx)+1, len(orderIdx)+1
		for _, b := range units[i] {
			if idx := orderIdx[b.ID]; idx < mi {
				mi = idx
			}
		}
		for _, b := range units[j] {
			if idx := orderIdx[b.ID]; idx < mj {
				mj = idx
			}
		}
		if mi != mj {
			return mi < mj
		}
		return len(units[i]) > len(units[j])
	})
	return units
}

// layoutComponentGrid computes each block's (column/layer along the flow,
// lane across the flow) inside one flow unit. Levels come from a longest-path
// Kahn traversal in output-port order; cycles fall back to a BFS order.
func layoutComponentGrid(r *Routine, comp []*Block) (map[string][2]int, int, int) {
	valid := map[string]*Block{}
	indeg := map[string]int{}
	adj := map[string][]layoutAdjEdge{}
	for _, b := range comp {
		valid[b.ID] = b
		indeg[b.ID] = 0
	}
	for _, e := range r.Edges {
		if valid[e.From] == nil || valid[e.To] == nil {
			continue
		}
		adj[e.From] = append(adj[e.From], layoutAdjEdge{to: e.To, port: e.FromPort})
		indeg[e.To]++
	}
	portRank := func(srcID, port string) int {
		src := valid[srcID]
		if src == nil {
			return 0
		}
		if def := BlockDefByType(src.Type); def != nil {
			for i, o := range def.Outputs {
				if o.ID == port {
					return i
				}
			}
		}
		return 99
	}
	for src := range adj {
		edges := adj[src]
		sort.SliceStable(edges, func(i, j int) bool {
			ri, rj := portRank(src, edges[i].port), portRank(src, edges[j].port)
			if ri != rj {
				return ri < rj
			}
			return layoutBlockLess(valid[edges[i].to], valid[edges[j].to])
		})
		adj[src] = edges
	}
	roots := []*Block{}
	for _, b := range layoutSortedBlocks(comp) {
		if indeg[b.ID] == 0 {
			roots = append(roots, b)
		}
	}
	levels := map[string]int{}
	popped := map[string]bool{}
	popOrder := []string{}
	queue := blockIDs(roots)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if popped[cur] {
			continue
		}
		popped[cur] = true
		popOrder = append(popOrder, cur)
		curLv := levels[cur]
		for _, ae := range adj[cur] {
			if lv, ok := levels[ae.to]; !ok || curLv+1 > lv {
				levels[ae.to] = curLv + 1
			}
			indeg[ae.to]--
			if indeg[ae.to] <= 0 && !popped[ae.to] {
				queue = append(queue, ae.to)
			}
		}
	}
	// Break cycles with a deterministic BFS from the remaining blocks.
	assigned := map[string]bool{}
	for id := range popped {
		assigned[id] = true
	}
	for _, b := range layoutSortedBlocks(comp) {
		if assigned[b.ID] {
			continue
		}
		local := []string{b.ID}
		assigned[b.ID] = true
		if _, ok := levels[b.ID]; !ok {
			levels[b.ID] = 0
		}
		for len(local) > 0 {
			cur := local[0]
			local = local[1:]
			if !popped[cur] {
				popped[cur] = true
				popOrder = append(popOrder, cur)
			}
			curLv := levels[cur]
			for _, ae := range adj[cur] {
				if assigned[ae.to] {
					continue
				}
				assigned[ae.to] = true
				if lv, ok := levels[ae.to]; !ok || curLv+1 > lv {
					levels[ae.to] = curLv + 1
				}
				local = append(local, ae.to)
			}
		}
	}
	nodesAt := map[int][]string{}
	for _, id := range popOrder {
		lv := levels[id]
		nodesAt[lv] = append(nodesAt[lv], id)
	}
	grid := map[string][2]int{}
	maxCol, maxLane := 0, 0
	for lv, list := range nodesAt {
		if lv > maxCol {
			maxCol = lv
		}
		for lane, id := range list {
			grid[id] = [2]int{lv, lane}
			if lane > maxLane {
				maxLane = lane
			}
		}
	}
	return grid, maxCol, maxLane
}

// AutoLayout arranges each loop / head-to-tail flow unit on its own band and
// assigns the four flow directions evenly across units. Blocks in a unit share
// one rotation so the head can point left, right, up or down and edges stay
// within their band without crossing other loops.
func (p *Project) AutoLayout(r *Routine) {
	if r == nil || len(r.Blocks) == 0 {
		return
	}
	ordered := layoutTraversalOrder(r)
	units := layoutFlowUnits(r, ordered)
	incident := map[string]bool{}
	for _, e := range r.Edges {
		incident[e.From] = true
		incident[e.To] = true
	}
	cursorY := float32(layoutStartY)
	flowIdx := 0
	for _, unit := range units {
		if len(unit) == 0 {
			continue
		}
		hasFlow := len(unit) > 1
		for _, b := range unit {
			if layoutIsLoopBlock(b.Type) || incident[b.ID] {
				hasFlow = true
				break
			}
		}
		rot := 0
		if hasFlow {
			rot = layoutDirectionCycle[flowIdx%len(layoutDirectionCycle)]
			flowIdx++
		}
		grid, maxCol, maxLane := layoutComponentGrid(r, unit)
		blockW, blockH := blockSizeForRotation(rot)
		width := float32(maxCol)*layoutAlongStep + blockW
		height := float32(maxLane)*layoutAcrossStep + blockH
		if rot%2 == 1 {
			// Vertical flow: the flow axis is Y and branch lanes run along X.
			width = float32(maxLane)*layoutAcrossStep + blockW
			height = float32(maxCol)*layoutAlongStep + blockH
		}
		for _, b := range unit {
			cell, ok := grid[b.ID]
			if !ok {
				cell = [2]int{0, 0}
			}
			col, lane := float32(cell[0]), float32(cell[1])
			b.Rotation = rot
			switch rot {
			case 1: // head on top, flow down
				b.X = layoutStartX + lane*layoutAcrossStep
				b.Y = cursorY + col*layoutAlongStep
			case 2: // head on right, flow left
				b.X = layoutStartX + width - col*layoutAlongStep - blockW
				b.Y = cursorY + lane*layoutAcrossStep
			case 3: // head on bottom, flow up
				b.X = layoutStartX + lane*layoutAcrossStep
				b.Y = cursorY + height - col*layoutAlongStep - blockH
			default: // head on left, flow right
				b.X = layoutStartX + col*layoutAlongStep
				b.Y = cursorY + lane*layoutAcrossStep
			}
		}
		cursorY += height + layoutBandGap
	}
}
