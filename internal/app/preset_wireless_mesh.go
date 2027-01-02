//go:build !js

package app

type meshProjectBuilder struct {
	p    *Project
	main *Routine
}

func newMeshProjectBuilder(name, chip, desc string) *meshProjectBuilder {
	p := NewProject(name, chip)
	p.Name = name
	p.Description = desc
	if chip == "STM32F103C8T6" {
		p.Settings.TargetPlatform = "keil"
		p.Settings.Toolchain = "armcc6"
		p.Settings.CStandard = "c11"
	}
	return &meshProjectBuilder{p: p, main: p.Main()}
}

func (b *meshProjectBuilder) add(typ, label string, params map[string]string) *Block {
	blk := b.p.AddBlock(b.main, typ, 0, 0)
	blk.Label = label
	for k, v := range params {
		blk.Params[k] = v
	}
	return blk
}

func (b *meshProjectBuilder) link(from *Block, fromPort string, to *Block, toPort string) {
	b.p.AddEdge(b.main, from.ID, fromPort, to.ID, toPort)
}

func (b *meshProjectBuilder) finish() *Project {
	b.p.AutoLayoutAll()
	return b.p
}

func loraSCPins() map[string]string {
	return map[string]string{
		"module": "Ra-01SC", "instance": "lora_main", "spi": "SPI1",
		"cs": "PA4", "irq": "PB1", "rst_n": "PB14", "busy": "PA0",
		"sck": "PA5", "mosi": "PA7", "miso": "PA6",
	}
}

func loraSCConfig() map[string]string {
	return map[string]string{
		"module": "Ra-01SC", "instance": "lora_main",
		"frequency": "470.5", "bandwidth": "125", "sf": "9", "cr": "4/5",
		"power": "22", "sync": "0x12", "crc": "开启", "preamble": "8",
	}
}

