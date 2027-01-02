//go:build !js || codegen_worker

package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func projectHasBlockPrefix(p *Project, prefix string) bool {
	if p == nil {
		return false
	}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if strings.HasPrefix(blockBaseType(b.Type), prefix) {
				return true
			}
		}
	}
	return false
}

func (g *genCtx) ensureLoRaMeshAdapter(b *Block) string {
	g.usesLoRaMeshRuntime = true
	if g.loraMeshAdapterByKey == nil {
		g.loraMeshAdapterByKey = map[string]*loraMeshAdapter{}
	}
	m := ModuleByName(b.Params["module"])
	if m == nil {
		g.warn("无线 Mesh / 网关积木的模组参数无效：" + b.Params["module"])
		return ""
	}
	inst := g.loraInstanceFor(b, m)
	if inst == "" {
		inst = moduleSlugInstance(m)
	}
	key := m.Name + "|" + inst
	if a, ok := g.loraMeshAdapterByKey[key]; ok {
		return a.CIdent
	}
	a := &loraMeshAdapter{
		Inst:   inst,
		CIdent: "tile_lora_mesh_radio_" + sanitizeCIdent(inst),
		Module: m.Name,
		Prefix: ModulePrefix(*m),
		Multi:  g.useMultiLoRa(m),
	}
	g.loraMeshAdapterByKey[key] = a
	g.loraMeshAdapters = append(g.loraMeshAdapters, a)
	sort.Slice(g.loraMeshAdapters, func(i, j int) bool {
		return g.loraMeshAdapters[i].CIdent < g.loraMeshAdapters[j].CIdent
	})
	return a.CIdent
}

