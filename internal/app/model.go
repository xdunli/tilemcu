package app

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Project is the complete document edited by TileMCU.
type Project struct {
	Version          int               `json:"version"`
	Name             string            `json:"name"`
	Description      string            `json:"description,omitempty"`
	Chip             string            `json:"chip"`
	MainRoutine      string            `json:"mainRoutine"`
	Routines         []*Routine        `json:"routines"`
	BusinessCode     string            `json:"businessCode,omitempty"`
	ImportedFrom     string            `json:"importedFrom,omitempty"`
	ImportedFiles    map[string]string `json:"importedFiles,omitempty"`
	ImportedBin      map[string]string `json:"importedBinaryBase64,omitempty"`
	ImportedRaw      map[string]string `json:"importedRawBase64,omitempty"`
	ImportedEncoding map[string]string `json:"importedEncoding,omitempty"`
	// PreserveSourceTree marks a folder-imported project whose original source
	// tree is kept and compiled as the source of truth. Imported functions then
	// stay defined in their original .c files instead of being re-emitted into
	// the generated blocks.c (which used to drop file-scope globals/macros).
	PreserveSourceTree bool              `json:"preserveSourceTree,omitempty"`
	ExtraSources       map[string]string `json:"extraSources,omitempty"`
	ImportNotes        []string          `json:"importNotes,omitempty"`
	Settings           ProjectSettings   `json:"settings"`
	// Variables are user-created, typed project variables that can be picked
	// from every block's variable selector and are declared once in blocks.c.
	Variables []VarDef `json:"variables,omitempty"`
	// ExportDir remembers the last export folder so the header "导出工程"
	// button can update that folder in one click.
	ExportDir string `json:"exportDir,omitempty"`
	// AIChat is the persisted conversational AI transcript (follows the project).
	AIChat []AIChatMessage `json:"aiChat,omitempty"`
	// AIChatFlow persists the multi-turn assistant state machine so reopening
	// the project resumes the pending questions/cards where the user left off.
	AIChatFlow *AIChatFlow `json:"aiChatFlow,omitempty"`
	// AIDebug stores recent AI request/response diagnostics (raw model output,
	// HTTP status/body, browser proxy attempts, errors) inside the project file.
	AIDebug []AIDebugTurn `json:"aiDebug,omitempty"`
	// History stores traceable operation nodes, rollback pointer and forward
	// branch snapshots for the in-project timeline.
	History *ProjectTimeline `json:"history,omitempty"`

	// nextBlockSeq caches the highest known numeric b<N> suffix so NextBlockID
	// stays O(1) instead of O(N^2) during bulk AddBlock / import / AI generation.
	nextBlockSeq int
}

// Routine is one function-level canvas: the main program or a subroutine.
type Routine struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Blocks    []*Block `json:"blocks"`
	Edges     []Edge   `json:"edges"`
	Imported  bool     `json:"imported,omitempty"`
	SourceRef string   `json:"sourceRef,omitempty"`
	// Signature preserves the original C function signature for imported or
	// reverse-engineered subroutines (e.g. "void OnTxDone(void)").
	Signature string `json:"signature,omitempty"`
	// Pinned keeps a routine at the top of the sidebar's routine list.
	Pinned bool `json:"pinned,omitempty"`
	// Order is the persisted manual position in the sidebar's routine list
	// (1-based; 0 means the routine has not been manually ordered yet).
	Order int `json:"order,omitempty"`

	nextEdgeSeq int
}

// Block is one visual code block on a routine canvas.
type Block struct {
	ID     string            `json:"id"`
	Type   string            `json:"type"`
	Label  string            `json:"label"`
	X      float32           `json:"x"`
	Y      float32           `json:"y"`
	Params map[string]string `json:"params,omitempty"`
	// Rotation is the clockwise quarter-turn count: 0 = horizontal with the
	// input/head on the left (flow right), 1 = vertical head on top (flow
	// down), 2 = horizontal head on the right (flow left), 3 = vertical
	// head on the bottom (flow up).
	Rotation int `json:"rotation,omitempty"`
	// Disabled marks a block as temporarily bypassed for debugging: it stays
	// visible and fully wired on the canvas, but code generation skips it and
	// continues from its continuation output port.
	Disabled bool `json:"disabled,omitempty"`
}

