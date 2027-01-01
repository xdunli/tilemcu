package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMultiVendorModelCatalogAndSearch(t *testing.T) {
	// Multi-vendor wireless catalog: every model has its own blocks.
	for _, want := range []string{
		"Ra-01", "E19-433M20S2", "RFM95W-868S2", "DRF1278F",
		"E22-400T22S", "E220-400T22S", "E32-433T20D",
		"Ra-08", "Ra-09", "Ra-09H", "LSD4WN-2B51M90", "LM401-A",
		"ESP-01S", "ESP32-S3-WROOM-1", "BC26", "Air780E", "SIM800C", "HC-05", "NEO-6M-0-001", "ATGM336H-5N",
		"NRF24L01+", "XL2400", "LT8920", "Ai-SG01", "BU03",
	} {
		if ModuleByName(want) == nil {
			t.Fatalf("model catalog missing %s", want)
		}
	}

	type searchCase struct {
		query string
		want  []string
	}
	cases := []searchCase{
		{"Ra-01", []string{"Ra-01 初始化", "Ra-01 LoRa 参数配置", "Ra-01 LoRaWAN 入网"}},
		{"E22-400T22S", []string{"E22-400T22S 初始化", "E22-400T22S LoRa 参数配置"}},
		{"E220-400T22S", []string{"E220-400T22S 初始化", "E220-400T22S LoRa 参数配置"}},
		{"Ra-08", []string{"Ra-08 初始化", "Ra-08 LoRaWAN 参数配置", "Ra-08 LoRaWAN 入网"}},
		{"ESP-01S", []string{"ESP-01S 初始化", "ESP-01S AT 指令收发", "ESP-01S 连接 WiFi 热点"}},
		{"MQ-2", []string{"MQ-2 初始化", "MQ-2 读取气体浓度"}},
		{"DHT11", []string{"DHT11 初始化", "DHT11 读取温度", "DHT11 读取湿度"}},
		{"HC-SR501", []string{"HC-SR501 初始化", "HC-SR501 读取人体感应"}},
	}
	for _, tc := range cases {
		defs := SearchModelBlocks(tc.query)
		names := map[string]bool{}
		for _, d := range defs {
			names[d.Name] = true
		}
		for _, w := range tc.want {
			if !names[w] {
				got := make([]string, 0, len(defs))
				for _, d := range defs {
					got = append(got, d.Name)
				}
				t.Fatalf("search %q missing %q, got %v", tc.query, w, got)
			}
		}
	}

	// Model-specific blocks pin the model and hide the locked parameter.
	for _, d := range SearchModelBlocks("Ra-01") {
		if d.Name == "Ra-01 LoRa 参数配置" {
			foundLocked := false
			for _, pd := range d.Params {
				if pd.Key == "module" {
					foundLocked = pd.Locked && pd.Default == "Ra-01"
				}
			}
			if !foundLocked {
				t.Fatalf("model block must pin module=Ra-01: %+v", d.Params)
			}
			if d.Type != "model.ra_01.lora.config" {
				t.Fatalf("unexpected type %s", d.Type)
			}
		}
	}
	if ModelBlockCount() < 400 {
		t.Fatalf("model-specific block catalog too small: %d", ModelBlockCount())
	}
	// Partial model queries keep one model's operations grouped together.
	partial := SearchModelBlocks("Ra-0")
	seenPartial := map[string]bool{}
	for i, d := range partial {
		if i >= 16 {
			break
		}
		seenPartial[d.Name] = true
	}
	if !seenPartial["Ra-01 初始化"] || !seenPartial["Ra-01 LoRa 参数配置"] || !seenPartial["Ra-01 LoRaWAN 入网"] {
		t.Fatalf("partial query Ra-0 must keep Ra-01 init/config/join together in top results")
	}
}

