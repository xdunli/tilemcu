//go:build !js

package main

// 无刷电机（BLDC / PMSM）模板：覆盖六步霍尔、六步无感反电动势、正弦波 V/F、
// FOC 编码器速度环/位置环、FOC 无感 HFI + 观测器、航模电调 PWM 油门。

type bldcPresetBuilder struct {
	p        *Project
	r        *Routine
	lastInit *Block
	loop     *Block
	lastBody *Block
	yInit    float32
	yBody    float32
	vars     map[string]bool
}

func newBLDCPreset(id, chip, desc string) *bldcPresetBuilder {
	p := NewProject(id, chip)
	p.Description = desc
	return &bldcPresetBuilder{p: p, r: p.Main(), vars: map[string]bool{}}
}

func (b *bldcPresetBuilder) setParams(blk *Block, label string, params map[string]string) {
	if label != "" {
		blk.Label = label
	}
	for k, v := range params {
		blk.Params[k] = v
	}
}

func (b *bldcPresetBuilder) initBlock(typ, label string, params map[string]string) *Block {
	b.yInit += 90
	blk := b.p.AddBlock(b.r, typ, 60, b.yInit)
	if blk == nil {
		return nil
	}
	b.setParams(blk, label, params)
	if b.lastInit != nil {
		b.p.AddEdge(b.r, b.lastInit.ID, "out", blk.ID, "in")
	}
	b.lastInit = blk
	return blk
}

func (b *bldcPresetBuilder) startLoop() *Block {
	loop := b.p.AddBlock(b.r, "flow.loop", 440, 60)
	if loop == nil {
		return nil
	}
	b.setParams(loop, "主循环（无刷电机控制）", map[string]string{"condition": "1"})
	if b.lastInit != nil {
		b.p.AddEdge(b.r, b.lastInit.ID, "out", loop.ID, "in")
	}
	b.loop = loop
	b.lastBody = nil
	b.yBody = 100
	return loop
}

func (b *bldcPresetBuilder) body(typ, label string, params map[string]string) *Block {
	b.yBody += 84
	blk := b.p.AddBlock(b.r, typ, 680, b.yBody)
	if blk == nil {
		return nil
	}
	b.setParams(blk, label, params)
	if b.lastBody == nil {
		if b.loop != nil {
			b.p.AddEdge(b.r, b.loop.ID, "body", blk.ID, "in")
		}
	} else {
		b.p.AddEdge(b.r, b.lastBody.ID, "out", blk.ID, "in")
	}
	b.lastBody = blk
	return blk
}

func (b *bldcPresetBuilder) variable(name, comment string) {
	if name == "" || b.vars[name] {
		return
	}
	b.vars[name] = true
	b.p.AddVariable(name, "int", "0", comment)
}

func bldcInitParams(model string, polePairs, kv int) map[string]string {
	return map[string]string{
		"motor_type":  "航模 / 外转子（1503 / 1506 / 2207 / 2208 / 2212 / 2814 / 3508 / 3115）",
		"motor_model": model,
		"timer":       "TIM1",
		"uh":          "PA8",
		"ul":          "PB13",
		"vh":          "PA9",
		"vl":          "PB14",
		"wh":          "PA10",
		"wl":          "PB15",
		"pwm_hz":      "20000",
		"deadtime_ns": "800",
		"pole_pairs":  bldcItoa(polePairs),
		"kv":          bldcItoa(kv),
		"max_duty":    "95",
	}
}

func bldcItoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [12]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (b *bldcPresetBuilder) analogPins(pins ...string) {
	for _, pin := range pins {
		b.initBlock("gpio.init", "ADC 模拟输入 "+pin, map[string]string{"pin": pin, "mode": "模拟输入"})
	}
}

