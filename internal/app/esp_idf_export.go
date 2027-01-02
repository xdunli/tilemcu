//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func isESPIDFChip(name string) bool {
	up := strings.ToUpper(strings.TrimSpace(name))
	return strings.HasPrefix(up, "ESP32") && !strings.HasPrefix(up, "ESP8266")
}

func espIDFTargetName(chipName string) string {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	switch {
	case strings.HasPrefix(up, "ESP32-S3"):
		return "esp32s3"
	case strings.HasPrefix(up, "ESP32-S2"):
		return "esp32s2"
	case strings.HasPrefix(up, "ESP32-C61"):
		return "esp32c61"
	case strings.HasPrefix(up, "ESP32-C6"):
		return "esp32c6"
	case strings.HasPrefix(up, "ESP32-C5"):
		return "esp32c5"
	case strings.HasPrefix(up, "ESP32-C3"):
		return "esp32c3"
	case strings.HasPrefix(up, "ESP32-C2"):
		return "esp32c2"
	case strings.HasPrefix(up, "ESP32-H2"):
		return "esp32h2"
	case strings.HasPrefix(up, "ESP32-P4"):
		return "esp32p4"
	default:
		return "esp32"
	}
}

var espIDFMainRE = regexp.MustCompile(`(?m)^([ \t]*)int\s+main\s*\(\s*(?:void)?\s*\)`)

// patchESPIDFMain converts only the generated main() entry to app_main() and
// rewrites return statements inside app_main's own body. Other functions and
// string literals containing "return 0;" must stay byte-for-byte intact.
func patchESPIDFMain(src string) string {
	out, ok := patchMainFunctionBody(src, espIDFMainRE, func(header string) string {
		idx := strings.Index(header, "int")
		if idx < 0 {
			return ""
		}
		return header[:idx] + "void app_main(void)"
	}, "return 0;", "return;")
	if !ok {
		return src
	}
	return out
}

func espIDFFlashSizeConfig(flashKB int) string {
	size := 4
	switch {
	case flashKB >= 16384:
		size = 16
	case flashKB >= 8192:
		size = 8
	case flashKB >= 4096:
		size = 4
	case flashKB >= 2048:
		size = 2
	case flashKB > 0:
		size = 1
	}
	return fmt.Sprintf("CONFIG_ESPTOOLPY_FLASHSIZE_%dMB=y\n", size)
}

// espIDFSpiramConfig only enables PSRAM software support on targets that
// actually have an external PSRAM controller and for which the selected mode
// option exists. Targets such as C3/C2/C6/H2 have no PSRAM and enabling
// CONFIG_SPIRAM there breaks the generated sdkconfig.
func espIDFSpiramConfig(target string) string {
	switch target {
	case "esp32s3":
		return "CONFIG_SPIRAM=y\nCONFIG_SPIRAM_MODE_OCT=y\nCONFIG_SPIRAM_SPEED_80M=y\n"
	case "esp32s2":
		return "CONFIG_SPIRAM=y\nCONFIG_SPIRAM_MODE_QUAD=y\nCONFIG_SPIRAM_SPEED_80M=y\n"
	default:
		return ""
	}
}

