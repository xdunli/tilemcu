//go:build codegen_worker || import_worker

package app

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall/js"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func isBrowserRuntime() bool { return true }

var codegenWorkerAssetsReady bool

// awaitBrowserPromise blocks the current goroutine until the JS promise
// settles. In a Web Worker the codegen handler spawns a goroutine before
// waiting, so the worker event loop stays free to deliver the promise result.
func awaitBrowserPromise(promise js.Value) (js.Value, error) {
	ch := make(chan struct {
		value js.Value
		err   error
	}, 1)
	var once sync.Once
	var resolveFn, rejectFn js.Func
	release := func() {
		once.Do(func() {
			resolveFn.Release()
			rejectFn.Release()
		})
	}
	resolveFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		release()
		ch <- struct {
			value js.Value
			err   error
		}{value: v}
		return nil
	})
	rejectFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := "操作失败"
		if len(args) > 0 {
			reason := args[0]
			if reason.Type() == js.TypeObject {
				if m := reason.Get("message"); m.Type() == js.TypeString && m.String() != "" {
					msg = m.String()
				} else {
					msg = reason.String()
				}
			} else if reason.Type() == js.TypeString {
				msg = reason.String()
			}
		}
		release()
		ch <- struct {
			value js.Value
			err   error
		}{err: errors.New(msg)}
		return nil
	})
	promise.Call("then", resolveFn, rejectFn)
	res := <-ch
	return res.value, res.err
}

// Minimal model/UI placeholders for code paths shared with the app that are
// not reachable during worker code generation.
type AIChatMessage struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

type AIChatFlow struct {
	Stage   string                 `json:"stage,omitempty"`
	Pending map[string]interface{} `json:"pending,omitempty"`
}

type AIDebugTurn struct {
	Question string `json:"question,omitempty"`
	Answer   string `json:"answer,omitempty"`
}

type PinUse struct {
	Pin         string
	Role        string
	BlockLabel  string
	RoutineName string
}

const (
	blockWidth  float32 = 212
	blockHeight float32 = 96
)

func normalizeRotation(rot int) int { return ((rot % 360) + 360) % 360 }

func blockSizeForRotation(rot int) (float32, float32) {
	if normalizeRotation(rot)%2 == 1 {
		return blockHeight, blockWidth
	}
	return blockWidth, blockHeight
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func collectPinUses(p *Project) []PinUse { return nil }

func itoa(n int) string { return strconv.Itoa(n) }

func tileMCUConfigDir() string           { return "" }
func browserConfigGet(key string) string { return "" }
func browserConfigSet(key, value string) {}

type chipUsageEntry struct{}

func chipUsageCacheRev() uint64                             { return 0 }
func commonChipBriefs(history []chipUsageEntry) []chipBrief { return nil }
func loadChipUsageHistory() []chipUsageEntry                { return nil }
func paginateChipBriefs(all []chipBrief, page, pageSize int) (items []chipBrief, total, pages, actualPage int) {
	return all, len(all), 1, 1
}

func lazyAssetIsLoaded(kind string) bool { return codegenWorkerAssetsReady }

func encodeGBKBestEffort(text string) []byte {
	var out []byte
	enc := simplifiedchinese.GBK.NewEncoder()
	for _, r := range text {
		if r == '\uFFFD' {
			out = append(out, '?')
			continue
		}
		b, err := enc.Bytes([]byte(string(r)))
		if err != nil || len(b) == 0 {
			out = append(out, '?')
			continue
		}
		out = append(out, b...)
	}
	return out
}

func parseCArrayValues(raw string) ([]string, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "{")
	s = strings.TrimSuffix(s, "}")
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if strings.TrimSpace(s) == "" {
		return nil, false
	}
	parts := regexp.MustCompile(`[,，;；\s]+`).Split(s, -1)
	out := []string{}
	for _, p := range parts {
		p = strings.TrimSpace(strings.Trim(p, `"'`))
		if p == "" {
			continue
		}
		if _, err := parseFloatLoose(p); err == nil {
			out = append(out, p)
		} else if p == "true" || p == "false" {
			out = append(out, p)
		} else {
			out = append(out, cStringLit(p))
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}
