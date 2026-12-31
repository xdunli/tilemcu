package main

import (
	"strings"
	"testing"
)

func TestESP32WeatherTemplate(t *testing.T) {
	var meta *ProjectTemplate
	for i := range presetProjectTemplateMeta {
		if presetProjectTemplateMeta[i].ID == "pro-esp32-lvgl-seniverse-weather" {
			meta = &presetProjectTemplateMeta[i]
			break
		}
	}
	if meta == nil {
		t.Fatal("weather template metadata not registered")
	}
	if meta.Category != TemplateCategoryProjects || meta.Chip != "ESP32-S3" {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	p := buildPresetTemplateProject("pro-esp32-lvgl-seniverse-weather")
	if p == nil {
		t.Fatal("buildPresetTemplateProject returned nil")
	}
	if p.Chip != "ESP32-S3" {
		t.Fatalf("template chip = %q, want ESP32-S3", p.Chip)
	}
	if p.Settings.TargetPlatform != "makefile" {
		t.Fatalf("target platform = %q, want makefile", p.Settings.TargetPlatform)
	}
	types := map[string]int{}
	hasCodeFallback := false
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			types[b.Type]++
			if strings.HasPrefix(b.Type, "code.") {
				hasCodeFallback = true
			}
		}
	}
	if hasCodeFallback {
		t.Fatal("template must not fall back to custom C code blocks")
	}
	for _, want := range []string{
		"wifi.sta_connect", "http.request", "json.get_string",
		"lvgl.init", "lvgl.image", "lvgl.label", "lvgl.label_set",
		"flow.loop", "flow.if", "flow.delay", "flow.set",
	} {
		if types[want] == 0 {
			t.Errorf("template missing native block %s", want)
		}
	}
	if types["json.get_string"] < 4 {
		t.Errorf("expected 4 json.get_string blocks, got %d", types["json.get_string"])
	}

	var wifi, lvgl *Block
	for _, b := range p.Main().Blocks {
		switch b.Type {
		case "wifi.sta_connect":
			wifi = b
		case "lvgl.init":
			lvgl = b
		}
	}
	if wifi == nil || wifi.Params["ssid"] != "Hi90" || wifi.Params["password"] != "10241024" {
		t.Fatalf("unexpected wifi block: %+v", wifi)
	}
	if lvgl == nil {
		t.Fatal("missing lvgl.init block")
	}
	for key, want := range map[string]string{
		"width": "240", "height": "240", "spi_host": "SPI3",
		"sck": "GPIO12", "mosi": "GPIO13", "cs": "GPIO46",
		"dc": "GPIO10", "rst": "GPIO42", "bl": "GPIO3",
		"pclk_khz": "80000", "gap_x": "80", "gap_y": "0",
		"invert": "开启", "swap_xy": "开启", "mirror_x": "开启", "mirror_y": "关闭",
	} {
		if got := lvgl.Params[key]; got != want {
			t.Errorf("lvgl.init param %s = %q, want %q", key, got, want)
		}
	}

	gp := GenerateProjectForTarget(p)
	if gp == nil {
		t.Fatal("GenerateProject returned nil")
	}
	if !gp.RealSDK || gp.SDKID != "esp-idf" || gp.HALHeader != "bsp_hal.h" {
		t.Fatalf("unexpected ESP-IDF export metadata: RealSDK=%v SDKID=%q HALHeader=%q", gp.RealSDK, gp.SDKID, gp.HALHeader)
	}
	byPath := map[string]string{}
	for _, f := range gp.Files {
		byPath[f.Path] = f.Content
	}
	for _, path := range []string{
		"CMakeLists.txt", "main/CMakeLists.txt", "Core/Src/main.c", "main/idf_component.yml",
		"sdkconfig.defaults", "Makefile", "Core/Src/esp_idf_port.c", "Core/Inc/esp_idf_port.h",
		"Core/Src/lvgl_weather_font.c", "Core/Inc/bsp_hal.h",
	} {
		if strings.TrimSpace(byPath[path]) == "" {
			t.Errorf("missing generated ESP-IDF file %s", path)
		}
	}
	port := byPath["Core/Src/esp_idf_port.c"]
	for _, want := range []string{
		"esp_wifi", "esp_http_client", "cJSON_Parse", "esp_lcd_new_panel_st7789",
		"esp_lvgl_port", "bsp_lvgl_label_create", "bsp_lvgl_label_set_text",
	} {
		if !strings.Contains(port, want) {
			t.Errorf("esp_idf_port.c missing %q", want)
		}
	}
	all := ""
	for _, f := range gp.Files {
		all += "\n" + f.Content
	}
	for _, want := range []string{
		"void app_main(void)", "lvgl/lvgl", "esp_lvgl_port", "esp32s3", "idf.py build",
		"wifi_ok", "location_ok", "weather_ok", "weather_ready",
		"location_resp", "weather_resp", "ip_city", "temperature", "time_text",
		"weather_label", "city_label", "time_label",
		`"Hi90"`, `"10241024"`, "ip-api.com", "api.seniverse.com", "YOUR_SENIVERSE_KEY",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("generated project missing %q", want)
		}
	}
	font := byPath["Core/Src/lvgl_weather_font.c"]
	for _, want := range []string{"0x8302", "0x540D", "0x5E02", "lv_font_t"} {
		if !strings.Contains(font, want) {
			t.Errorf("lvgl_weather_font.c missing %q", want)
		}
	}

	mainSrc := byPath["Core/Src/main.c"]
	for _, want := range []string{
		"if (wifi_ok == 1) {\n        bsp_delay_ms(2000U);",
		"if (location_ok == 1) {\n            json_ok = bsp_json_get_string(location_resp",
		"if (weather_ok == 1) {\n                json_ok = bsp_json_get_string(weather_resp, \"results.0.location.name\"",
	} {
		if !strings.Contains(mainSrc, want) {
			t.Errorf("main.c branch nesting missing %q", want)
		}
	}
	if strings.Count(mainSrc, "bsp_json_get_string") != 4 {
		t.Errorf("expected 4 JSON parse calls in main.c, got %d", strings.Count(mainSrc, "bsp_json_get_string"))
	}
	if lastParse, lvglInit := strings.LastIndex(mainSrc, "bsp_json_get_string"), strings.Index(mainSrc, "bsp_lvgl_init("); lastParse < 0 || lvglInit < 0 || lastParse > lvglInit {
		t.Errorf("weather JSON parsing must finish before LVGL init (lastParse=%d lvglInit=%d)", lastParse, lvglInit)
	}
}