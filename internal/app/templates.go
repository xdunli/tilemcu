package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
)

// Template categories shown in the left sidebar of the new-project dialog.
const (
	TemplateCategoryAll      = "全部"
	TemplateCategoryBasics   = "基础入门"
	TemplateCategorySensors  = "传感器与显示"
	TemplateCategoryControl  = "控制与执行"
	TemplateCategoryWireless = "通信与无线"
	TemplateCategorySignal   = "信号与测量"
	TemplateCategoryProjects = "综合项目"
	TemplateCategoryExamples = "示例库"
)

// TemplateCategoryOrder is the fixed display order of categories.
var TemplateCategoryOrder = []string{
	TemplateCategoryAll,
	TemplateCategoryBasics,
	TemplateCategorySensors,
	TemplateCategoryControl,
	TemplateCategoryWireless,
	TemplateCategorySignal,
	TemplateCategoryProjects,
	TemplateCategoryExamples,
}

// ProjectTemplate describes a starter project that can be created from the
// native project template dialog. In desktop/native builds the metadata is
// embedded (and initialized by a_templates_meta.go); in browser builds it is
// read on demand from the project_templates lazy chunk alongside the block
// graphs, so none of the 758 template titles/descriptions inflate the wasm.
type ProjectTemplate struct {
	ID          string
	Name        string
	Category    string
	Badge       string
	Chip        string
	Description string
	// ShareCode is the stable six-character code used by template share links.
	// Built-ins derive it from ID; personal templates persist it.
	ShareCode string
	Build     func() *Project
}

// templateCatalogChunkKey is the reserved key in project_templates.json that
// stores the lightweight catalog metadata (id/name/category/badge/chip/desc).
// Regular keys in the same map hold the full project JSON for each template.
const templateCatalogChunkKey = "__catalog__"

// compact metadata fields keep the lazy catalog chunk small; descriptions are
// the bulk of the payload and are gzip-compressed together with the projects.
type templateCatalogRecord struct {
	ID          string `json:"i"`
	Name        string `json:"n"`
	Category    string `json:"c,omitempty"`
	Badge       string `json:"b,omitempty"`
	Chip        string `json:"h,omitempty"`
	Description string `json:"d,omitempty"`
}

var (
	lazyTemplateCatalogMu    sync.Mutex
	lazyTemplateCatalogRaw   string
	lazyTemplateCatalogCache []ProjectTemplate
)

// TemplateCategoryOf returns the category used for grouping/filtering.
func TemplateCategoryOf(t ProjectTemplate) string {
	if strings.TrimSpace(t.Category) != "" {
		return t.Category
	}
	return TemplateCategoryBasics
}

