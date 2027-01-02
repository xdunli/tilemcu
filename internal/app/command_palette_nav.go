package app

import "strings"

type commandPaletteRow struct {
	command bool
	cmd     QuickCommand
	insert  QuickInsertEntry
	section string
}

// commandPaletteRows builds the single flat, ordered result list used by both
// rendering and keyboard navigation. Keeping one source of truth guarantees
// that Enter always executes the highlighted row.
func (a *App) commandPaletteRows(query string) []commandPaletteRow {
	q := strings.ToLower(strings.TrimSpace(query))
	rows := make([]commandPaletteRow, 0, 48)
	if a.commandInsertOnly {
		if q == "" {
			return rows
		}
		for _, e := range a.quickInsertEntries(q) {
			rows = append(rows, commandPaletteRow{insert: e, section: "insert"})
			if len(rows) >= 60 {
				break
			}
		}
		return rows
	}
	const maxCommandRows = 50
	templateRows := make([]commandPaletteRow, 0, 12)
	for _, cmd := range a.quickCommandList() {
		hay := strings.ToLower(cmd.Title + " " + cmd.Hint + " " + T(cmd.Title) + " " + T(cmd.Hint) + " " + cmd.ID)
		if q != "" && !searchTextMatchesQuery(hay, q) {
			continue
		}
		// Template creation is ranked after concrete block insertion so typing
		// a block name such as "OLED" still inserts that block on Enter.
		if strings.HasPrefix(cmd.ID, "template:") && q != "" {
			if len(templateRows) < 15 {
				templateRows = append(templateRows, commandPaletteRow{command: true, cmd: cmd, section: "template"})
			}
			continue
		}
		rows = append(rows, commandPaletteRow{command: true, cmd: cmd})
		if len(rows) >= maxCommandRows {
			break
		}
	}
	if q != "" {
		const maxInsertRows = 30
		added := 0
		for _, e := range a.quickInsertEntries(q) {
			if added >= maxInsertRows {
				break
			}
			rows = append(rows, commandPaletteRow{insert: e, section: "insert"})
			added++
		}
	}
	rows = append(rows, templateRows...)
	return rows
}

func (a *App) commandPaletteActiveIndex(rowCount int) int {
	if rowCount <= 0 {
		return 0
	}
	if a.commandActive < 0 {
		a.commandActive = 0
	}
	if a.commandActive >= rowCount {
		a.commandActive = rowCount - 1
	}
	return a.commandActive
}

func (a *App) moveCommandPaletteActive(delta int, rowCount int) {
	if rowCount <= 0 {
		a.commandActive = 0
		return
	}
	idx := a.commandPaletteActiveIndex(rowCount)
	idx += delta
	if idx < 0 {
		idx = 0
	}
	if idx >= rowCount {
		idx = rowCount - 1
	}
	a.commandActive = idx
	// Keep the active row comfortably inside the scroll view. Each row is
	// about 50 px including the gap.
	const rowPitch = float32(50)
	target := float32(idx)*rowPitch - 140
	if target < 0 {
		target = 0
	}
	a.commandScroll.Y = target
}

func (a *App) runCommandPaletteRow(row commandPaletteRow) bool {
	if row.command {
		return a.runQuickCommand(row.cmd.ID)
	}
	if row.insert.Type == "" && row.insert.SnippetID == "" {
		return false
	}
	a.insertQuickEntry(row.insert, a.commandInsertOnly && a.commandInsertUsePos, a.commandInsertWX, a.commandInsertWY)
	return true
}

func (a *App) runCommandPaletteRowAt(idx int) bool {
	rows := a.commandPaletteRows(a.commandQuery)
	if len(rows) == 0 {
		return false
	}
	if idx < 0 || idx >= len(rows) {
		idx = a.commandPaletteActiveIndex(len(rows))
	}
	if idx >= len(rows) {
		idx = len(rows) - 1
	}
	return a.runCommandPaletteRow(rows[idx])
}
