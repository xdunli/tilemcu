//go:build !js || import_worker

package app

import (
	"fmt"
	"regexp"
	"strings"
)

// 通用 EDA 外设自动识别：把原理图中常见的 I2C / SPI / 单总线 / GPIO 传感器与
// 存储器映射到 TileMCU 已有元器件目录中的 family（th_i2c、env_pressure、imu、
// light_i2c、rtc、eeprom、spi_flash、co2_i2c、ds18b20、ultrasonic 等），并根据
// 已识别的总线生成带真实引脚/地址的 component.init 初始化积木。
//
// 以前只能识别 DHT、MQ 气体、火焰、PIR、OLED、ESP、继电器、蜂鸣器和 LED；
// 其它器件即使总线已经识别出来也不会生成初始化块。这里补齐这一步，让
// “导入原理图 → 生成引脚复用/BSP/外设驱动初始化”对常见项目真正闭环。

type edaGenericFamilyRule struct {
	ID         string
	BusKind    string // i2c / spi / uart / adc / pwm / gpio
	MatchRe    *regexp.Regexp
	ModelRe    *regexp.Regexp
	DefaultMod string
	Display    string
}

var edaGenericFamilyRules = []edaGenericFamilyRule{
	{
		ID: "rtc", BusKind: "i2c", Display: "RTC 实时时钟",
		MatchRe:    regexp.MustCompile(`(?i)(DS3231|DS1307|DS1337|DS1339|PCF8563|PCF8523|PCF85163|RX8025|RX8010|RV-?3028|SD3031|SD3068|MCP7940|ISL1208|BM8563)`),
		ModelRe:    regexp.MustCompile(`(?i)(DS3231[A-Z0-9-]*|DS1307[A-Z0-9-]*|DS1337[A-Z0-9-]*|DS1339[A-Z0-9-]*|PCF8563[A-Z0-9-]*|PCF8523[A-Z0-9-]*|PCF85163[A-Z0-9-]*|RX8025[A-Z0-9-]*|RX8010[A-Z0-9-]*|RV-?3028[A-Z0-9-]*|SD3031[A-Z0-9-]*|SD3068[A-Z0-9-]*|MCP7940[A-Z0-9-]*|ISL1208[A-Z0-9-]*|BM8563[A-Z0-9-]*)`),
		DefaultMod: "DS3231",
	},
	{
		ID: "eeprom", BusKind: "i2c", Display: "I2C EEPROM",
		MatchRe:    regexp.MustCompile(`(?i)(AT24C[0-9]+|24LC[0-9]+|24AA[0-9]+|M24C[0-9]+|FM24C[0-9]+|BL24C[0-9]+|GT24C[0-9]+|CAT24C[0-9]+|P24C[0-9]+|BR24G[0-9]+|24C(01|02|04|08|16|32|64|128|256|512))`),
		ModelRe:    regexp.MustCompile(`(?i)(AT24C[0-9]+[A-Z0-9-]*|24LC[0-9]+[A-Z0-9-]*|24AA[0-9]+[A-Z0-9-]*|M24C[0-9]+[A-Z0-9-]*|FM24C[0-9]+[A-Z0-9-]*|BL24C[0-9]+[A-Z0-9-]*|GT24C[0-9]+[A-Z0-9-]*|CAT24C[0-9]+[A-Z0-9-]*|P24C[0-9]+[A-Z0-9-]*|BR24G[0-9]+[A-Z0-9-]*|24C(?:01|02|04|08|16|32|64|128|256|512)[A-Z0-9-]*)`),
		DefaultMod: "AT24C02",
	},
	{
		ID: "spi_flash", BusKind: "spi", Display: "SPI NOR Flash",
		MatchRe:    regexp.MustCompile(`(?i)(W25Q[0-9]{2}|W25X[0-9]{2}|GD25Q[0-9]{2}|GD25B[0-9]{2}|BY25Q[0-9]{2}|EN25Q[0-9]{2}|MX25L[0-9]{2}|S25FL[0-9]{2}|IS25LP[0-9]{2}|ZB25VQ[0-9]{2}|P25Q[0-9]{2}|FM25Q[0-9]{2}|25Q(16|32|64|128))`),
		ModelRe:    regexp.MustCompile(`(?i)(W25Q[0-9]+[A-Z0-9-]*|W25X[0-9]+[A-Z0-9-]*|GD25Q[0-9]+[A-Z0-9-]*|GD25B[0-9]+[A-Z0-9-]*|BY25Q[0-9]+[A-Z0-9-]*|EN25Q[0-9]+[A-Z0-9-]*|MX25L[0-9]+[A-Z0-9-]*|S25FL[0-9]+[A-Z0-9-]*|IS25LP[0-9]+[A-Z0-9-]*|ZB25VQ[0-9]+[A-Z0-9-]*|P25Q[0-9]+[A-Z0-9-]*|FM25Q[0-9]+[A-Z0-9-]*|25Q(?:16|32|64|128)[A-Z0-9-]*)`),
		DefaultMod: "W25Q64",
	},
	{
		ID: "env_pressure", BusKind: "i2c", Display: "气压/环境传感器",
		MatchRe:    regexp.MustCompile(`(?i)(BMP[0-9]{3}|BME[0-9]{3}|LPS2[0-9][A-Z0-9]*|LPS3[0-9][A-Z0-9]*|SPL06|DPS310|ICP-?101)`),
		ModelRe:    regexp.MustCompile(`(?i)(BMP[0-9]{3}[A-Z0-9-]*|BME[0-9]{3}[A-Z0-9-]*|LPS2[0-9][A-Z0-9-]*|LPS3[0-9][A-Z0-9-]*|SPL06[A-Z0-9-]*|DPS310[A-Z0-9-]*|ICP-?101[A-Z0-9-]*)`),
		DefaultMod: "BMP280",
	},
	{
		ID: "co2_i2c", BusKind: "i2c", Display: "CO₂/TVOC 传感器",
		MatchRe:    regexp.MustCompile(`(?i)(SGP3[0-9]|SGP4[0-9]|CCS811[A-Z0-9]*|SCD3[0-9]|SCD4[0-9]|K30-)`),
		ModelRe:    regexp.MustCompile(`(?i)(SGP3[0-9][A-Z0-9-]*|SGP4[0-9][A-Z0-9-]*|CCS811[A-Z0-9-]*|SCD3[0-9][A-Z0-9-]*|SCD4[0-9][A-Z0-9-]*)`),
		DefaultMod: "SCD40",
	},
	{
		ID: "co2_uart", BusKind: "uart", Display: "串口 CO₂ 传感器",
		MatchRe:    regexp.MustCompile(`(?i)(MH-?Z1[4-9]|MHZ19|JW01|ZE0[3-9][A-Z0-9-]*)`),
		ModelRe:    regexp.MustCompile(`(?i)(MH-?Z1[4-9][A-Z0-9-]*|MHZ19[A-Z0-9-]*|JW01[A-Z0-9.-]*|ZE0[3-9][A-Z0-9-]*)`),
		DefaultMod: "MH-Z19B",
	},
	{
		ID: "dust_uart", BusKind: "uart", Display: "串口颗粒物传感器",
		MatchRe:    regexp.MustCompile(`(?i)(PMS[0-9]{4}[A-Z0-9-]*|PMSA003[A-Z0-9-]*|PMSX003[A-Z0-9-]*|ZH0[3-8][A-Z0-9-]*|SDS0[0-9]{2}|SDS198|HM330[0-9])`),
		ModelRe:    regexp.MustCompile(`(?i)(PMS[0-9]{4}[A-Z0-9-]*|PMSA003[A-Z0-9-]*|PMSX003[A-Z0-9-]*|ZH0[3-8][A-Z0-9-]*|SDS0[0-9]{2}[A-Z0-9-]*|SDS198[A-Z0-9-]*|HM330[0-9][A-Z0-9-]*)`),
		DefaultMod: "PMS5003",
	},
	{
		ID: "gnss", BusKind: "uart", Display: "GNSS/GPS 定位模块",
		MatchRe:    regexp.MustCompile(`(?i)(NEO-?[6789]M|NEO-M8N|NEO-M9N|ATGM33[26]H|ATGM332D|BN-?220|BN-?880|BN-?180|BN-?280|LC76G|LC86G|L76K|L76X|GY-NEO[67]MV2|GY-GPS6MV2|GY-ATGM336H|ZED-F9P|TAU120[12]|UM980|UM982|GNSS|GPS\s*(MODULE|模组)|北斗定位|GPS定位)`),
		ModelRe:    regexp.MustCompile(`(?i)(NEO-?[6789]M[A-Z0-9-]*|NEO-M8N[A-Z0-9-]*|NEO-M9N[A-Z0-9-]*|ATGM33[26]H[A-Z0-9-]*|ATGM332D[A-Z0-9-]*|BN-?[0-9]{3}[A-Z0-9-]*|LC8[06]G[A-Z0-9-]*|L76[KX][A-Z0-9-]*|GY-NEO[67]MV2[A-Z0-9-]*|GY-GPS6MV2[A-Z0-9-]*|ZED-F9P[A-Z0-9-]*|TAU120[12][A-Z0-9-]*|UM98[02][A-Z0-9-]*)`),
		DefaultMod: "NEO-6M",
	},
	{
		ID: "fingerprint", BusKind: "uart", Display: "指纹识别模块",
		MatchRe:    regexp.MustCompile(`(?i)(AS608|AS608-232|R307|R305|R303A?|R308|ZW101|ZW111|ZW301|ZFM-?20|ZFM-?60|ZFM-?70|ZFM-?100|FPM383C|FPM383F|FPM10A|GT-521F32|GT-521F52|HLK-FM225|HLK-ZW101|指纹模块|指纹识别)`),
		ModelRe:    regexp.MustCompile(`(?i)(AS608(?:-232)?|R307|R305|R303A?|R308|ZW101|ZW111|ZW301|ZFM-?20|ZFM-?60|ZFM-?70|ZFM-?100|FPM383C|FPM383F|FPM10A|GT-521F32|GT-521F52|HLK-FM225|HLK-ZW101)`),
		DefaultMod: "AS608",
	},
	{
		ID: "power_i2c", BusKind: "i2c", Display: "I²C 电流/电压监测",
		MatchRe:    regexp.MustCompile(`(?i)(INA2(19|20|26|28|30|31|33|38|39|60|21)|MAX1704[0-9]|MAX17261|LTC2941[A-Z0-9-]*)`),
		ModelRe:    regexp.MustCompile(`(?i)(INA2(?:19|20|26|28|30|31|33|38|39|60|21)[A-Z0-9-]*|MAX1704[0-9][A-Z0-9-]*|MAX17261[A-Z0-9-]*|LTC2941[A-Z0-9-]*)`),
		DefaultMod: "INA219",
	},
	{
		ID: "color", BusKind: "i2c", Display: "RGB 颜色传感器",
		MatchRe:    regexp.MustCompile(`(?i)(TCS3472[0-9]?|TCS3400|ISL29125|VEML6040)`),
		ModelRe:    regexp.MustCompile(`(?i)(TCS3472[0-9]?[A-Z0-9-]*|TCS3400[A-Z0-9-]*|ISL29125[A-Z0-9-]*|VEML6040[A-Z0-9-]*)`),
		DefaultMod: "TCS34725",
	},
	{
		ID: "ir_temp", BusKind: "i2c", Display: "红外测温传感器",
		MatchRe:    regexp.MustCompile(`(?i)(MLX9061[45]|MLX90614[A-Z0-9-]*|GY-906[A-Z0-9-]*|GY-MLX90614)`),
		ModelRe:    regexp.MustCompile(`(?i)(MLX9061[45][A-Z0-9-]*|GY-906[A-Z0-9-]*|GY-MLX90614[A-Z0-9-]*)`),
		DefaultMod: "MLX90614",
	},
	{
		ID: "weight", BusKind: "gpio", Display: "HX711 称重传感器",
		MatchRe:    regexp.MustCompile(`(?i)(HX711[A-Z0-9-]*|HX710[A-Z0-9-]*|HX717[A-Z0-9-]*)`),
		ModelRe:    regexp.MustCompile(`(?i)(HX711[A-Z0-9-]*|HX710[A-Z0-9-]*|HX717[A-Z0-9-]*)`),
		DefaultMod: "HX711",
	},
	{
		ID: "th_i2c", BusKind: "i2c", Display: "温湿度传感器",
		MatchRe:    regexp.MustCompile(`(?i)(SHT[1-4][0-9]|SHTC[0-9]|AHT1[0-9]|AHT2[0-9]|HDC10[0-9]{2}|HDC20[0-9]{2}|HDC30[0-9]|SI70[0-9]{2}|Si7021|HTU21[A-Z0-9]*|HS300[0-9]|CHT83[0-9]{2}|AM232[0-9]|GXHT[C]?[0-9]+|GXHT[0-9]+)`),
		ModelRe:    regexp.MustCompile(`(?i)(SHT[1-4][0-9][A-Z0-9-]*|SHTC[0-9][A-Z0-9-]*|AHT1[0-9][A-Z0-9-]*|AHT2[0-9][A-Z0-9-]*|HDC10[0-9]{2}[A-Z0-9-]*|HDC20[0-9]{2}[A-Z0-9-]*|HDC30[0-9][A-Z0-9-]*|SI70[0-9]{2}[A-Z0-9-]*|Si7021[A-Z0-9-]*|HTU21[A-Z0-9-]*|HS300[0-9][A-Z0-9-]*|CHT83[0-9]{2}[A-Z0-9-]*|AM232[0-9][A-Z0-9-]*|GXHT[C]?[0-9]+[A-Z0-9-]*)`),
		DefaultMod: "SHT30",
	},
	{
		ID: "light_i2c", BusKind: "i2c", Display: "光照传感器",
		MatchRe:    regexp.MustCompile(`(?i)(BH17[0-9]{2}|TSL25[0-9]{2}|VEML[0-9]{4}|OPT300[0-9]|MAX44009|APDS-?99[0-9]{2}|LTR-?(303|308|329|553|556|559|507)|ISL290[0-9]{2})`),
		ModelRe:    regexp.MustCompile(`(?i)(BH17[0-9]{2}[A-Z0-9-]*|TSL25[0-9]{2}[A-Z0-9-]*|VEML[0-9]{4}[A-Z0-9-]*|OPT300[0-9][A-Z0-9-]*|MAX44009[A-Z0-9-]*|APDS-?99[0-9]{2}[A-Z0-9-]*|LTR-?(?:303|308|329|553|556|559|507)[A-Z0-9-]*|ISL290[0-9]{2}[A-Z0-9-]*)`),
		DefaultMod: "BH1750",
	},
	{
		ID: "imu", BusKind: "i2c", Display: "姿态/IMU 传感器",
		MatchRe:    regexp.MustCompile(`(?i)(MPU-?[0-9]{4}|ICM-?[0-9]{5}|BMI[0-9]{3}|BNO-?[0-9]{3}|LSM6[A-Z0-9]+|LSM3[A-Z0-9]+|ADXL3[0-9]{2}|HMC5883[A-Z0-9]*|QMC5883[A-Z0-9]*|LIS3[A-Z0-9]+|LIS2[A-Z0-9]+|AK8963|AK8975|ICM426[0-9]{2})`),
		ModelRe:    regexp.MustCompile(`(?i)(MPU-?[0-9]{4}[A-Z0-9-]*|ICM-?[0-9]{5}[A-Z0-9-]*|BMI[0-9]{3}[A-Z0-9-]*|BNO-?[0-9]{3}[A-Z0-9-]*|LSM6[A-Z0-9-]+|LSM3[A-Z0-9-]+|ADXL3[0-9]{2}[A-Z0-9-]*|HMC5883[A-Z0-9-]*|QMC5883[A-Z0-9-]*|LIS3[A-Z0-9-]+|LIS2[A-Z0-9-]+|AK8963[A-Z0-9-]*|AK8975[A-Z0-9-]*|ICM426[0-9]{2}[A-Z0-9-]*)`),
		DefaultMod: "MPU6050",
	},
	{
		ID: "ds18b20", BusKind: "gpio", Display: "DS18B20 单总线温度",
		MatchRe:    regexp.MustCompile(`(?i)(DS18B20|DS1820|DS1822|18B20)`),
		ModelRe:    regexp.MustCompile(`(?i)(DS18B20[A-Z0-9+-]*|DS1820[A-Z0-9+-]*|DS1822[A-Z0-9+-]*|18B20)`),
		DefaultMod: "DS18B20",
	},
	{
		ID: "ultrasonic", BusKind: "gpio", Display: "超声波测距",
		MatchRe:    regexp.MustCompile(`(?i)(HC-?SR04|US-015|US-016|HY-SRF05|JSN-SR04T|RCWL-160[0-9]|GY-US42|AJ-SR04M|A02YYUW|DYP-ME007)`),
		ModelRe:    regexp.MustCompile(`(?i)(HC-?SR04[A-Z0-9+]*|US-015[A-Z0-9-]*|US-016[A-Z0-9-]*|HY-SRF05[A-Z0-9-]*|JSN-SR04T[A-Z0-9.-]*|RCWL-160[0-9][A-Z0-9-]*|GY-US42[A-Z0-9-]*|AJ-SR04M[A-Z0-9-]*|A02YYUW[A-Z0-9-]*|DYP-ME007[A-Z0-9-]*)`),
		DefaultMod: "HC-SR04",
	},
	{
		ID: "rain", BusKind: "adc", Display: "雨滴/雨量传感器",
		MatchRe:    regexp.MustCompile(`(?i)(FC-?37|MH-RD|雨滴|雨水|雨量|\bRAIN\b|RAIN\s*(SENSOR|DETECT|MODULE))`),
		ModelRe:    regexp.MustCompile(`(?i)(FC-?37[A-Z0-9-]*|MH-RD[A-Z0-9-]*|YL-?83[A-Z0-9-]*|RAIN\s*SENSOR)`),
		DefaultMod: "FC-37",
	},
	{
		ID: "soil", BusKind: "adc", Display: "土壤湿度传感器",
		MatchRe:    regexp.MustCompile(`(?i)(FC-?28|YL-?69|YL-?83|YL-?38|HL-?69|土壤湿度|土壤水分|土壤传感器|SOIL\s*(MOISTURE|SENSOR)|CAPACITIVE\s*SOIL)`),
		ModelRe:    regexp.MustCompile(`(?i)(FC-?28[A-Z0-9-]*|YL-?69[A-Z0-9-]*|YL-?83[A-Z0-9-]*|YL-?38[A-Z0-9-]*|HL-?69[A-Z0-9-]*|CAPACITIVE\s*SOIL[A-Z0-9-]*)`),
		DefaultMod: "FC-28",
	},
	{
		ID: "light_adc", BusKind: "adc", Display: "光照/光敏传感器",
		MatchRe:    regexp.MustCompile(`(?i)(TEMT6000[A-Z0-9-]*|GL55[0-9]{2}[A-Z0-9-]*|GM55[0-9]{2}[A-Z0-9-]*|\bLDR\b|光敏电阻|光敏二极管|光敏传感器|光敏模块)`),
		ModelRe:    regexp.MustCompile(`(?i)(TEMT6000[A-Z0-9-]*|GL55[0-9]{2}[A-Z0-9-]*|GM55[0-9]{2}[A-Z0-9-]*|LDR[A-Z0-9-]*)`),
		DefaultMod: "GL5528",
	},
	{
		ID: "sound", BusKind: "adc", Display: "声音/噪声传感器",
		MatchRe:    regexp.MustCompile(`(?i)(KY-?037|KY-?038|MAX4466|MAX9814|驻极体|声音传感器|声音模块|噪声传感器|麦克风模块|SOUND\s*(SENSOR|MODULE)|MICROPHONE\s*(SENSOR|MODULE))`),
		ModelRe:    regexp.MustCompile(`(?i)(KY-?037[A-Z0-9-]*|KY-?038[A-Z0-9-]*|MAX4466[A-Z0-9-]*|MAX9814[A-Z0-9-]*)`),
		DefaultMod: "KY-037",
	},
	{
		ID: "ntc", BusKind: "adc", Display: "NTC 热敏电阻温度",
		MatchRe:    regexp.MustCompile(`(?i)(\bNTC\b|NTC[-_ ]?(10K|100K|3950|3435)|热敏电阻|MF52[A-Z0-9-]*|MF58[A-Z0-9-]*|MF72[A-Z0-9-]*|KY-?013|10K热敏|100K热敏)`),
		ModelRe:    regexp.MustCompile(`(?i)(NTC[-_ ]?(?:10K|100K|3950|3435)|MF52[A-Z0-9-]*|MF58[A-Z0-9-]*|MF72[A-Z0-9-]*|KY-?013[A-Z0-9-]*)`),
		DefaultMod: "MF52",
	},
	{
		ID: "ph", BusKind: "adc", Display: "pH 酸碱度传感器",
		MatchRe:    regexp.MustCompile(`(?i)(PH[-_ ]?(4502C|101|102|103)|PH4502C|E-201-C|SEN0161|SEN0169|酸碱度|PH\s*(电极|传感器|模块|检测))`),
		ModelRe:    regexp.MustCompile(`(?i)(PH[-_ ]?4502C[A-Z0-9-]*|PH[-_ ]?10[1-3][A-Z0-9-]*|E-201-C[A-Z0-9-]*|SEN0161[A-Z0-9-]*|SEN0169[A-Z0-9-]*)`),
		DefaultMod: "PH-4502C",
	},
	{
		ID: "tds", BusKind: "adc", Display: "TDS 水质传感器",
		MatchRe:    regexp.MustCompile(`(?i)(SEN0244|SEN0248|TDS[-_ ]?(10|20|30)|TDS\s*(传感器|模块|电极|探头)|总溶解固体|电导率传感器|EC\s*(传感器|电极))`),
		ModelRe:    regexp.MustCompile(`(?i)(SEN0244[A-Z0-9-]*|SEN0248[A-Z0-9-]*|TDS[-_ ]?(?:10|20|30)[A-Z0-9-]*)`),
		DefaultMod: "SEN0244",
	},
	{
		ID: "turbidity", BusKind: "adc", Display: "浊度传感器",
		MatchRe:    regexp.MustCompile(`(?i)(SEN0189|TS-?300B|TS-?200B|TS-?W-?0|浊度|浑浊度|TURBIDITY)`),
		ModelRe:    regexp.MustCompile(`(?i)(SEN0189[A-Z0-9-]*|TS-?300B[A-Z0-9-]*|TS-?200B[A-Z0-9-]*|TS-?W-?0[A-Z0-9-]*)`),
		DefaultMod: "SEN0189",
	},
	{
		ID: "thermocouple", BusKind: "spi", Display: "热电偶温度传感器",
		MatchRe:    regexp.MustCompile(`(?i)(MAX6675|MAX31855|MAX31856|MAX31865|MAX31850|MCP9600|MCP9601|热电偶|THERMOCOUPLE)`),
		ModelRe:    regexp.MustCompile(`(?i)(MAX6675[A-Z0-9-]*|MAX31855[A-Z0-9-]*|MAX31856[A-Z0-9-]*|MAX31865[A-Z0-9-]*|MAX31850[A-Z0-9-]*|MCP9600[A-Z0-9-]*|MCP9601[A-Z0-9-]*)`),
		DefaultMod: "MAX6675",
	},
	{
		ID: "touch", BusKind: "gpio", Display: "电容触摸按键",
		MatchRe:    regexp.MustCompile(`(?i)(TTP223|TTP224|TTP226|TTP233|AT42QT10(10|11)|触摸按键|触摸模块|触摸传感器)`),
		ModelRe:    regexp.MustCompile(`(?i)(TTP223[A-Z0-9-]*|TTP224[A-Z0-9-]*|TTP226[A-Z0-9-]*|TTP233[A-Z0-9-]*|AT42QT10(?:10|11)[A-Z0-9-]*)`),
		DefaultMod: "TTP223",
	},
	{
		ID: "hall", BusKind: "gpio", Display: "霍尔传感器",
		MatchRe:    regexp.MustCompile(`(?i)(A3144|OH3144|OH137|SS41F|SS441A|SS443A|US1881|US2881|US5881|AH3144|AH3503|DRV5013|DRV5032|霍尔传感器|霍尔开关|霍尔模块)`),
		ModelRe:    regexp.MustCompile(`(?i)(A3144[A-Z0-9-]*|OH3144[A-Z0-9-]*|OH137[A-Z0-9-]*|SS41F[A-Z0-9-]*|SS441A[A-Z0-9-]*|SS443A[A-Z0-9-]*|US1881[A-Z0-9-]*|US2881[A-Z0-9-]*|US5881[A-Z0-9-]*|AH3144[A-Z0-9-]*|AH3503[A-Z0-9-]*|DRV5013[A-Z0-9-]*|DRV5032[A-Z0-9-]*)`),
		DefaultMod: "A3144",
	},
	{
		ID: "ir", BusKind: "gpio", Display: "红外接收头",
		MatchRe:    regexp.MustCompile(`(?i)(VS1838[A-Z0-9-]*|HS0038[A-Z0-9-]*|TSOP38[0-9]{2}[A-Z0-9-]*|TSOP48[0-9]{2}[A-Z0-9-]*|TSOP17[0-9]{2}[A-Z0-9-]*|IRM-?3638[A-Z0-9-]*|IRM-?2638[A-Z0-9-]*|SYN480R[A-Z0-9-]*|SYN470R[A-Z0-9-]*|SM0038[A-Z0-9-]*|KY-?022[A-Z0-9-]*|HX1838[A-Z0-9-]*|HS1838[A-Z0-9-]*|红外接收头|红外接收模块|红外接收器|红外遥控接收)`),
		ModelRe:    regexp.MustCompile(`(?i)(VS1838[A-Z0-9-]*|HS0038[A-Z0-9-]*|TSOP38[0-9]{2}[A-Z0-9-]*|TSOP48[0-9]{2}[A-Z0-9-]*|TSOP17[0-9]{2}[A-Z0-9-]*|IRM-?3638[A-Z0-9-]*|IRM-?2638[A-Z0-9-]*|SYN480R[A-Z0-9-]*|SYN470R[A-Z0-9-]*|SM0038[A-Z0-9-]*|KY-?022[A-Z0-9-]*|HX1838[A-Z0-9-]*|HS1838[A-Z0-9-]*)`),
		DefaultMod: "VS1838B",
	},
	{
		ID: "vibration", BusKind: "gpio", Display: "振动/震动传感器",
		MatchRe:    regexp.MustCompile(`(?i)(SW-?420|SW-?18010P|SW-?18015P|SW-?18020P|震动传感器|振动传感器|VIBRATION\s*(SENSOR|MODULE|SWITCH))`),
		ModelRe:    regexp.MustCompile(`(?i)(SW-?420[A-Z0-9-]*|SW-?18010P[A-Z0-9-]*|SW-?18015P[A-Z0-9-]*|SW-?18020P[A-Z0-9-]*)`),
		DefaultMod: "SW-420",
	},
	{
		ID: "water_flow", BusKind: "gpio", Display: "水流量传感器",
		MatchRe:    regexp.MustCompile(`(?i)(YF-?S201|YF-?S401|YF-?S402|YF-?B1|YF-?B5|YF-?B6|FS400A|FS300A|水流量传感器|水流传感器|流量传感器|HALL\s*WATER\s*FLOW)`),
		ModelRe:    regexp.MustCompile(`(?i)(YF-?S201[A-Z0-9-]*|YF-?S401[A-Z0-9-]*|YF-?S402[A-Z0-9-]*|YF-?B1[A-Z0-9-]*|YF-?B5[A-Z0-9-]*|YF-?B6[A-Z0-9-]*|FS400A[A-Z0-9-]*|FS300A[A-Z0-9-]*)`),
		DefaultMod: "YF-S201",
	},
	{
		ID: "servo", BusKind: "pwm", Display: "舵机",
		MatchRe:    regexp.MustCompile(`(?i)(SG90S?|MG90S?|MG995|MG996R?|MG946R|DS3218|DS3225|LD-?1501MG|TowerPro|9g舵机|舵机|\bSERVO\b|SERVO\s*(MOTOR|MODULE))`),
		ModelRe:    regexp.MustCompile(`(?i)(SG90S?|MG90S?|MG995|MG996R?|MG946R|DS3218|DS3225|LD-?1501MG)`),
		DefaultMod: "SG90",
	},
	{
		ID: "lcd_char", BusKind: "i2c", Display: "字符 LCD（PCF8574 I²C）",
		MatchRe:    regexp.MustCompile(`(?i)(LCD1602|LCD2004|LCD0802|LCD1601|LCD1604|1602\s*(LCD|液晶|模块|I2C)|2004\s*(LCD|液晶|模块|I2C)|HD44780|1602\s*转接板|LCD\s*(字符|液晶))`),
		ModelRe:    regexp.MustCompile(`(?i)(LCD1602[A-Z0-9-]*|LCD2004[A-Z0-9-]*|LCD0802[A-Z0-9-]*|LCD1601[A-Z0-9-]*|LCD1604[A-Z0-9-]*|1602\s*LCD[A-Z0-9-]*|2004\s*LCD[A-Z0-9-]*)`),
		DefaultMod: "LCD1602",
	},
}

