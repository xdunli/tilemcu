//go:build !js

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func cliAsMap(v interface{}) map[string]interface{} {
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return nil
}

func cliAsSlice(v interface{}) []interface{} {
	if s, ok := v.([]interface{}); ok {
		return s
	}
	return nil
}

func cliAnyString(v interface{}) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		if math.Trunc(x) == x {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	default:
		raw, err := json.Marshal(x)
		if err == nil {
			return string(raw)
		}
		return fmt.Sprintf("%v", x)
	}
}

func cliMapString(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s := strings.TrimSpace(cliAnyString(v)); s != "" {
				return s
			}
		}
	}
	return ""
}

func cliMapBool(m map[string]interface{}, keys ...string) (bool, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if b, ok := v.(bool); ok {
				return b, true
			}
		}
	}
	return false, false
}

func cliMapFloat(m map[string]interface{}, keys ...string) (float32, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch x := v.(type) {
			case float64:
				return float32(x), true
			case json.Number:
				if f, err := x.Float64(); err == nil {
					return float32(f), true
				}
			case string:
				if f, err := strconv.ParseFloat(strings.TrimSpace(x), 32); err == nil {
					return float32(f), true
				}
			}
		}
	}
	return 0, false
}

func cliParamStringMap(v interface{}) (map[string]string, error) {
	out := map[string]string{}
	m := cliAsMap(v)
	if m == nil {
		if v == nil {
			return out, nil
		}
		return nil, fmt.Errorf("params 需要 JSON 对象（key: value）")
	}
	for k, raw := range m {
		out[k] = cliAnyString(raw)
	}
	return out, nil
}

func cliResolveDef(typeName string) *BlockDef {
	typeName = strings.TrimSpace(typeName)
	if typeName == "" {
		return nil
	}
	if def := BlockDefByType(typeName); def != nil {
		return def
	}
	for _, d := range ModelBlockDefs() {
		if d != nil && strings.EqualFold(d.Type, typeName) {
			return d
		}
	}
	return nil
}

func cliUniqueRoutineID(p *Project, base string) string {
	base = sanitizeCIdent(base)
	if base == "" {
		base = "routine"
	}
	id := base
	for i := 2; p.RoutineByID(id) != nil; i++ {
		id = fmt.Sprintf("%s_%d", base, i)
	}
	return id
}

// cliConnectEdgeChecked validates both endpoints explicitly before delegating
// to Project.AddEdge (which silently falls back to out/in on bad ports).
func cliConnectEdgeChecked(p *Project, r *Routine, fromID, fromPort, toID, toPort string) (*Edge, error) {
	if r == nil {
		return nil, fmt.Errorf("画布为空")
	}
	fb := r.BlockByID(fromID)
	if fb == nil {
		return nil, fmt.Errorf("画布 %s 中没有源积木 %q", r.ID, fromID)
	}
	tb := r.BlockByID(toID)
	if tb == nil {
		return nil, fmt.Errorf("画布 %s 中没有目标积木 %q", r.ID, toID)
	}
	if fb.ID == tb.ID {
		return nil, fmt.Errorf("不能把积木 %s 连到自己", fb.ID)
	}
	fdef := BlockDefByType(fb.Type)
	tdef := BlockDefByType(tb.Type)
	if !hasPort(fdef, true, fromPort) {
		ports := []string{}
		if fdef != nil {
			for _, pt := range fdef.Outputs {
				ports = append(ports, pt.ID+"("+pt.Name+")")
			}
		}
		return nil, fmt.Errorf("积木 %s(%s) 没有输出端点 %q（可用：%s）", fb.ID, fb.Type, fromPort, strings.Join(ports, "、"))
	}
	if !hasPort(tdef, false, toPort) {
		ports := []string{}
		if tdef != nil {
			for _, pt := range tdef.Inputs {
				ports = append(ports, pt.ID+"("+pt.Name+")")
			}
		}
		return nil, fmt.Errorf("积木 %s(%s) 没有输入端点 %q（可用：%s）", tb.ID, tb.Type, toPort, strings.Join(ports, "、"))
	}
	edge := p.AddEdge(r, fromID, fromPort, toID, toPort)
	if edge == nil {
		return nil, fmt.Errorf("连线已存在或创建失败")
	}
	return edge, nil
}

