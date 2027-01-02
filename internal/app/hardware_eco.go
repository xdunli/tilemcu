package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// HardwareECOPlan is a deterministic preflight for a chip change ("改版换型").
// It never mutates the caller's project: PlanHardwareECO works on a deep copy
// and returns the planned result plus a human-readable/JSON report generator.
type HardwareECOPlan struct {
	ProjectName  string                `json:"projectName"`
	SourceChip   string                `json:"sourceChip"`
	TargetChip   string                `json:"targetChip"`
	Compatible   bool                  `json:"compatible"`
	Summary      string                `json:"summary"`
	Changes      []HardwareECOChange   `json:"changes"`
	Warnings     []string              `json:"warnings,omitempty"`
	Resources    []HardwareECOResource `json:"resources,omitempty"`
	Checklist    []string              `json:"checklist,omitempty"`
	BeforeErrors int                   `json:"beforeErrors"`
	AfterErrors  int                   `json:"afterErrors"`
	BeforeScore  int                   `json:"beforeScore"`
	AfterScore   int                   `json:"afterScore"`
	BeforeReview HardwareReviewSummary `json:"beforeReview"`
	AfterReview  HardwareReviewSummary `json:"afterReview"`
}

type HardwareECOChange struct {
	Kind      string `json:"kind"` // chip / pin / bus / auto_fix / warning
	RoutineID string `json:"routineId,omitempty"`
	Routine   string `json:"routine,omitempty"`
	BlockID   string `json:"blockId,omitempty"`
	Block     string `json:"block,omitempty"`
	Field     string `json:"field,omitempty"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type HardwareECOResource struct {
	Resource string `json:"resource"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Status   string `json:"status"` // improved / reduced / same
}

type ECOTargetSuggestion struct {
	Name   string `json:"name"`
	Vendor string `json:"vendor"`
	Family string `json:"family"`
	Reason string `json:"reason"`
}

