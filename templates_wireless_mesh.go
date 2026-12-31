//go:build !js

package main

import (
	"fmt"
	"strings"
)

type wirelessTemplateSeed struct {
	Meta  ProjectTemplate
	Build func() *Project
}

func wirelessTemplateSlug(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(s, "-", "_"), ".", "_"))
}

func wirelessBandLabel(freq string) string {
	if strings.HasPrefix(freq, "2426") {
		return "2.4GHz"
	}
	return freq + "MHz"
}

func wirelessTemplateSeeds() []wirelessTemplateSeed {
	seeds := []wirelessTemplateSeed{
		{
			Meta: ProjectTemplate{ID: "lora-mesh-network", Category: TemplateCategoryWireless, Name: "LoRa Mesh 多跳自组网", Badge: "LoRa Mesh", Chip: "STM32F103C8T6",
				Description: "任意 LoRa 模组（默认 Ra-01SC）多跳 Mesh：改 my_node/peer_node 即可部署多块板，自动去重、ACK、中继，串口打印来源/跳数/RSSI。"},
			Build: BuildLoRaMeshTemplate,
		},
		{
			Meta: ProjectTemplate{ID: "lora-wifi-gateway", Category: TemplateCategoryWireless, Name: "LoRa + WiFi 网关（MQTT 上报 + 下行回复）", Badge: "LoRa+WiFi网关", Chip: "STM32F103C8T6",
				Description: "STM32 + Ra-01SC + 串口 AT WiFi（ESP8266/ESP32 AT）：接收 LoRa Mesh 节点数据，封装 JSON 上报 MQTT/TCP 并向节点回复下行 ACK。"},
			Build: BuildLoRaWiFiGatewayTemplate,
		},
		{
			Meta: ProjectTemplate{ID: "wifi-mesh-network", Category: TemplateCategoryWireless, Name: "WiFi Mesh 自组网（ESP32 自动选根）", Badge: "WiFi Mesh", Chip: "ESP32",
				Description: "ESP32 ESP-WIFI-MESH：同一工程烧录多块板自动选根，子节点每 3 秒上报心跳，根节点广播转发数据，实时读取层级与节点数。"},
			Build: BuildWiFiMeshTemplate,
		},
		{
			Meta: ProjectTemplate{ID: "ble-mesh-onoff", Category: TemplateCategoryWireless, Name: "BLE Mesh 开关节点（服务端+客户端）", Badge: "BLE Mesh", Chip: "ESP32",
				Description: "ESP32 ESP-BLE-MESH Generic OnOff：nRF Mesh App 配网后可控制 GPIO2 LED，同时每 5 秒向 0xFFFF 群发开关指令。"},
			Build: BuildBLEMeshTemplate,
		},
	}
	for _, s := range LoRaPingPongSpecs() {
		spec := s
		slug := strings.ToLower(strings.ReplaceAll(spec.Module, "-", "-"))
		band := wirelessBandLabel(spec.FreqMHz)
		common := fmt.Sprintf("%s（%s）%sMHz / BW%s / SF%s / CR%s / %s dBm", spec.Module, spec.Chip, spec.FreqMHz, spec.Bandwidth, spec.SF, spec.CR, spec.Power)
		seeds = append(seeds,
			wirelessTemplateSeed{
				Meta: ProjectTemplate{
					ID: "pingpong-lora-" + slug + "-master", Category: TemplateCategoryWireless,
					Name: spec.Module + " PingPong 主机（" + band + "）", Badge: "LoRa 主机 · " + band, Chip: "STM32F103C8T6",
					Description: "LoRa PingPong 主机：" + common + "，统一空口参数，与同频段任意从机互通。",
				},
				Build: func() *Project { return BuildLoRaPingPongProject(spec) },
			},
			wirelessTemplateSeed{
				Meta: ProjectTemplate{
					ID: "pingpong-lora-" + slug + "-slave", Category: TemplateCategoryWireless,
					Name: spec.Module + " PingPong 从机（" + band + "）", Badge: "LoRa 从机 · " + band, Chip: "STM32F103C8T6",
					Description: "LoRa PingPong 从机：" + common + "，只回复 PONG，与同频段任意主机互通。",
				},
				Build: func() *Project { return BuildLoRaPingPongSlaveProject(spec) },
			},
		)
	}
	for _, s := range RadioPingPongSpecs() {
		spec := s
		slug := wirelessTemplateSlug(spec.Module)
		family := spec.Family
		label := family
		if family == "2.4G" {
			label = "2.4GHz"
		}
		seeds = append(seeds,
			wirelessTemplateSeed{
				Meta: ProjectTemplate{
					ID: "pingpong-radio-" + slug + "-master", Category: TemplateCategoryWireless,
					Name: spec.Module + " PingPong 主机（" + label + "）", Badge: family + " 主机", Chip: "STM32F103C8T6",
					Description: "无线 PingPong 主机：" + spec.Module + "（" + spec.Chip + "）" + spec.Band + "，与同型号从机互通测试。",
				},
				Build: func() *Project { return buildRadioPingPongProject(spec, true) },
			},
			wirelessTemplateSeed{
				Meta: ProjectTemplate{
					ID: "pingpong-radio-" + slug + "-slave", Category: TemplateCategoryWireless,
					Name: spec.Module + " PingPong 从机（" + label + "）", Badge: family + " 从机", Chip: "STM32F103C8T6",
					Description: "无线 PingPong 从机：" + spec.Module + "（" + spec.Chip + "）" + spec.Band + "，只回复 PONG，与同型号主机互通。",
				},
				Build: func() *Project { return buildRadioPingPongProject(spec, false) },
			},
		)
	}
	return seeds
}

func init() {
	seeds := wirelessTemplateSeeds()
	add := make([]ProjectTemplate, 0, len(seeds))
	for _, seed := range seeds {
		meta := seed.Meta
		meta.Build = presetJSONBuilder(meta.ID)
		add = append(add, meta)
	}
	presetProjectTemplateMeta = append(presetProjectTemplateMeta, add...)
}
