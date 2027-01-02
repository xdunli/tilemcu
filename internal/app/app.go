package app

import (
	"context"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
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
	// Op identifies a project-level repair action (adding missing init/font
	// blocks, fixing OLED order, connecting disconnected chains). Empty Op keeps
	// the classic delete/param replacement behavior.
	Op string
}

type Issue struct {
	Severity string // error, warn, info
	Tag      string // short category label shown in the health panel
	Message  string
	Fixes    []FixAction
}

// App owns all native UI state. Fields are mutated on the UI thread except
// background work that is marshalled back through win.Update.
type App struct {
	win             *mygo.Window
	windowMaximized bool
	proj            *Project

	// 工程导览台（前台首页）与用户系统 / 云备份状态。
	home          homeState
	homeOpen      bool
	cloud         cloudState
	remote        remoteState
	warmupStarted bool

	curRoutineID     string
	selectedBlockID  string
	selectedEdgeID   string
	selectedBlockIDs map[string]bool
	selectedEdgeIDs  map[string]bool
	clipboard        *BlockClipboard

	marqueeArmed     bool
	marqueeActive    bool
	marqueeAdd       bool
	marqueeStartWX   float32
	marqueeStartWY   float32
	marqueeCurWX     float32
	marqueeCurWY     float32
	marqueeBase      map[string]bool
	marqueeBaseEdges map[string]bool

	symCache *SymbolTable
	symDirty bool

	// Per-edit UI caches (invalidated whenever the project changes).
	projectRev        uint64
	selBlockCacheProj *Project
	selBlockCacheRev  uint64
	selBlockCacheRtn  string
	selBlockCacheID   string
	selBlockCacheBlk  *Block
	selBlockCacheOr   *Routine
	genCacheProj      *Project
	genCacheRev       uint64
	genCache          *GeneratedProject
	genLoadingProj    *Project
	genLoadingRev     uint64
	genFailedProj     *Project
	genFailedRev      uint64
	genFailMsg        string
	issueCacheProj    *Project
	issueCacheRev     uint64
	issueCache        []Issue
	issueStatsProj    *Project
	issueStatsRev     uint64
	issueStatsErrs    int
	issueStatsWarns   int
	issueStatsInfos   int
	issueStatsFixable int
	pinUseCacheProj   *Project
	pinUseCacheRev    uint64
	pinUseCache       []PinUse
	sourceCacheProj   *Project
	sourceCacheRev    uint64
	sourceCachePaths  []string
	genFilter         string

	// uiDataRev is bumped whenever palette-visible data changes outside the
	// project itself (favorites, snippets, user templates, recents, prefs).
	uiDataRev uint64

	// Cached effective toolbar column preferences for the overflow splitter.
	// The map is rebuilt only when the UI mode or saved layout prefs change.
	toolbarPrefsCacheValid bool
	toolbarPrefsCacheMode  string
	toolbarPrefsCache      map[string]string

	// Cached generated-file index used by the code / business tabs so their
	// file tree does not rebuild maps and sort paths on every frame.
	codeTabIndex codeTabFileIndex

	// Last OLED inspector preview/text preview, reused across repaint frames.
	oledPreviewCache oledPreviewCache

	// Palette search index + last result cache.
	paletteIndex       *paletteStaticIndex
	paletteSearchKey   string
	paletteSearchRev   uint64
	paletteSearchCache *paletteSearchData

	// Virtualized list states and per-frame UI caches.
	paletteListState         ui.ListState
	paletteRowsKey           paletteRowsCacheKey
	paletteRowsCache         []paletteRowEntry
	routineListState         ui.ListState
	sourceTreeListState      ui.ListState
	genTreeListState         ui.ListState
	codePreviewListState     ui.ListState
	businessPreviewListState ui.ListState
	sourceDialogListState    ui.ListState
	treeCollapseRev          uint64
	sourceTreeCacheProj      *Project
	sourceTreeCacheRev       uint64
	sourceTreeCacheCollapse  uint64
	sourceTreeCacheRows      []fileTreeRow
	genTreeCacheProj         *Project
	genTreeCacheRev          uint64
	genTreeCacheCollapse     uint64
	genTreeCacheFilter       string
	genTreeCacheRows         []fileTreeRow
	varsNormProj             *Project
	varsNormRev              uint64
	// Reusable canvas block lookup map, rebuilt only when the routine or project
	// revision changes rather than on every dragged frame.
	canvasBlockMap       map[string]*Block
	canvasBlockMapProj   *Project
	canvasBlockMapRoute  *Routine
	canvasBlockMapRev    uint64
	canvasBlockMapBlocks int
	canvasBlockMapEdges  int
	// Per-project-revision cache of canvas block visuals (definition lookup,
	// category colour, icon and wrapped label/summary/footer strings). Rebuilt
	// lazily for visible blocks only, so dragging and panning never pay
	// BlockLabel/BlockSummary/remixIcon costs per frame.
	canvasVisualProj *Project
	canvasVisualRev  uint64
	canvasVisualDark bool
	canvasVisualMap  map[*Block]*canvasBlockVisual

	// Reusable canvas paint paths. Batching same-colour edges, arrowheads and
	// selection overlays into a handful of paths keeps the per-frame paint list
	// proportional to the number of colours instead of the number of wires,
	// while retaining the backing storage across frames to avoid GC churn.
	canvasEdgeBatchNormal   ui.Path
	canvasEdgeBatchMuted    ui.Path
	canvasEdgeBatchSelected ui.Path
	canvasEdgeHeadNormal    ui.Path
	canvasEdgeHeadMuted     ui.Path
	canvasEdgeHeadSelected  ui.Path
	canvasMinimapEdgePath   ui.Path
	canvasMinimapBlockPath  ui.Path
	canvasMinimapSelPath    ui.Path

	// Chip picker & template dialog caches and virtualized list states.
	chipPickerListState       ui.ListState
	chipPickerSideListState   ui.ListState
	chipPickerCacheValid      bool
	chipPickerCacheQuery      string
	chipPickerCacheKind       string
	chipPickerCacheGroup      string
	chipPickerCachePage       int
	chipPickerCacheCatalogLen int
	chipPickerCacheUsageRev   uint64
	chipPickerCacheItems      []chipBrief
	chipPickerCacheTotal      int
	chipPickerCachePages      int
	chipPickerCacheOutPage    int
	chipPickerCacheSDKRev     uint64
	chipPickerCommonRev       uint64
	chipPickerCommonCount     int
	chipPickerRowsValid       bool
	chipPickerRowsKey         chipPickerListCacheKey
	chipPickerRows            []chipPickerEntry
	chipPickerSideValid       bool
	chipPickerSideKey         chipPickerSideCacheKey
	chipPickerSideEntries     []chipPickerSideEntry

	templateListState           ui.ListState
	templateCatalogCache        []ProjectTemplate
	templateCatalogCacheRev     uint64
	templateCatalogCacheBuiltin int
	templateCatalogCacheUserLen int
	templateCacheValid          bool
	templateCacheCat            string
	templateCacheQuery          string
	templateCacheTotal          int
	templateCacheDataRev        uint64
	templateCacheCatCounts      map[string]int
	templateCacheVisible        []ProjectTemplate
	searchListState             ui.ListState
	pinUseListState             ui.ListState
	issueShown                  int
	varCandCacheProj            *Project
	varCandCacheRev             uint64
	varCandCache                []string
	similarCacheProj            *Project
	similarCacheRev             uint64
	similarCacheRoutine         string
	similarCacheBlock           string
	similarCacheCount           int
	cmdPaletteCacheValid        bool
	cmdPaletteCacheQuery        string
	cmdPaletteCacheInsert       bool
	cmdPaletteCacheProjRev      uint64
	cmdPaletteCacheWireEdge     string
	cmdPaletteCacheWireBlk      string
	cmdPaletteCacheSnips        int
	cmdPaletteCacheRecents      int
	cmdPaletteCacheDataRev      uint64
	cmdPaletteCacheSDKRev       uint64
	cmdPaletteCacheRows         []commandPaletteRow
	cmdPaletteListState         ui.ListState

	// 全局展示所有模组品牌；不再按厂商过滤。
	settingsOpen        bool
	settingsTab         string
	settingsButtonsOpen bool
	settingsChip        string
	settingsDraft       ProjectSettings
	settingsDefines     string
	settingsIncludes    string
	settingsLinker      string
	settingsFlashBase   string
	settingsStartup     string
	settingsLibraries   string

	// Interface layout preferences (persisted in preferences.json).
	uiMode               string
	toolbarPrefs         map[string]string
	panelPrefs           map[string]string
	rightPanelMoreOpen   bool
	simpleInfoPanelOpen  bool // simple mode: user opened the on-demand 变量与引脚 panel
	settingsUIMode       string
	settingsToolbarPrefs map[string]string
	settingsPanelPrefs   map[string]string

	// One-time first-run prompt asking whether to start the interactive
	// onboarding tour. UIModeHintSeen in preferences.json ensures it only
	// appears once on a genuinely fresh install.
	modeHintEligible bool
	modeHintVisible  bool

	// Interactive new-user onboarding tour state (mask, highlights, confetti).
	onboarding onboardingState

	// Interface language runtime (external i18n bundles, persisted in
	// preferences.json). uiLanguage is the active locale; the settings dialog
	// selects by native language name.
	uiLanguage             string
	settingsLanguageChoice string
	languageLoading        bool
	languageError          string
	languageLoadSeq        int

	// OLED image bitmap editor modal + last image folder.
	oledImgOpen  bool
	oledImgDraft oledImageDraft
	lastImageDir string

	// OLED pixel art board modal (draws custom font glyphs / images).
	pixelArtOpen     bool
	pixelArtDraft    pixelArtDraft
	pixelArtRect     ui.Rect
	pixelArtPainting bool
	pixelArtPaintVal bool
	pixelArtLastX    int
	pixelArtLastY    int

	// Searchable chip picker modal (full 10k+ catalogue).
	chipPickerOpen   bool
	chipPickerTarget string
	chipPickerQuery  string
	chipPickerKind   string
	chipPickerGroup  string
	chipPickerChoice string
	chipPickerPage   int

	// Background SDK pack downloads shown in the bottom-right corner.
	sdkDownloadMu sync.Mutex
	sdkDownloads  map[string]*sdkDownloadTask

	// Single-file project workspace state.
	projectPath          string
	lastProjectDir       string
	templateOpen         bool
	userTemplates        []UserProjectTemplate
	myTemplateSaveOpen   bool
	myTemplateSaveEditID string
	myTemplateSaveName   string
	myTemplateSaveDesc   string
	myTemplateSaveError  string
	myTemplateSaveReturn bool
	templateCategory     string
	templateQuery        string
	// Template picker filter/paging state: the text field updates templateQuery
	// immediately, while filtering is debounced and applied to templateAppliedQuery;
	// templateShown bounds how many cards are built per frame.
	templateAppliedQuery string
	templateQueryPending bool
	templateQueryGen     int
	templateShown        int
	templateScroll       ui.ScrollState
	versionOpen          bool
	versions             []ProjectVersion
	versionRestoring     bool
	routineFileFilter    string
	routineScroll        ui.ScrollState
	routineRevealID      string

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

	// Set when newApp restored an autosave draft at startup; the main entry
	// then keeps the draft instead of reopening an older on-disk project.
	recoveredDraftAtStartup bool

	// Export dialog / remembered export destination state.
	exportOpen        bool
	exportDirDraft    string
	exportTargetDraft string
	exportPicking     bool
	// Optional report / migration extras selected in the export dialog.
	exportOptionsReady bool
	exportReportTXT    bool
	exportReportPDF    bool
	exportDeviceTree   bool
	exportWasm         bool
	exportRTThread     bool

	// Local compile check state.
	compileOpen       bool
	compileRunning    bool
	compileResult     *CompileResult
	compileBusyText   string
	compileCompiler   string
	compileShowOutput bool
	compileGen        int
	// One-step build → flash pipeline: when a compile finishes with firmware,
	// automatically open the flash dialog and start writing when possible.
	compileAndFlashPending bool

	themeDark             bool
	leftSidebarWidth      float32
	rightSidebarWidth     float32
	leftSidebarCollapsed  bool
	rightSidebarCollapsed bool
	sidebarDragSide       int // 0 none, 1 left divider, 2 right divider
	leftTab               int
	centerTab             int
	// Desktop right-panel split: upper inspector pane / lower tabbed pane.
	rightPanelBottomTab    int
	rightPanelBottomHeight float32
	// Mobile single-pane workspace (phones and narrow tablets).
	mobilePane           string // ""/"workspace", "blocks", "props", "ai"
	mobileFilePickerOpen bool
	mobileFileSearch     string
	mobileContextOpen    bool
	paletteSearch        string // committed query used to filter the palette
	paletteSearchDraft   string // input draft; only applied on Search click / Enter
	paletteExpanded      string
	paletteSimpleAll     bool // simple mode: user chose to expand the full block library
	showImportedHint     bool
	genFile              string
	treeCollapsed        map[string]bool

	paramBufs       map[string]*string
	paramChecks     map[string]*bool
	paramCheckModel map[string]string
	varPickBufs     map[string]*string
	labelEdit       string

	// Project-level user variable editor state.
	varNewName string
	varNewType string
	varNewInit string

	// Cached variable reference counts keyed by project revision.
	varUseCacheProj *Project
	varUseCacheRev  uint64
	varUseCache     map[string]int

	routineNameEdit string
	projectNameEdit string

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

	panning         bool
	panStartMX      float32
	panStartMY      float32
	panStartPanX    float32
	panStartPanY    float32
	minimapDrag     bool
	minimapDragGeom canvasMinimapGeometry
	minimapGrabDX   float32
	minimapGrabDY   float32

	linkFromID       string
	linkFromPort     string
	linkAnchorOutput bool
	linkClickArmed   bool
	linkMoved        bool
	linkPressX       float32
	linkPressY       float32
	linkMouseX       float32
	linkMouseY       float32
	linkHoverID      string
	linkHoverPort    string
	pointerTouch     bool

	// Two-finger pinch on a touchscreen canvas (canvas_pinch.go).
	pinchActive          bool
	pinchLatch           bool // suppress single-finger pointer events until all fingers lift
	pinchZoomEventLatch  bool // Safari gesture events (InputZoom) own the current pinch
	pinchID0, pinchID1   uint64
	pinchLastDist        float32
	pinchMidX, pinchMidY float32

	paletteDrag *paletteDragState

	pinoutOpen  bool
	pinoutPin   string
	pinoutW     float32
	pinoutH     float32
	pinoutRects map[string]ui.Rect

	// Bulk pin remap target input inside the pinout panel.
	pinRemapFrom string
	pinRemapTo   string

	aiOpen         bool
	aiSettingsOpen bool
	aiChatBusy     bool
	aiChatGen      int
	aiChatScroll   ui.ScrollState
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

	// Unified prompt shown in the browser build when a desktop-only feature
	// (compile, flash, local folders, version snapshots, unsupported Web Serial
	// browsers, etc.) is requested.
	browserUnsupportedOpen   bool
	browserUnsupportedKind   string
	browserUnsupportedDetail string

	// Project-wide search/replace modal.
	searchOpen      bool
	searchQuery     string
	searchReplace   string
	searchMatchCase bool
	searchBlocks    bool
	searchRoutines  bool
	searchBusiness  bool
	searchSources   bool
	searchHits      []SearchHit
	searchTruncated bool
	searchPending   bool
	searchShown     int
	searchGen       int
	searchScroll    ui.ScrollState

	// Quick command palette (Ctrl+Shift+P) and quick block insert (Ctrl+Shift+I).
	commandOpen         bool
	commandQuery        string
	commandActive       int
	commandLastQuery    string
	commandScroll       ui.ScrollState
	commandInsertOnly   bool
	commandInsertUsePos bool
	commandInsertWX     float32
	commandInsertWY     float32
	favoriteBlocks      map[string]bool
	// Smart wiring target remembered while the quick-insert palette is open.
	wireInsertEdgeID  string
	wireInsertAfterID string

	// Reusable block snippets ("代码片段库"), persisted per-user.
	snippets             []BlockSnippet
	snippetOpen          bool
	snippetQuery         string
	snippetScroll        ui.ScrollState
	snippetDeleteID      string
	snippetSaveOpen      bool
	snippetSaveRoutineID string
	snippetSaveIDs       []string
	snippetSaveName      string
	snippetSaveDesc      string
	snippetSaveError     string

	// Inline project-variable rename (syncs every block/expression reference).
	varRenameOld   string
	varRenameValue string
	varRenameError string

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
	serialEncoding  string
	serialInput     string
	serialData      string
	serialPending   []byte
	serialError     string
	serialConnected bool
	serialDev       SerialDevice
	serialRX        int
	serialTX        int
	serialScroll    ui.ScrollState

	// Saved / recent serial commands (quick-send bar in the monitor).
	serialCmdPick    string
	serialSavedCmds  []string
	serialRecentCmds []string
	serialCmdLoaded  bool

	// Recently opened .tilemcu files (persisted in AppData).
	recentProjects []RecentProjectEntry

	dialogBusy    bool
	lastImportDir string
	lastExportDir string

	pendingToast string

	// Multi-selection batch parameter editor.
	batchParamOpen      bool
	batchParamRoutineID string
	batchParamIDs       []string
	batchParamFields    []BatchParamField
	batchParamBuffers   map[string]*string
	batchParamChecks    map[string]*bool
	batchParamChecked   []bool
	batchParamError     string

	// Similar-block selection + batch free-pin allocator.
	batchPinOpen      bool
	batchPinRoutineID string
	batchPinIDs       []string
	batchPinFields    []batchPinField
	batchPinKey       string
	batchPinPick      string
	batchPinError     string
	batchPinNotice    string
	batchPinResult    []BatchPinAssignment

	// Shared rename modal opened from right-click menus (routine/source/block).
	renameOpen   bool
	renameKind   string
	renameTarget string
	renameValue  string
	renameError  string

	// Hardware safety review + chip-change ECO modal (竞赛方向：安全裕量审查与工程改版).
	hardwareReviewOpen   bool
	hardwareReviewTab    int
	hardwareReviewReport *HardwareReviewReport
	hardwareECOTarget    string
	hardwareECOPlan      *HardwareECOPlan
	hardwareECOError     string
	hardwareReviewNotice string
	hardwareECOSuggestions []ECOTargetSuggestion
}

