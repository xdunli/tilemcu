package app

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// startJLCImport 打开文件夹选择器并解析嘉立创EDA工程（默认面向专业版 .eprj3）。
func (a *App) startJLCImport() {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	if isBrowserRuntime() {
		promise, err := browserStartProjectFolderPick()
		if err != nil {
			a.dialogBusy = false
			a.toast("选择嘉立创EDA工程文件夹失败：" + err.Error())
			return
		}
		go func() {
			name, files, err := browserAwaitProjectFolderPick(promise)
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("选择嘉立创EDA工程文件夹失败：" + err.Error())
					return
				}
				if len(files) == 0 {
					return
				}
				a.beginJLCImportFiles(name, files)
			})
		}()
		return
	}
	dir := a.lastImportDir
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择嘉立创EDA工程文件夹（包含 .eprj3 索引文件）",
			DefaultPath: dir,
			Directory:   true,
		})
		if a.win == nil {
			return
		}
		if err != nil || len(paths) == 0 {
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("打开文件夹对话框失败：" + err.Error())
				}
			})
			return
		}
		chosen := paths[0]
		a.win.Update(func() {
			a.dialogBusy = false
			a.beginJLCImportPath(chosen)
		})
	}()
}

func (a *App) beginJLCImportPath(chosen string) {
	chosen = strings.TrimSpace(chosen)
	if chosen == "" {
		return
	}
	a.guardUnsaved("导入嘉立创EDA工程（会替换当前工程）", func() {
		a.dialogBusy = true
		a.lastImportDir = chosen
		base := filepath.Base(chosen)
		a.busyText = "正在解析嘉立创EDA工程：" + base + " …"
		a.status = "正在读取 .eprj3 / 原理图并匹配初始化积木…"
		a.redraw()
		go func() {
			proj, report, err := ImportJLCEDAProjectFromFolder(chosen)
			a.finishImportProject(base, proj, report, err)
		}()
	})
}

func (a *App) beginJLCImportFiles(name string, files []ImportInput) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "jlc-import"
	}
	a.guardUnsaved("导入嘉立创EDA工程（会替换当前工程）", func() {
		a.dialogBusy = true
		a.busyText = "正在解析嘉立创EDA工程：" + name + " …"
		a.status = "正在读取 .eprj3 / 原理图并匹配初始化积木…"
		a.redraw()
		go func() {
			proj, report, err := importJLCEDAProjectFromPicked(name, files)
			a.finishImportProject(name, proj, report, err)
		}()
	})
}
