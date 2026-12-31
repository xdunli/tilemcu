package main

import (
	"fmt"
	"sort"
	"strings"
)

// Structural health-check operations. They are kept out of ValidateProject so
// CLI/validation consumers that only care about hard compile blockers keep
// their existing contract; the editor's "属性与工程体检" panel uses AuditProject
// for a broader, one-click-fixable workflow review.
const (
	fixOpEnsureOLEDInit      = "ensure_oled_init"
	fixOpEnsureOLEDFont      = "ensure_oled_font"
	fixOpNormalizeOLEDOrder  = "normalize_oled_order"
	fixOpEnsureModuleInit    = "ensure_module_init"
	fixOpEnsureComponentInit = "ensure_component_init"
	fixOpConnectChains       = "connect_chains"
)

// AuditProject returns hard validation errors plus structural suggestions
// (missing init/font blocks, OLED font order, disconnected flow chains).
func AuditProject(p *Project) []Issue {
	if p == nil {
		return nil
	}
	issues := ValidateProject(p)
	if p.PreserveSourceTree {
		return issues
	}
	issues = append(issues, auditOLEDSetup(p)...)
	issues = append(issues, auditModuleInits(p)...)
	issues = append(issues, auditComponentInits(p)...)
	issues = append(issues, auditDisconnectedChains(p)...)
	sevRank := map[string]int{"error": 0, "warn": 1, "info": 2}
	sort.SliceStable(issues, func(i, j int) bool {
		return sevRank[issues[i].Severity] < sevRank[issues[j].Severity]
	})
	return issues
}

func auditOLEDSetup(p *Project) []Issue {
	type usage struct {
		r *Routine
		b *Block
	}
	var shows, inits, fonts []usage
	showRoutines := []*Routine{}
	seenShowRoutine := map[string]bool{}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil {
				continue
			}
			eb := expandModelBlock(b)
			if eb == nil {
				continue
			}
			if oledEffectiveShowBlock(b) != nil {
				shows = append(shows, usage{r, b})
				if !seenShowRoutine[r.ID] {
					seenShowRoutine[r.ID] = true
					showRoutines = append(showRoutines, r)
				}
			}
			if oledEffectiveInitBlock(b) != nil {
				inits = append(inits, usage{r, b})
			}
			if isOLEDFontConfigType(eb.Type) {
				fonts = append(fonts, usage{r, b})
			}
		}
	}
	if len(shows) == 0 {
		return nil
	}
	var issues []Issue
	if len(inits) == 0 {
		issues = append(issues, Issue{
			Severity: "warn",
			Tag:      "缺少初始化",
			Message:  "检测到 OLED 显示积木，但工程里缺少 OLED 初始化",
			Fixes: []FixAction{{
				Label:     "添加 OLED 初始化",
				RoutineID: shows[0].r.ID,
				BlockID:   shows[0].b.ID,
				Op:        fixOpEnsureOLEDInit,
			}},
		})
	}
	if len(fonts) == 0 {
		issues = append(issues, Issue{
			Severity: "warn",
			Tag:      "缺少字库",
			Message:  "OLED 显示需要字库配置，当前工程还没有导入字库",
			Fixes: []FixAction{{
				Label:     "添加 ASCII 字库（数字/字母/符号）",
				RoutineID: shows[0].r.ID,
				BlockID:   shows[0].b.ID,
				Op:        fixOpEnsureOLEDFont,
			}},
		})
	}
	if len(inits) > 0 && len(fonts) > 0 {
		for _, r := range showRoutines {
			if oledFontOrderReady(r) {
				continue
			}
			issues = append(issues, Issue{
				Severity: "info",
				Tag:      "OLED 流程",
				Message:  fmt.Sprintf("「%s」的 OLED 字库应放在初始化之后、显示之前", r.Name),
				Fixes: []FixAction{{
					Label:     "自动调整 OLED 字库顺序",
					RoutineID: r.ID,
					Op:        fixOpNormalizeOLEDOrder,
				}},
			})
		}
	}
	return issues
}

