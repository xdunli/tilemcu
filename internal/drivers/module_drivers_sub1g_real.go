//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"strconv"
	"strings"
	"tilemcu/internal/catalog"
)

// sub1gDefaultFreqHz extracts a leading MHz frequency from a module's catalog
// Frequency field (e.g. "433", "490", "470.5") and returns it in Hz, clamped
// to [minHz, maxHz]; otherwise returns fallback.
func sub1gDefaultFreqHz(m catalog.ModuleSpec, fallback, minHz, maxHz uint64) uint64 {
	s := strings.TrimSpace(m.Frequency)
	var whole, frac uint64
	var fracDigits uint64
	seenDot := false
	any := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			any = true
			if !seenDot {
				whole = whole*10 + uint64(c-'0')
			} else if fracDigits < 3 {
				frac = frac*10 + uint64(c-'0')
				fracDigits++
			}
		} else if c == '.' && !seenDot {
			seenDot = true
		} else {
			break
		}
	}
	if !any || whole < 100 || whole > 1200 {
		return fallback
	}
	for fracDigits < 3 {
		frac *= 10
		fracDigits++
	}
	hz := whole*1000000 + frac*1000
	if hz < minHz || hz > maxHz {
		return fallback
	}
	return hz
}

// writeSi446xRealDriver ports the real Silicon Labs EZRadioPRO command API
// (AN633, Si446x API command reference) with a complete WDS-generated
// 433 MHz register configuration table. Si4432/Si4430/Si4431 stay on the legacy
// register-bank branch because they are not command-API compatible.
func writeSi446xRealDriver(b *strings.Builder, m catalog.ModuleSpec, p string) {
	if HasChipToken(m, "SI4432", "SI4430", "SI4431") {
		writeSi446xDriver(b, m, p)
		return
	}
	tpl(b, `/* __NAME__: Silicon Labs __CHIP__ EZRadioPRO command-API SPI driver.
 * Commands/frames follow Silicon Labs AN633 and the Si446x API command
 * reference; the 433 MHz radio configuration table is a WDS-generated
 * property/command sequence for a 30 MHz crystal, GFSK, variable-length
 * packets with CRC (ported via community library ZakKemble/Si446x, GPLv3,
 * compatible with this AGPLv3 project). FREQ= tunes 350-525 MHz using the
 * datasheet fractional-N formula with outdiv=8; other bands need a matching
 * WDS configuration table. */
#include <stdio.h>
#include <string.h>
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static const char *__P__g_rst = "PB1";
static int __P__g_freq_khz = __FREQKHZ__;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
enum {
    __P__CMD_PART_INFO=0x01, __P__CMD_POWER_UP=0x02, __P__CMD_SET_PROPERTY=0x11,
    __P__CMD_FIFO_INFO=0x15, __P__CMD_GET_INT_STATUS=0x20, __P__CMD_START_TX=0x31,
    __P__CMD_START_RX=0x32, __P__CMD_CHANGE_STATE=0x34, __P__CMD_READ_CMD_BUFFER=0x44,
    __P__CMD_WRITE_TX_FIFO=0x66, __P__CMD_READ_RX_FIFO=0x77,
    __P__STATE_READY=0x03, __P__STATE_SLEEP=0x01
};
/* WDS-generated configuration blocks: each block is [length][cmd/args...]. */
static const uint8_t __P__cfg[] = {
0x07,0x02,0x01,0x00,0x01,0xC9,0xC3,0x80,0x08,0x13,0x41,0x41,0x21,0x20,0x67,0x4B,0x00,
0x08,0x11,0x00,0x04,0x00,0x52,0x00,0x18,0x30,0x10,0x11,0x20,0x0C,0x00,0x03,0x00,0x07,0x02,0x71,0x00,0x05,0xC9,0xC3,0x80,0x00,0x00,0x05,0x11,0x20,0x01,0x0C,0x46,0x10,0x11,
0x20,0x0C,0x1C,0x80,0x00,0xB0,0x10,0x0C,0xE8,0x00,0x4E,0x06,0x8D,0xB9,0x00,0x0E,0x11,
0x20,0x0A,0x28,0x00,0x02,0xC0,0x08,0x00,0x12,0xC6,0xD4,0x01,0x5C,0x0F,0x11,0x20,0x0B,
0x39,0x11,0x11,0x80,0x1A,0x20,0x00,0x00,0x28,0x0C,0xA4,0x23,0x0D,0x11,0x20,0x09,0x45,
0x03,0x00,0x85,0x01,0x00,0xFF,0x06,0x09,0x10,0x06,0x11,0x20,0x02,0x50,0x94,0x0A,0x06,
0x11,0x20,0x02,0x54,0x03,0x07,0x09,0x11,0x20,0x05,0x5B,0x40,0x04,0x04,0x78,0x20,0x10,
0x11,0x21,0x0C,0x00,0x7E,0x64,0x1B,0xBA,0x58,0x0B,0xDD,0xCE,0xD6,0xE6,0xF6,0x00,0x10,
0x11,0x21,0x0C,0x0C,0x03,0x03,0x15,0xF0,0x3F,0x00,0x7E,0x64,0x1B,0xBA,0x58,0x0B,0x0F,
0x11,0x21,0x0B,0x18,0xDD,0xCE,0xD6,0xE6,0xF6,0x00,0x03,0x03,0x15,0xF0,0x3F,0x05,0x11,
0x22,0x01,0x03,0x1D,0x0C,0x11,0x40,0x08,0x00,0x37,0x09,0x00,0x00,0x44,0x44,0x20,0xFE,
0x08,0x32,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x05,0x17,0x56,0x10,0xCA,0xF0,0x05,0x17,
0x13,0x10,0xCA,0xF0,0x08,0x11,0x01,0x04,0x00,0x07,0x18,0x00,0x00,0x07,0x11,0x02,0x03,
0x00,0x0A,0x09,0x00,0x05,0x11,0x10,0x01,0x04,0x31,0x08,0x11,0x11,0x04,0x01,0xB4,0x2B,
0x00,0x00,0x0E,0x11,0x12,0x0A,0x00,0x04,0x01,0x08,0xFF,0xFF,0x20,0x00,0x00,0x2A,0x01,
0x0B,0x11,0x12,0x07,0x0E,0x01,0x06,0xAA,0x00,0x80,0x02,0x2A,0x0E,0x11,0x20,0x0A,0x03,
0x1E,0x84,0x80,0x09,0xC9,0xC3,0x80,0x00,0x0D,0xA7,0x0F,0x11,0x20,0x0B,0x1E,0x10,0x20,
0x00,0xE8,0x00,0x4B,0x06,0xD3,0xA0,0x06,0xD4,0x0D,0x11,0x20,0x09,0x2A,0x00,0x00,0x00,
0x23,0xC6,0xD4,0x00,0xA9,0xE0,0x09,0x11,0x20,0x05,0x39,0x10,0x10,0x80,0x1A,0x40,0x0C,
0x11,0x20,0x08,0x46,0x01,0x15,0x02,0x00,0x80,0x06,0x02,0x18,0x05,0x11,0x20,0x01,0x50,
0x84,0x05,0x11,0x20,0x01,0x54,0x04,0x05,0x11,0x20,0x01,0x5D,0x08,0x10,0x11,0x21,0x0C,
0x00,0xA2,0x81,0x26,0xAF,0x3F,0xEE,0xC8,0xC7,0xDB,0xF2,0x02,0x08,0x10,0x11,0x21,0x0C,
0x0C,0x07,0x03,0x15,0xFC,0x0F,0x00,0xA2,0x81,0x26,0xAF,0x3F,0xEE,0x0F,0x11,0x21,0x0B,
0x18,0xC8,0xC7,0xDB,0xF2,0x02,0x08,0x07,0x03,0x15,0xFC,0x0F,0x0A,0x11,0x23,0x06,0x00,
0x34,0x04,0x0B,0x04,0x07,0x70,0x08,0x11,0x40,0x04,0x00,0x38,0x0D,0xDD,0xDD
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
static int __P__WaitResp(uint8_t *out, int out_len, int timeout_ms)
{
    int guard = timeout_ms * 32 + 64;
    int i;
    while (guard-- > 0) {
        uint8_t cts;
        __P__Cs(0);
        (void)__P__Xfer(__P__CMD_READ_CMD_BUFFER);
        cts = __P__Xfer(0xFF);
        if (cts == 0xFFu) {
            for (i = 0; i < out_len; ++i) {
                uint8_t v = __P__Xfer(0xFF);
                if (out) out[i] = v;
            }
            __P__Cs(1);
            return 1;
        }
        __P__Cs(1);
        for (i = 0; i < 64; ++i) { (void)i; }
    }
    return 0;
}
static int __P__ApiCmd(const uint8_t *cmd, int len, uint8_t *out, int out_len)
{
    int i;
    if (!cmd || len <= 0) return 0;
    if (!__P__WaitResp(NULL, 0, 50)) return 0;
    __P__Cs(0);
    for (i = 0; i < len; ++i) (void)__P__Xfer(cmd[i]);
    __P__Cs(1);
    if (out && out_len > 0) return __P__WaitResp(out, out_len, 150);
    if (cmd[0] == 0x17u) return __P__WaitResp(NULL, 0, 500); /* IRCAL */
    return 1;
}
static int __P__SetProp(uint8_t group, uint8_t start, const uint8_t *vals, int n)
{
    uint8_t cmd[16];
    int i;
    if (!vals || n <= 0 || n > 12) return 0;
    cmd[0] = __P__CMD_SET_PROPERTY;
    cmd[1] = group;
    cmd[2] = (uint8_t)n;
    cmd[3] = start;
    for (i = 0; i < n; ++i) cmd[4 + i] = vals[i];
    return __P__ApiCmd(cmd, 4 + n, NULL, 0);
}
static int __P__GetIntStatus(uint8_t *buf)
{
    uint8_t cmd[4];
    cmd[0] = __P__CMD_GET_INT_STATUS; cmd[1] = 0; cmd[2] = 0; cmd[3] = 0;
    return __P__ApiCmd(cmd, 4, buf, 8);
}
static void __P__StartRx(void)
{
    uint8_t cmd[8];
    uint8_t st[8];
    cmd[0] = __P__CMD_CHANGE_STATE; cmd[1] = __P__STATE_READY;
    (void)__P__ApiCmd(cmd, 2, NULL, 0);
    cmd[0] = __P__CMD_FIFO_INFO; cmd[1] = 0x03; /* clear RX+TX FIFO */
    (void)__P__ApiCmd(cmd, 2, NULL, 0);
    (void)__P__GetIntStatus(st);
    cmd[0] = __P__CMD_START_RX; cmd[1] = 0x00; cmd[2] = 0x00; cmd[3] = 0x00;
    cmd[4] = 0x00; cmd[5] = 0x00; cmd[6] = __P__STATE_READY; cmd[7] = __P__STATE_SLEEP;
    (void)__P__ApiCmd(cmd, 8, NULL, 0);
}
static void __P__ApplyConfig(void)
{
    unsigned i = 0;
    while (i < sizeof(__P__cfg)) {
        unsigned len = __P__cfg[i++];
        if (len == 0u || i + len > sizeof(__P__cfg)) break;
        (void)__P__ApiCmd(&__P__cfg[i], (int)len, NULL, 0);
        i += len;
    }
}
static void __P__SetFrequencyKhz(int freq_khz)
{
    uint64_t f, scaled;
    uint8_t vals[4];
    uint32_t frac;
    int inte;
    if (freq_khz <= 0) return;
    if (freq_khz < 350000) freq_khz = 350000;
    if (freq_khz > 525000) freq_khz = 525000;
    __P__g_freq_khz = freq_khz;
    f = (uint64_t)freq_khz * 1000ULL;
    /* RF = (INTE + FRAC/2^19) * (2*30MHz/outdiv), outdiv=8 for 350-525MHz;
     * WDS stores FRAC with the integer 1 offset (range 1..2). */
    scaled = (f * 8ULL * 524288ULL + 30000000ULL) / 60000000ULL;
    inte = (int)(scaled >> 19) - 1;
    if (inte < 1) inte = 1;
    if (inte > 127) inte = 127;
    frac = (uint32_t)((scaled & 0x7FFFFULL) + 0x80000ULL);
    vals[0] = (uint8_t)inte;
    vals[1] = (uint8_t)((frac >> 16) & 0xFFu);
    vals[2] = (uint8_t)((frac >> 8) & 0xFFu);
    vals[3] = (uint8_t)(frac & 0xFFu);
    (void)__P__SetProp(0x40, 0x00, vals, 4);
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    (void)busy;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    if (rst && rst[0] && strcmp(rst, "-") != 0) __P__g_rst = rst;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    if (__P__g_rst[0] && strcmp(__P__g_rst, "-") != 0) {
        tile_gpio_init(__P__g_rst, TILE_GPIO_OUT_PP);
        tile_gpio_write(__P__g_rst, 0);
        tile_delay_ms(10);
        tile_gpio_write(__P__g_rst, 1);
        tile_delay_ms(20);
        tile_gpio_write(__P__g_rst, 0);
        tile_delay_ms(20);
    }
    __P__ApplyConfig();
    __P__SetFrequencyKhz(__P__g_freq_khz);
    __P__StartRx();
}
static void __P__Send(const uint8_t *data, int len)
{
    uint8_t cmd[8];
    uint8_t st[8];
    int i, guard, sent = 0;
    if (!data || len <= 0) return;
    if (len > 128) len = 128;
    cmd[0] = __P__CMD_CHANGE_STATE; cmd[1] = __P__STATE_READY;
    (void)__P__ApiCmd(cmd, 2, NULL, 0);
    cmd[0] = __P__CMD_FIFO_INFO; cmd[1] = 0x03;
    (void)__P__ApiCmd(cmd, 2, NULL, 0);
    (void)__P__GetIntStatus(st);
    __P__Cs(0);
    (void)__P__Xfer(__P__CMD_WRITE_TX_FIFO);
    (void)__P__Xfer((uint8_t)len);
    for (i = 0; i < len; ++i) (void)__P__Xfer(data[i]);
    __P__Cs(1);
    {
        uint8_t lv = (uint8_t)len;
        (void)__P__SetProp(0x12, 0x12, &lv, 1); /* PKT_FIELD_2_LENGTH_LOW */
    }
    cmd[0] = __P__CMD_START_TX; cmd[1] = 0x00; cmd[2] = 0x30;
    cmd[3] = 0x00; cmd[4] = 0x00; cmd[5] = 0x00; cmd[6] = 0x00;
    (void)__P__ApiCmd(cmd, 7, NULL, 0);
    for (guard = 0; guard < 1000; ++guard) {
        if (__P__GetIntStatus(st) && (st[2] & 0x20u)) { sent = 1; break; }
        tile_delay_ms(1);
    }
    (void)sent;
    {
        uint8_t lv = 128u;
        (void)__P__SetProp(0x12, 0x12, &lv, 1);
    }
    __P__StartRx();
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    uint8_t st[8];
    int len, i;
    if (!buf || max_len <= 0) return 0;
    if (!__P__GetIntStatus(st)) return 0;
    if (st[2] & 0x08u) { /* CRC_ERROR_PEND */
        __P__StartRx();
        return 0;
    }
    if (!(st[2] & 0x10u)) return 0; /* PACKET_RX_PEND */
    __P__Cs(0);
    (void)__P__Xfer(__P__CMD_READ_RX_FIFO);
    len = (int)__P__Xfer(0xFF);
    if (len > max_len) len = max_len;
    if (len > 128) len = 128;
    for (i = 0; i < len; ++i) buf[i] = __P__Xfer(0xFF);
    __P__Cs(1);
    __P__StartRx();
    if (__P__g_on_receive) __P__g_on_receive();
    return len;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    unsigned v;
    if (!cmd) return;
    if (sscanf(cmd, "FREQ=%u", &v) == 1) { __P__SetFrequencyKhz((int)v); return; }
    if (sscanf(cmd, "CH=%u", &v) == 1) { (void)v; return; }
    if (strcmp(cmd, "RX") == 0) { __P__StartRx(); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void)
{
    uint8_t cmd[2];
    cmd[0] = __P__CMD_CHANGE_STATE; cmd[1] = __P__STATE_SLEEP;
    (void)__P__ApiCmd(cmd, 2, NULL, 0);
}
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__ApplyConfig(); __P__StartRx(); }
`, "__P__", p, "__NAME__", m.Name, "__CHIP__", m.Chip,
		"__FREQKHZ__", strconv.FormatUint(sub1gDefaultFreqHz(m, 433000000, 350000000, 525000000)/1000, 10))
}

