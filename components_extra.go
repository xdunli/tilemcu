//go:build !js

package main

import "strings"

// New model groups for the extended catalog collected by the user. Each family
// is searchable by every listed model name and shares a concrete driver path
// (see componentDriverAlias) so it generates init/read/write/power blocks.
var extraComponentModels = map[string]string{
	"th_i2c":              `SHT30|SHT31|SHT35|SHT40|SHT45|SHT20|SHT21|SHT25|SHT71|SHT75|SHT85|SHT90|AM2302|AM2315|AM2320|AM2321|HTU21D|HTU31D|SI7021|SI7006|HDC1080|HDC2080|AHT10|AHT15|AHT20|AHT25|AHT30|AHT35|SHTC3|SHTC1|CHTS01|CHTS02|WHT03|WHT04|WHT05|HIH4000|HIH5030|HIH6130|HIH7000|HIH9000|HS1101|HS230|HS3003`,
	"env_pressure":        `BMP180|BMP085|BMP280|BMP380|BMP388|BMP390|BMP581|BME280|BME680|BME688|LPS22HB|LPS22HH|LPS25H|LPS25HB|LPS27HHW|LPS28DFW|MPL3115A2|MPL5011|MPL115A2|FXOS8700|ICP10100|ICP10111|ICP20100|MS5611|MS5607|MS5837|MS5805|MS5840|HP203B|HP206C|SPL06-007|SPL06|大气压力变送器4-20mA|微压气压传感器|绝压传感器|差压气压传感器|海拔高度气压模块|登山高度计模块|无人机高度气压传感器|防水气压水深传感器|潜水深度气压模块|矿井气压监测传感器|隧道大气压力变送器|实验室高精度气压传感器|无尘车间温湿度压差一体变送器|洁净室露点温湿度传感器|烘干房高温湿度传感器|桑拿房耐高温湿度探头|露点变送器|温湿度一体变送器RS485|壁挂温湿度4-20mA|管道温湿度探头|风管温湿度传感器|冷库温湿度传感器|机房温湿度变送器|档案馆温湿度记录仪|大棚温湿度传感器|农业大棚露点传感器|蘑菇房温湿度模块|温室无线温湿度LoRa|蓝牙温湿度计BLE-HUM|NB-IoT温湿度采集终端`,
	"env_multi":           `BME280|BME680|BME688|AHT20+BMP280|SHT30+BMP280|SGP30+SHT30|PMS5003+SGP30|ZPHS01|ZPH02|ZPH03|ZP07|ZP14|ZE04B|ZE06A|ZE08|ZE10|ZE25|四合一气体模组|三合一气体模组|多合一空气模组|室内空气质量多合一模组|新风系统CO2+VOC模组|粮仓温湿度+CO2多合一模组|温湿度压差一体变送器|洁净室露点温湿度传感器|烘干房高温湿度传感器|桑拿房耐高温湿度探头`,
	"co2_i2c":             `SGP30|SGP40|SGP41|SGP50|SGP60|CCS811|CCS805|SGC3|SCD30|SCD40|SCD41|ENS160|SGP30模块|SGP40模块|SCD41模块|SGC3模块`,
	"co2_uart":            `MH-Z19B|MH-Z19C|MH-Z19D|MH-Z19E|MH-Z19S|MH-Z19A|MH-Z14|MH-Z14A|MH-Z14B|MH-Z16|MH-Z9041A|MH-411D|AN-100|AN-200|SenseAir S8|SenseAir S11|S8|S11|T6612|T6703|K30|K33|JW01|JW01-CO2|JW01-CO2-V2.2|JW01-V2.2|JW01-3IN1|JW01三合一|红外CO2传感器|激光甲烷传感器MH-Z9041A`,
	"dust_uart":           `PMS5003|PMS7003|PMS3003|PMSA003|PMS5005|PMS7003M|PMS1003|PMSA003|ZH03B|ZH06-I|ZH10-VHT|SDS011|SDS021|SDS031|SDS1983|DSM501A|DSM501B|HPD05|HPD08|HPD12|激光粉尘传感器|PM2.5激光传感器|粉尘传感器|颗粒物传感器`,
	"dust_adc":            `GP2Y1010AU0F|GP2Y1014AU0F|PPD42NS|夏普粉尘传感器|红外粉尘传感器|Sharp GP2Y1010|Sharp GP2Y1014`,
	"mq_gas":              `MQ-2|MQ-3|MQ-4|MQ-5|MQ-6|MQ-7|MQ-8|MQ-9|MQ-135|MQ-136|MQ-137|MQ-138|MQ-214|MQ-216|MQ-309A|MQ-309B|MQ-309C|MQ-309D|ZMQ-2|ZMQ-3|ZMQ-135|MQ-2烟雾|MQ-3酒精|MQ-4甲烷|MQ-5液化气|MQ-6燃气|MQ-7一氧化碳|MQ-8氢气|MQ-9可燃CO|MQ-135空气质量|MQ-136硫化氢|MQ-137氨气|MQ-138甲醛|MQ-214可燃气体|MQ-216酒精|MQ-309A燃气|MQ-309B一氧化碳|MQ-309C氨气|MQ-309D甲醛|烟雾传感器MQ-2|酒精蒸汽MQ-3|油烟传感器|可燃气体传感器|燃气泄漏传感器|瓦斯传感器|沼气甲烷传感器|燃气管道检漏传感器`,
	"light_i2c":           `BH1790|BH1750FVI|BH1680|BH1721|BH1749|BH1750|TSL2561|TSL2591|TSL237|TSL238|TSL2550|VEML7700|VEML6030|VEML6040|VEML6075|VEML6070|LTR308|LTR420|LTR390UV|SI1145|SI1132|APDS9960|APDS9930|APDS9800|TCS3200|TCS230|TCS34725|TCS34727|TCS3414|TCS3900|ADJD-3800|OPR220|E3F-DS30C4|漫反射颜色传感器|光纤色标探头|印刷色差检测传感器|激光颜色识别传感器|可见光强度变送器|光照度4-20mA变送器|农业光照传感器PAR|光合有效辐射传感器|日照时数传感器|太阳总辐射传感器|GUVA-S12SD|GUVA-C32SM|UVI紫外线指数模块|UV-C紫外线强度传感器|UV-B紫外探头|VEML6075紫外线|紫外线传感器|紫外传感器|UV传感器|光强传感器|色温传感器|颜色识别模块`,
	"light_adc":           `光敏电阻|GL5516|GL5528|光敏传感器|光照度传感器|可见光强度变送器|光照度4-20mA变送器|农业光照传感器PAR|光合有效辐射传感器|日照时数传感器|太阳总辐射传感器|GUVA-S12SD|GUVA-C32SM|UVI紫外线指数模块|UV-C紫外线强度传感器|UV-B紫外探头|紫外线传感器|光强变送器|照度变送器|光控开关`,
	"photo_lm393":         `光敏电阻模块|光敏电阻传感器模块|LM393光敏模块|5516光敏模块|5528光敏模块|GL5516模块|GL5528模块|光敏检测模块|光电传感器模块|亮度传感器模块|光控开关模块|GY-30|BH1750模块`,
	"temp_digital":        `SHT30|SHT31|SHT35|SHT40|SHT45|SHT20|SHT21|SHT25|SHT71|SHT75|SHT85|SHT90|AM2302|AM2315|AM2320|AM2321|HTU21D|HTU31D|BME280|BMP280|BMP390|BME680|BME688|TMP36|TMP37|TMP38|MCP9700|MCP9701|MCP9808|MCP9844|TSL2561|SI7021|SI7006|HDC1080|HDC2080|AHT10|AHT15|AHT20|AHT25|AHT30|AHT35|SHTC3|SHTC1|LTR-390UV|MAX31725|MAX31750|TSYS01|TMP102|TMP75|TMP32|AT30TS75|STM32内置TMP传感器|SMBus TMP05|TMP05|HIH4000|HIH5030|HIH6130|HIH7000|HIH9000|HS1101|HS230|HS3003|CHTS01|CHTS02|WHT03|WHT04|WHT05|HDC2010|HDC3020|TMP112|TMP117|TMP006|TMP007|TMP100|TMP101|TMP175|TMP275|LM75|LM75A|LM75B|LM95071|MCP9800|MCP9801|MCP9802|MCP9803|DS1621|DS1624|DS1631|DS1721|DS1775|DS7505|ADT7410|ADT7420|TMP411|MAX6639|MAX6642|MAX6654|MAX1617|MAX31875|LM73|STLM75|CAT34TS02|TSE2002`,
	"temp_industrial":     `MAX31855|MAX31856|MAX6675|MAX31850|MAX31865|AD8495|AD8496|AD8497|AD595|AD594|AD592|AD590|WZP-PT100|WZPK-PT100|PT1000铂电阻|Cu50铜电阻|K型热电偶WRN-01|E型WRN-02|J型WRN-03|T型WRN-04|S型WRP-01|R型WRQ-01|B型WRR-01|热电偶模块K-AD|变送器SBWZ-PT100|一体化温度变送器4-20mA|防水PT100探头|贴片PT100|薄膜PT100|PT100转485模块|壁挂温度传感器RS485|管道温度探头|插入式温度变送器|贴片式温度变送器|高温型PT100|低温型PT100|铠装热电偶|压簧热电偶|端面热电偶|磁吸式温度探头|无线温度传感器NB-IoT|LoRa温度采集器|蓝牙温度传感器BLE-TMP|无线无源温度传感器|光纤温度传感器|光栅测温探头|半导体测温AD590|ANALOG DEVICES TMP传感器|水温传感器|油温传感器|轴承温度传感器|电机定子测温PT100|电机轴承热电偶|变压器绕组测温光纤|开关柜无源测温|电池模组NTC阵列|锂电池温度探头|动力电池光纤测温|充电桩温度传感器|储能柜测温模组|冷链温度记录仪探头|冷链无线温度传感器|粮仓测温电缆|多点测温电缆|光纤光栅阵列测温|分布式光纤测温DTS|接触式光纤测温|荧光光纤测温|蓝宝石光纤测温|超声波温度传感器|声学测温探头|微波测温传感器|毫米波测温模块|人体测温探头|额温枪红外探头|耳温枪传感器|地暖分水器温度传感器|锅炉管壁测温|烟气温度传感器|热风炉热电偶|热处理炉温探头|淬火介质温度传感器|冷却水温度变送器|土壤温度NTC|水箱温度NTC|地暖温度探头|空调管温探头|冰箱温度传感器|烤箱高温NTC|炉温跟踪传感器`,
	"thermocouple":        `MAX31855|MAX31856|MAX6675|MAX31850|MAX31865|MAX6674|AD8495|AD8496|AD8497|AD595|AD594|AD592|AD590|WZP-PT100|WZPK-PT100|PT100|PT1000|Cu50|K型WRN-01|E型WRN-02|J型WRN-03|T型WRN-04|S型WRP-01|R型WRQ-01|B型WRR-01|K型热电偶|E型热电偶|J型热电偶|T型热电偶|S型热电偶|R型热电偶|B型热电偶|热电偶模块K-AD|SBWZ-PT100|一体化温度变送器4-20mA|防水PT100探头|贴片PT100|薄膜PT100|PT100转485模块|壁挂温度传感器RS485|管道温度探头|插入式温度变送器|贴片式温度变送器|高温型PT100|低温型PT100|铠装热电偶|压簧热电偶|端面热电偶|磁吸式温度探头|锅炉管壁测温|烟气温度传感器|热风炉热电偶|热处理炉温探头|淬火介质温度传感器|冷却水温度变送器|电机定子测温PT100|电机轴承热电偶|电池模组NTC阵列|锂电池温度探头|动力电池光纤测温|充电桩温度传感器|储能柜测温模组|冷链温度记录仪探头|粮仓测温电缆|多点测温电缆|光纤温度传感器|光栅测温探头`,
	"ntc":                 `NTC热敏电阻模块|NTC温度模块|NTC 10K|NTC 100K|NTC 3950|NTC 3435|NTC 10K 3950|NTC 100K 3950|MF52|MF52AT|MF52B|MF52D|MF58|MF72|10K热敏电阻模块|100K热敏电阻模块|KY-013|热敏电阻传感器模块|NTC测温模块|NTC热敏电阻|5K热敏电阻|50K热敏电阻|温度传感器模块NTC|B25-50热敏电阻|3950NTC贴片|3435NTC|4100NTC|ON NCTG热敏|防水NTC探头|空气探头NTC|土壤温度NTC|水箱温度NTC|地暖温度探头|空调管温探头|冰箱温度传感器|烤箱高温NTC|炉温跟踪传感器|5K NTC|10K NTC|100K NTC|MF53|MF51|MF57|NCP15|NCP18|NTCG|ERT-J1|CMFB103`,
	"ir_temp":             `MLX90614|MLX90615|MLX90621|MLX90640|MLX90641|AMG8833|AMG8834|TS118|MRT-511|DS1822|DS18B20P|DS2438|TCA9548|红外测温模块OTP-538U|OTP-538U|OTP-638|额温枪红外探头|耳温枪传感器|人体测温探头|红外热成像|热成像模块|热电堆传感器|点阵测温模块|非接触红外测温|红外温度传感器|MLX90614ESF|GY-906|AMG8833模块`,
	"weather":             `三杯式风速传感器|风速传感器三杯式|超声波风速风向仪|风向传感器风向标|光照+温湿度一体气象站|大气压+雨量+风速综合气象模块|雨量传感器RS-YL|RS-YL|翻斗式雨量计|光学雨量传感器|雨雪传感器|超声波蒸发传感器|太阳总辐射传感器|光合有效辐射PAR传感器|叶面光照传感器|日照时数传感器|大气压力变送器4-20mA|微压气压传感器|绝压传感器|差压气压传感器|海拔高度气压模块|登山高度计模块|无人机高度气压传感器|防水气压水深传感器|潜水深度气压模块|矿井气压监测传感器|隧道大气压力变送器|实验室高精度气压传感器|无尘车间温湿度压差一体变送器|洁净室露点温湿度传感器|烘干房高温湿度传感器|桑拿房耐高温湿度探头|粮仓温湿度+CO2多合一模组|风速计|风向标|风速风向传感器|气象站模块|农业气象站|雨量计|雨雪检测模块|总辐射表|PAR传感器|蒸发传感器|叶面湿度传感器|结露传感器HDS10|HDS01|露点传感器`,
	"gas_electrochem":     `ME3-CO|ME3-H2S|ME3-NH3|ME3-O3|ME3-NO|ME3-NO2|ME3-SO2|ME3-CL2|ME3-HCL|ME3-ETO|ME3-ET|ME3-COCL2|ZE03-CO|ZE03-H2S|ZE03-O2|ZE03-NH3|ZE03-O3|ZE04B|ZE06A|ZE08|ZE10|ZE25|ZPHS01|ZPH02|ZPH03|ZP07|ZP14|TGS2600|TGS2602|TGS2611|TGS2620|TGS822|TGS826|TGS827|TGS832|TGS842|TGS844|TGS880|TGS965|WSP2110|WSP2210|SGPC3|SGPC5|4R-PID|5R-PID|PID光离子传感器|KE-25|KE-50|KE-100|SK-25|SK-50|4OXV|4OX-V|7OXV|氧电池|氧含量变送器|测氧仪探头|电化学氧传感器|磷化氢PH3|硫化氢H2S模组|臭氧O3传感器|环氧乙烷ETO|氟化氢HF|氯化氢HCL|氰化氢HCN|甲醛CH2O|苯甲苯VOC|甲醇蒸汽传感器|丙酮蒸汽传感器|酒精蒸汽传感器|油烟传感器|光电烟雾传感器|离子式烟雾传感器|燃气泄漏报警器模组|矿井瓦斯传感器|沼气甲烷传感器|汽车尾气CO传感器|发动机空燃比氧传感器|汽车NOx氮氧传感器|养殖场硫化氢变送器|污水处理沼气传感器|化工车间四合一气体检测仪探头|锅炉房可燃气体探测器|锂电池可燃气体探测模组|充电桩气体传感器|实验室有毒气体传感器阵列|隧道空气CO+NO变送器|地下管廊多气体监测模组|氨气探头ZE03-NH3|二氧化硫SO2传感器|二氧化氮NO2传感器|氯气CL2传感器|氢气H2探头|一氧化碳传感器|氧气传感器|硫化氢传感器|氨气传感器|甲醛传感器|VOC传感器|TVOC传感器|空气质量传感器|可燃气体探测器|有毒气体探测器|气体检测模块|多合一气体模组`,
	"photoelectric":       `VS1838B|1838红外接收模块|38KHz红外接收头|IR333|940nm红外发射模块|5mm红外对管|漫反射红外FC-51|FC-51|对射红外FC-22|FC-22|槽型光耦EE-SX670|EE-SX670|EE-SX671|EE-SX672|EE-SX673|EE-SX674|EE-SX1320|EE-SX1330|EE-SY169|EE-SA105|微型槽型光耦|镜面反射光电E3F-R2NK|E3F-R2NK|漫反射E3F-DS10C4|E3F-DS10C4|对射光电E3F-5DN1|E3F-5DN1|光纤放大器E3X-ZD11|E3X-ZD11|光纤探头E32-D21|E32-D21|激光光电传感器E3F-LS10|E3F-LS10|激光测距光电|透明物体检测光电|透明瓶检测传感器|薄膜检测光电开关|光幕安全光栅E3F-04|E3F-04|安全光幕BWC40-04H|BWC40-04H|红外光幕传感器|红外扫描光幕|区域检测光电传感器|火焰传感器KY-026|KY-026|火焰检测红外探头|紫外火焰传感器|红外火焰探测器|明火检测模块|激光接收模块|激光发射模组|激光对射传感器|激光漫反射开关|激光色标传感器|激光透明度检测传感器|激光光斑检测传感器|光纤位移传感器|光纤微光检测探头|光纤液位传感器|槽型光耦|光电开关|红外对管|红外接收头|红外发射管|漫反射光电|对射光电|镜面反射光电|激光对射|光电传感器|光电感应开关|光纤传感器`,
	"proximity":           `LJ12A3-4-Z-BX|LJ12A3-4-Z-AX|LJ18A3-8-Z-BX|LJ18A3-8-Z-AX|LJC18A3-H-Z-BX|LJC18A3-B-Z-BX|E2E-X5ME1|E2E-X10ME1|E2E-X2ME1|E2E-X7D1-N|E2E-X14MD1|SN04-N|SN04-P|TL-W5MC1|TL-Q5MC1|TL-N10ME1|NPN接近开关|PNP接近开关|电感式接近开关|电容式接近开关|磁性接近开关|霍尔接近开关|干簧管|干簧管模块|磁性开关|CS1-U|D-A93|D-M9B|气缸磁性开关|接近传感器|金属感应开关|料位开关|电容料位计|接近开关模块|远距离接近开关|防水接近开关|耐高温接近开关|NAMUR接近开关|24V接近开关|5V接近开关`,
	"radar":               `LD2410|LD2410B|LD2410C|LD2420|LD1125H|HLK-LD1115H|HLK-LD2450|HLK-LD2410|LD1115H|RCWL-0516|RCWL-9196|HB100|SRC04|IVS-362|MR24HPC1|24GHz毫米波|77GHz毫米波|毫米波测距雷达|毫米波雷达模块|人体存在雷达|呼吸心跳雷达|跌倒检测雷达|微波感应模块|多普勒雷达|微波雷达|汽车雷达|车载毫米波雷达|液位雷达|物位雷达|测距雷达|生命体征雷达|静止人体存在传感器|24G人体感应雷达|雷达感应模块`,
	"camera":              `OV7670|OV7725|OV2640|OV5640|OV5642|OV9650|GC2145|GC0308|SC030IOT|ESP32-CAM|ESP-EYE|K210|OpenMV|OpenMV4|HuskyLens|树莓派摄像头|摄像头模块|USB摄像头|热成像摄像头|红外摄像头|深度摄像头|双目摄像头|ToF相机|人脸识别模组|二维码识别模组|条码扫描模块|图像识别模块|视觉模块|AI摄像头|CMOS摄像头|广角摄像头|夜视摄像头|门禁摄像头|车牌识别摄像头|摄像头|OV2640模块|OV5640模块|GC0308摄像头`,
	"encoder":             `EC11|EC12|EC16|EC05|旋转编码器|增量式编码器|绝对值编码器|光电编码器|霍尔编码器|磁编码器|AS5600|AS5047P|AS5048A|AS5048B|MT6701|MT6816|TLE5012B|AMT102|AMT103|E6B2|E6A2|ARD-A|ARD-B|拉线编码器|直线编码器|位移传感器|直线位移传感器|LVDT|电阻位移传感器|磁致伸缩位移传感器|电涡流位移传感器|激光位移传感器|角度传感器|倾角传感器|倾斜传感器|限位开关|行程开关|磁簧开关|阀门位置传感器|闸门位置传感器|风门位置传感器|电位器位移传感器|卷帘编码器|电机编码器|主轴编码器|输送带编码器|电梯编码器|光栅尺|球栅尺|容栅尺|数显位移|电子尺|拉绳编码器|旋转电位器|角位移传感器|霍尔角度传感器|线性编码器|脉冲编码器`,
	"pressure_industrial": `压力传感器|压力变送器|液压传感器|气压传感器|水压传感器|油压传感器|真空压力传感器|差压传感器|风压传感器|炉膛压力传感器|高压压力传感器|机械压力开关|电接点压力表|浮球开关|浮球液位开关|投入式液位变送器|投入式液位计|电容式液位传感器|电容液位计|超声波液位计|雷达液位计|磁翻板液位计|磁致伸缩液位计|玻璃管液位计|静压液位计|差压液位计|液位变送器|水位变送器|油位传感器|机油压力传感器|刹车油压传感器|进气歧管压力传感器|轮胎气压传感器|气动压力传感器|液压压力变送器|不锈钢压力变送器|腐蚀性液体液位变送器|酸碱液位变送器|脉冲水表|水表模块|智能水表|远传水表|热量表|热量表模块|超声波热量表|气体流量传感器|空气流量传感器|气体质量流量计|热式气体流量计|涡街流量计|涡轮流量计|电磁流量计|超声波流量计|差压流量计|转子流量计|浮子流量计|齿轮流量计|椭圆齿轮流量计|腰轮流量计|靶式流量计|科氏力质量流量计|明渠流量计|流速传感器|水流传感器|风速流量计|燃气表|天然气流量计|氧气流量计|氮气流量计|压缩空气流量计`,
	"biomed":              `MAX30102|MAX30105|MAX30100|MAX86150|MAX30101|AD8232|AD8233|PulseSensor|脉搏传感器|心率传感器|血氧传感器|血氧模块|心电传感器|ECG模块|EMG肌电传感器|肌电模块|呼吸传感器|呼吸检测模块|呼吸率传感器|体温传感器|无创血糖模块|PPG传感器|脉搏波传感器|指夹式血氧|指夹式心率|血压模块|血压袖带|血压传感器|电子血压计模块|压电薄膜传感器|压电传感器|薄膜压力传感器|FSR402|FSR406|FSR400|FSR408|RFP-602|压电陶瓷片|人体存在传感器|雷达呼吸传感器|跌倒检测传感器|皮肤温度传感器|皮温传感器|无创血糖传感器|血氧心率一体模块|MAX30102模块|心率血氧模块`,
	"power_i2c":           `INA219|INA226|INA228|INA230|INA237|INA238|INA260|INA301|INA3221|INA180|INA181|INA190|INA199|INA240|ACS712|ACS758|ACS770|ACS724|ACS725|ACS730|ACS722|ACS723|ACS711|ACS710|ACS704|CC690|CC692|CC6920|CC6900|CH701|CH701W|TMCS1100|TMCS1101|MLX91220|MLX91210|霍尔电流传感器|电流检测模块|电压检测模块|电量计模块|MAX17043|MAX17048|MAX17055|LC709203F|BQ34Z100|BQ25895|IP5306|IP2312|TP4056|电源管理模块|直流电压电流表|INA219模块|INA226模块|功率计模块|库仑计|电池电量计`,
	"power_adc":           `ACS712-05A|ACS712-20A|ACS712-30A|ACS712ELCTR-05A|ACS712ELCTR-20A|ACS712ELCTR-30A|ACS758-50A|ACS758-100A|ACS770-100A|ACS724-10A|ACS725-20A|CC690-10A|CC690-20A|CC692-20A|ZMPT101B|ZMPT103|ZMPT107|SCT-013|SCT-013-000|SCT-013-030|SCT-013-050|PZEM-004T|PZEM-016|PZEM-017|PZEM-003|HLW8012|HLW8032|BL0937|CSE7766|CS5463|RN8209|ATT7053|ADE7758|ADE7880|ADE7953|分流器|毫欧采样电阻|电流互感器|电压互感器|三相电流互感器|电能计量模块|电表模块|UART电表|Modbus电表|导轨电表|单相电表|三相电表|交流电压传感器|交流电流传感器|直流电压传感器|直流电流传感器|漏电流传感器|绝缘检测模块|电池内阻检测|直流电能表|充电桩电流检测|电机电流检测|电流探头|霍尔电流变送器|电压变送器|电流变送器|功率变送器|电能变送器`,
	"hall":                `A3144|44E|OH137|OH3144|OH49E|SS49E|SS495A|SS496A|DRV5053|DRV5055|A1302|A1304|A1321|A1324|A1325|TLE493D|TLE493D-W2B6|WCS1800|WCS2700|WCS2800|霍尔开关|线性霍尔|开关霍尔|双极锁存霍尔|霍尔传感器|霍尔测速传感器|霍尔转速传感器|霍尔齿轮传感器|霍尔磁感应模块|霍尔速度传感器|霍尔位置传感器|霍尔接近开关|霍尔脉冲传感器|霍尔转向传感器|KY-003|KY-024|KY-035|AH3144|US1881|MLX92211|MLX92231|MT1101|磁场传感器|磁力计|磁感应传感器|地磁传感器|磁簧开关|干簧管传感器`,
	"weight":              `HX711|HX710B|HX710A|HX712|CS1237|ADS1232|ADS1230|NAU7802|MAX11200|称重传感器|拉力传感器|压力传感器|扭矩传感器|测力传感器|张力传感器|电子秤模块|称重模块|人体秤模块|地磅传感器|悬臂梁称重传感器|平行梁称重传感器|S型称重传感器|柱式称重传感器|轮辐式称重传感器|5kg称重传感器|10kg称重传感器|20kg称重传感器|50kg称重传感器|100kg称重传感器|200kg称重传感器|FSR压力传感器|薄膜压力传感器|压电薄膜传感器|压电陶瓷片|压电传感器|HX711模块|称重放大器|应变片|电阻应变片|压力变送器模块|机械压力传感器|柔性压力传感器|压力阵列传感器|触觉传感器|鞋垫压力传感器|座椅压力传感器|握力传感器|按键压力传感器`,
}

