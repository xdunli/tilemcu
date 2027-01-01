//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type cliEndpointLink struct {
	EdgeID     string `json:"edgeId"`
	Block      string `json:"block"`
	BlockLabel string `json:"blockLabel,omitempty"`
	BlockType  string `json:"blockType,omitempty"`
	Port       string `json:"port"`
	PortName   string `json:"portName,omitempty"`
}

type cliEndpointState struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Direction   string            `json:"direction"` // input | output
	Connected   bool              `json:"connected"`
	Connections []cliEndpointLink `json:"connections"`
	// First connection is mirrored for quick access; Connections keeps all peers.
	EdgeID       string `json:"edgeId,omitempty"`
	PeerBlock    string `json:"peerBlock,omitempty"`
	PeerPort     string `json:"peerPort,omitempty"`
	PeerLabel    string `json:"peerLabel,omitempty"`
	PeerType     string `json:"peerType,omitempty"`
	PeerPortName string `json:"peerPortName,omitempty"`
}

type cliBlockState struct {
	ID          string             `json:"id"`
	Type        string             `json:"type"`
	Name        string             `json:"name"`
	Label       string             `json:"label"`
	Category    string             `json:"category,omitempty"`
	Description string             `json:"description,omitempty"`
	ModelName   string             `json:"modelName,omitempty"`
	FamilyName  string             `json:"familyName,omitempty"`
	Interface   string             `json:"interface,omitempty"`
	Routine     string             `json:"routine"`
	X           float32            `json:"x"`
	Y           float32            `json:"y"`
	Rotation    int                `json:"rotation,omitempty"`
	Params      map[string]string  `json:"params"`
	ParamDefs   []cliParamInfo     `json:"paramDefs"`
	Inputs      []cliEndpointState `json:"inputs"`
	Outputs     []cliEndpointState `json:"outputs"`
	InputCount  int                `json:"inputCount"`
	OutputCount int                `json:"outputCount"`
	Card        cliCardInfo        `json:"card"`
}

type cliEdgeState struct {
	ID           string `json:"id"`
	Routine      string `json:"routine"`
	From         string `json:"from"`
	FromPort     string `json:"fromPort"`
	FromPortName string `json:"fromPortName,omitempty"`
	FromLabel    string `json:"fromLabel,omitempty"`
	FromType     string `json:"fromType,omitempty"`
	To           string `json:"to"`
	ToPort       string `json:"toPort"`
	ToPortName   string `json:"toPortName,omitempty"`
	ToLabel      string `json:"toLabel,omitempty"`
	ToType       string `json:"toType,omitempty"`
}

type cliRoutineState struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Signature  string          `json:"signature,omitempty"`
	IsMain     bool            `json:"isMain"`
	BlockCount int             `json:"blockCount"`
	EdgeCount  int             `json:"edgeCount"`
	Blocks     []cliBlockState `json:"blocks"`
	Edges      []cliEdgeState  `json:"edges"`
}

type cliProjectInspect struct {
	Path        string              `json:"path,omitempty"`
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	Chip        string              `json:"chip"`
	MainRoutine string              `json:"mainRoutine"`
	Settings    ProjectSettings     `json:"settings"`
	Counts      map[string]int      `json:"counts"`
	Routines    []cliRoutineState   `json:"routines"`
	Variables   []VarDef            `json:"variables"`
	Pins        []PinUse            `json:"pins"`
	Validation  cliValidationReport `json:"validation"`
}

func cliPortName(def *BlockDef, input bool, portID string) string {
	if def == nil {
		return portID
	}
	ports := def.Outputs
	if input {
		ports = def.Inputs
	}
	for _, pt := range ports {
		if pt.ID == portID {
			return pt.Name
		}
	}
	return portID
}

func cliBlockEndpoints(p *Project, r *Routine, b *Block, def *BlockDef, edges []Edge, blockByID map[string]*Block) ([]cliEndpointState, []cliEndpointState) {
	inputs := []cliPortInfo{}
	outputs := []cliPortInfo{}
	if def != nil {
		for _, pt := range def.Inputs {
			inputs = append(inputs, cliPortInfo{ID: pt.ID, Name: pt.Name})
		}
		for _, pt := range def.Outputs {
			outputs = append(outputs, cliPortInfo{ID: pt.ID, Name: pt.Name})
		}
		reserved := map[string]bool{}
		for _, pt := range def.Inputs {
			reserved[pt.ID] = true
		}
		for _, pt := range def.Outputs {
			reserved[pt.ID] = true
		}
		if len(inputs) == 0 && !reserved["in"] {
			inputs = append(inputs, cliPortInfo{ID: "in", Name: "入口"})
		}
		if len(outputs) == 0 && !reserved["out"] {
			outputs = append(outputs, cliPortInfo{ID: "out", Name: "后续"})
		}
	} else {
		inputs = append(inputs, cliPortInfo{ID: "in", Name: "入口"})
		outputs = append(outputs, cliPortInfo{ID: "out", Name: "后续"})
	}
	inStates := make([]cliEndpointState, 0, len(inputs))
	for _, pt := range inputs {
		st := cliEndpointState{ID: pt.ID, Name: pt.Name, Direction: "input", Connections: []cliEndpointLink{}}
		for _, e := range edges {
			if e.To != b.ID || e.ToPort != pt.ID {
				continue
			}
			peer := blockByID[e.From]
			link := cliEndpointLink{EdgeID: e.ID, Block: e.From, BlockType: peerType(peer), Port: e.FromPort}
			if peer != nil {
				link.BlockLabel = BlockLabel(peer, p)
				link.BlockType = peer.Type
				link.PortName = cliPortName(BlockDefByType(peer.Type), false, e.FromPort)
			}
			st.Connections = append(st.Connections, link)
		}
		st.Connected = len(st.Connections) > 0
		if st.Connected {
			c := st.Connections[0]
			st.EdgeID, st.PeerBlock, st.PeerPort, st.PeerLabel, st.PeerType, st.PeerPortName = c.EdgeID, c.Block, c.Port, c.BlockLabel, c.BlockType, c.PortName
		}
		inStates = append(inStates, st)
	}
	outStates := make([]cliEndpointState, 0, len(outputs))
	for _, pt := range outputs {
		st := cliEndpointState{ID: pt.ID, Name: pt.Name, Direction: "output", Connections: []cliEndpointLink{}}
		for _, e := range edges {
			if e.From != b.ID || e.FromPort != pt.ID {
				continue
			}
			peer := blockByID[e.To]
			link := cliEndpointLink{EdgeID: e.ID, Block: e.To, BlockType: peerType(peer), Port: e.ToPort}
			if peer != nil {
				link.BlockLabel = BlockLabel(peer, p)
				link.BlockType = peer.Type
				link.PortName = cliPortName(BlockDefByType(peer.Type), true, e.ToPort)
			}
			st.Connections = append(st.Connections, link)
		}
		st.Connected = len(st.Connections) > 0
		if st.Connected {
			c := st.Connections[0]
			st.EdgeID, st.PeerBlock, st.PeerPort, st.PeerLabel, st.PeerType, st.PeerPortName = c.EdgeID, c.Block, c.Port, c.BlockLabel, c.BlockType, c.PortName
		}
		outStates = append(outStates, st)
	}
	return inStates, outStates
}

