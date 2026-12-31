package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type undoEntry struct {
	data         string
	files        map[string]string
	bin          map[string]string
	raw          map[string]string
	enc          map[string]string
	extra        map[string]string
	importedFrom string
	notes        []string
	routineID    string
	blockID      string
	savedDigest  string
	projectPath  string
}

type paletteDragState struct {
	Type      string
	Module    string
	Label     string
	Category  string
	StartWinX float32
	StartWinY float32
	WinX      float32
	WinY      float32
	Moved     bool
}

type FixAction struct {
	Label     string
	RoutineID string
	BlockID   string
	ParamKey  string
	NewValue  string
	Delete    bool
}

type Issue struct {
	Severity string // error, warn, info
	Message  string
	Fixes    []FixAction
}

type PinUse struct {
	Pin         string
	RoutineID   string
	RoutineName string
	BlockID     string
	BlockLabel  string
	Field       string
	Role        string
	Category    string
}

// App owns all native UI state. Fields are mutated on the UI thread except
// background work that is marshalled back through win.Update.
type App struct {
	win  *mygo.Window
	proj *Project

	curRoutineID     string
	selectedBlockID  string
	selectedEdgeID   string
	selectedBlockIDs map[string]bool
	clipboard        *BlockClipboard

	marqueeArmed   bool
	marqueeActive  bool
	marqueeAdd     bool
	marqueeStartWX float32
	marqueeStartWY float32
	marqueeCurWX   float32
	marqueeCurWY   float32
	marqueeBase    map[string]bool

	symCache *SymbolTable
	symDirty bool

	// Per-edit UI caches (invalidated whenever the project changes).
	projectRev       uint64
	genCacheProj     *Project
	genCacheRev      uint64
	genCache         *GeneratedProject
	issueCacheProj   *Project
	issueCacheRev    uint64
	issueCache       []Issue
	pinUseCacheProj  *Project
	pinUseCacheRev   uint64
	pinUseCache      []PinUse
	sourceCacheProj  *Project
	sourceCacheRev   uint64
	sourceCachePaths []string
	genFilter        string

	// Palette search index + last result cache.
	paletteIndex       *paletteStaticIndex
	paletteSearchKey   string
	paletteSearchCache *paletteSearchData


	settingsOpen      bool
	settingsChip      string
	settingsDraft     ProjectSettings
	settingsDefines   string
	settingsIncludes  string
	settingsLinker    string
	settingsStartup   string
	settingsLibraries string

	// Searchable chip picker modal (full 10k+ catalogue).
	chipPickerOpen   bool
	chipPickerTarget string
	chipPickerQuery  string
	chipPickerKind   string
	chipPickerGroup  string
	chipPickerChoice string
	chipPickerPage   int

	// Single-file project workspace state.
	projectPath       string
	lastProjectDir    string
	templateOpen      bool
	versionOpen       bool
	versions          []ProjectVersion
	versionRestoring  bool
	routineFileFilter string

	// Unsaved-change tracking, autosave and crash confirmation modal.
	projectDirty       bool
	savedDigest        string
	unsavedOpen        bool
	unsavedLabel       string
	unsavedAction      func()
	forceClose         bool
	autoSaveGen        int
	autoSaveLastDigest string
	autoSaveNotice     string

	// Export dialog / remembered export destination state.
	exportOpen        bool
	exportDirDraft    string
	exportTargetDraft string
	exportPicking     bool

	// Local compile check state.
	compileOpen       bool
	compileRunning    bool
	compileResult     *CompileResult
	compileCompiler   string
	compileShowOutput bool
	compileGen        int

	themeDark        bool
	leftTab          int
	centerTab        int
	paletteSearch    string
	paletteExpanded  string
	showImportedHint bool
	genFile          string
	treeCollapsed    map[string]bool

	paramBufs map[string]*string
	labelEdit string

	routineNameEdit string
	projectNameEdit string
	businessEdit    string
	businessPreview bool

	undo              []undoEntry
	redo              []undoEntry
	editSessionActive bool
	editSessionGen    int

	panX, panY float32
	zoom       float32
	pendingFit bool
	canvasW    float32
	canvasH    float32
	canvasWinX float32
	canvasWinY float32

	dragBlockID string
	dragOffsetX float32
	dragOffsetY float32
	dragOrigins map[string][2]float32
	dragStartMX float32
	dragStartMY float32
	dragMoved   bool
	dragUndo    *undoEntry

	panning      bool
	panStartMX   float32
	panStartMY   float32
	panStartPanX float32
	panStartPanY float32

	linkFromID    string
	linkFromPort  string
	linkMouseX    float32
	linkMouseY    float32
	linkHoverID   string
	linkHoverPort string

	paletteDrag *paletteDragState

	pinoutOpen  bool
	pinoutPin   string
	pinoutW     float32
	pinoutH     float32
	pinoutRects map[string]ui.Rect

	aiOpen         bool
	aiSettingsOpen bool
	aiChatBusy     bool
	aiChatGen      int
	aiPrompt       string
	aiInput        string
	aiCfg          AIConfig
	aiDraft        AIConfig
	aiSource       string
	aiGenerating   bool
	aiError        string
	aiSummary      string
	aiWarnings     []string
	aiGenID        int

	sourceOpen     bool
	sourcePath     string
	sourceEdit     string
	sourceReadOnly bool
	sourceBinary   bool
	sourceDirty    bool
	sourceStart    bool
	sourcePreview  bool

	guideOpen bool
	busyText  string
	status    string

	// Project-wide search/replace modal.
	searchOpen      bool
	searchQuery     string
	searchReplace   string
	searchMatchCase bool
	searchBlocks    bool
	searchBusiness  bool
	searchSources   bool
	searchHits      []SearchHit
	searchTruncated bool

	// Quick command palette (Ctrl+Shift+P).
	commandOpen  bool
	commandQuery string

	// Firmware flashing dialog.
	flashOpen         bool
	flashArtifacts    []FirmwareArtifact
	flashTools        []FlashTool
	flashArtifactName string
	flashToolID       string
	flashToolChoice   string
	flashPort         string
	flashBaud         string
	flashResult       *FlashResult
	flashRunning      bool
	flashGen          int

	// Serial monitor dialog.
	serialPanelOpen bool
	serialPorts     []string
	serialPort      string
	serialBaud      string
	serialEOL       string
	serialInput     string
	serialData      string
	serialError     string
	serialConnected bool
	serialDev       SerialDevice
	serialRX        int
	serialTX        int
	serialScroll    ui.ScrollState

	// Recently opened .tilemcu files (persisted in AppData).
	recentProjects []RecentProjectEntry

	dialogBusy    bool
	lastImportDir string
	lastExportDir string

	pendingToast string

	// Shared rename modal opened from right-click menus (routine/source/block).
	renameOpen   bool
	renameKind   string
	renameTarget string
	renameValue  string
	renameError  string
}

func newApp() *App {
	a := &App{
		proj:            NewDemoProject(),
		curRoutineID:    "main",
		themeDark:       true,
		paramBufs:       map[string]*string{},
		zoom:            1,
		aiCfg:           LoadAIConfig(),
		lastImportDir:   defaultStartDir(),
		lastExportDir:   defaultExportDir(),
		lastProjectDir:  defaultStartDir(),
		compileCompiler: "auto",
		searchBlocks:    true,
		searchBusiness:  true,
		searchSources:   true,
		flashBaud:       "460800",
		serialBaud:      "115200",
		serialEOL:       "\\r\\n (CRLF)",
		recentProjects:  LoadRecentProjects(),
	}
	a.reloadAIConfig()
	a.aiDraft = userAIConfigDraft()
	a.selectedBlockIDs = map[string]bool{}
	a.symDirty = true
	a.syncEditors()
	a.pendingFit = true
	a.syncRememberedExportDir()
	a.savedDigest = projectDigest(a.proj)
	a.status = "示例工程「LED 闪烁」已载入：在画布上拖动代码块，或从左侧点击 / 拖入积木"
	// If the previous process exited unexpectedly while edits were unsaved,
	// restore that work automatically instead of showing the demo project.
	a.restoreRecoveredDraft()
	return a
}

func defaultStartDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		desk := filepath.Join(home, "Desktop")
		if st, err := os.Stat(desk); err == nil && st.IsDir() {
			return desk
		}
		return home
	}
	return "D:\\"
}

func defaultExportDir() string {
	if st, err := os.Stat("D:\\"); err == nil && st.IsDir() {
		return "D:\\"
	}
	return defaultStartDir()
}

func (a *App) redraw() {
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) toast(msg string) {
	if strings.TrimSpace(msg) == "" {
		return
	}
	a.pendingToast = msg
	a.redraw()
}

func (a *App) currentRoutine() *Routine {
	if r := a.proj.RoutineByID(a.curRoutineID); r != nil {
		return r
	}
	r := a.proj.Main()
	a.curRoutineID = r.ID
	return r
}

func (a *App) selectedBlock() (*Block, *Routine) {
	_, b, _ := a.proj.FindBlock(a.selectedBlockID)
	if b == nil {
		return nil, nil
	}
	r := a.proj.RoutineByID(a.curRoutineID)
	if r == nil {
		r, _, _ = a.proj.FindBlock(a.selectedBlockID)
	}
	return b, r
}

func (a *App) syncEditors() {
	r := a.currentRoutine()
	a.routineNameEdit = r.Name
	a.projectNameEdit = a.proj.Name
	a.businessEdit = a.proj.BusinessCode
	a.refreshBlockBuffers()
}

func (a *App) refreshBlockBuffers() {
	a.paramBufs = map[string]*string{}
	b, _ := a.selectedBlock()
	if b == nil {
		a.labelEdit = ""
		return
	}
	a.labelEdit = b.Label
}

func (a *App) clearSelection() {
	a.selectedBlockID = ""
	a.selectedEdgeID = ""
	if a.selectedBlockIDs != nil {
		a.selectedBlockIDs = map[string]bool{}
	}
	a.paramBufs = map[string]*string{}
	a.labelEdit = ""
}

func (a *App) selectBlock(id string) {
	if id == "" {
		a.clearSelection()
		return
	}
	if a.selectedBlockID == id && a.selectedEdgeID == "" && (a.selectedBlockIDs == nil || (a.selectedBlockIDs[id] && len(a.selectedBlockIDs) == 1)) {
		return
	}
	a.selectedBlockID = id
	a.selectedBlockIDs = map[string]bool{id: true}
	a.selectedEdgeID = ""
	a.editSessionActive = false
	a.refreshBlockBuffers()
}

func (a *App) selectEdge(id string) {
	a.selectedEdgeID = id
	a.selectedBlockID = ""
	if a.selectedBlockIDs != nil {
		a.selectedBlockIDs = map[string]bool{}
	}
	a.paramBufs = map[string]*string{}
	a.editSessionActive = false
}

func (a *App) selectRoutine(id string) {
	if a.proj.RoutineByID(id) == nil {
		return
	}
	if a.curRoutineID == id {
		return
	}
	a.curRoutineID = id
	a.clearSelection()
	a.editSessionActive = false
	a.pendingFit = true
	a.syncEditors()
	a.status = "当前画布：" + a.currentRoutine().Name
}

// ---- Undo / redo ----

func (a *App) currentEntry() undoEntry {
	p := a.proj
	return undoEntry{
		data:         p.HistoryJSON(),
		files:        p.ImportedFiles,
		bin:          p.ImportedBin,
		raw:          p.ImportedRaw,
		enc:          p.ImportedEncoding,
		extra:        p.ExtraSources,
		importedFrom: p.ImportedFrom,
		notes:        append([]string{}, p.ImportNotes...),
		routineID:    a.curRoutineID,
		blockID:      a.selectedBlockID,
		savedDigest:  a.savedDigest,
		projectPath:  a.projectPath,
	}
}

func (a *App) recordUndo(e undoEntry) {
	a.undo = append(a.undo, e)
	if len(a.undo) > 80 {
		a.undo = a.undo[len(a.undo)-80:]
	}
	a.redo = nil
}

func (a *App) pushUndo() {
	a.pushUndoWithHistory("编辑工程")
}

// pushUndoWithHistory records an undo snapshot and starts a new manual history
// node before the caller mutates the project.
func (a *App) pushUndoWithHistory(label string) {
	if a.proj != nil {
		BeginHistoryEdit(a.proj, label)
	}
	a.pushUndoRaw()
}

// pushUndoRaw only updates the local undo stack, for callers that already
// recorded their own AI/system history node after the mutation.
func (a *App) pushUndoRaw() {
	a.invalidateProjectCaches()
	a.recordUndo(a.currentEntry())
	a.projectDirty = true
	a.scheduleAutoSave()
}

func (a *App) restoreEntry(e undoEntry) {
	a.invalidateProjectCaches()
	oldHistory, oldChat, oldFlow := a.proj.History, a.proj.AIChat, a.proj.AIChatFlow
	p, err := projectFromJSON(e.data)
	if err != nil {
		a.toast("恢复快照失败：" + err.Error())
		return
	}
	p.History = oldHistory
	p.AIChat = oldChat
	p.AIChatFlow = oldFlow
	p.ImportedFiles = e.files
	p.ImportedBin = e.bin
	p.ImportedRaw = e.raw
	p.ImportedEncoding = e.enc
	p.ExtraSources = e.extra
	p.ImportedFrom = e.importedFrom
	p.ImportNotes = e.notes
	a.proj = p
	a.projectPath = e.projectPath
	a.savedDigest = e.savedDigest
	a.syncDirtyFromBaseline()
	a.curRoutineID = e.routineID
	if p.RoutineByID(a.curRoutineID) == nil {
		a.curRoutineID = p.MainRoutine
	}
	a.selectedBlockID = e.blockID
	a.selectedEdgeID = ""
	a.selectedBlockIDs = map[string]bool{}
	if b, _ := a.selectedBlock(); b == nil {
		a.selectedBlockID = ""
	} else {
		a.selectedBlockIDs[b.ID] = true
	}
	a.marqueeArmed, a.marqueeActive = false, false
	a.marqueeBase = nil
	a.dragOrigins = nil
	a.symDirty = true
	a.paramBufs = map[string]*string{}
	a.editSessionActive = false
	a.syncEditors()
	a.redraw()
}

func (a *App) undoAction() {
	if len(a.undo) == 0 {
		return
	}
	cur := a.currentEntry()
	last := a.undo[len(a.undo)-1]
	a.undo = a.undo[:len(a.undo)-1]
	a.redo = append(a.redo, cur)
	a.restoreEntry(last)
	a.status = "已撤销上一步操作"
}

func (a *App) redoAction() {
	if len(a.redo) == 0 {
		return
	}
	cur := a.currentEntry()
	last := a.redo[len(a.redo)-1]
	a.redo = a.redo[:len(a.redo)-1]
	a.undo = append(a.undo, cur)
	a.restoreEntry(last)
	a.status = "已重做操作"
}

