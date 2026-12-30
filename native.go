package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// WindowRec is one open shell window.
type WindowRec struct {
	ID    int
	Route string
	Win   *mygo.Window
}

// App is the TileMCU desktop shell: the loopback asset server plus the
// native capability bridge.
type App struct {
	mu      sync.Mutex
	port    int
	cwd     string
	root    string
	picked  map[string]struct{}
	windows []*WindowRec
	nextID  int
	args    []string
}

type nativeRequest struct {
	Capability string         `json:"capability"`
	Options    map[string]any `json:"options"`
	Window     int            `json:"window"`
}

func newApp(args []string) *App {
	return &App{
		picked: make(map[string]struct{}),
		nextID: 1,
		args:   append([]string(nil), args...),
	}
}

func (a *App) registerWindow(rec *WindowRec) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.windows = append(a.windows, rec)
}

func (a *App) removeWindow(id int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, rec := range a.windows {
		if rec.ID == id {
			a.windows = append(a.windows[:i], a.windows[i+1:]...)
			return
		}
	}
}

func (a *App) windowByID(id int) *WindowRec {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, rec := range a.windows {
		if rec.ID == id {
			return rec
		}
	}
	if len(a.windows) > 0 {
		return a.windows[0]
	}
	return nil
}

func (a *App) activeWindow() *WindowRec {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.windows) == 0 {
		return nil
	}
	return a.windows[0]
}

func (a *App) allWindows() []*WindowRec {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]*WindowRec(nil), a.windows...)
}

func (a *App) nativeCall(req nativeRequest) any {
	if req.Options == nil {
		req.Options = map[string]any{}
	}
	switch req.Capability {
	case "get-system-info":
		return map[string]any{"platform": platformName(), "dark": mygo.Theme.IsDark()}
	case "app-info":
		return map[string]any{
			"id":      appID,
			"name":    appName,
			"version": appVersion,
			"build":   appBuild,
			"argv":    append([]string{}, a.args...),
		}
	case "window-traffic-lights":
		return nil
	case "set-theme-source":
		return a.setThemeSource(optString(req.Options, "source"))
	case "window-control":
		return a.windowControl(req.Window, optString(req.Options, "action"))
	case "window-drag":
		return nil
	case "window-open":
		return a.windowOpen(req.Options)
	case "window-swap":
		return a.windowSwap(req.Window)
	case "window-resize":
		return a.windowResize(req.Window, req.Options)
	case "window-post":
		return a.windowPost(req.Window, req.Options)
	case "context-menu":
		return a.contextMenu(req.Window, req.Options)
	case "modal":
		return a.modal(req.Window, req.Options)
	case "notify":
		return a.notify(req.Options)
	case "set-window-title":
		return a.setWindowTitle(req.Options)
	case "clipboard-read":
		return mygo.Clipboard.ReadText()
	case "clipboard-write":
		mygo.Clipboard.WriteText(optString(req.Options, "text"))
		return true
	case "fs-authorize-root":
		return a.authorizeRoot(optString(req.Options, "path"))
	case "fs-pick-directory":
		return a.pickDirectory(req.Window, optString(req.Options, "title"))
	case "fs-pick-file":
		return a.pickFile(req.Window, req.Options)
	case "fs-list":
		return a.fsList(optString(req.Options, "path"))
	case "fs-read":
		return a.fsRead(optString(req.Options, "path"))
	case "fs-write":
		return a.fsWrite(optString(req.Options, "path"), optString(req.Options, "content"))
	case "fs-mkdir":
		return a.fsMkdir(optString(req.Options, "path"))
	case "fs-rename":
		return a.fsRename(optString(req.Options, "from"), optString(req.Options, "to"))
	case "fs-remove":
		return a.fsRemove(optString(req.Options, "path"))
	case "open-external":
		url := optString(req.Options, "url")
		if !(strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") ||
			strings.HasPrefix(url, "mailto:") || strings.HasPrefix(url, "tel:")) {
			return false
		}
		if err := mygo.Shell.OpenExternal(url); err != nil {
			return false
		}
		return true
	default:
		return nil
	}
}

func (a *App) setThemeSource(source string) any {
	var src mygo.ThemeSource
	switch source {
	case "dark":
		src = mygo.ThemeDark
	case "light":
		src = mygo.ThemeLight
	case "system":
		src = mygo.ThemeSystem
	default:
		return nil
	}
	mygo.Theme.SetSource(src)
	return map[string]any{"ok": true, "dark": mygo.Theme.IsDark()}
}

