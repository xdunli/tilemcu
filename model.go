package main

import (
	"encoding/json"
	"fmt"
	"sort"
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
	ImportedEncoding map[string]string `json:"importedEncoding,omitempty"`
	ExtraSources     map[string]string `json:"extraSources,omitempty"`
	ImportNotes      []string          `json:"importNotes,omitempty"`
	Settings         ProjectSettings   `json:"settings"`
	// ExportDir remembers the last export folder so the header "导出工程"
	// button can update that folder in one click.
	ExportDir string `json:"exportDir,omitempty"`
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
}

// Block is one visual code block on a routine canvas.
type Block struct {
	ID     string            `json:"id"`
	Type   string            `json:"type"`
	Label  string            `json:"label"`
	X      float32           `json:"x"`
	Y      float32           `json:"y"`
	Params map[string]string `json:"params,omitempty"`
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

func (p *Project) NextBlockID() string {
	used := map[string]bool{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			used[b.ID] = true
		}
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("b%d", i)
		if !used[id] {
			return id
		}
	}
}

func (p *Project) NextEdgeID(r *Routine) string {
	used := map[string]bool{}
	for _, e := range r.Edges {
		used[e.ID] = true
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("e%d", i)
		if !used[id] {
			return id
		}
	}
}

// AddBlock creates a block from a block definition and appends it to r.
func (p *Project) AddBlock(r *Routine, defType string, x, y float32) *Block {
	def := BlockDefByType(defType)
	if def == nil {
		return nil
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
	NormalizeBlockParams(b, chip, p, r)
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
		ID:     p.NextBlockID(),
		Type:   src.Type,
		Label:  src.Label + " 副本",
		X:      src.X + 36,
		Y:      src.Y + 36,
		Params: map[string]string{},
	}
	for k, v := range src.Params {
		dst.Params[k] = v
	}
	r.Blocks = append(r.Blocks, dst)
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
	for _, pd := range def.Params {
		val := b.Params[pd.Key]
		if val == "" {
			val = pd.Default
		}
		val = normalizeParamValue(pd, val, chip, p, r)
		b.Params[pd.Key] = val
	}
}

func normalizeParamValue(pd ParamDef, val string, chip *ChipSpec, p *Project, r *Routine) string {
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	switch pd.Kind {
	case "pin":
		if chip != nil {
			if chip.HasPin(val) {
				return val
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
			opts = AllModuleNames()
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

// AutoLayout places blocks in layered columns following edges left to right.
func (p *Project) AutoLayout(r *Routine) {
	if r == nil || len(r.Blocks) == 0 {
		return
	}
	incoming := map[string]int{}
	adj := map[string][]string{}
	for _, e := range r.Edges {
		incoming[e.To]++
		adj[e.From] = append(adj[e.From], e.To)
	}
	level := map[string]int{}
	roots := []string{}
	for _, b := range r.Blocks {
		if incoming[b.ID] == 0 {
			roots = append(roots, b.ID)
		}
	}
	sort.Slice(roots, func(i, j int) bool {
		bi, bj := r.BlockByID(roots[i]), r.BlockByID(roots[j])
		if bi == nil || bj == nil {
			return roots[i] < roots[j]
		}
		if bi.Y != bj.Y {
			return bi.Y < bj.Y
		}
		return bi.X < bj.X
	})
	queue := append([]string{}, roots...)
	if len(queue) == 0 && len(r.Blocks) > 0 {
		queue = append(queue, r.Blocks[0].ID)
	}
	visited := map[string]bool{}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		if _, ok := level[cur]; !ok {
			// Roots were never given a level; give them column 0 before
			// propagating, otherwise they end up appended after every layer.
			level[cur] = 0
		}
		next := append([]string{}, adj[cur]...)
		bcur := r.BlockByID(cur)
		// Order branches consistently: true branch above false branch.
		if bcur != nil && len(next) > 1 {
			portOrder := map[string]int{}
			if d := BlockDefByType(bcur.Type); d != nil {
				for i, o := range d.Outputs {
					portOrder[o.ID] = i
				}
			}
			portOf := map[string]string{}
			for _, e := range r.Edges {
				if e.From == cur {
					portOf[e.To] = e.FromPort
				}
			}
			sort.SliceStable(next, func(i, j int) bool {
				return portOrder[portOf[next[i]]] < portOrder[portOf[next[j]]]
			})
		}
		for _, nb := range next {
			if _, ok := level[nb]; !ok {
				level[nb] = level[cur] + 1
			} else if level[cur]+1 > level[nb] {
				level[nb] = level[cur] + 1
			}
			queue = append(queue, nb)
		}
	}
	// Give disconnected blocks their own columns after the main graph.
	maxLevel := 0
	for _, lv := range level {
		if lv > maxLevel {
			maxLevel = lv
		}
	}
	rows := map[int]int{}
	for _, b := range r.Blocks {
		lv, ok := level[b.ID]
		if !ok {
			maxLevel++
			lv = maxLevel
			level[b.ID] = lv
		}
		// Align loop bodies one column to the right of their loop block.
		if def := BlockDefByType(b.Type); def != nil && b.Type == "flow.loop" {
			// The next levels already start one column right.
		}
		row := rows[lv]
		rows[lv]++
		b.X = float32(60 + lv*250)
		b.Y = float32(70 + row*170)
	}
	// Compact rows for levels that ended up sparse? Keep simple layered grid.
}

// DeepCopy returns an independent copy of the editable document. Imported
// source maps are immutable after import and are shared by reference so that
// undo snapshots stay small and fast.
func (p *Project) DeepCopy() *Project {
	files, bin, enc, extra, notes := p.ImportedFiles, p.ImportedBin, p.ImportedEncoding, p.ExtraSources, p.ImportNotes
	shallow := *p
	shallow.ImportedFiles = nil
	shallow.ImportedBin = nil
	shallow.ImportedEncoding = nil
	shallow.ExtraSources = nil
	shallow.ImportNotes = nil
	raw, _ := json.Marshal(&shallow)
	var cp Project
	_ = json.Unmarshal(raw, &cp)
	cp.ImportedFiles = files
	cp.ImportedBin = bin
	cp.ImportedEncoding = enc
	cp.ExtraSources = extra
	if notes != nil {
		cp.ImportNotes = append([]string{}, notes...)
	}
	if cp.Routines == nil {
		cp.Routines = []*Routine{}
	}
	cp.EnsureSettings()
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
	shallow.ImportedEncoding = nil
	shallow.ExtraSources = nil
	raw, _ := json.Marshal(&shallow)
	return string(raw)
}

func projectFromJSON(raw string) (*Project, error) {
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
	if ChipByName(p.Chip) == nil {
		p.Chip = DefaultChipName
	}
	p.EnsureSettings()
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
