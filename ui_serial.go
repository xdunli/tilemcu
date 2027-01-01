package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) serialDialog(c *ui.Context, p palette) {
	if !a.serialPanelOpen {
		return
	}
	ui.DialogBase(c, &a.serialPanelOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			header := "本机串口（8N1）"
			if isBrowserRuntime() {
				header = "浏览器串口（Web Serial，8N1）"
			}
			if a.serialConnected {
				header = fmt.Sprintf("%s @ %s · 8N1", a.serialPort, a.serialBaud)
			}
			dialogHeader(c, p, "terminal-box-line", "串口监视器", header, func() {
				a.serialPanelOpen = false
				a.closeSerialPort()
			})

			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 10, 20).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					if isBrowserRuntime() {
						ui.Column(c).Width(148).Gap(3).Children(func() {
							textT(c, "串口来源").FontSize(10.5).TextColor(p.Text3).SingleLine()
							textT(c, "浏览器 Web Serial").FontSize(11.5).TextColor(p.Text2).SingleLine()
						})
					} else {
						ui.Column(c).Width(128).Gap(3).Children(func() {
							textT(c, "串口端口").FontSize(10.5).TextColor(p.Text3).SingleLine()
							ti := ui.TextInput(c, &a.serialPort).FillWidth().FontSize(11.5).Label(T("串口")).Placeholder(T("如 COM3"))
							if a.serialConnected {
								ti = ti.Disabled(true)
							}
						})
						refresh := iconButton(c, "refresh-line", "刷新", "刷新串口列表")
						if a.serialConnected {
							refresh = refresh.Disabled(true)
						}
						if refresh.Clicked() {
							a.refreshSerialPorts()
							a.serialError = ""
						}
					}
					ui.Column(c).Width(132).Gap(3).Children(func() {
						textT(c, "波特率").FontSize(10.5).TextColor(p.Text3).SingleLine()
						sel := ui.Select(c, &a.serialBaud, SerialBaudOptions()).FillWidth().FontSize(11.5).Label(T("波特率"))
						if a.serialConnected {
							sel = sel.Disabled(true)
						}
					})
					ui.Column(c).Width(164).Gap(3).Children(func() {
						textT(c, "接收编码").FontSize(10.5).TextColor(p.Text3).SingleLine()
						ui.Select(c, &a.serialEncoding, SerialEncodingOptions()).FillWidth().FontSize(11.5).Label(T("串口接收编码"))
					})
					ui.Column(c).Width(152).Gap(3).Children(func() {
						textT(c, "发送行尾").FontSize(10.5).TextColor(p.Text3).SingleLine()
						ui.Select(c, &a.serialEOL, SerialEOLOptions()).FillWidth().FontSize(11.5).Label(T("发送行尾"))
					})
					ui.Box(c).Grow(1)
					var connBtn ui.Element
					if a.serialConnected {
						connBtn = iconButton(c, "close-line", "关闭串口", "释放串口")
						if connBtn.Clicked() {
							a.closeSerialPort()
							a.appendSerialLog("[已关闭串口]")
							a.status = "串口已关闭"
						}
					} else {
						openLabel, openTip := "打开串口", "打开所选串口"
						if isBrowserRuntime() {
							openLabel, openTip = "选择串口并打开", "在浏览器弹窗中授权并打开串口设备"
						}
						connBtn = primaryIconButton(c, "play-circle-line", openLabel, openTip)
						if connBtn.Clicked() {
							a.openSerialPort()
						}
					}
				})

				if isBrowserRuntime() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						textT(c, "通过浏览器 Web Serial 访问串口：点击「选择串口并打开」，在弹窗中授权设备；仅 Chrome / Edge 支持，需 HTTPS 或 localhost").FontSize(10.2).TextColor(p.Text3).Wrap().Grow(1)
						if a.serialConnected {
							textT(c, "● 已连接").FontSize(10.8).TextColor(p.Success).SingleLine()
						} else {
							textT(c, "○ 未连接").FontSize(10.8).TextColor(p.Text3).SingleLine()
						}
					})
				} else if len(a.serialPorts) > 0 {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						textT(c, "检测到：").FontSize(10.5).TextColor(p.Text3).SingleLine()
						for _, port := range a.serialPorts {
							pt := port
							btn := iconButtonSmall(c, "cpu-line", pt, "使用 "+pt)
							if a.serialConnected {
								btn = btn.Disabled(true)
							}
							if btn.Clicked() {
								a.serialPort = pt
								a.serialError = ""
							}
						}
						ui.Box(c).Grow(1)
						if a.serialConnected {
							textT(c, "● 已连接").FontSize(10.8).TextColor(p.Success).SingleLine()
						} else {
							textT(c, "○ 未连接").FontSize(10.8).TextColor(p.Text3).SingleLine()
						}
					})
				} else {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						textT(c, "未检测到 COM 串口").FontSize(10.5).TextColor(p.Warn).SingleLine().Grow(1)
						if a.serialConnected {
							textT(c, "● 已连接").FontSize(10.8).TextColor(p.Success).SingleLine()
						} else {
							textT(c, "○ 未连接").FontSize(10.8).TextColor(p.Text3).SingleLine()
						}
					})
				}

				if a.serialError != "" {
					textT(c, a.serialError).FontSize(10.8).TextColor(p.Danger).Wrap()
				}
			})

			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)

			// Log toolbar.
			ui.Row(c).FillWidth().Shrink(0).Padding(8, 20, 6, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				textT(c, "串口日志").FontSize(11.5).Bold().TextColor(p.Text).SingleLine()
				textT(c, fmt.Sprintf("RX %d · TX %d 字节", a.serialRX, a.serialTX)).FontSize(10.3).TextColor(p.Text3).SingleLine()
				ui.Box(c).Grow(1)
				copyBtn := iconButtonSmall(c, "file-copy-line", "复制日志", "复制日志")
				if strings.TrimSpace(a.serialData) == "" {
					copyBtn = copyBtn.Disabled(true)
				}
				if copyBtn.Clicked() {
					a.copyTextValue("串口日志", a.serialData)
				}
				saveBtn := iconButtonSmall(c, "save-line", "保存日志", "保存串口日志到文件")
				if strings.TrimSpace(a.serialData) == "" {
					saveBtn = saveBtn.Disabled(true)
				}
				if saveBtn.Clicked() {
					a.saveSerialLogDialog()
				}
				clearBtn := iconButtonSmall(c, "delete-bin-line", "清空", "清空日志")
				if a.serialData == "" && a.serialRX == 0 && a.serialTX == 0 {
					clearBtn = clearBtn.Disabled(true)
				}
				if clearBtn.Clicked() {
					a.clearSerialLog()
				}
			})

			// Keep following the tail unless the user scrolled up.
			if a.serialScroll.Y >= a.serialScroll.MaxY-2 {
				a.serialScroll.Y = math.MaxFloat32
			}
			ui.Scroll(c).TrackScroll(&a.serialScroll).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Grow(1).Padding(8, 20, 12, 20).Children(func() {
					box := ui.Column(c).FillWidth().Grow(1).Padding(12).Radius(8).Background(p.CodeBg).Border(1, p.Border).Children(func() {
						if a.serialData == "" {
							textT(c, "等待串口数据…").FontSize(11).TextColor(p.Text3).Wrap()
						} else {
							textT(c, a.serialData).Font(monoFont).FontSize(11).TextColor(p.Text2).Wrap().Selectable().TextAlign(ui.Start).Direction(ui.LeftToRight)
						}
					})
					_ = box
				})
			})

			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Column(c).FillWidth().Shrink(0).Padding(10, 20, 10, 20).Gap(6).Children(func() {
				a.serialQuickCommandBar(c, p)
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					inp := ui.TextInput(c, &a.serialInput).Grow(1).FontSize(12).Label(T("发送内容")).Placeholder(T("输入内容，回车发送"))
					inp.OnSubmit(func() { a.writeSerialInput() })
					if !a.serialConnected {
						inp = inp.Disabled(true)
					}
					sendBtn := primaryIconButton(c, "arrow-right-line", "发送", "发送输入内容")
					if !a.serialConnected {
						sendBtn = sendBtn.Disabled(true)
					}
					if sendBtn.Clicked() {
						a.writeSerialInput()
					}
				})
			})

			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭")
				if closeBtn.Clicked() {
					a.serialPanelOpen = false
					a.closeSerialPort()
				}
			})
		})
	})
}