func buildBLDCSixStepHall2212() *Project {
	b := newBLDCPreset("bldc-sixstep-hall-2212", "STM32F103C8T6",
		"入门演示：2212 KV1000 航模无刷（7 对极）+ 三相霍尔六步换相调速。PA0 电位器（ADC1_CH0）调油门 0~100%，TIM1 三相互补 PWM 输出（PA8/PB13、PA9/PB14、PA10/PB15），霍尔输入 PB0/PB1/PB5；F103 轻松运行，用于验证转向、相序和转速。")
	b.initBlock("bldc.init", "无刷电机初始化：2212 KV1000 / TIM1 三相互补 20kHz", bldcInitParams("2212 KV1000", 7, 1000))
	b.analogPins("PA0")
	loop := b.startLoop()
	b.variable("adc_throttle", "电位器 ADC 采样值")
	b.variable("throttle", "换算后的 0~100% 油门")
	b.body("adc.read", "读取油门电位器 ADC1_CH0 (PA0)", map[string]string{"instance": "ADC1", "channel": "0", "variable": "adc_throttle"})
	b.body("flow.set", "油门换算 0~100%", map[string]string{"variable": "throttle", "value": "(adc_throttle * 100) / 4095"})
	b.body("bldc.sixstep_hall", "六步霍尔换相（两相导通 + 霍尔测速）", map[string]string{
		"hall_u": "PB0", "hall_v": "PB1", "hall_w": "PB5",
		"throttle": "throttle", "direction": "正转",
		"hall_var": "bldc_hall", "rpm_var": "bldc_rpm",
	})
	b.body("flow.delay", "控制周期 2ms", map[string]string{"ms": "2"})
	_ = loop
	return b.p
}

func buildBLDCSixStepSensorless2212() *Project {
	b := newBLDCPreset("bldc-sixstep-sensorless-2212", "STM32F103C8T6",
		"无霍尔六步无感方案：2212 KV1000 航模无刷，三相端电压经电阻分压接 ADC1_CH0/1/2（PA0/PA1/PA2）检测悬空相反电动势过零点，自带预定位→开环强拖→闭环切入；PA3（ADC1_CH3）接电位器调运行油门。分压后电压必须低于 3.3V，调试请先小油门。")
	b.initBlock("bldc.init", "无刷电机初始化：2212 KV1000 / TIM1 三相互补 20kHz", bldcInitParams("2212 KV1000", 7, 1000))
	b.analogPins("PA0", "PA1", "PA2", "PA3")
	b.startLoop()
	b.variable("adc_throttle", "电位器 ADC 采样值")
	b.variable("throttle", "换算后的 0~100% 油门")
	b.body("adc.read", "读取油门电位器 ADC1_CH3 (PA3)", map[string]string{"instance": "ADC1", "channel": "3", "variable": "adc_throttle"})
	b.body("flow.set", "油门换算 10~100%", map[string]string{"variable": "throttle", "value": "10 + (adc_throttle * 90) / 4095"})
	b.body("bldc.sixstep_sensorless", "六步无感反电动势换相（ADC1 CH0/1/2）", map[string]string{
		"adc": "ADC1", "adc_u": "0", "adc_v": "1", "adc_w": "2",
		"throttle": "throttle", "startup_throttle": "25", "direction": "正转",
		"rpm_var": "bldc_rpm", "state_var": "bldc_state",
	})
	b.body("flow.delay", "快速循环捕捉过零点", map[string]string{"ms": "1"})
	return b.p
}

func buildBLDCSineVF2212() *Project {
	b := newBLDCPreset("bldc-sine-vf-2212", "STM32F103C8T6",
		"正弦波驱动（SPWM + SVPWM 零序注入，V/F 开环）：2212 KV1000 航模无刷，先 d 轴吸合对齐再按 20Hz 电频率、35% 调制幅度连续给三相正弦电压；比六步换相平滑、噪音小，可与六步模板对比波形和噪音。")
	b.initBlock("bldc.init", "无刷电机初始化：2212 KV1000 / TIM1 三相互补 20kHz", bldcInitParams("2212 KV1000", 7, 1000))
	b.initBlock("bldc.align", "启动前 d 轴吸合对齐转子", map[string]string{"throttle": "25", "hold_ms": "300"})
	b.startLoop()
	b.variable("sine_freq", "电频率 Hz，可改")
	b.variable("sine_amp", "调制幅度 %，可改")
	b.body("bldc.sine_run", "三相正弦波 V/F 运行 20Hz / 35%", map[string]string{"electrical_hz": "20", "amplitude": "35", "direction": "正转"})
	b.body("flow.delay", "控制周期 2ms", map[string]string{"ms": "2"})
	return b.p
}