func newApp() *App {
	a := &App{
		proj:                   NewDemoProject(),
		curRoutineID:           "main",
		themeDark:              true,
		mobilePane:             "workspace",
		leftSidebarWidth:       leftSidebarDefaultWidth,
		rightSidebarWidth:      rightSidebarDefaultWidth,
		rightPanelBottomHeight: rightPanelBottomDefaultHeight,
		paramBufs:              map[string]*string{},
		paramChecks:            map[string]*bool{},
		paramCheckModel:        map[string]string{},
		zoom:                   1,
		aiCfg:                  LoadAIConfig(),
		lastImportDir:          defaultStartDir(),
		lastExportDir:          defaultExportDir(),
		lastProjectDir:         defaultStartDir(),
		compileCompiler:        "auto",
		searchBlocks:           true,
		searchRoutines:         true,
		searchBusiness:         true,
		searchSources:          true,
		flashBaud:              "460800",
		serialBaud:             "115200",
		serialEOL:              "\\r\\n (CRLF)",
		serialEncoding:         "自动（UTF-8 / GBK）",
		recentProjects:         LoadRecentProjects(),
		snippets:               LoadBlockSnippets(),
		userTemplates:          LoadUserProjectTemplates(),
	}
	a.home.section = homeSectionRecent
	a.cloud.links = map[string]cloudProjectLink{}
	a.cloud.autoBackup = true
	a.loadCloudSession()
	a.loadRemoteConfigCache()
	a.reloadAIConfig()
	a.aiDraft = userAIConfigDraft()
	hadUIPrefs := uiPreferencesFileExists()
	uiPrefs := loadUIPreferences()
	a.modeHintEligible = !hadUIPrefs && !uiPrefs.UIModeHintSeen
	a.loadLayoutPreferencesFrom(uiPrefs)
	a.uiLanguage = defaultLocale
	a.settingsLanguageChoice = localeNativeName(defaultLocale)
	a.favoriteBlocks = loadFavoriteBlockKeys()
	a.selectedBlockIDs = map[string]bool{}
	a.symDirty = true
	a.syncEditors()
	a.pendingFit = true
	a.syncRememberedExportDir()
	a.savedDigest = projectDigest(a.proj)
	if a.uiMode == uiModePro {
		a.status = "示例工程「LED 闪烁」已载入"
	}
	// If the previous process exited unexpectedly while edits were unsaved,
	// restore that work automatically instead of showing the demo project.
	a.restoreRecoveredDraft()
	a.startFirstRunModeHintIfNeeded()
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
	if a.selBlockCacheProj == a.proj &&
		a.selBlockCacheRev == a.projectRev &&
		a.selBlockCacheRtn == a.curRoutineID &&
		a.selBlockCacheID == a.selectedBlockID {
		return a.selBlockCacheBlk, a.selBlockCacheOr
	}
	foundRoutine, b, _ := a.proj.FindBlock(a.selectedBlockID)
	var r *Routine
	if b != nil {
		r = a.proj.RoutineByID(a.curRoutineID)
		if r == nil {
			r = foundRoutine
		}
	}
	a.selBlockCacheProj = a.proj
	a.selBlockCacheRev = a.projectRev
	a.selBlockCacheRtn = a.curRoutineID
	a.selBlockCacheID = a.selectedBlockID
	a.selBlockCacheBlk = b
	a.selBlockCacheOr = r
	if b == nil {
		return nil, nil
	}
	return b, r
}