func peerType(b *Block) string {
	if b == nil {
		return ""
	}
	return b.Type
}

func cliBuildBlockState(p *Project, r *Routine, b *Block, blockByID map[string]*Block) cliBlockState {
	def := BlockDefByType(b.Type)
	chip := ChipByName(p.Chip)
	info := cliBlockState{
		ID: b.ID, Type: b.Type, Label: BlockLabel(b, p), Routine: r.ID,
		X: b.X, Y: b.Y, Rotation: b.Rotation,
		Params: map[string]string{},
	}
	for k, v := range b.Params {
		info.Params[k] = v
	}
	if def != nil {
		info.Name = def.Name
		info.Category = def.Category
		info.Description = def.Description
		info.ModelName = def.ModelName
		info.FamilyName = def.FamilyName
		info.Interface = def.FamilyIface
	} else {
		info.Name = b.Type
		info.Description = "未在当前版本找到积木定义（可能来自导入工程或旧版本）"
	}
	if info.Label == "" {
		info.Label = info.Name
	}
	info.Inputs, info.Outputs = cliBlockEndpoints(p, r, b, def, r.Edges, blockByID)
	info.InputCount = len(info.Inputs)
	info.OutputCount = len(info.Outputs)
	info.ParamDefs = cliParamInfosForBlock(p, r, b, def, chip, nil)
	info.Card = cliMakeBlockCard(def, b, p)
	return info
}

func cliBuildRoutineState(p *Project, r *Routine) cliRoutineState {
	blockByID := map[string]*Block{}
	for _, b := range r.Blocks {
		if b != nil {
			blockByID[b.ID] = b
		}
	}
	state := cliRoutineState{
		ID: r.ID, Name: r.Name, Signature: r.Signature,
		IsMain: p.MainRoutine != "" && p.MainRoutine == r.ID,
		Blocks: make([]cliBlockState, 0, len(r.Blocks)),
		Edges:  make([]cliEdgeState, 0, len(r.Edges)),
	}
	if p.MainRoutine == "" && len(p.Routines) > 0 && p.Routines[0] == r {
		state.IsMain = true
	}
	for _, b := range r.Blocks {
		if b == nil {
			continue
		}
		state.Blocks = append(state.Blocks, cliBuildBlockState(p, r, b, blockByID))
	}
	for _, e := range r.Edges {
		es := cliEdgeState{ID: e.ID, Routine: r.ID, From: e.From, FromPort: e.FromPort, To: e.To, ToPort: e.ToPort}
		if fb := blockByID[e.From]; fb != nil {
			es.FromLabel = BlockLabel(fb, p)
			es.FromType = fb.Type
			es.FromPortName = cliPortName(BlockDefByType(fb.Type), false, e.FromPort)
		}
		if tb := blockByID[e.To]; tb != nil {
			es.ToLabel = BlockLabel(tb, p)
			es.ToType = tb.Type
			es.ToPortName = cliPortName(BlockDefByType(tb.Type), true, e.ToPort)
		}
		state.Edges = append(state.Edges, es)
	}
	state.BlockCount = len(state.Blocks)
	state.EdgeCount = len(state.Edges)
	return state
}

func cliInspectProject(p *Project, path string) cliProjectInspect {
	if p == nil {
		return cliProjectInspect{}
	}
	chipName := p.Chip
	if chipName == "" {
		chipName = DefaultChipName
	}
	out := cliProjectInspect{
		Path: path, Name: p.Name, Description: p.Description, Chip: chipName,
		MainRoutine: p.MainRoutine, Settings: p.Settings,
		Routines:  make([]cliRoutineState, 0, len(p.Routines)),
		Variables: append([]VarDef{}, p.Variables...),
		Pins:      collectPinUses(p),
		Counts:    map[string]int{},
	}
	blockCount, edgeCount := 0, 0
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		rs := cliBuildRoutineState(p, r)
		blockCount += rs.BlockCount
		edgeCount += rs.EdgeCount
		out.Routines = append(out.Routines, rs)
	}
	out.Counts["routines"] = len(out.Routines)
	out.Counts["blocks"] = blockCount
	out.Counts["edges"] = edgeCount
	out.Counts["variables"] = len(p.Variables)
	out.Counts["pins"] = len(out.Pins)
	out.Validation = cliValidateReportFor(p)
	return out
}

func cliLoadProjectPath(arg string, stderr io.Writer) (*Project, string, bool) {
	path := strings.TrimSpace(arg)
	if path == "" {
		fmt.Fprintln(stderr, "错误：请提供工程文件（.tilemcu）")
		return nil, "", false
	}
	p, err := OpenProjectFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "错误：无法打开工程 %s：%v\n", path, err)
		return nil, "", false
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return p, path, true
}

