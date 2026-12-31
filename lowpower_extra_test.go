package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func addModelBlockByOp(t *testing.T, p *Project, r *Routine, family, model, opType, suffix string) *Block {
	t.Helper()
	for _, d := range ModelBlocksForComponentModel(family, model) {
		if d.OpType == opType && strings.Contains(d.Name, suffix) {
			b := p.AddBlock(r, d.Type, 0, 0)
			if b == nil {
				t.Fatalf("add model block %s failed", d.Type)
			}
			return b
		}
	}
	t.Fatalf("model block %s/%s/%s/%s not found", family, model, opType, suffix)
	return nil
}

func setComponentWiring(b *Block, pin, bus, addr string) {
	if _, ok := b.Params["pin"]; ok {
		b.Params["pin"] = pin
	}
	if _, ok := b.Params["bus"]; ok {
		b.Params["bus"] = bus
	}
	if _, ok := b.Params["address"]; ok {
		b.Params["address"] = addr
	}
}

func buildSensorLowPowerProject(t *testing.T) *Project {
	p := NewProject("sensor_lowpower", "STM32F103C8T6")
	main := p.Main()
	var prev *Block
	add := func(b *Block) {
		if prev != nil {
			p.AddEdge(main, prev.ID, "out", b.ID, "in")
		}
		prev = b
	}
	// 新传感器：初始化 + 读取/控制 + 低功耗三件套
	sensors := []struct {
		family, model, pin, bus, addr string
		readOp                        string
		writeOp                       string
	}{
		{"photo_lm393", "光敏电阻模块", "PA0", "ADC1", "", "component.read", "component.write"},
		{"ntc", "NTC 热敏电阻模块", "PA1", "ADC1", "", "component.read", "component.write"},
		{"ir_obstacle", "反射式红外避障模块", "PA2", "ADC1", "", "component.read", "component.write"},
		{"env_multi", "环境传感器", "PB6", "I2C1", "0x76", "component.read", "component.write"},
		{"sevenseg", "四位共阳数码管", "PB0", "GPIO", "", "", "component.write"},
		{"pwm_led", "LED 灯板", "PA8", "PWM", "", "", "component.write"},
		{"water_flow", "水流量传感器", "PA3", "GPIO", "", "component.read", "component.write"},
		{"color", "颜色传感器", "PB6", "I2C1", "0x29", "component.read", "component.write"},
	}
	for _, s := range sensors {
		initB := addModelBlockByOp(t, p, main, s.family, s.model, "component.init", "初始化")
		setComponentWiring(initB, s.pin, s.bus, s.addr)
		add(initB)
		if s.readOp != "" {
			readB := addModelBlockByOp(t, p, main, s.family, s.model, s.readOp, "")
			setComponentWiring(readB, s.pin, s.bus, s.addr)
			add(readB)
		}
		for _, op := range []string{"component.sleep", "component.deep_sleep", "component.wake"} {
			b := addModelBlockByOp(t, p, main, s.family, s.model, op, "")
			setComponentWiring(b, s.pin, s.bus, s.addr)
			add(b)
		}
	}
	// MCU 低功耗：两种模式、两种唤醒源
	for i := 0; i < 2; i++ {
		lp := p.AddBlock(main, "power.lowpower", 0, 0)
		lp.Params["wake_pin"] = "PA0"
		add(lp)
	}
	// 无线模组：LoRa SPI 与 ESP8266 AT 的睡眠 / 深睡 / 唤醒
	for _, m := range []string{"Ra-01", "ESP-01S"} {
		initDef := ModelBlocksForModule(m)
		if len(initDef) == 0 {
			continue
		}
		initB := p.AddBlock(main, initDef[0].Type, 0, 0)
		add(initB)
		for _, op := range []string{"module.sleep", "module.deep_sleep", "module.wake"} {
			b := p.AddBlock(main, op, 0, 0)
			b.Params["module"] = m
			add(b)
		}
	}
	return p
}

func TestSensorAndLowPowerHostCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	p := buildSensorLowPowerProject(t)
	gp := GenerateProject(p)
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "sim.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("new sensor/lowpower host compile failed: %v\n%s", err, string(dump)[:min(len(dump), 8000)])
	}
	run := exec.Command(out)
	run.Dir = dir
	if dump, err := run.CombinedOutput(); err != nil {
		t.Fatalf("host simulation failed: %v\n%s", err, string(dump))
	}
}

func TestSensorAndLowPowerRealExportCompile(t *testing.T) {
	if !hasLocalSDKPack("stm32f1-hal") {
		t.Skip("local stm32f1-hal SDK pack is not installed")
	}
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildSensorLowPowerProject(t)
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
