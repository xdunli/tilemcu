package app

import (
	"fmt"
	"strings"
)

// buildESP8266BlockDefs defines the ESP8266 native network layer.
//
// IMPORTANT — distinction from the other two network layers (all kept intact):
//   - at.* (blocks_native.go / module_drivers_uart.go): AT commands sent over UART
//     from a host MCU (STM32/8051) to an external ESP-01S / 4G module.
//   - wifi.sta_connect / http.request / wifimesh.* (blocks_esp_idf.go): native
//     ESP-IDF APIs targeting ESP32 chips.
//   - esp8266.* (this file): ESP8266 as the main MCU, built with the Arduino
//     esp8266 core (ESP8266WiFi / WiFiClient / WiFiUDP / ESP8266HTTPClient),
//     emitted as tile_esp8266_* and implemented by the ESP8266 Arduino BSP.
//
// These blocks emit portable C calls declared in tile_esp8266_port.h; host
// builds use the shared stubs while --target arduino provides realWiFi.begin,
// socket and MQTT PUBLISH implementations (see esp8266_arduino_runtime.go).
func buildESP8266BlockDefs() []*BlockDef {
	ioIn, ioOut := inOut()
	return []*BlockDef{
		{
			Type: "esp8266.wifi_connect", Name: "WiFi STA 连接（ESP8266 原生 / Arduino WiFi）", Category: CatPeripheral, Accent: "blue",
			Description: "ESP8266 原生 / Arduino WiFi：作为主控调用 WiFi.begin 连接路由器并等待获取 IP（与 AT 层 at.wifi_join 的 UART AT 指令、ESP-IDF 层 wifi.sta_connect 均不同）。结果变量 1=已连接、0=超时。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "ssid", Label: "WiFi 名称 (SSID)", Kind: "text", Default: "TileMCU_WiFi"},
				{Key: "password", Label: "WiFi 密码", Kind: "text", Default: "12345678"},
				{Key: "timeout_ms", Label: "连接超时 (ms)", Kind: "number", Default: "15000"},
				{Key: "variable", Label: "结果变量（1=已连接）", Kind: "variable", Default: "wifi_ok"},
			},
			CodeTemplate: "wifi_ok = tile_esp8266_wifi_connect(ssid, password, timeout_ms);",
		},
		{
			Type: "esp8266.tcp_connect", Name: "TCP 客户端连接（ESP8266 原生 / Arduino WiFi）", Category: CatPeripheral, Accent: "blue",
			Description: "ESP8266 原生 / Arduino WiFi：使用 WiFiClient 连接 TCP 服务器并保持长连接；结果变量 1=连接成功、0=失败。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "host", Label: "服务器地址 / 域名", Kind: "text", Default: "192.168.1.100", Important: true},
				{Key: "port", Label: "服务器端口", Kind: "number", Default: "8888"},
				{Key: "timeout_ms", Label: "连接超时 (ms)", Kind: "number", Default: "5000"},
				{Key: "variable", Label: "结果变量（1=已连接）", Kind: "variable", Default: "tcp_ok"},
			},
			CodeTemplate: "tcp_ok = tile_esp8266_tcp_connect(host, port, timeout_ms);",
		},
		{
			Type: "esp8266.tcp_send", Name: "TCP 发送数据（ESP8266 原生 / Arduino WiFi）", Category: CatPeripheral, Accent: "blue",
			Description: "ESP8266 原生 / Arduino WiFi：通过已连接的 WiFiClient 发送文本数据（可带换行）；结果变量为已写入字节数，-1 表示未连接或写入失败（含部分写）。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "data", Label: "发送内容", Kind: "text", Default: "hello from esp8266", Important: true},
				{Key: "newline", Label: "追加换行", Kind: "select", Default: "是", Options: []string{"是", "否"}},
				{Key: "variable", Label: "结果变量（字节数）", Kind: "variable", Default: "tcp_sent"},
			},
			CodeTemplate: "tcp_sent = tile_esp8266_tcp_send(data, newline);",
		},
		{
			Type: "esp8266.udp_send", Name: "UDP 发送（ESP8266 原生 / Arduino WiFi）", Category: CatPeripheral, Accent: "blue",
			Description: "ESP8266 原生 / Arduino WiFi：使用 WiFiUDP 向目标主机端口发送一帧 UDP 数据；结果变量 1=发送成功、0=失败。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "host", Label: "目标地址 / 广播地址", Kind: "text", Default: "192.168.1.255", Important: true},
				{Key: "port", Label: "目标端口", Kind: "number", Default: "9999"},
				{Key: "data", Label: "发送内容", Kind: "text", Default: "esp8266 udp telemetry", Important: true},
				{Key: "variable", Label: "结果变量（1=成功）", Kind: "variable", Default: "udp_ok"},
			},
			CodeTemplate: "udp_ok = tile_esp8266_udp_send(host, port, data);",
		},
		{
			Type: "esp8266.http_request", Name: "HTTP 请求（ESP8266 原生 / Arduino WiFi）", Category: CatPeripheral, Accent: "blue",
			Description: "ESP8266 原生 / Arduino WiFi：使用 ESP8266HTTPClient + WiFiClient 发起 GET/POST 请求，响应正文写入缓冲区；HTTPS 自动切换 WiFiClientSecure 并调用 setInsecure() 跳过证书校验（有中间人风险，仅适用于可信网络/嵌入式无根证书环境）。结果变量 1=HTTP 2xx 成功。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "method", Label: "方法", Kind: "select", Default: "GET", Options: []string{"GET", "POST"}},
				{Key: "url", Label: "请求 URL", Kind: "text", Default: "http://192.168.1.100/api/report", Important: true},
				{Key: "body", Label: "请求正文 (POST)", Kind: "text", Default: ""},
				{Key: "timeout_ms", Label: "超时 (ms)", Kind: "number", Default: "10000"},
				{Key: "save_to", Label: "响应缓冲区", Kind: "text", Default: "http_resp"},
				{Key: "variable", Label: "结果变量（1=成功）", Kind: "variable", Default: "http_ok"},
				{Key: "status_var", Label: "HTTP 状态码变量（可选）", Kind: "text", Default: ""},
			},
			CodeTemplate: "http_ok = tile_esp8266_http_request(method, url, body, timeout_ms, http_resp, sizeof(http_resp));",
		},
		{
			Type: "esp8266.mqtt_publish", Name: "MQTT 发布（ESP8266 原生 / Arduino WiFi）", Category: CatPeripheral, Accent: "blue",
			Description: "ESP8266 原生 / Arduino WiFi：使用 ESP8266WiFi + WiFiClient 手写极简 MQTT 3.1.1 CONNECT/PUBLISH 帧，无外部库依赖；QoS0 发布 topic/payload。结果变量 1=成功。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "broker", Label: "Broker 地址", Kind: "text", Default: "broker.hivemq.com", Important: true},
				{Key: "port", Label: "Broker 端口", Kind: "number", Default: "1883"},
				{Key: "client_id", Label: "Client ID", Kind: "text", Default: "tilemcu_esp8266"},
				{Key: "topic", Label: "MQTT Topic", Kind: "text", Default: "tilemcu/esp8266/telemetry", Important: true},
				{Key: "payload", Label: "消息内容 (Payload)", Kind: "text", Default: "{\"temp\":25}", Important: true},
				{Key: "variable", Label: "结果变量（1=成功）", Kind: "variable", Default: "mqtt_ok"},
			},
			CodeTemplate: "mqtt_ok = tile_esp8266_mqtt_publish(broker, port, client_id, topic, payload);",
		},
	}
}

