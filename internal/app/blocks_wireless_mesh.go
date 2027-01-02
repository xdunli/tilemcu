package app

func wirelessModuleParam(cat string) ParamDef {
	return ParamDef{Key: "module", Label: "模块型号", Kind: "module", ModuleCat: cat, Default: "Ra-01"}
}

func wirelessInstanceParam() ParamDef {
	return ParamDef{Key: "instance", Label: "实例名（同型号多模块区分）", Kind: "text", Default: "", Placeholder: "如 node_a / node_b", Help: "同型号接多个模块时必填不同实例名；多个模块共享 SPI 总线、各自独立 CS。留空会按顺序自动生成。"}
}

// buildWirelessMeshBlockDefs defines blocks for LoRa Mesh, LoRa + WiFi gateway,
// ESP-WIFI-MESH and ESP-BLE-MESH. They are kept in a dedicated file so the
// wireless networking capability is discoverable and testable as one unit.
func buildWirelessMeshBlockDefs() []*BlockDef {
	ioIn, ioOut := inOut()
	defs := []*BlockDef{}
	add := func(d *BlockDef) {
		if d.Inputs == nil {
			d.Inputs = ioIn
		}
		if d.Outputs == nil {
			d.Outputs = ioOut
		}
		if d.Accent == "" {
			d.Accent = "blue"
		}
		defs = append(defs, d)
	}

	// ---------------- LoRa Mesh（任意 SPI LoRa 模组） ----------------
	add(&BlockDef{
		Type: "lora.mesh_init", Name: "LoRa Mesh 组网初始化", Category: "无线模块", ModuleOnly: "lora",
		Description: "在已配置的任意 LoRa 模组（Ra-01/02/05 等全系列）上启用轻量多跳 Mesh 协议：设置本机节点号、最大跳数、是否自动中继与发送后等待时间。同一频段、同一 LoRa 参数且相同 Mesh 网络内的节点可自动多跳转发。",
		Params: []ParamDef{
			wirelessModuleParam("lora"),
			wirelessInstanceParam(),
			{Key: "node_id", Label: "本机节点号 (1-65534)", Kind: "text", Default: "1", Help: "每个节点必须唯一；65535 为广播保留地址。支持变量表达式"},
			{Key: "max_hops", Label: "最大跳数 TTL", Kind: "number", Default: "3", Help: "1-8，值越大覆盖越远但占用信道越久"},
			{Key: "relay", Label: "自动中继转发", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "tx_wait_ms", Label: "发送后等待 (ms)", Kind: "number", Default: "120", Help: "等待射频发完再切回接收；SF 越大或包越长应适当增大（例如 SF12 可用 1200）"},
			{Key: "variable", Label: "初始化结果变量", Kind: "variable", Default: "mesh_ok"},
		},
		CodeTemplate: "mesh_ok = tile_lora_mesh_init(inst, 1, 3, 1, 120);",
	})
	add(&BlockDef{
		Type: "lora.mesh_send", Name: "LoRa Mesh 发送数据", Category: "无线模块", ModuleOnly: "lora",
		Description: "按 Mesh 协议发送数据到指定节点或广播（目标填 65535）。支持固定文本、带变量的格式化文本（%d/%s 等）或已有字符串缓冲区变量；可选需要 ACK 应答。",
		Params: []ParamDef{
			wirelessModuleParam("lora"),
			wirelessInstanceParam(),
			{Key: "dest", Label: "目标节点号（65535=广播）", Kind: "text", Default: "65535", Help: "填节点号，或填已声明变量名实现动态目标"},
			{Key: "data_mode", Label: "数据内容模式", Kind: "select", Default: "固定文本", Options: []string{"固定文本", "格式化文本", "变量缓冲区"}},
			{Key: "payload", Label: "发送内容 / 格式 / 缓冲区变量", Kind: "text", Default: "hello mesh", Help: "格式化文本模式支持 %d/%s 等占位符；变量缓冲区模式填写 char 数组变量名"},
			{Key: "args", Label: "格式参数（逗号分隔）", Kind: "text", Default: "", Placeholder: "例如 node_id, sensor_value"},
			{Key: "want_ack", Label: "需要 ACK 应答", Kind: "select", Default: "不需要", Options: []string{"不需要", "需要"}},
			{Key: "timeout_ms", Label: "ACK 等待超时 (ms)", Kind: "number", Default: "1500"},
			{Key: "variable", Label: "发送结果变量", Kind: "variable", Default: "mesh_sent"},
		},
		CodeTemplate: "mesh_sent = tile_lora_mesh_send(inst, 65535, (const uint8_t*)\"hello mesh\", 10, 0, 1500);",
	})
	add(&BlockDef{
		Type: "lora.mesh_poll", Name: "LoRa Mesh 轮询接收 / 中继", Category: "无线模块", ModuleOnly: "lora",
		Description: "轮询一次射频接收并自动完成去重、ACK 应答与多跳中继。若数据发给本机或广播，则结果变量为 1，并把负载、来源节点、跳数和 RSSI 写入指定变量。需在主循环中反复调用。",
		Params: []ParamDef{
			wirelessModuleParam("lora"),
			wirelessInstanceParam(),
			{Key: "variable", Label: "收到本机数据变量 (1=收到)", Kind: "variable", Default: "mesh_got"},
			{Key: "payload_var", Label: "负载保存到缓冲区变量", Kind: "variable", Default: "mesh_msg"},
			{Key: "src_var", Label: "来源节点保存到", Kind: "variable", Default: "mesh_from"},
			{Key: "hops_var", Label: "跳数保存到", Kind: "variable", Default: "mesh_hops"},
			{Key: "rssi_var", Label: "RSSI 保存到", Kind: "variable", Default: "mesh_rssi"},
		},
		CodeTemplate: "mesh_got = tile_lora_mesh_poll(inst);",
	})
	add(&BlockDef{
		Type: "lora.mesh_read", Name: "LoRa Mesh 读取状态 / 统计", Category: "无线模块", ModuleOnly: "lora",
		Description: "读取 LoRa Mesh 运行状态或统计值（最近来源、目标、跳数、RSSI、SNR、收发/中继/丢弃计数等）到变量，便于串口打印或界面显示。",
		Params: []ParamDef{
			wirelessModuleParam("lora"),
			wirelessInstanceParam(),
			{Key: "field", Label: "读取项目", Kind: "select", Default: "接收计数", Options: []string{
				"本机节点号", "最近来源节点", "最近目标节点", "最近跳数", "最近序号", "最近负载长度",
				"最近 RSSI", "最近 SNR", "接收计数", "中继计数", "丢弃计数", "发送计数", "ACK 计数",
			}},
			{Key: "variable", Label: "结果保存到变量", Kind: "variable", Default: "mesh_value"},
		},
		CodeTemplate: "mesh_value = tile_lora_mesh_read(inst, 8);",
	})

	// ---------------- LoRa + WiFi 网关（STM32 + LoRa + AT WiFi） ----------------
	add(&BlockDef{
		Type: "gateway.lora_wifi_init", Name: "LoRa+WiFi 网关初始化", Category: "无线模块", ModuleOnly: "lora",
		Description: "用任意 LoRa 模组接收 Mesh 节点数据，并通过串口 AT WiFi 模组（ESP8266/ESP32 AT 等）把数据上报到 MQTT 或 TCP 服务器。初始化 WiFi 连接、MQTT/TCP 链路和 LoRa Mesh 网关节点。",
		Params: []ParamDef{
			wirelessModuleParam("lora"),
			wirelessInstanceParam(),
			{Key: "uart_instance", Label: "AT WiFi 串口实例", Kind: "select", Dynamic: "uart", Default: "USART2"},
			{Key: "ssid", Label: "WiFi 名称 SSID", Kind: "text", Default: "TileMCU_WiFi"},
			{Key: "password", Label: "WiFi 密码", Kind: "text", Default: "12345678"},
			{Key: "wifi_timeout_ms", Label: "WiFi 连接超时 (ms)", Kind: "number", Default: "15000"},
			{Key: "uplink", Label: "上行协议", Kind: "select", Default: "MQTT", Options: []string{"MQTT", "TCP"}},
			{Key: "host", Label: "服务器 / Broker 地址", Kind: "text", Default: "broker.emqx.io"},
			{Key: "port", Label: "端口", Kind: "number", Default: "1883"},
			{Key: "topic", Label: "MQTT 主题 Topic", Kind: "text", Default: "tilemcu/gateway/uplink"},
			{Key: "client_id", Label: "MQTT Client ID", Kind: "text", Default: "tilemcu-gateway"},
			{Key: "node_id", Label: "网关节点号", Kind: "text", Default: "1", Help: "LoRa 节点需把目标节点设为此值"},
			{Key: "max_hops", Label: "最大跳数 TTL", Kind: "number", Default: "3"},
			{Key: "relay", Label: "自动中继转发", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "tx_wait_ms", Label: "发送后等待 (ms)", Kind: "number", Default: "120"},
			{Key: "variable", Label: "初始化结果变量", Kind: "variable", Default: "gw_ok"},
		},
		CodeTemplate: "gw_ok = tile_lora_gateway_init(inst, uart, ssid, password, 15000, 1, host, 1883, topic, client_id, 1, 3, 1, 120);",
	})
	add(&BlockDef{
		Type: "gateway.lora_wifi_poll", Name: "LoRa+WiFi 网关轮询上报", Category: "无线模块", ModuleOnly: "lora",
		Description: "轮询一次 LoRa Mesh 收包；收到发给网关的节点数据后，自动封装 JSON（node/rssi/hops/data）并经 MQTT 或 TCP 上报，同时把来源节点、负载、RSSI、跳数写入变量。",
		Params: []ParamDef{
			wirelessModuleParam("lora"),
			wirelessInstanceParam(),
			{Key: "variable", Label: "上报成功变量 (1=已上报)", Kind: "variable", Default: "gw_got"},
			{Key: "src_var", Label: "来源节点保存到", Kind: "variable", Default: "gw_src"},
			{Key: "payload_var", Label: "负载保存到缓冲区变量", Kind: "variable", Default: "gw_msg"},
			{Key: "rssi_var", Label: "RSSI 保存到", Kind: "variable", Default: "gw_rssi"},
			{Key: "hops_var", Label: "跳数保存到", Kind: "variable", Default: "gw_hops"},
		},
		CodeTemplate: "gw_got = tile_lora_gateway_poll(inst);",
	})
	add(&BlockDef{
		Type: "gateway.lora_wifi_reply", Name: "LoRa+WiFi 网关下行回复", Category: "无线模块", ModuleOnly: "lora",
		Description: "由网关向 LoRa 节点发送下行数据（例如远程控制命令）。目标节点填 0 表示回复最近一次上报的节点，65535 为广播；支持固定文本、格式化文本或变量缓冲区。",
		Params: []ParamDef{
			wirelessModuleParam("lora"),
			wirelessInstanceParam(),
			{Key: "dest", Label: "目标节点号（0=最近来源）", Kind: "text", Default: "0"},
			{Key: "data_mode", Label: "数据内容模式", Kind: "select", Default: "固定文本", Options: []string{"固定文本", "格式化文本", "变量缓冲区"}},
			{Key: "payload", Label: "下行内容 / 格式 / 缓冲区变量", Kind: "text", Default: "led_on"},
			{Key: "args", Label: "格式参数（逗号分隔）", Kind: "text", Default: ""},
			{Key: "want_ack", Label: "需要 ACK 应答", Kind: "select", Default: "不需要", Options: []string{"不需要", "需要"}},
			{Key: "timeout_ms", Label: "ACK 等待超时 (ms)", Kind: "number", Default: "1500"},
			{Key: "variable", Label: "下行结果变量", Kind: "variable", Default: "gw_reply_ok"},
		},
		CodeTemplate: "gw_reply_ok = tile_lora_gateway_reply(inst, 0, (const uint8_t*)\"led_on\", 6, 0, 1500);",
	})

	// ---------------- ESP-WIFI-MESH（ESP-IDF） ----------------
	add(&BlockDef{
		Type: "wifimesh.init", Name: "WiFi Mesh 初始化（ESP-IDF）", Category: CatPeripheral, Accent: "green",
		Description: "调用 ESP-IDF 的 ESP-WIFI-MESH（esp_mesh_init/esp_mesh_set_config/esp_mesh_start）初始化 Mesh 网络：同一 Mesh ID、信道和 WiFi 热点下的 ESP32 节点会自动组网、选根与多跳。固定根节点模式适合连接路由器的网关。",
		Params: []ParamDef{
			{Key: "mesh_id", Label: "Mesh ID（6 位十六进制）", Kind: "text", Default: "C0FFEE"},
			{Key: "channel", Label: "信道 (1-13)", Kind: "number", Default: "1"},
			{Key: "router_ssid", Label: "根节点连接的路由器 SSID", Kind: "text", Default: "YOUR_WIFI_SSID"},
			{Key: "router_password", Label: "路由器密码", Kind: "text", Default: "YOUR_WIFI_PASSWORD"},
			{Key: "ap_password", Label: "Mesh 软 AP 密码（至少 8 位）", Kind: "text", Default: "CHANGE_ME_MESH"},
			{Key: "root_mode", Label: "根节点模式", Kind: "select", Default: "自动选举根节点", Options: []string{"自动选举根节点", "固定为根节点"}},
			{Key: "max_layer", Label: "最大层级", Kind: "number", Default: "6"},
			{Key: "timeout_ms", Label: "等待组网超时 (ms)", Kind: "number", Default: "15000"},
			{Key: "variable", Label: "初始化结果变量", Kind: "variable", Default: "mesh_ok"},
		},
		CodeTemplate: "mesh_ok = tile_wifimesh_init(mesh_id, channel, router_ssid, router_password, ap_password, fixed_root, max_layer, timeout_ms);",
	})
	add(&BlockDef{
		Type: "wifimesh.send", Name: "WiFi Mesh 发送数据（ESP-IDF）", Category: CatPeripheral, Accent: "green",
		Description: "向 ESP-WIFI-MESH 网络发送数据：普通节点可发给根节点，根节点可发给指定 MAC 节点或广播给所有子节点（逐一下发）。支持固定文本、格式化文本（%d/%s）或字符串缓冲区变量。",
		Params: []ParamDef{
			{Key: "target", Label: "发送目标", Kind: "select", Default: "根节点", Options: []string{"根节点", "指定节点 MAC", "广播子节点（仅根节点）"}},
			{Key: "target_mac", Label: "目标节点 MAC（12 位十六进制）", Kind: "text", Default: "001122334455"},
			{Key: "data_mode", Label: "数据内容模式", Kind: "select", Default: "固定文本", Options: []string{"固定文本", "格式化文本", "变量缓冲区"}},
			{Key: "payload", Label: "发送内容 / 格式 / 缓冲区变量", Kind: "text", Default: "hello mesh"},
			{Key: "args", Label: "格式参数（逗号分隔）", Kind: "text", Default: ""},
			{Key: "variable", Label: "发送结果变量", Kind: "variable", Default: "mesh_sent"},
		},
		CodeTemplate: "mesh_sent = tile_wifimesh_send(text, len, mode, mac);",
	})
	add(&BlockDef{
		Type: "wifimesh.poll", Name: "WiFi Mesh 轮询接收（ESP-IDF）", Category: CatPeripheral, Accent: "green",
		Description: "非阻塞读取一条发给本机的 ESP-WIFI-MESH 数据；收到时结果变量为 1，同时把负载与来源 MAC 写入缓冲区变量，长度写入变量。",
		Params: []ParamDef{
			{Key: "variable", Label: "收到数据变量 (1=收到)", Kind: "variable", Default: "mesh_got"},
			{Key: "payload_var", Label: "负载保存到缓冲区变量", Kind: "variable", Default: "mesh_msg"},
			{Key: "src_var", Label: "来源 MAC 保存到缓冲区变量", Kind: "variable", Default: "mesh_from"},
			{Key: "len_var", Label: "负载长度保存到", Kind: "variable", Default: "mesh_len"},
		},
		CodeTemplate: "mesh_got = tile_wifimesh_poll();",
	})
	add(&BlockDef{
		Type: "wifimesh.read", Name: "WiFi Mesh 读取状态（ESP-IDF）", Category: CatPeripheral, Accent: "green",
		Description: "读取 ESP-WIFI-MESH 节点状态：是否根节点、层级、是否已连接、总节点数、子树节点数、收发计数等。",
		Params: []ParamDef{
			{Key: "field", Label: "读取项目", Kind: "select", Default: "是否已连接", Options: []string{"是否根节点", "层级", "是否已连接", "网络节点数", "子树节点数", "接收计数", "发送计数"}},
			{Key: "variable", Label: "结果保存到变量", Kind: "variable", Default: "mesh_info"},
		},
		CodeTemplate: "mesh_info = tile_wifimesh_read(field);",
	})

	// ---------------- ESP-BLE-MESH（ESP-IDF） ----------------
	add(&BlockDef{
		Type: "ble_mesh.init", Name: "BLE Mesh 节点初始化（ESP-IDF）", Category: CatPeripheral, Accent: "green",
		Description: "初始化 ESP-BLE-MESH 节点（Generic OnOff 服务端/客户端模型、配网广播、中继与 TTL），可使用 nRF Mesh App 配网。配网后自动记录 NetKey/AppKey 索引与单播地址，可直接用客户端积木控制其它节点或由服务端被控。",
		Params: []ParamDef{
			{Key: "role", Label: "节点角色", Kind: "select", Default: "服务端（被控）", Options: []string{"服务端（被控）", "客户端（控制端）", "服务端+客户端"}},
			{Key: "device_name", Label: "未配网设备名称", Kind: "text", Default: "TileMCU-BLEMesh"},
			{Key: "led_gpio", Label: "状态 LED GPIO（- 表示不用）", Kind: "text", Default: "-", Help: "填写 ESP32 GPIO 编号，如 2；服务端开关状态会同步输出到该引脚"},
			{Key: "relay", Label: "中继转发", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "ttl", Label: "默认 TTL", Kind: "number", Default: "7"},
			{Key: "variable", Label: "初始化结果变量", Kind: "variable", Default: "ble_mesh_ok"},
		},
		CodeTemplate: "ble_mesh_ok = tile_ble_mesh_init(role, name, led_gpio, relay, ttl);",
	})
	add(&BlockDef{
		Type: "ble_mesh.server_set", Name: "BLE Mesh 设置服务端开关状态", Category: CatPeripheral, Accent: "green",
		Description: "设置本机 BLE Mesh Generic OnOff 服务端状态（0=关，1=开），同时更新状态 LED；可选择是否发布 OnOff Status 给已订阅的客户端/分组。",
		Params: []ParamDef{
			{Key: "state", Label: "开关状态", Kind: "select", Default: "开启", Options: []string{"关闭", "开启"}},
			{Key: "publish", Label: "发布方式", Kind: "select", Default: "同时发布状态", Options: []string{"同时发布状态", "仅更新本地"}},
			{Key: "variable", Label: "执行结果变量", Kind: "variable", Default: "ble_set_ok"},
		},
		CodeTemplate: "ble_set_ok = tile_ble_mesh_server_set(1, 1);",
	})
	add(&BlockDef{
		Type: "ble_mesh.client_set", Name: "BLE Mesh 客户端发送开关指令", Category: CatPeripheral, Accent: "green",
		Description: "以 Generic OnOff Client 身份向单播地址或分组地址（如 0xFFFF 全网络、0xC000 起分组地址）发送开/关指令；可选需要状态应答（SET）或无需应答（SET_UNACK）。需先配网并绑定 AppKey。",
		Params: []ParamDef{
			{Key: "target", Label: "目标地址（十六进制/十进制）", Kind: "text", Default: "0xFFFF"},
			{Key: "state", Label: "开关状态", Kind: "select", Default: "开启", Options: []string{"关闭", "开启"}},
			{Key: "ack", Label: "应答方式", Kind: "select", Default: "需要状态应答", Options: []string{"需要状态应答", "无需应答"}},
			{Key: "ttl", Label: "TTL", Kind: "number", Default: "7"},
			{Key: "variable", Label: "发送结果变量", Kind: "variable", Default: "ble_sent"},
		},
		CodeTemplate: "ble_sent = tile_ble_mesh_client_set(0xFFFF, 1, 1, 7);",
	})
	add(&BlockDef{
		Type: "ble_mesh.read", Name: "BLE Mesh 读取节点状态", Category: CatPeripheral, Accent: "green",
		Description: "读取 BLE Mesh 节点状态：是否已配网、单播地址、NetKey/AppKey 索引、服务端开关状态、最近来源地址/操作码、收发计数与客户端最近状态。",
		Params: []ParamDef{
			{Key: "field", Label: "读取项目", Kind: "select", Default: "是否已配网", Options: []string{
				"是否已配网", "节点单播地址", "NetKey 索引", "AppKey 索引", "服务端开关状态",
				"最近来源地址", "最近操作码", "接收计数", "发送计数", "客户端最近状态", "客户端状态有效",
			}},
			{Key: "variable", Label: "结果保存到变量", Kind: "variable", Default: "ble_info"},
		},
		CodeTemplate: "ble_info = tile_ble_mesh_read(0);",
	})

	return defs
}
