//go:build !js || codegen_worker

package codegen

import "strings"

// ApplyCH32VHardwareHooks replaces the generic weak hardware hooks in
// bsp_arch.c with self-contained CH32V30x register-level implementations for
// GPIO, soft-I2C, USART, ADC and DS18B20/analog component reads. The generated
// bsp_arch.c no longer depends on an external SDK peripheral library, so a
// MounRiver export for CH32V303/CH32V30x can drive OLED, UART, ADC and DS18B20
// directly on real hardware.
func ApplyCH32VHardwareHooks(s string) string {
	const startMarker = "/* ===== Weak hardware hooks: override in board files for exact pin routing ===== */"
	const endMarker = "/* ===== Core platform ===== */"
	start := strings.Index(s, startMarker)
	end := strings.Index(s, endMarker)
	if start < 0 || end <= start {
		return s
	}
	return s[:start] + ch32vHardwareHooksSource + "\n\n" + s[end:]
}

const ch32vHardwareHooksSource = `/* ===== CH32V30x real hardware hooks (WCH QingKe, 8 MHz HSI default) ===== */
#if defined(__GNUC__) && !defined(__ARMCC_VERSION)
#define CH32V_OPT_O2 __attribute__((optimize("O2")))
#else
#define CH32V_OPT_O2
#endif
#define CH32V_RCC_BASE   0x40021000UL
#define CH32V_GPIOA_BASE 0x40010800UL
#define CH32V_GPIOB_BASE 0x40010C00UL
#define CH32V_GPIOC_BASE 0x40011000UL
#define CH32V_GPIOD_BASE 0x40011400UL
#define CH32V_GPIOE_BASE 0x40011800UL
#define CH32V_USART1_BASE 0x40013800UL
#define CH32V_USART2_BASE 0x40004400UL
#define CH32V_USART3_BASE 0x40004800UL
#define CH32V_ADC1_BASE  0x40012400UL

typedef struct {
    volatile uint32_t CFGLR;
    volatile uint32_t CFGHR;
    volatile uint32_t INDR;
    volatile uint32_t OUTDR;
    volatile uint32_t BSHR;
    volatile uint32_t BCR;
    volatile uint32_t LCKR;
} ch32v_gpio_t;

typedef struct {
    volatile uint16_t STATR;
    uint16_t r0;
    volatile uint16_t DATAR;
    uint16_t r1;
    volatile uint16_t BRR;
    uint16_t r2;
    volatile uint16_t CTLR1;
    uint16_t r3;
    volatile uint16_t CTLR2;
    uint16_t r4;
    volatile uint16_t CTLR3;
    uint16_t r5;
    volatile uint16_t GPR;
    uint16_t r6;
    volatile uint16_t CTLR4;
    uint16_t r7;
} ch32v_usart_t;

static volatile uint32_t *ch32v_rcc(void)
{
    return (volatile uint32_t *)CH32V_RCC_BASE;
}

static void ch32v_rcc_apb2_enable(uint32_t mask)
{
    volatile uint32_t *rcc = ch32v_rcc();
    rcc[6] |= mask;
}

static void ch32v_rcc_apb1_enable(uint32_t mask)
{
    volatile uint32_t *rcc = ch32v_rcc();
    rcc[7] |= mask;
}

static ch32v_gpio_t *ch32v_gpio_base(char port, char *out)
{
    ch32v_gpio_t *p = 0;
    switch (port) {
    case 'A': p = (ch32v_gpio_t *)CH32V_GPIOA_BASE; break;
    case 'B': p = (ch32v_gpio_t *)CH32V_GPIOB_BASE; break;
    case 'C': p = (ch32v_gpio_t *)CH32V_GPIOC_BASE; break;
    case 'D': p = (ch32v_gpio_t *)CH32V_GPIOD_BASE; break;
    case 'E': p = (ch32v_gpio_t *)CH32V_GPIOE_BASE; break;
    default: return 0;
    }
    if (out) *out = port;
    return p;
}

static void ch32v_gpio_clock(char port)
{
    switch (port) {
    case 'A': ch32v_rcc_apb2_enable(0x0004u); break;
    case 'B': ch32v_rcc_apb2_enable(0x0008u); break;
    case 'C': ch32v_rcc_apb2_enable(0x0010u); break;
    case 'D': ch32v_rcc_apb2_enable(0x0020u); break;
    case 'E': ch32v_rcc_apb2_enable(0x0040u); break;
    default: break;
    }
}

/* Parse PA0..PE15 (also accepts "A0" / lower case). Returns 0 on failure. */
static int ch32v_pin_parse(const char *name, ch32v_gpio_t **port, int *bit, char *port_ch)
{
    char pc = 0;
    int b = 0;
    const char *p;
    if (!name) return 0;
    while (*name == ' ' || *name == '\t') name++;
    if (*name == 'P' || *name == 'p') name++;
    if (!*name) return 0;
    pc = *name;
    if (pc >= 'a' && pc <= 'z') pc = (char)(pc - 'a' + 'A');
    if (pc < 'A' || pc > 'E') return 0;
    p = name + 1;
    if (*p < '0' || *p > '9') return 0;
    while (*p >= '0' && *p <= '9') {
        b = b * 10 + (int)(*p - '0');
        if (b > 15) return 0;
        p++;
    }
    *port = ch32v_gpio_base(pc, port_ch);
    if (!*port) return 0;
    *bit = b;
    return 1;
}

static int ch32v_pin_is(const char *name, const char *expect)
{
    ch32v_gpio_t *a = 0, *b = 0;
    int ai = -1, bi = -1;
    char ac = 0, bc = 0;
    if (!ch32v_pin_parse(name, &a, &ai, &ac)) return 0;
    if (!ch32v_pin_parse(expect, &b, &bi, &bc)) return 0;
    return (ac == bc && ai == bi);
}

static CH32V_OPT_O2 void ch32v_gpio_config(ch32v_gpio_t *port, int bit, uint8_t mode)
{
    uint32_t shift = (uint32_t)(bit & 7) * 4u;
    if (bit < 8) {
        uint32_t v = port->CFGLR;
        v &= ~(0xFu << shift);
        v |= ((uint32_t)mode << shift);
        port->CFGLR = v;
    } else {
        uint32_t v = port->CFGHR;
        v &= ~(0xFu << shift);
        v |= ((uint32_t)mode << shift);
        port->CFGHR = v;
    }
}

static uint8_t ch32v_gpio_decode_mode(const char *mode, int *pull)
{
    *pull = -1;
    if (!mode) return 0x4u; /* floating input */
    if (strstr(mode, "ANALOG")) return 0x0u;
    if (strstr(mode, "PULLUP")) { *pull = 1; return 0x8u; }
    if (strstr(mode, "PULLDOWN")) { *pull = 0; return 0x8u; }
    if (strstr(mode, "OD")) return 0x5u; /* open-drain output 10 MHz */
    if (strstr(mode, "OUT")) return 0x1u; /* push-pull output 10 MHz */
    return 0x4u;
}

int bsp_hw_gpio_present(const char *pin)
{
    ch32v_gpio_t *port = 0;
    int bit = 0;
    char pc = 0;
    return ch32v_pin_parse(pin, &port, &bit, &pc);
}

void bsp_hw_gpio_init(const char *pin, const char *mode)
{
    ch32v_gpio_t *port = 0;
    int bit = 0, pull = -1;
    char pc = 0;
    uint8_t bits;
    if (!ch32v_pin_parse(pin, &port, &bit, &pc)) return;
    ch32v_gpio_clock(pc);
    bits = ch32v_gpio_decode_mode(mode, &pull);
    if (pull >= 0) {
        if (pull) port->BSHR = (uint32_t)1u << bit;
        else port->BCR = (uint32_t)1u << bit;
    }
    ch32v_gpio_config(port, bit, bits);
}

void bsp_hw_gpio_write(const char *pin, int level)
{
    ch32v_gpio_t *port = 0;
    int bit = 0;
    char pc = 0;
    if (!ch32v_pin_parse(pin, &port, &bit, &pc)) return;
    if (level) port->BSHR = (uint32_t)1u << bit;
    else port->BCR = (uint32_t)1u << bit;
}

int bsp_hw_gpio_read(const char *pin)
{
    ch32v_gpio_t *port = 0;
    int bit = 0;
    char pc = 0;
    if (!ch32v_pin_parse(pin, &port, &bit, &pc)) return 0;
    return (int)((port->INDR >> bit) & 1u);
}

static CH32V_OPT_O2 void ch32v_delay_us(unsigned us)
{
    uint32_t mhz = SystemCoreClock / 1000000UL;
    uint32_t loops;
    if (mhz < 1UL) mhz = 1UL;
    loops = (us * mhz + 3UL) / 4UL;
    if (loops < 1UL) loops = 1UL;
    while (loops--) { __asm__ volatile("nop"); }
}

/* ---------- software I2C (per-bus: I2C1 PB6/PB7, I2C2 PB10/PB11, overridable) ---------- */
typedef struct {
    ch32v_gpio_t *scl_port;
    ch32v_gpio_t *sda_port;
    int scl_bit;
    int sda_bit;
    int ready;
} ch32v_i2c_bus_t;

static ch32v_i2c_bus_t g_ch32v_i2c_buses[2] = {
    {0, 0, -1, -1, 0},
    {0, 0, -1, -1, 0}
};
static ch32v_i2c_bus_t *g_ch32v_i2c_cur = &g_ch32v_i2c_buses[0];

#define g_ch32v_i2c_scl_port (g_ch32v_i2c_cur->scl_port)
#define g_ch32v_i2c_sda_port (g_ch32v_i2c_cur->sda_port)
#define g_ch32v_i2c_scl_bit  (g_ch32v_i2c_cur->scl_bit)
#define g_ch32v_i2c_sda_bit  (g_ch32v_i2c_cur->sda_bit)
#define g_ch32v_i2c_ready    (g_ch32v_i2c_cur->ready)

static int ch32v_i2c_bus_idx(const char *instance)
{
    if (instance && strstr(instance, "2")) return 1;
    return 0;
}

static void ch32v_i2c_release(void)
{
    if (g_ch32v_i2c_sda_port) g_ch32v_i2c_sda_port->BSHR = (uint32_t)1u << g_ch32v_i2c_sda_bit;
    if (g_ch32v_i2c_scl_port) g_ch32v_i2c_scl_port->BSHR = (uint32_t)1u << g_ch32v_i2c_scl_bit;
}

static void ch32v_i2c_pin_config(const char *pin, ch32v_gpio_t **port, int *bit)
{
    ch32v_gpio_t *p = 0;
    int b = 0;
    char pc = 0;
    if (!ch32v_pin_parse(pin, &p, &b, &pc)) return;
    ch32v_gpio_clock(pc);
    p->BSHR = (uint32_t)1u << b;
    ch32v_gpio_config(p, b, 0x5u); /* open-drain 10 MHz */
    *port = p;
    *bit = b;
}

void bsp_hw_i2c_init(const char *instance, int speed, const char *scl, const char *sda)
{
    int idx = ch32v_i2c_bus_idx(instance);
    const char *def_scl = (idx == 1) ? "PB10" : "PB6";
    const char *def_sda = (idx == 1) ? "PB11" : "PB7";
    (void)speed;
    g_ch32v_i2c_cur = &g_ch32v_i2c_buses[idx];
    g_ch32v_i2c_scl_port = 0;
    g_ch32v_i2c_sda_port = 0;
    g_ch32v_i2c_scl_bit = -1;
    g_ch32v_i2c_sda_bit = -1;
    ch32v_i2c_pin_config((scl && scl[0]) ? scl : def_scl, &g_ch32v_i2c_scl_port, &g_ch32v_i2c_scl_bit);
    ch32v_i2c_pin_config((sda && sda[0]) ? sda : def_sda, &g_ch32v_i2c_sda_port, &g_ch32v_i2c_sda_bit);
    g_ch32v_i2c_ready = (g_ch32v_i2c_scl_port && g_ch32v_i2c_sda_port);
    ch32v_i2c_release();
}

static void ch32v_i2c_scl(int high)
{
    if (!g_ch32v_i2c_scl_port) return;
    if (high) g_ch32v_i2c_scl_port->BSHR = (uint32_t)1u << g_ch32v_i2c_scl_bit;
    else g_ch32v_i2c_scl_port->BCR = (uint32_t)1u << g_ch32v_i2c_scl_bit;
}

static void ch32v_i2c_sda(int high)
{
    if (!g_ch32v_i2c_sda_port) return;
    if (high) g_ch32v_i2c_sda_port->BSHR = (uint32_t)1u << g_ch32v_i2c_sda_bit;
    else g_ch32v_i2c_sda_port->BCR = (uint32_t)1u << g_ch32v_i2c_sda_bit;
}

static int ch32v_i2c_sda_read(void)
{
    if (!g_ch32v_i2c_sda_port) return 0;
    return (int)((g_ch32v_i2c_sda_port->INDR >> g_ch32v_i2c_sda_bit) & 1u);
}

static void ch32v_i2c_delay(void) { ch32v_delay_us(1); }

static void ch32v_i2c_start(void)
{
    ch32v_i2c_sda(1);
    ch32v_i2c_scl(1);
    ch32v_i2c_delay();
    ch32v_i2c_sda(0);
    ch32v_i2c_delay();
    ch32v_i2c_scl(0);
    ch32v_i2c_delay();
}

static void ch32v_i2c_stop(void)
{
    ch32v_i2c_sda(0);
    ch32v_i2c_delay();
    ch32v_i2c_scl(1);
    ch32v_i2c_delay();
    ch32v_i2c_sda(1);
    ch32v_i2c_delay();
}

static int ch32v_i2c_write_byte(uint8_t b)
{
    int i, ack;
    for (i = 0; i < 8; ++i) {
        ch32v_i2c_sda((b & 0x80u) ? 1 : 0);
        ch32v_i2c_delay();
        ch32v_i2c_scl(1);
        ch32v_i2c_delay();
        ch32v_i2c_scl(0);
        b = (uint8_t)(b << 1);
    }
    ch32v_i2c_sda(1);
    ch32v_i2c_delay();
    ch32v_i2c_scl(1);
    ch32v_i2c_delay();
    ack = (ch32v_i2c_sda_read() == 0);
    ch32v_i2c_scl(0);
    ch32v_i2c_delay();
    return ack;
}

static uint8_t ch32v_i2c_read_byte(int send_ack)
{
    uint8_t v = 0;
    int i;
    ch32v_i2c_sda(1);
    for (i = 0; i < 8; ++i) {
        ch32v_i2c_delay();
        ch32v_i2c_scl(1);
        ch32v_i2c_delay();
        v = (uint8_t)((v << 1) | (uint8_t)ch32v_i2c_sda_read());
        ch32v_i2c_scl(0);
    }
    ch32v_i2c_sda(send_ack ? 0 : 1);
    ch32v_i2c_delay();
    ch32v_i2c_scl(1);
    ch32v_i2c_delay();
    ch32v_i2c_scl(0);
    ch32v_i2c_sda(1);
    ch32v_i2c_delay();
    return v;
}

static uint8_t ch32v_i2c_addr_wr(int addr)
{
    if (addr > 0x7F) return (uint8_t)(addr & 0xFE);
    return (uint8_t)((addr << 1) & 0xFE);
}

static void ch32v_i2c_ensure(const char *instance)
{
    int idx = ch32v_i2c_bus_idx(instance);
    g_ch32v_i2c_cur = &g_ch32v_i2c_buses[idx];
    if (!g_ch32v_i2c_ready) {
        bsp_hw_i2c_init(idx == 1 ? "I2C2" : "I2C1", 400000,
                        idx == 1 ? "PB10" : "PB6", idx == 1 ? "PB11" : "PB7");
    }
}

void bsp_hw_i2c_write_reg(const char *instance, int addr, int reg, int value)
{
    ch32v_i2c_ensure(instance);
    if (!g_ch32v_i2c_ready) return;
    ch32v_i2c_start();
    ch32v_i2c_write_byte(ch32v_i2c_addr_wr(addr));
    ch32v_i2c_write_byte((uint8_t)reg);
    ch32v_i2c_write_byte((uint8_t)value);
    ch32v_i2c_stop();
}

int bsp_hw_i2c_read_reg(const char *instance, int addr, int reg)
{
    uint8_t v;
    ch32v_i2c_ensure(instance);
    if (!g_ch32v_i2c_ready) return 0;
    ch32v_i2c_start();
    ch32v_i2c_write_byte(ch32v_i2c_addr_wr(addr));
    ch32v_i2c_write_byte((uint8_t)reg);
    ch32v_i2c_start();
    ch32v_i2c_write_byte((uint8_t)(ch32v_i2c_addr_wr(addr) | 1u));
    v = ch32v_i2c_read_byte(0);
    ch32v_i2c_stop();
    return (int)v;
}

void bsp_hw_i2c_write_bytes(const char *instance, int addr, int control, const uint8_t *data, int len)
{
    int i;
    if (!data || len <= 0) return;
    ch32v_i2c_ensure(instance);
    if (!g_ch32v_i2c_ready) return;
    ch32v_i2c_start();
    ch32v_i2c_write_byte(ch32v_i2c_addr_wr(addr));
    ch32v_i2c_write_byte((uint8_t)control);
    for (i = 0; i < len; ++i) ch32v_i2c_write_byte(data[i]);
    ch32v_i2c_stop();
}

void bsp_hw_i2c_write_raw(const char *instance, int addr, const uint8_t *data, int len)
{
    int i;
    if (!data || len <= 0) return;
    ch32v_i2c_ensure(instance);
    if (!g_ch32v_i2c_ready) return;
    ch32v_i2c_start();
    ch32v_i2c_write_byte(ch32v_i2c_addr_wr(addr));
    for (i = 0; i < len; ++i) ch32v_i2c_write_byte(data[i]);
    ch32v_i2c_stop();
}

int bsp_hw_i2c_read_bytes(const char *instance, int addr, uint8_t *buf, int len)
{
    int i;
    if (!buf || len <= 0) return 0;
    ch32v_i2c_ensure(instance);
    if (!g_ch32v_i2c_ready) return 0;
    ch32v_i2c_start();
    if (!ch32v_i2c_write_byte((uint8_t)(ch32v_i2c_addr_wr(addr) | 1u))) {
        ch32v_i2c_stop();
        return 0;
    }
    for (i = 0; i < len; ++i) {
        buf[i] = ch32v_i2c_read_byte(i + 1 < len ? 1 : 0);
    }
    ch32v_i2c_stop();
    return len;
}

int bsp_hw_i2c_read_reg_bytes(const char *instance, int addr, int reg, uint8_t *buf, int len)
{
    int i;
    if (!buf || len <= 0) return 0;
    ch32v_i2c_ensure(instance);
    if (!g_ch32v_i2c_ready) return 0;
    ch32v_i2c_start();
    if (!ch32v_i2c_write_byte(ch32v_i2c_addr_wr(addr)) ||
        !ch32v_i2c_write_byte((uint8_t)reg)) {
        ch32v_i2c_stop();
        return 0;
    }
    ch32v_i2c_start();
    if (!ch32v_i2c_write_byte((uint8_t)(ch32v_i2c_addr_wr(addr) | 1u))) {
        ch32v_i2c_stop();
        return 0;
    }
    for (i = 0; i < len; ++i) {
        buf[i] = ch32v_i2c_read_byte(i + 1 < len ? 1 : 0);
    }
    ch32v_i2c_stop();
    return len;
}

/* ---------- USART (PA9/PA10 -> USART1, PA2/PA3 -> USART2, PB10/PB11 -> USART3) ---------- */
typedef struct {
    char name[14];
    ch32v_usart_t *reg;
} ch32v_uart_slot_t;
static ch32v_uart_slot_t g_ch32v_uarts[8];
static int g_ch32v_uart_count = 0;

static void ch32v_uart_store(const char *name, ch32v_usart_t *reg)
{
    int i;
    if (!name || !name[0] || !reg) return;
    for (i = 0; i < g_ch32v_uart_count; ++i) {
        if (strcmp(g_ch32v_uarts[i].name, name) == 0) {
            g_ch32v_uarts[i].reg = reg;
            return;
        }
    }
    if (g_ch32v_uart_count >= 8) return;
    strncpy(g_ch32v_uarts[g_ch32v_uart_count].name, name, sizeof(g_ch32v_uarts[0].name) - 1);
    g_ch32v_uarts[g_ch32v_uart_count].name[sizeof(g_ch32v_uarts[0].name) - 1] = '\0';
    g_ch32v_uarts[g_ch32v_uart_count].reg = reg;
    g_ch32v_uart_count++;
}

static ch32v_usart_t *ch32v_uart_lookup(const char *name)
{
    int i;
    if (!name || !name[0]) name = "debug";
    for (i = 0; i < g_ch32v_uart_count; ++i) {
        if (strcmp(g_ch32v_uarts[i].name, name) == 0) return g_ch32v_uarts[i].reg;
    }
    return 0;
}

void bsp_hw_uart_init(const char *instance, int baud, const char *tx, const char *rx)
{
    ch32v_usart_t *reg;
    ch32v_gpio_t *tx_port = 0, *rx_port = 0;
    int tx_bit = 0, rx_bit = 0;
    char tx_pc = 0, rx_pc = 0;
    const char *use_tx = "PA9";
    const char *use_rx = "PA10";
    uint32_t brr;
    uint32_t clk = SystemCoreClock ? SystemCoreClock : 8000000UL;
    if (baud <= 0) baud = 115200;
    if (ch32v_pin_is(tx, "PA2") || ch32v_pin_is(rx, "PA3")) {
        reg = (ch32v_usart_t *)CH32V_USART2_BASE;
        use_tx = "PA2"; use_rx = "PA3";
        ch32v_rcc_apb1_enable(0x00020000u);
    } else if (ch32v_pin_is(tx, "PB10") || ch32v_pin_is(rx, "PB11")) {
        reg = (ch32v_usart_t *)CH32V_USART3_BASE;
        use_tx = "PB10"; use_rx = "PB11";
        ch32v_rcc_apb1_enable(0x00040000u);
    } else if (ch32v_pin_is(tx, "PA9") || ch32v_pin_is(rx, "PA10")) {
        reg = (ch32v_usart_t *)CH32V_USART1_BASE;
        use_tx = "PA9"; use_rx = "PA10";
        ch32v_rcc_apb2_enable(0x00004000u);
    } else if (instance && strstr(instance, "3")) {
        reg = (ch32v_usart_t *)CH32V_USART3_BASE;
        use_tx = "PB10"; use_rx = "PB11";
        ch32v_rcc_apb1_enable(0x00040000u);
    } else if (instance && strstr(instance, "2")) {
        reg = (ch32v_usart_t *)CH32V_USART2_BASE;
        use_tx = "PA2"; use_rx = "PA3";
        ch32v_rcc_apb1_enable(0x00020000u);
    } else {
        reg = (ch32v_usart_t *)CH32V_USART1_BASE;
        use_tx = "PA9"; use_rx = "PA10";
        ch32v_rcc_apb2_enable(0x00004000u);
    }
    if (ch32v_pin_parse(use_tx, &tx_port, &tx_bit, &tx_pc)) {
        ch32v_gpio_clock(tx_pc);
        ch32v_gpio_config(tx_port, tx_bit, 0xBu); /* AF push-pull 50 MHz */
    }
    if (ch32v_pin_parse(use_rx, &rx_port, &rx_bit, &rx_pc)) {
        ch32v_gpio_clock(rx_pc);
        rx_port->BSHR = (uint32_t)1u << rx_bit;
        ch32v_gpio_config(rx_port, rx_bit, 0x8u); /* input pull-up */
    }
    reg->CTLR1 = 0;
    reg->CTLR2 = 0;
    reg->CTLR3 = 0;
    brr = (clk + (uint32_t)baud / 2u) / (uint32_t)baud;
    if (brr < 1u) brr = 1u;
    reg->BRR = (uint16_t)brr;
    reg->CTLR1 = (uint16_t)(0x2000u | 0x0008u | 0x0004u); /* UE | TE | RE */
    ch32v_uart_store(instance && instance[0] ? instance : "debug", reg);
    if (instance && instance[0]) ch32v_uart_store("debug", reg);
}

static ch32v_usart_t *ch32v_uart_resolve(const char *instance)
{
    ch32v_usart_t *reg = ch32v_uart_lookup(instance);
    if (reg) return reg;
    bsp_hw_uart_init(instance, 115200, 0, 0);
    return ch32v_uart_lookup(instance);
}

void bsp_hw_uart_write(const char *instance, const uint8_t *data, int len)
{
    ch32v_usart_t *reg;
    int i;
    if (!data || len <= 0) return;
    reg = ch32v_uart_resolve(instance);
    if (!reg) return;
    for (i = 0; i < len; ++i) {
        uint32_t timeout = 200000u;
        while (((reg->STATR & 0x80u) == 0) && (--timeout != 0)) { }
        reg->DATAR = (uint16_t)data[i];
    }
}

int bsp_hw_uart_read(const char *instance, uint8_t *buf, int max_len)
{
    ch32v_usart_t *reg;
    int n = 0;
    if (!buf || max_len <= 0) return 0;
    reg = ch32v_uart_resolve(instance);
    if (!reg) return 0;
    while (n < max_len) {
        if ((reg->STATR & 0x20u) == 0) break;
        buf[n++] = (uint8_t)(reg->DATAR & 0xFFu);
    }
    return n;
}

/* ---------- ADC1 ---------- */
static int g_ch32v_adc_ready = 0;

static void ch32v_adc_apply_pin(int channel)
{
    ch32v_gpio_t *port = 0;
    char pc = 0;
    int bit = 0;
    if (channel >= 0 && channel <= 7) { pc = 'A'; bit = channel; }
    else if (channel == 8) { pc = 'B'; bit = 0; }
    else if (channel == 9) { pc = 'B'; bit = 1; }
    else if (channel >= 10 && channel <= 15) { pc = 'C'; bit = channel - 10; }
    else return;
    port = ch32v_gpio_base(pc, &pc);
    if (!port) return;
    ch32v_gpio_clock(pc);
    ch32v_gpio_config(port, bit, 0x0u); /* analog input */
}

static void ch32v_adc_init_once(void)
{
    volatile uint32_t *adc = (volatile uint32_t *)CH32V_ADC1_BASE;
    uint32_t t;
    if (g_ch32v_adc_ready) return;
    ch32v_rcc_apb2_enable(0x00000200u); /* ADC1 clock */
    ch32v_rcc_apb2_enable(0x00000001u); /* AFIO */
    ch32v_delay_us(10);
    adc[1] = 0; /* CTLR1 */
    adc[2] = 0; /* CTLR2 */
    adc[0] = 0;
    adc[2] = 1u; /* ADON */
    ch32v_delay_us(10);
    adc[2] |= 8u; /* RSTCAL */
    t = 100000u;
    while ((adc[2] & 8u) && --t) { }
    adc[2] |= 4u; /* CAL */
    t = 100000u;
    while ((adc[2] & 4u) && --t) { }
    adc[2] = 0x001E0001u; /* ADON | EXTTRIG | EXTSEL=111 (SWSTART) */
    adc[11] = 0; /* RSQR1: one regular conversion */
    g_ch32v_adc_ready = 1;
}

static int ch32v_adc_read_once(volatile uint32_t *adc)
{
    uint32_t timeout = 200000u;
    while (((adc[0] & 0x02u) == 0) && (--timeout != 0)) { }
    if (timeout == 0) return -1;
    return (int)(adc[19] & 0x0FFFu);
}

static int ch32v_adc_read_channel(int channel)
{
    volatile uint32_t *adc = (volatile uint32_t *)CH32V_ADC1_BASE;
    volatile uint32_t *samptr;
    uint32_t shift;
    int value;
    if (channel < 0 || channel > 15) return 0;
    ch32v_adc_init_once();
    ch32v_adc_apply_pin(channel);
    /* CH32V30x ADC: SAMPTR1 (offset 0x0C) covers channels 10..17;
     * SAMPTR2 (offset 0x10) covers channels 0..9. */
    if (channel <= 9) {
        samptr = &adc[4];
        shift = (uint32_t)channel * 3u;
    } else {
        samptr = &adc[3];
        shift = (uint32_t)(channel - 10) * 3u;
    }
    *samptr &= ~(7u << shift);
    *samptr |= (7u << shift); /* 239.5 cycles sample time */
    adc[13] = (adc[13] & ~0x1Fu) | (uint32_t)(channel & 0x1F);
    adc[0] = ~0x02u; /* clear stale EOC after switching channel */
    /* First conversion after a mux switch is discarded. */
    adc[2] &= ~0x00400000u;
    adc[2] |= 0x00400000u; /* SWSTART */
    value = ch32v_adc_read_once(adc);
    if (value < 0) return 0;
    adc[0] = ~0x02u;
    adc[2] &= ~0x00400000u;
    adc[2] |= 0x00400000u; /* SWSTART */
    value = ch32v_adc_read_once(adc);
    return value < 0 ? 0 : value;
}

static int ch32v_adc_pin_channel(const char *pin)
{
    ch32v_gpio_t *port = 0;
    int bit = 0;
    char pc = 0;
    if (!ch32v_pin_parse(pin, &port, &bit, &pc)) return -1;
    (void)port;
    if (pc == 'A' && bit >= 0 && bit <= 7) return bit;
    if (pc == 'B' && bit == 0) return 8;
    if (pc == 'B' && bit == 1) return 9;
    if (pc == 'C' && bit >= 0 && bit <= 5) return 10 + bit;
    return -1;
}

int bsp_hw_adc_read(const char *instance, int channel)
{
    (void)instance;
    return ch32v_adc_read_channel(channel);
}

void bsp_hw_pwm_output(const char *timer, const char *channel, int hz, int duty)
{
    (void)timer; (void)channel; (void)hz; (void)duty;
}

uint8_t bsp_hw_spi_transfer(const char *instance, uint8_t value)
{
    (void)instance; (void)value;
    return 0;
}

/* ---------- DS18B20 1-Wire on GPIO ---------- */
typedef struct {
    ch32v_gpio_t *port;
    uint32_t mask;
    int bit;
} ch32v_ow_t;

static int ch32v_ow_begin(const char *pin, ch32v_ow_t *ow)
{
    ch32v_gpio_t *port = 0;
    int bit = 0;
    char pc = 0;
    if (!pin || !pin[0] || !ow) return 0;
    if (!ch32v_pin_parse(pin, &port, &bit, &pc)) return 0;
    ch32v_gpio_clock(pc);
    ow->port = port;
    ow->mask = (uint32_t)1u << bit;
    ow->bit = bit;
    return 1;
}

static CH32V_OPT_O2 void ch32v_ow_low(ch32v_ow_t *ow)
{
    ow->port->BCR = ow->mask;
    ch32v_gpio_config(ow->port, ow->bit, 0x3u); /* push-pull output 50 MHz */
}

static CH32V_OPT_O2 void ch32v_ow_high(ch32v_ow_t *ow)
{
    ow->port->BSHR = ow->mask;
    ch32v_gpio_config(ow->port, ow->bit, 0x3u); /* push-pull strong high */
}

static CH32V_OPT_O2 void ch32v_ow_release(ch32v_ow_t *ow)
{
    ow->port->BSHR = ow->mask; /* ODR=1 selects internal pull-up */
    ch32v_gpio_config(ow->port, ow->bit, 0x8u); /* input with pull-up */
}

static CH32V_OPT_O2 int ch32v_ow_read(ch32v_ow_t *ow)
{
    return (ow->port->INDR & ow->mask) ? 1 : 0;
}

static CH32V_OPT_O2 int ch32v_ds18b20_reset(ch32v_ow_t *ow)
{
    int presence = 0;
    int wait;
    /* Stable reset for bare probes and modules with external 4.7k pull-up:
     * drive push-pull low 750 us, strong high 15 us, then release to pull-up
     * input and wait for the presence pulse low -> high release. */
    ch32v_ow_low(ow);
    ch32v_delay_us(750);
    ch32v_ow_high(ow);
    ch32v_delay_us(15);
    ch32v_ow_release(ow);
    for (wait = 0; wait < 120; ++wait) {
        if (ch32v_ow_read(ow) == 0) {
            presence = 1;
            break;
        }
        ch32v_delay_us(1);
    }
    if (presence) {
        for (wait = 0; wait < 240; ++wait) {
            if (ch32v_ow_read(ow) != 0) break;
            ch32v_delay_us(1);
        }
    }
    ch32v_delay_us(410);
    return presence;
}

static CH32V_OPT_O2 void ch32v_ds18b20_write_byte(ch32v_ow_t *ow, uint8_t value)
{
    int i;
    for (i = 0; i < 8; ++i) {
        int bit = value & 1;
        /* Keep push-pull drive for the whole write slot; strong high avoids
         * slow RC rise on probes without an external pull-up resistor. */
        ch32v_ow_low(ow);
        if (bit) {
            ch32v_delay_us(3);
            ch32v_ow_high(ow);
            ch32v_delay_us(60);
        } else {
            ch32v_delay_us(60);
            ch32v_ow_high(ow);
            ch32v_delay_us(3);
        }
        value >>= 1;
    }
}

static CH32V_OPT_O2 int ch32v_ds18b20_read_bit(ch32v_ow_t *ow)
{
    int bit;
    ch32v_ow_low(ow);
    ch32v_delay_us(2);
    ch32v_ow_high(ow);      /* brief strong-high charge before release */
    ch32v_ow_release(ow);   /* pull-up input for probe to hold low */
    ch32v_delay_us(12);
    bit = ch32v_ow_read(ow);
    ch32v_delay_us(50);
    return bit;
}

static CH32V_OPT_O2 uint8_t ch32v_ds18b20_read_byte(ch32v_ow_t *ow)
{
    uint8_t v = 0;
    int i;
    for (i = 0; i < 8; ++i) {
        v = (uint8_t)((v >> 1) | (ch32v_ds18b20_read_bit(ow) << 7));
    }
    return v;
}

static int ch32v_ds18b20_read_x10(const char *pin)
{
    uint8_t lsb, msb;
    int16_t raw;
    ch32v_ow_t ow;
    if (!pin || !pin[0]) return 0;
    if (!ch32v_ow_begin(pin, &ow)) return 0;
    if (!ch32v_ds18b20_reset(&ow)) return 0;
    ch32v_ds18b20_write_byte(&ow, 0xCC);
    ch32v_ds18b20_write_byte(&ow, 0x44);
    bsp_delay_ms(750);
    if (!ch32v_ds18b20_reset(&ow)) return 0;
    ch32v_ds18b20_write_byte(&ow, 0xCC);
    ch32v_ds18b20_write_byte(&ow, 0xBE);
    lsb = ch32v_ds18b20_read_byte(&ow);
    msb = ch32v_ds18b20_read_byte(&ow);
    raw = (int16_t)(((uint16_t)msb << 8) | lsb);
    return ((int)raw * 10) / 16;
}

int bsp_hw_component_read_model(int driver_id, const char *model, const char *pin, const char *channel, int *out)
{
    const char *ch = channel ? channel : "";
    int analog = 0;
    if (driver_id == BSP_COMP_ID_DS18B20 || (model && strstr(model, "DS18B20"))) {
        int x10 = ch32v_ds18b20_read_x10(pin);
        if (out) {
            if (strstr(ch, "x10") || strstr(ch, "0.1") || strstr(ch, "tenth") || strstr(ch, "raw")) *out = x10;
            else *out = x10 >= 0 ? (x10 + 5) / 10 : (x10 - 5) / 10;
        }
        return 1;
    }
    switch (driver_id) {
    case BSP_COMP_ID_MQ_GAS:
    case BSP_COMP_ID_DUST_ADC:
    case BSP_COMP_ID_LIGHT_ADC:
    case BSP_COMP_ID_SOIL:
    case BSP_COMP_ID_ENV_ADC:
    case BSP_COMP_ID_POWER_ADC:
    case BSP_COMP_ID_NTC:
    case BSP_COMP_ID_PH:
    case BSP_COMP_ID_TDS:
    case BSP_COMP_ID_TURBIDITY:
    case BSP_COMP_ID_LIQUID_LEVEL:
    case BSP_COMP_ID_WATER_FLOW:
    case BSP_COMP_ID_RAIN:
    case BSP_COMP_ID_FLAME:
    case BSP_COMP_ID_SOUND:
    case BSP_COMP_ID_VIBRATION:
    case BSP_COMP_ID_COLOR:
    case BSP_COMP_ID_DISSOLVED_OXYGEN:
    case BSP_COMP_ID_ORP:
    case BSP_COMP_ID_GAS_ELECTROCHEM:
    case BSP_COMP_ID_BOARD_ADC_DAC:
        analog = 1;
        break;
    default:
        break;
    }
    if (!analog && model && (strstr(model, "TS-300B") || strstr(model, "PH-4502C") ||
        strstr(model, "TDS") || strstr(model, "GL5528") || strstr(model, "MQ-") ||
        strstr(model, "NTC") || strstr(model, "Turbidity"))) {
        analog = 1;
    }
    if (analog && pin && pin[0]) {
        int chn = ch32v_adc_pin_channel(pin);
        if (chn >= 0) {
            if (out) *out = ch32v_adc_read_channel(chn);
            return 1;
        }
    }
    return 0;
}
`
