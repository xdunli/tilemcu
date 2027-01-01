/*
 * bsp_cmsis.c - CMSIS board support package.
 * Used with an official vendor CMSIS-Pack DFP (device header + system source +
 * startup vector table). All peripheral access goes through weak bsp_hw_* hooks
 * so board-specific pin/peripheral mappings can be overridden without touching
 * the application code. Tick timing and low-power entry use Cortex-M
 * CMSIS intrinsics (SysTick / __WFI).
 */
#include "bsp_vendor.h"
#include "bsp_hal.h"
#include "bsp_model_ids.h"
#include <stddef.h>
#include <string.h>

#ifndef __WEAK
#if defined(__GNUC__)
#define __WEAK __attribute__((weak))
#elif defined(__CC_ARM) || defined(__ARMCC_VERSION)
#define __WEAK __weak
#elif defined(__ICCARM__)
#define __WEAK __weak
#else
#define __WEAK
#endif
#endif

extern void SystemInit(void);
extern void SystemCoreClockUpdate(void);
extern void SystemClock_Config(void);

static volatile uint32_t g_bsp_ticks;

void SysTick_Handler(void)
{
    g_bsp_ticks++;
}

void SystemClock_Config(void)
{
    /* Board clock tree is configured through the vendor SystemInit(); users may
       override this weak hook with an explicit PLL/clock setup. */
}

__WEAK void SystemCoreClockUpdate(void)
{
}

/* ===== Weak hardware hooks: override in board files for exact pin routing ===== */
__WEAK void bsp_hw_uart_write(const char *instance, const uint8_t *data, int len)
{
    (void)instance; (void)data; (void)len;
}
__WEAK int bsp_hw_uart_read(const char *instance, uint8_t *buf, int max_len)
{
    (void)instance; (void)buf; (void)max_len;
    return 0;
}
__WEAK void bsp_hw_gpio_write(const char *pin, int level) { (void)pin; (void)level; }
__WEAK int bsp_hw_gpio_read(const char *pin) { (void)pin; return 0; }
__WEAK int bsp_hw_gpio_present(const char *pin) { (void)pin; return 0; }
__WEAK void bsp_hw_gpio_init(const char *pin, const char *mode) { (void)pin; (void)mode; }
__WEAK int bsp_hw_adc_read(const char *instance, int channel) { (void)instance; (void)channel; return 0; }
__WEAK void bsp_hw_pwm_output(const char *timer, const char *channel, int hz, int duty)
{
    (void)timer; (void)channel; (void)hz; (void)duty;
}
__WEAK void bsp_hw_i2c_write_reg(const char *instance, int addr, int reg, int value)
{
    (void)instance; (void)addr; (void)reg; (void)value;
}
__WEAK int bsp_hw_i2c_read_reg(const char *instance, int addr, int reg)
{
    (void)instance; (void)addr; (void)reg; return 0;
}
/* Raw multi-byte I2C primitives. Multi-byte sensor drivers (SHT4x/AHT20/SDP8xx/
 * SEN5x/SPS30/SFM/VEML/VCNL...) must send the register/command once and then
 * stream N bytes in a single transaction; looping read_reg re-sends the
 * register address and is protocol-wrong. Board/arch ports override these. */
__WEAK void bsp_hw_i2c_write_raw(const char *instance, int addr, const uint8_t *data, int len)
{
    (void)instance; (void)addr; (void)data; (void)len;
}
__WEAK int bsp_hw_i2c_read_bytes(const char *instance, int addr, uint8_t *buf, int len)
{
    (void)instance; (void)addr; (void)buf; (void)len; return 0;
}
__WEAK int bsp_hw_i2c_read_reg_bytes(const char *instance, int addr, int reg, uint8_t *buf, int len)
{
    (void)instance; (void)addr; (void)reg; (void)buf; (void)len; return 0;
}
__WEAK uint8_t bsp_hw_spi_transfer(const char *instance, uint8_t value)
{
    (void)instance; (void)value; return 0;
}
__WEAK void bsp_hw_uart_init(const char *instance, int baud, const char *tx, const char *rx)
{
    (void)instance; (void)baud; (void)tx; (void)rx;
}
__WEAK void bsp_hw_i2c_init(const char *instance, int speed, const char *scl, const char *sda)
{
    (void)instance; (void)speed; (void)scl; (void)sda;
}
__WEAK void bsp_hw_i2c_write_bytes(const char *instance, int addr, int control, const uint8_t *data, int len)
{
    int i;
    if (!data || len <= 0) return;
    for (i = 0; i < len; ++i) bsp_hw_i2c_write_reg(instance, addr, control, data[i]);
}
__WEAK int bsp_hw_component_read_model(int driver_id, const char *model, const char *pin, const char *channel, int *out)
{
    (void)driver_id; (void)model; (void)pin; (void)channel; (void)out;
    return 0;
}

/* ===== Core platform ===== */
void bsp_trace(const char *msg)
{
    if (!msg) return;
    bsp_hw_uart_write("debug", (const uint8_t *)msg, (int)strlen(msg));
}

void bsp_platform_init(void)
{
    SystemInit();
    SystemCoreClockUpdate();
    SystemClock_Config();
    (void)SysTick_Config(SystemCoreClock / 1000U);
}

void bsp_delay_ms(unsigned ms)
{
    uint32_t start = g_bsp_ticks;
    while ((g_bsp_ticks - start) < ms) {
        __WFI();
    }
}

unsigned bsp_millis(void)
{
    return (unsigned)g_bsp_ticks;
}

/* ===== GPIO ===== */
struct bsp_vpin { char name[16]; int level; int used; };
static struct bsp_vpin g_vpins[32];

static struct bsp_vpin *bsp_vpin(const char *pin, int create)
{
    int i;
    const char *name = pin ? pin : "?";
    for (i = 0; i < 32; ++i) {
        if (g_vpins[i].used && strcmp(g_vpins[i].name, name) == 0) return &g_vpins[i];
    }
    if (!create) return NULL;
    for (i = 0; i < 32; ++i) {
        if (!g_vpins[i].used) {
            g_vpins[i].used = 1;
            strncpy(g_vpins[i].name, name, sizeof(g_vpins[i].name) - 1);
            g_vpins[i].name[sizeof(g_vpins[i].name) - 1] = '\0';
            g_vpins[i].level = 0;
            return &g_vpins[i];
        }
    }
    return NULL;
}

void bsp_gpio_init(const char *pin, const char *mode)
{
    (void)bsp_vpin(pin, 1);
    bsp_hw_gpio_init(pin, mode);
}

void bsp_gpio_write(const char *pin, int level)
{
    struct bsp_vpin *p = bsp_vpin(pin, 1);
    if (p) p->level = level ? 1 : 0;
    bsp_hw_gpio_write(pin, level ? 1 : 0);
}

void bsp_gpio_toggle(const char *pin)
{
    struct bsp_vpin *p = bsp_vpin(pin, 1);
    int level = p ? (p->level ? 0 : 1) : 0;
    if (p) p->level = level;
    bsp_hw_gpio_write(pin, level);
}

int bsp_gpio_read(const char *pin)
{
    struct bsp_vpin *p;
    if (bsp_hw_gpio_present(pin)) return bsp_hw_gpio_read(pin) ? 1 : 0;
    p = bsp_vpin(pin, 1);
    return p ? p->level : 0;
}

static void (*g_exti_handler)(void);
void bsp_exti_attach(const char *pin, const char *edge, void (*handler)(void))
{
    (void)pin; (void)edge;
    g_exti_handler = handler;
}

/* ===== UART / AT ===== */
static bsp_uart_rx_cb_t g_uart_rx_cb;
static bsp_uart_rx_cb_t g_urc_cb;
static char g_urc_keyword[32];

void bsp_uart_init(const char *instance, int baud, const char *tx, const char *rx)
{
    bsp_hw_uart_init(instance, baud, tx, rx);
}

void bsp_uart_send_bytes(const char *instance, const uint8_t *data, int len)
{
    bsp_hw_uart_write(instance, data, len);
}

void bsp_uart_send(const char *instance, const char *text)
{
    if (!text) return;
    bsp_uart_send_bytes(instance, (const uint8_t *)text, (int)strlen(text));
}

int bsp_uart_recv(const char *instance, uint8_t *buf, int max_len)
{
    return bsp_hw_uart_read(instance, buf, max_len);
}

void bsp_uart_set_rx_callback(const char *instance, bsp_uart_rx_cb_t handler)
{
    (void)instance;
    g_uart_rx_cb = handler;
}

void bsp_at_on_urc(const char *instance, const char *keyword, bsp_uart_rx_cb_t handler)
{
    (void)instance;
    g_urc_cb = handler;
    g_urc_keyword[0] = '\0';
    if (keyword) {
        strncpy(g_urc_keyword, keyword, sizeof(g_urc_keyword) - 1);
        g_urc_keyword[sizeof(g_urc_keyword) - 1] = '\0';
    }
}

int bsp_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len)
{
    uint8_t rx[96];
    int n = 0;
    if (cmd) bsp_uart_send(instance, cmd);
    bsp_delay_ms(timeout_ms > 0 && timeout_ms < 50 ? (unsigned)timeout_ms : 50U);
    n = bsp_uart_recv(instance, rx, (int)sizeof(rx) - 1);
    if (n < 0) n = 0;
    rx[n] = '\0';
    if (resp && resp_len > 0) {
        int copy = n < resp_len - 1 ? n : resp_len - 1;
        memcpy(resp, rx, (size_t)copy);
        resp[copy] = '\0';
    }
    if (g_urc_cb && n > 0 && g_urc_keyword[0]) {
        int i, klen = (int)strlen(g_urc_keyword);
        for (i = 0; i + klen <= n; ++i) {
            if (memcmp(rx + i, g_urc_keyword, (size_t)klen) == 0) {
                g_urc_cb(rx, n);
                break;
            }
        }
    }
    if (g_uart_rx_cb && n > 0) g_uart_rx_cb(rx, n);
    if (!expect || !expect[0]) return 1;
    return strstr((const char *)rx, expect) ? 1 : 0;
}

int bsp_at_wifi_join(const char *instance, const char *ssid, const char *password, int timeout_ms)
{
    char cmd[96];
    size_t p = 0;
    const char *a = "AT+CWJAP=\"";
    while (*a && p + 1 < sizeof(cmd)) cmd[p++] = *a++;
    if (ssid) while (*ssid && p + 4 < sizeof(cmd)) cmd[p++] = *ssid++;
    if (p + 3 < sizeof(cmd)) { cmd[p++] = '"'; cmd[p++] = ','; cmd[p++] = '"'; }
    if (password) while (*password && p + 4 < sizeof(cmd)) cmd[p++] = *password++;
    if (p + 3 < sizeof(cmd)) { cmd[p++] = '"'; cmd[p++] = '\r'; cmd[p++] = '\n'; }
    cmd[p] = '\0';
    return bsp_at_command(instance, cmd, "OK", timeout_ms, NULL, 0);
}

int bsp_at_tcp_connect(const char *instance, const char *host, int port, int timeout_ms)
{
    char cmd[96];
    size_t p = 0;
    const char *a = "AT+CIPSTART=\"TCP\",\"";
    while (*a && p + 1 < sizeof(cmd)) cmd[p++] = *a++;
    if (host) while (*host && p + 4 < sizeof(cmd)) cmd[p++] = *host++;
    if (p + 3 < sizeof(cmd)) { cmd[p++] = '"'; cmd[p++] = ','; cmd[p++] = '"'; }
    if (port == 0) { if (p + 1 < sizeof(cmd)) cmd[p++] = '0'; }
    else {
        char tmp[12]; int n = 0;
        while (port > 0 && n < 12) { tmp[n++] = (char)('0' + port % 10); port /= 10; }
        while (n > 0 && p + 1 < sizeof(cmd)) cmd[p++] = tmp[--n];
    }
    if (p + 3 < sizeof(cmd)) { cmd[p++] = '"'; cmd[p++] = '\r'; cmd[p++] = '\n'; }
    cmd[p] = '\0';
    return bsp_at_command(instance, cmd, "OK", timeout_ms, NULL, 0);
}

int bsp_at_tcp_send(const char *instance, const char *data)
{
    if (data) bsp_uart_send(instance, data);
    return 1;
}

static void bsp_at_cmd_add(char *dst, size_t cap, size_t *pos, const char *s)
{
    if (!dst || !pos || !s) return;
    while (*s && *pos + 1 < cap) dst[(*pos)++] = *s++;
    dst[*pos] = '\0';
}

static void bsp_at_cmd_add_quoted(char *dst, size_t cap, size_t *pos, const char *s)
{
    if (!dst || !pos || cap == 0) return;
    if (*pos + 1 < cap) dst[(*pos)++] = '"';
    if (s) {
        while (*s && *pos + 2 < cap) {
            if (*s == '"' || *s == '\\') dst[(*pos)++] = '\\';
            dst[(*pos)++] = *s++;
        }
    }
    if (*pos + 1 < cap) dst[(*pos)++] = '"';
    dst[*pos] = '\0';
}

static void bsp_at_cmd_add_int(char *dst, size_t cap, size_t *pos, int v)
{
    char tmp[12];
    int n = 0;
    unsigned u;
    if (!dst || !pos) return;
    if (v < 0) {
        if (*pos + 1 < cap) dst[(*pos)++] = '-';
        u = (unsigned)(-(v + 1)) + 1u;
    } else {
        u = (unsigned)v;
    }
    if (u == 0) {
        if (*pos + 1 < cap) dst[(*pos)++] = '0';
    } else {
        while (u > 0 && n < (int)sizeof(tmp)) { tmp[n++] = (char)('0' + u % 10u); u /= 10u; }
        while (n > 0 && *pos + 1 < cap) dst[(*pos)++] = tmp[--n];
    }
    dst[*pos] = '\0';
}

int bsp_at_mqtt_publish(const char *instance, const char *topic, const char *payload, int qos, int timeout_ms)
{
    char cmd[256];
    size_t p = 0;
    if (!topic) return 0;
    cmd[0] = '\0';
    /* ESP-AT 官方格式：AT+MQTTPUB=<LinkID>,<"topic">,<"data">,<qos>,<retain> */
    bsp_at_cmd_add(cmd, sizeof(cmd), &p, "AT+MQTTPUB=0,");
    bsp_at_cmd_add_quoted(cmd, sizeof(cmd), &p, topic);
    bsp_at_cmd_add(cmd, sizeof(cmd), &p, ",");
    bsp_at_cmd_add_quoted(cmd, sizeof(cmd), &p, payload ? payload : "");
    bsp_at_cmd_add(cmd, sizeof(cmd), &p, ",");
    bsp_at_cmd_add_int(cmd, sizeof(cmd), &p, qos);
    bsp_at_cmd_add(cmd, sizeof(cmd), &p, ",0\r\n");
    return bsp_at_command(instance, cmd, "OK", timeout_ms, NULL, 0);
}

/* ===== I2C / SPI / ADC / PWM / system config ===== */
void bsp_i2c_init(const char *instance, int speed, const char *scl, const char *sda)
{
    bsp_hw_i2c_init(instance, speed, scl, sda);
}
void bsp_i2c_set_mode(const char *instance, int mode)
{
    (void)instance; (void)mode;
}
void bsp_i2c_write_reg(const char *instance, int addr, int reg, int value)
{
    bsp_hw_i2c_write_reg(instance, addr, reg, value);
}
void bsp_i2c_write_bytes(const char *instance, int addr, int control, const unsigned char *data, int len)
{
    bsp_hw_i2c_write_bytes(instance, addr, control, data, len);
}
int bsp_i2c_read_reg(const char *instance, int addr, int reg)
{
    return bsp_hw_i2c_read_reg(instance, addr, reg);
}
void bsp_i2c_write_raw(const char *instance, int addr, const unsigned char *data, int len)
{
    if (!data || len <= 0) return;
    bsp_hw_i2c_write_raw(instance, addr, data, len);
}
int bsp_i2c_read_bytes(const char *instance, int addr, unsigned char *buf, int len)
{
    if (!buf || len <= 0) return 0;
    memset(buf, 0, (size_t)len);
    return bsp_hw_i2c_read_bytes(instance, addr, buf, len);
}
int bsp_i2c_read_reg_bytes(const char *instance, int addr, int reg, unsigned char *buf, int len)
{
    if (!buf || len <= 0) return 0;
    memset(buf, 0, (size_t)len);
    return bsp_hw_i2c_read_reg_bytes(instance, addr, reg, buf, len);
}
void bsp_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs)
{
    (void)instance; (void)sck; (void)mosi; (void)miso; (void)cs;
}
uint8_t bsp_spi_transfer(const char *instance, uint8_t value)
{
    return bsp_hw_spi_transfer(instance, value);
}
int bsp_adc_read(const char *instance, int channel)
{
    return bsp_hw_adc_read(instance, channel);
}
void bsp_pwm_output(const char *timer, const char *channel, const char *pin, int hz, int duty)
{
    (void)pin;
    bsp_hw_pwm_output(timer, channel, hz, duty);
}
void bsp_clock_config(const char *source, int sysclk_hz)
{
    (void)source;
    if (sysclk_hz > 0) SystemCoreClock = (uint32_t)sysclk_hz;
}
void bsp_pinmux_config(const char *pin, const char *af)
{
    (void)pin; (void)af;
}
void bsp_nvic_set_priority(const char *irq, int preempt, int sub)
{
    (void)irq; (void)preempt; (void)sub;
}
void bsp_dma_init(const char *instance, const char *channel, const char *direction, int length)
{
    (void)instance; (void)channel; (void)direction; (void)length;
}

/* ===== Component drivers ===== */
#define BSP_COMP_MAX_SLOTS 16
typedef struct {
    char pin[24];
    char pin2[24];
    char pin3[24];
    char bus[16];
    char model[48];
    int addr;
    int adc_ch;
    int used;
} bsp_comp_slot_t;
static bsp_comp_slot_t g_comp_slots[BSP_COMP_MAX_SLOTS];
static int g_comp_slot = 0;
static bsp_comp_slot_t *g_comp = &g_comp_slots[0];
#define g_comp_cur g_comp
#define g_comp_pin (g_comp->pin)
#define g_comp_bus (g_comp->bus)
#define g_comp_model (g_comp->model)
#define g_comp_addr (g_comp->addr)
static int bsp_gap_fix_i2c_addr(const char *md, int addr);
#ifndef g_comp_threshold
#define g_comp_threshold 800
#endif
static int g_comp_power_on = 1;

static void bsp_comp_store(char *dst, size_t n, const char *src)
{
    if (!dst || n == 0) return;
    if (!src) src = "";
    strncpy(dst, src, n - 1);
    dst[n - 1] = '\0';
}

static int bsp_parse_addr(const char *address)
{
    int v = 0;
    if (!address || !address[0] || strcmp(address, "-") == 0) return 0;
    if (address[0] == '0' && (address[1] == 'x' || address[1] == 'X')) {
        const char *p = address + 2;
        while (*p) {
            char c = *p++;
            if (c >= '0' && c <= '9') v = v * 16 + (c - '0');
            else if (c >= 'a' && c <= 'f') v = v * 16 + (c - 'a' + 10);
            else if (c >= 'A' && c <= 'F') v = v * 16 + (c - 'A' + 10);
            else break;
        }
        return v;
    }
    while (*address >= '0' && *address <= '9') v = v * 10 + (*address++ - '0');
    return v;
}

static int bsp_ntc_temp_x100(int adc)
{
    static const int adc_tbl[13] = {3712, 3465, 3146, 2725, 2270, 2048, 1825, 1423, 1084, 814, 609, 455, 260};
    static const int temp_tbl[13] = {-2000, -1000, 0, 1000, 2000, 2500, 3000, 4000, 5000, 6000, 7000, 8000, 10000};
    int i;
    if (adc >= adc_tbl[0]) return temp_tbl[0];
    if (adc <= adc_tbl[12]) return temp_tbl[12];
    for (i = 0; i < 12; ++i) {
        if (adc <= adc_tbl[i] && adc >= adc_tbl[i + 1]) {
            int span = adc_tbl[i] - adc_tbl[i + 1];
            if (span <= 0) span = 1;
            return temp_tbl[i] + (temp_tbl[i + 1] - temp_tbl[i]) * (adc_tbl[i] - adc) / span;
        }
    }
    return 2500;
}

static int bsp_clamp(int v, int lo, int hi) { return v < lo ? lo : (v > hi ? hi : v); }

static int bsp_pin_valid_name(const char *pin)
{
    if (!pin || !pin[0]) return 0;
    if ((pin[0] == 'P' || pin[0] == 'p') && pin[1] && pin[2]) return 1;
    return 0;
}

static void bsp_delay_us_rough(unsigned us)
{
    /* Portable short busy-wait for bit-banged buses; board code may replace. */
    volatile unsigned n = us * 8U;
    while (n--) __NOP();
}

static void bsp_pin_copy(char *dst, size_t cap, const char *src)
{
    size_t n = 0;
    if (!dst || cap == 0) return;
    if (!src) src = "";
    while (*src == ' ' || *src == '\t') ++src;
    while (*src && *src != ' ' && *src != '\t' && *src != ',' && *src != ';' && *src != '|' && n + 1 < cap) {
        char c = *src++;
        if (c >= 'a' && c <= 'z') c = (char)(c - 'a' + 'A');
        dst[n++] = c;
    }
    dst[n] = 0;
}

static int bsp_split_pins(const char *spec, char out[3][24])
{
    int n = 0;
    const char *p = spec;
    if (!spec) return 0;
    while (*p && n < 3) {
        while (*p == ' ' || *p == '\t' || *p == ',' || *p == ';' || *p == '|' || *p == '/') ++p;
        if (!*p) break;
        bsp_pin_copy(out[n], 24, p);
        if (out[n][0]) ++n;
        while (*p && *p != ' ' && *p != '\t' && *p != ',' && *p != ';' && *p != '|' && *p != '/') ++p;
    }
    return n;
}

static int bsp_pin_adc_channel(const char *pin)
{
    if (!pin || !(pin[0] == 'P' || pin[0] == 'p')) return 0;
    if (pin[1] == 'A' || pin[1] == 'a') {
        int ch = pin[2] - '0';
        return (ch >= 0 && ch <= 7) ? ch : 0;
    }
    if (pin[1] == 'B' || pin[1] == 'b') {
        int ch = pin[2] - '0';
        return (ch >= 0 && ch <= 1) ? 8 + ch : 0;
    }
    return 0;
}

/* === BSP-GAP-SENSOR-DRIVER-CORE (ported from tilePlatformSource 2026-12-27) === */
#define BSP_HONEYWELL_STATUS_OK 0
#define BSP_SDP8XX_ADDR 0x40
#define BSP_SDP8XX_CMD_TRIGGER_DP 0x362F
#define BSP_SDP8XX_CMD_TRIGGER_MF 0x3608
#define BSP_SEN5X_ADDR 0x69
#define BSP_SEN5X_CMD_READ_VALUES 0x03C4
#define BSP_SFM3000_ADDR 0x40
#define BSP_SFM3000_CMD_START 0x1000
#define BSP_SFM3000_OFFSET 32000
#define BSP_SFM3000_SCALE 140
#define BSP_SPS30_ADDR 0x69
#define BSP_SPS30_CMD_READ_VALUES 0x0300

typedef struct {
    int pm1p0_x10, pm2p5_x10, pm4p0_x10, pm10p0_x10;
    int rh_x100, t_x200, voc_x10, nox_x10;
} bsp_sen5x_values_t;

typedef struct {
    int status;
    int p_raw14;
    int t_raw11;
} bsp_honeywell_raw_t;

static unsigned char bsp_ow_crc8(const unsigned char *data, int len)
{
    unsigned char crc = 0;
    int i, b;
    for (i = 0; i < len; ++i) {
        crc ^= data[i];
        for (b = 0; b < 8; ++b) crc = (crc & 1) ? (unsigned char)((crc >> 1) ^ 0x8C) : (unsigned char)(crc >> 1);
    }
    return crc;
}

static void bsp_ow_write_byte(const char *pin, unsigned char v)
{
    int b;
    for (b = 0; b < 8; ++b) {
        bsp_gpio_write(pin, 0);
        bsp_delay_ms(0);
        bsp_gpio_write(pin, (v >> b) & 1 ? 1 : 0);
        bsp_delay_ms(0);
        bsp_gpio_write(pin, 1);
    }
}

static unsigned char bsp_ow_read_byte(const char *pin)
{
    unsigned char v = 0;
    int b;
    for (b = 0; b < 8; ++b) {
        bsp_gpio_write(pin, 0);
        bsp_delay_ms(0);
        bsp_gpio_write(pin, 1);
        if (bsp_gpio_read(pin)) v |= (unsigned char)(1u << b);
    }
    return v;
}

