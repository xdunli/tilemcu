/*
 * bsp_riscv_soft.c - Portable software/algorithmic BSP addendum for RISC-V GCC
 * (MounRiver Studio) exports.
 *
 * Core/Src/bsp_arch.c is derived from templates/bsp_cmsis.c and provides the
 * low-level platform, AT command, GPIO/UART/I2C/SPI/PWM/ADC hooks and weak
 * bsp_hw_* hardware entry points. This file adds the pure software / simulated
 * algorithms declared in bsp_hal.h (DDS waveform, oscilloscope, power meter,
 * four-wheel car) plus the ESP-IDF style WiFi/HTTP/JSON/LVGL/Mesh API shims
 * that the generated templates call. All hardware access goes through the
 * bsp_* / bsp_hw_* hooks defined in bsp_arch.c, so a board port can override
 * those weak hooks without touching this file.
 */
#include "bsp_hal.h"
#include "bsp_model_ids.h"
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

/* Weak hardware hooks implemented in bsp_arch.c (not declared in bsp_hal.h). */
extern void bsp_hw_pwm_output(const char *timer, const char *channel, int hz, int duty);

#ifndef BSP_SOFT_WEAK
#if defined(__GNUC__)
#define BSP_SOFT_WEAK __attribute__((weak))
#else
#define BSP_SOFT_WEAK
#endif
#endif

/* ===== Small helpers ===== */
static void bsp_soft_copy(char *dst, size_t cap, const char *src)
{
    size_t n = 0;
    if (!dst || cap == 0) return;
    if (!src || !src[0]) { dst[0] = '\0'; return; }
    while (*src == ' ' || *src == '\t') ++src;
    while (*src && *src != ' ' && *src != '\t' && *src != ',' && *src != ';' && *src != '|' && n + 1 < cap) {
        char c = *src++;
        if (c >= 'a' && c <= 'z') c = (char)(c - 'a' + 'A');
        dst[n++] = c;
    }
    dst[n] = '\0';
}

static uint32_t bsp_soft_isqrt64(uint64_t x)
{
    uint64_t res = 0;
    uint64_t bit = 1ULL << 62;
    while (bit > x) bit >>= 2;
    while (bit) {
        if (x >= res + bit) {
            x -= res + bit;
            res = (res >> 1) + bit;
        } else {
            res >>= 1;
        }
        bit >>= 2;
    }
    return (uint32_t)res;
}

/* ===== DDS arbitrary waveform generator ===== */
static const int16_t bsp_soft_sin_tab[65] = {
    0, 3212, 6393, 9512, 12540, 15447, 18205, 20788, 23170, 25330, 27245, 28905, 30273, 31357, 32138, 32610,
    32767, 32610, 32138, 31357, 30273, 28905, 27245, 25330, 23170, 20788, 18205, 15447, 12540, 9512, 6393, 3212,
    0, -3212, -6393, -9512, -12540, -15447, -18205, -20788, -23170, -25330, -27245, -28905, -30273, -31357, -32138, -32610,
    -32767, -32610, -32138, -31357, -30273, -28905, -27245, -25330, -23170, -20788, -18205, -15447, -12540, -9512, -6393, -3212, 0
};

static int32_t bsp_soft_sin_phase(uint32_t phase)
{
    uint32_t idx = phase >> 26;
    int32_t frac = (int32_t)((phase >> 10) & 0xFFFFu);
    int32_t a = bsp_soft_sin_tab[idx];
    int32_t b = bsp_soft_sin_tab[idx + 1];
    return a + ((b - a) * frac) / 65536;
}

static int32_t bsp_soft_cos_phase(uint32_t phase)
{
    return bsp_soft_sin_phase(phase + 0x40000000u);
}

static uint32_t bsp_soft_phase_from_deg(int deg)
{
    deg = ((deg % 360) + 360) % 360;
    return (uint32_t)(((uint64_t)(uint32_t)deg << 32) / 360u);
}

static int bsp_soft_wave_on = 0;
static uint32_t bsp_soft_wave_period = 50;
static uint32_t bsp_soft_wave_phase = 0;
static uint32_t bsp_soft_wave_step = 0;
static int bsp_soft_wave_kind = 0;
static int bsp_soft_wave_harm = 5;
static int bsp_soft_wave_amp = 80;
static int bsp_soft_wave_bias = 50;
static int bsp_soft_wave_carrier = 20000;
static int bsp_soft_wave_fcos[16];
static int bsp_soft_wave_fsin[16];
static char bsp_soft_wave_timer[12];
static char bsp_soft_wave_channel[8];

static int32_t bsp_soft_wave_sample(uint32_t phase)
{
    int64_t val = 0;
    int n;
    if (bsp_soft_wave_kind == 0) {
        val = bsp_soft_sin_phase(phase);
    } else if (bsp_soft_wave_kind == 1) {
        val = bsp_soft_cos_phase(phase);
    } else if (bsp_soft_wave_kind == 2) {
        val = (phase < 0x80000000u) ? 32767 : -32767;
    } else if (bsp_soft_wave_kind == 3) {
        if (phase < 0x40000000u) val = (int32_t)(phase >> 15);
        else if (phase < 0x80000000u) val = (int32_t)((0x80000000u - phase) >> 15);
        else if (phase < 0xC0000000u) val = -(int32_t)((phase - 0x80000000u) >> 15);
        else val = -(int32_t)((0xFFFFFFFFu - phase) >> 15);
    } else if (bsp_soft_wave_kind == 4) {
        val = (int32_t)(phase >> 16) - 32767;
    } else if (bsp_soft_wave_kind == 5) {
        for (n = 1; n <= bsp_soft_wave_harm; n += 2) {
            int32_t s = bsp_soft_sin_phase((uint32_t)n * phase);
            val += (int64_t)(41721L / n) * s / 32767;
        }
    } else if (bsp_soft_wave_kind == 6) {
        for (n = 1; n <= bsp_soft_wave_harm; n += 2) {
            int32_t c = 26554 / (n * n);
            int32_t s;
            if (((n - 1) / 2) & 1) c = -c;
            s = bsp_soft_sin_phase((uint32_t)n * phase);
            val += (int64_t)c * s / 32767;
        }
    } else if (bsp_soft_wave_kind == 7) {
        for (n = 1; n <= bsp_soft_wave_harm; n++) {
            int32_t c = 20860 / n;
            int32_t s;
            if ((n & 1) == 0) c = -c;
            s = bsp_soft_sin_phase((uint32_t)n * phase);
            val += (int64_t)c * s / 32767;
        }
    } else {
        for (n = 1; n < 16; n++) {
            int32_t s = bsp_soft_sin_phase((uint32_t)n * phase);
            int32_t c = bsp_soft_cos_phase((uint32_t)n * phase);
            val += (int64_t)c * bsp_soft_wave_fcos[n] / 1000;
            val += (int64_t)s * bsp_soft_wave_fsin[n] / 1000;
        }
    }
    if (val > 32767) val = 32767;
    if (val < -32767) val = -32767;
    return (int32_t)val;
}

