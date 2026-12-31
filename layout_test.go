package main

import (
	"fmt"
	"math"
	"sort"
	"testing"
)

func makeLoopChainRoutine(n int, sequential bool) (*Project, *Routine, []*Block) {
	p := NewProject("loops", "STM32F103C8T6")
	r := p.Main()
	loops := make([]*Block, 0, n)
	var prevTail *Block
	for i := 0; i < n; i++ {
		loop := p.AddBlock(r, "flow.loop", 0, 0)
		loop.Label = fmt.Sprintf("循环 %d", i+1)
		body := p.AddBlock(r, "flow.delay", 0, 0)
		body.Label = fmt.Sprintf("循环体 %d", i+1)
		p.AddEdge(r, loop.ID, "body", body.ID, "in")
		if sequential && prevTail != nil {
			p.AddEdge(r, prevTail.ID, "out", loop.ID, "in")
		}
		prevTail = body
		loops = append(loops, loop)
	}
	p.AutoLayout(r)
	return p, r, loops
}

func countRotations(blocks []*Block) map[int]int {
	out := map[int]int{}
	for _, b := range blocks {
		out[normalizeRotation(b.Rotation)]++
	}
	return out
}

func rectsOverlap(a, b *Block) bool {
	ax, ay, aw, ah := blockBounds(a)
	bx, by, bw, bh := blockBounds(b)
	return ax < bx+bw && ax+aw > bx && ay < by+bh && ay+ah > by
}

func TestAutoLayoutTwoLoopsOppositeHeads(t *testing.T) {
	for _, sequential := range []bool{false, true} {
		name := "disconnected"
		if sequential {
			name = "sequential"
		}
		t.Run(name, func(t *testing.T) {
			_, r, loops := makeLoopChainRoutine(2, sequential)
			if normalizeRotation(loops[0].Rotation) != 0 {
				t.Fatalf("first loop rotation=%d, want 0 (head left)", loops[0].Rotation)
			}
			if normalizeRotation(loops[1].Rotation) != 2 {
				t.Fatalf("second loop rotation=%d, want 2 (head right)", loops[1].Rotation)
			}
			bodies := []*Block{}
			for _, b := range r.Blocks {
				if b.Type == "flow.delay" {
					bodies = append(bodies, b)
				}
			}
			if len(bodies) != 2 {
				t.Fatalf("bodies=%d", len(bodies))
			}
			// First unit flows right (head on left), second unit flows left
			// (head on right), so the two loops face opposite directions.
			if !(loops[0].X < bodies[0].X) {
				t.Fatalf("first loop should have head on the left: loop x=%.0f body x=%.0f", loops[0].X, bodies[0].X)
			}
			if !(loops[1].X > bodies[1].X) {
				t.Fatalf("second loop should have head on the right: loop x=%.0f body x=%.0f", loops[1].X, bodies[1].X)
			}
			// Second flow unit starts on the next row, below the first.
			_, y0, _, h0 := blockBounds(loops[0])
			_, y1, _, _ := blockBounds(loops[1])
			if !(y1 >= y0+h0) {
				t.Fatalf("second loop row y=%.0f should be below first row end y=%.0f", y1, y0+h0)
			}
			for i := 0; i < len(r.Blocks); i++ {
				for j := i + 1; j < len(r.Blocks); j++ {
					if rectsOverlap(r.Blocks[i], r.Blocks[j]) {
						t.Fatalf("blocks overlap after layout: %s / %s", r.Blocks[i].Label, r.Blocks[j].Label)
					}
				}
			}
		})
	}
}

func TestAutoLayoutDirectionDistribution(t *testing.T) {
	cases := []struct {
		loops int
		want  map[int]int
	}{
		{2, map[int]int{0: 1, 2: 1}},
		{4, map[int]int{0: 1, 1: 1, 2: 1, 3: 1}},
		{8, map[int]int{0: 2, 1: 2, 2: 2, 3: 2}},
	}
	for _, tc := range cases {
		for _, sequential := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dloops_seq=%v", tc.loops, sequential), func(t *testing.T) {
				_, r, loops := makeLoopChainRoutine(tc.loops, sequential)
				got := countRotations(loops)
				for dir, want := range tc.want {
					if got[dir] != want {
						t.Fatalf("direction %d count=%d want %d (all=%v)", dir, got[dir], want, got)
					}
				}
				if len(got) != len(tc.want) {
					t.Fatalf("unexpected directions: %v", got)
				}
				// Each flow unit occupies its own band; rows must not overlap.
				for i := 0; i < len(r.Blocks); i++ {
					for j := i + 1; j < len(r.Blocks); j++ {
						if rectsOverlap(r.Blocks[i], r.Blocks[j]) {
							t.Fatalf("blocks overlap: %s(%.0f,%.0f r%d) / %s(%.0f,%.0f r%d)",
								r.Blocks[i].Label, r.Blocks[i].X, r.Blocks[i].Y, r.Blocks[i].Rotation,
								r.Blocks[j].Label, r.Blocks[j].X, r.Blocks[j].Y, r.Blocks[j].Rotation)
						}
					}
				}
			})
		}
	}
}

