//go:build !js || import_worker

package app

import (
	"errors"
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
)

// KiCad 6/7/8/9 现代工程（.kicad_sch / .kicad_pro / .kicad_pcb）的离线解析。
// 不依赖 KiCad 命令行工具：直接解析 S-expression，按符号库引脚坐标变换、
// 导线端点/节点/标签/电源符号合并网络，再复用 TileMCU 的初始化积木生成器。

type kicadNode struct {
	Atom   string
	Quoted bool
	List   []*kicadNode
}

func (n *kicadNode) head() string {
	if n == nil || len(n.List) == 0 {
		return ""
	}
	return n.List[0].Atom
}

func (n *kicadNode) atomAt(i int) string {
	if n == nil || i < 0 || i >= len(n.List) || len(n.List[i].List) > 0 {
		return ""
	}
	return n.List[i].Atom
}

func (n *kicadNode) child(name string) *kicadNode {
	if n == nil {
		return nil
	}
	for _, c := range n.List {
		if len(c.List) > 0 && c.List[0].Atom == name {
			return c
		}
	}
	return nil
}

func (n *kicadNode) children(name string) []*kicadNode {
	if n == nil {
		return nil
	}
	var out []*kicadNode
	for _, c := range n.List {
		if len(c.List) > 0 && c.List[0].Atom == name {
			out = append(out, c)
		}
	}
	return out
}

