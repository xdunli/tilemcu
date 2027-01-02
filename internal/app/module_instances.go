package app

import (
	"strconv"
	"strings"
)

// genCtx keeps a per-generation instance resolution table. Blocks are mutated
// only on the generator's deep-copied project.
//
// The same mechanism covers:
//   - every wireless module (SPI LoRa uses the shared tilemcu_lora_multi
//     driver; other modules still bind an explicit instance for result-var
//     disambiguation and pin diagnostics);
//   - every sensor / actuator / display / storage component, where each
//     instance gets its own C context slot (pin / CS / bus / address + state)
//     and its own result variable.
func (g *genCtx) prepareLoRaInstances() {
	if g.blockInstances == nil {
		g.blockInstances = map[string]string{}
	}
	if g.modelDefaultInstance == nil {
		g.modelDefaultInstance = map[string]string{}
	}
	if g.componentDefaultInstance == nil {
		g.componentDefaultInstance = map[string]string{}
	}
	if g.componentModelDefault == nil {
		g.componentModelDefault = map[string]string{}
	}
	if g.componentSlots == nil {
		g.componentSlots = map[string]int{}
	}
	if g.oledSlots == nil {
		g.oledSlots = map[string]int{}
	}
	if g.componentInitCount == nil {
		g.componentInitCount = map[string]int{}
	}
	if g.moduleInitCount == nil {
		g.moduleInitCount = map[string]int{}
	}
	initUsed := map[string]bool{}

	// Pass 1a: assign unique instance names to module.init blocks.
	for _, r := range g.proj.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) != "module.init" {
				continue
			}
			m := ModuleByName(b.Params["module"])
			if m == nil {
				continue
			}
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				inst = moduleSlugInstance(m)
			}
			inst = uniqueIdentSuffix(inst, initUsed)
			b.Params["instance"] = inst
			g.blockInstances[b.ID] = inst
			if g.modelDefaultInstance[m.Name] == "" {
				g.modelDefaultInstance[m.Name] = inst
			}
			g.moduleInitCount[m.Name]++
			g.totalModuleInits++
			if isSPILoRaModule(m) {
				dup := false
				for _, existing := range g.loraInstances {
					if existing == inst {
						dup = true
						break
					}
				}
				if !dup {
					g.loraInstances = append(g.loraInstances, inst)
				}
			}
		}
	}

	// Pass 1b: assign unique instance names + C context slots to component.init
	// and dedicated OLED init blocks.
	for _, r := range g.proj.Routines {
		for _, b := range r.Blocks {
			base := blockBaseType(b.Type)
			if !isComponentInitBlockType(base) {
				continue
			}
			cid, model := blockComponentIdentity(b)
			c := ComponentByID(cid)
			if c == nil {
				continue
			}
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				if isDedicatedOLEDBlockType(base) {
					inst = "oled"
				} else {
					inst = componentSlugInstance(c, model)
				}
			}
			inst = uniqueIdentSuffix(inst, initUsed)
			b.Params["instance"] = inst
			g.blockInstances[b.ID] = inst
			g.totalComponentInits++
			g.componentInitCount[c.ID]++
			if g.componentDefaultInstance[c.ID] == "" {
				g.componentDefaultInstance[c.ID] = inst
			}
			modelKey := componentModelKey(c.ID, model)
			if g.componentModelDefault[modelKey] == "" {
				g.componentModelDefault[modelKey] = inst
			}
			g.ensureComponentSlot(inst)
			if c.ID == "oled" {
				g.ensureOLEDSlot(inst)
			}
		}
	}

	// Pass 2a: bind every other module block to an instance.
	for _, r := range g.proj.Routines {
		for _, b := range r.Blocks {
			base := blockBaseType(b.Type)
			if !isModuleInstanceBlockType(base) || base == "module.init" {
				continue
			}
			m := ModuleByName(b.Params["module"])
			if m == nil {
				continue
			}
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				inst = g.modelDefaultInstance[m.Name]
				if inst == "" {
					inst = moduleSlugInstance(m)
				}
				b.Params["instance"] = inst
			}
			g.blockInstances[b.ID] = inst
		}
	}

	// Pass 2b: bind every other component block to an instance and slot.
	initInstancesByFamily := map[string]map[string]bool{}
	for _, r := range g.proj.Routines {
		for _, b := range r.Blocks {
			if !isComponentInitBlockType(blockBaseType(b.Type)) {
				continue
			}
			cid, _ := blockComponentIdentity(b)
			inst := g.blockInstances[b.ID]
			if cid != "" && inst != "" {
				if initInstancesByFamily[cid] == nil {
					initInstancesByFamily[cid] = map[string]bool{}
				}
				initInstancesByFamily[cid][inst] = true
			}
		}
	}
	for _, r := range g.proj.Routines {
		for _, b := range r.Blocks {
			base := blockBaseType(b.Type)
			if !isComponentInstanceBlockType(base) || isComponentInitBlockType(base) {
				continue
			}
			cid, model := blockComponentIdentity(b)
			c := ComponentByID(cid)
			if c == nil {
				continue
			}
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				inst = g.componentModelDefault[componentModelKey(c.ID, model)]
				if inst == "" {
					inst = g.componentDefaultInstance[c.ID]
				}
				if inst == "" {
					inst = componentSlugInstance(c, model)
				}
			}
			// A family with only one initialized instance must never create an
			// empty second slot because a read/write block kept a stale default
			// instance (e.g. oled.show m<hash> vs oled.init ssd1306).
			if set := initInstancesByFamily[cid]; len(set) == 1 && !set[inst] {
				for only := range set {
					inst = only
				}
			}
			b.Params["instance"] = inst
			g.blockInstances[b.ID] = inst
			g.ensureComponentSlot(inst)
			if c.ID == "oled" {
				g.ensureOLEDSlot(inst)
			}
		}
	}

	g.usesLoRaMulti = false
	for model, count := range g.moduleInitCount {
		if count >= 2 {
			if m := ModuleByName(model); isSPILoRaModule(m) {
				g.usesLoRaMulti = true
				break
			}
		}
	}

	// Pass 3: keep result variables of repeated/default blocks distinct, while
	// preserving variables that the user explicitly predeclared in the project
	// variable table (those are intentionally shared across blocks).
	usedVars := map[string]bool{}
	for _, r := range g.proj.Routines {
		for _, b := range r.Blocks {
			base := blockBaseType(b.Type)
			keys := blockResultVarKeys(base)
			if len(keys) == 0 {
				continue
			}
			m := ModuleByName(b.Params["module"])
			inst := g.blockInstances[b.ID]
			if inst == "" {
				inst = sanitizeInstanceName(b.Params["instance"])
			}
			for _, key := range keys {
				def := resultVarDefault(base, key)
				if def == "" {
					continue
				}
				cur := strings.TrimSpace(b.Params[key])
				isDefault := cur == "" || cur == def
				predeclared := g.proj.isPredeclaredVar(cur)
				if isDefault {
					cur = def
					if g.multiSuffixForBlock(b, base, m, inst) && inst != "" {
						cur = def + "_" + inst
					}
				}
				baseName := cVarName(cur)
				cand := baseName
				if usedVars[cand] && !(predeclared && !isDefault) {
					for i := 2; i < 10000; i++ {
						n := baseName + "_" + strconv.Itoa(i)
						if !usedVars[n] {
							cand = n
							break
						}
					}
				}
				b.Params[key] = cand
				usedVars[cand] = true
			}
		}
	}
}

