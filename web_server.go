//go:build !js

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	defaultWebPort = 17890
	webEntryFile   = "tilemcu.wasm"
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
	port := fs.Int("port", defaultWebPort, "listen port (0 picks a free one)")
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
		fmt.Println("用法：tilemcu.exe --headless [--port 17890] [--host 127.0.0.1] [--web-dir web] [--no-open]")
		return 0
	}

	dir, err := resolveWebDir(*webDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "TileMCU 无头模式启动失败："+err.Error())
		return 1
	}
	entry := filepath.Join(dir, webEntryFile)
	if st, err := os.Stat(entry); err != nil || st.IsDir() {
		fmt.Fprintf(os.Stderr, "TileMCU 无头模式启动失败：在 %s 找不到 %s。请先运行 .\\build.ps1 生成 web 资源。\n", dir, webEntryFile)
		return 1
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
	if port != 0 && port != defaultWebPort {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			return nil, 0, err
		}
		return ln, port, nil
	}
	if port == 0 {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			return nil, 0, err
		}
		return ln, ln.Addr().(*net.TCPAddr).Port, nil
	}
	var lastErr error
	for p := port; p < port+20 && p < 65535; p++ {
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

func newWebHandler(dir, entry string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		clean := filepath.Clean("/" + r.URL.Path)
		if strings.Contains(clean, "..") {
			http.Error(w, "bad path", http.StatusBadRequest)
			return
		}
		switch clean {
		case "/", "/index.html":
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		case "/" + webEntryFile:
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "application/wasm")
		case "/wasm_exec.js":
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		if clean == "/"+webEntryFile {
			http.ServeFile(w, r, entry)
			return
		}
		files.ServeHTTP(w, r)
	})
}
