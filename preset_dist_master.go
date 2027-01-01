//go:build !js

package main

import "fmt"

// Distributed greenhouse / charging-room master templates (STM32F407VET6).
// Hardware: ST7789 240x320 on shared SPI1, SHT20 on I2C1, nRF24L01 reliable
// link on shared SPI1 (独立片选 PA4), TF card on SPI2, MAX98357 + speaker on
// bit-banged I2S, EC11 encoder + two keys, USART1 JSON to ESP32-C3 gateway.
// The five application tasks (acquire / UI / voice / storage / gateway UART)
// are decoupled through ring queues and stepped from the main loop.

const distMasterHelper = `#include <stdio.h>
#include <string.h>

/* ============================ 引脚定义 ============================
 * SPI1 共享总线：SCK PA5 / MISO PA6 / MOSI PA7
 *   ST7789 彩屏：CS PB0  DC PB1  RST PB2  BL PB3
 *   nRF24L01  ：CS PA4  CE PB9  IRQ PB10
 * SHT20 I2C1：SCL PB6 / SDA PB7 (0x40)
 * TF 卡 SPI2：SCK PB13 / MISO PB14 / MOSI PB15 / CS PB12
 * MAX98357 I2S（GPIO 模拟时序）：BCLK PC10 / LRC PC11 / DIN PC12
 * EC11 编码器：A PA0 / B PA1 / SW PA2
 * 按键：KEY_OK PB4 / KEY_BACK PB5
 * ESP32-C3 网关：USART1 TX PA9 / RX PA10 (115200)
 * ================================================================= */

static const unsigned char mst_font[41][5] = {
    {0x00,0x00,0x00,0x00,0x00}, /* space */
    {0x3E,0x51,0x49,0x45,0x3E}, {0x00,0x42,0x7F,0x40,0x00}, {0x42,0x61,0x51,0x49,0x46}, {0x21,0x41,0x45,0x4B,0x31},
    {0x18,0x14,0x12,0x7F,0x10}, {0x27,0x45,0x45,0x45,0x39}, {0x3C,0x4A,0x49,0x49,0x30}, {0x01,0x71,0x09,0x05,0x03},
    {0x36,0x49,0x49,0x49,0x36}, {0x06,0x49,0x49,0x29,0x1E},
    {0x7E,0x11,0x11,0x11,0x7E}, {0x7F,0x49,0x49,0x49,0x36}, {0x3E,0x41,0x41,0x41,0x22}, {0x7F,0x41,0x41,0x22,0x1C},
    {0x7F,0x49,0x49,0x49,0x41}, {0x7F,0x09,0x09,0x09,0x01}, {0x3E,0x41,0x49,0x49,0x7A}, {0x7F,0x08,0x08,0x08,0x7F},
    {0x00,0x41,0x7F,0x41,0x00}, {0x20,0x40,0x41,0x3F,0x01}, {0x7F,0x08,0x14,0x22,0x41}, {0x7F,0x40,0x40,0x40,0x40},
    {0x7F,0x02,0x0C,0x02,0x7F}, {0x7F,0x04,0x08,0x10,0x7F}, {0x3E,0x41,0x41,0x41,0x3E}, {0x7F,0x09,0x09,0x09,0x06},
    {0x3E,0x41,0x51,0x21,0x5E}, {0x7F,0x09,0x19,0x29,0x46}, {0x46,0x49,0x49,0x49,0x31}, {0x01,0x01,0x7F,0x01,0x01},
    {0x3F,0x40,0x40,0x40,0x3F}, {0x1F,0x20,0x40,0x20,0x1F}, {0x7F,0x20,0x18,0x20,0x7F}, {0x63,0x14,0x08,0x14,0x63},
    {0x03,0x04,0x78,0x04,0x03}, {0x61,0x51,0x49,0x45,0x43},
    {0x00,0x36,0x36,0x00,0x00}, {0x00,0x60,0x60,0x00,0x00}, {0x08,0x08,0x08,0x08,0x08}, {0x20,0x10,0x08,0x04,0x02}
};

#define MST_BLACK  0x0000
#define MST_WHITE  0xFFFF
#define MST_RED    0xF800
#define MST_GREEN  0x07E0
#define MST_BLUE   0x001F
#define MST_YELLOW 0xFFE0
#define MST_ORANGE 0xFD20
#define MST_GRAY   0x8410
#define MST_DARK   0x18E3

static void mst_gpio_out(const char *pin, int level)
{
    tile_gpio_init(pin, TILE_GPIO_OUT_PP);
    tile_gpio_write(pin, level);
}

/* ---------------- ST7789 240x320 (SPI1 共享，CS PB0) ---------------- */
static void mst_tft_cmd(unsigned char c)
{
    tile_gpio_write("PB0", 0);
    tile_gpio_write("PB1", 0);
    tile_spi_transfer("SPI1", c);
    tile_gpio_write("PB0", 1);
}

static void mst_tft_data(unsigned char d)
{
    tile_gpio_write("PB0", 0);
    tile_gpio_write("PB1", 1);
    tile_spi_transfer("SPI1", d);
    tile_gpio_write("PB0", 1);
}

static void mst_tft_data16(unsigned short v)
{
    mst_tft_data((unsigned char)(v >> 8));
    mst_tft_data((unsigned char)(v & 0xFF));
}

static void mst_tft_window(int x, int y, int w, int h)
{
    if (w <= 0 || h <= 0) return;
    mst_tft_cmd(0x2A); mst_tft_data16((unsigned short)x); mst_tft_data16((unsigned short)(x + w - 1));
    mst_tft_cmd(0x2B); mst_tft_data16((unsigned short)y); mst_tft_data16((unsigned short)(y + h - 1));
    mst_tft_cmd(0x2C);
}

static void mst_tft_fill(int x, int y, int w, int h, unsigned short color)
{
    long n;
    int i, j;
    if (x < 0 || y < 0 || w <= 0 || h <= 0) return;
    if (x + w > 240) w = 240 - x;
    if (y + h > 320) h = 320 - y;
    mst_tft_window(x, y, w, h);
    n = (long)w * (long)h;
    tile_gpio_write("PB0", 0);
    tile_gpio_write("PB1", 1);
    for (i = 0; i < n; i++) {
        tile_spi_transfer("SPI1", (unsigned char)(color >> 8));
        tile_spi_transfer("SPI1", (unsigned char)(color & 0xFF));
    }
    (void)j;
    tile_gpio_write("PB0", 1);
}

static int mst_font_index(char c)
{
    if (c >= 'a' && c <= 'z') c = (char)(c - 'a' + 'A');
    if (c == ' ') return 0;
    if (c >= '0' && c <= '9') return 1 + (c - '0');
    if (c >= 'A' && c <= 'Z') return 11 + (c - 'A');
    if (c == ':') return 37;
    if (c == '.') return 38;
    if (c == '-') return 39;
    if (c == '/') return 39;
    return 0;
}

static void mst_tft_char(int x, int y, char c, unsigned short color, int scale)
{
    int idx = mst_font_index(c);
    int col, row, sx, sy;
    mst_tft_window(x, y, 6 * scale, 8 * scale);
    tile_gpio_write("PB0", 0);
    tile_gpio_write("PB1", 1);
    for (row = 0; row < 8 * scale; row++) {
        for (col = 0; col < 6 * scale; col++) {
            int cc = col / scale;
            int rr = row / scale;
            int on = 0;
            if (cc < 5 && rr < 7) on = (mst_font[idx][cc] >> rr) & 1;
            if (on) {
                tile_spi_transfer("SPI1", (unsigned char)(color >> 8));
                tile_spi_transfer("SPI1", (unsigned char)(color & 0xFF));
            } else {
                tile_spi_transfer("SPI1", 0);
                tile_spi_transfer("SPI1", 0);
            }
        }
    }
    (void)sx; (void)sy;
    tile_gpio_write("PB0", 1);
}

static void mst_tft_text(int x, int y, const char *s, unsigned short color, int scale)
{
    int i;
    if (!s) return;
    for (i = 0; s[i] && x < 236; i++) {
        mst_tft_char(x, y, s[i], color, scale);
        x += 6 * scale;
    }
}

static void mst_tft_hline(int x0, int x1, int y, unsigned short color)
{
    mst_tft_fill(x0, y, x1 - x0 + 1, 1, color);
}

static void mst_tft_vline(int x, int y0, int y1, unsigned short color)
{
    mst_tft_fill(x, y0, 1, y1 - y0 + 1, color);
}

static void mst_tft_line(int x0, int y0, int x1, int y1, unsigned short color)
{
    int dx = x1 - x0, dy = y1 - y0, sx = dx < 0 ? -1 : 1, sy = dy < 0 ? -1 : 1;
    int err = (dx < 0 ? -dx : dx) - (dy < 0 ? -dy : dy);
    if (dx < 0) dx = -dx;
    if (dy < 0) dy = -dy;
    for (;;) {
        mst_tft_fill(x0, y0, 1, 1, color);
        if (x0 == x1 && y0 == y1) break;
        if (2 * err > -dy) { err -= dy; x0 += sx; }
        if (2 * err < dx) { err += dx; y0 += sy; }
    }
}

static void mst_tft_init(void)
{
    tile_spi_init("SPI1", "PA5", "PA7", "PA6", "PA4");
    mst_gpio_out("PB0", 1);
    mst_gpio_out("PB1", 0);
    mst_gpio_out("PB2", 0);
    mst_gpio_out("PB3", 1);
    tile_gpio_write("PB2", 0); tile_delay_ms(50);
    tile_gpio_write("PB2", 1); tile_delay_ms(50);
    mst_tft_cmd(0x01); tile_delay_ms(150);
    mst_tft_cmd(0x11); tile_delay_ms(120);
    mst_tft_cmd(0x3A); mst_tft_data(0x55);          /* RGB565 */
    mst_tft_cmd(0x36); mst_tft_data(0x00);          /* 竖屏 240x320 */
    mst_tft_cmd(0x21);                              /* 反显 */
    mst_tft_cmd(0x13);                              /* 正常显示模式 */
    mst_tft_cmd(0x29);                              /* 开显示 */
    mst_tft_fill(0, 0, 240, 320, MST_BLACK);
}

/* ---------------- TF 卡 SPI2 最小扇区读写（日志/语音槽） ---------------- */
static void mst_sd_sel(int level) { tile_gpio_write("PB12", level ? 1 : 0); }

static unsigned char mst_sd_xfer(unsigned char v) { return (unsigned char)tile_spi_transfer("SPI2", v); }

static unsigned char mst_sd_cmd(unsigned char cmd, unsigned long arg, unsigned char crc)
{
    unsigned char r;
    int i;
    mst_sd_sel(1);
    mst_sd_xfer(0xFF);
    mst_sd_sel(0);
    mst_sd_xfer((unsigned char)(0x40 | cmd));
    mst_sd_xfer((unsigned char)((arg >> 24) & 0xFF));
    mst_sd_xfer((unsigned char)((arg >> 16) & 0xFF));
    mst_sd_xfer((unsigned char)((arg >> 8) & 0xFF));
    mst_sd_xfer((unsigned char)(arg & 0xFF));
    mst_sd_xfer(crc);
    for (i = 0; i < 200; i++) {
        r = mst_sd_xfer(0xFF);
        if (!(r & 0x80)) break;
    }
    mst_sd_sel(1);
    mst_sd_xfer(0xFF);
    return r;
}

static void mst_sd_init(void)
{
    int i;
    tile_spi_init("SPI2", "PB13", "PB15", "PB14", "PB12");
    mst_gpio_out("PB12", 1);
    tile_delay_ms(5);
    for (i = 0; i < 12; i++) mst_sd_xfer(0xFF);
    mst_sd_sel(0);
    mst_sd_xfer(0x40); mst_sd_xfer(0); mst_sd_xfer(0); mst_sd_xfer(0); mst_sd_xfer(0); mst_sd_xfer(0x95);
    for (i = 0; i < 200; i++) if (mst_sd_xfer(0xFF) == 0x01) break;
    mst_sd_sel(1);
    mst_sd_xfer(0xFF);
    (void)mst_sd_cmd(55, 0, 0x65);
    (void)mst_sd_cmd(41, 0x40000000UL, 0x77);
}

static int mst_sd_read_block(unsigned long sector, unsigned char *buf)
{
    unsigned char r;
    int i;
    unsigned long addr = sector * 512UL;
    if (mst_sd_cmd(17, addr, 0x01) != 0x00) return 0;
    mst_sd_sel(0);
    for (i = 0; i < 200; i++) {
        r = mst_sd_xfer(0xFF);
        if (r == 0xFE) break;
    }
    if (r != 0xFE) { mst_sd_sel(1); mst_sd_xfer(0xFF); return 0; }
    for (i = 0; i < 512; i++) buf[i] = mst_sd_xfer(0xFF);
    mst_sd_xfer(0xFF);
    mst_sd_xfer(0xFF);
    mst_sd_sel(1);
    mst_sd_xfer(0xFF);
    return 1;
}

static int mst_sd_write_block(unsigned long sector, const unsigned char *buf)
{
    unsigned long addr = sector * 512UL;
    int i;
    if (mst_sd_cmd(24, addr, 0x01) != 0x00) return 0;
    mst_sd_sel(0);
    mst_sd_xfer(0xFF);
    mst_sd_xfer(0xFE);
    for (i = 0; i < 512; i++) mst_sd_xfer(buf[i]);
    mst_sd_xfer(0xFF);
    mst_sd_xfer(0xFF);
    if ((mst_sd_xfer(0xFF) & 0x1F) != 0x05) { mst_sd_sel(1); return 0; }
    for (i = 0; i < 500; i++) {
        if (mst_sd_xfer(0xFF) != 0x00) break;
    }
    mst_sd_sel(1);
    mst_sd_xfer(0xFF);
    return 1;
}

static char mst_sd_buf[512];
static int mst_sd_len = 0;
static unsigned long mst_sd_sector = 2048UL;

static void mst_sd_flush(void)
{
    memset(mst_sd_buf + mst_sd_len, 0, (size_t)(512 - mst_sd_len));
    (void)mst_sd_write_block(mst_sd_sector, (const unsigned char *)mst_sd_buf);
    mst_sd_sector++;
    mst_sd_len = 0;
    memset(mst_sd_buf, 0, sizeof(mst_sd_buf));
}

static void mst_sd_append_csv(const char *line)
{
    int n;
    if (!line) return;
    n = (int)strlen(line);
    if (mst_sd_len + n + 2 > 512) mst_sd_flush();
    memcpy(mst_sd_buf + mst_sd_len, line, (size_t)n);
    mst_sd_len += n;
    mst_sd_buf[mst_sd_len++] = '\r';
    mst_sd_buf[mst_sd_len++] = '\n';
    if (mst_sd_len >= 512) mst_sd_flush();
}

/* ---------------- MAX98357 语音/提示音（GPIO 模拟 I2S） ---------------- */
static void mst_i2s_bit(int bclk, int lrc, int din)
{
    tile_gpio_write("PC10", bclk);
    tile_gpio_write("PC11", lrc);
    tile_gpio_write("PC12", din);
}

static void mst_i2s_sample(unsigned short sample)
{
    int i;
    volatile int k;
    for (i = 15; i >= 0; i--) {
        mst_i2s_bit(0, 0, (sample >> i) & 1);
        for (k = 0; k < 6; k++) { }
        mst_i2s_bit(1, 0, (sample >> i) & 1);
        for (k = 0; k < 6; k++) { }
    }
    mst_i2s_bit(0, 1, 0);
}

static void mst_voice_play(int slot)
{
    unsigned char buf[512];
    unsigned long sec = 4096UL + (unsigned long)(slot & 7) * 64UL;
    int ok = mst_sd_read_block(sec, buf);
    int i, rep;
    if (ok && buf[0] == 'P' && buf[1] == 'C' && buf[2] == 'M' && buf[3] == '1') {
        for (rep = 0; rep < 3; rep++) {
            for (i = 4; i + 1 < 512; i += 2) {
                unsigned short s = (unsigned short)((unsigned short)buf[i] | ((unsigned short)buf[i + 1] << 8));
                mst_i2s_sample(s);
            }
        }
        return;
    }
    /* TF 卡没有 PCM 语音槽时回退为提示音：1=短促预警，2=告警双音，3=最高级急促三音 */
    if (slot <= 0) return;
    for (rep = 0; rep < slot; rep++) {
        for (i = 0; i < 300; i++) mst_i2s_sample((i / 15) % 2 ? 1400 : 0);
        for (i = 0; i < 60; i++) mst_i2s_sample(0);
    }
    if (slot >= 2) {
        for (rep = 0; rep < slot; rep++) {
            for (i = 0; i < 260; i++) mst_i2s_sample((i / 10) % 2 ? 1800 : 0);
            for (i = 0; i < 40; i++) mst_i2s_sample(0);
        }
    }
}

/* ---------------- 五个任务共享状态与队列 ---------------- */
typedef struct {
    int node, temp, humi, d3, d4, seq, online, sig, level;
} mst_sample_t;

static int mst_scene = 1;
static int mst_page = 0;
static int mst_set_item = 0;
static int mst_alarm_level = 0;
static int mst_voice_level = 0;
static int mst_node_level[3];
static unsigned long mst_last_alert_log = 0;
static int mst_temp[3];
static int mst_humi[3];
static int mst_d3[3];
static int mst_d4[3];
static int mst_seq[3];
static int mst_online[3];
static int mst_sig[3];
static int mst_prev_smoke[3];
static int mst_room_temp = 0, mst_room_humi = 0;
static unsigned long mst_now_ms = 0;
static unsigned long mst_last_voice = 0, mst_last_uart = 0, mst_last_log = 0, mst_last_ui = 0;
static int mst_th_temp_warn = 350, mst_th_temp_alarm = 450, mst_th_humi = 850;
static int mst_th_smoke_warn = 35, mst_th_smoke_alarm = 60;
static int mst_key_sw = 0, mst_key_ok = 0, mst_key_back = 0;
static int mst_enc_prev = 0, mst_enc_acc = 0;

static mst_sample_t mst_q_ui[8];
static int mst_q_ui_h = 0, mst_q_ui_t = 0;
static int mst_q_voice[8];
static int mst_q_voice_h = 0, mst_q_voice_t = 0;
static char mst_q_log[4][128];
static int mst_q_log_h = 0, mst_q_log_t = 0;
static int mst_q_log_urgent = 0;

static char mst_hist[4][96];
static int mst_hist_n = 0;
static int mst_curve_t[2][32];
static int mst_curve_h[2][32];
static int mst_curve_i = 0;

static void mst_qpush_voice(int level)
{
    int next = (mst_q_voice_t + 1) % 8;
    if (next == mst_q_voice_h) return;
    mst_q_voice[mst_q_voice_t] = level;
    mst_q_voice_t = next;
}

static void mst_qpush_log(const char *line, int urgent)
{
    int next = (mst_q_log_t + 1) % 4;
    if (line && next != mst_q_log_h) {
        strncpy(mst_q_log[mst_q_log_t], line, 127);
        mst_q_log[mst_q_log_t][127] = '\0';
        mst_q_log_t = next;
    }
    if (urgent) mst_q_log_urgent = 1;
}

static void mst_hist_add(const char *line)
{
    int i;
    for (i = 3; i > 0; i--) strcpy(mst_hist[i], mst_hist[i - 1]);
    strncpy(mst_hist[0], line, 95);
    mst_hist[0][95] = '\0';
    if (mst_hist_n < 4) mst_hist_n++;
}

static int mst_enc_poll(void)
{
    static const signed char table[16] = {0,-1,1,0, 1,0,0,-1, -1,0,0,1, 0,1,-1,0};
    int a = tile_gpio_read("PA0") ? 1 : 0;
    int b = tile_gpio_read("PA1") ? 1 : 0;
    int cur = (a << 1) | b;
    int idx = (mst_enc_prev << 2) | cur;
    int d = table[idx & 15];
    mst_enc_prev = cur;
    mst_enc_acc += d;
    if (mst_enc_acc >= 4) { mst_enc_acc = 0; return 1; }
    if (mst_enc_acc <= -4) { mst_enc_acc = 0; return -1; }
    return 0;
}

static void master_init(int scene)
{
    mst_scene = scene;
    mst_page = 0;
    mst_set_item = 0;
    mst_alarm_level = 0;
    mst_voice_level = 0;
    mst_last_voice = 0; mst_last_uart = 0; mst_last_log = 0; mst_last_ui = 0; mst_last_alert_log = 0;
    mst_q_ui_h = mst_q_ui_t = 0;
    mst_q_voice_h = mst_q_voice_t = 0;
    mst_q_log_h = mst_q_log_t = 0;
    mst_q_log_urgent = 0;
    mst_hist_n = 0;
    mst_curve_i = 0;
    mst_tft_init();
    mst_sd_init();
    mst_gpio_out("PC10", 0);
    mst_gpio_out("PC11", 0);
    mst_gpio_out("PC12", 0);
    tile_gpio_init("PA0", TILE_GPIO_IN_PULLUP);
    tile_gpio_init("PA1", TILE_GPIO_IN_PULLUP);
    tile_gpio_init("PA2", TILE_GPIO_IN_PULLUP);
    mst_tft_fill(0, 0, 240, 320, MST_BLUE);
    if (mst_scene == 2) mst_tft_text(12, 110, "CHARGING MONITOR", MST_WHITE, 2);
    else mst_tft_text(12, 110, "GREENHOUSE MONITOR", MST_WHITE, 2);
    mst_tft_text(12, 150, "F407 + NRF24 + TFT", MST_WHITE, 1);
    mst_tft_text(12, 170, "TF / MAX98357 / ENC", MST_WHITE, 1);
}

static void master_set_keys(int sw_ev, int ok_ev, int back_ev)
{
    mst_key_sw = sw_ev;
    mst_key_ok = ok_ev;
    mst_key_back = back_ev;
}

static void mst_eval_node(int node, int temp_x10, int humi, int d3, int d4, int seq, int online, int sig)
{
    int lvl = 0, voice = 0;
    mst_temp[node] = temp_x10;
    mst_humi[node] = humi;
    mst_d3[node] = d3;
    mst_d4[node] = d4;
    mst_seq[node] = seq;
    mst_online[node] = online;
    mst_sig[node] = sig;
    if (!online) {
        mst_node_level[node] = 0;
        return;
    }
    if (mst_scene == 2) {
        int flame = d4 & 0xFF;
        int person = (d4 >> 8) & 1;
        int warmup = (d4 >> 9) & 1;
        int smoke = d3;
        int prev = mst_prev_smoke[node];
        mst_prev_smoke[node] = smoke;
        if (warmup) {
            lvl = (temp_x10 >= mst_th_temp_alarm) ? 2 : (temp_x10 >= mst_th_temp_warn ? 1 : 0);
        } else if (flame > 0) {
            lvl = 3;
        } else if (temp_x10 >= mst_th_temp_alarm || smoke >= mst_th_smoke_alarm) {
            lvl = 2;
        } else if (temp_x10 >= mst_th_temp_warn || smoke >= mst_th_smoke_warn ||
                   (prev >= mst_th_smoke_warn && smoke > prev + 4)) {
            lvl = 1;
        }
        if (lvl >= 2) {
            /* 有人：优先语音疏散；无人：只屏幕提示 + 远程告警（无人时不做语音） */
            voice = person ? (lvl >= 3 ? 3 : 2) : 0;
        } else if (lvl == 1) {
            voice = 1;
        }
    } else {
        int light_pct = d3;
        int soil_pct = d4;
        if (temp_x10 >= mst_th_temp_alarm || light_pct < 20 || soil_pct < 25) lvl = 2;
        else if (temp_x10 >= mst_th_temp_warn || humi >= mst_th_humi || light_pct < 35 || soil_pct < 35) lvl = 1;
        voice = (lvl >= 2) ? 2 : (lvl == 1 ? 1 : 0);
    }
    mst_node_level[node] = lvl;
    if (voice > mst_voice_level) mst_voice_level = voice;
}

static void master_task_acquire(int n1_t, int n1_h, int n1_d3, int n1_d4, int n1_seq, int n1_on, int n1_sig,
                                int n2_t, int n2_h, int n2_d3, int n2_d4, int n2_seq, int n2_on, int n2_sig)
{
    int max_lvl = 0;
    int i;
    mst_now_ms = (unsigned long)tile_millis();
    mst_voice_level = 0;
    mst_eval_node(1, n1_t, n1_h, n1_d3, n1_d4, n1_seq, n1_on, n1_sig);
    mst_eval_node(2, n2_t, n2_h, n2_d3, n2_d4, n2_seq, n2_on, n2_sig);
    for (i = 1; i <= 2; i++) {
        if (mst_node_level[i] > max_lvl) max_lvl = mst_node_level[i];
    }
    mst_alarm_level = max_lvl;
    if (mst_alarm_level >= 2 && mst_now_ms - mst_last_alert_log >= 10000UL) {
        char line[128];
        mst_last_alert_log = mst_now_ms;
        snprintf(line, sizeof(line), "%lu,%d,N1,T%d.%d,H%d,L%d,S%d,LINK%d,N2,T%d.%d,H%d,L%d,S%d,LINK%d,ALARM%d",
                 mst_now_ms, mst_scene,
                 n1_t / 10, n1_t % 10, n1_h, n1_d3, n1_d4, n1_on,
                 n2_t / 10, n2_t % 10, n2_h, n2_d3, n2_d4, n2_on, mst_alarm_level);
        mst_qpush_log(line, 1);
    }
    if (mst_voice_level > 0 && mst_now_ms - mst_last_voice >= (mst_alarm_level >= 2 ? 3000UL : 5000UL)) {
        mst_qpush_voice(mst_voice_level);
    }
    /* 曲线历史：环形保存两节点温度/湿度 */
    mst_curve_t[0][mst_curve_i] = n1_t;
    mst_curve_t[1][mst_curve_i] = n2_t;
    mst_curve_h[0][mst_curve_i] = n1_h;
    mst_curve_h[1][mst_curve_i] = n2_h;
    mst_curve_i = (mst_curve_i + 1) & 31;
    /* UI 采样队列：只在非阻塞情况下记录，UI 任务从最新状态取数 */
    {
        int next = (mst_q_ui_t + 1) % 8;
        if (next != mst_q_ui_h) {
            mst_q_ui[mst_q_ui_t].node = 1;
            mst_q_ui[mst_q_ui_t].temp = n1_t;
            mst_q_ui[mst_q_ui_t].humi = n1_h;
            mst_q_ui[mst_q_ui_t].level = mst_alarm_level;
            mst_q_ui_t = next;
        }
    }
}

static void mst_ui_redraw(void)
{
    char buf[32];
    int i;
    int y;
    unsigned short bg = MST_BLACK;
    mst_tft_fill(0, 0, 240, 320, bg);
    mst_tft_fill(0, 0, 240, 28, mst_alarm_level >= 2 ? MST_RED : (mst_alarm_level == 1 ? MST_ORANGE : MST_BLUE));
    mst_tft_text(6, 7, mst_scene == 2 ? "CHARGING ROOM" : "GREENHOUSE", MST_WHITE, 2);
    snprintf(buf, sizeof(buf), "PAGE %d/4", mst_page + 1);
    mst_tft_text(180, 10, buf, MST_WHITE, 1);
    y = 36;
    if (mst_page == 0) {
        mst_tft_text(6, y, "OVERVIEW / LIVE DATA", MST_YELLOW, 1); y += 18;
        snprintf(buf, sizeof(buf), "ROOM T%d H%d", mst_room_temp, mst_room_humi);
        mst_tft_text(6, y, buf, MST_WHITE, 1); y += 16;
        mst_tft_text(6, y, "NODE 1 (A)", MST_GREEN, 1); y += 16;
        snprintf(buf, sizeof(buf), "T:%d.%d H:%d", mst_temp[1] / 10, mst_temp[1] % 10, mst_humi[1]);
        mst_tft_text(6, y, buf, mst_online[1] ? MST_WHITE : MST_GRAY, 2); y += 20;
        snprintf(buf, sizeof(buf), "D3:%d D4:%d", mst_d3[1], mst_d4[1]);
        mst_tft_text(6, y, buf, MST_WHITE, 1); y += 16;
        snprintf(buf, sizeof(buf), "SEQ:%d SIG:%d %s", mst_seq[1], mst_sig[1], mst_online[1] ? "ONLINE" : "OFFLINE");
        mst_tft_text(6, y, buf, mst_online[1] ? MST_GREEN : MST_RED, 1); y += 20;
        mst_tft_text(6, y, "NODE 2 (B)", MST_GREEN, 1); y += 16;
        snprintf(buf, sizeof(buf), "T:%d.%d H:%d", mst_temp[2] / 10, mst_temp[2] % 10, mst_humi[2]);
        mst_tft_text(6, y, buf, mst_online[2] ? MST_WHITE : MST_GRAY, 2); y += 20;
        snprintf(buf, sizeof(buf), "D3:%d D4:%d", mst_d3[2], mst_d4[2]);
        mst_tft_text(6, y, buf, MST_WHITE, 1); y += 16;
        snprintf(buf, sizeof(buf), "SEQ:%d SIG:%d %s", mst_seq[2], mst_sig[2], mst_online[2] ? "ONLINE" : "OFFLINE");
        mst_tft_text(6, y, buf, mst_online[2] ? MST_GREEN : MST_RED, 1); y += 20;
        snprintf(buf, sizeof(buf), "TEMP DIFF: %d.%d", (mst_temp[1] - mst_temp[2]) / 10, (mst_temp[1] - mst_temp[2]) % 10);
        mst_tft_text(6, y, buf, MST_YELLOW, 1); y += 18;
        snprintf(buf, sizeof(buf), "ALARM LEVEL: %d", mst_alarm_level);
        mst_tft_text(6, y, buf, mst_alarm_level >= 2 ? MST_RED : (mst_alarm_level == 1 ? MST_ORANGE : MST_GREEN), 2);
    } else if (mst_page == 1) {
        int gx, gy;
        mst_tft_text(6, y, "CURVES (TEMP / HUMI)", MST_YELLOW, 1); y += 20;
        mst_tft_hline(20, 220, 60, MST_DARK); mst_tft_hline(20, 220, 170, MST_DARK);
        mst_tft_vline(20, 60, 170, MST_DARK); mst_tft_vline(220, 60, 170, MST_DARK);
        for (i = 1; i < 32; i++) {
            int p = (mst_curve_i + i - 2) & 31;
            int c = (mst_curve_i + i - 1) & 31;
            int x0 = 20 + (i - 1) * 6;
            int x1 = 20 + i * 6;
            int y0 = 170 - (mst_curve_t[0][p] > 600 ? 600 : mst_curve_t[0][p]) * 100 / 600;
            int y1 = 170 - (mst_curve_t[0][c] > 600 ? 600 : mst_curve_t[0][c]) * 100 / 600;
            mst_tft_line(x0, y0, x1, y1, MST_RED);
            y0 = 170 - (mst_curve_h[0][p] > 100 ? 100 : mst_curve_h[0][p]);
            y1 = 170 - (mst_curve_h[0][c] > 100 ? 100 : mst_curve_h[0][c]);
            mst_tft_line(x0, y0, x1, y1, MST_GREEN);
        }
        y = 180;
        snprintf(buf, sizeof(buf), "N1 T%d.%d H%d", mst_temp[1] / 10, mst_temp[1] % 10, mst_humi[1]);
        mst_tft_text(6, y, buf, MST_RED, 1); y += 16;
        snprintf(buf, sizeof(buf), "N2 T%d.%d H%d", mst_temp[2] / 10, mst_temp[2] % 10, mst_humi[2]);
        mst_tft_text(6, y, buf, MST_GREEN, 1); y += 20;
        mst_tft_text(6, y, "RED:TEMP  GREEN:HUMI", MST_GRAY, 1);
        (void)gx; (void)gy;
    } else if (mst_page == 2) {
        mst_tft_text(6, y, "HISTORY / TF CSV", MST_YELLOW, 1); y += 22;
        if (mst_hist_n == 0) {
            mst_tft_text(6, y, "NO RECORD YET", MST_GRAY, 1); y += 18;
        } else {
            for (i = 0; i < mst_hist_n && i < 4; i++) {
                mst_tft_text(4, y, mst_hist[i], MST_WHITE, 1);
                y += 28;
            }
        }
        y = 250;
        snprintf(buf, sizeof(buf), "LOG SECTOR:%lu", mst_sd_sector);
        mst_tft_text(6, y, buf, MST_GRAY, 1);
        mst_tft_text(6, y + 18, "FLUSH EVERY RECORD", MST_GRAY, 1);
    } else {
        int items[5];
        const char *names[5] = {"TEMP WARN", "TEMP ALARM", "HUMI MAX", "SMOKE WARN", "SMOKE ALARM"};
        items[0] = mst_th_temp_warn; items[1] = mst_th_temp_alarm; items[2] = mst_th_humi;
        items[3] = mst_th_smoke_warn; items[4] = mst_th_smoke_alarm;
        mst_tft_text(6, y, "SETTINGS (ENC +/-)", MST_YELLOW, 1); y += 22;
        for (i = 0; i < 5; i++) {
            unsigned short col = (i == mst_set_item) ? MST_YELLOW : MST_WHITE;
            snprintf(buf, sizeof(buf), "%s %d", names[i], items[i]);
            mst_tft_text(6, y, buf, col, 1);
            y += 22;
        }
        mst_tft_text(6, 260, "SW=ITEM  OK=NEXT PAGE", MST_GRAY, 1);
        snprintf(buf, sizeof(buf), "N1:%d N2:%d", mst_node_level[1], mst_node_level[2]);
        mst_tft_text(6, 280, buf, MST_WHITE, 1);
    }
}

static void master_task_ui(void)
{
    int d = mst_enc_poll();
    while (mst_q_ui_h != mst_q_ui_t) {
        mst_q_ui_h = (mst_q_ui_h + 1) % 8;
    }
    int dirty = 0;
    if (mst_key_sw == 3) {
        if (mst_page == 3) mst_set_item = (mst_set_item + 1) % 5;
        else mst_page = (mst_page + 1) % 4;
        dirty = 1;
    }
    if (mst_key_ok == 3) { mst_page = (mst_page + 1) % 4; dirty = 1; }
    if (mst_key_back == 3) { mst_page = (mst_page + 3) % 4; dirty = 1; }
    mst_key_sw = mst_key_ok = mst_key_back = 0;
    if (d != 0) {
        if (mst_page == 3) {
            if (mst_set_item == 0) mst_th_temp_warn += d * 5;
            else if (mst_set_item == 1) mst_th_temp_alarm += d * 5;
            else if (mst_set_item == 2) mst_th_humi += d * 5;
            else if (mst_set_item == 3) mst_th_smoke_warn += d;
            else mst_th_smoke_alarm += d;
            if (mst_th_temp_alarm < mst_th_temp_warn) mst_th_temp_alarm = mst_th_temp_warn;
            if (mst_th_smoke_alarm < mst_th_smoke_warn) mst_th_smoke_alarm = mst_th_smoke_warn;
        } else {
            mst_page = (mst_page + (d > 0 ? 1 : 3)) % 4;
        }
        dirty = 1;
    }
    if (!dirty && mst_now_ms - mst_last_ui < 400UL) return;
    mst_last_ui = mst_now_ms;
    mst_ui_redraw();
}

static void master_task_voice(void)
{
    while (mst_q_voice_h != mst_q_voice_t) {
        int lvl = mst_q_voice[mst_q_voice_h];
        mst_q_voice_h = (mst_q_voice_h + 1) % 8;
        if (lvl > 0) {
            mst_voice_play(lvl);
            mst_last_voice = mst_now_ms;
        }
    }
}

static void master_task_storage(void)
{
    unsigned long interval = (mst_scene == 2) ? 300000UL : 60000UL;
    char line[128];
    while (mst_q_log_h != mst_q_log_t) {
        mst_hist_add(mst_q_log[mst_q_log_h]);
        mst_sd_append_csv(mst_q_log[mst_q_log_h]);
        mst_sd_flush();
        mst_q_log_h = (mst_q_log_h + 1) % 4;
    }
    if (mst_q_log_urgent) {
        mst_q_log_urgent = 0;
        mst_now_ms = (unsigned long)tile_millis();
        return;
    }
    if (mst_now_ms - mst_last_log < interval) return;
    snprintf(line, sizeof(line), "%lu,%d,N1,T%d.%d,H%d,L%d,S%d,LINK%d,N2,T%d.%d,H%d,L%d,S%d,LINK%d,ALARM%d",
             mst_now_ms, mst_scene,
             mst_temp[1] / 10, mst_temp[1] % 10, mst_humi[1], mst_d3[1], mst_d4[1], mst_online[1],
             mst_temp[2] / 10, mst_temp[2] % 10, mst_humi[2], mst_d3[2], mst_d4[2], mst_online[2], mst_alarm_level);
    mst_hist_add(line);
    mst_sd_append_csv(line);
    mst_sd_flush();
    mst_last_log = mst_now_ms;
}

static void master_task_uart(void)
{
    char json[384];
    int dt = mst_temp[1] - mst_temp[2];
    if (mst_now_ms - mst_last_uart < 2000UL) return;
    mst_last_uart = mst_now_ms;
    snprintf(json, sizeof(json),
             "{\"ts\":%lu,\"scene\":%d,\"room\":{\"t\":%d,\"h\":%d},"
             "\"n1\":{\"t\":%d,\"h\":%d,\"d3\":%d,\"d4\":%d,\"seq\":%d,\"on\":%d,\"sig\":%d,\"lvl\":%d},"
             "\"n2\":{\"t\":%d,\"h\":%d,\"d3\":%d,\"d4\":%d,\"seq\":%d,\"on\":%d,\"sig\":%d,\"lvl\":%d},"
             "\"dt\":%d,\"alarm\":%d}\n",
             mst_now_ms, mst_scene, mst_room_temp, mst_room_humi,
             mst_temp[1], mst_humi[1], mst_d3[1], mst_d4[1], mst_seq[1], mst_online[1], mst_sig[1], mst_node_level[1],
             mst_temp[2], mst_humi[2], mst_d3[2], mst_d4[2], mst_seq[2], mst_online[2], mst_sig[2], mst_node_level[2],
             dt, mst_alarm_level);
    tile_uart_send("USART1", json);
}

static void master_inputs(int room_t, int room_h, int sw_ev, int ok_ev, int back_ev)
{
    mst_room_temp = room_t;
    mst_room_humi = room_h;
    master_set_keys(sw_ev, ok_ev, back_ev);
}
`

