package app

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	onboardingChipTarget = "STM32F103C8T6"
	onboardingStartChip  = "STC89C52RC"
	onboardingStartPin   = "PA5"
	onboardingNewPin     = "PA6"
	onboardingStepCount  = 8
)

// onboardingState holds the interactive new-user tour. It lives on the App
// struct and is only mutated on the UI thread; warmPaused is the only field
// read from the background warmup goroutine.
type onboardingState struct {
	active bool
	done   bool
	step   int
	// fromFirstRun is true when the tour started from the first-launch prompt.
	// Skipping/finishing then stays in the tutorial project instead of trying
	// to restore a project that never existed.
	fromFirstRun bool

	prevProj           *Project
	prevPath           string
	prevHome           bool
	prevDirty          bool
	prevSavedDigest    string
	prevSelectedBlk    string
	prevSelectedEdge   string
	prevRoutineID      string
	prevCenterTab      int
	prevLeftTab        int
	prevRightCollapsed bool
	prevRightWidth     float32
	prevUILeftCollapse bool

	tutorialInitID   string
	tutorialLoopID   string
	tutorialToggleID string
	chipPickerSeen   bool

	// Current-frame window rects recorded by the regular UI build so the tour
	// spotlight always points at the real element, not a hard-coded position.
	targets map[string]ui.Rect

	doneAt    time.Time
	winW      float32
	winH      float32
	particles []confettiParticle

	warmPaused atomic.Bool
}

type confettiParticle struct {
	ox, oy   float32
	vx, vy   float32
	rot0     float32
	vrot     float32
	w, h     float32
	phase    float32
	flutter  float32
	shape    int
	colorIdx int
}

func (a *App) recordOnboardingTarget(key string, r ui.Rect) {
	if a == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	if a.onboarding.targets == nil {
		a.onboarding.targets = map[string]ui.Rect{}
	}
	a.onboarding.targets[key] = r
}

func (a *App) onboardingTarget(key string) (ui.Rect, bool) {
	if a.onboarding.targets == nil {
		return ui.Rect{}, false
	}
	r, ok := a.onboarding.targets[key]
	return r, ok && r.W > 1 && r.H > 1
}

// onboardingTutorialProject builds the small starter used by the guided tour.
// The chip intentionally starts on a different model so the user has to search
// and switch to STM32F103C8T6 during step 2.
func onboardingTutorialProject() *Project {
	startChip := onboardingStartChip
	if lookupChip(startChip) == nil {
		startChip = DefaultChipName
	}
	p := NewProject("LED 闪烁入门", startChip)
	main := p.Main()
	initB := p.AddBlock(main, "gpio.init", 120, 120)
	if initB != nil {
		initB.Label = "LED 初始化"
		initB.Params["pin"] = onboardingStartPin
		initB.Params["mode"] = "推挽输出"
	}
	loop := p.AddBlock(main, "flow.loop", 410, 120)
	if loop != nil {
		loop.Label = "主循环"
		loop.Params["condition"] = "1"
	}
	if initB != nil && loop != nil {
		p.AddEdge(main, initB.ID, "out", loop.ID, "in")
	}
	p.AutoLayout(main)
	return p
}

func (a *App) startOnboarding(fromFirstRun bool) {
	if a == nil || a.onboarding.active {
		return
	}
	// Persist the seen flag for first-run starts (the prompt already does, but
	// keep this robust if another entry point launches the tour).
	a.modeHintVisible = false
	a.modeHintEligible = false
	a.onboarding.warmPaused.Store(true)

	if !fromFirstRun {
		prevCenter := a.centerTab
		prevLeft := a.leftTab
		a.onboarding.prevProj = a.proj
		a.onboarding.prevPath = a.projectPath
		a.onboarding.prevHome = a.homeOpen
		a.onboarding.prevDirty = a.projectDirty
		a.onboarding.prevSavedDigest = a.savedDigest
		a.onboarding.prevSelectedBlk = a.selectedBlockID
		a.onboarding.prevSelectedEdge = a.selectedEdgeID
		a.onboarding.prevRoutineID = a.curRoutineID
		a.onboarding.prevCenterTab = prevCenter
		a.onboarding.prevLeftTab = prevLeft
		a.onboarding.prevRightCollapsed = a.rightSidebarCollapsed
		a.onboarding.prevRightWidth = a.rightSidebarWidth
		a.onboarding.prevUILeftCollapse = a.leftSidebarCollapsed
	} else {
		a.onboarding.prevProj = nil
		a.onboarding.prevPath = ""
		a.onboarding.prevHome = true
		a.onboarding.prevDirty = false
		a.onboarding.prevSavedDigest = ""
	}

	a.onboarding.active = true
	a.onboarding.done = false
	a.onboarding.step = 0
	a.onboarding.fromFirstRun = fromFirstRun
	a.onboarding.chipPickerSeen = false
	a.onboarding.tutorialInitID = ""
	a.onboarding.tutorialLoopID = ""
	a.onboarding.tutorialToggleID = ""
	a.onboarding.targets = map[string]ui.Rect{}
	a.onboarding.particles = nil
	a.onboarding.doneAt = time.Time{}

	p := onboardingTutorialProject()
	main := p.Main()
	for _, b := range main.Blocks {
		switch b.Type {
		case "gpio.init":
			a.onboarding.tutorialInitID = b.ID
		case "flow.loop":
			a.onboarding.tutorialLoopID = b.ID
		}
	}
	a.homeOpen = false
	a.adoptProject(p, "", "新手引导：一起完成一个 LED 闪烁小项目", 0)
	a.projectDirty = false
	a.savedDigest = projectDigest(p)
	a.leftSidebarCollapsed = false
	a.rightSidebarCollapsed = false
	a.rightPanelMoreOpen = false
	a.leftTab = 0
	a.centerTab = 0
	a.pendingFit = true
	a.clearPaletteSearch()
	a.paletteExpanded = ""
	a.enterOnboardingStep(0)
	a.redraw()
}

