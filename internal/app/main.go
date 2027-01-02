package app

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

func isTileProjectFile(path string) bool {
	low := strings.ToLower(path)
	return strings.HasSuffix(low, TileMCUFileExtension)
}

func isImportableSourceFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".c", ".h", ".cpp", ".hpp", ".cc", ".hh", ".cxx", ".ino":
		return true
	}
	return false
}

//go:embed assets/icon.svg
var iconSVG []byte

// brandLogo is the old M-circuit mark from the Tauri build. The SVG is kept as
// a vector source so the header logo stays razor-sharp at any DPI/zoom; the
// PNG is only a fallback if the SVG fails to parse.
var brandLogo ui.ImageSource

func init() {
	if svg, err := ui.ParseSVG(iconSVG); err == nil {
		brandLogo = svg
	} else if b, err := ui.DecodeBitmap(iconPNG); err == nil {
		brandLogo = b
	}
}

const appTitle = "TileMCU"

func cleanupLegacyUsageFiles() {
	browserConfigRemove("usage-log.json")
	if !isBrowserRuntime() {
		_ = os.Remove(filepath.Join(tileMCUConfigDir(), "usage-log.json"))
		_ = os.Remove(filepath.Join(tileMCUConfigDir(), "TileMCU-使用记录.md"))
	}
}