func (n *kicadNode) numAt(i int) (float64, bool) {
	s := strings.TrimSpace(n.atomAt(i))
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func (n *kicadNode) intAt(i int) int {
	v, _ := n.numAt(i)
	return int(math.Round(v))
}

// kicadParseSExpr 解析 KiCad S-expression。顶层通常只有一个列表。
func kicadParseSExpr(src string) (*kicadNode, error) {
	i := 0
	skipWS := func() {
		for i < len(src) {
			switch src[i] {
			case ' ', '\t', '\r', '\n':
				i++
			default:
				return
			}
		}
	}
	var parse func(depth int) (*kicadNode, error)
	parse = func(depth int) (*kicadNode, error) {
		if depth > 256 {
			return nil, errors.New("KiCad S-expression 嵌套过深")
		}
		skipWS()
		if i >= len(src) {
			return nil, errors.New("KiCad 文件意外结束")
		}
		switch src[i] {
		case '(':
			i++
			node := &kicadNode{}
			for {
				skipWS()
				if i >= len(src) {
					return nil, errors.New("KiCad S-expression 缺少右括号")
				}
				if src[i] == ')' {
					i++
					return node, nil
				}
				child, err := parse(depth + 1)
				if err != nil {
					return nil, err
				}
				node.List = append(node.List, child)
			}
		case ')':
			return nil, errors.New("KiCad S-expression 多余的右括号")
		case '"':
			i++
			var b strings.Builder
			for i < len(src) {
				c := src[i]
				if c == '\\' {
					i++
					if i >= len(src) {
						break
					}
					switch src[i] {
					case 'n':
						b.WriteByte('\n')
					case 'r':
						b.WriteByte('\r')
					case 't':
						b.WriteByte('\t')
					case '"', '\\':
						b.WriteByte(src[i])
					default:
						b.WriteByte(src[i])
					}
					i++
					continue
				}
				if c == '"' {
					i++
					return &kicadNode{Atom: b.String(), Quoted: true}, nil
				}
				b.WriteByte(c)
				i++
			}
			return nil, errors.New("KiCad 字符串缺少结束引号")
		default:
			start := i
			for i < len(src) {
				c := src[i]
				if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '(' || c == ')' {
					break
				}
				i++
			}
			return &kicadNode{Atom: src[start:i]}, nil
		}
	}
	root, err := parse(0)
	if err != nil {
		return nil, err
	}
	return root, nil
}

type kicadLibPin struct {
	Unit       int
	Style      int
	Number     string
	Name       string
	X, Y       float64
	Electrical string
}

type kicadLibSymbol struct {
	ID          string
	Reference   string
	Value       string
	Description string
	Extends     string
	Pins        []kicadLibPin
}

func kicadParseLibSymbol(def *kicadNode) kicadLibSymbol {
	out := kicadLibSymbol{ID: def.atomAt(1)}
	parsePin := func(pin *kicadNode, unit, style int) {
		at := pin.child("at")
		if at == nil {
			return
		}
		x, ok1 := at.numAt(1)
		y, ok2 := at.numAt(2)
		if !ok1 || !ok2 {
			return
		}
		name, number := "", ""
		if nn := pin.child("name"); nn != nil {
			name = nn.atomAt(1)
		}
		if num := pin.child("number"); num != nil {
			number = num.atomAt(1)
		}
		if number == "" && name == "" {
			return
		}
		elec := ""
		if len(pin.List) > 1 && len(pin.List[1].List) == 0 {
			elec = pin.List[1].Atom
		}
		out.Pins = append(out.Pins, kicadLibPin{Unit: unit, Style: style, Number: number, Name: name, X: x, Y: y, Electrical: elec})
	}
	for _, c := range def.List[1:] {
		if len(c.List) == 0 {
			continue
		}
		switch c.head() {
		case "property":
			key, val := c.atomAt(1), c.atomAt(2)
			switch strings.ToLower(key) {
			case "reference":
				out.Reference = val
			case "value":
				out.Value = val
			case "description", "ki_description":
				out.Description = val
			}
		case "extends":
			out.Extends = c.atomAt(1)
		case "pin":
			parsePin(c, 0, 0)
		case "symbol":
			// 子符号名形如 BNC_0_1 / STM32F103C8Tx_1_1，最后两段为 unit / body style。
			subName := c.atomAt(1)
			unit, style := 0, 0
			parts := strings.Split(subName, "_")
			if len(parts) >= 2 {
				u, err1 := strconv.Atoi(parts[len(parts)-2])
				s, err2 := strconv.Atoi(parts[len(parts)-1])
				if err1 == nil && err2 == nil {
					unit, style = u, s
				}
			}
			for _, pc := range c.List[1:] {
				if len(pc.List) > 0 && pc.head() == "pin" {
					parsePin(pc, unit, style)
				}
			}
		}
	}
	return out
}

func kicadLibPinForUnit(sym kicadLibSymbol, unit int) []kicadLibPin {
	var out []kicadLibPin
	for _, p := range sym.Pins {
		if p.Unit != 0 && p.Unit != unit {
			continue
		}
		if p.Style != 0 && p.Style != 1 {
			continue
		}
		out = append(out, p)
	}
	return out
}

func kicadRoundCoord(v float64) float64 {
	r := math.Round(v*100) / 100
	if r == 0 {
		return 0
	}
	return r
}

func kicadCoordKey(x, y float64) string {
	return fmt.Sprintf("%.2f,%.2f", kicadRoundCoord(x), kicadRoundCoord(y))
}

// kicadTransformPin 把 .kicad_sch 中内嵌 lib_symbols 的引脚坐标映射到原理图页坐标。
// 注意：原理图文件内的 lib_symbols 已经是 Y 向下坐标（与独立 .kicad_sym 库相反），
// 先按 KiCad 的旋转矩阵（逆时针为正）变换，再应用镜像：mirror x 翻转 Y、mirror y 翻转 X。
func kicadTransformPin(px, py, sx, sy, rot float64, mirror string) (float64, float64) {
	r := math.Mod(rot, 360)
	if r < 0 {
		r += 360
	}
	var c, s float64
	switch int(math.Round(r)) % 360 {
	case 0:
		c, s = 1, 0
	case 90:
		c, s = 0, 1
	case 180:
		c, s = -1, 0
	case 270:
		c, s = 0, -1
	default:
		rad := r * math.Pi / 180
		c, s = math.Cos(rad), math.Sin(rad)
	}
	x := px*c + py*s
	y := -px*s + py*c
	switch strings.ToLower(strings.TrimSpace(mirror)) {
	case "x":
		y = -y
	case "y":
		x = -x
	}
	return kicadRoundCoord(sx + x), kicadRoundCoord(sy + y)
}

type kicadPoint struct {
	X, Y float64
}

type kicadSegment struct {
	A, B kicadPoint
	IA   int
	IB   int
}

type kicadUF struct {
	parent []int
}

func (u *kicadUF) add() int {
	id := len(u.parent)
	u.parent = append(u.parent, id)
	return id
}

func (u *kicadUF) find(x int) int {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

func (u *kicadUF) union(a, b int) {
	ra, rb := u.find(a), u.find(b)
	if ra != rb {
		u.parent[rb] = ra
	}
}

type kicadLabelOnNet struct {
	Text     string
	Priority int
}

type kicadParsedSheet struct {
	Components []JLCEDAComponent
	Nets       []JLCEDANet
	Notes      []string
	Symbols    int
}

type kicadPinRef struct {
	Comp int
	Pin  int
}

func kicadParseSchFile(fileName, src string) (*kicadParsedSheet, error) {
	root, err := kicadParseSExpr(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fileName, err)
	}
	if root.head() != "kicad_sch" {
		return nil, fmt.Errorf("%s 不是 KiCad 原理图（根节点为 %s）", fileName, root.head())
	}
	out := &kicadParsedSheet{}

	// 1) 解析 lib_symbols（每个原理图页自带符号库缓存，无需安装 KiCad 库）。
	libSyms := map[string]kicadLibSymbol{}
	if libs := root.child("lib_symbols"); libs != nil {
		for _, def := range libs.children("symbol") {
			sym := kicadParseLibSymbol(def)
			if sym.ID != "" {
				libSyms[sym.ID] = sym
			}
		}
		// 解析 extends 继承（少量自定义符号会继承标准库符号）。
		for id, sym := range libSyms {
			if len(sym.Pins) > 0 || sym.Extends == "" {
				continue
			}
			baseID := sym.Extends
			if !strings.Contains(baseID, ":") {
				if prefix := strings.SplitN(id, ":", 2); len(prefix) == 2 {
					baseID = prefix[0] + ":" + baseID
				}
			}
			if base, ok := libSyms[baseID]; ok {
				sym.Pins = append(sym.Pins, base.Pins...)
				libSyms[id] = sym
			}
		}
	}

	uf := kicadUF{}
	coordIDs := map[string]int{}
	coords := []kicadPoint{}
	nodeID := func(x, y float64) int {
		x, y = kicadRoundCoord(x), kicadRoundCoord(y)
		key := kicadCoordKey(x, y)
		if id, ok := coordIDs[key]; ok {
			return id
		}
		id := uf.add()
		coordIDs[key] = id
		coords = append(coords, kicadPoint{X: x, Y: y})
		return id
	}

	var segments []kicadSegment
	wires := 0
	for _, w := range root.children("wire") {
		pts := w.child("pts")
		if pts == nil {
			continue
		}
		xy := pts.children("xy")
		if len(xy) < 2 {
			continue
		}
		x1, ok1 := xy[0].numAt(1)
		y1, ok2 := xy[0].numAt(2)
		x2, ok3 := xy[1].numAt(1)
		y2, ok4 := xy[1].numAt(2)
		if !ok1 || !ok2 || !ok3 || !ok4 {
			continue
		}
		ia, ib := nodeID(x1, y1), nodeID(x2, y2)
		uf.union(ia, ib)
		segments = append(segments, kicadSegment{A: kicadPoint{kicadRoundCoord(x1), kicadRoundCoord(y1)}, B: kicadPoint{kicadRoundCoord(x2), kicadRoundCoord(y2)}, IA: ia, IB: ib})
		wires++
	}

	labelsAt := map[int][]kicadLabelOnNet{}
	addLabel := func(text string, x, y float64, prio int) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		id := nodeID(x, y)
		labelsAt[id] = append(labelsAt[id], kicadLabelOnNet{Text: text, Priority: prio})
	}
	for _, ln := range root.children("label") {
		if at := ln.child("at"); at != nil {
			x, _ := at.numAt(1)
			y, _ := at.numAt(2)
			addLabel(ln.atomAt(1), x, y, 1)
		}
	}
	for _, ln := range root.children("global_label") {
		if at := ln.child("at"); at != nil {
			x, _ := at.numAt(1)
			y, _ := at.numAt(2)
			addLabel(ln.atomAt(1), x, y, 2)
		}
	}
	for _, ln := range root.children("hierarchical_label") {
		if at := ln.child("at"); at != nil {
			x, _ := at.numAt(1)
			y, _ := at.numAt(2)
			addLabel(ln.atomAt(1), x, y, 1)
		}
	}

	// 结点（junction）也必须进入并查集，即使它落在某条导线中部。
	for _, j := range root.children("junction") {
		if at := j.child("at"); at != nil {
			x, _ := at.numAt(1)
			y, _ := at.numAt(2)
			nodeID(x, y)
		}
	}

	type componentBuild struct {
		comp       JLCEDAComponent
		pinNodeIDs []int
	}
	var builds []componentBuild
	powerLabels := 0
	for _, symNode := range root.children("symbol") {
		libNode := symNode.child("lib_id")
		if libNode == nil {
			continue
		}
		libID := libNode.atomAt(1)
		if libID == "" {
			continue
		}
		at := symNode.child("at")
		if at == nil {
			continue
		}
		sx, okx := at.numAt(1)
		sy, oky := at.numAt(2)
		if !okx || !oky {
			continue
		}
		rot, _ := at.numAt(3)
		unit := 1
		if u := symNode.child("unit"); u != nil {
			if n := u.intAt(1); n > 0 {
				unit = n
			}
		}
		mirror := ""
		if m := symNode.child("mirror"); m != nil {
			mirror = m.atomAt(1)
		}
		props := map[string]string{}
		for _, p := range symNode.children("property") {
			props[strings.ToLower(strings.TrimSpace(p.atomAt(1)))] = strings.TrimSpace(p.atomAt(2))
		}
		ref := props["reference"]
		if ref == "" {
			// 兼容只有 instances 路径的项目。
			for _, p := range symNode.children("instances") {
				if r := kicadFindInstanceField(p, "reference"); r != "" {
					ref = r
					break
				}
			}
		}
		if dnp := symNode.child("dnp"); dnp != nil && strings.EqualFold(dnp.atomAt(1), "yes") {
			out.Notes = append(out.Notes, fmt.Sprintf("已跳过标记为 DNP 的器件 %s（%s）", ref, libID))
			continue
		}
		symDef, hasDef := libSyms[libID]
		if !hasDef {
			if i := strings.LastIndex(libID, ":"); i >= 0 {
				symDef, hasDef = libSyms[libID[i+1:]]
			}
		}
		if !hasDef {
			out.Notes = append(out.Notes, fmt.Sprintf("符号库缓存缺少 %s，已跳过 %s", libID, ref))
			continue
		}
		pins := kicadLibPinForUnit(symDef, unit)
		value := props["value"]
		if value == "" {
			value = symDef.Value
		}
		isPower := strings.HasPrefix(strings.TrimSpace(ref), "#") || strings.HasPrefix(strings.ToLower(libID), "power:")
		if isPower {
			// 电源符号：用 Value（如 GND / +3V3）作为网络名挂到它的连接点上。
			label := strings.TrimSpace(value)
			if label == "" {
				label = strings.TrimSpace(symDef.Value)
			}
			for _, p := range pins {
				px, py := kicadTransformPin(p.X, p.Y, sx, sy, rot, mirror)
				addLabel(label, px, py, 3)
				powerLabels++
			}
			continue
		}
		if ref == "" || strings.HasPrefix(ref, "?") {
			continue
		}
		desc := props["description"]
		if desc == "" {
			desc = symDef.Description
		}
		mpn := props["mpn"]
		if mpn == "" {
			mpn = props["manufacturer_part_number"]
		}
		if mpn == "" {
			mpn = props["manufacturer_part"]
		}
		device := libID
		if i := strings.LastIndex(device, ":"); i >= 0 {
			device = device[i+1:]
		}
		cb := componentBuild{
			comp: JLCEDAComponent{
				Ref: ref, Designator: ref, Name: value, Value: value,
				Device: device, Symbol: libID, Footprint: props["footprint"],
				Manufacturer: props["manufacturer"], ManufacturerPart: mpn,
				SupplierPart: props["supplier_part_number"], Description: desc,
				Pins: make([]JLCEDAPin, 0, len(pins)),
			},
			pinNodeIDs: make([]int, 0, len(pins)),
		}
		for _, p := range pins {
			px, py := kicadTransformPin(p.X, p.Y, sx, sy, rot, mirror)
			id := nodeID(px, py)
			cb.comp.Pins = append(cb.comp.Pins, JLCEDAPin{Number: p.Number, Name: p.Name, X: px, Y: py})
			cb.pinNodeIDs = append(cb.pinNodeIDs, id)
		}
		builds = append(builds, cb)
		out.Symbols++
	}

	// 2) 并查集：把点与导线中段连接起来。先按水平/垂直分桶，避免 O(N*M)。
	type hSeg struct {
		x1, x2 float64
		ia, ib int
	}
	type vSeg struct {
		y1, y2 float64
		ia, ib int
	}
	hSegs := map[string][]hSeg{}
	vSegs := map[string][]vSeg{}
	for _, s := range segments {
		if math.Abs(s.A.Y-s.B.Y) <= 0.011 {
			y := kicadRoundCoord(s.A.Y)
			x1, x2 := s.A.X, s.B.X
			if x1 > x2 {
				x1, x2 = x2, x1
			}
			hSegs[kicadCoordKey(0, y)] = append(hSegs[kicadCoordKey(0, y)], hSeg{x1: x1, x2: x2, ia: s.IA, ib: s.IB})
		} else if math.Abs(s.A.X-s.B.X) <= 0.011 {
			x := kicadRoundCoord(s.A.X)
			y1, y2 := s.A.Y, s.B.Y
			if y1 > y2 {
				y1, y2 = y2, y1
			}
			vSegs[kicadCoordKey(x, 0)] = append(vSegs[kicadCoordKey(x, 0)], vSeg{y1: y1, y2: y2, ia: s.IA, ib: s.IB})
		}
	}
	const eps = 0.011
	for id, pt := range coords {
		for _, s := range hSegs[kicadCoordKey(0, pt.Y)] {
			if pt.X >= s.x1-eps && pt.X <= s.x2+eps {
				uf.union(id, s.ia)
				uf.union(id, s.ib)
			}
		}
		for _, s := range vSegs[kicadCoordKey(pt.X, 0)] {
			if pt.Y >= s.y1-eps && pt.Y <= s.y2+eps {
				uf.union(id, s.ia)
				uf.union(id, s.ib)
			}
		}
	}

	// 3) 统计每个连通分量上的标签与引脚。
	rootByID := make([]int, len(coords))
	for id := range coords {
		rootByID[id] = uf.find(id)
	}
	labelsByRoot := map[int][]kicadLabelOnNet{}
	for id, labels := range labelsAt {
		r := uf.find(id)
		labelsByRoot[r] = append(labelsByRoot[r], labels...)
	}
	pinsByRoot := map[int][]kicadPinRef{}
	for ci := range builds {
		for pi, id := range builds[ci].pinNodeIDs {
			r := uf.find(id)
			pinsByRoot[r] = append(pinsByRoot[r], kicadPinRef{Comp: ci, Pin: pi})
		}
	}

	// 4) 为有标签/有多于一个引脚的连通分量命名并回填引脚网络。
	roots := make([]int, 0, len(pinsByRoot))
	for r := range pinsByRoot {
		roots = append(roots, r)
	}
	sort.Ints(roots)
	netSeq := 0
	netMap := map[string]*JLCEDANet{}
	netOrder := []string{}
	for _, r := range roots {
		labels := labelsByRoot[r]
		pins := pinsByRoot[r]
		if len(labels) == 0 && len(pins) < 2 {
			continue // 悬空单脚不建网络
		}
		name := ""
		isGlobalNet := false
		if len(labels) > 0 {
			sorted := append([]kicadLabelOnNet(nil), labels...)
			sort.SliceStable(sorted, func(i, j int) bool {
				if sorted[i].Priority != sorted[j].Priority {
					return sorted[i].Priority > sorted[j].Priority
				}
				return sorted[i].Text < sorted[j].Text
			})
			name = strings.TrimSpace(sorted[0].Text)
			// 局部标签只在当前原理图页内生效；全局标签与电源符号跨页合并。
			isGlobalNet = sorted[0].Priority >= 2
		}
		if name == "" {
			netSeq++
			name = fmt.Sprintf("N$%d", netSeq)
		}
		net := netMap[name]
		if net == nil {
			net = &JLCEDANet{Name: name, Global: isGlobalNet}
			netMap[name] = net
			netOrder = append(netOrder, name)
		}
		for _, pr := range pins {
			builds[pr.Comp].comp.Pins[pr.Pin].Net = name
			pinLabel := builds[pr.Comp].comp.Pins[pr.Pin].Number
			if pinLabel == "" {
				pinLabel = builds[pr.Comp].comp.Pins[pr.Pin].Name
			}
			net.Pins = append(net.Pins, builds[pr.Comp].comp.Ref+"."+pinLabel)
		}
	}
	for _, name := range netOrder {
		out.Nets = append(out.Nets, *netMap[name])
	}
	for _, cb := range builds {
		out.Components = append(out.Components, cb.comp)
	}
	out.Notes = append(out.Notes, fmt.Sprintf("%s：符号 %d 个、导线 %d 段、电源符号 %d 个", fileName, out.Symbols, wires, powerLabels))
	return out, nil
}

