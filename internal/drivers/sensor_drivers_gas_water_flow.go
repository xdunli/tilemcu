//go:build !js || codegen_worker || ai_worker

package drivers

// TileMCU「2596 缺口驱动族」阶段2A P0 三大传感器领域（气体/空气质量、水质/离子/生化、
// 压力/流量/物位）的 C 运行时协议族描述与测试辅助。
//
// 真实 C 读写逻辑位于 assets/lazy/codegen_templates.json 的 tilePlatformSource
// 末尾（标记 /* === 2596-GAS-WATER-FLOW-APPENDED */）。本文件只提供 Go 侧元数据，
// 不参与 components.go 目录注册，避免与并行目录会话冲突。

// SensorDriverFamilyGWWF 描述一个已在 tilePlatformSource 中实现的 C 协议族。
type SensorDriverFamilyGWWF struct {
	Name       string
	Domain     string
	Models     []string
	Functions  []string
	SourceNote string
}

// SensorDriverFamiliesGasWaterFlow 返回阶段2A 已实现的协议族清单（供目录/审计与测试引用）。
func SensorDriverFamiliesGasWaterFlow() []SensorDriverFamilyGWWF {
	return []SensorDriverFamilyGWWF{
		{
			Name:   "Sensirion SEN5x",
			Domain: "gas_air_quality",
			Models: []string{"SEN50", "SEN54", "SEN55", "SEN60", "SEN61", "SEN62", "SEN63C", "SEN65", "SEN66", "SEN68"},
			Functions: []string{
				"tile_sen5x_parse_values", "tile_gas_sen5x_read_x10", "tile_gas_sen5x_read_product_name",
			},
			SourceNote: "Sensirion arduino-i2c-sen5x SensirionI2CSen5x.cpp: 0x69, 0x0021/0x0104/0x0202/0xD033/0x03C4",
		},
		{
			Name:   "Sensirion SPS30",
			Domain: "gas_air_quality",
			Models: []string{"SPS30"},
			Functions: []string{
				"tile_sps30_word_to_x10", "tile_gas_sps30_read_x10",
			},
			SourceNote: "Sensirion embedded-sps sps30.h: 0x69, 0x0010/0x0104/0x0202/0x0300/0xD100, 10 x IEEE754 float",
		},
		{
			Name:   "Winsen ZE08 / WZ-S 电化学甲醛 UART",
			Domain: "gas_air_quality",
			Models: []string{"ZE08-CH2O", "ZE03-", "WZ-S", "4HCHO", "7HCHO", "ME3-", "City 4*", "City 7*", "Alphasense A4/B4"},
			Functions: []string{
				"tile_gas_ze08_parse", "tile_gas_ze08_read_ppb",
			},
			SourceNote: "Winsen ZE08-CH2O / WZ-S datasheet: 0x04 0x03 hi lo ... chk / 0xFF 0xFE 0x04 0x03 ...",
		},
		{
			Name:   "Figaro TGS / MQ 加热与 Rs/R0",
			Domain: "gas_air_quality",
			Models: []string{"TGS2615", "TGS2616", "TGS2617", "TGS6810", "TGS821", "TGS813", "TGS816", "MQ-2", "MQ-135"},
			Functions: []string{
				"tile_gas_tgs_rs_ohm", "tile_gas_tgs_ppm_from_ratio",
			},
			SourceNote: "Figaro TGS datasheets: Rs = RL*(Vc-Vs)/Vs, log-log Rs/R0 calibration",
		},
		{
			Name:   "ISE 离子电极能斯特方程",
			Domain: "water_ion_biochem",
			Models: []string{"NH4+", "NO3-", "Cl-", "Ca2+", "K+", "Na+", "F-", "Pb2+", "Cu2+", "Cd2+", "CN-", "Ag+", "I-", "S2-"},
			Functions: []string{
				"tile_water_ise_mv_to_ppm_x1000", "tile_water_adc_linear_x100",
			},
			SourceNote: "Nernst E = E0 + (2.303RT/nF)log10(c), 25C slope = 59.16/n mV/decade",
		},
		{
			Name:   "RS485 Modbus RTU 水质通用",
			Domain: "water_ion_biochem",
			Models: []string{"DDS-307", "EC-5", "5TE", "TEROS 10", "TEROS 11", "TEROS 12", "SEN0221", "SEN0222", "SEN0223", "LDO101", "HACH LDO", "COD", "BOD", "UV254", "TOC", "Turbidity"},
			Functions: []string{
				"tile_gw_modbus_crc16", "tile_water_modbus_query", "tile_water_adc_linear_x100",
			},
			SourceNote: "Modbus RTU 03h read-holding-registers, CRC16 poly 0xA001, 4-20mA/0-3.3V linear span",
		},
		{
			Name:   "Sensirion SDP8xx / SDP3x 差压",
			Domain: "pressure_flow_level",
			Models: []string{"SDP800", "SDP810", "SDP31", "SDP32", "SDP1000", "SDP2000"},
			Functions: []string{
				"tile_sdp8xx_frame_to_pa_x100", "tile_pressure_sdp8xx_read_pa", "tile_pressure_sdp3x_read_pa",
			},
			SourceNote: "Sensirion arduino-i2c-sdp SensirionI2CSdp.cpp: 0x362F/0x3608/0x3FF9/0x3677, Pa = raw / scale",
		},
		{
			Name:   "Sensirion SFM3xxx 流量",
			Domain: "pressure_flow_level",
			Models: []string{"SFM3000", "SFM3019", "SFM3119", "SFM3200", "SFM3300", "SFM3400", "SFM4100", "SFM4300", "SFM5400", "SFM6000"},
			Functions: []string{
				"tile_flow_sfm3000_raw_to_slm_x1000", "tile_flow_sfm3xxx_read_slm", "tile_flow_sfm_common_read_slm",
			},
			SourceNote: "Sensirion embedded-sfm sfm_common.c & arduino-i2c-sfm3000: SFM3000 scale=140 offset=32000; 0x3661 read scale/offset",
		},
		{
			Name:   "Honeywell HSC / SSC / ABP / MPR",
			Domain: "pressure_flow_level",
			Models: []string{"HSC", "SSC", "ABP", "MPR"},
			Functions: []string{
				"tile_pressure_honeywell_parse", "tile_pressure_honeywell_raw_to_pa_x100",
				"tile_pressure_honeywell_read_pa", "tile_pressure_honeywell_temp_x100",
			},
			SourceNote: "Honeywell HSC/SSC/ABP datasheet: P = (Praw-Pmin)/(Pmax-Pmin)*(PmaxOut-PminOut)+PminOut",
		},
		{
			Name:   "脉冲 / 模拟 / 串口流量",
			Domain: "pressure_flow_level",
			Models: []string{"MF5706", "MF5712", "D6F-01A1", "D6F-50A1", "AWM720P1", "YF-B7", "YF-B8", "TUF-2000M"},
			Functions: []string{
				"tile_flow_pulse_to_lpm_x100", "tile_flow_adc_to_lpm_x100", "tile_flow_mf57xx_parse",
			},
			SourceNote: "pulse L/min = F(Hz)*60/K; analog linear span; MF5706/MF5712 serial frame",
		},
	}
}
