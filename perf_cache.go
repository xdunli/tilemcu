package main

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
	a.issueCacheProj = nil
	a.issueCache = nil
	a.pinUseCacheProj = nil
	a.pinUseCache = nil
	a.sourceCacheProj = nil
	a.sourceCachePaths = nil
}

// generatedProjectForUI returns the generated preview for the code tab,
// reusing the previous result until the project is edited.
func (a *App) generatedProjectForUI() *GeneratedProject {
	if a.genCache != nil && a.genCacheProj == a.proj && a.genCacheRev == a.projectRev {
		return a.genCache
	}
	gen := GenerateProjectForTarget(a.proj)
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
	issues := ValidateProject(a.proj)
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
	if a.paletteSearchCache != nil && a.paletteSearchKey == query {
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
	a.paletteSearchCache = data
	return data
}