func oledFontOrderReady(r *Routine) bool {
	if r == nil {
		return true
	}
	fonts := 0
	hasShow := false
	for _, b := range r.Blocks {
		if b == nil {
			continue
		}
		if eb := expandModelBlock(b); eb != nil && isOLEDFontConfigType(eb.Type) {
			fonts++
		}
		if oledEffectiveShowBlock(b) != nil {
			hasShow = true
		}
	}
	if fonts == 0 || !hasShow {
		return true
	}
	anchor := oledInitAnchorBlock(r)
	if anchor == nil {
		return false
	}
	cur := anchor.ID
	count := 0
	visited := map[string]bool{}
	for {
		if visited[cur] {
			break
		}
		visited[cur] = true
		nextID := ""
		for _, e := range r.Edges {
			if e.From == cur && e.FromPort == "out" {
				nextID = e.To
				break
			}
		}
		if nextID == "" {
			break
		}
		nb := r.BlockByID(nextID)
		if nb == nil {
			break
		}
		eb := expandModelBlock(nb)
		if eb == nil || !isOLEDFontConfigType(eb.Type) {
			break
		}
		count++
		cur = nb.ID
	}
	return count == fonts
}

func isModuleFlowOpType(typ string) bool {
	if typ == "" || typ == "module.init" {
		return false
	}
	return strings.HasPrefix(typ, "module.") ||
		strings.HasPrefix(typ, "lora.") ||
		strings.HasPrefix(typ, "lorawan.") ||
		typ == "uwb.range"
}

func auditModuleInits(p *Project) []Issue {
	inited := map[string]bool{}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			eb := expandModelBlock(b)
			if eb == nil || eb.Type != "module.init" {
				continue
			}
			if mod := strings.TrimSpace(eb.Params["module"]); mod != "" {
				inited[strings.ToLower(mod)] = true
			}
		}
	}
	type moduleUse struct {
		r     *Routine
		b     *Block
		mod   string
		count int
	}
	uses := map[string]*moduleUse{}
	order := []string{}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			eb := expandModelBlock(b)
			if eb == nil || !isModuleFlowOpType(eb.Type) {
				continue
			}
			mod := strings.TrimSpace(eb.Params["module"])
			if mod == "" {
				continue
			}
			key := strings.ToLower(mod)
			if inited[key] {
				continue
			}
			u := uses[key]
			if u == nil {
				u = &moduleUse{r: r, b: b, mod: mod}
				uses[key] = u
				order = append(order, key)
			}
			u.count++
		}
	}
	sort.Strings(order)
	issues := []Issue{}
	for _, key := range order {
		u := uses[key]
		if u == nil || u.b == nil {
			continue
		}
		msg := fmt.Sprintf("使用了无线模块 %s，但工程里缺少对应的模块初始化", u.mod)
		if u.count > 1 {
			msg = fmt.Sprintf("使用了无线模块 %s（共 %d 处），但工程里缺少对应的模块初始化", u.mod, u.count)
		}
		issues = append(issues, Issue{
			Severity: "warn",
			Tag:      "缺少初始化",
			Message:  msg,
			Fixes: []FixAction{{
				Label:     "添加 " + u.mod + " 初始化",
				RoutineID: u.r.ID,
				BlockID:   u.b.ID,
				Op:        fixOpEnsureModuleInit,
			}},
		})
	}
	return issues
}

