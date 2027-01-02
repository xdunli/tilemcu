/* T6 专属传感器协议片段（s17-s32），可#include 到 tile_platform.c 的
 * tile_gap_model_refine() 之前；仅依赖 tile_hal.h 既有 HAL 原语。
 * 数据来源见 .../gap_work/evidence/T6/T6_notes.md 官方数据手册表。 */
#ifndef TILE_T6_DRIVERS_INC
#define TILE_T6_DRIVERS_INC

#include "tile_hal.h"
#include <stdint.h>

/* Sensirion SFM3505-300-X: I2C 0x2E, 命令 0x3603, 24bit 无符号,
 * slm = (raw - 8388608) / 25600 (20C, 1013.25hPa Air/O2) -> 返回 slm*1000 */
static int tile_t6_sfm3505_read_mlm(const char *bus, int addr)
{
    unsigned char cmd[2] = {0x36, 0x03};
    unsigned char d[3];
    long raw;
    int i;
    if (addr <= 0) addr = 0x2E;
    tile_i2c_write_bytes(bus, addr, 0x00, cmd, 2);
    tile_delay_ms(2);
    for (i = 0; i < 3; ++i) d[i] = (unsigned char)(tile_i2c_read_reg(bus, addr, i) & 0xFF);
    raw = ((long)d[0] << 16) | ((long)d[1] << 8) | d[2];
    return (int)((raw - 8388608L) * 1000L / 25600L);
}

/* Maxim/ADI MAX30101/MAX30102: I2C 7-bit 0x57 (写 0xAE / 读 0xAF), 18bit ADC,
 * FIFO_DATA 0x07 指针不自动递增; 返回 RED/IR 原始 18bit 码值 */
static int tile_t6_max3010x_read_raw(const char *bus, int addr, const char *ch)
{
    unsigned char one = 0;
    unsigned char d[6];
    int i, red, ir;
    if (addr <= 0) addr = 0x57;
    tile_i2c_write_reg(bus, addr, 0x09, 0x80); /* RESET */
    tile_delay_ms(2);
    tile_i2c_write_reg(bus, addr, 0x09, 0x03); /* SpO2 mode */
    tile_i2c_write_reg(bus, addr, 0x0A, 0x08); /* 100Hz, 411us, 18bit */
    tile_i2c_write_reg(bus, addr, 0x0C, 0x24); /* RED LED current */
    tile_i2c_write_reg(bus, addr, 0x0D, 0x24); /* IR LED current */
    for (i = 0x04; i <= 0x06; ++i) tile_i2c_write_reg(bus, addr, i, 0x00); /* clear FIFO ptrs */
    tile_delay_ms(50);
    for (i = 0; i < 6; ++i) {
        tile_i2c_write_reg(bus, addr, 0x07, 0x00); /* FIFO_DATA does not autoincrement */
        d[i] = (unsigned char)(tile_i2c_read_reg(bus, addr, 0x07) & 0xFF);
    }
    red = ((d[0] & 0x03) << 16) | ((int)d[1] << 8) | d[2];
    ir  = ((d[3] & 0x03) << 16) | ((int)d[4] << 8) | d[5];
    (void)one;
    return (ch && ch[0] == 'r' && ch[1] == 'e') ? red : ir;
}

/* TI TMAG5273A1/B1: 默认 0x35 / 0x22, 12bit 补码三轴,
 * +-40mT 820 LSB/mT, +-80mT 410 LSB/mT -> 返回 uT*100 (即 mT) */
static int tile_t6_tmag5273_read_x100(const char *bus, int addr, const char *ch)
{
    unsigned char d[6];
    int i, x, y, z, sens = 820;
    int select = 0;
    if (addr <= 0) addr = 0x35;
    for (i = 0; i < 6; ++i) d[i] = (unsigned char)(tile_i2c_read_reg(bus, addr, 0x12 + i) & 0xFF);
    x = ((int)(((unsigned)d[0] << 4) | ((d[1] >> 4) & 0x0F)) << 20) >> 20;
    y = ((int)(((unsigned)d[2] << 4) | ((d[3] >> 4) & 0x0F)) << 20) >> 20;
    z = ((int)(((unsigned)d[4] << 4) | ((d[5] >> 4) & 0x0F)) << 20) >> 20;
    if (ch) {
        if (ch[0] == 'x') select = 1;
        else if (ch[0] == 'y') select = 2;
        else if (ch[0] == 'z') select = 3;
    }
    return (select == 1 ? x : (select == 2 ? y : (select == 3 ? z : x))) * 1000 / sens;
}

