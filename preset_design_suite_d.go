//go:build !js

package main

// buildDesignFreeRTOSIrrigation 基于STM32与FreeRTOS的植物智能灌溉系统设计。
func buildDesignFreeRTOSIrrigation() *Project {
	d := newDesignSuiteBuilder("design-freertos-irrigation",
		"植物智能灌溉（FreeRTOS 式分时多任务）：SHT30 温湿度(I2C1 0x44)、BH1750 光照(I2C1 0x23)、土壤湿度(PA0)、雨滴(PA1)、水位(PB0)、OLED、灌溉水泵(PB8)、电磁阀继电器(PB12)、蜂鸣器(PB13)、LED(PB14)、ESP-01S WiFi(USART3) 上报；用 millis 时间片划分采集/控制/上报/显示任务，避免阻塞延时。")
	d.i2c("SHT30 温湿度 (0x44)", "th_i2c", "sht1", "SHT30", "0x44")
	d.i2c("BH1750 光照 (0x23)", "light_i2c", "lux1", "BH1750FVI", "0x23")
	d.adc("电容式土壤湿度 (PA0)", "soil", "soil1", "电容式土壤湿度传感器", "PA0")
	d.adc("雨滴传感器 (PA1)", "rain", "rain1", "雨滴传感器", "PA1")
	d.adc("水箱水位 (PB0)", "liquid_level", "lvl1", "水位传感器", "PB0")
	d.gpio("灌溉水泵 (PB8)", "pump", "pump1", "水泵", "PB8")
	d.gpio("电磁阀继电器 (PB12)", "relay", "valve1", "电磁阀", "PB12")
	d.gpio("蜂鸣器 (PB13)", "buzzer", "buz1", "有源蜂鸣器", "PB13")
	d.gpio("状态 LED (PB14)", "led", "led1", "单色 LED", "PB14")
	d.oled()
	d.wifi("USART3", "PB10", "PB11", "Irrigation", "12345678", "192.168.1.100", "8080")
	d.debugUART()
	d.varInt("now_ms", "0", "系统毫秒时间")
	d.varInt("last_sensor", "0", "采集任务上次执行时间")
	d.varInt("last_report", "0", "上报任务上次执行时间")
	d.varInt("last_ui", "0", "显示任务上次执行时间")
	d.varInt("alarm", "0", "缺水告警")
	d.varInt("pump_on", "0", "水泵运行状态")
	f := d.startLoop()
	f.millis("now_ms")
	f.ifDo("(now_ms - last_sensor) >= 1000", "任务 1：传感器采集与灌溉决策（1s 周期）", func(b *designSuiteFlow) {
		b.set("last_sensor", "now_ms")
		b.read("th_i2c", "sht1", "SHT30", "temperature", "temp_c")
		b.read("th_i2c", "sht1", "SHT30", "humidity", "humi")
		b.read("light_i2c", "lux1", "BH1750FVI", "lux", "lux")
		b.read("soil", "soil1", "电容式土壤湿度传感器", "moisture", "soil_pct")
		b.read("rain", "rain1", "雨滴传感器", "percent", "rain_pct")
		b.read("liquid_level", "lvl1", "水位传感器", "percent", "water_pct")
		b.ifDo("soil_pct < 40 && rain_pct < 30 && water_pct > 20", "土壤干且未下雨：启动灌溉", func(c *designSuiteFlow) {
			c.set("pump_on", "1")
			c.write("pump", "pump1", "水泵", "speed", "100", "灌溉泵 100%")
			c.write("relay", "valve1", "电磁阀", "state", "1", "打开灌溉电磁阀")
		}, func(c *designSuiteFlow) {
			c.set("pump_on", "0")
			c.write("pump", "pump1", "水泵", "speed", "0", "关闭灌溉泵")
			c.write("relay", "valve1", "电磁阀", "state", "0", "关闭灌溉电磁阀")
		})
		b.ifDo("water_pct < 15", "水箱缺水告警", func(c *designSuiteFlow) {
			c.set("alarm", "1")
			c.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "缺水蜂鸣报警")
			c.write("led", "led1", "单色 LED", "state", "1", "缺水告警灯")
			c.tcpSend("USART3", "IRRIGATION_LOW_WATER")
		}, func(c *designSuiteFlow) {
			c.set("alarm", "0")
			c.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
			c.write("led", "led1", "单色 LED", "state", "0", "关闭告警灯")
		})
	}, nil)
	f.ifDo("(now_ms - last_report) >= 5000", "任务 2：远程遥测上报（5s 周期）", func(b *designSuiteFlow) {
		b.set("last_report", "now_ms")
		b.tcpSend("USART3", "IRRIGATION_REPORT")
	}, nil)
	f.ifDo("(now_ms - last_ui) >= 500", "任务 3：OLED 刷新与串口日志（500ms 周期）", func(b *designSuiteFlow) {
		b.set("last_ui", "now_ms")
		b.oled(1, "智能灌溉系统", "")
		b.oled(2, "T:%dC HUM:%d", "temp_c, humi")
		b.oled(3, "SOIL:%d RAIN:%d", "soil_pct, rain_pct")
		b.oled(4, "LV:%d PUMP:%d", "water_pct, pump_on")
		b.log("IRRIGATE T=%d H=%d LUX=%d SOIL=%d RAIN=%d LV=%d PUMP=%d ALM=%d\r\n", "temp_c, humi, lux, soil_pct, rain_pct, water_pct, pump_on, alarm")
	}, nil)
	f.delay("50")
	return d.finish()
}