func (a *App) syncEditors() {
	r := a.currentRoutine()
	a.routineNameEdit = r.Name
	a.projectNameEdit = a.proj.Name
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
	if a.selectedEdgeIDs != nil {
		a.selectedEdgeIDs = map[string]bool{}
	}
	a.paramBufs = map[string]*string{}
	a.labelEdit = ""
}

func (a *App) selectBlock(id string) {
	if id == "" {
		a.clearSelection()
		return
	}
	if a.isSimpleMode() {
		a.simpleInfoPanelOpen = false
		a.rightSidebarCollapsed = false
	}
	if a.selectedBlockID == id && a.selectedEdgeID == "" && a.selectedEdgeCount() == 0 && (a.selectedBlockIDs == nil || (a.selectedBlockIDs[id] && len(a.selectedBlockIDs) == 1)) {
		return
	}
	a.selectedBlockID = id
	a.selectedBlockIDs = map[string]bool{id: true}
	a.selectedEdgeID = ""
	a.selectedEdgeIDs = map[string]bool{}
	a.editSessionActive = false
	a.refreshBlockBuffers()
}

func (a *App) selectEdge(id string) {
	if id != "" && a.isSimpleMode() {
		a.simpleInfoPanelOpen = false
		a.rightSidebarCollapsed = false
	}
	a.selectedEdgeID = id
	a.selectedEdgeIDs = map[string]bool{}
	if id != "" {
		a.selectedEdgeIDs[id] = true
	}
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
	a.clearLinkState()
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
	a.selectedEdgeIDs = map[string]bool{}
	a.selectedBlockIDs = map[string]bool{}
	if b, _ := a.selectedBlock(); b == nil {
		a.selectedBlockID = ""
	} else {
		a.selectedBlockIDs[b.ID] = true
	}
	a.marqueeArmed, a.marqueeActive = false, false
	a.marqueeBase = nil
	a.marqueeBaseEdges = nil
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
	if a.selectedBlockCount() > 0 {
		a.deleteSelectedBlocks()
		return
	}
	if a.selectedEdgeCount() > 0 {
		a.deleteSelectedEdges()
		return
	}
	a.status = "先点击或框选画布上的积木/连线，再按 Del / Backspace 删除"
}

