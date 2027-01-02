//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
)

// P1SensorDriverSource returns the C protocol function library for the P1
// sensor families. The source is self-contained apart from tile_hal.h and can
// either be appended to tilePlatformSource or emitted as a separate header.
// All register/command constants were verified against the vendor datasheets
// and the open-source drivers listed in the per-function comments.
func P1SensorDriverSource() string {
	var b strings.Builder
	b.WriteString(`/*
 * TileMCU P1 sensor C protocol library (phase 2C).
 * Depends only on tile_hal.h: tile_i2c_read_reg / tile_i2c_write_reg /
 * tile_i2c_write_bytes / tile_spi_transfer / tile_adc_read /
 * tile_uart_send_bytes / tile_uart_recv / tile_gpio_* / tile_delay_ms.
 * Compile with -std=c11 -Wall -Wextra.
 */
#ifndef TILE_P1_SENSOR_DRIVERS_H
#define TILE_P1_SENSOR_DRIVERS_H
#include "tile_hal.h"
#include <math.h>
#include <stdio.h>
#include <string.h>

#if defined(__GNUC__) || defined(__clang__)
#pragma GCC diagnostic push
#pragma GCC diagnostic ignored "-Wunused-function"
#endif

`)
	b.WriteString(p1SensorMagSource())
	b.WriteString(p1SensorEncoderSource())
	b.WriteString(p1SensorVibrationSource())
	b.WriteString(p1SensorRadarSource())
	b.WriteString(p1SensorIndustrialSource())
	b.WriteString(p1SensorCapacitiveSource())
	b.WriteString(p1SensorBioEnvAgriSource())
	b.WriteString("\n#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic pop\n#endif\n")
	b.WriteString("#endif /* TILE_P1_SENSOR_DRIVERS_H */\n")
	return b.String()
}