static uint32_t bsp_soft_wave_duty(void)
{
    int32_t raw = bsp_soft_wave_sample(bsp_soft_wave_phase);
    int64_t duty_q15 = (int64_t)bsp_soft_wave_bias * 32767 / 100
                     + (int64_t)raw * bsp_soft_wave_amp * 16384 / (100 * 32767);
    if (duty_q15 < 0) duty_q15 = 0;
    if (duty_q15 > 32767) duty_q15 = 32767;
    return (uint32_t)(duty_q15 * 100 / 32767);
}

void bsp_pwm_update(const char *timer, const char *channel, const char *pin, int hz, int duty)
{
    bsp_pwm_output(timer, channel, pin, hz, duty);
}

void bsp_pwm_stop(const char *timer, const char *channel)
{
    bsp_hw_pwm_output(timer, channel, 0, 0);
}

void bsp_wave_start(const char *timer, const char *channel, const char *pin,
                    int kind, int freq_hz, int carrier_hz, int harmonics,
                    int amp_pct, int bias_pct, int phase_deg)
{
    if (carrier_hz < 1000) carrier_hz = 1000;
    if (carrier_hz > 200000) carrier_hz = 200000;
    if (freq_hz < 1) freq_hz = 100;
    if (freq_hz * 2 > carrier_hz) freq_hz = carrier_hz / 2;
    if (harmonics < 1) harmonics = 1;
    if (harmonics > 15) harmonics = 15;
    if (amp_pct < 0) amp_pct = 0;
    if (amp_pct > 100) amp_pct = 100;
    if (bias_pct < 0) bias_pct = 0;
    if (bias_pct > 100) bias_pct = 100;
    bsp_soft_wave_kind = kind;
    bsp_soft_wave_harm = harmonics;
    bsp_soft_wave_amp = amp_pct;
    bsp_soft_wave_bias = bias_pct;
    bsp_soft_wave_carrier = carrier_hz;
    bsp_soft_wave_period = 1000000u / (uint32_t)carrier_hz;
    if (bsp_soft_wave_period < 2) bsp_soft_wave_period = 2;
    bsp_soft_copy(bsp_soft_wave_timer, sizeof(bsp_soft_wave_timer), timer);
    bsp_soft_copy(bsp_soft_wave_channel, sizeof(bsp_soft_wave_channel), channel);
    bsp_soft_wave_step = (uint32_t)(((uint64_t)(uint32_t)freq_hz << 32) / 1000u);
    if (bsp_soft_wave_step == 0) bsp_soft_wave_step = 1;
    bsp_soft_wave_phase = bsp_soft_phase_from_deg(phase_deg);
    bsp_soft_wave_on = 1;
    bsp_hw_pwm_output(bsp_soft_wave_timer, bsp_soft_wave_channel,
                      (int)carrier_hz, (int)bsp_soft_wave_duty());
}

void bsp_wave_update(int freq_hz, int amp_pct, int bias_pct, int phase_deg)
{
    if (freq_hz < 1) freq_hz = 1;
    if (bsp_soft_wave_carrier > 0 && freq_hz * 2 > bsp_soft_wave_carrier) {
        freq_hz = bsp_soft_wave_carrier / 2;
    }
    if (amp_pct < 0) amp_pct = 0;
    if (amp_pct > 100) amp_pct = 100;
    if (bias_pct < 0) bias_pct = 0;
    if (bias_pct > 100) bias_pct = 100;
    bsp_soft_wave_amp = amp_pct;
    bsp_soft_wave_bias = bias_pct;
    if (bsp_soft_wave_carrier > 0) {
        bsp_soft_wave_step = (uint32_t)(((uint64_t)(uint32_t)freq_hz << 32) / 1000u);
        if (bsp_soft_wave_step == 0) bsp_soft_wave_step = 1;
    }
    if (bsp_soft_wave_on) {
        bsp_soft_wave_phase = bsp_soft_phase_from_deg(phase_deg);
        bsp_hw_pwm_output(bsp_soft_wave_timer, bsp_soft_wave_channel,
                          bsp_soft_wave_carrier, (int)bsp_soft_wave_duty());
    }
}

void bsp_wave_stop(void)
{
    if (bsp_soft_wave_on) {
        bsp_pwm_stop(bsp_soft_wave_timer, bsp_soft_wave_channel);
    }
    bsp_soft_wave_on = 0;
}

/* Called from bsp_arch_tick_irq / bsp_delay_ms (arch_support.go). */
BSP_SOFT_WEAK void bsp_wave_tick_hook(void)
{
    if (!bsp_soft_wave_on) return;
    bsp_soft_wave_phase += bsp_soft_wave_step;
    bsp_hw_pwm_output(bsp_soft_wave_timer, bsp_soft_wave_channel,
                      bsp_soft_wave_carrier, (int)bsp_soft_wave_duty());
}

void bsp_fourier_set_coeff(int harmonic, int cos_x1000, int sin_x1000)
{
    if (harmonic >= 1 && harmonic < 16) {
        bsp_soft_wave_fcos[harmonic] = cos_x1000;
        bsp_soft_wave_fsin[harmonic] = sin_x1000;
    }
}

/* ===== Four-wheel car ===== */
static char bsp_soft_car_pwm[4][8];
static char bsp_soft_car_in1[4][8];
static char bsp_soft_car_in2[4][8];
static char bsp_soft_car_en[8];
static int bsp_soft_car_inited = 0;
static int bsp_soft_car_ver = 0;
static int bsp_soft_car_arr = 1000;

