//go:build !js || codegen_worker

package app

import "strings"

// bspRemoveTopFunctions removes named top-level function definitions from a
// BSP source file. It is used by ESP-IDF / ESP8266 Arduino exports, where the
// platform runtime owns a small subset of the HAL entry points (platform_init,
// delay, GPIO/UART for Arduino) while the pruned component dispatcher and all
// register-level sensor drivers are reused from the shared CMSIS BSP template.
func bspRemoveTopFunctions(src string, names map[string]bool) string {
	if src == "" || len(names) == 0 {
		return src
	}
	funcs := parseBSPTopFunctions(src)
	if len(funcs) == 0 {
		return src
	}
	for i := len(funcs) - 1; i >= 0; i-- {
		f := funcs[i]
		if !names[f.name] {
			continue
		}
		src = src[:f.start] + src[f.end:]
	}
	return src
}

func espBSPPrunedSource(p *Project, strip map[string]bool, defineSystemCore bool) string {
	src := bspCMSISSource
	if src == "" {
		return ""
	}
	src = strings.Replace(src, `#include "bsp_vendor.h"`, `#include "bsp_hal.h"`, 1)
	if p != nil {
		src = pruneBSPForProject(src, p)
	}
	src = bspRemoveTopFunctions(src, strip)
	src = pruneBSPUnreachableStaticFunctions(src)
	src = removeBSPOrphanStaticPrototypes(src)
	if defineSystemCore && !strings.Contains(src, "uint32_t SystemCoreClock =") {
		anchor := "#include <stdlib.h>\n"
		decl := "\n/* Runtime-owned system clock symbol for non-CMSIS platform ports. */\nuint32_t SystemCoreClock = 80000000U;\n"
		if idx := strings.Index(src, anchor); idx >= 0 {
			pos := idx + len(anchor)
			src = src[:pos] + decl + src[pos:]
		} else {
			src = decl + src
		}
	}
	return src
}

// esp8266ArduinoComponentBSP returns the pruned CMSIS BSP body for the ESP8266
// Arduino sketch. The Arduino runtime supplies platform_init/delay/millis,
// GPIO/UART and SPI-bus setup; keeping the remaining component dispatcher and
// drivers makes sensor/OLED blocks link and run instead of leaving undefined
// bsp_component_* symbols in the sketch.
func esp8266ArduinoComponentBSP(p *Project) string {
	return espBSPPrunedSource(p, map[string]bool{
		"bsp_platform_init": true,
		"bsp_delay_ms":      true,
		"bsp_millis":        true,
		"bsp_gpio_init":     true,
		"bsp_gpio_write":    true,
		"bsp_gpio_read":     true,
		"bsp_gpio_toggle":   true,
		"bsp_uart_init":     true,
		"bsp_uart_send":     true,
		"bsp_uart_recv":     true,
		"bsp_spi_init":      true,
	}, true)
}

// espIDFComponentBSP returns the pruned CMSIS BSP body for ESP-IDF projects.
// esp_idf_port.c owns platform_init/delay and the networking/LVGL layer, while
// bsp_millis is provided by esp_idf_bsp_hooks.c using esp_timer.
func espIDFComponentBSP(p *Project) string {
	return espBSPPrunedSource(p, map[string]bool{
		"bsp_platform_init": true,
		"bsp_delay_ms":      true,
		"bsp_millis":        true,
		"bsp_spi_init":      true,
	}, true)
}

