//go:build !js

package app

// buildDesignWaterPurifier 基于STM32的净水机控制系统软硬件设计与实现。
func buildDesignWaterPurifier() *Project {
	d := newDesignSuiteBuilder("design-water-purifier",
		"净水机控制系统：DS18B20 水温(PA11)、TDS 水质(PA0)、浊度(PA1)、pH(PA2)、原水箱水位(PB0)、YF-S201 流量(PA8)、OLED、增压泵(PB8)、冲洗电磁阀继电器(PB12)、蜂鸣器(PB13)、状态 LED(PB14)、无线串口(USART3) 上报。")
	d.gpio("DS18B20 水温 (PA11)", "ds18b20", "ds1", "DS18B20", "PA11")
	d.adc("TDS 水质传感器 (PA0)", "tds", "tds1", "TDS传感器", "PA0")
	d.adc("浊度传感器 (PA1)", "turbidity", "turb1", "浊度传感器", "PA1")
	d.adc("pH 传感器 (PA2)", "ph", "ph1", "PH-4502C", "PA2")
	d.adc("原水箱水位 (PB0)", "liquid_level", "lvl1", "水位传感器", "PB0")
	d.gpio("YF-S201 流量计 (PA8)", "water_flow", "flow1", "YF-S201", "PA8")
	d.gpio("增压泵 (PB8)", "pump", "pump1", "水泵", "PB8")
	d.gpio("冲洗电磁阀继电器 (PB12)", "relay", "flush1", "5V 继电器", "PB12")
	d.gpio("蜂鸣器 (PB13)", "buzzer", "buz1", "有源蜂鸣器", "PB13")
	d.gpio("状态 LED (PB14)", "led", "led1", "单色 LED", "PB14")
	d.oled()
	d.uartComp("无线串口模块 (USART3)", "wireless_uart", "rf1", "无线串口模块", "USART3", "PB10", "PB11")
	d.debugUART()
	d.varInt("alarm", "0", "水质/缺水告警")
	f := d.startLoop()
	f.read("ds18b20", "ds1", "DS18B20", "temperature_x10", "temp_x10")
	f.read("ds18b20", "ds1", "DS18B20", "temperature", "temp_c")
	f.read("tds", "tds1", "TDS传感器", "ppm", "tds_ppm")
	f.read("turbidity", "turb1", "浊度传感器", "ntu", "turb_ntu")
	f.read("ph", "ph1", "PH-4502C", "ph", "ph_x100")
	f.read("liquid_level", "lvl1", "水位传感器", "percent", "level_pct")
	f.read("water_flow", "flow1", "YF-S201", "flow", "flow_lpm")
	f.ifDo("tds_ppm > 500 || turb_ntu > 30 || ph_x100 < 650 || ph_x100 > 850 || level_pct < 20", "水质超标或原水不足", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("pump", "pump1", "水泵", "speed", "0", "停泵保护")
		b.write("relay", "flush1", "冲洗阀", "state", "1", "打开冲洗电磁阀")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "水质报警")
		b.write("led", "led1", "单色 LED", "state", "1", "故障灯亮")
		b.wireless("rf1", "无线串口模块", "PURIFIER_ALERT")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("relay", "flush1", "冲洗阀", "state", "0", "关闭冲洗电磁阀")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
		b.write("led", "led1", "单色 LED", "state", "0", "正常指示灯灭")
		b.ifDo("level_pct > 20", "水位正常：启动增压泵", func(c *designSuiteFlow) {
			c.write("pump", "pump1", "水泵", "speed", "80", "增压泵 80%")
		}, func(c *designSuiteFlow) {
			c.write("pump", "pump1", "水泵", "speed", "0", "停泵")
		})
	})
	f.oled(1, "净水机控制", "")
	f.oled(2, "TDS:%d NTU:%d", "tds_ppm, turb_ntu")
	f.oled(3, "PH:%d T:%d", "ph_x100, temp_c")
	f.oled(4, "LV:%d FLOW:%d", "level_pct, flow_lpm")
	f.log("PURIFIER T=%d TDS=%d NTU=%d PH=%d LEVEL=%d FLOW=%d ALARM=%d\r\n", "temp_c, tds_ppm, turb_ntu, ph_x100, level_pct, flow_lpm, alarm")
	f.delay("1000")
	return d.finish()
}

