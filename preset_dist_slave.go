//go:build !js

package main

// Distributed greenhouse / charging-room slave templates (STM32F103C8T6).
// Both use native components for sensors + OLED, and the native nRF24 reliable
// link blocks (CRC16, ACK, retry, node table, heartbeat/miss counters).

const distSlaveHelperBase = `#include <stdio.h>
#include <string.h>
static char scr_line1[24] = "BOOT";
static char scr_line2[24] = "INIT";
static char scr_line3[24] = "NRF24";
static char scr_line4[24] = "LINK OK";

static int app_ema(int prev, int raw, int alpha)
{
    if (prev <= 0) return raw;
    return prev + ((raw - prev) * alpha) / 100;
}

static int app_map(int raw, int in_lo, int in_hi, int out_lo, int out_hi)
{
    if (in_hi == in_lo) return out_lo;
    if (in_lo < in_hi) {
        if (raw < in_lo) raw = in_lo;
        if (raw > in_hi) raw = in_hi;
        return out_lo + (raw - in_lo) * (out_hi - out_lo) / (in_hi - in_lo);
    }
    if (raw > in_lo) raw = in_lo;
    if (raw < in_hi) raw = in_hi;
    return out_lo + (in_lo - raw) * (out_hi - out_lo) / (in_lo - in_hi);
}

#if defined(__GNUC__) || defined(__clang__)
__attribute__((unused))
#endif
static void app_slave_filter_greenhouse(int light_raw, int soil_raw, int flame_raw,
                                        int *light_s, int *soil_pct, int *flame_pct)
{
    static int light_ema = 0, soil_ema = 0, flame_ema = 0;
    light_ema = app_ema(light_ema, light_raw, 25);
    soil_ema = app_ema(soil_ema, soil_raw, 25);
    flame_ema = app_ema(flame_ema, flame_raw, 25);
    *light_s = app_map(light_ema, 4095, 0, 0, 100);   /* 光照越强 ADC 越小，映射 0~100 */
    *soil_pct = app_map(soil_ema, 0, 4095, 100, 0);   /* 电阻式土壤湿度：ADC 越大越干 */
    *flame_pct = app_map(flame_ema, 0, 4095, 0, 100);
}

#if defined(__GNUC__) || defined(__clang__)
__attribute__((unused))
#endif
static void app_slave_filter_charge(int smoke_raw, int flame_raw, int *smoke_pct, int *flame_pct)
{
    static int smoke_ema = 0, flame_ema = 0;
    smoke_ema = app_ema(smoke_ema, smoke_raw, 25);
    flame_ema = app_ema(flame_ema, flame_raw, 25);
    *smoke_pct = app_map(smoke_ema, 0, 4095, 0, 100);
    *flame_pct = app_map(flame_ema, 0, 4095, 0, 100);
}
`

const distGreenhouseSlaveOLED = `
static void app_build_oled(int node, int temp_x10, int humi, int light, int soil,
                           int seq, int sig, int miss)
{
    if (temp_x10 < 0) temp_x10 = 0;
    snprintf(scr_line1, sizeof(scr_line1), "N%d T%d.%d H:%d", node, temp_x10 / 10, temp_x10 % 10, humi);
    snprintf(scr_line2, sizeof(scr_line2), "L:%4d S:%3d", light, soil);
    snprintf(scr_line3, sizeof(scr_line3), "F:%3d Q:%3d", seq, sig);
    if (miss >= 5) snprintf(scr_line4, sizeof(scr_line4), "HOST LOST!");
    else snprintf(scr_line4, sizeof(scr_line4), "LINK OK");
}
`

const distChargingSlaveOLED = `
static void app_build_oled(int node, int temp_x10, int humi, int smoke, int flame,
                           int person, int seq, int sig, int miss, int warmup)
{
    if (temp_x10 < 0) temp_x10 = 0;
    snprintf(scr_line1, sizeof(scr_line1), "N%d T%d.%d H:%d", node, temp_x10 / 10, temp_x10 % 10, humi);
    snprintf(scr_line2, sizeof(scr_line2), "SMK:%3d FLM:%2d", smoke, flame);
    snprintf(scr_line3, sizeof(scr_line3), "PIR:%d F:%3d Q:%3d", person, seq, sig);
    if (warmup) snprintf(scr_line4, sizeof(scr_line4), "MQ2 WARMUP");
    else if (miss >= 5) snprintf(scr_line4, sizeof(scr_line4), "HOST LOST!");
    else snprintf(scr_line4, sizeof(scr_line4), "LINK OK");
}
`

