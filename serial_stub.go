//go:build !windows

package main

import "errors"

func ListSerialPorts() []string { return nil }

func openSerialDevice(port string, baud int) (SerialDevice, error) {
	return nil, errors.New("当前平台或浏览器版不支持直接访问本机串口，请使用 Windows 桌面版")
}
