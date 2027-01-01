//go:build !js || codegen_worker

package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

func batBytes(s string) []byte {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return []byte(strings.ReplaceAll(s, "\n", "\r\n"))
}

const wasmSimControlBlock = `static int g_tile_sim_paused = 0;
static int g_tile_sim_step_budget = 0;
static int g_tile_sim_step_active = 0;
static int g_tile_sim_speed = 10; /* 0 = 极速，其它值 = 实时倍速 */
static unsigned g_tile_sim_tick = 0;

EMSCRIPTEN_KEEPALIVE void tile_sim_set_paused(int paused)
{
    g_tile_sim_paused = paused ? 1 : 0;
    if (!g_tile_sim_paused) {
        g_tile_sim_step_budget = 0;
        g_tile_sim_step_active = 0;
    }
}

EMSCRIPTEN_KEEPALIVE int tile_sim_get_paused(void)
{
    return g_tile_sim_paused;
}

EMSCRIPTEN_KEEPALIVE void tile_sim_step(void)
{
    g_tile_sim_paused = 1;
    g_tile_sim_step_budget++;
}

EMSCRIPTEN_KEEPALIVE void tile_sim_set_speed(int speed)
{
    g_tile_sim_speed = speed < 0 ? 0 : speed;
}

EMSCRIPTEN_KEEPALIVE unsigned tile_sim_get_time(void)
{
    return (unsigned)g_tile_ms;
}

/* 在延时里协作让出；from_loop 为主循环入口，单步只消费一次主循环迭代 */
EMSCRIPTEN_KEEPALIVE int tile_sim_cooperate(int from_loop)
{
    int stepping = 0;
#if defined(__EMSCRIPTEN__)
    if (from_loop) g_tile_sim_step_active = 0;
    while (g_tile_sim_paused && g_tile_sim_step_budget <= 0 && !g_tile_sim_step_active) {
        emscripten_sleep(10);
    }
    if (g_tile_sim_paused && g_tile_sim_step_budget > 0 && !g_tile_sim_step_active) {
        g_tile_sim_step_budget--;
        g_tile_sim_step_active = 1;
        stepping = 1;
        emscripten_sleep(0);
    } else if (g_tile_sim_step_active) {
        stepping = 1;
    } else if ((++g_tile_sim_tick & 0x3F) == 0) {
        emscripten_sleep(0);
    }
#else
    (void)from_loop;
    (void)g_tile_sim_tick;
#endif
    return stepping;
}

`

const wasmSimDelayFunc = `void tile_delay_ms(unsigned ms)
{
    int stepping = tile_sim_cooperate(0);
    g_tile_ms += ms;
#if defined(__EMSCRIPTEN__)
    if (ms > 0) {
        unsigned real_ms = ms;
        if (stepping) {
            real_ms = 0;
        } else if (g_tile_sim_speed <= 0) {
            real_ms = ms > 20 ? 20 : ms;
        } else {
            real_ms = ms / (unsigned)g_tile_sim_speed;
            if (real_ms < 1) real_ms = 1;
            if (real_ms > 5000) real_ms = 5000;
        }
        if (real_ms > 0) emscripten_sleep((int)real_ms);
    }
#else
    (void)stepping;
#endif
}`

