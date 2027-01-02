package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func hasExactText(tt *ui.Tester, want string) bool {
	for _, s := range tt.Texts() {
		if strings.TrimSpace(s) == want {
			return true
		}
	}
	return false
}

func TestUILayoutSimpleDefaults(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	if a.uiMode != uiModePro {
		t.Fatalf("fresh install should default to pro UI mode, got %q", a.uiMode)
	}
	a.uiMode = uiModeSimple
	for _, id := range []string{"undo", "redo", "pinout", "settings", "guide", "theme", "compile", "canvas_search", "canvas_command", "canvas_auto_layout", "canvas_zoom_out", "canvas_zoom_in", "canvas_zoom_fit"} {
		if got := a.effectiveToolbarPref(id); got != layoutPrefFold {
			t.Fatalf("simple mode should fold %s, got %q", id, got)
		}
	}
	for _, id := range []string{"open", "project", "export"} {
		if got := a.effectiveToolbarPref(id); got != layoutPrefAuto {
			t.Fatalf("simple mode should keep %s on auto, got %q", id, got)
		}
	}
	if got := a.effectivePanelPref("panel_vars"); got != layoutPrefFold {
		t.Fatalf("simple mode should fold variable panel, got %q", got)
	}
	if got := a.effectivePanelPref("panel_pins"); got != layoutPrefFold {
		t.Fatalf("simple mode should fold pin usage panel, got %q", got)
	}
	if got := a.effectivePanelPref("panel_issues"); got != layoutPrefFold {
		t.Fatalf("simple mode should fold project issues panel, got %q", got)
	}
}

func TestUILayoutPreferencesPersistAndApply(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.beginLayoutSettingsDraft()
	a.settingsUIMode = uiModePro
	a.settingsToolbarPrefs["compile"] = layoutPrefFold
	a.settingsToolbarPrefs["pinout"] = layoutPrefShow
	a.settingsToolbarPrefs["guide"] = layoutPrefAuto // auto must not be persisted as explicit
	a.settingsPanelPrefs["panel_vars"] = layoutPrefShow
	a.settingsPanelPrefs["panel_issues"] = layoutPrefFold
	if err := a.applyLayoutSettingsDraft(); err != nil {
		t.Fatalf("apply layout draft: %v", err)
	}
	if a.uiMode != uiModePro || a.effectiveToolbarPref("compile") != layoutPrefFold ||
		a.effectiveToolbarPref("pinout") != layoutPrefShow || a.effectivePanelPref("panel_vars") != layoutPrefShow ||
		a.effectivePanelPref("panel_issues") != layoutPrefFold {
		t.Fatalf("draft did not activate immediately: mode=%s compile=%s pinout=%s vars=%s issues=%s",
			a.uiMode, a.effectiveToolbarPref("compile"), a.effectiveToolbarPref("pinout"),
			a.effectivePanelPref("panel_vars"), a.effectivePanelPref("panel_issues"))
	}
	prefs := loadUIPreferences()
	if prefs.UIMode != uiModePro {
		t.Fatalf("persisted mode = %q, want pro", prefs.UIMode)
	}
	if prefs.ToolbarPrefs["compile"] != layoutPrefFold || prefs.ToolbarPrefs["pinout"] != layoutPrefShow {
		t.Fatalf("persisted toolbar prefs mismatch: %+v", prefs.ToolbarPrefs)
	}
	if _, ok := prefs.ToolbarPrefs["guide"]; ok {
		t.Fatalf("auto preference should not be saved explicitly: %+v", prefs.ToolbarPrefs)
	}
	if prefs.PanelPrefs["panel_vars"] != layoutPrefShow || prefs.PanelPrefs["panel_issues"] != layoutPrefFold {
		t.Fatalf("persisted panel prefs mismatch: %+v", prefs.PanelPrefs)
	}
	reloaded := newApp()
	reloaded.dismissModeHint()
	if reloaded.uiMode != uiModePro || reloaded.effectiveToolbarPref("compile") != layoutPrefFold ||
		reloaded.effectivePanelPref("panel_vars") != layoutPrefShow {
		t.Fatalf("reloaded app did not restore UI layout prefs")
	}

	// Draft cancel/reset helpers: reset should produce clean simple defaults.
	reloaded.beginLayoutSettingsDraft()
	reloaded.resetLayoutSettingsDraft()
	if reloaded.settingsUIMode != uiModePro || len(reloaded.settingsToolbarPrefs) != 0 || len(reloaded.settingsPanelPrefs) != 0 {
		t.Fatalf("reset draft should clear explicit prefs and choose pro mode")
	}
}

