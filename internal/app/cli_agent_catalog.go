//go:build !js

package app

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

type cliBlockListItem struct {
	Type        string        `json:"type"`
	Name        string        `json:"name"`
	Category    string        `json:"category"`
	Description string        `json:"description,omitempty"`
	Hidden      bool          `json:"hidden,omitempty"`
	ModelKind   string        `json:"modelKind,omitempty"`
	ModelName   string        `json:"modelName,omitempty"`
	ModelVendor string        `json:"modelVendor,omitempty"`
	FamilyID    string        `json:"familyId,omitempty"`
	FamilyName  string        `json:"familyName,omitempty"`
	Interface   string        `json:"interface,omitempty"`
	OpType      string        `json:"opType,omitempty"`
	Inputs      []cliPortInfo `json:"inputs"`
	Outputs     []cliPortInfo `json:"outputs"`
	InputCount  int           `json:"inputCount"`
	OutputCount int           `json:"outputCount"`
	ParamCount  int           `json:"paramCount"`
	ParamKeys   []string      `json:"paramKeys,omitempty"`
	Card        cliCardInfo   `json:"card"`
}

func cliBlockListItemFromDef(def *BlockDef) cliBlockListItem {
	ins := make([]cliPortInfo, 0, len(def.Inputs))
	for _, p := range def.Inputs {
		ins = append(ins, cliPortInfo{ID: p.ID, Name: p.Name})
	}
	outs := make([]cliPortInfo, 0, len(def.Outputs))
	for _, p := range def.Outputs {
		outs = append(outs, cliPortInfo{ID: p.ID, Name: p.Name})
	}
	keys := make([]string, 0, len(def.Params))
	for _, pd := range def.Params {
		if pd.Key != "" {
			keys = append(keys, pd.Key)
		}
	}
	return cliBlockListItem{
		Type: def.Type, Name: def.Name, Category: def.Category, Description: def.Description,
		Hidden: def.Hidden, ModelKind: def.ModelKind, ModelName: def.ModelName,
		ModelVendor: def.ModelVendor, FamilyID: def.FamilyID, FamilyName: def.FamilyName,
		Interface: def.FamilyIface, OpType: def.OpType,
		Inputs: ins, Outputs: outs, InputCount: len(ins), OutputCount: len(outs),
		ParamCount: len(keys), ParamKeys: keys,
		Card: cliMakeBlockCard(def, nil, nil),
	}
}

func cliBoolFlag(parsed *cliParsedArgs, names ...string) bool {
	for _, n := range names {
		if parsed.set[n] {
			return true
		}
	}
	return false
}

func cliBlockDefSearchText(def *BlockDef) string {
	if def == nil {
		return ""
	}
	return strings.ToLower(strings.Join([]string{
		def.Type, def.Name, def.Category, def.Description, def.OpType,
		def.ModelKind, def.ModelName, def.ModelVendor, def.FamilyID, def.FamilyName, def.FamilyIface,
	}, " "))
}

func cliQueryMatchAll(hay string, query string) bool {
	for _, tok := range strings.Fields(strings.ToLower(strings.TrimSpace(query))) {
		if !strings.Contains(hay, tok) {
			return false
		}
	}
	return true
}

func cliRunBlocks(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"category": {name: "category", value: true}, "c": {name: "category", value: true},
		"model": {name: "model", value: true}, "component": {name: "component", value: true},
		"module": {name: "module", value: true}, "iface": {name: "iface", value: true},
		"hidden": {name: "hidden"}, "all": {name: "all"},
		"limit": {name: "limit", value: true}, "offset": {name: "offset", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	query := strings.Join(parsed.positionals, " ")
	cat := strings.TrimSpace(parsed.values["category"])
	model := strings.TrimSpace(parsed.values["model"])
	comp := strings.TrimSpace(parsed.values["component"])
	mod := strings.TrimSpace(parsed.values["module"])
	iface := strings.TrimSpace(parsed.values["iface"])
	includeHidden := cliBoolFlag(parsed, "hidden")
	all := cliBoolFlag(parsed, "all")
	hasFilter := cat != "" || model != "" || comp != "" || mod != "" || iface != ""
	needModel := all || query != "" || hasFilter || includeHidden
	defs := cliAllBlockDefs(needModel)

	var compID string
	if comp != "" {
		compID = ComponentIDFromChoice(comp)
		if compID == "" {
			compID = strings.ToLower(comp)
		}
	}
	items := make([]cliBlockListItem, 0, 64)
	for _, def := range defs {
		if def == nil {
			continue
		}
		if def.Hidden && !includeHidden {
			continue
		}
		if !all && query == "" && !hasFilter && def.ModelKind != "" {
			continue
		}
		if cat != "" && !strings.Contains(strings.ToLower(def.Category), strings.ToLower(cat)) {
			continue
		}
		if model != "" {
			hay := strings.ToLower(def.ModelName + " " + def.Name + " " + def.Description)
			if !strings.Contains(hay, strings.ToLower(model)) {
				continue
			}
		}
		if comp != "" {
			fid := strings.ToLower(def.FamilyID)
			hay := strings.ToLower(def.FamilyID + " " + def.FamilyName + " " + def.Name + " " + def.Description + " " + def.Type)
			if fid != strings.ToLower(compID) && !strings.Contains(hay, strings.ToLower(comp)) {
				continue
			}
		}
		if mod != "" {
			hay := strings.ToLower(def.ModelName + " " + def.Name + " " + def.Description + " " + def.Type)
			if !strings.Contains(hay, strings.ToLower(mod)) {
				continue
			}
		}
		if iface != "" {
			hay := strings.ToLower(def.FamilyIface + " " + def.Name + " " + def.Description + " " + def.Type)
			if !strings.Contains(hay, strings.ToLower(iface)) {
				continue
			}
		}
		if query != "" && !cliQueryMatchAll(cliBlockDefSearchText(def), query) {
			continue
		}
		items = append(items, cliBlockListItemFromDef(def))
	}
	total := len(items)
	offset := 0
	if v := strings.TrimSpace(parsed.values["offset"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			offset = n
		}
	}
	if offset > total {
		offset = total
	}
	items = items[offset:]
	if v := strings.TrimSpace(parsed.values["limit"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(items) {
			items = items[:n]
		}
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"total": total, "offset": offset, "count": len(items),
			"query": query, "all": all, "blocks": items,
		})
		return 0
	}
	if len(items) == 0 {
		fmt.Fprintln(stdout, "没有匹配的积木。")
		return 0
	}
	for _, it := range items {
		line := fmt.Sprintf("%s  %s  [%s]  输入%d/输出%d/参数%d", it.Type, it.Name, it.Category, it.InputCount, it.OutputCount, it.ParamCount)
		if it.ModelName != "" {
			line += "  · 型号 " + it.ModelName
		}
		if it.Card.OpensEditor {
			line += "  · 编辑器 " + it.Card.Editor
		}
		fmt.Fprintln(stdout, line)
		if it.Description != "" {
			fmt.Fprintln(stdout, "    "+truncateText(strings.ReplaceAll(it.Description, "\n", " "), 120))
		}
	}
	if !needModel {
		fmt.Fprintf(stdout, "\n共 %d 条（通用积木；加 --all 可查看型号专属积木，共 %d 条）\n", total, len(cliAllBlockDefs(true)))
	} else {
		fmt.Fprintf(stdout, "\n共 %d 条，显示 %d 条（offset %d）\n", total, len(items), offset)
	}
	return 0
}

