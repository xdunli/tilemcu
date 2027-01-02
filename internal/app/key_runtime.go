//go:build !js

package app

// tileKeyRuntimeSource 是独立按键 / 矩阵键盘的可移植单文件运行时。
// 只依赖 tile_hal.h 中的 GPIO 与毫秒时基接口，真实 STM32/CMSIS/RISC-V 导出时
// 会随 renamePortableSymbols 自动改名为 bsp_key.c 并调用 bsp_gpio_*。
const tileKeyRuntimeSource = `/* TileMCU 按键与矩阵键盘运行时（非阻塞扫描、软件消抖、短按/长按/双击/组合键） */
#include "tile_hal.h"
#include <string.h>

#define TILE_KEY_MAX 8
#define TILE_KEYPAD_MAX_PINS 4

#ifdef __C51__
#define TILE_KEY_MEM xdata
#else
#define TILE_KEY_MEM
#endif

typedef struct {
    const char *pin;
    unsigned char configured;
    unsigned char active_high;
    unsigned char raw_pressed;
    unsigned char stable_pressed;
    unsigned char long_sent;
    unsigned char pending_click;
    unsigned char pending_second;
    unsigned char event;
    unsigned char queue[8];
    unsigned char q_head;
    unsigned char q_tail;
    unsigned char q_count;
    unsigned debounce_ms;
    unsigned long_ms;
    unsigned double_ms;
    unsigned long raw_since;
    unsigned long press_since;
    unsigned long release_since;
    unsigned long last_click_ms;
    unsigned long click_count;
} tile_key_state_t;

static tile_key_state_t TILE_KEY_MEM g_tile_keys[TILE_KEY_MAX];

typedef struct {
    unsigned char configured;
    unsigned char active_high;
    unsigned char rows;
    unsigned char cols;
    unsigned char raw_key;
    unsigned char stable_key;
    unsigned char press_key;
    unsigned char event_key;
    unsigned char pending_key;
    unsigned char long_sent;
    unsigned char pending_click;
    unsigned char pending_second;
    unsigned char event;
    unsigned debounce_ms;
    unsigned long_ms;
    unsigned double_ms;
    unsigned long raw_since;
    unsigned long press_since;
    unsigned long release_since;
    unsigned long last_click_ms;
    unsigned long click_count;
    char row_pins[TILE_KEYPAD_MAX_PINS][8];
    char col_pins[TILE_KEYPAD_MAX_PINS][8];
} tile_keypad_state_t;

static tile_keypad_state_t TILE_KEY_MEM g_tile_keypad;

static unsigned long tile_key_elapsed(unsigned long now, unsigned long then)
{
    return (unsigned long)(now - then);
}

void tile_key_scan(void);
void tile_keypad_scan(void);

static int tile_key_is_pressed(const tile_key_state_t *k)
{
    int level = tile_gpio_read(k->pin) ? 1 : 0;
    return k->active_high ? (level == 1) : (level == 0);
}

static int tile_key_parse_index(const char *keys, int *out, int max_out)
{
    int count = 0;
    const char *p = keys;
    if (!p) return 0;
    while (*p && count < max_out) {
        while (*p == ' ' || *p == ',' || *p == ';' || *p == '\t') p++;
        if (!*p) break;
        if (*p >= '0' && *p <= '9') {
            int v = 0;
            while (*p >= '0' && *p <= '9') {
                v = v * 10 + (*p - '0');
                p++;
            }
            out[count++] = v;
        } else {
            return 0;
        }
    }
    return count;
}

static int tile_key_split_pins(const char *spec, char out[][8], int max_pins)
{
    int count = 0;
    const char *p = spec;
    if (!p) return 0;
    while (*p && count < max_pins) {
        int n = 0;
        while (*p == ' ' || *p == ',' || *p == ';' || *p == '\t') p++;
        if (!*p) break;
        while (*p && *p != ',' && *p != ';' && *p != ' ' && *p != '\t' && n < 7) {
            out[count][n++] = *p++;
        }
        out[count][n] = '\0';
        while (*p && *p != ',' && *p != ';') p++;
        if (n > 0) count++;
    }
    return count;
}

void tile_key_init(int index, const char *pin, int active_high, int pull_mode,
                   unsigned debounce_ms, unsigned long_ms, unsigned double_ms)
{
    tile_key_state_t *k;
    unsigned long now;
    if (index < 0 || index >= TILE_KEY_MAX) return;
    k = &g_tile_keys[index];
    memset(k, 0, sizeof(*k));
    k->pin = (pin && pin[0]) ? pin : "PA0";
    k->configured = 1;
    k->active_high = active_high ? 1 : 0;
    k->debounce_ms = debounce_ms ? debounce_ms : 20U;
    k->long_ms = long_ms ? long_ms : 800U;
    k->double_ms = double_ms;
    tile_gpio_init(k->pin, pull_mode == 1 ? TILE_GPIO_IN_PULLDOWN :
                           (pull_mode == 2 ? TILE_GPIO_IN_FLOATING : TILE_GPIO_IN_PULLUP));
    now = (unsigned long)tile_millis();
    k->raw_since = now;
    k->press_since = now;
    k->release_since = now;
#ifndef __C51__
    tile_background_register(tile_key_scan);
#endif
}

static void tile_key_emit(tile_key_state_t *k, int event)
{
    k->event = (unsigned char)event;
    if (k->q_count < 8U) {
        k->queue[k->q_tail] = (unsigned char)event;
        k->q_tail = (unsigned char)((k->q_tail + 1U) & 7U);
        k->q_count++;
    }
}

static void tile_key_scan_one(tile_key_state_t *k, unsigned long now)
{
    int pressed;
    unsigned long held;
    if (!k->configured) return;
    pressed = tile_key_is_pressed(k);
    if ((unsigned char)pressed != k->raw_pressed) {
        k->raw_pressed = (unsigned char)pressed;
        k->raw_since = now;
    }
    if (k->raw_pressed != k->stable_pressed &&
        tile_key_elapsed(now, k->raw_since) >= (unsigned long)k->debounce_ms) {
        k->stable_pressed = k->raw_pressed;
        if (k->stable_pressed) {
            k->press_since = now;
            k->long_sent = 0;
            k->click_count++;
            if (k->pending_click && k->double_ms > 0 &&
                tile_key_elapsed(now, k->release_since) <= (unsigned long)k->double_ms) {
                k->pending_second = 1;
            } else {
                k->pending_click = 0;
                k->pending_second = 0;
            }
            tile_key_emit(k, TILE_KEY_EVENT_DOWN);
        } else {
            held = tile_key_elapsed(now, k->press_since);
            k->last_click_ms = held;
            k->release_since = now;
            if (held >= (unsigned long)k->long_ms) {
                k->pending_click = 0;
                k->pending_second = 0;
                tile_key_emit(k, TILE_KEY_EVENT_UP);
            } else if (k->pending_second) {
                k->pending_click = 0;
                k->pending_second = 0;
                tile_key_emit(k, TILE_KEY_EVENT_DOUBLE);
            } else if (k->double_ms > 0) {
                k->pending_click = 1;
                k->pending_second = 0;
                tile_key_emit(k, TILE_KEY_EVENT_UP);
            } else {
                k->pending_click = 0;
                k->pending_second = 0;
                tile_key_emit(k, TILE_KEY_EVENT_SHORT);
            }
        }
    }
    if (k->stable_pressed && !k->long_sent && k->long_ms > 0 &&
        tile_key_elapsed(now, k->press_since) >= (unsigned long)k->long_ms) {
        k->long_sent = 1;
        k->pending_click = 0;
        k->pending_second = 0;
        tile_key_emit(k, TILE_KEY_EVENT_LONG);
    }
    if (!k->stable_pressed && k->pending_click && !k->pending_second &&
        tile_key_elapsed(now, k->release_since) >= (unsigned long)k->double_ms) {
        k->pending_click = 0;
        tile_key_emit(k, TILE_KEY_EVENT_SHORT);
    }
}

static int tile_keypad_read_raw(const tile_keypad_state_t *p)
{
    int r, c, i, key = 0;
    int inactive = p->active_high ? 0 : 1;
    int active = p->active_high ? 1 : 0;
    volatile unsigned spin;
    for (r = 0; r < (int)p->rows; r++) {
        for (i = 0; i < (int)p->rows; i++) tile_gpio_write(p->row_pins[i], inactive);
        tile_gpio_write(p->row_pins[r], active);
        for (spin = 0; spin < 12U; spin++) { }
        for (c = 0; c < (int)p->cols; c++) {
            int level = tile_gpio_read(p->col_pins[c]) ? 1 : 0;
            if ((p->active_high && level) || (!p->active_high && !level)) {
                key = r * (int)p->cols + c + 1;
                break;
            }
        }
        if (key != 0) break;
    }
    for (i = 0; i < (int)p->rows; i++) tile_gpio_write(p->row_pins[i], inactive);
    return key;
}

void tile_keypad_init(const char *rows, const char *cols, int active_high,
                      unsigned debounce_ms, unsigned long_ms, unsigned double_ms)
{
    tile_keypad_state_t *p = &g_tile_keypad;
    int r, c;
    unsigned long now;
    memset(p, 0, sizeof(*p));
    p->rows = (unsigned char)tile_key_split_pins(rows, p->row_pins, TILE_KEYPAD_MAX_PINS);
    p->cols = (unsigned char)tile_key_split_pins(cols, p->col_pins, TILE_KEYPAD_MAX_PINS);
    if (p->rows == 0 || p->cols == 0) {
        p->configured = 0;
        return;
    }
    p->configured = 1;
    p->active_high = active_high ? 1 : 0;
    p->debounce_ms = debounce_ms ? debounce_ms : 20U;
    p->long_ms = long_ms ? long_ms : 800U;
    p->double_ms = double_ms;
    for (r = 0; r < (int)p->rows; r++) {
        tile_gpio_write(p->row_pins[r], p->active_high ? 0 : 1);
        tile_gpio_init(p->row_pins[r], TILE_GPIO_OUT_PP);
        tile_gpio_write(p->row_pins[r], p->active_high ? 0 : 1);
    }
    for (c = 0; c < (int)p->cols; c++) {
        tile_gpio_init(p->col_pins[c], p->active_high ? TILE_GPIO_IN_PULLDOWN : TILE_GPIO_IN_PULLUP);
    }
    now = (unsigned long)tile_millis();
    p->raw_since = now;
    p->press_since = now;
    p->release_since = now;
#ifndef __C51__
    tile_background_register(tile_keypad_scan);
#endif
}

static void tile_keypad_press(tile_keypad_state_t *p, unsigned char key, unsigned long now)
{
    p->press_key = key;
    p->press_since = now;
    p->long_sent = 0;
    p->event_key = key;
    p->click_count++;
    if (p->pending_click && p->pending_key == key && p->double_ms > 0 &&
        tile_key_elapsed(now, p->release_since) <= (unsigned long)p->double_ms) {
        p->pending_second = 1;
    } else {
        p->pending_click = 0;
        p->pending_second = 0;
    }
    p->event = TILE_KEY_EVENT_DOWN;
}

static void tile_keypad_release(tile_keypad_state_t *p, unsigned char key, unsigned long now)
{
    unsigned long held = tile_key_elapsed(now, p->press_since);
    p->last_click_ms = held;
    p->release_since = now;
    p->event_key = key;
    if (held >= (unsigned long)p->long_ms) {
        p->pending_click = 0;
        p->pending_second = 0;
        p->event = TILE_KEY_EVENT_UP;
    } else if (p->pending_second && p->pending_key == key) {
        p->pending_click = 0;
        p->pending_second = 0;
        p->event = TILE_KEY_EVENT_DOUBLE;
    } else if (p->double_ms > 0) {
        p->pending_click = 1;
        p->pending_second = 0;
        p->pending_key = key;
        p->event = TILE_KEY_EVENT_UP;
    } else {
        p->pending_click = 0;
        p->pending_second = 0;
        p->event = TILE_KEY_EVENT_SHORT;
    }
}

static void tile_keypad_scan_one(unsigned long now)
{
    tile_keypad_state_t *p = &g_tile_keypad;
    int raw;
    if (!p->configured) return;
    raw = tile_keypad_read_raw(p);
    if ((unsigned char)raw != p->raw_key) {
        p->raw_key = (unsigned char)raw;
        p->raw_since = now;
    }
    if (p->raw_key != p->stable_key &&
        tile_key_elapsed(now, p->raw_since) >= (unsigned long)p->debounce_ms) {
        unsigned char old_key = p->stable_key;
        p->stable_key = p->raw_key;
        if (old_key != 0) tile_keypad_release(p, old_key, now);
        if (p->stable_key != 0) tile_keypad_press(p, p->stable_key, now);
    }
    if (p->stable_key != 0 && !p->long_sent && p->long_ms > 0 &&
        tile_key_elapsed(now, p->press_since) >= (unsigned long)p->long_ms) {
        p->long_sent = 1;
        p->pending_click = 0;
        p->pending_second = 0;
        p->event_key = p->stable_key;
        p->event = TILE_KEY_EVENT_LONG;
    }
    if (p->stable_key == 0 && p->pending_click && !p->pending_second &&
        tile_key_elapsed(now, p->release_since) >= (unsigned long)p->double_ms) {
        p->pending_click = 0;
        p->event_key = p->pending_key;
        p->event = TILE_KEY_EVENT_SHORT;
    }
}

void tile_key_scan(void)
{
    unsigned long now = (unsigned long)tile_millis();
    int i;
    for (i = 0; i < TILE_KEY_MAX; i++) tile_key_scan_one(&g_tile_keys[i], now);
    tile_keypad_scan_one(now);
}

void tile_keypad_scan(void)
{
    tile_keypad_scan_one((unsigned long)tile_millis());
}

int tile_key_read(int index)
{
    if (index < 0 || index >= TILE_KEY_MAX) return 0;
    tile_key_scan();
    return g_tile_keys[index].configured && g_tile_keys[index].stable_pressed ? 1 : 0;
}

int tile_key_event(int index)
{
    tile_key_state_t *k;
    int ev;
    if (index < 0 || index >= TILE_KEY_MAX) return TILE_KEY_EVENT_NONE;
    tile_key_scan();
    k = &g_tile_keys[index];
    if (!k->configured) return TILE_KEY_EVENT_NONE;
    if (k->q_count > 0U) {
        ev = (int)k->queue[k->q_head];
        k->q_head = (unsigned char)((k->q_head + 1U) & 7U);
        k->q_count--;
    } else {
        ev = TILE_KEY_EVENT_NONE;
    }
    k->event = TILE_KEY_EVENT_NONE;
    return ev;
}

int tile_key_hold_ms(int index)
{
    unsigned long now;
    if (index < 0 || index >= TILE_KEY_MAX) return 0;
    tile_key_scan();
    if (!g_tile_keys[index].configured || !g_tile_keys[index].stable_pressed) return 0;
    now = (unsigned long)tile_millis();
    return (int)tile_key_elapsed(now, g_tile_keys[index].press_since);
}

int tile_key_last_ms(int index)
{
    if (index < 0 || index >= TILE_KEY_MAX) return 0;
    tile_key_scan();
    return (int)g_tile_keys[index].last_click_ms;
}

int tile_key_click_count(int index)
{
    if (index < 0 || index >= TILE_KEY_MAX) return 0;
    tile_key_scan();
    return (int)g_tile_keys[index].click_count;
}

int tile_key_combo(const char *keys)
{
    int list[TILE_KEY_MAX];
    int count, i;
    tile_key_scan();
    count = tile_key_parse_index(keys, list, TILE_KEY_MAX);
    if (count <= 0) return 0;
    for (i = 0; i < count; i++) {
        int idx = list[i];
        if (idx < 0 || idx >= TILE_KEY_MAX) return 0;
        if (!g_tile_keys[idx].configured || !g_tile_keys[idx].stable_pressed) return 0;
    }
    return 1;
}

int tile_keypad_metric(int metric)
{
    tile_keypad_state_t *p = &g_tile_keypad;
    int ev;
    unsigned long now;
    tile_keypad_scan();
    if (!p->configured) return 0;
    switch (metric) {
    case 0:
        return (int)p->stable_key;
    case 1:
        ev = (int)p->event;
        p->event = TILE_KEY_EVENT_NONE;
        return ev;
    case 2:
        return (int)p->event_key;
    case 3:
        if (p->stable_key == 0) return 0;
        now = (unsigned long)tile_millis();
        return (int)tile_key_elapsed(now, p->press_since);
    case 4:
        return (int)p->click_count;
    case 5:
        return (int)p->last_click_ms;
    default:
        return 0;
    }
}
`
