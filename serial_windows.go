//go:build windows

package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	serialPurgeTXClear = 0x0004
	serialPurgeRXClear = 0x0008
	serialFlagBinary   = 0x0001
	serialFlagDTR      = 0x0010 // DTR_CONTROL_ENABLE
	serialFlagRTS      = 0x1000 // RTS_CONTROL_ENABLE
)

type winSerial struct {
	handle    windows.Handle
	closeOnce sync.Once
	writeMu   sync.Mutex
}

func (p *winSerial) Read(buf []byte) (int, error) {
	var n uint32
	if err := windows.ReadFile(p.handle, buf, &n, nil); err != nil {
		return int(n), err
	}
	return int(n), nil
}

func (p *winSerial) Write(buf []byte) (int, error) {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	total := 0
	for total < len(buf) {
		var n uint32
		if err := windows.WriteFile(p.handle, buf[total:], &n, nil); err != nil {
			return total, err
		}
		if n == 0 {
			return total, errors.New("串口写入 0 字节")
		}
		total += int(n)
	}
	return total, nil
}

func (p *winSerial) Close() error {
	var err error
	p.closeOnce.Do(func() {
		_ = windows.PurgeComm(p.handle, serialPurgeRXClear|serialPurgeTXClear)
		err = windows.CloseHandle(p.handle)
	})
	return err
}

func serialSupportIssue() string { return "" }

func ListSerialPorts() []string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()
	names, err := key.ReadValueNames(-1)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	ports := make([]string, 0, len(names))
	for _, name := range names {
		val, _, err := key.GetStringValue(name)
		if err != nil {
			continue
		}
		val = strings.TrimSpace(val)
		if val == "" || seen[val] {
			continue
		}
		seen[val] = true
		ports = append(ports, val)
	}
	sort.Slice(ports, func(i, j int) bool {
		ni, ei := portNumber(ports[i])
		nj, ej := portNumber(ports[j])
		if ei == nil && ej == nil && ni != nj {
			return ni < nj
		}
		return ports[i] < ports[j]
	})
	return ports
}

func portNumber(port string) (int, error) {
	if len(port) > 3 && strings.EqualFold(port[:3], "COM") {
		return strconv.Atoi(port[3:])
	}
	return 0, errors.New("not a COM port")
}

func openSerialDevice(port string, baud int) (SerialDevice, error) {
	if baud <= 0 || baud > 12000000 {
		return nil, fmt.Errorf("无效波特率 %d", baud)
	}
	port = strings.TrimSpace(port)
	if port == "" {
		return nil, errors.New("串口名称为空")
	}
	path := `\\.\` + strings.TrimPrefix(port, `\\.\`)
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(pathPtr, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	cleanup := func(e error) (SerialDevice, error) {
		_ = windows.CloseHandle(handle)
		return nil, e
	}
	_ = windows.SetupComm(handle, 4096, 4096)
	var dcb windows.DCB
	if err := windows.GetCommState(handle, &dcb); err != nil {
		return cleanup(err)
	}
	dcb.DCBlength = uint32(unsafe.Sizeof(dcb))
	dcb.BaudRate = uint32(baud)
	dcb.ByteSize = 8
	dcb.Parity = 0   // NOPARITY
	dcb.StopBits = 0 // ONESTOPBIT
	dcb.Flags = serialFlagBinary | serialFlagDTR | serialFlagRTS
	if err := windows.SetCommState(handle, &dcb); err != nil {
		return cleanup(err)
	}
	timeouts := windows.CommTimeouts{
		ReadIntervalTimeout:         50,
		ReadTotalTimeoutMultiplier:  0,
		ReadTotalTimeoutConstant:    100,
		WriteTotalTimeoutMultiplier: 0,
		WriteTotalTimeoutConstant:   1000,
	}
	if err := windows.SetCommTimeouts(handle, &timeouts); err != nil {
		return cleanup(err)
	}
	_ = windows.PurgeComm(handle, serialPurgeRXClear|serialPurgeTXClear)
	return &winSerial{handle: handle}, nil
}
