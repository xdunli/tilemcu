//go:build !js

package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) openFlashDialog() {
	if a.dialogBusy {
		return
	}
	if isBrowserRuntime() {
		a.openBrowserUnsupportedDialog(browserUnsupportedFlash)
		return
	}
	if a.compileResult == nil || len(a.compileResult.Firmware) == 0 {
		a.status = "尚未生成固件，请先编译。"
		a.toast("请先编译固件")
		return
	}
	a.flashArtifacts = append([]FirmwareArtifact{}, a.compileResult.Firmware...)
	chosen := a.flashArtifacts[0].Name
	for _, art := range a.flashArtifacts {
		if strings.EqualFold(strings.TrimSuffix(art.Kind, "."), "bin") || strings.HasSuffix(strings.ToLower(art.Name), ".bin") {
			chosen = art.Name
			break
		}
	}
	a.flashArtifactName = chosen
	tools := DetectFlashTools()
	a.flashTools = tools
	if len(tools) == 0 {
		a.flashToolChoice = "自动选择（推荐）"
	} else {
		a.flashToolChoice = "自动选择（推荐）"
	}
	a.flashResult = nil
	a.flashRunning = false
	a.flashOpen = true
}

func (a *App) selectedFlashArtifact() FirmwareArtifact {
	for _, art := range a.flashArtifacts {
		if art.Name == a.flashArtifactName {
			return art
		}
	}
	if len(a.flashArtifacts) > 0 {
		return a.flashArtifacts[0]
	}
	return FirmwareArtifact{}
}

func (a *App) resolvedFlashTool(tools []FlashTool) (FlashTool, bool) {
	if a.flashToolChoice == "" || a.flashToolChoice == "auto" || a.flashToolChoice == "自动选择（推荐）" {
		if len(tools) > 0 {
			return tools[0], true
		}
		return FlashTool{}, false
	}
	for _, t := range tools {
		if t.ID == a.flashToolChoice || t.Name == a.flashToolChoice || t.Name+" · "+t.Path == a.flashToolChoice {
			return t, true
		}
	}
	return FlashTool{}, false
}

func (a *App) runFlash() {
	if a.flashRunning {
		return
	}
	art := a.selectedFlashArtifact()
	if strings.TrimSpace(art.Path) == "" {
		a.toast("请先选择固件产物")
		return
	}
	tool, ok := a.resolvedFlashTool(a.flashTools)
	if !ok {
		a.toast("未检测到可用烧录工具")
		return
	}
	a.flashRunning = true
	a.flashResult = nil
	a.status = "正在使用 " + tool.Name + " 烧录固件…"
	a.redraw()
	req := FlashRequest{
		Artifact: art,
		Chip:     a.proj.Chip,
		ToolID:   tool.ID,
		Port:     a.flashPort,
		Baud:     a.flashBaud,
	}
	a.flashGen++
	gen := a.flashGen
	go func() {
		res := FlashFirmware(req)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if gen != a.flashGen {
				return
			}
			a.flashRunning = false
			a.flashResult = &res
			if res.OK {
				a.status = res.Message
			} else {
				a.status = "烧录未完成：" + res.Message
			}
		})
	}()
}