func cliRunBlock(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"chip": {name: "chip", value: true}, "component": {name: "component", value: true},
		"module": {name: "module", value: true}, "param": {name: "param", value: true},
		"p": {name: "param", value: true}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprintln(stderr, "错误：请提供积木类型，例如 tilemcu block oled.show")
		return 2
	}
	typeName := strings.TrimSpace(parsed.positionals[0])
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
		cands := []string{}
		for _, d := range cliAllBlockDefs(true) {
			if strings.Contains(strings.ToLower(d.Type+" "+d.Name), strings.ToLower(typeName)) {
				cands = append(cands, d.Type)
				if len(cands) >= 8 {
					break
				}
			}
		}
		fmt.Fprintf(stderr, "错误：未知积木类型 %q", typeName)
		if len(cands) > 0 {
			fmt.Fprintf(stderr, "（相近：%s）", strings.Join(cands, "、"))
		}
		fmt.Fprintln(stderr, "；用 `tilemcu blocks 关键字` 搜索。")
		return 1
	}
	chipName := strings.TrimSpace(parsed.values["chip"])
	var chip *ChipSpec
	if chipName != "" {
		chip = ChipByName(chipName)
		if chip == nil {
			fmt.Fprintf(stderr, "错误：不支持的芯片 %q；可用 `tilemcu chips %s` 搜索。\n", chipName, chipName)
			return 1
		}
	}
	projName := "preview"
	projChip := chipName
	if chip == nil {
		projChip = DefaultChipName
	}
	p := NewProject(projName, projChip)
	r := p.Main()
	overrides, err := cliParseParamPairs(parsed.multi["param"])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	if v := strings.TrimSpace(parsed.values["component"]); v != "" {
		overrides["component"] = v
	}
	if v := strings.TrimSpace(parsed.values["module"]); v != "" {
		overrides["module"] = v
	}
	info, _, err := cliBuildBlockInfo(def, chip, p, r, overrides)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, info)
		return 0
	}
	fmt.Fprintf(stdout, "%s  %s\n", info.Type, info.Name)
	fmt.Fprintf(stdout, "分类：%s", info.Category)
	if info.Hidden {
		fmt.Fprint(stdout, "（隐藏）")
	}
	if info.ModelName != "" {
		fmt.Fprintf(stdout, "  · 型号：%s", info.ModelName)
	}
	if info.FamilyName != "" {
		fmt.Fprintf(stdout, "  · 家族：%s", info.FamilyName)
	}
	fmt.Fprintln(stdout)
	if info.Description != "" {
		fmt.Fprintln(stdout, "说明："+info.Description)
	}
	card := info.Card
	fmt.Fprintf(stdout, "卡片：%s「%s」 图标 %s", card.Kind, card.Title, card.Icon)
	if card.OpensEditor {
		fmt.Fprintf(stdout, "  · 打开编辑器卡片：%s (%s)", card.EditorTitle, card.Editor)
	}
	fmt.Fprintln(stdout)
	if card.Summary != "" {
		fmt.Fprintln(stdout, "卡片摘要："+card.Summary)
	}
	if card.Headless != "" {
		fmt.Fprintln(stdout, "无头配置："+card.Headless)
	}
	fmt.Fprintf(stdout, "输入端点（%d）：", info.InputCount)
	for i, pt := range info.Inputs {
		if i > 0 {
			fmt.Fprint(stdout, "，")
		}
		fmt.Fprintf(stdout, "%s=%s", pt.ID, pt.Name)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "输出端点（%d）：", info.OutputCount)
	for i, pt := range info.Outputs {
		if i > 0 {
			fmt.Fprint(stdout, "，")
		}
		fmt.Fprintf(stdout, "%s=%s", pt.ID, pt.Name)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "参数（%d）：\n", len(info.Params))
	for _, pd := range info.Params {
		flags := []string{pd.Kind}
		if pd.Locked {
			flags = append(flags, "锁定")
		}
		if !pd.Visible {
			flags = append(flags, "当前隐藏")
		}
		if pd.Dynamic != "" {
			flags = append(flags, "动态:"+pd.Dynamic)
		}
		fmt.Fprintf(stdout, "  - %s = %q  [%s]  %s\n", pd.Key, pd.Value, strings.Join(flags, ","), pd.Label)
		if len(pd.Options) > 0 {
			opts := pd.Options
			if len(opts) > 20 {
				opts = opts[:20]
			}
			fmt.Fprintf(stdout, "      可选：%s", strings.Join(opts, " / "))
			if len(pd.Options) > len(opts) {
				fmt.Fprintf(stdout, " …共 %d 项（--json 查看全部）", len(pd.Options))
			}
			fmt.Fprintln(stdout)
		}
		if pd.Help != "" {
			fmt.Fprintln(stdout, "      说明："+pd.Help)
		}
	}
	if info.CodeTemplate != "" {
		fmt.Fprintln(stdout, "代码模板："+info.CodeTemplate)
	}
	return 0
}