func (a *App) skipOnboarding() {
	if !a.onboarding.active {
		return
	}
	fromFirstRun := a.onboarding.fromFirstRun
	prevHome := a.onboarding.prevHome
	prevProj := a.onboarding.prevProj
	prevPath := a.onboarding.prevPath
	prevDirty := a.onboarding.prevDirty
	prevDigest := a.onboarding.prevSavedDigest
	prevLeft := a.onboarding.prevLeftTab
	prevRightCollapsed := a.onboarding.prevRightCollapsed

	if a.chipPickerOpen {
		a.chipPickerOpen = false
	}
	a.onboarding.active = false
	a.onboarding.done = false
	a.onboarding.particles = nil
	a.onboarding.warmPaused.Store(false)
	a.onboarding.targets = nil

	if fromFirstRun {
		a.projectDirty = false
		a.savedDigest = projectDigest(a.proj)
		a.showHome()
		a.status = "已跳过新手引导，可随时从上手指南重新进入"
		return
	}
	if prevProj != nil {
		a.adoptProject(prevProj, prevPath, "已跳过新手引导，返回之前的工程", prevLeft)
		a.projectDirty = prevDirty
		a.savedDigest = prevDigest
		a.rightSidebarCollapsed = prevRightCollapsed
		if prevHome {
			a.showHome()
		}
	}
	a.redraw()
}

func (a *App) finishOnboarding() {
	if !a.onboarding.active {
		return
	}
	a.onboarding.active = false
	a.onboarding.done = true
	a.onboarding.doneAt = time.Now()
	a.onboarding.particles = nil
	a.onboarding.targets = nil
	a.onboarding.warmPaused.Store(false)
	if a.chipPickerOpen {
		a.chipPickerOpen = false
	}
	a.projectDirty = false
	a.savedDigest = projectDigest(a.proj)
	a.redraw()
}

func (a *App) dismissOnboardingCelebration() {
	if !a.onboarding.done {
		return
	}
	fromFirstRun := a.onboarding.fromFirstRun
	prevHome := a.onboarding.prevHome
	prevProj := a.onboarding.prevProj
	prevPath := a.onboarding.prevPath
	prevDirty := a.onboarding.prevDirty
	prevDigest := a.onboarding.prevSavedDigest
	prevLeft := a.onboarding.prevLeftTab
	prevRightCollapsed := a.onboarding.prevRightCollapsed

	a.onboarding.done = false
	a.onboarding.particles = nil
	a.onboarding.doneAt = time.Time{}

	if fromFirstRun || prevProj == nil {
		// Keep any export dialog opened on the final step so the user can pick
		// a folder and finish generating the project right away.
		a.redraw()
		return
	}
	a.exportOpen = false
	a.adoptProject(prevProj, prevPath, "已返回之前的工程", prevLeft)
	a.projectDirty = prevDirty
	a.savedDigest = prevDigest
	a.rightSidebarCollapsed = prevRightCollapsed
	if prevHome {
		a.showHome()
	}
	a.redraw()
}

// onboardingToggleBlock returns the tutorial toggle block if it exists.
func (a *App) onboardingToggleBlock() *Block {
	if a.proj == nil {
		return nil
	}
	r := a.proj.Main()
	if r == nil {
		return nil
	}
	if a.onboarding.tutorialToggleID != "" {
		if b := r.BlockByID(a.onboarding.tutorialToggleID); b != nil {
			return b
		}
	}
	for _, b := range r.Blocks {
		if b != nil && b.Type == "gpio.toggle" {
			return b
		}
	}
	return nil
}

func (a *App) ensureOnboardingToggleBlock() *Block {
	if b := a.onboardingToggleBlock(); b != nil {
		a.onboarding.tutorialToggleID = b.ID
		return b
	}
	if a.proj == nil {
		return nil
	}
	r := a.proj.Main()
	if r == nil {
		return nil
	}
	x, y := float32(680), float32(140)
	b := a.proj.AddBlock(r, "gpio.toggle", x, y)
	if b == nil {
		return nil
	}
	b.Label = "翻转 LED"
	b.Params["pin"] = onboardingStartPin
	a.onboarding.tutorialToggleID = b.ID
	a.markEdit()
	a.selectedBlockID = b.ID
	a.selectedEdgeID = ""
	a.centerTab = 0
	a.pendingFit = true
	a.refreshBlockBuffersKeepLabel()
	return b
}