func TestAutoLayoutDisconnectedChainsUseSeparateRows(t *testing.T) {
	p := NewProject("chains", "STM32F103C8T6")
	r := p.Main()
	mkChain := func(prefix string) []*Block {
		blocks := []*Block{}
		for i := 0; i < 3; i++ {
			b := p.AddBlock(r, "flow.delay", 0, 0)
			b.Label = fmt.Sprintf("%s%d", prefix, i+1)
			blocks = append(blocks, b)
			if i > 0 {
				p.AddEdge(r, blocks[i-1].ID, "out", b.ID, "in")
			}
		}
		return blocks
	}
	first := mkChain("A")
	second := mkChain("B")
	p.AutoLayout(r)
	if normalizeRotation(first[0].Rotation) != 0 || normalizeRotation(second[0].Rotation) != 2 {
		t.Fatalf("chain rotations: first=%d second=%d, want 0 and 2", first[0].Rotation, second[0].Rotation)
	}
	// Each chain is one row: same Y along the chain.
	for i, b := range first {
		if b.Y != first[0].Y {
			t.Fatalf("first chain block %d y=%.0f differs from row y=%.0f", i, b.Y, first[0].Y)
		}
	}
	for i, b := range second {
		if b.Y != second[0].Y {
			t.Fatalf("second chain block %d y=%.0f differs from row y=%.0f", i, b.Y, second[0].Y)
		}
	}
	if !(second[0].Y > first[0].Y) {
		t.Fatalf("second chain should start on next row: first y=%.0f second y=%.0f", first[0].Y, second[0].Y)
	}
	// Chain A flows right, chain B flows left.
	if !(first[0].X < first[1].X && first[1].X < first[2].X) {
		t.Fatalf("first chain should flow right: %.0f %.0f %.0f", first[0].X, first[1].X, first[2].X)
	}
	if !(second[0].X > second[1].X && second[1].X > second[2].X) {
		t.Fatalf("second chain should flow left: %.0f %.0f %.0f", second[0].X, second[1].X, second[2].X)
	}
}

func TestAutoLayoutBranchLanesDoNotOverlap(t *testing.T) {
	p := NewProject("branches", "STM32F103C8T6")
	r := p.Main()
	for i := 0; i < 4; i++ {
		loop := p.AddBlock(r, "flow.loop", 0, 0)
		loop.Label = fmt.Sprintf("分支循环 %d", i+1)
		cond := p.AddBlock(r, "flow.if", 0, 0)
		cond.Label = fmt.Sprintf("判断 %d", i+1)
		yes := p.AddBlock(r, "flow.delay", 0, 0)
		no := p.AddBlock(r, "flow.delay", 0, 0)
		p.AddEdge(r, loop.ID, "body", cond.ID, "in")
		p.AddEdge(r, cond.ID, "true", yes.ID, "in")
		p.AddEdge(r, cond.ID, "false", no.ID, "in")
	}
	p.AutoLayout(r)
	for i := 0; i < len(r.Blocks); i++ {
		for j := i + 1; j < len(r.Blocks); j++ {
			if rectsOverlap(r.Blocks[i], r.Blocks[j]) {
				t.Fatalf("branch layout overlaps: %s(%.0f,%.0f r%d) / %s(%.0f,%.0f r%d)",
					r.Blocks[i].Label, r.Blocks[i].X, r.Blocks[i].Y, r.Blocks[i].Rotation,
					r.Blocks[j].Label, r.Blocks[j].X, r.Blocks[j].Y, r.Blocks[j].Rotation)
			}
		}
	}
}

func TestRotateBlockFourDirections(t *testing.T) {
	b := &Block{ID: "b1", Type: "flow.delay", Label: "延时", X: 100, Y: 200}
	def := BlockDefByType(b.Type)
	origX, origY := b.X, b.Y
	cx0, cy0 := blockCenter(b)
	for step := 1; step <= 4; step++ {
		rotateBlockCW(b)
		if normalizeRotation(b.Rotation) != step%4 {
			t.Fatalf("step %d rotation=%d", step, b.Rotation)
		}
		cx, cy := blockCenter(b)
		if math.Abs(float64(cx-cx0)) > 0.01 || math.Abs(float64(cy-cy0)) > 0.01 {
			t.Fatalf("step %d center moved: (%.1f,%.1f) -> (%.1f,%.1f)", step, cx0, cy0, cx, cy)
		}
		w, h := blockSize(b)
		if step%2 == 1 && (w != blockHeight || h != blockWidth) {
			t.Fatalf("step %d should be vertical, got %.0fx%.0f", step, w, h)
		}
		if step%2 == 0 && (w != blockWidth || h != blockHeight) {
			t.Fatalf("step %d should be horizontal, got %.0fx%.0f", step, w, h)
		}
	}
	if b.X != origX || b.Y != origY {
		t.Fatalf("four rotations should return to origin: got (%.1f,%.1f) want (%.1f,%.1f)", b.X, b.Y, origX, origY)
	}

	// Port edges point out of the correct side in every orientation.
	checkDirs := []struct {
		rot          int
		inDX, inDY   float64
		outDX, outDY float64
	}{
		{0, -1, 0, 1, 0}, // head left, flow right
		{1, 0, -1, 0, 1}, // head top, flow down
		{2, 1, 0, -1, 0}, // head right, flow left
		{3, 0, 1, 0, -1}, // head bottom, flow up
	}
	for _, c := range checkDirs {
		b.Rotation = c.rot
		inDX, inDY := portOutwardForTest(b, def, false)
		outDX, outDY := portOutwardForTest(b, def, true)
		if math.Abs(inDX-c.inDX) > 0.01 || math.Abs(inDY-c.inDY) > 0.01 {
			t.Fatalf("rot %d input dir=(%.1f,%.1f) want (%.1f,%.1f)", c.rot, inDX, inDY, c.inDX, c.inDY)
		}
		if math.Abs(outDX-c.outDX) > 0.01 || math.Abs(outDY-c.outDY) > 0.01 {
			t.Fatalf("rot %d output dir=(%.1f,%.1f) want (%.1f,%.1f)", c.rot, outDX, outDY, c.outDX, c.outDY)
		}
	}
}