func cliResolveEdgeEndpoint(refVal, portVal interface{}, defaultPort string, idxMap map[int]string, r *Routine) (string, string, error) {
	ref := strings.TrimSpace(cliAnyString(refVal))
	port := strings.TrimSpace(cliAnyString(portVal))
	if ref == "" {
		return "", "", fmt.Errorf("连线端点缺少积木 ID")
	}
	if i := strings.Index(ref, ":"); i >= 0 {
		if port == "" {
			port = strings.TrimSpace(ref[i+1:])
		}
		ref = strings.TrimSpace(ref[:i])
	}
	if port == "" {
		port = defaultPort
	}
	if r.BlockByID(ref) == nil {
		if n, err := strconv.Atoi(ref); err == nil {
			if mapped, ok := idxMap[n]; ok && r.BlockByID(mapped) != nil {
				ref = mapped
			} else {
				ids := []string{}
				for _, b := range r.Blocks {
					if b != nil {
						ids = append(ids, fmt.Sprintf("%d=%s", len(ids), b.ID))
					}
				}
				return "", "", fmt.Errorf("找不到积木序号 %d（可用：%s）", n, strings.Join(ids, "、"))
			}
		}
	}
	if r.BlockByID(ref) == nil {
		ids := []string{}
		for _, b := range r.Blocks {
			if b != nil {
				ids = append(ids, b.ID)
			}
		}
		return "", "", fmt.Errorf("找不到积木 %q（画布 %s 可用 ID：%s）", ref, r.ID, strings.Join(ids, "、"))
	}
	return ref, port, nil
}

func cliAddEdgeFromSpec(p *Project, r *Routine, raw interface{}, idxMap map[int]string) (*Edge, error) {
	if s, ok := raw.(string); ok {
		seg := strings.SplitN(s, "->", 2)
		if len(seg) != 2 {
			seg = strings.SplitN(s, "→", 2)
		}
		if len(seg) != 2 {
			return nil, fmt.Errorf("连线字符串应为 \"from:port->to:port\"，收到 %q", s)
		}
		fromID, fromPort, err := cliResolveEdgeEndpoint(seg[0], "", "out", idxMap, r)
		if err != nil {
			return nil, err
		}
		toID, toPort, err := cliResolveEdgeEndpoint(seg[1], "", "in", idxMap, r)
		if err != nil {
			return nil, err
		}
		return cliConnectEdgeChecked(p, r, fromID, fromPort, toID, toPort)
	}
	if arr := cliAsSlice(raw); arr != nil {
		if len(arr) < 2 {
			return nil, fmt.Errorf("连线数组格式应为 [from, to, fromPort?, toPort?]")
		}
		fromID, fromPort, err := cliResolveEdgeEndpoint(arr[0], "", "out", idxMap, r)
		if err != nil {
			return nil, err
		}
		toID, toPort, err := cliResolveEdgeEndpoint(arr[1], "", "in", idxMap, r)
		if err != nil {
			return nil, err
		}
		if len(arr) >= 3 && strings.TrimSpace(cliAnyString(arr[2])) != "" {
			fromPort = strings.TrimSpace(cliAnyString(arr[2]))
		}
		if len(arr) >= 4 && strings.TrimSpace(cliAnyString(arr[3])) != "" {
			toPort = strings.TrimSpace(cliAnyString(arr[3]))
		}
		return cliConnectEdgeChecked(p, r, fromID, fromPort, toID, toPort)
	}
	m := cliAsMap(raw)
	if m == nil {
		return nil, fmt.Errorf("连线格式应为对象或数组")
	}
	fromV := m["from"]
	if fromV == nil {
		fromV = m["fromBlock"]
	}
	if fromV == nil {
		fromV = m["from_block"]
	}
	if fromV == nil {
		fromV = m["source"]
	}
	toV := m["to"]
	if toV == nil {
		toV = m["toBlock"]
	}
	if toV == nil {
		toV = m["to_block"]
	}
	if toV == nil {
		toV = m["target"]
	}
	fromPortV := m["fromPort"]
	if fromPortV == nil {
		fromPortV = m["from_port"]
	}
	if fromPortV == nil {
		fromPortV = m["sourcePort"]
	}
	if fromPortV == nil {
		fromPortV = m["outPort"]
	}
	toPortV := m["toPort"]
	if toPortV == nil {
		toPortV = m["to_port"]
	}
	if toPortV == nil {
		toPortV = m["targetPort"]
	}
	if toPortV == nil {
		toPortV = m["inPort"]
	}
	fromID, fromPort, err := cliResolveEdgeEndpoint(fromV, fromPortV, "out", idxMap, r)
	if err != nil {
		return nil, err
	}
	toID, toPort, err := cliResolveEdgeEndpoint(toV, toPortV, "in", idxMap, r)
	if err != nil {
		return nil, err
	}
	return cliConnectEdgeChecked(p, r, fromID, fromPort, toID, toPort)
}