func auditComponentInits(p *Project) []Issue {
	inited := map[string]bool{}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			eb := expandModelBlock(b)
			if eb == nil || eb.Type != "component.init" {
				continue
			}
			cid, _ := blockComponentIdentity(eb)
			if cid == "" {
				cid = ComponentIDFromChoice(eb.Params["component"])
			}
			if cid != "" {
				inited[strings.ToLower(cid)] = true
			}
		}
	}
	type componentUse struct {
		r     *Routine
		b     *Block
		cid   string
		model string
		count int
	}
	uses := map[string]*componentUse{}
	order := []string{}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			eb := expandModelBlock(b)
			if eb == nil || !strings.HasPrefix(eb.Type, "component.") || eb.Type == "component.init" {
				continue
			}
			cid, model := blockComponentIdentity(eb)
			if cid == "" {
				cid = ComponentIDFromChoice(eb.Params["component"])
			}
			if cid == "" || strings.EqualFold(cid, "oled") {
				continue
			}
			key := strings.ToLower(cid)
			if inited[key] {
				continue
			}
			u := uses[key]
			if u == nil {
				u = &componentUse{r: r, b: b, cid: cid, model: model}
				uses[key] = u
				order = append(order, key)
			} else if u.model == "" && model != "" {
				u.model = model
			}
			u.count++
		}
	}
	sort.Strings(order)
	issues := []Issue{}
	for _, key := range order {
		u := uses[key]
		if u == nil || u.b == nil {
			continue
		}
		name := strings.TrimSpace(u.model)
		if name == "" {
			if c := ComponentByID(u.cid); c != nil {
				name = c.Name
			}
		}
		if name == "" {
			name = u.cid
		}
		msg := fmt.Sprintf("使用了 %s，但工程里缺少对应的元器件初始化", name)
		if u.count > 1 {
			msg = fmt.Sprintf("使用了 %s（共 %d 处），但工程里缺少对应的元器件初始化", name, u.count)
		}
		issues = append(issues, Issue{
			Severity: "warn",
			Tag:      "缺少初始化",
			Message:  msg,
			Fixes: []FixAction{{
				Label:     "添加 " + name + " 初始化",
				RoutineID: u.r.ID,
				BlockID:   u.b.ID,
				Op:        fixOpEnsureComponentInit,
			}},
		})
	}
	return issues
}

func routineFlowRoots(r *Routine) []*Block {
	if r == nil {
		return nil
	}
	incoming := map[string]int{}
	isISR := map[string]bool{}
	for _, e := range r.Edges {
		incoming[e.To]++
		if e.FromPort == "isr" {
			isISR[e.To] = true
		}
	}
	roots := []*Block{}
	for _, b := range r.Blocks {
		if b == nil || b.Type == "code.function" || b.Type == "code.global" || isISR[b.ID] {
			continue
		}
		if incoming[b.ID] == 0 {
			roots = append(roots, b)
		}
	}
	sort.SliceStable(roots, func(i, j int) bool {
		if roots[i].X != roots[j].X {
			return roots[i].X < roots[j].X
		}
		if roots[i].Y != roots[j].Y {
			return roots[i].Y < roots[j].Y
		}
		return roots[i].ID < roots[j].ID
	})
	return roots
}

func auditDisconnectedChains(p *Project) []Issue {
	issues := []Issue{}
	for _, r := range p.Routines {
		if r == nil || len(r.Blocks) < 2 {
			continue
		}
		roots := routineFlowRoots(r)
		if len(roots) < 2 {
			continue
		}
		labels := []string{}
		for i, root := range roots {
			if i >= 3 {
				labels = append(labels, "…")
				break
			}
			labels = append(labels, BlockLabel(root, p))
		}
		severity := "info"
		issue := Issue{
			Severity: severity,
			Tag:      "流程断链",
			Message:  fmt.Sprintf("「%s」有 %d 段流程尚未串联：%s", r.Name, len(roots), strings.Join(labels, " / ")),
		}
		if routineChainsConnectable(r) {
			issue.Severity = "warn"
			issue.Fixes = []FixAction{{
				Label:     "自动串联为一条流程",
				RoutineID: r.ID,
				Op:        fixOpConnectChains,
			}}
		}
		issues = append(issues, issue)
	}
	return issues
}

func portHasOutEdge(r *Routine, blockID, port string) bool {
	for _, e := range r.Edges {
		if e.From == blockID && e.FromPort == port {
			return true
		}
	}
	return false
}

// chainTailConnectable returns the tail block and the safe free flow output
// port that can continue a disconnected chain. It refuses to pull unrelated
// roots into an existing loop body, which avoids silently changing semantics.
func chainTailConnectable(r *Routine, root *Block) (*Block, string) {
	if r == nil || root == nil {
		return nil, ""
	}
	cur := root
	visited := map[string]bool{}
	for cur != nil && !visited[cur.ID] {
		visited[cur.ID] = true
		def := BlockDefByType(cur.Type)
		if def == nil {
			return nil, ""
		}
		nextID := ""
		for _, e := range r.Edges {
			if e.From == cur.ID && e.FromPort == "out" {
				nextID = e.To
				break
			}
		}
		if nextID != "" {
			cur = r.BlockByID(nextID)
			continue
		}
		if hasPort(def, true, "out") {
			return cur, "out"
		}
		switch cur.Type {
		case "flow.loop", "flow.for":
			if hasPort(def, true, "body") && !portHasOutEdge(r, cur.ID, "body") {
				return cur, "body"
			}
		case "flow.if", "flow.switch":
			if hasPort(def, true, "next") && !portHasOutEdge(r, cur.ID, "next") {
				return cur, "next"
			}
		}
		return nil, ""
	}
	return nil, ""
}

