//go:build !js

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	defaultWebPort = 8080
	webEntryFile   = "tilemcu.wasm"
	webEntryGZFile = "tilemcu.wasm.gz"
)

// runHeadless starts the browser/WASM build of TileMCU behind a tiny local HTTP
// server. It returns -1 when the command line does not request headless mode,
// otherwise the process exit code.
func runHeadless(args []string) int {
	if !hasHeadlessFlag(args) {
		return -1
	}
	fs := flag.NewFlagSet("tilemcu", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	port := fs.Int("port", defaultWebPort, "listen port (falls back to next free port; 0 picks a free one)")
	host := fs.String("host", "127.0.0.1", "listen host")
	webDir := fs.String("web-dir", "", "folder containing index.html, wasm_exec.js and tilemcu.wasm")
	open := fs.Bool("open", true, "open the link in the default browser")
	noOpen := fs.Bool("no-open", false, "do not open a browser")
	showHelp := fs.Bool("help", false, "show headless help")
	_ = fs.Bool("headless", false, "start the browser/WASM server")
	_ = fs.Bool("web", false, "start the browser/WASM server")
	_ = fs.Bool("serve", false, "start the browser/WASM server")
	// Flags may appear before or after the mode switch; filter the mode switch
	// itself out so the flag package sees the rest.
	var rest []string
	for _, a := range args {
		switch a {
		case "--headless", "-headless", "--web", "-web", "--serve", "-serve":
			continue
		}
		rest = append(rest, a)
	}
	if err := fs.Parse(rest); err != nil {
		fmt.Fprintln(os.Stderr, "TileMCU 无头模式参数错误："+err.Error())
		return 2
	}
	if *showHelp {
		fmt.Println("用法：tilemcu.exe --headless [--port 8080] [--host 127.0.0.1] [--web-dir web] [--no-open]")
		return 0
	}

	dir, err := resolveWebDir(*webDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "TileMCU 无头模式启动失败："+err.Error())
		return 1
	}
	entry := filepath.Join(dir, webEntryFile)
	if st, err := os.Stat(entry); err != nil || st.IsDir() {
		// EdgeOne Pages 等静态托管限制单文件 25MB，部署目录只保留压缩核心模块。
		gzEntry := filepath.Join(dir, webEntryGZFile)
		if gzSt, gzErr := os.Stat(gzEntry); gzErr != nil || gzSt.IsDir() {
			fmt.Fprintf(os.Stderr, "TileMCU 无头模式启动失败：在 %s 找不到 %s 或 %s。请先运行 .\\build.ps1 生成 web 资源。\n", dir, webEntryFile, webEntryGZFile)
			return 1
		}
		entry = gzEntry
	}

	ln, actualPort, err := listenHeadless(*host, *port)
	if err != nil {
		fmt.Fprintln(os.Stderr, "TileMCU 无头模式监听失败："+err.Error())
		return 1
	}
	displayHost := *host
	if displayHost == "" || displayHost == "0.0.0.0" || displayHost == "::" || displayHost == "[::]" {
		displayHost = "127.0.0.1"
	}
	// net.JoinHostPort already adds the port and keeps IPv6 brackets.
	url := "http://" + net.JoinHostPort(displayHost, strconv.Itoa(actualPort)) + "/"
	urlFile := writeWebURLFile(url, dir)
	fmt.Printf("TileMCU Web 已启动：%s\n", url)
	if urlFile != "" {
		fmt.Printf("链接已写入：%s\n", urlFile)
	}
	fmt.Println("按 Ctrl+C 停止服务。")

	handler := newWebHandler(dir, entry)
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	if *open && !*noOpen {
		openBrowser(url)
	}
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "TileMCU Web 服务异常退出："+err.Error())
		return 1
	}
	return 0
}

func hasHeadlessFlag(args []string) bool {
	for _, a := range args {
		switch a {
		case "--headless", "-headless", "--web", "-web", "--serve", "-serve":
			return true
		}
	}
	return false
}

