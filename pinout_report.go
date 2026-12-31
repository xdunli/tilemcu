package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// PinoutRow is one occupied pin in the generated wiring checklist.
type PinoutRow struct {
	Pin           string   `json:"pin"`
	Purpose       string   `json:"purpose"`
	Signals       []string `json:"signals,omitempty"`
	Category      string   `json:"category"`
	CategoryLabel string   `json:"categoryLabel"`
	Blocks        []string `json:"blocks,omitempty"`
	Routines      []string `json:"routines,omitempty"`
	Conflict      bool     `json:"conflict"`
	UsageCount    int      `json:"usageCount"`
}

// PinoutReport summarizes how the current project uses the chip's signal pins.
// It is used by the desktop pinout dialog (copy checklist) and by the
// `tilemcu pinout` CLI command (Markdown / CSV / JSON).
type PinoutReport struct {
	ProjectName   string      `json:"projectName"`
	Chip          string      `json:"chip"`
	ChipCore      string      `json:"chipCore,omitempty"`
	ChipPackage   string      `json:"chipPackage,omitempty"`
	TotalPinCount int         `json:"totalPinCount"`
	UsedPinCount  int         `json:"usedPinCount"`
	ConflictCount int         `json:"conflictCount"`
	Rows          []PinoutRow `json:"rows"`
}

type pinoutAgg struct {
	pin    string
	uses   []PinUse
	seen   map[string]bool
	blocks map[string]*Block
}

func pinoutConfigBlock(b *Block) bool {
	if b == nil {
		return false
	}
	switch b.Type {
	case "component.init", "module.init", "uart.init", "i2c.init", "spi.init", "gpio.init",
		"pwm.output", "exti.attach", "power.lowpower", "wave.start", "oled.init":
		return true
	}
	return false
}

func pinoutCategoryLabel(cat string) string {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "component":
		return "元器件"
	case "module":
		return "模块"
	case "uart":
		return "UART"
	case "i2c":
		return "I2C"
	case "spi":
		return "SPI"
	case "gpio":
		return "GPIO"
	case "pwm":
		return "PWM"
	case "exti":
		return "中断"
	case "":
		return "未分类"
	default:
		return cat
	}
}

func pinoutUsagesConflict(list []PinUse) bool {
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			a, b := list[i], list[j]
			if a.Category == "gpio" && b.Category == "gpio" {
				continue
			}
			// 同一 I2C / SPI 总线上的多个器件共享 SCL/SDA、SCK/MOSI/MISO 属于正常复用。
			if (a.Category == "i2c" && b.Category == "i2c") || (a.Category == "spi" && b.Category == "spi") {
				continue
			}
			if a.BlockID == b.BlockID && a.Field == b.Field {
				continue
			}
			return true
		}
	}
	return false
}

