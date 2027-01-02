package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func meshTestProject(chip string, blocks ...*Block) *Project {
	p := NewProject("mesh-test", chip)
	r := p.Main()
	for i, b := range blocks {
		if b.ID == "" {
			b.ID = fmt.Sprintf("b%d", i+1)
		}
		r.Blocks = append(r.Blocks, b)
	}
	for i := 1; i < len(blocks); i++ {
		r.Edges = append(r.Edges, Edge{
			ID: fmt.Sprintf("e%d", i), From: blocks[i-1].ID, FromPort: "out",
			To: blocks[i].ID, ToPort: "in",
		})
	}
	return p
}

func generatedAllText(gp *GeneratedProject) string {
	var all strings.Builder
	for _, f := range gp.Files {
		all.WriteString("\n/* FILE: " + f.Path + " */\n")
		all.WriteString(f.Content)
		all.WriteByte('\n')
	}
	return all.String()
}

func loraBaseBlocks(module, inst string) []*Block {
	return []*Block{
		{Type: "module.init", Params: map[string]string{
			"module": module, "instance": inst, "spi": "SPI1", "cs": "PA4", "irq": "PB0",
			"rst_n": "PB1", "busy": "PB2", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
		}},
		{Type: "lora.config", Params: map[string]string{
			"module": module, "instance": inst, "frequency": "470.5", "bandwidth": "125",
			"sf": "9", "cr": "4/5", "power": "17", "sync": "0x12", "crc": "开启", "preamble": "8",
		}},
	}
}

func TestWirelessMeshBlocksRegistered(t *testing.T) {
	for _, typ := range []string{
		"lora.mesh_init", "lora.mesh_send", "lora.mesh_poll", "lora.mesh_read",
		"gateway.lora_wifi_init", "gateway.lora_wifi_poll", "gateway.lora_wifi_reply",
		"wifimesh.init", "wifimesh.send", "wifimesh.poll", "wifimesh.read",
		"ble_mesh.init", "ble_mesh.server_set", "ble_mesh.client_set", "ble_mesh.read",
	} {
		d := BlockDefByType(typ)
		if d == nil {
			t.Fatalf("missing block definition %s", typ)
		}
		if d.Name == "" || d.Description == "" {
			t.Fatalf("block %s missing name/description", typ)
		}
	}
}

func TestLoRaMeshCodegenAndHostCompile(t *testing.T) {
	blocks := loraBaseBlocks("Ra-01", "lora_main")
	blocks = append(blocks,
		&Block{Type: "lora.mesh_init", Params: map[string]string{
			"module": "Ra-01", "instance": "lora_main", "node_id": "2", "max_hops": "3",
			"relay": "开启", "tx_wait_ms": "120", "variable": "mesh_ok",
		}},
		&Block{Type: "lora.mesh_send", Params: map[string]string{
			"module": "Ra-01", "instance": "lora_main", "dest": "1", "data_mode": "格式化文本",
			"payload": "node=%d ok=%d", "args": "2, mesh_ok", "want_ack": "需要",
			"timeout_ms": "1500", "variable": "mesh_sent",
		}},
		&Block{Type: "lora.mesh_poll", Params: map[string]string{
			"module": "Ra-01", "instance": "lora_main", "variable": "mesh_got",
			"payload_var": "mesh_msg", "src_var": "mesh_from", "hops_var": "mesh_hops", "rssi_var": "mesh_rssi",
		}},
		&Block{Type: "lora.mesh_read", Params: map[string]string{
			"module": "Ra-01", "instance": "lora_main", "field": "接收计数", "variable": "mesh_rx",
		}},
	)
	gp := GenerateProject(meshTestProject("STM32F103C8T6", blocks...))
	all := generatedAllText(gp)
	for _, want := range []string{
		"tile_lora_mesh_init(\"lora_main\", &tile_lora_mesh_radio_lora_main",
		"tile_lora_mesh_send(\"lora_main\", (int)(1),",
		"snprintf(mesh_tx_buf, sizeof(mesh_tx_buf), \"node=%d ok=%d\", 2, mesh_ok);",
		"tile_lora_mesh_poll(\"lora_main\")",
		"tile_lora_mesh_copy_payload(\"lora_main\", mesh_msg",
		"tile_lora_mesh_read(\"lora_main\", 8)",
		"static const tile_lora_mesh_radio_t tile_lora_mesh_radio_lora_main",
		"static int tile_lora_mesh_init",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("LoRa Mesh generated code missing %q", want)
		}
	}
	if strings.Contains(all, "%!") {
		t.Errorf("LoRa Mesh generated code contains fmt artifacts")
	}
	compileGeneratedHost(t, gp)
}

