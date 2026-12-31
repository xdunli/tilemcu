//go:build !js

package main

// tileVisionRuntimeSource provides a portable UART frame parser for the
// MaixCam monocular-ranging protocol:
//
//	$D:<distance_cm_x100>,W:<pixel_width>,H:<pixel_height>#\r\n
//
// It keeps the partial frame in static state so bytes may arrive across
// multiple calls / loop iterations. It only consumes one byte per call from
// tile_uart_recv(), which works with both the STM32 polling BSP and the host
// simulation stub.
const tileVisionRuntimeSource = `/* TileMCU - MaixCam monocular ranging frame parser */
#include "tile_hal.h"
#include <stdio.h>
#include <string.h>

#define TILE_VISION_RANGE_BUF 96

static char tile_vision_range_buf[TILE_VISION_RANGE_BUF];
static int tile_vision_range_len = 0;
static int tile_vision_range_active = 0;

void tile_vision_range_reset(void)
{
    tile_vision_range_len = 0;
    tile_vision_range_active = 0;
    tile_vision_range_buf[0] = '\0';
}

static int tile_vision_range_parse(const char *frame, int *dist_x100, int *width, int *height)
{
    int d = 0, w = 0, h = 0, pos = 0;
    if (!frame || !dist_x100 || !width || !height) return 0;
    if (sscanf(frame, "$D:%d,W:%d,H:%d%n", &d, &w, &h, &pos) != 3) return 0;
    if (frame[pos] != '\0') return 0;
    if (d <= 0 || w <= 0 || h <= 0) return 0;
    if (d > 1000000 || w > 4096 || h > 4096) return 0;
    *dist_x100 = d;
    *width = w;
    *height = h;
    return 1;
}

int tile_vision_range_poll(const char *instance, int *dist_x100, int *width, int *height)
{
    uint8_t b = 0;
    if (!instance || !dist_x100 || !width || !height) return 0;

    while (tile_uart_recv(instance, &b, 1) == 1) {
        char c = (char)b;
        if (c == '$') {
            tile_vision_range_active = 1;
            tile_vision_range_len = 0;
            tile_vision_range_buf[tile_vision_range_len++] = c;
            continue;
        }
        if (!tile_vision_range_active) continue;
        if (c == '\r' || c == '\n') continue;
        if (c == '#') {
            tile_vision_range_buf[tile_vision_range_len] = '\0';
            tile_vision_range_active = 0;
            tile_vision_range_len = 0;
            if (tile_vision_range_parse(tile_vision_range_buf, dist_x100, width, height)) {
                return 1;
            }
            continue;
        }
        if (tile_vision_range_len < TILE_VISION_RANGE_BUF - 1) {
            tile_vision_range_buf[tile_vision_range_len++] = c;
        } else {
            tile_vision_range_active = 0;
            tile_vision_range_len = 0;
        }
    }
    return 0;
}
`
