//go:build !js

package app

// esp8266PortHeaderSource declares the ESP8266 native network port used by
// esp8266.* blocks. It is intentionally independent from the AT layer
// (bsp_at_* over UART) and from the ESP-IDF layer (bsp_wifi_sta_connect etc.).
// Every export path keeps the same tile_esp8266_* / bsp_esp8266_* ABI; only the
// implementation source differs per target (host stub vs Arduino ESP8266).
const esp8266PortHeaderSource = `/* ESP8266 原生网络层（Arduino WiFi）接口：与 AT 指令层、ESP-IDF 层独立 */
#ifndef TILE_ESP8266_PORT_H
#define TILE_ESP8266_PORT_H

#ifdef __cplusplus
extern "C" {
#endif

int tile_esp8266_wifi_connect(const char *ssid, const char *password, int timeout_ms);
int tile_esp8266_tcp_connect(const char *host, int port, int timeout_ms);
int tile_esp8266_tcp_send(const char *data, int add_newline);
int tile_esp8266_udp_send(const char *host, int port, const char *data);
int tile_esp8266_http_request(const char *method, const char *url, const char *body,
                              int timeout_ms, char *response, int response_size);
int tile_esp8266_http_last_status(void);
int tile_esp8266_mqtt_publish(const char *broker, int port, const char *client_id,
                              const char *topic, const char *payload);

#ifdef __cplusplus
}
#endif

#endif /* TILE_ESP8266_PORT_H */
`

// esp8266PortStubSource is used by host simulation, CMSIS/DFP and ESP-IDF
// exports (where symbol prefix is renamed tile_ -> bsp_). The real ESP8266
// Arduino implementation replaces this file when --target arduino is used.
const esp8266PortStubSource = `#include "tile_esp8266_port.h"

int tile_esp8266_wifi_connect(const char *ssid, const char *password, int timeout_ms)
{
    (void)ssid; (void)password; (void)timeout_ms;
    return 0;
}

int tile_esp8266_tcp_connect(const char *host, int port, int timeout_ms)
{
    (void)host; (void)port; (void)timeout_ms;
    return 0;
}

int tile_esp8266_tcp_send(const char *data, int add_newline)
{
    (void)data; (void)add_newline;
    return -1;
}

int tile_esp8266_udp_send(const char *host, int port, const char *data)
{
    (void)host; (void)port; (void)data;
    return 0;
}

int tile_esp8266_http_request(const char *method, const char *url, const char *body,
                              int timeout_ms, char *response, int response_size)
{
    (void)method; (void)url; (void)body; (void)timeout_ms;
    if (response && response_size > 0) response[0] = '\0';
    return 0;
}

int tile_esp8266_http_last_status(void) { return 0; }

int tile_esp8266_mqtt_publish(const char *broker, int port, const char *client_id,
                              const char *topic, const char *payload)
{
    (void)broker; (void)port; (void)client_id; (void)topic; (void)payload;
    return 0;
}
`

// esp8266ArduinoRuntimeSource is the real ESP8266 Arduino core implementation
// emitted into the sketch folder for --target arduino on ESP8266EX.
// It uses ESP8266WiFi / WiFiClient / WiFiUDP / ESP8266HTTPClient and a minimal
// hand-written MQTT 3.1.1 CONNECT + QoS0 PUBLISH frame (no external library).
// It is C++ (.cpp) because Arduino's WiFi/HTTPClient APIs are C++ classes;
// the tile_esp8266_* functions keep C linkage via the header's extern "C".
const esp8266ArduinoRuntimeHeader = `/* ESP8266 原生网络层（Arduino WiFi 核心）实现
 * 与 AT 层（宿主 MCU 通过 UART 发送 AT 指令）和 ESP-IDF 层（ESP32）完全独立。
 * 由 --target arduino 导出到 Sketch 目录，使用 esp8266:esp8266 核心编译。
 * 注意：头文件保持纯 C 兼容（不得引入 Arduino C++ 头），因为 bsp_components.c
 * 会以 C 编译单元包含 bsp_hal.h -> tilemcu_esp8266_runtime.h。
 */
#ifndef TILEMCU_ESP8266_RUNTIME_H
#define TILEMCU_ESP8266_RUNTIME_H

#ifdef __cplusplus
extern "C" {
#endif

int tile_esp8266_wifi_connect(const char *ssid, const char *password, int timeout_ms);
int tile_esp8266_tcp_connect(const char *host, int port, int timeout_ms);
int tile_esp8266_tcp_send(const char *data, int add_newline);
int tile_esp8266_udp_send(const char *host, int port, const char *data);
int tile_esp8266_http_request(const char *method, const char *url, const char *body,
                              int timeout_ms, char *response, int response_size);
int tile_esp8266_http_last_status(void);
int tile_esp8266_mqtt_publish(const char *broker, int port, const char *client_id,
                              const char *topic, const char *payload);


#ifdef __cplusplus
}
#endif

#endif /* TILEMCU_ESP8266_RUNTIME_H */
`

