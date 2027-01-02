//go:build !js || import_worker

package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// JLCEDA (嘉立创EDA专业版) 工程解析与积木初始化生成。
//
// 目前完整支持 .eprj3 文件夹工程：解析 *.eprj3 索引以及 sch/**/*.esch2 中的
// SYMBOL / DEVICE / SCH_PAGE 记录，按符号 PIN 变换和网络标签/导线恢复引脚网络，
// 识别主控 MCU 与外设后生成 TileMCU 初始化积木。旧版 .eprj / .eprj2（SQLite
// 单文件）和标准版工程会被识别并给出明确的转换提示。

type JLCEDAPin struct {
	Number string
	Name   string
	Net    string
	X      float64
	Y      float64
}

type JLCEDAComponent struct {
	Ref              string
	Designator       string
	Name             string
	Value            string
	Device           string
	Symbol           string
	Footprint        string
	Manufacturer     string
	ManufacturerPart string
	SupplierPart     string
	Description      string
	Pins             []JLCEDAPin
}

type JLCEDANet struct {
	Name   string
	Pins   []string
	Global bool
}

type JLCEDAProject struct {
	Name       string
	Format     string
	MainFile   string
	Sheets     int
	PCBCount   int
	Components []JLCEDAComponent
	Nets       []JLCEDANet
	MCURef     string
	MCUChip    string
	Notes      []string
}

type jlcDocHead struct {
	DocType string `json:"docType"`
	UUID    string `json:"uuid"`
}

type jlcRecord struct {
	Type string
	ID   string
	Body map[string]any
}

type jlcDoc struct {
	Head  jlcDocHead
	Recs  []jlcRecord
	Title string
	Attrs map[string]string
}

type jlcSymbolPin struct {
	ID     string
	X, Y   float64
	Rot    float64
	Number string
	Name   string
}

type jlcSymbol struct {
	Title string
	Pins  []jlcSymbolPin
}

type jlcDevice struct {
	Title string
	Attrs map[string]string
}

type jlcSheetComp struct {
	ID       string
	X, Y     float64
	Rotation float64
	Mirror   bool
	Attrs    map[string]string
	SymbolID string
	DeviceID string
	Symbol   string
	Device   string
	Pins     []jlcSymbolPin
}

var (
	jlcMCUPattern     = regexp.MustCompile(`(?i)(STM32[A-Z][0-9][A-Z0-9]{2,}|CH32[A-Z][0-9][A-Z0-9]{2,}|GD32[A-Z][0-9][A-Z0-9]{2,}|STC(?:8|12|15|32)[A-Z0-9]{2,}|ATmega[0-9A-Z]+|RP2040|NRF5[0-9A-Z]+|MSP430[0-9A-Z]+|LPC[0-9]{4}[A-Z0-9]*)`)
	jlcGPIOPattern    = regexp.MustCompile(`(?i)\b(P[A-G][0-9]{1,2})\b`)
	jlcMQPattern      = regexp.MustCompile(`(?i)\bMQ-?([0-9]{1,3}[A-Z]?)\b`)
	jlcPowerNetRegexp = regexp.MustCompile(`(?i)^(GND|AGND|DGND|VCC|VDD|VSS|VBUS|3V3|3\.3V|5V|VIN|BAT|VBTN|NRST|RESET)$`)
)

func jlcAnyString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

func jlcMapString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s := jlcAnyString(v); s != "" {
				return s
			}
		}
	}
	return ""
}

// parseJLCSourceRecords 读取 .esch2/.epcb2 的行记录：每行 `{头部}||{数据}|`。
func parseJLCSourceRecords(src string) []jlcRecord {
	out := make([]jlcRecord, 0, 1024)
	sc := bufio.NewScanner(strings.NewReader(src))
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		sep := strings.Index(line, "||")
		if sep < 0 {
			continue
		}
		var head struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}
		if err := json.Unmarshal([]byte(line[:sep]), &head); err != nil || head.Type == "" {
			continue
		}
		bodyRaw := strings.TrimSpace(line[sep+2:])
		bodyRaw = strings.TrimSuffix(bodyRaw, "|")
		var body map[string]any
		if bodyRaw != "" {
			_ = json.Unmarshal([]byte(bodyRaw), &body)
		}
		out = append(out, jlcRecord{Type: head.Type, ID: head.ID, Body: body})
	}
	return out
}

func splitJLCDocs(records []jlcRecord) []*jlcDoc {
	docs := make([]*jlcDoc, 0, 16)
	var cur *jlcDoc
	for _, r := range records {
		if r.Type == "DOCHEAD" && r.Body != nil {
			cur = &jlcDoc{
				Head: jlcDocHead{
					DocType: jlcAnyString(r.Body["docType"]),
					UUID:    jlcAnyString(r.Body["uuid"]),
				},
				Attrs: map[string]string{},
			}
			docs = append(docs, cur)
			continue
		}
		if cur == nil {
			continue
		}
		if r.Type == "META" && r.Body != nil {
			if title := jlcAnyString(r.Body["title"]); title != "" {
				cur.Title = title
			}
			if attrs, ok := r.Body["attributes"].(map[string]any); ok {
				for k, v := range attrs {
					cur.Attrs[k] = jlcAnyString(v)
				}
			}
			continue
		}
		cur.Recs = append(cur.Recs, r)
	}
	return docs
}

func jlcAttrsByParent(doc *jlcDoc) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, r := range doc.Recs {
		if r.Type != "ATTR" || r.Body == nil {
			continue
		}
		pid := jlcAnyString(r.Body["parentId"])
		if pid == "" {
			continue
		}
		key := jlcAnyString(r.Body["key"])
		if key == "" {
			continue
		}
		if out[pid] == nil {
			out[pid] = map[string]string{}
		}
		out[pid][key] = jlcAnyString(r.Body["value"])
	}
	return out
}

func jlcParseSymbolsAndDevices(doc *jlcDoc) (map[string]jlcSymbol, map[string]jlcDevice) {
	symbols := map[string]jlcSymbol{}
	devices := map[string]jlcDevice{}
	attrsByParent := jlcAttrsByParent(doc)
	switch doc.Head.DocType {
	case "SYMBOL":
		sym := jlcSymbol{Title: doc.Title}
		for _, r := range doc.Recs {
			if r.Type != "PIN" || r.Body == nil {
				continue
			}
			attrs := attrsByParent[r.ID]
			pin := jlcSymbolPin{
				ID:     r.ID,
				X:      jlcFloat(r.Body["x"]),
				Y:      jlcFloat(r.Body["y"]),
				Rot:    jlcFloat(r.Body["rotation"]),
				Number: attrs["Pin Number"],
				Name:   attrs["Pin Name"],
			}
			if pin.Number == "" {
				pin.Number = jlcAnyString(r.Body["number"])
			}
			sym.Pins = append(sym.Pins, pin)
		}
		symbols[doc.Head.UUID] = sym
	case "DEVICE":
		devices[doc.Head.UUID] = jlcDevice{Title: doc.Title, Attrs: doc.Attrs}
	}
	return symbols, devices
}

func jlcFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	case json.Number:
		f, _ := t.Float64()
		return f
	default:
		return 0
	}
}

func jlcBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(t, "true") || t == "1"
	case float64:
		return t != 0
	default:
		return false
	}
}

type jlcPoint struct {
	x, y float64
}

func jlcPointKey(x, y float64) string {
	// 原理图坐标以 mil 为单位，保留 0.01 精度避免浮点误差。
	return fmt.Sprintf("%.2f,%.2f", x, y)
}

type jlcUnionFind map[string]string

func (u jlcUnionFind) find(k string) string {
	if _, ok := u[k]; !ok {
		u[k] = k
		return k
	}
	for u[k] != k {
		u[k] = u[u[k]]
		k = u[k]
	}
	return k
}

func (u jlcUnionFind) union(a, b string) {
	ra, rb := u.find(a), u.find(b)
	if ra != rb {
		u[rb] = ra
	}
}

// jlcTransformPin 将符号局部引脚坐标变换到原理图页面坐标。
func jlcTransformPin(c jlcSheetComp, px, py float64) (float64, float64) {
	x, y := px, py
	if c.Mirror {
		x = -x
	}
	rot := int(c.Rotation) % 360
	if rot < 0 {
		rot += 360
	}
	switch rot {
	case 90:
		x, y = -y, x
	case 180:
		x, y = -x, -y
	case 270:
		x, y = y, -x
	}
	return c.X + x, c.Y + y
}

func jlcIsNetPort(c jlcSheetComp) bool {
	if strings.TrimSpace(c.Attrs["Designator"]) != "" {
		return false
	}
	if strings.TrimSpace(c.Attrs["Name"]) == "" {
		return false
	}
	return strings.Contains(strings.ToLower(c.Symbol), "netport") || strings.Contains(strings.ToLower(c.Device), "netport")
}

// parseJLCSheetComponents 解析一张原理图页面，恢复元器件与引脚网络。
func parseJLCSheetComponents(doc *jlcDoc, symbols map[string]jlcSymbol, devices map[string]jlcDevice) ([]JLCEDAComponent, []JLCEDANet) {
	attrsByParent := jlcAttrsByParent(doc)
	comps := make([]jlcSheetComp, 0, 128)
	for _, r := range doc.Recs {
		if r.Type != "COMPONENT" || r.Body == nil {
			continue
		}
		attrs := attrsByParent[r.ID]
		symID := attrs["Symbol"]
		devID := attrs["Device"]
		sym := symbols[symID]
		dev := devices[devID]
		comps = append(comps, jlcSheetComp{
			ID:       r.ID,
			X:        jlcFloat(r.Body["x"]),
			Y:        jlcFloat(r.Body["y"]),
			Rotation: jlcFloat(r.Body["rotation"]),
			Mirror:   jlcBool(r.Body["isMirror"]),
			Attrs:    attrs,
			SymbolID: symID,
			DeviceID: devID,
			Symbol:   sym.Title,
			Device:   dev.Title,
			Pins:     sym.Pins,
		})
	}

	uf := jlcUnionFind{}
	labels := map[string]map[string]bool{}
	addLabel := func(x, y float64, name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		root := uf.find(jlcPointKey(x, y))
		if labels[root] == nil {
			labels[root] = map[string]bool{}
		}
		labels[root][name] = true
	}
	// 导线线段：两端点并入同一网络；零长度线段也保留锚点。
	for _, r := range doc.Recs {
		if r.Type != "LINE" || r.Body == nil {
			continue
		}
		sx, sy := jlcFloat(r.Body["startX"]), jlcFloat(r.Body["startY"])
		ex, ey := jlcFloat(r.Body["endX"]), jlcFloat(r.Body["endY"])
		uf.union(jlcPointKey(sx, sy), jlcPointKey(ex, ey))
	}

	type pinRef struct {
		compIdx int
		pinIdx  int
		key     string
	}
	pinRefs := make([]pinRef, 0, 256)
	netPorts := make([]jlcSheetComp, 0, 64)
	for i := range comps {
		c := &comps[i]
		if jlcIsNetPort(*c) {
			netPorts = append(netPorts, *c)
			addLabel(c.X, c.Y, c.Attrs["Name"])
			continue
		}
		if strings.TrimSpace(c.Attrs["Designator"]) == "" {
			continue
		}
		for pi := range c.Pins {
			x, y := jlcTransformPin(*c, c.Pins[pi].X, c.Pins[pi].Y)
			key := jlcPointKey(x, y)
			uf.find(key)
			pinRefs = append(pinRefs, pinRef{compIdx: i, pinIdx: pi, key: key})
		}
	}
	for _, n := range netPorts {
		_ = n
	}
	// 网络标签若正好落在引脚坐标上，引脚 root 与标签 root 已一致。
	rootLabels := map[string]map[string]bool{}
	for k, set := range labels {
		root := uf.find(k)
		if rootLabels[root] == nil {
			rootLabels[root] = map[string]bool{}
		}
		for name := range set {
			rootLabels[root][name] = true
		}
	}
	rootPins := map[string][]string{}
	pinNetByPos := map[string]string{}
	for _, pr := range pinRefs {
		root := uf.find(pr.key)
		comp := comps[pr.compIdx]
		pin := comp.Pins[pr.pinIdx]
		ref := comp.Attrs["Designator"]
		label := ref + "." + pin.Number
		if label == ref+"." {
			label = ref + "." + pin.Name
		}
		rootPins[root] = append(rootPins[root], label)
	}
	autoCounter := 0
	rootNetName := map[string]string{}
	for root, pinList := range rootPins {
		names := make([]string, 0, len(rootLabels[root]))
		for n := range rootLabels[root] {
			names = append(names, n)
		}
		sort.Strings(names)
		name := ""
		if len(names) > 0 {
			name = strings.Join(names, "/")
		} else if len(pinList) > 1 {
			autoCounter++
			name = fmt.Sprintf("N$%d", autoCounter)
		}
		if name != "" {
			rootNetName[root] = name
		}
	}
	for _, pr := range pinRefs {
		root := uf.find(pr.key)
		if name := rootNetName[root]; name != "" {
			pinNetByPos[pr.key+"#"+strconv.Itoa(pr.compIdx)+"#"+strconv.Itoa(pr.pinIdx)] = name
		}
	}

	netMap := map[string][]string{}
	outComps := make([]JLCEDAComponent, 0, len(comps))
	for i, c := range comps {
		if jlcIsNetPort(c) || strings.TrimSpace(c.Attrs["Designator"]) == "" {
			continue
		}
		dev := devices[c.DeviceID]
		attr := func(keys ...string) string {
			if v := jlcMapString(mapStringToAny(c.Attrs), keys...); v != "" {
				return v
			}
			return jlcMapString(mapStringToAny(dev.Attrs), keys...)
		}
		jc := JLCEDAComponent{
			Ref:              c.Attrs["Designator"],
			Designator:       c.Attrs["Designator"],
			Name:             c.Attrs["Name"],
			Value:            attr("Value", "Comment", "Part Number"),
			Device:           c.Device,
			Symbol:           c.Symbol,
			Footprint:        attr("Footprint", "Supplier Footprint", "Package"),
			Manufacturer:     attr("Manufacturer", "Mfr", "Brand"),
			ManufacturerPart: attr("Manufacturer Part", "MPN", "Mfr Part", "Part Number"),
			SupplierPart:     attr("Supplier Part", "Supplier Part #", "LCSC Part", "LCSC Part #", "LCSC Part Name"),
			Description:      attr("Description", "LCSC Part Name", "Comment", "Value"),
		}
		if jc.Name == "" {
			jc.Name = jc.Value
		}
		if jc.Name == "" {
			jc.Name = jc.Device
		}
		for pi, pin := range c.Pins {
			x, y := jlcTransformPin(c, pin.X, pin.Y)
			net := pinNetByPos[jlcPointKey(x, y)+"#"+strconv.Itoa(i)+"#"+strconv.Itoa(pi)]
			if net != "" {
				netMap[net] = append(netMap[net], jc.Ref+"."+pin.Number)
			}
			jc.Pins = append(jc.Pins, JLCEDAPin{Number: pin.Number, Name: pin.Name, Net: net, X: x, Y: y})
		}
		outComps = append(outComps, jc)
	}
	nets := make([]JLCEDANet, 0, len(netMap))
	for name, pins := range netMap {
		sort.Strings(pins)
		nets = append(nets, JLCEDANet{Name: name, Pins: pins})
	}
	sort.Slice(nets, func(i, j int) bool { return nets[i].Name < nets[j].Name })
	sort.Slice(outComps, func(i, j int) bool { return outComps[i].Ref < outComps[j].Ref })
	return outComps, nets
}

