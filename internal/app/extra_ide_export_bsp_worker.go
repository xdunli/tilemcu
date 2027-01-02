//go:build ide_writer_worker

package app

// Populated from WriterRequest by ide_writer_worker_main.go. The codegen
// worker precomputes these strings with the full Project model and BSP
// templates available there.
var (
	workerESP8266ComponentBSP string
	workerSTM32ArduinoBSP     string
)

func esp8266ComponentBSPForExport(p *Project) string {
	return workerESP8266ComponentBSP
}

func stm32ArduinoBSPForExport(content string) string {
	if workerSTM32ArduinoBSP != "" {
		return workerSTM32ArduinoBSP
	}
	return content
}
