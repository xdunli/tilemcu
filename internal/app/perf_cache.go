package app

import (
	"strings"
)

// invalidateProjectCaches bumps the generation counter so every per-edit UI
// cache is rebuilt on the next frame. Callers should invoke it after mutating
// a.proj (or replacing it).
func (a *App) invalidateProjectCaches() {
	a.projectRev++
	a.genCacheProj = nil
	a.genCache = nil
	a.genLoadingProj = nil
	a.genLoadingRev = 0
	a.genFailedProj = nil
	a.genFailedRev = 0
	a.genFailMsg = ""
	a.issueCacheProj = nil
	a.issueCache = nil
	a.pinUseCacheProj = nil
	a.pinUseCache = nil
	a.sourceCacheProj = nil
	a.sourceCachePaths = nil
	a.sourceTreeCacheProj = nil
	a.sourceTreeCacheRows = nil
	a.genTreeCacheProj = nil
	a.genTreeCacheRows = nil
	a.varsNormProj = nil
	a.varCandCacheProj = nil
	a.varCandCache = nil
	a.similarCacheProj = nil
	a.issueShown = 0
}

// prefetchGeneratedSDKPack starts one background download for the active
// chip's SDK pack. The code preview itself never blocks on the network;
// once the pack is ready the preview cache is invalidated and redrawn.
func (a *App) prefetchGeneratedSDKPack() {
	a.prefetchGeneratedSDKPackEx(false)
}

// retrySDKSupportOnDemand is called from concrete user operations (opening a
// project/template, switching chips, entering the code tab, exporting or
// compiling). When a pack or the SDK catalogue was not recognized before, it
// starts a fresh request instead of giving up after the first attempt.
func (a *App) retrySDKSupportOnDemand(force bool) {
	a.prefetchGeneratedSDKPackEx(force)
}

func (a *App) prefetchGeneratedSDKPackEx(force bool) {
	if a == nil || a.proj == nil || a.win == nil {
		return
	}
	chip := ChipByName(a.proj.Chip)
	if chip == nil {
		return
	}
	pack, _, _, ok := ResolveSDKPackForChip(chip)
	if !ok || pack == nil {
		if isBrowserRuntime() {
			a.retryBrowserSDKIndexOnDemand(force)
		} else {
			requestDesktopSDKIndexRetry(a, force)
		}
		return
	}
	if !sdkPackIsVirtual(pack) || sdkPackUsesSynthesizedSupport(pack) || virtualSDKPackLoaded(pack.ID) {
		return
	}
	if isBrowserRuntime() {
		// The browser main module never downloads or unpacks SDK support
		// archives; lazy codegen/import workers own the virtual SDK packs.
		return
	}
	prefetchDesktopSDKPack(a, pack, force)
}

// generatedProjectForUI returns the generated preview for the code tab,
// reusing the previous result until the project is edited.
func (a *App) generatedProjectForUI() *GeneratedProject {
	if a.proj == nil {
		return nil
	}
	if a.genCache != nil && a.genCacheProj == a.proj && a.genCacheRev == a.projectRev {
		return a.genCache
	}
	if isBrowserRuntime() {
		// The browser main module no longer compiles the code generator; it is
		// loaded on demand as a WASM worker. Trigger one request per project
		// revision and paint the result when the worker responds.
		if a.genFailedProj == a.proj && a.genFailedRev == a.projectRev {
			return nil
		}
		if a.genLoadingProj == a.proj && a.genLoadingRev == a.projectRev {
			return nil
		}
		a.prefetchGeneratedSDKPack()
		a.startBrowserGeneratedPreview()
		return nil
	}
	if a.genCache != nil && a.genCacheProj == a.proj && a.genCacheRev == a.projectRev {
		return a.genCache
	}
	a.prefetchGeneratedSDKPack()
	gen := generateProjectForUISync(a.proj)
	if gen == nil {
		return nil
	}
	a.genCache = gen
	a.genCacheProj = a.proj
	a.genCacheRev = a.projectRev
	return gen
}

// projectIssuesForUI caches ValidateProject results for the property panel.
func (a *App) projectIssuesForUI() []Issue {
	if a.issueCache != nil && a.issueCacheProj == a.proj && a.issueCacheRev == a.projectRev {
		return a.issueCache
	}
	issues := AuditProject(a.proj)
	if issues == nil {
		issues = []Issue{}
	}
	a.issueCache = issues
	a.issueCacheProj = a.proj
	a.issueCacheRev = a.projectRev
	return issues
}

// pinUsesForUI caches the pin occupancy list for the property panel.
func (a *App) pinUsesForUI() []PinUse {
	if a.pinUseCache != nil && a.pinUseCacheProj == a.proj && a.pinUseCacheRev == a.projectRev {
		return a.pinUseCache
	}
	uses := collectPinUses(a.proj)
	if uses == nil {
		uses = []PinUse{}
	}
	a.pinUseCache = uses
	a.pinUseCacheProj = a.proj
	a.pinUseCacheRev = a.projectRev
	return uses
}