// buildDesignDesktopHealth 基于STM32的桌面健康检测系统。
func buildDesignDesktopHealth() *Project {
	d := newDesignSuiteBuilder("design-desktop-health",
		"桌面健康检测：SHT30 环境温湿度(I2C1 0x44)、MLX90614 红外体温(I2C1 0x5A)、MAX30102 心率血氧(I2C1 0x57)、OLED 显示、蜂鸣器(PB12)、状态 LED(PB13)、USART1 健康数据上报。")
	d.i2c("SHT30 环境温湿度 (0x44)", "th_i2c", "sht1", "SHT30", "0x44")
	d.i2c("MLX90614 非接触体温 (0x5A)", "ir_temp", "irt1", "MLX90614", "0x5A")
	d.i2c("MAX30102 心率血氧 (0x57)", "biomed", "bio1", "MAX30102", "0x57")
	d.gpio("蜂鸣器 (PB12)", "buzzer", "buz1", "有源蜂鸣器", "PB12")
	d.gpio("状态 LED (PB13)", "led", "led1", "单色 LED", "PB13")
	d.oled()
	d.debugUART()
	d.varInt("alarm", "0", "健康异常告警")
	f := d.startLoop()
	f.read("th_i2c", "sht1", "SHT30", "temperature", "temp_c")
	f.read("th_i2c", "sht1", "SHT30", "humidity", "humi")
	f.read("ir_temp", "irt1", "MLX90614", "temperature", "body_t100")
	f.read("biomed", "bio1", "MAX30102", "heart_rate", "hr")
	f.read("biomed", "bio1", "MAX30102", "spo2", "spo2")
	f.ifDo("hr > 120 || hr < 50 || spo2 < 93 || body_t100 > 3730 || temp_c > 32", "心率/血氧/体温超限", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "健康异常蜂鸣")
		b.write("led", "led1", "单色 LED", "state", "1", "健康告警灯")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
		b.write("led", "led1", "单色 LED", "state", "0", "关闭告警灯")
	})
	f.oled(1, "桌面健康检测", "")
	f.oled(2, "T:%dC HUM:%d", "temp_c, humi")
	f.oled(3, "HR:%d SPO2:%d", "hr, spo2")
	f.oled(4, "BODY:%d ALM:%d", "body_t100 / 100, alarm")
	f.log("DESK T=%d H=%d BODY=%d HR=%d SPO2=%d ALARM=%d\r\n", "temp_c, humi, body_t100, hr, spo2, alarm")
	f.delay("800")
	return d.finish()
}