func mapStringToAny(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func jlcNaturalRefLess(a, b string) bool {
	pa := regexp.MustCompile(`([A-Za-z]+)(\d+)`).FindStringSubmatch(a)
	pb := regexp.MustCompile(`([A-Za-z]+)(\d+)`).FindStringSubmatch(b)
	if len(pa) == 3 && len(pb) == 3 && strings.EqualFold(pa[1], pb[1]) {
		na, _ := strconv.Atoi(pa[2])
		nb, _ := strconv.Atoi(pb[2])
		if na != nb {
			return na < nb
		}
	}
	return a < b
}

var jlcRefNumber = regexp.MustCompile(`^([A-Za-z]+)(\d+)$`)

func jlcRefLess(a, b string) bool {
	ma, mb := jlcRefNumber.FindStringSubmatch(a), jlcRefNumber.FindStringSubmatch(b)
	if len(ma) == 3 && len(mb) == 3 && strings.EqualFold(ma[1], mb[1]) {
		na, _ := strconv.Atoi(ma[2])
		nb, _ := strconv.Atoi(mb[2])
		if na != nb {
			return na < nb
		}
	}
	return a < b
}

// extractJLCEDAFromFiles 解析 .eprj3 文件夹（浏览器导入与桌面导入共用）。
func extractJLCEDAFromFiles(displayName string, files []ImportInput) (*JLCEDAProject, error) {
	byPath := make(map[string]string, len(files))
	for _, f := range files {
		p := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(f.Path, "\\", "/")), "/")
		byPath[p] = string(f.Data)
	}
	if len(byPath) == 0 {
		return nil, errors.New("没有可读取的工程文件")
	}
	eprj3Path, eprj3Raw, eprj2Path, sqlitePath, stdJSONPath := "", "", "", "", ""
	for p := range byPath {
		low := strings.ToLower(p)
		switch {
		case strings.HasSuffix(low, ".eprj3") && (eprj3Path == "" || len(p) < len(eprj3Path)):
			eprj3Path, eprj3Raw = p, byPath[p]
		case strings.HasSuffix(low, ".eprj2") && eprj2Path == "":
			eprj2Path = p
		case strings.HasSuffix(low, ".eprj") && sqlitePath == "":
			sqlitePath = p
		case strings.HasSuffix(low, ".json") && easyedaStdLooksLikeJSON([]byte(byPath[p])) && stdJSONPath == "":
			stdJSONPath = p
		}
	}
	if eprj3Path == "" {
		switch {
		case eprj2Path != "" || sqlitePath != "":
			return nil, errors.New("检测到旧版嘉立创EDA专业版 SQLite 工程（.eprj/.eprj2），当前版本支持文件夹化的 .eprj3 与标准版 JSON 原理图；请用嘉立创EDA专业版打开后「另存为/导出为 .eprj3 文件夹工程」再导入")
		case stdJSONPath != "":
			return extractEasyEDAStandardJSON(displayName, files)
		default:
			return nil, errors.New("所选文件夹中没有找到嘉立创EDA工程索引（.eprj3 / .eprj2 / .eprj 或标准版原理图 JSON）；如为 KiCad 工程请确认包含 .kicad_sch 文件")
		}
	}
	var index struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal([]byte(eprj3Raw), &index)
	name := strings.TrimSpace(index.Name)
	if name == "" {
		base := path.Base(eprj3Path)
		name = strings.TrimSuffix(base, path.Ext(base))
	}
	if strings.TrimSpace(displayName) != "" && name == "" {
		name = displayName
	}
	doc := &JLCEDAProject{Name: name, Format: "eprj3", MainFile: eprj3Path}
	symbols := map[string]jlcSymbol{}
	devices := map[string]jlcDevice{}
	var sheetDocs []*jlcDoc

	sheetPaths := make([]string, 0, 8)
	for p := range byPath {
		low := strings.ToLower(p)
		if strings.HasSuffix(low, ".epcb2") {
			doc.PCBCount++
		}
		if strings.HasSuffix(low, ".esch2") {
			sheetPaths = append(sheetPaths, p)
		}
	}
	sort.Strings(sheetPaths)
	if len(sheetPaths) == 0 {
		return nil, errors.New("工程中没有找到专业版原理图源文件（sch/*.esch2），无法提取器件与引脚网络")
	}
	for _, p := range sheetPaths {
		recs := parseJLCSourceRecords(byPath[p])
		for _, d := range splitJLCDocs(recs) {
			s, dv := jlcParseSymbolsAndDevices(d)
			for k, v := range s {
				symbols[k] = v
			}
			for k, v := range dv {
				devices[k] = v
			}
			if d.Head.DocType == "SCH_PAGE" {
				sheetDocs = append(sheetDocs, d)
			}
		}
	}
	doc.Sheets = len(sheetDocs)
	if len(sheetDocs) == 0 {
		return nil, errors.New("原理图源文件中没有找到 SCH_PAGE 页记录")
	}
	for _, sd := range sheetDocs {
		comps, nets := parseJLCSheetComponents(sd, symbols, devices)
		doc.Components = append(doc.Components, comps...)
		doc.Nets = append(doc.Nets, nets...)
	}
	sort.Slice(doc.Components, func(i, j int) bool {
		return jlcRefLess(doc.Components[i].Ref, doc.Components[j].Ref)
	})
	if len(doc.Nets) > 200 {
		doc.Nets = doc.Nets[:200]
	}
	jlcDetectMCU(doc)
	return doc, nil
}

