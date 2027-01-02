package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) anyModalOpen() bool {
	return a.dialogBusy || a.unsavedOpen || a.sourceOpen || a.guideOpen || a.pinoutOpen || a.settingsOpen || a.templateOpen || a.versionOpen || a.compileOpen || a.exportOpen || a.chipPickerOpen || a.searchOpen || a.commandOpen || a.flashOpen || a.serialPanelOpen || a.aiSettingsOpen || a.renameOpen || a.oledImgOpen || a.pixelArtOpen || a.mobileContextOpen || a.snippetOpen || a.snippetSaveOpen || a.myTemplateSaveOpen || a.browserUnsupportedOpen || a.batchParamOpen || a.batchPinOpen || a.cloud.authOpen || a.cloud.userCenterOpen || a.cloud.confirmOpen || a.remote.updateDialogOpen || a.remote.announcementCurrent != nil || a.remote.legalOpen || a.remote.announcementCenterOpen || a.hardwareReviewOpen
}

// adoptProject swaps the active project and resets all editor-local UI state.
// Callers are responsible for pushing an undo entry beforehand when desired.
func (a *App) adoptProject(p *Project, path, status string, leftTab int) {
	if p == nil {
		return
	}
	a.proj = p
	a.projectPath = path
	// 打开/新建任何工程即进入编辑器视图，离开导览台。
	a.homeOpen = false
	if path != "" {
		a.lastProjectDir = filepath.Dir(path)
		a.markProjectSaved()
	} else {
		a.clearLastSession()
		a.markProjectUnsavedNew()
	}
	a.syncRememberedExportDir()
	if path != "" {
		a.rememberRecentProject()
		a.rememberLastSession()
	} else if isBrowserRuntime() {
		// 浏览器端没有可重开的文件路径：保存最近工程快照并记录活跃会话，
		// 正常关闭后由导览台展示，异常退出后自动恢复编辑器。
		a.rememberRecentProject()
		a.rememberLastSession()
	}
	main := p.Main()
	a.curRoutineID = main.ID
	a.clearSelection()
	a.pendingFit = true
	a.routineFileFilter = "全部文件"
	a.symDirty = true
	a.editSessionActive = false
	a.compileResult = nil
	a.compileShowOutput = false
	// Invalidate any in-flight compile / build-and-flash pipeline from the
	// previous project so a late result can never flash the wrong firmware.
	a.compileGen++
	a.compileRunning = false
	a.compileAndFlashPending = false
	a.centerTab = 0
	if leftTab >= 0 {
		a.leftTab = leftTab
	}
	a.syncEditors()
	a.status = status
	a.retrySDKSupportOnDemand(true)
	// 根据当前工程路径/快照恢复它对应的云端工程关联，防止把上一工程的
	// projectId 误用到新打开的工程上。
	a.cloud.activeID = ""
	a.cloud.activeBase = ""
	if link, ok := a.cloud.links[a.cloudLocalProjectKey()]; ok && link.ProjectID != "" {
		a.cloud.activeID = link.ProjectID
		a.cloud.activeBase = link.LatestVersionID
	}
}

func (a *App) newFromTemplate(t ProjectTemplate) {
	if t.Build == nil {
		return
	}
	a.guardUnsaved("从模板新建工程「"+t.Name+"」（会替换当前工程）", func() {
		a.applyTemplate(t)
	})
}

func (a *App) applyTemplate(t ProjectTemplate) {
	p := t.Build()
	if p == nil {
		if isBrowserRuntime() {
			a.requestBrowserAsset(lazyAssetKindProjectTemplates)
			a.toast("预设模板数据正在加载，请稍候再试")
			a.redraw()
		}
		return
	}
	a.pushUndo()
	a.adoptProject(p, "", "已从模板新建工程：「"+t.Name+"」", 0)
	a.templateOpen = false
}

func (a *App) startTemplates() {
	if a.dialogBusy {
		return
	}
	if isBrowserRuntime() {
		a.requestBrowserAsset(lazyAssetKindProjectTemplates)
	}
	a.templateOpen = true
	a.templateQueryGen++
	a.refreshTemplateFilter()
}

// ---- Open .tilemcu ----