// buildDesignPassionfruitEnv 基于STM32的百香果环境监测系统。
func buildDesignPassionfruitEnv() *Project {
	d := newDesignSuiteBuilder("design-passionfruit-env",
		"百香果种植环境监测：SHT30 温湿度(I2C1 0x44)、BH1750 光照(I2C1 0x23)、土壤湿度(PA0)、雨滴(PA1)、水位(PB0)、JW01 CO2(USART3)、ESP-01S WiFi(USART2) 上报、OLED、模糊 PID 风扇(PA6)、补光 LED(PA7)、灌溉泵(PB8)、加热继电器(PB12)、蜂鸣器(PB13)。")
	d.i2c("SHT30 温湿度 (0x44)", "th_i2c", "sht1", "SHT30", "0x44")
	d.i2c("BH1750 光照 (0x23)", "light_i2c", "lux1", "BH1750FVI", "0x23")
	d.adc("电容式土壤湿度 (PA0)", "soil", "soil1", "电容式土壤湿度传感器", "PA0")
	d.adc("雨滴传感器 (PA1)", "rain", "rain1", "雨滴传感器", "PA1")
	d.adc("水箱水位 (PB0)", "liquid_level", "lvl1", "水位传感器", "PB0")
	d.uartComp("JW01 CO2 传感器 (USART3)", "co2_uart", "co2_1", "JW01-CO2-V2.2", "USART3", "PB10", "PB11")
	d.comp("散热风扇 (PA6 TIM3_CH1)", "fan", "fan1", "风扇", map[string]string{"pin": "PA6", "bus": "TIM3"})
	d.comp("补光 LED (PA7)", "pwm_led", "grow1", "LED 灯板", map[string]string{"pin": "PA7", "bus": "TIM3"})
	d.gpio("灌溉水泵 (PB8)", "pump", "pump1", "水泵", "PB8")
	d.gpio("加热继电器 (PB12)", "relay", "heat1", "加热模块", "PB12")
	d.gpio("蜂鸣器 (PB13)", "buzzer", "buz1", "有源蜂鸣器", "PB13")
	d.oled()
	d.wifi("USART2", "PA2", "PA3", "Passionfruit", "12345678", "192.168.1.100", "8080")
	d.debugUART()
	d.varInt("alarm", "0", "环境告警")
	f := d.startLoop()
	f.read("th_i2c", "sht1", "SHT30", "temperature", "temp_c")
	f.read("th_i2c", "sht1", "SHT30", "humidity", "humi")
	f.read("light_i2c", "lux1", "BH1750FVI", "lux", "lux")
	f.read("soil", "soil1", "电容式土壤湿度传感器", "moisture", "soil_pct")
	f.read("rain", "rain1", "雨滴传感器", "percent", "rain_pct")
	f.read("liquid_level", "lvl1", "水位传感器", "percent", "water_pct")
	f.read("co2_uart", "co2_1", "JW01-CO2-V2.2", "co2", "co2_ppm")
	f.set("temp_x10", "temp_c * 10")
	f.fuzzy("fan_pid", "280", "temp_x10", "反作用（散热/降温：反馈高→输出增大）", "2.2", "0.10", "0.18")
	f.pwmDynamic("TIM3", "CH1", "PA6", "1000", "(co2_ppm > 1200) ? 100 : fan_pid")
	f.ifDo("soil_pct < 40 && rain_pct < 30 && water_pct > 20", "土壤偏干且未下雨：启动灌溉", func(b *designSuiteFlow) {
		b.write("pump", "pump1", "水泵", "speed", "100", "灌溉水泵启动")
	}, func(b *designSuiteFlow) {
		b.write("pump", "pump1", "水泵", "speed", "0", "灌溉水泵停止")
	})
	f.ifDo("lux < 12000", "光照不足：补光", func(b *designSuiteFlow) {
		b.write("pwm_led", "grow1", "LED 灯板", "brightness", "70", "补光灯 70%")
	}, func(b *designSuiteFlow) {
		b.write("pwm_led", "grow1", "LED 灯板", "brightness", "0", "关闭补光灯")
	})
	f.ifDo("temp_x10 < 150", "低温保护：开启加热", func(b *designSuiteFlow) {
		b.write("relay", "heat1", "加热模块", "state", "1", "加热器开启")
	}, func(b *designSuiteFlow) {
		b.write("relay", "heat1", "加热模块", "state", "0", "加热器关闭")
	})
	f.ifDo("co2_ppm > 1500 || temp_x10 > 350 || water_pct < 15", "环境越限告警", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "环境越限蜂鸣")
		b.tcpSend("USART2", "PASSIONFRUIT_ALERT")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
	})
	f.oled(1, "百香果环境监测", "")
	f.oled(2, "T:%dC HUM:%d", "temp_c, humi")
	f.oled(3, "SOIL:%d LUX:%d", "soil_pct, lux")
	f.oled(4, "CO2:%d ALM:%d", "co2_ppm, alarm")
	f.log("PASSION T=%d H=%d SOIL=%d RAIN=%d LUX=%d CO2=%d ALM=%d\r\n", "temp_c, humi, soil_pct, rain_pct, lux, co2_ppm, alarm")
	f.delay("1000")
	return d.finish()
}

