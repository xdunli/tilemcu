//go:build !js || import_worker

package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

// 嘉立创EDA标准版（EasyEDA Standard）原理图 JSON 解析。
//
// 支持两种导出形态：
//   - 单页原理图 JSON（顶层 head / shape）
//   - 项目 JSON（docType=5，schematics[].dataStr 内包含每页 head / shape）
//
// 标准版用 ~ 分隔的形如 W~/LIB~/P~/F~part_netLabel_* 的字符串描述图形；
// 本解析器只提取元件、引脚、导线与网络标签，不依赖嘉立创EDA客户端或 CLI。

type easyedaStdHead struct {
	DocType       string `json:"docType"`
	UUID          string `json:"uuid"`
	Title         string `json:"title"`
	EditorVersion string `json:"editorVersion"`
}

type easyedaStdSheetRaw struct {
	Head    easyedaStdHead    `json:"head"`
	Shape   []json.RawMessage `json:"shape"`
	Title   string            `json:"title"`
	DocType string            `json:"docType"`
}

type easyedaStdProjectRaw struct {
	DocType       string            `json:"docType"`
	Title         string            `json:"title"`
	EditorVersion string            `json:"editorVersion"`
	Head          *easyedaStdHead   `json:"head"`
	Shape         []json.RawMessage `json:"shape"`
	Schematics    []struct {
		DocType string          `json:"docType"`
		Title   string          `json:"title"`
		DataStr json.RawMessage `json:"dataStr"`
	} `json:"schematics"`
	Boards []json.RawMessage `json:"boards"`
}

type easyedaStdSheet struct {
	Head  easyedaStdHead
	Title string
	Shape []string
}

type easyedaStdPin struct {
	Number string
	Name   string
	X, Y   float64
}

type easyedaStdComp struct {
	Designator string
	HeadX      float64
	HeadY      float64
	Attrs      map[string]string
	ValueText  string
	Pins       []easyedaStdPin
}

