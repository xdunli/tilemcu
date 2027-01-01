package app

import (
	"strings"
	"testing"
)

func TestCommandPaletteFindsTemplateAndRecentProject(t *testing.T) {
	a := &App{
		proj: NewDemoProject(),
		recentProjects: []RecentProjectEntry{
			{Name: "我的温控工程", Path: `D:\work\温控工程.tilemcu`},
		},
		commandQuery: "design-pet-collar",
	}
	rows := a.commandPaletteRows(a.commandQuery)
	foundTemplate := false
	for _, row := range rows {
		if row.command && row.cmd.ID == "template:design-pet-collar" {
			foundTemplate = true
			break
		}
	}
	if !foundTemplate {
		t.Fatal("command palette should find template by its ID")
	}

	a.commandQuery = "温控工程"
	rows = a.commandPaletteRows(a.commandQuery)
	foundRecent := false
	for _, row := range rows {
		if row.command && row.cmd.ID == "recent:"+`D:\work\温控工程.tilemcu` {
			foundRecent = true
			break
		}
	}
	if !foundRecent {
		t.Fatal("command palette should find a recent project by name/path")
	}
}

func TestCommandPaletteRanksBlockInsertBeforeTemplate(t *testing.T) {
	a := &App{proj: NewDemoProject(), commandQuery: "OLED"}
	rows := a.commandPaletteRows(a.commandQuery)
	firstInsert, firstTemplate := -1, -1
	for i, row := range rows {
		if !row.command && firstInsert < 0 {
			firstInsert = i
		}
		if row.command && strings.HasPrefix(row.cmd.ID, "template:") && firstTemplate < 0 {
			firstTemplate = i
		}
	}
	if firstInsert < 0 {
		t.Fatal("expected at least one quick insert result for OLED")
	}
	if firstTemplate >= 0 && firstInsert > firstTemplate {
		t.Fatalf("block insert (%d) should rank before template (%d)", firstInsert, firstTemplate)
	}
}

func TestCommandPaletteActiveRowClamps(t *testing.T) {
	a := &App{proj: NewDemoProject()}
	rows := a.commandPaletteRows("引脚")
	if len(rows) < 2 {
		t.Fatalf("expected multiple palette rows, got %d", len(rows))
	}
	a.moveCommandPaletteActive(1, len(rows))
	if a.commandActive != 1 {
		t.Fatalf("active = %d, want 1", a.commandActive)
	}
	a.moveCommandPaletteActive(-50, len(rows))
	if a.commandActive != 0 {
		t.Fatalf("active = %d, want 0 after moving above the list", a.commandActive)
	}
	a.moveCommandPaletteActive(999, len(rows))
	if a.commandActive != len(rows)-1 {
		t.Fatalf("active = %d, want last row %d", a.commandActive, len(rows)-1)
	}
}