func cliRunInit(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"out": {name: "out", value: true}, "o": {name: "out", value: true},
		"name": {name: "name", value: true}, "n": {name: "name", value: true},
		"chip":   {name: "chip", value: true},
		"target": {name: "target", value: true}, "t": {name: "target", value: true},
		"force": {name: "force"}, "f": {name: "force"},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	outPath := strings.TrimSpace(parsed.values["out"])
	if outPath == "" && len(parsed.positionals) > 0 {
		outPath = strings.TrimSpace(parsed.positionals[0])
	}
	if outPath == "" {
		fmt.Fprintln(stderr, "错误：请指定输出工程路径，例如 tilemcu init app.tilemcu --chip STM32F103C8T6")
		return 2
	}
	outPath = EnsureTileMCUExtension(outPath)
	if _, err := os.Stat(outPath); err == nil && !cliBoolFlag(parsed, "force") {
		fmt.Fprintf(stderr, "错误：文件已存在：%s（加 --force 覆盖，旧版本会保留快照）\n", outPath)
		return 1
	}
	chipName := strings.TrimSpace(parsed.values["chip"])
	if chipName == "" {
		chipName = DefaultChipName
	}
	chip := ChipByName(chipName)
	if chip == nil {
		fmt.Fprintf(stderr, "错误：不支持的芯片 %q；可用 `tilemcu chips %s` 搜索。\n", chipName, chipName)
		return 1
	}
	name := strings.TrimSpace(parsed.values["name"])
	if name == "" {
		base := filepath.Base(outPath)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	p := NewProject(name, chip.Name)
	if target := strings.TrimSpace(parsed.values["target"]); target != "" {
		canon := canonicalExportTarget(target)
		if !cliOptionContains(validTargetPlatforms, canon) {
			fmt.Fprintf(stderr, "错误：未知导出目标 %q；可用 `tilemcu targets` 查看。\n", target)
			return 1
		}
		p.Settings.TargetPlatform = canon
	}
	abs, err := filepath.Abs(outPath)
	if err == nil {
		outPath = abs
	}
	if _, _, err := SaveProjectFile(outPath, p); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"ok": true, "path": outPath, "name": name, "chip": chip.Name,
			"target": p.Settings.TargetPlatform, "mainRoutine": p.MainRoutine, "validation": rep,
		})
		return 0
	}
	fmt.Fprintf(stdout, "已创建空白工程：%s（芯片 %s，目标 %s）\n", outPath, chip.Name, p.Settings.TargetPlatform)
	return 0
}

func cliRunInspect(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "错误：请提供工程文件，例如 tilemcu inspect app.tilemcu --json")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	rep := cliInspectProject(p, path)
	if rq := strings.TrimSpace(parsed.values["routine"]); rq != "" {
		r, err := cliResolveRoutine(p, rq)
		if err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		rs := cliBuildRoutineState(p, r)
		rep.Routines = []cliRoutineState{rs}
		rep.Counts["routines"] = 1
		rep.Counts["blocks"] = rs.BlockCount
		rep.Counts["edges"] = rs.EdgeCount
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, rep)
		return 0
	}
	fmt.Fprintf(stdout, "工程：%s  · 芯片 %s  · 目标 %s/%s\n", rep.Name, rep.Chip, rep.Settings.TargetPlatform, rep.Settings.Toolchain)
	if rep.Description != "" {
		fmt.Fprintln(stdout, "说明："+rep.Description)
	}
	fmt.Fprintf(stdout, "画布 %d 个，积木 %d 个，连线 %d 条，变量 %d 个\n", rep.Counts["routines"], rep.Counts["blocks"], rep.Counts["edges"], rep.Counts["variables"])
	for _, rs := range rep.Routines {
		role := "子程序"
		if rs.IsMain {
			role = "主程序"
		}
		fmt.Fprintf(stdout, "\n[%s] %s「%s」 %d 积木 / %d 连线\n", rs.ID, role, rs.Name, rs.BlockCount, rs.EdgeCount)
		for _, bs := range rs.Blocks {
			fmt.Fprintf(stdout, "  %s  %s  %s  (%g,%g)\n", bs.ID, bs.Type, bs.Label, bs.X, bs.Y)
			fmt.Fprintf(stdout, "      输入：%s\n", cliEndpointSummary(bs.Inputs))
			fmt.Fprintf(stdout, "      输出：%s\n", cliEndpointSummary(bs.Outputs))
		}
	}
	if len(rep.Pins) > 0 {
		fmt.Fprintln(stdout, "\n占用引脚：")
		for _, u := range rep.Pins {
			fmt.Fprintf(stdout, "  %s ← %s (%s:%s)\n", u.Pin, u.BlockLabel, u.BlockID, u.Field)
		}
	}
	if rep.Validation.OK && rep.Validation.WarningCount == 0 {
		fmt.Fprintln(stdout, "\n校验：通过（0 错误 / 0 警告）")
	} else {
		fmt.Fprintf(stdout, "\n校验：%d 错误 / %d 警告\n", rep.Validation.ErrorCount, rep.Validation.WarningCount)
		for _, is := range rep.Validation.Issues {
			fmt.Fprintf(stdout, "  [%s] %s\n", is.Severity, is.Message)
		}
	}
	return 0
}

func cliEndpointSummary(eps []cliEndpointState) string {
	if len(eps) == 0 {
		return "无"
	}
	parts := make([]string, 0, len(eps))
	for _, ep := range eps {
		if !ep.Connected {
			parts = append(parts, fmt.Sprintf("%s(%s)→未连接", ep.ID, ep.Name))
			continue
		}
		peers := make([]string, 0, len(ep.Connections))
		for _, c := range ep.Connections {
			peers = append(peers, fmt.Sprintf("%s:%s[%s]", c.Block, c.Port, c.EdgeID))
		}
		parts = append(parts, fmt.Sprintf("%s(%s)→%s", ep.ID, ep.Name, strings.Join(peers, ",")))
	}
	return strings.Join(parts, "；")
}