func masterInitChain(p *Project, add func(typ, label string, x, y float32, params map[string]string) *Block, x, y float32) []*Block {
	bs := []*Block{
		add("uart.init", "网关串口 USART1 (PA9/PA10 115200，JSON 上报 ESP32-C3)", x, y, map[string]string{
			"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
		}),
		add("component.init", "值班室/门卫室 SHT20 温湿度 (I2C1 PB6/PB7 0x40)", x, y+75, map[string]string{
			"component": "th_i2c", "instance": "room_th", "model": "SHT20", "pin": "-", "bus": "I2C1", "address": "0x40", "scl": "PB6", "sda": "PB7",
		}),
		add("rf24.link_init", "nRF24L01 可靠链路初始化（主机，共享 SPI1，CS PA4，CE PB9）", x, y+150, map[string]string{
			"role": "主机", "node_id": "0", "spi": "SPI1", "sck": "PA5", "mosi": "PA7", "miso": "PA6",
			"cs": "PA4", "ce": "PB9", "irq": "PB10", "channel": "40",
		}),
		add("key.init", "编码器按键 SW (PA2)", x, y+225, map[string]string{
			"index": "0", "pin": "PA2", "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
		}),
		add("key.init", "KEY_OK (PB4) 下一页/设置", x, y+300, map[string]string{
			"index": "1", "pin": "PB4", "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
		}),
		add("key.init", "KEY_BACK (PB5) 上一页", x, y+375, map[string]string{
			"index": "2", "pin": "PB5", "active": "低电平有效（按下接地）", "pull": "内部上拉", "debounce_ms": "20", "long_ms": "800", "double_ms": "250",
		}),
	}
	return bs
}

