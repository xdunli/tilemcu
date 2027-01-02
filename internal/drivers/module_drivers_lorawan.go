//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"strings"
	"tilemcu/internal/catalog"
)

func isLoRaWANRa08Module(m catalog.ModuleSpec) bool {
	if m.Category != "lorawan" {
		return false
	}
	name := strings.ToUpper(strings.TrimSpace(m.Name))
	return strings.HasPrefix(name, "RA-08")
}

func isLoRaWANRa09Module(m catalog.ModuleSpec) bool {
	if m.Category != "lorawan" {
		return false
	}
	name := strings.ToUpper(strings.TrimSpace(m.Name))
	return strings.HasPrefix(name, "RA-09")
}

func writeLoRaWANModuleDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) bool {
	var tpl string
	switch {
	case isLoRaWANRa08Module(m):
		tpl = lorawanRa08DriverTemplate
	case isLoRaWANRa09Module(m):
		tpl = lorawanRa09DriverTemplate
	default:
		return false
	}
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	b.WriteString(tpl)
	return true
}

// lorawanRa08DriverTemplate targets the official Ai-Thinker LoRaWAN Ra-08
// linkwan_ica_at firmware (ASR6601CB): +CJOINMODE / +CDEVEUI / +CAPPEUI /
// +CAPPKEY / +CDEVADDR / +CNWKSKEY / +CAPPSKEY / +CADR / +CDATARATE /
// +CJOIN / +DTRX / +DRX?.
const lorawanRa08DriverTemplate = `/* ==== Ra-08 / ASR6601CB 官方 LoRaWAN AT 方言（linkwan_ica_at） ==== */
static int __P___g_activation = 1;

static int __P___HexVal(char c)
{
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

static int __P___NormHex(const char *src, char *dst, int dst_size)
{
    int n = 0;
    char c;
    if (!src || !dst || dst_size <= 0) return 0;
    while (*src) {
        c = *src++;
        if (c == ':' || c == '-' || c == ' ') continue;
        if (c >= 'a' && c <= 'z') c = (char)(c - 'a' + 'A');
        if (!((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F'))) return 0;
        if (n >= dst_size - 1) return 0;
        dst[n++] = c;
    }
    dst[n] = 0;
    return n;
}

static int __P___TextToHex(const char *text, char *out, int max_bytes)
{
    int i;
    unsigned char c;
    if (!text || !out || max_bytes <= 0) return 0;
    for (i = 0; text[i] && i < max_bytes; ++i) {
        c = (unsigned char)text[i];
        out[i * 2] = "0123456789ABCDEF"[c >> 4];
        out[i * 2 + 1] = "0123456789ABCDEF"[c & 0x0F];
    }
    out[i * 2] = 0;
    return i;
}

static int __P___DrFromSfBw(int bw_khz, int sf)
{
    if (bw_khz >= 250) return 6;
    if (sf >= 12) return 0;
    if (sf == 11) return 1;
    if (sf == 10) return 2;
    if (sf == 9) return 3;
    if (sf == 8) return 4;
    return 5;
}

static int __P___DrFromRate(const char *rate)
{
    if (!rate) return -1;
    if (strstr(rate, "SF12")) return 0;
    if (strstr(rate, "SF11")) return 1;
    if (strstr(rate, "SF10")) return 2;
    if (strstr(rate, "SF9")) return 3;
    if (strstr(rate, "SF8")) return 4;
    if (strstr(rate, "SF7BW250")) return 6;
    if (strstr(rate, "SF7")) return 5;
    return -1;
}

static int __P___WaitFor(const char *ok, const char *fail, int timeout_ms, char *acc, int acc_len)
{
    char chunk[48];
    const char *hay;
    int n;
    unsigned t0 = tile_millis();
    if (timeout_ms <= 0) timeout_ms = 10000;
    while ((int)(tile_millis() - t0) < timeout_ms) {
        n = tile_uart_recv(__P___g_uart, (uint8_t *)chunk, (int)sizeof(chunk) - 1);
        if (n > 0) {
            chunk[n] = 0;
            if (acc && acc_len > 0) {
                size_t cur = strlen(acc);
                if (cur + (size_t)n < (size_t)acc_len) strcat(acc, chunk);
                else if (cur + 1 < (size_t)acc_len) strncat(acc, chunk, (size_t)acc_len - 1 - cur);
            }
            hay = (acc && acc_len > 0) ? acc : chunk;
            if (ok && strstr(hay, ok)) return 1;
            if (fail && strstr(hay, fail)) return -1;
        }
        tile_delay_ms(10);
    }
    return 0;
}

static void __P___Sleep(void)
{
    /* Ra-08 linkwan AT 固件没有 AT 休眠指令，保留接口避免发送无效命令 */
    tile_trace("Ra-08 sleep: unsupported by LoRaWAN AT firmware");
}

static void __P___DeepSleep(int duration_ms)
{
    (void)duration_ms;
    tile_trace("Ra-08 deep sleep: unsupported by LoRaWAN AT firmware");
}

static void __P___Wake(void)
{
    __P___AtCommand("AT", "OK", 1000, NULL, 0);
}

static void __P___LoraConfig(float freq_mhz, int bw_khz, int sf, int cr, int power_dbm, int sync_word, int crc_on, int preamble)
{
    char cmd[24];
    (void)freq_mhz; (void)cr; (void)power_dbm; (void)sync_word; (void)crc_on; (void)preamble;
    /* Ra-08 的 LoRaWAN 协议栈管理信道/同步字/CRC/前导码，这里只切换 ADR 与速率 */
    __P___AtCommand("AT+CADR=0", "OK", 1000, NULL, 0);
    snprintf(cmd, sizeof(cmd), "AT+CDATARATE=%d", __P___DrFromSfBw(bw_khz, sf));
    __P___AtCommand(cmd, "OK", 1000, NULL, 0);
}

static void __P___LoraStartReceive(int timeout_ms)
{
    (void)timeout_ms;
    /* LoRaWAN 下行由协议栈在入网/上行后的接收窗口自动接收，可用 LoRaWAN 接收积木通过 AT+DRX? 取回 */
}

static void __P___LoRaSleep(int sleep)
{
    (void)sleep;
}

static void __P___LoRaReadSignal(int *rssi_dbm, int *snr_db)
{
    /* linkwan AT 未提供单值 RSSI/SNR 查询，保留默认值避免发送不存在的指令 */
    __P___g_rssi = -120; __P___g_snr = 0;
    if (rssi_dbm) *rssi_dbm = __P___g_rssi;
    if (snr_db) *snr_db = __P___g_snr;
}

static void __P___LoRaWANConfig(const char *region, int activation, const char *dev_eui, const char *join_eui, const char *app_key, const char *dev_addr, const char *nwk_skey, const char *app_skey, int adr_on, const char *data_rate)
{
    char hex[40];
    char cmd[96];
    int n, dr;
    (void)region; /* Ra-08 固件固定 CN470A 频段 */
    __P___g_activation = activation;
    if (activation == 1) {
        n = __P___NormHex(dev_eui, hex, (int)sizeof(hex));
        if (n == 16) { snprintf(cmd, sizeof(cmd), "AT+CDEVEUI=%s", hex); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
        n = __P___NormHex(join_eui, hex, (int)sizeof(hex));
        if (n == 16) { snprintf(cmd, sizeof(cmd), "AT+CAPPEUI=%s", hex); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
        n = __P___NormHex(app_key, hex, (int)sizeof(hex));
        if (n == 32) { snprintf(cmd, sizeof(cmd), "AT+CAPPKEY=%s", hex); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
        __P___AtCommand("AT+CJOINMODE=0", "OK", 1000, NULL, 0); /* 0=OTAA */
    } else {
        n = __P___NormHex(dev_addr, hex, (int)sizeof(hex));
        if (n == 8) { snprintf(cmd, sizeof(cmd), "AT+CDEVADDR=%s", hex); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
        n = __P___NormHex(nwk_skey, hex, (int)sizeof(hex));
        if (n == 32) { snprintf(cmd, sizeof(cmd), "AT+CNWKSKEY=%s", hex); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
        n = __P___NormHex(app_skey, hex, (int)sizeof(hex));
        if (n == 32) { snprintf(cmd, sizeof(cmd), "AT+CAPPSKEY=%s", hex); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
        __P___AtCommand("AT+CJOINMODE=1", "OK", 1000, NULL, 0); /* 1=ABP，设置后协议栈立即置为已入网 */
    }
    dr = __P___DrFromRate(data_rate);
    if (adr_on || dr < 0) {
        __P___AtCommand("AT+CADR=1", "OK", 1000, NULL, 0);
    } else {
        __P___AtCommand("AT+CADR=0", "OK", 1000, NULL, 0);
        snprintf(cmd, sizeof(cmd), "AT+CDATARATE=%d", dr);
        __P___AtCommand(cmd, "OK", 1000, NULL, 0);
    }
    __P___AtCommand("AT+CAPPPORT=2", "OK", 1000, NULL, 0);
    __P___AtCommand("AT+CCONFIRM=0", "OK", 1000, NULL, 0);
}

static int __P___LoRaWANJoin(int timeout_ms)
{
    char resp[192];
    int rc;
    if (timeout_ms <= 0) timeout_ms = 15000;
    if (__P___g_activation != 1) return 1; /* ABP 配置时已就绪 */
    resp[0] = 0;
    if (!__P___AtCommand("AT+CJOIN=1,1,8,8", "OK", 2000, resp, (int)sizeof(resp))) return 0;
    if (strstr(resp, "+CJOIN:OK")) return 1;
    if (strstr(resp, "+CJOIN:FAIL")) return 0;
    rc = __P___WaitFor("+CJOIN:OK", "+CJOIN:FAIL", timeout_ms, resp, (int)sizeof(resp));
    return rc == 1;
}

static int __P___LoRaWANSendText(const char *text, int port, int confirmed)
{
    char hex[401];
    char cmd[460];
    char resp[96];
    int n;
    if (!text) return 0;
    n = __P___TextToHex(text, hex, 200);
    if (n <= 0) return 0;
    if (port < 1 || port > 223) port = 2;
    snprintf(cmd, sizeof(cmd), "AT+CAPPPORT=%d", port);
    __P___AtCommand(cmd, "OK", 1000, NULL, 0);
    snprintf(cmd, sizeof(cmd), "AT+CCONFIRM=%d", confirmed ? 1 : 0);
    __P___AtCommand(cmd, "OK", 1000, NULL, 0);
    snprintf(cmd, sizeof(cmd), "AT+DTRX=%d,1,%d,%s", confirmed ? 1 : 0, n, hex);
    resp[0] = 0;
    return __P___AtCommand(cmd, "OK+SEND", confirmed ? 8000 : 3000, resp, (int)sizeof(resp));
}

static int __P___LoRaWANReceive(uint8_t *buf, int max_len)
{
    char resp[384];
    const char *p;
    int len = 0, i, hi, lo;
    if (!buf || max_len <= 0) return 0;
    resp[0] = 0;
    if (!__P___AtCommand("AT+DRX?", "OK", 1500, resp, (int)sizeof(resp))) return 0;
    p = strstr(resp, "+DRX:");
    if (!p) return 0;
    p += 5;
    while (*p >= '0' && *p <= '9') { len = len * 10 + (*p - '0'); ++p; }
    if (len <= 0 || *p != ',') return 0;
    ++p;
    if (len > max_len) len = max_len;
    for (i = 0; i < len; ++i) {
        hi = __P___HexVal(p[i * 2]);
        if (hi < 0) break;
        lo = __P___HexVal(p[i * 2 + 1]);
        if (lo < 0) break;
        buf[i] = (uint8_t)((hi << 4) | lo);
    }
    return i;
}
`