func cliEndpointRows(rep cliProjectInspect, blockFilter, routineFilter string, freeOnly bool) []cliEndpointRow {
	out := []cliEndpointRow{}
	for _, rs := range rep.Routines {
		if routineFilter != "" && !strings.EqualFold(rs.ID, routineFilter) && !strings.EqualFold(rs.Name, routineFilter) {
			continue
		}
		for _, bs := range rs.Blocks {
			if blockFilter != "" && bs.ID != blockFilter {
				continue
			}
			for _, eps := range [][]cliEndpointState{bs.Inputs, bs.Outputs} {
				for _, ep := range eps {
					if freeOnly && ep.Connected {
						continue
					}
					out = append(out, cliEndpointRow{
						Routine: rs.ID, Block: bs.ID, BlockType: bs.Type, BlockLabel: bs.Label,
						Port: ep.ID, PortName: ep.Name, Direction: ep.Direction,
						Connected: ep.Connected, EdgeID: ep.EdgeID,
						PeerBlock: ep.PeerBlock, PeerPort: ep.PeerPort, PeerLabel: ep.PeerLabel,
						PeerType: ep.PeerType, PeerPortName: ep.PeerPortName,
						Connections: ep.Connections,
					})
				}
			}
		}
	}
	return out
}

type cliEndpointRow struct {
	Routine      string            `json:"routine"`
	Block        string            `json:"block"`
	BlockType    string            `json:"blockType"`
	BlockLabel   string            `json:"blockLabel,omitempty"`
	Port         string            `json:"port"`
	PortName     string            `json:"portName,omitempty"`
	Direction    string            `json:"direction"`
	Connected    bool              `json:"connected"`
	EdgeID       string            `json:"edgeId,omitempty"`
	PeerBlock    string            `json:"peerBlock,omitempty"`
	PeerPort     string            `json:"peerPort,omitempty"`
	PeerLabel    string            `json:"peerLabel,omitempty"`
	PeerType     string            `json:"peerType,omitempty"`
	PeerPortName string            `json:"peerPortName,omitempty"`
	Connections  []cliEndpointLink `json:"connections"`
}

func cliRunEndpoints(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"block": {name: "block", value: true}, "b": {name: "block", value: true},
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
		"free": {name: "free"}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "错误：请提供工程文件，例如 tilemcu endpoints app.tilemcu --json")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	rep := cliInspectProject(p, path)
	blockFilter := strings.TrimSpace(parsed.values["block"])
	routineFilter := strings.TrimSpace(parsed.values["routine"])
	if blockFilter != "" {
		if _, _, err := cliResolveBlock(p, blockFilter, routineFilter); err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
	}
	if routineFilter != "" {
		r, err := cliResolveRoutine(p, routineFilter)
		if err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		routineFilter = r.ID
	}
	rawRows := cliEndpointRows(rep, blockFilter, routineFilter, cliBoolFlag(parsed, "free"))
	rows := rawRows
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"path": path, "total": len(rows), "endpoints": rows})
		return 0
	}
	if len(rows) == 0 {
		fmt.Fprintln(stdout, "没有匹配的端点。")
		return 0
	}
	for _, ep := range rows {
		state := "未连接"
		if ep.Connected {
			peers := make([]string, 0, len(ep.Connections))
			for _, c := range ep.Connections {
				peers = append(peers, fmt.Sprintf("%s:%s[%s]", c.Block, c.Port, c.EdgeID))
			}
			state = "→ " + strings.Join(peers, ", ")
		}
		fmt.Fprintf(stdout, "[%s] %s(%s) %s「%s」 %s.%s(%s) : %s\n",
			ep.Routine, ep.Block, ep.BlockType, ep.Direction, ep.BlockLabel,
			ep.Block, ep.Port, ep.PortName, state)
	}
	fmt.Fprintf(stdout, "\n共 %d 个端点。\n", len(rows))
	return 0
}

func cliRunEdges(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "错误：请提供工程文件，例如 tilemcu edges app.tilemcu --json")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	routineQuery := strings.TrimSpace(parsed.values["routine"])
	routineID := ""
	if routineQuery != "" {
		r, err := cliResolveRoutine(p, routineQuery)
		if err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		routineID = r.ID
	}
	rep := cliInspectProject(p, path)
	edges := []cliEdgeState{}
	for _, rs := range rep.Routines {
		if routineID != "" && rs.ID != routineID {
			continue
		}
		edges = append(edges, rs.Edges...)
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"path": path, "total": len(edges), "edges": edges})
		return 0
	}
	if len(edges) == 0 {
		fmt.Fprintln(stdout, "工程当前没有连线。")
		return 0
	}
	for _, e := range edges {
		fmt.Fprintf(stdout, "[%s] %s  %s.%s(%s) → %s.%s(%s)  「%s → %s」\n",
			e.ID, e.Routine, e.From, e.FromPort, e.FromPortName, e.To, e.ToPort, e.ToPortName, e.FromLabel, e.ToLabel)
	}
	fmt.Fprintf(stdout, "\n共 %d 条连线。\n", len(edges))
	return 0
}

func cliParseFloatFlag(parsed *cliParsedArgs, name string) (*float32, error) {
	v := strings.TrimSpace(parsed.values[name])
	if v == "" {
		return nil, nil
	}
	f, err := strconv.ParseFloat(v, 32)
	if err != nil {
		return nil, fmt.Errorf("选项 --%s 需要数字，收到 %q", name, v)
	}
	out := float32(f)
	return &out, nil
}

func cliParseIntFlag(parsed *cliParsedArgs, name string) (*int, error) {
	v := strings.TrimSpace(parsed.values[name])
	if v == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil, fmt.Errorf("选项 --%s 需要整数，收到 %q", name, v)
	}
	return &n, nil
}

func cliNextDefaultPos(r *Routine) (float32, float32) {
	n := len(r.Blocks)
	col := n % 3
	row := n / 3
	return float32(120 + col*320), float32(120 + row*150)
}