// Edge connects an output port of one block to an input port of another.
type Edge struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	FromPort string `json:"fromPort"`
	To       string `json:"to"`
	ToPort   string `json:"toPort"`
}

func NewProject(name, chip string) *Project {
	if strings.TrimSpace(name) == "" {
		name = "untitled"
	}
	if ChipByName(chip) == nil {
		chip = DefaultChipName
	}
	p := &Project{
		Version:     1,
		Name:        name,
		Chip:        chip,
		MainRoutine: "main",
		Routines: []*Routine{{
			ID:     "main",
			Name:   "主程序",
			Blocks: []*Block{},
			Edges:  []Edge{},
		}},
		BusinessCode: "/* 在这里编写文件作用域的业务代码（全局变量、辅助函数等）。 */\n",
		Settings:     DefaultProjectSettings(chip),
	}
	EnsureProjectHistory(p)
	return p
}

// NewDemoProject returns the starter blink project shown on first launch.
func NewDemoProject() *Project {
	p := NewProject("blink-demo", "STM32F103C8T6")
	main := p.Main()
	init := p.AddBlock(main, "gpio.init", 110, 120)
	init.Label = "LED 初始化"
	init.Params["pin"] = "PA5"
	init.Params["mode"] = "推挽输出"

	loop := p.AddBlock(main, "flow.loop", 390, 120)
	loop.Label = "主循环"
	loop.Params["condition"] = "1"

	toggle := p.AddBlock(main, "gpio.toggle", 680, 70)
	toggle.Label = "翻转 LED"
	toggle.Params["pin"] = "PA5"

	delay := p.AddBlock(main, "flow.delay", 680, 220)
	delay.Label = "延时 500ms"
	delay.Params["ms"] = "500"

	p.AddEdge(main, init.ID, "out", loop.ID, "in")
	p.AddEdge(main, loop.ID, "body", toggle.ID, "in")
	p.AddEdge(main, toggle.ID, "out", delay.ID, "in")
	p.AutoLayout(main)
	return p
}

func (p *Project) Main() *Routine {
	if r := p.RoutineByID(p.MainRoutine); r != nil {
		return r
	}
	if len(p.Routines) > 0 {
		p.MainRoutine = p.Routines[0].ID
		return p.Routines[0]
	}
	r := &Routine{ID: "main", Name: "主程序", Blocks: []*Block{}, Edges: []Edge{}}
	p.MainRoutine = r.ID
	p.Routines = append(p.Routines, r)
	return r
}

func (p *Project) RoutineByID(id string) *Routine {
	for _, r := range p.Routines {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (p *Project) RoutineByName(name string) *Routine {
	for _, r := range p.Routines {
		if r.Name == name || r.ID == name {
			return r
		}
	}
	return nil
}

func (p *Project) AddRoutine(name string) *Routine {
	if strings.TrimSpace(name) == "" {
		name = "子程序"
	}
	base := sanitizeCIdent(name)
	if base == "" {
		base = "routine"
	}
	id := base
	for i := 2; p.RoutineByID(id) != nil; i++ {
		id = fmt.Sprintf("%s_%d", base, i)
	}
	name = uniqueRoutineName(p, name)
	r := &Routine{ID: id, Name: name, Blocks: []*Block{}, Edges: []Edge{}}
	p.Routines = append(p.Routines, r)
	return r
}

func uniqueRoutineName(p *Project, name string) string {
	exists := func(n string) bool {
		for _, r := range p.Routines {
			if r.Name == n {
				return true
			}
		}
		return false
	}
	if !exists(name) {
		return name
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s %d", name, i)
		if !exists(cand) {
			return cand
		}
	}
}

func (p *Project) RemoveRoutine(id string) bool {
	if id == p.MainRoutine {
		return false
	}
	out := p.Routines[:0]
	for _, r := range p.Routines {
		if r.ID != id {
			out = append(out, r)
		}
	}
	p.Routines = out
	// Remove calls to the deleted routine from every canvas.
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Type == "call.routine" && b.Params["routine"] == id {
				b.Params["routine"] = ""
			}
		}
	}
	return true
}

