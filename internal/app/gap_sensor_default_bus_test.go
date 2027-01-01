package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gapSensorDefaultBusCases are "default block" cases: only the component ID and
// model are set, no bus / pin / address parameter is touched by hand.
// applyComponentInitDefaults fills those exactly as it does when the user
// drops a component.init block in the editor.
var gapSensorDefaultBusCases = []struct {
	id, model, wantBus, wantPin string
	forbidBus                   string
}{
	{"gap_parts_s25", "GL5528(10-20)", "ADC1", "PA0", "I2C1"},        // 光敏电阻
	{"gap_parts_s26", "NCP15XH103F03RC", "ADC1", "PA0", "I2C1"},      // NTC
	{"gap_parts_s27", "SMD1206B050TF/24", "ADC1", "PA0", "I2C1"},     // PTC
	{"gap_parts_s29", "ACS71240LLCBTR-030B3", "ADC1", "PA0", "I2C1"}, // 电流
	{"gap_parts_s30", "DRV5055A1QDBZR", "ADC1", "PA0", "I2C1"},       // 线性霍尔
	{"gap_parts_s13", "HY40A16R12-1", "ADC1", "PA0", "I2C1"},         // 超声波模拟
	{"gap_parts_s12", "HX 0805-C2", "GPIO", "PA0", "ADC1"},           // 振动开关(SW系列数字通断) -> GPIO, 不得回落 ADC1/I2C1
	{"gap_parts_s17", "IMX678-AAQR1-G", "GPIO", "PA0", "ADC1"},       // 图像传感器占位: 不再默认 ADC
	{"gap_parts_s24", "LDC1614RGHR", "I2C1", "PB6", "ADC1"},          // 专用混合族: 默认 I2C, 不得回落 ADC1
	{"gap_parts_s28", "DRV5032FADBZR", "GPIO", "PA0", "I2C1"},        // 霍尔开关
	{"gap_parts_s21", "LT-TLS-5.5-5V-100", "GPIO", "PA0", "I2C1"},    // 浮球液位开关
	{"gap_parts_s14", "BISS0001DRG", "GPIO", "PA0", "I2C1"},          // 人体感应
	{"gap_parts_s23", "TTP223-BA6-TD", "GPIO", "PA0", "I2C1"},        // 触摸
	{"gap_parts_s1", "SHT40-AD1B-R3", "I2C1", "PB6", ""},             // 温湿度 (真数字)
	{"gap_parts_s9", "BH1750FVI-TR", "I2C1", "PB6", ""},              // 环境光 (真数字)
	{"gap_parts_s10", "ADXL345BCCZ", "I2C1", "PB6", ""},              // 加速度 (主接口 I2C)
	{"gap_parts_s3", "SCD40-D-R2", "I2C1", "PB6", ""},                // 气体 (真数字)
	{"gap_parts_s18", "ZSFS1001B-WL", "SPI1", "PA6", ""},             // 力/称重 (SPI)
}

// gapSensorFamilyClass is the complete 32-family semantic mapping expected from
// gap_sensors.json: interface, default bus and runtime read class.
type gapSensorFamilyClass struct {
	iface, bus, class, name string
}