func (a *App) startOpenProject() {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	if isBrowserRuntime() {
		// 手机浏览器/Android 文件选择器按 MIME 过滤，不认识的 .tilemcu 扩展名会被置灰；
		// 这里不设置 accept，允许选择任意文件，选中后再由工程解码器校验格式。
		promise, err := browserStartRawFilePick("")
		if err != nil {
			a.dialogBusy = false
			a.toast("选择工程文件失败：" + err.Error())
			return
		}
		go func() {
			name, raw, err := browserAwaitSingleFilePick(promise)
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("选择工程文件失败：" + err.Error())
					return
				}
				if name == "" || len(raw) == 0 {
					return
				}
				a.beginOpenProjectData(name, raw)
			})
		}()
		return
	}
	dir := a.lastProjectDir
	if dir == "" {
		dir = a.lastImportDir
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "打开 TileMCU 工程文件（.tilemcu）",
			DefaultPath: dir,
			Filters: []mygo.FileFilter{
				{Name: "TileMCU 工程 (*.tilemcu)", Extensions: []string{"tilemcu"}},
				{Name: "JSON 工程文件 (*.json)", Extensions: []string{"json"}},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
		})
		if a.win == nil {
			return
		}
		if err != nil || len(paths) == 0 {
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("打开文件对话框失败：" + err.Error())
				}
			})
			return
		}
		chosen := paths[0]
		a.win.Update(func() {
			a.dialogBusy = false
			a.beginOpenProject(chosen)
		})
	}()
}
func (a *App) beginOpenProject(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	a.guardUnsaved("打开其他工程（会替换当前工程）", func() {
		a.loadProjectFile(path)
	})
}

func (a *App) loadProjectFile(path string) {
	a.dialogBusy = true
	a.busyText = "正在打开工程：" + filepath.Base(path) + " …"
	a.status = "正在读取 .tilemcu 工程文件…"
	go func() {
		var p *Project
		var err error
		if raw, readErr := os.ReadFile(path); readErr != nil {
			err = readErr
		} else {
			p, err = DecodeProjectFileWithChipCatalog(raw, a.ensureChipCatalogForOpen)
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			if err != nil {
				a.status = "打开工程失败：" + err.Error()
				a.toast("打开工程失败：" + err.Error())
				return
			}
			a.pushUndo()
			abs := path
			if v, err := filepath.Abs(path); err == nil {
				abs = v
			}
			a.adoptProject(p, abs, "已打开工程："+abs, 1)
			a.toast(fmt.Sprintf("已打开「%s」：%d 个子程序，%d 个代码块", filepath.Base(path), len(p.Routines), p.TotalBlocks()))
		})
	}()
}

func (a *App) beginOpenProjectData(base string, raw []byte) {
	base = strings.TrimSpace(base)
	if base == "" {
		return
	}
	a.guardUnsaved("打开其他工程（会替换当前工程）", func() {
		a.loadProjectFromBytes(base, raw)
	})
}

// ensureChipCatalogForOpen loads the lazy chip catalogue only for projects
// whose chip is not in the built-in list. Keeping this conditional lets
// built-in-chip projects open even if the optional chunk request fails.
func (a *App) ensureChipCatalogForOpen() error {
	if !isBrowserRuntime() {
		return nil
	}
	return awaitLazyAsset(lazyAssetKindChipCatalog)
}

func (a *App) loadProjectFromBytes(base string, raw []byte) {
	a.dialogBusy = true
	a.busyText = "正在打开工程：" + base + " …"
	a.status = "正在读取 .tilemcu 工程文件…"
	go func() {
		p, err := DecodeProjectFileWithChipCatalog(raw, a.ensureChipCatalogForOpen)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			if err != nil {
				a.status = "打开工程失败：" + err.Error()
				a.toast("打开工程失败：" + err.Error())
				return
			}
			a.pushUndo()
			a.adoptProject(p, "", "已打开工程："+base, 1)
			a.markProjectSaved()
			a.rememberRecentProject()
			a.rememberLastSession()
			a.toast(fmt.Sprintf("已打开「%s」：%d 个子程序，%d 个代码块", base, len(p.Routines), p.TotalBlocks()))
		})
	}()
}

// ---- Save / Save As ----

func (a *App) startSaveProject(saveAs bool) {
	a.startSaveProjectThen(saveAs, nil)
}