// writeCMT2300RealDriver ports the CMOSTEK CMT2300A single-wire SDIO bit-bang
// protocol and the RFPDK-generated 434 MHz / 100 kbps FSK variable-length
// configuration from the MIT-licensed anisyanka/cmt2300a library. The chip has
// separate CSB (register/config select) and FCSB (FIFO select) pins, so the
// generated driver exposes ConfigPins(sck, sdio, fcsb); codegen calls it with
// the module block's actual SPI pins. It never pretends to be a 4-wire SPI part.
func writeCMT2300RealDriver(b *strings.Builder, m catalog.ModuleSpec, p string) {
	tpl(b, `/* __NAME__: CMOSTEK CMT2300A Sub-1GHz single-wire SDIO driver.
 * Register map/init/state machine from CMOSTEK AN142/AN143/AN192 and the
 * MIT-licensed anisyanka/cmt2300a reference implementation (434 MHz, 100 kbps
 * FSK, variable-length packet, 4-byte node ID + CRC). CSB/FCSB/SCLK/SDIO are
 * bit-banged; call ConfigPins(sck, sdio, fcsb) before Init when the board uses
 * non-default pins. */
#include <string.h>
typedef void (*__P__Callback)(void);
static const char *__P__g_cs = "PA4";
static const char *__P__g_fcsb = "PB1";
static const char *__P__g_sck = "PA5";
static const char *__P__g_sdio = "PA7";
static const char *__P__g_irq = "PB0";
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
static void __P__Sleep(void);
static const uint8_t __P__cfg[96] = {
0x00,0x66,0xEC,0x1C,0x70,0x80,0x14,0x08,0x91,0x02,0x02,0xD0,
0xAE,0x00,0x35,0x00,0x00,0xF4,0x10,0xE2,0x42,0xE0,0x11,0x81,
0x42,0xDB,0x00,0x1D,0x42,0xC4,0x4E,0x1C,
0x3F,0xF0,0x23,0x10,0x63,0x12,0x09,0x0A,0x9F,0x6C,0x29,0x29,0xC0,0x04,0x01,0x53,
0x20,0x00,0xB4,0x00,0x00,0x01,0x00,0x00,
0x12,0x02,0x00,0xAA,0x0F,0x65,0x19,0xAA,0xF0,0xBC,0x50,0x24,0xF1,0x01,0x1F,0x0D,
0x00,0x00,0x00,0x00,0xC1,0xFF,0xFF,0x61,0xFF,0x02,0x00,0x1F,0x10,
0x50,0xE7,0x12,0x00,0x00,0x30,0x00,0x37,0x0A,0x7F,0x7F
};
static void __P__DelayUs(unsigned us)
{
    volatile unsigned i;
    while (us--) { for (i = 0; i < 8; ++i) { (void)i; } }
}
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static void __P__Fcs(int level) { tile_gpio_write(__P__g_fcsb, level); }
static void __P__Sclk(int level) { tile_gpio_write(__P__g_sck, level); }
static void __P__DioDir(int out)
{
    tile_gpio_init(__P__g_sdio, out ? TILE_GPIO_OUT_PP : TILE_GPIO_IN_PULLUP);
}
static void __P__DioOut(int level) { tile_gpio_write(__P__g_sdio, level); }
static int __P__DioIn(void) { return tile_gpio_read(__P__g_sdio) ? 1 : 0; }
static void __P__SendByte(uint8_t val)
{
    int i;
    __P__DioDir(1);
    for (i = 7; i >= 0; --i) {
        __P__Sclk(0);
        __P__DioOut((val >> i) & 1);
        __P__DelayUs(1);
        __P__Sclk(1);
        __P__DelayUs(1);
    }
    __P__Sclk(0);
}
static uint8_t __P__ReadByte(void)
{
    int i;
    uint8_t val = 0;
    __P__DioDir(0);
    for (i = 7; i >= 0; --i) {
        __P__Sclk(0);
        __P__DelayUs(1);
        __P__Sclk(1);
        val = (uint8_t)((val << 1) | (__P__DioIn() ? 1u : 0u));
        __P__DelayUs(1);
    }
    __P__Sclk(0);
    return val;
}
static uint8_t __P__ReadReg(uint8_t reg)
{
    uint8_t v;
    __P__Fcs(1);
    __P__Cs(0);
    __P__SendByte((uint8_t)(reg | 0x80u));
    v = __P__ReadByte();
    __P__Cs(1);
    __P__DioDir(1);
    __P__DioOut(1);
    return v;
}
static void __P__WriteReg(uint8_t reg, uint8_t val)
{
    __P__Fcs(1);
    __P__Cs(0);
    __P__SendByte((uint8_t)(reg & 0x7Fu));
    __P__SendByte(val);
    __P__Cs(1);
    __P__DioOut(1);
}
static uint16_t __P__ReadFifoByte(void)
{
    uint16_t v;
    __P__Fcs(0);
    v = __P__ReadByte();
    __P__Fcs(1);
    __P__DelayUs(1);
    return v;
}
static void __P__WriteFifoByte(uint8_t val)
{
    __P__Fcs(0);
    __P__SendByte(val);
    __P__Fcs(1);
    __P__DelayUs(1);
}
static void __P__FifoDir(int tx)
{
    uint8_t ctl = __P__ReadReg(0x69);
    if (tx) ctl |= 0x01u; else ctl &= (uint8_t)~0x01u;
    __P__WriteReg(0x69, ctl);
}
static int __P__WaitState(int target, int timeout_ms)
{
    int guard = timeout_ms * 8 + 16;
    while (guard-- > 0) {
        if ((__P__ReadReg(0x61) & 0x0Fu) == (uint8_t)target) return 1;
        tile_delay_ms(1);
    }
    return 0;
}
static int __P__WaitStateFast(int target)
{
    int i;
    for (i = 0; i < 2000; ++i) {
        if ((__P__ReadReg(0x61) & 0x0Fu) == (uint8_t)target) return 1;
        __P__DelayUs(4);
    }
    return 0;
}
static void __P__ClearIrq(void)
{
    uint8_t f1 = __P__ReadReg(0x6Du);
    uint8_t f2 = __P__ReadReg(0x6Au);
    uint8_t c1 = 0, c2 = 0;
    if (f1 & 0x40u) c2 |= 0x01u; /* COL_ERR */
    if (f1 & 0x20u) c2 |= 0x01u; /* PKT_ERR */
    if (f1 & 0x10u) c2 |= 0x10u; /* PREAM_OK */
    if (f1 & 0x08u) c2 |= 0x08u; /* SYNC_OK */
    if (f1 & 0x04u) c2 |= 0x04u; /* NODE_OK */
    if (f1 & 0x02u) c2 |= 0x02u; /* CRC_OK */
    if (f1 & 0x01u) c2 |= 0x01u; /* PKT_OK */
    if (f2 & 0x20u) c1 |= 0x02u; /* SL_TMO */
    if (f2 & 0x10u) c1 |= 0x01u; /* RX_TMO */
    if (f2 & 0x08u) c1 |= 0x04u; /* TX_DONE */
    if (c1) __P__WriteReg(0x6Au, c1);
    if (c2) __P__WriteReg(0x6Bu, c2);
}
static void __P__StartRx(void)
{
    int i;
    (void)__P__WaitState(2, 50); /* STBY */
    __P__ClearIrq();
    __P__FifoDir(0);
    __P__WriteReg(0x6Cu, 0x02u); /* clear RX FIFO */
    for (i = 0; i < 100; ++i) __P__DelayUs(1);
    __P__WriteReg(0x60u, 0x08u); /* go RX */
    if (!__P__WaitState(5, 100)) {
        /* retry once; state may still be settling after config load */
        __P__WriteReg(0x60u, 0x02u);
        __P__WaitStateFast(2);
        __P__WriteReg(0x60u, 0x08u);
        (void)__P__WaitState(5, 100);
    }
}
static void __P__ConfigPins(const char *sck, const char *sdio, const char *fcsb)
{
    if (sck && sck[0] && strcmp(sck, "-") != 0) __P__g_sck = sck;
    if (sdio && sdio[0] && strcmp(sdio, "-") != 0) __P__g_sdio = sdio;
    if (fcsb && fcsb[0] && strcmp(fcsb, "-") != 0) __P__g_fcsb = fcsb;
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    int i, ok = 0;
    (void)spi; (void)busy;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    if (rst && rst[0] && strcmp(rst, "-") != 0 && strcmp(rst, __P__g_fcsb) != 0) __P__g_fcsb = rst;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    tile_gpio_init(__P__g_fcsb, TILE_GPIO_OUT_PP);
    tile_gpio_init(__P__g_sck, TILE_GPIO_OUT_PP);
    tile_gpio_init(__P__g_sdio, TILE_GPIO_OUT_PP);
    __P__Cs(1); __P__Fcs(1); __P__Sclk(0); __P__DioOut(1);
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__WriteReg(0x7Fu, 0xFFu); /* soft reset */
    for (i = 0; i < 20; ++i) {
        tile_delay_ms(20);
        if ((__P__ReadReg(0x61) & 0x0Fu) == 0x01u) { ok = 1; break; }
    }
    if (!ok) { /* still try after a longer settle; chip may be slow to wake */ tile_delay_ms(50); }
    __P__WriteReg(0x60u, 0x02u);
    __P__WaitStateFast(2);
    for (i = 0; i < 96; ++i) __P__WriteReg((uint8_t)i, __P__cfg[i]);
    {
        uint8_t sys2 = __P__ReadReg(0x0Du);
        __P__WriteReg(0x0Du, (uint8_t)(sys2 & (uint8_t)~0x08u)); /* LFOSC off */
        __P__WriteReg(0x66u, 0x00u);
        __P__WriteReg(0x67u, 0x00u);
    }
    {
        uint8_t sta = __P__ReadReg(0x61u);
        sta &= (uint8_t)~0x02u;
        sta |= 0x01u; /* CFG_RETAIN */
        __P__WriteReg(0x61u, sta);
    }
    __P__ClearIrq();
    {
        uint8_t orig = __P__ReadReg(0x48u);
        __P__WriteReg(0x48u, 0xAAu);
        if (__P__ReadReg(0x48u) == 0xAAu) { /* SPI alive */ }
        __P__WriteReg(0x48u, orig);
    }
    __P__WriteReg(0x60u, 0x10u); /* go SLEEP: keeps RFPDK config */
    __P__WaitState(1, 100);
    __P__StartRx();
}
static void __P__Send(const uint8_t *data, int len)
{
    int i, guard;
    if (!data || len <= 0) return;
    if (len > 32) len = 32;
    (void)__P__WaitState(2, 50);
    __P__ClearIrq();
    __P__WriteReg(0x46u, (uint8_t)len); /* CUS_PKT15 payload length */
    __P__FifoDir(1);
    __P__WriteReg(0x6Cu, 0x01u); /* clear TX FIFO */
    for (i = 0; i < 100; ++i) __P__DelayUs(1);
    for (i = 0; i < len; ++i) __P__WriteFifoByte(data[i]);
    __P__WriteReg(0x60u, 0x40u); /* go TX */
    (void)__P__WaitState(6, 100);
    for (guard = 0; guard < 1000; ++guard) {
        if (__P__ReadReg(0x6Au) & 0x08u) break; /* TX_DONE_FLG */
        tile_delay_ms(1);
    }
    (void)__P__WaitState(2, 100);
    __P__StartRx();
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    uint8_t flags;
    uint8_t tmp[32];
    int i, n = 0, len = 0;
    if (!buf || max_len <= 0) return 0;
    flags = __P__ReadReg(0x6Du);
    if (!flags) return 0;
    if (flags & 0x60u) { /* COL_ERR or PKT_ERR */
        __P__StartRx();
        return 0;
    }
    if (!(flags & 0x03u)) return 0; /* wait for PKT_OK + CRC_OK */
    (void)__P__WaitState(2, 50);
    __P__ClearIrq();
    __P__FifoDir(0);
    len = (int)(__P__ReadReg(0x46u) & 0x3Fu);
    for (i = 0; i < 32; ++i) tmp[i] = (uint8_t)(__P__ReadFifoByte() & 0xFFu);
    /* RFPDK config: node ID=0 (4 bytes), variable length: NodeID+Length+Data.
     * Some firmware drops the header; detect all documented layouts. */
    if (tmp[0] == 0 && tmp[1] == 0 && tmp[2] == 0 && tmp[3] == 0 && tmp[4] >= 1 && tmp[4] <= 27) {
        n = tmp[4];
        if (n > max_len) n = max_len;
        for (i = 0; i < n; ++i) buf[i] = tmp[5 + i];
    } else if (tmp[0] >= 1 && tmp[0] <= 31 && tmp[0] <= len) {
        n = tmp[0];
        if (n > max_len) n = max_len;
        for (i = 0; i < n; ++i) buf[i] = tmp[1 + i];
    } else {
        n = len;
        if (n <= 0 || n > 32) {
            n = 0;
            for (i = 0; i < 32; ++i) if (tmp[i]) n = i + 1;
        }
        if (n > max_len) n = max_len;
        for (i = 0; i < n; ++i) buf[i] = tmp[i];
    }
    __P__StartRx();
    if (__P__g_on_receive) __P__g_on_receive();
    return n;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    if (!cmd) return;
    if (strcmp(cmd, "RX") == 0) { __P__StartRx(); return; }
    if (strcmp(cmd, "SLEEP") == 0) { __P__Sleep(); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void)
{
    __P__WriteReg(0x60u, 0x10u);
    (void)__P__WaitState(1, 100);
}
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__StartRx(); }
`, "__P__", p, "__NAME__", m.Name)
}

