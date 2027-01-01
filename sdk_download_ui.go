package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	sdkDownloadStateDownloading = "downloading"
	sdkDownloadStateDone        = "done"
	sdkDownloadStateError       = "error"
)

// sdkDownloadTask is one background chip support-pack download surfaced in
// the bottom-right corner. It is mutated under App.sdkDownloadMu because
// progress callbacks arrive from the download goroutine.
type sdkDownloadTask struct {
	ID       string
	PackName string
	Detail   string
	State    string
	Err      string
	Loaded   int64
	Total    int64
	Started  time.Time
	Finished time.Time
}

func sdkDownloadMB(n int64) string {
	return fmt.Sprintf("%.1f", float64(n)/(1<<20))
}

// sdkDownloadBegin registers a new background download task (or revives an
// existing one for the same pack id) and requests a repaint.
func (a *App) sdkDownloadBegin(pack *SDKPack) string {
	if a == nil || pack == nil {
		return ""
	}
	id := strings.TrimSpace(pack.ID)
	if id == "" {
		return ""
	}
	name := strings.TrimSpace(pack.Name)
	if name == "" {
		name = id
	}
	a.sdkDownloadMu.Lock()
	if a.sdkDownloads == nil {
		a.sdkDownloads = map[string]*sdkDownloadTask{}
	}
	if old := a.sdkDownloads[id]; old != nil && old.State == sdkDownloadStateDownloading {
		a.sdkDownloadMu.Unlock()
		return id
	}
	a.sdkDownloads[id] = &sdkDownloadTask{
		ID:       id,
		PackName: name,
		State:    sdkDownloadStateDownloading,
		Started:  time.Now(),
	}
	a.sdkDownloadMu.Unlock()
	a.redraw()
	return id
}

func (a *App) sdkDownloadProgress(id string, loaded, total int64, detail string) {
	if a == nil || id == "" {
		return
	}
	changed := false
	a.sdkDownloadMu.Lock()
	if t := a.sdkDownloads[id]; t != nil && t.State == sdkDownloadStateDownloading {
		if t.Loaded != loaded || t.Total != total || t.Detail != detail {
			t.Loaded, t.Total, t.Detail = loaded, total, detail
			changed = true
		}
	}
	a.sdkDownloadMu.Unlock()
	if changed {
		a.redraw()
	}
}

func (a *App) sdkDownloadFinish(id string, err error) {
	if a == nil || id == "" {
		return
	}
	now := time.Now()
	a.sdkDownloadMu.Lock()
	t := a.sdkDownloads[id]
	if t == nil {
		a.sdkDownloadMu.Unlock()
		return
	}
	if err != nil {
		t.State = sdkDownloadStateError
		t.Err = err.Error()
	} else {
		t.State = sdkDownloadStateDone
		t.Err = ""
	}
	t.Finished = now
	a.sdkDownloadMu.Unlock()

	if err == nil {
		// Leave the success card visible briefly so the result is noticeable,
		// then remove it automatically (errors stay until dismissed).
		time.AfterFunc(4*time.Second, func() {
			a.sdkDownloadMu.Lock()
			if cur := a.sdkDownloads[id]; cur != nil && cur.State == sdkDownloadStateDone && cur.Finished.Equal(now) {
				delete(a.sdkDownloads, id)
			}
			a.sdkDownloadMu.Unlock()
			a.redraw()
		})
	}
	a.redraw()
}

func (a *App) sdkDownloadDismiss(id string) {
	if a == nil || id == "" {
		return
	}
	a.sdkDownloadMu.Lock()
	if t := a.sdkDownloads[id]; t != nil && t.State != sdkDownloadStateDownloading {
		delete(a.sdkDownloads, id)
	}
	a.sdkDownloadMu.Unlock()
	a.redraw()
}

