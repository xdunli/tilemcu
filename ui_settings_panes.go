package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	settingsTabProject   = "工程设置"
	settingsTabInterface = "界面"
	settingsTabLanguage  = "语言"
	settingsTabHistory   = "操作历史"
	settingsTabAbout     = "关于"
)

var settingsTabLabels = []string{
	settingsTabProject,
	settingsTabInterface,
	settingsTabLanguage,
	settingsTabHistory,
	settingsTabAbout,
}

type settingsTabSpec struct {
	ID    string
	Label string
	Icon  string
}

func settingsTabSpecs() []settingsTabSpec {
	return []settingsTabSpec{
		{settingsTabProject, "工程设置", "cpu-line"},
		{settingsTabInterface, "界面", "layout-grid-line"},
		{settingsTabLanguage, "语言", "global-line"},
		{settingsTabHistory, "操作历史", "history-line"},
		{settingsTabAbout, "关于", "information-line"},
	}
}

func normalizeSettingsTab(tab string) string {
	for _, spec := range settingsTabSpecs() {
		if tab == spec.ID {
			return tab
		}
	}
	return settingsTabProject
}

func (a *App) settingsTabLabel() string {
	for _, spec := range settingsTabSpecs() {
		if spec.ID == a.settingsTab {
			return spec.Label
		}
	}
	return settingsTabProject
}

// settingsCategoryNav is the left category rail inside the settings dialog.
func (a *App) settingsCategoryNav(c *ui.Context, p palette) {
	ui.Column(c).Width(164).FillHeight().Shrink(0).Padding(10).Gap(4).Background(p.Surface2).Children(func() {
		for _, spec := range settingsTabSpecs() {
			spec := spec
			active := a.settingsTab == spec.ID
			btn := ui.ButtonBase(c).FillWidth().Height(36).Padding(5, 10).Gap(9).Radius(8).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(p.Surface2).Border(1, p.Surface2)
			if active {
				btn = btn.Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.35))
			} else if btn.Hovered() {
				btn = btn.Background(p.Hover)
			}
			if btn.Clicked() {
				a.settingsTab = spec.ID
			}
			btn = colorsOnly(btn)
			btn.Children(func() {
				col := p.Text2
				if active {
					col = p.Accent
				}
				ui.Icon(c, remixIcon(spec.Icon)).FontSize(15).Shrink(0).TextColor(col)
				textT(c, spec.Label).FontSize(11.8).TextColor(col).Grow(1).SingleLine()
			})
			btn = pressState(btn, btn.Pressed(), 0.03)
		}
	})
}

// settingsCategorySelect is the compact mobile category switcher.
func (a *App) settingsCategorySelect(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Shrink(0).Padding(10, 12, 0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		textT(c, "设置分类").FontSize(11).TextColor(p.Text3).Shrink(0).SingleLine()
		ui.Select(c, &a.settingsTab, settingsTabLabels).Grow(1).FontSize(12).Label(T("设置分类"))
	})
}

func settingsPaneCard(c *ui.Context, p palette, icon, title string, children func()) {
	ui.Column(c).FillWidth().Gap(10).Padding(14).Radius(12).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(26).Height(26).Radius(7).Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, remixIcon(icon)).FontSize(15).TextColor(p.Accent)
			})
			textT(c, title).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
		})
		children()
	})
}

func settingsSelectField(c *ui.Context, p palette, label string, bind *string, opts []string, grow bool) {
	col := ui.Column(c).Gap(3)
	if grow {
		col = col.Grow(1)
	} else {
		col = col.FillWidth()
	}
	col.Children(func() {
		textT(c, label).FontSize(11).TextColor(p.Text3).SingleLine()
		ui.Select(c, bind, opts).FillWidth().FontSize(12).Label(T(label))
	})
}