func (a *App) duplicateSelectedBlock() {
	a.duplicateSelectedBlocks()
}

// deleteSelectedEdge keeps the single-edge entry point; multi-edge deletion
// goes through deleteSelectedEdges.
func (a *App) deleteSelectedEdge() {
	a.deleteSelectedEdges()
}

func (a *App) deleteSelectedEdges() {
	r := a.currentRoutine()
	ids := a.selectedEdgeIDsInOrder()
	if len(ids) == 0 || r == nil {
		return
	}
	remove := map[string]bool{}
	for _, id := range ids {
		remove[id] = true
	}
	found := 0
	for _, e := range r.Edges {
		if remove[e.ID] {
			found++
		}
	}
	if found == 0 {
		a.selectedEdgeID = ""
		a.selectedEdgeIDs = map[string]bool{}
		return
	}
	a.pushUndo()
	for _, id := range ids {
		a.proj.RemoveEdge(r, id)
	}
	a.selectedEdgeID = ""
	a.selectedEdgeIDs = map[string]bool{}
	a.editSessionActive = false
	if found == 1 {
		a.status = "已删除连线（代码块保留）"
	} else {
		a.status = fmt.Sprintf("已删除 %d 条连线（代码块保留）", found)
	}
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
	a.retrySDKSupportOnDemand(true)
}