func applyESPIDFProject(p *Project, base *GeneratedProject, pack *SDKPack, targetKey string, target SDKTarget) *GeneratedProject {
	if p == nil || base == nil {
		return base
	}
	chip := ChipByName(p.Chip)
	if chip == nil {
		chip = &ChipSpec{Name: p.Chip, Core: target.Core, FlashKB: target.FlashKB, RAMKB: target.RAMKB}
	}
	device := firstNonEmpty(target.Device, targetKey)
	if device == "" {
		device = p.Chip
	}
	idfTarget := espIDFTargetName(p.Chip)
	if idfTarget == "esp32" && strings.Contains(strings.ToUpper(p.Chip), "S3") {
		idfTarget = "esp32s3"
	}
	out := []GeneratedFile{}
	emitted := map[string]bool{}
	add := func(path, content string) {
		path = strings.TrimPrefix(filepath.ToSlash(path), "./")
		if path == "" || emitted[path] {
			return
		}
		emitted[path] = true
		out = append(out, GeneratedFile{Path: path, Content: content})
	}

	skipPortable := func(path string) bool {
		switch {
		case path == "Core/Inc/tile_hal.h", path == "Core/Inc/tile_model_ids.h", path == "Core/Inc/tile_app_config.h",
			path == "Core/Src/tile_platform.c", path == "README.md", path == "blocks_schema.json",
			path == "Makefile", path == "CMakeLists.txt", path == "Core/Src/syscalls_gcc.c":
			return true
		case strings.HasPrefix(path, "Core/Startup/"), strings.HasPrefix(path, "Core/Linker/"),
			strings.HasPrefix(path, "cmake/"), strings.HasPrefix(path, "MDK-ARM/"),
			strings.HasPrefix(path, "EWARM/"), path == ".project", path == ".cproject", strings.HasPrefix(path, ".settings/"):
			return true
		}
		return false
	}

	hasDrivers, hasExtra := false, false
	for _, f := range base.Files {
		path := filepath.ToSlash(f.Path)
		if skipPortable(path) {
			continue
		}
		if strings.HasPrefix(path, "Core/") {
			np := strings.ReplaceAll(path, "tile_", "bsp_")
			content := renameArchPortableSymbols(f.Content)
			if np == "Core/Src/main.c" {
				content = patchESPIDFMain(content)
			}
			add(np, content)
			continue
		}
		// Preserve user extra sources/headers outside Core/ instead of
		// silently dropping them from the exported ESP-IDF project.
		if strings.HasPrefix(path, "drivers/") {
			hasDrivers = true
		}
		if strings.HasPrefix(path, "extra/") {
			hasExtra = true
		}
		add(path, f.Content)
	}

	// ESP-IDF HAL header: rename portable symbols and add the port prototypes.
	hal := renameArchPortableSymbols(lazyChunkString(lazyAssetKindCodegenTemplates, "tileHalHeader"))
	if hal != "" {
		if idx := strings.LastIndex(hal, "#endif /* BSP_HAL_H */"); idx >= 0 {
			hal = hal[:idx] + "#include \"esp_idf_port.h\"\n\n" + hal[idx:]
		} else {
			hal += "\n#include \"esp_idf_port.h\"\n"
		}
		add("Core/Inc/bsp_hal.h", hal)
	}
	if v := mustBaseFile(base, "Core/Inc/tile_model_ids.h"); v != "" {
		add("Core/Inc/bsp_model_ids.h", renameArchPortableSymbols(v))
	}
	if v := mustBaseFile(base, "Core/Inc/tile_app_config.h"); v != "" {
		add("Core/Inc/bsp_app_config.h", renameArchPortableSymbols(v))
	}
	// ESP8266 native network port is renamed tile_ -> bsp_ just like the rest of
	// Core/ so ESP-IDF exports keep using bsp_esp8266_* declarations.
	if v := mustBaseFile(base, "Core/Inc/tile_esp8266_port.h"); v != "" {
		add("Core/Inc/bsp_esp8266_port.h", renameArchPortableSymbols(v))
	}
	add("Core/Inc/esp_idf_port.h", espIDFPortHeaderSource())
	add("Core/Src/esp_idf_port.c", espIDFPortSource())
	// Reuse the pruned CMSIS component BSP (sensors/OLED/GPIO/UART/I2C) plus
	// ESP-IDF hardware hooks; without this, component blocks leave undefined
	// bsp_component_* / bsp_gpio_* symbols in every non-weather ESP-IDF export.
	if bsp := espIDFComponentBSP(p); bsp != "" {
		add("Core/Src/bsp_components.c", bsp)
	}
	add("Core/Src/esp_idf_bsp_hooks.c", espIDFBSPSupportSource)
	if mustBaseFile(base, "Core/Inc/tile_esp8266_port.h") != "" {
		if v := mustBaseFile(base, "Core/Src/tile_esp8266_port.c"); v != "" {
			add("Core/Src/bsp_esp8266_port.c", renameArchPortableSymbols(v))
		} else {
			// ESP32 builds have no ESP8266 Arduino core; keep stub implementations
			// of bsp_esp8266_* so esp8266.* blocks still link on ESP-IDF targets.
			add("Core/Src/bsp_esp8266_port.c", renameArchPortableSymbols(esp8266PortStubSource))
		}
	}
	add("Core/Src/lvgl_weather_font.c", lvglWeatherFontSource())

	projectName := strings.NewReplacer("-", "_", " ", "_", ".", "_").Replace(sanitizeFileBase(p.Name))
	if projectName == "" {
		projectName = "esp32_app"
	}
	add("CMakeLists.txt", fmt.Sprintf(`cmake_minimum_required(VERSION 3.16)
include($ENV{IDF_PATH}/tools/cmake/project.cmake)
project(%s)
`, projectName))
	extraDirs := `"${CMAKE_CURRENT_LIST_DIR}/../Core/Src"`
	extraInc := `"${CMAKE_CURRENT_LIST_DIR}/../Core/Inc" "${CMAKE_CURRENT_LIST_DIR}"`
	if hasDrivers {
		extraDirs += ` "${CMAKE_CURRENT_LIST_DIR}/../drivers"`
		extraInc += ` "${CMAKE_CURRENT_LIST_DIR}/../drivers"`
	}
	if hasExtra {
		extraDirs += ` "${CMAKE_CURRENT_LIST_DIR}/../extra"`
		extraInc += ` "${CMAKE_CURRENT_LIST_DIR}/../extra"`
	}
	add("main/CMakeLists.txt", "idf_component_register(\n    SRC_DIRS "+extraDirs+"\n    INCLUDE_DIRS "+extraInc+"\n)\n")
	add("main/idf_component.yml", `dependencies:
  idf: ">=5.1.0"
  lvgl/lvgl: "8.3.11"
  espressif/esp_lvgl_port: "1.4.0"
`)
	extraCfg := ""
	if projectHasBlockPrefix(p, "ble_mesh.") {
		extraCfg += "CONFIG_BT_ENABLED=y\n" +
			"CONFIG_BT_BLUEDROID_ENABLED=y\n" +
			"CONFIG_BT_BLE_42_FEATURES_SUPPORTED=y\n" +
			"CONFIG_BLE_MESH=y\n" +
			"CONFIG_BLE_MESH_GATT_PROXY_SERVER=y\n" +
			"CONFIG_BLE_MESH_PB_GATT=y\n" +
			"CONFIG_BLE_MESH_RELAY=y\n"
	}
	add("sdkconfig.defaults", fmt.Sprintf(`CONFIG_IDF_TARGET="%s"
%s
%sCONFIG_FREERTOS_HZ=1000
CONFIG_PARTITION_TABLE_SINGLE_APP_LARGE=y
CONFIG_MBEDTLS_CERTIFICATE_BUNDLE=y
CONFIG_LV_COLOR_DEPTH_16=y
CONFIG_LV_FONT_MONTSERRAT_14=y
CONFIG_LV_FONT_MONTSERRAT_24=y
CONFIG_LV_FONT_MONTSERRAT_36=y
CONFIG_LV_FONT_MONTSERRAT_48=y
CONFIG_LV_MEM_SIZE_KILOBYTES=64
%s`, idfTarget, espIDFFlashSizeConfig(chip.FlashKB), espIDFSpiramConfig(idfTarget), extraCfg))
	add("Makefile", `.PHONY: all build flash monitor flash-monitor clean menuconfig

IDF ?= idf.py
PORT ?=

all: build

build:
	$(IDF) build

flash:
	$(IDF) $(if $(PORT),-p $(PORT)) flash

monitor:
	$(IDF) $(if $(PORT),-p $(PORT)) monitor

flash-monitor:
	$(IDF) $(if $(PORT),-p $(PORT)) flash monitor

menuconfig:
	$(IDF) menuconfig

clean:
	$(IDF) fullclean
`)
	add(".gitignore", "build/\nsdkconfig\nsdkconfig.old\ndependencies.lock\nmanaged_components/\n")
	add("README.md", espIDFProjectReadme(p, idfTarget, device))

	// Sort sources/dirs for stable output while keeping project root files first.
	sort.SliceStable(out, func(i, j int) bool { return false })

	return &GeneratedProject{
		Files:        out,
		Warnings:     append([]string{}, base.Warnings...),
		Routines:     base.Routines,
		Blocks:       base.Blocks,
		Variables:    base.Variables,
		UsedMods:     base.UsedMods,
		Spans:        base.Spans,
		RealSDK:      true,
		SDKID:        "esp-idf",
		SDKName:      "ESP-IDF（" + idfTarget + "）",
		DeviceMacro:  strings.ToUpper(strings.ReplaceAll(device, "-", "")),
		FamilyDefine: target.Defines,
		HALHeader:    "bsp_hal.h",
	}
}

