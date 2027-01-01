//go:build js

package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"syscall/js"
)

// serialSupportIssue reports whether the browser exposes Web Serial and is in
// a secure context. Chrome / Edge / Chromium expose navigator.serial only over
// HTTPS or localhost.
func serialSupportIssue() string {
	nav := js.Global().Get("navigator")
	if nav.Type() == js.TypeUndefined || nav.IsNull() {
		return "当前浏览器不支持 Web Serial 串口，请使用 Chrome / Edge 桌面浏览器"
	}
	serial := nav.Get("serial")
	if serial.Type() != js.TypeObject || serial.IsNull() || serial.Get("requestPort").Type() != js.TypeFunction {
		if secure := js.Global().Get("isSecureContext"); secure.Type() == js.TypeBoolean && !secure.Bool() {
			return "浏览器串口需要通过 HTTPS 或 localhost 打开（当前页面不是安全上下文）"
		}
		return "当前浏览器不支持 Web Serial 串口，请使用桌面版 Chrome / Edge（或其他 Chromium 内核浏览器）"
	}
	return ""
}

// ListSerialPorts returns no names in the browser: Web Serial deliberately
// hides COM port names until the user grants access through requestPort().
func ListSerialPorts() []string { return nil }

// openSerialDevice invokes the page's Web Serial bridge synchronously. The
// requestPort() call must happen inside the click handler's user activation;
// only the returned promise is awaited asynchronously in Read/Write.
func openSerialDevice(port string, baud int) (SerialDevice, error) {
	if issue := serialSupportIssue(); issue != "" {
		return nil, errors.New(issue)
	}
	fn := js.Global().Get("tilemcuSerialOpen")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("页面尚未加载浏览器串口支持，请刷新页面后重试")
	}
	promise := fn.Invoke(baud)
	d := &jsSerialDevice{
		openPromise: promise,
		writeCh:     make(chan []byte, 64),
		done:        make(chan struct{}),
	}
	go d.writeLoop()
	return d, nil
}

type jsSerialDevice struct {
	openPromise js.Value
	openOnce    sync.Once
	openErr     error
	openHook    func()
	openMu      sync.Mutex

	readMu  sync.Mutex
	pending []byte

	writeMu  sync.Mutex
	writeErr error
	closed   bool
	writeCh  chan []byte
	done     chan struct{}
	closeOne sync.Once
}

func (d *jsSerialDevice) setOpenHook(fn func()) {
	d.openMu.Lock()
	d.openHook = fn
	d.openMu.Unlock()
}

func (d *jsSerialDevice) ensureOpen() error {
	d.openOnce.Do(func() {
		if _, err := awaitBrowserPromise(d.openPromise); err != nil {
			msg := err.Error()
			if !strings.HasPrefix(msg, "打开串口失败") {
				msg = "打开串口失败：" + msg
			}
			d.openErr = errors.New(msg)
			return
		}
		d.openMu.Lock()
		hook := d.openHook
		d.openMu.Unlock()
		if hook != nil {
			hook()
		}
	})
	return d.openErr
}

func (d *jsSerialDevice) Read(buf []byte) (int, error) {
	if err := d.ensureOpen(); err != nil {
		return 0, err
	}
	d.readMu.Lock()
	defer d.readMu.Unlock()
	for {
		if len(d.pending) > 0 {
			n := copy(buf, d.pending)
			if n == len(d.pending) {
				d.pending = nil
			} else {
				d.pending = append([]byte(nil), d.pending[n:]...)
			}
			return n, nil
		}
		fn := js.Global().Get("tilemcuSerialRead")
		if fn.Type() != js.TypeFunction {
			return 0, errors.New("浏览器串口桥接不可用，请刷新页面后重试")
		}
		res, err := awaitBrowserPromise(fn.Invoke())
		if err != nil {
			return 0, err
		}
		if res.Type() != js.TypeObject || res.IsNull() {
			continue
		}
		if done := res.Get("done"); done.Type() == js.TypeBoolean && done.Bool() {
			return 0, io.EOF
		}
		data := res.Get("data")
		if data.Type() != js.TypeObject || data.IsNull() {
			continue
		}
		size := data.Get("length").Int()
		if size <= 0 {
			continue
		}
		chunk := make([]byte, size)
		copied := js.CopyBytesToGo(chunk, data)
		if copied <= 0 {
			continue
		}
		chunk = chunk[:copied]
		n := copy(buf, chunk)
		if n < len(chunk) {
			d.pending = append([]byte(nil), chunk[n:]...)
		}
		if n > 0 {
			return n, nil
		}
	}
}

func (d *jsSerialDevice) Write(buf []byte) (int, error) {
	if len(buf) == 0 {
		return 0, nil
	}
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	if d.closed {
		return 0, errors.New("串口已关闭")
	}
	if d.writeErr != nil {
		return 0, d.writeErr
	}
	payload := append([]byte(nil), buf...)
	select {
	case d.writeCh <- payload:
		return len(buf), nil
	case <-d.done:
		return 0, errors.New("串口已关闭")
	default:
		return 0, errors.New("串口发送队列已满，请稍后重试")
	}
}

func (d *jsSerialDevice) setWriteErr(err error) {
	d.writeMu.Lock()
	if d.writeErr == nil {
		d.writeErr = err
	}
	d.writeMu.Unlock()
}

func (d *jsSerialDevice) writeLoop() {
	for {
		select {
		case <-d.done:
			return
		case payload := <-d.writeCh:
			if err := d.ensureOpen(); err != nil {
				d.setWriteErr(err)
				continue
			}
			fn := js.Global().Get("tilemcuSerialWrite")
			if fn.Type() != js.TypeFunction {
				d.setWriteErr(errors.New("浏览器串口桥接不可用，请刷新页面后重试"))
				continue
			}
			arr := js.Global().Get("Uint8Array").New(len(payload))
			js.CopyBytesToJS(arr, payload)
			if _, err := awaitBrowserPromise(fn.Invoke(arr)); err != nil {
				d.setWriteErr(fmt.Errorf("串口发送失败：%w", err))
			}
		}
	}
}

func (d *jsSerialDevice) Close() error {
	d.closeOne.Do(func() {
		d.writeMu.Lock()
		d.closed = true
		close(d.done)
		d.writeMu.Unlock()
		if fn := js.Global().Get("tilemcuSerialClose"); fn.Type() == js.TypeFunction {
			fn.Invoke()
		}
	})
	return nil
}
