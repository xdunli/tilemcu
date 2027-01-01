package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// loraAuditStubH is a minimal tile_hal.h implementation so the generated
// self-contained LoRa driver headers can be compiled standalone with gcc.
const loraAuditStubH = `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#include <stddef.h>
typedef enum { TILE_GPIO_OUT_PP = 0, TILE_GPIO_OUT_OD, TILE_GPIO_IN_PULLUP, TILE_GPIO_IN_PULLDOWN, TILE_GPIO_IN_FLOATING, TILE_GPIO_ANALOG } tile_gpio_mode_t;
typedef enum { TILE_EDGE_RISING = 0, TILE_EDGE_FALLING, TILE_EDGE_BOTH } tile_edge_t;
void tile_trace(const char *msg);
void tile_delay_ms(unsigned ms);
void tile_gpio_init(const char *pin, tile_gpio_mode_t mode);
void tile_gpio_write(const char *pin, int level);
int  tile_gpio_read(const char *pin);
void tile_exti_attach(const char *pin, tile_edge_t edge, void (*handler)(void));
void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs);
uint8_t tile_spi_transfer(const char *instance, uint8_t value);
#endif
`

// loraAuditStubC implements the stub HAL functions (no-op) so gcc links nothing.
const loraAuditStubC = `#include "tile_hal.h"
void tile_trace(const char *msg) { (void)msg; }
void tile_delay_ms(unsigned ms) { (void)ms; }
void tile_gpio_init(const char *pin, tile_gpio_mode_t mode) { (void)pin; (void)mode; }
void tile_gpio_write(const char *pin, int level) { (void)pin; (void)level; }
int  tile_gpio_read(const char *pin) { (void)pin; return 0; }
void tile_exti_attach(const char *pin, tile_edge_t edge, void (*handler)(void)) { (void)pin; (void)edge; (void)handler; }
void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs) { (void)instance; (void)sck; (void)mosi; (void)miso; (void)cs; }
uint8_t tile_spi_transfer(const char *instance, uint8_t value) { (void)instance; return value; }
`