func parsePrefixedIDNum(id string, prefix byte) (int, bool) {
	if len(id) < 2 || id[0] != prefix {
		return 0, false
	}
	n := 0
	for i := 1; i < len(id); i++ {
		c := id[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func (p *Project) NextBlockID() string {
	if p.nextBlockSeq <= 0 {
		maxN := 0
		for _, r := range p.Routines {
			for _, b := range r.Blocks {
				if n, ok := parsePrefixedIDNum(b.ID, 'b'); ok && n > maxN {
					maxN = n
				}
			}
		}
		p.nextBlockSeq = maxN
	}
	for {
		p.nextBlockSeq++
		cand := fmt.Sprintf("b%d", p.nextBlockSeq)
		collision := false
		for _, r := range p.Routines {
			if n := len(r.Blocks); n > 0 && r.Blocks[n-1].ID == cand {
				collision = true
				break
			}
		}
		if !collision {
			return cand
		}
	}
}

func (p *Project) NextEdgeID(r *Routine) string {
	if r.nextEdgeSeq <= 0 {
		maxN := 0
		for _, e := range r.Edges {
			if n, ok := parsePrefixedIDNum(e.ID, 'e'); ok && n > maxN {
				maxN = n
			}
		}
		r.nextEdgeSeq = maxN
	}
	r.nextEdgeSeq++
	return fmt.Sprintf("e%d", r.nextEdgeSeq)
}

// AddBlock creates a block from a block definition and appends it to r.
func (p *Project) AddBlock(r *Routine, defType string, x, y float32) *Block {
	def := BlockDefByType(defType)
	if def == nil {
		return nil
	}
	aliasModel := ""
	if isOLEDModelTextAliasDef(def) {
		aliasModel = def.ModelName
		if native := BlockDefByType("oled.show"); native != nil {
			defType = "oled.show"
			def = native
		}
	}
	if nativeType := oledModelControlAliasType(def); nativeType != "" {
		if native := BlockDefByType(nativeType); native != nil {
			defType = nativeType
			def = native
		}
	}
	chip := ChipByName(p.Chip)
	b := &Block{
		ID:     p.NextBlockID(),
		Type:   defType,
		Label:  def.Name,
		X:      x,
		Y:      y,
		Params: map[string]string{},
	}
	for _, pd := range def.Params {
		if pd.Default != "" {
			b.Params[pd.Key] = pd.Default
		}
	}
	if aliasModel != "" {
		b.Params["model"] = aliasModel
	}
	NormalizeBlockParams(b, chip, p, r)
	p.assignBlockAutomation(b)
	r.Blocks = append(r.Blocks, b)
	return b
}

func (p *Project) FindBlock(id string) (*Routine, *Block, int) {
	for _, r := range p.Routines {
		for i, b := range r.Blocks {
			if b.ID == id {
				return r, b, i
			}
		}
	}
	return nil, nil, -1
}

func (p *Project) RemoveBlock(r *Routine, id string) bool {
	idx := -1
	for i, b := range r.Blocks {
		if b.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	r.Blocks = append(r.Blocks[:idx], r.Blocks[idx+1:]...)
	kept := r.Edges[:0]
	for _, e := range r.Edges {
		if e.From != id && e.To != id {
			kept = append(kept, e)
		}
	}
	r.Edges = kept
	return true
}

func (p *Project) DuplicateBlock(r *Routine, id string) *Block {
	_, src, _ := p.FindBlock(id)
	if src == nil {
		return nil
	}
	dst := &Block{
		ID:       p.NextBlockID(),
		Type:     src.Type,
		Label:    src.Label + " 副本",
		X:        src.X + 36,
		Y:        src.Y + 36,
		Params:   map[string]string{},
		Rotation: src.Rotation,
		Disabled: src.Disabled,
	}
	for k, v := range src.Params {
		dst.Params[k] = v
	}
	r.Blocks = append(r.Blocks, dst)
	p.assignBlockAutomationEx(dst, true)
	return dst
}

func (p *Project) AddEdge(r *Routine, from, fromPort, to, toPort string) *Edge {
	if from == "" || to == "" || from == to {
		return nil
	}
	// Validate ports against block definitions.
	fromBlock := r.BlockByID(from)
	toBlock := r.BlockByID(to)
	if fromBlock == nil || toBlock == nil {
		return nil
	}
	if !hasPort(BlockDefByType(fromBlock.Type), true, fromPort) {
		fromPort = "out"
	}
	if !hasPort(BlockDefByType(toBlock.Type), false, toPort) {
		toPort = "in"
	}
	for _, e := range r.Edges {
		if e.From == from && e.FromPort == fromPort && e.To == to && e.ToPort == toPort {
			return nil
		}
	}
	// One incoming edge per input port; replace the previous one.
	kept := r.Edges[:0]
	for _, e := range r.Edges {
		if e.To == to && e.ToPort == toPort {
			continue
		}
		kept = append(kept, e)
	}
	r.Edges = kept
	e := Edge{ID: p.NextEdgeID(r), From: from, FromPort: fromPort, To: to, ToPort: toPort}
	r.Edges = append(r.Edges, e)
	return &e
}

func (r *Routine) BlockByID(id string) *Block {
	for _, b := range r.Blocks {
		if b.ID == id {
			return b
		}
	}
	return nil
}

func hasPort(def *BlockDef, output bool, port string) bool {
	if def == nil {
		return false
	}
	ports := def.Inputs
	if output {
		ports = def.Outputs
	}
	for _, p := range ports {
		if p.ID == port {
			return true
		}
	}
	return false
}

func (p *Project) RemoveEdge(r *Routine, id string) bool {
	for i, e := range r.Edges {
		if e.ID == id {
			r.Edges = append(r.Edges[:i], r.Edges[i+1:]...)
			return true
		}
	}
	return false
}

// NormalizeForChip makes every parameter valid for the project's chip.
func (p *Project) NormalizeForChip() {
	p.NormalizeVariables()
	chip := ChipByName(p.Chip)
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			NormalizeBlockParams(b, chip, p, r)
		}
		// Drop edges referencing missing blocks or invalid ports.
		kept := r.Edges[:0]
		for _, e := range r.Edges {
			fb, tb := r.BlockByID(e.From), r.BlockByID(e.To)
			if fb == nil || tb == nil || fb.ID == tb.ID {
				continue
			}
			if !hasPort(BlockDefByType(fb.Type), true, e.FromPort) {
				e.FromPort = "out"
			}
			if !hasPort(BlockDefByType(tb.Type), false, e.ToPort) {
				e.ToPort = "in"
			}
			kept = append(kept, e)
		}
		r.Edges = kept
	}
}

func NormalizeBlockParams(b *Block, chip *ChipSpec, p *Project, r *Routine) {
	def := BlockDefByType(b.Type)
	if def == nil || b.Params == nil {
		if b.Params == nil {
			b.Params = map[string]string{}
		}
		return
	}
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	if nativeType := oledModelControlAliasType(def); nativeType != "" {
		val := strings.TrimSpace(b.Params["value"])
		inst := strings.TrimSpace(b.Params["instance"])
		b.Params = map[string]string{}
		if inst != "" {
			b.Params["instance"] = inst
		}
		switch nativeType {
		case "oled.invert":
			mode := "反色显示"
			low := strings.ToLower(val)
			if val == "正常显示" || val == "正常" || low == "0" || low == "false" || low == "off" || low == "normal" {
				mode = "正常显示"
			}
			b.Params["mode"] = mode
		case "oled.power":
			mode := "开启显示"
			low := strings.ToLower(val)
			if strings.Contains(val, "关闭") || strings.Contains(val, "关") || low == "0" || low == "false" || low == "off" || strings.Contains(low, "display off") {
				mode = "关闭显示"
			}
			b.Params["mode"] = mode
		case "oled.contrast":
			if val == "" {
				val = "100"
			}
			b.Params["value"] = val
		}
		b.Type = nativeType
		if native := BlockDefByType(nativeType); native != nil {
			if strings.TrimSpace(b.Label) == "" {
				b.Label = native.Name
			}
			def = native
		}
	}
	if def.OpType != "" {
		if def.ModelKind == "module" && def.ModelName != "" {
			b.Params["module"] = def.ModelName
		}
		if def.ModelKind == "component" {
			if def.FamilyID != "" {
				b.Params["component"] = def.FamilyID
			}
			if def.ModelName != "" {
				b.Params["model"] = def.ModelName
			}
			if def.FamilyID == "oled" && def.OpType == "component.write" && strings.HasSuffix(def.Type, ".write_text") {
				ch := strings.TrimSpace(b.Params["channel"])
				if _, ok := b.Params["line"]; !ok {
					if line := oledWriteChannelLine(ch); line != "" {
						b.Params["line"] = line
					}
				}
				if _, ok := b.Params["font"]; !ok && strings.Contains(ch, "8x8") {
					b.Params["font"] = "8x8"
				}
			}
		}
	}
	if isOLEDModelTextAliasDef(def) {
		oldName := def.Name
		if strings.TrimSpace(b.Params["model"]) == "" {
			b.Params["model"] = def.ModelName
		}
		if strings.TrimSpace(b.Params["text"]) == "" {
			b.Params["text"] = b.Params["value"]
		}
		b.Type = "oled.show"
		delete(b.Params, "component")
		if native := BlockDefByType("oled.show"); native != nil {
			if strings.TrimSpace(b.Label) == "" || b.Label == oldName {
				b.Label = native.Name
			}
			def = native
		}
	}
	if b.Type == "oled.show" {
		if ch := strings.TrimSpace(b.Params["channel"]); ch != "" {
			if line := oledWriteChannelLine(ch); line != "" {
				b.Params["line"] = line
			}
			if strings.Contains(ch, "8x8") {
				b.Params["font"] = "8x8"
			}
			delete(b.Params, "channel")
		}
	}
	if b.Type == "uart.send" {
		// Legacy serial blocks embedded trailing CR/LF (or literal "\r\n") in
		// the data text. Migrate that ending once into the explicit checkbox
		// params so existing projects keep the same output and new edits do not
		// double the newline.
		_, hasCR := b.Params["cr"]
		_, hasLF := b.Params["lf"]
		if !hasCR && !hasLF && b.Params["data"] != "" {
			rest, cr, lf := splitTrailingUARTRawLineEnding(b.Params["data"])
			b.Params["data"] = rest
			b.Params["cr"] = boolParamValue(cr)
			b.Params["lf"] = boolParamValue(lf)
		}
	}
	for _, pd := range def.Params {
		val := b.Params[pd.Key]
		if val == "" {
			val = pd.Default
		}
		// Legacy lorawan.* blocks without an explicit module inherit the
		// project's initialized SPI LoRa module instead of the newer Ra-08 default.
		if pd.Key == "module" && strings.HasPrefix(b.Type, "lorawan"+".") && val == "Ra-08" {
			for _, r := range p.Routines {
				for _, ib := range r.Blocks {
					if blockBaseType(ib.Type) == "module.init" && strings.TrimSpace(ib.Params["module"]) != "" {
						if m := ModuleByName(ib.Params["module"]); m != nil && m.Category == "lora" {
							val = m.Name
						}
					}
				}
			}
		}
		val = normalizeParamValue(pd, val, chip, p, r)
		b.Params[pd.Key] = val
	}
	if b.Type == "module.init" {
		if m := ModuleByName(b.Params["module"]); isPan3120PModule(m) {
			// 老工程或通用 module.init 拖入 Ai-SG01-P 时 params 里可能还没有
			// cps/csd，这里补上实物默认引脚，保证 UI、校验和代码生成一致。
			for _, k := range []string{"cps", "csd"} {
				if v := strings.TrimSpace(b.Params[k]); v == "" || v == "-" {
					b.Params[k] = pan3120GcPin(b, k)
				}
			}
		}
	}
	if eb := oledEffectiveInitBlock(b); eb != nil {
		for k, v := range eb.Params {
			b.Params[k] = v
		}
	}
}

func normalizeParamValue(pd ParamDef, val string, chip *ChipSpec, p *Project, r *Routine) string {
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	switch pd.Kind {
	case "checkbox":
		return boolParamValue(parseBoolParam(val))
	case "pin":
		if strings.TrimSpace(val) == "" && strings.TrimSpace(pd.Default) == "" {
			return ""
		}
		if chip != nil {
			if chip.HasPin(val) {
				return val
			}
			// 多引脚列表（例如 "PA4,PA5,PA6,PA7"）：所有 token 都是合法引脚时
			// 保留原样，避免被 Kind=pin 的默认值归一化吞成单个 PA0。
			if strings.Contains(val, ",") {
				parts := strings.Split(val, ",")
				ok := len(parts) > 0
				for _, part := range parts {
					if token := strings.TrimSpace(part); token == "" || !chip.HasPin(token) {
						ok = false
						break
					}
				}
				if ok {
					return val
				}
			}
			key := pd.Key
			if key == "rst_n" {
				key = "rst"
			}
			if pin := chip.DefaultPinFor(key); pin != "" {
				return pin
			}
			if pd.Default != "" && chip.HasPin(pd.Default) {
				return pd.Default
			}
			if pins := chip.PinNames(); len(pins) > 0 {
				return pins[0]
			}
		}
		return val
	case "select":
		var opts []string
		if pd.Dynamic != "" && chip != nil {
			switch pd.Dynamic {
			case "uart":
				opts = chip.UART
			case "i2c":
				opts = chip.I2C
			case "spi":
				opts = chip.SPI
			case "timer":
				opts = chip.Timers
			case "adc":
				opts = chip.ADC
			}
		}
		if len(opts) == 0 {
			opts = pd.Options
		}
		if len(opts) == 0 {
			return val
		}
		for _, o := range opts {
			if o == val {
				return val
			}
		}
		if pd.Default != "" {
			for _, o := range opts {
				if o == pd.Default {
					return pd.Default
				}
			}
		}
		return opts[0]
	case "module":
		opts := ModuleNamesForCategory(pd.ModuleCat)
		if pd.ModuleCat == "all" || pd.ModuleCat == "" {
			opts = ModuleNamesForCategory("")
		}
		if len(opts) == 0 {
			return val
		}
		for _, o := range opts {
			if strings.EqualFold(o, val) {
				return o
			}
		}
		if pd.Default != "" {
			for _, o := range opts {
				if o == pd.Default {
					return o
				}
			}
		}
		return opts[0]
	case "component":
		id := ComponentIDFromChoice(val)
		if id == "" {
			id = ComponentIDFromChoice(pd.Default)
		}
		if id == "" && len(componentDB) > 0 {
			id = componentDB[0].ID
		}
		return id
	case "routine":
		if r != nil && p != nil {
			for _, rt := range p.Routines {
				if rt.ID != r.ID && (rt.ID == val || rt.Name == val) {
					return rt.ID
				}
			}
			for _, rt := range p.Routines {
				if rt.ID != r.ID {
					return rt.ID
				}
			}
		}
		return ""
	}
	return val
}

// DeepCopy returns an independent copy of the editable document. Imported
// source maps are immutable after import and are shared by reference so that
// undo snapshots stay small and fast.
func (p *Project) DeepCopy() *Project {
	files, bin, rawSrc, enc, extra, notes := p.ImportedFiles, p.ImportedBin, p.ImportedRaw, p.ImportedEncoding, p.ExtraSources, p.ImportNotes
	shallow := *p
	shallow.ImportedFiles = nil
	shallow.ImportedBin = nil
	shallow.ImportedRaw = nil
	shallow.ImportedEncoding = nil
	shallow.ExtraSources = nil
	shallow.ImportNotes = nil
	raw, _ := json.Marshal(&shallow)
	var cp Project
	_ = json.Unmarshal(raw, &cp)
	cp.ImportedFiles = files
	cp.ImportedBin = bin
	cp.ImportedRaw = rawSrc
	cp.ImportedEncoding = enc
	cp.ExtraSources = extra
	if notes != nil {
		cp.ImportNotes = append([]string{}, notes...)
	}
	if cp.Routines == nil {
		cp.Routines = []*Routine{}
	}
	cp.EnsureSettings()
	cp.NormalizeVariables()
	for _, r := range cp.Routines {
		if r.Blocks == nil {
			r.Blocks = []*Block{}
		}
		if r.Edges == nil {
			r.Edges = []Edge{}
		}
		for _, b := range r.Blocks {
			if b.Params == nil {
				b.Params = map[string]string{}
			}
		}
	}
	return &cp
}

// HistoryJSON serializes the editable document without the large immutable
// imported-source maps, keeping undo snapshots fast and small.
func (p *Project) HistoryJSON() string {
	shallow := *p
	shallow.ImportedFiles = nil
	shallow.ImportedBin = nil
	shallow.ImportedRaw = nil
	shallow.ImportedEncoding = nil
	shallow.ExtraSources = nil
	// Undo snapshots cover editable content only; chat and the operation
	// timeline live for the whole project and are preserved separately.
	shallow.History = nil
	shallow.AIChat = nil
	shallow.AIChatFlow = nil
	raw, _ := json.Marshal(&shallow)
	return string(raw)
}

func projectFromJSON(raw string) (*Project, error) {
	return projectFromJSONMode(raw, false)
}

// projectFromJSONPreserveChip parses a project without replacing an unknown
// chip with the default. Used for .tilemcu files so the caller can load the
// lazy chip catalogue chunk and retry, or report the unsupported chip instead
// of silently downgrading it.
func projectFromJSONPreserveChip(raw string) (*Project, error) {
	return projectFromJSONMode(raw, true)
}

func projectFromJSONMode(raw string, preserveChip bool) (*Project, error) {
	var p Project
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return nil, err
	}
	if p.MainRoutine == "" {
		p.MainRoutine = "main"
	}
	if len(p.Routines) == 0 {
		p.Routines = []*Routine{{ID: "main", Name: "主程序", Blocks: []*Block{}, Edges: []Edge{}}}
	}
	for _, r := range p.Routines {
		if r.Blocks == nil {
			r.Blocks = []*Block{}
		}
		if r.Edges == nil {
			r.Edges = []Edge{}
		}
		for _, b := range r.Blocks {
			if b.Params == nil {
				b.Params = map[string]string{}
			}
		}
	}
	if !preserveChip && ChipByName(p.Chip) == nil {
		p.Chip = DefaultChipName
	}
	p.EnsureSettings()
	p.NormalizeVariables()
	return &p, nil
}

func (p *Project) TotalBlocks() int {
	n := 0
	for _, r := range p.Routines {
		n += len(r.Blocks)
	}
	return n
}

func (p *Project) TotalEdges() int {
	n := 0
	for _, r := range p.Routines {
		n += len(r.Edges)
	}
	return n
}

func sanitizeCIdent(s string) string {
	var b strings.Builder
	for i, r := range s {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9' && i > 0)
		if ok {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '.' {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out != "" && out[0] >= '0' && out[0] <= '9' {
		out = "r_" + out
	}
	return out
}