// edaLooksLikeSpecificPeripheral 标记已有专用识别分支会处理的器件，
// 避免通用识别重复生成初始化积木。
func edaLooksLikeSpecificPeripheral(text string) bool {
	up := strings.ToUpper(text)
	if up == "" {
		return false
	}
	checks := []string{
		"DHT11", "DHT22", "AM2302", "AM2301",
		"MQ-2", "MQ-7", "MQ-135", "MQ2", "MQ7", "MQ135",
		"YG1006", "火焰",
		"HC-SR501", "HC-SR505", "PIR", "人体",
		"OLED", "SSD1306", "SSD131", "SH110",
		"ESP8266", "ESP-01", "NODEMCU", "ESP-12", "ESP8266MOD", "ESP32",
		"继电器", "RELAY", "SRD-", "JQC-",
		"FMQ", "BEEP", "BUZZER", "蜂鸣",
	}
	for _, kw := range checks {
		if strings.Contains(up, kw) {
			return true
		}
	}
	// 传感器/显示模块的描述里常出现“内置 LED / 背光 LED”，不能因此被当成 LED 灯珠。
	if strings.Contains(up, "LED") && !strings.Contains(up, "OLED") {
		return !edaTextMentionsSensorOrDisplay(up)
	}
	return false
}

// edaTextMentionsSensorOrDisplay 判断文本是否在描述传感器/显示类模块，
// 用于避免描述里出现“LED 背光/内置 LED”被误判成 LED 指示灯。
func edaTextMentionsSensorOrDisplay(up string) bool {
	for _, kw := range []string{"传感器", "SENSOR", "COLOR", "颜色", "RGB", "背光", "BACKLIGHT", "DISPLAY", "LCD", "屏"} {
		if strings.Contains(up, kw) {
			return true
		}
	}
	return false
}