func routineChainsConnectable(r *Routine) bool {
	roots := routineFlowRoots(r)
	if len(roots) < 2 {
		return false
	}
	for i := 0; i+1 < len(roots); i++ {
		tail, port := chainTailConnectable(r, roots[i])
		if tail == nil || port == "" {
			continue
		}
		target := roots[i+1]
		if hasPort(BlockDefByType(target.Type), false, "in") {
			return true
		}
	}
	return false
}

func connectRoutineChains(p *Project, r *Routine) int {
	if p == nil || r == nil {
		return 0
	}
	added := 0
	for iter := 0; iter < 32; iter++ {
		roots := routineFlowRoots(r)
		if len(roots) < 2 {
			break
		}
		progressed := false
		for i := 0; i+1 < len(roots); i++ {
			tail, port := chainTailConnectable(r, roots[i])
			if tail == nil || port == "" {
				continue
			}
			target := roots[i+1]
			if !hasPort(BlockDefByType(target.Type), false, "in") {
				continue
			}
			if p.AddEdge(r, tail.ID, port, target.ID, "in") != nil {
				added++
				progressed = true
				break
			}
		}
		if !progressed {
			break
		}
	}
	return added
}

// preferredSelectionOutPort picks a natural free output when the user asks to
// chain selected blocks: loop -> body, condition -> true/case1, otherwise out.
func preferredSelectionOutPort(r *Routine, b *Block) string {
	if r == nil || b == nil {
		return ""
	}
	def := BlockDefByType(b.Type)
	if def == nil {
		return ""
	}
	portOrder := []string{"out"}
	switch b.Type {
	case "flow.loop", "flow.for":
		portOrder = []string{"body", "exit"}
	case "flow.if":
		portOrder = []string{"true", "false", "next"}
	case "flow.switch":
		portOrder = []string{"case1", "case2", "default", "next"}
	}
	for _, port := range portOrder {
		if hasPort(def, true, port) && !portHasOutEdge(r, b.ID, port) {
			return port
		}
	}
	return ""
}

// ConnectBlocksInOrder connects the supplied blocks into one chain, preserving
// existing edges and skipping pairs whose output port is already occupied.
func ConnectBlocksInOrder(p *Project, r *Routine, ordered []*Block) (added int, skipped int) {
	if p == nil || r == nil {
		return 0, 0
	}
	for i := 0; i+1 < len(ordered); i++ {
		a, b := ordered[i], ordered[i+1]
		if a == nil || b == nil || a.ID == b.ID {
			continue
		}
		if !hasPort(BlockDefByType(b.Type), false, "in") {
			skipped++
			continue
		}
		already := false
		for _, e := range r.Edges {
			if e.From == a.ID && e.To == b.ID {
				already = true
				break
			}
		}
		if already {
			continue
		}
		port := preferredSelectionOutPort(r, a)
		if port == "" {
			skipped++
			continue
		}
		if p.AddEdge(r, a.ID, port, b.ID, "in") != nil {
			added++
		} else {
			skipped++
		}
	}
	return added, skipped
}

// ---- Structural auto fixes ----

func insertFlowBlockAtStart(p *Project, r *Routine, blockType string, params map[string]string) *Block {
	if p == nil || r == nil {
		return nil
	}
	var root *Block
	if roots := routineFlowRoots(r); len(roots) > 0 {
		root = roots[0]
	}
	x, y := float32(60), float32(80)
	if root != nil {
		x = root.X - 260
		if x < 20 {
			x = 20
		}
		y = root.Y
	}
	b := p.AddBlock(r, blockType, x, y)
	if b == nil {
		return nil
	}
	for k, v := range params {
		b.Params[k] = v
	}
	NormalizeBlockParams(b, ChipByName(p.Chip), p, r)
	if root != nil && hasPort(BlockDefByType(root.Type), false, "in") {
		p.AddEdge(r, b.ID, "out", root.ID, "in")
	}
	return b
}