void bsp_car_init(const char *pwm1, const char *pwm2, const char *pwm3, const char *pwm4,
                  const char *in1_1, const char *in2_1, const char *in1_2, const char *in2_2,
                  const char *in1_3, const char *in2_3, const char *in1_4, const char *in2_4,
                  const char *en, int hz)
{
    const char *pwms[4] = {pwm1, pwm2, pwm3, pwm4};
    const char *in1s[4] = {in1_1, in1_2, in1_3, in1_4};
    const char *in2s[4] = {in2_1, in2_2, in2_3, in2_4};
    int i;
    if (hz <= 0) hz = 1000;
    bsp_soft_car_arr = 1000000 / hz;
    if (bsp_soft_car_arr < 1) bsp_soft_car_arr = 1;
    if (bsp_soft_car_arr > 65535) bsp_soft_car_arr = 65535;
    {
        static const char *const car_chs[4] = {"CH1", "CH2", "CH3", "CH4"};
        for (i = 0; i < 4; ++i) {
            bsp_soft_copy(bsp_soft_car_pwm[i], sizeof(bsp_soft_car_pwm[i]), pwms[i]);
            bsp_soft_copy(bsp_soft_car_in1[i], sizeof(bsp_soft_car_in1[i]), in1s[i]);
            bsp_soft_copy(bsp_soft_car_in2[i], sizeof(bsp_soft_car_in2[i]), in2s[i]);
            bsp_gpio_init(bsp_soft_car_in1[i], BSP_GPIO_OUT_PP);
            bsp_gpio_write(bsp_soft_car_in1[i], 0);
            bsp_gpio_init(bsp_soft_car_in2[i], BSP_GPIO_OUT_PP);
            bsp_gpio_write(bsp_soft_car_in2[i], 0);
            bsp_pwm_output("TIM2", car_chs[i], bsp_soft_car_pwm[i], hz, 0);
        }
    }
    bsp_soft_copy(bsp_soft_car_en, sizeof(bsp_soft_car_en), en);
    if (bsp_soft_car_en[0]) {
        bsp_gpio_init(bsp_soft_car_en, BSP_GPIO_OUT_PP);
        bsp_gpio_write(bsp_soft_car_en, 1);
    }
    bsp_soft_car_ver = 0;
    bsp_soft_car_inited = 1;
}

void bsp_car_set_motor(int motor, int speed)
{
    static const char *const car_chs[4] = {"CH1", "CH2", "CH3", "CH4"};
    int pwm;
    if (!bsp_soft_car_inited || motor < 0 || motor > 3) return;
    if (speed > 1000) speed = 1000;
    if (speed < -1000) speed = -1000;
    if (speed == 0) {
        bsp_gpio_write(bsp_soft_car_in1[motor], 0);
        bsp_gpio_write(bsp_soft_car_in2[motor], 0);
        bsp_pwm_output("TIM2", car_chs[motor], bsp_soft_car_pwm[motor], 1000, 0);
        return;
    }
    if (speed > 0) {
        pwm = speed;
        bsp_gpio_write(bsp_soft_car_in1[motor], 1);
        bsp_gpio_write(bsp_soft_car_in2[motor], 0);
    } else {
        pwm = -speed;
        bsp_gpio_write(bsp_soft_car_in1[motor], 0);
        bsp_gpio_write(bsp_soft_car_in2[motor], 1);
    }
    if (pwm > bsp_soft_car_arr) pwm = bsp_soft_car_arr;
    bsp_pwm_output("TIM2", car_chs[motor], bsp_soft_car_pwm[motor], 1000,
                   (int)((int64_t)pwm * 100 / bsp_soft_car_arr));
}

void bsp_car_move(int action, int speed)
{
    switch (action) {
    case 1: /* forward: right side reversed, left side forward */
        bsp_car_set_motor(0, -speed);
        bsp_car_set_motor(1, -speed);
        bsp_car_set_motor(2, speed);
        bsp_car_set_motor(3, speed);
        break;
    case 2: /* backward */
        bsp_car_set_motor(0, speed);
        bsp_car_set_motor(1, speed);
        bsp_car_set_motor(2, -speed);
        bsp_car_set_motor(3, -speed);
        break;
    case 3: /* left */
        bsp_car_set_motor(0, -speed);
        bsp_car_set_motor(1, -speed);
        bsp_car_set_motor(2, -speed);
        bsp_car_set_motor(3, -speed);
        break;
    case 4: /* right */
        bsp_car_set_motor(0, speed);
        bsp_car_set_motor(1, speed);
        bsp_car_set_motor(2, speed);
        bsp_car_set_motor(3, speed);
        break;
    default: /* stop */
        bsp_car_set_motor(0, 0);
        bsp_car_set_motor(1, 0);
        bsp_car_set_motor(2, 0);
        bsp_car_set_motor(3, 0);
        break;
    }
}

void bsp_car_flash_led(const char *pin, int times, int ms)
{
    int i;
    if (!pin || !pin[0]) return;
    if (times < 0) times = 0;
    if (ms <= 0) ms = 150;
    for (i = 0; i < times; ++i) {
        bsp_gpio_write(pin, 1);
        bsp_delay_ms((unsigned)ms);
        bsp_gpio_write(pin, 0);
        bsp_delay_ms((unsigned)ms);
    }
}