func cliCreateBlockInProject(p *Project, r *Routine, def *BlockDef, id, label string, x, y *float32, params map[string]string) (*Block, error) {
	if p == nil || r == nil || def == nil {
		return nil, fmt.Errorf("工程、画布或积木定义为空")
	}
	if strings.TrimSpace(id) == "" {
		id = p.NextBlockID()
	} else {
		id = strings.TrimSpace(id)
		if _, existing, _ := p.FindBlock(id); existing != nil {
			return nil, fmt.Errorf("积木 ID %q 已存在", id)
		}
	}
	dx, dy := cliNextDefaultPos(r)
	if x != nil {
		dx = *x
	}
	if y != nil {
		dy = *y
	}
	blabel := strings.TrimSpace(label)
	if blabel == "" {
		blabel = def.Name
	}
	aliasModel := ""
	if isOLEDModelTextAliasDef(def) {
		aliasModel = def.ModelName
		if native := BlockDefByType("oled.show"); native != nil {
			def = native
			if strings.TrimSpace(label) == "" {
				blabel = def.Name
			}
		}
	}
	b := &Block{ID: id, Type: def.Type, Label: blabel, X: dx, Y: dy, Params: map[string]string{}}
	if aliasModel != "" {
		b.Params["model"] = aliasModel
		if params != nil {
			copied := map[string]string{}
			for k, val := range params {
				copied[k] = val
			}
			if v, ok := copied["value"]; ok {
				if _, hasText := copied["text"]; !hasText {
					copied["text"] = v
				}
				delete(copied, "value")
			}
			if ch, ok := copied["channel"]; ok {
				if line := oledWriteChannelLine(ch); line != "" {
					if _, hasLine := copied["line"]; !hasLine {
						copied["line"] = line
					}
				}
				if strings.Contains(ch, "8x8") {
					if _, hasFont := copied["font"]; !hasFont {
						copied["font"] = "8x8"
					}
				}
				delete(copied, "channel")
			}
			delete(copied, "component")
			params = copied
		}
	}
	chip := ChipByName(p.Chip)
	cliSeedBlockDefaults(b, def, chip, p, r)
	if err := cliApplyParamMap(p, r, b, params, false); err != nil {
		return nil, err
	}
	r.Blocks = append(r.Blocks, b)
	p.assignBlockAutomation(b)
	return b, nil
}

func cliBlockStateFor(p *Project, r *Routine, b *Block) cliBlockState {
	blockByID := map[string]*Block{}
	for _, x := range r.Blocks {
		if x != nil {
			blockByID[x.ID] = x
		}
	}
	return cliBuildBlockState(p, r, b, blockByID)
}

func cliRunAddBlock(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"param": {name: "param", value: true}, "p": {name: "param", value: true},
		"label": {name: "label", value: true}, "id": {name: "id", value: true},
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
		"x": {name: "x", value: true}, "y": {name: "y", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) < 2 {
		fmt.Fprintln(stderr, "用法：tilemcu add-block <工程.tilemcu> <积木类型> [--param key=value ...] [--json]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	typeName := strings.TrimSpace(parsed.positionals[1])
	def := BlockDefByType(typeName)
	if def == nil {
		for _, d := range ModelBlockDefs() {
			if strings.EqualFold(d.Type, typeName) {
				def = d
				break
			}
		}
	}
	if def == nil {
		fmt.Fprintf(stderr, "错误：未知积木类型 %q；用 `tilemcu blocks 关键字 --all` 搜索，`tilemcu block <类型>` 查看参数与端点。\n", typeName)
		return 1
	}
	r, err := cliResolveRoutine(p, parsed.values["routine"])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	params, err := cliParseParamPairs(parsed.multi["param"])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	x, err := cliParseFloatFlag(parsed, "x")
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	y, err := cliParseFloatFlag(parsed, "y")
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	b, err := cliCreateBlockInProject(p, r, def, parsed.values["id"], parsed.values["label"], x, y, params)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	state := cliBlockStateFor(p, r, b)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"ok": true, "path": path, "changed": true, "block": state,
			"blocks": len(r.Blocks), "validation": rep,
		})
		if rep.ErrorCount > 0 {
			return 0
		}
		return 0
	}
	fmt.Fprintf(stdout, "已添加积木 %s (%s) 到画布 %s\n", state.ID, state.Type, r.ID)
	fmt.Fprintf(stdout, "  输入端点：%s\n", cliEndpointSummary(state.Inputs))
	fmt.Fprintf(stdout, "  输出端点：%s\n", cliEndpointSummary(state.Outputs))
	if rep.ErrorCount > 0 {
		fmt.Fprintf(stdout, "提示：当前工程校验有 %d 个错误，可用 `tilemcu validate %s` 查看。\n", rep.ErrorCount, path)
	}
	return 0
}

