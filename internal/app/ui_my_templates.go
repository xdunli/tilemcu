package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Personal template library: UI helpers and the save/edit dialog. The storage
// and snapshot logic lives in user_templates.go.

// templateCategoriesForUI returns the category order including the personal
// "我的模板" bucket at the front, right after "全部".
var templateCategoriesUI = func() []string {
	out := make([]string, 0, len(TemplateCategoryOrder)+1)
	if len(TemplateCategoryOrder) > 0 {
		out = append(out, TemplateCategoryOrder[0])
	}
	out = append(out, TemplateCategoryMine)
	if len(TemplateCategoryOrder) > 1 {
		out = append(out, TemplateCategoryOrder[1:]...)
	}
	return out
}()

func templateCategoriesForUI() []string {
	return templateCategoriesUI
}

func templateCategoryIconForUI(cat string) string {
	if cat == TemplateCategoryMine {
		return "bookmark-line"
	}
	return templateCategoryIcon(cat)
}

// templateCatalogForUI merges built-in presets with personal templates. The
// built-ins stay untouched so lazy loading and catalogue tests remain stable.
func (a *App) templateCatalogForUI() []ProjectTemplate {
	builtinN := builtinTemplateCount()
	if a.templateCatalogCache != nil &&
		a.templateCatalogCacheRev == a.uiDataRev &&
		a.templateCatalogCacheBuiltin == builtinN &&
		a.templateCatalogCacheUserLen == len(a.userTemplates) &&
		len(a.templateCatalogCache) == builtinN+len(a.userTemplates) {
		return a.templateCatalogCache
	}
	builtins := ListProjectTemplates()
	out := make([]ProjectTemplate, 0, len(builtins)+len(a.userTemplates))
	out = append(out, builtins...)
	out = append(out, UserTemplatesAsProjectTemplates(a.userTemplates)...)
	a.templateCatalogCache = out
	a.templateCatalogCacheRev = a.uiDataRev
	a.templateCatalogCacheBuiltin = builtinN
	a.templateCatalogCacheUserLen = len(a.userTemplates)
	return out
}

func (a *App) reloadUserTemplates() {
	a.userTemplates = LoadUserProjectTemplates()
	a.uiDataRev++
}