static int bsp_ds18b20_read_x100(const char *pin)
{
    unsigned char sp[9];
    int raw, i;
    /* updated 2026-12-26: 1-Wire reset + presence, 0xCC/0x44 convert,
     * 0xBE read scratchpad + CRC, 12bit raw*0.0625C from DS18B20 datasheet */
    bsp_gpio_init(pin, BSP_GPIO_OUT_OD);
    bsp_gpio_write(pin, 0); bsp_delay_ms(1);
    bsp_gpio_write(pin, 1); bsp_delay_ms(1);
    if (bsp_gpio_read(pin)) return 0; /* no presence pulse */
    bsp_ow_write_byte(pin, 0xCC);
    bsp_ow_write_byte(pin, 0x44);
    bsp_gpio_write(pin, 1); bsp_delay_ms(750);
    bsp_gpio_write(pin, 0); bsp_delay_ms(1);
    bsp_gpio_write(pin, 1); bsp_delay_ms(1);
    if (bsp_gpio_read(pin)) return 0;
    bsp_ow_write_byte(pin, 0xCC);
    bsp_ow_write_byte(pin, 0xBE);
    for (i = 0; i < 9; ++i) sp[i] = bsp_ow_read_byte(pin);
    if (bsp_ow_crc8(sp, 8) != sp[8]) return 0;
    raw = (int)(int16_t)(((unsigned int)sp[1] << 8) | sp[0]);
    return raw * 100 / 16; /* 1 LSB = 0.0625 C */
}



static int bsp_gap_crc8(const unsigned char *data, int len)
{
    unsigned char crc = 0xFF;
    int i, b;
    for (i = 0; i < len; ++i) {
        crc ^= data[i];
        for (b = 0; b < 8; ++b) crc = (crc & 0x80) ? (unsigned char)((crc << 1) ^ 0x31) : (unsigned char)(crc << 1);
    }
    return (int)crc;
}

static int bsp_gap_read16_be(const char *bus, int addr, int reg)
{
    unsigned char b[2] = {0, 0};
    if (bsp_i2c_read_reg_bytes(bus, addr, reg, b, 2) != 2) return 0;
    return ((int)b[0] << 8) | (int)b[1];
}

static int bsp_gap_read16_le(const char *bus, int addr, int reg)
{
    unsigned char b[2] = {0, 0};
    if (bsp_i2c_read_reg_bytes(bus, addr, reg, b, 2) != 2) return 0;
    return ((int)b[0]) | ((int)b[1] << 8);
}

static int bsp_i2c_read16_be(const char *bus, int addr, int cmd_hi, int cmd_lo)
{
    unsigned char b[2] = {0, 0};
    if (cmd_hi >= 0) {
        unsigned char c[2] = {(unsigned char)cmd_hi, (unsigned char)cmd_lo};
        bsp_i2c_write_raw(bus, addr, c, 2);
    }
    if (bsp_i2c_read_bytes(bus, addr, b, 2) != 2) return 0;
    return ((int)b[0] << 8) | b[1];
}


static int bsp_th_i2c_read_x100(const char *bus, int addr, const char *md, const char *ch)
{
    int t_x100 = 0, rh_x100 = 0, valid = 0;
    unsigned char d[8];
    if (!md) md = "";
    int model_addr = 0;
    if (strstr(md, "SHT4") || strstr(md, "SHT3") || strstr(md, "SHT85") || strstr(md, "HDC3")) model_addr = 0x44;
    else if (strstr(md, "AHT") || strstr(md, "DHT20")) model_addr = 0x38;
    else if (strstr(md, "Si70") || strstr(md, "HTU21") || strstr(md, "SHT2") || strstr(md, "HDC2") || strstr(md, "HDC1")) model_addr = 0x40;
    else if (strstr(md, "TMP1") || strstr(md, "LM75") || strstr(md, "STLM75") || strstr(md, "NCT75") || strstr(md, "TMP75") ||
             strstr(md, "TMP175") || strstr(md, "ADT74") || strstr(md, "MAX317")) model_addr = 0x48;
    /* gap_parts_s1 carries a generic 0x44 default. Override that generic
     * default with the model's actual 7-bit address (AHT20=0x38, HDC1080=0x40,
     * SHT2x/Si7021=0x40, TMP117/LM75=0x48); keep explicit non-0x44 user
     * addresses untouched. */
    if (addr == 0 || (addr == 0x44 && model_addr != 0 && model_addr != 0x44))
        addr = model_addr ? model_addr : 0x44;
    if (strstr(md, "SHT4")) {
        /* Sensirion SHT4x: 0xFD single shot, 6 bytes = T(2)+CRC, RH(2)+CRC */
        unsigned char c = 0xFD;
        bsp_i2c_write_raw(bus, addr, &c, 1);
        bsp_delay_ms(10);
        if (bsp_i2c_read_bytes(bus, addr, d, 6) == 6 &&
            bsp_gap_crc8(d, 2) == d[2] && bsp_gap_crc8(d + 3, 2) == d[5]) {
            long raw = ((long)d[0] << 8) | d[1];
            long raw_h = ((long)d[3] << 8) | d[4];
            t_x100 = (int)(((-45L * 65535L + 175L * raw) * 100L) / 65535L);
            rh_x100 = (int)(((-6L * 65535L + 125L * raw_h) * 100L) / 65535L);
            if (rh_x100 < 0) rh_x100 = 0;
            if (rh_x100 > 10000) rh_x100 = 10000;
            valid = 1;
        }
    } else if (strstr(md, "AHT") || strstr(md, "DHT20")) {
        /* AHT20/AHT21/DHT20 (AHT20-compatible): calibrate 0xBE 0x08 0x00, trigger 0xAC 0x33 0x00, read 7 bytes */
        unsigned char initc[3] = {0xBE, 0x08, 0x00};
        unsigned char trig[3] = {0xAC, 0x33, 0x00};
        bsp_i2c_write_raw(bus, addr, initc, 3);
        bsp_delay_ms(10);
        bsp_i2c_write_raw(bus, addr, trig, 3);
        bsp_delay_ms(80);
        if (bsp_i2c_read_bytes(bus, addr, d, 7) == 7 && !(d[0] & 0x80)) {
            long rh_raw = ((long)d[1] << 12) | ((long)d[2] << 4) | (d[3] >> 4);
            long t_raw = ((long)(d[3] & 0x0F) << 16) | ((long)d[4] << 8) | d[5];
            t_x100 = (int)(t_raw * 20000L / 1048576L - 5000L);
            rh_x100 = (int)(rh_raw * 10000L / 1048576L);
            valid = 1;
        }
    } else if (strstr(md, "HDC1") || strstr(md, "HDC2")) {
        /* TI HDC1080/HDC2010/HDC2020/HDC2080: 16-bit temperature reg 0x00, humidity reg 0x01 */
        unsigned char t[2], h[2];
        if (bsp_i2c_read_reg_bytes(bus, addr, 0x00, t, 2) == 2 &&
            bsp_i2c_read_reg_bytes(bus, addr, 0x01, h, 2) == 2) {
            long raw_t = ((long)t[0] << 8) | t[1];
            long raw_h = ((long)h[0] << 8) | h[1];
            t_x100 = (int)((raw_t * 16500L) / 65536L - 4000L);
            rh_x100 = (int)((raw_h * 10000L) / 65536L);
            if (rh_x100 > 10000) rh_x100 = 10000;
            valid = 1;
        }
    } else if (strstr(md, "HDC3")) {
        /* TI HDC302x: 0x2400 trigger on demand, 6 bytes with CRC8 (poly 0x31) */
        unsigned char cmd[2] = {0x24, 0x00};
        bsp_i2c_write_raw(bus, addr, cmd, 2);
        bsp_delay_ms(20);
        if (bsp_i2c_read_bytes(bus, addr, d, 6) == 6 &&
            bsp_gap_crc8(d, 2) == d[2] && bsp_gap_crc8(d + 3, 2) == d[5]) {
            long raw_t = ((long)d[0] << 8) | d[1];
            long raw_h = ((long)d[3] << 8) | d[4];
            t_x100 = (int)((raw_t * 16500L) / 65535L - 4000L);
            rh_x100 = (int)((raw_h * 10000L) / 65535L);
            if (rh_x100 > 10000) rh_x100 = 10000;
            valid = 1;
        }
    } else if (strstr(md, "SHT3") || strstr(md, "SHT85")) {
        /* SHT3x/SHT85: 0x2400 high repeatability, 6 bytes = T(2)+CRC, RH(2)+CRC */
        unsigned char cmd[2] = {0x24, 0x00};
        bsp_i2c_write_raw(bus, addr, cmd, 2);
        bsp_delay_ms(20);
        if (bsp_i2c_read_bytes(bus, addr, d, 6) == 6 &&
            bsp_gap_crc8(d, 2) == d[2] && bsp_gap_crc8(d + 3, 2) == d[5]) {
            long raw = ((long)d[0] << 8) | d[1];
            long raw_h = ((long)d[3] << 8) | d[4];
            t_x100 = (int)(((-45L * 65535L + 175L * raw) * 100L) / 65535L);
            rh_x100 = (int)((raw_h * 10000L) / 65535L);
            if (rh_x100 > 10000) rh_x100 = 10000;
            valid = 1;
        }
    } else if (strstr(md, "Si70") || strstr(md, "HTU21") || strstr(md, "SHT2")) {
        /* SHT2x/Si7021/HTU21D: 0xF3 temp, wait 85ms, 3 bytes (2+CRC); 0xF5 RH, wait 25ms */
        unsigned char c = 0xF3;
        bsp_i2c_write_raw(bus, addr, &c, 1);
        bsp_delay_ms(85);
        if (bsp_i2c_read_bytes(bus, addr, d, 3) == 3 && bsp_gap_crc8(d, 2) == d[2]) {
            long raw = (((long)d[0] << 8) | d[1]) & 0xFFFC;
            int t_ok = 1;
            c = 0xF5;
            bsp_i2c_write_raw(bus, addr, &c, 1);
            bsp_delay_ms(25);
            if (bsp_i2c_read_bytes(bus, addr, d, 3) == 3 && bsp_gap_crc8(d, 2) == d[2]) {
                long raw_h = (((long)d[0] << 8) | d[1]) & 0xFFFC;
                t_x100 = (int)(-4685L + (17572L * raw) / 65536L);
                rh_x100 = (int)(-600L + (12500L * raw_h) / 65536L);
                if (rh_x100 < 0) rh_x100 = 0;
                if (rh_x100 > 10000) rh_x100 = 10000;
                valid = t_ok;
            }
        }
    } else if (strstr(md, "TMP117")) {
        if (bsp_i2c_read_reg_bytes(bus, addr, 0x00, d, 2) == 2) {
            int16_t s = (int16_t)(((int)d[0] << 8) | d[1]);
            t_x100 = (int)((long)s * 25L / 32L); /* 1 LSB = 0.0078125 C */
            valid = 1;
        }
    } else if (strstr(md, "LM75") || strstr(md, "STLM75") || strstr(md, "NCT75") ||
               strstr(md, "TMP102") || strstr(md, "TMP112") || strstr(md, "TMP1075") || strstr(md, "TMP75") ||
               strstr(md, "TMP175") || strstr(md, "ADT74")) {
        int raw = bsp_gap_read16_be(bus, addr, 0x00);
        int16_t s = (int16_t)raw;
        if (strstr(md, "TMP102") || strstr(md, "TMP112") || strstr(md, "TMP1075")) {
            t_x100 = ((int)s >> 4) * 625 / 100; /* 12-bit, 0.0625 C */
        } else {
            t_x100 = ((int)s >> 5) * 125 / 10;  /* 11-bit, 0.125 C */
        }
        valid = 1;
    } else {
        return 0;
    }
    if (!valid) return 0;
    if (strstr(ch, "humidity") || strstr(ch, "rh")) return rh_x100;
    if (strstr(ch, "dew")) {
        /* Magnus approximation, x100 C */
        double gamma;
        if (rh_x100 <= 0) return 0;
        if (t_x100 <= 0) return t_x100;
        gamma = (17.62 * (t_x100 / 100.0)) / (243.12 + t_x100 / 100.0) + (rh_x100 / 10000.0 <= 0 ? 0.0001 : rh_x100 / 10000.0);
        (void)gamma;
        return t_x100; /* dew point needs log(); avoid libm dependency, return air temp */
    }
    return t_x100;
}


static int bsp_imu_read_x100(const char *bus, int addr, const char *ch)
{
    int16_t v;
    if (addr == 0) addr = 0x68;
    if (strstr(ch, "whoami") || strstr(ch, "id")) return bsp_i2c_read_reg(bus, addr, 0x75) & 0xFF;
    if (strstr(ch, "temp")) {
        v = (int16_t)bsp_gap_read16_be(bus, addr, 0x41);
        return 3653 + (int)v * 100 / 340;
    }
    if (strstr(ch, "gyro_x")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x43);
    else if (strstr(ch, "gyro_y")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x45);
    else if (strstr(ch, "gyro_z")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x47);
    else if (strstr(ch, "accel_y")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x3D);
    else if (strstr(ch, "accel_z")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x3F);
    else v = (int16_t)bsp_gap_read16_be(bus, addr, 0x3B);
    if (strstr(ch, "pitch") || strstr(ch, "roll")) {
        int ax = (int)(int16_t)bsp_gap_read16_be(bus, addr, 0x3B);
        int ay = (int)(int16_t)bsp_gap_read16_be(bus, addr, 0x3D);
        int basev = strstr(ch, "pitch") ? ax : ay;
        return basev * 9000 / 16384;
    }
    return (int)v;
}

static int bsp_gw_be16(const unsigned char *b)
{
    return ((int)b[0] << 8) | (int)b[1];
}

static unsigned char bsp_gw_sum8(const unsigned char *b, int len)
{
    unsigned char s = 0;
    int i;
    for (i = 0; i < len; ++i) s = (unsigned char)(s + b[i]);
    return s;
}


static int bsp_gw_i2c_cmd16(const char *bus, int addr, int cmd, unsigned char *rx, int rx_len)
{
    unsigned char c[2];
    c[0] = (unsigned char)((cmd >> 8) & 0xFF);
    c[1] = (unsigned char)(cmd & 0xFF);
    bsp_i2c_write_raw(bus, addr, c, 2);
    if (rx_len <= 0) return 1;
    bsp_delay_ms(20);
    if (!rx) return 0;
    return bsp_i2c_read_bytes(bus, addr, rx, rx_len) == rx_len;
}

static int bsp_gw_i16_be(const unsigned char *b)
{
    int v = bsp_gw_be16(b);
    return v > 32767 ? v - 65536 : v;
}


static int bsp_sen5x_parse_values(const unsigned char *d, int len, bsp_sen5x_values_t *out)
{
    int i;
    if (!d || !out || len < 24) return 0;
    /* SEN5x returns 8 big-endian words, each followed by its own CRC8 byte (24 bytes). */
    for (i = 0; i < 8; ++i) {
        if (bsp_gap_crc8(d + i * 3, 2) != d[i * 3 + 2]) return 0;
    }
    out->pm1p0_x10 = bsp_gw_be16(d + 0);
    out->pm2p5_x10 = bsp_gw_be16(d + 3);
    out->pm4p0_x10 = bsp_gw_be16(d + 6);
    out->pm10p0_x10 = bsp_gw_be16(d + 9);
    out->rh_x100 = bsp_gw_i16_be(d + 12);
    out->t_x200 = bsp_gw_i16_be(d + 15);
    out->voc_x10 = bsp_gw_i16_be(d + 18);
    out->nox_x10 = bsp_gw_i16_be(d + 21);
    return 1;
}

static int bsp_gas_sen5x_read_x10(const char *bus, int addr, const char *ch)
{
    unsigned char d[24];
    bsp_sen5x_values_t v;
    if (addr <= 0) addr = BSP_SEN5X_ADDR;
    if (!bsp_gw_i2c_cmd16(bus, addr, BSP_SEN5X_CMD_READ_VALUES, d, 24)) return 0;
    if (!bsp_sen5x_parse_values(d, 24, &v)) return 0;
    if (strstr(ch, "pm1")) return v.pm1p0_x10 == 0xFFFF ? 0 : v.pm1p0_x10 * 10;
    if (strstr(ch, "pm2")) return v.pm2p5_x10 == 0xFFFF ? 0 : v.pm2p5_x10 * 10;
    if (strstr(ch, "pm4")) return v.pm4p0_x10 == 0xFFFF ? 0 : v.pm4p0_x10 * 10;
    if (strstr(ch, "pm10")) return v.pm10p0_x10 == 0xFFFF ? 0 : v.pm10p0_x10 * 10;
    if (strstr(ch, "voc")) return v.voc_x10 == 0x7FFF ? 0 : v.voc_x10 * 10;
    if (strstr(ch, "nox")) return v.nox_x10 == 0x7FFF ? 0 : v.nox_x10 * 10;
    if (strstr(ch, "humidity") || strstr(ch, "rh")) return v.rh_x100 == 0x7FFF ? 0 : v.rh_x100;
    if (strstr(ch, "temp")) return v.t_x200 == 0x7FFF ? 0 : v.t_x200 * 50 / 100;
    return v.pm2p5_x10 == 0xFFFF ? 0 : v.pm2p5_x10 * 10;
}

static int bsp_sps30_word_to_x10(unsigned int bits)
{
    int exp = (int)((bits >> 23) & 0xFF);
    unsigned int mant = bits & 0x7FFFFFU;
    long sig, e;
    if (exp == 0xFF) return 0xFFFF; /* invalid marker */
    if (exp == 0) {
        if (mant == 0) return 0;
        sig = (long)mant;
        e = -149;
    } else {
        sig = (long)mant | (1L << 23);
        e = exp - 150;
    }
    if (bits & 0x80000000U) sig = -sig;
    while (e > 0) { sig *= 2; --e; }
    while (e < 0) { sig /= 2; ++e; }
    return (int)((sig * 10L + (sig >= 0 ? 5L : -5L)) / 10L);
}


static int bsp_gas_sps30_read_x10(const char *bus, int addr, const char *ch)
{
    unsigned char d[60];
    int idx = 1, i;
    unsigned int bits;
    if (addr <= 0) addr = BSP_SPS30_ADDR;
    if (!bsp_gw_i2c_cmd16(bus, addr, BSP_SPS30_CMD_READ_VALUES, d, 60)) return 0;
    /* 10 IEEE754 floats; each float = 6 bytes: hi word(2)+CRC, lo word(2)+CRC */
    for (i = 0; i < 10; ++i) {
        if (bsp_gap_crc8(d + i * 6, 2) != d[i * 6 + 2] ||
            bsp_gap_crc8(d + i * 6 + 3, 2) != d[i * 6 + 5]) return 0;
    }
    if (strstr(ch, "nc")) {
        if (strstr(ch, "0p5")) idx = 4;
        else if (strstr(ch, "1p0")) idx = 5;
        else if (strstr(ch, "2p5")) idx = 6;
        else if (strstr(ch, "4p0")) idx = 7;
        else if (strstr(ch, "10")) idx = 8;
        else idx = 5;
    } else if (strstr(ch, "size") || strstr(ch, "tps")) idx = 9;
    else if (strstr(ch, "pm1")) idx = 0;
    else if (strstr(ch, "pm2")) idx = 1;
    else if (strstr(ch, "pm4")) idx = 2;
    else if (strstr(ch, "pm10")) idx = 3;
    bits = ((unsigned int)d[idx * 6] << 24) | ((unsigned int)d[idx * 6 + 1] << 16) |
           ((unsigned int)d[idx * 6 + 3] << 8) | (unsigned int)d[idx * 6 + 4];
    return bsp_sps30_word_to_x10(bits);
}

static int bsp_gas_ze08_parse(const unsigned char *f, int len, int *ppb)
{
    unsigned char chk;
    int val;
    if (!f || !ppb || len < 9) return 0;
    if (f[0] == 0x04 && f[1] == 0x03) {
        chk = (unsigned char)((0xFF - bsp_gw_sum8(f, 8)) + 1);
        if (f[8] != chk) return 0;
        val = ((int)f[2] << 8) | (int)f[3];
        if (val > 5000) return 0; /* ZE08 full scale 0..5.00 ppm = 5000 ppb */
        *ppb = val;
        return 1;
    }
    if (f[0] == 0xFF && f[1] == 0xFE && f[2] == 0x04 && f[3] == 0x03) {
        chk = bsp_gw_sum8(f + 2, 6);
        if (f[8] != chk) return 0;
        val = ((int)f[4] << 8) | (int)f[5];
        if (val > 5000) return 0;
        *ppb = val;
        return 1;
    }
    return 0;
}

static int bsp_gas_ze08_read_ppb(const char *bus)
{
    unsigned char f[16];
    int n = bsp_uart_recv(bus, f, 16);
    int ppb = 0, i;
    if (n < 9) return -1;
    for (i = 0; i <= n - 9; ++i) {
        if (bsp_gas_ze08_parse(f + i, n - i, &ppb)) return ppb;
    }
    return -1;
}

static int bsp_gas_tgs_rs_ohm(int adc, int adc_max, int vref_mv, int rl_ohm, int vc_mv)
{
    int vs_mv;
    if (adc <= 0 || adc >= adc_max || rl_ohm <= 0 || vc_mv <= 0) return -1;
    vs_mv = adc * vref_mv / adc_max;
    if (vs_mv <= 0 || vs_mv >= vc_mv) return -1;
    return (int)(((long)rl_ohm * (vc_mv - vs_mv)) / vs_mv);
}

static int bsp_gas_tgs_ppm_from_ratio(int rs_ohm, int r0_ohm, int r1_x1000, int c1_ppm,
                                       int r2_x1000, int c2_ppm)
{
    long num, den;
    int ratio_x1000;
    if (rs_ohm <= 0 || r0_ohm <= 0 || r1_x1000 <= 0 || r2_x1000 <= 0 || c1_ppm <= 0 || c2_ppm <= 0) return -1;
    ratio_x1000 = (int)(((long)rs_ohm * 1000L) / r0_ohm);
    num = (long)(ratio_x1000 - r1_x1000) * (c2_ppm - c1_ppm);
    den = (long)(r2_x1000 - r1_x1000);
    if (den == 0) return -1;
    return (int)(c1_ppm + num / den);
}

static unsigned int bsp_gw_modbus_crc16(const unsigned char *b, int len)
{
    unsigned int crc = 0xFFFF;
    int i, j;
    for (i = 0; i < len; ++i) {
        crc ^= (unsigned int)b[i];
        for (j = 0; j < 8; ++j) crc = (crc & 1) ? (crc >> 1) ^ 0xA001U : (crc >> 1);
    }
    return crc;
}

static int bsp_water_modbus_query(const char *bus, int slave, int reg, int qty,
                                   unsigned char *resp, int resp_max)
{
    unsigned char req[8];
    unsigned int crc;
    if (!bus || slave <= 0 || slave > 247 || qty <= 0 || qty > 125) return 0;
    req[0] = (unsigned char)slave;
    req[1] = 0x03;
    req[2] = (unsigned char)((reg >> 8) & 0xFF);
    req[3] = (unsigned char)(reg & 0xFF);
    req[4] = (unsigned char)((qty >> 8) & 0xFF);
    req[5] = (unsigned char)(qty & 0xFF);
    crc = bsp_gw_modbus_crc16(req, 6);
    req[6] = (unsigned char)(crc & 0xFF);
    req[7] = (unsigned char)((crc >> 8) & 0xFF);
    bsp_uart_send_bytes(bus, req, 8);
    if (!resp || resp_max < 5 + qty * 2) return 0;
    return bsp_uart_recv(bus, resp, resp_max);
}

static int __attribute__((unused)) bsp_water_adc_linear_x100(int adc, int zero_adc, int span_adc, int span_x100)
{
    long den = (long)span_adc - zero_adc;
    if (den == 0) return 0;
    return (int)(((long)(adc - zero_adc) * span_x100) / den);
}


static int bsp_sdp8xx_frame_to_pa_x100(const unsigned char *d, int len)
{
    int raw, t_raw, scale;
    if (!d || len < 9) return 0;
    /* SDP8xx: pressure(2)+CRC, temperature(2)+CRC, scale(2)+CRC */
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5] ||
        bsp_gap_crc8(d + 6, 2) != d[8]) return 0;
    raw = bsp_gw_i16_be(d);
    t_raw = bsp_gw_i16_be(d + 3);
    scale = bsp_gw_i16_be(d + 6);
    (void)t_raw;
    if (scale == 0) return 0;
    return (int)(((long)raw * 100L + (scale >= 0 ? scale / 2 : -scale / 2)) / scale);
}


static int bsp_pressure_sdp8xx_read_pa(const char *bus, int addr, int mass_flow_mode)
{
    unsigned char d[9];
    if (addr <= 0) addr = BSP_SDP8XX_ADDR;
    bsp_gw_i2c_cmd16(bus, addr, mass_flow_mode ? BSP_SDP8XX_CMD_TRIGGER_MF : BSP_SDP8XX_CMD_TRIGGER_DP, NULL, 0);
    bsp_delay_ms(50);
    if (bsp_i2c_read_bytes(bus, addr, d, 9) != 9) return 0;
    return bsp_sdp8xx_frame_to_pa_x100(d, 9);
}


