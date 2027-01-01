package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// componentRuntimeAuditSource returns the TileMCU PC/host simulation component
// runtime source (Core/Src/tile_platform.c) that drives every component.* block.
func componentRuntimeAuditSource(t *testing.T) string {
	t.Helper()
	gp := GenerateProject(NewProject("component-runtime-audit", "audit"))
	src := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if src == "" {
		t.Fatal("generated project missing Core/Src/tile_platform.c")
	}
	return src
}

// TestComponentRuntimeIDAlignment checks that every TILE_COMP_ID_* macro used by
// tile_platform.c matches the 1-based order of ListComponents() (the numbering
// emitted by genCtx.modelIDsHeader and consumed by componentDriverID).
func TestComponentRuntimeIDAlignment(t *testing.T) {
	gp := GenerateProject(NewProject("component-id-align", "audit"))
	header := generatedFileContent(gp, "Core/Inc/tile_model_ids.h")
	if header == "" || generatedFileContent(gp, "Core/Src/tile_platform.c") == "" {
		t.Fatal("generated project missing tile_model_ids.h or tile_platform.c")
	}
	// This test audits the full runtime template for macro coverage; generated
	// projects prune unused component arms, so inspect the template directly.
	plat := lazyChunkString(lazyAssetKindCodegenTemplates, "tilePlatformSource")

	defineRe := regexp.MustCompile(`(?m)^#define\s+(TILE_COMP_ID_[A-Z0-9_]+)\s+(\d+)\s*$`)
	byID := map[int]string{}
	byName := map[string]int{}
	for _, m := range defineRe.FindAllStringSubmatch(header, -1) {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			t.Fatalf("bad macro %s: %v", m[0], err)
		}
		byID[n] = m[1]
		byName[m[1]] = n
	}
	comps := ListComponents()
	if len(byID) != len(comps) {
		t.Fatalf("tile_model_ids.h defines %d IDs, ListComponents() has %d", len(byID), len(comps))
	}
	for i, c := range comps {
		want := fmt.Sprintf("TILE_COMP_ID_%s", strings.ToUpper(c.ID))
		got, ok := byID[i+1]
		if !ok {
			t.Fatalf("ID %d (%s) missing from tile_model_ids.h", i+1, want)
		}
		if got != want {
			t.Fatalf("ID misalignment at %d: tile_model_ids.h has %s, ListComponents()[%d] is %s (%s)",
				i+1, got, i, c.ID, c.Name)
		}
		// Additional families route through an aliased driver family (see
		// componentDriverAlias); their runtime ID is the alias's ID, not i+1.
		wantID := i + 1
		if alias, ok := componentDriverAlias[c.ID]; ok {
			wantID = componentDriverID(alias)
		}
		if id := componentDriverID(c.ID); id != wantID {
			t.Fatalf("componentDriverID(%q) = %d, want %d", c.ID, id, wantID)
		}
	}

	// Every macro referenced in tile_platform.c must exist with the exact value
	// generated above; a stale/renamed macro would silently fall to default:.
	usedRe := regexp.MustCompile(`TILE_COMP_ID_[A-Z0-9_]+`)
	used := map[string]bool{}
	for _, name := range usedRe.FindAllString(plat, -1) {
		used[name] = true
	}
	if len(used) < 60 {
		t.Fatalf("tile_platform.c only references %d TILE_COMP_ID_* macros, expected >=60", len(used))
	}
	for name := range used {
		if _, ok := byName[name]; !ok {
			t.Errorf("tile_platform.c references unknown macro %s (missing from ListComponents())", name)
		}
	}

	// Anchor representative families so an accidental swap in components.go is
	// caught by name as well as by numeric ID.
	anchors := map[string]string{
		"dht": "TILE_COMP_ID_DHT", "ds18b20": "TILE_COMP_ID_DS18B20",
		"th_i2c": "TILE_COMP_ID_TH_I2C", "light_i2c": "TILE_COMP_ID_LIGHT_I2C",
		"imu": "TILE_COMP_ID_IMU", "oled": "TILE_COMP_ID_OLED",
		"relay": "TILE_COMP_ID_RELAY", "soil": "TILE_COMP_ID_SOIL",
		"tds": "TILE_COMP_ID_TDS", "board_dht": "TILE_COMP_ID_BOARD_DHT",
	}
	for id, macro := range anchors {
		want := componentDriverID(id)
		if want <= 0 || byID[want] != macro {
			t.Errorf("anchor %s -> ID %d -> macro %s, want %s", id, want, byID[want], macro)
		}
	}
}