func (a *App) windowControl(windowID int, action string) any {
	rec := a.windowByID(windowID)
	if rec == nil || rec.Win == nil {
		return nil
	}
	win := rec.Win
	switch action {
	case "minimize":
		win.Minimize()
	case "maximize":
		win.Maximize()
	case "unmaximize":
		win.Unmaximize()
	case "toggle-maximize":
		win.ToggleMaximize()
	case "fullscreen":
		win.SetFullScreen(!win.IsFullScreen())
	case "always-on-top":
		win.SetAlwaysOnTop(!win.IsAlwaysOnTop())
	case "hide":
		win.Hide()
	case "show":
		win.Show()
	case "focus":
		win.Focus()
	case "drag":
		return map[string]any{"ok": true}
	case "close":
		time.AfterFunc(60*time.Millisecond, func() {
			win.Close()
		})
		return map[string]any{"closing": true}
	default:
		return nil
	}
	return map[string]any{
		"maximized":   win.IsMaximized(),
		"fullscreen":  win.IsFullScreen(),
		"alwaysOnTop": win.IsAlwaysOnTop(),
		"visible":     win.IsVisible(),
	}
}

func normalizeRoute(route string) string {
	route = strings.TrimSpace(route)
	if route == "" {
		return "/"
	}
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	return route
}

func (a *App) windowOpen(options map[string]any) any {
	route := normalizeRoute(optString(options, "route"))
	title := optString(options, "title")
	width := int(optNumber(options, "width", 440))
	height := int(optNumber(options, "height", 640))
	alwaysOnTop := optBool(options, "alwaysOnTop")
	if width < 100 || width > 3840 {
		width = 440
	}
	if height < 100 || height > 2160 {
		height = 640
	}

	for _, rec := range a.allWindows() {
		if rec.Route == route && rec.Win != nil {
			rec.Win.Focus()
			return map[string]any{"ok": true, "opened": false, "route": route}
		}
	}
	id, _, win := a.createChildWindow(route, title, width, height, alwaysOnTop)
	if win == nil {
		return map[string]any{"ok": false, "opened": false, "route": route}
	}
	win.Focus()
	return map[string]any{"ok": true, "opened": true, "route": route, "id": id}
}

func (a *App) windowSwap(from int) any {
	var oldWin *mygo.Window
	for _, rec := range a.allWindows() {
		if rec.ID == from {
			oldWin = rec.Win
		}
		if rec.Route == "/" && rec.Win != nil && rec.ID != from {
			rec.Win.Focus()
			if oldWin != nil {
				time.AfterFunc(300*time.Millisecond, func() { oldWin.Close() })
			}
			return map[string]any{"ok": true}
		}
	}

	if oldWin == nil {
		// No window to swap from; make sure the editor exists.
		exists := false
		for _, rec := range a.allWindows() {
			if rec.Route == "/" && rec.Win != nil {
				rec.Win.Focus()
				exists = true
				break
			}
		}
		if exists {
			return map[string]any{"ok": true}
		}
	}

	rec, win := a.newWindow("/", appName, 1440, 900, false, true)
	if win == nil {
		return map[string]any{"ok": false}
	}
	if icon, err := readAsset("public/social/icon.png"); err == nil {
		_ = win.SetIcon(icon)
	}
	a.registerWindow(rec)
	win.Focus()
	if oldWin != nil {
		time.AfterFunc(400*time.Millisecond, func() { oldWin.Close() })
	}
	return map[string]any{"ok": true}
}

func (a *App) windowResize(windowID int, options map[string]any) any {
	rec := a.windowByID(windowID)
	if rec == nil || rec.Win == nil {
		return map[string]any{"ok": false}
	}
	win := rec.Win
	resizable, hasResizable := options["resizable"]
	if hasResizable {
		if b, ok := resizable.(bool); ok {
			win.SetResizable(b)
		}
	} else {
		win.SetResizable(false)
	}
	width := int(optNumber(options, "width", 0))
	height := int(optNumber(options, "height", 0))
	if width > 0 && height > 0 {
		win.SetMinimumSize(0, 0)
		win.SetContentSize(width, height)
	}
	return map[string]any{"ok": true}
}

func (a *App) windowPost(from int, options map[string]any) any {
	channel := optString(options, "channel")
	if channel == "" {
		return false
	}
	payload := options["payload"]
	data := map[string]any{
		"channel": channel,
		"payload": payload,
		"from":    from,
		"at":      time.Now().UnixMilli(),
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}
	script := fmt.Sprintf(
		"window.dispatchEvent(new CustomEvent('rosetack:window-event', { detail: %s }));",
		string(raw),
	)
	sent := false
	for _, rec := range a.allWindows() {
		if rec.ID == from || rec.Win == nil {
			continue
		}
		page := rec.Win.Page()
		if page == nil {
			continue
		}
		if _, err := page.Eval(script); err == nil {
			sent = true
		}
	}
	return sent
}

