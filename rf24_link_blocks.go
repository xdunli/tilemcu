package main

// buildRF24LinkBlockDefs defines the native nRF24L01 reliable link blocks.
// The frame protocol (CRC16, ACK, retransmit, node table, heartbeat timeout)
// lives in tile_rf24.c so any project can use it without writing C blocks.
func buildRF24LinkBlockDefs() []*BlockDef {
	ioIn, ioOut := inOut()
	return []*BlockDef{
		{
			Type:        "rf24.link_init",
			Name:        "nRF24 可靠链路初始化",
			Category:    CatPeripheral,
			Description: "初始化 nRF24L01 并启用可靠帧协议（32 字节帧、CRC16、应答、重试、节点表）。主机选择“主机”，从机选择“从机”并填写节点号 1/2。",
			Inputs:      ioIn,
			Outputs:     ioOut,
			Params: []ParamDef{
				{Key: "role", Label: "角色", Kind: "select", Default: "从机", Options: []string{"从机", "主机"}},
				{Key: "node_id", Label: "节点号", Kind: "number", Default: "1"},
				{Key: "spi", Label: "SPI 实例", Kind: "text", Default: "SPI1"},
				pinParam("sck", "SCK", "PA5"),
				pinParam("mosi", "MOSI", "PA7"),
				pinParam("miso", "MISO", "PA6"),
				pinParam("cs", "CSN", "PA4"),
				pinParam("ce", "CE", "PB0"),
				pinParam("irq", "IRQ（可选）", "PB1"),
				{Key: "channel", Label: "射频信道 (0-125)", Kind: "number", Default: "40"},
			},
			CodeTemplate: "nf24_link_init({role}, {node_id}, {spi}, {sck}, {mosi}, {miso}, {cs}, {ce}, {channel});",
			MatchRules:   []string{"rf24 link init"},
		},
		{
			Type:        "rf24.link_send",
			Name:        "nRF24 可靠链路发送",
			Category:    CatPeripheral,
			Description: "从机向主机发送一帧数据：自动递增帧序号、CRC16、发送后等待主机 ACK，最多重试 3 次；连续失败会累计未应答次数。",
			Inputs:      ioIn,
			Outputs:     ioOut,
			Params: []ParamDef{
				{Key: "node_id", Label: "节点号", Kind: "number", Default: "1"},
				{Key: "type", Label: "帧类型", Kind: "select", Default: "温室数据", Options: []string{"温室数据", "充电间数据", "心跳"}},
				{Key: "data1", Label: "数据1（如温度×10）", Kind: "text", Default: "0"},
				{Key: "data2", Label: "数据2（如湿度×10）", Kind: "text", Default: "0"},
				{Key: "data3", Label: "数据3（如光照/烟雾）", Kind: "text", Default: "0"},
				{Key: "data4", Label: "数据4（如土壤/人员）", Kind: "text", Default: "0"},
				{Key: "variable", Label: "应答结果保存到变量", Kind: "variable", Default: "rf_ack"},
			},
			CodeTemplate: "rf_ack = nf24_link_send({node_id}, {type}, {data1}, {data2}, {data3}, {data4});",
			MatchRules:   []string{"rf24 link send"},
		},
		{
			Type:        "rf24.link_poll",
			Name:        "nRF24 可靠链路轮询（主机）",
			Category:    CatPeripheral,
			Description: "主机轮询接收：校验帧和 CRC16，更新对应节点的四项数据与信号质量，并立即回送 ACK。返回 1 表示收到一帧有效数据。",
			Inputs:      ioIn,
			Outputs:     ioOut,
			Params: []ParamDef{
				{Key: "variable", Label: "收到帧保存到变量", Kind: "variable", Default: "rf_rx"},
			},
			CodeTemplate: "rf_rx = nf24_link_poll();",
			MatchRules:   []string{"rf24 link poll"},
		},
		{
			Type:        "rf24.link_read",
			Name:        "nRF24 可靠链路读取字段",
			Category:    CatPeripheral,
			Description: "读取指定节点最新的一帧数据、帧序号、在线状态、信号质量、发送未应答次数等字段。从机可读“发送未应答次数/最近发送ACK”。",
			Inputs:      ioIn,
			Outputs:     ioOut,
			Params: []ParamDef{
				{Key: "node_id", Label: "节点号", Kind: "number", Default: "1"},
				{Key: "field", Label: "读取字段", Kind: "select", Default: "字段1", Options: []string{
					"字段1", "字段2", "字段3", "字段4", "帧序号", "在线状态", "信号质量", "距上次上报(ms)", "帧类型", "接收计数", "发送未应答次数", "最近发送ACK", "状态标志",
				}},
				{Key: "variable", Label: "保存到变量", Kind: "variable", Default: "rf_value"},
			},
			CodeTemplate: "rf_value = nf24_link_read({node_id}, {field});",
			MatchRules:   []string{"rf24 link read"},
		},
	}
}