func resolveWebDir(explicit string) (string, error) {
	var candidates []string
	if strings.TrimSpace(explicit) != "" {
		candidates = append(candidates, explicit)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(exeDir, "web"), filepath.Join(exeDir, "dist", "web"))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "web"), filepath.Join(wd, "dist", "web"))
	}
	for _, c := range candidates {
		if abs, err := filepath.Abs(c); err == nil {
			if st, err := os.Stat(filepath.Join(abs, "index.html")); err == nil && !st.IsDir() {
				return abs, nil
			}
		}
	}
	if len(candidates) > 0 {
		return "", fmt.Errorf("找不到 web 资源目录（已尝试 %s）；请先运行 build.ps1 构建浏览器版", strings.Join(candidates, "、"))
	}
	return "", errors.New("找不到 web 资源目录")
}

func listenHeadless(host string, port int) (net.Listener, int, error) {
	if port < 0 || port > 65535 {
		return nil, 0, fmt.Errorf("端口超出范围：%d", port)
	}
	if port == 0 {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			return nil, 0, err
		}
		return ln, ln.Addr().(*net.TCPAddr).Port, nil
	}
	var lastErr error
	for p := port; p <= 65535; p++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
		if err == nil {
			return ln, p, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用端口")
	}
	return nil, 0, lastErr
}

func writeWebURLFile(url, webDir string) string {
	var paths []string
	if dir := tileMCUConfigDir(); dir != "" {
		paths = append(paths, filepath.Join(dir, "web-url.txt"))
	}
	paths = append(paths, filepath.Join(webDir, "web-url.txt"))
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			continue
		}
		if err := os.WriteFile(p, []byte(url+"\n"), 0o644); err == nil {
			return p
		}
	}
	return ""
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("无法自动打开浏览器：%v", err)
	}
}

func isLoopbackOrIPHost(hostport string) bool {
	host := strings.TrimSpace(hostport)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	return net.ParseIP(host) != nil
}

func newWebHandler(dir, entry string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 浏览器访问本地服务时 Host 必须是 localhost 或 IP 字面量，避免恶意域名
		// 通过 DNS Rebinding 以同源身份读取本地页面或调用本地 AI 代理。
		if !isLoopbackOrIPHost(r.Host) {
			http.Error(w, "invalid host", http.StatusForbidden)
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		if strings.Contains(clean, "..") {
			http.Error(w, "bad path", http.StatusBadRequest)
			return
		}
		if clean == "/api/ai/chat" {
			handleWebAIProxy(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch clean {
		case "/", "/index.html":
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		case "/" + webEntryFile:
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "application/wasm")
		case "/" + webEntryGZFile:
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "application/gzip")
		case "/wasm_exec.js":
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		if clean == "/"+webEntryFile || clean == "/"+webEntryGZFile {
			http.ServeFile(w, r, filepath.Join(dir, strings.TrimPrefix(clean, "/")))
			return
		}
		files.ServeHTTP(w, r)
	})
}

