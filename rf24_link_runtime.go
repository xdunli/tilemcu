//go:build !js

package main

// tileRF24LinkRuntimeSource is the portable nRF24L01 link runtime.
// It implements a small reliable frame protocol on top of the radio:
//
//	magic/version/type/node/seq/flags + four int16 fields + CRC16
//
// Master polls data frames, replies with ACK frames and keeps latest values
// per node. Slaves send with retries, wait for ACK and count missed ACKs.
const tileRF24LinkRuntimeSource = `#include "tile_hal.h"
#include <string.h>

#define TILE_RF24_REG_CONFIG 0x00
#define TILE_RF24_REG_EN_AA 0x01
#define TILE_RF24_REG_EN_RXADDR 0x02
#define TILE_RF24_REG_SETUP_AW 0x03
#define TILE_RF24_REG_SETUP_RETR 0x04
#define TILE_RF24_REG_RF_CH 0x05
#define TILE_RF24_REG_RF_SETUP 0x06
#define TILE_RF24_REG_STATUS 0x07
#define TILE_RF24_REG_RX_ADDR_P0 0x0A
#define TILE_RF24_REG_TX_ADDR 0x10
#define TILE_RF24_REG_RX_PW_P0 0x11
#define TILE_RF24_REG_FIFO_STATUS 0x17
#define TILE_RF24_CMD_R_RX_PAYLOAD 0x61
#define TILE_RF24_CMD_W_TX_PAYLOAD 0xA0
#define TILE_RF24_CMD_FLUSH_TX 0xE1
#define TILE_RF24_CMD_FLUSH_RX 0xE2
#define TILE_RF24_CMD_NOP 0xFF

#define TILE_RF24_STATUS_RX_DR 0x40
#define TILE_RF24_STATUS_TX_DS 0x20
#define TILE_RF24_STATUS_MAX_RT 0x10

#define TILE_RF24_MAGIC 0x5A
#define TILE_RF24_VERSION 0x01
#define TILE_RF24_TYPE_DATA_GREENHOUSE 1
#define TILE_RF24_TYPE_DATA_CHARGING 2
#define TILE_RF24_TYPE_ACK 3
#define TILE_RF24_TYPE_HEARTBEAT 4
#define TILE_RF24_PAYLOAD_SIZE 32

static int g_tile_rf24_role = 0; /* 0=slave, 1=master */
static int g_tile_rf24_node = 1;
static int g_tile_rf24_seq = 0;
static int g_tile_rf24_miss = 0;
static int g_tile_rf24_last_ack = 0;
static unsigned g_tile_rf24_last_tx_ms = 0;
static const char *g_tile_rf24_spi = "SPI1";
static char g_tile_rf24_cs[8] = "PA4";
static char g_tile_rf24_ce[8] = "PB0";
static unsigned char g_tile_rf24_addr[5] = {0xA1, 0xB2, 0xC3, 0xD4, 0xE5};
static unsigned g_tile_rf24_last_ms[3];
static int g_tile_rf24_valid[3];
static int g_tile_rf24_count[3];
static int g_tile_rf24_d[3][4];
static int g_tile_rf24_seq_store[3];
static int g_tile_rf24_type_store[3];
static int g_tile_rf24_flags_store[3];
static int g_tile_rf24_last_node = 0;
static int g_tile_rf24_last_d[4];
static int g_tile_rf24_last_seq = 0;
static int g_tile_rf24_last_type = 0;
static int g_tile_rf24_last_flags = 0;

static void tile_rf24_cs(int level) {
    tile_gpio_write(g_tile_rf24_cs, level ? 1 : 0);
}

static void tile_rf24_ce(int level) {
    tile_gpio_write(g_tile_rf24_ce, level ? 1 : 0);
}

static unsigned char tile_rf24_xfer(unsigned char v) {
    return (unsigned char)tile_spi_transfer(g_tile_rf24_spi, v);
}

static unsigned char tile_rf24_read_reg(unsigned char reg) {
    unsigned char v;
    tile_rf24_cs(0);
    tile_rf24_xfer((unsigned char)(0x20 | (reg & 0x1F)));
    v = tile_rf24_xfer(TILE_RF24_CMD_NOP);
    tile_rf24_cs(1);
    return v;
}

static void tile_rf24_write_reg(unsigned char reg, unsigned char v) {
    tile_rf24_cs(0);
    tile_rf24_xfer((unsigned char)(0x20 | (reg & 0x1F)));
    tile_rf24_xfer(v);
    tile_rf24_cs(1);
}

static void tile_rf24_write_buf(unsigned char cmd, const unsigned char *buf, int len) {
    int i;
    tile_rf24_cs(0);
    tile_rf24_xfer(cmd);
    for (i = 0; i < len; i++) {
        tile_rf24_xfer(buf[i]);
    }
    tile_rf24_cs(1);
}

static void tile_rf24_read_buf(unsigned char cmd, unsigned char *buf, int len) {
    int i;
    tile_rf24_cs(0);
    tile_rf24_xfer(cmd);
    for (i = 0; i < len; i++) {
        buf[i] = tile_rf24_xfer(TILE_RF24_CMD_NOP);
    }
    tile_rf24_cs(1);
}

static void tile_rf24_cmd(unsigned char cmd) {
    tile_rf24_cs(0);
    tile_rf24_xfer(cmd);
    tile_rf24_cs(1);
}

static void tile_rf24_enter_rx(void) {
    tile_rf24_ce(0);
    tile_rf24_write_reg(TILE_RF24_REG_CONFIG, 0x0F);
    tile_rf24_write_reg(TILE_RF24_REG_STATUS, 0x70);
    tile_rf24_ce(1);
    tile_delay_ms(1);
}

static int tile_rf24_tx(const unsigned char *frame) {
    unsigned spins;
    tile_rf24_ce(0);
    tile_rf24_write_reg(TILE_RF24_REG_CONFIG, 0x0E);
    tile_rf24_write_reg(TILE_RF24_REG_STATUS, 0x70);
    tile_rf24_cmd(TILE_RF24_CMD_FLUSH_TX);
    tile_rf24_write_buf(TILE_RF24_CMD_W_TX_PAYLOAD, frame, TILE_RF24_PAYLOAD_SIZE);
    tile_rf24_ce(1);
    tile_delay_ms(1);
    for (spins = 0; spins < 20; spins++) {
        unsigned char st = tile_rf24_read_reg(TILE_RF24_REG_STATUS);
        if (st & TILE_RF24_STATUS_TX_DS) {
            tile_rf24_ce(0);
            tile_rf24_write_reg(TILE_RF24_REG_STATUS, TILE_RF24_STATUS_TX_DS);
            return 1;
        }
        if (st & TILE_RF24_STATUS_MAX_RT) {
            tile_rf24_ce(0);
            tile_rf24_write_reg(TILE_RF24_REG_STATUS, TILE_RF24_STATUS_MAX_RT);
            tile_rf24_cmd(TILE_RF24_CMD_FLUSH_TX);
            return 0;
        }
        tile_delay_ms(1);
    }
    tile_rf24_ce(0);
    tile_rf24_cmd(TILE_RF24_CMD_FLUSH_TX);
    tile_rf24_write_reg(TILE_RF24_REG_STATUS, 0x70);
    return 0;
}

static unsigned short tile_rf24_crc16(const unsigned char *p, int n) {
    unsigned short crc = 0xFFFF;
    int i, b;
    for (i = 0; i < n; i++) {
        crc ^= (unsigned short)p[i] << 8;
        for (b = 0; b < 8; b++) {
            if (crc & 0x8000) {
                crc = (unsigned short)((crc << 1) ^ 0x1021);
            } else {
                crc = (unsigned short)(crc << 1);
            }
        }
    }
    return crc;
}

static void tile_rf24_put16(unsigned char *p, int v) {
    unsigned short u = (unsigned short)v;
    p[0] = (unsigned char)(u & 0xFF);
    p[1] = (unsigned char)((u >> 8) & 0xFF);
}

static int tile_rf24_get16(const unsigned char *p) {
    return (int)((short)((unsigned short)p[0] | ((unsigned short)p[1] << 8)));
}

static void tile_rf24_build_frame(unsigned char *f, int type, int node, int seq,
                                  int d1, int d2, int d3, int d4, int flags) {
    unsigned short crc;
    memset(f, 0, TILE_RF24_PAYLOAD_SIZE);
    f[0] = TILE_RF24_MAGIC;
    f[1] = TILE_RF24_VERSION;
    f[2] = (unsigned char)type;
    f[3] = (unsigned char)node;
    f[4] = (unsigned char)seq;
    f[5] = (unsigned char)flags;
    tile_rf24_put16(f + 6, d1);
    tile_rf24_put16(f + 8, d2);
    tile_rf24_put16(f + 10, d3);
    tile_rf24_put16(f + 12, d4);
    crc = tile_rf24_crc16(f, 16);
    tile_rf24_put16(f + 16, (int)crc);
}

static int tile_rf24_valid_frame(const unsigned char *f) {
    unsigned short crc, got;
    if (f[0] != TILE_RF24_MAGIC || f[1] != TILE_RF24_VERSION) {
        return 0;
    }
    crc = tile_rf24_crc16(f, 16);
    got = (unsigned short)f[16] | ((unsigned short)f[17] << 8);
    return crc == got;
}

static int tile_rf24_wait_ack(int node, int seq, int timeout_ms) {
    unsigned start = tile_millis();
    while ((int)(tile_millis() - start) < timeout_ms) {
        unsigned char st = tile_rf24_read_reg(TILE_RF24_REG_STATUS);
        if (st & TILE_RF24_STATUS_RX_DR) {
            unsigned char f[TILE_RF24_PAYLOAD_SIZE];
            tile_rf24_read_buf(TILE_RF24_CMD_R_RX_PAYLOAD, f, TILE_RF24_PAYLOAD_SIZE);
            tile_rf24_write_reg(TILE_RF24_REG_STATUS, TILE_RF24_STATUS_RX_DR);
            tile_rf24_cmd(TILE_RF24_CMD_FLUSH_RX);
            if (tile_rf24_valid_frame(f) &&
                f[2] == TILE_RF24_TYPE_ACK &&
                f[3] == (unsigned char)node &&
                f[4] == (unsigned char)seq) {
                return 1;
            }
        }
        tile_delay_ms(1);
    }
    return 0;
}

void tile_rf24_link_init(int role, int node_id, const char *spi, const char *sck,
                         const char *mosi, const char *miso, const char *cs,
                         const char *ce, int channel) {
    int i;
    unsigned char addr[5];
    g_tile_rf24_role = role;
    g_tile_rf24_node = node_id;
    g_tile_rf24_seq = 0;
    g_tile_rf24_miss = 0;
    g_tile_rf24_last_ack = 0;
    g_tile_rf24_last_tx_ms = 0;
    g_tile_rf24_last_node = 0;
    g_tile_rf24_last_seq = 0;
    g_tile_rf24_last_type = 0;
    g_tile_rf24_last_flags = 0;
    for (i = 0; i < 3; i++) {
        g_tile_rf24_last_ms[i] = 0;
        g_tile_rf24_valid[i] = 0;
        g_tile_rf24_count[i] = 0;
        g_tile_rf24_seq_store[i] = 0;
        g_tile_rf24_type_store[i] = 0;
        g_tile_rf24_flags_store[i] = 0;
        g_tile_rf24_d[i][0] = 0;
        g_tile_rf24_d[i][1] = 0;
        g_tile_rf24_d[i][2] = 0;
        g_tile_rf24_d[i][3] = 0;
    }
    g_tile_rf24_spi = spi ? spi : "SPI1";
    tile_rf24_cs(1);
    tile_gpio_init(cs, TILE_GPIO_OUT_PP);
    tile_gpio_init(ce, TILE_GPIO_OUT_PP);
    tile_gpio_write(cs, 1);
    tile_gpio_write(ce, 0);
    g_tile_rf24_cs[0] = cs && cs[0] ? cs[0] : 'P';
    g_tile_rf24_cs[1] = cs && cs[0] ? cs[1] : 'A';
    g_tile_rf24_cs[2] = cs && cs[0] && cs[2] ? cs[2] : '4';
    g_tile_rf24_cs[3] = 0;
    g_tile_rf24_ce[0] = ce && ce[0] ? ce[0] : 'P';
    g_tile_rf24_ce[1] = ce && ce[0] ? ce[1] : 'B';
    g_tile_rf24_ce[2] = ce && ce[0] && ce[2] ? ce[2] : '0';
    g_tile_rf24_ce[3] = 0;
    tile_spi_init(g_tile_rf24_spi, sck, mosi, miso, cs);
    tile_rf24_ce(0);
    tile_rf24_cs(1);
    tile_delay_ms(20);
    tile_rf24_write_reg(TILE_RF24_REG_CONFIG, 0x0E);
    tile_delay_ms(2);
    tile_rf24_write_reg(TILE_RF24_REG_EN_AA, 0x01);
    tile_rf24_write_reg(TILE_RF24_REG_EN_RXADDR, 0x01);
    tile_rf24_write_reg(TILE_RF24_REG_SETUP_AW, 0x03);
    tile_rf24_write_reg(TILE_RF24_REG_SETUP_RETR, 0x1F);
    tile_rf24_write_reg(TILE_RF24_REG_RF_CH, (unsigned char)((channel > 0 && channel <= 125) ? channel : 40));
    tile_rf24_write_reg(TILE_RF24_REG_RF_SETUP, 0x0F);
    tile_rf24_write_reg(TILE_RF24_REG_RX_PW_P0, TILE_RF24_PAYLOAD_SIZE);
    memcpy(addr, g_tile_rf24_addr, 5);
    tile_rf24_write_buf((unsigned char)(0x20 | TILE_RF24_REG_RX_ADDR_P0), addr, 5);
    tile_rf24_write_buf((unsigned char)(0x20 | TILE_RF24_REG_TX_ADDR), addr, 5);
    tile_rf24_cmd(TILE_RF24_CMD_FLUSH_TX);
    tile_rf24_cmd(TILE_RF24_CMD_FLUSH_RX);
    tile_rf24_write_reg(TILE_RF24_REG_STATUS, 0x70);
    tile_rf24_enter_rx();
}

int tile_rf24_link_send(int node_id, int type, int d1, int d2, int d3, int d4) {
    unsigned char frame[TILE_RF24_PAYLOAD_SIZE];
    int attempt;
    int retries = 3;
    int node = node_id > 0 ? node_id : g_tile_rf24_node;
    g_tile_rf24_seq = (g_tile_rf24_seq + 1) & 0xFF;
    if (g_tile_rf24_seq == 0) {
        g_tile_rf24_seq = 1;
    }
    tile_rf24_build_frame(frame, type, node, g_tile_rf24_seq, d1, d2, d3, d4, 0);
    g_tile_rf24_last_tx_ms = tile_millis();
    for (attempt = 0; attempt <= retries; attempt++) {
        if (tile_rf24_tx(frame)) {
            tile_rf24_enter_rx();
            if (tile_rf24_wait_ack(node, g_tile_rf24_seq, 55)) {
                g_tile_rf24_miss = 0;
                g_tile_rf24_last_ack = 1;
                return 1;
            }
        }
        tile_rf24_write_reg(TILE_RF24_REG_STATUS, 0x70);
        tile_rf24_cmd(TILE_RF24_CMD_FLUSH_RX);
        tile_rf24_cmd(TILE_RF24_CMD_FLUSH_TX);
        tile_rf24_enter_rx();
    }
    g_tile_rf24_miss++;
    g_tile_rf24_last_ack = 0;
    return 0;
}

int tile_rf24_link_poll(void) {
    unsigned char f[TILE_RF24_PAYLOAD_SIZE];
    unsigned char ack[TILE_RF24_PAYLOAD_SIZE];
    unsigned char st;
    int node, seq, i;
    if (g_tile_rf24_role != 1) {
        return 0;
    }
    st = tile_rf24_read_reg(TILE_RF24_REG_STATUS);
    if (!(st & TILE_RF24_STATUS_RX_DR)) {
        return 0;
    }
    tile_rf24_read_buf(TILE_RF24_CMD_R_RX_PAYLOAD, f, TILE_RF24_PAYLOAD_SIZE);
    tile_rf24_write_reg(TILE_RF24_REG_STATUS, TILE_RF24_STATUS_RX_DR);
    tile_rf24_cmd(TILE_RF24_CMD_FLUSH_RX);
    if (!tile_rf24_valid_frame(f)) {
        tile_rf24_enter_rx();
        return 0;
    }
    if (f[2] == TILE_RF24_TYPE_ACK) {
        tile_rf24_enter_rx();
        return 0;
    }
    node = f[3];
    if (node < 1 || node > 2) {
        tile_rf24_enter_rx();
        return 0;
    }
    seq = f[4];
    g_tile_rf24_seq_store[node] = seq;
    g_tile_rf24_type_store[node] = f[2];
    g_tile_rf24_flags_store[node] = f[5];
    for (i = 0; i < 4; i++) {
        g_tile_rf24_d[node][i] = tile_rf24_get16(f + 6 + i * 2);
    }
    g_tile_rf24_last_ms[node] = tile_millis();
    g_tile_rf24_valid[node] = 1;
    g_tile_rf24_count[node]++;
    g_tile_rf24_last_node = node;
    g_tile_rf24_last_seq = seq;
    g_tile_rf24_last_type = f[2];
    g_tile_rf24_last_flags = f[5];
    for (i = 0; i < 4; i++) {
        g_tile_rf24_last_d[i] = g_tile_rf24_d[node][i];
    }
    /* Reply ACK immediately; the slave is waiting in RX mode. */
    tile_rf24_build_frame(ack, TILE_RF24_TYPE_ACK, node, seq, 0, 0, 0, 0, 0);
    tile_rf24_tx(ack);
    tile_rf24_enter_rx();
    return 1;
}

int tile_rf24_link_last_node(void) { return g_tile_rf24_last_node; }
int tile_rf24_link_last_seq(void) { return g_tile_rf24_last_seq; }
int tile_rf24_link_last_type(void) { return g_tile_rf24_last_type; }
int tile_rf24_link_last_flags(void) { return g_tile_rf24_last_flags; }
int tile_rf24_link_last_d(int index) { return (index >= 0 && index < 4) ? g_tile_rf24_last_d[index] : 0; }
int tile_rf24_link_miss_count(void) { return g_tile_rf24_miss; }
int tile_rf24_link_last_ack(void) { return g_tile_rf24_last_ack; }

int tile_rf24_link_node_online(int node) {
    unsigned now;
    if (node < 1 || node > 2 || !g_tile_rf24_valid[node]) {
        return 0;
    }
    now = tile_millis();
    return (now - g_tile_rf24_last_ms[node]) <= 6500u ? 1 : 0;
}

int tile_rf24_link_node_signal(int node) {
    unsigned age;
    if (node < 1 || node > 2) {
        return 0;
    }
    if (g_tile_rf24_role == 0) {
        int s = 100 - g_tile_rf24_miss * 20;
        return s < 0 ? 0 : (s > 100 ? 100 : s);
    }
    if (!g_tile_rf24_valid[node]) {
        return 0;
    }
    age = tile_millis() - g_tile_rf24_last_ms[node];
    if (age <= 2500u) return 100;
    if (age <= 4500u) return 75;
    if (age <= 6500u) return 45;
    return 0;
}

int tile_rf24_link_value(int node, int field) {
    if (field == 10) return g_tile_rf24_miss;
    if (field == 11) return g_tile_rf24_last_ack;
    if (node < 1 || node > 2) {
        return 0;
    }
    if (field >= 0 && field < 4) return g_tile_rf24_d[node][field];
    if (field == 4) return g_tile_rf24_seq_store[node];
    if (field == 5) return tile_rf24_link_node_online(node);
    if (field == 6) return tile_rf24_link_node_signal(node);
    if (field == 7) {
        if (!g_tile_rf24_valid[node]) return 999999;
        return (int)(tile_millis() - g_tile_rf24_last_ms[node]);
    }
    if (field == 8) return g_tile_rf24_type_store[node];
    if (field == 9) return g_tile_rf24_count[node];
    if (field == 12) return g_tile_rf24_flags_store[node];
    return 0;
}
`