// edaLooksLikeLEDModule 仅把真正的 LED 指示灯/灯珠/灯带识别为 LED 输出；
// 带“传感器/RGB/背光/显示”等描述的模块交给通用外设识别。
func edaLooksLikeLEDModule(text string) bool {
	up := strings.ToUpper(text)
	if !strings.Contains(up, "LED") || strings.Contains(up, "OLED") {
		return false
	}
	return !edaTextMentionsSensorOrDisplay(up)
}

type edaGenericComponent struct {
	Family  string
	Model   string
	Label   string
	Params  map[string]string
	BusText string
}

func edaGenericInstance(family, ref string) string {
	clean := strings.ToLower(strings.TrimSpace(ref))
	if clean == "" {
		return family + "1"
	}
	var b strings.Builder
	for _, r := range clean {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	suffix := b.String()
	if suffix == "" {
		suffix = "1"
	}
	return family + "_" + suffix
}

func edaPickGenericModel(rule edaGenericFamilyRule, rawText string) string {
	if m := rule.ModelRe.FindString(rawText); m != "" {
		m = strings.TrimSpace(strings.TrimRight(m, "-_"))
		if m != "" {
			return m
		}
	}
	return rule.DefaultMod
}

// edaResolveI2CAddress 返回常见 I2C 传感器/存储器的默认 7 位地址。
// 先复用组件目录里的型号专属默认值，再按 family 前缀表兜底，最后才用
// 目录默认地址，避免 MPU6050/AT24C02 这类器件误用 0x3C。
func edaResolveI2CAddress(familyID, model string) string {
	up := strings.ToUpper(strings.TrimSpace(model))
	if ov, ok := componentModelOverride(model); ok && strings.HasPrefix(strings.ToUpper(ov.bus), "I2C") && ov.addr != "" && ov.addr != "-" {
		return ov.addr
	}
	has := func(prefixes ...string) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(up, p) {
				return true
			}
		}
		return false
	}
	switch familyID {
	case "th_i2c":
		switch {
		case has("SHT2", "HTU21", "SI7021", "SI7020", "HDC1080", "HDC2010", "HDC2080"):
			return "0x40"
		case has("AHT10", "AHT20", "AHT21", "AHT25", "AHT30"):
			return "0x38"
		case has("SHTC1", "SHTC3"):
			return "0x70"
		case has("AM2320", "AM2321", "AM2322"):
			return "0x5C"
		case has("HS3001", "HS3002", "HS3003", "HS3004"):
			return "0x44"
		default:
			return "0x44"
		}
	case "env_pressure":
		switch {
		case has("BMP180", "BMP085", "BMP183"):
			return "0x77"
		case has("LPS22", "LPS25", "LPS27", "LPS28", "LPS33", "LPS35"):
			return "0x5C"
		default:
			return "0x76"
		}
	case "imu":
		switch {
		case has("LSM6DS3", "LSM6DSL", "LSM6DSM", "LSM6DSO", "LSM6DSR"):
			return "0x6A"
		case has("ADXL345", "ADXL343"):
			return "0x53"
		case has("HMC5883", "QMC5883", "QMC5883P"):
			return "0x1E"
		case has("QMC5883L"):
			return "0x0D"
		case has("LIS2DH", "LIS3DH"):
			return "0x18"
		case has("MPU6", "MPU-", "ICM20", "ICM-", "ICM4", "BMI1", "BMI2", "BMI0"):
			return "0x68"
		default:
			return "0x68"
		}
	case "rtc":
		switch {
		case has("PCF8563", "PCF8523", "PCF85163", "BM8563"):
			return "0x51"
		case has("RX8025"):
			return "0x32"
		case has("RV-3028", "RV3028"):
			return "0x52"
		case has("ISL1208"):
			return "0x6F"
		default:
			return "0x68"
		}
	case "eeprom":
		return "0x50"
	case "co2_i2c":
		switch {
		case has("SGP30"):
			return "0x58"
		case has("SGP40", "SGP41"):
			return "0x59"
		case has("CCS811"):
			return "0x5A"
		case has("SCD30"):
			return "0x61"
		case has("SCD4"):
			return "0x62"
		default:
			return "0x58"
		}
	case "light_i2c":
		switch {
		case has("BH1750", "BH1751", "BH1721", "BH1745", "BH1749"):
			return "0x23"
		case has("VEML7700", "VEML6030", "VEML6035"):
			return "0x10"
		case has("TSL2591", "TSL259", "LTR303", "LTR-303", "LTR329", "LTR-329"):
			return "0x29"
		case has("TSL2561", "TSL2560"):
			return "0x39"
		case has("VEML6070"):
			return "0x38"
		case has("APDS9960", "APDS-9960", "APDS9930", "APDS-9930"):
			return "0x39"
		case has("LTR308", "LTR-308"):
			return "0x53"
		case has("MAX44009", "MAX44007"):
			return "0x4A"
		case has("OPT300"):
			return "0x44"
		default:
			return "0x23"
		}
	case "power_i2c":
		switch {
		case has("MAX1704", "MAX1726"):
			return "0x36"
		case has("LTC2941"):
			return "0x64"
		default:
			return "0x40"
		}
	case "color":
		switch {
		case has("ISL29125"):
			return "0x44"
		case has("VEML6040"):
			return "0x10"
		default:
			return "0x29"
		}
	case "lcd_char":
		// PCF8574T 常见地址 0x27，PCF8574A / 部分 0x3F 转接板使用 0x3F。
		if strings.Contains(up, "PCF8574A") || strings.Contains(up, "0X3F") || strings.HasSuffix(up, "-3F") {
			return "0x3F"
		}
		return "0x27"
	case "ir_temp":
		return "0x5A"
	}
	if c := ComponentByID(familyID); c != nil && c.DefaultAddr != "" && c.DefaultAddr != "-" && c.DefaultAddr != "0x3C" {
		return c.DefaultAddr
	}
	return "-"
}

