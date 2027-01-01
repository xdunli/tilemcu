package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

const tilemcuOfficialSiteURL = "https://www.tilemcu.com"

// Canonical kinds for the unified "desktop client required" dialog shown in the
// browser build. Keeping the copy in one place guarantees every unsupported
// feature explains itself consistently and points to the same download page.
const (
	browserUnsupportedCompile     = "compile"
	browserUnsupportedFlash       = "flash"
	browserUnsupportedBuildFlash  = "build-flash"
	browserUnsupportedFirmwareDir = "firmware-dir"
	browserUnsupportedExportDir   = "export-dir"
	browserUnsupportedVersions    = "versions"
	browserUnsupportedSerial      = "serial"
)

type browserUnsupportedInfo struct {
	Name    string
	Icon    string
	Summary string
	Hint    string
}

func browserUnsupportedInfoFor(kind string) browserUnsupportedInfo {
	switch kind {
	case browserUnsupportedCompile:
		return browserUnsupportedInfo{
			Name:    "本地编译",
			Icon:    "terminal-box-line",
			Summary: "本地编译需要调用本机编译器、芯片支持包和链接脚本，网页版无法运行本机工具链。",
			Hint:    "可以继续在网页版编辑积木和导出工程；安装桌面客户端后打开同一个 .tilemcu 工程，按 F7 即可编译。",
		}
	case browserUnsupportedFlash:
		return browserUnsupportedInfo{
			Name:    "固件烧录",
			Icon:    "lightbulb-flash-line",
			Summary: "烧录需要调用本机烧录工具并访问 USB / 串口设备，网页版无法直接写入芯片。",
			Hint:    "桌面客户端已集成 ST-Link、J-Link、STM32CubeProgrammer、esptool 等本机烧录工具。",
		}
	case browserUnsupportedBuildFlash:
		return browserUnsupportedInfo{
			Name:    "编译并烧录",
			Icon:    "lightbulb-flash-line",
			Summary: "本地编译和固件烧录都依赖本机工具链与烧录器，网页版无法直接执行。",
			Hint:    "在桌面客户端中按 F8 即可一键完成编译、烧录，并在烧录完成后打开串口监视器。",
		}
	case browserUnsupportedFirmwareDir:
		return browserUnsupportedInfo{
			Name:    "打开固件输出目录",
			Icon:    "folder-3-line",
			Summary: "网页版没有本机固件输出目录，无法在文件管理器中打开 .elf / .bin / .hex 文件。",
			Hint:    "需要查看或烧录固件时，请使用桌面客户端编译。",
		}
	case browserUnsupportedExportDir:
		return browserUnsupportedInfo{
			Name:    "打开导出目录",
			Icon:    "folder-open-line",
			Summary: "网页版导出会直接由浏览器下载 ZIP 工程包，无法打开本机文件夹。",
			Hint:    "下载完成后可在浏览器下载记录中查看文件；桌面客户端支持直接打开导出目录。",
		}
	case browserUnsupportedVersions:
		return browserUnsupportedInfo{
			Name:    "本地版本快照",
			Icon:    "history-line",
			Summary: "网页版无法在磁盘上保存和恢复多个历史版本快照。",
			Hint:    "可先下载 .tilemcu 工程文件自行备份，或使用桌面客户端自动保留每次保存前的版本快照。",
		}
	case browserUnsupportedSerial:
		return browserUnsupportedInfo{
			Name:    "串口监视器",
			Icon:    "terminal-box-line",
			Summary: "当前浏览器或页面环境不支持 Web Serial，无法在网页中打开串口设备。",
			Hint:    "请改用 Chrome / Edge 的 HTTPS 页面访问，或下载桌面客户端使用本机串口监视器。",
		}
	default:
		return browserUnsupportedInfo{
			Name:    "此功能",
			Icon:    "global-line",
			Summary: "该功能需要访问本机工具链或文件系统，网页版暂不支持。",
			Hint:    "安装桌面客户端后可完整体验本地编译、烧录与工程管理。",
		}
	}
}