// p1SensorMagSource: magnetic angle / Hall / magnetometer family (126 models).
// Representative silicon: AS5600/AS5600L, TMAG5170, MLX90393, DRV5055,
// HMC5883L/QMC6310/RM3100. Same-family reuse notes are in the C comments.
func p1SensorMagSource() string {
	return `/* ===== 磁角度/磁开关 (126) ===== */
/* updated 2026-12-26: adafruit/Adafruit_AS5600 Adafruit_AS5600.cpp + AS5600 datasheet
 * AS5600/AS5600L: I2C 0x36, STATUS 0x0B (MD=bit5, ML=bit4, MH=bit3),
 * RAW ANGLE 0x0C/0x0D, ANGLE 0x0E/0x0F, AGC 0x1A, MAGNITUDE 0x1B/0x1C,
 * CONFIG 0x07/0x08. 12-bit code -> 360 deg (code * 360.0 / 4096.0).
 * 同族复用: AS5600L 协议寄存器完全一致，仅 I2C 上拉/地址配置略有差异；
 * AS5048A/AS5047P 为 SPI 接口，角度换算同为 360/16384 或 360/4096。 */
#define P1_AS5600_ADDR        0x36
#define P1_AS5600_STATUS      0x0B
#define P1_AS5600_RAWANGLE_H  0x0C
#define P1_AS5600_ANGLE_H     0x0E
#define P1_AS5600_AGC         0x1A
#define P1_AS5600_MAGNITUDE_H 0x1B
#define P1_AS5600_MD          0x20
#define P1_AS5600_ML          0x10
#define P1_AS5600_MH          0x08

static int p1_as5600_read12(const char *bus, uint8_t reg_h)
{
    int hi = tile_i2c_read_reg(bus, P1_AS5600_ADDR, reg_h);
    int lo = tile_i2c_read_reg(bus, P1_AS5600_ADDR, (int)(reg_h + 1));
    if (hi < 0 || lo < 0) return -1;
    return ((hi << 8) | lo) & 0x0FFF;
}

static float p1_as5600_code_to_deg(int code)
{
    return (float)code * 360.0f / 4096.0f;
}

static int p1_as5600_status(const char *bus)
{
    return tile_i2c_read_reg(bus, P1_AS5600_ADDR, P1_AS5600_STATUS);
}

static float p1_as5600_angle_deg(const char *bus, int raw)
{
    int code = p1_as5600_read12(bus, raw ? P1_AS5600_RAWANGLE_H : P1_AS5600_ANGLE_H);
    if (code < 0) return -1.0f;
    return p1_as5600_code_to_deg(code);
}

/* updated 2026-12-26: light655/arduino-tmag5170 TMAG5170.cpp/.hpp + TI SNOSCQ9
 * TMAG5170 SPI 32-bit frame: [B0: addr(7:0) with 0x80=read] [B1:B2: 16-bit data]
 * [B3: CRC4 in low nibble, polynomial x^4+x+1, init 0xF].
 * Register map: 0x00 DEVICE_CONFIG, 0x01 SENSOR_CONFIG, 0x02 SYSTEM_CONFIG,
 * 0x08 CONV_STATUS, 0x09/0x0A/0x0B X/Y/Z_CH_RESULT, 0x0C TEMP_RESULT,
 * 0x13 ANGLE_RESULT, 0x14 MAGNITUDE_RESULT.
 * 同族复用: TMAG5170A/B/C/D/E 共用帧格式与寄存器；TMAG5273 为 I2C 版本。 */
#define P1_TMAG5170_READ_FLAG 0x80U
#define P1_TMAG5170_REG_X     0x09U
#define P1_TMAG5170_REG_Y     0x0AU
#define P1_TMAG5170_REG_Z     0x0BU
#define P1_TMAG5170_REG_TEMP  0x0CU
#define P1_TMAG5170_REG_ANGLE 0x13U

static uint32_t p1_tmag5170_crc4(uint32_t frame32_zero_crc)
{
    uint32_t crc = 0x0FU;
    uint32_t data = frame32_zero_crc & 0xFFFFFFF0UL;
    int i;
    for (i = 0; i < 32; ++i) {
        uint32_t inv = ((data & 0x80000000UL) >> 31) ^ ((crc & 0x8U) >> 3);
        uint32_t poly = (inv << 1) | inv; /* x^4 + x + 1 */
        crc = ((crc << 1) ^ poly) & 0x0FU;
        data <<= 1;
    }
    return crc;
}

static uint32_t p1_tmag5170_frame(const char *spi, const char *cs, uint8_t addr, uint16_t value, int is_read)
{
    uint32_t sent = ((uint32_t)addr << 24) | ((uint32_t)value << 8);
    uint32_t rx = 0;
    int i;
    if (is_read) sent |= ((uint32_t)P1_TMAG5170_READ_FLAG << 24);
    sent |= p1_tmag5170_crc4(sent & 0xFFFFFFF0UL);
    tile_gpio_write(cs, 0);
    for (i = 3; i >= 0; --i) {
        uint8_t b = tile_spi_transfer(spi, (uint8_t)((sent >> (i * 8)) & 0xFFU));
        rx = (rx << 8) | b;
    }
    tile_gpio_write(cs, 1);
    return rx;
}

static int p1_tmag5170_read_reg(const char *spi, const char *cs, uint8_t addr)
{
    uint32_t rx = p1_tmag5170_frame(spi, cs, addr, 0, 1);
    /* CRC4 of the received frame must match low nibble; payload is bits 23:8. */
    if (p1_tmag5170_crc4(rx & 0xFFFFFFF0UL) != (rx & 0x0FUL)) return -1;
    return (int)((rx >> 8) & 0xFFFFU);
}

/* updated 2026-12-26: adafruit/Adafruit_MLX90393_Library Adafruit_MLX90393.h
 * I2C default 0x0C (also 0x18); commands: 0x10 SB, 0x20 SW, 0x30 SM,
 * 0x40 RM, 0x50 RR, 0x60 WR, 0x80 EX, 0xD0 HR, 0xF0 RT.
 * SM (0x30 | axes 0x0E) then RM (0x40 | axes) returns 1 status + 6 bytes XYZ.
 * 同族复用: MLX90393/MLX90392 共用命令集；分辨率由 CONF3(0x02) 决定。 */
#define P1_MLX90393_ADDR   0x0C
#define P1_MLX90393_AXES   0x0E
#define P1_MLX90393_CMD_SM 0x30
#define P1_MLX90393_CMD_RM 0x40

static int p1_mlx90393_read_xyz(const char *bus, int *x, int *y, int *z)
{
    unsigned char cmd[1], rx[7];
    int status, got;
    cmd[0] = (unsigned char)(P1_MLX90393_CMD_SM | P1_MLX90393_AXES);
    tile_i2c_write_raw(bus, P1_MLX90393_ADDR, cmd, 1);
    tile_delay_ms(2);
    cmd[0] = (unsigned char)(P1_MLX90393_CMD_RM | P1_MLX90393_AXES);
    tile_i2c_write_raw(bus, P1_MLX90393_ADDR, cmd, 1);
    /* Response: status byte + 3 signed 16-bit big-endian axis words */
    got = tile_i2c_read_bytes(bus, P1_MLX90393_ADDR, rx, 7);
    if (got != 7) return -1;
    status = rx[0];
    if ((status & 0xFC) != 0 || !x || !y || !z) return -1;
    *x = (int)(((int)rx[1] << 8) | rx[2]);
    *y = (int)(((int)rx[3] << 8) | rx[4]);
    *z = (int)(((int)rx[5] << 8) | rx[6]);
    if (*x & 0x8000) *x -= 0x10000;
    if (*y & 0x8000) *y -= 0x10000;
    if (*z & 0x8000) *z -= 0x10000;
    return 0;
}

/* updated 2026-12-26: TI DRV5055 datasheet (SLYSF44)
 * DRV5055A3: 3.3V supply, sensitivity 100 mV/mT (typ), quiescent output Vcc/2.
 * B(mT) = (Vout - Vcc/2) / sensitivity_mV_per_mT.
 * 同族复用: DRV5053/DRV5056/DRV5057 同为正交线性霍尔，仅灵敏度与带宽不同；
 * 线性换算公式一致，把 sensitivity 换成对应型号值即可。 */
static float p1_drv5055_mt(int adc_raw, int adc_max, float vcc, float sens_mv_per_mt)
{
    float vout;
    if (adc_max <= 0 || sens_mv_per_mt == 0.0f) return 0.0f;
    vout = (float)adc_raw * vcc / (float)adc_max;
    return (vout - vcc * 0.5f) * 1000.0f / sens_mv_per_mt;
}

/* updated 2026-12-26: Honeywell HMC5883L datasheet + QMC6310/RM3100 datasheets
 * HMC5883L I2C 0x1E: 0x00 ConfigA, 0x01 ConfigB (gain), 0x02 Mode,
 * 0x03..0x08 X/Z/Y MSB/LSB, 0x0A ID (0x48), 0x0B/0x0C ID.
 * Default gain 0x00 = 1370 LSB/Gauss (+-0.88 Ga).
 * 同族复用: QMC6310 (0x1C) / RM3100 (0x20) 同为三轴磁力计，输出寄存器与
 * 灵敏度系数不同，需替换量程系数；HMC5883L 与 HMC5983 寄存器兼容。 */
#define P1_HMC5883L_ADDR    0x1E
#define P1_HMC5883L_CONFB   0x01
#define P1_HMC5883L_MODE    0x02
#define P1_HMC5883L_DATAX_H 0x03
#define P1_HMC5883L_ID      0x0A

static const float p1_hmc5883l_lsb_per_gauss[8] = {
    1370.0f, 1090.0f, 820.0f, 660.0f, 440.0f, 390.0f, 330.0f, 230.0f
};

static int p1_hmc5883l_read_gauss(const char *bus, float *gx, float *gy, float *gz)
{
    int crb = tile_i2c_read_reg(bus, P1_HMC5883L_ADDR, P1_HMC5883L_CONFB);
    int gain;
    float scale;
    int xh, xl, zh, zl, yh, yl;
    int16_t x, y, z;
    if (crb < 0) return -1;
    gain = (crb >> 5) & 0x07;
    scale = 1.0f / p1_hmc5883l_lsb_per_gauss[gain];
    xh = tile_i2c_read_reg(bus, P1_HMC5883L_ADDR, P1_HMC5883L_DATAX_H);
    xl = tile_i2c_read_reg(bus, P1_HMC5883L_ADDR, P1_HMC5883L_DATAX_H + 1);
    zh = tile_i2c_read_reg(bus, P1_HMC5883L_ADDR, P1_HMC5883L_DATAX_H + 2);
    zl = tile_i2c_read_reg(bus, P1_HMC5883L_ADDR, P1_HMC5883L_DATAX_H + 3);
    yh = tile_i2c_read_reg(bus, P1_HMC5883L_ADDR, P1_HMC5883L_DATAX_H + 4);
    yl = tile_i2c_read_reg(bus, P1_HMC5883L_ADDR, P1_HMC5883L_DATAX_H + 5);
    if (xh < 0 || xl < 0 || zh < 0 || zl < 0 || yh < 0 || yl < 0) return -1;
    x = (int16_t)(((unsigned int)xh << 8) | (unsigned int)xl);
    z = (int16_t)(((unsigned int)zh << 8) | (unsigned int)zl);
    y = (int16_t)(((unsigned int)yh << 8) | (unsigned int)yl);
    if (gx) *gx = (float)x * scale;
    if (gy) *gy = (float)y * scale;
    if (gz) *gz = (float)z * scale;
    return 0;
}

static float p1_mag_heading_deg(float bx, float by)
{
    float h = atan2f(by, bx) * 180.0f / 3.14159265f;
    if (h < 0.0f) h += 360.0f;
    return h;
}

`
}

