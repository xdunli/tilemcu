//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
)

// P1 module driver generators (phase 2C). Each generator writes a self-contained
// C header fragment into the strings.Builder with tile_hal.h only dependency.
// Register/command constants were verified against vendor datasheets and
// authoritative open-source drivers; comments carry the 2026-12-26 audit tag.

func P1PN532BuildFrame(cmd []byte, out []byte) int {
	if len(cmd) == 0 || len(out) < len(cmd)+8 {
		return 0
	}
	lenByte := byte(len(cmd) + 1) // LEN = TF + cmd bytes
	out[0], out[1], out[2] = 0x00, 0x00, 0xFF
	out[3] = lenByte
	out[4] = ^lenByte + 1
	out[5] = 0xD4 // HOSTTOPN532
	sum := byte(0xD4)
	for i, c := range cmd {
		out[6+i] = c
		sum += c
	}
	out[6+len(cmd)] = ^sum + 1
	out[7+len(cmd)] = 0x00 // POSTAMBLE
	return len(cmd) + 8
}

// updated 2026-12-26: adafruit/Adafruit-PN532 pn532.cpp/.h + NXP PN532 user manual
func writeP1PN532(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: adafruit/Adafruit-PN532 pn532.cpp/.h + NXP PN532 UM
 * 帧前导 00 00 FF, LEN, ~LEN+1, 0xD4(HOSTTOPN532), CMD..., DCS, 0x00；
 * ACK: 00 00 FF 00 FF 00 (I2C 读时首字节为 0x01 READY 状态字节)。
 * 命令: 0x02 读固件, 0x4A 0x01 0x00 寻卡(ISO14443A), 0x40 0x01 InDataExchange,
 * 0x40+0x60/0x61 认证(A/B 键), 0x40+0x30 读块；响应 TF 0xD5 经 _read_response 解析。
 * 同族复用: PN532 V1/V2/V3 与 PN533 协议兼容。 */
typedef struct {
    const char *bus;
    int addr; /* 7-bit I2C 地址 0x24 */
} ` + prefix + `_cfg_t;

static int ` + prefix + `_build_frame(const uint8_t *cmd, int cmdlen, uint8_t *out, int cap)
{
    uint8_t LEN, sum = 0xD4;
    int i;
    if (!cmd || cmdlen <= 0 || !out || cap < cmdlen + 8) return 0;
    LEN = (uint8_t)(cmdlen + 1);
    out[0] = 0x00; out[1] = 0x00; out[2] = 0xFF;
    out[3] = LEN;
    out[4] = (uint8_t)(~LEN + 1);
    out[5] = 0xD4;
    for (i = 0; i < cmdlen; ++i) { out[6 + i] = cmd[i]; sum = (uint8_t)(sum + cmd[i]); }
    out[6 + cmdlen] = (uint8_t)(~sum + 1);
    out[7 + cmdlen] = 0x00;
    return cmdlen + 8;
}

static int ` + prefix + `_check_ack(const uint8_t *ack, int len)
{
    if (!ack || len < 6) return 0;
    if (ack[0] == 0x01) {
        if (len < 7) return 0;
        ack++; /* I2C RDY 字节 */
    }
    return ack[0] == 0x00 && ack[1] == 0x00 && ack[2] == 0xFF &&
           ack[3] == 0x00 && ack[4] == 0xFF && ack[5] == 0x00;
}

static void ` + prefix + `_send_cmd(const char *bus, const uint8_t *cmd, int cmdlen)
{
    uint8_t frame[64];
    int n = ` + prefix + `_build_frame(cmd, cmdlen, frame, (int)sizeof(frame));
    if (n > 0) tile_i2c_write_raw(bus, 0x24, frame, n);
}

static int ` + prefix + `_wait_ack(const char *bus);
static int ` + prefix + `_read_response(const char *bus, uint8_t *out, int cap);

static void ` + prefix + `_init(const char *bus)
{
    const uint8_t sam[4] = {0x14, 0x01, 0x00, 0x00}; /* SAMCONFIGURATION: normal, IRQ off */
    uint8_t resp[32];
    ` + prefix + `_send_cmd(bus, sam, 4);
    if (` + prefix + `_wait_ack(bus)) (void)` + prefix + `_read_response(bus, resp, (int)sizeof(resp));
}

static int ` + prefix + `_wait_ack(const char *bus)
{
    uint8_t ack[7];
    int guard = 50;
    while (guard-- > 0) {
        int got = tile_i2c_read_bytes(bus, 0x24, ack, 7);
        if (got == 7 && ack[0] == 0x01) {
            return ack[1] == 0x00 && ack[2] == 0x00 && ack[3] == 0xFF &&
                   ack[4] == 0x00 && ack[5] == 0xFF && ack[6] == 0x00;
        }
        tile_delay_ms(1);
    }
    return 0;
}

static uint8_t ` + prefix + `_g_uid[4] = {0, 0, 0, 0};

/* 读取一帧 PN532 响应：单次 I2C 事务完整读出，避免 STOP 中断响应帧；out[0]=TF(0xD5) */
static int ` + prefix + `_read_response(const char *bus, uint8_t *out, int cap)
{
    uint8_t raw[64];
    int guard = 80, len, got, want, i;
    if (!out || cap < 8) return 0;
    want = cap + 8;
    if (want > (int)sizeof(raw)) want = (int)sizeof(raw);
    for (;;) {
        got = tile_i2c_read_bytes(bus, 0x24, raw, want);
        if (got >= 8 && raw[0] == 0x01 && raw[1] == 0x00 && raw[2] == 0x00 && raw[3] == 0xFF) break;
        if (--guard <= 0) return 0;
        tile_delay_ms(1);
    }
    len = raw[4];
    if (len < 2 || ((raw[4] + raw[5]) & 0xFF) != 0 || len > cap || 6 + len > got) return 0;
    for (i = 0; i < len; ++i) out[i] = raw[6 + i];
    return len;
}

static int ` + prefix + `_read_firmware(const char *bus, uint8_t *ver, int *build)
{
    const uint8_t cmd[1] = {0x02}; /* GetFirmwareVersion */
    uint8_t resp[32];
    int n;
    ` + prefix + `_send_cmd(bus, cmd, 1);
    if (!` + prefix + `_wait_ack(bus)) return 0;
    n = ` + prefix + `_read_response(bus, resp, (int)sizeof(resp));
    if (n < 6 || resp[0] != 0xD5 || resp[1] != 0x03) return 0;
    if (ver) *ver = resp[3];
    if (build) *build = ((int)resp[3] << 8) | (int)resp[4];
    return 1;
}

static int ` + prefix + `_read_passive_target(const char *bus, uint8_t *uid, int *uid_len)
{
    const uint8_t cmd[3] = {0x4A, 0x01, 0x00}; /* InListPassiveTarget, 1 card, 106kbps */
    uint8_t resp[32];
    int n, cap, idlen, i;
    ` + prefix + `_send_cmd(bus, cmd, 3);
    if (!` + prefix + `_wait_ack(bus)) return 0;
    n = ` + prefix + `_read_response(bus, resp, (int)sizeof(resp));
    /* D5 4B NbTg=1 Tg=1 SENS_RES(2) SEL_RES NFCIDLength NFCID... */
    if (n < 9 || resp[0] != 0xD5 || resp[1] != 0x4B || resp[2] < 1) return 0;
    idlen = resp[7];
    if (idlen <= 0 || idlen > 10 || 8 + idlen > n) return 0;
    cap = (uid_len && *uid_len > 0) ? *uid_len : 4;
    if (cap > idlen) cap = idlen;
    if (uid && cap > 0) {
        for (i = 0; i < cap; ++i) uid[i] = resp[8 + i];
    }
    for (i = 0; i < 4 && i < idlen; ++i) ` + prefix + `_g_uid[i] = resp[8 + i];
    if (uid_len) *uid_len = cap;
    return 1;
}

static void ` + prefix + `_mifare_auth(const char *bus, uint8_t block, const uint8_t key[6], int key_b)
{
    uint8_t cmd[14];
    uint8_t resp[32];
    uint8_t i;
    cmd[0] = 0x40; cmd[1] = 0x01; /* InDataExchange */
    cmd[2] = key_b ? 0x61 : 0x60; /* MIFARE_AUTH_KEY_A / KEY_B */
    cmd[3] = block;
    for (i = 0; i < 6; ++i) cmd[4 + i] = key ? key[i] : 0xFF;
    for (i = 0; i < 4; ++i) cmd[10 + i] = ` + prefix + `_g_uid[i];
    ` + prefix + `_send_cmd(bus, cmd, 14);
    if (` + prefix + `_wait_ack(bus)) (void)` + prefix + `_read_response(bus, resp, (int)sizeof(resp));
}

static int ` + prefix + `_mifare_read_block(const char *bus, uint8_t block, uint8_t data[16])
{
    uint8_t cmd[4] = {0x40, 0x01, 0x30, block}; /* 0x40 InDataExchange + MIFARE_CMD_READ 0x30 */
    uint8_t resp[32];
    int n, i;
    ` + prefix + `_send_cmd(bus, cmd, 4);
    if (!` + prefix + `_wait_ack(bus)) return 0;
    n = ` + prefix + `_read_response(bus, resp, (int)sizeof(resp));
    /* D5 41 status(0x00=OK) data[16] DCS */
    if (n < 19 || resp[0] != 0xD5 || resp[1] != 0x41 || resp[2] != 0x00) return 0;
    if (data) for (i = 0; i < 16; ++i) data[i] = resp[3 + i];
    return 1;
}
`)
}

// updated 2026-12-26: miguelbalboa/rfid src/MFRC522.h/.cpp + NXP MFRC522 datasheet
func writeP1MFRC522(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: miguelbalboa/rfid MFRC522.h/.cpp + NXP MFRC522 datasheet
 * SPI 地址帧: [addr<<1], bit7=1 读 / bit7=0 写，bit0 恒 0。
 * 命令: PCD_IDLE=0x00, CALCCRC=0x03, TRANSMIT=0x04, RECEIVE=0x08,
 * TRANSCEIVE=0x0C, AUTHENT=0x0E, RESET=0x0F。
 * MIFARE: 密钥认证 0x60(KeyA)/0x61(KeyB), 读块 0x30。
 * 同族复用: MFRC523 / MFRC531 / CLRC632 寄存器与命令集兼容。 */
#define ` + prefix + `_CMD_IDLE     0x00
#define ` + prefix + `_CMD_CALCCRC  0x03
#define ` + prefix + `_CMD_TRANSMIT 0x04
#define ` + prefix + `_CMD_RECEIVE  0x08
#define ` + prefix + `_CMD_TRANSCEIVE 0x0C
#define ` + prefix + `_CMD_AUTHENT  0x0E
#define ` + prefix + `_CMD_RESET    0x0F
#define ` + prefix + `_PICC_REQA    0x26
#define ` + prefix + `_PICC_SEL_CL1 0x93
#define ` + prefix + `_PICC_AUTH_A  0x60
#define ` + prefix + `_PICC_AUTH_B  0x61
#define ` + prefix + `_PICC_MF_READ 0x30

static const char *` + prefix + `_g_spi = "SPI1";
static const char *` + prefix + `_g_cs  = "PA4";

static void ` + prefix + `_write_reg(uint8_t reg, uint8_t val)
{
    tile_gpio_write(` + prefix + `_g_cs, 0);
    tile_spi_transfer(` + prefix + `_g_spi, (uint8_t)((reg << 1) & 0x7EU));
    tile_spi_transfer(` + prefix + `_g_spi, val);
    tile_gpio_write(` + prefix + `_g_cs, 1);
}

static uint8_t ` + prefix + `_read_reg(uint8_t reg)
{
    uint8_t v;
    tile_gpio_write(` + prefix + `_g_cs, 0);
    tile_spi_transfer(` + prefix + `_g_spi, (uint8_t)(0x80U | ((reg << 1) & 0x7EU)));
    v = tile_spi_transfer(` + prefix + `_g_spi, 0x00);
    tile_gpio_write(` + prefix + `_g_cs, 1);
    return v;
}

static void ` + prefix + `_init(const char *spi, const char *cs)
{
    if (spi && spi[0]) ` + prefix + `_g_spi = spi;
    if (cs && cs[0]) ` + prefix + `_g_cs = cs;
    tile_gpio_init(` + prefix + `_g_cs, TILE_GPIO_OUT_PP);
    tile_gpio_write(` + prefix + `_g_cs, 1);
    ` + prefix + `_write_reg(0x01, ` + prefix + `_CMD_RESET);
    tile_delay_ms(50);
    ` + prefix + `_write_reg(0x2A, 0x8D); /* TModeReg: TAuto=1, prescaler high nibble */
    ` + prefix + `_write_reg(0x2B, 0x3E); /* TPrescalerReg: 40kHz timer */
    ` + prefix + `_write_reg(0x2D, 0x30); /* TReloadRegL */
    ` + prefix + `_write_reg(0x2C, 0x00); /* TReloadRegH */
    ` + prefix + `_write_reg(0x15, 0x40); /* TxASKReg: 100% ASK */
    ` + prefix + `_write_reg(0x11, 0x3D); /* ModeReg: CRC preset 0x6363 */
    ` + prefix + `_write_reg(0x14, (uint8_t)(` + prefix + `_read_reg(0x14) | 0x03)); /* TxControlReg: antenna on */
}

static int ` + prefix + `_transceive(const uint8_t *tx, int txlen, uint8_t *rx, int *rxlen)
{
    uint8_t irq;
    int i, n;
    if (!tx || txlen <= 0 || txlen > 64) return 0;
    ` + prefix + `_write_reg(0x04, 0x7F); /* ComIrqReg: clear all pending IRQs */
    ` + prefix + `_write_reg(0x0A, 0x80); /* FIFOLevelReg: FlushBuffer */
    for (i = 0; i < txlen; ++i) ` + prefix + `_write_reg(0x09, tx[i]); /* FIFODataReg */
    ` + prefix + `_write_reg(0x01, ` + prefix + `_CMD_TRANSCEIVE);
    ` + prefix + `_write_reg(0x0D, (uint8_t)(` + prefix + `_read_reg(0x0D) | 0x80U)); /* BitFramingReg: StartSend */
    irq = 0;
    for (i = 0; i < 2000; ++i) {
        irq = ` + prefix + `_read_reg(0x04); /* ComIrqReg */
        if (irq & 0x30) break; /* RxIRq | IdleIRq */
        tile_delay_ms(1);
    }
    ` + prefix + `_write_reg(0x0D, (uint8_t)(` + prefix + `_read_reg(0x0D) & 0x7FU)); /* clear StartSend */
    if (!(irq & 0x30)) {
        ` + prefix + `_write_reg(0x01, ` + prefix + `_CMD_IDLE);
        return 0; /* transceive timeout: do not return stale FIFO data */
    }
    ` + prefix + `_write_reg(0x01, ` + prefix + `_CMD_IDLE);
    if (` + prefix + `_read_reg(0x06) & 0x1F) return 0; /* ErrorReg: all error bits */
    n = ` + prefix + `_read_reg(0x0A) & 0x7F; /* FIFOLevelReg */
    if (rx && rxlen && *rxlen > 0) {
        if (n > *rxlen) n = *rxlen;
        *rxlen = n;
        for (i = 0; i < n; ++i) rx[i] = ` + prefix + `_read_reg(0x09);
    }
    return 1;
}

static int ` + prefix + `_request_a(uint8_t atqa[2])
{
    uint8_t req = ` + prefix + `_PICC_REQA;
    int len = 2, ok;
    ` + prefix + `_write_reg(0x0D, 0x07); /* 7-bit short frame for REQA */
    ok = ` + prefix + `_transceive(&req, 1, atqa, &len) && len == 2;
    ` + prefix + `_write_reg(0x0D, 0x00);
    return ok;
}

static int ` + prefix + `_mifare_auth(const uint8_t uid[4], uint8_t block, const uint8_t key[6], int key_b)
{
    uint8_t cmd[12], irq = 0;
    int i;
    if (!uid) return 0;
    cmd[0] = key_b ? ` + prefix + `_PICC_AUTH_B : ` + prefix + `_PICC_AUTH_A;
    cmd[1] = block;
    for (i = 0; i < 6; ++i) cmd[2 + i] = key ? key[i] : 0xFF;
    for (i = 0; i < 4; ++i) cmd[8 + i] = uid[i];
    ` + prefix + `_write_reg(0x01, ` + prefix + `_CMD_IDLE);
    ` + prefix + `_write_reg(0x04, 0x7F);
    ` + prefix + `_write_reg(0x0A, 0x80);
    for (i = 0; i < 12; ++i) ` + prefix + `_write_reg(0x09, cmd[i]);
    ` + prefix + `_write_reg(0x01, ` + prefix + `_CMD_AUTHENT);
    for (i = 0; i < 200; ++i) {
        irq = ` + prefix + `_read_reg(0x04);
        if (irq & 0x10) break; /* IdleIRq */
        tile_delay_ms(1);
    }
    ` + prefix + `_write_reg(0x01, ` + prefix + `_CMD_IDLE);
    return (irq & 0x10) && !(` + prefix + `_read_reg(0x06) & 0x1F) && (` + prefix + `_read_reg(0x08) & 0x08);
}

static int ` + prefix + `_mifare_read_block(uint8_t block, uint8_t data[16])
{
    uint8_t cmd[2] = {` + prefix + `_PICC_MF_READ, block};
    int len = 18; /* 16 字节数据 + 2 字节 CRC */
    uint8_t buf[18];
    if (!` + prefix + `_transceive(cmd, 2, buf, &len) || len < 16) return 0;
    if (data) { int i; for (i = 0; i < 16; ++i) data[i] = buf[i]; }
    return 1;
}
`)
}