func (a *App) startSaveProjectThen(saveAs bool, after func()) {
	if isBrowserRuntime() {
		if a.dialogBusy {
			return
		}
		if a.saveProjectInBrowser() && after != nil {
			after()
		}
		return
	}
	if !saveAs && a.projectPath != "" {
		if a.saveProjectTo(a.projectPath) && after != nil {
			after()
		}
		return
	}
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	dir := a.lastProjectDir
	if dir == "" {
		dir = defaultStartDir()
	}
	name := safeFileName(a.proj.Name) + TileMCUFileExtension
	defaultPath := filepath.Join(dir, name)
	go func() {
		chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "保存 TileMCU 工程（.tilemcu）",
			DefaultPath: defaultPath,
			ButtonLabel: "保存",
			Filters: []mygo.FileFilter{
				{Name: "TileMCU 工程 (*.tilemcu)", Extensions: []string{"tilemcu"}},
			},
		})
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.dialogBusy = false
			if err != nil {
				a.toast("保存文件对话框失败：" + err.Error())
				return
			}
			if strings.TrimSpace(chosen) == "" {
				return
			}
			if a.saveProjectTo(EnsureTileMCUExtension(chosen)) && after != nil {
				after()
			}
		})
	}()
}

func (a *App) saveProjectInBrowser() bool {
	data, err := EncodeProjectFile(a.proj)
	if err != nil {
		a.status = "保存工程失败：" + err.Error()
		a.toast("保存工程失败：" + err.Error())
		return false
	}
	name := safeFileName(a.proj.Name) + TileMCUFileExtension
	if !browserDownloadFile(name, data, "application/json") {
		a.toast("页面未能启动文件下载，请允许本页下载文件后重试")
		return false
	}
	a.markProjectSaved()
	a.rememberRecentProject()
	a.rememberLastSession()
	a.autoCloudBackupAfterSave()
	a.status = "已下载：" + name
	a.toast("已下载工程文件")
	return true
}
func (a *App) saveProjectTo(path string) bool {
	path = EnsureTileMCUExtension(strings.TrimSpace(path))
	if path == "" {
		return false
	}
	snap, changed, err := SaveProjectFile(path, a.proj)
	if err != nil {
		a.status = "保存工程失败：" + err.Error()
		a.toast("保存工程失败：" + err.Error())
		return false
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	a.projectPath = path
	a.lastProjectDir = filepath.Dir(path)
	a.markProjectSaved()
	a.rememberRecentProject()
	a.rememberLastSession()
	// 另存为到新路径时，把这个工程已有的云端关联迁移到新路径键下。
	newKey := a.cloudLocalProjectKey()
	if link, ok := a.cloud.links[newKey]; ok && link.ProjectID != "" {
		a.cloud.activeID = link.ProjectID
		a.cloud.activeBase = link.LatestVersionID
	} else if a.cloud.activeID != "" {
		if a.cloud.links == nil {
			a.cloud.links = map[string]cloudProjectLink{}
		}
		a.cloud.links[newKey] = cloudProjectLink{
			ProjectID:       a.cloud.activeID,
			LatestVersionID: a.cloud.activeBase,
			Name:            a.proj.Name,
			UpdatedAt:       time.Now().Format(time.RFC3339),
		}
		a.saveCloudLinks()
	} else {
		a.cloud.activeID = ""
		a.cloud.activeBase = ""
	}
	a.autoCloudBackupAfterSave()
	if !changed {
		a.status = "工程未变化：" + path
		return true
	}
	msg := "已保存工程：" + path
	if snap != "" {
		msg += "（已归档上一版本）"
	}
	a.status = msg
	if snap != "" {
		a.toast("已保存并归档上一版本")
	} else {
		a.toast("已保存")
	}
	return true
}

func safeFileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "untitled"
	}
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			b.WriteByte('_')
		default:
			if r >= 32 {
				b.WriteRune(r)
			}
		}
	}
	out := strings.Trim(b.String(), ". ")
	if out == "" {
		return "untitled"
	}
	return out
}

// ---- Version history ----

func (a *App) startVersions() {
	if isBrowserRuntime() {
		a.openBrowserUnsupportedDialog(browserUnsupportedVersions)
		return
	}
	if strings.TrimSpace(a.projectPath) == "" {
		a.toast("请先按 Ctrl+S 保存工程")
		a.status = "请先保存为 .tilemcu 文件"
		return
	}
	a.versions = ListProjectVersions(a.projectPath)
	a.versionOpen = true
}

func (a *App) refreshVersions() {
	if a.projectPath == "" {
		a.versions = nil
		return
	}
	a.versions = ListProjectVersions(a.projectPath)
}

func (a *App) backupCurrentVersion() {
	snap, err := BackupProjectVersion(a.projectPath, a.proj)
	if err != nil {
		a.toast("创建版本快照失败：" + err.Error())
		return
	}
	a.refreshVersions()
	a.toast("已创建版本快照：" + filepath.Base(snap))
	a.status = "已创建版本快照：" + snap
}

func (a *App) restoreVersion(path string) {
	if a.versionRestoring {
		return
	}
	a.guardUnsaved("恢复历史版本（会替换当前画布）", func() {
		a.startRestoreVersion(path)
	})
}