func (a *App) applyFix(fix FixAction) {
	if a.proj == nil {
		return
	}
	a.pushUndo()
	if !a.applyFixNoUndo(fix) {
		if len(a.undo) > 0 {
			a.undo = a.undo[:len(a.undo)-1]
		}
		a.syncDirtyFromBaseline()
		return
	}
	a.symDirty = true
	a.editSessionActive = false
	a.invalidateProjectCaches()
	a.refreshBlockBuffers()
	a.syncEditors()
	a.status = "已应用修复：" + fix.Label
}

func (a *App) applyFixNoUndo(fix FixAction) bool {
	if a.proj == nil {
		return false
	}
	if fix.Op != "" {
		return applyStructuralFix(a.proj, fix)
	}
	if fix.Delete {
		r := a.proj.RoutineByID(fix.RoutineID)
		if r == nil {
			r = a.currentRoutine()
		}
		if r == nil || !a.proj.RemoveBlock(r, fix.BlockID) {
			return false
		}
		if a.selectedBlockID == fix.BlockID {
			a.clearSelection()
		}
		return true
	}
	r := a.proj.RoutineByID(fix.RoutineID)
	if r == nil {
		r = a.currentRoutine()
	}
	if r == nil {
		return false
	}
	b := r.BlockByID(fix.BlockID)
	if b == nil {
		return false
	}
	if b.Params == nil {
		b.Params = map[string]string{}
	}
	b.Params[fix.ParamKey] = fix.NewValue
	NormalizeBlockParams(b, ChipByName(a.proj.Chip), a.proj, r)
	return true
}

// ---- Project validation and pin conflict fixes ----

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
				// 同一 I2C / SPI / UART 总线上的控制器与外设共享总线引脚属于正常复用，
				// 例如 uart.init(USART1) 与挂在该串口上的 CO2/颗粒物传感器 component.init。
				if (a.Category == "i2c" && b.Category == "i2c") || (a.Category == "spi" && b.Category == "spi") ||
					(a.Category == "uart" && b.Category == "uart") {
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
			Tag:      "引脚冲突",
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
			if b.Disabled || b.Type != "call.routine" {
				continue
			}
			target := b.Params["routine"]
			if target == "" || p.RoutineByID(target) == nil {
				issues = append(issues, Issue{
					Severity: "warn",
					Tag:      "子程序调用",
					Message:  fmt.Sprintf("「%s」里的调用块没有有效目标子程序", r.Name),
					Fixes: []FixAction{{
						Label: "删除该调用块", RoutineID: r.ID, BlockID: b.ID, Delete: true,
					}},
				})
			} else if target == r.ID {
				issues = append(issues, Issue{
					Severity: "warn",
					Tag:      "子程序调用",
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
			if b.Disabled {
				continue
			}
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
		issue := Issue{Severity: "info", Tag: "重复初始化", Message: fmt.Sprintf("模块 %s 初始化了 %d 次（重复初始化可能无意义）", mod, len(list))}
		for i := 1; i < len(list) && len(issue.Fixes) < 2; i++ {
			issue.Fixes = append(issue.Fixes, FixAction{
				Label: "删除重复初始化", RoutineID: list[i].RoutineID, BlockID: list[i].BlockID, Delete: true,
			})
		}
		issues = append(issues, issue)
	}

	// OLED 8x8 font readability hint for Chinese text.
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Disabled {
				continue
			}
			if msg := oled8x8ChineseWarning(b); msg != "" {
				issues = append(issues, Issue{
					Severity: "warn",
					Tag:      "OLED 字库",
					Message:  fmt.Sprintf("「%s」：%s", BlockLabel(b, p), msg),
				})
			}
		}
	}

	sevRank := map[string]int{"error": 0, "warn": 1, "info": 2}
	sort.SliceStable(issues, func(i, j int) bool {
		return sevRank[issues[i].Severity] < sevRank[issues[j].Severity]
	})
	return issues
}

// ---- Param buffer helpers for inspector ----

func (a *App) varPickBuffer(b *Block, pd ParamDef) *string {
	if a.varPickBufs == nil {
		a.varPickBufs = map[string]*string{}
	}
	key := b.ID + ":" + pd.Key + ":pick"
	if p, ok := a.varPickBufs[key]; ok {
		return p
	}
	p := new(string)
	*p = ""
	a.varPickBufs[key] = p
	return p
}