var extraComponentFamilies = []ComponentSpec{
	{ID: "temp_digital", Group: "传感器", Name: "数字温度 / 温湿度传感器（I2C / 单总线 / SPI）", Interface: "I2C / 单总线 / SPI",
		Models:  "SHT30|SHT31|SHT35|SHT40|SHT45|SHT20|SHT21|SHT25|SHT71|SHT75|SHT85|SHT90|AM2302|AM2315|AM2320|AM2321|DHT22|DHT12|HTU21D|HTU31D|BME280|BMP280|BMP390|BME680|BME688|TMP36|TMP37|TMP38|MCP9700|MCP9701|MCP9808|MCP9844|TSL2561|SI7021|SI7006|HDC1080|HDC2080|AHT10|AHT15|AHT20|AHT25|AHT30|AHT35|SHTC3|SHTC1|LTR-390UV|MAX31725|MAX31750|TSYS01|TMP102|TMP75|TMP32|AT30TS75|STM32内置TMP传感器|SMBus TMP05|TMP05|HIH4000|HIH5030|HIH6130|HIH7000|HIH9000|HS1101|HS230|HS3003|CHTS01|CHTS02|WHT03|WHT04|WHT05|HDC2010|HDC3020|TMP112|TMP117|TMP006|TMP007|TMP100|TMP101|TMP175|TMP275|LM75|LM75A|LM75B|LM95071|MCP9800|MCP9801|MCP9802|MCP9803|DS1621|DS1624|DS1631|DS1721|DS1775|DS7505|ADT7410|ADT7420|TMP411|MAX6639|MAX6642|MAX6654|MAX1617|MAX31875|LM73|STLM75|CAT34TS02|TSE2002",
		Summary: "I2C / 单总线 / SPI 数字温度、温湿度、高精度测温 IC：初始化、温度/湿度/体感温度读取、阈值设置、校准与低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "temp_industrial", Group: "传感器", Name: "工业温度变送器 / 热电偶 / RTD / 无线测温", Interface: "ADC / SPI / RS485 / 4-20mA / 无线",
		Models:  "MAX31855|MAX31856|MAX6675|MAX31850|MAX31865|AD8495|AD8496|AD8497|AD595|AD594|AD592|AD590|WZP-PT100|WZPK-PT100|PT100|PT1000|Cu50|K型WRN-01|E型WRN-02|J型WRN-03|T型WRN-04|S型WRP-01|R型WRQ-01|B型WRR-01|K型热电偶|E型热电偶|J型热电偶|T型热电偶|S型热电偶|R型热电偶|B型热电偶|热电偶模块K-AD|SBWZ-PT100|一体化温度变送器4-20mA|防水PT100探头|贴片PT100|薄膜PT100|PT100转485模块|壁挂温度传感器RS485|管道温度探头|插入式温度变送器|贴片式温度变送器|高温型PT100|低温型PT100|铠装热电偶|压簧热电偶|端面热电偶|磁吸式温度探头|无线温度传感器NB-IoT|LoRa温度采集器|蓝牙温度传感器BLE-TMP|无线无源温度传感器|光纤温度传感器|光栅测温探头|半导体测温AD590|ANALOG DEVICES TMP传感器|水温传感器|油温传感器|轴承温度传感器|电机定子测温PT100|电机轴承热电偶|变压器绕组测温光纤|开关柜无源测温|电池模组NTC阵列|锂电池温度探头|动力电池光纤测温|充电桩温度传感器|储能柜测温模组|冷链温度记录仪探头|冷链无线温度传感器|粮仓测温电缆|多点测温电缆|光纤光栅阵列测温|分布式光纤测温DTS|接触式光纤测温|荧光光纤测温|蓝宝石光纤测温|超声波温度传感器|声学测温探头|微波测温传感器|毫米波测温模块|人体测温探头|额温枪红外探头|耳温枪传感器|地暖分水器温度传感器|锅炉管壁测温|烟气温度传感器|热风炉热电偶|热处理炉温探头|淬火介质温度传感器|冷却水温度变送器|土壤温度NTC|水箱温度NTC|地暖温度探头|空调管温探头|冰箱温度传感器|烤箱高温NTC|炉温跟踪传感器",
		Summary: "工业热电偶/PT100/PT1000/Cu50 与 4-20mA/RS485/无线温度变送器：初始化、温度与原始值读取、校准、阈值报警、低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "gas_electrochem", Group: "传感器", Name: "电化学 / 催化 / 半导体气体传感器模组", Interface: "ADC / UART / I2C",
		Models:  "ME3-CO|ME3-H2S|ME3-NH3|ME3-O3|ME3-NO|ME3-NO2|ME3-SO2|ME3-CL2|ME3-HCL|ME3-ETO|ME3-ET|ME3-COCL2|ZE03-CO|ZE03-H2S|ZE03-O2|ZE03-NH3|ZE03-O3|ZE04B|ZE06A|ZE08|ZE10|ZE25|ZPHS01|ZPH02|ZPH03|ZP07|ZP14|TGS2600|TGS2602|TGS2611|TGS2620|TGS822|TGS826|TGS827|TGS832|TGS842|TGS844|TGS880|TGS965|WSP2110|WSP2210|SGPC3|SGPC5|4R-PID|5R-PID|PID光离子传感器|KE-25|KE-50|KE-100|SK-25|SK-50|4OXV|4OX-V|7OXV|氧电池|氧含量变送器|测氧仪探头|电化学氧传感器|磷化氢PH3|硫化氢H2S模组|臭氧O3传感器|环氧乙烷ETO|氟化氢HF|氯化氢HCL|氰化氢HCN|甲醛CH2O|苯甲苯VOC|甲醇蒸汽传感器|丙酮蒸汽传感器|酒精蒸汽传感器|油烟传感器|光电烟雾传感器|离子式烟雾传感器|燃气泄漏报警器模组|矿井瓦斯传感器|沼气甲烷传感器|汽车尾气CO传感器|发动机空燃比氧传感器|汽车NOx氮氧传感器|养殖场硫化氢变送器|污水处理沼气传感器|化工车间四合一气体检测仪探头|锅炉房可燃气体探测器|锂电池可燃气体探测模组|充电桩气体传感器|实验室有毒气体传感器阵列|隧道空气CO+NO变送器|地下管廊多气体监测模组|氨气探头ZE03-NH3|二氧化硫SO2传感器|二氧化氮NO2传感器|氯气CL2传感器|氢气H2探头|一氧化碳传感器|氧气传感器|硫化氢传感器|氨气传感器|甲醛传感器|VOC传感器|TVOC传感器|空气质量传感器|可燃气体探测器|有毒气体探测器|气体检测模块|多合一气体模组|MH-Z19B|MH-Z19C|MH-Z19D|MH-Z19E|MH-Z19S|MH-Z14|MH-Z14A|MH-Z14B|MH-Z16|MH-Z9041A|MH-411D|AN-100|AN-200|SenseAir S8|SenseAir S11|S8|S11|T6612|T6703|K30|K33|SGP30|SGP40|SGP41|SGP50|SGP60|CCS811|CCS805|SGC3|SCD30|SCD40|SCD41|ENS160",
		Summary: "电化学/催化/半导体/红外气体传感器：初始化、浓度/电压/原始值/报警读取、校准与阈值设置、低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "weather", Group: "传感器", Name: "气象 / 风速风向 / 雨量 / 辐射 / 紫外线传感器", Interface: "ADC / I2C / RS485 / 脉冲 / UART",
		Models:  "三杯式风速传感器|风速传感器三杯式|超声波风速风向仪|风向传感器风向标|光照+温湿度一体气象站|大气压+雨量+风速综合气象模块|雨量传感器RS-YL|RS-YL|翻斗式雨量计|光学雨量传感器|雨雪传感器|超声波蒸发传感器|太阳总辐射传感器|光合有效辐射PAR传感器|叶面光照传感器|日照时数传感器|大气压力变送器4-20mA|微压气压传感器|绝压传感器|差压气压传感器|海拔高度气压模块|登山高度计模块|无人机高度气压传感器|防水气压水深传感器|潜水深度气压模块|矿井气压监测传感器|隧道大气压力变送器|实验室高精度气压传感器|无尘车间温湿度压差一体变送器|洁净室露点温湿度传感器|烘干房高温湿度传感器|桑拿房耐高温湿度探头|粮仓温湿度+CO2多合一模组|风速计|风向标|风速风向传感器|气象站模块|农业气象站|雨量计|雨雪检测模块|总辐射表|PAR传感器|蒸发传感器|叶面湿度传感器|结露传感器HDS10|HDS01|露点传感器|GUVA-S12SD|GUVA-C32SM|LTR390UV|VEML6075|VEML6070",
		Summary: "气象站/风速风向/雨量/雨雪/蒸发/总辐射/PAR/紫外线等气象传感器：初始化、风速/风向/雨量/辐射/温度/湿度/气压读取、校准阈值、低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "photoelectric", Group: "传感器", Name: "光电开关 / 光电传感器 / 光幕 / 激光对射", Interface: "GPIO / NPN / PNP / 模拟",
		Models:  "VS1838B|1838红外接收模块|38KHz红外接收头|IR333|940nm红外发射模块|5mm红外对管|漫反射红外FC-51|FC-51|对射红外FC-22|FC-22|槽型光耦EE-SX670|EE-SX670|EE-SX671|EE-SX672|EE-SX673|EE-SX674|EE-SX1320|EE-SX1330|EE-SY169|EE-SA105|微型槽型光耦|镜面反射光电E3F-R2NK|E3F-R2NK|漫反射E3F-DS10C4|E3F-DS10C4|对射光电E3F-5DN1|E3F-5DN1|光纤放大器E3X-ZD11|E3X-ZD11|光纤探头E32-D21|E32-D21|激光光电传感器E3F-LS10|E3F-LS10|激光测距光电|透明物体检测光电|透明瓶检测传感器|薄膜检测光电开关|光幕安全光栅E3F-04|E3F-04|安全光幕BWC40-04H|BWC40-04H|红外光幕传感器|红外扫描光幕|区域检测光电传感器|火焰传感器KY-026|KY-026|火焰检测红外探头|紫外火焰传感器|红外火焰探测器|明火检测模块|激光接收模块|激光发射模组|激光对射传感器|激光漫反射开关|激光色标传感器|激光透明度检测传感器|激光光斑检测传感器|光纤位移传感器|光纤微光检测探头|光纤液位传感器|槽型光耦|光电开关|红外对管|红外接收头|红外发射管|漫反射光电|对射光电|镜面反射光电|激光对射|光电传感器|光电感应开关|光纤传感器",
		Summary: "红外接收/发射、槽型光耦、光电开关、光幕、激光对射、光纤传感器：初始化、状态/计数/原始值读取、阈值校准、低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "proximity", Group: "传感器", Name: "接近开关 / 电感式 / 电容式 / 磁性 / 限位开关", Interface: "GPIO / NPN / PNP / 模拟",
		Models:  "LJ12A3-4-Z-BX|LJ12A3-4-Z-AX|LJ18A3-8-Z-BX|LJ18A3-8-Z-AX|LJC18A3-H-Z-BX|LJC18A3-B-Z-BX|E2E-X5ME1|E2E-X10ME1|E2E-X2ME1|E2E-X7D1-N|E2E-X14MD1|SN04-N|SN04-P|TL-W5MC1|TL-Q5MC1|TL-N10ME1|NPN接近开关|PNP接近开关|电感式接近开关|电容式接近开关|磁性接近开关|霍尔接近开关|干簧管|干簧管模块|磁性开关|CS1-U|D-A93|D-M9B|气缸磁性开关|接近传感器|金属感应开关|料位开关|电容料位计|接近开关模块|远距离接近开关|防水接近开关|耐高温接近开关|NAMUR接近开关|24V接近开关|5V接近开关",
		Summary: "电感/电容/磁性/霍尔接近开关与限位开关：初始化、状态/距离/原始值读取、阈值设置、校准、低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "radar", Group: "传感器", Name: "毫米波雷达 / 微波雷达 / 人体存在雷达", Interface: "UART / GPIO / I2C",
		Models:  "LD2410|LD2410B|LD2410C|LD2420|LD1125H|HLK-LD1115H|HLK-LD2450|HLK-LD2410|LD1115H|RCWL-0516|RCWL-9196|HB100|SRC04|IVS-362|MR24HPC1|24GHz毫米波|77GHz毫米波|毫米波测距雷达|毫米波雷达模块|人体存在雷达|呼吸心跳雷达|跌倒检测雷达|微波感应模块|多普勒雷达|微波雷达|汽车雷达|车载毫米波雷达|液位雷达|物位雷达|测距雷达|生命体征雷达|静止人体存在传感器|24G人体感应雷达|雷达感应模块",
		Summary: "24G/77G 毫米波与微波多普勒雷达：初始化、人体存在/运动/距离/呼吸/原始值读取、灵敏度阈值、低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "camera", Group: "传感器", Name: "摄像头 / 图像识别 / 视觉模块", Interface: "DCMI / SPI / UART / I2C",
		Models:  "OV7670|OV7725|OV2640|OV5640|OV5642|OV9650|GC2145|GC0308|SC030IOT|ESP32-CAM|ESP-EYE|K210|OpenMV|OpenMV4|HuskyLens|树莓派摄像头|摄像头模块|USB摄像头|热成像摄像头|红外摄像头|深度摄像头|双目摄像头|ToF相机|人脸识别模组|二维码识别模组|条码扫描模块|图像识别模块|视觉模块|AI摄像头|CMOS摄像头|广角摄像头|夜视摄像头|门禁摄像头|车牌识别摄像头|摄像头|OV2640模块|OV5640模块|GC0308摄像头",
		Summary: "OV 系列摄像头、OpenMV/HuskyLens/K210/ESP32-CAM 等视觉模块：初始化、图像/识别结果/宽高/原始值读取、曝光增益设置、低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "encoder", Group: "传感器", Name: "编码器 / 位移 / 角度 / 行程 / 限位开关", Interface: "GPIO / AB相 / SPI / I2C / SSI",
		Models:  "EC11|EC12|EC16|EC05|旋转编码器|增量式编码器|绝对值编码器|光电编码器|霍尔编码器|磁编码器|AS5600|AS5047P|AS5048A|AS5048B|MT6701|MT6816|TLE5012B|AMT102|AMT103|E6B2|E6A2|ARD-A|ARD-B|拉线编码器|直线编码器|位移传感器|直线位移传感器|LVDT|电阻位移传感器|磁致伸缩位移传感器|电涡流位移传感器|激光位移传感器|角度传感器|倾角传感器|倾斜传感器|限位开关|行程开关|磁簧开关|阀门位置传感器|闸门位置传感器|风门位置传感器|电位器位移传感器|卷帘编码器|电机编码器|主轴编码器|输送带编码器|电梯编码器|光栅尺|球栅尺|容栅尺|数显位移|电子尺|拉绳编码器|旋转电位器|角位移传感器|霍尔角度传感器|线性编码器|脉冲编码器",
		Summary: "旋转/直线编码器、磁编码器、位移/角度/行程/限位开关：初始化、计数/方向/角度/距离/位置读取、清零与零位校准、低功耗", CanInit: true, CanRead: true, CanWrite: true},
	{ID: "pressure_industrial", Group: "传感器", Name: "压力 / 液位 / 流量变送器", Interface: "ADC / RS485 / 4-20mA / 脉冲",
		Models:  "压力传感器|压力变送器|液压传感器|气压传感器|水压传感器|油压传感器|真空压力传感器|差压传感器|风压传感器|炉膛压力传感器|高压压力传感器|机械压力开关|电接点压力表|浮球开关|浮球液位开关|投入式液位变送器|投入式液位计|电容式液位传感器|电容液位计|超声波液位计|雷达液位计|磁翻板液位计|磁致伸缩液位计|玻璃管液位计|静压液位计|差压液位计|液位变送器|水位变送器|油位传感器|机油压力传感器|刹车油压传感器|进气歧管压力传感器|轮胎气压传感器|气动压力传感器|液压压力变送器|不锈钢压力变送器|腐蚀性液体液位变送器|酸碱液位变送器|脉冲水表|水表模块|智能水表|远传水表|热量表|热量表模块|超声波热量表|气体流量传感器|空气流量传感器|气体质量流量计|热式气体流量计|涡街流量计|涡轮流量计|电磁流量计|超声波流量计|差压流量计|转子流量计|浮子流量计|齿轮流量计|椭圆齿轮流量计|腰轮流量计|靶式流量计|科氏力质量流量计|明渠流量计|流速传感器|水流传感器|风速流量计|燃气表|天然气流量计|氧气流量计|氮气流量计|压缩空气流量计",
		Summary: "工业压力/液压/气压/差压变送器、浮球/投入式/超声波/雷达液位计、水表热量表与各类液体气体流量计：初始化、压力/液位/流量/累计值读取、校准阈值、低功耗", CanInit: true, CanRead: true, CanWrite: true},
}