func (a *App) onboardingHasEdge() bool {
	if a.proj == nil {
		return false
	}
	r := a.proj.Main()
	if r == nil {
		return false
	}
	loop := r.BlockByID(a.onboarding.tutorialLoopID)
	toggle := a.onboardingToggleBlock()
	if loop == nil || toggle == nil {
		return false
	}
	for _, e := range r.Edges {
		if e.From == loop.ID && e.FromPort == "body" && e.To == toggle.ID && e.ToPort == "in" {
			return true
		}
	}
	return false
}

func (a *App) ensureOnboardingEdge() {
	if a.onboardingHasEdge() {
		return
	}
	if a.proj == nil {
		return
	}
	r := a.proj.Main()
	if r == nil {
		return
	}
	loop := r.BlockByID(a.onboarding.tutorialLoopID)
	toggle := a.onboardingToggleBlock()
	if loop == nil || toggle == nil {
		return
	}
	a.proj.AddEdge(r, loop.ID, "body", toggle.ID, "in")
	a.markEdit()
	a.selectedBlockID = toggle.ID
	a.selectedEdgeID = ""
	a.refreshBlockBuffersKeepLabel()
}

func (a *App) setOnboardingPin(pin string) {
	b := a.onboardingToggleBlock()
	if b == nil {
		return
	}
	def := BlockDefByType(b.Type)
	if def == nil {
		return
	}
	for _, pd := range def.Params {
		if pd.Key == "pin" {
			a.applyParamChange(b, pd, pin)
			break
		}
	}
	b.Params["pin"] = pin
	a.markEdit()
	a.refreshBlockBuffersKeepLabel()
}

func (a *App) chooseOnboardingChip() {
	if a.chipPickerOpen {
		a.chipPickerOpen = false
	}
	if a.proj != nil && !strings.EqualFold(a.proj.Chip, onboardingChipTarget) {
		if lookupChip(onboardingChipTarget) != nil {
			a.applyChipChange(onboardingChipTarget)
		} else {
			a.proj.Chip = onboardingChipTarget
			a.markEdit()
		}
	}
	// The tutorial starter began on an 8051 pin; map it back to PA5 now that
	// the project targets STM32F103C8T6.
	if a.proj != nil {
		r := a.proj.Main()
		if r != nil {
			if initB := r.BlockByID(a.onboarding.tutorialInitID); initB != nil {
				initB.Params["pin"] = onboardingStartPin
				initB.Params["mode"] = "推挽输出"
			}
			if toggle := a.onboardingToggleBlock(); toggle != nil {
				toggle.Params["pin"] = onboardingStartPin
			}
		}
		a.refreshBlockBuffersKeepLabel()
	}
	a.redraw()
}

func (a *App) onboardingPaletteHasToggle() bool {
	if a.proj == nil {
		return false
	}
	query := strings.ToLower(strings.TrimSpace(a.paletteSearch))
	if query == "" {
		return false
	}
	for _, row := range a.paletteRowsForUI(query) {
		if row.blockType == "gpio.toggle" {
			return true
		}
	}
	return false
}

func (a *App) enterOnboardingStep(step int) {
	if step < 0 {
		step = 0
	}
	if step > onboardingStepCount-1 {
		step = onboardingStepCount - 1
	}
	a.onboarding.step = step
	switch step {
	case 0:
		a.centerTab = 0
		a.leftSidebarCollapsed = false
		a.rightSidebarCollapsed = false
		a.clearPaletteSearch()
		a.paletteExpanded = ""
	case 1:
		a.centerTab = 0
	case 2:
		a.leftSidebarCollapsed = false
		a.leftTab = 0
		a.centerTab = 0
		a.clearPaletteSearch()
		a.paletteExpanded = ""
	case 3:
		a.leftSidebarCollapsed = false
		a.leftTab = 0
		if !a.onboardingPaletteHasToggle() {
			a.paletteSearchDraft = "翻转"
			a.applyPaletteSearch()
			a.paletteExpanded = ""
		}
	case 4:
		a.centerTab = 0
		a.rightSidebarCollapsed = false
		if t := a.onboardingToggleBlock(); t != nil {
			a.selectedBlockID = t.ID
			a.selectedEdgeID = ""
		}
		a.requestFit()
	case 5:
		a.centerTab = 0
		a.rightSidebarCollapsed = false
		a.simpleInfoPanelOpen = true
		if t := a.onboardingToggleBlock(); t != nil {
			a.selectedBlockID = t.ID
			a.selectedEdgeID = ""
		}
	case 6:
		a.centerTab = 0
		a.rightSidebarCollapsed = false
	case 7:
		a.leftSidebarCollapsed = false
		a.rightSidebarCollapsed = false
	}
}

func (a *App) syncOnboardingProgress() {
	if !a.onboarding.active {
		return
	}
	advance := func(to int) {
		a.enterOnboardingStep(to)
	}
	switch a.onboarding.step {
	case 0:
		if a.chipPickerOpen {
			a.onboarding.chipPickerSeen = true
			advance(1)
		}
	case 1:
		targetChosen := a.proj != nil && strings.EqualFold(a.proj.Chip, onboardingChipTarget)
		if !a.chipPickerOpen && a.onboarding.chipPickerSeen && targetChosen {
			advance(2)
		} else if !a.chipPickerOpen && targetChosen && a.onboarding.chipPickerSeen {
			advance(2)
		}
	case 2:
		if strings.TrimSpace(a.paletteSearch) != "" {
			advance(3)
		}
	case 3:
		if a.onboardingToggleBlock() != nil {
			advance(4)
		}
	case 4:
		if a.onboardingHasEdge() {
			advance(5)
		}
	case 5:
		if t := a.onboardingToggleBlock(); t != nil && t.Params["pin"] != onboardingStartPin {
			advance(6)
		}
	case 6:
		if a.centerTab == 1 {
			advance(7)
		}
	case 7:
		if a.exportOpen || (a.proj != nil && strings.TrimSpace(a.proj.ExportDir) != "") {
			a.finishOnboarding()
		}
	}
}

