package main

import (
	"strings"
	"testing"
)

func TestGizwitsEnvMonitorTemplateBuildsAndGenerates(t *testing.T) {
	tpl := TemplateByID("pro-gizwits-env-monitor")
	if tpl == nil {
		t.Fatal("pro-gizwits-env-monitor template missing from ListProjectTemplates")
	}
	if tpl.Category != TemplateCategoryProjects {
		t.Fatalf("category = %q, want %q", tpl.Category, TemplateCategoryProjects)
	}
	if !strings.Contains(tpl.Name, "机智云") || !strings.Contains(tpl.Name, "环境监测") {
		t.Fatalf("template name should be searchable by 机智云/环境监测: %q", tpl.Name)
	}
	if got := filterTemplatesByQuery(ListProjectTemplates(), "机智云"); len(got) == 0 {
		t.Fatal("search 机智云 did not find pro-gizwits-env-monitor")
	}
	p := tpl.Build()
	if p == nil || p.Main() == nil {
		t.Fatal("pro-gizwits-env-monitor template did not build")
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("chip = %q, want STM32F103C8T6", p.Chip)
	}
	if len(p.Variables) < 18 {
		t.Fatalf("expected pre-created variables, got %d", len(p.Variables))
	}
	if issues := ValidateProject(p); len(issues) > 0 {
		for _, issue := range issues {
			if issue.Severity == "error" {
				t.Errorf("template validation error: %s", issue.Message)
			}
		}
	}

	gp := GenerateProject(p)
	var mainC, blocksH, blocksC string
	for _, f := range gp.Files {
		switch f.Path {
		case "Core/Src/main.c":
			mainC = f.Content
		case "Core/Inc/blocks.h":
			blocksH = f.Content
		case "Core/Src/blocks.c":
			blocksC = f.Content
		}
	}
	if mainC == "" {
		t.Fatal("generated project missing Core/Src/main.c")
	}
	if blocksH == "" {
		t.Fatal("generated project missing Core/Inc/blocks.h")
	}
	if blocksC == "" {
		t.Fatal("generated project missing Core/Src/blocks.c")
	}
	allC := mainC + "\n" + blocksC

	wants := []string{
		// 串口：USART1 调试 19200，USART3 接 ESP-01S
		`tile_uart_init("USART1", 19200, "PA9", "PA10")`,
		`tile_uart_init("USART3", 115200, "PB10", "PB11")`,
		// 元器件与引脚
		`"DHT11", "PB14", "GPIO", "-"`,
		`"BMP280", "PB6,PB7", "I2C1", "0x76"`,
		`"光敏电阻", "PA4", "ADC1", "-"`,
		`"MQ-7", "PA5", "ADC1", "-"`,
		`"MQ-135", "PA6", "ADC1", "-"`,
		`"LED", "PB0", "GPIO", "-"`,
		`"遮光帘", "PA11,PA12,PA15", "GPIO", "-"`,
		`"ESP-01S", "PB10,PB11", "USART3", "-"`,
		// OLED 引脚与开机画面
		`oled_set_pins("PB12", "PB13"`,
		`oled_show_text_center(1, "环境监测", 16)`,
		`oled_show_text_center(2, "P20220307423", 16)`,
		// 原工程核心换算、显示与窗帘自动控制
		`pre_hpa = (pre_pa) / (100);`,
		`gz_value = (4096) - (light_adc);`,
		`m135_value = (4096) - (m135_adc);`,
		`tick = (tick) + (1);`,
		`tick >= 10`,
		`mode == 0 && gz_value > 1000`,
		`mode == 0 && gz_value <= 1000`,
		`"气压%4d温度%2d"`,
		`"光照%4d湿度%2d"`,
		`"一氧化碳%4dppm"`,
		`"空气质量%4dppm"`,
		// 原工程调试帧
		`W%2dS%2dQ%4dG%4dY%4dK%4d`,
		// ESP-01S 云上报与远程控制
		`tile_at_on_urc("USART3", "+IPD"`,
		`CURTAIN=1`,
		`MODE=1`,
		`LED=0`,
		`valueLED`,
		`valueCurtain`,
		`valueMQ135_Value`,
		`tile_at_tcp_send("USART3", cloud_buf)`,
	}
	for _, want := range wants {
		if !strings.Contains(allC, want) {
			t.Errorf("generated project missing %q", want)
		}
	}
	for _, want := range []string{"tile_at_tcp_send", "tile_at_on_urc", "tile_uart_init", "tile_component_init_model"} {
		if !strings.Contains(blocksH, want) && !strings.Contains(mainC, want) {
			t.Errorf("generated project missing platform support %q", want)
		}
	}

	if findCompiler("gcc") != nil {
		if res := CompileProject(p, "gcc"); res == nil || !res.OK {
			t.Fatalf("host compile failed: %+v", res)
		}
	}
}

func TestGizwitsEnvMonitorProjectFileRoundTrip(t *testing.T) {
	p := buildGizwitsEnvMonitorTemplate()
	if p == nil {
		t.Fatal("template build failed")
	}
	data, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeProjectFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded == nil || decoded.Name != p.Name || decoded.Chip != p.Chip {
		t.Fatalf("round trip lost project identity: %+v", decoded)
	}
	if decoded.TotalBlocks() != p.TotalBlocks() {
		t.Fatalf("round trip blocks = %d, want %d", decoded.TotalBlocks(), p.TotalBlocks())
	}
}