// BuildLoRaMeshTemplate builds a complete 3-node-style LoRa Mesh template:
// change my_node/peer_node to give each board its own role, then any board can
// relay frames for the others over the same RF parameters.
func BuildLoRaMeshTemplate() *Project {
	desc := "任意 LoRa 模组多跳自组网：修改 my_node 与 peer_node 即可部署多个节点，自动去重、ACK 应答、多跳中继，串口打印来源、跳数与 RSSI。"
	b := newMeshProjectBuilder("LoRa_Mesh_Net", "STM32F103C8T6", desc)
	for _, v := range []VarDef{
		{Name: "my_node", Type: "int", Init: "2", Comment: "本机节点号（每块板改成唯一值 1-65534）"},
		{Name: "peer_node", Type: "int", Init: "1", Comment: "心跳目标节点号（65535=广播）"},
		{Name: "mesh_ok", Type: "int", Init: "0", Comment: "Mesh 初始化结果"},
		{Name: "mesh_got", Type: "int", Init: "0", Comment: "本轮是否收到发给本机的数据"},
		{Name: "mesh_sent", Type: "int", Init: "0", Comment: "最近一次发送结果（1=成功）"},
		{Name: "mesh_from", Type: "int", Init: "0", Comment: "最近来源节点号"},
		{Name: "mesh_hops", Type: "int", Init: "0", Comment: "最近数据经过的跳数"},
		{Name: "mesh_rssi", Type: "int", Init: "0", Comment: "最近收包 RSSI"},
		{Name: "mesh_rx_count", Type: "int", Init: "0", Comment: "收到本机数据计数"},
		{Name: "now_ms", Type: "int", Init: "0", Comment: "系统毫秒计时"},
		{Name: "last_tx", Type: "int", Init: "0", Comment: "上次发送心跳的毫秒数"},
	} {
		b.p.AddVariable(v.Name, v.Type, v.Init, v.Comment)
	}

	uart := b.add("uart.init", "USART1 调试串口", map[string]string{"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10"})
	init := b.add("module.init", "Ra-01SC 初始化（SPI1）", loraSCPins())
	cfg := b.add("lora.config", "LoRa 配置：470.5MHz / BW125 / SF9 / CR4/5", loraSCConfig())
	meshInit := b.add("lora.mesh_init", "启用 LoRa Mesh（节点号 my_node）", map[string]string{
		"module": "Ra-01SC", "instance": "lora_main", "node_id": "my_node",
		"max_hops": "3", "relay": "开启", "tx_wait_ms": "120", "variable": "mesh_ok",
	})
	banner := b.add("uart.send", "打印 Mesh 启动横幅", map[string]string{
		"instance": "USART1", "encoding": "UTF-8",
		"data": "=== TileMCU LoRa Mesh | node=%d peer=%d init=%d ===\r\n",
		"args": "my_node, peer_node, mesh_ok",
	})
	loop := b.add("flow.loop", "Mesh 主循环", map[string]string{"condition": "1"})
	poll := b.add("lora.mesh_poll", "轮询收包并自动中继", map[string]string{
		"module": "Ra-01SC", "instance": "lora_main", "variable": "mesh_got",
		"payload_var": "mesh_msg", "src_var": "mesh_from", "hops_var": "mesh_hops", "rssi_var": "mesh_rssi",
	})
	ifGot := b.add("flow.if", "收到发给本机的数据？", map[string]string{"condition": "mesh_got"})
	rxInc := b.add("flow.add", "收包计数 +1", map[string]string{"variable": "mesh_rx_count", "op": "+=", "value": "1"})
	printRx := b.add("uart.send", "打印收到数据", map[string]string{
		"instance": "USART1", "encoding": "UTF-8",
		"data": "MESH RX from=%d hops=%d rssi=%d msg=%s\r\n",
		"args": "mesh_from, mesh_hops, mesh_rssi, mesh_msg",
	})
	now := b.add("time.millis", "读取毫秒计时", map[string]string{"variable": "now_ms"})
	ifTick := b.add("flow.if", "每 3 秒发送一次心跳", map[string]string{"condition": "now_ms - last_tx >= 3000"})
	setTx := b.add("flow.set", "记录心跳时间", map[string]string{"variable": "last_tx", "value": "now_ms"})
	send := b.add("lora.mesh_send", "向 peer_node 发送心跳", map[string]string{
		"module": "Ra-01SC", "instance": "lora_main", "dest": "peer_node",
		"data_mode": "格式化文本", "payload": "hb from node %d", "args": "my_node",
		"want_ack": "需要", "timeout_ms": "1000", "variable": "mesh_sent",
	})
	printTx := b.add("uart.send", "打印发送结果", map[string]string{
		"instance": "USART1", "encoding": "UTF-8",
		"data": "MESH TX to=%d ok=%d\r\n", "args": "peer_node, mesh_sent",
	})
	delay := b.add("flow.delay", "循环间隔 10ms", map[string]string{"ms": "10"})

	b.link(uart, "out", init, "in")
	b.link(init, "out", cfg, "in")
	b.link(cfg, "out", meshInit, "in")
	b.link(meshInit, "out", banner, "in")
	b.link(banner, "out", loop, "in")
	b.link(loop, "body", poll, "in")
	b.link(poll, "out", ifGot, "in")
	b.link(ifGot, "true", rxInc, "in")
	b.link(rxInc, "out", printRx, "in")
	b.link(ifGot, "next", now, "in")
	b.link(now, "out", ifTick, "in")
	b.link(ifTick, "true", setTx, "in")
	b.link(setTx, "out", send, "in")
	b.link(send, "out", printTx, "in")
	b.link(ifTick, "next", delay, "in")
	return b.finish()
}

