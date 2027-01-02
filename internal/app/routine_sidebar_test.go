package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func routineSidebarTestProject() *Project {
	p := NewProject("routine-sidebar", "STM32F103C8T6")
	p.Routines = append(p.Routines,
		&Routine{ID: "alpha", Name: "alpha"},
		&Routine{ID: "beta", Name: "beta"},
		&Routine{ID: "gamma", Name: "gamma"},
	)
	return p
}

func routineIDs(routines []*Routine) []string {
	out := make([]string, len(routines))
	for i, r := range routines {
		out[i] = r.ID
	}
	return out
}

func routineIDsEqual(got []*Routine, want ...string) bool {
	ids := routineIDs(got)
	if len(ids) != len(want) {
		return false
	}
	for i := range ids {
		if ids[i] != want[i] {
			return false
		}
	}
	return true
}

func TestRoutineSidebarPinAndManualOrder(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj = routineSidebarTestProject()

	if got := orderedRoutinesForSidebar(a.proj.Routines); !routineIDsEqual(got, "main", "alpha", "beta", "gamma") {
		t.Fatalf("initial sidebar order = %v", routineIDs(got))
	}

	a.setRoutinePinned("beta", true)
	if got := orderedRoutinesForSidebar(a.proj.Routines); !routineIDsEqual(got, "beta", "main", "alpha", "gamma") {
		t.Fatalf("pinned beta should float to top: %v", routineIDs(got))
	}

	a.setRoutinePinned("gamma", true)
	if got := orderedRoutinesForSidebar(a.proj.Routines); !routineIDsEqual(got, "beta", "gamma", "main", "alpha") {
		t.Fatalf("pinned routines should keep relative order: %v", routineIDs(got))
	}

	if a.moveRoutineAction("main", -1) {
		t.Fatal("unpinned routine must not move across the pinned boundary")
	}
	if !a.moveRoutineAction("beta", 1) {
		t.Fatal("pinned beta should move down within pinned group")
	}
	if got := orderedRoutinesForSidebar(a.proj.Routines); !routineIDsEqual(got, "gamma", "beta", "main", "alpha") {
		t.Fatalf("pinned manual swap failed: %v", routineIDs(got))
	}
	if !a.moveRoutineAction("alpha", -1) {
		t.Fatal("unpinned alpha should move above main")
	}
	if got := orderedRoutinesForSidebar(a.proj.Routines); !routineIDsEqual(got, "gamma", "beta", "alpha", "main") {
		t.Fatalf("unpinned manual swap failed: %v", routineIDs(got))
	}

	a.setRoutinePinned("gamma", false)
	if got := orderedRoutinesForSidebar(a.proj.Routines); !routineIDsEqual(got, "beta", "alpha", "main", "gamma") {
		t.Fatalf("unpinning should return gamma to its base order slot: %v", routineIDs(got))
	}

	raw, err := json.Marshal(a.proj)
	if err != nil {
		t.Fatalf("marshal project: %v", err)
	}
	var loaded Project
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("unmarshal project: %v", err)
	}
	if got := orderedRoutinesForSidebar(loaded.Routines); !routineIDsEqual(got, "beta", "alpha", "main", "gamma") {
		t.Fatalf("pin/order state did not survive project JSON roundtrip: %v", routineIDs(got))
	}
}

func TestRoutineSidebarFileFilterAndLocate(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	p := routineSidebarTestProject()
	p.Routines[1].SourceRef = "alpha.c:10"
	p.Routines[2].SourceRef = "beta.c:20"
	a.proj = p

	a.routineFileFilter = "alpha.c"
	visible, files := a.routineSidebarRoutines()
	if len(files) != 2 {
		t.Fatalf("source files = %v", files)
	}
	if !routineIDsEqual(visible, "alpha") {
		t.Fatalf("filtered routines = %v", routineIDs(visible))
	}

	a.requestRoutineLocate("beta")
	if a.routineFileFilter != routineAllFilesLabel {
		t.Fatalf("locate should switch filter to all files, got %q", a.routineFileFilter)
	}
	if a.routineRevealID != "beta" {
		t.Fatalf("locate reveal id = %q, want beta", a.routineRevealID)
	}
	visible, _ = a.routineSidebarRoutines()
	if !routineIDsEqual(visible, "main", "alpha", "beta", "gamma") {
		t.Fatalf("all-file routines = %v", routineIDs(visible))
	}
}

func TestRoutinesTabRendersSidebarControls(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj = routineSidebarTestProject()
	for i := 0; i < 28; i++ {
		a.proj.Routines = append(a.proj.Routines, &Routine{ID: "extra" + string(rune('a'+i%26)) + string(rune('0'+i/26)), Name: "额外子程序" + string(rune('A'+i%26))})
	}
	last := a.proj.Routines[len(a.proj.Routines)-1]
	a.leftTab = 1
	a.curRoutineID = last.ID
	a.requestRoutineLocate(last.ID)
	tt := ui.NewTester(a.view, 1440, 760)
	if a.routineRevealID != "" {
		t.Fatalf("reveal request was not consumed by the routines list")
	}
	if a.routineScroll.MaxY <= 0 {
		t.Fatalf("routines scroll container did not fill the list (MaxY=%v)", a.routineScroll.MaxY)
	}
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	if a.routineScroll.Y <= 0 {
		t.Fatalf("locate current routine did not scroll the list (Y=%v MaxY=%v)", a.routineScroll.Y, a.routineScroll.MaxY)
	}
}
