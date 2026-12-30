package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/icon.png
var iconPNG []byte

const appTitle = "TileMCU · 测试用例上手指南（原生版）"

func main() {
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
			BackgroundColor: "light-dark(#f4f7fb, #0b1118)",
			Content:         ui.View(app.view),
		})
		if len(iconPNG) > 0 {
			_ = app.win.SetIcon(iconPNG)
		}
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
				app.dialogBusy = true
				app.beginImport(p)
			} else {
				app.lastImportDir = filepath.Dir(p)
				app.leftTab = 2
				app.status = "检测到文件：" + p + "。导入整个工程请拖入文件夹，或在「源码」页添加此文件。"
			}
		})
		if len(queued) > 0 {
			app.lastImportDir = queued[0]
			st, err := os.Stat(queued[0])
			if err == nil && st.IsDir() {
				app.dialogBusy = true
				app.beginImport(queued[0])
			}
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}