// variableCandidatesForUI caches Project.VariableCandidates across frames so
// selecting a block with variable parameters does not rescan every block in
// every routine on every UI rebuild.
func (a *App) variableCandidatesForUI() []string {
	if a.proj == nil {
		return nil
	}
	if a.varCandCache != nil && a.varCandCacheProj == a.proj && a.varCandCacheRev == a.projectRev {
		return a.varCandCache
	}
	cands := a.proj.VariableCandidates()
	if cands == nil {
		cands = []string{}
	}
	a.varCandCache = cands
	a.varCandCacheProj = a.proj
	a.varCandCacheRev = a.projectRev
	return cands
}

// similarBlockCountForUI caches the similar-block count shown in the inspector.
func (a *App) similarBlockCountForUI(r *Routine, blockID string) int {
	if a.proj == nil || r == nil || blockID == "" {
		return 0
	}
	if a.similarCacheProj == a.proj && a.similarCacheRev == a.projectRev &&
		a.similarCacheRoutine == r.ID && a.similarCacheBlock == blockID {
		return a.similarCacheCount
	}
	n := len(SelectSimilarBlockIDs(r, blockID))
	a.similarCacheProj = a.proj
	a.similarCacheRev = a.projectRev
	a.similarCacheRoutine = r.ID
	a.similarCacheBlock = blockID
	a.similarCacheCount = n
	return n
}

// sourcePathsForUI caches the merged and sorted source path list shown in the
// left sidebar.
func (a *App) sourcePathsForUI() []string {
	if a.sourceCachePaths != nil && a.sourceCacheProj == a.proj && a.sourceCacheRev == a.projectRev {
		return a.sourceCachePaths
	}
	paths := a.allSourcePaths()
	a.sourceCachePaths = paths
	a.sourceCacheProj = a.proj
	a.sourceCacheRev = a.projectRev
	return paths
}

type paletteBlockIndex struct {
	def *BlockDef
	hay string
}

type paletteModuleIndex struct {
	spec ModuleSpec
	hay  string
}

type paletteComponentIndex struct {
	spec ComponentSpec
	hay  string
}

type paletteStaticIndex struct {
	blocks     []paletteBlockIndex
	modules    []paletteModuleIndex
	components []paletteComponentIndex
}

type paletteSearchData struct {
	modelResults []*BlockDef
	blocks       []*BlockDef
	modules      []ModuleSpec
	components   []ComponentSpec
}

func (a *App) ensurePaletteIndex() *paletteStaticIndex {
	if a.paletteIndex != nil {
		return a.paletteIndex
	}
	idx := &paletteStaticIndex{}
	for _, def := range blockDefs {
		if def == nil || def.Hidden {
			continue
		}
		hay := strings.ToLower(def.Name + " " + def.Type + " " + def.Category + " " + blockDescription(def))
		idx.blocks = append(idx.blocks, paletteBlockIndex{def: def, hay: hay})
	}
	for _, m := range ListModules() {
		hay := strings.ToLower(m.Name + " " + m.Vendor + " " + m.CategoryName + " " + m.Interface + " " + m.Frequency + " " + m.Summary + " " + m.DriverDir + " " + ModuleSeriesText(m.Category) + " " + strings.Join(m.Aliases, " "))
		idx.modules = append(idx.modules, paletteModuleIndex{spec: m, hay: hay})
	}
	for _, cs := range ListComponents() {
		dc := cs
		hay := strings.ToLower(dc.Name + " " + dc.ID + " " + dc.Group + " " + dc.Interface + " " + dc.Models + " " + dc.Summary)
		idx.components = append(idx.components, paletteComponentIndex{spec: dc, hay: hay})
	}
	a.paletteIndex = idx
	return idx
}

// paletteSearchFor returns cached search results for the palette query. The
// returned slices are read-only and owned by the App.
func (a *App) paletteSearchFor(rawQuery string) *paletteSearchData {
	query := strings.ToLower(strings.TrimSpace(rawQuery))
	if a.paletteSearchCache != nil && a.paletteSearchKey == query && a.paletteSearchRev == a.uiDataRev {
		return a.paletteSearchCache
	}
	idx := a.ensurePaletteIndex()
	data := &paletteSearchData{}
	data.modelResults = SearchModelBlocks(query)
	for _, entry := range idx.blocks {
		if strings.Contains(entry.hay, query) {
			data.blocks = append(data.blocks, entry.def)
		}
	}
	for _, entry := range idx.modules {
		if false {
			continue
		}
		if strings.Contains(entry.hay, query) {
			data.modules = append(data.modules, entry.spec)
		}
	}
	for _, entry := range idx.components {
		if strings.Contains(entry.hay, query) {
			data.components = append(data.components, entry.spec)
		}
	}
	a.paletteSearchKey = query
	a.paletteSearchRev = a.uiDataRev
	a.paletteSearchCache = data
	return data
}