// buildDesignBionicButterfly 基于STM32的仿生蝴蝶姿态检测与控制系统设计。
func buildDesignBionicButterfly() *Project {
	d := newDesignSuiteBuilder("design-bionic-butterfly",
		"仿生蝴蝶姿态检测与控制：MPU6050 姿态/角速度(I2C1 0x68)、DHT11 环境温湿度(PA11)、BH1750 光照(I2C1 0x23)、OLED 显示、双路 50Hz PWM 驱动左右翼(PA6 TIM3_CH1 / PA7 TIM3_CH2)、蜂鸣器(PB12)、LED(PB13)；根据滚转角速度差动调整双翼扑动占空比并检测翻转异常。")
	d.i2c("MPU6050 姿态检测 (0x68)", "imu", "imu1", "MPU6050", "0x68")
	d.gpio("DHT11 环境温湿度 (PA11)", "dht", "dht1", "DHT11", "PA11")
	d.i2c("BH1750 光照 (0x23)", "light_i2c", "lux1", "BH1750FVI", "0x23")
	d.gpio("蜂鸣器 (PB12)", "buzzer", "buz1", "有源蜂鸣器", "PB12")
	d.gpio("状态 LED (PB13)", "led", "led1", "单色 LED", "PB13")
	d.oled()
	d.pwmInit("TIM3", "CH1", "PA6", "50", "7")
	d.pwmInit("TIM3", "CH2", "PA7", "50", "7")
	d.debugUART()
	d.varInt("wing_l", "7", "左翼 PWM 占空比")
	d.varInt("wing_r", "7", "右翼 PWM 占空比")
	d.varInt("tilt", "0", "姿态倾斜量")
	d.varInt("alarm", "0", "翻转/跌落告警")
	f := d.startLoop()
	f.read("imu", "imu1", "MPU6050", "accel_x", "ax")
	f.read("imu", "imu1", "MPU6050", "accel_y", "ay")
	f.read("imu", "imu1", "MPU6050", "accel_z", "az")
	f.read("imu", "imu1", "MPU6050", "gyro_x", "gx")
	f.read("imu", "imu1", "MPU6050", "gyro_y", "gy")
	f.read("imu", "imu1", "MPU6050", "gyro_z", "gz")
	f.read("dht", "dht1", "DHT11", "temperature", "temp_c")
	f.read("light_i2c", "lux1", "BH1750FVI", "lux", "lux")
	f.set("tilt", "ax*ax + ay*ay")
	f.set("wing_l", "7")
	f.set("wing_r", "7")
	f.ifDo("gx > 300", "向右滚转：左翼增力、右翼减力", func(b *designSuiteFlow) {
		b.set("wing_l", "8")
		b.set("wing_r", "6")
	}, func(b *designSuiteFlow) {
		b.ifDo("gx < -300", "向左滚转：右翼增力、左翼减力", func(c *designSuiteFlow) {
			c.set("wing_l", "6")
			c.set("wing_r", "8")
		}, nil)
	})
	f.pwmDynamic("TIM3", "CH1", "PA6", "50", "wing_l")
	f.pwmDynamic("TIM3", "CH2", "PA7", "50", "wing_r")
	f.ifDo("ax > 18000 || ax < -18000 || ay > 18000 || ay < -18000", "蝴蝶翻转/跌落异常", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "姿态异常蜂鸣")
		b.write("led", "led1", "单色 LED", "state", "1", "姿态异常灯")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
		b.write("led", "led1", "单色 LED", "state", "0", "关闭指示灯")
	})
	f.oled(1, "仿生蝴蝶控制", "")
	f.oled(2, "AX:%d AY:%d", "ax, ay")
	f.oled(3, "GX:%d TILT:%d", "gx, tilt")
	f.oled(4, "L:%d R:%d ALM:%d", "wing_l, wing_r, alarm")
	f.log("BUTTERFLY AX=%d AY=%d AZ=%d GX=%d GY=%d GZ=%d L=%d R=%d ALM=%d\r\n", "ax, ay, az, gx, gy, gz, wing_l, wing_r, alarm")
	f.delay("100")
	return d.finish()
}