// onboardingPrimaryAction runs the fallback action attached to the coach
// card's primary button. It lets a user advance even if they cannot or do not
// want to perform the exact drag/click themselves.
func (a *App) onboardingPrimaryAction() {
	switch a.onboarding.step {
	case 0:
		if !a.chipPickerOpen {
			a.openChipPicker("header")
		}
		a.redraw()
	case 1:
		a.chooseOnboardingChip()
	case 2:
		a.paletteSearchDraft = "翻转"
		a.applyPaletteSearch()
		a.redraw()
	case 3:
		if a.ensureOnboardingToggleBlock() != nil {
			a.enterOnboardingStep(4)
		}
		a.redraw()
	case 4:
		a.ensureOnboardingEdge()
		a.enterOnboardingStep(5)
		a.redraw()
	case 5:
		if t := a.onboardingToggleBlock(); t != nil && t.Params["pin"] != onboardingStartPin {
			a.enterOnboardingStep(6)
		} else {
			a.setOnboardingPin(onboardingNewPin)
			a.enterOnboardingStep(6)
		}
		a.redraw()
	case 6:
		a.centerTab = 1
		a.retrySDKSupportOnDemand(true)
		a.enterOnboardingStep(7)
		a.redraw()
	case 7:
		if !a.dialogBusy {
			a.startExport()
		}
		a.finishOnboarding()
	}
}

func (a *App) onboardingPortsRect(winW, winH float32) ui.Rect {
	if a.proj == nil || a.canvasW <= 0 || a.canvasH <= 0 {
		return ui.Rect{}
	}
	r := a.proj.Main()
	if r == nil {
		return ui.Rect{}
	}
	loop := r.BlockByID(a.onboarding.tutorialLoopID)
	toggle := a.onboardingToggleBlock()
	if loop == nil || toggle == nil {
		return ui.Rect{}
	}
	ldef := BlockDefByType(loop.Type)
	tdef := BlockDefByType(toggle.Type)
	lx, ly, ok1 := portWorldPos(loop, ldef, true, "body")
	tx, ty, ok2 := portWorldPos(toggle, tdef, false, "in")
	if !ok1 || !ok2 {
		return ui.Rect{}
	}
	slx, sly := a.worldToScreen(lx, ly)
	stx, sty := a.worldToScreen(tx, ty)
	slx += a.canvasWinX
	sly += a.canvasWinY
	stx += a.canvasWinX
	sty += a.canvasWinY
	minX, maxX := slx, stx
	if maxX < minX {
		minX, maxX = maxX, minX
	}
	minY, maxY := sly, sty
	if maxY < minY {
		minY, maxY = maxY, minY
	}
	const pad = float32(26)
	rect := ui.Rect{X: minX - pad, Y: minY - pad, W: maxX - minX + pad*2, H: maxY - minY + pad*2}
	if rect.W < 80 {
		rect.X -= (80 - rect.W) / 2
		rect.W = 80
	}
	if rect.H < 60 {
		rect.Y -= (60 - rect.H) / 2
		rect.H = 60
	}
	return rect
}

func (a *App) onboardingSpotlightRect(winW, winH float32) ui.Rect {
	step := a.onboarding.step
	var r ui.Rect
	switch step {
	case 0:
		r, _ = a.onboardingTarget("chip-button")
	case 1:
		r, _ = a.onboardingTarget("chip-search")
		if r.W <= 0 {
			r, _ = a.onboardingTarget("chip-dialog")
		}
	case 2:
		r, _ = a.onboardingTarget("palette-search")
	case 3:
		r, _ = a.onboardingTarget("palette-toggle")
		if r.W <= 0 {
			r, _ = a.onboardingTarget("palette-search")
		}
	case 4:
		r = a.onboardingPortsRect(winW, winH)
	case 5:
		r, _ = a.onboardingTarget("right-panel")
	case 6:
		r, _ = a.onboardingTarget("code-tab")
		if r.W <= 0 {
			r, _ = a.onboardingTarget("center-area")
		}
	case 7:
		r, _ = a.onboardingTarget("export-button")
	}
	if r.W < 4 || r.H < 4 {
		return ui.Rect{}
	}
	// Keep the spotlight inside the viewport with a small inset.
	const pad = float32(5)
	r.X -= pad
	r.Y -= pad
	r.W += pad * 2
	r.H += pad * 2
	if r.X < 2 {
		r.W -= 2 - r.X
		r.X = 2
	}
	if r.Y < 2 {
		r.H -= 2 - r.Y
		r.Y = 2
	}
	if r.X+r.W > winW-2 {
		r.W = winW - 2 - r.X
	}
	if r.Y+r.H > winH-2 {
		r.H = winH - 2 - r.Y
	}
	if r.W < 8 || r.H < 8 {
		return ui.Rect{}
	}
	return r
}

