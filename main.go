package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func isTileProjectFile(path string) bool {
	low := strings.ToLower(path)
	return strings.HasSuffix(low, TileMCUFileExtension)
}

func isImportableSourceFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".c", ".h", ".cpp", ".hpp", ".cc", ".hh", ".cxx", ".ino":
		return true
	}
	return false
}

//go:embed assets/icon.png
var iconPNG []byte

//go:embed assets/icon.svg
var iconSVG []byte

// brandLogo is the old M-circuit mark from the Tauri build. The SVG is kept as
// a vector source so the header logo stays razor-sharp at any DPI/zoom; the
// PNG is only a fallback if the SVG fails to parse.
var brandLogo ui.ImageSource

func init() {
	if svg, err := ui.ParseSVG(iconSVG); err == nil {
		brandLogo = svg
	} else if b, err := ui.DecodeBitmap(iconPNG); err == nil {
		brandLogo = b
	}
}

// appVersion is the current TileMCU project version. Packaging scripts may
// override it at link time with -ldflags "-X main.appVersion=<version>".
var appVersion = "0.0.1"

const appTitle = "TileMCU · 使用指南"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-version":
			fmt.Printf("TileMCU %s\n", appVersion)
			return
		}
	}
	if code := runHeadless(os.Args[1:]); code >= 0 {
		os.Exit(code)
	}
	app := newApp()
	var queued []string
	for _, arg := range os.Args[1:] {
		if st, err := os.Stat(arg); err == nil {
			_ = st
			queued = append(queued, arg)
		}
	}

	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           appTitle,
			Width:           1440,
			Height:          900,
			MinWidth:        1180,
			MinHeight:       720,
			StateKey:        "tilemcu-native-main",
			BackgroundColor: "light-dark(#eef2f8, #070b12)",
			Content:         ui.View(app.view),
		})
		if len(iconPNG) > 0 {
			_ = app.win.SetIcon(iconPNG)
		}
		app.win.OnClose(func(e *mygo.CloseEvent) {
			if app.forceClose || !app.projectDirty {
				// Clean projects never have unsaved work worth recovering; make
				// sure a stale recovery draft is not mistaken for a crash next time.
				if !app.projectDirty {
					app.clearAutoSaveDraft()
				}
				return
			}
			e.PreventDefault()
			app.guardUnsaved("退出 TileMCU（未保存的修改将丢失）", func() {
				app.clearAutoSaveDraft()
				app.forceClose = true
				if app.win != nil {
					app.win.Close()
				}
			})
		})
		app.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			if len(e.Paths) == 0 {
				return
			}
			p := e.Paths[0]
			st, err := os.Stat(p)
			if err != nil {
				app.toast("无法读取拖入路径：" + err.Error())
				return
			}
			if st.IsDir() {
				if app.dialogBusy {
					app.toast("已有导入 / 导出任务正在进行，请稍候")
					return
				}
				app.beginImport(p)
			} else if isTileProjectFile(p) {
				if app.dialogBusy {
					app.toast("已有任务正在进行，请稍候")
					return
				}
				app.beginOpenProject(p)
			} else if isImportableSourceFile(p) {
				if app.dialogBusy {
					app.toast("已有任务正在进行，请稍候")
					return
				}
				app.beginImportFile(p)
			} else {
				app.lastImportDir = filepath.Dir(p)
				app.leftTab = 2
				app.status = "检测到文件：" + p + "。拖入文件夹可导入整个工程，拖入 .tilemcu 可打开工程，或在「源码」页添加此文件。"
			}
		})
		if len(queued) > 0 {
			first := queued[0]
			app.lastImportDir = filepath.Dir(first)
			st, err := os.Stat(first)
			if err == nil {
				if st.IsDir() {
					app.beginImport(first)
				} else if isTileProjectFile(first) {
					app.beginOpenProject(first)
				} else if isImportableSourceFile(first) {
					app.beginImportFile(first)
				}
			}
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
