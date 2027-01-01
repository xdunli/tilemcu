//go:build !js

package main

const tileControlRuntimeHeaderTemplate = `
/* ===== 模糊 PID / 步进电机 / 继电器 控制运行时 ===== */
typedef struct {
    float integral;
    float prev_error;
    unsigned last_ms;
    int inited;
} tile_fuzzy_pid_state_t;

typedef struct {
    float integral;
    float prev_error;
    unsigned last_ms;
    int inited;
} tile_pid_state_t;

typedef struct {
    int phase;
} tile_stepper_state_t;

static inline float tile_fpid_clampf(float v, float lo, float hi)
{
    if (v < lo) return lo;
    if (v > hi) return hi;
    return v;
}

static inline float tile_fpid_absf(float v) { return v < 0.0f ? -v : v; }

static inline float tile_fuzzy_pid_step(tile_fuzzy_pid_state_t *st,
    float kp, float ki, float kd, float out_min, float out_max,
    float integral_limit, int reverse_action, float deadband,
    float e_range, float ec_range, float fuzzy_pct, unsigned sample_ms,
    float setpoint, float feedback)
{
    static const signed char rule_p[3][3] = {{100, 60, 20}, {-30, 0, -30}, {20, 60, 100}};
    static const signed char rule_i[3][3] = {{-50, -80, -30}, {50, 80, 50}, {-30, -80, -50}};
    static const signed char rule_d[3][3] = {{20, 50, 80}, {50, 0, 50}, {80, 50, 20}};
    float e = reverse_action ? (feedback - setpoint) : (setpoint - feedback);
    float now_ms, dt, de, en, ecn, sum = 0.0f, wp = 0.0f, wi = 0.0f, wd = 0.0f;
    float me[3], mc[3], kp_eff, ki_eff, kd_eff, out;
    unsigned now = tile_millis();
    int i, j;

    if (deadband > 0.0f && tile_fpid_absf(e) < deadband) e = 0.0f;
    if (!st->inited) {
        st->inited = 1;
        st->last_ms = now;
        st->prev_error = e;
        st->integral = 0.0f;
    }
    now_ms = (float)(unsigned)(now - st->last_ms);
    dt = (sample_ms > 0U) ? ((float)sample_ms / 1000.0f) : (now_ms / 1000.0f);
    if (dt <= 0.0f) dt = 0.1f;
    if (dt > 10.0f) dt = 10.0f;
    st->last_ms = now;
    de = (e - st->prev_error) / dt;
    st->prev_error = e;
    if (e_range <= 0.0f) e_range = 1.0f;
    if (ec_range <= 0.0f) ec_range = 1.0f;
    en = tile_fpid_clampf(e / e_range, -1.0f, 1.0f);
    ecn = tile_fpid_clampf(de / ec_range, -1.0f, 1.0f);
    me[0] = tile_fpid_clampf(-en, 0.0f, 1.0f);
    me[1] = tile_fpid_clampf(1.0f - tile_fpid_absf(en), 0.0f, 1.0f);
    me[2] = tile_fpid_clampf(en, 0.0f, 1.0f);
    mc[0] = tile_fpid_clampf(-ecn, 0.0f, 1.0f);
    mc[1] = tile_fpid_clampf(1.0f - tile_fpid_absf(ecn), 0.0f, 1.0f);
    mc[2] = tile_fpid_clampf(ecn, 0.0f, 1.0f);
    for (i = 0; i < 3; ++i) {
        for (j = 0; j < 3; ++j) {
            float w = me[i] * mc[j];
            sum += w;
            wp += w * (float)rule_p[i][j];
            wi += w * (float)rule_i[i][j];
            wd += w * (float)rule_d[i][j];
        }
    }
    if (sum < 1e-6f) { wp = 0.0f; wi = 0.0f; wd = 0.0f; sum = 1.0f; }
    if (fuzzy_pct < 0.0f) fuzzy_pct = 0.0f;
    if (fuzzy_pct > 100.0f) fuzzy_pct = 100.0f;
    kp_eff = kp * (1.0f + (fuzzy_pct / 100.0f) * (wp / sum) / 100.0f);
    ki_eff = ki * (1.0f + (fuzzy_pct / 100.0f) * (wi / sum) / 100.0f);
    kd_eff = kd * (1.0f + (fuzzy_pct / 100.0f) * (wd / sum) / 100.0f);
    if (kp_eff < 0.0f) kp_eff = 0.0f;
    if (ki_eff < 0.0f) ki_eff = 0.0f;
    if (kd_eff < 0.0f) kd_eff = 0.0f;
    st->integral += ki_eff * e * dt;
    if (integral_limit <= 0.0f) integral_limit = 100.0f;
    st->integral = tile_fpid_clampf(st->integral, -integral_limit, integral_limit);
    out = kp_eff * e + st->integral + kd_eff * de;
    if (out_max < out_min) { float t = out_min; out_min = out_max; out_max = t; }
    return tile_fpid_clampf(out, out_min, out_max);
}

static inline float tile_pid_step(tile_pid_state_t *st,
    float kp, float ki, float kd, float out_min, float out_max,
    float integral_limit, int reverse_action, float deadband,
    unsigned sample_ms, float setpoint, float feedback)
{
    float e = reverse_action ? (feedback - setpoint) : (setpoint - feedback);
    float dt, de, out;
    unsigned now = tile_millis();

    if (deadband > 0.0f && tile_fpid_absf(e) < deadband) e = 0.0f;
    if (!st->inited) {
        st->inited = 1;
        st->last_ms = now;
        st->prev_error = e;
        st->integral = 0.0f;
    }
    if (sample_ms > 0U) {
        dt = (float)sample_ms / 1000.0f;
    } else {
        dt = (float)(unsigned)(now - st->last_ms) / 1000.0f;
        if (dt <= 0.0f) dt = 0.1f;
        if (dt > 10.0f) dt = 10.0f;
    }
    st->last_ms = now;
    de = (e - st->prev_error) / dt;
    st->prev_error = e;
    st->integral += ki * e * dt;
    if (integral_limit <= 0.0f) integral_limit = 100.0f;
    st->integral = tile_fpid_clampf(st->integral, -integral_limit, integral_limit);
    out = kp * e + st->integral + kd * de;
    if (out_max < out_min) { float t = out_min; out_min = out_max; out_max = t; }
    return tile_fpid_clampf(out, out_min, out_max);
}

static inline void tile_stepper_delay_us(unsigned us)
{
    volatile unsigned n;
    while (us--) {
        for (n = 0; n < 8; ++n) { }
    }
}

static inline void tile_stepper_uln_move(const char *in1, const char *in2,
    const char *in3, const char *in4, int steps, int dir, unsigned step_us,
    tile_stepper_state_t *st)
{
    static const unsigned char seq[8] = {0x01, 0x03, 0x02, 0x06, 0x04, 0x0C, 0x08, 0x09};
    int i;
    if (steps < 0) { steps = -steps; dir = -dir; }
    tile_gpio_init(in1, TILE_GPIO_OUT_PP);
    tile_gpio_init(in2, TILE_GPIO_OUT_PP);
    tile_gpio_init(in3, TILE_GPIO_OUT_PP);
    tile_gpio_init(in4, TILE_GPIO_OUT_PP);
    for (i = 0; i < steps; ++i) {
        unsigned char v;
        st->phase = (st->phase + (dir >= 0 ? 1 : 7)) & 7;
        v = seq[st->phase];
        tile_gpio_write(in1, (v & 0x01) ? 1 : 0);
        tile_gpio_write(in2, (v & 0x02) ? 1 : 0);
        tile_gpio_write(in3, (v & 0x04) ? 1 : 0);
        tile_gpio_write(in4, (v & 0x08) ? 1 : 0);
        tile_stepper_delay_us(step_us);
    }
}

static inline void tile_stepper_stepdir_move(const char *step_pin,
    const char *dir_pin, int steps, int dir, unsigned step_us)
{
    int i;
    if (steps < 0) { steps = -steps; dir = -dir; }
    tile_gpio_init(step_pin, TILE_GPIO_OUT_PP);
    tile_gpio_init(dir_pin, TILE_GPIO_OUT_PP);
    tile_gpio_write(dir_pin, dir >= 0 ? 1 : 0);
    for (i = 0; i < steps; ++i) {
        tile_gpio_write(step_pin, 1);
        tile_stepper_delay_us(step_us);
        tile_gpio_write(step_pin, 0);
        tile_stepper_delay_us(step_us);
    }
}
/* ===== 控制运行时结束 ===== */
`

