package app

import (
	"encoding/json"
	"sync"
)

// BlockDefSchema renders one block definition as a JSON-Schema-like document.
// It is exported with generated projects so external tools can extend blocks.
func BlockDefSchema(d *BlockDef) map[string]any {
	if d == nil {
		return nil
	}
	props := map[string]any{}
	required := []string{}
	for _, p := range d.Params {
		prop := map[string]any{
			"title":       p.Label,
			"description": p.Help,
			"default":     p.Default,
		}
		switch p.Kind {
		case "number":
			prop["type"] = "number"
		case "checkbox":
			prop["type"] = "boolean"
			prop["default"] = parseBoolParam(p.Default)
		case "select":
			prop["type"] = "string"
			opts := p.Options
			if len(opts) > 0 {
				prop["enum"] = opts
			}
		case "module":
			prop["type"] = "string"
			prop["enum"] = ModuleNamesForCategory(p.ModuleCat)
		case "component":
			prop["type"] = "string"
			prop["enum"] = ComponentOptions()
		default:
			prop["type"] = "string"
		}
		if p.Kind != "" {
			prop["x-editor"] = p.Kind
		}
		if p.Dynamic != "" {
			prop["x-dynamic"] = p.Dynamic
		}
		if p.Multiline {
			prop["x-multiline"] = true
		}
		props[p.Key] = prop
		if p.Important {
			required = append(required, p.Key)
		}
	}
	tmpl := d.CodeTemplate
	if tmpl == "" {
		tmpl = defaultCodeTemplate(d)
	}
	rules := d.MatchRules
	if len(rules) == 0 {
		rules = defaultMatchRules(d)
	}
	schema := map[string]any{
		"$id":         "tilemcu://blocks/" + d.Type,
		"title":       d.Name,
		"description": d.Description,
		"class":       d.Category,
		"type":        d.Type,
		"hidden":      d.Hidden,
		"inputs":      d.Inputs,
		"outputs":     d.Outputs,
		"parameters": map[string]any{
			"type":       "object",
			"properties": props,
			"required":   required,
		},
		"codeTemplate": tmpl,
		"matchRules":   rules,
	}
	if d.ModuleOnly != "" {
		schema["moduleOnly"] = d.ModuleOnly
	}
	return schema
}

func defaultCodeTemplate(d *BlockDef) string {
	switch d.Type {
	case "gpio.init":
		return "tile_gpio_init(\"{pin}\", {mode});"
	case "gpio.write":
		return "tile_gpio_write(\"{pin}\", {level});"
	case "gpio.toggle":
		return "tile_gpio_toggle(\"{pin}\");"
	case "gpio.read":
		return "{variable} = tile_gpio_read(\"{pin}\");"
	case "uart.send":
		return "tile_uart_send(\"{instance}\", \"{data}\");"
	case "flow.loop":
		return "while ({condition}) { /* body */ }"
	case "flow.delay":
		return "tile_delay_ms({ms});"
	case "flow.set":
		return "{variable} = {value};"
	case "flow.add":
		return "{variable} {op} {value};"
	case "flow.return":
		return "return {value};"
	case "call.routine":
		return "{routine}();"
	case "module.init":
		return "AiThinker_{module}_Init(...);"
	}
	return "/* " + d.Type + " forward template */"
}

func defaultMatchRules(d *BlockDef) []string {
	switch d.Type {
	case "gpio.init":
		return []string{"pinMode(pin, mode)", "HAL_GPIO_Init(port, &init)"}
	case "gpio.write":
		return []string{"HAL_GPIO_WritePin(GPIOx, GPIO_PIN_n, state)", "digitalWrite(pin, level)"}
	case "gpio.toggle":
		return []string{"HAL_GPIO_TogglePin(GPIOx, GPIO_PIN_n)"}
	case "gpio.read":
		return []string{"HAL_GPIO_ReadPin(GPIOx, GPIO_PIN_n)", "digitalRead(pin)"}
	case "flow.delay":
		return []string{"HAL_Delay(ms)", "delay_ms(ms)", "vTaskDelay(ms)"}
	case "flow.loop":
		return []string{"while (cond) { ... }", "for (;;) { ... }"}
	case "flow.if":
		return []string{"if (cond) ... else ..."}
	case "flow.return":
		return []string{"return expr;"}
	case "flow.set":
		return []string{"ident = expr;"}
	case "flow.add":
		return []string{"ident += expr;", "ident -= expr;", "ident *= expr;"}
	case "call.routine":
		return []string{"known_function();"}
	case "cfg.include":
		return []string{"#include <header.h>", "#include \"header.h\""}
	case "macro.define":
		return []string{"#define NAME VALUE"}
	case "code.raw", "code.custom", "code.global", "code.function":
		return []string{"fallback: 原样保留 C 源码"}
	}
	return []string{"reverse pattern library (see cgraph.go)"}
}

// BlocksSchemaJSON returns the complete block library JSON schema. The block
// definitions are static, so marshal the multi-hundred-KB document once per
// process instead of on every code-preview regeneration.
var blocksSchemaJSONOnce struct {
	once sync.Once
	text string
}

func BlocksSchemaJSON() string {
	blocksSchemaJSONOnce.once.Do(func() {
		blocks := make([]map[string]any, 0, len(blockDefs))
		for _, d := range blockDefs {
			blocks = append(blocks, BlockDefSchema(d))
		}
		doc := map[string]any{
			"$schema":     "https://json-schema.org/draft/2020-12/schema",
			"$id":         "tilemcu://blocks/schema",
			"title":       "TileMCU Block Library",
			"description": "TileMCU 原生图形化积木定义（5 大类：基础语法 / 外设驱动 / 工具逻辑 / 工程配置 / 原生 C 代码）",
			"classes":     blockCategories,
			"blocks":      blocks,
		}
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			blocksSchemaJSONOnce.text = "{}"
			return
		}
		blocksSchemaJSONOnce.text = string(raw) + "\n"
	})
	return blocksSchemaJSONOnce.text
}