func (a *App) markEdit() {
	a.invalidateProjectCaches()
	a.symDirty = true
	a.projectDirty = true
	if !a.editSessionActive {
		a.pushUndo()
		a.editSessionActive = true
	}
	SyncProjectHistory(a.proj)
	a.editSessionGen++
	gen := a.editSessionGen
	if a.win != nil {
		time.AfterFunc(1300*time.Millisecond, func() {
			if a.win != nil {
				a.win.Update(func() {
					if a.editSessionGen == gen {
						a.editSessionActive = false
					}
				})
			}
		})
	}
	a.scheduleAutoSave()
}

func cloneStrMap(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

// ---- Palette / editing actions ----

func (a *App) viewportCenterWorld() (float32, float32) {
	w, h := a.canvasW, a.canvasH
	if w <= 0 {
		w = 820
	}
	if h <= 0 {
		h = 620
	}
	wx := (w/2 - a.panX) / a.zoom
	wy := (h/2 - a.panY) / a.zoom
	return wx, wy
}

func (a *App) addPaletteBlock(kind, presetModule, label, category string, wx, wy float32, useCenter bool) {
	def := BlockDefByType(kind)
	if def == nil {
		return
	}
	r := a.currentRoutine()
	a.pushUndo()
	if useCenter {
		cw, ch := a.viewportCenterWorld()
		cascade := float32(len(r.Blocks)%7) * 26
		wx = cw - blockWidth/2 + cascade
		wy = ch - blockHeight/2 + cascade
		if wx < 30 {
			wx = 30
		}
		if wy < 30 {
			wy = 30
		}
	} else {
		wx -= blockWidth / 2
		wy -= blockHeight / 2
	}
	wx = snapGrid(wx)
	wy = snapGrid(wy)
	b := a.proj.AddBlock(r, kind, wx, wy)
	if b == nil {
		a.undo = a.undo[:len(a.undo)-1]
		return
	}
	if presetModule != "" {
		if kind == "component.init" {
			if cid := ComponentIDFromChoice(presetModule); cid != "" {
				b.Params["component"] = cid
				applyComponentInitDefaults(b, cid)
			}
		} else {
			b.Params["module"] = presetModule
		}
		NormalizeBlockParams(b, ChipByName(a.proj.Chip), a.proj, r)
	}
	a.selectBlock(b.ID)
	b, _ = a.selectedBlock()
	a.syncEditors()
	if presetModule != "" {
		// Keep module preset visible in dynamic label.
		b.Label = ""
		a.labelEdit = ""
	}
	a.status = "已添加积木：" + BlockLabel(b, a.proj)
	a.editSessionActive = false
	_ = category
	_ = label
}

func snapGrid(v float32) float32 {
	return float32(int((v+5)/10)) * 10
}

func (a *App) deleteSelectedBlock() {
	a.deleteSelectedBlocks()
}

// deleteSelectionAction is the keyboard (Del / Backspace) entry point: it
// removes selected blocks first, then a selected edge, otherwise leaves a hint.
func (a *App) deleteSelectionAction() {
	if len(a.selectedBlockSet()) > 0 {
		a.deleteSelectedBlocks()
		return
	}
	if a.selectedEdgeID != "" {
		a.deleteSelectedEdge()
		return
	}
	a.status = "先点击画布上的积木或连线，再按 Del / Backspace 删除"
}

func (a *App) duplicateSelectedBlock() {
	a.duplicateSelectedBlocks()
}

func (a *App) deleteSelectedEdge() {
	r := a.currentRoutine()
	if a.selectedEdgeID == "" || r == nil {
		return
	}
	found := false
	for _, e := range r.Edges {
		if e.ID == a.selectedEdgeID {
			found = true
			break
		}
	}
	if !found {
		a.selectedEdgeID = ""
		return
	}
	a.pushUndo()
	a.proj.RemoveEdge(r, a.selectedEdgeID)
	a.selectedEdgeID = ""
	a.editSessionActive = false
	a.status = "已删除连线"
}

func (a *App) autoLayoutAction() {
	r := a.currentRoutine()
	a.pushUndo()
	a.proj.AutoLayout(r)
	a.pendingFit = true
	a.status = "已自动整理当前画布布局"
}

func (a *App) requestFit() {
	a.pendingFit = true
	a.status = "已适应画布"
}

func (a *App) computeFit(w, h float32) {
	r := a.currentRoutine()
	if len(r.Blocks) == 0 {
		a.zoom = 1
		a.panX = w/2 - 200
		a.panY = 90
		a.pendingFit = false
		return
	}
	minX, minY := float32(1e9), float32(1e9)
	maxX, maxY := float32(-1e9), float32(-1e9)
	for _, b := range r.Blocks {
		bx, by, bw, bh := blockBounds(b)
		if bx < minX {
			minX = bx
		}
		if by < minY {
			minY = by
		}
		if bx+bw > maxX {
			maxX = bx + bw
		}
		if by+bh > maxY {
			maxY = by + bh
		}
	}
	bw, bh := maxX-minX, maxY-minY
	availW := w - 100
	availH := h - 100
	if availW < 120 {
		availW = 120
	}
	if availH < 120 {
		availH = 120
	}
	scale := availW / bw
	if s := availH / bh; s < scale {
		scale = s
	}
	if scale > 1.1 {
		scale = 1.1
	}
	if scale < 0.3 {
		scale = 0.3
	}
	a.zoom = scale
	a.panX = (w-bw*scale)/2 - minX*scale
	a.panY = (h-bh*scale)/2 - minY*scale
	a.pendingFit = false
}

func (a *App) zoomBy(factor float32, aroundX, aroundY float32) {
	old := a.zoom
	nz := old * factor
	if nz < 0.25 {
		nz = 0.25
	}
	if nz > 2.8 {
		nz = 2.8
	}
	if nz == old {
		return
	}
	wx := (aroundX - a.panX) / old
	wy := (aroundY - a.panY) / old
	a.zoom = nz
	a.panX = aroundX - wx*nz
	a.panY = aroundY - wy*nz
}

func (a *App) applyChipChange(newChip string) {
	if ChipByName(newChip) == nil || newChip == a.proj.Chip {
		return
	}
	a.pushUndo()
	a.symDirty = true
	a.proj.Chip = newChip
	a.proj.NormalizeForChip()
	a.clearSelection()
	a.syncEditors()
	a.editSessionActive = false
	chip := ChipByName(newChip)
	recordChipUsage(chip.Name)
	a.status = fmt.Sprintf("已切换芯片：%s（%s / %s），引脚已自动适配", chip.Name, chip.Core, chip.Package)
}

func (a *App) applyFix(fix FixAction) {
	a.pushUndo()
	a.symDirty = true
	if fix.Delete {
		r := a.proj.RoutineByID(fix.RoutineID)
		if r == nil {
			r = a.currentRoutine()
		}
		a.proj.RemoveBlock(r, fix.BlockID)
		if a.selectedBlockID == fix.BlockID {
			a.clearSelection()
		}
		a.status = "已应用修复：" + fix.Label
	} else {
		r := a.proj.RoutineByID(fix.RoutineID)
		if r == nil {
			r = a.currentRoutine()
		}
		b := r.BlockByID(fix.BlockID)
		if b != nil {
			if b.Params == nil {
				b.Params = map[string]string{}
			}
			b.Params[fix.ParamKey] = fix.NewValue
			NormalizeBlockParams(b, ChipByName(a.proj.Chip), a.proj, r)
			a.refreshBlockBuffers()
			a.status = "已应用修复：" + fix.Label
		}
	}
	a.editSessionActive = false
}

// ---- Project validation and pin conflict fixes ----

func collectPinUses(p *Project) []PinUse {
	uses := []PinUse{}
	add := func(r *Routine, b *Block, field, role, cat string) {
		pin := strings.TrimSpace(b.Params[field])
		if pin == "" {
			return
		}
		uses = append(uses, PinUse{
			Pin: pin, RoutineID: r.ID, RoutineName: r.Name, BlockID: b.ID,
			BlockLabel: BlockLabel(b, p), Field: field, Role: role, Category: cat,
		})
	}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			switch b.Type {
			case "gpio.init":
				add(r, b, "pin", "GPIO 初始化", "gpio")
			case "gpio.write":
				add(r, b, "pin", "GPIO 输出", "gpio")
			case "gpio.toggle":
				add(r, b, "pin", "GPIO 翻转", "gpio")
			case "gpio.read":
				add(r, b, "pin", "GPIO 读取", "gpio")
			case "pwm.output":
				add(r, b, "pin", "PWM 输出", "pwm")
			case "exti.attach":
				add(r, b, "pin", "外部中断", "exti")
			case "uart.init":
				add(r, b, "tx", "UART TX", "uart")
				add(r, b, "rx", "UART RX", "uart")
			case "i2c.init":
				add(r, b, "scl", "I2C SCL", "i2c")
				add(r, b, "sda", "I2C SDA", "i2c")
			case "spi.init":
				add(r, b, "sck", "SPI SCK", "spi")
				add(r, b, "mosi", "SPI MOSI", "spi")
				add(r, b, "miso", "SPI MISO", "spi")
				add(r, b, "cs", "SPI CS", "spi")
			case "module.init":
				m := ModuleByName(b.Params["module"])
				if m != nil && m.Interface == "SPI" {
					add(r, b, "cs", "模块 CS", "module")
					add(r, b, "irq", "模块 IRQ", "module")
					add(r, b, "rst_n", "模块 RST", "module")
				}
			case "component.init":
				role := "元器件引脚"
				if c := ComponentByID(ComponentIDFromChoice(b.Params["component"])); c != nil {
					role = c.Name + " · " + c.Interface
				}
				add(r, b, "pin", role, "component")
			case "component.sleep", "component.deep_sleep", "component.wake":
				role := "元器件低功耗控制引脚"
				if c := ComponentByID(ComponentIDFromChoice(b.Params["component"])); c != nil {
					role = c.Name + " · 低功耗"
				}
				add(r, b, "pin", role, "component")
			case "power.lowpower":
				add(r, b, "wake_pin", "MCU 低功耗唤醒引脚", "gpio")
			}
		}
	}
	return uses
}