// espIDFBSPSupportSource implements the weak bsp_hw_* hooks from the CMSIS BSP
// using ESP-IDF drivers so GPIO/UART/I2C/ADC blocks and component drivers have
// real hardware access in ESP-IDF exports.
const espIDFBSPSupportSource = `/* TileMCU ESP-IDF BSP hardware hooks */
#include "bsp_hal.h"
#include "driver/gpio.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "esp_timer.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#if __has_include("driver/uart.h")
#include "driver/uart.h"
#define TILE_IDF_HAVE_UART 1
#else
#define TILE_IDF_HAVE_UART 0
#endif
#if __has_include("driver/i2c.h")
#include "driver/i2c.h"
#define TILE_IDF_HAVE_I2C 1
#else
#define TILE_IDF_HAVE_I2C 0
#endif
#if (defined(CONFIG_IDF_TARGET_ESP32) || defined(CONFIG_IDF_TARGET_ESP32S2) || \
     defined(CONFIG_IDF_TARGET_ESP32S3) || defined(CONFIG_IDF_TARGET_ESP32C3) || \
     defined(CONFIG_IDF_TARGET_ESP32C2)) && __has_include("driver/adc.h")
#include "driver/adc.h"
#define TILE_IDF_HAVE_ADC 1
#else
#define TILE_IDF_HAVE_ADC 0
#endif
#if __has_include("driver/ledc.h")
#include "driver/ledc.h"
#define TILE_IDF_HAVE_LEDC 1
#else
#define TILE_IDF_HAVE_LEDC 0
#endif

static int tile_idf_pin_num(const char *pin)
{
    if (!pin) return -1;
    while (*pin && !((*pin >= '0' && *pin <= '9'))) pin++;
    if (!*pin) return -1;
    return atoi(pin);
}

/* Forward declaration: bsp_hw_i2c_read_reg() delegates to this hook. */
int bsp_hw_i2c_read_reg_bytes(const char *instance, int addr, int reg, uint8_t *buf, int len);

static int tile_idf_uart_num(const char *instance)
{
    if (!instance || !instance[0]) return 0;
    const char *p = instance;
    while (*p && !((*p >= '0' && *p <= '9'))) p++;
    if (*p) return atoi(p);
    return 0;
}

unsigned bsp_millis(void)
{
    return (unsigned)(esp_timer_get_time() / 1000ULL);
}

void bsp_hw_gpio_init(const char *pin, const char *mode)
{
    int p = tile_idf_pin_num(pin);
    if (p < 0 || p >= GPIO_NUM_MAX) return;
    gpio_config_t cfg;
    memset(&cfg, 0, sizeof(cfg));
    cfg.pin_bit_mask = 1ULL << p;
    cfg.intr_type = GPIO_INTR_DISABLE;
    if (mode && strstr(mode, "OUT_OD")) {
        cfg.mode = GPIO_MODE_OUTPUT_OD;
    } else if (mode && strstr(mode, "OUT")) {
        cfg.mode = GPIO_MODE_OUTPUT;
    } else if (mode && strstr(mode, "IN_PULLUP")) {
        cfg.mode = GPIO_MODE_INPUT;
        cfg.pull_up_en = GPIO_PULLUP_ENABLE;
    } else if (mode && strstr(mode, "IN_PULLDOWN")) {
        cfg.mode = GPIO_MODE_INPUT;
        cfg.pull_down_en = GPIO_PULLDOWN_ENABLE;
    } else {
        cfg.mode = GPIO_MODE_INPUT;
    }
    gpio_config(&cfg);
}

int bsp_hw_gpio_present(const char *pin)
{
    int p = tile_idf_pin_num(pin);
    return (p >= 0 && p < GPIO_NUM_MAX) ? 1 : 0;
}

void bsp_hw_gpio_write(const char *pin, int level)
{
    int p = tile_idf_pin_num(pin);
    if (p < 0 || p >= GPIO_NUM_MAX) return;
    gpio_set_level((gpio_num_t)p, level ? 1 : 0);
}

int bsp_hw_gpio_read(const char *pin)
{
    int p = tile_idf_pin_num(pin);
    if (p < 0 || p >= GPIO_NUM_MAX) return 0;
    return gpio_get_level((gpio_num_t)p) ? 1 : 0;
}

void bsp_hw_uart_init(const char *instance, int baud, const char *tx, const char *rx)
{
#if TILE_IDF_HAVE_UART
    int port = tile_idf_uart_num(instance);
    if (port < 0 || port >= UART_NUM_MAX) return;
    if (port == 0) return; /* console UART is owned by ESP-IDF/stdio */
    uart_config_t cfg;
    memset(&cfg, 0, sizeof(cfg));
    cfg.baud_rate = baud > 0 ? baud : 115200;
    cfg.data_bits = UART_DATA_8_BITS;
    cfg.parity = UART_PARITY_DISABLE;
    cfg.stop_bits = UART_STOP_BITS_1;
    cfg.flow_ctrl = UART_HW_FLOWCTRL_DISABLE;
    cfg.source_clk = UART_SCLK_DEFAULT;
    (void)uart_driver_install((uart_port_t)port, 512, 0, 0, NULL, 0);
    (void)uart_param_config((uart_port_t)port, &cfg);
    int txp = tile_idf_pin_num(tx);
    int rxp = tile_idf_pin_num(rx);
    if (txp >= 0 || rxp >= 0) {
        (void)uart_set_pin((uart_port_t)port,
                           txp >= 0 ? txp : UART_PIN_NO_CHANGE,
                           rxp >= 0 ? rxp : UART_PIN_NO_CHANGE,
                           UART_PIN_NO_CHANGE, UART_PIN_NO_CHANGE);
    }
#else
    (void)instance; (void)baud; (void)tx; (void)rx;
#endif
}

void bsp_hw_uart_write(const char *instance, const uint8_t *data, int len)
{
    if (!data || len <= 0) return;
#if TILE_IDF_HAVE_UART
    int port = tile_idf_uart_num(instance);
    if (port == 0) {
        (void)fwrite(data, 1, (size_t)len, stdout);
        fflush(stdout);
        return;
    }
    if (port < 0 || port >= UART_NUM_MAX) return;
    (void)uart_write_bytes((uart_port_t)port, (const char *)data, len);
#else
    (void)instance;
    (void)fwrite(data, 1, (size_t)len, stdout);
    fflush(stdout);
#endif
}

int bsp_hw_uart_read(const char *instance, uint8_t *buf, int max_len)
{
    if (!buf || max_len <= 0) return 0;
#if TILE_IDF_HAVE_UART
    int port = tile_idf_uart_num(instance);
    if (port <= 0 || port >= UART_NUM_MAX) return 0;
    int n = (int)uart_read_bytes((uart_port_t)port, buf, (uint32_t)max_len, 0);
    return n > 0 ? n : 0;
#else
    (void)instance; (void)buf; (void)max_len;
    return 0;
#endif
}

void bsp_hw_i2c_init(const char *instance, int speed, const char *scl, const char *sda)
{
#if TILE_IDF_HAVE_I2C
    (void)instance;
    static int tile_idf_i2c_installed = 0;
    int sclp = tile_idf_pin_num(scl);
    int sdap = tile_idf_pin_num(sda);
    if (sclp < 0) sclp = 22;
    if (sdap < 0) sdap = 21;
    i2c_config_t cfg;
    memset(&cfg, 0, sizeof(cfg));
    cfg.mode = I2C_MODE_MASTER;
    cfg.sda_io_num = (gpio_num_t)sdap;
    cfg.scl_io_num = (gpio_num_t)sclp;
    cfg.sda_pullup_en = GPIO_PULLUP_ENABLE;
    cfg.scl_pullup_en = GPIO_PULLUP_ENABLE;
    cfg.master.clk_speed = speed > 0 ? speed : 100000;
    (void)i2c_param_config(I2C_NUM_0, &cfg);
    if (!tile_idf_i2c_installed && i2c_driver_install(I2C_NUM_0, I2C_MODE_MASTER, 0, 0, 0) == ESP_OK) {
        tile_idf_i2c_installed = 1;
    }
#else
    (void)instance; (void)speed; (void)scl; (void)sda;
#endif
}

void bsp_hw_i2c_write_reg(const char *instance, int addr, int reg, int value)
{
    (void)instance;
#if TILE_IDF_HAVE_I2C
    uint8_t buf[2];
    buf[0] = (uint8_t)(reg & 0xFF);
    buf[1] = (uint8_t)(value & 0xFF);
    (void)i2c_master_write_to_device(I2C_NUM_0, (uint8_t)addr, buf, 2, pdMS_TO_TICKS(100));
#else
    (void)addr; (void)reg; (void)value;
#endif
}

int bsp_hw_i2c_read_reg(const char *instance, int addr, int reg)
{
    uint8_t v = 0;
    if (bsp_hw_i2c_read_reg_bytes(instance, addr, reg, &v, 1) != 1) return 0;
    return (int)v;
}

void bsp_hw_i2c_write_raw(const char *instance, int addr, const uint8_t *data, int len)
{
    (void)instance;
#if TILE_IDF_HAVE_I2C
    if (!data || len <= 0) return;
    (void)i2c_master_write_to_device(I2C_NUM_0, (uint8_t)addr, data, (size_t)len, pdMS_TO_TICKS(100));
#else
    (void)addr; (void)data; (void)len;
#endif
}

int bsp_hw_i2c_read_bytes(const char *instance, int addr, uint8_t *buf, int len)
{
    (void)instance;
#if TILE_IDF_HAVE_I2C
    if (!buf || len <= 0) return 0;
    esp_err_t err = i2c_master_read_from_device(I2C_NUM_0, (uint8_t)addr, buf, (size_t)len, pdMS_TO_TICKS(100));
    return err == ESP_OK ? len : 0;
#else
    (void)addr; (void)buf; (void)len;
    return 0;
#endif
}

int bsp_hw_i2c_read_reg_bytes(const char *instance, int addr, int reg, uint8_t *buf, int len)
{
    (void)instance;
#if TILE_IDF_HAVE_I2C
    if (!buf || len <= 0) return 0;
    uint8_t r = (uint8_t)(reg & 0xFF);
    esp_err_t err = i2c_master_write_read_device(I2C_NUM_0, (uint8_t)addr, &r, 1, buf, (size_t)len, pdMS_TO_TICKS(100));
    return err == ESP_OK ? len : 0;
#else
    (void)addr; (void)reg; (void)buf; (void)len;
    return 0;
#endif
}

void bsp_hw_i2c_write_bytes(const char *instance, int addr, int control, const uint8_t *data, int len)
{
#if TILE_IDF_HAVE_I2C
    if (!data || len <= 0) return;
    uint8_t *tmp = (uint8_t *)malloc((size_t)len + 1);
    if (!tmp) return;
    tmp[0] = (uint8_t)(control & 0xFF);
    memcpy(tmp + 1, data, (size_t)len);
    bsp_hw_i2c_write_raw(instance, addr, tmp, len + 1);
    free(tmp);
#else
    (void)instance; (void)addr; (void)control; (void)data; (void)len;
#endif
}

static int g_tile_idf_pwm_pin[4] = {-1, -1, -1, -1};

static int tile_idf_pwm_channel(const char *channel)
{
    const char *p = channel;
    if (p) {
        while (*p) {
            if (*p >= '1' && *p <= '4') return (int)(*p - '0');
            p++;
        }
    }
    return 1;
}

static void tile_idf_pwm_apply(int ch, int pin, int hz, int duty)
{
#if TILE_IDF_HAVE_LEDC
    if (ch < 1 || ch > 4) ch = 1;
    if (pin < 0 || pin >= GPIO_NUM_MAX) return;
    if (duty < 0) duty = 0;
    if (duty > 100) duty = 100;
    if (hz <= 0) hz = 50;
    ledc_timer_config_t tc;
    memset(&tc, 0, sizeof(tc));
    tc.speed_mode = LEDC_LOW_SPEED_MODE;
    tc.duty_resolution = LEDC_TIMER_10_BIT;
    tc.timer_num = LEDC_TIMER_0;
    tc.freq_hz = (uint32_t)hz;
    tc.clk_cfg = LEDC_AUTO_CLK;
    (void)ledc_timer_config(&tc);
    ledc_channel_config_t cc;
    memset(&cc, 0, sizeof(cc));
    cc.gpio_num = pin;
    cc.speed_mode = LEDC_LOW_SPEED_MODE;
    cc.channel = (ledc_channel_t)(ch - 1);
    cc.intr_type = LEDC_INTR_DISABLE;
    cc.timer_sel = LEDC_TIMER_0;
    cc.duty = (uint32_t)((duty * 1023) / 100);
    cc.hpoint = 0;
    (void)ledc_channel_config(&cc);
    if (duty <= 0 || hz <= 0) {
        (void)ledc_set_duty(LEDC_LOW_SPEED_MODE, (ledc_channel_t)(ch - 1), 0);
        (void)ledc_update_duty(LEDC_LOW_SPEED_MODE, (ledc_channel_t)(ch - 1));
    }
#else
    (void)ch; (void)pin; (void)hz; (void)duty;
#endif
}

void bsp_hw_pwm_output_pin(const char *timer, const char *channel, const char *pin, int hz, int duty)
{
    (void)timer;
    int ch = tile_idf_pwm_channel(channel);
    if (ch < 1 || ch > 4) ch = 1;
    int p = tile_idf_pin_num(pin);
    if (p >= 0) g_tile_idf_pwm_pin[ch - 1] = p;
    tile_idf_pwm_apply(ch, p, hz, duty);
}

void bsp_hw_pwm_output(const char *timer, const char *channel, int hz, int duty)
{
    (void)timer;
    int ch = tile_idf_pwm_channel(channel);
    if (ch < 1 || ch > 4) ch = 1;
    tile_idf_pwm_apply(ch, g_tile_idf_pwm_pin[ch - 1], hz, duty);
}

static int tile_idf_spi_sck = -1;
static int tile_idf_spi_mosi = -1;
static int tile_idf_spi_miso = -1;

void bsp_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs)
{
    (void)instance;
    tile_idf_spi_sck = tile_idf_pin_num(sck);
    tile_idf_spi_mosi = tile_idf_pin_num(mosi);
    tile_idf_spi_miso = tile_idf_pin_num(miso);
    if (tile_idf_spi_sck < 0) tile_idf_spi_sck = 18;
    if (tile_idf_spi_mosi < 0) tile_idf_spi_mosi = 23;
    if (tile_idf_spi_miso < 0) tile_idf_spi_miso = 19;
    gpio_config_t cfg;
    memset(&cfg, 0, sizeof(cfg));
    cfg.pin_bit_mask = (1ULL << tile_idf_spi_sck) | (1ULL << tile_idf_spi_mosi);
    cfg.mode = GPIO_MODE_OUTPUT;
    cfg.intr_type = GPIO_INTR_DISABLE;
    cfg.pull_up_en = GPIO_PULLUP_DISABLE;
    cfg.pull_down_en = GPIO_PULLDOWN_DISABLE;
    gpio_config(&cfg);
    gpio_set_level((gpio_num_t)tile_idf_spi_sck, 0);
    if (tile_idf_spi_miso >= 0 && tile_idf_spi_miso < GPIO_NUM_MAX) {
        memset(&cfg, 0, sizeof(cfg));
        cfg.pin_bit_mask = 1ULL << tile_idf_spi_miso;
        cfg.mode = GPIO_MODE_INPUT;
        cfg.intr_type = GPIO_INTR_DISABLE;
        cfg.pull_up_en = GPIO_PULLUP_DISABLE;
        cfg.pull_down_en = GPIO_PULLDOWN_DISABLE;
        gpio_config(&cfg);
    }
    if (cs && cs[0]) {
        int csp = tile_idf_pin_num(cs);
        if (csp >= 0 && csp < GPIO_NUM_MAX) {
            memset(&cfg, 0, sizeof(cfg));
            cfg.pin_bit_mask = 1ULL << csp;
            cfg.mode = GPIO_MODE_OUTPUT;
            cfg.intr_type = GPIO_INTR_DISABLE;
            gpio_config(&cfg);
            gpio_set_level((gpio_num_t)csp, 1);
        }
    }
}

uint8_t bsp_hw_spi_transfer(const char *instance, uint8_t value)
{
    (void)instance;
    uint8_t rx = 0;
    if (tile_idf_spi_sck < 0 || tile_idf_spi_mosi < 0) return 0;
    for (int bit = 7; bit >= 0; --bit) {
        gpio_set_level((gpio_num_t)tile_idf_spi_mosi, (value >> bit) & 1);
        gpio_set_level((gpio_num_t)tile_idf_spi_sck, 1);
        if (tile_idf_spi_miso >= 0 && tile_idf_spi_miso < GPIO_NUM_MAX) {
            rx = (uint8_t)((rx << 1) | (gpio_get_level((gpio_num_t)tile_idf_spi_miso) ? 1 : 0));
        }
        gpio_set_level((gpio_num_t)tile_idf_spi_sck, 0);
    }
    return rx;
}

int bsp_hw_adc_read(const char *instance, int channel)
{
    (void)instance;
#if TILE_IDF_HAVE_ADC
    if (channel < 0 || channel > 7) channel = 0;
    (void)adc1_config_width(ADC_WIDTH_BIT_12);
    (void)adc1_config_channel_atten((adc1_channel_t)channel, ADC_ATTEN_DB_11);
    return adc1_get_raw((adc1_channel_t)channel);
#else
    (void)channel;
    return 0;
#endif
}
`