func TestSplitOverflowActionsWithPrefs(t *testing.T) {
	mk := func(id string) overflowAction {
		return overflowAction{id: id, width: 100, label: id, render: func() {}}
	}
	actions := []overflowAction{mk("a"), mk("b"), mk("c")}
	prefs := map[string]string{"a": layoutPrefShow, "b": layoutPrefFold, "c": layoutPrefShow}

	// 2 shown actions (100 each) + gaps + More = 2*(8+100)+8+68 = 292.
	shown, hidden := splitOverflowActionsWithPrefs(400, actions, prefs)
	if len(shown) != 2 || len(hidden) != 1 {
		t.Fatalf("wide prefs: shown=%d hidden=%d, want 2/1", len(shown), len(hidden))
	}
	if shown[0].id != "a" || shown[1].id != "c" || hidden[0].id != "b" {
		t.Fatalf("fold pref should move b to menu while preserving order: shown=%v hidden=%v", shown, hidden)
	}

	// Medium width: forced-show buttons win over auto ones. b is folded, a is
	// auto and c is show; only c + More fits, so a is trimmed first.
	midPrefs := map[string]string{"b": layoutPrefFold, "c": layoutPrefShow}
	shown, hidden = splitOverflowActionsWithPrefs(200, actions, midPrefs)
	if len(shown) != 1 || len(hidden) != 2 {
		t.Fatalf("medium prefs: shown=%d hidden=%d, want 1/2", len(shown), len(hidden))
	}
	if shown[0].id != "c" {
		t.Fatalf("forced-show c should be kept over auto a; shown=%v hidden=%v", shown, hidden)
	}
	foundA, foundB := false, false
	for _, it := range hidden {
		if it.id == "a" {
			foundA = true
		}
		if it.id == "b" {
			foundB = true
		}
	}
	if !foundA || !foundB {
		t.Fatalf("auto a should be trimmed and folded b must stay hidden: hidden=%v", hidden)
	}

	// Very narrow: even forced-show c cannot fit with More, so everything folds.
	shown, hidden = splitOverflowActionsWithPrefs(150, actions, prefs)
	if len(shown) != 0 || len(hidden) != 3 {
		t.Fatalf("very narrow prefs: shown=%d hidden=%d, want 0/3", len(shown), len(hidden))
	}

	// noMenu readouts are hidden rather than added to the menu.
	zoom := overflowAction{id: "zoom", width: 42, label: "100%", noMenu: true}
	_, hidden = splitOverflowActionsWithPrefs(40, []overflowAction{zoom}, nil)
	if len(hidden) != 1 || overflowActionIsMenuItem(hidden[0]) {
		t.Fatalf("noMenu action should be hidden but not become a menu item: %+v", hidden)
	}
}