// cliPartManifestView is the lightweight part identity embedded in the default
// agent manifest. Full part details stay available through `tilemcu parts`.
type cliPartManifestView struct {
	Name        string `json:"name"`
	Domain      string `json:"domain"`
	Category    string `json:"category"`
	Subcategory string `json:"subcategory"`
	Vendor      string `json:"vendor"`
	Package     string `json:"package"`
	Interface   string `json:"interface"`
	LCSC        string `json:"lcsc,omitempty"`
	NeedsSDK    bool   `json:"needsSdk"`
	DriverDir   string `json:"driverDir,omitempty"`
}

type cliComponentView struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	Group         string             `json:"group"`
	Interface     string             `json:"interface"`
	InterfaceMain string             `json:"interfacePrimary"`
	Summary       string             `json:"summary"`
	MountNote     string             `json:"mountNote,omitempty"`
	OfficialSDK   string             `json:"officialSdk,omitempty"`
	OfficialURL   string             `json:"officialUrl,omitempty"`
	UsageNote     string             `json:"usageNote,omitempty"`
	Models        []string           `json:"models"`
	ModelCount    int                `json:"modelCount"`
	DefaultBus    string             `json:"defaultBus"`
	DefaultPin    string             `json:"defaultPin"`
	DefaultPin2   string             `json:"defaultPin2,omitempty"`
	DefaultPin3   string             `json:"defaultPin3,omitempty"`
	DefaultAddr   string             `json:"defaultAddress,omitempty"`
	ReadChannels  string             `json:"readChannels,omitempty"`
	WriteChannels string             `json:"writeChannels,omitempty"`
	CanInit       bool               `json:"canInit"`
	CanRead       bool               `json:"canRead"`
	CanWrite      bool               `json:"canWrite"`
	InitTemplate  *cliBlockInfo      `json:"initTemplate,omitempty"`
	ModelBlocks   []cliBlockListItem `json:"modelBlocks,omitempty"`
}

func cliComponentViewFor(c ComponentSpec, full bool) cliComponentView {
	models := componentModelList(c)
	return cliComponentView{
		ID: c.ID, Name: c.Name, Group: c.Group, Interface: c.Interface,
		InterfaceMain: componentPrimaryInterface(c), Summary: c.Summary, MountNote: c.MountNote,
		OfficialSDK: c.OfficialSDK, OfficialURL: c.OfficialURL, UsageNote: c.UsageNote,
		Models: models, ModelCount: len(models),
		DefaultBus: c.DefaultBus, DefaultPin: c.DefaultPin, DefaultPin2: c.DefaultPin2, DefaultPin3: c.DefaultPin3,
		DefaultAddr: c.DefaultAddr, ReadChannels: c.ReadChannels, WriteChannels: c.WriteChannels,
		CanInit: c.CanInit, CanRead: c.CanRead, CanWrite: c.CanWrite,
	}
}

func cliRunComponents(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"interface": {name: "interface", value: true}, "group": {name: "group", value: true},
		"full": {name: "full"}, "f": {name: "full"}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	query := strings.Join(parsed.positionals, " ")
	list := SearchComponents(query)
	iface := strings.ToLower(strings.TrimSpace(parsed.values["interface"]))
	group := strings.ToLower(strings.TrimSpace(parsed.values["group"]))
	out := make([]cliComponentView, 0, len(list))
	for _, c := range list {
		if iface != "" && !strings.Contains(strings.ToLower(c.Interface), iface) {
			continue
		}
		if group != "" && !strings.Contains(strings.ToLower(c.Group), group) {
			continue
		}
		out = append(out, cliComponentViewFor(c, false))
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"total": len(out), "components": out})
		return 0
	}
	if len(out) == 0 {
		fmt.Fprintln(stdout, "没有匹配的元器件。")
		return 0
	}
	full := cliBoolFlag(parsed, "full")
	for _, c := range out {
		fmt.Fprintf(stdout, "%s  %s  [%s / %s]  默认 %s %s\n", c.ID, c.Name, c.Group, c.Interface, c.DefaultBus, c.DefaultPin)
		if full {
			fmt.Fprintf(stdout, "    型号(%d)：%s\n", len(c.Models), strings.Join(c.Models, " / "))
			fmt.Fprintln(stdout, "    说明："+c.Summary)
			if c.MountNote != "" {
				fmt.Fprintln(stdout, "    直焊装配："+c.MountNote)
			}
			if c.OfficialSDK != "" || c.OfficialURL != "" || c.UsageNote != "" {
				fmt.Fprintln(stdout, "    官方SDK/资料："+c.OfficialSDK+"  官方链接："+c.OfficialURL)
				fmt.Fprintln(stdout, "    调用要点："+c.UsageNote)
			}
			if c.ReadChannels != "" {
				fmt.Fprintln(stdout, "    读取通道："+c.ReadChannels)
			}
			if c.WriteChannels != "" {
				fmt.Fprintln(stdout, "    写入通道："+c.WriteChannels)
			}
		} else {
			preview := c.Models
			if len(preview) > 5 {
				preview = preview[:5]
			}
			fmt.Fprintf(stdout, "    型号(%d)：%s…\n", c.ModelCount, strings.Join(preview, " / "))
		}
	}
	fmt.Fprintf(stdout, "\n共 %d 个元器件家族。\n", len(out))
	return 0
}