func (a *App) settingsProjectPane(c *ui.Context, p palette, narrow bool) {
	pair := func(left, right func()) {
		if narrow {
			left()
			right()
			return
		}
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			left()
			right()
		})
	}

	settingsPaneCard(c, p, "cpu-line", "目标与工具链", func() {
		pair(func() {
			chipCol := ui.Column(c).Gap(3)
			if narrow {
				chipCol = chipCol.FillWidth()
			} else {
				chipCol = chipCol.Grow(1)
			}
			chipCol.Children(func() {
				textT(c, "目标芯片").FontSize(11).TextColor(p.Text3).SingleLine()
				chipBtn := iconButton(c, "cpu-line", fitRunes(a.settingsChip, 26)+"  ▾", "选择芯片").FillWidth().Justify(ui.Start)
				if chipBtn.Clicked() {
					a.openChipPicker("settings")
				}
			})
		}, func() {
			settingsSelectField(c, p, "目标平台", &a.settingsDraft.TargetPlatform, validTargetPlatforms, !narrow)
		})
		pair(func() {
			settingsSelectField(c, p, "工具链", &a.settingsDraft.Toolchain, validToolchains, !narrow)
		}, func() {
			settingsSelectField(c, p, "C 标准", &a.settingsDraft.CStandard, validCStandards, !narrow)
		})
		pair(func() {
			settingsSelectField(c, p, "优化等级", &a.settingsDraft.OptLevel, validOptLevels, !narrow)
		}, func() {
			settingsSelectField(c, p, "浮点 ABI", &a.settingsDraft.FloatABI, validFloatABIs, !narrow)
		})
	})

	settingsPaneCard(c, p, "braces-line", "编译与链接", func() {
		textT(c, "宏定义").FontSize(11).TextColor(p.Text3).SingleLine()
		ui.TextInput(c, &a.settingsDefines).FillWidth().FontSize(12).Label(T("宏定义")).Placeholder(T("TILEMCU_GENERATED, USE_HAL_DRIVER"))
		textT(c, "头文件路径").FontSize(11).TextColor(p.Text3).SingleLine()
		ui.TextInput(c, &a.settingsIncludes).FillWidth().FontSize(12).Label(T("头文件路径")).Placeholder(T("Core/Inc, drivers"))
		pair(func() {
			linkerCol := ui.Column(c).Gap(3)
			if narrow {
				linkerCol = linkerCol.FillWidth()
			} else {
				linkerCol = linkerCol.Grow(1)
			}
			linkerCol.Children(func() {
				textT(c, "链接脚本（可留空）").FontSize(11).TextColor(p.Text3).SingleLine()
				ui.TextInput(c, &a.settingsLinker).FillWidth().FontSize(12).Label(T("链接脚本")).Placeholder(T("Core/Linker/generated_flash.ld"))
			})
		}, func() {
			flashCol := ui.Column(c).Gap(3)
			if narrow {
				flashCol = flashCol.FillWidth()
			} else {
				flashCol = flashCol.Grow(1)
			}
			flashCol.Children(func() {
				textT(c, "Flash 起始地址（可留空）").FontSize(11).TextColor(p.Text3).SingleLine()
				ui.TextInput(c, &a.settingsFlashBase).FillWidth().FontSize(12).Label(T("Flash 起始地址")).Placeholder(T("留空自动：CH32V 0x00000000 / ARM 0x08000000"))
			})
		})
		pair(func() {
			startupCol := ui.Column(c).Gap(3)
			if narrow {
				startupCol = startupCol.FillWidth()
			} else {
				startupCol = startupCol.Grow(1)
			}
			startupCol.Children(func() {
				textT(c, "启动文件（可留空）").FontSize(11).TextColor(p.Text3).SingleLine()
				ui.TextInput(c, &a.settingsStartup).FillWidth().FontSize(12).Label(T("启动文件")).Placeholder(T("Core/Startup/startup_armasm.s"))
			})
		}, func() {
			libsCol := ui.Column(c).Gap(3)
			if narrow {
				libsCol = libsCol.FillWidth()
			} else {
				libsCol = libsCol.Grow(1)
			}
			libsCol.Children(func() {
				textT(c, "依赖库").FontSize(11).TextColor(p.Text3).SingleLine()
				ui.TextInput(c, &a.settingsLibraries).FillWidth().FontSize(12).Label(T("依赖库")).Placeholder(T("cmsis"))
			})
		})
	})
}