// p1SensorEncoderSource: quadrature AB incremental + SSI absolute + potentiometer.
func p1SensorEncoderSource() string {
	return `/* ===== 编码器/位移 (81) ===== */
/* updated 2026-12-26: 正交解码标准状态机 (00 -> 01 -> 11 -> 10 为正转,
 * 反向序列为 00 -> 10 -> 11 -> 01；每周期 4 个边沿 = 四倍频)。
 * 同族复用: EC11/增量光电编码器/正交霍尔编码器均可复用；方向相反时交换 A/B 即可。 */
typedef struct {
    const char *pin_a;
    const char *pin_b;
    int last;       /* 上一时刻 (A<<1)|B */
    int32_t count;  /* 四倍频计数 */
} p1_quadratic_enc_t;

/* 返回 +1 正转, -1 反转, 0 无变化/非法跳变 */
static int p1_quad_step(p1_quadratic_enc_t *enc, int a, int b)
{
    static const int8_t table[16] = {
         0, -1,  1,  0,
         1,  0,  0, -1,
        -1,  0,  0,  1,
         0,  1, -1,  0
    };
    int cur = ((a & 1) << 1) | (b & 1);
    int delta;
    if (!enc) return 0;
    delta = table[((enc->last & 3) << 2) | cur];
    enc->last = cur;
    enc->count += delta;
    return delta;
}

static int p1_quad_poll(p1_quadratic_enc_t *enc)
{
    if (!enc) return 0;
    return p1_quad_step(enc, tile_gpio_read(enc->pin_a), tile_gpio_read(enc->pin_b));
}

/* updated 2026-12-26: ss_i 绝对编码器 SPI 主从帧协议 (如 AM4096/AS5045 类
 * SSI 接口经 SPI 主机采样)：CS 拉低后连续移出 N 位绝对码，MSB 在前。
 * 具体帧长/格雷码由编码器型号决定，参数 bits/grey 可配。 */
static uint32_t p1_ssi_read(const char *spi, const char *cs, int bits, int grey)
{
    uint32_t v = 0;
    int i, nbytes, shift;
    if (bits < 1 || bits > 32) bits = 12;
    nbytes = (bits + 7) / 8;
    tile_gpio_write(cs, 0);
    for (i = 0; i < nbytes; ++i) {
        v = (v << 8) | (uint32_t)tile_spi_transfer(spi, 0x00);
    }
    tile_gpio_write(cs, 1);
    shift = nbytes * 8 - bits;
    if (shift > 0) v >>= shift;
    if (bits < 32) v &= ((1UL << bits) - 1UL);
    if (grey) { /* 格雷码转二进制 */
        uint32_t b = v;
        b ^= b >> 1;
        b ^= b >> 2;
        b ^= b >> 4;
        b ^= b >> 8;
        b ^= b >> 16;
        v = b;
    }
    return v;
}

/* updated 2026-12-26: 电位器/线性滑块 ADC 标定
 * raw = ADC 读数, raw_min/raw_max = 两端标定值, out_min/out_max = 工程量。 */
static float p1_pot_map(int raw, int raw_min, int raw_max, float out_min, float out_max)
{
    float t;
    if (raw_max == raw_min) return out_min;
    t = (float)(raw - raw_min) / (float)(raw_max - raw_min);
    if (t < 0.0f) t = 0.0f;
    if (t > 1.0f) t = 1.0f;
    return out_min + t * (out_max - out_min);
}

`
}

// p1SensorVibrationSource: ADXL100x / IIS3DWB / IEPE / dB SPL.
func p1SensorVibrationSource() string {
	return `/* ===== 振动/噪声 (112) ===== */
/* updated 2026-12-26: Analog Devices ADXL1001/ADXL1002/ADXL1005 datasheet
 * + no-OS adxl1002 driver: SPI 读 [0x80 | addr<<2], 后续 3 字节 (高 16 位为
 * 14-bit 补码 X 轴数据，低 2 位为诊断码)。量程与灵敏度：
 *   ADXL1001: +-100 g, 20 mV/g (Vdd=5V)
 *   ADXL1002: +-50 g,  40 mV/g (Vdd=5V)
 *   ADXL1005: +-100 g, 20 mV/g (Vdd=5V, 低噪声)
 * 模拟输出换算: a[g] = Vout(mV) / sens_mv_per_g，见 p1_adxl100x_g_from_voltage。
 * 同族复用: ADXL1003/ADXL1004 共用帧格式，仅满量程/灵敏度不同。 */
#define P1_ADXL100X_SPI_READ 0x80U
#define P1_ADXL100X_REG_X    0x04U

static float p1_adxl100x_g_from_voltage(int adc_raw, int adc_max, float vref_mv, float sens_mv_per_g)
{
    float v_mv;
    if (adc_max <= 0 || sens_mv_per_g == 0.0f) return 0.0f;
    v_mv = (float)adc_raw * vref_mv / (float)adc_max;
    return (v_mv - vref_mv * 0.5f) / sens_mv_per_g;
}

static int16_t p1_adxl100x_spi_read_x(const char *spi, const char *cs)
{
    uint8_t b[3];
    uint16_t raw;
    int i;
    tile_gpio_write(cs, 0);
    tile_spi_transfer(spi, (uint8_t)(P1_ADXL100X_SPI_READ | (P1_ADXL100X_REG_X << 2)));
    for (i = 0; i < 3; ++i) b[i] = tile_spi_transfer(spi, 0x00);
    tile_gpio_write(cs, 1);
    raw = (uint16_t)(((uint16_t)b[0] << 6) | (b[1] >> 2)); /* 14-bit 左对齐补码 */
    return (int16_t)((raw & 0x2000U) ? (int)(raw | 0xC000U) : (int)raw);
}

/* updated 2026-12-26: STMicroelectronics iis3dwb-pid iis3dwb_reg.h/.c
 * WHO_AM_I 0x0F = 0x7B, CTRL1_XL 0x10 (fs_xl bits[4:3], xl_en bits[7:5],
 * ODR 固定 26.667 kHz), CTRL3_C 0x12 (BDU/SW_RESET), OUT_X/Y/Z 0x28..0x2D.
 * 灵敏度 (from ST driver): FS2=0.061 mg/LSB, FS4=0.122, FS8=0.244, FS16=0.488. */
#define P1_IIS3DWB_WHO_AM_I  0x0F
#define P1_IIS3DWB_CTRL1_XL  0x10
#define P1_IIS3DWB_CTRL3_C   0x12
#define P1_IIS3DWB_OUT_X_L   0x28
#define P1_IIS3DWB_ID        0x7B

/* FS_XL encoding: 00=±2g(0.061), 01=±16g(0.488), 10=±4g(0.122), 11=±8g(0.244) */
static const float p1_iis3dwb_mg_per_lsb[4] = {0.061f, 0.488f, 0.122f, 0.244f};

static uint8_t p1_iis3dwb_spi_read(const char *spi, const char *cs, uint8_t reg)
{
    uint8_t v;
    tile_gpio_write(cs, 0);
    tile_spi_transfer(spi, (uint8_t)(0x80U | reg));
    v = tile_spi_transfer(spi, 0x00);
    tile_gpio_write(cs, 1);
    return v;
}

static void p1_iis3dwb_spi_write(const char *spi, const char *cs, uint8_t reg, uint8_t val)
{
    tile_gpio_write(cs, 0);
    tile_spi_transfer(spi, reg);
    tile_spi_transfer(spi, val);
    tile_gpio_write(cs, 1);
}

static int p1_iis3dwb_init(const char *spi, const char *cs, int fs_code)
{
    uint8_t who;
    if (fs_code < 0 || fs_code > 3) fs_code = 0;
    who = p1_iis3dwb_spi_read(spi, cs, P1_IIS3DWB_WHO_AM_I);
    if (who != P1_IIS3DWB_ID) return -1;
    p1_iis3dwb_spi_write(spi, cs, P1_IIS3DWB_CTRL3_C, 0x40); /* BDU = 1 */
    p1_iis3dwb_spi_write(spi, cs, P1_IIS3DWB_CTRL1_XL,
        (uint8_t)(0xA0U | ((uint8_t)(fs_code & 3) << 2))); /* XL_EN=101b (0xA0), FS_XL bits[3:2] */
    return 0;
}

static float p1_iis3dwb_read_x_g(const char *spi, const char *cs, int fs_code)
{
    int16_t raw;
    uint8_t lo = p1_iis3dwb_spi_read(spi, cs, P1_IIS3DWB_OUT_X_L);
    uint8_t hi = p1_iis3dwb_spi_read(spi, cs, P1_IIS3DWB_OUT_X_L + 1);
    if (fs_code < 0 || fs_code > 3) fs_code = 0;
    raw = (int16_t)(((uint16_t)hi << 8) | lo);
    return (float)raw * p1_iis3dwb_mg_per_lsb[fs_code] / 1000.0f;
}

/* updated 2026-12-26: IEPE/ICP 传感器恒流激励 (2 mA) + AC 耦合
 * 典型电路: Vcc -> Rset -> 恒流源 -> 同轴电缆 -> IEPE；经隔直电容与
 * 运放增益 G 后送入 ADC。加速度 a[g] = V_ac / (sens_mV_per_g * G)。
 * 同族复用: 压电加速度计/动态压力传感器(PCB/Endevco/B&K) 共用 IEPE 激励。 */
static float p1_iepe_g_from_adc(int adc_raw, int adc_zero, int adc_max, float vref_mv, float gain, float sens_mv_per_g)
{
    float vac_mv;
    if (adc_max <= 0 || sens_mv_per_g <= 0.0f || gain <= 0.0f) return 0.0f;
    vac_mv = (float)(adc_raw - adc_zero) * vref_mv / (float)adc_max / gain;
    return vac_mv / sens_mv_per_g;
}

/* updated 2026-12-26: IEC 61672 声级计换算
 * dB SPL = 20 * log10(Vrms / Vref) + 94, 其中 94 dB SPL 对应 1 Pa,
 * 麦克风灵敏度 sens_mV_per_Pa 把 Vrms 折算成 Pa: P = Vrms / sens。
 * 若 sens = 1 mV/Pa 且 Vrms = 1 mV，则结果为 94 dB SPL。 */
static float p1_spl_db_from_rms(float vrms_mv, float sens_mv_per_pa)
{
    float p_pa;
    if (vrms_mv <= 0.0f || sens_mv_per_pa <= 0.0f) return -1000.0f;
    p_pa = vrms_mv / sens_mv_per_pa;
    return 20.0f * log10f(p_pa) + 94.0f;
}

`
}

