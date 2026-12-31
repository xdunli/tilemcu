//go:build !js

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type cliMonitorBackend struct {
	Open func(port string, baud int) (SerialDevice, error)
	List func() []string
}

var cliMonitorDefaultBackend = cliMonitorBackend{
	Open: openSerialDevice,
	List: ListSerialPorts,
}

type cliMonitorReport struct {
	OK            bool   `json:"ok"`
	Port          string `json:"port,omitempty"`
	Baud          int    `json:"baud,omitempty"`
	Encoding      string `json:"encoding,omitempty"`
	DurationMS    int64  `json:"durationMs"`
	Reason        string `json:"reason,omitempty"`
	BytesRead     int64  `json:"bytesRead"`
	BytesSent     int64  `json:"bytesSent"`
	Output        string `json:"output,omitempty"`
	Text          string `json:"text,omitempty"`
	TextTruncated bool   `json:"textTruncated,omitempty"`
	Error         string `json:"error,omitempty"`
}

type cliMonitorReadResult struct {
	text      string
	truncated bool
	bytesRead int64
	err       error
	reason    string
}

func cliParseMonitorDuration(raw string) (time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if f < 0 {
			return 0, fmt.Errorf("--duration 不能为负数")
		}
		return time.Duration(f * float64(time.Second)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("无效的 --duration %q（示例：5s / 500ms / 1m）", raw)
	}
	if d < 0 {
		return 0, fmt.Errorf("--duration 不能为负数")
	}
	return d, nil
}

func cliNormalizeMonitorEncoding(raw string) (internal, canonical string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto", "自动":
		return "自动（UTF-8 / GBK）", "auto", true
	case "gbk", "gb2312", "cp936":
		return "GBK", "gbk", true
	case "utf-8", "utf8":
		return "UTF-8", "utf-8", true
	}
	return "", "", false
}

func cliMonitorEOL(raw string) ([]byte, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "crlf", `\r\n`:
		return []byte("\r\n"), true
	case "lf", `\n`:
		return []byte("\n"), true
	case "cr", `\r`:
		return []byte("\r"), true
	case "none", "off":
		return nil, true
	}
	return nil, false
}

func cliRunMonitor(args []string, stdout, stderr io.Writer) int {
	return cliRunMonitorWithBackend(args, stdout, stderr, cliMonitorDefaultBackend)
}

