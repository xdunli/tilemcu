package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) openHardwareReviewTab(tab int) {
	if a == nil || a.proj == nil {
		return
	}
	if tab < 0 || tab > 1 {
		tab = 0
	}
	a.hardwareReviewOpen = true
	a.hardwareReviewTab = tab
	a.hardwareReviewReport = BuildHardwareReview(a.proj, DefaultHardwareReviewOptions())
	a.hardwareECOPlan = nil
	a.hardwareECOError = ""
	a.hardwareReviewNotice = ""
	a.hardwareECOTarget = ""
	a.hardwareECOSuggestions = SuggestHardwareECOTargets(a.proj)
	a.redraw()
}

func (a *App) openHardwareReview() {
	a.openHardwareReviewTab(0)
}

func (a *App) openHardwareECO() {
	a.openHardwareReviewTab(1)
}

func (a *App) hardwareReviewRescan() {
	if a == nil || a.proj == nil {
		return
	}
	a.hardwareReviewReport = BuildHardwareReview(a.proj, DefaultHardwareReviewOptions())
	a.hardwareReviewNotice = "已重新扫描当前工程"
	a.status = a.hardwareReviewNotice
	a.redraw()
}

func (a *App) hardwareReviewApplyFixes() {
	if a == nil || a.proj == nil || a.hardwareReviewReport == nil {
		return
	}
	if a.hardwareReviewReport.Summary.AutoFixable == 0 {
		a.hardwareReviewNotice = "当前没有可安全自动修复的项目，请按建议手动处理"
		return
	}
	a.pushUndoWithHistory("硬件安全审查自动修复")
	res := ApplyHardwareReviewFixes(a.proj)
	a.hardwareReviewReport = res.Report
	if res.Changed {
		a.symDirty = true
		a.editSessionActive = false
		a.projectDirty = true
		a.invalidateProjectCaches()
		a.refreshBlockBuffersKeepLabel()
		msg := fmt.Sprintf("已自动修复 %d 项并完成二次复核，可 Ctrl+Z 撤销", res.AppliedN)
		if res.Report.Summary.Errors > 0 {
			msg += fmt.Sprintf("；仍有 %d 个错误需手动处理", res.Report.Summary.Errors)
		}
		a.hardwareReviewNotice = msg
		a.status = msg
		a.toast(msg)
	} else {
		a.hardwareReviewNotice = "没有可应用的自动修复项"
	}
	a.redraw()
}

func (a *App) hardwareReviewRunECO() {
	if a == nil || a.proj == nil {
		return
	}
	target := strings.TrimSpace(a.hardwareECOTarget)
	a.hardwareECOError = ""
	a.hardwareECOPlan = nil
	if target == "" {
		a.hardwareECOError = "请先输入目标芯片型号，或点击下方推荐芯片"
		return
	}
	plan, _, err := PlanHardwareECO(a.proj, target)
	if err != nil {
		a.hardwareECOError = err.Error()
		return
	}
	a.hardwareECOTarget = plan.TargetChip
	a.hardwareECOPlan = plan
	a.redraw()
}

func (a *App) hardwareReviewApplyECO() {
	if a == nil || a.proj == nil || a.hardwareECOPlan == nil || !a.hardwareECOPlan.Compatible {
		return
	}
	target := a.hardwareECOTarget
	// Re-plan against the live project right before mutating to avoid applying
	// a stale preview if the user edited the graph after previewing.
	check, _, err := PlanHardwareECO(a.proj, target)
	if err != nil {
		a.hardwareECOError = err.Error()
		return
	}
	if !check.Compatible {
		a.hardwareECOPlan = check
		a.hardwareECOError = "工程已发生变化，当前改版预检未通过，请查看警告"
		return
	}
	a.pushUndoWithHistory("应用硬件改版为 " + check.TargetChip)
	plan, err := ApplyHardwareECO(a.proj, target)
	if err != nil {
		a.hardwareECOError = err.Error()
		return
	}
	a.hardwareECOPlan = plan
	a.hardwareECOError = ""
	a.hardwareReviewReport = BuildHardwareReview(a.proj, DefaultHardwareReviewOptions())
	a.symDirty = true
	a.editSessionActive = false
	a.projectDirty = true
	a.invalidateProjectCaches()
	a.refreshBlockBuffersKeepLabel()
	a.hardwareReviewNotice = fmt.Sprintf("已应用改版 %s → %s；校验错误 %d → %d，安全评分 %d → %d，可 Ctrl+Z 撤销",
		plan.SourceChip, plan.TargetChip, plan.BeforeErrors, plan.AfterErrors, plan.BeforeScore, plan.AfterScore)
	a.status = a.hardwareReviewNotice
	a.toast(a.hardwareReviewNotice)
	a.redraw()
}