// BuildLoRaWiFiGatewayTemplate builds an STM32 + LoRa + AT-WiFi gateway. LoRa
// Mesh nodes report to node 1 (the gateway); the gateway wraps each payload in
// JSON and publishes it over MQTT, then replies an ACK downlink.
func BuildLoRaWiFiGatewayTemplate() *Project {
	desc := "任意 LoRa 模组 + 串口 AT WiFi（ESP8266/ESP32 AT）：接收 LoRa Mesh 节点数据，封装 JSON 上报 MQTT/TCP，并支持向下行节点回复控制命令。"
	b := newMeshProjectBuilder("LoRa_WiFi_Gateway", "STM32F103C8T6", desc)
	for _, v := range []VarDef{
		{Name: "gw_ok", Type: "int", Init: "0", Comment: "网关初始化结果"},
		{Name: "gw_got", Type: "int", Init: "0", Comment: "本轮收到节点数据并上报成功"},
		{Name: "gw_src", Type: "int", Init: "0", Comment: "上报节点号"},
		{Name: "gw_rssi", Type: "int", Init: "0", Comment: "上报数据 RSSI"},
		{Name: "gw_hops", Type: "int", Init: "0", Comment: "上报数据跳数"},
		{Name: "gw_reply_ok", Type: "int", Init: "0", Comment: "下行回复发送结果"},
	} {
		b.p.AddVariable(v.Name, v.Type, v.Init, v.Comment)
	}
	pins := loraSCPins()
	pins["instance"] = "lora_gw"
	cfg := loraSCConfig()
	cfg["instance"] = "lora_gw"

	uartDbg := b.add("uart.init", "USART1 调试串口", map[string]string{"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10"})
	init := b.add("module.init", "Ra-01SC 初始化（SPI1）", pins)
	loraCfg := b.add("lora.config", "LoRa 配置：470.5MHz / BW125 / SF9 / CR4/5", cfg)
	uartAT := b.add("uart.init", "USART2 连接 AT WiFi 模组", map[string]string{"instance": "USART2", "baud": "115200", "tx": "PA2", "rx": "PA3"})
	gwInit := b.add("gateway.lora_wifi_init", "连接 WiFi / MQTT 并启动 LoRa 网关", map[string]string{
		"module": "Ra-01SC", "instance": "lora_gw", "uart_instance": "USART2",
		"ssid": "TileMCU_WiFi", "password": "12345678", "wifi_timeout_ms": "15000",
		"uplink": "MQTT", "host": "broker.emqx.io", "port": "1883",
		"topic": "tilemcu/gateway/uplink", "client_id": "tilemcu-gw-01",
		"node_id": "1", "max_hops": "3", "relay": "开启", "tx_wait_ms": "120", "variable": "gw_ok",
	})
	banner := b.add("uart.send", "打印网关启动横幅", map[string]string{
		"instance": "USART1", "encoding": "UTF-8",
		"data": "=== TileMCU LoRa+WiFi Gateway | node=1 | init=%d ===\r\n", "args": "gw_ok",
	})
	loop := b.add("flow.loop", "网关主循环", map[string]string{"condition": "1"})
	poll := b.add("gateway.lora_wifi_poll", "轮询 LoRa 节点并上报 MQTT/TCP", map[string]string{
		"module": "Ra-01SC", "instance": "lora_gw", "variable": "gw_got",
		"src_var": "gw_src", "payload_var": "gw_msg", "rssi_var": "gw_rssi", "hops_var": "gw_hops",
	})
	ifGot := b.add("flow.if", "收到并上报节点数据？", map[string]string{"condition": "gw_got"})
	printRx := b.add("uart.send", "打印上报摘要", map[string]string{
		"instance": "USART1", "encoding": "UTF-8",
		"data": "GW UPLINK from=%d rssi=%d hops=%d data=%s\r\n",
		"args": "gw_src, gw_rssi, gw_hops, gw_msg",
	})
	reply := b.add("gateway.lora_wifi_reply", "向最近节点回复下行 ACK", map[string]string{
		"module": "Ra-01SC", "instance": "lora_gw", "dest": "0",
		"data_mode": "固定文本", "payload": "ack from gateway",
		"want_ack": "不需要", "timeout_ms": "1500", "variable": "gw_reply_ok",
	})
	printReply := b.add("uart.send", "打印下行回复结果", map[string]string{
		"instance": "USART1", "encoding": "UTF-8",
		"data": "GW DOWNLINK ok=%d\r\n", "args": "gw_reply_ok",
	})
	delay := b.add("flow.delay", "循环间隔 10ms", map[string]string{"ms": "10"})

	b.link(uartDbg, "out", init, "in")
	b.link(init, "out", loraCfg, "in")
	b.link(loraCfg, "out", uartAT, "in")
	b.link(uartAT, "out", gwInit, "in")
	b.link(gwInit, "out", banner, "in")
	b.link(banner, "out", loop, "in")
	b.link(loop, "body", poll, "in")
	b.link(poll, "out", ifGot, "in")
	b.link(ifGot, "true", printRx, "in")
	b.link(printRx, "out", reply, "in")
	b.link(reply, "out", printReply, "in")
	b.link(ifGot, "next", delay, "in")
	return b.finish()
}