// PlanHardwareECO builds a preview of changing p to targetName. It keeps every
// pin that exists on the target chip, migrates absent pins to free target pins,
// remaps bus instances by ordinal, and preserves all unrelated parameters,
// labels, layout and business code.
func PlanHardwareECO(p *Project, targetName string) (*HardwareECOPlan, *Project, error) {
	if p == nil {
		return nil, nil, fmt.Errorf("工程为空")
	}
	targetName = strings.TrimSpace(targetName)
	if targetName == "" {
		return nil, nil, fmt.Errorf("请填写目标芯片型号")
	}
	tgt := ChipByName(targetName)
	if tgt == nil {
		return nil, nil, fmt.Errorf("未找到目标芯片 %s", targetName)
	}
	if len(tgt.Pins) == 0 {
		return nil, nil, fmt.Errorf("目标芯片 %s 缺少引脚数据，无法安全迁移", tgt.Name)
	}
	if strings.EqualFold(strings.TrimSpace(p.Chip), tgt.Name) {
		return nil, nil, fmt.Errorf("当前工程已经使用 %s", tgt.Name)
	}
	if strings.EqualFold(strings.TrimSpace(tgt.SupportStatus), "unsupported") {
		return nil, nil, fmt.Errorf("目标芯片 %s 为仅选型/未支持状态，不能直接换型", tgt.Name)
	}
	src := ChipByName(p.Chip)
	if src == nil {
		src = &ChipSpec{Name: p.Chip}
	}

	plan := &HardwareECOPlan{
		ProjectName: p.Name,
		SourceChip:  p.Chip,
		TargetChip:  tgt.Name,
		Compatible:  true,
	}
	beforeReview := BuildHardwareReview(p, DefaultHardwareReviewOptions())
	plan.BeforeReview = beforeReview.Summary
	plan.BeforeScore = beforeReview.Summary.Score
	plan.BeforeErrors = countProjectErrors(ValidateProject(p))

	updated := p.DeepCopy()
	updated.Chip = tgt.Name
	plan.Changes = append(plan.Changes, HardwareECOChange{
		Kind: "chip", From: p.Chip, To: tgt.Name, Reason: "替换主控型号，保留全部积木、布局和业务代码",
	})

	plan.Resources = ecoResourceDiffs(src, tgt)
	for _, r := range plan.Resources {
		if r.Status == "reduced" {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s 从 %s 降为 %s，请确认固件容量与驱动资源余量", r.Resource, r.Before, r.After))
		}
	}
	if len(src.UART) > len(tgt.UART) || len(src.I2C) > len(tgt.I2C) || len(src.SPI) > len(tgt.SPI) {
		plan.Warnings = append(plan.Warnings, "目标芯片外设实例数量少于源芯片，超出的实例会按序号回绕复用，请闭验总线共享冲突")
	}

	used := map[string]bool{}
	for _, r := range updated.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled {
				continue
			}
			for k, v := range b.Params {
				if !isPinParamField(k) {
					continue
				}
				for _, pin := range tgt.Pins {
					if ecoValueHasPin(v, pin) {
						used[pinNorm(pin)] = true
					}
				}
			}
		}
	}
	for _, c := range tgt.Pins {
		// Reserve system / flash / debug pins so new assignments never pick them.
		if ecoPinReserved(tgt, c) {
			used[pinNorm(c)] = true
		}
	}

	pinMap := map[string]string{}
	busMap := map[string]string{}

	for _, r := range updated.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Disabled {
				continue
			}
			label := BlockLabel(b, updated)
			for k, v := range b.Params {
				orig := v
				cur := v
				if isPinParamField(k) {
					for _, sp := range src.Pins {
						if !ecoValueHasPin(cur, sp) {
							continue
						}
						if tgt.HasPin(sp) {
							used[pinNorm(sp)] = true
							continue
						}
						alt, ok := pinMap[pinNorm(sp)]
						if !ok {
							alt = pickReviewFreePin(tgt, k, used)
							if alt == "" {
								plan.Compatible = false
								plan.Warnings = append(plan.Warnings, fmt.Sprintf("目标芯片 %s 没有空闲引脚可迁移源引脚 %s", tgt.Name, sp))
								continue
							}
							pinMap[pinNorm(sp)] = alt
							used[pinNorm(alt)] = true
						}
						if next, ok := replacePinToken(cur, sp, alt); ok {
							cur = next
							plan.Changes = append(plan.Changes, HardwareECOChange{
								Kind: "pin", RoutineID: r.ID, Routine: r.Name, BlockID: b.ID, Block: label,
								Field: k, From: sp, To: alt,
								Reason: fmt.Sprintf("%s 不具备 %s，自动迁移到目标芯片空闲引脚", tgt.Name, sp),
							})
						}
					}
				}
				if strings.EqualFold(strings.TrimSpace(k), "bus") {
					if mapped, changed, ok := ecoMapBus(src, tgt, cur, busMap); changed {
						cur = mapped
						plan.Changes = append(plan.Changes, HardwareECOChange{
							Kind: "bus", RoutineID: r.ID, Routine: r.Name, BlockID: b.ID, Block: label,
							Field: k, From: orig, To: mapped,
							Reason: "按外设序号映射到目标芯片可用实例",
						})
					} else if !ok {
						plan.Compatible = false
						plan.Warnings = append(plan.Warnings, fmt.Sprintf("目标芯片没有与 %s 对应的总线实例", orig))
					}
				}
				if cur != orig {
					if b.Params == nil {
						b.Params = map[string]string{}
					}
					b.Params[k] = cur
				}
			}
			// Keep block labels in sync for concrete pin tokens that moved.
			for oldNorm, alt := range pinMap {
				if next, ok := replacePinToken(b.Label, oldNorm, alt); ok {
					b.Label = next
				}
			}
			// Bus label refresh for simple "I2C · I2C1" style labels.
			for oldBus, newBus := range busMap {
				if strings.TrimSpace(b.Label) != "" && strings.Contains(strings.ToUpper(b.Label), strings.ToUpper(oldBus)) {
					b.Label = ecoReplaceBusText(b.Label, oldBus, newBus)
				}
			}
		}
	}

	if plan.Compatible {
		if fixed, before := AutoFixPinConflicts(updated); before > 0 {
			for _, fx := range fixed {
				plan.Changes = append(plan.Changes, HardwareECOChange{
					Kind: "auto_fix", RoutineID: fx.RoutineID, Routine: fx.Routine, BlockID: fx.BlockID, Block: fx.Block,
					Field: fx.Field, From: fx.Before, To: fx.After, Reason: "换型后复验发现引脚冲突并自动迁移",
				})
			}
		}
		afterIssues := ValidateProject(updated)
		plan.AfterErrors = countProjectErrors(afterIssues)
		afterReview := BuildHardwareReview(updated, DefaultHardwareReviewOptions())
		plan.AfterReview = afterReview.Summary
		plan.AfterScore = afterReview.Summary.Score
		for _, iss := range afterIssues {
			if strings.EqualFold(strings.TrimSpace(iss.Severity), "error") {
				plan.Warnings = append(plan.Warnings, "换型后仍有校验错误："+iss.Message)
			}
		}
		plan.Checklist = ecoChecklist(plan, src, tgt)
		plan.Summary = fmt.Sprintf("换型预检通过：%s → %s，自动调整 %d 项，校验错误 %d → %d，安全评分 %d → %d。",
			src.Name, tgt.Name, len(plan.Changes)-1, plan.BeforeErrors, plan.AfterErrors, plan.BeforeScore, plan.AfterScore)
	} else {
		plan.AfterErrors = plan.BeforeErrors
		plan.AfterScore = plan.BeforeScore
		plan.AfterReview = plan.BeforeReview
		plan.Summary = fmt.Sprintf("换型预检未通过：%s → %s 存在无法自动迁移的引脚或外设，请更换目标芯片或先手动调整。", src.Name, tgt.Name)
	}
	return plan, updated, nil
}

