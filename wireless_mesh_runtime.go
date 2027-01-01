//go:build !js || codegen_worker || ai_worker

package main

// tileLoRaMeshRuntimeHeader is a compact header-only mesh layer for any SPI
// LoRa module supported by TileMCU. It uses a generated radio adapter so it
// works with both the single-module and multi-instance LoRa drivers.
const tileLoRaMeshRuntimeHeader = `#ifndef TILE_LORA_MESH_RUNTIME_H
#define TILE_LORA_MESH_RUNTIME_H

#include <stdint.h>
#include <string.h>
#include <stdio.h>

typedef struct {
    const char *id;
    int (*send)(const uint8_t *data, int len);
    int (*receive)(uint8_t *buf, int max_len);
    void (*start_receive)(void);
    void (*read_signal)(int *rssi, int *snr);
} tile_lora_mesh_radio_t;

#define TILE_MESH_MAX_CTX 3
#define TILE_MESH_DEDUP 24
#define TILE_MESH_HDR 13
#define TILE_MESH_TYPE_DATA 1
#define TILE_MESH_TYPE_ACK 2
#define TILE_MESH_FLAG_ACK_REQ 0x10
#define TILE_MESH_BROADCAST 0xFFFF

typedef struct {
    int used;
    char id[24];
    tile_lora_mesh_radio_t radio;
    uint16_t node_id;
    uint16_t seq;
    uint16_t pending_ack_seq;
    int ack_received;
    int ttl;
    int relay;
    int tx_wait_ms;
    uint32_t seen[TILE_MESH_DEDUP];
    int seen_count;
    int seen_pos;
    uint16_t last_src;
    uint16_t last_dst;
    uint16_t last_seq;
    uint8_t last_hops;
    uint8_t last_ttl;
    uint8_t last_type;
    uint8_t last_payload[242];
    int last_len;
    int last_rssi;
    int last_snr;
    int rx_count;
    int relay_count;
    int drop_count;
    int sent_count;
    int ack_count;
} tile_lora_mesh_ctx_t;

typedef struct {
    int used;
    char id[24];
    char uart[24];
    char topic[96];
    int uplink;
    int last_src;
    int last_rssi;
    int last_hops;
    char last_payload[200];
    int fwd_count;
    int fail_count;
    int down_count;
} tile_lora_gateway_ctx_t;

static tile_lora_mesh_ctx_t g_tile_lora_mesh_ctx[TILE_MESH_MAX_CTX];
static tile_lora_gateway_ctx_t g_tile_lora_gateway_ctx[2];

static uint16_t tile_mesh_get16(const uint8_t *p)
{
    return (uint16_t)((uint16_t)p[0] | ((uint16_t)p[1] << 8));
}

static void tile_mesh_put16(uint8_t *p, uint16_t v)
{
    p[0] = (uint8_t)(v & 0xFF);
    p[1] = (uint8_t)((v >> 8) & 0xFF);
}

static tile_lora_mesh_ctx_t *tile_lora_mesh_find(const char *id)
{
    if (id == NULL) {
        return NULL;
    }
    for (int i = 0; i < TILE_MESH_MAX_CTX; i++) {
        if (g_tile_lora_mesh_ctx[i].used && strcmp(g_tile_lora_mesh_ctx[i].id, id) == 0) {
            return &g_tile_lora_mesh_ctx[i];
        }
    }
    return NULL;
}

static int tile_mesh_mark_seen(tile_lora_mesh_ctx_t *ctx, uint32_t key)
{
    for (int i = 0; i < ctx->seen_count; i++) {
        if (ctx->seen[i] == key) {
            return 0;
        }
    }
    ctx->seen[ctx->seen_pos] = key;
    ctx->seen_pos = (ctx->seen_pos + 1) % TILE_MESH_DEDUP;
    if (ctx->seen_count < TILE_MESH_DEDUP) {
        ctx->seen_count++;
    }
    return 1;
}

static int tile_mesh_build_frame(uint8_t *buf, int type_flags, uint16_t src, uint16_t dst,
                                 uint16_t seq, uint8_t ttl, uint8_t hops,
                                 const uint8_t *payload, int plen)
{
    if (plen < 0) {
        plen = 0;
    }
    if (plen > 242) {
        plen = 242;
    }
    buf[0] = 0x4C;
    buf[1] = 0x4D;
    buf[2] = 1;
    buf[3] = (uint8_t)type_flags;
    tile_mesh_put16(buf + 4, src);
    tile_mesh_put16(buf + 6, dst);
    tile_mesh_put16(buf + 8, seq);
    buf[10] = ttl;
    buf[11] = hops;
    buf[12] = (uint8_t)plen;
    if (plen > 0 && payload != NULL) {
        memcpy(buf + TILE_MESH_HDR, payload, (size_t)plen);
    }
    return TILE_MESH_HDR + plen;
}

static void tile_mesh_send_frame(tile_lora_mesh_ctx_t *ctx, const uint8_t *buf, int len, int wait_ms)
{
    ctx->radio.send(buf, len);
    if (wait_ms > 0) {
        tile_delay_ms((unsigned)wait_ms);
    }
    ctx->radio.start_receive();
}

static void tile_mesh_send_ack(tile_lora_mesh_ctx_t *ctx, uint16_t to, uint16_t seq)
{
    uint8_t ack[32];
    int n = tile_mesh_build_frame(ack, TILE_MESH_TYPE_ACK, ctx->node_id, to, seq, 1, 1, NULL, 0);
    tile_mesh_send_frame(ctx, ack, n, ctx->tx_wait_ms);
}

static void tile_mesh_read_radio_signal(tile_lora_mesh_ctx_t *ctx)
{
    int rssi = 0;
    int snr = 0;
    if (ctx->radio.read_signal != NULL) {
        ctx->radio.read_signal(&rssi, &snr);
    }
    ctx->last_rssi = rssi;
    ctx->last_snr = snr;
}

static int tile_mesh_process_frame(tile_lora_mesh_ctx_t *ctx, uint8_t *buf, int n)
{
    if (n < TILE_MESH_HDR || buf[0] != 0x4C || buf[1] != 0x4D || buf[2] != 1) {
        return 0;
    }
    uint8_t type = (uint8_t)(buf[3] & 0x0F);
    uint8_t flags = (uint8_t)(buf[3] & 0xF0);
    uint16_t src = tile_mesh_get16(buf + 4);
    uint16_t dst = tile_mesh_get16(buf + 6);
    uint16_t seq = tile_mesh_get16(buf + 8);
    uint8_t ttl = buf[10];
    uint8_t hops = buf[11];
    int plen = buf[12];
    if (plen > 242 || n < TILE_MESH_HDR + plen) {
        return 0;
    }
    tile_mesh_read_radio_signal(ctx);

    uint32_t key = ((uint32_t)src * 1315423911u) ^ ((uint32_t)seq << 1) ^ (type == TILE_MESH_TYPE_ACK ? 1u : 0u);
    int fresh = tile_mesh_mark_seen(ctx, key);

    if (!fresh) {
        if (type == TILE_MESH_TYPE_DATA && dst == ctx->node_id && (flags & TILE_MESH_FLAG_ACK_REQ) != 0) {
            tile_mesh_send_ack(ctx, src, seq);
        }
        ctx->drop_count++;
        return 0;
    }

    if (type == TILE_MESH_TYPE_ACK) {
        if (dst == ctx->node_id && seq == ctx->pending_ack_seq) {
            ctx->ack_received = 1;
            return 0;
        }
        if (ttl > 1 && ctx->relay) {
            buf[10] = (uint8_t)(ttl - 1);
            buf[11] = (uint8_t)(hops + 1);
            tile_mesh_send_frame(ctx, buf, TILE_MESH_HDR, ctx->tx_wait_ms);
            ctx->relay_count++;
        }
        return 0;
    }

    if (type != TILE_MESH_TYPE_DATA) {
        return 0;
    }

    int for_me = (dst == ctx->node_id || dst == TILE_MESH_BROADCAST);
    if (for_me) {
        ctx->last_src = src;
        ctx->last_dst = dst;
        ctx->last_seq = seq;
        ctx->last_hops = hops;
        ctx->last_ttl = ttl;
        ctx->last_type = type;
        ctx->last_len = plen;
        if (plen > 0) {
            memcpy(ctx->last_payload, buf + TILE_MESH_HDR, (size_t)plen);
        }
        ctx->last_payload[plen] = '\0';
        ctx->rx_count++;
        if (dst == ctx->node_id && (flags & TILE_MESH_FLAG_ACK_REQ) != 0) {
            tile_mesh_send_ack(ctx, src, seq);
        }
        if (dst == TILE_MESH_BROADCAST && ttl > 1 && ctx->relay) {
            buf[10] = (uint8_t)(ttl - 1);
            buf[11] = (uint8_t)(hops + 1);
            tile_mesh_send_frame(ctx, buf, TILE_MESH_HDR + plen, ctx->tx_wait_ms);
            ctx->relay_count++;
        }
        return 1;
    }

    if (ttl > 1 && ctx->relay) {
        buf[10] = (uint8_t)(ttl - 1);
        buf[11] = (uint8_t)(hops + 1);
        tile_mesh_send_frame(ctx, buf, TILE_MESH_HDR + plen, ctx->tx_wait_ms);
        ctx->relay_count++;
    }
    return 0;
}

static int tile_lora_mesh_init(const char *id, const tile_lora_mesh_radio_t *radio, int node_id,
                        int max_hops, int relay, int tx_wait_ms)
{
    if (id == NULL || radio == NULL || node_id <= 0 || node_id >= 0xFFFF) {
        return 0;
    }
    tile_lora_mesh_ctx_t *ctx = tile_lora_mesh_find(id);
    if (ctx == NULL) {
        for (int i = 0; i < TILE_MESH_MAX_CTX; i++) {
            if (!g_tile_lora_mesh_ctx[i].used) {
                ctx = &g_tile_lora_mesh_ctx[i];
                break;
            }
        }
    }
    if (ctx == NULL) {
        return 0;
    }
    memset(ctx, 0, sizeof(*ctx));
    ctx->used = 1;
    strncpy(ctx->id, id, sizeof(ctx->id) - 1);
    ctx->radio = *radio;
    ctx->node_id = (uint16_t)node_id;
    ctx->ttl = (max_hops < 1) ? 1 : ((max_hops > 8) ? 8 : max_hops);
    ctx->relay = relay ? 1 : 0;
    ctx->tx_wait_ms = (tx_wait_ms < 0) ? 0 : tx_wait_ms;
    ctx->seq = 1;
    ctx->pending_ack_seq = 0xFFFF;
    if (ctx->radio.start_receive != NULL) {
        ctx->radio.start_receive();
    }
    return 1;
}

static int tile_lora_mesh_send(const char *id, int dst, const uint8_t *data, int len, int want_ack, int timeout_ms)
{
    tile_lora_mesh_ctx_t *ctx = tile_lora_mesh_find(id);
    if (ctx == NULL || data == NULL || len <= 0) {
        return 0;
    }
    if (dst < 0 || dst > 0xFFFF) {
        dst = TILE_MESH_BROADCAST;
    }
    if (len > 242) {
        len = 242;
    }
    uint8_t frame[256];
    uint16_t seq = ctx->seq++;
    if (ctx->seq == 0) {
        ctx->seq = 1;
    }
    int type_flags = TILE_MESH_TYPE_DATA | (want_ack ? TILE_MESH_FLAG_ACK_REQ : 0);
    int n = tile_mesh_build_frame(frame, type_flags, ctx->node_id, (uint16_t)dst, seq,
                                 (uint8_t)ctx->ttl, 0, data, len);
    uint32_t own_key = ((uint32_t)ctx->node_id * 1315423911u) ^ ((uint32_t)seq << 1);
    (void)tile_mesh_mark_seen(ctx, own_key);
    ctx->pending_ack_seq = seq;
    ctx->ack_received = 0;
    ctx->sent_count++;
    tile_mesh_send_frame(ctx, frame, n, ctx->tx_wait_ms);
    if (!want_ack || dst == TILE_MESH_BROADCAST) {
        return 1;
    }
    if (timeout_ms < 50) {
        timeout_ms = 50;
    }
    for (int waited = 0; waited < timeout_ms && !ctx->ack_received; waited += 10) {
        uint8_t rx[256];
        int got = 0;
        if (ctx->radio.receive != NULL) {
            got = ctx->radio.receive(rx, (int)sizeof(rx));
        }
        if (got > 0) {
            (void)tile_mesh_process_frame(ctx, rx, got);
        }
        if (ctx->ack_received) {
            break;
        }
        tile_delay_ms(10);
    }
    if (ctx->ack_received) {
        ctx->ack_count++;
        return 1;
    }
    return 0;
}

static int tile_lora_mesh_poll(const char *id)
{
    tile_lora_mesh_ctx_t *ctx = tile_lora_mesh_find(id);
    if (ctx == NULL || ctx->radio.receive == NULL) {
        return 0;
    }
    uint8_t rx[256];
    int n = ctx->radio.receive(rx, (int)sizeof(rx));
    if (n <= 0) {
        return 0;
    }
    return tile_mesh_process_frame(ctx, rx, n);
}

static int tile_lora_mesh_copy_payload(const char *id, char *out, int cap)
{
    tile_lora_mesh_ctx_t *ctx = tile_lora_mesh_find(id);
    if (ctx == NULL || out == NULL || cap <= 0) {
        return 0;
    }
    int n = ctx->last_len;
    if (n > cap - 1) {
        n = cap - 1;
    }
    if (n < 0) {
        n = 0;
    }
    memcpy(out, ctx->last_payload, (size_t)n);
    out[n] = '\0';
    return n;
}

static int tile_lora_mesh_read(const char *id, int field)
{
    tile_lora_mesh_ctx_t *ctx = tile_lora_mesh_find(id);
    if (ctx == NULL) {
        return 0;
    }
    switch (field) {
    case 0: return (int)ctx->node_id;
    case 1: return (int)ctx->last_src;
    case 2: return (int)ctx->last_dst;
    case 3: return (int)ctx->last_hops;
    case 4: return (int)ctx->last_seq;
    case 5: return ctx->last_len;
    case 6: return ctx->last_rssi;
    case 7: return ctx->last_snr;
    case 8: return ctx->rx_count;
    case 9: return ctx->relay_count;
    case 10: return ctx->drop_count;
    case 11: return ctx->sent_count;
    case 12: return ctx->ack_count;
    default: return 0;
    }
}

static tile_lora_gateway_ctx_t *tile_lora_gateway_find(const char *id)
{
    if (id == NULL) {
        return NULL;
    }
    for (int i = 0; i < 2; i++) {
        if (g_tile_lora_gateway_ctx[i].used && strcmp(g_tile_lora_gateway_ctx[i].id, id) == 0) {
            return &g_tile_lora_gateway_ctx[i];
        }
    }
    return NULL;
}

static int tile_lora_gateway_init(const char *id, const tile_lora_mesh_radio_t *radio, const char *uart,
                           const char *ssid, const char *password, int wifi_timeout_ms, int uplink,
                           const char *host, int port, const char *topic, const char *client_id,
                           int node_id, int max_hops, int relay, int tx_wait_ms)
{
    if (id == NULL || radio == NULL || uart == NULL || host == NULL || topic == NULL) {
        return 0;
    }
    tile_lora_gateway_ctx_t *gw = tile_lora_gateway_find(id);
    if (gw == NULL) {
        for (int i = 0; i < 2; i++) {
            if (!g_tile_lora_gateway_ctx[i].used) {
                gw = &g_tile_lora_gateway_ctx[i];
                break;
            }
        }
    }
    if (gw == NULL) {
        return 0;
    }
    memset(gw, 0, sizeof(*gw));
    gw->used = 1;
    strncpy(gw->id, id, sizeof(gw->id) - 1);
    strncpy(gw->uart, uart, sizeof(gw->uart) - 1);
    strncpy(gw->topic, topic, sizeof(gw->topic) - 1);
    gw->uplink = uplink;

    if (!tile_at_wifi_join(uart, ssid, password, wifi_timeout_ms > 0 ? wifi_timeout_ms : 15000)) {
        gw->used = 0;
        return 0;
    }
    char cmd[192];
    char resp[64];
    (void)tile_at_command(uart, "AT+CIPMUX=0", "OK", 3000, resp, (int)sizeof(resp));
    if (uplink == 0) {
        const char *cid = (client_id != NULL && client_id[0] != '\0') ? client_id : "tilemcu-gateway";
        snprintf(cmd, sizeof(cmd), "AT+MQTTUSERCFG=0,1,\"%s\",\"\",\"\",0,0", cid);
        (void)tile_at_command(uart, cmd, "OK", 3000, resp, (int)sizeof(resp));
        snprintf(cmd, sizeof(cmd), "AT+MQTTCONN=0,\"%s\",%d,1", host, port);
        if (!tile_at_command(uart, cmd, "OK", 8000, resp, (int)sizeof(resp))) {
            gw->used = 0;
            return 0;
        }
    } else {
        if (!tile_at_tcp_connect(uart, host, port, 5000)) {
            gw->used = 0;
            return 0;
        }
    }
    if (!tile_lora_mesh_init(id, radio, node_id, max_hops, relay, tx_wait_ms)) {
        gw->used = 0;
        return 0;
    }
    return 1;
}

static int tile_lora_gateway_json_escape(const char *in, char *out, int cap)
{
    int w = 0;
    if (in == NULL || out == NULL || cap <= 0) {
        return 0;
    }
    for (int i = 0; in[i] != '\0' && w < cap - 7; i++) {
        unsigned char c = (unsigned char)in[i];
        if (c == '"' || c == '\\') {
            out[w++] = '\\';
            out[w++] = (char)c;
        } else if (c == '\n') {
            out[w++] = '\\';
            out[w++] = 'n';
        } else if (c == '\r') {
            out[w++] = '\\';
            out[w++] = 'r';
        } else if (c < 0x20) {
            w += snprintf(out + w, (size_t)(cap - w), "\\u%04x", (unsigned)c);
        } else {
            out[w++] = (char)c;
        }
    }
    out[w] = '\0';
    return w;
}

static int tile_lora_gateway_poll(const char *id)
{
    tile_lora_gateway_ctx_t *gw = tile_lora_gateway_find(id);
    if (gw == NULL) {
        return 0;
    }
    if (!tile_lora_mesh_poll(id)) {
        return 0;
    }
    tile_lora_mesh_ctx_t *mesh = tile_lora_mesh_find(id);
    if (mesh == NULL) {
        return 0;
    }
    int src = (int)mesh->last_src;
    int rssi = mesh->last_rssi;
    int hops = (int)mesh->last_hops;
    char payload[200];
    (void)tile_lora_mesh_copy_payload(id, payload, (int)sizeof(payload));
    gw->last_src = src;
    gw->last_rssi = rssi;
    gw->last_hops = hops;
    strncpy(gw->last_payload, payload, sizeof(gw->last_payload) - 1);
    gw->last_payload[sizeof(gw->last_payload) - 1] = '\0';

    char escaped[280];
    (void)tile_lora_gateway_json_escape(payload, escaped, (int)sizeof(escaped));
    char json[420];
    snprintf(json, sizeof(json), "{\"node\":%d,\"rssi\":%d,\"hops\":%d,\"data\":\"%s\"}",
             src, rssi, hops, escaped);

    int ok = 0;
    if (gw->uplink == 0) {
        ok = tile_at_mqtt_publish(gw->uart, gw->topic, json, 0, 5000);
    } else {
        ok = tile_at_tcp_send(gw->uart, json);
    }
    if (ok) {
        gw->fwd_count++;
        return 1;
    }
    gw->fail_count++;
    return 0;
}

static const char *tile_lora_gateway_payload(const char *id)
{
    tile_lora_gateway_ctx_t *gw = tile_lora_gateway_find(id);
    return gw != NULL ? gw->last_payload : "";
}

static int tile_lora_gateway_last_src(const char *id)
{
    tile_lora_gateway_ctx_t *gw = tile_lora_gateway_find(id);
    return gw != NULL ? gw->last_src : 0;
}

static int tile_lora_gateway_last_rssi(const char *id)
{
    tile_lora_gateway_ctx_t *gw = tile_lora_gateway_find(id);
    return gw != NULL ? gw->last_rssi : 0;
}

static int tile_lora_gateway_last_hops(const char *id)
{
    tile_lora_gateway_ctx_t *gw = tile_lora_gateway_find(id);
    return gw != NULL ? gw->last_hops : 0;
}

static int tile_lora_gateway_reply(const char *id, int dst, const uint8_t *data, int len, int want_ack, int timeout_ms)
{
    tile_lora_gateway_ctx_t *gw = tile_lora_gateway_find(id);
    if (gw == NULL) {
        return 0;
    }
    if (dst <= 0) {
        dst = gw->last_src;
    }
    if (dst <= 0) {
        return 0;
    }
    if (tile_lora_mesh_send(id, dst, data, len, want_ack, timeout_ms)) {
        gw->down_count++;
        return 1;
    }
    return 0;
}

#endif /* TILE_LORA_MESH_RUNTIME_H */
`