func espIDFProjectReadme(p *Project, idfTarget, device string) string {
	var b strings.Builder
	b.WriteString("# " + p.Name + "\n\n")
	b.WriteString("ESP-IDF 原生工程（" + device + " / " + idfTarget + "），包含 WiFi STA、HTTP 请求、cJSON 解析与 LVGL 240×240 ST7789 天气界面。\n\n")
	b.WriteString("## 编译烧录\n\n")
	b.WriteString("```bash\nidf.py set-target " + idfTarget + "\nidf.py build\nidf.py -p COMx flash monitor\n```\n\n")
	b.WriteString("也可以使用根目录的 `Makefile`：`make build`、`make flash PORT=COMx`、`make monitor PORT=COMx`。\n\n")
	b.WriteString("首次编译时 ESP-IDF Component Manager 会根据 `main/idf_component.yml` 自动下载 LVGL 8.3.11 与 esp_lvgl_port 1.4.0。\n\n")
	b.WriteString("## 接线（ST7789 240×240 SPI）\n\n")
	b.WriteString("| LCD 引脚 | " + device + " |\n| --- | --- |\n")
	for _, pin := range espIDFProjectPins(p) {
		b.WriteString("| " + pin[0] + " | " + pin[1] + " |\n")
	}
	b.WriteString("\n默认挂载在 SPI3；如硬件不同，在 LVGL 初始化积木中修改引脚和 SPI 外设即可。\n\n")
	b.WriteString("## 运行流程\n\n")
	b.WriteString("1. 初始化 NVS 与 WiFi STA，等待连接热点；\n")
	b.WriteString("2. 请求 `http://ip-api.com/json/?lang=en` 解析 `city` 字段；\n")
	b.WriteString("3. 请求 TileMCU 天气接口（服务端代理），解析城市、温度与更新时间；\n")
	b.WriteString("4. 初始化 ST7789 与 LVGL，创建天气卡片背景及时间、温度、城市三个标签；\n")
	b.WriteString("5. 主循环等待天气数据就绪后刷新标签文本。\n\n")
	b.WriteString("## 配置项\n\n")
	b.WriteString("- 在 `wifi.sta_connect` 积木修改 WiFi 名称与密码；\n")
	b.WriteString("- 在 `http.request` 积木修改天气接口的 `location` 城市拼音（默认 `maoming`）；\n")
	b.WriteString("- 内置 `custom_cjk32` 字库包含「茂名市」，切换到其他中文城市时需在 `lvgl_weather_font.c` 补充对应 32×32 字模，或将城市改用英文。\n")
	return b.String()
}

func espIDFProjectPins(p *Project) [][2]string {
	pins := [][2]string{}
	wanted := []struct{ param, label string }{
		{"sck", "SCK"}, {"mosi", "MOSI"}, {"cs", "CS"}, {"dc", "DC"}, {"rst", "RST"}, {"bl", "BL"},
	}
	found := map[string]string{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if b.Type != "lvgl.init" {
				continue
			}
			for _, w := range wanted {
				if v := strings.TrimSpace(b.Params[w.param]); v != "" {
					found[w.param] = v
				}
			}
		}
	}
	for _, w := range wanted {
		if v := found[w.param]; v != "" {
			pins = append(pins, [2]string{w.label, v})
		}
	}
	return pins
}

func espIDFPortHeaderSource() string {
	return lazyChunkString(lazyAssetKindCodegenTemplates, "espIDFPortHeaderSource")
}

func espIDFPortSource() string {
	return lazyChunkString(lazyAssetKindCodegenTemplates, "espIDFPortSource")
}