func cliRunComponent(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"chip": {name: "chip", value: true}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	key := strings.TrimSpace(strings.Join(parsed.positionals, " "))
	if key == "" {
		fmt.Fprintln(stderr, "错误：请提供元器件 ID 或名称，例如 tilemcu component dht")
		return 2
	}
	id := ComponentIDFromChoice(key)
	if id == "" {
		matches := SearchComponents(key)
		if len(matches) == 1 {
			id = matches[0].ID
		} else if len(matches) > 1 {
			ids := []string{}
			for i, m := range matches {
				if i >= 12 {
					break
				}
				ids = append(ids, m.ID)
			}
			fmt.Fprintf(stderr, "错误：%q 匹配到多个元器件：%s；请使用更精确的 ID。\n", key, strings.Join(ids, "、"))
			return 1
		}
	}
	c := ComponentByID(id)
	if c == nil {
		fmt.Fprintf(stderr, "错误：未知元器件 %q；可用 `tilemcu components 关键词` 搜索。\n", key)
		return 1
	}
	chipName := strings.TrimSpace(parsed.values["chip"])
	var chip *ChipSpec
	if chipName != "" {
		chip = ChipByName(chipName)
		if chip == nil {
			fmt.Fprintf(stderr, "错误：不支持的芯片 %q。\n", chipName)
			return 1
		}
	} else {
		chipName = DefaultChipName
	}
	view := cliComponentViewFor(*c, true)
	p := NewProject("preview", chipName)
	r := p.Main()
	if def := BlockDefByType("component.init"); def != nil {
		if info, _, err := cliBuildBlockInfo(def, chip, p, r, map[string]string{"component": c.ID}); err == nil {
			view.InitTemplate = info
		}
	}
	if c.Group != "通信模组" {
		for _, def := range ModelBlocksForFamily(c.ID) {
			if def != nil {
				view.ModelBlocks = append(view.ModelBlocks, cliBlockListItemFromDef(def))
			}
		}
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, view)
		return 0
	}
	fmt.Fprintf(stdout, "%s  %s\n", view.ID, view.Name)
	fmt.Fprintf(stdout, "分组：%s  · 接口：%s  · 默认：%s / %s", view.Group, view.Interface, view.DefaultBus, view.DefaultPin)
	if view.DefaultPin2 != "" {
		fmt.Fprintf(stdout, " / %s", view.DefaultPin2)
	}
	if view.DefaultPin3 != "" {
		fmt.Fprintf(stdout, " / %s", view.DefaultPin3)
	}
	if view.DefaultAddr != "" && view.DefaultAddr != "-" {
		fmt.Fprintf(stdout, "  · 地址：%s", view.DefaultAddr)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "说明："+view.Summary)
	if view.MountNote != "" {
		fmt.Fprintln(stdout, "直焊装配："+view.MountNote)
	}
	if view.OfficialSDK != "" {
		fmt.Fprintln(stdout, "官方SDK/资料："+view.OfficialSDK)
	}
	if view.OfficialURL != "" {
		fmt.Fprintln(stdout, "官方链接："+view.OfficialURL)
	}
	if view.UsageNote != "" {
		fmt.Fprintln(stdout, "调用要点："+view.UsageNote)
	}
	fmt.Fprintf(stdout, "兼容型号（%d）：%s\n", len(view.Models), strings.Join(view.Models, " / "))
	fmt.Fprintf(stdout, "能力：初始化=%v 读取=%v 写入=%v\n", view.CanInit, view.CanRead, view.CanWrite)
	if view.ReadChannels != "" {
		fmt.Fprintln(stdout, "读取通道："+view.ReadChannels)
	}
	if view.WriteChannels != "" {
		fmt.Fprintln(stdout, "写入通道："+view.WriteChannels)
	}
	if view.InitTemplate != nil {
		fmt.Fprintln(stdout, "初始化积木参数（component.init）：")
		for _, pd := range view.InitTemplate.Params {
			if !pd.Visible {
				continue
			}
			fmt.Fprintf(stdout, "  - %s = %q  [%s]  %s\n", pd.Key, pd.Value, pd.Kind, pd.Label)
		}
	}
	if len(view.ModelBlocks) > 0 {
		fmt.Fprintf(stdout, "专属积木（%d）：%s\n", len(view.ModelBlocks), func() string {
			types := make([]string, 0, len(view.ModelBlocks))
			for i, b := range view.ModelBlocks {
				if i >= 16 {
					types = append(types, "…")
					break
				}
				types = append(types, b.Type)
			}
			return strings.Join(types, "、")
		}())
	}
	return 0
}

type cliModuleView struct {
	Name         string             `json:"name"`
	Slug         string             `json:"slug"`
	Vendor       string             `json:"vendor,omitempty"`
	VendorEN     string             `json:"vendorEn,omitempty"`
	Category     string             `json:"category"`
	CategoryName string             `json:"categoryName"`
	Interface    string             `json:"interface"`
	Chip         string             `json:"chip,omitempty"`
	Profile      string             `json:"profile,omitempty"`
	Frequency    string             `json:"frequency,omitempty"`
	DriverDir    string             `json:"driverDir,omitempty"`
	Summary      string             `json:"summary,omitempty"`
	OfficialSDK  string             `json:"officialSdk,omitempty"`
	OfficialURL  string             `json:"officialUrl,omitempty"`
	UsageNote    string             `json:"usageNote,omitempty"`
	Protocol     string             `json:"protocol,omitempty"`
	Aliases      []string           `json:"aliases,omitempty"`
	Blocks       []cliBlockListItem `json:"blocks,omitempty"`
}

func cliModuleViewFor(m ModuleSpec, withBlocks bool) cliModuleView {
	v := cliModuleView{
		Name: m.Name, Slug: m.Slug, Vendor: m.Vendor, VendorEN: m.VendorEN,
		Category: m.Category, CategoryName: m.CategoryName, Interface: m.Interface,
		Chip: m.Chip, Profile: m.Profile, Frequency: m.Frequency,
		DriverDir: m.DriverDir, Summary: m.Summary,
		OfficialSDK: m.OfficialSDK, OfficialURL: m.OfficialURL,
		UsageNote: m.UsageNote, Protocol: m.Protocol,
		Aliases: append([]string(nil), m.Aliases...),
	}
	if withBlocks {
		for _, def := range ModelBlocksForModule(m.Name) {
			if def != nil {
				v.Blocks = append(v.Blocks, cliBlockListItemFromDef(def))
			}
		}
	}
	return v
}