func (a *App) flashDialog(c *ui.Context, p palette) {
	if !a.flashOpen {
		return
	}
	artifactOpts := make([]string, 0, len(a.flashArtifacts))
	for _, art := range a.flashArtifacts {
		artifactOpts = append(artifactOpts, art.Name)
	}
	if len(artifactOpts) == 0 {
		artifactOpts = []string{"无固件"}
	}
	selectedTool, hasTool := a.resolvedFlashTool(a.flashTools)
	ui.DialogBase(c, &a.flashOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			header := "使用本机烧录工具写入芯片。"
			if !hasTool {
				header = "未检测到烧录工具（STM32CubeProgrammer / st-flash / OpenOCD / esptool）。"
			}
			dialogHeader(c, p, "lightbulb-flash-line", "烧录固件到芯片", header, func() { a.flashOpen = false })
			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 10, 20).Gap(9).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						textT(c, "固件产物").FontSize(10.5).TextColor(p.Text3).SingleLine()
						sel := ui.Select(c, &a.flashArtifactName, artifactOpts).FillWidth().FontSize(11.5).Label(T("固件产物"))
						_ = sel
					})
					ui.Column(c).Width(280).Gap(3).Children(func() {
						textT(c, "烧录工具").FontSize(10.5).TextColor(p.Text3).SingleLine()
						opts := []string{"自动选择（推荐）"}
						for _, t := range a.flashTools {
							opts = append(opts, t.Name+" · "+t.Path)
						}
						if a.flashToolChoice == "" || a.flashToolChoice == "auto" || a.flashToolChoice == "自动选择（推荐）" {
							a.flashToolChoice = "自动选择（推荐）"
						}
						sel := ui.Select(c, &a.flashToolChoice, opts).FillWidth().FontSize(11.5).Label(T("烧录工具"))
						_ = sel
					})
				})
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Width(180).Gap(3).Children(func() {
						textT(c, "串口（esptool）").FontSize(10.5).TextColor(p.Text3).SingleLine()
						ui.TextInput(c, &a.flashPort).FillWidth().FontSize(11.5).Label(T("串口")).Placeholder(T("如 COM3"))
					})
					ui.Column(c).Width(130).Gap(3).Children(func() {
						textT(c, "波特率（esptool）").FontSize(10.5).TextColor(p.Text3).SingleLine()
						ui.TextInput(c, &a.flashBaud).FillWidth().FontSize(11.5).Label(T("波特率"))
					})
					ui.Box(c).Grow(1)
					runBtn := primaryIconButton(c, "play-circle-line", "开始烧录", "执行烧录并显示日志")
					if a.flashRunning || !hasTool {
						runBtn = runBtn.Disabled(true)
					}
					if runBtn.Clicked() {
						a.runFlash()
					}
				})
				textT(c, fmt.Sprintf("目标芯片：%s · 固件目录：%s", a.proj.Chip, a.compileResult.OutputDir)).FontSize(10.5).TextColor(p.Text3).SingleLine()
				if len(a.flashTools) > 0 {
					names := []string{}
					for _, t := range a.flashTools {
						names = append(names, t.Name)
					}
					textT(c, "已检测到："+strings.Join(names, "、")).FontSize(10.5).TextColor(p.Success).SingleLine()
					if hasTool {
						textT(c, "将使用："+selectedTool.Name+" · "+selectedTool.Path).FontSize(10.2).TextColor(p.Text3).SingleLine().Selectable()
					}
				}
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(10, 20, 14, 20).Gap(8).Children(func() {
					if a.flashRunning {
						ui.Row(c).FillWidth().Padding(14).Gap(10).Radius(10).AlignItems(ui.Center).Background(p.AccentSoft).Border(1, p.Accent).Children(func() {
							loadingSpinner(c, p.Accent, 20, "正在烧录固件")
							ui.Column(c).Grow(1).Gap(4).Children(func() {
								textT(c, "正在烧录，请勿断开连接…").FontSize(12.5).Bold().TextColor(p.Accent).SingleLine()
							})
						})
					}
					if res := a.flashResult; res != nil {
						bg, border, fg := p.SuccessSoft, p.Success, p.Success
						if !res.OK {
							bg, border, fg = p.DangerSoft, p.Danger, p.Danger
						}
						ui.Column(c).FillWidth().Padding(12, 14).Gap(4).Radius(10).Background(bg).Border(1, border).Children(func() {
							textT(c, res.Message).FontSize(12.8).Bold().TextColor(fg).Wrap()
							if res.Command != "" {
								textT(c, "命令："+res.Command).FontSize(10).TextColor(p.Text3).Wrap().Selectable()
							}
							if res.OK {
								ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(4, 0, 0, 0).Children(func() {
									textT(c, "烧录完成，可打开串口监视器查看运行日志").FontSize(10.4).TextColor(p.Text2).Grow(1).SingleLine()
									serialBtn := iconButtonSmall(c, "terminal-box-line", "打开串口监视器", "烧录完成后打开串口查看设备日志")
									if serialBtn.Clicked() {
										a.flashOpen = false
										a.openSerialDialog()
									}
								})
							}
						})
						if strings.TrimSpace(res.Output) != "" {
							ui.Column(c).FillWidth().Padding(10, 12).Gap(4).Radius(8).Background(p.CodeBg).Border(1, p.Border).Children(func() {
								textT(c, res.Output).Font(monoFont).FontSize(10.2).TextColor(p.Text2).Wrap().Selectable()
							})
						}
					} else if !a.flashRunning {
						ui.Column(c).FillWidth().Padding(14).Gap(4).Radius(10).Background(p.Surface2).Border(1, p.Border).Children(func() {
							textT(c, "请连接调试器，并确认芯片供电与 BOOT0。").FontSize(11.5).TextColor(p.Text3).Wrap()
						})
					}
					if art := a.selectedFlashArtifact(); art.Path != "" {
						textT(c, fmt.Sprintf("固件：%s · %s · %s", art.Name, strings.ToUpper(art.Kind), formatFileSize(art.Bytes))).FontSize(10.2).TextColor(p.Text3).SingleLine()
					}
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭")
				if closeBtn.Clicked() {
					a.flashOpen = false
				}
			})
		})
	})
}