func (a *App) paramCheckBuffer(b *Block, pd ParamDef) *bool {
	if a.paramChecks == nil {
		a.paramChecks = map[string]*bool{}
		a.paramCheckModel = map[string]string{}
	}
	key := b.ID + ":" + pd.Key + ":check"
	modelVal := boolParamValue(parseBoolParam(b.Params[pd.Key]))
	if p, ok := a.paramChecks[key]; ok {
		if a.paramCheckModel[key] != modelVal {
			*p = parseBoolParam(b.Params[pd.Key])
			a.paramCheckModel[key] = modelVal
		}
		return p
	}
	p := new(bool)
	*p = parseBoolParam(b.Params[pd.Key])
	a.paramChecks[key] = p
	a.paramCheckModel[key] = modelVal
	return p
}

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
	if blockBaseType(b.Type) == "component.init" {
		b.Params["pin"] = c.DefaultPin
		b.Params["pin2"] = c.DefaultPin2
		b.Params["pin3"] = c.DefaultPin3
		if c.ID == "stepper" {
			b.Params["pin2"] = "PA1"
			b.Params["pin3"] = "PA2"
			b.Params["pin4"] = "PA3"
		}
		b.Params["bus"] = c.DefaultBus
		if c.DefaultAddr == "" {
			b.Params["address"] = "-"
		} else {
			b.Params["address"] = c.DefaultAddr
		}
		switch componentPrimaryInterface(*c) {
		case "I2C":
			scl, sda := c.DefaultPin, c.DefaultPin2
			if scl == "" {
				scl = "PB6"
			}
			if sda == "" {
				sda = "PB7"
			}
			b.Params["scl"], b.Params["sda"] = scl, sda
			delete(b.Params, "tx")
			delete(b.Params, "rx")
		case "UART":
			tx, rx := c.DefaultPin, c.DefaultPin2
			if tx == "" {
				tx = "PA2"
			}
			if rx == "" {
				rx = "PA3"
			}
			b.Params["tx"], b.Params["rx"] = tx, rx
			delete(b.Params, "scl")
			delete(b.Params, "sda")
		default:
			delete(b.Params, "tx")
			delete(b.Params, "rx")
			delete(b.Params, "scl")
			delete(b.Params, "sda")
		}
		if m, ok := componentModelOverride(blockModelName(b)); ok {
			b.Params["bus"] = m.bus
			b.Params["address"] = m.addr
			if m.pin != "" {
				b.Params["pin"] = m.pin
			}
			if m.pin2 != "" {
				b.Params["pin2"] = m.pin2
			}
			switch {
			case strings.HasPrefix(m.bus, "I2C"):
				b.Params["scl"], b.Params["sda"] = m.pin, m.pin2
				delete(b.Params, "tx")
				delete(b.Params, "rx")
			case strings.HasPrefix(m.bus, "SPI"):
				delete(b.Params, "scl")
				delete(b.Params, "sda")
				delete(b.Params, "tx")
				delete(b.Params, "rx")
			}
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
	if b.Type == "component.init" && pd.Key == "bus" {
		if c := ComponentByID(ComponentIDFromChoice(b.Params["component"])); c != nil {
			switch componentPrimaryInterface(*c) {
			case "UART":
				tx, rx := uartPinsForBus(val)
				b.Params["tx"], b.Params["rx"] = tx, rx
			case "I2C":
				if strings.Contains(strings.ToUpper(val), "I2C2") {
					b.Params["scl"], b.Params["sda"] = "PB10", "PB11"
				} else {
					b.Params["scl"], b.Params["sda"] = "PB6", "PB7"
				}
			}
		}
	}
	_, r := a.selectedBlock()
	if r == nil {
		r = a.currentRoutine()
	}
	NormalizeBlockParams(b, ChipByName(a.proj.Chip), a.proj, r)
	if b.Type == "oled.image" && pd.Key != "instance" && pd.Key != "symbol" {
		RefreshOLEDImageBlock(b)
	}
	if pd.Kind == "module" || pd.Kind == "routine" || pd.Kind == "component" {
		a.refreshBlockBuffersKeepLabel()
	}
}

func (a *App) refreshBlockBuffersKeepLabel() {
	label := a.labelEdit
	a.paramBufs = map[string]*string{}
	a.paramChecks = map[string]*bool{}
	a.paramCheckModel = map[string]string{}
	a.varPickBufs = map[string]*string{}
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
			if def.OpType == "component.init" {
				if c := ComponentByID(def.FamilyID); c != nil {
					return componentInitVisibleParams(def.Params, *c, b)
				}
			}
		}
		out := make([]ParamDef, 0, len(def.Params))
		for _, pd := range def.Params {
			if !pd.Locked {
				out = append(out, pd)
			}
		}
		if len(out) > 0 {
			return visibleFilterParams(def, out, b)
		}
		return out
	}
	if b.Type == "module.init" {
		m := ModuleByName(b.Params["module"])
		isSPI := m != nil && m.Interface == "SPI"
		isG24 := m != nil && m.Category == "g24"
		isPanP := isPan3120PModule(m)
		chipPH, freqPH := buildModuleInitPlaceholders(m)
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
			case "cps", "csd":
				if !isPanP {
					continue
				}
				pd.Kind = "pin"
				pd.Default = pan3120GcPin(b, pd.Key)
				if pd.Key == "cps" {
					pd.Label = "GC1131 CPS 控制引脚"
				} else {
					pd.Label = "GC1131 CSD 使能引脚（勿与 I2C/OLED 等复用）"
				}
				pd.Placeholder = ""
			case "chip_model":
				pd.Placeholder = chipPH
			case "work_freq":
				pd.Placeholder = freqPH
			}
			out = append(out, pd)
		}
		return out
	}
	if b.Type == "oled.show" && oledShowIsMultiline(b) {
		out := make([]ParamDef, 0, len(def.Params))
		for _, pd := range def.Params {
			if pd.Key == "text" {
				pd.Multiline = true
				pd.Placeholder = "支持多行文本，换行后依次显示到下一行；例如：\n温度: 25℃\n湿度: 60%"
			}
			out = append(out, pd)
		}
		return out
	}
	if b.Type == "component.init" {
		if c := ComponentByID(ComponentIDFromChoice(b.Params["component"])); c != nil {
			return componentInitVisibleParams(def.Params, *c, b)
		}
	}
	return visibleFilterParams(def, def.Params, b)
}

// visibleFilterParams hides filter tuning fields that do not apply to the
// selected mode and keeps the legacy ADC/component UI unchanged by default.
func visibleFilterParams(def *BlockDef, params []ParamDef, b *Block) []ParamDef {
	if b == nil || def == nil {
		return params
	}
	if b.Type == "signal.filter" {
		mode := strings.TrimSpace(b.Params["mode"])
		if mode == "" {
			mode = "一阶低通 EMA"
		}
		out := make([]ParamDef, 0, len(params))
		for _, pd := range params {
			if pd.Key == "alpha" && !strings.Contains(mode, "EMA") {
				continue
			}
			if pd.Key == "threshold" && !strings.Contains(mode, "死区") {
				continue
			}
			out = append(out, pd)
		}
		return out
	}
	hasFilter := false
	for _, pd := range params {
		if pd.Key == "filter_mode" {
			hasFilter = true
			break
		}
	}
	if !hasFilter {
		return params
	}
	// Generic component.read stays clean for digital/display families.
	if def.OpType == "" && b.Type == "component.read" {
		c := ComponentByID(ComponentIDFromChoice(b.Params["component"]))
		if c == nil || !componentIsAnalogFamily(*c) {
			out := make([]ParamDef, 0, len(params))
			for _, pd := range params {
				if pd.Key == "filter_mode" || pd.Key == "filter_alpha" {
					continue
				}
				out = append(out, pd)
			}
			return out
		}
	}
	fmode := strings.TrimSpace(b.Params["filter_mode"])
	if fmode == "" {
		fmode = adcFilterOff
	}
	if !strings.Contains(fmode, "EMA") && !strings.Contains(fmode, "工业") {
		out := make([]ParamDef, 0, len(params))
		for _, pd := range params {
			if pd.Key == "filter_alpha" {
				continue
			}
			out = append(out, pd)
		}
		return out
	}
	return params
}

