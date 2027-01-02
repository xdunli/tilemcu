package app

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// startJLCImport 打开文件夹选择器并解析 EDA 工程（嘉立创EDA .eprj3 / KiCad .kicad_sch）。
func (a *App) startJLCImport() {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	if isBrowserRuntime() {
		promise, err := browserStartProjectFolderPick()
		if err != nil {
			a.dialogBusy = false
			a.toast("选择 EDA 工程文件夹失败：" + err.Error())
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
					a.toast("选择 EDA 工程文件夹失败：" + err.Error())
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
			Title:       "选择 EDA 工程文件夹（嘉立创EDA .eprj3 / 标准版 JSON 或 KiCad .kicad_sch）",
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
	a.guardUnsaved("导入EDA工程（会替换当前工程）", func() {
		a.dialogBusy = true
		a.lastImportDir = chosen
		base := filepath.Base(chosen)
		a.busyText = "正在解析 EDA 工程：" + base + " …"
		a.status = "正在读取 EDA 原理图（.eprj3 / 标准版 JSON / .kicad_sch）并匹配初始化积木…"
		a.redraw()
		go func() {
			proj, report, err := ImportEDAProjectFromFolder(chosen)
			a.finishImportProject(base, proj, report, err)
		}()
	})
}

func (a *App) beginJLCImportFiles(name string, files []ImportInput) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "eda-import"
	}
	a.guardUnsaved("导入EDA工程（会替换当前工程）", func() {
		a.dialogBusy = true
		a.busyText = "正在解析 EDA 工程：" + name + " …"
		a.status = "正在读取 EDA 原理图（.eprj3 / 标准版 JSON / .kicad_sch）并匹配初始化积木…"
		a.redraw()
		go func() {
			proj, report, err := importJLCEDAProjectFromPicked(name, files)
			a.finishImportProject(name, proj, report, err)
		}()
	})
}