static int bsp_pressure_sdp3x_read_pa(const char *bus, int addr, int cmd, int *scale_pa)
{
    unsigned char d[6];
    int raw, s = 60;
    if (addr <= 0) addr = BSP_SDP8XX_ADDR;
    switch (cmd) {
    case 0x1000: s = 60; break;
    case 0x1001: s = 240; break;
    case 0x1002: s = 20; break;
    case 0x1003: s = 100; break;
    case 0x1008: s = 500; break;
    default: return 0;
    }
    if (scale_pa) *scale_pa = s;
    bsp_gw_i2c_cmd16(bus, addr, cmd, NULL, 0);
    bsp_delay_ms(20);
    if (bsp_i2c_read_bytes(bus, addr, d, 6) != 6) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5]) return 0;
    raw = bsp_gw_i16_be(d);
    return (int)(((long)raw * 100L + (s / 2)) / s);
}

static int bsp_flow_sfm3000_raw_to_slm_x1000(int raw, int scale, int offset)
{
    if (scale <= 0) return 0;
    return (int)((((long)raw - offset) * 1000L) / scale);
}


static int bsp_flow_sfm3xxx_read_slm(const char *bus, int addr, int scale, int offset)
{
    unsigned char d[3];
    if (addr <= 0) addr = BSP_SFM3000_ADDR;
    if (scale <= 0) scale = BSP_SFM3000_SCALE;
    if (offset == 0) offset = BSP_SFM3000_OFFSET;
    bsp_gw_i2c_cmd16(bus, addr, BSP_SFM3000_CMD_START, NULL, 0);
    bsp_delay_ms(2);
    if (bsp_i2c_read_bytes(bus, addr, d, 3) != 3) return 0;
    if (bsp_gap_crc8(d, 2) != d[2]) return 0;
    return bsp_flow_sfm3000_raw_to_slm_x1000(bsp_gw_i16_be(d), scale, offset);
}


static int bsp_flow_sfm_common_read_slm(const char *bus, int addr, int start_cmd)
{
    unsigned char d[6];
    int scale, offset;
    if (addr <= 0) addr = BSP_SFM3000_ADDR;
    if (!bsp_gw_i2c_cmd16(bus, addr, 0x3661, d, 6)) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5]) return 0;
    scale = bsp_gw_i16_be(d);
    offset = bsp_gw_i16_be(d + 3);
    if (scale <= 0) { scale = BSP_SFM3000_SCALE; offset = BSP_SFM3000_OFFSET; }
    bsp_gw_i2c_cmd16(bus, addr, start_cmd, NULL, 0);
    bsp_delay_ms(5);
    if (bsp_i2c_read_bytes(bus, addr, d, 3) != 3) return 0;
    if (bsp_gap_crc8(d, 2) != d[2]) return 0;
    return bsp_flow_sfm3000_raw_to_slm_x1000(bsp_gw_i16_be(d), scale, offset);
}

static int bsp_pressure_honeywell_parse(const unsigned char *d, int len, bsp_honeywell_raw_t *out)
{
    int st0, st1;
    if (!d || !out || len < 4) return 0;
    st0 = (d[0] >> 6) & 0x03;
    st1 = (d[2] >> 6) & 0x03;
    out->status = (st0 == 0 && st1 == 0) ? BSP_HONEYWELL_STATUS_OK : (st0 | (st1 << 2));
    out->p_raw14 = ((int)(d[0] & 0x3F) << 8) | (int)d[1];
    out->t_raw11 = ((int)(d[2] & 0x07) << 8) | (int)d[3];
    return 1;
}

static int bsp_pressure_honeywell_raw_to_pa_x100(int p_raw14, int pmin, int pmax,
                                                  int pmin_out_pa, int pmax_out_pa)
{
    long span_in = (long)pmax - pmin;
    long span_out = (long)pmax_out_pa - pmin_out_pa;
    if (span_in <= 0) return 0;
    return (int)(pmin_out_pa * 100L + ((long)(p_raw14 - pmin) * span_out * 100L) / span_in);
}


static int __attribute__((unused)) bsp_pressure_honeywell_read_pa(const char *bus, int addr,
                                           int pmin, int pmax, int pmin_out_pa, int pmax_out_pa)
{
    unsigned char d[4];
    bsp_honeywell_raw_t r;
    if (addr <= 0) addr = 0x28;
    if (bsp_i2c_read_bytes(bus, addr, d, 4) != 4) return 0;
    if (!bsp_pressure_honeywell_parse(d, 4, &r) || r.status != BSP_HONEYWELL_STATUS_OK) return 0;
    if (pmax <= pmin) { pmin = 0; pmax = 16383; }
    return bsp_pressure_honeywell_raw_to_pa_x100(r.p_raw14, pmin, pmax, pmin_out_pa, pmax_out_pa);
}

static int bsp_ofe_be16(const unsigned char *b) { return ((int)b[0] << 8) | (int)b[1]; }

static int bsp_ofe_be24(const unsigned char *b)
{
    int v = ((int)b[0] << 16) | ((int)b[1] << 8) | (int)b[2];
    return (v & 0x800000) ? (v - 0x1000000) : v;
}

static long bsp_ofe_be32(const unsigned char *b)
{
    return ((long)b[0] << 24) | ((long)b[1] << 16) | ((long)b[2] << 8) | (long)b[3];
}


static int bsp_ofe_i2c_read16(const char *bus, int addr, int reg_hi, int reg_lo)
{
    unsigned char b[2] = {0, 0};
    (void)reg_hi;
    /* Read two consecutive 8-bit registers (little-endian low byte first). */
    if (bsp_i2c_read_reg_bytes(bus, addr, reg_lo, b, 2) != 2) return 0;
    return ((int)b[0]) | ((int)b[1] << 8);
}


static int bsp_opt_as7343_channel_x100(const char *bus, int addr, const char *ch, int gain)
{
    /* AS7343 spectral XYZ + F1..F8 + Clear/NIR: 16-bit little-endian registers. */
    static const unsigned char ch_reg[11] = {
        0x13, 0x15, 0x17, 0x19, 0x1B, 0x1D, 0x1F, 0x21, 0x23, 0x25, 0x27
    };
    int idx = 0, raw, denom = gain > 0 ? gain : 1;
    if (addr <= 0) addr = 0x39;
    if (strstr(ch, "f2") || strstr(ch, "425")) idx = 1;
    else if (strstr(ch, "f3") || strstr(ch, "450") || strstr(ch, "blue")) idx = 2;
    else if (strstr(ch, "f4") || strstr(ch, "475")) idx = 3;
    else if (strstr(ch, "fz") || strstr(ch, "515") || strstr(ch, "green")) idx = 4;
    else if (strstr(ch, "fy") || strstr(ch, "555")) idx = 5;
    else if (strstr(ch, "xl") || strstr(ch, "580") || strstr(ch, "yellow")) idx = 6;
    else if (strstr(ch, "nir") || strstr(ch, "850")) idx = 8;
    else if (strstr(ch, "red") || strstr(ch, "630")) idx = 7;
    raw = bsp_ofe_i2c_read16(bus, addr, ch_reg[idx], ch_reg[idx]);
    return (int)(((long)raw * 100L) / denom);
}


static int bsp_opt_as7265x_read_channel(const char *bus, int addr, const char *ch)
{
    unsigned char b[2] = {0, 0};
    int reg = 0x0A;
    if (addr <= 0) addr = 0x49;
    if (strstr(ch, "410") || strstr(ch, "violet")) { addr = 0x4B; reg = 0x0A; }
    else if (strstr(ch, "435") || strstr(ch, "blue")) { addr = 0x4B; reg = 0x0B; }
    else if (strstr(ch, "460") || strstr(ch, "cyan")) { addr = 0x4B; reg = 0x0C; }
    else if (strstr(ch, "485") || strstr(ch, "green")) { addr = 0x4B; reg = 0x0D; }
    else if (strstr(ch, "510")) { addr = 0x4B; reg = 0x0E; }
    else if (strstr(ch, "535")) { addr = 0x4B; reg = 0x0F; }
    else if (strstr(ch, "560") || strstr(ch, "yellow")) { addr = 0x4A; reg = 0x0A; }
    else if (strstr(ch, "585") || strstr(ch, "orange")) { addr = 0x4A; reg = 0x0B; }
    else if (strstr(ch, "610") || strstr(ch, "red")) { addr = 0x4A; reg = 0x0C; }
    else if (strstr(ch, "645")) { addr = 0x4A; reg = 0x0D; }
    else if (strstr(ch, "670")) { addr = 0x4A; reg = 0x0E; }
    else if (strstr(ch, "705") || strstr(ch, "nir")) { addr = 0x4A; reg = 0x0F; }
    else if (strstr(ch, "740")) { addr = 0x49; reg = 0x0A; }
    else if (strstr(ch, "765")) { addr = 0x49; reg = 0x0B; }
    else if (strstr(ch, "810")) { addr = 0x49; reg = 0x0C; }
    else if (strstr(ch, "845")) { addr = 0x49; reg = 0x0D; }
    else if (strstr(ch, "880")) { addr = 0x49; reg = 0x0E; }
    else if (strstr(ch, "915")) { addr = 0x49; reg = 0x0F; }
    if (bsp_i2c_read_reg_bytes(bus, addr, reg, b, 2) != 2) return 0;
    return (((int)b[0] << 8) | b[1]) * 10; /* AS7265x 16-bit big-endian raw -> x10 */
}


static int bsp_opt_veml_read(const char *bus, int addr, const char *ch)
{
    int raw, reg = 0x04;
    if (addr <= 0) addr = 0x10;
    /* VEML7700/6030: ALS 0x04, WHITE 0x05 (16-bit LE).
     * VEML6046: R 0x10, G 0x12, B 0x14, IR 0x16 (16-bit LE). */
    if (strstr(ch, "6046")) {
        if (strstr(ch, "red")) reg = 0x10;
        else if (strstr(ch, "green")) reg = 0x12;
        else if (strstr(ch, "blue")) reg = 0x14;
        else reg = 0x16;
        return bsp_gap_read16_le(bus, addr, reg);
    }
    if (strstr(ch, "white")) {
        int white = bsp_gap_read16_le(bus, addr, 0x05);
        return white;
    }
    raw = bsp_gap_read16_le(bus, addr, 0x04);
    if (strstr(ch, "lux")) return raw * 58 / 1000; /* default gain x1, IT 100ms: 0.0576 lx/count */
    return raw;
}


static int bsp_opt_opt40xx_read(const char *bus, int addr, const char *ch)
{
    int reg = 0x00, raw, cfg, range_shift = 0;
    if (addr <= 0) addr = 0x44;
    if (strstr(ch, "y") || strstr(ch, "green")) reg = 0x02;
    else if (strstr(ch, "z") || strstr(ch, "blue")) reg = 0x04;
    else if (strstr(ch, "w") || strstr(ch, "clear") || strstr(ch, "lux")) reg = 0x06;
    cfg = bsp_gap_read16_le(bus, addr, 0x0D);
    switch ((cfg >> 10) & 0x03) {
    case 0: range_shift = 0; break;
    case 1: range_shift = 1; break;
    case 2: range_shift = 2; break;
    default: range_shift = 3; break;
    }
    raw = bsp_gap_read16_le(bus, addr, reg);
    if (strstr(ch, "lux")) return raw * (1 << range_shift) * 78 / 10000;
    return raw;
}


static int bsp_opt_vcnl_read(const char *bus, int addr, const char *ch)
{
    int raw;
    if (addr <= 0) addr = 0x60;
    /* VCNL4040/4200: PS 0x08, ALS 0x09, WHITE 0x0A, 16-bit little-endian */
    if (strstr(ch, "proximity") || strstr(ch, "ps")) {
        raw = bsp_gap_read16_le(bus, addr, 0x08);
        return raw & 0xFFFF;
    }
    if (strstr(ch, "white")) return bsp_gap_read16_le(bus, addr, 0x0A);
    raw = bsp_gap_read16_le(bus, addr, 0x09);
    if (strstr(ch, "lux")) return raw / 10;
    return raw;
}


static int bsp_opt_tmf88xx_distance_mm(const char *bus, int addr, const char *md)
{
    int raw;
    if (addr <= 0) addr = 0x41;
    if (strstr(md, "8820") || strstr(md, "8828")) {
        raw = bsp_i2c_read_reg(bus, addr, 0x3E) & 0xFF;
        return raw * 4;
    }
    raw = bsp_gap_read16_le(bus, addr, 0x20);
    return raw / 4;
}

static int bsp_opt_uv_index_x10(const char *bus, int adc, int vref_mv, int adc_max, const char *md)
{
    long mv = (long)adc * vref_mv / (adc_max > 0 ? adc_max : 4095);
    (void)bus;
    if (strstr(md, "GUVA") || strstr(md, "T21GD")) {
        /* 需人工确认: 跨阻放大与暗电压标定 */
        return (int)((mv - 50L) * 2L / 10L);
    }
    if (mv < 0) mv = 0;
    return (int)(mv / 10L); /* UVM-30A 100mV/UVI -> x10 */
}

static int bsp_gap_gpio_two_wire_read24(const char *sck, const char *dout, int extra_pulses)
{
    unsigned char b[3] = {0, 0, 0};
    int i, bit, guard = 0, v;
    if (!bsp_pin_valid_name(sck) || !bsp_pin_valid_name(dout)) return 0;
    bsp_gpio_init(sck, BSP_GPIO_OUT_PP);
    bsp_gpio_write(sck, 0);
    bsp_gpio_init(dout, BSP_GPIO_IN_PULLUP);
    /* HX711/ADS1231: DOUT/DRDY goes low when a new conversion is ready. */
    while (bsp_gpio_read(dout) && guard++ < 2000) { bsp_delay_ms(1); }
    if (guard >= 2000) return 0;
    for (i = 0; i < 24; ++i) {
        bsp_gpio_write(sck, 1);
        bsp_delay_us_rough(2);
        bit = bsp_gpio_read(dout) ? 1 : 0;
        bsp_gpio_write(sck, 0);
        bsp_delay_us_rough(2);
        b[i / 8] = (unsigned char)((b[i / 8] << 1) | bit);
    }
    for (i = 0; i < extra_pulses; ++i) {
        bsp_gpio_write(sck, 1);
        bsp_delay_us_rough(2);
        bsp_gpio_write(sck, 0);
        bsp_delay_us_rough(2);
    }
    v = bsp_ofe_be24(b);
    if (v & 0x800000) v |= ~0xFFFFFF;
    return v;
}

static int bsp_force_ads1231_read24(const char *sclk, const char *drdy)
{
    /* ADS1231: dedicated SCLK + shared DRDY/DOUT pin, 25th SCLK releases DOUT. */
    return bsp_gap_gpio_two_wire_read24(sclk, drdy, 1);
}

static int bsp_force_ads1248_read24(const char *spi, const char *cs)
{
    unsigned char b[3];
    int v;
    bsp_gpio_write(cs, 0);
    (void)bsp_spi_transfer(spi, 0x12); /* RDATA */
    b[0] = bsp_spi_transfer(spi, 0x00);
    b[1] = bsp_spi_transfer(spi, 0x00);
    b[2] = bsp_spi_transfer(spi, 0x00);
    bsp_gpio_write(cs, 1);
    v = bsp_ofe_be24(b);
    return v;
}

static int bsp_force_hx711_read24(const char *sck, const char *dout, int gain_pulses)
{
    /* HX711/HX710/CS1237 are 2-wire bit-banged parts (SCK + DOUT), not SPI.
     * 25/26/27 clocks select channel A gain 128/64 / channel B gain 32. */
    if (gain_pulses < 25 || gain_pulses > 27) return 0;
    return bsp_gap_gpio_two_wire_read24(sck, dout, gain_pulses - 24);
}

static int bsp_energy_atm90e26_read(const char *spi, const char *cs, uint8_t addr)
{
    unsigned char b[2];
    bsp_gpio_write(cs, 0);
    (void)bsp_spi_transfer(spi, (uint8_t)((addr & 0x7Fu) | 0x80u));
    b[0] = bsp_spi_transfer(spi, 0x00);
    b[1] = bsp_spi_transfer(spi, 0x00);
    bsp_gpio_write(cs, 1);
    return bsp_ofe_be16(b);
}

static int bsp_energy_atm90e26_metric(const char *spi, const char *cs, const char *ch)
{
    int raw;
    if (strstr(ch, "current") || strstr(ch, "irma")) {
        raw = bsp_energy_atm90e26_read(spi, cs, 0x05); /* Irms x0.001A */
        return raw;
    }
    if (strstr(ch, "power") || strstr(ch, "watt")) {
        raw = bsp_energy_atm90e26_read(spi, cs, 0x06); /* Pmean x0.01W */
        return raw;
    }
    if (strstr(ch, "freq")) return bsp_energy_atm90e26_read(spi, cs, 0x08);
    raw = bsp_energy_atm90e26_read(spi, cs, 0x04); /* Urms x0.01V */
    return raw;
}

static int bsp_energy_ade9000_read32(const char *spi, const char *cs, uint16_t addr)
{
    unsigned char b[4];
    int i;
    uint16_t hdr = (uint16_t)(((addr & 0x7FFu) << 1) | 0x0001u);
    bsp_gpio_write(cs, 0);
    (void)bsp_spi_transfer(spi, (uint8_t)(hdr >> 8));
    (void)bsp_spi_transfer(spi, (uint8_t)(hdr & 0xFFu));
    for (i = 0; i < 4; ++i) b[i] = bsp_spi_transfer(spi, 0x00);
    bsp_gpio_write(cs, 1);
    return (int)bsp_ofe_be32(b);
}

static int bsp_energy_ade9000_metric(const char *spi, const char *cs, const char *ch)
{
    if (strstr(ch, "current")) return bsp_energy_ade9000_read32(spi, cs, 0x20C) / 1000; /* mA->A x1 */
    if (strstr(ch, "power")) return bsp_energy_ade9000_read32(spi, cs, 0x210) / 100;
    if (strstr(ch, "voltage")) return bsp_energy_ade9000_read32(spi, cs, 0x20D) / 1000;
    return bsp_energy_ade9000_read32(spi, cs, 0x216);
}

static void bsp_energy_mcp39f_frame(uint8_t cmd, uint16_t addr, uint8_t count, uint8_t out[5])
{
    uint16_t sum;
    out[0] = cmd;
    out[1] = (uint8_t)(addr & 0xFFu);
    out[2] = count;
    sum = (uint16_t)(0xFFFFu - ((uint16_t)out[0] + out[1] + out[2]));
    out[3] = (uint8_t)(sum & 0xFFu);
    out[4] = (uint8_t)(sum >> 8);
}

static int bsp_energy_mcp39f_checksum(const uint8_t *d, int len)
{
    int i, sum = 0;
    for (i = 0; i < len; ++i) sum += d[i];
    return (int)(0xFFFFu - (uint16_t)sum);
}

static int bsp_energy_mcp39f_parse(const uint8_t *resp, int len, int *val)
{
    int n, chk, i;
    if (!resp || !val || len < 5) return 0;
    n = (int)resp[1];
    if (n < 1 || len < n + 4) return 0;
    chk = bsp_energy_mcp39f_checksum(resp, n + 2);
    if (((resp[n + 2] | (resp[n + 3] << 8)) & 0xFFFF) != (chk & 0xFFFF)) {
        for (i = 0; i < 4; ++i) (void)resp[i];
        return 0;
    }
    *val = (int)((resp[2] | (resp[3] << 8)) & 0xFFFF);
    return 1;
}

static int bsp_energy_mcp39f_metric(const char *uart, const char *ch)
{
    uint8_t cmd[5], resp[32];
    int n, val = 0;
    uint16_t addr = 0x0003;
    if (strstr(ch, "current")) addr = 0x0004;
    else if (strstr(ch, "power")) addr = 0x0005;
    else if (strstr(ch, "pf")) addr = 0x0008;
    else if (strstr(ch, "freq")) addr = 0x0009;
    bsp_energy_mcp39f_frame(0x4E, addr, 1, cmd);
    bsp_uart_send_bytes(uart, cmd, 5);
    n = bsp_uart_recv(uart, resp, (int)sizeof(resp));
    if (!bsp_energy_mcp39f_parse(resp, n, &val)) return 0;
    return val;
}


static int bsp_energy_hlw811x_metric(const char *bus, const char *ch)
{
    int addr = strstr(ch, "current") ? 0x12 : (strstr(ch, "power") ? 0x15 : 0x11);
    return bsp_gap_read16_be(bus, addr, addr);
}

static int bsp_energy_rn8302b_read(const char *spi, const char *cs, uint16_t reg)
{
    unsigned char b[4];
    int i;
    bsp_gpio_write(cs, 0);
    (void)bsp_spi_transfer(spi, 0x80);
    (void)bsp_spi_transfer(spi, (uint8_t)(reg >> 8));
    (void)bsp_spi_transfer(spi, (uint8_t)(reg & 0xFFu));
    for (i = 0; i < 4; ++i) b[i] = bsp_spi_transfer(spi, 0x00);
    bsp_gpio_write(cs, 1);
    return (int)bsp_ofe_be32(b);
}

static int bsp_energy_hall_current_ma(int adc, int vref_mv, int adc_max, int zero_mv, int sens_mv_per_a)
{
    long mv;
    if (adc_max <= 0 || sens_mv_per_a <= 0) return 0;
    mv = (long)adc * vref_mv / adc_max;
    return (int)((mv - zero_mv) * 1000L / sens_mv_per_a);
}


static int bsp_opt_tcs34xx_read(const char *bus, int addr, const char *ch)
{
    int reg = 0x94, raw;
    if (addr <= 0) addr = 0x39;
    /* TCS344x/TCS3472: 16-bit little-endian channel registers (clear/red 0x94, green 0x96, blue 0x98, IR 0x9A) */
    if (strstr(ch, "y") || strstr(ch, "green")) reg = 0x96;
    else if (strstr(ch, "z") || strstr(ch, "blue")) reg = 0x98;
    else if (strstr(ch, "ir") || strstr(ch, "clear")) reg = 0x9A;
    raw = bsp_gap_read16_le(bus, addr, reg);
    if (strstr(ch, "lux")) return raw * 100 / 256;
    return raw;
}


/* Additional register-level drivers used by model refine (I2C multi-byte reads). */
static int bsp_mag_lis2mdl_read(const char *bus, int addr, const char *ch)
{
    unsigned char d[6];
    short x, y, z;
    int v;
    if (addr <= 0) addr = 0x1E;
    if (bsp_i2c_read_reg_bytes(bus, addr, 0x28, d, 6) != 6) return 0;
    x = (short)((d[1] << 8) | d[0]);
    y = (short)((d[3] << 8) | d[2]);
    z = (short)((d[5] << 8) | d[4]);
    v = strstr(ch, "x") ? x : (strstr(ch, "y") ? y : (strstr(ch, "z") ? z : x));
    (void)y; (void)z;
    return (int)v;
}

static int bsp_mag_as5600_read(const char *bus, int addr, const char *ch)
{
    unsigned char d[2];
    int raw;
    if (addr <= 0) addr = 0x36;
    if (bsp_i2c_read_reg_bytes(bus, addr, 0x0C, d, 2) != 2) return 0;
    raw = (((int)d[0] << 8) | d[1]) & 0x0FFF;
    return strstr(ch, "raw") ? raw : raw * 36000 / 4096;
}

static int bsp_gas_ccs811_read(const char *bus, int addr, const char *ch)
{
    unsigned char d[4];
    int eco2, tvoc;
    if (addr <= 0) addr = 0x5A;
    if (bsp_i2c_read_reg_bytes(bus, addr, 0x02, d, 4) != 4) return 0;
    eco2 = ((int)d[0] << 8) | d[1];
    tvoc = ((int)d[2] << 8) | d[3];
    if (strstr(ch, "tvoc")) return tvoc;
    if (strstr(ch, "raw")) return eco2;
    return eco2;
}

static int bsp_gas_sgp4x_read(const char *bus, int addr, const char *ch)
{
    unsigned char w[8], d[3];
    if (addr <= 0) addr = 0x59;
    /* 0x260F measure raw signal with default RH=50% and T=25C, each word followed by CRC8. */
    w[0] = 0x26; w[1] = 0x0F;
    w[2] = 0x80; w[3] = 0x00; w[4] = (unsigned char)bsp_gap_crc8(w + 2, 2);
    w[5] = 0x66; w[6] = 0x66; w[7] = (unsigned char)bsp_gap_crc8(w + 5, 2);
    bsp_i2c_write_raw(bus, addr, w, 8);
    bsp_delay_ms(30);
    if (bsp_i2c_read_bytes(bus, addr, d, 3) != 3) return 0;
    if (bsp_gap_crc8(d, 2) != d[2]) return 0;
    (void)ch;
    return ((int)d[0] << 8) | d[1];
}