// buildDesignCottonFireMonitor 基于STM32的棉纺厂火灾监测系统设计。
func buildDesignCottonFireMonitor() *Project {
	d := newDesignSuiteBuilder("design-cotton-fire-monitor",
		"棉纺厂火灾监测：MQ-2 烟雾(PA0)、火焰传感器(PA1)、DS18B20 温度(PA11)、声音/异响监测(PA4)、PMS5003 棉尘 PM2.5(USART2 PA2/PA3)、OLED、排烟风扇(PA6)、消防水阀继电器(PB12)、蜂鸣器(PB13)、LED(PB14)、无线串口(USART3) 远程上报。")
	d.adc("MQ-2 烟雾传感器 (PA0)", "mq_gas", "smoke1", "MQ-2", "PA0")
	d.adc("火焰传感器 (PA1)", "flame", "flame1", "火焰传感器", "PA1")
	d.gpio("DS18B20 车间温度 (PA11)", "ds18b20", "ds1", "DS18B20", "PA11")
	d.adc("声音传感器-异响 (PA4)", "sound", "sound1", "声音传感器", "PA4")
	d.uartComp("PMS5003 棉尘 PM2.5 (USART2)", "dust_uart", "dust1", "PMS5003", "USART2", "PA2", "PA3")
	d.comp("排烟风扇 (PA6 TIM3_CH1)", "fan", "fan1", "排烟风扇", map[string]string{"pin": "PA6", "bus": "TIM3"})
	d.gpio("消防水阀继电器 (PB12)", "relay", "valve1", "消防电磁阀", "PB12")
	d.gpio("蜂鸣器 (PB13)", "buzzer", "buz1", "有源蜂鸣器", "PB13")
	d.gpio("告警 LED (PB14)", "led", "led1", "单色 LED", "PB14")
	d.oled()
	d.uartComp("无线串口模块 (USART3)", "wireless_uart", "rf1", "无线串口模块", "USART3", "PB10", "PB11")
	d.debugUART()
	d.varInt("alarm", "0", "火灾告警")
	f := d.startLoop()
	f.read("mq_gas", "smoke1", "MQ-2", "ppm", "smoke_ppm")
	f.read("flame", "flame1", "火焰传感器", "level", "flame_level")
	f.read("ds18b20", "ds1", "DS18B20", "temperature_x10", "temp_x10")
	f.read("ds18b20", "ds1", "DS18B20", "temperature", "temp_c")
	f.read("sound", "sound1", "声音传感器", "level", "noise")
	f.read("dust_uart", "dust1", "PMS5003", "pm25", "pm25")
	f.ifDo("flame_level > 0 || smoke_ppm > 900 || temp_x10 > 550", "火灾判定：启动灭火联动", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("relay", "valve1", "消防电磁阀", "state", "1", "打开消防水阀")
		b.write("fan", "fan1", "排烟风扇", "speed", "100", "排烟风扇满速")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "火灾蜂鸣报警")
		b.write("led", "led1", "单色 LED", "state", "1", "火灾报警灯")
		b.wireless("rf1", "无线串口模块", "COTTON_FIRE_ALARM")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("relay", "valve1", "消防电磁阀", "state", "0", "关闭消防水阀")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
		b.write("led", "led1", "单色 LED", "state", "0", "关闭报警灯")
		b.ifDo("pm25 > 100", "棉尘浓度偏高：开启排风", func(c *designSuiteFlow) {
			c.write("fan", "fan1", "排烟风扇", "speed", "60", "排风 60%")
		}, func(c *designSuiteFlow) {
			c.write("fan", "fan1", "排烟风扇", "speed", "0", "关闭排风")
		})
	})
	f.oled(1, "棉纺厂火灾监测", "")
	f.oled(2, "SMOKE:%d FLAME:%d", "smoke_ppm, flame_level")
	f.oled(3, "T:%d NOISE:%d", "temp_c, noise")
	f.oled(4, "PM25:%d ALM:%d", "pm25, alarm")
	f.log("COTTON SMOKE=%d FLAME=%d T=%d NOISE=%d PM25=%d ALM=%d\r\n", "smoke_ppm, flame_level, temp_c, noise, pm25, alarm")
	f.delay("500")
	return d.finish()
}