func (g *genCtx) ensureComponentSlot(inst string) int {
	if inst == "" {
		inst = "component"
	}
	if g.componentSlots == nil {
		g.componentSlots = map[string]int{}
	}
	if slot, ok := g.componentSlots[inst]; ok {
		return slot
	}
	slot := len(g.componentSlots)
	g.componentSlots[inst] = slot
	return slot
}

func (g *genCtx) componentSlotFor(b *Block) int {
	inst := ""
	if b != nil {
		inst = g.blockInstances[b.ID]
		if inst == "" {
			inst = sanitizeInstanceName(b.Params["instance"])
		}
	}
	if inst == "" {
		inst = "component"
	}
	return g.ensureComponentSlot(inst)
}

// ensureOLEDSlot assigns an OLED-local slot so the framebuffer array only
// grows with the number of OLED instances, independent of other components.
func (g *genCtx) ensureOLEDSlot(inst string) int {
	if inst == "" {
		inst = "oled"
	}
	if g.oledSlots == nil {
		g.oledSlots = map[string]int{}
	}
	if slot, ok := g.oledSlots[inst]; ok {
		return slot
	}
	slot := len(g.oledSlots)
	g.oledSlots[inst] = slot
	return slot
}

func (g *genCtx) oledSlotFor(b *Block) int {
	inst := ""
	if b != nil {
		inst = g.blockInstances[b.ID]
		if inst == "" {
			inst = sanitizeInstanceName(b.Params["instance"])
		}
	}
	if inst == "" {
		inst = "oled"
	}
	return g.ensureOLEDSlot(inst)
}