type onboardingStepCopy struct {
	icon, title, body, action string
	hasAction                 bool
}

func onboardingStepInfo(step int) onboardingStepCopy {
	switch step {
	case 0:
		return onboardingStepCopy{
			icon: "cpu-line", title: "打开芯片库",
			body:   "点击顶部高亮的芯片按钮，打开芯片选择器。项目一开始是 8051 芯片，我们把它换成更常用的 STM32。",
			action: "帮我打开芯片库", hasAction: true,
		}
	case 1:
		return onboardingStepCopy{
			icon: "search-line", title: "搜索并配置 MCU",
			body:   "在搜索框输入「STM32F103C8T6」，选中它并点击确认。也可以直接点下面的按钮让引导帮你选好。",
			action: "选择 STM32F103C8T6", hasAction: true,
		}
	case 2:
		return onboardingStepCopy{
			icon: "apps-line", title: "搜索模块",
			body:   "在左侧积木搜索框输入「翻转」并按回车或点搜索按钮，找到「GPIO 翻转」积木。",
			action: "帮我搜索「翻转」", hasAction: true,
		}
	case 3:
		return onboardingStepCopy{
			icon: "drag-move-2-line", title: "拖动模块",
			body:   "把左侧搜索结果里的「GPIO 翻转」拖到右边画布空白处（点一下积木也可以直接添加）。",
			action: "帮我添加「GPIO 翻转」", hasAction: true,
		}
	case 4:
		return onboardingStepCopy{
			icon: "git-commit-line", title: "连接积木",
			body:   "从「主循环」右侧的圆点拖出一条线，连到「翻转 LED」左侧的圆点，告诉程序循环里要做什么。",
			action: "帮我连好这条线", hasAction: true,
		}
	case 5:
		return onboardingStepCopy{
			icon: "settings-3-line", title: "修改参数",
			body:   "选中「翻转 LED」，在右侧属性面板把引脚从 PA5 改成 PA6，体验参数即时生效。",
			action: "帮我改成 PA6", hasAction: true,
		}
	case 6:
		return onboardingStepCopy{
			icon: "code-s-line", title: "查看代码",
			body:   "积木画布会自动生成 C 代码。打开「生成代码」看看刚才的 LED 初始化、循环和翻转变成了什么。",
			action: "查看生成代码", hasAction: true,
		}
	default:
		return onboardingStepCopy{
			icon: "export-line", title: "生成工程",
			body:   "最后一步：点击「导出」生成完整可编译的工程文件。完成后会给你放一场彩带庆祝！",
			action: "一键生成工程", hasAction: true,
		}
	}
}

// firstRunOnboardingPrompt replaces the old 50fps mode-switch banner.
func (a *App) firstRunOnboardingPrompt(c *ui.Context, p palette) {
	if !a.modeHintVisible {
		return
	}
	dialogBase(c, &a.modeHintVisible, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.52))
		modalCard(c, panel, p, 492, 356)
		panel.Children(func() {
			dialogHeader(c, p, "sparkling-line", "欢迎使用 TileMCU",
				"第一次来？用 1 分钟跟着引导做一个 LED 闪烁小项目。", a.dismissModeHint)
			ui.Column(c).Grow(1).FillWidth().Padding(8, 22, 12, 22).Gap(10).Children(func() {
				features := []struct{ icon, title, sub string }{
					{"cpu-line", "搜索并配置 MCU", "从 1 万+ 款芯片里找到 STM32F103C8T6"},
					{"drag-move-2-line", "拖拽、连线、调参", "用积木搭出真实可编译的小项目"},
					{"export-line", "查看代码并生成工程", "边做边看 C 代码，最后导出完整工程"},
				}
				for _, f := range features {
					ui.Row(c).FillWidth().Padding(8, 10).Radius(10).Background(p.Surface2).Border(1, p.Border).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Width(30).Height(30).Radius(8).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
							ui.Icon(c, remixIcon(f.icon)).FontSize(16).TextColor(p.Accent)
						})
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							textT(c, f.title).FontSize(12.4).Bold().TextColor(p.Text).SingleLine()
							textT(c, f.sub).FontSize(10.6).TextColor(p.Text3).SingleLine()
						})
					})
				}
			})
			dialogFooterRow(c, p, func() {
				skip := buttonT(c, "").Gap(6).Padding(6, 12).Radius(7).FontSize(12).Background(p.Surface2).Border(1, p.Border).Cursor(ui.CursorPointer)
				if skip.Hovered() {
					skip = skip.Background(p.Hover)
				}
				if skip.Clicked() {
					a.dismissModeHint()
				}
				skip.Children(func() {
					ui.Icon(c, remixIcon("arrow-right-line")).FontSize(14).TextColor(p.Text2).Shrink(0)
					textT(c, "先自己逛逛").FontSize(12).TextColor(p.Text).SingleLine()
				})
				ui.Box(c).Grow(1)
				start := primaryIconButton(c, "sparkling-line", "开始新手引导", "进入交互式新手引导")
				start = start.Height(34).Padding(6, 14)
				if start.Clicked() {
					a.startOnboarding(true)
				}
			})
		})
	})
}