const esp8266ArduinoRuntimeSource = `/* ESP8266 原生网络层实现（Arduino WiFi 核心） */
#include "tilemcu_esp8266_runtime.h"
#include <Arduino.h>
#include <ESP8266WiFi.h>
#include <WiFiClient.h>
#include <WiFiUdp.h>
#include <ESP8266HTTPClient.h>
#include <WiFiClientSecure.h>
#include <string.h>

static WiFiClient s_tile_tcp;
static int s_tile_http_status = 0;

/* TileMCU 生成的 main() 调用的平台初始化入口（Arduino 核心已完成硬件初始化） */
extern "C" void bsp_platform_init(void)
{
    Serial.begin(115200);
}

int tile_esp8266_wifi_connect(const char *ssid, const char *password, int timeout_ms)
{
    if (!ssid || !ssid[0]) return 0;
    if (WiFi.status() == WL_CONNECTED) return 1;
    WiFi.mode(WIFI_STA);
    WiFi.begin(ssid, password && password[0] ? password : "");
    unsigned long start = millis();
    unsigned long limit = timeout_ms > 0 ? (unsigned long)timeout_ms : 15000UL;
    while (WiFi.status() != WL_CONNECTED && (millis() - start) < limit) {
        wl_status_t status = WiFi.status();
        if (status == WL_CONNECT_FAILED || status == WL_NO_SSID_AVAIL ||
            status == WL_NO_SHIELD || status == WL_CONNECTION_LOST ||
            status == WL_WRONG_PASSWORD) {
            WiFi.disconnect();
            return 0;
        }
        delay(200);
        yield();
    }
    if (WiFi.status() != WL_CONNECTED) {
        WiFi.disconnect();
        return 0;
    }
    return 1;
}

int tile_esp8266_tcp_connect(const char *host, int port, int timeout_ms)
{
    if (!host || !host[0] || port <= 0 || port > 65535) return 0;
    s_tile_tcp.stop();
    s_tile_tcp.setTimeout(timeout_ms > 0 ? timeout_ms : 5000);
    return s_tile_tcp.connect(host, (uint16_t)port) ? 1 : 0;
}

int tile_esp8266_tcp_send(const char *data, int add_newline)
{
    if (!s_tile_tcp.connected() || !data) return -1;
    size_t len = strlen(data);
    if (len > 65535 - 2) return -1; /* keep the int return value well-defined */
    size_t sent = s_tile_tcp.write((const uint8_t *)data, len);
    if (sent != len) return -1;
    if (add_newline) {
        size_t nl_sent = s_tile_tcp.write((const uint8_t *)"\r\n", 2);
        if (nl_sent != 2) return -1;
        sent += nl_sent;
    }
    return (int)sent;
}

int tile_esp8266_udp_send(const char *host, int port, const char *data)
{
    if (!host || !host[0] || port <= 0 || port > 65535 || !data) return 0;
    WiFiUDP udp;
    if (!udp.beginPacket(host, (uint16_t)port)) return 0;
    size_t len = strlen(data);
    size_t written = udp.write((const uint8_t *)data, len);
    int ok = udp.endPacket();
    return (ok && written == len) ? 1 : 0;
}

int tile_esp8266_http_request(const char *method, const char *url, const char *body,
                              int timeout_ms, char *response, int response_size)
{
    if (!url || !url[0] || !method) return 0;
    bool isHTTPS = strncmp(url, "https://", 8) == 0;
    WiFiClientSecure secure;
    WiFiClient plain;
    HTTPClient http;
    if (isHTTPS) {
        /* 安全注意：setInsecure() 跳过 TLS 证书与主机名校验，存在中间人风险；
         * 嵌入式设备无系统根证书库，仅建议在可信网络中使用。HTTP 不受影响。 */
        secure.setInsecure();
        if (!http.begin(secure, url)) return 0;
    } else {
        if (!http.begin(plain, url)) return 0;
    }
    http.setTimeout(timeout_ms > 0 ? timeout_ms : 10000);
    int code = 0;
    if (strcmp(method, "POST") == 0) {
        http.addHeader("Content-Type", "application/json");
        code = http.POST(body && body[0] ? body : "{}");
    } else if (strcmp(method, "PUT") == 0 || strcmp(method, "PATCH") == 0 || strcmp(method, "DELETE") == 0) {
        if (body && body[0]) http.addHeader("Content-Type", "application/json");
        code = http.sendRequest(method, body && body[0] ? body : "");
    } else {
        code = http.GET();
    }
    s_tile_http_status = code;
    int ok = 0;
    if (code >= 200 && code < 300) {
        ok = 1;
        if (response && response_size > 0) {
            String payload = http.getString();
            size_t cap = (size_t)response_size - 1;
            size_t n = payload.length();
            if (n > cap) n = cap;
            if (n > 0) memcpy(response, payload.c_str(), n);
            response[n] = '\0';
        }
    } else if (response && response_size > 0) {
        response[0] = '\0';
    }
    http.end();
    return ok;
}

int tile_esp8266_http_last_status(void) { return s_tile_http_status; }

/* 极简 MQTT 3.1.1 QoS0 PUBLISH 帧：CONNECT -> CONNACK -> PUBLISH，无外部库依赖。
 * 帧缓冲区固定 512 字节；可变头 + 载荷上限 268435455（MQTT Remaining Length 最大值），
 * 实际受 sizeof(frame) 限制。任何超限直接整帧失败，绝不截断 UTF-8 字符串。 */
#define TILE_MQTT_FRAME_CAP 512U
#define TILE_MQTT_MAX_REMAINING 268435455UL

/* MQTT 3.1.1 Remaining Length 标准变长编码：1~4 字节；返回写入字节数，0=超限 */
static size_t tile_mqtt_remaining_len(uint8_t *dst, size_t cap, size_t remaining)
{
    if (remaining > TILE_MQTT_MAX_REMAINING || cap < 1) return 0;
    size_t n = 0;
    do {
        if (n >= cap || n >= 4) return 0;
        uint8_t byte = (uint8_t)(remaining % 128);
        remaining /= 128;
        if (remaining > 0) byte |= 0x80;
        dst[n++] = byte;
    } while (remaining > 0);
    return n;
}

/* 追加 2 字节长度前缀 + UTF-8 字符串；失败返回 0（不写入半个字符），成功返回 1 */
static int tile_mqtt_append_str(uint8_t *buf, size_t *pos, const char *s, size_t cap)
{
    size_t n = s ? strlen(s) : 0;
    if (*pos > cap || n > 65535 || cap - *pos < 2 || n > cap - *pos - 2) return 0;
    buf[(*pos)++] = (uint8_t)((n >> 8) & 0xFF);
    buf[(*pos)++] = (uint8_t)(n & 0xFF);
    if (n) memcpy(buf + *pos, s, n);
    *pos += n;
    return 1;
}

int tile_esp8266_mqtt_publish(const char *broker, int port, const char *client_id,
                              const char *topic, const char *payload)
{
    if (!broker || !broker[0] || !topic || !topic[0] || port <= 0 || port > 65535) return 0;
    WiFiClient client;
    client.setTimeout(5000);
    if (!client.connect(broker, (uint16_t)port)) return 0;

    uint8_t frame[TILE_MQTT_FRAME_CAP];
    memset(frame, 0, sizeof(frame));
    size_t pos = 0;
    /* CONNECT 固定头 + 变长剩余长度（1~4 字节） */
    if (TILE_MQTT_FRAME_CAP < 2) { client.stop(); return 0; }
    frame[pos++] = 0x10;
    size_t vlen_pos = pos;
    pos += 4; /* 预留标准 1~4 字节剩余长度空间，写入后再按最小编码回填 */
    size_t vstart = pos;

    /* CONNECT 可变头：协议名 "MQTT" + 级别 4 + 标志 0x02(clean session) + keepalive 60 */
    if (!tile_mqtt_append_str(frame, &pos, "MQTT", sizeof(frame)) ||
        TILE_MQTT_FRAME_CAP - pos < 4) {
        client.stop(); return 0;
    }
    frame[pos++] = 0x04;
    frame[pos++] = 0x02;
    frame[pos++] = 0x00; frame[pos++] = 0x3C;
    if (!tile_mqtt_append_str(frame, &pos, client_id && client_id[0] ? client_id : "tilemcu_esp8266", sizeof(frame))) {
        client.stop(); return 0;
    }
    size_t remaining = pos - vstart;
    size_t rlen = tile_mqtt_remaining_len(frame + vlen_pos, 4, remaining);
    if (rlen == 0 || vlen_pos + rlen > vstart) { client.stop(); return 0; }
    if (rlen < 4) memmove(frame + vlen_pos + rlen, frame + vstart, remaining);
    pos -= (4 - rlen);
    if (client.write(frame, pos) != pos) { client.stop(); return 0; }

    /* 等待 CONNACK（0x20 0x02 ...） */
    unsigned long start = millis();
    uint8_t ack[4];
    int got = 0;
    while ((millis() - start) < 5000 && got < 4) {
        if (client.available()) {
            ack[got++] = (uint8_t)client.read();
        } else {
            delay(10);
            yield();
        }
    }
    if (got < 4 || ack[0] != 0x20 || ack[1] != 0x02 || ack[3] != 0) { client.stop(); return 0; }

    /* PUBLISH QoS0 帧：固定头 + 变长剩余长度 + topic + payload */
    pos = 0;
    frame[pos++] = 0x30;
    vlen_pos = pos;
    pos += 4; /* 预留标准 1~4 字节剩余长度空间 */
    vstart = pos;
    if (!tile_mqtt_append_str(frame, &pos, topic, sizeof(frame))) { client.stop(); return 0; }
    const char *pl = payload ? payload : "";
    size_t plen = strlen(pl);
    size_t avail = sizeof(frame) - pos;
    if (plen > avail) { client.stop(); return 0; } /* 超长载荷直接失败，不截断 UTF-8 */
    if (plen > 0) memcpy(frame + pos, pl, plen);
    pos += plen;
    remaining = pos - vstart;
    rlen = tile_mqtt_remaining_len(frame + vlen_pos, 4, remaining);
    if (rlen == 0 || vlen_pos + rlen > vstart) { client.stop(); return 0; }
    if (rlen < 4) memmove(frame + vlen_pos + rlen, frame + vstart, remaining);
    pos -= (4 - rlen);
    size_t written = client.write(frame, pos);
    client.stop();
    return written == pos ? 1 : 0;
}

/* ===== Arduino GPIO / UART 硬件钩子（对接 TileMCU 生成的 bsp_* API） ===== */
static int tile_arduino_pin(const char *pin) {
    static const int nodemcu_d[9] = {16, 5, 4, 0, 2, 14, 12, 13, 15};
    if (!pin || !pin[0]) return 2;
    if ((pin[0] == 'D' || pin[0] == 'd') && pin[1] >= '0' && pin[1] <= '8' && pin[2] == '\0') {
        return nodemcu_d[pin[1] - '0'];
    }
    if ((pin[0] == 'A' || pin[0] == 'a') && pin[1] == '0' && pin[2] == '\0') {
#ifdef A0
        return A0;
#else
        return 17;
#endif
    }
    while (*pin && !(*pin >= '0' && *pin <= '9')) pin++;
    return atoi(pin);
}
extern "C" {
void bsp_gpio_init(const char *pin, const char *mode) {
    int p = tile_arduino_pin(pin);
    if (mode && strstr(mode, "IN_PULLUP")) pinMode(p, INPUT_PULLUP);
    else if (mode && strstr(mode, "IN_PULLDOWN") && p == 16) pinMode(p, INPUT_PULLDOWN_16);
    else if (mode && strstr(mode, "OUT_OD")) pinMode(p, OUTPUT_OPEN_DRAIN);
    else if (mode && strstr(mode, "OUT")) pinMode(p, OUTPUT);
    else pinMode(p, INPUT);
}
void bsp_gpio_write(const char *pin, int level) { digitalWrite(tile_arduino_pin(pin), level ? HIGH : LOW); }
int bsp_gpio_read(const char *pin) { return digitalRead(tile_arduino_pin(pin)); }
void bsp_gpio_toggle(const char *pin) {
    int p = tile_arduino_pin(pin);
    digitalWrite(p, digitalRead(p) ? LOW : HIGH);
}
void bsp_uart_init(const char *instance, int baud, const char *tx, const char *rx) {
    (void)instance; (void)tx; (void)rx;
    Serial.begin(baud > 0 ? baud : 115200);
}
void bsp_uart_send(const char *instance, const char *data) {
    (void)instance;
    if (data) Serial.print(data);
}
int bsp_uart_recv(const char *instance, uint8_t *buf, int len) {
    (void)instance;
    if (!buf || len <= 0) return 0;
    int n = 0;
    while (n < len && Serial.available()) buf[n++] = (uint8_t)Serial.read();
    return n;
}
unsigned bsp_millis(void) { return (unsigned)millis(); }
void bsp_delay_ms(unsigned ms) { delay(ms); }
}
`