func cliRunModules(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"category": {name: "category", value: true}, "interface": {name: "interface", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	query := strings.ToLower(strings.Join(parsed.positionals, " "))
	cat := strings.ToLower(strings.TrimSpace(parsed.values["category"]))
	iface := strings.ToLower(strings.TrimSpace(parsed.values["interface"]))
	out := []cliModuleView{}
	for _, m := range ListModules() {
		hay := strings.ToLower(strings.Join([]string{m.Name, m.Slug, m.Vendor, m.VendorEN, m.Category, m.CategoryName, m.Interface, m.Chip, m.Frequency, m.Summary, m.DriverDir, m.OfficialSDK, m.OfficialURL, m.UsageNote, strings.Join(m.Aliases, " ")}, " "))
		if query != "" && !cliQueryMatchAll(hay, query) {
			continue
		}
		if cat != "" && !strings.Contains(strings.ToLower(m.Category+" "+m.CategoryName), cat) {
			continue
		}
		if iface != "" && !strings.EqualFold(strings.TrimSpace(m.Interface), strings.TrimSpace(iface)) {
			continue
		}
		out = append(out, cliModuleViewFor(m, false))
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"total": len(out), "modules": out})
		return 0
	}
	if len(out) == 0 {
		fmt.Fprintln(stdout, "没有匹配的通信模块。")
		return 0
	}
	for _, m := range out {
		chipLabel := m.Chip
		if strings.TrimSpace(chipLabel) == "" {
			chipLabel = "自定义（可填）"
		}
		fmt.Fprintf(stdout, "%s  [%s / %s]  %s", m.Name, m.CategoryName, m.Interface, chipLabel)
		freqLabel := m.Frequency
		if strings.TrimSpace(freqLabel) == "" {
			freqLabel = "自定义（可填）"
		}
		fmt.Fprintf(stdout, "  · %s", freqLabel)
		fmt.Fprintln(stdout)
		if m.Summary != "" {
			fmt.Fprintln(stdout, "    "+m.Summary)
		}
		if m.OfficialSDK != "" || m.OfficialURL != "" || m.UsageNote != "" || m.DriverDir != "" {
			fmt.Fprintln(stdout, "    官方SDK："+m.OfficialSDK+"  官方链接："+m.OfficialURL+"  驱动："+m.DriverDir)
			fmt.Fprintln(stdout, "    调用要点："+m.UsageNote)
		}
	}
	fmt.Fprintf(stdout, "\n共 %d 个模块。\n", len(out))
	return 0
}

func cliRunModule(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{"json": {name: "json"}, "j": {name: "json"}})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	name := strings.TrimSpace(strings.Join(parsed.positionals, " "))
	if name == "" {
		fmt.Fprintln(stderr, "错误：请提供模块名称，例如 tilemcu module Ra-01")
		return 2
	}
	m := ModuleByName(name)
	if m == nil {
		cands := ModuleNamesMatching(name)
		if len(cands) > 10 {
			cands = cands[:10]
		}
		fmt.Fprintf(stderr, "错误：未知模块 %q", name)
		if len(cands) > 0 {
			fmt.Fprintf(stderr, "（相近：%s）", strings.Join(cands, "、"))
		}
		fmt.Fprintln(stderr, "；可用 `tilemcu modules 关键词` 搜索。")
		return 1
	}
	view := cliModuleViewFor(*m, true)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, view)
		return 0
	}
	fmt.Fprintf(stdout, "%s  (%s · %s)\n", view.Name, view.Vendor, view.VendorEN)
	chipLabel, freqLabel := view.Chip, view.Frequency
	if chipLabel == "" {
		chipLabel = "自定义（可填）"
	}
	if freqLabel == "" {
		freqLabel = "自定义（可填）"
	}
	fmt.Fprintf(stdout, "分类：%s（%s）  · 接口：%s  · 芯片：%s  · 档案：%s", view.CategoryName, view.Category, view.Interface, chipLabel, view.Profile)
	fmt.Fprintf(stdout, "  · 频段：%s", freqLabel)
	fmt.Fprintln(stdout)
	if len(view.Aliases) > 0 {
		fmt.Fprintln(stdout, "别名："+strings.Join(view.Aliases, "、"))
	}
	if view.Summary != "" {
		fmt.Fprintln(stdout, "说明："+view.Summary)
	}
	if view.Protocol != "" {
		fmt.Fprintln(stdout, "协议："+view.Protocol)
	}
	if view.DriverDir != "" {
		fmt.Fprintln(stdout, "驱动："+view.DriverDir)
	}
	if view.OfficialSDK != "" {
		fmt.Fprintln(stdout, "官方SDK/资料："+view.OfficialSDK)
	}
	if view.OfficialURL != "" {
		fmt.Fprintln(stdout, "官方链接："+view.OfficialURL)
	}
	if view.UsageNote != "" {
		fmt.Fprintln(stdout, "调用要点："+view.UsageNote)
	}
	fmt.Fprintf(stdout, "专属积木（%d）：\n", len(view.Blocks))
	for _, b := range view.Blocks {
		fmt.Fprintf(stdout, "  - %s  %s  输入%d/输出%d/参数%d\n", b.Type, b.Name, b.InputCount, b.OutputCount, b.ParamCount)
		fmt.Fprintf(stdout, "      %s\n", truncateText(strings.ReplaceAll(b.Description, "\n", " "), 100))
	}
	return 0
}

type cliChipListItem struct {
	Name        string `json:"name"`
	Vendor      string `json:"vendor,omitempty"`
	Core        string `json:"core,omitempty"`
	CoreGroup   string `json:"coreGroup,omitempty"`
	Family      string `json:"family,omitempty"`
	FamilyLabel string `json:"familyLabel,omitempty"`
	ClockMHz    int    `json:"clockMHz,omitempty"`
	FlashKB     int    `json:"flashKB,omitempty"`
	RAMKB       int    `json:"ramKB,omitempty"`
	PinCount    int    `json:"pinCount,omitempty"`
	Curated     bool   `json:"curated"`
	Popular     bool   `json:"popular"`
}

type cliPartView struct {
	Name              string  `json:"name"`
	Domain            string  `json:"domain"`
	Category          string  `json:"category"`
	Subcategory       string  `json:"subcategory"`
	Vendor            string  `json:"vendor"`
	Package           string  `json:"package"`
	Interface         string  `json:"interface"`
	KeyParams         string  `json:"keyParams"`
	PriceUSD          float64 `json:"priceUSD"`
	Stock             int     `json:"stock"`
	LCSC              string  `json:"lcsc"`
	Preferred         bool    `json:"preferred"`
	Priority          string  `json:"priority"`
	OfficialSDK       string  `json:"officialSdk"`
	OfficialURL       string  `json:"officialUrl"`
	Datasheet         string  `json:"datasheet"`
	DriverDir         string  `json:"driverDir"`
	UsageNote         string  `json:"usageNote"`
	NeedsSDK          bool    `json:"needsSdk"`
	TypeClass         string  `json:"typeClass"`
	DriverStatus      string  `json:"driverStatus"`
	BlockedReason     string  `json:"blockedReason,omitempty"`
	OfficialDocStatus string  `json:"officialDocStatus"`
}

