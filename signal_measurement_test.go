package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSignalCategoryAndBlocksRegistered(t *testing.T) {
	if BlockDefByType("wave.start") == nil || BlockDefByType("scope.capture") == nil || BlockDefByType("power.measure") == nil {
		t.Fatalf("signal blocks not registered")
	}
	foundCat := false
	for _, c := range blockCategories {
		if c == CatSignal {
			foundCat = true
		}
	}
	if !foundCat {
		t.Fatalf("CatSignal missing from blockCategories")
	}
	for _, typ := range []string{"pwm.update", "pwm.stop", "wave.start", "wave.update", "wave.stop", "fourier.coeff",
		"scope.capture", "scope.measure", "scope.metric", "scope.fft", "scope.plot_oled", "scope.uart_dump",
		"power.init", "power.measure", "power.metric", "power.reset"} {
		if def := BlockDefByType(typ); def == nil {
			t.Fatalf("block not registered: %s", typ)
		}
	}
}

func signalHostCompileArgs(dir, out string) []string {
	args := []string{"-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c"}
	for _, f := range []string{"Core/Src/oled.c", "Core/Src/oled_font.c"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err == nil {
			args = append(args, f)
		}
	}
	return append(args, "-o", out)
}

func TestSignalTemplatesExistAndGenerate(t *testing.T) {
	ids := []string{"waveform-generator", "fourier-synthesis", "oscilloscope-oled", "power-meter", "pwm-dynamic"}
	for _, id := range ids {
		tpl := TemplateByID(id)
		if tpl == nil {
			t.Fatalf("template metadata missing: %s", id)
		}
		p := tpl.Build()
		if p == nil || len(p.Main().Blocks) == 0 {
			t.Fatalf("template build failed: %s", id)
		}
		gp := GenerateProject(p)
		if len(gp.Files) == 0 {
			t.Fatalf("template generated no files: %s", id)
		}
	}
	// Check generated code covers runtime APIs.
	checks := map[string][]string{
		"waveform-generator":  {"tile_wave_start(", "tile_wave_update("},
		"fourier-synthesis":   {"tile_fourier_set_coeff(", "tile_wave_start("},
		"oscilloscope-oled":   {"tile_scope_capture(", "tile_scope_measure(", "tile_scope_fft(", "tile_scope_metric(", "tile_scope_render_bitmap(", "tile_scope_uart_dump(", "oled_show_image("},
		"power-meter":         {"tile_power_init(", "tile_power_measure(", "tile_power_metric("},
		"pwm-dynamic":         {"tile_pwm_output(", "tile_pwm_update("},
	}
	for id, needles := range checks {
		p := TemplateByID(id).Build()
		gp := GenerateProject(p)
		all := ""
		for _, f := range gp.Files {
			all += f.Content + "\n"
		}
		for _, needle := range needles {
			if !strings.Contains(all, needle) {
				t.Fatalf("template %s generated code missing %q", id, needle)
			}
		}
	}
}

func TestSignalTemplatesHostCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	for _, id := range []string{"waveform-generator", "fourier-synthesis", "oscilloscope-oled", "power-meter", "pwm-dynamic"} {
		p := TemplateByID(id).Build()
		gp := GenerateProject(p)
		dir := t.TempDir()
		writeGeneratedProject(t, dir, gp)
		out := filepath.Join(dir, id+".exe")
		cmd := exec.Command(gcc, signalHostCompileArgs(dir, out)...)
		cmd.Dir = dir
		if dump, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("template %s host compile failed: %v\n%s", id, err, string(dump)[:min(len(dump), 6000)])
		}
	}
}

func buildFiniteSignalProject() *Project {
	p := NewProject("signal-finite-test", "STM32F103C8T6")
	main := p.Main()
	prevID := ""
	add := func(typ string, params map[string]string) *Block {
		b := p.AddBlock(main, typ, 0, 0)
		for k, v := range params {
			b.Params[k] = v
		}
		if prevID != "" {
			main.Edges = append(main.Edges, Edge{
				ID: fmt.Sprintf("e%d", len(main.Edges)+1), From: prevID, FromPort: "out", To: b.ID, ToPort: "in",
			})
		}
		prevID = b.ID
		return b
	}
	add("pwm.output", map[string]string{"instance": "TIM3", "channel": "CH1", "pin": "PA6", "frequency": "1000", "duty": "30"})
	add("pwm.update", map[string]string{"instance": "TIM3", "channel": "CH1", "pin": "PA6", "frequency": "2000", "duty": "60"})
	add("pwm.stop", map[string]string{"instance": "TIM3", "channel": "CH1"})
	add("fourier.coeff", map[string]string{"harmonic": "1", "cos_x1000": "0", "sin_x1000": "1000"})
	add("wave.start", map[string]string{"instance": "TIM3", "channel": "CH1", "pin": "PA6", "waveform": "正弦波", "freq_hz": "100", "carrier_hz": "20000", "harmonics": "5", "amp_pct": "80", "bias_pct": "50", "phase_deg": "0"})
	add("wave.update", map[string]string{"freq_hz": "200", "amp_pct": "70", "bias_pct": "50", "phase_deg": "0"})
	add("wave.stop", nil)
	add("scope.capture", map[string]string{"instance": "ADC1", "channel": "0", "sample_count": "128", "sample_rate_hz": "10000", "trigger": "软件立即", "trigger_level_pct": "50"})
	add("scope.measure", map[string]string{"vref_mv": "3300", "vdiv_x10": "10"})
	add("scope.metric", map[string]string{"metric": "峰峰值 (mV)", "variable": "scope_vpp"})
	add("scope.fft", map[string]string{"sample_rate_hz": "10000"})
	add("scope.plot_oled", nil)
	add("scope.uart_dump", map[string]string{"instance": "USART1", "max_points": "16"})
	add("power.init", map[string]string{"v_channel": "0", "i_channel": "1", "vref_mv": "3300", "vdiv_x10": "10", "i_mv_per_a": "100", "i_zero_pct": "0", "sample_count": "64", "sample_rate_hz": "2000"})
	add("power.measure", nil)
	add("power.metric", map[string]string{"metric": "有功功率 (mW)", "variable": "power_mw"})
	add("power.reset", nil)
	return p
}

func TestSignalRuntimeHostSimulationRuns(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	p := buildFiniteSignalProject()
	gp := GenerateProject(p)
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "sim.exe")
	cmd := exec.Command(gcc, signalHostCompileArgs(dir, out)...)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("host compile failed: %v\n%s", err, string(dump)[:min(len(dump), 6000)])
	}
	run := exec.Command(out)
	run.Dir = dir
	dump, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("host sim run failed: %v\n%s", err, string(dump))
	}
	text := string(dump)
	for _, needle := range []string{"[wave] start", "[wave] update", "[wave] stop", "[scope] capture", "[scope] measure", "[scope] fft", "[power] measure"} {
		if !strings.Contains(text, needle) {
			t.Fatalf("host sim output missing %q:\n%s", needle, text)
		}
	}
}

func TestSignalRuntimeRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildFiniteSignalProject()
	p.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(p)
	if !gen.RealSDK {
		t.Fatalf("expected real SDK project, warnings=%v", gen.Warnings)
	}
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gen)
	env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd := exec.Command(makeTool, "-j4")
	cmd.Dir = dir
	cmd.Env = env
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("real export build failed: %v\n%s", err, string(dump)[max(0, len(dump)-12000):])
	}
}