func (g *genCtx) oledSlotCount() int {
	if len(g.oledSlots) < 1 {
		return 1
	}
	return len(g.oledSlots)
}

func (g *genCtx) multiSuffixForBlock(b *Block, base string, m *ModuleSpec, inst string) bool {
	if isComponentInstanceBlockType(base) {
		cid, _ := blockComponentIdentity(b)
		return cid != "" && g.componentInitCount[cid] >= 2
	}
	if isModuleInstanceBlockType(base) {
		if m != nil && isSPILoRaModule(m) {
			return g.moduleInitCount[m.Name] >= 2
		}
		return g.totalModuleInits >= 2
	}
	return false
}

func (g *genCtx) useMultiLoRa(m *ModuleSpec) bool {
	if !isSPILoRaModule(m) {
		return false
	}
	return g.moduleInitCount[m.Name] >= 2
}

func (g *genCtx) loraInstanceFor(b *Block, m *ModuleSpec) string {
	if b != nil {
		if inst := g.blockInstances[b.ID]; inst != "" {
			return inst
		}
		if inst := sanitizeInstanceName(b.Params["instance"]); inst != "" {
			return inst
		}
	}
	if m != nil {
		if inst := g.modelDefaultInstance[m.Name]; inst != "" {
			return inst
		}
		return moduleSlugInstance(m)
	}
	return "module"
}

func blockComponentIdentity(b *Block) (string, string) {
	if b == nil {
		return "", ""
	}
	cid := ComponentIDFromChoice(b.Params["component"])
	model := strings.TrimSpace(b.Params["model"])
	if def := BlockDefByType(b.Type); def != nil && def.ModelKind == "component" {
		if cid == "" && def.FamilyID != "" {
			cid = def.FamilyID
		}
		if model == "" && def.ModelName != "" {
			model = def.ModelName
		}
	}
	if cid == "" && isDedicatedOLEDBlockType(blockBaseType(b.Type)) {
		cid = "oled"
		// Native OLED blocks share the "oled" family instance. Their legacy
		// model parameter defaults to "通用"; treating that as a model slug made
		// oled.show default to m<hash> instead of matching oled.init's slot.
		if model == "通用" {
			model = ""
		}
		if model == "" && blockBaseType(b.Type) == "oled.init" {
			model = firstNonEmpty(b.Params["driver"], "SSD1306")
		}
	}
	if cid == "" && model != "" {
		// Some imported/AI projects store only a concrete model name.
		for _, c := range componentDB {
			for _, m := range componentModelList(c) {
				if strings.EqualFold(m, model) {
					cid = c.ID
					break
				}
			}
			if cid != "" {
				break
			}
		}
	}
	return cid, model
}

