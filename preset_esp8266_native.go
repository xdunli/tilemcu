//go:build !js

package main

// ESP8266 原生网络示例模板库（esp8266.* 块 / Arduino WiFi 核心）。
// 与现有 AT 指令层模板（at.*，宿主 MCU 通过 UART 控制外挂 ESP-01S）和 ESP-IDF
// 模板（wifi.sta_connect / http.request，ESP32）完全独立，不改动任何已有模板。

const esp8266NativeChip = "ESP8266EX"
const esp8266NativeWiFiSSID = "TileMCU_WiFi"
const esp8266NativeWiFiPassword = "12345678"

type esp8266TemplateSpec struct {
	ID          string
	Name        string
	Badge       string
	Description string
	Variables   []VarDef
	Blocks      []Block
	Edges       []Edge
}

func esp8266NativeDemoSpecs() []esp8266TemplateSpec {
	chain := func(prefix string, ids ...string) []Edge {
		edges := make([]Edge, 0, len(ids))
		for i := 0; i+1 < len(ids); i++ {
			edges = append(edges, Edge{
				ID: prefix + string(rune('a'+i)), From: ids[i], FromPort: "out", To: ids[i+1], ToPort: "in",
			})
		}
		return edges
	}
	edge := func(id, from, fromPort, to, toPort string) Edge {
		return Edge{ID: id, From: from, FromPort: fromPort, To: to, ToPort: toPort}
	}
	blk := func(id, typ, label string, x, y float32, params map[string]string) Block {
		return Block{ID: id, Type: typ, Label: label, X: x, Y: y, Params: params}
	}

	all := make([]esp8266TemplateSpec, 0, 5)

	// 1. WiFi STA 连接 + 定时上报心跳（TCP 长连接）
	{
		b := []Block{
			blk("b1", "esp8266.wifi_connect", "ESP8266 原生：WiFi STA 连接路由器", 40, 40, map[string]string{
				"ssid": esp8266NativeWiFiSSID, "password": esp8266NativeWiFiPassword,
				"timeout_ms": "15000", "variable": "wifi_ok",
			}),
			blk("b2", "flow.if", "WiFi 已连接？", 300, 40, map[string]string{"condition": "wifi_ok == 1"}),
			blk("b3", "esp8266.tcp_connect", "连接 TCP 上报服务器 192.168.1.100:8888", 560, 40, map[string]string{
				"host": "192.168.1.100", "port": "8888", "timeout_ms": "5000", "variable": "tcp_ok",
			}),
			blk("b4", "flow.loop", "主循环：每 5 秒上报一次心跳", 40, 260, map[string]string{"condition": "1"}),
			blk("b5", "flow.delay", "等待 5000 ms", 300, 260, map[string]string{"ms": "5000"}),
			blk("b6", "flow.if", "TCP 仍在线？", 560, 260, map[string]string{"condition": "tcp_ok == 1"}),
			blk("b7", "esp8266.tcp_send", "发送心跳 ESP8266_HEARTBEAT", 820, 260, map[string]string{
				"data": "ESP8266_HEARTBEAT", "newline": "是", "variable": "tcp_tx_bytes",
			}),
		}
		e := append(chain("e", "b1", "b2", "b3"),
			edge("e4", "b2", "true", "b4", "in"),
			edge("e5", "b4", "body", "b5", "in"),
			edge("e6", "b5", "out", "b6", "in"),
			edge("e7", "b6", "true", "b7", "in"),
		)
		all = append(all, esp8266TemplateSpec{
			ID:          "esp8266-native-wifi-sta",
			Name:        "ESP8266 原生 WiFi STA 连接（Arduino WiFi + TCP 心跳）",
			Badge:       "ESP8266原生",
			Description: "ESP8266 作为主控的原生网络示例：使用 esp8266.wifi_connect（Arduino WiFi.begin）连接路由器，连接 TCP 服务器并周期发送心跳。与 at.wifi_join 的 UART AT 指令方式完全独立，导出 --target arduino 可直接用 esp8266:esp8266 核心编译。",
			Variables: []VarDef{
				{Name: "wifi_ok", Type: "int", Init: "0", Comment: "WiFi STA 连接结果 1=成功"},
				{Name: "tcp_ok", Type: "int", Init: "0", Comment: "TCP 服务器连接结果 1=成功"},
				{Name: "tcp_tx_bytes", Type: "int", Init: "0", Comment: "心跳发送字节数"},
			},
			Blocks: b, Edges: e,
		})
	}

	// 2. TCP 客户端上报
	{
		b := []Block{
			blk("b1", "esp8266.wifi_connect", "ESP8266 原生：WiFi STA 连接", 40, 40, map[string]string{
				"ssid": esp8266NativeWiFiSSID, "password": esp8266NativeWiFiPassword,
				"timeout_ms": "15000", "variable": "wifi_ok",
			}),
			blk("b2", "flow.if", "WiFi 已连接？", 300, 40, map[string]string{"condition": "wifi_ok == 1"}),
			blk("b3", "esp8266.tcp_connect", "连接 TCP 服务器 192.168.1.100:8888", 560, 40, map[string]string{
				"host": "192.168.1.100", "port": "8888", "timeout_ms": "5000", "variable": "tcp_ok",
			}),
			blk("b4", "flow.loop", "主循环：每 3 秒上报遥测", 40, 260, map[string]string{"condition": "1"}),
			blk("b5", "esp8266.tcp_send", "TCP 上报 sensor=esp8266;temp=25.6", 300, 260, map[string]string{
				"data": "sensor=esp8266;temp=25.6", "newline": "是", "variable": "tcp_tx_bytes",
			}),
			blk("b6", "flow.delay", "等待 3000 ms", 560, 260, map[string]string{"ms": "3000"}),
		}
		e := append(chain("e", "b1", "b2", "b3"),
			edge("e4", "b2", "true", "b4", "in"),
			edge("e5", "b4", "body", "b5", "in"),
			edge("e6", "b5", "out", "b6", "in"),
		)
		all = append(all, esp8266TemplateSpec{
			ID:          "esp8266-native-tcp-report",
			Name:        "ESP8266 原生 TCP 客户端上报（WiFiClient）",
			Badge:       "ESP8266原生",
			Description: "ESP8266 原生 / Arduino WiFi 示例：WiFi.begin 入网后通过 WiFiClient 连接 TCP 服务器并周期上报文本遥测，使用 esp8266.tcp_connect / esp8266.tcp_send 块，不经过 AT 串口指令。",
			Variables: []VarDef{
				{Name: "wifi_ok", Type: "int", Init: "0", Comment: "WiFi STA 连接结果 1=成功"},
				{Name: "tcp_ok", Type: "int", Init: "0", Comment: "TCP 连接结果 1=成功"},
				{Name: "tcp_tx_bytes", Type: "int", Init: "0", Comment: "TCP 发送字节数"},
			},
			Blocks: b, Edges: e,
		})
	}

	// 3. UDP 发送
	{
		b := []Block{
			blk("b1", "esp8266.wifi_connect", "ESP8266 原生：WiFi STA 连接", 40, 40, map[string]string{
				"ssid": esp8266NativeWiFiSSID, "password": esp8266NativeWiFiPassword,
				"timeout_ms": "15000", "variable": "wifi_ok",
			}),
			blk("b2", "flow.if", "WiFi 已连接？", 300, 40, map[string]string{"condition": "wifi_ok == 1"}),
			blk("b3", "flow.loop", "主循环：每 2 秒广播 UDP", 40, 260, map[string]string{"condition": "1"}),
			blk("b4", "esp8266.udp_send", "UDP 发送到 192.168.1.255:9999", 300, 260, map[string]string{
				"host": "192.168.1.255", "port": "9999", "data": "esp8266 udp telemetry", "variable": "udp_ok",
			}),
			blk("b5", "flow.delay", "等待 2000 ms", 560, 260, map[string]string{"ms": "2000"}),
		}
		e := append(chain("e", "b1", "b2"),
			edge("e3", "b2", "true", "b3", "in"),
			edge("e4", "b3", "body", "b4", "in"),
			edge("e5", "b4", "out", "b5", "in"),
		)
		all = append(all, esp8266TemplateSpec{
			ID:          "esp8266-native-udp-send",
			Name:        "ESP8266 原生 UDP 广播发送（WiFiUDP）",
			Badge:       "ESP8266原生",
			Description: "ESP8266 原生 / Arduino WiFi 示例：WiFi.begin 入网后使用 WiFiUDP 周期向局域网广播地址发送 UDP 遥测帧，对应 esp8266.udp_send 块，与 AT 透传方式独立。",
			Variables: []VarDef{
				{Name: "wifi_ok", Type: "int", Init: "0", Comment: "WiFi STA 连接结果 1=成功"},
				{Name: "udp_ok", Type: "int", Init: "0", Comment: "UDP 发送结果 1=成功"},
			},
			Blocks: b, Edges: e,
		})
	}

	// 4. HTTP GET / POST
	{
		b := []Block{
			blk("b1", "esp8266.wifi_connect", "ESP8266 原生：WiFi STA 连接", 40, 40, map[string]string{
				"ssid": esp8266NativeWiFiSSID, "password": esp8266NativeWiFiPassword,
				"timeout_ms": "15000", "variable": "wifi_ok",
			}),
			blk("b2", "flow.if", "WiFi 已连接？", 300, 40, map[string]string{"condition": "wifi_ok == 1"}),
			blk("b3", "esp8266.http_request", "HTTP GET 获取状态", 560, 40, map[string]string{
				"method": "GET", "url": "http://192.168.1.100/api/status", "body": "",
				"timeout_ms": "10000", "save_to": "http_resp", "variable": "http_ok",
			}),
			blk("b4", "esp8266.http_request", "HTTP POST 上报 JSON 数据", 820, 40, map[string]string{
				"method": "POST", "url": "http://192.168.1.100/api/report",
				"body": "{\"device\":\"esp8266\",\"temp\":25}", "timeout_ms": "10000",
				"save_to": "http_resp", "variable": "http_ok",
			}),
			blk("b5", "flow.loop", "主循环：每 10 秒 POST 上报", 40, 260, map[string]string{"condition": "1"}),
			blk("b6", "flow.delay", "等待 10000 ms", 300, 260, map[string]string{"ms": "10000"}),
			blk("b7", "esp8266.http_request", "HTTP POST 周期上报", 560, 260, map[string]string{
				"method": "POST", "url": "http://192.168.1.100/api/report",
				"body": "{\"device\":\"esp8266\",\"temp\":25}", "timeout_ms": "10000",
				"save_to": "http_resp", "variable": "http_ok",
			}),
		}
		e := append(chain("e", "b1", "b2", "b3", "b4"),
			edge("e5", "b2", "true", "b5", "in"),
			edge("e6", "b5", "body", "b6", "in"),
			edge("e7", "b6", "out", "b7", "in"),
		)
		all = append(all, esp8266TemplateSpec{
			ID:          "esp8266-native-http-client",
			Name:        "ESP8266 原生 HTTP GET/POST 客户端（ESP8266HTTPClient）",
			Badge:       "ESP8266原生",
			Description: "ESP8266 原生 / Arduino WiFi 示例：WiFi.begin 入网后使用 ESP8266HTTPClient 发起 HTTP GET 与 POST（JSON 正文），响应存入 http_resp 缓冲区；HTTPS 时自动切换 WiFiClientSecure，复用 esp8266.http_request 块。",
			Variables: []VarDef{
				{Name: "wifi_ok", Type: "int", Init: "0", Comment: "WiFi STA 连接结果 1=成功"},
				{Name: "http_ok", Type: "int", Init: "0", Comment: "HTTP 请求结果 1=2xx 成功"},
			},
			Blocks: b, Edges: e,
		})
	}

	// 5. MQTT 发布（极简 MQTT 3.1.1 PUBLISH 帧，无外部库）
	{
		b := []Block{
			blk("b1", "esp8266.wifi_connect", "ESP8266 原生：WiFi STA 连接", 40, 40, map[string]string{
				"ssid": esp8266NativeWiFiSSID, "password": esp8266NativeWiFiPassword,
				"timeout_ms": "15000", "variable": "wifi_ok",
			}),
			blk("b2", "flow.if", "WiFi 已连接？", 300, 40, map[string]string{"condition": "wifi_ok == 1"}),
			blk("b3", "flow.loop", "主循环：每 5 秒发布 MQTT 消息", 40, 260, map[string]string{"condition": "1"}),
			blk("b4", "esp8266.mqtt_publish", "MQTT 3.1.1 PUBLISH 到 tilemcu/esp8266/telemetry", 300, 260, map[string]string{
				"broker": "broker.hivemq.com", "port": "1883", "client_id": "tilemcu_esp8266",
				"topic": "tilemcu/esp8266/telemetry", "payload": "{\"device\":\"esp8266\",\"temp\":25}",
				"variable": "mqtt_ok",
			}),
			blk("b5", "flow.delay", "等待 5000 ms", 560, 260, map[string]string{"ms": "5000"}),
		}
		e := append(chain("e", "b1", "b2"),
			edge("e3", "b2", "true", "b3", "in"),
			edge("e4", "b3", "body", "b4", "in"),
			edge("e5", "b4", "out", "b5", "in"),
		)
		all = append(all, esp8266TemplateSpec{
			ID:          "esp8266-native-mqtt-publish",
			Name:        "ESP8266 原生 MQTT 发布（手写 MQTT 3.1.1 PUBLISH）",
			Badge:       "ESP8266原生",
			Description: "ESP8266 原生 / Arduino WiFi 示例：WiFi.begin 入网后由 WiFiClient 手写极简 MQTT 3.1.1 CONNECT/CONNACK/PUBLISH 帧发布遥测，无需 PubSubClient 等外部依赖，对应 esp8266.mqtt_publish 块。",
			Variables: []VarDef{
				{Name: "wifi_ok", Type: "int", Init: "0", Comment: "WiFi STA 连接结果 1=成功"},
				{Name: "mqtt_ok", Type: "int", Init: "0", Comment: "MQTT 发布结果 1=成功"},
			},
			Blocks: b, Edges: e,
		})
	}

	return all
}