func patchWASMPlatformSource(src string) string {
	src = strings.ReplaceAll(src, "/* 主机仿真平台层 */", "/* 主机仿真平台层（WASM 仿真） */")
	if !strings.Contains(src, "#include <emscripten.h>") {
		needle := "#include <string.h>"
		if idx := strings.Index(src, needle); idx >= 0 {
			insert := idx + len(needle)
			src = src[:insert] + "\n#if defined(__EMSCRIPTEN__)\n#include <emscripten.h>\n#endif" + src[insert:]
		} else {
			src = "#if defined(__EMSCRIPTEN__)\n#include <emscripten.h>\n#endif\n" + src
		}
	}
	if !strings.Contains(src, "#ifndef EMSCRIPTEN_KEEPALIVE") {
		src = strings.Replace(src, "#include <emscripten.h>\n#endif",
			"#include <emscripten.h>\n#endif\n#ifndef EMSCRIPTEN_KEEPALIVE\n#define EMSCRIPTEN_KEEPALIVE\n#endif", 1)
	}
	// Replace the simple host delay with a cooperatively schedulable version
	// supporting pause / single-step / simulation speed.
	oldDelayLF := "static unsigned long g_tile_ms = 0;\n\nvoid tile_delay_ms(unsigned ms)\n{\n    g_tile_ms += ms;\n}"
	oldDelayCRLF := "static unsigned long g_tile_ms = 0;\r\n\r\nvoid tile_delay_ms(unsigned ms)\r\n{\r\n    g_tile_ms += ms;\r\n}"
	switch {
	case strings.Contains(src, oldDelayLF):
		src = strings.Replace(src, oldDelayLF, "static unsigned long g_tile_ms = 0;\n\n"+wasmSimControlBlock+wasmSimDelayFunc, 1)
	case strings.Contains(src, oldDelayCRLF):
		block := strings.ReplaceAll("static unsigned long g_tile_ms = 0;\n\n"+wasmSimControlBlock+wasmSimDelayFunc, "\n", "\r\n")
		src = strings.Replace(src, oldDelayCRLF, block, 1)
	default:
		// Defensive fallback for a customized platform template: inject before
		// the existing tile_delay_ms if possible.
		if !strings.Contains(src, "tile_sim_cooperate") {
			idx := strings.Index(src, "void tile_delay_ms(unsigned ms)")
			if idx >= 0 {
				src = src[:idx] + wasmSimControlBlock + src[idx:]
			} else {
				src += "\n" + wasmSimControlBlock
			}
		}
	}

	// Emit machine-readable UTF-8-safe UART TX events. Generated UART string
	// literals are GBK bytes, so send hex and let the browser decode GBK.
	oldUartSendLF := "void tile_uart_send(const char *instance, const char *text)\n{\n    printf(\"[uart] %s send: %s\\n\", instance, text ? text : \"\");\n}"
	newUartSendLF := "void tile_uart_send(const char *instance, const char *text)\n{\n    int i;\n    const char *s = text ? text : \"\";\n    const char *inst = instance ? instance : \"UART\";\n    printf(\"[uart] %s send %d bytes\\n\", inst, (int)strlen(s));\n    printf(\"[uart-tx] %s \", inst);\n    for (i = 0; s[i]; ++i) printf(\"%02X\", (unsigned char)s[i]);\n    printf(\"\\n\");\n}"
	oldUartSendCRLF := strings.ReplaceAll(oldUartSendLF, "\n", "\r\n")
	newUartSendCRLF := strings.ReplaceAll(newUartSendLF, "\n", "\r\n")
	switch {
	case strings.Contains(src, oldUartSendLF):
		src = strings.Replace(src, oldUartSendLF, newUartSendLF, 1)
	case strings.Contains(src, oldUartSendCRLF):
		src = strings.Replace(src, oldUartSendCRLF, newUartSendCRLF, 1)
	}

	oldUartBytesLF := "void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len)\n{\n    int i;\n    printf(\"[uart] %s send %d bytes:\", instance, len);\n    for (i = 0; data && i < len; ++i) printf(\" %02X\", data[i]);\n    printf(\"\\n\");\n}"
	newUartBytesLF := "void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len)\n{\n    int i;\n    const char *inst = instance ? instance : \"UART\";\n    printf(\"[uart] %s send %d bytes\\n\", inst, len);\n    printf(\"[uart-tx] %s \", inst);\n    for (i = 0; data && i < len; ++i) printf(\"%02X\", data[i]);\n    printf(\"\\n\");\n}"
	oldUartBytesCRLF := strings.ReplaceAll(oldUartBytesLF, "\n", "\r\n")
	newUartBytesCRLF := strings.ReplaceAll(newUartBytesLF, "\n", "\r\n")
	switch {
	case strings.Contains(src, oldUartBytesLF):
		src = strings.Replace(src, oldUartBytesLF, newUartBytesLF, 1)
	case strings.Contains(src, oldUartBytesCRLF):
		src = strings.Replace(src, oldUartBytesCRLF, newUartBytesCRLF, 1)
	}

	if !strings.Contains(src, "unsigned bsp_millis(void)") {
		src += "\n/* WASM 仿真兼容：为按积木生成的 CAD / 计时逻辑提供 BSP 毫秒接口 */\nunsigned bsp_millis(void)\n{\n    return tile_millis();\n}\n"
	}
	return src
}