var componentDriverAlias = map[string]string{
	"temp_digital":        "th_i2c",
	"temp_industrial":     "thermocouple",
	"gas_electrochem":     "mq_gas",
	"weather":             "env_pressure",
	"photoelectric":       "ir",
	"proximity":           "ir_obstacle",
	"radar":               "pir",
	"camera":              "biomed",
	"encoder":             "input_hid",
	"pressure_industrial": "liquid_level",
	"air_quality":         "mq_gas",
	"fan":                 "motor",
	"pump":                "motor",
	"humidifier":          "motor",
}

func splitExtraModels(raw string) []string {
	parts := strings.Split(raw, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func extendComponentCatalog(out []ComponentSpec) []ComponentSpec {
	index := map[string]int{}
	for i := range out {
		index[out[i].ID] = i
	}
	applyModels := func() {
		for _, modelSet := range []map[string]string{extraComponentModels, extraComponentModels2} {
			for id, raw := range modelSet {
				i, ok := index[id]
				if !ok {
					continue
				}
				existing := map[string]bool{}
				for _, m := range componentModelList(out[i]) {
					existing[strings.ToLower(m)] = true
				}
				add := []string{}
				for _, m := range splitExtraModels(raw) {
					if m == "" || existing[strings.ToLower(m)] {
						continue
					}
					existing[strings.ToLower(m)] = true
					add = append(add, m)
				}
				if len(add) > 0 {
					if strings.TrimSpace(out[i].Models) == "" {
						out[i].Models = strings.Join(add, " / ")
					} else {
						out[i].Models += " / " + strings.Join(add, " / ")
					}
				}
			}
		}
	}
	applyModels()
	for _, f := range extraComponentFamilies {
		if _, dup := index[f.ID]; dup {
			continue
		}
		f.Models = strings.Join(splitExtraModels(f.Models), " / ")
		f.CanInit = true
		f.DefaultPin = "PA0"
		f.DefaultAddr = "-"
		switch {
		case strings.Contains(f.Interface, "I2C"):
			f.DefaultBus = "I2C1"
			f.DefaultAddr = "0x3C"
		case strings.Contains(f.Interface, "SPI"):
			f.DefaultBus = "SPI1"
		case strings.Contains(f.Interface, "UART"):
			f.DefaultBus = "USART2"
		case strings.Contains(f.Interface, "ADC"):
			f.DefaultBus = "ADC1"
		default:
			f.DefaultBus = "GPIO"
		}
		f.ReadChannels = "temperature / humidity / pressure / voltage / raw / value / state / distance"
		f.WriteChannels = "threshold / calibrate / reset / gain / mode"
		out = append(out, f)
		index[f.ID] = len(out) - 1
	}
	// “芯片上板”直焊裸片族：保留显式默认总线/引脚/地址与装配提示，
	// 不再套用上面按接口字符串粗略推断的默认值。
	for _, f := range boardComponentFamilies() {
		if _, dup := index[f.ID]; dup {
			continue
		}
		f.Models = strings.Join(splitExtraModels(f.Models), " / ")
		f.CanInit = true
		if f.DefaultBus == "" || f.DefaultPin == "" || f.DefaultPin2 == "" || f.DefaultAddr == "" {
			bus, pin, pin2, addr := componentDefaultInterface(f)
			if f.DefaultBus == "" {
				f.DefaultBus = bus
			}
			if f.DefaultPin == "" {
				f.DefaultPin = pin
			}
			if f.DefaultPin2 == "" {
				f.DefaultPin2 = pin2
			}
			if f.DefaultAddr == "" {
				f.DefaultAddr = addr
			}
		}
		if f.DefaultAddr == "" {
			f.DefaultAddr = "-"
		}
		if f.ReadChannels == "" {
			f.ReadChannels = "value / raw / temperature / humidity / pressure / voltage / state"
		}
		if f.WriteChannels == "" {
			f.WriteChannels = "threshold / calibrate / mode / reset"
		}
		out = append(out, f)
		index[f.ID] = len(out) - 1
	}
	// 新家族追加后，再把 extra2 中同名的型号补进这些家族。
	applyModels()
	return out
}