// buildDesignTilapiaPondWater 基于STM32茂南区罗非鱼鱼塘水质监测系统。
func buildDesignTilapiaPondWater() *Project {
	d := newDesignSuiteBuilder("design-tilapia-pond-water",
		"茂南区罗非鱼鱼塘水质监测：DS18B20 水温(PA0)、pH(PA1)、溶解氧(PA2)、浊度(PA3)、TDS(PA4)、水位(PB0)、OLED、模糊 PID 增氧机(PA6)、加热/换水继电器(PB8)、蜂鸣器(PB12)、无线串口(USART3) 上报。")
	d.gpio("DS18B20 鱼塘水温 (PA0)", "ds18b20", "ds1", "DS18B20", "PA0")
	d.adc("pH 传感器 (PA1)", "ph", "ph1", "PH-4502C", "PA1")
	d.adc("溶解氧传感器 (PA2)", "dissolved_oxygen", "do1", "溶解氧传感器", "PA2")
	d.adc("浊度传感器 (PA3)", "turbidity", "turb1", "浊度传感器", "PA3")
	d.adc("TDS 传感器 (PA4)", "tds", "tds1", "TDS传感器", "PA4")
	d.adc("鱼塘水位 (PB0)", "liquid_level", "lvl1", "水位传感器", "PB0")
	d.comp("增氧机 (PA6 TIM3_CH1)", "pump", "pump1", "增氧机", map[string]string{"pin": "PA6", "bus": "TIM3"})
	d.gpio("加热/换水继电器 (PB8)", "relay", "heat1", "加热继电器", "PB8")
	d.gpio("蜂鸣器 (PB12)", "buzzer", "buz1", "有源蜂鸣器", "PB12")
	d.oled()
	d.uartComp("无线串口模块 (USART3)", "wireless_uart", "rf1", "无线串口模块", "USART3", "PB10", "PB11")
	d.debugUART()
	d.varInt("alarm", "0", "鱼塘水质告警")
	f := d.startLoop()
	f.read("ds18b20", "ds1", "DS18B20", "temperature_x10", "temp_x10")
	f.read("ds18b20", "ds1", "DS18B20", "temperature", "temp_c")
	f.read("ph", "ph1", "PH-4502C", "ph", "ph_x100")
	f.read("dissolved_oxygen", "do1", "溶解氧传感器", "mg_l", "do_x100")
	f.read("turbidity", "turb1", "浊度传感器", "ntu", "turb_ntu")
	f.read("tds", "tds1", "TDS传感器", "ppm", "tds_ppm")
	f.read("liquid_level", "lvl1", "水位传感器", "percent", "level_pct")
	f.fuzzy("o2_pid", "500", "do_x100", "正作用（加热/加湿/水泵：反馈低→输出增大）", "2.5", "0.12", "0.15")
	f.pwmDynamic("TIM3", "CH1", "PA6", "1000", "o2_pid")
	f.ifDo("temp_x10 < 180", "水温偏低：开启加热", func(b *designSuiteFlow) {
		b.write("relay", "heat1", "加热继电器", "state", "1", "加热开启")
	}, func(b *designSuiteFlow) {
		b.write("relay", "heat1", "加热继电器", "state", "0", "关闭加热")
	})
	f.ifDo("do_x100 < 400 || ph_x100 < 650 || ph_x100 > 850 || turb_ntu > 60 || tds_ppm > 600 || level_pct < 25 || temp_x10 < 160 || temp_x10 > 330", "罗非鱼水质越限", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "水质越限蜂鸣")
		b.wireless("rf1", "无线串口模块", "MAONAN_POND_ALERT")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
	})
	f.oled(1, "罗非鱼鱼塘监测", "")
	f.oled(2, "T:%dC PH:%d", "temp_c, ph_x100")
	f.oled(3, "DO:%d TDS:%d", "do_x100, tds_ppm")
	f.oled(4, "NTU:%d ALM:%d", "turb_ntu, alarm")
	f.log("TILAPIA T=%d PH=%d DO=%d NTU=%d TDS=%d LV=%d ALM=%d\r\n", "temp_c, ph_x100, do_x100, turb_ntu, tds_ppm, level_pct, alarm")
	f.delay("1000")
	return d.finish()
}

