package app

import (
	"strconv"
	"strings"
)

// uartFmtSpec describes one printf-style conversion parsed from a TileMCU
// uart.send / TJC / LVGL format string.
type uartFmtSpec struct {
	conv     byte
	width    int
	prec     int
	hasPrec  bool
	length   string
	rawStart int
}

func parseUARTFormatSpecs(s string) []uartFmtSpec {
	var out []uartFmtSpec
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '%' {
			i++
			continue
		}
		start := i
		j := i + 1
		for j < len(s) && strings.ContainsRune("-+#0 '", rune(s[j])) {
			j++
		}
		width := 0
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			width = width*10 + int(s[j]-'0')
			j++
		}
		prec := 0
		hasPrec := false
		if j < len(s) && s[j] == '.' {
			hasPrec = true
			j++
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				prec = prec*10 + int(s[j]-'0')
				j++
			}
		}
		lstart := j
		for j < len(s) && strings.ContainsRune("hlLzjt", rune(s[j])) {
			j++
		}
		length := s[lstart:j]
		if j < len(s) && strings.ContainsRune("diuoxXfFeEgGaAcspn", rune(s[j])) {
			out = append(out, uartFmtSpec{
				conv: s[j], width: width, prec: prec, hasPrec: hasPrec,
				length: length, rawStart: start,
			})
			i = j
		}
	}
	return out
}

// cStringLiteralWorstLen returns the maximum byte length of a C string literal
// argument (without NUL), or -1 when arg is not a plain double-quoted literal.
func cStringLiteralWorstLen(arg string) int {
	arg = strings.TrimSpace(arg)
	if len(arg) < 2 || arg[0] != '"' || arg[len(arg)-1] != '"' {
		return -1
	}
	body := arg[1 : len(arg)-1]
	n := 0
	for i := 0; i < len(body); i++ {
		if body[i] == '\\' && i+1 < len(body) {
			next := body[i+1]
			if next == 'x' {
				// \xHH: at most one byte in the common case; count conservatively 2.
				n += 2
				i++
				continue
			}
			if next >= '0' && next <= '7' {
				// up to three octal digits, always <= 1 byte
				i++
				for k := 0; k < 2 && i+1 < len(body) && body[i+1] >= '0' && body[i+1] <= '7'; k++ {
					i++
				}
				n++
				continue
			}
			// \n, \t, \r, \\, \", \uXXXX etc: UTF-8 escape may be up to 4 bytes;
			// count 4 for \u/\U else 1.
			if next == 'u' {
				n += 4
				i += 5
				if i >= len(body) {
					i = len(body) - 1
				}
				continue
			}
			if next == 'U' {
				n += 4
				i += 9
				if i >= len(body) {
					i = len(body) - 1
				}
				continue
			}
			n++
			i++
			continue
		}
		n++
	}
	return n
}

// uartFormatBufferSize returns a conservative worst-case formatted length for
// a printf format string and its arguments. Numeric conversions use the full
// range of the target integer/float type; string variables reserve 128 bytes
// (with an explicit precision or string literal used when available). The
// generated code additionally checks snprintf's return value so an unexpected
// oversized variable string can never be sent silently truncated.
func uartFormatBufferSize(format string, args []string) int {
	specs := parseUARTFormatSpecs(format)
	size := len(format) + 16 // conservatively includes literal bytes and spec tokens
	for i, sp := range specs {
		maxLen := 0
		switch sp.conv {
		case 'd', 'i':
			if strings.Contains(sp.length, "ll") || strings.ContainsAny(sp.length, "jzL") {
				maxLen = 21
			} else if strings.Contains(sp.length, "l") {
				maxLen = 21
			} else if strings.Contains(sp.length, "h") {
				maxLen = 7
			} else {
				maxLen = 12
			}
		case 'u':
			if strings.Contains(sp.length, "ll") || strings.ContainsAny(sp.length, "jzL") || strings.Contains(sp.length, "l") {
				maxLen = 21
			} else if strings.Contains(sp.length, "h") {
				maxLen = 6
			} else {
				maxLen = 11
			}
		case 'o', 'x', 'X':
			if strings.Contains(sp.length, "ll") || strings.ContainsAny(sp.length, "jzL") || strings.Contains(sp.length, "l") {
				maxLen = 17
			} else if strings.Contains(sp.length, "h") {
				maxLen = 7
			} else {
				maxLen = 11
			}
		case 'f', 'F', 'e', 'E', 'g', 'G', 'a', 'A':
			prec := 6
			if sp.hasPrec {
				prec = sp.prec
			}
			maxLen = 320 + prec
		case 'c':
			maxLen = 1
		case 'p':
			maxLen = 18
		case 's':
			maxLen = 128
			if i < len(args) {
				if litLen := cStringLiteralWorstLen(args[i]); litLen >= 0 {
					maxLen = litLen
				}
			}
			if sp.hasPrec && sp.prec < maxLen {
				maxLen = sp.prec
			}
		case 'n':
			maxLen = 0
		}
		if sp.width > maxLen {
			maxLen = sp.width
		}
		size += maxLen
	}
	if size < 64 {
		size = 64
	}
	return size
}

func parseNonNegativeInt(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