func easyedaStdShapeStrings(raw []json.RawMessage) []string {
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		var s string
		if err := json.Unmarshal(r, &s); err == nil && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func easyedaStdParseSheet(raw []byte) (easyedaStdSheet, bool) {
	var sheet easyedaStdSheetRaw
	if err := json.Unmarshal(raw, &sheet); err != nil {
		return easyedaStdSheet{}, false
	}
	shape := easyedaStdShapeStrings(sheet.Shape)
	if len(shape) == 0 {
		return easyedaStdSheet{}, false
	}
	title := strings.TrimSpace(sheet.Title)
	if title == "" {
		title = strings.TrimSpace(sheet.Head.Title)
	}
	return easyedaStdSheet{Head: sheet.Head, Title: title, Shape: shape}, true
}

func easyedaStdLooksLikeJSON(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	head := raw
	if len(head) > 128*1024 {
		head = head[:128*1024]
	}
	text := string(head)
	if !strings.Contains(text, "\"docType\"") {
		return false
	}
	hasShape := strings.Contains(text, "\"shape\"")
	hasSchematics := strings.Contains(text, "\"schematics\"")
	if !hasShape && !hasSchematics {
		return false
	}
	return strings.Contains(text, "\"editorVersion\"") || strings.Contains(text, "\"canvas\"") || strings.Contains(text, "\"dataStr\"")
}

// extractEasyEDAStandardJSON 从一组文件里提取所有标准版 JSON 原理图页。
func extractEasyEDAStandardJSON(displayName string, files []ImportInput) (*JLCEDAProject, error) {
	type sheetFile struct {
		path   string
		sheets []easyedaStdSheet
		title  string
		boards int
	}
	sorted := make([]ImportInput, len(files))
	copy(sorted, files)
	sort.Slice(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i].Path) < strings.ToLower(sorted[j].Path)
	})
	var parsed []sheetFile
	for _, f := range sorted {
		p := strings.ReplaceAll(f.Path, "\\", "/")
		low := strings.ToLower(p)
		if !strings.HasSuffix(low, ".json") || !easyedaStdLooksLikeJSON(f.Data) {
			continue
		}
		var top easyedaStdProjectRaw
		if err := json.Unmarshal(f.Data, &top); err != nil {
			continue
		}
		sf := sheetFile{path: p, title: strings.TrimSpace(top.Title), boards: len(top.Boards)}
		if len(top.Schematics) > 0 {
			for _, sc := range top.Schematics {
				if len(sc.DataStr) == 0 {
					continue
				}
				if sh, ok := easyedaStdParseSheet(sc.DataStr); ok {
					if sh.Title == "" {
						sh.Title = strings.TrimSpace(sc.Title)
					}
					sf.sheets = append(sf.sheets, sh)
				}
			}
		} else if len(top.Shape) > 0 {
			// 顶层就是单页原理图（docType=1）。
			shape := easyedaStdShapeStrings(top.Shape)
			if len(shape) > 0 {
				title := sf.title
				if title == "" && top.Head != nil {
					title = strings.TrimSpace(top.Head.Title)
				}
				sf.sheets = append(sf.sheets, easyedaStdSheet{
					Head:  easyedaStdHead{DocType: top.DocType},
					Title: title,
					Shape: shape,
				})
			}
		}
		if len(sf.sheets) > 0 || sf.boards > 0 {
			parsed = append(parsed, sf)
		}
	}
	if len(parsed) == 0 {
		return nil, errors.New("没有找到可解析的嘉立创EDA标准版原理图 JSON")
	}
	name := strings.TrimSpace(displayName)
	for _, sf := range parsed {
		if sf.title != "" {
			name = sf.title
			break
		}
	}
	if name == "" {
		base := path.Base(strings.ReplaceAll(parsed[0].path, "\\", "/"))
		name = strings.TrimSuffix(base, path.Ext(base))
	}
	doc := &JLCEDAProject{Name: name, Format: "easyeda-std", MainFile: parsed[0].path}
	sheetCount := 0
	for _, sf := range parsed {
		doc.PCBCount += sf.boards
		for _, sh := range sf.sheets {
			comps, nets := parseEasyEDAStdSheet(sh.Shape)
			doc.Components = append(doc.Components, comps...)
			doc.Nets = append(doc.Nets, nets...)
			sheetCount++
		}
	}
	if sheetCount == 0 {
		return nil, errors.New("嘉立创EDA标准版 JSON 中没有找到原理图页（shape）")
	}
	doc.Sheets = sheetCount
	sort.Slice(doc.Components, func(i, j int) bool {
		return jlcRefLess(doc.Components[i].Ref, doc.Components[j].Ref)
	})
	if len(doc.Nets) > 200 {
		doc.Nets = doc.Nets[:200]
	}
	doc.Notes = append(doc.Notes, fmt.Sprintf("嘉立创EDA标准版 JSON：%d 页原理图", sheetCount))
	jlcDetectMCU(doc)
	return doc, nil
}

// easyedaStdAttrs 解析 `package`R0603`BOM_Supplier`LCSC` 形式的反引号属性表。
func easyedaStdAttrs(raw string) map[string]string {
	out := map[string]string{}
	parts := strings.Split(strings.TrimSpace(raw), "`")
	for i := 0; i+1 < len(parts); i += 2 {
		k := strings.TrimSpace(parts[i])
		v := strings.TrimSpace(parts[i+1])
		if k != "" {
			out[k] = v
		}
	}
	return out
}

func easyedaStdFieldFloat(fields []string, idx int) float64 {
	if idx < 0 || idx >= len(fields) {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(fields[idx]), 64)
	return v
}

