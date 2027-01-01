package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	serialCommandsConfigName = "serial_commands.json"
	maxSerialSavedCommands   = 30
	maxSerialRecentCommands  = 15
	serialCommandPlaceholder = "（选择指令）"
)

type serialCommandsFile struct {
	Saved  []string `json:"saved,omitempty"`
	Recent []string `json:"recent,omitempty"`
}

func serialCommandsPath() string {
	return filepath.Join(tileMCUConfigDir(), serialCommandsConfigName)
}

func normalizeSerialCommand(raw string) string {
	return strings.TrimRight(raw, "\r\n")
}

func sanitizeSerialCommandList(list []string, limit int) []string {
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, raw := range list {
		cmd := normalizeSerialCommand(raw)
		if strings.TrimSpace(cmd) == "" || seen[cmd] {
			continue
		}
		seen[cmd] = true
		out = append(out, cmd)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func loadSerialCommands() serialCommandsFile {
	var raw []byte
	if isBrowserRuntime() {
		b, ok := browserConfigGet(serialCommandsConfigName)
		if !ok {
			return serialCommandsFile{}
		}
		raw = b
	} else {
		var err error
		raw, err = os.ReadFile(serialCommandsPath())
		if err != nil {
			return serialCommandsFile{}
		}
	}
	var file serialCommandsFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return serialCommandsFile{}
	}
	file.Saved = sanitizeSerialCommandList(file.Saved, maxSerialSavedCommands)
	file.Recent = sanitizeSerialCommandList(file.Recent, maxSerialRecentCommands)
	return file
}

func saveSerialCommands(file serialCommandsFile) error {
	file.Saved = sanitizeSerialCommandList(file.Saved, maxSerialSavedCommands)
	file.Recent = sanitizeSerialCommandList(file.Recent, maxSerialRecentCommands)
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	if isBrowserRuntime() {
		return browserConfigSet(serialCommandsConfigName, raw)
	}
	path := serialCommandsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		if err2 := os.WriteFile(path, raw, 0o644); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
		_ = os.Remove(tmp)
	}
	return nil
}

func (a *App) ensureSerialCommandsLoaded() {
	if a == nil || a.serialCmdLoaded {
		return
	}
	a.serialCmdLoaded = true
	file := loadSerialCommands()
	a.serialSavedCmds = file.Saved
	a.serialRecentCmds = file.Recent
}

func (a *App) persistSerialCommands() error {
	if a == nil {
		return errors.New("应用状态不可用")
	}
	return saveSerialCommands(serialCommandsFile{
		Saved:  append([]string(nil), a.serialSavedCmds...),
		Recent: append([]string(nil), a.serialRecentCmds...),
	})
}

// recordSerialRecent remembers a successfully sent command (newest first).
func (a *App) recordSerialRecent(raw string) {
	a.ensureSerialCommandsLoaded()
	cmd := normalizeSerialCommand(raw)
	if strings.TrimSpace(cmd) == "" {
		return
	}
	next := make([]string, 0, len(a.serialRecentCmds)+1)
	next = append(next, cmd)
	for _, old := range a.serialRecentCmds {
		if old != cmd {
			next = append(next, old)
		}
	}
	if len(next) > maxSerialRecentCommands {
		next = next[:maxSerialRecentCommands]
	}
	a.serialRecentCmds = next
	_ = a.persistSerialCommands()
}

// saveSerialQuickCommand pins a command into the favorites list.
func (a *App) saveSerialQuickCommand(raw string) (string, error) {
	a.ensureSerialCommandsLoaded()
	cmd := normalizeSerialCommand(raw)
	if strings.TrimSpace(cmd) == "" {
		return "", errors.New("先输入要收藏的指令")
	}
	for _, old := range a.serialSavedCmds {
		if old == cmd {
			return cmd, nil
		}
	}
	next := append([]string{cmd}, a.serialSavedCmds...)
	if len(next) > maxSerialSavedCommands {
		next = next[:maxSerialSavedCommands]
	}
	prev := a.serialSavedCmds
	a.serialSavedCmds = next
	if err := a.persistSerialCommands(); err != nil {
		a.serialSavedCmds = prev
		return "", err
	}
	return cmd, nil
}

func (a *App) deleteSerialQuickCommand(raw string) bool {
	a.ensureSerialCommandsLoaded()
	cmd := normalizeSerialCommand(raw)
	if cmd == "" {
		return false
	}
	next := make([]string, 0, len(a.serialSavedCmds))
	found := false
	for _, old := range a.serialSavedCmds {
		if old == cmd {
			found = true
			continue
		}
		next = append(next, old)
	}
	if !found {
		return false
	}
	prev := a.serialSavedCmds
	a.serialSavedCmds = next
	if err := a.persistSerialCommands(); err != nil {
		a.serialSavedCmds = prev
		return false
	}
	return true
}

func displaySerialCommand(cmd string) string {
	display := strings.NewReplacer("\r", "\\r", "\n", "\\n", "\t", "\\t").Replace(cmd)
	runes := []rune(display)
	if len(runes) > 34 {
		display = string(runes[:33]) + "…"
	}
	if display == "" {
		display = "(空)"
	}
	return display
}