func (a *App) settingsHistoryPane(c *ui.Context, p palette) {
	// Operation history timeline: every manual edit and AI operation has a node.
	SyncProjectHistory(a.proj)
	branch := HistoryBranchNodes(a.proj)
	curID := ""
	if a.proj.History != nil {
		curID = a.proj.History.Current
	}
	curIdx := -1
	for i, n := range branch {
		if n.ID == curID {
			curIdx = i
			break
		}
	}
	ui.Column(c).FillWidth().Gap(7).Padding(14).Radius(12).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("history-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "操作历史").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
			if HistoryCanForward(a.proj) {
				badge(c, p, "可前进", p.Accent, p.AccentSoft)
			} else {
				badge(c, p, "最新", p.Success, p.SuccessSoft)
			}
			fwd := iconButtonSmall(c, "arrow-right-line", "前进一步", "沿历史前进到较新的节点")
			if fwd.Clicked() {
				a.historyForward()
			}
		})
		if len(branch) == 0 {
			textT(c, "暂无历史节点").FontSize(10.8).TextColor(p.Text4).SingleLine()
		}
		for idx, node := range branch {
			n := node
			isCur := n.ID == curID
			isFuture := curIdx >= 0 && idx > curIdx
			row := ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(6, 8).Radius(8).Background(p.Surface).Border(1, p.Border)
			if isCur {
				row = row.Border(1, p.Accent).Background(p.AccentSoft)
			} else if isFuture {
				row = row.Border(1, alphaColor(p.Accent, 0.35))
			}
			row.Children(func() {
				textT(c, fmt.Sprintf("%02d", idx+1)).FontSize(10).TextColor(p.Text3).Width(20).SingleLine()
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						badge(c, p, historyKindLabel(n.Kind), p.Text2, p.Surface3)
						textT(c, n.Label).FontSize(11).Bold().TextColor(p.Text).SingleLine().Selectable()
						if isCur {
							badge(c, p, "当前", p.Accent, p.Surface)
						} else if isFuture {
							badge(c, p, "未来分支", p.Warn, p.WarnSoft)
						}
					})
					textT(c, "时间："+n.At).FontSize(9.6).TextColor(p.Text3).SingleLine().Selectable()
					if strings.TrimSpace(n.Detail) != "" {
						textT(c, n.Detail).FontSize(9.8).TextColor(p.Text3).Wrap().Selectable()
					}
				})
				cp := iconButtonSmall(c, "file-copy-line", "复制", "复制该条操作历史的完整文本")
				if cp.Clicked() {
					a.copyTextValue("操作历史", historyNodeCopyText(n))
				}
				if !isCur {
					btnLabel := "回退到此"
					btnIcon := "arrow-go-back-line"
					if isFuture {
						btnLabel = "前进到此"
						btnIcon = "arrow-go-forward-line"
					}
					btn := iconButtonSmall(c, btnIcon, btnLabel, "切换工程内容到该历史节点")
					if btn.Clicked() {
						a.historyRestoreTo(n.ID)
					}
				}
			})
		}
	})
}

func (a *App) settingsAboutPane(c *ui.Context, p palette) {
	// About: product intro, source repository and AGPL-3.0 license.
	ui.Column(c).FillWidth().Gap(6).Padding(14).Radius(12).Background(p.Surface2).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, remixIcon("information-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
			textT(c, "关于 TileMCU").FontSize(12.5).Bold().TextColor(p.Text).Grow(1).SingleLine()
			badge(c, p, "AGPL-3.0", p.Success, p.SuccessSoft)
		})
		textT(c, "图形化嵌入式开发工具，支持 STM32 / 8051 / RISC-V 等芯片。").FontSize(10.8).TextColor(p.Text2).Wrap()
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			textT(c, "官方网站：https://tilemcu.com").FontSize(10.8).TextColor(p.Accent).Grow(1).Wrap().Selectable()
			cp := iconButtonSmall(c, "file-copy-line", "复制", "复制官网地址")
			if cp.Clicked() {
				a.copyTextValue("官网地址", "https://tilemcu.com")
			}
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			textT(c, "开源地址：https://github.com/xdunli/tilemcu").FontSize(10.8).TextColor(p.Accent).Grow(1).Wrap().Selectable()
			cp := iconButtonSmall(c, "file-copy-line", "复制", "复制开源地址")
			if cp.Clicked() {
				a.copyTextValue("开源地址", "https://github.com/xdunli/tilemcu")
			}
		})
		textT(c, "Copyright (C) 2026 Xdunli · GNU Affero General Public License v3.0 (AGPL-3.0)").FontSize(10.2).TextColor(p.Text3).Wrap()
	})
}

func (a *App) settingsActivePane(c *ui.Context, p palette, narrow bool) {
	switch a.settingsTab {
	case settingsTabInterface:
		a.uiLayoutSettingsCard(c, p)
	case settingsTabLanguage:
		a.uiLanguageSettingsCard(c, p)
	case settingsTabHistory:
		a.settingsHistoryPane(c, p)
	case settingsTabAbout:
		a.settingsAboutPane(c, p)
	default:
		a.settingsProjectPane(c, p, narrow)
	}
}