// easyedaStdCommentText 读取 T 子图形末尾的 comment 文本（位号或参数值）。
func easyedaStdCommentText(sub string) string {
	fields := strings.Split(sub, "~")
	for i := 0; i+1 < len(fields); i++ {
		if strings.TrimSpace(fields[i]) == "comment" {
			return strings.TrimSpace(fields[i+1])
		}
	}
	return ""
}

func easyedaStdNetLabelName(shape string) (x, y float64, name string, ok bool) {
	fields := strings.Split(shape, "~")
	if len(fields) < 9 {
		return 0, 0, "", false
	}
	kind := fields[1]
	if !strings.HasPrefix(kind, "part_netLabel_") && !strings.HasPrefix(kind, "part_netFlag_") {
		return 0, 0, "", false
	}
	x = easyedaStdFieldFloat(fields, 2)
	y = easyedaStdFieldFloat(fields, 3)
	// 标准版网标第 8 段是 "<前一个坐标>^^<网络名>"，例如 -715^^SCLK。
	if idx := strings.Index(fields[8], "^^"); idx >= 0 {
		name = strings.TrimSpace(fields[8][idx+2:])
	}
	if name == "" {
		for i := 9; i < len(fields); i++ {
			if idx := strings.Index(fields[i], "^^"); idx >= 0 {
				if v := strings.TrimSpace(fields[i][idx+2:]); v != "" {
					name = v
					break
				}
			}
		}
	}
	if name == "" || strings.HasPrefix(name, "PL") || strings.HasPrefix(name, "M ") {
		return 0, 0, "", false
	}
	return x, y, name, true
}

