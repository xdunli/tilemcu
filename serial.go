package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// SerialDevice is the tiny platform abstraction used by the serial monitor.
type SerialDevice interface {
	Read(buf []byte) (int, error)
	Write(buf []byte) (int, error)
	Close() error
}

const serialLogLimit = 64000

// webSerialPortName is shown in the browser build where Web Serial hides the
// underlying COM port name until the user grants permission.
const webSerialPortName = "Web Serial 串口"

// serialOpenHookSetter is implemented by the browser serial device, which
// opens asynchronously after the user finishes the port chooser.
type serialOpenHookSetter interface {
	setOpenHook(func())
}

func SerialBaudOptions() []string {
	return []string{"9600", "19200", "38400", "57600", "115200", "230400", "460800", "921600"}
}

func SerialEOLOptions() []string {
	return []string{"无追加", "\\r\\n (CRLF)", "\\n (LF)", "\\r (CR)"}
}

func SerialEncodingOptions() []string {
	return []string{"自动（UTF-8 / GBK）", "GBK", "UTF-8"}
}

func isAutoSerialEncoding(mode string) bool {
	m := strings.ToUpper(strings.TrimSpace(mode))
	return m == "" || strings.Contains(m, "自动") || strings.Contains(m, "AUTO")
}

func decodeSerialGBK(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	out, err := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
	if err == nil {
		return string(out)
	}
	// Best-effort fallback: decode valid GBK sequences and replace bad bytes.
	var b strings.Builder
	for len(raw) > 0 {
		n := 1
		if raw[0] >= 0x81 && raw[0] <= 0xFE && len(raw) >= 2 {
			nb := raw[1]
			if nb >= 0x40 && nb <= 0xFE && nb != 0x7F {
				n = 2
			}
		}
		if dec, e := simplifiedchinese.GBK.NewDecoder().Bytes(raw[:n]); e == nil {
			b.Write(dec)
		} else {
			b.WriteByte('?')
		}
		raw = raw[n:]
	}
	return b.String()
}

// serialTextScore ranks how much decoded text looks like intentional
// human/embedded log output. GBK bytes misread as UTF-8 often produce Hebrew,
// combining marks or Latin-extended gibberish, which this drives down.
func serialTextScore(s string) int {
	score := 0
	for _, r := range s {
		switch {
		case r == utf8.RuneError:
			score -= 8
		case r == '\n' || r == '\r' || r == '\t':
			score++
		case r >= 0x20 && r < 0x7F:
			score++
		case unicode.Is(unicode.Han, r):
			score += 6
		case r >= 0x3000 && r <= 0x303F:
			score += 4
		case r >= 0xFF00 && r <= 0xFFEF:
			score += 3
		case r >= 0x2000 && r <= 0x206F:
			score++
		case r >= 0x0590 && r <= 0x05FF:
			score -= 6
		case r >= 0x0300 && r <= 0x036F:
			score -= 6
		case r >= 0x0100 && r <= 0x024F:
			score -= 3
		case r >= 0x0370 && r <= 0x04FF:
			score -= 4
		default:
			score--
		}
	}
	return score
}

func serialUTF8LooksSuspicious(s string) bool {
	for _, r := range s {
		switch {
		case r == utf8.RuneError:
			return true
		case r < 0x80:
			continue
		case unicode.Is(unicode.Han, r):
			continue
		case r >= 0x3000 && r <= 0x303F: // CJK punctuation
			continue
		case r >= 0xFF00 && r <= 0xFFEF: // fullwidth forms
			continue
		case r >= 0x2000 && r <= 0x206F: // general punctuation
			continue
		case r >= 0x1F000: // emoji / symbols
			continue
		default:
			return true
		}
	}
	return false
}

func preferUTF8Serial(raw []byte) bool {
	if len(raw) == 0 || !utf8.Valid(raw) {
		return false
	}
	allASCII := true
	for _, b := range raw {
		if b >= 0x80 {
			allASCII = false
			break
		}
	}
	if allASCII {
		return true
	}
	u := string(raw)
	if !serialUTF8LooksSuspicious(u) {
		// Valid UTF-8 Chinese/ASCII/punctuation is the common modern case;
		// GBK misreadings of those bytes often decode into Han gibberish too,
		// so don't compare raw scores unless the UTF-8 text itself looks odd.
		return true
	}
	return serialTextScore(u) > serialTextScore(decodeSerialGBK(raw))
}

