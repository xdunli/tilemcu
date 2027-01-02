package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAllBlockTypesRenderAfterReplace(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	for _, def := range blockDefs {
		if def == nil || def.Type == "" {
			continue
		}
		p := NewProject("smoke_"+sanitizeCIdent(def.Type), "STM32F103C8T6")
		b := p.AddBlock(p.Main(), def.Type, 100, 100)
		if b == nil {
			continue
		}
		a.proj = p
		a.curRoutineID = p.MainRoutine
		a.syncEditors()
		a.selectedBlockID = b.ID
		a.applyAIChatResult(AIChatResult{ProjectChanged: true, Replaced: true, RoutineID: p.MainRoutine})
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("render panic for block %s: %v", def.Type, r)
				}
			}()
			tt := ui.NewTester(a.view, 1280, 800)
			tt.Move(500, 400)
			tt.Move(120, 400)
		}()
	}
}
