package main

import (
	"strings"
	"testing"
)

func TestMecanumCarTemplateStructureAndCodegen(t *testing.T) {
	p := buildPresetTemplateProject("mecanum-wheel-car-ble-voice-stm32")
	if p == nil {
		t.Fatal("mecanum-wheel-car template did not build")
	}
	if p.Chip != "STM32F407VET6" {
		t.Fatalf("chip = %q, want STM32F407VET6", p.Chip)
	}
	if ChipByName(p.Chip) == nil {
		t.Fatalf("chip %q missing from chip database", p.Chip)
	}
	if issues := ValidateProject(p); len(issues) > 0 {
		for _, issue := range issues {
			if issue.Severity == "error" {
				t.Errorf("template validation error: %s", issue.Message)
			}
		}
	}
	found := false
	for _, tpl := range ListProjectTemplates() {
		if tpl.ID == "mecanum-wheel-car-ble-voice-stm32" {
			found = true
			break
		}
	}
	if !found {
		t.Error("template missing from ListProjectTemplates")
	}
	vars := map[string]string{}
	for _, v := range p.Variables {
		vars[v.Name] = v.Init
	}
	for name, init := range map[string]string{
		"run_speed": "300", "run1_speed": "300", "auto_avoid_flag": "0",
		"avoid_time_cnt": "0", "distance_cm": "0",
	} {
		if get, ok := vars[name]; !ok || get != init {
			t.Errorf("variable %s init = %q (ok=%v), want %q", name, get, ok, init)
		}
	}

	var allParams strings.Builder
	hasCustomCode := false
	var mainRoutine *Routine
	for i := range p.Routines {
		if p.Routines[i].Name == "main" || p.Routines[i].ID == "main" {
			mainRoutine = p.Routines[i]
		}
	}
	if mainRoutine == nil {
		t.Fatal("main routine missing")
	}
	blockTypes := map[string]int{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			blockTypes[b.Type]++
			if b.Type == "code.custom" || b.Type == "code.global" || b.Type == "code.raw" {
				hasCustomCode = true
			}
			switch b.Type {
			case "component.init", "uart.init", "car.init", "gpio.init":
				for _, k := range []string{"pin", "pin2", "tx", "rx"} {
					allParams.WriteString(b.Params[k] + ",")
				}
				if b.Type == "car.init" {
					for _, k := range []string{"pwm1", "pwm2", "pwm3", "pwm4", "in1_1", "in2_1", "in1_2", "in2_2", "in1_3", "in2_3", "in1_4", "in2_4", "en"} {
						allParams.WriteString(b.Params[k] + ",")
					}
				}
			}
		}
	}
	if hasCustomCode {
		t.Error("template must not fall back to inline C blocks")
	}
	for _, want := range []string{
		"PA6", "PA7", "PB0", "PB1",
		"PE4", "PE5", "PE3", "PE2", "PD12", "PD13", "PD14", "PD15", "PC4",
		"PB13", "PD11", "PD10", "PA9", "PA10", "PD8", "PD9", "PC10", "PC11", "PC12", "PB15",
	} {
		if !strings.Contains(allParams.String(), want) {
			t.Errorf("template missing pin %s", want)
		}
	}
	for _, typ := range []string{"car.init", "car.move", "car.led_flash", "car.avoidance", "uart.rx_isr", "component.read"} {
		if blockTypes[typ] == 0 {
			t.Errorf("template missing native block type %s", typ)
		}
	}

	gp := GenerateProject(p)
	var mainC, blocksC, halH string
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" {
			mainC = f.Content
		}
		if f.Path == "Core/Src/blocks.c" {
			blocksC = f.Content
		}
		if f.Path == "Core/Inc/tile_hal.h" || f.Path == "Core/Inc/bsp_hal.h" {
			halH = f.Content
		}
	}
	if mainC == "" {
		t.Fatal("generated project missing main.c")
	}
	combined := mainC + "\n" + blocksC
	for _, want := range []string{
		`tile_component_init_model`,
		`tile_uart_init("USART1", 115200, "PA9", "PA10")`,
		`tile_uart_init("USART3", 115200, "PD8", "PD9")`,
		`tile_uart_init("UART4", 9600, "PC10", "PC11")`,
		`tile_car_init("PA6", "PA7", "PB0", "PB1", "PE4", "PE5", "PE3", "PE2", "PD12", "PD13", "PD14", "PD15", "PC4", 1000)`,
		`tile_car_move(1, (int)(run_speed))`,
		`tile_car_avoidance((int)(distance_cm), (int)(25), (int)(500), (int)(600), "PB13")`,
		`tile_uart_set_rx_callback("USART3"`,
		`tile_uart_set_rx_callback("UART4"`,
	} {
		if !strings.Contains(combined, want) {
			t.Errorf("generated code missing %s", want)
		}
	}
	headerSym := func(base string) bool {
		return strings.Contains(halH, "void tile_"+base+"(") || strings.Contains(halH, "void bsp_"+base+"(")
	}
	for _, base := range []string{"car_init", "car_set_motor", "car_move", "car_flash_led", "car_avoidance"} {
		if !headerSym(base) {
			t.Errorf("generated HAL header missing declaration for %s", base)
		}
	}
}

func TestMecanumCarCompilesWithARMCC(t *testing.T) {
	if findCompiler("arm-none-eabi-gcc") == nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildPresetTemplateProject("mecanum-wheel-car-ble-voice-stm32")
	res := CompileProject(p, "auto")
	if res == nil || !res.OK {
		if res != nil {
			t.Fatalf("compile failed: %s\n%s", res.Message, res.Output)
		}
		t.Fatal("compile returned nil")
	}
	if len(res.Firmware) == 0 {
		t.Fatal("compile reported OK without firmware artifacts")
	}
}