// decodeSerialBytes decodes one complete serial chunk. Auto mode compares UTF-8
// and GBK interpretations so both old UTF-8 firmware and GBK firmware display
// Chinese correctly.
func decodeSerialBytes(raw []byte, mode string) string {
	if len(raw) == 0 {
		return ""
	}
	m := strings.ToUpper(strings.TrimSpace(mode))
	if isAutoSerialEncoding(mode) {
		if preferUTF8Serial(raw) {
			return string(raw)
		}
		return decodeSerialGBK(raw)
	}
	if strings.Contains(m, "GBK") {
		return decodeSerialGBK(raw)
	}
	if strings.Contains(m, "UTF-8") || strings.Contains(m, "UTF8") {
		if utf8.Valid(raw) {
			return string(raw)
		}
		return strings.ToValidUTF8(string(raw), "\uFFFD")
	}
	if preferUTF8Serial(raw) {
		return string(raw)
	}
	return decodeSerialGBK(raw)
}

// utf8IncompleteTail returns the byte count of a trailing incomplete UTF-8
// sequence, so a multi-byte character split across Read calls is not decoded
// prematurely.
func utf8IncompleteTail(raw []byte) int {
	if len(raw) == 0 || utf8.Valid(raw) {
		return 0
	}
	i := 0
	for i < len(raw) {
		if raw[i] < 0x80 {
			i++
			continue
		}
		r, size := utf8.DecodeRune(raw[i:])
		if r == utf8.RuneError && size == 1 {
			if !utf8.FullRune(raw[i:]) {
				return len(raw) - i
			}
			i++
			continue
		}
		i += size
	}
	return 0
}

// gbkIncompleteTail returns 1 if raw ends with an unpaired GBK lead byte.
func gbkIncompleteTail(raw []byte) int {
	i := 0
	for i < len(raw) {
		b := raw[i]
		if b >= 0x81 && b <= 0xFE {
			if i+1 >= len(raw) {
				return 1
			}
			nb := raw[i+1]
			if nb >= 0x40 && nb <= 0xFE && nb != 0x7F {
				i += 2
				continue
			}
		}
		i++
	}
	return 0
}

func serialIncompleteTail(raw []byte, mode string) int {
	if len(raw) == 0 {
		return 0
	}
	m := strings.ToUpper(strings.TrimSpace(mode))
	if isAutoSerialEncoding(mode) {
		if utf8.Valid(raw) {
			return 0
		}
		if tail := utf8IncompleteTail(raw); tail > 0 {
			prefix := raw[:len(raw)-tail]
			// Only treat the tail as an unfinished UTF-8 character when the
			// prefix itself looks like valid UTF-8 text. GBK bytes can also end
			// in byte values that resemble a UTF-8 lead byte.
			if utf8.Valid(prefix) && serialTextScore(string(prefix)) >= serialTextScore(decodeSerialGBK(prefix)) {
				return tail
			}
		}
		if gbkIncompleteTail(raw) > 0 {
			return 1
		}
		return 0
	}
	if strings.Contains(m, "GBK") {
		return gbkIncompleteTail(raw)
	}
	if strings.Contains(m, "UTF-8") || strings.Contains(m, "UTF8") {
		return utf8IncompleteTail(raw)
	}
	return 0
}

// SerialEOLBytes converts the UI line-ending option into bytes appended to
// transmitted data.
func SerialEOLBytes(choice string) []byte {
	switch choice {
	case "\\r\\n (CRLF)":
		return []byte("\r\n")
	case "\\n (LF)":
		return []byte("\n")
	case "\\r (CR)":
		return []byte("\r")
	default:
		return nil
	}
}

func trimSerialBuffer(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	return s[len(s)-limit:]
}

func (a *App) appendSerialData(chunk string) {
	if chunk == "" {
		return
	}
	a.serialData = trimSerialBuffer(a.serialData+chunk, serialLogLimit)
	a.serialRX += len(chunk)
}

func (a *App) appendSerialDecoded(chunk string, rawBytes int) {
	if chunk != "" {
		a.serialData = trimSerialBuffer(a.serialData+chunk, serialLogLimit)
	}
	a.serialRX += rawBytes
}

// appendSerialRaw consumes raw bytes read from the COM port, holds a split
// multi-byte character until the next read, decodes it (auto UTF-8/GBK) and
// appends readable text to the monitor.
func (a *App) appendSerialRaw(raw []byte) {
	if len(raw) == 0 {
		return
	}
	a.serialPending = append(a.serialPending, raw...)
	for len(a.serialPending) > 0 {
		hold := serialIncompleteTail(a.serialPending, a.serialEncoding)
		ready := len(a.serialPending) - hold
		if ready <= 0 {
			break
		}
		chunk := a.serialPending[:ready]
		text := decodeSerialBytes(chunk, a.serialEncoding)
		a.appendSerialDecoded(text, len(chunk))
		a.serialPending = append([]byte(nil), a.serialPending[ready:]...)
	}
	if len(a.serialPending) > 4096 {
		rest := a.serialPending
		a.serialPending = nil
		a.appendSerialDecoded(decodeSerialBytes(rest, a.serialEncoding), len(rest))
	}
}