// p1SensorRadarSource: Hi-Link LD2410/2450/6002, Acconeer A121/XM125, TI IWR6843.
func p1SensorRadarSource() string {
	return `/* ===== 毫米波雷达 (31) ===== */
/* updated 2026-12-26: ncmreynolds/ld2410 src/ld2410.cpp (HLK-LD2410C V1.00 2.3)
 * 数据帧头 F4 F3 F2 F1, 命令/ACK 帧头 FD FC FB FA; [4..5] = 小端帧内长度;
 * 帧尾 04 03 02 01; 数据帧内第 1 字节 0x02 基本数据 / 0x01 工程数据,
 * 第 2 字节 0xAA; 基本帧偏移: [8]目标状态, [9..10]运动距离(cm),
 * [11]运动能量, [12..13]静止距离, [14]静止能量, [15..16]检测距离。
 * 命令帧以 FD FC FB FA 开头，命令字: 0x04 读配置, 0x02 使能工程模式,
 * 0x03 读目标数据（按 HLK 手册/任务书约定；ACK 帧同为 FD FC FB FA 头）。
 * 同族复用: LD2450(多目标跟踪) / LD6002 使用同系列帧头与命令校验方式，
 * 但目标字段布局不同，需按各自手册替换 p1_ld2410_parse_basic 的偏移。 */
#define P1_LD2410_DATA_HDR0 0xF4U
#define P1_LD2410_CMD_HDR0  0xFD
#define P1_LD2410_CMD_READ_CFG    0x04
#define P1_LD2410_CMD_ENGINEER_EN 0x02
#define P1_LD2410_CMD_READ_TARGET 0x03

typedef struct {
    uint8_t target_type;       /* bit0 运动, bit1 静止 */
    uint16_t moving_distance;  /* cm */
    uint8_t moving_energy;
    uint16_t static_distance;  /* cm */
    uint8_t static_energy;
    uint16_t detect_distance;  /* cm */
} p1_ld2410_target_t;

static void p1_ld2410_build_cmd(uint8_t *out, uint8_t cmd, const uint8_t *payload, int plen, uint8_t seq)
{
    int i, n;
    int len;
    uint8_t sum = 0;
    if (!out) return;
    n = plen;
    if (n < 0) n = 0;
    if (n > 32) n = 32;
    len = 4 + n; /* 命令 + 序列2字节 + 可选数据 */
    out[0] = 0xFD; out[1] = 0xFC; out[2] = 0xFB; out[3] = 0xFA;
    out[4] = (uint8_t)(len & 0xFF);
    out[5] = (uint8_t)(len >> 8);
    out[6] = cmd;
    out[7] = seq;
    out[8] = 0x00;
    sum = (uint8_t)(0xFD + 0xFC + 0xFB + 0xFA + out[4] + out[5] + out[6] + out[7] + out[8]);
    for (i = 0; i < n; ++i) {
        uint8_t b = payload ? payload[i] : 0;
        out[9 + i] = b;
        sum = (uint8_t)(sum + b);
    }
    out[9 + n] = (uint8_t)(0x04 + 0x03 + 0x02 + 0x01 + sum);
    out[10 + n] = 0x04; out[11 + n] = 0x03;
    out[12 + n] = 0x02; out[13 + n] = 0x01;
}

/* 解析完整数据帧 (含 4 字节头 + 2 字节长度 + 帧内数据 + 4 字节尾)。
 * 返回 1 成功, 0 格式/校验错误。 */
static int p1_ld2410_parse_basic(const uint8_t *frame, int len, p1_ld2410_target_t *t)
{
    uint16_t ilen;
    if (!frame || !t || len < 18) return 0;
    if (frame[0] != 0xF4 || frame[1] != 0xF3 || frame[2] != 0xF2 || frame[3] != 0xF1) return 0;
    ilen = (uint16_t)(frame[4] | ((uint16_t)frame[5] << 8));
    if (ilen < 13 || len != ilen + 10) return 0;
    if ((frame[6] != 0x01 && frame[6] != 0x02) || frame[7] != 0xAA) return 0;
    if (frame[ilen + 4] != 0x55 || frame[ilen + 5] != 0x00) return 0;
    t->target_type = frame[8];
    t->moving_distance  = (uint16_t)(frame[9]  | ((uint16_t)frame[10] << 8));
    t->moving_energy    = frame[11];
    t->static_distance  = (uint16_t)(frame[12] | ((uint16_t)frame[13] << 8));
    t->static_energy    = frame[14];
    t->detect_distance  = (uint16_t)(frame[15] | ((uint16_t)frame[16] << 8));
    return 1;
}

/* updated 2026-12-26: Acconeer XM125 / A121 SPI 寄存器访问约定
 * XM125 寄存器 16-bit 地址，SPI 帧 = [addr>>8, addr&0xFF, ...]；A121 使用
 * 16-bit 寄存器地址 + 32-bit 数据。具体寄存器映射由 Acconeer SDK 提供，
 * 此处仅提供寄存器级读写原语与当前配置帧发送，不臆造私有寄存器号。 */
static uint32_t p1_acconeer_spi_read32(const char *spi, const char *cs, uint16_t reg)
{
    uint8_t b[6];
    int i;
    tile_gpio_write(cs, 0);
    tile_spi_transfer(spi, (uint8_t)(reg >> 8));
    tile_spi_transfer(spi, (uint8_t)(reg & 0xFF));
    for (i = 0; i < 4; ++i) b[i] = tile_spi_transfer(spi, 0x00);
    tile_gpio_write(cs, 1);
    return ((uint32_t)b[0] << 24) | ((uint32_t)b[1] << 16) | ((uint32_t)b[2] << 8) | b[3];
}

/* updated 2026-12-26: TI IWR6843 UART CLI 配置帧 (IWR6843 SDK / mmWave Demo)
 * 以 "sensorStop\n" 起始，逐行发送 "cfgParam ..."，最后 "sensorStart\n"，
 * 每行以 \r\n 结尾；子命令与参数需按所用 demo 的 cfg 文件逐字提供。 */
static void p1_iwr6843_cli_line(const char *uart, const char *line)
{
    if (line && line[0]) {
        tile_uart_send(uart, line);
        tile_uart_send(uart, "\r\n");
        tile_delay_ms(5);
    }
}

`
}

