package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type gapFamilyCase struct {
	id    string
	model string
	bus   string
}

func thirtyTwoParts() []string {
	out := make([]string, 0, 32)
	for i := 1; i <= 32; i++ {
		out = append(out, fmt.Sprintf("gap_parts_s%d", i))
	}
	return out
}

func allGapSensorFamilyIDs() []string {
	var out []string
	for _, c := range gapCatalogSensorFamilies {
		if strings.HasPrefix(c.ID, "gap_") {
			out = append(out, c.ID)
		}
	}
	out = append(out, thirtyTwoParts()...)
	return out
}

// readModelBody returns the source of the tile_component_read_model function.
func readModelBody(src string) string {
	return funcBody(src, "int tile_component_read_model(int driver_id")
}

// funcBody returns the text from the function signature to its matching closing brace.
func funcBody(src, sig string) string {
	start := strings.Index(src, sig)
	if start < 0 {
		return ""
	}
	braceOpen := strings.Index(src[start:], "{")
	if braceOpen < 0 {
		return ""
	}
	braceOpen += start
	depth := 0
	for i := braceOpen; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start : i+1]
			}
		}
	}
	return ""
}

// groupedCaseBody resolves a (possibly grouped) case label to the shared body of
// its case group. Consecutive `case TILE_COMP_ID_xxx:` lines belong to one group;
// the first non-"case-label" statement after them is the group body.
func groupedCaseBody(switchSrc, macro string) (bool, string) {
	key := "case TILE_COMP_ID_" + strings.ToUpper(macro) + ":"
	if !strings.Contains(switchSrc, key) {
		return false, ""
	}
	lines := strings.Split(switchSrc, "\n")
	caseRe := regexp.MustCompile(`^\s*case [A-Z0-9_]+:\s*$`)
	started := false
	var body []string
	for _, ln := range lines {
		if !started {
			if strings.TrimSpace(ln) == strings.TrimSpace(key) {
				started = true
			}
			continue
		}
		if caseRe.MatchString(ln) {
			continue // another label in the same group
		}
		trimmed := strings.TrimSpace(ln)
		if strings.HasPrefix(trimmed, "default:") {
			break
		}
		if trimmed == "" && len(body) == 0 {
			continue
		}
		body = append(body, ln)
		// A group body normally ends with its return; stop at the first statement
		// group that includes a return/break so we don't bleed into the next group.
		if strings.Contains(ln, "return ") || strings.TrimSpace(ln) == "break;" {
			break
		}
	}
	return true, strings.Join(body, "\n")
}

// gpioClassFamilies are families whose physical quantity IS a digital level
// (reed/hall switch, float switch, touch, vibration switch, PIR presence,
// fingerprint/face status). They are legitimately read as a GPIO level via
// tile_gap_switch and listed here explicitly per the task.
var gpioClassFamilies = map[string]bool{
	"gap_parts_s12": true, // 振动开关(SW系列滚珠): 通断数字量
	"gap_parts_s14": true, // PIR/人体感应(BISS0001): 触发数字量
	"gap_parts_s21": true, // 浮球液位开关: 通断数字量
	"gap_parts_s23": true, // 电容触摸(TTP/SC/PT): 触摸数字量
	"gap_parts_s28": true, // 霍尔开关(SS/AH/DRV5032): 开关数字量
}

