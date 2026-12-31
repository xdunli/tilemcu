//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeMonitorDevice struct {
	mu        sync.Mutex
	chunks    [][]byte
	idx       int
	writes    bytes.Buffer
	closed    chan struct{}
	closeOnce sync.Once
	block     bool
	readErr   error
}

func newFakeMonitorDevice(chunks ...[]byte) *fakeMonitorDevice {
	return &fakeMonitorDevice{chunks: chunks, closed: make(chan struct{})}
}

func (d *fakeMonitorDevice) Read(p []byte) (int, error) {
	if d.block {
		<-d.closed
		return 0, errors.New("device closed")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.idx >= len(d.chunks) {
		if d.readErr != nil {
			return 0, d.readErr
		}
		return 0, io.EOF
	}
	chunk := d.chunks[d.idx]
	n := copy(p, chunk)
	if n < len(chunk) {
		d.chunks[d.idx] = chunk[n:]
	} else {
		d.idx++
	}
	return n, nil
}

func (d *fakeMonitorDevice) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	select {
	case <-d.closed:
		return 0, errors.New("device closed")
	default:
	}
	return d.writes.Write(p)
}

func (d *fakeMonitorDevice) Close() error {
	d.closeOnce.Do(func() {
		close(d.closed)
	})
	return nil
}

func (d *fakeMonitorDevice) written() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.writes.String()
}

func cliTestMonitorBackend(dev SerialDevice, ports []string, openedPort *string, openedBaud *int, openErr error) cliMonitorBackend {
	return cliMonitorBackend{
		Open: func(port string, baud int) (SerialDevice, error) {
			if openedPort != nil {
				*openedPort = port
			}
			if openedBaud != nil {
				*openedBaud = baud
			}
			if openErr != nil {
				return nil, openErr
			}
			return dev, nil
		},
		List: func() []string { return ports },
	}
}