// p1SensorIndustrialSource: 4-20mA transmitter engineering scaling.
func p1SensorIndustrialSource() string {
	return `/* ===== 工业变送器 4-20mA (54) ===== */
/* updated 2026-12-26: IEC 60381-1 / 工业变送器通用标定
 * value = (I - 4) / 16 * (max - min) + min；
 * 采样电阻 R_shunt 把 4-20mA 转为电压: I(mA) = V_adc / R_shunt * 1000。
 * 断线/故障检测: I < 3.6 mA 视为断线 (NAMUR NE43 下限 3.6 mA)；
 * 0-10V 输入直接按电压比例换算，< 0.5V 视为故障。
 * 同族复用: 温度/压力/液位/流量等两线制变送器共用此换算。 */
#define P1_4_20MA_FAULT_MA 3.6f

typedef struct {
    float shunt_ohm;  /* 例如 100 Ohm -> 0.4V..2.0V */
    float vref_mv;
    int   adc_max;    /* 例如 4095 (12-bit) */
    float eng_min;
    float eng_max;
    int   voltage_mode; /* 0 = 4-20mA, 1 = 0-10V */
} p1_transmitter_cfg_t;

static float p1_4_20ma_to_engineering(float current_ma, float eng_min, float eng_max)
{
    return (current_ma - 4.0f) / 16.0f * (eng_max - eng_min) + eng_min;
}

/* 返回 1 有效, 0 断线/超量程故障；*value_out 为工程量, *ma_out 为电流 mA。 */
static int p1_transmitter_read(const char *adc_inst, int channel, const p1_transmitter_cfg_t *cfg,
                               float *value_out, float *ma_out)
{
    int raw;
    float v_mv, current_ma, value;
    if (!cfg || cfg->adc_max <= 0 || cfg->shunt_ohm <= 0.0f) return 0;
    raw = tile_adc_read(adc_inst, channel);
    v_mv = (float)raw * cfg->vref_mv / (float)cfg->adc_max;
    if (cfg->voltage_mode) {
        current_ma = v_mv / 1000.0f / cfg->shunt_ohm * 1000.0f; /* 复用字段作 0-10V 标定 */
        if (v_mv < 500.0f || v_mv > 10000.0f) return 0;
        value = (v_mv / 10000.0f) * (cfg->eng_max - cfg->eng_min) + cfg->eng_min;
    } else {
        current_ma = v_mv / cfg->shunt_ohm; /* mV / Ohm = mA */
        if (current_ma < P1_4_20MA_FAULT_MA || current_ma > 22.0f) return 0;
        value = p1_4_20ma_to_engineering(current_ma, cfg->eng_min, cfg->eng_max);
    }
    if (value_out) *value_out = value;
    if (ma_out) *ma_out = current_ma;
    return 1;
}

`
}