void bsp_car_avoidance(int distance_cm, int threshold, int forward_speed, int backward_speed, const char *led_pin)
{
    if (distance_cm > 0 && distance_cm < threshold) {
        bsp_car_move(0, 0);
        bsp_delay_ms(2000);
        bsp_car_move(2, backward_speed);
        bsp_delay_ms(500);
        return;
    }
    bsp_car_move(1, forward_speed);
    bsp_delay_ms(500);
    switch (bsp_soft_car_ver) {
    case 0:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 1);
        bsp_car_move(1, forward_speed);
        bsp_delay_ms(500);
        bsp_soft_car_ver = 1;
        break;
    case 1:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 0);
        bsp_car_move(3, forward_speed);
        bsp_delay_ms(500);
        bsp_soft_car_ver = 2;
        break;
    case 2:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 1);
        bsp_car_move(1, forward_speed);
        bsp_delay_ms(500);
        bsp_soft_car_ver = 3;
        break;
    case 3:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 0);
        bsp_car_move(4, forward_speed);
        bsp_delay_ms(500);
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 1);
        bsp_delay_ms(500);
        bsp_soft_car_ver = 4;
        break;
    case 4:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 0);
        bsp_car_move(1, forward_speed);
        bsp_delay_ms(500);
        bsp_soft_car_ver = 5;
        break;
    case 5:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 1);
        bsp_car_move(3, forward_speed);
        bsp_delay_ms(500);
        bsp_soft_car_ver = 0;
        break;
    default:
        bsp_soft_car_ver = 0;
        break;
    }
}

/* ===== Oscilloscope ===== */
static uint16_t bsp_soft_scope_buf[256];
static int bsp_soft_scope_len = 0;
static int bsp_soft_scope_rate = 10000;
static int bsp_soft_scope_metrics[10];
static int32_t bsp_soft_scope_fft_mag[129];
static int bsp_soft_scope_vref_mv = 3300;
static int bsp_soft_scope_vdiv_x10 = 10;

void bsp_scope_capture(const char *instance, int channel, int count, int rate, int trigger, int level_pct)
{
    int i = 0;
    int th, prev = 0, cur = 0, found = 0;
    (void)instance;
    if (count < 16) count = 16;
    if (count > 256) count = 256;
    if (rate < 100) rate = 100;
    if (rate > 200000) rate = 200000;
    bsp_soft_scope_rate = rate;
    th = level_pct * 4095 / 100;
    if (th < 0) th = 0;
    if (th > 4095) th = 4095;
    if (trigger == 1 || trigger == 2) {
        unsigned guard = 0;
        prev = bsp_adc_read("ADC1", channel);
        while (guard++ < 2000U) {
            cur = bsp_adc_read("ADC1", channel);
            if ((trigger == 1 && prev <= th && cur > th) || (trigger == 2 && prev >= th && cur < th)) {
                found = 1;
                break;
            }
            prev = cur;
        }
        if (found) {
            bsp_soft_scope_buf[0] = (uint16_t)(cur < 0 ? 0 : (cur > 4095 ? 4095 : cur));
            i = 1;
        }
    }
    for (; i < count; i++) {
        int val = bsp_adc_read("ADC1", channel);
        if (val < 0) val = 0;
        if (val > 4095) val = 4095;
        bsp_soft_scope_buf[i] = (uint16_t)val;
    }
    bsp_soft_scope_len = count;
}

void bsp_scope_measure(int vref_mv, int vdiv_x10)
{
    int i, n;
    int minv = 4095, maxv = 0;
    int64_t sum = 0;
    uint64_t sumsq = 0;
    int64_t scale_num, den;
    int threshold;
    int rises = 0, first_rise = -1, last_rise = -1;
    int prev_high, high_count = 0;
    if (vref_mv <= 0) vref_mv = 3300;
    if (vdiv_x10 <= 0) vdiv_x10 = 10;
    bsp_soft_scope_vref_mv = vref_mv;
    bsp_soft_scope_vdiv_x10 = vdiv_x10;
    n = bsp_soft_scope_len;
    for (i = 0; i < 10; i++) bsp_soft_scope_metrics[i] = 0;
    if (n <= 0) return;
    for (i = 0; i < n; i++) {
        int v = bsp_soft_scope_buf[i];
        if (v < minv) minv = v;
        if (v > maxv) maxv = v;
        sum += v;
        sumsq += (uint64_t)((uint32_t)v * (uint32_t)v);
    }
    scale_num = (int64_t)vref_mv * vdiv_x10;
    den = 40950;
    bsp_soft_scope_metrics[0] = (int)((int64_t)(maxv - minv) * scale_num / den);
    bsp_soft_scope_metrics[1] = (int)((int64_t)bsp_soft_isqrt64(sumsq / (uint64_t)n) * scale_num / den);
    bsp_soft_scope_metrics[2] = (int)((sum / n) * scale_num / den);
    bsp_soft_scope_metrics[3] = (int)((int64_t)maxv * scale_num / den);
    bsp_soft_scope_metrics[4] = (int)((int64_t)minv * scale_num / den);
    if (maxv > minv) {
        threshold = (minv + maxv) / 2;
        prev_high = (bsp_soft_scope_buf[0] >= threshold) ? 1 : 0;
        for (i = 0; i < n; i++) {
            int hi = (bsp_soft_scope_buf[i] >= threshold) ? 1 : 0;
            if (hi) high_count++;
            if (!prev_high && hi) {
                rises++;
                if (first_rise < 0) first_rise = i;
                last_rise = i;
            }
            prev_high = hi;
        }
        if (rises >= 2 && last_rise > first_rise) {
            int span = last_rise - first_rise;
            int high_in = 0;
            bsp_soft_scope_metrics[5] = (int)((int64_t)(rises - 1) * bsp_soft_scope_rate / span);
            for (i = first_rise; i < last_rise; i++) {
                if (bsp_soft_scope_buf[i] >= threshold) high_in++;
            }
            bsp_soft_scope_metrics[6] = high_in * 1000 / span;
        } else if (rises == 1) {
            bsp_soft_scope_metrics[6] = high_count * 1000 / n;
        }
    }
}

