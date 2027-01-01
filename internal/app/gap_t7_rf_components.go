// T7 active-chip RF transceiver runtime component families (14..20).
//go:build !js

package app

func init() {
	for _, f := range []struct{ id, family string }{
		{"t7_rf_sx126x", "reg_rf_sx126x"},
		{"t7_rf_sx127x", "reg_rf_sx127x"},
		{"t7_rf_sx128x", "reg_rf_sx128x"},
		{"t7_rf_si446x", "reg_rf_si446x"},
		{"t7_rf_nrf24", "reg_rf_nrf24"},
		{"t7_rf_cc2500", "reg_rf_cc2500"},
		{"t7_rf_cc1101", "reg_rf_cc1101"},
	} {
		t7ComponentFamilies[f.id] = f.family
	}
}

func appendT7RFComponents(out []ComponentSpec) []ComponentSpec {
	seen := map[string]bool{}
	for _, c := range out {
		seen[c.ID] = true
	}
	specs := []ComponentSpec{
		{
			ID: "t7_rf_sx126x", Name: "SX126x / LLCC68 LoRa 收发器（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "LLCC68IMLTRT / SX1262IMLTRT / SX1268IMLTRT",
			Summary:     "SX126x/LLCC68 T7 寄存器级运行时（SetStandby/SetRegMode/SetPacketType/SetRfFrequency/SetModulationParams/SetPacketParams/SetPaConfig/SetTxParams/SetIrqParams/ReadIrqStatus/GetPacketStatus，SPI 命令帧与状态/IRQ 读取）",
			OfficialSDK: "Semtech SX1261/SX1262/SX1268 数据手册与 SX126x-API；Semtech LLCC68 数据手册（LLCC68 SF 上限 11）；仓库内已审计 sx126xTemplate 驱动模板",
			OfficialURL: "https://www.semtech.com/products/wireless-rf/lora-connect/sx1262 ; https://www.semtech.com/products/wireless-rf/lora-connect/llcc68",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4；freq 写频率（<100000 按 MHz，否则按 Hz，默认 868MHz；含 LLCC68/Ra-01SC 时默认 470MHz）；power 写 -9..22 dBm（含 RegTxClampConfig 0x08D8|=0x1E 天线失配保护）；sync 写 0x12/0x34 或自定义同步字；mode 0=STDBY_RC、1=连续 RX；读 status/irq/rssi；不伪造未加载 FIFO 的 TX 发射。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "status / irq / rssi", WriteChannels: "freq / power / sync / mode",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_rf_sx127x", Name: "SX127x LoRa 收发器（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "SX1276IMLTRT",
			Summary:     "SX127x T7 寄存器级运行时（RegOpMode/RegFrf/RegModemConfig/RegPaConfig/RegPaDac/RegSyncWord/RegVersion 读写与 RX 模式切换）",
			OfficialSDK: "Semtech SX1276/77/78/79 数据手册（Table 58 寄存器地址）与仓库内已审计 sx127xTemplate 驱动模板",
			OfficialURL: "https://www.semtech.com/products/wireless-rf/lora-connect/sx1276",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4；freq 写 433MHz 默认（<100000 按 MHz，否则按 Hz）；power 写 2..20 dBm（20dBm 自动切 PaDac=0x87 高功率 PA）；sync 写同步字；mode 0=SLEEP、1=STANDBY、2=连续 RX；读 version(0x42)/status(0x12)/irq(0x12)/freq(RegFrf 回算 Hz)。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "version / status / irq / freq", WriteChannels: "freq / power / sync / mode",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_rf_sx128x", Name: "SX128x 2.4GHz LoRa 收发器（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "SX1280IMLTRT / SX1281IMLTRT",
			Summary:     "SX128x T7 寄存器级运行时（SetStandby/SetPacketType/SetRfFrequency/SetModulationParams/SetPacketParams/SetTxParams/SetDioIrqParams/ClearIrqStatus 与隐藏寄存器 0x0925/0x093C SF 修补）",
			OfficialSDK: "Semtech SX1280/SX1281 数据手册 rev3.2 §14.4.1 与仓库内已审计 sx128xTemplate 驱动模板",
			OfficialURL: "https://www.semtech.com/products/wireless-rf/lora-connect/sx1280",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4；freq 写 2426MHz 默认（<100000 按 MHz，否则按 Hz）；power 写 -18..13 dBm；mode 0=STANDBY、1=连续 RX；读 status/irq；初始化按 SF7/BW1600kHz/CR4-8 写入并修补 0x0925/0x093C。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "status / irq", WriteChannels: "freq / power / mode",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_rf_si446x", Name: "Si446x Sub-1GHz 收发器（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "SI4463-C2A-GMR / SI4438-C2A-GMR / SI4460-C2A-GMR / SI4463-B1B-FMR",
			Summary:     "Si446x T7 API 命令级运行时（POWER_UP / SET_PROPERTY INT_CTL_ENABLE+RF_CTRL_CFG / START_RX / READ_CMD_BUFFER CTS 轮询 / GET_PART_INFO 读 CHIPREV+PART）",
			OfficialSDK: "Silicon Labs Si446x API Command Reference（AN633）：0x10 GET_PART_INFO、0x11 POWER_UP、0x20 SET_PROPERTY、0x32 START_RX、0x44 READ_CMD_BUFFER；仓库内已审计 writeSi446xDriver",
			OfficialURL: "https://www.silabs.com/wireless/proprietary/ezradiopro-sub-ghz-ics",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4；命令帧 = CMD + 长度 + 参数 + 0xFF，CTS 通过 0x44 轮询（0xFF 就绪）；mode 0=POWER_UP 就绪、1=POWER_UP+START_RX(ch0 64B)；读 version=CHIPREV、part=PART 低字节；未验证的频点/功率 property 不在此层硬写，完整收发请用 Si446x 模块积木。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "version / part", WriteChannels: "mode",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_rf_nrf24", Name: "nRF24L01+ 2.4GHz 收发器（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "NRF24L01P-R",
			Summary:     "nRF24L01+ T7 寄存器级运行时（CONFIG/EN_AA/EN_RXADDR/SETUP_AW/SETUP_RETR/RF_CH/RF_SETUP/STATUS/RX_ADDR_P0/TX_ADDR/RX_PW_P0 初始化与寄存器读写）",
			OfficialSDK: "Nordic nRF24L01+ Product Specification v1.0（寄存器 0x00..0x1D、命令 0x20/0xE1/0xE2）与仓库内已审计 nrf24Template",
			OfficialURL: "https://www.nordicsemi.com/Products/nRF24-series",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4；T7 直焊模式仅占 CS 引脚，CE 需硬件接高或由外部 GPIO 控制；freq 写 2440MHz 默认（2400..2525MHz 或 0..125 通道号）；power 写 -18/-12/-6/0 dBm 映射 RF_SETUP bits2:1；mode 0=POWER_DOWN、1=PRIM_RX、2=PRIM_TX；读 status(0x07)/config(0x00)/channel(0x05)/freq(2400+ch)。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "status / config / channel / freq", WriteChannels: "freq / power / mode",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_rf_cc2500", Name: "CC2500 2.4GHz 收发器（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "CC2500RGPR",
			Summary:     "CC2500 T7 寄存器级运行时（SRES 复位、IOCFG2/PKTLEN/PKTCTRL/MDMCFG/SYNC/MCSM0/AGCCTRL2 初始化、FREQ2/1/0 频点计算、PATABLE、SCAL/SFRX/SFTX/SRX 选通与状态读取）",
			OfficialSDK: "TI CC2500 数据手册 SWRS040C 与仓库内已审计 writeCC2500Driver 驱动模板",
			OfficialURL: "https://www.ti.com/product/CC2500",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4；freq 写 2400MHz 默认（<100000 按 MHz，否则按 Hz，26MHz 晶振 FREQ=f*2^16/26e6）；power 写 PATABLE 原始字节（0xFF 最大功率）；mode 0=SIDLE、1=SRX、2=SPWD；读 part(0x30)/version(0x31)/status(SNOP)/rssi(0x34)/freq。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "part / version / status / rssi / freq", WriteChannels: "freq / power / mode",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_rf_cc1101", Name: "CC1101 Sub-1GHz 收发器（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "CC1101RGPR",
			Summary:     "CC1101 T7 寄存器级运行时（SRES 复位、IOCFG2/PKTLEN/PKTCTRL0/MDMCFG4/3/2/DEVIATN/FREND1/FREND0/SYNC 初始化、FREQ2/1/0 频点计算、PATABLE、SCAL/SFRX/SFTX/SRX 选通与状态读取）",
			OfficialSDK: "TI CC1101 数据手册 SWRS061I 与仓库内已审计 writeCC1101Driver 驱动模板",
			OfficialURL: "https://www.ti.com/product/CC1101",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4；freq 写 433.92MHz 默认（<100000 按 MHz，否则按 Hz，26MHz 晶振 FREQ=f*2^16/26e6）；power 写 PATABLE 原始字节（0xC6 约 +10dBm）；mode 0=SIDLE、1=SRX、2=SPWD；读 part(0x14)/version/status(SNOP)/rssi(0x34)/freq。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "part / version / status / rssi / freq", WriteChannels: "freq / power / mode",
			CanInit: true, CanRead: true, CanWrite: true,
		},
	}
	for _, c := range specs {
		if seen[c.ID] {
			continue
		}
		if c.MountNote == "" {
			c.MountNote = "直焊芯片：核对封装与电源去耦；SPI 片选默认 PA4、SCK=PA5/MISO=PA6/MOSI=PA7，射频输出需按数据手册匹配网络与天线，GDO/IRQ/CE/BUSY 引脚按实际电路连接。"
		}
		out = append(out, c)
	}
	return out
}