func cliFillRoutineFromSpec(p *Project, r *Routine, spec map[string]interface{}) error {
	idxMap := map[int]string{}
	blocks := cliAsSlice(spec["blocks"])
	for i, raw := range blocks {
		bmap := cliAsMap(raw)
		if bmap == nil {
			return fmt.Errorf("画布 %s 的第 %d 个积木不是 JSON 对象", r.ID, i)
		}
		typeName := cliMapString(bmap, "type", "blockType", "block_type")
		if typeName == "" {
			return fmt.Errorf("画布 %s 的第 %d 个积木缺少 type", r.ID, i)
		}
		def := cliResolveDef(typeName)
		if def == nil {
			return fmt.Errorf("画布 %s 的第 %d 个积木类型 %q 未知（用 `tilemcu blocks 关键字 --all` 搜索）", r.ID, i, typeName)
		}
		params, err := cliParamStringMap(bmap["params"])
		if err != nil {
			return fmt.Errorf("画布 %s 的第 %d 个积木参数无效：%v", r.ID, i, err)
		}
		id := cliMapString(bmap, "id")
		label := cliMapString(bmap, "label")
		var xp, yp *float32
		if x, ok := cliMapFloat(bmap, "x"); ok {
			xv := x
			xp = &xv
		}
		if y, ok := cliMapFloat(bmap, "y"); ok {
			yv := y
			yp = &yv
		}
		b, err := cliCreateBlockInProject(p, r, def, id, label, xp, yp, params)
		if err != nil {
			return fmt.Errorf("画布 %s 的第 %d 个积木 %s 创建失败：%v", r.ID, i, typeName, err)
		}
		idxMap[i] = b.ID
	}
	edges := cliAsSlice(spec["edges"])
	for i, raw := range edges {
		if _, err := cliAddEdgeFromSpec(p, r, raw, idxMap); err != nil {
			return fmt.Errorf("画布 %s 的第 %d 条连线失败：%v", r.ID, i, err)
		}
	}
	return nil
}

func cliBuildProjectFromSpec(spec map[string]interface{}, defaultName string) (*Project, error) {
	if spec == nil {
		return nil, fmt.Errorf("工程规格需要 JSON 对象")
	}
	chipName := cliMapString(spec, "chip", "mcu")
	if chipName == "" {
		chipName = DefaultChipName
	}
	chip := ChipByName(chipName)
	if chip == nil {
		return nil, fmt.Errorf("不支持的芯片 %q；可用 `tilemcu chips %s` 搜索", chipName, chipName)
	}
	name := cliMapString(spec, "name")
	if name == "" {
		name = strings.TrimSpace(defaultName)
	}
	if name == "" {
		name = "untitled"
	}
	p := NewProject(name, chip.Name)
	p.Description = cliMapString(spec, "description")
	if target := cliMapString(spec, "target", "targetPlatform"); target != "" {
		canon := canonicalExportTarget(target)
		if !cliOptionContains(validTargetPlatforms, canon) {
			return nil, fmt.Errorf("未知导出目标 %q；可用 `tilemcu targets` 查看", target)
		}
		p.Settings.TargetPlatform = canon
	}
	if tc := cliMapString(spec, "toolchain"); tc != "" {
		v := strings.ToLower(tc)
		if !cliOptionContains(validToolchains, v) {
			return nil, fmt.Errorf("未知工具链 %q（可选：%s）", tc, strings.Join(validToolchains, " / "))
		}
		p.Settings.Toolchain = v
	}
	routineSpecs := cliAsSlice(spec["routines"])
	if len(routineSpecs) == 0 {
		// Shorthand: top-level blocks / edges belong to the main canvas.
		if spec["blocks"] != nil || spec["edges"] != nil {
			routineSpecs = []interface{}{map[string]interface{}{
				"id": "main", "name": "主程序", "blocks": spec["blocks"], "edges": spec["edges"],
			}}
		} else {
			routineSpecs = []interface{}{map[string]interface{}{"id": "main", "name": "主程序"}}
		}
	}
	p.Routines = []*Routine{}
	mainID := ""
	specMain := cliMapString(spec, "mainRoutine", "main_routine")
	for i, raw := range routineSpecs {
		rm := cliAsMap(raw)
		if rm == nil {
			return nil, fmt.Errorf("第 %d 个画布规格不是 JSON 对象", i)
		}
		rname := cliMapString(rm, "name")
		rid := cliMapString(rm, "id")
		if rid == "" {
			if i == 0 {
				if specMain != "" {
					rid = sanitizeCIdent(specMain)
				} else {
					rid = "main"
				}
			} else if rname != "" {
				rid = cliUniqueRoutineID(p, rname)
			} else {
				rid = cliUniqueRoutineID(p, "routine")
			}
		} else {
			if p.RoutineByID(rid) != nil {
				return nil, fmt.Errorf("画布 ID %q 重复", rid)
			}
		}
		if rname == "" {
			if rid == "main" {
				rname = "主程序"
			} else {
				rname = rid
			}
		}
		if i == 0 && specMain == "" {
			mainID = rid
		}
		r := &Routine{ID: rid, Name: rname, Signature: cliMapString(rm, "signature"), Blocks: []*Block{}, Edges: []Edge{}}
		p.Routines = append(p.Routines, r)
		if err := cliFillRoutineFromSpec(p, r, rm); err != nil {
			return nil, err
		}
	}
	if specMain != "" {
		found := false
		for _, r := range p.Routines {
			if strings.EqualFold(r.ID, specMain) || strings.EqualFold(r.Name, specMain) {
				mainID = r.ID
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("mainRoutine %q 不在 routines 中", specMain)
		}
	}
	p.MainRoutine = mainID
	if p.MainRoutine == "" && len(p.Routines) > 0 {
		p.MainRoutine = p.Routines[0].ID
	}
	if vars := cliAsSlice(spec["variables"]); len(vars) > 0 {
		for i, raw := range vars {
			vm := cliAsMap(raw)
			if vm == nil {
				return nil, fmt.Errorf("第 %d 个变量规格不是 JSON 对象", i)
			}
			vname := cliMapString(vm, "name")
			typ := cliMapString(vm, "type")
			init := cliAnyString(vm["init"])
			comment := cliMapString(vm, "comment")
			if _, ok := p.AddVariable(vname, typ, init, comment); !ok {
				return nil, fmt.Errorf("第 %d 个变量 %q 无效（类型支持：%s）", i, vname, strings.Join(userVarTypeOptions, " / "))
			}
		}
	}
	return p, nil
}

func cliReadJSONFile(path string) (interface{}, error) {
	var raw []byte
	var err error
	if strings.TrimSpace(path) == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	var v interface{}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("JSON 解析失败：%w", err)
	}
	if m := cliAsMap(v); m != nil {
		// Normalize json.Number recursively so helpers can treat it uniformly.
		return cliNormalizeJSON(v), nil
	}
	return cliNormalizeJSON(v), nil
}