// ApplyHardwareECO re-plans against the current project and, only when the
// plan is compatible, replaces *p with the migrated project.
func ApplyHardwareECO(p *Project, targetName string) (*HardwareECOPlan, error) {
	plan, next, err := PlanHardwareECO(p, targetName)
	if err != nil {
		return nil, err
	}
	if !plan.Compatible {
		return plan, fmt.Errorf("换型预检未通过：%s", plan.Summary)
	}
	*p = *next
	return plan, nil
}

// SuggestHardwareECOTargets lists nearby, migration-friendly curated chips.
func SuggestHardwareECOTargets(p *Project) []ECOTargetSuggestion {
	if p == nil {
		return nil
	}
	src := ChipByName(p.Chip)
	if src == nil {
		return nil
	}
	out := []ECOTargetSuggestion{}
	for _, c := range ListChips() {
		if c == nil || len(c.Pins) == 0 || strings.EqualFold(c.Name, p.Chip) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(c.SupportStatus), "unsupported") {
			continue
		}
		reason := ecoSuggestionReason(src, c)
		out = append(out, ECOTargetSuggestion{Name: c.Name, Vendor: c.Vendor, Family: c.Family, Reason: reason})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return ecoSuggestionScore(src, ChipByName(out[i].Name)) > ecoSuggestionScore(src, ChipByName(out[j].Name))
	})
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func ecoSuggestionReason(src, c *ChipSpec) string {
	parts := []string{}
	if c.Vendor == src.Vendor {
		parts = append(parts, "同厂")
	}
	if c.Core != "" {
		parts = append(parts, c.Core)
	}
	if c.FlashKB >= src.FlashKB && c.RAMKB >= src.RAMKB && src.FlashKB > 0 {
		parts = append(parts, "容量不降级")
	}
	if len(parts) == 0 {
		parts = append(parts, "可迁移候选")
	}
	return strings.Join(parts, " · ")
}

func ecoSuggestionScore(src, c *ChipSpec) int {
	if c == nil {
		return -1000
	}
	score := 0
	if c.Vendor == src.Vendor {
		score += 100
	}
	if c.Core == src.Core {
		score += 50
	}
	if c.HasRadio == src.HasRadio {
		score += 20
	}
	if c.FlashKB >= src.FlashKB {
		score += 20
	} else {
		score -= 40
	}
	if c.RAMKB >= src.RAMKB {
		score += 20
	}
	score -= ecoAbsInt(len(c.Pins) - len(src.Pins))
	return score
}

func ecoAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func ecoResourceDiffs(src, tgt *ChipSpec) []HardwareECOResource {
	if src == nil || tgt == nil {
		return nil
	}
	intDiff := func(name string, a, b int, unit string) HardwareECOResource {
		st := "same"
		if b > a {
			st = "improved"
		} else if b < a {
			st = "reduced"
		}
		return HardwareECOResource{Resource: name, Before: fmt.Sprintf("%d%s", a, unit), After: fmt.Sprintf("%d%s", b, unit), Status: st}
	}
	out := []HardwareECOResource{
		intDiff("GPIO 可用引脚", len(src.Pins), len(tgt.Pins), " 个"),
		intDiff("Flash", src.FlashKB, tgt.FlashKB, " KB"),
		intDiff("RAM", src.RAMKB, tgt.RAMKB, " KB"),
		intDiff("UART", len(src.UART), len(tgt.UART), " 路"),
		intDiff("I2C", len(src.I2C), len(tgt.I2C), " 路"),
		intDiff("SPI", len(src.SPI), len(tgt.SPI), " 路"),
		intDiff("ADC", len(src.ADC), len(tgt.ADC), " 路"),
		intDiff("定时器", len(src.Timers), len(tgt.Timers), " 个"),
	}
	return out
}

func ecoValueHasPin(value, pin string) bool {
	if strings.TrimSpace(value) == "" || strings.TrimSpace(pin) == "" {
		return false
	}
	_, ok := replacePinToken(value, pin, pin)
	return ok
}

func ecoPinReserved(chip *ChipSpec, pin string) bool {
	if chip == nil {
		return false
	}
	p := strings.ToUpper(strings.TrimSpace(pin))
	upperChip := strings.ToUpper(chip.Name)
	if strings.HasPrefix(upperChip, "ESP32") {
		// Strapping, flash and input-only pins are poor general-purpose choices.
		switch p {
		case "GPIO0", "GPIO2", "GPIO5", "GPIO12", "GPIO15", "GPIO6", "GPIO7", "GPIO8", "GPIO9", "GPIO10", "GPIO11", "GPIO34", "GPIO35", "GPIO36", "GPIO37", "GPIO38", "GPIO39":
			return true
		}
	}
	if strings.HasPrefix(upperChip, "STM32") {
		switch p {
		case "PA13", "PA14", "PA15", "PB3", "PB4", "PF0", "PF1":
			return true
		}
	}
	return false
}