func cliRunParts(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"domain": {name: "domain", value: true}, "category": {name: "category", value: true},
		"limit": {name: "limit", value: true}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	query := strings.Join(parsed.positionals, " ")
	limit := 30
	if v := strings.TrimSpace(parsed.values["limit"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			limit = n
		}
	}
	matches := SearchParts(query, parsed.values["domain"], parsed.values["category"])
	total := len(matches)
	shown := matches
	if limit > 0 && len(shown) > limit {
		shown = shown[:limit]
	}
	out := make([]cliPartView, 0, len(shown))
	for _, p := range shown {
		out = append(out, cliPartView{
			Name: p.Name, Domain: p.Domain, Category: p.Category, Subcategory: p.Subcategory,
			Vendor: p.Vendor, Package: p.Package, Interface: p.Interface, KeyParams: p.KeyParams,
			PriceUSD: p.PriceUSD, Stock: p.Stock, LCSC: p.LCSC, Preferred: p.Preferred, Priority: p.Priority,
			OfficialSDK: p.OfficialSDK, OfficialURL: p.OfficialURL,
			Datasheet: p.Datasheet, DriverDir: p.DriverDir,
			UsageNote: p.UsageNote, NeedsSDK: p.NeedsSDK,
			TypeClass: p.TypeClass, DriverStatus: p.DriverStatus,
			BlockedReason: p.BlockedReason, OfficialDocStatus: p.OfficialDocStatus,
		})
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"total": total, "limit": limit, "parts": out,
			"byDomain": CountPartsByDomain(),
		})
		return 0
	}
	if len(out) == 0 {
		fmt.Fprintln(stdout, "没有匹配的物料。")
		return 0
	}
	for _, p := range out {
		fmt.Fprintf(stdout, "%s  [%s / %s / %s]  %s  %s  $%.4f  stock=%d  %s  %s  needsSdk=%t  sdk=%s\n",
			p.Name, p.Domain, p.Category, p.Subcategory, p.Vendor, p.Package,
			p.PriceUSD, p.Stock, p.LCSC, p.Priority, p.NeedsSDK, p.OfficialSDK)
		if p.OfficialURL != "" {
			fmt.Fprintf(stdout, "    URL: %s\n", p.OfficialURL)
		}
		if p.UsageNote != "" {
			fmt.Fprintf(stdout, "    说明: %s\n", p.UsageNote)
		}
		if p.TypeClass != "" || p.DriverStatus != "" {
			fmt.Fprintf(stdout, "    类型: %s  驱动状态: %s\n", p.TypeClass, p.DriverStatus)
		}
		if p.BlockedReason != "" {
			fmt.Fprintf(stdout, "    阻塞原因: %s\n", p.BlockedReason)
		}
		if p.OfficialDocStatus != "" {
			fmt.Fprintf(stdout, "    官方资料核对: %s\n", p.OfficialDocStatus)
		}
	}
	fmt.Fprintf(stdout, "\n共 %d 条物料（显示 %d 条）。\n", total, len(out))
	return 0
}

func cliRunChips(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"curated": {name: "curated"}, "limit": {name: "limit", value: true},
		"page": {name: "page", value: true}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	query := strings.Join(parsed.positionals, " ")
	page := 0
	if v := strings.TrimSpace(parsed.values["page"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			page = n
		}
	}
	limit := 30
	if v := strings.TrimSpace(parsed.values["limit"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	kind := chipPickerKindCurated
	if strings.TrimSpace(query) != "" || cliBoolFlag(parsed, "curated") {
		kind = chipPickerKindCurated
	}
	if strings.TrimSpace(query) == "" && !cliBoolFlag(parsed, "curated") {
		kind = chipPickerKindCurated
	} else if strings.TrimSpace(query) != "" && !cliBoolFlag(parsed, "curated") {
		kind = chipPickerKindAll
	}
	items, total, pages, actual := filterChipPicker(query, kind, "", page, limit)
	out := make([]cliChipListItem, 0, len(items))
	for _, b := range items {
		out = append(out, cliChipListItem{
			Name: b.Name, Vendor: b.Vendor, Core: b.Core, CoreGroup: b.CoreGroup,
			Family: b.Family, FamilyLabel: b.FamilyLabel, ClockMHz: b.ClockMHz,
			FlashKB: b.FlashKB, RAMKB: b.RAMKB, PinCount: b.PinCount,
			Curated: b.Curated, Popular: b.Popular,
		})
	}
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{
			"total": total, "page": actual, "pages": pages, "pageSize": limit,
			"curatedCount": CuratedChipCount(), "catalogCount": CatalogChipCount(),
			"chips": out,
		})
		return 0
	}
	if len(out) == 0 {
		fmt.Fprintln(stdout, "没有匹配的芯片。")
		return 0
	}
	for _, c := range out {
		meta := []string{}
		if c.Core != "" {
			meta = append(meta, c.Core)
		}
		if c.ClockMHz > 0 {
			meta = append(meta, fmt.Sprintf("%dMHz", c.ClockMHz))
		}
		if c.FlashKB > 0 {
			meta = append(meta, fmt.Sprintf("Flash %dKB", c.FlashKB))
		}
		if c.RAMKB > 0 {
			meta = append(meta, fmt.Sprintf("RAM %dKB", c.RAMKB))
		}
		if c.PinCount > 0 {
			meta = append(meta, fmt.Sprintf("%d脚", c.PinCount))
		}
		fmt.Fprintf(stdout, "%s  [%s]  %s\n", c.Name, c.Vendor, strings.Join(meta, " · "))
	}
	fmt.Fprintf(stdout, "\n第 %d/%d 页（共 %d 个芯片；精选 %d，目录 %d）\n", actual+1, maxInt(1, pages), total, CuratedChipCount(), CatalogChipCount())
	return 0
}

