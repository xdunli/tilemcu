// Code generated from gap_parts.json + gap_parts_v2.json T7 family selection. DO NOT EDIT MANUALLY.
//go:build !js

package app

// T7 active-chip runtime component families wired into componentDB,
// model_blocks.go and codegen (tile_t7_active_chip_* in tilePlatformSource).
func appendT7ActiveComponents(out []ComponentSpec) []ComponentSpec {
	seen := map[string]bool{}
	for _, c := range out {
		seen[c.ID] = true
	}
	specs := []ComponentSpec{
		{
			ID: "t7_eeprom", Name: "I2C EEPROM（T7 运行时）", Group: "芯片上板",
			Interface: "I2C", Models: "24C01BN(XBLW) / 24C02-HXY / 24C02BN(XBLW) / 24C02S(XBLW) / 24LC16BT-I/OT / 24LC16BT-I/OT-TUDI / 24LC256T-I/SN / 24LC512T-I/SN / AD24C02 / AT24C02C-SSHM-T / AT24C02CM5/TR / AT24C02D-SSHM-T / AT24C04C-SSHM-T / AT24C08C-SSHM-T / AT24C128C-SSHM-T / AT24C128M/TR / AT24C16C-SSHM-T / AT24C16D / AT24C256C-SSHL-T / AT24C32D-SSHM-T / AT24C512C-SSHD-T / AT24C512C-SSHM-T / AT24C64D-SSHM-T / BL24C02F-PARC / BL24C02F-RRRC / BL24C02F-SFRC / BL24C02F-TCRC / BL24C04F-PARC / BL24C08F-PARC / BL24C128A-PARC / BL24C16F-PARC / BL24C256A-PARC / BL24C256A-SFRC / BL24C512A-PARC / BL24C64A-NTRC / BL24C64A-PARC / BL24CM1A-PARC / BR24G08F-3GTE2 / CAT24C02TDI-GT3A / CAT24C04WI-GT3 / CAT24C08WI-GT3 / CAT24C128WI-GT3 / FT24C16A-KLR-T / HT24LC64 / M24256-BRMN6TP / M24256E-FMN6TP / M24512-RMN6TP / M24C02-RMN6TP / M24C02-WMN6TP / M24C08-RDW6TP / M24C08-RMN6TP / M24C16-RMN6TP / M24C32-WMN6TP / M24C64-RMN6TP / P24C02A-SSH-MIR / P24C256B-SSH-MIR / P24C64C-SSH-MIR / ZD24C08A-STGMT",
			Summary:     "I2C 串行 EEPROM T7 运行时（真实 I2C 随机读/单字节写；24C04/08/16、24LC16、BR24G08 按块位选页，24C32+ 用 2 字节字地址）",
			OfficialSDK: "Microchip 24xx / ST M24xx / onsemi CAT24xx 官方数据手册；T7 运行时按 I2C 随机读/页写时序实现",
			OfficialURL: "https://www.microchip.com/en-us/products/memory/serial-eeprom ; https://www.st.com/en/memories/serial-eeprom.html",
			UsageNote:   "I2C 7-bit 地址默认 0x50；24C01/02/04/08/16、24LC16、BR24G08 使用 1 字节字地址并把高位并入器件地址块位，24C32 及以上使用 2 字节字地址；写后等待 10ms 写周期；当前通用读写积木固定字地址 0。",
			DefaultBus:  "I2C1", DefaultPin: "PB6", DefaultPin2: "PB7", DefaultAddr: "0x50",
			ReadChannels: "value", WriteChannels: "value",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_spi_nor", Name: "SPI NOR Flash（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "BY25D40ASTIG(R) / BY25Q128ESSIG(R) / BY25Q32ESSIG (R) / FM25Q04B-SO-T-G / GD25Q128ESIGR / GD25Q16ESIGR / GD25Q16ETIGR / GD25Q256EWIGR / GD25Q32ESIG / GD25Q32ESIGR / GD25Q64ESIG / GD25Q64ESIGR / IS25LP080D-JULE-TR / MX25L25645GM2I-08G / MX25R4035FZUIL0 / MX25R4035FZUIL0TR / MX25R8035FZUIL0 / MX25V1606FM2I03 / MX25V8035FZUI / P25D22H-SSH-IT / P25D40SH-SSH-IT / P25Q40SH-SSH-IT / PY25Q32HB-SSH-IR / PY25Q32HB-SUH-IR / PY25Q64HA-SUH-IR / W25Q128JVEIQ / W25Q128JVFIQ / W25Q128JVPIM / W25Q128JVPIQ / W25Q128JVSIQ / W25Q128JWSIQ / W25Q16JVSNIQ / W25Q16JVSSIQ / W25Q16JVUXIQ / W25Q20EWUXIE / W25Q256JWEIQ / W25Q32JVSNIQ / W25Q32RVXHJQ / W25Q40EWUXIE / W25Q64JVSSIQ / W25Q64JWUUIQ / W25Q80DVSNIG / W25Q80DVSSIG / W25Q80EWUXIE / W25X10CLSNIG / W25X20CLUXIG / W25X40CLSNIG / W25X40CLSSIG / W25X40CLUXIG / ZD25WD20BUIGR / ZD25WD20CEIGR / ZD25WD20CNIGR / ZD25WD40CTIGT / ZD25WQ16DEIGR / ZD25WQ80CNIGR / ZD25WQ80CSIGT",
			Summary:     "SPI NOR Flash T7 运行时（JEDEC ID/状态读取、写使能、4KB 扇区擦除与页编程，带 WIP 忙等待）",
			OfficialSDK: "Winbond W25Q/W25X、GigaDevice GD25Q、Macronix MX25L/R/V 官方数据手册；T7 运行时使用 0x9F JEDEC ID、0x05 状态、0x06 WREN、0x20 扇区擦除、0x02 页编程",
			OfficialURL: "https://www.winbond.com/hq/product/code-storage-flash-memory/serial-nor-flash/ ; https://www.gigadevice.com/products/mcu/spotlight/gd25q-series",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 由积木 pin 指定（默认 PA4），每条命令帧独立拉低 CS；写入前先 WREN，擦除/编程后轮询状态寄存器 WIP 位；byte 通道写地址 0x000000。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "status / manufacturer / memory_type / id", WriteChannels: "erase / byte",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_io_expand", Name: "I2C I/O 扩展器（T7 运行时）", Group: "芯片上板",
			Interface: "I2C", Models: "CAT9555YI-T2 / FCA9555Q / MCP23017-E/SO / MCP23017T-E/SS / NCA9555PWJ / PCA9535PW(UMW) / PCA9535PW,118 / PCA9539PW / PCA9539PW(UMW) / PCA9555APW,118 / PCA9555PW(UMW) / PCA9555PW,118 / TCA6408APWR / TCA6408ARGTR / TCA6416ARTWR / TCA9535PWR / TCA9535PWR(UMW) / TCA9535RTWR / TCA9539PWR / TCA9539QPWRQ1 / TCA9555PWR / TCA9555PWR(UMW) / TCA9555RTWR / TCA9555RTWR(UMW) / TPT29555A-QF8R / XLTCA29555PWR",
			Summary:     "I2C I/O 扩展器 T7 运行时（PCA9555/TCA9555/9539/6416、MCP23017 寄存器映射，支持 port A/B 读写与方向设置）",
			OfficialSDK: "TI PCA9555/TCA9555、NXP PCA9535/9539、Microchip MCP23017 官方数据手册；T7 运行时按输入/输出/方向/极性寄存器映射实现",
			OfficialURL: "https://www.ti.com/product/PCA9555 ; https://www.microchip.com/en-us/product/MCP23017",
			UsageNote:   "I2C 默认地址 0x20；PCA/TCA95xx、TCA6408 与 MCP23017 的输入/输出/方向/极性寄存器偏移不同，运行时按型号切换。",
			DefaultBus:  "I2C1", DefaultPin: "PB6", DefaultPin2: "PB7", DefaultAddr: "0x20",
			ReadChannels: "value / portb", WriteChannels: "value / portb / direction / directionb",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_rtc", Name: "I2C RTC 实时时钟（T7 运行时）", Group: "芯片上板",
			Interface: "I2C", Models: "AIP8563SA8.TR / BLX8563-PARC SOP-8L / BM85163ESA / BM8563EHA / BM8563EMA / BM8563ESA / DS1307DTR(XBLW) / DS1307M/TR / DS1307Z+T&R / DS1307Z/YSN / DS1307ZBS(GMIC) / DS1307ZM/TR / DS1307ZN(LX) / DS1307ZN+T&R / DS1307ZN-TD / DS1337S+T&R / DS1339U-33+T&R / DS3231MZ+TRL / GC8563-Gcore / GM8563S / ISL1208IB8Z-TK / JSM8563T / LK8563S / LK8563T / MCP7940N-I/SN / MCP7940NT-I/SN / PCF85163T/1,518 / PCF8523T/1,118 / PCF8563-DW / PCF8563DTR(XBLW) / PCF8563MDTR(XBLW) / PCF8563T(UMW) / PCF8563T-NF / PCF8563T/5,518 / PCF8563TDQ/TR / PCF8563TS(UMW) / PCF8563TS/5,118 / TD8563TDR",
			Summary:     "I2C RTC T7 运行时（8563/85163 全别名、PCF8523、DS1307/DS3231/DS1337/DS1339、MCP7940、ISL1208 独立寄存器映射与振荡器启停位）",
			OfficialSDK: "NXP PCF8563/PCF8523/PCF85163、Analog Devices DS3231/DS1307/DS1337/DS1339、Microchip MCP7940、Renesas ISL1208 官方数据手册；T7 运行时按秒/分/时/日/月/年 BCD 寄存器实现",
			OfficialURL: "https://www.nxp.com/products/PCF8563 ; https://www.analog.com/en/products/ds3231.html",
			UsageNote:   "所有 8563 别名（PCF/BM/AIP/GC/GM/JSM/LK/TD8563）与 PCF8523/PCF85163 默认 0x51；DS1307/DS3231/DS1337/DS1339/MCP7940 默认 0x68（秒 0x00、年 0x06）；ISL1208 固定 0x6F（秒 0x00、日 0x03、月 0x04、年 0x05，写前置 SR.WRTC）；DS1337/DS1339 的 EOSC 在 Control 0x0E bit7；MCP7940 置 ST=1 与 VBATEN=1。",
			DefaultBus:  "I2C1", DefaultPin: "PB6", DefaultPin2: "PB7", DefaultAddr: "0x68",
			ReadChannels: "second / minute / hour / day / month / year", WriteChannels: "second / minute / hour / day / month / year",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_adc", Name: "I2C ADC 模数转换器（T7 运行时）", Group: "芯片上板",
			Interface: "I2C", Models: "ADS1110A0IDBVR / ADS1115IDGSR / ADS1115IRUGR",
			Summary:     "I2C ADC T7 运行时（ADS1115 单次转换（PGA=±4.096V，128SPS，单端 ch0..ch3）与 ADS1110 16-bit 读取，带转换等待）",
			OfficialSDK: "TI ADS1115/ADS1110 官方数据手册；T7 运行时实现 ADS1115 单次转换配置（MUX/PGA/128SPS）与 ADS1110 16-bit 转换寄存器读取",
			OfficialURL: "https://www.ti.com/product/ADS1115 ; https://www.ti.com/product/ADS1110",
			UsageNote:   "ADS1115/ADS1110 默认地址 0x48；ADS1115 配置寄存器 0x01：单次转换、±4.096V、128SPS、比较器关闭；ch0..ch3=AIN0..AIN3 单端（MUX=4..7），value=AIN0 单端，diff=AIN0-AIN1；config 通道写原始 16 位配置，value 通道低 3 位作 MUX 码；转换寄存器 0x00 大端 16-bit；ADS1110 直接读 3 字节（2 字节转换+配置）。",
			DefaultBus:  "I2C1", DefaultPin: "PB6", DefaultPin2: "PB7", DefaultAddr: "0x48",
			ReadChannels: "ch0 / ch1 / ch2 / ch3 / value", WriteChannels: "config / value",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_dac", Name: "I2C DAC 数模转换器（T7 运行时）", Group: "芯片上板",
			Interface: "I2C", Models: "MCP4725A0T-E/CH / MCP4725A1T-E/CH / MCP4725A2T-E/CH",
			Summary:     "I2C DAC T7 运行时（MCP4725 12-bit 输出，0x40 写 DAC 寄存器；eeprom 通道 0x60 同时写 EEPROM）",
			OfficialSDK: "Microchip MCP4725 官方数据手册（DS22039）；T7 运行时实现 3 字节 Write DAC Register 0x40 + D11..D4 + D3..D0<<4（eeprom 通道用 0x60）",
			OfficialURL: "https://www.microchip.com/en-us/product/MCP4725",
			UsageNote:   "MCP4725A0 默认 0x60、A1 默认 0x62、A2 默认 0x64（ADDR 引脚拉高时分别 +1）；写序列：命令字节 0x40（eeprom 通道 0x60）+ 高 8 位 (value>>4) + 低 4 位左对齐 (value&0xF)<<4；12 位码 0..4095。",
			DefaultBus:  "I2C1", DefaultPin: "PB6", DefaultPin2: "PB7", DefaultAddr: "0x60",
			ReadChannels: "", WriteChannels: "value",
			CanInit: true, CanRead: false, CanWrite: true,
		},
		{
			ID: "t7_can", Name: "SPI CAN 控制器（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "MCP2515-I/ST / MCP2515T-E/ML-TUDI / MCP2515T-I/ML-TUDI / MCP2515T-I/SO / MCP2515T-I/ST",
			Summary:     "SPI CAN 控制器 T7 运行时（MCP2515 复位/CANSTAT/CANCTRL/RXB0 标识符读取，完整 CS 帧与 READ/WRITE 指令）",
			OfficialSDK: "Microchip MCP2515 官方数据手册；T7 运行时实现复位、读状态/RX 缓冲、写控制寄存器",
			OfficialURL: "https://www.microchip.com/en-us/product/MCP2515",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4；MCP2515 复位 0xC0；READ 0x03+地址+数据，WRITE 0x02+地址+数据；CANSTAT=0x0E、CANCTRL=0x0F、CNF1=0x2A、RXB0SIDH=0x61；id 通道读 RXB0 标准 11 位标识符（需先收到帧），status 读 CANSTAT，ctrl 读 CANCTRL。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "value / status / ctrl / id", WriteChannels: "value / reset / ctrl",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_uart_bridge", Name: "I2C UART 桥接器（T7 运行时）", Group: "芯片上板",
			Interface: "I2C", Models: "SC16IS740IPW/Q900, / SC16IS752IPW,128",
			Summary:     "I2C UART 桥 T7 运行时（SC16IS7xx 寄存器/LCR 读写与初始化）",
			OfficialSDK: "NXP SC16IS740/SC16IS752 官方数据手册（Table 33：subaddress bit7=0, A[3:0]=bits6:3, CH[1:0]=bits2:1, bit0=0）；T7 运行时按 0x18 访问 UART A LCR、0x10 访问 FCR、0x00 访问 RHR/THR",
			OfficialURL: "https://www.nxp.com/products/SC16IS752",
			UsageNote:   "SC16IS7xx 默认 I2C 地址 0x4D；I2C 子地址 = (寄存器号<<3)|(通道<<1)：UART A LCR(0x03)=0x18、FCR(0x02)=0x10、RHR/THR(0x00)=0x00；初始化使能清空 FIFO 并设 8N1；当前积木固定访问 UART A。",
			DefaultBus:  "I2C1", DefaultPin: "PB6", DefaultPin2: "PB7", DefaultAddr: "0x4D",
			ReadChannels: "value / lcr", WriteChannels: "value / lcr",
			CanInit: true, CanRead: true, CanWrite: true,
		},
		{
			ID: "t7_sevenseg", Name: "SPI 数码管驱动（T7 运行时）", Group: "芯片上板",
			Interface: "SPI", Models: "MAX7219EWG+T / MAX7219MS/TR-HG / MAX7219WS24ARAE",
			Summary:     "SPI 数码管驱动 T7 运行时（MAX7219 初始化、亮度、清屏与数字显示）",
			OfficialSDK: "Analog Devices MAX7219/MAX7221 官方数据手册；T7 运行时实现译码模式、扫描限制、亮度、清屏与 8 位数字写入",
			OfficialURL: "https://www.analog.com/en/products/max7219.html",
			UsageNote:   "SPI1：SCK=PA5、MISO=PA6、MOSI=PA7、CS 默认 PA4，每个 16 位寄存器写入独立拉低再拉高 CS；寄存器：0x09 译码模式(0xFF BCD)、0x0A 亮度、0x0B 扫描限制(0x07)、0x0C 关断模式(0x01 正常)。",
			DefaultBus:  "SPI1", DefaultPin: "PA4", DefaultPin2: "", DefaultAddr: "-",
			ReadChannels: "", WriteChannels: "value / brightness / clear",
			CanInit: true, CanRead: false, CanWrite: true,
		},
	}
	for _, c := range specs {
		if seen[c.ID] {
			continue
		}
		if c.MountNote == "" {
			c.MountNote = "直焊芯片：核对封装与电源去耦；I2C 需 4.7k~10k 上拉，SPI 片选默认 PA4，CS/电源地引脚按实际封装连接。"
		}
		out = append(out, c)
	}
	out = appendT7RFComponents(out)
	return out
}

// T7 family metadata used by tests and docs: component ID -> runtime family key.
var t7ComponentFamilies = map[string]string{
	"t7_eeprom":      "reg_eeprom_i2c",
	"t7_spi_nor":     "reg_spi_flash",
	"t7_io_expand":   "reg_io_expand",
	"t7_rtc":         "reg_rtc",
	"t7_adc":         "reg_adc_i2c_spi",
	"t7_dac":         "reg_dac_i2c_spi",
	"t7_can":         "reg_can_spi",
	"t7_uart_bridge": "reg_uart_bridge",
	"t7_sevenseg":    "reg_sevenseg",
}
