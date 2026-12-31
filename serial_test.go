package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestSerialEOLBytes(t *testing.T) {
	cases := []struct {
		choice string
		want   []byte
	}{
		{"无追加", nil},
		{"\\r\\n (CRLF)", []byte("\r\n")},
		{"\\n (LF)", []byte("\n")},
		{"\\r (CR)", []byte("\r")},
		{"未知选项", nil},
	}
	for _, tc := range cases {
		got := SerialEOLBytes(tc.choice)
		if !bytes.Equal(got, tc.want) {
			t.Fatalf("SerialEOLBytes(%q) = %q, want %q", tc.choice, got, tc.want)
		}
	}
	for _, opt := range SerialEOLOptions() {
		switch opt {
		case "无追加", "\\r\\n (CRLF)", "\\n (LF)", "\\r (CR)":
		default:
			t.Fatalf("unexpected EOL option %q", opt)
		}
	}
}

func TestTrimSerialBuffer(t *testing.T) {
	if got := trimSerialBuffer("abcdef", 0); got != "abcdef" {
		t.Fatalf("limit 0 should keep content, got %q", got)
	}
	if got := trimSerialBuffer("abcdef", 3); got != "def" {
		t.Fatalf("trim to tail failed: %q", got)
	}
	if got := trimSerialBuffer("abc", 10); got != "abc" {
		t.Fatalf("short content changed: %q", got)
	}
}

func TestAppendSerialDataAndCounts(t *testing.T) {
	a := &App{}
	a.appendSerialData("hello\n")
	a.appendSerialData("world")
	if a.serialData != "hello\nworld" {
		t.Fatalf("unexpected data %q", a.serialData)
	}
	if a.serialRX != 11 {
		t.Fatalf("serialRX = %d, want 11", a.serialRX)
	}
	huge := strings.Repeat("x", serialLogLimit+500)
	a.appendSerialData(huge)
	if len(a.serialData) != serialLogLimit {
		t.Fatalf("serial log should be capped at %d bytes, got %d", serialLogLimit, len(a.serialData))
	}
	if !strings.HasSuffix(a.serialData, "x") {
		t.Fatal("trimmed log should keep the newest bytes")
	}
	a.appendSerialLog("[TX] AT")
	if !strings.HasSuffix(a.serialData, "\n[TX] AT\n") {
		t.Fatalf("appendSerialLog should separate lines, got tail %q", a.serialData[len(a.serialData)-20:])
	}
	a.clearSerialLog()
	if a.serialData != "" || a.serialRX != 0 || a.serialTX != 0 {
		t.Fatal("clearSerialLog should reset data and counters")
	}
}

func TestOpenSerialPortValidation(t *testing.T) {
	a := &App{serialBaud: "115200"}
	a.openSerialPort()
	if !strings.Contains(a.serialError, "串口") || a.serialConnected {
		t.Fatalf("empty port should be rejected, err=%q", a.serialError)
	}
	a = &App{serialPort: "COM9", serialBaud: "not-a-number"}
	a.openSerialPort()
	if !strings.Contains(a.serialError, "波特率") || a.serialConnected {
		t.Fatalf("invalid baud should be rejected, err=%q", a.serialError)
	}
	if _, err := openSerialDevice("COM254", 115200); err == nil {
		t.Fatal("opening a non-existent COM port should fail")
	}
}

func TestSerialCommandAndDialogEntry(t *testing.T) {
	a := &App{proj: NewDemoProject()}
	found := false
	for _, cmd := range a.quickCommandList() {
		if cmd.ID == "serial" {
			found = true
			if cmd.Shortcut != "Ctrl+Shift+M" {
				t.Fatalf("serial shortcut = %q", cmd.Shortcut)
			}
		}
	}
	if !found {
		t.Fatal("command palette should include serial monitor")
	}
	if !a.runQuickCommand("serial") {
		t.Fatal("runQuickCommand(serial) should succeed")
	}
	if !a.serialPanelOpen || !a.anyModalOpen() {
		t.Fatal("serial command should open the modal monitor")
	}
	a.closeSerialPort()
	a.serialPanelOpen = false
	if a.anyModalOpen() {
		t.Fatal("closed serial panel should not block shortcuts")
	}
}