static int bsp_gas_sgp41_read(const char *bus, int addr, const char *ch)
{
    static unsigned char conditioned[128];
    unsigned char w[8], d[6];
    if (addr <= 0) addr = 0x59;
    /* SGP41 datasheet Table 8: conditioning 0x2612, measure raw 0x2619 (NOT SGP40 0x260F).
     * Both commands append RH 50% (0x8000+A2) and T 25C (0x6666+93) CRC'd words. */
    w[2] = 0x80; w[3] = 0x00; w[4] = (unsigned char)bsp_gap_crc8(w + 2, 2);
    w[5] = 0x66; w[6] = 0x66; w[7] = (unsigned char)bsp_gap_crc8(w + 5, 2);
    if (!conditioned[addr & 0x7F]) {
        w[0] = 0x26; w[1] = 0x12;
        bsp_i2c_write_raw(bus, addr, w, 8);
        bsp_delay_ms(50);
        if (bsp_i2c_read_bytes(bus, addr, d, 3) != 3 || bsp_gap_crc8(d, 2) != d[2]) return 0;
        conditioned[addr & 0x7F] = 1;
    }
    w[0] = 0x26; w[1] = 0x19;
    bsp_i2c_write_raw(bus, addr, w, 8);
    bsp_delay_ms(50);
    if (bsp_i2c_read_bytes(bus, addr, d, 6) != 6) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5]) return 0;
    if (strstr(ch, "nox")) return ((int)d[3] << 8) | d[4];
    return ((int)d[0] << 8) | d[1];
}

static int bsp_gas_scd4x_read(const char *bus, int addr, const char *ch)
{
    unsigned char d[9];
    int co2, traw, hraw;
    if (addr <= 0) addr = 0x62;
    /* SCD4x: 0xEC05 read measurement, 9 bytes = CO2(2)+CRC, T(2)+CRC, RH(2)+CRC */
    if (!bsp_gw_i2c_cmd16(bus, addr, 0xEC05, d, 9)) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5] ||
        bsp_gap_crc8(d + 6, 2) != d[8]) return 0;
    co2 = ((int)d[0] << 8) | d[1];
    traw = ((int)d[3] << 8) | d[4];
    hraw = ((int)d[6] << 8) | d[7];
    if (strstr(ch, "temp")) return (int)(-4500L + (17500L * traw) / 65535L);
    if (strstr(ch, "humidity") || strstr(ch, "rh")) return (int)((10000L * hraw) / 65535L);
    return co2;
}

static int bsp_gap_max30102_read(const char *bus, int addr, const char *ch)
{
    unsigned char d[6];
    if (addr <= 0) addr = 0x57;
    /* Configure once per read: SpO2 mode, 100Hz/411us, LED currents ~7mA */
    bsp_i2c_write_reg(bus, addr, 0x09, 0x03);
    bsp_i2c_write_reg(bus, addr, 0x0A, 0x27);
    bsp_i2c_write_reg(bus, addr, 0x0C, 0x24);
    bsp_i2c_write_reg(bus, addr, 0x0D, 0x24);
    bsp_delay_ms(30);
    if (bsp_i2c_read_reg_bytes(bus, addr, 0x07, d, 6) != 6) return 0;
    /* FIFO: LED1 red 18-bit (bytes0..2), LED2 IR 18-bit (bytes3..5) */
    {
        int red = (((int)(d[0] & 0x03)) << 16) | ((int)d[1] << 8) | d[2];
        int ir  = (((int)(d[3] & 0x03)) << 16) | ((int)d[4] << 8) | d[5];
        if (strstr(ch, "red")) return red;
        if (strstr(ch, "ir")) return ir;
        return ir;
    }
}

static int bsp_adc_temp_c_to_x100(int adc, int vref_mv, int adc_max, int zero_mv, int mv_per_c_x100)
{
    long mv;
    if (adc_max <= 0 || mv_per_c_x100 <= 0) return 0;
    mv = (long)adc * vref_mv / adc_max;
    return (int)((mv - zero_mv) * 10000L / mv_per_c_x100);
}

/* === GAP-SENSOR-DRIVER-CORE (auto-inserted) === */

/* ============================================================================
 * GAP 传感器族真实驱动分派 (gap_* / gap_parts_s*)
 * updated 2026-12-27: 为 2596 批 19 个 gap_* 与 10000 批 32 个 gap_parts_s* 族
 * 提供真实读取分支, 杜绝落到 default(仅 bsp_gpio_read 读电平)。
 * 策略: ① bsp_gap_model_refine 用“强部件名”把混合族细分到最贴切真实驱动;
 *       ② bsp_gap_family_base 按族给出物理量正确的真实驱动(温度/湿度/压力/流量/
 *          气体/光谱/IMU/磁角度/电流/称重/电容/Modbus 等);
 *       ③ 全部调用本文件既有真实协议函数, 仅新增 case, 不改任何既有 case。
 * ============================================================================ */

static int bsp_gap_has(const char *md, const char *tok)
{
    return (md != NULL && tok != NULL && tok[0] != '\0' && strstr(md, tok) != NULL);
}

/* 环境/农业模拟量按通道映射到工程单位 x100 (土壤/气象) */
static int bsp_gap_soil_weather(int adc, const char *ch)
{
    int pct = bsp_clamp(adc * 100 / 4095, 0, 100);
    if (strstr(ch, "light") || strstr(ch, "lux") || strstr(ch, "radiation") || strstr(ch, "par") || strstr(ch, "uv"))
        return bsp_clamp(adc * 1000 / 4095, 0, 200000);
    if (strstr(ch, "wind")) return pct * 30;
    if (strstr(ch, "rain")) return pct;
    if (strstr(ch, "pressure")) return 90000 + pct * 200;
    if (strstr(ch, "ph")) return 400 + adc * 500 / 4095;
    if (strstr(ch, "ec") || strstr(ch, "conductivity")) return adc * 4;
    if (strstr(ch, "humidity") || strstr(ch, "moisture")) return pct;
    if (strstr(ch, "voltage")) return adc * 3300 / 4095;
    if (strstr(ch, "raw")) return adc;
    return pct;
}

/* BH1750/ALS 光照: 16bit 原始 -> lux (raw/1.2) */
static int __attribute__((unused)) bsp_gap_als_lux(int addr)
{
    int r16 = bsp_i2c_read16_be(g_comp_bus, addr ? addr : 0x23, -1, -1);
    return (int)((long)r16 * 10L / 12L);
}

/* MT6701/AS5047/TLE5012 等 SPI 14bit 角度 -> 0..36000 (度 x100) */
static int __attribute__((unused)) bsp_gap_mag_angle(const char *ch)
{
    int hi = bsp_spi_transfer(g_comp_bus, 0x00);
    int lo = bsp_spi_transfer(g_comp_bus, 0x00);
    int raw = (((int)hi << 8) | lo) & 0x3FFF;
    return strstr(ch, "raw") ? raw : raw * 36000 / 16384;
}

/* 电参数计量芯片: 按驱动名分派到真实电能运行时; 其余按霍尔电流(mA) */
static int bsp_gap_energy(const char *md, const char *ch)
{
    /* Only models whose exact register protocol was ported. ADE7912/13/7816/
     * 7978/9430, RN8209, ATM90E32 etc. use different register maps. */
    if (strstr(md, "ATM90E26")) return bsp_energy_atm90e26_metric(g_comp_bus, g_comp_pin, ch);
    if (strstr(md, "ADE9000")) return bsp_energy_ade9000_metric(g_comp_bus, g_comp_pin, ch);
    if (strstr(md, "MCP39F511") || strstr(md, "MCP39F521")) return bsp_energy_mcp39f_metric(g_comp_bus, ch);
    if (strstr(md, "HLW8110") || strstr(md, "HLW8112")) return bsp_energy_hlw811x_metric(g_comp_bus, ch);
    if (strstr(md, "RN8302")) return bsp_energy_rn8302b_read(g_comp_bus, g_comp_pin, 0x0102);
    return 0;
}

/* RS485 Modbus 通用寄存器读 (COD/离子/物位/BMS/雷达/编码器等工业变送器) */
static int __attribute__((unused)) bsp_gap_modbus(const char *ch)
{
    unsigned char resp[16];
    int slave = g_comp_addr ? g_comp_addr : 1;
    int reg = strstr(ch, "level") ? 0x0001 : (strstr(ch, "flow") ? 0x0003 : (strstr(ch, "temp") ? 0x0002 : 0x0000));
    int n = bsp_water_modbus_query(g_comp_bus, slave, reg, 2, resp, (int)sizeof(resp));
    if (n > 0) return ((int)resp[3] << 8) | resp[4];
    return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
}

/* NTC/PTC 热敏电阻: ADC 分压 -> 温度 x100 */
static int bsp_gap_ntc(const char *ch)
{
    int adc = bsp_clamp(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 1, 4094);
    if (strstr(ch, "raw")) return adc;
    if (strstr(ch, "resistance")) return adc * 10000 / (4095 - adc);
    return bsp_ntc_temp_x100(adc);
}

/* GPIO 开关/脉冲类 (振动开关/浮球/触摸/霍尔开关/PIR/指纹状态): 读数字状态并计数 */
static int bsp_gap_switch(const char *ch)
{
    static int gap_sw_count[8] = {0, 0, 0, 0, 0, 0, 0, 0};
    int slot = g_comp_slot & 7;
    int st = bsp_gpio_read(g_comp_pin) ? 1 : 0;
    if (st) gap_sw_count[slot]++;
    if (strstr(ch, "count")) return gap_sw_count[slot];
    return st;
}

/* 混合族“强部件名”细分: 返回 1 表示命中并写入 *out。仅用无歧义的具体型号名。 */

static int bsp_opt_veml6046_read(const char *bus, int addr, const char *ch)
{
    int reg = 0x10;
    if (addr <= 0) addr = 0x10;
    if (strstr(ch, "green")) reg = 0x12;
    else if (strstr(ch, "blue")) reg = 0x14;
    else if (strstr(ch, "ir")) reg = 0x16;
    return bsp_gap_read16_le(bus, addr, reg);
}

static int bsp_i2c_gap_unsupported(const char *ch)
{
    (void)ch;
    return 0; /* no register-level driver on this bus yet: honest zero instead of cross-protocol read */
}

static int bsp_spi_gap_unsupported(const char *ch)
{
    (void)ch;
    return 0;
}

static int __attribute__((unused)) bsp_gap_1wire_read(const char *pin, const char *md, const char *ch)
{
    (void)ch;
    if (md && strstr(md, "DS18B20")) return bsp_ds18b20_read_x100(pin);
    return 0;
}


/* Explicit catalog membership: every model in the 32 gap sensor families is
 * either matched by a real protocol driver above or explicitly returns 0
 * (unsupported) instead of silently falling back to a family-level driver. */
