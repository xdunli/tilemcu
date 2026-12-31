package main

import (
	"math"
	"sort"
)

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
		// 闭环识别：当循环块拥有两个以上循环体节点时，把头部与尾部环绕成
		// 圆角闭环，并按四边方向旋转卡片，避免长回边从卡片底部绕行。
		// 循环前的前置链（如数组/变量初始化）仍按流程方向接在头部之前。
		if ringNodes, ringN, ok := layoutLoopCycleNodes(r, unit, grid); ok {
			_, height := layoutLoopRing(r, unit, grid, ringNodes, ringN, rot, cursorY)
			cursorY += height + layoutBandGap
			continue
		}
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

// layoutLoopCycleNodes detects a loop unit whose head (flow.loop / flow.for)
// feeds at least two body nodes. It returns nodes with [head, body..., prefix...]
// where prefix nodes are the optional initialization chain leading into the
// loop head; ringN is the number of nodes that belong to the closed ring.
// Prefix chains / unconnected extras cause a fallback when they do not feed the
// loop head, preserving the standard band layout for unrelated branches.
func layoutLoopCycleNodes(r *Routine, unit []*Block, grid map[string][2]int) ([]*Block, int, bool) {
	if r == nil || len(unit) < 3 {
		return nil, 0, false
	}
	unitSet := map[string]*Block{}
	loops := []*Block{}
	for _, b := range unit {
		unitSet[b.ID] = b
		if layoutIsLoopBlock(b.Type) {
			loops = append(loops, b)
		}
	}
	if len(loops) != 1 {
		return nil, 0, false
	}
	head := loops[0]
	bodyStart := []string{}
	bodySet := map[string]bool{head.ID: true}
	for _, e := range r.Edges {
		if e.From == head.ID && e.FromPort == "body" {
			if t := unitSet[e.To]; t != nil && !bodySet[e.To] {
				bodySet[e.To] = true
				bodyStart = append(bodyStart, e.To)
			}
		}
	}
	if len(bodyStart) == 0 {
		return nil, 0, false
	}
	// BFS through body nodes, ignoring back edges to the loop head.
	queue := append([]string{}, bodyStart...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range r.Edges {
			if e.From != cur || e.To == head.ID {
				continue
			}
			if _, ok := unitSet[e.To]; !ok || bodySet[e.To] {
				continue
			}
			bodySet[e.To] = true
			queue = append(queue, e.To)
		}
	}
	if len(bodySet)-1 < 2 {
		return nil, 0, false
	}
	// Walk the body in flow order so the ring follows head → body → tail.
	bodyOrder := []*Block{}
	enqueued := map[string]bool{head.ID: true}
	for _, id := range bodyStart {
		enqueued[id] = true
	}
	walkQ := append([]string{}, bodyStart...)
	for len(walkQ) > 0 {
		id := walkQ[0]
		walkQ = walkQ[1:]
		b := unitSet[id]
		if b == nil {
			continue
		}
		bodyOrder = append(bodyOrder, b)
		for _, e := range r.Edges {
			if e.From != id || e.To == head.ID || enqueued[e.To] {
				continue
			}
			if unitSet[e.To] == nil || !bodySet[e.To] {
				continue
			}
			enqueued[e.To] = true
			walkQ = append(walkQ, e.To)
		}
	}
	if len(bodyOrder) != len(bodySet)-1 {
		// Fallback to grid order if the body graph has unusual cycles.
		bodyOrder = bodyOrder[:0]
		for _, b := range layoutSortedBlocks(unit) {
			if b.ID == head.ID || !bodySet[b.ID] {
				continue
			}
			bodyOrder = append(bodyOrder, b)
		}
		sort.SliceStable(bodyOrder, func(i, j int) bool {
			ci, cj := grid[bodyOrder[i].ID], grid[bodyOrder[j].ID]
			if ci[0] != cj[0] {
				return ci[0] < cj[0]
			}
			if ci[1] != cj[1] {
				return ci[1] < cj[1]
			}
			return layoutBlockLess(bodyOrder[i], bodyOrder[j])
		})
	}
	// Collect optional prefix nodes that flow into the loop head (not body nodes).
	prefixSet := map[string]bool{}
	seen := map[string]bool{head.ID: true}
	revQ := []string{head.ID}
	for len(revQ) > 0 {
		cur := revQ[0]
		revQ = revQ[1:]
		for _, e := range r.Edges {
			if e.To != cur || bodySet[e.From] || seen[e.From] {
				continue
			}
			if unitSet[e.From] == nil {
				continue
			}
			seen[e.From] = true
			prefixSet[e.From] = true
			revQ = append(revQ, e.From)
		}
	}
	// Any node that is neither body nor prefix (e.g. a side branch) falls back.
	for _, b := range unit {
		if !bodySet[b.ID] && !prefixSet[b.ID] {
			return nil, 0, false
		}
	}
	// Topological order of the prefix chain (root first, node closest to head last).
	prefixBlocks := []*Block{}
	for _, b := range unit {
		if prefixSet[b.ID] {
			prefixBlocks = append(prefixBlocks, b)
		}
	}
	sort.SliceStable(prefixBlocks, func(i, j int) bool { return layoutBlockLess(prefixBlocks[i], prefixBlocks[j]) })
	indeg := map[string]int{}
	adj := map[string][]string{}
	for _, b := range prefixBlocks {
		indeg[b.ID] = 0
	}
	prefixSetIDs := map[string]bool{}
	for _, b := range prefixBlocks {
		prefixSetIDs[b.ID] = true
	}
	for _, e := range r.Edges {
		if prefixSetIDs[e.From] && prefixSetIDs[e.To] && e.From != e.To {
			indeg[e.To]++
			adj[e.From] = append(adj[e.From], e.To)
		}
	}
	prefixOrdered := []*Block{}
	remaining := map[string]bool{}
	for _, b := range prefixBlocks {
		remaining[b.ID] = true
	}
	for len(remaining) > 0 {
		nextID := ""
		for _, b := range prefixBlocks {
			if remaining[b.ID] && indeg[b.ID] == 0 {
				nextID = b.ID
				break
			}
		}
		if nextID == "" {
			for _, b := range prefixBlocks {
				if remaining[b.ID] {
					nextID = b.ID
					break
				}
			}
		}
		if nextID == "" {
			break
		}
		remaining[nextID] = false
		prefixOrdered = append(prefixOrdered, unitSet[nextID])
		for _, to := range adj[nextID] {
			if remaining[to] {
				if indeg[to] > 0 {
					indeg[to]--
				}
			}
		}
	}
	nodes := append([]*Block{head}, bodyOrder...)
	ringN := len(nodes)
	nodes = append(nodes, prefixOrdered...)
	return nodes, ringN, true
}