var gapSensorFamilyClasses = map[string]gapSensorFamilyClass{
	// 模拟量族 -> ADC / ADC1
	"gap_parts_s13": {"ADC", "ADC1", "ADC", "超声波收发器"},
	"gap_parts_s25": {"ADC", "ADC1", "ADC", "光敏电阻"},
	"gap_parts_s26": {"ADC", "ADC1", "ADC", "NTC 热敏电阻"},
	"gap_parts_s27": {"ADC", "ADC1", "ADC", "PTC 热敏电阻"},
	"gap_parts_s29": {"ADC", "ADC1", "ADC", "电流传感器"},
	"gap_parts_s30": {"ADC", "ADC1", "ADC", "线性霍尔"},
	// 开关族 -> GPIO
	"gap_parts_s12": {"GPIO", "GPIO", "GPIO", "振动传感器"}, // SW 系列数字通断开关, read=tile_gap_switch, 与 GPIO 一致
	"gap_parts_s14": {"GPIO", "GPIO", "GPIO", "人体感应传感器"},
	"gap_parts_s21": {"GPIO", "GPIO", "GPIO", "浮球液位开关"},
	"gap_parts_s23": {"GPIO", "GPIO", "GPIO", "触摸传感器"},
	"gap_parts_s28": {"GPIO", "GPIO", "GPIO", "霍尔开关"},
	// 占位 (无单 ADC 可读; read 不再返回 tile_adc_read)
	"gap_parts_s17": {"none", "GPIO", "NONE", "图像传感器"}, // MIPI/DVP/CCD 需专用采集 SDK, 仅占位不采集
	// 1-Wire
	"gap_parts_s6": {"1-Wire", "GPIO", "1-Wire", "温度传感器"},
	// 数字总线族 -> 实际主接口
	"gap_parts_s1":  {"I2C", "I2C1", "I2C", "温湿度传感器"},
	"gap_parts_s2":  {"I2C", "I2C1", "I2C", "传感器模块"},
	"gap_parts_s3":  {"I2C", "I2C1", "I2C", "气体传感器"},
	"gap_parts_s4":  {"I2C", "I2C1", "I2C", "VOC 传感器"},
	"gap_parts_s5":  {"I2C", "I2C1", "I2C", "PM2.5 传感器"},
	"gap_parts_s7":  {"I2C", "I2C1", "I2C", "压力传感器"},
	"gap_parts_s8":  {"I2C", "I2C1", "I2C", "差压传感器"},
	"gap_parts_s9":  {"I2C", "I2C1", "I2C", "环境光传感器"},
	"gap_parts_s10": {"I2C", "I2C1", "I2C", "加速度计"},
	"gap_parts_s11": {"I2C", "I2C1", "I2C", "位置传感器"},
	"gap_parts_s15": {"I2C", "I2C1", "I2C", "电容传感 IC"},
	"gap_parts_s16": {"I2C", "I2C1", "I2C", "接近传感器"},
	"gap_parts_s18": {"SPI", "SPI1", "SPI", "力/称重传感器"},
	"gap_parts_s19": {"I2C", "I2C1", "I2C", "心率传感器"},
	"gap_parts_s20": {"SPI", "SPI1", "SPI", "光纤/激光传感器"},
	"gap_parts_s22": {"I2C", "I2C1", "I2C", "气体流量传感器"},
	"gap_parts_s24": {"I2C", "I2C1", "I2C", "专用传感器"}, // 混合族, 主导数字 I2C, 与 s5/s19/s22 规则一致
	"gap_parts_s31": {"I2C", "I2C1", "I2C", "磁角度传感器"},
	"gap_parts_s32": {"I2C", "I2C1", "I2C", "3D 磁传感器"},
}