func serialSavedCommandLabel(cmd string) string {
	return "收藏｜" + displaySerialCommand(cmd)
}

func serialRecentCommandLabel(cmd string) string {
	return "最近｜" + displaySerialCommand(cmd)
}

// serialCommandChoices returns dropdown labels plus reverse lookup info.
// Saved commands come first (stable order), followed by recent commands that
// are not already saved.
func (a *App) serialCommandChoices() (labels []string, byLabel map[string]string, saved map[string]bool) {
	a.ensureSerialCommandsLoaded()
	byLabel = map[string]string{}
	saved = map[string]bool{}
	for _, cmd := range a.serialSavedCmds {
		label := serialSavedCommandLabel(cmd)
		if _, exists := byLabel[label]; exists {
			continue
		}
		labels = append(labels, label)
		byLabel[label] = cmd
		saved[label] = true
	}
	for _, cmd := range a.serialRecentCmds {
		label := serialRecentCommandLabel(cmd)
		if _, exists := byLabel[label]; exists {
			continue
		}
		// Do not duplicate a command that is already pinned.
		isSaved := false
		for _, pinned := range a.serialSavedCmds {
			if pinned == cmd {
				isSaved = true
				break
			}
		}
		if isSaved {
			continue
		}
		labels = append(labels, label)
		byLabel[label] = cmd
	}
	return labels, byLabel, saved
}

func (a *App) selectedSerialCommand() (data string, isSaved bool, ok bool) {
	labels, byLabel, saved := a.serialCommandChoices()
	for _, label := range labels {
		if label == a.serialCmdPick {
			return byLabel[label], saved[label], true
		}
	}
	return "", false, false
}

func (a *App) fillSelectedSerialCommand() bool {
	data, _, ok := a.selectedSerialCommand()
	if !ok {
		a.status = "请先选择一个快捷指令"
		return false
	}
	a.serialInput = data
	a.status = "已填入快捷指令：" + displaySerialCommand(data)
	return true
}

func (a *App) sendSelectedSerialCommand() bool {
	data, _, ok := a.selectedSerialCommand()
	if !ok {
		a.status = "请先选择一个快捷指令"
		return false
	}
	if !a.serialConnected {
		a.serialInput = data
		a.status = "串口尚未打开，已把快捷指令填入输入框"
		return false
	}
	a.serialInput = data
	a.writeSerialInput()
	return true
}

// serialQuickCommandBar renders the quick-send row above the serial input:
// saved commands and recent send history can be filled or sent with one click.
func (a *App) serialQuickCommandBar(c *ui.Context, p palette) {
	a.ensureSerialCommandsLoaded()
	labels, byLabel, saved := a.serialCommandChoices()
	opts := append([]string{serialCommandPlaceholder}, labels...)
	if a.serialCmdPick == "" || !containsStringExact(opts, a.serialCmdPick) {
		a.serialCmdPick = serialCommandPlaceholder
	}
	selectedData, selectedOK := byLabel[a.serialCmdPick]
	selectedSaved := saved[a.serialCmdPick]
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, remixIcon("bookmark-3-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
		ui.Select(c, &a.serialCmdPick, opts).Grow(1).FontSize(11.2).Label(T("快捷指令（收藏 / 最近发送）"))
		fillBtn := iconButtonSmall(c, "clipboard-line", "填入", "把所选快捷指令填入发送输入框")
		if !selectedOK {
			fillBtn = fillBtn.Disabled(true)
		}
		if fillBtn.Clicked() {
			a.fillSelectedSerialCommand()
		}
		sendBtn := iconButtonSmall(c, "arrow-right-line", "发送", "直接发送所选快捷指令")
		if !selectedOK || !a.serialConnected {
			sendBtn = sendBtn.Disabled(true)
		}
		if sendBtn.Clicked() {
			a.sendSelectedSerialCommand()
		}
		saveBtn := iconButtonSmall(c, "save-line", "收藏当前", "把输入框中的指令收藏为快捷指令")
		if strings.TrimSpace(normalizeSerialCommand(a.serialInput)) == "" {
			saveBtn = saveBtn.Disabled(true)
		}
		if saveBtn.Clicked() {
			cmd, err := a.saveSerialQuickCommand(a.serialInput)
			if err != nil {
				a.status = err.Error()
				a.toast(err.Error())
				return
			}
			a.serialCmdPick = serialSavedCommandLabel(cmd)
			a.status = "已收藏快捷指令：" + displaySerialCommand(cmd)
			a.toast("已收藏快捷指令")
		}
		delBtn := iconButtonSmall(c, "delete-bin-line", "删除收藏", "删除当前选中的收藏指令")
		if !selectedOK || !selectedSaved {
			delBtn = delBtn.Disabled(true)
		}
		if delBtn.Clicked() {
			if a.deleteSerialQuickCommand(selectedData) {
				a.serialCmdPick = serialCommandPlaceholder
				a.status = "已删除快捷指令：" + displaySerialCommand(selectedData)
			}
		}
	})
}

func containsStringExact(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
