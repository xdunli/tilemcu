//go:build !js

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGapModulesV3_BasicIntegrity(t *testing.T) {
	mods := GapModulesV3()
	if len(mods) < 20 {
		t.Fatalf("expected >=20 v3 modules, got %d", len(mods))
	}
	seenName := map[string]bool{}
	seenSlug := map[string]bool{}
	for _, m := range mods {
		if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Slug) == "" {
			t.Fatalf("empty name/slug: %+v", m)
		}
		ln := strings.ToLower(m.Name)
		ls := strings.ToLower(m.Slug)
		if seenName[ln] {
			t.Fatalf("duplicate v3 name: %s", m.Name)
		}
		if seenSlug[ls] {
			t.Fatalf("duplicate v3 slug: %s", m.Slug)
		}
		seenName[ln] = true
		seenSlug[ls] = true
		// required metadata fields
		for k, v := range map[string]string{
			"Vendor": m.Vendor, "VendorEN": m.VendorEN, "Category": m.Category,
			"CategoryName": m.CategoryName, "Interface": m.Interface, "Chip": m.Chip,
			"Profile": m.Profile, "Frequency": m.Frequency, "DriverDir": m.DriverDir,
			"Summary": m.Summary, "OfficialSDK": m.OfficialSDK, "OfficialURL": m.OfficialURL,
			"UsageNote": m.UsageNote, "Protocol": m.Protocol,
		} {
			if strings.TrimSpace(v) == "" {
				t.Fatalf("%s missing field %s", m.Name, k)
			}
		}
		// no duplicate against v1/v2
		if ModuleByName(m.Name) != nil {
			t.Fatalf("v3 module collides with existing module name: %s", m.Name)
		}
	}
}

func TestGapModulesV3_NoDuplicateWithExistingSlugs(t *testing.T) {
	existing := map[string]bool{}
	for _, m := range moduleDB {
		existing[strings.ToLower(m.Slug)] = true
	}
	for _, m := range GapModulesV3() {
		if existing[strings.ToLower(m.Slug)] {
			t.Fatalf("v3 slug collides with existing: %s", m.Slug)
		}
	}
}

func TestGapModulesV3_DriverHeaderCompiles(t *testing.T) {
	gcc := findGCCV3(t)
	mods := GapModulesV3()
	// Pick representative modules: w5x00, mcp2515, rui3_lorawan_at, and a blocked one.
	want := map[string]bool{"w5x00": false, "mcp2515": false, "rui3_lorawan_at": false, "none": false}
	picked := []ModuleSpec{}
	for _, m := range mods {
		p := strings.ToLower(m.Profile)
		if _, ok := want[p]; ok && !want[p] {
			picked = append(picked, m)
			want[p] = true
		}
	}
	for p, ok := range want {
		if !ok {
			t.Fatalf("missing representative profile in v3 batch: %s", p)
		}
	}

	for _, m := range picked {
		m := m
		t.Run(m.Profile+"_"+sanitizeName(m.Name), func(t *testing.T) {
			header := ModuleDriverHeaderV3(m)
			if strings.TrimSpace(header) == "" {
				t.Fatalf("empty header for %s", m.Name)
			}
			// blocked profile must not expose fake init/send/receive API
			if strings.ToLower(m.Profile) == "none" {
				if strings.Contains(header, "_Init(") || strings.Contains(header, "_Send(") {
					t.Fatalf("blocked module must not expose driver API: %s", m.Name)
				}
				return
			}
			// real driver must expose Init
			if !strings.Contains(header, "_Init(") {
				t.Fatalf("real driver missing _Init for %s", m.Name)
			}
			// compile a tiny C file that includes the header
			dir := t.TempDir()
			hName := "drv_" + strings.ToLower(m.Slug) + ".h"
			if err := os.WriteFile(filepath.Join(dir, hName), []byte(header), 0644); err != nil {
				t.Fatal(err)
			}
			mainC := "#include \"tile_hal.h\"\n#include \"" + hName + "\"\nint main(void){ return 0; }\n"
			if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(mainC), 0644); err != nil {
				t.Fatal(err)
			}
			// compile using stub tile_hal
			stub := filepath.Join(dir, "tile_hal.h")
			if err := os.WriteFile(stub, []byte(tileHalStubV3()), 0644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(gcc, "-c", "main.c", "-I.", "-std=c99", "-Wall", "-Wextra", "-Werror")
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("gcc compile failed for %s (%s): %v\n%s", m.Name, m.Profile, err, string(out))
			}
		})
	}
}

func findGCCV3(t *testing.T) string {
	t.Helper()
	candidates := []string{"gcc"}
	if runtime.GOOS == "windows" {
		candidates = []string{
			`C:\mingw64\bin\gcc.exe`,
			`D:\msys64\mingw64\bin\gcc.exe`,
			`C:\msys64\mingw64\bin\gcc.exe`,
			"gcc",
		}
	}
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
		if filepath.IsAbs(c) {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
	}
	t.Skip("gcc not found")
	return ""
}

func sanitizeName(s string) string {
	r := strings.NewReplacer("-", "_", " ", "_", ".", "_", "/", "_")
	return r.Replace(s)
}

func tileHalStubV3() string {
	return `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#include <stddef.h>
#include <stdio.h>
#include <string.h>
typedef enum { TILE_GPIO_OUT_PP=0, TILE_GPIO_IN_PULLUP=1, TILE_GPIO_IN_PULLDOWN=2 } tile_gpio_mode_t;
typedef enum { TILE_EDGE_FALLING=0, TILE_EDGE_RISING=1 } tile_exti_edge_t;
typedef void (*tile_exti_cb_t)(void);
typedef void (*tile_uart_rx_cb_t)(const uint8_t *data, int len);
static inline void tile_gpio_init(const char*pin, tile_gpio_mode_t mode){(void)pin;(void)mode;}
static inline void tile_gpio_write(const char*pin,int v){(void)pin;(void)v;}
static inline int tile_gpio_read(const char*pin){(void)pin;return 0;}
static inline void tile_delay_ms(unsigned ms){(void)ms;}
static inline unsigned tile_millis(void){return 0;}
static inline void tile_exti_attach(const char*pin,tile_exti_edge_t edge,tile_exti_cb_t cb){(void)pin;(void)edge;(void)cb;}
static inline uint8_t tile_spi_transfer(const char*bus,uint8_t v){(void)bus;return v;}
static inline void tile_spi_write(const char*bus,const uint8_t*data,int len){(void)bus;(void)data;(void)len;}
static inline void tile_spi_read(const char*bus,uint8_t*data,int len){(void)bus;(void)data;(void)len;}
static inline void tile_uart_send(const char*uart,const char*s){(void)uart;(void)s;}
static inline void tile_uart_send_bytes(const char*uart,const uint8_t*data,int len){(void)uart;(void)data;(void)len;}
static inline int tile_uart_recv(const char*uart,uint8_t*buf,int max_len){(void)uart;(void)buf;(void)max_len;return 0;}
static inline void tile_uart_set_rx_callback(const char*uart,tile_uart_rx_cb_t cb){(void)uart;(void)cb;}
static inline int tile_at_command(const char*uart,const char*cmd,const char*expect,int timeout_ms,char*resp,int resp_len){(void)uart;(void)cmd;(void)expect;(void)timeout_ms;(void)resp;(void)resp_len;return 1;}
static inline void tile_trace(const char*msg){(void)msg;}
#endif
`
}