func jlcDetectMCU(doc *JLCEDAProject) {
	bestIdx, bestScore, bestChip := -1, -1, ""
	for i := range doc.Components {
		c := &doc.Components[i]
		text := strings.ToUpper(strings.Join([]string{c.Name, c.Value, c.Device, c.Description, c.ManufacturerPart, c.Symbol}, " "))
		// NodeMCU/ESP-01 等无线模组会匹配 ESP 系列，但不应盖过主板 STM32/CH32 等主控。
		isModule := strings.Contains(text, "NODEMCU") || strings.Contains(text, "ESP-01") || strings.Contains(text, "ESP8266MOD") || strings.Contains(text, "ESP-12")
		matches := jlcMCUPattern.FindAllString(text, -1)
		if len(matches) == 0 {
			continue
		}
		cand := ""
		for _, m := range matches {
			up := strings.ToUpper(m)
			if strings.HasPrefix(up, "ESP") && (isModule || strings.HasPrefix(strings.ToUpper(c.Designator), "U")) {
				// ESP 模组只有在没有 MCU 候选时才作为主控。
				if cand == "" {
					cand = up
				}
				continue
			}
			cand = up
			break
		}
		if cand == "" {
			continue
		}
		score := len(c.Pins) * 10
		if strings.HasPrefix(cand, "STM32") || strings.HasPrefix(cand, "CH32") || strings.HasPrefix(cand, "GD32") || strings.HasPrefix(cand, "STC") {
			score += 100
		}
		if isModule {
			score -= 200
		}
		if score > bestScore {
			bestScore, bestChip, bestIdx = score, cand, i
		}
	}
	if bestIdx < 0 {
		doc.Notes = append(doc.Notes, "未识别到明确的主控 MCU 型号，将使用默认芯片，请在工程顶部核对/切换芯片")
		return
	}
	doc.MCURef = doc.Components[bestIdx].Ref
	doc.MCUChip = bestChip
	doc.Notes = append(doc.Notes, fmt.Sprintf("主控：%s（%s，%d 个引脚）", bestChip, doc.MCURef, len(doc.Components[bestIdx].Pins)))
}

func jlcNormalizeChip(cand string) string {
	cand = strings.ToUpper(strings.TrimSpace(cand))
	if cand == "" {
		return DefaultChipName
	}
	if ChipByName(cand) != nil {
		return cand
	}
	// 尝试还原常见封装后缀，例如 STM32F103C8T6 / STM32F103C8T6TR。
	if i := strings.Index(cand, "STM32F103C8"); i >= 0 {
		return "STM32F103C8T6"
	}
	// 未知型号如果不在芯片库中，保留默认芯片避免 NewProject 回退得不明不白。
	if ChipByName(DefaultChipName) != nil {
		return DefaultChipName
	}
	return cand
}

func jlcGPIOPinName(name string) string {
	m := jlcGPIOPattern.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(name)))
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

func jlcPinLooksPowerOrNoise(net string) bool {
	return net == "" || jlcPowerNetRegexp.MatchString(net)
}

func jlcSourceLabel(doc *JLCEDAProject) string {
	if doc != nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(doc.Format)), "kicad") {
		return "KiCad"
	}
	return "嘉立创EDA"
}

// jlcBuzzerModelFromText 根据原理图上的型号/描述区分有源与无源蜂鸣器。
// 无源蜂鸣器需要方波驱动，不能按有源蜂鸣器的高电平直接驱动处理。
func jlcBuzzerModelFromText(text string) string {
	up := strings.ToUpper(text)
	if strings.Contains(text, "无源") || strings.Contains(text, "被动") || strings.Contains(text, "分体") ||
		strings.Contains(text, "压电") || strings.Contains(up, "PASSIVE") ||
		strings.Contains(up, "KY-006") || strings.Contains(up, "KY006") {
		return "无源蜂鸣器"
	}
	return "有源蜂鸣器"
}

