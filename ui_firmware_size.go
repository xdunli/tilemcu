package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// firmwareSizeUsageRow renders one labelled usage bar (Flash or RAM) with
// absolute sizes, percentage and remaining capacity.
func firmwareSizeUsageRow(c *ui.Context, p palette, label string, used, total int64, pct float64, showBar bool) ui.Element {
	col := p.Accent
	if sev := firmwareSizeSeverity(pct); sev == "warn" {
		col = p.Warn
	} else if sev == "danger" || sev == "over" {
		col = p.Danger
	}
	return ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		textT(c, label).FontSize(11).Bold().TextColor(p.Text2).Width(44).SingleLine()
		if showBar && total > 0 {
			const barW float32 = 160
			filled := float32(math.Max(0, math.Min(100, pct))) / 100 * barW
			ui.Box(c).Width(barW).Height(6).Radius(3).Background(p.Surface3).Shrink(0).Children(func() {
				if filled > 0 {
					ui.Box(c).Width(filled).Height(6).Radius(3).Background(col)
				}
			})
		}
		value := firmwareSizeBytes(used)
		if total > 0 {
			value += fmt.Sprintf(" / %s（%.1f%%）", firmwareSizeBytes(total), pct)
			if used <= total {
				value += fmt.Sprintf(" · 剩余 %s", firmwareSizeBytes(total-used))
			} else {
				value += fmt.Sprintf(" · 超出 %s", firmwareSizeBytes(used-total))
			}
		}
		textT(c, value).Font(monoFont).FontSize(10.6).TextColor(p.Text).Grow(1).SingleLine()
	})
}

// firmwareSizeCard is shown in the compile dialog after a successful build so
// developers immediately see whether the firmware still fits the MCU.
func (a *App) firmwareSizeCard(c *ui.Context, p palette, r *FirmwareSizeReport) {
	if !r.HasUsage() {
		return
	}
	sev := "ok"
	sevLabel := "空间充足"
	sevCol, sevBg := p.Success, p.SuccessSoft
	if r.FlashTotal > 0 || r.RAMTotal > 0 {
		maxPct := math.Max(r.FlashPercent, r.RAMPercent)
		sev = firmwareSizeSeverity(maxPct)
	}
	switch sev {
	case "warn":
		sevLabel, sevCol, sevBg = "占用偏高", p.Warn, p.WarnSoft
	case "danger":
		sevLabel, sevCol, sevBg = "接近上限", p.Danger, p.DangerSoft
	case "over":
		sevLabel, sevCol, sevBg = "超出容量", p.Danger, p.DangerSoft
	}
	ui.Column(c).FillWidth().Padding(12, 14).Gap(8).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("dashboard-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			title := "固件资源占用"
			if strings.TrimSpace(r.ChipName) != "" {
				title += " · " + r.ChipName
			}
			textT(c, title).FontSize(11.5).Bold().TextColor(p.Text2).Grow(1).SingleLine()
			if r.FlashTotal > 0 || r.RAMTotal > 0 {
				badge(c, p, sevLabel, sevCol, sevBg)
			}
			cp := iconButtonSmall(c, "file-copy-line", "复制报告", "复制固件 Flash / RAM 占用报告")
			if cp.Clicked() {
				a.copyTextValue("固件资源占用", FormatFirmwareSizeReport(r))
			}
		})
		firmwareSizeUsageRow(c, p, "Flash", r.FlashUsed, r.FlashTotal, r.FlashPercent, true)
		if r.HasRAM() {
			firmwareSizeUsageRow(c, p, "RAM", r.RAMUsed, r.RAMTotal, r.RAMPercent, true)
		} else {
			textT(c, "RAM：无 ELF 段信息，未统计（仅按 BIN 估算 Flash）").FontSize(10.4).TextColor(p.Text3).SingleLine()
		}
		if len(r.Sections) > 0 {
			var parts []string
			limit := len(r.Sections)
			if limit > 4 {
				limit = 4
			}
			for _, s := range r.Sections[:limit] {
				tag := "Flash"
				if s.RAM && !s.Flash {
					tag = "RAM"
				} else if s.RAM && s.Flash {
					tag = "Flash+RAM"
				}
				parts = append(parts, fmt.Sprintf("%s %s [%s]", s.Name, firmwareSizeBytes(s.Bytes), tag))
			}
			textT(c, "主要占用："+strings.Join(parts, " · ")).FontSize(10).TextColor(p.Text3).Wrap().Selectable()
		}
		for _, w := range r.Warnings {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
				textT(c, w).FontSize(10.5).TextColor(p.Danger).Grow(1).Wrap()
			})
		}
		if strings.TrimSpace(r.Note) != "" {
			textT(c, r.Note).FontSize(10).TextColor(p.Text3).Wrap()
		}
	})
}