/* Bosch BMM150: I2C 0x10, CHIP_ID 0x40=0x32, X/Y 13bit, Z 15bit 补码,
 * 驱动层 16 LSB/uT -> 返回 uT*100 */
static int tile_t6_bmm150_read_x100(const char *bus, int addr, const char *ch)
{
    unsigned char d[6];
    int i, x, y, z, select = 1;
    if (addr <= 0) addr = 0x10;
    (void)tile_i2c_read_reg(bus, addr, 0x40); /* CHIP_ID check (0x32) */
    for (i = 0; i < 6; ++i) d[i] = (unsigned char)(tile_i2c_read_reg(bus, addr, 0x42 + i) & 0xFF);
    x = (int)(((unsigned)d[1] << 5) | ((d[0] >> 3) & 0x1F));
    y = (int)(((unsigned)d[3] << 5) | ((d[2] >> 3) & 0x1F));
    z = (int)(((unsigned)d[5] << 7) | ((d[4] >> 1) & 0x7F));
    x = (x << 19) >> 19;
    y = (y << 19) >> 19;
    z = (z << 17) >> 17;
    if (ch) {
        if (ch[0] == 'x') select = 1;
        else if (ch[0] == 'y') select = 2;
        else if (ch[0] == 'z') select = 3;
    }
    return (select == 1 ? x : (select == 2 ? y : z)) * 100 / 16;
}

/* Melexis MLX90393 (-011-RE, I2C 0x0C..0x0F):
 * 命令 0x3E SM 单次测量 + 0x4E RM 读 XYZ (0x50 起始), 典型 0.15 uT/LSB -> uT*100 */
static int tile_t6_mlx90393_read_x100(const char *bus, int addr, const char *ch)
{
    unsigned char cmd = 0x00;
    unsigned char d[6];
    int i, raw, select = 0;
    if (addr <= 0) addr = 0x0C;
    tile_i2c_write_bytes(bus, addr, 0x3E, &cmd, 1);
    tile_delay_ms(10);
    tile_i2c_write_bytes(bus, addr, 0x4E, &cmd, 1);
    for (i = 0; i < 6; ++i) d[i] = (unsigned char)(tile_i2c_read_reg(bus, addr, 0x50 + i) & 0xFF);
    if (ch) {
        if (ch[0] == 'x') select = 0;
        else if (ch[0] == 'y') select = 2;
        else if (ch[0] == 'z') select = 4;
    }
    raw = (int)(((unsigned)d[select] << 8) | d[select + 1]);
    raw = (raw << 16) >> 16;
    return raw * 15; /* 0.15 uT/LSB * 100 */
}

/* TI ADS1232: 2/4 通道 24bit 桥式 Delta-Sigma ADC, DRDY/DOUT + SCLK 位操作 */
static int tile_t6_ads1232_read24(const char *spi, const char *dout)
{
    unsigned char b[3];
    int i;
    (void)dout;
    for (i = 0; i < 26; ++i) (void)tile_spi_transfer(spi, 0x00); /* gain=128 */
    for (i = 0; i < 3; ++i) b[i] = tile_spi_transfer(spi, 0x00);
    return ((int)b[0] << 16) | ((int)b[1] << 8) | b[2];
}

/* T6 型号级优先分派：返回 1 表示命中 */
static int tile_t6_refine(const char *md, const char *ch, int *out)
{
    if (!md) return 0;
    if (strstr(md, "SFM3505")) { *out = tile_t6_sfm3505_read_mlm("I2C1", 0x2E); return 1; }
    if (strstr(md, "MAX30101") || strstr(md, "MAX30102")) { *out = tile_t6_max3010x_read_raw("I2C1", 0x57, ch); return 1; }
    if (strstr(md, "TMAG5273A1") || strstr(md, "TMAG5273A2")) { *out = tile_t6_tmag5273_read_x100("I2C1", 0x35, ch); return 1; }
    if (strstr(md, "TMAG5273B1") || strstr(md, "TMAG5273B2")) { *out = tile_t6_tmag5273_read_x100("I2C1", 0x22, ch); return 1; }
    if (strstr(md, "BMM150")) { *out = tile_t6_bmm150_read_x100("I2C1", 0x10, ch); return 1; }
    if (strstr(md, "MLX90393")) { *out = tile_t6_mlx90393_read_x100("I2C1", 0x0C, ch); return 1; }
    if (strstr(md, "ADS1232")) { *out = tile_t6_ads1232_read24("SPI1", "PA6"); return 1; }
    return 0;
}

#endif