// writePAN302xRealDriver ports the Panchip PAN3029/PAN3060-class LoRa
// register map, default parameter table, 40-byte AGC table, calibration,
// frequency synthesis, TX/RX/SLEEP state machine and 0x01 FIFO burst protocol.
// The public porting reference is JasonWU-wjq/LingLong_ML307R_PAN3029
// (user_src/PAN3029.c + RFSPI.c). 4-wire SPI framing is used directly through
// tile_spi_transfer. Frequency is tunable over 408-510 MHz with the reference
// VCO table; 868/915 MHz band modules need a separate vendor configuration and
// are not claimed as verified here.
func writePAN302xRealDriver(b *strings.Builder, m catalog.ModuleSpec, p string) {
	tpl(b, `/* __NAME__: Panchip PAN302x (PAN3029/PAN3031/PAN3060) LoRa SPI driver.
 * Register map/default table/AGC table/frequency formula/state machine ported
 * from the public community port JasonWU-wjq/LingLong_ML307R_PAN3029
 * (user_src/PAN3029.c, user_src/RFSPI.c), whose register sequences originate
 * from Panchip reference firmware. 4-wire SPI: write addr=((r<<1)|1), read
 * addr=((r<<1)&0xFE); FIFO is register 0x01 burst, page selected by reg 0x00.
 * 470.5 MHz BW125 SF9 CR4/5 is the default; FREQ=408000000..510000000 is
 * supported by the reference VCO table. */
#include <stdio.h>
#include <string.h>
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static const char *__P__g_rst = "PB1";
static unsigned long __P__g_freq = __FREQHZ__UL;
static int __P__g_spi_ok = 0;
static unsigned char __P__g_page = 0xFF;
static unsigned char __P__g_state = 0x04;
static unsigned char __P__g_reg_mode = 0;
static unsigned char __P__g_pa_bias_raw = 0;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
static void __P__Sleep(void);
enum {
    __P__RF_DEEPSLEEP=0x00, __P__RF_SLEEP=0x01, __P__RF_STB1=0x02, __P__RF_STB2=0x03,
    __P__RF_STB3=0x04, __P__RF_TX=0x05, __P__RF_RX=0x06,
    __P__IRQ_TX_DONE=0x01, __P__IRQ_RX_TIMEOUT=0x02, __P__IRQ_CRC_ERR=0x04, __P__IRQ_RX_DONE=0x08,
    __P__PAGE_SYS=0, __P__PAGE_PKT=1, __P__PAGE_AGC=2, __P__PAGE_LORA=3,
    __P__REG_PAGE=0x00, __P__REG_FIFO=0x01, __P__REG_RF_STATE=0x02, __P__REG_ANALOG=0x04,
    __P__REG_SPI_MODE=0x1A, __P__REG_LO_PARAM=0x3D
};
typedef struct { unsigned char page, addr, value; } __P__RegCfg_t;
static const __P__RegCfg_t __P__defaults[] = {
    {0,0x03,0x1B},{0,0x04,0x76},{0,0x06,0x01},{0,0x0B,0x04},
    {0,0x13,0x04},{0,0x11,0x20},{0,0x12,0x10},{0,0x1F,0x07},
    {0,0x20,0x07},{0,0x24,0x03},{0,0x46,0x03},{0,0x25,0x00},
    {0,0x21,0x07},{0,0x22,0x07},{0,0x15,0x21},{0,0x31,0xD0},
    {0,0x36,0x66},{0,0x37,0x6B},{0,0x38,0xCC},{0,0x39,0x09},
    {0,0x3C,0xB4},{0,0x3E,0x42},{0,0x40,0x6A},{0,0x41,0x06},
    {0,0x42,0xAA},{0,0x48,0x77},{0,0x49,0x77},{0,0x4A,0x77},
    {0,0x4B,0x05},{0,0x4F,0x04},{0,0x50,0xD2},{0,0x5E,0x80},
    {1,0x03,0x1B},{1,0x04,0x76},{1,0x0B,0x08},{1,0x0F,0x0A},
    {1,0x19,0x00},{1,0x2F,0xD0},{1,0x43,0xDA},
    {2,0x03,0x1B},{2,0x04,0x76},{2,0x2C,0xC0},{2,0x2D,0x27},
    {2,0x2E,0x09},{2,0x2F,0x00},{2,0x30,0x10},
    {3,0x03,0x1B},{3,0x04,0x76},{3,0x0A,0x0E},{3,0x0B,0xCF},
    {3,0x0C,0x19},{3,0x0D,0x98},{3,0x12,0x16},{3,0x13,0x14},
    {3,0x16,0xF4},{3,0x17,0x01},{3,0x1F,0xD9}
};
static const unsigned char __P__agc[40] = {
    0x06,0x00,0xF8,0x06,0x06,0x00,0xF8,0x06,
    0x06,0x00,0xF8,0x06,0x06,0x00,0xF8,0x06,
    0x14,0xC0,0xF9,0x14,0x22,0xD4,0xF9,0x22,
    0x30,0xD8,0xF9,0x30,0x3E,0xDE,0xF9,0x3E,
    0x0E,0xFF,0x80,0x4F,0x12,0x80,0x38,0x01
};
static void __P__DelayUs(unsigned us)
{
    volatile unsigned i;
    while (us--) { for (i = 0; i < 6; ++i) { (void)i; } }
}
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static void __P__WrReg(unsigned char reg, unsigned char val)
{
    __P__Cs(0);
    (void)tile_spi_transfer(__P__g_spi, (unsigned char)((reg << 1) | 0x01u));
    (void)tile_spi_transfer(__P__g_spi, val);
    __P__Cs(1);
}
static unsigned char __P__RdReg(unsigned char reg)
{
    unsigned char v;
    __P__Cs(0);
    (void)tile_spi_transfer(__P__g_spi, (unsigned char)((reg << 1) & 0xFEu));
    v = tile_spi_transfer(__P__g_spi, 0x00);
    __P__Cs(1);
    return v;
}
static void __P__WrBurst(unsigned char reg, const unsigned char *buf, int len)
{
    int i;
    __P__Cs(0);
    (void)tile_spi_transfer(__P__g_spi, (unsigned char)((reg << 1) | 0x01u));
    for (i = 0; i < len; ++i) (void)tile_spi_transfer(__P__g_spi, buf[i]);
    __P__Cs(1);
}
static void __P__RdBurst(unsigned char reg, unsigned char *buf, int len)
{
    int i;
    __P__Cs(0);
    (void)tile_spi_transfer(__P__g_spi, (unsigned char)((reg << 1) & 0xFEu));
    for (i = 0; i < len; ++i) buf[i] = tile_spi_transfer(__P__g_spi, 0x00);
    __P__Cs(1);
}
static void __P__SetPage(unsigned char page)
{
    if (__P__g_page != page) { __P__WrReg(__P__REG_PAGE, page); __P__g_page = page; }
}
static unsigned char __P__RdPageReg(unsigned char page, unsigned char addr)
{
    unsigned char v;
    __P__SetPage(page);
    v = __P__RdReg(addr);
    return v;
}
static void __P__WrPageReg(unsigned char page, unsigned char addr, unsigned char val)
{
    __P__SetPage(page);
    __P__WrReg(addr, val);
}
static void __P__WrPageBurst(unsigned char page, unsigned char addr, const unsigned char *buf, int len)
{
    __P__SetPage(page);
    __P__WrBurst(addr, buf, len);
}
static void __P__WrPageBits(unsigned char page, unsigned char addr, unsigned char field, unsigned char mask)
{
    unsigned char v = __P__RdPageReg(page, addr);
    unsigned char shift = 0, m = mask;
    while (m && !(m & 1u)) { m >>= 1; ++shift; }
    v = (unsigned char)((v & (unsigned char)~mask) | ((unsigned char)(field << shift) & mask));
    __P__WrPageReg(page, addr, v);
}
static void __P__SetRfState(unsigned char state)
{
    __P__WrReg(__P__REG_RF_STATE, state);
    __P__g_state = state;
}
static unsigned char __P__IrqFlags(void) { return (unsigned char)(__P__RdPageReg(__P__PAGE_SYS, 0x6C) & 0x7Fu); }
static void __P__ClrIrq(unsigned char flags) { __P__WrPageReg(__P__PAGE_SYS, 0x6C, flags); }
static void __P__SetFreq(unsigned long freq)
{
    unsigned char vco[2];
    unsigned char freqReg[4], fab[3];
    unsigned long temp, integerPart, fa, fb;
    if (freq < 408000000UL || freq > 510000000UL) return;
    __P__g_freq = freq;
    if (freq <= 415000000UL) { vco[0] = 0x1A; }
    else if (freq <= 430000000UL) { vco[0] = 0x2A; }
    else if (freq <= 445000000UL) { vco[0] = 0x3A; }
    else if (freq <= 465000000UL) { vco[0] = 0x4A; }
    else if (freq <= 485000000UL) { vco[0] = 0x5A; }
    else if (freq <= 505000000UL) { vco[0] = 0x6A; }
    else { vco[0] = 0x7A; }
    vco[1] = 0x06;
    temp = freq * 4UL;
    __P__WrPageBurst(__P__PAGE_SYS, 0x40, vco, 2);
    __P__WrReg(0x3D, 0x90); /* LO_PARAM */
    integerPart = temp / 32000000UL;
    fa = integerPart - 20UL;
    fb = (temp % 32000000UL) / 40000UL;
    freqReg[0] = (unsigned char)freq;
    freqReg[1] = (unsigned char)(freq >> 8);
    freqReg[2] = (unsigned char)(freq >> 16);
    freqReg[3] = (unsigned char)(freq >> 24);
    __P__WrPageBurst(__P__PAGE_LORA, 0x09, freqReg, 4);
    fab[0] = (unsigned char)fa;
    fab[1] = (unsigned char)fb;
    fab[2] = (unsigned char)((fb >> 8) & 0x0Fu);
    __P__WrPageBurst(__P__PAGE_LORA, 0x15, fab, 3);
}
static void __P__SetPreamble(unsigned char low, unsigned char high)
{
    __P__WrPageReg(__P__PAGE_LORA, 0x13, low);
    __P__WrPageReg(__P__PAGE_LORA, 0x14, high);
}
static void __P__ConfigGpio(int gpio, int output)
{
    if (gpio < 8) {
        __P__WrPageBits(__P__PAGE_SYS, output ? 0x65 : 0x63, 1, (unsigned char)(1u << gpio));
    } else {
        __P__WrPageBits(__P__PAGE_SYS, output ? 0x66 : 0x64, 1, (unsigned char)(1u << (gpio - 8)));
    }
}
static void __P__WriteGpio(int gpio, int level)
{
    if (gpio < 8) {
        __P__WrPageBits(__P__PAGE_SYS, 0x67, level ? 1 : 0, (unsigned char)(1u << gpio));
    } else {
        __P__WrPageBits(__P__PAGE_SYS, 0x68, level ? 1 : 0, (unsigned char)(1u << (gpio - 8)));
    }
}
static void __P__TurnonPA(void)
{
    __P__WrPageReg(__P__PAGE_LORA, 0x24, 0x00);
    __P__WrPageBits(__P__PAGE_SYS, 0x4F, 1, 0x08);
    __P__WriteGpio(10, 0);
    __P__WriteGpio(0, 1);
}
static void __P__TurnoffPA(void)
{
    __P__WrPageBits(__P__PAGE_SYS, 0x4F, 0x00, 0x08);
    __P__WriteGpio(10, 0);
    __P__WriteGpio(0, 0);
    if (__P__g_reg_mode) __P__WrPageReg(__P__PAGE_LORA, 0x24, 0x08);
}
static unsigned char __P__ReadInfoByte(unsigned char addr, unsigned int pattern, unsigned char infoAddr)
{
    unsigned char buf[3];
    unsigned long timeout = 10000UL;
    buf[0] = (unsigned char)(pattern >> 8);
    buf[1] = (unsigned char)pattern;
    buf[2] = (unsigned char)(infoAddr << 1);
    __P__WrPageBurst(__P__PAGE_AGC, addr, buf, 3);
    do {
        if (__P__RdPageReg(__P__PAGE_SYS, 0x6C) & 0x80u) break;
    } while (timeout--);
    return __P__RdPageReg(__P__PAGE_AGC, addr);
}
static void __P__Calibrate(void)
{
    unsigned char temp[3];
    int i;
    __P__WrPageBits(__P__PAGE_AGC, 0x3E, 0x00, 0x08);
    for (i = 0; i < 3; ++i) temp[i] = __P__ReadInfoByte(0x3B, 0x5AA5u, (unsigned char)(0x1E + i));
    if (__P__ReadInfoByte(0x3B, 0x5AA5u, 0x1C) == 0x5Au) {
        __P__WrPageReg(__P__PAGE_AGC, 0x3D, 0xFD);
        if (temp[2] != 0) __P__WrPageReg(__P__PAGE_SYS, 0x45, temp[2]);
        __P__WrPageReg(__P__PAGE_LORA, 0x1C, (unsigned char)(0xC0u | (temp[0] & 0x1Fu)));
        __P__WrPageReg(__P__PAGE_LORA, 0x1D, temp[1]);
    }
    __P__g_pa_bias_raw = temp[2];
    __P__WrPageBits(__P__PAGE_AGC, 0x3E, 1, 0x08);
}
static void __P__ConfigAgc(void)
{
    __P__WrPageBits(__P__PAGE_AGC, 0x06, 0x00, 0x01);
    __P__WrPageBurst(__P__PAGE_AGC, 0x0A, __P__agc, 40);
    __P__WrPageReg(__P__PAGE_AGC, 0x34, 0xEF);
}
static void __P__SetTxPower(void)
{
    unsigned char paBias, temp, applied;
    __P__WrPageReg(__P__PAGE_LORA, 0x22, 0x00);
    __P__WrPageReg(__P__PAGE_SYS, 0x1E, 0x15);
    __P__WrPageReg(__P__PAGE_SYS, 0x4B, 0x05);
    __P__WrPageBits(__P__PAGE_SYS, 0x46, 0x00, 0x04); /* PABIAS==0x70: clear PA_MODE bit */
    paBias = __P__g_pa_bias_raw;
    if (paBias == 0) paBias = 8;
    temp = (unsigned char)(paBias - (0x70u & 0x0Fu));
    applied = (unsigned char)((0x70u & 0xF0u) | (temp & 0x0Fu));
    __P__WrPageReg(__P__PAGE_SYS, 0x45, applied);
}
static void __P__ConfigUserParams(void)
{
    unsigned char paBias;
    __P__SetFreq(__P__g_freq);
    __P__WrPageBits(__P__PAGE_LORA, 0x0D, 7, 0xF0);   /* BW 125k */
    __P__WrPageBits(__P__PAGE_AGC, 0x3F, 2, 0xFF);    /* LORA_GAIN = 0x02 */
    __P__WrPageBits(__P__PAGE_LORA, 0x0E, 9, 0xF0);   /* SF9 */
    __P__WrPageBits(__P__PAGE_LORA, 0x0D, 1, 0x0E);   /* CR 4/5 */
    __P__WrPageBits(__P__PAGE_LORA, 0x0E, 0, 0x08);   /* CRC off */
    __P__WrPageBits(__P__PAGE_LORA, 0x12, 1, 0x08);   /* LDR on */
    __P__SetPreamble(0x08, 0x00);
    __P__WrPageBits(__P__PAGE_PKT, 0x0E, 2, 0x60);    /* IQ normal */
    __P__WrPageReg(__P__PAGE_LORA, 0x0F, 0x12); /* sync word */
    __P__WrPageReg(__P__PAGE_LORA, 0x24, 0x00);
    __P__g_reg_mode = 0;
    __P__WrPageBits(__P__PAGE_PKT, 0x25, 4, 0xF0);    /* MODE1 */
    __P__WrPageBits(__P__PAGE_PKT, 0x25, 1, 0x08);    /* CRC_IRQ bit3 */
    __P__WrPageBits(__P__PAGE_LORA, 0x12, 0, 0x04);
    __P__WrPageBits(__P__PAGE_LORA, 0x12, 0, 0x10);
    __P__WrPageBits(__P__PAGE_SYS, 0x58, 0, 0x04);
    (void)paBias;
    __P__SetTxPower();
}
static void __P__ExitSleep(void)
{
    if (__P__g_state != __P__RF_SLEEP) return;
    __P__WrPageBits(__P__PAGE_LORA, 0x06, 1, 0x20);
    __P__DelayUs(10);
    __P__SetRfState(__P__RF_STB1);
    __P__DelayUs(10);
    __P__WrPageReg(__P__PAGE_LORA, 0x26, 0x20);
    __P__DelayUs(100);
    __P__WrReg(__P__REG_ANALOG, 0x36);
    __P__DelayUs(100);
    __P__SetRfState(__P__RF_STB2);
    tile_delay_ms(1);
    __P__SetRfState(__P__RF_STB3);
    __P__DelayUs(100);
}
static void __P__StartRx(void)
{
    if (!__P__g_spi_ok) return;
    __P__ExitSleep();
    __P__SetRfState(__P__RF_STB3);
    __P__SetPreamble(0xF0, 0x03);
    __P__WriteGpio(0, 0);
    __P__WriteGpio(10, 1);
    __P__WrPageBits(__P__PAGE_SYS, 0x4F, 0x00, 0x08);
    __P__WrPageBits(__P__PAGE_LORA, 0x06, 0x02, 0x03); /* continuous RX */
    __P__SetRfState(__P__RF_RX);
}
static int __P__CheckSpi(void)
{
    unsigned char oldv, testv;
    oldv = __P__RdPageReg(__P__PAGE_LORA, 0x0F);
    testv = (unsigned char)(oldv ^ 0x5Au);
    __P__WrPageReg(__P__PAGE_LORA, 0x0F, testv);
    if (__P__RdPageReg(__P__PAGE_LORA, 0x0F) != testv) return 1;
    __P__WrPageReg(__P__PAGE_LORA, 0x0F, oldv);
    if (__P__RdPageReg(__P__PAGE_LORA, 0x0F) != oldv) return 1;
    oldv = __P__RdPageReg(__P__PAGE_LORA, 0x13);
    testv = (unsigned char)(oldv ^ 0xA5u);
    __P__WrPageReg(__P__PAGE_LORA, 0x13, testv);
    if (__P__RdPageReg(__P__PAGE_LORA, 0x13) != testv) return 2;
    __P__WrPageReg(__P__PAGE_LORA, 0x13, oldv);
    if (__P__RdPageReg(__P__PAGE_LORA, 0x13) != oldv) return 2;
    return 0;
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    int i;
    unsigned char irqFlag;
    (void)busy;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    if (rst && rst[0] && strcmp(rst, "-") != 0) __P__g_rst = rst;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (__P__g_rst[0] && strcmp(__P__g_rst, "-") != 0) {
        tile_gpio_init(__P__g_rst, TILE_GPIO_OUT_PP);
        tile_gpio_write(__P__g_rst, 0);
        tile_delay_ms(10);
        tile_gpio_write(__P__g_rst, 1);
        tile_delay_ms(20);
    }
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__g_spi_ok = 0;
    __P__WrReg(__P__REG_ANALOG, 0x06);
    __P__DelayUs(100);
    __P__WrReg(__P__REG_PAGE, __P__PAGE_LORA);
    __P__WrReg(__P__REG_SPI_MODE, 0x03); /* 4-line SPI */
    __P__g_page = 0xFF;
    __P__SetPage(__P__PAGE_SYS);
    __P__SetRfState(__P__RF_DEEPSLEEP);
    __P__DelayUs(10);
    __P__SetRfState(__P__RF_SLEEP);
    __P__DelayUs(10);
    __P__WrPageReg(__P__PAGE_LORA, 0x06, 0x20);
    __P__DelayUs(10);
    __P__SetRfState(__P__RF_STB1);
    __P__DelayUs(10);
    __P__WrPageReg(__P__PAGE_LORA, 0x26, 0x20);
    __P__DelayUs(100);
    __P__WrReg(__P__REG_ANALOG, 0x36);
    tile_delay_ms(1);
    __P__SetRfState(__P__RF_STB2);
    tile_delay_ms(1);
    __P__SetRfState(__P__RF_STB3);
    __P__DelayUs(100);
    for (i = 0; i < (int)(sizeof(__P__defaults) / sizeof(__P__defaults[0])); ++i) {
        __P__WrPageReg(__P__defaults[i].page, __P__defaults[i].addr, __P__defaults[i].value);
    }
    __P__Calibrate();
    __P__ConfigAgc();
    __P__ConfigGpio(10, 1);
    __P__ConfigGpio(0, 1);
    __P__WriteGpio(10, 0);
    __P__WriteGpio(0, 0);
    __P__ConfigUserParams();
    irqFlag = __P__IrqFlags();
    if (irqFlag) __P__ClrIrq(irqFlag);
    __P__g_spi_ok = (__P__CheckSpi() == 0);
    if (__P__g_spi_ok) __P__StartRx();
}
static void __P__Send(const unsigned char *data, int len)
{
    int i;
    if (!__P__g_spi_ok || !data || len <= 0) return;
    if (len > 255) len = 255;
    __P__ExitSleep();
    __P__SetRfState(__P__RF_STB3);
    __P__SetFreq(__P__g_freq);
    __P__SetPreamble(0x08, 0x00);
    __P__ClrIrq(0x7F);
    __P__WrPageBits(__P__PAGE_LORA, 0x06, 0x00, 0x04); /* single TX */
    __P__WrPageReg(__P__PAGE_PKT, 0x0C, (unsigned char)len);
    __P__TurnonPA();
    __P__SetRfState(__P__RF_TX);
    __P__WrBurst(__P__REG_FIFO, data, len);
    for (i = 0; i < 1200; ++i) {
        unsigned char irq = __P__IrqFlags();
        if (irq & __P__IRQ_TX_DONE) { __P__ClrIrq(__P__IRQ_TX_DONE); break; }
        tile_delay_ms(1);
    }
    __P__TurnoffPA();
    __P__SetRfState(__P__RF_STB3);
    __P__StartRx();
}
static void __P__SendText(const char *text) { if (text) __P__Send((const unsigned char *)text, (int)strlen(text)); }
static int __P__Receive(unsigned char *buf, int max_len)
{
    unsigned char irq, len;
    if (!__P__g_spi_ok || !buf || max_len <= 0) return 0;
    irq = __P__IrqFlags();
    __P__g_event = irq;
    if (irq & __P__IRQ_CRC_ERR) { __P__ClrIrq(__P__IRQ_CRC_ERR); return 0; }
    if (irq & __P__IRQ_RX_TIMEOUT) { __P__ClrIrq(__P__IRQ_RX_TIMEOUT); return 0; }
    if (!(irq & __P__IRQ_RX_DONE)) return 0;
    len = __P__RdPageReg(__P__PAGE_PKT, 0x7D);
    if (len == 0 || (int)len > max_len) {
        unsigned char dummy[8];
        __P__RdBurst(__P__REG_FIFO, dummy, 8);
        __P__ClrIrq(__P__IRQ_RX_DONE);
        return 0;
    }
    __P__RdBurst(__P__REG_FIFO, buf, (int)len);
    __P__ClrIrq(__P__IRQ_RX_DONE);
    if (__P__g_on_receive) __P__g_on_receive();
    return (int)len;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    unsigned long f;
    if (!cmd) return;
    if (sscanf(cmd, "FREQ=%lu", &f) == 1) {
        if (f >= 408000000UL && f <= 510000000UL) __P__SetFreq(f);
        return;
    }
    if (strcmp(cmd, "RX") == 0) { __P__StartRx(); return; }
    if (strcmp(cmd, "SLEEP") == 0) { __P__Sleep(); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void)
{
    if (!__P__g_spi_ok) return;
    __P__TurnoffPA();
    __P__SetRfState(__P__RF_STB3);
    __P__SetRfState(__P__RF_STB2);
    __P__SetRfState(__P__RF_STB1);
    __P__WrReg(__P__REG_ANALOG, 0x16);
    __P__SetRfState(__P__RF_SLEEP);
    __P__WrPageBits(__P__PAGE_LORA, 0x06, 0x00, 0x20);
    __P__WrPageReg(__P__PAGE_LORA, 0x26, 0x00);
}
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__ExitSleep(); __P__StartRx(); }
`, "__P__", p, "__NAME__", m.Name,
		"__FREQHZ__", strconv.FormatUint(sub1gDefaultFreqHz(m, 470500000, 408000000, 510000000), 10))
}