func kicadFindInstanceField(n *kicadNode, field string) string {
	if n == nil {
		return ""
	}
	if len(n.List) > 0 && n.List[0].Atom == field && len(n.List) > 1 {
		return n.List[1].Atom
	}
	for _, c := range n.List {
		if v := kicadFindInstanceField(c, field); v != "" {
			return v
		}
	}
	return ""
}

// extractKiCadFromFiles 从文件夹文件列表解析 KiCad 工程，并输出统一中间模型。
func extractKiCadFromFiles(displayName string, files []ImportInput) (*JLCEDAProject, error) {
	byPath := map[string]string{}
	var schPaths, proPaths []string
	pcbCount := 0
	for _, f := range files {
		p := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(f.Path, "\\", "/")), "/")
		low := strings.ToLower(p)
		switch {
		case strings.HasSuffix(low, ".kicad_sch"):
			byPath[p] = string(f.Data)
			schPaths = append(schPaths, p)
		case strings.HasSuffix(low, ".kicad_pro"):
			proPaths = append(proPaths, p)
		case strings.HasSuffix(low, ".kicad_pcb"):
			pcbCount++
		}
	}
	if len(schPaths) == 0 {
		legacy := 0
		for _, f := range files {
			if strings.EqualFold(path.Ext(f.Path), ".sch") {
				legacy++
			}
		}
		if legacy > 0 {
			return nil, errors.New("检测到 KiCad 旧版 .sch 原理图；请用 KiCad 6 或更高版本打开后「另存为 .kicad_sch」再导入")
		}
		return nil, errors.New("所选文件夹中没有找到 KiCad 原理图（*.kicad_sch）。请选择包含 .kicad_sch 的 KiCad 工程文件夹")
	}
	sort.Strings(schPaths)
	// 选择与 .kicad_pro 同名的原理图作为主页，其余按路径排序合并。
	mainSch := schPaths[0]
	projectName := ""
	if len(proPaths) > 0 {
		sort.Strings(proPaths)
		base := strings.TrimSuffix(path.Base(proPaths[0]), path.Ext(proPaths[0]))
		projectName = base
		for _, p := range schPaths {
			if strings.EqualFold(strings.TrimSuffix(path.Base(p), path.Ext(p)), base) {
				mainSch = p
				break
			}
		}
	}
	if projectName == "" {
		projectName = strings.TrimSuffix(path.Base(mainSch), path.Ext(mainSch))
	}
	if strings.TrimSpace(projectName) == "" {
		projectName = strings.TrimSpace(displayName)
	}
	doc := &JLCEDAProject{Name: projectName, Format: "kicad_sch", MainFile: mainSch, Sheets: len(schPaths), PCBCount: pcbCount}

	// 主页优先解析，确保其注释/主控优先级稳定。
	ordered := append([]string{mainSch}, make([]string, 0, len(schPaths)-1)...)
	for _, p := range schPaths {
		if p != mainSch {
			ordered = append(ordered, p)
		}
	}
	compByRef := map[string]int{}
	netByName := map[string]int{}
	for _, sp := range ordered {
		part, err := kicadParseSchFile(path.Base(sp), byPath[sp])
		if err != nil {
			return nil, err
		}
		doc.Notes = append(doc.Notes, part.Notes...)
		for _, n := range part.Nets {
			if i, exists := netByName[n.Name]; exists {
				if doc.Nets[i].Global && n.Global {
					doc.Nets[i].Pins = append(doc.Nets[i].Pins, n.Pins...)
				} else {
					// 不同原理图页的同名局部网络互不相连：为该页重命名，避免错误合并。
					pagePrefix := strings.TrimSuffix(path.Base(sp), path.Ext(sp))
					baseName := pagePrefix + "/" + n.Name
					unique := baseName
					for seq := 2; ; seq++ {
						if _, used := netByName[unique]; !used {
							break
						}
						unique = fmt.Sprintf("%s#%d", baseName, seq)
					}
					for ci := range part.Components {
						for pi := range part.Components[ci].Pins {
							if part.Components[ci].Pins[pi].Net == n.Name {
								part.Components[ci].Pins[pi].Net = unique
							}
						}
					}
					n.Name = unique
					netByName[unique] = len(doc.Nets)
					doc.Nets = append(doc.Nets, n)
				}
			} else {
				netByName[n.Name] = len(doc.Nets)
				doc.Nets = append(doc.Nets, n)
			}
		}
		// 组件在网络改名之后再写入 doc，确保引脚 Net 与网络表一致。
		for _, c := range part.Components {
			if i, exists := compByRef[c.Ref]; exists {
				// 多页工程中同一器件重复出现：只保留首次解析，合并非空引脚。
				for _, p := range c.Pins {
					merged := false
					for j := range doc.Components[i].Pins {
						if doc.Components[i].Pins[j].Number == p.Number && p.Number != "" {
							if doc.Components[i].Pins[j].Net == "" && p.Net != "" {
								doc.Components[i].Pins[j].Net = p.Net
							}
							merged = true
							break
						}
					}
					if !merged {
						doc.Components[i].Pins = append(doc.Components[i].Pins, p)
					}
				}
				continue
			}
			compByRef[c.Ref] = len(doc.Components)
			doc.Components = append(doc.Components, c)
		}
	}
	sort.Slice(doc.Components, func(i, j int) bool { return jlcRefLess(doc.Components[i].Ref, doc.Components[j].Ref) })
	if len(doc.Nets) > 200 {
		doc.Nets = doc.Nets[:200]
	}
	if len(schPaths) > 1 {
		doc.Notes = append(doc.Notes, "多页 KiCad 原理图已按页隔离局部网络，全局标签/电源网络跨页合并；层次页通过图页引脚连接的网络请在导入后核对")
	}
	jlcDetectMCU(doc)
	return doc, nil
}

// ImportKiCadProjectFromFiles 解析 KiCad 工程并生成初始化积木。
func ImportKiCadProjectFromFiles(displayName string, files []ImportInput) (*Project, *ImportReport, error) {
	doc, err := extractKiCadFromFiles(displayName, files)
	if err != nil {
		return nil, nil, err
	}
	proj, report := jlcBuildProjectFromEDA(doc)
	return proj, report, nil
}