void bsp_scope_fft(int rate)
{
    int n, k, i, max_k = 0;
    int64_t mean = 0;
    uint64_t max_mag2 = 0;
    uint64_t fund_mag = 0;
    uint64_t harm_sq = 0;
    uint64_t amp_milli;
    int thd_milli = 0;
    if (rate <= 0) rate = bsp_soft_scope_rate;
    n = bsp_soft_scope_len;
    bsp_soft_scope_metrics[7] = 0;
    bsp_soft_scope_metrics[8] = 0;
    bsp_soft_scope_metrics[9] = 0;
    if (n < 16) return;
    for (i = 0; i < n; i++) mean += bsp_soft_scope_buf[i];
    mean /= n;
    for (k = 0; k <= n / 2; k++) bsp_soft_scope_fft_mag[k] = 0;
    for (k = 1; k <= n / 2; k++) {
        int64_t re = 0, im = 0;
        uint64_t mag2, mag;
        for (i = 0; i < n; i++) {
            uint32_t phase = (uint32_t)((((uint64_t)(uint32_t)k * (uint64_t)(uint32_t)i) << 32) / (uint64_t)(uint32_t)n);
            int32_t s = bsp_soft_sin_phase(phase);
            int32_t c = bsp_soft_cos_phase(phase);
            int32_t x = (int32_t)bsp_soft_scope_buf[i] - (int32_t)mean;
            re += (int64_t)x * c;
            im += (int64_t)x * s;
        }
        mag2 = (uint64_t)re * (uint64_t)re + (uint64_t)im * (uint64_t)im;
        mag = (uint64_t)bsp_soft_isqrt64(mag2);
        bsp_soft_scope_fft_mag[k] = (int32_t)mag;
        if (mag2 > max_mag2) {
            max_mag2 = mag2;
            max_k = k;
            fund_mag = mag;
        }
    }
    if (max_k > 0) {
        bsp_soft_scope_metrics[7] = (int)((int64_t)max_k * rate / n);
        amp_milli = (uint64_t)((uint64_t)fund_mag * 2000ULL / (uint64_t)n);
        bsp_soft_scope_metrics[8] = (int)((int64_t)amp_milli * bsp_soft_scope_vref_mv * bsp_soft_scope_vdiv_x10 / 40950000LL);
        for (k = 2; k <= 5; k++) {
            int kk = max_k * k;
            if (kk <= n / 2) {
                uint64_t m = (uint64_t)(bsp_soft_scope_fft_mag[kk] < 0 ? -bsp_soft_scope_fft_mag[kk] : bsp_soft_scope_fft_mag[kk]);
                harm_sq += m * m;
            }
        }
        if (fund_mag > 0) thd_milli = (int)(bsp_soft_isqrt64(harm_sq) * 1000ULL / fund_mag);
        bsp_soft_scope_metrics[9] = thd_milli;
    }
}

int bsp_scope_metric(int metric)
{
    if (metric < 0 || metric >= 10) return 0;
    return bsp_soft_scope_metrics[metric];
}

void bsp_scope_render_bitmap(uint8_t *buf, int w, int h)
{
    int bytes, x, y, n, minv = 4095, maxv = 0;
    int prev_y = -1;
    if (!buf || w <= 0 || h <= 0) return;
    bytes = (w + 7) / 8;
    memset(buf, 0, (size_t)bytes * (size_t)h);
    n = bsp_soft_scope_len;
    if (n < 2) return;
    if (w == 1) return;
    for (x = 0; x < n; x++) {
        int v = bsp_soft_scope_buf[x];
        if (v < minv) minv = v;
        if (v > maxv) maxv = v;
    }
    if (maxv <= minv) maxv = minv + 1;
    for (x = 0; x < w; x++) {
        int idx = (int)((int64_t)x * (n - 1) / (w - 1));
        int v = bsp_soft_scope_buf[idx];
        int py = h - 1 - (int)((int64_t)(v - minv) * (h - 1) / (maxv - minv));
        int y0 = prev_y < 0 ? py : (prev_y < py ? prev_y : py);
        int y1 = prev_y < 0 ? py : (prev_y > py ? prev_y : py);
        if (py < 0) py = 0;
        if (py >= h) py = h - 1;
        y0 = y0 < 0 ? 0 : (y0 >= h ? h - 1 : y0);
        y1 = y1 < 0 ? 0 : (y1 >= h ? h - 1 : y1);
        for (y = y0; y <= y1; y++) {
            buf[y * bytes + (x >> 3)] |= (uint8_t)(0x80u >> (x & 7));
        }
        prev_y = py;
    }
}

void bsp_scope_uart_dump(const char *instance, int max_points)
{
    int i, n = bsp_soft_scope_len;
    char line[16];
    if (max_points <= 0 || max_points > n) max_points = n;
    for (i = 0; i < max_points; i++) {
        snprintf(line, sizeof(line), "%d\r\n", (int)bsp_soft_scope_buf[i]);
        bsp_uart_send(instance, line);
    }
}

/* ===== Power meter ===== */
static int bsp_soft_power_vch = 0;
static int bsp_soft_power_ich = 1;
static int bsp_soft_power_vref_mv = 3300;
static int bsp_soft_power_vdiv_x10 = 10;
static int bsp_soft_power_mv_per_a = 100;
static int bsp_soft_power_izero_pct = 0;
static int bsp_soft_power_samples = 128;
static int bsp_soft_power_rate = 2000;
static int bsp_soft_power_metrics[7];
static int64_t bsp_soft_power_energy_mj = 0;
static uint32_t bsp_soft_power_last_ms = 0;
static uint16_t bsp_soft_power_vbuf[256];

void bsp_power_init(int v_ch, int i_ch, int vref_mv, int vdiv_x10, int mv_per_a, int i_zero_pct, int samples, int rate)
{
    bsp_soft_power_vch = v_ch < 0 ? 0 : (v_ch > 9 ? 9 : v_ch);
    bsp_soft_power_ich = i_ch < 0 ? 0 : (i_ch > 9 ? 9 : i_ch);
    bsp_soft_power_vref_mv = vref_mv > 0 ? vref_mv : 3300;
    bsp_soft_power_vdiv_x10 = vdiv_x10 > 0 ? vdiv_x10 : 10;
    bsp_soft_power_mv_per_a = mv_per_a > 0 ? mv_per_a : 100;
    bsp_soft_power_izero_pct = i_zero_pct < 0 ? 0 : (i_zero_pct > 100 ? 100 : i_zero_pct);
    bsp_soft_power_samples = samples < 16 ? 16 : (samples > 256 ? 256 : samples);
    bsp_soft_power_rate = rate > 0 ? rate : 2000;
    bsp_power_reset();
}

void bsp_power_reset(void)
{
    bsp_soft_power_energy_mj = 0;
    bsp_soft_power_last_ms = 0;
    memset(bsp_soft_power_metrics, 0, sizeof(bsp_soft_power_metrics));
}