func Main() {
	cleanupLegacyUsageFiles()
	if len(os.Args) > 1 && needsCLIConsole(os.Args[1:]) {
		prepareCLIConsole()
	}
	if len(os.Args) >= 2 && os.Args[1] == "-gen-lora-pingpong" {
		os.Exit(runLoRaPingPongGenerator(os.Args[1:]))
	}
	if len(os.Args) >= 2 && os.Args[1] == "-gen-radio-pingpong" {
		os.Exit(runRadioPingPongGenerator(os.Args[1:]))
	}
	if code := runCLI(os.Args[1:]); code >= 0 {
		os.Exit(code)
	}
	if code := runHeadless(os.Args[1:]); code >= 0 {
		os.Exit(code)
	}
	// TileMCU 默认使用简体中文；显式接入 MyGo 的界面语言，文本输入框右键菜单
	// （剪切/复制/粘贴/全选）和系统对话框才不会退回默认英文。切换界面语言时
	// 由 syncMyGoLocale 同步更新 MyGo 自带的菜单文案。
	mygo.App.SetLanguages("zh-Hans", "en", "ja")
	syncMyGoLocale(activeLocaleCode())
	app := newApp()
	incomingTemplateShare := false
	incomingInviteCode := ""
	if isBrowserRuntime() {
		installBrowserCloseMarker()
		// Start fetching the lightweight chip catalogue chunk immediately so
		// it can update the picker live once the UI is visible.
		requestLazyAsset(lazyAssetKindChipCatalog, nil)
		pageURL := browserPageURL()
		if _, found, _ := ParseTemplateShareLink(pageURL); found {
			incomingTemplateShare = true
		}
		incomingInviteCode = parseInviteCodeFromURL(pageURL)
	}
	var queued []string
	for _, arg := range os.Args[1:] {
		if st, err := os.Stat(arg); err == nil {
			_ = st
			queued = append(queued, arg)
		}
	}
	pendingBrowserRestore := false
	if isBrowserRuntime() && len(queued) == 0 && !incomingTemplateShare && incomingInviteCode == "" {
		// Restoring a project that uses a catalogue-only chip requires the
		// chip chunk first; defer it until the UI is up and the chunk lands.
		// A template share link takes priority over restoring the last session.
		// 浏览器端已恢复崩溃草稿时直接留在编辑器，不再显示导览台。
		pendingBrowserRestore = !app.recoveredDraftAtStartup
	}
	if len(queued) == 0 && !isBrowserRuntime() {
		// 上一次正常关闭 -> 下次打开进入导览台；异常退出 -> 自动恢复工程编辑器。
		// 崩溃草稿（recoveredDraftAtStartup）优先，直接进入编辑器。
		if !app.recoveredDraftAtStartup && !app.restoreStartupSession() {
			app.showHome()
		}
	}
	if isBrowserRuntime() && pendingBrowserRestore {
		// 浏览器端先显示导览台；若检测到上次异常退出的活跃会话且芯片目录
		// 就绪，再恢复编辑器（adoptProject 会把 homeOpen 置回 false）。
		app.showHome()
	}
	if isBrowserRuntime() && incomingInviteCode != "" {
		// 邀请海报落地页：先进入导览台，再在 Window ready 后弹出已预填
		// 邀请码的注册框。
		app.showHome()
	}
	// Prepare the large model-block search index off the UI thread shortly
	// after launch so the first palette search does not stall a frame.
	app.startBackgroundWarmup()

	mygo.App.WhenReady(func() {
		opts := mygo.WindowOptions{
			Title:           appTitle,
			Width:           1440,
			Height:          900,
			MinWidth:        1180,
			MinHeight:       720,
			StateKey:        "tilemcu-native-main",
			BackgroundColor: "light-dark(#f3f7f4, #0b0e0d)",
			Content:         ui.View(app.view),
		}
		if !isBrowserRuntime() {
			// The app draws its own title bar in window_chrome.go. macOS keeps
			// its native traffic lights on the left (TitleBarHiddenInset); other
			// platforms hide the system controls and draw Windows-style buttons.
			opts.TitleBarStyle = mygo.TitleBarHidden
			if runtime.GOOS == "darwin" {
				opts.TitleBarStyle = mygo.TitleBarHiddenInset
			} else {
				opts.HideWindowButtons = true
			}
		}
		app.win = mygo.NewWindow(opts)
		app.win.OnMaximize(func() {
			app.windowMaximized = true
			app.redraw()
		})
		app.win.OnUnmaximize(func() {
			app.windowMaximized = false
			app.redraw()
		})
		app.win.OnShow(func() {
			// A window restored maximized from StateKey may not emit OnMaximize
			// before its first frame; sync the custom button's glyph here.
			if app.win == nil {
				return
			}
			maximized := app.win.IsMaximized()
			if maximized != app.windowMaximized {
				app.windowMaximized = maximized
				app.redraw()
			}
		})
		if len(iconPNG) > 0 {
			_ = app.win.SetIcon(iconPNG)
		}
		if incomingInviteCode != "" && !app.cloud.hasSession {
			// Poster QR landing link: pre-fill the invite code and open the
			// register dialog so a scan can be completed in one step.
			app.openAuthDialogForInvite(incomingInviteCode)
		}
		go app.initLanguageRuntime()
		if app.cloud.hasSession {
			// 已登录用户启动后在后台刷新用户信息、云端工程与邀请码，
			// 不阻塞首屏渲染。
			go app.refreshCloudAsync(false)
		}
		// 云控配置（更新、公告、协议、关于页）：启动立即检查一次，之后按服务端
		// 下发间隔不定时轮询；桌面端才有更新提示，WASM 端只拉公告/协议/关于。
		go app.startRemoteMonitor()
		if !isBrowserRuntime() {
			startDesktopSDKIndexRefresh(app)
			app.prefetchGeneratedSDKPack()
		}
		if isBrowserRuntime() {
			app.requestBrowserAsset(lazyAssetKindChipCatalog)
			app.requestBrowserAsset(lazyAssetKindSDKIndex)
			// Parts (7500-row real-device catalog) are loaded on demand as the
			// gap_parts chunk so the always-prefetched core_catalog stays small.
			// Kick it off in the background right after the UI is up; callers that
			// need it earlier (component/parts search) also request it themselves.
			app.requestBrowserAsset(lazyAssetKindGapParts)
			// 第二批 9,000 条真实器件目录额外 chunk（不改变首批 7,500 条测试与加载契约）。
			app.requestBrowserAsset(lazyAssetKindGapPartsV2)
			// 第三批 12,060 条真实器件目录（2026-12-28 扩展，均带真实数据手册/参数取证）。
			app.requestBrowserAsset(lazyAssetKindGapPartsV3)
			// 第四批 10,309 条真实器件目录（N_EXPANSION_V4，2026-12-28 扩展，逐项带取证/阻塞原因）。
			app.requestBrowserAsset(lazyAssetKindGapPartsV4)
			if incomingTemplateShare {
				app.openTemplateShareFromURL()
			}
			go func() {
				err := awaitLazyAsset(lazyAssetKindChipCatalog)
				if app.win == nil {
					return
				}
				app.win.Update(func() {
					if err != nil {
						// The extended chip catalogue is optional for built-in chips.
						// Keep the editor usable and still restore a saved project whose
						// chip is already in the built-in list instead of dead-ending.
						app.status = "芯片扩展目录加载失败，已使用内置芯片列表：" + err.Error()
						if pendingBrowserRestore && !app.projectDirty && app.restoreStartupSession() {
							return
						}
						app.redraw()
						return
					}
					app.invalidateProjectCaches()
					if pendingBrowserRestore && !app.projectDirty && app.restoreStartupSession() {
						return
					}
					app.redraw()
				})
			}()
		}
		app.win.OnClose(func(e *mygo.CloseEvent) {
			if app.forceClose || !app.projectDirty || app.homeOpen {
				// 正常关闭：标记会话已正常结束并清掉自动保存草稿，下次启动
				// 固定进入导览台。停留在导览台时，隐藏的编辑器状态也按正常
				// 关闭处理，避免 alt+F4 / 关闭按钮残留草稿被误判为崩溃恢复。
				app.markLastSessionClosedCleanly()
				app.clearAutoSaveDraft()
				return
			}
			e.PreventDefault()
			app.guardUnsaved("退出 TileMCU（未保存的修改将丢失）", func() {
				app.clearAutoSaveDraft()
				app.markLastSessionClosedCleanly()
				app.forceClose = true
				if app.win != nil {
					app.win.Close()
				}
			})
		})
		app.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			if len(e.Paths) == 0 {
				return
			}
			p := e.Paths[0]
			st, err := os.Stat(p)
			if err != nil {
				app.toast("无法读取拖入路径：" + err.Error())
				return
			}
			if st.IsDir() {
				if app.dialogBusy {
					app.toast("已有导入 / 导出任务正在进行，请稍候")
					return
				}
				app.beginImport(p)
			} else if isTileProjectFile(p) {
				if app.dialogBusy {
					app.toast("已有任务正在进行，请稍候")
					return
				}
				app.beginOpenProject(p)
			} else if isImportableSourceFile(p) {
				if app.dialogBusy {
					app.toast("已有任务正在进行，请稍候")
					return
				}
				app.beginImportFile(p)
			} else {
				app.lastImportDir = filepath.Dir(p)
				app.leftTab = 2
				app.status = "检测到文件：" + p + "。拖入文件夹可导入整个工程，拖入 .tilemcu 可打开工程，或在「源码」页添加此文件。"
			}
		})
		if len(queued) > 0 {
			first := queued[0]
			app.lastImportDir = filepath.Dir(first)
			st, err := os.Stat(first)
			if err == nil {
				if st.IsDir() {
					app.beginImport(first)
				} else if isTileProjectFile(first) {
					app.beginOpenProject(first)
				} else if isImportableSourceFile(first) {
					app.beginImportFile(first)
				}
			}
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
