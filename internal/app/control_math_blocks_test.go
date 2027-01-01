package app

import (
	"os"
	"strings"
	"testing"
)

func TestStandardPIDAndMathBlocksCodegen(t *testing.T) {
	for _, bt := range []string{"pid.step", "math.clamp", "math.map"} {
		if BlockDefByType(bt) == nil {
			t.Fatalf("missing block definition %s", bt)
		}
	}
	p := NewProject("control-math-test", "STM32F103C8T6")
	p.Main().Blocks = []*Block{
		{ID: "pid1", Type: "pid.step", Params: map[string]string{"output_var": "fan_pid", "setpoint": "25", "feedback": "temp_c", "direction": "反作用（散热/降温：反馈高→输出增大）", "kp": "2.0", "ki": "0.15", "kd": "0.2"}},
		{ID: "clamp1", Type: "math.clamp", Params: map[string]string{"variable": "duty_safe", "value": "fan_pid", "min": "0", "max": "100"}},
		{ID: "map1", Type: "math.map", Params: map[string]string{"variable": "duty_pct", "value": "adc_raw", "in_min": "0", "in_max": "4095", "out_min": "0", "out_max": "100", "clamp": "是"}},
	}
	p.Main().Edges = []Edge{
		{From: "pid1", FromPort: "out", To: "clamp1", ToPort: "in"},
		{From: "clamp1", FromPort: "out", To: "map1", ToPort: "in"},
	}
	gp := GenerateProject(p)
	files := map[string]string{}
	for _, f := range gp.Files {
		files[f.Path] = f.Content
	}
	mainC := files["Core/Src/main.c"]
	blocksH := files["Core/Inc/blocks.h"]
	for _, want := range []string{
		"tile_pid_state_t pid_state_pid1",
		"tile_pid_step(&pid_state_pid1",
		"fan_pid = (int)(pid_out_pid1",
		"clamp_v_clamp1",
		"map_span_map1",
		"duty_pct = (int)(map_v_map1",
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated main.c missing %q\n%s", want, mainC)
		}
	}
	for _, want := range []string{"tile_pid_state_t", "tile_pid_step", "tile_fuzzy_pid_step"} {
		if !strings.Contains(blocksH, want) {
			t.Errorf("generated blocks.h missing %q", want)
		}
	}
	raw, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "return ok ? len : 0;") {
		t.Error("software I2C read_bytes must return 0 on address NACK")
	}
}
