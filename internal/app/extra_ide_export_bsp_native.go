//go:build !js

package app

func esp8266ComponentBSPForExport(p *Project) string {
	return esp8266ArduinoComponentBSP(p)
}

func stm32ArduinoBSPForExport(content string) string {
	return adaptSTM32ArduinoBSP(content)
}
