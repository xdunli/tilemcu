package app

import (
	"fmt"
	"strconv"
	"strings"
)

// buildFuzzyControlBlockDefs returns the fuzzy-PID and actuator control blocks
// that let a user close a feedback loop without dropping down to native C.
func buildFuzzyControlBlockDefs() []*BlockDef {
	var defs []*BlockDef
	inputs, outputs := inOut()
	defs = append(defs,
		&BlockDef{
			Type:        "fuzzy_pid.step",
			Name:        "模糊 PID 步进计算（自适应增益）",
			Category:    CatSignal,
			Description: "每调用一次完成一次闭环控制：根据误差 e 与误差变化率 ec 用模糊规则在线调整 Kp/Ki/Kd，输出 0~100（可改为任意范围）的控制量。可驱动散热风扇、加热风扇、雾化加湿器、水泵等 PWM 执行器，也可接继电器回差块或步进电机块。",
			Inputs:      inputs,
			Outputs:     outputs,
			Params: []ParamDef{
				{Key: "output_var", Label: "PID 输出变量", Kind: "variable", Default: "pid_out", Help: "控制量保存到该变量，后续可接“PWM 动态输出”“继电器回差控制”等积木。"},
				{Key: "setpoint", Label: "目标值（设定值）", Kind: "text", Default: "25", Help: "可填数值或变量/表达式，如 25、temp_target。"},
				{Key: "feedback", Label: "反馈值（传感器读数）", Kind: "text", Default: "temp_c", Help: "接传感器读出的变量，如 temp_c、humidity。"},
				{Key: "direction", Label: "作用方向", Kind: "select", Default: "反作用（散热/降温：反馈高→输出增大）", Options: []string{"正作用（加热/加湿/水泵：反馈低→输出增大）", "反作用（散热/降温：反馈高→输出增大）"}},
				{Key: "kp", Label: "基础 Kp", Kind: "text", Default: "2.0"},
				{Key: "ki", Label: "基础 Ki", Kind: "text", Default: "0.15"},
				{Key: "kd", Label: "基础 Kd", Kind: "text", Default: "0.2"},
				{Key: "out_min", Label: "输出下限", Kind: "text", Default: "0"},
				{Key: "out_max", Label: "输出上限", Kind: "text", Default: "100"},
				{Key: "integral_limit", Label: "积分限幅", Kind: "text", Default: "100"},
				{Key: "deadband", Label: "误差死区", Kind: "text", Default: "0.2"},
				{Key: "e_range", Label: "误差模糊量化范围", Kind: "text", Default: "10", Help: "误差超过该范围按边界论域处理；温度控制可设 10（°C），湿度可设 50（%）。"},
				{Key: "ec_range", Label: "误差变化率范围 (单位/秒)", Kind: "text", Default: "5"},
				{Key: "fuzzy_pct", Label: "模糊增益修正比例 (%)", Kind: "text", Default: "30", Help: "0 表示纯 PID；30 表示模糊规则最多把 Kp/Ki/Kd 上调或下调 30%。"},
				{Key: "sample_ms", Label: "采样周期 (ms，0=按实际调用间隔)", Kind: "text", Default: "100"},
			},
			CodeTemplate: "tile_fuzzy_pid_step(&state, kp, ki, kd, out_min, out_max, integral_limit, reverse, deadband, e_range, ec_range, fuzzy_pct, sample_ms, setpoint, feedback)",
			MatchRules:   []string{"fuzzy pid control loop"},
		},
		&BlockDef{
			Type:        "pid.step",
			Name:        "标准 PID 步进计算（固定增益）",
			Category:    CatSignal,
			Description: "经典位置式 PID：固定 Kp/Ki/Kd，带积分限幅、误差死区、输出限幅与正/反作用方向，适合恒温、恒湿、液位、转速等闭环控制。输出保存到变量后可接“PWM 动态输出”或“继电器回差控制”。",
			Inputs:      inputs,
			Outputs:     outputs,
			Params: []ParamDef{
				{Key: "output_var", Label: "PID 输出变量", Kind: "variable", Default: "pid_out", Help: "控制量保存到该变量，后续可接 PWM 动态输出等积木。"},
				{Key: "setpoint", Label: "目标值（设定值）", Kind: "text", Default: "25", Help: "可填数值或变量/表达式，如 25、temp_target。"},
				{Key: "feedback", Label: "反馈值（传感器读数）", Kind: "text", Default: "temp_c", Help: "接传感器读出的变量，如 temp_c、humidity。"},
				{Key: "direction", Label: "作用方向", Kind: "select", Default: "反作用（散热/降温：反馈高→输出增大）", Options: []string{"正作用（加热/加湿/水泵：反馈低→输出增大）", "反作用（散热/降温：反馈高→输出增大）"}},
				{Key: "kp", Label: "Kp（比例增益）", Kind: "text", Default: "2.0"},
				{Key: "ki", Label: "Ki（积分增益，0=关闭）", Kind: "text", Default: "0.15"},
				{Key: "kd", Label: "Kd（微分增益，0=关闭）", Kind: "text", Default: "0.2"},
				{Key: "out_min", Label: "输出下限", Kind: "text", Default: "0"},
				{Key: "out_max", Label: "输出上限", Kind: "text", Default: "100"},
				{Key: "integral_limit", Label: "积分限幅（绝对值）", Kind: "text", Default: "100"},
				{Key: "deadband", Label: "误差死区", Kind: "text", Default: "0.2"},
				{Key: "sample_ms", Label: "采样周期 (ms，0=按实际调用间隔)", Kind: "text", Default: "100"},
			},
			CodeTemplate: "tile_pid_step(&state, kp, ki, kd, out_min, out_max, integral_limit, reverse, deadband, sample_ms, setpoint, feedback)",
			MatchRules:   []string{"standard pid control loop"},
		},
		&BlockDef{
			Type:        "pwm.dynamic",
			Name:        "PWM 动态输出（模糊PID/变量调速）",
			Category:    CatSignal,
			Description: "把变量或表达式（如模糊 PID 输出的 0~100）实时写入定时器 PWM 占空比，用于散热风扇、加热风扇、雾化加湿器、水泵等调速。占空比会自动限幅到 0~100%。",
			Inputs:      inputs,
			Outputs:     outputs,
			Params: []ParamDef{
				{Key: "instance", Label: "定时器", Kind: "select", Dynamic: "timer", Default: "TIM3"},
				{Key: "channel", Label: "通道", Kind: "select", Default: "CH1", Options: []string{"CH1", "CH2", "CH3", "CH4"}},
				pinParam("pin", "输出引脚", "PA6"),
				{Key: "frequency", Label: "频率 (Hz)", Kind: "number", Default: "1000"},
				{Key: "duty", Label: "占空比表达式/变量", Kind: "text", Default: "pid_out", Help: "如 pid_out、humidity_pid、50。"},
			},
			CodeTemplate: "tile_pwm_update(instance, channel, pin, frequency, clamp(duty, 0, 100))",
			MatchRules:   []string{"tile_pwm_update with variable duty"},
		},
		&BlockDef{
			Type:        "relay.hysteresis",
			Name:        "继电器回差控制（模糊PID/阈值）",
			Category:    CatSignal,
			Description: "根据控制量或模糊 PID 输出控制继电器/加热器/水泵开关：高于开启阈值吸合，低于关闭阈值断开，带回差、最小动作间隔和低电平有效选择，避免继电器频繁抖动。",
			Inputs:      inputs,
			Outputs:     outputs,
			Params: []ParamDef{
				pinParam("pin", "继电器控制引脚", "PB0"),
				{Key: "input", Label: "控制量表达式/变量", Kind: "text", Default: "pid_out"},
				{Key: "on_threshold", Label: "开启阈值（≥）", Kind: "text", Default: "70"},
				{Key: "off_threshold", Label: "关闭阈值（≤）", Kind: "text", Default: "30"},
				{Key: "active_high", Label: "有效电平", Kind: "select", Default: "高电平有效", Options: []string{"高电平有效", "低电平有效"}},
				{Key: "min_interval_ms", Label: "最小切换间隔 (ms)", Kind: "number", Default: "2000"},
			},
			CodeTemplate: "hysteresis relay control with min interval",
			MatchRules:   []string{"relay on/off hysteresis"},
		},
		&BlockDef{
			Type:        "stepper.move",
			Name:        "步进电机运动（ULN2003 / STEP-DIR）",
			Category:    CatPeripheral,
			Description: "驱动步进电机转动指定步数：支持 ULN2003 四相五线（28BYJ-48，IN1~IN4 八拍）和 A4988/TMC2208/DRV8825 等 STEP/DIR 驱动器。可与模糊 PID 输出组合，例如把 PID 输出换算成阀门/风门步数。",
			Inputs:      inputs,
			Outputs:     outputs,
			Params: []ParamDef{
				{Key: "driver", Label: "驱动器类型", Kind: "select", Default: "ULN2003 四相步进（IN1~IN4）", Options: []string{"ULN2003 四相步进（IN1~IN4）", "STEP/DIR 驱动（A4988/TMC2208/DRV8825）"}},
				pinParam("in1", "IN1（ULN2003）", "PB6"),
				pinParam("in2", "IN2（ULN2003）", "PB7"),
				pinParam("in3", "IN3（ULN2003）", "PB8"),
				pinParam("in4", "IN4（ULN2003）", "PB9"),
				pinParam("step_pin", "STEP 引脚（STEP/DIR）", "PA0"),
				pinParam("dir_pin", "DIR 引脚（STEP/DIR）", "PA1"),
				{Key: "steps", Label: "步数（表达式/变量）", Kind: "text", Default: "2048", Help: "28BYJ-48 八拍一圈约 4096 步；A4988 默认 200 步/圈（细分后按实际设置）。"},
				{Key: "direction", Label: "方向", Kind: "select", Default: "正转", Options: []string{"正转", "反转"}},
				{Key: "step_delay_us", Label: "每步延时 (us)", Kind: "number", Default: "1000"},
			},
			CodeTemplate: "tile_stepper_uln_move / tile_stepper_stepdir_move",
			MatchRules:   []string{"stepper motor move"},
		},
	)
	return defs
}

