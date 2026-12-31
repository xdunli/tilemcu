package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Project-wide pin productivity tools: bulk pin remapping, safe pin-conflict
// auto-repair, wiring-list export, and one-shot project tidying.

type PinRemapChange struct {
	Routine   string `json:"routine"`
	RoutineID string `json:"routineId,omitempty"`
	Block     string `json:"block"`
	BlockID   string `json:"blockId,omitempty"`
	Field     string `json:"field"`
	Before    string `json:"before"`
	After     string `json:"after"`
}

type PinRemapResult struct {
	From         string           `json:"from"`
	To           string           `json:"to"`
	Changes      int              `json:"changes"`
	Affected     []PinRemapChange `json:"affected"`
	ErrorsBefore int              `json:"errorsBefore"`
	ErrorsAfter  int              `json:"errorsAfter"`
	IssuesAfter  []string         `json:"issuesAfter,omitempty"`
}

func isPinParamField(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	switch k {
	case "pin", "pin2", "pin3", "pin4", "scl", "sda", "tx", "rx", "sck", "mosi", "miso",
		"cs", "csn", "irq", "rst", "rst_n", "wake", "wake_pin", "busy", "dc", "ce",
		"dio1", "dio2", "dio3", "pins", "pin_list", "sda_pin", "scl_pin":
		return true
	}
	return strings.Contains(k, "pin")
}

// replacePinToken replaces one pin token inside a parameter value or label.
// Exact values are replaced directly; mixed strings such as "I2C1 PB6/PB7"
// replace only whole pin tokens so PB6 never corrupts PB60 or similar names.
func replacePinToken(value, from, to string) (string, bool) {
	from = pinNorm(from)
	to = pinNorm(to)
	if from == "" || to == "" {
		return value, false
	}
	if pinNorm(value) == from {
		return to, true
	}
	re, err := regexp.Compile(`(?i)(^|[^A-Za-z0-9])` + regexp.QuoteMeta(from) + `([^A-Za-z0-9]|$)`)
	if err != nil {
		return value, false
	}
	if !re.MatchString(value) {
		return value, false
	}
	return re.ReplaceAllString(value, "${1}"+to+"${2}"), true
}

func projectErrorMessages(issues []Issue) []string {
	msgs := []string{}
	seen := map[string]bool{}
	for _, issue := range issues {
		if strings.ToLower(strings.TrimSpace(issue.Severity)) != "error" {
			continue
		}
		if !seen[issue.Message] {
			seen[issue.Message] = true
			msgs = append(msgs, issue.Message)
		}
	}
	return msgs
}

func countProjectErrors(issues []Issue) int {
	n := 0
	for _, issue := range issues {
		if strings.ToLower(strings.TrimSpace(issue.Severity)) == "error" {
			n++
		}
	}
	return n
}

// RemapPinInProject replaces every reference to from with to across all
// component, bus, module and GPIO blocks. It validates that both pins exist on
// the active chip and refuses to map onto debug/oscillator system pins.
func RemapPinInProject(p *Project, from, to string) (PinRemapResult, error) {
	res := PinRemapResult{Affected: []PinRemapChange{}}
	if p == nil {
		return res, fmt.Errorf("工程为空")
	}
	fromN, toN := pinNorm(from), pinNorm(to)
	res.From, res.To = fromN, toN
	if fromN == "" || toN == "" {
		return res, fmt.Errorf("源引脚和目标引脚都不能为空")
	}
	if fromN == toN {
		return res, fmt.Errorf("源引脚与目标引脚相同：%s", fromN)
	}
	chip := ChipByName(p.Chip)
	if chip == nil {
		return res, fmt.Errorf("无法识别当前芯片：%s", p.Chip)
	}
	if !chip.HasPin(fromN) {
		return res, fmt.Errorf("当前芯片 %s 没有引脚 %s", chip.Name, fromN)
	}
	if !chip.HasPin(toN) {
		return res, fmt.Errorf("当前芯片 %s 没有引脚 %s", chip.Name, toN)
	}
	if chip.KindOfPin(toN) == "system" {
		return res, fmt.Errorf("%s 是系统/晶振/调试引脚，不能作为普通引脚迁移目标", toN)
	}
	res.ErrorsBefore = countProjectErrors(ValidateProject(p))

	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil {
				continue
			}
			blockLabel := BlockLabel(b, p)
			if b.Label != "" {
				blockLabel = b.Label
			}
			if b.Params == nil {
				continue
			}
			keys := make([]string, 0, len(b.Params))
			for k := range b.Params {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			blockChanged := false
			for _, k := range keys {
				if !isPinParamField(k) {
					continue
				}
				oldVal := b.Params[k]
				next, ok := replacePinToken(oldVal, fromN, toN)
				if !ok || next == oldVal {
					continue
				}
				b.Params[k] = next
				blockChanged = true
				res.Changes++
				res.Affected = append(res.Affected, PinRemapChange{
					Routine: r.Name, RoutineID: r.ID, Block: blockLabel, BlockID: b.ID,
					Field: k, Before: oldVal, After: next,
				})
			}
			if blockChanged && strings.TrimSpace(b.Label) != "" {
				if next, ok := replacePinToken(b.Label, fromN, toN); ok {
					b.Label = next
				}
			}
		}
	}

	issuesAfter := ValidateProject(p)
	res.ErrorsAfter = countProjectErrors(issuesAfter)
	res.IssuesAfter = projectErrorMessages(issuesAfter)
	return res, nil
}