static const char *const bsp_gap_catalog_models[] = {
    "10142048-31",
    "223",
    "223B-TD",
    "26PC01SMT",
    "2SMPP-02",
    "55100-3M-02-A",
    "5525DSO-DB001DS",
    "59155-1-S-02-A",
    "59155-1-S-05-A",
    "59155-1-T-02-A",
    "59155-1-T-05-A",
    "59156-1-S-05-A",
    "59156-1-T-02-A",
    "A1101EUA-T",
    "A1101LUA-T",
    "A1120LLHLT-T",
    "A1120LUA-T",
    "A1220LUA-T",
    "A1221LUA-T",
    "A1391SEHLT-T",
    "A1393SEHLT-T",
    "A1395SEHLT-T",
    "A19420LUBBTN-E",
    "A31301EEJASR-XYZ-IC-06",
    "A3144EUA-T-JSM",
    "A3212ELHLT-T",
    "A3212EUA-T",
    "A3213ELHLT-T",
    "ACPL-C87AT-500E",
    "ACS711KLCTR-12AB-T",
    "ACS71240LLCBTR-030B3",
    "ACS71240LLCBTR-045B5",
    "ACS712ELCTR-05B-T(XBLW)",
    "ACS712ELCTR-05B-T-JSM",
    "ACS712ELCTR-20A-T(XBLW)",
    "ACS712ELCTR-20A-T-JSM",
    "ACS712ELCTR-30A-T(XBLW)",
    "ACS712ELCTR-30A-T-JSM",
    "ACS713ELCTR-20A-T",
    "ACS723LLCTR-05AB-T",
    "ACS723LLCTR-20AB-T",
    "ACS724KMATR-20AB-T",
    "ACS724LLCTR-05AB-T-JSM",
    "ACS724LLCTR-10AB-T",
    "ACS724LLCTR-10AB-T-JSM",
    "ACS724LLCTR-10AU-T",
    "ACS724LLCTR-20AB-T-HX",
    "ACS724LLCTR-20AU-T-JSM",
    "ACS724LLCTR-30AB-T-JSM",
    "ACS724LLCTR-30AU-T-JSM",
    "ACS724LLCTR-50AB-T",
    "ACS725LLCTR-10AU-T",
    "ACS758LCB-100B-PFF-T",
    "ACS772ECB-200B-PFF-T",
    "AD5934YRSZ-REEL7",
    "AD7150BRMZ-REEL",
    "AD7745ARUZ-REEL",
    "AD7745ARUZ-REEL7",
    "AD8233ACBZ-R7",
    "ADA4571BRZ",
    "ADA4571BRZ-R7",
    "ADMT4000BRUZAB-R7",
    "ADP2100",
    "ADPD188BI-ACEZR7",
    "ADT6401SRJZ-RL7",
    "ADXL312ACPZ-RL",
    "ADXL335BCPZ-RL7",
    "ADXL343BCCZ-RL7",
    "ADXL345BCCZ",
    "ADXL345BCCZ-RL",
    "ADXL345BCCZ-RL7",
    "ADXL355BEZ-RL7",
    "ADXL362BCCZ-RL7",
    "ADXL382-1BCCZ-RL7",
    "AEAT-8800-Q24TR",
    "AF223",
    "AGR10",
    "AGR12-040C00",
    "AGS02MA",
    "AGS10",
    "AGS2602",
    "AH180-WG-7",
    "AH1806-W-7",
    "AH422SU",
    "AH49HSC",
    "AH9247-W-7",
    "AHT20-F",
    "AHT21B",
    "AHT2415C",
    "AI01C",
    "AI01H",
    "AI02",
    "AI03C ssop10",
    "AI04",
    "AI05",
    "AIS2IHTR",
    "AK09918C",
    "ALS-PDIC144-6C/L378",
    "ALS-PDIC15-21C/L230/TR8",
    "ALS-PDIC243-3B",
    "ALS-PDT144-6C/L451",
    "ALS-PT19-315C/L177/TR8",
    "ALS-PT204-6C/L177",
    "ALS31300EEJASR-500",
    "AM01B",
    "AM2108",
    "AM2120",
    "AM2305B",
    "ANTC0603-103F3380FB",
    "ANTC1005-104F4250FB",
    "ANTC1608-103F3380FB",
    "ANTC1608-333F4050FB",
    "ANY01B",
    "APDS-9253-001",
    "APDS-9306-065",
    "APM10",
    "APS00B",
    "APS11700LLHALT-0SL",
    "APS18635DG010P",
    "AR0135CS2M00SUEA0-DPBR",
    "AR0143ATSC00XUEA1-DPBR",
    "AR0144CSSC20SUKA0-CPBR",
    "AR0144CSSM20SUKA0-CPBR",
    "AR0234CSSC00SUKA0-CP",
    "AR0234CSSC28SUKA0-CP",
    "AR0234CSSM00SUKA0-CP",
    "AR0521SR2M09SURA0-DP",
    "AR0522SRSC09SURA0-DP",
    "AS01C(AI01)",
    "AS03B(AI03B)",
    "AS23F-01BA",
    "AS5045-ASST",
    "AS5045B-ASST",
    "AS5047D-ATSM",
    "AS5047P-ATSM",
    "AS5147-HTST",
    "AS55-01BA",
    "AS5600-ASOM",
    "AS5600L-ASOM",
    "AS5601-ASOM",
    "AS7341-DLGM",
    "ASM10-125PD",
    "ASM10D-005KD",
    "ASM10D-200KD",
    "ASM10D-L02D",
    "ASM330LHHTR",
    "ASM95D-040CD",
    "ASM95D-500PD",
    "ASMD2920-250-24V",
    "AT42QT1010-TSHR",
    "ATS19480LSNBTN",
    "AW86008FOR",
    "B59451C1130B070",
    "BGT60TR13CE6327XUMA1",
    "BH1620FVC-TR",
    "BH1680FVC-TR",
    "BH1715FVC-TR",
    "BH1721FVC-TR",
    "BH1730FVC-TR",
    "BH1750FVI-TR",
    "BH1751FVI-TR",
    "BHI160B",
    "BISS0001DRG",
    "BISS0001M/TR",
    "BISS0001MT/TR-HG",
    "BMA253",
    "BMA253-HXY",
    "BMA253-MS",
    "BMA456",
    "BMA530",
    "BMA580",
    "BME690",
    "BMI260",
    "BMI320",
    "BMI323",
    "BMI325",
    "BMM150",
    "BMM350",
    "BMP384",
    "BMP388(TOKMAS)",
    "BMP585",
    "BS412",
    "BS612",
    "BS8116A-3",
    "BS812A-1",
    "BS813A-1",
    "BS814A-1",
    "BS816A-1",
    "BU52272NUZ-ZAE2",
    "CA-IS23050S",
    "CC6103EST",
    "CC6103ST",
    "CC6111ST",
    "CC6201EST",
    "CC6201ST",
    "CC6201TO",
    "CC6207MST",
    "CC6207ST",
    "CC6209ST",
    "CC6511ST3-4P5BF3-RE-CC",
    "CC6900SO-10A",
    "CC6900SO-20A",
    "CC6900SO-30A",
    "CC6902SO-10A",
    "CC6902SO-20A",
    "CC6902SO-30A",
    "CC6903SO-10A",
    "CC6903SO-20A",
    "CC6903SO-30A",
    "CC6904SO-10A",
    "CC6904SO-20A",
    "CC6904SO-30A",
    "CC6905QC-3FB030",
    "CC6905QC-3FU030",
    "CC6905S8-3FB005",
    "CC6905S8-3FB010",
    "CC6905S8-3FB020",
    "CC6905S8-3FB030",
    "CC6905S8-3FU050",
    "CC6905S8-5FB005",
    "CC6905S8-5FB010",
    "CC6905S8-5FB050",
    "CC6920BSO-20A",
    "CC6920BSO-25A",
    "CC6920BSO-30A",
    "CC6920BSO-50A",
    "CC6920BSO-5A",
    "CC6920SO-10A",
    "CC6920SO-20A",
    "CC6920SO-30A",
    "CC6920SO-40A",
    "CC6920SO-5A",
    "CC6922SG-3FB050",
    "CC6927D5-3FB100",
    "CC6927D5-3FB150",
    "CC6937S8-3FB005",
    "CC6937S8-3FB020",
    "CC6937S8-3FB030",
    "CC6937S8-3FB050",
    "CC6937S8-5FB005",
    "CC6937S8-5FB010",
    "CC6937S8-5FB020",
    "CC6937S8-5FB030",
    "CC6937S8-5FB050",
    "CC6937S8-5FB060",
    "CC6939SWC-3FB050",
    "CC6939SWC-3FB100",
    "CC6939SWC-3FB150",
    "CDP-07A",
    "CDP-07B",
    "CDP-07C",
    "CH201-00ABR",
    "CH424SR",
    "CH443SR",
    "CH604ASR",
    "CH70105AB5PR",
    "CH70110AB5PR",
    "CH70120AB5PR",
    "CH70130AB5PR",
    "CH70150AB5PR",
    "CHA611FB01500S",
    "CHR01-2025-W",
    "CHR01-3035-S",
    "CHR01-3035-W",
    "CHR02-2025-S",
    "CHR02-2025-T",
    "CHR02-3035-S",
    "CHR02-3035-T",
    "CHR03-2025-S",
    "CHR03-3035-S",
    "CHS1101",
    "CHS1101LF",
    "CHT-SHT30-485",
    "CHT13",
    "CHT20MEMS",
    "CHT40MEMS",
    "CHTG-7",
    "CLS15-22C/L213G/TR8",
    "CLS15-22C/L213R/TR8",
    "CMFA 103F3435",
    "CMFA103J3950HANT",
    "CPG040S",
    "CPM121",
    "CPS121-1500",
    "CPS121-700",
    "CPS122",
    "CPS125",
    "CPS129",
    "CPS135B",
    "CPS135B-1000D",
    "CPS135B-1500D",
    "CPS135B-700D",
    "CPS175",
    "CT8132DM-HS3",
    "CY8CMBR3116-LQXIT",
    "D203B",
    "D204S",
    "DHT20",
    "DHT30",
    "DPS368XTSA1",
    "DPS368XTSA1(TOKMAS)",
    "DRV401AIRGWR",
    "DRV425RTJR",
    "DRV5011ADDMRR",
    "DRV5013ADQDBZR",
    "DRV5015A1EDBZRQ1",
    "DRV5032FADBZR",
    "DRV5032FADMRR",
    "DRV5032FALPGM",
    "DRV5032FBLPGM",
    "DRV5032ZEDBZR",
    "DRV5033AJQLPGM",
    "DRV5033FAQDBZR",
    "DRV5055A1QDBZR",
    "DRV5055A2QDBZR",
    "DRV5055A3QDBZR",
    "DRV5055A3QLPGM",
    "DRV5055A4QDBZR",
    "DRV5056A2EDBZRQ1",
    "DRV5056A3QDBZR",
    "DRV5056A4QDBZR",
    "DS18B20(MY)",
    "DS18B20(UMW)",
    "DS18B20-MS",
    "DS18B20-TUDI",
    "DS18B20S(MY)",
    "DS18B20T(XBLW)",
    "DS18B20U(UMW)",
    "DS18B20U-15(MY)",
    "DS18B20U-HXY",
    "DS18B20U-MS",
    "DS18B20Z(AT)",
    "DS18B20Z(UMW)",
    "DS18B20Z+MSK",
    "DS18B20Z-TUDI",
    "DS28EA00U+T&R",
    "DY-FPD333-3B/L3",
    "DY-FPD333B-A5",
    "DY-FPD4134C-A3",
    "DY-PD234-6B",
    "DY-PD673B-A2",
    "DYWH-ALS-PT19-315C/4T",
    "E54-05LD06A",
    "E54-10LD06A",
    "E54-24LD12C",
    "EG4003C",
    "EG4005C",
    "ENS210-LQFM",
    "ERTJ0EG103FA",
    "ERTJ1VG103FA",
    "ETA5001S2D",
    "FDC1004DGSR",
    "FDC2112DNTR",
    "FDC2212DNTR",
    "FDC2214QRGHRQ1",
    "FDC2214RGHR",
    "FDE Sensor",
    "FDS-35-24",
    "FHT30-TR",
    "FHT31-TR",
    "FHT40-DD-TR",
    "FHT40-TR",
    "FHT41-TR",
    "FHTC3-TR",
    "FI6910ALDI-N-000-RA",
    "FI6990AKDI-N-000-RA",
    "FI6990AKGQ-N-000-RA",
    "FI6991AKDI-N-000-RA",
    "FLD02",
    "FMAMSDXX025WC2C3",
    "FS-IMU601",
    "FSHT30-P",
    "FSHT31-P",
    "FSHT40-N",
    "FSHT40-P",
    "FSHT41-P",
    "FSHTC3-P",
    "FT18B20",
    "FX1900-0000-0025-L",
    "FXLS90322AESR2",
    "GF1409A-40KP",
    "GF1409B-40KP",
    "GF1409B-58KL45M2.0T",
    "GF1409B-58KP",
    "GF15509A1-58KL45M2.0T",
    "GF15509B1-58KL45M2.0T",
    "GF1612A-40K",
    "GH3018",
    "GH6212",
    "GL12516",
    "GL12537",
    "GL3516（5-10K）",
    "GL3528(10-20K)",
    "GL3539（30-50K）",
    "GL3549",
    "GL3637（20-30K）",
    "GL4516",
    "GL4516（5-10K）",
    "GL4528（10-20K）",
    "GL4537（20-30K）",
    "GL4539（30-40K）",
    "GL4539（40-50K）",
    "GL4549（60-100K）",
    "GL48516",
    "GL48539",
    "GL5506（4-7K）",
    "GL5516(5-10)",
    "GL5516A（5-10K）",
    "GL5528(10-20)",
    "GL5528A（15-20K）",
    "GL5537(20-30)",
    "GL5537-1",
    "GL5537-2",
    "GL5537A（25-35K）",
    "GL5539(40-50)",
    "GL5539A（60-80K）",
    "GL5549(80-100)",
    "GL5549A（80-120K）",
    "GL5549（100-150K）",
    "GL5616（5-10K）",
    "GL5626（10-15K）",
    "GL5626（15-20K）",
    "GL5637（25-30K）",
    "GL7516",
    "GL7528",
    "GL7537",
    "GMH2110-C07",
    "GMH2110-E12",
    "GMH8310",
    "GP2AP03VT00F",
    "GP2Y0A21YK0F",
    "GP2Y0A41SK0F",
    "GP2Y1026AU0F",
    "GP6M-006P",
    "GT-PTB1711S-030D-0524-H12-PP",
    "GT36516",
    "GT36528",
    "GT36549",
    "GT712LBDTR-05B",
    "GT712LBDTR-20A",
    "GT712LBDTR-30A",
    "GU1007C-40T & GU1007C-40R",
    "GU1008C-40T & GU1008C-40R",
    "GU1008C-40TR",
    "GU1209C-40TR",
    "GU14095AL42-40TR-T",
    "GU14095B-40TR",
    "GU1410A-40TR",
    "GU1610B-40TR",
    "GU16B01L01-A17",
    "GU16B01L03-A09",
    "GU1812A-40TR",
    "GURC01",
    "GX103",
    "GX18B20U",
    "GX18B20UH",
    "GX21M15U",
    "GXHT11C-T&R",
    "GXHT30AC-RARP-T&R",
    "GXHT30C",
    "GXHT40AD",
    "GXHTC3C",
    "GXHTV4-AD-R2-T&R",
    "GXT310D0",
    "GZP131-701A",
    "GZP160-010S",
    "GZP160-101S",
    "GZP160-201S",
    "GZP168-102S",
    "GZP170-701A",
    "GZP6816D",
    "GZP6857A101KPW50K",
    "GZP6859A040KPP33Z",
    "H2KA301KR1CD00",
    "HACS712ELCTR-05B-T",
    "HAL-HW101A-4T-F",
    "HAL-HW101A-4T-G",
    "HAL-HW101A-F",
    "HAL-HW108A-E",
    "HAL1101UA",
    "HAL1254SSO",
    "HAL1255SSW",
    "HAL2041SO",
    "HAL2072TSW",
    "HAL245SO",
    "HAL2482SN",
    "HAL248G SO",
    "HAL248GUA",
    "HAL2502SW",
    "HAL251SO",
    "HAL3144E",
    "HAL403SO",
    "HAL4391NSO",
    "HAL4392NSO",
    "HAL4393NSO",
    "HAL4394NSO",
    "HAL4395NSO",
    "HAL4396NSO",
    "HAL4397NSO",
    "HAL4901SO",
    "HAL49ESO",
    "HAL9303FSW",
    "HAL9303RSO",
    "HAL9303SW",
    "HAR3725DJ-A",
    "HBP401G101S6",
    "HBP401G102S6",
    "HBP5003D001DBS16-1",
    "HBP5003D003DBS16-1",
    "HBP5003D010DBS16-1",
    "HBP5013D001DBS8-1",
    "HBP5013D003DBS8-1",
    "HBP5013D010DBS8-1",
    "HBP613D010S8",
    "HDC1010YPAR",
    "HDC1080DMBR",
    "HDC2010YPAR",
    "HDC2021DEBR",
    "HDC2080DMBR",
    "HDC3020DEFR",
    "HDC3021DEHR",
    "HDC3022DEJR",
    "HDC3120DEFR",
    "HDS",
    "HDS10",
    "HEDS-5540#A11",
    "HEDS-5540#A12",
    "HEDS-5540#C06",
    "HEDS-5540#H14",
    "HEDS-5540#I02",
    "HEDS-9040#J00",
    "HEDS-9700#F50",
    "HEDS-9720#P50",
    "HEDS-9720#P52",
    "HEDS-9730#A50",
    "HEDS-9730#Q50",
    "HEDS-9731#A50",
    "HEDS-9731#B50",
    "HG-0A14-JSM",
    "HIH8131-021-001",
    "HIS-06K-N",
    "HLK-LD020",
    "HLK-LD021",
    "HLK-LD101V",
    "HLK-LD102",
    "HLK-LD1020",
    "HLK-LD1030",
    "HLK-LD2401",
    "HLK-LD2402",
    "HLK-LD2410B-P",
    "HLK-LD2410C-P",
    "HLK-LD6002C",
    "HLPTSMD021B",
    "HMC1512-TR",
    "HMX3033HNA",
    "HNTC0402-103F3380FB",
    "HNTC0402-104F4250FB",
    "HNTC0603-103F3450FA",
    "HNTC0603-103F3950FB",
    "HNTC0603-104F4250FB",
    "HNTC0805-104F3950FB",
    "HPP845E031R4",
    "HR202L",
    "HS3103",
    "HS4011",
    "HS4111",
    "HSCDTD008A",
    "HSFPAR004A",
    "HSHCAA006A",
    "HSHCAD140A",
    "HSHCAL001B",
    "HSS39ET",
    "HT8314ARTZ",
    "HTS221TR",
    "HX 0805-C2",
    "HX 0805-C2-W8",
    "HX 1210-C06",
    "HX 1210-C10",
    "HX 1210-C30",
    "HX 1210-C45",
    "HX 1210-C60",
    "HX 1210-OS-H260",
    "HX 1210-OS-X160",
    "HX SW-QC15-P",
    "HX SW-QC30-P",
    "HX SW-QC45-P",
    "HX SW-QC60-P",
    "HX3144ESO",
    "HX3144UA",
    "HX6286ESO",
    "HX6286UA",
    "HX6323KSO",
    "HX6472KSO",
    "HX6474KSO",
    "HX6571KSO",
    "HX6639ISO-D",
    "HX6639IUA-A",
    "HX6639IUA-D",
    "HX6659ISO-B",
    "HX6659ISO-D",
    "HX6659IUA-C",
    "HX6659IUA-D",
    "HX712-20-S",
    "HY25A16T12-1",
    "HY40A12R09-1",
    "HY40A12T09-1",
    "HY40A16R12-1",
    "HY40A16T12-1",
    "Human infrared sensor moduleSB312",
    "ICEFPC",
    "ICM-40609-D",
    "ICM-42607-C",
    "ICM-42607-P",
    "ICM-42631",
    "ICM-42670-L",
    "ICM-42670-P",
    "ICM-42688-P(TOKMAS)",
    "ICM-42688P-HXY",
    "ICM-45686",
    "ICP-10125",
    "ICU-30201",
    "IIM-42351",
    "IIM-42652",
    "IIS2DLPCTR",
    "IIS3DHHCTR",
    "IMX335LQN-C",
    "IMX377CQT",
    "IMX515-AAQN-C",
    "IMX585-AAQJ1-C",
    "IMX675-AAQR-G",
    "IMX678-AAQR1-G",
    "IPS2550DE1R",
    "IS486E",
    "ISM330DHCXTR",
    "Infrared Reflective Sensor",
    "JSM451",
    "JSM463",
    "JSM464",
    "JSM6900SO-10A",
    "JSM6920SO-5A",
    "KNTC0603/100KF3950",
    "KNTC0603/10KF3950",
    "KP215F1701",
    "KTH1601TL-ST3",
    "KTH1604SL-FP4",
    "KTH1701FH-ST3",
    "KTH1701PL-ST3",
    "KTH1701SL-ST3",
    "KTH1701SM-ST3",
    "KTH1701SU-ST3",
    "KTH1721TH-ST3",
    "KTH3110-SS3",
    "KTH4603AB-ST3",
    "KTH4621AAT-ST6",
    "KTH4621BAT-ST6",
    "KTH5502HVPDN8-AB256",
    "KTH5502HVPSP8-AB256",
    "KTH5502LVPSP8-AB1024",
    "KTH5701AQ1QNS",
    "KTH5701AQ2QNS",
    "KTH5701AQ3QNS",
    "KTH5702AQ2QNS",
    "KTH5702AQ3QNS",
    "KTH5721AQ2DNE",
    "KTH5721AQ2QNS",
    "KTH5763AQ3DNE",
    "KTH5774AQ3QNS",
    "KTH7111-QN16",
    "KTH7112-QN16",
    "KTH7801-X-N-QN16",
    "KTH7812-X-C-QN16",
    "KTH7812-X-N-QN16",
    "KTH7814-X-C-QN16",
    "KTH7814-X-N-QN16",
    "KTH7823-X-N-QN16",
    "KTH7823-X-N-SOP8",
    "KTM1301SB-ST3",
    "KTM5800",
    "KTM5900",
    "KTM5910",
    "KTY82/110,215",
    "KX022-1020",
    "KX124-1051",
    "KX126-1063",
    "KX134-1211",
    "KXTJ3-1057",
    "L1S-40",
    "LCKFB-GC2093-200W-MIPI-AF-V1",
    "LDC0851HDSGR",
    "LDC1101DRCR",
    "LDC1312DNTR",
    "LDC1614RGHR",
    "LDM",
    "LIS2DH12TR",
    "LIS2DHTR",
    "LIS2DTW12TR",
    "LIS2DTW12TR-MS",
    "LIS2DUX12TR",
    "LIS2DW12TR",
    "LIS2DW12TR-HXY",
    "LIS2DW12TR-MS",
    "LIS2HH12TR",
    "LIS2MDLTR",
    "LJ3405",
    "LLS-MCP1081-65-26",
    "LM20BIM7X/NOPB",
    "LM235Z",
    "LM335Z",
    "LM35DMX/NOPB",
    "LM35DZ/NOPB",
    "LM50BIM3X/NOPB",
    "LM50CIM3X/NOPB",
    "LM60CIM3X/NOPB",
    "LM61BIM3X/NOPB",
    "LM61CIM3X/NOPB",
    "LM73CIMKX-0/NOPB",
    "LM75ADP,118",
    "LM75AIMX/NOPB",
    "LM75BD(UMW)",
    "LM75BD,118(TOKMAS)",
    "LM75BDP(UMW)",
    "LM75BDP-HXY",
    "LMT85LP",
    "LPS22HHTR",
    "LPS25HBTR",
    "LPS27HHWTR",
    "LPS28DFWTR",
    "LR3031A-T",
    "LSM303AGRTR",
    "LSM6DS3TR-C",
    "LSM6DSDTR",
    "LSM6DSLTR",
    "LSM6DSMTR",
    "LSM6DSO32TR",
    "LSM6DSOTR",
    "LSM6DSOWTR",
    "LSM6DSOXTR",
    "LSM6DSV16XTR",
    "LSM6DSV32XTR",
    "LSM6DSVDTR",
    "LSM6DSVETR",
    "LSM6DSVTR",
    "LT-GDM-09",
    "LT-GDM-10",
    "LT-GDM-13",
    "LT-MODS100-IO-A",
    "LT-TLS-5.5-5V-100",
    "LTC2945HUD#PBF",
    "LTR-303ALS-01",
    "LTR-308ALS-01",
    "LTR-329ALS-01",
    "LTR-381RGB-01",
    "LTR-507ALS-01",
    "LTR-553ALS-01",
    "LTR-F216A",
    "LTR-X140A",
    "M117P",
    "M117W",
    "M117Z",
    "M1601B",
    "M1601P",
    "M1820B",
    "M1820Z",
    "M601",
    "M601B",
    "M601W",
    "M601Z",
    "MA300D1-1",
    "MA600AGQE-0000-Z",
    "MA600GQE-0000-Z",
    "MA702GQ-Z",
    "MA735GGU-Z",
    "MA736GGU-Z",
    "MA782GGU-Z",
    "MAX30101EFD+T",
    "MAX31740ATA+T",
    "MAX32664GTGA+",
    "MAX32664GWEC+T",
    "MAX86141ENP+T",
    "MAX86174AENE+T",
    "MC1081A",
    "MC1081L",
    "MC1081PCB",
    "MC1081S",
    "MC11L",
    "MC11S",
    "MC11T",
    "MC12G",
    "MC12T",
    "MCP1085EVK",
    "MCP61S",
    "MCP62",
    "MCP62EVK",
    "MCP62G",
    "MCP9700AT-E/LT",
    "MCP9700AT-E/TT",
    "MCP9700T-E/LT",
    "MCP9700T-E/TT",
    "MDC02",
    "MDC04",
    "MDC04PCB",
    "ME2100",
    "ME2100A-IIC",
    "MER-MCP1081-165-30",
    "MER-MCP1081-260-26",
    "MER-MCP1081-60-45",
    "MF52A103F3950 (A1)",
    "MF52A103J3950 (A1)",
    "MF52D 103F3435-100",
    "MFYM-1S-9-9",
    "MG1A01",
    "MG630",
    "MGH201B1E3",
    "MGH201C1T3",
    "MH253ESO",
    "MHT04",
    "MLC12G",
    "MLS10-1B13",
    "MLX90316KDC-BCG-000-RE",
    "MLX90333EDC-BCT-000-RE",
    "MLX90333KDC-BCT-000-RE",
    "MLX90333LDC-BCT-000-RE",
    "MLX90340LDC-AAA-000-RE",
    "MLX90360LDC-ACD-000-RE",
    "MLX90363KDC-ABB-000-RE",
    "MLX90363KGO-ABB-000-RE",
    "MLX90365KDC-ABD-000-RE",
    "MLX90365LDC-ABD-000-RE",
    "MLX90365LGO-ABD-000-RE",
    "MLX90393ELW-ABA-011-RE",
    "MLX90393ELW-ABA-012-RE",
    "MLX90393SLW-ABA-011-RE",
    "MLX90422GDC-ADD-030-SP",
    "MLX90640ESF-BAB-000-TU",
    "MMA8451QR1",
    "MMA8452QR1",
    "MMC3630KJ",
    "MP3V5004GP",
    "MP3V5050GP",
    "MP3V5050VC6U",
    "MPL3115A2R1",
    "MPRLS0025PA00001A",
    "MPRLS0300YG00001B",
    "MPS-2108-015GC",
    "MPS-3118-015GC",
    "MPU-6509",
    "MPX2010DP",
    "MPX2200AP",
    "MPX2200DP",
    "MPX5500DP",
    "MPX5700GP",
    "MPXHZ6115A6T1",
    "MPXHZ6400AC6T1",
    "MPXM2010GST1",
    "MPXM2051GST1",
    "MPXM2053GST1",
    "MPXV2010DP",
    "MPXV2053DP",
    "MQ-D4B",
    "MQ-D5B",
    "MQ-D6",
    "MQ-G4",
    "MQ-K1",
    "MQ-K4",
    "MQ-K5",
    "MQ-P5",
    "MRS261L",
    "MRS6130-P1806",
    "MRS6240-P2512",
    "MS1022",
    "MS1030",
    "MS2DW12TR",
    "MS560702BA03-50",
    "MS561101BA03-50",
    "MS563702BA03-50",
    "MS580314BA01-50",
    "MS583730BA01-50",
    "MSA321",
    "MSA3S02",
    "MSK1022",
    "MSK1922",
    "MST-mini",
    "MT5301DT-PNP",
    "MT6133AT",
    "MT6501CT-ADD",
    "MT6501CT-ADD-R",
    "MT6501CT-P500-R",
    "MT6501GT-ADD",
    "MT6501GT-ADD-R",
    "MT6502CT-ADD",
    "MT6701CT-ACD",
    "MT6701CT-ACD-R",
    "MT6701CT-AKD-R",
    "MT6701CT-STD-R",
    "MT6816CT-ACD-R",
    "MT6816CT-AKD-R",
    "MT6825GT-EED-R",
    "MT6825GT-STD-R",
    "MT6826SGT-AKD-R",
    "MT6826SGT-STD-R",
    "MT6826SJT-ACD",
    "MT6835GT-STD-R",
    "MT8311ET",
    "MT8315ET",
    "MT8362ET",
    "MT8551AT",
    "MT8553AT",
    "MT8651AT",
    "MT8762AT",
    "MT8762ET",
    "MT9101ET",
    "MT9103DT-1616",
    "MT9103ET",
    "MT9105ET",
    "MT9223CT-30UR5",
    "MTCH9010-I/REB",
    "MTDC-GP22S",
    "MTL200QA",
    "MTP20-B6CO2",
    "MTS01B",
    "MTS01W",
    "MTS01Z",
    "MTS4-OW",
    "MTS4B-OW",
    "MTS4P-OW",
    "MTS4W-OW",
    "MTS4Z",
    "MTS4Z-OW",
    "MW601",
    "MWFD-MCP1081",
    "MWFD-MCP1081-D10.5",
    "MWFD-MCP1081-D12.5",
    "MWFD-MCP1081-D3.5",
    "MWFD-MCP1081-D4.5",
    "MX0400S",
    "MXC4005XC",
    "MXC6655XA",
    "MY1820-15",
    "MY18B20LD10",
    "MY18B20Z",
    "MY18B20Z-15",
    "MY18E20-15",
    "MY9706",
    "NCP03WF104F05RL",
    "NCP03XH103F05RL",
    "NCP15WB473F03RC",
    "NCP15WF104F03RC",
    "NCP15XH103F03RC",
    "NCP18WF104F12RB",
    "NCP18XH103F03RB",
    "NCT75MNR2G",
    "NCU15XH103F60RC",
    "NCU18WF104F6SRB",
    "NCU18XH103F6SRB",
    "NCV75215DB001R2G",
    "NOIP1SN1300A-QTI",
    "NSA2300-QMOR",
    "NSA2860X-QQNR",
    "NSC9260X-QSSR",
    "NSC9260XS-Q0SSR",
    "NSC9260_SSOP",
    "NSM2012-30B5R-DSPR",
    "NSPAS1N115RR01",
    "NSPAS3N107RRD4",
    "NSPDS5F001DT02",
    "NSPGS2F005DTA5",
    "NSPGS5F004RT01",
    "NST1001-QDNR",
    "NST175H-QSPR",
    "NT01A",
    "NTC 10D-9",
    "NTC 5D-11",
    "NTC10D-11",
    "NTCG063JF103FTB",
    "NTCG064EF104FTBX",
    "OPT3001DNPRQ1",
    "OPT3002DNPR",
    "OPT3004DTSR",
    "OPT3101RHFR",
    "OPT4003DNPRQ1",
    "OPT4060DTSR",
    "PAD25-MCP1081",
    "PCT2075DP,118",
    "PGA460TPWR",
    "PIR223D-D0",
    "PIR223D-S0",
    "PRF15BB102RB6RC",
    "PRF15BC102RB6RC",
    "PRF15BD102RB6RC",
    "PRF18BB471QB5RB",
    "PRF18BC471QB5RB",
    "PRF18BD471RS5RB",
    "PRG15BC180MM1RC",
    "PRG18BB470MB1RB",
    "PRG21AR4R7MS5RA",
    "PT2011BS8",
    "PT2011BT6",
    "PT2022AT6",
    "PT2022CT6",
    "PT2041DT6",
    "PT2042AD4",
    "PT2043AD4",
    "PT2043AT6",
    "PT2046AS8",
    "PT2046AT6",
    "PT2051AAD4",
    "PT8A2648WEX",
    "PTC0603X471Q060",
    "PTC0603X471Q070",
    "PTC0603X471Q080",
    "PTC0603X471Q100",
    "PTC0603X471Q110",
    "PTC0603X471Q120",
    "PYQ5868/3774",
    "QMA6100P",
    "QMI8658A",
    "QN0603X103F3950FB",
    "RD602B014B",
    "RD602B016A",
    "RD602C003A",
    "RD611A009C",
    "RD6R1A0019",
    "RD708A029A",
    "RD712A028A",
    "RD712A029C",
    "RDC1014A09",
    "RDC10320RB",
    "RDC1032A0C",
    "RDC501051A",
    "RDC501052A",
    "RDC503051A",
    "RDC503052A",
    "RDC506017A",
    "RDC506018A",
    "RDC803101A",
    "RE46C141SW16TF",
    "RE46C194S16",
    "RH6015C",
    "RH6015D",
    "RH6016C",
    "RH6030",
    "RPR-0521RS",
    "RS6130",
    "Rd-03E-Gesture",
    "Rd-03E-Ranging",
    "Rd-03L_V2",
    "S13131-1536(DYWH)",
    "S18-L262B-2",
    "SC01",
    "SC01B",
    "SC01F",
    "SC02A",
    "SC02B",
    "SC02E",
    "SC02F",
    "SC04B",
    "SC09B",
    "SC12A",
    "SC2202SO-N-TR",
    "SC2242SO-TR",
    "SC2402SO-N-TR",
    "SC2462UA-BK",
    "SC2943SO-TR-Q",
    "SC4001SE-TR",
    "SC4002BU-TR",
    "SC4011DN-TR",
    "SC4011SO-N-TR",
    "SC4015SO-N-A-TR",
    "SC4251D3-TR",
    "SC4251DN-TR",
    "SC4391S6-TR",
    "SC4688DC-TR-Q",
    "SC4689SA-BK-Q",
    "SC4923SO-N-TR",
    "SC60228DC-TR",
    "SC69401DC-SPI-TR-Q",
    "SC69401DC-TR-Q",
    "SC69401HS-TR-Q",
    "SC69411DA-000-TR-Q",
    "SC69431S3-000-TR-Q",
    "SC69431S3-PSI-TR-Q",
    "SC7A20HTR",
    "SCC30-DB-125S",
    "SCD40-D-R1",
    "SCD40-D-R2",
    "SCD41-D-R1",
    "SCW8916B",
    "SD3312A",
    "SD4101R-1",
    "SDNT1005X103F3950FTF",
    "SDNT1608X103F3435FTF",
    "SDNT1608X103F3950FTF",
    "SDNT1608X104F3950FTF",
    "SDNT2012X103F3950FTF",
    "SDP31-500PA-TR-250PCS",
    "SDP36-500PA-TR-250PCS",
    "SDP37-125PA-TR-250PCS",
    "SDP610-500PA",
    "SDP816-125PA",
    "SEN50-SDN-T",
    "SEN63C-SIN-T",
    "SFA40-D-R1",
    "SFH 7074",
    "SFM3505-300-X",
    "SGM452TMS8G/TR",
    "SGP40-D-R4",
    "SGP41-D-R4",
    "SH-SW-C06",
    "SH-SW-C2",
    "SHT20-TR-1.5KS",
    "SHT30-ARP-B2.5KS",
    "SHT30-DIS-B10KS",
    "SHT30-DIS-B2.5KS",
    "SHT30-DIS-F2.5KS",
    "SHT31-ARP-B2.5kS",
    "SHT31-DIS-B2.5kS",
    "SHT31-DIS-F2.5kS",
    "SHT31-DIS-P2.5KS",
    "SHT33-DIS-B2.5kS",
    "SHT35-DIS-F2.5KS",
    "SHT40-AD1B-R2",
    "SHT40-AD1B-R3",
    "SHT40-AD1F-R2",
    "SHT40-AD1P-R2",
    "SHT40-BD1B-R2",
    "SHT40-CD1B-R3",
    "SHT40A-AW1B-R2",
    "SHT40A-FD1B-R2",
    "SHT40I-AD1B-R2",
    "SHT40I-HD1B-R2",
    "SHT41-AD1B-R2",
    "SHT41-AD1F-R2",
    "SHT41A-FD1B-R2",
    "SHT41I-AD1B-R2",
    "SHT45-AD1B-R2",
    "SHTC3-TR-10KS",
    "SHTC3-TR-2.5KS",
    "SI7006-A20-IM1R",
    "SI7021-A20-GM1R",
    "SK1816G-AE3-R",
    "SL-106C",
    "SL1303SB",
    "SL1922",
    "SL2254-5",
    "SL3101-6",
    "SL3102-3",
    "SL3105-6",
    "SL3113-3",
    "SL353HT",
    "SLPT1206AC-LB1",
    "SM353LT",
    "SMD1206-30",
    "SMD1206B050TF/24",
    "SMI230",
    "SMI240",
    "SP490-01-11",
    "SPA06-003",
    "SPL07-003",
    "SPL16-001",
    "SS341RT",
    "SS349RT",
    "SS360NT",
    "SS360ST",
    "SS39ET",
    "SS40AF",
    "SS441R",
    "SS443R",
    "SS496A1",
    "SS49E-JSM",
    "SSP1922",
    "SSP8011AM",
    "STC31-C-R3",
    "STC42A-D-R5",
    "STCC4-D-R3",
    "STK31862",
    "STK3311-X",
    "STK36C61-A",
    "STK8321",
    "STK8328-C",
    "STS40-AD1B-R3",
    "STS40-CD1B-R3",
    "STTS22HTR",
    "STTS751-1DP3F",
    "SW-105AC-10G",
    "SW-168DZW-9G",
    "SW-18015PZR-10G12B3",
    "SW-18025PZR-10G12B5",
    "SW-18110PZR-10G12B2",
    "SW-200CS-19G10G",
    "SW-200D 053",
    "SW-200D-15A10G",
    "SW-200DAC-10G1",
    "SW-200DW-17T3G",
    "SW-200DW-7T5G",
    "SW-200M-14G15N",
    "SW-460-25N10G",
    "SW-460DT",
    "SW-520DS-AB12G",
    "SW-520S-AB185G",
    "SW-58010PD-10B1",
    "SW-58010PWD-4A10S1",
    "SW-58010PWD-4A12S1",
    "SW-58010PWDG-4A12S1",
    "SW-58010PZD-10A10S1",
    "SW-58010PZDG-7A11S1",
    "SW-58012PWD-4A9B1",
    "SW-58015P-ZJ",
    "SW-58015PD-10B3",
    "SW-58025PD-10B5",
    "SW-59010P-WJ",
    "SW-59010P-ZJ",
    "SX9320ICSTRT",
    "SX9324ICSTRT",
    "SY-AG-28BPA",
    "SY-AG-37BM",
    "SY-AQM-37BM",
    "SY-C2H2-37BPM",
    "SY-C2H4-37BM",
    "SY-CH4-11BDPT",
    "SY-CH4-11BSPT",
    "SY-CH4-28BPSA",
    "SY-CH4-35BPC",
    "SY-CH4-35BPM",
    "SY-CH4-35BPS",
    "SY-CH4-37BPM",
    "SY-CH4-47CMC",
    "SY-CO-11BDPT",
    "SY-CO-28BPE",
    "SY-CO-28BPE2",
    "SY-CO-28BPS",
    "SY-CO-35BPM",
    "SY-CO-37BM",
    "SY-CO-37BPM",
    "SY-CO2-11BSPT",
    "SY-CO2-24BMS",
    "SY-CO2-28BMI",
    "SY-DP-36BPF",
    "SY-DS-28BIM",
    "SY-DS-AD",
    "SY-DS-AS",
    "SY-DS-BD",
    "SY-EtOH-37BPM",
    "SY-FRF1-11BSP",
    "SY-GF-35BPM",
    "SY-H2-28BPS",
    "SY-H2-35BPC",
    "SY-H2-35BPM",
    "SY-H2-35BPSC",
    "SY-H2-37BPM",
    "SY-H2S-35BPS",
    "SY-HFLM-11BSP",
    "SY-NH3-28BPS",
    "SY-NH3-35BPM",
    "SY-OPS-21BS",
    "SY-OTB-21BS",
    "SY-SF6-11BDPT",
    "SY-SF6-24BPM",
    "SY-TH-36BP3",
    "SY-TH-36BP5",
    "SY-US-18BD",
    "SY-US-18BRTD",
    "SY-US-18BT",
    "SY-VOC-28BPS",
    "SY-VOC-35BPMA",
    "SY-VOC-35BPMB",
    "SY-VOCs-37BPMA",
    "SY10-VA2",
    "SYMM-CH2-4",
    "SYP16",
    "SYS1002-H2",
    "SYW-1912",
    "T117",
    "T117B",
    "T117B-OW",
    "T117W",
    "T1601B",
    "T1601Z",
    "TC1046VNBTR",
    "TC1047AVNBTR",
    "TC233A",
    "TCD1209DG(8Z,K)",
    "TCD1254GFG(8Z,AA2)",
    "TCD1304DG(8Z,K)",
    "TCIXTMA1",
    "TCP6-MCP1081",
    "TCS40DLR,LF",
    "TCS40DPR,LF",
    "TD-0805-080-A1",
    "TD-1210-X160-A1",
    "TD-1210-X23-A1",
    "TD-1210-X3228-A1",
    "TDBSS0001",
    "TDSEMIC-103A",
    "TDSEMIC-201A",
    "TDSEMIC-488",
    "TDSEMIC-557B",
    "TDSEMIC-616",
    "TEMD6200FX01",
    "TEMT6200FX01",
    "TEPT4400",
    "TEPT5700",
    "TLE49215UHALA1",
    "TLE493DW2B6A0HTSA1",
    "TLE5009E2010FUMA1",
    "TLE5012BE1000",
    "TLE5012BE3005XUMA1",
    "TLE5501 E0002",
    "TLI493DA2B6HTSA1",
    "TLI5012BE1000",
    "TLV493DA1B6HTSA2",
    "TMAG3001A1YBGR",
    "TMAG3001A2YBGR",
    "TMAG5170A1EDGKRQ1",
    "TMAG5170A2QDGKR",
    "TMAG5173C2QDBVRQ1",
    "TMAG5231H1DQDBZR",
    "TMAG5253BA3IQDMRR",
    "TMAG5273A1QDBVR",
    "TMAG5273B1QDBVR",
    "TMAG5273B2QDBVR",
    "TMAG6180EDGKRQ1",
    "TMCS1108A1UQDRQ1",
    "TMF8806-1AM",
    "TMP100NA/3K",
    "TMP101NA/3K",
    "TMP102AIDRLR",
    "TMP102AIDRLR(UMW)",
    "TMP102AQDRLRQ1-TUDI",
    "TMP1075DGKR",
    "TMP1075NDRLR",
    "TMP112AIDRLR(UMW)",
    "TMP112AIDRLR-TUDI",
    "TMP112AQDRLRQ1",
    "TMP112BIDRLR(UMW)",
    "TMP112BIDRLR-TUDI",
    "TMP112NAIDRLR-TUDI",
    "TMP116AIDRVR",
    "TMP117AIDRVR",
    "TMP119AIYBGR",
    "TMP175AIDGKR(UMW)",
    "TMP175AIDGKR-TUDI",
    "TMP175AIDR(UMW)",
    "TMP175AIDR-TUDI",
    "TMP235A2DBZR",
    "TMP235A2DCKR",
    "TMP235A4DBZR",
    "TMP235AEDBZRQ1",
    "TMP236A4DBZR",
    "TMP275AIDGKR",
    "TMP36FSZ(UMW)",
    "TMP36GRTZ(UMW)",
    "TMP36GRTZ-REEL7",
    "TMP432BDGSR",
    "TMP461AIRUNR-S",
    "TMP6131QDYARQ1",
    "TMP6431QDECRQ1",
    "TMP75AIDGKR-TUDI",
    "TMP75AIDR",
    "TMP75AIDR(UMW)",
    "TMP75AIDR-TUDI",
    "TMR2101SO",
    "TPAFE411-QFOR",
    "TPSW-105A-B",
    "TPSW-200D-G",
    "TS01S",
    "TS04",
    "TS04-TD",
    "TS08",
    "TS223B",
    "TTP118-CA6N",
    "TTP223-BA6-TD",
    "TTP223-TD",
    "TTP233H-BA6",
    "TTP233H-HA6",
    "TTY020-CA6",
    "UETCH101DLB0600",
    "UH8100AG-AE3-R",
    "UHE4913G-AE3-R",
    "VB02A",
    "VB10A",
    "VB22A-I",
    "VB22A-U",
    "VB22B-I",
    "VB22B-U",
    "VCNL3030X01-GS08",
    "VCNL36821S",
    "VCNL36828P",
    "VCNL4030X01-GS08",
    "VCNL4040M3OE",
    "VCS2383S",
    "VD6283TX45/1",
    "VEML6030X01",
    "VEML6031X00",
    "VEML6040A3OG",
    "VEML6046X00",
    "VEML7700-TR",
    "VEML7700-TT",
    "VL53L0CXV0DH/1",
    "VL53L1CBV0FY/1",
    "VL53L1CXV0FY/1",
    "VL53L3CXV0DH/1",
    "VL53L4CDV0DH/1",
    "VL53L4CXV0DH/1",
    "VL53L5CXV0GC/1",
    "VL53L8CXV0GC/1",
    "VL53L9CXV0VE/1",
    "VL6180V1NR/1",
    "W1160",
    "WF100DPZ 0.1BG S6 DT",
    "WF100DPZ 0.4BG D6B DT",
    "WF100DPZ 0.4BG S6 DT",
    "WF100DPZ 1BG D6 DT",
    "WF100DPZ 1BG S6 DT",
    "WF100DPZ 2BG S6 DT",
    "WF100SPZ 0.05BG S6 AT",
    "WF100SPZ 0.4BG S6 AT",
    "WF100SPZ 1BG S6 AT",
    "WF162A 11BA T&R",
    "WF162L-11BAR",
    "WF183DE 01BA L8A T&R",
    "WF183DE 15BA L8F T&R",
    "WF183DE 15BA L8N T&R",
    "WF200DPZ 0.005BG S16 DT",
    "WF280A",
    "WF282A",
    "WF3050D 0.4BG L4 DT&R",
    "WF5803F 14BA L8 DT",
    "WF5837F 02BA L4 DT&R",
    "WI-27-203",
    "WI-27-503",
    "WK-MCP1081",
    "WLD-485",
    "WS61",
    "WT4001A-C01",
    "WT4101A-C01",
    "WT4101A-C04L",
    "WT4101B-C04L",
    "WT4101B-C05",
    "WT4102A-C01L",
    "XR3(xp8t)",
    "XW01A",
    "XW01B",
    "XW01T",
    "XW05A",
    "XW06A",
    "XYC-ALS21C-K1",
    "XYC-PI1919GDM-01",
    "XYC-PIR203B-S0",
    "XYC-PIR203Z-S0",
    "XYC-PIR223Z-S0",
    "XYC-PIR224S-S1",
    "XYC-PIR226Z-S0",
    "XYC-PIR244D-D0",
    "XYC-PT0603AC-LB1-S",
    "XYC-PT0805AC-LB1-S",
    "XYC-PT0805BC-B1-S",
    "XYC-PT0805BC-L4-D",
    "XYC-PT1206AC-A8",
    "XYC-PT19C-L1",
    "XYC-PT3528AC-IC",
    "XYC-PT3528AC-L1",
    "XYC-PT3528BC-I9",
    "XYC-PT3E850AC-A1",
    "XYC-PT3E850AC-C4",
    "XYC-PT5E550AC-IC",
    "XYC-PT76B30-L1",
    "XYC-PT76D60-I0",
    "XYC-PTB19B30-L4",
    "XYC-TH4616-S1",
    "YLLCGQ-01-2718-DA1",
    "YM04-CM03-PCBA",
    "ZAM6218A",
    "ZAM6222",
    "ZAM6222B",
    "ZAM6228",
    "ZC25A",
    "ZC25C-1",
    "ZMOD4510AI2R",
    "ZSBM8000QN",
    "ZSCS-2016C-08D-Z4",
    "ZSFS1001-FM",
    "ZSFS1001A-WL",
    "ZSFS1001B-WL",
    "ZSFS1001C-WL",
    "ZSFS1001D-WL",
    "ZSFS1001E-WL",
    "ZSFS1001F-WL",
    "ZSFS1001G-WL",
    "ZSFS1001H-WL",
    "ZSFS1001J-WL",
    "ZSFS1001K-WL",
    "ZSFS1001L-WL",
    "ZSFS1001M-WL",
    "ZSFS1001N-WL",
    "ZSFS1001P-WL",
    "ZSFS1001Q-WL",
    "ZSFS1001R-WL",
    "ZSPD4000QN",
    "ZSPD4003LG",
    "ZSPD4018LG"
};