func componentModelKey(cid, model string) string {
	return strings.ToLower(strings.TrimSpace(cid)) + "|" + strings.ToLower(strings.TrimSpace(model))
}

func componentSlugInstance(c *ComponentSpec, model string) string {
	if c == nil {
		return "component"
	}
	slug := ""
	if strings.TrimSpace(model) != "" {
		slug = asciiModelSlug(model)
	}
	if slug == "" {
		slug = asciiModelSlug(c.ID)
	}
	slug = sanitizeInstanceName(slug)
	if slug == "" {
		slug = "component"
	}
	return slug
}

// isSPILoRaModule reports SPI LoRa modules backed by the shared multi-instance
// tilemcu_lora_multi driver.
func isSPILoRaModule(m *ModuleSpec) bool {
	return m != nil && m.Interface == "SPI" && m.Category == "lora"
}

func isModuleInstanceBlockType(typ string) bool {
	typ = blockBaseType(typ)
	if strings.HasPrefix(typ, "module.") || strings.HasPrefix(typ, "lora.") || strings.HasPrefix(typ, "lorawan.") || strings.HasPrefix(typ, "gateway.") {
		return true
	}
	return typ == "uwb.range"
}

func isDedicatedOLEDBlockType(typ string) bool {
	typ = blockBaseType(typ)
	return typ == "oled.init" || typ == "oled.clear" || typ == "oled.invert" || typ == "oled.show" || typ == "oled.image"
}

func isComponentInitBlockType(typ string) bool {
	typ = blockBaseType(typ)
	return typ == "component.init" || typ == "oled.init"
}

func isComponentInstanceBlockType(typ string) bool {
	typ = blockBaseType(typ)
	switch typ {
	case "component.init", "component.read", "component.write", "component.on_irq",
		"component.sleep", "component.deep_sleep", "component.wake",
		"oled.init", "oled.clear", "oled.invert", "oled.show", "oled.image":
		return true
	}
	return false
}

func isAnyInstanceBlockType(typ string) bool {
	return isModuleInstanceBlockType(typ) || isComponentInstanceBlockType(typ)
}

func moduleSlugInstance(m *ModuleSpec) string {
	if m == nil {
		return "module"
	}
	s := strings.ToLower(ModulePrefix(*m))
	s = strings.TrimPrefix(s, "tilemcu_")
	var b strings.Builder
	for i, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9' && i > 0) || r == '_' {
			b.WriteRune(r)
		} else if r >= '0' && r <= '9' {
			b.WriteByte('m')
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" || cKeywords[out] || (out[0] >= '0' && out[0] <= '9') {
		out = "module_" + out
	}
	return out
}

func sanitizeInstanceName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range s {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9' && i > 0)
		if ok {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '.' {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return ""
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "m_" + out
	}
	if cKeywords[out] {
		out = "m_" + out
	}
	return out
}

func (p *Project) collectUsedInstanceNames() map[string]bool {
	return p.collectUsedInstanceNamesExcluding(nil)
}

func (p *Project) collectUsedInstanceNamesExcluding(self *Block) map[string]bool {
	used := map[string]bool{}
	if p == nil {
		return used
	}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b == self || !isAnyInstanceBlockType(b.Type) {
				continue
			}
			if inst := sanitizeInstanceName(b.Params["instance"]); inst != "" {
				used[inst] = true
			}
		}
	}
	return used
}

func (p *Project) defaultInstanceForModel(model string) string {
	if p == nil {
		return ""
	}
	m := ModuleByName(model)
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) == "module.init" && b.Params["module"] == model {
				if inst := sanitizeInstanceName(b.Params["instance"]); inst != "" {
					return inst
				}
				return moduleSlugInstance(m)
			}
		}
	}
	return ""
}