func cliNormalizeJSON(v interface{}) interface{} {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return float64(i)
		}
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case map[string]interface{}:
		for k, vv := range x {
			x[k] = cliNormalizeJSON(vv)
		}
		return x
	case []interface{}:
		for i, vv := range x {
			x[i] = cliNormalizeJSON(vv)
		}
		return x
	default:
		return v
	}
}

func cliRunCompose(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"force": {name: "force"}, "f": {name: "force"},
		"strict": {name: "strict"}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "用法：tilemcu compose <工程规格.json> [输出.tilemcu] [--force] [--strict] [--json]")
		return 2
	}
	specPath := parsed.positionals[0]
	rawSpec, err := cliReadJSONFile(specPath)
	if err != nil {
		fmt.Fprintf(stderr, "错误：无法读取工程规格 %s：%v\n", specPath, err)
		return 1
	}
	specMap := cliAsMap(rawSpec)
	if specMap == nil {
		fmt.Fprintln(stderr, "错误：工程规格顶层必须是 JSON 对象")
		return 1
	}
	outPath := strings.TrimSpace(parsed.values["out"])
	if outPath == "" && len(parsed.positionals) >= 2 {
		outPath = strings.TrimSpace(parsed.positionals[1])
	}
	if outPath == "" {
		name := cliMapString(specMap, "name")
		if name == "" {
			name = "project"
		}
		outPath = safeFileName(name) + ".tilemcu"
	}
	outPath = EnsureTileMCUExtension(outPath)
	if _, err := os.Stat(outPath); err == nil && !cliBoolFlag(parsed, "force") {
		fmt.Fprintf(stderr, "错误：文件已存在：%s（加 --force 覆盖，旧版本会保留快照）\n", outPath)
		return 1
	}
	baseName := strings.TrimSuffix(filepath.Base(outPath), filepath.Ext(outPath))
	p, err := cliBuildProjectFromSpec(specMap, baseName)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "strict") && rep.ErrorCount > 0 {
		if cliBoolFlag(parsed, "json") {
			cliWriteJSON(stdout, map[string]interface{}{"ok": false, "strict": true, "saved": false, "validation": rep})
		} else {
			fmt.Fprintf(stderr, "错误：工程校验有 %d 个错误，未保存（加 --strict 外的默认模式可保存后继续修改）\n", rep.ErrorCount)
			for _, is := range rep.Issues {
				fmt.Fprintf(stderr, "  [%s] %s\n", is.Severity, is.Message)
			}
		}
		return 1
	}
	abs, err := filepath.Abs(outPath)
	if err == nil {
		outPath = abs
	}
	if _, _, err := SaveProjectFile(outPath, p); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	inspect := cliInspectProject(p, outPath)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"ok": true, "path": outPath, "created": true,
			"counts": inspect.Counts, "project": inspect, "validation": rep,
		})
		return 0
	}
	fmt.Fprintf(stdout, "已生成工程：%s（%d 画布 / %d 积木 / %d 连线，校验 %d 错误 %d 警告）\n",
		outPath, inspect.Counts["routines"], inspect.Counts["blocks"], inspect.Counts["edges"], rep.ErrorCount, rep.WarningCount)
	if rep.ErrorCount > 0 {
		for _, is := range rep.Issues {
			fmt.Fprintf(stdout, "  [%s] %s\n", is.Severity, is.Message)
		}
	}
	return 0
}

