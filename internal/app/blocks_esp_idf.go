package app

import (
	"fmt"
	"strings"
)

// buildESPIDFBlockDefs exposes native Espressif WiFi / HTTP / cJSON / LVGL
// blocks. The portable build maps them to host stubs, while ESP32 exports
// implement them on ESP-IDF.
func buildESPIDFBlockDefs() []*BlockDef {
	ioIn, ioOut := inOut()
	defs := []*BlockDef{}
	add := func(d *BlockDef) {
		if d.Accent == "" {
			d.Accent = "green"
		}
		defs = append(defs, d)
	}

	add(&BlockDef{
		Type: "wifi.sta_connect", Name: "WiFi STA 连接（ESP-IDF）", Category: CatPeripheral,
		Description: "初始化 NVS、网络接口和事件循环并连接 WiFi；等待连接成功，结果变量为 1 表示已连接、0 表示失败或超时。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "ssid", Label: "WiFi 名称 (SSID)", Kind: "text", Default: "YOUR_WIFI_SSID"},
			{Key: "password", Label: "WiFi 密码", Kind: "text", Default: "YOUR_WIFI_PASSWORD"},
			{Key: "timeout_ms", Label: "连接超时 (ms)", Kind: "number", Default: "20000"},
			{Key: "variable", Label: "结果变量（1=已连接）", Kind: "variable", Default: "wifi_ok"},
		},
		CodeTemplate: "wifi_ok = tile_wifi_sta_connect(ssid, password, timeout_ms);",
	})

	add(&BlockDef{
		Type: "http.request", Name: "HTTP 请求（ESP-IDF）", Category: CatPeripheral,
		Description: "使用 ESP HTTP Client 发起 HTTP/HTTPS 请求，把响应正文写入缓冲区；结果变量为 1 表示 HTTP 2xx 成功。支持 HTTPS 证书包与 chunked 响应。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "method", Label: "方法", Kind: "select", Default: "POST", Options: []string{"POST", "GET"}},
			{Key: "url", Label: "请求 URL", Kind: "text", Default: "http://ip-api.com/json/?lang=en", Important: true},
			{Key: "body", Label: "请求正文 (POST)", Kind: "text", Default: ""},
			{Key: "timeout_ms", Label: "超时 (ms)", Kind: "number", Default: "10000"},
			{Key: "save_to", Label: "响应缓冲区", Kind: "text", Default: "http_resp"},
			{Key: "variable", Label: "结果变量（1=成功）", Kind: "variable", Default: "http_ok"},
		},
		CodeTemplate: "http_ok = tile_http_request(method, url, body, timeout_ms, http_resp, sizeof(http_resp));",
	})

	add(&BlockDef{
		Type: "json.get_string", Name: "JSON 取字符串（cJSON）", Category: CatPeripheral,
		Description: "按点/下标路径（如 results.0.now.temperature 或 results[0].location.name）读取 JSON 字符串或数字文本；可选只保留标记 after 之后、until 之前的内容。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "json", Label: "JSON 缓冲区", Kind: "text", Default: "weather_resp"},
			{Key: "path", Label: "字段路径", Kind: "text", Default: "results.0.location.name", Important: true},
			{Key: "save_to", Label: "保存到字符串缓冲区", Kind: "text", Default: "city"},
			{Key: "after", Label: "截取标记之后（可选）", Kind: "text", Default: ""},
			{Key: "until", Label: "截取标记之前（可选）", Kind: "text", Default: ""},
			{Key: "variable", Label: "结果变量（1=找到）", Kind: "variable", Default: "json_ok"},
		},
		CodeTemplate: "json_ok = tile_json_get_string(json, path, out, sizeof(out), after, until);",
	})

	add(&BlockDef{
		Type: "json.get_number", Name: "JSON 取整数（cJSON）", Category: CatPeripheral,
		Description: "按路径读取 JSON 数字字段并四舍五入保存到整数变量。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "json", Label: "JSON 缓冲区", Kind: "text", Default: "weather_resp"},
			{Key: "path", Label: "字段路径", Kind: "text", Default: "results.0.now.temperature"},
			{Key: "variable", Label: "结果变量", Kind: "variable", Default: "temperature_int"},
		},
		CodeTemplate: "temperature_int = tile_json_get_number(json, path);",
	})

	add(&BlockDef{
		Type: "lvgl.init", Name: "LVGL 彩屏初始化（ESP-IDF ST7789）", Category: CatPeripheral,
		Description: "初始化 SPI ST7789 240×240 面板、背光与 esp_lvgl_port，注册 LVGL 显示驱动。引脚按 GPIO 编号填写。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "width", Label: "横向分辨率", Kind: "number", Default: "240"},
			{Key: "height", Label: "纵向分辨率", Kind: "number", Default: "240"},
			{Key: "spi_host", Label: "SPI 外设", Kind: "select", Default: "SPI3", Options: []string{"SPI2", "SPI3"}},
			pinParam("sck", "SPI SCK", "GPIO12"),
			pinParam("mosi", "SPI MOSI", "GPIO13"),
			pinParam("cs", "LCD CS", "GPIO46"),
			pinParam("dc", "LCD DC", "GPIO10"),
			pinParam("rst", "LCD RST", "GPIO42"),
			pinParam("bl", "背光 BL", "GPIO3"),
			{Key: "pclk_khz", Label: "SPI 时钟 (kHz)", Kind: "number", Default: "80000"},
			{Key: "gap_x", Label: "面板 X 偏移", Kind: "number", Default: "80"},
			{Key: "gap_y", Label: "面板 Y 偏移", Kind: "number", Default: "0"},
			{Key: "invert", Label: "颜色反转", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "swap_xy", Label: "XY 交换", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "mirror_x", Label: "X 镜像", Kind: "select", Default: "关闭", Options: []string{"开启", "关闭"}},
			{Key: "mirror_y", Label: "Y 镜像", Kind: "select", Default: "开启", Options: []string{"开启", "关闭"}},
			{Key: "buf_lines", Label: "LVGL 缓冲行数", Kind: "number", Default: "20"},
		},
		CodeTemplate: "tile_lvgl_init(width, height, spi_host, sck, mosi, cs, dc, rst, bl, pclk_khz, gap_x, gap_y, invert, swap_xy, mirror_x, mirror_y, buf_lines);",
	})

	add(&BlockDef{
		Type: "lvgl.image", Name: "LVGL 创建背景图/主题", Category: CatPeripheral,
		Description: "在 LVGL 当前屏幕上创建内置图形背景，位于标签下层。可选天气卡片背景（蓝底圆角卡片 + 白色时间胶囊 + 底部城市面板 + 云朵图标）。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "name", Label: "对象名称", Kind: "text", Default: "weather_bg"},
			{Key: "asset", Label: "内置素材", Kind: "select", Default: "weather-card-240x240", Options: []string{"weather-card-240x240"}},
			{Key: "x", Label: "X 坐标", Kind: "number", Default: "0"},
			{Key: "y", Label: "Y 坐标", Kind: "number", Default: "0"},
		},
		CodeTemplate: "tile_lvgl_image_create(name, asset, x, y);",
	})

	add(&BlockDef{
		Type: "lvgl.label", Name: "LVGL 创建标签", Category: CatPeripheral,
		Description: "在当前 LVGL 屏幕创建文本标签并设置坐标、字体、前景色、背景色与内边距。custom_cjk32 为内置 32px 中文点阵字库（默认含 茂名市）。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "name", Label: "标签名称", Kind: "text", Default: "time_label"},
			{Key: "text", Label: "初始文本", Kind: "text", Default: "00:00"},
			{Key: "x", Label: "X 坐标", Kind: "number", Default: "95"},
			{Key: "y", Label: "Y 坐标", Kind: "number", Default: "15"},
			{Key: "font", Label: "字体", Kind: "select", Default: "montserrat_14", Options: []string{"montserrat_14", "montserrat_24", "montserrat_36", "montserrat_48", "custom_cjk32"}},
			{Key: "color", Label: "文字颜色 (0xRRGGBB)", Kind: "text", Default: "0xFFFFFF"},
			{Key: "bg_color", Label: "背景颜色 (0xRRGGBB)", Kind: "text", Default: "0x40A5F5"},
			{Key: "bg_opa", Label: "背景不透明度 (0~100)", Kind: "number", Default: "100"},
			{Key: "pad", Label: "内边距", Kind: "number", Default: "0"},
		},
		CodeTemplate: "tile_lvgl_label_create(name, text, x, y, font, color, bg_color, bg_opa, pad);",
	})

	add(&BlockDef{
		Type: "lvgl.label_set", Name: "LVGL 更新标签文本", Category: CatPeripheral,
		Description: "按标签名称更新文本；文本可包含 printf 占位符（如 \"%s°C\"），并在“格式化参数”里填写变量名（多个用英文逗号分隔）。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "name", Label: "标签名称", Kind: "text", Default: "weather_label"},
			{Key: "text", Label: "文本/格式", Kind: "text", Default: "%s°C", Important: true},
			{Key: "args", Label: "格式化参数", Kind: "text", Default: "temperature", Placeholder: "例如 temperature 或 a, b"},
		},
		CodeTemplate: "tile_lvgl_label_set_text(name, formatted_text);",
	})

	return defs
}

