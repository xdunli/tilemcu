//go:build !js || codegen_worker || ai_worker

package main

// bldcHeaderSource and bldcRuntimeSource are synced into
// assets/lazy/codegen_templates.json by TestSyncCodegenRuntimeSources and
// emitted as Core/Inc/tile_bldc.h + Core/Src/tile_bldc.c whenever a project
// uses any bldc.* block.
const bldcHeaderSource = `#ifndef TILE_BLDC_H
#define TILE_BLDC_H

#include <stdint.h>

/* 无刷电机初始化配置（由 bldc.init 积木生成） */
typedef struct {
    const char *timer;
    const char *uh;
    const char *ul;
    const char *vh;
    const char *vl;
    const char *wh;
    const char *wl;
    int pwm_hz;
    int deadtime_ns;
    int pole_pairs;
    int max_duty;   /* 0..100 (%) */
    int kv;         /* 每伏空载转速，用于估算磁链 */
} tile_bldc_cfg_t;

/* 初始化与停止 */
int  tile_bldc_init(int id, const tile_bldc_cfg_t *cfg);
void tile_bldc_stop(int id, int brake);
int  tile_bldc_align(int id, int throttle_pct, int hold_ms);

/* 霍尔 / 编码器 */
int  tile_bldc_hall_read(const char *hu, const char *hv, const char *hw);
int  tile_bldc_encoder_init(const char *timer, const char *a_pin, const char *b_pin);
void tile_bldc_encoder_update(int id, const char *timer, int ppr, int pole_pairs,
                              int *angle_x10, int *rpm_x10);

/* 航模无刷电调 PWM 油门（1000~2000us） */
void tile_bldc_esc_write(const char *timer, const char *channel, const char *pin,
                         int hz, int throttle_pct);

/* 六步换相（梯形波 / 方波驱动） */
int  tile_bldc_sixstep_hall(int id, const char *hu, const char *hv, const char *hw,
                            int throttle_pct, int dir, int *hall_out, int *rpm_x10);
int  tile_bldc_sixstep_sensorless(int id, const char *adc, int ch_u, int ch_v, int ch_w,
                                  int throttle_pct, int dir, int startup_pct,
                                  int *rpm_x10, int *state_out);
int  tile_bldc_sixstep_openloop(int id, int throttle_pct, int step_hz, int dir, int *state_out);

/* 正弦波驱动（三相 SPWM / SVPWM 零序注入，V/F 开环） */
int  tile_bldc_sine_step(int id, float elec_hz, float amp_pct, int dir);

/* FOC 磁场定向控制（Clarke/Park + SVPWM + 三环 + 观测器/HFI） */
int  tile_bldc_foc_config(int id, const char *adc, int ia_ch, int ib_ch, int ic_ch,
                          float gain_a_per_count, float r_phase, float l_phase,
                          float current_limit_a, float voltage_limit_v, float id_ref_a, int fw_enable);
int  tile_bldc_foc_calibrate(int id, int samples);
int  tile_bldc_foc_pid(int id, float cur_kp, float cur_ki, float spd_kp, float spd_ki,
                       float pos_kp, float pos_ki);
int  tile_bldc_foc_align(int id, float align_voltage, int hold_ms);
int  tile_bldc_foc_sensorless_tune(int id, float obs_gain, float pll_kp, float pll_ki,
                                   int hfi_hz, float hfi_voltage, int switch_rpm);
int  tile_bldc_hfi_step(int id, int hfi_hz, float hfi_voltage, int *angle_x10);
int  tile_bldc_foc_step(int id, int mode, int sensor, float target,
                        int *rpm_x10, int *iq_ma, int *angle_x10);

#endif /* TILE_BLDC_H */
`