// contextMenu shows a native context menu at the requested page coordinates
// and answers with the clicked item's id, or null when dismissed.
func (a *App) contextMenu(windowID int, options map[string]any) any {
	raw, ok := options["items"].([]any)
	if !ok || len(raw) == 0 {
		return nil
	}
	rec := a.windowByID(windowID)
	if rec == nil || rec.Win == nil {
		return nil
	}
	result := make(chan string, 1)
	var items []*mygo.MenuItem
	for i, entry := range raw {
		if i >= 100 {
			break
		}
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if optBool(m, "separator") {
			items = append(items, mygo.Separator())
			continue
		}
		label := truncateRunes(strings.TrimSpace(optString(m, "label")), 120)
		if label == "" {
			continue
		}
		id := truncateRunes(optString(m, "id"), 64)
		if id == "" {
			id = truncateRunes(label, 64)
		}
		item := &mygo.MenuItem{
			ID:       id,
			Label:    label,
			Disabled: optBool(m, "disabled"),
		}
		if optBool(m, "checked") {
			item.Type = mygo.MenuItemCheckbox
			item.Checked = true
		}
		captured := id
		item.Click = func(*mygo.MenuItem, *mygo.Window) {
			select {
			case result <- captured:
			default:
			}
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil
	}
	menu := mygo.NewMenu(items)
	x := int(optNumber(options, "x", 0))
	y := int(optNumber(options, "y", 0))
	menu.PopupAt(rec.Win, x, y)
	select {
	case id := <-result:
		return id
	default:
		return nil
	}
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func (a *App) modal(windowID int, options map[string]any) any {
	title := optString(options, "title")
	if title == "" {
		title = appName
	}
	message := optString(options, "message")
	buttons := optStrings(options["buttons"])
	if len(buttons) == 0 {
		buttons = []string{"OK", "Cancel"}
	}
	if len(buttons) > 6 {
		buttons = buttons[:6]
	}
	var parent *mygo.Window
	if rec := a.windowByID(windowID); rec != nil {
		parent = rec.Win
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:        parent,
		Title:         title,
		Message:       message,
		Buttons:       buttons,
		DefaultButton: 0,
		CancelButton:  len(buttons) - 1,
	})
	if err != nil {
		return false
	}
	return len(buttons) > 0 && res.Button == 0
}

func (a *App) notify(options map[string]any) any {
	title := optString(options, "title")
	if title == "" {
		title = appName
	}
	body := optString(options, "body")
	if err := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show(); err != nil {
		return false
	}
	return true
}

func (a *App) setWindowTitle(options map[string]any) any {
	from := int(optNumber(options, "from", 1))
	title := optString(options, "title")
	rec := a.windowByID(from)
	if rec == nil || rec.Win == nil {
		return false
	}
	rec.Win.SetTitle(title)
	return true
}

func (a *App) windowForID(id int) *mygo.Window {
	rec := a.windowByID(id)
	if rec == nil {
		return nil
	}
	return rec.Win
}

func (a *App) pickDirectory(windowID int, title string) any {
	if title == "" {
		title = "选择工作区文件夹"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    a.windowForID(windowID),
		Title:     title,
		Directory: true,
		Multiple:  false,
	})
	if err != nil || len(paths) == 0 {
		return nil
	}
	if canonical, err := canonicalPath(paths[0]); err == nil {
		a.setRoot(canonical)
	}
	return paths
}

func (a *App) pickFile(windowID int, options map[string]any) any {
	title := optString(options, "title")
	if title == "" {
		title = "打开文件"
	}
	var filters []mygo.FileFilter
	if raw, ok := options["filters"].([]any); ok {
		for _, item := range raw {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name := optString(m, "name")
			if name == "" {
				name = "Files"
			}
			exts := optStrings(m["extensions"])
			if len(exts) == 0 {
				exts = []string{"*"}
			}
			if len(exts) > 32 {
				exts = exts[:32]
			}
			filters = append(filters, mygo.FileFilter{Name: name, Extensions: exts})
		}
	}
	if len(filters) == 0 {
		filters = []mygo.FileFilter{{Name: "All Files", Extensions: []string{"*"}}}
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   a.windowForID(windowID),
		Title:    title,
		Multiple: optBool(options, "multi"),
		Filters:  filters,
	})
	if err != nil || len(paths) == 0 {
		return nil
	}
	for _, p := range paths {
		if canonical, err := canonicalPath(p); err == nil {
			a.mu.Lock()
			a.picked[canonical] = struct{}{}
			a.mu.Unlock()
		}
	}
	return paths
}

func (a *App) authorizeRoot(path string) bool {
	if path == "" {
		return false
	}
	canonical, err := canonicalPath(path)
	if err != nil {
		return false
	}
	info, err := os.Stat(canonical)
	if err != nil || !info.IsDir() {
		return false
	}
	a.setRoot(canonical)
	return true
}

func (a *App) setRoot(root string) {
	a.mu.Lock()
	a.root = root
	a.mu.Unlock()
}