func TestModelBlocksGenerateRealInterfaceCodeAndCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	p := NewProject("model_blocks_test", "STM32F103C8T6")
	r := p.Main()
	link := func(from, to *Block, fromPort, toPort string) {
		r.Edges = append(r.Edges, Edge{ID: p.NextEdgeID(r), From: from.ID, FromPort: fromPort, To: to.ID, ToPort: toPort})
	}
	chain := []*Block{}
	addType := func(typ string) *Block {
		b := p.AddBlock(r, typ, 0, 0)
		if b == nil {
			t.Fatalf("AddBlock(%s) returned nil", typ)
		}
		if len(chain) > 0 {
			link(chain[len(chain)-1], b, "out", "in")
		}
		chain = append(chain, b)
		return b
	}
	find := func(query, name string) *BlockDef {
		for _, d := range SearchModelBlocks(query) {
			if d.Name == name {
				return d
			}
		}
		t.Fatalf("model block %q not found for %q", name, query)
		return nil
	}
	// SPI LoRa chain: init -> config -> send -> on_receive -> callback
	addType(find("Ra-01", "Ra-01 初始化").Type)
	addType(find("Ra-01", "Ra-01 LoRa 参数配置").Type)
	addType(find("Ra-01", "Ra-01 LoRa 发送").Type)
	onRecv := addType(find("Ra-01", "Ra-01 监听消息（接收回调）").Type)
	recvCB := p.AddBlock(r, "code.raw", 0, 0)
	recvCB.Params["code"] = "sensor_value = 1;"
	link(onRecv, recvCB, "isr", "in")
	// UART AT chain: ESP-01S init -> WiFi join -> TCP connect -> URC
	addType(find("ESP-01S", "ESP-01S 初始化").Type)
	addType(find("ESP-01S", "ESP-01S 连接 WiFi 热点").Type)
	addType(find("ESP-01S", "ESP-01S 建立 TCP 连接").Type)
	urc := addType(find("ESP-01S", "ESP-01S 监听 URC / 收到消息").Type)
	urcCB := p.AddBlock(r, "code.raw", 0, 0)
	urcCB.Params["code"] = "wifi_ok = 2;"
	link(urc, urcCB, "isr", "in")
	// Component model blocks: DHT11 init + read temp, MQ-2 init + ppm.
	addType(find("DHT11", "DHT11 初始化").Type)
	addType(find("DHT11", "DHT11 读取温度").Type)
	addType(find("MQ-2", "MQ-2 初始化").Type)
	addType(find("MQ-2", "MQ-2 读取气体浓度").Type)
	// Additional profiles: SX126x, nRF24, LoRa AT, LoRaWAN AT, GNSS, UWB.
	addType(find("Ra-01S", "Ra-01S 初始化").Type)
	addType(find("Ra-01S", "Ra-01S LoRa 参数配置").Type)
	addType(find("NRF24L01+", "NRF24L01+ 初始化").Type)
	addType(find("NRF24L01+", "NRF24L01+ 寄存器配置指令").Type)
	addType(find("NRF24L01+", "NRF24L01+ 2.4G 发送").Type)
	nrfOn := addType(find("NRF24L01+", "NRF24L01+ 监听消息（接收回调）").Type)
	nrfCB := p.AddBlock(r, "code.raw", 0, 0)
	nrfCB.Params["code"] = "sensor_value = 3;"
	link(nrfOn, nrfCB, "isr", "in")
	addType(find("E22-400T22S", "E22-400T22S 初始化").Type)
	addType(find("E22-400T22S", "E22-400T22S LoRa 参数配置").Type)
	addType(find("E22-400T22S", "E22-400T22S LoRa 进入接收").Type)
	addType(find("Ra-08", "Ra-08 初始化").Type)
	addType(find("Ra-08", "Ra-08 LoRaWAN 参数配置").Type)
	addType(find("Ra-08", "Ra-08 LoRaWAN 入网").Type)
	addType(find("Ra-08", "Ra-08 LoRaWAN 发送上行").Type)
	addType(find("Ra-08", "Ra-08 LoRaWAN 接收下行").Type)
		addType(find("Ra-09", "Ra-09 初始化").Type)
		addType(find("Ra-09", "Ra-09 LoRaWAN 参数配置").Type)
		addType(find("Ra-09", "Ra-09 LoRaWAN 入网").Type)
		addType(find("Ra-09", "Ra-09 LoRaWAN 发送上行").Type)
		addType(find("Ra-09", "Ra-09 LoRaWAN 接收下行").Type)
	addType(find("NEO-6M-0-001", "NEO-6M-0-001 初始化").Type)
	addType(find("NEO-6M-0-001", "NEO-6M-0-001 接收 NMEA 数据").Type)
	addType(find("BU03", "BU03 初始化").Type)
	addType(find("BU03", "BU03 UWB 测距").Type)
	// A write op from the relay family.
	if defs := ModelBlocksForFamily("relay"); len(defs) > 0 {
		for _, d := range defs {
			if d.OpType == "component.init" || d.OpType == "component.write" {
				addType(d.Type)
				if d.OpType == "component.write" {
					break
				}
			}
		}
	}

	gp := GenerateProject(p)
	byPath := map[string]string{}
	dir := t.TempDir()
	for _, f := range gp.Files {
		byPath[f.Path] = f.Content
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	blocksSrc := byPath["Core/Src/blocks.c"]
	driverSrc := byPath["drivers/ra_01_driver.h"]
	if !strings.Contains(blocksSrc, "TileMCU_Ra_01_LoraConfig") && !strings.Contains(byPath["drivers/ra_01_driver.h"], "tile_spi_transfer") {
		t.Fatalf("Ra-01 SPI driver must use real SPI transfer, not trace stubs")
	}
	if !strings.Contains(driverSrc, "tile_spi_transfer") || !strings.Contains(driverSrc, "_ReadReg") || !strings.Contains(driverSrc, "_WriteReg") {
		t.Fatalf("Ra-01 driver missing SPI register access implementation")
	}
	if !strings.Contains(byPath["Core/Inc/blocks.h"], "ra_01_driver.h") {
		t.Fatalf("blocks.h must include ra_01_driver.h")
	}
	mainSrc := byPath["Core/Src/main.c"]
	if !strings.Contains(mainSrc, "TileMCU_Ra_01_LoraConfig") {
		t.Fatalf("Ra-01 model blocks must call the Ra-01 driver; main.c=\n%s", mainSrc)
	}
	if !strings.Contains(mainSrc, "tile_uart_init") || !strings.Contains(mainSrc, "TileMCU_ESP_01S_WiFiJoin") || !strings.Contains(mainSrc, "TileMCU_ESP_01S_OnURC") {
		t.Fatalf("ESP-01S UART/AT chain missing real UART/AT calls; main.c=\n%s", mainSrc)
	}
	if !strings.Contains(byPath["drivers/esp_01s_driver.h"], "tile_at_wifi_join") {
		t.Fatalf("ESP-01S driver must call AT HAL, not trace stubs")
	}
	if !strings.Contains(mainSrc, "tile_spi_init") {
		t.Fatalf("Ra-01 init must initialize SPI pins; main.c=\n%s", mainSrc)
	}
	if _, ok := byPath["Core/Inc/tile_model_ids.h"]; !ok {
		t.Fatalf("generated model id header missing")
	}
	out := filepath.Join(dir, "model_sim.exe")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out}
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated model-block C failed to compile: %v\n%s", err, string(dump))
	}
}
