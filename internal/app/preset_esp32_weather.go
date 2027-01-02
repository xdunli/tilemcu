//go:build !js

package app

// buildESP32WeatherTemplate 复刻 esp32 + LVGL 实时天气桌面摆件工程：
// WiFi STA → ip-api 定位 → TileMCU 天气接口（服务端代理）→ cJSON 解析 → LVGL 240x240 三标签天气卡片。
func buildESP32WeatherTemplate() *Project {
	p := NewProject("esp32-lvgl-seniverse-weather", "ESP32-S3")
	p.Description = "基于 ESP32-S3 + ESP-IDF + LVGL 8.3 的实时天气桌面显示摆件：ST7789 240×240 SPI 屏，WiFi STA 连接热点，先请求 ip-api 定位，再请求 TileMCU 天气接口，用 cJSON 解析城市、温度与更新时间，LVGL 显示天气卡片、时间、温度与中文城市名。"
	p.Settings.TargetPlatform = "makefile"

	main := p.Main()
	addBlock := func(typ, label string, x, y float32, params map[string]string) *Block {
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
	link := func(from *Block, fromPort string, to *Block, toPort string) {
		if from == nil || to == nil {
			return
		}
		p.AddEdge(main, from.ID, fromPort, to.ID, toPort)
	}
	chain := func(fromPort string, bs ...*Block) {
		for i := 0; i+1 < len(bs); i++ {
			if bs[i] == nil || bs[i+1] == nil {
				continue
			}
			port := "out"
			if i == 0 && fromPort != "" {
				port = fromPort
			}
			link(bs[i], port, bs[i+1], "in")
		}
	}

	p.AddVariable("wifi_ok", "int", "0", "WiFi STA 连接结果 1=成功 0=失败")
	p.AddVariable("location_ok", "int", "0", "ip-api 定位请求结果 1=成功")
	p.AddVariable("weather_ok", "int", "0", "TileMCU 天气接口请求结果 1=成功")
	p.AddVariable("weather_ready", "int", "0", "天气数据已解析，等待 LVGL 主循环刷新")

	// ---------------- 联网与天气数据获取 ----------------
	wifi := addBlock("wifi.sta_connect", "连接 WiFi（ESP32-S3 STA）", 40, 40, map[string]string{
		"ssid": "YOUR_WIFI_SSID", "password": "YOUR_WIFI_PASSWORD", "timeout_ms": "20000", "variable": "wifi_ok",
	})
	wifiIf := addBlock("flow.if", "WiFi 已连接？", 300, 40, map[string]string{
		"condition": "wifi_ok == 1",
	})
	waitNet := addBlock("flow.delay", "等待 DHCP / 网络稳定 2 秒", 560, 40, map[string]string{
		"ms": "2000",
	})
	locationHTTP := addBlock("http.request", "POST ip-api 获取城市", 560, 150, map[string]string{
		"method": "POST", "url": "http://ip-api.com/json/?lang=en", "body": "",
		"timeout_ms": "10000", "save_to": "location_resp", "variable": "location_ok",
	})
	locationIf := addBlock("flow.if", "定位请求成功？", 560, 260, map[string]string{
		"condition": "location_ok == 1",
	})
	parseIPCitu := addBlock("json.get_string", "解析 ip-api city → ip_city", 820, 260, map[string]string{
		"json": "location_resp", "path": "city", "save_to": "ip_city",
		"after": "", "until": "", "variable": "json_ok",
	})
	weatherHTTP := addBlock("http.request", "POST TileMCU 天气实时接口", 820, 370, map[string]string{
		"method": "POST",
		"url":    "https://api.tilemcu.com/api/weather/now?location=maoming&language=zh-Hans&unit=c",
		"body":   "", "timeout_ms": "10000", "save_to": "weather_resp", "variable": "weather_ok",
	})
	weatherIf := addBlock("flow.if", "天气请求成功？", 820, 480, map[string]string{
		"condition": "weather_ok == 1",
	})
	parseCity := addBlock("json.get_string", "解析城市 results[0].location.name → city", 1080, 480, map[string]string{
		"json": "weather_resp", "path": "results.0.location.name", "save_to": "city",
		"after": "", "until": "", "variable": "json_ok",
	})
	parseTemp := addBlock("json.get_string", "解析实时温度 results[0].now.temperature → temperature", 1080, 590, map[string]string{
		"json": "weather_resp", "path": "results.0.now.temperature", "save_to": "temperature",
		"after": "", "until": "", "variable": "json_ok",
	})
	parseTime := addBlock("json.get_string", "解析更新时间 last_update，截取 T 与 + 之间 → time_text", 1080, 700, map[string]string{
		"json": "weather_resp", "path": "results.0.last_update", "save_to": "time_text",
		"after": "T", "until": "+", "variable": "json_ok",
	})
	markReady := addBlock("flow.set", "标记天气数据就绪 weather_ready = 1", 1080, 810, map[string]string{
		"variable": "weather_ready", "value": "1",
	})

	link(wifi, "out", wifiIf, "in")
	chain("true", wifiIf, waitNet, locationHTTP, locationIf)
	link(locationIf, "true", parseIPCitu, "in")
	chain("out", parseIPCitu, weatherHTTP, weatherIf)
	link(weatherIf, "true", parseCity, "in")
	chain("out", parseCity, parseTemp, parseTime, markReady)

	// ---------------- LVGL 屏幕与主循环 ----------------
	lvglInit := addBlock("lvgl.init", "ST7789 240×240 + LVGL（SPI3）", 40, 420, map[string]string{
		"width": "240", "height": "240", "spi_host": "SPI3",
		"sck": "GPIO12", "mosi": "GPIO13", "cs": "GPIO46",
		"dc": "GPIO10", "rst": "GPIO42", "bl": "GPIO3",
		"pclk_khz": "80000", "gap_x": "80", "gap_y": "0",
		"invert": "开启", "swap_xy": "开启", "mirror_x": "开启", "mirror_y": "关闭",
		"buf_lines": "20",
	})
	delayScreen := addBlock("flow.delay", "等待屏幕与 LVGL 启动 2 秒", 300, 420, map[string]string{
		"ms": "2000",
	})
	bg := addBlock("lvgl.image", "绘制天气卡片背景与云朵图标", 300, 530, map[string]string{
		"name": "weather_bg", "asset": "weather-card-240x240", "x": "0", "y": "0",
	})
	timeLabel := addBlock("lvgl.label", "创建时间标签 time_label（00:00）", 300, 640, map[string]string{
		"name": "time_label", "text": "00:00", "x": "95", "y": "15",
		"font": "montserrat_14", "color": "0xFFFFFF", "bg_color": "0x40A5F5",
		"bg_opa": "39", "pad": "0",
	})
	weatherLabel := addBlock("lvgl.label", "创建温度标签 weather_label（25°C）", 300, 750, map[string]string{
		"name": "weather_label", "text": "25°C", "x": "90", "y": "85",
		"font": "montserrat_48", "color": "0xFFFFFF", "bg_color": "0x40A5F5",
		"bg_opa": "39", "pad": "0",
	})
	cityLabel := addBlock("lvgl.label", "创建城市标签 city_label（茂名市）", 300, 860, map[string]string{
		"name": "city_label", "text": "茂名市", "x": "90", "y": "195",
		"font": "custom_cjk32", "color": "0xFFFFFF", "bg_color": "0x40A5F5",
		"bg_opa": "39", "pad": "0",
	})
	loop := addBlock("flow.loop", "主循环（LVGL 每 2 秒刷新）", 560, 860, map[string]string{
		"condition": "1",
	})
	readyIf := addBlock("flow.if", "天气数据就绪？", 820, 860, map[string]string{
		"condition": "weather_ready == 1",
	})
	updateWeather := addBlock("lvgl.label_set", "更新温度标签 weather_label", 1080, 860, map[string]string{
		"name": "weather_label", "text": "%s°C", "args": "temperature",
	})
	updateCity := addBlock("lvgl.label_set", "更新城市标签 city_label", 1080, 970, map[string]string{
		"name": "city_label", "text": "%s", "args": "city",
	})
	updateTime := addBlock("lvgl.label_set", "更新时间标签 time_label", 1080, 1080, map[string]string{
		"name": "time_label", "text": "%s", "args": "time_text",
	})
	clearReady := addBlock("flow.set", "清除就绪标志 weather_ready = 0", 1080, 1190, map[string]string{
		"variable": "weather_ready", "value": "0",
	})
	loopDelay := addBlock("flow.delay", "循环延时 2 秒", 820, 1080, map[string]string{
		"ms": "2000",
	})

	link(wifiIf, "next", lvglInit, "in")
	chain("out", lvglInit, delayScreen, bg, timeLabel, weatherLabel, cityLabel, loop)
	link(loop, "body", readyIf, "in")
	chain("true", readyIf, updateWeather, updateCity, updateTime, clearReady)
	link(readyIf, "next", loopDelay, "in")

	p.NormalizeVariables()
	return p
}

func init() {
	presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
		ID:          "pro-esp32-lvgl-seniverse-weather",
		Name:        "ESP32 实时天气 LVGL 桌面天气屏（ESP-IDF + ST7789 + WiFi + HTTP + cJSON）",
		Category:    TemplateCategoryProjects,
		Badge:       "LVGL天气屏",
		Chip:        "ESP32-S3",
		Description: "复刻 lvgl-seniverse-weather-screen-esp32 工程：ESP32-S3 + ESP-IDF 原生块，ST7789 240×240（SPI3：SCK GPIO12 / MOSI GPIO13 / CS GPIO46 / DC GPIO10 / RST GPIO42 / BL GPIO3，偏移 80,0，反色+XY交换+X镜像）；WiFi STA 连接后调用 ip-api 定位与 TileMCU 天气接口，cJSON 解析城市/温度/更新时间，LVGL 8.3 显示天气卡片背景与时间、温度、城市三标签；导出为完整 ESP-IDF CMake 工程（含 LVGL 8.3.11、esp_lvgl_port 1.4.0、sdkconfig.defaults 与 idf.py 构建脚本）。",
		Build:       presetJSONBuilder("pro-esp32-lvgl-seniverse-weather"),
	})
}