func (a *App) hardwareReviewLocate(loc HardwareReviewLocation) {
	if a == nil || a.proj == nil || loc.RoutineID == "" || loc.BlockID == "" {
		return
	}
	r := a.proj.RoutineByID(loc.RoutineID)
	if r == nil {
		return
	}
	b := r.BlockByID(loc.BlockID)
	if b == nil {
		a.toast("对应积木已不存在，请重新扫描")
		return
	}
	a.curRoutineID = r.ID
	a.selectedBlockID = b.ID
	a.selectedBlockIDs = map[string]bool{b.ID: true}
	a.selectedEdgeID = ""
	a.selectedEdgeIDs = map[string]bool{}
	a.paramBufs = map[string]*string{}
	a.centerTab = 0
	a.hardwareReviewOpen = false
	a.pendingFit = false
	if a.zoom < 0.75 {
		a.zoom = 0.9
	}
	if a.canvasW > 0 && a.canvasH > 0 {
		cx, cy := blockCenter(b)
		a.panX = a.canvasW/2 - cx*a.zoom
		a.panY = a.canvasH/2 - cy*a.zoom
	}
	a.status = fmt.Sprintf("已定位到「%s」（%s）", loc.BlockLabel, r.Name)
	a.redraw()
}

func (a *App) hardwareReviewSendToAI() {
	if a == nil || a.hardwareReviewReport == nil {
		return
	}
	prompt := HardwareReviewAIPrompt(a.hardwareReviewReport)
	a.hardwareReviewOpen = false
	a.openAIPane()
	a.aiChatSend(prompt)
	a.redraw()
}

func (a *App) hardwareReviewDialog(c *ui.Context, p palette) {
	if !a.hardwareReviewOpen || a.proj == nil {
		return
	}
	dialogBase(c, &a.hardwareReviewOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			if c.Shortcut(0, ui.KeyEscape) {
				a.hardwareReviewOpen = false
				a.redraw()
			}
			dialogHeader(c, p, "shield-check-line", "AI 硬件安全审查 · 工程改版",
				"跨引脚/外设/电平/供电约束的确定性审查，换型前生成可撤销的 ECO 预检",
				func() { a.hardwareReviewOpen = false })
			ui.Row(c).FillWidth().Padding(0, 20, 0, 20).Gap(6).AlignItems(ui.Center).Children(func() {
				a.hardwareReviewTabButton(c, p, 0, "shield-check-line", "安全审查", "跨手册电气安全裕量与引脚/外设冲突扫描")
				a.hardwareReviewTabButton(c, p, 1, "swap-box-line", "改版换型", "主控换型、引脚重映射与外设实例联动 ECO")
				ui.Box(c).Grow(1)
				badge(c, p, "离线确定性引擎", p.Accent, p.AccentSoft)
			})
			if a.hardwareReviewTab == 0 {
				a.hardwareReviewBody(c, p)
			} else {
				a.hardwareReviewECOBody(c, p)
			}
		})
	})
}

func (a *App) hardwareReviewTabButton(c *ui.Context, p palette, tab int, icon, title, tip string) {
	active := a.hardwareReviewTab == tab
	bg := p.Surface2
	fg := p.Text2
	if active {
		bg = p.AccentSoft
		fg = p.Accent
	}
	btn := buttonT(c, "").Gap(6).Padding(8, 13).Radius(8).FontSize(12.3).Background(bg).TextColor(fg).Cursor(ui.CursorPointer).Tooltip(tip)
	if btn.Clicked() {
		a.hardwareReviewTab = tab
		if tab == 1 && len(a.hardwareECOSuggestions) == 0 {
			a.hardwareECOSuggestions = SuggestHardwareECOTargets(a.proj)
		}
		a.hardwareReviewNotice = ""
		a.redraw()
	}
	btn.Children(func() {
		ui.Icon(c, remixIcon(icon)).FontSize(13.5).TextColor(fg).Shrink(0)
		textT(c, title).FontSize(12.3).Bold().TextColor(fg).SingleLine()
	})
}