// updated 2026-12-26: thotro/arduino-dw1000 DW1000.h/.cpp + DW1000 User Manual
func writeP1DW1000(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: thotro/arduino-dw1000 DW1000.h/.cpp + DW1000 User Manual
 * SPI 长地址帧: 首字节 bit7=WRITE(1)/READ(0), bit6=SUB(1),
 * 低 6 位=register file (0x00 DEV_ID, 0x01 CLK_CTRL, 0x02 CHAN_CTRL,
 * 0x04 TX_FCTRL, 0x0E FCTRL, 0x0F SYS_CTRL, 0x11 AAT, 0x15 RX_TIME, ...).
 * sub-address < 128 时 1 字节, >= 128 时 2 字节 (bit7 置 1 表示扩展)。
 * Two-Way Ranging (DS-TWR 非对称公式, DW1000 User Manual / arduino-dw1000):
 *   round1 = t4 - t1, reply1 = t3 - t2,
 *   round2 = t6 - t3, reply2 = t5 - t4,
 *   ToF = (round1*round2 - reply1*reply2) / (round1+round2+reply1+reply2)
 *   dist = ToF * 0.0046917639786159 m (499.2MHz * 128 * c)
 * 同族复用: DW3000/DWM3000 保留长地址 SPI 帧与 DEV_ID 0x00，
 * 但时钟/发射功率/通道寄存器定义改变，需按 Qorvo DW3000 UM 替换寄存器号。 */
#define ` + prefix + `_SPI_WRITE      0x80U
#define ` + prefix + `_SPI_READ       0x00U
#define ` + prefix + `_SPI_WRITE_SUB  0xC0U
#define ` + prefix + `_SPI_READ_SUB   0x40U
#define ` + prefix + `_DEV_ID         0x00
#define ` + prefix + `_SYS_CFG        0x04
#define ` + prefix + `_TX_FCTRL       0x08
#define ` + prefix + `_TX_BUF         0x09
#define ` + prefix + `_DX_TIME        0x0A
#define ` + prefix + `_SYS_CTRL       0x0D
#define ` + prefix + `_SYS_MASK       0x0E
#define ` + prefix + `_SYS_STATUS     0x0F
#define ` + prefix + `_RX_FINFO       0x10
#define ` + prefix + `_RX_BUF         0x11
#define ` + prefix + `_RX_TIME        0x15
#define ` + prefix + `_CHAN_CTRL      0x1F
#define ` + prefix + `_DIST_PER_TICK  0.0046917639786159

static const char *` + prefix + `_g_spi = "SPI1";
static const char *` + prefix + `_g_cs  = "PA4";

static void ` + prefix + `_init(const char *spi, const char *cs)
{
    if (spi && spi[0]) ` + prefix + `_g_spi = spi;
    if (cs && cs[0]) ` + prefix + `_g_cs = cs;
    tile_gpio_init(` + prefix + `_g_cs, TILE_GPIO_OUT_PP);
    tile_gpio_write(` + prefix + `_g_cs, 1);
}
static void ` + prefix + `_cs(int level) { tile_gpio_write(` + prefix + `_g_cs, level); }

static void ` + prefix + `_read(const char *spi, const char *cs, uint8_t reg, uint16_t sub, uint8_t *buf, int len)
{
    int i;
    if (sub == 0xFF) {
        tile_gpio_write(cs, 0);
        tile_spi_transfer(spi, (uint8_t)(` + prefix + `_SPI_READ | reg));
    } else {
        tile_gpio_write(cs, 0);
        tile_spi_transfer(spi, (uint8_t)(` + prefix + `_SPI_READ_SUB | reg));
        if (sub < 128) tile_spi_transfer(spi, (uint8_t)sub);
        else {
            tile_spi_transfer(spi, (uint8_t)(0x80U | (sub >> 8)));
            tile_spi_transfer(spi, (uint8_t)(sub & 0xFFU));
        }
    }
    for (i = 0; i < len; ++i) buf[i] = tile_spi_transfer(spi, 0x00);
    tile_gpio_write(cs, 1);
}

static void ` + prefix + `_write(const char *spi, const char *cs, uint8_t reg, uint16_t sub, const uint8_t *buf, int len)
{
    int i;
    if (sub == 0xFF) {
        tile_gpio_write(cs, 0);
        tile_spi_transfer(spi, (uint8_t)(` + prefix + `_SPI_WRITE | reg));
    } else {
        tile_gpio_write(cs, 0);
        tile_spi_transfer(spi, (uint8_t)(` + prefix + `_SPI_WRITE_SUB | reg));
        if (sub < 128) tile_spi_transfer(spi, (uint8_t)sub);
        else {
            tile_spi_transfer(spi, (uint8_t)(0x80U | (sub >> 8)));
            tile_spi_transfer(spi, (uint8_t)(sub & 0xFFU));
        }
    }
    for (i = 0; i < len; ++i) tile_spi_transfer(spi, buf[i]);
    tile_gpio_write(cs, 1);
}

static uint32_t ` + prefix + `_read_dev_id(const char *spi, const char *cs)
{
    uint8_t b[4] = {0, 0, 0, 0};
    ` + prefix + `_read(spi, cs, ` + prefix + `_DEV_ID, 0xFF, b, 4);
    /* DW1000 registers are little-endian (DEV_ID = 0xDECA0130). */
    return ((uint32_t)b[3] << 24) | ((uint32_t)b[2] << 16) | ((uint32_t)b[1] << 8) | b[0];
}

/* DS-TWR 测距公式，时间戳单位均为 DW1000 40-bit 时隙 (约 15.65 ps)。 */
static double ` + prefix + `_twr_distance_m(int64_t t1, int64_t t2, int64_t t3, int64_t t4, int64_t t5, int64_t t6)
{
    double round1 = (double)(t4 - t1);
    double reply1 = (double)(t3 - t2);
    double round2 = (double)(t6 - t3);
    double reply2 = (double)(t5 - t4);
    double denom = round1 + round2 + reply1 + reply2;
    if (denom <= 0.0) return -1.0;
    return ((round1 * round2 - reply1 * reply2) / denom) * ` + prefix + `_DIST_PER_TICK;
}
`)
}

// updated 2026-12-26: DWM1001 / DWM1001-API TWR UART (local media independent)
func writeP1DWM1001(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: Qorvo DWM1001 / DWM1001-API (UART / TWR)
 * DWM1001 模块默认协议为二进制 TLV (不是标准 AT 命令集)，通过 UART 收发
 * location / ranging 帧；具体帧格式需 DWM1001-API 或 DRTLS 协议授权。
 * 此处提供 UART 桥接与原始帧读写接口；测距解算保留 DS-TWR 公式。
 * 注意：完整 PANS/DRTLS 协议栈需 Qorvo 官方 SDK，禁止臆造私有 TLV。 */
static const char *` + prefix + `_g_uart = "USART2";
/* 全局总线实例由生成工程 HAL 初始化；此处仅作占位引用避免未使用告警 */
static const char *` + prefix + `_g_uart_ref(void) { return ` + prefix + `_g_uart; }

static void ` + prefix + `_init(const char *uart) { if (uart && uart[0]) ` + prefix + `_g_uart = uart; }
static int ` + prefix + `_send(const uint8_t *data, int len)
{
    if (!data || len <= 0) return 0;
    tile_uart_send_bytes(` + prefix + `_g_uart, data, len);
    return len;
}
static int ` + prefix + `_recv(uint8_t *buf, int max_len) { return tile_uart_recv(` + prefix + `_g_uart, buf, max_len); }
/* 需厂商协议授权/人工确认: DWM1001 TLV 命令字与 payload 编码 */
`)
}