// buildDesignBedriddenCare 基于STM32的卧床老人智能护理设备。
func buildDesignBedriddenCare() *Project {
	d := newDesignSuiteBuilder("design-bedridden-care",
		"卧床老人智能护理：SHT30 室温湿度(I2C1 0x44)、MQ-135 异味(PA0)、MPU6050 体位姿态(I2C1 0x68)、TTP223 一键呼叫(PA8)、OLED、换气继电器(PB9)、雾化加湿(PA4)、翻身/靠背舵机(PA7)、蜂鸣器(PB12)、护理站呼叫继电器(PB13)、ESP-01S WiFi(USART3) 远程通知。")
	d.i2c("SHT30 室温湿度 (0x44)", "th_i2c", "sht1", "SHT30", "0x44")
	d.adc("MQ-135 异味 (PA0)", "air_quality", "air1", "MQ-135", "PA0")
	d.i2c("MPU6050 体位姿态 (0x68)", "imu", "imu1", "MPU6050", "0x68")
	d.gpio("TTP223 一键呼叫 (PA8)", "touch", "call1", "TTP223", "PA8")
	d.gpio("换气继电器 (PB9)", "relay", "vent1", "换气继电器", "PB9")
	d.gpio("雾化加湿器 (PA4)", "humidifier", "humi1", "雾化加湿器", "PA4")
	d.gpio("翻身/靠背舵机 (PA7)", "servo", "servo1", "舵机", "PA7")
	d.gpio("蜂鸣器 (PB12)", "buzzer", "buz1", "有源蜂鸣器", "PB12")
	d.gpio("护理站呼叫继电器 (PB13)", "relay", "nurse1", "呼叫继电器", "PB13")
	d.oled()
	d.wifi("USART3", "PB10", "PB11", "CareBed", "12345678", "192.168.1.100", "8080")
	d.debugUART()
	d.varInt("alarm", "0", "呼叫/久卧告警")
	d.varInt("call_flag", "0", "呼叫标志")
	d.varInt("posture_tick", "0", "同一体位持续时间（秒）")
	f := d.startLoop()
	f.read("th_i2c", "sht1", "SHT30", "temperature", "temp_c")
	f.read("th_i2c", "sht1", "SHT30", "humidity", "humi")
	f.read("air_quality", "air1", "MQ-135", "ppm", "air_ppm")
	f.read("imu", "imu1", "MPU6050", "accel_x", "ax")
	f.read("imu", "imu1", "MPU6050", "accel_y", "ay")
	f.read("imu", "imu1", "MPU6050", "accel_z", "az")
	f.read("touch", "call1", "TTP223", "state", "touch_state")
	f.ifDo("ax > 12000 || ax < -12000", "检测到体位变化：久卧计时清零", func(b *designSuiteFlow) {
		b.set("posture_tick", "0")
	}, nil)
	f.set("posture_tick", "posture_tick + 1")
	f.ifDo("touch_state == 1", "老人按下呼叫键", func(b *designSuiteFlow) {
		b.set("call_flag", "1")
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "呼叫蜂鸣")
		b.write("relay", "nurse1", "呼叫继电器", "state", "1", "通知护理站")
		b.tcpSend("USART3", "NURSE_CALL")
	}, nil)
	f.ifDo("posture_tick >= 30", "同一体位超过 30 秒：提示翻身", func(b *designSuiteFlow) {
		b.set("posture_tick", "0")
		b.set("call_flag", "1")
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "翻身提醒蜂鸣")
		b.write("relay", "nurse1", "呼叫继电器", "state", "1", "通知护理站")
		b.tcpSend("USART3", "TURN_OVER_REMINDER")
	}, nil)
	f.ifDo("call_flag == 1", "呼叫联动：抬起靠背并保持呼叫", func(b *designSuiteFlow) {
		b.write("servo", "servo1", "舵机", "angle", "60", "靠背抬起 60°")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("servo", "servo1", "舵机", "angle", "0", "靠背复位")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
		b.write("relay", "nurse1", "呼叫继电器", "state", "0", "关闭呼叫继电器")
	})
	f.ifDo("air_ppm > 1000", "室内异味超标：开启换气", func(b *designSuiteFlow) {
		b.write("relay", "vent1", "换气继电器", "state", "1", "开启换气")
	}, func(b *designSuiteFlow) {
		b.write("relay", "vent1", "换气继电器", "state", "0", "关闭换气")
	})
	f.ifDo("humi < 40", "空气干燥：开启加湿", func(b *designSuiteFlow) {
		b.write("humidifier", "humi1", "雾化加湿器", "speed", "100", "雾化加湿 100%")
	}, func(b *designSuiteFlow) {
		b.write("humidifier", "humi1", "雾化加湿器", "speed", "0", "关闭雾化加湿")
	})
	f.oled(1, "卧床老人护理", "")
	f.oled(2, "T:%dC HUM:%d", "temp_c, humi")
	f.oled(3, "AIR:%d CALL:%d", "air_ppm, call_flag")
	f.oled(4, "TURN:%d ALM:%d", "posture_tick, alarm")
	f.log("CARE T=%d H=%d AIR=%d AX=%d TURN=%d CALL=%d ALM=%d\r\n", "temp_c, humi, air_ppm, ax, posture_tick, call_flag, alarm")
	f.delay("1000")
	return d.finish()
}