func (a *App) appendSerialLog(line string) {
	if line == "" {
		return
	}
	if a.serialData != "" && !strings.HasSuffix(a.serialData, "\n") {
		a.serialData += "\n"
	}
	a.serialData = trimSerialBuffer(a.serialData+line+"\n", serialLogLimit)
}

func (a *App) refreshSerialPorts() {
	a.serialPorts = ListSerialPorts()
	if strings.TrimSpace(a.serialPort) == "" && len(a.serialPorts) > 0 {
		a.serialPort = a.serialPorts[0]
	}
}

func (a *App) openSerialDialog() {
	if issue := serialSupportIssue(); issue != "" {
		if isBrowserRuntime() {
			a.openBrowserUnsupportedDialog(browserUnsupportedSerial, issue)
			return
		}
		a.toast(issue)
		a.status = issue
		return
	}
	a.serialPanelOpen = true
	a.serialError = ""
	if strings.TrimSpace(a.serialEncoding) == "" {
		a.serialEncoding = "自动（UTF-8 / GBK）"
	}
	a.refreshSerialPorts()
}

func (a *App) closeSerialPort() {
	if a.serialDev != nil {
		_ = a.serialDev.Close()
		a.serialDev = nil
	}
	if a.serialConnected {
		a.serialConnected = false
	}
	a.serialPending = nil
}

func (a *App) openSerialPort() {
	if a.serialConnected || a.serialDev != nil {
		return
	}
	port := strings.TrimSpace(a.serialPort)
	if isBrowserRuntime() {
		// Web Serial chooses the device through the browser permission dialog,
		// so there is no COM port field to fill in.
		port = webSerialPortName
		a.serialPort = port
	} else if port == "" {
		a.serialError = "请输入或选择串口（例如 COM3）"
		return
	}
	baud, err := strconv.Atoi(strings.TrimSpace(a.serialBaud))
	if err != nil || baud <= 0 {
		a.serialError = "波特率无效：" + a.serialBaud
		return
	}
	dev, err := openSerialDevice(port, baud)
	if err != nil {
		a.serialError = "打开串口失败：" + err.Error()
		a.status = a.serialError
		return
	}
	a.serialDev = dev
	a.serialConnected = true
	a.serialError = ""
	if isBrowserRuntime() {
		a.status = "等待选择串口…"
		if hook, ok := dev.(serialOpenHookSetter); ok {
			hook.setOpenHook(func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if a.serialDev != dev {
						return
					}
					a.serialError = ""
					a.status = fmt.Sprintf("串口已打开：%s @ %d 8N1", port, baud)
					a.appendSerialLog(fmt.Sprintf("[打开串口 %s @ %d 8N1]", port, baud))
					a.redraw()
				})
			})
		}
	} else {
		a.status = fmt.Sprintf("串口已打开：%s @ %d 8N1", port, baud)
		a.appendSerialLog(fmt.Sprintf("[打开串口 %s @ %d 8N1]", port, baud))
	}
	go a.serialReadLoop(dev)
}

func (a *App) serialReadLoop(dev SerialDevice) {
	buf := make([]byte, 1024)
	for {
		n, err := dev.Read(buf)
		if n > 0 {
			raw := append([]byte(nil), buf[:n]...)
			if a.win != nil {
				a.win.Update(func() {
					if a.serialDev == dev {
						a.appendSerialRaw(raw)
					}
				})
			}
		}
		if err != nil {
			if a.win != nil {
				msg := err.Error()
				openFailed := strings.HasPrefix(msg, "打开串口失败：")
				if errors.Is(err, io.EOF) {
					msg = "串口已断开"
				}
				a.win.Update(func() {
					if a.serialDev == dev {
						a.closeSerialPort()
						if openFailed {
							a.serialError = msg
							a.appendSerialLog("[" + msg + "]")
						} else {
							a.serialError = "串口读取中断：" + msg
							a.appendSerialLog("[串口已断开] " + msg)
						}
						a.status = a.serialError
					}
				})
			}
			return
		}
	}
}

func (a *App) writeSerialInput() {
	if !a.serialConnected || a.serialDev == nil {
		a.serialError = "串口尚未打开"
		return
	}
	text := a.serialInput
	if text == "" && len(SerialEOLBytes(a.serialEOL)) == 0 {
		return
	}
	payload := append([]byte(text), SerialEOLBytes(a.serialEOL)...)
	n, err := a.serialDev.Write(payload)
	if err != nil {
		a.serialError = "发送失败：" + err.Error()
		a.appendSerialLog("[发送失败] " + err.Error())
		return
	}
	a.serialTX += n
	a.serialError = ""
	a.appendSerialLog(">> " + strings.TrimRight(string(payload), "\r\n"))
	if strings.TrimSpace(text) != "" {
		a.recordSerialRecent(text)
	}
	a.serialInput = ""
}

func (a *App) clearSerialLog() {
	a.serialData = ""
	a.serialPending = nil
	a.serialRX = 0
	a.serialTX = 0
	a.serialError = ""
}