func (p *Project) collectUsedInitInstanceNamesExcluding(self *Block) map[string]bool {
	used := map[string]bool{}
	if p == nil {
		return used
	}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b == self {
				continue
			}
			base := blockBaseType(b.Type)
			if !isComponentInitBlockType(base) {
				continue
			}
			if inst := sanitizeInstanceName(b.Params["instance"]); inst != "" {
				used[inst] = true
			}
		}
	}
	return used
}

// defaultInstanceForComponent finds the first initialized instance matching the
// exact model first, then the same component family.
func (p *Project) defaultInstanceForComponent(cid, model string) string {
	if p == nil {
		return ""
	}
	exact := ""
	family := ""
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			base := blockBaseType(b.Type)
			if base != "component.init" && base != "oled.init" {
				continue
			}
			bcid, bmodel := blockComponentIdentity(b)
			if bcid != cid {
				continue
			}
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				if c := ComponentByID(bcid); c != nil {
					inst = componentSlugInstance(c, bmodel)
				}
			}
			if inst == "" {
				continue
			}
			if family == "" {
				family = inst
			}
			if model != "" && strings.EqualFold(strings.TrimSpace(bmodel), strings.TrimSpace(model)) && exact == "" {
				exact = inst
			}
			if model == "" && exact == "" {
				exact = inst
			}
		}
	}
	if exact != "" {
		return exact
	}
	return family
}

func (p *Project) componentInitCountFor(cid string) int {
	if p == nil {
		return 0
	}
	seen := map[string]bool{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) != "component.init" {
				continue
			}
			bcid, model := blockComponentIdentity(b)
			if bcid != cid {
				continue
			}
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				if c := ComponentByID(bcid); c != nil {
					inst = componentSlugInstance(c, model)
				}
			}
			if inst != "" {
				seen[inst] = true
			}
		}
	}
	return len(seen)
}

func (p *Project) totalComponentInitCount() int {
	if p == nil {
		return 0
	}
	seen := map[string]bool{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) != "component.init" {
				continue
			}
			bcid, model := blockComponentIdentity(b)
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				if c := ComponentByID(bcid); c != nil {
					inst = componentSlugInstance(c, model)
				}
			}
			if inst != "" {
				seen[inst] = true
			}
		}
	}
	return len(seen)
}

func (p *Project) totalModuleInitCount() int {
	if p == nil {
		return 0
	}
	seen := map[string]bool{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) != "module.init" {
				continue
			}
			m := ModuleByName(b.Params["module"])
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" && m != nil {
				inst = moduleSlugInstance(m)
			}
			if inst != "" {
				seen[inst] = true
			}
		}
	}
	return len(seen)
}

func (p *Project) isPredeclaredVar(name string) bool {
	if p == nil || strings.TrimSpace(name) == "" {
		return false
	}
	_, _, ok := p.lookupUserVarType(name)
	return ok
}

func (p *Project) spiLoRaModelCount(model string) int {
	if p == nil {
		return 0
	}
	seen := map[string]bool{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) != "module.init" {
				continue
			}
			if !strings.EqualFold(strings.TrimSpace(b.Params["module"]), strings.TrimSpace(model)) {
				continue
			}
			m := ModuleByName(b.Params["module"])
			if !isSPILoRaModule(m) {
				continue
			}
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				inst = moduleSlugInstance(m)
			}
			seen[inst] = true
		}
	}
	return len(seen)
}

func (p *Project) spiLoRaInitCount() int {
	if p == nil {
		return 0
	}
	seen := map[string]bool{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if blockBaseType(b.Type) != "module.init" {
				continue
			}
			m := ModuleByName(b.Params["module"])
			if !isSPILoRaModule(m) {
				continue
			}
			inst := sanitizeInstanceName(b.Params["instance"])
			if inst == "" {
				inst = moduleSlugInstance(m)
			}
			seen[inst] = true
		}
	}
	return len(seen)
}

