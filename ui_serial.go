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
		modalCard(panel, p, 920, 680)
		panel.Children(func() {
			header := "直接读写本机串口（8N1）：查看 MCU 串口日志、发送 AT 指令或调试输出。关闭窗口会自动释放串口。"
			if a.serialConnected {
				header = fmt.Sprintf("已连接 %s @ %s 8N1：接收数据实时显示在下方，可发送文本或 AT 指令。", a.serialPort, a.serialBaud)
			}
			dialogHeader(c, p, "terminal-box-line", "串口监视器", header, func() {
				a.serialPanelOpen = false
				a.closeSerialPort()
			})

			ui.Column(c).FillWidth().Shrink(0).Padding(4, 20, 10, 20).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Width(128).Gap(3).Children(func() {
						ui.Text(c, "串口端口").FontSize(10.5).TextColor(p.Text3).SingleLine()
						ti := ui.TextInput(c, &a.serialPort).FillWidth().FontSize(11.5).Label("串口，例如 COM3")
						if a.serialConnected {
							ti = ti.Disabled(true)
						}
					})
					refresh := iconButton(c, "refresh-line", "刷新", "重新枚举本机 COM 串口")
					if a.serialConnected {
						refresh = refresh.Disabled(true)
					}
					if refresh.Clicked() {
						a.refreshSerialPorts()
						a.serialError = ""
					}
					ui.Column(c).Width(132).Gap(3).Children(func() {
						ui.Text(c, "波特率").FontSize(10.5).TextColor(p.Text3).SingleLine()
						sel := ui.Select(c, &a.serialBaud, SerialBaudOptions()).FillWidth().FontSize(11.5).Label("波特率")
						if a.serialConnected {
							sel = sel.Disabled(true)
						}
					})
					ui.Column(c).Width(152).Gap(3).Children(func() {
						ui.Text(c, "发送行尾").FontSize(10.5).TextColor(p.Text3).SingleLine()
						ui.Select(c, &a.serialEOL, SerialEOLOptions()).FillWidth().FontSize(11.5).Label("发送行尾")
					})
					ui.Box(c).Grow(1)
					var connBtn ui.Element
					if a.serialConnected {
						connBtn = iconButton(c, "close-line", "关闭串口", "断开串口并释放端口")
						if connBtn.Clicked() {
							a.closeSerialPort()
							a.appendSerialLog("[已关闭串口]")
							a.status = "串口已关闭"
						}
					} else {
						connBtn = primaryIconButton(c, "play-circle-line", "打开串口", "以 8N1 打开所选串口并开始实时接收")
						if connBtn.Clicked() {
							a.openSerialPort()
						}
					}
				})

				if len(a.serialPorts) > 0 {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "检测到：").FontSize(10.5).TextColor(p.Text3).SingleLine()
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
							ui.Text(c, "● 已连接").FontSize(10.8).TextColor(p.Success).SingleLine()
						} else {
							ui.Text(c, "○ 未连接").FontSize(10.8).TextColor(p.Text3).SingleLine()
						}
					})
				} else {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "未检测到 COM 串口：请插入 USB 转串口模块后点击「刷新」，或在上方手动输入端口名。").FontSize(10.5).TextColor(p.Warn).SingleLine().Grow(1)
						if a.serialConnected {
							ui.Text(c, "● 已连接").FontSize(10.8).TextColor(p.Success).SingleLine()
						} else {
							ui.Text(c, "○ 未连接").FontSize(10.8).TextColor(p.Text3).SingleLine()
						}
					})
				}

				if a.serialError != "" {
					ui.Text(c, a.serialError).FontSize(10.8).TextColor(p.Danger).Wrap()
				}
			})

			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)

			// Log toolbar.
			ui.Row(c).FillWidth().Shrink(0).Padding(8, 20, 6, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "接收 / 发送日志").FontSize(11.5).Bold().TextColor(p.Text).SingleLine()
				ui.Text(c, fmt.Sprintf("RX %d 字节 · TX %d 字节", a.serialRX, a.serialTX)).FontSize(10.3).TextColor(p.Text3).SingleLine()
				ui.Box(c).Grow(1)
				copyBtn := iconButtonSmall(c, "file-copy-line", "复制日志", "把当前串口日志复制到剪贴板")
				if strings.TrimSpace(a.serialData) == "" {
					copyBtn = copyBtn.Disabled(true)
				}
				if copyBtn.Clicked() {
					a.copyTextValue("串口日志", a.serialData)
				}
				clearBtn := iconButtonSmall(c, "delete-bin-line", "清空", "清空日志与收发计数")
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
							ui.Text(c, "等待串口数据…\n\n打开串口后，MCU 通过 UART 发送的内容会实时出现在这里；也可以点击上方「打开串口」前先在右侧选择正确的 COM 端口和波特率（常见 115200）。").FontSize(11).TextColor(p.Text3).Wrap()
						} else {
							ui.Text(c, a.serialData).Font(monoFont).FontSize(11).TextColor(p.Text2).Wrap().Selectable()
						}
					})
					_ = box
				})
			})

			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(p.Border)
			ui.Row(c).FillWidth().Shrink(0).Padding(10, 20, 10, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				inp := ui.TextInput(c, &a.serialInput).Grow(1).FontSize(12).Label("输入要发送的文本，回车发送")
				inp.OnSubmit(func() { a.writeSerialInput() })
				if !a.serialConnected {
					inp = inp.Disabled(true)
				}
				sendBtn := primaryIconButton(c, "arrow-right-line", "发送", "把输入框内容按所选行尾发送到串口")
				if !a.serialConnected {
					sendBtn = sendBtn.Disabled(true)
				}
				if sendBtn.Clicked() {
					a.writeSerialInput()
				}
			})

			dialogFooterRow(c, p, func() {
				ui.Text(c, "串口监视器只读写本机 COM 端口，不会修改工程与固件；浏览器版中不可用。").FontSize(10.3).TextColor(p.Text3).SingleLine().Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭串口监视器并释放串口")
				if closeBtn.Clicked() {
					a.serialPanelOpen = false
					a.closeSerialPort()
				}
			})
		})
	})
}