func encodeTemplateCatalogJSON() (string, error) {
	records := make([]templateCatalogRecord, 0, len(presetProjectTemplateMeta))
	for _, t := range presetProjectTemplateMeta {
		records = append(records, templateCatalogRecord{
			ID:          t.ID,
			Name:        t.Name,
			Category:    t.Category,
			Badge:       t.Badge,
			Chip:        t.Chip,
			Description: t.Description,
		})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(records); err != nil {
		return "", err
	}
	return strings.TrimSpace(buf.String()), nil
}

func parseTemplateCatalogJSON(raw string) ([]ProjectTemplate, error) {
	var records []templateCatalogRecord
	if err := json.Unmarshal([]byte(raw), &records); err != nil {
		return nil, err
	}
	out := make([]ProjectTemplate, 0, len(records))
	for _, r := range records {
		id := strings.TrimSpace(r.ID)
		if id == "" {
			continue
		}
		out = append(out, ProjectTemplate{
			ID:          id,
			Name:        r.Name,
			Category:    r.Category,
			Badge:       r.Badge,
			Chip:        r.Chip,
			Description: r.Description,
			Build:       presetJSONBuilder(id),
		})
	}
	return out, nil
}

// lazyTemplateCatalog parses the template metadata embedded in the
// project_templates chunk. Browser builds only call this after the chunk is
// loaded; before that lazyChunkString returns "" and callers see an empty list.
func lazyTemplateCatalog() []ProjectTemplate {
	raw := lazyChunkString(lazyAssetKindProjectTemplates, templateCatalogChunkKey)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	lazyTemplateCatalogMu.Lock()
	defer lazyTemplateCatalogMu.Unlock()
	if lazyTemplateCatalogRaw == raw && len(lazyTemplateCatalogCache) > 0 {
		return lazyTemplateCatalogCache
	}
	entries, err := parseTemplateCatalogJSON(raw)
	if err != nil || len(entries) == 0 {
		return nil
	}
	lazyTemplateCatalogRaw = raw
	lazyTemplateCatalogCache = entries
	return lazyTemplateCatalogCache
}

// templateCatalogAvailable reports whether template metadata can be read right
// now (always true in native builds; in the browser it becomes true once the
// project_templates chunk has been loaded).
func templateCatalogAvailable() bool {
	if len(presetProjectTemplateMeta) > 0 {
		return true
	}
	return len(lazyTemplateCatalog()) > 0
}

// Built-in template metadata never changes once loaded (the browser lazy chunk
// replaces the source slice once). Cache the fully prepared copy so opening or
// scrolling the template picker does not re-run share-code indexing for all
// 800+ templates on every frame. Callers still receive their own slice copy.
var (
	builtinTemplatesCacheMu  sync.RWMutex
	builtinTemplatesCacheSrc []ProjectTemplate
	builtinTemplatesCacheOut []ProjectTemplate
)

func builtinTemplateCount() int {
	if len(presetProjectTemplateMeta) > 0 {
		return len(presetProjectTemplateMeta)
	}
	return len(lazyTemplateCatalog())
}

// ListProjectTemplates returns the built-in starter templates. In native builds
// metadata is embedded; in browser builds it comes from the project_templates
// lazy chunk and is empty until that chunk loads.
func ListProjectTemplates() []ProjectTemplate {
	src := presetProjectTemplateMeta
	if len(src) == 0 {
		src = lazyTemplateCatalog()
	}
	if len(src) == 0 {
		return nil
	}
	builtinTemplatesCacheMu.RLock()
	sameSrc := len(builtinTemplatesCacheSrc) == len(src) &&
		&builtinTemplatesCacheSrc[0] == &src[0]
	cached := builtinTemplatesCacheOut
	builtinTemplatesCacheMu.RUnlock()
	if !sameSrc || len(cached) != len(src) {
		builtinTemplatesCacheMu.Lock()
		if len(builtinTemplatesCacheSrc) != len(src) || &builtinTemplatesCacheSrc[0] != &src[0] || len(builtinTemplatesCacheOut) != len(src) {
			out := make([]ProjectTemplate, len(src))
			copy(out, src)
			applyBuiltinTemplateShareCodes(out)
			builtinTemplatesCacheSrc = src
			builtinTemplatesCacheOut = out
		}
		cached = builtinTemplatesCacheOut
		builtinTemplatesCacheMu.Unlock()
	}
	out := make([]ProjectTemplate, len(cached))
	copy(out, cached)
	return out
}

// TemplatesByCategory filters templates by category. Empty or "全部" returns all.
func TemplatesByCategory(templates []ProjectTemplate, category string) []ProjectTemplate {
	if category == "" || category == TemplateCategoryAll {
		out := make([]ProjectTemplate, len(templates))
		copy(out, templates)
		return out
	}
	out := make([]ProjectTemplate, 0, len(templates))
	for _, t := range templates {
		if TemplateCategoryOf(t) == category {
			out = append(out, t)
		}
	}
	return out
}

func presetJSONBuilder(id string) func() *Project {
	return func() *Project { return buildPresetTemplateProject(id) }
}

func buildPresetTemplateProject(id string) *Project {
	raw := lazyChunkString(lazyAssetKindProjectTemplates, id)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	p, err := projectFromJSON(raw)
	if err != nil || p == nil {
		return nil
	}
	// Keep every built-in template laid out with the current auto-layout pass,
	// including all subroutines, even if an older snapshot was saved before the
	// layout algorithm improved.
	p.AutoLayoutAll()
	// Template snapshots were saved with old defaults (-O0 / -Os), which make
	// STM32F103C8T6 Keil builds overflow 64 KB flash. New projects created from
	// templates should use the chip's size-optimized default (-Oz on <=64 KB).
	defOpt := DefaultProjectSettings(p.Chip).OptLevel
	upgrade := p.Settings.OptLevel == "" || p.Settings.OptLevel == "-O0"
	if chip := ChipByName(p.Chip); chip != nil && chip.FlashKB > 0 && chip.FlashKB <= 64 {
		upgrade = true
	}
	if upgrade {
		p.Settings.OptLevel = defOpt
	}
	return p
}

type templateHayEntry struct {
	name  string
	desc  string
	badge string
	chip  string
	share string
	cat   string
	hay   string
}

var (
	templateHayMu    sync.RWMutex
	templateHayCache = map[string]templateHayEntry{}
)

func templateSearchHaystack(t ProjectTemplate) string {
	if t.ID != "" {
		templateHayMu.RLock()
		e, ok := templateHayCache[t.ID]
		templateHayMu.RUnlock()
		cat := TemplateCategoryOf(t)
		if ok && e.name == t.Name && e.desc == t.Description && e.badge == t.Badge &&
			e.chip == t.Chip && e.share == t.ShareCode && e.cat == cat {
			return e.hay
		}
	}
	cat := TemplateCategoryOf(t)
	hay := strings.ToLower(t.Name + " " + t.Description + " " + t.Badge + " " + t.Chip + " " + t.ID + " " + t.ShareCode + " " + cat)
	if t.ID != "" {
		templateHayMu.Lock()
		templateHayCache[t.ID] = templateHayEntry{name: t.Name, desc: t.Description, badge: t.Badge, chip: t.Chip, share: t.ShareCode, cat: cat, hay: hay}
		templateHayMu.Unlock()
	}
	return hay
}

// filterTemplatesByQuery filters templates by a case-insensitive keyword across
// name, description, badge, chip, category and ID. Empty query returns the
// original slice unchanged.
func filterTemplatesByQuery(templates []ProjectTemplate, query string) []ProjectTemplate {
	tokens := searchQueryTokens(query)
	if len(tokens) == 0 {
		return templates
	}
	out := make([]ProjectTemplate, 0, 32)
	for _, t := range templates {
		if searchTokensMatchText(templateSearchHaystack(t), tokens) {
			out = append(out, t)
		}
	}
	return out
}

// TemplateByID looks up a built-in template.
func TemplateByID(id string) *ProjectTemplate {
	all := ListProjectTemplates()
	for i := range all {
		if strings.EqualFold(all[i].ID, id) {
			t := all[i]
			return &t
		}
	}
	return nil
}