// edaAutoResolveComponent 根据器件文本、总线分析结果与引脚映射，解析出可用的
// component.init 参数。返回 false 表示不属于当前通用识别范围或缺少关键引脚。
func edaAutoResolveComponent(doc *JLCEDAProject, c JLCEDAComponent, busInfo *edaBusAnalysis, mcuPinForNet func(string) string) (edaGenericComponent, bool) {
	if doc == nil || busInfo == nil {
		return edaGenericComponent{}, false
	}
	rawText := strings.Join([]string{c.Name, c.Value, c.Device, c.Description, c.ManufacturerPart, c.Symbol}, " ")
	var rule *edaGenericFamilyRule
	for i := range edaGenericFamilyRules {
		if edaGenericFamilyRules[i].MatchRe.MatchString(rawText) {
			rule = &edaGenericFamilyRules[i]
			break
		}
	}
	if rule == nil {
		return edaGenericComponent{}, false
	}
	model := edaPickGenericModel(*rule, rawText)
	instance := edaGenericInstance(rule.ID, c.Ref)
	displayName := strings.TrimSpace(c.Name)
	if displayName == "" || len(displayName) > 28 {
		displayName = rule.Display
	}
	switch rule.BusKind {
	case "i2c":
		scl, sda, bus := "", "", ""
		if ib := busInfo.find("i2c", c.Ref); ib != nil {
			pins := busInfo.pinsForRef("i2c", c.Ref)
			if len(pins) == 0 {
				pins = ib.Pins
			}
			scl, sda, bus = pins["scl"], pins["sda"], ib.Instance
		}
		if scl == "" || sda == "" {
			for _, pin := range c.Pins {
				role := edaRoleI2C(pin.Name)
				if role == "" {
					role = edaRoleI2C(pin.Net)
				}
				if role == "" {
					continue
				}
				gpio := ""
				if mcuPinForNet != nil {
					gpio = mcuPinForNet(pin.Net)
				}
				if gpio == "" {
					continue
				}
				if role == "scl" && scl == "" {
					scl = gpio
				}
				if role == "sda" && sda == "" {
					sda = gpio
				}
			}
		}
		if scl == "" || sda == "" || scl == sda {
			return edaGenericComponent{}, false
		}
		if bus == "" {
			if b := busInfo.findByPins("i2c", map[string]string{"scl": scl, "sda": sda}); b != nil {
				bus = b.Instance
			} else if (scl == "PB10" && sda == "PB11") || (scl == "PB11" && sda == "PB10") {
				bus = "I2C2"
			} else {
				bus = "I2C1"
			}
		}
		addr := edaResolveI2CAddress(rule.ID, model)
		label := fmt.Sprintf("%s %s (%s SCL %s / SDA %s %s)", model, rule.Display, bus, scl, sda, addr)
		return edaGenericComponent{
			Family: rule.ID, Model: model, Label: label, BusText: bus,
			Params: map[string]string{
				"component": rule.ID, "instance": instance, "model": model,
				"pin": scl + "," + sda, "scl": scl, "sda": sda,
				"bus": bus, "address": addr,
			},
		}, true
	case "spi":
		sck, mosi, miso, cs, bus := "", "", "", "", ""
		if sb := busInfo.find("spi", c.Ref); sb != nil {
			pins := busInfo.pinsForRef("spi", c.Ref)
			if len(pins) == 0 {
				pins = sb.Pins
			}
			sck, mosi, miso, cs, bus = pins["sck"], pins["mosi"], pins["miso"], pins["cs"], sb.Instance
		}
		if bus == "" || sck == "" || (mosi == "" && miso == "") || cs == "" {
			return edaGenericComponent{}, false
		}
		label := fmt.Sprintf("%s %s (%s SCK %s / MOSI %s / MISO %s / CS %s)", model, rule.Display, bus, sck, mosi, miso, cs)
		return edaGenericComponent{
			Family: rule.ID, Model: model, Label: label, BusText: bus,
			Params: map[string]string{
				"component": rule.ID, "instance": instance, "model": model,
				"pin": cs, "sck": sck, "mosi": mosi, "miso": miso, "cs": cs,
				"bus": bus, "address": "-",
			},
		}, true
	case "uart":
		tx, rx, bus := "", "", ""
		if ub := busInfo.find("uart", c.Ref); ub != nil {
			pins := busInfo.pinsForRef("uart", c.Ref)
			if len(pins) == 0 {
				pins = ub.Pins
			}
			tx, rx, bus = pins["tx"], pins["rx"], ub.Instance
		}
		if tx == "" || rx == "" {
			// 没有直接挂到已识别串口时，按器件引脚/网络名为 UART 传感器补默认串口。
			for _, pin := range c.Pins {
				role := edaRoleUART(pin.Name)
				if role == "" {
					role = edaRoleUART(pin.Net)
				}
				if role == "" {
					continue
				}
				gpio := ""
				if mcuPinForNet != nil {
					gpio = mcuPinForNet(pin.Net)
				}
				if gpio == "" {
					continue
				}
				if role == "tx" && tx == "" {
					tx = gpio
				}
				if role == "rx" && rx == "" {
					rx = gpio
				}
			}
		}
		if tx == "" || rx == "" || tx == rx {
			return edaGenericComponent{}, false
		}
		if bus == "" {
			if b := busInfo.findByPins("uart", map[string]string{"tx": tx, "rx": rx}); b != nil {
				bus = b.Instance
			} else if inst, rtx, rrx := edaResolveUART(tx, rx, tx, rx, map[string]bool{}); inst != "" && rtx != "" && rrx != "" {
				bus, tx, rx = inst, rtx, rrx
			}
		}
		if bus == "" {
			bus = "USART1"
		}
		label := fmt.Sprintf("%s %s (%s TX %s / RX %s)", model, rule.Display, bus, tx, rx)
		return edaGenericComponent{
			Family: rule.ID, Model: model, Label: label, BusText: bus,
			Params: map[string]string{
				"component": rule.ID, "instance": instance, "model": model,
				"pin": tx + "," + rx, "tx": tx, "rx": rx,
				"bus": bus, "address": "-",
			},
		}, true
	case "adc":
		pin := edaPickAnalogPin(c, mcuPinForNet)
		if pin == "" {
			return edaGenericComponent{}, false
		}
		label := fmt.Sprintf("%s %s (%s ADC)", model, rule.Display, pin)
		return edaGenericComponent{
			Family: rule.ID, Model: model, Label: label, BusText: "ADC1",
			Params: map[string]string{
				"component": rule.ID, "instance": instance, "model": model,
				"pin": pin, "bus": "ADC1", "address": "-",
			},
		}, true
	case "pwm":
		pin := edaPickPWMPin(c, mcuPinForNet)
		if pin == "" {
			return edaGenericComponent{}, false
		}
		label := fmt.Sprintf("%s %s (PWM %s)", model, rule.Display, pin)
		return edaGenericComponent{
			Family: rule.ID, Model: model, Label: label, BusText: "PWM",
			Params: map[string]string{
				"component": rule.ID, "instance": instance, "model": model,
				"pin": pin, "bus": "PWM", "address": "-",
			},
		}, true
	case "gpio":
		pin, pin2 := "", ""
		if rule.ID == "ultrasonic" {
			for _, p := range c.Pins {
				pn := strings.ToUpper(strings.TrimSpace(p.Name))
				if pn == "" || jlcPinLooksPowerOrNoise(p.Net) {
					continue
				}
				gpio := ""
				if mcuPinForNet != nil {
					gpio = mcuPinForNet(p.Net)
				}
				if gpio == "" {
					continue
				}
				switch {
				case strings.Contains(pn, "TRIG") || pn == "T" || pn == "T1":
					if pin == "" {
						pin = gpio
					}
				case strings.Contains(pn, "ECHO") || pn == "E" || pn == "R":
					if pin2 == "" {
						pin2 = gpio
					}
				}
			}
			if pin == "" || pin2 == "" || pin == pin2 {
				return edaGenericComponent{}, false
			}
		} else if rule.ID == "weight" {
			// HX711 / HX710：DT(DOUT/DATA) 接 MCU 输入，SCK(PD_SCK) 接 MCU 输出。
			for _, p := range c.Pins {
				pn := strings.ToUpper(strings.TrimSpace(p.Name))
				if pn == "" || jlcPinLooksPowerOrNoise(p.Net) {
					continue
				}
				gpio := ""
				if mcuPinForNet != nil {
					gpio = mcuPinForNet(p.Net)
				}
				if gpio == "" {
					continue
				}
				switch {
				case pn == "SCK" || pn == "SCLK" || pn == "PD_SCK" || pn == "CLK" || strings.Contains(pn, "SCK"):
					if pin2 == "" {
						pin2 = gpio
					}
				case pn == "DT" || pn == "DIO" || pn == "DOUT" || pn == "DATA" || pn == "OUT" || strings.Contains(pn, "DOUT") || strings.Contains(pn, "DATA"):
					if pin == "" {
						pin = gpio
					}
				}
			}
			if pin == "" || pin2 == "" || pin == pin2 {
				return edaGenericComponent{}, false
			}
		} else {
			// DS18B20：找到唯一的信号脚（DQ/DATA/1WIRE/IO 等）。
			for _, p := range c.Pins {
				if jlcPinLooksPowerOrNoise(p.Net) {
					continue
				}
				gpio := ""
				if mcuPinForNet != nil {
					gpio = mcuPinForNet(p.Net)
				}
				if gpio != "" {
					pin = gpio
					break
				}
			}
			if pin == "" {
				return edaGenericComponent{}, false
			}
		}
		label := fmt.Sprintf("%s %s (%s)", model, rule.Display, pin)
		if pin2 != "" {
			if rule.ID == "ultrasonic" {
				label = fmt.Sprintf("%s %s (TRIG %s / ECHO %s)", model, rule.Display, pin, pin2)
			} else if rule.ID == "weight" {
				label = fmt.Sprintf("%s %s (DT %s / SCK %s)", model, rule.Display, pin, pin2)
			}
		}
		params := map[string]string{
			"component": rule.ID, "instance": instance, "model": model,
			"pin": pin, "bus": "GPIO", "address": "-",
		}
		if pin2 != "" {
			params["pin2"] = pin2
		}
		return edaGenericComponent{
			Family: rule.ID, Model: model, Label: label, BusText: "GPIO", Params: params,
		}, true
	}
	return edaGenericComponent{}, false
}