var esp8266BlockTypes = map[string]bool{
	"esp8266.wifi_connect": true,
	"esp8266.tcp_connect":  true,
	"esp8266.tcp_send":     true,
	"esp8266.udp_send":     true,
	"esp8266.http_request": true,
	"esp8266.mqtt_publish": true,
}

func isESP8266BlockType(typ string) bool {
	return esp8266BlockTypes[typ]
}

// emitESP8266Block emits one ESP8266 native (Arduino WiFi) block. Called from
// the main codegen switch; shared "out" port chaining runs afterwards.
func emitESP8266Block(out *strings.Builder, g *genCtx, b *Block, pad string) {
	switch b.Type {
	case "esp8266.wifi_connect":
		v := g.addVar(firstNonEmpty(b.Params["variable"], "wifi_ok"))
		fmt.Fprintf(out, "%s%s = tile_esp8266_wifi_connect(%s, %s, %d);\n", pad, v,
			cStringLit(firstNonEmpty(b.Params["ssid"], "TileMCU_WiFi")),
			cStringLit(b.Params["password"]), cIntValue(b.Params["timeout_ms"], 15000))

	case "esp8266.tcp_connect":
		v := g.addVar(firstNonEmpty(b.Params["variable"], "tcp_ok"))
		fmt.Fprintf(out, "%s%s = tile_esp8266_tcp_connect(%s, %d, %d);\n", pad, v,
			cStringLit(firstNonEmpty(b.Params["host"], "192.168.1.100")),
			cIntValue(b.Params["port"], 8888), cIntValue(b.Params["timeout_ms"], 5000))

	case "esp8266.tcp_send":
		v := g.addVar(firstNonEmpty(b.Params["variable"], "tcp_sent"))
		nl := 0
		if strings.TrimSpace(b.Params["newline"]) != "否" {
			nl = 1
		}
		fmt.Fprintf(out, "%s%s = tile_esp8266_tcp_send(%s, %d);\n", pad, v,
			cStringLit(firstNonEmpty(b.Params["data"], "")), nl)

	case "esp8266.udp_send":
		v := g.addVar(firstNonEmpty(b.Params["variable"], "udp_ok"))
		fmt.Fprintf(out, "%s%s = tile_esp8266_udp_send(%s, %d, %s);\n", pad, v,
			cStringLit(firstNonEmpty(b.Params["host"], "192.168.1.255")),
			cIntValue(b.Params["port"], 9999), cStringLit(firstNonEmpty(b.Params["data"], "")))

	case "esp8266.http_request":
		method := strings.ToUpper(strings.TrimSpace(b.Params["method"]))
		if method != "GET" {
			method = "POST"
		}
		resp := g.addBufferSized(firstNonEmpty(b.Params["save_to"], "http_resp"), 1024)
		if resp == "" {
			resp = g.addBuffer("http_resp")
		}
		ok := g.addVar(firstNonEmpty(b.Params["variable"], "http_ok"))
		fmt.Fprintf(out, "%s%s = tile_esp8266_http_request(%s, %s, %s, %d, %s, (int)sizeof(%s));\n",
			pad, ok, cStringLit(method), cStringLit(firstNonEmpty(b.Params["url"], "http://192.168.1.100/api/report")),
			cStringLit(b.Params["body"]), cIntValue(b.Params["timeout_ms"], 10000), resp, resp)
		if status := strings.TrimSpace(b.Params["status_var"]); status != "" && isCIdentifier(status) {
			fmt.Fprintf(out, "%sint %s = tile_esp8266_http_last_status();\n", pad, cVarName(status))
		}

	case "esp8266.mqtt_publish":
		v := g.addVar(firstNonEmpty(b.Params["variable"], "mqtt_ok"))
		fmt.Fprintf(out, "%s%s = tile_esp8266_mqtt_publish(%s, %d, %s, %s, %s);\n", pad, v,
			cStringLit(firstNonEmpty(b.Params["broker"], "broker.hivemq.com")),
			cIntValue(b.Params["port"], 1883),
			cStringLit(firstNonEmpty(b.Params["client_id"], "tilemcu_esp8266")),
			cStringLit(firstNonEmpty(b.Params["topic"], "tilemcu/esp8266/telemetry")),
			cStringLit(firstNonEmpty(b.Params["payload"], "")))
	}
}
