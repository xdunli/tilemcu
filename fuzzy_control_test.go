package main

import (
	"os"
	"strings"
	"testing"
)

func TestRequestedSensorsAndFuzzyControlCodegen(t *testing.T) {
	// Sensor catalog entries must advertise the exact models the user asked for.
	if c := ComponentByID("dht"); c == nil || !strings.Contains(c.Models, "DHT11") {
		t.Fatal("DHT11 missing from component catalog")
	}
	if c := ComponentByID("co2_uart"); c == nil || !strings.Contains(c.Models, "JW01") {
		t.Fatal("JW01 missing from co2_uart component catalog")
	}
	if c := ComponentByID("light_i2c"); c == nil || !strings.Contains(c.Models, "BH1750FVI") {
		t.Fatal("BH1750FVI missing from light_i2c component catalog")
	}
	if c := ComponentByID("soil"); c == nil || !strings.Contains(c.Models, "电容式土壤湿度") {
		t.Fatal("capacitive soil moisture model missing from soil catalog")
	}
	if c := ComponentByID("mq_gas"); c == nil || !strings.Contains(c.Models, "MQ-135") {
		t.Fatal("MQ-135 missing from mq_gas catalog")
	}
	if c := ComponentByID("gas_electrochem"); c == nil || !strings.Contains(c.Models, "KE-25") {
		t.Fatal("electrochemical oxygen model missing from gas_electrochem catalog")
	}
	for _, bt := range []string{"fuzzy_pid.step", "pwm.dynamic", "relay.hysteresis", "stepper.move"} {
		if BlockDefByType(bt) == nil {
			t.Fatalf("missing control block definition %s", bt)
		}
	}

	p := NewProject("fuzzy-control-test", "STM32F103C8T6")
	blocks := []*Block{
		{ID: "b1", Type: "component.init", Params: map[string]string{"component": "dht", "instance": "dht_room", "model": "DHT11", "pin": "PA0", "bus": "GPIO", "address": "-"}},
		{ID: "b2", Type: "component.read", Params: map[string]string{"component": "dht", "instance": "dht_room", "model": "DHT11", "channel": "temperature_x10", "variable": "temp_x10"}},
		{ID: "b3", Type: "component.init", Params: map[string]string{"component": "light_i2c", "instance": "lux1", "model": "BH1750FVI", "pin": "-", "bus": "I2C1", "address": "0x23"}},
		{ID: "b4", Type: "component.read", Params: map[string]string{"component": "light_i2c", "instance": "lux1", "model": "BH1750FVI", "channel": "lux", "variable": "lux"}},
		{ID: "b5", Type: "component.init", Params: map[string]string{"component": "soil", "instance": "soil1", "model": "电容式土壤湿度传感器", "pin": "PA1", "bus": "ADC1", "address": "-"}},
		{ID: "b6", Type: "component.read", Params: map[string]string{"component": "soil", "instance": "soil1", "model": "电容式土壤湿度传感器", "channel": "moisture", "variable": "soil_moisture"}},
		{ID: "b7", Type: "component.read", Params: map[string]string{"component": "mq_gas", "instance": "mq135", "model": "MQ-135", "channel": "ppm", "variable": "air_ppm"}},
		{ID: "b8", Type: "component.read", Params: map[string]string{"component": "gas_electrochem", "instance": "o2", "model": "KE-25", "channel": "o2_x10", "variable": "o2_x10"}},
		{ID: "b9", Type: "component.read", Params: map[string]string{"component": "co2_uart", "instance": "jw01", "model": "JW01-CO2-V2.2", "channel": "co2", "variable": "co2_ppm"}},
		{ID: "b10", Type: "fuzzy_pid.step", Params: map[string]string{"output_var": "fan_pid", "setpoint": "25", "feedback": "temp_x10", "direction": "反作用（散热/降温：反馈高→输出增大）", "kp": "2.0", "ki": "0.15", "kd": "0.2"}},
		{ID: "b11", Type: "pwm.dynamic", Params: map[string]string{"instance": "TIM3", "channel": "CH1", "pin": "PA6", "frequency": "1000", "duty": "fan_pid"}},
		{ID: "b12", Type: "relay.hysteresis", Params: map[string]string{"pin": "PB0", "input": "fan_pid", "on_threshold": "70", "off_threshold": "30", "active_high": "高电平有效", "min_interval_ms": "2000"}},
		{ID: "b13", Type: "stepper.move", Params: map[string]string{"driver": "ULN2003 四相步进（IN1~IN4）", "in1": "PB6", "in2": "PB7", "in3": "PB8", "in4": "PB9", "steps": "100", "direction": "正转", "step_delay_us": "1000"}},
	}
	var edges []Edge
	for i := 0; i < len(blocks)-1; i++ {
		edges = append(edges, Edge{From: blocks[i].ID, FromPort: "out", To: blocks[i+1].ID, ToPort: "in"})
	}
	p.Main().Blocks = blocks
	p.Main().Edges = edges
	gp := GenerateProject(p)
	files := map[string]string{}
	for _, f := range gp.Files {
		files[f.Path] = f.Content
	}
	mainC := files["Core/Src/main.c"]
	blocksH := files["Core/Inc/blocks.h"]
	for _, want := range []string{
		`tile_component_read_model(`,
		`"temperature_x10"`,
		`"BH1750FVI"`,
		`"电容式土壤湿度传感器"`,
		`"MQ-135"`,
		`"KE-25"`,
		`"JW01-CO2-V2.2"`,
		`tile_fuzzy_pid_step(&fpid_state_b10`,
		`fan_pid = (int)(fpid_out_b10`,
		`tile_pwm_update("TIM3", "CH1", "PA6", 1000, pwm_duty_b11);`,
		`relay_state_b12`,
		`tile_stepper_uln_move("PB6", "PB7", "PB8", "PB9", (int)(100), 1, 1000U, &stepper_st_b13);`,
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated main.c missing %q\n%s", want, mainC)
		}
	}
	for _, want := range []string{
		"tile_fuzzy_pid_step",
		"rule_p[3][3]",
		"tile_fpid_clampf",
		"tile_stepper_uln_move",
		"tile_stepper_stepdir_move",
	} {
		if !strings.Contains(blocksH, want) {
			t.Errorf("generated blocks.h missing control runtime %q", want)
		}
	}

	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	bsc := string(raw)
	for _, want := range []string{
		"bsp_dht_read_raw",
		"bsp_i2c_read16",
		"BH1750",
		"JW01",
		"bsp_mq135_ppm_est",
		"bsp_model_is_oxygen",
		"cal_dry",
		"cal_wet",
		"bsp_analog_adc_channel",
		"g_comp_cur->adc_ch",
	} {
		if !strings.Contains(bsc, want) {
			t.Errorf("bsp_stm32.c missing sensor driver support %q", want)
		}
	}
	if strings.Contains(bsc, "bsp_adc_read(g_comp_bus, 0)") {
		t.Error("bsp_stm32.c still hardcodes analog component reads to ADC channel 0")
	}
}