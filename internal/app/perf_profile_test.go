package app

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// buildLargePerfProject creates a project with many blocks of mixed types
// and a chain of edges, approximating a heavy real-world canvas.
func buildLargePerfProject(nBlocks, nRoutines int) *Project {
	p := NewProject("perf", "STM32F103C8T6")
	types := []string{}
	for _, d := range blockDefs {
		if d == nil || d.Hidden || d.Type == "" {
			continue
		}
		types = append(types, d.Type)
	}
	sort.Strings(types)
	fill := func(r *Routine, n int) {
		var prev *Block
		for i := 0; i < n; i++ {
			t := types[(i*7)%len(types)]
			b := p.AddBlock(r, t, float32((i%20)*260), float32((i/20)*140))
			if b == nil {
				continue
			}
			if prev != nil {
				fdef, tdef := BlockDefByType(prev.Type), BlockDefByType(b.Type)
				if fdef != nil && tdef != nil && len(fdef.Outputs) > 0 && len(tdef.Inputs) > 0 {
					p.AddEdge(r, prev.ID, fdef.Outputs[0].ID, b.ID, tdef.Inputs[0].ID)
				}
			}
			prev = b
		}
	}
	fill(p.Main(), nBlocks)
	for i := 0; i < nRoutines; i++ {
		r := p.AddRoutine(fmt.Sprintf("子程序%d", i))
		fill(r, nBlocks/10)
	}
	return p
}

func perfEnvInt(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return def
}

func timeIt(t *testing.T, label string, n int, fn func(i int)) {
	start := time.Now()
	for i := 0; i < n; i++ {
		fn(i)
	}
	d := time.Since(start)
	t.Logf("%-40s %8.2f ms/op (%d ops)", label, float64(d.Microseconds())/1000/float64(n), n)
}

// TestPerfProfileLargeProject is a manual profiling harness. Run with
//
//	TILEMCU_PERF=1 go test ./internal/app -run TestPerfProfileLargeProject -v -cpuprofile cpu.out
func TestPerfProfileLargeProject(t *testing.T) {
	if os.Getenv("TILEMCU_PERF") == "" {
		t.Skip("set TILEMCU_PERF=1 to run the profiling harness")
	}
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	nBlocks := perfEnvInt("TILEMCU_PERF_BLOCKS", 600)
	nRoutines := perfEnvInt("TILEMCU_PERF_ROUTINES", 40)
	start := time.Now()
	p := buildLargePerfProject(nBlocks, nRoutines)
	t.Logf("project build: %v (%d blocks, %d routines)", time.Since(start), p.TotalBlocks(), len(p.Routines))

	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.curRoutineID = p.MainRoutine
	a.syncEditors()
	a.invalidateProjectCaches()
	start = time.Now()
	tt := ui.NewTester(a.view, 1440, 900)
	t.Logf("first frame: %v", time.Since(start))
	only := os.Getenv("TILEMCU_PERF_ONLY")
	run := func(name string) bool { return only == "" || only == name }
	iters := perfEnvInt("TILEMCU_PERF_ITERS", 10)

	if run("frame") {
		timeIt(t, "forced frame (idle rebuild)", iters, func(int) { tt.Frame() })
	}
	if run("hover") {
		timeIt(t, "mouse move over canvas", iters*2, func(i int) { tt.Move(500+float32(i%50)*4, 400+float32(i%30)*3) })
	}
	if run("wheel") {
		timeIt(t, "wheel over canvas", iters, func(i int) {
			dy := float32(40)
			if i%2 == 1 {
				dy = -40
			}
			tt.Wheel(700, 450, 0, dy)
		})
	}
	if run("leftwheel") {
		timeIt(t, "wheel over left sidebar", iters, func(i int) {
			dy := float32(60)
			if i%20 >= 10 {
				dy = -60
			}
			tt.Wheel(120, 500, 0, dy)
		})
	}
	if run("rightwheel") {
		timeIt(t, "wheel over right panel", iters, func(i int) {
			dy := float32(60)
			if i%20 >= 10 {
				dy = -60
			}
			tt.Wheel(1340, 500, 0, dy)
		})
	}
	if run("select") {
		// Select a block so the inspector renders its params.
		main := p.Main()
		timeIt(t, "select block + frame", iters, func(i int) {
			a.selectedBlockID = main.Blocks[i%len(main.Blocks)].ID
			tt.Frame()
		})
		timeIt(t, "wheel right panel w/ selection", iters, func(i int) {
			dy := float32(60)
			if i%20 >= 10 {
				dy = -60
			}
			tt.Wheel(1340, 500, 0, dy)
		})
	}
	if run("drag") {
		main := p.Main()
		b := main.Blocks[0]
		sx, sy := a.worldToScreen(b.X+40, b.Y+30)
		sx += a.canvasWinX
		sy += a.canvasWinY
		tt.Press(sx, sy)
		timeIt(t, "drag block", iters, func(i int) { tt.Move(sx+float32(i), sy+float32(i%7)) })
		tt.Release(sx+float32(iters), sy)
	}
	if run("code") {
		a.centerTab = 1
		tt.Frame()
		timeIt(t, "code tab forced frame", iters, func(int) { tt.Frame() })
		timeIt(t, "code tab wheel", iters, func(i int) {
			dy := float32(80)
			if i%20 >= 10 {
				dy = -80
			}
			tt.Wheel(700, 450, 0, dy)
		})
		a.centerTab = 0
	}
	if run("modals") {
		a.openChipPicker("header")
		tt.Frame()
		timeIt(t, "chip picker wheel (10k catalog)", iters, func(i int) {
			dy := float32(80)
			if i%2 == 1 {
				dy = -80
			}
			tt.Wheel(720, 450, 0, dy)
		})
		a.closeChipPicker()
		a.templateOpen = true
		tt.Frame()
		timeIt(t, "template dialog wheel (823 tmpl)", iters, func(i int) {
			dy := float32(80)
			if i%2 == 1 {
				dy = -80
			}
			tt.Wheel(720, 450, 0, dy)
		})
		a.templateOpen = false
	}
	if run("search") {
		queries := []string{"s", "st", "stm", "stm32", "stm32f1", "esp", "gd32", "ch32"}
		timeIt(t, "MCU search (10k chips, uncached)", len(queries), func(i int) {
			filterChipPickerUncached(queries[i], chipPickerKindAll, "", 0, 80)
		})
		timeIt(t, "MCU search (10k chips, warm)", len(queries), func(i int) {
			filterChipPickerUncached(queries[i], chipPickerKindAll, "", 0, 80)
		})
		compQueries := []string{"oled", "dht", "lora", "esp", "mq", "uart", "spi", "pwm"}
		timeIt(t, "component/model search (warm)", len(compQueries), func(i int) {
			SearchModelBlocks(compQueries[i])
		})
		allTmpl := ListProjectTemplates()
		timeIt(t, "template search (823 tmpl)", len(compQueries), func(i int) {
			filterTemplatesByQuery(allTmpl, compQueries[i])
		})
	}
}