func bldcFOCInitBlocks(b *bldcPresetBuilder, align bool) {
	b.initBlock("bldc.init", "无刷电机初始化：2212 KV1000 / TIM1 三相互补 20kHz", bldcInitParams("2212 KV1000", 7, 1000))
	b.analogPins("PA0", "PA1")
	b.initBlock("bldc.foc_config", "FOC 配置：双电阻电流采样 ADC1_CH0/CH1，2212 参数", map[string]string{
		"adc": "ADC1", "ia_ch": "0", "ib_ch": "1", "ic_ch": "-1",
		"current_gain": "0.0008", "r_phase": "0.1", "l_phase": "0.00005",
		"current_limit": "2.0", "voltage_limit": "12.0", "id_ref": "0.0", "field_weakening": "关闭",
	})
	b.initBlock("bldc.foc_calibrate", "上电电流零点校准（电机静止）", map[string]string{"samples": "256"})
	b.initBlock("bldc.foc_pid", "FOC 三环 PI 默认参数（电流/速度/位置）", map[string]string{
		"current_kp": "0.5", "current_ki": "20.0",
		"speed_kp": "0.002", "speed_ki": "0.05",
		"position_kp": "2.0", "position_ki": "0.0",
	})
	if align {
		b.initBlock("bldc.foc_align", "d 轴吸合对齐并记录编码器零偏", map[string]string{"align_voltage": "1.5", "hold_ms": "400"})
	}
}

func buildBLDCFOCEncoderSpeedF407() *Project {
	b := newBLDCPreset("bldc-foc-encoder-speed-f407", "STM32F407VGT6",
		"FOC 磁场定向控制（速度环 + AB 正交编码器）：STM32F407VGT6，2212 KV1000，TIM3 PA6/PA7 接编码器 AB 相，ADC1_CH0/CH1（PA0/PA1）双电阻电流采样，Clarke/Park + 电流环/速度环 + SVPWM 输出；目标转速 1000 RPM。")
	bldcFOCInitBlocks(b, false)
	b.initBlock("bldc.encoder_init", "编码器接口初始化 TIM3 PA6/PA7", map[string]string{"timer": "TIM3", "a_pin": "PA6", "b_pin": "PA7", "ppr": "1024", "pole_pairs": "7"})
	b.initBlock("bldc.encoder_read", "读取编码器并更新零偏（对齐前）", map[string]string{"timer": "TIM3", "ppr": "1024", "pole_pairs": "7", "angle_var": "encoder_angle", "speed_var": "encoder_rpm"})
	b.initBlock("bldc.foc_align", "d 轴吸合对齐并记录编码器零偏", map[string]string{"align_voltage": "1.5", "hold_ms": "400"})
	b.startLoop()
	b.body("bldc.encoder_read", "读取编码器电角度与转速", map[string]string{"timer": "TIM3", "ppr": "1024", "pole_pairs": "7", "angle_var": "encoder_angle", "speed_var": "encoder_rpm"})
	b.body("bldc.foc_run", "FOC 速度环运行 1000 RPM", map[string]string{
		"mode": "速度环（目标 RPM）", "sensor": "编码器（AB 相）", "target": "1000",
		"speed_var": "motor_rpm", "iq_var": "motor_iq_ma", "angle_var": "motor_angle",
	})
	b.body("flow.delay", "FOC 控制周期 2ms", map[string]string{"ms": "2"})
	return b.p
}

