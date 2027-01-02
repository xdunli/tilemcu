package app

import (
	"fmt"
	"strings"
)

// floatX10HeaderHelper provides integer-only one-decimal formatting so the
// generated firmware never needs newlib-nano's soft-float printf support
// (-u _printf_float), which adds about 12 KB of flash on CH32V303.
const floatX10HeaderHelper = `
/* 一位小数显示整数化辅助：避免链接 -u _printf_float 引入整套浮点 printf */
static inline int tile_fmt_float_x10(float v)
{
    if (v >= 0.0f) {
        return (int)(v * 10.0f + 0.5f);
    }
    return -(int)((-v) * 10.0f + 0.5f);
}
`

func isPrintfFlag(c byte) bool {
	return strings.IndexByte("-+#0 '", c) >= 0
}

func isPrintfLengthModifier(c byte) bool {
	return strings.IndexByte("hlLjzt", c) >= 0
}

// rewriteOneDecimalFloatFormat rewrites plain "%.1f" specifiers into an
// integer "%s%d.%d" sequence backed by tile_fmt_float_x10. Other float
// conversions (e.g. %f, %.2f, %g) are left untouched and reported as
// unresolved so the caller can keep -u _printf_float when needed.
//
// The rewrite is deterministic for a given block parameter: re-exporting the
// same .tilemcu project always produces integer formatting again, so old
// "%.1f" parameters cannot silently restore the bloated float printf path.
func rewriteOneDecimalFloatFormat(format string, args []string) (newFormat string, newArgs []string, decls []string, converted bool, unresolved bool) {
	var fb strings.Builder
	newArgs = make([]string, 0, len(args)+4)
	decls = make([]string, 0, 4)
	argIdx := 0
	x10Seq := 0
	for i := 0; i < len(format); {
		if format[i] != '%' {
			fb.WriteByte(format[i])
			i++
			continue
		}
		if i+1 < len(format) && format[i+1] == '%' {
			fb.WriteString("%%")
			i += 2
			continue
		}
		start := i
		p := i + 1
		flagStart := p
		for p < len(format) && isPrintfFlag(format[p]) {
			p++
		}
		flags := format[flagStart:p]
		widthStart := p
		for p < len(format) && format[p] >= '0' && format[p] <= '9' {
			p++
		}
		width := format[widthStart:p]
		prec := ""
		if p < len(format) && format[p] == '.' {
			p++
			precStart := p
			for p < len(format) && format[p] >= '0' && format[p] <= '9' {
				p++
			}
			prec = format[precStart:p]
		}
		lenStart := p
		for p < len(format) && isPrintfLengthModifier(format[p]) {
			p++
		}
		length := format[lenStart:p]
		if p >= len(format) {
			fb.WriteString(format[start:])
			break
		}
		conv := format[p]
		p++
		spec := format[start:p]
		i = p
		if argIdx >= len(args) {
			fb.WriteString(spec)
			unresolved = true
			continue
		}
		arg := args[argIdx]
		argIdx++
		if (conv == 'f' || conv == 'F') && flags == "" && width == "" && length == "" && prec == "1" {
			decls = append(decls,
				fmt.Sprintf("int tile_fmt_x10_%d = tile_fmt_float_x10((float)(%s));", x10Seq, arg),
				fmt.Sprintf("int tile_fmt_abs_%d = tile_fmt_x10_%d < 0 ? -tile_fmt_x10_%d : tile_fmt_x10_%d;", x10Seq, x10Seq, x10Seq, x10Seq),
			)
			fb.WriteString("%s%d.%d")
			newArgs = append(newArgs,
				fmt.Sprintf("tile_fmt_x10_%d < 0 ? \"-\" : \"\"", x10Seq),
				fmt.Sprintf("tile_fmt_abs_%d / 10", x10Seq),
				fmt.Sprintf("tile_fmt_abs_%d %% 10", x10Seq),
			)
			x10Seq++
			converted = true
			continue
		}
		if strings.IndexByte("fFeEgGaA", conv) >= 0 {
			unresolved = true
		}
		fb.WriteString(spec)
		newArgs = append(newArgs, arg)
	}
	return fb.String(), newArgs, decls, converted, unresolved
}

// generatedFilesNeedPrintfFloat keeps -u _printf_float only when generated
// C sources still contain a float printf conversion that was not rewritten
// (for example a user businessCode snprintf with %.2f or %g). Projects that
// only use OLED/uart one-decimal display formats no longer pull the soft-float
// printf implementation into the firmware.
func generatedFilesNeedPrintfFloat(files []GeneratedFile) bool {
	for _, f := range files {
		low := strings.ToLower(f.Path)
		if !strings.HasSuffix(low, ".c") && !strings.HasSuffix(low, ".h") {
			continue
		}
		if containsFloatPrintfSpec(f.Content) {
			return true
		}
	}
	return false
}

func containsFloatPrintfSpec(s string) bool {
	for i := 0; i < len(s); {
		if s[i] != '%' {
			i++
			continue
		}
		if i+1 < len(s) && s[i+1] == '%' {
			i += 2
			continue
		}
		p := i + 1
		for p < len(s) && isPrintfFlag(s[p]) {
			p++
		}
		for p < len(s) && s[p] >= '0' && s[p] <= '9' {
			p++
		}
		if p < len(s) && s[p] == '.' {
			p++
			for p < len(s) && s[p] >= '0' && s[p] <= '9' {
				p++
			}
		}
		for p < len(s) && isPrintfLengthModifier(s[p]) {
			p++
		}
		if p >= len(s) {
			break
		}
		if strings.IndexByte("fFeEgGaA", s[p]) >= 0 {
			return true
		}
		i = p + 1
	}
	return false
}