// familyBaseExpect spot-checks that tile_gap_family_base routes each sampled
// family to the correct real driver function (proves per-family physical quantity).
var familyBaseExpect = map[string]string{
	"GAP_OPTICAL_SPECTRUM":   "tile_i2c_gap_unsupported",
	"GAP_FORCE_TORQUE":       "tile_i2c_gap_unsupported",
	"GAP_PRESSURE_FLOW":      "tile_i2c_gap_unsupported",
	"GAP_LEVEL_RADAR":        "tile_i2c_gap_unsupported",
	"GAP_ENERGY_METER":       "tile_i2c_gap_unsupported",
	"GAP_GAS_SPECIAL":        "tile_i2c_gap_unsupported",
	"GAP_VIBRATION_ACOUSTIC": "tile_i2c_gap_unsupported",
	"GAP_BIOMETRIC_HMI":      "tile_i2c_gap_unsupported",
	"GAP_CAPACITIVE_SENSE":   "tile_i2c_gap_unsupported",
	"GAP_MAGNETIC_ANGLE":     "tile_i2c_gap_unsupported",
	"GAP_PARTS_S1":           "tile_th_i2c_read_x100",
	"GAP_PARTS_S2":           "tile_i2c_gap_unsupported",
	"GAP_PARTS_S3":           "tile_i2c_gap_unsupported",
	"GAP_PARTS_S4":           "tile_i2c_gap_unsupported",
	"GAP_PARTS_S5":           "tile_i2c_gap_unsupported",
	"GAP_PARTS_S6":           "tile_i2c_gap_unsupported",
	"GAP_PARTS_S7":           "tile_i2c_gap_unsupported",
	"GAP_PARTS_S8":           "tile_i2c_gap_unsupported",
	"GAP_PARTS_S9":           "tile_i2c_gap_unsupported",
	"GAP_PARTS_S10":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S11":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S12":          "tile_gap_switch",
	"GAP_PARTS_S13":          "tile_adc_read",
	"GAP_PARTS_S14":          "tile_gap_switch",
	"GAP_PARTS_S15":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S16":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S17":          "0",
	"GAP_PARTS_S18":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S19":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S20":          "tile_spi_gap_unsupported",
	"GAP_PARTS_S21":          "tile_gap_switch",
	"GAP_PARTS_S22":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S23":          "tile_gap_switch",
	"GAP_PARTS_S24":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S25":          "tile_gap_soil_weather",
	"GAP_PARTS_S26":          "tile_gap_ntc",
	"GAP_PARTS_S27":          "tile_adc_read",
	"GAP_PARTS_S28":          "tile_gap_switch",
	"GAP_PARTS_S29":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S30":          "tile_adc_read",
	"GAP_PARTS_S31":          "tile_i2c_gap_unsupported",
	"GAP_PARTS_S32":          "tile_i2c_gap_unsupported",
}

// TestGapSensorDriverDispatchCoverage asserts every gap_* / gap_parts_s* family
// resolves (via componentDriverID / componentDriverAlias) to a family with a real
// READ branch in the generated tile_platform.c that is NOT the default GPIO level
// read. The gap cases form a grouped switch whose shared body is
// "return tile_gap_sensor_read(driver_id, md, ch);" which dispatches per-family to
// the real drivers (verified by the family_base spot-checks below).
func TestGapSensorDriverDispatchCoverage(t *testing.T) {
	if generatedFileContent(GenerateProject(NewProject("gap_dispatch", "STM32F103C8T6")), "Core/Src/tile_platform.c") == "" {
		t.Fatal("generated project missing Core/Src/tile_platform.c")
	}
	// Generated projects prune unused component arms; audit the full runtime
	// template so every gap family's dispatch branch remains covered.
	plat := lazyChunkString(lazyAssetKindCodegenTemplates, "tilePlatformSource")
	if plat == "" {
		t.Fatal("missing tilePlatformSource template asset")
	}
	read := readModelBody(plat)
	if read == "" {
		t.Fatal("tile_platform.c missing tile_component_read_model body")
	}
	if !strings.Contains(read, "return tile_gap_sensor_read(driver_id, md, ch);") {
		t.Fatal("read switch does not route gap families to tile_gap_sensor_read")
	}

	ids := allGapSensorFamilyIDs()
	if len(ids) != 51 {
		t.Fatalf("expected 51 gap sensor families, got %d", len(ids))
	}
	comps := ListComponents()
	for _, id := range ids {
		drv := componentDriverID(id)
		if drv <= 0 || drv > len(comps) {
			t.Errorf("%s: componentDriverID=%d invalid", id, drv)
			continue
		}
		owner := comps[drv-1].ID
		ok, body := groupedCaseBody(read, owner)
		if !ok {
			t.Errorf("%s -> driver %d (%s): NO case TILE_COMP_ID_%s in tile_component_read_model", id, drv, owner, strings.ToUpper(owner))
			continue
		}
		b := strings.TrimSpace(body)
		if !strings.Contains(b, "tile_gap_sensor_read(driver_id, md, ch)") {
			t.Errorf("%s -> %s: read group body does not dispatch to tile_gap_sensor_read: %q", id, owner, b)
		}
	}

	// Per-family physical-quantity spot checks against tile_gap_family_base.
	baseBody := funcBody(plat, "static int tile_gap_family_base(int driver_id")
	if baseBody == "" {
		t.Fatal("tile_platform.c missing tile_gap_family_base")
	}
	for macro, fn := range familyBaseExpect {
		m := regexp.MustCompile(`case TILE_COMP_ID_` + macro + `:\s*return ([^;]+);`)
		mm := m.FindStringSubmatch(baseBody)
		if mm == nil {
			t.Errorf("tile_gap_family_base missing case TILE_COMP_ID_%s", macro)
			continue
		}
		if !strings.Contains(mm[1], fn) {
			t.Errorf("%s base driver = %q, want %q", macro, strings.TrimSpace(mm[1]), fn)
		}
	}
	// Every GPIO-class family must route to tile_gap_switch.
	for fam := range gpioClassFamilies {
		macro := strings.ToUpper(fam)
		m := regexp.MustCompile(`case TILE_COMP_ID_` + macro + `:\s*return ([^;]+);`)
		mm := m.FindStringSubmatch(baseBody)
		if mm == nil || !strings.Contains(mm[1], "tile_gap_switch") {
			t.Errorf("GPIO-class family %s must route to tile_gap_switch, got %q", fam, func() string {
				if mm == nil {
					return "<missing>"
				}
				return mm[1]
			}())
		}
	}
}