func cliApplySetProjectAction(p *Project, m map[string]interface{}) (string, error) {
	changes := []string{}
	if _, ok := m["name"]; ok {
		p.Name = cliMapString(m, "name")
		changes = append(changes, "name")
	}
	if _, ok := m["description"]; ok {
		p.Description = cliAnyString(m["description"])
		changes = append(changes, "description")
	}
	if v := cliMapString(m, "chip", "mcu"); v != "" {
		c := ChipByName(v)
		if c == nil {
			return "", fmt.Errorf("不支持的芯片 %q", v)
		}
		p.Chip = c.Name
		changes = append(changes, "chip="+c.Name)
	}
	if v := cliMapString(m, "target", "targetPlatform"); v != "" {
		canon := canonicalExportTarget(v)
		if !cliOptionContains(validTargetPlatforms, canon) {
			return "", fmt.Errorf("未知导出目标 %q", v)
		}
		p.Settings.TargetPlatform = canon
		changes = append(changes, "target="+canon)
	}
	if v := cliMapString(m, "toolchain"); v != "" {
		lv := strings.ToLower(v)
		if !cliOptionContains(validToolchains, lv) {
			return "", fmt.Errorf("未知工具链 %q", v)
		}
		p.Settings.Toolchain = lv
		changes = append(changes, "toolchain="+lv)
	}
	if v := cliMapString(m, "cStandard", "c_standard", "c-standard"); v != "" {
		lv := strings.ToLower(v)
		if !cliOptionContains(validCStandards, lv) {
			return "", fmt.Errorf("未知 C 标准 %q", v)
		}
		p.Settings.CStandard = lv
		changes = append(changes, "cStandard="+lv)
	}
	if v := cliMapString(m, "optLevel", "opt_level", "opt-level"); v != "" {
		if !cliOptionContains(validOptLevels, v) {
			return "", fmt.Errorf("未知优化等级 %q", v)
		}
		p.Settings.OptLevel = v
		changes = append(changes, "optLevel="+v)
	}
	return strings.Join(changes, ","), nil
}