type PinFixApplied struct {
	Issue     string `json:"issue"`
	Action    string `json:"action"`
	Routine   string `json:"routine,omitempty"`
	RoutineID string `json:"routineId,omitempty"`
	Block     string `json:"block,omitempty"`
	BlockID   string `json:"blockId,omitempty"`
	Field     string `json:"field,omitempty"`
	Before    string `json:"before,omitempty"`
	After     string `json:"after,omitempty"`
}

// AutoFixPinConflicts repeatedly applies the non-destructive pin-move fixes
// already suggested by ValidateProject until no pin conflict can be moved to a
// free pin. It never deletes blocks.
func AutoFixPinConflicts(p *Project) ([]PinFixApplied, int) {
	applied := []PinFixApplied{}
	if p == nil {
		return applied, 0
	}
	blocked := map[string]bool{}
	chip := ChipByName(p.Chip)
	for iter := 0; iter < 256; iter++ {
		issues := ValidateProject(p)
		progress := false
		for _, issue := range issues {
			if strings.ToLower(strings.TrimSpace(issue.Severity)) != "error" {
				continue
			}
			if !strings.HasPrefix(issue.Message, "引脚 ") {
				continue
			}
			for _, fx := range issue.Fixes {
				if fx.Delete || strings.TrimSpace(fx.ParamKey) == "" || strings.TrimSpace(fx.NewValue) == "" {
					continue
				}
				key := issue.Message + "|" + fx.RoutineID + "|" + fx.BlockID + "|" + fx.ParamKey + "|" + fx.NewValue
				if blocked[key] {
					continue
				}
				r, b, _ := p.FindBlock(fx.BlockID)
				if r == nil || b == nil {
					blocked[key] = true
					continue
				}
				if b.Params == nil {
					b.Params = map[string]string{}
				}
				before := b.Params[fx.ParamKey]
				if pinNorm(before) == pinNorm(fx.NewValue) {
					blocked[key] = true
					continue
				}
				blockLabel := BlockLabel(b, p)
				if b.Label != "" {
					blockLabel = b.Label
				}
				b.Params[fx.ParamKey] = fx.NewValue
				if isPinParamField(fx.ParamKey) {
					if next, ok := replacePinToken(b.Label, before, fx.NewValue); ok {
						b.Label = next
					}
					// Also update multi-pin parameters (e.g. PB6/PB7) stored in labels.
					if next, ok := replacePinToken(blockLabel, before, fx.NewValue); ok && strings.TrimSpace(b.Label) == "" {
						b.Label = next
					}
				}
				NormalizeBlockParams(b, chip, p, r)
				applied = append(applied, PinFixApplied{
					Issue: issue.Message, Action: fx.Label, Routine: r.Name, RoutineID: r.ID,
					Block: blockLabel, BlockID: b.ID, Field: fx.ParamKey, Before: before, After: fx.NewValue,
				})
				progress = true
				break
			}
			if progress {
				break
			}
		}
		if !progress {
			break
		}
	}
	remaining := 0
	for _, issue := range ValidateProject(p) {
		if strings.ToLower(strings.TrimSpace(issue.Severity)) == "error" {
			remaining++
		}
	}
	return applied, remaining
}