// lorawanRa09DriverTemplate targets the STMicroelectronics LoRaWAN_AT_Slave
// example shipped in the official Ai-Thinker LoRaWAN Ra-09 repository
// (STM32WLE5CCU6): AT+DEUI / AT+APPEUI / AT+APPKEY / AT+NWKSKEY / AT+APPSKEY /
// AT+DADDR / AT+BAND / AT+ADR / AT+DR / AT+JOIN / AT+SEND=port:ack:hex and
// +EVT:JOINED / +EVT:JOIN FAILED / +EVT:<port>:<len>:<hex>.
//
// Note: the repository's default product application (UART_To_LoRa) is a
// point-to-point UART-to-LoRa transparent firmware (AT+CADDR/AT+CTXADDR/
// AT+CTX), not LoRaWAN. Users running that firmware should use the generic
// UART AT command blocks instead.
const lorawanRa09DriverTemplate = `/* ==== Ra-09 / STM32WLE5CCU6 LoRaWAN AT 方言（LoRaWAN_AT_Slave 固件） ==== */
static int __P___g_activation = 1;

static int __P___HexVal(char c)
{
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

static int __P___NormHex(const char *src, char *dst, int dst_size)
{
    int n = 0;
    char c;
    if (!src || !dst || dst_size <= 0) return 0;
    while (*src) {
        c = *src++;
        if (c == ':' || c == '-' || c == ' ') continue;
        if (c >= 'a' && c <= 'z') c = (char)(c - 'a' + 'A');
        if (!((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F'))) return 0;
        if (n >= dst_size - 1) return 0;
        dst[n++] = c;
    }
    dst[n] = 0;
    return n;
}

static int __P___FormatColon(const char *hex, char *out, int out_size)
{
    int i, j = 0;
    int n = (int)strlen(hex);
    if (!out || out_size <= 0) return 0;
    for (i = 0; i < n; ++i) {
        if (i > 0 && (i % 2) == 0) {
            if (j >= out_size - 1) return 0;
            out[j++] = ':';
        }
        if (j >= out_size - 1) return 0;
        out[j++] = hex[i];
    }
    out[j] = 0;
    return j;
}

static int __P___TextToHex(const char *text, char *out, int max_bytes)
{
    int i;
    unsigned char c;
    if (!text || !out || max_bytes <= 0) return 0;
    for (i = 0; text[i] && i < max_bytes; ++i) {
        c = (unsigned char)text[i];
        out[i * 2] = "0123456789ABCDEF"[c >> 4];
        out[i * 2 + 1] = "0123456789ABCDEF"[c & 0x0F];
    }
    out[i * 2] = 0;
    return i;
}

static int __P___DrFromSfBw(int bw_khz, int sf)
{
    if (bw_khz >= 250) return 6;
    if (sf >= 12) return 0;
    if (sf == 11) return 1;
    if (sf == 10) return 2;
    if (sf == 9) return 3;
    if (sf == 8) return 4;
    return 5;
}

static int __P___DrFromRate(const char *rate)
{
    if (!rate) return -1;
    if (strstr(rate, "SF12")) return 0;
    if (strstr(rate, "SF11")) return 1;
    if (strstr(rate, "SF10")) return 2;
    if (strstr(rate, "SF9")) return 3;
    if (strstr(rate, "SF8")) return 4;
    if (strstr(rate, "SF7BW250")) return 6;
    if (strstr(rate, "SF7")) return 5;
    return -1;
}

static int __P___BandFromRegion(const char *region)
{
    if (!region) return 2;
    if (strcmp(region, "AS923") == 0) return 0;
    if (strcmp(region, "AU915") == 0) return 1;
    if (strcmp(region, "CN470") == 0) return 2;
    if (strcmp(region, "CN779") == 0) return 3;
    if (strcmp(region, "EU433") == 0) return 4;
    if (strcmp(region, "EU868") == 0) return 5;
    if (strcmp(region, "KR920") == 0) return 6;
    if (strcmp(region, "IN865") == 0) return 7;
    if (strcmp(region, "US915") == 0) return 8;
    if (strcmp(region, "RU864") == 0) return 9;
    return 2;
}

static int __P___WaitFor(const char *ok, const char *fail, int timeout_ms, char *acc, int acc_len)
{
    char chunk[48];
    const char *hay;
    int n;
    unsigned t0 = tile_millis();
    if (timeout_ms <= 0) timeout_ms = 10000;
    while ((int)(tile_millis() - t0) < timeout_ms) {
        n = tile_uart_recv(__P___g_uart, (uint8_t *)chunk, (int)sizeof(chunk) - 1);
        if (n > 0) {
            chunk[n] = 0;
            if (acc && acc_len > 0) {
                size_t cur = strlen(acc);
                if (cur + (size_t)n < (size_t)acc_len) strcat(acc, chunk);
                else if (cur + 1 < (size_t)acc_len) strncat(acc, chunk, (size_t)acc_len - 1 - cur);
            }
            hay = (acc && acc_len > 0) ? acc : chunk;
            if (ok && strstr(hay, ok)) return 1;
            if (fail && strstr(hay, fail)) return -1;
        }
        tile_delay_ms(10);
    }
    return 0;
}

static void __P___Sleep(void)
{
    /* LoRaWAN_AT_Slave 未提供 AT 休眠指令；保留接口避免发送无效命令 */
    tile_trace("Ra-09 LoRaWAN sleep: unsupported by LoRaWAN_AT_Slave firmware");
}

static void __P___DeepSleep(int duration_ms)
{
    (void)duration_ms;
    tile_trace("Ra-09 LoRaWAN deep sleep: unsupported by LoRaWAN_AT_Slave firmware");
}

static void __P___Wake(void)
{
    __P___AtCommand("AT", "OK", 1000, NULL, 0);
}

static void __P___LoraConfig(float freq_mhz, int bw_khz, int sf, int cr, int power_dbm, int sync_word, int crc_on, int preamble)
{
    char cmd[24];
    (void)freq_mhz; (void)cr; (void)power_dbm; (void)sync_word; (void)crc_on; (void)preamble;
    /* LoRaWAN 协议栈管理频率/带宽/同步字/CRC；这里只切换 ADR 与速率 */
    __P___AtCommand("AT+ADR=0", "OK", 1000, NULL, 0);
    snprintf(cmd, sizeof(cmd), "AT+DR=%d", __P___DrFromSfBw(bw_khz, sf));
    __P___AtCommand(cmd, "OK", 1000, NULL, 0);
}

static void __P___LoraStartReceive(int timeout_ms)
{
    (void)timeout_ms;
    /* 下行通过 +EVT:<port>:<len>:<hex> URC 异步上报，可用 LoRaWAN 接收积木解析 */
}

static void __P___LoRaSleep(int sleep)
{
    (void)sleep;
}

static void __P___LoRaReadSignal(int *rssi_dbm, int *snr_db)
{
    /* 信号质量随 +EVT:RX_x URC 上报；保留默认值避免发送不存在的查询指令 */
    __P___g_rssi = -120; __P___g_snr = 0;
    if (rssi_dbm) *rssi_dbm = __P___g_rssi;
    if (snr_db) *snr_db = __P___g_snr;
}

static void __P___LoRaWANConfig(const char *region, int activation, const char *dev_eui, const char *join_eui, const char *app_key, const char *dev_addr, const char *nwk_skey, const char *app_skey, int adr_on, const char *data_rate)
{
    char hex[40];
    char col[56];
    char cmd[96];
    int n, dr;
    __P___g_activation = activation;
    n = __P___NormHex(dev_eui, hex, (int)sizeof(hex));
    if (n == 16 && __P___FormatColon(hex, col, (int)sizeof(col))) { snprintf(cmd, sizeof(cmd), "AT+DEUI=%s", col); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
    n = __P___NormHex(join_eui, hex, (int)sizeof(hex));
    if (n == 16 && __P___FormatColon(hex, col, (int)sizeof(col))) { snprintf(cmd, sizeof(cmd), "AT+APPEUI=%s", col); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
    n = __P___NormHex(app_key, hex, (int)sizeof(hex));
    if (n == 32 && __P___FormatColon(hex, col, (int)sizeof(col))) { snprintf(cmd, sizeof(cmd), "AT+APPKEY=%s", col); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
    n = __P___NormHex(dev_addr, hex, (int)sizeof(hex));
    if (n == 8 && __P___FormatColon(hex, col, (int)sizeof(col))) { snprintf(cmd, sizeof(cmd), "AT+DADDR=%s", col); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
    n = __P___NormHex(nwk_skey, hex, (int)sizeof(hex));
    if (n == 32 && __P___FormatColon(hex, col, (int)sizeof(col))) { snprintf(cmd, sizeof(cmd), "AT+NWKSKEY=%s", col); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
    n = __P___NormHex(app_skey, hex, (int)sizeof(hex));
    if (n == 32 && __P___FormatColon(hex, col, (int)sizeof(col))) { snprintf(cmd, sizeof(cmd), "AT+APPSKEY=%s", col); __P___AtCommand(cmd, "OK", 1000, NULL, 0); }
    snprintf(cmd, sizeof(cmd), "AT+BAND=%d", __P___BandFromRegion(region));
    __P___AtCommand(cmd, "OK", 1000, NULL, 0);
    dr = __P___DrFromRate(data_rate);
    if (adr_on || dr < 0) {
        __P___AtCommand("AT+ADR=1", "OK", 1000, NULL, 0);
    } else {
        __P___AtCommand("AT+ADR=0", "OK", 1000, NULL, 0);
        snprintf(cmd, sizeof(cmd), "AT+DR=%d", dr);
        __P___AtCommand(cmd, "OK", 1000, NULL, 0);
    }
    /* 激活方式由随后的 AT+JOIN=1(OTAA)/0(ABP) 选择；如需掉电保存可执行 AT+CS */
}

static int __P___LoRaWANJoin(int timeout_ms)
{
    char resp[192];
    char cmd[24];
    int rc;
    if (timeout_ms <= 0) timeout_ms = 15000;
    snprintf(cmd, sizeof(cmd), "AT+JOIN=%d", __P___g_activation == 1 ? 1 : 0);
    resp[0] = 0;
    if (!__P___AtCommand(cmd, "OK", 2000, resp, (int)sizeof(resp))) return 0;
    if (strstr(resp, "+EVT:JOINED")) return 1;
    if (strstr(resp, "+EVT:JOIN FAILED")) return 0;
    rc = __P___WaitFor("+EVT:JOINED", "+EVT:JOIN FAILED", timeout_ms, resp, (int)sizeof(resp));
    return rc == 1;
}

static int __P___LoRaWANSendText(const char *text, int port, int confirmed)
{
    char hex[401];
    char cmd[460];
    int n;
    if (!text) return 0;
    n = __P___TextToHex(text, hex, 200);
    if (n <= 0) return 0;
    if (port < 1 || port > 223) port = 2;
    snprintf(cmd, sizeof(cmd), "AT+SEND=%d:%d:%s", port, confirmed ? 1 : 0, hex);
    return __P___AtCommand(cmd, "OK", confirmed ? 8000 : 3000, NULL, 0);
}

static int __P___LoRaWANReceive(uint8_t *buf, int max_len)
{
    char resp[256];
    char chunk[48];
    const char *p;
    const char *q;
    int n, len = 0, i, hi, lo, port, digits;
    unsigned t0;
    if (!buf || max_len <= 0) return 0;
    resp[0] = 0;
    t0 = tile_millis();
    while ((int)(tile_millis() - t0) < 80) {
        n = tile_uart_recv(__P___g_uart, (uint8_t *)chunk, (int)sizeof(chunk) - 1);
        if (n > 0) {
            chunk[n] = 0;
            if (strlen(resp) + (size_t)n < sizeof(resp) - 1) strcat(resp, chunk);
            t0 = tile_millis();
        } else {
            tile_delay_ms(5);
        }
    }
    p = resp;
    while ((p = strstr(p, "+EVT:")) != NULL) {
        q = p + 5;
        port = 0; digits = 0;
        while (*q >= '0' && *q <= '9') { port = port * 10 + (*q - '0'); ++q; ++digits; }
        if (digits == 0 || *q != ':') { p += 5; continue; }
        ++q;
        len = 0; digits = 0;
        /* LoRaWAN_AT_Slave 的 +EVT:<port>:<len>:<hex> 长度字段用 %02X 十六进制输出 */
        while ((hi = __P___HexVal(*q)) >= 0) { len = (len << 4) | hi; ++q; ++digits; }
        if (digits == 0 || *q != ':') { p += 5; continue; }
        ++q;
        if (len <= 0) return 0;
        if (len > max_len) len = max_len;
        for (i = 0; i < len; ++i) {
            hi = __P___HexVal(q[i * 2]);
            if (hi < 0) break;
            lo = __P___HexVal(q[i * 2 + 1]);
            if (lo < 0) break;
            buf[i] = (uint8_t)((hi << 4) | lo);
        }
        (void)port;
        return i;
    }
    return 0;
}
`