func buildBLDCFOCEncoderPositionF407() *Project {
	b := newBLDCPreset("bldc-foc-encoder-position-f407", "STM32F407VGT6",
		"FOC 位置闭环（位置环→速度环→电流环串级 PI + AB 编码器）：STM32F407VGT6，2212 KV1000，目标电角度 90.0°（900×0.1°），TIM3 PA6/PA7 接编码器，ADC1_CH0/CH1 双电阻电流采样；适合机器人关节/云台位置控制入门。")
	bldcFOCInitBlocks(b, false)
	b.initBlock("bldc.encoder_init", "编码器接口初始化 TIM3 PA6/PA7", map[string]string{"timer": "TIM3", "a_pin": "PA6", "b_pin": "PA7", "ppr": "1024", "pole_pairs": "7"})
	b.initBlock("bldc.encoder_read", "读取编码器（对齐前）", map[string]string{"timer": "TIM3", "ppr": "1024", "pole_pairs": "7", "angle_var": "encoder_angle", "speed_var": "encoder_rpm"})
	b.initBlock("bldc.foc_align", "d 轴吸合对齐并记录编码器零偏", map[string]string{"align_voltage": "1.5", "hold_ms": "400"})
	b.startLoop()
	b.body("bldc.encoder_read", "读取编码器电角度与转速", map[string]string{"timer": "TIM3", "ppr": "1024", "pole_pairs": "7", "angle_var": "encoder_angle", "speed_var": "encoder_rpm"})
	b.body("bldc.foc_run", "FOC 位置环运行到 90.0°（900×0.1°）", map[string]string{
		"mode": "位置环（目标角度 0.1°）", "sensor": "编码器（AB 相）", "target": "900",
		"speed_var": "motor_rpm", "iq_var": "motor_iq_ma", "angle_var": "motor_angle",
	})
	b.body("flow.delay", "FOC 控制周期 2ms", map[string]string{"ms": "2"})
	return b.p
}

func buildBLDCFOCSensorlessHFIF407() *Project {
	b := newBLDCPreset("bldc-foc-sensorless-hfi-f407", "STM32F407VGT6",
		"FOC 全速域无感（HFI 高频注入低速启动 + 反电动势磁链观测器/PLL 中高速切换）：STM32F407VGT6，2212 KV1000，ADC1_CH0/CH1 双电阻电流采样，目标 600 RPM；低速用高频注入跟踪转子凸极，超过 300 RPM 自动切换到观测器。")
	bldcFOCInitBlocks(b, false)
	b.initBlock("bldc.foc_sensorless_tune", "无感观测器与 HFI 参数配置", map[string]string{
		"observer_gain": "1000", "pll_kp": "500", "pll_ki": "5000",
		"hfi_hz": "1000", "hfi_voltage": "1.0", "switch_rpm": "300",
	})
	b.initBlock("bldc.foc_align", "启动前 d 轴吸合对齐", map[string]string{"align_voltage": "1.5", "hold_ms": "400"})
	b.startLoop()
	b.body("bldc.foc_run", "FOC 无感全速域运行 600 RPM（HFI → 观测器）", map[string]string{
		"mode": "速度环（目标 RPM）", "sensor": "无感 HFI 低频注入 + 观测器（零低速启动）", "target": "600",
		"speed_var": "motor_rpm", "iq_var": "motor_iq_ma", "angle_var": "motor_angle",
	})
	b.body("flow.delay", "FOC 控制周期 2ms", map[string]string{"ms": "2"})
	return b.p
}

func buildBLDCESCTHROTTLE2212() *Project {
	b := newBLDCPreset("bldc-esc-throttle-2212", "STM32F103C8T6",
		"航模无刷电调 PWM 油门模板：不经过三相桥，直接用 TIM4_CH1（PB6）输出标准 50Hz、1000~2000µs 电调信号驱动自带驱动板/电调的无刷电机；PA0（ADC1_CH0）电位器调油门 0~100%。")
	b.analogPins("PA0")
	b.startLoop()
	b.variable("adc_throttle", "电位器 ADC 采样值")
	b.variable("throttle", "换算后的 0~100% 油门")
	b.body("adc.read", "读取油门电位器 ADC1_CH0 (PA0)", map[string]string{"instance": "ADC1", "channel": "0", "variable": "adc_throttle"})
	b.body("flow.set", "油门换算 0~100%", map[string]string{"variable": "throttle", "value": "(adc_throttle * 100) / 4095"})
	b.body("bldc.esc_throttle", "输出航模电调 PWM 油门（TIM4_CH1 / PB6 / 50Hz）", map[string]string{
		"timer": "TIM4", "channel": "CH1", "pin": "PB6", "frequency": "50", "throttle": "throttle",
	})
	b.body("flow.delay", "每 20ms 更新一次电调信号", map[string]string{"ms": "20"})
	return b.p
}

