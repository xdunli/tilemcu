package app

import (
	"strings"
)

// UI layout preferences let users keep the interface approachable without
// removing capabilities: every toolbar button can stay in the foreground,
// follow the automatic width-based overflow, or be folded into the "更多" menu.
const (
	uiModeSimple = "simple"
	uiModePro    = "pro"

	layoutPrefAuto = "auto"
	layoutPrefShow = "show"
	layoutPrefFold = "fold"
)

type layoutButtonSpec struct {
	ID    string
	Label string
	Hint  string
}

var mainToolbarButtonSpecs = []layoutButtonSpec{
	{ID: "undo", Label: "撤销", Hint: "撤销上一步操作"},
	{ID: "redo", Label: "重做", Hint: "恢复刚才撤销的操作"},
	{ID: "open", Label: "打开工程", Hint: "顶部「打开」按钮"},
	{ID: "project", Label: "工程菜单", Hint: "新建、打开、保存、导入等工程操作"},
	{ID: "pinout", Label: "引脚图", Hint: "查看芯片引脚分配"},
	{ID: "settings", Label: "工程设置", Hint: "打开工程设置弹窗"},
	{ID: "compile", Label: "编译", Hint: "编译固件；下拉还包含烧录与串口监视器"},
	{ID: "export", Label: "导出", Hint: "一键导出工程；下拉包含导出设置"},
	{ID: "guide", Label: "上手指南", Hint: "打开内置上手指南"},
	{ID: "theme", Label: "主题切换", Hint: "切换深色 / 浅色主题"},
}

var canvasToolbarButtonSpecs = []layoutButtonSpec{
	{ID: "canvas_search", Label: "工程搜索", Hint: "画布工具栏上的搜索与替换按钮（Ctrl+F）"},
	{ID: "canvas_command", Label: "命令面板", Hint: "画布工具栏上的命令面板按钮（Ctrl+Shift+P）"},
	{ID: "canvas_auto_layout", Label: "自动布局", Hint: "按连线拓扑整理当前画布"},
	{ID: "canvas_zoom_out", Label: "缩小画布", Hint: "画布工具栏的缩小按钮"},
	{ID: "canvas_zoom_fit", Label: "适应画布", Hint: "缩放到适合当前画布全部积木"},
	{ID: "canvas_zoom_in", Label: "放大画布", Hint: "画布工具栏的放大按钮"},
}

var rightPanelSectionSpecs = []layoutButtonSpec{
	{ID: "panel_vars", Label: "变量管理", Hint: "右侧面板显示变量列表"},
	{ID: "panel_pins", Label: "引脚占用", Hint: "右侧面板显示引脚占用列表"},
	{ID: "panel_issues", Label: "工程体检", Hint: "右侧面板显示冲突、警告和修复建议"},
}

// Simple mode only keeps the everyday essentials in front: 打开 / 工程 / 导出 / 更多.
// Everything else (including 编译) is one click away in the "更多" menu, the
// palette "全部积木库" toggle, or an on-demand inspector / 变量与引脚 panel.
var simpleModeFoldButtons = map[string]bool{
	"undo":               true,
	"redo":               true,
	"compile":            true,
	"pinout":             true,
	"settings":           true,
	"guide":              true,
	"theme":              true,
	"canvas_search":      true,
	"canvas_command":     true,
	"canvas_auto_layout": true,
	"canvas_zoom_out":    true,
	"canvas_zoom_in":     true,
	"canvas_zoom_fit":    true,
	"block_encapsulate":  true,
	"block_rotate":       true,
	"block_mute":         true,
	"simple_templates":   true,
	"simple_save":        true,
	"simple_routines":    true,
	"simple_sources":     true,
	"simple_info":        true,
	"simple_mode_toggle": true,
}

func (a *App) isSimpleMode() bool {
	return a.uiMode != uiModePro
}

// rightSidebarVisible hides the whole desktop inspector in simple mode until a
// block/edge is selected or the user explicitly opens 变量与引脚. Pro mode keeps
// the full right panel always available.
func (a *App) rightSidebarVisible() bool {
	if !a.isSimpleMode() {
		return true
	}
	if a.simpleInfoPanelOpen {
		return true
	}
	if a.selectedBlockCount() > 0 || a.selectedEdgeCount() > 0 {
		return true
	}
	return false
}

// rightSidebarOpen reports whether the desktop layout should render the right
// panel. Pro mode keeps the collapsible panel; simple mode treats it as an
// on-demand sheet without a collapse strip.
func (a *App) rightSidebarOpen() bool {
	if a.isSimpleMode() {
		return a.rightSidebarVisible()
	}
	return !a.rightSidebarCollapsed
}

// setUIMode switches between the calm simple workspace and the full pro
// workspace and persists the choice without touching other preferences.
func (a *App) setUIMode(mode string) {
	if a.modeHintVisible {
		a.dismissModeHint()
	}
	mode = normalizeUIMode(mode)
	if a.uiMode == mode {
		return
	}
	a.uiMode = mode
	a.toolbarPrefsCacheValid = false
	a.simpleInfoPanelOpen = false
	if mode == uiModePro {
		a.rightSidebarCollapsed = false
	} else {
		a.rightPanelMoreOpen = false
	}
	prefs := loadUIPreferences()
	prefs.UIMode = mode
	if err := saveUIPreferences(prefs); err != nil {
		a.status = "切换界面模式失败：" + err.Error()
	} else {
		a.status = "已切换到" + a.uiModeLabel()
		if mode == uiModeSimple {
			a.status = "已切换到简洁模式 · 只保留常用按钮"
		}
	}
	a.redraw()
}