func espPinNumber(raw string, def int) int {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" || s == "-" {
		return def
	}
	s = strings.TrimPrefix(s, "GPIO")
	s = strings.TrimPrefix(s, "IO")
	n := 0
	digits := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			if digits == 0 {
				return def
			}
			break
		}
		n = n*10 + int(r-'0')
		digits++
	}
	if digits == 0 {
		return def
	}
	return n
}

func espBoolParam(raw string) int {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "0" || s == "false" || s == "off" || s == "关闭" || s == "关" || s == "否" {
		return 0
	}
	return 1
}

func espPinNumberParam(b *Block, key string, def int) int {
	if b == nil {
		return def
	}
	return espPinNumber(b.Params[key], def)
}

// emitESPIDFBlock emits one native ESP-IDF / LVGL block. It is called from the
// main codegen switch so the shared "out" port chaining still runs.
func emitESPIDFBlock(out *strings.Builder, g *genCtx, b *Block, pad string) {
	switch b.Type {
	case "wifi.sta_connect":
		ssid := firstNonEmpty(b.Params["ssid"], "YOUR_WIFI_SSID")
		password := firstNonEmpty(b.Params["password"], "YOUR_WIFI_PASSWORD")
		timeout := cIntValue(b.Params["timeout_ms"], 20000)
		v := g.addVar(firstNonEmpty(b.Params["variable"], "wifi_ok"))
		fmt.Fprintf(out, "%s%s = tile_wifi_sta_connect(%s, %s, %d);\n", pad, v, cStringLit(ssid), cStringLit(password), timeout)

	case "http.request":
		method := strings.ToUpper(strings.TrimSpace(b.Params["method"]))
		if method != "GET" {
			method = "POST"
		}
		resp := g.addBufferSized(firstNonEmpty(b.Params["save_to"], "http_resp"), 1024)
		if resp == "" {
			resp = g.addBuffer("http_resp")
		}
		ok := g.addVar(firstNonEmpty(b.Params["variable"], "http_ok"))
		url := strings.TrimSpace(b.Params["url"])
		timeout := cIntValue(b.Params["timeout_ms"], 10000)
		fmt.Fprintf(out, "%s%s = tile_http_request(%s, %s, %s, %d, %s, (int)sizeof(%s));\n",
			pad, ok, cStringLit(method), cStringLit(url), cStringLit(b.Params["body"]), timeout, resp, resp)

	case "json.get_string":
		jsonBuf := cVarName(firstNonEmpty(b.Params["json"], "weather_resp"))
		if jsonBuf != "" {
			g.addBuffer(jsonBuf)
		}
		dst := g.addBuffer(firstNonEmpty(b.Params["save_to"], "city"))
		if dst == "" {
			dst = g.addBuffer("city")
		}
		ok := g.addVar(firstNonEmpty(b.Params["variable"], "json_ok"))
		fmt.Fprintf(out, "%s%s = tile_json_get_string(%s, %s, %s, (int)sizeof(%s), %s, %s);\n",
			pad, ok, jsonBuf, cStringLit(b.Params["path"]), dst, dst,
			cStringLit(b.Params["after"]), cStringLit(b.Params["until"]))

	case "json.get_number":
		jsonBuf := cVarName(firstNonEmpty(b.Params["json"], "weather_resp"))
		if jsonBuf != "" {
			g.addBuffer(jsonBuf)
		}
		v := g.addVar(firstNonEmpty(b.Params["variable"], "json_number"))
		fmt.Fprintf(out, "%s%s = tile_json_get_number(%s, %s);\n", pad, v, jsonBuf, cStringLit(b.Params["path"]))

	case "lvgl.init":
		width := cIntValue(b.Params["width"], 240)
		height := cIntValue(b.Params["height"], 240)
		spiHost := 3
		if strings.Contains(strings.ToUpper(b.Params["spi_host"]), "SPI2") {
			spiHost = 2
		}
		sck := espPinNumberParam(b, "sck", 12)
		mosi := espPinNumberParam(b, "mosi", 13)
		cs := espPinNumberParam(b, "cs", 46)
		dc := espPinNumberParam(b, "dc", 10)
		rst := espPinNumberParam(b, "rst", 42)
		bl := espPinNumberParam(b, "bl", 3)
		pclk := cIntValue(b.Params["pclk_khz"], 80000)
		gapX := cIntValue(b.Params["gap_x"], 80)
		gapY := cIntValue(b.Params["gap_y"], 0)
		invert := espBoolParam(firstNonEmpty(b.Params["invert"], "开启"))
		swapXY := espBoolParam(firstNonEmpty(b.Params["swap_xy"], "开启"))
		mirrorX := espBoolParam(firstNonEmpty(b.Params["mirror_x"], "关闭"))
		mirrorY := espBoolParam(firstNonEmpty(b.Params["mirror_y"], "开启"))
		bufLines := cIntValue(b.Params["buf_lines"], 20)
		if bufLines < 1 {
			bufLines = 20
		}
		fmt.Fprintf(out, "%stile_lvgl_init(%d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d);\n",
			pad, width, height, spiHost, sck, mosi, cs, dc, rst, bl, pclk, gapX, gapY,
			invert, swapXY, mirrorX, mirrorY, bufLines)

	case "lvgl.image":
		name := firstNonEmpty(b.Params["name"], "weather_bg")
		asset := firstNonEmpty(b.Params["asset"], "weather-card-240x240")
		x := cIntValue(b.Params["x"], 0)
		y := cIntValue(b.Params["y"], 0)
		fmt.Fprintf(out, "%stile_lvgl_image_create(%s, %s, %d, %d);\n", pad, cStringLit(name), cStringLit(asset), x, y)

	case "lvgl.label":
		name := firstNonEmpty(b.Params["name"], "label")
		text := b.Params["text"]
		x := cIntValue(b.Params["x"], 0)
		y := cIntValue(b.Params["y"], 0)
		font := firstNonEmpty(b.Params["font"], "montserrat_14")
		color := cHexValue(b.Params["color"], 0xFFFFFF) & 0xFFFFFF
		bgColor := cHexValue(b.Params["bg_color"], 0x40A5F5) & 0xFFFFFF
		bgOpa := cIntValue(b.Params["bg_opa"], 100)
		padPx := cIntValue(b.Params["pad"], 0)
		fmt.Fprintf(out, "%stile_lvgl_label_create(%s, %s, %d, %d, %s, 0x%06Xu, 0x%06Xu, %d, %d);\n",
			pad, cStringLit(name), cStringLit(text), x, y, cStringLit(font), color, bgColor, bgOpa, padPx)

	case "lvgl.label_set":
		name := firstNonEmpty(b.Params["name"], "label")
		text := b.Params["text"]
		specs := uartFormatSpecPositions(text)
		if len(specs) == 0 {
			fmt.Fprintf(out, "%stile_lvgl_label_set_text(%s, %s);\n", pad, cStringLit(name), cStringLit(text))
			return
		}
		args := splitUARTFormatArgs(b.Params["args"])
		if len(args) == 0 {
			args = g.inferUARTFormatArgs(text, specs)
		}
		if len(args) != len(specs) {
			g.warn("LVGL 标签文本含格式化占位符，但未提供对应参数变量，已按原样输出：" + truncateText(text, 40))
			fmt.Fprintf(out, "%stile_lvgl_label_set_text(%s, %s);\n", pad, cStringLit(name), cStringLit(text))
			return
		}
		g.usesSnprintf = true
		fmt.Fprintf(out, "%s{\n%s    char fmt_buf[192];\n", pad, pad)
		fmt.Fprintf(out, "%s    snprintf(fmt_buf, sizeof(fmt_buf), %s, %s);\n", pad, cStringLit(text), strings.Join(args, ", "))
		fmt.Fprintf(out, "%s    tile_lvgl_label_set_text(%s, fmt_buf);\n%s}\n", pad, cStringLit(name), pad)
	}
}