// BuildWiFiMeshTemplate builds an ESP32 ESP-WIFI-MESH template. Every board
// runs the same project: auto root selection connects one root to the router
// while the others join as child nodes and send heartbeats to the root.
func BuildWiFiMeshTemplate() *Project {
	desc := "ESP32 ESP-WIFI-MESH 自组网：同一工程烧录多块板自动选根，子节点每 3 秒向根节点上报心跳，根节点把收到的数据广播给所有子节点。"
	b := newMeshProjectBuilder("WiFi_Mesh_Net", "ESP32", desc)
	for _, v := range []VarDef{
		{Name: "mesh_ok", Type: "int", Init: "0", Comment: "WiFi Mesh 初始化结果"},
		{Name: "is_root", Type: "int", Init: "0", Comment: "本节点是否为根节点"},
		{Name: "mesh_nodes", Type: "int", Init: "0", Comment: "网络内节点总数"},
		{Name: "mesh_got", Type: "int", Init: "0", Comment: "本轮是否收到数据"},
		{Name: "mesh_sent", Type: "int", Init: "0", Comment: "心跳发送结果"},
		{Name: "mesh_reply_ok", Type: "int", Init: "0", Comment: "转发/回应发送结果"},
		{Name: "mesh_len", Type: "int", Init: "0", Comment: "收到数据长度"},
		{Name: "now_ms", Type: "int", Init: "0", Comment: "系统毫秒计时"},
		{Name: "last_tx", Type: "int", Init: "0", Comment: "上次发送心跳的毫秒数"},
	} {
		b.p.AddVariable(v.Name, v.Type, v.Init, v.Comment)
	}
	init := b.add("wifimesh.init", "初始化 ESP-WIFI-MESH", map[string]string{
		"mesh_id": "C0FFEE", "channel": "1", "router_ssid": "YOUR_WIFI_SSID", "router_password": "YOUR_WIFI_PASSWORD",
		"ap_password": "CHANGE_ME_MESH", "root_mode": "自动选举根节点", "max_layer": "6",
		"timeout_ms": "15000", "variable": "mesh_ok",
	})
	readRoot := b.add("wifimesh.read", "读取是否根节点", map[string]string{"field": "是否根节点", "variable": "is_root"})
	readNodes := b.add("wifimesh.read", "读取网络节点数", map[string]string{"field": "网络节点数", "variable": "mesh_nodes"})
	loop := b.add("flow.loop", "WiFi Mesh 主循环", map[string]string{"condition": "1"})
	now := b.add("time.millis", "读取毫秒计时", map[string]string{"variable": "now_ms"})
	ifTick := b.add("flow.if", "每 3 秒上报心跳", map[string]string{"condition": "now_ms - last_tx >= 3000"})
	setTx := b.add("flow.set", "记录心跳时间", map[string]string{"variable": "last_tx", "value": "now_ms"})
	sendHb := b.add("wifimesh.send", "发送心跳到根节点", map[string]string{
		"target": "根节点", "target_mac": "001122334455",
		"data_mode": "格式化文本", "payload": "heartbeat root=%d nodes=%d", "args": "is_root, mesh_nodes",
		"variable": "mesh_sent",
	})
	poll := b.add("wifimesh.poll", "轮询接收 Mesh 数据", map[string]string{
		"variable": "mesh_got", "payload_var": "mesh_msg", "src_var": "mesh_from", "len_var": "mesh_len",
	})
	ifGot := b.add("flow.if", "收到数据？", map[string]string{"condition": "mesh_got"})
	ifRoot := b.add("flow.if", "当前是根节点？", map[string]string{"condition": "is_root"})
	sendChildren := b.add("wifimesh.send", "根节点广播给所有子节点", map[string]string{
		"target": "广播子节点（仅根节点）", "target_mac": "001122334455",
		"data_mode": "变量缓冲区", "payload": "mesh_msg", "args": "",
		"variable": "mesh_reply_ok",
	})
	sendBack := b.add("wifimesh.send", "子节点把数据回传给根节点", map[string]string{
		"target": "根节点", "target_mac": "001122334455",
		"data_mode": "变量缓冲区", "payload": "mesh_msg", "args": "",
		"variable": "mesh_reply_ok",
	})
	delay := b.add("flow.delay", "循环间隔 10ms", map[string]string{"ms": "10"})

	b.link(init, "out", readRoot, "in")
	b.link(readRoot, "out", readNodes, "in")
	b.link(readNodes, "out", loop, "in")
	b.link(loop, "body", now, "in")
	b.link(now, "out", ifTick, "in")
	b.link(ifTick, "true", setTx, "in")
	b.link(setTx, "out", sendHb, "in")
	b.link(ifTick, "next", poll, "in")
	b.link(poll, "out", ifGot, "in")
	b.link(ifGot, "true", ifRoot, "in")
	b.link(ifRoot, "true", sendChildren, "in")
	b.link(ifRoot, "false", sendBack, "in")
	b.link(ifGot, "next", delay, "in")
	return b.finish()
}

