package app

func atHTTPHostRuntimeSuffix(g *genCtx) string {
	if g != nil && g.usesATHTTP {
		return tileATHTTPRuntimeSource
	}
	return ""
}

// tileATHTTPRuntimeSource is the host-simulation implementation of the
// non-blocking AT HTTP helper used by the at.http_request / at.http_poll blocks.
// Real MCU exports implement the same contract in templates/bsp_cmsis.c
// (bsp_at_http_request / bsp_at_http_poll) with the RX-interrupt ring buffer.
const tileATHTTPRuntimeSource = `
/* ===== Ai-M61-32S / ESP AT HTTP 非阻塞收发（主机仿真） ===== */
static struct {
    char instance[12];
    int active;
    int status;
    unsigned start_ms;
    unsigned timeout_ms;
    char line[512];
    int line_len;
    char body[512];
    int body_len;
} g_tile_at_http;

static void tile_at_http_append_body(const char *line)
{
    int n = (int)strlen(line);
    if (n <= 0) return;
    if (g_tile_at_http.body_len > 0 && g_tile_at_http.body_len + 1 < (int)sizeof(g_tile_at_http.body)) {
        g_tile_at_http.body[g_tile_at_http.body_len++] = '\n';
    }
    for (int i = 0; i < n && g_tile_at_http.body_len + 1 < (int)sizeof(g_tile_at_http.body); ++i) {
        g_tile_at_http.body[g_tile_at_http.body_len++] = line[i];
    }
    g_tile_at_http.body[g_tile_at_http.body_len] = '\0';
}

static void tile_at_http_handle_line(void)
{
    g_tile_at_http.line[g_tile_at_http.line_len] = '\0';
    if (g_tile_at_http.line_len == 0) return;
    if (strcmp(g_tile_at_http.line, "OK") == 0) {
        g_tile_at_http.active = 0;
        g_tile_at_http.status = 1;
        return;
    }
    if (strncmp(g_tile_at_http.line, "ERROR", 5) == 0 ||
        strncmp(g_tile_at_http.line, "+CME ERROR", 10) == 0) {
        g_tile_at_http.active = 0;
        g_tile_at_http.status = -1;
        return;
    }
    if (strncmp(g_tile_at_http.line, "AT+", 3) == 0) return; /* 命令回显 */
    tile_at_http_append_body(g_tile_at_http.line);
}

int tile_at_http_request(const char *instance, const char *host, int port, const char *path, int timeout_ms)
{
    if (!instance || !host || !path) return 0;
    if (g_tile_at_http.active) return 0;
    {
        unsigned char stale[32];
        while (tile_uart_recv(instance, stale, (int)sizeof(stale)) > 0) { }
    }
    char cmd[384];
    int p = 0;
    const char *prefix = "AT+HTTPCLIENTLINE=1,2,application/x-www-form-urlencoded,";
    for (const char *s = prefix; *s && p + 1 < (int)sizeof(cmd); ++s) cmd[p++] = *s;
    for (const char *s = host; *s && p + 1 < (int)sizeof(cmd); ++s) cmd[p++] = *s;
    if (p + 1 < (int)sizeof(cmd)) cmd[p++] = ',';
    char tmp[12]; int n = 0, v = port > 0 ? port : 80;
    while (v > 0 && n < 12) { tmp[n++] = (char)('0' + v % 10); v /= 10; }
    while (n > 0 && p + 1 < (int)sizeof(cmd)) cmd[p++] = tmp[--n];
    if (p + 1 < (int)sizeof(cmd)) cmd[p++] = ',';
    for (const char *s = path; *s && p + 1 < (int)sizeof(cmd); ++s) cmd[p++] = *s;
    if (p + 2 < (int)sizeof(cmd)) { cmd[p++] = '\r'; cmd[p++] = '\n'; }
    cmd[p] = '\0';
    {
        int k = 0;
        while (instance[k] && k + 1 < (int)sizeof(g_tile_at_http.instance)) {
            g_tile_at_http.instance[k] = instance[k];
            ++k;
        }
        g_tile_at_http.instance[k] = '\0';
    }
    g_tile_at_http.active = 1;
    g_tile_at_http.status = 0;
    g_tile_at_http.start_ms = tile_millis();
    g_tile_at_http.timeout_ms = timeout_ms > 0 ? (unsigned)timeout_ms : 5000U;
    g_tile_at_http.line_len = 0;
    g_tile_at_http.body_len = 0;
    g_tile_at_http.body[0] = '\0';
    tile_uart_send(instance, cmd);
    return 1;
}

int tile_at_http_poll(const char *instance, char *resp, int resp_len)
{
    if (resp && resp_len > 0) resp[0] = '\0';
    if (!g_tile_at_http.active) {
        if (resp && resp_len > 0 && g_tile_at_http.body_len > 0) {
            int copy = g_tile_at_http.body_len < resp_len - 1 ? g_tile_at_http.body_len : resp_len - 1;
            memcpy(resp, g_tile_at_http.body, (size_t)copy);
            resp[copy] = '\0';
        }
        return g_tile_at_http.status;
    }
    if (!instance) instance = g_tile_at_http.instance;
    if (g_tile_at_http.timeout_ms > 0 &&
        (unsigned)(tile_millis() - g_tile_at_http.start_ms) >= g_tile_at_http.timeout_ms) {
        g_tile_at_http.active = 0;
        g_tile_at_http.status = -1;
    }
    unsigned char chunk[64];
    for (int round = 0; round < 4; ++round) {
        int n = tile_uart_recv(instance, chunk, (int)sizeof(chunk));
        if (n <= 0) break;
        for (int i = 0; i < n; ++i) {
            char c = (char)chunk[i];
            if (c == '\n') {
                tile_at_http_handle_line();
                g_tile_at_http.line_len = 0;
                if (!g_tile_at_http.active) break;
            } else if (c != '\r') {
                if (g_tile_at_http.line_len + 1 < (int)sizeof(g_tile_at_http.line)) {
                    g_tile_at_http.line[g_tile_at_http.line_len++] = c;
                }
            }
        }
    }
    if (resp && resp_len > 0 && g_tile_at_http.body_len > 0) {
        int copy = g_tile_at_http.body_len < resp_len - 1 ? g_tile_at_http.body_len : resp_len - 1;
        memcpy(resp, g_tile_at_http.body, (size_t)copy);
        resp[copy] = '\0';
    }
    return g_tile_at_http.status;
}
`
