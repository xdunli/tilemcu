//go:build !js

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestESP8266ArduinoMQTTFrameSafety compiles the MQTT frame helpers extracted
// verbatim from esp8266ArduinoRuntimeSource with a minimal Arduino WiFi stub and
// exercises long client_id / topic / payload and near-capacity boundary inputs.
// A native sanitizer/assertion failure (buffer overrun, unsigned underflow) fails
// the test directly.
func TestESP8266ArduinoMQTTFrameSafety(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping C++ MQTT frame harness in short mode")
	}
	raw, err := os.ReadFile(filepath.Join("internal", "app", "esp8266_arduino_runtime.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	start := strings.Index(src, "#define TILE_MQTT_FRAME_CAP")
	if start < 0 {
		t.Fatal("TILE_MQTT_FRAME_CAP not found in esp8266_arduino_runtime.go")
	}
	end := strings.Index(src[start:], "`")
	if end < 0 {
		t.Fatal("runtime source terminator not found")
	}
	frameCode := src[start : start+end]

	harness := `#include <stdint.h>
#include <stddef.h>
#include <string.h>
#include <stdio.h>
#include <stdlib.h>

static uint8_t g_guard[4096];

static int g_fail_write, g_fail_connect_write, g_force_connack;
static int g_received_connect, g_received_publish, g_sent_connack, g_expected_connect;
static unsigned long g_millis_now;
static size_t g_out_len;
static uint8_t *g_out;
static size_t g_out_cap;

struct FakeClient {
    void setTimeout(int) {}
    int connect(const char *, uint16_t) { return 1; }
    void stop() {}
    size_t write(const uint8_t *buf, size_t len) {
        if (g_fail_write && g_expected_connect && !g_received_connect) return len > 0 ? len - 1 : 0;
        if (len > g_out_cap - g_out_len) {
            fprintf(stderr, "BUFFER OVERFLOW in write(len=%u)\n", (unsigned)len);
            abort();
        }
        memcpy(g_out + g_out_len, buf, len);
        g_out_len += len;
        if (g_out[0] == 0x10) g_received_connect = 1;
        else if (g_out[0] == 0x30) g_received_publish = 1;
        if (g_fail_connect_write && g_out[0] == 0x10) {
            g_out_len--;
            return len - 1;
        }
        return len;
    }
    int available() {
        if (!g_force_connack || !g_received_connect) return 0;
        return 4;
    }
    int read() {
        static int i = 0;
        const uint8_t ack[8] = {0x20, 0x02, 0x00, 0x00, 0x20, 0x02, 0x00, 0x00};
        int r = ack[i];
        i = (i + 1) % 8;
        return r;
    }
};

static FakeClient g_client;
#define WiFiClient FakeClient
struct FakeWiFi { int status() { return 3; } } g_wifi;
#define WiFi g_wifi
static unsigned long fake_millis() { g_millis_now += 1000; return g_millis_now; }
static void fake_delay(unsigned long) {}
static void fake_yield() {}
#define millis fake_millis
#define delay fake_delay
#define yield fake_yield

` + frameCode + `
static int decode_remaining(const uint8_t *p, size_t cap, size_t *consumed, size_t *value) {
    size_t mult = 1, v = 0, n = 0;
    for (;;) {
        if (n >= 4 || n >= cap) return 0;
        uint8_t b = p[n++];
        v += (size_t)(b & 0x7F) * mult;
        if ((b & 0x80) == 0) break;
        mult *= 128;
    }
    *consumed = n;
    *value = v;
    return 1;
}

static int check_frame(const uint8_t *p, size_t len, uint8_t type) {
    if (len < 2 || p[0] != type) return -1;
    size_t consumed = 0, rem = 0;
    if (!decode_remaining(p + 1, len - 1, &consumed, &rem)) return -1;
    if (1 + consumed + rem != len) return -1;
    return (int)(consumed);
}

/* argv: client_id topic payload want_connect_sent want_publish_ok fail_write */
int main(int argc, char **argv) {
    if (argc < 7) return 2;
    const char *cid = argv[1], *topic = argv[2], *payload = argv[3];
    int want_connect = atoi(argv[4]), want_publish = atoi(argv[5]), fail_write = atoi(argv[6]);
    memset(g_guard, 0xA5, sizeof(g_guard));

    g_out = g_guard;
    g_out_len = 0;
    g_out_cap = sizeof(g_guard);
    g_out_len = 0;
    g_received_connect = g_received_publish = g_sent_connack = 0;
    g_force_connack = want_connect && !fail_write && want_publish;
    g_millis_now = 0;
    g_fail_write = fail_write;
    g_fail_connect_write = fail_write && want_connect;
    g_expected_connect = want_connect;
    int rc = tile_esp8266_mqtt_publish("broker", 1883, cid, topic, payload);

    if (fail_write && want_connect) {
        if (rc != 0 || g_received_publish) {
            fprintf(stderr, "expected CONNECT write failure, rc=%d\n", rc);
            return 1;
        }
        return 0;
    }
    if (!want_connect) {
        if (g_out_len != 0 || rc != 0) {
            fprintf(stderr, "expected CONNECT rejection, rc=%d out_len=%u\n", rc, (unsigned)g_out_len);
            return 1;
        }
        return 0;
    }
    if (g_out_len < 2 || g_guard[0] != 0x10) {
        fprintf(stderr, "no CONNECT frame written (len=%u)\n", (unsigned)g_out_len);
        return 1;
    }
    size_t conn_len = 0;
    int rl = 0;
    size_t conn_consumed = 0, conn_rem = 0;
    for (size_t candidate = 2; candidate <= g_out_len; ++candidate) {
        if (!decode_remaining(g_guard + 1, candidate - 1, &conn_consumed, &conn_rem)) continue;
        if (1 + conn_consumed + conn_rem != candidate) continue;
        int r = check_frame(g_guard, candidate, 0x10);
        if (r > 0) {
            conn_len = candidate;
            rl = r;
            break;
        }
    }
    if (conn_len == 0) {
        fprintf(stderr, "invalid CONNECT frame (len=%u)\n", (unsigned)g_out_len);
        return 1;
    }
    /* Verify CONNECT protocol name, level, flags, keepalive and client_id length prefix. */
    size_t p = 1 + (size_t)rl;
    const uint8_t proto_hdr[10] = {0x00, 0x04, 'M', 'Q', 'T', 'T', 0x04, 0x02, 0x00, 0x3C};
    if (p + 10 > conn_len || memcmp(g_guard + p, proto_hdr, 10) != 0) {
        fprintf(stderr, "invalid CONNECT variable header at p=%u (first bytes %02x %02x %02x)\n",
                (unsigned)p, g_guard[p], g_guard[p+1], g_guard[p+2]);
        return 1;
    }
    size_t cid_len = (size_t)g_guard[p + 10] * 256 + g_guard[p + 11];
    const char *expect_cid = (cid && cid[0]) ? cid : "tilemcu_esp8266";
    if (cid_len != strlen(expect_cid) || p + 12 + cid_len != conn_len ||
        memcmp(g_guard + p + 12, expect_cid, cid_len) != 0) {
        fprintf(stderr, "CONNECT client_id truncated or corrupt (len=%u, want=%u)\n",
                (unsigned)cid_len, (unsigned)strlen(expect_cid));
        return 1;
    }
    if (!want_publish) {
        if (rc != 0) {
            fprintf(stderr, "expected failure after CONNECT, rc=%d\n", rc);
            return 1;
        }
        return 0;
    }
    if (rc != 1) {
        fprintf(stderr, "expected publish success, rc=%d\n", rc);
        return 1;
    }
    size_t pub_off = conn_len;
    if (g_out_len - pub_off < 1 || g_guard[pub_off] != 0x30) {
        fprintf(stderr, "no PUBLISH frame written after CONNECT\n");
        return 1;
    }
    size_t pconsumed = 0, prem = 0;
    if (!decode_remaining(g_guard + pub_off + 1, g_out_len - pub_off - 1, &pconsumed, &prem) ||
        1 + pconsumed + prem != g_out_len - pub_off) {
        fprintf(stderr, "invalid PUBLISH remaining length\n");
        return 1;
    }
    int prl = check_frame(g_guard + pub_off, g_out_len - pub_off, 0x30);
    if (prl <= 0) {
        fprintf(stderr, "invalid PUBLISH frame (len=%u)\n", (unsigned)(g_out_len - pub_off));
        return 1;
    }
    size_t q = pub_off + 1 + (size_t)prl;
    size_t tlen = (size_t)g_guard[q] * 256 + g_guard[q + 1];
    if (q + 2 + tlen > g_out_len || tlen != strlen(topic) ||
        memcmp(g_guard + q + 2, topic, tlen) != 0) {
        fprintf(stderr, "PUBLISH topic truncated or corrupt\n");
        return 1;
    }
    size_t pl_start = q + 2 + tlen;
    size_t plen = g_out_len - pl_start;
    const char *pl = payload ? payload : "";
    if (plen != strlen(pl) || (plen && memcmp(g_guard + pl_start, pl, plen) != 0)) {
        fprintf(stderr, "PUBLISH payload truncated or corrupt (len=%u, want=%u)\n",
                (unsigned)plen, (unsigned)strlen(pl));
        return 1;
    }
    /* Guard bytes after frame must be untouched. */
    for (size_t i = g_out_len; i < sizeof(g_guard); ++i) {
        if (g_guard[i] != 0xA5) {
            fprintf(stderr, "guard byte corrupted at %u\n", (unsigned)i);
            return 1;
        }
    }
    return 0;
}
`

	dir := t.TempDir()
	cpp := filepath.Join(dir, "mqtt_harness.cpp")
	bin := filepath.Join(dir, "mqtt_harness.exe")
	if err := os.WriteFile(cpp, []byte(harness), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("g++", "-std=c++11", "-Wall", "-Wextra", "-O1", "-o", bin, cpp)
	if out, err := cmd.CombinedOutput(); err != nil {
		cmd = exec.Command("c++", "-std=c++11", "-Wall", "-Wextra", "-O1", "-o", bin, cpp)
		if out2, err2 := cmd.CombinedOutput(); err2 != nil {
			t.Skipf("no C++ compiler for MQTT frame harness (g++: %v %s; c++: %v %s)", err, out, err2, out2)
		}
	}

	longASCII := strings.Repeat("A", 300)
	utf8Char := "中" // 3 bytes, must never be split by truncation
	cases := []struct {
		name        string
		clientID    string
		topic       string
		payload     string
		wantConnect bool
		wantPublish bool
		failWrite   bool
	}{
		{"normal", "tilemcu_esp8266", "tilemcu/esp8266/telemetry", `{"temp":25}`, true, true, false},
		{"empty_optional", "", "t", "", true, true, false},
		{"long_client_id", longASCII, "t", "x", true, false, false},
		{"long_topic", "cid", "topic/" + longASCII, "x", true, false, false},
		{"long_payload", "cid", "t", longASCII + longASCII, true, false, false},
		{"payload_utf8_boundary", "cid", "t", strings.Repeat("a", 495) + utf8Char, true, false, false},
		{"publish_near_cap_ok", "cid", "t", strings.Repeat("b", 488), true, true, false},
		{"connect_near_cap_ok", strings.Repeat("c", 472), "t", "x", true, true, false},
		{"connect_write_failure", "cid", "t", "x", true, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := exec.Command(bin, tc.clientID, tc.topic, tc.payload,
				espTestItoa(boolToInt(tc.wantConnect)), espTestItoa(boolToInt(tc.wantPublish)),
				espTestItoa(boolToInt(tc.failWrite))).CombinedOutput()
			if err != nil {
				t.Fatalf("harness failed: %v\n%s", err, out)
			}
		})
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func espTestItoa(n int) string {
	if n == 0 {
		return "0"
	}
	return string(rune('0' + n))
}

// TestESP8266StubSymbolRename verifies non-Arduino export targets emit
// bsp_esp8266_* symbols matching their renamed header.
func TestESP8266StubSymbolRename(t *testing.T) {
	stub := renameArchPortableSymbols(esp8266PortStubSource)
	header := renameArchPortableSymbols(esp8266PortHeaderSource)
	for _, sym := range []string{
		"bsp_esp8266_wifi_connect", "bsp_esp8266_tcp_connect", "bsp_esp8266_tcp_send",
		"bsp_esp8266_udp_send", "bsp_esp8266_http_request", "bsp_esp8266_mqtt_publish",
	} {
		if !strings.Contains(header, sym) || !strings.Contains(stub, sym) {
			t.Fatalf("missing renamed symbol %s in header/stub", sym)
		}
	}
	if strings.Contains(stub, "tile_esp8266_") {
		t.Fatalf("stub still has tile_esp8266_ symbols: %s", stub)
	}
}
