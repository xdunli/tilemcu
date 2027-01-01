//go:build !js

package app

var presetProjectTemplateMeta = []ProjectTemplate{
	// ======================= 基础入门 =======================
	{ID: "blank", Category: TemplateCategoryBasics, Name: "空白工程", Badge: "STM32F103", Chip: "STM32F103C8T6",
		Description: "只有空白主程序画布和工程设置，适合从零搭建项目。",
		Build:       func() *Project { return buildPresetTemplateProject("blank") }},
	{ID: "blink", Category: TemplateCategoryBasics, Name: "LED 闪烁", Badge: "GPIO", Chip: "STM32F103C8T6",
		Description: "PA5 推挽输出 + 主循环翻转 LED + 500ms 延时，最小验收入门工程。",
		Build:       func() *Project { return buildPresetTemplateProject("blink") }},
	{ID: "uart", Category: TemplateCategoryBasics, Name: "UART 串口输出", Badge: "UART", Chip: "STM32F103C8T6",
		Description: "USART1 115200 初始化，主循环每秒打印一次心跳字符串。",
		Build:       func() *Project { return buildPresetTemplateProject("uart") }},
	{ID: "i2c", Category: TemplateCategoryBasics, Name: "I2C 读取传感器", Badge: "I2C", Chip: "STM32F103C8T6",
		Description: "I2C1 初始化（PB6/PB7），循环读取 0x3C 地址 0x00 寄存器并延时。",
		Build:       func() *Project { return buildPresetTemplateProject("i2c") }},
	{ID: "spi", Category: TemplateCategoryBasics, Name: "SPI 字节收发", Badge: "SPI", Chip: "STM32F103C8T6",
		Description: "SPI1 初始化（PA5/PA6/PA7/PA4），主循环交换 0xA5 并保存返回值。",
		Build:       func() *Project { return buildPresetTemplateProject("spi") }},
	{ID: "adc", Category: TemplateCategoryBasics, Name: "ADC 周期采样", Badge: "ADC", Chip: "STM32F103C8T6",
		Description: "上电先采样一次 ADC1 通道 0，再在主循环里持续采样并延时。",
		Build:       func() *Project { return buildPresetTemplateProject("adc") }},

	// ======================= 传感器与显示 =======================
	{ID: "dht11-oled", Category: TemplateCategorySensors, Name: "DHT11 温湿度 OLED 显示", Badge: "DHT11+OLED", Chip: "STM32F103C8T6",
		Description: "DHT11 单总线读取温度与湿度，SSD1306 OLED（I2C1 0x3C）分行显示，适合环境监测与传感器入门。",
		Build:       func() *Project { return buildPresetTemplateProject("dht11-oled") }},
	{ID: "oled-counter", Category: TemplateCategorySensors, Name: "OLED 计数器显示", Badge: "OLED", Chip: "STM32F103C8T6",
		Description: "SSD1306 OLED 每秒刷新一次计数值，演示变量、OLED 动态数字显示与基础循环。",
		Build:       func() *Project { return buildPresetTemplateProject("oled-counter") }},
	{ID: "ultrasonic-oled", Category: TemplateCategorySensors, Name: "HC-SR04 超声波测距 OLED 显示", Badge: "HC-SR04", Chip: "STM32F103C8T6",
		Description: "HC-SR04 超声波模块周期测距，通过 SSD1306 OLED 实时显示厘米距离。",
		Build:       func() *Project { return buildPresetTemplateProject("ultrasonic-oled") }},
	{ID: "imu-monitor", Category: TemplateCategorySensors, Name: "MPU6050 姿态监测 OLED 显示", Badge: "MPU6050", Chip: "STM32F103C8T6",
		Description: "MPU6050 通过 I2C1（0x68）读取 Pitch/Roll，SSD1306 OLED 实时显示姿态角。",
		Build:       func() *Project { return buildPresetTemplateProject("imu-monitor") }},
	{ID: "fire-alarm", Category: TemplateCategorySensors, Name: "智能防火报警系统（烟雾 + 温度 + OLED + 蜂鸣器）", Badge: "防火报警", Chip: "STM32F103C8T6",
		Description: "MQ-2 采集烟雾浓度、DHT11 采集温度、SSD1306 OLED 实时显示，烟雾或温度越限时驱动蜂鸣器报警；全部使用真实积木，开箱可编译。",
		Build:       func() *Project { return buildPresetTemplateProject("fire-alarm") }},
	{ID: "smart-irrigation", Category: TemplateCategorySensors, Name: "智能土壤湿度灌溉（土壤传感器 + 继电器 + OLED）", Badge: "智能灌溉", Chip: "STM32F103C8T6",
		Description: "FC-28 土壤湿度传感器接 ADC，湿度低于 35% 自动打开继电器水泵，OLED 实时显示湿度值。",
		Build:       func() *Project { return buildPresetTemplateProject("smart-irrigation") }},
	{ID: "multi-sensor-spi", Category: TemplateCategorySensors, Name: "多传感器通用多实例（双 DHT11 + 共享 SPI 双 MAX6675）", Badge: "多实例/共享SPI", Chip: "STM32F103C8T6",
		Description: "两个 DHT11 分别接 PA0/PA1，各自实例 dht_a/dht_b；两片 MAX6675 共享 SPI1（SCK PA5 / MISO PA6 / MOSI PA7），分别独立片选 PA4 / PB12。演示任意传感器/SPI 器件多实例独立状态、独立结果变量，以及预先新建用户变量后在积木中直接复用。",
		Build:       func() *Project { return buildPresetTemplateProject("multi-sensor-spi") }},
	{ID: "bh1750-light-oled", Category: TemplateCategorySensors, Name: "BH1750 光照监测 OLED 显示", Badge: "BH1750", Chip: "STM32F103C8T6",
		Description: "BH1750 通过 I2C1（PB6/PB7，地址 0x23）采样光照度，SSD1306 OLED 实时显示 lux 数值。",
		Build:       func() *Project { return buildPresetTemplateProject("bh1750-light-oled") }},
	{ID: "bme280-weather-oled", Category: TemplateCategorySensors, Name: "BME280 环境气象站（温度/湿度/气压 + OLED）", Badge: "BME280", Chip: "STM32F103C8T6",
		Description: "BME280 通过 I2C1（PB6/PB7，地址 0x76）采集温度、湿度、气压，SSD1306 OLED 显示温度与气压。",
		Build:       func() *Project { return buildPresetTemplateProject("bme280-weather-oled") }},
	{ID: "ds18b20-temp-oled", Category: TemplateCategorySensors, Name: "DS18B20 单总线测温 OLED 显示", Badge: "DS18B20", Chip: "STM32F103C8T6",
		Description: "DS18B20 单总线温度传感器（PA0）周期测温，SSD1306 OLED 实时显示摄氏度温度。",
		Build:       func() *Project { return buildPresetTemplateProject("ds18b20-temp-oled") }},
	{ID: "pir-security-buzzer", Category: TemplateCategorySensors, Name: "HC-SR501 人体感应报警（PIR + 蜂鸣器）", Badge: "PIR 安防", Chip: "STM32F103C8T6",
		Description: "HC-SR501 人体红外传感器（PB0）检测到有人时驱动有源蜂鸣器（PA5）报警，无人时关闭，适用于安防/迎宾提示。",
		Build:       func() *Project { return buildPresetTemplateProject("pir-security-buzzer") }},
	{ID: "rpm-meter-oled", Category: TemplateCategorySensors, Name: "槽型光耦转速表（RPM + OLED）", Badge: "转速测量", Chip: "STM32F103C8T6",
		Description: "槽型光耦/对射红外测速模块（PA0）统计脉冲并换算转速 RPM，SSD1306 OLED 实时显示转速。",
		Build:       func() *Project { return buildPresetTemplateProject("rpm-meter-oled") }},

	// ======================= 控制与执行 =======================
	{ID: "servo-sweep", Category: TemplateCategoryControl, Name: "SG90 舵机往返扫描", Badge: "SG90", Chip: "STM32F103C8T6",
		Description: "SG90 舵机接 PA6（TIM3 PWM），0~180° 每步 10° 往返摆动，演示执行器 component.write 控制。",
		Build:       func() *Project { return buildPresetTemplateProject("servo-sweep") }},
	{ID: "relay-timer", Category: TemplateCategoryControl, Name: "继电器定时开关（2 秒通断）", Badge: "继电器", Chip: "STM32F103C8T6",
		Description: "继电器模块接 PB0，主循环每 2 秒吸合/断开一次，演示开关执行器控制。",
		Build:       func() *Project { return buildPresetTemplateProject("relay-timer") }},
	{ID: "pwm-breathing", Category: TemplateCategoryControl, Name: "PWM 呼吸灯调光", Badge: "PWM", Chip: "STM32F103C8T6",
		Description: "PWM 调光 LED 接 PA6（TIM3），占空比从 0% 逐步增加到 100% 后回零，形成呼吸灯效果。",
		Build:       func() *Project { return buildPresetTemplateProject("pwm-breathing") }},
	{ID: "pwm-dynamic", Category: TemplateCategoryControl, Name: "PWM 动态调频调光（运行中改变频率/占空比）", Badge: "动态PWM", Chip: "STM32F103C8T6",
		Description: "TIM3 CH1（PA6）输出 PWM，主循环中动态调用调频调宽积木切换 1kHz/2kHz 与 10%/50%/90% 占空比。",
		Build:       func() *Project { return buildPresetTemplateProject("pwm-dynamic") }},
	{ID: "motor-speed-ramp", Category: TemplateCategoryControl, Name: "直流电机多档调速与正反转（L298N/TB6612）", Badge: "电机控制", Chip: "STM32F103C8T6",
		Description: "L298N/TB6612 直流电机接 PA6（TIM3 PWM）：30% 正转 → 70% 正转 → 50% 反转 → 刹车停止，循环演示多档调速与换向。",
		Build:       func() *Project { return buildPresetTemplateProject("motor-speed-ramp") }},
	{ID: "temp-fan-control", Category: TemplateCategoryControl, Name: "温控风扇（DHT11 超过 30℃ 自动启动）", Badge: "温控风扇", Chip: "STM32F103C8T6",
		Description: "DHT11（PA0）采集温度并在 OLED 显示；温度高于 30℃ 时吸合继电器（PB0）启动风扇，低于阈值自动关闭。",
		Build:       func() *Project { return buildPresetTemplateProject("temp-fan-control") }},
	{ID: "ultrasonic-parking-alarm", Category: TemplateCategoryControl, Name: "超声波倒车雷达报警（HC-SR04 + 蜂鸣器）", Badge: "倒车雷达", Chip: "STM32F103C8T6",
		Description: "HC-SR04 超声波（PA0）周期测距，距离小于 20cm 时驱动蜂鸣器（PA5）报警，适用于倒车雷达/液位逼近提示。",
		Build:       func() *Project { return buildPresetTemplateProject("ultrasonic-parking-alarm") }},
	{ID: "key-button-events", Category: TemplateCategoryControl, Name: "独立按键事件（消抖 + 短按/长按/双击 + 组合键）", Badge: "按键状态机", Chip: "STM32F103C8T6",
		Description: "两个独立按键 PA0/PA1 独立消抖：PA0 短按翻转 LED（PA5），长按串口提示，PA0+PA1 同时按下输出组合键状态；非阻塞扫描，主循环 10ms 轮询。",
		Build:       func() *Project { return buildPresetTemplateProject("key-button-events") }},

	// ======================= 通信与无线 =======================
	{ID: "lora", Category: TemplateCategoryWireless, Name: "LoRa 点对点收发", Badge: "Ra-01", Chip: "STM32F103C8T6",
		Description: "初始化 Ra-01（SPI1）与调试串口，循环接收 LoRa 数据并回发心跳。",
		Build:       func() *Project { return buildPresetTemplateProject("lora") }},
	{ID: "lora-cad-wakeup", Category: TemplateCategoryWireless, Name: "LoRa CAD 低功耗无线唤醒", Badge: "Ra-01SC", Chip: "STM32F103C8T6",
		Description: "Ra-01SC（LLCC68）周期信道活动检测（CAD）：MCU 与射频大部分时间休眠，检测到 LoRa 前导码后自动进入接收并翻转唤醒指示引脚。",
		Build:       func() *Project { return buildPresetTemplateProject("lora-cad-wakeup") }},
	{ID: "lora-channel-keepalive", Category: TemplateCategoryWireless, Name: "LoRa 信道保活（CAD 信道活动检测 + 串口状态 + 低功耗唤醒）", Badge: "信道保活", Chip: "STM32F103C8T6",
		Description: "Ra-01SC（LLCC68，470.5MHz BW125 SF9 CR4/5 20dBm）每轮深睡眠 5 秒后执行 2 秒 CAD 信道活动检测；检测到前导码输出状态并单次接收、翻转 LED，信道空闲继续下一轮休眠，每个步骤串口输出状态。",
		Build:       func() *Project { return buildPresetTemplateProject("lora-channel-keepalive") }},
	{ID: "lora-multi-poll", Category: TemplateCategoryWireless, Name: "多路 LoRa 轮询收发（共享 SPI / 独立 CS / 独立 CAD）", Badge: "3×Ra-01SC", Chip: "STM32F103C8T6",
		Description: "三个 Ra-01SC 共用 SPI1（PA5/PA6/PA7），分别用 PA4/PB12/PB13 片选；轮询执行三路 CAD，检测结果分别保存到 cad_a/cad_b/cad_c，各自判断并独立发送不同数据。",
		Build:       func() *Project { return buildPresetTemplateProject("lora-multi-poll") }},
	{ID: "uwb", Category: TemplateCategoryWireless, Name: "UWB 周期测距", Badge: "BU03", Chip: "STM32F103C8T6",
		Description: "初始化 BU03 UWB 模块（USART1），主循环触发测距并将距离写入 distance_mm。",
		Build:       func() *Project { return buildPresetTemplateProject("uwb") }},
	{ID: "esp8266-at-wifi", Category: TemplateCategoryWireless, Name: "ESP8266 AT 联网与 TCP 上报", Badge: "ESP-01S", Chip: "STM32F103C8T6",
		Description: "USART2 连接 ESP-01S（AT 固件），上电发送 AT、连接 WiFi、建立 TCP 连接，主循环每 5 秒发送一次心跳数据。",
		Build:       func() *Project { return buildPresetTemplateProject("esp8266-at-wifi") }},
	{ID: "esp8266-mqtt-publish", Category: TemplateCategoryWireless, Name: "ESP8266 AT MQTT 状态上报", Badge: "AT+MQTT", Chip: "STM32F103C8T6",
		Description: "USART2 连接 ESP-01S（AT 固件）：上电测试 AT、连接 WiFi，主循环每 5 秒通过 AT MQTT 发布一次状态消息到 tilemcu/status。",
		Build:       func() *Project { return buildPresetTemplateProject("esp8266-mqtt-publish") }},

	// ======================= 信号与测量 =======================
	{ID: "waveform-generator", Category: TemplateCategorySignal, Name: "波形发生器（正弦/余弦/方波/三角/锯齿/傅里叶合成）", Badge: "DDS/PWM-DAC", Chip: "STM32F103C8T6",
		Description: "TIM3 CH1（PA6）20kHz PWM 载波 + DDS 查表/傅里叶合成 100Hz/200Hz 正弦波，运行中动态调频调幅；外接 RC 低通滤波后得到模拟波形。",
		Build:       func() *Project { return buildPresetTemplateProject("waveform-generator") }},
	{ID: "fourier-synthesis", Category: TemplateCategorySignal, Name: "傅里叶级数波形合成（自定义谐波系数）", Badge: "傅里叶级数", Chip: "STM32F103C8T6",
		Description: "用自定义傅里叶谐波系数积木设置 n=1/3/5 正弦系数，实时合成近似方波，可自由修改各次谐波系数改变波形。",
		Build:       func() *Project { return buildPresetTemplateProject("fourier-synthesis") }},
	{ID: "oscilloscope-oled", Category: TemplateCategorySignal, Name: "简易示波器（ADC 采集 + 测量 + FFT + OLED 波形）", Badge: "示波器", Chip: "STM32F103C8T6",
		Description: "ADC1 CH0 以 10kHz 采集 128 点波形，测量峰峰值/频率，FFT 求基波频率/幅度/THD，SSD1306 OLED 实时绘制波形并串口输出 CSV。",
		Build:       func() *Project { return buildPresetTemplateProject("oscilloscope-oled") }},
	{ID: "power-meter", Category: TemplateCategorySignal, Name: "功耗仪（双通道 ADC 电压/电流/功率/电能）", Badge: "功耗仪", Chip: "STM32F103C8T6",
		Description: "ADC1 CH0/CH1 同步采集电压电流，计算 Vrms/Irms、有功/视在功率、功率因数、频率并累计电能，支持 mV/A 换算与电流零点偏置。",
		Build:       func() *Project { return buildPresetTemplateProject("power-meter") }},
	{ID: "adc-threshold-alarm", Category: TemplateCategorySignal, Name: "ADC 阈值报警（模拟量越限驱动蜂鸣器）", Badge: "ADC 报警", Chip: "STM32F103C8T6",
		Description: "ADC1 通道 0 周期采样（旋钮/光敏/热敏等模拟传感器），采样值超过 2048 时驱动 PA5 蜂鸣器报警，否则关闭。",
		Build:       func() *Project { return buildPresetTemplateProject("adc-threshold-alarm") }},

	// ======================= 综合项目 =======================
	{ID: "cooperative-timeslice", Category: TemplateCategoryProjects, Name: "非阻塞多任务时间片（millis 协作调度）", Badge: "millis", Chip: "STM32F103C8T6",
		Description: "不用 delay 卡死 CPU：用 time.millis 读取毫秒计时，分别以 500ms 翻转 LED、1000ms 串口打印心跳，多个任务在同一主循环里并行推进。",
		Build:       func() *Project { return buildPresetTemplateProject("cooperative-timeslice") }},
	{ID: "chemical-lab-mq-box", Category: TemplateCategoryProjects, Name: "化学实验贮运箱：9 路 MQ 气体监测 + SSD1306 OLED 轮播 + 超限蜂鸣报警", Badge: "化学贮运箱", Chip: "STM32F103C8T6",
		Description: "化学实验室/贮运箱多气体监测：MQ-2(PA0)、MQ-3(PA1)、MQ-4(PA2)、MQ-5(PA3)、MQ-6(PA4)、MQ-7(PA5)、MQ-8(PA7)、MQ-9(PB0)、MQ-135(PB1) 九路 ADC 实时采集；SSD1306 OLED 128x64（I2C1 PB6/PB7）16x16 字体三页每 2 秒轮播全部读数；任一气体超限时 PA6 有源蜂鸣器报警。",
		Build:       func() *Project { return buildPresetTemplateProject("chemical-lab-mq-box") }},
	{ID: "edible-fungi-control", Category: TemplateCategoryProjects, Name: "食用菌生长环境智能控制系统（DHT11/JW01/BH1750/氧气/土壤/MQ-135 + 模糊PID）", Badge: "食用菌控制", Chip: "STM32F103C8T6",
		Description: "按指定引脚搭建：DHT11 PA11、JW01 CO2 USART3(PB10/PB11)、BH1750FVI I2C1(PB6/PB7)、电化学氧气 KE-25 PB1、电容式土壤 PA0、水位 PB0、MQ-135 PA3；5 路模糊 PID 控制风扇 PA6、两档加热 PA5/PA7、雾化加湿 PA4、遮光帘 PA8/PA1/PA2、水泵 PB8（水位互锁）；USART1(PA9/PA10) 周期上报 $F 遥测帧和 $A 告警帧。",
		Build:       func() *Project { return buildPresetTemplateProject("edible-fungi-control") }},
	{ID: "dist-greenhouse-slave", Category: TemplateCategoryProjects, Name: "分布式温室系统 · 从机 A/B（F103C8T6 + AHT20/光照/土壤/火焰/OLED/nRF24）", Badge: "温室从机", Chip: "STM32F103C8T6",
		Description: "分布式温室环境监测与语音预警系统从机（A/B 棚通用，节点号变量 node_id 默认 1，复制工程后仅改该变量为 2 即 B 棚）：AHT20 温湿度(I2C1 PB6/PB7)、光敏(PA0)、YL-69 土壤(PA1)、火焰(PA2)、SSD1306 OLED 四行显示，nRF24L01(SPI1 PA5/PA7/PA6 CS PA4 CE PB0) 2 秒可靠帧上报（CRC16/ACK/重试/失联判断）。",
		Build:       func() *Project { return buildPresetTemplateProject("dist-greenhouse-slave") }},
	{ID: "dist-charging-slave", Category: TemplateCategoryProjects, Name: "分布式充电间系统 · 从机 A/B（F103C8T6 + AHT20/MQ-2/火焰/对射红外/OLED/nRF24）", Badge: "充电间从机", Chip: "STM32F103C8T6",
		Description: "分布式充电间环境与安全监测系统从机（A/B 区通用，节点号变量 node_id 默认 1，复制工程后仅改该变量为 2 即 B 区）：AHT20(B6/B7)、MQ-2 烟雾(PA0)、火焰(PA1)、对射式红外人员(PB12)、OLED 四行状态显示，nRF24L01 2 秒可靠上报；MQ-2 上电 3 分钟预热标记，连续 5 次无 ACK 提示主机失联。",
		Build:       func() *Project { return buildPresetTemplateProject("dist-charging-slave") }},
	{ID: "dist-greenhouse-master", Category: TemplateCategoryProjects, Name: "分布式温室系统 · F407VET6 主机（ST7789 四页彩屏/MAX98357/TF 卡/编码器/JSON 网关）", Badge: "温室主机", Chip: "STM32F407VET6",
		Description: "分布式温室系统主机（值班室）：共享 SPI1 接 ST7789 240x320 彩屏与 nRF24L01，SHT20 室温(I2C1)、TF 卡(SPI2) 历史 CSV/语音槽、MAX98357 I2S 语音、EC11 编码器+按键；四页彩屏：总览/曲线/历史/设置，两棚数据汇聚、棚间温差、超限标红语音播报按天存 CSV，五个队列解耦任务，UART1 输出汇总 JSON 给 ESP32-C3 网关（网关为扩展功能）。",
		Build:       func() *Project { return buildPresetTemplateProject("dist-greenhouse-master") }},
	{ID: "dist-charging-master", Category: TemplateCategoryProjects, Name: "分布式充电间系统 · F407VET6 主机（ST7789 四页彩屏/分级告警语音/TF 卡/编码器/JSON 网关）", Badge: "充电间主机", Chip: "STM32F407VET6",
		Description: "分布式充电间系统主机（门卫室）：共享 SPI1 接 ST7789 240x320 彩屏与 nRF24L01，SHT20 室温(I2C1)、TF 卡(SPI2) 每 5 分钟记录并立即同步、MAX98357 语音、EC11 编码器+按键；四页彩屏：总览/曲线/历史/设置，两区分级阈值（预警短提示音、告警语音重复、明火最高级，有人优先疏散语音、无人仅屏幕+远程），五个队列解耦任务，UART1 汇总 JSON 给 ESP32-C3 网关（网关为扩展功能）。",
		Build:       func() *Project { return buildPresetTemplateProject("dist-charging-master") }},
	{ID: "dual-tds-level-monitor", Category: TemplateCategoryProjects, Name: "双路 TDS + YW01 液位监测仪（OLED/满水声光报警/按键静音/双串口遥测）", Badge: "双路TDS液位", Chip: "STM32F103C8T6",
		Description: "复刻 STM32F103C8T6 双路 TDS + YW01 液位工程：USART3(PB10/PB11,9600) 每秒发送 A0 00 00 00 00 A0 并解析 AA..AB 11 字节帧得到 TDS1/TDS2 ppm 与 TEMP1/TEMP2(×100)；PA1(ADC1_CH1) 读取 YW01 液位并按 145~245 校准为 0~100%；SSD1306 OLED(I2C1 PB6/PB7,0x3C) 显示 TEMP1/TEMP2/TDS1/TDS2；满水 100% 点亮 PB5 满水灯、PB1 低电平蜂鸣器报警，PA0 按键消抖静音且水位下降自动解除；USART2(PA2/PA3,9600) 每秒输出 TEMPA/TEMPB/TDSA/TDSB/LEVEL，USART1(PA9/PA10,115200) 输出 TDS 查询命令调试日志。",
		Build:       func() *Project { return buildPresetTemplateProject("dual-tds-level-monitor") }},
	{ID: "water-quality-box", Category: TemplateCategoryProjects, Name: "水质监测盒（DS18B20/浊度/pH/TDS/光敏/人体 + OLED 16x16 三行分页）", Badge: "水质监测盒", Chip: "STM32F103C8T6",
		Description: "复刻 Keil 水质监测盒：DS18B20 水温(PB1)、浊度(PA6/ADC1_CH6)、pH(PA7/ADC1_CH7)、TDS(PA5/ADC1_CH5)、光敏(PA0/ADC1_CH0)、人体感应(PA1)；SSD1306 OLED 128x64(I2C1 PB6/PB7) 使用 16x16 字库分两页居中显示，每页三行：第 1 页水温/TDS/浊度，第 2 页 pH/光照/人体，500ms 采样周期下每 6 次刷新（约 3 秒）自动切页；按原工程公式换算并做滑动均值，无人且光照<=25 自动息屏、光照<60 正常显示(月)、>=60 反色显示(日)；USART2(PA2/PA3,9600) 每 500ms 输出 WD+TDS+ZD+PH 遥测帧。",
		Build:       func() *Project { return buildPresetTemplateProject("water-quality-box") }},
	{ID: "greenhouse-control", Category: TemplateCategoryProjects, Name: "智能温室大棚（指定引脚：DHT11/CO2/光照/土壤/水位/空气质量 + 风扇/加热/加湿/水泵/遮光帘/无线）", Badge: "温室控制", Chip: "STM32F103C8T6",
		Description: "按给定引脚接线：DHT11 PA11、CO2 PB10/PB11(USART3)、BH1750 PB6/PB7(I2C1)、风扇 PA6、遮光帘 PA8/PA1/PA2、加热 PA5/PA7、无线 PA9/PA10(USART1)、土壤 PA0、水位 PB0、加湿 PA4、水泵 PB8、空气质量 PA3；自动控制风扇/加热/加湿/水泵/遮光帘并支持无线告警。",
		Build:       func() *Project { return buildPresetTemplateProject("greenhouse-control") }},
	{ID: "charging-zone-gas-warning", Category: TemplateCategoryProjects, Name: "充电区气体热失控预警", Badge: "热失控预警", Chip: "STM32F103C8T6",
		Description: "充电区多气体热失控预警完整原生积木工程：MQ-7 CO(PA1)、MQ-135 VOC(PA4)、MQ-2 烟雾(PA5)、火焰(PA6)、DHT11 温湿度(PA0) 与 PIR(PB0) 采集及温湿度补偿；OLED(I2C1 PB6/PB7) 四页面显示；5 按键(PA8/PA11/PA12/PB1/PB8) 设阈值、上下加减、确认/消音、布防撤防；蜂鸣器(PB12)+LED(PB13) 三级声光报警；继电器(PB9/PB11)+水泵(PB10)+风扇(PA7) 喷淋降温/通风稀释；ESP-01S(USART2 PA2/PA3) 与 APP 双向通信上报 JSON 并接收阈值/布防/消音/手动控制命令。",
		Build:       func() *Project { return buildPresetTemplateProject("charging-zone-gas-warning") }},
	{ID: "data-logger-uart", Category: TemplateCategoryProjects, Name: "串口数据记录仪（ADC 每秒 CSV 输出）", Badge: "数据记录", Chip: "STM32F103C8T6",
		Description: "ADC1 通道 0 每秒采样一次，经 USART1（PA9/PA10，115200）按 CSV 行格式输出到串口，便于串口助手/上位机记录数据。",
		Build:       func() *Project { return buildPresetTemplateProject("data-logger-uart") }},
	{ID: "water-level-pump", Category: TemplateCategoryProjects, Name: "水箱液位自动补水（水位传感器 + 继电器 + OLED）", Badge: "液位控制", Chip: "STM32F103C8T6",
		Description: "水位传感器（PA0 ADC）实时采集液位百分比并在 OLED 显示；液位低于 30% 时继电器（PB0）启动水泵补水，否则停止。",
		Build:       func() *Project { return buildPresetTemplateProject("water-level-pump") }},
	{ID: "smart-home-hub", Category: TemplateCategoryProjects, Name: "智能家居中枢（温湿度 + 光照 + OLED + 风扇 + 串口上报）", Badge: "智能家居", Chip: "STM32F103C8T6",
		Description: "综合智能家居示例：DHT11（PA0）温湿度 + BH1750（I2C1）光照 + SSD1306 OLED 显示，温度超过 28℃ 自动启动风扇继电器（PB0），并通过 USART1 周期上报状态。",
		Build:       func() *Project { return buildPresetTemplateProject("smart-home-hub") }},
	{ID: "keypad-password-lock", Category: TemplateCategoryProjects, Name: "4×3 矩阵键盘密码锁（去抖 + 短按事件 + 串口 + 开锁指示）", Badge: "矩阵键盘", Chip: "STM32F103C8T6",
		Description: "矩阵键盘行 PB0~PB3、列 PB4~PB6，非阻塞逐行扫描与消抖；短按事件把按键编号依次拼成 4 位密码，等于 1234 时点亮 PA5 开锁指示灯，超过 4 位自动清零重输。",
		Build:       func() *Project { return buildPresetTemplateProject("keypad-password-lock") }},
	// ======================= Keil 工程复刻 =======================
	{ID: "stc32g-smart-locker", Category: TemplateCategoryProjects, Name: "STC32G 智能储物柜 DWQBOX（六路锁控 + OLED + DHT11 + 光照 + 串口）", Badge: "智能储物柜", Chip: "STC32G12K128",
		Description: "复刻 STC32G12K128 智能储物柜 DWQBOX 工程：P0.2/P0.3 软件 I2C 驱动 SSD1306 OLED 中文显示状态/光照/温湿度并按光照<2000 反色；P0.1 DHT11；P1.3 ADC 光照取 4095-采样值；6 路双线脉冲锁控 P1.7/P2.0、P1.6/P2.1、P1.5/P2.2、P1.4/P2.3、P1.1/P2.6、P1.0/P2.7 六步时序循环，P5.4 门磁到位触发锁定 5s；USART1 P3.6/P3.7 19200 接收 0~7 命令（1~6 开柜、7 翻转 P6.6 指示灯、0 置蓝牙标志），每秒发送 W%02d%dS%02d%dG%04d 遥测帧。原工程 TM1650 仅初始化未写入显示且与 P1.4/P1.5 锁控复用，模板未启用冲突段码管。",
		Build:       func() *Project { return buildPresetTemplateProject("stc32g-smart-locker") }},
	// ======================= 视觉与串口屏复刻 =======================
	{ID: "monocular-range-maixcam-tjc", Category: TemplateCategoryProjects, Name: "MaixCam 单目测距 + STM32 + 陶晶驰 TJC 串口屏（视觉测距复刻）", Badge: "MaixCam+TJC", Chip: "STM32F103C8T6",
		Description: "复刻 monocular-ranging-maixcam-stm32-tjc-screen 工程：MaixCam 通过 USART1（PA9/PA10，115200）发送 `$D:距离×100,W:宽,H:高#` 测距帧；STM32F103C8T6 用原生帧解析积木跨调用缓存拆包/粘包并过滤乱码；USART2（PA2/PA3，115200）驱动陶晶驰 TJC 串口屏刷新 t2 模式文本、x0 虚拟浮点距离、n0 数字距离及 p0 图片；PC13 LED 与 PB4/PB5/PB8/PB9 四个按键实现开关灯、切换图片和刷新距离。",
		Build:       func() *Project { return buildPresetTemplateProject("monocular-range-maixcam-tjc") }},
	{ID: "mecanum-wheel-car-ble-voice-stm32", Category: TemplateCategoryProjects, Name: "四轮小车（BLE 蓝牙 + SU-03T 离线语音 + HC-SR04 自动避障）STM32F407 工程复刻", Badge: "麦克纳姆轮小车", Chip: "STM32F407VET6",
		Description: "复刻 mecanum-wheel-car-ble-voice-stm32：STM32F407VET6，TIM3 四路 PWM（PA6/PA7/PB0/PB1）+ 8 路方向脚（PE4/PE5、PE3/PE2、PD12/PD13、PD14/PD15）+ 使能 PC4；PB13 LED；HC-SR04 TRIG PD11/ECHO PD10 自动避障 6 步巡逻；USART1 PA9/PA10 调试回显；USART3 PD8/PD9（使能 PB15）蓝牙 AT 初始化与 G/B/L/R/P/D/U/O/I/S/A 指令；UART4 PC10/PC11（使能 PC12，9600）SU-03T 语音指令。全部使用原生积木，不依赖 C 自定义块。",
		Build:       func() *Project { return buildPresetTemplateProject("mecanum-wheel-car-ble-voice-stm32") }},
	{ID: "remote-car-line-track-obstacle-avoid-temperature-stc32g", Category: TemplateCategoryProjects, Name: "STC32G 红外循迹+HC-SR04避障+DS18B20测温小车（开源工程复刻）", Badge: "循迹避障小车", Chip: "STC32G12K128",
		Description: "复刻 remote-car-line-track-obstacle-avoid-temperature-stc32g 开源工程：STC32G12K128 差速小车，UART1（P3.6/P3.7，19200）单字节遥控 0x01~0x14；L298N 方向脚 P1.4~P1.7 由 Timer4 中断 40Hz 软件 PWM 多档调速（20/40/60/80/100）；P3.2/P0.6 两路红外循迹；HC-SR04（TRIG P1.3/ECHO P4.0）自动避障；DS18B20（P4.7）测温；P0.1 ADC 通道9 电压采集；SSD1306 OLED 128x64 软件 I2C（SCL P4.5/SDA P4.4）4 行显示；P4.2/P4.3 转向灯、P4.1 蜂鸣器；每秒 UART1 发送 12 位 ASCII 遥测帧。全部使用 TileMCU 原生积木，无 C 自定义降级块。",
		Build: func() *Project {
			return buildPresetTemplateProject("remote-car-line-track-obstacle-avoid-temperature-stc32g")
		}},
}

func blockDescription(def *BlockDef) string {
	if def == nil {
		return ""
	}
	return def.Description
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