func addSlaveBaseVars(p *Project) {
	p.AddVariable("node_id", "int", "1", "本机节点号（A=1，B=2；复制工程后只需改这一个变量）")
	p.AddVariable("temp_c_raw", "int", "0", "AHT20 温度 ℃")
	p.AddVariable("temp_x10", "int", "0", "温度 ×10（250=25.0℃）")
	p.AddVariable("humi", "int", "0", "AHT20 相对湿度 %RH")
	p.AddVariable("seq", "int", "0", "当前帧序号")
	p.AddVariable("sig", "int", "0", "链路信号质量 0~100（按 ACK 未应答次数折算）")
	p.AddVariable("miss", "int", "0", "连续未收到主机 ACK 次数，>=5 提示主机失联")
	p.AddVariable("rf_ack", "int", "0", "最近一帧 ACK 应答结果 1成功/0失败")
	p.AddVariable("now_ms", "int", "0", "系统毫秒计时")
	p.AddVariable("last_tx_ms", "int", "0", "最近一次上报时间（毫秒）")
}

func addSlaveCommonInit(p *Project, add func(typ, label string, x, y float32, params map[string]string) *Block, x, y float32, charging bool) []*Block {
	bs := []*Block{}
	bs = append(bs, add("component.init", "AHT20 温湿度 (I2C1 PB6/PB7 0x38)", x, y, map[string]string{
		"component": "th_i2c", "instance": "aht1", "model": "AHT20", "pin": "-", "bus": "I2C1", "address": "0x38", "scl": "PB6", "sda": "PB7",
	}))
	y += 80
	if !charging {
		bs = append(bs, add("component.init", "光敏电阻 (PA0 ADC1)", x, y, map[string]string{
			"component": "light_adc", "instance": "light1", "model": "光敏电阻", "pin": "PA0", "bus": "ADC1", "address": "-",
		}))
		y += 80
		bs = append(bs, add("component.init", "YL-69 土壤湿度 (PA1 ADC1)", x, y, map[string]string{
			"component": "soil", "instance": "soil1", "model": "YL-69", "pin": "PA1", "bus": "ADC1", "address": "-",
		}))
		y += 80
		bs = append(bs, add("component.init", "火焰传感器 (PA2 ADC1)", x, y, map[string]string{
			"component": "flame", "instance": "flame1", "model": "YG1006", "pin": "PA2", "bus": "ADC1", "address": "-",
		}))
		y += 80
	} else {
		bs = append(bs, add("component.init", "MQ-2 烟雾传感器 (PA0 ADC1)", x, y, map[string]string{
			"component": "mq_gas", "instance": "mq2", "model": "MQ-2", "pin": "PA0", "bus": "ADC1", "address": "-",
		}))
		y += 80
		bs = append(bs, add("component.init", "火焰传感器 (PA1 ADC1)", x, y, map[string]string{
			"component": "flame", "instance": "flame1", "model": "YG1006", "pin": "PA1", "bus": "ADC1", "address": "-",
		}))
		y += 80
		bs = append(bs, add("component.init", "对射式红外人员检测 (PB12 GPIO)", x, y, map[string]string{
			"component": "ir_slot", "instance": "ir_person", "model": "对射式红外", "pin": "PB12", "bus": "GPIO", "address": "-",
		}))
		y += 80
	}
	bs = append(bs, add("oled.init", "SSD1306 OLED 128x64 (I2C1 PB6/PB7 0x3C)", x, y, map[string]string{
		"instance": "ssd1306", "interface": "I2C", "bus": "I2C1", "address": "0x3C", "driver": "SSD1306",
		"width": "128", "height": "64", "scl": "PB6", "sda": "PB7", "sck": "", "mosi": "", "miso": "", "cs": "",
	}))
	y += 80
	bs = append(bs, add("oled.font_chars", "按需导入 OLED 字符（ASCII 数字/字母/符号）", x, y, map[string]string{
		"chars": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ:.-! ",
	}))
	y += 80
	rfType := "温室数据"
	if charging {
		rfType = "充电间数据"
	}
	_ = rfType
	bs = append(bs, add("rf24.link_init", "nRF24L01 可靠链路初始化（从机，SPI1 PA5/PA7/PA6，CS PA4，CE PB0）", x, y, map[string]string{
		"role": "从机", "node_id": "node_id", "spi": "SPI1", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
		"cs": "PA4", "ce": "PB0", "irq": "PB1", "channel": "40",
	}))
	return bs
}

