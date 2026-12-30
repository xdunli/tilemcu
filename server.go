package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

const (
	maxNativeBody  = 64 << 20
	maxAPIResponse = 32 << 20
	apiTimeout     = 15 * time.Second
)

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/native/call" {
		a.handleNativeCall(w, r)
		return
	}
	if r.URL.Path == "/kernel/call" {
		a.handleKernelCall(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		a.handleAPI(w, r)
		return
	}
	a.handleAsset(w, r)
}

func (a *App) handleNativeCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxNativeBody))
	if err != nil {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	var req nativeRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, nil)
		return
	}
	value := a.nativeCall(req)
	writeJSON(w, value)
}

func (a *App) handleKernelCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxNativeBody))
	if err != nil {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	var payload struct {
		Method string `json:"method"`
	}
	_ = json.Unmarshal(body, &payload)
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"__error":"this build has no kernel: %s"}`, jsonEscape(payload.Method))
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return strings.Trim(string(b), `"`)
}

func writeJSON(w http.ResponseWriter, value any) {
	raw, err := json.Marshal(value)
	if err != nil {
		raw = []byte("null")
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(raw)
}

func (a *App) handleAPI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/dav-proxy" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxNativeBody))
		if err != nil {
			writeStatusJSON(w, http.StatusBadGateway, map[string]any{"error": "bad dav-proxy payload"})
			return
		}
		a.proxyDAV(w, body)
		return
	}
	base := strings.TrimRight(os.Getenv("TILEMCU_API_BASE"), "/")
	if base == "" {
		writeJSON(w, map[string]any{"data": nil, "error": "在线服务未配置（导出时未指定 --api）"})
		return
	}
	target := base + r.URL.RequestURI()
	var body io.Reader
	if r.Body != nil {
		body = r.Body
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		writeJSON(w, map[string]any{"data": nil, "error": "invalid api path"})
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: apiTimeout}
	resp, err := client.Do(req)
	if err != nil {
		writeJSON(w, map[string]any{"data": nil, "error": "代理请求失败"})
		return
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponse))
	if err != nil {
		writeJSON(w, map[string]any{"data": nil, "error": "代理请求失败"})
		return
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(data)
}

func (a *App) proxyDAV(w http.ResponseWriter, body []byte) {
	var req struct {
		Probe   bool              `json:"probe"`
		URL     string            `json:"u"`
		Method  string            `json:"m"`
		Headers map[string]string `json:"h"`
		Body    string            `json:"b"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeStatusJSON(w, http.StatusBadGateway, map[string]any{"error": "bad dav-proxy payload"})
		return
	}
	if req.Probe {
		writeStatusJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if !(strings.HasPrefix(req.URL, "http://") || strings.HasPrefix(req.URL, "https://")) {
		writeStatusJSON(w, http.StatusBadGateway, map[string]any{"error": "invalid dav target"})
		return
	}
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	var reader io.Reader
	if req.Body != "" {
		reader = strings.NewReader(req.Body)
	}
	upstream, err := http.NewRequest(method, req.URL, reader)
	if err != nil {
		writeStatusJSON(w, http.StatusBadGateway, map[string]any{"error": "invalid dav target"})
		return
	}
	for k, v := range req.Headers {
		if strings.TrimSpace(k) == "" {
			continue
		}
		upstream.Header.Set(k, v)
	}
	client := &http.Client{
		Timeout: apiTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(upstream)
	if err != nil {
		writeStatusJSON(w, http.StatusBadGateway, map[string]any{"error": "WebDAV 服务不可达"})
		return
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponse))
	if err != nil {
		writeStatusJSON(w, http.StatusBadGateway, map[string]any{"error": "WebDAV 服务不可达"})
		return
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(data)
}

func writeStatusJSON(w http.ResponseWriter, status int, value any) {
	raw, err := json.Marshal(value)
	if err != nil {
		raw = []byte("null")
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func readAsset(name string) ([]byte, error) {
	return fs.ReadFile(webContent, name)
}

func (a *App) handleAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	name := strings.TrimPrefix(clean, "/")
	if name == "" || name == "." {
		name = "index.html"
	}
	candidates := []string{name, name + "/index.html", name + ".html"}
	var data []byte
	var matched string
	for _, candidate := range candidates {
		if candidate == "" || strings.HasSuffix(candidate, "/") {
			continue
		}
		info, err := fs.Stat(webContent, candidate)
		if err != nil || info.IsDir() {
			continue
		}
		b, err := fs.ReadFile(webContent, candidate)
		if err != nil {
			continue
		}
		data = b
		matched = candidate
		break
	}
	if matched == "" {
		// Unknown routes fall back to the SPA entry; missing assets with an
		// explicit extension return a real 404 instead of HTML.
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		b, err := fs.ReadFile(webContent, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		data = b
		matched = "index.html"
	}
	w.Header().Set("Content-Type", mimeOf(matched))
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, bytes.NewReader(data))
}

func mimeOf(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".ico":
		return "image/x-icon"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".mp4":
		return "video/mp4"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}