// buildESP8266NativeProject builds the template graph with the project's
// default Arduino IDE export target and ESP8266EX chip.
func buildESP8266NativeProject(spec esp8266TemplateSpec) *Project {
	p := NewProject(spec.ID, esp8266NativeChip)
	p.Description = spec.Description
	p.Settings.TargetPlatform = "arduino"
	p.Variables = append([]VarDef{}, spec.Variables...)
	r := p.Main()
	idByBlock := map[string]string{}
	for _, b := range spec.Blocks {
		cp := b
		cp.ID = ""
		added := p.AddBlock(r, cp.Type, cp.X, cp.Y)
		if added == nil {
			continue
		}
		added.Label = cp.Label
		for k, v := range cp.Params {
			added.Params[k] = v
		}
		idByBlock[cp.ID] = added.ID
	}
	for _, e := range spec.Edges {
		from, to := idByBlock[e.From], idByBlock[e.To]
		if from != "" && to != "" {
			p.AddEdge(r, from, e.FromPort, to, e.ToPort)
		}
	}
	p.NormalizeVariables()
	p.AutoLayoutAll()
	return p
}

func init() {
	specs := esp8266NativeDemoSpecs()
	for _, spec := range specs {
		s := spec
		presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
			ID:          s.ID,
			Name:        s.Name,
			Category:    TemplateCategoryProjects,
			Badge:       s.Badge,
			Chip:        esp8266NativeChip,
			Description: s.Description,
			Build:       func() *Project { return buildESP8266NativeProject(s) },
		})
	}
}