func buildDistGreenhouseSlave() *Project {
	p := NewProject("dist-greenhouse-slave", "STM32F103C8T6")
	p.Description = "分布式温室环境监测与语音预警系统 · 从机 A/B（STM32F103C8T6，默认节点1=A棚，复制模板把 node_id 变量改为 2 即 B 棚）：AHT20 温湿度(I2C1 PB6/PB7)、光敏电阻(PA0)、YL-69 土壤湿度(PA1)、火焰(PA2)，OLED(I2C1 PB7/PB6 0x3C) 显示棚号/温湿度/光照/土壤/帧号/信号质量；nRF24L01(SPI1 PA5/PA7/PA6，CS PA4，CE PB0) 每 2 秒用原生可靠帧协议上报棚号、温度×10、湿度、光照、土壤湿度、帧序号与 CRC16，等待主机 ACK，连续 5 次无应答提示主机失联。"
	p.Name = "温室从机（A/B 棚 F103C8T6）"
	main := p.Main()
	add := func(typ, label string, x, y float32, params map[string]string) *Block {
		b := p.AddBlock(main, typ, x, y)
		if b == nil {
			return nil
		}
		if label != "" {
			b.Label = label
		}
		for k, v := range params {
			b.Params[k] = v
		}
		return b
	}
	link := func(from, fromPort, to, toPort string) {
		p.AddEdge(main, from, fromPort, to, toPort)
	}
	chain := func(bs []*Block) {
		for i := 0; i+1 < len(bs); i++ {
			if bs[i] != nil && bs[i+1] != nil {
				link(bs[i].ID, "out", bs[i+1].ID, "in")
			}
		}
	}

	inits := addSlaveCommonInit(p, add, 40, 40, false)
	// 传感器与 OLED 共用 I2C1，nRF24 使用 SPI1；初始化顺序按硬件先慢后快。
	helper := distSlaveHelperBase + distGreenhouseSlaveOLED
	initHelper := add("code.global", "从机 OLED 字符串/滑动滤波辅助函数（文件作用域）", 40, 680, map[string]string{
		"code": helper,
	})
	inits = append(inits, initHelper)
	chain(inits)

	loop := add("flow.loop", "主循环：100ms 采集刷新，2s 可靠上报", 420, 40, map[string]string{"condition": "1"})
	if inits[len(inits)-1] != nil {
		link(inits[len(inits)-1].ID, "out", loop.ID, "in")
	}

	body := []*Block{
		add("component.read", "读 AHT20 温度 ℃", 680, 40, map[string]string{"component": "th_i2c", "instance": "aht1", "model": "AHT20", "channel": "temperature", "variable": "temp_c_raw"}),
		add("flow.set", "温度换算 ×10", 680, 105, map[string]string{"variable": "temp_x10", "value": "temp_c_raw * 10"}),
		add("component.read", "读 AHT20 湿度 %RH", 680, 170, map[string]string{"component": "th_i2c", "instance": "aht1", "model": "AHT20", "channel": "humidity", "variable": "humi"}),
		add("component.read", "读光敏电阻 ADC 原始值", 680, 235, map[string]string{"component": "light_adc", "instance": "light1", "model": "光敏电阻", "channel": "raw", "variable": "light_raw"}),
		add("component.read", "读 YL-69 土壤 ADC 原始值", 680, 300, map[string]string{"component": "soil", "instance": "soil1", "model": "YL-69", "channel": "raw", "variable": "soil_raw"}),
		add("component.read", "读火焰 ADC 原始值", 680, 365, map[string]string{"component": "flame", "instance": "flame1", "model": "YG1006", "channel": "raw", "variable": "flame_raw"}),
		add("code.custom", "ADC 滑动滤波 + 光照/土壤查表换算（0~100）", 680, 430, map[string]string{
			"code": "app_slave_filter_greenhouse(light_raw, soil_raw, flame_raw, &light_s, &soil_pct, &flame_pct);",
		}),
		add("time.millis", "读取毫秒计时", 680, 495, map[string]string{"variable": "now_ms"}),
	}
	chain(body)

	ifDue := add("flow.if", "距离上次上报 >= 2000ms？", 960, 40, map[string]string{"condition": "(now_ms - last_tx_ms) >= 2000"})
	link(body[len(body)-1].ID, "out", ifDue.ID, "in")

	send := add("rf24.link_send", "可靠发送温室数据帧（CRC16/ACK/重试）", 1240, 20, map[string]string{
		"node_id": "node_id", "type": "温室数据", "data1": "temp_x10", "data2": "humi", "data3": "light_s", "data4": "soil_pct", "variable": "rf_ack",
	})
	setLast := add("flow.set", "记录本次上报时间", 1240, 90, map[string]string{"variable": "last_tx_ms", "value": "now_ms"})
	readMiss := add("rf24.link_read", "读取未应答次数（失联判断）", 1240, 155, map[string]string{"node_id": "node_id", "field": "发送未应答次数", "variable": "miss"})
	readSig := add("rf24.link_read", "读取信号质量 0~100", 1240, 220, map[string]string{"node_id": "node_id", "field": "信号质量", "variable": "sig"})
	readSeq := add("rf24.link_read", "读取当前帧序号", 1240, 285, map[string]string{"node_id": "node_id", "field": "帧序号", "variable": "seq"})
	chain([]*Block{send, setLast, readMiss, readSig, readSeq})
	if send != nil && ifDue != nil {
		link(ifDue.ID, "true", send.ID, "in")
	}

	buildOLED := add("code.custom", "生成 OLED 四行内容", 960, 380, map[string]string{
		"code": "app_build_oled(node_id, temp_x10, humi, light_s, soil_pct, seq, sig, miss);",
	})
	if ifDue != nil && buildOLED != nil {
		link(ifDue.ID, "next", buildOLED.ID, "in")
	}
	shows := []*Block{
		add("oled.show", "OLED 第1行：棚号/温度/湿度", 960, 445, map[string]string{"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line1", "font": "16x16", "line": "1", "col": "0"}),
		add("oled.show", "OLED 第2行：光照/土壤湿度", 960, 510, map[string]string{"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line2", "font": "16x16", "line": "2", "col": "0"}),
		add("oled.show", "OLED 第3行：帧序号/信号质量", 960, 575, map[string]string{"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line3", "font": "16x16", "line": "3", "col": "0"}),
		add("oled.show", "OLED 第4行：链路/主机失联状态", 960, 640, map[string]string{"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line4", "font": "16x16", "line": "4", "col": "0"}),
	}
	chain([]*Block{buildOLED, shows[0], shows[1], shows[2], shows[3]})
	delay := add("flow.delay", "100ms 主循环节拍", 1240, 380, map[string]string{"ms": "100"})
	if shows[3] != nil && delay != nil {
		link(shows[3].ID, "out", delay.ID, "in")
	}
	if loop != nil && body[0] != nil {
		link(loop.ID, "body", body[0].ID, "in")
	}

	addSlaveBaseVars(p)
	p.AddVariable("light_raw", "int", "0", "光敏电阻 ADC 原始值")
	p.AddVariable("soil_raw", "int", "0", "YL-69 土壤 ADC 原始值")
	p.AddVariable("flame_raw", "int", "0", "火焰传感器 ADC 原始值")
	p.AddVariable("light_s", "int", "0", "滤波后的光照强度（映射 0~100）")
	p.AddVariable("soil_pct", "int", "0", "查表换算后的土壤含水率 0~100%")
	p.AddVariable("flame_pct", "int", "0", "火焰强度 0~100（保留给上层扩展）")
	p.NormalizeVariables()
	return p
}