func ecoMapBus(src, tgt *ChipSpec, value string, cache map[string]string) (string, bool, bool) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return value, false, true
	}
	key := strings.ToUpper(raw)
	if mapped, ok := cache[raw]; ok {
		return mapped, mapped != raw, true
	}
	groups := [][3]interface{}{
		{src.UART, tgt.UART, "UART"},
		{src.I2C, tgt.I2C, "I2C"},
		{src.SPI, tgt.SPI, "SPI"},
	}
	for _, g := range groups {
		srcList := g[0].([]string)
		tgtList := g[1].([]string)
		idx := -1
		for i, s := range srcList {
			if strings.EqualFold(strings.TrimSpace(s), key) {
				idx = i
				break
			}
		}
		// Also match by numeric suffix family when source list is empty (legacy project).
		if idx < 0 {
			for i, s := range srcList {
				if ecoBusFamily(s) == ecoBusFamily(raw) && ecoBusNumber(s) == ecoBusNumber(raw) {
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			continue
		}
		if len(tgtList) == 0 {
			return value, false, false
		}
		out := strings.TrimSpace(tgtList[idx%len(tgtList)])
		cache[raw] = out
		return out, out != raw, true
	}
	// Not a known bus token (GPIO, custom, empty) — leave untouched.
	return value, false, true
}

func ecoBusFamily(v string) string {
	u := strings.ToUpper(strings.TrimSpace(v))
	i := len(u)
	for i > 0 && u[i-1] >= '0' && u[i-1] <= '9' {
		i--
	}
	return u[:i]
}

func ecoBusNumber(v string) string {
	u := strings.ToUpper(strings.TrimSpace(v))
	i := len(u)
	for i > 0 && u[i-1] >= '0' && u[i-1] <= '9' {
		i--
	}
	return u[i:]
}

func ecoReplaceBusText(label, oldBus, newBus string) string {
	if oldBus == "" {
		return label
	}
	re, err := regexp.Compile(`(?i)(^|[^A-Za-z0-9])` + regexp.QuoteMeta(oldBus) + `([^A-Za-z0-9]|$)`)
	if err != nil {
		return label
	}
	return re.ReplaceAllString(label, "${1}"+newBus+"${2}")
}

func ecoChecklist(plan *HardwareECOPlan, src, tgt *ChipSpec) []string {
	items := []string{
		"核对时钟树、Flash/RAM 链接脚本与下载调试配置已跟随 " + tgt.Name + " 切换",
		"逐项复核迁移后的引脚复用功能、上下拉与 3.3V/5V 电平兼容",
		"重新生成 BSP/驱动并编译，确认无未适配外设寄存器或中断向量",
		"上板联调关键总线与实际负载，复验供电余量与启动日志",
	}
	if len(plan.Warnings) > 0 {
		items = append(items, "逐条确认换型预检警告并记录处理结论")
	}
	if len(src.I2C) > 0 && len(tgt.I2C) == 0 {
		items = append(items, "目标芯片无硬件 I2C，受影响器件需改为软件 I2C 或更换方案")
	}
	return items
}

// RenderHardwareECOMarkdown renders the ECO record for CLI --out and copy UI.
func RenderHardwareECOMarkdown(plan *HardwareECOPlan) string {
	if plan == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("# TileMCU 工程变更记录（ECO）\n\n")
	b.WriteString("- 工程：" + plan.ProjectName + "\n")
	b.WriteString(fmt.Sprintf("- 主控：%s → %s\n", plan.SourceChip, plan.TargetChip))
	b.WriteString(fmt.Sprintf("- 预检结论：%s\n", plan.Summary))
	b.WriteString(fmt.Sprintf("- 校验错误：%d → %d；安全评分：%d → %d\n\n", plan.BeforeErrors, plan.AfterErrors, plan.BeforeScore, plan.AfterScore))

	b.WriteString("## 变更明细\n\n")
	if len(plan.Changes) == 0 {
		b.WriteString("无。\n\n")
	} else {
		b.WriteString("| 类型 | 位置 | 字段 | 变更前 | 变更后 | 原因 |\n|---|---|---|---|---|---|\n")
		for _, c := range plan.Changes {
			loc := c.Block
			if c.Routine != "" {
				loc = c.Routine + " / " + c.Block
			}
			b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n",
				ecoKindLabel(c.Kind), mdCell(loc), mdCell(c.Field), mdCell(c.From), mdCell(c.To), mdCell(c.Reason)))
		}
		b.WriteString("\n")
	}
	if len(plan.Resources) > 0 {
		b.WriteString("## 资源差异\n\n| 资源 | 改版前 | 改版后 | 变化 |\n|---|---|---|---|\n")
		for _, r := range plan.Resources {
			b.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n", r.Resource, r.Before, r.After, ecoStatusLabel(r.Status)))
		}
		b.WriteString("\n")
	}
	if len(plan.Warnings) > 0 {
		b.WriteString("## 警告\n\n")
		for _, w := range plan.Warnings {
			b.WriteString("- " + w + "\n")
		}
		b.WriteString("\n")
	}
	if len(plan.Checklist) > 0 {
		b.WriteString("## 改版回归清单\n\n")
		for _, c := range plan.Checklist {
			b.WriteString("- [ ] " + c + "\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func ecoKindLabel(kind string) string {
	switch kind {
	case "chip":
		return "主控"
	case "pin":
		return "引脚迁移"
	case "bus":
		return "外设重映射"
	case "auto_fix":
		return "冲突修复"
	default:
		return kind
	}
}

func ecoStatusLabel(s string) string {
	switch s {
	case "improved":
		return "提升"
	case "reduced":
		return "降低"
	default:
		return "持平"
	}
}

// HardwareECOJSON returns pretty JSON for CLI/export.
func HardwareECOJSON(plan *HardwareECOPlan) string {
	b, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(b)
}

// HardwareECOErrorJSON is a small helper for CLI error payloads.
func HardwareECOErrorJSON(msg string) string {
	b, _ := json.MarshalIndent(map[string]string{"error": msg}, "", "  ")
	return string(b)
}

