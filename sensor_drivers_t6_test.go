package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSensorDriversT6PatchSemantics(t *testing.T) {
	path := os.Getenv("TILEMCU_T6_PATCH")
	if path == "" {
		t.Skip("set TILEMCU_T6_PATCH to run")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Families []struct {
			ID, Interface, DefaultBus, DefaultPin, DefaultAddr, SDKStatus string
			NoSDKRequired                                               bool
			TypicalCircuitAndParams, MCUUsage                           string
		} `json:"families"`
		Models []struct {
			Family, Model, Interface, DefaultBus, SDKStatus string
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Families) != 16 || len(p.Models) != 606 {
		t.Fatalf("families=%d models=%d, want 16/606", len(p.Families), len(p.Models))
	}
	byID := map[string]bool{}
	for _, f := range p.Families {
		byID[f.ID] = true
		if strings.HasPrefix(f.ID, "gap_parts_s25") || strings.Contains(f.ID, "s25") ||
			strings.Contains(f.ID, "s26") || strings.Contains(f.ID, "s27") ||
			strings.Contains(f.ID, "s29") || strings.Contains(f.ID, "s30") {
			if !strings.HasPrefix(f.DefaultBus, "ADC") || !strings.HasPrefix(f.Interface, "ADC") {
				t.Errorf("%s analog family not ADC: %s / %s", f.ID, f.Interface, f.DefaultBus)
			}
		}
		if strings.Contains(f.ID, "s21") || strings.Contains(f.ID, "s23") || strings.Contains(f.ID, "s28") {
			if !strings.HasPrefix(f.DefaultBus, "GPIO") || !strings.HasPrefix(f.Interface, "GPIO") {
				t.Errorf("%s switch family not GPIO: %s / %s", f.ID, f.Interface, f.DefaultBus)
			}
		}
		if f.SDKStatus == "no_sdk_required" && (f.TypicalCircuitAndParams == "" || f.MCUUsage == "") {
			t.Errorf("%s no_sdk_required missing params/MCU usage", f.ID)
		}
	}
	if !byID["gap_parts_s31"] || !byID["gap_parts_s32"] {
		t.Fatal("missing s31/s32")
	}
}

func TestSensorDriversT6CGCC(t *testing.T) {
	gcc := integrationFinalGCC(t)
	dir := t.TempDir()
	hal := `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#include <string.h>
void tile_delay_ms(unsigned ms);
void tile_i2c_write_reg(const char *instance, int addr, int reg, int value);
void tile_i2c_write_bytes(const char *instance, int addr, int control, const unsigned char *data, int len);
int tile_i2c_read_reg(const char *instance, int addr, int reg);
uint8_t tile_spi_transfer(const char *instance, uint8_t value);
#endif
`
	src, err := os.ReadFile(SensorDriverT6CSource)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tile_hal.h"), []byte(hal), 0644); err != nil {
		t.Fatal(err)
	}
	mainC := "#include \"tile_hal.h\"\n#include \"sensor_drivers_t6_c.inc\"\n" +
		"int t6_probe(const char *md, const char *ch, int *out) { return tile_t6_refine(md, ch, out); }\n"
	if err := os.WriteFile(filepath.Join(dir, "t6_probe.c"), []byte(mainC), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sensor_drivers_t6_c.inc"), src, 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-c", "t6_probe.c", "-o", "t6_probe.o")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc -std=c11 -Wall -Wextra -c t6_probe.c failed: %v\n%s", err, string(out))
	}
	t.Logf("gcc -std=c11 -Wall -Wextra -c t6_probe.c output (empty = clean):\n%s", string(out))
}