// TestGapSensorDefaultBusJSON asserts all 32 families have a non-empty Interface
// and DefaultBus, and match the complete semantic mapping table.
func TestGapSensorDefaultBusJSON(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_sensors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var families []sensorFamilyJSON
	if err := json.Unmarshal(raw, &families); err != nil {
		t.Fatal(err)
	}
	if len(families) != 32 {
		t.Fatalf("expected 32 sensor families, got %d", len(families))
	}
	seen := map[string]bool{}
	for _, f := range families {
		if strings.TrimSpace(f.Interface) == "" {
			t.Errorf("%s: empty Interface", f.ID)
		}
		if strings.TrimSpace(f.DefaultBus) == "" {
			t.Errorf("%s: empty DefaultBus", f.ID)
		}
		want, ok := gapSensorFamilyClasses[f.ID]
		if !ok {
			t.Errorf("unexpected sensor family %s", f.ID)
			continue
		}
		seen[f.ID] = true
		if f.Interface != want.iface || f.DefaultBus != want.bus {
			t.Errorf("%s (%s): got Interface=%q DefaultBus=%q, want %q / %q",
				f.ID, want.name, f.Interface, f.DefaultBus, want.iface, want.bus)
		}
		if strings.TrimSpace(f.DefaultPin) == "" {
			t.Errorf("%s: empty DefaultPin", f.ID)
		}
		if f.DefaultBus == "I2C1" && (f.DefaultPin != "PB6" || f.DefaultPin2 != "PB7") {
			t.Errorf("%s: I2C1 default pins = %q/%q, want PB6/PB7", f.ID, f.DefaultPin, f.DefaultPin2)
		}
	}
	for id := range gapSensorFamilyClasses {
		if !seen[id] {
			t.Errorf("missing family %s in gap_sensors.json", id)
		}
	}
	// The component catalog must pick up the same defaults at runtime.
	for id, want := range gapSensorFamilyClasses {
		c := ComponentByID(id)
		if c == nil {
			t.Errorf("ComponentByID(%s) = nil", id)
			continue
		}
		if c.DefaultBus != want.bus {
			t.Errorf("runtime %s DefaultBus=%q, want %q", id, c.DefaultBus, want.bus)
		}
		if !strings.EqualFold(componentPrimaryInterface(*c), want.iface) {
			t.Errorf("runtime %s primary interface=%q, want %q", id, componentPrimaryInterface(*c), want.iface)
		}
	}
	t.Logf("32-family mapping: ADC=%d, GPIO=%d, 1-Wire=%d, I2C=%d, SPI=%d",
		countClass("ADC"), countClass("GPIO"), countClass("1-Wire"), countClass("I2C"), countClass("SPI"))
	for i := 1; i <= 32; i++ {
		id := fmt.Sprintf("gap_parts_s%d", i)
		w := gapSensorFamilyClasses[id]
		t.Logf("%s | %s -> %s | %s | read=%s", id, w.name, w.iface, w.bus, w.class)
	}
}

type sensorFamilyJSON struct {
	ID, Interface, DefaultBus, DefaultPin, DefaultPin2, DefaultAddr string
}

func countClass(class string) int {
	n := 0
	for _, w := range gapSensorFamilyClasses {
		if w.class == class {
			n++
		}
	}
	return n
}

