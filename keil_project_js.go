//go:build js

package main

import "strings"

// The browser build compiles export.go but not the full Keil project writer
// (which lives in the IDE-worker WASM and in the desktop build). Keep the Arm
// Compiler 5 string-literal escaper available so browser ZIP export behaves the
// same as the desktop export.

func armcc5EscapeNonASCIILiterals(src string) string {
	if !strings.ContainsFunc(src, func(r rune) bool { return r > 0x7f }) {
		return src
	}
	var b strings.Builder
	b.Grow(len(src) + 64)
	n := len(src)
	for i := 0; i < n; {
		c := src[i]
		if c == '/' && i+1 < n && src[i+1] == '/' {
			j := i + 2
			for j < n && src[j] != '\n' {
				j++
			}
			b.WriteString(src[i:j])
			i = j
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			j := i + 2
			for j+1 < n && !(src[j] == '*' && src[j+1] == '/') {
				j++
			}
			if j+1 < n {
				j += 2
			} else {
				j = n
			}
			b.WriteString(src[i:j])
			i = j
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			b.WriteByte(c)
			i++
			for i < n {
				ch := src[i]
				if ch == '\\' && i+1 < n {
					b.WriteByte(ch)
					b.WriteByte(src[i+1])
					i += 2
					continue
				}
				if ch == quote {
					b.WriteByte(ch)
					i++
					break
				}
				if ch >= 0x80 {
					const digits = "01234567"
					b.WriteByte('\\')
					b.WriteByte(digits[(ch>>6)&7])
					b.WriteByte(digits[(ch>>3)&7])
					b.WriteByte(digits[ch&7])
					i++
					continue
				}
				if ch == '\n' {
					b.WriteByte(ch)
					i++
					break
				}
				b.WriteByte(ch)
				i++
			}
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func armcc5EscapeGeneratedSources(gen *GeneratedProject) {
	if gen == nil {
		return
	}
	for i := range gen.Files {
		p := strings.ReplaceAll(gen.Files[i].Path, "\\", "/")
		low := strings.ToLower(p)
		if strings.HasPrefix(low, "drivers/") {
			continue
		}
		if !strings.HasSuffix(low, ".c") && !strings.HasSuffix(low, ".h") {
			continue
		}
		gen.Files[i].Content = armcc5EscapeNonASCIILiterals(gen.Files[i].Content)
	}
}
