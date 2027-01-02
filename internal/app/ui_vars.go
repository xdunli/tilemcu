package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

// variableSection lets the user pre-create typed project variables and see
// every variable currently known to the project. New variables become
// available in every block's variable dropdown immediately.
func (a *App) variableSection(c *ui.Context, p palette) {
	if a.proj == nil {
		return
	}
	a.proj.NormalizeVariables()
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("code-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
		textT(c, "用户变量").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
		textT(c, fmt.Sprintf("%d 个已声明", len(a.proj.Variables))).FontSize(10.5).TextColor(p.Text3).SingleLine()
	})
	a.variableSectionBody(c, p)
}

// variableSectionBody renders the variable editor card without the section
// heading, so the desktop right-panel tab can supply its own tab bar.
func (a *App) variableSectionBody(c *ui.Context, p palette) {
	if a.proj == nil {
		return
	}
	a.proj.NormalizeVariables()
	card := ui.Column(c).FillWidth().Gap(7).Padding(9).Radius(9).Background(p.Surface2).Border(1, p.Border).Children(func() {
		textT(c, "引用计数 · 全工程重命名 · 输入已有变量名可更新类型/初值").FontSize(9.8).TextColor(p.Text3).Wrap()
		ui.TextInput(c, &a.varNewName).FillWidth().FontSize(11.5).Label(T("变量名")).Placeholder(T("如 temp1 / cad_a / retry_count"))
		if a.varNewType == "" {
			a.varNewType = "int"
		}
		if len(userVarTypeOptions) > 0 && !uiContainsString(userVarTypeOptions, a.varNewType) {
			a.varNewType = "int"
		}
		ui.Select(c, &a.varNewType, userVarTypeOptions).FillWidth().FontSize(11.5).Label(T("类型"))
		ui.TextInput(c, &a.varNewInit).FillWidth().FontSize(11.5).Label(T("初值 / 表达式")).Placeholder(T("0 / 1.5 / false"))
		add := buttonT(c, "").Gap(5).FillWidth().Padding(5, 8).Radius(7).Cursor(ui.CursorPointer)
		if add.Clicked() {
			rawName := a.varNewName
			name := sanitizeInstanceName(rawName)
			if name == "" {
				name = cVarName(rawName)
			}
			if strings.TrimSpace(rawName) != "" {
				existed := a.proj.UserVar(name) != nil
				a.proj.AddVariable(name, a.varNewType, a.varNewInit, "")
				a.varNewName = ""
				a.varNewInit = ""
				a.markEdit()
				a.refreshBlockBuffersKeepLabel()
				if existed {
					a.status = "已更新变量类型/初值：" + name
				} else {
					a.status = "已新建变量：" + name
				}
			}
		}
		add.Children(func() {
			ui.Icon(c, remixIcon("add-line")).FontSize(13).Shrink(0)
			textT(c, "新建变量").FontSize(12).SingleLine()
		})
		if len(a.proj.Variables) > 0 {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for _, v := range a.proj.Variables {
					vd := v
					refs := variableReferences(a.proj, vd.Name)
					row := ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Padding(4, 6).Radius(6).Background(p.Surface).Border(1, p.Border).Children(func() {
						ui.Icon(c, remixIcon("code-line")).FontSize(12).TextColor(p.Accent).Shrink(0)
						if a.varRenameOld == vd.Name {
							ui.Column(c).Grow(1).Gap(4).Children(func() {
								in := ui.TextInput(c, &a.varRenameValue).FillWidth().FontSize(11.5).Label(T("新变量名"))
								in.OnChange(func() {
									a.varRenameError = ""
								})
								ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
									ok := buttonT(c, "").Gap(3).Grow(1).Padding(4, 7).Radius(6).Cursor(ui.CursorPointer)
									if ok.Clicked() {
										a.applyVariableRename()
									}
									ok.Children(func() {
										ui.Icon(c, remixIcon("check-line")).FontSize(12).Shrink(0)
										textT(c, "确定").FontSize(11.5).SingleLine()
									})
									cancel := buttonT(c, "").Gap(3).Grow(1).Padding(4, 7).Radius(6).Cursor(ui.CursorPointer)
									if cancel.Clicked() {
										a.cancelVariableRename()
									}
									cancel.Children(func() {
										ui.Icon(c, remixIcon("close-line")).FontSize(12).Shrink(0)
										textT(c, "取消").FontSize(11.5).SingleLine()
									})
								})
								if a.varRenameError != "" {
									textT(c, a.varRenameError).FontSize(10.2).TextColor(p.Danger).Wrap()
								}
								textT(c, "会同步更新所有积木、表达式、业务代码和新增源码中的引用").FontSize(9.6).TextColor(p.Text3).Wrap()
							})
							return
						}
						ui.Column(c).Grow(1).Gap(0).Children(func() {
							textT(c, vd.Name).Font(monoFont).FontSize(11.5).TextColor(p.Text).SingleLine()
							usageColor := p.Text3
							if len(refs) == 0 {
								usageColor = p.Text4
							}
							usageText := fmt.Sprintf("%s = %s · %s", normalizeVarType(vd.Type), normalizeVarInit(vd.Type, vd.Init), variableReferenceSummary(len(refs)))
							usage := ui.ButtonBase(c).FillWidth().Height(14).Padding(0).Gap(0).AlignItems(ui.Center).Children(func() {
								textT(c, usageText).Font(monoFont).FontSize(9.8).TextColor(usageColor).SingleLine()
							})
							if len(refs) > 0 {
								usage = usage.Cursor(ui.CursorPointer).Tooltip(fmt.Sprintf("点击定位变量 %s 的 %d 处积木引用", vd.Name, len(refs)))
								usage = pressState(usage, usage.Pressed(), 0.02)
								if usage.Clicked() {
									a.locateVariableReferences(vd.Name)
								}
							}
						})
						edit := iconButtonCompact(c, "edit-line", "重命名变量", "重命名变量并同步更新所有引用")
						if edit.Clicked() {
							a.beginVariableRename(vd.Name)
						}
						del := iconButtonCompact(c, "delete-bin-line", "删除变量", "从用户变量表删除该变量（积木引用会回退为自动 int 声明）")
						if del.Clicked() {
							if a.varRenameOld == vd.Name {
								a.cancelVariableRename()
							}
							a.proj.RemoveVariable(vd.Name)
							a.markEdit()
							a.refreshBlockBuffersKeepLabel()
						}
					})
					_ = row
				}
			})
		}
	})
	_ = card
}

func uiContainsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

// variableNameSuggestions returns candidates in a stable order for UI/CLI.
func (a *App) variableNameSuggestions() []string {
	out := a.proj.VariableCandidates()
	sort.Strings(out)
	return out
}