static int bsp_gap_catalog_known(const char *md) { 
    size_t i, n;
    if (!md || !md[0]) return 0;
    for (i = 0; i < sizeof(bsp_gap_catalog_models) / sizeof(bsp_gap_catalog_models[0]); ++i) {
        n = strlen(bsp_gap_catalog_models[i]);
        if (n > 0 && strncmp(md, bsp_gap_catalog_models[i], n) == 0) return 1;
    }
    return 0;
}

static int bsp_bh1750_read_lux(const char *bus, int addr) {
    unsigned char c = 0x01, d[2];
    int raw;
    if (addr <= 0) addr = 0x23;
    bsp_i2c_write_raw(bus, addr, &c, 1); /* power on */
    c = 0x10; /* continuous H-resolution mode */
    bsp_i2c_write_raw(bus, addr, &c, 1);
    bsp_delay_ms(180);
    if (bsp_i2c_read_bytes(bus, addr, d, 2) != 2) return 0;
    raw = ((int)d[0] << 8) | d[1];
    return (int)((long)raw * 10L / 12L); /* lux = raw / 1.2 */
}

static int bsp_gap_acs_sensitivity(const char *md) {
    if (!md) return 0;
    if (strstr(md, "ACS71240")) {
        if (strstr(md, "030B")) return 66;
        if (strstr(md, "045B")) return 44;
        return 0;
    }
    if (strstr(md, "ACS712")) {
        if (strstr(md, "-05")) return 185;
        if (strstr(md, "-20")) return 100;
        if (strstr(md, "-30")) return 66;
        return 0;
    }
    if (strstr(md, "ACS723") || strstr(md, "ACS724")) {
        if (strstr(md, "-05")) return 400;
        if (strstr(md, "-10")) return 200;
        if (strstr(md, "-20")) return 100;
        if (strstr(md, "-50")) return 40;
        return 0;
    }
    return 0;
}

/* Sensirion SFM3505-300-X (official Datasheet v1.0 10/2025):
 * I2C 7-bit 0x2E, stop 0x3FF9 then start continuous measurement 0x3603,
 * read 9 bytes = three (2 data + CRC8) words. Air raw24 = d0<<16|d1<<8|d3,
 * O2 raw24 = d4<<16|d6<<8|d7. CRC-8 poly 0x31 init 0xFF covers each 2 bytes.
 * Q[slm] = (raw - 0x800000) / 25600 -> return slm*1000. */
static int bsp_flow_sfm3505_read_slm_x1000(const char *bus, int addr, const char *ch)
{
    unsigned char stop[2] = {0x3F, 0xF9};
    unsigned char start[2] = {0x36, 0x03};
    unsigned char d[9];
    long raw;
    int o2 = ch && (strstr(ch, "o2") || strstr(ch, "oxygen"));
    if (addr <= 0) addr = 0x2E;
    bsp_i2c_write_raw(bus, addr, stop, 2);
    bsp_delay_ms(1);
    bsp_i2c_write_raw(bus, addr, start, 2);
    bsp_delay_ms(4);
    if (bsp_i2c_read_bytes(bus, addr, d, 9) != 9) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5] ||
        bsp_gap_crc8(d + 6, 2) != d[8]) return 0;
    raw = o2 ? (((long)d[4] << 16) | ((long)d[6] << 8) | d[7])
             : (((long)d[0] << 16) | ((long)d[1] << 8) | d[3]);
    return (int)((raw - 8388608L) * 1000L / 25600L);
}

static int bsp_gap_model_refine(const char *md, const char *ch, int *out)
{
    if (!out) return 0;
    if (!md) md = "";
    /* 单总线温度 */
    if (bsp_gap_has(md, "DS18B20") || bsp_gap_has(md, "18B20") || bsp_gap_has(md, "MY18") ||
        bsp_gap_has(md, "M1820") || bsp_gap_has(md, "GX18B20") || bsp_gap_has(md, "MTS0")) { *out = bsp_ds18b20_read_x100(g_comp_pin); return 1; }
    /* Sensirion 差压/流量 */
    if (bsp_gap_has(md, "SDP8") || bsp_gap_has(md, "SDP810") || bsp_gap_has(md, "SDP800")) { *out = bsp_pressure_sdp8xx_read_pa(g_comp_bus, g_comp_addr, bsp_gap_has(md, "810") ? 1 : 0); return 1; }
    if (bsp_gap_has(md, "SDP3") || bsp_gap_has(md, "SDP1") || bsp_gap_has(md, "SDP5") || bsp_gap_has(md, "SDP2")) { *out = bsp_pressure_sdp3x_read_pa(g_comp_bus, g_comp_addr, 0x1000, NULL); return 1; }
    if (bsp_gap_has(md, "SFM3505")) { *out = bsp_flow_sfm3505_read_slm_x1000(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SFM3")) { *out = bsp_flow_sfm3xxx_read_slm(g_comp_bus, g_comp_addr, BSP_SFM3000_SCALE, BSP_SFM3000_OFFSET); return 1; }
    if (bsp_gap_has(md, "SFM4") || bsp_gap_has(md, "SFM5") || bsp_gap_has(md, "SFM6")) { *out = bsp_flow_sfm_common_read_slm(g_comp_bus, g_comp_addr, 0x3608); return 1; }
    if (bsp_gap_has(md, "MF570") || bsp_gap_has(md, "D6F") || bsp_gap_has(md, "HAF")) { *out = 0; return 1; } /* 非 SFM 协议，未移植前不冒充 */
    /* 数字超声驱动 ASIC 需专用配置/时间数字接口，不当作模拟换能器 ADC 读取 */
    if (bsp_gap_has(md, "PGA460") || bsp_gap_has(md, "CH201") || bsp_gap_has(md, "ICU-30201") || bsp_gap_has(md, "NCV75215") || bsp_gap_has(md, "MA300D1") || bsp_gap_has(md, "MTDC-")) { *out = 0; return 1; }
    /* 气体: 仅把真正同协议的型号接到 SEN5x / SCD4x / SGP4x / CCS811 */
    if (bsp_gap_has(md, "SEN5")) { *out = bsp_gas_sen5x_read_x10(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SEN6")) { *out = 0; return 1; } /* SEN6x uses Sensirion SHDLC (0x7E framing), not SEN5x direct I2C commands */
    if (bsp_gap_has(md, "SPS30")) { *out = bsp_gas_sps30_read_x10(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SCD4")) { *out = bsp_gas_scd4x_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SGP41")) { *out = bsp_gas_sgp41_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SGP40")) { *out = bsp_gas_sgp4x_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "CCS811")) { *out = bsp_gas_ccs811_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SCD3") || bsp_gap_has(md, "SFA4") || bsp_gap_has(md, "ENS160") || bsp_gap_has(md, "AGS") ||
        bsp_gap_has(md, "SGP30") || bsp_gap_has(md, "SGP5") || bsp_gap_has(md, "STC31") || (bsp_gap_has(md, "SY-") && !bsp_gap_has(md, "SY-US") && !bsp_gap_has(md, "SY-DP") && !bsp_gap_has(md, "SY-FRF"))) { *out = 0; return 1; }
    if (bsp_gap_has(md, "ZE08") || bsp_gap_has(md, "ZE03") || bsp_gap_has(md, "WZ-S") || bsp_gap_has(md, "HCHO") || bsp_gap_has(md, "ME3")) {
        int ppb = bsp_gas_ze08_read_ppb(g_comp_bus);
        *out = ppb >= 0 ? ppb / 1000 : bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch) * 5000 / 4095;
        return 1;
    }
    if (bsp_gap_has(md, "TGS") || bsp_gap_has(md, "MQ-") || bsp_gap_has(md, "SGPC") || bsp_gap_has(md, "WSP")) {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        int rs = bsp_gas_tgs_rs_ohm(adc, 4095, 5000, 10000, 5000);
        if (strstr(ch, "raw")) *out = adc;
        else if (strstr(ch, "voltage")) *out = adc * 5000 / 4095;
        else *out = rs > 0 ? bsp_gas_tgs_ppm_from_ratio(rs, 10000, 800, 100, 300, 1000) : adc;
        return 1;
    }
    /* 光谱/环境光/接近/UV/ToF: 各芯片独立协议，不跨协议套用 */
    if (bsp_gap_has(md, "AS7343")) { *out = bsp_opt_as7343_channel_x100(g_comp_bus, g_comp_addr, ch, g_comp_threshold); return 1; }
    if (bsp_gap_has(md, "AS7341") || bsp_gap_has(md, "AS735") || bsp_gap_has(md, "AS742") || bsp_gap_has(md, "AS732") || bsp_gap_has(md, "AS733")) { *out = 0; return 1; } /* 寄存器映射与 AS7343 不同 */
    if (bsp_gap_has(md, "TCS34")) { *out = bsp_opt_tcs34xx_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "AS7265")) { *out = bsp_opt_as7265x_read_channel(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "AS7262") || bsp_gap_has(md, "AS7263")) { *out = 0; return 1; } /* 单芯片 AS7262/63 虚拟寄存器协议与 AS7265x 不同 */
    if (bsp_gap_has(md, "VEML6046")) { *out = bsp_opt_veml6046_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "VEML7700") || bsp_gap_has(md, "VEML6030")) { *out = bsp_opt_veml_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "BH1750")) { *out = bsp_bh1750_read_lux(g_comp_bus, g_comp_addr); return 1; }
    if (bsp_gap_has(md, "OPT3101") || bsp_gap_has(md, "VL53") || bsp_gap_has(md, "STHS34")) { *out = 0; return 1; }
    if (bsp_gap_has(md, "OPT40")) { *out = bsp_opt_opt40xx_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "VCNL4040") || bsp_gap_has(md, "VCNL4200")) { *out = bsp_opt_vcnl_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "TMF88") || bsp_gap_has(md, "TMF8")) { *out = bsp_opt_tmf88xx_distance_mm(g_comp_bus, g_comp_addr, md); return 1; }
    if (bsp_gap_has(md, "GUVA") || bsp_gap_has(md, "GUVC") || bsp_gap_has(md, "GUVB") || bsp_gap_has(md, "UVM-30")) { *out = bsp_opt_uv_index_x10(g_comp_bus, bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, md); return 1; }
    /* 电参数/电流计量 */
    if (bsp_gap_has(md, "ADA714") || bsp_gap_has(md, "ADE791") || bsp_gap_has(md, "ADE793") || bsp_gap_has(md, "ADE797") ||
        bsp_gap_has(md, "ADE78") || bsp_gap_has(md, "ADE94") || bsp_gap_has(md, "ATM90E32") || bsp_gap_has(md, "ATM90E36") ||
        bsp_gap_has(md, "RN8209") || bsp_gap_has(md, "BL09") || bsp_gap_has(md, "CS5460")) { *out = 0; return 1; } /* 以上型号寄存器/帧协议与已移植的 ADE9000/ATM90E26/RN8302B 不同 */
    if (bsp_gap_has(md, "ATM90E26") || bsp_gap_has(md, "ADE9000") || bsp_gap_has(md, "MCP39F511") || bsp_gap_has(md, "MCP39F521") ||
        bsp_gap_has(md, "HLW8110") || bsp_gap_has(md, "HLW8112") || bsp_gap_has(md, "RN8302")) { *out = bsp_gap_energy(md, ch); return 1; }
    if (bsp_gap_has(md, "ADE") || bsp_gap_has(md, "ATM90E") || bsp_gap_has(md, "RN82") || bsp_gap_has(md, "MCP39F") || bsp_gap_has(md, "HLW811")) { *out = 0; return 1; }
    if (bsp_gap_has(md, "ACS712") || bsp_gap_has(md, "ACS723") || bsp_gap_has(md, "ACS724") || bsp_gap_has(md, "ACS71240")) {
        int sens = bsp_gap_acs_sensitivity(md);
        *out = sens > 0 ? bsp_energy_hall_current_ma(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, 1650, sens) : 0;
        return 1;
    }
    /* 力/称重应变桥 */
    if (bsp_gap_has(md, "ADS1248")) { *out = bsp_force_ads1248_read24(g_comp_bus, g_comp_pin); return 1; }
    if (bsp_gap_has(md, "ADS1231")) {
        *out = g_comp_cur->pin2[0] ? bsp_force_ads1231_read24(g_comp_pin, g_comp_cur->pin2) : 0;
        return 1;
    }
    if (bsp_gap_has(md, "HX71") || bsp_gap_has(md, "HX7") || bsp_gap_has(md, "CS1237")) {
        *out = g_comp_cur->pin2[0] ? bsp_force_hx711_read24(g_comp_pin, g_comp_cur->pin2, strstr(ch, "b") ? 26 : 25) : 0;
        return 1;
    }
    if (bsp_gap_has(md, "NAU780")) { *out = 0; return 1; } /* NAU7802 is I2C 0x2A (regs 0x00/0x01/0x02/0x1E), not HX711 2-wire */
    if (bsp_gap_has(md, "ZSF")) { *out = 0; return 1; }    /* ZSFS1001 is I2C force sensor, not HX711 */
    if (bsp_gap_has(md, "FX1900")) { *out = 0; return 1; } /* FX1900 analog/amplified output, not HX711 */
    /* 电容-数字转换 IC: AD715x/AD774x/FDC22xx/LDC16xx 的寄存器地址/位宽各不相同，未逐一移植前明确返回 0 */
    if (bsp_gap_has(md, "AD715") || bsp_gap_has(md, "AD774") || bsp_gap_has(md, "FDC22") || bsp_gap_has(md, "FDC10") || bsp_gap_has(md, "LDC16") || bsp_gap_has(md, "LDC10") || bsp_gap_has(md, "LDC13") || bsp_gap_has(md, "PCap") || bsp_gap_has(md, "MCP6")) { *out = 0; return 1; }
    /* IMU: 只有 MPU60xx/MPU9xxx 走 MPU6050 寄存器；其余未移植前返回 0，不套错协议 */
    if (bsp_gap_has(md, "MPU6") || bsp_gap_has(md, "MPU-")) { *out = bsp_imu_read_x100(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "ICM-") || bsp_gap_has(md, "LSM6") || bsp_gap_has(md, "LSM3") || bsp_gap_has(md, "ADXL3") || bsp_gap_has(md, "ADXL2") ||
        bsp_gap_has(md, "BMI") || bsp_gap_has(md, "LIS2DTW") || bsp_gap_has(md, "KXTJ") || bsp_gap_has(md, "KX1") || bsp_gap_has(md, "BMA") ||
        bsp_gap_has(md, "QMA") || bsp_gap_has(md, "QMI") || bsp_gap_has(md, "MMA") || bsp_gap_has(md, "SC7A") || bsp_gap_has(md, "IIM-") ||
        bsp_gap_has(md, "ASM330") || bsp_gap_has(md, "IIS2") || bsp_gap_has(md, "IS3DH") || bsp_gap_has(md, "ADXL100") || bsp_gap_has(md, "ADIS16") || bsp_gap_has(md, "TLI")) { *out = 0; return 1; }
    /* 磁角度: AS5600 是 I2C；其余角度芯片未移植前返回 0 */
    if (bsp_gap_has(md, "AS5600")) { *out = bsp_mag_as5600_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "MT67") || bsp_gap_has(md, "MT65") || bsp_gap_has(md, "MT68") || bsp_gap_has(md, "AS504") || bsp_gap_has(md, "TLE501") || bsp_gap_has(md, "TLE50") ||
        bsp_gap_has(md, "MA7") || bsp_gap_has(md, "MA6") || bsp_gap_has(md, "TMAG5170") || bsp_gap_has(md, "KTH7") || bsp_gap_has(md, "KTH5") || bsp_gap_has(md, "KTH4") ||
        bsp_gap_has(md, "MLX9037") || bsp_gap_has(md, "MLX9036") || bsp_gap_has(md, "SC60") || bsp_gap_has(md, "SC69")) { *out = 0; return 1; }
    /* 3D 磁: LIS2MDL 真 I2C 驱动；TMAG5273/MLX90393/MMC/TLV493 等未移植前返回 0 */
    if (bsp_gap_has(md, "LIS2MDL")) { *out = bsp_mag_lis2mdl_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "TMAG5273") || bsp_gap_has(md, "BMM") || bsp_gap_has(md, "AK09918") || bsp_gap_has(md, "MLX90393") || bsp_gap_has(md, "MMC") ||
        bsp_gap_has(md, "TLV493") || bsp_gap_has(md, "HMC5883") || bsp_gap_has(md, "QMC5883") || bsp_gap_has(md, "HSCDTD")) { *out = 0; return 1; }
    /* 生物电 / PPG */
    if (bsp_gap_has(md, "MAX301")) { *out = bsp_gap_max30102_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "AD823") || bsp_gap_has(md, "ADAS1") || bsp_gap_has(md, "SFH7")) { *out = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch); return 1; }
    if (bsp_gap_has(md, "MAX86") || bsp_gap_has(md, "MAX300") || bsp_gap_has(md, "ADS129") || bsp_gap_has(md, "ADS131") || bsp_gap_has(md, "AFE4")) { *out = 0; return 1; }
    /* 温度 IC: 模拟输出走 ADC，数字 I2C 走真实寄存器，不把 MCP9700/LM35/KTY 当 I2C */
    if (bsp_gap_has(md, "MCP9700") || bsp_gap_has(md, "TMP235") || bsp_gap_has(md, "LM50") || bsp_gap_has(md, "TC1047")) { *out = bsp_adc_temp_c_to_x100(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, 500, 1000); return 1; }
    if (bsp_gap_has(md, "LM35")) { *out = bsp_adc_temp_c_to_x100(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, 0, 1000); return 1; }
    if (bsp_gap_has(md, "LM60")) { *out = bsp_adc_temp_c_to_x100(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, 424, 625); return 1; }
    if (bsp_gap_has(md, "KTY") || bsp_gap_has(md, "STS40") || bsp_gap_has(md, "LM20")) { *out = 0; return 1; }
    if (bsp_gap_has(md, "TMP1") || bsp_gap_has(md, "LM75") || bsp_gap_has(md, "ADT74") || bsp_gap_has(md, "STLM75") || bsp_gap_has(md, "NCT75") || bsp_gap_has(md, "MAX317")) { *out = bsp_th_i2c_read_x100(g_comp_bus, g_comp_addr, md, ch); return 1; }
    /* 指纹/人脸: 不是 GPIO 开关，未移植专用 SDK 前返回 0 */
    if (bsp_gap_has(md, "FPC") || bsp_gap_has(md, "指纹") || bsp_gap_has(md, "人脸")) { *out = 0; return 1; }
    if (bsp_gap_has(md, "BME68") || bsp_gap_has(md, "BME69")) { *out = 0; return 1; }
    /* Not matched by a model-specific driver here: fall through to
     * bsp_gap_family_base(). Family bases are honest: valid analog/digital/
     * resistor-divider bases run, while mixed/broad bases return explicit
     * unsupported (0). Do NOT short-circuit catalog models to 0 here or
     * valid base drivers (SHT4x/AHT/HDC/SHT3x/TMP/LM75, GPIO switches,
     * ADC/divider families) are shadowed and never execute. */
    (void)bsp_gap_catalog_known(md);
    return 0;
}