func insertFlowBlockAfter(p *Project, r *Routine, anchor *Block, blockType string, params map[string]string) *Block {
	if p == nil || r == nil || anchor == nil {
		return nil
	}
	b := p.AddBlock(r, blockType, anchor.X+260, anchor.Y)
	if b == nil {
		return nil
	}
	for k, v := range params {
		b.Params[k] = v
	}
	NormalizeBlockParams(b, ChipByName(p.Chip), p, r)
	oldTo, oldPort := "", ""
	kept := r.Edges[:0]
	for _, e := range r.Edges {
		if e.From == anchor.ID && e.FromPort == "out" {
			oldTo, oldPort = e.To, e.ToPort
			continue
		}
		kept = append(kept, e)
	}
	r.Edges = kept
	p.AddEdge(r, anchor.ID, "out", b.ID, "in")
	if oldTo != "" {
		p.AddEdge(r, b.ID, "out", oldTo, oldPort)
	}
	return b
}

func findOLEDInitAnchor(p *Project) (*Routine, *Block) {
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		if b := oledInitAnchorBlock(r); b != nil {
			return r, b
		}
	}
	return nil, nil
}

func findFirstOLEDShow(p *Project) (*Routine, *Block) {
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if oledEffectiveShowBlock(b) != nil {
				return r, b
			}
		}
	}
	return nil, nil
}

func initTargetRoutine(p *Project, fallback *Routine) *Routine {
	if p != nil {
		if main := p.Main(); main != nil && len(main.Blocks) > 0 {
			return main
		}
	}
	return fallback
}

func ensureOLEDInit(p *Project) bool {
	if p == nil {
		return false
	}
	if _, anchor := findOLEDInitAnchor(p); anchor != nil {
		return false
	}
	showR, showB := findFirstOLEDShow(p)
	if showR == nil || showB == nil {
		return false
	}
	target := initTargetRoutine(p, showR)
	if target == nil {
		return false
	}
	b := insertFlowBlockAtStart(p, target, "oled.init", nil)
	if b == nil {
		return false
	}
	NormalizeBlockParams(b, ChipByName(p.Chip), p, target)
	return true
}

func ensureOLEDFont(p *Project) bool {
	if p == nil {
		return false
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if eb := expandModelBlock(b); eb != nil && isOLEDFontConfigType(eb.Type) {
				return false
			}
		}
	}
	anchorR, anchor := findOLEDInitAnchor(p)
	if anchor == nil {
		if !ensureOLEDInit(p) {
			return false
		}
		anchorR, anchor = findOLEDInitAnchor(p)
	}
	if anchorR == nil || anchor == nil {
		showR, showB := findFirstOLEDShow(p)
		if showR == nil || showB == nil {
			return false
		}
		b := p.AddBlock(showR, "oled.font_ascii", showB.X-130, showB.Y-110)
		if b == nil {
			return false
		}
		return true
	}
	b := insertFlowBlockAfter(p, anchorR, anchor, "oled.font_ascii", nil)
	if b == nil {
		return false
	}
	normalizeOLEDFontBlockOrder(p, anchorR)
	return true
}

func moduleInitExists(p *Project, module string) bool {
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			eb := expandModelBlock(b)
			if eb == nil || eb.Type != "module.init" {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(eb.Params["module"]), module) {
				return true
			}
		}
	}
	return false
}

func ensureModuleInitForUsage(p *Project, blockID string) bool {
	if p == nil {
		return false
	}
	r, b, _ := p.FindBlock(blockID)
	if r == nil || b == nil {
		return false
	}
	eb := expandModelBlock(b)
	if eb == nil || !isModuleFlowOpType(eb.Type) {
		return false
	}
	mod := strings.TrimSpace(eb.Params["module"])
	if mod == "" || moduleInitExists(p, mod) {
		return false
	}
	target := initTargetRoutine(p, r)
	if target == nil {
		target = r
	}
	params := map[string]string{"module": mod}
	if inst := strings.TrimSpace(eb.Params["instance"]); inst != "" {
		params["instance"] = inst
	}
	nb := insertFlowBlockAtStart(p, target, "module.init", params)
	if nb == nil {
		return false
	}
	nb.Label = mod + " 初始化"
	return true
}