// updated 2026-12-26: adafruit/Adafruit_CircuitPython_SSD1680 adafruit_ssd1680.py
func writeP1EPaper(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: adafruit/Adafruit_CircuitPython_SSD1680 adafruit_ssd1680.py
 * + SSD1680 / SSD1608 / UC8151D datasheets
 * SPI 命令: 0x12 软复位, 0x11 RAM 数据入口模式, 0x21 显示更新控制,
 * 0x22 显示更新模式, 0x24 写 BW RAM, 0x26 写 RED RAM, 0x32 写 LUT,
 * 0x44/0x45 RAM X/Y 地址窗口, 0x4E/0x4F 光标, 0x20 主刷新 (SSD1680)。
 * BUSY 引脚高电平表示忙；UC8151D/SSD1608 共用大部分命令，刷新参数需按屏体 LUT 调整。
 * 同族复用: SSD1680/SSD1681/SSD1608/UC8151D/IL0373 共用命令子集。 */
#define ` + prefix + `_CMD_SWRESET     0x12
#define ` + prefix + "_CMD_ENTRYMODE   0x11\n#define " + prefix + `_CMD_DISP_CTRL1  0x21
#define ` + prefix + `_CMD_UPD_CTRL    0x22
#define ` + prefix + `_CMD_WRITE_BW    0x24
#define ` + prefix + `_CMD_WRITE_RED   0x26
#define ` + prefix + `_CMD_WRITE_LUT   0x32
#define ` + prefix + `_CMD_RAM_XWIN    0x44
#define ` + prefix + `_CMD_RAM_YWIN    0x45
#define ` + prefix + `_CMD_RAM_XPTR    0x4E
#define ` + prefix + `_CMD_RAM_YPTR    0x4F
#define ` + prefix + `_CMD_REFRESH     0x20

static const char *` + prefix + `_g_spi  = "SPI1";
static const char *` + prefix + `_g_cs   = "PA4";
static const char *` + prefix + `_g_dc   = "PA3";
static const char *` + prefix + `_g_rst  = "PA2";
static const char *` + prefix + `_g_busy = "PA1";

static void ` + prefix + `_cmd(uint8_t c)
{
    tile_gpio_write(` + prefix + `_g_dc, 0);
    tile_gpio_write(` + prefix + `_g_cs, 0);
    tile_spi_transfer(` + prefix + `_g_spi, c);
    tile_gpio_write(` + prefix + `_g_cs, 1);
}

static void ` + prefix + `_data(uint8_t d)
{
    tile_gpio_write(` + prefix + `_g_dc, 1);
    tile_gpio_write(` + prefix + `_g_cs, 0);
    tile_spi_transfer(` + prefix + `_g_spi, d);
    tile_gpio_write(` + prefix + `_g_cs, 1);
}

static void ` + prefix + `_wait_busy(void)
{
    unsigned guard = 0;
    while (tile_gpio_read(` + prefix + `_g_busy) && guard++ < 10000U) tile_delay_ms(1);
}

static void ` + prefix + `_init(const char *spi, const char *cs, const char *dc, const char *rst, const char *busy)
{
    if (spi && spi[0]) ` + prefix + `_g_spi = spi;
    if (cs && cs[0]) ` + prefix + `_g_cs = cs;
    if (dc && dc[0]) ` + prefix + `_g_dc = dc;
    if (rst && rst[0]) ` + prefix + `_g_rst = rst;
    if (busy && busy[0]) ` + prefix + `_g_busy = busy;
    tile_gpio_init(` + prefix + `_g_cs, TILE_GPIO_OUT_PP);
    tile_gpio_init(` + prefix + `_g_dc, TILE_GPIO_OUT_PP);
    tile_gpio_init(` + prefix + `_g_rst, TILE_GPIO_OUT_PP);
    tile_gpio_init(` + prefix + `_g_busy, TILE_GPIO_IN_PULLDOWN);
    tile_gpio_write(` + prefix + `_g_rst, 0); tile_delay_ms(10);
    tile_gpio_write(` + prefix + `_g_rst, 1); tile_delay_ms(20);
    ` + prefix + `_cmd(` + prefix + `_CMD_SWRESET);
    ` + prefix + `_wait_busy();
    /* 初始化序列核对自 Adafruit_SSD1680 _START_SEQUENCE */
    ` + prefix + `_cmd(` + prefix + `_CMD_ENTRYMODE); ` + prefix + `_data(0x03);
    ` + prefix + `_cmd(0x3C); ` + prefix + `_data(0x03);        /* border */
    ` + prefix + `_cmd(0x2C); ` + prefix + `_data(0x36);        /* VCOM */
    ` + prefix + `_cmd(0x01); ` + prefix + `_data(0x27); ` + prefix + `_data(0x01); ` + prefix + `_data(0x00); /* MUX=295 (296 lines) */
    ` + prefix + `_cmd(` + prefix + `_CMD_RAM_XPTR); ` + prefix + `_data(0x01);
    ` + prefix + `_cmd(` + prefix + `_CMD_RAM_YPTR); ` + prefix + `_data(0x00); ` + prefix + `_data(0x00);
}

static void ` + prefix + `_display(const uint8_t *bw, int bytes, const uint8_t *red)
{
    int i;
    ` + prefix + `_cmd(` + prefix + `_CMD_RAM_XWIN); ` + prefix + `_data(0x00); ` + prefix + `_data(0x1F);
    ` + prefix + `_cmd(` + prefix + `_CMD_RAM_YWIN); ` + prefix + `_data(0x00); ` + prefix + `_data(0x00);
    ` + prefix + `_data(0x27); ` + prefix + `_data(0x01);
    ` + prefix + `_cmd(` + prefix + `_CMD_RAM_XPTR); ` + prefix + `_data(0x00);
    ` + prefix + `_cmd(` + prefix + `_CMD_RAM_YPTR); ` + prefix + `_data(0x00); ` + prefix + `_data(0x00);
    ` + prefix + `_cmd(` + prefix + `_CMD_WRITE_BW);
    for (i = 0; i < bytes; ++i) ` + prefix + `_data(bw ? bw[i] : 0xFF);
    if (red) {
        ` + prefix + `_cmd(` + prefix + `_CMD_RAM_XPTR); ` + prefix + `_data(0x00);
        ` + prefix + `_cmd(` + prefix + `_CMD_RAM_YPTR); ` + prefix + `_data(0x00); ` + prefix + `_data(0x00);
        ` + prefix + `_cmd(` + prefix + `_CMD_WRITE_RED);
        for (i = 0; i < bytes; ++i) ` + prefix + `_data(red[i]);
    }
    ` + prefix + `_cmd(` + prefix + `_CMD_UPD_CTRL); ` + prefix + `_data(0xF4);
    ` + prefix + `_cmd(` + prefix + `_CMD_REFRESH);
    ` + prefix + `_wait_busy();
}
`)
}

// updated 2026-12-26: ST7735S / GC9A01 / ILI9488 common MIPI DCS commands
func writeP1TFT(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: ST7735S / GC9A01 / ILI9488 MIPI DCS datasheets
 * 0x01 SWRESET, 0x11 SLPOUT, 0x29 DISPON, 0x2A CASET, 0x2B RASET, 0x2C RAMWR。
 * 同族复用: ST7789/ST7735/GC9A01/ILI9341/ILI9488 共用此命令子集；
 * 像素格式 (RGB565/RGB666) 与 MADCTL 0x36 参数按屏体调整。 */
#define ` + prefix + `_SWRESET 0x01
#define ` + prefix + `_SLPOUT  0x11
#define ` + prefix + `_DISPON  0x29
#define ` + prefix + `_CASET   0x2A
#define ` + prefix + `_RASET   0x2B
#define ` + prefix + `_RAMWR   0x2C

static const char *` + prefix + `_g_spi = "SPI1";
static const char *` + prefix + `_g_cs  = "PA4";
static const char *` + prefix + `_g_dc  = "PA3";
static const char *` + prefix + `_g_rst = "PA2";

static void ` + prefix + `_cmd(uint8_t c)
{
    tile_gpio_write(` + prefix + `_g_dc, 0);
    tile_gpio_write(` + prefix + `_g_cs, 0);
    tile_spi_transfer(` + prefix + `_g_spi, c);
    tile_gpio_write(` + prefix + `_g_cs, 1);
}
static void ` + prefix + `_data(uint8_t d)
{
    tile_gpio_write(` + prefix + `_g_dc, 1);
    tile_gpio_write(` + prefix + `_g_cs, 0);
    tile_spi_transfer(` + prefix + `_g_spi, d);
    tile_gpio_write(` + prefix + `_g_cs, 1);
}
static void ` + prefix + `_init(const char *spi, const char *cs, const char *dc, const char *rst)
{
    if (spi && spi[0]) ` + prefix + `_g_spi = spi;
    if (cs && cs[0]) ` + prefix + `_g_cs = cs;
    if (dc && dc[0]) ` + prefix + `_g_dc = dc;
    if (rst && rst[0]) ` + prefix + `_g_rst = rst;
    tile_gpio_init(` + prefix + `_g_cs, TILE_GPIO_OUT_PP);
    tile_gpio_init(` + prefix + `_g_dc, TILE_GPIO_OUT_PP);
    tile_gpio_init(` + prefix + `_g_rst, TILE_GPIO_OUT_PP);
    tile_gpio_write(` + prefix + `_g_rst, 0); tile_delay_ms(10);
    tile_gpio_write(` + prefix + `_g_rst, 1); tile_delay_ms(120);
    ` + prefix + `_cmd(` + prefix + `_SWRESET); tile_delay_ms(150);
    ` + prefix + `_cmd(` + prefix + `_SLPOUT); tile_delay_ms(120);
    ` + prefix + `_cmd(0x3A); ` + prefix + `_data(0x55);       /* 16-bit RGB565 */
    ` + prefix + `_cmd(` + prefix + `_DISPON); tile_delay_ms(20);
}
static void ` + prefix + `_fill(uint16_t x0, uint16_t y0, uint16_t x1, uint16_t y1, uint8_t hi, uint8_t lo)
{
    uint16_t x, y;
    ` + prefix + `_cmd(` + prefix + `_CASET);
    ` + prefix + `_data((uint8_t)(x0 >> 8)); ` + prefix + `_data((uint8_t)(x0 & 0xFF));
    ` + prefix + `_data((uint8_t)(x1 >> 8)); ` + prefix + `_data((uint8_t)(x1 & 0xFF));
    ` + prefix + `_cmd(` + prefix + `_RASET);
    ` + prefix + `_data((uint8_t)(y0 >> 8)); ` + prefix + `_data((uint8_t)(y0 & 0xFF));
    ` + prefix + `_data((uint8_t)(y1 >> 8)); ` + prefix + `_data((uint8_t)(y1 & 0xFF));
    ` + prefix + `_cmd(` + prefix + `_RAMWR);
    for (y = y0; y <= y1; ++y) for (x = x0; x <= x1; ++x) {
        ` + prefix + `_data(hi); ` + prefix + `_data(lo);
    }
}
`)
}