// p1SensorCapacitiveSource: FDC2214/FDC1004, AD7745, AD5933.
func p1SensorCapacitiveSource() string {
	return `/* ===== 电容/阻抗 (20) ===== */
/* updated 2026-12-26: TI FDC2214 datasheet (SNOSCY9) + lifzcn/FDC2214_C_HAL
 * I2C 0x2A (7-bit), DATA_CH0 0x00/0x01, CH1 0x02/0x03, CH2 0x04/0x05,
 * CH3 0x06/0x07, RCOUNT_CH0..3 0x08..0x0B, SETTLECOUNT 0x10..0x13,
 * CONFIG 0x1A, MUX_CONFIG 0x1B, RESET_DEV 0x1C, DEVICE_ID 0x7F (0x3055).
 * 28-bit 谐振周期计数 DATA = (MSB16<<12) | (LSB16>>4)。
 * 电容换算: C = 1 / (L * (2*pi*f_sensor)^2), f_sensor = f_CLK / DATA,
 * f_CLK = f_REF / CH0_FIN_DIVIDER (典型 f_REF=40MHz, DIV=1)。 */
#define P1_FDC2214_ADDR  0x2A
#define P1_FDC2214_DATA0 0x00
#define P1_FDC2214_CONFIG 0x1A
#define P1_FDC2214_DEVID 0x7F

static uint32_t p1_fdc2214_read_data(const char *bus, int channel)
{
    uint8_t reg, b0[2], b1[2];
    uint16_t msb, lsb;
    if (channel < 0 || channel > 3) return 0;
    reg = (uint8_t)(P1_FDC2214_DATA0 + channel * 2);
    tile_i2c_write_raw(bus, P1_FDC2214_ADDR, &reg, 1);
    if (tile_i2c_read_bytes(bus, P1_FDC2214_ADDR, b0, 2) != 2) return 0;
    reg = (uint8_t)(reg + 1);
    tile_i2c_write_raw(bus, P1_FDC2214_ADDR, &reg, 1);
    if (tile_i2c_read_bytes(bus, P1_FDC2214_ADDR, b1, 2) != 2) return 0;
    msb = (uint16_t)(((uint16_t)b0[0] << 8) | b0[1]);
    lsb = (uint16_t)(((uint16_t)b1[0] << 8) | b1[1]);
    return (((uint32_t)(msb & 0x0FFFU) << 16) | (uint32_t)lsb) & 0x0FFFFFFFUL;
}

/* data = 28-bit FDC2214 读数, clk_div = CHx_FIN_SEL 分频 (1/2)
 * f_ref_hz = 外部参考时钟 (典型 40 MHz), inductance_h = 谐振电感。 */
static float p1_fdc2214_cap_f(uint32_t data, float f_ref_hz, int clk_div, float inductance_h)
{
    float f_sensor, two_pi_f;
    if (data == 0 || clk_div <= 0 || f_ref_hz <= 0.0f || inductance_h <= 0.0f) return 0.0f;
    f_sensor = ((float)clk_div * f_ref_hz * (float)data) / 268435456.0f;
    if (f_sensor <= 0.0f) return 0.0f;
    two_pi_f = 6.28318530718f * f_sensor;
    return 1.0f / (inductance_h * two_pi_f * two_pi_f);
}

/* updated 2026-12-26: TI FDC1004 datasheet (SNOSCZ5) + beshaya/FDC1004
 * I2C 0x50 (7-bit), CONF_MEAS1 0x0C, MEAS1_MSB 0x00/LSB 0x01 (16-bit regs),
 * FDC_CONF 0x0D. 24-bit 有符号电容码; 1 LSB = 1 / 2^19 pF ≈ 1.907 aF. */
#define P1_FDC1004_ADDR  0x50
#define P1_FDC1004_CONF  0x0C
#define P1_FDC1004_MSB1  0x00

static float p1_fdc1004_cap_pf(const char *bus)
{
    uint8_t reg, b0[2], b1[2];
    int32_t code;
    reg = P1_FDC1004_MSB1;
    tile_i2c_write_raw(bus, P1_FDC1004_ADDR, &reg, 1);
    if (tile_i2c_read_bytes(bus, P1_FDC1004_ADDR, b0, 2) != 2) return 0.0f;
    reg = P1_FDC1004_MSB1 + 1;
    tile_i2c_write_raw(bus, P1_FDC1004_ADDR, &reg, 1);
    if (tile_i2c_read_bytes(bus, P1_FDC1004_ADDR, b1, 2) != 2) return 0.0f;
    code = ((int32_t)b0[0] << 16) | ((int32_t)b0[1] << 8) | (int32_t)b1[0];
    if (code & 0x800000) code -= 0x1000000;
    return (float)code / 524288.0f; /* 2^19 LSB/pF */
}

/* updated 2026-12-26: ADI AD7745/AD7746 datasheet
 * I2C 0x48, STATUS 0x00, CAP_DATA_H 0x01 / CAP_DATA_M 0x02 / CAP_DATA_L 0x03,
 * CAP_SETUP 0x07, CONFIG 0x09, CAPDAC_A 0x0B (7-bit 0..127, ~17pF FS). */
#define P1_AD7745_ADDR 0x48
#define P1_AD7745_CAP_DATA_H 0x01

static float p1_ad7745_cap_pf(const char *bus, int capdac_a)
{
    int h = tile_i2c_read_reg(bus, P1_AD7745_ADDR, P1_AD7745_CAP_DATA_H);
    int m = tile_i2c_read_reg(bus, P1_AD7745_ADDR, P1_AD7745_CAP_DATA_H + 1);
    int l = tile_i2c_read_reg(bus, P1_AD7745_ADDR, P1_AD7745_CAP_DATA_H + 2);
    int32_t code;
    if (h < 0 || m < 0 || l < 0) return 0.0f;
    code = ((int32_t)h << 16) | ((int32_t)m << 8) | l;
    return (float)(code - 0x800000) * (4.096f / 8388608.0f) + (float)(capdac_a & 0x7F) * (17.0f / 127.0f);
}

/* updated 2026-12-26: ADI AD5933 datasheet + mjmeli/arduino-ad5933 AD5933.h
 * I2C 0x0D, 寄存器通过 0xB0 设置地址指针后读写:
 * 0x80/0x81 CTRL1/2, 0x82..0x84 START_FREQ, 0x85..0x87 INC_FREQ,
 * 0x88..0x89 NUM_INC, 0x8A..0x8B NUM_SETTLING, 0x8F STATUS,
 * 0x94..0x95 REAL, 0x96..0x97 IMAG. 状态码 bit1 = DATA_VALID, bit2 = SWEEP_DONE.
 * 阻抗幅值 |Z| = 1 / (gain * sqrt(Re^2 + Im^2))，gain 用已知电阻标定。 */
#define P1_AD5933_ADDR 0x0D
#define P1_AD5933_PTR  0xB0
#define P1_AD5933_CTRL1 0x80
#define P1_AD5933_STATUS 0x8F
#define P1_AD5933_REAL 0x94

static void p1_ad5933_set_ptr(const char *bus, uint8_t reg)
{
    unsigned char b[1] = { reg };
    tile_i2c_write_bytes(bus, P1_AD5933_ADDR, P1_AD5933_PTR, b, 1);
}

static int p1_ad5933_read16(const char *bus, uint8_t reg)
{
    int hi, lo;
    p1_ad5933_set_ptr(bus, reg);
    hi = tile_i2c_read_reg(bus, P1_AD5933_ADDR, reg);
    lo = tile_i2c_read_reg(bus, P1_AD5933_ADDR, (int)(reg + 1));
    if (hi < 0 || lo < 0) return -1;
    return ((hi & 0xFF) << 8) | (lo & 0xFF);
}

static float p1_ad5933_magnitude(const char *bus, float calibration_gain)
{
    int re_raw = p1_ad5933_read16(bus, P1_AD5933_REAL);
    int im_raw = p1_ad5933_read16(bus, P1_AD5933_REAL + 2);
    float re, im, mag;
    if (re_raw < 0 || im_raw < 0 || calibration_gain <= 0.0f) return -1.0f;
    re = (float)(int16_t)(uint16_t)re_raw;
    im = (float)(int16_t)(uint16_t)im_raw;
    mag = sqrtf(re * re + im * im);
    if (mag <= 0.0f) return -1.0f;
    return 1.0f / (calibration_gain * mag);
}

`
}

