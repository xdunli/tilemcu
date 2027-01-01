package codegen

import (
	"fmt"
	"strconv"
	"strings"
)

func KeyIndexParam(v string) int {
	n := 0
	ok := false
	for _, r := range strings.TrimSpace(v) {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
		ok = true
		if n > 7 {
			return 0
		}
	}
	if !ok {
		return 0
	}
	return n
}

func KeyActiveHighParam(v string) int {
	if strings.Contains(v, "高电平") {
		return 1
	}
	return 0
}

func KeyPullModeParam(v string) int {
	if strings.Contains(v, "下拉") {
		return 1
	}
	if strings.Contains(v, "浮空") {
		return 2
	}
	return 0
}

func KeyLimitParam(v string, def, lo, hi int) int {
	n := cIntValue(v, def)
	if n < lo {
		n = lo
	}
	if n > hi {
		n = hi
	}
	return n
}

func KeyMetricCall(metric string, index int) string {
	switch {
	case strings.Contains(metric, "按下状态"):
		return fmt.Sprintf("tile_key_read(%d)", index)
	case strings.Contains(metric, "按住时长"):
		return fmt.Sprintf("tile_key_hold_ms(%d)", index)
	case strings.Contains(metric, "上次按下"):
		return fmt.Sprintf("tile_key_last_ms(%d)", index)
	case strings.Contains(metric, "累计"):
		return fmt.Sprintf("tile_key_click_count(%d)", index)
	default:
		return fmt.Sprintf("tile_key_event(%d)", index)
	}
}

func KeypadMetricCode(metric string) int {
	switch {
	case strings.Contains(metric, "当前按键"):
		return 0
	case strings.Contains(metric, "事件按键"):
		return 2
	case strings.Contains(metric, "按住时长"):
		return 3
	case strings.Contains(metric, "上次按下"):
		return 5
	case strings.Contains(metric, "累计"):
		return 4
	default:
		return 1
	}
}

func cIntValue(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}