// buildDesignMushroomEnv 基于STM32的食用菌生长环境智能控制系统。
func buildDesignMushroomEnv() *Project {
	d := newDesignSuiteBuilder("design-mushroom-env",
		"食用菌智能控制：DHT22 空气温湿度(PA11)、DS18B20 菌棒温度(PA1)、MQ-135 异味(PA0)、JW01 CO2(USART3 PB10/PB11)、BH1750 光照(I2C1 0x23)、OLED、模糊 PID 排风(PA6)、雾化加湿(PA4)、两档加热(PA5/PB13)、补光 LED(PA7)、蜂鸣器(PB14)、无线串口(USART2) 上报。")
	d.gpio("DHT22 菇房温湿度 (PA11)", "dht", "dht1", "DHT22", "PA11")
	d.gpio("DS18B20 菌棒温度 (PA1)", "ds18b20", "ds1", "DS18B20", "PA1")
	d.adc("MQ-135 异味 (PA0)", "air_quality", "air1", "MQ-135", "PA0")
	d.uartComp("JW01 CO2 传感器 (USART3)", "co2_uart", "co2_1", "JW01-CO2-V2.2", "USART3", "PB10", "PB11")
	d.i2c("BH1750 光照 (0x23)", "light_i2c", "lux1", "BH1750FVI", "0x23")
	d.comp("排风风扇 (PA6 TIM3_CH1)", "fan", "fan1", "风扇", map[string]string{"pin": "PA6", "bus": "TIM3"})
	d.gpio("雾化加湿器 (PA4)", "humidifier", "humi1", "雾化加湿器", "PA4")
	d.multiPin("两档加热 (PA5/PB13)", "heater", "heat1", "加热模块", "PA5", "PB13", "")
	d.comp("补光 LED (PA7 TIM3_CH2)", "pwm_led", "grow1", "LED 灯板", map[string]string{"pin": "PA7", "bus": "TIM3"})
	d.gpio("蜂鸣器 (PB14)", "buzzer", "buz1", "有源蜂鸣器", "PB14")
	d.oled()
	d.uartComp("无线串口模块 (USART2)", "wireless_uart", "rf1", "无线串口模块", "USART2", "PA2", "PA3")
	d.debugUART()
	d.varInt("alarm", "0", "菇房环境告警")
	f := d.startLoop()
	f.read("dht", "dht1", "DHT22", "temperature_x10", "temp_x10")
	f.read("dht", "dht1", "DHT22", "temperature", "temp_c")
	f.read("dht", "dht1", "DHT22", "humidity", "humi")
	f.read("ds18b20", "ds1", "DS18B20", "temperature_x10", "sub_x10")
	f.read("air_quality", "air1", "MQ-135", "ppm", "air_ppm")
	f.read("co2_uart", "co2_1", "JW01-CO2-V2.2", "co2", "co2_ppm")
	f.read("light_i2c", "lux1", "BH1750FVI", "lux", "lux")
	f.fuzzy("fan_pid", "260", "temp_x10", "反作用（散热/降温：反馈高→输出增大）", "2.4", "0.08", "0.20")
	f.pwmDynamic("TIM3", "CH1", "PA6", "1000", "(co2_ppm > 1500) ? 100 : fan_pid")
	f.ifDo("temp_x10 < 220", "菇房温度偏低：加热高档", func(b *designSuiteFlow) {
		b.write("heater", "heat1", "加热模块", "high", "1", "加热高档")
	}, func(b *designSuiteFlow) {
		b.ifDo("temp_x10 < 240", "温度略低：加热低档", func(c *designSuiteFlow) {
			c.write("heater", "heat1", "加热模块", "low", "1", "加热低档")
		}, func(c *designSuiteFlow) {
			c.write("heater", "heat1", "加热模块", "off", "0", "关闭加热")
		})
	})
	f.ifDo("humi < 85", "湿度不足：开启雾化加湿", func(b *designSuiteFlow) {
		b.write("humidifier", "humi1", "雾化加湿器", "speed", "100", "雾化加湿 100%")
	}, func(b *designSuiteFlow) {
		b.write("humidifier", "humi1", "雾化加湿器", "speed", "0", "关闭雾化加湿")
	})
	f.ifDo("lux < 200", "光照偏暗：开启弱补光", func(b *designSuiteFlow) {
		b.write("pwm_led", "grow1", "LED 灯板", "brightness", "40", "补光 40%")
	}, func(b *designSuiteFlow) {
		b.write("pwm_led", "grow1", "LED 灯板", "brightness", "0", "关闭补光")
	})
	f.ifDo("temp_x10 > 320 || co2_ppm > 2000 || humi < 70 || air_ppm > 1200", "菇房环境越限告警", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "菇房越限蜂鸣")
		b.wireless("rf1", "无线串口模块", "MUSHROOM_ALERT")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
	})
	f.oled(1, "食用菌智能控制", "")
	f.oled(2, "T:%dC HUM:%d", "temp_c, humi")
	f.oled(3, "CO2:%d SUB:%d", "co2_ppm, sub_x10 / 10")
	f.oled(4, "LUX:%d ALM:%d", "lux, alarm")
	f.log("MUSHROOM T=%d H=%d SUB=%d AIR=%d CO2=%d LUX=%d ALM=%d\r\n", "temp_c, humi, sub_x10, air_ppm, co2_ppm, lux, alarm")
	f.delay("1000")
	return d.finish()
}