func (a *App) userTemplateNameExists(name, skipID string) bool {
	for _, u := range a.userTemplates {
		if skipID != "" && u.ID == skipID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(u.Name), strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

func (a *App) defaultUserTemplateName() string {
	base := "我的工程模板"
	if a.proj != nil {
		if n := strings.TrimSpace(a.proj.Name); n != "" {
			base = n
		}
	}
	base = fitRunes(base, 30)
	if !a.userTemplateNameExists(base, "") {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s 模板 %d", base, i)
		if !a.userTemplateNameExists(cand, "") {
			return cand
		}
	}
}

// openTemplateSaveDialog opens the "save current project as my template" modal.
// When fromPicker is true, the template picker is temporarily closed and is
// reopened on cancel/save so two modal layers never fight for input.
func (a *App) openTemplateSaveDialog(fromPicker bool) {
	if a == nil {
		return
	}
	if a.dialogBusy {
		return
	}
	if a.proj == nil {
		a.toast("当前没有可保存的工程")
		return
	}
	a.myTemplateSaveEditID = ""
	a.myTemplateSaveName = a.defaultUserTemplateName()
	a.myTemplateSaveDesc = strings.TrimSpace(a.proj.Description)
	a.myTemplateSaveError = ""
	a.myTemplateSaveReturn = fromPicker || a.templateOpen
	if fromPicker || a.templateOpen {
		a.templateOpen = false
	}
	a.myTemplateSaveOpen = true
	a.redraw()
}

// openTemplateEditDialog edits the name/description of an existing personal
// template without touching its saved project snapshot.
func (a *App) openTemplateEditDialog(templateID string) {
	if a == nil || a.dialogBusy {
		return
	}
	rawID := strings.TrimPrefix(templateID, "user-")
	a.reloadUserTemplates()
	for _, u := range a.userTemplates {
		if u.ID != rawID {
			continue
		}
		a.myTemplateSaveEditID = u.ID
		a.myTemplateSaveName = u.Name
		a.myTemplateSaveDesc = u.Description
		a.myTemplateSaveError = ""
		a.myTemplateSaveReturn = a.templateOpen
		if a.templateOpen {
			a.templateOpen = false
		}
		a.myTemplateSaveOpen = true
		a.redraw()
		return
	}
	a.toast("模板不存在或已被删除")
}

func (a *App) cancelTemplateSaveDialog() {
	if a == nil {
		return
	}
	a.myTemplateSaveOpen = false
	a.myTemplateSaveError = ""
	editID := a.myTemplateSaveEditID
	a.myTemplateSaveEditID = ""
	if a.myTemplateSaveReturn {
		a.myTemplateSaveReturn = false
		a.templateOpen = true
		if editID == "" {
			a.templateCategory = TemplateCategoryMine
		}
		a.resetTemplateListPaging()
		a.refreshTemplateFilter()
	}
	a.redraw()
}

func (a *App) confirmTemplateSaveDialog() {
	if a == nil || a.proj == nil {
		return
	}
	name := strings.TrimSpace(a.myTemplateSaveName)
	desc := strings.TrimSpace(a.myTemplateSaveDesc)
	editID := a.myTemplateSaveEditID
	var updated UserProjectTemplate
	var list []UserProjectTemplate
	var err error
	if editID != "" {
		updated, list, err = UpdateUserProjectTemplateMeta(editID, name, desc)
	} else {
		updated, list, err = SaveCurrentProjectAsUserTemplate(a.proj, name, desc)
	}
	if err != nil {
		a.myTemplateSaveError = err.Error()
		return
	}
	a.userTemplates = list
	a.uiDataRev++
	a.myTemplateSaveOpen = false
	a.myTemplateSaveError = ""
	a.myTemplateSaveEditID = ""
	returnToPicker := a.myTemplateSaveReturn
	a.myTemplateSaveReturn = false
	a.templateCategory = TemplateCategoryMine
	a.resetTemplateListPaging()
	a.refreshTemplateFilter()
	if returnToPicker {
		a.templateOpen = true
	}
	a.status = "已保存到我的模板：" + updated.Name
	a.toast("已保存模板：" + updated.Name)
	a.redraw()
}

func (a *App) deleteUserTemplateFromPicker(t ProjectTemplate) {
	if a == nil || !ProjectTemplateIsUserTemplate(t) {
		return
	}
	id := UserTemplateIDFromTemplate(t)
	list, err := DeleteUserProjectTemplate(id)
	if err != nil {
		a.toast(err.Error())
		return
	}
	a.userTemplates = list
	a.uiDataRev++
	a.resetTemplateListPaging()
	a.refreshTemplateFilter()
	a.status = "已删除我的模板：" + t.Name
	a.toast("已删除模板：" + t.Name)
	a.redraw()
}

// templateHasMetaMenu reports whether a template card supports edit/delete
// actions in its context menu.
func templateHasMetaMenu(t ProjectTemplate) bool {
	return ProjectTemplateIsUserTemplate(t)
}

func (a *App) templateSaveDialog(c *ui.Context, p palette) {
	if !a.myTemplateSaveOpen {
		return
	}
	editing := a.myTemplateSaveEditID != ""
	title := "保存为我的模板"
	hint := "把当前工程完整保存为可复用模板（含积木、变量、子程序与源码），之后新建工程时可直接选择。"
	if editing {
		title = "编辑我的模板"
		hint = "修改模板名称或说明，不会改变已保存的工程内容。"
	}
	dialogBase(c, &a.myTemplateSaveOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, 560, 400)
		panel.Children(func() {
			dialogHeader(c, p, "bookmark-line", title, hint, a.cancelTemplateSaveDialog)
			ui.Column(c).Grow(1).FillWidth().Padding(8, 20, 8, 20).Gap(10).Children(func() {
				blocks := 0
				if a.proj != nil {
					for _, r := range a.proj.Routines {
						if r != nil {
							blocks += len(r.Blocks)
						}
					}
				}
				ui.Column(c).FillWidth().Padding(10, 12).Gap(5).Radius(9).Background(p.Surface2).Border(1, p.Border).Children(func() {
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("bookmark-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
						name := "当前工程"
						if a.proj != nil {
							if n := strings.TrimSpace(a.proj.Name); n != "" {
								name = n
							}
						}
						textT(c, name).FontSize(11.8).Bold().TextColor(p.Text).Grow(1).SingleLine().Tooltip(name)
						if a.proj != nil {
							badge(c, p, a.proj.Chip, p.Accent, p.AccentSoft)
						}
					})
					summary := fmt.Sprintf("我的模板 · %d 个子程序 · %d 个积木", pendingRoutineCount(a.proj), blocks)
					if editing {
						summary = "我的模板 · 只修改名称和说明"
					}
					textT(c, summary).FontSize(10.6).TextColor(p.Text3).SingleLine()
				})
				nameInput := ui.TextInput(c, &a.myTemplateSaveName).FillWidth().FontSize(13).Label(T("模板名称")).Placeholder(T("例如：带 OLED 的环境监测底座"))
				nameInput.OnChange(func() { a.myTemplateSaveError = "" })
				nameInput.OnSubmit(func() { a.confirmTemplateSaveDialog() })
				descInput := ui.TextInput(c, &a.myTemplateSaveDesc).FillWidth().FontSize(12.5).Label(T("说明（可选）")).Placeholder(T("这个模板包含什么、适合什么项目"))
				descInput.OnChange(func() { a.myTemplateSaveError = "" })
				descInput.OnSubmit(func() { a.confirmTemplateSaveDialog() })
				if a.myTemplateSaveError != "" {
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
						textT(c, a.myTemplateSaveError).FontSize(11).TextColor(p.Danger).Wrap().Grow(1)
					})
				}
			})
			dialogFooterRow(c, p, func() {
				footer := "保存后可在「新建工程 → 我的模板」中复用"
				if editing {
					footer = "只更新模板名称与说明"
				}
				textT(c, footer).FontSize(10.5).TextColor(p.Text3).Grow(1).SingleLine()
				cancel := iconButton(c, "close-line", "取消", "放弃保存模板")
				if cancel.Clicked() {
					a.cancelTemplateSaveDialog()
				}
				okLabel, okTip := "保存模板", "把当前工程保存到我的模板"
				if editing {
					okLabel, okTip = "保存修改", "更新模板名称与说明"
				}
				ok := primaryIconButton(c, "check-line", okLabel, okTip)
				if ok.Clicked() {
					a.confirmTemplateSaveDialog()
				}
			})
		})
	})
}

func pendingRoutineCount(p *Project) int {
	if p == nil {
		return 0
	}
	return len(p.Routines)
}