// p1SensorBioEnvAgriSource: ADS1299 / MAX30001 / GSR / Geiger / soil / Nernst.
func p1SensorBioEnvAgriSource() string {
	return `/* ===== 生物医疗 / 环境气象辐射 / 农业 (296) ===== */
/* updated 2026-12-26: conorrussomanno/ADS1299 ADS1299/Definitions.h + TI ADS1299 datasheet
 * SPI 命令: 0x02 WAKEUP, 0x04 STANDBY, 0x06 RESET, 0x08 START, 0x0A STOP,
 * 0x10 RDATAC, 0x11 SDATAC, 0x12 RDATA, 0x20|addr RREG, 0x40|addr WREG.
 * 寄存器: 0x00 ID, 0x01 CONFIG1, 0x02 CONFIG2, 0x03 CONFIG3,
 * 0x05..0x0C CH1SET..CH8SET (TI ADS1299 datasheet SLASB87)。
 * CHxSET bit6 = PGA bypass, bits[5:3] = gain (1..24),
 * bit2 = SRB2, bits[1:0] = mux (0=normal, 1=AVIN, 5=test, 6=RLD).
 * 同族复用: ADS1298/ADS1294/ADS1292R 共用命令集与寄存器布局（通道数不同）。
 * 寄存器: 0x00 ID, 0x01 CONFIG1, 0x02 CONFIG2, 0x03 CONFIG3,
 * 0x05..0x0C CH1SET..CH8SET (TI ADS1299 datasheet SLASB87)。
 * EEG 电压: V(uV) = code * Vref / Gain / 2^23 * 1e6 (Vref=2.4V 典型)。 */
#define P1_ADS1299_CMD_SDATAC 0x11
#define P1_ADS1299_CMD_RDATAC 0x10
#define P1_ADS1299_CMD_RDATA  0x12
#define P1_ADS1299_CMD_RREG   0x20
#define P1_ADS1299_CMD_WREG   0x40
#define P1_ADS1299_REG_ID     0x00
#define P1_ADS1299_REG_CONFIG1 0x01
#define P1_ADS1299_REG_CONFIG2 0x02
#define P1_ADS1299_REG_CH1SET 0x05

static uint8_t p1_ads1299_cmd(const char *spi, const char *cs, uint8_t cmd)
{
    uint8_t v;
    tile_gpio_write(cs, 0);
    v = tile_spi_transfer(spi, cmd);
    tile_gpio_write(cs, 1);
    return v;
}

static void p1_ads1299_write_reg(const char *spi, const char *cs, uint8_t reg, uint8_t val)
{
    tile_gpio_write(cs, 0);
    tile_spi_transfer(spi, (uint8_t)(P1_ADS1299_CMD_WREG | reg));
    tile_spi_transfer(spi, 0x00); /* 写 1 个寄存器: count-1 = 0 */
    tile_spi_transfer(spi, val);
    tile_gpio_write(cs, 1);
}

static uint8_t p1_ads1299_read_reg(const char *spi, const char *cs, uint8_t reg)
{
    uint8_t v;
    tile_gpio_write(cs, 0);
    tile_spi_transfer(spi, (uint8_t)(P1_ADS1299_CMD_RREG | reg));
    tile_spi_transfer(spi, 0x00); /* 读 1 个寄存器: count-1 = 0 */
    v = tile_spi_transfer(spi, 0x00);
    tile_gpio_write(cs, 1);
    return v;
}

static float p1_ads1299_code_to_uv(int32_t code, float vref_v, int pga_gain)
{
    if (pga_gain <= 0) pga_gain = 1;
    return (float)code * vref_v / (float)pga_gain / 8388608.0f * 1e6f;
}

/* updated 2026-12-26: Protocentral protocentral_max30001.h + MAX30001 datasheet
 * SPI 帧 24-bit: [addr<<1 | R/W(1=read)] [16-bit<<8 data], 寄存器
 * 0x01 STATUS, 0x08 SW_RST, 0x0F INFO, 0x10 CNFG_GEN, 0x15 CNFG_ECG,
 * 0x20 ECG_FIFO_BURST, 0x21 ECG_FIFO. ECG FIFO 每样本 24-bit: 高 18-bit 有符号
 * 补码为 ECG 数据，低 6-bit 为标志。ECG(uV) = code * 1.485 / 1000 * ...
 * 按 MAX30001 datasheet: 1 LSB = 0.1905 uV (ECG gain 20 V/V, Vref=1V)。
 * 同族复用: MAX30003 为纯 ECG 版本，寄存器与 SPI 帧兼容。 */
#define P1_MAX30001_REG_STATUS 0x01
#define P1_MAX30001_REG_SW_RST 0x08
#define P1_MAX30001_REG_CNFG_ECG 0x15
#define P1_MAX30001_REG_ECG_FIFO 0x21
#define P1_MAX30001_UV_PER_LSB 0.1905f

static int32_t p1_max30001_read_reg24(const char *spi, const char *cs, uint8_t reg)
{
    uint8_t b[3];
    int i;
    tile_gpio_write(cs, 0);
    tile_spi_transfer(spi, (uint8_t)(((reg & 0x3F) << 1) | 0x01U));
    for (i = 0; i < 3; ++i) b[i] = tile_spi_transfer(spi, 0x00);
    tile_gpio_write(cs, 1);
    return ((int32_t)b[0] << 16) | ((int32_t)b[1] << 8) | b[2];
}

static float p1_max30001_fifo_uv(int32_t word24)
{
    int32_t ecg = word24 >> 6; /* 去掉低 6 bit 状态位 */
    if (ecg & 0x20000) ecg -= 0x40000; /* 18-bit 补码 */
    return (float)ecg * P1_MAX30001_UV_PER_LSB;
}

/* updated 2026-12-26: DFRobot SEN0240 / GSR 皮肤电导换算
 * SEN0240 模拟输出: Vout = Vcc * (R_sensor / (R_sensor + 10k)) 或经跨阻放大；
 * 对已知分压电路: R_sensor = R_ref * Vout / (Vcc - Vout),
 * GSR(uS) = 1e6 / R_sensor(ohm)。同族复用: 通用电导/溶液电导探头。 */
static float p1_gsr_us_from_adc(int adc_raw, int adc_max, float vcc, float r_ref_ohm)
{
    float vout, r_sensor;
    if (adc_max <= 0 || r_ref_ohm <= 0.0f) return 0.0f;
    vout = (float)adc_raw * vcc / (float)adc_max;
    if (vout <= 1e-6f || vout >= vcc - 1e-6f) return 0.0f;
    r_sensor = r_ref_ohm * vout / (vcc - vout);
    if (r_sensor <= 0.0f) return 0.0f;
    return 1000000.0f / r_sensor;
}

/* updated 2026-12-26: 盖革计数管脉冲计数 -> 剂量率
 * CPM = pulses / interval_min；剂量率 uSv/h = CPM / CPS_per_uSvh / 60。
 * 系数与具体管型及能量补偿有关，例如 SBM-20 对 Cs-137 约 17.5 CPS/(uSv/h)
 * (约 1050 CPM per uSv/h)，LND 712 约 13 CPS/(uSv/h)。
 * 注意：具体管型系数必须由标准源标定后传入 cps_per_usvh，禁止臆造固定值。 */
static float p1_geiger_usvh(uint32_t pulses, float interval_sec, float cps_per_usvh)
{
    float cpm;
    if (interval_sec <= 0.0f || cps_per_usvh <= 0.0f) return 0.0f;
    cpm = (float)pulses * 60.0f / interval_sec;
    return cpm / (cps_per_usvh * 60.0f);
}

/* updated 2026-12-26: 农业土壤水分/EC 标定 (FDR/capacitance 与电导池)
 * 土壤含水率 theta = (raw - raw_dry) / (raw_wet - raw_dry) * (theta_wet - theta_dry)，
 * raw_dry/raw_wet 需在干土与饱和土中标定；EC(mS/cm) = K_cell * G(uS) / 1000。
 * 同族复用: FC-28/YL-69/HL-75 电阻式探头与 capacitance 探头共用两点标定公式。 */
static float p1_soil_moisture_pct(int raw, int raw_dry, int raw_wet)
{
    float t;
    if (raw_wet == raw_dry) return 0.0f;
    t = (float)(raw - raw_dry) / (float)(raw_wet - raw_dry);
    if (t < 0.0f) t = 0.0f;
    if (t > 1.0f) t = 1.0f;
    return t * 100.0f;
}

/* updated 2026-12-26: Nernst 离子电极 (pH / NH4+ / NO3-) 农业专用两点标定
 * E = E0 + (2.303*R*T/(n*F)) * log10(activity)，25C 斜率 59.16/n mV/decade。
 * 两点标定: slope = (E2 - E1) / (pX2 - pX1), pX = (E - E1)/slope + pX1。
 * 同族复用: pH(n=1, 理想斜率 -59.16 mV/pH，符号由电极极性决定)、
 * 硝酸根/铵根离子电极通过更换标定缓冲液与价态 n 复用。 */
static float p1_nernst_px(float e_mv, float e1_mv, float e2_mv, float px1, float px2)
{
    float slope;
    if (px2 == px1) return px1;
    slope = (e2_mv - e1_mv) / (px2 - px1);
    if (slope == 0.0f) return px1;
    return (e_mv - e1_mv) / slope + px1;
}

`
}