func cliRunUpdateBlock(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"param": {name: "param", value: true}, "p": {name: "param", value: true},
		"unset":   {name: "unset", value: true},
		"label":   {name: "label", value: true},
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
		"x": {name: "x", value: true}, "y": {name: "y", value: true},
		"rotation": {name: "rotation", value: true},
		"json":     {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) < 2 {
		fmt.Fprintln(stderr, "用法：tilemcu update-block <工程.tilemcu> <积木ID> [--param key=value ...] [--json]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	r, b, err := cliResolveBlock(p, parsed.positionals[1], parsed.values["routine"])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	changed := false
	params, err := cliParseParamPairs(parsed.multi["param"])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if err := cliApplyParamMap(p, r, b, params, false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	if len(params) > 0 {
		changed = true
	}
	if parsed.set["label"] {
		b.Label = strings.TrimSpace(parsed.values["label"])
		changed = true
	}
	if x, err := cliParseFloatFlag(parsed, "x"); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	} else if x != nil {
		b.X = *x
		changed = true
	}
	if y, err := cliParseFloatFlag(parsed, "y"); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	} else if y != nil {
		b.Y = *y
		changed = true
	}
	if rot, err := cliParseIntFlag(parsed, "rotation"); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	} else if rot != nil {
		rn := ((*rot % 4) + 4) % 4
		b.Rotation = rn
		changed = true
	}
	for _, key := range parsed.multi["unset"] {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		def := BlockDefByType(b.Type)
		pd, found, visible := cliFindParamDef(b, def, p, r, key)
		if !found || !visible {
			fmt.Fprintf(stderr, "错误：积木 %s 当前没有可清除的参数 %q\n", b.Type, key)
			return 1
		}
		if pd.Locked {
			fmt.Fprintf(stderr, "错误：参数 %s 已锁定，不能清除\n", key)
			return 1
		}
		if err := cliApplyParamToBlock(p, r, b, key, pd.Default); err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		changed = true
	}
	if !changed {
		fmt.Fprintln(stderr, "提示：没有提供要修改的参数、名称或位置（--param / --unset / --label / --x / --y / --rotation）。")
		return 2
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	state := cliBlockStateFor(p, r, b)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"ok": true, "path": path, "changed": true, "block": state, "validation": rep,
		})
		return 0
	}
	fmt.Fprintf(stdout, "已更新积木 %s (%s)\n", state.ID, state.Type)
	fmt.Fprintf(stdout, "  输入端点：%s\n", cliEndpointSummary(state.Inputs))
	fmt.Fprintf(stdout, "  输出端点：%s\n", cliEndpointSummary(state.Outputs))
	if rep.ErrorCount > 0 {
		fmt.Fprintf(stdout, "提示：当前工程校验有 %d 个错误。\n", rep.ErrorCount)
	}
	return 0
}

func cliRunRemoveBlock(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) < 2 {
		fmt.Fprintln(stderr, "用法：tilemcu remove-block <工程.tilemcu> <积木ID>")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	r, b, err := cliResolveBlock(p, parsed.positionals[1], parsed.values["routine"])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	id := b.ID
	removedEdges := []string{}
	kept := r.Edges[:0]
	for _, e := range r.Edges {
		if e.From == id || e.To == id {
			removedEdges = append(removedEdges, e.ID)
			continue
		}
		kept = append(kept, e)
	}
	r.Edges = kept
	if !p.RemoveBlock(r, id) {
		fmt.Fprintf(stderr, "错误：删除积木 %s 失败\n", id)
		return 1
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"ok": true, "path": path, "removed": id, "removedEdges": removedEdges, "validation": rep,
		})
		return 0
	}
	fmt.Fprintf(stdout, "已删除积木 %s（同时删除 %d 条连线）\n", id, len(removedEdges))
	return 0
}

func cliRunConnect(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"from": {name: "from", value: true}, "to": {name: "to", value: true},
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) < 1 {
		fmt.Fprintln(stderr, "用法：tilemcu connect <工程.tilemcu> <源积木:源端点> <目标积木:目标端点> [--json]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	fromSpec := strings.TrimSpace(parsed.values["from"])
	toSpec := strings.TrimSpace(parsed.values["to"])
	if len(parsed.positionals) >= 2 {
		fromSpec = parsed.positionals[1]
	}
	if len(parsed.positionals) >= 3 {
		toSpec = parsed.positionals[2]
	}
	if fromSpec == "" || toSpec == "" {
		fmt.Fprintln(stderr, "错误：需要源端点与目标端点（例如 b1:out b2:in，或 --from b1 --to b2:true）")
		return 2
	}
	fromID, fromPort, err := cliSplitEndpoint(fromSpec, "out")
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	toID, toPort, err := cliSplitEndpoint(toSpec, "in")
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	r, err := cliResolveRoutine(p, parsed.values["routine"])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	fb := r.BlockByID(fromID)
	if fb == nil {
		for _, rt := range p.Routines {
			if rt != nil && rt.BlockByID(fromID) != nil {
				fmt.Fprintf(stderr, "错误：积木 %s 在画布 %s，不在 %s；请用 --routine %s\n", fromID, rt.ID, r.ID, rt.ID)
				return 1
			}
		}
		fmt.Fprintf(stderr, "错误：画布 %s 中没有源积木 %q\n", r.ID, fromID)
		return 1
	}
	tb := r.BlockByID(toID)
	if tb == nil {
		for _, rt := range p.Routines {
			if rt != nil && rt.BlockByID(toID) != nil {
				fmt.Fprintf(stderr, "错误：积木 %s 在画布 %s，不在 %s；请用 --routine %s\n", toID, rt.ID, r.ID, rt.ID)
				return 1
			}
		}
		fmt.Fprintf(stderr, "错误：画布 %s 中没有目标积木 %q\n", r.ID, toID)
		return 1
	}
	if fb.ID == tb.ID {
		fmt.Fprintln(stderr, "错误：不能把积木连到自己")
		return 1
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
		fmt.Fprintf(stderr, "错误：积木 %s(%s) 没有输出端点 %q（可用：%s）\n", fb.ID, fb.Type, fromPort, strings.Join(ports, "、"))
		return 1
	}
	if !hasPort(tdef, false, toPort) {
		ports := []string{}
		if tdef != nil {
			for _, pt := range tdef.Inputs {
				ports = append(ports, pt.ID+"("+pt.Name+")")
			}
		}
		fmt.Fprintf(stderr, "错误：积木 %s(%s) 没有输入端点 %q（可用：%s）\n", tb.ID, tb.Type, toPort, strings.Join(ports, "、"))
		return 1
	}
	edge := p.AddEdge(r, fromID, fromPort, toID, toPort)
	if edge == nil {
		fmt.Fprintln(stderr, "错误：连线已存在或创建失败")
		return 1
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"ok": true, "path": path, "routine": r.ID,
			"edge": map[string]interface{}{
				"id": edge.ID, "from": edge.From, "fromPort": edge.FromPort,
				"fromPortName": cliPortName(fdef, false, edge.FromPort),
				"to":           edge.To, "toPort": edge.ToPort,
				"toPortName": cliPortName(tdef, true, edge.ToPort),
			},
			"validation": rep,
		})
		return 0
	}
	fmt.Fprintf(stdout, "已连接 %s:%s(%s) → %s:%s(%s)，连线 ID：%s\n",
		fromID, fromPort, cliPortName(fdef, false, fromPort),
		toID, toPort, cliPortName(tdef, true, toPort), edge.ID)
	return 0
}