func onboardingAddRoundRect(path *ui.Path, r ui.Rect, rad float32) {
	if rad > r.W/2 {
		rad = r.W / 2
	}
	if rad > r.H/2 {
		rad = r.H / 2
	}
	if rad < 0 {
		rad = 0
	}
	path.MoveTo(r.X+rad, r.Y)
	path.LineTo(r.X+r.W-rad, r.Y)
	path.QuadTo(r.X+r.W, r.Y, r.X+r.W, r.Y+rad)
	path.LineTo(r.X+r.W, r.Y+r.H-rad)
	path.QuadTo(r.X+r.W, r.Y+r.H, r.X+r.W-rad, r.Y+r.H)
	path.LineTo(r.X+rad, r.Y+r.H)
	path.QuadTo(r.X, r.Y+r.H, r.X, r.Y+r.H-rad)
	path.LineTo(r.X, r.Y+rad)
	path.QuadTo(r.X, r.Y, r.X+rad, r.Y)
	path.Close()
}

func (a *App) onboardingCoachCardRect(winW, winH float32, target ui.Rect) (float32, float32, float32) {
	cardW := float32(348)
	if winW > 0 && winW-32 < cardW {
		cardW = winW - 32
	}
	if cardW < 260 {
		cardW = 260
	}
	cardH := float32(212)
	const margin, gap = float32(16), float32(18)
	clampX := func(v float32) float32 {
		if v < margin {
			return margin
		}
		if v+cardW > winW-margin {
			return winW - margin - cardW
		}
		return v
	}
	clampY := func(v float32) float32 {
		if v < margin {
			return margin
		}
		if v+cardH > winH-margin {
			return winH - margin - cardH
		}
		return v
	}
	if target.W <= 0 || target.H <= 0 {
		return (winW - cardW) / 2, (winH - cardH) / 2, cardW
	}
	cx := target.X + target.W/2
	cy := target.Y + target.H/2
	candidates := [][2]float32{
		{target.X + target.W + gap, cy - cardH/2},
		{target.X - gap - cardW, cy - cardH/2},
		{cx - cardW/2, target.Y + target.H + gap},
		{cx - cardW/2, target.Y - gap - cardH},
		{margin, winH - margin - cardH},
		{winW - margin - cardW, winH - margin - cardH},
		{(winW - cardW) / 2, margin},
	}
	for _, cand := range candidates {
		x, y := clampX(cand[0]), clampY(cand[1])
		rect := ui.Rect{X: x, Y: y, W: cardW, H: cardH}
		safe := rect.X >= margin-1 && rect.Y >= margin-1 && rect.X+rect.W <= winW-margin+1 && rect.Y+rect.H <= winH-margin+1
		overlaps := rect.X < target.X+target.W+8 && rect.X+rect.W > target.X-8 &&
			rect.Y < target.Y+target.H+8 && rect.Y+rect.H > target.Y-8
		if safe && !overlaps {
			return x, y, cardW
		}
	}
	return clampX((winW - cardW) / 2), clampY(winH - margin - cardH), cardW
}