// buildDesignSmartWarehouse 基于STM32智能仓储控制系统。
func buildDesignSmartWarehouse() *Project {
	d := newDesignSuiteBuilder("design-smart-warehouse",
		"智能仓储控制：DHT22 库房温湿度(PA11)、BH1750 光照(I2C1 0x23)、HC-SR501 人员检测(PB12)、HC-SR04 货位余量测距(PB13/PB14)、OLED、仓库门锁继电器(PB8)、排风继电器(PB9)、LED(PB5)、蜂鸣器(PB15)、无线串口(USART3) 上报。")
	d.gpio("DHT22 库房温湿度 (PA11)", "dht", "dht1", "DHT22", "PA11")
	d.i2c("BH1750 光照 (0x23)", "light_i2c", "lux1", "BH1750FVI", "0x23")
	d.gpio("HC-SR501 人员检测 (PB12)", "pir", "pir1", "HC-SR501", "PB12")
	d.comp("HC-SR04 货位测距 (PB13/PB14)", "ultrasonic", "us1", "HC-SR04", map[string]string{"pin": "PB13", "pin2": "PB14", "bus": "GPIO"})
	d.gpio("仓库门锁继电器 (PB8)", "relay", "door1", "门锁继电器", "PB8")
	d.gpio("排风继电器 (PB9)", "relay", "vent1", "排风继电器", "PB9")
	d.gpio("库内照明 LED (PB5)", "led", "led1", "单色 LED", "PB5")
	d.gpio("蜂鸣器 (PB15)", "buzzer", "buz1", "有源蜂鸣器", "PB15")
	d.oled()
	d.uartComp("无线串口模块 (USART3)", "wireless_uart", "rf1", "无线串口模块", "USART3", "PB10", "PB11")
	d.debugUART()
	d.varInt("stock_low", "0", "货位余量不足标志")
	d.varInt("alarm", "0", "仓储告警")
	f := d.startLoop()
	f.read("dht", "dht1", "DHT22", "temperature_x10", "temp_x10")
	f.read("dht", "dht1", "DHT22", "temperature", "temp_c")
	f.read("dht", "dht1", "DHT22", "humidity", "humi")
	f.read("light_i2c", "lux1", "BH1750FVI", "lux", "lux")
	f.read("pir", "pir1", "HC-SR501", "state", "person")
	f.read("ultrasonic", "us1", "HC-SR04", "distance", "dist_cm")
	f.ifDo("person == 1", "人员进入库房：开锁并开灯", func(b *designSuiteFlow) {
		b.write("relay", "door1", "门锁继电器", "state", "1", "打开门锁")
		b.write("led", "led1", "单色 LED", "state", "1", "打开库内照明")
		b.wireless("rf1", "无线串口模块", "WAREHOUSE_ACCESS")
	}, func(b *designSuiteFlow) {
		b.write("relay", "door1", "门锁继电器", "state", "0", "关闭门锁")
		b.write("led", "led1", "单色 LED", "state", "0", "关闭库内照明")
	})
	f.ifDo("dist_cm > 100", "货位余量不足（测距偏大）", func(b *designSuiteFlow) {
		b.set("stock_low", "1")
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "缺货蜂鸣提醒")
		b.wireless("rf1", "无线串口模块", "WAREHOUSE_LOW_STOCK")
	}, func(b *designSuiteFlow) {
		b.set("stock_low", "0")
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
	})
	f.ifDo("temp_x10 > 350 || humi > 75", "库房温湿度越限：开启排风", func(b *designSuiteFlow) {
		b.write("relay", "vent1", "排风继电器", "state", "1", "排风开启")
	}, func(b *designSuiteFlow) {
		b.write("relay", "vent1", "排风继电器", "state", "0", "排风关闭")
	})
	f.oled(1, "智能仓储控制", "")
	f.oled(2, "T:%dC HUM:%d", "temp_c, humi")
	f.oled(3, "DIST:%d LUX:%d", "dist_cm, lux")
	f.oled(4, "LOW:%d ALM:%d", "stock_low, alarm")
	f.log("WAREHOUSE T=%d H=%d LUX=%d PERSON=%d DIST=%d LOW=%d ALM=%d\r\n", "temp_c, humi, lux, person, dist_cm, stock_low, alarm")
	f.delay("500")
	return d.finish()
}