// updated 2026-12-26: SH1106 / SSD1309 OLED command set
func writeP1OLED(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: SH1106 / SSD1309 datasheets
 * 0xAE DISPOFF, 0xAF DISPON, 0x20 地址模式, 0x81 对比度, 0x40 显示起始行,
 * 0xB0..0xB7 页地址, 0x00..0x0F 低列地址, 0x10..0x1F 高列地址。
 * 同族复用: SSD1306/SSD1309/SH1106/SH1107 共用页寻址命令；SH1106 列偏移 +2。 */
#define ` + prefix + `_DISPOFF 0xAE
#define ` + prefix + `_DISPON  0xAF
#define ` + prefix + `_ADDRMODE 0x20
#define ` + prefix + `_CONTRAST 0x81
#define ` + prefix + `_STARTLINE 0x40

static const char *` + prefix + `_g_i2c = "I2C1";
static uint8_t ` + prefix + `_g_addr = 0x3C;

static void ` + prefix + `_cmd(uint8_t c)
{
    unsigned char b[1] = { c };
    tile_i2c_write_bytes(` + prefix + `_g_i2c, ` + prefix + `_g_addr, 0x00, b, 1);
}
static void ` + prefix + `_init(const char *i2c, int addr)
{
    if (i2c && i2c[0]) ` + prefix + `_g_i2c = i2c;
    if (addr > 0) ` + prefix + `_g_addr = (uint8_t)addr;
    ` + prefix + `_cmd(` + prefix + `_DISPOFF);
    ` + prefix + `_cmd(` + prefix + `_ADDRMODE); ` + prefix + `_cmd(0x02); /* 页寻址 */
    ` + prefix + `_cmd(` + prefix + `_STARTLINE);
    ` + prefix + `_cmd(` + prefix + `_CONTRAST); ` + prefix + `_cmd(0xCF);
    ` + prefix + `_cmd(0xA1); ` + prefix + `_cmd(0xC8); /* 扫描方向 */
    ` + prefix + `_cmd(` + prefix + `_DISPON);
}
static void ` + prefix + `_set_page_col(uint8_t page, uint8_t col)
{
    ` + prefix + `_cmd((uint8_t)(0xB0 | (page & 0x0F)));
    ` + prefix + `_cmd((uint8_t)(0x00 | (col & 0x0F)));
    ` + prefix + `_cmd((uint8_t)(0x10 | ((col >> 4) & 0x0F)));
}
`)
}

func P1DFPlayerChecksum(cmd, p1, p2 byte) uint16 {
	return uint16(-int(0xFF+0x06+int(cmd)+int(p1)+int(p2)) & 0xFFFF)
}

// updated 2026-12-26: DFRobot/DFRobotDFPlayerMini DFRobotDFPlayerMini.cpp
func writeP1DFPlayer(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: DFRobot/DFRobotDFPlayerMini DFRobotDFPlayerMini.cpp
 * 帧: 7E FF 06 <cmd> <p1_hi> <p1_lo> <p2_hi> <p2_lo> <chk_hi> <chk_lo> EF
 * 校验和 = -(0xFF + 0x06 + cmd + p1_hi + p1_lo + p2_hi + p2_lo) & 0xFFFF。
 * 命令: 0x03 指定曲目播放, 0x06 音量(0..30), 0x0D 播放, 0x0E 暂停, 0x0F 停止。 */
#define ` + prefix + `_PLAY_TRACK 0x03
#define ` + prefix + `_SET_VOL    0x06
#define ` + prefix + `_PLAY       0x0D
#define ` + prefix + `_PAUSE      0x0E
#define ` + prefix + `_STOP       0x0F

static const char *` + prefix + `_g_uart = "USART2";

static void ` + prefix + `_frame(uint8_t cmd, uint8_t p1, uint8_t p2)
{
    uint8_t f[10];
    uint16_t chk = (uint16_t)(-(0xFF + 0x06 + cmd + p1 + p2) & 0xFFFF);
    f[0] = 0x7E; f[1] = 0xFF; f[2] = 0x06;
    f[3] = cmd; f[4] = 0x00; f[5] = p1; f[6] = p2;
    f[7] = (uint8_t)(chk >> 8); f[8] = (uint8_t)(chk & 0xFF); f[9] = 0xEF;
    tile_uart_send_bytes(` + prefix + `_g_uart, f, 10);
    tile_delay_ms(10);
}

static void ` + prefix + `_init(const char *uart) { if (uart && uart[0]) ` + prefix + `_g_uart = uart; }
static void ` + prefix + `_play_track(uint8_t track) { ` + prefix + `_frame(` + prefix + `_PLAY_TRACK, 0, track); }
static void ` + prefix + `_set_volume(uint8_t vol) { ` + prefix + `_frame(` + prefix + `_SET_VOL, 0, vol > 30 ? 30 : vol); }
static void ` + prefix + `_play(void) { ` + prefix + `_frame(` + prefix + `_PLAY, 0, 0); }
static void ` + prefix + `_pause(void) { ` + prefix + `_frame(` + prefix + `_PAUSE, 0, 0); }
static void ` + prefix + `_stop(void) { ` + prefix + `_frame(` + prefix + `_STOP, 0, 0); }
`)
}

