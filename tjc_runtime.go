//go:build !js

package main

// tileTJCRuntimeSource implements the TJC (陶晶驰) USART HMI command protocol.
// Every command is terminated by three raw 0xFF bytes; tile_uart_send_bytes is
// used instead of a C string so the terminator cannot be altered by encoding.
const tileTJCRuntimeSource = `/* TileMCU - TJC / USART HMI serial screen helpers */
#include "tile_hal.h"
#include <stdio.h>
#include <string.h>

static void tile_tjc_send_end(const char *instance, const char *data, int len)
{
    static const uint8_t tail[3] = { 0xFF, 0xFF, 0xFF };
    if (!instance) return;
    if (data && len > 0) tile_uart_send_bytes(instance, (const uint8_t *)data, len);
    tile_uart_send_bytes(instance, tail, 3);
}

void tile_tjc_text(const char *instance, const char *obj, const char *text)
{
    char buf[192];
    char esc[128];
    const char *t = text ? text : "";
    const char *name = (obj && obj[0]) ? obj : "t0";
    int o = 0, n = 0;
    while (*t && o < (int)sizeof(esc) - 3) {
        if (*t == '"' || *t == '\\') esc[o++] = '\\';
        esc[o++] = *t++;
    }
    esc[o] = '\0';
    n = snprintf(buf, sizeof(buf), "%s.txt=\"%s\"", name, esc);
    if (n < 0) return;
    if (n >= (int)sizeof(buf)) n = (int)sizeof(buf) - 1;
    tile_tjc_send_end(instance, buf, n);
}

void tile_tjc_num(const char *instance, const char *obj, int value)
{
    char buf[64];
    const char *name = (obj && obj[0]) ? obj : "n0";
    int n = snprintf(buf, sizeof(buf), "%s.val=%d", name, value);
    if (n < 0) return;
    if (n >= (int)sizeof(buf)) n = (int)sizeof(buf) - 1;
    tile_tjc_send_end(instance, buf, n);
}

void tile_tjc_pic(const char *instance, const char *obj, int pic)
{
    char buf[64];
    const char *name = (obj && obj[0]) ? obj : "p0";
    int n = snprintf(buf, sizeof(buf), "%s.pic=%d", name, pic);
    if (n < 0) return;
    if (n >= (int)sizeof(buf)) n = (int)sizeof(buf) - 1;
    tile_tjc_send_end(instance, buf, n);
}

void tile_tjc_cmd(const char *instance, const char *cmd)
{
    if (!cmd) return;
    tile_tjc_send_end(instance, cmd, (int)strlen(cmd));
}
`