func buildDistChargingSlave() *Project {
	p := NewProject("dist-charging-slave", "STM32F103C8T6")
	p.Description = "分布式充电间环境与安全监测系统 · 从机 A/B（STM32F103C8T6，默认节点1=A区，复制模板改节点号为2即B区）：AHT20 温湿度(I2C1 PB6/PB7)、MQ-2 烟雾(PA0 ADC1)、火焰(PA1 ADC1)、对射式红外人员检测(PB12 GPIO)、OLED 显示节点/运行状态/温湿度/烟雾/火情/人员/帧号/信号质量；nRF24L01(SPI1 PA5/PA7/PA6，CS PA4，CE PB0) 每 2 秒可靠上报节点号、温度×10、湿度、烟雾%、火焰%与人员/预热标志、帧序号与 CRC16，等待主机 ACK；连续 5 次未应答提示主机失联；MQ-2 上电 3 分钟内标记预热中，不参与告警判定。"
	p.Name = "充电间从机（A/B 区 F103C8T6）"
	main := p.Main()
	add := func(typ, label string, x, y float32, params map[string]string) *Block {
		b := p.AddBlock(main, typ, x, y)
		if b == nil {
			return nil
		}
		if label != "" {
			b.Label = label
		}
		for k, v := range params {
			b.Params[k] = v
		}
		return b
	}
	link := func(from, fromPort, to, toPort string) {
		p.AddEdge(main, from, fromPort, to, toPort)
	}
	chain := func(bs []*Block) {
		for i := 0; i+1 < len(bs); i++ {
			if bs[i] != nil && bs[i+1] != nil {
				link(bs[i].ID, "out", bs[i+1].ID, "in")
			}
		}
	}

	inits := addSlaveCommonInit(p, add, 40, 40, true)
	helper := distSlaveHelperBase + distChargingSlaveOLED + `
static void app_charge_pack(int flame, int person, int warmup, int *packed)
{
    *packed = (flame & 0xFF) | ((person ? 1 : 0) << 8) | ((warmup ? 1 : 0) << 9);
}
`
	initHelper := add("code.global", "从机 OLED 字符串/滤波/充电帧打包辅助函数", 40, 720, map[string]string{
		"code": helper,
	})
	inits = append(inits, initHelper)
	chain(inits)

	loop := add("flow.loop", "主循环：100ms 采集刷新，2s 可靠上报", 420, 40, map[string]string{"condition": "1"})
	if inits[len(inits)-1] != nil {
		link(inits[len(inits)-1].ID, "out", loop.ID, "in")
	}

	body := []*Block{
		add("component.read", "读 AHT20 温度 ℃", 680, 40, map[string]string{"component": "th_i2c", "instance": "aht1", "model": "AHT20", "channel": "temperature", "variable": "temp_c_raw"}),
		add("flow.set", "温度换算 ×10", 680, 105, map[string]string{"variable": "temp_x10", "value": "temp_c_raw * 10"}),
		add("component.read", "读 AHT20 湿度 %RH", 680, 170, map[string]string{"component": "th_i2c", "instance": "aht1", "model": "AHT20", "channel": "humidity", "variable": "humi"}),
		add("component.read", "读 MQ-2 烟雾 ADC 原始值", 680, 235, map[string]string{"component": "mq_gas", "instance": "mq2", "model": "MQ-2", "channel": "raw", "variable": "smoke_raw"}),
		add("component.read", "读火焰 ADC 原始值", 680, 300, map[string]string{"component": "flame", "instance": "flame1", "model": "YG1006", "channel": "raw", "variable": "flame_raw"}),
		add("component.read", "读对射式红外人员状态", 680, 365, map[string]string{"component": "ir_slot", "instance": "ir_person", "model": "对射式红外", "channel": "state", "variable": "person"}),
		add("time.millis", "读取毫秒计时", 680, 430, map[string]string{"variable": "now_ms"}),
		add("flow.set", "MQ-2 上电 3 分钟预热标志", 680, 495, map[string]string{"variable": "warmup", "value": "now_ms < 180000"}),
		add("code.custom", "ADC 滑动滤波/查表换算 + 打包火焰/人员/预热标志", 680, 560, map[string]string{
			"code": "app_slave_filter_charge(smoke_raw, flame_raw, &smoke_pct, &flame_pct); app_charge_pack(flame_pct, person, warmup, &data4);",
		}),
	}
	chain(body)

	ifDue := add("flow.if", "距离上次上报 >= 2000ms？", 960, 40, map[string]string{"condition": "(now_ms - last_tx_ms) >= 2000"})
	link(body[len(body)-1].ID, "out", ifDue.ID, "in")

	send := add("rf24.link_send", "可靠发送充电间数据帧（CRC16/ACK/重试）", 1240, 20, map[string]string{
		"node_id": "node_id", "type": "充电间数据", "data1": "temp_x10", "data2": "humi", "data3": "smoke_pct", "data4": "data4", "variable": "rf_ack",
	})
	setLast := add("flow.set", "记录本次上报时间", 1240, 90, map[string]string{"variable": "last_tx_ms", "value": "now_ms"})
	readMiss := add("rf24.link_read", "读取未应答次数（失联判断）", 1240, 155, map[string]string{"node_id": "node_id", "field": "发送未应答次数", "variable": "miss"})
	readSig := add("rf24.link_read", "读取信号质量 0~100", 1240, 220, map[string]string{"node_id": "node_id", "field": "信号质量", "variable": "sig"})
	readSeq := add("rf24.link_read", "读取当前帧序号", 1240, 285, map[string]string{"node_id": "node_id", "field": "帧序号", "variable": "seq"})
	chain([]*Block{send, setLast, readMiss, readSig, readSeq})
	if send != nil && ifDue != nil {
		link(ifDue.ID, "true", send.ID, "in")
	}

	buildOLED := add("code.custom", "生成充电间 OLED 四行内容（含预热/失联状态）", 960, 380, map[string]string{
		"code": "app_build_oled(node_id, temp_x10, humi, smoke_pct, flame_pct, person, seq, sig, miss, warmup);",
	})
	if ifDue != nil && buildOLED != nil {
		link(ifDue.ID, "next", buildOLED.ID, "in")
	}
	shows := []*Block{
		add("oled.show", "OLED 第1行：节点/温度/湿度", 960, 445, map[string]string{"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line1", "font": "16x16", "line": "1", "col": "0"}),
		add("oled.show", "OLED 第2行：烟雾/火情", 960, 510, map[string]string{"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line2", "font": "16x16", "line": "2", "col": "0"}),
		add("oled.show", "OLED 第3行：人员/帧序号/信号质量", 960, 575, map[string]string{"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line3", "font": "16x16", "line": "3", "col": "0"}),
		add("oled.show", "OLED 第4行：MQ-2 预热/链路状态", 960, 640, map[string]string{"instance": "ssd1306", "layout": "单行", "mode": "动态文本", "text": "scr_line4", "font": "16x16", "line": "4", "col": "0"}),
	}
	chain([]*Block{buildOLED, shows[0], shows[1], shows[2], shows[3]})
	delay := add("flow.delay", "100ms 主循环节拍", 1240, 380, map[string]string{"ms": "100"})
	if shows[3] != nil && delay != nil {
		link(shows[3].ID, "out", delay.ID, "in")
	}
	if loop != nil && body[0] != nil {
		link(loop.ID, "body", body[0].ID, "in")
	}

	addSlaveBaseVars(p)
	p.AddVariable("smoke_raw", "int", "0", "MQ-2 烟雾 ADC 原始值")
	p.AddVariable("smoke_pct", "int", "0", "滤波/查表后的烟雾相对浓度 0~100")
	p.AddVariable("flame_raw", "int", "0", "火焰 ADC 原始值")
	p.AddVariable("flame_tmp", "int", "0", "火焰映射临时值 0~100")
	p.AddVariable("flame_pct", "int", "0", "火焰强度 0~100")
	p.AddVariable("person", "int", "0", "对射式红外人员检测 1有人/0无人")
	p.AddVariable("warmup", "int", "0", "MQ-2 预热标志 1预热中/0可参与告警")
	p.AddVariable("data4", "int", "0", "打包字段：bit0-7 火焰，bit8 人员，bit9 预热")
	p.NormalizeVariables()
	return p
}