// updated 2026-12-26: SYN6288 datasheet / DFRobot Syn6288 frame format
func writeP1SYN6288(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: SYN6288 语音合成芯片手册 (帧头 0xFD)
 * 帧: FD <len_hi> <len_lo> <cmd> <para> <GB2312/GBK text>
 * len = 2 + 1 + 1 + strlen(text); 命令 0x01 合成播放, 0x02 停止合成,
 * para 高 4 位为音量(0..F), 低 4 位为语速/音调/背景音控制。 */
#define ` + prefix + `_CMD_SPEAK 0x01
#define ` + prefix + `_CMD_STOP  0x02

static const char *` + prefix + `_g_uart = "USART2";
static void ` + prefix + `_init(const char *uart) { if (uart && uart[0]) ` + prefix + `_g_uart = uart; }
static void ` + prefix + `_speak(const char *gbk_text, uint8_t volume)
{
    uint8_t hdr[5], xsum = 0;
    int len, i;
    if (!gbk_text) return;
    len = (int)strlen(gbk_text);
    hdr[0] = 0xFD;
    hdr[1] = (uint8_t)((len + 3) >> 8);
    hdr[2] = (uint8_t)((len + 3) & 0xFF);
    hdr[3] = ` + prefix + `_CMD_SPEAK;
    hdr[4] = (uint8_t)((volume & 0x0F) << 4);
    for (i = 0; i < 5; ++i) xsum ^= hdr[i];
    for (i = 0; i < len; ++i) xsum ^= (uint8_t)gbk_text[i];
    tile_uart_send_bytes(` + prefix + `_g_uart, hdr, 5);
    tile_uart_send_bytes(` + prefix + `_g_uart, (const uint8_t *)gbk_text, len);
    tile_uart_send_bytes(` + prefix + `_g_uart, &xsum, 1);
}
static void ` + prefix + `_stop(void)
{
    uint8_t f[6] = {0xFD, 0x00, 0x03, ` + prefix + `_CMD_STOP, 0x00, 0x00};
    f[5] = (uint8_t)(f[0] ^ f[1] ^ f[2] ^ f[3] ^ f[4]);
    tile_uart_send_bytes(` + prefix + `_g_uart, f, 6);
}
`)
}

// updated 2026-12-26: adafruit/Adafruit_VS1053_Library Adafruit_VS1053.h
func writeP1VS1053(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: adafruit/Adafruit_VS1053_Library Adafruit_VS1053.h/.cpp + VLSI VS1053b datasheet
 * SCI 帧: 0x02 写 / 0x03 读 + 寄存器地址 + 16-bit 大端数据。
 * SCI_MODE=0x00, SCI_STATUS=0x01, SCI_BASS=0x02, SCI_CLOCKF=0x03,
 * SCI_DECODE_TIME=0x04, SCI_AUDATA=0x05, SCI_HDAT0=0x08, SCI_HDAT1=0x09,
 * SCI_VOL=0x0B (高字节左声道, 低字节右声道, 0=最大, 0xFFFF=静音)。
 * SDI 数据发送首字节为 0x00 调度字节，后跟 MP3/WAV 数据块。 */
#define ` + prefix + `_SCI_READ  0x03
#define ` + prefix + `_SCI_WRITE 0x02
#define ` + prefix + `_SCI_MODE  0x00
#define ` + prefix + `_SCI_STATUS 0x01
#define ` + prefix + `_SCI_BASS  0x02
#define ` + prefix + `_SCI_CLOCKF 0x03
#define ` + prefix + `_SCI_DECODE_TIME 0x04
#define ` + prefix + `_SCI_AUDATA 0x05
#define ` + prefix + `_SCI_HDAT0 0x08
#define ` + prefix + `_SCI_HDAT1 0x09
#define ` + prefix + `_SCI_VOL   0x0B

static const char *` + prefix + `_g_sci = "SPI1";
static const char *` + prefix + `_g_cs_sci = "PA4";
static const char *` + prefix + `_g_cs_sdi = "PA3";

static uint16_t ` + prefix + `_sci_read(uint8_t reg)
{
    uint8_t hi, lo;
    tile_gpio_write(` + prefix + `_g_cs_sdi, 1);
    tile_gpio_write(` + prefix + `_g_cs_sci, 0);
    tile_spi_transfer(` + prefix + `_g_sci, ` + prefix + `_SCI_READ);
    tile_spi_transfer(` + prefix + `_g_sci, reg);
    hi = tile_spi_transfer(` + prefix + `_g_sci, 0);
    lo = tile_spi_transfer(` + prefix + `_g_sci, 0);
    tile_gpio_write(` + prefix + `_g_cs_sci, 1);
    return (uint16_t)(((uint16_t)hi << 8) | lo);
}

static void ` + prefix + `_sci_write(uint8_t reg, uint16_t val)
{
    tile_gpio_write(` + prefix + `_g_cs_sdi, 1);
    tile_gpio_write(` + prefix + `_g_cs_sci, 0);
    tile_spi_transfer(` + prefix + `_g_sci, ` + prefix + `_SCI_WRITE);
    tile_spi_transfer(` + prefix + `_g_sci, reg);
    tile_spi_transfer(` + prefix + `_g_sci, (uint8_t)(val >> 8));
    tile_spi_transfer(` + prefix + `_g_sci, (uint8_t)(val & 0xFF));
    tile_gpio_write(` + prefix + `_g_cs_sci, 1);
}

static void ` + prefix + `_sdi_send(const uint8_t *data, int len)
{
    int i;
    if (!data || len <= 0) return;
    tile_gpio_write(` + prefix + `_g_cs_sci, 1);
    tile_gpio_write(` + prefix + `_g_cs_sdi, 0);
    for (i = 0; i < len; ++i) tile_spi_transfer(` + prefix + `_g_sci, data[i]);
    tile_gpio_write(` + prefix + `_g_cs_sdi, 1);
}

static void ` + prefix + `_init(const char *spi, const char *cs_sci, const char *cs_sdi)
{
    if (spi && spi[0]) ` + prefix + `_g_sci = spi;
    if (cs_sci && cs_sci[0]) ` + prefix + `_g_cs_sci = cs_sci;
    if (cs_sdi && cs_sdi[0]) ` + prefix + `_g_cs_sdi = cs_sdi;
    tile_gpio_init(` + prefix + `_g_cs_sci, TILE_GPIO_OUT_PP);
    tile_gpio_init(` + prefix + `_g_cs_sdi, TILE_GPIO_OUT_PP);
    tile_gpio_write(` + prefix + `_g_cs_sci, 1);
    tile_gpio_write(` + prefix + `_g_cs_sdi, 1);
    ` + prefix + `_sci_write(` + prefix + `_SCI_MODE, 0x0804); /* SM_SDINEW | SM_RESET */
    tile_delay_ms(20);
    ` + prefix + `_sci_write(` + prefix + `_SCI_CLOCKF, 0x9800); /* 3.5x clock */
    ` + prefix + `_sci_write(` + prefix + `_SCI_VOL, 0x2020);
}
`)
}