// buildDesignStudyroomLight 基于STM32自习室光照自适应调节系统设计与实现。
func buildDesignStudyroomLight() *Project {
	d := newDesignSuiteBuilder("design-studyroom-light",
		"自习室光照自适应：BH1750 光照(I2C1 0x23)、HC-SR501 人员检测(PB12)、DHT11 温湿度(PA11)、OLED、主灯 PWM(PA6)、辅灯 PWM(PA7)、遮光帘电机(PA8/PA1/PA2)、蜂鸣器(PB13)、无线串口(USART3) 上报；根据自然光强度与人员在场自动分档调光、控制遮光帘。")
	d.i2c("BH1750 光照 (0x23)", "light_i2c", "lux1", "BH1750FVI", "0x23")
	d.gpio("HC-SR501 人员检测 (PB12)", "pir", "pir1", "HC-SR501", "PB12")
	d.gpio("DHT11 室内温湿度 (PA11)", "dht", "dht1", "DHT11", "PA11")
	d.comp("主灯 PWM (PA6 TIM3_CH1)", "pwm_led", "lamp1", "LED 主灯", map[string]string{"pin": "PA6", "bus": "TIM3"})
	d.comp("辅灯 PWM (PA7 TIM3_CH2)", "pwm_led", "lamp2", "LED 辅灯", map[string]string{"pin": "PA7", "bus": "TIM3"})
	d.multiPin("遮光帘电机 (PA8/PA1/PA2)", "curtain", "curtain1", "遮光帘", "PA8", "PA1", "PA2")
	d.gpio("蜂鸣器 (PB13)", "buzzer", "buz1", "有源蜂鸣器", "PB13")
	d.oled()
	d.uartComp("无线串口模块 (USART3)", "wireless_uart", "rf1", "无线串口模块", "USART3", "PB10", "PB11")
	d.debugUART()
	d.varInt("alarm", "0", "温度告警")
	d.varInt("light_main", "0", "主灯亮度 0-100")
	d.varInt("light_sub", "0", "辅灯亮度 0-100")
	f := d.startLoop()
	f.read("light_i2c", "lux1", "BH1750FVI", "lux", "lux")
	f.read("pir", "pir1", "HC-SR501", "state", "person")
	f.read("dht", "dht1", "DHT11", "temperature", "temp_c")
	f.read("dht", "dht1", "DHT11", "humidity", "humi")
	f.ifDo("person == 0", "自习室无人：关灯并保持窗帘", func(b *designSuiteFlow) {
		b.set("light_main", "0")
		b.set("light_sub", "0")
		b.write("pwm_led", "lamp1", "LED 主灯", "brightness", "0", "关闭主灯")
		b.write("pwm_led", "lamp2", "LED 辅灯", "brightness", "0", "关闭辅灯")
		b.write("curtain", "curtain1", "遮光帘", "action", "stop", "停止遮光帘")
	}, func(b *designSuiteFlow) {
		b.ifDo("lux < 250", "自然光很弱：主辅灯全开", func(c *designSuiteFlow) {
			c.set("light_main", "100")
			c.set("light_sub", "100")
			c.write("pwm_led", "lamp1", "LED 主灯", "brightness", "100", "主灯 100%")
			c.write("pwm_led", "lamp2", "LED 辅灯", "brightness", "100", "辅灯 100%")
		}, func(c *designSuiteFlow) {
			c.ifDo("lux < 450", "自然光偏弱：主灯全开辅灯半开", func(e *designSuiteFlow) {
				e.set("light_main", "70")
				e.set("light_sub", "30")
				e.write("pwm_led", "lamp1", "LED 主灯", "brightness", "70", "主灯 70%")
				e.write("pwm_led", "lamp2", "LED 辅灯", "brightness", "30", "辅灯 30%")
			}, func(e *designSuiteFlow) {
				e.set("light_main", "0")
				e.set("light_sub", "0")
				e.write("pwm_led", "lamp1", "LED 主灯", "brightness", "0", "关闭主灯")
				e.write("pwm_led", "lamp2", "LED 辅灯", "brightness", "0", "关闭辅灯")
			})
		})
		b.ifDo("lux > 2000", "强光刺眼：关闭遮光帘", func(c *designSuiteFlow) {
			c.write("curtain", "curtain1", "遮光帘", "action", "close", "关闭遮光帘")
		}, func(c *designSuiteFlow) {
			c.ifDo("lux < 800", "自然光偏弱：打开遮光帘", func(e *designSuiteFlow) {
				e.write("curtain", "curtain1", "遮光帘", "action", "open", "打开遮光帘")
			}, func(e *designSuiteFlow) {
				e.write("curtain", "curtain1", "遮光帘", "action", "stop", "停止遮光帘")
			})
		})
	})
	f.ifDo("temp_c > 30", "自习室温度过高", func(b *designSuiteFlow) {
		b.set("alarm", "1")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "1", "高温蜂鸣提醒")
		b.wireless("rf1", "无线串口模块", "STUDYROOM_HOT")
	}, func(b *designSuiteFlow) {
		b.set("alarm", "0")
		b.write("buzzer", "buz1", "有源蜂鸣器", "state", "0", "关闭蜂鸣器")
	})
	f.oled(1, "自习室智能光照", "")
	f.oled(2, "LUX:%d PERSON:%d", "lux, person")
	f.oled(3, "T:%dC HUM:%d", "temp_c, humi")
	f.oled(4, "MAIN:%d SUB:%d", "light_main, light_sub")
	f.log("STUDYROOM LUX=%d PERSON=%d T=%d H=%d MAIN=%d SUB=%d ALM=%d\r\n", "lux, person, temp_c, humi, light_main, light_sub, alarm")
	f.delay("1000")
	return d.finish()
}