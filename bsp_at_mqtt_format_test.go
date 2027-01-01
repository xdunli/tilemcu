package main

import (
	"os"
	"strings"
	"testing"
)

// ESP-AT 官方 MQTT 发布格式：
// AT+MQTTPUB=<LinkID>,<"topic">,<"data">,<qos>,<retain>
// 参考 https://docs.espressif.com/projects/esp-at/en/latest/esp32/AT_Command_Set/MQTT_AT_Commands.html
func TestBSPMQTTPublishUsesOfficialESPATFormat(t *testing.T) {
	for _, path := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		src := string(raw)
		if !strings.Contains(src, "AT+MQTTPUB=0,") {
			t.Errorf("%s: bsp_at_mqtt_publish 缺少 ESP-AT LinkID 0 前缀", path)
		}
		if strings.Contains(src, `AT+MQTTPUB=\"`) {
			t.Errorf("%s: bsp_at_mqtt_publish 仍使用缺少 LinkID 的旧 AT+MQTTPUB=\\\" 格式", path)
		}
		if strings.Contains(src, "parts[0] = \"AT+MQTTPUB=\"") {
			t.Errorf("%s: bsp_at_mqtt_publish 仍使用未加引号的旧格式", path)
		}
	}
}