func (a *App) startRestoreVersion(path string) {
	if a.versionRestoring {
		return
	}
	a.versionRestoring = true
	go func() {
		p, err := OpenProjectFile(path)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.versionRestoring = false
			if err != nil {
				a.toast("恢复版本失败：" + err.Error())
				return
			}
			a.pushUndo()
			label := filepath.Base(path)
			a.adoptProject(p, a.projectPath, "已恢复版本「"+label+"」（尚未写入磁盘，按 Ctrl+S 保存）", -1)
			a.markProjectUnsavedNew()
			a.versionOpen = false
			a.toast("已恢复版本「" + label + "」，按 Ctrl+S 保存生效")
		})
	}()
}

// ---- Project menu & dialogs ----

func (a *App) projectMenu(c *ui.Context) {
	ui.MenuButton(c, "工程", a.projectMenuItems)
}

func (a *App) projectMenuItems(m *ui.Menu) {
	m.MaxWidth(300)
	if menuItem(m, "folder-open-line", "打开工程 (.tilemcu)…").Disabled(a.dialogBusy).Chosen() {
		a.startOpenProject()
	}
	a.recentProjectsMenu(m)
	m.Separator()
	if menuItem(m, "file-add-line", "新建 / 模板…").Disabled(a.dialogBusy).Chosen() {
		a.startTemplates()
	}
	if menuItem(m, "search-line", "工程搜索与替换…").Disabled(a.dialogBusy).Chosen() {
		a.openSearchDialog()
	}
	if menuItem(m, "lightbulb-flash-line", "命令面板…").Disabled(a.dialogBusy).Chosen() {
		a.openCommandPalette()
	}
	m.Separator()
	if menuItem(m, "save-line", "保存").Disabled(a.dialogBusy).Chosen() {
		a.startSaveProject(false)
	}
	if menuItem(m, "file-copy-line", "另存为…").Disabled(a.dialogBusy).Chosen() {
		a.startSaveProject(true)
	}
	m.Separator()
	if menuItem(m, "history-line", "版本历史 / 快照…").Disabled(a.dialogBusy).Chosen() {
		a.startVersions()
	}
	if menuItem(m, "lightbulb-flash-line", "烧录固件（使用已编译产物）…").Disabled(a.dialogBusy).Chosen() {
		a.openFlashDialog()
	}
	if menuItem(m, "terminal-box-line", "串口监视器…").Disabled(a.dialogBusy).Chosen() {
		a.openSerialDialog()
	}
	m.Separator()
	if menuItem(m, "folder-3-line", "导入工程文件夹…").Disabled(a.dialogBusy).Chosen() {
		a.startImport()
	}
	if menuItem(m, "file-upload-line", "导入单个 C/H 文件…").Disabled(a.dialogBusy).Chosen() {
		a.startImportFile()
	}
	m.Separator()
	if a.proj.ExportDir != "" {
		if menuItem(m, "export-line", "立即更新导出（"+ExportTargetLabel(EffectiveExportTarget(a.proj))+"）").Disabled(a.dialogBusy).Chosen() {
			a.startExport()
		}
	}
	if menuItem(m, "settings-3-line", "导出设置（目标 / 目录）…").Disabled(a.dialogBusy).Chosen() {
		a.openExportDialog()
	}
	m.Separator()
	if a.isSimpleMode() {
		if menuItem(m, "equalizer-line", "切换到专业模式（显示全部按钮与面板）").Chosen() {
			a.setUIMode(uiModePro)
		}
	} else {
		if menuItem(m, "equalizer-line", "切换到简洁模式（只保留常用按钮）").Chosen() {
			a.setUIMode(uiModeSimple)
		}
	}
	if menuItem(m, "settings-3-line", "界面与工程设置…").Chosen() {
		a.openSettingsDialog()
	}
}

func templateCategoryIcon(cat string) string {
	switch cat {
	case TemplateCategoryBasics:
		return "rocket-line"
	case TemplateCategorySensors:
		return "radar-line"
	case TemplateCategoryControl:
		return "settings-3-line"
	case TemplateCategoryWireless:
		return "wifi-line"
	case TemplateCategorySignal:
		return "dashboard-line"
	case TemplateCategoryProjects:
		return "stack-line"
	case TemplateCategoryExamples:
		return "book-open-line"
	default:
		return "folder-3-line"
	}
}

