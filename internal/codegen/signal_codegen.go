package codegen

// 信号与测量积木的代码生成参数映射。

func WaveKindCode(label string) string {
	switch label {
	case "正弦波":
		return "TILE_WAVE_SINE"
	case "余弦波":
		return "TILE_WAVE_COSINE"
	case "方波":
		return "TILE_WAVE_SQUARE"
	case "三角波":
		return "TILE_WAVE_TRIANGLE"
	case "锯齿波":
		return "TILE_WAVE_SAWTOOTH"
	case "傅里叶合成-方波":
		return "TILE_WAVE_FOURIER_SQUARE"
	case "傅里叶合成-三角波":
		return "TILE_WAVE_FOURIER_TRIANGLE"
	case "傅里叶合成-锯齿波":
		return "TILE_WAVE_FOURIER_SAWTOOTH"
	case "自定义傅里叶级数":
		return "TILE_WAVE_FOURIER_CUSTOM"
	}
	return "TILE_WAVE_SINE"
}

func ScopeTriggerCode(label string) string {
	switch label {
	case "上升沿":
		return "TILE_SCOPE_TRIG_RISING"
	case "下降沿":
		return "TILE_SCOPE_TRIG_FALLING"
	}
	return "TILE_SCOPE_TRIG_SOFT"
}

func ScopeMetricCode(label string) int {
	switch label {
	case "峰峰值 (mV)":
		return 0
	case "有效值 (mV)":
		return 1
	case "平均值 (mV)":
		return 2
	case "最大值 (mV)":
		return 3
	case "最小值 (mV)":
		return 4
	case "频率 (Hz)":
		return 5
	case "占空比 (0.001)":
		return 6
	case "基波频率 (Hz)":
		return 7
	case "基波幅度 (mV)":
		return 8
	case "THD (0.001)":
		return 9
	}
	return 0
}

func PowerMetricCode(label string) int {
	switch label {
	case "电压有效值 (mV)":
		return 0
	case "电流有效值 (mA)":
		return 1
	case "有功功率 (mW)":
		return 2
	case "视在功率 (mVA)":
		return 3
	case "功率因数 (0.001)":
		return 4
	case "累计电能 (mJ)":
		return 5
	case "频率 (Hz)":
		return 6
	}
	return 2
}
