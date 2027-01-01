package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// startCompileAndFlash runs the build first, then automatically opens the
// flash dialog and starts writing when the selected tool is ready. It is the
// one-step iteration loop behind "编译并烧录" and the F8 shortcut.
func (a *App) startCompileAndFlash() {
	if a.proj == nil {
		return
	}
	if isBrowserRuntime() {
		a.openBrowserUnsupportedDialog(browserUnsupportedBuildFlash)
		return
	}
	if a.dialogBusy {
		return
	}
	a.compileAndFlashPending = true
	if a.compileRunning {
		a.compileOpen = true
		a.status = "当前编译完成后将自动烧录固件…"
		a.toast("编译完成后将自动打开烧录")
		return
	}
	a.startCompile()
}

// finishCompilePipeline is called on the UI thread when a compile finishes.
func (a *App) finishCompilePipeline(res *CompileResult) {
	if !a.compileAndFlashPending {
		return
	}
	a.compileAndFlashPending = false
	if !compileResultHasFirmware(res) {
		return
	}
	a.compileOpen = false
	if a.dialogBusy {
		a.status = "固件编译完成；当前正在处理其他任务，完成后请手动打开烧录"
		a.toast(a.status)
		return
	}
	a.openFlashAndMaybeAutoRun()
}

// openFlashAndMaybeAutoRun opens the flash dialog and immediately starts the
// flashing tool when no extra user choice is required.
func (a *App) openFlashAndMaybeAutoRun() {
	a.openFlashDialog()
	if !a.flashOpen {
		return
	}
	detected := ListSerialPorts()
	auto, port := pipelineFlashPlan(a.flashTools, a.flashPort, detected)
	if port != "" {
		a.flashPort = port
	}
	if !auto {
		if len(a.flashTools) == 0 {
			a.status = "已打开烧录窗口，但未检测到可用烧录工具"
		} else {
			a.status = "请在烧录窗口选择串口后点击「开始烧录」"
			a.toast("检测到多个或没有串口，请选择串口后开始烧录")
		}
		return
	}
	a.runFlash()
}

// triggerBuildFlashShortcut implements F8 as a safe one-step build-and-flash:
// always compile the current project first so edits are never flashed stale.
func (a *App) triggerBuildFlashShortcut() {
	if a.proj == nil || a.dialogBusy {
		return
	}
	a.startCompileAndFlash()
}

// aiFixCompileErrors sends the current compiler diagnostics to the AI
// assistant. If AI is not configured yet, the prompt is prepared in the input
// box so the user only needs to configure the key and press Enter.
func (a *App) aiFixCompileErrors() {
	if a.proj == nil || a.compileResult == nil {
		return
	}
	prompt := compileAIFixPrompt(a.proj, a.compileResult)
	if strings.TrimSpace(prompt) == "" {
		return
	}
	a.compileOpen = false
	a.openAIPane()
	a.aiInput = prompt
	if !aiNeedsAPIKey(a.aiCfg) && !a.aiChatBusy {
		a.aiChatSend(prompt)
		a.status = "已将编译错误发给 AI 分析并修复"
	} else {
		a.status = "已将编译错误填入 AI 助手，按 Enter 发送"
		a.toast("已填入编译错误，按 Enter 发送给 AI")
	}
	a.redraw()
}

// openCompileOutputDirAction opens the folder that contains the latest built
// firmware in the system file manager.
func (a *App) openCompileOutputDirAction() {
	if isBrowserRuntime() {
		a.openBrowserUnsupportedDialog(browserUnsupportedFirmwareDir)
		return
	}
	dir := ""
	if a.compileResult != nil {
		dir = strings.TrimSpace(a.compileResult.OutputDir)
	}
	if dir == "" {
		a.toast("尚未生成固件，请先编译")
		return
	}
	if err := openPathInExplorer(dir); err != nil {
		a.toast("打开固件目录失败：" + err.Error())
		return
	}
	a.status = "已打开固件目录：" + dir
}

// currentExportDir returns the remembered export folder for the active project.
func (a *App) currentExportDir() string {
	if a.proj != nil {
		if d := strings.TrimSpace(a.proj.ExportDir); d != "" {
			return d
		}
	}
	return strings.TrimSpace(a.lastExportDir)
}

// openLastExportDirAction opens the last export folder in the system file
// manager, creating nothing and never touching the exported files.
func (a *App) openLastExportDirAction() {
	if isBrowserRuntime() {
		a.openBrowserUnsupportedDialog(browserUnsupportedExportDir)
		return
	}
	dir := a.currentExportDir()
	if dir == "" {
		a.toast("尚未导出过工程，请先执行导出")
		return
	}
	if err := openPathInExplorer(dir); err != nil {
		a.toast("打开导出目录失败：" + err.Error())
		return
	}
	a.status = "已打开导出目录：" + dir
}