// updated 2026-12-26: adafruit/Adafruit_FRAM_I2C Adafruit_FRAM_I2C.cpp
func writeP1FRAM(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	capacity := 32768
	low := strings.ToLower(m.Chip + " " + m.Name)
	switch {
	case strings.Contains(low, "mb85rc64") || strings.Contains(low, "fm24cl64"):
		capacity = 8192
	case strings.Contains(low, "mb85rc128") || strings.Contains(low, "fm24cl128"):
		capacity = 16384
	case strings.Contains(low, "mb85rc512"):
		capacity = 65536
	}
	b.WriteString(`/* updated 2026-12-26: adafruit/Adafruit_FRAM_I2C Adafruit_FRAM_I2C.cpp
 * MB85RC256V: I2C 0x50 (7-bit), 标准 I2C 随机读/写；16-bit 地址高字节先发。
 * 同族复用: MB85RC64V/MB85RC128V/MB85RC512T/FM24CL64B 共用两字节地址协议。 */
#define ` + prefix + `_ADDR 0x50
#define ` + prefix + `_SIZE ` + fmt.Sprintf("%d", capacity) + `U

static int ` + prefix + `_write_bytes(const char *bus, uint16_t addr, const uint8_t *data, int len)
{
    int off = 0;
    uint8_t frame[18];
    if (!data || len <= 0 || (uint32_t)addr + (uint32_t)len > ` + prefix + `_SIZE) return 0;
    while (off < len) {
        int chunk = len - off;
        int i;
        if (chunk > 16) chunk = 16;
        frame[0] = (uint8_t)((addr + off) >> 8);
        frame[1] = (uint8_t)((addr + off) & 0xFFU);
        for (i = 0; i < chunk; ++i) frame[2 + i] = data[off + i];
        tile_i2c_write_raw(bus, ` + prefix + `_ADDR, frame, chunk + 2);
        off += chunk;
    }
    return len;
}

static int ` + prefix + `_read_bytes(const char *bus, uint16_t addr, uint8_t *data, int len)
{
    int got, off = 0;
    uint8_t sel[2];
    if (!data || len <= 0 || (uint32_t)addr + (uint32_t)len > ` + prefix + `_SIZE) return 0;
    while (off < len) {
        int chunk = len - off;
        if (chunk > 16) chunk = 16;
        sel[0] = (uint8_t)((addr + off) >> 8);
        sel[1] = (uint8_t)((addr + off) & 0xFFU);
        tile_i2c_write_raw(bus, ` + prefix + `_ADDR, sel, 2);
        got = tile_i2c_read_bytes(bus, ` + prefix + `_ADDR, data + off, chunk);
        if (got < chunk) return off > 0 ? off : 0;
        off += chunk;
    }
    return off;
}
`)
}