func portOutwardForTest(b *Block, def *BlockDef, output bool) (float64, float64) {
	port := "in"
	if output {
		port = "out"
	}
	if _, _, ok := portWorldDir(b, def, output, port); !ok {
		return 0, 0
	}
	// Confirm portWorldPos follows the same side as portWorldDir.
	px, py, _ := portWorldPos(b, def, output, port)
	cx, cy := blockCenter(b)
	ddx, ddy := float64(px-cx), float64(py-cy)
	if math.Abs(ddx) < 0.01 && math.Abs(ddy) < 0.01 {
		return 0, 0
	}
	if math.Abs(ddx) > math.Abs(ddy) {
		if ddx > 0 {
			return 1, 0
		}
		return -1, 0
	}
	if ddy > 0 {
		return 0, 1
	}
	return 0, -1
}

func TestRotateSelectedBlocksUndo(t *testing.T) {
	p := NewDemoProject()
	a := &App{proj: p, curRoutineID: p.MainRoutine, zoom: 1, paramBufs: map[string]*string{}}
	main := p.Main()
	b := main.Blocks[0]
	a.selectedBlockID = b.ID
	a.rotateSelectedBlocks()
	if normalizeRotation(b.Rotation) != 1 {
		t.Fatalf("rotation=%d want 1", b.Rotation)
	}
	if len(a.undo) != 1 {
		t.Fatalf("undo entries=%d want 1", len(a.undo))
	}
	a.undoAction()
	restored := a.currentRoutine().BlockByID(b.ID)
	if restored == nil || normalizeRotation(restored.Rotation) != 0 {
		t.Fatalf("undo did not restore rotation: %+v", restored)
	}
}

func TestAutoLayoutLoopRingCompactSnakeSpacing(t *testing.T) {
	p := NewProject("carousel", "STM32F103C8T6")
	r := CreateLoopDisplayNumbersRoutine(p, []string{"123", "456"}, 5000, "16x16", "1")
	p.AutoLayout(r)
	var top, bottom []*Block
	for _, b := range r.Blocks {
		switch normalizeRotation(b.Rotation) {
		case 0:
			top = append(top, b)
		case 2:
			bottom = append(bottom, b)
		}
	}
	if len(top) < 3 || len(bottom) < 1 {
		t.Fatalf("expected a two-row snake ring, got top=%d bottom=%d", len(top), len(bottom))
	}
	sort.Slice(top, func(i, j int) bool { return top[i].X < top[j].X })
	sort.Slice(bottom, func(i, j int) bool { return bottom[i].X < bottom[j].X })
	wantStep := float32(layoutAlongStep)
	for i := 1; i < len(top); i++ {
		if got := top[i].X - top[i-1].X; got != wantStep {
			t.Fatalf("top row gap mismatch: %.0f -> %.0f is %.0f, want %.0f", top[i-1].X, top[i].X, got, wantStep)
		}
	}
	for i := 1; i < len(bottom); i++ {
		if got := bottom[i].X - bottom[i-1].X; got != wantStep {
			t.Fatalf("bottom row gap mismatch: %.0f -> %.0f is %.0f, want %.0f", bottom[i-1].X, bottom[i].X, got, wantStep)
		}
	}
	if got := bottom[0].Y - top[0].Y; got != layoutAcrossStep {
		t.Fatalf("row pitch=%.0f, want %.0f", got, layoutAcrossStep)
	}
	// Turning column must align vertically: last top card and first bottom card
	// in flow order (the widest X slot) share the same column.
	if top[len(top)-1].X != bottom[len(bottom)-1].X {
		t.Fatalf("turn column misaligned: top end X=%.0f, bottom turn X=%.0f", top[len(top)-1].X, bottom[len(bottom)-1].X)
	}
	for i := 0; i < len(r.Blocks); i++ {
		for j := i + 1; j < len(r.Blocks); j++ {
			if rectsOverlap(r.Blocks[i], r.Blocks[j]) {
				t.Fatalf("snake ring overlaps: %s / %s", r.Blocks[i].Label, r.Blocks[j].Label)
			}
		}
	}
}
