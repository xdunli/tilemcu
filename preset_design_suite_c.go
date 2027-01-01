//go:build !js

package main

// buildDesignBusSafety 基于STM32的客运大巴安全预警系统设计。
func buildDesignBusSafety() *Project {
	d := newDesignSuiteBuilder("design-bus-safety",
		"客运大巴安全预警：MQ-3 酒驾检测(PA0)、MQ-2 烟雾(PA4)、火焰传感器(PA1)、DS18B20 机舱温度(PA11)、MPU6050 碰撞/急刹检测(I2C1 0x68)、OLED、蜂鸣器(PB12)、断油/断电继电器(PB13)、LED 警示灯(PB14)、ESP-01S WiFi(USART3) 上报。")
	d.adc("MQ-3 酒精传感器 (PA0)", "mq_gas", "alc1", "MQ-3", "PA0")
	d.adc("MQ-2 烟雾传感器 (PA4)", "mq_gas", "smoke1", "MQ-2", "PA4")
	d.adc("火焰传感器 (PA1)", "flame", "flame1", "火焰传感器", "PA1")
	d.gpio("DS18B20 机舱温度 (PA11)", "ds18b20", "ds1", "DS18B20", "PA11")
	d.i2c("MPU6050 碰撞检测 (0x68)", "imu", "imu1", "MPU6050", "0x68")
	d.gpio("蜂鸣器 (PB12)", "buzzer", "buz1", "有源蜂鸣器", "PB12")
	d.gpio("断油/断电继电器 (PB13)", "relay", "cut1", "安全继电器", "PB13")
	d.gpio("LED 警示灯 (PB14)", "led", "led1", "单色 LED", "PB14")
	d.oled()
	d.wifi("USART3", "PB10", "PB11", "BusSafety", "12345678", "192.168.1.100", "8080")
	d.debugUART()
	d.varInt("alarm", "0", "安全告警")
	d.varInt("alarm_code", "0", "告警码 1酒驾 2火情 3碰撞")
	f := d.startLoop()
	f.read("mq_gas", "alc1", "MQ-3", "ppm", "alc_ppm")
	f.read("mq_gas", "smoke1", "MQ-2", "ppm", "smoke_ppm")
	f.read("flame", "flame1", "火焰传感器", "level", "flame_level")
	f.read("ds18b20", "ds1", "DS18B20", "temperature_x10", "temp_x10")
	f.read("ds18b20", "ds1", "DS18B20", "temperature", "temp_c")
	f.read("imu", "imu1", "MPU6050", "accel_x", "ax")
	f.read("imu", "imu1", "MPU6050", "accel_y", "ay")
	f.ifDo("alc_ppm > 300", "酒驾检测：酒精超限", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.set("alarm_code", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "酒驾蜂鸣报警")
		b.write("relay", "cut1", "安全继电器", "state", "1", "断油断电保护")
		b.write("led", "led1", "单色 LED", "state", "1", "警示灯亮")
		b.tcpSend("USART3", "BUS_DRUNK_ALERT")
	}, nil)
	f.ifDo("smoke_ppm > 1200 || flame_level > 0 || temp_x10 > 600", "火情检测：烟雾/明火/高温", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.set("alarm_code", "2")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "火情蜂鸣报警")
		b.write("relay", "cut1", "安全继电器", "state", "1", "切断电源")
		b.write("led", "led1", "单色 LED", "state", "1", "警示灯亮")
		b.tcpSend("USART3", "BUS_FIRE_ALERT")
	}, nil)
	f.ifDo("ax > 20000 || ax < -20000 || ay > 20000 || ay < -20000", "碰撞/急刹检测", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.set("alarm_code", "3")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "碰撞蜂鸣报警")
		b.write("relay", "cut1", "安全继电器", "state", "1", "断油保护")
		b.write("led", "led1", "单色 LED", "state", "1", "双闪警示灯")
		b.tcpSend("USART3", "BUS_CRASH_ALERT")
	}, nil)
	f.ifDo("alc_ppm <= 300 && smoke_ppm <= 1200 && flame_level == 0 && temp_x10 <= 600 && ax <= 20000 && ax >= -20000 && ay <= 20000 && ay >= -20000", "全部正常：解除告警", func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.set("alarm_code", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
		b.write("relay", "cut1", "安全继电器", "state", "0", "恢复供电")
		b.write("led", "led1", "单色 LED", "state", "0", "关闭警示灯")
	}, nil)
	f.oled(1, "客运大巴安全预警", "")
	f.oled(2, "ALC:%d SMOKE:%d", "alc_ppm, smoke_ppm")
	f.oled(3, "T:%d FLAME:%d", "temp_c, flame_level")
	f.oled(4, "CODE:%d ALM:%d", "alarm_code, alarm")
	f.log("BUS ALC=%d SMOKE=%d FLAME=%d T=%d AX=%d AY=%d CODE=%d ALM=%d\r\n", "alc_ppm, smoke_ppm, flame_level, temp_c, ax, ay, alarm_code, alarm")
	f.delay("500")
	return d.finish()
}

