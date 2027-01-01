package main

import (
	"strconv"
	"strings"
)

// ComponentSpec describes a sensor, actuator, display, storage or AT-command
// module supported by the generic component blocks. Compatible models that
// share the same driver path are listed exhaustively in Models — never reduced
// to a single representative part.
type ComponentSpec struct {
	ID            string
	Name          string
	Group         string
	Interface     string
	Models        string // complete model / alias list, ' / ' or '、' separated
	Summary       string
	MountNote     string // optional direct-solder assembly note (芯片上板)
	DefaultBus    string
	DefaultPin    string
	DefaultPin2   string // optional second pin (I2C SDA / UART RX / multi-pin actuator)
	DefaultPin3   string // optional third pin (3-pin actuator)
	DefaultAddr   string
	ReadChannels  string
	WriteChannels string
	CanInit       bool
	CanRead       bool
	CanWrite      bool
}

var componentDB []ComponentSpec

func init() {
	componentDB = buildComponents()
}

func cSpec(id, group, name, iface, models, summary string, read, write bool) ComponentSpec {
	return ComponentSpec{
		ID: id, Name: name, Group: group, Interface: iface, Models: models, Summary: summary,
		CanInit: true, CanRead: read, CanWrite: write,
	}
}

func buildComponents() []ComponentSpec {
	out := []ComponentSpec{
		// ======================= 通信模组 / AT 指令 =======================
		cSpec("esp8266", "通信模组", "ESP8266 WiFi AT 模组", "UART · AT",
			"ESP-01 / ESP-01S / ESP-01M / ESP-01F / ESP-07 / ESP-07S / ESP-12E / ESP-12F / ESP-12S / ESP-12N / ESP-12H / ESP-13 / ESP-14 / ESP8285 / ESP8266EX / ESP8266MOD / ESP-WROOM-02 / ESP-WROOM-02D / ESP-WROOM-02U",
			"AT 指令 WiFi 模组：支持 AT 测试、连接热点、TCP/UDP、MQTT、HTTP 与 URC 串口中断接收", true, true),
		cSpec("esp32_at", "通信模组", "ESP32 系列 WiFi / BLE AT 模组", "UART · AT",
			"ESP32-WROOM-32 / ESP32-WROOM-32D / ESP32-WROOM-32E / ESP32-WROOM-32UE / ESP32-WROVER / ESP32-WROVER-I / ESP32-WROVER-E / ESP32-WROVER-IE / ESP32-S2-WROOM / ESP32-S2-WROVER / ESP32-S3-WROOM-1 / ESP32-S3-WROOM-1U / ESP32-S3-WROVER / ESP32-C2 / ESP32-C3-MINI-1 / ESP32-C3-WROOM-02 / ESP32-C6-WROOM-1 / ESP32-C6-MINI-1 / ESP32-PICO-D4 / ESP32-PICO-V3",
			"ESP-AT 固件：WiFi + BLE 透传、TCP/UDP、MQTT、HTTP 等 AT 指令工程", true, true),
		cSpec("nbiot", "通信模组", "NB-IoT 模组（移远 / 中移 / 芯讯通）", "UART · AT",
			"BC26 / BC28 / BC35-G / BC95-B5 / BC95-B8 / BC95-G / BC260Y / BC300Y / M5311 / M5310-A / M5310-E / M5313 / SIM7020E / SIM7020G / SIM7000G / SIM7080G / N21 / N27 / NB05-01 / NB86-G / SLM160V / SLM161V",
			"AT 指令 NB-IoT：AT 检测、注网、CoAP/UDP/TCP/MQTT、PSM/eDRX 低功耗配置", true, true),
		cSpec("cat1", "通信模组", "4G Cat.1 模组（移远 / 合宙 / 中移 / 芯讯通）", "UART · AT",
			"EC800M-CN / EC800G-CN / EC800E-CN / EC800K-CN / EC200U-CN / EC200A-CN / EC200N-CN / EC600S-CN / EC600N-CN / EC600M-CN / Air724UG / Air724UG-NFM / Air724UG-NFC / Air780E / Air780EG / Air780EP / Air780EX / Air795E / Air795UG / ML307R-DC / ML307R-DL / ML307A-DSL / ML307S-DC / ML307G / A7670C-FASE / A7670E-FASE / A7670SA / A7680C / A7680C-LA / SIM7600CE / SIM7600G-H / SIM7600E-H / SIM7600A-H / SIM7600JC-H",
			"4G Cat.1 AT 模组：注网、TCP/UDP、MQTT、HTTP、SSL、基站定位", true, true),
		cSpec("gsm_gprs", "通信模组", "GSM / GPRS / GPS 模组（SIMCom / 安信可）", "UART · AT",
			"SIM800C / SIM800L / SIM800A / SIM800F / SIM800H / SIM900A / SIM900B / SIM908 / SIM868 / SIM808 / SIM5320E / SIM5360E / SIM5300E / MC20 / MC20E / MC60 / MC60E / A9 / A9G / A9G-V2 / A76 / A76XX / Air201 / Air202 / Air208 / Air800 / Air801 / Air802",
			"2G GSM/GPRS + GNSS AT 模组：短信、语音通话、TCP/UDP、HTTP、GPS 定位", true, true),
		cSpec("ble_at", "通信模组", "蓝牙串口 AT 模组（HC / JDY / DX）", "UART · AT",
			"HC-05 / HC-06 / HC-08 / HC-42 / HC-02 / HC-04 / JDY-31 / JDY-32 / JDY-33 / JDY-34 / JDY-10 / JDY-08 / BT04-A / BT04-B / BT05 / BT06 / BT07 / BT08 / DX-BT24 / DX-BT04 / BK8000L",
			"BLE / SPP 蓝牙串口透传与 AT 配置、连接、收发、主从切换", true, true),
		cSpec("lora_uart", "通信模组", "LoRa 串口透传 / AT 模组（亿佰特 / 其他）", "UART · AT",
			"E32-433T20D / E32-433T30D / E32-868T20D / E32-868T30D / E32-915T20D / E32-915T30D / E22-400T22S / E22-400T30S / E22-400T33S / E22-900T22S / E22-900T30S / E220-400T22S / E220-400T22D / E220-400T30S / E220-900T22S / E220-900T22D / E220-868T22S / DX-LR02 / DX-LR04 / DX-LR04-P",
			"串口 LoRa 模组：AT 参数配置、点对点/透传发送、监听接收与中断回调", true, true),
		cSpec("gnss", "通信模组", "GNSS / GPS 定位模组", "UART",
			"NEO-6M-0-001 / NEO-7M-0-000 / NEO-8M-0-001 / NEO-M8N-0-10 / NEO-M9N-00B / M8N / M10S / ATGM336H-5N / ATGM336H-5N-31 / ATGM332D-5N / ATGM332D-5N-31 / ATGM336H-6N / BN-220 / BN-880 / BN-180 / BN-280 / LC76G / LC86G / L76K / L76X / GY-NEO6MV2 / GY-GPS6MV2 / GY-NEO7MV2 / GY-ATGM336H / TAU1201 / TAU1202 / UM980 / UM982 / ZED-F9P",
			"输出 NMEA-0183：解析经纬度、UTC 时间、速度、海拔、卫星数、定位状态", true, false),
		cSpec("w5500", "通信模组", "SPI 以太网模块", "SPI",
			"W5500 / W5500-Lite / W5500-EVB / W5100 / W5100S / W5200 / W5300 / W6100 / W6100-EVB / ENC28J60 / ENC624J600 / CH395Q / CH395L / CH9121 / CH9120 / DM9000 / DM9051 / LAN8720A / LAN8742A / KSZ8081 / RTL8201 / USR-K7 / USR-K6 / USR-TCP232-T2",
			"SPI 硬件 TCP/IP 以太网：DHCP、TCP/UDP 收发、MQTT/HTTP 联网", true, true),
		cSpec("nrf24", "通信模组", "2.4G 无线收发模块（SPI）", "SPI",
			"NRF24L01 / NRF24L01+ / NRF24L01P / NRF24L01P+ / NRF24L01P-SMD / NRF2401 / NRF2401A / NRF2401AG / SI24R1 / CI24R1 / BK2425 / BK2423 / BK2401 / XL2400 / XL2400P / XL2411 / XL2422 / LT8920 / LT8920P / A7105 / CC2500 / CC2530 / CC2541",
			"2.4GHz 收发：初始化、信道/速率/功率配置、发送、接收、中断回调", true, true),
		cSpec("rfid", "传感器", "RFID / NFC 读卡模块", "SPI / I2C / UART",
			"MFRC522 / RC522 / FM17522 / FM17550 / PN532 / PN5180 / PN512 / RDM6300 / RDM630 / EM4100 / EM4095 / ID-12LA / ID-20LA / UHF-R200 / YRM100 / JRD-4035 / AS3933 / ST25R3911B / ST25R3916 / TRF7970A",
			"寻卡、防冲突、选卡、读 UID / 扇区、NFC 卡模拟与读写", true, true),
		cSpec("fingerprint", "传感器", "指纹识别模块（UART）", "UART",
			"AS608 / AS608-232 / R307 / R305 / R303 / R303A / R308 / ZW101 / ZW111 / ZW301 / ZFM-20 / ZFM-60 / ZFM-70 / ZFM-100 / FPM383C / FPM383F / FPM10A / GT-521F32 / GT-521F52 / HLK-FM225 / HLK-ZW101",
			"串口指纹模块：录入、搜索、比对、删除模板、清空指纹库", true, true),

		// ======================= 传感器 =======================
		cSpec("dht", "传感器", "DHT 单总线温湿度传感器", "单总线 GPIO",
			"DHT11 / DHT11-N / DHT12 / DHT22 / DHT22-N / AM2302 / AM2301 / AM2301A / AM2302B / AM2320 / CM2302 / XY-DHT22 / GY-DHT11 / 温湿传感器 / 温湿度传感器模块 / 单总线温湿传感器 / 温湿度传感器",
			"单总线温湿度读取（温度 ℃ / 湿度 %RH）；读取间隔 ≥1s（DHT11）/2s（DHT22）", true, false),
		cSpec("th_i2c", "传感器", "I2C 温湿度传感器", "I2C",
			"SHT20 / SHT21 / SHT25 / SHT30 / SHT31 / SHT35 / SHT40 / SHT41 / SHT45 / SHTC3 / SHT3X / SHT4X / AHT10 / AHT15 / AHT20 / AHT21 / AHT25 / AHT30 / HDC1080 / HDC2080 / HDC2010 / Si7021 / Si7020 / HTU21D / HTU21DF / HS3001 / HS3002 / HS3003 / HS3004 / SHT85 / SHT71 / SHT75 / AM2320 / AM2321 / AM2322 / CHT8305 / CHT8310 / CHT8320",
			"I2C 数字温湿度：读取温度、湿度、露点；可配置分辨率与加热", true, false),
		cSpec("ds18b20", "传感器", "DS18B20 单总线温度传感器", "单总线 GPIO",
			"DS18B20 / DS18B20+ / DS18B20-PAR / DS1820 / DS1822 / DS1822+ / DS1825 / DS28EA00 / MAX31820 / MAX31820PAR / GY-DS18B20 / D18B20 / 18B20",
			"1-Wire 温度传感器：单点/多点 ROM 搜索、温度转换、报警阈值设置", true, true),
		cSpec("thermocouple", "传感器", "热电偶 / RTD 温度采集（SPI）", "SPI",
			"MAX6675 / MAX31855 / MAX31855KASA+ / MAX31855TASA+ / MAX31855JASA+ / MAX31855NASA+ / MAX31855SASA+ / MAX31855EASA+ / MAX31856 / MAX31850K / MAX31850N / MAX31850T / MAX31850J / MAX31850S / MAX31850E / MAX31851 / MAX31865 / MCP9600 / MCP9601 / MAX31865ATP+",
			"K/J/T/N/S/E/R 型热电偶或 PT100/PT1000 温度采集，支持冷端补偿与断线检测", true, false),
		cSpec("env_pressure", "传感器", "气压 / 环境传感器（Bosch BME / BMP）", "I2C / SPI",
			"BMP085 / BMP180 / BMP183 / BMP280 / BMP380 / BMP388 / BMP390 / BMP581 / BME280 / BME680 / BME688",
			"读取气压、温度、海拔；BME280 含湿度，BME680/BME688 含 VOC 气体阻抗", true, false),
		cSpec("co2_i2c", "传感器", "CO2 / TVOC 传感器（I2C）", "I2C",
			"SGP30 / SGP40 / SGP41 / SGP48 / SGP49 / SGPC3 / CCS811 / CCS811B / CCS801 / SCD30 / SCD40 / SCD41 / SCD42 / T6603-5 / T6713 / T6703 / K30 / K30-D / K30-F / Sensirion SCD4x / Sensirion SGP4x",
			"eCO2 / TVOC / NDIR CO2 浓度读取、基线校准与温湿度补偿", true, true),
		cSpec("co2_uart", "传感器", "CO2 传感器（UART 串口）", "UART",
			"MH-Z19 / MH-Z19B / MH-Z19C / MH-Z19D / MH-Z19E / MH-Z14 / MH-Z14A / MH-Z16 / MH-Z18 / MH-Z132 / MH-Z154 / MH-Z192 / MH-Z19C-T / JW01 / JW01-CO2 / JW01-CO2-V2.2 / JW01-V2.2 / JW01-3IN1 / COZIR-A / COZIR-LP / COZIR-W / CozIR-Explorer / S8-0053 / S8-0063 / S8-3V / T6613 / T6615 / T6703 / T6713 / SenseAir S8 / Winsen MH-Z19B / 二氧化碳传感器 / 二氧化碳变送器 / CO2传感器 / CO2变送器 / 红外二氧化碳传感器",
			"串口 NDIR CO2 传感器：读取 CO2 ppm、ABC 自校准、零点校准、量程设置", true, true),
		cSpec("mq_gas", "传感器", "MQ 系列气体 / 烟雾传感器（ADC）", "ADC",
			"MQ-2 / MQ-2B / MQ-2S / MQ-3 / MQ-3B / MQ-4 / MQ-4S / MQ-5 / MQ-6 / MQ-7 / MQ-7B / MQ-8 / MQ-8B / MQ-9 / MQ-9B / MQ-135 / MQ-135B / MQ-136 / MQ-137 / MQ-138 / MQ-214 / MQ-216 / MQ-303A / MQ-306A / MQ-307A / MQ-309A / MQ-309B / MQ-309C / AQ-2 / AQ-3 / AQ-4 / 空气质量传感器 / 空气异味传感器",
			"ADC 采集气敏电压并换算 ppm；含预热、RL 负载校准、R0 零点标定、报警阈值", true, false),
		cSpec("dust_uart", "传感器", "粉尘 / 颗粒物传感器（UART）", "UART",
			"PMS5003 / PMS5003S / PMS5003T / PMS5003ST / PMS7003 / PMS7003M / PMS7003P / PMS7003T / PMSA003 / PMSA003I / PMSX003 / PMS6003 / PMS5300 / PMS8003 / ZH03A / ZH03B / ZH06 / ZH07 / ZH08 / SDS011 / SDS018 / SDS021 / SDS198 / HM3301 / HM3302 / SM-UART-04L",
			"串口颗粒物传感器：PM1.0 / PM2.5 / PM10、温湿度、甲醛读数与休眠控制", true, true),
		cSpec("dust_adc", "传感器", "Sharp 粉尘传感器（ADC / PWM）", "ADC",
			"GP2Y1010AU0F / GP2Y1010AU0F-1 / GP2Y1014AU0F / GP2Y1023AU0F / GP2Y1051AU0F / SHARP GP2Y1010AU0F",
			"红外 LED 脉冲驱动 + ADC 采样，换算粉尘浓度 μg/m³", true, false),
		cSpec("light_i2c", "传感器", "光照传感器 / BH1750 / 环境光传感器（I2C）", "I2C",
			"BH1750 / BH1750FVI / BH1721 / BH1721FVC / BH1745 / BH1745NUC / BH1749 / BH1749NUC / BH1751 / BH1780 / TSL2561 / TSL2560 / TSL2591 / TSL25911 / VEML7700 / VEML6030 / VEML6035 / VEML6070 / VEML6075 / OPT3001 / OPT3002 / OPT3004 / OPT3006 / OPT3007 / MAX44009 / MAX44007 / APDS-9930 / APDS-9960 / LTR-303 / LTR-329 / LTR-308 / LTR-559 / ISL29023 / ISL29035",
			"光照强度 lx、RGB/色温、UV、接近/手势检测与阈值中断", true, true),
		cSpec("light_adc", "传感器", "光敏电阻 / 模拟光照传感器（ADC）", "ADC",
			"GL5516 / GL5528 / GL5537 / GL5539 / GL5549 / GL5616 / GL5626 / GL5637 / GM5516 / GM5539 / TEMT6000 / TEMT6000X01 / APDS-9008 / LDR / 5mm 光敏电阻 / 5528 / 5516 / 光敏二极管",
			"ADC 采样并按分压公式/校准曲线换算光照强度与明暗阈值", true, false),
		cSpec("pir", "传感器", "人体红外 / 热释电传感器（GPIO）", "GPIO",
			"HC-SR501 / HC-SR505 / HC-SR501-PIR / AM312 / AM312B / AM412 / D203S / D204B / RE200B / RE200B-P / BISS0001 / BISS0001-P / AS312 / CS312 / SR602 / SR501 / Mini PIR / PIR-SENSOR",
			"读取人体感应高低电平/中断触发，统计触发次数，配置延时与灵敏度", true, true),
		cSpec("ultrasonic", "传感器", "超声波测距模块", "GPIO / UART",
			"HC-SR04 / HC-SR04P / HC-SR04+ / HC-SR04-R / HC-SR04M / HC-SR04Y / US-015 / US-016 / US-100 / US-025 / US-026 / US-026A / HY-SRF05 / HY-SRF04 / JSN-SR04T / JSN-SR04T-2.0 / JSN-SR04T-3.0 / RCWL-1601 / RCWL-1602 / RCWL-1603 / AJ-SR04M / A02YYUW / DYP-ME007 / DYP-A02 / DYP-H01 / SR04M / CS100A / KS103 / KS109 / UC1601 / GY-US42 / MB1000 / LV-MaxSonar-EZ0 / LV-MaxSonar-EZ4 / XL-MaxSonar-EZ0",
			"Trig 触发 / Echo 回波计时（或串口帧）计算距离 cm，支持温度声速补偿与滤波", true, false),
		cSpec("tof", "传感器", "ToF 激光测距 / 激光雷达", "I2C / UART",
			"VL53L0X / VL53L0X-V2 / VL53L1X / VL53L1CB / VL53L3CX / VL53L4CD / VL53L4CX / VL53L5CX / VL53L7CX / VL53L8CX / VL6180X / VL6180 / VL53L0CX / TF-Luna / TFmini-S / TFmini-Plus / TFmini / TF02 / TF02-Pro / TF03 / TF350 / TF-LC02 / LD06 / LD14 / LD19 / D500 / LDS-01 / LDS-02 / RPLIDAR-A1 / RPLIDAR-A2 / RPLIDAR-A3 / RPLIDAR-S1 / YDLIDAR-X2 / YDLIDAR-X3 / YDLIDAR-X4 / YDLIDAR-T-mini / Benewake TF-Luna",
			"ToF 毫米级距离、信号强度/环境光校准、多区域测距或雷达点云帧解析", true, true),
		cSpec("imu", "传感器", "姿态 / 加速度计陀螺仪 / 磁力计（IMU）", "I2C / SPI",
			"MPU6050 / MPU6000 / MPU6500 / MPU6800 / MPU6886 / MPU9250 / MPU9255 / ICM20600 / ICM20602 / ICM20608 / ICM20609 / ICM20648 / ICM20649 / ICM20948 / ICM42605 / ICM42670 / ICM42688 / BMI160 / BMI270 / BMI088 / BMI055 / BNO055 / BNO080 / BNO085 / LSM6DS3 / LSM6DSO / LSM6DSOX / LSM6DSL / LSM303DLHC / LSM303AGR / L3G4200D / ADXL345 / ADXL355 / ADXL357 / ADXL362 / ADXL372 / HMC5883L / HMC5883 / QMC5883L / QMC5883P / QMC5883 / AK8963 / AK8975 / MAG3110 / LIS3MDL / LIS2MDL / IIS2MDC / MMC5983MA",
			"六轴/九轴数据：加速度、角速度、磁场、温度，支持零偏校准与 DMP 姿态", true, true),
		cSpec("hall", "传感器", "霍尔 / 磁感应开关（GPIO / ADC）", "GPIO",
			"A3144 / A3144E / A3144EUA / OH3144 / OH137 / SS49E / SS41F / SS441A / SS443A / 44E / 3144 / US1881 / US2881 / US5881 / AH3144 / AH3503 / DRV5013 / DRV5032 / TMAG5110 / TMAG5170 / MLX90393 / MLX90333",
			"磁场有无/强度检测、转速脉冲计数、门磁与限位开关", true, false),
		cSpec("touch", "传感器", "电容触摸按键 / 触摸屏", "GPIO / I2C",
			"TTP223 / TTP223B / TTP223-BA6 / TTP224 / TTP224B / TTP226 / TTP226B / TTP229 / TTP229-LSF / TTP229-B / TTP232 / TTP233 / TTP280 / TTP280B / AT42QT1010 / AT42QT1011 / AT42QT1070 / AT42QT2120 / MPR121 / MPR121QR2 / CAP1188 / CAP1208 / CAP1298 / FT6236 / FT6236U / FT6336 / GT911 / GT9271 / CST816S / CST816T / CST820 / JD9261T / BS8116A / BS83B08A",
			"单键/多键触摸状态读取、触摸坐标与手势回调", true, true),
		cSpec("input_hid", "传感器", "旋转编码器 / 摇杆 / 矩阵键盘", "GPIO / ADC",
			"EC11 / EC11E / EC11B / EC12 / EC12E / EC16 / EC10 / KY-040 / KY-023 / PS2 双轴摇杆 / 4x4 矩阵键盘 / 4x3 矩阵键盘 / 1x4 矩阵键盘 / 独立按键 / 轻触开关 / 5 向摇杆 / 摇杆模块",
			"正交编码计数、方向/按压、摇杆 X/Y、矩阵按键扫描与消抖", true, false),
		cSpec("ir", "传感器", "红外接收 / 红外对管 / 光电开关", "GPIO",
			"VS1838B / VS1838 / HS0038 / HS0038B / HS0038A2 / TSOP38238 / TSOP4838 / TSOP34838 / TSOP1738 / IRM-3638 / IRM-3638T / IRM-2638 / SYN480R / SYN470R / SM0038 / KY-022 / HX1838 / 1838B / 1838 / TSAL6200 / TSAL6100 / IR333 / IR333-A / 5mm 940nm IR LED / 红外对管 / ITR9608 / ITR9909 / TCRT5000 / TCRT5000L / QRE1113 / QRE1113GR / CNY70 / RPR-220 / GP1A57HRJ00F / EE-SX670 / E18-D80NK / E3F-DS30C4 / LM393 测速传感器 / 槽型光耦 / 光电开关",
			"NEC 红外解码/发射、黑白线循迹、槽型光耦测速与避障开关", true, true),
		cSpec("soil", "传感器", "土壤湿度 / 土壤综合 / 肥力 / 盐分传感器", "ADC / UART / RS485",
			"FC-28 / YL-69 / YL-83 / YL-38 / YL-100 / HL-69 / LM393 土壤 / 电容式土壤湿度 v1.0 / v1.2 / v1.5 / v2.0 / 电阻式土壤湿度 / 电容式土壤湿度 / 土壤湿度传感器 / 土壤温湿度传感器 / 土壤 EC 传感器 / 土壤 pH 传感器 / 土壤盐分传感器 / 土壤氮磷钾传感器 / 土壤 NPK 传感器 / 5 针土壤传感器 / 7 合 1 土壤传感器 / RS485 土壤传感器 / Modbus 土壤传感器 / 土壤水分传感器 / 土壤肥力传感器 / 土壤酸碱度传感器 / 土壤电导率传感器 / 水位传感器 / 雨水传感器 / 雨滴传感器 / 水浸传感器 / 漏水传感器 / 土壤传感器",
			"土壤湿度/温度/EC/pH/NPK、水位与雨滴采集，支持百分比换算、阈值报警、Modbus 查询与校准", true, false),
		cSpec("env_adc", "传感器", "火焰 / 声音 / 烟雾等模拟量模块（ADC）", "ADC",
			"KY-026 / KY-037 / KY-038 / LM393 高感度麦克风 / MAX4466 / MAX9814 / 火焰传感器 / 4 线火焰 / 3 线火焰 / YG1006 / YG1006B / 光敏火焰 / 可燃气体模块 / 一氧化碳模块 / 空气质量模块 / 热敏电阻 NTC 10K / NTC 100K / 光敏电阻 / 压电陶瓷片 / 震动传感器 / SW-420 / SW-18010P / SW-18015P / 倾斜传感器 / 水银开关",
			"ADC 原始值、滤波均值、阈值判断与中断/开关量读取", true, false),
		cSpec("power_i2c", "传感器", "电流 / 电压 / 功率监测（I2C）", "I2C",
			"INA219 / INA219A / INA219B / INA220 / INA226 / INA226A / INA228 / INA229 / INA230 / INA231 / INA233 / INA238 / INA239 / INA260 / INA3221 / INA301 / INA181 / INA180 / INA199 / INA240 / INA282 / INA286 / INA169 / INA138 / INA193 / INA194 / INA195 / INA196 / INA197 / INA198 / MAX17043 / MAX17048 / MAX17049 / MAX17261 / LTC2941 / LTC2942 / LTC2943 / LTC2944 / BQ34Z100 / BQ27441 / BQ25895 / CW2015 / CW2015CSAD / IP5306",
			"读取总线电压、分流电压、电流、功率、电量百分比与告警", true, true),
		cSpec("power_adc", "传感器", "电流互感 / 交流电压 / 电能计量", "ADC / UART",
			"ACS712 / ACS712ELCTR-05B-T / ACS712ELCTR-20A-T / ACS712ELCTR-30A-T / ACS712-05B / ACS712-20A / ACS712-30A / ACS714 / ACS715 / ACS722 / ACS723 / ACS724 / ACS725 / ACS726 / ACS730 / ACS758 / ACS758LCB-050B / ACS758LCB-100B / ACS758KCB-150B / ACS758ECB-200B / ACS770 / ACS772 / ACS773 / ACS780 / ACS781 / ACS37002 / SCT-013-000 / SCT-013-030 / SCT-013-050 / SCT-013-100 / ZMPT101B / ZMPT107 / PZEM-004T / PZEM-016 / PZEM-017 / BL0942 / BL0937 / HLW8012 / HLW8032 / CSE7766 / CS5490 / CS5463 / ADE7753 / ADE7758 / ADE7878 / ADE7953 / 电压互感器 / 电流互感器",
			"交流电流/电压 RMS 采样、有功功率、电能累计与过流保护", true, false),
		cSpec("weight", "传感器", "称重 / 应变片放大器（HX711 等）", "GPIO / SPI",
			"HX711 / HX710 / HX710A / HX710B / HX711B / HX717 / HX7199 / HX7208 / CS1237 / CS1238 / HX720 / ADS1230 / ADS1232 / ADS1234 / ADS1256 / ADS1255 / ADS1251 / AD7190 / AD7192 / AD7193 / AD7606 / NAU7802 / TM7711 / TM7712 / HX711 模块 / 压力传感器 / 称重传感器 / 应变片",
			"24 位 ADC 原始码、去皮归零、比例校准、重量 g/kg 换算与稳定判定", true, true),
		cSpec("biomed", "传感器", "心率 / 血氧 / 心电传感器", "I2C / ADC",
			"MAX30100 / MAX30101 / MAX30102 / MAX30105 / MAX86141 / MAX86150 / MAX86900 / MAX86902 / MAX86905 / MAX86907 / MAX86908 / SI1143 / SI1145 / SI1146 / SI1147 / PulseSensor / Pulse Sensor / AD8232 / AD8232-EVALZ / AD8233 / ADS1292 / ADS1292R / ADS1298 / ADS1299 / HXDZ-30102 / KY-039 / MH-ET LIVE MAX30102 / 心率传感器 / 血氧传感器",
			"心率 BPM、血氧 SpO₂、脉搏波与 ECG 波形采样、导联脱落检测", true, false),
		cSpec("ir_temp", "传感器", "非接触红外测温 / 热成像传感器", "I2C",
			"MLX90614 / MLX90614ESF-BAA-000-TU / MLX90614ESF-DAA / MLX90614ESF-BCI / MLX90614BAA / MLX90614DAA / MLX90614ESF-AAA / MLX90615 / MLX90632 / MLX90640 / MLX90641 / MLX90632SLD-DCB / MLX90640ESF-BAB / MLX90640ESF-BAA / MLX90641ESF-BCA / GY-906 / GY-906-BAA / GY-906-DCI / GY-MLX90614 / AMG8833 / AMG8833-P / AMG8834 / AMG8853 / AMG8854 / TPA81 / Grid-EYE",
			"物体温度、环境温度、发射率配置；热成像阵列输出温度帧", true, true),
		cSpec("photo_lm393", "传感器", "光敏电阻模块（LM393 比较器）", "GPIO / ADC",
			"光敏电阻模块 / 光敏电阻传感器模块 / LM393 光敏模块 / LM393 光敏电阻模块 / 光敏电阻传感器 / 4 线光敏电阻模块 / 3 线光敏电阻模块 / 光敏电阻模块 DO AO / 5516 光敏模块 / 5528 光敏模块 / GL5516 模块 / GL5528 模块 / 光敏传感器模块 / 光敏检测模块 / 光电传感器模块 / 亮度传感器模块 / 光控开关模块 / 光敏电阻模块（带比较器） / 光敏电阻模块 带 LM393",
			"光敏电阻 + LM393 比较器：AO 模拟量连续采光（ADC）、DO 数字量越限报警，支持阈值校准、亮暗判定与低功耗", true, true),
		cSpec("ntc", "传感器", "NTC 热敏电阻温度模块", "ADC / GPIO",
			"NTC 热敏电阻模块 / NTC 温度模块 / NTC 10K / NTC 100K / NTC 3950 / NTC 3435 / NTC 10K 3950 / NTC 100K 3950 / MF52 / MF52AT / MF52B / MF52D / MF58 / MF72 / 10K 热敏电阻模块 / 100K 热敏电阻模块 / KY-013 / 热敏电阻传感器模块 / NTC 测温模块 / NTC 热敏电阻 / 5K 热敏电阻 / 50K 热敏电阻 / 温度传感器模块 NTC",
			"NTC 热敏电阻分压采样、Beta/Steinhart 曲线换算摄氏温度，支持原始 ADC、阻值、温度、报警与校准", true, true),
		cSpec("ir_obstacle", "传感器", "反射式红外避障模块（LM393）", "GPIO / ADC",
			"反射式红外避障模块 / 红外避障模块 / LM393 红外避障 / LM393 避障模块 / 红外避障传感器 / 避障传感器模块 / KY-032 / KY-033 / TCRT5000 避障 / TCRT5000 模块 / 红外反射传感器 / 红外寻迹模块 / 寻迹传感器 / 黑白线检测模块 / 反射式光电传感器 / 红外接近开关 / 避障红外模块",
			"红外发射 + 光敏接收 + LM393：DO 数字避障输出、AO 反射强度 ADC，支持阈值校准、消抖与低功耗", true, true),
		cSpec("ir_slot", "传感器", "对射式红外 / 槽型光耦测速模块", "GPIO",
			"对射式红外模块 / 槽型光耦 / 槽型光电开关 / 对射式光电开关 / ITR9608 / ITR9609 / ITR9909 / ITR20403 / ITR8307 / ITR8102 / TCRT5000 / TCRT5000L / QRE1113 / QRE1113GR / EE-SX670 / EE-SX671 / EE-SX672 / EE-SX673 / EE-SX674 / EE-SX950 / EE-SX951 / EE-SX952 / EE-SX953 / EE-SX954 / E3S-GS3E4 / E3Z-D61 / LM393 测速模块 / 测速传感器模块 / 槽型光耦模块 / 光电门 / 码盘测速模块",
			"槽型光耦/对射红外遮挡检测、脉冲计数、转速 RPM 与线速度，支持消抖、计数复位与中断回调", true, true),
		cSpec("env_multi", "传感器", "环境综合传感器（温湿度 / 光照 / 气压 / 空气质量）", "I2C / SPI / UART",
			"环境传感器 / 环境监测模块 / 多合一环境传感器 / 综合环境传感器 / 大气环境传感器 / 室内空气质量传感器 / 环境温湿度光照气压传感器 / 温湿度光照气压传感器 / 五合一环境传感器 / 六合一环境传感器 / 七合一环境传感器 / 气象传感器模块 / AHT20+BMP280 / SHT30+BMP280 / BME280 模块 / BME680 模块 / BME688 模块 / SGP30 模块 / SCD41 模块 / GY-39 / GY-31 / GY-30 / GY-BME280 / 环境数据采集模块",
			"综合读取温度、湿度、气压、海拔、光照、CO2、TVOC、空气质量等级；支持基线校准与休眠唤醒", true, true),
		cSpec("ph", "传感器", "pH 酸碱度传感器模块", "ADC / UART",
			"pH 传感器 / pH 传感器模块 / PH 传感器 / PH-4502C / PH4502C / pH-4502C / PH-101 / PH-102 / PH-103 / E-201-C / E-201-C-9 / E-201-Z / pH 复合电极 / pH 电极 / 模拟 pH 传感器 / SEN0161 / SEN0161-V2 / SEN0169 / DFRobot pH / Gravity pH / 工业 pH 电极 / 酸碱度传感器模块 / 水质 pH 传感器",
			"pH 电极模拟 ADC / 串口采集，两点/三点校准（pH4 / pH7）换算 pH 值、电压、原始采样与报警", true, true),
		cSpec("tds", "传感器", "TDS 水质总溶解固体传感器", "ADC / UART",
			"TDS 传感器 / TDS 传感器模块 / TDS Meter V1.0 / TDS Meter V1.0 模块 / DFRobot SEN0244 / SEN0244 / SEN0248 / TDS-10 / TDS-20 / TDS-30 / 模拟 TDS 传感器 / TDS 电极 / 水质 TDS 传感器 / Gravity TDS / 电导率传感器 / EC 传感器 / DFR0300 / SEN0308 / 总溶解固体传感器",
			"TDS 电极采集、温度补偿、电导率 EC 与 ppm 换算、清水/污水校准、阈值报警", true, true),
		cSpec("turbidity", "传感器", "浊度传感器模块", "ADC",
			"浊度传感器 / 浊度传感器模块 / SEN0189 / SEN0189 浊度 / TS-300B / TS-200B / TS-100B / TS-W-0 / 水质浊度传感器 / 污水浊度模块 / 浑浊度传感器 / DFRobot 浊度 / 浊度电极",
			"浊度传感器模拟量采集、电压/百分比/NTU 换算、清水校准、温度补偿与阈值报警", true, true),
		cSpec("liquid_level", "传感器", "液位 / 水位传感器", "ADC / GPIO / UART",
			"液位传感器 / 水位传感器 / 液位传感器模块 / 水位传感器模块 / 接触式液位传感器 / 接触式水位传感器 / 非接触式液位传感器 / 电容式液位传感器 / 浮球液位开关 / 浮球水位开关 / 光电液位传感器 / 光电水位传感器 / 水浸传感器 / 漏水传感器 / 水位开关 / 水塔水位传感器 / 压力式液位传感器 / 投入式液位计 / XKC-Y25 / XKC-Y26 / XKC-Y25-NPN / XKC-Y25-PNP / XKC-Y28 / FS-IR02 / FS-IR02B / FS-IR1901D / PL-01 / PL-08N / 液位变送器 / 水位变送器 / 4-20mA 液位计 / 超声波液位计",
			"液位/水位模拟、接触开关、光电、浮球与串口变送器，换算百分比/高度/泄漏报警，支持高位/低位校准", true, true),
		cSpec("water_flow", "传感器", "水流量传感器 / 流量计", "GPIO",
			"水流量传感器 / 流量传感器 / YF-S201 / YF-S201C / YF-S401 / YF-S402 / YF-B1 / YF-B5 / YF-B6 / FS400A / FS300A / G1/2 水流量传感器 / G3/4 水流量计 / 4分水流量计 / 6分水流量计 / 霍尔水流量传感器 / 涡轮流量计 / 水流传感器 / 水表流量传感器",
			"霍尔脉冲水流量计：脉冲计数、瞬时流量 L/min、累计流量 L、流速与过低/过高报警", true, true),
		cSpec("rain", "传感器", "雨滴 / 雨量传感器", "ADC / GPIO",
			"雨滴传感器 / 雨水传感器 / 雨量传感器 / 雨雪传感器 / FC-37 / YL-83 / YL-38 / LM393 雨滴模块 / 雨滴检测模块 / 雨量检测模块 / 雨水检测模块 / 降雨传感器 / 雨雪检测模块",
			"雨滴/雨量模拟量 + LM393 比较器数字量，换算降雨强度百分比/等级、原始采样与降雨报警", true, true),
		cSpec("flame", "传感器", "火焰传感器模块", "ADC / GPIO",
			"火焰传感器 / 火焰传感器模块 / 4 线火焰传感器 / 3 线火焰传感器 / YG1006 / YG1006B / 火焰检测模块 / 红外火焰传感器 / LM393 火焰模块 / KY-026 / 明火传感器 / 火灾检测模块",
			"红外火焰模拟量 ADC + LM393 数字报警，支持火焰强度、原始值、阈值校准与消抖", true, true),
		cSpec("sound", "传感器", "声音 / 麦克风传感器模块", "ADC / GPIO",
			"声音传感器 / 声音传感器模块 / KY-037 / KY-038 / LM393 麦克风模块 / MAX4466 / MAX9814 / MAX4466 模块 / MAX9814 模块 / 高感度麦克风模块 / 噪声传感器 / 声响传感器 / 声控开关模块 / 驻极体麦克风模块",
			"声音模拟量 ADC + 比较器数字触发，支持声强/峰值/包络、原始值、阈值判断与中断", true, true),
		cSpec("vibration", "传感器", "震动传感器模块", "GPIO",
			"震动传感器 / 震动传感器模块 / 振动传感器 / SW-420 / SW-18010P / SW-18015P / SW-18020P / SW-420 模块 / 震动开关 / 振动开关 / 压电震动传感器 / 压电陶瓷片 / 震动检测模块",
			"震动开关/压电震动检测、触发次数统计、消抖、阈值与中断回调", true, true),
		cSpec("tilt", "传感器", "倾斜 / 滚珠 / 水银开关", "GPIO",
			"倾斜传感器 / 倾斜传感器模块 / 水银开关 / 滚珠开关 / 倾倒检测模块 / SW-520D / LM393 倾斜模块 / 倾角开关 / 平衡传感器",
			"倾斜/倾倒状态读取、触发次数与中断回调", true, false),
		cSpec("color", "传感器", "RGB 颜色传感器（I2C）", "I2C",
			"颜色传感器 / 颜色识别模块 / TCS34725 / TCS34727 / TCS3472 / TCS3400 / ISL29125 / APDS-9960 / APDS-9930 / VEML6040 / S9032 / GY-33 / 颜色识别传感器 / RGB 颜色传感器 / 三原色传感器",
			"RGB/色温/环境光/接近检测，白平衡、颜色识别、阈值中断与低功耗", true, true),
		cSpec("dissolved_oxygen", "传感器", "溶解氧（DO）传感器", "ADC / UART",
			"溶解氧传感器 / DO 传感器 / 溶解氧电极 / 溶解氧模块 / DFRobot SEN0237 / SEN0237-A / SEN0237-D / 溶解氧变送器 / 水质溶解氧传感器 / 光学溶解氧传感器 / 极谱式溶解氧电极",
			"溶解氧电极模拟/串口采集，mg/L、饱和度百分比、温度补偿与校准", true, true),
		cSpec("orp", "传感器", "ORP 氧化还原电位传感器", "ADC",
			"ORP 传感器 / ORP 电极 / 氧化还原电位传感器 / 氧化还原电位电极 / ORP 模块 / 水质 ORP 传感器 / SEN0165 / SEN0165-ORP / ORP 变送器",
			"ORP 电极毫伏采集、氧化还原电位换算、校准与阈值报警", true, true),

		// ======================= 执行器与显示 =======================
		cSpec("relay", "执行器与显示", "继电器 / MOS 功率开关模块", "GPIO",
			"SRD-05VDC-SL-C / SRD-05VDC-SL-A / SRD-12VDC-SL-C / JQC-3FF-S-Z / JQC-3FF/012-1ZS / HF32F-G / HF46F / HK4100F-DC5V-SHG / HK19F-DC5V-SHG / G5LE-1-DC5 / G5V-1-DC5 / G2R-1-DC5 / LY2NJ / MY2NJ / HFE10-1 / IRLZ44N / IRF540N / IRF520N / AO3400A / AO3400 / IRLB8721 / IRF3205 / IRFZ44N / IRLZ34N / BTS7960 / L298N / L9110S / TB6612FNG / DRV8833 / DRV8871 / A4953 / AQY212 / G3MB-202P / SSR-25DA / SSR-40DA / 5V 继电器 / 继电器模块 / MOS 管驱动模块 / 高压继电器",
			"开/关/翻转/脉冲控制，支持低电平触发、互锁与上电默认态", false, true),
		cSpec("servo", "执行器与显示", "舵机 / PWM 执行器", "PWM",
			"SG90 / SG90S / MG90S / MG90 / MG995 / MG996R / MG946R / MG945 / MG958 / DS3218 / DS3218MG / DS3225 / DS3225MG / DS3230 / LD-1501MG / LD-20MG / RDS3115 / RDS3225 / RDS5160 / Hitec HS-311 / HS-422 / HS-5645MG / HS-7950TH / Futaba S3003 / S3004 / S9206 / Savox SC-1258TG / SC-1251MG / SB2273SG / TowerPro SG90 / TowerPro MG996R / 9g 舵机 / 云台舵机 / 机械臂舵机",
			"50Hz PWM 角度控制（0–180°/舵机脉宽范围）、速度限制、回中与释放", true, true),
		cSpec("stepper", "执行器与显示", "步进电机 / 驱动器（ULN2003 / A4988 / TMC）", "GPIO / PWM",
			"28BYJ-48 / 28BYJ-48-5V / 28BYJ-48-12V / ULN2003 / ULN2003A / ULN2003APG / ULN2803 / A4988 / A4988-A / DRV8825 / DRV8825-A / DRV8880 / DRV8824 / DRV8823 / DRV8811 / TMC2100 / TMC2130 / TMC2208 / TMC2209 / TMC2225 / TMC2226 / TMC2160 / TMC5160 / TMC4671 / TB6600 / TB6560 / TB67S109A / TB67S128FTG / LV8729 / S109 / ST820 / ST820A / ST820B / DM542 / DM556 / DM860 / EM542S / 42 步进电机 / 42BYGH / 42HS48 / NEMA17 / NEMA23 / 17HS4401 / 17HS8401 / 23HS8430 / JK42HS48-2504 / 步进电机",
			"脉冲/方向或四相拍序驱动，步数/角度/速度/加减速与限位回零", true, true),
		cSpec("motor", "执行器与显示", "直流电机 / 风扇 / 水泵驱动", "PWM / GPIO",
			"L298N / L298P / L9110 / L9110S / L9110H / TB6612FNG / TB6612 / DRV8833 / DRV8870 / DRV8871 / DRV8874 / DRV8876 / DRV8251 / BTS7960 / BTS7970 / BTS7961 / AT8236 / AT8870 / TA6586 / RZ7889 / MX1508 / MX1919 / A4950 / A4953 / A4954 / BTN7971B / IR2110 / IR2104 / IRF3205 / 2N2222 / S8050 / S8550 / 130 电机 / 370 电机 / 520 电机 / 775 电机 / RS-380 / RS-385 / RZ-380 / N20 / N20 减速电机 / GA12-N20 / JGY370 / 微型水泵 / 隔膜水泵 / 蠕动泵 / 12V 水泵 / 5V 水泵 / 直流风扇 / 散热风扇 / 风扇 / 温控风扇 / 换气扇 / 排风扇 / 水泵 / 抽水泵 / 排水泵 / 增压泵 / 雾化加湿器 / 雾化器 / 加湿器 / 超声波雾化模块 / 雾化片驱动",
			"正反转、PWM 调速（PA6/PA7/PB0/PB1/PA0~PA3/PA8/PB8 等硬件定时器引脚）、无定时器引脚自动开关控制、软启动、刹车/滑行", true, true),
		cSpec("buzzer", "执行器与显示", "蜂鸣器 / 报警器", "GPIO / PWM",
			"有源蜂鸣器 / 无源蜂鸣器 / 5V 有源蜂鸣器 / 3.3V 有源蜂鸣器 / 12V 有源蜂鸣器 / 5V 无源蜂鸣器 / 3.3V 无源蜂鸣器 / SMD 蜂鸣器 / 贴片蜂鸣器 / 压电蜂鸣器 / 电磁式蜂鸣器 / 一体式蜂鸣器 / 分体式蜂鸣器 / 蜂鸣器模块 / KY-006 / KY-012 / 有源蜂鸣器模块 / 无源蜂鸣器模块 / 警报器 / 12mm 蜂鸣器 / 16mm 蜂鸣器 / 20mm 蜂鸣器 / 30mm 蜂鸣器 / 8550 蜂鸣器 / S8050 蜂鸣器",
			"有源蜂鸣器高低电平 / 无源蜂鸣器频率与节拍鸣叫、间歇报警模式", false, true),
		cSpec("led", "执行器与显示", "LED / RGB 灯珠 / 幻彩灯带", "GPIO / PWM",
			"WS2812 / WS2812B / WS2812B-2020 / WS2812B-3535 / WS2812B-5050 / WS2812B-EC / WS2812S / WS2813 / WS2813B / WS2814 / WS2815 / WS2811 / WS2811B / WS2812C / WS2812D / WS2812E / WS2812MINI / SK6812 / SK6812MINI / SK6812RGBW / SK6812SIDE / SK6805 / SK6812MINI-E / APA102 / APA102C / APA106 / APA104 / SM16703 / SM16716 / TM1804 / TM1809 / TM1812 / TM1814 / TM1829 / UCS1903 / UCS1904 / UCS2903 / UCS2904 / LPD6803 / LPD8806 / P9813 / 共阴 RGB / 共阳 RGB / 单色 LED / 5mm LED / 3mm LED / 8mm LED / 5050 RGB / 5050 RGBW / 2835 LED / 5730 LED / 幻彩灯带 / 灯环 / 16 位 RGB 灯环",
			"单色/PWM RGB 调光、WS2812 等单总线寻址灯带颜色填充、呼吸/流水灯效", false, true),
		cSpec("oled", "执行器与显示", "OLED 显示屏（I2C / SPI）", "I2C / SPI",
			"SSD1306 / SSD1306I2C / SSD1309 / SSD1315 / SSD1316 / SH1106 / SH1107 / SH1108 / SSD1322 / SSD1325 / SSD1327 / SSD1331 / SSD1351 / SSD1362 / CH1115 / CH1116 / UG-2864 / 0.96 寸 OLED / 1.3 寸 OLED / 0.91 寸 OLED / 0.49 寸 OLED / 1.54 寸 OLED / 2.08 寸 OLED / 2.42 寸 OLED / 2.7 寸 OLED / OLED12864 / OLED12832 / OLED64x32 / GME12864",
			"清屏、像素/点阵、文本、进度条、反显/亮度/对比度与局部刷新", false, true),
		cSpec("lcd_char", "执行器与显示", "LCD1602 / LCD2004 字符屏（HD44780 / PCF8574）", "GPIO / I2C",
			"LCD1602 / LCD1602A / LCD1602B / LCD1602-I2C / LCD1602-PCF8574 / LCD2004 / LCD2004A / LCD2004-I2C / LCD0802 / LCD0801 / LCD1601 / LCD1604 / LCD2040 / HD44780 / HD44780U / ST7066U / ST7066 / AIP31066 / SPLC780D / KS0066 / KS0070 / PCF8574 / PCF8574T / PCF8574AT / PCF8574A / PCF8574P / 1602 液晶屏 / 2004 液晶屏 / 1602LCD / 2004LCD / I2C 转接板 / 1602 转接板",
			"8 位并口 4/8 线或 PCF8574 I2C 驱动：初始化、定位光标、写字符串、清屏、开关背光", false, true),
		cSpec("tft", "执行器与显示", "TFT 彩屏（SPI：ST7789 / ILI9341 等）", "SPI",
			"ST7735 / ST7735S / ST7735R / ST7789 / ST7789V / ST7789VW / ST7789H2 / ST7796 / ST7796S / ILI9341 / ILI9341V / ILI9342C / ILI9488 / ILI9486 / ILI9481 / ILI9163C / ILI9225 / GC9A01 / GC9A01A / GC9A01B / GC9106 / GC9107 / GC9306 / GC9307 / ST7789V2 / SSD1963 / RA8875 / RA8876 / 1.3 寸 TFT / 1.44 寸 TFT / 1.54 寸 TFT / 1.8 寸 TFT / 2.0 寸 TFT / 2.4 寸 TFT / 2.8 寸 TFT / 3.2 寸 TFT / 3.5 寸 TFT / 4.0 寸 TFT / 2.1 寸圆屏 / TFT 彩屏 / TFT LCD",
			"屏幕初始化、旋转、填充、画点/线/矩形、文字显示、背光控制", false, true),
		cSpec("sevenseg", "执行器与显示", "四位共阳 / 共阴数码管", "GPIO / 移位寄存器 / I2C",
			"四位共阳数码管 / 四位共阴数码管 / 4 位共阳数码管 / 4 位共阴数码管 / 四位一体数码管 / 3641AS / 3641BS / 3461AS / 3461BS / 5461AS / 5461BS / 5641AS / 5641BS / 数码管模块 / 四位数码管模块 / 四位数码管 / TM1637 / TM1638 / TM1650 / TM1652 / MAX7219 / MAX7221 / 74HC595 数码管模块 / 8 位数码管 / 共阳数码管 / 共阴数码管",
			"四位共阳/共阴 LED 数码管（直接 GPIO 段选/位选扫描、TM1637/TM1650/MAX7219/74HC595）显示数字、小数、亮度、消隐与闪烁", false, true),
		cSpec("pwm_led", "执行器与显示", "PWM 调光 LED / 大功率灯板", "PWM",
			"LED 灯板 / PWM LED / 调光模块 / MOS 管调光板 / 12V LED 灯条 / 5V LED 灯带 / 大功率 LED / 红外补光灯 / 植物生长灯 / 紫外线 UV LED / 紫光灯 / 散热风扇 PWM / 迷你风扇",
			"PWM 频率/占空比调光、开关、渐亮渐暗、闪烁与低功耗关断", false, true),

		// ======================= 存储 / 接口 / 时钟 =======================
		cSpec("eeprom", "存储与接口", "I2C EEPROM 存储器", "I2C",
			"AT24C01 / AT24C02 / AT24C04 / AT24C08 / AT24C16 / AT24C32 / AT24C64 / AT24C128 / AT24C256 / AT24C512 / AT24C1024 / AT24CS01 / AT24CS02 / AT24CS04 / AT24CS08 / AT24CS16 / AT24CS32 / AT24CS64 / AT24CM01 / AT24CM02 / 24LC01 / 24LC02 / 24LC04 / 24LC08 / 24LC16 / 24LC32 / 24LC64 / 24LC128 / 24LC256 / 24LC512 / 24LC1025 / 24AA02 / 24AA256 / 24FC256 / M24C02 / M24C04 / M24C08 / M24C16 / M24C32 / M24C64 / M24128 / M24256 / M24512 / FM24C02 / FM24C04 / FM24C16 / FM24C64 / FM24C256 / BL24C02 / BL24C64 / GT24C02 / GT24C256 / CAT24C02 / CAT24C256 / P24C02 / BR24G02 / 24C02 / 24C256 / AT24C02 模块 / EEPROM 模块",
			"按地址读写字节/页写/连续读，掉电保存配置、校准值与运行日志", true, true),
		cSpec("spi_flash", "存储与接口", "SPI NOR Flash 存储器", "SPI",
			"W25Q16 / W25Q16JV / W25Q16DV / W25Q32 / W25Q32JV / W25Q32FV / W25Q64 / W25Q64JV / W25Q64FV / W25Q128 / W25Q128JV / W25Q128FV / W25Q256 / W25Q256JV / W25Q512JV / W25Q80 / W25Q80DV / W25Q40 / W25Q20 / W25X16 / W25X32 / W25X64 / GD25Q16 / GD25Q32 / GD25Q64 / GD25Q128 / GD25Q256 / GD25Q512 / GD25B16 / GD25B32 / GD25B64 / GD25B128 / GD25Q16C / GD25Q32C / GD25Q64C / GD25Q128C / GD25Q256C / BY25Q16 / BY25Q32 / BY25Q64 / BY25Q128 / BY25Q256 / EN25Q16 / EN25Q32 / EN25Q64 / EN25Q128 / MX25L1606E / MX25L3206E / MX25L6406E / MX25L12835F / MX25L25635F / MX25L51245G / S25FL064L / S25FL128L / S25FL256L / IS25LP016D / IS25LP032D / IS25LP064D / IS25LP128 / ZB25VQ32 / ZB25VQ64 / ZB25VQ128 / 25Q16 / 25Q32 / 25Q64 / 25Q128 / W25Q64 模块 / SPI Flash",
			"按地址读取、扇区擦除、页编程、唯一 ID 读取，存放字库/图片/日志", true, true),
		cSpec("sdcard", "存储与接口", "microSD / TF / SD 卡模块", "SPI / SDIO",
			"microSD / MicroSD / TF 卡 / TF card / SD 卡 / SD Card / SDIO / SDMMC / SPI TF 卡模块 / SPI SD 卡模块 / SD Card Module / Micro SD Card Adapter / SDIO SD 卡 / eMMC / eMMC5.1 / HS200 / HS400 / FATFS / FatFs / SDHC / SDXC / Class10 / UHS-I / 16GB SD 卡 / 32GB TF 卡 / 64GB TF 卡 / 128GB TF 卡 / 4GB microSD / 8GB TF 卡",
			"挂载 FATFS、打开/读写/追加/删除文件、目录遍历、剩余空间查询", true, true),
		cSpec("rtc", "存储与接口", "RTC 实时时钟（DS3231 / PCF8563 等）", "I2C / SPI",
			"DS1302 / DS1302N / DS1302Z / DS1307 / DS1307N / DS1307Z / DS1308 / DS1337 / DS1338 / DS1339 / DS1340 / DS1341 / DS3231 / DS3231SN / DS3231S / DS3231M / DS3232 / DS3234 / PCF8563 / PCF8563T / PCF8563P / PCF8523 / PCF85263 / PCF85363 / RX8025 / RX8025T / RX8025SA / RX8025NB / RX8010 / RX8010SJ / RV-3028-C7 / RV-3029-C2 / RV-3032-C7 / RV-8803-C7 / RV-3149-C7 / BQ32000 / M41T00 / M41T81 / M41T82 / M41T83 / M41T93 / M41T11 / M41T56 / ISL1208 / ISL12022 / ISL12026 / SD2405ALPI / SD3031 / SD3068 / PCF8583 / 时钟模块 / RTC 模块 / DS3231 模块",
			"BCD/Unix 时间读写、年月日时分秒星期、闹钟/方波输出、温度补偿读取", true, true),
		cSpec("io_expand", "存储与接口", "IO 扩展 / 移位寄存器 / 模拟开关", "I2C / SPI / GPIO",
			"PCF8574 / PCF8574T / PCF8574AT / PCF8574A / PCF8574P / PCF8575 / PCF8575TS / MCP23008 / MCP23017 / MCP23018 / MCP23S08 / MCP23S17 / MCP23S18 / PCA9555 / PCA9555PW / PCA9554 / PCA9554A / PCA9535 / PCA9536 / PCA9538 / TCA6408 / TCA6408A / TCA6416 / TCA6416A / TCA6424 / TCA6424A / TCA9535 / TCA9555 / SX1509 / SX1509B / AW9523 / AW9523B / XL9555 / XL9555B / XL9535 / CH422G / CH423 / 74HC595 / 74HC595N / 74HC595D / 74HC165 / 74HC165N / 74HC164 / 74HC164N / 74HC138 / 74HC138N / 74HC139 / 74HC154 / 74HC4051 / CD4051 / CD4051B / CD74HC4067 / 74HC4067 / 74HC4851 / 74HC151 / 74HC157 / 74LS138 / 74LS164 / 74LS165 / 74HC245 / 74HC573 / 74HC574 / 74HC4094 / CD4094 / 595 扩展 / 165 扩展 / IO 扩展 / 74HC595 模块 / 74HC165 模块",
			"扩展数字输入/输出、方向/上下拉配置、中断读取、74HC595 串行输出与 165 串行输入", true, true),
		cSpec("dac_adc", "存储与接口", "DAC / 外置 ADC 采集芯片", "I2C / SPI",
			"MCP4725 / MCP4725A0 / MCP4725A1 / MCP4725A2 / MCP4726 / MCP4728 / MCP4716 / MCP4706 / MCP4821 / MCP4822 / MCP4921 / MCP4922 / MCP3204 / MCP3208 / MCP3004 / MCP3008 / MCP3304 / ADS1015 / ADS1014 / ADS1013 / ADS1015IDGS / ADS1110 / ADS1112 / ADS1113 / ADS1114 / ADS1115 / ADS1115IDGS / ADS1118 / ADS1120 / ADS1220 / ADS1256 / ADS1298 / AD7190 / AD7705 / AD7799 / AD7606 / AD7606B / AD7689 / AD5628 / AD5668 / AD5693 / AD5245 / AD5242 / AD5252 / AD5270 / AD5272 / AD5171 / AD5160 / AD8400 / AD8402 / AD8403 / AD5290 / AD5292 / AD5293 / PCF8591 / PCF8591P / PCF8591T / DAC8552 / DAC8562 / DAC8563 / DAC8568 / DAC8571 / DAC7571 / DAC7311 / DAC60508 / DAC60501 / TLC5615 / TLC5620 / TLC5628 / TLC7528 / TLC7524 / TLC0832 / TLC0834 / TLC0838 / TLC2543 / TLC1543 / TLC549 / ADC0832 / ADC0834 / ADC0838 / ADC0809 / ADC0804 / ADC0808 / ADC128S022",
			"多通道 ADC 单次/差分/连续采样、可编程增益，DAC 电压输出与波形发生", true, true),
		// ===== 追加组件：保持原有组件 ID 顺序不变，避免破坏旧工程/测试编号 =====
		cSpec("wireless_uart", "通信模组", "无线串口模块 / 无线透传模块（UART）", "UART",
			"无线模块 / 无线串口模块 / 串口无线模块 / 无线透传模块 / 串口透传模块 / WiFi模块 / WiFi串口模块 / 蓝牙模块 / 蓝牙串口模块 / 2.4G无线模块 / 433M无线模块 / Zigbee模块 / 透传模块 / ESP-01S / ESP-01 / HC-05 / HC-06 / E32-433T20D / E32-868T20D / ATK-ESP8266 / ATK-LORA-01",
			"UART 无线透传/AT 模块：配置 TX/RX 与波特率，发送字符串/AT 指令并接收数据；适合 3.3V 无线模块接 USART1/USART2/USART3", true, true),
		cSpec("air_quality", "传感器", "空气质量传感器 / 异味传感器（ADC）", "ADC",
			"空气质量传感器 / 空气质量模块 / 空气异味传感器 / 异味传感器 / 空气质量检测模块 / MQ-135 空气质量传感器 / MQ135 / MQ-135",
			"ADC 采集空气质量传感器：raw / voltage / ratio / ppm 估算 / air_quality 清洁度指数，支持 R0 校准", true, true),
		cSpec("fan", "执行器与显示", "风扇 / 散热风扇 / 排风扇", "PWM / GPIO",
			"风扇 / 散热风扇 / 温控风扇 / 换气扇 / 排风扇 / 直流风扇 / 5V 风扇 / 12V 风扇 / 迷你风扇",
			"单引脚风扇控制：支持 speed 0~100 PWM 调速（PA6=TIM3_CH1）、on/off 开关；5V/12V 风扇请经 MOS/继电器驱动", false, true),
		cSpec("pump", "执行器与显示", "水泵 / 抽水泵 / 增压泵", "PWM / GPIO",
			"水泵 / 微型水泵 / 隔膜水泵 / 蠕动泵 / 抽水泵 / 排水泵 / 增压泵 / 5V 水泵 / 12V 水泵",
			"单引脚水泵控制：speed 0~100 或 on/off；接继电器/MOS 驱动，支持与水位传感器互锁", false, true),
		cSpec("humidifier", "执行器与显示", "雾化加湿器 / 超声波雾化模块", "PWM / GPIO",
			"雾化加湿器 / 加湿器 / 雾化器 / 超声波雾化器 / 超声波雾化模块 / 雾化片 / 雾化片驱动 / 5V 雾化模块 / 12V 雾化器",
			"单引脚雾化加湿器控制：on/off 或 speed 0~100；PA4 等无硬件 PWM 的引脚按开关控制，经 MOS/继电器驱动", false, true),
		cSpec("heater", "执行器与显示", "加热模块 / PTC 加热片 / 电热丝（双路）", "GPIO",
			"加热模块 / PTC 加热片 / 陶瓷加热片 / 加热片 / 电热丝 / 加热棒 / 12V 加热模块 / 5V 加热模块 / 双路加热模块 / 两档加热器 / 恒温加热模块 / 热床 / 暖风机",
			"双控制引脚加热模块：pin=加热1，pin2=加热2；支持 off / low(一档) / high(两档) / 0~2 档位控制，12V 负载必须经继电器或 MOS 驱动", false, true),
		cSpec("curtain", "执行器与显示", "遮光帘 / 电动窗帘（三线正反转）", "GPIO",
			"遮光帘 / 电动窗帘 / 窗帘电机 / 卷帘电机 / 卷帘控制器 / 遮阳帘电机 / 12V 窗帘电机 / 正反转窗帘电机 / 直流窗帘电机 / 大棚遮光帘 / 温室遮光帘 / 三线窗帘 / L298N窗帘 / 继电器窗帘",
			"三控制引脚：pin=正转/开，pin2=反转/关，pin3=使能/停止；支持 open / close / stop / toggle 控制，带互锁防直通", false, true),
	}
	// Defaults per interface family, applied only when a component did not
	// specify explicit bus/pin/address values. Decide from the FIRST interface
	// token so multi-interface devices default to their primary path
	// (e.g. soil "ADC / UART / RS485" => ADC1, not USART2).
	for i := range out {
		c := &out[i]
		bus, pin, pin2, addr := componentDefaultInterface(*c)
		if c.DefaultBus == "" {
			c.DefaultBus = bus
		}
		if c.DefaultPin == "" {
			c.DefaultPin = pin
		}
		if c.DefaultPin2 == "" {
			c.DefaultPin2 = pin2
		}
		if c.DefaultAddr == "" {
			c.DefaultAddr = addr
		}
		if c.ReadChannels == "" {
			c.ReadChannels = "value / raw / temperature / humidity / pressure / co2 / distance / current / voltage"
		}
		if c.WriteChannels == "" {
			c.WriteChannels = "value / on_off / angle / speed / color / text"
		}
	}
	// Component-specific defaults for the exact greenhouse / multi-pin modules.
	for i := range out {
		switch out[i].ID {
		case "wireless_uart":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultPin2, out[i].DefaultAddr = "USART1", "PA9", "PA10", "-"
		case "light_i2c":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultPin2, out[i].DefaultAddr = "I2C1", "PB6", "PB7", "0x23"
		case "co2_uart":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultPin2, out[i].DefaultAddr = "USART2", "PA2", "PA3", "-"
		case "soil":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultAddr = "ADC1", "PA0", "-"
		case "liquid_level":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultAddr = "ADC1", "PB0", "-"
		case "air_quality", "mq_gas":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultAddr = "ADC1", "PA3", "-"
		case "fan":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultAddr = "TIM3", "PA6", "-"
		case "pump":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultAddr = "GPIO", "PB8", "-"
		case "humidifier":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultAddr = "GPIO", "PA4", "-"
		case "heater":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultPin2, out[i].DefaultAddr = "GPIO", "PA5", "PA7", "-"
		case "curtain":
			out[i].DefaultBus, out[i].DefaultPin, out[i].DefaultPin2, out[i].DefaultPin3, out[i].DefaultAddr = "GPIO", "PA8", "PA1", "PA2", "-"
		}
	}
	return appendGapCatalogComponents(extendComponentCatalog(out))
}