// esp8266ArduinoBSPHooksSource is appended to the ESP8266 Arduino runtime .cpp.
// It provides strong implementations of the weak bsp_hw_* hooks used by the
// pruned component BSP (I2C via Wire, ADC via A0, SPI via SPI, PWM via
// analogWrite) and the SPI bus init that the Arduino runtime owns.
const esp8266ArduinoBSPHooksSource = `
#include <Wire.h>
#include <SPI.h>

extern "C" {
int bsp_hw_i2c_read_bytes(const char *instance, int addr, uint8_t *buf, int len);
int bsp_hw_i2c_read_reg_bytes(const char *instance, int addr, int reg, uint8_t *buf, int len);
void bsp_hw_i2c_write_raw(const char *instance, int addr, const uint8_t *data, int len);
static int g_tile_esp8266_spi_sck = 14;
static int g_tile_esp8266_spi_mosi = 13;
static int g_tile_esp8266_spi_miso = 12;

void bsp_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs) {
    (void)instance;
    /* ESP8266 SPIClass 只支持固定硬件引脚且仅提供无参 begin()；这里用
     * GPIO 软件 SPI，任意 Sketch 引脚都能真实收发，避免引脚与硬件 SPI 不符。 */
    g_tile_esp8266_spi_sck = tile_arduino_pin(sck && sck[0] ? sck : "D5");
    g_tile_esp8266_spi_mosi = tile_arduino_pin(mosi && mosi[0] ? mosi : "D7");
    g_tile_esp8266_spi_miso = tile_arduino_pin(miso && miso[0] ? miso : "D6");
    pinMode(g_tile_esp8266_spi_sck, OUTPUT);
    pinMode(g_tile_esp8266_spi_mosi, OUTPUT);
    pinMode(g_tile_esp8266_spi_miso, INPUT);
    digitalWrite(g_tile_esp8266_spi_sck, LOW);
    if (cs && cs[0]) {
        int csp = tile_arduino_pin(cs);
        pinMode(csp, OUTPUT);
        digitalWrite(csp, HIGH);
    }
}
uint8_t bsp_hw_spi_transfer(const char *instance, uint8_t value) {
    (void)instance;
    uint8_t rx = 0;
    for (int bit = 7; bit >= 0; --bit) {
        digitalWrite(g_tile_esp8266_spi_mosi, (value >> bit) & 1);
        digitalWrite(g_tile_esp8266_spi_sck, HIGH);
        delayMicroseconds(1);
        rx = (uint8_t)((rx << 1) | (digitalRead(g_tile_esp8266_spi_miso) ? 1 : 0));
        digitalWrite(g_tile_esp8266_spi_sck, LOW);
        delayMicroseconds(1);
    }
    return rx;
}
void bsp_hw_i2c_init(const char *instance, int speed, const char *scl, const char *sda) {
    (void)instance;
    int sclp = tile_arduino_pin(scl && scl[0] ? scl : "D1");
    int sdap = tile_arduino_pin(sda && sda[0] ? sda : "D2");
    Wire.begin(sdap, sclp);
    if (speed > 0) Wire.setClock((uint32_t)speed);
    else Wire.setClock(100000);
}
void bsp_hw_i2c_write_raw(const char *instance, int addr, const uint8_t *data, int len) {
    (void)instance;
    if (!data || len <= 0) return;
    Wire.beginTransmission((uint8_t)addr);
    Wire.write(data, (size_t)len);
    Wire.endTransmission();
}
int bsp_hw_i2c_read_bytes(const char *instance, int addr, uint8_t *buf, int len) {
    (void)instance;
    if (!buf || len <= 0) return 0;
    size_t got = Wire.requestFrom((uint8_t)addr, (size_t)len);
    int n = 0;
    while (n < len && Wire.available()) buf[n++] = (uint8_t)Wire.read();
    return (int)got == len ? n : 0;
}
void bsp_hw_i2c_write_reg(const char *instance, int addr, int reg, int value) {
    (void)instance;
    Wire.beginTransmission((uint8_t)addr);
    Wire.write((uint8_t)(reg & 0xFF));
    Wire.write((uint8_t)(value & 0xFF));
    Wire.endTransmission();
}
int bsp_hw_i2c_read_reg_bytes(const char *instance, int addr, int reg, uint8_t *buf, int len) {
    (void)instance;
    if (!buf || len <= 0) return 0;
    Wire.beginTransmission((uint8_t)addr);
    Wire.write((uint8_t)(reg & 0xFF));
    Wire.endTransmission(false);
    return bsp_hw_i2c_read_bytes(instance, addr, buf, len);
}
int bsp_hw_i2c_read_reg(const char *instance, int addr, int reg) {
    uint8_t v = 0;
    if (bsp_hw_i2c_read_reg_bytes(instance, addr, reg, &v, 1) != 1) return 0;
    return (int)v;
}
void bsp_hw_i2c_write_bytes(const char *instance, int addr, int control, const uint8_t *data, int len) {
    (void)instance;
    if (!data || len <= 0) return;
    Wire.beginTransmission((uint8_t)addr);
    Wire.write((uint8_t)(control & 0xFF));
    Wire.write(data, (size_t)len);
    Wire.endTransmission();
}
void bsp_hw_uart_write(const char *instance, const uint8_t *data, int len) {
    (void)instance;
    if (data && len > 0) Serial.write(data, (size_t)len);
}
int bsp_hw_uart_read(const char *instance, uint8_t *buf, int max_len) {
    (void)instance;
    if (!buf || max_len <= 0) return 0;
    int n = 0;
    while (n < max_len && Serial.available()) buf[n++] = (uint8_t)Serial.read();
    return n;
}
int bsp_hw_adc_read(const char *instance, int channel) {
    (void)instance; (void)channel;
#ifdef A0
    return analogRead(A0) * 4;
#else
    return analogRead(17) * 4;
#endif
}
void bsp_hw_pwm_output(const char *timer, const char *channel, int hz, int duty) {
    (void)timer; (void)channel;
    int p = tile_arduino_pin(channel && channel[0] ? channel : "D1");
    if (hz > 0) analogWriteFreq((uint32_t)hz);
    if (duty < 0) duty = 0;
    if (duty > 100) duty = 100;
    analogWriteRange(1023);
    analogWrite(p, (int)((duty * 1023) / 100));
}
}
`