func pickFreePin(chip *ChipSpec, field string, used map[string]bool) string {
	if chip == nil {
		return ""
	}
	reserved := map[string]bool{"PF0": true, "PF1": true, "PA13": true, "PA14": true, "PH0": true, "PH1": true, "GPIO0": true}
	// Avoid hardware debug / oscillator pins first.
	if def := chip.DefaultPinFor(field); def != "" && !used[def] && !reserved[strings.ToUpper(def)] {
		return def
	}
	for _, cand := range chip.Pins {
		if used[cand] || reserved[strings.ToUpper(cand)] {
			continue
		}
		return cand
	}
	for _, cand := range chip.Pins {
		if !used[cand] {
			return cand
		}
	}
	return ""
}

func ValidateProject(p *Project) []Issue {
	var issues []Issue
	chip := ChipByName(p.Chip)
	uses := collectPinUses(p)
	byPin := map[string][]PinUse{}
	pinOrder := []string{}
	usedPins := map[string]bool{}
	for _, u := range uses {
		if _, ok := byPin[u.Pin]; !ok {
			pinOrder = append(pinOrder, u.Pin)
		}
		byPin[u.Pin] = append(byPin[u.Pin], u)
		usedPins[u.Pin] = true
	}
	for _, pin := range pinOrder {
		list := byPin[pin]
		if len(list) < 2 {
			continue
		}
		conflict := false
		for i := 0; i < len(list); i++ {
			for j := i + 1; j < len(list); j++ {
				a, b := list[i], list[j]
				if a.Category == "gpio" && b.Category == "gpio" {
					continue
				}
				if a.BlockID == b.BlockID && a.Field == b.Field {
					continue
				}
				conflict = true
			}
		}
		if !conflict {
			continue
		}
		parts := []string{}
		for i, u := range list {
			if i >= 3 {
				parts = append(parts, "…")
				break
			}
			parts = append(parts, fmt.Sprintf("「%s」%s", u.BlockLabel, u.Role))
		}
		issue := Issue{
			Severity: "error",
			Message:  fmt.Sprintf("引脚 %s 冲突：%s", pin, strings.Join(parts, " ↔ ")),
		}
		// Suggest concrete one-click fixes: try moving conflicting usages.
		// Prefer changing non-GPIO usages first, then duplicates in the same block.
		candidates := []int{}
		for i := len(list) - 1; i >= 0; i-- {
			if list[i].Category != "gpio" {
				candidates = append(candidates, i)
			}
		}
		if len(candidates) == 0 {
			for i := len(list) - 1; i >= 0; i-- {
				candidates = append(candidates, i)
			}
		}
		added := 0
		for _, idx := range candidates {
			if added >= 2 {
				break
			}
			u := list[idx]
			blockR := p.RoutineByID(u.RoutineID)
			if blockR == nil {
				continue
			}
			alt := pickFreePin(chip, u.Field, usedPins)
			if alt == "" {
				continue
			}
			issue.Fixes = append(issue.Fixes, FixAction{
				Label:     fmt.Sprintf("将「%s」改为 %s", u.BlockLabel, alt),
				RoutineID: u.RoutineID,
				BlockID:   u.BlockID,
				ParamKey:  u.Field,
				NewValue:  alt,
			})
			added++
		}
		// Offer deleting the last conflicting non-GPIO block as a fallback.
		for i := len(list) - 1; i >= 0 && len(issue.Fixes) < 3; i-- {
			if list[i].Category != "gpio" || len(issue.Fixes) == 0 {
				u := list[i]
				issue.Fixes = append(issue.Fixes, FixAction{
					Label:     fmt.Sprintf("删除块「%s」", u.BlockLabel),
					RoutineID: u.RoutineID,
					BlockID:   u.BlockID,
					Delete:    true,
				})
				break
			}
		}
		if len(issue.Fixes) == 0 {
			issue.Fixes = append(issue.Fixes, FixAction{Label: "删除冲突块", RoutineID: list[len(list)-1].RoutineID, BlockID: list[len(list)-1].BlockID, Delete: true})
		}
		issues = append(issues, issue)
	}

	// Broken or self-referencing subroutine calls.
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Type != "call.routine" {
				continue
			}
			target := b.Params["routine"]
			if target == "" || p.RoutineByID(target) == nil {
				issues = append(issues, Issue{
					Severity: "warn",
					Message:  fmt.Sprintf("「%s」里的调用块没有有效目标子程序", r.Name),
					Fixes: []FixAction{{
						Label: "删除该调用块", RoutineID: r.ID, BlockID: b.ID, Delete: true,
					}},
				})
			} else if target == r.ID {
				issues = append(issues, Issue{
					Severity: "warn",
					Message:  fmt.Sprintf("子程序「%s」递归调用了自己", r.Name),
					Fixes: []FixAction{{
						Label: "删除自调用块", RoutineID: r.ID, BlockID: b.ID, Delete: true,
					}},
				})
			}
		}
	}

	// Duplicate module initialization.
	initByModule := map[string][]PinUse{}
	modOrder := []string{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Type == "module.init" {
				mod := b.Params["module"]
				if _, ok := initByModule[mod]; !ok {
					modOrder = append(modOrder, mod)
				}
				initByModule[mod] = append(initByModule[mod], PinUse{RoutineID: r.ID, BlockID: b.ID, BlockLabel: BlockLabel(b, p)})
			}
		}
	}
	for _, mod := range modOrder {
		list := initByModule[mod]
		if len(list) < 2 {
			continue
		}
		issue := Issue{Severity: "info", Message: fmt.Sprintf("模块 %s 初始化了 %d 次（重复初始化可能无意义）", mod, len(list))}
		for i := 1; i < len(list) && len(issue.Fixes) < 2; i++ {
			issue.Fixes = append(issue.Fixes, FixAction{
				Label: "删除重复初始化", RoutineID: list[i].RoutineID, BlockID: list[i].BlockID, Delete: true,
			})
		}
		issues = append(issues, issue)
	}

	sevRank := map[string]int{"error": 0, "warn": 1, "info": 2}
	sort.SliceStable(issues, func(i, j int) bool {
		return sevRank[issues[i].Severity] < sevRank[issues[j].Severity]
	})
	return issues
}