const espIDFPortHeaderTemplate = `#ifndef BSP_ESP_IDF_PORT_H
#define BSP_ESP_IDF_PORT_H

#ifdef __cplusplus
extern "C" {
#endif

int bsp_wifi_sta_connect(const char *ssid, const char *password, int timeout_ms);
int bsp_http_request(const char *method, const char *url, const char *body, int timeout_ms, char *response, int response_size);
int bsp_json_get_string(const char *json, const char *path, char *out, int out_len, const char *after, const char *until);
int bsp_json_get_number(const char *json, const char *path);

void bsp_lvgl_init(int width, int height, int spi_host, int sck, int mosi, int cs, int dc, int rst, int bl,
                   int pclk_khz, int gap_x, int gap_y, int invert, int swap_xy, int mirror_x, int mirror_y, int buf_lines);
void bsp_lvgl_image_create(const char *name, const char *asset, int x, int y);
void bsp_lvgl_label_create(const char *name, const char *text, int x, int y, const char *font,
                           unsigned int color, unsigned int bg_color, int bg_opa, int pad);
void bsp_lvgl_label_set_text(const char *name, const char *text);

/* ESP-WIFI-MESH */
int bsp_wifimesh_init(const char *mesh_id, int channel, const char *router_ssid, const char *router_password,
                      const char *ap_password, int fixed_root, int max_layer, int timeout_ms);
int bsp_wifimesh_send(const char *data, int len, int target_mode, const char *target_mac);
int bsp_wifimesh_poll(void);
int bsp_wifimesh_copy_msg(char *out, int out_len);
int bsp_wifimesh_copy_src(char *out, int out_len);
int bsp_wifimesh_read(int field);

/* ESP-BLE-MESH */
int bsp_ble_mesh_init(int role, const char *device_name, int led_gpio, int relay, int ttl);
int bsp_ble_mesh_server_set(int onoff, int publish);
int bsp_ble_mesh_client_set(int target, int onoff, int ack, int ttl);
int bsp_ble_mesh_read(int field);

#ifdef __cplusplus
}
#endif

#endif /* BSP_ESP_IDF_PORT_H */
`