// updated 2026-12-26: JEDEC JESD251 / Winbond W25Qxx & GigaDevice GD25Qxx datasheets
func writeP1W25Q(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: JEDEC SPI NOR Flash 命令集 (W25Qxx / GD25Qxx)
 * 0x9F JEDEC ID, 0x03 READ, 0x02 PP (Page Program), 0x06 WREN,
 * 0x05 RDSR (WIP=bit0), 0x20 4KB 扇区擦除, 0x52 32KB 块擦除, 0xD8 64KB 块擦除。
 * 同族复用: W25Q16/32/64/128, GD25Q16/32/64/128 命令完全兼容。 */
#define ` + prefix + `_CMD_WREN   0x06
#define ` + prefix + `_CMD_RDSR   0x05
#define ` + prefix + `_CMD_READ   0x03
#define ` + prefix + `_CMD_PP     0x02
#define ` + prefix + `_CMD_SE     0x20
#define ` + prefix + `_CMD_BE32   0x52
#define ` + prefix + `_CMD_BE64   0xD8
#define ` + prefix + `_CMD_JEDEC  0x9F

static const char *` + prefix + `_g_spi = "SPI1";
static const char *` + prefix + `_g_cs  = "PA4";

static uint8_t ` + prefix + `_xfer(uint8_t v) { return tile_spi_transfer(` + prefix + `_g_spi, v); }
static void ` + prefix + `_cs(int level) { tile_gpio_write(` + prefix + `_g_cs, level); }

static void ` + prefix + `_init(const char *spi, const char *cs)
{
    if (spi && spi[0]) ` + prefix + `_g_spi = spi;
    if (cs && cs[0]) ` + prefix + `_g_cs = cs;
    tile_gpio_init(` + prefix + `_g_cs, TILE_GPIO_OUT_PP);
    tile_gpio_write(` + prefix + `_g_cs, 1);
}

static void ` + prefix + `_jedec_id(uint8_t id[3])
{
    int i;
    ` + prefix + `_cs(0);
    ` + prefix + `_xfer(` + prefix + `_CMD_JEDEC);
    for (i = 0; i < 3; ++i) id[i] = ` + prefix + `_xfer(0x00);
    ` + prefix + `_cs(1);
}

static uint8_t ` + prefix + `_read_status(void)
{
    uint8_t v;
    ` + prefix + `_cs(0); ` + prefix + `_xfer(` + prefix + `_CMD_RDSR);
    v = ` + prefix + `_xfer(0x00); ` + prefix + `_cs(1);
    return v;
}

static void ` + prefix + `_wait_ready(void)
{
    unsigned guard = 0;
    while ((` + prefix + `_read_status() & 0x01) && guard++ < 100000U) tile_delay_ms(1);
}

static void ` + prefix + `_write_enable(void)
{
    ` + prefix + `_cs(0); ` + prefix + `_xfer(` + prefix + `_CMD_WREN); ` + prefix + `_cs(1);
}

static void ` + prefix + `_read(uint32_t addr, uint8_t *buf, int len)
{
    int i;
    if (!buf || len <= 0) return;
    ` + prefix + `_cs(0);
    ` + prefix + `_xfer(` + prefix + `_CMD_READ);
    ` + prefix + `_xfer((uint8_t)(addr >> 16)); ` + prefix + `_xfer((uint8_t)(addr >> 8)); ` + prefix + `_xfer((uint8_t)addr);
    for (i = 0; i < len; ++i) buf[i] = ` + prefix + `_xfer(0x00);
    ` + prefix + `_cs(1);
}

static int ` + prefix + `_page_program(uint32_t addr, const uint8_t *data, int len)
{
    int off = 0;
    if (!data || len <= 0) return 0;
    while (off < len) {
        int chunk = 256 - (int)((addr + (uint32_t)off) & 0xFFU);
        int i;
        if (chunk > len - off) chunk = len - off;
        ` + prefix + `_write_enable();
        ` + prefix + `_cs(0);
        ` + prefix + `_xfer(` + prefix + `_CMD_PP);
        ` + prefix + `_xfer((uint8_t)((addr + off) >> 16)); ` + prefix + `_xfer((uint8_t)((addr + off) >> 8)); ` + prefix + `_xfer((uint8_t)(addr + off));
        for (i = 0; i < chunk; ++i) ` + prefix + `_xfer(data[off + i]);
        ` + prefix + `_cs(1);
        ` + prefix + `_wait_ready();
        off += chunk;
    }
    return len;
}

static void ` + prefix + `_erase(uint8_t cmd, uint32_t addr)
{
    ` + prefix + `_write_enable();
    ` + prefix + `_cs(0);
    ` + prefix + `_xfer(cmd);
    ` + prefix + `_xfer((uint8_t)(addr >> 16)); ` + prefix + `_xfer((uint8_t)(addr >> 8)); ` + prefix + `_xfer((uint8_t)addr);
    ` + prefix + `_cs(1);
    ` + prefix + `_wait_ready();
}
`)
}

// updated 2026-12-26: Microchip ATECC608A datasheet / CryptoAuthLib I2C packet
func writeP1ATECC608(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: Microchip ATECC608A datasheet + CryptoAuthLib atca_i2c
 * I2C 0x60 (7-bit), I2C 包: [word_addr 0x03] [count] [packet] [CRC16]。
 * word_addr: 0x03 = 普通命令包, 0x04 = 唤醒后的空闲/CRC 保留。
 * 命令字 (NXP AN12196): 0x02 Info (mode 0=Version, 2=Revision), 0x30 Sign, 0x14 Random。
 * CRC16 多项式 x^16 + x^12 + x^3 + 1 (init 0xFFFF, little-endian 附于包尾)。
 * 注：Sign/Random 等加密操作需 Microchip CryptoAuthLib 官方库及安全证书配置，
 * 禁止在生成头中臆造签名流程；当前仅保留命令帧编码、CRC16 校验工具与 Info 请求。 */
#define ` + prefix + `_ADDR 0x60
#define ` + prefix + `_WAKE_ADDR 0x00
#define ` + prefix + `_CMD_INFO   0x02
#define ` + prefix + `_CMD_RANDOM 0x14
#define ` + prefix + `_CMD_SIGN   0x30

static uint16_t ` + prefix + `_crc16(const uint8_t *data, int len)
{
    uint16_t crc = 0xFFFF;
    int i, j;
    for (i = 0; i < len; ++i) {
        crc ^= data[i];
        for (j = 0; j < 8; ++j) {
            if (crc & 1U) crc = (uint16_t)((crc >> 1) ^ 0xA001U);
            else crc >>= 1;
        }
    }
    return crc;
}

static int ` + prefix + `_check_crc(const uint8_t *packet, int total_len)
{
    uint16_t want, got;
    if (!packet || total_len < 4) return 0;
    want = ` + prefix + `_crc16(packet, total_len - 2);
    got = (uint16_t)(packet[total_len - 2] | ((uint16_t)packet[total_len - 1] << 8));
    return want == got;
}

/* 发送 Info(0x02, mode, param2=0) 并解析 I2C 响应（首字节 count 含自身，随后 payload+CRC16）。
 * 命令写入帧固定 7 字节：word_addr=0x03, count=5(opcode+mode+param2+CRC16), 3 字节命令, CRC16。 */
static int ` + prefix + `_info(const char *bus, uint8_t mode, uint8_t out[4])
{
    uint8_t frame[8];
    uint8_t raw[66];
    int got, total, payload, i;
    uint16_t crc;
    if (!out) return 0;
    frame[0] = 0x03;
    frame[1] = 0x07; /* count: count + opcode + param1(mode) + param2(2B) + CRC16(2B) */
    frame[2] = ` + prefix + `_CMD_INFO;
    frame[3] = mode;
    frame[4] = 0x00; /* param2 lo */
    frame[5] = 0x00; /* param2 hi */
    crc = ` + prefix + `_crc16(frame + 1, 5);
    frame[6] = (uint8_t)(crc & 0xFF);
    frame[7] = (uint8_t)(crc >> 8);
    tile_i2c_write_raw(bus, ` + prefix + `_ADDR, frame, 8);
    tile_delay_ms(2);
    got = tile_i2c_read_bytes(bus, ` + prefix + `_ADDR, raw, (int)sizeof(raw));
    if (got < 4) return 0;
    total = (int)raw[0];
    if (total < 4 || total > got) return 0;
    if (!` + prefix + `_check_crc(raw, total)) return 0;
    payload = total - 3;
    if (payload > 4) payload = 4;
    for (i = 0; i < payload; ++i) out[i] = raw[1 + i];
    return payload;
}
/* 需官方库/人工确认: Random(0x14)、Sign(0x30)、GenKey/DeriveKey 等加密命令 */
`)
}