func pinoutNaturalLess(a, b string) bool {
	a, b = strings.ToUpper(strings.TrimSpace(a)), strings.ToUpper(strings.TrimSpace(b))
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		if ca >= '0' && ca <= '9' && cb >= '0' && cb <= '9' {
			ja, jb := ia, ib
			for ja < len(a) && a[ja] >= '0' && a[ja] <= '9' {
				ja++
			}
			for jb < len(b) && b[jb] >= '0' && b[jb] <= '9' {
				jb++
			}
			na, _ := strconv.Atoi(a[ia:ja])
			nb, _ := strconv.Atoi(b[ib:jb])
			if na != nb {
				return na < nb
			}
			ia, ib = ja, jb
			continue
		}
		if ca != cb {
			return ca < cb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

func pinoutJoinUnique(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// BuildPinoutReport compiles a wiring checklist from the project's pin usage.
func BuildPinoutReport(p *Project) PinoutReport {
	report := PinoutReport{ProjectName: "", Chip: ""}
	if p == nil {
		return report
	}
	report.ProjectName = strings.TrimSpace(p.Name)
	report.Chip = strings.TrimSpace(p.Chip)
	chip := ChipByName(report.Chip)
	order := map[string]int{}
	if chip != nil {
		report.ChipCore = chip.Core
		report.ChipPackage = chip.Package
		report.TotalPinCount = len(chip.Pins)
		for i, pin := range chip.Pins {
			order[strings.ToUpper(strings.TrimSpace(pin))] = i
		}
	}

	groups := map[string]*pinoutAgg{}
	orderPins := []string{}
	routineByID := map[string]*Routine{}
	for _, r := range p.Routines {
		if r != nil {
			routineByID[r.ID] = r
		}
	}
	for _, u := range collectPinUses(p) {
		pin := strings.ToUpper(strings.TrimSpace(u.Pin))
		if pin == "" || pin == "-" {
			continue
		}
		g := groups[pin]
		if g == nil {
			g = &pinoutAgg{pin: pin, seen: map[string]bool{}, blocks: map[string]*Block{}}
			groups[pin] = g
			orderPins = append(orderPins, pin)
		}
		key := u.BlockID + "|" + u.Field + "|" + u.Role + "|" + u.Category
		if g.seen[key] {
			continue
		}
		g.seen[key] = true
		g.uses = append(g.uses, u)
		if r := routineByID[u.RoutineID]; r != nil {
			if b := r.BlockByID(u.BlockID); b != nil {
				g.blocks[b.ID] = b
			}
		}
	}

	sort.SliceStable(orderPins, func(i, j int) bool {
		a, b := orderPins[i], orderPins[j]
		ia, oka := order[a]
		ib, okb := order[b]
		if oka && okb {
			return ia < ib
		}
		if oka != okb {
			return oka
		}
		return pinoutNaturalLess(a, b)
	})

	rows := make([]PinoutRow, 0, len(orderPins))
	conflicts := 0
	for _, pin := range orderPins {
		g := groups[pin]
		uses := g.uses
		row := PinoutRow{Pin: pin, UsageCount: len(uses)}
		configLabels := []string{}
		configRoles := []string{}
		allLabels := []string{}
		allRoles := []string{}
		routines := []string{}
		cat := ""
		for _, u := range uses {
			allLabels = append(allLabels, u.BlockLabel)
			allRoles = append(allRoles, u.Role)
			routines = append(routines, u.RoutineName)
			b := g.blocks[u.BlockID]
			if pinoutConfigBlock(b) {
				configLabels = append(configLabels, u.BlockLabel)
				configRoles = append(configRoles, u.Role)
				if cat == "" {
					cat = u.Category
				}
			}
			if cat == "" {
				cat = u.Category
			}
		}
		labels := pinoutJoinUnique(configLabels)
		if len(labels) == 0 {
			labels = pinoutJoinUnique(allLabels)
		}
		roles := pinoutJoinUnique(configRoles)
		if len(roles) == 0 {
			roles = pinoutJoinUnique(allRoles)
		}
		row.Purpose = strings.Join(labels, " / ")
		row.Signals = roles
		row.Category = strings.ToLower(strings.TrimSpace(cat))
		row.CategoryLabel = pinoutCategoryLabel(cat)
		row.Blocks = pinoutJoinUnique(allLabels)
		row.Routines = pinoutJoinUnique(routines)
		row.Conflict = pinoutUsagesConflict(uses)
		if row.Conflict {
			conflicts++
		}
		rows = append(rows, row)
	}
	report.Rows = rows
	report.UsedPinCount = len(rows)
	report.ConflictCount = conflicts
	return report
}

func pinoutMarkdownCell(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", " "), "\n", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.TrimSpace(s)
}

// FormatPinoutMarkdown renders a compact wiring checklist suitable for chat,
// documentation and pasting into a project README.
func FormatPinoutMarkdown(report PinoutReport) string {
	var b strings.Builder
	name := strings.TrimSpace(report.ProjectName)
	if name == "" {
		name = "未命名工程"
	}
	fmt.Fprintf(&b, "# %s · 接线清单\n\n", name)
	chip := strings.TrimSpace(report.Chip)
	if chip == "" {
		chip = "未指定芯片"
	}
	chipDetail := []string{}
	if strings.TrimSpace(report.ChipCore) != "" {
		chipDetail = append(chipDetail, report.ChipCore)
	}
	if strings.TrimSpace(report.ChipPackage) != "" {
		chipDetail = append(chipDetail, report.ChipPackage)
	}
	if len(chipDetail) > 0 {
		fmt.Fprintf(&b, "- 芯片：%s（%s）\n", chip, strings.Join(chipDetail, " / "))
	} else {
		fmt.Fprintf(&b, "- 芯片：%s\n", chip)
	}
	if report.TotalPinCount > 0 {
		fmt.Fprintf(&b, "- 已用引脚：%d / %d\n", report.UsedPinCount, report.TotalPinCount)
	} else {
		fmt.Fprintf(&b, "- 已用引脚：%d\n", report.UsedPinCount)
	}
	if report.ConflictCount > 0 {
		fmt.Fprintf(&b, "- 引脚冲突：%d（请先打开引脚图修复冲突）\n", report.ConflictCount)
	} else {
		b.WriteString("- 引脚冲突：0\n")
	}
	b.WriteString("\n> 仅统计信号引脚；VCC / GND 等电源引脚请按各模块规格连接。\n\n")
	if len(report.Rows) == 0 {
		b.WriteString("_当前工程尚未占用任何引脚。_\n")
		return b.String()
	}
	b.WriteString("| 引脚 | 用途 | 信号/角色 | 类型 | 子程序 | 状态 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, row := range report.Rows {
		status := "正常"
		if row.Conflict {
			status = "⚠ 冲突"
		}
		signals := strings.Join(row.Signals, " / ")
		routines := strings.Join(row.Routines, "、")
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
			pinoutMarkdownCell(row.Pin),
			pinoutMarkdownCell(row.Purpose),
			pinoutMarkdownCell(signals),
			pinoutMarkdownCell(row.CategoryLabel),
			pinoutMarkdownCell(routines),
			status,
		)
	}
	return b.String()
}

// BuildPinoutMarkdown is the convenience entry point used by the GUI copy
// action and tests.
func BuildPinoutMarkdown(p *Project) string {
	return FormatPinoutMarkdown(BuildPinoutReport(p))
}

// FormatPinoutCSV renders the wiring checklist as UTF-8 BOM CSV for Excel.
func FormatPinoutCSV(report PinoutReport) string {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	_ = w.Write([]string{"引脚", "用途", "信号/角色", "类型", "子程序", "状态", "关联积木"})
	for _, row := range report.Rows {
		status := "正常"
		if row.Conflict {
			status = "冲突"
		}
		_ = w.Write([]string{
			row.Pin,
			row.Purpose,
			strings.Join(row.Signals, " / "),
			row.CategoryLabel,
			strings.Join(row.Routines, "；"),
			status,
			strings.Join(row.Blocks, "；"),
		})
	}
	w.Flush()
	return buf.String()
}