type cliChipDetail struct {
	Name        string            `json:"name"`
	Vendor      string            `json:"vendor,omitempty"`
	Core        string            `json:"core,omitempty"`
	Family      string            `json:"family,omitempty"`
	Package     string            `json:"package,omitempty"`
	FlashKB     int               `json:"flashKB,omitempty"`
	RAMKB       int               `json:"ramKB,omitempty"`
	Note        string            `json:"note,omitempty"`
	Popular     bool              `json:"popular"`
	HasPWM      bool              `json:"hasPWM"`
	HasEXTI     bool              `json:"hasEXTI"`
	HasRadio    bool              `json:"hasRadio"`
	Pins        []string          `json:"pins"`
	PinCount    int               `json:"pinCount"`
	UART        []string          `json:"uart"`
	I2C         []string          `json:"i2c"`
	SPI         []string          `json:"spi"`
	Timers      []string          `json:"timers"`
	ADC         []string          `json:"adc"`
	DefaultBus  map[string]string `json:"defaultBus,omitempty"`
	DefaultPins map[string]string `json:"defaultPins,omitempty"`
}

func cliChipDetailFor(c *ChipSpec) cliChipDetail {
	if c == nil {
		return cliChipDetail{}
	}
	defaults := map[string]string{}
	for _, k := range []string{"pin", "pin2", "pin3", "tx", "rx", "scl", "sda", "cs", "sck", "mosi", "miso", "dc", "rst", "bl"} {
		if v := c.DefaultPinFor(k); v != "" {
			defaults[k] = v
		}
	}
	return cliChipDetail{
		Name: c.Name, Vendor: c.Vendor, Core: c.Core, Family: c.Family, Package: c.Package,
		FlashKB: c.FlashKB, RAMKB: c.RAMKB, Note: c.Note, Popular: c.Popular,
		HasPWM: c.HasPWM, HasEXTI: c.HasEXTI, HasRadio: c.HasRadio,
		Pins: append([]string{}, c.Pins...), PinCount: len(c.Pins),
		UART: append([]string{}, c.UART...), I2C: append([]string{}, c.I2C...),
		SPI: append([]string{}, c.SPI...), Timers: append([]string{}, c.Timers...),
		ADC:        append([]string{}, c.ADC...),
		DefaultBus: c.DefaultBus, DefaultPins: defaults,
	}
}

func cliRunChip(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{"json": {name: "json"}, "j": {name: "json"}})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	name := strings.TrimSpace(strings.Join(parsed.positionals, " "))
	if name == "" {
		fmt.Fprintln(stderr, "错误：请提供芯片型号，例如 tilemcu chip STM32F103C8T6")
		return 2
	}
	c := ChipByName(name)
	if c == nil {
		fmt.Fprintf(stderr, "错误：不支持的芯片 %q；可用 `tilemcu chips %s` 搜索。\n", name, name)
		return 1
	}
	detail := cliChipDetailFor(c)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, detail)
		return 0
	}
	fmt.Fprintf(stdout, "%s  [%s]  %s  %s\n", detail.Name, detail.Vendor, detail.Core, detail.Package)
	if detail.Note != "" {
		fmt.Fprintln(stdout, "说明："+detail.Note)
	}
	fmt.Fprintf(stdout, "Flash %dKB  RAM %dKB  · PWM=%v EXTI=%v Radio=%v\n", detail.FlashKB, detail.RAMKB, detail.HasPWM, detail.HasEXTI, detail.HasRadio)
	fmt.Fprintln(stdout, "引脚："+strings.Join(detail.Pins, " "))
	fmt.Fprintln(stdout, "UART："+strings.Join(detail.UART, " / "))
	fmt.Fprintln(stdout, "I2C："+strings.Join(detail.I2C, " / "))
	fmt.Fprintln(stdout, "SPI："+strings.Join(detail.SPI, " / "))
	fmt.Fprintln(stdout, "定时器："+strings.Join(detail.Timers, " / "))
	fmt.Fprintln(stdout, "ADC："+strings.Join(detail.ADC, " / "))
	if len(detail.DefaultBus) > 0 {
		keys := make([]string, 0, len(detail.DefaultBus))
		for k := range detail.DefaultBus {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+detail.DefaultBus[k])
		}
		fmt.Fprintln(stdout, "默认总线："+strings.Join(parts, "，"))
	}
	if len(detail.DefaultPins) > 0 {
		keys := make([]string, 0, len(detail.DefaultPins))
		for k := range detail.DefaultPins {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+detail.DefaultPins[k])
		}
		fmt.Fprintln(stdout, "默认引脚："+strings.Join(parts, "，"))
	}
	return 0
}

func cliCardCatalog() []cliCardInfo {
	out := []cliCardInfo{
		{
			Kind: "params", Editor: "param-card", Title: "积木参数卡片", Subtitle: "属性面板 / 积木卡片",
			Description: "所有积木默认的卡片形态：按参数定义渲染输入框、下拉框、引脚/总线选择器和卡片摘要。无头可用 `tilemcu block <类型>` 读取参数、`update-block --param k=v` 修改。",
			Headless:    "参数定义、枚举值、默认值均可用 `tilemcu block <类型> --chip <芯片> --json` 获取。",
		},
	}
	for _, t := range []string{"oled.image", "oled.font_pixel"} {
		if def := BlockDefByType(t); def != nil {
			c := cliMakeBlockCard(def, nil, nil)
			c.Description = def.Description
			out = append(out, c)
		}
	}
	return out
}

func cliRunCards(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{"json": {name: "json"}, "j": {name: "json"}})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	cards := cliCardCatalog()
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"total": len(cards), "cards": cards})
		return 0
	}
	for _, c := range cards {
		fmt.Fprintf(stdout, "%s  [%s]  %s\n", c.Editor, c.Kind, c.Title)
		if c.EditorTitle != "" {
			fmt.Fprintln(stdout, "  编辑器："+c.EditorTitle)
		}
		if c.Description != "" {
			fmt.Fprintln(stdout, "  说明："+c.Description)
		}
		if c.Headless != "" {
			fmt.Fprintln(stdout, "  无头："+c.Headless)
		}
	}
	return 0
}