// patchWASMHalHeader exposes the BSP millisecond compatibility shim and the
// cooperative simulation hook so generated main.c / blocks.c compile in WASM
// builds where STM32-specific bsp_stm32.c is intentionally omitted.
func patchWASMHalHeader(src string) string {
	if !strings.Contains(src, "unsigned bsp_millis(void);") {
		const marker = "#endif /* TILE_HAL_H */"
		if idx := strings.LastIndex(src, marker); idx >= 0 {
			src = src[:idx] + "/* WASM 仿真兼容：BSP 毫秒计时接口与协作式仿真钩子 */\nunsigned bsp_millis(void);\nint tile_sim_cooperate(int from_loop);\n\n" + src[idx:]
		} else {
			src += "\nunsigned bsp_millis(void);\nint tile_sim_cooperate(int from_loop);\n"
		}
	} else if !strings.Contains(src, "tile_sim_cooperate(int") {
		const marker = "#endif /* TILE_HAL_H */"
		if idx := strings.LastIndex(src, marker); idx >= 0 {
			src = src[:idx] + "int tile_sim_cooperate(int from_loop);\n\n" + src[idx:]
		}
	}
	return src
}

// patchWASMMainSource inserts a cooperative yield into the generated infinite
// main loop so pause / single-step works even for delay-free busy loops.
func patchWASMMainSource(src string) string {
	if strings.Contains(src, "tile_sim_cooperate") {
		return src
	}
	src = strings.ReplaceAll(src, "while (1) {", "while (1) {\n        tile_sim_cooperate(1);")
	src = strings.ReplaceAll(src, "for (;;) {", "for (;;) {\n        tile_sim_cooperate(1);")
	return src
}

func wasmWantedGeneratedPath(p string) bool {
	p = strings.ReplaceAll(p, "\\", "/")
	if strings.HasPrefix(p, "Core/Inc/") || strings.HasPrefix(p, "Core/Src/") || strings.HasPrefix(p, "drivers/") {
		// Skip platform-specific build glue if any slipped into Core/Src.
		if p == "Core/Src/bsp_stm32.c" || p == "Core/Src/syscalls_gcc.c" {
			return false
		}
		return true
	}
	return false
}