type TidyResult struct {
	PinFixes        []PinFixApplied `json:"pinFixes"`
	LayoutRoutines  []string        `json:"layoutRoutines"`
	StructuralFixes int             `json:"structuralFixes"`
	RemainingErrors int             `json:"remainingErrors"`
	RemainingIssues int             `json:"remainingIssues"`
}

// TidyProject combines safe project-health fixes, pin-conflict fixes and
// full-project canvas layout.
func TidyProject(p *Project, fixPins, layout bool) TidyResult {
	res := TidyResult{PinFixes: []PinFixApplied{}, LayoutRoutines: []string{}}
	if p == nil {
		return res
	}
	if fixPins {
		health := AutoFixProjectHealth(p)
		res.PinFixes = health.PinFixes
		res.StructuralFixes = health.StructuralFixes
		res.RemainingErrors = health.RemainingErrors
		res.RemainingIssues = health.RemainingIssues
	} else {
		issues := AuditProject(p)
		res.RemainingErrors = countProjectErrors(issues)
		res.RemainingIssues = len(issues)
	}
	if layout {
		for _, r := range p.Routines {
			if r == nil {
				continue
			}
			p.AutoLayout(r)
			res.LayoutRoutines = append(res.LayoutRoutines, r.Name)
		}
	}
	return res
}

type PinMapRow struct {
	Pin       string `json:"pin"`
	Category  string `json:"category"`
	Role      string `json:"role"`
	Routine   string `json:"routine"`
	Block     string `json:"block"`
	Exclusive bool   `json:"exclusive"`
}

// ProjectPinMapRows returns every physical pin usage sorted by port and pin
// number, suitable for wiring sheets and CLI JSON output.
func ProjectPinMapRows(p *Project) []PinMapRow {
	rows := []PinMapRow{}
	if p == nil {
		return rows
	}
	for _, u := range collectPinUses(p) {
		rows = append(rows, PinMapRow{
			Pin: u.Pin, Category: u.Category, Role: u.Role,
			Routine: u.RoutineName, Block: u.BlockLabel, Exclusive: u.Category != "gpio",
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		pi, ni, si := pinPortLine(rows[i].Pin)
		pj, nj, sj := pinPortLine(rows[j].Pin)
		if pi != pj {
			return pi < pj
		}
		if ni != nj {
			return ni < nj
		}
		if si != sj {
			return si < sj
		}
		if rows[i].Pin != rows[j].Pin {
			return rows[i].Pin < rows[j].Pin
		}
		if rows[i].Role != rows[j].Role {
			return rows[i].Role < rows[j].Role
		}
		if rows[i].Routine != rows[j].Routine {
			return rows[i].Routine < rows[j].Routine
		}
		return rows[i].Block < rows[j].Block
	})
	return rows
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.TrimSpace(s)
}

// PinMapMarkdown renders a copy-ready Markdown wiring table for the project.
func PinMapMarkdown(p *Project) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	title := strings.TrimSpace(p.Name)
	if title == "" {
		title = "未命名工程"
	}
	fmt.Fprintf(&b, "# %s 引脚接线清单\n\n", title)
	if chip := ChipByName(p.Chip); chip != nil {
		fmt.Fprintf(&b, "- 芯片：%s\n", chip.Name)
	} else if strings.TrimSpace(p.Chip) != "" {
		fmt.Fprintf(&b, "- 芯片：%s\n", p.Chip)
	}
	rows := ProjectPinMapRows(p)
	fmt.Fprintf(&b, "- 引脚占用：%d 处\n\n", len(rows))
	if len(rows) == 0 {
		b.WriteString("_当前工程没有引脚占用。_\n")
		return b.String()
	}
	b.WriteString("| 引脚 | 占用类型 | 模块 / 信号 | 画布 · 积木 |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	for _, r := range rows {
		kind := "GPIO（可共享）"
		if r.Exclusive {
			kind = "外设（独占）"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s · %s |\n",
			mdCell(r.Pin), kind, mdCell(r.Role), mdCell(r.Routine), mdCell(r.Block))
	}
	return b.String()
}

// PinMapCSV renders the pin map as UTF-8 CSV for spreadsheets and documents.
func PinMapCSV(p *Project) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"引脚", "占用类型", "模块/信号", "画布", "积木"})
	for _, r := range ProjectPinMapRows(p) {
		kind := "GPIO"
		if r.Exclusive {
			kind = "外设"
		}
		_ = w.Write([]string{r.Pin, kind, r.Role, r.Routine, r.Block})
	}
	w.Flush()
	return buf.String()
}