func TestLoRaGatewayCodegenAndHostCompile(t *testing.T) {
	blocks := loraBaseBlocks("Ra-01", "lora_gw")
	blocks = append(blocks,
		&Block{Type: "gateway.lora_wifi_init", Params: map[string]string{
			"module": "Ra-01", "instance": "lora_gw", "uart_instance": "USART2",
			"ssid": "TileLab", "password": "12345678", "wifi_timeout_ms": "15000",
			"uplink": "MQTT", "host": "broker.emqx.io", "port": "1883",
			"topic": "tilemcu/gw", "client_id": "gw1", "node_id": "1",
			"max_hops": "3", "relay": "开启", "tx_wait_ms": "120", "variable": "gw_ok",
		}},
		&Block{Type: "gateway.lora_wifi_poll", Params: map[string]string{
			"module": "Ra-01", "instance": "lora_gw", "variable": "gw_got",
			"src_var": "gw_src", "payload_var": "gw_msg", "rssi_var": "gw_rssi", "hops_var": "gw_hops",
		}},
		&Block{Type: "gateway.lora_wifi_reply", Params: map[string]string{
			"module": "Ra-01", "instance": "lora_gw", "dest": "0", "data_mode": "固定文本",
			"payload": "led_on", "want_ack": "不需要", "timeout_ms": "1500", "variable": "gw_reply_ok",
		}},
	)
	gp := GenerateProject(meshTestProject("STM32F103C8T6", blocks...))
	all := generatedAllText(gp)
	for _, want := range []string{
		"tile_lora_gateway_init(\"lora_gw\", &tile_lora_mesh_radio_lora_gw, \"USART2\", \"TileLab\"",
		"tile_lora_gateway_poll(\"lora_gw\")",
		"tile_lora_gateway_reply(\"lora_gw\", (int)(0),",
		"tile_lora_gateway_payload",
		"tile_at_mqtt_publish",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("LoRa+WiFi gateway generated code missing %q", want)
		}
	}
	compileGeneratedHost(t, gp)
}

func TestWiFiMeshCodegenAndHostCompile(t *testing.T) {
	blocks := []*Block{
		{Type: "wifimesh.init", Params: map[string]string{
			"mesh_id": "C0FFEE", "channel": "1", "router_ssid": "YOUR_WIFI_SSID",
			"router_password": "YOUR_WIFI_PASSWORD", "ap_password": "CHANGE_ME_MESH",
			"root_mode": "固定为根节点", "max_layer": "6", "timeout_ms": "15000", "variable": "mesh_ok",
		}},
		{Type: "wifimesh.send", Params: map[string]string{
			"target": "广播子节点（仅根节点）", "target_mac": "001122334455",
			"data_mode": "格式化文本", "payload": "temp=%d", "args": "25", "variable": "mesh_sent",
		}},
		{Type: "wifimesh.poll", Params: map[string]string{
			"variable": "mesh_got", "payload_var": "mesh_msg", "src_var": "mesh_from", "len_var": "mesh_len",
		}},
		{Type: "wifimesh.read", Params: map[string]string{"field": "层级", "variable": "mesh_info"}},
	}
	gp := GenerateProject(meshTestProject("ESP32", blocks...))
	all := generatedAllText(gp)
	for _, want := range []string{
		"#define TILE_USES_WIFI_MESH 1",
		"tile_wifimesh_init(\"C0FFEE\", 1, \"YOUR_WIFI_SSID\", \"YOUR_WIFI_PASSWORD\", \"CHANGE_ME_MESH\", 1, 6, 15000)",
		"tile_wifimesh_send(mesh_tx_data, mesh_tx_len, 2, \"001122334455\")",
		"tile_wifimesh_poll()",
		"tile_wifimesh_copy_msg(mesh_msg,",
		"tile_wifimesh_read(1)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("WiFi Mesh generated code missing %q", want)
		}
	}
	compileGeneratedHost(t, gp)
}

