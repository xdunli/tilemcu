package main

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// BuildUserSourcesArchive packs only the source files the user added or
// created in the Source tab (Project.ExtraSources). Generated files and files
// preserved from an imported project are deliberately excluded so this action
// is not a duplicate of the full project/source export.
func BuildUserSourcesArchive(p *Project) (*ExportArchive, error) {
	if p == nil {
		return nil, errors.New("没有可导出的工程")
	}
	if len(p.ExtraSources) == 0 {
		return nil, errors.New("当前没有自己添加的源码文件")
	}
	rels := make([]string, 0, len(p.ExtraSources))
	for rel := range p.ExtraSources {
		if strings.TrimSpace(rel) != "" {
			rels = append(rels, rel)
		}
	}
	sort.Strings(rels)
	if len(rels) == 0 {
		return nil, errors.New("当前没有自己添加的源码文件")
	}
	filename := safeFileName(p.Name) + "-added-sources.zip"
	if strings.TrimSpace(p.Name) == "" {
		filename = "added-sources.zip"
	}
	res := &ExportResult{Dest: filename, Target: "added-sources"}
	nameCounts := map[string]int{}
	files := map[string][]byte{}
	order := []string{}
	for _, rel := range rels {
		content := p.ExtraSources[rel]
		entry := path.Clean(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"))
		entry = strings.TrimPrefix(entry, "extra/")
		entry = strings.TrimPrefix(entry, "./")
		if entry == "" || entry == "." || strings.HasPrefix(entry, "../") {
			entry = path.Base(rel)
		}
		if entry == "" || entry == "." {
			continue
		}
		base, ext := splitZipExt(entry)
		nameCounts[entry]++
		if n := nameCounts[entry]; n > 1 {
			entry = fmt.Sprintf("%s_%d%s", base, n, ext)
		}
		files[entry] = []byte(content)
		order = append(order, entry)
		res.Files = append(res.Files, entry)
		res.Bytes += len(content)
	}
	if len(res.Files) == 0 {
		return nil, errors.New("当前没有可打包的源码文件")
	}
	data, err := writeZipArchive(order, files, time.Now())
	if err != nil {
		return nil, err
	}
	return &ExportArchive{Filename: filename, Data: data, Result: res}, nil
}

func splitZipExt(name string) (string, string) {
	ext := path.Ext(name)
	if ext == "" || ext == name {
		return name, ""
	}
	return strings.TrimSuffix(name, ext), ext
}

// startExportUserSourcesZip downloads/saves the ZIP containing only
// user-added source files. Browser builds trigger a direct download; desktop
// builds ask for a destination path in a Save dialog.
func (a *App) startExportUserSourcesZip() {
	if a.dialogBusy {
		return
	}
	if a.proj == nil {
		a.toast("没有可导出的工程")
		return
	}
	if len(a.proj.ExtraSources) == 0 {
		a.status = "当前没有自己添加的源码文件（可用“添加文件”或“新建 .c”添加）"
		a.toast("当前没有自己添加的源码文件")
		return
	}
	archive, err := BuildUserSourcesArchive(a.proj)
	if err != nil {
		a.status = "导出添加的源码失败：" + err.Error()
		a.toast("导出添加的源码失败：" + err.Error())
		return
	}
	if isBrowserRuntime() {
		if !browserDownloadFile(archive.Filename, archive.Data, "application/zip") {
			a.status = "导出添加的源码失败：页面未能启动文件下载"
			a.toast("页面未能启动文件下载，请允许本页下载文件后重试")
			return
		}
		a.status = fmt.Sprintf("已下载添加的源码：%d 个文件，%s", len(archive.Result.Files), archive.Filename)
		a.toast(fmt.Sprintf("添加的源码已打包下载（%d 个文件）", len(archive.Result.Files)))
		a.redraw()
		return
	}
	defaultPath := filepath.Join(defaultExportDir(), archive.Filename)
	a.dialogBusy = true
	go func() {
		chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "导出我添加的源码",
			DefaultPath: defaultPath,
			ButtonLabel: "保存",
			Filters: []mygo.FileFilter{
				{Name: "ZIP 压缩包 (*.zip)", Extensions: []string{"zip"}},
			},
		})
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.dialogBusy = false
			if err != nil {
				a.status = "导出添加的源码失败：" + err.Error()
				a.toast("导出添加的源码失败：" + err.Error())
				a.redraw()
				return
			}
			chosen = strings.TrimSpace(chosen)
			if chosen == "" {
				a.redraw()
				return
			}
			if strings.ToLower(filepath.Ext(chosen)) != ".zip" {
				chosen += ".zip"
			}
			if err := writeOutputFile(chosen, archive.Data); err != nil {
				a.status = "导出添加的源码失败：" + err.Error()
				a.toast("导出添加的源码失败：" + err.Error())
				a.redraw()
				return
			}
			a.status = fmt.Sprintf("已导出添加的源码：%d 个文件，%s", len(archive.Result.Files), chosen)
			a.toast(fmt.Sprintf("添加的源码已打包：%s", filepath.Base(chosen)))
			a.redraw()
		})
	}()
}