func cliRunDisconnect(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"from": {name: "from", value: true}, "to": {name: "to", value: true},
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "用法：tilemcu disconnect <工程.tilemcu> [连线ID] [--from 积木:端点 --to 积木:端点]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	routines := p.Routines
	if strings.TrimSpace(parsed.values["routine"]) != "" {
		r, err := cliResolveRoutine(p, parsed.values["routine"])
		if err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		routines = []*Routine{r}
	}
	edgeID := ""
	if len(parsed.positionals) >= 2 {
		edgeID = strings.TrimSpace(parsed.positionals[1])
	}
	fromSpec := strings.TrimSpace(parsed.values["from"])
	toSpec := strings.TrimSpace(parsed.values["to"])
	if edgeID == "" && fromSpec == "" && toSpec == "" {
		fmt.Fprintln(stderr, "错误：请提供连线 ID，或用 --from / --to 指定要删除的连线（不能无参数删除全部）")
		return 2
	}
	removed := []cliEdgeState{}
	type targetSpec struct {
		r *Routine
		e Edge
	}
	matches := []targetSpec{}
	for _, r := range routines {
		if r == nil {
			continue
		}
		for _, e := range r.Edges {
			if edgeID != "" && e.ID != edgeID {
				continue
			}
			if fromSpec != "" {
				fid, fp, err := cliSplitEndpoint(fromSpec, "out")
				if err != nil || e.From != fid || e.FromPort != fp {
					continue
				}
			}
			if toSpec != "" {
				tid, tp, err := cliSplitEndpoint(toSpec, "in")
				if err != nil || e.To != tid || e.ToPort != tp {
					continue
				}
			}
			matches = append(matches, targetSpec{r: r, e: e})
		}
	}
	if len(matches) == 0 {
		if edgeID != "" {
			fmt.Fprintf(stderr, "错误：找不到连线 %q\n", edgeID)
		} else {
			fmt.Fprintln(stderr, "错误：找不到匹配的连线")
		}
		return 1
	}
	for _, m := range matches {
		p.RemoveEdge(m.r, m.e.ID)
		removed = append(removed, cliEdgeState{ID: m.e.ID, Routine: m.r.ID, From: m.e.From, FromPort: m.e.FromPort, To: m.e.To, ToPort: m.e.ToPort})
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"ok": true, "path": path, "removed": removed, "validation": rep})
		return 0
	}
	for _, e := range removed {
		fmt.Fprintf(stdout, "已删除连线 %s：%s.%s → %s.%s\n", e.ID, e.From, e.FromPort, e.To, e.ToPort)
	}
	return 0
}

func cliRunAddRoutine(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"name": {name: "name", value: true}, "n": {name: "name", value: true},
		"id": {name: "id", value: true}, "signature": {name: "signature", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "用法：tilemcu add-routine <工程.tilemcu> --name 子程序名")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	name := strings.TrimSpace(parsed.values["name"])
	if name == "" && len(parsed.positionals) >= 2 {
		name = strings.TrimSpace(parsed.positionals[1])
	}
	if name == "" {
		fmt.Fprintln(stderr, "错误：请用 --name 指定子程序名称")
		return 2
	}
	id := strings.TrimSpace(parsed.values["id"])
	if id != "" && p.RoutineByID(id) != nil {
		fmt.Fprintf(stderr, "错误：画布 ID %q 已存在\n", id)
		return 1
	}
	r := p.AddRoutine(name)
	if id != "" {
		r.ID = id
	}
	if sig := strings.TrimSpace(parsed.values["signature"]); sig != "" {
		r.Signature = sig
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"ok": true, "path": path, "routine": map[string]interface{}{"id": r.ID, "name": r.Name, "signature": r.Signature},
			"validation": rep,
		})
		return 0
	}
	fmt.Fprintf(stdout, "已新增子程序画布 %s「%s」\n", r.ID, r.Name)
	return 0
}

func cliRunRemoveRoutine(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{"json": {name: "json"}, "j": {name: "json"}})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) < 2 {
		fmt.Fprintln(stderr, "用法：tilemcu remove-routine <工程.tilemcu> <画布ID或名称>")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	r, err := cliResolveRoutine(p, parsed.positionals[1])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	if p.Main() == r || (p.MainRoutine == "" && len(p.Routines) > 0 && p.Routines[0] == r) {
		fmt.Fprintln(stderr, "错误：主程序画布不能删除")
		return 1
	}
	removedID := r.ID
	kept := p.Routines[:0]
	for _, rt := range p.Routines {
		if rt != r {
			kept = append(kept, rt)
		}
	}
	p.Routines = kept
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"ok": true, "path": path, "removed": removedID, "validation": rep})
		return 0
	}
	fmt.Fprintf(stdout, "已删除子程序画布 %s\n", removedID)
	return 0
}

func cliRunVars(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{"json": {name: "json"}, "j": {name: "json"}})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "用法：tilemcu vars <工程.tilemcu> [--json]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	vars := append([]VarDef{}, p.Variables...)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"path": path, "total": len(vars), "variables": vars})
		return 0
	}
	if len(vars) == 0 {
		fmt.Fprintln(stdout, "工程没有变量。")
		return 0
	}
	for _, v := range vars {
		fmt.Fprintf(stdout, "%s  %s = %s", v.Name, firstNonEmpty(v.Type, "int"), firstNonEmpty(v.Init, "0"))
		if v.Comment != "" {
			fmt.Fprintf(stdout, "  // %s", v.Comment)
		}
		fmt.Fprintln(stdout)
	}
	return 0
}

