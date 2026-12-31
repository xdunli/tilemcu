package main

import (
	"fmt"
	"strconv"
	"strings"
)

// SerialDevice is the tiny platform abstraction used by the serial monitor.
type SerialDevice interface {
	Read(buf []byte) (int, error)
	Write(buf []byte) (int, error)
	Close() error
}

const serialLogLimit = 64000

func SerialBaudOptions() []string {
	return []string{"9600", "19200", "38400", "57600", "115200", "230400", "460800", "921600"}
}

func SerialEOLOptions() []string {
	return []string{"无追加", "\\r\\n (CRLF)", "\\n (LF)", "\\r (CR)"}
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
	a.serialPanelOpen = true
	a.serialError = ""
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
}

func (a *App) openSerialPort() {
	if a.serialConnected || a.serialDev != nil {
		return
	}
	port := strings.TrimSpace(a.serialPort)
	if port == "" {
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
	a.status = fmt.Sprintf("串口已打开：%s @ %d 8N1", port, baud)
	a.appendSerialLog(fmt.Sprintf("[打开串口 %s @ %d 8N1]", port, baud))
	go a.serialReadLoop(dev)
}

func (a *App) serialReadLoop(dev SerialDevice) {
	buf := make([]byte, 1024)
	for {
		n, err := dev.Read(buf)
		if n > 0 {
			chunk := string(buf[:n])
			if a.win != nil {
				a.win.Update(func() {
					if a.serialDev == dev {
						a.appendSerialData(chunk)
					}
				})
			}
		}
		if err != nil {
			if a.win != nil {
				msg := err.Error()
				a.win.Update(func() {
					if a.serialDev == dev {
						a.closeSerialPort()
						a.serialError = "串口读取中断：" + msg
						a.appendSerialLog("[串口已断开] " + msg)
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
	a.serialInput = ""
}

func (a *App) clearSerialLog() {
	a.serialData = ""
	a.serialRX = 0
	a.serialTX = 0
	a.serialError = ""
}
