package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	appName    = "TileMCU"
	appVersion = "0.1.0"
	appBuild   = 1
	appID      = "dev.tilemcu.app"
)

const (
	defaultPort    = 47990
	portSearchSize = 10
)

//go:embed all:web/dist
var webFS embed.FS

var webContent fs.FS

func init() {
	sub, err := fs.Sub(webFS, "web/dist")
	if err != nil {
		panic(err)
	}
	webContent = sub
}

func main() {
	app := newApp(os.Args)
	if abs, err := filepath.Abs(""); err == nil {
		app.cwd = abs
	}

	ln, port, err := listenLocal()
	if err != nil {
		log.Fatalf("tilemcu: cannot listen on loopback: %v", err)
	}
	app.port = port
	server := &http.Server{Handler: app}
	go func() {
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("tilemcu: http server stopped: %v", err)
		}
	}()

	mygo.App.SetName(appName)
	mygo.App.SetVersion(appVersion)
	mygo.App.SetLanguages("zh-Hans")

	mygo.App.WhenReady(func() {
		if !mygo.WebViewAvailable() {
			showOfflineWindow()
			return
		}
		app.createMainWindow()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("tilemcu: %v", err)
	}
}

// listenLocal binds 127.0.0.1 on the stable default port, falling back to the
// next ports in a small fixed range so the origin (and therefore stored
// workspace state) stays predictable across restarts.
func listenLocal() (net.Listener, int, error) {
	var lastErr error
	for i := 0; i < portSearchSize; i++ {
		port := defaultPort + i
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return ln, port, nil
		}
		lastErr = err
	}
	return nil, 0, lastErr
}

func (a *App) createMainWindow() {
	rec, win := a.newWindow("/", appName, 1440, 900, false, true)
	if win == nil {
		return
	}
	if icon, err := fs.ReadFile(webContent, "public/social/icon.png"); err == nil {
		_ = win.SetIcon(icon)
	}
	a.registerWindow(rec)
}

func (a *App) createChildWindow(route, title string, width, height int, alwaysOnTop bool) (int, *WindowRec, *mygo.Window) {
	rec, win := a.newWindow(route, title, width, height, alwaysOnTop, false)
	if win == nil {
		return 0, nil, nil
	}
	a.registerWindow(rec)
	return rec.ID, rec, win
}

func (a *App) newWindow(route, title string, width, height int, alwaysOnTop, isMain bool) (*WindowRec, *mygo.Window) {
	if route == "" {
		route = "/"
	}
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	if title == "" {
		title = appName
	}
	if width <= 0 {
		width = 1440
	}
	if height <= 0 {
		height = 900
	}

	a.mu.Lock()
	id := a.nextID
	a.nextID++
	a.mu.Unlock()

	opts := mygo.WindowOptions{
		Title:           title,
		URL:             a.routeURL(route),
		Width:           width,
		Height:          height,
		AlwaysOnTop:     alwaysOnTop,
		BackgroundColor: "#070b12",
		Page: mygo.PageOptions{
			PreloadScript: preloadScript(id),
		},
	}
	if isMain {
		opts.MinWidth = 1024
		opts.MinHeight = 680
		opts.StateKey = "tilemcu-main-window"
	}
	win := mygo.NewWindow(opts)
	if win == nil {
		return nil, nil
	}
	rec := &WindowRec{ID: id, Route: route, Win: win}
	win.OnClosed(func() {
		a.removeWindow(id)
	})
	return rec, win
}

func preloadScript(windowID int) string {
	return fmt.Sprintf(
		"window.__MCU_DESKTOP__ = true; window.__TILEMCU__ = true; window.__rosetackWindowId = %d;",
		windowID,
	)
}

func (a *App) routeURL(route string) string {
	if route == "" {
		route = "/"
	}
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	return fmt.Sprintf("http://127.0.0.1:%d%s", a.port, route)
}

func showOfflineWindow() {
	mygo.NewWindow(mygo.WindowOptions{
		Title:           appName,
		Width:           680,
		Height:          420,
		BackgroundColor: "#070b12",
		Content: ui.View(func(c *ui.Context) {
			ui.Column(c).Fill().Center().Gap(14).Children(func() {
				ui.Text(c, appName).FontSize(30).Bold()
				ui.Text(c, "未检测到 Microsoft Edge WebView2 Runtime，无法显示软件界面。").FontSize(15)
				ui.Text(c, "请安装 WebView2 后重新打开 TileMCU。").FontSize(14)
				if ui.PrimaryButton(c, "打开 WebView2 下载页面").Clicked() {
					_ = mygo.Shell.OpenExternal("https://developer.microsoft.com/microsoft-edge/webview2/")
				}
			})
		}),
	})
}

func platformName() string {
	switch runtime.GOOS {
	case "windows":
		return "win"
	case "darwin":
		return "mac"
	default:
		return runtime.GOOS
	}
}
