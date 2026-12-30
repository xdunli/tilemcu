package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*App, *httptest.Server) {
	t.Helper()
	app := newApp([]string{"tilemcu.exe"})
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	return app, srv
}

func postNative(t *testing.T, base, capability string, options map[string]any) any {
	t.Helper()
	payload, _ := json.Marshal(map[string]any{
		"capability": capability,
		"options":    options,
		"window":     1,
	})
	resp, err := http.Post(base+"/native/call", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("post native %s: %v", capability, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post native %s: status %d", capability, resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode native %s response %q: %v", capability, raw, err)
	}
	return out
}

func TestAssetRoutes(t *testing.T) {
	_, srv := newTestServer(t)

	cases := []struct {
		path        string
		contentType string
		wantSubstr  string
	}{
		{"/", "text/html", "rosetack-shell.js"},
		{"/index.html", "text/html", "rosetack-shell.js"},
		{"/login", "text/html", "rosetack-shell.js"},
		{"/pinout", "text/html", "rosetack-shell.js"},
		{"/admin", "text/html", "rosetack-shell.js"},
		{"/rosetack-shell.js", "text/javascript", "useNative"},
		{"/client.js", "text/javascript", "native/call"},
		{"/public/theme.css", "text/css", "--"},
		{"/public/icon.svg", "image/svg+xml", "svg"},
	}
	for _, tc := range cases {
		resp, err := http.Get(srv.URL + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("GET %s status=%d", tc.path, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, tc.contentType) {
			t.Errorf("GET %s content-type=%q want %q", tc.path, ct, tc.contentType)
		}
		if !strings.Contains(string(body), tc.wantSubstr) {
			t.Errorf("GET %s body missing %q", tc.path, tc.wantSubstr)
		}
		if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("GET %s cache-control=%q", tc.path, cc)
		}
	}

	resp, err := http.Get(srv.URL + "/missing.js")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing asset status=%d want 404", resp.StatusCode)
	}

	headResp, err := http.Head(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	headBody, _ := io.ReadAll(headResp.Body)
	headResp.Body.Close()
	if headResp.StatusCode != 200 || len(headBody) != 0 {
		t.Errorf("HEAD / status=%d bodyLen=%d", headResp.StatusCode, len(headBody))
	}
}

func TestNativeCapabilitiesFSFlow(t *testing.T) {
	_, srv := newTestServer(t)
	root := t.TempDir()

	if got := postNative(t, srv.URL, "fs-authorize-root", map[string]any{"path": root}); got != true {
		t.Fatalf("authorize root = %v", got)
	}

	file := filepath.Join(root, "src", "main.c")
	if got := postNative(t, srv.URL, "fs-write", map[string]any{"path": file, "content": "int main(){return 0;}\n"}); got != true {
		t.Fatalf("write file = %v", got)
	}
	if got := postNative(t, srv.URL, "fs-read", map[string]any{"path": file}); got != "int main(){return 0;}\n" {
		t.Fatalf("read file = %v", got)
	}

	dir := filepath.Join(root, "empty")
	if got := postNative(t, srv.URL, "fs-mkdir", map[string]any{"path": dir}); got != true {
		t.Fatalf("mkdir = %v", got)
	}
	entries, ok := postNative(t, srv.URL, "fs-list", map[string]any{"path": root}).([]any)
	if !ok || len(entries) != 2 {
		t.Fatalf("root list = %#v", entries)
	}

	renamed := filepath.Join(root, "src", "app.c")
	if got := postNative(t, srv.URL, "fs-rename", map[string]any{"from": file, "to": renamed}); got != true {
		t.Fatalf("rename = %v", got)
	}
	if _, err := os.Stat(renamed); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if got := postNative(t, srv.URL, "fs-rename", map[string]any{"from": renamed, "to": renamed}); got != false {
		t.Fatalf("rename same = %v", got)
	}

	// Existing destination is refused rather than silently overwritten.
	other := filepath.Join(root, "src", "other.c")
	if got := postNative(t, srv.URL, "fs-write", map[string]any{"path": other, "content": "x"}); got != true {
		t.Fatalf("write other = %v", got)
	}
	if got := postNative(t, srv.URL, "fs-rename", map[string]any{"from": renamed, "to": other}); got != false {
		t.Fatalf("rename onto existing = %v", got)
	}

	if got := postNative(t, srv.URL, "fs-remove", map[string]any{"path": renamed}); got != true {
		t.Fatalf("remove file = %v", got)
	}
	if got := postNative(t, srv.URL, "fs-remove", map[string]any{"path": other}); got != true {
		t.Fatalf("remove other = %v", got)
	}
	if got := postNative(t, srv.URL, "fs-remove", map[string]any{"path": dir}); got != true {
		t.Fatalf("remove dir = %v", got)
	}
}