// updated 2026-12-26: TI BQ76952 datasheet (SLUSBW4) / Arduino_BQ76952
func writeP1BQ76952(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: TI BQ76952 datasheet (SLUSBW4)
 * I2C 7-bit 地址 0x08。命令采用 16-bit 小端寄存器地址 + CRC8 (多项式 0x07,
 * init 0x00, 覆盖 addr_lo, addr_hi, data...)。
 * 常用 16-bit 命令: 0x14 CONTROL_STATUS（按 TI SLUSBW4 核对）。
 * 本驱动实现无 CRC 配置下的 16-bit 寄存器读写帧原语与 CRC8 工具；若器件配置为
 * 强制 CRC 模式（每个字节后附 CRC8），需按 TI SLUSBW4 在帧中逐字节追加 CRC8。 */
#define ` + prefix + `_ADDR 0x08
#define ` + prefix + `_CMD_CONTROL_STATUS 0x14

static uint8_t ` + prefix + `_crc8(const uint8_t *data, int len)
{
    uint8_t crc = 0;
    int i, j;
    for (i = 0; i < len; ++i) {
        crc ^= data[i];
        for (j = 0; j < 8; ++j) crc = (crc & 0x80U) ? (uint8_t)((crc << 1) ^ 0x07U) : (uint8_t)(crc << 1);
    }
    return crc;
}

static int ` + prefix + `_read_cmd16(const char *bus, uint16_t reg, uint8_t *data, int len)
{
    uint8_t frame[2];
    int got;
    if (!data || len <= 0) return 0;
    frame[0] = (uint8_t)(reg & 0xFF);
    frame[1] = (uint8_t)(reg >> 8);
    tile_i2c_write_raw(bus, ` + prefix + `_ADDR, frame, 2);
    got = tile_i2c_read_bytes(bus, ` + prefix + `_ADDR, data, len);
    return got > 0 ? got : 0;
}
/* 需人工确认: 完整寄存器映射、子命令解锁序列与 CRC8 帧尾 */
`)
}

// updated 2026-12-26: OmniVision OV2640/OV3660 SCCB (I2C) register access
func writeP1Camera(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: OmniVision OV2640 / OV3660 datasheets + ESP32 camera driver
 * SCCB 即 I2C: 写地址 0x60 (7-bit 0x30), 读地址 0x61。
 * 寄存器 0x0A PID (OV2640=0x26), 0x0B VER (OV2640=0x42);
 * OV3660 PID=0x36, VER=0x71 (以实机读回为准)。
 * 0x12 COM7 (软复位 bit7, 分辨率选择), 0x1C/0x1D CLKRC/COM7,
 * 0xFF 寄存器页选择 (OV2640: 0x00 DSP / 0x01 sensor)。
 * 完整摄像头初始化表与 DVP/MIPI 时序需厂商配置表，此处只做 ID 与基本配置。 */
#define ` + prefix + `_SCCB_ADDR 0x30
#define ` + prefix + `_REG_PID   0x0A
#define ` + prefix + "_REG_VER   0x0B\n#define " + prefix + `_REG_COM7  0x12
#define ` + prefix + `_REG_PAGE  0xFF

static int ` + prefix + `_read_id(const char *i2c, uint8_t *pid, uint8_t *ver)
{
    int p, v;
    tile_i2c_write_reg(i2c, ` + prefix + `_SCCB_ADDR, ` + prefix + `_REG_PAGE, 0x01); /* sensor bank */
    p = tile_i2c_read_reg(i2c, ` + prefix + `_SCCB_ADDR, ` + prefix + `_REG_PID);
    v = tile_i2c_read_reg(i2c, ` + prefix + `_SCCB_ADDR, ` + prefix + `_REG_VER);
    if (p < 0 || v < 0) return 0;
    if (pid) *pid = (uint8_t)p;
    if (ver) *ver = (uint8_t)v;
    return 1;
}

static void ` + prefix + `_soft_reset(const char *i2c)
{
    tile_i2c_write_reg(i2c, ` + prefix + `_SCCB_ADDR, ` + prefix + `_REG_PAGE, 0x01); /* sensor bank */
    tile_i2c_write_reg(i2c, ` + prefix + `_SCCB_ADDR, ` + prefix + `_REG_COM7, 0x80);
    tile_delay_ms(20);
}
/* 需厂商配置表/人工确认: 分辨率/像素格式寄存器表与 DVP/MIPI 数据通路 */
`)
}

// updated 2026-12-26: Iridium 9602/9603 AT command interface
func writeP1Iridium(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: Iridium 9602/9603 AT Commands Reference (public)
 * 串口默认 19200 8N1, AT 命令以 \r\n 结尾: "AT" -> OK,
 * "AT+SBDD0" 清空 MT 缓冲, "AT+SBDWT=<text>" 写发送缓冲,
 * "AT+SBDI" 发起 SBD 收发, "AT+SBDRT" 读取接收文本。
 * 具体 SBD 状态字与信号质量解析按 Iridium 9602/9603 AT 手册。 */
static const char *` + prefix + `_g_uart = "USART2";

static void ` + prefix + `_init(const char *uart) { if (uart && uart[0]) ` + prefix + `_g_uart = uart; }
static int ` + prefix + `_at(const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len)
{
    return tile_at_command(` + prefix + `_g_uart, cmd ? cmd : "AT", expect ? expect : "OK", timeout_ms, resp, resp_len);
}
static int ` + prefix + `_send_sbd(const char *text, char *resp, int resp_len)
{
    char cmd[128];
    if (!text) return 0;
    snprintf(cmd, sizeof(cmd), "AT+SBDWT=%s", text);
    if (!` + prefix + `_at("AT+SBDD0", "OK", 1000, NULL, 0)) return 0;
    if (!` + prefix + `_at(cmd, "OK", 1000, NULL, 0)) return 0;
    return ` + prefix + `_at("AT+SBDI", "OK", 30000, resp, resp_len);
}
`)
}

// updated 2026-12-26: 北斗短报文模块串口协议（需厂商协议授权/人工确认）
func writeP1Beidou(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	b.WriteString(`/* updated 2026-12-26: 北斗短报文串口帧 — 需厂商协议授权/人工确认
 * 不同厂商 (如 RDSS 卡/天通/北斗三号短报文模块) 帧头、校验和、指令字均不同，
 * 且涉及加密与实名卡号，禁止臆造私有协议字节。此处仅提供 UART 透传接口。 */
static const char *` + prefix + `_g_uart = "USART2";
static void ` + prefix + `_init(const char *uart) { if (uart && uart[0]) ` + prefix + `_g_uart = uart; }
static int ` + prefix + `_send(const uint8_t *frame, int len)
{
    if (!frame || len <= 0) return 0;
    tile_uart_send_bytes(` + prefix + `_g_uart, frame, len);
    return len;
}
static int ` + prefix + `_recv(uint8_t *buf, int max_len) { return tile_uart_recv(` + prefix + `_g_uart, buf, max_len); }
/* 需厂商协议授权/人工确认: 短报文发送/接收帧格式与鉴权 */
`)
}