void bsp_power_measure(void)
{
    int i, n = bsp_soft_power_samples;
    int zero = bsp_soft_power_izero_pct * 4095 / 100;
    int minv = 4095, maxv = 0;
    uint64_t sumv2 = 0, sumi2 = 0;
    int64_t sumvi = 0;
    uint64_t v_rms_raw, i_rms_raw;
    int64_t vrms_mv, irms_ma, p_mw, s_mva;
    uint32_t now;
    if (n < 16) n = 16;
    if (n > 256) n = 256;
    for (i = 0; i < n; i++) {
        int rv = bsp_adc_read("ADC1", bsp_soft_power_vch);
        int ri = bsp_adc_read("ADC1", bsp_soft_power_ich) - zero;
        if (rv < 0) rv = 0;
        if (rv > 4095) rv = 4095;
        bsp_soft_power_vbuf[i] = (uint16_t)rv;
        if (rv < minv) minv = rv;
        if (rv > maxv) maxv = rv;
        sumv2 += (uint64_t)((uint32_t)rv * (uint32_t)rv);
        sumi2 += (uint64_t)((int64_t)ri * (int64_t)ri);
        sumvi += (int64_t)rv * (int64_t)ri;
    }
    v_rms_raw = (uint64_t)bsp_soft_isqrt64(sumv2 / (uint64_t)n);
    i_rms_raw = (uint64_t)bsp_soft_isqrt64(sumi2 / (uint64_t)n);
    vrms_mv = (int64_t)v_rms_raw * bsp_soft_power_vref_mv * bsp_soft_power_vdiv_x10 / 40950LL;
    irms_ma = (int64_t)i_rms_raw * bsp_soft_power_vref_mv * 1000LL / (4095LL * bsp_soft_power_mv_per_a);
    p_mw = sumvi / n;
    p_mw = p_mw * (int64_t)bsp_soft_power_vref_mv * bsp_soft_power_vdiv_x10 / 40950LL;
    p_mw = p_mw * (int64_t)bsp_soft_power_vref_mv * 1000LL / (4095LL * bsp_soft_power_mv_per_a);
    p_mw /= 1000LL;
    s_mva = vrms_mv * irms_ma / 1000LL;
    bsp_soft_power_metrics[0] = (int)vrms_mv;
    bsp_soft_power_metrics[1] = (int)irms_ma;
    bsp_soft_power_metrics[2] = (int)p_mw;
    bsp_soft_power_metrics[3] = (int)s_mva;
    bsp_soft_power_metrics[4] = s_mva > 0 ? (int)(p_mw * 1000LL / s_mva) : 0;
    if (bsp_soft_power_metrics[4] < 0) bsp_soft_power_metrics[4] = 0;
    if (bsp_soft_power_metrics[4] > 1000) bsp_soft_power_metrics[4] = 1000;
    bsp_soft_power_metrics[6] = 0;
    if (maxv - minv > 30) {
        int th = (minv + maxv) / 2;
        int prev_hi = (bsp_soft_power_vbuf[0] >= th);
        int rises = 0, first_rise = -1, last_rise = -1;
        for (i = 0; i < n; i++) {
            int hi = (bsp_soft_power_vbuf[i] >= th);
            if (!prev_hi && hi) {
                rises++;
                if (first_rise < 0) first_rise = i;
                last_rise = i;
            }
            prev_hi = hi;
        }
        if (rises >= 2 && last_rise > first_rise) {
            bsp_soft_power_metrics[6] = (int)((int64_t)(rises - 1) * bsp_soft_power_rate / (last_rise - first_rise));
        }
    }
    now = bsp_millis();
    if (bsp_soft_power_last_ms != 0 && now > bsp_soft_power_last_ms) {
        bsp_soft_power_energy_mj += p_mw * (int64_t)(now - bsp_soft_power_last_ms) / 1000LL;
    } else {
        int64_t window_ms = (int64_t)n * 1000LL / (bsp_soft_power_rate > 0 ? bsp_soft_power_rate : 2000);
        bsp_soft_power_energy_mj += p_mw * window_ms / 1000LL;
    }
    bsp_soft_power_last_ms = now;
    if (bsp_soft_power_energy_mj > 2000000000LL) bsp_soft_power_energy_mj = 2000000000LL;
    bsp_soft_power_metrics[5] = (int)bsp_soft_power_energy_mj;
}

int bsp_power_metric(int metric)
{
    if (metric < 0 || metric >= 7) return 0;
    return bsp_soft_power_metrics[metric];
}

/* ===== ESP-IDF compatible software hooks (WiFi / HTTP / JSON / LVGL / Mesh) ===== */
/* Uses bsp_at_* / bsp_uart_* / bsp_gpio_* hooks so board code can wire a real
 * module; on generic RISC-V boards these remain harmless software stubs. */

int bsp_wifi_sta_connect(const char *ssid, const char *password, int timeout_ms)
{
    if (!ssid || !ssid[0]) return 0;
    return bsp_at_wifi_join("UART1", ssid, password ? password : "", timeout_ms);
}

int bsp_http_request(const char *method, const char *url, const char *body, int timeout_ms, char *response, int response_size)
{
    char cmd[192];
    int ok;
    (void)url;
    if (!response || response_size <= 1) return 0;
    response[0] = '\0';
    snprintf(cmd, sizeof(cmd), "AT+HTTP=%s,%s\r\n", method && method[0] ? method : "GET", body ? body : "");
    ok = bsp_at_command("UART1", cmd, "", timeout_ms > 0 ? timeout_ms : 1000, response, response_size);
    return ok;
}

static const char *bsp_soft_json_skip_ws(const char *p)
{
    while (p && (*p == ' ' || *p == '\t' || *p == '\r' || *p == '\n')) ++p;
    return p;
}

/* Minimal JSON path walker: "key.sub", "key[0].x", "key.0.x" (dot numeric array index). */
static const char *bsp_soft_json_skip_value(const char *p)
{
    int depth = 0;
    if (*p == '"') {
        ++p;
        while (*p && *p != '"') { if (*p == '\\' && p[1]) ++p; ++p; }
        return *p == '"' ? p + 1 : p;
    }
    while (*p && (depth > 0 || (*p != ',' && *p != '}' && *p != ']'))) {
        if (*p == '"') {
            ++p;
            while (*p && *p != '"') { if (*p == '\\' && p[1]) ++p; ++p; }
        }
        if (*p == '[' || *p == '{') ++depth;
        else if (*p == ']' || *p == '}') --depth;
        if (*p) ++p;
    }
    return p;
}