func (a *App) hardwareReviewBody(c *ui.Context, p palette) {
	report := a.hardwareReviewReport
	if report == nil {
		a.hardwareReviewReport = BuildHardwareReview(a.proj, DefaultHardwareReviewOptions())
		report = a.hardwareReviewReport
	}
	ui.Column(c).Grow(1).FillWidth().Padding(4, 20, 8, 20).Gap(9).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			gradeColor := p.Accent
			gradeSoft := p.AccentSoft
			switch report.Summary.Grade {
			case "C":
				gradeColor, gradeSoft = p.Warn, p.WarnSoft
			case "D":
				gradeColor, gradeSoft = p.Danger, p.DangerSoft
			}
			ui.Column(c).Width(96).Padding(10, 8).Gap(1).Radius(10).Background(gradeSoft).Border(1, alphaColor(gradeColor, 0.4)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", report.Summary.Score)).FontSize(25).Bold().TextColor(gradeColor).SingleLine()
				ui.Text(c, "安全评分 · "+report.Summary.Grade+" 级").FontSize(10.3).TextColor(gradeColor).SingleLine()
			})
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					iconBadge(c, "error-warning-line", fmt.Sprintf("错误 %d", report.Summary.Errors), p.Danger, p.DangerSoft)
					iconBadge(c, "alert-line", fmt.Sprintf("警告 %d", report.Summary.Warnings), p.Warn, p.WarnSoft)
					iconBadge(c, "information-line", fmt.Sprintf("提示 %d", report.Summary.Infos), p.Accent, p.AccentSoft)
					if report.Summary.AutoFixable > 0 {
						iconBadge(c, "magic-line", fmt.Sprintf("可自动修复 %d", report.Summary.AutoFixable), p.Accent, p.AccentSoft)
					}
				})
				ui.Text(c, fmt.Sprintf("主控 %s · 占用 %d 处引脚 / %d 个物理引脚 · I2C %d 个 · SPI %d 个 · 估算电流 %.0fmA / 预算 %.0fmA",
					report.Chip, report.Metrics.PinUses, report.Metrics.UsedPins, report.Metrics.I2CDevices, report.Metrics.SPIDevices,
					report.Metrics.EstimatedCurrentMA, report.Metrics.SupplyBudgetMA)).
					FontSize(10.8).TextColor(p.Text2).Wrap()
				ui.Text(c, fmt.Sprintf("检查项通过 %d/%d · 发现 %d 条（按严重度排序）", report.Summary.ChecksPassed, report.Summary.ChecksTotal, len(report.Findings))).
					FontSize(10.4).TextColor(p.Text3).SingleLine()
			})
			ui.Column(c).Gap(6).AlignItems(ui.End).Children(func() {
				rescan := iconButton(c, "refresh-line", "重新扫描", "按当前工程重新运行全部安全审查规则")
				if rescan.Clicked() {
					a.hardwareReviewRescan()
				}
				if report.Summary.AutoFixable > 0 {
					fixBtn := primaryIconButton(c, "magic-line", fmt.Sprintf("修复可自动处理项 (%d)", report.Summary.AutoFixable), "自动迁移系统/冲突引脚并立即复核")
					if fixBtn.Clicked() {
						a.hardwareReviewApplyFixes()
					}
				}
			})
		})
		if a.hardwareReviewNotice != "" {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Padding(6, 9).Radius(8).Background(p.AccentSoft).Children(func() {
				ui.Icon(c, remixIcon("checkbox-circle-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
				ui.Text(c, a.hardwareReviewNotice).FontSize(10.8).TextColor(p.Accent).Grow(1).Wrap()
			})
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(7).Children(func() {
				for _, f := range report.Findings {
					a.hardwareFindingCard(c, p, f)
				}
				if len(report.Findings) == 0 {
					ui.Column(c).FillWidth().Padding(18, 22).Gap(5).Radius(10).Background(p.AccentSoft).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("shield-check-line")).FontSize(24).TextColor(p.Accent)
						ui.Text(c, "未发现当前规则集覆盖的硬件安全风险").FontSize(12.5).Bold().TextColor(p.Accent).SingleLine()
						ui.Text(c, "提示：审查基于工程积木参数与芯片数据，不读取实际 PCB 铜皮/波形；打样前仍建议人工复核原理图与 PCB。").FontSize(10.4).TextColor(p.Text3).Wrap()
					})
				}
				if len(report.Assumptions) > 0 {
					ui.Column(c).FillWidth().Padding(8, 10).Gap(3).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
						ui.Text(c, "审查边界与假设").FontSize(10.5).Bold().TextColor(p.Text3).SingleLine()
						for _, s := range report.Assumptions {
							ui.Text(c, "· "+s).FontSize(10.2).TextColor(p.Text3).Wrap()
						}
					})
				}
			})
		})
	})
	dialogFooterRow(c, p, func() {
		ui.Text(c, "Ctrl+Z 可撤销自动修复；更高精度的跨手册推理可交给 AI 继续解读").FontSize(10.3).TextColor(p.Text3).Grow(1).SingleLine()
		copyBtn := iconButton(c, "clipboard-line", "复制报告", "复制 Markdown 硬件安全审查报告")
		if copyBtn.Clicked() {
			a.copyTextValue("硬件安全审查报告", RenderHardwareReviewMarkdown(report))
		}
		aiBtn := iconButton(c, "robot-2-line", "交给 AI 解读", "把报告交给对话式 AI 做跨手册语义分析与修复建议")
		if aiBtn.Clicked() {
			a.hardwareReviewSendToAI()
		}
		closeBtn := iconButton(c, "close-line", "关闭", "关闭安全审查窗口")
		if closeBtn.Clicked() {
			a.hardwareReviewOpen = false
		}
	})
}