type wasmSimOLEDConfig struct {
	Enabled   bool   `json:"enabled"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Interface string `json:"interface"`
	Bus       string `json:"bus"`
	Address   string `json:"address"`
	Driver    string `json:"driver"`
}

type wasmSimVarConfig struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Kind     string `json:"kind"`
	ArrayLen int    `json:"arrayLen,omitempty"`
}

type wasmSimConfig struct {
	Name      string             `json:"name"`
	Chip      string             `json:"chip"`
	OLED      *wasmSimOLEDConfig `json:"oled,omitempty"`
	Variables []wasmSimVarConfig `json:"variables"`
}

func collectWASMSimOLED(p *Project) *wasmSimOLEDConfig {
	if p == nil {
		return nil
	}
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Type != "oled.init" {
				continue
			}
			width := 128
			height := 64
			if v, ok := b.Params["width"]; ok {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
					width = n
				}
			}
			if v, ok := b.Params["height"]; ok {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
					height = n
				}
			}
			if width > 512 {
				width = 512
			}
			if height > 512 {
				height = 512
			}
			iface := strings.TrimSpace(b.Params["interface"])
			if iface == "" {
				iface = "I2C"
			}
			bus := strings.TrimSpace(b.Params["bus"])
			if bus == "" {
				if strings.Contains(strings.ToUpper(iface), "SPI") {
					bus = "SPI1"
				} else {
					bus = "I2C1"
				}
			}
			addr := strings.TrimSpace(b.Params["address"])
			if addr == "" {
				addr = "0x3C"
			}
			driver := strings.TrimSpace(b.Params["driver"])
			if driver == "" {
				driver = "SSD1306"
			}
			return &wasmSimOLEDConfig{
				Enabled: true, Width: width, Height: height,
				Interface: strings.ToUpper(iface), Bus: bus, Address: addr, Driver: driver,
			}
		}
	}
	return nil
}

var wasmSimExternRe = regexp.MustCompile(`(?m)^\s*extern\s+(.+?)\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[\s*([0-9]*)\s*\])?\s*;`)

func collectWASMSimVars(blocksHeader string) []wasmSimVarConfig {
	var out []wasmSimVarConfig
	seen := map[string]bool{}
	for _, m := range wasmSimExternRe.FindAllStringSubmatch(blocksHeader, -1) {
		typ := strings.TrimSpace(m[1])
		name := m[2]
		isArray := strings.Contains(m[0], "[")
		arrLen := 0
		if m[3] != "" {
			arrLen, _ = strconv.Atoi(m[3])
		}
		if name == "" || seen[name] || strings.ContainsAny(typ, "()") {
			continue
		}
		kind := "number"
		if strings.Contains(strings.ToLower(typ), "char") && isArray {
			kind = "string"
		} else if isArray {
			// 数组变量暂不进入逐值监视，避免界面显示一长串无关数据。
			continue
		}
		seen[name] = true
		out = append(out, wasmSimVarConfig{Name: name, Type: typ, Kind: kind, ArrayLen: arrLen})
	}
	return out
}

func buildWASMSimVarsSource(vars []wasmSimVarConfig) string {
	var b strings.Builder
	b.WriteString("/* TileMCU WASM 可视化仿真：变量监视与在线修改桥接 */\n")
	b.WriteString("#include \"blocks.h\"\n")
	b.WriteString("#include <stdio.h>\n")
	b.WriteString("#include <string.h>\n")
	b.WriteString("#if defined(__EMSCRIPTEN__)\n#include <emscripten.h>\n#endif\n")
	b.WriteString("#ifndef EMSCRIPTEN_KEEPALIVE\n#define EMSCRIPTEN_KEEPALIVE\n#endif\n\n")
	b.WriteString("static char g_tile_sim_var_buf[512];\n\n")
	fmt.Fprintf(&b, "EMSCRIPTEN_KEEPALIVE int tile_sim_var_count(void) { return %d; }\n\n", len(vars))
	b.WriteString("EMSCRIPTEN_KEEPALIVE const char *tile_sim_var_name(int idx)\n{\n    switch (idx) {\n")
	for i, v := range vars {
		fmt.Fprintf(&b, "    case %d: return %s;\n", i, strconv.Quote(v.Name))
	}
	b.WriteString("    default: return \"\";\n    }\n}\n\n")
	b.WriteString("EMSCRIPTEN_KEEPALIVE int tile_sim_var_kind(int idx)\n{\n    switch (idx) {\n")
	for i, v := range vars {
		kind := 0
		if v.Kind == "string" {
			kind = 1
		}
		fmt.Fprintf(&b, "    case %d: return %d;\n", i, kind)
	}
	b.WriteString("    default: return 0;\n    }\n}\n\n")
	b.WriteString("EMSCRIPTEN_KEEPALIVE double tile_sim_var_get(int idx)\n{\n    switch (idx) {\n")
	for i, v := range vars {
		if v.Kind == "string" {
			fmt.Fprintf(&b, "    case %d: return 0;\n", i)
		} else {
			fmt.Fprintf(&b, "    case %d: return (double)(%s);\n", i, v.Name)
		}
	}
	b.WriteString("    default: return 0;\n    }\n}\n\n")
	b.WriteString("EMSCRIPTEN_KEEPALIVE void tile_sim_var_set(int idx, double value)\n{\n    switch (idx) {\n")
	for i, v := range vars {
		if v.Kind == "string" {
			fmt.Fprintf(&b, "    case %d: break;\n", i)
		} else {
			fmt.Fprintf(&b, "    case %d: %s = (%s)value; break;\n", i, v.Name, v.Type)
		}
	}
	b.WriteString("    default: break;\n    }\n}\n\n")
	b.WriteString("EMSCRIPTEN_KEEPALIVE const char *tile_sim_var_get_str(int idx)\n{\n    switch (idx) {\n")
	for i, v := range vars {
		if v.Kind == "string" {
			fmt.Fprintf(&b, "    case %d: snprintf(g_tile_sim_var_buf, sizeof(g_tile_sim_var_buf), \"%%s\", %s); return g_tile_sim_var_buf;\n", i, v.Name)
		}
	}
	b.WriteString("    default: g_tile_sim_var_buf[0] = '\\0'; return g_tile_sim_var_buf;\n    }\n}\n\n")
	b.WriteString("EMSCRIPTEN_KEEPALIVE void tile_sim_var_set_str(int idx, const char *value)\n{\n    const char *s = value ? value : \"\";\n    switch (idx) {\n")
	for i, v := range vars {
		if v.Kind == "string" {
			fmt.Fprintf(&b, "    case %d: strncpy(%s, s, sizeof(%s) - 1); %s[sizeof(%s) - 1] = '\\0'; break;\n", i, v.Name, v.Name, v.Name, v.Name)
		}
	}
	b.WriteString("    default: (void)s; break;\n    }\n}\n")
	return b.String()
}

// buildWASMExportFiles creates a portable host-simulation project with an
// Emscripten build file and a visual debugging dashboard under prefix + "wasm/".
func buildWASMExportFiles(p *Project, prefix string) ([]ExportExtraFile, []string) {
	if p == nil {
		return nil, []string{"没有工程，无法生成 WASM 仿真工程"}
	}
	// Use the portable generator so the result builds without a vendor SDK.
	work := p.DeepCopy()
	work.EnsureSettings()
	gen := GenerateProject(work)
	var files []ExportExtraFile
	hasMain := false
	hasPlatform := false
	blocksHeader := ""
	for _, gf := range gen.Files {
		path := strings.ReplaceAll(gf.Path, "\\", "/")
		if path == "Core/Inc/blocks.h" {
			blocksHeader = gf.Content
		}
		if !wasmWantedGeneratedPath(path) {
			continue
		}
		content := gf.Content
		if path == "Core/Src/tile_platform.c" {
			content = patchWASMPlatformSource(content)
			hasPlatform = true
		}
		if path == "Core/Inc/tile_hal.h" {
			content = patchWASMHalHeader(content)
		}
		if path == "Core/Src/main.c" {
			content = patchWASMMainSource(content)
			hasMain = true
		}
		files = append(files, ExportExtraFile{
			Path: prefix + "wasm/" + path,
			Data: []byte(content),
		})
	}
	vars := collectWASMSimVars(blocksHeader)
	files = append(files, ExportExtraFile{
		Path: prefix + "wasm/Core/Src/tile_sim_vars.c",
		Data: []byte(buildWASMSimVarsSource(vars)),
	})
	cfg := wasmSimConfig{
		Name:      strings.TrimSpace(p.Name),
		Chip:      strings.TrimSpace(p.Chip),
		OLED:      collectWASMSimOLED(work),
		Variables: vars,
	}
	cfgJSON, err := json.Marshal(cfg)
	if err != nil {
		cfgJSON = []byte(`{"name":"TileMCU","chip":"","variables":[]}`)
	}
	indexHTML := lazyChunkString(lazyAssetKindCodegenExtras, "wasmSimIndexHTML")
	indexHTML = strings.Replace(indexHTML, "__TILEMCU_SIM_CONFIG__", string(cfgJSON), 1)
	makefile := lazyChunkString(lazyAssetKindCodegenExtras, "wasmSimMakefile")
	if !strings.Contains(makefile, "UTF8ToString") {
		makefile = strings.Replace(makefile, "ccall,cwrap", "ccall,cwrap,UTF8ToString", 1)
	}

	var warnings []string
	if !hasMain || !hasPlatform {
		warnings = append(warnings, "WASM 仿真工程缺少 main.c 或 tile_platform.c，生成结果可能不完整")
	}
	files = append(files,
		ExportExtraFile{Path: prefix + "wasm/Makefile", Data: []byte(makefile)},
		ExportExtraFile{Path: prefix + "wasm/build_emscripten.bat", Data: batBytes(lazyChunkString(lazyAssetKindCodegenExtras, "wasmSimBuildBat"))},
		ExportExtraFile{Path: prefix + "wasm/serve.bat", Data: batBytes(lazyChunkString(lazyAssetKindCodegenExtras, "wasmSimServeBat"))},
		ExportExtraFile{Path: prefix + "wasm/serve.py", Data: []byte(lazyChunkString(lazyAssetKindCodegenExtras, "wasmSimServePy"))},
		ExportExtraFile{Path: prefix + "wasm/index.html", Data: []byte(indexHTML)},
		ExportExtraFile{Path: prefix + "wasm/README.md", Data: []byte(fmt.Sprintf("# TileMCU WASM 可视化仿真工程 - %s\n\n%s", strings.TrimSpace(p.Name), strings.TrimPrefix(lazyChunkString(lazyAssetKindCodegenExtras, "wasmSimReadme"), "# TileMCU WASM 仿真工程\n\n")))},
	)
	return files, warnings
}