static const char *bsp_soft_json_array_at(const char *p, int index)
{
    int cur = 0;
    if (*p != '[') return NULL;
    p = bsp_soft_json_skip_ws(p + 1);
    while (*p && *p != ']') {
        const char *val = p;
        p = bsp_soft_json_skip_value(p);
        if (cur == index) return bsp_soft_json_skip_ws(val);
        ++cur;
        p = bsp_soft_json_skip_ws(*p == ',' ? p + 1 : p);
    }
    return NULL;
}

static const char *bsp_soft_json_find(const char *json, const char *path)
{
    const char *p = bsp_soft_json_skip_ws(json);
    const char *seg = path;
    char key[96];
    size_t klen = 0;
    if (!p || !seg || !*seg) return p;
    while (*seg && *seg != '.' && *seg != '[' && klen + 1 < sizeof(key)) key[klen++] = *seg++;
    key[klen] = '\0';
    if (*p == '[' && (key[0] >= '0' && key[0] <= '9')) {
        p = bsp_soft_json_array_at(p, atoi(key));
        if (!p) return NULL;
        return *seg == '.' ? bsp_soft_json_find(p, seg + 1) : p;
    }
    if (*p != '{') return NULL;
    p = bsp_soft_json_skip_ws(p + 1);
    while (*p && *p != '}') {
        size_t n = 0;
        char name[96];
        if (*p != '"') return NULL;
        p = bsp_soft_json_skip_ws(p + 1);
        while (*p && *p != '"' && n + 1 < sizeof(name)) name[n++] = *p++;
        name[n] = '\0';
        p = bsp_soft_json_skip_ws(*p == '"' ? p + 1 : p);
        if (*p == ':') p = bsp_soft_json_skip_ws(p + 1);
        if (strcmp(name, key) == 0) {
            int index = -1;
            if (*seg == '[') {
                ++seg;
                index = atoi(seg);
                while (*seg && *seg != ']') ++seg;
                if (*seg == ']') ++seg;
            }
            if (index >= 0) {
                p = bsp_soft_json_array_at(p, index);
                if (!p) return NULL;
                return *seg == '.' ? bsp_soft_json_find(p, seg + 1) : p;
            }
            /* Dotted numeric segment, e.g. results.0.location.name. */
            if (*seg == '.') {
                const char *next = seg + 1;
                size_t dlen = 0;
                while (next[dlen] >= '0' && next[dlen] <= '9') ++dlen;
                if (dlen > 0 && (next[dlen] == '\0' || next[dlen] == '.' || next[dlen] == '[')) {
                    char digits[16];
                    if (dlen >= sizeof(digits)) return NULL;
                    memcpy(digits, next, dlen);
                    digits[dlen] = '\0';
                    p = bsp_soft_json_array_at(p, atoi(digits));
                    if (!p) return NULL;
                    seg = next + dlen;
                    return *seg == '.' ? bsp_soft_json_find(p, seg + 1) : p;
                }
                return bsp_soft_json_find(p, seg + 1);
            }
            return bsp_soft_json_skip_ws(p);
        }
        p = bsp_soft_json_skip_value(p);
        p = bsp_soft_json_skip_ws(*p == ',' ? p + 1 : p);
    }
    return NULL;
}

static int bsp_soft_json_trim(char *out, const char *after, const char *until)
{
    if (after && after[0]) {
        char *pos = strstr(out, after);
        if (!pos) { out[0] = '\0'; return 0; }
        memmove(out, pos + strlen(after), strlen(pos + strlen(after)) + 1);
    }
    if (until && until[0]) {
        char *pos = strstr(out, until);
        if (pos) *pos = '\0';
    }
    return 1;
}

int bsp_json_get_string(const char *json, const char *path, char *out, int out_len, const char *after, const char *until)
{
    const char *val;
    size_t n;
    if (!out || out_len <= 0) return 0;
    out[0] = '\0';
    if (!json || !path) return 0;
    val = bsp_soft_json_find(json, path);
    if (!val) return 0;
    if (*val == '"') {
        ++val;
        n = 0;
        while (*val && *val != '"' && (size_t)(n + 1) < (size_t)out_len) {
            if (*val == '\\' && val[1]) {
                char e = val[1];
                ++val;
                if (e == 'n') out[n++] = '\n';
                else if (e == 't') out[n++] = '\t';
                else if (e == 'r') out[n++] = '\r';
                else out[n++] = e;
                ++val;
            } else {
                out[n++] = *val++;
            }
        }
        out[n] = '\0';
        return bsp_soft_json_trim(out, after, until);
    }
    n = 0;
    while (*val && *val != ',' && *val != '}' && *val != ']' && *val != ' ' &&
           *val != '\r' && *val != '\n' && (size_t)(n + 1) < (size_t)out_len) {
        out[n++] = *val++;
    }
    out[n] = '\0';
    return n > 0 ? bsp_soft_json_trim(out, after, until) : 0;
}

int bsp_json_get_number(const char *json, const char *path)
{
    char buf[32];
    if (!bsp_json_get_string(json, path, buf, (int)sizeof(buf), NULL, NULL)) return 0;
    return atoi(buf);
}

void bsp_lvgl_init(int width, int height, int spi_host, int sck, int mosi, int cs, int dc, int rst, int bl,
                   int pclk_khz, int gap_x, int gap_y, int invert, int swap_xy, int mirror_x, int mirror_y, int buf_lines)
{
    (void)width; (void)height; (void)spi_host; (void)sck; (void)mosi; (void)cs; (void)dc; (void)rst; (void)bl;
    (void)pclk_khz; (void)gap_x; (void)gap_y; (void)invert; (void)swap_xy; (void)mirror_x; (void)mirror_y; (void)buf_lines;
}

void bsp_lvgl_image_create(const char *name, const char *asset, int x, int y)
{
    (void)name; (void)asset; (void)x; (void)y;
}