func TestBLEMeshCodegenAndHostCompile(t *testing.T) {
	blocks := []*Block{
		{Type: "ble_mesh.init", Params: map[string]string{
			"role": "服务端+客户端", "device_name": "TileNode", "led_gpio": "2",
			"relay": "开启", "ttl": "7", "variable": "ble_mesh_ok",
		}},
		{Type: "ble_mesh.server_set", Params: map[string]string{
			"state": "开启", "publish": "同时发布状态", "variable": "ble_set_ok",
		}},
		{Type: "ble_mesh.client_set", Params: map[string]string{
			"target": "0xFFFF", "state": "开启", "ack": "需要状态应答", "ttl": "7", "variable": "ble_sent",
		}},
		{Type: "ble_mesh.read", Params: map[string]string{"field": "服务端开关状态", "variable": "ble_info"}},
	}
	p := meshTestProject("ESP32", blocks...)
	gp := GenerateProject(p)
	all := generatedAllText(gp)
	for _, want := range []string{
		"#define TILE_USES_BLE_MESH 1",
		"tile_ble_mesh_init(2, \"TileNode\", 2, 1, 7)",
		"tile_ble_mesh_server_set(1, 1)",
		"tile_ble_mesh_client_set((int)(0xFFFF), 1, 1, 7)",
		"tile_ble_mesh_read(4)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("BLE Mesh generated code missing %q", want)
		}
	}
	compileGeneratedHost(t, gp)

	if !projectHasBlockPrefix(p, "ble_mesh.") {
		t.Fatal("projectHasBlockPrefix(ble_mesh.) = false")
	}
	real := GenerateProjectForTarget(p)
	realAll := generatedAllText(real)
	for _, want := range []string{
		"bsp_ble_mesh_init",
		"CONFIG_BLE_MESH=y",
		"BSP_USES_BLE_MESH",
		"CONFIG_BT_BLUEDROID_ENABLED=y",
	} {
		if !strings.Contains(realAll, want) {
			t.Errorf("BLE Mesh ESP-IDF export missing %q", want)
		}
	}
}

func TestWirelessMeshProjectTemplates(t *testing.T) {
	cases := []struct {
		name string
		p    *Project
		want []string
	}{
		{"lora-mesh", BuildLoRaMeshTemplate(), []string{"tile_lora_mesh_init", "tile_lora_mesh_poll", "tile_lora_mesh_send"}},
		{"lora-wifi-gateway", BuildLoRaWiFiGatewayTemplate(), []string{"tile_lora_gateway_init", "tile_lora_gateway_poll", "tile_lora_gateway_reply", "tile_at_mqtt_publish"}},
		{"wifi-mesh", BuildWiFiMeshTemplate(), []string{"tile_wifimesh_init", "tile_wifimesh_send", "tile_wifimesh_poll"}},
		{"ble-mesh", BuildBLEMeshTemplate(), []string{"tile_ble_mesh_init", "tile_ble_mesh_client_set", "tile_ble_mesh_read"}},
	}
	for _, tc := range cases {
		if tc.p == nil {
			t.Fatalf("%s builder returned nil", tc.name)
		}
		if len(tc.p.Routines) == 0 || len(tc.p.Main().Blocks) < 8 || len(tc.p.Main().Edges) < 7 {
			t.Fatalf("%s template too small: %d blocks / %d edges", tc.name, len(tc.p.Main().Blocks), len(tc.p.Main().Edges))
		}
		for _, b := range tc.p.Main().Blocks {
			if b.Type == "code.custom" || b.Type == "code.raw" || b.Type == "code.function" {
				t.Fatalf("%s template must use native blocks only, found %s", tc.name, b.Type)
			}
		}
		gp := GenerateProject(tc.p)
		all := generatedAllText(gp)
		for _, want := range tc.want {
			if !strings.Contains(all, want) {
				t.Errorf("%s generated code missing %q", tc.name, want)
			}
		}
		if strings.Contains(all, "%!") {
			t.Errorf("%s generated code contains fmt artifacts", tc.name)
		}
		compileGeneratedHost(t, gp)
	}

	// ESP-IDF export for the two ESP32 templates must contain the real IDF implementations.
	for _, p := range []*Project{BuildWiFiMeshTemplate(), BuildBLEMeshTemplate()} {
		real := generatedAllText(GenerateProjectForTarget(p))
		for _, want := range []string{"bsp_wifimesh_init", "esp_mesh_start", "bsp_ble_mesh_init"} {
			if !strings.Contains(real, want) {
				t.Errorf("%s ESP-IDF export missing %q", p.Name, want)
			}
		}
	}
}

