package main

import "strings"

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func historyNodeCopyText(n HistoryNode) string {
	var b strings.Builder
	b.WriteString(historyKindLabel(n.Kind))
	if strings.TrimSpace(n.Label) != "" {
		b.WriteString("：")
		b.WriteString(n.Label)
	}
	if strings.TrimSpace(n.At) != "" {
		b.WriteString("\n时间：")
		b.WriteString(n.At)
	}
	if strings.TrimSpace(n.Detail) != "" {
		b.WriteString("\n详情：\n")
		b.WriteString(n.Detail)
	}
	return strings.TrimSpace(b.String())
}
