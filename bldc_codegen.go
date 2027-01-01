//go:build !js || codegen_worker || ai_worker

package main

import (
	"fmt"
	"strings"
)

func bldcParamOr(b *Block, key, def string) string {
	if b == nil {
		return def
	}
	v := strings.TrimSpace(b.Params[key])
	if v == "" {
		return def
	}
	return v
}

func bldcIntExpr(b *Block, key, def string) string {
	v := strings.TrimSpace("")
	if b != nil {
		v = strings.TrimSpace(b.Params[key])
	}
	if v == "" {
		v = def
	}
	return "(int)(" + cExpr(v) + ")"
}

func bldcDirectionCode(s string) int {
	if strings.Contains(strings.TrimSpace(s), "反") {
		return 1
	}
	return 0
}

func (g *genCtx) collectBLDCBlock(b *Block) {
	switch b.Type {
	case "bldc.hall_read":
		g.addVar(bldcParamOr(b, "variable", "bldc_hall"))
	case "bldc.encoder_read":
		g.addVar(bldcParamOr(b, "angle_var", "encoder_angle"))
		g.addVar(bldcParamOr(b, "speed_var", "encoder_rpm"))
	case "bldc.sixstep_hall":
		g.addVar(bldcParamOr(b, "hall_var", "bldc_hall"))
		g.addVar(bldcParamOr(b, "rpm_var", "bldc_rpm"))
	case "bldc.sixstep_sensorless":
		g.addVar(bldcParamOr(b, "rpm_var", "bldc_rpm"))
		g.addVar(bldcParamOr(b, "state_var", "bldc_state"))
	case "bldc.sixstep_openloop":
		g.addVar(bldcParamOr(b, "state_var", "bldc_step"))
	case "bldc.foc_run":
		g.addVar(bldcParamOr(b, "speed_var", "motor_rpm"))
		g.addVar(bldcParamOr(b, "iq_var", "motor_iq_ma"))
		g.addVar(bldcParamOr(b, "angle_var", "motor_angle"))
	case "bldc.hfi_step":
		g.addVar(bldcParamOr(b, "angle_var", "hfi_angle"))
	}
}

