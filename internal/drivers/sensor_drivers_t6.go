//go:build !js || codegen_worker || ai_worker

package drivers

// T6（gap_parts_s17–s32）传感器家族与型号真实性审计的 Go 侧元数据。
// 仅提供审计索引，不注册组件、不修改共享 gap_sensors.json 或生成器。
// 对应 C 协议片段见 sensor_drivers_t6_c.inc；证据见
// .../gap_work/patches/T6_patch.json 与 .../gap_work/evidence/T6/T6_notes.md。

type SensorDriverT6Family struct {
	ID          string
	Interface   string
	DefaultBus  string
	DefaultAddr string
	SDKStatus   string
	Models      int
}

// SensorDriverFamiliesT6 返回 T6 审计后的 16 族默认接口/总线/地址与 SDK 状态。
func SensorDriverFamiliesT6() []SensorDriverT6Family {
	return []SensorDriverT6Family{
		{"gap_parts_s17", "none", "GPIO", "-", "blocked", 21},
		{"gap_parts_s18", "SPI", "SPI1", "-", "verified", 18},
		{"gap_parts_s19", "I2C", "I2C1", "0x57", "verified", 8},
		{"gap_parts_s20", "SPI", "SPI1", "-", "blocked", 8},
		{"gap_parts_s21", "GPIO", "GPIO", "-", "no_sdk_required", 7},
		{"gap_parts_s22", "I2C", "I2C1", "0x2E", "verified", 2},
		{"gap_parts_s23", "GPIO", "GPIO", "-", "no_sdk_required", 60},
		{"gap_parts_s24", "I2C", "I2C1", "0x2A", "blocked", 40},
		{"gap_parts_s25", "ADC", "ADC1", "-", "no_sdk_required", 40},
		{"gap_parts_s26", "ADC", "ADC1", "-", "no_sdk_required", 40},
		{"gap_parts_s27", "ADC", "ADC1", "-", "no_sdk_required", 20},
		{"gap_parts_s28", "GPIO", "GPIO", "-", "no_sdk_required", 110},
		{"gap_parts_s29", "ADC", "ADC1", "-", "no_sdk_required", 90},
		{"gap_parts_s30", "ADC", "ADC1", "-", "no_sdk_required", 60},
		{"gap_parts_s31", "SPI", "SPI1", "-", "verified", 50},
		{"gap_parts_s32", "I2C", "I2C1", "0x35", "verified", 32},
	}
}

// SensorDriverT6CSource returns the standalone C runtime fragment path.
const SensorDriverT6CSource = "sensor_drivers_t6_c.inc"
