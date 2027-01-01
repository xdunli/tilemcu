package codegen

import (
	"strconv"
	"strings"
)

func PinNorm(v string) string {
	return strings.ToUpper(strings.TrimSpace(v))
}

func PinPortLine(pin string) (string, int, string) {
	s := PinNorm(pin)
	i := 0
	for i < len(s) && (s[i] < '0' || s[i] > '9') {
		i++
	}
	prefix := s[:i]
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	n, _ := strconv.Atoi(s[i:j])
	return prefix, n, s[j:]
}

func PinLess(a, b string) bool {
	pa, na, ra := PinPortLine(a)
	pb, nb, rb := PinPortLine(b)
	if pa != pb {
		return pa < pb
	}
	if na != nb {
		return na < nb
	}
	if ra != rb {
		return ra < rb
	}
	return a < b
}

func SanitizeFileBase(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "tilemcu_project"
	}
	return out
}