const bldcRuntimeSource = `/*
 * tile_bldc.c - 无刷电机（BLDC / PMSM）运行时
 * 覆盖：六步换相（霍尔 / 无感反电动势 / 开环强拖）、正弦波 V/F 驱动、
 * 航模电调 PWM 油门、AB 编码器接口、FOC（Clarke/Park、SVPWM、电流/速度/位置
 * 三环 PI、反电动势磁链观测器 + PLL、HFI 高频注入低速启动）。
 * 仅依赖 tile_hal.h 的 GPIO / ADC / PWM / 毫秒时基接口；三相互补 PWM、
 * 硬件编码器与微秒级时基在 STM32 后端（bsp_stm32.c）实现，其余平台退化为
 * 通用 GPIO/PWM 软件实现以便编译与仿真。
 */
#include "tile_hal.h"
#include "tile_bldc.h"
#include <string.h>

#if defined(BSP_FAMILY_F1) || defined(BSP_FAMILY_F4)
extern void tile_bldc_hal_bridge_init(const char *timer,
                                      const char *uh, const char *ul,
                                      const char *vh, const char *vl,
                                      const char *wh, const char *wl,
                                      int pwm_hz, int deadtime_ns);
extern void tile_bldc_hal_bridge_set(const char *timer, int du, int dv, int dw, int mask);
extern void tile_bldc_hal_bridge_stop(const char *timer, int brake);
extern void tile_bldc_hal_esc_write(const char *timer, const char *channel, const char *pin,
                                    int hz, int pulse_us);
extern int  tile_bldc_hal_encoder_init(const char *timer, const char *a_pin, const char *b_pin);
extern int  tile_bldc_hal_encoder_read(const char *timer);
extern uint32_t tile_bldc_hal_micros(void);
#else
static char g_sim_timer[8];
static char g_sim_uh[8], g_sim_vh[8], g_sim_wh[8];
static int  g_sim_hz = 20000;

static void tile_bldc_hal_bridge_init(const char *timer,
                                      const char *uh, const char *ul,
                                      const char *vh, const char *vl,
                                      const char *wh, const char *wl,
                                      int pwm_hz, int deadtime_ns)
{
    (void)ul; (void)vl; (void)wl; (void)deadtime_ns;
    memset(g_sim_timer, 0, sizeof(g_sim_timer));
    memset(g_sim_uh, 0, sizeof(g_sim_uh));
    memset(g_sim_vh, 0, sizeof(g_sim_vh));
    memset(g_sim_wh, 0, sizeof(g_sim_wh));
    if (timer) strncpy(g_sim_timer, timer, sizeof(g_sim_timer) - 1);
    if (uh) strncpy(g_sim_uh, uh, sizeof(g_sim_uh) - 1);
    if (vh) strncpy(g_sim_vh, vh, sizeof(g_sim_vh) - 1);
    if (wh) strncpy(g_sim_wh, wh, sizeof(g_sim_wh) - 1);
    g_sim_hz = pwm_hz > 0 ? pwm_hz : 20000;
    tile_gpio_init(uh ? uh : "PA8", TILE_GPIO_OUT_PP);
    tile_gpio_init(ul ? ul : "PB13", TILE_GPIO_OUT_PP);
    tile_gpio_init(vh ? vh : "PA9", TILE_GPIO_OUT_PP);
    tile_gpio_init(vl ? vl : "PB14", TILE_GPIO_OUT_PP);
    tile_gpio_init(wh ? wh : "PA10", TILE_GPIO_OUT_PP);
    tile_gpio_init(wl ? wl : "PB15", TILE_GPIO_OUT_PP);
    tile_gpio_write(uh ? uh : "PA8", 0);
    tile_gpio_write(ul ? ul : "PB13", 0);
    tile_gpio_write(vh ? vh : "PA9", 0);
    tile_gpio_write(vl ? vl : "PB14", 0);
    tile_gpio_write(wh ? wh : "PA10", 0);
    tile_gpio_write(wl ? wl : "PB15", 0);
}

static void tile_bldc_hal_bridge_set(const char *timer, int du, int dv, int dw, int mask)
{
    int hz = g_sim_hz > 0 ? g_sim_hz : 20000;
    (void)timer;
    tile_pwm_output(g_sim_timer[0] ? g_sim_timer : "TIM1", "CH1", g_sim_uh[0] ? g_sim_uh : "PA8", hz, (mask & 1) ? du / 10 : 0);
    tile_pwm_output(g_sim_timer[0] ? g_sim_timer : "TIM1", "CH2", g_sim_vh[0] ? g_sim_vh : "PA9", hz, (mask & 2) ? dv / 10 : 0);
    tile_pwm_output(g_sim_timer[0] ? g_sim_timer : "TIM1", "CH3", g_sim_wh[0] ? g_sim_wh : "PA10", hz, (mask & 4) ? dw / 10 : 0);
}

static void tile_bldc_hal_bridge_stop(const char *timer, int brake)
{
    (void)timer;
    if (brake) {
        tile_bldc_hal_bridge_set(timer, 0, 0, 0, 7);
        tile_gpio_write(g_sim_uh[0] ? g_sim_uh : "PA8", 0);
        tile_gpio_write(g_sim_vh[0] ? g_sim_vh : "PA9", 0);
        tile_gpio_write(g_sim_wh[0] ? g_sim_wh : "PA10", 0);
    } else {
        tile_bldc_hal_bridge_set(timer, 0, 0, 0, 0);
        tile_gpio_write(g_sim_uh[0] ? g_sim_uh : "PA8", 0);
        tile_gpio_write(g_sim_vh[0] ? g_sim_vh : "PA9", 0);
        tile_gpio_write(g_sim_wh[0] ? g_sim_wh : "PA10", 0);
    }
}

static void tile_bldc_hal_esc_write(const char *timer, const char *channel, const char *pin,
                                    int hz, int pulse_us)
{
    int duty_pct;
    if (hz <= 0) hz = 50;
    duty_pct = (pulse_us * hz) / 10000;
    if (duty_pct < 0) duty_pct = 0;
    if (duty_pct > 100) duty_pct = 100;
    tile_pwm_output(timer, channel, pin, hz, duty_pct);
}

static int tile_bldc_hal_encoder_init(const char *timer, const char *a_pin, const char *b_pin)
{
    (void)timer;
    tile_gpio_init(a_pin, TILE_GPIO_IN_PULLUP);
    tile_gpio_init(b_pin, TILE_GPIO_IN_PULLUP);
    return 1;
}

static int tile_bldc_hal_encoder_read(const char *timer)
{
    (void)timer;
    return 0;
}

static uint32_t tile_bldc_hal_micros(void)
{
    return (uint32_t)tile_millis() * 1000u;
}
#endif

#define TILE_BLDC_MAX 2u
#define BLDC_PI 3.14159265358979f
#define BLDC_HALF_PI 1.57079632679490f
#define BLDC_TWO_PI 6.28318530717959f
#define BLDC_SQRT3 1.73205080756888f

typedef struct {
    float kp;
    float ki;
    float integ;
    float out_min;
    float out_max;
} bldc_pi_t;

typedef struct {
    int inited;
    tile_bldc_cfg_t cfg;
    char timer[8];
    int max_duty; /* 0..1000 千分比 */

    /* 霍尔六步 */
    int hall_last;
    uint32_t hall_last_us;
    float step_us_filt;
    int hall_rpm_x10;

    /* 开环六步 */
    int ol_step;
    uint32_t ol_last_us;

    /* 无感六步：0 停止 1 预定位 2 开环强拖 3 反电动势闭环 4 故障 */
    int sl_state;
    int sl_step;
    uint32_t sl_state_us;
    uint32_t sl_comm_us;
    float sl_step_us;
    int sl_zc_seen;
    uint32_t sl_zc_us;
    int sl_lost;
    float sl_last_bemf;

    /* 正弦波 */
    float sine_phase;
    uint32_t sine_last_us;

    /* 编码器 */
    int enc_inited;
    int enc_last_raw;
    int32_t enc_count;
    uint32_t enc_last_us;
    float enc_elec_rad;
    float enc_speed_rpm;
    float enc_zero_rad;

    /* FOC 配置 */
    char adc[8];
    int ia_ch, ib_ch, ic_ch;
    float gain, r_s, l_s, ilim, vlim, id_ref;
    int fw;
    int ia_off, ib_off, ic_off;
    int calibrated;
    float cur_kp, cur_ki, spd_kp, spd_ki, pos_kp, pos_ki;
    bldc_pi_t pi_d, pi_q, pi_spd, pi_pos;

    /* FOC 运行状态 */
    uint32_t foc_last_us;
    float foc_theta;
    float foc_omega;
    float foc_speed_rpm;
    float foc_id, foc_iq;
    float foc_vd, foc_vq;
    float foc_i_alpha_prev, foc_i_beta_prev;
    float v_alpha_cmd, v_beta_cmd;
    float flux_alpha, flux_beta, flux_mag;
    int obs_inited;

    /* 无感观测器 / HFI 参数 */
    float obs_gain;
    float pll_kp, pll_ki, pll_integ;
    int hfi_hz;
    float hfi_voltage;
    int switch_rpm;
    int hfi_inited;
    float hfi_theta;
    float hfi_sign;
    float hfi_iq_acc;
    float hfi_phase_acc;
    float hfi_last_theta;
} tile_bldc_t;

static tile_bldc_t g_bldc[TILE_BLDC_MAX];
static int g_last_hall = 0;

/* ------------------------------------------------------------------------- */
/* 数学与时基小工具（不依赖 math.h / libm，Keil ARMCC5 与软浮点 F103 可用）  */
/* ------------------------------------------------------------------------- */
static float bldc_absf(float v) { return v < 0.0f ? -v : v; }

static float bldc_clampf(float v, float lo, float hi)
{
    if (v < lo) return lo;
    if (v > hi) return hi;
    return v;
}

static float bldc_wrap_pi(float a)
{
    while (a > BLDC_PI) a -= BLDC_TWO_PI;
    while (a < -BLDC_PI) a += BLDC_TWO_PI;
    return a;
}

static float bldc_wrap_2pi(float a)
{
    while (a >= BLDC_TWO_PI) a -= BLDC_TWO_PI;
    while (a < 0.0f) a += BLDC_TWO_PI;
    return a;
}

/* Bhaskara 正弦近似，最大误差约 0.16%，足够 SVPWM / 观测器使用 */
static float bldc_sin(float x)
{
    float sign = 1.0f;
    float p;
    while (x > BLDC_PI) x -= BLDC_TWO_PI;
    while (x < -BLDC_PI) x += BLDC_TWO_PI;
    if (x < 0.0f) {
        x = -x;
        sign = -1.0f;
    }
    p = x * (BLDC_PI - x);
    return sign * (16.0f * p) / (5.0f * BLDC_PI * BLDC_PI - 4.0f * p);
}

static float bldc_cos(float x)
{
    return bldc_sin(x + BLDC_HALF_PI);
}

static float bldc_sqrtf(float x)
{
    float r;
    int i;
    if (x <= 0.0f) return 0.0f;
    r = x > 1.0f ? x : 1.0f;
    for (i = 0; i < 8; ++i) {
        r = 0.5f * (r + x / r);
    }
    return r;
}

static void bldc_pi_reset(bldc_pi_t *p)
{
    p->integ = 0.0f;
}

static void bldc_pi_limits(bldc_pi_t *p, float lo, float hi)
{
    p->out_min = lo;
    p->out_max = hi;
    if (p->integ < lo) p->integ = lo;
    if (p->integ > hi) p->integ = hi;
}

static float bldc_pi_step(bldc_pi_t *p, float err, float dt)
{
    float out;
    if (dt <= 0.0f) dt = 0.001f;
    if (dt > 0.1f) dt = 0.1f;
    p->integ += p->ki * err * dt;
    if (p->integ > p->out_max) p->integ = p->out_max;
    if (p->integ < p->out_min) p->integ = p->out_min;
    out = p->kp * err + p->integ;
    if (out > p->out_max) out = p->out_max;
    if (out < p->out_min) out = p->out_min;
    return out;
}

static tile_bldc_t *bldc_motor(int id)
{
    if (id < 0 || (unsigned)id >= TILE_BLDC_MAX) return 0;
    return &g_bldc[id];
}

/* ------------------------------------------------------------------------- */
/* 三相桥臂输出与 SVPWM                                                       */
/* ------------------------------------------------------------------------- */
static void bldc_bridge_apply(tile_bldc_t *m, int du, int dv, int dw, int mask)
{
    if (!m || !m->inited) return;
    if (du < 0) du = 0;
    if (du > 1000) du = 1000;
    if (dv < 0) dv = 0;
    if (dv > 1000) dv = 1000;
    if (dw < 0) dw = 0;
    if (dw > 1000) dw = 1000;
    tile_bldc_hal_bridge_set(m->timer, du, dv, dw, mask);
}

/* 六步导通序：U+V- -> U+W- -> V+W- -> V+U- -> W+U- -> W+V- */
static const int bldc_seq_hi[6] = {0, 0, 1, 1, 2, 2};
static const int bldc_seq_lo[6] = {1, 2, 2, 0, 0, 1};

static void bldc_apply_two_phase(tile_bldc_t *m, int hi, int lo, int throttle_pct)
{
    int duty;
    int d[3];
    int mask;
    if (hi < 0 || lo < 0 || hi == lo) {
        tile_bldc_hal_bridge_stop(m->timer, 0);
        return;
    }
    if (throttle_pct < 0) throttle_pct = 0;
    if (throttle_pct > 100) throttle_pct = 100;
    duty = throttle_pct * 10;
    if (duty > m->max_duty) duty = m->max_duty;
    d[0] = 0; d[1] = 0; d[2] = 0;
    d[hi] = duty;
    d[lo] = 0; /* 下桥臂互补常开 */
    mask = (1 << hi) | (1 << lo);
    bldc_bridge_apply(m, d[0], d[1], d[2], mask);
}

static void bldc_apply_step(tile_bldc_t *m, int step, int dir, int throttle_pct)
{
    int hi;
    int lo;
    step = ((step % 6) + 6) % 6;
    hi = bldc_seq_hi[step];
    lo = bldc_seq_lo[step];
    if (dir) {
        int t = hi; hi = lo; lo = t;
    }
    bldc_apply_two_phase(m, hi, lo, throttle_pct);
}

/* 输入三相归一化参考 [-1,1]，做 SVPWM 零序注入并写 0..1000 占空比 */
static void bldc_svpwm3(float vu, float vv, float vw, int *du, int *dv, int *dw)
{
    float vmax = vu > vv ? vu : vv;
    float vmin = vu < vv ? vu : vv;
    float vo;
    float a, b, c;
    if (vw > vmax) vmax = vw;
    if (vw < vmin) vmin = vw;
    vo = -0.5f * (vmax + vmin);
    a = 0.5f * (vu + vo + 1.0f);
    b = 0.5f * (vv + vo + 1.0f);
    c = 0.5f * (vw + vo + 1.0f);
    a = bldc_clampf(a, 0.0f, 1.0f);
    b = bldc_clampf(b, 0.0f, 1.0f);
    c = bldc_clampf(c, 0.0f, 1.0f);
    *du = (int)(a * 1000.0f + 0.5f);
    *dv = (int)(b * 1000.0f + 0.5f);
    *dw = (int)(c * 1000.0f + 0.5f);
}

/* ------------------------------------------------------------------------- */
/* 初始化 / 停止 / 预定位                                                     */
/* ------------------------------------------------------------------------- */
int tile_bldc_init(int id, const tile_bldc_cfg_t *cfg)
{
    tile_bldc_t *m = bldc_motor(id);
    if (!m || !cfg) return 0;
    memset(m, 0, sizeof(*m));
    m->cfg = *cfg;
    if (cfg->timer) strncpy(m->timer, cfg->timer, sizeof(m->timer) - 1);
    m->timer[sizeof(m->timer) - 1] = '\0';
    m->max_duty = cfg->max_duty * 10;
    if (m->max_duty < 100) m->max_duty = 100;
    if (m->max_duty > 1000) m->max_duty = 1000;
    if (m->cfg.pole_pairs <= 0) m->cfg.pole_pairs = 1;
    if (m->cfg.pwm_hz < 1000) m->cfg.pwm_hz = 20000;
    if (m->cfg.deadtime_ns < 0) m->cfg.deadtime_ns = 0;
    if (m->cfg.kv <= 0) m->cfg.kv = 1000;

    /* 默认 FOC 三环参数 */
    m->cur_kp = 0.5f; m->cur_ki = 20.0f;
    m->spd_kp = 0.002f; m->spd_ki = 0.05f;
    m->pos_kp = 2.0f; m->pos_ki = 0.0f;
    m->pi_d.kp = m->cur_kp; m->pi_d.ki = m->cur_ki;
    m->pi_q.kp = m->cur_kp; m->pi_q.ki = m->cur_ki;
    m->pi_spd.kp = m->spd_kp; m->pi_spd.ki = m->spd_ki;
    m->pi_pos.kp = m->pos_kp; m->pi_pos.ki = m->pos_ki;
    bldc_pi_limits(&m->pi_d, -12.0f, 12.0f);
    bldc_pi_limits(&m->pi_q, -12.0f, 12.0f);
    bldc_pi_limits(&m->pi_spd, -2.0f, 2.0f);
    bldc_pi_limits(&m->pi_pos, -500.0f, 500.0f);

    /* 默认无感参数 */
    m->obs_gain = 1000.0f;
    m->pll_kp = 500.0f;
    m->pll_ki = 5000.0f;
    m->hfi_hz = 1000;
    m->hfi_voltage = 1.0f;
    m->switch_rpm = 300;

    tile_bldc_hal_bridge_init(m->timer, cfg->uh, cfg->ul, cfg->vh, cfg->vl, cfg->wh, cfg->wl,
                              m->cfg.pwm_hz, m->cfg.deadtime_ns);
    tile_bldc_hal_bridge_stop(m->timer, 0);
    m->inited = 1;
    return 1;
}

void tile_bldc_stop(int id, int brake)
{
    tile_bldc_t *m = bldc_motor(id);
    if (!m || !m->inited) return;
    tile_bldc_hal_bridge_stop(m->timer, brake ? 1 : 0);
    m->sl_state = 0;
    m->sl_zc_seen = 0;
    m->sl_step_us = 0.0f;
    m->hall_rpm_x10 = 0;
    m->foc_speed_rpm = 0.0f;
    m->foc_omega = 0.0f;
    m->v_alpha_cmd = 0.0f;
    m->v_beta_cmd = 0.0f;
    bldc_pi_reset(&m->pi_d);
    bldc_pi_reset(&m->pi_q);
    bldc_pi_reset(&m->pi_spd);
    bldc_pi_reset(&m->pi_pos);
}

int tile_bldc_align(int id, int throttle_pct, int hold_ms)
{
    tile_bldc_t *m = bldc_motor(id);
    if (!m || !m->inited) return 0;
    if (throttle_pct <= 0) {
        tile_bldc_hal_bridge_stop(m->timer, 0);
        return 0;
    }
    if (hold_ms < 1) hold_ms = 1;
    bldc_apply_step(m, 0, 0, throttle_pct);
    tile_delay_ms((unsigned)hold_ms);
    tile_bldc_hal_bridge_stop(m->timer, 0);
    return 1;
}

/* ------------------------------------------------------------------------- */
/* 霍尔与编码器                                                               */
/* ------------------------------------------------------------------------- */
static int g_hall_inited = 0;
static char g_hall_u[8], g_hall_v[8], g_hall_w[8];

static void bldc_hall_pins_init(const char *hu, const char *hv, const char *hw)
{
    const char *u = (hu && hu[0]) ? hu : "PB0";
    const char *v = (hv && hv[0]) ? hv : "PB1";
    const char *w = (hw && hw[0]) ? hw : "PB5";
    if (g_hall_inited && strcmp(g_hall_u, u) == 0 && strcmp(g_hall_v, v) == 0 && strcmp(g_hall_w, w) == 0) {
        return;
    }
    tile_gpio_init(u, TILE_GPIO_IN_PULLUP);
    tile_gpio_init(v, TILE_GPIO_IN_PULLUP);
    tile_gpio_init(w, TILE_GPIO_IN_PULLUP);
    memset(g_hall_u, 0, sizeof(g_hall_u));
    memset(g_hall_v, 0, sizeof(g_hall_v));
    memset(g_hall_w, 0, sizeof(g_hall_w));
    strncpy(g_hall_u, u, sizeof(g_hall_u) - 1);
    strncpy(g_hall_v, v, sizeof(g_hall_v) - 1);
    strncpy(g_hall_w, w, sizeof(g_hall_w) - 1);
    g_hall_inited = 1;
}

int tile_bldc_hall_read(const char *hu, const char *hv, const char *hw)
{
    const char *u = (hu && hu[0]) ? hu : "PB0";
    const char *v = (hv && hv[0]) ? hv : "PB1";
    const char *w = (hw && hw[0]) ? hw : "PB5";
    int a, b, c;
    bldc_hall_pins_init(u, v, w);
    a = tile_gpio_read(u) ? 1 : 0;
    b = tile_gpio_read(v) ? 1 : 0;
    c = tile_gpio_read(w) ? 1 : 0;
    g_last_hall = a | (b << 1) | (c << 2);
    return g_last_hall;
}

int tile_bldc_encoder_init(const char *timer, const char *a_pin, const char *b_pin)
{
    int ok = tile_bldc_hal_encoder_init(timer, a_pin, b_pin);
    if (ok) {
        tile_bldc_t *m = bldc_motor(0);
        if (m) {
            m->enc_inited = 1;
            m->enc_last_raw = 0;
            m->enc_count = 0;
            m->enc_last_us = 0;
            m->enc_speed_rpm = 0.0f;
            m->enc_elec_rad = 0.0f;
        }
    }
    return ok;
}

void tile_bldc_encoder_update(int id, const char *timer, int ppr, int pole_pairs,
                              int *angle_x10, int *rpm_x10)
{
    tile_bldc_t *m = bldc_motor(id);
    int raw;
    int16_t delta;
    uint32_t now;
    float dt;
    float cpr4;
    float elec_deg;
    int ang;
    if (!m || !m->inited) {
        if (angle_x10) *angle_x10 = 0;
        if (rpm_x10) *rpm_x10 = 0;
        return;
    }
    raw = tile_bldc_hal_encoder_read(timer);
    delta = (int16_t)((uint16_t)raw - (uint16_t)m->enc_last_raw);
    m->enc_last_raw = raw;
    m->enc_count += (int32_t)delta;
    now = tile_bldc_hal_micros();
    if (m->enc_last_us == 0u) {
        m->enc_last_us = now;
        dt = 0.0f;
    } else {
        dt = (float)(uint32_t)(now - m->enc_last_us) * 1e-6f;
        m->enc_last_us = now;
    }
    if (dt > 0.5f) dt = 0.5f;
    if (ppr <= 0) ppr = 1024;
    if (pole_pairs <= 0) pole_pairs = m->cfg.pole_pairs > 0 ? m->cfg.pole_pairs : 1;
    cpr4 = (float)ppr * 4.0f;
    elec_deg = (float)m->enc_count * 360.0f * (float)pole_pairs / cpr4;
    ang = (int)(elec_deg * 10.0f);
    ang %= 3600;
    if (ang < 0) ang += 3600;
    m->enc_elec_rad = bldc_wrap_2pi((float)m->enc_count * BLDC_TWO_PI * (float)pole_pairs / cpr4);
    if (dt > 0.00002f) {
        float rpm = (float)delta * 60.0f / (cpr4 * dt);
        m->enc_speed_rpm = m->enc_speed_rpm * 0.7f + rpm * 0.3f;
    }
    if (angle_x10) *angle_x10 = ang;
    if (rpm_x10) *rpm_x10 = (int)(m->enc_speed_rpm * 10.0f);
}

/* ------------------------------------------------------------------------- */
/* 航模电调 PWM 油门                                                          */
/* ------------------------------------------------------------------------- */
void tile_bldc_esc_write(const char *timer, const char *channel, const char *pin,
                         int hz, int throttle_pct)
{
    int pulse_us;
    if (hz < 50) hz = 50;
    if (hz > 400) hz = 400;
    if (throttle_pct < 0) throttle_pct = 0;
    if (throttle_pct > 100) throttle_pct = 100;
    pulse_us = 1000 + throttle_pct * 10;
    tile_bldc_hal_esc_write(timer, channel, pin, hz, pulse_us);
}

/* ------------------------------------------------------------------------- */
/* 六步换相：霍尔                                                            */
/* ------------------------------------------------------------------------- */
static int bldc_hall_hi(int h)
{
    switch (h) {
    case 1: return 0;
    case 5: return 0;
    case 4: return 1;
    case 6: return 1;
    case 2: return 2;
    case 3: return 2;
    default: return -1;
    }
}

static int bldc_hall_lo(int h)
{
    switch (h) {
    case 1: return 1;
    case 5: return 2;
    case 4: return 2;
    case 6: return 0;
    case 2: return 0;
    case 3: return 1;
    default: return -1;
    }
}

static int bldc_step_rpm_x10(float step_us, int pole_pairs)
{
    if (step_us <= 1.0f || pole_pairs <= 0) return 0;
    return (int)(100000000.0f / (step_us * (float)pole_pairs) + 0.5f);
}

int tile_bldc_sixstep_hall(int id, const char *hu, const char *hv, const char *hw,
                           int throttle_pct, int dir, int *hall_out, int *rpm_x10)
{
    tile_bldc_t *m = bldc_motor(id);
    int hall;
    int hi, lo;
    uint32_t now;
    if (!m || !m->inited) {
        if (hall_out) *hall_out = 0;
        if (rpm_x10) *rpm_x10 = 0;
        return 0;
    }
    hall = tile_bldc_hall_read(hu, hv, hw);
    now = tile_bldc_hal_micros();
    if (throttle_pct <= 0) {
        tile_bldc_hal_bridge_stop(m->timer, 0);
        m->hall_last = hall;
        m->hall_last_us = now;
        m->hall_rpm_x10 = 0;
        if (hall_out) *hall_out = hall;
        if (rpm_x10) *rpm_x10 = 0;
        return 0;
    }
    if (hall < 1 || hall > 6) {
        /* 霍尔缺相 / 接线错误：关断输出保护 */
        tile_bldc_hal_bridge_stop(m->timer, 0);
        m->hall_last = hall;
        m->hall_rpm_x10 = 0;
        if (hall_out) *hall_out = hall;
        if (rpm_x10) *rpm_x10 = 0;
        return 0;
    }
    if (m->hall_last != hall) {
        if (m->hall_last >= 1 && m->hall_last <= 6) {
            uint32_t dt = (uint32_t)(now - m->hall_last_us);
            if (dt > 50u && dt < 2000000u) {
                float step = (float)dt;
                if (m->step_us_filt <= 0.0f) m->step_us_filt = step;
                else m->step_us_filt = m->step_us_filt * 0.75f + step * 0.25f;
                m->hall_rpm_x10 = bldc_step_rpm_x10(m->step_us_filt, m->cfg.pole_pairs);
            }
        }
        m->hall_last = hall;
        m->hall_last_us = now;
    } else if ((uint32_t)(now - m->hall_last_us) > 500000u) {
        m->hall_rpm_x10 = 0;
    }
    hi = bldc_hall_hi(hall);
    lo = bldc_hall_lo(hall);
    if (dir) {
        int t = hi;
        hi = lo;
        lo = t;
    }
    bldc_apply_two_phase(m, hi, lo, throttle_pct);
    if (hall_out) *hall_out = hall;
    if (rpm_x10) *rpm_x10 = m->hall_rpm_x10;
    return 1;
}

/* ------------------------------------------------------------------------- */
/* 六步换相：开环强拖                                                        */
/* ------------------------------------------------------------------------- */
int tile_bldc_sixstep_openloop(int id, int throttle_pct, int step_hz, int dir, int *state_out)
{
    tile_bldc_t *m = bldc_motor(id);
    uint32_t now;
    uint32_t period_us;
    if (!m || !m->inited) {
        if (state_out) *state_out = 0;
        return 0;
    }
    if (throttle_pct <= 0 || step_hz <= 0) {
        tile_bldc_hal_bridge_stop(m->timer, 0);
        m->ol_step = 0;
        m->ol_last_us = 0;
        if (state_out) *state_out = 0;
        return 0;
    }
    if (step_hz > 2000) step_hz = 2000;
    period_us = 1000000u / (uint32_t)step_hz;
    now = tile_bldc_hal_micros();
    if (m->ol_last_us == 0u || (uint32_t)(now - m->ol_last_us) >= period_us) {
        m->ol_last_us = now;
        m->ol_step = (m->ol_step + (dir ? 5 : 1)) % 6;
    }
    bldc_apply_step(m, m->ol_step, dir, throttle_pct);
    if (state_out) *state_out = m->ol_step;
    return 1;
}

/* ------------------------------------------------------------------------- */
/* 六步换相：无感反电动势过零检测                                             */
/* ------------------------------------------------------------------------- */
static int bldc_sl_float_phase(int step, int dir)
{
    /* 当前导通两相之外的就是悬空相 */
    (void)dir;
    switch (step % 6) {
    case 0: return 2;
    case 1: return 1;
    case 2: return 0;
    case 3: return 2;
    case 4: return 1;
    case 5: return 0;
    default: return 0;
    }
}

int tile_bldc_sixstep_sensorless(int id, const char *adc, int ch_u, int ch_v, int ch_w,
                                 int throttle_pct, int dir, int startup_pct,
                                 int *rpm_x10, int *state_out)
{
    tile_bldc_t *m = bldc_motor(id);
    uint32_t now;
    float vu, vv, vw, vavg, vflt, bemf;
    int fl;
    if (!m || !m->inited) {
        if (rpm_x10) *rpm_x10 = 0;
        if (state_out) *state_out = 0;
        return 0;
    }
    now = tile_bldc_hal_micros();
    if (throttle_pct <= 0) {
        tile_bldc_hal_bridge_stop(m->timer, 0);
        m->sl_state = 0;
        m->sl_zc_seen = 0;
        m->sl_step_us = 0.0f;
        if (rpm_x10) *rpm_x10 = 0;
        if (state_out) *state_out = 0;
        return 0;
    }
    if (startup_pct < 5) startup_pct = 5;
    if (startup_pct > 100) startup_pct = 100;
    if (m->sl_state == 0) {
        /* 预定位：固定 U+ V- 吸合 250ms */
        m->sl_state = 1;
        m->sl_step = 0;
        m->sl_state_us = now;
        m->sl_step_us = 0.0f;
        m->sl_zc_seen = 0;
        m->sl_lost = 0;
        bldc_apply_step(m, 0, dir, startup_pct);
        if (rpm_x10) *rpm_x10 = 0;
        if (state_out) *state_out = 1;
        return 1;
    }
    if (m->sl_state == 1) {
        bldc_apply_step(m, 0, dir, startup_pct);
        if ((uint32_t)(now - m->sl_state_us) >= 250000u) {
            m->sl_state = 2;
            m->sl_step = 1;
            m->sl_comm_us = now;
            m->sl_step_us = 24000.0f; /* 强拖起始 24ms/步 */
            m->sl_zc_seen = 0;
            bldc_apply_step(m, m->sl_step, dir, startup_pct);
        }
        if (rpm_x10) *rpm_x10 = 0;
        if (state_out) *state_out = 1;
        return 1;
    }

    /* 读取三相端电压（分压后 ADC 原始值，仅用相对比较，无需换算电压） */
    vu = (float)tile_adc_read(adc, ch_u);
    vv = (float)tile_adc_read(adc, ch_v);
    vw = (float)tile_adc_read(adc, ch_w);
    vavg = (vu + vv + vw) * 0.3333333f;

    if (m->sl_state == 2) {
        /* 开环强拖加速：逐步缩短换相间隔 */
        if ((uint32_t)(now - m->sl_comm_us) >= (uint32_t)m->sl_step_us) {
            m->sl_comm_us = now;
            m->sl_step = (m->sl_step + (dir ? 5 : 1)) % 6;
            if (m->sl_step_us > 4500.0f) m->sl_step_us *= 0.92f;
            else m->sl_step_us = 4500.0f;
            m->sl_lost++;
            bldc_apply_step(m, m->sl_step, dir, startup_pct);
            /* 强拖足够快后尝试切入反电动势闭环 */
            if (m->sl_step_us <= 6000.0f && m->sl_lost >= 8) {
                m->sl_state = 3;
                m->sl_zc_seen = 0;
                m->sl_last_bemf = 0.0f;
                m->sl_lost = 0;
            }
        }
        if (rpm_x10) *rpm_x10 = bldc_step_rpm_x10(m->sl_step_us, m->cfg.pole_pairs);
        if (state_out) *state_out = 1;
        return 1;
    }

    if (m->sl_state == 4) {
        tile_bldc_hal_bridge_stop(m->timer, 0);
        if (rpm_x10) *rpm_x10 = 0;
        if (state_out) *state_out = 3;
        return 0;
    }

    /* sl_state == 3：反电动势过零检测闭环 */
    fl = bldc_sl_float_phase(m->sl_step, dir);
    vflt = (fl == 0) ? vu : (fl == 1) ? vv : vw;
    bemf = vflt - vavg;
    if (!m->sl_zc_seen) {
        if ((m->sl_last_bemf < 0.0f && bemf >= 0.0f) ||
            (m->sl_last_bemf > 0.0f && bemf <= 0.0f)) {
            if (bldc_absf(m->sl_last_bemf) > 0.5f || bldc_absf(bemf) > 0.5f) {
                m->sl_zc_seen = 1;
                m->sl_zc_us = now;
            }
        }
    }
    m->sl_last_bemf = bemf;

    if (m->sl_zc_seen) {
        float half_step = m->sl_step_us * 0.5f;
        if (half_step < 150.0f) half_step = 150.0f;
        if ((uint32_t)(now - m->sl_zc_us) >= (uint32_t)half_step) {
            uint32_t dt = (uint32_t)(now - m->sl_comm_us);
            m->sl_comm_us = now;
            if (dt > 100u && dt < 200000u) {
                if (m->sl_step_us <= 0.0f) m->sl_step_us = (float)dt;
                else m->sl_step_us = m->sl_step_us * 0.75f + (float)dt * 0.25f;
            }
            m->sl_step = (m->sl_step + (dir ? 5 : 1)) % 6;
            m->sl_zc_seen = 0;
            m->sl_last_bemf = 0.0f;
            m->sl_lost = 0;
            bldc_apply_step(m, m->sl_step, dir, throttle_pct);
        }
    } else if ((uint32_t)(now - m->sl_comm_us) > (uint32_t)(m->sl_step_us * 2.5f + 20000.0f)) {
        /* 丢失过零：退回强拖重新同步，连续失败则报故障 */
        m->sl_lost++;
        if (m->sl_lost > 6) {
            m->sl_state = 4;
            tile_bldc_hal_bridge_stop(m->timer, 0);
            if (rpm_x10) *rpm_x10 = 0;
            if (state_out) *state_out = 3;
            return 0;
        }
        m->sl_state = 2;
        m->sl_step_us = 12000.0f;
        m->sl_comm_us = now;
        m->sl_zc_seen = 0;
    }
    if (rpm_x10) *rpm_x10 = bldc_step_rpm_x10(m->sl_step_us, m->cfg.pole_pairs);
    if (state_out) *state_out = 2;
    return 1;
}

/* ------------------------------------------------------------------------- */
/* 正弦波驱动（SPWM + SVPWM 零序注入，V/F 开环）                              */
/* ------------------------------------------------------------------------- */
int tile_bldc_sine_step(int id, float elec_hz, float amp_pct, int dir)
{
    tile_bldc_t *m = bldc_motor(id);
    uint32_t now;
    float dt;
    float amp;
    float th;
    float vu, vv, vw;
    int du, dv, dw;
    if (!m || !m->inited) return 0;
    now = tile_bldc_hal_micros();
    if (m->sine_last_us == 0u) {
        m->sine_last_us = now;
        dt = 0.001f;
    } else {
        dt = (float)(uint32_t)(now - m->sine_last_us) * 1e-6f;
        m->sine_last_us = now;
    }
    if (dt <= 0.0f || dt > 0.1f) dt = 0.001f;
    if (amp_pct <= 0.0f) {
        tile_bldc_hal_bridge_stop(m->timer, 0);
        return 0;
    }
    if (amp_pct > 100.0f) amp_pct = 100.0f;
    if (elec_hz < 0.0f) elec_hz = -elec_hz;
    if (elec_hz > 500.0f) elec_hz = 500.0f;
    amp = amp_pct * 0.01f;
    m->sine_phase = bldc_wrap_2pi(m->sine_phase + BLDC_TWO_PI * elec_hz * dt * (dir ? -1.0f : 1.0f));
    th = m->sine_phase;
    vu = amp * bldc_sin(th);
    vv = amp * bldc_sin(th - 2.0943951f);
    vw = amp * bldc_sin(th + 2.0943951f);
    bldc_svpwm3(vu, vv, vw, &du, &dv, &dw);
    bldc_bridge_apply(m, du, dv, dw, 7);
    return 1;
}

/* ------------------------------------------------------------------------- */
/* FOC：配置 / 校准 / 三环参数 / 对齐 / 观测器 / HFI / 运行                    */
/* ------------------------------------------------------------------------- */
static float bldc_flux_wb(const tile_bldc_t *m)
{
    float kv = (float)(m->cfg.kv > 0 ? m->cfg.kv : 1000);
    float pp = (float)(m->cfg.pole_pairs > 0 ? m->cfg.pole_pairs : 1);
    float f = 5.513f / (kv * pp);
    if (f < 0.00005f) f = 0.00005f;
    if (f > 0.2f) f = 0.2f;
    return f;
}

int tile_bldc_foc_config(int id, const char *adc, int ia_ch, int ib_ch, int ic_ch,
                         float gain_a_per_count, float r_phase, float l_phase,
                         float current_limit_a, float voltage_limit_v, float id_ref_a, int fw_enable)
{
    tile_bldc_t *m = bldc_motor(id);
    if (!m || !m->inited) return 0;
    memset(m->adc, 0, sizeof(m->adc));
    if (adc) strncpy(m->adc, adc, sizeof(m->adc) - 1);
    m->ia_ch = ia_ch;
    m->ib_ch = ib_ch;
    m->ic_ch = ic_ch;
    m->gain = gain_a_per_count > 0.0f ? gain_a_per_count : 0.01f;
    m->r_s = r_phase > 0.0f ? r_phase : 0.1f;
    m->l_s = l_phase > 0.0f ? l_phase : 0.00005f;
    m->ilim = current_limit_a > 0.0f ? current_limit_a : 2.0f;
    m->vlim = voltage_limit_v > 0.1f ? voltage_limit_v : 12.0f;
    m->id_ref = id_ref_a;
    m->fw = fw_enable ? 1 : 0;
    m->calibrated = 0;
    m->ia_off = 0;
    m->ib_off = 0;
    m->ic_off = 0;
    m->obs_inited = 0;
    m->hfi_inited = 0;
    bldc_pi_limits(&m->pi_d, -m->vlim, m->vlim);
    bldc_pi_limits(&m->pi_q, -m->vlim, m->vlim);
    bldc_pi_limits(&m->pi_spd, -m->ilim, m->ilim);
    bldc_pi_limits(&m->pi_pos, -500.0f, 500.0f);
    return 1;
}

int tile_bldc_foc_calibrate(int id, int samples)
{
    tile_bldc_t *m = bldc_motor(id);
    long sa = 0, sb = 0, sc = 0;
    int i;
    int na = 0, nb = 0, nc = 0;
    if (!m || !m->inited) return 0;
    if (samples < 1) samples = 1;
    if (samples > 2000) samples = 2000;
    tile_bldc_hal_bridge_stop(m->timer, 0);
    for (i = 0; i < samples; ++i) {
        if (m->ia_ch >= 0) { sa += tile_adc_read(m->adc, m->ia_ch); na++; }
        if (m->ib_ch >= 0) { sb += tile_adc_read(m->adc, m->ib_ch); nb++; }
        if (m->ic_ch >= 0) { sc += tile_adc_read(m->adc, m->ic_ch); nc++; }
    }
    if (na > 0) m->ia_off = (int)(sa / na);
    if (nb > 0) m->ib_off = (int)(sb / nb);
    if (nc > 0) m->ic_off = (int)(sc / nc);
    m->calibrated = 1;
    return 1;
}

int tile_bldc_foc_pid(int id, float cur_kp, float cur_ki, float spd_kp, float spd_ki,
                      float pos_kp, float pos_ki)
{
    tile_bldc_t *m = bldc_motor(id);
    if (!m || !m->inited) return 0;
    m->cur_kp = cur_kp; m->cur_ki = cur_ki;
    m->spd_kp = spd_kp; m->spd_ki = spd_ki;
    m->pos_kp = pos_kp; m->pos_ki = pos_ki;
    m->pi_d.kp = cur_kp; m->pi_d.ki = cur_ki;
    m->pi_q.kp = cur_kp; m->pi_q.ki = cur_ki;
    m->pi_spd.kp = spd_kp; m->pi_spd.ki = spd_ki;
    m->pi_pos.kp = pos_kp; m->pi_pos.ki = pos_ki;
    bldc_pi_limits(&m->pi_d, -m->vlim, m->vlim);
    bldc_pi_limits(&m->pi_q, -m->vlim, m->vlim);
    bldc_pi_limits(&m->pi_spd, -m->ilim, m->ilim);
    bldc_pi_limits(&m->pi_pos, -500.0f, 500.0f);
    bldc_pi_reset(&m->pi_d);
    bldc_pi_reset(&m->pi_q);
    bldc_pi_reset(&m->pi_spd);
    bldc_pi_reset(&m->pi_pos);
    return 1;
}

static void bldc_observer_seed(tile_bldc_t *m, float theta)
{
    float f = bldc_flux_wb(m);
    m->flux_alpha = f * bldc_cos(theta);
    m->flux_beta = f * bldc_sin(theta);
    m->flux_mag = f;
    m->pll_integ = m->foc_omega;
    m->obs_inited = 1;
}

static int bldc_apply_voltage(tile_bldc_t *m, float vd, float vq, float theta)
{
    float vmax = m->vlim > 0.1f ? m->vlim : 12.0f;
    float mag2;
    float scale;
    float c = bldc_cos(theta);
    float s = bldc_sin(theta);
    float va, vb, vu, vv, vw;
    int du, dv, dw;
    mag2 = vd * vd + vq * vq;
    if (mag2 > vmax * vmax) {
        scale = vmax / bldc_sqrtf(mag2);
        vd *= scale;
        vq *= scale;
    }
    va = vd * c - vq * s;
    vb = vd * s + vq * c;
    /* 归一化：相电压峰值 vlim 对应调制度 1（SVPWM 后最高可达 2/sqrt3，这里保守限幅） */
    vu = 2.0f * va / vmax;
    vv = (-va + BLDC_SQRT3 * vb) / vmax;
    vw = (-va - BLDC_SQRT3 * vb) / vmax;
    bldc_svpwm3(vu, vv, vw, &du, &dv, &dw);
    bldc_bridge_apply(m, du, dv, dw, 7);
    m->v_alpha_cmd = va;
    m->v_beta_cmd = vb;
    m->foc_vd = vd;
    m->foc_vq = vq;
    return 1;
}

int tile_bldc_foc_align(int id, float align_voltage, int hold_ms)
{
    tile_bldc_t *m = bldc_motor(id);
    int elapsed;
    if (!m || !m->inited) return 0;
    if (hold_ms < 1) hold_ms = 1;
    if (hold_ms > 5000) hold_ms = 5000;
    if (align_voltage < 0.0f) align_voltage = 0.0f;
    if (align_voltage > m->vlim) align_voltage = m->vlim;
    m->foc_theta = 0.0f;
    m->foc_omega = 0.0f;
    m->foc_speed_rpm = 0.0f;
    bldc_pi_reset(&m->pi_d);
    bldc_pi_reset(&m->pi_q);
    bldc_pi_reset(&m->pi_spd);
    bldc_pi_reset(&m->pi_pos);
    for (elapsed = 0; elapsed < hold_ms; elapsed += 5) {
        int step_ms = hold_ms - elapsed;
        if (step_ms > 5) step_ms = 5;
        bldc_apply_voltage(m, align_voltage, 0.0f, 0.0f);
        tile_delay_ms((unsigned)step_ms);
    }
    tile_bldc_hal_bridge_stop(m->timer, 0);
    /* 记录编码器电角度零偏，并同步观测器/HFI 初始化角 */
    m->enc_zero_rad = m->enc_elec_rad;
    m->foc_theta = 0.0f;
    bldc_observer_seed(m, 0.0f);
    m->hfi_theta = 0.0f;
    m->hfi_inited = 0;
    m->v_alpha_cmd = 0.0f;
    m->v_beta_cmd = 0.0f;
    return 1;
}

int tile_bldc_foc_sensorless_tune(int id, float obs_gain, float pll_kp, float pll_ki,
                                  int hfi_hz, float hfi_voltage, int switch_rpm)
{
    tile_bldc_t *m = bldc_motor(id);
    if (!m || !m->inited) return 0;
    m->obs_gain = obs_gain;
    m->pll_kp = pll_kp > 1.0f ? pll_kp : 1.0f;
    m->pll_ki = pll_ki > 0.0f ? pll_ki : 1.0f;
    m->hfi_hz = hfi_hz > 100 ? hfi_hz : 1000;
    m->hfi_voltage = hfi_voltage > 0.0f ? hfi_voltage : 1.0f;
    m->switch_rpm = switch_rpm > 20 ? switch_rpm : 20;
    return 1;
}

static void bldc_read_currents(tile_bldc_t *m, float *ia, float *ib, float *ic)
{
    int have = 0;
    float a = 0.0f, b = 0.0f, c = 0.0f;
    if (m->ia_ch >= 0) {
        a = ((float)tile_adc_read(m->adc, m->ia_ch) - (float)m->ia_off) * m->gain;
        have = 1;
    }
    if (m->ib_ch >= 0) {
        b = ((float)tile_adc_read(m->adc, m->ib_ch) - (float)m->ib_off) * m->gain;
        have = 1;
    }
    if (m->ic_ch >= 0) {
        c = ((float)tile_adc_read(m->adc, m->ic_ch) - (float)m->ic_off) * m->gain;
        have = 1;
    } else if (have) {
        c = -(a + b);
    }
    if (!m->calibrated) {
        /* 未校准时偏置当作 0，避免完全不可用；仍建议用户调用 foc_calibrate */
        a = 0.0f; b = 0.0f; c = 0.0f;
    }
    *ia = a; *ib = b; *ic = c;
}

/* 反电动势磁链观测器 + PLL：输出估算电角度与电角速度 */
static void bldc_observer_step(tile_bldc_t *m, float dt, float i_alpha, float i_beta,
                               float *theta_out, float *omega_out)
{
    float di_alpha, di_beta;
    float e_alpha, e_beta;
    float mag2, mag, fmax, err, omega, theta;
    if (!m->obs_inited) {
        bldc_observer_seed(m, m->foc_theta);
    }
    if (dt < 0.00002f) dt = 0.00002f;
    di_alpha = (i_alpha - m->foc_i_alpha_prev) / dt;
    di_beta = (i_beta - m->foc_i_beta_prev) / dt;
    /* 限幅电流微分，避免 ADC 噪声放大 */
    if (di_alpha > 5000.0f) di_alpha = 5000.0f;
    if (di_alpha < -5000.0f) di_alpha = -5000.0f;
    if (di_beta > 5000.0f) di_beta = 5000.0f;
    if (di_beta < -5000.0f) di_beta = -5000.0f;
    e_alpha = m->v_alpha_cmd - m->r_s * i_alpha - m->l_s * di_alpha;
    e_beta = m->v_beta_cmd - m->r_s * i_beta - m->l_s * di_beta;
    m->flux_alpha += e_alpha * dt;
    m->flux_beta += e_beta * dt;
    m->foc_i_alpha_prev = i_alpha;
    m->foc_i_beta_prev = i_beta;
    mag2 = m->flux_alpha * m->flux_alpha + m->flux_beta * m->flux_beta;
    mag = bldc_sqrtf(mag2);
    fmax = bldc_flux_wb(m) * 3.0f;
    if (mag > fmax && mag > 0.00001f) {
        float k = fmax / mag;
        m->flux_alpha *= k;
        m->flux_beta *= k;
        mag = fmax;
    }
    if (mag < 0.000001f) {
        *theta_out = m->foc_theta;
        *omega_out = m->foc_omega;
        return;
    }
    theta = m->foc_theta;
    /* 叉积误差：估算 d 轴与磁链矢量夹角，归一化后送 PLL */
    err = (m->flux_beta * bldc_cos(theta) - m->flux_alpha * bldc_sin(theta)) / (mag + 0.000001f);
    { float og = m->obs_gain > 10.0f ? m->obs_gain * 0.001f : 1.0f; m->pll_integ += m->pll_ki * og * err * dt; }
    if (m->pll_integ > 20000.0f) m->pll_integ = 20000.0f;
    if (m->pll_integ < -20000.0f) m->pll_integ = -20000.0f;
    { float og2 = m->obs_gain > 10.0f ? m->obs_gain * 0.001f : 1.0f; omega = m->pll_kp * og2 * err + m->pll_integ; }
    theta = bldc_wrap_2pi(theta + omega * dt);
    m->foc_theta = theta;
    m->foc_omega = omega;
    m->flux_mag = mag;
    *theta_out = theta;
    *omega_out = omega;
}

/* HFI 高频注入：在估算 d 轴叠加方波电压，q 轴高频电流误差闭环修正估算角 */
static float bldc_hfi_track(tile_bldc_t *m, float dt, float i_alpha, float i_beta, float *theta_out)
{
    float c, s, iq, corr;
    if (!m->hfi_inited) {
        m->hfi_theta = m->foc_theta;
        m->hfi_sign = 1.0f;
        m->hfi_iq_acc = 0.0f;
        m->hfi_phase_acc = 0.0f;
        m->hfi_last_theta = m->hfi_theta;
        m->hfi_inited = 1;
    }
    if (m->hfi_hz <= 0) m->hfi_hz = 1000;
    m->hfi_phase_acc += dt * (float)m->hfi_hz;
    while (m->hfi_phase_acc >= 0.5f) {
        m->hfi_phase_acc -= 0.5f;
        m->hfi_sign = -m->hfi_sign;
    }
    c = bldc_cos(m->hfi_theta);
    s = bldc_sin(m->hfi_theta);
    iq = -i_alpha * s + i_beta * c;
    m->hfi_iq_acc += (m->hfi_sign * iq - m->hfi_iq_acc) * 0.08f;
    /* 高频 q 轴电流趋于 0 时估算轴与转子凸极 d 轴重合 */
    corr = -0.08f * m->hfi_iq_acc;
    if (corr > 0.03f) corr = 0.03f;
    if (corr < -0.03f) corr = -0.03f;
    m->hfi_theta = bldc_wrap_2pi(m->hfi_theta + corr);
    *theta_out = m->hfi_theta;
    return m->hfi_sign;
}

int tile_bldc_hfi_step(int id, int hfi_hz, float hfi_voltage, int *angle_x10)
{
    tile_bldc_t *m = bldc_motor(id);
    uint32_t now;
    float dt, ia, ib, ic, i_alpha, i_beta, theta, sign;
    int ang;
    if (!m || !m->inited) {
        if (angle_x10) *angle_x10 = 0;
        return 0;
    }
    if (hfi_hz > 0) m->hfi_hz = hfi_hz;
    if (hfi_voltage > 0.0f) {
        m->hfi_voltage = hfi_voltage;
        if (m->hfi_voltage > m->vlim * 0.5f) m->hfi_voltage = m->vlim * 0.5f;
    }
    now = tile_bldc_hal_micros();
    if (m->foc_last_us == 0u) {
        m->foc_last_us = now;
        dt = 0.001f;
    } else {
        dt = (float)(uint32_t)(now - m->foc_last_us) * 1e-6f;
        m->foc_last_us = now;
    }
    if (dt <= 0.0f || dt > 0.1f) dt = 0.001f;
    bldc_read_currents(m, &ia, &ib, &ic);
    (void)ic;
    i_alpha = ia;
    i_beta = (ia + 2.0f * ib) * 0.57735027f;
    sign = bldc_hfi_track(m, dt, i_alpha, i_beta, &theta);
    bldc_apply_voltage(m, sign * m->hfi_voltage, 0.0f, theta);
    ang = (int)(bldc_wrap_2pi(theta) * 1800.0f / BLDC_PI) % 3600;
    if (ang < 0) ang += 3600;
    if (angle_x10) *angle_x10 = ang;
    return 1;
}

int tile_bldc_foc_step(int id, int mode, int sensor, float target,
                       int *rpm_x10, int *iq_ma, int *angle_x10)
{
    tile_bldc_t *m = bldc_motor(id);
    uint32_t now;
    float dt;
    float ia, ib, ic, i_alpha, i_beta;
    float theta, speed_rpm, omega_e;
    float c, s, id_meas, iq_meas;
    float iq_ref, id_ref, speed_ref = 0.0f;
    float vd, vq, vmax;
    float inj_sign = 0.0f;
    int use_hfi_inject = 0;
    int sensor_mode;
    int ang;
    if (!m || !m->inited) {
        if (rpm_x10) *rpm_x10 = 0;
        if (iq_ma) *iq_ma = 0;
        if (angle_x10) *angle_x10 = 0;
        return 0;
    }
    now = tile_bldc_hal_micros();
    if (m->foc_last_us == 0u) {
        m->foc_last_us = now;
        dt = 0.001f;
    } else {
        dt = (float)(uint32_t)(now - m->foc_last_us) * 1e-6f;
        m->foc_last_us = now;
    }
    if (dt <= 0.0f || dt > 0.1f) dt = 0.001f;

    bldc_read_currents(m, &ia, &ib, &ic);
    (void)ic;
    i_alpha = ia;
    i_beta = (ia + 2.0f * ib) * 0.57735027f;
    if (bldc_absf(i_alpha) > 1000.0f || bldc_absf(i_beta) > 1000.0f) {
        /* 采样异常/过流保护 */
        tile_bldc_hal_bridge_stop(m->timer, 0);
        if (rpm_x10) *rpm_x10 = 0;
        if (iq_ma) *iq_ma = 0;
        if (angle_x10) *angle_x10 = 0;
        return 0;
    }

    theta = m->foc_theta;
    speed_rpm = m->foc_speed_rpm;
    omega_e = m->foc_omega;
    sensor_mode = sensor;

    if (sensor_mode == 0) {
        /* AB 编码器：机械零偏已在 foc_align 记录为电角度零偏 */
        theta = bldc_wrap_2pi(m->enc_elec_rad - m->enc_zero_rad);
        speed_rpm = m->enc_speed_rpm;
        omega_e = speed_rpm * BLDC_TWO_PI * (float)m->cfg.pole_pairs / 60.0f;
        m->foc_omega = omega_e;
        m->foc_speed_rpm = speed_rpm;
    } else if (sensor_mode == 1) {
        /* 霍尔 60° 扇区中点估算电角度（每个主循环先调用 bldc_hall_read 更新） */
        static const float hall_mid[7] = {
            0.0f, 0.5235988f, 4.7123890f, 5.7595865f, 2.6179939f, 1.5707963f, 3.6651914f
        };
        int h = g_last_hall;
        if (h >= 1 && h <= 6) {
            float htheta = hall_mid[h];
            float dth = bldc_wrap_pi(htheta - theta);
            /* 向霍尔扇区中点缓慢校正，保持 60° 分辨率但限制突变 */
            theta = bldc_wrap_2pi(theta + dth * 0.15f);
        }
        speed_rpm = (float)m->hall_rpm_x10 * 0.1f;
        omega_e = speed_rpm * BLDC_TWO_PI * (float)m->cfg.pole_pairs / 60.0f;
        m->foc_omega = omega_e;
        m->foc_speed_rpm = speed_rpm;
    } else if (sensor_mode == 2) {
        /* 无感反电动势磁链观测器（中高速） */
        bldc_observer_step(m, dt, i_alpha, i_beta, &theta, &omega_e);
        speed_rpm = omega_e * 60.0f / (BLDC_TWO_PI * (float)m->cfg.pole_pairs);
        m->foc_speed_rpm = speed_rpm;
    } else {
        /* 无感 HFI 低速 + 反电动势观测器中高速自动切换 */
        if (!m->hfi_inited && bldc_absf(m->foc_speed_rpm) < (float)m->switch_rpm) {
            m->hfi_theta = m->foc_theta;
            m->hfi_sign = 1.0f;
            m->hfi_iq_acc = 0.0f;
            m->hfi_phase_acc = 0.0f;
            m->hfi_last_theta = m->hfi_theta;
            m->hfi_inited = 1;
            m->obs_inited = 0;
            m->pll_integ = 0.0f;
        }
        if (bldc_absf(m->foc_speed_rpm) < (float)m->switch_rpm) {
            float htheta;
            float dth;
            inj_sign = bldc_hfi_track(m, dt, i_alpha, i_beta, &htheta);
            dth = bldc_wrap_pi(htheta - m->hfi_last_theta);
            m->hfi_last_theta = htheta;
            {
                float meas_omega = dth / dt;
                m->foc_omega = m->foc_omega * 0.85f + meas_omega * 0.15f;
                speed_rpm = m->foc_omega * 60.0f / (BLDC_TWO_PI * (float)m->cfg.pole_pairs);
                m->foc_speed_rpm = speed_rpm;
                omega_e = m->foc_omega;
            }
            theta = htheta;
            use_hfi_inject = 1;
            /* 高速时切到观测器 */
            if (bldc_absf(speed_rpm) >= (float)m->switch_rpm) {
                m->obs_inited = 0;
            }
        } else {
            if (!m->obs_inited) bldc_observer_seed(m, theta);
            m->hfi_inited = 0;
            bldc_observer_step(m, dt, i_alpha, i_beta, &theta, &omega_e);
            speed_rpm = omega_e * 60.0f / (BLDC_TWO_PI * (float)m->cfg.pole_pairs);
            m->foc_speed_rpm = speed_rpm;
        }
    }

    /* Park 变换：得到 dq 电流 */
    c = bldc_cos(theta);
    s = bldc_sin(theta);
    id_meas = i_alpha * c + i_beta * s;
    iq_meas = -i_alpha * s + i_beta * c;
    m->foc_id = id_meas;
    m->foc_iq = iq_meas;

    /* 外环：位置环 -> 速度环 -> Iq 参考 */
    iq_ref = 0.0f;
    if (mode == 2) {
        iq_ref = bldc_clampf(target, -m->ilim, m->ilim);
    } else if (mode == 1) {
        float target_deg = target * 0.1f;
        float cur_deg;
        float err_deg;
        cur_deg = theta * 180.0f / BLDC_PI;
        err_deg = target_deg - cur_deg;
        while (err_deg > 180.0f) err_deg -= 360.0f;
        while (err_deg < -180.0f) err_deg += 360.0f;
        speed_ref = bldc_pi_step(&m->pi_pos, err_deg, dt);
        iq_ref = bldc_pi_step(&m->pi_spd, speed_ref - speed_rpm, dt);
    } else {
        iq_ref = bldc_pi_step(&m->pi_spd, target - speed_rpm, dt);
    }
    iq_ref = bldc_clampf(iq_ref, -m->ilim, m->ilim);

    /* Id 参考：表贴机 Id≈0；开启弱磁时高速段自动给负 Id */
    id_ref = m->id_ref;
    if (m->fw) {
        float base_rpm = m->vlim * 60.0f / (BLDC_TWO_PI * (float)m->cfg.pole_pairs * bldc_flux_wb(m) * BLDC_SQRT3 + 0.001f);
        if (base_rpm < 100.0f) base_rpm = 100.0f;
        if (speed_rpm > base_rpm) {
            float ex = (speed_rpm - base_rpm) / base_rpm;
            float fw_id = -ex * m->ilim;
            if (fw_id < id_ref) id_ref = fw_id;
        }
    }
    id_ref = bldc_clampf(id_ref, -m->ilim, m->ilim);

    if (m->ia_ch < 0 && m->ib_ch < 0 && m->ic_ch < 0) {
        /* 无电流采样：退化为电压模式（用外环输出直接作 q 轴电压，方便先验证转向/相序） */
        vmax = m->vlim * 0.577f;
        vd = 0.0f;
        vq = (mode == 2) ? target : (mode == 1 ? speed_ref : iq_ref);
        vq = bldc_clampf(vq, -vmax, vmax);
    } else {
        /* 电流环 PI（Vd/Vq） */
        vd = bldc_pi_step(&m->pi_d, id_ref - id_meas, dt);
        vq = bldc_pi_step(&m->pi_q, iq_ref - iq_meas, dt);
    }
    if (use_hfi_inject) {
        vd += inj_sign * m->hfi_voltage;
    }
    bldc_apply_voltage(m, vd, vq, theta);

    m->foc_theta = bldc_wrap_2pi(theta);
    ang = (int)(m->foc_theta * 1800.0f / BLDC_PI) % 3600;
    if (ang < 0) ang += 3600;
    if (rpm_x10) *rpm_x10 = (int)(speed_rpm * 10.0f);
    if (iq_ma) *iq_ma = (int)(iq_meas * 1000.0f);
    if (angle_x10) *angle_x10 = ang;
    return 1;
}
`