// ---- Param buffer helpers for inspector ----

func (a *App) paramBuffer(b *Block, pd ParamDef) *string {
	key := b.ID + ":" + pd.Key
	if p, ok := a.paramBufs[key]; ok {
		return p
	}
	val := b.Params[pd.Key]
	if pd.Kind == "component" {
		if cid := ComponentIDFromChoice(val); cid != "" {
			val = ComponentLabelByID(cid)
		}
	}
	if pd.Kind == "routine" {
		if r := a.proj.RoutineByID(val); r != nil {
			val = r.Name
		} else {
			val = ""
		}
	}
	p := new(string)
	*p = val
	a.paramBufs[key] = p
	return p
}

// applyComponentInitDefaults fills bus/address/pin defaults matching the newly
// selected component (used when the user switches the component dropdown or
// drops a specific device from the palette).
func applyComponentInitDefaults(b *Block, id string) {
	c := ComponentByID(id)
	if b == nil || c == nil {
		return
	}
	if b.Params == nil {
		b.Params = map[string]string{}
	}
	if b.Type == "component.init" {
		b.Params["pin"] = c.DefaultPin
		b.Params["bus"] = c.DefaultBus
		if c.DefaultAddr == "" {
			b.Params["address"] = "-"
		} else {
			b.Params["address"] = c.DefaultAddr
		}
	}
}

func (a *App) applyParamChange(b *Block, pd ParamDef, raw string) {
	if pd.Locked {
		return
	}
	val := raw
	if pd.Kind == "routine" {
		val = ""
		for _, r := range a.proj.Routines {
			if r.ID != a.curRoutineID && r.Name == raw {
				val = r.ID
				break
			}
		}
	}
	if pd.Kind == "component" {
		prev := b.Params[pd.Key]
		id := ComponentIDFromChoice(raw)
		if id == "" {
			id = prev
		}
		val = id
		if !strings.EqualFold(prev, id) && b.Type == "component.init" {
			applyComponentInitDefaults(b, id)
		}
	}
	if b.Params == nil {
		b.Params = map[string]string{}
	}
	b.Params[pd.Key] = val
	_, r := a.selectedBlock()
	if r == nil {
		r = a.currentRoutine()
	}
	NormalizeBlockParams(b, ChipByName(a.proj.Chip), a.proj, r)
	if pd.Kind == "module" || pd.Kind == "routine" || pd.Kind == "component" {
		a.refreshBlockBuffersKeepLabel()
	}
}

func (a *App) refreshBlockBuffersKeepLabel() {
	label := a.labelEdit
	a.paramBufs = map[string]*string{}
	a.labelEdit = label
}

func (a *App) visibleParams(b *Block) []ParamDef {
	def := BlockDefByType(b.Type)
	if def == nil {
		return nil
	}
	if def.OpType != "" {
		// Model-specific blocks keep their exact model/family pinned.
		if def.ModelKind == "module" && def.ModelName != "" {
			b.Params["module"] = def.ModelName
		}
		if def.ModelKind == "component" {
			if def.FamilyID != "" {
				b.Params["component"] = def.FamilyID
			}
			if def.ModelName != "" {
				b.Params["model"] = def.ModelName
			}
		}
		out := make([]ParamDef, 0, len(def.Params))
		for _, pd := range def.Params {
			if !pd.Locked {
				out = append(out, pd)
			}
		}
		if len(out) > 0 {
			return out
		}
		return out
	}
	if b.Type == "module.init" {
		m := ModuleByName(b.Params["module"])
		isSPI := m != nil && m.Interface == "SPI"
		isG24 := m != nil && m.Category == "g24"
		out := []ParamDef{}
		for _, pd := range def.Params {
			switch pd.Key {
			case "uart", "baud", "tx", "rx":
				if isSPI {
					continue
				}
			case "spi", "cs", "irq", "sck", "mosi", "miso":
				if !isSPI {
					continue
				}
			case "rst_n":
				if !isSPI || isG24 {
					continue
				}
			case "ce":
				if !isG24 {
					continue
				}
			}
			out = append(out, pd)
		}
		return out
	}
	return def.Params
}

func (a *App) optionList(pd ParamDef, chip *ChipSpec) []string {
	if pd.Kind == "routine" {
		out := []string{}
		for _, r := range a.proj.Routines {
			if r.ID != a.curRoutineID {
				out = append(out, r.Name)
			}
		}
		return out
	}
	if pd.Kind == "module" {
		return ModuleNamesForCategory(pd.ModuleCat)
	}
	if pd.Kind == "component" {
		return ComponentOptions()
	}
	if pd.Kind == "pin" {
		if chip != nil {
			return chip.Pins
		}
		return nil
	}
	if pd.Dynamic != "" && chip != nil {
		switch pd.Dynamic {
		case "uart":
			return chip.UART
		case "i2c":
			return chip.I2C
		case "spi":
			return chip.SPI
		case "timer":
			return chip.Timers
		case "adc":
			return chip.ADC
		}
	}
	return pd.Options
}

// ---- Palette drag / click handling ----

func (a *App) paletteInput(bx, by float32, kind, presetModule, label, category string, ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		a.paletteDrag = &paletteDragState{
			Type: kind, Module: presetModule, Label: label, Category: category,
			StartWinX: bx + ev.X, StartWinY: by + ev.Y, WinX: bx + ev.X, WinY: by + ev.Y,
		}
		a.redraw()
		return true
	case ui.InputPointerMove:
		d := a.paletteDrag
		if d == nil {
			return false
		}
		d.WinX = bx + ev.X
		d.WinY = by + ev.Y
		dx, dy := d.WinX-d.StartWinX, d.WinY-d.StartWinY
		if dx*dx+dy*dy > 25 {
			d.Moved = true
		}
		a.redraw()
		return true
	case ui.InputPointerUp:
		d := a.paletteDrag
		if d == nil {
			return false
		}
		a.paletteDrag = nil
		if d.Moved {
			// Check if dropped over the canvas.
			if a.canvasW > 0 && a.canvasH > 0 {
				cx, cy := a.canvasWinX, a.canvasWinY
				lx, ly := d.WinX-cx, d.WinY-cy
				if lx >= 0 && ly >= 0 && lx <= a.canvasW && ly <= a.canvasH {
					wx := (lx - a.panX) / a.zoom
					wy := (ly - a.panY) / a.zoom
					a.addPaletteBlock(d.Type, d.Module, d.Label, d.Category, wx, wy, false)
				}
			}
		} else {
			a.addPaletteBlock(d.Type, d.Module, d.Label, d.Category, 0, 0, true)
		}
		a.redraw()
		return true
	}
	return false
}

// ---- Async dialogs: import / export / AI / source files ----