// openBrowserUnsupportedDialog shows the unified browser-limitation prompt. An
// optional detail overrides the default explanation (used for Web Serial when
// the current browser or insecure page context is the blocker).
func (a *App) openBrowserUnsupportedDialog(kind string, detail ...string) {
	a.browserUnsupportedKind = kind
	a.browserUnsupportedDetail = ""
	if len(detail) > 0 {
		a.browserUnsupportedDetail = strings.TrimSpace(detail[0])
	}
	a.browserUnsupportedOpen = true
	a.redraw()
}

func (a *App) browserUnsupportedDialog(c *ui.Context, p palette) {
	if !a.browserUnsupportedOpen {
		return
	}
	info := browserUnsupportedInfoFor(a.browserUnsupportedKind)
	summary := info.Summary
	if strings.TrimSpace(a.browserUnsupportedDetail) != "" {
		summary = strings.TrimSpace(a.browserUnsupportedDetail)
	}
	closeDialog := func() {
		a.browserUnsupportedOpen = false
		a.browserUnsupportedDetail = ""
	}
	ui.DialogBase(c, &a.browserUnsupportedOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.54))
		modalCard(c, panel, p, 600, 430)
		panel.Children(func() {
			dialogHeader(c, p, "global-line", "此功能需要桌面客户端", "网页版暂不支持「"+info.Name+"」", closeDialog)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(4, 20, 14, 20).Gap(12).Children(func() {
					ui.Column(c).FillWidth().Padding(11, 13).Radius(10).Background(p.AccentSoft).Border(1, alphaColor(p.Accent, 0.35)).Gap(6).Children(func() {
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
							box := ui.Box(c).Width(30).Height(30).Radius(8).Background(alphaColor(p.Accent, 0.16)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
							box.Children(func() {
								ui.Icon(c, remixIcon(info.Icon)).FontSize(16).TextColor(p.Accent)
							})
							textT(c, summary).FontSize(11.4).TextColor(p.Text).Wrap().Grow(1)
						})
					})
					textT(c, info.Hint).FontSize(11.2).TextColor(p.Text2).Wrap()
					ui.Column(c).FillWidth().Padding(10, 12).Radius(9).Background(p.Surface2).Border(1, p.Border).Gap(3).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, remixIcon("global-line")).FontSize(15).TextColor(p.Accent).Shrink(0)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								textT(c, "官网下载地址").FontSize(10.2).TextColor(p.Text3).SingleLine()
								textT(c, tilemcuOfficialSiteURL).FontSize(11.6).Bold().TextColor(p.Accent).Selectable().SingleLine()
							})
							copyURL := iconButtonSmall(c, "file-copy-line", "复制网址", "复制 TileMCU 官网下载地址")
							if copyURL.Clicked() {
								a.copyTextValue("TileMCU 官网", tilemcuOfficialSiteURL)
							}
						})
					})
					textT(c, "桌面客户端支持本地编译、固件烧录、本机串口、打开目录与版本快照；安装后打开同一个 .tilemcu 工程即可继续。").FontSize(10.5).TextColor(p.Text3).Wrap()
				})
			})
			dialogFooterRow(c, p, func() {
				ui.Box(c).Grow(1)
				closeBtn := iconButton(c, "close-line", "关闭", "关闭提示")
				if closeBtn.Clicked() {
					closeDialog()
				}
				download := primaryIconButton(c, "file-download-line", "前往官网下载客户端", "在新标签页打开 www.tilemcu.com 下载桌面客户端")
				if download.Clicked() {
					if openExternalURL(tilemcuOfficialSiteURL) {
						closeDialog()
						a.status = "已在新标签页打开 TileMCU 官网：" + tilemcuOfficialSiteURL
						a.toast("已打开 TileMCU 官网，下载桌面客户端即可使用该功能")
					} else {
						a.copyTextValue("TileMCU 官网", tilemcuOfficialSiteURL)
						a.status = "未能打开新标签页，已复制官网地址：" + tilemcuOfficialSiteURL
						a.toast("浏览器未允许打开新标签页，已复制官网地址")
					}
				}
			})
		})
	})
}