/* 按族(物理量)给出正确的真实驱动。混合族的细分已在 bsp_gap_model_refine 完成。 */
static int bsp_gap_family_base(int driver_id, const char *md, const char *ch)
{
    switch (driver_id) {
    /* ===== 19 broad gap_* families: no single family-wide protocol. =====
     * Supported models are dispatched by bsp_gap_model_refine above; any
     * unknown/unsupported model returns honest 0 instead of borrowing a
     * neighbouring family's driver. */
    case BSP_COMP_ID_GAP_OPTICAL_SPECTRUM: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_FORCE_TORQUE: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PRESSURE_FLOW: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_LEVEL_RADAR: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_ENERGY_METER: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_BMS_INSULATION: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_GAS_SPECIAL: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_WATER_COD: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_WATER_ION: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_AGRICULTURE: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_TRANSMITTER_420MA: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_VIBRATION_ACOUSTIC: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_MMWAVE_RADAR: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_ENV_RADIATION: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_BIOMEDICAL: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_BIOMETRIC_HMI: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_CAPACITIVE_SENSE: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_MAGNETIC_ANGLE: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_ENCODER_DISPLACEMENT: return bsp_i2c_gap_unsupported(ch);
    /* ===== 32 gap_parts_s* families ===== */
    case BSP_COMP_ID_GAP_PARTS_S1:  return bsp_th_i2c_read_x100(g_comp_bus, g_comp_addr, md, ch); /* md-validated temp/humidity protocols; unknown -> 0 */
    case BSP_COMP_ID_GAP_PARTS_S2:  return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S3:  return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S4:  return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S5:  return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S6:  return bsp_i2c_gap_unsupported(ch); /* mixed temp: DS18B20 1-Wire/ADC/I2C handled by refine */
    case BSP_COMP_ID_GAP_PARTS_S7:  return bsp_i2c_gap_unsupported(ch); /* pressure: only known drivers in refine */
    case BSP_COMP_ID_GAP_PARTS_S8:  return bsp_i2c_gap_unsupported(ch); /* SDP8xx/SDP3x handled by refine */
    case BSP_COMP_ID_GAP_PARTS_S9:  return bsp_i2c_gap_unsupported(ch); /* ambient light: BH1750/VEML/TCS/AS/OPT handled by refine */
    case BSP_COMP_ID_GAP_PARTS_S10: return bsp_i2c_gap_unsupported(ch); /* accel: MPU handled by refine */
    case BSP_COMP_ID_GAP_PARTS_S11: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S12: return bsp_gap_switch(ch); /* vibration SW/HX/TD switches: valid digital switch */
    case BSP_COMP_ID_GAP_PARTS_S13: return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch); /* analog ultrasonic receiver output (raw ADC) */
    case BSP_COMP_ID_GAP_PARTS_S14: return bsp_gap_switch(ch); /* PIR digital output switches */
    case BSP_COMP_ID_GAP_PARTS_S15: return bsp_i2c_gap_unsupported(ch); /* cap sensor: known AD715/AD774/FDC/LDC in refine */
    case BSP_COMP_ID_GAP_PARTS_S16: return bsp_i2c_gap_unsupported(ch); /* proximity: known VCNL/TMF/VL53/OPT in refine */
    case BSP_COMP_ID_GAP_PARTS_S17: return 0; /* image sensors need MIPI/DVP/CCD SDK */
    case BSP_COMP_ID_GAP_PARTS_S18: return bsp_i2c_gap_unsupported(ch); /* force: ADS/HX711 in refine */
    case BSP_COMP_ID_GAP_PARTS_S19: return bsp_i2c_gap_unsupported(ch); /* PPG: MAX30102 in refine */
    case BSP_COMP_ID_GAP_PARTS_S20: return bsp_spi_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S21: return bsp_gap_switch(ch); /* float level switch: valid digital switch */
    case BSP_COMP_ID_GAP_PARTS_S22: return bsp_i2c_gap_unsupported(ch); /* flow: SFM3xxx in refine */
    case BSP_COMP_ID_GAP_PARTS_S23: return bsp_gap_switch(ch); /* TTP touch modules: valid digital switch */
    case BSP_COMP_ID_GAP_PARTS_S24: return bsp_i2c_gap_unsupported(ch); /* mixed special: per-model in refine */
    case BSP_COMP_ID_GAP_PARTS_S25: return bsp_gap_soil_weather(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), "light"); /* photoresistor divider valid for all */
    case BSP_COMP_ID_GAP_PARTS_S26: return bsp_gap_ntc(ch); /* NTC thermistor divider valid for all */
    case BSP_COMP_ID_GAP_PARTS_S27: return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch); /* PTC divider: raw ADC (PTC is not NTC formula) */
    case BSP_COMP_ID_GAP_PARTS_S28: return bsp_gap_switch(ch); /* digital hall switch valid for all */
    case BSP_COMP_ID_GAP_PARTS_S29: return bsp_i2c_gap_unsupported(ch); /* current: sensed ACS models in refine, rest honest 0 */
    case BSP_COMP_ID_GAP_PARTS_S30: return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch); /* linear hall analog voltage */
    case BSP_COMP_ID_GAP_PARTS_S31: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S32: return bsp_i2c_gap_unsupported(ch);
    /* ===== 第二批 4 个真实模拟/GPIO 传感器族 (gap2_s_*) ===== */
    case BSP_COMP_ID_GAP2_S_NTC:   return bsp_gap_ntc(ch);
    case BSP_COMP_ID_GAP2_S_PTC:   return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
    case BSP_COMP_ID_GAP2_S_PHOTO: return bsp_gap_soil_weather(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), "light");
    case BSP_COMP_ID_GAP2_S_HALL:  return bsp_gap_switch(ch);
    default: return 0;
    }
}

/* 统一入口: 强型号细分优先, 否则按族物理量。 */
static int bsp_gap_sensor_read(int driver_id, const char *md, const char *ch)
{
    int out = 0;
    if (driver_id == BSP_COMP_ID_GAP2_S_NTC || driver_id == BSP_COMP_ID_GAP2_S_PTC ||
        driver_id == BSP_COMP_ID_GAP2_S_PHOTO || driver_id == BSP_COMP_ID_GAP2_S_HALL)
        return bsp_gap_family_base(driver_id, md, ch);
    if (bsp_gap_model_refine(md, ch, &out)) return out;
    return bsp_gap_family_base(driver_id, md, ch);
}

/* 统一初始化: 按 g_comp_bus 选择 I2C/SPI/UART/ADC/GPIO 总线初始化。 */
static void bsp_gap_sensor_init(int driver_id)
{
    if (driver_id == BSP_COMP_ID_GAP_PARTS_S17) return; /* image sensor: no generic bus */
    if (strstr(g_comp_bus, "SPI")) {
        bsp_spi_init(g_comp_bus, "PA5", "PA7", "PA6", g_comp_pin);
    } else if (strstr(g_comp_bus, "USART") || strstr(g_comp_bus, "UART")) {
        bsp_uart_init(g_comp_bus,
            (strstr(g_comp_model, "SEN5") || strstr(g_comp_model, "LD")) ? 115200 : 9600,
            "PA9", "PA10");
    } else if (strstr(g_comp_bus, "I2C")) {
        bsp_i2c_init(g_comp_bus, 100000, "PB6", "PB7");
    } else if (strstr(g_comp_bus, "GPIO") || strstr(g_comp_bus, "DO") || strstr(g_comp_bus, "DIGITAL")) {
        if (driver_id == BSP_COMP_ID_GAP_PARTS_S6) {
            bsp_gpio_init(g_comp_pin, "BSP_GPIO_OUT_OD");
            bsp_gpio_write(g_comp_pin, 1);
        } else {
            bsp_gpio_init(g_comp_pin, "BSP_GPIO_IN_PULLUP");
        }
    } else {
        bsp_gpio_init(g_comp_pin, "BSP_GPIO_ANALOG");
    }
}

/* True only for the 19 broad gap_* families and 32 gap_parts_s* families. */
static int bsp_is_gap_driver(int driver_id)
{
    switch (driver_id) {
    case BSP_COMP_ID_GAP_AGRICULTURE: return 1;
    case BSP_COMP_ID_GAP_BIOMEDICAL: return 1;
    case BSP_COMP_ID_GAP_BIOMETRIC_HMI: return 1;
    case BSP_COMP_ID_GAP_BMS_INSULATION: return 1;
    case BSP_COMP_ID_GAP_CAPACITIVE_SENSE: return 1;
    case BSP_COMP_ID_GAP_ENCODER_DISPLACEMENT: return 1;
    case BSP_COMP_ID_GAP_ENERGY_METER: return 1;
    case BSP_COMP_ID_GAP_ENV_RADIATION: return 1;
    case BSP_COMP_ID_GAP_FORCE_TORQUE: return 1;
    case BSP_COMP_ID_GAP_GAS_SPECIAL: return 1;
    case BSP_COMP_ID_GAP_LEVEL_RADAR: return 1;
    case BSP_COMP_ID_GAP_MAGNETIC_ANGLE: return 1;
    case BSP_COMP_ID_GAP_MMWAVE_RADAR: return 1;
    case BSP_COMP_ID_GAP_OPTICAL_SPECTRUM: return 1;
    case BSP_COMP_ID_GAP_PRESSURE_FLOW: return 1;
    case BSP_COMP_ID_GAP_TRANSMITTER_420MA: return 1;
    case BSP_COMP_ID_GAP_VIBRATION_ACOUSTIC: return 1;
    case BSP_COMP_ID_GAP_WATER_COD: return 1;
    case BSP_COMP_ID_GAP_WATER_ION: return 1;
    case BSP_COMP_ID_GAP_PARTS_S1: return 1;
    case BSP_COMP_ID_GAP_PARTS_S2: return 1;
    case BSP_COMP_ID_GAP_PARTS_S3: return 1;
    case BSP_COMP_ID_GAP_PARTS_S4: return 1;
    case BSP_COMP_ID_GAP_PARTS_S5: return 1;
    case BSP_COMP_ID_GAP_PARTS_S6: return 1;
    case BSP_COMP_ID_GAP_PARTS_S7: return 1;
    case BSP_COMP_ID_GAP_PARTS_S8: return 1;
    case BSP_COMP_ID_GAP_PARTS_S9: return 1;
    case BSP_COMP_ID_GAP_PARTS_S10: return 1;
    case BSP_COMP_ID_GAP_PARTS_S11: return 1;
    case BSP_COMP_ID_GAP_PARTS_S12: return 1;
    case BSP_COMP_ID_GAP_PARTS_S13: return 1;
    case BSP_COMP_ID_GAP_PARTS_S14: return 1;
    case BSP_COMP_ID_GAP_PARTS_S15: return 1;
    case BSP_COMP_ID_GAP_PARTS_S16: return 1;
    case BSP_COMP_ID_GAP_PARTS_S17: return 1;
    case BSP_COMP_ID_GAP_PARTS_S18: return 1;
    case BSP_COMP_ID_GAP_PARTS_S19: return 1;
    case BSP_COMP_ID_GAP_PARTS_S20: return 1;
    case BSP_COMP_ID_GAP_PARTS_S21: return 1;
    case BSP_COMP_ID_GAP_PARTS_S22: return 1;
    case BSP_COMP_ID_GAP_PARTS_S23: return 1;
    case BSP_COMP_ID_GAP_PARTS_S24: return 1;
    case BSP_COMP_ID_GAP_PARTS_S25: return 1;
    case BSP_COMP_ID_GAP_PARTS_S26: return 1;
    case BSP_COMP_ID_GAP_PARTS_S27: return 1;
    case BSP_COMP_ID_GAP_PARTS_S28: return 1;
    case BSP_COMP_ID_GAP_PARTS_S29: return 1;
    case BSP_COMP_ID_GAP_PARTS_S30: return 1;
    case BSP_COMP_ID_GAP_PARTS_S31: return 1;
    case BSP_COMP_ID_GAP_PARTS_S32: return 1;
    case BSP_COMP_ID_GAP2_S_NTC:   return 1;
    case BSP_COMP_ID_GAP2_S_PTC:   return 1;
    case BSP_COMP_ID_GAP2_S_PHOTO: return 1;
    case BSP_COMP_ID_GAP2_S_HALL:  return 1;
    default: return 0;
    }
}

static void bsp_gap_dispatch_init(int driver_id)
{
    if (bsp_is_gap_driver(driver_id)) bsp_gap_sensor_init(driver_id);
}

static int bsp_gap_dispatch_read(int driver_id, const char *md, const char *ch)
{
    if (!bsp_is_gap_driver(driver_id)) return 0;
    return bsp_gap_sensor_read(driver_id, md, ch);
}

void bsp_component_select(int slot)
{
    if (slot < 0 || slot >= BSP_COMP_MAX_SLOTS) slot = 0;
    g_comp_slot = slot;
    g_comp = &g_comp_slots[slot];
    g_comp->used = 1;
}
void bsp_component_init(int driver_id, const char *pin, const char *bus, const char *address)
{
    char pbuf[3][24];
    if (!g_comp->pin[0]) bsp_comp_store(g_comp->pin, sizeof(g_comp->pin), "PA0");
    if (!g_comp->bus[0]) bsp_comp_store(g_comp->bus, sizeof(g_comp->bus), "GPIO");
    if (pin && pin[0]) {
        int npins = bsp_split_pins(pin, pbuf);
        if (npins > 0) bsp_pin_copy(g_comp->pin, sizeof(g_comp->pin), pbuf[0]);
        if (npins > 1) bsp_pin_copy(g_comp->pin2, sizeof(g_comp->pin2), pbuf[1]); else g_comp->pin2[0] = 0;
        if (npins > 2) bsp_pin_copy(g_comp->pin3, sizeof(g_comp->pin3), pbuf[2]); else g_comp->pin3[0] = 0;
    }
    if (bus && bus[0]) bsp_comp_store(g_comp->bus, sizeof(g_comp->bus), bus);
    g_comp_addr = bsp_gap_fix_i2c_addr(g_comp_model, bsp_parse_addr(address));
    g_comp->adc_ch = bsp_pin_adc_channel(g_comp->pin);
    g_comp->used = 1;
    (void)driver_id;
}
int bsp_component_read(int driver_id, const char *channel)
{
    (void)driver_id; (void)channel;
    return bsp_adc_read("ADC1", 0);
}
void bsp_component_write(int driver_id, const char *channel, const char *value)
{
    (void)driver_id; (void)channel; (void)value;
}
void bsp_component_on_event(int driver_id, int event, bsp_event_cb_t handler)
{
    (void)driver_id; (void)event; (void)handler;
}
/* Family defaults are shared by every model in a gap family; map them to
 * the real 7-bit address of the selected chip when the configured address is
 * unset or still equals the family default.  An explicit non-default address
 * (for example SHT3x ADDR-high 0x45 or BH1750 ADDR-high 0x5C) is preserved. */
static int bsp_gap_fix_i2c_addr(const char *md, int addr)
{
    if (!md) md = "";
    if (strstr(md, "AHT10") || strstr(md, "AHT20") || strstr(md, "AHT21") || strstr(md, "DHT20")) {
        if (addr == 0 || addr == 0x44) return 0x38;
    }
    if (strstr(md, "SHT2") || strstr(md, "HTU21") || strstr(md, "Si70") || strstr(md, "SI70") ||
        strstr(md, "HDC10") || strstr(md, "HDC20")) {
        if (addr == 0 || addr == 0x44) return 0x40;
    }
    if (strstr(md, "SHTC1") || strstr(md, "SHTC3")) {
        if (addr == 0 || addr == 0x44) return 0x70;
    }
    if (strstr(md, "HTS221")) {
        if (addr == 0 || addr == 0x44) return 0x5F;
    }
    if (strstr(md, "SHT4") || strstr(md, "SHT3") || strstr(md, "SHT85") || strstr(md, "HDC302")) {
        if (addr == 0) return 0x44;
    }
    if (strstr(md, "TMP1") || strstr(md, "LM75") || strstr(md, "ADT74") || strstr(md, "STLM75") ||
        strstr(md, "NCT75") || strstr(md, "MAX317")) {
        if (addr == 0 || addr == 0x44 || addr == 0x76) return 0x48;
    }
    if (strstr(md, "SCD4")) {
        if (addr == 0 || addr == 0x61 || addr == 0x58) return 0x62;
    }
    if (strstr(md, "SGP40") || strstr(md, "SGP41")) {
        if (addr == 0 || addr == 0x61 || addr == 0x58) return 0x59;
    }
    if (strstr(md, "CCS811")) {
        if (addr == 0 || addr == 0x61 || addr == 0x58) return 0x5A;
    }
    if (strstr(md, "SEN5") || strstr(md, "SEN6") || strstr(md, "SPS30")) {
        if (addr == 0 || addr == 0x61) return 0x69;
    }
    if (strstr(md, "AS734")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x39;
    }
    if (strstr(md, "TCS34")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x29;
    }
    if (strstr(md, "AS726")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x49;
    }
    if (strstr(md, "VEML6046") || strstr(md, "VEML7700") || strstr(md, "VEML6030")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x10;
    }
    if (strstr(md, "OPT40")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x44;
    }
    if (strstr(md, "VCNL4200")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C || addr == 0x60) return 0x51;
    }
    if (strstr(md, "VCNL4040")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x60;
    }
    if (strstr(md, "TMF88") || strstr(md, "TMF8")) {
        if (addr == 0 || addr == 0x60 || addr == 0x29) return 0x41;
    }
    if (strstr(md, "SDP3")) {
        if (addr == 0 || addr == 0x40) return 0x21;
    }
    if (strstr(md, "SDP8")) {
        if (addr == 0) return 0x40;
    }
    if (strstr(md, "SFM3")) {
        if (addr == 0) return 0x40;
    }
    if (strstr(md, "AS5600")) {
        if (addr == 0 || addr == 0x3C) return 0x36;
    }
    if (strstr(md, "BH1750") || strstr(md, "BH1721") || strstr(md, "BH1751")) {
        if (addr == 0 || addr == 0x3C) return 0x23;
    }
    if (strstr(md, "LIS2MDL")) {
        if (addr == 0) return 0x1E;
    }
    if (strstr(md, "MAX301")) {
        if (addr == 0) return 0x57;
    }
    if (strstr(md, "MPU6") || strstr(md, "MPU-")) {
        if (addr == 0) return 0x68;
    }
    return addr;
}

void bsp_component_init_model(int driver_id, const char *model, const char *pin, const char *bus, const char *address)
{
    if (model) bsp_comp_store(g_comp_model, sizeof(g_comp_model), model);
    bsp_component_init(driver_id, pin, bus, address);
    bsp_gap_dispatch_init(driver_id);
}
int bsp_component_read_model(int driver_id, const char *model, const char *channel)
{
    const char *md = model && model[0] ? model : g_comp_model;
    const char *ch = channel && channel[0] ? channel : "value";
    int hw_value = 0;
    if (bsp_hw_component_read_model(driver_id, md, g_comp_pin, ch, &hw_value)) return hw_value;
    if (bsp_is_gap_driver(driver_id)) return bsp_gap_dispatch_read(driver_id, md, ch);
    (void)driver_id; (void)md; (void)ch;
    return bsp_adc_read("ADC1", 0);
}
void bsp_component_write_model(int driver_id, const char *model, const char *channel, const char *value)
{
    (void)driver_id; (void)model; (void)channel; (void)value;
}
void bsp_component_on_event_model(int driver_id, const char *model, int event, bsp_event_cb_t handler)
{
    (void)driver_id; (void)model; (void)event; (void)handler;
}
void bsp_component_power(int driver_id, int action, const char *pin, const char *bus, const char *address, unsigned duration_ms)
{
    (void)driver_id; (void)pin; (void)bus; (void)address;
    g_comp_power_on = action != 0;
    if (duration_ms) bsp_delay_ms(duration_ms);
}
void bsp_component_power_model(int driver_id, const char *model, int action, const char *pin, const char *bus, const char *address, unsigned duration_ms)
{
    (void)model;
    bsp_component_power(driver_id, action, pin, bus, address, duration_ms);
}