func cliRunMonitorWithBackend(args []string, stdout, stderr io.Writer, backend cliMonitorBackend) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"port": {name: "port", value: true}, "p": {name: "port", value: true},
		"baud": {name: "baud", value: true}, "b": {name: "baud", value: true},
		"encoding": {name: "encoding", value: true}, "e": {name: "encoding", value: true},
		"duration":    {name: "duration", value: true},
		"send":        {name: "send", value: true},
		"eol":         {name: "eol", value: true},
		"interactive": {name: "interactive"},
		"output":      {name: "output", value: true}, "o": {name: "output", value: true},
		"append":    {name: "append"},
		"timestamp": {name: "timestamp"},
		"quiet":     {name: "quiet"},
		"json":      {name: "json"}, "j": {name: "json"},
		"list": {name: "list"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu monitor [串口] [--baud 115200] [--encoding auto|gbk|utf-8]")
	}
	if cliMaybeHelp(parsed, "monitor", stdout) {
		return 0
	}
	jsonMode := cliBoolFlag(parsed, "json")
	if cliBoolFlag(parsed, "list") {
		ports := backend.List()
		if ports == nil {
			ports = []string{}
		}
		if jsonMode {
			cliWriteJSON(stdout, map[string]interface{}{"ports": ports, "count": len(ports)})
			return 0
		}
		if len(ports) == 0 {
			fmt.Fprintln(stdout, "未检测到串口。")
			return 0
		}
		for _, p := range ports {
			fmt.Fprintln(stdout, p)
		}
		return 0
	}

	port := strings.TrimSpace(parsed.values["port"])
	if len(parsed.positionals) > 1 {
		return cliUsageError(stderr, "最多只能指定一个串口名", "tilemcu monitor [串口] [--port COM3] [--baud 115200]")
	}
	if len(parsed.positionals) == 1 {
		pos := strings.TrimSpace(parsed.positionals[0])
		if port != "" && !strings.EqualFold(port, pos) {
			return cliUsageError(stderr, "串口只能用位置参数或 --port 指定一次", "tilemcu monitor [串口] [--port COM3]")
		}
		port = pos
	}
	if port == "" {
		ports := backend.List()
		switch len(ports) {
		case 0:
			return cliUsageError(stderr, "未检测到串口，请用 --port 指定（如 COM3）", "tilemcu monitor <串口> [--baud 115200]")
		case 1:
			port = ports[0]
		default:
			return cliUsageError(stderr, "检测到多个串口，请用 --port 指定："+strings.Join(ports, "、"), "tilemcu monitor <串口> [--baud 115200]")
		}
	}

	baudRaw := strings.TrimSpace(parsed.values["baud"])
	if baudRaw == "" {
		baudRaw = "115200"
	}
	baud, err := strconv.Atoi(baudRaw)
	if err != nil || baud <= 0 || baud > 12000000 {
		return cliUsageError(stderr, "无效波特率："+baudRaw, "tilemcu monitor <串口> --baud 115200")
	}
	encInternal, encName, ok := cliNormalizeMonitorEncoding(parsed.values["encoding"])
	if !ok {
		return cliUsageError(stderr, "无效编码："+parsed.values["encoding"]+"（可选 auto / gbk / utf-8）", "tilemcu monitor <串口> --encoding auto|gbk|utf-8")
	}
	duration, err := cliParseMonitorDuration(parsed.values["duration"])
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu monitor <串口> --duration 5s")
	}
	eolBytes, ok := cliMonitorEOL(parsed.values["eol"])
	if !ok {
		return cliUsageError(stderr, "无效行结尾："+parsed.values["eol"]+"（可选 crlf / lf / cr / none）", "tilemcu monitor <串口> --eol crlf|lf|cr|none")
	}

	outputPath := strings.TrimSpace(parsed.values["output"])
	quiet := cliBoolFlag(parsed, "quiet")
	timestamp := cliBoolFlag(parsed, "timestamp")
	interactive := cliBoolFlag(parsed, "interactive")
	sends := append([]string(nil), parsed.multi["send"]...)

	dev, err := backend.Open(port, baud)
	if err != nil {
		if jsonMode {
			cliWriteJSON(stdout, cliMonitorReport{OK: false, Port: port, Baud: baud, Encoding: encName, Reason: "error", Error: "打开串口失败：" + err.Error()})
		}
		fmt.Fprintf(stderr, "错误：打开串口 %s 失败：%v\n", port, err)
		return 1
	}
	defer dev.Close()

	var logFile *os.File
	if outputPath != "" {
		flags := os.O_CREATE | os.O_WRONLY
		if cliBoolFlag(parsed, "append") {
			flags |= os.O_APPEND
		} else {
			flags |= os.O_TRUNC
		}
		f, ferr := os.OpenFile(outputPath, flags, 0o644)
		if ferr != nil {
			fmt.Fprintf(stderr, "错误：无法打开日志文件 %s：%v\n", outputPath, ferr)
			return 1
		}
		logFile = f
		defer logFile.Close()
	}

	startTime := time.Now()
	var bytesSent atomic.Int64
	if !quiet && !jsonMode {
		fmt.Fprintf(stdout, "已打开串口 %s @ %d 8N1（编码：%s）\n", port, baud, encName)
	}
	for _, text := range sends {
		payload := append([]byte(text), eolBytes...)
		n, werr := dev.Write(payload)
		bytesSent.Add(int64(n))
		if werr != nil {
			fmt.Fprintf(stderr, "错误：向串口发送数据失败：%v\n", werr)
			if jsonMode {
				cliWriteJSON(stdout, cliMonitorReport{
					OK: false, Port: port, Baud: baud, Encoding: encName, Reason: "error",
					DurationMS: time.Since(startTime).Milliseconds(), BytesSent: bytesSent.Load(),
					Output: outputPath, Error: "发送数据失败：" + werr.Error(),
				})
			}
			return 1
		}
	}

	var stopping atomic.Bool
	if interactive {
		go func() {
			sc := bufio.NewScanner(os.Stdin)
			for sc.Scan() {
				payload := append([]byte(sc.Text()), eolBytes...)
				n, werr := dev.Write(payload)
				bytesSent.Add(int64(n))
				if werr != nil {
					return
				}
			}
		}()
	}

	const maxJSONText = 256 * 1024
	doneCh := make(chan cliMonitorReadResult, 1)
	go func() {
		buf := make([]byte, 1024)
		pending := make([]byte, 0, 1024)
		var capture strings.Builder
		var totalRead int64
		truncated := false
		atLineStart := true

		appendCapture := func(text string) {
			if text == "" {
				return
			}
			if capture.Len() >= maxJSONText {
				truncated = true
				return
			}
			room := maxJSONText - capture.Len()
			if len(text) <= room {
				capture.WriteString(text)
				return
			}
			truncated = true
			capture.WriteString(strings.ToValidUTF8(text[:room], ""))
		}
		emit := func(text string) {
			if text == "" {
				return
			}
			appendCapture(text)
			if logFile != nil {
				_, _ = logFile.WriteString(text)
			}
			if quiet || jsonMode {
				return
			}
			if !timestamp {
				_, _ = io.WriteString(stdout, text)
				return
			}
			for text != "" {
				if atLineStart {
					_, _ = fmt.Fprintf(stdout, "[%s] ", time.Now().Format("15:04:05.000"))
					atLineStart = false
				}
				idx := strings.IndexByte(text, '\n')
				if idx < 0 {
					_, _ = io.WriteString(stdout, text)
					break
				}
				_, _ = io.WriteString(stdout, text[:idx+1])
				atLineStart = true
				text = text[idx+1:]
			}
		}
		flushPending := func() {
			if len(pending) > 0 {
				emit(decodeSerialBytes(pending, encInternal))
				pending = nil
			}
		}
		finish := func(reason string, err error) {
			flushPending()
			doneCh <- cliMonitorReadResult{
				text: capture.String(), truncated: truncated, bytesRead: totalRead, err: err, reason: reason,
			}
		}
		for {
			n, rerr := dev.Read(buf)
			if n > 0 {
				totalRead += int64(n)
				pending = append(pending, buf[:n]...)
				for len(pending) > 0 {
					hold := serialIncompleteTail(pending, encInternal)
					ready := len(pending) - hold
					if ready <= 0 {
						break
					}
					chunk := pending[:ready]
					emit(decodeSerialBytes(chunk, encInternal))
					pending = append([]byte(nil), pending[ready:]...)
				}
				if len(pending) > 4096 {
					flushPending()
				}
			}
			if rerr != nil {
				if stopping.Load() {
					finish("stopped", nil)
					return
				}
				if errors.Is(rerr, io.EOF) {
					finish("eof", nil)
					return
				}
				finish("error", rerr)
				return
			}
		}
	}()

	var timerC <-chan time.Time
	if duration > 0 {
		timer := time.NewTimer(duration)
		defer timer.Stop()
		timerC = timer.C
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	defer signal.Stop(sigCh)

	reason := ""
	var result cliMonitorReadResult
	select {
	case result = <-doneCh:
		reason = result.reason
	case <-sigCh:
		reason = "interrupt"
	case <-timerC:
		reason = "timeout"
	}
	if reason == "interrupt" || reason == "timeout" {
		stopping.Store(true)
		_ = dev.Close()
		select {
		case result = <-doneCh:
		case <-time.After(2 * time.Second):
		}
	}
	if reason == "" {
		reason = result.reason
	}
	if reason == "error" && result.err == nil {
		result.err = errors.New("串口读取失败")
	}

	report := cliMonitorReport{
		OK:            result.err == nil,
		Port:          port,
		Baud:          baud,
		Encoding:      encName,
		DurationMS:    time.Since(startTime).Milliseconds(),
		Reason:        reason,
		BytesRead:     result.bytesRead,
		BytesSent:     bytesSent.Load(),
		Output:        outputPath,
		Text:          result.text,
		TextTruncated: result.truncated,
	}
	if result.err != nil {
		report.Error = result.err.Error()
	}
	if jsonMode {
		cliWriteJSON(stdout, report)
	}
	if result.err != nil {
		fmt.Fprintf(stderr, "错误：串口读取中断：%v\n", result.err)
		return 1
	}
	return 0
}
