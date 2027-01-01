//go:build !windows && !js

package main

import "errors"

func serialSupportIssue() string {
	return "当前环境不支持直接访问本机串口，请在桌面客户端中使用串口监视器"
}

func ListSerialPorts() []string { return nil }

func openSerialDevice(port string, baud int) (SerialDevice, error) {
	return nil, errors.New(serialSupportIssue())
}