func cliApplyOneAction(p *Project, raw interface{}, actionIndex int) (map[string]interface{}, error) {
	m := cliAsMap(raw)
	if m == nil {
		return nil, fmt.Errorf("第 %d 个操作不是 JSON 对象", actionIndex)
	}
	typ := strings.ToLower(cliMapString(m, "type", "action", "op"))
	if typ == "" {
		return nil, fmt.Errorf("第 %d 个操作缺少 type", actionIndex)
	}
	result := map[string]interface{}{"index": actionIndex, "type": typ, "ok": true}
	switch typ {
	case "add_blocks", "add_block":
		routineQuery := cliMapString(m, "routine")
		r, err := cliResolveRoutine(p, routineQuery)
		if err != nil {
			return nil, err
		}
		blockList := cliAsSlice(m["blocks"])
		if blockList == nil {
			if typ == "add_block" {
				blockList = []interface{}{m}
			} else {
				return nil, fmt.Errorf("add_blocks 需要 blocks 数组")
			}
		}
		// Build index map for this action's blocks and any existing blocks.
		idxMap := map[int]string{}
		existing := []*Block{}
		for _, b := range r.Blocks {
			if b != nil {
				existing = append(existing, b)
			}
		}
		created := []string{}
		for i, rawBlock := range blockList {
			bm := cliAsMap(rawBlock)
			if bm == nil {
				return nil, fmt.Errorf("add_blocks 第 %d 个积木不是对象", i)
			}
			typeName := cliMapString(bm, "type", "blockType", "block_type")
			def := cliResolveDef(typeName)
			if def == nil {
				return nil, fmt.Errorf("未知积木类型 %q", typeName)
			}
			params, err := cliParamStringMap(bm["params"])
			if err != nil {
				return nil, err
			}
			id := cliMapString(bm, "id")
			label := cliMapString(bm, "label")
			var xp, yp *float32
			if x, ok := cliMapFloat(bm, "x"); ok {
				xv := x
				xp = &xv
			}
			if y, ok := cliMapFloat(bm, "y"); ok {
				yv := y
				yp = &yv
			}
			b, err := cliCreateBlockInProject(p, r, def, id, label, xp, yp, params)
			if err != nil {
				return nil, fmt.Errorf("添加 %s 失败：%v", typeName, err)
			}
			created = append(created, b.ID)
			// For edge arrays inside the same action, numeric index refers to
			// the action's blocks list (or all existing blocks first).
			idxMap[i] = b.ID
		}
		_ = existing
		edgeList := cliAsSlice(m["edges"])
		for i, rawEdge := range edgeList {
			e, err := cliAddEdgeFromSpec(p, r, rawEdge, idxMap)
			if err != nil {
				return nil, fmt.Errorf("add_blocks 第 %d 条连线失败：%v", i, err)
			}
			if _, ok := result["edges"]; !ok {
				result["edges"] = []string{}
			}
			result["edges"] = append(result["edges"].([]string), e.ID)
		}
		result["routine"] = r.ID
		result["blocks"] = created
	case "update_block", "set_block", "replace_block_params":
		r, b, err := cliResolveBlock(p, cliMapString(m, "block", "id", "blockId", "block_id"), cliMapString(m, "routine"))
		if err != nil {
			return nil, err
		}
		params, err := cliParamStringMap(m["params"])
		if err != nil {
			return nil, err
		}
		if err := cliApplyParamMap(p, r, b, params, false); err != nil {
			return nil, err
		}
		if _, ok := m["label"]; ok {
			b.Label = cliMapString(m, "label")
		}
		if x, ok := cliMapFloat(m, "x"); ok {
			b.X = x
		}
		if y, ok := cliMapFloat(m, "y"); ok {
			b.Y = y
		}
		if rot, ok := cliMapFloat(m, "rotation"); ok {
			b.Rotation = ((int(rot) % 4) + 4) % 4
		}
		for _, rawKey := range cliAsSlice(m["unset"]) {
			key := strings.TrimSpace(cliAnyString(rawKey))
			if key == "" {
				continue
			}
			def := BlockDefByType(b.Type)
			pd, found, visible := cliFindParamDef(b, def, p, r, key)
			if !found || !visible || pd.Locked {
				return nil, fmt.Errorf("参数 %q 不能清除", key)
			}
			if err := cliApplyParamToBlock(p, r, b, key, pd.Default); err != nil {
				return nil, err
			}
		}
		result["routine"] = r.ID
		result["block"] = b.ID
		result["params"] = b.Params
	case "delete_blocks", "remove_block", "delete_block", "remove_blocks":
		routineQuery := cliMapString(m, "routine")
		ids := []string{}
		if id := cliMapString(m, "block", "id", "blockId", "block_id"); id != "" {
			ids = append(ids, id)
		}
		for _, rawID := range cliAsSlice(m["blocks"]) {
			if id := strings.TrimSpace(cliAnyString(rawID)); id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil, fmt.Errorf("delete_blocks 需要 block 或 blocks")
		}
		removed := []string{}
		removedEdges := []string{}
		for _, id := range ids {
			r, b, err := cliResolveBlock(p, id, routineQuery)
			if err != nil {
				return nil, err
			}
			for _, e := range r.Edges {
				if e.From == b.ID || e.To == b.ID {
					removedEdges = append(removedEdges, e.ID)
				}
			}
			if !p.RemoveBlock(r, b.ID) {
				return nil, fmt.Errorf("删除积木 %s 失败", b.ID)
			}
			removed = append(removed, b.ID)
		}
		result["blocks"] = removed
		result["edges"] = removedEdges
	case "connect":
		routineQuery := cliMapString(m, "routine")
		r, err := cliResolveRoutine(p, routineQuery)
		if err != nil {
			return nil, err
		}
		fromV := m["from"]
		if fromV == nil {
			fromV = m["fromBlock"]
		}
		toV := m["to"]
		if toV == nil {
			toV = m["toBlock"]
		}
		fromPortV := m["fromPort"]
		if fromPortV == nil {
			fromPortV = m["from_port"]
		}
		toPortV := m["toPort"]
		if toPortV == nil {
			toPortV = m["to_port"]
		}
		fromID, fromPort, err := cliResolveEdgeEndpoint(fromV, fromPortV, "out", nil, r)
		if err != nil {
			return nil, err
		}
		toID, toPort, err := cliResolveEdgeEndpoint(toV, toPortV, "in", nil, r)
		if err != nil {
			return nil, err
		}
		e, err := cliConnectEdgeChecked(p, r, fromID, fromPort, toID, toPort)
		if err != nil {
			return nil, err
		}
		result["routine"] = r.ID
		result["edge"] = map[string]interface{}{"id": e.ID, "from": e.From, "fromPort": e.FromPort, "to": e.To, "toPort": e.ToPort}
	case "disconnect":
		routineQuery := cliMapString(m, "routine")
		routines := p.Routines
		if routineQuery != "" {
			r, err := cliResolveRoutine(p, routineQuery)
			if err != nil {
				return nil, err
			}
			routines = []*Routine{r}
		}
		edgeID := cliMapString(m, "edge", "edgeId", "edge_id", "id")
		fromV := m["from"]
		if fromV == nil {
			fromV = m["fromBlock"]
		}
		toV := m["to"]
		if toV == nil {
			toV = m["toBlock"]
		}
		fromPortV := m["fromPort"]
		if fromPortV == nil {
			fromPortV = m["from_port"]
		}
		toPortV := m["toPort"]
		if toPortV == nil {
			toPortV = m["to_port"]
		}
		if edgeID == "" && fromV == nil && toV == nil {
			return nil, fmt.Errorf("disconnect 需要 edge ID 或 from/to 端点")
		}
		found := []string{}
		for _, rt := range routines {
			if rt == nil {
				continue
			}
			for _, e := range append([]Edge{}, rt.Edges...) {
				if edgeID != "" && e.ID != edgeID {
					continue
				}
				if fromV != nil {
					fid, fp, err := cliResolveEdgeEndpoint(fromV, fromPortV, "out", nil, rt)
					if err != nil || e.From != fid || e.FromPort != fp {
						continue
					}
				}
				if toV != nil {
					tid, tp, err := cliResolveEdgeEndpoint(toV, toPortV, "in", nil, rt)
					if err != nil || e.To != tid || e.ToPort != tp {
						continue
					}
				}
				p.RemoveEdge(rt, e.ID)
				found = append(found, e.ID)
			}
		}
		if len(found) == 0 {
			return nil, fmt.Errorf("没有找到匹配的连线")
		}
		result["removed"] = found
	case "add_routine":
		name := cliMapString(m, "name", "routineName")
		rid := cliMapString(m, "id", "routineId")
		if name == "" && rid == "" {
			return nil, fmt.Errorf("add_routine 需要 name 或 id")
		}
		if rid != "" && p.RoutineByID(rid) != nil {
			return nil, fmt.Errorf("画布 ID %q 已存在", rid)
		}
		if name == "" {
			name = rid
		}
		r := p.AddRoutine(name)
		if rid != "" {
			r.ID = rid
		}
		if sig := cliMapString(m, "signature"); sig != "" {
			r.Signature = sig
		}
		result["routine"] = map[string]interface{}{"id": r.ID, "name": r.Name, "signature": r.Signature}
	case "delete_routine", "remove_routine":
		q := cliMapString(m, "routine", "id", "name")
		r, err := cliResolveRoutine(p, q)
		if err != nil {
			return nil, err
		}
		if p.Main() == r || (p.MainRoutine == "" && len(p.Routines) > 0 && p.Routines[0] == r) {
			return nil, fmt.Errorf("主程序画布不能删除")
		}
		removed := r.ID
		kept := p.Routines[:0]
		for _, rt := range p.Routines {
			if rt != r {
				kept = append(kept, rt)
			}
		}
		p.Routines = kept
		result["removed"] = removed
	case "set_chip", "switch_chip":
		v := cliMapString(m, "chip", "mcu")
		c := ChipByName(v)
		if c == nil {
			return nil, fmt.Errorf("不支持的芯片 %q", v)
		}
		p.Chip = c.Name
		result["chip"] = c.Name
	case "set_project", "update_project":
		changes, err := cliApplySetProjectAction(p, m)
		if err != nil {
			return nil, err
		}
		result["changes"] = changes
	case "add_variables", "add_variable":
		list := cliAsSlice(m["variables"])
		if list == nil && m["name"] != nil {
			list = []interface{}{m}
		}
		if len(list) == 0 {
			return nil, fmt.Errorf("add_variables 需要 variables 数组")
		}
		added := []string{}
		for i, rawVar := range list {
			vm := cliAsMap(rawVar)
			if vm == nil {
				return nil, fmt.Errorf("变量第 %d 项不是对象", i)
			}
			v, ok := p.AddVariable(cliMapString(vm, "name"), cliMapString(vm, "type"), cliAnyString(vm["init"]), cliMapString(vm, "comment"))
			if !ok || v == nil {
				return nil, fmt.Errorf("变量 %q 无效", cliMapString(vm, "name"))
			}
			added = append(added, v.Name)
		}
		result["variables"] = added
	case "delete_variables", "delete_variable":
		names := []string{}
		if n := cliMapString(m, "name", "variable"); n != "" {
			names = append(names, n)
		}
		for _, rawName := range cliAsSlice(m["variables"]) {
			if n := strings.TrimSpace(cliAnyString(rawName)); n != "" {
				names = append(names, n)
			}
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("delete_variables 需要变量名")
		}
		removed := []string{}
		for _, n := range names {
			if !p.RemoveVariable(n) {
				return nil, fmt.Errorf("工程中没有变量 %q", n)
			}
			removed = append(removed, n)
		}
		result["removed"] = removed
	case "auto_layout", "layout":
		routineQuery := cliMapString(m, "routine")
		if routineQuery != "" {
			r, err := cliResolveRoutine(p, routineQuery)
			if err != nil {
				return nil, err
			}
			p.AutoLayout(r)
			result["routines"] = []string{r.ID}
		} else {
			ids := []string{}
			for _, r := range p.Routines {
				if r != nil {
					p.AutoLayout(r)
					ids = append(ids, r.ID)
				}
			}
			result["routines"] = ids
		}
	case "replace_project":
		sub := m
		if nested := cliAsMap(m["project"]); nested != nil {
			sub = nested
		}
		oldName := p.Name
		newP, err := cliBuildProjectFromSpec(sub, oldName)
		if err != nil {
			return nil, err
		}
		*p = *newP
		result["routineCount"] = len(p.Routines)
	case "set_block_params":
		r, b, err := cliResolveBlock(p, cliMapString(m, "block", "id", "blockId"), cliMapString(m, "routine"))
		if err != nil {
			return nil, err
		}
		params, err := cliParamStringMap(m["params"])
		if err != nil {
			return nil, err
		}
		if err := cliApplyParamMap(p, r, b, params, false); err != nil {
			return nil, err
		}
		result["block"] = b.ID
		result["params"] = b.Params
	default:
		return nil, fmt.Errorf("不支持的操作类型 %q（支持 add_blocks / update_block / delete_blocks / connect / disconnect / add_routine / delete_routine / set_chip / set_project / add_variables / delete_variables / auto_layout / replace_project）", typ)
	}
	return result, nil
}