func fuzzyPIDOutputVar(b *Block) string {
	v := strings.TrimSpace(b.Params["output_var"])
	if v == "" {
		v = "pid_out"
	}
	return v
}

func cFloatValue(s string, def float64) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
	if s == "" {
		s = strconv.FormatFloat(def, 'f', -1, 64)
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		if !strings.ContainsAny(s, ".eE") {
			return s + ".0f"
		}
		return s + "f"
	}
	return "(float)(" + cExpr(s) + ")"
}

// tileControlRuntimeHeader provides header-only, no-global-state helpers used
// by fuzzy PID, stepper and relay control blocks. Being static inline in
// blocks.h makes them visible to both main.c and blocks.c (routines) and works
// with every target backend because it only depends on the HAL interface.
func tileControlRuntimeHeader() string {
	return lazyChunkString(lazyAssetKindCodegenTemplates, "tileControlRuntimeHeaderSource")
}

func (g *genCtx) emitFuzzyControlBlock(b *Block, pad string) string {
	switch b.Type {
	case "fuzzy_pid.step":
		outVar := g.addVar(fuzzyPIDOutputVar(b))
		reverse := 0
		if strings.HasPrefix(b.Params["direction"], "反作用") {
			reverse = 1
		}
		state := "fpid_state_" + sanitizeCIdent(b.ID)
		return fmt.Sprintf("%s{\n%s    static tile_fuzzy_pid_state_t %s;\n%s    float fpid_out_%s = tile_fuzzy_pid_step(&%s, %s, %s, %s, %s, %s, %s, %d, %s, %s, %s, %s, %dU, (float)(%s), (float)(%s));\n%s    %s = (int)(fpid_out_%s + (fpid_out_%s >= 0.0f ? 0.5f : -0.5f));\n%s}\n",
			pad,
			pad, state,
			pad, sanitizeCIdent(b.ID),
			state,
			cFloatValue(b.Params["kp"], 2.0),
			cFloatValue(b.Params["ki"], 0.15),
			cFloatValue(b.Params["kd"], 0.2),
			cFloatValue(b.Params["out_min"], 0),
			cFloatValue(b.Params["out_max"], 100),
			cFloatValue(b.Params["integral_limit"], 100),
			reverse,
			cFloatValue(b.Params["deadband"], 0.2),
			cFloatValue(b.Params["e_range"], 10),
			cFloatValue(b.Params["ec_range"], 5),
			cFloatValue(b.Params["fuzzy_pct"], 30),
			cIntValue(b.Params["sample_ms"], 100),
			cExpr(b.Params["setpoint"]),
			cExpr(b.Params["feedback"]),
			pad, outVar,
			sanitizeCIdent(b.ID), sanitizeCIdent(b.ID),
			pad)
	case "pid.step":
		outVar := g.addVar(fuzzyPIDOutputVar(b))
		reverse := 0
		if strings.HasPrefix(b.Params["direction"], "反作用") {
			reverse = 1
		}
		state := "pid_state_" + sanitizeCIdent(b.ID)
		return fmt.Sprintf("%s{\n%s    static tile_pid_state_t %s;\n%s    float pid_out_%s = tile_pid_step(&%s, %s, %s, %s, %s, %s, %s, %d, %s, %dU, (float)(%s), (float)(%s));\n%s    %s = (int)(pid_out_%s + (pid_out_%s >= 0.0f ? 0.5f : -0.5f));\n%s}\n",
			pad,
			pad, state,
			pad, sanitizeCIdent(b.ID),
			state,
			cFloatValue(b.Params["kp"], 2.0),
			cFloatValue(b.Params["ki"], 0.15),
			cFloatValue(b.Params["kd"], 0.2),
			cFloatValue(b.Params["out_min"], 0),
			cFloatValue(b.Params["out_max"], 100),
			cFloatValue(b.Params["integral_limit"], 100),
			reverse,
			cFloatValue(b.Params["deadband"], 0.2),
			cIntValue(b.Params["sample_ms"], 100),
			cExpr(b.Params["setpoint"]),
			cExpr(b.Params["feedback"]),
			pad, outVar,
			sanitizeCIdent(b.ID), sanitizeCIdent(b.ID),
			pad)
	case "pwm.dynamic":
		id := sanitizeCIdent(b.ID)
		return fmt.Sprintf("%s{\n%s    int pwm_duty_%s = (int)(%s);\n%s    if (pwm_duty_%s < 0) pwm_duty_%s = 0;\n%s    if (pwm_duty_%s > 100) pwm_duty_%s = 100;\n%s    tile_pwm_update(%s, %s, %s, %d, pwm_duty_%s);\n%s}\n",
			pad,
			pad, id, cExpr(b.Params["duty"]),
			pad, id, id,
			pad, id, id,
			pad, cStringLit(b.Params["instance"]), cStringLit(b.Params["channel"]), cStringLit(b.Params["pin"]), cIntValue(b.Params["frequency"], 1000), id,
			pad)
	case "relay.hysteresis":
		id := sanitizeCIdent(b.ID)
		onLevel := 1
		if strings.HasPrefix(b.Params["active_high"], "低电平") {
			onLevel = 0
		}
		offLevel := 1 - onLevel
		pinLit := cStringLit(b.Params["pin"])
		minMs := cIntValue(b.Params["min_interval_ms"], 2000)
		onTh := cFloatValue(b.Params["on_threshold"], 70)
		offTh := cFloatValue(b.Params["off_threshold"], 30)
		inExpr := cExpr(b.Params["input"])
		var sb strings.Builder
		fmt.Fprintf(&sb, "%s{\n", pad)
		fmt.Fprintf(&sb, "%s    static int relay_state_%s = 0;\n", pad, id)
		fmt.Fprintf(&sb, "%s    static int relay_init_%s = 0;\n", pad, id)
		fmt.Fprintf(&sb, "%s    static unsigned relay_last_%s = 0;\n", pad, id)
		fmt.Fprintf(&sb, "%s    unsigned relay_now_%s = tile_millis();\n", pad, id)
		fmt.Fprintf(&sb, "%s    float relay_in_%s = (float)(%s);\n", pad, id, inExpr)
		fmt.Fprintf(&sb, "%s    if (!relay_init_%s) { tile_gpio_write(%s, %d); tile_gpio_init(%s, TILE_GPIO_OUT_PP); tile_gpio_write(%s, %d); relay_init_%s = 1; relay_last_%s = relay_now_%s; }\n",
			pad, id, pinLit, offLevel, pinLit, pinLit, offLevel, id, id, id)
		fmt.Fprintf(&sb, "%s    if (!relay_state_%s && relay_in_%s >= (float)(%s)) {\n", pad, id, id, onTh)
		fmt.Fprintf(&sb, "%s        if ((unsigned)(relay_now_%s - relay_last_%s) >= %dU) { relay_state_%s = 1; relay_last_%s = relay_now_%s; tile_gpio_write(%s, %d); }\n",
			pad, id, id, minMs, id, id, id, pinLit, onLevel)
		fmt.Fprintf(&sb, "%s    } else if (relay_state_%s && relay_in_%s <= (float)(%s)) {\n", pad, id, id, offTh)
		fmt.Fprintf(&sb, "%s        if ((unsigned)(relay_now_%s - relay_last_%s) >= %dU) { relay_state_%s = 0; relay_last_%s = relay_now_%s; tile_gpio_write(%s, %d); }\n",
			pad, id, id, minMs, id, id, id, pinLit, offLevel)
		fmt.Fprintf(&sb, "%s    }\n", pad)
		fmt.Fprintf(&sb, "%s}\n", pad)
		return sb.String()
	case "stepper.move":
		id := sanitizeCIdent(b.ID)
		dir := 1
		if strings.TrimSpace(b.Params["direction"]) == "反转" {
			dir = -1
		}
		steps := cExpr(b.Params["steps"])
		delay := cIntValue(b.Params["step_delay_us"], 1000)
		if delay < 1 {
			delay = 1
		}
		if strings.HasPrefix(b.Params["driver"], "STEP/DIR") {
			return fmt.Sprintf("%s{\n%s    static tile_stepper_state_t stepper_st_%s;\n%s    (void)stepper_st_%s;\n%s    tile_stepper_stepdir_move(%s, %s, (int)(%s), %d, %dU);\n%s}\n",
				pad, pad, id, pad, id, pad,
				cStringLit(b.Params["step_pin"]), cStringLit(b.Params["dir_pin"]), steps, dir, delay, pad)
		}
		return fmt.Sprintf("%s{\n%s    static tile_stepper_state_t stepper_st_%s;\n%s    tile_stepper_uln_move(%s, %s, %s, %s, (int)(%s), %d, %dU, &stepper_st_%s);\n%s}\n",
			pad, pad, id, pad,
			cStringLit(b.Params["in1"]), cStringLit(b.Params["in2"]), cStringLit(b.Params["in3"]), cStringLit(b.Params["in4"]),
			steps, dir, delay, id, pad)
	}
	return ""
}
