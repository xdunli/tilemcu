//go:build !js

package app

import (
	"encoding/csv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var batch2MasterCSVPath = testDataPath("gap-catalog/TileMCU-第二批真实器件目录-10000.csv")
var batch2BlockedCSVPath = testDataPath("gap-catalog/TileMCU-第二批真实器件阻塞清单.csv")

func readBatch2CSV(t *testing.T, path string) ([]string, [][]string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Skipf("deliverable CSV unavailable (%s): %v", path, err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	all, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(all) < 2 {
		t.Fatalf("%s has no data rows", path)
	}
	return all[0], all[1:]
}

// TestGapBatch2VerificationLedger cross-checks the delivered 10,000-row master
// ledger against the live catalog assets: complete fields, no duplicate
// model/LCSC, exact domain counts, ADC/GPIO default-interface rules for every
// sensor row, concrete controller ICs for blocked display modules, and
// per-item concrete missing details for every blocked part/module.
func TestGapBatch2VerificationLedger(t *testing.T) {
	hdr, rows := readBatch2CSV(t, batch2MasterCSVPath)
	col := map[string]int{}
	for i, h := range hdr {
		col[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	for _, want := range []string{"领域", "类型判定", "型号", "厂家", "封装", "接口协议", "关键参数",
		"LCSC编号", "代码生成状态", "阻塞原因", "LCSC商品页", "数据手册", "默认总线", "默认引脚",
		"Profile", "驱动目录", "实际芯片/控制器", "数据手册来源类型"} {
		if _, ok := col[want]; !ok {
			t.Fatalf("master CSV missing column %q", want)
		}
	}
	get := func(r []string, name string) string {
		if i, ok := col[name]; ok && i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}
	if len(rows) != 10000 {
		t.Fatalf("master CSV rows = %d, want 10000", len(rows))
	}
	domainCount := map[string]int{}
	models := map[string]bool{}
	lcscs := map[string]bool{}
	blockedParts, blockedMods, runtimeParts, noSDKParts := 0, 0, 0, 0
	for _, r := range rows {
		dom, model := get(r, "领域"), get(r, "型号")
		domainCount[dom]++
		key := strings.ToLower(model)
		if models[key] {
			t.Errorf("duplicate model %q (%s)", model, dom)
		}
		models[key] = true
		if lcsc := get(r, "LCSC编号"); lcsc != "" {
			if lcscs[lcsc] {
				t.Errorf("duplicate LCSC %q (%s)", lcsc, model)
			}
			lcscs[lcsc] = true
		}
		for _, f := range []string{"厂家", "接口协议", "关键参数", "LCSC商品页", "数据手册来源类型"} {
			if get(r, f) == "" {
				t.Errorf("%s %q has empty %s", dom, model, f)
			}
		}
		if get(r, "数据手册") == "" && !strings.Contains(get(r, "数据手册来源类型"), "无公开 PDF") {
			t.Errorf("%s %q has empty datasheet without explicit no-public-PDF source note", dom, model)
		}
		if !strings.HasPrefix(get(r, "LCSC商品页"), "https://www.lcsc.com/product-detail/") {
			t.Errorf("%s %q has non-LCSC product page %q", dom, model, get(r, "LCSC商品页"))
		}
		if strings.Contains(get(r, "数据手册"), "/product-detail/") {
			t.Errorf("%s %q uses LCSC product page as datasheet", dom, model)
		}
		if get(r, "封装") == "" || get(r, "封装") == "-" {
			if dom != "传感器" && dom != "模组" {
				t.Errorf("%s %q has empty package", dom, model)
			}
		}
		status := get(r, "代码生成状态")
		switch dom {
		case "芯片", "元器件":
			switch {
			case strings.HasPrefix(status, "blocked"):
				blockedParts++
				reason := get(r, "阻塞原因")
				if reason == "" || !strings.Contains(reason, model) {
					t.Errorf("blocked part %q missing concrete blocked reason", model)
				}
				specific := false
				for _, tok := range []string{"寄存器", "命令", "帧", "时序", "固件", "初始化", "配置", "SDK", "协议"} {
					if strings.Contains(reason, tok) {
						specific = true
						break
					}
				}
				if !specific {
					t.Errorf("blocked part %q reason lacks concrete missing item: %q", model, reason)
				}
			case strings.HasPrefix(status, "runtime_supported"):
				runtimeParts++
			case strings.HasPrefix(status, "no_sdk_required"):
				noSDKParts++
			default:
				t.Errorf("part %q unexpected status %q", model, status)
			}
		case "传感器":
			if !strings.HasPrefix(status, "ready") {
				t.Errorf("sensor %q status = %q, want ready", model, status)
			}
			sub, iface := get(r, "二级分类"), get(r, "接口协议")
			first := strings.FieldsFunc(iface, func(r rune) bool {
				return r == ' ' || r == '·' || r == '/' || r == '-' || r == '('
			})
			if len(first) == 0 {
				t.Errorf("sensor %q empty interface", model)
				continue
			}
			switch sub {
			case "NTC 热敏电阻", "PTC 热敏电阻", "光敏电阻", "线性霍尔":
				if first[0] != "ADC" {
					t.Errorf("sensor %q (%s) interface first token=%q, want ADC", model, sub, first[0])
				}
				if get(r, "默认总线") != "ADC1" {
					t.Errorf("sensor %q (%s) default bus=%q, want ADC1", model, sub, get(r, "默认总线"))
				}
			case "霍尔开关":
				if first[0] != "GPIO" {
					t.Errorf("sensor %q (%s) interface first token=%q, want GPIO", model, sub, first[0])
				}
				if get(r, "默认总线") != "GPIO" {
					t.Errorf("sensor %q (%s) default bus=%q, want GPIO", model, sub, get(r, "默认总线"))
				}
				if model == "DRV5053OAQDBZRQ1" {
					t.Errorf("analog linear Hall DRV5053OAQDBZRQ1 must not be in GPIO hall-switch rows")
				}
			default:
				t.Errorf("sensor %q unexpected subcategory %q", model, sub)
			}
			if get(r, "默认引脚") == "" {
				t.Errorf("sensor %q empty default pin", model)
			}
		case "模组":
			if get(r, "Profile") != "none" {
				t.Errorf("module %q Profile=%q, want none", model, get(r, "Profile"))
			}
			if strings.HasPrefix(status, "blocked") {
				blockedMods++
				chip := get(r, "实际芯片/控制器")
				if chip == "" || strings.Contains(chip, "未公开") || strings.Contains(chip, "待核对") {
					t.Errorf("blocked module %q lacks concrete controller: %q", model, chip)
				}
				if strings.Contains(get(r, "接口协议"), "待核对") {
					t.Errorf("blocked module %q interface not resolved: %q", model, get(r, "接口协议"))
				}
				reason := get(r, "阻塞原因")
				if reason == "" || !strings.Contains(reason, chip) && !strings.Contains(reason, "驱动 IC") {
					t.Errorf("blocked module %q reason missing controller detail: %q", model, reason)
				}
			} else if !strings.HasPrefix(status, "no_sdk_required") {
				t.Errorf("module %q unexpected status %q", model, status)
			}
		default:
			t.Errorf("unexpected domain %q", dom)
		}
	}
	if domainCount["芯片"] != 2996 || domainCount["元器件"] != 6004 || domainCount["传感器"] != 500 || domainCount["模组"] != 500 {
		t.Fatalf("domain counts = %v, want 芯片2996 元器件6004 传感器500 模组500", domainCount)
	}
	if blockedParts != 114 || runtimeParts != 8 || noSDKParts != 8878 {
		t.Fatalf("part status counts blocked=%d runtime=%d no_sdk=%d, want 114/8/8878", blockedParts, runtimeParts, noSDKParts)
	}
	if blockedMods != 29 {
		t.Fatalf("blocked modules = %d, want 29", blockedMods)
	}
}

// TestGapBatch2BlockedListIsConcrete guards the blocked deliverable CSV: every
// row names model/vendor/interface + concrete missing registers/commands/IC.
func TestGapBatch2BlockedListIsConcrete(t *testing.T) {
	hdr, rows := readBatch2CSV(t, batch2BlockedCSVPath)
	col := map[string]int{}
	for i, h := range hdr {
		col[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	get := func(r []string, name string) string {
		if i, ok := col[name]; ok && i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}
	if len(rows) != 143 {
		t.Fatalf("blocked CSV rows = %d, want 143 (114 parts + 29 display modules)", len(rows))
	}
	for _, r := range rows {
		model, vendor, iface := get(r, "型号"), get(r, "厂家"), get(r, "接口协议")
		detail := get(r, "缺失的具体寄存器/命令/SDK")
		reason := get(r, "阻塞原因")
		if model == "" || vendor == "" || iface == "" || detail == "" || reason == "" {
			t.Errorf("incomplete blocked row: %v", r)
			continue
		}
		if detail == "官方没资料" || strings.Contains(detail, "官方没资料") || strings.Contains(detail, "无资料") {
			t.Errorf("blocked row %q uses generic no-material excuse", model)
		}
		specific := false
		for _, tok := range []string{"寄存器", "命令", "帧", "时序", "固件", "初始化", "配置", "SDK", "协议", "驱动 IC", "控制器"} {
			if strings.Contains(detail, tok) {
				specific = true
				break
			}
		}
		if !specific {
			t.Errorf("blocked row %q lacks concrete missing item: %q", model, detail)
		}
		if get(r, "核验日期") != "2026-12-28" {
			t.Errorf("blocked row %q verification date = %q", model, get(r, "核验日期"))
		}
	}
}

// TestGapBatch2BlockedDoesNotFabricateDrivers proves blocked parts/modules are
// not wired as runnable drivers: blocked parts are never runtime-supported or
// no_sdk, blocked modules stay Profile=none and their generated header is the
// comment-only "no host-side driver" stub.
func TestGapBatch2BlockedDoesNotFabricateDrivers(t *testing.T) {
	blockedParts := 0
	for _, p := range gapPartsV2List(t) {
		switch p.DriverStatus {
		case "blocked_unported":
			blockedParts++
			if !p.NeedsSDK {
				t.Errorf("blocked part %q NeedsSDK=false", p.Name)
			}
			if p.DriverDir != "未移植（仅选型/库存，无专用驱动）" {
				t.Errorf("blocked part %q driverDir=%q", p.Name, p.DriverDir)
			}
			if strings.Contains(p.DriverDir, "t7-runtime") || strings.Contains(p.DriverDir, "codegen+") {
				t.Errorf("blocked part %q claims a runtime driver: %q", p.Name, p.DriverDir)
			}
			if !strings.Contains(p.OfficialSDK, "未核对") && !strings.Contains(p.OfficialSDK, "未移植") {
				t.Errorf("blocked part %q officialSdk overclaims: %q", p.Name, p.OfficialSDK)
			}
		case "runtime_supported":
			if !strings.Contains(p.DriverDir, "tile_t7_active_chip_init/read/write") {
				t.Errorf("runtime part %q driverDir=%q lacks T7 runtime wiring", p.Name, p.DriverDir)
			}
		case "no_sdk_required":
			if p.NeedsSDK {
				t.Errorf("no_sdk part %q NeedsSDK=true", p.Name)
			}
		}
	}
	if blockedParts != 114 {
		t.Fatalf("blocked parts = %d, want 114", blockedParts)
	}
	// No blocked part may be exposed as a model inside a runtime component family.
	for _, c := range ListComponents() {
		for _, p := range gapPartsV2List(t) {
			if p.DriverStatus != "blocked_unported" {
				continue
			}
			if strings.Contains(c.Models, p.Name) {
				t.Errorf("blocked part %q appears in component family %q Models", p.Name, c.ID)
			}
		}
	}
	blockedMods := 0
	for _, m := range gapBatch2ModuleEntries {
		if m.Profile != "none" {
			t.Errorf("batch2 module %q Profile=%q, want none (no generated driver)", m.Name, m.Profile)
			continue
		}
		h := ModuleDriverHeader(m)
		if strings.Contains(h, "_Init(") || strings.Contains(h, "_Send(") || strings.Contains(h, "_Recv(") {
			t.Errorf("Profile=none module %q header exposes driver functions", m.Name)
		}
		if strings.Contains(m.DriverDir, "未移植") {
			blockedMods++
			if !strings.Contains(h, "无主机侧驱动") {
				t.Errorf("blocked module %q header is not the disabled-driver stub: %q", m.Name, h)
			}
		}
	}
	if blockedMods != 29 {
		t.Fatalf("blocked display modules = %d, want 29", blockedMods)
	}
}

func gapPartsV2List(t *testing.T) []PartSpec {
	t.Helper()
	return loadJSONParts(t, filepath.Join("assets", "lazy", "gap_parts_v2.json"))
}

// TestGapBatch2SampleZeroWarningBuild generates the five ADC/GPIO sensor
// families plus two Profile=none modules and compiles the host C sources with
// gcc -Wall -Wextra -Werror; the ARM firmware build (when available) must also
// report 0 errors and 0 warnings.
func TestGapBatch2SampleZeroWarningBuild(t *testing.T) {
	p := NewProject("gap_batch2_zero_warning", "STM32F103C8T6")
	r := p.Main()
	prev := ""
	for i, c := range gapBatch2SensorFamilies {
		first := strings.TrimSpace(strings.Split(c.Models, " / ")[0])
		init := p.AddBlock(r, "component.init", float32(i*60), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", c.ID)
		}
		init.Params["component"] = c.ID
		init.Params["model"] = first
		applyComponentInitDefaults(init, c.ID)
		if prev != "" {
			p.AddEdge(r, prev, "out", init.ID, "in")
		}
		prev = init.ID
		rd := p.AddBlock(r, "component.read", float32(i*60), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", c.ID)
		}
		rd.Params["component"] = c.ID
		rd.Params["model"] = first
		rd.Params["channel"] = "value"
		rd.Params["variable"] = "gap2_zero_" + c.ID
		p.AddEdge(r, prev, "out", rd.ID, "in")
		prev = rd.ID
	}
	for i, mod := range []string{"K7803M-1000R3", "HS280S010B"} {
		mb := p.AddBlock(r, "module.init", float32(400+i*60), 0)
		if mb == nil {
			t.Fatalf("AddBlock module.init failed for %s", mod)
		}
		mb.Params["module"] = mod
	}
	gp := GenerateProject(p)

	// Host gcc: must compile with zero errors and zero warnings.
	gcc := hostGCCPath()
	if gcc == "" {
		t.Skip("gcc not available")
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	exe := filepath.Join(dir, "gap_batch2_zero.exe")
	srcs := []string{"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c"}
	for _, extra := range []string{"oled.c", "oled_font.c", "tile_key.c", "tile_vision.c", "tile_tds.c", "tile_tjc.c", "tile_rf24.c"} {
		if _, ok := byPath["Core/Src/"+extra]; ok {
			srcs = append(srcs, "Core/Src/"+extra)
		}
	}
	args := append([]string{"-std=c11", "-Wall", "-Wextra", "-Werror", "-ICore/Inc", "-Idrivers", "-Iextra"}, srcs...)
	args = append(args, "-o", exe)
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil || len(strings.TrimSpace(string(out))) > 0 {
		t.Fatalf("host gcc 0-error/0-warning build failed: err=%v output=%s", err, string(out))
	}
	// No driver header for the Profile=none modules may be emitted.
	for path := range byPath {
		if strings.Contains(path, "Gap2_") && strings.HasSuffix(path, ".h") {
			t.Errorf("unexpected generated module driver header for Profile=none module: %s", path)
		}
	}

	// ARM firmware sample (STM32F103): same 0-error/0-warning expectation.
	if findCompiler("arm-none-eabi-gcc") == nil {
		t.Log("arm-none-eabi-gcc unavailable; ARM sample skipped")
		return
	}
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	t.Setenv("TILEMCU_FIRMWARE_DIR", t.TempDir())
	res := CompileProject(p, "auto")
	if res == nil || !res.OK {
		out := ""
		if res != nil {
			out = res.Output
		}
		t.Fatalf("ARM firmware build failed: %+v\n%s", res, out)
	}
	if strings.Contains(strings.ToLower(res.Output), "warning:") {
		t.Fatalf("ARM firmware build emitted warnings:\n%s", res.Output)
	}
}