// buildDesignHomeHealthWiFi 基于STM32与WiFi的家庭健康监控系统设计。
func buildDesignHomeHealthWiFi() *Project {
	d := newDesignSuiteBuilder("design-home-health-wifi",
		"家庭健康监控 WiFi 版：SHT30 室温湿度(I2C1 0x44)、MAX30102 心率血氧(I2C1 0x57)、MQ-135 空气(PA0)、MQ-2 燃气(PA1)、HC-SR501 人体检测(PB12)、OLED、蜂鸣器(PB13)、LED(PB14)、排风继电器(PB9)、ESP-01S WiFi(USART3) 上报家人手机。")
	d.i2c("SHT30 温湿度 (0x44)", "th_i2c", "sht1", "SHT30", "0x44")
	d.i2c("MAX30102 心率血氧 (0x57)", "biomed", "bio1", "MAX30102", "0x57")
	d.adc("MQ-135 空气 (PA0)", "air_quality", "air1", "MQ-135", "PA0")
	d.adc("MQ-2 燃气 (PA1)", "mq_gas", "gas1", "MQ-2", "PA1")
	d.gpio("HC-SR501 人体检测 (PB12)", "pir", "pir1", "HC-SR501", "PB12")
	d.gpio("蜂鸣器 (PB13)", "buzzer", "buz1", "有源蜂鸣器", "PB13")
	d.gpio("状态 LED (PB14)", "led", "led1", "单色 LED", "PB14")
	d.gpio("排风继电器 (PB9)", "relay", "fan1", "排风扇继电器", "PB9")
	d.oled()
	d.wifi("USART3", "PB10", "PB11", "HomeHealth", "12345678", "192.168.1.100", "8080")
	d.debugUART()
	d.varInt("alarm", "0", "告警 0正常 1环境 2健康")
	f := d.startLoop()
	f.read("th_i2c", "sht1", "SHT30", "temperature", "temp_c")
	f.read("th_i2c", "sht1", "SHT30", "humidity", "humi")
	f.read("biomed", "bio1", "MAX30102", "heart_rate", "hr")
	f.read("biomed", "bio1", "MAX30102", "spo2", "spo2")
	f.read("air_quality", "air1", "MQ-135", "ppm", "air_ppm")
	f.read("mq_gas", "gas1", "MQ-2", "ppm", "gas_ppm")
	f.read("pir", "pir1", "HC-SR501", "state", "person")
	f.ifDo("gas_ppm > 1200 || air_ppm > 1000", "燃气/空气超标：排风并远程报警", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "环境超标蜂鸣")
		b.write("led", "led1", "单色 LED", "state", "1", "环境告警灯")
		b.write("relay", "fan1", "排风扇", "state", "1", "开启排风")
		b.tcpSend("USART3", "HOME_ENV_ALERT")
	}, func(b *designSuiteFlow) {
		b.ifDo("hr > 120 || spo2 < 93 || temp_c > 38", "家人健康指标异常", func(c *designSuiteFlow) {
			c.set("alarm", "2")
			c.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "健康异常蜂鸣")
			c.write("led", "led1", "单色 LED", "state", "1", "健康告警灯")
			c.write("relay", "fan1", "排风扇", "state", "0", "关闭排风")
			c.tcpSend("USART3", "HOME_HEALTH_ALERT")
		}, func(c *designSuiteFlow) {
			c.set("alarm", "0")
			c.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
			c.write("led", "led1", "单色 LED", "state", "0", "关闭告警灯")
			c.write("relay", "fan1", "排风扇", "state", "0", "关闭排风")
		})
	})
	f.oled(1, "家庭健康监控", "")
	f.oled(2, "T:%dC H:%d HR:%d", "temp_c, humi, hr")
	f.oled(3, "SPO2:%d AIR:%d", "spo2, air_ppm")
	f.oled(4, "GAS:%d ALM:%d", "gas_ppm, alarm")
	f.log("HOME T=%d H=%d HR=%d SPO2=%d AIR=%d GAS=%d PERSON=%d ALM=%d\r\n", "temp_c, humi, hr, spo2, air_ppm, gas_ppm, person, alarm")
	f.delay("1000")
	return d.finish()
}