var simpleModeFoldPanels = map[string]bool{
	"panel_vars":   true,
	"panel_pins":   true,
	"panel_issues": true,
}

func normalizeUIMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case uiModeSimple, "basic", "easy", "简洁":
		return uiModeSimple
	case uiModePro, "professional", "full", "专业":
		return uiModePro
	default:
		return uiModePro
	}
}

func normalizeLayoutPref(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case layoutPrefShow, "on", "foreground", "前台":
		return layoutPrefShow
	case layoutPrefFold, "more", "collapse", "折叠":
		return layoutPrefFold
	default:
		return layoutPrefAuto
	}
}

func cloneStringPrefMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = normalizeLayoutPref(v)
	}
	return out
}

func cleanExplicitLayoutPrefs(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		v = normalizeLayoutPref(v)
		if v == layoutPrefShow || v == layoutPrefFold {
			out[k] = v
		}
	}
	return out
}

func (a *App) loadLayoutPreferencesFrom(prefs uiPreferences) {
	a.uiMode = normalizeUIMode(prefs.UIMode)
	a.toolbarPrefs = cloneStringPrefMap(prefs.ToolbarPrefs)
	a.panelPrefs = cloneStringPrefMap(prefs.PanelPrefs)
	a.toolbarPrefsCacheValid = false
}

// effectiveToolbarPref returns the explicit user choice first, then the
// simple/pro mode default, else "auto" (width-based automatic overflow).
func (a *App) effectiveToolbarPref(id string) string {
	if id == "" {
		return layoutPrefAuto
	}
	if v := normalizeLayoutPref(a.toolbarPrefs[id]); v != layoutPrefAuto {
		return v
	}
	if a.uiMode != uiModePro && simpleModeFoldButtons[id] {
		return layoutPrefFold
	}
	return layoutPrefAuto
}

// effectiveToolbarPrefs snapshots the effective state of every configurable
// button for the overflow splitter.
func (a *App) effectiveToolbarPrefs() map[string]string {
	if a.toolbarPrefsCacheValid && a.toolbarPrefsCacheMode == a.uiMode && a.toolbarPrefsCache != nil {
		return a.toolbarPrefsCache
	}
	out := make(map[string]string, len(mainToolbarButtonSpecs)+len(canvasToolbarButtonSpecs)+len(simpleModeFoldButtons))
	for _, sp := range mainToolbarButtonSpecs {
		out[sp.ID] = a.effectiveToolbarPref(sp.ID)
	}
	for _, sp := range canvasToolbarButtonSpecs {
		out[sp.ID] = a.effectiveToolbarPref(sp.ID)
	}
	for id := range simpleModeFoldButtons {
		if _, ok := out[id]; !ok {
			out[id] = a.effectiveToolbarPref(id)
		}
	}
	a.toolbarPrefsCache = out
	a.toolbarPrefsCacheMode = a.uiMode
	a.toolbarPrefsCacheValid = true
	return out
}

func (a *App) effectivePanelPref(id string) string {
	if v := normalizeLayoutPref(a.panelPrefs[id]); v != layoutPrefAuto {
		return v
	}
	if a.uiMode != uiModePro && simpleModeFoldPanels[id] {
		return layoutPrefFold
	}
	if id == "panel_vars" || id == "panel_pins" || id == "panel_issues" {
		return layoutPrefShow
	}
	return layoutPrefAuto
}

func (a *App) uiModeLabel() string {
	if a.uiMode == uiModePro {
		return "专业模式"
	}
	return "简洁模式"
}

// beginLayoutSettingsDraft snapshots the current UI prefs into the settings
// modal drafts so Cancel leaves preferences untouched.
func (a *App) beginLayoutSettingsDraft() {
	a.settingsUIMode = normalizeUIMode(a.uiMode)
	a.settingsToolbarPrefs = cloneStringPrefMap(a.toolbarPrefs)
	a.settingsPanelPrefs = cloneStringPrefMap(a.panelPrefs)
}

func (a *App) resetLayoutSettingsDraft() {
	a.settingsUIMode = uiModePro
	a.settingsToolbarPrefs = map[string]string{}
	a.settingsPanelPrefs = map[string]string{}
}

// applyLayoutSettingsDraft persists the modal drafts into preferences.json and
// activates them immediately.
func (a *App) applyLayoutSettingsDraft() error {
	nextMode := normalizeUIMode(a.settingsUIMode)
	if a.modeHintVisible && nextMode != a.uiMode {
		a.dismissModeHint()
	}
	prefs := loadUIPreferences()
	prefs.UIMode = nextMode
	prefs.ToolbarPrefs = cleanExplicitLayoutPrefs(a.settingsToolbarPrefs)
	prefs.PanelPrefs = cleanExplicitLayoutPrefs(a.settingsPanelPrefs)
	if err := saveUIPreferences(prefs); err != nil {
		return err
	}
	a.loadLayoutPreferencesFrom(prefs)
	return nil
}