func TestCLIMonitorDecodeSendAndList(t *testing.T) {
	dev := newFakeMonitorDevice(
		[]byte{0xD7},
		[]byte{0xB4, 0xCC, 0xAC, ' ', 'o', 'k', '\n'},
	)
	var port string
	var baud int
	backend := cliTestMonitorBackend(dev, []string{"COM5"}, &port, &baud, nil)
	code, out, errOut := runMonitorForTest(t, backend, "--json", "--send", "AT", "--send", "AT+GMR")
	if code != 0 {
		t.Fatalf("monitor json code=%d err=%q out=%s", code, errOut, out)
	}
	if port != "COM5" || baud != 115200 {
		t.Fatalf("auto port/baud = %q/%d", port, baud)
	}
	var rep cliMonitorReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode monitor report: %v\n%s", err, out)
	}
	if !rep.OK || rep.Reason != "eof" || rep.Text != "状态 ok\n" || rep.Encoding != "auto" || rep.Port != "COM5" {
		t.Fatalf("unexpected monitor report: %+v", rep)
	}
	if rep.BytesRead != 8 || rep.BytesSent != int64(len("AT\r\nAT+GMR\r\n")) {
		t.Fatalf("byte counters read=%d sent=%d", rep.BytesRead, rep.BytesSent)
	}
	if got := dev.written(); got != "AT\r\nAT+GMR\r\n" {
		t.Fatalf("written=%q", got)
	}

	// --list shows ports as text and JSON.
	code, out, _ = runMonitorForTest(t, backend, "--list")
	if code != 0 || strings.TrimSpace(out) != "COM5" {
		t.Fatalf("list text code=%d out=%q", code, out)
	}
	code, out, _ = runMonitorForTest(t, backend, "--list", "--json")
	if code != 0 {
		t.Fatalf("list json code=%d", code)
	}
	var list map[string]interface{}
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("decode list: %v\n%s", err, out)
	}
	if int(list["count"].(float64)) != 1 {
		t.Fatalf("list=%v", list)
	}

	// Encodings: GBK forced and UTF-8 forced.
	devGBK := newFakeMonitorDevice([]byte{0xD7, 0xB4, 0xCC, 0xAC})
	code, out, errOut = runMonitorForTest(t, cliTestMonitorBackend(devGBK, nil, nil, nil, nil), "--port", "COM1", "--encoding", "gbk", "--json")
	if code != 0 {
		t.Fatalf("gbk monitor code=%d err=%q", code, errOut)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Text != "状态" || rep.Encoding != "gbk" {
		t.Fatalf("gbk report=%+v", rep)
	}
	devUTF8 := newFakeMonitorDevice([]byte("温度 25℃\n"))
	code, out, errOut = runMonitorForTest(t, cliTestMonitorBackend(devUTF8, nil, nil, nil, nil), "--port", "COM2", "--encoding", "utf-8", "--json")
	if code != 0 {
		t.Fatalf("utf8 monitor code=%d err=%q", code, errOut)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Text != "温度 25℃\n" || rep.Encoding != "utf-8" {
		t.Fatalf("utf8 report=%+v", rep)
	}
}

func TestCLIMonitorOutputTimestampAndQuiet(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "uart.log")
	dev := newFakeMonitorDevice([]byte("你好\n"))
	backend := cliTestMonitorBackend(dev, nil, nil, nil, nil)
	code, out, errOut := runMonitorForTest(t, backend, "COM8", "--timestamp", "--output", logPath)
	if code != 0 {
		t.Fatalf("monitor output code=%d err=%q out=%q", code, errOut, out)
	}
	if !strings.Contains(out, "已打开串口 COM8") || !strings.Contains(out, "你好\n") {
		t.Fatalf("stdout missing banner/text: %q", out)
	}
	if !strings.Contains(out, "[") || !strings.Contains(out, ":") || !strings.Contains(out, "] 你好") {
		t.Fatalf("stdout missing timestamp prefix: %q", out)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(logData) != "你好\n" {
		t.Fatalf("log file should contain plain text, got %q", string(logData))
	}

	// --quiet suppresses stdout but still writes the log file; --append keeps old content.
	dev2 := newFakeMonitorDevice([]byte("next\n"))
	code, out, errOut = runMonitorForTest(t, cliTestMonitorBackend(dev2, nil, nil, nil, nil), "COM8", "--quiet", "--append", "--output", logPath)
	if code != 0 {
		t.Fatalf("monitor quiet code=%d err=%q", code, errOut)
	}
	if out != "" {
		t.Fatalf("--quiet should not print stdout, got %q", out)
	}
	logData, _ = os.ReadFile(logPath)
	if string(logData) != "你好\nnext\n" {
		t.Fatalf("append log content=%q", string(logData))
	}

	// Forced --eol lf and custom port/baud.
	dev3 := newFakeMonitorDevice([]byte("ok"))
	var port string
	var baud int
	code, _, errOut = runMonitorForTest(t, cliTestMonitorBackend(dev3, nil, &port, &baud, nil), "--port", "COM9", "--baud", "9600", "--send", "PING", "--eol", "lf", "--quiet")
	if code != 0 || port != "COM9" || baud != 9600 || dev3.written() != "PING\n" {
		t.Fatalf("custom eol code=%d err=%q port=%q baud=%d written=%q", code, errOut, port, baud, dev3.written())
	}
}

func TestCLIMonitorDurationInterruptAndErrors(t *testing.T) {
	// Blocking device stops at --duration via Close.
	blockDev := &fakeMonitorDevice{closed: make(chan struct{}), block: true}
	var port string
	backend := cliTestMonitorBackend(blockDev, []string{"COM7"}, &port, nil, nil)
	start := time.Now()
	code, out, errOut := runMonitorForTest(t, backend, "--duration", "60ms", "--json")
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("duration stop took too long: %v", elapsed)
	}
	if code != 0 {
		t.Fatalf("duration monitor code=%d err=%q out=%s", code, errOut, out)
	}
	var rep cliMonitorReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode duration report: %v\n%s", err, out)
	}
	if !rep.OK || rep.Reason != "timeout" || rep.Port != "COM7" {
		t.Fatalf("duration report=%+v", rep)
	}
	select {
	case <-blockDev.closed:
	default:
		t.Fatalf("device should be closed after duration timeout")
	}

	// Read error is surfaced as OK=false and exit code 1.
	errDev := newFakeMonitorDevice([]byte("部分"))
	errDev.readErr = errors.New("USB 已断开")
	code, out, errOut = runMonitorForTest(t, cliTestMonitorBackend(errDev, nil, nil, nil, nil), "--port", "COM4", "--json")
	if code != 1 {
		t.Fatalf("monitor read error code=%d err=%q out=%s", code, errOut, out)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.OK || rep.Reason != "error" || !strings.Contains(rep.Error, "USB") {
		t.Fatalf("read error report=%+v", rep)
	}

	// Open failure.
	code, out, errOut = runMonitorForTest(t, cliTestMonitorBackend(nil, nil, nil, nil, errors.New("拒绝访问")), "--port", "COM3", "--json")
	if code != 1 {
		t.Fatalf("open failure code=%d err=%q", code, errOut)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || rep.OK || !strings.Contains(rep.Error, "拒绝访问") {
		t.Fatalf("open failure report=%+v err=%v out=%s", rep, err, out)
	}

	// Usage errors: bad encoding, bad baud, bad duration, ambiguous/missing ports.
	for _, args := range [][]string{
		{"COM1", "--encoding", "latin1"},
		{"COM1", "--baud", "abc"},
		{"COM1", "--duration", "nope"},
		{"COM1", "--eol", "weird"},
	} {
		code, _, errOut = runMonitorForTest(t, cliTestMonitorBackend(&fakeMonitorDevice{closed: make(chan struct{})}, nil, nil, nil, nil), args...)
		if code != 2 {
			t.Fatalf("args %v expected code 2, got %d err=%q", args, code, errOut)
		}
	}
	code, _, errOut = runMonitorForTest(t, cliTestMonitorBackend(&fakeMonitorDevice{closed: make(chan struct{})}, []string{"COM1", "COM2"}, nil, nil, nil))
	if code != 2 || !strings.Contains(errOut, "多个串口") {
		t.Fatalf("multiple ports code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMonitorForTest(t, cliTestMonitorBackend(&fakeMonitorDevice{closed: make(chan struct{})}, nil, nil, nil, nil))
	if code != 2 || !strings.Contains(errOut, "未检测到串口") {
		t.Fatalf("no ports code=%d err=%q", code, errOut)
	}
}

func runMonitorForTest(t *testing.T, backend cliMonitorBackend, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cliRunMonitorWithBackend(args, &out, &errOut, backend)
	return code, out.String(), errOut.String()
}