void bsp_lvgl_label_create(const char *name, const char *text, int x, int y, const char *font,
                           unsigned int color, unsigned int bg_color, int bg_opa, int pad)
{
    (void)name; (void)text; (void)x; (void)y; (void)font;
    (void)color; (void)bg_color; (void)bg_opa; (void)pad;
}

void bsp_lvgl_label_set_text(const char *name, const char *text)
{
    (void)name; (void)text;
}

/* ESP-WIFI-MESH / ESP-BLE-MESH software fallbacks: maintain the same field
 * semantics (state, counters, last message) over the AT/UART weak hooks. */
static int bsp_soft_wifimesh_inited = 0;
static int bsp_soft_wifimesh_rx = 0;
static int bsp_soft_wifimesh_tx = 0;
static char bsp_soft_wifimesh_msg[256];
static char bsp_soft_wifimesh_src[16];

int bsp_wifimesh_init(const char *mesh_id, int channel, const char *router_ssid, const char *router_password,
                      const char *ap_password, int fixed_root, int max_layer, int timeout_ms)
{
    char cmd[160];
    (void)mesh_id; (void)channel; (void)ap_password; (void)fixed_root; (void)max_layer;
    snprintf(cmd, sizeof(cmd), "AT+CWJAP=\"%s\",\"%s\"\r\n",
             router_ssid ? router_ssid : "", router_password ? router_password : "");
    bsp_soft_wifimesh_inited = bsp_at_command("UART1", cmd, "OK", timeout_ms > 0 ? timeout_ms : 1000, NULL, 0);
    return bsp_soft_wifimesh_inited ? 1 : 0;
}

int bsp_wifimesh_send(const char *data, int len, int target_mode, const char *target_mac)
{
    char buf[160];
    int n = len > (int)sizeof(buf) - 1 ? (int)sizeof(buf) - 1 : len;
    (void)target_mode; (void)target_mac;
    if (!data || n <= 0 || !bsp_soft_wifimesh_inited) return 0;
    memcpy(buf, data, (size_t)n);
    buf[n] = '\0';
    bsp_uart_send("UART1", buf);
    bsp_soft_wifimesh_tx++;
    return 1;
}

int bsp_wifimesh_poll(void)
{
    uint8_t rx[128];
    int n;
    if (!bsp_soft_wifimesh_inited) return 0;
    n = bsp_uart_recv("UART1", rx, (int)sizeof(rx) - 1);
    if (n <= 0) return 0;
    if (n > (int)sizeof(bsp_soft_wifimesh_msg) - 1) n = (int)sizeof(bsp_soft_wifimesh_msg) - 1;
    memcpy(bsp_soft_wifimesh_msg, rx, (size_t)n);
    bsp_soft_wifimesh_msg[n] = '\0';
    bsp_soft_wifimesh_src[0] = '\0';
    bsp_soft_wifimesh_rx++;
    return 1;
}

int bsp_wifimesh_copy_msg(char *out, int out_len)
{
    int n;
    if (!out || out_len <= 0) return 0;
    n = (int)strlen(bsp_soft_wifimesh_msg);
    if (n > out_len - 1) n = out_len - 1;
    memcpy(out, bsp_soft_wifimesh_msg, (size_t)n);
    out[n] = '\0';
    return n;
}

int bsp_wifimesh_copy_src(char *out, int out_len)
{
    if (!out || out_len <= 0) return 0;
    strncpy(out, bsp_soft_wifimesh_src, (size_t)(out_len - 1));
    out[out_len - 1] = '\0';
    return (int)strlen(out);
}

int bsp_wifimesh_read(int field)
{
    if (!bsp_soft_wifimesh_inited) return 0;
    switch (field) {
    case 0: return 1; /* root */
    case 1: return 1; /* layer */
    case 2: return 1; /* connected */
    case 3: return 1; /* total nodes */
    case 4: return 1; /* routing table size */
    case 5: return bsp_soft_wifimesh_rx;
    case 6: return bsp_soft_wifimesh_tx;
    case 7: return (int)strlen(bsp_soft_wifimesh_msg);
    default: return 0;
    }
}

static int bsp_soft_ble_inited = 0;
static int bsp_soft_ble_onoff = 0;
static int bsp_soft_ble_led = -1;
static int bsp_soft_ble_rx = 0;
static int bsp_soft_ble_tx = 0;
static int bsp_soft_ble_status = 0;
static int bsp_soft_ble_valid = 0;

int bsp_ble_mesh_init(int role, const char *device_name, int led_gpio, int relay, int ttl)
{
    (void)role; (void)device_name; (void)relay; (void)ttl;
    bsp_soft_ble_led = led_gpio;
    bsp_soft_ble_inited = 1;
    return 1;
}

int bsp_ble_mesh_server_set(int onoff, int publish)
{
    if (!bsp_soft_ble_inited) return 0;
    bsp_soft_ble_onoff = onoff ? 1 : 0;
    if (bsp_soft_ble_led >= 0) {
        char led_pin[16];
        snprintf(led_pin, sizeof(led_pin), "P%c%d",
                 (char)('A' + (bsp_soft_ble_led / 16) % 8), bsp_soft_ble_led % 16);
        bsp_gpio_write(led_pin, bsp_soft_ble_onoff);
    }
    (void)publish;
    return 1;
}

int bsp_ble_mesh_client_set(int target, int onoff, int ack, int ttl)
{
    if (!bsp_soft_ble_inited) return 0;
    bsp_soft_ble_tx++;
    bsp_soft_ble_status = onoff ? 1 : 0;
    bsp_soft_ble_valid = ack ? 1 : 0;
    (void)target; (void)ttl;
    return 1;
}

int bsp_ble_mesh_read(int field)
{
    switch (field) {
    case 0: return bsp_soft_ble_inited;
    case 1: return 0x0001; /* addr */
    case 2: return 0;      /* net_idx */
    case 3: return 0;      /* app_idx */
    case 4: return bsp_soft_ble_onoff;
    case 5: return 0;      /* last_src */
    case 6: return 0;      /* last_opcode */
    case 7: return bsp_soft_ble_rx;
    case 8: return bsp_soft_ble_tx;
    case 9: return bsp_soft_ble_status;
    case 10: return bsp_soft_ble_valid;
    default: return 0;
    }
}