// startExportZip packages the current target into a single ZIP file in the
// remembered export folder. In the browser this reuses the existing source
// archive download path.
func (a *App) startExportZip() {
	if a.dialogBusy || a.proj == nil {
		return
	}
	if isBrowserRuntime() {
		a.startExportSourceCode()
		return
	}
	target := normalizeExportTargetChoice(EffectiveExportTarget(a.proj))
	dir := a.currentExportDir()
	if dir == "" {
		dir = defaultExportDir()
	}
	a.startExportZipTo(dir, target)
}

// startExportZipTo packages the selected target into dir as a ZIP archive.
func (a *App) startExportZipTo(dir, target string) {
	if a.dialogBusy || a.proj == nil {
		return
	}
	if isBrowserRuntime() {
		a.startExportSourceCode()
		return
	}
	target = normalizeExportTargetChoice(target)
	if reason := exportTargetUnavailableReason(a.proj, target); reason != "" {
		a.toast(reason)
		return
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = defaultExportDir()
	}
	a.ensureExportOptionsReady()
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	projCopy := a.proj.DeepCopy()
	projCopy.EnsureSettings()
	projCopy.Settings.TargetPlatform = target
	opts := a.currentExportOptions()
	a.dialogBusy = true
	a.busyText = "正在打包 " + ExportTargetLabel(target) + " 工程 ZIP…"
	a.status = "正在生成工程并打包 ZIP…"
	go func() {
		if err := ensureDesktopSDKForProject(projCopy, func(text string) {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.busyText = text
				a.status = text
				a.redraw()
			})
		}); err != nil {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.busyText = ""
				a.dialogBusy = false
				a.status = "打包失败：" + err.Error()
				a.toast("打包失败：" + err.Error())
				a.redraw()
			})
			return
		}
		archive, err := buildExportArchiveRuntime(projCopy, true, ".zip", opts)
		if err != nil {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.busyText = ""
				a.dialogBusy = false
				a.status = "打包失败：" + err.Error()
				a.toast("打包失败：" + err.Error())
				a.redraw()
			})
			return
		}
		path := filepath.Join(dir, archive.Filename)
		if err := writeOutputFile(path, archive.Data); err != nil {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.busyText = ""
				a.dialogBusy = false
				a.status = "写入 ZIP 失败：" + err.Error()
				a.toast("写入 ZIP 失败：" + err.Error())
				a.redraw()
			})
			return
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			a.lastExportDir = dir
			_ = SaveRememberedExportState(a.projectPath, a.proj.Name, dir, opts)
			persistErr := a.rememberExportTargetInProject(target, dir)
			msg := fmt.Sprintf("已打包 %s 工程：%s", ExportTargetLabel(target), path)
			if persistErr != nil {
				msg += "；导出目标未能写回工程文件，已转自动保存重试：" + persistErr.Error()
			}
			a.status = msg
			if persistErr != nil {
				a.toast("已生成 ZIP，但导出目标未能写回工程文件：" + persistErr.Error())
			} else {
				a.toast("已生成 ZIP：" + archive.Filename)
			}
			a.redraw()
		})
	}()
}

// saveSerialLogDialog asks for a destination and writes the current serial
// transcript to that file.
func (a *App) saveSerialLogDialog() {
	if strings.TrimSpace(a.serialData) == "" {
		a.toast("当前没有可保存的串口日志")
		return
	}
	if isBrowserRuntime() {
		name := serialLogExportName(time.Now())
		content := serialLogExportContent(a.serialPort, a.serialBaud, a.serialConnected, a.serialData)
		if !browserDownloadFile(name, []byte(content), "text/plain; charset=utf-8") {
			a.toast("保存串口日志失败：浏览器未允许下载文件")
			return
		}
		a.status = "串口日志已下载：" + name
		a.toast("串口日志已下载：" + name)
		return
	}
	if a.dialogBusy {
		return
	}
	content := serialLogExportContent(a.serialPort, a.serialBaud, a.serialConnected, a.serialData)
	defaultPath := filepath.Join(defaultExportDir(), serialLogExportName(time.Now()))
	a.dialogBusy = true
	go func() {
		chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "保存串口日志",
			DefaultPath: defaultPath,
			ButtonLabel: "保存",
			Filters: []mygo.FileFilter{
				{Name: "日志文件 (*.log)", Extensions: []string{"log"}},
				{Name: "文本文件 (*.txt)", Extensions: []string{"txt"}},
			},
		})
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.dialogBusy = false
			if err != nil {
				a.toast("保存日志对话框失败：" + err.Error())
				a.redraw()
				return
			}
			chosen = strings.TrimSpace(chosen)
			if chosen == "" {
				a.redraw()
				return
			}
			if filepath.Ext(chosen) == "" {
				chosen += ".log"
			}
			if err := writeOutputFile(chosen, []byte(content)); err != nil {
				a.status = "保存串口日志失败：" + err.Error()
				a.toast("保存串口日志失败：" + err.Error())
				a.redraw()
				return
			}
			a.status = "串口日志已保存：" + chosen
			a.toast("串口日志已保存：" + chosen)
			a.redraw()
		})
	}()
}