func (a *App) sdkDownloadSnapshot() []sdkDownloadTask {
	if a == nil {
		return nil
	}
	a.sdkDownloadMu.Lock()
	if len(a.sdkDownloads) == 0 {
		a.sdkDownloadMu.Unlock()
		return nil
	}
	out := make([]sdkDownloadTask, 0, len(a.sdkDownloads))
	for _, t := range a.sdkDownloads {
		if t != nil {
			out = append(out, *t)
		}
	}
	a.sdkDownloadMu.Unlock()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })
	return out
}

// sdkDownloadCorner renders active/recent SDK downloads as a floating card in
// the bottom-right corner. Downloads continue in the background, so switching
// chips never waits for the network and the editor stays interactive.
func (a *App) sdkDownloadCorner(c *ui.Context, p palette) {
	tasks := a.sdkDownloadSnapshot()
	if len(tasks) == 0 {
		return
	}
	const cardW float32 = 318
	innerW := cardW - 24
	ui.Column(c).Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).Right(18).Bottom(82).Width(cardW).Gap(8).Children(func() {
		for _, task := range tasks {
			task := task
			accent := p.Accent
			icon := "file-download-line"
			title := "正在下载芯片支持包"
			switch task.State {
			case sdkDownloadStateDone:
				accent = p.Success
				icon = "check-line"
				title = "芯片支持包已就绪"
			case sdkDownloadStateError:
				accent = p.Danger
				icon = "error-warning-line"
				title = "芯片支持包下载失败"
			}
			ui.Column(c).FillWidth().Padding(10, 12).Gap(6).Radius(12).
				Background(p.Surface).Border(1, p.BorderStrong).
				Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.30)).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, remixIcon(icon)).FontSize(17).TextColor(accent).Shrink(0)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						textT(c, title).FontSize(11.6).Bold().TextColor(p.Text).SingleLine()
						textT(c, fitRunes(task.PackName, 34)).FontSize(10.2).TextColor(p.Text3).SingleLine().
							Tooltip(task.PackName)
					})
					if task.State != sdkDownloadStateDownloading {
						closeBtn := ui.ButtonBase(c).Width(22).Height(22).Radius(6).
							AlignItems(ui.Center).Justify(ui.Center).Background(p.Surface2).
							Cursor(ui.CursorPointer).Tooltip(T("关闭下载提示"))
						if closeBtn.Hovered() {
							closeBtn = closeBtn.Background(p.Hover)
						}
						if closeBtn.Clicked() {
							a.sdkDownloadDismiss(task.ID)
						}
						closeBtn.Children(func() {
							ui.Icon(c, remixIcon("close-line")).FontSize(12).TextColor(p.Text3)
						})
					}
				})
				if task.State == sdkDownloadStateDownloading {
					frac := float32(0)
					if task.Total > 0 {
						frac = float32(task.Loaded) / float32(task.Total)
						if frac < 0 {
							frac = 0
						}
						if frac > 1 {
							frac = 1
						}
					}
					barW := innerW * frac
					if task.Loaded > 0 && barW < 2 {
						barW = 2
					}
					ui.Box(c).FillWidth().Height(5).Radius(3).Background(p.Surface3).Children(func() {
						if barW > 0 {
							ui.Box(c).Width(barW).Height(5).Radius(3).Background(p.Accent)
						}
					})
					line := "已下载 " + sdkDownloadMB(task.Loaded) + " MB"
					if task.Total > 0 {
						pct := int(float64(task.Loaded) * 100 / float64(task.Total))
						if pct > 100 {
							pct = 100
						}
						line = fmt.Sprintf("%s / %s MB · %d%%", sdkDownloadMB(task.Loaded), sdkDownloadMB(task.Total), pct)
					}
					if task.Detail != "" {
						line += " · " + task.Detail
					}
					textT(c, line).FontSize(9.8).TextColor(p.Text3).SingleLine().Tooltip(line)
				} else if task.State == sdkDownloadStateError {
					textT(c, fitRunes(task.Err, 80)).FontSize(9.8).TextColor(p.Danger).Wrap()
				} else {
					textT(c, "已缓存到本机，可在芯片列表直接使用").FontSize(9.8).TextColor(p.Text3).SingleLine()
				}
			})
		}
	})
}