// layoutLoopRing places the head and body around a rectangular ring and
// rotates each card to match its side's flow direction: top→right, right→down,
// bottom→left, left→up (then rotated as a whole by the unit orientation).
// Optional prefix nodes (nodes[ringN:]) are laid in a straight line before the
// ring head along the unit's flow direction so initialization blocks read
// naturally into the loop without crossing the ring edges.
func layoutLoopRing(r *Routine, unit []*Block, grid map[string][2]int, nodes []*Block, ringN int, unitRot int, cursorY float32) (float32, float32) {
	if ringN <= 0 || ringN > len(nodes) {
		ringN = len(nodes)
	}
	ringNodes := nodes[:ringN]
	prefixNodes := nodes[ringN:]
	n := len(ringNodes)
	cols, lanes := 1, 1
	for _, b := range unit {
		c := grid[b.ID]
		if c[0] > cols {
			cols = c[0]
		}
		if c[1] > lanes {
			lanes = c[1]
		}
	}
	minCols := int(math.Ceil(math.Sqrt(float64(n) * 1.6)))
	if minCols < 2 {
		minCols = 2
	}
	if cols < minCols {
		cols = minCols
	}
	for 2*(cols+lanes) < n {
		if lanes < cols {
			lanes++
		} else {
			cols++
		}
	}
	type ringSlot struct {
		x, y int
		dir  int
	}
	slots := []ringSlot{}
	for x := 0; x <= cols; x++ {
		slots = append(slots, ringSlot{x, 0, 0}) // top: flow right
	}
	for y := 1; y <= lanes; y++ {
		slots = append(slots, ringSlot{cols, y, 1}) // right: flow down
	}
	for x := cols - 1; x >= 0; x-- {
		slots = append(slots, ringSlot{x, lanes, 2}) // bottom: flow left
	}
	for y := lanes - 1; y >= 1; y-- {
		slots = append(slots, ringSlot{0, y, 3}) // left: flow up
	}
	total := len(slots)
	step := layoutAlongStep
	type placed struct {
		b      *Block
		rot    int
		px, py float32
		bw, bh float32
	}
	items := make([]placed, 0, len(nodes))
	for k, b := range ringNodes {
		idx := 0
		if n > 1 && k > 0 {
			idx = (k * total) / n
		}
		if idx >= total {
			idx = total - 1
		}
		sl := slots[idx]
		base := sl.dir
		var px, py float32
		switch normalizeRotation(unitRot) {
		case 1:
			px = float32(lanes-sl.y) * step
			py = float32(sl.x) * step
		case 2:
			px = float32(cols-sl.x) * step
			py = float32(lanes-sl.y) * step
		case 3:
			px = float32(sl.y) * step
			py = float32(cols-sl.x) * step
		default:
			px = float32(sl.x) * step
			py = float32(sl.y) * step
		}
		rot := normalizeRotation(base + unitRot)
		bw, bh := blockSizeForRotation(rot)
		items = append(items, placed{b: b, rot: rot, px: px, py: py, bw: bw, bh: bh})
	}
	// Lay prefix blocks before the head along the unit's flow direction.
	if len(prefixNodes) > 0 && len(items) > 0 {
		head := items[0]
		var vx, vy float32
		switch normalizeRotation(unitRot) {
		case 1:
			vy = 1 // flow down: prefix above head
		case 2:
			vx = -1 // flow left: prefix right of head
		case 3:
			vy = -1 // flow up: prefix below head
		default:
			vx = 1 // flow right: prefix left of head
		}
		p := len(prefixNodes)
		for k, b := range prefixNodes {
			dist := float32(p - k)
			rot := normalizeRotation(unitRot)
			bw, bh := blockSizeForRotation(rot)
			px := head.px - dist*step*vx
			py := head.py - dist*step*vy
			items = append(items, placed{b: b, rot: rot, px: px, py: py, bw: bw, bh: bh})
		}
	}
	minX, minY := float32(1<<30), float32(1<<30)
	maxX, maxY := float32(-1), float32(-1)
	for _, it := range items {
		if it.px < minX {
			minX = it.px
		}
		if it.py < minY {
			minY = it.py
		}
		if it.px+it.bw > maxX {
			maxX = it.px + it.bw
		}
		if it.py+it.bh > maxY {
			maxY = it.py + it.bh
		}
	}
	if minX > maxX {
		minX, minY = 0, 0
	}
	for _, it := range items {
		it.b.Rotation = it.rot
		it.b.X = layoutStartX + it.px - minX
		it.b.Y = cursorY + it.py - minY
	}
	// Keep the loop head at the flow-leading corner for stable traversal.
	_ = r
	return maxX - minX, maxY - minY
}