func TestSettingsDialogShowsAndAppliesLayoutCard(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj = NewDemoProject()
	a.openSettingsDialog()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("界面"); err != nil {
		t.Fatalf("click 界面 category failed: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"界面与按钮", "界面模式", "专业", "自定义按钮排列"} {
		if !tt.HasText(want) {
			t.Fatalf("settings dialog missing %q; texts=%v", want, tt.Texts())
		}
	}
	if hasExactText(tt, "顶部工具栏") {
		t.Fatal("per-button layout section should stay collapsed by default")
	}
	if err := tt.Click("自定义按钮排列"); err != nil {
		t.Fatalf("click 自定义按钮排列 failed: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"顶部工具栏", "画布工具栏", "右侧面板模块"} {
		if !hasExactText(tt, want) {
			t.Fatalf("expanded layout settings missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("专业"); err != nil {
		t.Fatalf("click 专业 failed: %v", err)
	}
	if err := tt.Click("保存并应用"); err != nil {
		t.Fatalf("click 保存并应用 failed: %v", err)
	}
	if a.uiMode != uiModePro {
		t.Fatalf("clicking 专业 + 保存并应用 should switch to pro mode, got %q", a.uiMode)
	}
	if prefs := loadUIPreferences(); prefs.UIMode != uiModePro {
		t.Fatalf("pro mode not persisted: %+v", prefs)
	}
	if a.settingsOpen {
		t.Fatal("settings dialog should close after apply")
	}
}

func TestSimpleModeHidesSecondaryToolbarAndRightPanelSections(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.uiMode = uiModeSimple
	a.proj = NewDemoProject()
	tt := ui.NewTester(a.view, 1600, 900)
	tt.Frame()

	// Header keeps only the everyday actions; everything else lives in 更多.
	for _, want := range []string{"打开", "工程", "导出", "更多"} {
		if !hasExactText(tt, want) {
			t.Fatalf("simple header missing %q; texts=%v", want, tt.Texts())
		}
	}
	for _, hidden := range []string{"编译", "引脚", "设置"} {
		if hasExactText(tt, hidden) {
			t.Fatalf("simple header should fold %q into 更多; texts=%v", hidden, tt.Texts())
		}
	}

	// The right-side inspector/property panel starts hidden and only appears on demand.
	for _, hidden := range []string{"收起右侧栏", "属性", "属性与工程体检", "用户变量", "引脚占用", "展开变量与引脚信息"} {
		if tt.HasText(hidden) {
			t.Fatalf("simple mode should keep the right panel hidden until requested, found %q; texts=%v", hidden, tt.Texts())
		}
	}

	// The canvas uses a single compact bar instead of tabs + signature strip.
	for _, hidden := range []string{"可视化画布", "生成代码", "业务代码", "主程序签名"} {
		if tt.HasText(hidden) {
			t.Fatalf("simple canvas should hide %q; texts=%v", hidden, tt.Texts())
		}
	}
	// Simple mode shows a short curated palette without long descriptions.
	if !hasExactText(tt, "常用功能") || !tt.HasText("展开全部积木库") {
		t.Fatalf("simple mode should show the curated everyday palette and an expand-all-library button")
	}
	if tt.HasText("新手常用") {
		t.Fatalf("everyday palette label should not use 新手常用")
	}
	for _, want := range []string{"PWM 输出", "波形发生器启动", "示波器 ADC 采集", "功耗仪初始化", "I2C 初始化", "ADC 采样"} {
		if !tt.HasText(want) {
			t.Fatalf("everyday palette should expose %q directly without expanding the full library; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("阻塞延时指定毫秒数。") || hasExactText(tt, "子程序") || hasExactText(tt, "源码") {
		t.Fatalf("simple palette should hide long descriptions and the routine/source tabs; texts=%v", tt.Texts())
	}
	if tt.HasText("无线模块操作") || tt.HasText("传感器与元器件库") {
		t.Fatalf("simple mode should keep the full block library collapsed by default")
	}
	if tt.HasText("自动布局") {
		t.Fatalf("simple mode should fold canvas auto-layout into 更多")
	}
	if err := tt.Click("展开全部积木库"); err != nil {
		t.Fatalf("click expand full block library: %v", err)
	}
	tt.Frame()
	if !tt.HasText("传感器与元器件库") && !tt.HasText("基础语法") && !tt.HasText("无线模块操作") {
		t.Fatalf("expanding should reveal the full block library; texts=%v", tt.Texts())
	}
	if err := tt.Click("收起，只看常用功能"); err != nil {
		t.Fatalf("click collapse full block library: %v", err)
	}
	tt.Frame()
	if !hasExactText(tt, "常用功能") || tt.HasText("传感器与元器件库") {
		t.Fatalf("collapsing should return to the curated everyday palette")
	}

	// 更多 exposes the rest of the app (new/save, info panel, pro mode, folded tools).
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("click header 更多: %v", err)
	}
	labels := tt.Menu()
	joined := strings.Join(labels, " | ")
	for _, want := range []string{"新建工程 / 模板…", "保存工程", "子程序画布", "源码文件", "变量与引脚", "切换到专业模式", "引脚图", "编译固件"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("更多 menu missing %q: %s", want, joined)
		}
	}

	// Opening 变量与引脚 from 更多 brings up the variable/pin inspector on demand.
	a.simpleInfoPanelOpen = true
	a.clearSelection()
	tt.Frame()
	if !tt.HasText("变量与引脚") || !tt.HasText("用户变量") || !tt.HasText("引脚占用") {
		t.Fatalf("on-demand variable/pin panel missing content; texts=%v", tt.Texts())
	}

	// Selecting a block opens a compact property inspector with only parameter editing.
	main := a.proj.Main()
	if main == nil || len(main.Blocks) == 0 {
		t.Fatal("demo project has no main blocks")
	}
	a.selectedBlockID = main.Blocks[0].ID
	a.simpleInfoPanelOpen = false
	tt.Frame()
	if !hasExactText(tt, "属性") || !tt.HasText("删除代码块") || !tt.HasText("复制代码块") {
		t.Fatalf("selecting a block should open the compact inspector; texts=%v", tt.Texts())
	}
	for _, hidden := range []string{"显示名称", "兼容型号", "同系列型号", "自动接回删除", "批量设置", "选择同类"} {
		if tt.HasText(hidden) {
			t.Fatalf("simple inspector should hide advanced field %q; texts=%v", hidden, tt.Texts())
		}
	}
}

func TestSimpleModeCorePaletteCoversCommonFunctions(t *testing.T) {
	seen := map[string]bool{}
	for _, typ := range simpleCoreBlockTypes {
		if seen[typ] {
			t.Fatalf("duplicate block type in simple everyday palette: %s", typ)
		}
		seen[typ] = true
		def := BlockDefByType(typ)
		if def == nil || def.Hidden {
			t.Fatalf("simple everyday palette references missing or hidden block %q", typ)
		}
	}
	if len(seen) < 50 {
		t.Fatalf("simple everyday palette has %d blocks, want at least 50", len(seen))
	}
}

func TestSimpleModeProjectRenameUsesDialog(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj.Name = "旧工程名"
	a.openRenameDialog("project", a.proj.Name, a.proj.Name)
	a.renameValue = "新工程名"
	a.applyRenameDialog()
	if a.renameOpen {
		t.Fatal("rename dialog should close after applying")
	}
	if a.proj.Name != "新工程名" || a.projectNameEdit != "新工程名" {
		t.Fatalf("project rename not applied: name=%q edit=%q", a.proj.Name, a.projectNameEdit)
	}
}

func TestProModeShowsAllToolbarButtonsImmediately(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.proj = NewDemoProject()
	a.uiMode = uiModePro
	for _, id := range []string{"pinout", "guide", "theme", "compile", "export", "settings"} {
		if a.effectiveToolbarPref(id) == layoutPrefFold {
			t.Fatalf("pro mode should not fold %s", id)
		}
	}
	if a.effectivePanelPref("panel_vars") != layoutPrefShow || a.effectivePanelPref("panel_pins") != layoutPrefShow {
		t.Fatal("pro mode should show variable and pin panels by default")
	}
	tt := ui.NewTester(a.view, 1600, 900)
	for _, want := range []string{"引脚", "编译", "导出", "设置"} {
		if !hasExactText(tt, want) {
			t.Fatalf("pro mode wide toolbar missing %q", want)
		}
	}
	if !tt.HasText("用户变量") || !tt.HasText("引脚占用") {
		t.Fatal("pro mode should show variable and pin panel tabs by default")
	}
}