// buildDesignAquacultureMonitor 基于STM32的水产养殖环境实时监测系统设计。
func buildDesignAquacultureMonitor() *Project {
	d := newDesignSuiteBuilder("design-aquaculture-monitor",
		"水产养殖环境监测：DS18B20 水温(PA0)、pH(PA1)、溶解氧(PA2)、浊度(PA3)、TDS(PA4)、水位(PB0)、OLED、模糊 PID 增氧泵(PA6)、两档加热(PA5/PB13)、自动投饵舵机(PA7)、排水继电器(PB8)、蜂鸣器(PB12)、无线串口(USART3) 上报。")
	d.gpio("DS18B20 水温 (PA0)", "ds18b20", "ds1", "DS18B20", "PA0")
	d.adc("pH 传感器 (PA1)", "ph", "ph1", "PH-4502C", "PA1")
	d.adc("溶解氧传感器 (PA2)", "dissolved_oxygen", "do1", "溶解氧传感器", "PA2")
	d.adc("浊度传感器 (PA3)", "turbidity", "turb1", "浊度传感器", "PA3")
	d.adc("TDS 传感器 (PA4)", "tds", "tds1", "TDS传感器", "PA4")
	d.adc("养殖池水位 (PB0)", "liquid_level", "lvl1", "水位传感器", "PB0")
	d.comp("增氧泵 (PA6 TIM3_CH1)", "pump", "pump1", "增氧泵", map[string]string{"pin": "PA6", "bus": "TIM3"})
	d.multiPin("两档加热模块 (PA5/PB13)", "heater", "heat1", "加热模块", "PA5", "PB13", "")
	d.gpio("自动投饵舵机 (PA7)", "servo", "servo1", "舵机", "PA7")
	d.gpio("排水电磁阀继电器 (PB8)", "relay", "drain1", "排水电磁阀", "PB8")
	d.gpio("蜂鸣器 (PB12)", "buzzer", "buz1", "有源蜂鸣器", "PB12")
	d.oled()
	d.uartComp("无线串口模块 (USART3)", "wireless_uart", "rf1", "无线串口模块", "USART3", "PB10", "PB11")
	d.debugUART()
	d.varInt("alarm", "0", "水质告警")
	d.varInt("feed_tick", "0", "自动投饵计时（秒）")
	f := d.startLoop()
	f.read("ds18b20", "ds1", "DS18B20", "temperature_x10", "temp_x10")
	f.read("ds18b20", "ds1", "DS18B20", "temperature", "temp_c")
	f.read("ph", "ph1", "PH-4502C", "ph", "ph_x100")
	f.read("dissolved_oxygen", "do1", "溶解氧传感器", "mg_l", "do_x100")
	f.read("turbidity", "turb1", "浊度传感器", "ntu", "turb_ntu")
	f.read("tds", "tds1", "TDS传感器", "ppm", "tds_ppm")
	f.read("liquid_level", "lvl1", "水位传感器", "percent", "level_pct")
	f.fuzzy("o2_pid", "550", "do_x100", "正作用（加热/加湿/水泵：反馈低→输出增大）", "2.5", "0.12", "0.15")
	f.pwmDynamic("TIM3", "CH1", "PA6", "1000", "o2_pid")
	f.ifDo("temp_x10 < 180", "水温过低：加热高档", func(b *designSuiteFlow) {
		b.write("heater", "heat1", "加热模块", "high", "1", "加热高档开启")
	}, func(b *designSuiteFlow) {
		b.ifDo("temp_x10 < 230", "水温偏低：加热低档", func(c *designSuiteFlow) {
			c.write("heater", "heat1", "加热模块", "low", "1", "加热低档开启")
		}, func(c *designSuiteFlow) {
			c.write("heater", "heat1", "加热模块", "off", "0", "关闭加热")
		})
	})
	f.ifDo("do_x100 < 400 || ph_x100 < 650 || ph_x100 > 850 || turb_ntu > 60 || level_pct < 25", "水质/水位越限", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "水质越限报警")
		b.wireless("rf1", "无线串口模块", "AQUACULTURE_ALERT")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
	})
	f.ifDo("level_pct < 25", "水位过低：打开排水阀/补水标志", func(b *designSuiteFlow) {
		b.write("relay", "drain1", "排水电磁阀", "state", "1", "排水阀动作")
	}, func(b *designSuiteFlow) {
		b.write("relay", "drain1", "排水电磁阀", "state", "0", "关闭排水阀")
	})
	f.set("feed_tick", "feed_tick + 1")
	f.ifDo("feed_tick >= 60", "每 60 秒触发一次投饵", func(b *designSuiteFlow) {
		b.set("feed_tick", "0")
	}, nil)
	f.ifDo("feed_tick < 3", "投饵舵机打开 3 秒", func(b *designSuiteFlow) {
		b.write("servo", "servo1", "舵机", "angle", "90", "投饵舵机 90°")
	}, func(b *designSuiteFlow) {
		b.write("servo", "servo1", "舵机", "angle", "0", "投饵舵机复位")
	})
	f.oled(1, "水产养殖监测", "")
	f.oled(2, "T:%dC PH:%d", "temp_c, ph_x100")
	f.oled(3, "DO:%d NTU:%d", "do_x100, turb_ntu")
	f.oled(4, "TDS:%d ALM:%d", "tds_ppm, alarm")
	f.log("AQUA T=%d PH=%d DO=%d NTU=%d TDS=%d LV=%d ALM=%d\r\n", "temp_c, ph_x100, do_x100, turb_ntu, tds_ppm, level_pct, alarm")
	f.delay("1000")
	return d.finish()
}