func (a *App) drawOnboardingTour(c *ui.Context, p palette) {
	if !a.onboarding.active {
		return
	}
	winW, winH := c.Size()
	if winW <= 0 || winH <= 0 {
		winW, winH = 1280, 800
	}
	target := a.onboardingSpotlightRect(winW, winH)
	info := onboardingStepInfo(a.onboarding.step)
	cardX, cardY, cardW := a.onboardingCoachCardRect(winW, winH, target)

	// Dim mask with a rounded spotlight hole. Pointer events outside the hole
	// are swallowed; the hole passes through to the highlighted control.
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(winW).Height(winH).Draw(func(pt *ui.Painter, r ui.Rect) {
			var mask ui.Path
			hasHole := target.W > 0 && target.H > 0
			if hasHole {
				mask.MoveTo(0, 0).LineTo(winW, 0).LineTo(winW, winH).LineTo(0, winH).Close()
				onboardingAddRoundRect(&mask, target, 12)
				mask.FillRule(ui.EvenOdd)
			} else {
				mask.MoveTo(0, 0).LineTo(winW, 0).LineTo(winW, winH).LineTo(0, winH).Close()
			}
			pt.FillPath(&mask, ui.RGBA(8, 12, 11, 0.66))
			if hasHole {
				var glow, ring ui.Path
				onboardingAddRoundRect(&glow, ui.Rect{X: target.X - 3, Y: target.Y - 3, W: target.W + 6, H: target.H + 6}, 14)
				onboardingAddRoundRect(&ring, target, 12)
				pt.StrokePath(&glow, 7, p.Accent.Alpha(0.20))
				pt.StrokePath(&ring, 2.5, p.Accent)
			}
		}).HitTest(func(x, y float32, r ui.Rect) bool {
			if target.W > 0 && target.H > 0 {
				in := x >= target.X && x <= target.X+target.W && y >= target.Y && y <= target.Y+target.H
				return !in
			}
			return true
		})
	})

	// Always-available skip button in the top-right corner.
	ui.Overlay(c, func() {
		skip := ui.ButtonBase(c).Absolute().Right(18).Top(14).Height(34).Padding(4, 12).Gap(5).Radius(17).
			Background(ui.RGBA(16, 22, 20, 0.88)).Border(1, ui.RGBA(255, 255, 255, 0.22)).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
			Label("跳过新手引导").Tooltip("退出新手引导（Esc）")
		if skip.Hovered() {
			skip = skip.Background(ui.RGBA(30, 40, 37, 0.94))
		}
		if skip.Clicked() {
			a.skipOnboarding()
		}
		skip.Children(func() {
			ui.Icon(c, remixIcon("close-line")).FontSize(14).TextColor(ui.Hex("#ffffff")).Shrink(0)
			textT(c, "跳过引导").FontSize(12).TextColor(ui.Hex("#ffffff")).SingleLine()
		})
	})

	// Coach card, positioned near the highlighted control but never covering it.
	ui.Overlay(c, func() {
		card := ui.Column(c).Absolute().Left(cardX).Top(cardY).Width(cardW).Padding(14, 16).Gap(8).Radius(14).
			Background(p.Surface).Border(1, p.BorderStrong).
			Shadow(0, 16, 40, 0, ui.RGBA(0, 0, 0, 0.34)).Clip()
		card.Children(func() {
			ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(30).Height(30).Radius(8).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, remixIcon(info.icon)).FontSize(16).TextColor(p.Accent)
				})
				ui.Column(c).Grow(1).Gap(0).Children(func() {
					textT(c, info.title).FontSize(14.5).Bold().TextColor(p.Text).SingleLine()
					textT(c, fmt.Sprintf("新手引导 · 第 %d / %d 步", a.onboarding.step+1, onboardingStepCount)).FontSize(10.4).TextColor(p.Text3).SingleLine()
				})
				ui.Row(c).Gap(3).AlignItems(ui.Center).Shrink(0).Children(func() {
					for i := 0; i < onboardingStepCount; i++ {
						dotC := p.Border
						dotW := float32(5)
						if i == a.onboarding.step {
							dotC = p.Accent
							dotW = 14
						} else if i < a.onboarding.step {
							dotC = p.Accent.Alpha(0.45)
						}
						ui.Box(c).Width(dotW).Height(5).Radius(2.5).Background(dotC).Shrink(0)
					}
				})
			})
			textT(c, info.body).FontSize(12).TextColor(p.Text2).Wrap()
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(2, 0, 0, 0).Children(func() {
				ui.Box(c).Grow(1)
				if info.hasAction {
					btn := primaryIconButton(c, info.icon, info.action, info.action)
					btn = btn.Height(32).Padding(5, 12)
					if btn.Clicked() {
						a.onboardingPrimaryAction()
					}
				}
			})
		})
	})
}

func (a *App) onboardingConfettiColors(p palette) []ui.Color {
	return []ui.Color{
		p.Accent,
		ui.Hex("#ff8a3d"),
		ui.Hex("#ffd166"),
		ui.Hex("#ff5d8f"),
		ui.Hex("#4cc9f0"),
		ui.Hex("#9b7bff"),
		ui.Hex("#2ec27e"),
	}
}

func (a *App) initOnboardingConfetti(winW, winH float32, p palette) {
	if winW <= 0 {
		winW = 1280
	}
	if winH <= 0 {
		winH = 800
	}
	a.onboarding.winW = winW
	a.onboarding.winH = winH
	rng := rand.New(rand.NewSource(20261230))
	const count = 132
	out := make([]confettiParticle, 0, count)
	colors := len(a.onboardingConfettiColors(p))
	// Two bursts: a central pop above the success card and two side cannons
	// angled inward for a wider celebratory spread.
	origins := [][2]float32{
		{winW * 0.50, winH * 0.44},
		{winW * 0.50, winH * 0.44},
		{winW * 0.06, winH * 0.92},
		{winW * 0.94, winH * 0.92},
	}
	for i := 0; i < count; i++ {
		o := origins[i%len(origins)]
		var angle, speedLo, speedHi float32
		switch i % len(origins) {
		case 0:
			angle = -float32(math.Pi/2) + (rng.Float32()-0.5)*float32(math.Pi*1.5)
			speedLo, speedHi = 280, 760
		case 1:
			angle = -float32(math.Pi/2) + (rng.Float32()-0.5)*float32(math.Pi*1.9)
			speedLo, speedHi = 420, 1120
		case 2:
			angle = -float32(math.Pi/2) + 0.42 + (rng.Float32()-0.5)*0.55
			speedLo, speedHi = 620, 1320
		default:
			angle = -float32(math.Pi/2) - 0.42 - (rng.Float32()-0.5)*0.55
			speedLo, speedHi = 620, 1320
		}
		speed := speedLo + rng.Float32()*(speedHi-speedLo)
		out = append(out, confettiParticle{
			ox: o[0] + (rng.Float32()-0.5)*24, oy: o[1] + (rng.Float32()-0.5)*18,
			vx:   float32(math.Cos(float64(angle))) * speed,
			vy:   float32(math.Sin(float64(angle))) * speed,
			rot0: rng.Float32() * float32(math.Pi*2), vrot: (rng.Float32() - 0.5) * 11,
			w: 5 + rng.Float32()*6, h: 3 + rng.Float32()*5,
			phase: rng.Float32() * float32(math.Pi*2), flutter: 7 + rng.Float32()*8,
			shape: i % 3, colorIdx: i % colors,
		})
	}
	a.onboarding.particles = out
}

