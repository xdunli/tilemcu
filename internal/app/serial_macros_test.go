package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSerialCommandsPersistDedupAndChoices(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TILEMCU_CONFIG_DIR", dir)

	a := &App{}
	a.ensureSerialCommandsLoaded()
	if len(a.serialSavedCmds) != 0 || len(a.serialRecentCmds) != 0 {
		t.Fatalf("expected empty store, got saved=%v recent=%v", a.serialSavedCmds, a.serialRecentCmds)
	}

	// Recent history is newest-first, deduplicated and trimmed of EOL characters.
	a.recordSerialRecent("AT\r\n")
	a.recordSerialRecent("AT+GMR")
	a.recordSerialRecent("AT\r\n")
	if got := a.serialRecentCmds; len(got) != 2 || got[0] != "AT" || got[1] != "AT+GMR" {
		t.Fatalf("recent order = %v", got)
	}

	// Favorites are persisted and not duplicated by history.
	if _, err := a.saveSerialQuickCommand("AT+GMR"); err != nil {
		t.Fatalf("save quick command: %v", err)
	}
	if _, err := a.saveSerialQuickCommand("AT+GMR\n"); err != nil {
		t.Fatalf("saving duplicate should be a no-op: %v", err)
	}
	if _, err := a.saveSerialQuickCommand("   "); err == nil {
		t.Fatal("blank command should be rejected")
	}

	labels, byLabel, saved := a.serialCommandChoices()
	if len(labels) != 2 {
		t.Fatalf("expected 2 unique choices, got %v", labels)
	}
	if !saved[labels[0]] || byLabel[labels[0]] != "AT+GMR" {
		t.Fatalf("saved command should come first with prefix, got %v %v", labels, byLabel)
	}
	if saved[labels[1]] || byLabel[labels[1]] != "AT" {
		t.Fatalf("recent-only command should be second, got %v", labels)
	}

	// Fresh app instance loads persisted state from disk.
	file := loadSerialCommands()
	if len(file.Saved) != 1 || file.Saved[0] != "AT+GMR" {
		t.Fatalf("persisted saved = %v", file.Saved)
	}
	if len(file.Recent) != 2 || file.Recent[0] != "AT" {
		t.Fatalf("persisted recent = %v", file.Recent)
	}

	a.serialCmdPick = labels[0]
	if !a.fillSelectedSerialCommand() || a.serialInput != "AT+GMR" {
		t.Fatalf("fill selected failed: %q", a.serialInput)
	}
	a.serialConnected = false
	a.serialInput = ""
	if a.sendSelectedSerialCommand() {
		t.Fatal("send should require an open serial port")
	}
	if a.serialInput != "AT+GMR" {
		t.Fatalf("disconnected send should fill input, got %q", a.serialInput)
	}
	if !strings.Contains(a.status, "尚未打开") {
		t.Fatalf("unexpected status: %q", a.status)
	}

	if !a.deleteSerialQuickCommand("AT+GMR") {
		t.Fatal("delete favorite failed")
	}
	if len(a.serialSavedCmds) != 0 {
		t.Fatalf("favorite still present: %v", a.serialSavedCmds)
	}
	labels, byLabel, _ = a.serialCommandChoices()
	if len(labels) != 2 {
		t.Fatalf("expected both commands as recent after unfavorite, got %v", labels)
	}
	foundRecent := false
	for _, label := range labels {
		if byLabel[label] == "AT+GMR" && strings.HasPrefix(label, "最近｜") {
			foundRecent = true
		}
	}
	if !foundRecent {
		t.Fatalf("unfavorited command should reappear in recent list: %v", labels)
	}
}

func TestRecordSerialRecentCapsHistory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TILEMCU_CONFIG_DIR", dir)
	a := &App{}
	for i := 0; i < maxSerialRecentCommands+5; i++ {
		a.recordSerialRecent("cmd-" + string(rune('a'+i)))
	}
	if len(a.serialRecentCmds) != maxSerialRecentCommands {
		t.Fatalf("recent capped at %d, got %d", maxSerialRecentCommands, len(a.serialRecentCmds))
	}
	if a.serialRecentCmds[0] == "cmd-a" {
		t.Fatalf("oldest command should have been dropped: %v", a.serialRecentCmds)
	}
}

func TestSerialDialogQuickCommandBarRendered(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.serialPanelOpen = true
	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("串口监视器") {
		t.Fatal("serial dialog not rendered")
	}
	for _, label := range []string{"快捷指令（收藏 / 最近发送）", "收藏当前", "发送内容"} {
		if !tt.HasText(label) {
			t.Fatalf("serial quick command bar missing %q; texts=%v", label, tt.Texts())
		}
	}
}

func TestDisplaySerialCommandEscapesAndTruncates(t *testing.T) {
	got := displaySerialCommand("AT+TEST\r\nnext\tline")
	if got != "AT+TEST\\r\\nnext\\tline" {
		t.Fatalf("display = %q", got)
	}
	long := strings.Repeat("中", 60)
	got = displaySerialCommand(long)
	runes := []rune(got)
	if len(runes) != 34 || runes[len(runes)-1] != '…' {
		t.Fatalf("truncated display length=%d value=%q", len(runes), got)
	}
}