// handleWebAIProxy relays the browser build's built-in AI requests through the
// public protected proxy from the local server, avoiding the browser's
// cross-origin preflight and keeping the upstream key out of local binaries.
// Custom user endpoints never pass through here.
func handleWebAIProxy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeWebAIError(w, http.StatusMethodNotAllowed, "仅支持 POST 请求")
		return
	}
	for _, raw := range []string{r.Header.Get("Origin"), r.Header.Get("Referer")} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if raw == "null" {
			writeWebAIError(w, http.StatusForbidden, "仅允许同源页面访问")
			return
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
			writeWebAIError(w, http.StatusForbidden, "仅允许同源页面访问")
			return
		}
	}
	rawAuth := strings.TrimSpace(r.Header.Get("Authorization"))
	cloudToken := ""
	if len(rawAuth) > 7 && strings.EqualFold(rawAuth[:7], "Bearer ") {
		cloudToken = strings.TrimSpace(rawAuth[7:])
	}
	if cloudToken == "" {
		writeWebAIError(w, http.StatusUnauthorized, "请先登录 TileMCU 账号后再使用内置 AI")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1024*1024+1))
	if err != nil || len(bytes.TrimSpace(body)) == 0 {
		writeWebAIError(w, http.StatusBadRequest, "请求内容为空")
		return
	}
	if len(body) > 1024*1024 {
		writeWebAIError(w, http.StatusRequestEntityTooLarge, "请求内容超过 1MB 限制")
		return
	}
	model := "builtin"
	var parsed struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(body, &parsed) == nil && strings.TrimSpace(parsed.Model) != "" {
		model = strings.TrimSpace(parsed.Model)
	}
	upstream := aiProxyEndpointLabel(aiProxyEndpoint)
	started := time.Now()
	status, respBody, err := aiChatHTTPPostAuth(r.Context(), aiProxyEndpoint, "", body, true, cloudToken)
	elapsed := time.Since(started)
	if err != nil {
		clientGone := r.Context().Err() != nil
		if clientGone {
			writeWebAIProxyLog("代理请求被客户端中断 upstream=%s model=%s elapsed=%s err=%v", upstream, model, elapsed.Round(time.Millisecond), err)
			writeWebAIError(w, http.StatusBadGateway, "AI 请求已取消")
			return
		}
		writeWebAIProxyLog("代理请求失败 upstream=%s model=%s elapsed=%s err=%v", upstream, model, elapsed.Round(time.Millisecond), err)
		if isAIProxyTimeoutError(err) {
			writeWebAIError(w, http.StatusGatewayTimeout, fmt.Sprintf("内置 AI 接口等待超过 %d 秒仍未返回，请重试或在 AI 设置中换用更快模型（详见日志 %s）", int(webAIProxyTimeout.Seconds()), aiProxyLogPath()))
			return
		}
		short := sanitizeAIProxyLogText(err.Error(), "", 180)
		writeWebAIError(w, http.StatusBadGateway, fmt.Sprintf("内置 AI 服务暂时不可用：%s（详见日志 %s）", short, aiProxyLogPath()))
		return
	}
	if status < 200 || status >= 300 {
		writeWebAIProxyLog("上游返回非 2xx upstream=%s model=%s status=%d elapsed=%s body=%s", upstream, model, status, elapsed.Round(time.Millisecond), sanitizeAIProxyLogText(string(respBody), "", 300))
	} else {
		writeWebAIProxyLog("代理完成 upstream=%s model=%s status=%d elapsed=%s", upstream, model, status, elapsed.Round(time.Millisecond))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if status <= 0 {
		status = http.StatusBadGateway
	}
	w.WriteHeader(status)
	_, _ = w.Write(respBody)
}

// webAIProxyTimeout is slightly longer than the browser-side request budget so
// the WASM client reports its own detailed timeout instead of the local proxy
// cutting long layout generations off at 75 seconds.
const webAIProxyTimeout = aiRequestTimeout + 5*time.Second

func isAIProxyTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func aiProxyLogPath() string {
	return filepath.Join(tileMCUConfigDir(), "logs", "ai.log")
}

func writeWebAIProxyLog(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	log.Printf("AI 代理：%s", msg)
	dir := filepath.Dir(aiProxyLogPath())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(aiProxyLogPath(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), msg)
}

func aiProxyEndpointLabel(endpoint string) string {
	if u, err := url.Parse(strings.TrimSpace(endpoint)); err == nil && u.Host != "" {
		return u.Host
	}
	return "builtin-endpoint"
}

func sanitizeAIProxyLogText(s, key string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if key != "" {
		s = strings.ReplaceAll(s, key, "***")
	}
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	r := []rune(s)
	if maxRunes > 0 && len(r) > maxRunes {
		s = string(r[:maxRunes]) + "…"
	}
	return s
}

func writeWebAIError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"error":{"message":%q}}`, message)
}