func (a *App) drawOnboardingCelebration(c *ui.Context, p palette) {
	if !a.onboarding.done {
		return
	}
	winW, winH := c.Size()
	if winW <= 0 || winH <= 0 {
		winW, winH = 1280, 800
	}
	if len(a.onboarding.particles) == 0 {
		a.initOnboardingConfetti(winW, winH, p)
	}
	elapsed := float32(time.Since(a.onboarding.doneAt).Seconds())
	const confettiDuration = float32(3.1)
	animating := elapsed < confettiDuration
	if animating {
		c.After(16 * time.Millisecond)
	}
	colors := a.onboardingConfettiColors(p)

	// Confetti layer: blocks interaction outside the card, ignores input so the
	// success card above it stays clickable.
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(winW).Height(winH).IgnoreInput(true).Draw(func(pt *ui.Painter, r ui.Rect) {
			if !animating {
				return
			}
			alpha := float32(1)
			if elapsed > confettiDuration-0.7 {
				alpha = (confettiDuration - elapsed) / 0.7
				if alpha < 0 {
					alpha = 0
				}
			}
			const gravity = float32(980)
			for _, part := range a.onboarding.particles {
				t := elapsed
				x := part.ox + part.vx*t
				y := part.oy + part.vy*t + 0.5*gravity*t*t
				if y < -30 || y > winH+40 || x < -40 || x > winW+40 {
					continue
				}
				rot := part.rot0 + part.vrot*t
				cs, sn := float32(math.Cos(float64(rot))), float32(math.Sin(float64(rot)))
				w, hh := part.w, part.h*absFloat32(float32(math.Sin(float64(t*part.flutter+part.phase))))*0.9+part.h*0.12
				col := colors[part.colorIdx%len(colors)]
				if part.shape == 2 {
					// Round confetti dot.
					var dot ui.Path
					dot.Circle(x, y, hh*0.55)
					pt.FillPath(&dot, alphaColor(col, alpha))
					continue
				}
				corners := [4][2]float32{{-w, -hh}, {w, -hh}, {w, hh}, {-w, hh}}
				var path ui.Path
				for i, cpt := range corners {
					px := x + cpt[0]*cs - cpt[1]*sn
					py := y + cpt[0]*sn + cpt[1]*cs
					if i == 0 {
						path.MoveTo(px, py)
					} else {
						path.LineTo(px, py)
					}
				}
				path.Close()
				pt.FillPath(&path, alphaColor(col, alpha))
			}
		}).HitTest(func(x, y float32, r ui.Rect) bool { return true })
	})

	// Dim + success card.
	cardW := float32(430)
	if winW-32 < cardW {
		cardW = winW - 32
	}
	if cardW < 280 {
		cardW = 280
	}
	cardX := (winW - cardW) / 2
	cardY := (winH - 322) / 2
	cta := "开始创作"
	if !a.onboarding.fromFirstRun && a.onboarding.prevProj != nil {
		cta = "回到我的工程"
	}
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(winW).Height(winH).Background(ui.RGBA(6, 10, 9, 0.44)).Draw(func(pt *ui.Painter, r ui.Rect) {}).HitTest(func(x, y float32, r ui.Rect) bool { return true })
	})
	ui.Overlay(c, func() {
		card := ui.Column(c).Absolute().Left(cardX).Top(cardY).Width(cardW).Padding(20, 22).Gap(10).Radius(18).
			Background(p.Surface).Border(1, p.Accent.Alpha(0.55)).
			Shadow(0, 22, 56, 0, ui.RGBA(0, 0, 0, 0.40)).Clip()
		card.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Box(c).Width(56).Height(56).Radius(28).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("sparkling-line")).FontSize(28).TextColor(p.Accent)
				})
			})
			textT(c, "新手引导完成！").FontSize(20).Bold().TextColor(p.Text).SingleLine()
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				textT(c, "你已经完成第一个 LED 闪烁项目").FontSize(12).TextColor(p.Text3).SingleLine()
			})
			ui.Column(c).FillWidth().Gap(7).Padding(4, 2).Children(func() {
				items := []string{"搜索并配置了 STM32F103C8T6", "拖入积木、连线并修改了引脚参数", "查看了生成的 C 代码并打开了导出窗口"}
				for _, item := range items {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("check-line")).FontSize(14).TextColor(p.Success).Shrink(0)
						textT(c, item).FontSize(11.8).TextColor(p.Text2).SingleLine()
					})
				}
			})
			finish := primaryIconButton(c, "arrow-right-line", cta, cta)
			finish = finish.Height(36).Radius(9).FillWidth()
			finish = finish.Justify(ui.Center)
			if finish.Clicked() {
				a.dismissOnboardingCelebration()
			}
		})
	})
}

func absFloat32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// renderOnboardingUI is called at the end of view() (both home and editor
// branches) so the welcome prompt, tour mask and celebration always sit on
// top of regular dialogs.
func (a *App) renderOnboardingUI(c *ui.Context, p palette) {
	if a.modeHintVisible {
		a.firstRunOnboardingPrompt(c, p)
	}
	if a.onboarding.active {
		a.drawOnboardingTour(c, p)
	} else if a.onboarding.done {
		a.drawOnboardingCelebration(c, p)
	}
	a.onboarding.warmPaused.Store(a.modeHintVisible || a.onboarding.active)
}