// BuildBLEMeshTemplate builds an ESP32 ESP-BLE-MESH Generic OnOff template
// that works as both server and client (provision with nRF Mesh app first).
func BuildBLEMeshTemplate() *Project {
	desc := "ESP32 ESP-BLE-MESH 通用开关节点：服务端可被 nRF Mesh 配网并用 App 控制，客户端每 5 秒向全网 0xFFFF 发送开关指令，状态同步到 GPIO2 LED。"
	b := newMeshProjectBuilder("BLE_Mesh_OnOff", "ESP32", desc)
	for _, v := range []VarDef{
		{Name: "ble_mesh_ok", Type: "int", Init: "0", Comment: "BLE Mesh 初始化结果"},
		{Name: "ble_provisioned", Type: "int", Init: "0", Comment: "是否已完成配网"},
		{Name: "ble_state", Type: "int", Init: "0", Comment: "服务端开关状态"},
		{Name: "ble_sent", Type: "int", Init: "0", Comment: "客户端发送结果"},
		{Name: "now_ms", Type: "int", Init: "0", Comment: "系统毫秒计时"},
		{Name: "last_tx", Type: "int", Init: "0", Comment: "上次群发指令的毫秒数"},
	} {
		b.p.AddVariable(v.Name, v.Type, v.Init, v.Comment)
	}
	init := b.add("ble_mesh.init", "初始化 BLE Mesh（服务端+客户端）", map[string]string{
		"role": "服务端+客户端", "device_name": "TileMCU-BLEMesh",
		"led_gpio": "2", "relay": "开启", "ttl": "7", "variable": "ble_mesh_ok",
	})
	loop := b.add("flow.loop", "BLE Mesh 主循环", map[string]string{"condition": "1"})
	readProv := b.add("ble_mesh.read", "读取是否已配网", map[string]string{"field": "是否已配网", "variable": "ble_provisioned"})
	readState := b.add("ble_mesh.read", "读取服务端开关状态", map[string]string{"field": "服务端开关状态", "variable": "ble_state"})
	now := b.add("time.millis", "读取毫秒计时", map[string]string{"variable": "now_ms"})
	ifProv := b.add("flow.if", "已配网才发送控制指令", map[string]string{"condition": "ble_provisioned"})
	ifTick := b.add("flow.if", "每 5 秒群发一次开关指令", map[string]string{"condition": "now_ms - last_tx >= 5000"})
	setTx := b.add("flow.set", "记录发送时间", map[string]string{"variable": "last_tx", "value": "now_ms"})
	clientSet := b.add("ble_mesh.client_set", "向全网 0xFFFF 发送开启命令", map[string]string{
		"target": "0xFFFF", "state": "开启", "ack": "需要状态应答", "ttl": "7", "variable": "ble_sent",
	})
	delay := b.add("flow.delay", "循环间隔 50ms", map[string]string{"ms": "50"})

	b.link(init, "out", loop, "in")
	b.link(loop, "body", readProv, "in")
	b.link(readProv, "out", readState, "in")
	b.link(readState, "out", now, "in")
	b.link(now, "out", ifProv, "in")
	b.link(ifProv, "true", ifTick, "in")
	b.link(ifTick, "true", setTx, "in")
	b.link(setTx, "out", clientSet, "in")
	b.link(ifProv, "next", delay, "in")
	return b.finish()
}

// Wireless mesh template metadata (registered into the built-in catalog).
func wirelessMeshTemplateMeta() []ProjectTemplate {
	return []ProjectTemplate{
		{ID: "lora-mesh-network", Category: TemplateCategoryWireless, Name: "LoRa Mesh 多跳自组网", Badge: "LoRa Mesh", Chip: "STM32F103C8T6",
			Description: "任意 LoRa 模组（默认 Ra-01SC）多跳 Mesh：改 my_node/peer_node 即可部署多块板，自动去重、ACK、中继，串口打印来源/跳数/RSSI。"},
		{ID: "lora-wifi-gateway", Category: TemplateCategoryWireless, Name: "LoRa + WiFi 网关（MQTT 上报 + 下行回复）", Badge: "LoRa+WiFi网关", Chip: "STM32F103C8T6",
			Description: "STM32 + Ra-01SC + 串口 AT WiFi（ESP8266/ESP32 AT）：接收 LoRa Mesh 节点数据，封装 JSON 上报 MQTT/TCP 并向节点回复下行 ACK。"},
		{ID: "wifi-mesh-network", Category: TemplateCategoryWireless, Name: "WiFi Mesh 自组网（ESP32 自动选根）", Badge: "WiFi Mesh", Chip: "ESP32",
			Description: "ESP32 ESP-WIFI-MESH：同一工程烧录多块板自动选根，子节点每 3 秒上报心跳，根节点广播转发数据，实时读取层级与节点数。"},
		{ID: "ble-mesh-onoff", Category: TemplateCategoryWireless, Name: "BLE Mesh 开关节点（服务端+客户端）", Badge: "BLE Mesh", Chip: "ESP32",
			Description: "ESP32 ESP-BLE-MESH Generic OnOff：nRF Mesh App 配网后可控制 GPIO2 LED，同时每 5 秒向 0xFFFF 群发开关指令。"},
	}
}