var bldcPresetBuilders = map[string]func() *Project{
	"bldc-sixstep-hall-2212":         buildBLDCSixStepHall2212,
	"bldc-sixstep-sensorless-2212":   buildBLDCSixStepSensorless2212,
	"bldc-sine-vf-2212":              buildBLDCSineVF2212,
	"bldc-foc-encoder-speed-f407":    buildBLDCFOCEncoderSpeedF407,
	"bldc-foc-encoder-position-f407": buildBLDCFOCEncoderPositionF407,
	"bldc-foc-sensorless-hfi-f407":   buildBLDCFOCSensorlessHFIF407,
	"bldc-esc-throttle-2212":         buildBLDCESCTHROTTLE2212,
}

func init() {
	presetProjectTemplateMeta = append(presetProjectTemplateMeta,
		ProjectTemplate{ID: "bldc-sixstep-hall-2212", Category: TemplateCategoryExamples, Name: "无刷电机六步霍尔调速（2212 / F103）", Badge: "无刷六步霍尔", Chip: "STM32F103C8T6",
			Description: "2212 KV1000 航模无刷 + 三相霍尔六步换相，TIM1 三相互补 PWM 20kHz，PA0 电位器调速，F103 入门验证。",
			Build:       presetJSONBuilder("bldc-sixstep-hall-2212")},
		ProjectTemplate{ID: "bldc-sixstep-sensorless-2212", Category: TemplateCategoryExamples, Name: "无刷电机六步无感反电动势（2212 / F103）", Badge: "无刷六步无感", Chip: "STM32F103C8T6",
			Description: "2212 KV1000 无霍尔六步换相，三相端电压分压 ADC 过零检测，预定位→强拖→闭环自动启动，PA3 电位器调速。",
			Build:       presetJSONBuilder("bldc-sixstep-sensorless-2212")},
		ProjectTemplate{ID: "bldc-sine-vf-2212", Category: TemplateCategoryExamples, Name: "无刷电机正弦波 V/F 驱动（2212 / F103）", Badge: "无刷正弦波", Chip: "STM32F103C8T6",
			Description: "三相正弦波 + SVPWM 零序注入 V/F 开环驱动 2212，20Hz/35% 调制，启动前 d 轴吸合对齐，运行更平滑。",
			Build:       presetJSONBuilder("bldc-sine-vf-2212")},
		ProjectTemplate{ID: "bldc-foc-encoder-speed-f407", Category: TemplateCategoryExamples, Name: "无刷电机 FOC 速度环（编码器 / F407）", Badge: "FOC 速度环", Chip: "STM32F407VGT6",
			Description: "STM32F407VGT6 FOC 矢量控制速度环：AB 编码器 TIM3 + 双电阻电流采样 ADC1_CH0/CH1，Clarke/Park/SVPWM，目标 1000 RPM。",
			Build:       presetJSONBuilder("bldc-foc-encoder-speed-f407")},
		ProjectTemplate{ID: "bldc-foc-encoder-position-f407", Category: TemplateCategoryExamples, Name: "无刷电机 FOC 位置闭环（编码器 / F407）", Badge: "FOC 位置环", Chip: "STM32F407VGT6",
			Description: "STM32F407VGT6 FOC 位置闭环：位置环→速度环→电流环串级 PI + 编码器/电流采样，目标 90.0° 电角度，适合关节/云台入门。",
			Build:       presetJSONBuilder("bldc-foc-encoder-position-f407")},
		ProjectTemplate{ID: "bldc-foc-sensorless-hfi-f407", Category: TemplateCategoryExamples, Name: "无刷电机 FOC 无感 HFI + 观测器（F407）", Badge: "FOC 无感全速", Chip: "STM32F407VGT6",
			Description: "STM32F407VGT6 FOC 无感全速域：HFI 高频注入零低速启动 + 反电动势磁链观测器/PLL 中高速切换，双电阻电流采样，目标 600 RPM。",
			Build:       presetJSONBuilder("bldc-foc-sensorless-hfi-f407")},
		ProjectTemplate{ID: "bldc-esc-throttle-2212", Category: TemplateCategoryExamples, Name: "无刷电机航模电调 PWM 油门（F103）", Badge: "航模电调 PWM", Chip: "STM32F103C8T6",
			Description: "不接三相桥，直接用 TIM4_CH1（PB6）输出 50Hz、1000~2000µs 标准航模电调油门信号，PA0 电位器调速。",
			Build:       presetJSONBuilder("bldc-esc-throttle-2212")},
	)
}