func buildDistMaster(scene int) *Project {
	greenhouse := scene == 1
	id := "dist-charging-master"
	name := "充电间主机（F407VET6 彩屏/语音/TF/网关）"
	desc := "分布式充电间环境与安全监测系统 · 主机（STM32F407VET6，门卫室）：共享 SPI1 接 ST7789 240x320 彩屏(CS PB0/DC PB1/RST PB2/BL PB3) 与 nRF24L01(CS PA4/CE PB9/IRQ PB10)，SHT20 门卫室温湿度(I2C1 PB6/PB7 0x40)；MAX98357+扬声器 I2S(PC10/PC11/PC12)，TF 卡 SPI2(PB13/PB14/PB15/CS PB12) 存 CSV 与 PCM 语音槽，EC11 编码器(PA0/PA1/SW PA2)+按键(PB4/PB5)；USART1(PA9/PA10) 向 ESP32-C3 网关发送汇总 JSON。彩屏四页：总览(两区实时值/区域温差/人员状态)、曲线、历史、设置(两区阈值)；分级判定：温度/烟雾轻度超限预警，烟雾持续升高或温度越上限告警语音重复，明火最高级，有人优先语音疏散、无人仅屏幕+远程；每 5 分钟写 TF 卡一条记录并立即同步，超限另记告警日志；五个队列解耦任务：采集判定、UI、语音、存储、UART 网关。ESP32-C3 HTTP 网关为扩展功能，主机已预留 JSON 协议。"
	if greenhouse {
		id = "dist-greenhouse-master"
		name = "温室主机（F407VET6 彩屏/语音/TF/网关）"
		desc = "分布式温室环境监测与语音预警系统 · 主机（STM32F407VET6，值班室）：共享 SPI1 接 ST7789 240x320 彩屏(CS PB0/DC PB1/RST PB2/BL PB3) 与 nRF24L01(CS PA4/CE PB9/IRQ PB10)，SHT20 值班室温湿度(I2C1 PB6/PB7 0x40)；MAX98357+扬声器 I2S(PC10/PC11/PC12)，TF 卡 SPI2(PB13/PB14/PB15/CS PB12) 存历史 CSV 与 PCM 语音槽，EC11 编码器(PA0/PA1/SW PA2)+按键(PB4/PB5)；USART1(PA9/PA10) 向 ESP32-C3 网关发送汇总 JSON。彩屏四页：总览(两棚实时值/棚间温差/告警)、曲线、历史、设置；超限标红、语音播报、按天存 CSV；五个队列解耦任务：采集判定、UI、语音、存储、UART 网关。ESP32-C3 HTTP 网关为扩展功能，主机已预留 JSON 协议。"
	}
	p := NewProject(id, "STM32F407VET6")
	p.Description = desc
	p.Name = name
	main := p.Main()
	add := func(typ, label string, x, y float32, params map[string]string) *Block {
		b := p.AddBlock(main, typ, x, y)
		if b == nil {
			return nil
		}
		if label != "" {
			b.Label = label
		}
		for k, v := range params {
			b.Params[k] = v
		}
		return b
	}
	link := func(from, fromPort, to, toPort string) {
		p.AddEdge(main, from, fromPort, to, toPort)
	}
	chain := func(bs []*Block) {
		for i := 0; i+1 < len(bs); i++ {
			if bs[i] != nil && bs[i+1] != nil {
				link(bs[i].ID, "out", bs[i+1].ID, "in")
			}
		}
	}

	inits := masterInitChain(p, add, 40, 40)
	helper := add("code.global", "ST7789/TF卡/MAX98357/编码器驱动 + 五任务队列辅助函数（文件作用域）", 40, 500, map[string]string{
		"code": distMasterHelper,
	})
	sceneVal := "1"
	sceneTitle := "温室"
	if !greenhouse {
		sceneVal = "2"
		sceneTitle = "充电间"
	}
	initMaster := add("code.custom", "初始化ST7789/ TF卡/ MAX98357/ 编码器（"+sceneTitle+"场景）", 40, 580, map[string]string{
		"code": "master_init(" + sceneVal + ");",
	})
	inits = append(inits, helper, initMaster)
	chain(inits)

	loop := add("flow.loop", "主循环：五个队列解耦任务按 50ms 节拍推进", 420, 40, map[string]string{"condition": "1"})
	if inits[len(inits)-1] != nil {
		link(inits[len(inits)-1].ID, "out", loop.ID, "in")
	}
	body := []*Block{
		add("key.scan", "扫描编码器按键 SW / KEY_OK / KEY_BACK", 680, 40, nil),
		add("key.read", "读取 SW 事件", 680, 100, map[string]string{"index": "0", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "sw_ev"}),
		add("key.read", "读取 KEY_OK 事件", 680, 160, map[string]string{"index": "1", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "ok_ev"}),
		add("key.read", "读取 KEY_BACK 事件", 680, 220, map[string]string{"index": "2", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "back_ev"}),
		add("component.read", "读 SHT20 室温", 680, 285, map[string]string{"component": "th_i2c", "instance": "room_th", "model": "SHT20", "channel": "temperature", "variable": "room_temp"}),
		add("component.read", "读 SHT20 湿度", 680, 345, map[string]string{"component": "th_i2c", "instance": "room_th", "model": "SHT20", "channel": "humidity", "variable": "room_humi"}),
		add("rf24.link_poll", "轮询两节点可靠帧并回送 ACK", 680, 405, map[string]string{"variable": "rf_rx"}),
	}
	chain(body)
	// Node 1 / Node 2 fields
	y := 470
	for node := 1; node <= 2; node++ {
		pf := fmtNodePrefix(node)
		fields := []struct{ field, varname, label string }{
			{"字段1", pf + "_temp", "温度×10"},
			{"字段2", pf + "_humi", "湿度"},
			{"字段3", pf + "_d3", "数据3（光照/烟雾）"},
			{"字段4", pf + "_d4", "数据4（土壤/火焰+人员+预热）"},
			{"帧序号", pf + "_seq", "帧序号"},
			{"在线状态", pf + "_online", "在线状态"},
			{"信号质量", pf + "_sig", "信号质量"},
		}
		for _, f := range fields {
			body = append(body, add("rf24.link_read", fmt.Sprintf("读取节点%d %s", node, f.label), 680, float32(y), map[string]string{
				"node_id": fmt.Sprintf("%d", node), "field": f.field, "variable": f.varname,
			}))
			y += 60
		}
	}
	if len(body) > 1 {
		chain(body)
	}
	loopLast := body[len(body)-1]
	inputs := add("code.custom", "写入室温/按键事件到 UI 任务共享区", 1020, 40, map[string]string{
		"code": "master_inputs(room_temp, room_humi, sw_ev, ok_ev, back_ev);",
	})
	task1 := add("code.custom", "任务1 采集与阈值/告警判定（采样队列）", 1020, 120, map[string]string{
		"code": "master_task_acquire(n1_temp, n1_humi, n1_d3, n1_d4, n1_seq, n1_online, n1_sig, n2_temp, n2_humi, n2_d3, n2_d4, n2_seq, n2_online, n2_sig);",
	})
	task2 := add("code.custom", "任务2 彩屏四页 UI（编码器/按键）", 1020, 200, map[string]string{
		"code": "master_task_ui();",
	})
	task3 := add("code.custom", "任务3 语音播报调度（MAX98357 + TF语音槽）", 1020, 280, map[string]string{
		"code": "master_task_voice();",
	})
	task4 := add("code.custom", "任务4 TF 卡 CSV/告警日志（写入即同步）", 1020, 360, map[string]string{
		"code": "master_task_storage();",
	})
	task5 := add("code.custom", "任务5 UART JSON 上报 ESP32-C3 网关", 1020, 440, map[string]string{
		"code": "master_task_uart();",
	})
	delay := add("flow.delay", "50ms 任务节拍", 1020, 520, map[string]string{"ms": "50"})
	chain([]*Block{inputs, task1, task2, task3, task4, task5, delay})
	if loopLast != nil && inputs != nil {
		link(loopLast.ID, "out", inputs.ID, "in")
	}
	if loop != nil && body[0] != nil {
		link(loop.ID, "body", body[0].ID, "in")
	}

	// Variables
	vars := []struct{ name, typ, init, comment string }{
		{"sw_ev", "int", "0", "编码器按键 SW 事件"},
		{"ok_ev", "int", "0", "KEY_OK 事件"},
		{"back_ev", "int", "0", "KEY_BACK 事件"},
		{"room_temp", "int", "0", "SHT20 值班室/门卫室温度 ℃"},
		{"room_humi", "int", "0", "SHT20 湿度 %RH"},
		{"rf_rx", "int", "0", "主机轮询收到有效帧标志"},
		{"n1_temp", "int", "0", "节点1 温度×10"},
		{"n1_humi", "int", "0", "节点1 湿度"},
		{"n1_d3", "int", "0", "节点1 数据3"},
		{"n1_d4", "int", "0", "节点1 数据4（打包）"},
		{"n1_seq", "int", "0", "节点1 帧序号"},
		{"n1_online", "int", "0", "节点1 在线标志"},
		{"n1_sig", "int", "0", "节点1 信号质量 0~100"},
		{"n2_temp", "int", "0", "节点2 温度×10"},
		{"n2_humi", "int", "0", "节点2 湿度"},
		{"n2_d3", "int", "0", "节点2 数据3"},
		{"n2_d4", "int", "0", "节点2 数据4（打包）"},
		{"n2_seq", "int", "0", "节点2 帧序号"},
		{"n2_online", "int", "0", "节点2 在线标志"},
		{"n2_sig", "int", "0", "节点2 信号质量 0~100"},
	}
	for _, v := range vars {
		p.AddVariable(v.name, v.typ, v.init, v.comment)
	}
	p.NormalizeVariables()
	return p
}

func fmtNodePrefix(node int) string {
	if node == 1 {
		return "n1"
	}
	return "n2"
}

func buildDistGreenhouseMaster() *Project { return buildDistMaster(1) }
func buildDistChargingMaster() *Project   { return buildDistMaster(2) }