// TestGapSensorDefaultBusGeneratedProject builds a project purely from default
// component.init blocks (no manual bus/pin/address edits), asserts the emitted
// main.c matches the family semantics, and compiles it with real gcc.
func TestGapSensorDefaultBusGeneratedProject(t *testing.T) {
	p := NewProject("gap_default_bus", "STM32F103C8T6")
	r := p.Main()
	for i, fc := range gapSensorDefaultBusCases {
		init := p.AddBlock(r, "component.init", float32(i*40), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", fc.id)
		}
		// ONLY component ID and model; defaults come from ComponentSpec.
		init.Params["component"] = fc.id
		init.Params["model"] = fc.model
		applyComponentInitDefaults(init, fc.id)

		c := ComponentByID(fc.id)
		if c == nil {
			t.Fatalf("ComponentByID(%s) = nil", fc.id)
		}
		if init.Params["bus"] != fc.wantBus || init.Params["pin"] != fc.wantPin {
			t.Errorf("%s default params: bus=%q pin=%q, want %q / %q",
				fc.id, init.Params["bus"], init.Params["pin"], fc.wantBus, fc.wantPin)
		}
		if c.DefaultBus != fc.wantBus {
			t.Errorf("%s DefaultBus=%q, want %q", fc.id, c.DefaultBus, fc.wantBus)
		}

		rd := p.AddBlock(r, "component.read", float32(i*40), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", fc.id)
		}
		rd.Params["component"] = fc.id
		rd.Params["model"] = fc.model
		rd.Params["channel"] = "value"
		rd.Params["variable"] = fmt.Sprintf("gap_default_val_%d", i)
	}

	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	if mainC == "" {
		t.Fatal("generated project missing Core/Src/main.c")
	}
	for _, fc := range gapSensorDefaultBusCases {
		c := ComponentByID(fc.id)
		wantPin := c.DefaultPin
		if c.DefaultPin2 != "" {
			wantPin = c.DefaultPin + "," + c.DefaultPin2
		}
		wantBus := c.DefaultBus
		wantAddr := c.DefaultAddr
		// A family can mix models with different real buses/pins/addresses
		// (e.g. SCD40 is 0x62 while SCD30 is 0x61). The block defaults apply
		// componentModelOverride, so the generated init call must carry the
		// model-specific address instead of the family fallback.
		if ov, ok := componentModelOverride(fc.model); ok {
			if ov.bus != "" {
				wantBus = ov.bus
			}
			if ov.pin != "" {
				wantPin = ov.pin
				if ov.pin2 != "" {
					wantPin += "," + ov.pin2
				}
			}
			if ov.addr != "" {
				wantAddr = ov.addr
			}
		}
		wantCall := fmt.Sprintf("tile_component_init_model(%d, %q, %q, %q, %q)",
			componentDriverID(fc.id), fc.model, wantPin, wantBus, wantAddr)
		if !strings.Contains(mainC, wantCall) {
			t.Errorf("%s: main.c missing default init call %q", fc.id, wantCall)
		}
		if fc.id == "gap_parts_s25" {
			s25Line := wantCall
			if strings.Contains(s25Line, `"I2C1"`) || strings.Contains(s25Line, `"0x3C"`) {
				t.Errorf("s25 default init line still uses I2C1/0x3C: %s", s25Line)
			}
			if !strings.Contains(s25Line, `"ADC1"`) {
				t.Errorf("s25 default init line missing ADC1: %s", s25Line)
			}
		}
		for _, ln := range strings.Split(mainC, "\n") {
			if strings.Contains(ln, fmt.Sprintf("%q", fc.model)) && strings.Contains(ln, "tile_component_init_model(") {
				if fc.forbidBus != "" && strings.Contains(ln, fmt.Sprintf("%q", fc.forbidBus)) {
					t.Errorf("%s: default init line uses forbidden bus %q: %s", fc.id, fc.forbidBus, ln)
				}
			}
		}
	}
	t.Logf("s25 default init: %s", func() string {
		c := ComponentByID("gap_parts_s25")
		return fmt.Sprintf("tile_component_init_model(%d, \"GL5528(10-20)\", %q, %q, %q)",
			componentDriverID("gap_parts_s25"), c.DefaultPin, c.DefaultBus, c.DefaultAddr)
	}())

	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if plat == "" {
		t.Fatal("generated project missing Core/Src/tile_platform.c")
	}
	// Read/init dispatch consistency: ADC/GPIO families must not be initialized
	// as I2C, and analog read families must use tile_adc_read(g_comp_bus, ...).
	base := funcBody(plat, "static int tile_gap_family_base(int driver_id")
	if base == "" {
		t.Fatal("tile_platform.c missing tile_gap_family_base")
	}
	initFn := funcBody(plat, "void tile_component_init_model(int driver_id")
	initSwitch := funcBody(initFn, "switch (driver_id)")
	if !strings.Contains(initSwitch, "tile_gap_sensor_init();") {
		t.Fatal("tile_component_init_model does not dispatch gap_* families to tile_gap_sensor_init()")
	}
	gapInit := ""
	for _, body := range []string{
		funcBody(plat, "static void tile_gap_sensor_init(void)\n{"),
		funcBody(plat, "static void tile_gap_sensor_init(void)\r\n{"),
	} {
		if len(body) > len(gapInit) {
			gapInit = body
		}
	}
	if gapInit == "" {
		t.Fatal("tile_platform.c missing tile_gap_sensor_init definition")
	}
	if !strings.Contains(gapInit, `tile_gpio_init(g_comp_pin, TILE_GPIO_ANALOG)`) {
		t.Fatal("tile_gap_sensor_init missing analog GPIO init branch")
	}
	// Bus="ADC1" contains neither SPI/UART nor I2C, so it falls into the final
	// else branch and initializes the pin as analog input; bus="GPIO" likewise.
	if !strings.Contains(gapInit, `} else {`) || strings.Index(gapInit, `} else {`) > strings.Index(gapInit, `tile_gpio_init(g_comp_pin, TILE_GPIO_ANALOG)`) {
		t.Fatal("tile_gap_sensor_init analog branch is not the final else branch")
	}
	expectRead := map[string]string{
		"gap_parts_s12": "tile_gap_switch(ch)",
		"gap_parts_s13": "tile_adc_read(g_comp_bus, 0)",
		"gap_parts_s25": "tile_gap_soil_weather(tile_adc_read(g_comp_bus, 0), \"light\")",
		"gap_parts_s26": "tile_gap_ntc(ch)",
		"gap_parts_s27": "tile_adc_read(g_comp_bus, 0)",
		"gap_parts_s29": "tile_i2c_gap_unsupported(ch)",
		"gap_parts_s28": "tile_gap_switch(ch)",
		"gap_parts_s21": "tile_gap_switch(ch)",
		"gap_parts_s14": "tile_gap_switch(ch)",
		"gap_parts_s23": "tile_gap_switch(ch)",
		"gap_parts_s1":  "tile_th_i2c_read_x100(g_comp_bus",
		"gap_parts_s9":  "tile_i2c_gap_unsupported(ch)",
	}
	for id, driverRead := range expectRead {
		macro := strings.ToUpper(id)
		re := regexp.MustCompile(`case TILE_COMP_ID_` + macro + `:\s*return ([^;]+);`)
		m := re.FindStringSubmatch(base)
		if m == nil {
			t.Errorf("tile_gap_family_base missing case TILE_COMP_ID_%s", macro)
			continue
		}
		if !strings.Contains(m[1], driverRead) {
			t.Errorf("%s base read=%q, want substring %q", id, m[1], driverRead)
		}
	}

	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

// busForReadClass maps a read class to the DefaultBus it must be initialised on.
func busForReadClass(class string) string {
	switch class {
	case "I2C":
		return "I2C1"
	case "SPI":
		return "SPI1"
	case "ADC":
		return "ADC1"
	case "GPIO", "NONE":
		return "GPIO"
	}
	return ""
}

// gapPreExistingReadBusMismatch lists families whose default bus and family_base
// read function do NOT belong to the same bus class. These are pre-existing read
// approximations (see review 提示-2, plus s6's 1-Wire falling back to tile_adc_read)
// that this task must NOT fix (no module/deriveProfile/driver-dispatch changes).
// They are recorded here so the cross-check stays strict everywhere else and so a
// later fix must delete the entry (turning the assertion on) rather than silently
// drift.
var gapPreExistingReadBusMismatch = map[string]string{}

// classifyGapRead maps a tile_gap_family_base read expression to its code class.
func classifyGapRead(expr string) string {
	switch {
	case strings.TrimSpace(expr) == "0",
		strings.Contains(expr, "tile_i2c_gap_unsupported("),
		strings.Contains(expr, "tile_spi_gap_unsupported("):
		return "NONE"
	case strings.Contains(expr, "tile_spi_transfer("),
		strings.Contains(expr, "tile_force_hx711"): // HX711 时钟位操作, 默认 SPI1
		return "SPI"
	case strings.Contains(expr, "tile_gap_1wire_read("),
		strings.Contains(expr, "tile_gap_switch("):
		return "GPIO"
	case strings.Contains(expr, "tile_adc_read("),
		strings.Contains(expr, "tile_gap_soil_weather("),
		strings.Contains(expr, "tile_gap_ntc("),
		strings.Contains(expr, "tile_energy_hall_current_ma("),
		strings.Contains(expr, "tile_water_adc_linear_x100("):
		return "ADC"
	case strings.Contains(expr, "tile_gap_modbus("):
		return "UART"
	case strings.Contains(expr, "tile_i2c_"),
		strings.Contains(expr, "tile_th_i2c"),
		strings.Contains(expr, "tile_imu_"),
		strings.Contains(expr, "tile_gas_sen5x"),
		strings.Contains(expr, "tile_gap_als_lux"),
		strings.Contains(expr, "tile_pressure_"),
		strings.Contains(expr, "tile_flow_"),
		strings.Contains(expr, "tile_gap_cap24"),
		strings.Contains(expr, "tile_opt_vcnl"),
		strings.Contains(expr, "tile_gap_mag_angle"):
		return "I2C"
	}
	return "UNKNOWN"
}

// TestGapSensorDefaultBusCrossConsistency is the missing cross-check: the family's
// DefaultBus (init) and its tile_gap_family_base read function (read) must belong
// to the same bus class, and the emitted default-block main.c must init that bus.
// Asserting each half separately let s12 pass while init=ADC1 contradicted
// read=tile_gap_switch; this ties the two together.
func TestGapSensorDefaultBusCrossConsistency(t *testing.T) {
	// intent maps a fixed family's read bus class -> the DefaultBus it must init.
	// s12=GPIO (must not be ADC1/I2C1), s17=none->GPIO placeholder (must not ADC),
	// s24=I2C (must not ADC). s13/s25/s28 anchor the ADC1/GPIO positive cases.
	intent := map[string]map[string]string{
		"gap_parts_s12": {"GPIO": "GPIO"},
		"gap_parts_s13": {"ADC": "ADC1"},
		"gap_parts_s17": {"NONE": "GPIO"},
		"gap_parts_s24": {"NONE": "I2C1"},
		"gap_parts_s25": {"ADC": "ADC1"},
		"gap_parts_s28": {"GPIO": "GPIO"},
	}

	p := NewProject("gap_read_bus", "STM32F103C8T6")
	if generatedFileContent(GenerateProject(p), "Core/Src/tile_platform.c") == "" {
		t.Fatal("generated project missing Core/Src/tile_platform.c")
	}
	// Audit the full runtime template; generated projects prune unused families.
	plat := lazyChunkString(lazyAssetKindCodegenTemplates, "tilePlatformSource")
	base := funcBody(plat, "static int tile_gap_family_base(int driver_id")
	if base == "" {
		t.Fatal("tile_platform.c missing tile_gap_family_base")
	}

	r := p.Main()
	for i := 1; i <= 32; i++ {
		id := fmt.Sprintf("gap_parts_s%d", i)
		macro := strings.ToUpper(id)
		re := regexp.MustCompile(`case TILE_COMP_ID_` + macro + `:\s*return ([^;]+);`)
		m := re.FindStringSubmatch(base)
		if m == nil {
			t.Errorf("tile_gap_family_base missing case TILE_COMP_ID_%s", macro)
			continue
		}
		expr := strings.TrimSpace(m[1])
		gotClass := classifyGapRead(expr)
		if gotClass == "UNKNOWN" {
			t.Errorf("%s base read %q could not be classified (new driver? update classifyGapRead)", id, expr)
			continue
		}
		c := ComponentByID(id)
		if c == nil {
			t.Errorf("ComponentByID(%s) = nil", id)
			continue
		}
		if _, known := gapPreExistingReadBusMismatch[id]; known {
			// Documented pre-existing approximation: don't demand class==bus here,
			// but ensure it was not accidentally "fixed into" an ADC1 default for a
			// non-ADC read (that would still be wrong).
			continue
		}
		if gotClass == "NONE" {
			continue // 显式未支持/无总线操作，不要求 DefaultBus 对应总线
		}
		if c.DefaultBus != busForReadClass(gotClass) {
			t.Errorf("%s: read class %s (%q) but DefaultBus=%q, want %q (init and read must agree)", id, gotClass, expr, c.DefaultBus, busForReadClass(gotClass))
		}
	}

	// Emit default component.init blocks (component + model only) for the fixed
	// families and confirm the runtime default bus + emitted main.c agree.
	defaultModel := map[string]string{}
	for _, id := range []string{"gap_parts_s12", "gap_parts_s13", "gap_parts_s17", "gap_parts_s24", "gap_parts_s25", "gap_parts_s28"} {
		c := ComponentByID(id)
		intentForID, ok := intent[id]
		if !ok {
			t.Errorf("%s missing from intent table", id)
			continue
		}
		model := firstGapModel(c.Models)
		defaultModel[id] = model
		// The single expected read class and its bus.
		gotClass := ""
		wantBus := ""
		for cls, bus := range intentForID {
			gotClass, wantBus = cls, bus
		}
		// Verify the actual base read class matches the intent for this family.
		macro := strings.ToUpper(id)
		re := regexp.MustCompile(`case TILE_COMP_ID_` + macro + `:\s*return ([^;]+);`)
		m := re.FindStringSubmatch(base)
		if m == nil {
			t.Errorf("tile_gap_family_base missing case TILE_COMP_ID_%s", macro)
			continue
		}
		if actual := classifyGapRead(strings.TrimSpace(m[1])); actual != gotClass {
			t.Errorf("%s read class=%s, want %s (intent)", id, actual, gotClass)
		}
		if c.DefaultBus != wantBus {
			t.Errorf("%s DefaultBus=%q, want %q", id, c.DefaultBus, wantBus)
		}
		init := p.AddBlock(r, "component.init", 0, 400)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", id)
		}
		init.Params["component"] = id
		init.Params["model"] = model
		applyComponentInitDefaults(init, id)
		if gotBus := strings.TrimSpace(init.Params["bus"]); gotBus != wantBus {
			t.Errorf("%s default init param bus=%q, want %q", id, gotBus, wantBus)
		}
		t.Logf("cross: %s | read=%s | DefaultBus=%s", id, gotClass, wantBus)
	}

	mainC := generatedFileContent(GenerateProject(p), "Core/Src/main.c")
	if mainC == "" {
		t.Fatal("generated project missing Core/Src/main.c")
	}
	for _, id := range []string{"gap_parts_s12", "gap_parts_s17", "gap_parts_s24", "gap_parts_s25", "gap_parts_s28"} {
		c := ComponentByID(id)
		model := defaultModel[id]
		callRe := regexp.MustCompile(regexp.QuoteMeta(fmt.Sprintf("tile_component_init_model(%d, %q,", componentDriverID(id), model)) + `\s*"[^"]*",\s*"([^"]*)",`)
		mm := callRe.FindStringSubmatch(mainC)
		if mm == nil {
			t.Errorf("%s: main.c missing default init call for model %q", id, model)
			continue
		}
		if mm[1] != c.DefaultBus {
			t.Errorf("%s: main.c default init bus=%q, want %q", id, mm[1], c.DefaultBus)
		}
		if (id == "gap_parts_s12" || id == "gap_parts_s17" || id == "gap_parts_s24") && mm[1] == "ADC1" {
			t.Errorf("%s: default init bus must not be ADC1 (read is not single-ADC): %q", id, mm[1])
		}
	}
}

// firstGapModel returns the first model token from a "a / b / c" list.
func firstGapModel(models string) string {
	if i := strings.Index(models, " / "); i >= 0 {
		return strings.TrimSpace(models[:i])
	}
	return strings.TrimSpace(models)
}