func (a *App) templateDialog(c *ui.Context, p palette) {
	if !a.templateOpen {
		return
	}
	winW, _ := c.Size()
	mobile := isMobileLayoutWidth(winW)
	templates := a.templateCatalogForUI()
	activeCat := a.templateCategory
	validCat := false
	for _, cat := range templateCategoriesForUI() {
		if cat == activeCat {
			validCat = true
			break
		}
	}
	if !validCat {
		activeCat = TemplateCategoryAll
		a.templateCategory = activeCat
	}
	var catCounts map[string]int
	var visible []ProjectTemplate
	if a.templateCacheValid && a.templateCacheCat == activeCat && a.templateCacheQuery == a.templateAppliedQuery && a.templateCacheTotal == len(templates) && a.templateCacheDataRev == a.uiDataRev {
		catCounts = a.templateCacheCatCounts
		visible = a.templateCacheVisible
	} else {
		catCounts = make(map[string]int, len(templateCategoriesForUI()))
		for _, cat := range templateCategoriesForUI() {
			catCounts[cat] = 0
		}
		for _, t := range templates {
			catCounts[TemplateCategoryOf(t)]++
		}
		catCounts[TemplateCategoryAll] = len(templates)
		visible = filterTemplatesByQuery(TemplatesByCategory(templates, activeCat), a.templateAppliedQuery)
		a.templateCacheValid = true
		a.templateCacheCat = activeCat
		a.templateCacheQuery = a.templateAppliedQuery
		a.templateCacheTotal = len(templates)
		a.templateCacheDataRev = a.uiDataRev
		a.templateCacheCatCounts = catCounts
		a.templateCacheVisible = visible
	}
	liveQueryActive := strings.TrimSpace(a.templateQuery) != ""
	filtering := a.templateFilterBusy()
	pageSize := templatePageSizeForMobile(mobile)
	shownCount := 0
	dialogBase(c, &a.templateOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			dialogHeader(c, p, "file-add-line", "新建工程 · 选择模板", "", func() { a.templateOpen = false })
			if isBrowserRuntime() && !lazyAssetIsLoaded(lazyAssetKindProjectTemplates) {
				a.requestBrowserAsset(lazyAssetKindProjectTemplates)
				a.assetLoadingView(c, p, lazyAssetKindProjectTemplates, "预设工程模板")
				dialogFooterRow(c, p, func() {
					textT(c, templateLoadingFooterText(len(templates))).FontSize(10.8).TextColor(p.Text3).SingleLine().Grow(1)
					cancel := iconButton(c, "close-line", "取消", "关闭模板选择")
					if cancel.Clicked() {
						a.templateOpen = false
					}
				})
				return
			}

			searchPadX := float32(20)
			if mobile {
				searchPadX = 12
			}
			ui.Row(c).FillWidth().Shrink(0).Padding(0, searchPadX, 6, searchPadX).Gap(8).AlignItems(ui.Center).Children(func() {
				input := ui.TextInput(c, &a.templateQuery).Grow(1).FontSize(11.5).Label(T("搜索模板")).
					Placeholder("搜索名称 / 型号 / 关键词（支持拼音、首字母）")
				input.OnChange(func() { a.scheduleTemplateFilter() })
				input.OnSubmit(func() { a.flushTemplateFilter() })
				if liveQueryActive {
					clear := iconButton(c, "close-line", "清空", "清空模板搜索")
					if clear.Clicked() {
						a.templateQuery = ""
						a.flushTemplateFilter()
					}
				}
				saveMine := primaryIconButton(c, "bookmark-line", "存为我的模板", "把当前工程保存为我的模板，下次新建工程时直接复用")
				if saveMine.Clicked() {
					a.openTemplateSaveDialog(true)
				}
			})

			renderCards := func(cols int, pad float32) {
				ui.Scroll(c).TrackScroll(&a.templateScroll).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Padding(2, pad, 12, pad).Gap(10).Children(func() {
						if len(visible) == 0 {
							shownCount = 0
							a.templateShown = 0
							emptyTitle := "该分类下暂无模板"
							emptyHint := "切换到「全部」查看模板库。"
							if strings.TrimSpace(a.templateAppliedQuery) != "" {
								emptyTitle = "没有匹配的模板"
								emptyHint = "换个关键词或分类试试。"
							} else if activeCat == TemplateCategoryMine {
								emptyTitle = "还没有我的模板"
								emptyHint = "点击上方「存为我的模板」保存当前工程，之后新建工程即可直接复用。"
							}
							ui.Column(c).FillWidth().Padding(30, 16).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, remixIcon("folder-3-line")).FontSize(32).TextColor(alphaColor(p.Text3, 0.75)).Shrink(0)
								textT(c, emptyTitle).FontSize(13).Bold().TextColor(p.Text2).SingleLine()
								textT(c, emptyHint).FontSize(11).TextColor(p.Text3).Wrap()
							})
							return
						}
						shown := templateVisibleCount(len(visible), a.templateShown, pageSize)
						if len(visible) > shown && templateShouldPreloadMore(a.templateScroll.Y, a.templateScroll.MaxY) {
							shown = templateNextBatchCount(shown, len(visible), pageSize)
							// Persist only when a later batch is actually appended. Keeping
							// templateShown at 0 for the default first page prevents a stale
							// frame (e.g. while clearing the search field) from overwriting a
							// pending reset and leaving a non-page-aligned count behind.
							a.templateShown = shown
						}
						shownCount = shown
						for i := 0; i < shown; i += cols {
							rowStart := i
							ui.Row(c).FillWidth().Gap(10).Children(func() {
								for j := rowStart; j < rowStart+cols && j < shown; j++ {
									t := visible[j]
									cardH := float32(168)
									descLines := 2
									card := ui.Column(c).Grow(1).Height(cardH).Padding(12).Gap(5).Radius(10).Background(p.Surface2).Border(1, p.Border)
									shareCode := templateShareCode(t)
									card.Children(func() {
										ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
											badge(c, p, t.Badge, p.Accent, p.AccentSoft)
											if shareCode != "" {
												textT(c, "ID "+shareCode).FontSize(9.2).TextColor(p.Text3).Padding(1, 5).Radius(5).Background(p.Surface).Border(1, p.Border).SingleLine().Shrink(0).Tooltip("模板分享码：" + shareCode + "（右键可复制分享链接）")
											}
											ui.Box(c).Grow(1)
											searchHighlightElement(c, p, t.Chip, a.templateAppliedQuery, 9.6, p.Text4, false).SingleLine()
										})
										searchHighlightElement(c, p, t.Name, a.templateAppliedQuery, 12.4, p.Text, true).Wrap().MaxLines(2).Ellipsis("…").Tooltip(t.Name)
										searchHighlightElement(c, p, t.Description, a.templateAppliedQuery, 10.2, p.Text3, false).Wrap().MaxLines(descLines).Ellipsis("…")
										ui.Box(c).Grow(1)
										ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
											if !mobile {
												searchHighlightElement(c, p, TemplateCategoryOf(t), a.templateAppliedQuery, 9.8, p.Text4, false).Grow(1).SingleLine().Tooltip(TemplateCategoryOf(t))
											}
											if shareCode != "" {
												shareBtn := iconOnlyButton(c, "send-plane-2-line", "复制分享链接 · 模板码 "+shareCode)
												if shareBtn.Clicked() {
													a.copyTemplateShareLink(t)
												}
											}
											btn := primaryIconButton(c, "check-line", "使用此模板", "用所选模板创建工程")
											if mobile {
												btn = btn.Height(32).Grow(1).Justify(ui.Center)
											}
											if btn.Clicked() {
												a.newFromTemplate(t)
											}
										})
									})
									card = card.ContextMenu(func(m *ui.Menu) {
										if menuItem(m, "check-line", "使用此模板新建工程").Chosen() {
											a.newFromTemplate(t)
										}
										m.Separator()
										if shareCode != "" {
											if menuItem(m, "send-plane-2-line", "复制分享链接（模板码 "+shareCode+"）").Chosen() {
												a.copyTemplateShareLink(t)
											}
										}
										if menuItem(m, "file-copy-line", "复制模板名称").Chosen() {
											a.copyTextValue("模板名称", t.Name)
										}
										if menuItem(m, "cpu-line", "复制模板说明").Chosen() {
											a.copyTextValue("模板说明", fmt.Sprintf("%s · 模板码 %s · %s · %s · %s · %s", t.Name, shareCode, TemplateCategoryOf(t), t.Badge, t.Chip, t.Description))
										}
										if menuItem(m, "information-line", "查看模板摘要").Chosen() {
											a.status = t.Name + " · " + t.Chip + " · " + t.Description
											a.toast(fitRunes(t.Name+"："+t.Description, 96))
										}
										if templateHasMetaMenu(t) {
											m.Separator()
											if menuItem(m, "edit-line", "编辑模板名称 / 说明…").Chosen() {
												a.openTemplateEditDialog(t.ID)
											}
											if menuItem(m, "delete-bin-line", "删除我的模板").Danger().Chosen() {
												a.deleteUserTemplateFromPicker(t)
											}
										}
									})
								}
							})
						}
						if len(visible) > shown {
							nextCount := templateNextBatchCount(shown, len(visible), pageSize)
							batchHint := fmt.Sprintf("已显示 %d / %d · 下滑加载更多", shown, len(visible))
							if mobile {
								batchHint = fmt.Sprintf("已加载 %d / %d · 下滑继续", shown, len(visible))
							}
							ui.Row(c).FillWidth().Padding(2, 4).Gap(10).AlignItems(ui.Center).Children(func() {
								textT(c, batchHint).FontSize(10.8).TextColor(p.Text3).Grow(1).SingleLine().Tooltip(batchHint)
								more := iconButton(c, "arrow-down-s-line", "加载更多", fmt.Sprintf("立即加载下一批 %d 个模板", nextCount-shown))
								if more.Clicked() {
									a.templateShown = nextCount
									a.redraw()
								}
							})
						}
					})
				})
			}

			if mobile {
				ui.Row(c).FillWidth().Shrink(0).Padding(4, 12).Gap(8).AlignItems(ui.Center).Children(func() {
					mb := ui.MenuButton(c, fitRunes("分类："+activeCat, 14), func(m *ui.Menu) {
						m.MaxWidth(280)
						for _, cat := range templateCategoriesForUI() {
							cat := cat
							icon := templateCategoryIconForUI(cat)
							label := fmt.Sprintf("%s (%d)", cat, catCounts[cat])
							if activeCat == cat {
								label = "✓ " + label
							}
							if menuItem(m, icon, label).Chosen() {
								a.selectTemplateCategory(cat)
							}
						}
					})
					_ = mb
					summary := fmt.Sprintf("%s · %d 个模板", activeCat, len(visible))
					if filtering {
						summary = fmt.Sprintf("%s · 正在筛选…", activeCat)
					}
					textT(c, summary).FontSize(10.6).TextColor(p.Text3).Grow(1).SingleLine().Tooltip(summary)
				})
				renderCards(1, 12)
			} else {
				ui.Row(c).Grow(1).FillWidth().Padding(4, 20, 4, 20).Gap(12).Children(func() {
					ui.Column(c).Width(198).FillHeight().Shrink(0).Gap(4).Padding(0, 0, 4, 0).Children(func() {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Padding(2, 6, 4, 6).Children(func() {
							ui.Icon(c, remixIcon("folder-3-line")).FontSize(12.5).TextColor(p.Text4).Shrink(0)
							textT(c, "模板分类").FontSize(10.4).Bold().TextColor(p.Text4).SingleLine()
						})
						for _, cat := range templateCategoriesForUI() {
							cat := cat
							active := activeCat == cat
							item := ui.ButtonBase(c).FillWidth().Height(34).Padding(3, 8).Radius(7).
								Border(1, p.Border).Background(p.Surface2).Cursor(ui.CursorPointer)
							if active {
								item = item.Border(1, p.Accent).Background(p.AccentSoft)
							} else {
								item = hoverBg(item, p.Hover, 7)
							}
							if item.Clicked() {
								a.selectTemplateCategory(cat)
							}
							item.Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
									tc := p.Text2
									if active {
										tc = p.Accent
									}
									ui.Icon(c, remixIcon(templateCategoryIconForUI(cat))).FontSize(14).TextColor(tc).Shrink(0)
									textT(c, cat).FontSize(11.6).TextColor(tc).Grow(1).SingleLine()
									textT(c, fmt.Sprintf("%d", catCounts[cat])).FontSize(10).TextColor(p.Text4).SingleLine()
								})
							})
							item = colorsOnly(item)
							_ = pressState(item, item.Pressed(), 0.03)
						}
					})
					ui.Box(c).Width(1).FillHeight().Background(p.Border)
					ui.Column(c).Grow(1).FillHeight().Gap(6).Children(func() {
						countLabel := fmt.Sprintf("· %d 个模板", len(visible))
						if filtering {
							countLabel = "· 正在筛选…"
						}
						ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(8).Padding(0, 2).Children(func() {
							ui.Icon(c, remixIcon(templateCategoryIcon(activeCat))).FontSize(14).TextColor(p.Accent).Shrink(0)
							textT(c, activeCat).FontSize(12.4).Bold().TextColor(p.Text).SingleLine()
							textT(c, countLabel).FontSize(10.8).TextColor(p.Text3).SingleLine().Grow(1)
						})
						renderCards(2, 4)
					})
				})
			}

			dialogFooterRow(c, p, func() {
				var footer string
				if filtering {
					footer = fmt.Sprintf("共 %d 个模板 · 正在筛选…", len(templates))
				} else if mobile {
					footer = fmt.Sprintf("共 %d 个模板 · 当前「%s」%d 个", len(templates), activeCat, len(visible))
					if len(visible) > shownCount {
						footer = fmt.Sprintf("共 %d 个模板 · 已加载 %d/%d", len(templates), shownCount, len(visible))
					}
				} else if len(visible) > shownCount {
					footer = fmt.Sprintf("共 %d 个模板 · 已加载 %d/%d · 滚动加载更多", len(templates), shownCount, len(visible))
				} else {
					footer = fmt.Sprintf("共 %d 个模板 · 当前「%s」%d 个", len(templates), activeCat, len(visible))
				}
				textT(c, footer).FontSize(10.8).TextColor(p.Text3).SingleLine().Grow(1).Tooltip(footer)
				cancel := iconButton(c, "close-line", "取消", "关闭模板选择")
				if cancel.Clicked() {
					a.templateOpen = false
				}
			})
		})
	})
}

func formatFileSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
}

func (a *App) versionDialog(c *ui.Context, p palette) {
	if !a.versionOpen {
		return
	}
	dialogBase(c, &a.versionOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			dialogHeader(c, p, "history-line", "版本历史 · "+filepath.Base(a.projectPath),
				"每次保存会自动归档上一版本；可手动创建快照或恢复。",
				func() { a.versionOpen = false })
			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 8, 20).Gap(8).Children(func() {
				textT(c, "当前工程："+a.projectPath).FontSize(10.6).TextColor(p.Text3).Wrap().Selectable()
				textT(c, "归档目录："+ProjectVersionsDir(a.projectPath)).FontSize(10.2).TextColor(p.Text4).Wrap().Selectable()
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					backupBtn := primaryIconButton(c, "history-line", "为当前内容创建快照", "把当前工程内容保存为一个历史版本")
					if backupBtn.Clicked() {
						a.backupCurrentVersion()
					}
					refreshBtn := iconButton(c, "refresh-line", "刷新列表", "重新扫描历史版本目录")
					if refreshBtn.Clicked() {
						a.refreshVersions()
					}
					ui.Box(c).Grow(1)
					if a.versionRestoring {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							loadingSpinner(c, p.Warn, 13, "正在载入历史版本")
							textT(c, "正在载入所选历史版本…").FontSize(11).TextColor(p.Warn).SingleLine()
						})
					}
				})
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(8, 20, 12, 20).Gap(6).Children(func() {
					if len(a.versions) == 0 {
						textT(c, "暂无历史版本。").FontSize(11.5).TextColor(p.Text3).Wrap().Padding(8)
						return
					}
					for idx, v := range a.versions {
						ver := v
						row := ui.Row(c).FillWidth().Shrink(0).Gap(10).AlignItems(ui.Center).Padding(9, 11).Radius(9).Background(p.Surface2).Border(1, p.Border)
						if idx == 0 {
							row = row.Border(1, p.Accent)
						}
						row.Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									textT(c, ver.Label).FontSize(12.3).Bold().TextColor(p.Text).SingleLine()
									if idx == 0 {
										badge(c, p, "最新归档", p.Accent, p.AccentSoft)
									}
									badge(c, p, formatFileSize(ver.Size), p.Text3, p.Surface3)
								})
								textT(c, ver.Path).FontSize(10).TextColor(p.Text4).SingleLine().Selectable()
							})
							restore := iconButton(c, "history-line", "恢复此版本", "载入到画布（保存后写入磁盘）")
							if a.versionRestoring {
								restore = restore.Disabled(true)
							}
							if restore.Clicked() {
								a.restoreVersion(ver.Path)
							}
						})
						row = row.ContextMenu(func(m *ui.Menu) {
							if menuItem(m, "history-line", "恢复此版本到画布").Disabled(a.versionRestoring).Chosen() {
								a.restoreVersion(ver.Path)
							}
							m.Separator()
							if menuItem(m, "file-copy-line", "复制版本标签").Chosen() {
								a.copyTextValue("版本标签", ver.Label)
							}
							if menuItem(m, "clipboard-line", "复制归档文件路径").Chosen() {
								a.copyTextValue("归档文件路径", ver.Path)
							}
							if menuItem(m, "information-line", "复制版本摘要").Chosen() {
								a.copyTextValue("版本摘要", fmt.Sprintf("%s · %s · %s", ver.Label, formatFileSize(ver.Size), ver.Path))
							}
						})
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭版本历史")
				if closeBtn.Clicked() {
					a.versionOpen = false
				}
			})
		})
	})
}