func cliRunApply(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"strict": {name: "strict"}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) < 2 {
		fmt.Fprintln(stderr, "用法：tilemcu apply <工程.tilemcu> <操作.json> [--out 输出.tilemcu] [--strict] [--json]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	raw, err := cliReadJSONFile(parsed.positionals[1])
	if err != nil {
		fmt.Fprintf(stderr, "错误：无法读取操作文件 %s：%v\n", parsed.positionals[1], err)
		return 1
	}
	actions := []interface{}{}
	if arr := cliAsSlice(raw); arr != nil {
		actions = arr
	} else if m := cliAsMap(raw); m != nil {
		if a := cliAsSlice(m["actions"]); a != nil {
			actions = a
		} else if _, hasRoutines := m["routines"]; hasRoutines || m["blocks"] != nil {
			actions = []interface{}{map[string]interface{}{"type": "replace_project", "project": m}}
		} else {
			fmt.Fprintln(stderr, "错误：操作文件需要 {\"actions\": [...]} 或直接 JSON 数组")
			return 1
		}
	} else {
		fmt.Fprintln(stderr, "错误：操作文件顶层必须是对象或数组")
		return 1
	}
	if len(actions) == 0 {
		fmt.Fprintf(stderr, "错误：操作文件没有任何操作\n")
		return 1
	}
	work := p.DeepCopy()
	results := make([]map[string]interface{}, 0, len(actions))
	for i, action := range actions {
		res, err := cliApplyOneAction(work, action, i)
		if err != nil {
			if cliBoolFlag(parsed, "json") {
				cliWriteJSON(stdout, map[string]interface{}{
					"ok": false, "path": path, "saved": false, "failedAction": i, "error": err.Error(),
					"applied": len(results), "results": results,
				})
			}
			fmt.Fprintf(stderr, "错误：第 %d 个操作失败：%v（工程未保存）\n", i, err)
			return 1
		}
		results = append(results, res)
	}
	rep := cliValidateReportFor(work)
	if cliBoolFlag(parsed, "strict") && rep.ErrorCount > 0 {
		if cliBoolFlag(parsed, "json") {
			cliWriteJSON(stdout, map[string]interface{}{
				"ok": false, "path": path, "saved": false, "strict": true,
				"applied": len(results), "results": results, "validation": rep,
			})
		} else {
			fmt.Fprintf(stderr, "错误：工程校验有 %d 个错误，未保存（可去掉 --strict 或修复后重试）\n", rep.ErrorCount)
			for _, is := range rep.Issues {
				fmt.Fprintf(stderr, "  [%s] %s\n", is.Severity, is.Message)
			}
		}
		return 1
	}
	outPath := strings.TrimSpace(parsed.values["out"])
	dest, rep, err := cliSaveEditedProject(work, path, outPath, false)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	inspect := cliInspectProject(work, dest)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"ok": true, "path": dest, "saved": true, "applied": len(results),
			"results": results, "counts": inspect.Counts, "project": inspect, "validation": rep,
		})
		return 0
	}
	fmt.Fprintf(stdout, "已执行 %d 个操作并保存：%s（%d 画布 / %d 积木 / %d 连线，校验 %d 错误 %d 警告）\n",
		len(results), dest, inspect.Counts["routines"], inspect.Counts["blocks"], inspect.Counts["edges"], rep.ErrorCount, rep.WarningCount)
	if rep.ErrorCount > 0 {
		for _, is := range rep.Issues {
			fmt.Fprintf(stdout, "  [%s] %s\n", is.Severity, is.Message)
		}
	}
	return 0
}