const espIDFPortTemplate = `#include "esp_idf_port.h"
#include "bsp_hal.h"
#include "bsp_app_config.h"

#include "cJSON.h"
#include "driver/gpio.h"
#include "driver/spi_master.h"
#include "esp_crt_bundle.h"
#include "esp_err.h"
#include "esp_event.h"
#include "esp_http_client.h"
#include "esp_lcd_panel_io.h"
#include "esp_lcd_panel_ops.h"
#include "esp_lcd_panel_vendor.h"
#include "esp_lvgl_port.h"
#include "esp_netif.h"
#include "esp_wifi.h"
#include "freertos/FreeRTOS.h"
#include "freertos/event_groups.h"
#include "freertos/task.h"
#include "lvgl.h"
#include "nvs_flash.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#ifdef BSP_USES_WIFI_MESH
#include "esp_mesh.h"
#endif
#if defined(BSP_USES_BLE_MESH) && defined(CONFIG_BLE_MESH)
#include "esp_bt.h"
#include "esp_bt_main.h"
#include "esp_bt_device.h"
#include "esp_ble_mesh_defs.h"
#include "esp_ble_mesh_common_api.h"
#include "esp_ble_mesh_networking_api.h"
#include "esp_ble_mesh_provisioning_api.h"
#include "esp_ble_mesh_config_model_api.h"
#include "esp_ble_mesh_generic_model_api.h"
#include "esp_ble_mesh_local_data_operation_api.h"
#include "esp_idf_version.h"
#endif

LV_FONT_DECLARE(lv_font_montserrat_14);
LV_FONT_DECLARE(lv_font_montserrat_24);
LV_FONT_DECLARE(lv_font_montserrat_36);
LV_FONT_DECLARE(lv_font_montserrat_48);
LV_FONT_DECLARE(bsp_lvgl_font_custom);

#define BSP_WIFI_CONNECTED_BIT BIT0
#define BSP_WIFI_MAX_RETRY 5

static EventGroupHandle_t s_wifi_event_group = NULL;
static int s_wifi_retry = 0;
static int s_wifi_inited = 0;
static int s_wifi_started = 0;

static void bsp_wifi_event_handler(void *arg, esp_event_base_t event_base, int32_t event_id, void *event_data)
{
    (void)arg;
    (void)event_data;
    if (event_base == WIFI_EVENT && event_id == WIFI_EVENT_STA_START) {
        esp_wifi_connect();
    } else if (event_base == WIFI_EVENT && event_id == WIFI_EVENT_STA_DISCONNECTED) {
        if (s_wifi_retry < BSP_WIFI_MAX_RETRY) {
            s_wifi_retry++;
            esp_wifi_connect();
        } else if (s_wifi_event_group != NULL) {
            xEventGroupClearBits(s_wifi_event_group, BSP_WIFI_CONNECTED_BIT);
        }
    } else if (event_base == IP_EVENT && event_id == IP_EVENT_STA_GOT_IP) {
        s_wifi_retry = 0;
        if (s_wifi_event_group != NULL) {
            xEventGroupSetBits(s_wifi_event_group, BSP_WIFI_CONNECTED_BIT);
        }
    }
}

int bsp_wifi_sta_connect(const char *ssid, const char *password, int timeout_ms)
{
    if (ssid == NULL || ssid[0] == '\0') {
        return 0;
    }
    if (timeout_ms <= 0) {
        timeout_ms = 20000;
    }
    esp_err_t ret = nvs_flash_init();
    if (ret == ESP_ERR_NVS_NO_FREE_PAGES || ret == ESP_ERR_NVS_NEW_VERSION_FOUND) {
        nvs_flash_erase();
        ret = nvs_flash_init();
    }
    if (ret != ESP_OK) {
        return 0;
    }
    if (!s_wifi_inited) {
        if (esp_netif_init() != ESP_OK || esp_event_loop_create_default() != ESP_OK) {
            return 0;
        }
        esp_netif_create_default_wifi_sta();
        wifi_init_config_t cfg = WIFI_INIT_CONFIG_DEFAULT();
        if (esp_wifi_init(&cfg) != ESP_OK) {
            return 0;
        }
        s_wifi_event_group = xEventGroupCreate();
        if (s_wifi_event_group == NULL) {
            return 0;
        }
        esp_event_handler_instance_register(WIFI_EVENT, ESP_EVENT_ANY_ID, bsp_wifi_event_handler, NULL, NULL);
        esp_event_handler_instance_register(IP_EVENT, IP_EVENT_STA_GOT_IP, bsp_wifi_event_handler, NULL, NULL);
        if (esp_wifi_set_mode(WIFI_MODE_STA) != ESP_OK) {
            return 0;
        }
        s_wifi_inited = 1;
    }
    wifi_config_t wifi_config;
    memset(&wifi_config, 0, sizeof(wifi_config));
    strncpy((char *)wifi_config.sta.ssid, ssid, sizeof(wifi_config.sta.ssid) - 1);
    if (password != NULL) {
        strncpy((char *)wifi_config.sta.password, password, sizeof(wifi_config.sta.password) - 1);
        if (password[0] != '\0') {
            wifi_config.sta.threshold.authmode = WIFI_AUTH_WPA2_PSK;
        }
    }
    if (esp_wifi_set_config(WIFI_IF_STA, &wifi_config) != ESP_OK) {
        return 0;
    }
    s_wifi_retry = 0;
    xEventGroupClearBits(s_wifi_event_group, BSP_WIFI_CONNECTED_BIT);
    if (!s_wifi_started) {
        if (esp_wifi_start() != ESP_OK) {
            return 0;
        }
        s_wifi_started = 1;
    } else {
        esp_wifi_disconnect();
        esp_wifi_connect();
    }
    EventBits_t bits = xEventGroupWaitBits(s_wifi_event_group, BSP_WIFI_CONNECTED_BIT, pdFALSE, pdTRUE, pdMS_TO_TICKS(timeout_ms));
    return (bits & BSP_WIFI_CONNECTED_BIT) ? 1 : 0;
}

typedef struct {
    char *buf;
    int cap;
    int len;
} bsp_http_ctx_t;

static esp_err_t bsp_http_event_handler(esp_http_client_event_t *evt)
{
    if (evt == NULL) {
        return ESP_OK;
    }
    bsp_http_ctx_t *ctx = (bsp_http_ctx_t *)evt->user_data;
    if (evt->event_id == HTTP_EVENT_ON_DATA && ctx != NULL && ctx->buf != NULL && evt->data != NULL && evt->data_len > 0) {
        int space = ctx->cap - 1 - ctx->len;
        if (space > 0) {
            int n = evt->data_len < space ? evt->data_len : space;
            memcpy(ctx->buf + ctx->len, evt->data, (size_t)n);
            ctx->len += n;
            ctx->buf[ctx->len] = '\0';
        }
    }
    return ESP_OK;
}

int bsp_http_request(const char *method, const char *url, const char *body, int timeout_ms, char *response, int response_size)
{
    if (url == NULL || response == NULL || response_size <= 1) {
        return 0;
    }
    response[0] = '\0';
    int is_get = 0;
    if (method != NULL && strcmp(method, "GET") == 0) {
        is_get = 1;
    }
    if (timeout_ms <= 0) {
        timeout_ms = 10000;
    }
    bsp_http_ctx_t ctx;
    ctx.buf = response;
    ctx.cap = response_size;
    ctx.len = 0;
    esp_http_client_config_t config;
    memset(&config, 0, sizeof(config));
    config.url = url;
    config.method = is_get ? HTTP_METHOD_GET : HTTP_METHOD_POST;
    config.timeout_ms = timeout_ms;
    config.event_handler = bsp_http_event_handler;
    config.user_data = &ctx;
    config.crt_bundle_attach = esp_crt_bundle_attach;
    config.skip_cert_common_name_check = true;
    config.buffer_size = 2048;
    config.buffer_size_tx = 1024;
    esp_http_client_handle_t client = esp_http_client_init(&config);
    if (client == NULL) {
        return 0;
    }
    if (!is_get) {
        const char *payload = body != NULL ? body : "";
        esp_http_client_set_post_field(client, payload, (int)strlen(payload));
    }
    esp_err_t err = esp_http_client_perform(client);
    int ok = 0;
    if (err == ESP_OK) {
        int status = esp_http_client_get_status_code(client);
        if (status >= 200 && status < 300) {
            ok = 1;
        }
    }
    response[ctx.len] = '\0';
    esp_http_client_cleanup(client);
    return ok;
}

static cJSON *bsp_json_walk(cJSON *root, const char *path)
{
    if (root == NULL || path == NULL) {
        return NULL;
    }
    cJSON *cur = root;
    const char *p = path;
    while (*p != '\0' && cur != NULL) {
        if (*p == '.') {
            p++;
            continue;
        }
        if (*p == '[') {
            p++;
            char *end = NULL;
            long idx = strtol(p, &end, 10);
            if (end == p) {
                return NULL;
            }
            cur = cJSON_IsArray(cur) ? cJSON_GetArrayItem(cur, (int)idx) : NULL;
            p = end;
            if (*p == ']') {
                p++;
            }
            continue;
        }
        const char *start = p;
        while (*p != '\0' && *p != '.' && *p != '[') {
            p++;
        }
        size_t n = (size_t)(p - start);
        if (n >= 96) {
            return NULL;
        }
        char seg[96];
        memcpy(seg, start, n);
        seg[n] = '\0';
        if (cJSON_IsObject(cur)) {
            cur = cJSON_GetObjectItemCaseSensitive(cur, seg);
        } else if (cJSON_IsArray(cur)) {
            char *end = NULL;
            long idx = strtol(seg, &end, 10);
            if (end == seg) {
                return NULL;
            }
            cur = cJSON_GetArrayItem(cur, (int)idx);
        } else {
            return NULL;
        }
    }
    return cur;
}

int bsp_json_get_string(const char *json, const char *path, char *out, int out_len, const char *after, const char *until)
{
    if (out == NULL || out_len <= 0) {
        return 0;
    }
    out[0] = '\0';
    if (json == NULL || path == NULL) {
        return 0;
    }
    cJSON *root = cJSON_Parse(json);
    if (root == NULL) {
        return 0;
    }
    cJSON *item = bsp_json_walk(root, path);
    int found = 0;
    if (item != NULL) {
        if (cJSON_IsString(item) && item->valuestring != NULL) {
            snprintf(out, (size_t)out_len, "%s", item->valuestring);
            found = 1;
        } else if (cJSON_IsNumber(item)) {
            snprintf(out, (size_t)out_len, "%.6g", item->valuedouble);
            found = 1;
        } else if (cJSON_IsBool(item)) {
            snprintf(out, (size_t)out_len, "%s", cJSON_IsTrue(item) ? "true" : "false");
            found = 1;
        }
    }
    cJSON_Delete(root);
    if (!found) {
        return 0;
    }
    if (after != NULL && after[0] != '\0') {
        char *p = strstr(out, after);
        if (p == NULL) {
            out[0] = '\0';
            return 0;
        }
        memmove(out, p + strlen(after), strlen(p + strlen(after)) + 1);
    }
    if (until != NULL && until[0] != '\0') {
        char *p = strstr(out, until);
        if (p != NULL) {
            *p = '\0';
        }
    }
    return 1;
}

int bsp_json_get_number(const char *json, const char *path)
{
    if (json == NULL || path == NULL) {
        return 0;
    }
    cJSON *root = cJSON_Parse(json);
    if (root == NULL) {
        return 0;
    }
    cJSON *item = bsp_json_walk(root, path);
    int result = 0;
    if (item != NULL) {
        if (cJSON_IsNumber(item)) {
            double v = item->valuedouble;
            result = (int)(v >= 0 ? v + 0.5 : v - 0.5);
        } else if (cJSON_IsString(item) && item->valuestring != NULL) {
            result = atoi(item->valuestring);
        } else if (cJSON_IsBool(item)) {
            result = cJSON_IsTrue(item) ? 1 : 0;
        }
    }
    cJSON_Delete(root);
    return result;
}

static int s_lvgl_ready = 0;
static int s_lvgl_bg_created = 0;

typedef struct {
    char name[32];
    lv_obj_t *obj;
} bsp_lvgl_label_entry_t;

static bsp_lvgl_label_entry_t s_lvgl_labels[16];
static int s_lvgl_label_count = 0;

static const lv_font_t *bsp_lvgl_pick_font(const char *font)
{
    if (font == NULL) {
        return &lv_font_montserrat_14;
    }
    if (strcmp(font, "montserrat_24") == 0) {
        return &lv_font_montserrat_24;
    }
    if (strcmp(font, "montserrat_36") == 0) {
        return &lv_font_montserrat_36;
    }
    if (strcmp(font, "montserrat_48") == 0) {
        return &lv_font_montserrat_48;
    }
    if (strcmp(font, "custom_cjk32") == 0) {
        return &bsp_lvgl_font_custom;
    }
    return &lv_font_montserrat_14;
}

#ifndef TILEMCU_ESP8266_RUNTIME_H
void bsp_platform_init(void)
{
}
#endif

void bsp_delay_ms(unsigned ms)
{
    if (ms == 0) {
        return;
    }
    vTaskDelay(pdMS_TO_TICKS(ms));
}

void bsp_lvgl_init(int width, int height, int spi_host, int sck, int mosi, int cs, int dc, int rst, int bl,
                   int pclk_khz, int gap_x, int gap_y, int invert, int swap_xy, int mirror_x, int mirror_y, int buf_lines)
{
    if (s_lvgl_ready) {
        return;
    }
    if (width <= 0) {
        width = 240;
    }
    if (height <= 0) {
        height = 240;
    }
    if (buf_lines <= 0) {
        buf_lines = 20;
    }
    spi_host_device_t host = (spi_host == 2) ? SPI2_HOST : SPI3_HOST;
    spi_bus_config_t buscfg;
    memset(&buscfg, 0, sizeof(buscfg));
    buscfg.mosi_io_num = mosi;
    buscfg.miso_io_num = -1;
    buscfg.sclk_io_num = sck;
    buscfg.quadwp_io_num = -1;
    buscfg.quadhd_io_num = -1;
    buscfg.max_transfer_sz = width * height * 2;
    esp_err_t err = spi_bus_initialize(host, &buscfg, SPI_DMA_CH_AUTO);
    if (err != ESP_OK && err != ESP_ERR_INVALID_STATE) {
        return;
    }
    esp_lcd_panel_io_handle_t io_handle = NULL;
    esp_lcd_panel_io_spi_config_t io_config;
    memset(&io_config, 0, sizeof(io_config));
    io_config.dc_gpio_num = dc;
    io_config.cs_gpio_num = cs;
    io_config.pclk_hz = pclk_khz > 0 ? pclk_khz * 1000 : 80000000;
    io_config.lcd_cmd_bits = 8;
    io_config.lcd_param_bits = 8;
    io_config.spi_mode = 3;
    io_config.trans_queue_depth = 10;
    if (esp_lcd_new_panel_io_spi((esp_lcd_spi_bus_handle_t)host, &io_config, &io_handle) != ESP_OK) {
        return;
    }
    esp_lcd_panel_handle_t panel_handle = NULL;
    esp_lcd_panel_dev_config_t panel_config;
    memset(&panel_config, 0, sizeof(panel_config));
    panel_config.reset_gpio_num = rst;
    panel_config.rgb_ele_order = LCD_RGB_ELEMENT_ORDER_RGB;
    panel_config.bits_per_pixel = 16;
    if (esp_lcd_new_panel_st7789(io_handle, &panel_config, &panel_handle) != ESP_OK) {
        return;
    }
    esp_lcd_panel_reset(panel_handle);
    esp_lcd_panel_init(panel_handle);
    esp_lcd_panel_set_gap(panel_handle, gap_x, gap_y);
    esp_lcd_panel_invert_color(panel_handle, invert != 0);
    esp_lcd_panel_swap_xy(panel_handle, swap_xy != 0);
    esp_lcd_panel_mirror(panel_handle, mirror_x != 0, mirror_y != 0);
    esp_lcd_panel_disp_on_off(panel_handle, true);
    if (bl >= 0) {
        gpio_config_t bk_cfg;
        memset(&bk_cfg, 0, sizeof(bk_cfg));
        bk_cfg.mode = GPIO_MODE_OUTPUT;
        bk_cfg.pin_bit_mask = 1ULL << bl;
        gpio_config(&bk_cfg);
        gpio_set_level((gpio_num_t)bl, 1);
    }

    lvgl_port_cfg_t port_cfg = ESP_LVGL_PORT_INIT_CONFIG();
    port_cfg.task_stack = 6144;
    port_cfg.timer_period_ms = 2;
    if (lvgl_port_init(&port_cfg) != ESP_OK) {
        return;
    }
    lvgl_port_display_cfg_t disp_cfg;
    memset(&disp_cfg, 0, sizeof(disp_cfg));
    disp_cfg.io_handle = io_handle;
    disp_cfg.panel_handle = panel_handle;
    disp_cfg.buffer_size = (uint32_t)(width * buf_lines);
    disp_cfg.double_buffer = true;
    disp_cfg.hres = (uint32_t)width;
    disp_cfg.vres = (uint32_t)height;
    disp_cfg.monochrome = false;
    disp_cfg.rotation.swap_xy = swap_xy != 0;
    disp_cfg.rotation.mirror_x = mirror_x != 0;
    disp_cfg.rotation.mirror_y = mirror_y != 0;
    disp_cfg.flags.buff_dma = false;
    disp_cfg.flags.buff_spiram = true;
    if (lvgl_port_add_disp(&disp_cfg) == NULL) {
        return;
    }
    lvgl_port_lock(0);
    lv_obj_t *scr = lv_scr_act();
    lv_obj_set_style_bg_color(scr, lv_color_hex(0xEEF4FB), 0);
    lv_obj_set_style_bg_opa(scr, LV_OPA_COVER, 0);
    lvgl_port_unlock();
    s_lvgl_ready = 1;
}

static lv_obj_t *bsp_lvgl_rect(int x, int y, int w, int h, unsigned int color, int radius)
{
    lv_obj_t *obj = lv_obj_create(lv_scr_act());
    lv_obj_remove_style_all(obj);
    lv_obj_set_pos(obj, x, y);
    lv_obj_set_size(obj, w, h);
    lv_obj_set_style_bg_color(obj, lv_color_hex(color), 0);
    lv_obj_set_style_bg_opa(obj, LV_OPA_COVER, 0);
    lv_obj_set_style_radius(obj, radius, 0);
    lv_obj_clear_flag(obj, LV_OBJ_FLAG_SCROLLABLE);
    return obj;
}

void bsp_lvgl_image_create(const char *name, const char *asset, int x, int y)
{
    (void)name;
    (void)x;
    (void)y;
    if (!s_lvgl_ready) {
        return;
    }
    lvgl_port_lock(0);
    if (s_lvgl_bg_created) {
        lvgl_port_unlock();
        return;
    }
    if (asset == NULL || strcmp(asset, "weather-card-240x240") == 0) {
        bsp_lvgl_rect(65, 6, 118, 228, 0x2995F6, 30);
        bsp_lvgl_rect(80, 18, 80, 22, 0xC5E6FF, 11);
        bsp_lvgl_rect(68, 49, 112, 141, 0x41A5F6, 16);
        bsp_lvgl_rect(66, 188, 117, 42, 0xFFFFFF, 17);
        bsp_lvgl_rect(108, 46, 26, 26, 0xFFFFFF, LV_RADIUS_CIRCLE);
        bsp_lvgl_rect(96, 56, 20, 20, 0xFFFFFF, LV_RADIUS_CIRCLE);
        bsp_lvgl_rect(128, 54, 22, 22, 0xFFFFFF, LV_RADIUS_CIRCLE);
        bsp_lvgl_rect(102, 60, 46, 16, 0xFFFFFF, 8);
        lv_obj_t *bolt = lv_label_create(lv_scr_act());
        lv_obj_set_style_text_font(bolt, &lv_font_montserrat_24, 0);
        lv_obj_set_style_text_color(bolt, lv_color_hex(0xFFC107), 0);
        lv_label_set_text(bolt, LV_SYMBOL_CHARGE);
        lv_obj_set_pos(bolt, 124, 62);
    }
    s_lvgl_bg_created = 1;
    lvgl_port_unlock();
}

void bsp_lvgl_label_create(const char *name, const char *text, int x, int y, const char *font,
                           unsigned int color, unsigned int bg_color, int bg_opa, int pad)
{
    if (!s_lvgl_ready || name == NULL) {
        return;
    }
    lvgl_port_lock(0);
    lv_obj_t *label = NULL;
    for (int i = 0; i < s_lvgl_label_count; i++) {
        if (strcmp(s_lvgl_labels[i].name, name) == 0) {
            label = s_lvgl_labels[i].obj;
            break;
        }
    }
    if (label == NULL) {
        label = lv_label_create(lv_scr_act());
        lv_obj_remove_style_all(label);
        if (s_lvgl_label_count < (int)(sizeof(s_lvgl_labels) / sizeof(s_lvgl_labels[0]))) {
            strncpy(s_lvgl_labels[s_lvgl_label_count].name, name, sizeof(s_lvgl_labels[0].name) - 1);
            s_lvgl_labels[s_lvgl_label_count].name[sizeof(s_lvgl_labels[0].name) - 1] = '\0';
            s_lvgl_labels[s_lvgl_label_count].obj = label;
            s_lvgl_label_count++;
        }
    }
    lv_obj_set_style_text_font(label, bsp_lvgl_pick_font(font), 0);
    lv_obj_set_style_text_color(label, lv_color_hex(color & 0xFFFFFFU), 0);
    lv_obj_set_style_bg_color(label, lv_color_hex(bg_color & 0xFFFFFFU), 0);
    if (bg_opa >= 100) {
        lv_obj_set_style_bg_opa(label, LV_OPA_COVER, 0);
    } else if (bg_opa <= 0) {
        lv_obj_set_style_bg_opa(label, LV_OPA_TRANSP, 0);
    } else {
        lv_obj_set_style_bg_opa(label, (lv_opa_t)(bg_opa * 255 / 100), 0);
    }
    lv_obj_set_style_pad_all(label, pad, 0);
    lv_label_set_text(label, text != NULL ? text : "");
    lv_obj_set_pos(label, x, y);
    lvgl_port_unlock();
}

void bsp_lvgl_label_set_text(const char *name, const char *text)
{
    if (!s_lvgl_ready || name == NULL) {
        return;
    }
    lvgl_port_lock(0);
    for (int i = 0; i < s_lvgl_label_count; i++) {
        if (strcmp(s_lvgl_labels[i].name, name) == 0) {
            lv_label_set_text(s_lvgl_labels[i].obj, text != NULL ? text : "");
            break;
        }
    }
    lvgl_port_unlock();
}

/* ===================== ESP-WIFI-MESH ===================== */
#ifdef BSP_USES_WIFI_MESH
static int s_espmesh_inited = 0;
static int s_espmesh_wifi_ready = 0;
static volatile int s_espmesh_connected = 0;
static volatile int s_espmesh_ready = 0;
static esp_netif_t *s_espmesh_sta_netif = NULL;
static uint8_t s_espmesh_last_buf[256];
static char s_espmesh_last_msg[256];
static char s_espmesh_last_src[16];
static int s_espmesh_last_len = 0;
static int s_espmesh_rx_count = 0;
static int s_espmesh_tx_count = 0;

static int bsp_wifimesh_hexval(char c)
{
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

static int bsp_wifimesh_parse_hex6(const char *s, uint8_t out[6])
{
    if (s == NULL) {
        return 0;
    }
    int n = 0;
    int hi = -1;
    for (int i = 0; s[i] != '\0' && n < 6; i++) {
        char c = s[i];
        if (c == ':' || c == '-' || c == ' ') {
            continue;
        }
        int v = bsp_wifimesh_hexval(c);
        if (v < 0) {
            return 0;
        }
        if (hi < 0) {
            hi = v;
        } else {
            out[n++] = (uint8_t)((hi << 4) | v);
            hi = -1;
        }
    }
    return n == 6 && hi < 0;
}

static void bsp_wifimesh_event_handler(void *arg, esp_event_base_t base, int32_t id, void *data)
{
    (void)arg;
    if (base == MESH_EVENT) {
        if (id == MESH_EVENT_STARTED) {
            s_espmesh_ready = 1;
        } else if (id == MESH_EVENT_PARENT_CONNECTED) {
            s_espmesh_connected = 1;
            if (esp_mesh_is_root() && s_espmesh_sta_netif != NULL) {
                esp_netif_dhcpc_stop(s_espmesh_sta_netif);
                esp_netif_dhcpc_start(s_espmesh_sta_netif);
            }
        } else if (id == MESH_EVENT_PARENT_DISCONNECTED) {
            s_espmesh_connected = 0;
        } else if (id == MESH_EVENT_ROOT_ADDRESS) {
            mesh_event_root_address_t *root = (mesh_event_root_address_t *)data;
            (void)root;
        }
    }
}

int bsp_wifimesh_init(const char *mesh_id, int channel, const char *router_ssid, const char *router_password,
                      const char *ap_password, int fixed_root, int max_layer, int timeout_ms)
{
    uint8_t id[6];
    if (!bsp_wifimesh_parse_hex6(mesh_id, id)) {
        return 0;
    }
    if (s_espmesh_inited) {
        return s_espmesh_connected ? 1 : 0;
    }
    if (channel < 1 || channel > 14) {
        channel = 1;
    }
    if (max_layer < 1 || max_layer > 15) {
        max_layer = 6;
    }
    esp_err_t ret = nvs_flash_init();
    if (ret == ESP_ERR_NVS_NO_FREE_PAGES || ret == ESP_ERR_NVS_NEW_VERSION_FOUND) {
        nvs_flash_erase();
        ret = nvs_flash_init();
    }
    if (ret != ESP_OK) {
        return 0;
    }
    if (!s_espmesh_wifi_ready) {
        esp_err_t er = esp_netif_init();
        if (er != ESP_OK && er != ESP_ERR_INVALID_STATE) {
            return 0;
        }
        er = esp_event_loop_create_default();
        if (er != ESP_OK && er != ESP_ERR_INVALID_STATE) {
            return 0;
        }
        er = esp_netif_create_default_wifi_mesh_netifs(&s_espmesh_sta_netif, NULL);
        if (er != ESP_OK) {
            return 0;
        }
        wifi_init_config_t wcfg = WIFI_INIT_CONFIG_DEFAULT();
        if (esp_wifi_init(&wcfg) != ESP_OK) {
            return 0;
        }
        esp_event_handler_instance_register(WIFI_EVENT, ESP_EVENT_ANY_ID, bsp_wifimesh_event_handler, NULL, NULL);
        esp_event_handler_instance_register(IP_EVENT, ESP_EVENT_ANY_ID, bsp_wifimesh_event_handler, NULL, NULL);
        esp_event_handler_instance_register(MESH_EVENT, ESP_EVENT_ANY_ID, bsp_wifimesh_event_handler, NULL, NULL);
        esp_wifi_set_storage(WIFI_STORAGE_RAM);
        if (esp_wifi_start() != ESP_OK) {
            return 0;
        }
        s_espmesh_wifi_ready = 1;
    }
    if (esp_mesh_init() != ESP_OK) {
        return 0;
    }
    mesh_cfg_t cfg = MESH_INIT_CONFIG_DEFAULT();
    memcpy(cfg.mesh_id, id, 6);
    cfg.channel = (uint8_t)channel;
    if (router_ssid != NULL && router_ssid[0] != '\0') {
        size_t n = strlen(router_ssid);
        if (n > 31) n = 31;
        cfg.router.ssid_len = (uint8_t)n;
        memcpy(cfg.router.ssid, router_ssid, n);
        if (router_password != NULL && router_password[0] != '\0') {
            size_t p = strlen(router_password);
            if (p > 63) p = 63;
            memcpy(cfg.router.password, router_password, p);
        }
    }
    cfg.mesh_ap.max_connection = 6;
    cfg.mesh_ap.nonmesh_max_connection = 0;
    if (ap_password != NULL && strlen(ap_password) >= 8) {
        size_t p = strlen(ap_password);
        if (p > 63) p = 63;
        memcpy(cfg.mesh_ap.password, ap_password, p);
    }
    if (esp_mesh_set_config(&cfg) != ESP_OK) {
        return 0;
    }
    (void)esp_mesh_set_max_layer(max_layer);
    (void)esp_mesh_set_ap_authmode(WIFI_AUTH_WPA2_PSK);
    (void)esp_mesh_set_topology(MESH_TOPO_TREE);
    if (!fixed_root) {
        (void)esp_mesh_fix_root(false);
    } else {
        (void)esp_mesh_fix_root(true);
    }
    if (esp_mesh_start() != ESP_OK) {
        return 0;
    }
    s_espmesh_inited = 1;
    int wait = timeout_ms > 0 ? timeout_ms : 15000;
    while (wait > 0 && !s_espmesh_connected) {
        vTaskDelay(pdMS_TO_TICKS(100));
        wait -= 100;
    }
    return s_espmesh_connected ? 1 : 0;
}

int bsp_wifimesh_send(const char *data, int len, int target_mode, const char *target_mac)
{
    if (!s_espmesh_inited || data == NULL || len <= 0) {
        return 0;
    }
    mesh_data_t md;
    memset(&md, 0, sizeof(md));
    md.data = (uint8_t *)data;
    md.size = len > 1400 ? 1400 : len;
    md.proto = MESH_PROTO_BIN;
    md.tos = MESH_TOS_P2P;
    esp_err_t err = ESP_FAIL;
    if (target_mode == 0) {
        if (esp_mesh_is_root()) {
            return 0;
        }
        err = esp_mesh_send(NULL, &md, 0, NULL, 0);
        if (err == ESP_OK) {
            s_espmesh_tx_count++;
            return 1;
        }
        return 0;
    }
    if (target_mode == 1) {
        uint8_t mac[6];
        if (!bsp_wifimesh_parse_hex6(target_mac, mac)) {
            return 0;
        }
        mesh_addr_t to;
        memcpy(to.addr, mac, 6);
        int flag = esp_mesh_is_root() ? MESH_DATA_FROMDS : MESH_DATA_P2P;
        err = esp_mesh_send(&to, &md, flag, NULL, 0);
        if (err == ESP_OK) {
            s_espmesh_tx_count++;
            return 1;
        }
        return 0;
    }
    if (!esp_mesh_is_root()) {
        return 0;
    }
    mesh_addr_t table[32];
    int size = 0;
    if (esp_mesh_get_routing_table(table, (int)sizeof(table), &size) != ESP_OK) {
        return 0;
    }
    uint8_t my[6] = {0};
    esp_wifi_get_mac(WIFI_IF_STA, my);
    int sent = 0;
    for (int i = 0; i < size; i++) {
        if (memcmp(table[i].addr, my, 6) == 0) {
            continue;
        }
        if (esp_mesh_send(&table[i], &md, MESH_DATA_FROMDS, NULL, 0) == ESP_OK) {
            sent++;
        }
    }
    if (sent > 0) {
        s_espmesh_tx_count++;
        return 1;
    }
    return 0;
}

int bsp_wifimesh_poll(void)
{
    if (!s_espmesh_inited) {
        return 0;
    }
    mesh_addr_t from;
    mesh_data_t md;
    int flag = 0;
    memset(&md, 0, sizeof(md));
    memset(&from, 0, sizeof(from));
    md.data = s_espmesh_last_buf;
    md.size = sizeof(s_espmesh_last_buf);
    md.proto = MESH_PROTO_BIN;
    md.tos = MESH_TOS_DEF;
    esp_err_t err = esp_mesh_recv(&from, &md, 0, &flag, NULL, 0);
    if (err != ESP_OK || md.size == 0) {
        return 0;
    }
    int n = md.size > 255 ? 255 : (int)md.size;
    memcpy(s_espmesh_last_msg, md.data, (size_t)n);
    s_espmesh_last_msg[n] = '\0';
    s_espmesh_last_len = n;
    snprintf(s_espmesh_last_src, sizeof(s_espmesh_last_src), "%02X%02X%02X%02X%02X%02X",
             from.addr[0], from.addr[1], from.addr[2], from.addr[3], from.addr[4], from.addr[5]);
    s_espmesh_rx_count++;
    return 1;
}

int bsp_wifimesh_copy_msg(char *out, int out_len)
{
    if (out == NULL || out_len <= 0) {
        return 0;
    }
    int n = s_espmesh_last_len;
    if (n > out_len - 1) n = out_len - 1;
    if (n < 0) n = 0;
    memcpy(out, s_espmesh_last_msg, (size_t)n);
    out[n] = '\0';
    return n;
}

int bsp_wifimesh_copy_src(char *out, int out_len)
{
    if (out == NULL || out_len <= 0) {
        return 0;
    }
    strncpy(out, s_espmesh_last_src, (size_t)(out_len - 1));
    out[out_len - 1] = '\0';
    return (int)strlen(out);
}

int bsp_wifimesh_read(int field)
{
    if (!s_espmesh_inited) {
        return 0;
    }
    switch (field) {
    case 0: return esp_mesh_is_root() ? 1 : 0;
    case 1: return esp_mesh_get_layer();
    case 2: return s_espmesh_connected ? 1 : 0;
    case 3: return esp_mesh_get_total_node_num();
    case 4: return esp_mesh_get_routing_table_size();
    case 5: return s_espmesh_rx_count;
    case 6: return s_espmesh_tx_count;
    case 7: return s_espmesh_last_len;
    default: return 0;
    }
}
#else
int bsp_wifimesh_init(const char *mesh_id, int channel, const char *router_ssid, const char *router_password,
                      const char *ap_password, int fixed_root, int max_layer, int timeout_ms)
{
    (void)mesh_id; (void)channel; (void)router_ssid; (void)router_password;
    (void)ap_password; (void)fixed_root; (void)max_layer; (void)timeout_ms;
    return 0;
}
int bsp_wifimesh_send(const char *data, int len, int target_mode, const char *target_mac)
{
    (void)data; (void)len; (void)target_mode; (void)target_mac;
    return 0;
}
int bsp_wifimesh_poll(void) { return 0; }
int bsp_wifimesh_copy_msg(char *out, int out_len) { if (out != NULL && out_len > 0) out[0] = '\0'; return 0; }
int bsp_wifimesh_copy_src(char *out, int out_len) { if (out != NULL && out_len > 0) out[0] = '\0'; return 0; }
int bsp_wifimesh_read(int field) { (void)field; return 0; }
#endif /* BSP_USES_WIFI_MESH */

/* ===================== ESP-BLE-MESH ===================== */
#if defined(BSP_USES_BLE_MESH) && defined(CONFIG_BLE_MESH)
#define BSP_BLE_MESH_CID 0x02E5
static bool s_ble_mesh_started = false;
static bool s_ble_mesh_bt_ready = false;
static int s_ble_role = 2;
static int s_ble_led_gpio = -1;
static int s_ble_onoff = 0;
static int s_ble_provisioned = 0;
static uint16_t s_ble_addr = 0;
static uint16_t s_ble_net_idx = 0xFFFF;
static uint16_t s_ble_app_idx = 0xFFFF;
static uint16_t s_ble_last_src = 0;
static uint32_t s_ble_last_opcode = 0;
static int s_ble_rx_count = 0;
static int s_ble_tx_count = 0;
static int s_ble_client_status = 0;
static int s_ble_client_valid = 0;
static uint8_t s_ble_tid = 0;
static uint8_t s_ble_mesh_uuid[16] = {0x54, 0x4c, 0x45, 0x4d, 0x45, 0x53, 0x48, 0x00,
                                      0x54, 0x69, 0x6c, 0x65, 0x4d, 0x43, 0x55, 0x01};
static esp_ble_mesh_cfg_srv_t bsp_ble_mesh_cfg_server;
ESP_BLE_MESH_MODEL_PUB_DEFINE(bsp_ble_mesh_srv_pub, 2 + 3, ROLE_NODE);
ESP_BLE_MESH_MODEL_PUB_DEFINE(bsp_ble_mesh_cli_pub, 2 + 3, ROLE_NODE);
static esp_ble_mesh_gen_onoff_srv_t bsp_ble_mesh_onoff_srv = {
    .rsp_ctrl.get_auto_rsp = ESP_BLE_MESH_SERVER_AUTO_RSP,
    .rsp_ctrl.set_auto_rsp = ESP_BLE_MESH_SERVER_AUTO_RSP,
};
static esp_ble_mesh_client_t bsp_ble_mesh_onoff_cli;
static esp_ble_mesh_model_t bsp_ble_mesh_root_models[] = {
    ESP_BLE_MESH_MODEL_CFG_SRV(&bsp_ble_mesh_cfg_server),
    ESP_BLE_MESH_MODEL_GEN_ONOFF_SRV(&bsp_ble_mesh_srv_pub, &bsp_ble_mesh_onoff_srv),
    ESP_BLE_MESH_MODEL_GEN_ONOFF_CLI(&bsp_ble_mesh_cli_pub, &bsp_ble_mesh_onoff_cli),
};
static esp_ble_mesh_elem_t bsp_ble_mesh_elements[] = {
    ESP_BLE_MESH_ELEMENT(0, bsp_ble_mesh_root_models, ESP_BLE_MESH_MODEL_NONE),
};
static esp_ble_mesh_comp_t bsp_ble_mesh_comp = {
    .cid = BSP_BLE_MESH_CID,
    .elements = bsp_ble_mesh_elements,
    .element_count = 1,
};
static esp_ble_mesh_prov_t bsp_ble_mesh_prov = {
    .uuid = s_ble_mesh_uuid,
    .output_size = 0,
    .output_actions = 0,
};

static void bsp_ble_mesh_write_led(int on)
{
    if (s_ble_led_gpio >= 0) {
        gpio_set_level((gpio_num_t)s_ble_led_gpio, on ? 1 : 0);
    }
}

static void bsp_ble_mesh_prov_cb(esp_ble_mesh_prov_cb_event_t event, esp_ble_mesh_prov_cb_param_t *param)
{
    if (param == NULL) {
        return;
    }
    if (event == ESP_BLE_MESH_NODE_PROV_COMPLETE_EVT) {
        s_ble_net_idx = param->node_prov_complete.net_idx;
        s_ble_addr = param->node_prov_complete.addr;
        s_ble_provisioned = 1;
    } else if (event == ESP_BLE_MESH_NODE_PROV_RESET_EVT) {
        s_ble_provisioned = 0;
        s_ble_addr = 0;
        s_ble_net_idx = 0xFFFF;
        s_ble_app_idx = 0xFFFF;
    }
}

static void bsp_ble_mesh_cfg_server_cb(esp_ble_mesh_cfg_server_cb_event_t event, esp_ble_mesh_cfg_server_cb_param_t *param)
{
    if (param == NULL || event != ESP_BLE_MESH_CFG_SERVER_STATE_CHANGE_EVT) {
        return;
    }
    if (param->ctx.recv_op == ESP_BLE_MESH_MODEL_OP_APP_KEY_ADD) {
        s_ble_net_idx = param->value.state_change.appkey_add.net_idx;
        s_ble_app_idx = param->value.state_change.appkey_add.app_idx;
    } else if (param->ctx.recv_op == ESP_BLE_MESH_MODEL_OP_MODEL_APP_BIND) {
        uint16_t mid = param->value.state_change.mod_app_bind.model_id;
        if (param->value.state_change.mod_app_bind.company_id == 0xFFFF &&
            (mid == ESP_BLE_MESH_MODEL_ID_GEN_ONOFF_SRV || mid == ESP_BLE_MESH_MODEL_ID_GEN_ONOFF_CLI)) {
            s_ble_app_idx = param->value.state_change.mod_app_bind.app_idx;
        }
    }
}

static void bsp_ble_mesh_generic_server_cb(esp_ble_mesh_generic_server_cb_event_t event,
                                           esp_ble_mesh_generic_server_cb_param_t *param)
{
    if (param == NULL) {
        return;
    }
    if (event == ESP_BLE_MESH_GENERIC_SERVER_STATE_CHANGE_EVT) {
        if (param->ctx.recv_op == ESP_BLE_MESH_MODEL_OP_GEN_ONOFF_SET ||
            param->ctx.recv_op == ESP_BLE_MESH_MODEL_OP_GEN_ONOFF_SET_UNACK) {
            s_ble_onoff = param->value.state_change.onoff_set.onoff ? 1 : 0;
            s_ble_last_src = param->ctx.addr;
            s_ble_last_opcode = (uint32_t)param->ctx.recv_op;
            s_ble_rx_count++;
            bsp_ble_mesh_write_led(s_ble_onoff);
        }
    }
}

static void bsp_ble_mesh_generic_client_cb(esp_ble_mesh_generic_client_cb_event_t event,
                                           esp_ble_mesh_generic_client_cb_param_t *param)
{
    if (param == NULL) {
        return;
    }
    if (event == ESP_BLE_MESH_GENERIC_CLIENT_GET_STATE_EVT ||
        event == ESP_BLE_MESH_GENERIC_CLIENT_SET_STATE_EVT) {
        if (param->params != NULL &&
            (param->params->opcode == ESP_BLE_MESH_MODEL_OP_GEN_ONOFF_GET ||
             param->params->opcode == ESP_BLE_MESH_MODEL_OP_GEN_ONOFF_SET)) {
            s_ble_client_status = param->status_cb.onoff_status.present_onoff ? 1 : 0;
            s_ble_client_valid = 1;
            s_ble_rx_count++;
        }
    } else if (event == ESP_BLE_MESH_GENERIC_CLIENT_RECV_STATE_EVT) {
        s_ble_client_valid = 1;
        s_ble_rx_count++;
    }
}

int bsp_ble_mesh_init(int role, const char *device_name, int led_gpio, int relay, int ttl)
{
    if (s_ble_mesh_started) {
        return 1;
    }
    s_ble_role = (role < 0 || role > 2) ? 2 : role;
    s_ble_led_gpio = led_gpio;
    if (ttl < 1 || ttl > 127) {
        ttl = 7;
    }
    esp_err_t ret = nvs_flash_init();
    if (ret == ESP_ERR_NVS_NO_FREE_PAGES || ret == ESP_ERR_NVS_NEW_VERSION_FOUND) {
        nvs_flash_erase();
        ret = nvs_flash_init();
    }
    if (ret != ESP_OK) {
        return 0;
    }
    if (!s_ble_mesh_bt_ready) {
        (void)esp_bt_controller_mem_release(ESP_BT_MODE_CLASSIC_BT);
        esp_bt_controller_config_t bt_cfg = BT_CONTROLLER_INIT_CONFIG_DEFAULT();
        if (esp_bt_controller_init(&bt_cfg) != ESP_OK) {
            return 0;
        }
        if (esp_bt_controller_enable(ESP_BT_MODE_BLE) != ESP_OK) {
            return 0;
        }
        if (esp_bluedroid_init() != ESP_OK) {
            return 0;
        }
        if (esp_bluedroid_enable() != ESP_OK) {
            return 0;
        }
        const uint8_t *mac = esp_bt_dev_get_address();
        if (mac != NULL) {
            memcpy(s_ble_mesh_uuid, mac, 6);
            s_ble_mesh_uuid[6] = 0x54;
            s_ble_mesh_uuid[7] = 0x4C;
        }
        s_ble_mesh_bt_ready = true;
    }
    if (s_ble_led_gpio >= 0) {
        gpio_config_t io;
        memset(&io, 0, sizeof(io));
        io.mode = GPIO_MODE_OUTPUT;
        io.pin_bit_mask = 1ULL << (unsigned)s_ble_led_gpio;
        gpio_config(&io);
        gpio_set_level((gpio_num_t)s_ble_led_gpio, 0);
    }
    memset(&bsp_ble_mesh_cfg_server, 0, sizeof(bsp_ble_mesh_cfg_server));
    bsp_ble_mesh_cfg_server.relay = relay ? ESP_BLE_MESH_RELAY_ENABLED : ESP_BLE_MESH_RELAY_DISABLED;
    bsp_ble_mesh_cfg_server.beacon = ESP_BLE_MESH_BEACON_ENABLED;
#if defined(CONFIG_BLE_MESH_FRIEND)
    bsp_ble_mesh_cfg_server.friend_state = ESP_BLE_MESH_FRIEND_ENABLED;
#else
    bsp_ble_mesh_cfg_server.friend_state = ESP_BLE_MESH_FRIEND_NOT_SUPPORTED;
#endif
#if defined(CONFIG_BLE_MESH_GATT_PROXY_SERVER)
    bsp_ble_mesh_cfg_server.gatt_proxy = ESP_BLE_MESH_GATT_PROXY_ENABLED;
#else
    bsp_ble_mesh_cfg_server.gatt_proxy = ESP_BLE_MESH_GATT_PROXY_NOT_SUPPORTED;
#endif
    bsp_ble_mesh_cfg_server.default_ttl = (uint8_t)ttl;
    bsp_ble_mesh_cfg_server.net_transmit = ESP_BLE_MESH_TRANSMIT(2, 20);
    bsp_ble_mesh_cfg_server.relay_retransmit = ESP_BLE_MESH_TRANSMIT(2, 20);

    esp_ble_mesh_register_prov_callback(bsp_ble_mesh_prov_cb);
    esp_ble_mesh_register_config_server_callback(bsp_ble_mesh_cfg_server_cb);
    esp_ble_mesh_register_generic_server_callback(bsp_ble_mesh_generic_server_cb);
    esp_ble_mesh_register_generic_client_callback(bsp_ble_mesh_generic_client_cb);
    if (esp_ble_mesh_init(&bsp_ble_mesh_prov, &bsp_ble_mesh_comp) != ESP_OK) {
        return 0;
    }
    if (device_name != NULL && device_name[0] != '\0') {
        (void)esp_ble_mesh_set_unprovisioned_device_name(device_name);
    }
    if (esp_ble_mesh_node_prov_enable(ESP_BLE_MESH_PROV_ADV | ESP_BLE_MESH_PROV_GATT) != ESP_OK) {
        return 0;
    }
    s_ble_mesh_started = true;
    return 1;
}

int bsp_ble_mesh_server_set(int onoff, int publish)
{
    if (!s_ble_mesh_started || s_ble_role == 1) {
        return 0;
    }
    s_ble_onoff = onoff ? 1 : 0;
    bsp_ble_mesh_onoff_srv.state.onoff = (uint8_t)s_ble_onoff;
    bsp_ble_mesh_write_led(s_ble_onoff);
    if (publish) {
        if (!s_ble_provisioned) {
            return 0;
        }
        esp_err_t err = esp_ble_mesh_model_publish(&bsp_ble_mesh_root_models[1],
                                                   ESP_BLE_MESH_MODEL_OP_GEN_ONOFF_STATUS, 1,
                                                   &bsp_ble_mesh_onoff_srv.state.onoff, ROLE_NODE);
        if (err != ESP_OK) {
            return 0;
        }
        s_ble_tx_count++;
    }
    return 1;
}

int bsp_ble_mesh_client_set(int target, int onoff, int ack, int ttl)
{
    if (!s_ble_mesh_started || s_ble_role == 0 || !s_ble_provisioned) {
        return 0;
    }
    if (s_ble_app_idx == 0xFFFF || s_ble_net_idx == 0xFFFF || target <= 0) {
        return 0;
    }
    esp_ble_mesh_client_common_param_t common;
    esp_ble_mesh_generic_client_set_state_t set;
    memset(&common, 0, sizeof(common));
    memset(&set, 0, sizeof(set));
    common.opcode = ack ? ESP_BLE_MESH_MODEL_OP_GEN_ONOFF_SET : ESP_BLE_MESH_MODEL_OP_GEN_ONOFF_SET_UNACK;
    common.model = bsp_ble_mesh_onoff_cli.model;
    if (common.model == NULL) {
        return 0;
    }
    common.ctx.net_idx = s_ble_net_idx;
    common.ctx.app_idx = s_ble_app_idx;
    common.ctx.addr = (uint16_t)target;
    common.ctx.send_ttl = (uint8_t)((ttl > 0 && ttl < 128) ? ttl : 7);
    common.msg_timeout = 0;
#if ESP_IDF_VERSION < ESP_IDF_VERSION_VAL(5, 2, 0)
    common.msg_role = ROLE_NODE;
#endif
    set.onoff_set.op_en = false;
    set.onoff_set.onoff = onoff ? 1 : 0;
    set.onoff_set.tid = s_ble_tid++;
    if (esp_ble_mesh_generic_client_set_state(&common, &set) != ESP_OK) {
        return 0;
    }
    s_ble_tx_count++;
    return 1;
}

int bsp_ble_mesh_read(int field)
{
    switch (field) {
    case 0: return s_ble_provisioned;
    case 1: return (int)s_ble_addr;
    case 2: return (int)s_ble_net_idx;
    case 3: return (int)s_ble_app_idx;
    case 4: return s_ble_onoff;
    case 5: return (int)s_ble_last_src;
    case 6: return (int)s_ble_last_opcode;
    case 7: return s_ble_rx_count;
    case 8: return s_ble_tx_count;
    case 9: return s_ble_client_status;
    case 10: return s_ble_client_valid;
    default: return 0;
    }
}
#else
int bsp_ble_mesh_init(int role, const char *device_name, int led_gpio, int relay, int ttl)
{
    (void)role; (void)device_name; (void)led_gpio; (void)relay; (void)ttl;
    return 0;
}
int bsp_ble_mesh_server_set(int onoff, int publish) { (void)onoff; (void)publish; return 0; }
int bsp_ble_mesh_client_set(int target, int onoff, int ack, int ttl)
{
    (void)target; (void)onoff; (void)ack; (void)ttl;
    return 0;
}
int bsp_ble_mesh_read(int field) { (void)field; return 0; }
#endif /* BSP_USES_BLE_MESH && CONFIG_BLE_MESH */
`