// buildDesignPetBoardingCabin 基于STM32的宠物寄养舱环境调控与自动喂养。
func buildDesignPetBoardingCabin() *Project {
	d := newDesignSuiteBuilder("design-pet-boarding-cabin",
		"宠物寄养舱：DHT22 温湿度(PA11)、MQ-135 异味(PA0)、HC-SR501 宠物在位(PB12)、OLED、风扇(PA6)、雾化加湿(PA4)、两档加热(PA5/PB14)、饮水泵(PB8)、投食舵机(PA7)、蜂鸣器(PB13)、LED(PB15)、无线串口(USART3) 上报。")
	d.gpio("DHT22 舱内温湿度 (PA11)", "dht", "dht1", "DHT22", "PA11")
	d.adc("MQ-135 舱内异味 (PA0)", "air_quality", "air1", "MQ-135", "PA0")
	d.gpio("HC-SR501 宠物在位 (PB12)", "pir", "pir1", "HC-SR501", "PB12")
	d.comp("换气风扇 (PA6 TIM3_CH1)", "fan", "fan1", "风扇", map[string]string{"pin": "PA6", "bus": "TIM3"})
	d.gpio("雾化加湿器 (PA4)", "humidifier", "humi1", "雾化加湿器", "PA4")
	d.multiPin("两档加热 (PA5/PB14)", "heater", "heat1", "加热模块", "PA5", "PB14", "")
	d.gpio("饮水泵 (PB8)", "pump", "pump1", "饮水泵", "PB8")
	d.gpio("投食舵机 (PA7)", "servo", "servo1", "舵机", "PA7")
	d.gpio("蜂鸣器 (PB13)", "buzzer", "buz1", "有源蜂鸣器", "PB13")
	d.gpio("状态 LED (PB15)", "led", "led1", "单色 LED", "PB15")
	d.oled()
	d.uartComp("无线串口模块 (USART3)", "wireless_uart", "rf1", "无线串口模块", "USART3", "PB10", "PB11")
	d.debugUART()
	d.varInt("alarm", "0", "寄养舱告警")
	d.varInt("feed_tick", "0", "自动喂食计时（秒）")
	f := d.startLoop()
	f.read("dht", "dht1", "DHT22", "temperature_x10", "temp_x10")
	f.read("dht", "dht1", "DHT22", "temperature", "temp_c")
	f.read("dht", "dht1", "DHT22", "humidity", "humi")
	f.read("air_quality", "air1", "MQ-135", "ppm", "air_ppm")
	f.read("pir", "pir1", "HC-SR501", "state", "pet_present")
	f.ifDo("temp_x10 > 280 || humi > 70 || air_ppm > 1000", "温度高/湿度大/异味：开启换气", func(b *designSuiteFlow) {
		b.write("fan", "fan1", "风扇", "speed", "70", "换气风扇 70%")
	}, func(b *designSuiteFlow) {
		b.write("fan", "fan1", "风扇", "speed", "0", "关闭换气风扇")
	})
	f.ifDo("temp_x10 < 180", "温度过低：加热高档", func(b *designSuiteFlow) {
		b.write("heater", "heat1", "加热模块", "high", "1", "加热高档")
	}, func(b *designSuiteFlow) {
		b.ifDo("temp_x10 < 220", "温度偏低：加热低档", func(c *designSuiteFlow) {
			c.write("heater", "heat1", "加热模块", "low", "1", "加热低档")
		}, func(c *designSuiteFlow) {
			c.write("heater", "heat1", "加热模块", "off", "0", "关闭加热")
		})
	})
	f.ifDo("humi < 40", "湿度过低：开启雾化加湿", func(b *designSuiteFlow) {
		b.write("humidifier", "humi1", "雾化加湿器", "speed", "100", "雾化加湿 100%")
	}, func(b *designSuiteFlow) {
		b.write("humidifier", "humi1", "雾化加湿器", "speed", "0", "关闭雾化加湿")
	})
	f.set("feed_tick", "feed_tick + 1")
	f.ifDo("feed_tick >= 60", "每 60 秒自动投喂一次", func(b *designSuiteFlow) {
		b.set("feed_tick", "0")
	}, nil)
	f.ifDo("pet_present == 1 && feed_tick < 3", "宠物在位且到投喂时间：舵机出粮", func(b *designSuiteFlow) {
		b.write("servo", "servo1", "舵机", "angle", "90", "投食舵机 90°")
		b.write("pump", "pump1", "饮水泵", "speed", "80", "饮水泵出水")
	}, func(b *designSuiteFlow) {
		b.write("servo", "servo1", "舵机", "angle", "0", "投食舵机复位")
		b.write("pump", "pump1", "饮水泵", "speed", "0", "关闭饮水泵")
	})
	f.ifDo("air_ppm > 1200 || temp_x10 > 320 || temp_x10 < 100", "寄养舱环境越限", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "环境越限蜂鸣")
		b.write("led", "led1", "单色 LED", "state", "1", "告警灯亮")
		b.wireless("rf1", "无线串口模块", "PET_CABIN_ALERT")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
		b.write("led", "led1", "单色 LED", "state", "0", "关闭告警灯")
	})
	f.oled(1, "宠物寄养舱", "")
	f.oled(2, "T:%dC HUM:%d", "temp_c, humi")
	f.oled(3, "AIR:%d PET:%d", "air_ppm, pet_present")
	f.oled(4, "FEED:%d ALM:%d", "feed_tick, alarm")
	f.log("CABIN T=%d H=%d AIR=%d PET=%d FEED=%d ALM=%d\r\n", "temp_c, humi, air_ppm, pet_present, feed_tick, alarm")
	f.delay("1000")
	return d.finish()
}