func parseEasyEDAStdSheet(shape []string) ([]JLCEDAComponent, []JLCEDANet) {
	uf := jlcUnionFind{}
	comps := make([]easyedaStdComp, 0, 64)
	// 先读取元件和引脚（P 子图形的坐标已经是页面绝对坐标，包含旋转/镜像）。
	for _, s := range shape {
		if !strings.HasPrefix(s, "LIB~") {
			continue
		}
		parts := strings.Split(s, "#@$")
		if len(parts) == 0 {
			continue
		}
		headFields := strings.Split(parts[0], "~")
		if len(headFields) < 4 {
			continue
		}
		comp := easyedaStdComp{
			HeadX: easyedaStdFieldFloat(headFields, 1),
			HeadY: easyedaStdFieldFloat(headFields, 2),
			Attrs: easyedaStdAttrs(headFields[3]),
		}
		for _, sub := range parts[1:] {
			switch {
			case strings.HasPrefix(sub, "T~P~"):
				if comp.Designator == "" {
					comp.Designator = easyedaStdCommentText(sub)
				}
			case strings.HasPrefix(sub, "T~N~"):
				if comp.ValueText == "" {
					comp.ValueText = easyedaStdCommentText(sub)
				}
			case strings.HasPrefix(sub, "P~"):
				f := strings.Split(sub, "~")
				if len(f) < 6 {
					continue
				}
				number := strings.TrimSpace(f[3])
				if number == "" {
					continue
				}
				name := ""
				if len(f) > 14 {
					name = strings.TrimSpace(f[14])
				}
				comp.Pins = append(comp.Pins, easyedaStdPin{
					Number: number,
					Name:   name,
					X:      easyedaStdFieldFloat(f, 4),
					Y:      easyedaStdFieldFloat(f, 5),
				})
			}
		}
		if strings.TrimSpace(comp.Designator) == "" {
			continue
		}
		// 图框/标题栏的 package 为 NONE 且没有电气引脚，不作为元件导出。
		if len(comp.Pins) == 0 && (strings.EqualFold(comp.Attrs["package"], "NONE") || strings.EqualFold(comp.Designator, "A")) {
			continue
		}
		comps = append(comps, comp)
	}

	// 导线和网络标签加入并查集。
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
	for _, s := range shape {
		switch {
		case strings.HasPrefix(s, "W~"):
			f := strings.Split(s, "~")
			if len(f) < 2 {
				continue
			}
			nums := strings.Fields(f[1])
			for i := 0; i+3 < len(nums); i += 2 {
				x1, e1 := strconv.ParseFloat(nums[i], 64)
				y1, e2 := strconv.ParseFloat(nums[i+1], 64)
				x2, e3 := strconv.ParseFloat(nums[i+2], 64)
				y2, e4 := strconv.ParseFloat(nums[i+3], 64)
				if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
					continue
				}
				uf.union(jlcPointKey(x1, y1), jlcPointKey(x2, y2))
			}
		case strings.HasPrefix(s, "F~"):
			if x, y, name, ok := easyedaStdNetLabelName(s); ok {
				addLabel(x, y, name)
			}
		}
	}

	// 合并标签到网络根节点。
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
	type pinRef struct {
		compIdx int
		pinIdx  int
		key     string
	}
	pinRefs := make([]pinRef, 0, 256)
	rootPins := map[string][]string{}
	for ci := range comps {
		for pi := range comps[ci].Pins {
			pin := comps[ci].Pins[pi]
			key := jlcPointKey(pin.X, pin.Y)
			uf.find(key)
			pinRefs = append(pinRefs, pinRef{compIdx: ci, pinIdx: pi, key: key})
			rootPins[uf.find(key)] = append(rootPins[uf.find(key)], comps[ci].Designator+"."+pin.Number)
		}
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

	outComps := make([]JLCEDAComponent, 0, len(comps))
	netMap := map[string][]string{}
	for _, c := range comps {
		value := c.ValueText
		if value == "" {
			value = c.Attrs["BOM_Manufacturer Part"]
		}
		device := c.Attrs["spiceSymbolName"]
		if device == "" {
			device = c.Attrs["nameAlias"]
		}
		if device == "" {
			device = c.Attrs["package"]
		}
		symbol := c.Attrs["spiceSymbolName"]
		if symbol == "" {
			symbol = c.Attrs["spicePre"]
		}
		manufacturer := c.Attrs["BOM_Manufacturer"]
		if manufacturer == "" {
			manufacturer = c.Attrs["Manufacturer"]
		}
		mpn := c.Attrs["BOM_Manufacturer Part"]
		if mpn == "" {
			mpn = c.Attrs["Manufacturer Part"]
		}
		supplier := c.Attrs["BOM_Supplier Part"]
		if supplier == "" {
			supplier = c.Attrs["Supplier Part"]
		}
		desc := strings.TrimSpace(strings.Join([]string{c.Attrs["package"], mpn, c.Attrs["nameAlias"]}, " "))
		jc := JLCEDAComponent{
			Ref:              c.Designator,
			Designator:       c.Designator,
			Name:             c.ValueText,
			Value:            value,
			Device:           device,
			Symbol:           symbol,
			Footprint:        c.Attrs["package"],
			Manufacturer:     manufacturer,
			ManufacturerPart: mpn,
			SupplierPart:     supplier,
			Description:      desc,
		}
		if jc.Name == "" {
			jc.Name = jc.Value
		}
		if jc.Name == "" {
			jc.Name = mpn
		}
		for _, pin := range c.Pins {
			root := uf.find(jlcPointKey(pin.X, pin.Y))
			net := rootNetName[root]
			if net != "" {
				netMap[net] = append(netMap[net], jc.Ref+"."+pin.Number)
			}
			jc.Pins = append(jc.Pins, JLCEDAPin{
				Number: pin.Number,
				Name:   pin.Name,
				Net:    net,
				X:      pin.X,
				Y:      pin.Y,
			})
		}
		outComps = append(outComps, jc)
	}
	nets := make([]JLCEDANet, 0, len(netMap))
	for name, pins := range netMap {
		sort.Strings(pins)
		nets = append(nets, JLCEDANet{Name: name, Pins: pins})
	}
	sort.Slice(nets, func(i, j int) bool { return nets[i].Name < nets[j].Name })
	return outComps, nets
}