func cliRunAddVar(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"type": {name: "type", value: true}, "init": {name: "init", value: true},
		"comment": {name: "comment", value: true},
		"json":    {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) < 2 {
		fmt.Fprintln(stderr, "用法：tilemcu add-var <工程.tilemcu> <变量名> [--type int] [--init 0]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	v, ok := p.AddVariable(parsed.positionals[1], parsed.values["type"], parsed.values["init"], parsed.values["comment"])
	if !ok || v == nil {
		fmt.Fprintln(stderr, "错误：变量名无效或类型不支持（支持 int / uint32_t / int32_t / float / double / bool）")
		return 1
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"ok": true, "path": path, "variable": v, "validation": rep})
		return 0
	}
	fmt.Fprintf(stdout, "已保存变量 %s：%s = %s\n", v.Name, v.Type, v.Init)
	return 0
}

func cliRunRemoveVar(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{"json": {name: "json"}, "j": {name: "json"}})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) < 2 {
		fmt.Fprintln(stderr, "用法：tilemcu remove-var <工程.tilemcu> <变量名>")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	name := strings.TrimSpace(parsed.positionals[1])
	if !p.RemoveVariable(name) {
		fmt.Fprintf(stderr, "错误：工程中没有变量 %q\n", name)
		return 1
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"ok": true, "path": path, "removed": name, "validation": rep})
		return 0
	}
	fmt.Fprintf(stdout, "已删除变量 %s\n", name)
	return 0
}

func cliRunSetProject(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"name": {name: "name", value: true}, "description": {name: "description", value: true},
		"chip": {name: "chip", value: true}, "target": {name: "target", value: true},
		"toolchain": {name: "toolchain", value: true}, "c-standard": {name: "c-standard", value: true},
		"opt-level": {name: "opt-level", value: true}, "float-abi": {name: "float-abi", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "用法：tilemcu set-project <工程.tilemcu> [--chip 芯片] [--target 平台] [--name 名称]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	changed := false
	if parsed.set["name"] {
		p.Name = strings.TrimSpace(parsed.values["name"])
		changed = true
	}
	if parsed.set["description"] {
		p.Description = parsed.values["description"]
		changed = true
	}
	if parsed.set["chip"] {
		chipName := strings.TrimSpace(parsed.values["chip"])
		c := ChipByName(chipName)
		if c == nil {
			fmt.Fprintf(stderr, "错误：不支持的芯片 %q；可用 `tilemcu chips %s` 搜索。\n", chipName, chipName)
			return 1
		}
		p.Chip = c.Name
		changed = true
	}
	if parsed.set["target"] {
		canon := canonicalExportTarget(parsed.values["target"])
		if !cliOptionContains(validTargetPlatforms, canon) {
			fmt.Fprintf(stderr, "错误：未知导出目标 %q；可用 `tilemcu targets` 查看。\n", parsed.values["target"])
			return 1
		}
		p.Settings.TargetPlatform = canon
		changed = true
	}
	if parsed.set["toolchain"] {
		v := strings.ToLower(strings.TrimSpace(parsed.values["toolchain"]))
		if !cliOptionContains(validToolchains, v) {
			fmt.Fprintf(stderr, "错误：未知工具链 %q（可选：%s）\n", v, strings.Join(validToolchains, " / "))
			return 1
		}
		p.Settings.Toolchain = v
		changed = true
	}
	if parsed.set["c-standard"] {
		v := strings.ToLower(strings.TrimSpace(parsed.values["c-standard"]))
		if !cliOptionContains(validCStandards, v) {
			fmt.Fprintf(stderr, "错误：未知 C 标准 %q（可选：%s）\n", v, strings.Join(validCStandards, " / "))
			return 1
		}
		p.Settings.CStandard = v
		changed = true
	}
	if parsed.set["opt-level"] {
		v := strings.TrimSpace(parsed.values["opt-level"])
		if !cliOptionContains(validOptLevels, v) {
			fmt.Fprintf(stderr, "错误：未知优化等级 %q（可选：%s）\n", v, strings.Join(validOptLevels, " / "))
			return 1
		}
		p.Settings.OptLevel = v
		changed = true
	}
	if parsed.set["float-abi"] {
		v := strings.ToLower(strings.TrimSpace(parsed.values["float-abi"]))
		if !cliOptionContains(validFloatABIs, v) {
			fmt.Fprintf(stderr, "错误：未知浮点 ABI %q（可选：%s）\n", v, strings.Join(validFloatABIs, " / "))
			return 1
		}
		p.Settings.FloatABI = v
		changed = true
	}
	if !changed {
		fmt.Fprintln(stderr, "提示：没有提供要修改的工程设置。")
		return 2
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliInspectProject(p, path)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"ok": true, "path": path, "project": rep})
		return 0
	}
	fmt.Fprintf(stdout, "已更新工程设置：%s（芯片 %s，目标 %s/%s）\n", rep.Name, rep.Chip, rep.Settings.TargetPlatform, rep.Settings.Toolchain)
	return 0
}

func cliRunLayout(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"routine": {name: "routine", value: true}, "r": {name: "routine", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "用法：tilemcu layout <工程.tilemcu> [--routine 画布] [--json]")
		return 2
	}
	p, path, ok := cliLoadProjectPath(parsed.positionals[0], stderr)
	if !ok {
		return 1
	}
	routines := []*Routine{}
	if rq := strings.TrimSpace(parsed.values["routine"]); rq != "" {
		r, err := cliResolveRoutine(p, rq)
		if err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		routines = append(routines, r)
	} else {
		for _, r := range p.Routines {
			if r != nil {
				routines = append(routines, r)
			}
		}
	}
	laidout := []string{}
	for _, r := range routines {
		p.AutoLayout(r)
		laidout = append(laidout, r.ID)
	}
	if _, _, err := cliSaveEditedProject(p, path, "", false); err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	rep := cliValidateReportFor(p)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"ok": true, "path": path, "routines": laidout, "validation": rep})
		return 0
	}
	fmt.Fprintf(stdout, "已自动布局画布：%s\n", strings.Join(laidout, "、"))
	return 0
}