func componentInitExists(p *Project, cid string) bool {
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			eb := expandModelBlock(b)
			if eb == nil || eb.Type != "component.init" {
				continue
			}
			initID, _ := blockComponentIdentity(eb)
			if initID == "" {
				initID = ComponentIDFromChoice(eb.Params["component"])
			}
			if strings.EqualFold(initID, cid) {
				return true
			}
		}
	}
	return false
}

func ensureComponentInitForUsage(p *Project, blockID string) bool {
	if p == nil {
		return false
	}
	r, b, _ := p.FindBlock(blockID)
	if r == nil || b == nil {
		return false
	}
	eb := expandModelBlock(b)
	if eb == nil || !strings.HasPrefix(eb.Type, "component.") || eb.Type == "component.init" {
		return false
	}
	cid, model := blockComponentIdentity(eb)
	if cid == "" {
		cid = ComponentIDFromChoice(eb.Params["component"])
	}
	if cid == "" || strings.EqualFold(cid, "oled") || componentInitExists(p, cid) {
		return false
	}
	target := initTargetRoutine(p, r)
	if target == nil {
		target = r
	}
	params := map[string]string{"component": cid}
	if inst := strings.TrimSpace(eb.Params["instance"]); inst != "" {
		params["instance"] = inst
	}
	if model != "" {
		params["model"] = model
	}
	nb := insertFlowBlockAtStart(p, target, "component.init", params)
	if nb == nil {
		return false
	}
	applyComponentInitDefaults(nb, cid)
	NormalizeBlockParams(nb, ChipByName(p.Chip), p, target)
	name := strings.TrimSpace(model)
	if name == "" {
		if c := ComponentByID(cid); c != nil {
			name = c.Name
		}
	}
	if name == "" {
		name = cid
	}
	nb.Label = name + " 初始化"
	return true
}

func applyStructuralFix(p *Project, fix FixAction) bool {
	if p == nil {
		return false
	}
	switch fix.Op {
	case fixOpEnsureOLEDInit:
		return ensureOLEDInit(p)
	case fixOpEnsureOLEDFont:
		return ensureOLEDFont(p)
	case fixOpNormalizeOLEDOrder:
		r := p.RoutineByID(fix.RoutineID)
		if r == nil {
			return false
		}
		return normalizeOLEDFontBlockOrder(p, r)
	case fixOpEnsureModuleInit:
		return ensureModuleInitForUsage(p, fix.BlockID)
	case fixOpEnsureComponentInit:
		return ensureComponentInitForUsage(p, fix.BlockID)
	case fixOpConnectChains:
		r := p.RoutineByID(fix.RoutineID)
		if r == nil {
			return false
		}
		return connectRoutineChains(p, r) > 0
	}
	return false
}

// HealthFixResult summarizes one-click project health repair.
type HealthFixResult struct {
	StructuralFixes int             `json:"structuralFixes"`
	PinFixes        []PinFixApplied `json:"pinFixes"`
	RemainingErrors int             `json:"remainingErrors"`
	RemainingIssues int             `json:"remainingIssues"`
}

// AutoFixProjectHealth applies all safe structural repairs (missing init/font
// blocks, OLED font order, disconnected chains) and then migrates pin
// conflicts that may result from the newly added init blocks.
func AutoFixProjectHealth(p *Project) HealthFixResult {
	res := HealthFixResult{PinFixes: []PinFixApplied{}}
	if p == nil {
		return res
	}
	for iter := 0; iter < 48; iter++ {
		progress := false
		issues := AuditProject(p)
		for _, issue := range issues {
			for _, fix := range issue.Fixes {
				if fix.Op == "" {
					continue
				}
				if applyStructuralFix(p, fix) {
					res.StructuralFixes++
					progress = true
					break
				}
			}
			if progress {
				break
			}
		}
		if progress {
			continue
		}
		applied, _ := AutoFixPinConflicts(p)
		if len(applied) > 0 {
			res.PinFixes = append(res.PinFixes, applied...)
			progress = true
		}
		if !progress {
			break
		}
	}
	remaining := AuditProject(p)
	res.RemainingIssues = len(remaining)
	res.RemainingErrors = countProjectErrors(remaining)
	return res
}