func (a *App) hardwareFindingCard(c *ui.Context, p palette, f HardwareFinding) {
	bg := p.Surface2
	border := p.Border
	fg := p.Text3
	sevLabel := "提示"
	switch f.Severity {
	case hardwareReviewSeverityError:
		bg, border, fg, sevLabel = p.DangerSoft, alphaColor(p.Danger, 0.45), p.Danger, "错误"
	case hardwareReviewSeverityWarn:
		bg, border, fg, sevLabel = p.WarnSoft, alphaColor(p.Warn, 0.4), p.Warn, "警告"
	}
	ui.Column(c).FillWidth().Padding(9, 11).Gap(4).Radius(9).Background(bg).Border(1, border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, f.ID).Font(monoFont).FontSize(10).TextColor(fg).Shrink(0)
			ui.Text(c, f.Title).FontSize(11.8).Bold().TextColor(p.Text).Grow(1).Wrap()
			badge(c, p, sevLabel, fg, p.Surface2)
			if f.AutoFix != nil {
				badge(c, p, "可自动修复", p.Accent, p.AccentSoft)
			}
		})
		if len(f.Locations) > 0 {
			loc := f.Locations[0]
			locText := fmt.Sprintf("%s / %s", loc.RoutineName, loc.BlockLabel)
			if loc.ParamKey != "" {
				locText += " · " + loc.ParamKey
			}
			if loc.Pin != "" {
				locText += " = " + loc.Pin
			}
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("map-pin-line")).FontSize(12).TextColor(fg).Shrink(0)
				ui.Text(c, locText).FontSize(10.4).TextColor(p.Text2).Grow(1).SingleLine()
				if loc.BlockID != "" {
					jump := iconButton(c, "focus-3-line", "定位", "跳转到对应积木并关闭审查窗口")
					if jump.Clicked() {
						a.hardwareReviewLocate(loc)
					}
				}
			})
		}
		ui.Text(c, f.Detail).FontSize(10.5).TextColor(p.Text2).Wrap()
		if strings.TrimSpace(f.Impact) != "" {
			ui.Text(c, "影响："+f.Impact).FontSize(10.4).TextColor(fg).Wrap()
		}
		if strings.TrimSpace(f.Fix) != "" {
			ui.Text(c, "修复："+f.Fix).FontSize(10.4).TextColor(p.Text2).Wrap()
		}
	})
}

