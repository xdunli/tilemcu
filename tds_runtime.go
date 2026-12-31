//go:build !js

package main

// tileTDSRuntimeSource provides the native runtime for the dual-channel UART
// TDS sensor used by the "冠拓电子 双路 TDS + YW01 液位" reference project.
//
// Request command: A0 00 00 00 00 A0
// Response frame (11 bytes):
//
//	[0] 0xAA
//	[1..2] TDS1 (big-endian, ppm)
//	[3..4] TDS2 (big-endian, ppm)
//	[5] reserved
//	[6] 0xAB
//	[7..8] TEMP1 (big-endian, value x100, e.g. 2500 = 25.00 C)
//	[9..10] TEMP2 (big-endian, value x100)
//
// The parser keeps a sliding buffer so split frames, back-to-back frames and
// invalid frames followed by a valid frame are all handled correctly.
const tileTDSRuntimeSource = `/* TileMCU - dual-channel UART TDS sensor runtime */
#include "tile_hal.h"
#include <string.h>

#define TILE_TDS_FRAME_LEN 11
#define TILE_TDS_HEAD 0xAA
#define TILE_TDS_MID 0xAB

void tile_tds_dual_send(const char *instance)
{
    static const uint8_t cmd[6] = {0xA0, 0x00, 0x00, 0x00, 0x00, 0xA0};
    if (instance) tile_uart_send_bytes(instance, cmd, 6);
}

int tile_tds_dual_poll(const char *instance, int *tds1, int *tds2, int *temp1, int *temp2)
{
    static uint8_t buf[TILE_TDS_FRAME_LEN];
    static int len = 0;
    uint8_t b = 0;
    int got = 0;
    int i, pos;

    if (!instance) return 0;
    while (tile_uart_recv(instance, &b, 1) == 1) {
        if (len == 0) {
            if (b == TILE_TDS_HEAD) {
                buf[0] = b;
                len = 1;
            }
            continue;
        }
        buf[len++] = b;
        if (len < TILE_TDS_FRAME_LEN) continue;

        if (buf[0] == TILE_TDS_HEAD && buf[6] == TILE_TDS_MID) {
            if (tds1) *tds1 = (int)buf[1] * 256 + (int)buf[2];
            if (tds2) *tds2 = (int)buf[3] * 256 + (int)buf[4];
            if (temp1) *temp1 = (int)buf[7] * 256 + (int)buf[8];
            if (temp2) *temp2 = (int)buf[9] * 256 + (int)buf[10];
            got = 1;
            len = 0;
        } else {
            pos = -1;
            for (i = 1; i < TILE_TDS_FRAME_LEN; ++i) {
                if (buf[i] == TILE_TDS_HEAD) {
                    pos = i;
                    break;
                }
            }
            if (pos > 0) {
                memmove(buf, buf + pos, (size_t)(TILE_TDS_FRAME_LEN - pos));
                len = TILE_TDS_FRAME_LEN - pos;
            } else {
                len = 0;
            }
        }
    }
    return got;
}
`