func (a *App) startImport() {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	if isBrowserRuntime() {
		go func() {
			name, files, err := browserPickProjectFolder()
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("选择工程文件夹失败：" + err.Error())
					return
				}
				if len(files) == 0 {
					return
				}
				a.beginImportFiles(name, files)
			})
		}()
		return
	}
	dir := a.lastImportDir
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择要导入的工程文件夹（支持 Keil / C 工程或 TileMCU 工程）",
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
			a.beginImport(chosen)
		})
	}()
}

func (a *App) beginImport(chosen string) {
	chosen = strings.TrimSpace(chosen)
	if chosen == "" {
		return
	}
	a.guardUnsaved("导入工程文件夹（会替换当前工程）", func() {
		a.startImportFolder(chosen)
	})
}

func (a *App) beginImportFiles(name string, files []ImportInput) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "imported_project"
	}
	a.guardUnsaved("导入工程文件夹（会替换当前工程）", func() {
		a.startImportFiles(name, files)
	})
}

func (a *App) startImportFolder(chosen string) {
	a.dialogBusy = true
	a.lastImportDir = chosen
	a.busyText = "正在识别工程：" + filepath.Base(chosen) + " …"
	a.status = "正在扫描源码并拆分函数…"
	go func() {
		proj, report, err := ImportProjectFromFolder(chosen)
		a.finishImportProject(filepath.Base(chosen), proj, report, err)
	}()
}

func (a *App) startImportFiles(name string, files []ImportInput) {
	a.dialogBusy = true
	a.busyText = "正在识别工程：" + name + " …"
	a.status = "正在扫描源码并拆分函数…"
	go func() {
		proj, report, err := ImportProjectFromFiles(name, files)
		a.finishImportProject(name, proj, report, err)
	}()
}

func (a *App) finishImportProject(name string, proj *Project, report *ImportReport, err error) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		a.busyText = ""
		a.dialogBusy = false
		if err != nil {
			a.status = "导入失败：" + err.Error()
			a.toast("导入失败：" + err.Error())
			return
		}
		a.pushUndo()
		a.symDirty = true
		a.proj = proj
		a.projectPath = ""
		a.markProjectUnsavedNew()
		a.syncRememberedExportDir()
		a.curRoutineID = proj.MainRoutine
		a.clearSelection()
		a.pendingFit = true
		a.centerTab = 0
		a.leftTab = 1
		a.editSessionActive = false
		a.syncEditors()
		a.status = fmt.Sprintf("导入完成：保留 %d 个原工程文件，识别 %d 个函数 / %d 个子程序画布（芯片 %s，尚未保存，Ctrl+S 保存）", report.FilesKept, report.Functions, report.Routines-1, report.Chip)
		msg := fmt.Sprintf("已导入「%s」：%d 个源码文件，%d 个函数（新工程未保存，Ctrl+S 保存）", name, report.FilesKept, report.Functions)
		if len(report.Modules) > 0 {
			msg += "，模块线索：" + strings.Join(report.Modules, "、")
		}
		a.toast(msg)
	})
}
func (a *App) startExport() {
	if a.dialogBusy {
		return
	}
	if isBrowserRuntime() {
		a.exportProjectTo("", EffectiveExportTarget(a.proj))
		return
	}
	// Once a project has exported to a folder, Ctrl+E /「导出工程」updates that
	// folder in one click using the target platform saved in project settings.
	if dir := strings.TrimSpace(a.proj.ExportDir); dir != "" {
		a.exportProjectTo(dir, EffectiveExportTarget(a.proj))
		return
	}
	a.openExportDialog()
}

func (a *App) reloadAIConfig() {
	cfg, source := LoadAIConfigWithSource()
	a.aiCfg = cfg
	a.aiSource = source
}

func (a *App) openAIModal() {
	a.aiDraft = userAIConfigDraft()
	a.aiError = ""
	a.aiSummary = ""
	a.aiOpen = true
}

// ---- Conversational AI actions ----

func (a *App) openAISettingsDialog() {
	a.aiDraft = userAIConfigDraft()
	a.aiError = ""
	a.aiSettingsOpen = true
	a.redraw()
}

func (a *App) aiChatMeta() AIChatMeta {
	return AIChatMeta{ProjectDirty: a.projectDirty, ProjectPath: a.projectPath}
}

// aiChatStartLLM runs the real LLM request off the UI thread and applies the
// parsed actions on the UI thread, so the window stays responsive.
func (a *App) aiChatStartLLM(cfg AIConfig, meta AIChatMeta) {
	if a.proj == nil {
		return
	}
	if a.win == nil {
		msgs := AIChatBuildRequestMessages(a.proj, meta)
		raw, err := aiChatDefaultCompletion(context.Background(), cfg, msgs)
		if err == nil {
			raw = aiChatCompletionWithRepair(context.Background(), cfg, msgs, raw, aiChatDefaultCompletion)
		}
		var res AIChatResult
		if err != nil {
			res = AIChatApplyCompletionError(a.proj, err, meta)
		} else {
			res = AIChatApplyCompletion(a.proj, raw, meta)
		}
		a.applyAIChatResult(res)
		return
	}
	projRef := a.proj
	msgs := AIChatBuildRequestMessages(projRef, meta)
	a.aiChatBusy = true
	a.aiChatGen++
	gen := a.aiChatGen
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), aiRequestTimeout+5*time.Second)
		defer cancel()
		raw, err := aiChatDefaultCompletion(ctx, cfg, msgs)
		if err == nil {
			// If the model emitted broken tool-call markup or invalid JSON
			// that could not be recovered locally, ask it once to resend a
			// clean JSON object before touching the project.
			raw = aiChatCompletionWithRepair(ctx, cfg, msgs, raw, aiChatDefaultCompletion)
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if gen != a.aiChatGen {
				return
			}
			a.aiChatBusy = false
			if a.proj != projRef {
				a.redraw()
				return
			}
			var res AIChatResult
			if err != nil {
				res = AIChatApplyCompletionError(a.proj, err, meta)
			} else {
				res = AIChatApplyCompletion(a.proj, raw, meta)
			}
			a.applyAIChatResult(res)
			if res.NeedsAISettings {
				a.aiSettingsOpen = true
			}
			a.redraw()
		})
	}()
}

func (a *App) aiChatSend(text string) {
	text = strings.TrimSpace(text)
	if text == "" || a.aiChatBusy || a.proj == nil {
		return
	}
	a.aiInput = ""
	aiAppendMessage(a.proj, "user", text, "text", nil)
	if res, handled := AIChatHandlePendingText(a.proj, text); handled {
		a.applyAIChatResult(res)
		a.redraw()
		return
	}
	cfg := NormalizeAIConfig(a.aiCfg)
	if strings.TrimSpace(cfg.APIKey) == "" {
		res := AIChatApplyCompletionError(a.proj, fmt.Errorf("未配置 AI API Key"), a.aiChatMeta())
		a.applyAIChatResult(res)
		a.aiSettingsOpen = true
		a.redraw()
		return
	}
	a.aiChatStartLLM(cfg, a.aiChatMeta())
}

func (a *App) aiChatChoose(value string) {
	value = strings.TrimSpace(value)
	if value == "" || a.proj == nil {
		return
	}
	label := aiChatLatestCardLabel(a.proj, value)
	content := "点击：" + label
	if value != label && !strings.HasPrefix(value, "__") {
		content += "（" + value + "）"
	}
	aiAppendMessage(a.proj, "user", content, "choice", nil)
	if res, handled := aiChatHandleSpecialChoice(a.proj, value); handled {
		a.applyAIChatResult(res)
		a.redraw()
		return
	}
	if a.aiChatBusy {
		a.toast("AI 正在思考，请稍候…")
		a.redraw()
		return
	}
	cfg := NormalizeAIConfig(a.aiCfg)
	if strings.TrimSpace(cfg.APIKey) == "" {
		res := AIChatApplyCompletionError(a.proj, fmt.Errorf("未配置 AI API Key"), a.aiChatMeta())
		a.applyAIChatResult(res)
		a.aiSettingsOpen = true
		a.redraw()
		return
	}
	a.aiChatStartLLM(cfg, a.aiChatMeta())
}