func (a *App) getRoot() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.root
}

// allowPath resolves symlinks on the deepest existing ancestor and verifies
// that the result stays inside the authorized workspace root (or is one of the
// exact files the user chose in a native picker).
func (a *App) allowPath(path string) (string, bool) {
	if strings.TrimSpace(path) == "" {
		return "", false
	}
	resolved, err := resolveExistingAncestor(path)
	if err != nil {
		return "", false
	}
	a.mu.Lock()
	root := a.root
	picked := make([]string, 0, len(a.picked))
	for p := range a.picked {
		picked = append(picked, p)
	}
	a.mu.Unlock()

	if root != "" {
		if pathWithin(root, resolved) {
			return resolved, true
		}
		return "", false
	}
	for _, p := range picked {
		if samePath(p, resolved) {
			return resolved, true
		}
	}
	return "", false
}

func (a *App) fsList(path string) any {
	canonical, ok := a.allowPath(path)
	if !ok {
		return nil
	}
	entries, err := os.ReadDir(canonical)
	if err != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		full := filepath.Join(canonical, entry.Name())
		info, err := os.Stat(full)
		if err != nil {
			info, err = entry.Info()
			if err != nil {
				continue
			}
		}
		out = append(out, map[string]any{
			"name":  entry.Name(),
			"path":  full,
			"isDir": info.IsDir(),
			"size":  info.Size(),
			"mtime": info.ModTime().UnixMilli(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]["name"].(string)) < strings.ToLower(out[j]["name"].(string))
	})
	return out
}

func (a *App) fsRead(path string) any {
	canonical, ok := a.allowPath(path)
	if !ok {
		return nil
	}
	data, err := os.ReadFile(canonical)
	if err != nil {
		return nil
	}
	return string(data)
}

func (a *App) fsWrite(path, content string) bool {
	canonical, ok := a.allowPath(path)
	if !ok {
		return false
	}
	dir := filepath.Dir(canonical)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(canonical); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(canonical)+".*.tmp")
	if err != nil {
		return false
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return false
	}
	if err := tmp.Chmod(mode); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		return false
	}
	if err := tmp.Close(); err != nil {
		return false
	}
	if err := os.Rename(tmpName, canonical); err != nil {
		return false
	}
	cleanup = false
	return true
}

func (a *App) fsMkdir(path string) bool {
	canonical, ok := a.allowPath(path)
	if !ok {
		return false
	}
	return os.MkdirAll(canonical, 0o755) == nil
}

func (a *App) fsRename(from, to string) bool {
	fromPath, ok := a.allowPath(from)
	if !ok {
		return false
	}
	toPath, ok := a.allowPath(to)
	if !ok {
		return false
	}
	root := a.getRoot()
	if root != "" && (samePath(fromPath, root) || samePath(toPath, root)) {
		return false
	}
	if samePath(fromPath, toPath) {
		return false
	}
	if _, err := os.Lstat(fromPath); err != nil {
		return false
	}
	if _, err := os.Lstat(toPath); err == nil {
		return false
	}
	return os.Rename(fromPath, toPath) == nil
}

func (a *App) fsRemove(path string) bool {
	canonical, ok := a.allowPath(path)
	if !ok {
		return false
	}
	if root := a.getRoot(); root != "" && samePath(canonical, root) {
		return false
	}
	info, err := os.Lstat(canonical)
	if err != nil {
		return false
	}
	if info.IsDir() {
		return os.RemoveAll(canonical) == nil
	}
	return os.Remove(canonical) == nil
}

func canonicalPath(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errors.New("empty path")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	return filepath.Clean(abs), nil
}

func resolveExistingAncestor(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errors.New("empty path")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	cur := abs
	var suffix []string
	for {
		real, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				real = filepath.Join(real, suffix[i])
			}
			return filepath.Clean(real), nil
		}
		if _, statErr := os.Lstat(cur); statErr == nil {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		suffix = append(suffix, filepath.Base(cur))
		cur = parent
	}
}

func samePath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func pathWithin(root, p string) bool {
	r := filepath.Clean(root)
	pp := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		r = strings.ToLower(r)
		pp = strings.ToLower(pp)
	}
	rel, err := filepath.Rel(r, pp)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

func optString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return fmt.Sprintf("%g", t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

func optBool(m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok {
		return false
	}
	b, _ := v.(bool)
	return b
}

func optNumber(m map[string]any, key string, fallback float64) float64 {
	v, ok := m[key]
	if !ok || v == nil {
		return fallback
	}
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		if f, err := t.Float64(); err == nil {
			return f
		}
	case string:
		var f float64
		if _, err := fmt.Sscanf(t, "%g", &f); err == nil {
			return f
		}
	}
	return fallback
}

func optStrings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		if ss, ok := v.([]string); ok {
			return append([]string(nil), ss...)
		}
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