type cliTargetInfo struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

func cliTargetCatalog(chipName string) []cliTargetInfo {
	var p *Project
	if strings.TrimSpace(chipName) != "" {
		p = NewProject("preview", chipName)
	}
	out := make([]cliTargetInfo, 0, len(validTargetPlatforms))
	for _, t := range validTargetPlatforms {
		reason := exportTargetUnavailableReason(p, t)
		out = append(out, cliTargetInfo{ID: t, Label: ExportTargetLabel(t), Available: reason == "", Reason: reason})
	}
	return out
}

func cliRunTargets(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"chip": {name: "chip", value: true}, "json": {name: "json"}, "j": {name: "json"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	chipName := strings.TrimSpace(parsed.values["chip"])
	if chipName != "" && ChipByName(chipName) == nil {
		fmt.Fprintf(stderr, "错误：不支持的芯片 %q。\n", chipName)
		return 1
	}
	targets := cliTargetCatalog(chipName)
	if cliBoolFlag(parsed, "json") {
		cliWriteJSON(stdout, map[string]interface{}{"chip": chipName, "total": len(targets), "targets": targets})
		return 0
	}
	for _, t := range targets {
		status := "可用"
		if !t.Available {
			status = "不可用：" + t.Reason
		}
		fmt.Fprintf(stdout, "%-16s %-36s %s\n", t.ID, t.Label, status)
	}
	return 0
}

func cliRunManifest(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"chip": {name: "chip", value: true}, "out": {name: "out", value: true},
		"o": {name: "out", value: true}, "all-blocks": {name: "all-blocks"}, "all": {name: "all-blocks"},
	})
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 2
	}
	chipName := strings.TrimSpace(parsed.values["chip"])
	var chip *ChipSpec
	projChip := DefaultChipName
	if chipName != "" {
		chip = ChipByName(chipName)
		if chip == nil {
			fmt.Fprintf(stderr, "错误：不支持的芯片 %q。\n", chipName)
			return 1
		}
		projChip = chipName
	}
	p := NewProject("preview", projChip)
	r := p.Main()
	includeModel := cliBoolFlag(parsed, "all-blocks")
	defs := cliAllBlockDefs(includeModel)
	blocks := make([]*cliBlockInfo, 0, len(defs))
	for _, def := range defs {
		info, _, err := cliBuildBlockInfo(def, chip, p, r, nil)
		if err != nil {
			info = &cliBlockInfo{Type: def.Type, Name: def.Name, Category: def.Category}
		}
		blocks = append(blocks, info)
	}
	counts := map[string]int{
		"blocks": len(blocks), "coreBlocks": len(blockDefs),
		"components": len(componentDB), "modules": len(moduleDB),
		"parts": len(partsDB),
	}
	if includeModel {
		counts["modelBlocks"] = ModelBlockCount()
		counts["modelBlocksIncluded"] = 1
	} else {
		counts["modelBlocksIncluded"] = 0
	}
	comps := make([]cliComponentView, 0, len(componentDB))
	for _, c := range componentDB {
		comps = append(comps, cliComponentViewFor(c, false))
	}
	mods := make([]cliModuleView, 0, len(moduleDB))
	for _, m := range moduleDB {
		mods = append(mods, cliModuleViewFor(m, false))
	}
	briefItems, totalChips, _, _ := filterChipPicker("", chipPickerKindCurated, "", 0, 1000)
	curated := make([]cliChipListItem, 0, len(briefItems))
	for _, b := range briefItems {
		curated = append(curated, cliChipListItem{
			Name: b.Name, Vendor: b.Vendor, Core: b.Core, ClockMHz: b.ClockMHz,
			FlashKB: b.FlashKB, RAMKB: b.RAMKB, PinCount: b.PinCount, Curated: b.Curated, Popular: b.Popular,
		})
	}
	counts["curatedChips"] = totalChips
	counts["catalogChips"] = CatalogChipCount()
	doc := map[string]interface{}{
		"format": "tilemcu-agent-manifest", "version": 1,
		"chip":       chipName,
		"categories": blockCategories,
		"counts":     counts,
		"blocks":     blocks, "components": comps, "modules": mods,
		"cards": cliCardCatalog(), "targets": cliTargetCatalog(chipName),
		"curatedChips":        curated,
		"modelBlocksIncluded": includeModel,
		"chipNote":            "chips 字段只列精选芯片；完整目录用 `tilemcu chips <关键词> --json` 或 `tilemcu chip <型号> --json` 查询。",
		"modelBlockNote":      "型号专属积木数量很大（数万条），默认不放进 manifest；用 `tilemcu blocks 关键词 --all --json`、`tilemcu blocks --component <ID> --json` 或 `tilemcu component <ID> --json` 按需获取，或用 `tilemcu manifest --all-blocks` 导出全量。",
		"partNote":            "器件目录（28560+ 条）默认不展开进 manifest，避免文件过大；用 `tilemcu parts <关键词> --json`（支持 --domain/--category/--limit）检索，全量清单请用 `tilemcu manifest --all-blocks`。",
	}
	if includeModel {
		// Full export mode: keep the legacy searchable parts index too.
		allParts := ListParts()
		manifestParts := make([]cliPartManifestView, 0, len(allParts))
		for _, p := range allParts {
			manifestParts = append(manifestParts, cliPartManifestView{
				Name: p.Name, Domain: p.Domain, Category: p.Category, Subcategory: p.Subcategory,
				Vendor: p.Vendor, Package: p.Package, Interface: p.Interface, LCSC: p.LCSC,
				NeedsSDK: p.NeedsSDK, DriverDir: p.DriverDir,
			})
		}
		doc["parts"] = manifestParts
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	raw = append(raw, '\n')
	if out := strings.TrimSpace(parsed.values["out"]); out != "" {
		if err := cliWriteFileAtomic(out, raw); err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		fmt.Fprintf(stdout, "已写入 manifest：%s（%d 个积木 / %d 个元器件 / %d 个模块，%d bytes）\n", out, len(blocks), len(comps), len(mods), len(raw))
		return 0
	}
	_, _ = stdout.Write(raw)
	return 0
}