// componentDefaultInterface picks coherent default bus/pins for the primary
// interface of a component family.
func componentPrimaryInterface(c ComponentSpec) string {
	iface := strings.ToUpper(strings.TrimSpace(c.Interface))
	first := iface
	for _, sep := range []string{"/", "·"} {
		if idx := strings.Index(first, sep); idx >= 0 {
			first = strings.TrimSpace(first[:idx])
		}
	}
	return first
}

func componentDefaultInterface(c ComponentSpec) (bus, pin, pin2, addr string) {
	first := componentPrimaryInterface(c)
	addr = "-"
	switch {
	case strings.Contains(first, "I2C"):
		return "I2C1", "PB6", "PB7", "0x3C"
	case strings.Contains(first, "SPI"):
		return "SPI1", "PA6", "", "-"
	case strings.Contains(first, "UART"):
		return "USART2", "PA2", "PA3", "-"
	case strings.Contains(first, "PWM"):
		return "TIM3", "PA6", "", "-"
	case strings.Contains(first, "ADC"):
		return "ADC1", "PA0", "", "-"
	}
	return "GPIO", "PA0", "", "-"
}

// uartPinsForBus returns the default STM32F1 TX/RX pins for a USART instance.
func uartPinsForBus(bus string) (tx, rx string) {
	switch strings.ToUpper(strings.TrimSpace(bus)) {
	case "USART1", "UART1":
		return "PA9", "PA10"
	case "USART3", "UART3":
		return "PB10", "PB11"
	default:
		return "PA2", "PA3"
	}
}