func (a *App) hardwareReviewECOBody(c *ui.Context, p palette) {
	ui.Column(c).Grow(1).FillWidth().Padding(4, 20, 8, 20).Gap(9).Children(func() {
		ui.Column(c).FillWidth().Padding(9, 11).Gap(6).Radius(9).Background(p.Surface2).Border(1, p.Border).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("cpu-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
				ui.Text(c, "当前主控："+a.proj.Chip).FontSize(11.8).Bold().TextColor(p.Text).Grow(1).SingleLine()
				badge(c, p, "保留积木/布局/业务代码", p.Accent, p.AccentSoft)
			})
			ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
				input := ui.TextInput(c, &a.hardwareECOTarget).Grow(1).FontSize(12).Label(T("目标芯片型号")).Placeholder("如 ESP32 / STM32F030F4P6")
				input.OnSubmit(func() { a.hardwareReviewRunECO() })
				preview := iconButton(c, "scan-line", "预检换型", "比较资源差异、迁移缺失引脚并生成 ECO 预检")
				if preview.Clicked() {
					a.hardwareReviewRunECO()
				}
			})
			if len(a.hardwareECOSuggestions) > 0 {
				ui.Text(c, "推荐候选（按同厂/同核/容量不降级排序）").FontSize(10.2).TextColor(p.Text3).SingleLine()
				ui.Scroll(c).FillWidth().Height(34).Children(func() {
					ui.Row(c).Gap(6).Children(func() {
						for _, s := range a.hardwareECOSuggestions {
							sug := s
							btn := buttonT(c, "").Gap(4).Padding(5, 9).Radius(7).FontSize(10.5).Background(p.Surface).TextColor(p.Text2).Cursor(ui.CursorPointer).Tooltip(sug.Reason)
							if btn.Clicked() {
								a.hardwareECOTarget = sug.Name
								a.hardwareReviewRunECO()
							}
							btn.Children(func() {
								ui.Text(c, sug.Name).FontSize(10.5).TextColor(p.Text2).SingleLine()
							})
						}
					})
				})
			}
			if a.hardwareECOError != "" {
				ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
					ui.Text(c, a.hardwareECOError).FontSize(10.8).TextColor(p.Danger).Grow(1).Wrap()
				})
			}
		})
		if a.hardwareReviewNotice != "" {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Padding(6, 9).Radius(8).Background(p.AccentSoft).Children(func() {
				ui.Icon(c, remixIcon("checkbox-circle-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
				ui.Text(c, a.hardwareReviewNotice).FontSize(10.8).TextColor(p.Accent).Grow(1).Wrap()
			})
		}
		if plan := a.hardwareECOPlan; plan != nil {
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					okColor, okSoft := p.Accent, p.AccentSoft
					if !plan.Compatible {
						okColor, okSoft = p.Danger, p.DangerSoft
					}
					ui.Column(c).FillWidth().Padding(9, 11).Gap(5).Radius(9).Background(okSoft).Border(1, alphaColor(okColor, 0.4)).Children(func() {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon(map[bool]string{true: "checkbox-circle-line", false: "error-warning-line"}[plan.Compatible])).FontSize(14).TextColor(okColor).Shrink(0)
							ui.Text(c, plan.SourceChip+"  →  "+plan.TargetChip).FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
							badge(c, p, map[bool]string{true: "可应用", false: "不可应用"}[plan.Compatible], okColor, p.Surface2)
						})
						ui.Text(c, plan.Summary).FontSize(10.8).TextColor(p.Text2).Wrap()
						ui.Text(c, fmt.Sprintf("验证错误 %d → %d · 安全评分 %d → %d（%s → %s 级）",
							plan.BeforeErrors, plan.AfterErrors, plan.BeforeScore, plan.AfterScore, plan.BeforeReview.Grade, plan.AfterReview.Grade)).
							FontSize(10.4).TextColor(okColor).SingleLine()
					})
					if len(plan.Resources) > 0 {
						ui.Column(c).FillWidth().Padding(8, 10).Gap(4).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Text(c, "资源差异").FontSize(10.8).Bold().TextColor(p.Text3).SingleLine()
							for _, r := range plan.Resources {
								col := p.Text2
								if r.Status == "reduced" {
									col = p.Warn
								} else if r.Status == "improved" {
									col = p.Accent
								}
								ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, r.Resource).FontSize(10.5).TextColor(p.Text2).Width(118).SingleLine()
									ui.Text(c, r.Before+" → "+r.After).Font(monoFont).FontSize(10.5).TextColor(col).Grow(1).SingleLine()
									ui.Text(c, ecoStatusLabel(r.Status)).FontSize(10).TextColor(col).SingleLine()
								})
							}
						})
					}
					if len(plan.Changes) > 0 {
						ui.Column(c).FillWidth().Padding(8, 10).Gap(4).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Text(c, fmt.Sprintf("变更明细（%d 项）", len(plan.Changes))).FontSize(10.8).Bold().TextColor(p.Text3).SingleLine()
							for i, ch := range plan.Changes {
								if i >= 40 {
									ui.Text(c, fmt.Sprintf("…… 其余 %d 项请在复制的 ECO 报告中查看", len(plan.Changes)-i)).FontSize(10.3).TextColor(p.Text3).SingleLine()
									break
								}
								line := fmt.Sprintf("%s · %s", ecoKindLabel(ch.Kind), ch.Block)
								if ch.Routine != "" {
									line = fmt.Sprintf("%s · %s / %s", ecoKindLabel(ch.Kind), ch.Routine, ch.Block)
								}
								ui.Text(c, line).FontSize(10.5).TextColor(p.Text2).Wrap()
								if ch.From != "" || ch.To != "" {
									ui.Text(c, fmt.Sprintf("    %s%s → %s%s", ch.Field, func() string {
										if ch.Field != "" {
											return " " + ch.From
										}
										return ch.From
									}(), ch.To, func() string {
										if ch.Reason != "" {
											return "（" + ch.Reason + "）"
										}
										return ""
									}())).Font(monoFont).FontSize(10.2).TextColor(p.Accent).Wrap()
								}
							}
						})
					}
					if len(plan.Warnings) > 0 {
						ui.Column(c).FillWidth().Padding(8, 10).Gap(3).Radius(8).Background(p.WarnSoft).Border(1, alphaColor(p.Warn, 0.4)).Children(func() {
							ui.Text(c, "预检警告").FontSize(10.8).Bold().TextColor(p.Warn).SingleLine()
							for _, w := range plan.Warnings {
								ui.Text(c, "· "+w).FontSize(10.4).TextColor(p.Warn).Wrap()
							}
						})
					}
					if len(plan.Checklist) > 0 {
						ui.Column(c).FillWidth().Padding(8, 10).Gap(3).Radius(8).Background(p.Surface2).Border(1, p.Border).Children(func() {
							ui.Text(c, "改版回归清单").FontSize(10.8).Bold().TextColor(p.Text3).SingleLine()
							for _, item := range plan.Checklist {
								ui.Text(c, "☐ "+item).FontSize(10.4).TextColor(p.Text2).Wrap()
							}
						})
					}
				})
			})
		} else {
			ui.Column(c).Grow(1).FillWidth().Padding(18, 22).Gap(5).Radius(10).Background(p.Surface2).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, remixIcon("swap-box-line")).FontSize(23).TextColor(p.Accent)
				ui.Text(c, "输入目标芯片即可预览一次无副作用的换型预检").FontSize(12).Bold().TextColor(p.Text).SingleLine()
				ui.Text(c, "引擎会保留目标仍存在的引脚与全部积木布局，迁移缺失引脚、按序号重映射外设实例，并对比改版前后的校验错误与安全评分。应用前不会修改当前工程。").FontSize(10.4).TextColor(p.Text3).Wrap()
			})
		}
	})
	dialogFooterRow(c, p, func() {
		ui.Text(c, "应用改版会写入撤销历史，可随时 Ctrl+Z 回退").FontSize(10.3).TextColor(p.Text3).Grow(1).SingleLine()
		if a.hardwareECOPlan != nil {
			copyBtn := iconButton(c, "clipboard-line", "复制 ECO 报告", "复制完整工程变更记录（Markdown）")
			if copyBtn.Clicked() {
				a.copyTextValue("ECO 变更记录", RenderHardwareECOMarkdown(a.hardwareECOPlan))
			}
		}
		runBtn := iconButton(c, "scan-line", "预检换型", "重新运行换型预检")
		if runBtn.Clicked() {
			a.hardwareReviewRunECO()
		}
		if a.hardwareECOPlan != nil && a.hardwareECOPlan.Compatible {
			applyBtn := primaryIconButton(c, "check-line", "应用改版", "把预检通过的改版应用到当前工程（可撤销）")
			if applyBtn.Clicked() {
				a.hardwareReviewApplyECO()
			}
		}
		closeBtn := iconButton(c, "close-line", "关闭", "关闭改版换型窗口")
		if closeBtn.Clicked() {
			a.hardwareReviewOpen = false
		}
	})
}