func uniqueIdentSuffix(base string, used map[string]bool) string {
	base = sanitizeInstanceName(base)
	if base == "" {
		base = "inst"
	}
	if !used[base] {
		used[base] = true
		return base
	}
	for i := 2; i < 10000; i++ {
		cand := base + "_" + strconv.Itoa(i)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
	return base
}

func (p *Project) usedResultVarSet() map[string]bool {
	used := map[string]bool{}
	if p == nil {
		return used
	}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			for _, key := range blockResultVarKeys(blockBaseType(b.Type)) {
				if v := cVarName(b.Params[key]); v != "" && strings.TrimSpace(b.Params[key]) != "" {
					used[v] = true
				}
			}
		}
	}
	return used
}

func blockResultVarKeys(typ string) []string {
	typ = blockBaseType(typ)
	switch typ {
	case "lora.cad":
		return []string{"result_var"}
	case "lora.mesh_init", "lora.mesh_send", "lora.mesh_poll", "lora.mesh_read",
		"gateway.lora_wifi_init", "gateway.lora_wifi_poll", "gateway.lora_wifi_reply",
		"wifimesh.init", "wifimesh.send", "wifimesh.poll", "wifimesh.read",
		"ble_mesh.init", "ble_mesh.server_set", "ble_mesh.client_set", "ble_mesh.read":
		return []string{"variable"}
	case "lora.read_signal":
		return []string{"rssi_var", "snr_var"}
	case "module.recv", "module.uwb", "uwb.range", "lorawan.join", "lorawan.send", "lorawan.recv",
		"at.command", "at.wifi_join", "at.tcp_connect", "at.tcp_send", "at.mqtt_publish",
		"at.http_request", "at.http_poll",
		"gpio.read", "adc.read", "uart.recv", "i2c.read", "spi.transfer", "component.read", "time.millis":
		return []string{"variable"}
	default:
		return nil
	}
}

func resultVarDefault(typ, key string) string {
	typ = blockBaseType(typ)
	switch typ {
	case "lora.cad":
		return "lora_cad_detected"
	case "lora.mesh_init":
		return "mesh_ok"
	case "lora.mesh_send":
		return "mesh_sent"
	case "lora.mesh_poll":
		return "mesh_got"
	case "lora.mesh_read":
		return "mesh_value"
	case "gateway.lora_wifi_init":
		return "gw_ok"
	case "gateway.lora_wifi_poll":
		return "gw_got"
	case "gateway.lora_wifi_reply":
		return "gw_reply_ok"
	case "wifimesh.init":
		return "mesh_ok"
	case "wifimesh.send":
		return "mesh_sent"
	case "wifimesh.poll":
		return "mesh_got"
	case "wifimesh.read":
		return "mesh_info"
	case "ble_mesh.init":
		return "ble_mesh_ok"
	case "ble_mesh.server_set":
		return "ble_set_ok"
	case "ble_mesh.client_set":
		return "ble_sent"
	case "ble_mesh.read":
		return "ble_info"
	case "lora.read_signal":
		if key == "rssi_var" {
			return "lora_rssi"
		}
		return "lora_snr"
	case "module.recv":
		return "rx_len"
	case "uwb.range":
		return "distance_mm"
	case "lorawan.join":
		return "lora_join_ok"
	case "lorawan.send":
		return "lora_uplink_ok"
	case "lorawan.recv":
		return "lora_down_len"
	case "gpio.read":
		return "button_state"
	case "adc.read":
		return "adc_value"
	case "uart.recv":
		return "uart_rx_len"
	case "i2c.read":
		return "i2c_value"
	case "spi.transfer":
		return "spi_rx"
	case "component.read":
		return "sensor_value"
	case "time.millis":
		return "now_ms"
	}
	return ""
}

// assignBlockAutomation fills in instance names and result variable names for
// newly added / duplicated / AI-created blocks across all wireless modules and
// all component/sensor blocks.
func (p *Project) assignBlockAutomation(b *Block) {
	p.assignBlockAutomationEx(b, false)
}