func (a *App) applyAIChatResult(res AIChatResult) {
	if res.RequestSave {
		a.startSaveProject(false)
	}
	if !res.ProjectChanged {
		if res.Reply != "" {
			a.status = firstLine(res.Reply)
		}
		return
	}
	if res.Replaced {
		a.projectPath = ""
		a.lastExportDir = defaultExportDir()
		a.centerTab = 0
		a.leftTab = 1
	}
	if res.RoutineID != "" && a.proj.RoutineByID(res.RoutineID) != nil {
		a.curRoutineID = res.RoutineID
	} else if a.proj.RoutineByID(a.curRoutineID) == nil {
		a.curRoutineID = a.proj.MainRoutine
	}
	a.symDirty = true
	a.projectDirty = true
	if res.Replaced {
		a.savedDigest = ""
	}
	a.clearSelection()
	a.paramBufs = map[string]*string{}
	a.editSessionActive = false
	a.pendingFit = true
	a.syncEditors()
	a.scheduleAutoSave()
	a.syncRememberedExportDir()
	if res.Summary != "" {
		a.status = firstLine(res.Summary)
	} else if res.Reply != "" {
		a.status = firstLine(res.Reply)
	}
	if b, _ := a.selectedBlock(); b == nil {
		a.selectedBlockID = ""
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// historyRestoreTo switches the project content to a traceable history node.
func (a *App) historyRestoreTo(nodeID string) {
	node := HistoryNodeByID(a.proj, nodeID)
	if node == nil {
		return
	}
	label := node.Label
	if !RestoreHistoryNode(a.proj, nodeID) {
		a.toast("恢复历史节点失败")
		return
	}
	a.undo = nil
	a.redo = nil
	a.curRoutineID = a.proj.MainRoutine
	a.clearSelection()
	a.paramBufs = map[string]*string{}
	a.editSessionActive = false
	a.symDirty = true
	a.projectDirty = true
	a.pendingFit = true
	a.syncEditors()
	a.scheduleAutoSave()
	a.syncRememberedExportDir()
	a.status = "已通过操作历史回到：" + label + "（可前进回到较新节点；若继续编辑则会建立新分支）"
	a.toast("已回退到历史节点：" + label)
}

func (a *App) historyForward() {
	if !HistoryForward(a.proj) {
		a.toast("当前已在最新历史节点")
		return
	}
	node := HistoryNodeByID(a.proj, a.proj.History.Current)
	label := ""
	if node != nil {
		label = node.Label
	}
	a.undo = nil
	a.redo = nil
	a.curRoutineID = a.proj.MainRoutine
	a.clearSelection()
	a.paramBufs = map[string]*string{}
	a.symDirty = true
	a.projectDirty = true
	a.pendingFit = true
	a.syncEditors()
	a.scheduleAutoSave()
	a.status = "已前进到历史节点：" + label
}

func (a *App) saveAISettings() {
	ep := strings.TrimSpace(a.aiDraft.Endpoint)
	model := strings.TrimSpace(a.aiDraft.Model)
	key := strings.TrimSpace(a.aiDraft.APIKey)
	if ep == "" && model == "" && key == "" {
		if err := ClearUserAIConfig(); err != nil {
			a.aiError = "清除自定义 AI 设置失败：" + err.Error()
			return
		}
		a.reloadAIConfig()
		a.aiDraft = AIConfig{}
		a.aiError = ""
		a.status = "已清除自定义 AI 配置，恢复使用内置 AI 服务"
		a.toast("已恢复内置默认 AI 配置")
		return
	}
	cfg := NormalizeAIConfig(AIConfig{Endpoint: ep, Model: model, APIKey: key})
	if err := ValidateAIEndpoint(cfg.Endpoint); err != nil {
		a.aiError = err.Error()
		return
	}
	if err := SaveAIConfig(cfg); err != nil {
		a.aiError = "保存 AI 设置失败：" + err.Error()
		return
	}
	a.reloadAIConfig()
	a.aiDraft = userAIConfigDraft()
	a.aiError = ""
	if strings.TrimSpace(a.aiCfg.APIKey) == "" {
		a.status = "AI 自定义设置已保存，但尚未填写你自己的 API Key；自定义配置不会使用内置密钥"
		a.toast("AI 设置已保存，请填写你自己的 API Key 后才能调用")
		return
	}
	a.status = "AI 自定义设置已保存（模型：" + a.aiCfg.Model + "），仅使用你的配置"
	a.toast("AI 自定义设置已保存，后续将只使用你的配置")
}

func (a *App) runAILayout() {
	if a.aiGenerating {
		return
	}
	prompt := strings.TrimSpace(a.aiPrompt)
	if prompt == "" {
		a.aiError = "请先描述想要的工程功能，例如：用 ESP8266 做一个每 2 秒翻转 LED 的工程"
		return
	}
	cfg := NormalizeAIConfig(a.aiCfg)
	if err := ValidateAIEndpoint(cfg.Endpoint); err != nil {
		a.aiError = err.Error()
		return
	}
	if cfg.APIKey == "" {
		if a.aiSource == "builtin" {
			a.aiError = "内置 AI 服务未配置 API Key，请在设置中填写你自己的 API Key"
		} else {
			a.aiError = "API Key 为空：自定义配置不会使用内置密钥，请在 AI 设置中填写你自己的 API Key"
		}
		return
	}
	targetChip := ResolveAIChip(prompt, a.proj.Chip)
	label := "AI 生成版图（会替换当前工程）"
	if targetChip.Name != a.proj.Chip {
		label = fmt.Sprintf("AI 生成版图（将切换芯片 %s → %s，并替换当前工程）", a.proj.Chip, targetChip.Name)
	}
	a.guardUnsaved(label, func() {
		a.startAILayoutGeneration(prompt, cfg, targetChip)
	})
}

func (a *App) startAILayoutGeneration(prompt string, cfg AIConfig, targetChip *ChipSpec) {
	if a.aiGenerating || targetChip == nil {
		return
	}
	a.aiGenID++
	id := a.aiGenID
	oldChip := a.proj.Chip
	base := a.proj.DeepCopy()
	a.aiGenerating = true
	a.aiError = ""
	a.aiSummary = ""
	a.status = "正在请求 AI 生成版图（目标芯片 " + targetChip.Name + "）…"
	go func() {
		res, err := GenerateAILayout(context.Background(), cfg, targetChip.Name, prompt, base)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if id != a.aiGenID {
				return
			}
			a.aiGenerating = false
			if err != nil {
				a.aiError = err.Error()
				a.status = "AI 版图生成失败"
				return
			}
			a.pushUndo()
			a.symDirty = true
			a.proj = res.Project
			a.projectPath = ""
			a.markProjectUnsavedNew()
			a.syncRememberedExportDir()
			a.curRoutineID = a.proj.MainRoutine
			a.clearSelection()
			a.pendingFit = true
			a.centerTab = 0
			a.editSessionActive = false
			a.syncEditors()
			a.aiWarnings = res.Warnings
			a.aiSummary = res.Summary
			a.aiOpen = false
			a.status = res.Summary
			if !strings.EqualFold(oldChip, a.proj.Chip) {
				a.status = fmt.Sprintf("已切换芯片 %s → %s · ", oldChip, a.proj.Chip) + a.status
			}
			if res.Description != "" {
				a.status += " · " + res.Description
			}
			toast := fmt.Sprintf("AI 版图已应用（芯片 %s，新工程未保存，Ctrl+S 保存，Ctrl+Z 可撤销）", a.proj.Chip)
			if !strings.EqualFold(oldChip, a.proj.Chip) {
				toast = fmt.Sprintf("已从 %s 切换到 %s，", oldChip, a.proj.Chip) + toast
			}
			if len(res.Warnings) > 0 {
				toast += fmt.Sprintf("，另有 %d 条提示", len(res.Warnings))
			}
			a.toast(toast)
		})
	}()
}