// edaIsAnalogCapableGPIO 判断常见 STM32F1/F4 的 ADC 引脚（PA0-PA7、PB0-PB1、PC0-PC5），
// 避免把模拟传感器误挂到只能做数字 GPIO 的引脚上导致 ADC 读到固定 0。
func edaIsAnalogCapableGPIO(pin string) bool {
	switch strings.ToUpper(strings.TrimSpace(pin)) {
	case "PA0", "PA1", "PA2", "PA3", "PA4", "PA5", "PA6", "PA7",
		"PB0", "PB1", "PC0", "PC1", "PC2", "PC3", "PC4", "PC5":
		return true
	}
	return false
}

// edaIsPWMCapableGPIO 返回 F1/F4 都可用 TIM1-TIM4 输出且 BSP 舵机映射能覆盖的引脚。
func edaIsPWMCapableGPIO(pin string) bool {
	switch strings.ToUpper(strings.TrimSpace(pin)) {
	case "PA6", "PA7", "PA8", "PA9", "PA10", "PA11",
		"PB0", "PB1", "PB6", "PB7", "PB8", "PB9":
		return true
	}
	return false
}

func edaPinLooksPowerByName(name string) bool {
	u := strings.ToUpper(strings.TrimSpace(name))
	if u == "" {
		return false
	}
	for _, kw := range []string{"VCC", "VDD", "VSS", "GND", "5V", "3V3", "3.3V", "VBUS", "VBAT"} {
		if u == kw || strings.HasPrefix(u, kw+"_") || strings.HasPrefix(u, kw+"-") {
			return true
		}
	}
	return false
}

