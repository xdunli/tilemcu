package main

import (
	"fmt"
	"sort"
)

// alignSelectedBlocks moves the current multi-selection into a common edge or
// center line. Modes: left, right, top, bottom, hcenter, vcenter.
func (a *App) alignSelectedBlocks(mode string) bool {
	r := a.currentRoutine()
	ids := a.selectedBlockIDsInOrder()
	if r == nil || len(ids) < 2 {
		a.status = "先框选至少两个代码块，再执行对齐"
		return false
	}
	blocks := make([]*Block, 0, len(ids))
	for _, id := range ids {
		if b := r.BlockByID(id); b != nil {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) < 2 {
		return false
	}
	minX, minY := float32(0), float32(0)
	maxX, maxY := float32(0), float32(0)
	for i, b := range blocks {
		w, h := blockSize(b)
		if i == 0 {
			minX, minY = b.X, b.Y
			maxX, maxY = b.X+w, b.Y+h
			continue
		}
		if b.X < minX {
			minX = b.X
		}
		if b.Y < minY {
			minY = b.Y
		}
		if b.X+w > maxX {
			maxX = b.X + w
		}
		if b.Y+h > maxY {
			maxY = b.Y + h
		}
	}
	type pos struct{ x, y float32 }
	next := make([]pos, len(blocks))
	changed := false
	for i, b := range blocks {
		w, h := blockSize(b)
		x, y := b.X, b.Y
		switch mode {
		case "left":
			x = minX
		case "right":
			x = maxX - w
		case "top":
			y = minY
		case "bottom":
			y = maxY - h
		case "hcenter":
			x = (minX+maxX)/2 - w/2
		case "vcenter":
			y = (minY+maxY)/2 - h/2
		default:
			a.status = "未知的对齐方式"
			return false
		}
		x = clampBlockCoord(x)
		y = clampBlockCoord(y)
		if x != b.X || y != b.Y {
			changed = true
		}
		next[i] = pos{x, y}
	}
	if !changed {
		a.status = "所选代码块已经对齐"
		return false
	}
	a.pushUndo()
	for i, b := range blocks {
		b.X, b.Y = next[i].x, next[i].y
	}
	a.editSessionActive = false
	a.status = fmt.Sprintf("已将 %d 个代码块%s", len(blocks), alignModeLabel(mode))
	return true
}

func alignModeLabel(mode string) string {
	switch mode {
	case "left":
		return "左对齐"
	case "right":
		return "右对齐"
	case "top":
		return "顶部对齐"
	case "bottom":
		return "底部对齐"
	case "hcenter":
		return "水平居中"
	case "vcenter":
		return "垂直居中"
	}
	return "对齐"
}

// distributeSelectedBlocks keeps the two outermost blocks fixed and evenly
// spaces the rest along the chosen axis. Equal gaps are used, so differently
// sized or rotated cards do not touch.
func (a *App) distributeSelectedBlocks(horizontal bool) bool {
	r := a.currentRoutine()
	ids := a.selectedBlockIDsInOrder()
	if r == nil || len(ids) < 3 {
		a.status = "先框选至少三个代码块，再执行等距分布"
		return false
	}
	blocks := make([]*Block, 0, len(ids))
	for _, id := range ids {
		if b := r.BlockByID(id); b != nil {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) < 3 {
		return false
	}
	sort.SliceStable(blocks, func(i, j int) bool {
		if horizontal {
			ci, _ := blockCenter(blocks[i])
			cj, _ := blockCenter(blocks[j])
			return ci < cj
		}
		_, ci := blockCenter(blocks[i])
		_, cj := blockCenter(blocks[j])
		return ci < cj
	})
	type pos struct{ x, y float32 }
	next := make([]pos, len(blocks))
	for i, b := range blocks {
		next[i] = pos{b.X, b.Y}
	}
	if horizontal {
		minEdge, maxEdge, totalBlock := float32(0), float32(0), float32(0)
		for i, b := range blocks {
			w, _ := blockSize(b)
			if i == 0 || b.X < minEdge {
				minEdge = b.X
			}
			if i == 0 || b.X+w > maxEdge {
				maxEdge = b.X + w
			}
			totalBlock += w
		}
		gap := (maxEdge - minEdge - totalBlock) / float32(len(blocks)-1)
		cursor := minEdge
		for i, b := range blocks {
			w, _ := blockSize(b)
			next[i].x = clampBlockCoord(cursor)
			cursor += w + gap
		}
	} else {
		minEdge, maxEdge, totalBlock := float32(0), float32(0), float32(0)
		for i, b := range blocks {
			_, h := blockSize(b)
			if i == 0 || b.Y < minEdge {
				minEdge = b.Y
			}
			if i == 0 || b.Y+h > maxEdge {
				maxEdge = b.Y + h
			}
			totalBlock += h
		}
		gap := (maxEdge - minEdge - totalBlock) / float32(len(blocks)-1)
		cursor := minEdge
		for i, b := range blocks {
			_, h := blockSize(b)
			next[i].y = clampBlockCoord(cursor)
			cursor += h + gap
		}
	}
	changed := false
	for i, b := range blocks {
		if next[i].x != b.X || next[i].y != b.Y {
			changed = true
			break
		}
	}
	if !changed {
		axis := "水平"
		if !horizontal {
			axis = "垂直"
		}
		a.status = "所选代码块已经" + axis + "等距"
		return false
	}
	a.pushUndo()
	for i, b := range blocks {
		b.X, b.Y = next[i].x, next[i].y
	}
	a.editSessionActive = false
	if horizontal {
		a.status = fmt.Sprintf("已将 %d 个代码块水平等距分布", len(blocks))
	} else {
		a.status = fmt.Sprintf("已将 %d 个代码块垂直等距分布", len(blocks))
	}
	return true
}