func TestNativeFSBoundary(t *testing.T) {
	_, srv := newTestServer(t)
	root := t.TempDir()
	outside := t.TempDir()

	if got := postNative(t, srv.URL, "fs-authorize-root", map[string]any{"path": root}); got != true {
		t.Fatalf("authorize root = %v", got)
	}
	if got := postNative(t, srv.URL, "fs-write", map[string]any{"path": filepath.Join(root, "ok.txt"), "content": "ok"}); got != true {
		t.Fatalf("write inside = %v", got)
	}

	escape := filepath.Join(root, "..", filepath.Base(outside), "escape.txt")
	if got := postNative(t, srv.URL, "fs-write", map[string]any{"path": escape, "content": "nope"}); got != false {
		t.Fatalf("write outside = %v", got)
	}
	if got := postNative(t, srv.URL, "fs-read", map[string]any{"path": escape}); got != nil {
		t.Fatalf("read outside = %v", got)
	}
	if got := postNative(t, srv.URL, "fs-remove", map[string]any{"path": root}); got != false {
		t.Fatalf("remove root = %v", got)
	}

	// Before a root is authorized only exact picked files are readable.
	app := newApp(nil)
	secret := filepath.Join(outside, "exact.txt")
	if err := os.WriteFile(secret, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := app.allowPath(secret); ok {
		t.Fatal("path allowed without root or pick")
	}
	canonical, err := canonicalPath(secret)
	if err != nil {
		t.Fatal(err)
	}
	app.picked[canonical] = struct{}{}
	if _, ok := app.allowPath(secret); !ok {
		t.Fatal("picked exact file should be allowed")
	}
	if _, ok := app.allowPath(filepath.Join(outside, "sibling.txt")); ok {
		t.Fatal("sibling of picked file must not be allowed")
	}
}

func TestNativeAppInfoAndClipboard(t *testing.T) {
	_, srv := newTestServer(t)
	info, ok := postNative(t, srv.URL, "app-info", nil).(map[string]any)
	if !ok {
		t.Fatalf("app-info not object")
	}
	if info["name"] != appName || info["id"] != appID || info["version"] != appVersion {
		t.Fatalf("app-info = %#v", info)
	}
	if got := postNative(t, srv.URL, "unknown-capability", nil); got != nil {
		t.Fatalf("unknown capability = %v", got)
	}
	if got := postNative(t, srv.URL, "window-post", map[string]any{"channel": ""}); got != false {
		t.Fatalf("empty channel post = %v", got)
	}
}

func TestKernelAndAPIStubs(t *testing.T) {
	_, srv := newTestServer(t)

	resp, err := http.Post(srv.URL+"/kernel/call", "application/json", strings.NewReader(`{"method":"fs/list","args":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "__error") || !strings.Contains(string(body), "fs/list") {
		t.Fatalf("kernel stub = %s", body)
	}

	resp, err = http.Post(srv.URL+"/api/projects", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	var apiOut map[string]any
	if err := json.Unmarshal(body, &apiOut); err != nil {
		t.Fatal(err)
	}
	if apiOut["data"] != nil || !strings.Contains(apiOut["error"].(string), "在线服务未配置") {
		t.Fatalf("api stub = %s", body)
	}
}

func TestDAVProxy(t *testing.T) {
	_, srv := newTestServer(t)

	postDAV := func(payload map[string]any) (int, []byte, string) {
		raw, _ := json.Marshal(payload)
		resp, err := http.Post(srv.URL+"/api/dav-proxy", "application/json", bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp.StatusCode, body, resp.Header.Get("Content-Type")
	}

	if status, body, _ := postDAV(map[string]any{"probe": true}); status != 200 || string(body) != `{"ok":true}` {
		t.Fatalf("probe = %d %s", status, body)
	}
	if status, body, _ := postDAV(map[string]any{"u": "file:///etc/passwd"}); status != http.StatusBadGateway || !strings.Contains(string(body), "invalid dav target") {
		t.Fatalf("invalid target = %d %s", status, body)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method == "MOVE" {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(r.Header.Get("Destination") + "|" + r.Header.Get("Authorization")))
			return
		}
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer upstream.Close()

	status, body, _ := postDAV(map[string]any{
		"u": upstream.URL + "/dir/file.c",
		"m": "MOVE",
		"h": map[string]string{"Destination": "https://nas.local/new.c", "Authorization": "Basic abc"},
		"b": "payload",
	})
	if status != http.StatusCreated || string(body) != "https://nas.local/new.c|Basic abc" {
		t.Fatalf("MOVE passthrough = %d %s", status, body)
	}
	status, _, _ = postDAV(map[string]any{"u": upstream.URL + "/missing"})
	if status != http.StatusNotFound {
		t.Fatalf("404 passthrough = %d", status)
	}
	status, body, ct := postDAV(map[string]any{"u": upstream.URL + "/echo", "m": "PUT", "b": `{"a":1}`})
	if status != 200 || string(body) != `{"a":1}` || !strings.Contains(ct, "application/json") {
		t.Fatalf("PUT echo = %d %s %s", status, body, ct)
	}
}

func TestAPIProxyConfigured(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"path":"` + r.URL.RequestURI() + `","method":"` + r.Method + `"}`))
	}))
	defer upstream.Close()
	t.Setenv("TILEMCU_API_BASE", upstream.URL)

	_, srv := newTestServer(t)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/projects?x=1", strings.NewReader(`{"name":"demo"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("proxy status = %d", resp.StatusCode)
	}
	if string(body) != `{"path":"/api/projects?x=1","method":"POST"}` {
		t.Fatalf("proxy body = %s", body)
	}
}
