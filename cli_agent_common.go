//go:build !js

package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Shared helpers for the headless, agent-oriented CLI commands. They operate on
// the same Project / BlockDef model as the GUI, so a project authored entirely
// through the CLI opens and edits identically in the desktop app.

type cliPortInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type cliParamInfo struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Kind        string   `json:"kind"`
	Default     string   `json:"default,omitempty"`
	Value       string   `json:"value,omitempty"`
	Options     []string `json:"options,omitempty"`
	Dynamic     string   `json:"dynamic,omitempty"`
	ModuleCat   string   `json:"moduleCat,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	Multiline   bool     `json:"multiline,omitempty"`
	Important   bool     `json:"important,omitempty"`
	Locked      bool     `json:"locked,omitempty"`
	Visible     bool     `json:"visible"`
}

type cliCardInfo struct {
	Kind        string `json:"kind"` // params | editor
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle,omitempty"`
	Summary     string `json:"summary,omitempty"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Accent      string `json:"accent,omitempty"`
	Editor      string `json:"editor,omitempty"`
	EditorTitle string `json:"editorTitle,omitempty"`
	OpensEditor bool   `json:"opensEditor,omitempty"`
	Headless    string `json:"headless,omitempty"`
}

type cliBlockInfo struct {
	Type         string         `json:"type"`
	Name         string         `json:"name"`
	Category     string         `json:"category"`
	Description  string         `json:"description,omitempty"`
	Hidden       bool           `json:"hidden,omitempty"`
	Accent       string         `json:"accent,omitempty"`
	Icon         string         `json:"icon,omitempty"`
	OpType       string         `json:"opType,omitempty"`
	ModelKind    string         `json:"modelKind,omitempty"`
	ModelName    string         `json:"modelName,omitempty"`
	ModelVendor  string         `json:"modelVendor,omitempty"`
	FamilyID     string         `json:"familyId,omitempty"`
	FamilyName   string         `json:"familyName,omitempty"`
	Interface    string         `json:"interface,omitempty"`
	Inputs       []cliPortInfo  `json:"inputs"`
	Outputs      []cliPortInfo  `json:"outputs"`
	InputCount   int            `json:"inputCount"`
	OutputCount  int            `json:"outputCount"`
	ParamCount   int            `json:"paramCount"`
	Params       []cliParamInfo `json:"params"`
	CodeTemplate string         `json:"codeTemplate,omitempty"`
	Card         cliCardInfo    `json:"card"`
}

func cliBuildBlockInfo(def *BlockDef, chip *ChipSpec, p *Project, r *Routine, overrides map[string]string) (*cliBlockInfo, *Block, error) {
	if def == nil {
		return nil, nil, fmt.Errorf("积木定义为空")
	}
	b := &Block{Type: def.Type, Label: def.Name, Params: map[string]string{}}
	cliSeedBlockDefaults(b, def, chip, p, r)
	if len(overrides) > 0 {
		if err := cliApplyParamMap(p, r, b, overrides, false); err != nil {
			return nil, nil, err
		}
		if r != nil {
			p.assignBlockAutomationEx(b, false)
		}
	}
	inputs := make([]cliPortInfo, 0, len(def.Inputs))
	for _, pt := range def.Inputs {
		inputs = append(inputs, cliPortInfo{ID: pt.ID, Name: pt.Name})
	}
	outputs := make([]cliPortInfo, 0, len(def.Outputs))
	for _, pt := range def.Outputs {
		outputs = append(outputs, cliPortInfo{ID: pt.ID, Name: pt.Name})
	}
	effective := cliVisibleParamsForBlock(b, p, r)
	params := cliParamInfosForBlock(p, r, b, def, chip, effective)
	card := cliMakeBlockCard(def, b, p)
	info := &cliBlockInfo{
		Type: def.Type, Name: def.Name, Category: def.Category, Description: def.Description,
		Hidden: def.Hidden, Accent: def.Accent, Icon: blockIconName(def),
		OpType: def.OpType, ModelKind: def.ModelKind, ModelName: def.ModelName,
		ModelVendor: def.ModelVendor, FamilyID: def.FamilyID, FamilyName: def.FamilyName,
		Interface: def.FamilyIface,
		Inputs:    inputs, Outputs: outputs,
		InputCount: len(inputs), OutputCount: len(outputs), ParamCount: len(params),
		Params: params, CodeTemplate: def.CodeTemplate, Card: card,
	}
	if info.Icon == "" {
		info.Icon = "code-line"
	}
	return info, b, nil
}

func cliParamInfosForBlock(p *Project, r *Routine, b *Block, def *BlockDef, chip *ChipSpec, effective []ParamDef) []cliParamInfo {
	if def == nil {
		def = &BlockDef{Type: b.Type, Name: b.Type}
	}
	if effective == nil {
		effective = cliVisibleParamsForBlock(b, p, r)
	}
	visibleKeys := map[string]bool{}
	for _, pd := range effective {
		visibleKeys[pd.Key] = true
	}
	paramOrder := []ParamDef{}
	seen := map[string]bool{}
	for _, pd := range def.Params {
		if !seen[pd.Key] {
			seen[pd.Key] = true
			paramOrder = append(paramOrder, pd)
		}
	}
	for _, pd := range effective {
		if !seen[pd.Key] {
			seen[pd.Key] = true
			paramOrder = append(paramOrder, pd)
		}
	}
	params := make([]cliParamInfo, 0, len(paramOrder))
	for _, pd := range paramOrder {
		val, ok := b.Params[pd.Key]
		if !ok || (val == "" && visibleKeys[pd.Key]) {
			val = pd.Default
		}
		info := cliParamInfo{
			Key: pd.Key, Label: pd.Label, Kind: pd.Kind,
			Default: pd.Default, Value: val,
			Dynamic: pd.Dynamic, ModuleCat: pd.ModuleCat,
			Placeholder: pd.Placeholder, Help: pd.Help,
			Multiline: pd.Multiline, Important: pd.Important, Locked: pd.Locked,
			Visible: visibleKeys[pd.Key],
		}
		if chip != nil || pd.Kind == "select" || pd.Kind == "component" || pd.Kind == "module" {
			info.Options = cliParamOptionsFor(pd, chip, p, r)
		}
		if len(info.Options) == 0 && chip != nil && pd.Key == "bus" {
			info.Options = cliInferredBusOptions(b, chip)
		}
		params = append(params, info)
	}
	return params
}

func cliBlockEditorMeta(t string) (id, title, headless string) {
	switch t {
	case "oled.image":
		return "oled-image-editor", "OLED 图片编辑器卡片",
			"无需打开 GUI：用 update-block --param src=<图片base64> 并设置 width/height/fit/threshold/dither/invert/bg 后自动重新取模；也可直接设置 data=<1-bit 十六进制点阵>。"
	case "oled.font_pixel":
		return "pixel-art-editor", "OLED 像素画板卡片",
			"无需打开 GUI：用 update-block --param char=★ --param size=16x16 --param data=<1-bit 十六进制点阵> 写入自定义字模。"
	}
	return "", "", ""
}

func cliMakeBlockCard(def *BlockDef, b *Block, p *Project) cliCardInfo {
	if def == nil {
		return cliCardInfo{}
	}
	icon := blockIconName(def)
	if icon == "" {
		icon = "code-line"
	}
	card := cliCardInfo{
		Kind: "params", Editor: "param-card", EditorTitle: "积木参数卡片",
		Title: def.Name, Subtitle: def.Category,
		Description: blockDescription(def), Category: def.Category,
		Icon: icon, Accent: def.Accent,
	}
	if p != nil && b != nil {
		card.Summary = BlockSummary(b, p)
	}
	if id, title, headless := cliBlockEditorMeta(def.Type); id != "" {
		card.Kind = "editor"
		card.Editor = id
		card.EditorTitle = title
		card.OpensEditor = true
		card.Headless = headless
	}
	return card
}

func cliAllBlockDefs(includeModel bool) []*BlockDef {
	out := make([]*BlockDef, 0, len(blockDefs))
	seen := map[string]bool{}
	for _, d := range blockDefs {
		if d == nil || seen[d.Type] {
			continue
		}
		seen[d.Type] = true
		out = append(out, d)
	}
	if includeModel {
		for _, d := range ModelBlockDefs() {
			if d == nil || seen[d.Type] {
				continue
			}
			seen[d.Type] = true
			out = append(out, d)
		}
	}
	return out
}

func cliVisibleParamsForBlock(b *Block, p *Project, r *Routine) []ParamDef {
	if b == nil {
		return nil
	}
	tmp := p
	if tmp == nil {
		tmp = NewProject("preview", DefaultChipName)
	}
	rID := ""
	if r != nil {
		rID = r.ID
	}
	a := &App{proj: tmp, curRoutineID: rID}
	return a.visibleParams(b)
}

func cliParamOptionsFor(pd ParamDef, chip *ChipSpec, p *Project, r *Routine) []string {
	switch pd.Kind {
	case "routine":
		out := []string{}
		if p != nil {
			for _, rt := range p.Routines {
				if rt == nil {
					continue
				}
				if r != nil && rt.ID == r.ID {
					continue
				}
				out = append(out, rt.ID)
			}
		}
		return out
	case "module":
		if pd.ModuleCat == "" || pd.ModuleCat == "all" {
			return AllModuleNames()
		}
		return ModuleNamesForCategory(pd.ModuleCat)
	case "component":
		out := make([]string, 0, len(componentDB))
		for _, c := range componentDB {
			out = append(out, c.ID)
		}
		return out
	case "pin":
		if chip != nil {
			return append([]string(nil), chip.Pins...)
		}
		return nil
	}
	if pd.Dynamic != "" && chip != nil {
		switch pd.Dynamic {
		case "uart":
			return append([]string(nil), chip.UART...)
		case "i2c":
			return append([]string(nil), chip.I2C...)
		case "spi":
			return append([]string(nil), chip.SPI...)
		case "timer":
			return append([]string(nil), chip.Timers...)
		case "adc":
			return append([]string(nil), chip.ADC...)
		}
	}
	if len(pd.Options) > 0 {
		return append([]string(nil), pd.Options...)
	}
	return nil
}

func cliBusOptionsForIfaceText(ifaceText string, chip *ChipSpec) []string {
	if chip == nil {
		return nil
	}
	up := strings.ToUpper(ifaceText)
	out := []string{}
	seen := map[string]bool{}
	add := func(vals ...string) {
		for _, v := range vals {
			if v == "" || seen[v] {
				continue
			}
			seen[v] = true
			out = append(out, v)
		}
	}
	matched := false
	if strings.Contains(up, "I2C") {
		matched = true
		add(chip.I2C...)
	}
	if strings.Contains(up, "SPI") {
		matched = true
		add(chip.SPI...)
	}
	if strings.Contains(up, "UART") || strings.Contains(up, "RS485") || strings.Contains(up, "AT") || strings.Contains(up, "串口") {
		matched = true
		add(chip.UART...)
	}
	if strings.Contains(up, "PWM") || strings.Contains(up, "TIM") {
		matched = true
		add(chip.Timers...)
	}
	if strings.Contains(up, "ADC") {
		matched = true
		add(chip.ADC...)
	}
	if strings.Contains(up, "GPIO") {
		matched = true
		add("GPIO")
	}
	if !matched {
		add(chip.UART...)
		add(chip.I2C...)
		add(chip.SPI...)
		add(chip.Timers...)
		add(chip.ADC...)
		add("GPIO")
	}
	return out
}

func cliInferredBusOptions(b *Block, chip *ChipSpec) []string {
	if b == nil || chip == nil {
		return nil
	}
	switch b.Type {
	case "component.init":
		if c := ComponentByID(ComponentIDFromChoice(b.Params["component"])); c != nil {
			return cliBusOptionsForIfaceText(c.Interface, chip)
		}
	default:
		if m := ModuleByName(b.Params["module"]); m != nil {
			return cliBusOptionsForIfaceText(m.Interface, chip)
		}
		if strings.HasPrefix(b.Type, "oled.") {
			iface := b.Params["interface"]
			if iface == "" {
				iface = "I2C"
			}
			return cliBusOptionsForIfaceText(iface, chip)
		}
	}
	return cliBusOptionsForIfaceText("", chip)
}

func cliOptionContains(options []string, value string) bool {
	for _, o := range options {
		if o == value {
			return true
		}
	}
	return false
}

func cliOptionContainsFold(options []string, value string) bool {
	for _, o := range options {
		if strings.EqualFold(o, value) {
			return true
		}
	}
	return false
}

func cliChipBusDefault(chip *ChipSpec, kind, fallback string) string {
	if chip == nil {
		return fallback
	}
	if chip.DefaultBus != nil {
		if v := strings.TrimSpace(chip.DefaultBus["instance."+strings.ToLower(kind)]); v != "" {
			return v
		}
	}
	switch strings.ToLower(kind) {
	case "uart":
		if len(chip.UART) > 0 {
			return chip.UART[0]
		}
	case "i2c":
		if len(chip.I2C) > 0 {
			return chip.I2C[0]
		}
	case "spi":
		if len(chip.SPI) > 0 {
			return chip.SPI[0]
		}
	case "timer":
		if len(chip.Timers) > 0 {
			return chip.Timers[0]
		}
	case "adc":
		if len(chip.ADC) > 0 {
			return chip.ADC[0]
		}
	}
	return fallback
}

func cliChipPinDefault(chip *ChipSpec, key string) string {
	if chip == nil {
		return ""
	}
	if p := chip.DefaultPinFor(key); p != "" {
		return p
	}
	if p := chip.DefaultPinFor("pin"); p != "" {
		return p
	}
	if len(chip.Pins) > 0 {
		return chip.Pins[0]
	}
	return ""
}

func cliApplyComponentInitDefaultsChip(b *Block, cid string, chip *ChipSpec) bool {
	c := ComponentByID(cid)
	if b == nil || c == nil {
		return false
	}
	applyComponentInitDefaults(b, c.ID)
	b.Params["component"] = c.ID
	iface := componentPrimaryInterface(*c)
	busKey, busKind := "", ""
	switch iface {
	case "I2C":
		busKey, busKind = "bus", "i2c"
		scl := firstNonEmpty(b.Params["scl"], firstNonEmpty(c.DefaultPin, "PB6"))
		sda := firstNonEmpty(b.Params["sda"], firstNonEmpty(c.DefaultPin2, "PB7"))
		b.Params["scl"], b.Params["sda"] = scl, sda
		b.Params["pin"] = "-"
	case "UART":
		busKey, busKind = "bus", "uart"
		tx := firstNonEmpty(b.Params["tx"], firstNonEmpty(c.DefaultPin, "PA2"))
		rx := firstNonEmpty(b.Params["rx"], firstNonEmpty(c.DefaultPin2, "PA3"))
		b.Params["tx"], b.Params["rx"] = tx, rx
		b.Params["pin"] = "-"
	case "SPI":
		busKey, busKind = "bus", "spi"
		b.Params["pin"] = firstNonEmpty(b.Params["pin"], c.DefaultPin)
	case "PWM":
		busKey, busKind = "bus", "timer"
	case "ADC":
		busKey, busKind = "bus", "adc"
	case "GPIO":
		busKey, busKind = "bus", ""
	}
	if busKey != "" {
		cur := strings.TrimSpace(b.Params[busKey])
		if chip != nil && busKind != "" {
			var options []string
			switch busKind {
			case "i2c":
				options = chip.I2C
			case "uart":
				options = chip.UART
			case "spi":
				options = chip.SPI
			case "timer":
				options = chip.Timers
			case "adc":
				options = chip.ADC
			}
			if len(options) > 0 && !cliOptionContains(options, cur) {
				b.Params[busKey] = cliChipBusDefault(chip, busKind, cur)
			}
		} else if strings.TrimSpace(cur) == "" {
			b.Params[busKey] = firstNonEmpty(c.DefaultBus, "GPIO")
		}
	}
	if chip != nil {
		for _, key := range []string{"pin", "pin2", "pin3", "tx", "rx", "scl", "sda"} {
			val := strings.TrimSpace(b.Params[key])
			if val == "" || val == "-" {
				continue
			}
			if !chip.HasPin(val) {
				if alt := cliChipPinDefault(chip, key); alt != "" {
					b.Params[key] = alt
				}
			}
		}
	}
	return true
}

func cliSeedBlockDefaults(b *Block, def *BlockDef, chip *ChipSpec, p *Project, r *Routine) {
	if b == nil || def == nil {
		return
	}
	if b.Params == nil {
		b.Params = map[string]string{}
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
		}
	}
	for _, pd := range def.Params {
		if pd.Key == "" {
			continue
		}
		if _, exists := b.Params[pd.Key]; !exists && pd.Default != "" {
			b.Params[pd.Key] = pd.Default
		}
	}
	if b.Type == "component.init" {
		cid := ComponentIDFromChoice(b.Params["component"])
		if cid == "" {
			cid = ComponentIDFromChoice("dht")
		}
		if cid != "" {
			cliApplyComponentInitDefaultsChip(b, cid, chip)
		}
	}
	// Coerce default pin / dynamic-bus values to something valid on this chip.
	if chip == nil {
		return
	}
	for _, pd := range cliVisibleParamsForBlock(b, p, r) {
		val := strings.TrimSpace(b.Params[pd.Key])
		if val == "" {
			continue
		}
		switch pd.Kind {
		case "pin":
			if val == "-" || chip.HasPin(val) {
				continue
			}
			if alt := cliChipPinDefault(chip, pd.Key); alt != "" {
				b.Params[pd.Key] = alt
			}
		case "select":
			if pd.Dynamic == "" {
				continue
			}
			opts := cliParamOptionsFor(pd, chip, p, r)
			if len(opts) == 0 || cliOptionContains(opts, val) {
				continue
			}
			next := pd.Default
			if next == "" || !cliOptionContains(opts, next) {
				next = opts[0]
			}
			b.Params[pd.Key] = next
		}
	}
}

func cliFindParamDef(b *Block, def *BlockDef, p *Project, r *Routine, key string) (ParamDef, bool, bool) {
	if b == nil || def == nil {
		return ParamDef{}, false, false
	}
	visible := cliVisibleParamsForBlock(b, p, r)
	for _, pd := range visible {
		if pd.Key == key {
			return pd, true, true
		}
	}
	for _, pd := range def.Params {
		if pd.Key == key {
			return pd, true, false
		}
	}
	return ParamDef{}, false, false
}

func cliApplyParamToBlock(p *Project, r *Routine, b *Block, key, raw string) error {
	if b == nil {
		return fmt.Errorf("积木为空")
	}
	def := BlockDefByType(b.Type)
	if def == nil {
		return fmt.Errorf("未知积木类型：%s", b.Type)
	}
	pd, ok, visible := cliFindParamDef(b, def, p, r, key)
	if !ok {
		keys := []string{}
		for _, vp := range cliVisibleParamsForBlock(b, p, r) {
			keys = append(keys, vp.Key)
		}
		return fmt.Errorf("积木 %s 没有可设置的参数 %q（可用参数：%s）", b.Type, key, strings.Join(keys, "、"))
	}
	if !visible && !pd.Locked {
		return fmt.Errorf("积木 %s 当前配置下不显示参数 %q", b.Type, key)
	}
	if pd.Locked {
		cur := b.Params[pd.Key]
		if cur != "" && raw != cur {
			return fmt.Errorf("参数 %s 由型号锁定为 %q，不能修改为 %q", pd.Key, cur, raw)
		}
		return nil
	}
	var chip *ChipSpec
	if p != nil {
		chip = ChipByName(p.Chip)
	}
	val := raw
	if b.Params == nil {
		b.Params = map[string]string{}
	}
	switch pd.Kind {
	case "component":
		id := ComponentIDFromChoice(raw)
		if id == "" {
			return fmt.Errorf("未知元器件 %q；可用 components 命令查看 ID", raw)
		}
		prev := b.Params[pd.Key]
		if !strings.EqualFold(prev, id) && b.Type == "component.init" {
			cliApplyComponentInitDefaultsChip(b, id, chip)
		}
		b.Params[pd.Key] = id
		if r != nil {
			p.assignBlockAutomationEx(b, false)
		}
		return nil
	case "module":
		m := ModuleByName(raw)
		if m == nil {
			return fmt.Errorf("未知模块型号 %q；可用 modules 命令搜索", raw)
		}
		val = m.Name
	case "routine":
		val = strings.TrimSpace(raw)
		if val != "" {
			var target *Routine
			for _, rt := range p.Routines {
				if rt != nil && (strings.EqualFold(rt.ID, val) || strings.EqualFold(rt.Name, val)) {
					target = rt
					break
				}
			}
			if target == nil {
				return fmt.Errorf("未知子程序 %q", raw)
			}
			if r != nil && target.ID == r.ID {
				return fmt.Errorf("子程序 %q 不能调用自己", target.Name)
			}
			val = target.ID
		}
	case "pin":
		val = strings.TrimSpace(raw)
		if val != "" && val != "-" && chip != nil && !chip.HasPin(val) {
			alt := cliChipPinDefault(chip, pd.Key)
			return fmt.Errorf("引脚 %q 不属于芯片 %s（可用示例：%s）", val, chip.Name, alt)
		}
	case "select":
		opts := cliParamOptionsFor(pd, chip, p, r)
		if len(opts) > 0 && !cliOptionContains(opts, val) && !cliOptionContainsFold(opts, val) {
			show := opts
			if len(show) > 16 {
				show = show[:16]
			}
			return fmt.Errorf("参数 %s 的值 %q 无效（可选：%s）", pd.Key, raw, strings.Join(show, " / "))
		}
		for _, o := range opts {
			if strings.EqualFold(o, val) {
				val = o
				break
			}
		}
	case "number":
		if strings.TrimSpace(val) != "" {
			if _, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err != nil {
				return fmt.Errorf("参数 %s 需要数字，收到 %q", pd.Key, raw)
			}
		}
	case "checkbox":
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "1", "true", "yes", "on", "是", "开", "启用":
			val = "1"
		case "0", "false", "no", "off", "否", "关", "禁用", "":
			val = "0"
		default:
			return fmt.Errorf("参数 %s 是勾选项，需要 true/false（或 1/0），收到 %q", pd.Key, raw)
		}
	case "text":
		if pd.Key == "bus" && chip != nil && strings.TrimSpace(val) != "" {
			opts := cliInferredBusOptions(b, chip)
			if len(opts) > 0 && !cliOptionContains(opts, val) && !cliOptionContainsFold(opts, val) {
				show := opts
				if len(show) > 16 {
					show = show[:16]
				}
				return fmt.Errorf("总线 %q 不属于芯片 %s 的可用资源（可选：%s）", val, chip.Name, strings.Join(show, " / "))
			}
			for _, o := range opts {
				if strings.EqualFold(o, val) {
					val = o
					break
				}
			}
		}
	}
	b.Params[pd.Key] = val
	if b.Type == "component.init" && pd.Key == "bus" {
		if c := ComponentByID(ComponentIDFromChoice(b.Params["component"])); c != nil {
			switch componentPrimaryInterface(*c) {
			case "UART":
				tx, rx := uartPinsForBus(val)
				if chip != nil {
					if !chip.HasPin(tx) {
						tx = cliChipPinDefault(chip, "tx")
					}
					if !chip.HasPin(rx) {
						rx = cliChipPinDefault(chip, "rx")
					}
				}
				b.Params["tx"], b.Params["rx"] = tx, rx
			case "I2C":
				scl, sda := "PB6", "PB7"
				if strings.Contains(strings.ToUpper(val), "I2C2") {
					scl, sda = "PB10", "PB11"
				}
				if chip != nil {
					if !chip.HasPin(scl) {
						scl = cliChipPinDefault(chip, "scl")
					}
					if !chip.HasPin(sda) {
						sda = cliChipPinDefault(chip, "sda")
					}
				}
				b.Params["scl"], b.Params["sda"] = scl, sda
			}
		}
	}
	if b.Type == "oled.image" && pd.Key != "instance" && pd.Key != "symbol" {
		RefreshOLEDImageBlock(b)
	}
	if r != nil {
		p.assignBlockAutomationEx(b, false)
	}
	return nil
}

func cliApplyParamMap(p *Project, r *Routine, b *Block, params map[string]string, unsetMissing bool) error {
	if len(params) == 0 {
		return nil
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	// Apply model/component/bus selectors first: they determine which dynamic
	// parameters (tx/rx vs scl/sda, SPI vs UART, etc.) are visible afterwards.
	priority := map[string]int{"component": 0, "module": 1, "model": 2, "interface": 3, "bus": 4}
	sort.SliceStable(keys, func(i, j int) bool {
		pi, iok := priority[keys[i]]
		pj, jok := priority[keys[j]]
		if iok || jok {
			if !iok {
				pi = 50
			}
			if !jok {
				pj = 50
			}
			if pi != pj {
				return pi < pj
			}
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		if err := cliApplyParamToBlock(p, r, b, k, params[k]); err != nil {
			return err
		}
	}
	return nil
}

func cliResolveRoutine(p *Project, query string) (*Routine, error) {
	if p == nil || len(p.Routines) == 0 {
		return nil, fmt.Errorf("工程没有任何画布")
	}
	q := strings.TrimSpace(query)
	if q == "" || strings.EqualFold(q, "main") {
		if r := p.Main(); r != nil {
			return r, nil
		}
		return p.Routines[0], nil
	}
	for _, r := range p.Routines {
		if r != nil && (strings.EqualFold(r.ID, q) || strings.EqualFold(r.Name, q)) {
			return r, nil
		}
	}
	ids := make([]string, 0, len(p.Routines))
	for _, r := range p.Routines {
		if r != nil {
			ids = append(ids, r.ID)
		}
	}
	return nil, fmt.Errorf("找不到画布 %q（可用画布：%s）", query, strings.Join(ids, "、"))
}

func cliResolveBlock(p *Project, id, routineQuery string) (*Routine, *Block, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil, fmt.Errorf("缺少积木 ID")
	}
	if strings.TrimSpace(routineQuery) != "" {
		r, err := cliResolveRoutine(p, routineQuery)
		if err != nil {
			return nil, nil, err
		}
		b := r.BlockByID(id)
		if b == nil {
			return nil, nil, fmt.Errorf("画布 %s 中没有积木 %q", r.ID, id)
		}
		return r, b, nil
	}
	r, b, _ := p.FindBlock(id)
	if b == nil {
		return nil, nil, fmt.Errorf("工程中没有积木 %q", id)
	}
	return r, b, nil
}

func cliParseParamPairs(items []string) (map[string]string, error) {
	out := map[string]string{}
	for _, item := range items {
		k, v, ok := strings.Cut(item, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, fmt.Errorf("参数格式应为 key=value，收到 %q", item)
		}
		out[k] = v
	}
	return out, nil
}

func cliSplitEndpoint(spec, defaultPort string) (string, string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", "", fmt.Errorf("端点为空")
	}
	if i := strings.Index(spec, ":"); i >= 0 {
		id := strings.TrimSpace(spec[:i])
		port := strings.TrimSpace(spec[i+1:])
		if id == "" || port == "" {
			return "", "", fmt.Errorf("端点格式应为 积木ID:端口ID，收到 %q", spec)
		}
		return id, port, nil
	}
	return spec, defaultPort, nil
}

type cliValidationReport struct {
	OK           bool       `json:"ok"`
	ErrorCount   int        `json:"errorCount"`
	WarningCount int        `json:"warningCount"`
	Issues       []cliIssue `json:"issues"`
}

func cliValidateReportFor(p *Project) cliValidationReport {
	rep := cliValidationReport{OK: true, Issues: []cliIssue{}}
	for _, is := range ValidateProject(p) {
		sev := strings.ToLower(strings.TrimSpace(is.Severity))
		if sev == "" {
			sev = "warn"
		}
		switch sev {
		case "error":
			rep.ErrorCount++
			rep.OK = false
		case "warn", "warning":
			rep.WarningCount++
		}
		rep.Issues = append(rep.Issues, cliIssue{Severity: sev, Message: is.Message})
	}
	return rep
}

func cliSaveEditedProject(p *Project, srcPath, outPath string, strict bool) (string, cliValidationReport, error) {
	rep := cliValidateReportFor(p)
	if strict && rep.ErrorCount > 0 {
		return "", rep, fmt.Errorf("工程校验有 %d 个错误，未保存（可去掉 --strict 强制保存或先修复引脚/调用问题）", rep.ErrorCount)
	}
	dest := strings.TrimSpace(outPath)
	if dest == "" {
		dest = srcPath
	}
	dest = EnsureTileMCUExtension(dest)
	if abs, err := filepath.Abs(dest); err == nil {
		dest = abs
	}
	snapshot, _, err := SaveProjectFile(dest, p)
	if err != nil {
		return "", rep, err
	}
	_ = snapshot
	return dest, rep, nil
}