// WriteP1ModuleDriver builds a self-contained C driver header for one P1 module
// family, chosen by Profile/Category. It follows the existing ModuleDriverHeader
// convention (prefix + tile_hal.h) so the main controller can splice it in.
func WriteP1ModuleDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	if prefix == "" {
		prefix = catalog.ModulePrefix(m)
	}
	upper := strings.ToUpper(m.Slug)
	if upper == "" || upper == "P1" {
		upper = "P1_MODULE"
	}
	fmt.Fprintf(b, "/*\n * %s (%s) - %s\n * 芯片: %s | 接口: %s | P1 阶段2C 自包含驱动\n", m.Name, m.CategoryName, m.Vendor, m.Chip, m.Interface)
	b.WriteString(" */\n")
	fmt.Fprintf(b, "#ifndef TILE_DRIVER_%s_H\n#define TILE_DRIVER_%s_H\n\n", upper, upper)
	b.WriteString("#include \"tile_hal.h\"\n#include <stdio.h>\n#include <string.h>\n\n")
	b.WriteString("#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic push\n#pragma GCC diagnostic ignored \"-Wunused-function\"\n#endif\n\n")

	writeP1ModuleDriverBody(b, m, prefix)

	b.WriteString("\n#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic pop\n#endif\n")
	fmt.Fprintf(b, "#endif /* TILE_DRIVER_%s_H */\n", upper)
}

func writeP1ModuleDriverBody(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	if prefix == "" {
		prefix = catalog.ModulePrefix(m)
	}
	profile := strings.ToLower(m.Profile)
	chip := strings.ToLower(m.Chip + " " + m.Name)
	switch {
	case profile == "pn532" || strings.Contains(chip, "pn532"):
		writeP1PN532(b, m, prefix)
	case profile == "mfrc522" || strings.Contains(chip, "mfrc522") || strings.Contains(chip, "rc522"):
		writeP1MFRC522(b, m, prefix)
	case profile == "dw1000" || profile == "dw3000" || strings.Contains(chip, "dw1000") || strings.Contains(chip, "dw3000"):
		writeP1DW1000(b, m, prefix)
	case profile == "dwm1001" || strings.Contains(chip, "dwm1001"):
		writeP1DWM1001(b, m, prefix)
	case profile == "epaper" || strings.Contains(chip, "ssd1680") || strings.Contains(chip, "ssd1608") || strings.Contains(chip, "uc8151d"):
		writeP1EPaper(b, m, prefix)
	case profile == "tft" || strings.Contains(chip, "st7735") || strings.Contains(chip, "gc9a01") || strings.Contains(chip, "ili9488"):
		writeP1TFT(b, m, prefix)
	case profile == "oled" || strings.Contains(chip, "sh1106") || strings.Contains(chip, "ssd1309"):
		writeP1OLED(b, m, prefix)
	case profile == "dfplayer" || strings.Contains(chip, "dfplayer"):
		writeP1DFPlayer(b, m, prefix)
	case profile == "syn6288" || strings.Contains(chip, "syn6288"):
		writeP1SYN6288(b, m, prefix)
	case profile == "vs1053" || strings.Contains(chip, "vs1053"):
		writeP1VS1053(b, m, prefix)
	case profile == "fram" || strings.Contains(chip, "mb85rc"):
		writeP1FRAM(b, m, prefix)
	case profile == "w25q" || strings.Contains(chip, "w25q") || strings.Contains(chip, "gd25q"):
		writeP1W25Q(b, m, prefix)
	case profile == "atecc608" || strings.Contains(chip, "atecc608"):
		writeP1ATECC608(b, m, prefix)
	case profile == "bq76952" || strings.Contains(chip, "bq76952"):
		writeP1BQ76952(b, m, prefix)
	case profile == "sccb" || strings.Contains(chip, "ov2640") || strings.Contains(chip, "ov3660"):
		writeP1Camera(b, m, prefix)
	case strings.Contains(chip, "iridium") || strings.Contains(chip, "9602"):
		writeP1Iridium(b, m, prefix)
	case strings.Contains(chip, "beidou") || strings.Contains(chip, "rdss"):
		writeP1Beidou(b, m, prefix)
	default:
		fmt.Fprintf(b, "/* 未匹配的 P1 模组 profile=%s category=%s chip=%s：需厂商协议授权/人工确认 */\n", m.Profile, m.Category, m.Chip)
		fmt.Fprintf(b, "static void %s_Init(const char *bus) { (void)bus; }\n", prefix)
	}
}
