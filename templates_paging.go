package main

import (
	"fmt"
	"strings"
	"time"
)

func templateLoadingFooterText(count int) string {
	if count <= 0 {
		return "模板目录加载中…"
	}
	return fmt.Sprintf("共 %d 个模板", count)
}

const (
	// templateSearchDebounceDelay batches rapid keystrokes in the template
	// picker so the 321-template list is not rebuilt on every character.
	templateSearchDebounceDelay = 240 * time.Millisecond
	// Template cards are built in small batches: 12 on desktop (6 rows of 2)
	// and 8 on mobile, keeping each frame cheap while browsing hundreds of
	// templates. More cards are appended while scrolling near the bottom or by
	// clicking the "加载更多" button.
	templatePageSizeDesktop         = 12
	templatePageSizeMobile          = 8
	templatePreloadMargin   float32 = 420
)

func templatePageSizeForMobile(mobile bool) int {
	if mobile {
		return templatePageSizeMobile
	}
	return templatePageSizeDesktop
}

func templateVisibleCount(total, shown, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 0
	}
	if shown <= 0 {
		return min(pageSize, total)
	}
	return min(shown, total)
}

func templateNextBatchCount(shown, total, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 0
	}
	if shown <= 0 {
		return min(pageSize, total)
	}
	if shown >= total {
		return total
	}
	return min(shown+pageSize, total)
}

func templateShouldPreloadMore(y, maxY float32) bool {
	return maxY > 0 && y+templatePreloadMargin >= maxY
}

// resetTemplateListPaging rewinds the visible batch and scroll state whenever
// the category or effective search query changes.
func (a *App) resetTemplateListPaging() {
	a.templateShown = 0
	a.templateScroll.Y = 0
	a.templateScroll.MaxY = 0
}

// refreshTemplateFilter applies the current text query and rebuilds only the
// first batch. It is called after the debounce delay, on Enter, or immediately
// in headless unit tests.
func (a *App) refreshTemplateFilter() {
	a.templateQueryPending = false
	a.templateAppliedQuery = strings.TrimSpace(a.templateQuery)
	a.resetTemplateListPaging()
}

// scheduleTemplateFilter debounces template search input. Empty input applies
// immediately so clearing the field feels responsive.
func (a *App) scheduleTemplateFilter() {
	a.templateQueryGen++
	gen := a.templateQueryGen
	a.templateQueryPending = true
	if strings.TrimSpace(a.templateQuery) == "" {
		a.refreshTemplateFilter()
		return
	}
	if a.win == nil {
		a.refreshTemplateFilter()
		return
	}
	time.AfterFunc(templateSearchDebounceDelay, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if gen != a.templateQueryGen || !a.templateOpen {
				return
			}
			a.refreshTemplateFilter()
			a.redraw()
		})
	})
}

// flushTemplateFilter applies the query immediately (Enter / clear button) and
// cancels any pending debounce timer.
func (a *App) flushTemplateFilter() {
	a.templateQueryGen++
	a.refreshTemplateFilter()
	a.redraw()
}

func (a *App) templateFilterBusy() bool {
	return a.templateQueryPending && strings.TrimSpace(a.templateQuery) != strings.TrimSpace(a.templateAppliedQuery)
}

func (a *App) selectTemplateCategory(cat string) {
	a.templateCategory = cat
	a.resetTemplateListPaging()
}