func componentAuditGCC() string {
	if p := os.Getenv("TILEMCU_TEST_GCC"); p != "" {
		return p
	}
	if p, err := exec.LookPath("gcc"); err == nil {
		return p
	}
	for _, p := range []string{`F:\Toolchains\mingw64\bin\gcc.exe`, `/f/Toolchains/mingw64/bin/gcc`} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// TestComponentRuntimeGeneratedProjectCompilesWithGCC generates a project with
// representative component.init/read/write blocks and compiles tile_platform.c
// with gcc -std=c11 -Wall -Wextra -c against a HAL stub.
func TestComponentRuntimeGeneratedProjectCompilesWithGCC(t *testing.T) {
	gcc := componentAuditGCC()
	if gcc == "" {
		t.Skip("gcc not available")
	}
	p := NewProject("component-runtime-gcc", "audit")
	main := p.Main()
	type item struct {
		component, model, channel, value string
	}
	items := []item{
		{"dht", "DHT11", "temperature", ""},
		{"th_i2c", "SHT30", "temperature", ""},
		{"ds18b20", "DS18B20", "temperature", ""},
		{"light_i2c", "BH1750", "lux", ""},
		{"imu", "MPU6050", "accel_x", ""},
		{"soil", "FC-28", "humidity", ""},
		{"tds", "TDS Meter V1.0", "ppm", ""},
		{"relay", "5V Relay", "switch", "on"},
		{"oled", "SSD1306", "text", "hello"},
		// T7 active-chip runtime families: force init/read/write dispatch and
		// compile the generated switch cases for every new family.
		{"t7_eeprom", "AT24C02C-SSHM-T", "value", "0x55"},
		{"t7_spi_nor", "W25Q128JVPIQ", "status", ""},
		{"t7_io_expand", "PCA9555PW(UMW)", "value", "1"},
		{"t7_rtc", "PCF8563T(UMW)", "second", ""},
		{"t7_adc", "ADS1115IDGSR", "value", ""},
		{"t7_dac", "MCP4725A0T-E/CH", "", "1000"},
		{"t7_can", "MCP2515-I/ST", "status", ""},
		{"t7_uart_bridge", "SC16IS752IPW,128", "", "0x03"},
		{"t7_sevenseg", "MAX7219EWG+T", "", "5"},
	}
	var prev string
	for i, it := range items {
		b := p.AddBlock(main, "component.init", 0, float32(i))
		b.Params["component"] = it.component
		b.Params["model"] = it.model
		if prev != "" {
			p.AddEdge(main, prev, "out", b.ID, "in")
		}
		prev = b.ID
		if it.channel != "" {
			rb := p.AddBlock(main, "component.read", 0, float32(i))
			rb.Params["component"] = it.component
			rb.Params["model"] = it.model
			rb.Params["channel"] = it.channel
			rb.Params["variable"] = fmt.Sprintf("comp_val_%d", i)
			p.AddEdge(main, prev, "out", rb.ID, "in")
			prev = rb.ID
		}
		if it.value != "" {
			wb := p.AddBlock(main, "component.write", 0, float32(i))
			wb.Params["component"] = it.component
			wb.Params["model"] = it.model
			wb.Params["channel"] = it.channel
			wb.Params["value"] = it.value
			p.AddEdge(main, prev, "out", wb.ID, "in")
			prev = wb.ID
		}
	}
	gp := GenerateProject(p)
	dir, byPath := writeGeneratedFiles(t, gp)
	mainC := byPath["Core/Src/main.c"]
	for _, want := range []string{
		fmt.Sprintf("tile_component_init_model(%d,", componentDriverID("dht")),
		fmt.Sprintf("tile_component_read_model(%d,", componentDriverID("th_i2c")),
		fmt.Sprintf("tile_component_read_model(%d,", componentDriverID("ds18b20")),
		fmt.Sprintf("tile_component_write_model(%d,", componentDriverID("relay")),
	} {
		if !strings.Contains(mainC, want) {
			t.Fatalf("main.c missing generated call %q:\n%s", want, mainC)
		}
	}
	// HAL stub: tile_platform.c is the host simulation implementation; compile
	// it standalone with -c and a minimal driver stub satisfying its symbols.
	stub := `/* Minimal HAL stub for standalone tile_platform.c compilation */
#include "tile_hal.h"
#include <string.h>
void tile_car_init(const char *a,const char *b,const char *c,const char *d,const char *e,const char *f,const char *g,const char *h,const char *i,const char *j,const char *k,const char *l,const char *m,int n){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;(void)i;(void)j;(void)k;(void)l;(void)m;(void)n;}
void tile_car_set_motor(int a,int b){(void)a;(void)b;}
void tile_car_move(int a,int b){(void)a;(void)b;}
void tile_car_flash_led(const char *a,int b,int c){(void)a;(void)b;(void)c;}
void tile_car_avoidance(int a,int b,int c,int d,const char *e){(void)a;(void)b;(void)c;(void)d;(void)e;}
void tile_key_init(int a,const char *b,int c,int d,unsigned e,unsigned f,unsigned g){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;}
void tile_key_scan(void){}
int tile_key_read(int a){(void)a;return 0;}
int tile_key_event(int a){(void)a;return 0;}
int tile_key_hold_ms(int a){(void)a;return 0;}
int tile_key_last_ms(int a){(void)a;return 0;}
int tile_key_click_count(int a){(void)a;return 0;}
int tile_key_combo(const char *a){(void)a;return 0;}
void tile_keypad_init(const char *a,const char *b,int c,unsigned d,unsigned e,unsigned f){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;}
void tile_keypad_scan(void){}
int tile_keypad_metric(int a){(void)a;return 0;}
void tile_vision_range_reset(void){}
int tile_vision_range_poll(const char *a,int *b,int *c,int *d){(void)a;(void)b;(void)c;(void)d;return 0;}
void tile_tds_dual_send(const char *a){(void)a;}
int tile_tds_dual_poll(const char *a,int *b,int *c,int *d,int *e){(void)a;(void)b;(void)c;(void)d;(void)e;return 0;}
void tile_tjc_text(const char *a,const char *b,const char *c){(void)a;(void)b;(void)c;}
void tile_tjc_num(const char *a,const char *b,int c){(void)a;(void)b;(void)c;}
void tile_tjc_pic(const char *a,const char *b,int c){(void)a;(void)b;(void)c;}
void tile_tjc_cmd(const char *a,const char *b){(void)a;(void)b;}
void tile_rf24_link_init(int a,int b,const char *c,const char *d,const char *e,const char *f,const char *g,const char *h,int i){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;(void)i;}
int tile_rf24_link_send(int a,int b,int c,int d,int e,int f){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;return 0;}
int tile_rf24_link_poll(void){return 0;}
int tile_rf24_link_value(int a,int b){(void)a;(void)b;return 0;}
int tile_rf24_link_node_online(int a){(void)a;return 0;}
int tile_rf24_link_node_signal(int a){(void)a;return 0;}
int tile_rf24_link_last_node(void){return 0;}
int tile_rf24_link_last_seq(void){return 0;}
int tile_rf24_link_last_type(void){return 0;}
int tile_rf24_link_last_flags(void){return 0;}
int tile_rf24_link_last_d(int a){(void)a;return 0;}
int tile_rf24_link_miss_count(void){return 0;}
int tile_rf24_link_last_ack(void){return 0;}
int tile_wifi_sta_connect(const char *a,const char *b,int c){(void)a;(void)b;(void)c;return 0;}
int tile_http_request(const char *a,const char *b,const char *c,int d,char *e,int f){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;return 0;}
int tile_json_get_string(const char *a,const char *b,char *c,int d,const char *e,const char *f){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;return 0;}
int tile_json_get_number(const char *a,const char *b){(void)a;(void)b;return 0;}
void tile_lvgl_init(int a,int b,int c,int d,int e,int f,int g,int h,int i,int j,int k,int l,int m,int n,int o,int p){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;(void)i;(void)j;(void)k;(void)l;(void)m;(void)n;(void)o;(void)p;}
void tile_lvgl_image_create(const char *a,const char *b,int c,int d){(void)a;(void)b;(void)c;(void)d;}
void tile_lvgl_label_create(const char *a,const char *b,int c,int d,const char *e,unsigned int f,unsigned int g,int h,int i){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;(void)i;}
void tile_lvgl_label_set_text(const char *a,const char *b){(void)a;(void)b;}
int tile_wifimesh_init(const char *a,int b,const char *c,const char *d,const char *e,int f,int g,int h){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;return 0;}
int tile_wifimesh_send(const char *a,int b,int c,const char *d){(void)a;(void)b;(void)c;(void)d;return 0;}
int tile_wifimesh_poll(void){return 0;}
int tile_wifimesh_copy_msg(char *a,int b){(void)a;(void)b;return 0;}
int tile_wifimesh_copy_src(char *a,int b){(void)a;(void)b;return 0;}
int tile_wifimesh_read(int a){(void)a;return 0;}
int tile_ble_mesh_init(int a,const char *b,int c,int d,int e){(void)a;(void)b;(void)c;(void)d;(void)e;return 0;}
int tile_ble_mesh_server_set(int a,int b){(void)a;(void)b;return 0;}
int tile_ble_mesh_client_set(int a,int b,int c,int d){(void)a;(void)b;(void)c;(void)d;return 0;}
int tile_ble_mesh_read(int a){(void)a;return 0;}
`
	if err := os.WriteFile(filepath.Join(dir, "hal_stub.c"), []byte(stub), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"-std=c11", "-Wall", "-Wextra",
		"-I", filepath.Join(dir, "Core", "Inc"),
		"-I", filepath.Join(dir, "drivers"),
		"-c", filepath.Join(dir, "Core", "Src", "tile_platform.c"),
		"-o", filepath.Join(dir, "tile_platform.o")}
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc -c Core/Src/tile_platform.c failed: %v\n%s", err, string(out))
	}
}
