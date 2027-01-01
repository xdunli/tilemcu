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
__WEAK uint8_t bsp_hw_spi_transfer(const char *instance, uint8_t value)
{
    (void)instance; (void)value; return 0;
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
    struct bsp_vpin *p = bsp_vpin(pin, 1);
    int hw = bsp_hw_gpio_read(pin);
    if (hw) return 1;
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
    (void)instance; (void)baud; (void)tx; (void)rx;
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

int bsp_at_mqtt_publish(const char *instance, const char *topic, const char *payload, int qos, int timeout_ms)
{
    char cmd[160];
    size_t p = 0;
    const char *parts[4]; int i;
    parts[0] = "AT+MQTTPUB="; parts[1] = topic ? topic : ""; parts[2] = ","; parts[3] = payload ? payload : "";
    for (i = 0; i < 4; ++i) {
        const char *s = parts[i];
        while (*s && p + 3 < sizeof(cmd)) cmd[p++] = *s++;
    }
    cmd[p++] = '\r'; cmd[p++] = '\n'; cmd[p] = '\0';
    (void)qos;
    return bsp_at_command(instance, cmd, "OK", timeout_ms, NULL, 0);
}

/* ===== I2C / SPI / ADC / PWM / system config ===== */
void bsp_i2c_init(const char *instance, int speed, const char *scl, const char *sda)
{
    (void)instance; (void)speed; (void)scl; (void)sda;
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
    int i;
    if (!data || len <= 0) return;
    bsp_hw_i2c_write_reg(instance, addr, control, data[0]);
    for (i = 1; i < len; ++i) bsp_hw_i2c_write_reg(instance, addr, control, data[i]);
}
int bsp_i2c_read_reg(const char *instance, int addr, int reg)
{
    return bsp_hw_i2c_read_reg(instance, addr, reg);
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
static const char *g_comp_pin = "PA0";
static const char *g_comp_bus = "GPIO";
static const char *g_comp_model = "";
static int g_comp_addr;
static int g_comp_power_on = 1;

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

void bsp_component_select(int slot)
{
    (void)slot;
}
void bsp_component_init(int driver_id, const char *pin, const char *bus, const char *address)
{
    if (pin && pin[0]) g_comp_pin = pin;
    if (bus && bus[0]) g_comp_bus = bus;
    g_comp_addr = bsp_parse_addr(address);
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
void bsp_component_init_model(int driver_id, const char *model, const char *pin, const char *bus, const char *address)
{
    if (model) g_comp_model = model;
    bsp_component_init(driver_id, pin, bus, address);
}
int bsp_component_read_model(int driver_id, const char *model, const char *channel)
{
    (void)driver_id; (void)model; (void)channel;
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