// TestSyncWirelessTemplateGraphs writes the Mesh/gateway and PingPong template
// graphs into assets/lazy/project_templates.json. Run with
// TILEMCU_SYNC_WIRELESS_TEMPLATES=1 after changing the builders.
func TestSyncWirelessTemplateGraphs(t *testing.T) {
	if os.Getenv("TILEMCU_SYNC_WIRELESS_TEMPLATES") != "1" {
		t.Skip("set TILEMCU_SYNC_WIRELESS_TEMPLATES=1 to refresh wireless template graphs")
	}
	path := filepath.Join("assets", "lazy", "project_templates.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	seeds := wirelessTemplateSeeds()
	for _, seed := range seeds {
		p := seed.Build()
		if p == nil {
			t.Fatalf("template %s builder returned nil", seed.Meta.ID)
		}
		if strings.TrimSpace(p.Description) == "" {
			p.Description = seed.Meta.Description
		}
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("marshal %s: %v", seed.Meta.ID, err)
		}
		payload[seed.Meta.ID] = string(data)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		t.Fatalf("encode payload: %v", err)
	}
	if err := os.WriteFile(path, bytes.TrimSpace(buf.Bytes()), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	t.Logf("updated %s with %d wireless template graphs", path, len(seeds))
}

func TestWirelessTemplateCatalogEntries(t *testing.T) {
	seeds := wirelessTemplateSeeds()
	if len(seeds) != 52 {
		t.Fatalf("expected 52 wireless template seeds (4 mesh/gateway + 48 pingpong), got %d", len(seeds))
	}
	seen := map[string]bool{}
	for _, seed := range seeds {
		id := seed.Meta.ID
		if seen[id] {
			t.Fatalf("duplicate wireless template id %s", id)
		}
		seen[id] = true
		tpl := TemplateByID(id)
		if tpl == nil {
			t.Fatalf("template %s not registered in catalog", id)
		}
		if TemplateCategoryOf(*tpl) != TemplateCategoryWireless {
			t.Errorf("template %s category = %q", id, TemplateCategoryOf(*tpl))
		}
		p := buildPresetTemplateProject(id)
		if p == nil || p.Main() == nil || len(p.Main().Blocks) == 0 {
			t.Fatalf("template %s graph unavailable or empty", id)
		}
		if p.Chip != seed.Meta.Chip {
			t.Errorf("template %s chip = %q, want %q", id, p.Chip, seed.Meta.Chip)
		}
		for _, b := range p.Main().Blocks {
			if b.Type == "code.custom" || b.Type == "code.raw" || b.Type == "code.function" {
				t.Fatalf("template %s contains raw code block %s", id, b.Type)
			}
		}
		if strings.HasPrefix(id, "pingpong-") {
			if len(p.Main().Blocks) < 25 || len(p.Main().Edges) < 25 {
				t.Errorf("template %s too small: %d blocks / %d edges", id, len(p.Main().Blocks), len(p.Main().Edges))
			}
		}
	}
	for _, id := range []string{"lora-mesh-network", "lora-wifi-gateway", "wifi-mesh-network", "ble-mesh-onoff"} {
		gp := GenerateProject(buildPresetTemplateProject(id))
		for _, w := range gp.Warnings {
			if strings.Contains(w, "未知") || strings.Contains(w, "不支持") {
				t.Errorf("template %s codegen warning: %s", id, w)
			}
		}
	}
}

func TestWirelessMeshSTM32Export(t *testing.T) {
	for _, tc := range []struct {
		id   string
		want []string
	}{
		{"lora-mesh-network", []string{"ra_01sc_driver.h", "bsp_lora_mesh_init", "bsp_lora_mesh_poll", "bsp_lora_mesh_send"}},
		{"lora-wifi-gateway", []string{"ra_01sc_driver.h", "bsp_lora_gateway_init", "bsp_at_mqtt_publish", "bsp_lora_gateway_reply"}},
	} {
		p := buildPresetTemplateProject(tc.id)
		if p == nil {
			t.Fatalf("missing template %s", tc.id)
		}
		out := t.TempDir()
		if _, err := ExportProject(p, out); err != nil {
			t.Fatalf("%s STM32 export failed: %v", tc.id, err)
		}
		var all strings.Builder
		_ = filepath.Walk(out, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(out, path)
			all.WriteString("\n/* " + rel + " */\n")
			if strings.HasSuffix(strings.ToLower(path), ".c") || strings.HasSuffix(strings.ToLower(path), ".h") ||
				strings.HasSuffix(strings.ToLower(path), ".uvprojx") {
				if data, rerr := os.ReadFile(path); rerr == nil {
					all.Write(data)
				}
			}
			return nil
		})
		text := all.String()
		for _, want := range tc.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s STM32 export missing %q", tc.id, want)
			}
		}
	}
}