func componentInitVisibleParams(params []ParamDef, c ComponentSpec, b *Block) []ParamDef {
	iface := componentPrimaryInterface(c)
	if c.ID == "oled" && b != nil {
		if v := strings.ToUpper(strings.TrimSpace(b.Params["interface"])); v != "" {
			iface = v
		} else if strings.Contains(strings.ToUpper(b.Params["model"]), "SPI") {
			iface = "SPI"
		}
	}
	has := make(map[string]bool, len(params))
	for _, pd := range params {
		has[pd.Key] = true
	}
	out := make([]ParamDef, 0, len(params)+6)
	for _, pd := range params {
		if pd.Locked {
			continue
		}
		if pd.Key == "pin" {
			if iface == "I2C" || iface == "UART" || c.ID == "oled" {
				continue
			}
			switch c.ID {
			case "curtain":
				pd.Label = "遮光帘正转/开引脚 (IN1)"
			case "heater":
				pd.Label = "加热引脚 1（低档 / 加热1）"
			case "stepper":
				pd.Label = "步进 IN1 / STEP 引脚"
			}
		}
		if c.ID == "oled" {
			switch pd.Key {
			case "sck", "mosi", "miso", "cs":
				if iface != "SPI" {
					continue
				}
			case "scl", "sda":
				if iface == "SPI" {
					continue
				}
			case "address":
				if iface == "SPI" {
					continue
				}
			case "speed":
				if iface == "SPI" {
					continue
				}
			case "mode":
				if iface == "SPI" {
					continue
				}
			}
		}
		out = append(out, pd)
	}
	appendIfMissing := func(pd ParamDef) {
		if has[pd.Key] {
			return
		}
		has[pd.Key] = true
		out = append(out, pd)
	}
	if c.ID == "oled" {
		defaultIface := "I2C"
		if strings.Contains(strings.ToUpper(b.Params["model"]), "SPI") {
			defaultIface = "SPI"
		}
		appendIfMissing(ParamDef{Key: "interface", Label: "接口", Kind: "select", Default: defaultIface, Options: []string{"I2C", "SPI"}})
		if iface != "SPI" {
			appendIfMissing(ParamDef{Key: "speed", Label: "I2C 速率", Kind: "select", Default: "跟随总线", Options: []string{"跟随总线", "100000", "400000", "1000000"}, Help: "跟随总线时沿用 i2c.init 的速率；未单独配置 I2C 总线时 STM32F1 默认 100 kHz（默认软件 I2C），其他芯片默认 400 kHz"})
			appendIfMissing(ParamDef{Key: "mode", Label: "I2C 模式", Kind: "select", Default: "跟随总线", Options: []string{"跟随总线", "硬件 I2C", "软件 I2C"}, Help: "跟随总线时沿用 i2c.init 的模式；选硬件/软件可覆盖当前总线模式"})
		}
		appendIfMissing(ParamDef{Key: "driver", Label: "驱动芯片", Kind: "select", Default: oledDriverForModel(b.Params["model"]), Options: []string{"SSD1306", "SH1106", "SSD1309"}})
		appendIfMissing(ParamDef{Key: "width", Label: "像素宽度", Kind: "number", Default: "128", Help: "可自定义屏幕分辨率宽度（1-512），例如 128 / 96 / 160；模拟屏与生成驱动会按该尺寸生成"})
		appendIfMissing(ParamDef{Key: "height", Label: "像素高度", Kind: "number", Default: "64", Help: "可自定义屏幕分辨率高度（1-512），例如 64 / 32 / 80 / 128；模拟屏与生成驱动会按该尺寸生成"})
		if iface == "SPI" {
			appendIfMissing(pinParam("sck", "SCK 引脚（SPI，留空沿用总线配置）", ""))
			appendIfMissing(pinParam("mosi", "MOSI 引脚（SPI，留空沿用总线配置）", ""))
			appendIfMissing(pinParam("miso", "MISO 引脚（SPI，留空沿用总线配置）", ""))
			appendIfMissing(pinParam("cs", "CS 引脚（SPI，留空沿用总线配置）", ""))
		} else {
			appendIfMissing(pinParam("scl", "I2C SCL 引脚", firstNonEmpty(c.DefaultPin, "PB6")))
			appendIfMissing(pinParam("sda", "I2C SDA 引脚", firstNonEmpty(c.DefaultPin2, "PB7")))
		}
	} else {
		switch iface {
		case "I2C":
			appendIfMissing(pinParam("scl", "I2C SCL 引脚", firstNonEmpty(c.DefaultPin, "PB6")))
			appendIfMissing(pinParam("sda", "I2C SDA 引脚", firstNonEmpty(c.DefaultPin2, "PB7")))
		case "UART":
			appendIfMissing(pinParam("tx", "UART TX（接模块 RX）", firstNonEmpty(c.DefaultPin, "PA2")))
			appendIfMissing(pinParam("rx", "UART RX（接模块 TX）", firstNonEmpty(c.DefaultPin2, "PA3")))
		}
	}
	switch c.ID {
	case "stepper":
		appendIfMissing(pinParam("pin2", "步进 IN2 / DIR 引脚（STEP/DIR 时为 DIR）", "PA1"))
		appendIfMissing(pinParam("pin3", "步进 IN3 引脚（四相 ULN2003 使用）", "PA2"))
		appendIfMissing(pinParam("pin4", "步进 IN4 引脚（四相 ULN2003 使用）", "PA3"))
	case "heater":
		appendIfMissing(pinParam("pin2", "加热引脚 2（高档 / 加热2）", firstNonEmpty(c.DefaultPin2, "PA7")))
	case "curtain":
		appendIfMissing(pinParam("pin2", "遮光帘反转/关引脚 (IN2)", firstNonEmpty(c.DefaultPin2, "PA1")))
		appendIfMissing(pinParam("pin3", "遮光帘使能/停止引脚 (EN/IN3)", firstNonEmpty(c.DefaultPin3, "PA2")))
	case "mq_gas":
		appendIfMissing(ParamDef{Key: "clean_air_zero", Label: "开机洁净空气自动归零", Kind: "select", Default: "关闭", Options: []string{"关闭", "开启"}, Help: "开启后初始化时采样 16 次 ADC 作为洁净空气本底并自动扣除，改善 MQ-2 / MQ-7 洁净空气读数；请确保上电初始化时传感器处于洁净空气"})
	}
	return out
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
		// Open the browser folder picker synchronously inside this UI event so
		// the click is still a user gesture; only waiting and parsing happen
		// asynchronously.
		promise, err := browserStartProjectFolderPick()
		if err != nil {
			a.dialogBusy = false
			a.toast("选择工程文件夹失败：" + err.Error())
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
		if strings.HasSuffix(report.Mode, "工程") && (strings.Contains(report.Mode, "嘉立创EDA") || strings.Contains(report.Mode, "KiCad")) {
			a.leftTab = 0
			sourceLabel := strings.TrimSuffix(report.Mode, "工程")
			a.status = fmt.Sprintf("已从%s工程生成「%s」：芯片 %s，%d 个画布 / %d 个积木（尚未保存，Ctrl+S 保存）", sourceLabel, proj.Name, proj.Chip, len(proj.Routines), proj.TotalBlocks())
			a.toast(fmt.Sprintf("已从%s生成 %d 个初始化积木（芯片 %s）", sourceLabel, proj.TotalBlocks(), proj.Chip))
			return
		}
		if report.Mode == "TileMCU 工程文件" {
			a.leftTab = 0
			a.status = fmt.Sprintf("已恢复工程「%s」：%d 个画布 / %d 个积木，保留 %d 个原工程文件（芯片 %s，尚未保存，Ctrl+S 保存）", proj.Name, len(proj.Routines), proj.TotalBlocks(), report.FilesKept, proj.Chip)
			a.toast(fmt.Sprintf("已恢复工程「%s」：%d 个画布 / %d 个积木（新工程未保存，Ctrl+S 保存）", proj.Name, len(proj.Routines), proj.TotalBlocks()))
			return
		}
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
	// Once a project has exported to a folder, Ctrl+E /「导出工程」updates that
	// folder in one click using the target platform saved in project settings.
	// A brand-new project has no export directory yet, and the browser has no
	// folder concept at all: in both cases ask the user to choose an export
	// template/target first instead of silently using a default.
	if !isBrowserRuntime() {
		if dir := strings.TrimSpace(a.proj.ExportDir); dir != "" {
			a.exportProjectTo(dir, EffectiveExportTarget(a.proj))
			return
		}
	}
	a.openExportDialog()
}

func (a *App) reloadAIConfig() {
	cfg, source := LoadAIConfigWithSource()
	a.aiCfg = cfg
	a.aiSource = source
}

// openAIPane shows the conversational assistant on every layout. On phones the
// assistant lives in its own full-screen pane, so every entry point (floating
// button, shortcut, command palette, canvas menu) must switch there as well.
func (a *App) openAIPane() {
	a.aiOpen = true
	a.mobilePane = "ai"
	if isBrowserRuntime() {
		a.requestBrowserAsset(lazyAssetKindAIPrompts)
		a.requestBrowserAsset(lazyAssetKindProjectTemplates)
	}
}

func (a *App) openAIModal() {
	a.aiDraft = userAIConfigDraft()
	a.aiError = ""
	a.aiSummary = ""
	a.openAIPane()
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

func (a *App) aiChatSend(text string) {
	a.safelyRun("AI 对话发送", func() { a.aiChatSendInner(text) })
}

func (a *App) aiChatChoose(value string) {
	a.safelyRun("AI 确认卡片操作", func() { a.aiChatChooseInner(value) })
}

func (a *App) applyAIChatResult(res AIChatResult) {
	a.aiChatScroll.Y = math.MaxFloat32
	if res.RequestSave {
		a.startSaveProject(false)
	}
	if !res.ProjectChanged {
		if res.Reply != "" {
			a.status = firstLine(res.Reply)
		}
		return
	}
	a.invalidateProjectCaches()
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
	a.invalidateProjectCaches()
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
	a.invalidateProjectCaches()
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
	if a.aiSource == "builtin" || a.aiSource == "" {
		a.status = "已保存 AI 设置，当前使用内置 AI 服务"
		a.toast("已恢复内置 AI 服务")
		return
	}
	if aiNeedsAPIKey(a.aiCfg) {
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
	if aiNeedsAPIKey(cfg) {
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
		res, err := generateAILayoutForPlatform(context.Background(), cfg, targetChip.Name, prompt, base)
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
		promise, err := browserStartMultipleFilesPick(".c,.h,.cpp,.hpp,.s,.txt,.md,.json,.ini", true)
		if err != nil {
			a.dialogBusy = false
			a.toast("选择文件失败：" + err.Error())
			return
		}
		go func() {
			files, err := browserAwaitMultipleFilesPick(promise)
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
			a.busyText = "正在读取源码文件…"
			a.status = "正在读取所选源码文件（最多 1 MB / 个）…"
		})
		inputs := make([]ImportInput, 0, len(paths))
		for _, p := range paths {
			raw, rerr := os.ReadFile(p)
			if rerr != nil || len(raw) > 1024*1024 {
				continue
			}
			inputs = append(inputs, ImportInput{Path: filepath.Base(p), Data: raw})
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			a.addExtraSourceFiles(inputs)
			if len(inputs) == 0 {
				a.toast("没有可添加的文本源码文件（单文件需小于 1 MB）")
			}
			a.redraw()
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