func ListComponents() []ComponentSpec { return componentDB }

func ComponentByID(id string) *ComponentSpec {
	key := strings.ToLower(strings.TrimSpace(id))
	for i := range componentDB {
		if componentDB[i].ID == key {
			return &componentDB[i]
		}
	}
	return nil
}

// ComponentChoiceLabel is the human-readable select option used by the
// inspector; parameters store the stable component ID while the UI resolves it
// to this label.
func ComponentChoiceLabel(c ComponentSpec) string {
	return c.Name + " [" + c.ID + "]"
}

func ComponentLabelByID(id string) string {
	if c := ComponentByID(id); c != nil {
		return ComponentChoiceLabel(*c)
	}
	return ""
}

// ComponentIDFromChoice resolves an ID or a full select label back to the
// canonical component ID.
func ComponentIDFromChoice(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if c := ComponentByID(raw); c != nil {
		return c.ID
	}
	lower := strings.ToLower(raw)
	choiceTokenEqual := func(text, token string) bool {
		for _, part := range strings.FieldsFunc(text, func(r rune) bool {
			return r == '/' || r == '|' || r == '、' || r == ',' || r == '，' || r == ';' || r == '；'
		}) {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
		return false
	}
	// 1) Exact ID / Name / dropdown label.
	for _, c := range componentDB {
		if strings.ToLower(c.Name) == lower || strings.ToLower(ComponentChoiceLabel(c)) == lower {
			return c.ID
		}
	}
	// 2) Exact token in the display name (e.g. "水泵" => pump, "水位传感器" => liquid_level).
	// board_dht carries bare-chip names like "DHT11 / DHT22 / AM2302 直焊温湿度裸片";
	// a bare model token such as "DHT22" must resolve to the "dht" module family
	// (step 4) instead of the direct-solder family. Only explicit bare-chip
	// labels (裸片/直焊/SMD/TO-92/直插/贴片) may hit board_dht here.
	for _, c := range componentDB {
		if c.ID == "board_dht" && !isBareChipLabel(raw) {
			continue
		}
		if choiceTokenEqual(c.Name, raw) {
			return c.ID
		}
	}
	// 3) Display name contains the requested keyword.
	for _, c := range componentDB {
		if c.ID == "board_dht" && !isBareChipLabel(raw) {
			continue
		}
		if strings.Contains(strings.ToLower(c.Name), lower) {
			return c.ID
		}
	}
	// 4) Exact model token match in compatibility lists.
	// Single-bus DHTxx models (DHT11/DHT22/AM2302...) belong to the "dht"
	// module family first; the "board_dht" bare-chip family is resolved by its
	// explicit "直焊裸片" labels so adding extra DHT models to I2C/temperature
	// lists never steals the canonical "dht" resolution.
	for _, c := range componentDB {
		if (c.ID == "dht" || c.ID == "board_dht") && choiceTokenEqual(c.Models, raw) {
			return "dht"
		}
	}
	for _, c := range componentDB {
		if c.ID == "dht" || c.ID == "board_dht" {
			continue
		}
		if choiceTokenEqual(c.Models, raw) {
			return c.ID
		}
	}
	// 5) Tolerate pasted model names inside the compatibility list.
	for _, c := range componentDB {
		if strings.Contains(strings.ToLower(c.Models), lower) {
			return c.ID
		}
	}
	return ""
}

func isBareChipLabel(raw string) bool {
	for _, token := range []string{"裸片", "直焊", "SMD", "TO-92", "直插", "贴片"} {
		if strings.Contains(strings.ToUpper(raw), token) {
			return true
		}
	}
	return false
}

func ComponentOptions() []string {
	out := make([]string, 0, len(componentDB))
	byGroup := map[string][]string{}
	groupOrder := []string{}
	for _, c := range componentDB {
		if _, ok := byGroup[c.Group]; !ok {
			groupOrder = append(groupOrder, c.Group)
		}
		byGroup[c.Group] = append(byGroup[c.Group], ComponentChoiceLabel(c))
	}
	for _, g := range groupOrder {
		out = append(out, byGroup[g]...)
	}
	return out
}

// ComponentHelpText is shown in the inspector under component parameters and
// in tooltips: it always lists every compatible model, never an abbreviated
// subset.
func ComponentHelpText(id string) string {
	c := ComponentByID(id)
	if c == nil {
		return ""
	}
	models := strings.Split(c.Models, "/")
	text := "支持型号（全部 " + itoa(len(models)) + " 款）：" + c.Models + "\n接口：" + c.Interface + " · " + c.Summary
	if c.MountNote != "" {
		text += "\n直焊装配：" + c.MountNote
	}
	return text + "\n读取通道示例：" + c.ReadChannels + "\n写入通道示例：" + c.WriteChannels
}

// SearchComponents finds component families by ID, name, group, summary or any
// compatible model name (case-insensitive). Used by the palette search.
func SearchComponents(query string) []ComponentSpec {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return componentDB
	}
	tokens := strings.Fields(q)
	out := []ComponentSpec{}
	for _, c := range componentDB {
		hay := strings.ToLower(c.ID + " " + c.Name + " " + c.Group + " " + c.Interface + " " + c.Models + " " + c.Summary)
		ok := true
		for _, tok := range tokens {
			if !strings.Contains(hay, tok) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
		}
	}
	return out
}

// ComponentGroups returns the ordered group names in the component catalogue.
func ComponentGroups() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, c := range componentDB {
		if !seen[c.Group] {
			seen[c.Group] = true
			out = append(out, c.Group)
		}
	}
	return out
}

func componentHelpText(id string) string {
	c := ComponentByID(id)
	if c == nil {
		return ""
	}
	models := len(strings.Split(c.Models, "/"))
	text := "支持型号（全部 " + strconv.Itoa(models) + " 款）：" + c.Models + "\n接口：" + c.Interface + " · " + c.Summary
	if c.MountNote != "" {
		text += "\n直焊装配：" + c.MountNote
	}
	return text + "\n读取通道示例：" + c.ReadChannels + "\n写入通道示例：" + c.WriteChannels
}

func componentIDsForPrompt() string {
	comps := ListComponents()
	ids := make([]string, 0, len(comps))
	for _, cs := range comps {
		ids = append(ids, cs.ID)
	}
	return strings.Join(ids, ", ")
}