// emitBLDCControlBlock generates calls into the tile_bldc runtime
// (Core/Src/tile_bldc.c). The runtime owns all motor state so init, control
// loop and fault blocks can live in different generated functions.
func (g *genCtx) emitBLDCControlBlock(b *Block, pad string) string {
	id := sanitizeCIdent(b.ID)
	switch b.Type {
	case "bldc.init":
		return fmt.Sprintf("%s{\n%s    static const tile_bldc_cfg_t bldc_cfg_%s = {\n%s        %s, %s, %s, %s, %s, %s, %s,\n%s        %d, %d, %d, %d, %d\n%s    };\n%s    tile_bldc_init(0, &bldc_cfg_%s);\n%s}\n",
			pad, pad, id,
			pad, cStringLit(bldcParamOr(b, "timer", "TIM1")),
			cStringLit(bldcParamOr(b, "uh", "PA8")), cStringLit(bldcParamOr(b, "ul", "PB13")),
			cStringLit(bldcParamOr(b, "vh", "PA9")), cStringLit(bldcParamOr(b, "vl", "PB14")),
			cStringLit(bldcParamOr(b, "wh", "PA10")), cStringLit(bldcParamOr(b, "wl", "PB15")),
			pad, cIntValue(b.Params["pwm_hz"], 20000), cIntValue(b.Params["deadtime_ns"], 800),
			cIntValue(b.Params["pole_pairs"], 7), cIntValue(b.Params["max_duty"], 95), cIntValue(b.Params["kv"], 1000),
			pad, pad, id, pad)
	case "bldc.hall_read":
		out := g.addVar(bldcParamOr(b, "variable", "bldc_hall"))
		return fmt.Sprintf("%s%s = tile_bldc_hall_read(%s, %s, %s);\n", pad, out,
			cStringLit(bldcParamOr(b, "hall_u", "PB0")), cStringLit(bldcParamOr(b, "hall_v", "PB1")), cStringLit(bldcParamOr(b, "hall_w", "PB5")))
	case "bldc.encoder_init":
		return fmt.Sprintf("%stile_bldc_encoder_init(%s, %s, %s);\n", pad,
			cStringLit(bldcParamOr(b, "timer", "TIM3")), cStringLit(bldcParamOr(b, "a_pin", "PA6")), cStringLit(bldcParamOr(b, "b_pin", "PA7")))
	case "bldc.encoder_read":
		angVar := g.addVar(bldcParamOr(b, "angle_var", "encoder_angle"))
		rpmVar := g.addVar(bldcParamOr(b, "speed_var", "encoder_rpm"))
		return fmt.Sprintf("%s{\n%s    int bldc_ang_%s = 0;\n%s    int bldc_rpm_%s = 0;\n%s    tile_bldc_encoder_update(0, %s, %d, %d, &bldc_ang_%s, &bldc_rpm_%s);\n%s    %s = bldc_ang_%s;\n%s    %s = bldc_rpm_%s;\n%s}\n",
			pad, pad, id, pad, id, pad,
			cStringLit(bldcParamOr(b, "timer", "TIM3")), cIntValue(b.Params["ppr"], 1024), cIntValue(b.Params["pole_pairs"], 7),
			id, id, pad, angVar, id, pad, rpmVar, id, pad)
	case "bldc.sixstep_hall":
		hallVar := g.addVar(bldcParamOr(b, "hall_var", "bldc_hall"))
		rpmVar := g.addVar(bldcParamOr(b, "rpm_var", "bldc_rpm"))
		thr := bldcIntExpr(b, "throttle", "40")
		return fmt.Sprintf("%s{\n%s    int bldc_hall_%s = 0;\n%s    int bldc_rpm_%s = 0;\n%s    tile_bldc_sixstep_hall(0, %s, %s, %s, %s, %d, &bldc_hall_%s, &bldc_rpm_%s);\n%s    %s = bldc_hall_%s;\n%s    %s = bldc_rpm_%s;\n%s}\n",
			pad, pad, id, pad, id, pad,
			cStringLit(bldcParamOr(b, "hall_u", "PB0")), cStringLit(bldcParamOr(b, "hall_v", "PB1")), cStringLit(bldcParamOr(b, "hall_w", "PB5")),
			thr, bldcDirectionCode(b.Params["direction"]), id, id,
			pad, hallVar, id, pad, rpmVar, id, pad)
	case "bldc.sixstep_sensorless":
		rpmVar := g.addVar(bldcParamOr(b, "rpm_var", "bldc_rpm"))
		stateVar := g.addVar(bldcParamOr(b, "state_var", "bldc_state"))
		return fmt.Sprintf("%s{\n%s    int bldc_rpm_%s = 0;\n%s    int bldc_state_%s = 0;\n%s    tile_bldc_sixstep_sensorless(0, %s, %d, %d, %d, %s, %d, %d, &bldc_rpm_%s, &bldc_state_%s);\n%s    %s = bldc_rpm_%s;\n%s    %s = bldc_state_%s;\n%s}\n",
			pad, pad, id, pad, id, pad,
			cStringLit(bldcParamOr(b, "adc", "ADC1")), cIntValue(b.Params["adc_u"], 0), cIntValue(b.Params["adc_v"], 1), cIntValue(b.Params["adc_w"], 2),
			bldcIntExpr(b, "throttle", "50"), bldcDirectionCode(b.Params["direction"]), cIntValue(b.Params["startup_throttle"], 25),
			id, id, pad, rpmVar, id, pad, stateVar, id, pad)
	case "bldc.sixstep_openloop":
		stateVar := g.addVar(bldcParamOr(b, "state_var", "bldc_step"))
		return fmt.Sprintf("%s{\n%s    int bldc_step_%s = 0;\n%s    tile_bldc_sixstep_openloop(0, %s, %d, %d, &bldc_step_%s);\n%s    %s = bldc_step_%s;\n%s}\n",
			pad, pad, id, pad, bldcIntExpr(b, "throttle", "30"), cIntValue(b.Params["step_hz"], 20), bldcDirectionCode(b.Params["direction"]), id,
			pad, stateVar, id, pad)
	case "bldc.sine_run":
		return fmt.Sprintf("%stile_bldc_sine_step(0, %s, %s, %d);\n", pad,
			cFloatValue(b.Params["electrical_hz"], 20), cFloatValue(b.Params["amplitude"], 40), bldcDirectionCode(b.Params["direction"]))
	case "bldc.esc_throttle":
		return fmt.Sprintf("%stile_bldc_esc_write(%s, %s, %s, %d, %s);\n", pad,
			cStringLit(bldcParamOr(b, "timer", "TIM4")), cStringLit(bldcParamOr(b, "channel", "CH1")), cStringLit(bldcParamOr(b, "pin", "PB6")),
			cIntValue(b.Params["frequency"], 50), bldcIntExpr(b, "throttle", "10"))
	case "bldc.align":
		return fmt.Sprintf("%stile_bldc_align(0, %s, %d);\n", pad, bldcIntExpr(b, "throttle", "30"), cIntValue(b.Params["hold_ms"], 300))
	case "bldc.stop":
		brake := 0
		if strings.Contains(b.Params["brake"], "制动") {
			brake = 1
		}
		return fmt.Sprintf("%stile_bldc_stop(0, %d);\n", pad, brake)
	case "bldc.foc_config":
		fw := 0
		if strings.Contains(b.Params["field_weakening"], "开启") {
			fw = 1
		}
		return fmt.Sprintf("%stile_bldc_foc_config(0, %s, %d, %d, %d, (float)(%s), (float)(%s), (float)(%s), (float)(%s), (float)(%s), (float)(%s), %d);\n", pad,
			cStringLit(bldcParamOr(b, "adc", "ADC1")), cIntValue(b.Params["ia_ch"], 0), cIntValue(b.Params["ib_ch"], 1), cIntValue(b.Params["ic_ch"], -1),
			cFloatValue(b.Params["current_gain"], 0.01), cFloatValue(b.Params["r_phase"], 0.1), cFloatValue(b.Params["l_phase"], 0.00005),
			cFloatValue(b.Params["current_limit"], 2.0), cFloatValue(b.Params["voltage_limit"], 12.0), cFloatValue(b.Params["id_ref"], 0.0), fw)
	case "bldc.foc_calibrate":
		return fmt.Sprintf("%stile_bldc_foc_calibrate(0, %d);\n", pad, cIntValue(b.Params["samples"], 256))
	case "bldc.foc_pid":
		return fmt.Sprintf("%stile_bldc_foc_pid(0, (float)(%s), (float)(%s), (float)(%s), (float)(%s), (float)(%s), (float)(%s));\n", pad,
			cFloatValue(b.Params["current_kp"], 0.5), cFloatValue(b.Params["current_ki"], 20.0),
			cFloatValue(b.Params["speed_kp"], 0.002), cFloatValue(b.Params["speed_ki"], 0.05),
			cFloatValue(b.Params["position_kp"], 2.0), cFloatValue(b.Params["position_ki"], 0.0))
	case "bldc.foc_align":
		return fmt.Sprintf("%stile_bldc_foc_align(0, (float)(%s), %d);\n", pad,
			cFloatValue(b.Params["align_voltage"], 1.5), cIntValue(b.Params["hold_ms"], 400))
	case "bldc.foc_sensorless_tune":
		return fmt.Sprintf("%stile_bldc_foc_sensorless_tune(0, (float)(%s), (float)(%s), (float)(%s), %d, (float)(%s), %d);\n", pad,
			cFloatValue(b.Params["observer_gain"], 1000), cFloatValue(b.Params["pll_kp"], 500), cFloatValue(b.Params["pll_ki"], 5000),
			cIntValue(b.Params["hfi_hz"], 1000), cFloatValue(b.Params["hfi_voltage"], 1.0), cIntValue(b.Params["switch_rpm"], 300))
	case "bldc.hfi_step":
		angVar := g.addVar(bldcParamOr(b, "angle_var", "hfi_angle"))
		return fmt.Sprintf("%s{\n%s    int bldc_hfi_ang_%s = 0;\n%s    tile_bldc_hfi_step(0, %d, (float)(%s), &bldc_hfi_ang_%s);\n%s    %s = bldc_hfi_ang_%s;\n%s}\n",
			pad, pad, id, pad, cIntValue(b.Params["hfi_hz"], 1000), cFloatValue(b.Params["hfi_voltage"], 1.0), id, pad, angVar, id, pad)
	case "bldc.foc_run":
		rpmVar := g.addVar(bldcParamOr(b, "speed_var", "motor_rpm"))
		iqVar := g.addVar(bldcParamOr(b, "iq_var", "motor_iq_ma"))
		angVar := g.addVar(bldcParamOr(b, "angle_var", "motor_angle"))
		mode := 0
		switch {
		case strings.Contains(b.Params["mode"], "位置环"):
			mode = 1
		case strings.Contains(b.Params["mode"], "转矩"):
			mode = 2
		}
		sensor := 2
		switch {
		case strings.Contains(b.Params["sensor"], "编码器"):
			sensor = 0
		case strings.Contains(b.Params["sensor"], "霍尔"):
			sensor = 1
		case strings.Contains(b.Params["sensor"], "HFI"):
			sensor = 3
		case strings.Contains(b.Params["sensor"], "观测器"):
			sensor = 2
		}
		target := strings.TrimSpace(b.Params["target"])
		if target == "" {
			target = "1000"
		}
		return fmt.Sprintf("%s{\n%s    int bldc_rpm_%s = 0;\n%s    int bldc_iq_%s = 0;\n%s    int bldc_ang_%s = 0;\n%s    tile_bldc_foc_step(0, %d, %d, (float)(%s), &bldc_rpm_%s, &bldc_iq_%s, &bldc_ang_%s);\n%s    %s = bldc_rpm_%s;\n%s    %s = bldc_iq_%s;\n%s    %s = bldc_ang_%s;\n%s}\n",
			pad, pad, id, pad, id, pad, id, pad,
			mode, sensor, cExpr(target), id, id, id,
			pad, rpmVar, id, pad, iqVar, id, pad, angVar, id, pad)
	}
	return ""
}
