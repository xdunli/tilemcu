package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExpandedSensorCatalogSearch(t *testing.T) {
	queries := []string{
		"SHT30", "SHT45", "TMP36", "MCP9808", "MAX31855", "AD8495", "PT100", "WZP-PT100", "MLX90614", "AMG8833", "AD590",
		"HIH4000", "HS1101", "BMP390", "LPS22HB", "MS5611", "SEN0193", "HDS10", "翻斗式雨量计", "GUVA-S12SD",
		"MQ-3", "MQ-135", "ZMQ-135", "ME3-CO", "ZE03-H2S", "ZE04B", "ZPHS01", "MH-Z19B", "SGP30", "CCS811", "TGS2600", "WSP2110", "4R-PID", "KE-25", "4OXV", "PMS5003", "SDS011", "GP2Y1010AU0F",
		"BH1790", "TSL2591", "VEML7700", "LTR390UV", "APDS9960", "TCS34725", "VS1838B", "EE-SX670", "E3F-DS10C4", "安全光幕BWC40-04H", "KY-026",
		"VL53L0X", "TF-Luna", "LD06", "RPLIDAR A2", "JSN-SR04T", "RCWL-0516", "LD2410",
		"MPU6050", "ICM-20948", "BMI270", "ADXL345", "QMC5883L", "AS5600",
		"ACS712", "ZMPT101B", "SCT-013", "PZEM-004T", "HLW8012", "A3144", "WCS1800",
		"HX711", "FSR402", "MPX5700DP", "XGZP6847A", "浮球开关", "涡街流量计", "电磁流量计",
		"LJ12A3-4-Z/BX", "E2E-X5ME1", "SN04-N", "TL-W5MC1", "LJC18A3-H-Z-BX",
		"MAX30102", "AD8232", "PulseSensor", "TTP223", "AS608",
		"EC11", "LVDT", "光栅尺", "限位开关",
		"RC522", "PN532", "OV2640", "HuskyLens", "SU-03T", "氨氮传感器", "JXBS-3001", "轴承振动传感器",
	}
	for _, q := range queries {
		defs := SearchModelBlocks(q)
		if len(defs) == 0 {
			t.Errorf("model %q not searchable", q)
			continue
		}
		hasInit, hasOp := false, false
		for _, d := range defs {
			if d.OpType == "component.init" || d.OpType == "module.init" {
				hasInit = true
			}
			if d.OpType == "component.read" || d.OpType == "component.write" {
				hasOp = true
			}
		}
		if !hasInit {
			t.Errorf("model %q search results lack its own init block", q)
		}
		if !hasOp {
			t.Errorf("model %q search results lack read/write block", q)
		}
	}
}

func TestExpandedSensorFamiliesCompile(t *testing.T) {
	gcc := ""
	if p, err := exec.LookPath("gcc"); err == nil {
		gcc = p
	} else if _, err := os.Stat(`F:\Toolchains\mingw64\bin\gcc.exe`); err == nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	p := NewProject("expanded_catalog", "STM32F103C8T6")
	main := p.Main()
	var prev *Block
	add := func(b *Block) {
		if prev != nil {
			p.AddEdge(main, prev.ID, "out", b.ID, "in")
		}
		prev = b
	}
	type item struct{ family, model string }
	for _, it := range []item{
		{"temp_digital", "SHT30"},
		{"gas_electrochem", "ME3-CO"},
		{"weather", "三杯式风速传感器"},
		{"photoelectric", "EE-SX670"},
		{"radar", "LD2410"},
		{"camera", "OV2640"},
		{"encoder", "AS5600"},
		{"pressure_industrial", "压力传感器"},
		{"rfid", "RC522"},
		{"fingerprint", "AS608"},
	} {
		initB := addModelBlockByOp(t, p, main, it.family, it.model, "component.init", "初始化")
		add(initB)
		for _, op := range []string{"component.read", "component.write", "component.sleep"} {
			b := addModelBlockByOp(t, p, main, it.family, it.model, op, "")
			add(b)
		}
	}
	gp := GenerateProject(p)
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	out := filepath.Join(dir, "sim.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c", "-o", out)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("expanded catalog host compile failed: %v\n%s", err, string(dump)[max(0, len(dump)-6000):])
	}
	run := exec.Command(out)
	run.Dir = dir
	if dump, err := run.CombinedOutput(); err != nil {
		t.Fatalf("expanded catalog simulation failed: %v\n%s", err, string(dump))
	}
}