func (g *genCtx) loraMeshRuntimeHeader() string {
	if !g.usesLoRaMeshRuntime {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n/* ===== TileMCU LoRa Mesh / LoRa + WiFi 网关运行时 ===== */\n")
	/* The mesh and gateway runtimes are header-only: templates that only use
	 * mesh or only gateway leave part of the static helpers unreferenced. */
	b.WriteString("#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic push\n#pragma GCC diagnostic ignored \"-Wunused-function\"\n#endif\n")
	b.WriteString(tileLoRaMeshRuntimeHeader)
	b.WriteString("\n")
	for _, a := range g.loraMeshAdapters {
		ident := sanitizeCIdent(a.Inst)
		sendCall := fmt.Sprintf("%s_Send(data, len);", a.Prefix)
		recvCall := fmt.Sprintf("%s_Receive(buf, max_len);", a.Prefix)
		startCall := fmt.Sprintf("%s_LoraStartReceive(0); %s_LoraSetRxWaitMs(20);", a.Prefix, a.Prefix)
		sigCall := fmt.Sprintf("%s_LoRaReadSignal(rssi, snr);", a.Prefix)
		if a.Multi {
			idLit := cStringLit(a.Inst)
			sendCall = fmt.Sprintf("tilemcu_lora_send(%s, data, len);", idLit)
			recvCall = fmt.Sprintf("tilemcu_lora_receive(%s, buf, max_len);", idLit)
			startCall = fmt.Sprintf("tilemcu_lora_start_receive(%s, 0); tilemcu_lora_set_rx_wait_ms(%s, 20);", idLit, idLit)
			sigCall = fmt.Sprintf("tilemcu_lora_read_signal(%s, rssi, snr);", idLit)
		}
		b.WriteString(fmt.Sprintf("static int tile_mesh_radio_send_%s(const uint8_t *data, int len) { %s return len; }\n", ident, sendCall))
		b.WriteString(fmt.Sprintf("static int tile_mesh_radio_recv_%s(uint8_t *buf, int max_len) { return %s }\n", ident, recvCall))
		b.WriteString(fmt.Sprintf("static void tile_mesh_radio_start_%s(void) { %s }\n", ident, startCall))
		b.WriteString(fmt.Sprintf("static void tile_mesh_radio_signal_%s(int *rssi, int *snr) { %s }\n", ident, sigCall))
		b.WriteString(fmt.Sprintf("static const tile_lora_mesh_radio_t %s = { %s, tile_mesh_radio_send_%s, tile_mesh_radio_recv_%s, tile_mesh_radio_start_%s, tile_mesh_radio_signal_%s };\n",
			a.CIdent, cStringLit(a.Inst), ident, ident, ident, ident))
	}
	b.WriteString("#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic pop\n#endif\n")
	return b.String()
}

func parseOptionalGPIO(raw string) int {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.TrimPrefix(s, "gpio")
	s = strings.TrimSpace(s)
	if s == "" || s == "-" || s == "none" || s == "不启用" {
		return -1
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 63 {
		return -1
	}
	return n
}

// collectWirelessMeshBlock registers variables, buffers and runtime flags for
// the wireless mesh and gateway blocks. Called from genCtx.collect.
func (g *genCtx) collectWirelessMeshBlock(b *Block) {
	base := blockBaseType(b.Type)
	switch base {
	case "lora.mesh_init":
		g.ensureLoRaMeshAdapter(b)
		g.addVar(b.Params["variable"])
	case "lora.mesh_send":
		g.ensureLoRaMeshAdapter(b)
		g.addVar(b.Params["variable"])
		if strings.TrimSpace(b.Params["data_mode"]) == "格式化文本" {
			g.usesSnprintf = true
		}
	case "lora.mesh_poll":
		g.ensureLoRaMeshAdapter(b)
		g.addVar(b.Params["variable"])
		g.addBuffer(b.Params["payload_var"])
		g.addVar(b.Params["src_var"])
		g.addVar(b.Params["hops_var"])
		g.addVar(b.Params["rssi_var"])
	case "lora.mesh_read":
		g.ensureLoRaMeshAdapter(b)
		g.addVar(b.Params["variable"])
	case "gateway.lora_wifi_init":
		g.ensureLoRaMeshAdapter(b)
		g.usesSnprintf = true
		g.addVar(b.Params["variable"])
	case "gateway.lora_wifi_poll":
		g.ensureLoRaMeshAdapter(b)
		g.addVar(b.Params["variable"])
		g.addVar(b.Params["src_var"])
		g.addVar(b.Params["hops_var"])
		g.addVar(b.Params["rssi_var"])
		g.addBuffer(b.Params["payload_var"])
	case "gateway.lora_wifi_reply":
		g.ensureLoRaMeshAdapter(b)
		g.addVar(b.Params["variable"])
		if strings.TrimSpace(b.Params["data_mode"]) == "格式化文本" {
			g.usesSnprintf = true
		}
	case "wifimesh.init":
		g.usesWiFiMesh = true
		g.addVar(b.Params["variable"])
	case "wifimesh.send":
		g.usesWiFiMesh = true
		g.addVar(b.Params["variable"])
		if strings.TrimSpace(b.Params["data_mode"]) == "格式化文本" {
			g.usesSnprintf = true
		}
	case "wifimesh.poll":
		g.usesWiFiMesh = true
		g.addVar(b.Params["variable"])
		g.addBuffer(b.Params["payload_var"])
		g.addBuffer(b.Params["src_var"])
		g.addVar(b.Params["len_var"])
	case "wifimesh.read":
		g.usesWiFiMesh = true
		g.addVar(b.Params["variable"])
	case "ble_mesh.init":
		g.usesBLEMesh = true
		g.addVar(b.Params["variable"])
	case "ble_mesh.server_set":
		g.usesBLEMesh = true
		g.addVar(b.Params["variable"])
	case "ble_mesh.client_set":
		g.usesBLEMesh = true
		g.addVar(b.Params["variable"])
	case "ble_mesh.read":
		g.usesBLEMesh = true
		g.addVar(b.Params["variable"])
	}
}

func (g *genCtx) writeMeshPayloadDecls(out *strings.Builder, pad, mode, payload, args string) (string, string) {
	mode = strings.TrimSpace(mode)
	payload = strings.TrimSpace(payload)
	if payload == "" {
		payload = "hello mesh"
	}
	switch mode {
	case "变量缓冲区":
		v := cVarName(payload)
		if v == "" {
			out.WriteString(pad + "const char *mesh_tx_data = \"\";\n")
		} else {
			out.WriteString(fmt.Sprintf("%sconst char *mesh_tx_data = (const char *)(%s);\n", pad, v))
		}
		out.WriteString(pad + "int mesh_tx_len = (int)strlen(mesh_tx_data);\n")
	case "格式化文本":
		specs := uartFormatSpecPositions(payload)
		if len(specs) > 0 {
			argv := splitUARTFormatArgs(args)
			if len(argv) == 0 {
				argv = g.inferUARTFormatArgs(payload, specs)
			}
			if len(argv) == len(specs) {
				g.usesSnprintf = true
				out.WriteString(pad + "char mesh_tx_buf[192];\n")
				out.WriteString(fmt.Sprintf("%ssnprintf(mesh_tx_buf, sizeof(mesh_tx_buf), %s, %s);\n", pad, cStringLit(payload), strings.Join(argv, ", ")))
				out.WriteString(pad + "const char *mesh_tx_data = mesh_tx_buf;\n")
				out.WriteString(pad + "int mesh_tx_len = (int)strlen(mesh_tx_data);\n")
				return "mesh_tx_data", "mesh_tx_len"
			}
			g.warn("Mesh 格式化文本的占位符与参数数量不匹配，已按普通文本发送：" + truncateText(payload, 40))
		}
		fallthrough
	default:
		lit := cStringLit(payload)
		out.WriteString(fmt.Sprintf("%sconst char *mesh_tx_data = %s;\n", pad, lit))
		out.WriteString(pad + "int mesh_tx_len = (int)strlen(mesh_tx_data);\n")
	}
	return "mesh_tx_data", "mesh_tx_len"
}

func (g *genCtx) emitWirelessMeshBlock(b *Block, pad string, out *strings.Builder) {
	switch blockBaseType(b.Type) {
	case "lora.mesh_init", "lora.mesh_send", "lora.mesh_poll", "lora.mesh_read":
		g.emitLoRaMeshBlock(b, pad, out)
	case "gateway.lora_wifi_init", "gateway.lora_wifi_poll", "gateway.lora_wifi_reply":
		g.emitGatewayBlock(b, pad, out)
	case "wifimesh.init", "wifimesh.send", "wifimesh.poll", "wifimesh.read":
		g.emitWiFiMeshBlock(b, pad, out)
	case "ble_mesh.init", "ble_mesh.server_set", "ble_mesh.client_set", "ble_mesh.read":
		g.emitBLEMeshBlock(b, pad, out)
	}
}

func (g *genCtx) emitLoRaMeshBlock(b *Block, pad string, out *strings.Builder) {
	m := ModuleByName(b.Params["module"])
	if m == nil {
		g.warn("LoRa Mesh 积木的模组参数无效，已跳过：" + b.Params["module"])
		return
	}
	inst := g.loraInstanceFor(b, m)
	cid := g.ensureLoRaMeshAdapter(b)
	if cid == "" {
		return
	}
	idLit := cStringLit(inst)
	switch blockBaseType(b.Type) {
	case "lora.mesh_init":
		rv := g.addVar(b.Params["variable"])
		relay := 0
		if strings.TrimSpace(b.Params["relay"]) != "关闭" {
			relay = 1
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_lora_mesh_init(%s, &%s, (int)(%s), %d, %d, %d);\n",
			pad, rv, idLit, cid, cExpr(b.Params["node_id"]), cIntValue(b.Params["max_hops"], 3),
			relay, cIntValue(b.Params["tx_wait_ms"], 120)))
	case "lora.mesh_send":
		rv := g.addVar(b.Params["variable"])
		out.WriteString(pad + "{\n")
		dataExpr, lenExpr := g.writeMeshPayloadDecls(out, pad+"    ", b.Params["data_mode"], b.Params["payload"], b.Params["args"])
		ack := 0
		if strings.TrimSpace(b.Params["want_ack"]) == "需要" {
			ack = 1
		}
		out.WriteString(fmt.Sprintf("%s    %s = tile_lora_mesh_send(%s, (int)(%s), (const uint8_t *)%s, %s, %d, %d);\n",
			pad, rv, idLit, cExpr(b.Params["dest"]), dataExpr, lenExpr, ack, cIntValue(b.Params["timeout_ms"], 1500)))
		out.WriteString(pad + "}\n")
	case "lora.mesh_poll":
		rv := g.addVar(b.Params["variable"])
		msg := g.addBuffer(b.Params["payload_var"])
		src := g.addVar(b.Params["src_var"])
		hops := g.addVar(b.Params["hops_var"])
		rssi := g.addVar(b.Params["rssi_var"])
		out.WriteString(fmt.Sprintf("%s%s = tile_lora_mesh_poll(%s);\n", pad, rv, idLit))
		out.WriteString(fmt.Sprintf("%sif (%s) {\n", pad, rv))
		if msg != "" {
			out.WriteString(fmt.Sprintf("%s    (void)tile_lora_mesh_copy_payload(%s, %s, (int)sizeof(%s));\n", pad, idLit, msg, msg))
		}
		if src != "" {
			out.WriteString(fmt.Sprintf("%s    %s = tile_lora_mesh_read(%s, 1);\n", pad, src, idLit))
		}
		if hops != "" {
			out.WriteString(fmt.Sprintf("%s    %s = tile_lora_mesh_read(%s, 3);\n", pad, hops, idLit))
		}
		if rssi != "" {
			out.WriteString(fmt.Sprintf("%s    %s = tile_lora_mesh_read(%s, 6);\n", pad, rssi, idLit))
		}
		out.WriteString(pad + "}\n")
	case "lora.mesh_read":
		rv := g.addVar(b.Params["variable"])
		field := 8
		switch strings.TrimSpace(b.Params["field"]) {
		case "本机节点号":
			field = 0
		case "最近来源节点":
			field = 1
		case "最近目标节点":
			field = 2
		case "最近跳数":
			field = 3
		case "最近序号":
			field = 4
		case "最近负载长度":
			field = 5
		case "最近 RSSI":
			field = 6
		case "最近 SNR":
			field = 7
		case "接收计数":
			field = 8
		case "中继计数":
			field = 9
		case "丢弃计数":
			field = 10
		case "发送计数":
			field = 11
		case "ACK 计数":
			field = 12
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_lora_mesh_read(%s, %d);\n", pad, rv, idLit, field))
	}
}

func (g *genCtx) emitGatewayBlock(b *Block, pad string, out *strings.Builder) {
	m := ModuleByName(b.Params["module"])
	if m == nil {
		g.warn("LoRa+WiFi 网关积木的模组参数无效，已跳过：" + b.Params["module"])
		return
	}
	inst := g.loraInstanceFor(b, m)
	cid := g.ensureLoRaMeshAdapter(b)
	if cid == "" {
		return
	}
	idLit := cStringLit(inst)
	switch blockBaseType(b.Type) {
	case "gateway.lora_wifi_init":
		rv := g.addVar(b.Params["variable"])
		uplink := 0
		if strings.TrimSpace(b.Params["uplink"]) == "TCP" {
			uplink = 1
		}
		relay := 0
		if strings.TrimSpace(b.Params["relay"]) != "关闭" {
			relay = 1
		}
		uart := firstNonEmpty(b.Params["uart_instance"], "USART2")
		port := cIntValue(b.Params["port"], 1883)
		out.WriteString(fmt.Sprintf("%s%s = tile_lora_gateway_init(%s, &%s, %s, %s, %s, %d, %d, %s, %d, %s, %s, (int)(%s), %d, %d, %d);\n",
			pad, rv, idLit, cid, cStringLit(uart), cStringLit(b.Params["ssid"]), cStringLit(b.Params["password"]),
			cIntValue(b.Params["wifi_timeout_ms"], 15000), uplink, cStringLit(b.Params["host"]), port,
			cStringLit(b.Params["topic"]), cStringLit(b.Params["client_id"]), cExpr(b.Params["node_id"]),
			cIntValue(b.Params["max_hops"], 3), relay, cIntValue(b.Params["tx_wait_ms"], 120)))
	case "gateway.lora_wifi_poll":
		rv := g.addVar(b.Params["variable"])
		src := g.addVar(b.Params["src_var"])
		msg := g.addBuffer(b.Params["payload_var"])
		rssi := g.addVar(b.Params["rssi_var"])
		hops := g.addVar(b.Params["hops_var"])
		out.WriteString(fmt.Sprintf("%s%s = tile_lora_gateway_poll(%s);\n", pad, rv, idLit))
		out.WriteString(fmt.Sprintf("%sif (%s) {\n", pad, rv))
		if src != "" {
			out.WriteString(fmt.Sprintf("%s    %s = tile_lora_gateway_last_src(%s);\n", pad, src, idLit))
		}
		if rssi != "" {
			out.WriteString(fmt.Sprintf("%s    %s = tile_lora_gateway_last_rssi(%s);\n", pad, rssi, idLit))
		}
		if hops != "" {
			out.WriteString(fmt.Sprintf("%s    %s = tile_lora_gateway_last_hops(%s);\n", pad, hops, idLit))
		}
		if msg != "" {
			out.WriteString(fmt.Sprintf("%s    snprintf(%s, sizeof(%s), \"%%s\", tile_lora_gateway_payload(%s));\n", pad, msg, msg, idLit))
		}
		out.WriteString(pad + "}\n")
	case "gateway.lora_wifi_reply":
		rv := g.addVar(b.Params["variable"])
		out.WriteString(pad + "{\n")
		dataExpr, lenExpr := g.writeMeshPayloadDecls(out, pad+"    ", b.Params["data_mode"], b.Params["payload"], b.Params["args"])
		ack := 0
		if strings.TrimSpace(b.Params["want_ack"]) == "需要" {
			ack = 1
		}
		out.WriteString(fmt.Sprintf("%s    %s = tile_lora_gateway_reply(%s, (int)(%s), (const uint8_t *)%s, %s, %d, %d);\n",
			pad, rv, idLit, cExpr(b.Params["dest"]), dataExpr, lenExpr, ack, cIntValue(b.Params["timeout_ms"], 1500)))
		out.WriteString(pad + "}\n")
	}
}

func (g *genCtx) emitWiFiMeshBlock(b *Block, pad string, out *strings.Builder) {
	switch blockBaseType(b.Type) {
	case "wifimesh.init":
		rv := g.addVar(b.Params["variable"])
		fixedRoot := 0
		if strings.TrimSpace(b.Params["root_mode"]) == "固定为根节点" {
			fixedRoot = 1
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_wifimesh_init(%s, %d, %s, %s, %s, %d, %d, %d);\n",
			pad, rv, cStringLit(firstNonEmpty(b.Params["mesh_id"], "C0FFEE")), cIntValue(b.Params["channel"], 1),
			cStringLit(firstNonEmpty(b.Params["router_ssid"], "YOUR_WIFI_SSID")), cStringLit(firstNonEmpty(b.Params["router_password"], "YOUR_WIFI_PASSWORD")),
			cStringLit(firstNonEmpty(b.Params["ap_password"], "CHANGE_ME_MESH")), fixedRoot,
			cIntValue(b.Params["max_layer"], 6), cIntValue(b.Params["timeout_ms"], 15000)))
	case "wifimesh.send":
		rv := g.addVar(b.Params["variable"])
		target := 0
		switch strings.TrimSpace(b.Params["target"]) {
		case "指定节点 MAC":
			target = 1
		case "广播子节点（仅根节点）":
			target = 2
		}
		out.WriteString(pad + "{\n")
		dataExpr, lenExpr := g.writeMeshPayloadDecls(out, pad+"    ", b.Params["data_mode"], b.Params["payload"], b.Params["args"])
		out.WriteString(fmt.Sprintf("%s    %s = tile_wifimesh_send(%s, %s, %d, %s);\n",
			pad, rv, dataExpr, lenExpr, target, cStringLit(firstNonEmpty(b.Params["target_mac"], "001122334455"))))
		out.WriteString(pad + "}\n")
	case "wifimesh.poll":
		rv := g.addVar(b.Params["variable"])
		msg := g.addBuffer(b.Params["payload_var"])
		src := g.addBuffer(b.Params["src_var"])
		length := g.addVar(b.Params["len_var"])
		out.WriteString(fmt.Sprintf("%s%s = tile_wifimesh_poll();\n", pad, rv))
		out.WriteString(fmt.Sprintf("%sif (%s) {\n", pad, rv))
		if msg != "" && length != "" {
			out.WriteString(fmt.Sprintf("%s    %s = tile_wifimesh_copy_msg(%s, (int)sizeof(%s));\n", pad, length, msg, msg))
		} else if msg != "" {
			out.WriteString(fmt.Sprintf("%s    (void)tile_wifimesh_copy_msg(%s, (int)sizeof(%s));\n", pad, msg, msg))
		} else if length != "" {
			out.WriteString(fmt.Sprintf("%s    %s = tile_wifimesh_read(7);\n", pad, length))
		}
		if src != "" {
			out.WriteString(fmt.Sprintf("%s    (void)tile_wifimesh_copy_src(%s, (int)sizeof(%s));\n", pad, src, src))
		}
		out.WriteString(pad + "}\n")
	case "wifimesh.read":
		rv := g.addVar(b.Params["variable"])
		field := 2
		switch strings.TrimSpace(b.Params["field"]) {
		case "是否根节点":
			field = 0
		case "层级":
			field = 1
		case "是否已连接":
			field = 2
		case "网络节点数":
			field = 3
		case "子树节点数":
			field = 4
		case "接收计数":
			field = 5
		case "发送计数":
			field = 6
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_wifimesh_read(%d);\n", pad, rv, field))
	}
}

func (g *genCtx) emitBLEMeshBlock(b *Block, pad string, out *strings.Builder) {
	switch blockBaseType(b.Type) {
	case "ble_mesh.init":
		rv := g.addVar(b.Params["variable"])
		role := 0
		switch strings.TrimSpace(b.Params["role"]) {
		case "客户端（控制端）":
			role = 1
		case "服务端+客户端":
			role = 2
		}
		relay := 0
		if strings.TrimSpace(b.Params["relay"]) != "关闭" {
			relay = 1
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_ble_mesh_init(%d, %s, %d, %d, %d);\n",
			pad, rv, role, cStringLit(firstNonEmpty(b.Params["device_name"], "TileMCU-BLEMesh")),
			parseOptionalGPIO(b.Params["led_gpio"]), relay, cIntValue(b.Params["ttl"], 7)))
	case "ble_mesh.server_set":
		rv := g.addVar(b.Params["variable"])
		state := 0
		if strings.TrimSpace(b.Params["state"]) == "开启" {
			state = 1
		}
		publish := 1
		if strings.TrimSpace(b.Params["publish"]) == "仅更新本地" {
			publish = 0
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_ble_mesh_server_set(%d, %d);\n", pad, rv, state, publish))
	case "ble_mesh.client_set":
		rv := g.addVar(b.Params["variable"])
		state := 0
		if strings.TrimSpace(b.Params["state"]) == "开启" {
			state = 1
		}
		ack := 1
		if strings.TrimSpace(b.Params["ack"]) == "无需应答" {
			ack = 0
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_ble_mesh_client_set((int)(%s), %d, %d, %d);\n",
			pad, rv, cExpr(firstNonEmpty(b.Params["target"], "0xFFFF")), state, ack, cIntValue(b.Params["ttl"], 7)))
	case "ble_mesh.read":
		rv := g.addVar(b.Params["variable"])
		field := 0
		switch strings.TrimSpace(b.Params["field"]) {
		case "是否已配网":
			field = 0
		case "节点单播地址":
			field = 1
		case "NetKey 索引":
			field = 2
		case "AppKey 索引":
			field = 3
		case "服务端开关状态":
			field = 4
		case "最近来源地址":
			field = 5
		case "最近操作码":
			field = 6
		case "接收计数":
			field = 7
		case "发送计数":
			field = 8
		case "客户端最近状态":
			field = 9
		case "客户端状态有效":
			field = 10
		}
		out.WriteString(fmt.Sprintf("%s%s = tile_ble_mesh_read(%d);\n", pad, rv, field))
	}
}
