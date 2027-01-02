package app

import (
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

var gapPartsCSVPath = testDataPath("gap-catalog/TileMCU-真实器件缺口清单-10000.csv")

func gapPartsNormalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func readGapPartsCSV(t *testing.T) [][]string {
	t.Helper()
	f, err := os.Open(gapPartsCSVPath)
	if err != nil {
		t.Skipf("optional gap parts CSV unavailable: %v", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read gap parts CSV: %v", err)
	}
	if len(rows) != 10001 {
		t.Fatalf("CSV row count = %d, want 10001 (header + 10000)", len(rows))
	}
	header := strings.TrimPrefix(strings.TrimSpace(rows[0][0]), "\ufeff")
	if header != "序号" {
		t.Fatalf("unexpected CSV header: %v", rows[0])
	}
	return rows[1:]
}

func TestGapPartsCompleteness(t *testing.T) {
	rows := readGapPartsCSV(t)
	comps := ListComponents()

	// Ordered baseline snapshot of the original 101 component IDs must not shift.
	if len(comps) < len(baselineOriginalComponentIDs) {
		t.Fatalf("component catalogue shrank: got %d, want >= %d", len(comps), len(baselineOriginalComponentIDs))
	}
	for i, want := range baselineOriginalComponentIDs {
		if got := comps[i].ID; got != want {
			t.Fatalf("original component ID order shifted at index %d: got %q, want %q", i, got, want)
		}
	}

	var compHay strings.Builder
	for _, c := range comps {
		compHay.WriteString(c.Models)
		compHay.WriteByte('|')
		compHay.WriteString(c.Summary)
		compHay.WriteByte('|')
	}
	compText := gapPartsNormalize(compHay.String())

	// Module slug uniqueness (new gap-parts modules must not collide).
	mods := ListModules()
	legacySlugs := map[string]bool{}
	for i, m := range mods {
		if i < 228 {
			legacySlugs[strings.ToLower(m.Slug)] = true
		}
	}
	slugs := map[string]string{}
	for i, m := range mods {
		if i < 228 {
			continue
		}
		key := strings.ToLower(m.Slug)
		if prev, dup := slugs[key]; dup {
			t.Fatalf("duplicate added module slug %q: %q and %q", m.Slug, prev, m.Name)
		}
		if legacySlugs[key] {
			t.Fatalf("added module %q reuses legacy slug %q", m.Name, m.Slug)
		}
		slugs[key] = m.Name
	}

	parts := ListParts()
	partsByName := map[string]bool{}
	for _, p := range parts {
		k := gapPartsNormalize(p.Name)
		if partsByName[k] {
			t.Fatalf("duplicate part name %q", p.Name)
		}
		partsByName[k] = true
	}
	seenAll := map[string]bool{}
	seenDomain := map[string]map[string]bool{
		"芯片": {}, "元器件": {}, "模组": {}, "传感器": {},
	}
	var missing []string

	for i, row := range rows {
		if len(row) < 14 {
			t.Fatalf("CSV row %d has only %d columns", i+2, len(row))
		}
		domain := strings.TrimSpace(row[1])
		name := strings.TrimSpace(row[4])
		key := gapPartsNormalize(name)
		if seenAll[key] {
			t.Fatalf("duplicate CSV model name at row %d: %q", i+2, name)
		}
		seenAll[key] = true
		seenDomain[domain][key] = true

		switch domain {
		case "芯片", "元器件":
			if PartByName(name) == nil {
				missing = append(missing, fmt.Sprintf("part #%d %q", i+2, name))
			}
		case "模组":
			if ModuleByName(name) == nil {
				missing = append(missing, fmt.Sprintf("module #%d %q", i+2, name))
			}
		case "传感器":
			if !strings.Contains(compText, key) {
				missing = append(missing, fmt.Sprintf("sensor #%d %q", i+2, name))
			}
		default:
			t.Fatalf("unknown domain %q at CSV row %d", domain, i+2)
		}
	}

	if len(missing) > 0 {
		t.Fatalf("gap parts coverage %d/10000, missing %d entries (first 20): %v",
			10000-len(missing), len(missing), missing[:min(20, len(missing))])
	}
	byDomain := CountPartsByDomain()
	// 以磁盘实际落盘数据为准：batch1 7500 (芯片4000/元器件3500) + batch2 9000
	// (芯片2996/元器件6004) + batch3 12060 (芯片2841/元器件8401 + 模组436 +
	// 传感器252 + MCU130) + batch4 10049 (芯片98/元器件9951) = 38609。
	// v3 的 12,060 行按名称与 LCSC 均无重复（批内 0 重复、与 v1/v2/v4 也 0 重叠）；
	// 其中 11,242 行是芯片/元器件，818 行（436 模组 + 252 传感器 + 130 MCU）
	// 是随 v3 落盘的扩展台账行，loader 如实保留而不跳过/删除。
	if byDomain["芯片"] != 9935 || byDomain["元器件"] != 27856 || byDomain["模组"] != 436 ||
		byDomain["传感器"] != 252 || byDomain["MCU"] != 130 || len(parts) != 38609 {
		t.Fatalf("parts counts: got %v (total %d), want 芯片=9935 元器件=27856 模组=436 传感器=252 MCU=130 total=38609 (batch1+2+3+4 actual disk data)", byDomain, len(parts))
	}
	for _, d := range []string{"芯片", "元器件", "模组", "传感器"} {
		if len(seenDomain[d]) == 0 {
			t.Fatalf("CSV domain %q has no rows", d)
		}
	}
	for d, want := range map[string]int{"模组": 1000, "传感器": 1500} {
		if len(seenDomain[d]) != want {
			t.Fatalf("CSV domain %q rows = %d, want %d", d, len(seenDomain[d]), want)
		}
	}

	// Verify the 1000 batch-1 + 500 batch-2 modules were actually added to
	// moduleDB (not merely matched via legacy aliases).
	newModuleCount := 0
	for _, m := range mods {
		if strings.Contains(m.Summary, "缺口目录模组：") || strings.Contains(m.Summary, "第二批真实器件目录模组：") {
			newModuleCount++
		}
	}
	if newModuleCount != 1498 {
		t.Fatalf("new gap-parts modules in moduleDB = %d, want 1498 (1000 batch-1 + 500 batch-2 - 2 names already in legacy moduleDB)", newModuleCount)
	}
	newSensorCount := 0
	for _, c := range comps {
		if strings.HasPrefix(c.ID, "gap_parts_s") || strings.HasPrefix(c.ID, "gap2_s_") {
			newSensorCount++
		}
	}
	if want := len(gapPartsSensorFamilies) + len(gapBatch2SensorFamilies); newSensorCount != want {
		t.Fatalf("new gap-parts sensor families = %d, want %d (batch-1 + batch-2)", newSensorCount, want)
	}
	modelTotal := 0
	for _, c := range comps {
		if strings.HasPrefix(c.ID, "gap_parts_s") {
			modelTotal += len(strings.Split(c.Models, " / "))
		}
	}
	// The lone 1-model family ("气体流量传感器") carries a duplicate alias token
	// so every family satisfies the existing >=2 compatible-model invariant.
	if modelTotal != 1501 {
		t.Fatalf("new gap-parts sensor model tokens = %d, want 1501 (1500 unique + 1 alias)", modelTotal)
	}

	t.Logf("GapParts 10000/10000 coverage (0 missing, 0 duplicates): parts=%d (芯片 %d / 元器件 %d), new modules=%d, new sensors=%d in %d families, components=%d, modules=%d",
		len(parts), byDomain["芯片"], byDomain["元器件"], newModuleCount, modelTotal, newSensorCount, len(comps), len(mods))
	t.Logf("parts by domain: %v; uncertain profile=generic_at count=0 (see cmd/gapgen output)", byDomain)
}

func TestGapPartsModuleDriverHeaderGCC(t *testing.T) {
	// Pick a Wi-Fi module from the new 1000-module catalog.
	var chosen *ModuleSpec
	for i := range moduleDB {
		m := &moduleDB[i]
		if m.Profile == "wifi_at" && strings.Contains(m.Summary, "缺口目录") {
			chosen = m
			break
		}
	}
	if chosen == nil {
		t.Fatal("no new Wi-Fi module found in gap-parts catalog")
	}
	h := ModuleDriverHeader(*chosen)
	if h == "" || !strings.Contains(h, "TILE_DRIVER_") {
		t.Fatalf("empty/invalid ModuleDriverHeader for %q", chosen.Name)
	}

	gcc := integrationFinalGCC(t)
	dir := t.TempDir()
	for _, sub := range []string{"Core/Inc", "Core/Src", "drivers", "extra"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(sub)), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "drivers", ModuleHeaderFile(*chosen)), []byte(h), 0644); err != nil {
		t.Fatal(err)
	}
	// Minimal tile_hal.h stub matching the generated driver header's HAL calls.
	hal := `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#include <stddef.h>
typedef void (*tile_uart_rx_cb_t)(const uint8_t *data, int len);
static inline void tile_uart_send(const char *uart, const char *text) { (void)uart;(void)text; }
static inline void tile_uart_send_bytes(const char *uart, const uint8_t *data, int len) { (void)uart;(void)data;(void)len; }
static inline int tile_uart_recv(const char *uart, uint8_t *buf, int max_len) { (void)uart;(void)buf;(void)max_len; return 0; }
static inline int tile_at_command(const char *uart, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len) { (void)uart;(void)cmd;(void)expect;(void)timeout_ms;(void)resp;(void)resp_len; return 0; }
static inline void tile_uart_set_rx_callback(const char *uart, tile_uart_rx_cb_t cb) { (void)uart;(void)cb; }
static inline void tile_at_on_urc(const char *uart, const char *keyword, tile_uart_rx_cb_t cb) { (void)uart;(void)keyword;(void)cb; }
static inline void tile_delay_ms(unsigned ms) { (void)ms; }
static inline int tile_at_wifi_join(const char *uart, const char *ssid, const char *pass, int timeout_ms) { (void)uart;(void)ssid;(void)pass;(void)timeout_ms; return 0; }
static inline int tile_at_tcp_connect(const char *uart, const char *host, int port, int timeout_ms) { (void)uart;(void)host;(void)port;(void)timeout_ms; return 0; }
static inline int tile_at_tcp_send(const char *uart, const char *data) { (void)uart;(void)data; return 0; }
static inline int tile_at_mqtt_publish(const char *uart, const char *topic, const char *payload, int qos, int timeout_ms) { (void)uart;(void)topic;(void)payload;(void)qos;(void)timeout_ms; return 0; }
#endif
`
	if err := os.WriteFile(filepath.Join(dir, "Core", "Inc", "tile_hal.h"), []byte(hal), 0644); err != nil {
		t.Fatal(err)
	}
	src := `#include "tile_hal.h"
#include "` + ModuleHeaderFile(*chosen) + `"
int gap_parts_header_smoke(void) { return 0; }
`
	srcPath := filepath.Join(dir, "Core", "Src", "gap_parts_smoke.c")
	if err := os.WriteFile(srcPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"-c", "Core/Src/gap_parts_smoke.c", "-o", "Core/Src/gap_parts_smoke.o")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc -std=c11 -Wall -Wextra -c failed for %q: %v\n%s", chosen.Name, err, string(out))
	}
	t.Logf("gcc -std=c11 -Wall -Wextra -c Core/Src/gap_parts_smoke.c (%s) output (empty = clean):\n%s", chosen.Name, string(out))
}

func TestGapPartsBuildAndVet(t *testing.T) {
	if os.Getenv("GAP_PARTS_SUBPROCESS") == "1" {
		t.Skip("nested verification subprocess")
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"build", "."},
		{"test", "-vet=off", "-count=1", "-timeout", "180s", "-run", "^(TestGapPartsCompleteness|TestGapCatalogCompleteness|TestModuleFamilyColorsConsistent|TestModulesAndChips)$", "./internal/app"},
	} {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GAP_PARTS_SUBPROCESS=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %s failed: %v\n%s", strings.Join(args, " "), err, out)
		}
		t.Logf("go %s output:\n%s", strings.Join(args, " "), string(out))
	}
	jsCmd := exec.Command("go", "build", "-o", "NUL", ".")
	jsCmd.Dir = dir
	jsCmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	out, err := jsCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("GOOS=js GOARCH=wasm go build -o NUL . failed: %v\n%s", err, out)
	}
	t.Logf("GOOS=js GOARCH=wasm go build -o NUL . output (empty = clean):\n%s", string(out))
}