func (a *App) cancelAIGeneration() {
	a.aiGenID++
	a.aiGenerating = false
	a.aiOpen = false
	a.status = "已取消 AI 版图生成"
}

// ---- Source file management ----

func (a *App) startAddSourceFiles() {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	if isBrowserRuntime() {
		go func() {
			files, err := browserPickMultipleFiles(".c,.h,.cpp,.hpp,.s,.txt,.md,.json,.ini", true)
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("选择文件失败：" + err.Error())
					return
				}
				if len(files) == 0 {
					return
				}
				a.addExtraSourceFiles(files)
			})
		}()
		return
	}
	dir := a.lastImportDir
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "添加源码文件（.c / .h / .cpp / .txt 等文本文件）",
			DefaultPath: dir,
			Multiple:    true,
			Filters: []mygo.FileFilter{
				{Name: "C / 头文件", Extensions: []string{"c", "h", "cpp", "hpp", "s", "S"}},
				{Name: "文本文件", Extensions: []string{"txt", "md", "json", "ini"}},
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
					a.toast("选择文件失败：" + err.Error())
				}
			})
			return
		}
		a.win.Update(func() {
			a.dialogBusy = false
			inputs := make([]ImportInput, 0, len(paths))
			for _, p := range paths {
				raw, rerr := os.ReadFile(p)
				if rerr != nil || len(raw) > 1024*1024 {
					continue
				}
				inputs = append(inputs, ImportInput{Path: filepath.Base(p), Data: raw})
			}
			a.addExtraSourceFiles(inputs)
		})
	}()
}

func (a *App) addExtraSourceFiles(files []ImportInput) {
	extra := cloneStrMap(a.proj.ExtraSources)
	added := 0
	for _, f := range files {
		raw := f.Data
		if len(raw) == 0 || len(raw) > 1024*1024 {
			continue
		}
		base := path.Base(strings.ReplaceAll(strings.TrimSpace(f.Path), "\\", "/"))
		if base == "" || base == "." || base == "/" {
			continue
		}
		if !utf8.Valid(raw) || strings.ContainsRune(string(raw), 0) {
			a.toast("跳过非 UTF-8 文本文件：" + base)
			continue
		}
		rel := "extra/" + base
		for i := 2; ; i++ {
			if _, exists := extra[rel]; !exists {
				if _, exists2 := a.proj.ImportedFiles[rel]; !exists2 {
					break
				}
			}
			ext := path.Ext(base)
			rel = fmt.Sprintf("extra/%s_%d%s", strings.TrimSuffix(base, ext), i, ext)
		}
		extra[rel] = string(raw)
		added++
	}
	if added == 0 {
		return
	}
	a.pushUndo()
	a.proj.ExtraSources = extra
	a.leftTab = 2
	a.status = fmt.Sprintf("已添加 %d 个源码文件到工程", added)
	a.toast(fmt.Sprintf("已添加 %d 个源码文件（可在“源码”页点击编辑）", added))
}
func (a *App) createNewSourceFile() {
	extra := cloneStrMap(a.proj.ExtraSources)
	n := 1
	var rel string
	for {
		rel = fmt.Sprintf("extra/user_code_%d.c", n)
		if _, ok := extra[rel]; !ok {
			if _, ok2 := a.proj.ImportedFiles[rel]; !ok2 {
				break
			}
		}
		n++
	}
	extra[rel] = "/* TileMCU 新增源码文件：可在此编写业务函数，导出时随工程一起输出。 */\n#include <stdint.h>\n\nvoid user_code_entry(void)\n{\n    /* TODO */\n}\n"
	a.pushUndo()
	a.proj.ExtraSources = extra
	a.leftTab = 2
	a.openSourceFile(rel)
	a.status = "已新建源码文件：" + rel
}

func (a *App) allSourcePaths() []string {
	set := map[string]bool{}
	for k := range a.proj.ImportedFiles {
		set[k] = true
	}
	for k := range a.proj.ExtraSources {
		set[k] = true
	}
	for k := range a.proj.ImportedBin {
		set[k] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (a *App) openSourceFile(path string) {
	if _, ok := a.proj.ImportedBin[path]; ok {
		a.sourcePath = path
		a.sourceEdit = "（该文件不是 UTF-8 文本，已按 Base64 原样保留，导出时会原样写回，不在此处编辑）"
		a.sourceReadOnly = true
		a.sourceBinary = true
		a.sourceOpen = true
		a.sourceStart = true
		return
	}
	if content, ok := a.proj.ExtraSources[path]; ok {
		a.sourcePath = path
		a.sourceEdit = content
		a.sourceReadOnly = false
		a.sourceBinary = false
		a.sourceOpen = true
		a.sourcePreview = true
		a.sourceStart = true
		a.sourceDirty = false
		return
	}
	if content, ok := a.proj.ImportedFiles[path]; ok {
		a.sourcePath = path
		a.sourceEdit = content
		a.sourceReadOnly = false
		a.sourceBinary = false
		a.sourceOpen = true
		a.sourcePreview = true
		a.sourceStart = true
		a.sourceDirty = false
		return
	}
	a.toast("找不到源码文件：" + path)
}

func (a *App) saveSourceFile() {
	if a.sourceReadOnly || a.sourcePath == "" {
		return
	}
	content := a.sourceEdit
	a.pushUndo()
	if _, ok := a.proj.ExtraSources[a.sourcePath]; ok {
		m := cloneStrMap(a.proj.ExtraSources)
		m[a.sourcePath] = content
		a.proj.ExtraSources = m
	} else if _, ok := a.proj.ImportedFiles[a.sourcePath]; ok {
		m := cloneStrMap(a.proj.ImportedFiles)
		m[a.sourcePath] = content
		a.proj.ImportedFiles = m
	} else {
		m := cloneStrMap(a.proj.ExtraSources)
		m[a.sourcePath] = content
		a.proj.ExtraSources = m
	}
	a.editSessionActive = false
	a.sourceDirty = false
	a.sourcePreview = true
	a.status = "已保存源码文件：" + a.sourcePath
	a.toast("已保存：" + a.sourcePath)
}

func (a *App) deleteExtraSourceFile(path string) {
	if _, ok := a.proj.ExtraSources[path]; !ok {
		return
	}
	a.pushUndo()
	m := cloneStrMap(a.proj.ExtraSources)
	delete(m, path)
	a.proj.ExtraSources = m
	if a.sourcePath == path {
		a.sourceOpen = false
	}
	a.editSessionActive = false
	a.status = "已从工程移除新增源码：" + path
}

func (a *App) openPinout(selectedPin string) {
	a.pinoutPin = selectedPin
	a.pinoutOpen = true
}

func (a *App) sourcePathsOfRoutine(r *Routine) []string {
	if r == nil || r.SourceRef == "" {
		return nil
	}
	base := strings.Split(r.SourceRef, ":")[0]
	if base == "" {
		return nil
	}
	return []string{base}
}