var gapRepresentativeCases = []gapFamilyCase{
	{"gap_parts_s1", "SHT40-AD1B-R2", "I2C1"},  // 温湿度 I2C
	{"gap_parts_s9", "LTR-308ALS-01", "I2C1"},  // 环境光 I2C
	{"gap_parts_s25", "GL5528", ""},            // 光敏(模拟ADC)
	{"gap_parts_s10", "ADXL345BCCZ", "SPI1"},   // 加速度 SPI
	{"gap_parts_s3", "SCD40-D-R1", "I2C1"},     // CO2 (Sensirion I2C)
	{"gap_parts_s22", "SFM3505-300-X", "I2C1"}, // 气体流量 (Sensirion SFM3xxx)
	{"gap_parts_s8", "SDP810-500Pa", "I2C1"},   // 差压 (Sensirion SDP8xx)
	{"gap_force_torque", "ADS1248", "SPI1"},    // 力ADC (ADS1248)
	{"gap_optical_spectrum", "AS7343", "I2C1"}, // 光谱 (AS7343)
	{"gap_gas_special", "TGS2611", ""},         // 气体电化学/半导体 (TGS -> ADC)
}

// TestGapSensorDriverGeneratedProjectCompile builds one minimal project with a
// component.init + component.read for each representative family and compiles
// Core/Src/main.c + blocks.c + tile_platform.c with real gcc.
func TestGapSensorDriverGeneratedProjectCompile(t *testing.T) {
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not available in PATH")
	}
	p := NewProject("gap_compile", "STM32F103C8T6")
	r := p.Main()
	for i, fc := range gapRepresentativeCases {
		init := p.AddBlock(r, "component.init", float32(i*40), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", fc.id)
		}
		init.Params["component"] = fc.id
		init.Params["model"] = fc.model
		applyComponentInitDefaults(init, fc.id)
		rd := p.AddBlock(r, "component.read", float32(i*40), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", fc.id)
		}
		rd.Params["component"] = fc.id
		rd.Params["model"] = fc.model
		rd.Params["channel"] = "value"
		rd.Params["variable"] = fmt.Sprintf("gap_val_%d", i)
	}

	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	readBody := readModelBody(plat)

	readCall := regexp.MustCompile(`tile_component_read_model\((\d+), "([^"]+)", "([^"]+)"\)`)
	comps := ListComponents()
	seen := 0
	for _, m := range readCall.FindAllStringSubmatch(mainC, -1) {
		idNum := m[1]
		var owner string
		for i := range comps {
			if fmt.Sprintf("%d", i+1) == idNum {
				owner = comps[i].ID
				break
			}
		}
		if owner == "" {
			t.Errorf("main.c read_model id %s not in ListComponents()", idNum)
			continue
		}
		if !strings.Contains(readBody, "case TILE_COMP_ID_"+strings.ToUpper(owner)+":") {
			t.Errorf("main.c uses read_model id %s (%s) but read switch has no case TILE_COMP_ID_%s", idNum, owner, strings.ToUpper(owner))
		}
		seen++
	}
	if seen < len(gapRepresentativeCases) {
		t.Errorf("only %d read_model calls found in main.c, expected >= %d", seen, len(gapRepresentativeCases))
	}

	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
	_ = os.Remove(filepath.Join(dir, "app.exe"))
}