func edaAnalogPinScore(name string) int {
	u := strings.ToUpper(strings.TrimSpace(name))
	switch {
	case u == "AO" || u == "AOUT" || u == "PO" || u == "ANALOG" || u == "ADC" ||
		strings.Contains(u, "AOUT") || strings.Contains(u, "ANALOG") || strings.Contains(u, "模拟"):
		return 5
	case u == "OUT" || u == "SIG" || u == "SIGNAL" || u == "VOUT" ||
		strings.Contains(u, "SIG") || strings.Contains(u, "信号"):
		return 4
	case u == "TO" || u == "A" || u == "S":
		return 3
	case u == "DO" || u == "DOUT" || strings.Contains(u, "DOUT") || strings.Contains(u, "DIGITAL"):
		return 1
	}
	return 2
}

func edaPickAnalogPin(c JLCEDAComponent, mcuPinForNet func(string) string) string {
	if mcuPinForNet == nil {
		return ""
	}
	bestPin, bestScore := "", 0
	for _, p := range c.Pins {
		pn := strings.ToUpper(strings.TrimSpace(p.Name))
		if edaPinLooksPowerByName(pn) || jlcPinLooksPowerOrNoise(p.Net) {
			continue
		}
		gpio := strings.ToUpper(strings.TrimSpace(mcuPinForNet(p.Net)))
		if gpio == "" || !edaIsAnalogCapableGPIO(gpio) {
			continue
		}
		score := edaAnalogPinScore(pn)
		if score > bestScore {
			bestPin, bestScore = gpio, score
		}
	}
	return bestPin
}

func edaPWMPinScore(name string) int {
	u := strings.ToUpper(strings.TrimSpace(name))
	switch {
	case strings.Contains(u, "PWM") || u == "SIG" || u == "SIGNAL" ||
		strings.Contains(u, "信号") || strings.Contains(u, "CTRL") || strings.Contains(u, "CONTROL"):
		return 5
	case u == "OUT":
		return 4
	case u == "S" || u == "D":
		return 3
	}
	return 2
}

func edaPickPWMPin(c JLCEDAComponent, mcuPinForNet func(string) string) string {
	if mcuPinForNet == nil {
		return ""
	}
	bestPin, bestScore := "", 0
	for _, p := range c.Pins {
		pn := strings.ToUpper(strings.TrimSpace(p.Name))
		if edaPinLooksPowerByName(pn) || jlcPinLooksPowerOrNoise(p.Net) {
			continue
		}
		gpio := strings.ToUpper(strings.TrimSpace(mcuPinForNet(p.Net)))
		if gpio == "" || !edaIsPWMCapableGPIO(gpio) {
			continue
		}
		score := edaPWMPinScore(pn)
		if score > bestScore {
			bestPin, bestScore = gpio, score
		}
	}
	return bestPin
}
