package cli

import (
	"fmt"
	"strings"
)

// ParsedArgs is the result of parsing command-line arguments against a flag
// specification table.
type ParsedArgs struct {
	Positionals []string
	Values      map[string]string
	Multi       map[string][]string
	Set         map[string]bool
}

// ParseArgs accepts options before, between, or after positional arguments,
// which makes `tilemcu export app.tilemcu out --target keil` and
// `tilemcu export --target keil app.tilemcu out` behave the same.
func ParseArgs(args []string, specs map[string]FlagSpec) (*ParsedArgs, error) {
	out := &ParsedArgs{Values: map[string]string{}, Multi: map[string][]string{}, Set: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			out.Positionals = append(out.Positionals, args[i+1:]...)
			break
		}
		if a == "" || a == "-" || !strings.HasPrefix(a, "-") {
			out.Positionals = append(out.Positionals, a)
			continue
		}
		raw := strings.TrimLeft(a, "-")
		name, inline, hasInline := strings.Cut(raw, "=")
		name = strings.ToLower(name)
		spec, ok := specs[name]
		if !ok {
			return nil, fmt.Errorf("未知选项 -%s", name)
		}
		if spec.Value {
			if hasInline {
				if inline == "" {
					return nil, fmt.Errorf("选项 --%s 缺少参数值", spec.Name)
				}
				out.Values[spec.Name] = inline
				out.Multi[spec.Name] = append(out.Multi[spec.Name], inline)
				out.Set[spec.Name] = true
				continue
			}
			if i+1 >= len(args) {
				return nil, fmt.Errorf("选项 --%s 缺少参数值", spec.Name)
			}
			i++
			out.Values[spec.Name] = args[i]
			out.Multi[spec.Name] = append(out.Multi[spec.Name], args[i])
			out.Set[spec.Name] = true
			continue
		}
		if hasInline {
			switch strings.ToLower(inline) {
			case "1", "true", "yes", "on":
				out.Set[spec.Name] = true
			case "0", "false", "no", "off":
				out.Set[spec.Name] = false
			default:
				return nil, fmt.Errorf("选项 --%s 的布尔值无效：%s", spec.Name, inline)
			}
			continue
		}
		out.Set[spec.Name] = true
	}
	return out, nil
}