// TestLoraDriverAudit generates the driver header for each representative LoRa
// module, asserts the key register/opcode tokens are present, then compiles the
// generated header with a HAL stub using gcc -std=c11 -Wall -Wextra -c.
func TestLoraDriverAudit(t *testing.T) {
	type auditCase struct {
		model string
		want  []string
		bad   []string
	}
	cases := []auditCase{
		{
			model: "Ra-01", // SX1278 (SX127x)
			want: []string{
				"ReadReg(0x10)",                     // FifoRxCurrentAddr
				"WriteReg(0x0D,",                    // FifoAddrPtr
				"WriteReg(0x26, ((1u << sf) >= 16u", // LDRO generic formula
				"WriteReg(0x4D, (power_dbm >= 20) ? 0x87 : 0x84)",
				"工程占位示例",
			},
			bad: []string{
				"{{SECRET",
				"0x4D, 0x87); /* PaDac：+20dBm 高功率 */\n    __P___WriteReg(0x0C",
			},
		},
		{
			model: "Ra-01S", // SX1268 (SX126x)
			want: []string{
				"mod[3] = ((1u << sf) >= 16u * (unsigned)bw_khz) ? 0x01 : 0x00;",
				"strstr(\"Ra-01S\"",
				"工程占位示例",
			},
			bad: []string{"{{SECRET"},
		},
		{
			model: "Ra-01SC", // LLCC68
			want: []string{
				"strstr(\"Ra-01SC\"",
				"? 11 : 12",
				"mod[3] = ((1u << sf) >= 16u * (unsigned)bw_khz) ? 0x01 : 0x00;",
				"工程占位示例",
			},
			bad: []string{"{{SECRET"},
		},
		{
			model: "Ra-05", // SX1281 (SX128x)
			want: []string{
				"mod[0] = (uint8_t)(sf << 4);",
				"mod[1] = 0x0A;",
				"mod[1] = 0x18;",
				"mod[1] = 0x26;",
				"mod[1] = 0x34;",
				"WriteReg16(0x0925",
				"WriteReg16(0x093C",
				"工程占位示例",
			},
			bad: []string{"{{SECRET"},
		},
		{
			model: "Ra-11", // LR1121
			want: []string{
				"SpiCmd(0x0210, pkt, 6);",
				"SpiCmd(0x0209, rx, 3);",
				"工程占位示例",
			},
			bad: []string{"{{SECRET", "0x0210, pkt, 7"},
		},
		{
			model: "Ra-20", // LR2021
			want: []string{
				"SpiCmd(0x0221, pkt, 4);",
				"工程占位示例",
			},
			bad: []string{"{{SECRET"},
		},
	}

	gcc, gccErr := exec.LookPath("gcc")
	dir := t.TempDir()
	stubH := filepath.Join(dir, "tile_hal.h")
	stubC := filepath.Join(dir, "stub.c")
	if err := os.WriteFile(stubH, []byte(loraAuditStubH), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stubC, []byte(loraAuditStubC), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range cases {
		mod := ModuleByName(tc.model)
		if mod == nil {
			t.Fatalf("module %s not found", tc.model)
		}
		h := ModuleDriverHeader(*mod)
		if strings.TrimSpace(h) == "" {
			t.Fatalf("%s: empty driver header", tc.model)
		}
		for _, want := range tc.want {
			if !strings.Contains(h, want) {
				t.Errorf("%s: driver missing %q", tc.model, want)
			}
		}
		for _, bad := range tc.bad {
			if strings.Contains(h, bad) {
				t.Errorf("%s: driver must not contain %q", tc.model, bad)
			}
		}

		// Compile the generated header standalone with gcc to prove it is
		// self-consistent C11 (no missing HAL symbols or syntax errors).
		if gccErr != nil {
			t.Logf("gcc not in PATH; skipping compile for %s", tc.model)
			continue
		}
		slug := strings.NewReplacer("-", "_", " ", "_").Replace(tc.model)
		driverH := filepath.Join(dir, "driver_"+slug+".h")
		if err := os.WriteFile(driverH, []byte(h), 0o644); err != nil {
			t.Fatal(err)
		}
		mainC := filepath.Join(dir, "main_"+slug+".c")
		src := "#include \"driver_" + slug + ".h\"\nint main(void){ return 0; }\n"
		if err := os.WriteFile(mainC, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-c",
			"-I", dir, mainC, "-o", filepath.Join(dir, "main_"+slug+".o"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: gcc compile failed: %v\n%s", tc.model, err, string(out))
		}
		t.Logf("gcc OK: %s (%s, %s)", tc.model, mod.Chip, mod.Profile)
	}
}

// TestLoraMultiDriverAudit checks the shared multi-instance driver header.
func TestLoraMultiDriverAudit(t *testing.T) {
	h := loraMultiDriverHeaderSource()
	if strings.TrimSpace(h) == "" {
		t.Fatal("loraMultiDriverHeaderSource is empty")
	}
	for _, want := range []string{
		"mod[3] = ((1u << sf) >= 16u * (unsigned)bw_khz) ? 0x01 : 0x00;",
		"00000000000000000000000000000000",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("multi driver missing %q", want)
		}
	}
	if strings.Contains(h, "{{SECRET") {
		t.Error("multi driver must not contain secret placeholder")
	}
	if strings.Contains(h, "0x0210, pkt, 7") {
		t.Error("multi driver LR11xx SetPacketParams must be 6 bytes")
	}

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tile_hal.h"), []byte(loraAuditStubH), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tilemcu_lora_multi.h"), []byte(h), 0o644); err != nil {
		t.Fatal(err)
	}
	mainC := filepath.Join(dir, "main_multi.c")
	if err := os.WriteFile(mainC, []byte("#include \"tilemcu_lora_multi.h\"\nint main(void){ return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-c",
		"-I", dir, mainC, "-o", filepath.Join(dir, "main_multi.o"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("multi driver gcc compile failed: %v\n%s", err, string(out))
	}
	t.Log("gcc OK: loraMultiDriverHeader")
}