func (p *Project) assignBlockAutomationEx(b *Block, forceUnique bool) {
	if p == nil || b == nil {
		return
	}
	base := blockBaseType(b.Type)
	if !isAnyInstanceBlockType(base) && len(blockResultVarKeys(base)) == 0 {
		return
	}
	inst := ""
	if base == "module.init" || isModuleInstanceBlockType(base) {
		m := ModuleByName(b.Params["module"])
		if m != nil {
			instDef := BlockDefByType(b.Type)
			hasInst := base == "module.init"
			if instDef != nil {
				for _, pd := range instDef.Params {
					if pd.Key == "instance" {
						hasInst = true
						break
					}
				}
			}
			if hasInst {
				cur := sanitizeInstanceName(b.Params["instance"])
				if base == "module.init" {
					used := p.collectUsedInstanceNamesExcluding(b)
					if cur == "" {
						cur = moduleSlugInstance(m)
					}
					cur = uniqueIdentSuffix(cur, used)
					b.Params["instance"] = cur
				} else if cur == "" {
					cur = p.defaultInstanceForModel(m.Name)
					if cur == "" {
						cur = moduleSlugInstance(m)
					}
					b.Params["instance"] = cur
				}
				inst = sanitizeInstanceName(b.Params["instance"])
			}
		}
	}
	if isComponentInstanceBlockType(base) {
		cid, model := blockComponentIdentity(b)
		c := ComponentByID(cid)
		if c != nil {
			cur := sanitizeInstanceName(b.Params["instance"])
			if base == "component.init" || base == "oled.init" {
				used := p.collectUsedInitInstanceNamesExcluding(b)
				if cur == "" {
					cur = componentSlugInstance(c, model)
				}
				cur = uniqueIdentSuffix(cur, used)
				b.Params["instance"] = cur
			} else if cur == "" {
				cur = p.defaultInstanceForComponent(c.ID, model)
				if cur == "" {
					cur = componentSlugInstance(c, model)
				}
				b.Params["instance"] = cur
			}
			inst = sanitizeInstanceName(b.Params["instance"])
		}
	}

	keys := blockResultVarKeys(base)
	if len(keys) == 0 {
		return
	}
	multi := false
	if isComponentInstanceBlockType(base) {
		cid, _ := blockComponentIdentity(b)
		multi = cid != "" && p.componentInitCountFor(cid) >= 2
	} else if isModuleInstanceBlockType(base) {
		m := ModuleByName(b.Params["module"])
		if m != nil && isSPILoRaModule(m) {
			multi = p.spiLoRaModelCount(m.Name) >= 2
		} else {
			multi = p.totalModuleInitCount() >= 2
		}
	}
	// Collect already-used result variables once for all result keys of this
	// block instead of re-scanning the whole project for every key.
	used := map[string]bool{}
	for _, r := range p.Routines {
		for _, ob := range r.Blocks {
			if ob == b {
				continue
			}
			for _, k2 := range blockResultVarKeys(blockBaseType(ob.Type)) {
				if v := cVarName(ob.Params[k2]); v != "" && strings.TrimSpace(ob.Params[k2]) != "" {
					used[v] = true
				}
			}
		}
	}
	for _, key := range keys {
		def := resultVarDefault(base, key)
		if def == "" {
			continue
		}
		cur := strings.TrimSpace(b.Params[key])
		wasDefault := cur == "" || cur == def
		predeclared := p.isPredeclaredVar(cur)
		if wasDefault {
			cur = def
			if multi && inst != "" {
				cur = def + "_" + inst
			}
		} else if cur == "" {
			cur = def
		}
		baseName := cVarName(cur)
		cand := baseName
		allowShared := predeclared && !wasDefault && !forceUnique
		if used[cand] && !allowShared {
			for i := 2; i < 10000; i++ {
				n := baseName + "_" + strconv.Itoa(i)
				if !used[n] {
					cand = n
					break
				}
			}
		}
		b.Params[key] = cand
	}
}