// jlcBuildProjectFromEDA 将解析结果匹配为 TileMCU 初始化积木工程。
func jlcBuildProjectFromEDA(doc *JLCEDAProject) (*Project, *ImportReport) {
	if doc == nil {
		return nil, nil
	}
	chip := jlcNormalizeChip(doc.MCUChip)
	sourceLabel := jlcSourceLabel(doc)
	projName := strings.TrimSpace(doc.Name)
	if projName == "" {
		projName = "eda-import"
	}
	p := NewProject(projName+"-init", chip)
	p.ImportedFrom = sourceLabel + "工程"
	main := p.Main()

	mcuIndex := -1
	for i := range doc.Components {
		if doc.MCURef != "" && doc.Components[i].Ref == doc.MCURef {
			mcuIndex = i
			break
		}
	}
	netToMCUPin := map[string]string{}
	pinToNet := map[string]string{}
	if mcuIndex >= 0 {
		for _, pin := range doc.Components[mcuIndex].Pins {
			gpio := jlcGPIOPinName(pin.Name)
			if gpio == "" || jlcPinLooksPowerOrNoise(pin.Net) {
				continue
			}
			key := strings.ToUpper(strings.TrimSpace(pin.Net))
			if _, exists := netToMCUPin[key]; !exists {
				netToMCUPin[key] = gpio
			}
			pinToNet[gpio] = pin.Net
		}
	}
	// 网名本身有时就是 GPIO/EXTI 标号；也允许直接写成 PA0 / PB12。
	for _, n := range doc.Nets {
		if gpio := jlcGPIOPinName(n.Name); gpio != "" {
			if _, exists := netToMCUPin[strings.ToUpper(n.Name)]; !exists {
				netToMCUPin[strings.ToUpper(n.Name)] = gpio
			}
		}
	}
	// 从网络引脚列表里找 MCU 上的网络（兼容 MCU 引脚网络没恢复但网络名已连接的情况）。
	mcuPinForNet := func(net string) string {
		key := strings.ToUpper(strings.TrimSpace(net))
		if gpio, ok := netToMCUPin[key]; ok {
			return gpio
		}
		if gpio := jlcGPIOPinName(net); gpio != "" {
			return gpio
		}
		return ""
	}
	compPinForMCU := func(c JLCEDAComponent) (string, string) {
		// 优先数据/信号类引脚，避免把 VCC/GND 当成信号脚。
		var candidates []JLCEDAPin
		for _, pin := range c.Pins {
			if jlcPinLooksPowerOrNoise(pin.Net) {
				continue
			}
			candidates = append(candidates, pin)
		}
		for _, pin := range candidates {
			if gpio := mcuPinForNet(pin.Net); gpio != "" {
				return gpio, pin.Net
			}
		}
		return "", ""
	}
	mcuHasPin := func(pin string) bool {
		if mcuIndex < 0 {
			return true
		}
		for _, p := range doc.Components[mcuIndex].Pins {
			if strings.EqualFold(jlcGPIOPinName(p.Name), pin) {
				return true
			}
		}
		return false
	}

	added := map[string]bool{}
	nextY := float32(40)
	add := func(typ, label string, params map[string]string) *Block {
		b := p.AddBlock(main, typ, 40, nextY)
		if b == nil {
			return nil
		}
		nextY += 70
		b.Label = label
		for k, v := range params {
			b.Params[k] = v
		}
		return b
	}
	initBlocks := make([]*Block, 0, 16)
	addInit := func(key, typ, label string, params map[string]string) *Block {
		if added[key] {
			return nil
		}
		added[key] = true
		b := add(typ, label, params)
		if b != nil {
			initBlocks = append(initBlocks, b)
		}
		return b
	}

	// 先根据原理图网络 / 器件引脚识别 I2C / SPI / UART 总线，生成总线初始化块；
	// 后续器件初始化块直接复用这些已经识别出的总线，不再硬编码猜引脚。
	busInfo := edaAnalyzeBuses(doc, mcuIndex, netToMCUPin)
	for _, bus := range busInfo.Buses {
		switch bus.Kind {
		case "i2c":
			addInit("i2c:"+bus.Instance, "i2c.init", fmt.Sprintf("I2C 总线 %s (SCL %s / SDA %s)", bus.Instance, bus.Pins["scl"], bus.Pins["sda"]), map[string]string{
				"instance": bus.Instance, "speed": "100000", "mode": "自动",
				"scl": bus.Pins["scl"], "sda": bus.Pins["sda"],
			})
		case "spi":
			parts := []string{"SCK " + bus.Pins["sck"]}
			if bus.Pins["mosi"] != "" {
				parts = append(parts, "MOSI "+bus.Pins["mosi"])
			}
			if bus.Pins["miso"] != "" {
				parts = append(parts, "MISO "+bus.Pins["miso"])
			}
			if bus.Pins["cs"] != "" {
				parts = append(parts, "CS "+bus.Pins["cs"])
			}
			addInit("spi:"+bus.Instance, "spi.init", fmt.Sprintf("SPI 总线 %s (%s)", bus.Instance, strings.Join(parts, " / ")), map[string]string{
				"instance": bus.Instance, "sck": bus.Pins["sck"], "mosi": bus.Pins["mosi"],
				"miso": bus.Pins["miso"], "cs": bus.Pins["cs"],
			})
		case "uart":
			addInit("uart:"+bus.Instance, "uart.init", fmt.Sprintf("串口 %s (TX %s / RX %s)", bus.Instance, bus.Pins["tx"], bus.Pins["rx"]), map[string]string{
				"instance": bus.Instance, "baud": "115200", "tx": bus.Pins["tx"], "rx": bus.Pins["rx"],
			})
		}
	}

	// 1) 调试串口：仅当原理图没有占用 PA9/PA10 且没有识别到 USART1 时，才补默认调试串口，
	// 避免把已经接在 PA9/PA10 上的传感器或外设误判成串口而生成引脚冲突。
	mcuPinInUse := func(pin string) bool {
		if mcuIndex < 0 {
			return false
		}
		for _, p := range doc.Components[mcuIndex].Pins {
			if strings.EqualFold(jlcGPIOPinName(p.Name), pin) && strings.TrimSpace(p.Net) != "" && !jlcPinLooksPowerOrNoise(p.Net) {
				return true
			}
		}
		return false
	}
	hasUSART1 := false
	for _, bus := range busInfo.Buses {
		if bus.Kind == "uart" && bus.Instance == "USART1" {
			hasUSART1 = true
			break
		}
	}
	if mcuIndex < 0 || (mcuHasPin("PA9") && mcuHasPin("PA10") && !mcuPinInUse("PA9") && !mcuPinInUse("PA10") && !hasUSART1) {
		addInit("uart:USART1", "uart.init", "调试串口 USART1 (PA9/PA10)", map[string]string{
			"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
		})
	}

	// 2) 逐个器件匹配外设。
	keyIndex := 0
	relayIndex := 0
	componentLoop := make([]JLCEDAComponent, 0, len(doc.Components))
	for i, c := range doc.Components {
		if i != mcuIndex {
			componentLoop = append(componentLoop, c)
		}
	}
	sort.Slice(componentLoop, func(i, j int) bool { return jlcRefLess(componentLoop[i].Ref, componentLoop[j].Ref) })
	autoI2CAddrOwner := map[string]string{}
	autoUARTBusOwner := map[string]string{}
	for _, c := range componentLoop {
		text := strings.ToUpper(strings.Join([]string{c.Name, c.Value, c.Device, c.Description, c.ManufacturerPart, c.Symbol}, " "))
		gpio, net := compPinForMCU(c)
		if gpio == "" {
			// OLED 等通过 SCL/SDA 标签识别，不依赖单脚直接匹配到 MCU 的同一根网络。
			_ = net
		}
		hasSCL, hasSDA := false, false
		for _, pin := range c.Pins {
			pn := strings.ToUpper(strings.TrimSpace(pin.Name))
			if pn == "SCL" || strings.HasSuffix(pn, "_SCL") {
				hasSCL = true
			}
			if pn == "SDA" || strings.HasSuffix(pn, "_SDA") {
				hasSDA = true
			}
		}
		displayLike := strings.Contains(text, "显示") || strings.Contains(text, "屏") || strings.Contains(text, "LCD") || strings.Contains(text, "DISPLAY") || strings.Contains(text, "SCREEN")
		isOLED := strings.Contains(text, "OLED") || strings.Contains(text, "SSD1306") || strings.Contains(text, "SSD131") || strings.Contains(text, "SH110")
		spiBusForRef := busInfo.find("spi", c.Ref)
		// 通用传感器/存储器识别：SHT3x/BMP280/MPU6050/BH1750/AT24Cxx/DS3231/
		// W25Qxx/HC-SR04/DS18B20 等，按已识别总线生成带真实引脚与地址的初始化块。
		if !isOLED && !edaLooksLikeSpecificPeripheral(text) {
			if auto, ok := edaAutoResolveComponent(doc, c, &busInfo, mcuPinForNet); ok {
				if addInit("auto:"+auto.Family+":"+c.Ref, "component.init", auto.Label, auto.Params) != nil {
					doc.Notes = append(doc.Notes, fmt.Sprintf("外设 %s：%s 已映射为 %s（%s）", c.Ref, auto.Model, auto.Family, auto.BusText))
					if strings.HasPrefix(strings.ToUpper(auto.BusText), "I2C") && auto.Params["address"] != "" && auto.Params["address"] != "-" {
						key := auto.BusText + "@" + strings.ToLower(auto.Params["address"])
						if prev, exists := autoI2CAddrOwner[key]; exists {
							doc.Notes = append(doc.Notes, fmt.Sprintf("注意：%s 与 %s 在 %s 上地址同为 %s，请确认 ADDR 引脚或替换地址后再烧录", c.Ref, prev, auto.BusText, auto.Params["address"]))
						} else {
							autoI2CAddrOwner[key] = c.Ref
						}
					}
					busUpper := strings.ToUpper(auto.BusText)
					if (strings.HasPrefix(busUpper, "USART") || strings.HasPrefix(busUpper, "UART")) && auto.Params["tx"] != "" && auto.Params["rx"] != "" {
						if prev, exists := autoUARTBusOwner[busUpper]; exists {
							doc.Notes = append(doc.Notes, fmt.Sprintf("注意：%s 与 %s 共用串口 %s（TX %s / RX %s），请确认波特率一致并在主循环分时读取，避免同时阻塞", c.Ref, prev, auto.BusText, auto.Params["tx"], auto.Params["rx"]))
						} else {
							autoUARTBusOwner[busUpper] = c.Ref
						}
					}
				}
			}
		}
		switch {
		case strings.Contains(text, "DHT11") || strings.Contains(text, "DHT22") || strings.Contains(text, "AM2302") || strings.Contains(text, "AM2301"):
			if gpio == "" {
				continue
			}
			model := "DHT11"
			if strings.Contains(text, "DHT22") || strings.Contains(text, "AM2302") {
				model = "DHT22"
			}
			addInit("dht:"+gpio, "component.init", fmt.Sprintf("%s 温湿度 (%s)", model, gpio), map[string]string{
				"component": "dht", "instance": "dht_" + strings.ToLower(gpio), "model": model, "pin": gpio, "bus": "GPIO", "address": "-",
			})
		case strings.Contains(text, "MQ-2") || strings.Contains(text, "MQ-7") || strings.Contains(text, "MQ-135") || strings.Contains(text, "MQ2") || strings.Contains(text, "MQ7") || strings.Contains(text, "MQ135"):
			if gpio == "" {
				continue
			}
			model := "MQ-135"
			if m := jlcMQPattern.FindStringSubmatch(text); len(m) == 2 {
				model = "MQ-" + m[1]
			}
			inst := "mq_" + strings.ToLower(strings.ReplaceAll(model, "-", ""))
			addInit("mq:"+gpio, "component.init", fmt.Sprintf("%s 气体传感器 (%s ADC1)", model, gpio), map[string]string{
				"component": "mq_gas", "instance": inst, "model": model, "pin": gpio, "bus": "ADC1", "address": "-",
			})
		case strings.Contains(text, "YG1006") || strings.Contains(text, "火焰"):
			if gpio == "" {
				continue
			}
			addInit("flame:"+gpio, "component.init", fmt.Sprintf("火焰传感器 YG1006 (%s ADC1)", gpio), map[string]string{
				"component": "flame", "instance": "flame_" + strings.ToLower(gpio), "model": "YG1006", "pin": gpio, "bus": "ADC1", "address": "-",
			})
		case strings.Contains(text, "HC-SR501") || strings.Contains(text, "HC-SR505") || strings.Contains(text, "PIR") || strings.Contains(text, "人体"):
			if gpio == "" {
				continue
			}
			addInit("pir:"+gpio, "component.init", fmt.Sprintf("HC-SR501 人体感应 (%s)", gpio), map[string]string{
				"component": "pir", "instance": "pir_" + strings.ToLower(gpio), "model": "HC-SR501", "pin": gpio, "bus": "GPIO", "address": "-",
			})
		case isOLED && spiBusForRef != nil:
			bus := spiBusForRef
			pins := busInfo.pinsForRef("spi", c.Ref)
			if len(pins) == 0 {
				pins = bus.Pins
			}
			csPin := pins["cs"]
			addInit("oled:"+bus.Instance+":"+pins["sck"]+":"+csPin, "oled.init", fmt.Sprintf("OLED SSD1306 (%s SCK %s / MOSI %s / CS %s)", bus.Instance, pins["sck"], pins["mosi"], csPin), map[string]string{
				"instance": "ssd1306", "interface": "SPI", "bus": bus.Instance, "address": "-", "driver": "SSD1306",
				"width": "128", "height": "64", "scl": "", "sda": "", "sck": pins["sck"], "mosi": pins["mosi"], "miso": pins["miso"], "cs": csPin,
			})
			addInit("oled-font", "oled.font_chars", "按需导入 OLED 字库", map[string]string{
				"chars": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ:<>+-&.%",
			})
		case isOLED || (hasSCL && hasSDA && displayLike):
			// 名称/型号明确为 OLED，或名称含“屏/显示/LCD”且带 SCL/SDA 的显示模块
			// 才生成 OLED 初始化；此前任何带 SCL/SDA 的 U* 器件都会被当成
			// SSD1306，导致 I2C 传感器被误判。
			sclPin, sdaPin := "", ""
			if ib := busInfo.find("i2c", c.Ref); ib != nil {
				sclPin, sdaPin = ib.Pins["scl"], ib.Pins["sda"]
			}
			if sclPin == "" || sdaPin == "" {
				for _, pin := range c.Pins {
					role := edaRoleI2C(pin.Name)
					if role == "" {
						role = edaRoleI2C(pin.Net)
					}
					gpio := mcuPinForNet(pin.Net)
					if gpio == "" {
						continue
					}
					if role == "scl" && sclPin == "" {
						sclPin = gpio
					}
					if role == "sda" && sdaPin == "" {
						sdaPin = gpio
					}
				}
			}
			if sclPin == "" {
				sclPin = mcuPinForNet("SCL")
			}
			if sdaPin == "" {
				sdaPin = mcuPinForNet("SDA")
			}
			if sclPin == "" || sdaPin == "" {
				continue
			}
			bus := "I2C1"
			if found := busInfo.findByPins("i2c", map[string]string{"scl": sclPin, "sda": sdaPin}); found != nil {
				bus = found.Instance
			} else if (sclPin == "PB10" && sdaPin == "PB11") || (sclPin == "PB11" && sdaPin == "PB10") {
				bus = "I2C2"
			}
			// 兜底：确保 OLED 使用的 I2C 总线已有 i2c.init 初始化块。
			addInit("i2c:"+bus, "i2c.init", fmt.Sprintf("I2C 总线 %s (SCL %s / SDA %s)", bus, sclPin, sdaPin), map[string]string{
				"instance": bus, "speed": "100000", "mode": "自动", "scl": sclPin, "sda": sdaPin,
			})
			addInit("oled:"+sclPin+":"+sdaPin, "oled.init", fmt.Sprintf("OLED SSD1306 (%s %s/%s 0x3C)", bus, sclPin, sdaPin), map[string]string{
				"instance": "ssd1306", "interface": "I2C", "bus": bus, "address": "0x3C", "driver": "SSD1306",
				"width": "128", "height": "64", "scl": sclPin, "sda": sdaPin, "sck": "", "mosi": "", "miso": "", "cs": "",
			})
			addInit("oled-font", "oled.font_chars", "按需导入 OLED 字库", map[string]string{
				"chars": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ:<>+-&.%",
			})
		case strings.Contains(text, "ESP8266") || strings.Contains(text, "ESP-01") || strings.Contains(text, "NODEMCU") || strings.Contains(text, "ESP-12") || strings.Contains(text, "ESP8266MOD") || strings.Contains(text, "ESP32"):
			// 通过 ESP 的 TXD/RXD 引脚反查 MCU 侧串口引脚。
			txPin, rxPin := "", ""
			for _, pin := range c.Pins {
				gpio := mcuPinForNet(pin.Net)
				if gpio == "" {
					continue
				}
				pn := strings.ToUpper(pin.Name)
				switch {
				case strings.Contains(pn, "TXD") || strings.HasPrefix(pn, "TX"):
					if txPin == "" {
						txPin = gpio // ESP 的 TX 接到 MCU 的 RX
					}
				case strings.Contains(pn, "RXD") || strings.HasPrefix(pn, "RX"):
					if rxPin == "" {
						rxPin = gpio // ESP 的 RX 接到 MCU 的 TX
					}
				}
			}
			mcuTx, mcuRx := "", ""
			if txPin != "" && rxPin != "" {
				mcuTx, mcuRx = rxPin, txPin
			} else if gpio != "" {
				// 退化情况：只识别到一个网络时，根据 STM32F103 常见映射补齐同串口另一脚。
				switch gpio {
				case "PA2", "PA3":
					mcuTx, mcuRx = "PA2", "PA3"
				case "PA9", "PA10":
					mcuTx, mcuRx = "PA9", "PA10"
				}
			}
			if mcuTx == "" || mcuRx == "" {
				continue
			}
			uart := "USART2"
			if (mcuTx == "PA9" && mcuRx == "PA10") || (mcuTx == "PA10" && mcuRx == "PA9") {
				uart = "USART1"
			}
			model := "ESP-01S"
			if strings.Contains(text, "ESP32") {
				model = "ESP32"
			}
			addInit("uart:"+uart, "uart.init", fmt.Sprintf("ESP 模组串口 %s (TX %s / RX %s)", uart, mcuTx, mcuRx), map[string]string{
				"instance": uart, "baud": "115200", "tx": mcuTx, "rx": mcuRx,
			})
			compID := "esp8266"
			if strings.Contains(text, "ESP32") {
				compID = "esp32_at"
			}
			addInit("esp:"+uart, "component.init", fmt.Sprintf("%s WiFi AT 模组 (%s)", model, uart), map[string]string{
				"component": compID, "instance": "wifi_" + strings.ToLower(strings.ReplaceAll(uart, "usart", "uart")), "model": model, "pin": "-", "bus": uart, "address": "-",
			})
		case strings.Contains(text, "继电器") || strings.Contains(text, "RELAY") || strings.Contains(text, "SRD-") || strings.Contains(text, "JQC-"):
			if gpio == "" {
				continue
			}
			relayIndex++
			addInit("relay:gpio:"+gpio, "component.init", fmt.Sprintf("继电器 %d (%s)", relayIndex, gpio), map[string]string{
				"component": "relay", "instance": fmt.Sprintf("relay%d", relayIndex), "model": "继电器模块", "pin": gpio, "bus": "GPIO", "address": "-",
			})
		case strings.Contains(text, "FMQ") || strings.Contains(text, "BEEP") || strings.Contains(text, "BUZZER") || strings.Contains(text, "蜂鸣"):
			if gpio == "" {
				continue
			}
			buzzerModel := jlcBuzzerModelFromText(text)
			addInit("buzzer:gpio:"+gpio, "component.init", fmt.Sprintf("蜂鸣器 %s (%s)", buzzerModel, gpio), map[string]string{
				"component": "buzzer", "instance": "buzzer1", "model": buzzerModel, "pin": gpio, "bus": "GPIO", "address": "-",
			})
		case edaLooksLikeLEDModule(text):
			if gpio == "" {
				continue
			}
			addInit("led:"+gpio, "component.init", fmt.Sprintf("LED 指示灯 (%s)", gpio), map[string]string{
				"component": "led", "instance": "led_" + strings.ToLower(gpio), "model": "LED", "pin": gpio, "bus": "GPIO", "address": "-",
			})
		}
		_ = keyIndex
	}

	// 3) 按键 / 继电器 / 蜂鸣器常通过排针和网络标号引出，按网络名补全初始化。
	netNames := make([]string, 0, len(netToMCUPin))
	for n := range netToMCUPin {
		netNames = append(netNames, n)
	}
	sort.Strings(netNames)
	keyRe := regexp.MustCompile(`^(K|KEY)[-_]?(\d+)$`)
	relayRe := regexp.MustCompile(`^(IN|RELAY|JDQ)[-_]?(\d+)$`)
	buzzerRe := regexp.MustCompile(`^(FMQ|BEEP|BUZZER|ALARM)$`)
	mqNetRe := regexp.MustCompile(`^MQ-?([0-9]{1,3}[A-Z]?)$`)
	for _, n := range netNames {
		gpio := netToMCUPin[n]
		up := strings.ToUpper(strings.TrimSpace(n))
		switch {
		case up == "DHT11" || up == "DHT22" || up == "AM2302" || up == "AM2301":
			model := "DHT11"
			if up == "DHT22" || up == "AM2302" {
				model = "DHT22"
			}
			addInit("dht:"+gpio, "component.init", fmt.Sprintf("%s 温湿度 (%s)", model, gpio), map[string]string{
				"component": "dht", "instance": "dht_" + strings.ToLower(gpio), "model": model, "pin": gpio, "bus": "GPIO", "address": "-",
			})
		case mqNetRe.MatchString(up):
			m := mqNetRe.FindStringSubmatch(up)
			model := "MQ-" + m[1]
			addInit("mq:"+gpio, "component.init", fmt.Sprintf("%s 气体传感器 (%s ADC1)", model, gpio), map[string]string{
				"component": "mq_gas", "instance": "mq_" + strings.ToLower(strings.ReplaceAll(model, "-", "")), "model": model, "pin": gpio, "bus": "ADC1", "address": "-",
			})
		case up == "YG1006" || up == "YG1006B" || up == "FLAME":
			addInit("flame:"+gpio, "component.init", fmt.Sprintf("火焰传感器 YG1006 (%s ADC1)", gpio), map[string]string{
				"component": "flame", "instance": "flame_" + strings.ToLower(gpio), "model": "YG1006", "pin": gpio, "bus": "ADC1", "address": "-",
			})
		case up == "HCSR501" || up == "HC-SR501" || up == "HC-SR505" || up == "PIR":
			addInit("pir:"+gpio, "component.init", fmt.Sprintf("HC-SR501 人体感应 (%s)", gpio), map[string]string{
				"component": "pir", "instance": "pir_" + strings.ToLower(gpio), "model": "HC-SR501", "pin": gpio, "bus": "GPIO", "address": "-",
			})
		case keyRe.MatchString(up):
			idx := keyIndex
			keyIndex++
			addInit("key:"+up, "key.init", fmt.Sprintf("按键 %s (%s)", n, gpio), map[string]string{
				"index": strconv.Itoa(idx), "pin": gpio, "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
			})
		case relayRe.MatchString(up):
			relayIndex++
			addInit("relay:gpio:"+gpio, "component.init", fmt.Sprintf("继电器 %s (%s)", n, gpio), map[string]string{
				"component": "relay", "instance": fmt.Sprintf("relay%d", relayIndex), "model": "继电器模块", "pin": gpio, "bus": "GPIO", "address": "-",
			})
		case buzzerRe.MatchString(up):
			buzzerModel := jlcBuzzerModelFromText(n)
			addInit("buzzer:gpio:"+gpio, "component.init", fmt.Sprintf("蜂鸣器 %s (%s)", buzzerModel, gpio), map[string]string{
				"component": "buzzer", "instance": "buzzer1", "model": buzzerModel, "pin": gpio, "bus": "GPIO", "address": "-",
			})
		case (strings.HasPrefix(up, "SCL") || strings.HasPrefix(up, "SDA")) && !hasInitKeyPrefix(added, "oled:"):
			addInit("oled-check", "code.custom", "I2C 引脚核对（来自"+sourceLabel+"网络）", map[string]string{
				"code": "/* " + sourceLabel + " 网络：" + n + " -> " + gpio + "；如使用 OLED 请按实际 SCL/SDA 添加 OLED 初始化积木。 */",
			})
		}
	}

	// 4) 引脚核对表（注释块，不改变生成代码行为）。
	var pinLines []string
	pinLines = append(pinLines, fmt.Sprintf("/* %s 工程 %s 自动导入：格式 %s，%d 张原理图，%d 个元器件，%d 条网络，主控 %s（%s）。", sourceLabel, doc.Name, doc.Format, doc.Sheets, len(doc.Components), len(doc.Nets), doc.MCUChip, doc.MCURef))
	if mcuIndex >= 0 {
		for _, pin := range doc.Components[mcuIndex].Pins {
			gpio := jlcGPIOPinName(pin.Name)
			if gpio == "" || pin.Net == "" || jlcPinLooksPowerOrNoise(pin.Net) {
				continue
			}
			pinLines = append(pinLines, fmt.Sprintf(" * %s(%s) -> %s", gpio, pin.Name, pin.Net))
		}
	}
	if len(busInfo.Buses) > 0 {
		pinLines = append(pinLines, " *")
		pinLines = append(pinLines, " * 自动识别的总线：")
		for _, bus := range busInfo.Buses {
			pinLines = append(pinLines, " * - "+edaBusSummary(bus))
		}
	}
	pinLines = append(pinLines, " */")
	addInit("pin-summary", "code.custom", sourceLabel+" 导入引脚/总线核对表", map[string]string{"code": strings.Join(pinLines, "\n")})

	// 连接初始化链。
	for i := 0; i+1 < len(initBlocks); i++ {
		p.AddEdge(main, initBlocks[i].ID, "out", initBlocks[i+1].ID, "in")
	}

	// 主循环 + 1s 延时，形成可直接编译的最小工程骨架。
	loop := p.AddBlock(main, "flow.loop", 420, 40)
	loop.Label = "主循环（可在积木画布继续添加业务逻辑）"
	loop.Params["condition"] = "1"
	delay := p.AddBlock(main, "flow.delay", 660, 40)
	delay.Label = "延时 1000ms"
	delay.Params["ms"] = "1000"
	p.AddEdge(main, loop.ID, "body", delay.ID, "in")
	if len(initBlocks) > 0 {
		p.AddEdge(main, initBlocks[len(initBlocks)-1].ID, "out", loop.ID, "in")
	}

	for _, n := range busInfo.Notes {
		found := false
		for _, old := range doc.Notes {
			if old == n {
				found = true
				break
			}
		}
		if !found {
			doc.Notes = append(doc.Notes, n)
		}
	}
	notes := append([]string(nil), doc.Notes...)
	notes = append(notes, fmt.Sprintf("已解析 %d 个元器件、%d 条网络，识别 %d 条总线；生成 %d 个初始化积木（不含业务逻辑）。", len(doc.Components), len(doc.Nets), len(busInfo.Buses), len(initBlocks)))
	p.ImportNotes = notes
	p.Description = fmt.Sprintf("由%s工程「%s」自动生成：主控 %s（%s），识别 %d 个元器件、%d 条网络、%d 条总线。请按需继续添加主循环业务逻辑，并在导出前核对引脚。", sourceLabel, doc.Name, doc.MCUChip, doc.MCURef, len(doc.Components), len(doc.Nets), len(busInfo.Buses))
	report := &ImportReport{
		Folder:    doc.Name,
		Chip:      chip,
		Mode:      sourceLabel + "工程",
		Routines:  len(p.Routines),
		Notes:     notes,
		FilesKept: 0,
	}
	return p, report
}

// ImportJLCEDAProjectFromFiles 从浏览器选择的文件夹文件（或测试构造的文件列表）
func hasInitKeyPrefix(added map[string]bool, prefix string) bool {
	for k := range added {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// 解析 .eprj3 并生成初始化积木工程。
func ImportJLCEDAProjectFromFiles(displayName string, files []ImportInput) (*Project, *ImportReport, error) {
	doc, err := extractJLCEDAFromFiles(displayName, files)
	if err != nil {
		return nil, nil, err
	}
	proj, report := jlcBuildProjectFromEDA(doc)
	return proj, report, nil
}