/* ===== Low power ===== */
void bsp_mcu_low_power_enter(int mode, int wake_source, int edge, const char *wake_pin, unsigned duration_ms, int restore_clock)
{
    (void)wake_source; (void)edge; (void)wake_pin;
    if (duration_ms > 0) bsp_delay_ms(duration_ms);
    if (mode >= 0 && mode <= 3) {
        __WFI();
    }
    if (restore_clock) SystemCoreClockUpdate();
}
void bsp_mcu_wake(void)
{
    __WFI();
}

/* === BSP-T7-ACTIVE-CHIP-RUNTIME (ported from tilePlatformSource 2026-12-27) === */
/* TileMCU active-chip register-level command boundary for the 4,000-row
 * gap_parts.json domain=芯片 catalog. 2026-12-27.
 *
 * Contract:
 *  - Calls ONLY existing bsp_i2c_* / bsp_spi_* / bsp_gpio_* / bsp_pwm_output
 *    HAL primitives declared in bsp_hal.h; no new HAL dependency.
 *  - Strictly whitelisted model prefixes backed by official datasheets (see
 *    T7_notes.md / T7_patch.json evidence). Unmatched models return 0 and are
 *    handled by the caller's blocked policy — never guess a register map.
 *  - init(bus, addr, pin) prepares the bus; read/write perform one real
 *    register/command transaction and return an integer scaled value, or
 *    negative -1 for unsupported family/model.
 *
 * Families covered (all register-capable):
 *   reg_eeprom_i2c, reg_spi_flash, reg_io_expand, reg_rtc, reg_sevenseg,
 *   reg_adc_i2c_spi, reg_dac_i2c_spi, reg_can_spi, reg_uart_bridge,
 *   reg_energy_meter, reg_stepper_stepdir, reg_dc_motor_gpio, reg_shift_register
 */

static int bsp_t7_has(const char *s, const char *tok)
{
    return (s != NULL && tok != NULL && tok[0] != '\0' && strstr(s, tok) != NULL);
}

static int bsp_t7_family(const char *family)
{
    if (!family) return 0;
    if (strstr(family, "reg_eeprom_i2c")) return 1;
    if (strstr(family, "reg_spi_flash")) return 2;
    if (strstr(family, "reg_io_expand")) return 3;
    if (strstr(family, "reg_rtc")) return 4;
    if (strstr(family, "reg_sevenseg")) return 5;
    if (strstr(family, "reg_adc_i2c_spi")) return 6;
    if (strstr(family, "reg_dac_i2c_spi")) return 7;
    if (strstr(family, "reg_can_spi")) return 8;
    if (strstr(family, "reg_uart_bridge")) return 9;
    if (strstr(family, "reg_energy_meter")) return 10;
    if (strstr(family, "reg_stepper_stepdir")) return 11;
    if (strstr(family, "reg_dc_motor_gpio")) return 12;
    if (strstr(family, "reg_shift_register")) return 13;
    return 0;
}

/* ---- Family 1: I2C EEPROM (AT24C/M24C/24Cxx) ----
 * 0x9F JEDEC-like not used; random read: write word address, read data.
 */
static int bsp_t7_eeprom_read(const char *bus, int addr, int reg)
{
    int a = addr ? addr : 0x50;
    unsigned char ptr[2];
    if (reg < 0) reg = 0;
    if (reg > 0xFFFF) return -1;
    ptr[0] = (unsigned char)((reg >> 8) & 0xFF);
    ptr[1] = (unsigned char)(reg & 0xFF);
    bsp_i2c_write_bytes(bus, a, 0x00, ptr, 2);
    return bsp_i2c_read_reg(bus, a, reg & 0xFF);
}
static void bsp_t7_eeprom_write(const char *bus, int addr, int reg, int value)
{
    int a = addr ? addr : 0x50;
    int page = (reg >= 0 && reg <= 0xFFFF) ? reg : 0;
    unsigned char buf[3];
    buf[0] = (unsigned char)((page >> 8) & 0xFF);
    buf[1] = (unsigned char)(page & 0xFF);
    buf[2] = (unsigned char)(value & 0xFF);
    /* 24C02 uses 1-byte address; >=24C16 uses 2-byte address */
    if (bsp_t7_has(g_comp_model, "24C02") || bsp_t7_has(g_comp_model, "24C01") ||
        bsp_t7_has(g_comp_model, "M24C02") || bsp_t7_has(g_comp_model, "AT24C02")) {
        unsigned char one[2];
        one[0] = (unsigned char)(page & 0xFF);
        one[1] = buf[2];
        bsp_i2c_write_bytes(bus, a, 0x00, one, 2);
    } else {
        bsp_i2c_write_bytes(bus, a, 0x00, buf, 3);
    }
}

/* ---- Family 2: SPI NOR Flash (W25Q/GD25Q/MX25L) ----
 * 0x9F JEDEC ID, 0x05 read status, 0x06 WREN, 0x20 sector erase, 0x02 page program.
 */
static int bsp_t7_nor_read(const char *bus, const char *model, const char *ch)
{
    (void)model;
    unsigned char b0, b1, b2;
    if (strstr(ch, "status")) {
        bsp_spi_transfer(bus, 0x05);
        return (int)bsp_spi_transfer(bus, 0x00);
    }
    bsp_spi_transfer(bus, 0x9F);
    b0 = bsp_spi_transfer(bus, 0x00);
    b1 = bsp_spi_transfer(bus, 0x00);
    b2 = bsp_spi_transfer(bus, 0x00);
    if (strstr(ch, "manufacturer")) return (int)b0;
    if (strstr(ch, "memory_type")) return (int)b1;
    return ((int)b0 << 16) | ((int)b1 << 8) | (int)b2;
}
static void bsp_t7_nor_write(const char *bus, const char *model, const char *ch, int value)
{
    (void)model;
    bsp_spi_transfer(bus, 0x06); /* WREN */
    if (strstr(ch, "erase")) {
        bsp_spi_transfer(bus, 0x20); /* 4KB sector erase */
        bsp_spi_transfer(bus, (unsigned char)((value >> 16) & 0xFF));
        bsp_spi_transfer(bus, (unsigned char)((value >> 8) & 0xFF));
        bsp_spi_transfer(bus, (unsigned char)(value & 0xFF));
    } else if (strstr(ch, "byte")) {
        bsp_spi_transfer(bus, 0x02); /* page program */
        bsp_spi_transfer(bus, 0x00); bsp_spi_transfer(bus, 0x00);
        bsp_spi_transfer(bus, 0x00);
        bsp_spi_transfer(bus, (unsigned char)(value & 0xFF));
    }
}

/* ---- Family 3: I2C I/O expander (PCA9555/PCA9535/TCA9535/MCP23017) ----
 * PCA95xx: 0x00 input0, 0x01 input1, 0x02/0x03 output, 0x04/0x05 polarity,
 * 0x06/0x07 direction (1=input). MCP23017: 0x12/0x13 GPIO, 0x00/0x01 IODIR.
 */
static int bsp_t7_io_read(const char *bus, int addr, const char *model, const char *ch)
{
    int a = addr ? addr : 0x20;
    if (bsp_t7_has(model, "MCP23017") || bsp_t7_has(model, "MCP23S17")) {
        return bsp_i2c_read_reg(bus, a, strstr(ch, "b") ? 0x13 : 0x12);
    }
    return bsp_i2c_read_reg(bus, a, strstr(ch, "b") ? 0x01 : 0x00);
}
static void bsp_t7_io_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    int a = addr ? addr : 0x20;
    int mcp = bsp_t7_has(model, "MCP23017") || bsp_t7_has(model, "MCP23S17");
    if (strstr(ch, "direction")) {
        int reg = mcp ? (strstr(ch, "b") ? 0x01 : 0x00) : (strstr(ch, "b") ? 0x07 : 0x06);
        bsp_i2c_write_reg(bus, a, reg, value & 0xFF);
    } else if (strstr(ch, "polarity") && !mcp) {
        bsp_i2c_write_reg(bus, a, strstr(ch, "b") ? 0x05 : 0x04, value & 0xFF);
    } else {
        int reg = mcp ? (strstr(ch, "b") ? 0x13 : 0x12) : (strstr(ch, "b") ? 0x03 : 0x02);
        bsp_i2c_write_reg(bus, a, reg, value & 0xFF);
    }
}

/* ---- Family 4: RTC (DS1302 3-wire, DS3231/PCF8563 I2C BCD) ----
 * DS1302 is a custom 3-wire protocol, NOT standard SPI: command 0x81 read sec,
 * 0x80 write sec; the HAL has no 3-wire primitive so init logs and read returns -1
 * (blocked from fake SPI), while DS3231/PCF8563 read real BCD registers.
 */
static int bsp_t7_rtc_read(const char *bus, int addr, const char *model, const char *ch)
{
    int a = addr ? addr : 0x68;
    if (bsp_t7_has(model, "DS1302")) return -1; /* 3-wire, no HAL primitive */
    if (bsp_t7_has(model, "PCF8563") || bsp_t7_has(model, "BM8563") || bsp_t7_has(model, "PCF8523")) {
        a = addr ? addr : 0x51;
        if (strstr(ch, "year")) return bsp_i2c_read_reg(bus, a, 0x08) & 0xFF;
        if (strstr(ch, "month")) return bsp_i2c_read_reg(bus, a, 0x07) & 0x1F;
        if (strstr(ch, "day")) return bsp_i2c_read_reg(bus, a, 0x05) & 0x3F;
        if (strstr(ch, "hour")) return bsp_i2c_read_reg(bus, a, 0x04) & 0x3F;
        if (strstr(ch, "min")) return bsp_i2c_read_reg(bus, a, 0x03) & 0x7F;
        return bsp_i2c_read_reg(bus, a, 0x02) & 0x7F;
    }
    if (strstr(ch, "year")) return bsp_i2c_read_reg(bus, a, 0x06) & 0xFF;
    if (strstr(ch, "month")) return bsp_i2c_read_reg(bus, a, 0x05) & 0x1F;
    if (strstr(ch, "day")) return bsp_i2c_read_reg(bus, a, 0x04) & 0x3F;
    if (strstr(ch, "hour")) return bsp_i2c_read_reg(bus, a, 0x02) & 0x3F;
    if (strstr(ch, "min")) return bsp_i2c_read_reg(bus, a, 0x01) & 0x7F;
    return bsp_i2c_read_reg(bus, a, 0x00) & 0x7F;
}
static void bsp_t7_rtc_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    int a = addr ? addr : 0x68;
    int reg;
    if (bsp_t7_has(model, "DS1302")) return; /* never fake with I2C */
    if (bsp_t7_has(model, "PCF8563") || bsp_t7_has(model, "BM8563") || bsp_t7_has(model, "PCF8523")) {
        a = addr ? addr : 0x51;
        reg = strstr(ch, "year") ? 0x08 : strstr(ch, "month") ? 0x07 :
              strstr(ch, "day") ? 0x05 : strstr(ch, "hour") ? 0x04 :
              strstr(ch, "min") ? 0x03 : 0x02;
    } else {
        reg = strstr(ch, "year") ? 0x06 : strstr(ch, "month") ? 0x05 :
              strstr(ch, "day") ? 0x04 : strstr(ch, "hour") ? 0x02 :
              strstr(ch, "min") ? 0x01 : 0x00;
    }
    bsp_i2c_write_reg(bus, a, reg, value & 0x7F);
}

/* ---- Family 5: 7-segment / LED matrix drivers ----
 * MAX7219 SPI: 0x09 decode, 0x0A intensity, 0x0C shutdown, 0x01..0x08 digits.
 * TM1637 two-wire (CLK/DIO) and HT16K33 I2C need dedicated timing; only
 * MAX7219-compatible SPI register writes are emitted here, others are blocked.
 */
static void bsp_t7_sevenseg_write(const char *bus, const char *model, const char *ch, int value)
{
    if (!bsp_t7_has(model, "MAX7219") && !bsp_t7_has(model, "MAX7221")) return;
    if (strstr(ch, "brightness")) {
        bsp_spi_transfer(bus, 0x0A);
        bsp_spi_transfer(bus, (unsigned char)(value & 0x0F));
    } else if (strstr(ch, "clear")) {
        int d;
        for (d = 1; d <= 8; ++d) {
            bsp_spi_transfer(bus, (unsigned char)d);
            bsp_spi_transfer(bus, 0x00);
        }
    } else {
        int d;
        bsp_spi_transfer(bus, 0x09); bsp_spi_transfer(bus, 0xFF);
        bsp_spi_transfer(bus, 0x0C); bsp_spi_transfer(bus, 0x01);
        for (d = 1; d <= 8; ++d) {
            unsigned int div = 1u;
            int k;
            for (k = 1; k < d; ++k) div *= 10u;
            bsp_spi_transfer(bus, (unsigned char)d);
            bsp_spi_transfer(bus, (unsigned char)((value / (int)div) % 10));
        }
    }
}

/* ---- Family 6: I2C/SPI ADC ----
 * ADS1115 (I2C 0x48): 0x01 config (0xC383 single-shot MUX0 ±4.096V 128SPS),
 *   0x00 conversion result (16-bit BE), channel 0..3 via MUX bits 14:12.
 * MCP3421 (I2C 0x68): 0x08/0x18/0x38 conversion config + 3-byte EB data.
 * CS1237 / ADS1231 / HX711: 2/3-wire custom timing, handled by existing
 *   bsp_force_* helpers in bsp_platform.c, not by generic I2C/SPI here.
 */
static int bsp_t7_adc_read(const char *bus, int addr, const char *model, const char *ch)
{
    int a = addr ? addr : 0x48;
    if (bsp_t7_has(model, "ADS1115")) {
        int mux = strstr(ch, "ch1") ? 1 : strstr(ch, "ch2") ? 2 : strstr(ch, "ch3") ? 3 : 0;
        unsigned char cfg[2];
        unsigned char hi, lo;
        cfg[0] = (unsigned char)(0xC0 | (mux << 4));
        cfg[1] = 0x83;
        bsp_i2c_write_bytes(bus, a, 0x01, cfg, 2);
        hi = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x00) & 0xFF);
        lo = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x01) & 0xFF);
        return (int)((short)(((unsigned int)hi << 8) | lo));
    }
    if (bsp_t7_has(model, "MCP3421")) {
        unsigned char b0, b1, b2;
        bsp_i2c_write_reg(bus, a, 0x00, 0x18); /* 12-bit one-shot */
        b0 = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x00) & 0xFF);
        b1 = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x01) & 0xFF);
        b2 = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x02) & 0xFF);
        return (int)((short)(((unsigned int)b0 << 8) | b1)) | ((b2 & 0x03) << 16);
    }
    /* ADS1110 16-bit I2C conversion register at 0x00/0x01 */
    if (bsp_t7_has(model, "ADS1110")) {
        unsigned char hi = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x00) & 0xFF);
        unsigned char lo = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x01) & 0xFF);
        return (int)((short)(((unsigned int)hi << 8) | lo));
    }
    return -1; /* CS1237/ADS1231/HX711 require dedicated 2/3-wire timing */
}
static void bsp_t7_adc_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    int a = addr ? addr : 0x48;
    if (bsp_t7_has(model, "ADS1115")) {
        unsigned char cfg[2];
        cfg[0] = (unsigned char)(0xC0 | ((value & 0x07) << 4));
        cfg[1] = 0x83;
        bsp_i2c_write_bytes(bus, a, 0x01, cfg, 2);
    } else {
        bsp_i2c_write_reg(bus, a, strstr(ch, "config") ? 0x01 : 0x00, value & 0xFF);
    }
}

/* ---- Family 7: I2C/SPI DAC ----
 * MCP4725 (I2C 0x60): 0x40 write DAC (12-bit in 0x0FFF), 0x60 write DAC+EEPROM.
 * DAC7311 (SPI): 16-bit frame [0001 | DB11..DB0 | 00] (write DAC register).
 */
static void bsp_t7_dac_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    if (bsp_t7_has(model, "MCP4725")) {
        int a = addr ? addr : 0x60;
        unsigned char d[2];
        int v = value & 0x0FFF;
        d[0] = (unsigned char)((v >> 4) & 0xFF);
        d[1] = (unsigned char)((v & 0x0F) << 4);
        bsp_i2c_write_bytes(bus, a, strstr(ch, "eeprom") ? 0x60 : 0x40, d, 2);
    } else if (bsp_t7_has(model, "DAC7311") || bsp_t7_has(model, "DAC7512")) {
        unsigned int frame = (0x1u << 12) | ((unsigned int)value & 0x0FFFu);
        bsp_spi_transfer(bus, (unsigned char)((frame >> 8) & 0xFF));
        bsp_spi_transfer(bus, (unsigned char)(frame & 0xFF));
    }
}

/* ---- Family 8: SPI CAN controller (MCP2515 / MCP2518FD) ----
 * MCP2515 SPI commands: 0x03 read, 0x02 write, 0x05 bit modify, 0x0A reset.
 * 0x0F CANSTAT (0x80..0xE0), 0x0E CANCTRL, 0x2A..0x2D CNF1/2/3/CTRL.
 */
static int bsp_t7_can_read(const char *bus, const char *model, const char *ch)
{
    if (!bsp_t7_has(model, "MCP2515")) return -1;
    if (strstr(ch, "id")) return bsp_spi_transfer(bus, 0x03), bsp_spi_transfer(bus, 0x00);
    bsp_spi_transfer(bus, 0x03);
    bsp_spi_transfer(bus, strstr(ch, "ctrl") ? 0x0E : 0x0F);
    return (int)bsp_spi_transfer(bus, 0x00);
}
static void bsp_t7_can_write(const char *bus, const char *model, const char *ch, int value)
{
    if (!bsp_t7_has(model, "MCP2515")) return;
    if (strstr(ch, "reset")) { bsp_spi_transfer(bus, 0x0A); return; }
    bsp_spi_transfer(bus, 0x02);
    bsp_spi_transfer(bus, strstr(ch, "ctrl") ? 0x0E : 0x2A);
    bsp_spi_transfer(bus, (unsigned char)(value & 0xFF));
}

/* ---- Family 9: SPI/I2C UART bridge (SC16IS750/752) ----
 * I2C 0x4D (SC16IS750 A0=0): 0x00 RHR/THR, 0x02 IIR/FCR, 0x03 LCR,
 * 0x00/0x01 DLL/DLM when LCR bit7=1.
 */
static int bsp_t7_uart_bridge_read(const char *bus, int addr, const char *model, const char *ch)
{
    int a = addr ? addr : 0x4D;
    if (!bsp_t7_has(model, "SC16IS7")) return -1;
    return bsp_i2c_read_reg(bus, a, strstr(ch, "lcr") ? 0x03 : 0x00);
}
static void bsp_t7_uart_bridge_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    int a = addr ? addr : 0x4D;
    if (!bsp_t7_has(model, "SC16IS7")) return;
    if (strstr(ch, "lcr")) bsp_i2c_write_reg(bus, a, 0x03, value & 0xFF);
    else bsp_i2c_write_reg(bus, a, 0x00, value & 0xFF);
}

/* ---- Family 10: Energy metering (existing bsp_gap_energy dispatcher) ---- */
static int bsp_t7_energy_read(const char *bus, const char *model, const char *ch)
{
    /* Delegate to the already-verified bsp_gap_energy register dispatcher;
     * returns 0 for unknown models so unsupported parts stay blocked. */
    (void)bus;
    return bsp_gap_energy(model, ch);
}

/* ---- Families 11/12: STEP/DIR & DC motor (existing PWM/GPIO boundary) ---- */
static void bsp_t7_motor_write(const char *pin, const char *ch, int value)
{
    if (strstr(ch, "step")) {
        bsp_pwm_output("TIM4", "CH1", pin, 200, 50);
        bsp_delay_ms((unsigned)(value > 0 ? value : 1));
        bsp_pwm_output("TIM4", "CH1", pin, 200, 0);
    } else {
        bsp_gpio_write(pin, value ? 1 : 0);
    }
}

/* ---- Family 13: 74HC595 / 74HC165 shift register (bit-banged timing) ---- */
static int bsp_t7_shift_read(const char *pin, int value)
{
    int i, out = 0;
    bsp_gpio_write(pin, 1); /* SH/LD high = parallel load */
    for (i = 0; i < 8; ++i) {
        out = (out << 1) | (bsp_gpio_read(pin) ? 1 : 0);
        bsp_gpio_write(pin, 0); /* CP low */
        bsp_gpio_write(pin, 1); /* CP high */
    }
    (void)value;
    return out;
}
static void bsp_t7_shift_write(const char *pin, int value)
{
    int i;
    for (i = 7; i >= 0; --i) {
        bsp_gpio_write(pin, (value >> i) & 1); /* DS */
        bsp_gpio_write(pin, 1);                /* SHCP rising */
        bsp_gpio_write(pin, 0);
    }
    bsp_gpio_write(pin, 1);                    /* STCP latch */
    bsp_gpio_write(pin, 0);
}

int bsp_t7_active_chip_init(const char *family, const char *model, const char *bus, int addr, const char *pin)
{
    int fam = bsp_t7_family(family);
    (void)model; (void)addr; (void)pin;
    switch (fam) {
    case 1:  /* I2C EEPROM */
    case 3:  /* I2C I/O expander */
    case 4:  /* I2C RTC (DS1302 returns -1 on read/write, never SPI-faked) */
    case 6:  /* I2C/SPI ADC */
    case 7:  /* I2C/SPI DAC */
    case 9:  /* I2C UART bridge */
        bsp_i2c_init(bus, 100000, "", ""); return 0;
    case 2:  /* SPI NOR */
    case 5:  /* SPI 7-seg */
    case 8:  /* SPI CAN */
        bsp_spi_init(bus, "PA5", "PA7", "PA6", pin); return 0;
    case 10: /* energy meter */
        return 0; /* delegate to existing bsp_gap_energy after its own init */
    case 11: /* stepper */
    case 12: /* DC motor */
        bsp_gpio_init(pin, BSP_GPIO_OUT_PP); bsp_gpio_write(pin, 0); return 0;
    case 13: /* shift register */
        bsp_gpio_init(pin, BSP_GPIO_OUT_PP); return 0;
    default:
        return -1;
    }
}

int bsp_t7_active_chip_read(const char *family, const char *model, const char *bus,
                             int addr, const char *pin, int reg, const char *ch)
{
    int fam = bsp_t7_family(family);
    const char *md = model ? model : "";
    const char *channel = ch ? ch : "value";
    switch (fam) {
    case 1:  return bsp_t7_eeprom_read(bus, addr, reg);
    case 2:  return bsp_t7_nor_read(bus, md, channel);
    case 3:  return bsp_t7_io_read(bus, addr, md, channel);
    case 4:  return bsp_t7_rtc_read(bus, addr, md, channel);
    case 6:  return bsp_t7_adc_read(bus, addr, md, channel);
    case 8:  return bsp_t7_can_read(bus, md, channel);
    case 9:  return bsp_t7_uart_bridge_read(bus, addr, md, channel);
    case 10: return bsp_t7_energy_read(bus, md, channel);
    case 13: return bsp_t7_shift_read(pin, reg);
    default: return -1; /* write-only / unsupported read */
    }
}

int bsp_t7_active_chip_write(const char *family, const char *model, const char *bus,
                              int addr, const char *pin, int value, const char *ch)
{
    int fam = bsp_t7_family(family);
    const char *md = model ? model : "";
    const char *channel = ch ? ch : "value";
    switch (fam) {
    case 1:  bsp_t7_eeprom_write(bus, addr, value, value); return 0;
    case 2:  bsp_t7_nor_write(bus, md, channel, value); return 0;
    case 3:  bsp_t7_io_write(bus, addr, md, channel, value); return 0;
    case 4:  bsp_t7_rtc_write(bus, addr, md, channel, value); return 0;
    case 5:  bsp_t7_sevenseg_write(bus, md, channel, value); return 0;
    case 6:  bsp_t7_adc_write(bus, addr, md, channel, value); return 0;
    case 7:  bsp_t7_dac_write(bus, addr, md, channel, value); return 0;
    case 8:  bsp_t7_can_write(bus, md, channel, value); return 0;
    case 9:  bsp_t7_uart_bridge_write(bus, addr, md, channel, value); return 0;
    case 11:
    case 12: bsp_t7_motor_write(pin, channel, value); return 0;
    case 13: bsp_t7_shift_write(pin, value); return 0;
    default: return -1;
    }
}
