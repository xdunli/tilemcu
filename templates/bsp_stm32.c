/*
 * bsp_stm32.c - STM32 HAL board support package.
 */
#if defined(BSP_FAMILY_F1)
#include "stm32f1xx_hal.h"
#elif defined(BSP_FAMILY_F4)
#include "stm32f4xx_hal.h"
#else
#error "BSP_FAMILY_F1 or BSP_FAMILY_F4 must be defined"
#endif

#include "bsp_hal.h"
#include "bsp_model_ids.h"
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

/* Interrupt handlers and HAL callbacks below are the real strong
 * implementations. The startup vector table and ST HAL callbacks are weak
 * defaults; declaring these weak as well made the linker keep the empty
 * startup handlers (and produced L6439W multiply-defined warnings). */
#define BSP_WEAK

static void bsp_pin_copy(char *dst, size_t cap, const char *src);

static void bsp_sb_add(char *dst, size_t cap, size_t *pos, const char *s)
{
    if (!dst || !pos || !s || cap == 0) return;
    while (*s && *pos + 1 < cap) {
        dst[(*pos)++] = *s++;
    }
    dst[*pos] = '\0';
}

static void bsp_sb_addc(char *dst, size_t cap, size_t *pos, char c)
{
    if (!dst || !pos || cap == 0) return;
    if (*pos + 1 < cap) {
        dst[(*pos)++] = c;
        dst[*pos] = '\0';
    }
}

static void bsp_sb_add_quoted(char *dst, size_t cap, size_t *pos, const char *s)
{
    if (!dst || !pos || !s || cap == 0) return;
    bsp_sb_addc(dst, cap, pos, '"');
    while (*s && *pos + 2 < cap) {
        if (*s == '"' || *s == '\\') dst[(*pos)++] = '\\';
        dst[(*pos)++] = *s++;
    }
    bsp_sb_addc(dst, cap, pos, '"');
}

static void bsp_sb_addint(char *dst, size_t cap, size_t *pos, int v)
{
    char tmp[12];
    int n = 0;
    unsigned u;
    if (!dst || !pos) return;
    if (v < 0) {
        bsp_sb_addc(dst, cap, pos, '-');
        u = (unsigned)(-(v + 1)) + 1u;
    } else {
        u = (unsigned)v;
    }
    if (u == 0) {
        bsp_sb_addc(dst, cap, pos, '0');
        return;
    }
    while (u > 0 && n < (int)sizeof(tmp)) {
        tmp[n++] = (char)('0' + (u % 10u));
        u /= 10u;
    }
    while (n > 0) bsp_sb_addc(dst, cap, pos, tmp[--n]);
}

#if defined(BSP_FAMILY_F1)
#ifndef GPIO_AF4_I2C1
#define GPIO_AF4_I2C1 4U
#define GPIO_AF5_SPI1 5U
#define GPIO_AF7_USART1 7U
#define GPIO_AF2_TIM3 2U
#define GPIO_AF1_TIM1 1U
#define GPIO_AF1_TIM2 2U
#endif
#endif

void SystemClock_Config(void);

/* ------------------------------------------------------------------------- */
/* Pin helpers                                                               */
/* ------------------------------------------------------------------------- */
typedef struct {
    GPIO_TypeDef *port;
    uint16_t pin;
    int index;
} bsp_pin_ref_t;

static int bsp_parse_pin(const char *name, bsp_pin_ref_t *out)
{
    char port;
    int pin = 0;
    const char *p;
    if (!name || !out || name[0] != 'P' || !name[1]) return 0;
    port = name[1];
    if (port >= 'a' && port <= 'z') port = (char)(port - 'a' + 'A');
    p = name + 2;
    if (*p < '0' || *p > '9') return 0;
    while (*p >= '0' && *p <= '9') {
        pin = pin * 10 + (*p - '0');
        p++;
    }
    if (pin < 0 || pin > 15) return 0;
    out->pin = (uint16_t)(1u << pin);
    out->index = 0;
    switch (port) {
    case 'A': out->port = GPIOA; out->index = 0; break;
    case 'B': out->port = GPIOB; out->index = 1; break;
    case 'C': out->port = GPIOC; out->index = 2; break;
#ifdef GPIOD
    case 'D': out->port = GPIOD; out->index = 3; break;
#endif
#ifdef GPIOE
    case 'E': out->port = GPIOE; out->index = 4; break;
#endif
#ifdef GPIOF
    case 'F': out->port = GPIOF; out->index = 5; break;
#endif
#ifdef GPIOG
    case 'G': out->port = GPIOG; out->index = 6; break;
#endif
    default: return 0;
    }
    return 1;
}

static int bsp_pin_number(uint16_t pin)
{
    int i;
    for (i = 0; i < 16; ++i) {
        if (pin == (uint16_t)(1u << i)) return i;
    }
    return 0;
}

static void bsp_gpio_clock_enable(int port_index)
{
    switch (port_index) {
    case 0: __HAL_RCC_GPIOA_CLK_ENABLE(); break;
    case 1: __HAL_RCC_GPIOB_CLK_ENABLE(); break;
    case 2: __HAL_RCC_GPIOC_CLK_ENABLE(); break;
#ifdef GPIOD
    case 3: __HAL_RCC_GPIOD_CLK_ENABLE(); break;
#endif
#ifdef GPIOE
    case 4: __HAL_RCC_GPIOE_CLK_ENABLE(); break;
#endif
#ifdef GPIOF
    case 5: __HAL_RCC_GPIOF_CLK_ENABLE(); break;
#endif
#ifdef GPIOG
    case 6: __HAL_RCC_GPIOG_CLK_ENABLE(); break;
#endif
    default: break;
    }
}

static void bsp_gpio_config_af(const char *pin_name, uint32_t mode, uint8_t af)
{
    bsp_pin_ref_t p;
    GPIO_InitTypeDef init;
    if (!bsp_parse_pin(pin_name, &p)) return;
    bsp_gpio_clock_enable(p.index);
    memset(&init, 0, sizeof(init));
    init.Pin = p.pin;
    init.Mode = mode;
    init.Pull = GPIO_NOPULL;
    init.Speed = GPIO_SPEED_FREQ_HIGH;
#if defined(BSP_FAMILY_F4)
    init.Alternate = af;
#else
    (void)af;
#endif
    HAL_GPIO_Init(p.port, &init);
}

/* ------------------------------------------------------------------------- */
/* System / time                                                             */
/* ------------------------------------------------------------------------- */
void bsp_trace(const char *msg)
{
    (void)msg;
}

BSP_WEAK void HAL_MspInit(void)
{
#if defined(BSP_FAMILY_F1)
    __HAL_RCC_AFIO_CLK_ENABLE();
#else
    __HAL_RCC_SYSCFG_CLK_ENABLE();
#endif
    __HAL_RCC_PWR_CLK_ENABLE();
    HAL_NVIC_SetPriorityGrouping(NVIC_PRIORITYGROUP_4);
}

BSP_WEAK void SysTick_Handler(void)
{
    HAL_IncTick();
}

void bsp_platform_init(void)
{
    __HAL_RCC_GPIOA_CLK_ENABLE();
    __HAL_RCC_GPIOB_CLK_ENABLE();
    __HAL_RCC_GPIOC_CLK_ENABLE();
#ifdef GPIOD
    __HAL_RCC_GPIOD_CLK_ENABLE();
#endif
#ifdef GPIOE
    __HAL_RCC_GPIOE_CLK_ENABLE();
#endif
#ifdef GPIOF
    __HAL_RCC_GPIOF_CLK_ENABLE();
#endif
#ifdef GPIOG
    __HAL_RCC_GPIOG_CLK_ENABLE();
#endif
#if defined(BSP_FAMILY_F1)
    __HAL_RCC_AFIO_CLK_ENABLE();
#else
    __HAL_RCC_SYSCFG_CLK_ENABLE();
#endif
    __enable_irq();
}

void bsp_delay_ms(unsigned ms)
{
    HAL_Delay(ms);
}

unsigned bsp_millis(void)
{
    return HAL_GetTick();
}

/* ------------------------------------------------------------------------- */
/* GPIO / EXTI                                                               */
/* ------------------------------------------------------------------------- */
void bsp_gpio_init(const char *pin, const char *mode)
{
    bsp_pin_ref_t p;
    GPIO_InitTypeDef init;
    if (!bsp_parse_pin(pin, &p)) return;
    bsp_gpio_clock_enable(p.index);
    memset(&init, 0, sizeof(init));
    init.Pin = p.pin;
    init.Pull = GPIO_NOPULL;
    init.Speed = GPIO_SPEED_FREQ_HIGH;
    if (mode && strcmp(mode, BSP_GPIO_OUT_PP) == 0) {
        init.Mode = GPIO_MODE_OUTPUT_PP;
    } else if (mode && strcmp(mode, BSP_GPIO_OUT_OD) == 0) {
        init.Mode = GPIO_MODE_OUTPUT_OD;
    } else if (mode && strcmp(mode, BSP_GPIO_IN_PULLUP) == 0) {
        init.Mode = GPIO_MODE_INPUT;
        init.Pull = GPIO_PULLUP;
    } else if (mode && strcmp(mode, BSP_GPIO_IN_PULLDOWN) == 0) {
        init.Mode = GPIO_MODE_INPUT;
        init.Pull = GPIO_PULLDOWN;
    } else if (mode && strcmp(mode, BSP_GPIO_ANALOG) == 0) {
        init.Mode = GPIO_MODE_ANALOG;
    } else {
        init.Mode = GPIO_MODE_INPUT;
    }
    HAL_GPIO_Init(p.port, &init);
}

void bsp_gpio_write(const char *pin, int level)
{
    bsp_pin_ref_t p;
    if (!bsp_parse_pin(pin, &p)) return;
    HAL_GPIO_WritePin(p.port, p.pin, level ? GPIO_PIN_SET : GPIO_PIN_RESET);
}

void bsp_gpio_toggle(const char *pin)
{
    bsp_pin_ref_t p;
    if (!bsp_parse_pin(pin, &p)) return;
    HAL_GPIO_TogglePin(p.port, p.pin);
}

int bsp_gpio_read(const char *pin)
{
    bsp_pin_ref_t p;
    if (!bsp_parse_pin(pin, &p)) return 0;
    return HAL_GPIO_ReadPin(p.port, p.pin) == GPIO_PIN_SET ? 1 : 0;
}

static void (*g_exti_cb[16])(void);

void bsp_exti_attach(const char *pin, const char *edge, void (*handler)(void))
{
    bsp_pin_ref_t p;
    GPIO_InitTypeDef init;
    IRQn_Type irqn;
    int line;
    if (!bsp_parse_pin(pin, &p)) return;
    line = bsp_pin_number(p.pin);
    g_exti_cb[line] = handler;
    bsp_gpio_clock_enable(p.index);
    memset(&init, 0, sizeof(init));
    init.Pin = p.pin;
    init.Pull = GPIO_PULLUP;
    init.Speed = GPIO_SPEED_FREQ_HIGH;
    if (edge && strcmp(edge, BSP_EDGE_FALLING) == 0) {
        init.Mode = GPIO_MODE_IT_FALLING;
    } else if (edge && strcmp(edge, BSP_EDGE_BOTH) == 0) {
        init.Mode = GPIO_MODE_IT_RISING_FALLING;
    } else {
        init.Mode = GPIO_MODE_IT_RISING;
    }
    HAL_GPIO_Init(p.port, &init);
    if (line <= 4) irqn = (IRQn_Type)(EXTI0_IRQn + line);
    else if (line <= 9) irqn = EXTI9_5_IRQn;
    else irqn = EXTI15_10_IRQn;
    HAL_NVIC_SetPriority(irqn, 2, 0);
    HAL_NVIC_EnableIRQ(irqn);
}

BSP_WEAK void HAL_GPIO_EXTI_Callback(uint16_t GPIO_Pin)
{
    int i;
    for (i = 0; i < 16; ++i) {
        if ((GPIO_Pin & (uint16_t)(1u << i)) && g_exti_cb[i]) {
            g_exti_cb[i]();
        }
    }
}

BSP_WEAK void EXTI0_IRQHandler(void) { HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_0); }
BSP_WEAK void EXTI1_IRQHandler(void) { HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_1); }
BSP_WEAK void EXTI2_IRQHandler(void) { HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_2); }
BSP_WEAK void EXTI3_IRQHandler(void) { HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_3); }
BSP_WEAK void EXTI4_IRQHandler(void) { HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_4); }
BSP_WEAK void EXTI9_5_IRQHandler(void)
{
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_5);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_6);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_7);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_8);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_9);
}
BSP_WEAK void EXTI15_10_IRQHandler(void)
{
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_10);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_11);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_12);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_13);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_14);
    HAL_GPIO_EXTI_IRQHandler(GPIO_PIN_15);
}

/* ------------------------------------------------------------------------- */
/* UART + interrupt RX + AT command engine                                   */
/* ------------------------------------------------------------------------- */
#if defined(STM32F103xB) || defined(STM32F103x6)
#define BSP_UART_MAX 3   /* F103C8T6 仅 USART1/2/3，20KB RAM 下避免 UART 上下文占满内存 */
// updated 2026-12-26: 并行传感器扩展使 F103xB 模板静态 RAM 逼近 20KB 上限，
// 缩小 UART RX 环缓冲（512→384，仍大于单条 AT 响应行）以留出 heap/stack 余量。
#define BSP_UART_RX_RING 256
#else
#define BSP_UART_MAX 6
#define BSP_UART_RX_RING 512
#endif
#define BSP_UART_MAX_URC 2 // updated 2026-12-26: 每路 UART 保留 2 条 URC 规则，降低常驻 RAM；槽满时 bsp_uart_on_urc 安全忽略

typedef struct {
    char keyword[24];
    bsp_uart_rx_cb_t cb;
} bsp_urc_entry_t;

typedef struct {
    UART_HandleTypeDef handle;
    const char *name;
    int inited;
    int rx_armed;
    uint8_t rx_byte;
    uint8_t ring[BSP_UART_RX_RING];
    volatile uint16_t head;
    volatile uint16_t tail;
    bsp_uart_rx_cb_t rx_cb;
    bsp_urc_entry_t urc[BSP_UART_MAX_URC];
    int urc_count;
    char urc_line[96]; /* updated 2026-12-26: URC 行缓冲 128→96，为 F103xB 20KB RAM 留出 heap/stack 余量 */
    int urc_len;
} bsp_uart_ctx_t;

static bsp_uart_ctx_t g_uart[BSP_UART_MAX];
static int g_uart_count;
static void bsp_uart_bus_default_pins(const char *bus, char *tx, char *rx);

static int bsp_uart_is_name(const char *instance, const char *name)
{
    return instance && strcmp(instance, name) == 0;
}

static const char *bsp_uart_canon_name(const char *name)
{
    if (bsp_uart_is_name(name, "USART1")) return "USART1";
    if (bsp_uart_is_name(name, "USART2")) return "USART2";
    if (bsp_uart_is_name(name, "USART3")) return "USART3";
    if (bsp_uart_is_name(name, "UART4")) return "UART4";
    if (bsp_uart_is_name(name, "UART5")) return "UART5";
    if (bsp_uart_is_name(name, "USART6")) return "USART6";
    return "USART1";
}

static bsp_uart_ctx_t *bsp_uart_ctx(const char *instance, int create)
{
    int i;
    const char *name = bsp_uart_canon_name((instance && instance[0]) ? instance : "USART1");
    for (i = 0; i < g_uart_count; ++i) {
        if (strcmp(g_uart[i].name, name) == 0) return &g_uart[i];
    }
    if (!create || g_uart_count >= BSP_UART_MAX) return NULL;
    memset(&g_uart[g_uart_count], 0, sizeof(g_uart[g_uart_count]));
    g_uart[g_uart_count].name = name;
    return &g_uart[g_uart_count++];
}

static USART_TypeDef *bsp_uart_instance(const char *name)
{
    if (bsp_uart_is_name(name, "USART2")) {
#ifdef USART2
        return USART2;
#else
        return USART1;
#endif
    }
    if (bsp_uart_is_name(name, "USART3")) {
#ifdef USART3
        return USART3;
#else
        return USART1;
#endif
    }
    if (bsp_uart_is_name(name, "UART4")) {
#ifdef UART4
        return UART4;
#else
        return USART1;
#endif
    }
    if (bsp_uart_is_name(name, "UART5")) {
#ifdef UART5
        return UART5;
#else
        return USART1;
#endif
    }
    if (bsp_uart_is_name(name, "USART6")) {
#ifdef USART6
        return USART6;
#else
        return USART1;
#endif
    }
    return USART1;
}

static void bsp_uart_clock(const char *name)
{
    if (bsp_uart_is_name(name, "USART2")) {
#ifdef USART2
        __HAL_RCC_USART2_CLK_ENABLE();
#endif
    } else if (bsp_uart_is_name(name, "USART3")) {
#ifdef USART3
        __HAL_RCC_USART3_CLK_ENABLE();
#endif
    } else if (bsp_uart_is_name(name, "UART4")) {
#ifdef UART4
        __HAL_RCC_UART4_CLK_ENABLE();
#endif
    } else if (bsp_uart_is_name(name, "UART5")) {
#ifdef UART5
        __HAL_RCC_UART5_CLK_ENABLE();
#endif
    } else if (bsp_uart_is_name(name, "USART6")) {
#ifdef USART6
        __HAL_RCC_USART6_CLK_ENABLE();
#endif
    } else {
        __HAL_RCC_USART1_CLK_ENABLE();
    }
}

static void bsp_uart_irq_enable(const char *name)
{
    if (bsp_uart_is_name(name, "USART2")) {
#ifdef USART2
        HAL_NVIC_SetPriority(USART2_IRQn, 1, 0);
        HAL_NVIC_EnableIRQ(USART2_IRQn);
#endif
#if defined(USART3) && defined(USART3_IRQn)
    } else if (bsp_uart_is_name(name, "USART3")) {
        HAL_NVIC_SetPriority(USART3_IRQn, 1, 0);
        HAL_NVIC_EnableIRQ(USART3_IRQn);
#endif
#if defined(UART4) && defined(UART4_IRQn)
    } else if (bsp_uart_is_name(name, "UART4")) {
        HAL_NVIC_SetPriority(UART4_IRQn, 1, 0);
        HAL_NVIC_EnableIRQ(UART4_IRQn);
#endif
#if defined(UART5) && defined(UART5_IRQn)
    } else if (bsp_uart_is_name(name, "UART5")) {
        HAL_NVIC_SetPriority(UART5_IRQn, 1, 0);
        HAL_NVIC_EnableIRQ(UART5_IRQn);
#endif
#if defined(USART6) && defined(USART6_IRQn)
    } else if (bsp_uart_is_name(name, "USART6")) {
        HAL_NVIC_SetPriority(USART6_IRQn, 1, 0);
        HAL_NVIC_EnableIRQ(USART6_IRQn);
#endif
    } else {
        HAL_NVIC_SetPriority(USART1_IRQn, 1, 0);
        HAL_NVIC_EnableIRQ(USART1_IRQn);
    }
}

static void bsp_uart_arm_rx(bsp_uart_ctx_t *ctx);

static void bsp_uart_init_internal(bsp_uart_ctx_t *ctx, int baud, const char *tx, const char *rx)
{
    GPIO_InitTypeDef gi;
    bsp_pin_ref_t tp, rp;
#if defined(BSP_FAMILY_F4)
    uint8_t af = GPIO_AF7_USART1;
#endif
    if (ctx->inited) return;
    bsp_uart_clock(ctx->name);
#if defined(BSP_FAMILY_F4)
    if (strcmp(ctx->name, "UART4") == 0 || strcmp(ctx->name, "UART5") == 0) {
#ifdef GPIO_AF8_UART4
        af = GPIO_AF8_UART4;
#endif
    } else if (strcmp(ctx->name, "USART6") == 0) {
#ifdef GPIO_AF8_USART6
        af = GPIO_AF8_USART6;
#endif
    }
#endif
    if (bsp_parse_pin(tx, &tp)) {
        bsp_gpio_clock_enable(tp.index);
        memset(&gi, 0, sizeof(gi));
        gi.Pin = tp.pin;
        gi.Mode = GPIO_MODE_AF_PP;
        gi.Pull = GPIO_PULLUP;
        gi.Speed = GPIO_SPEED_FREQ_HIGH;
#if defined(BSP_FAMILY_F4)
        gi.Alternate = af;
#endif
        HAL_GPIO_Init(tp.port, &gi);
    }
    if (bsp_parse_pin(rx, &rp)) {
        bsp_gpio_clock_enable(rp.index);
        memset(&gi, 0, sizeof(gi));
        gi.Pin = rp.pin;
#if defined(BSP_FAMILY_F4)
        /* STM32F4 的外设输入也经 AF 复用器选择，RX 必须配置为复用模式。 */
        gi.Mode = GPIO_MODE_AF_PP;
        gi.Pull = GPIO_PULLUP;
        gi.Speed = GPIO_SPEED_FREQ_HIGH;
        gi.Alternate = af;
#else
        gi.Mode = GPIO_MODE_INPUT;
        gi.Pull = GPIO_PULLUP;
#endif
        HAL_GPIO_Init(rp.port, &gi);
    }
    ctx->handle.Instance = bsp_uart_instance(ctx->name);
    ctx->handle.Init.BaudRate = (uint32_t)(baud > 0 ? baud : 115200);
    ctx->handle.Init.WordLength = UART_WORDLENGTH_8B;
    ctx->handle.Init.StopBits = UART_STOPBITS_1;
    ctx->handle.Init.Parity = UART_PARITY_NONE;
    ctx->handle.Init.Mode = UART_MODE_TX_RX;
    ctx->handle.Init.HwFlowCtl = UART_HWCONTROL_NONE;
    ctx->handle.Init.OverSampling = UART_OVERSAMPLING_16;
    HAL_UART_Init(&ctx->handle);
    ctx->inited = 1;
    ctx->head = 0;
    ctx->tail = 0;
}

static void bsp_uart_ensure(bsp_uart_ctx_t *ctx)
{
    char dtx[8], drx[8];
    if (!ctx || ctx->inited) return;
    bsp_uart_bus_default_pins(ctx->name, dtx, drx);
    bsp_uart_init_internal(ctx, 115200, dtx, drx);
}

void bsp_uart_init(const char *instance, int baud, const char *tx, const char *rx)
{
    bsp_uart_ctx_t *ctx = bsp_uart_ctx(instance, 1);
    if (!ctx) return;
    bsp_uart_init_internal(ctx, baud, tx, rx);
}

void bsp_uart_send_bytes(const char *instance, const uint8_t *data, int len)
{
    bsp_uart_ctx_t *ctx = bsp_uart_ctx(instance, 1);
    if (!ctx || !data || len <= 0) return;
    bsp_uart_ensure(ctx);
    HAL_UART_Transmit(&ctx->handle, (uint8_t *)data, (uint16_t)len, 1000);
}

void bsp_uart_send(const char *instance, const char *text)
{
    if (!text) return;
    bsp_uart_send_bytes(instance, (const uint8_t *)text, (int)strlen(text));
}

static int bsp_uart_ring_pop(bsp_uart_ctx_t *ctx, uint8_t *out)
{
    if (!ctx || ctx->head == ctx->tail) return 0;
    *out = ctx->ring[ctx->tail];
    ctx->tail = (uint16_t)((ctx->tail + 1) % BSP_UART_RX_RING);
    return 1;
}

int bsp_uart_recv(const char *instance, uint8_t *buf, int max_len)
{
    bsp_uart_ctx_t *ctx = bsp_uart_ctx(instance, 1);
    int count = 0;
    if (!ctx || !buf || max_len <= 0) return 0;
    bsp_uart_ensure(ctx);
    while (count < max_len && bsp_uart_ring_pop(ctx, &buf[count])) count++;
    if (count > 0) return count;
    if (HAL_UART_Receive(&ctx->handle, buf, (uint16_t)max_len, 50) == HAL_OK) return max_len;
    return 0;
}

static void bsp_uart_arm_rx(bsp_uart_ctx_t *ctx)
{
    if (!ctx) return;
    bsp_uart_ensure(ctx);
    bsp_uart_irq_enable(ctx->name);
    if (!ctx->rx_armed) {
        ctx->rx_armed = 1;
        HAL_UART_Receive_IT(&ctx->handle, &ctx->rx_byte, 1);
    }
}

void bsp_uart_set_rx_callback(const char *instance, bsp_uart_rx_cb_t handler)
{
    bsp_uart_ctx_t *ctx = bsp_uart_ctx(instance, 1);
    if (!ctx) return;
    ctx->rx_cb = handler;
    bsp_uart_arm_rx(ctx);
}

static void bsp_uart_dispatch_urc(bsp_uart_ctx_t *ctx)
{
    int i;
    if (!ctx || ctx->urc_len <= 0) return;
    ctx->urc_line[ctx->urc_len] = '\0';
    for (i = 0; i < ctx->urc_count; ++i) {
        if (ctx->urc[i].cb && strstr(ctx->urc_line, ctx->urc[i].keyword)) {
            ctx->urc[i].cb((const uint8_t *)ctx->urc_line, ctx->urc_len);
        }
    }
    ctx->urc_len = 0;
}

BSP_WEAK void HAL_UART_RxCpltCallback(UART_HandleTypeDef *huart)
{
    int i;
    for (i = 0; i < g_uart_count; ++i) {
        bsp_uart_ctx_t *ctx = &g_uart[i];
        if (!ctx->inited || &ctx->handle != huart) continue;
        {
            uint8_t b = ctx->rx_byte;
            uint16_t next = (uint16_t)((ctx->head + 1) % BSP_UART_RX_RING);
            if (next != ctx->tail) {
                ctx->ring[ctx->head] = b;
                ctx->head = next;
            }
            if (ctx->urc_len < (int)sizeof(ctx->urc_line) - 1) {
                ctx->urc_line[ctx->urc_len++] = (char)b;
                if (b == '\n') bsp_uart_dispatch_urc(ctx);
            } else {
                bsp_uart_dispatch_urc(ctx);
            }
            if (ctx->rx_cb) ctx->rx_cb(&b, 1);
        }
        HAL_UART_Receive_IT(&ctx->handle, &ctx->rx_byte, 1);
        return;
    }
}

BSP_WEAK void HAL_UART_ErrorCallback(UART_HandleTypeDef *huart)
{
    int i;
    for (i = 0; i < g_uart_count; ++i) {
        bsp_uart_ctx_t *ctx = &g_uart[i];
        if (ctx->inited && &ctx->handle == huart) {
            __HAL_UART_CLEAR_OREFLAG(huart);
            HAL_UART_Receive_IT(&ctx->handle, &ctx->rx_byte, 1);
            return;
        }
    }
}

#ifdef USART1
BSP_WEAK void USART1_IRQHandler(void)
{
    int i;
    for (i = 0; i < g_uart_count; ++i) {
        if (g_uart[i].inited && g_uart[i].handle.Instance == USART1) {
            HAL_UART_IRQHandler(&g_uart[i].handle);
            return;
        }
    }
}
#endif
#ifdef USART2
BSP_WEAK void USART2_IRQHandler(void)
{
    int i;
    for (i = 0; i < g_uart_count; ++i) {
        if (g_uart[i].inited && g_uart[i].handle.Instance == USART2) {
            HAL_UART_IRQHandler(&g_uart[i].handle);
            return;
        }
    }
}
#endif
#ifdef USART3
BSP_WEAK void USART3_IRQHandler(void)
{
    int i;
    for (i = 0; i < g_uart_count; ++i) {
        if (g_uart[i].inited && g_uart[i].handle.Instance == USART3) {
            HAL_UART_IRQHandler(&g_uart[i].handle);
            return;
        }
    }
}
#endif
#ifdef UART4
BSP_WEAK void UART4_IRQHandler(void)
{
    int i;
    for (i = 0; i < g_uart_count; ++i) {
        if (g_uart[i].inited && g_uart[i].handle.Instance == UART4) {
            HAL_UART_IRQHandler(&g_uart[i].handle);
            return;
        }
    }
}
#endif
#ifdef UART5
BSP_WEAK void UART5_IRQHandler(void)
{
    int i;
    for (i = 0; i < g_uart_count; ++i) {
        if (g_uart[i].inited && g_uart[i].handle.Instance == UART5) {
            HAL_UART_IRQHandler(&g_uart[i].handle);
            return;
        }
    }
}
#endif
#ifdef USART6
BSP_WEAK void USART6_IRQHandler(void)
{
    int i;
    for (i = 0; i < g_uart_count; ++i) {
        if (g_uart[i].inited && g_uart[i].handle.Instance == USART6) {
            HAL_UART_IRQHandler(&g_uart[i].handle);
            return;
        }
    }
}
#endif

void bsp_at_on_urc(const char *instance, const char *keyword, bsp_uart_rx_cb_t handler)
{
    bsp_uart_ctx_t *ctx = bsp_uart_ctx(instance, 1);
    if (!ctx || ctx->urc_count >= BSP_UART_MAX_URC) return;
    strncpy(ctx->urc[ctx->urc_count].keyword, (keyword && keyword[0]) ? keyword : "", sizeof(ctx->urc[ctx->urc_count].keyword) - 1);
    ctx->urc[ctx->urc_count].keyword[sizeof(ctx->urc[ctx->urc_count].keyword) - 1] = '\0';
    ctx->urc[ctx->urc_count].cb = handler;
    ctx->urc_count++;
    bsp_uart_arm_rx(ctx);
}

static int bsp_at_wait_response(bsp_uart_ctx_t *ctx, const char *expect, uint32_t timeout_ms, char *resp, int resp_len)
{
    uint32_t start = HAL_GetTick();
    int pos = 0;
    uint8_t b;
    if (resp && resp_len > 0) resp[0] = '\0';
    while ((HAL_GetTick() - start) < timeout_ms) {
        if (bsp_uart_ring_pop(ctx, &b)) {
            if (resp && pos < resp_len - 1) {
                resp[pos++] = (char)b;
                resp[pos] = '\0';
            } else if (resp && resp_len > 0) {
                memmove(resp, resp + 1, (size_t)(resp_len - 2));
                resp[resp_len - 2] = (char)b;
                resp[resp_len - 1] = '\0';
            }
            if (expect && expect[0] && resp && strstr(resp, expect)) return 1;
            if (expect && expect[0] && pos >= resp_len - 1) {
                /* 窗口滚动匹配，避免长响应丢失期望字符串 */
                if (strstr(resp, expect)) return 1;
                pos = resp_len - 2;
            }
            if (!expect || !expect[0]) return 1;
        } else {
            HAL_Delay(1);
        }
    }
    return (expect && expect[0] && resp && strstr(resp, expect)) ? 1 : 0;
}

int bsp_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len)
{
    bsp_uart_ctx_t *ctx = bsp_uart_ctx(instance, 1);
    char line[192];
    uint8_t b;
    if (!ctx || !cmd) return 0;
    bsp_uart_ensure(ctx);
    while (bsp_uart_ring_pop(ctx, &b)) { }
    {
        size_t pos = 0;
        line[0] = '\0';
        bsp_sb_add(line, sizeof(line), &pos, cmd);
        bsp_sb_add(line, sizeof(line), &pos, "\r\n");
    }
    HAL_UART_Transmit(&ctx->handle, (uint8_t *)line, (uint16_t)strlen(line), 1000);
    if (!expect || !expect[0]) {
        if (resp && resp_len > 0) {
            strncpy(resp, "OK\r\n", (size_t)resp_len - 1);
            resp[resp_len - 1] = '\0';
        }
        return 1;
    }
    return bsp_at_wait_response(ctx, expect, (uint32_t)(timeout_ms > 0 ? timeout_ms : 1000), resp, resp_len);
}

int bsp_at_wifi_join(const char *instance, const char *ssid, const char *password, int timeout_ms)
{
    char cmd[160];
    char resp[192];
    size_t pos = 0;
    int t = timeout_ms > 0 ? timeout_ms : 15000;
    if (!ssid) return 0;
    bsp_at_command(instance, "AT+CWMODE=1", "OK", 2000, resp, (int)sizeof(resp));
    cmd[0] = '\0';
    bsp_sb_add(cmd, sizeof(cmd), &pos, "AT+CWJAP=\"");
    bsp_sb_add(cmd, sizeof(cmd), &pos, ssid);
    bsp_sb_add(cmd, sizeof(cmd), &pos, "\",\"");
    bsp_sb_add(cmd, sizeof(cmd), &pos, password ? password : "");
    bsp_sb_add(cmd, sizeof(cmd), &pos, "\"");
    return bsp_at_command(instance, cmd, "OK", t, resp, (int)sizeof(resp));
}

int bsp_at_tcp_connect(const char *instance, const char *host, int port, int timeout_ms)
{
    char cmd[160];
    char resp[192];
    size_t pos = 0;
    if (!host) return 0;
    cmd[0] = '\0';
    bsp_sb_add(cmd, sizeof(cmd), &pos, "AT+CIPSTART=\"TCP\",\"");
    bsp_sb_add(cmd, sizeof(cmd), &pos, host);
    bsp_sb_add(cmd, sizeof(cmd), &pos, "\",");
    bsp_sb_addint(cmd, sizeof(cmd), &pos, port);
    return bsp_at_command(instance, cmd, "OK", timeout_ms > 0 ? timeout_ms : 5000, resp, (int)sizeof(resp));
}

int bsp_at_tcp_send(const char *instance, const char *data)
{
    char cmd[64];
    char resp[192];
    size_t pos = 0;
    int len = data ? (int)strlen(data) : 0;
    bsp_uart_ctx_t *ctx = bsp_uart_ctx(instance, 1);
    if (!ctx) return 0;
    cmd[0] = '\0';
    bsp_sb_add(cmd, sizeof(cmd), &pos, "AT+CIPSEND=");
    bsp_sb_addint(cmd, sizeof(cmd), &pos, len);
    if (!bsp_at_command(instance, cmd, ">", 2000, resp, (int)sizeof(resp))) return 0;
    bsp_uart_send(instance, data ? data : "");
    return bsp_at_wait_response(ctx, "OK", 5000, resp, (int)sizeof(resp));
}

int bsp_at_mqtt_publish(const char *instance, const char *topic, const char *payload, int qos, int timeout_ms)
{
    char cmd[256];
    char resp[192];
    size_t pos = 0;
    if (!topic) return 0;
    cmd[0] = '\0';
    /* ESP-AT 官方格式：AT+MQTTPUB=<LinkID>,<"topic">,<"data">,<qos>,<retain> */
    bsp_sb_add(cmd, sizeof(cmd), &pos, "AT+MQTTPUB=0,");
    bsp_sb_add_quoted(cmd, sizeof(cmd), &pos, topic);
    bsp_sb_add(cmd, sizeof(cmd), &pos, ",");
    bsp_sb_add_quoted(cmd, sizeof(cmd), &pos, payload ? payload : "");
    bsp_sb_add(cmd, sizeof(cmd), &pos, ",");
    bsp_sb_addint(cmd, sizeof(cmd), &pos, qos);
    bsp_sb_add(cmd, sizeof(cmd), &pos, ",0");
    return bsp_at_command(instance, cmd, "OK", timeout_ms > 0 ? timeout_ms : 3000, resp, (int)sizeof(resp));
}

/* ------------------------------------------------------------------------- */
/* I2C                                                                       */
/* ------------------------------------------------------------------------- */
#define BSP_I2C_MAX 3
typedef struct {
    I2C_HandleTypeDef handle;
    int inited;
    int sw;                 /* 1 = 软件 I2C（任意 GPIO 引脚都能使用） */
    int speed;              /* 当前/期望总线速率，0 表示沿用已配置速率 */
    int force_mode;         /* 0 = 自动，1 = 强制硬件 I2C，2 = 强制软件 I2C */
    char scl_name[12];
    char sda_name[12];
    bsp_pin_ref_t scl_pin;
    bsp_pin_ref_t sda_pin;
} bsp_i2c_ctx_t;
#define BSP_I2C_TIMEOUT_MS 50U
static bsp_i2c_ctx_t g_i2c[BSP_I2C_MAX];
static const char *g_i2c_name[BSP_I2C_MAX] = {"I2C1", "I2C2", "I2C3"};

static int bsp_i2c_index(const char *instance)
{
    int i;
    if (!instance) return 0;
    for (i = 0; i < BSP_I2C_MAX; ++i) {
        if (strcmp(instance, g_i2c_name[i]) == 0) return i;
    }
    return 0;
}

static I2C_TypeDef *bsp_i2c_instance(int index)
{
#ifdef I2C3
    if (index == 2) return I2C3;
#endif
    if (index == 1) {
#ifdef I2C2
        return I2C2;
#else
        return I2C1;
#endif
    }
    return I2C1;
}

static void bsp_i2c_clock(int index)
{
    if (index == 1) {
#ifdef I2C2
        __HAL_RCC_I2C2_CLK_ENABLE();
#endif
    } else if (index == 2) {
#ifdef I2C3
        __HAL_RCC_I2C3_CLK_ENABLE();
#endif
    } else {
        __HAL_RCC_I2C1_CLK_ENABLE();
    }
}

/* Compare a parsed pin against a pin name such as "PB6" (case-insensitive port). */
static int bsp_pin_eq(const bsp_pin_ref_t *p, const char *name)
{
    bsp_pin_ref_t q;
    if (!bsp_parse_pin(name, &q)) return 0;
    return p->port == q.port && p->pin == q.pin;
}

/* Only the peripheral's real AF pins can use hardware I2C; other pins fall
 * back to a bit-banged software I2C so PA6/PA7, PB8/PB9, etc. also work. */
static int bsp_i2c_hw_pins(const char *instance, const bsp_pin_ref_t *scl, const bsp_pin_ref_t *sda, int *remap)
{
    if (remap) *remap = 0;
#if defined(BSP_FAMILY_F1)
    if (!instance || strcmp(instance, "I2C1") == 0) {
        if (bsp_pin_eq(scl, "PB6") && bsp_pin_eq(sda, "PB7")) return 1;
        if (bsp_pin_eq(scl, "PB8") && bsp_pin_eq(sda, "PB9")) {
            if (remap) *remap = 1;
            return 1;
        }
        return 0;
    }
    if (strcmp(instance, "I2C2") == 0) {
        return bsp_pin_eq(scl, "PB10") && bsp_pin_eq(sda, "PB11");
    }
    return 0;
#elif defined(BSP_FAMILY_F4)
    if (!instance || strcmp(instance, "I2C1") == 0) {
        return (bsp_pin_eq(scl, "PB6") && bsp_pin_eq(sda, "PB7")) ||
               (bsp_pin_eq(scl, "PB8") && bsp_pin_eq(sda, "PB9"));
    }
    if (strcmp(instance, "I2C2") == 0) {
        return bsp_pin_eq(scl, "PB10") && bsp_pin_eq(sda, "PB11");
    }
    if (strcmp(instance, "I2C3") == 0) {
        return bsp_pin_eq(scl, "PA8") && bsp_pin_eq(sda, "PC9");
    }
    return 0;
#else
    (void)instance; (void)scl; (void)sda;
    return 1;
#endif
}

static void bsp_i2c_sw_config_pin(const char *pin_name)
{
    bsp_pin_ref_t p;
    GPIO_InitTypeDef init;
    if (!bsp_parse_pin(pin_name, &p)) return;
    bsp_gpio_clock_enable(p.index);
    memset(&init, 0, sizeof(init));
    init.Pin = p.pin;
    init.Mode = GPIO_MODE_OUTPUT_OD;
    init.Pull = GPIO_PULLUP;
    init.Speed = GPIO_SPEED_FREQ_HIGH;
    HAL_GPIO_Init(p.port, &init);
    HAL_GPIO_WritePin(p.port, p.pin, GPIO_PIN_SET);
}

static void bsp_i2c_sw_delay(void)
{
    volatile int i;
    for (i = 0; i < 8; ++i) {
        __NOP();
    }
}

/* Recover a bus held low by a slave (e.g. STM32F1 hardware I2C2 lockup):
 * temporarily use open-drain GPIO, send up to 9 SCL pulses and a STOP. */
static void bsp_i2c_bus_release_names(const char *scl_name, const char *sda_name)
{
    bsp_pin_ref_t sp, dp;
    int i;
    if (!bsp_parse_pin(scl_name, &sp) || !bsp_parse_pin(sda_name, &dp)) return;
    bsp_i2c_sw_config_pin(scl_name);
    bsp_i2c_sw_config_pin(sda_name);
    HAL_GPIO_WritePin(sp.port, sp.pin, GPIO_PIN_SET);
    HAL_GPIO_WritePin(dp.port, dp.pin, GPIO_PIN_SET);
    bsp_i2c_sw_delay();
    if (HAL_GPIO_ReadPin(dp.port, dp.pin) == GPIO_PIN_SET) return;
    for (i = 0; i < 9; ++i) {
        HAL_GPIO_WritePin(sp.port, sp.pin, GPIO_PIN_RESET);
        bsp_i2c_sw_delay();
        HAL_GPIO_WritePin(sp.port, sp.pin, GPIO_PIN_SET);
        bsp_i2c_sw_delay();
        if (HAL_GPIO_ReadPin(dp.port, dp.pin) == GPIO_PIN_SET) break;
    }
    HAL_GPIO_WritePin(sp.port, sp.pin, GPIO_PIN_RESET);
    bsp_i2c_sw_delay();
    HAL_GPIO_WritePin(dp.port, dp.pin, GPIO_PIN_RESET);
    bsp_i2c_sw_delay();
    HAL_GPIO_WritePin(sp.port, sp.pin, GPIO_PIN_SET);
    bsp_i2c_sw_delay();
    HAL_GPIO_WritePin(dp.port, dp.pin, GPIO_PIN_SET);
    bsp_i2c_sw_delay();
}

static void bsp_i2c_enter_software(bsp_i2c_ctx_t *ctx)
{
    ctx->sw = 1;
    bsp_i2c_sw_config_pin(ctx->scl_name);
    bsp_i2c_sw_config_pin(ctx->sda_name);
    HAL_GPIO_WritePin(ctx->sda_pin.port, ctx->sda_pin.pin, GPIO_PIN_SET);
    HAL_GPIO_WritePin(ctx->scl_pin.port, ctx->scl_pin.pin, GPIO_PIN_SET);
}

static void bsp_i2c_hw_recover(bsp_i2c_ctx_t *ctx)
{
    I2C_TypeDef *inst;
    if (!ctx->inited || ctx->sw) return;
    bsp_i2c_bus_release_names(ctx->scl_name, ctx->sda_name);
    inst = ctx->handle.Instance;
    if (inst) {
        HAL_I2C_DeInit(&ctx->handle);
        ctx->handle.Instance = inst;
    }
    bsp_gpio_config_af(ctx->scl_name, GPIO_MODE_AF_OD, GPIO_AF4_I2C1);
    bsp_gpio_config_af(ctx->sda_name, GPIO_MODE_AF_OD, GPIO_AF4_I2C1);
    if (inst) HAL_I2C_Init(&ctx->handle);
}

static void bsp_i2c_sw_scl(bsp_i2c_ctx_t *ctx, int level)
{
    HAL_GPIO_WritePin(ctx->scl_pin.port, ctx->scl_pin.pin, level ? GPIO_PIN_SET : GPIO_PIN_RESET);
}

static void bsp_i2c_sw_sda(bsp_i2c_ctx_t *ctx, int level)
{
    HAL_GPIO_WritePin(ctx->sda_pin.port, ctx->sda_pin.pin, level ? GPIO_PIN_SET : GPIO_PIN_RESET);
}

static int bsp_i2c_sw_read_sda(bsp_i2c_ctx_t *ctx)
{
    return HAL_GPIO_ReadPin(ctx->sda_pin.port, ctx->sda_pin.pin) == GPIO_PIN_SET ? 1 : 0;
}

static void bsp_i2c_sw_start(bsp_i2c_ctx_t *ctx)
{
    bsp_i2c_sw_sda(ctx, 1);
    bsp_i2c_sw_scl(ctx, 1);
    bsp_i2c_sw_delay();
    bsp_i2c_sw_sda(ctx, 0);
    bsp_i2c_sw_delay();
    bsp_i2c_sw_scl(ctx, 0);
    bsp_i2c_sw_delay();
}

static void bsp_i2c_sw_stop(bsp_i2c_ctx_t *ctx)
{
    bsp_i2c_sw_sda(ctx, 0);
    bsp_i2c_sw_delay();
    bsp_i2c_sw_scl(ctx, 1);
    bsp_i2c_sw_delay();
    bsp_i2c_sw_sda(ctx, 1);
    bsp_i2c_sw_delay();
}

static int bsp_i2c_sw_write_byte(bsp_i2c_ctx_t *ctx, uint8_t byte)
{
    int i;
    int ack;
    for (i = 7; i >= 0; --i) {
        bsp_i2c_sw_sda(ctx, (byte >> i) & 1);
        bsp_i2c_sw_delay();
        bsp_i2c_sw_scl(ctx, 1);
        bsp_i2c_sw_delay();
        bsp_i2c_sw_scl(ctx, 0);
        bsp_i2c_sw_delay();
    }
    bsp_i2c_sw_sda(ctx, 1);
    bsp_i2c_sw_delay();
    bsp_i2c_sw_scl(ctx, 1);
    bsp_i2c_sw_delay();
    ack = (bsp_i2c_sw_read_sda(ctx) == 0);
    bsp_i2c_sw_scl(ctx, 0);
    bsp_i2c_sw_delay();
    return ack;
}

static uint8_t bsp_i2c_sw_read_byte(bsp_i2c_ctx_t *ctx, int ack)
{
    int i;
    uint8_t byte = 0;
    bsp_i2c_sw_sda(ctx, 1);
    bsp_i2c_sw_delay();
    for (i = 0; i < 8; ++i) {
        bsp_i2c_sw_scl(ctx, 1);
        bsp_i2c_sw_delay();
        byte = (uint8_t)((byte << 1) | (bsp_i2c_sw_read_sda(ctx) ? 1 : 0));
        bsp_i2c_sw_scl(ctx, 0);
        bsp_i2c_sw_delay();
    }
    bsp_i2c_sw_sda(ctx, ack ? 0 : 1);
    bsp_i2c_sw_delay();
    bsp_i2c_sw_scl(ctx, 1);
    bsp_i2c_sw_delay();
    bsp_i2c_sw_scl(ctx, 0);
    bsp_i2c_sw_delay();
    bsp_i2c_sw_sda(ctx, 1);
    return byte;
}

static void bsp_i2c_apply_speed(bsp_i2c_ctx_t *ctx, int speed)
{
    if (speed <= 0) speed = 100000;
    if (!ctx->sw && ctx->handle.Instance != NULL) {
        HAL_I2C_DeInit(&ctx->handle);
        ctx->handle.Init.ClockSpeed = (uint32_t)speed;
        HAL_I2C_Init(&ctx->handle);
    }
    ctx->speed = speed;
}

void bsp_i2c_init(const char *instance, int speed, const char *scl, const char *sda)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    const char *def_scl = "PB6";
    const char *def_sda = "PB7";
    const char *scl_name;
    const char *sda_name;
    bsp_pin_ref_t sp, dp;
    int remap = 0;
    int want_speed = speed > 0 ? speed : 0;
    int want_sw;
    int same_pins;
    int effective_speed;
    if (instance && strcmp(instance, "I2C2") == 0) {
        def_scl = "PB10";
        def_sda = "PB11";
    }
#if defined(BSP_FAMILY_F4)
    if (instance && strcmp(instance, "I2C3") == 0) {
        def_scl = "PA8";
        def_sda = "PC9";
    }
#endif
    if (scl && scl[0]) {
        scl_name = scl;
        if (!bsp_parse_pin(scl_name, &sp)) {
            scl_name = def_scl;
            if (!bsp_parse_pin(scl_name, &sp)) return;
        }
    } else if (ctx->inited && ctx->scl_name[0]) {
        scl_name = ctx->scl_name;
        sp = ctx->scl_pin;
    } else {
        scl_name = def_scl;
        if (!bsp_parse_pin(scl_name, &sp)) return;
    }
    if (sda && sda[0]) {
        sda_name = sda;
        if (!bsp_parse_pin(sda_name, &dp)) {
            sda_name = def_sda;
            if (!bsp_parse_pin(sda_name, &dp)) return;
        }
    } else if (ctx->inited && ctx->sda_name[0]) {
        sda_name = ctx->sda_name;
        dp = ctx->sda_pin;
    } else {
        sda_name = def_sda;
        if (!bsp_parse_pin(sda_name, &dp)) return;
    }
    same_pins = ctx->inited &&
                ctx->scl_pin.port == sp.port && ctx->scl_pin.pin == sp.pin &&
                ctx->sda_pin.port == dp.port && ctx->sda_pin.pin == dp.pin;
    if (ctx->force_mode == 2) want_sw = 1;
    else if (bsp_i2c_hw_pins(instance, &sp, &dp, &remap)) want_sw = 0;
    else want_sw = 1;
    if (ctx->inited && same_pins && ctx->sw == want_sw) {
        if (want_speed > 0 && ctx->speed != want_speed) {
            if (want_sw) ctx->speed = want_speed;
            else bsp_i2c_apply_speed(ctx, want_speed);
        }
        return;
    }
    effective_speed = want_speed > 0 ? want_speed :
                      (ctx->inited && ctx->speed > 0 ? ctx->speed : 400000);
    if (ctx->inited && !ctx->sw) HAL_I2C_DeInit(&ctx->handle);
    ctx->scl_pin = sp;
    ctx->sda_pin = dp;
    strncpy(ctx->scl_name, scl_name, sizeof(ctx->scl_name) - 1);
    ctx->scl_name[sizeof(ctx->scl_name) - 1] = 0;
    strncpy(ctx->sda_name, sda_name, sizeof(ctx->sda_name) - 1);
    ctx->sda_name[sizeof(ctx->sda_name) - 1] = 0;
    if (!want_sw) {
        ctx->sw = 0;
#if defined(BSP_FAMILY_F1)
        __HAL_RCC_AFIO_CLK_ENABLE();
        if (remap) __HAL_AFIO_REMAP_I2C1_ENABLE();
        else __HAL_AFIO_REMAP_I2C1_DISABLE();
#else
        (void)remap;
#endif
        bsp_i2c_clock(idx);
        bsp_i2c_bus_release_names(scl_name, sda_name);
        bsp_gpio_config_af(scl_name, GPIO_MODE_AF_OD, GPIO_AF4_I2C1);
        bsp_gpio_config_af(sda_name, GPIO_MODE_AF_OD, GPIO_AF4_I2C1);
        ctx->handle.Instance = bsp_i2c_instance(idx);
        ctx->handle.Init.ClockSpeed = (uint32_t)effective_speed;
        ctx->handle.Init.DutyCycle = I2C_DUTYCYCLE_2;
        ctx->handle.Init.OwnAddress1 = 0;
        ctx->handle.Init.AddressingMode = I2C_ADDRESSINGMODE_7BIT;
        ctx->handle.Init.DualAddressMode = I2C_DUALADDRESS_DISABLE;
        ctx->handle.Init.GeneralCallMode = I2C_GENERALCALL_DISABLE;
        ctx->handle.Init.NoStretchMode = I2C_NOSTRETCH_DISABLE;
        HAL_I2C_Init(&ctx->handle);
        ctx->speed = effective_speed;
    } else {
        /* 任意 GPIO 或用户显式选择的软件 I2C */
        ctx->sw = 1;
        ctx->speed = effective_speed;
        bsp_i2c_sw_config_pin(ctx->scl_name);
        bsp_i2c_sw_config_pin(ctx->sda_name);
        bsp_i2c_sw_sda(ctx, 1);
        bsp_i2c_sw_scl(ctx, 1);
    }
    ctx->inited = 1;
}

/* mode: 0 = auto, 1 = force hardware I2C, 2 = force software I2C */
void bsp_i2c_set_mode(const char *instance, int mode)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    int m = (mode == 1 || mode == 2) ? mode : 0;
    if (ctx->force_mode == m) return;
    ctx->force_mode = m;
    if (ctx->inited) bsp_i2c_init(instance, 0, ctx->scl_name, ctx->sda_name);
}

static uint16_t bsp_i2c_addr(int addr)
{
    if (addr <= 0x7F) return (uint16_t)(addr << 1);
    return (uint16_t)(addr & 0xFE);
}

static void bsp_i2c_sw_write_block(bsp_i2c_ctx_t *ctx, int addr, int control, const unsigned char *data, int len)
{
    int i;
    bsp_i2c_sw_start(ctx);
    if (bsp_i2c_sw_write_byte(ctx, (uint8_t)bsp_i2c_addr(addr))) {
        bsp_i2c_sw_write_byte(ctx, (uint8_t)(control & 0xFF));
        for (i = 0; i < len; ++i) {
            if (!bsp_i2c_sw_write_byte(ctx, data[i])) break;
        }
    }
    bsp_i2c_sw_stop(ctx);
}

void bsp_i2c_write_reg(const char *instance, int addr, int reg, int value)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    uint8_t data = (uint8_t)(value & 0xFF);
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "", "");
    if (ctx->sw) {
        bsp_i2c_sw_start(ctx);
        if (bsp_i2c_sw_write_byte(ctx, (uint8_t)bsp_i2c_addr(addr))) {
            bsp_i2c_sw_write_byte(ctx, (uint8_t)(reg & 0xFF));
            bsp_i2c_sw_write_byte(ctx, data);
        }
        bsp_i2c_sw_stop(ctx);
        return;
    }
    if (HAL_I2C_Mem_Write(&ctx->handle, bsp_i2c_addr(addr), (uint16_t)(reg & 0xFF),
                          I2C_MEMADD_SIZE_8BIT, &data, 1, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
        bsp_i2c_hw_recover(ctx);
        if (HAL_I2C_Mem_Write(&ctx->handle, bsp_i2c_addr(addr), (uint16_t)(reg & 0xFF),
                              I2C_MEMADD_SIZE_8BIT, &data, 1, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
            if (ctx->force_mode == 0) {
                bsp_i2c_enter_software(ctx);
                bsp_i2c_write_reg(instance, addr, reg, value);
            }
        }
    }
}

/* Send a control byte followed by a contiguous data block (OLED page flush).
 * Batching 128 data bytes per transaction avoids 1-byte I2C transfers and the
 * bus/timeout strain that made 400 kHz OLED startup unreliable. */
void bsp_i2c_write_bytes(const char *instance, int addr, int control, const unsigned char *data, int len)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    int off = 0;
    if (!data || len <= 0) return;
    if (!ctx->inited) bsp_i2c_init(instance, 0, "", "");
    if (ctx->sw) {
        bsp_i2c_sw_write_block(ctx, addr, control, data, len);
        return;
    }
    while (off < len) {
        static uint8_t buf[129];
        int chunk = len - off;
        int i;
        if (chunk > 128) chunk = 128;
        buf[0] = (uint8_t)(control & 0xFF);
        for (i = 0; i < chunk; ++i) buf[i + 1] = data[off + i];
        if (HAL_I2C_Master_Transmit(&ctx->handle, bsp_i2c_addr(addr), buf, (uint16_t)(chunk + 1), BSP_I2C_TIMEOUT_MS) != HAL_OK) {
            bsp_i2c_hw_recover(ctx);
            if (HAL_I2C_Master_Transmit(&ctx->handle, bsp_i2c_addr(addr), buf, (uint16_t)(chunk + 1), BSP_I2C_TIMEOUT_MS) != HAL_OK) {
                if (ctx->force_mode == 0) {
                    bsp_i2c_enter_software(ctx);
                    bsp_i2c_sw_write_block(ctx, addr, control, data + off, len - off);
                }
                return;
            }
        }
        off += chunk;
    }
}

int bsp_i2c_read_reg(const char *instance, int addr, int reg)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    uint8_t data = 0;
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "", "");
    if (ctx->sw) {
        bsp_i2c_sw_start(ctx);
        if (bsp_i2c_sw_write_byte(ctx, (uint8_t)bsp_i2c_addr(addr))) {
            bsp_i2c_sw_write_byte(ctx, (uint8_t)(reg & 0xFF));
            bsp_i2c_sw_start(ctx);
            if (bsp_i2c_sw_write_byte(ctx, (uint8_t)(bsp_i2c_addr(addr) | 1))) {
                data = bsp_i2c_sw_read_byte(ctx, 0);
            }
        }
        bsp_i2c_sw_stop(ctx);
        return (int)data;
    }
    if (HAL_I2C_Mem_Read(&ctx->handle, bsp_i2c_addr(addr), (uint16_t)(reg & 0xFF),
                         I2C_MEMADD_SIZE_8BIT, &data, 1, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
        bsp_i2c_hw_recover(ctx);
        if (HAL_I2C_Mem_Read(&ctx->handle, bsp_i2c_addr(addr), (uint16_t)(reg & 0xFF),
                             I2C_MEMADD_SIZE_8BIT, &data, 1, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
            if (ctx->force_mode == 0) {
                bsp_i2c_enter_software(ctx);
                return bsp_i2c_read_reg(instance, addr, reg);
            }
            return 0;
        }
    }
    return (int)data;
}

/* Raw I2C write without an OLED control byte (sensor commands such as 0xFD/0x2400/0x362F). */
void bsp_i2c_write_raw(const char *instance, int addr, const unsigned char *data, int len)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    if (!data || len <= 0) return;
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "", "");
    if (ctx->sw) {
        int i;
        bsp_i2c_sw_start(ctx);
        if (bsp_i2c_sw_write_byte(ctx, (uint8_t)bsp_i2c_addr(addr))) {
            for (i = 0; i < len; ++i) {
                if (!bsp_i2c_sw_write_byte(ctx, data[i])) break;
            }
        }
        bsp_i2c_sw_stop(ctx);
        return;
    }
    {
        static uint8_t buf[64];
        int off = 0;
        if (len > (int)sizeof(buf)) len = (int)sizeof(buf);
        for (off = 0; off < len; ++off) buf[off] = data[off];
        if (HAL_I2C_Master_Transmit(&ctx->handle, bsp_i2c_addr(addr), buf, (uint16_t)len, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
            bsp_i2c_hw_recover(ctx);
            if (HAL_I2C_Master_Transmit(&ctx->handle, bsp_i2c_addr(addr), buf, (uint16_t)len, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
                if (ctx->force_mode == 0) {
                    bsp_i2c_enter_software(ctx);
                    bsp_i2c_write_raw(instance, addr, data, len);
                }
            }
        }
    }
}

/* Read N bytes in one repeated-START transaction (no per-byte register restart). */
int bsp_i2c_read_bytes(const char *instance, int addr, unsigned char *buf, int len)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    int i;
    if (!buf || len <= 0) return 0;
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "", "");
    if (ctx->sw) {
        int ok = 0;
        bsp_i2c_sw_start(ctx);
        if (bsp_i2c_sw_write_byte(ctx, (uint8_t)(bsp_i2c_addr(addr) | 1))) {
            for (i = 0; i < len; ++i) buf[i] = bsp_i2c_sw_read_byte(ctx, i < len - 1 ? 1 : 0);
            ok = 1;
        }
        bsp_i2c_sw_stop(ctx);
        return ok ? len : 0;
    }
    if (HAL_I2C_Master_Receive(&ctx->handle, bsp_i2c_addr(addr), buf, (uint16_t)len, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
        bsp_i2c_hw_recover(ctx);
        if (HAL_I2C_Master_Receive(&ctx->handle, bsp_i2c_addr(addr), buf, (uint16_t)len, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
            if (ctx->force_mode == 0) {
                bsp_i2c_enter_software(ctx);
                return bsp_i2c_read_bytes(instance, addr, buf, len);
            }
            return 0;
        }
    }
    return len;
}

/* Write one 8-bit register address, then read N bytes with a repeated START. */
int bsp_i2c_read_reg_bytes(const char *instance, int addr, int reg, unsigned char *buf, int len)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    int i;
    if (!buf || len <= 0) return 0;
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "", "");
    if (ctx->sw) {
        bsp_i2c_sw_start(ctx);
        if (!bsp_i2c_sw_write_byte(ctx, (uint8_t)bsp_i2c_addr(addr))) {
            bsp_i2c_sw_stop(ctx);
            return 0;
        }
        bsp_i2c_sw_write_byte(ctx, (uint8_t)(reg & 0xFF));
        bsp_i2c_sw_start(ctx);
        if (!bsp_i2c_sw_write_byte(ctx, (uint8_t)(bsp_i2c_addr(addr) | 1))) {
            bsp_i2c_sw_stop(ctx);
            return 0;
        }
        for (i = 0; i < len; ++i) buf[i] = bsp_i2c_sw_read_byte(ctx, i < len - 1 ? 1 : 0);
        bsp_i2c_sw_stop(ctx);
        return len;
    }
    if (HAL_I2C_Mem_Read(&ctx->handle, bsp_i2c_addr(addr), (uint16_t)(reg & 0xFF),
                         I2C_MEMADD_SIZE_8BIT, buf, (uint16_t)len, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
        bsp_i2c_hw_recover(ctx);
        if (HAL_I2C_Mem_Read(&ctx->handle, bsp_i2c_addr(addr), (uint16_t)(reg & 0xFF),
                             I2C_MEMADD_SIZE_8BIT, buf, (uint16_t)len, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
            if (ctx->force_mode == 0) {
                bsp_i2c_enter_software(ctx);
                return bsp_i2c_read_reg_bytes(instance, addr, reg, buf, len);
            }
            return 0;
        }
    }
    return len;
}

/* 无寄存器地址的 I2C 单字节命令（BH1750 / 部分光强传感器） */
static void bsp_i2c_write_cmd(const char *instance, int addr, int cmd)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    uint8_t b = (uint8_t)(cmd & 0xFF);
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "", "");
    if (ctx->sw) {
        bsp_i2c_sw_start(ctx);
        if (bsp_i2c_sw_write_byte(ctx, (uint8_t)bsp_i2c_addr(addr))) {
            bsp_i2c_sw_write_byte(ctx, b);
        }
        bsp_i2c_sw_stop(ctx);
        return;
    }
    if (HAL_I2C_Master_Transmit(&ctx->handle, bsp_i2c_addr(addr), &b, 1, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
        bsp_i2c_hw_recover(ctx);
        if (HAL_I2C_Master_Transmit(&ctx->handle, bsp_i2c_addr(addr), &b, 1, BSP_I2C_TIMEOUT_MS) != HAL_OK && ctx->force_mode == 0) {
            bsp_i2c_enter_software(ctx);
            bsp_i2c_sw_start(ctx);
            if (bsp_i2c_sw_write_byte(ctx, (uint8_t)bsp_i2c_addr(addr))) bsp_i2c_sw_write_byte(ctx, b);
            bsp_i2c_sw_stop(ctx);
        }
    }
}

/* 读取无寄存器地址的 16 位数据（BH1750 光照度原始值） */
static int bsp_i2c_read16(const char *instance, int addr)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    uint8_t hi = 0, lo = 0;
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "", "");
    if (ctx->sw) {
        bsp_i2c_sw_start(ctx);
        if (bsp_i2c_sw_write_byte(ctx, (uint8_t)(bsp_i2c_addr(addr) | 1))) {
            hi = bsp_i2c_sw_read_byte(ctx, 1);
            lo = bsp_i2c_sw_read_byte(ctx, 0);
        }
        bsp_i2c_sw_stop(ctx);
        return ((int)hi << 8) | (int)lo;
    }
    {
        uint8_t buf[2] = {0, 0};
        if (HAL_I2C_Master_Receive(&ctx->handle, bsp_i2c_addr(addr), buf, 2, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
            bsp_i2c_hw_recover(ctx);
            if (HAL_I2C_Master_Receive(&ctx->handle, bsp_i2c_addr(addr), buf, 2, BSP_I2C_TIMEOUT_MS) != HAL_OK) {
                if (ctx->force_mode == 0) {
                    bsp_i2c_enter_software(ctx);
                    return bsp_i2c_read16(instance, addr);
                }
                return 0;
            }
        }
        return ((int)buf[0] << 8) | (int)buf[1];
    }
}

/* ------------------------------------------------------------------------- */
/* SPI                                                                       */
/* ------------------------------------------------------------------------- */
#define BSP_SPI_MAX 2
typedef struct {
    SPI_HandleTypeDef handle;
    int inited;
    char cs[16];
    int has_cs;
} bsp_spi_ctx_t;
static bsp_spi_ctx_t g_spi[BSP_SPI_MAX];

static int bsp_spi_index(const char *instance)
{
    if (instance && strcmp(instance, "SPI2") == 0) return 1;
    return 0;
}

static void bsp_spi_clock(int index)
{
    if (index == 1) {
#ifdef SPI2
        __HAL_RCC_SPI2_CLK_ENABLE();
#endif
    } else {
        __HAL_RCC_SPI1_CLK_ENABLE();
    }
}

void bsp_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs)
{
    int idx = bsp_spi_index(instance);
    bsp_spi_ctx_t *ctx = &g_spi[idx];
    if (ctx->inited) return;
    bsp_spi_clock(idx);
    bsp_gpio_config_af((sck && sck[0]) ? sck : "PA5", GPIO_MODE_AF_PP, GPIO_AF5_SPI1);
    bsp_gpio_config_af((mosi && mosi[0]) ? mosi : "PA7", GPIO_MODE_AF_PP, GPIO_AF5_SPI1);
#if defined(BSP_FAMILY_F1)
    /* STM32F1 的 MISO 必须配置为浮空/上拉输入；配置成 AF_PP 会让主机输出级把 MISO 拉低，SPI 读回全是 0 */
    bsp_gpio_init((miso && miso[0]) ? miso : "PA6", BSP_GPIO_IN_PULLUP);
#else
    bsp_gpio_config_af((miso && miso[0]) ? miso : "PA6", GPIO_MODE_AF_PP, GPIO_AF5_SPI1);
#endif
    if (cs && cs[0]) {
        strncpy(ctx->cs, cs, sizeof(ctx->cs) - 1);
        ctx->cs[sizeof(ctx->cs) - 1] = '\0';
        ctx->has_cs = 1;
        bsp_gpio_init(ctx->cs, BSP_GPIO_OUT_PP);
        bsp_gpio_write(ctx->cs, 1); /* 片选空闲保持高电平，避免多从机同时被选中 */
    }
    ctx->handle.Instance = (idx == 1) ?
#ifdef SPI2
        SPI2
#else
        SPI1
#endif
        : SPI1;
    ctx->handle.Init.Mode = SPI_MODE_MASTER;
    ctx->handle.Init.Direction = SPI_DIRECTION_2LINES;
    ctx->handle.Init.DataSize = SPI_DATASIZE_8BIT;
    ctx->handle.Init.CLKPolarity = SPI_POLARITY_LOW;
    ctx->handle.Init.CLKPhase = SPI_PHASE_1EDGE;
    ctx->handle.Init.NSS = SPI_NSS_SOFT;
    ctx->handle.Init.BaudRatePrescaler = SPI_BAUDRATEPRESCALER_16;
    ctx->handle.Init.FirstBit = SPI_FIRSTBIT_MSB;
    ctx->handle.Init.TIMode = SPI_TIMODE_DISABLE;
    ctx->handle.Init.CRCCalculation = SPI_CRCCALCULATION_DISABLE;
    ctx->handle.Init.CRCPolynomial = 10;
    HAL_SPI_Init(&ctx->handle);
    ctx->inited = 1;
}

uint8_t bsp_spi_transfer(const char *instance, uint8_t value)
{
    int idx = bsp_spi_index(instance);
    bsp_spi_ctx_t *ctx = &g_spi[idx];
    uint8_t rx = 0;
    if (!ctx->inited) bsp_spi_init(instance, "PA5", "PA7", "PA6", "PA4");
    HAL_SPI_TransmitReceive(&ctx->handle, &value, &rx, 1, 100);
    return rx;
}

/* ------------------------------------------------------------------------- */
/* ADC / PWM                                                                 */
/* ------------------------------------------------------------------------- */
static uint32_t bsp_adc_channel(int channel)
{
    switch (channel) {
    case 0: return ADC_CHANNEL_0;
    case 1: return ADC_CHANNEL_1;
    case 2: return ADC_CHANNEL_2;
    case 3: return ADC_CHANNEL_3;
    case 4: return ADC_CHANNEL_4;
    case 5: return ADC_CHANNEL_5;
    case 6: return ADC_CHANNEL_6;
    case 7: return ADC_CHANNEL_7;
    case 8: return ADC_CHANNEL_8;
    case 9: return ADC_CHANNEL_9;
    default: return ADC_CHANNEL_0;
    }
}

int bsp_adc_read(const char *instance, int channel)
{
    static ADC_HandleTypeDef hadc1;
    static int inited = 0;
    ADC_ChannelConfTypeDef cfg;
    (void)instance;
    if (!inited) {
        __HAL_RCC_ADC1_CLK_ENABLE();
        memset(&hadc1, 0, sizeof(hadc1));
        hadc1.Instance = ADC1;
#if defined(BSP_FAMILY_F1)
        hadc1.Init.ScanConvMode = ADC_SCAN_DISABLE;
        hadc1.Init.ContinuousConvMode = DISABLE;
        hadc1.Init.DiscontinuousConvMode = DISABLE;
        hadc1.Init.ExternalTrigConv = ADC_SOFTWARE_START;
        hadc1.Init.DataAlign = ADC_DATAALIGN_RIGHT;
        hadc1.Init.NbrOfConversion = 1;
#else
        hadc1.Init.ClockPrescaler = ADC_CLOCK_SYNC_PCLK_DIV4;
        hadc1.Init.Resolution = ADC_RESOLUTION_12B;
        hadc1.Init.ScanConvMode = DISABLE;
        hadc1.Init.ContinuousConvMode = DISABLE;
        hadc1.Init.DiscontinuousConvMode = DISABLE;
        hadc1.Init.ExternalTrigConvEdge = ADC_EXTERNALTRIGCONVEDGE_NONE;
        hadc1.Init.ExternalTrigConv = ADC_SOFTWARE_START;
        hadc1.Init.DataAlign = ADC_DATAALIGN_RIGHT;
        hadc1.Init.NbrOfConversion = 1;
        hadc1.Init.DMAContinuousRequests = DISABLE;
        hadc1.Init.EOCSelection = ADC_EOC_SINGLE_CONV;
#endif
        if (HAL_ADC_Init(&hadc1) != HAL_OK) return 0;
        inited = 1;
    }
    memset(&cfg, 0, sizeof(cfg));
    cfg.Channel = bsp_adc_channel(channel);
#if defined(BSP_FAMILY_F1)
    cfg.Rank = ADC_REGULAR_RANK_1;
    cfg.SamplingTime = ADC_SAMPLETIME_55CYCLES_5;
#else
    cfg.Rank = 1;
    cfg.SamplingTime = ADC_SAMPLETIME_56CYCLES;
#endif
    if (HAL_ADC_ConfigChannel(&hadc1, &cfg) != HAL_OK) return 0;
    HAL_ADC_Start(&hadc1);
    if (HAL_ADC_PollForConversion(&hadc1, 10) == HAL_OK) {
        int v = (int)HAL_ADC_GetValue(&hadc1);
        HAL_ADC_Stop(&hadc1);
        return v;
    }
    HAL_ADC_Stop(&hadc1);
    return 0;
}

static TIM_TypeDef *bsp_tim_instance(const char *timer)
{
    if (timer && strcmp(timer, "TIM2") == 0) {
#ifdef TIM2
        return TIM2;
#else
        return TIM3;
#endif
    }
    if (timer && strcmp(timer, "TIM4") == 0) {
#ifdef TIM4
        return TIM4;
#else
        return TIM3;
#endif
    }
    if (timer && strcmp(timer, "TIM1") == 0) return TIM1;
    return TIM3;
}

static void bsp_tim_clock(const char *timer)
{
    if (timer && strcmp(timer, "TIM2") == 0) {
#ifdef TIM2
        __HAL_RCC_TIM2_CLK_ENABLE();
#endif
    } else if (timer && strcmp(timer, "TIM4") == 0) {
#ifdef TIM4
        __HAL_RCC_TIM4_CLK_ENABLE();
#endif
    } else if (timer && strcmp(timer, "TIM1") == 0) {
        __HAL_RCC_TIM1_CLK_ENABLE();
    } else {
        __HAL_RCC_TIM3_CLK_ENABLE();
    }
}

static uint32_t bsp_tim_clock_hz(const char *timer)
{
#if defined(BSP_FAMILY_F4)
    uint32_t pclk, ppre;
    int is_apb2 = timer && (strcmp(timer, "TIM1") == 0 || strcmp(timer, "TIM8") == 0 ||
                            strcmp(timer, "TIM9") == 0 || strcmp(timer, "TIM10") == 0 || strcmp(timer, "TIM11") == 0);
    pclk = is_apb2 ? HAL_RCC_GetPCLK2Freq() : HAL_RCC_GetPCLK1Freq();
    ppre = is_apb2 ? (RCC->CFGR & RCC_CFGR_PPRE2) : (RCC->CFGR & RCC_CFGR_PPRE1);
    if (ppre == 0) return pclk;
    return pclk * 2u;
#else
    (void)timer;
    return 72000000u;
#endif
}

static TIM_HandleTypeDef bsp_pwm_htim[4];
static int bsp_pwm_inited[4] = {0, 0, 0, 0};

static int bsp_pwm_idx(const char *timer)
{
    if (timer && strcmp(timer, "TIM1") == 0) return 0;
    if (timer && strcmp(timer, "TIM2") == 0) return 1;
    if (timer && strcmp(timer, "TIM3") == 0) return 2;
    return 3;
}

static uint32_t bsp_pwm_channel(const char *channel)
{
    if (channel && strcmp(channel, "CH2") == 0) return TIM_CHANNEL_2;
    if (channel && strcmp(channel, "CH3") == 0) return TIM_CHANNEL_3;
    if (channel && strcmp(channel, "CH4") == 0) return TIM_CHANNEL_4;
    return TIM_CHANNEL_1;
}

void bsp_pwm_output(const char *timer, const char *channel, const char *pin, int hz, int duty)
{
    int idx = bsp_pwm_idx(timer);
    uint32_t pulse;
    uint32_t period;
    uint32_t tclk = bsp_tim_clock_hz(timer);
    uint32_t psc = tclk / 1000000u;
    uint8_t af = 0;
#if defined(BSP_FAMILY_F4)
    af = GPIO_AF2_TIM3;
#endif
    if (psc == 0) psc = 1;
    if (hz <= 0) hz = 1000;
    if (duty < 0) duty = 0;
    if (duty > 100) duty = 100;
#if defined(BSP_FAMILY_F4)
    if (timer && strcmp(timer, "TIM1") == 0) af = GPIO_AF1_TIM1;
    else if (timer && strcmp(timer, "TIM2") == 0) af = GPIO_AF1_TIM2;
#endif
    bsp_gpio_config_af(pin, GPIO_MODE_AF_PP, af);
    bsp_tim_clock(timer);
    {
        int was_inited = bsp_pwm_inited[idx];
        if (!was_inited) {
            memset(&bsp_pwm_htim[idx], 0, sizeof(bsp_pwm_htim[idx]));
            bsp_pwm_htim[idx].Instance = bsp_tim_instance(timer);
            bsp_pwm_htim[idx].Init.Prescaler = psc - 1u;
            bsp_pwm_htim[idx].Init.CounterMode = TIM_COUNTERMODE_UP;
            bsp_pwm_htim[idx].Init.ClockDivision = TIM_CLOCKDIVISION_DIV1;
            bsp_pwm_htim[idx].Init.RepetitionCounter = 0;
            bsp_pwm_htim[idx].Init.AutoReloadPreload = TIM_AUTORELOAD_PRELOAD_ENABLE;
            bsp_pwm_inited[idx] = 1;
        }
        period = (uint32_t)(1000000u / (uint32_t)hz);
        if (period == 0) period = 1;
        if (period > 65535u) period = 65535u;
        pulse = (uint32_t)(((period) * (uint32_t)duty) / 100u);
        if (!was_inited || bsp_pwm_htim[idx].Init.Period != period - 1u) {
            bsp_pwm_htim[idx].Init.Period = period - 1u;
            bsp_pwm_htim[idx].Init.Prescaler = psc - 1u;
            if (HAL_TIM_PWM_Init(&bsp_pwm_htim[idx]) != HAL_OK) return;
        }
    }
    {
        TIM_OC_InitTypeDef oc;
        uint32_t oc_chan = bsp_pwm_channel(channel);
        __HAL_TIM_SET_PRESCALER(&bsp_pwm_htim[idx], psc - 1u);
        __HAL_TIM_SET_AUTORELOAD(&bsp_pwm_htim[idx], period - 1u);
        __HAL_TIM_SET_COMPARE(&bsp_pwm_htim[idx], oc_chan, pulse);
        memset(&oc, 0, sizeof(oc));
        oc.OCMode = TIM_OCMODE_PWM1;
        oc.Pulse = pulse;
        oc.OCPolarity = TIM_OCPOLARITY_HIGH;
        oc.OCFastMode = TIM_OCFAST_DISABLE;
        HAL_TIM_PWM_ConfigChannel(&bsp_pwm_htim[idx], &oc, oc_chan);
        HAL_TIM_PWM_Start(&bsp_pwm_htim[idx], oc_chan);
    }
}

void bsp_pwm_update(const char *timer, const char *channel, const char *pin, int hz, int duty)
{
    bsp_pwm_output(timer, channel, pin, hz, duty);
}

void bsp_pwm_stop(const char *timer, const char *channel)
{
    int idx = bsp_pwm_idx(timer);
    uint32_t oc_chan = bsp_pwm_channel(channel);
    if (!bsp_pwm_inited[idx]) return;
    HAL_TIM_PWM_Stop(&bsp_pwm_htim[idx], oc_chan);
    __HAL_TIM_SET_COMPARE(&bsp_pwm_htim[idx], oc_chan, 0);
}

/* ------------------------------------------------------------------------- */
/* BLDC / PMSM hardware backend: 3-phase complementary PWM, ESC PWM, encoder */
/* ------------------------------------------------------------------------- */
static TIM_HandleTypeDef g_bldc_htim;
static int g_bldc_active = 0;
static uint32_t g_bldc_arr = 3600u;
void bsp_bldc_hal_bridge_stop(const char *timer, int brake);

static uint8_t bsp_bldc_timer_af(const char *timer)
{
#if defined(BSP_FAMILY_F4)
    if (timer && strcmp(timer, "TIM1") == 0) return GPIO_AF1_TIM1;
    if (timer && strcmp(timer, "TIM2") == 0) return GPIO_AF1_TIM2;
    if (timer && strcmp(timer, "TIM3") == 0) return GPIO_AF2_TIM3;
    if (timer && strcmp(timer, "TIM4") == 0) return GPIO_AF2_TIM4;
#else
    (void)timer;
#endif
    return 0;
}

static void bsp_bldc_tim_oc_init(TIM_HandleTypeDef *h, uint32_t channel, uint32_t pulse)
{
    TIM_OC_InitTypeDef oc;
    memset(&oc, 0, sizeof(oc));
    oc.OCMode = TIM_OCMODE_PWM1;
    oc.Pulse = pulse;
    oc.OCPolarity = TIM_OCPOLARITY_HIGH;
    oc.OCNPolarity = TIM_OCPOLARITY_HIGH;
    oc.OCFastMode = TIM_OCFAST_DISABLE;
    oc.OCIdleState = TIM_OCIDLESTATE_RESET;
    oc.OCNIdleState = TIM_OCNIDLESTATE_RESET;
    HAL_TIM_PWM_ConfigChannel(h, &oc, channel);
}

void bsp_bldc_hal_bridge_init(const char *timer,
                              const char *uh, const char *ul,
                              const char *vh, const char *vl,
                              const char *wh, const char *wl,
                              int pwm_hz, int deadtime_ns)
{
    uint32_t tclk, total, psc = 0, arr, dt_ticks;
    uint8_t af;
    TIM_BreakDeadTimeConfigTypeDef bd;
    g_bldc_active = 0;
    if (!timer || strcmp(timer, "TIM1") != 0) return;
    if (pwm_hz < 1000) pwm_hz = 1000;
    if (pwm_hz > 60000) pwm_hz = 60000;
    if (deadtime_ns < 0) deadtime_ns = 0;
    if (deadtime_ns > 10000) deadtime_ns = 10000;
    af = bsp_bldc_timer_af("TIM1");
    bsp_gpio_config_af(uh, GPIO_MODE_AF_PP, af);
    bsp_gpio_config_af(ul, GPIO_MODE_AF_PP, af);
    bsp_gpio_config_af(vh, GPIO_MODE_AF_PP, af);
    bsp_gpio_config_af(vl, GPIO_MODE_AF_PP, af);
    bsp_gpio_config_af(wh, GPIO_MODE_AF_PP, af);
    bsp_gpio_config_af(wl, GPIO_MODE_AF_PP, af);
    bsp_tim_clock("TIM1");
    tclk = bsp_tim_clock_hz("TIM1");
    if (tclk == 0u) tclk = 72000000u;
    total = tclk / (uint32_t)pwm_hz;
    if (total < 100u) total = 100u;
    while (psc < 65535u && total / (psc + 1u) > 60000u) psc++;
    arr = total / (psc + 1u);
    if (arr < 2u) arr = 2u;

    memset(&g_bldc_htim, 0, sizeof(g_bldc_htim));
    g_bldc_htim.Instance = TIM1;
    g_bldc_htim.Init.Prescaler = psc;
    g_bldc_htim.Init.CounterMode = TIM_COUNTERMODE_UP;
    g_bldc_htim.Init.Period = arr;
    g_bldc_htim.Init.ClockDivision = TIM_CLOCKDIVISION_DIV1;
    g_bldc_htim.Init.RepetitionCounter = 0;
    g_bldc_htim.Init.AutoReloadPreload = TIM_AUTORELOAD_PRELOAD_ENABLE;
    if (HAL_TIM_PWM_Init(&g_bldc_htim) != HAL_OK) return;
    bsp_bldc_tim_oc_init(&g_bldc_htim, TIM_CHANNEL_1, 0);
    bsp_bldc_tim_oc_init(&g_bldc_htim, TIM_CHANNEL_2, 0);
    bsp_bldc_tim_oc_init(&g_bldc_htim, TIM_CHANNEL_3, 0);

    dt_ticks = ((uint32_t)deadtime_ns * (tclk / 1000000u)) / 1000u;
    if (dt_ticks > 127u) dt_ticks = 127u;
    memset(&bd, 0, sizeof(bd));
    bd.OffStateRunMode = TIM_OSSR_ENABLE;
    bd.OffStateIDLEMode = TIM_OSSI_ENABLE;
    bd.LockLevel = TIM_LOCKLEVEL_OFF;
    bd.DeadTime = (uint8_t)dt_ticks;
    bd.BreakState = TIM_BREAK_DISABLE;
    bd.BreakPolarity = TIM_BREAKPOLARITY_HIGH;
    bd.AutomaticOutput = TIM_AUTOMATICOUTPUT_ENABLE;
    HAL_TIMEx_ConfigBreakDeadTime(&g_bldc_htim, &bd);

    HAL_TIM_PWM_Start(&g_bldc_htim, TIM_CHANNEL_1);
    HAL_TIMEx_PWMN_Start(&g_bldc_htim, TIM_CHANNEL_1);
    HAL_TIM_PWM_Start(&g_bldc_htim, TIM_CHANNEL_2);
    HAL_TIMEx_PWMN_Start(&g_bldc_htim, TIM_CHANNEL_2);
    HAL_TIM_PWM_Start(&g_bldc_htim, TIM_CHANNEL_3);
    HAL_TIMEx_PWMN_Start(&g_bldc_htim, TIM_CHANNEL_3);
    g_bldc_arr = arr;
    g_bldc_active = 1;
    bsp_bldc_hal_bridge_stop("TIM1", 0);
}

void bsp_bldc_hal_bridge_set(const char *timer, int du, int dv, int dw, int mask)
{
    int duty[3];
    int i;
    uint32_t ch;
    if (!g_bldc_active || !timer || strcmp(timer, "TIM1") != 0) return;
    duty[0] = du;
    duty[1] = dv;
    duty[2] = dw;
    for (i = 0; i < 3; ++i) {
        uint32_t ccr;
        uint32_t cc_bits;
        if (duty[i] < 0) duty[i] = 0;
        if (duty[i] > 1000) duty[i] = 1000;
        ch = (i == 0) ? TIM_CHANNEL_1 : (i == 1) ? TIM_CHANNEL_2 : TIM_CHANNEL_3;
        ccr = ((uint32_t)duty[i] * (g_bldc_arr + 1u)) / 1000u;
        __HAL_TIM_SET_COMPARE(&g_bldc_htim, ch, ccr);
        /* CCxE = bit(4*i), CCxNE = bit(4*i+2) */
        cc_bits = (1u << (4 * i)) | (1u << (4 * i + 2));
        if (mask & (1 << i)) {
            TIM1->CCER |= cc_bits;
        } else {
            TIM1->CCER &= ~cc_bits;
        }
    }
}

void bsp_bldc_hal_bridge_stop(const char *timer, int brake)
{
    uint32_t all_bits = 0x0555u; /* CH1/2/3 E+NE: bits 0,2,4,6,8,10 */
    if (!g_bldc_active || !timer || strcmp(timer, "TIM1") != 0) return;
    if (brake) {
        /* 下桥臂常开：占空比 0%，三相全部使能 */
        __HAL_TIM_SET_COMPARE(&g_bldc_htim, TIM_CHANNEL_1, 0);
        __HAL_TIM_SET_COMPARE(&g_bldc_htim, TIM_CHANNEL_2, 0);
        __HAL_TIM_SET_COMPARE(&g_bldc_htim, TIM_CHANNEL_3, 0);
        TIM1->CCER |= all_bits;
    } else {
        TIM1->CCER &= ~all_bits;
    }
}

/* 航模电调 PWM：TIM2/3/4 独立句柄，1us 分辨率，50~400Hz */
static TIM_HandleTypeDef g_bldc_esc_htim[4];
static int g_bldc_esc_inited[4] = {0, 0, 0, 0};
static uint32_t g_bldc_esc_chan[4] = {0, 0, 0, 0};
static int g_bldc_esc_hz[4] = {0, 0, 0, 0};
static char g_bldc_esc_pin[4][8];

static int bsp_bldc_timer_idx(const char *timer)
{
    if (!timer) return -1;
    if (strcmp(timer, "TIM1") == 0) return 0;
    if (strcmp(timer, "TIM2") == 0) return 1;
    if (strcmp(timer, "TIM3") == 0) return 2;
    if (strcmp(timer, "TIM4") == 0) return 3;
    return -1;
}

static uint32_t bsp_bldc_channel_bit(const char *channel)
{
    if (!channel) return TIM_CHANNEL_1;
    if (strstr(channel, "2")) return TIM_CHANNEL_2;
    if (strstr(channel, "3")) return TIM_CHANNEL_3;
    if (strstr(channel, "4")) return TIM_CHANNEL_4;
    return TIM_CHANNEL_1;
}

void bsp_bldc_hal_esc_write(const char *timer, const char *channel, const char *pin,
                            int hz, int pulse_us)
{
    int idx;
    uint32_t tclk, psc, arr, oc_chan;
    uint8_t af;
    TIM_HandleTypeDef *h;
    idx = bsp_bldc_timer_idx(timer);
    if (idx < 0 || idx == 0) return; /* TIM1 保留给三相桥 */
    if (hz < 50) hz = 50;
    if (hz > 400) hz = 400;
    if (pulse_us < 1000) pulse_us = 1000;
    if (pulse_us > 2000) pulse_us = 2000;
    af = bsp_bldc_timer_af(timer);
    bsp_gpio_config_af(pin, GPIO_MODE_AF_PP, af);
    bsp_tim_clock(timer);
    tclk = bsp_tim_clock_hz(timer);
    if (tclk == 0u) tclk = 72000000u;
    psc = tclk / 1000000u;
    if (psc == 0u) psc = 1u;
    arr = 1000000u / (uint32_t)hz;
    if (arr < 2001u) arr = 2001u;
    if (arr > 60000u) arr = 60000u;
    oc_chan = bsp_bldc_channel_bit(channel);
    h = &g_bldc_esc_htim[idx];
    if (g_bldc_esc_inited[idx] && g_bldc_esc_chan[idx] == oc_chan &&
        g_bldc_esc_hz[idx] == hz && pin && strcmp(g_bldc_esc_pin[idx], pin) == 0) {
        __HAL_TIM_SET_COMPARE(h, oc_chan, (uint32_t)pulse_us);
        return;
    }
    g_bldc_esc_inited[idx] = 0;
    memset(h, 0, sizeof(*h));
    h->Instance = bsp_tim_instance(timer);
    h->Init.Prescaler = psc - 1u;
    h->Init.CounterMode = TIM_COUNTERMODE_UP;
    h->Init.Period = arr - 1u;
    h->Init.ClockDivision = TIM_CLOCKDIVISION_DIV1;
    h->Init.RepetitionCounter = 0;
    h->Init.AutoReloadPreload = TIM_AUTORELOAD_PRELOAD_ENABLE;
    if (HAL_TIM_PWM_Init(h) != HAL_OK) return;
    bsp_bldc_tim_oc_init(h, oc_chan, (uint32_t)pulse_us);
    HAL_TIM_PWM_Start(h, oc_chan);
    __HAL_TIM_SET_COMPARE(h, oc_chan, (uint32_t)pulse_us);
    g_bldc_esc_chan[idx] = oc_chan;
    g_bldc_esc_hz[idx] = hz;
    memset(g_bldc_esc_pin[idx], 0, sizeof(g_bldc_esc_pin[idx]));
    if (pin) strncpy(g_bldc_esc_pin[idx], pin, sizeof(g_bldc_esc_pin[idx]) - 1);
    g_bldc_esc_inited[idx] = 1;
}

/* AB 正交编码器：TIM2/TIM3/TIM4 编码器模式 TI12 */
static TIM_HandleTypeDef g_bldc_enc_htim[4];
static int g_bldc_enc_inited[4] = {0, 0, 0, 0};

static int bsp_bldc_enc_idx(const char *timer)
{
    if (!timer) return -1;
    if (strcmp(timer, "TIM2") == 0) return 1;
    if (strcmp(timer, "TIM3") == 0) return 2;
    if (strcmp(timer, "TIM4") == 0) return 3;
    return -1;
}

static void bsp_bldc_encoder_pin_init(const char *pin_name, const char *timer)
{
    bsp_pin_ref_t p;
    GPIO_InitTypeDef gi;
    uint8_t af = bsp_bldc_timer_af(timer);
    if (!bsp_parse_pin(pin_name, &p)) return;
    bsp_gpio_clock_enable(p.index);
    memset(&gi, 0, sizeof(gi));
    gi.Pin = p.pin;
    gi.Pull = GPIO_PULLUP;
    gi.Speed = GPIO_SPEED_FREQ_HIGH;
#if defined(BSP_FAMILY_F4)
    gi.Mode = GPIO_MODE_AF_PP;
    gi.Alternate = af;
#else
    (void)af;
    gi.Mode = GPIO_MODE_INPUT;
#endif
    HAL_GPIO_Init(p.port, &gi);
}

int bsp_bldc_hal_encoder_init(const char *timer, const char *a_pin, const char *b_pin)
{
    int idx = bsp_bldc_enc_idx(timer);
    TIM_HandleTypeDef *h;
    TIM_Encoder_InitTypeDef enc;
    if (idx < 0) return 0;
    bsp_bldc_encoder_pin_init(a_pin, timer);
    bsp_bldc_encoder_pin_init(b_pin, timer);
    bsp_tim_clock(timer);
    h = &g_bldc_enc_htim[idx];
    memset(h, 0, sizeof(*h));
    h->Instance = bsp_tim_instance(timer);
    h->Init.Prescaler = 0;
    h->Init.CounterMode = TIM_COUNTERMODE_UP;
    h->Init.Period = 0xFFFFu;
    h->Init.ClockDivision = TIM_CLOCKDIVISION_DIV1;
    h->Init.RepetitionCounter = 0;
    h->Init.AutoReloadPreload = TIM_AUTORELOAD_PRELOAD_ENABLE;
    memset(&enc, 0, sizeof(enc));
    enc.EncoderMode = TIM_ENCODERMODE_TI12;
    enc.IC1Polarity = TIM_ICPOLARITY_RISING;
    enc.IC1Selection = TIM_ICSELECTION_DIRECTTI;
    enc.IC1Prescaler = TIM_ICPSC_DIV1;
    enc.IC1Filter = 0;
    enc.IC2Polarity = TIM_ICPOLARITY_RISING;
    enc.IC2Selection = TIM_ICSELECTION_DIRECTTI;
    enc.IC2Prescaler = TIM_ICPSC_DIV1;
    enc.IC2Filter = 0;
    if (HAL_TIM_Encoder_Init(h, &enc) != HAL_OK) return 0;
    HAL_TIM_Encoder_Start(h, TIM_CHANNEL_1);
    HAL_TIM_Encoder_Start(h, TIM_CHANNEL_2);
    __HAL_TIM_SET_COUNTER(h, 0);
    g_bldc_enc_inited[idx] = 1;
    return 1;
}

int bsp_bldc_hal_encoder_read(const char *timer)
{
    int idx = bsp_bldc_enc_idx(timer);
    if (idx < 0 || !g_bldc_enc_inited[idx]) return 0;
    return (int)(int16_t)__HAL_TIM_GET_COUNTER(&g_bldc_enc_htim[idx]);
}

/* 微秒时基：DWT CYCCNT -> 32 位微秒累加器 */
uint32_t bsp_bldc_hal_micros(void)
{
    static uint32_t last_cyc = 0;
    static uint32_t acc_us = 0;
    uint32_t cyc, delta, per_us;
#if defined(DWT) && defined(CoreDebug)
    if ((CoreDebug->DEMCR & CoreDebug_DEMCR_TRCENA_Msk) == 0u) {
        CoreDebug->DEMCR |= CoreDebug_DEMCR_TRCENA_Msk;
    }
    if ((DWT->CTRL & DWT_CTRL_CYCCNTENA_Msk) == 0u) {
        DWT->CTRL |= DWT_CTRL_CYCCNTENA_Msk;
    }
    cyc = DWT->CYCCNT;
    per_us = SystemCoreClock / 1000000u;
    if (per_us == 0u) per_us = 72u;
    if (last_cyc == 0u) {
        last_cyc = cyc;
        return acc_us;
    }
    delta = cyc - last_cyc;
    last_cyc = cyc;
    acc_us += delta / per_us;
    return acc_us;
#else
    return HAL_GetTick() * 1000u;
#endif
}

/* ------------------------------------------------------------------------- */
/* Four-wheel car driver: 4x TIM3 PWM + 8x direction GPIO + enable           */
/* ------------------------------------------------------------------------- */
static char g_car_pwm[4][8];
static char g_car_in1[4][8];
static char g_car_in2[4][8];
static char g_car_en[8];
static TIM_HandleTypeDef g_car_htim;
static int g_car_inited = 0;
static int g_car_ver = 0;

void bsp_car_init(const char *pwm1, const char *pwm2, const char *pwm3, const char *pwm4,
                  const char *in1_1, const char *in2_1, const char *in1_2, const char *in2_2,
                  const char *in1_3, const char *in2_3, const char *in1_4, const char *in2_4,
                  const char *en, int hz)
{
    const char *pwms[4] = {pwm1, pwm2, pwm3, pwm4};
    const char *in1s[4] = {in1_1, in1_2, in1_3, in1_4};
    const char *in2s[4] = {in2_1, in2_2, in2_3, in2_4};
    uint32_t tclk = bsp_tim_clock_hz("TIM3");
    uint32_t psc = tclk / 1000000u;
    uint32_t period;
    uint8_t af = 0;
    int i;
#if defined(BSP_FAMILY_F4)
    af = GPIO_AF2_TIM3;
#endif
    if (psc == 0) psc = 1;
    if (hz <= 0) hz = 1000;
    period = 1000000u / (uint32_t)hz;
    if (period == 0) period = 1;
    if (period > 65535u) period = 65535u;

    for (i = 0; i < 4; ++i) {
        bsp_pin_copy(g_car_pwm[i], sizeof(g_car_pwm[i]), pwms[i]);
        bsp_pin_copy(g_car_in1[i], sizeof(g_car_in1[i]), in1s[i]);
        bsp_pin_copy(g_car_in2[i], sizeof(g_car_in2[i]), in2s[i]);
        bsp_gpio_init(g_car_in1[i], BSP_GPIO_OUT_PP);
        bsp_gpio_write(g_car_in1[i], 0);
        bsp_gpio_init(g_car_in2[i], BSP_GPIO_OUT_PP);
        bsp_gpio_write(g_car_in2[i], 0);
        bsp_gpio_config_af(g_car_pwm[i], GPIO_MODE_AF_PP, af);
    }
    bsp_pin_copy(g_car_en, sizeof(g_car_en), en);
    if (g_car_en[0]) {
        bsp_gpio_init(g_car_en, BSP_GPIO_OUT_PP);
        bsp_gpio_write(g_car_en, 1);
    }

    bsp_tim_clock("TIM3");
    memset(&g_car_htim, 0, sizeof(g_car_htim));
    g_car_htim.Instance = TIM3;
    g_car_htim.Init.Prescaler = psc - 1u;
    g_car_htim.Init.CounterMode = TIM_COUNTERMODE_UP;
    g_car_htim.Init.Period = period - 1u;
    g_car_htim.Init.ClockDivision = TIM_CLOCKDIVISION_DIV1;
    g_car_htim.Init.RepetitionCounter = 0;
    g_car_htim.Init.AutoReloadPreload = TIM_AUTORELOAD_PRELOAD_ENABLE;
    if (HAL_TIM_PWM_Init(&g_car_htim) != HAL_OK) return;
    for (i = 0; i < 4; ++i) {
        TIM_OC_InitTypeDef oc;
        uint32_t ch = (i == 0) ? TIM_CHANNEL_1 : (i == 1) ? TIM_CHANNEL_2 : (i == 2) ? TIM_CHANNEL_3 : TIM_CHANNEL_4;
        memset(&oc, 0, sizeof(oc));
        oc.OCMode = TIM_OCMODE_PWM1;
        oc.Pulse = 0;
        oc.OCPolarity = TIM_OCPOLARITY_HIGH;
        oc.OCFastMode = TIM_OCFAST_DISABLE;
        HAL_TIM_PWM_ConfigChannel(&g_car_htim, &oc, ch);
        HAL_TIM_PWM_Start(&g_car_htim, ch);
    }
    g_car_ver = 0;
    g_car_inited = 1;
}

void bsp_car_set_motor(int motor, int speed)
{
    uint32_t ch;
    uint32_t pwm;
    uint32_t arr;
    if (!g_car_inited || motor < 0 || motor > 3) return;
    if (speed > 1000) speed = 1000;
    if (speed < -1000) speed = -1000;
    ch = (motor == 0) ? TIM_CHANNEL_1 : (motor == 1) ? TIM_CHANNEL_2 : (motor == 2) ? TIM_CHANNEL_3 : TIM_CHANNEL_4;
    if (speed == 0) {
        bsp_gpio_write(g_car_in1[motor], 0);
        bsp_gpio_write(g_car_in2[motor], 0);
        __HAL_TIM_SET_COMPARE(&g_car_htim, ch, 0);
        return;
    }
    if (speed > 0) {
        pwm = (uint32_t)speed;
        bsp_gpio_write(g_car_in1[motor], 1);
        bsp_gpio_write(g_car_in2[motor], 0);
    } else {
        pwm = (uint32_t)(-speed);
        bsp_gpio_write(g_car_in1[motor], 0);
        bsp_gpio_write(g_car_in2[motor], 1);
    }
    arr = __HAL_TIM_GET_AUTORELOAD(&g_car_htim);
    if (pwm > arr) pwm = arr;
    __HAL_TIM_SET_COMPARE(&g_car_htim, ch, pwm);
}

void bsp_car_move(int action, int speed)
{
    switch (action) {
    case 1: /* forward: right side reversed, left side forward */
        bsp_car_set_motor(0, -speed);
        bsp_car_set_motor(1, -speed);
        bsp_car_set_motor(2, speed);
        bsp_car_set_motor(3, speed);
        break;
    case 2: /* backward */
        bsp_car_set_motor(0, speed);
        bsp_car_set_motor(1, speed);
        bsp_car_set_motor(2, -speed);
        bsp_car_set_motor(3, -speed);
        break;
    case 3: /* left */
        bsp_car_set_motor(0, -speed);
        bsp_car_set_motor(1, -speed);
        bsp_car_set_motor(2, -speed);
        bsp_car_set_motor(3, -speed);
        break;
    case 4: /* right */
        bsp_car_set_motor(0, speed);
        bsp_car_set_motor(1, speed);
        bsp_car_set_motor(2, speed);
        bsp_car_set_motor(3, speed);
        break;
    default: /* stop */
        bsp_car_set_motor(0, 0);
        bsp_car_set_motor(1, 0);
        bsp_car_set_motor(2, 0);
        bsp_car_set_motor(3, 0);
        break;
    }
}

void bsp_car_flash_led(const char *pin, int times, int ms)
{
    int i;
    if (!pin || !pin[0]) return;
    if (times < 0) times = 0;
    if (ms <= 0) ms = 150;
    for (i = 0; i < times; ++i) {
        bsp_gpio_write(pin, 1);
        bsp_delay_ms((unsigned)ms);
        bsp_gpio_write(pin, 0);
        bsp_delay_ms((unsigned)ms);
    }
}

void bsp_car_avoidance(int distance_cm, int threshold, int forward_speed, int backward_speed, const char *led_pin)
{
    if (distance_cm > 0 && distance_cm < threshold) {
        bsp_car_move(0, 0);
        bsp_delay_ms(2000);
        bsp_car_move(2, backward_speed);
        bsp_delay_ms(500);
        return;
    }
    bsp_car_move(1, forward_speed);
    bsp_delay_ms(500);
    switch (g_car_ver) {
    case 0:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 1);
        bsp_car_move(1, forward_speed);
        bsp_delay_ms(500);
        g_car_ver = 1;
        break;
    case 1:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 0);
        bsp_car_move(3, forward_speed);
        bsp_delay_ms(500);
        g_car_ver = 2;
        break;
    case 2:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 1);
        bsp_car_move(1, forward_speed);
        bsp_delay_ms(500);
        g_car_ver = 3;
        break;
    case 3:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 0);
        bsp_car_move(4, forward_speed);
        bsp_delay_ms(500);
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 1);
        bsp_delay_ms(500);
        g_car_ver = 4;
        break;
    case 4:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 0);
        bsp_car_move(1, forward_speed);
        bsp_delay_ms(500);
        g_car_ver = 5;
        break;
    case 5:
        if (led_pin && led_pin[0]) bsp_gpio_write(led_pin, 1);
        bsp_car_move(3, forward_speed);
        bsp_delay_ms(500);
        g_car_ver = 0;
        break;
    default:
        g_car_ver = 0;
        break;
    }
}

/* ------------------------------------------------------------------------- */
/* Signal & measurement: DDS arbitrary waveform, oscilloscope, power meter   */
/* ------------------------------------------------------------------------- */

static const int16_t bsp_sin_tab[65] = {
    0, 3212, 6393, 9512, 12540, 15447, 18205, 20788, 23170, 25330, 27245, 28905, 30273, 31357, 32138, 32610,
    32767, 32610, 32138, 31357, 30273, 28905, 27245, 25330, 23170, 20788, 18205, 15447, 12540, 9512, 6393, 3212,
    0, -3212, -6393, -9512, -12540, -15447, -18205, -20788, -23170, -25330, -27245, -28905, -30273, -31357, -32138, -32610,
    -32767, -32610, -32138, -31357, -30273, -28905, -27245, -25330, -23170, -20788, -18205, -15447, -12540, -9512, -6393, -3212, 0
};

static int32_t bsp_sin_phase(uint32_t phase)
{
    uint32_t idx = phase >> 26;
    int32_t frac = (int32_t)((phase >> 10) & 0xFFFFu);
    int32_t a = bsp_sin_tab[idx];
    int32_t b = bsp_sin_tab[idx + 1];
    return a + ((b - a) * frac) / 65536;
}

static int32_t bsp_cos_phase(uint32_t phase)
{
    return bsp_sin_phase(phase + 0x40000000u);
}

static uint32_t bsp_isqrt64(uint64_t x)
{
    uint64_t res = 0;
    uint64_t bit = 1ULL << 62;
    while (bit > x) bit >>= 2;
    while (bit) {
        if (x >= res + bit) {
            x -= res + bit;
            res = (res >> 1) + bit;
        } else {
            res >>= 1;
        }
        bit >>= 2;
    }
    return (uint32_t)res;
}

static int bsp_wave_on = 0;
static int bsp_wave_idx = 2;
static uint32_t bsp_wave_oc = TIM_CHANNEL_1;
static uint32_t bsp_wave_period = 50;
static uint32_t bsp_wave_phase = 0;
static uint32_t bsp_wave_step = 0;
static int bsp_wave_kind = 0;
static int bsp_wave_harm = 5;
static int bsp_wave_amp = 80;
static int bsp_wave_bias = 50;
static int bsp_wave_carrier = 20000;
static int bsp_wave_fcos[16];
static int bsp_wave_fsin[16];

static int32_t bsp_wave_sample(uint32_t phase)
{
    int64_t val = 0;
    int n;
    if (bsp_wave_kind == 0) {
        val = bsp_sin_phase(phase);
    } else if (bsp_wave_kind == 1) {
        val = bsp_cos_phase(phase);
    } else if (bsp_wave_kind == 2) {
        val = (phase < 0x80000000u) ? 32767 : -32767;
    } else if (bsp_wave_kind == 3) {
        if (phase < 0x40000000u) val = (int32_t)(phase >> 15);
        else if (phase < 0x80000000u) val = (int32_t)((0x80000000u - phase) >> 15);
        else if (phase < 0xC0000000u) val = -(int32_t)((phase - 0x80000000u) >> 15);
        else val = -(int32_t)((0xFFFFFFFFu - phase) >> 15);
    } else if (bsp_wave_kind == 4) {
        val = (int32_t)(phase >> 16) - 32767;
    } else if (bsp_wave_kind == 5) {
        for (n = 1; n <= bsp_wave_harm; n += 2) {
            int32_t s = bsp_sin_phase((uint32_t)n * phase);
            val += (int64_t)(41721L / n) * s / 32767;
        }
        if (val > 32767) val = 32767;
        if (val < -32767) val = -32767;
    } else if (bsp_wave_kind == 6) {
        for (n = 1; n <= bsp_wave_harm; n += 2) {
            int32_t c = 26554 / (n * n);
            int32_t s;
            if (((n - 1) / 2) & 1) c = -c;
            s = bsp_sin_phase((uint32_t)n * phase);
            val += (int64_t)c * s / 32767;
        }
        if (val > 32767) val = 32767;
        if (val < -32767) val = -32767;
    } else if (bsp_wave_kind == 7) {
        for (n = 1; n <= bsp_wave_harm; n++) {
            int32_t c = 20860 / n;
            int32_t s;
            if ((n & 1) == 0) c = -c;
            s = bsp_sin_phase((uint32_t)n * phase);
            val += (int64_t)c * s / 32767;
        }
        if (val > 32767) val = 32767;
        if (val < -32767) val = -32767;
    } else {
        for (n = 1; n < 16; n++) {
            int32_t s = bsp_sin_phase((uint32_t)n * phase);
            int32_t c = bsp_cos_phase((uint32_t)n * phase);
            val += (int64_t)c * bsp_wave_fcos[n] / 1000;
            val += (int64_t)s * bsp_wave_fsin[n] / 1000;
        }
        if (val > 32767) val = 32767;
        if (val < -32767) val = -32767;
    }
    return (int32_t)val;
}

static void bsp_wave_tick(void)
{
    int32_t raw;
    int64_t duty_q15;
    uint32_t pulse;
    bsp_wave_phase += bsp_wave_step;
    raw = bsp_wave_sample(bsp_wave_phase);
    duty_q15 = (int64_t)bsp_wave_bias * 32767 / 100
             + (int64_t)raw * bsp_wave_amp * 16384 / (100 * 32767);
    if (duty_q15 < 0) duty_q15 = 0;
    if (duty_q15 > 32767) duty_q15 = 32767;
    pulse = (uint32_t)(duty_q15 * (int64_t)(bsp_wave_period > 0 ? bsp_wave_period - 1u : 1u) / 32767);
    __HAL_TIM_SET_COMPARE(&bsp_pwm_htim[bsp_wave_idx], bsp_wave_oc, pulse);
}

static void bsp_wave_irq_enable(int idx, int enable)
{
#if defined(BSP_FAMILY_F1)
    if (idx == 0) {
        if (enable) { HAL_NVIC_SetPriority(TIM1_UP_IRQn, 1, 0); HAL_NVIC_EnableIRQ(TIM1_UP_IRQn); }
        else HAL_NVIC_DisableIRQ(TIM1_UP_IRQn);
    } else if (idx == 1) {
        if (enable) { HAL_NVIC_SetPriority(TIM2_IRQn, 1, 0); HAL_NVIC_EnableIRQ(TIM2_IRQn); }
        else HAL_NVIC_DisableIRQ(TIM2_IRQn);
    } else if (idx == 2) {
        if (enable) { HAL_NVIC_SetPriority(TIM3_IRQn, 1, 0); HAL_NVIC_EnableIRQ(TIM3_IRQn); }
        else HAL_NVIC_DisableIRQ(TIM3_IRQn);
    } else {
        if (enable) { HAL_NVIC_SetPriority(TIM4_IRQn, 1, 0); HAL_NVIC_EnableIRQ(TIM4_IRQn); }
        else HAL_NVIC_DisableIRQ(TIM4_IRQn);
    }
#else
    if (idx == 0) {
        if (enable) { HAL_NVIC_SetPriority(TIM1_UP_TIM10_IRQn, 1, 0); HAL_NVIC_EnableIRQ(TIM1_UP_TIM10_IRQn); }
        else HAL_NVIC_DisableIRQ(TIM1_UP_TIM10_IRQn);
    } else if (idx == 1) {
        if (enable) { HAL_NVIC_SetPriority(TIM2_IRQn, 1, 0); HAL_NVIC_EnableIRQ(TIM2_IRQn); }
        else HAL_NVIC_DisableIRQ(TIM2_IRQn);
    } else if (idx == 2) {
        if (enable) { HAL_NVIC_SetPriority(TIM3_IRQn, 1, 0); HAL_NVIC_EnableIRQ(TIM3_IRQn); }
        else HAL_NVIC_DisableIRQ(TIM3_IRQn);
    } else {
        if (enable) { HAL_NVIC_SetPriority(TIM4_IRQn, 1, 0); HAL_NVIC_EnableIRQ(TIM4_IRQn); }
        else HAL_NVIC_DisableIRQ(TIM4_IRQn);
    }
#endif
}

static uint32_t bsp_wave_phase_from_deg(int deg)
{
    deg = ((deg % 360) + 360) % 360;
    return (uint32_t)(((uint64_t)(uint32_t)deg << 32) / 360u);
}

void bsp_wave_start(const char *timer, const char *channel, const char *pin,
                    int kind, int freq_hz, int carrier_hz, int harmonics,
                    int amp_pct, int bias_pct, int phase_deg)
{
    int idx;
    if (carrier_hz < 1000) carrier_hz = 1000;
    if (carrier_hz > 200000) carrier_hz = 200000;
    if (freq_hz < 1) freq_hz = 100;
    if (freq_hz * 2 > carrier_hz) freq_hz = carrier_hz / 2;
    if (harmonics < 1) harmonics = 1;
    if (harmonics > 15) harmonics = 15;
    if (amp_pct < 0) amp_pct = 0;
    if (amp_pct > 100) amp_pct = 100;
    if (bias_pct < 0) bias_pct = 0;
    if (bias_pct > 100) bias_pct = 100;
    bsp_wave_kind = kind;
    bsp_wave_harm = harmonics;
    bsp_wave_amp = amp_pct;
    bsp_wave_bias = bias_pct;
    bsp_wave_carrier = carrier_hz;
    bsp_wave_period = 1000000u / (uint32_t)carrier_hz;
    if (bsp_wave_period < 2) bsp_wave_period = 2;
    bsp_pwm_output(timer, channel, pin, carrier_hz, bias_pct);
    idx = bsp_pwm_idx(timer);
    bsp_wave_idx = idx;
    bsp_wave_oc = bsp_pwm_channel(channel);
    bsp_wave_step = (uint32_t)(((uint64_t)(uint32_t)freq_hz << 32) / (uint32_t)carrier_hz);
    if (bsp_wave_step == 0) bsp_wave_step = 1;
    bsp_wave_phase = bsp_wave_phase_from_deg(phase_deg);
    bsp_wave_on = 1;
    __HAL_TIM_CLEAR_FLAG(&bsp_pwm_htim[idx], TIM_FLAG_UPDATE);
    __HAL_TIM_ENABLE_IT(&bsp_pwm_htim[idx], TIM_IT_UPDATE);
    bsp_wave_irq_enable(idx, 1);
}

void bsp_wave_update(int freq_hz, int amp_pct, int bias_pct, int phase_deg)
{
    if (freq_hz < 1) freq_hz = 1;
    if (bsp_wave_carrier > 0 && freq_hz * 2 > bsp_wave_carrier) freq_hz = bsp_wave_carrier / 2;
    if (amp_pct < 0) amp_pct = 0;
    if (amp_pct > 100) amp_pct = 100;
    if (bias_pct < 0) bias_pct = 0;
    if (bias_pct > 100) bias_pct = 100;
    bsp_wave_amp = amp_pct;
    bsp_wave_bias = bias_pct;
    if (bsp_wave_carrier > 0) {
        bsp_wave_step = (uint32_t)(((uint64_t)(uint32_t)freq_hz << 32) / (uint32_t)bsp_wave_carrier);
        if (bsp_wave_step == 0) bsp_wave_step = 1;
    }
    if (bsp_wave_on) bsp_wave_phase = bsp_wave_phase_from_deg(phase_deg);
}

void bsp_wave_stop(void)
{
    if (bsp_wave_idx >= 0 && bsp_wave_idx < 4) {
        __HAL_TIM_DISABLE_IT(&bsp_pwm_htim[bsp_wave_idx], TIM_IT_UPDATE);
        HAL_TIM_PWM_Stop(&bsp_pwm_htim[bsp_wave_idx], bsp_wave_oc);
        bsp_wave_irq_enable(bsp_wave_idx, 0);
    }
    bsp_wave_on = 0;
}

void bsp_fourier_set_coeff(int harmonic, int cos_x1000, int sin_x1000)
{
    if (harmonic >= 1 && harmonic < 16) {
        bsp_wave_fcos[harmonic] = cos_x1000;
        bsp_wave_fsin[harmonic] = sin_x1000;
    }
}

void HAL_TIM_PeriodElapsedCallback(TIM_HandleTypeDef *htim)
{
    if (bsp_wave_on && htim == &bsp_pwm_htim[bsp_wave_idx]) {
        bsp_wave_tick();
    }
}

#if defined(BSP_FAMILY_F1)
void TIM1_UP_IRQHandler(void) { HAL_TIM_IRQHandler(&bsp_pwm_htim[0]); }
#else
void TIM1_UP_TIM10_IRQHandler(void) { HAL_TIM_IRQHandler(&bsp_pwm_htim[0]); }
#endif
void TIM2_IRQHandler(void) { HAL_TIM_IRQHandler(&bsp_pwm_htim[1]); }
void TIM3_IRQHandler(void) { HAL_TIM_IRQHandler(&bsp_pwm_htim[2]); }
void TIM4_IRQHandler(void) { HAL_TIM_IRQHandler(&bsp_pwm_htim[3]); }

/* ---------------------------- Oscilloscope ------------------------------- */

static ADC_HandleTypeDef bsp_scope_adc;
static int bsp_scope_adc_ready = 0;
static int bsp_scope_adc_ch = -1;
static uint16_t bsp_scope_buf[256];
static int bsp_scope_len = 0;
static int bsp_scope_rate = 10000;
static int bsp_scope_metrics[10];
static int32_t bsp_scope_fft_mag[129];
static int bsp_scope_vref_mv = 3300;
static int bsp_scope_vdiv_x10 = 10;

static void bsp_dwt_enable(void)
{
#if defined(DWT) && defined(CoreDebug)
    static int dwton = 0;
    if (!dwton) {
        CoreDebug->DEMCR |= CoreDebug_DEMCR_TRCENA_Msk;
        DWT->CYCCNT = 0;
        DWT->CTRL |= DWT_CTRL_CYCCNTENA_Msk;
        dwton = 1;
    }
#endif
}

static int bsp_scope_adc_start(int channel)
{
    ADC_ChannelConfTypeDef cfg;
    if (!bsp_scope_adc_ready) {
        __HAL_RCC_ADC1_CLK_ENABLE();
#if defined(BSP_FAMILY_F1) && defined(RCC_CFGR_ADCPRE) && defined(RCC_CFGR_ADCPRE_DIV6)
        RCC->CFGR = (RCC->CFGR & ~RCC_CFGR_ADCPRE) | RCC_CFGR_ADCPRE_DIV6;
#endif
        memset(&bsp_scope_adc, 0, sizeof(bsp_scope_adc));
        bsp_scope_adc.Instance = ADC1;
#if defined(BSP_FAMILY_F1)
        bsp_scope_adc.Init.ScanConvMode = ADC_SCAN_DISABLE;
        bsp_scope_adc.Init.ContinuousConvMode = ENABLE;
        bsp_scope_adc.Init.DiscontinuousConvMode = DISABLE;
        bsp_scope_adc.Init.ExternalTrigConv = ADC_SOFTWARE_START;
        bsp_scope_adc.Init.DataAlign = ADC_DATAALIGN_RIGHT;
        bsp_scope_adc.Init.NbrOfConversion = 1;
#else
        bsp_scope_adc.Init.ClockPrescaler = ADC_CLOCK_SYNC_PCLK_DIV4;
        bsp_scope_adc.Init.Resolution = ADC_RESOLUTION_12B;
        bsp_scope_adc.Init.ScanConvMode = DISABLE;
        bsp_scope_adc.Init.ContinuousConvMode = ENABLE;
        bsp_scope_adc.Init.DiscontinuousConvMode = DISABLE;
        bsp_scope_adc.Init.ExternalTrigConvEdge = ADC_EXTERNALTRIGCONVEDGE_NONE;
        bsp_scope_adc.Init.ExternalTrigConv = ADC_SOFTWARE_START;
        bsp_scope_adc.Init.DataAlign = ADC_DATAALIGN_RIGHT;
        bsp_scope_adc.Init.NbrOfConversion = 1;
        bsp_scope_adc.Init.DMAContinuousRequests = DISABLE;
        bsp_scope_adc.Init.EOCSelection = ADC_EOC_SINGLE_CONV;
#endif
        if (HAL_ADC_Init(&bsp_scope_adc) != HAL_OK) return 0;
        bsp_scope_adc_ready = 1;
        bsp_scope_adc_ch = -1;
    }
    if (channel != bsp_scope_adc_ch) {
        memset(&cfg, 0, sizeof(cfg));
        cfg.Channel = bsp_adc_channel(channel);
#if defined(BSP_FAMILY_F1)
        cfg.Rank = ADC_REGULAR_RANK_1;
        cfg.SamplingTime = ADC_SAMPLETIME_1CYCLE_5;
#else
        cfg.Rank = 1;
        /* F4 HAL 的采样时间宏为 ADC_SAMPLETIME_3CYCLES（Legacy 别名 2CYCLE_5 在部分 SDK 包中缺失） */
        cfg.SamplingTime = ADC_SAMPLETIME_3CYCLES;
#endif
        if (HAL_ADC_ConfigChannel(&bsp_scope_adc, &cfg) != HAL_OK) return 0;
        bsp_scope_adc_ch = channel;
    }
    HAL_ADC_Start(&bsp_scope_adc);
    return 1;
}

static int bsp_scope_adc_read_fast(void)
{
    if (HAL_ADC_PollForConversion(&bsp_scope_adc, 2) == HAL_OK) {
        return (int)HAL_ADC_GetValue(&bsp_scope_adc);
    }
    return 0;
}

static uint32_t bsp_scope_wait_until(uint32_t target)
{
#if defined(DWT)
    while ((int32_t)(DWT->CYCCNT - target) < 0) { __NOP(); }
    return DWT->CYCCNT;
#else
    (void)target;
    return 0;
#endif
}

void bsp_scope_capture(const char *instance, int channel, int count, int rate, int trigger, int level_pct)
{
    int i = 0;
    int th, prev = 0, cur = 0, found = 0;
    uint32_t clk, period_cyc, next, start_cyc;
    (void)instance;
    if (count < 16) count = 16;
    if (count > 256) count = 256;
    if (rate < 100) rate = 100;
    if (rate > 200000) rate = 200000;
    bsp_scope_rate = rate;
    if (!bsp_scope_adc_start(channel)) { bsp_scope_len = 0; return; }
    bsp_dwt_enable();
    clk = (SystemCoreClock ? SystemCoreClock : 72000000u);
    period_cyc = clk / (uint32_t)rate;
    if (period_cyc < 2) period_cyc = 2;
    th = level_pct * 4095 / 100;
    if (th < 0) th = 0;
    if (th > 4095) th = 4095;
    if (trigger == 1 || trigger == 2) {
        uint32_t t0 = HAL_GetTick();
        prev = bsp_scope_adc_read_fast();
        while ((uint32_t)(HAL_GetTick() - t0) < 200u) {
            cur = bsp_scope_adc_read_fast();
            if ((trigger == 1 && prev <= th && cur > th) || (trigger == 2 && prev >= th && cur < th)) {
                found = 1;
                break;
            }
            prev = cur;
        }
        start_cyc = (uint32_t)DWT->CYCCNT;
        if (found) {
            bsp_scope_buf[0] = (uint16_t)(cur < 0 ? 0 : (cur > 4095 ? 4095 : cur));
            i = 1;
        }
    } else {
        start_cyc = (uint32_t)DWT->CYCCNT;
    }
    next = start_cyc + period_cyc;
    for (; i < count; i++) {
        int val;
        next = bsp_scope_wait_until(next);
        val = bsp_scope_adc_read_fast();
        if (val < 0) val = 0;
        if (val > 4095) val = 4095;
        bsp_scope_buf[i] = (uint16_t)val;
        next += period_cyc;
    }
    HAL_ADC_Stop(&bsp_scope_adc);
    bsp_scope_len = count;
}

void bsp_scope_measure(int vref_mv, int vdiv_x10)
{
    int i, n;
    int minv = 4095, maxv = 0;
    int64_t sum = 0;
    uint64_t sumsq = 0;
    int64_t scale_num, den;
    int threshold;
    int rises = 0, first_rise = -1, last_rise = -1;
    int prev_high, high_count = 0;
    if (vref_mv <= 0) vref_mv = 3300;
    if (vdiv_x10 <= 0) vdiv_x10 = 10;
    bsp_scope_vref_mv = vref_mv;
    bsp_scope_vdiv_x10 = vdiv_x10;
    n = bsp_scope_len;
    for (i = 0; i < 10; i++) bsp_scope_metrics[i] = 0;
    if (n <= 0) return;
    for (i = 0; i < n; i++) {
        int v = bsp_scope_buf[i];
        if (v < minv) minv = v;
        if (v > maxv) maxv = v;
        sum += v;
        sumsq += (uint64_t)((uint32_t)v * (uint32_t)v);
    }
    scale_num = (int64_t)vref_mv * vdiv_x10;
    den = 40950;
    bsp_scope_metrics[0] = (int)((int64_t)(maxv - minv) * scale_num / den);
    bsp_scope_metrics[1] = (int)((int64_t)bsp_isqrt64(sumsq / (uint64_t)n) * scale_num / den);
    bsp_scope_metrics[2] = (int)((sum / n) * scale_num / den);
    bsp_scope_metrics[3] = (int)((int64_t)maxv * scale_num / den);
    bsp_scope_metrics[4] = (int)((int64_t)minv * scale_num / den);
    if (maxv > minv) {
        threshold = (minv + maxv) / 2;
        prev_high = (bsp_scope_buf[0] >= threshold) ? 1 : 0;
        for (i = 0; i < n; i++) {
            int hi = (bsp_scope_buf[i] >= threshold) ? 1 : 0;
            if (hi) high_count++;
            if (!prev_high && hi) {
                rises++;
                if (first_rise < 0) first_rise = i;
                last_rise = i;
            }
            prev_high = hi;
        }
        if (rises >= 2 && last_rise > first_rise) {
            int span = last_rise - first_rise;
            int high_in = 0;
            bsp_scope_metrics[5] = (int)((int64_t)(rises - 1) * bsp_scope_rate / span);
            for (i = first_rise; i < last_rise; i++) {
                if (bsp_scope_buf[i] >= threshold) high_in++;
            }
            bsp_scope_metrics[6] = high_in * 1000 / span;
        } else if (rises == 1) {
            bsp_scope_metrics[6] = high_count * 1000 / n;
        }
    }
}

void bsp_scope_fft(int rate)
{
    int n, k, i, max_k = 0;
    int64_t mean = 0;
    uint64_t max_mag2 = 0;
    uint64_t fund_mag = 0;
    uint64_t harm_sq = 0;
    uint64_t amp_milli;
    int thd_milli = 0;
    if (rate <= 0) rate = bsp_scope_rate;
    n = bsp_scope_len;
    bsp_scope_metrics[7] = 0;
    bsp_scope_metrics[8] = 0;
    bsp_scope_metrics[9] = 0;
    if (n < 16) return;
    for (i = 0; i < n; i++) mean += bsp_scope_buf[i];
    mean /= n;
    for (k = 0; k <= n / 2; k++) bsp_scope_fft_mag[k] = 0;
    for (k = 1; k <= n / 2; k++) {
        int64_t re = 0, im = 0;
        uint64_t mag2, mag;
        for (i = 0; i < n; i++) {
            uint32_t phase = (uint32_t)((((uint64_t)(uint32_t)k * (uint64_t)(uint32_t)i) << 32) / (uint64_t)(uint32_t)n);
            int32_t s = bsp_sin_phase(phase);
            int32_t c = bsp_cos_phase(phase);
            int32_t x = (int32_t)bsp_scope_buf[i] - (int32_t)mean;
            re += (int64_t)x * c;
            im += (int64_t)x * s;
        }
        mag2 = (uint64_t)(re * re + im * im);
        mag = (uint64_t)bsp_isqrt64(mag2);
        bsp_scope_fft_mag[k] = (int32_t)mag;
        if (mag2 > max_mag2) {
            max_mag2 = mag2;
            max_k = k;
            fund_mag = mag;
        }
    }
    if (max_k > 0) {
        bsp_scope_metrics[7] = (int)((int64_t)max_k * rate / n);
        amp_milli = (uint64_t)((uint64_t)fund_mag * 2000ULL / (uint64_t)n);
        bsp_scope_metrics[8] = (int)((int64_t)amp_milli * bsp_scope_vref_mv * bsp_scope_vdiv_x10 / 40950000LL);
        for (k = 2; k <= 5; k++) {
            int kk = max_k * k;
            if (kk <= n / 2) {
                uint64_t m = (uint64_t)(bsp_scope_fft_mag[kk] < 0 ? -bsp_scope_fft_mag[kk] : bsp_scope_fft_mag[kk]);
                harm_sq += m * m;
            }
        }
        if (fund_mag > 0) thd_milli = (int)(bsp_isqrt64(harm_sq) * 1000ULL / fund_mag);
        bsp_scope_metrics[9] = thd_milli;
    }
}

int bsp_scope_metric(int metric)
{
    if (metric < 0 || metric >= 10) return 0;
    return bsp_scope_metrics[metric];
}

void bsp_scope_render_bitmap(uint8_t *buf, int w, int h)
{
    int bytes, x, y, n, minv = 4095, maxv = 0;
    int prev_y = -1;
    if (!buf || w <= 0 || h <= 0) return;
    bytes = (w + 7) / 8;
    memset(buf, 0, (size_t)bytes * (size_t)h);
    n = bsp_scope_len;
    if (n < 2) return;
    for (x = 0; x < n; x++) {
        int v = bsp_scope_buf[x];
        if (v < minv) minv = v;
        if (v > maxv) maxv = v;
    }
    if (maxv <= minv) maxv = minv + 1;
    for (x = 0; x < w; x++) {
        int idx = (int)((int64_t)x * (n - 1) / (w - 1));
        int v = bsp_scope_buf[idx];
        int py = h - 1 - (int)((int64_t)(v - minv) * (h - 1) / (maxv - minv));
        int y0 = prev_y < 0 ? py : (prev_y < py ? prev_y : py);
        int y1 = prev_y < 0 ? py : (prev_y > py ? prev_y : py);
        if (py < 0) py = 0;
        if (py >= h) py = h - 1;
        y0 = y0 < 0 ? 0 : (y0 >= h ? h - 1 : y0);
        y1 = y1 < 0 ? 0 : (y1 >= h ? h - 1 : y1);
        for (y = y0; y <= y1; y++) {
            buf[y * bytes + (x >> 3)] |= (uint8_t)(0x80u >> (x & 7));
        }
        prev_y = py;
    }
}

void bsp_scope_uart_dump(const char *instance, int max_points)
{
    int i, n = bsp_scope_len;
    char line[16];
    if (max_points <= 0 || max_points > n) max_points = n;
    for (i = 0; i < max_points; i++) {
        snprintf(line, sizeof(line), "%d\r\n", (int)bsp_scope_buf[i]);
        bsp_uart_send(instance, line);
    }
}

/* ------------------------------ Power meter ------------------------------ */

static int bsp_power_vch = 0;
static int bsp_power_ich = 1;
static int bsp_power_vref_mv = 3300;
static int bsp_power_vdiv_x10 = 10;
static int bsp_power_mv_per_a = 100;
static int bsp_power_izero_pct = 0;
static int bsp_power_samples = 128;
static int bsp_power_rate = 2000;
static int bsp_power_metrics[7];
static int64_t bsp_power_energy_mj = 0;
static uint32_t bsp_power_last_ms = 0;
static uint16_t bsp_power_vbuf[256];

void bsp_power_init(int v_ch, int i_ch, int vref_mv, int vdiv_x10, int mv_per_a, int i_zero_pct, int samples, int rate)
{
    bsp_power_vch = v_ch < 0 ? 0 : (v_ch > 9 ? 9 : v_ch);
    bsp_power_ich = i_ch < 0 ? 0 : (i_ch > 9 ? 9 : i_ch);
    bsp_power_vref_mv = vref_mv > 0 ? vref_mv : 3300;
    bsp_power_vdiv_x10 = vdiv_x10 > 0 ? vdiv_x10 : 10;
    bsp_power_mv_per_a = mv_per_a > 0 ? mv_per_a : 100;
    bsp_power_izero_pct = i_zero_pct < 0 ? 0 : (i_zero_pct > 100 ? 100 : i_zero_pct);
    bsp_power_samples = samples < 16 ? 16 : (samples > 256 ? 256 : samples);
    bsp_power_rate = rate > 0 ? rate : 2000;
    bsp_power_energy_mj = 0;
    bsp_power_last_ms = 0;
    memset(bsp_power_metrics, 0, sizeof(bsp_power_metrics));
}

void bsp_power_reset(void)
{
    bsp_power_energy_mj = 0;
    bsp_power_last_ms = 0;
    memset(bsp_power_metrics, 0, sizeof(bsp_power_metrics));
}

void bsp_power_measure(void)
{
    int i, n = bsp_power_samples;
    int zero = bsp_power_izero_pct * 4095 / 100;
    int minv = 4095, maxv = 0;
    uint64_t sumv2 = 0, sumi2 = 0;
    int64_t sumvi = 0;
    uint64_t v_rms_raw, i_rms_raw;
    int64_t vrms_mv, irms_ma, p_mw, s_mva;
    uint32_t now;
    if (n < 16) n = 16;
    if (n > 256) n = 256;
    for (i = 0; i < n; i++) {
        int rv = bsp_adc_read("ADC1", bsp_power_vch);
        int ri = bsp_adc_read("ADC1", bsp_power_ich) - zero;
        if (rv < 0) rv = 0;
        if (rv > 4095) rv = 4095;
        bsp_power_vbuf[i] = (uint16_t)rv;
        if (rv < minv) minv = rv;
        if (rv > maxv) maxv = rv;
        sumv2 += (uint64_t)((uint32_t)rv * (uint32_t)rv);
        sumi2 += (uint64_t)((int64_t)ri * (int64_t)ri);
        sumvi += (int64_t)rv * (int64_t)ri;
    }
    v_rms_raw = (uint64_t)bsp_isqrt64(sumv2 / (uint64_t)n);
    i_rms_raw = (uint64_t)bsp_isqrt64(sumi2 / (uint64_t)n);
    vrms_mv = (int64_t)v_rms_raw * bsp_power_vref_mv * bsp_power_vdiv_x10 / 40950LL;
    irms_ma = (int64_t)i_rms_raw * bsp_power_vref_mv * 1000LL / (4095LL * bsp_power_mv_per_a);
    p_mw = sumvi / n;
    p_mw = p_mw * (int64_t)bsp_power_vref_mv * bsp_power_vdiv_x10 / 40950LL;
    p_mw = p_mw * (int64_t)bsp_power_vref_mv * 1000LL / (4095LL * bsp_power_mv_per_a);
    p_mw /= 1000LL;
    s_mva = vrms_mv * irms_ma / 1000LL;
    bsp_power_metrics[0] = (int)vrms_mv;
    bsp_power_metrics[1] = (int)irms_ma;
    bsp_power_metrics[2] = (int)p_mw;
    bsp_power_metrics[3] = (int)s_mva;
    bsp_power_metrics[4] = s_mva > 0 ? (int)(p_mw * 1000LL / s_mva) : 0;
    if (bsp_power_metrics[4] < 0) bsp_power_metrics[4] = 0;
    if (bsp_power_metrics[4] > 1000) bsp_power_metrics[4] = 1000;
    bsp_power_metrics[6] = 0;
    if (maxv - minv > 30) {
        int th = (minv + maxv) / 2;
        int prev_hi = (bsp_power_vbuf[0] >= th);
        int rises = 0, first_rise = -1, last_rise = -1;
        for (i = 0; i < n; i++) {
            int hi = (bsp_power_vbuf[i] >= th);
            if (!prev_hi && hi) {
                rises++;
                if (first_rise < 0) first_rise = i;
                last_rise = i;
            }
            prev_hi = hi;
        }
        if (rises >= 2 && last_rise > first_rise) {
            bsp_power_metrics[6] = (int)((int64_t)(rises - 1) * bsp_power_rate / (last_rise - first_rise));
        }
    }
    now = HAL_GetTick();
    if (bsp_power_last_ms != 0 && now > bsp_power_last_ms) {
        bsp_power_energy_mj += p_mw * (int64_t)(now - bsp_power_last_ms) / 1000LL;
    } else {
        int64_t window_ms = (int64_t)n * 1000LL / (bsp_power_rate > 0 ? bsp_power_rate : 2000);
        bsp_power_energy_mj += p_mw * window_ms / 1000LL;
    }
    bsp_power_last_ms = now;
    if (bsp_power_energy_mj > 2000000000LL) bsp_power_energy_mj = 2000000000LL;
    bsp_power_metrics[5] = (int)bsp_power_energy_mj;
}

int bsp_power_metric(int metric)
{
    if (metric < 0 || metric >= 7) return 0;
    return bsp_power_metrics[metric];
}

/* ------------------------------------------------------------------------- */
/* Clock / pinmux / NVIC / DMA                                               */
/* ------------------------------------------------------------------------- */
BSP_WEAK void SystemClock_Config(void)
{
    RCC_OscInitTypeDef osc;
    RCC_ClkInitTypeDef clk;
    memset(&osc, 0, sizeof(osc));
    memset(&clk, 0, sizeof(clk));
#if defined(BSP_FAMILY_F1)
#if defined(STM32F100xB) || defined(STM32F100xE)
    osc.OscillatorType = RCC_OSCILLATORTYPE_HSE;
    osc.HSEState = RCC_HSE_ON;
    osc.HSEPredivValue = RCC_HSE_PREDIV_DIV1;
    if (HAL_RCC_OscConfig(&osc) != HAL_OK) return;
    clk.ClockType = RCC_CLOCKTYPE_HCLK | RCC_CLOCKTYPE_SYSCLK | RCC_CLOCKTYPE_PCLK1 | RCC_CLOCKTYPE_PCLK2;
    clk.SYSCLKSource = RCC_SYSCLKSOURCE_HSE;
    clk.AHBCLKDivider = RCC_SYSCLK_DIV1;
    clk.APB1CLKDivider = RCC_HCLK_DIV1;
    clk.APB2CLKDivider = RCC_HCLK_DIV1;
    HAL_RCC_ClockConfig(&clk, FLASH_LATENCY_0);
#else
    osc.OscillatorType = RCC_OSCILLATORTYPE_HSE;
    osc.HSEState = RCC_HSE_ON;
    osc.HSEPredivValue = RCC_HSE_PREDIV_DIV1;
    osc.PLL.PLLState = RCC_PLL_ON;
    osc.PLL.PLLSource = RCC_PLLSOURCE_HSE;
    osc.PLL.PLLMUL = RCC_PLL_MUL9;
    if (HAL_RCC_OscConfig(&osc) != HAL_OK) return;
    clk.ClockType = RCC_CLOCKTYPE_HCLK | RCC_CLOCKTYPE_SYSCLK | RCC_CLOCKTYPE_PCLK1 | RCC_CLOCKTYPE_PCLK2;
    clk.SYSCLKSource = RCC_SYSCLKSOURCE_PLLCLK;
    clk.AHBCLKDivider = RCC_SYSCLK_DIV1;
    clk.APB1CLKDivider = RCC_HCLK_DIV2;
    clk.APB2CLKDivider = RCC_HCLK_DIV1;
    HAL_RCC_ClockConfig(&clk, FLASH_LATENCY_2);
#endif
#else /* STM32F4 */
#if defined(STM32F401xC) || defined(STM32F401xE) || defined(STM32F410Cx) || defined(STM32F410Rx) || defined(STM32F410Tx) || defined(STM32F411xE) || defined(STM32F412Cx) || defined(STM32F412Rx) || defined(STM32F412Vx) || defined(STM32F412Zx) || defined(STM32F413xx) || defined(STM32F423xx)
    osc.OscillatorType = RCC_OSCILLATORTYPE_HSE;
    osc.HSEState = RCC_HSE_ON;
    osc.PLL.PLLState = RCC_PLL_ON;
    osc.PLL.PLLSource = RCC_PLLSOURCE_HSE;
    osc.PLL.PLLM = 8;
    osc.PLL.PLLN = 336;
    osc.PLL.PLLP = RCC_PLLP_DIV4;
    osc.PLL.PLLQ = 7;
    if (HAL_RCC_OscConfig(&osc) != HAL_OK) return;
    clk.ClockType = RCC_CLOCKTYPE_HCLK | RCC_CLOCKTYPE_SYSCLK | RCC_CLOCKTYPE_PCLK1 | RCC_CLOCKTYPE_PCLK2;
    clk.SYSCLKSource = RCC_SYSCLKSOURCE_PLLCLK;
    clk.AHBCLKDivider = RCC_SYSCLK_DIV1;
    clk.APB1CLKDivider = RCC_HCLK_DIV2;
    clk.APB2CLKDivider = RCC_HCLK_DIV1;
    HAL_RCC_ClockConfig(&clk, FLASH_LATENCY_2);
#else
    osc.OscillatorType = RCC_OSCILLATORTYPE_HSE;
    osc.HSEState = RCC_HSE_ON;
    osc.PLL.PLLState = RCC_PLL_ON;
    osc.PLL.PLLSource = RCC_PLLSOURCE_HSE;
    osc.PLL.PLLM = 8;
    osc.PLL.PLLN = 336;
    osc.PLL.PLLP = RCC_PLLP_DIV2;
    osc.PLL.PLLQ = 7;
    if (HAL_RCC_OscConfig(&osc) != HAL_OK) return;
    clk.ClockType = RCC_CLOCKTYPE_HCLK | RCC_CLOCKTYPE_SYSCLK | RCC_CLOCKTYPE_PCLK1 | RCC_CLOCKTYPE_PCLK2;
    clk.SYSCLKSource = RCC_SYSCLKSOURCE_PLLCLK;
    clk.AHBCLKDivider = RCC_SYSCLK_DIV1;
    clk.APB1CLKDivider = RCC_HCLK_DIV4;
    clk.APB2CLKDivider = RCC_HCLK_DIV2;
    HAL_RCC_ClockConfig(&clk, FLASH_LATENCY_5);
#endif
#endif
}

void bsp_clock_config(const char *source, int sysclk_hz)
{
    (void)source;
    (void)sysclk_hz;
    SystemClock_Config();
}

void bsp_pinmux_config(const char *pin, const char *af)
{
    uint8_t af_num = 0;
    if (!pin) return;
    if (af) {
        if (strstr(af, "I2C")) af_num = GPIO_AF4_I2C1;
        else if (strstr(af, "SPI")) af_num = GPIO_AF5_SPI1;
        else if (strstr(af, "USART") || strstr(af, "UART")) af_num = GPIO_AF7_USART1;
        else if (strstr(af, "TIM")) af_num = GPIO_AF2_TIM3;
    }
    bsp_gpio_config_af(pin, strcmp(pin, "") == 0 ? GPIO_MODE_INPUT : GPIO_MODE_AF_PP, af_num);
}

void bsp_nvic_set_priority(const char *irq, int preempt, int sub)
{
    IRQn_Type irqn;
    if (!irq) return;
    if (strstr(irq, "USART1")) irqn = USART1_IRQn;
#ifdef USART2
    else if (strstr(irq, "USART2")) irqn = USART2_IRQn;
#endif
#ifdef USART3
    else if (strstr(irq, "USART3")) irqn = USART3_IRQn;
#endif
#if defined(UART4) && defined(UART4_IRQn)
    else if (strstr(irq, "UART4")) irqn = UART4_IRQn;
#endif
#if defined(UART5) && defined(UART5_IRQn)
    else if (strstr(irq, "UART5")) irqn = UART5_IRQn;
#endif
#if defined(USART6) && defined(USART6_IRQn)
    else if (strstr(irq, "USART6")) irqn = USART6_IRQn;
#endif
    else if (strstr(irq, "EXTI0")) irqn = EXTI0_IRQn;
    else if (strstr(irq, "EXTI1")) irqn = EXTI1_IRQn;
    else if (strstr(irq, "EXTI2")) irqn = EXTI2_IRQn;
    else if (strstr(irq, "EXTI3")) irqn = EXTI3_IRQn;
    else if (strstr(irq, "EXTI4")) irqn = EXTI4_IRQn;
#if defined(BSP_FAMILY_F1)
    else if (strstr(irq, "TIM1")) irqn = TIM1_UP_IRQn;
#else
    else if (strstr(irq, "TIM1")) irqn = TIM1_UP_TIM10_IRQn;
#endif
    else if (strstr(irq, "TIM2")) irqn = TIM2_IRQn;
    else if (strstr(irq, "TIM3")) irqn = TIM3_IRQn;
    else if (strstr(irq, "TIM4")) irqn = TIM4_IRQn;
    else irqn = USART1_IRQn;
    HAL_NVIC_SetPriority(irqn, (uint32_t)(preempt < 0 ? 0 : preempt), (uint32_t)(sub < 0 ? 0 : sub));
    HAL_NVIC_EnableIRQ(irqn);
}

void bsp_dma_init(const char *instance, const char *channel, const char *direction, int length)
{
    (void)instance;
    (void)channel;
    (void)direction;
    (void)length;
    __HAL_RCC_DMA1_CLK_ENABLE();
}

/* ------------------------------------------------------------------------- */
/* AT / generic component wrappers                                           */
/* ------------------------------------------------------------------------- */
void bsp_component_init(int driver_id, const char *pin, const char *bus, const char *address)
{
    bsp_component_init_model(driver_id, "generic", pin, bus, address);
}

int bsp_component_read(int driver_id, const char *channel)
{
    return bsp_component_read_model(driver_id, "generic", channel);
}

void bsp_component_write(int driver_id, const char *channel, const char *value)
{
    bsp_component_write_model(driver_id, "generic", channel, value);
}

void bsp_component_on_event(int driver_id, int event, bsp_event_cb_t handler)
{
    bsp_component_on_event_model(driver_id, "generic", event, handler);
}

/* ------------------------------------------------------------------------- */
/* Model-specific component drivers (GPIO / ADC / I2C / SPI / UART)          */
/* ------------------------------------------------------------------------- */
typedef struct {
    char pin[8];
    char pin2[8];
    char pin3[8];
    char tx[8];
    char rx[8];
    char scl[8];
    char sda[8];
    const char *bus;
    const char *model;
    int addr;
    int threshold;
    int cal_low;
    int cal_high;
    unsigned ir_slot_count;
    unsigned water_flow_pulses;
    unsigned water_flow_last_ms;
    int vibration_count;
    int ir_obstacle_threshold;
    int lm393_threshold;
    unsigned sevenseg_value;
    int sevenseg_bright;
    int bh1750_last;
    int mq_r0;
    int dht_temp_x10;
    int dht_hum_x10;
    unsigned dht_last_ms;
    int dht_valid;
    int adc_ch;
    int analog;
    int curtain_state;
    int curtain_relay_mode;
    int heater_level;
} bsp_comp_ctx_t;

#define BSP_COMP_MAX 24
static bsp_comp_ctx_t g_comp_ctx[BSP_COMP_MAX];
static int g_comp_used[BSP_COMP_MAX];
static int g_comp_slot = 0;
static bsp_comp_ctx_t *g_comp_cur = &g_comp_ctx[0];

void bsp_component_select(int slot)
{
    bsp_comp_ctx_t *c;
    if (slot < 0) slot = 0;
    if (slot >= BSP_COMP_MAX) slot = BSP_COMP_MAX - 1;
    g_comp_slot = slot;
    c = &g_comp_ctx[slot];
    if (!g_comp_used[slot]) {
        strcpy(c->pin, "PA0");
        c->pin2[0] = 0;
        c->pin3[0] = 0;
        c->tx[0] = 0; c->rx[0] = 0;
        c->scl[0] = 0; c->sda[0] = 0;
        c->bus = "GPIO";
        c->model = "";
        c->addr = 0;
        c->threshold = 2048;
        c->cal_low = 0;
        c->cal_high = 4095;
        c->ir_slot_count = 0;
        c->water_flow_pulses = 0;
        c->water_flow_last_ms = 0;
        c->vibration_count = 0;
        c->ir_obstacle_threshold = 1800;
        c->lm393_threshold = 2048;
        c->sevenseg_value = 0;
        c->sevenseg_bright = 7;
        c->bh1750_last = 0;
        c->mq_r0 = 10000;
        c->dht_temp_x10 = 0;
        c->dht_hum_x10 = 0;
        c->dht_last_ms = 0;
        c->dht_valid = 0;
        c->adc_ch = 0;
        c->analog = 0;
        c->curtain_state = 0;
        c->curtain_relay_mode = 0;
        c->heater_level = 0;
        g_comp_used[slot] = 1;
    }
    g_comp_cur = c;
}

#define g_comp_pin (g_comp_cur->pin)
#define g_comp_bus (g_comp_cur->bus)
#define g_comp_model (g_comp_cur->model)
#define g_comp_addr (g_comp_cur->addr)
#define g_comp_threshold (g_comp_cur->threshold)
#define g_comp_cal_low (g_comp_cur->cal_low)
#define g_comp_cal_high (g_comp_cur->cal_high)
#define g_ir_slot_count (g_comp_cur->ir_slot_count)
#define g_water_flow_pulses (g_comp_cur->water_flow_pulses)
#define g_water_flow_last_ms (g_comp_cur->water_flow_last_ms)
#define g_vibration_count (g_comp_cur->vibration_count)
#define g_ir_obstacle_threshold (g_comp_cur->ir_obstacle_threshold)
#define g_lm393_threshold (g_comp_cur->lm393_threshold)
#define g_sevenseg_value (g_comp_cur->sevenseg_value)
#define g_sevenseg_bright (g_comp_cur->sevenseg_bright)

static int bsp_ntc_temp_x100(int adc)
{
    static const int adc_tbl[13] = {3712, 3465, 3146, 2725, 2270, 2048, 1825, 1423, 1084, 814, 609, 455, 260};
    static const int temp_tbl[13] = {-2000, -1000, 0, 1000, 2000, 2500, 3000, 4000, 5000, 6000, 7000, 8000, 10000};
    int i;
    if (adc >= adc_tbl[0]) return temp_tbl[0];
    if (adc <= adc_tbl[12]) return temp_tbl[12];
    for (i = 0; i < 12; ++i) {
        if (adc <= adc_tbl[i] && adc >= adc_tbl[i + 1]) {
            int span = adc_tbl[i] - adc_tbl[i + 1];
            if (span <= 0) span = 1;
            return temp_tbl[i] + (temp_tbl[i + 1] - temp_tbl[i]) * (adc_tbl[i] - adc) / span;
        }
    }
    return 2500;
}

static int bsp_clamp(int v, int lo, int hi) { return v < lo ? lo : (v > hi ? hi : v); }

static void bsp_delay_us_rough(unsigned us)
{
    volatile unsigned n;
    while (us--) {
        for (n = 0; n < 8; ++n) { __NOP(); }
    }
}

/* Fast edge wait directly on the GPIO IDR register. The pin is parsed once
 * before the read loop so a 40-bit transfer never does string parsing or
 * HAL_GPIO_ReadPin calls per bit (critical at -O0). */
static int bsp_dht_wait_level_reg(bsp_pin_ref_t p, int level, uint32_t timeout_cycles, uint32_t *elapsed)
{
    int want = level ? 1 : 0;
#if defined(DWT) && defined(CoreDebug)
    uint32_t start = DWT->CYCCNT;
    uint32_t now;
    while ((((p.port->IDR & p.pin) != 0) ? 1 : 0) != want) {
        now = DWT->CYCCNT;
        if ((uint32_t)(now - start) > timeout_cycles) return 0;
    }
    if (elapsed) *elapsed = (uint32_t)(DWT->CYCCNT - start);
    return 1;
#else
    uint32_t n = 0;
    uint32_t limit = timeout_cycles ? timeout_cycles : 2000000UL;
    while ((((p.port->IDR & p.pin) != 0) ? 1 : 0) != want) {
        if (++n > limit) return 0;
    }
    if (elapsed) *elapsed = n * 20UL;
    return 1;
#endif
}

static int bsp_dht_read_raw(const char *pin, uint8_t out[5])
{
    int i, j;
    bsp_pin_ref_t p;
    uint32_t us_cyc, edge_timeout, bit_threshold, elapsed, high_cycles;
    if (!pin || !pin[0]) return 0;
    if (!bsp_parse_pin(pin, &p)) return 0;
    for (i = 0; i < 5; ++i) out[i] = 0;
    bsp_dwt_enable();
    us_cyc = SystemCoreClock / 1000000UL;
    if (us_cyc == 0) us_cyc = 72UL;
    edge_timeout = 1000UL * us_cyc; /* 1 ms per edge, no 100 ms blocking */
    bit_threshold = 45UL * us_cyc;  /* DHT11/DHT22 0 bit ~26-28us, 1 bit ~70us */
    bsp_gpio_init(pin, BSP_GPIO_OUT_PP);
    bsp_gpio_write(pin, 1);
    bsp_delay_ms(2);
    bsp_gpio_write(pin, 0);
    bsp_delay_ms(20);
    bsp_gpio_write(pin, 1);
    bsp_gpio_init(pin, BSP_GPIO_IN_PULLUP);
    /* DHT 响应：低 80us -> 高 80us -> 低 50us，随后进入 40 位数据 */
    if (!bsp_dht_wait_level_reg(p, 0, edge_timeout, &elapsed)) return 0;
    if (!bsp_dht_wait_level_reg(p, 1, edge_timeout, &elapsed)) return 0;
    if (!bsp_dht_wait_level_reg(p, 0, edge_timeout, &elapsed)) return 0;
    for (i = 0; i < 5; ++i) {
        for (j = 0; j < 8; ++j) {
            if (!bsp_dht_wait_level_reg(p, 1, edge_timeout, &elapsed)) return 0;
            if (!bsp_dht_wait_level_reg(p, 0, edge_timeout, &elapsed)) return 0;
            high_cycles = elapsed;
            out[i] = (uint8_t)((out[i] << 1) | (high_cycles > bit_threshold ? 1 : 0));
        }
    }
    return ((uint8_t)(out[0] + out[1] + out[2] + out[3]) == out[4]) ? 1 : 0;
}

/* DS18B20 单总线读取（非阻塞转换缓存）：首次调用启动 12bit 转换并返回上次值，
 * 之后每 750ms 读一次暂存器并重新启动转换，返回温度 ×10（如 253 = 25.3℃）。 */
static void bsp_ds18b20_delay_us(unsigned us)
{
#if defined(DWT) && defined(CoreDebug)
    uint32_t start = DWT->CYCCNT;
    uint32_t ticks = us * (SystemCoreClock / 1000000UL);
    if (ticks < 1) ticks = 1;
    while ((uint32_t)(DWT->CYCCNT - start) < ticks) { }
#else
    bsp_delay_us_rough(us);
#endif
}

static int bsp_ds18b20_reset(const char *pin)
{
    int presence;
    bsp_gpio_init(pin, BSP_GPIO_OUT_OD);
    bsp_gpio_write(pin, 0);
    bsp_ds18b20_delay_us(500);
    bsp_gpio_write(pin, 1);
    bsp_ds18b20_delay_us(70);
    presence = (bsp_gpio_read(pin) == 0);
    bsp_ds18b20_delay_us(410);
    return presence;
}

static void bsp_ds18b20_write_byte(const char *pin, uint8_t value)
{
    int i;
    for (i = 0; i < 8; ++i) {
        int bit = value & 1;
        bsp_gpio_write(pin, 0);
        if (bit) {
            bsp_ds18b20_delay_us(3);
            bsp_gpio_write(pin, 1);
            bsp_ds18b20_delay_us(60);
        } else {
            bsp_ds18b20_delay_us(60);
            bsp_gpio_write(pin, 1);
            bsp_ds18b20_delay_us(3);
        }
        value >>= 1;
    }
}

static int bsp_ds18b20_read_bit(const char *pin)
{
    int bit;
    bsp_gpio_write(pin, 0);
    bsp_ds18b20_delay_us(3);
    bsp_gpio_write(pin, 1);
    bsp_ds18b20_delay_us(10);
    bit = bsp_gpio_read(pin) ? 1 : 0;
    bsp_ds18b20_delay_us(50);
    return bit;
}

static uint8_t bsp_ds18b20_read_byte(const char *pin)
{
    uint8_t v = 0;
    int i;
    for (i = 0; i < 8; ++i) {
        v = (uint8_t)((v >> 1) | (bsp_ds18b20_read_bit(pin) << 7));
    }
    return v;
}

static int bsp_ds18b20_read_x10(const char *pin)
{
    static char s_pin[12] = "";
    static uint32_t conv_start = 0;
    static int conv_pending = 0;
    static int last_x10 = 0;
    uint8_t lsb, msb;
    int16_t raw;
    if (!pin || !pin[0]) return 0;
    if (strncmp(s_pin, pin, sizeof(s_pin) - 1) != 0) {
        strncpy(s_pin, pin, sizeof(s_pin) - 1);
        s_pin[sizeof(s_pin) - 1] = '\0';
        conv_pending = 0;
        last_x10 = 0;
    }
    bsp_dwt_enable();
    if (!conv_pending) {
        if (!bsp_ds18b20_reset(pin)) return last_x10;
        bsp_ds18b20_write_byte(pin, 0xCC);
        bsp_ds18b20_write_byte(pin, 0x44);
        conv_start = bsp_millis();
        conv_pending = 1;
        return last_x10;
    }
    if ((uint32_t)(bsp_millis() - conv_start) < 750u) return last_x10;
    if (!bsp_ds18b20_reset(pin)) return last_x10;
    bsp_ds18b20_write_byte(pin, 0xCC);
    bsp_ds18b20_write_byte(pin, 0xBE);
    lsb = bsp_ds18b20_read_byte(pin);
    msb = bsp_ds18b20_read_byte(pin);
    raw = (int16_t)(((uint16_t)msb << 8) | lsb);
    last_x10 = ((int)raw * 10) / 16;
    conv_pending = 0;
    if (bsp_ds18b20_reset(pin)) {
        bsp_ds18b20_write_byte(pin, 0xCC);
        bsp_ds18b20_write_byte(pin, 0x44);
        conv_start = bsp_millis();
        conv_pending = 1;
    }
    return last_x10;
}

static int bsp_model_is_oxygen(const char *md)
{
    if (!md) return 0;
    return strstr(md, "KE-25") || strstr(md, "KE-50") || strstr(md, "KE-100") ||
           strstr(md, "SK-25") || strstr(md, "SK-50") || strstr(md, "4OX") ||
           strstr(md, "7OX") || strstr(md, "ZE03-O2") || strstr(md, "氧气") ||
           strstr(md, "电化学氧") || strstr(md, "氧含量") || strstr(md, "测氧") ||
           strstr(md, "氧电池") || strstr(md, "氧传感器") || strstr(md, "OXYGEN");
}

static int bsp_mq135_ppm_est(int ratio_x100)
{
    /* MQ-135 在 5V/RL=10k 下的典型近似曲线（Rs/R0 ×100 -> CO2 当量 ppm） */
    static const int ratio_tbl[7] = {1000, 500, 360, 200, 100, 50, 25};
    static const int ppm_tbl[7] = {100, 250, 400, 1000, 3000, 8000, 18000};
    int i;
    if (ratio_x100 >= ratio_tbl[0]) return ppm_tbl[0];
    if (ratio_x100 <= ratio_tbl[6]) return ppm_tbl[6];
    for (i = 0; i < 6; ++i) {
        if (ratio_x100 <= ratio_tbl[i] && ratio_x100 >= ratio_tbl[i + 1]) {
            int span = ratio_tbl[i] - ratio_tbl[i + 1];
            if (span <= 0) span = 1;
            return ppm_tbl[i] + (ppm_tbl[i + 1] - ppm_tbl[i]) * (ratio_tbl[i] - ratio_x100) / span;
        }
    }
    return ppm_tbl[3];
}

static void bsp_sevenseg_scan(unsigned value, int brightness, int common_cathode)
{
    static const unsigned char seg_tbl[16] = {0x3F,0x06,0x5B,0x4F,0x66,0x6D,0x7D,0x07,0x7F,0x6F,0x77,0x7C,0x39,0x5E,0x79,0x71};
    int pos, bit;
    for (pos = 0; pos < 4; ++pos) {
        unsigned digit = (value >> (4 * (3 - pos))) & 0x0F;
        unsigned seg = seg_tbl[digit & 0x0F];
        for (bit = 0; bit < 4; ++bit) {
            char pbuf[8];
            snprintf(pbuf, sizeof(pbuf), "PB%d", 12 + bit);
            bsp_gpio_write(pbuf, (bit == pos) ? (common_cathode ? 0 : 1) : (common_cathode ? 1 : 0));
        }
        for (bit = 0; bit < 8; ++bit) {
            char pbuf[8];
            int on = (seg >> bit) & 1;
            if (brightness <= 0) on = 0;
            snprintf(pbuf, sizeof(pbuf), "PB%d", bit);
            bsp_gpio_write(pbuf, common_cathode ? on : !on);
        }
        bsp_delay_ms(2);
    }
}

static int bsp_comp_parse_addr(const char *address)
{
    if (!address || !address[0] || strcmp(address, "-") == 0) return 0;
    return (int)strtol(address, NULL, 0);
}

/* 模拟传感器 ADC 通道：优先用 component.init 的地址/通道字段，
 * 未填写时按引脚推导（PA0~PA7=CH0~7，PB0~PB1=CH8~9，PC0~PC5=CH10~15），
 * 这样多个土壤/MQ135/氧气模拟传感器可以同时接不同 ADC 通道独立读取。 */
static int bsp_analog_adc_channel(const char *pin, const char *address)
{
    int ch = -1;
    if (address && address[0] && strcmp(address, "-") != 0) {
        const char *p = address;
        if ((p[0] == 'C' || p[0] == 'c') && (p[1] == 'H' || p[1] == 'h')) p += 2;
        else if (strncmp(p, "ADC", 3) == 0 || strncmp(p, "adc", 3) == 0) p += 3;
        if (*p == '_' || *p == '-') ++p;
        if (*p >= '0' && *p <= '9') ch = atoi(p);
    }
    if (ch < 0 && pin && pin[0] == 'P' && (pin[1] == 'A' || pin[1] == 'B' || pin[1] == 'C') && pin[2] >= '0' && pin[2] <= '9') {
        int n = atoi(pin + 2);
        if (pin[1] == 'A' && n <= 7) ch = n;
        else if (pin[1] == 'B' && n <= 1) ch = 8 + n;
        else if (pin[1] == 'C' && n <= 5) ch = 10 + n;
    }
    if (ch < 0) ch = 0;
    if (ch > 15) ch = 15;
    return ch;
}

/* Component pin-spec helpers: pin fields may be a single pin or a comma
 * separated list ("PB10,PB11" for UART TX/RX, "PB6,PB7" for I2C SCL/SDA,
 * "PA8,PA1,PA2" for a 3-pin curtain actuator). */
static int bsp_pin_valid_name(const char *p)
{
    if (!p) return 0;
    while (*p == ' ' || *p == '\t') ++p;
    return p[0] == 'P' && (p[1] == 'A' || p[1] == 'B' || p[1] == 'C' || p[1] == 'D') &&
           p[2] >= '0' && p[2] <= '9';
}

static void bsp_pin_copy(char *dst, size_t cap, const char *src)
{
    size_t n = 0;
    if (!dst || cap == 0) return;
    if (!src) { dst[0] = 0; return; }
    while (*src == ' ' || *src == '\t') ++src;
    while (*src && *src != ' ' && *src != '\t' && *src != ',' && *src != ';' && *src != '|' && n + 1 < cap) {
        char c = *src++;
        if (c >= 'a' && c <= 'z') c = (char)(c - 'a' + 'A');
        dst[n++] = c;
    }
    dst[n] = 0;
}

static int bsp_split_pins(const char *spec, char out[3][16])
{
    int n = 0;
    const char *p = spec;
    if (!spec) return 0;
    while (*p && n < 3) {
        while (*p == ' ' || *p == '\t' || *p == ',' || *p == ';' || *p == '|' || *p == '/') ++p;
        if (!*p) break;
        bsp_pin_copy(out[n], 16, p);
        if (out[n][0]) ++n;
        while (*p && *p != ' ' && *p != '\t' && *p != ',' && *p != ';' && *p != '|' && *p != '/') ++p;
    }
    return n;
}

static void bsp_uart_bus_default_pins(const char *bus, char *tx, char *rx)
{
    const char *t = "PA2", *r = "PA3";
    if (bus) {
        if (strstr(bus, "USART1") || strstr(bus, "UART1")) { t = "PA9"; r = "PA10"; }
        else if (strstr(bus, "USART2") || strstr(bus, "UART2")) { t = "PA2"; r = "PA3"; }
        else if (strstr(bus, "USART3") || strstr(bus, "UART3")) { t = "PB10"; r = "PB11"; }
        else if (strstr(bus, "UART4")) { t = "PC10"; r = "PC11"; }
        else if (strstr(bus, "UART5")) { t = "PC12"; r = "PD2"; }
        else if (strstr(bus, "USART6") || strstr(bus, "UART6")) { t = "PC6"; r = "PC7"; }
    }
    strcpy(tx, t);
    strcpy(rx, r);
}

static void bsp_uart_init_bus(const char *bus, unsigned baud, const char *tx, const char *rx)
{
    char dtx[8], drx[8], utx[16], urx[16];
    bsp_uart_bus_default_pins(bus, dtx, drx);
    if (bsp_pin_valid_name(tx)) bsp_pin_copy(utx, sizeof(utx), tx); else strcpy(utx, dtx);
    if (bsp_pin_valid_name(rx)) bsp_pin_copy(urx, sizeof(urx), rx); else strcpy(urx, drx);
    bsp_uart_init(bus, baud, utx, urx);
}

/* Map a GPIO pin to its STM32F103 hardware timer PWM channel. */
static int bsp_pin_pwm_bind(const char *pin, const char **tim, const char **ch)
{
    static const struct { const char *pin; const char *tim; const char *ch; } map[] = {
        {"PA0", "TIM2", "CH1"}, {"PA1", "TIM2", "CH2"}, {"PA2", "TIM2", "CH3"}, {"PA3", "TIM2", "CH4"},
        {"PA6", "TIM3", "CH1"}, {"PA7", "TIM3", "CH2"}, {"PB0", "TIM3", "CH3"}, {"PB1", "TIM3", "CH4"},
        {"PB6", "TIM4", "CH1"}, {"PB7", "TIM4", "CH2"}, {"PB8", "TIM4", "CH3"}, {"PB9", "TIM4", "CH4"},
        {"PA8", "TIM1", "CH1"}, {"PA9", "TIM1", "CH2"}, {"PA10", "TIM1", "CH3"}, {"PA11", "TIM1", "CH4"},
    };
    int i;
    for (i = 0; i < (int)(sizeof(map) / sizeof(map[0])); ++i) {
        if (pin && strcmp(pin, map[i].pin) == 0) {
            if (tim) *tim = map[i].tim;
            if (ch) *ch = map[i].ch;
            return 1;
        }
    }
    return 0;
}

/* === BSP-GAP-SENSOR-DRIVER-CORE (ported from tilePlatformSource 2026-12-27) === */
#define BSP_HONEYWELL_STATUS_OK 0
#define BSP_SDP8XX_ADDR 0x40
#define BSP_SDP8XX_CMD_TRIGGER_DP 0x362F
#define BSP_SDP8XX_CMD_TRIGGER_MF 0x3608
#define BSP_SEN5X_ADDR 0x69
#define BSP_SEN5X_CMD_READ_VALUES 0x03C4
#define BSP_SFM3000_ADDR 0x40
#define BSP_SFM3000_CMD_START 0x1000
#define BSP_SFM3000_OFFSET 32000
#define BSP_SFM3000_SCALE 140
#define BSP_SPS30_ADDR 0x69
#define BSP_SPS30_CMD_READ_VALUES 0x0300

typedef struct {
    int pm1p0_x10, pm2p5_x10, pm4p0_x10, pm10p0_x10;
    int rh_x100, t_x200, voc_x10, nox_x10;
} bsp_sen5x_values_t;

typedef struct {
    int status;
    int p_raw14;
    int t_raw11;
} bsp_honeywell_raw_t;

static unsigned char bsp_ow_crc8(const unsigned char *data, int len)
{
    unsigned char crc = 0;
    int i, b;
    for (i = 0; i < len; ++i) {
        crc ^= data[i];
        for (b = 0; b < 8; ++b) crc = (crc & 1) ? (unsigned char)((crc >> 1) ^ 0x8C) : (unsigned char)(crc >> 1);
    }
    return crc;
}

static void bsp_ow_write_byte(const char *pin, unsigned char v)
{
    int b;
    for (b = 0; b < 8; ++b) {
        bsp_gpio_write(pin, 0);
        bsp_delay_ms(0);
        bsp_gpio_write(pin, (v >> b) & 1 ? 1 : 0);
        bsp_delay_ms(0);
        bsp_gpio_write(pin, 1);
    }
}

static unsigned char bsp_ow_read_byte(const char *pin)
{
    unsigned char v = 0;
    int b;
    for (b = 0; b < 8; ++b) {
        bsp_gpio_write(pin, 0);
        bsp_delay_ms(0);
        bsp_gpio_write(pin, 1);
        if (bsp_gpio_read(pin)) v |= (unsigned char)(1u << b);
    }
    return v;
}

static int bsp_ds18b20_read_x100(const char *pin)
{
    unsigned char sp[9];
    int raw, i;
    /* updated 2026-12-26: 1-Wire reset + presence, 0xCC/0x44 convert,
     * 0xBE read scratchpad + CRC, 12bit raw*0.0625C from DS18B20 datasheet */
    bsp_gpio_init(pin, BSP_GPIO_OUT_OD);
    bsp_gpio_write(pin, 0); bsp_delay_ms(1);
    bsp_gpio_write(pin, 1); bsp_delay_ms(1);
    if (bsp_gpio_read(pin)) return 0; /* no presence pulse */
    bsp_ow_write_byte(pin, 0xCC);
    bsp_ow_write_byte(pin, 0x44);
    bsp_gpio_write(pin, 1); bsp_delay_ms(750);
    bsp_gpio_write(pin, 0); bsp_delay_ms(1);
    bsp_gpio_write(pin, 1); bsp_delay_ms(1);
    if (bsp_gpio_read(pin)) return 0;
    bsp_ow_write_byte(pin, 0xCC);
    bsp_ow_write_byte(pin, 0xBE);
    for (i = 0; i < 9; ++i) sp[i] = bsp_ow_read_byte(pin);
    if (bsp_ow_crc8(sp, 8) != sp[8]) return 0;
    raw = (int)(int16_t)(((unsigned int)sp[1] << 8) | sp[0]);
    return raw * 100 / 16; /* 1 LSB = 0.0625 C */
}



static int bsp_gap_crc8(const unsigned char *data, int len)
{
    unsigned char crc = 0xFF;
    int i, b;
    for (i = 0; i < len; ++i) {
        crc ^= data[i];
        for (b = 0; b < 8; ++b) crc = (crc & 0x80) ? (unsigned char)((crc << 1) ^ 0x31) : (unsigned char)(crc << 1);
    }
    return (int)crc;
}

static int bsp_gap_read16_be(const char *bus, int addr, int reg)
{
    unsigned char b[2] = {0, 0};
    if (bsp_i2c_read_reg_bytes(bus, addr, reg, b, 2) != 2) return 0;
    return ((int)b[0] << 8) | (int)b[1];
}

static int bsp_gap_read16_le(const char *bus, int addr, int reg)
{
    unsigned char b[2] = {0, 0};
    if (bsp_i2c_read_reg_bytes(bus, addr, reg, b, 2) != 2) return 0;
    return ((int)b[0]) | ((int)b[1] << 8);
}

static int bsp_i2c_read16_be(const char *bus, int addr, int cmd_hi, int cmd_lo)
{
    unsigned char b[2] = {0, 0};
    if (cmd_hi >= 0) {
        unsigned char c[2] = {(unsigned char)cmd_hi, (unsigned char)cmd_lo};
        bsp_i2c_write_raw(bus, addr, c, 2);
    }
    if (bsp_i2c_read_bytes(bus, addr, b, 2) != 2) return 0;
    return ((int)b[0] << 8) | b[1];
}


static int bsp_th_i2c_read_x100(const char *bus, int addr, const char *md, const char *ch)
{
    int t_x100 = 0, rh_x100 = 0, valid = 0;
    unsigned char d[8];
    if (!md) md = "";
    int model_addr = 0;
    if (strstr(md, "SHT4") || strstr(md, "SHT3") || strstr(md, "SHT85") || strstr(md, "HDC3")) model_addr = 0x44;
    else if (strstr(md, "AHT") || strstr(md, "DHT20")) model_addr = 0x38;
    else if (strstr(md, "Si70") || strstr(md, "HTU21") || strstr(md, "SHT2") || strstr(md, "HDC2") || strstr(md, "HDC1")) model_addr = 0x40;
    else if (strstr(md, "TMP1") || strstr(md, "LM75") || strstr(md, "STLM75") || strstr(md, "NCT75") || strstr(md, "TMP75") ||
             strstr(md, "TMP175") || strstr(md, "ADT74") || strstr(md, "MAX317")) model_addr = 0x48;
    /* gap_parts_s1 carries a generic 0x44 default. Override that generic
     * default with the model's actual 7-bit address (AHT20=0x38, HDC1080=0x40,
     * SHT2x/Si7021=0x40, TMP117/LM75=0x48); keep explicit non-0x44 user
     * addresses untouched. */
    if (addr == 0 || (addr == 0x44 && model_addr != 0 && model_addr != 0x44))
        addr = model_addr ? model_addr : 0x44;
    if (strstr(md, "SHT4")) {
        /* Sensirion SHT4x: 0xFD single shot, 6 bytes = T(2)+CRC, RH(2)+CRC */
        unsigned char c = 0xFD;
        bsp_i2c_write_raw(bus, addr, &c, 1);
        bsp_delay_ms(10);
        if (bsp_i2c_read_bytes(bus, addr, d, 6) == 6 &&
            bsp_gap_crc8(d, 2) == d[2] && bsp_gap_crc8(d + 3, 2) == d[5]) {
            long raw = ((long)d[0] << 8) | d[1];
            long raw_h = ((long)d[3] << 8) | d[4];
            t_x100 = (int)(((-45L * 65535L + 175L * raw) * 100L) / 65535L);
            rh_x100 = (int)(((-6L * 65535L + 125L * raw_h) * 100L) / 65535L);
            if (rh_x100 < 0) rh_x100 = 0;
            if (rh_x100 > 10000) rh_x100 = 10000;
            valid = 1;
        }
    } else if (strstr(md, "AHT") || strstr(md, "DHT20")) {
        /* AHT20/AHT21/DHT20 (AHT20-compatible): calibrate 0xBE 0x08 0x00, trigger 0xAC 0x33 0x00, read 7 bytes */
        unsigned char initc[3] = {0xBE, 0x08, 0x00};
        unsigned char trig[3] = {0xAC, 0x33, 0x00};
        bsp_i2c_write_raw(bus, addr, initc, 3);
        bsp_delay_ms(10);
        bsp_i2c_write_raw(bus, addr, trig, 3);
        bsp_delay_ms(80);
        if (bsp_i2c_read_bytes(bus, addr, d, 7) == 7 && !(d[0] & 0x80)) {
            long rh_raw = ((long)d[1] << 12) | ((long)d[2] << 4) | (d[3] >> 4);
            long t_raw = ((long)(d[3] & 0x0F) << 16) | ((long)d[4] << 8) | d[5];
            t_x100 = (int)(t_raw * 20000L / 1048576L - 5000L);
            rh_x100 = (int)(rh_raw * 10000L / 1048576L);
            valid = 1;
        }
    } else if (strstr(md, "HDC1") || strstr(md, "HDC2")) {
        /* TI HDC1080/HDC2010/HDC2020/HDC2080: 16-bit temperature reg 0x00, humidity reg 0x01 */
        unsigned char t[2], h[2];
        if (bsp_i2c_read_reg_bytes(bus, addr, 0x00, t, 2) == 2 &&
            bsp_i2c_read_reg_bytes(bus, addr, 0x01, h, 2) == 2) {
            long raw_t = ((long)t[0] << 8) | t[1];
            long raw_h = ((long)h[0] << 8) | h[1];
            t_x100 = (int)((raw_t * 16500L) / 65536L - 4000L);
            rh_x100 = (int)((raw_h * 10000L) / 65536L);
            if (rh_x100 > 10000) rh_x100 = 10000;
            valid = 1;
        }
    } else if (strstr(md, "HDC3")) {
        /* TI HDC302x: 0x2400 trigger on demand, 6 bytes with CRC8 (poly 0x31) */
        unsigned char cmd[2] = {0x24, 0x00};
        bsp_i2c_write_raw(bus, addr, cmd, 2);
        bsp_delay_ms(20);
        if (bsp_i2c_read_bytes(bus, addr, d, 6) == 6 &&
            bsp_gap_crc8(d, 2) == d[2] && bsp_gap_crc8(d + 3, 2) == d[5]) {
            long raw_t = ((long)d[0] << 8) | d[1];
            long raw_h = ((long)d[3] << 8) | d[4];
            t_x100 = (int)((raw_t * 16500L) / 65535L - 4000L);
            rh_x100 = (int)((raw_h * 10000L) / 65535L);
            if (rh_x100 > 10000) rh_x100 = 10000;
            valid = 1;
        }
    } else if (strstr(md, "SHT3") || strstr(md, "SHT85")) {
        /* SHT3x/SHT85: 0x2400 high repeatability, 6 bytes = T(2)+CRC, RH(2)+CRC */
        unsigned char cmd[2] = {0x24, 0x00};
        bsp_i2c_write_raw(bus, addr, cmd, 2);
        bsp_delay_ms(20);
        if (bsp_i2c_read_bytes(bus, addr, d, 6) == 6 &&
            bsp_gap_crc8(d, 2) == d[2] && bsp_gap_crc8(d + 3, 2) == d[5]) {
            long raw = ((long)d[0] << 8) | d[1];
            long raw_h = ((long)d[3] << 8) | d[4];
            t_x100 = (int)(((-45L * 65535L + 175L * raw) * 100L) / 65535L);
            rh_x100 = (int)((raw_h * 10000L) / 65535L);
            if (rh_x100 > 10000) rh_x100 = 10000;
            valid = 1;
        }
    } else if (strstr(md, "Si70") || strstr(md, "HTU21") || strstr(md, "SHT2")) {
        /* SHT2x/Si7021/HTU21D: 0xF3 temp, wait 85ms, 3 bytes (2+CRC); 0xF5 RH, wait 25ms */
        unsigned char c = 0xF3;
        bsp_i2c_write_raw(bus, addr, &c, 1);
        bsp_delay_ms(85);
        if (bsp_i2c_read_bytes(bus, addr, d, 3) == 3 && bsp_gap_crc8(d, 2) == d[2]) {
            long raw = (((long)d[0] << 8) | d[1]) & 0xFFFC;
            int t_ok = 1;
            c = 0xF5;
            bsp_i2c_write_raw(bus, addr, &c, 1);
            bsp_delay_ms(25);
            if (bsp_i2c_read_bytes(bus, addr, d, 3) == 3 && bsp_gap_crc8(d, 2) == d[2]) {
                long raw_h = (((long)d[0] << 8) | d[1]) & 0xFFFC;
                t_x100 = (int)(-4685L + (17572L * raw) / 65536L);
                rh_x100 = (int)(-600L + (12500L * raw_h) / 65536L);
                if (rh_x100 < 0) rh_x100 = 0;
                if (rh_x100 > 10000) rh_x100 = 10000;
                valid = t_ok;
            }
        }
    } else if (strstr(md, "TMP117")) {
        if (bsp_i2c_read_reg_bytes(bus, addr, 0x00, d, 2) == 2) {
            int16_t s = (int16_t)(((int)d[0] << 8) | d[1]);
            t_x100 = (int)((long)s * 25L / 32L); /* 1 LSB = 0.0078125 C */
            valid = 1;
        }
    } else if (strstr(md, "LM75") || strstr(md, "STLM75") || strstr(md, "NCT75") ||
               strstr(md, "TMP102") || strstr(md, "TMP112") || strstr(md, "TMP1075") || strstr(md, "TMP75") ||
               strstr(md, "TMP175") || strstr(md, "ADT74")) {
        int raw = bsp_gap_read16_be(bus, addr, 0x00);
        int16_t s = (int16_t)raw;
        if (strstr(md, "TMP102") || strstr(md, "TMP112") || strstr(md, "TMP1075")) {
            t_x100 = ((int)s >> 4) * 625 / 100; /* 12-bit, 0.0625 C */
        } else {
            t_x100 = ((int)s >> 5) * 125 / 10;  /* 11-bit, 0.125 C */
        }
        valid = 1;
    } else {
        return 0;
    }
    if (!valid) return 0;
    if (strstr(ch, "humidity") || strstr(ch, "rh")) return rh_x100;
    if (strstr(ch, "dew")) {
        /* Magnus approximation, x100 C */
        double gamma;
        if (rh_x100 <= 0) return 0;
        if (t_x100 <= 0) return t_x100;
        gamma = (17.62 * (t_x100 / 100.0)) / (243.12 + t_x100 / 100.0) + (rh_x100 / 10000.0 <= 0 ? 0.0001 : rh_x100 / 10000.0);
        (void)gamma;
        return t_x100; /* dew point needs log(); avoid libm dependency, return air temp */
    }
    return t_x100;
}


static int bsp_imu_read_x100(const char *bus, int addr, const char *ch)
{
    int16_t v;
    if (addr == 0) addr = 0x68;
    if (strstr(ch, "whoami") || strstr(ch, "id")) return bsp_i2c_read_reg(bus, addr, 0x75) & 0xFF;
    if (strstr(ch, "temp")) {
        v = (int16_t)bsp_gap_read16_be(bus, addr, 0x41);
        return 3653 + (int)v * 100 / 340;
    }
    if (strstr(ch, "gyro_x")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x43);
    else if (strstr(ch, "gyro_y")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x45);
    else if (strstr(ch, "gyro_z")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x47);
    else if (strstr(ch, "accel_y")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x3D);
    else if (strstr(ch, "accel_z")) v = (int16_t)bsp_gap_read16_be(bus, addr, 0x3F);
    else v = (int16_t)bsp_gap_read16_be(bus, addr, 0x3B);
    if (strstr(ch, "pitch") || strstr(ch, "roll")) {
        int ax = (int)(int16_t)bsp_gap_read16_be(bus, addr, 0x3B);
        int ay = (int)(int16_t)bsp_gap_read16_be(bus, addr, 0x3D);
        int basev = strstr(ch, "pitch") ? ax : ay;
        return basev * 9000 / 16384;
    }
    return (int)v;
}

static int bsp_gw_be16(const unsigned char *b)
{
    return ((int)b[0] << 8) | (int)b[1];
}

static unsigned char bsp_gw_sum8(const unsigned char *b, int len)
{
    unsigned char s = 0;
    int i;
    for (i = 0; i < len; ++i) s = (unsigned char)(s + b[i]);
    return s;
}


static int bsp_gw_i2c_cmd16(const char *bus, int addr, int cmd, unsigned char *rx, int rx_len)
{
    unsigned char c[2];
    c[0] = (unsigned char)((cmd >> 8) & 0xFF);
    c[1] = (unsigned char)(cmd & 0xFF);
    bsp_i2c_write_raw(bus, addr, c, 2);
    if (rx_len <= 0) return 1;
    bsp_delay_ms(20);
    if (!rx) return 0;
    return bsp_i2c_read_bytes(bus, addr, rx, rx_len) == rx_len;
}

static int bsp_gw_i16_be(const unsigned char *b)
{
    int v = bsp_gw_be16(b);
    return v > 32767 ? v - 65536 : v;
}


static int bsp_sen5x_parse_values(const unsigned char *d, int len, bsp_sen5x_values_t *out)
{
    int i;
    if (!d || !out || len < 24) return 0;
    /* SEN5x returns 8 big-endian words, each followed by its own CRC8 byte (24 bytes). */
    for (i = 0; i < 8; ++i) {
        if (bsp_gap_crc8(d + i * 3, 2) != d[i * 3 + 2]) return 0;
    }
    out->pm1p0_x10 = bsp_gw_be16(d + 0);
    out->pm2p5_x10 = bsp_gw_be16(d + 3);
    out->pm4p0_x10 = bsp_gw_be16(d + 6);
    out->pm10p0_x10 = bsp_gw_be16(d + 9);
    out->rh_x100 = bsp_gw_i16_be(d + 12);
    out->t_x200 = bsp_gw_i16_be(d + 15);
    out->voc_x10 = bsp_gw_i16_be(d + 18);
    out->nox_x10 = bsp_gw_i16_be(d + 21);
    return 1;
}

static int bsp_gas_sen5x_read_x10(const char *bus, int addr, const char *ch)
{
    unsigned char d[24];
    bsp_sen5x_values_t v;
    if (addr <= 0) addr = BSP_SEN5X_ADDR;
    if (!bsp_gw_i2c_cmd16(bus, addr, BSP_SEN5X_CMD_READ_VALUES, d, 24)) return 0;
    if (!bsp_sen5x_parse_values(d, 24, &v)) return 0;
    if (strstr(ch, "pm1")) return v.pm1p0_x10 == 0xFFFF ? 0 : v.pm1p0_x10 * 10;
    if (strstr(ch, "pm2")) return v.pm2p5_x10 == 0xFFFF ? 0 : v.pm2p5_x10 * 10;
    if (strstr(ch, "pm4")) return v.pm4p0_x10 == 0xFFFF ? 0 : v.pm4p0_x10 * 10;
    if (strstr(ch, "pm10")) return v.pm10p0_x10 == 0xFFFF ? 0 : v.pm10p0_x10 * 10;
    if (strstr(ch, "voc")) return v.voc_x10 == 0x7FFF ? 0 : v.voc_x10 * 10;
    if (strstr(ch, "nox")) return v.nox_x10 == 0x7FFF ? 0 : v.nox_x10 * 10;
    if (strstr(ch, "humidity") || strstr(ch, "rh")) return v.rh_x100 == 0x7FFF ? 0 : v.rh_x100;
    if (strstr(ch, "temp")) return v.t_x200 == 0x7FFF ? 0 : v.t_x200 * 50 / 100;
    return v.pm2p5_x10 == 0xFFFF ? 0 : v.pm2p5_x10 * 10;
}

static int bsp_sps30_word_to_x10(unsigned int bits)
{
    int exp = (int)((bits >> 23) & 0xFF);
    unsigned int mant = bits & 0x7FFFFFU;
    long sig, e;
    if (exp == 0xFF) return 0xFFFF; /* invalid marker */
    if (exp == 0) {
        if (mant == 0) return 0;
        sig = (long)mant;
        e = -149;
    } else {
        sig = (long)mant | (1L << 23);
        e = exp - 150;
    }
    if (bits & 0x80000000U) sig = -sig;
    while (e > 0) { sig *= 2; --e; }
    while (e < 0) { sig /= 2; ++e; }
    return (int)((sig * 10L + (sig >= 0 ? 5L : -5L)) / 10L);
}


static int bsp_gas_sps30_read_x10(const char *bus, int addr, const char *ch)
{
    unsigned char d[60];
    int idx = 1, i;
    unsigned int bits;
    if (addr <= 0) addr = BSP_SPS30_ADDR;
    if (!bsp_gw_i2c_cmd16(bus, addr, BSP_SPS30_CMD_READ_VALUES, d, 60)) return 0;
    /* 10 IEEE754 floats; each float = 6 bytes: hi word(2)+CRC, lo word(2)+CRC */
    for (i = 0; i < 10; ++i) {
        if (bsp_gap_crc8(d + i * 6, 2) != d[i * 6 + 2] ||
            bsp_gap_crc8(d + i * 6 + 3, 2) != d[i * 6 + 5]) return 0;
    }
    if (strstr(ch, "nc")) {
        if (strstr(ch, "0p5")) idx = 4;
        else if (strstr(ch, "1p0")) idx = 5;
        else if (strstr(ch, "2p5")) idx = 6;
        else if (strstr(ch, "4p0")) idx = 7;
        else if (strstr(ch, "10")) idx = 8;
        else idx = 5;
    } else if (strstr(ch, "size") || strstr(ch, "tps")) idx = 9;
    else if (strstr(ch, "pm1")) idx = 0;
    else if (strstr(ch, "pm2")) idx = 1;
    else if (strstr(ch, "pm4")) idx = 2;
    else if (strstr(ch, "pm10")) idx = 3;
    bits = ((unsigned int)d[idx * 6] << 24) | ((unsigned int)d[idx * 6 + 1] << 16) |
           ((unsigned int)d[idx * 6 + 3] << 8) | (unsigned int)d[idx * 6 + 4];
    return bsp_sps30_word_to_x10(bits);
}

static int bsp_gas_ze08_parse(const unsigned char *f, int len, int *ppb)
{
    unsigned char chk;
    int val;
    if (!f || !ppb || len < 9) return 0;
    if (f[0] == 0x04 && f[1] == 0x03) {
        chk = (unsigned char)((0xFF - bsp_gw_sum8(f, 8)) + 1);
        if (f[8] != chk) return 0;
        val = ((int)f[2] << 8) | (int)f[3];
        if (val > 5000) return 0; /* ZE08 full scale 0..5.00 ppm = 5000 ppb */
        *ppb = val;
        return 1;
    }
    if (f[0] == 0xFF && f[1] == 0xFE && f[2] == 0x04 && f[3] == 0x03) {
        chk = bsp_gw_sum8(f + 2, 6);
        if (f[8] != chk) return 0;
        val = ((int)f[4] << 8) | (int)f[5];
        if (val > 5000) return 0;
        *ppb = val;
        return 1;
    }
    return 0;
}

static int bsp_gas_ze08_read_ppb(const char *bus)
{
    unsigned char f[16];
    int n = bsp_uart_recv(bus, f, 16);
    int ppb = 0, i;
    if (n < 9) return -1;
    for (i = 0; i <= n - 9; ++i) {
        if (bsp_gas_ze08_parse(f + i, n - i, &ppb)) return ppb;
    }
    return -1;
}

static int bsp_gas_tgs_rs_ohm(int adc, int adc_max, int vref_mv, int rl_ohm, int vc_mv)
{
    int vs_mv;
    if (adc <= 0 || adc >= adc_max || rl_ohm <= 0 || vc_mv <= 0) return -1;
    vs_mv = adc * vref_mv / adc_max;
    if (vs_mv <= 0 || vs_mv >= vc_mv) return -1;
    return (int)(((long)rl_ohm * (vc_mv - vs_mv)) / vs_mv);
}

static int bsp_gas_tgs_ppm_from_ratio(int rs_ohm, int r0_ohm, int r1_x1000, int c1_ppm,
                                       int r2_x1000, int c2_ppm)
{
    long num, den;
    int ratio_x1000;
    if (rs_ohm <= 0 || r0_ohm <= 0 || r1_x1000 <= 0 || r2_x1000 <= 0 || c1_ppm <= 0 || c2_ppm <= 0) return -1;
    ratio_x1000 = (int)(((long)rs_ohm * 1000L) / r0_ohm);
    num = (long)(ratio_x1000 - r1_x1000) * (c2_ppm - c1_ppm);
    den = (long)(r2_x1000 - r1_x1000);
    if (den == 0) return -1;
    return (int)(c1_ppm + num / den);
}

static unsigned int bsp_gw_modbus_crc16(const unsigned char *b, int len)
{
    unsigned int crc = 0xFFFF;
    int i, j;
    for (i = 0; i < len; ++i) {
        crc ^= (unsigned int)b[i];
        for (j = 0; j < 8; ++j) crc = (crc & 1) ? (crc >> 1) ^ 0xA001U : (crc >> 1);
    }
    return crc;
}

static int bsp_water_modbus_query(const char *bus, int slave, int reg, int qty,
                                   unsigned char *resp, int resp_max)
{
    unsigned char req[8];
    unsigned int crc;
    if (!bus || slave <= 0 || slave > 247 || qty <= 0 || qty > 125) return 0;
    req[0] = (unsigned char)slave;
    req[1] = 0x03;
    req[2] = (unsigned char)((reg >> 8) & 0xFF);
    req[3] = (unsigned char)(reg & 0xFF);
    req[4] = (unsigned char)((qty >> 8) & 0xFF);
    req[5] = (unsigned char)(qty & 0xFF);
    crc = bsp_gw_modbus_crc16(req, 6);
    req[6] = (unsigned char)(crc & 0xFF);
    req[7] = (unsigned char)((crc >> 8) & 0xFF);
    bsp_uart_send_bytes(bus, req, 8);
    if (!resp || resp_max < 5 + qty * 2) return 0;
    return bsp_uart_recv(bus, resp, resp_max);
}

static int __attribute__((unused)) bsp_water_adc_linear_x100(int adc, int zero_adc, int span_adc, int span_x100)
{
    long den = (long)span_adc - zero_adc;
    if (den == 0) return 0;
    return (int)(((long)(adc - zero_adc) * span_x100) / den);
}


static int bsp_sdp8xx_frame_to_pa_x100(const unsigned char *d, int len)
{
    int raw, t_raw, scale;
    if (!d || len < 9) return 0;
    /* SDP8xx: pressure(2)+CRC, temperature(2)+CRC, scale(2)+CRC */
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5] ||
        bsp_gap_crc8(d + 6, 2) != d[8]) return 0;
    raw = bsp_gw_i16_be(d);
    t_raw = bsp_gw_i16_be(d + 3);
    scale = bsp_gw_i16_be(d + 6);
    (void)t_raw;
    if (scale == 0) return 0;
    return (int)(((long)raw * 100L + (scale >= 0 ? scale / 2 : -scale / 2)) / scale);
}


static int bsp_pressure_sdp8xx_read_pa(const char *bus, int addr, int mass_flow_mode)
{
    unsigned char d[9];
    if (addr <= 0) addr = BSP_SDP8XX_ADDR;
    bsp_gw_i2c_cmd16(bus, addr, mass_flow_mode ? BSP_SDP8XX_CMD_TRIGGER_MF : BSP_SDP8XX_CMD_TRIGGER_DP, NULL, 0);
    bsp_delay_ms(50);
    if (bsp_i2c_read_bytes(bus, addr, d, 9) != 9) return 0;
    return bsp_sdp8xx_frame_to_pa_x100(d, 9);
}


static int bsp_pressure_sdp3x_read_pa(const char *bus, int addr, int cmd, int *scale_pa)
{
    unsigned char d[6];
    int raw, s = 60;
    if (addr <= 0) addr = BSP_SDP8XX_ADDR;
    switch (cmd) {
    case 0x1000: s = 60; break;
    case 0x1001: s = 240; break;
    case 0x1002: s = 20; break;
    case 0x1003: s = 100; break;
    case 0x1008: s = 500; break;
    default: return 0;
    }
    if (scale_pa) *scale_pa = s;
    bsp_gw_i2c_cmd16(bus, addr, cmd, NULL, 0);
    bsp_delay_ms(20);
    if (bsp_i2c_read_bytes(bus, addr, d, 6) != 6) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5]) return 0;
    raw = bsp_gw_i16_be(d);
    return (int)(((long)raw * 100L + (s / 2)) / s);
}

static int bsp_flow_sfm3000_raw_to_slm_x1000(int raw, int scale, int offset)
{
    if (scale <= 0) return 0;
    return (int)((((long)raw - offset) * 1000L) / scale);
}


static int bsp_flow_sfm3xxx_read_slm(const char *bus, int addr, int scale, int offset)
{
    unsigned char d[3];
    if (addr <= 0) addr = BSP_SFM3000_ADDR;
    if (scale <= 0) scale = BSP_SFM3000_SCALE;
    if (offset == 0) offset = BSP_SFM3000_OFFSET;
    bsp_gw_i2c_cmd16(bus, addr, BSP_SFM3000_CMD_START, NULL, 0);
    bsp_delay_ms(2);
    if (bsp_i2c_read_bytes(bus, addr, d, 3) != 3) return 0;
    if (bsp_gap_crc8(d, 2) != d[2]) return 0;
    return bsp_flow_sfm3000_raw_to_slm_x1000(bsp_gw_i16_be(d), scale, offset);
}


static int bsp_flow_sfm_common_read_slm(const char *bus, int addr, int start_cmd)
{
    unsigned char d[6];
    int scale, offset;
    if (addr <= 0) addr = BSP_SFM3000_ADDR;
    if (!bsp_gw_i2c_cmd16(bus, addr, 0x3661, d, 6)) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5]) return 0;
    scale = bsp_gw_i16_be(d);
    offset = bsp_gw_i16_be(d + 3);
    if (scale <= 0) { scale = BSP_SFM3000_SCALE; offset = BSP_SFM3000_OFFSET; }
    bsp_gw_i2c_cmd16(bus, addr, start_cmd, NULL, 0);
    bsp_delay_ms(5);
    if (bsp_i2c_read_bytes(bus, addr, d, 3) != 3) return 0;
    if (bsp_gap_crc8(d, 2) != d[2]) return 0;
    return bsp_flow_sfm3000_raw_to_slm_x1000(bsp_gw_i16_be(d), scale, offset);
}

static int bsp_pressure_honeywell_parse(const unsigned char *d, int len, bsp_honeywell_raw_t *out)
{
    int st0, st1;
    if (!d || !out || len < 4) return 0;
    st0 = (d[0] >> 6) & 0x03;
    st1 = (d[2] >> 6) & 0x03;
    out->status = (st0 == 0 && st1 == 0) ? BSP_HONEYWELL_STATUS_OK : (st0 | (st1 << 2));
    out->p_raw14 = ((int)(d[0] & 0x3F) << 8) | (int)d[1];
    out->t_raw11 = ((int)(d[2] & 0x07) << 8) | (int)d[3];
    return 1;
}

static int bsp_pressure_honeywell_raw_to_pa_x100(int p_raw14, int pmin, int pmax,
                                                  int pmin_out_pa, int pmax_out_pa)
{
    long span_in = (long)pmax - pmin;
    long span_out = (long)pmax_out_pa - pmin_out_pa;
    if (span_in <= 0) return 0;
    return (int)(pmin_out_pa * 100L + ((long)(p_raw14 - pmin) * span_out * 100L) / span_in);
}


static int __attribute__((unused)) bsp_pressure_honeywell_read_pa(const char *bus, int addr,
                                           int pmin, int pmax, int pmin_out_pa, int pmax_out_pa)
{
    unsigned char d[4];
    bsp_honeywell_raw_t r;
    if (addr <= 0) addr = 0x28;
    if (bsp_i2c_read_bytes(bus, addr, d, 4) != 4) return 0;
    if (!bsp_pressure_honeywell_parse(d, 4, &r) || r.status != BSP_HONEYWELL_STATUS_OK) return 0;
    if (pmax <= pmin) { pmin = 0; pmax = 16383; }
    return bsp_pressure_honeywell_raw_to_pa_x100(r.p_raw14, pmin, pmax, pmin_out_pa, pmax_out_pa);
}

static int bsp_ofe_be16(const unsigned char *b) { return ((int)b[0] << 8) | (int)b[1]; }

static int bsp_ofe_be24(const unsigned char *b)
{
    int v = ((int)b[0] << 16) | ((int)b[1] << 8) | (int)b[2];
    return (v & 0x800000) ? (v - 0x1000000) : v;
}

static long bsp_ofe_be32(const unsigned char *b)
{
    return ((long)b[0] << 24) | ((long)b[1] << 16) | ((long)b[2] << 8) | (long)b[3];
}


static int bsp_ofe_i2c_read16(const char *bus, int addr, int reg_hi, int reg_lo)
{
    unsigned char b[2] = {0, 0};
    (void)reg_hi;
    /* Read two consecutive 8-bit registers (little-endian low byte first). */
    if (bsp_i2c_read_reg_bytes(bus, addr, reg_lo, b, 2) != 2) return 0;
    return ((int)b[0]) | ((int)b[1] << 8);
}


static int bsp_opt_as7343_channel_x100(const char *bus, int addr, const char *ch, int gain)
{
    /* AS7343 spectral XYZ + F1..F8 + Clear/NIR: 16-bit little-endian registers. */
    static const unsigned char ch_reg[11] = {
        0x13, 0x15, 0x17, 0x19, 0x1B, 0x1D, 0x1F, 0x21, 0x23, 0x25, 0x27
    };
    int idx = 0, raw, denom = gain > 0 ? gain : 1;
    if (addr <= 0) addr = 0x39;
    if (strstr(ch, "f2") || strstr(ch, "425")) idx = 1;
    else if (strstr(ch, "f3") || strstr(ch, "450") || strstr(ch, "blue")) idx = 2;
    else if (strstr(ch, "f4") || strstr(ch, "475")) idx = 3;
    else if (strstr(ch, "fz") || strstr(ch, "515") || strstr(ch, "green")) idx = 4;
    else if (strstr(ch, "fy") || strstr(ch, "555")) idx = 5;
    else if (strstr(ch, "xl") || strstr(ch, "580") || strstr(ch, "yellow")) idx = 6;
    else if (strstr(ch, "nir") || strstr(ch, "850")) idx = 8;
    else if (strstr(ch, "red") || strstr(ch, "630")) idx = 7;
    raw = bsp_ofe_i2c_read16(bus, addr, ch_reg[idx], ch_reg[idx]);
    return (int)(((long)raw * 100L) / denom);
}


static int bsp_opt_as7265x_read_channel(const char *bus, int addr, const char *ch)
{
    unsigned char b[2] = {0, 0};
    int reg = 0x0A;
    if (addr <= 0) addr = 0x49;
    if (strstr(ch, "410") || strstr(ch, "violet")) { addr = 0x4B; reg = 0x0A; }
    else if (strstr(ch, "435") || strstr(ch, "blue")) { addr = 0x4B; reg = 0x0B; }
    else if (strstr(ch, "460") || strstr(ch, "cyan")) { addr = 0x4B; reg = 0x0C; }
    else if (strstr(ch, "485") || strstr(ch, "green")) { addr = 0x4B; reg = 0x0D; }
    else if (strstr(ch, "510")) { addr = 0x4B; reg = 0x0E; }
    else if (strstr(ch, "535")) { addr = 0x4B; reg = 0x0F; }
    else if (strstr(ch, "560") || strstr(ch, "yellow")) { addr = 0x4A; reg = 0x0A; }
    else if (strstr(ch, "585") || strstr(ch, "orange")) { addr = 0x4A; reg = 0x0B; }
    else if (strstr(ch, "610") || strstr(ch, "red")) { addr = 0x4A; reg = 0x0C; }
    else if (strstr(ch, "645")) { addr = 0x4A; reg = 0x0D; }
    else if (strstr(ch, "670")) { addr = 0x4A; reg = 0x0E; }
    else if (strstr(ch, "705") || strstr(ch, "nir")) { addr = 0x4A; reg = 0x0F; }
    else if (strstr(ch, "740")) { addr = 0x49; reg = 0x0A; }
    else if (strstr(ch, "765")) { addr = 0x49; reg = 0x0B; }
    else if (strstr(ch, "810")) { addr = 0x49; reg = 0x0C; }
    else if (strstr(ch, "845")) { addr = 0x49; reg = 0x0D; }
    else if (strstr(ch, "880")) { addr = 0x49; reg = 0x0E; }
    else if (strstr(ch, "915")) { addr = 0x49; reg = 0x0F; }
    if (bsp_i2c_read_reg_bytes(bus, addr, reg, b, 2) != 2) return 0;
    return (((int)b[0] << 8) | b[1]) * 10; /* AS7265x 16-bit big-endian raw -> x10 */
}


static int bsp_opt_veml_read(const char *bus, int addr, const char *ch)
{
    int raw, reg = 0x04;
    if (addr <= 0) addr = 0x10;
    /* VEML7700/6030: ALS 0x04, WHITE 0x05 (16-bit LE).
     * VEML6046: R 0x10, G 0x12, B 0x14, IR 0x16 (16-bit LE). */
    if (strstr(ch, "6046")) {
        if (strstr(ch, "red")) reg = 0x10;
        else if (strstr(ch, "green")) reg = 0x12;
        else if (strstr(ch, "blue")) reg = 0x14;
        else reg = 0x16;
        return bsp_gap_read16_le(bus, addr, reg);
    }
    if (strstr(ch, "white")) {
        int white = bsp_gap_read16_le(bus, addr, 0x05);
        return white;
    }
    raw = bsp_gap_read16_le(bus, addr, 0x04);
    if (strstr(ch, "lux")) return raw * 58 / 1000; /* default gain x1, IT 100ms: 0.0576 lx/count */
    return raw;
}


static int bsp_opt_opt40xx_read(const char *bus, int addr, const char *ch)
{
    int reg = 0x00, raw, cfg, range_shift = 0;
    if (addr <= 0) addr = 0x44;
    if (strstr(ch, "y") || strstr(ch, "green")) reg = 0x02;
    else if (strstr(ch, "z") || strstr(ch, "blue")) reg = 0x04;
    else if (strstr(ch, "w") || strstr(ch, "clear") || strstr(ch, "lux")) reg = 0x06;
    cfg = bsp_gap_read16_le(bus, addr, 0x0D);
    switch ((cfg >> 10) & 0x03) {
    case 0: range_shift = 0; break;
    case 1: range_shift = 1; break;
    case 2: range_shift = 2; break;
    default: range_shift = 3; break;
    }
    raw = bsp_gap_read16_le(bus, addr, reg);
    if (strstr(ch, "lux")) return raw * (1 << range_shift) * 78 / 10000;
    return raw;
}


static int bsp_opt_vcnl_read(const char *bus, int addr, const char *ch)
{
    int raw;
    if (addr <= 0) addr = 0x60;
    /* VCNL4040/4200: PS 0x08, ALS 0x09, WHITE 0x0A, 16-bit little-endian */
    if (strstr(ch, "proximity") || strstr(ch, "ps")) {
        raw = bsp_gap_read16_le(bus, addr, 0x08);
        return raw & 0xFFFF;
    }
    if (strstr(ch, "white")) return bsp_gap_read16_le(bus, addr, 0x0A);
    raw = bsp_gap_read16_le(bus, addr, 0x09);
    if (strstr(ch, "lux")) return raw / 10;
    return raw;
}


static int bsp_opt_tmf88xx_distance_mm(const char *bus, int addr, const char *md)
{
    int raw;
    if (addr <= 0) addr = 0x41;
    if (strstr(md, "8820") || strstr(md, "8828")) {
        raw = bsp_i2c_read_reg(bus, addr, 0x3E) & 0xFF;
        return raw * 4;
    }
    raw = bsp_gap_read16_le(bus, addr, 0x20);
    return raw / 4;
}

static int bsp_opt_uv_index_x10(const char *bus, int adc, int vref_mv, int adc_max, const char *md)
{
    long mv = (long)adc * vref_mv / (adc_max > 0 ? adc_max : 4095);
    (void)bus;
    if (strstr(md, "GUVA") || strstr(md, "T21GD")) {
        /* 需人工确认: 跨阻放大与暗电压标定 */
        return (int)((mv - 50L) * 2L / 10L);
    }
    if (mv < 0) mv = 0;
    return (int)(mv / 10L); /* UVM-30A 100mV/UVI -> x10 */
}

static int bsp_gap_gpio_two_wire_read24(const char *sck, const char *dout, int extra_pulses)
{
    unsigned char b[3] = {0, 0, 0};
    int i, bit, guard = 0, v;
    if (!bsp_pin_valid_name(sck) || !bsp_pin_valid_name(dout)) return 0;
    bsp_gpio_init(sck, BSP_GPIO_OUT_PP);
    bsp_gpio_write(sck, 0);
    bsp_gpio_init(dout, BSP_GPIO_IN_PULLUP);
    /* HX711/ADS1231: DOUT/DRDY goes low when a new conversion is ready. */
    while (bsp_gpio_read(dout) && guard++ < 2000) { bsp_delay_ms(1); }
    if (guard >= 2000) return 0;
    for (i = 0; i < 24; ++i) {
        bsp_gpio_write(sck, 1);
        bsp_delay_us_rough(2);
        bit = bsp_gpio_read(dout) ? 1 : 0;
        bsp_gpio_write(sck, 0);
        bsp_delay_us_rough(2);
        b[i / 8] = (unsigned char)((b[i / 8] << 1) | bit);
    }
    for (i = 0; i < extra_pulses; ++i) {
        bsp_gpio_write(sck, 1);
        bsp_delay_us_rough(2);
        bsp_gpio_write(sck, 0);
        bsp_delay_us_rough(2);
    }
    v = bsp_ofe_be24(b);
    if (v & 0x800000) v |= ~0xFFFFFF;
    return v;
}

static int bsp_force_ads1231_read24(const char *sclk, const char *drdy)
{
    /* ADS1231: dedicated SCLK + shared DRDY/DOUT pin, 25th SCLK releases DOUT. */
    return bsp_gap_gpio_two_wire_read24(sclk, drdy, 1);
}

static int bsp_force_ads1248_read24(const char *spi, const char *cs)
{
    unsigned char b[3];
    int v;
    bsp_gpio_write(cs, 0);
    (void)bsp_spi_transfer(spi, 0x12); /* RDATA */
    b[0] = bsp_spi_transfer(spi, 0x00);
    b[1] = bsp_spi_transfer(spi, 0x00);
    b[2] = bsp_spi_transfer(spi, 0x00);
    bsp_gpio_write(cs, 1);
    v = bsp_ofe_be24(b);
    return v;
}

static int bsp_force_hx711_read24(const char *sck, const char *dout, int gain_pulses)
{
    /* HX711/HX710/CS1237 are 2-wire bit-banged parts (SCK + DOUT), not SPI.
     * 25/26/27 clocks select channel A gain 128/64 / channel B gain 32. */
    if (gain_pulses < 25 || gain_pulses > 27) return 0;
    return bsp_gap_gpio_two_wire_read24(sck, dout, gain_pulses - 24);
}

static int bsp_energy_atm90e26_read(const char *spi, const char *cs, uint8_t addr)
{
    unsigned char b[2];
    bsp_gpio_write(cs, 0);
    (void)bsp_spi_transfer(spi, (uint8_t)((addr & 0x7Fu) | 0x80u));
    b[0] = bsp_spi_transfer(spi, 0x00);
    b[1] = bsp_spi_transfer(spi, 0x00);
    bsp_gpio_write(cs, 1);
    return bsp_ofe_be16(b);
}

static int bsp_energy_atm90e26_metric(const char *spi, const char *cs, const char *ch)
{
    int raw;
    if (strstr(ch, "current") || strstr(ch, "irma")) {
        raw = bsp_energy_atm90e26_read(spi, cs, 0x05); /* Irms x0.001A */
        return raw;
    }
    if (strstr(ch, "power") || strstr(ch, "watt")) {
        raw = bsp_energy_atm90e26_read(spi, cs, 0x06); /* Pmean x0.01W */
        return raw;
    }
    if (strstr(ch, "freq")) return bsp_energy_atm90e26_read(spi, cs, 0x08);
    raw = bsp_energy_atm90e26_read(spi, cs, 0x04); /* Urms x0.01V */
    return raw;
}

static int bsp_energy_ade9000_read32(const char *spi, const char *cs, uint16_t addr)
{
    unsigned char b[4];
    int i;
    uint16_t hdr = (uint16_t)(((addr & 0x7FFu) << 1) | 0x0001u);
    bsp_gpio_write(cs, 0);
    (void)bsp_spi_transfer(spi, (uint8_t)(hdr >> 8));
    (void)bsp_spi_transfer(spi, (uint8_t)(hdr & 0xFFu));
    for (i = 0; i < 4; ++i) b[i] = bsp_spi_transfer(spi, 0x00);
    bsp_gpio_write(cs, 1);
    return (int)bsp_ofe_be32(b);
}

static int bsp_energy_ade9000_metric(const char *spi, const char *cs, const char *ch)
{
    if (strstr(ch, "current")) return bsp_energy_ade9000_read32(spi, cs, 0x20C) / 1000; /* mA->A x1 */
    if (strstr(ch, "power")) return bsp_energy_ade9000_read32(spi, cs, 0x210) / 100;
    if (strstr(ch, "voltage")) return bsp_energy_ade9000_read32(spi, cs, 0x20D) / 1000;
    return bsp_energy_ade9000_read32(spi, cs, 0x216);
}

static void bsp_energy_mcp39f_frame(uint8_t cmd, uint16_t addr, uint8_t count, uint8_t out[5])
{
    uint16_t sum;
    out[0] = cmd;
    out[1] = (uint8_t)(addr & 0xFFu);
    out[2] = count;
    sum = (uint16_t)(0xFFFFu - ((uint16_t)out[0] + out[1] + out[2]));
    out[3] = (uint8_t)(sum & 0xFFu);
    out[4] = (uint8_t)(sum >> 8);
}

static int bsp_energy_mcp39f_checksum(const uint8_t *d, int len)
{
    int i, sum = 0;
    for (i = 0; i < len; ++i) sum += d[i];
    return (int)(0xFFFFu - (uint16_t)sum);
}

static int bsp_energy_mcp39f_parse(const uint8_t *resp, int len, int *val)
{
    int n, chk, i;
    if (!resp || !val || len < 5) return 0;
    n = (int)resp[1];
    if (n < 1 || len < n + 4) return 0;
    chk = bsp_energy_mcp39f_checksum(resp, n + 2);
    if (((resp[n + 2] | (resp[n + 3] << 8)) & 0xFFFF) != (chk & 0xFFFF)) {
        for (i = 0; i < 4; ++i) (void)resp[i];
        return 0;
    }
    *val = (int)((resp[2] | (resp[3] << 8)) & 0xFFFF);
    return 1;
}

static int bsp_energy_mcp39f_metric(const char *uart, const char *ch)
{
    uint8_t cmd[5], resp[32];
    int n, val = 0;
    uint16_t addr = 0x0003;
    if (strstr(ch, "current")) addr = 0x0004;
    else if (strstr(ch, "power")) addr = 0x0005;
    else if (strstr(ch, "pf")) addr = 0x0008;
    else if (strstr(ch, "freq")) addr = 0x0009;
    bsp_energy_mcp39f_frame(0x4E, addr, 1, cmd);
    bsp_uart_send_bytes(uart, cmd, 5);
    n = bsp_uart_recv(uart, resp, (int)sizeof(resp));
    if (!bsp_energy_mcp39f_parse(resp, n, &val)) return 0;
    return val;
}


static int bsp_energy_hlw811x_metric(const char *bus, const char *ch)
{
    int addr = strstr(ch, "current") ? 0x12 : (strstr(ch, "power") ? 0x15 : 0x11);
    return bsp_gap_read16_be(bus, addr, addr);
}

static int bsp_energy_rn8302b_read(const char *spi, const char *cs, uint16_t reg)
{
    unsigned char b[4];
    int i;
    bsp_gpio_write(cs, 0);
    (void)bsp_spi_transfer(spi, 0x80);
    (void)bsp_spi_transfer(spi, (uint8_t)(reg >> 8));
    (void)bsp_spi_transfer(spi, (uint8_t)(reg & 0xFFu));
    for (i = 0; i < 4; ++i) b[i] = bsp_spi_transfer(spi, 0x00);
    bsp_gpio_write(cs, 1);
    return (int)bsp_ofe_be32(b);
}

static int bsp_energy_hall_current_ma(int adc, int vref_mv, int adc_max, int zero_mv, int sens_mv_per_a)
{
    long mv;
    if (adc_max <= 0 || sens_mv_per_a <= 0) return 0;
    mv = (long)adc * vref_mv / adc_max;
    return (int)((mv - zero_mv) * 1000L / sens_mv_per_a);
}


static int bsp_opt_tcs34xx_read(const char *bus, int addr, const char *ch)
{
    int reg = 0x94, raw;
    if (addr <= 0) addr = 0x39;
    /* TCS344x/TCS3472: 16-bit little-endian channel registers (clear/red 0x94, green 0x96, blue 0x98, IR 0x9A) */
    if (strstr(ch, "y") || strstr(ch, "green")) reg = 0x96;
    else if (strstr(ch, "z") || strstr(ch, "blue")) reg = 0x98;
    else if (strstr(ch, "ir") || strstr(ch, "clear")) reg = 0x9A;
    raw = bsp_gap_read16_le(bus, addr, reg);
    if (strstr(ch, "lux")) return raw * 100 / 256;
    return raw;
}


/* Additional register-level drivers used by model refine (I2C multi-byte reads). */
static int bsp_mag_lis2mdl_read(const char *bus, int addr, const char *ch)
{
    unsigned char d[6];
    short x, y, z;
    int v;
    if (addr <= 0) addr = 0x1E;
    if (bsp_i2c_read_reg_bytes(bus, addr, 0x28, d, 6) != 6) return 0;
    x = (short)((d[1] << 8) | d[0]);
    y = (short)((d[3] << 8) | d[2]);
    z = (short)((d[5] << 8) | d[4]);
    v = strstr(ch, "x") ? x : (strstr(ch, "y") ? y : (strstr(ch, "z") ? z : x));
    (void)y; (void)z;
    return (int)v;
}

static int bsp_mag_as5600_read(const char *bus, int addr, const char *ch)
{
    unsigned char d[2];
    int raw;
    if (addr <= 0) addr = 0x36;
    if (bsp_i2c_read_reg_bytes(bus, addr, 0x0C, d, 2) != 2) return 0;
    raw = (((int)d[0] << 8) | d[1]) & 0x0FFF;
    return strstr(ch, "raw") ? raw : raw * 36000 / 4096;
}

static int bsp_gas_ccs811_read(const char *bus, int addr, const char *ch)
{
    static unsigned char inited[128];
    unsigned char d[4];
    int eco2, tvoc;
    if (addr <= 0) addr = 0x5A;
    if (!inited[addr & 0x7F]) {
        unsigned char st = 0;
        if (bsp_i2c_read_reg_bytes(bus, addr, 0x00, &st, 1) != 1 || !(st & 0x10)) return 0;
        {
            unsigned char app = 0xF4; /* APP_START */
            bsp_i2c_write_raw(bus, addr, &app, 1);
            bsp_delay_ms(1);
        }
        bsp_i2c_write_reg(bus, addr, 0x01, 0x10); /* MODE: 1 s constant power */
        inited[addr & 0x7F] = 1;
    }
    if (bsp_i2c_read_reg_bytes(bus, addr, 0x02, d, 4) != 4) return 0;
    eco2 = ((int)d[0] << 8) | d[1];
    tvoc = ((int)d[2] << 8) | d[3];
    if (strstr(ch, "tvoc")) return tvoc;
    if (strstr(ch, "raw")) return eco2;
    return eco2;
}

static int bsp_gas_sgp4x_read(const char *bus, int addr, const char *ch)
{
    unsigned char w[8], d[3];
    if (addr <= 0) addr = 0x59;
    /* 0x260F measure raw signal with default RH=50% and T=25C, each word followed by CRC8. */
    w[0] = 0x26; w[1] = 0x0F;
    w[2] = 0x80; w[3] = 0x00; w[4] = (unsigned char)bsp_gap_crc8(w + 2, 2);
    w[5] = 0x66; w[6] = 0x66; w[7] = (unsigned char)bsp_gap_crc8(w + 5, 2);
    bsp_i2c_write_raw(bus, addr, w, 8);
    bsp_delay_ms(30);
    if (bsp_i2c_read_bytes(bus, addr, d, 3) != 3) return 0;
    if (bsp_gap_crc8(d, 2) != d[2]) return 0;
    (void)ch;
    return ((int)d[0] << 8) | d[1];
}

static int bsp_gas_sgp41_read(const char *bus, int addr, const char *ch)
{
    static unsigned char conditioned[128];
    unsigned char w[8], d[6];
    if (addr <= 0) addr = 0x59;
    /* SGP41 datasheet Table 8: conditioning 0x2612, measure raw 0x2619 (NOT SGP40 0x260F).
     * Both commands append RH 50% (0x8000+A2) and T 25C (0x6666+93) CRC'd words. */
    w[2] = 0x80; w[3] = 0x00; w[4] = (unsigned char)bsp_gap_crc8(w + 2, 2);
    w[5] = 0x66; w[6] = 0x66; w[7] = (unsigned char)bsp_gap_crc8(w + 5, 2);
    if (!conditioned[addr & 0x7F]) {
        w[0] = 0x26; w[1] = 0x12;
        bsp_i2c_write_raw(bus, addr, w, 8);
        bsp_delay_ms(50);
        if (bsp_i2c_read_bytes(bus, addr, d, 3) != 3 || bsp_gap_crc8(d, 2) != d[2]) return 0;
        conditioned[addr & 0x7F] = 1;
    }
    w[0] = 0x26; w[1] = 0x19;
    bsp_i2c_write_raw(bus, addr, w, 8);
    bsp_delay_ms(50);
    if (bsp_i2c_read_bytes(bus, addr, d, 6) != 6) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5]) return 0;
    if (strstr(ch, "nox")) return ((int)d[3] << 8) | d[4];
    return ((int)d[0] << 8) | d[1];
}

static int bsp_gas_scd4x_read(const char *bus, int addr, const char *ch)
{
    static unsigned char started[128];
    unsigned char d[9];
    int co2, traw, hraw;
    if (addr <= 0) addr = 0x62;
    if (!started[addr & 0x7F]) {
        unsigned char cmd[2] = {0x21, 0xB1}; /* start_periodic_measurement */
        bsp_i2c_write_raw(bus, addr, cmd, 2);
        bsp_delay_ms(5000); /* first measurement takes ~5 s */
        started[addr & 0x7F] = 1;
    }
    /* SCD4x: 0xEC05 read measurement, 9 bytes = CO2(2)+CRC, T(2)+CRC, RH(2)+CRC */
    if (!bsp_gw_i2c_cmd16(bus, addr, 0xEC05, d, 9)) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5] ||
        bsp_gap_crc8(d + 6, 2) != d[8]) return 0;
    co2 = ((int)d[0] << 8) | d[1];
    traw = ((int)d[3] << 8) | d[4];
    hraw = ((int)d[6] << 8) | d[7];
    if (strstr(ch, "temp")) return (int)(-4500L + (17500L * traw) / 65535L);
    if (strstr(ch, "humidity") || strstr(ch, "rh")) return (int)((10000L * hraw) / 65535L);
    return co2;
}

static int bsp_gap_max30102_read(const char *bus, int addr, const char *ch)
{
    static unsigned char inited[128];
    unsigned char d[6];
    if (addr <= 0) addr = 0x57;
    if (!inited[addr & 0x7F]) {
        /* Configure once: SpO2 mode, 100 Hz / 411 us, LED currents ~7 mA, FIFO pointers reset. */
        bsp_i2c_write_reg(bus, addr, 0x09, 0x03);
        bsp_i2c_write_reg(bus, addr, 0x0A, 0x27);
        bsp_i2c_write_reg(bus, addr, 0x0C, 0x24);
        bsp_i2c_write_reg(bus, addr, 0x0D, 0x24);
        bsp_i2c_write_reg(bus, addr, 0x04, 0x00);
        bsp_i2c_write_reg(bus, addr, 0x05, 0x00);
        bsp_i2c_write_reg(bus, addr, 0x06, 0x00);
        bsp_delay_ms(30);
        inited[addr & 0x7F] = 1;
    }
    if (bsp_i2c_read_reg_bytes(bus, addr, 0x07, d, 6) != 6) return 0;
    /* FIFO: LED1 red 18-bit (bytes0..2), LED2 IR 18-bit (bytes3..5) */
    {
        int red = (((int)(d[0] & 0x03)) << 16) | ((int)d[1] << 8) | d[2];
        int ir  = (((int)(d[3] & 0x03)) << 16) | ((int)d[4] << 8) | d[5];
        if (strstr(ch, "red")) return red;
        if (strstr(ch, "ir")) return ir;
        return ir;
    }
}

static int bsp_adc_temp_c_to_x100(int adc, int vref_mv, int adc_max, int zero_mv, int mv_per_c_x100)
{
    long mv;
    if (adc_max <= 0 || mv_per_c_x100 <= 0) return 0;
    mv = (long)adc * vref_mv / adc_max;
    return (int)((mv - zero_mv) * 10000L / mv_per_c_x100);
}

/* === GAP-SENSOR-DRIVER-CORE (auto-inserted) === */

/* ============================================================================
 * GAP 传感器族真实驱动分派 (gap_* / gap_parts_s*)
 * updated 2026-12-27: 为 2596 批 19 个 gap_* 与 10000 批 32 个 gap_parts_s* 族
 * 提供真实读取分支, 杜绝落到 default(仅 bsp_gpio_read 读电平)。
 * 策略: ① bsp_gap_model_refine 用“强部件名”把混合族细分到最贴切真实驱动;
 *       ② bsp_gap_family_base 按族给出物理量正确的真实驱动(温度/湿度/压力/流量/
 *          气体/光谱/IMU/磁角度/电流/称重/电容/Modbus 等);
 *       ③ 全部调用本文件既有真实协议函数, 仅新增 case, 不改任何既有 case。
 * ============================================================================ */

static int bsp_gap_has(const char *md, const char *tok)
{
    return (md != NULL && tok != NULL && tok[0] != '\0' && strstr(md, tok) != NULL);
}

/* 环境/农业模拟量按通道映射到工程单位 x100 (土壤/气象) */
static int bsp_gap_soil_weather(int adc, const char *ch)
{
    int pct = bsp_clamp(adc * 100 / 4095, 0, 100);
    if (strstr(ch, "light") || strstr(ch, "lux") || strstr(ch, "radiation") || strstr(ch, "par") || strstr(ch, "uv"))
        return bsp_clamp(adc * 1000 / 4095, 0, 200000);
    if (strstr(ch, "wind")) return pct * 30;
    if (strstr(ch, "rain")) return pct;
    if (strstr(ch, "pressure")) return 90000 + pct * 200;
    if (strstr(ch, "ph")) return 400 + adc * 500 / 4095;
    if (strstr(ch, "ec") || strstr(ch, "conductivity")) return adc * 4;
    if (strstr(ch, "humidity") || strstr(ch, "moisture")) return pct;
    if (strstr(ch, "voltage")) return adc * 3300 / 4095;
    if (strstr(ch, "raw")) return adc;
    return pct;
}

/* BH1750/ALS 光照: 16bit 原始 -> lux (raw/1.2) */
static int __attribute__((unused)) bsp_gap_als_lux(int addr)
{
    int r16 = bsp_i2c_read16_be(g_comp_bus, addr ? addr : 0x23, -1, -1);
    return (int)((long)r16 * 10L / 12L);
}

/* MT6701/AS5047/TLE5012 等 SPI 14bit 角度 -> 0..36000 (度 x100) */
static int __attribute__((unused)) bsp_gap_mag_angle(const char *ch)
{
    int hi = bsp_spi_transfer(g_comp_bus, 0x00);
    int lo = bsp_spi_transfer(g_comp_bus, 0x00);
    int raw = (((int)hi << 8) | lo) & 0x3FFF;
    return strstr(ch, "raw") ? raw : raw * 36000 / 16384;
}

/* 电参数计量芯片: 按驱动名分派到真实电能运行时; 其余按霍尔电流(mA) */
static int bsp_gap_energy(const char *md, const char *ch)
{
    /* Only models whose exact register protocol was ported. ADE7912/13/7816/
     * 7978/9430, RN8209, ATM90E32 etc. use different register maps. */
    if (strstr(md, "ATM90E26")) return bsp_energy_atm90e26_metric(g_comp_bus, g_comp_pin, ch);
    if (strstr(md, "ADE9000")) return bsp_energy_ade9000_metric(g_comp_bus, g_comp_pin, ch);
    if (strstr(md, "MCP39F511") || strstr(md, "MCP39F521")) return bsp_energy_mcp39f_metric(g_comp_bus, ch);
    if (strstr(md, "HLW8110") || strstr(md, "HLW8112")) return bsp_energy_hlw811x_metric(g_comp_bus, ch);
    if (strstr(md, "RN8302")) return bsp_energy_rn8302b_read(g_comp_bus, g_comp_pin, 0x0102);
    return 0;
}

/* RS485 Modbus 通用寄存器读 (COD/离子/物位/BMS/雷达/编码器等工业变送器) */
static int __attribute__((unused)) bsp_gap_modbus(const char *ch)
{
    unsigned char resp[16];
    int slave = g_comp_addr ? g_comp_addr : 1;
    int reg = strstr(ch, "level") ? 0x0001 : (strstr(ch, "flow") ? 0x0003 : (strstr(ch, "temp") ? 0x0002 : 0x0000));
    int n = bsp_water_modbus_query(g_comp_bus, slave, reg, 2, resp, (int)sizeof(resp));
    if (n > 0) return ((int)resp[3] << 8) | resp[4];
    return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
}

/* NTC/PTC 热敏电阻: ADC 分压 -> 温度 x100 */
static int bsp_gap_ntc(const char *ch)
{
    int adc = bsp_clamp(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 1, 4094);
    if (strstr(ch, "raw")) return adc;
    if (strstr(ch, "resistance")) return adc * 10000 / (4095 - adc);
    return bsp_ntc_temp_x100(adc);
}

/* GPIO 开关/脉冲类 (振动开关/浮球/触摸/霍尔开关/PIR/指纹状态): 读数字状态并计数 */
static int bsp_gap_switch(const char *ch)
{
    static int gap_sw_count[8] = {0, 0, 0, 0, 0, 0, 0, 0};
    int slot = g_comp_slot & 7;
    int st = bsp_gpio_read(g_comp_pin) ? 1 : 0;
    if (st) gap_sw_count[slot]++;
    if (strstr(ch, "count")) return gap_sw_count[slot];
    return st;
}

/* 混合族“强部件名”细分: 返回 1 表示命中并写入 *out。仅用无歧义的具体型号名。 */

static int bsp_opt_veml6046_read(const char *bus, int addr, const char *ch)
{
    int reg = 0x10;
    if (addr <= 0) addr = 0x10;
    if (strstr(ch, "green")) reg = 0x12;
    else if (strstr(ch, "blue")) reg = 0x14;
    else if (strstr(ch, "ir")) reg = 0x16;
    return bsp_gap_read16_le(bus, addr, reg);
}

static int bsp_i2c_gap_unsupported(const char *ch)
{
    (void)ch;
    return 0; /* no register-level driver on this bus yet: honest zero instead of cross-protocol read */
}

static int bsp_spi_gap_unsupported(const char *ch)
{
    (void)ch;
    return 0;
}

static int __attribute__((unused)) bsp_gap_1wire_read(const char *pin, const char *md, const char *ch)
{
    (void)ch;
    if (md && strstr(md, "DS18B20")) return bsp_ds18b20_read_x100(pin);
    return 0;
}


/* Explicit catalog membership: every model in the 32 gap sensor families is
 * either matched by a real protocol driver above or explicitly returns 0
 * (unsupported) instead of silently falling back to a family-level driver. */
static const char *const bsp_gap_catalog_models[] = {
    "10142048-31",
    "223",
    "223B-TD",
    "26PC01SMT",
    "2SMPP-02",
    "55100-3M-02-A",
    "5525DSO-DB001DS",
    "59155-1-S-02-A",
    "59155-1-S-05-A",
    "59155-1-T-02-A",
    "59155-1-T-05-A",
    "59156-1-S-05-A",
    "59156-1-T-02-A",
    "A1101EUA-T",
    "A1101LUA-T",
    "A1120LLHLT-T",
    "A1120LUA-T",
    "A1220LUA-T",
    "A1221LUA-T",
    "A1391SEHLT-T",
    "A1393SEHLT-T",
    "A1395SEHLT-T",
    "A19420LUBBTN-E",
    "A31301EEJASR-XYZ-IC-06",
    "A3144EUA-T-JSM",
    "A3212ELHLT-T",
    "A3212EUA-T",
    "A3213ELHLT-T",
    "ACPL-C87AT-500E",
    "ACS711KLCTR-12AB-T",
    "ACS71240LLCBTR-030B3",
    "ACS71240LLCBTR-045B5",
    "ACS712ELCTR-05B-T(XBLW)",
    "ACS712ELCTR-05B-T-JSM",
    "ACS712ELCTR-20A-T(XBLW)",
    "ACS712ELCTR-20A-T-JSM",
    "ACS712ELCTR-30A-T(XBLW)",
    "ACS712ELCTR-30A-T-JSM",
    "ACS713ELCTR-20A-T",
    "ACS723LLCTR-05AB-T",
    "ACS723LLCTR-20AB-T",
    "ACS724KMATR-20AB-T",
    "ACS724LLCTR-05AB-T-JSM",
    "ACS724LLCTR-10AB-T",
    "ACS724LLCTR-10AB-T-JSM",
    "ACS724LLCTR-10AU-T",
    "ACS724LLCTR-20AB-T-HX",
    "ACS724LLCTR-20AU-T-JSM",
    "ACS724LLCTR-30AB-T-JSM",
    "ACS724LLCTR-30AU-T-JSM",
    "ACS724LLCTR-50AB-T",
    "ACS725LLCTR-10AU-T",
    "ACS758LCB-100B-PFF-T",
    "ACS772ECB-200B-PFF-T",
    "AD5934YRSZ-REEL7",
    "AD7150BRMZ-REEL",
    "AD7745ARUZ-REEL",
    "AD7745ARUZ-REEL7",
    "AD8233ACBZ-R7",
    "ADA4571BRZ",
    "ADA4571BRZ-R7",
    "ADMT4000BRUZAB-R7",
    "ADP2100",
    "ADPD188BI-ACEZR7",
    "ADT6401SRJZ-RL7",
    "ADXL312ACPZ-RL",
    "ADXL335BCPZ-RL7",
    "ADXL343BCCZ-RL7",
    "ADXL345BCCZ",
    "ADXL345BCCZ-RL",
    "ADXL345BCCZ-RL7",
    "ADXL355BEZ-RL7",
    "ADXL362BCCZ-RL7",
    "ADXL382-1BCCZ-RL7",
    "AEAT-8800-Q24TR",
    "AF223",
    "AGR10",
    "AGR12-040C00",
    "AGS02MA",
    "AGS10",
    "AGS2602",
    "AH180-WG-7",
    "AH1806-W-7",
    "AH422SU",
    "AH49HSC",
    "AH9247-W-7",
    "AHT20-F",
    "AHT21B",
    "AHT2415C",
    "AI01C",
    "AI01H",
    "AI02",
    "AI03C ssop10",
    "AI04",
    "AI05",
    "AIS2IHTR",
    "AK09918C",
    "ALS-PDIC144-6C/L378",
    "ALS-PDIC15-21C/L230/TR8",
    "ALS-PDIC243-3B",
    "ALS-PDT144-6C/L451",
    "ALS-PT19-315C/L177/TR8",
    "ALS-PT204-6C/L177",
    "ALS31300EEJASR-500",
    "AM01B",
    "AM2108",
    "AM2120",
    "AM2305B",
    "ANTC0603-103F3380FB",
    "ANTC1005-104F4250FB",
    "ANTC1608-103F3380FB",
    "ANTC1608-333F4050FB",
    "ANY01B",
    "APDS-9253-001",
    "APDS-9306-065",
    "APM10",
    "APS00B",
    "APS11700LLHALT-0SL",
    "APS18635DG010P",
    "AR0135CS2M00SUEA0-DPBR",
    "AR0143ATSC00XUEA1-DPBR",
    "AR0144CSSC20SUKA0-CPBR",
    "AR0144CSSM20SUKA0-CPBR",
    "AR0234CSSC00SUKA0-CP",
    "AR0234CSSC28SUKA0-CP",
    "AR0234CSSM00SUKA0-CP",
    "AR0521SR2M09SURA0-DP",
    "AR0522SRSC09SURA0-DP",
    "AS01C(AI01)",
    "AS03B(AI03B)",
    "AS23F-01BA",
    "AS5045-ASST",
    "AS5045B-ASST",
    "AS5047D-ATSM",
    "AS5047P-ATSM",
    "AS5147-HTST",
    "AS55-01BA",
    "AS5600-ASOM",
    "AS5600L-ASOM",
    "AS5601-ASOM",
    "AS7341-DLGM",
    "ASM10-125PD",
    "ASM10D-005KD",
    "ASM10D-200KD",
    "ASM10D-L02D",
    "ASM330LHHTR",
    "ASM95D-040CD",
    "ASM95D-500PD",
    "ASMD2920-250-24V",
    "AT42QT1010-TSHR",
    "ATS19480LSNBTN",
    "AW86008FOR",
    "B59451C1130B070",
    "BGT60TR13CE6327XUMA1",
    "BH1620FVC-TR",
    "BH1680FVC-TR",
    "BH1715FVC-TR",
    "BH1721FVC-TR",
    "BH1730FVC-TR",
    "BH1750FVI-TR",
    "BH1751FVI-TR",
    "BHI160B",
    "BISS0001DRG",
    "BISS0001M/TR",
    "BISS0001MT/TR-HG",
    "BMA253",
    "BMA253-HXY",
    "BMA253-MS",
    "BMA456",
    "BMA530",
    "BMA580",
    "BME690",
    "BMI260",
    "BMI320",
    "BMI323",
    "BMI325",
    "BMM150",
    "BMM350",
    "BMP384",
    "BMP388(TOKMAS)",
    "BMP585",
    "BS412",
    "BS612",
    "BS8116A-3",
    "BS812A-1",
    "BS813A-1",
    "BS814A-1",
    "BS816A-1",
    "BU52272NUZ-ZAE2",
    "CA-IS23050S",
    "CC6103EST",
    "CC6103ST",
    "CC6111ST",
    "CC6201EST",
    "CC6201ST",
    "CC6201TO",
    "CC6207MST",
    "CC6207ST",
    "CC6209ST",
    "CC6511ST3-4P5BF3-RE-CC",
    "CC6900SO-10A",
    "CC6900SO-20A",
    "CC6900SO-30A",
    "CC6902SO-10A",
    "CC6902SO-20A",
    "CC6902SO-30A",
    "CC6903SO-10A",
    "CC6903SO-20A",
    "CC6903SO-30A",
    "CC6904SO-10A",
    "CC6904SO-20A",
    "CC6904SO-30A",
    "CC6905QC-3FB030",
    "CC6905QC-3FU030",
    "CC6905S8-3FB005",
    "CC6905S8-3FB010",
    "CC6905S8-3FB020",
    "CC6905S8-3FB030",
    "CC6905S8-3FU050",
    "CC6905S8-5FB005",
    "CC6905S8-5FB010",
    "CC6905S8-5FB050",
    "CC6920BSO-20A",
    "CC6920BSO-25A",
    "CC6920BSO-30A",
    "CC6920BSO-50A",
    "CC6920BSO-5A",
    "CC6920SO-10A",
    "CC6920SO-20A",
    "CC6920SO-30A",
    "CC6920SO-40A",
    "CC6920SO-5A",
    "CC6922SG-3FB050",
    "CC6927D5-3FB100",
    "CC6927D5-3FB150",
    "CC6937S8-3FB005",
    "CC6937S8-3FB020",
    "CC6937S8-3FB030",
    "CC6937S8-3FB050",
    "CC6937S8-5FB005",
    "CC6937S8-5FB010",
    "CC6937S8-5FB020",
    "CC6937S8-5FB030",
    "CC6937S8-5FB050",
    "CC6937S8-5FB060",
    "CC6939SWC-3FB050",
    "CC6939SWC-3FB100",
    "CC6939SWC-3FB150",
    "CDP-07A",
    "CDP-07B",
    "CDP-07C",
    "CH201-00ABR",
    "CH424SR",
    "CH443SR",
    "CH604ASR",
    "CH70105AB5PR",
    "CH70110AB5PR",
    "CH70120AB5PR",
    "CH70130AB5PR",
    "CH70150AB5PR",
    "CHA611FB01500S",
    "CHR01-2025-W",
    "CHR01-3035-S",
    "CHR01-3035-W",
    "CHR02-2025-S",
    "CHR02-2025-T",
    "CHR02-3035-S",
    "CHR02-3035-T",
    "CHR03-2025-S",
    "CHR03-3035-S",
    "CHS1101",
    "CHS1101LF",
    "CHT-SHT30-485",
    "CHT13",
    "CHT20MEMS",
    "CHT40MEMS",
    "CHTG-7",
    "CLS15-22C/L213G/TR8",
    "CLS15-22C/L213R/TR8",
    "CMFA 103F3435",
    "CMFA103J3950HANT",
    "CPG040S",
    "CPM121",
    "CPS121-1500",
    "CPS121-700",
    "CPS122",
    "CPS125",
    "CPS129",
    "CPS135B",
    "CPS135B-1000D",
    "CPS135B-1500D",
    "CPS135B-700D",
    "CPS175",
    "CT8132DM-HS3",
    "CY8CMBR3116-LQXIT",
    "D203B",
    "D204S",
    "DHT20",
    "DHT30",
    "DPS368XTSA1",
    "DPS368XTSA1(TOKMAS)",
    "DRV401AIRGWR",
    "DRV425RTJR",
    "DRV5011ADDMRR",
    "DRV5013ADQDBZR",
    "DRV5015A1EDBZRQ1",
    "DRV5032FADBZR",
    "DRV5032FADMRR",
    "DRV5032FALPGM",
    "DRV5032FBLPGM",
    "DRV5032ZEDBZR",
    "DRV5033AJQLPGM",
    "DRV5033FAQDBZR",
    "DRV5055A1QDBZR",
    "DRV5055A2QDBZR",
    "DRV5055A3QDBZR",
    "DRV5055A3QLPGM",
    "DRV5055A4QDBZR",
    "DRV5056A2EDBZRQ1",
    "DRV5056A3QDBZR",
    "DRV5056A4QDBZR",
    "DS18B20(MY)",
    "DS18B20(UMW)",
    "DS18B20-MS",
    "DS18B20-TUDI",
    "DS18B20S(MY)",
    "DS18B20T(XBLW)",
    "DS18B20U(UMW)",
    "DS18B20U-15(MY)",
    "DS18B20U-HXY",
    "DS18B20U-MS",
    "DS18B20Z(AT)",
    "DS18B20Z(UMW)",
    "DS18B20Z+MSK",
    "DS18B20Z-TUDI",
    "DS28EA00U+T&R",
    "DY-FPD333-3B/L3",
    "DY-FPD333B-A5",
    "DY-FPD4134C-A3",
    "DY-PD234-6B",
    "DY-PD673B-A2",
    "DYWH-ALS-PT19-315C/4T",
    "E54-05LD06A",
    "E54-10LD06A",
    "E54-24LD12C",
    "EG4003C",
    "EG4005C",
    "ENS210-LQFM",
    "ERTJ0EG103FA",
    "ERTJ1VG103FA",
    "ETA5001S2D",
    "FDC1004DGSR",
    "FDC2112DNTR",
    "FDC2212DNTR",
    "FDC2214QRGHRQ1",
    "FDC2214RGHR",
    "FDE Sensor",
    "FDS-35-24",
    "FHT30-TR",
    "FHT31-TR",
    "FHT40-DD-TR",
    "FHT40-TR",
    "FHT41-TR",
    "FHTC3-TR",
    "FI6910ALDI-N-000-RA",
    "FI6990AKDI-N-000-RA",
    "FI6990AKGQ-N-000-RA",
    "FI6991AKDI-N-000-RA",
    "FLD02",
    "FMAMSDXX025WC2C3",
    "FS-IMU601",
    "FSHT30-P",
    "FSHT31-P",
    "FSHT40-N",
    "FSHT40-P",
    "FSHT41-P",
    "FSHTC3-P",
    "FT18B20",
    "FX1900-0000-0025-L",
    "FXLS90322AESR2",
    "GF1409A-40KP",
    "GF1409B-40KP",
    "GF1409B-58KL45M2.0T",
    "GF1409B-58KP",
    "GF15509A1-58KL45M2.0T",
    "GF15509B1-58KL45M2.0T",
    "GF1612A-40K",
    "GH3018",
    "GH6212",
    "GL12516",
    "GL12537",
    "GL3516（5-10K）",
    "GL3528(10-20K)",
    "GL3539（30-50K）",
    "GL3549",
    "GL3637（20-30K）",
    "GL4516",
    "GL4516（5-10K）",
    "GL4528（10-20K）",
    "GL4537（20-30K）",
    "GL4539（30-40K）",
    "GL4539（40-50K）",
    "GL4549（60-100K）",
    "GL48516",
    "GL48539",
    "GL5506（4-7K）",
    "GL5516(5-10)",
    "GL5516A（5-10K）",
    "GL5528(10-20)",
    "GL5528A（15-20K）",
    "GL5537(20-30)",
    "GL5537-1",
    "GL5537-2",
    "GL5537A（25-35K）",
    "GL5539(40-50)",
    "GL5539A（60-80K）",
    "GL5549(80-100)",
    "GL5549A（80-120K）",
    "GL5549（100-150K）",
    "GL5616（5-10K）",
    "GL5626（10-15K）",
    "GL5626（15-20K）",
    "GL5637（25-30K）",
    "GL7516",
    "GL7528",
    "GL7537",
    "GMH2110-C07",
    "GMH2110-E12",
    "GMH8310",
    "GP2AP03VT00F",
    "GP2Y0A21YK0F",
    "GP2Y0A41SK0F",
    "GP2Y1026AU0F",
    "GP6M-006P",
    "GT-PTB1711S-030D-0524-H12-PP",
    "GT36516",
    "GT36528",
    "GT36549",
    "GT712LBDTR-05B",
    "GT712LBDTR-20A",
    "GT712LBDTR-30A",
    "GU1007C-40T & GU1007C-40R",
    "GU1008C-40T & GU1008C-40R",
    "GU1008C-40TR",
    "GU1209C-40TR",
    "GU14095AL42-40TR-T",
    "GU14095B-40TR",
    "GU1410A-40TR",
    "GU1610B-40TR",
    "GU16B01L01-A17",
    "GU16B01L03-A09",
    "GU1812A-40TR",
    "GURC01",
    "GX103",
    "GX18B20U",
    "GX18B20UH",
    "GX21M15U",
    "GXHT11C-T&R",
    "GXHT30AC-RARP-T&R",
    "GXHT30C",
    "GXHT40AD",
    "GXHTC3C",
    "GXHTV4-AD-R2-T&R",
    "GXT310D0",
    "GZP131-701A",
    "GZP160-010S",
    "GZP160-101S",
    "GZP160-201S",
    "GZP168-102S",
    "GZP170-701A",
    "GZP6816D",
    "GZP6857A101KPW50K",
    "GZP6859A040KPP33Z",
    "H2KA301KR1CD00",
    "HACS712ELCTR-05B-T",
    "HAL-HW101A-4T-F",
    "HAL-HW101A-4T-G",
    "HAL-HW101A-F",
    "HAL-HW108A-E",
    "HAL1101UA",
    "HAL1254SSO",
    "HAL1255SSW",
    "HAL2041SO",
    "HAL2072TSW",
    "HAL245SO",
    "HAL2482SN",
    "HAL248G SO",
    "HAL248GUA",
    "HAL2502SW",
    "HAL251SO",
    "HAL3144E",
    "HAL403SO",
    "HAL4391NSO",
    "HAL4392NSO",
    "HAL4393NSO",
    "HAL4394NSO",
    "HAL4395NSO",
    "HAL4396NSO",
    "HAL4397NSO",
    "HAL4901SO",
    "HAL49ESO",
    "HAL9303FSW",
    "HAL9303RSO",
    "HAL9303SW",
    "HAR3725DJ-A",
    "HBP401G101S6",
    "HBP401G102S6",
    "HBP5003D001DBS16-1",
    "HBP5003D003DBS16-1",
    "HBP5003D010DBS16-1",
    "HBP5013D001DBS8-1",
    "HBP5013D003DBS8-1",
    "HBP5013D010DBS8-1",
    "HBP613D010S8",
    "HDC1010YPAR",
    "HDC1080DMBR",
    "HDC2010YPAR",
    "HDC2021DEBR",
    "HDC2080DMBR",
    "HDC3020DEFR",
    "HDC3021DEHR",
    "HDC3022DEJR",
    "HDC3120DEFR",
    "HDS",
    "HDS10",
    "HEDS-5540#A11",
    "HEDS-5540#A12",
    "HEDS-5540#C06",
    "HEDS-5540#H14",
    "HEDS-5540#I02",
    "HEDS-9040#J00",
    "HEDS-9700#F50",
    "HEDS-9720#P50",
    "HEDS-9720#P52",
    "HEDS-9730#A50",
    "HEDS-9730#Q50",
    "HEDS-9731#A50",
    "HEDS-9731#B50",
    "HG-0A14-JSM",
    "HIH8131-021-001",
    "HIS-06K-N",
    "HLK-LD020",
    "HLK-LD021",
    "HLK-LD101V",
    "HLK-LD102",
    "HLK-LD1020",
    "HLK-LD1030",
    "HLK-LD2401",
    "HLK-LD2402",
    "HLK-LD2410B-P",
    "HLK-LD2410C-P",
    "HLK-LD6002C",
    "HLPTSMD021B",
    "HMC1512-TR",
    "HMX3033HNA",
    "HNTC0402-103F3380FB",
    "HNTC0402-104F4250FB",
    "HNTC0603-103F3450FA",
    "HNTC0603-103F3950FB",
    "HNTC0603-104F4250FB",
    "HNTC0805-104F3950FB",
    "HPP845E031R4",
    "HR202L",
    "HS3103",
    "HS4011",
    "HS4111",
    "HSCDTD008A",
    "HSFPAR004A",
    "HSHCAA006A",
    "HSHCAD140A",
    "HSHCAL001B",
    "HSS39ET",
    "HT8314ARTZ",
    "HTS221TR",
    "HX 0805-C2",
    "HX 0805-C2-W8",
    "HX 1210-C06",
    "HX 1210-C10",
    "HX 1210-C30",
    "HX 1210-C45",
    "HX 1210-C60",
    "HX 1210-OS-H260",
    "HX 1210-OS-X160",
    "HX SW-QC15-P",
    "HX SW-QC30-P",
    "HX SW-QC45-P",
    "HX SW-QC60-P",
    "HX3144ESO",
    "HX3144UA",
    "HX6286ESO",
    "HX6286UA",
    "HX6323KSO",
    "HX6472KSO",
    "HX6474KSO",
    "HX6571KSO",
    "HX6639ISO-D",
    "HX6639IUA-A",
    "HX6639IUA-D",
    "HX6659ISO-B",
    "HX6659ISO-D",
    "HX6659IUA-C",
    "HX6659IUA-D",
    "HX712-20-S",
    "HY25A16T12-1",
    "HY40A12R09-1",
    "HY40A12T09-1",
    "HY40A16R12-1",
    "HY40A16T12-1",
    "Human infrared sensor moduleSB312",
    "ICEFPC",
    "ICM-40609-D",
    "ICM-42607-C",
    "ICM-42607-P",
    "ICM-42631",
    "ICM-42670-L",
    "ICM-42670-P",
    "ICM-42688-P(TOKMAS)",
    "ICM-42688P-HXY",
    "ICM-45686",
    "ICP-10125",
    "ICU-30201",
    "IIM-42351",
    "IIM-42652",
    "IIS2DLPCTR",
    "IIS3DHHCTR",
    "IMX335LQN-C",
    "IMX377CQT",
    "IMX515-AAQN-C",
    "IMX585-AAQJ1-C",
    "IMX675-AAQR-G",
    "IMX678-AAQR1-G",
    "IPS2550DE1R",
    "IS486E",
    "ISM330DHCXTR",
    "Infrared Reflective Sensor",
    "JSM451",
    "JSM463",
    "JSM464",
    "JSM6900SO-10A",
    "JSM6920SO-5A",
    "KNTC0603/100KF3950",
    "KNTC0603/10KF3950",
    "KP215F1701",
    "KTH1601TL-ST3",
    "KTH1604SL-FP4",
    "KTH1701FH-ST3",
    "KTH1701PL-ST3",
    "KTH1701SL-ST3",
    "KTH1701SM-ST3",
    "KTH1701SU-ST3",
    "KTH1721TH-ST3",
    "KTH3110-SS3",
    "KTH4603AB-ST3",
    "KTH4621AAT-ST6",
    "KTH4621BAT-ST6",
    "KTH5502HVPDN8-AB256",
    "KTH5502HVPSP8-AB256",
    "KTH5502LVPSP8-AB1024",
    "KTH5701AQ1QNS",
    "KTH5701AQ2QNS",
    "KTH5701AQ3QNS",
    "KTH5702AQ2QNS",
    "KTH5702AQ3QNS",
    "KTH5721AQ2DNE",
    "KTH5721AQ2QNS",
    "KTH5763AQ3DNE",
    "KTH5774AQ3QNS",
    "KTH7111-QN16",
    "KTH7112-QN16",
    "KTH7801-X-N-QN16",
    "KTH7812-X-C-QN16",
    "KTH7812-X-N-QN16",
    "KTH7814-X-C-QN16",
    "KTH7814-X-N-QN16",
    "KTH7823-X-N-QN16",
    "KTH7823-X-N-SOP8",
    "KTM1301SB-ST3",
    "KTM5800",
    "KTM5900",
    "KTM5910",
    "KTY82/110,215",
    "KX022-1020",
    "KX124-1051",
    "KX126-1063",
    "KX134-1211",
    "KXTJ3-1057",
    "L1S-40",
    "LCKFB-GC2093-200W-MIPI-AF-V1",
    "LDC0851HDSGR",
    "LDC1101DRCR",
    "LDC1312DNTR",
    "LDC1614RGHR",
    "LDM",
    "LIS2DH12TR",
    "LIS2DHTR",
    "LIS2DTW12TR",
    "LIS2DTW12TR-MS",
    "LIS2DUX12TR",
    "LIS2DW12TR",
    "LIS2DW12TR-HXY",
    "LIS2DW12TR-MS",
    "LIS2HH12TR",
    "LIS2MDLTR",
    "LJ3405",
    "LLS-MCP1081-65-26",
    "LM20BIM7X/NOPB",
    "LM235Z",
    "LM335Z",
    "LM35DMX/NOPB",
    "LM35DZ/NOPB",
    "LM50BIM3X/NOPB",
    "LM50CIM3X/NOPB",
    "LM60CIM3X/NOPB",
    "LM61BIM3X/NOPB",
    "LM61CIM3X/NOPB",
    "LM73CIMKX-0/NOPB",
    "LM75ADP,118",
    "LM75AIMX/NOPB",
    "LM75BD(UMW)",
    "LM75BD,118(TOKMAS)",
    "LM75BDP(UMW)",
    "LM75BDP-HXY",
    "LMT85LP",
    "LPS22HHTR",
    "LPS25HBTR",
    "LPS27HHWTR",
    "LPS28DFWTR",
    "LR3031A-T",
    "LSM303AGRTR",
    "LSM6DS3TR-C",
    "LSM6DSDTR",
    "LSM6DSLTR",
    "LSM6DSMTR",
    "LSM6DSO32TR",
    "LSM6DSOTR",
    "LSM6DSOWTR",
    "LSM6DSOXTR",
    "LSM6DSV16XTR",
    "LSM6DSV32XTR",
    "LSM6DSVDTR",
    "LSM6DSVETR",
    "LSM6DSVTR",
    "LT-GDM-09",
    "LT-GDM-10",
    "LT-GDM-13",
    "LT-MODS100-IO-A",
    "LT-TLS-5.5-5V-100",
    "LTC2945HUD#PBF",
    "LTR-303ALS-01",
    "LTR-308ALS-01",
    "LTR-329ALS-01",
    "LTR-381RGB-01",
    "LTR-507ALS-01",
    "LTR-553ALS-01",
    "LTR-F216A",
    "LTR-X140A",
    "M117P",
    "M117W",
    "M117Z",
    "M1601B",
    "M1601P",
    "M1820B",
    "M1820Z",
    "M601",
    "M601B",
    "M601W",
    "M601Z",
    "MA300D1-1",
    "MA600AGQE-0000-Z",
    "MA600GQE-0000-Z",
    "MA702GQ-Z",
    "MA735GGU-Z",
    "MA736GGU-Z",
    "MA782GGU-Z",
    "MAX30101EFD+T",
    "MAX31740ATA+T",
    "MAX32664GTGA+",
    "MAX32664GWEC+T",
    "MAX86141ENP+T",
    "MAX86174AENE+T",
    "MC1081A",
    "MC1081L",
    "MC1081PCB",
    "MC1081S",
    "MC11L",
    "MC11S",
    "MC11T",
    "MC12G",
    "MC12T",
    "MCP1085EVK",
    "MCP61S",
    "MCP62",
    "MCP62EVK",
    "MCP62G",
    "MCP9700AT-E/LT",
    "MCP9700AT-E/TT",
    "MCP9700T-E/LT",
    "MCP9700T-E/TT",
    "MDC02",
    "MDC04",
    "MDC04PCB",
    "ME2100",
    "ME2100A-IIC",
    "MER-MCP1081-165-30",
    "MER-MCP1081-260-26",
    "MER-MCP1081-60-45",
    "MF52A103F3950 (A1)",
    "MF52A103J3950 (A1)",
    "MF52D 103F3435-100",
    "MFYM-1S-9-9",
    "MG1A01",
    "MG630",
    "MGH201B1E3",
    "MGH201C1T3",
    "MH253ESO",
    "MHT04",
    "MLC12G",
    "MLS10-1B13",
    "MLX90316KDC-BCG-000-RE",
    "MLX90333EDC-BCT-000-RE",
    "MLX90333KDC-BCT-000-RE",
    "MLX90333LDC-BCT-000-RE",
    "MLX90340LDC-AAA-000-RE",
    "MLX90360LDC-ACD-000-RE",
    "MLX90363KDC-ABB-000-RE",
    "MLX90363KGO-ABB-000-RE",
    "MLX90365KDC-ABD-000-RE",
    "MLX90365LDC-ABD-000-RE",
    "MLX90365LGO-ABD-000-RE",
    "MLX90393ELW-ABA-011-RE",
    "MLX90393ELW-ABA-012-RE",
    "MLX90393SLW-ABA-011-RE",
    "MLX90422GDC-ADD-030-SP",
    "MLX90640ESF-BAB-000-TU",
    "MMA8451QR1",
    "MMA8452QR1",
    "MMC3630KJ",
    "MP3V5004GP",
    "MP3V5050GP",
    "MP3V5050VC6U",
    "MPL3115A2R1",
    "MPRLS0025PA00001A",
    "MPRLS0300YG00001B",
    "MPS-2108-015GC",
    "MPS-3118-015GC",
    "MPU-6509",
    "MPX2010DP",
    "MPX2200AP",
    "MPX2200DP",
    "MPX5500DP",
    "MPX5700GP",
    "MPXHZ6115A6T1",
    "MPXHZ6400AC6T1",
    "MPXM2010GST1",
    "MPXM2051GST1",
    "MPXM2053GST1",
    "MPXV2010DP",
    "MPXV2053DP",
    "MQ-D4B",
    "MQ-D5B",
    "MQ-D6",
    "MQ-G4",
    "MQ-K1",
    "MQ-K4",
    "MQ-K5",
    "MQ-P5",
    "MRS261L",
    "MRS6130-P1806",
    "MRS6240-P2512",
    "MS1022",
    "MS1030",
    "MS2DW12TR",
    "MS560702BA03-50",
    "MS561101BA03-50",
    "MS563702BA03-50",
    "MS580314BA01-50",
    "MS583730BA01-50",
    "MSA321",
    "MSA3S02",
    "MSK1022",
    "MSK1922",
    "MST-mini",
    "MT5301DT-PNP",
    "MT6133AT",
    "MT6501CT-ADD",
    "MT6501CT-ADD-R",
    "MT6501CT-P500-R",
    "MT6501GT-ADD",
    "MT6501GT-ADD-R",
    "MT6502CT-ADD",
    "MT6701CT-ACD",
    "MT6701CT-ACD-R",
    "MT6701CT-AKD-R",
    "MT6701CT-STD-R",
    "MT6816CT-ACD-R",
    "MT6816CT-AKD-R",
    "MT6825GT-EED-R",
    "MT6825GT-STD-R",
    "MT6826SGT-AKD-R",
    "MT6826SGT-STD-R",
    "MT6826SJT-ACD",
    "MT6835GT-STD-R",
    "MT8311ET",
    "MT8315ET",
    "MT8362ET",
    "MT8551AT",
    "MT8553AT",
    "MT8651AT",
    "MT8762AT",
    "MT8762ET",
    "MT9101ET",
    "MT9103DT-1616",
    "MT9103ET",
    "MT9105ET",
    "MT9223CT-30UR5",
    "MTCH9010-I/REB",
    "MTDC-GP22S",
    "MTL200QA",
    "MTP20-B6CO2",
    "MTS01B",
    "MTS01W",
    "MTS01Z",
    "MTS4-OW",
    "MTS4B-OW",
    "MTS4P-OW",
    "MTS4W-OW",
    "MTS4Z",
    "MTS4Z-OW",
    "MW601",
    "MWFD-MCP1081",
    "MWFD-MCP1081-D10.5",
    "MWFD-MCP1081-D12.5",
    "MWFD-MCP1081-D3.5",
    "MWFD-MCP1081-D4.5",
    "MX0400S",
    "MXC4005XC",
    "MXC6655XA",
    "MY1820-15",
    "MY18B20LD10",
    "MY18B20Z",
    "MY18B20Z-15",
    "MY18E20-15",
    "MY9706",
    "NCP03WF104F05RL",
    "NCP03XH103F05RL",
    "NCP15WB473F03RC",
    "NCP15WF104F03RC",
    "NCP15XH103F03RC",
    "NCP18WF104F12RB",
    "NCP18XH103F03RB",
    "NCT75MNR2G",
    "NCU15XH103F60RC",
    "NCU18WF104F6SRB",
    "NCU18XH103F6SRB",
    "NCV75215DB001R2G",
    "NOIP1SN1300A-QTI",
    "NSA2300-QMOR",
    "NSA2860X-QQNR",
    "NSC9260X-QSSR",
    "NSC9260XS-Q0SSR",
    "NSC9260_SSOP",
    "NSM2012-30B5R-DSPR",
    "NSPAS1N115RR01",
    "NSPAS3N107RRD4",
    "NSPDS5F001DT02",
    "NSPGS2F005DTA5",
    "NSPGS5F004RT01",
    "NST1001-QDNR",
    "NST175H-QSPR",
    "NT01A",
    "NTC 10D-9",
    "NTC 5D-11",
    "NTC10D-11",
    "NTCG063JF103FTB",
    "NTCG064EF104FTBX",
    "OPT3001DNPRQ1",
    "OPT3002DNPR",
    "OPT3004DTSR",
    "OPT3101RHFR",
    "OPT4003DNPRQ1",
    "OPT4060DTSR",
    "PAD25-MCP1081",
    "PCT2075DP,118",
    "PGA460TPWR",
    "PIR223D-D0",
    "PIR223D-S0",
    "PRF15BB102RB6RC",
    "PRF15BC102RB6RC",
    "PRF15BD102RB6RC",
    "PRF18BB471QB5RB",
    "PRF18BC471QB5RB",
    "PRF18BD471RS5RB",
    "PRG15BC180MM1RC",
    "PRG18BB470MB1RB",
    "PRG21AR4R7MS5RA",
    "PT2011BS8",
    "PT2011BT6",
    "PT2022AT6",
    "PT2022CT6",
    "PT2041DT6",
    "PT2042AD4",
    "PT2043AD4",
    "PT2043AT6",
    "PT2046AS8",
    "PT2046AT6",
    "PT2051AAD4",
    "PT8A2648WEX",
    "PTC0603X471Q060",
    "PTC0603X471Q070",
    "PTC0603X471Q080",
    "PTC0603X471Q100",
    "PTC0603X471Q110",
    "PTC0603X471Q120",
    "PYQ5868/3774",
    "QMA6100P",
    "QMI8658A",
    "QN0603X103F3950FB",
    "RD602B014B",
    "RD602B016A",
    "RD602C003A",
    "RD611A009C",
    "RD6R1A0019",
    "RD708A029A",
    "RD712A028A",
    "RD712A029C",
    "RDC1014A09",
    "RDC10320RB",
    "RDC1032A0C",
    "RDC501051A",
    "RDC501052A",
    "RDC503051A",
    "RDC503052A",
    "RDC506017A",
    "RDC506018A",
    "RDC803101A",
    "RE46C141SW16TF",
    "RE46C194S16",
    "RH6015C",
    "RH6015D",
    "RH6016C",
    "RH6030",
    "RPR-0521RS",
    "RS6130",
    "Rd-03E-Gesture",
    "Rd-03E-Ranging",
    "Rd-03L_V2",
    "S13131-1536(DYWH)",
    "S18-L262B-2",
    "SC01",
    "SC01B",
    "SC01F",
    "SC02A",
    "SC02B",
    "SC02E",
    "SC02F",
    "SC04B",
    "SC09B",
    "SC12A",
    "SC2202SO-N-TR",
    "SC2242SO-TR",
    "SC2402SO-N-TR",
    "SC2462UA-BK",
    "SC2943SO-TR-Q",
    "SC4001SE-TR",
    "SC4002BU-TR",
    "SC4011DN-TR",
    "SC4011SO-N-TR",
    "SC4015SO-N-A-TR",
    "SC4251D3-TR",
    "SC4251DN-TR",
    "SC4391S6-TR",
    "SC4688DC-TR-Q",
    "SC4689SA-BK-Q",
    "SC4923SO-N-TR",
    "SC60228DC-TR",
    "SC69401DC-SPI-TR-Q",
    "SC69401DC-TR-Q",
    "SC69401HS-TR-Q",
    "SC69411DA-000-TR-Q",
    "SC69431S3-000-TR-Q",
    "SC69431S3-PSI-TR-Q",
    "SC7A20HTR",
    "SCC30-DB-125S",
    "SCD40-D-R1",
    "SCD40-D-R2",
    "SCD41-D-R1",
    "SCW8916B",
    "SD3312A",
    "SD4101R-1",
    "SDNT1005X103F3950FTF",
    "SDNT1608X103F3435FTF",
    "SDNT1608X103F3950FTF",
    "SDNT1608X104F3950FTF",
    "SDNT2012X103F3950FTF",
    "SDP31-500PA-TR-250PCS",
    "SDP36-500PA-TR-250PCS",
    "SDP37-125PA-TR-250PCS",
    "SDP610-500PA",
    "SDP816-125PA",
    "SEN50-SDN-T",
    "SEN63C-SIN-T",
    "SFA40-D-R1",
    "SFH 7074",
    "SFM3505-300-X",
    "SGM452TMS8G/TR",
    "SGP40-D-R4",
    "SGP41-D-R4",
    "SH-SW-C06",
    "SH-SW-C2",
    "SHT20-TR-1.5KS",
    "SHT30-ARP-B2.5KS",
    "SHT30-DIS-B10KS",
    "SHT30-DIS-B2.5KS",
    "SHT30-DIS-F2.5KS",
    "SHT31-ARP-B2.5kS",
    "SHT31-DIS-B2.5kS",
    "SHT31-DIS-F2.5kS",
    "SHT31-DIS-P2.5KS",
    "SHT33-DIS-B2.5kS",
    "SHT35-DIS-F2.5KS",
    "SHT40-AD1B-R2",
    "SHT40-AD1B-R3",
    "SHT40-AD1F-R2",
    "SHT40-AD1P-R2",
    "SHT40-BD1B-R2",
    "SHT40-CD1B-R3",
    "SHT40A-AW1B-R2",
    "SHT40A-FD1B-R2",
    "SHT40I-AD1B-R2",
    "SHT40I-HD1B-R2",
    "SHT41-AD1B-R2",
    "SHT41-AD1F-R2",
    "SHT41A-FD1B-R2",
    "SHT41I-AD1B-R2",
    "SHT45-AD1B-R2",
    "SHTC3-TR-10KS",
    "SHTC3-TR-2.5KS",
    "SI7006-A20-IM1R",
    "SI7021-A20-GM1R",
    "SK1816G-AE3-R",
    "SL-106C",
    "SL1303SB",
    "SL1922",
    "SL2254-5",
    "SL3101-6",
    "SL3102-3",
    "SL3105-6",
    "SL3113-3",
    "SL353HT",
    "SLPT1206AC-LB1",
    "SM353LT",
    "SMD1206-30",
    "SMD1206B050TF/24",
    "SMI230",
    "SMI240",
    "SP490-01-11",
    "SPA06-003",
    "SPL07-003",
    "SPL16-001",
    "SS341RT",
    "SS349RT",
    "SS360NT",
    "SS360ST",
    "SS39ET",
    "SS40AF",
    "SS441R",
    "SS443R",
    "SS496A1",
    "SS49E-JSM",
    "SSP1922",
    "SSP8011AM",
    "STC31-C-R3",
    "STC42A-D-R5",
    "STCC4-D-R3",
    "STK31862",
    "STK3311-X",
    "STK36C61-A",
    "STK8321",
    "STK8328-C",
    "STS40-AD1B-R3",
    "STS40-CD1B-R3",
    "STTS22HTR",
    "STTS751-1DP3F",
    "SW-105AC-10G",
    "SW-168DZW-9G",
    "SW-18015PZR-10G12B3",
    "SW-18025PZR-10G12B5",
    "SW-18110PZR-10G12B2",
    "SW-200CS-19G10G",
    "SW-200D 053",
    "SW-200D-15A10G",
    "SW-200DAC-10G1",
    "SW-200DW-17T3G",
    "SW-200DW-7T5G",
    "SW-200M-14G15N",
    "SW-460-25N10G",
    "SW-460DT",
    "SW-520DS-AB12G",
    "SW-520S-AB185G",
    "SW-58010PD-10B1",
    "SW-58010PWD-4A10S1",
    "SW-58010PWD-4A12S1",
    "SW-58010PWDG-4A12S1",
    "SW-58010PZD-10A10S1",
    "SW-58010PZDG-7A11S1",
    "SW-58012PWD-4A9B1",
    "SW-58015P-ZJ",
    "SW-58015PD-10B3",
    "SW-58025PD-10B5",
    "SW-59010P-WJ",
    "SW-59010P-ZJ",
    "SX9320ICSTRT",
    "SX9324ICSTRT",
    "SY-AG-28BPA",
    "SY-AG-37BM",
    "SY-AQM-37BM",
    "SY-C2H2-37BPM",
    "SY-C2H4-37BM",
    "SY-CH4-11BDPT",
    "SY-CH4-11BSPT",
    "SY-CH4-28BPSA",
    "SY-CH4-35BPC",
    "SY-CH4-35BPM",
    "SY-CH4-35BPS",
    "SY-CH4-37BPM",
    "SY-CH4-47CMC",
    "SY-CO-11BDPT",
    "SY-CO-28BPE",
    "SY-CO-28BPE2",
    "SY-CO-28BPS",
    "SY-CO-35BPM",
    "SY-CO-37BM",
    "SY-CO-37BPM",
    "SY-CO2-11BSPT",
    "SY-CO2-24BMS",
    "SY-CO2-28BMI",
    "SY-DP-36BPF",
    "SY-DS-28BIM",
    "SY-DS-AD",
    "SY-DS-AS",
    "SY-DS-BD",
    "SY-EtOH-37BPM",
    "SY-FRF1-11BSP",
    "SY-GF-35BPM",
    "SY-H2-28BPS",
    "SY-H2-35BPC",
    "SY-H2-35BPM",
    "SY-H2-35BPSC",
    "SY-H2-37BPM",
    "SY-H2S-35BPS",
    "SY-HFLM-11BSP",
    "SY-NH3-28BPS",
    "SY-NH3-35BPM",
    "SY-OPS-21BS",
    "SY-OTB-21BS",
    "SY-SF6-11BDPT",
    "SY-SF6-24BPM",
    "SY-TH-36BP3",
    "SY-TH-36BP5",
    "SY-US-18BD",
    "SY-US-18BRTD",
    "SY-US-18BT",
    "SY-VOC-28BPS",
    "SY-VOC-35BPMA",
    "SY-VOC-35BPMB",
    "SY-VOCs-37BPMA",
    "SY10-VA2",
    "SYMM-CH2-4",
    "SYP16",
    "SYS1002-H2",
    "SYW-1912",
    "T117",
    "T117B",
    "T117B-OW",
    "T117W",
    "T1601B",
    "T1601Z",
    "TC1046VNBTR",
    "TC1047AVNBTR",
    "TC233A",
    "TCD1209DG(8Z,K)",
    "TCD1254GFG(8Z,AA2)",
    "TCD1304DG(8Z,K)",
    "TCIXTMA1",
    "TCP6-MCP1081",
    "TCS40DLR,LF",
    "TCS40DPR,LF",
    "TD-0805-080-A1",
    "TD-1210-X160-A1",
    "TD-1210-X23-A1",
    "TD-1210-X3228-A1",
    "TDBSS0001",
    "TDSEMIC-103A",
    "TDSEMIC-201A",
    "TDSEMIC-488",
    "TDSEMIC-557B",
    "TDSEMIC-616",
    "TEMD6200FX01",
    "TEMT6200FX01",
    "TEPT4400",
    "TEPT5700",
    "TLE49215UHALA1",
    "TLE493DW2B6A0HTSA1",
    "TLE5009E2010FUMA1",
    "TLE5012BE1000",
    "TLE5012BE3005XUMA1",
    "TLE5501 E0002",
    "TLI493DA2B6HTSA1",
    "TLI5012BE1000",
    "TLV493DA1B6HTSA2",
    "TMAG3001A1YBGR",
    "TMAG3001A2YBGR",
    "TMAG5170A1EDGKRQ1",
    "TMAG5170A2QDGKR",
    "TMAG5173C2QDBVRQ1",
    "TMAG5231H1DQDBZR",
    "TMAG5253BA3IQDMRR",
    "TMAG5273A1QDBVR",
    "TMAG5273B1QDBVR",
    "TMAG5273B2QDBVR",
    "TMAG6180EDGKRQ1",
    "TMCS1108A1UQDRQ1",
    "TMF8806-1AM",
    "TMP100NA/3K",
    "TMP101NA/3K",
    "TMP102AIDRLR",
    "TMP102AIDRLR(UMW)",
    "TMP102AQDRLRQ1-TUDI",
    "TMP1075DGKR",
    "TMP1075NDRLR",
    "TMP112AIDRLR(UMW)",
    "TMP112AIDRLR-TUDI",
    "TMP112AQDRLRQ1",
    "TMP112BIDRLR(UMW)",
    "TMP112BIDRLR-TUDI",
    "TMP112NAIDRLR-TUDI",
    "TMP116AIDRVR",
    "TMP117AIDRVR",
    "TMP119AIYBGR",
    "TMP175AIDGKR(UMW)",
    "TMP175AIDGKR-TUDI",
    "TMP175AIDR(UMW)",
    "TMP175AIDR-TUDI",
    "TMP235A2DBZR",
    "TMP235A2DCKR",
    "TMP235A4DBZR",
    "TMP235AEDBZRQ1",
    "TMP236A4DBZR",
    "TMP275AIDGKR",
    "TMP36FSZ(UMW)",
    "TMP36GRTZ(UMW)",
    "TMP36GRTZ-REEL7",
    "TMP432BDGSR",
    "TMP461AIRUNR-S",
    "TMP6131QDYARQ1",
    "TMP6431QDECRQ1",
    "TMP75AIDGKR-TUDI",
    "TMP75AIDR",
    "TMP75AIDR(UMW)",
    "TMP75AIDR-TUDI",
    "TMR2101SO",
    "TPAFE411-QFOR",
    "TPSW-105A-B",
    "TPSW-200D-G",
    "TS01S",
    "TS04",
    "TS04-TD",
    "TS08",
    "TS223B",
    "TTP118-CA6N",
    "TTP223-BA6-TD",
    "TTP223-TD",
    "TTP233H-BA6",
    "TTP233H-HA6",
    "TTY020-CA6",
    "UETCH101DLB0600",
    "UH8100AG-AE3-R",
    "UHE4913G-AE3-R",
    "VB02A",
    "VB10A",
    "VB22A-I",
    "VB22A-U",
    "VB22B-I",
    "VB22B-U",
    "VCNL3030X01-GS08",
    "VCNL36821S",
    "VCNL36828P",
    "VCNL4030X01-GS08",
    "VCNL4040M3OE",
    "VCS2383S",
    "VD6283TX45/1",
    "VEML6030X01",
    "VEML6031X00",
    "VEML6040A3OG",
    "VEML6046X00",
    "VEML7700-TR",
    "VEML7700-TT",
    "VL53L0CXV0DH/1",
    "VL53L1CBV0FY/1",
    "VL53L1CXV0FY/1",
    "VL53L3CXV0DH/1",
    "VL53L4CDV0DH/1",
    "VL53L4CXV0DH/1",
    "VL53L5CXV0GC/1",
    "VL53L8CXV0GC/1",
    "VL53L9CXV0VE/1",
    "VL6180V1NR/1",
    "W1160",
    "WF100DPZ 0.1BG S6 DT",
    "WF100DPZ 0.4BG D6B DT",
    "WF100DPZ 0.4BG S6 DT",
    "WF100DPZ 1BG D6 DT",
    "WF100DPZ 1BG S6 DT",
    "WF100DPZ 2BG S6 DT",
    "WF100SPZ 0.05BG S6 AT",
    "WF100SPZ 0.4BG S6 AT",
    "WF100SPZ 1BG S6 AT",
    "WF162A 11BA T&R",
    "WF162L-11BAR",
    "WF183DE 01BA L8A T&R",
    "WF183DE 15BA L8F T&R",
    "WF183DE 15BA L8N T&R",
    "WF200DPZ 0.005BG S16 DT",
    "WF280A",
    "WF282A",
    "WF3050D 0.4BG L4 DT&R",
    "WF5803F 14BA L8 DT",
    "WF5837F 02BA L4 DT&R",
    "WI-27-203",
    "WI-27-503",
    "WK-MCP1081",
    "WLD-485",
    "WS61",
    "WT4001A-C01",
    "WT4101A-C01",
    "WT4101A-C04L",
    "WT4101B-C04L",
    "WT4101B-C05",
    "WT4102A-C01L",
    "XR3(xp8t)",
    "XW01A",
    "XW01B",
    "XW01T",
    "XW05A",
    "XW06A",
    "XYC-ALS21C-K1",
    "XYC-PI1919GDM-01",
    "XYC-PIR203B-S0",
    "XYC-PIR203Z-S0",
    "XYC-PIR223Z-S0",
    "XYC-PIR224S-S1",
    "XYC-PIR226Z-S0",
    "XYC-PIR244D-D0",
    "XYC-PT0603AC-LB1-S",
    "XYC-PT0805AC-LB1-S",
    "XYC-PT0805BC-B1-S",
    "XYC-PT0805BC-L4-D",
    "XYC-PT1206AC-A8",
    "XYC-PT19C-L1",
    "XYC-PT3528AC-IC",
    "XYC-PT3528AC-L1",
    "XYC-PT3528BC-I9",
    "XYC-PT3E850AC-A1",
    "XYC-PT3E850AC-C4",
    "XYC-PT5E550AC-IC",
    "XYC-PT76B30-L1",
    "XYC-PT76D60-I0",
    "XYC-PTB19B30-L4",
    "XYC-TH4616-S1",
    "YLLCGQ-01-2718-DA1",
    "YM04-CM03-PCBA",
    "ZAM6218A",
    "ZAM6222",
    "ZAM6222B",
    "ZAM6228",
    "ZC25A",
    "ZC25C-1",
    "ZMOD4510AI2R",
    "ZSBM8000QN",
    "ZSCS-2016C-08D-Z4",
    "ZSFS1001-FM",
    "ZSFS1001A-WL",
    "ZSFS1001B-WL",
    "ZSFS1001C-WL",
    "ZSFS1001D-WL",
    "ZSFS1001E-WL",
    "ZSFS1001F-WL",
    "ZSFS1001G-WL",
    "ZSFS1001H-WL",
    "ZSFS1001J-WL",
    "ZSFS1001K-WL",
    "ZSFS1001L-WL",
    "ZSFS1001M-WL",
    "ZSFS1001N-WL",
    "ZSFS1001P-WL",
    "ZSFS1001Q-WL",
    "ZSFS1001R-WL",
    "ZSPD4000QN",
    "ZSPD4003LG",
    "ZSPD4018LG"
};

static int bsp_gap_catalog_known(const char *md) { 
    size_t i, n;
    if (!md || !md[0]) return 0;
    for (i = 0; i < sizeof(bsp_gap_catalog_models) / sizeof(bsp_gap_catalog_models[0]); ++i) {
        n = strlen(bsp_gap_catalog_models[i]);
        if (n > 0 && strncmp(md, bsp_gap_catalog_models[i], n) == 0) return 1;
    }
    return 0;
}

static int bsp_bh1750_read_lux(const char *bus, int addr) {
    unsigned char c = 0x01, d[2];
    int raw;
    if (addr <= 0) addr = 0x23;
    bsp_i2c_write_raw(bus, addr, &c, 1); /* power on */
    c = 0x10; /* continuous H-resolution mode */
    bsp_i2c_write_raw(bus, addr, &c, 1);
    bsp_delay_ms(180);
    if (bsp_i2c_read_bytes(bus, addr, d, 2) != 2) return 0;
    raw = ((int)d[0] << 8) | d[1];
    return (int)((long)raw * 10L / 12L); /* lux = raw / 1.2 */
}

static int bsp_gap_acs_sensitivity(const char *md) {
    if (!md) return 0;
    if (strstr(md, "ACS71240")) {
        if (strstr(md, "030B")) return 66;
        if (strstr(md, "045B")) return 44;
        return 0;
    }
    if (strstr(md, "ACS712")) {
        if (strstr(md, "-05")) return 185;
        if (strstr(md, "-20")) return 100;
        if (strstr(md, "-30")) return 66;
        return 0;
    }
    if (strstr(md, "ACS723") || strstr(md, "ACS724")) {
        if (strstr(md, "-05")) return 400;
        if (strstr(md, "-10")) return 200;
        if (strstr(md, "-20")) return 100;
        if (strstr(md, "-50")) return 40;
        return 0;
    }
    return 0;
}

/* Sensirion SFM3505-300-X (official Datasheet v1.0 10/2025):
 * I2C 7-bit 0x2E, stop 0x3FF9 then start continuous measurement 0x3603,
 * read 9 bytes = three (2 data + CRC8) words. Air raw24 = d0<<16|d1<<8|d3,
 * O2 raw24 = d4<<16|d6<<8|d7. CRC-8 poly 0x31 init 0xFF covers each 2 bytes.
 * Q[slm] = (raw - 0x800000) / 25600 -> return slm*1000. */
static int bsp_flow_sfm3505_read_slm_x1000(const char *bus, int addr, const char *ch)
{
    unsigned char stop[2] = {0x3F, 0xF9};
    unsigned char start[2] = {0x36, 0x03};
    unsigned char d[9];
    long raw;
    int o2 = ch && (strstr(ch, "o2") || strstr(ch, "oxygen"));
    if (addr <= 0) addr = 0x2E;
    bsp_i2c_write_raw(bus, addr, stop, 2);
    bsp_delay_ms(1);
    bsp_i2c_write_raw(bus, addr, start, 2);
    bsp_delay_ms(4);
    if (bsp_i2c_read_bytes(bus, addr, d, 9) != 9) return 0;
    if (bsp_gap_crc8(d, 2) != d[2] || bsp_gap_crc8(d + 3, 2) != d[5] ||
        bsp_gap_crc8(d + 6, 2) != d[8]) return 0;
    raw = o2 ? (((long)d[4] << 16) | ((long)d[6] << 8) | d[7])
             : (((long)d[0] << 16) | ((long)d[1] << 8) | d[3]);
    return (int)((raw - 8388608L) * 1000L / 25600L);
}

static int bsp_gap_model_refine(const char *md, const char *ch, int *out)
{
    if (!out) return 0;
    if (!md) md = "";
    /* 单总线温度 */
    if (bsp_gap_has(md, "DS18B20") || bsp_gap_has(md, "18B20") || bsp_gap_has(md, "MY18") ||
        bsp_gap_has(md, "M1820") || bsp_gap_has(md, "GX18B20") || bsp_gap_has(md, "MTS0")) { *out = bsp_ds18b20_read_x100(g_comp_pin); return 1; }
    /* Sensirion 差压/流量 */
    if (bsp_gap_has(md, "SDP8") || bsp_gap_has(md, "SDP810") || bsp_gap_has(md, "SDP800")) { *out = bsp_pressure_sdp8xx_read_pa(g_comp_bus, g_comp_addr, bsp_gap_has(md, "810") ? 1 : 0); return 1; }
    if (bsp_gap_has(md, "SDP3") || bsp_gap_has(md, "SDP1") || bsp_gap_has(md, "SDP5") || bsp_gap_has(md, "SDP2")) { *out = bsp_pressure_sdp3x_read_pa(g_comp_bus, g_comp_addr, 0x1000, NULL); return 1; }
    if (bsp_gap_has(md, "SFM3505")) { *out = bsp_flow_sfm3505_read_slm_x1000(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SFM3")) { *out = bsp_flow_sfm3xxx_read_slm(g_comp_bus, g_comp_addr, BSP_SFM3000_SCALE, BSP_SFM3000_OFFSET); return 1; }
    if (bsp_gap_has(md, "SFM4") || bsp_gap_has(md, "SFM5") || bsp_gap_has(md, "SFM6")) { *out = bsp_flow_sfm_common_read_slm(g_comp_bus, g_comp_addr, 0x3608); return 1; }
    if (bsp_gap_has(md, "MF570") || bsp_gap_has(md, "D6F") || bsp_gap_has(md, "HAF")) { *out = 0; return 1; } /* 非 SFM 协议，未移植前不冒充 */
    /* 数字超声驱动 ASIC 需专用配置/时间数字接口，不当作模拟换能器 ADC 读取 */
    if (bsp_gap_has(md, "PGA460") || bsp_gap_has(md, "CH201") || bsp_gap_has(md, "ICU-30201") || bsp_gap_has(md, "NCV75215") || bsp_gap_has(md, "MA300D1") || bsp_gap_has(md, "MTDC-")) { *out = 0; return 1; }
    /* 气体: 仅把真正同协议的型号接到 SEN5x / SCD4x / SGP4x / CCS811 */
    if (bsp_gap_has(md, "SEN5")) { *out = bsp_gas_sen5x_read_x10(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SEN6")) { *out = 0; return 1; } /* SEN6x uses Sensirion SHDLC (0x7E framing), not SEN5x direct I2C commands */
    if (bsp_gap_has(md, "SPS30")) { *out = bsp_gas_sps30_read_x10(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SCD4")) { *out = bsp_gas_scd4x_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SGP41")) { *out = bsp_gas_sgp41_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SGP40")) { *out = bsp_gas_sgp4x_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "CCS811")) { *out = bsp_gas_ccs811_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "SCD3") || bsp_gap_has(md, "SFA4") || bsp_gap_has(md, "ENS160") || bsp_gap_has(md, "AGS") ||
        bsp_gap_has(md, "SGP30") || bsp_gap_has(md, "SGP5") || bsp_gap_has(md, "STC31") || (bsp_gap_has(md, "SY-") && !bsp_gap_has(md, "SY-US") && !bsp_gap_has(md, "SY-DP") && !bsp_gap_has(md, "SY-FRF"))) { *out = 0; return 1; }
    if (bsp_gap_has(md, "ZE08") || bsp_gap_has(md, "ZE03") || bsp_gap_has(md, "WZ-S") || bsp_gap_has(md, "HCHO") || bsp_gap_has(md, "ME3")) {
        int ppb = bsp_gas_ze08_read_ppb(g_comp_bus);
        *out = ppb >= 0 ? ppb / 1000 : bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch) * 5000 / 4095;
        return 1;
    }
    if (bsp_gap_has(md, "TGS") || bsp_gap_has(md, "MQ-") || bsp_gap_has(md, "SGPC") || bsp_gap_has(md, "WSP")) {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        int rs = bsp_gas_tgs_rs_ohm(adc, 4095, 5000, 10000, 5000);
        if (strstr(ch, "raw")) *out = adc;
        else if (strstr(ch, "voltage")) *out = adc * 5000 / 4095;
        else *out = rs > 0 ? bsp_gas_tgs_ppm_from_ratio(rs, 10000, 800, 100, 300, 1000) : adc;
        return 1;
    }
    /* 光谱/环境光/接近/UV/ToF: 各芯片独立协议，不跨协议套用 */
    if (bsp_gap_has(md, "AS7343")) { *out = bsp_opt_as7343_channel_x100(g_comp_bus, g_comp_addr, ch, g_comp_threshold); return 1; }
    if (bsp_gap_has(md, "AS7341") || bsp_gap_has(md, "AS735") || bsp_gap_has(md, "AS742") || bsp_gap_has(md, "AS732") || bsp_gap_has(md, "AS733")) { *out = 0; return 1; } /* 寄存器映射与 AS7343 不同 */
    if (bsp_gap_has(md, "TCS34")) { *out = bsp_opt_tcs34xx_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "AS7265")) { *out = bsp_opt_as7265x_read_channel(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "AS7262") || bsp_gap_has(md, "AS7263")) { *out = 0; return 1; } /* 单芯片 AS7262/63 虚拟寄存器协议与 AS7265x 不同 */
    if (bsp_gap_has(md, "VEML6046")) { *out = bsp_opt_veml6046_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "VEML7700") || bsp_gap_has(md, "VEML6030")) { *out = bsp_opt_veml_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "BH1750")) { *out = bsp_bh1750_read_lux(g_comp_bus, g_comp_addr); return 1; }
    if (bsp_gap_has(md, "OPT3101") || bsp_gap_has(md, "VL53") || bsp_gap_has(md, "STHS34")) { *out = 0; return 1; }
    if (bsp_gap_has(md, "OPT40")) { *out = bsp_opt_opt40xx_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "VCNL4040") || bsp_gap_has(md, "VCNL4200")) { *out = bsp_opt_vcnl_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "TMF88") || bsp_gap_has(md, "TMF8")) { *out = bsp_opt_tmf88xx_distance_mm(g_comp_bus, g_comp_addr, md); return 1; }
    if (bsp_gap_has(md, "GUVA") || bsp_gap_has(md, "GUVC") || bsp_gap_has(md, "GUVB") || bsp_gap_has(md, "UVM-30")) { *out = bsp_opt_uv_index_x10(g_comp_bus, bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, md); return 1; }
    /* 电参数/电流计量 */
    if (bsp_gap_has(md, "ADA714") || bsp_gap_has(md, "ADE791") || bsp_gap_has(md, "ADE793") || bsp_gap_has(md, "ADE797") ||
        bsp_gap_has(md, "ADE78") || bsp_gap_has(md, "ADE94") || bsp_gap_has(md, "ATM90E32") || bsp_gap_has(md, "ATM90E36") ||
        bsp_gap_has(md, "RN8209") || bsp_gap_has(md, "BL09") || bsp_gap_has(md, "CS5460")) { *out = 0; return 1; } /* 以上型号寄存器/帧协议与已移植的 ADE9000/ATM90E26/RN8302B 不同 */
    if (bsp_gap_has(md, "ATM90E26") || bsp_gap_has(md, "ADE9000") || bsp_gap_has(md, "MCP39F511") || bsp_gap_has(md, "MCP39F521") ||
        bsp_gap_has(md, "HLW8110") || bsp_gap_has(md, "HLW8112") || bsp_gap_has(md, "RN8302")) { *out = bsp_gap_energy(md, ch); return 1; }
    if (bsp_gap_has(md, "ADE") || bsp_gap_has(md, "ATM90E") || bsp_gap_has(md, "RN82") || bsp_gap_has(md, "MCP39F") || bsp_gap_has(md, "HLW811")) { *out = 0; return 1; }
    if (bsp_gap_has(md, "ACS712") || bsp_gap_has(md, "ACS723") || bsp_gap_has(md, "ACS724") || bsp_gap_has(md, "ACS71240")) {
        int sens = bsp_gap_acs_sensitivity(md);
        *out = sens > 0 ? bsp_energy_hall_current_ma(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, 1650, sens) : 0;
        return 1;
    }
    /* 力/称重应变桥 */
    if (bsp_gap_has(md, "ADS1248")) { *out = bsp_force_ads1248_read24(g_comp_bus, g_comp_pin); return 1; }
    if (bsp_gap_has(md, "ADS1231")) {
        *out = g_comp_cur->pin2[0] ? bsp_force_ads1231_read24(g_comp_pin, g_comp_cur->pin2) : 0;
        return 1;
    }
    if (bsp_gap_has(md, "HX71") || bsp_gap_has(md, "HX7") || bsp_gap_has(md, "CS1237")) {
        *out = g_comp_cur->pin2[0] ? bsp_force_hx711_read24(g_comp_pin, g_comp_cur->pin2, strstr(ch, "b") ? 26 : 25) : 0;
        return 1;
    }
    if (bsp_gap_has(md, "NAU780")) { *out = 0; return 1; } /* NAU7802 is I2C 0x2A (regs 0x00/0x01/0x02/0x1E), not HX711 2-wire */
    if (bsp_gap_has(md, "ZSF")) { *out = 0; return 1; }    /* ZSFS1001 is I2C force sensor, not HX711 */
    if (bsp_gap_has(md, "FX1900")) { *out = 0; return 1; } /* FX1900 analog/amplified output, not HX711 */
    /* 电容-数字转换 IC: AD715x/AD774x/FDC22xx/LDC16xx 的寄存器地址/位宽各不相同，未逐一移植前明确返回 0 */
    if (bsp_gap_has(md, "AD715") || bsp_gap_has(md, "AD774") || bsp_gap_has(md, "FDC22") || bsp_gap_has(md, "FDC10") || bsp_gap_has(md, "LDC16") || bsp_gap_has(md, "LDC10") || bsp_gap_has(md, "LDC13") || bsp_gap_has(md, "PCap") || bsp_gap_has(md, "MCP6")) { *out = 0; return 1; }
    /* IMU: 只有 MPU60xx/MPU9xxx 走 MPU6050 寄存器；其余未移植前返回 0，不套错协议 */
    if (bsp_gap_has(md, "MPU6") || bsp_gap_has(md, "MPU-")) { *out = bsp_imu_read_x100(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "ICM-") || bsp_gap_has(md, "LSM6") || bsp_gap_has(md, "LSM3") || bsp_gap_has(md, "ADXL3") || bsp_gap_has(md, "ADXL2") ||
        bsp_gap_has(md, "BMI") || bsp_gap_has(md, "LIS2DTW") || bsp_gap_has(md, "KXTJ") || bsp_gap_has(md, "KX1") || bsp_gap_has(md, "BMA") ||
        bsp_gap_has(md, "QMA") || bsp_gap_has(md, "QMI") || bsp_gap_has(md, "MMA") || bsp_gap_has(md, "SC7A") || bsp_gap_has(md, "IIM-") ||
        bsp_gap_has(md, "ASM330") || bsp_gap_has(md, "IIS2") || bsp_gap_has(md, "IS3DH") || bsp_gap_has(md, "ADXL100") || bsp_gap_has(md, "ADIS16") || bsp_gap_has(md, "TLI")) { *out = 0; return 1; }
    /* 磁角度: AS5600 是 I2C；其余角度芯片未移植前返回 0 */
    if (bsp_gap_has(md, "AS5600")) { *out = bsp_mag_as5600_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "MT67") || bsp_gap_has(md, "MT65") || bsp_gap_has(md, "MT68") || bsp_gap_has(md, "AS504") || bsp_gap_has(md, "TLE501") || bsp_gap_has(md, "TLE50") ||
        bsp_gap_has(md, "MA7") || bsp_gap_has(md, "MA6") || bsp_gap_has(md, "TMAG5170") || bsp_gap_has(md, "KTH7") || bsp_gap_has(md, "KTH5") || bsp_gap_has(md, "KTH4") ||
        bsp_gap_has(md, "MLX9037") || bsp_gap_has(md, "MLX9036") || bsp_gap_has(md, "SC60") || bsp_gap_has(md, "SC69")) { *out = 0; return 1; }
    /* 3D 磁: LIS2MDL 真 I2C 驱动；TMAG5273/MLX90393/MMC/TLV493 等未移植前返回 0 */
    if (bsp_gap_has(md, "LIS2MDL")) { *out = bsp_mag_lis2mdl_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "TMAG5273") || bsp_gap_has(md, "BMM") || bsp_gap_has(md, "AK09918") || bsp_gap_has(md, "MLX90393") || bsp_gap_has(md, "MMC") ||
        bsp_gap_has(md, "TLV493") || bsp_gap_has(md, "HMC5883") || bsp_gap_has(md, "QMC5883") || bsp_gap_has(md, "HSCDTD")) { *out = 0; return 1; }
    /* 生物电 / PPG */
    if (bsp_gap_has(md, "MAX301")) { *out = bsp_gap_max30102_read(g_comp_bus, g_comp_addr, ch); return 1; }
    if (bsp_gap_has(md, "AD823") || bsp_gap_has(md, "ADAS1") || bsp_gap_has(md, "SFH7")) { *out = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch); return 1; }
    if (bsp_gap_has(md, "MAX86") || bsp_gap_has(md, "MAX300") || bsp_gap_has(md, "ADS129") || bsp_gap_has(md, "ADS131") || bsp_gap_has(md, "AFE4")) { *out = 0; return 1; }
    /* 温度 IC: 模拟输出走 ADC，数字 I2C 走真实寄存器，不把 MCP9700/LM35/KTY 当 I2C */
    if (bsp_gap_has(md, "MCP9700") || bsp_gap_has(md, "TMP235") || bsp_gap_has(md, "LM50") || bsp_gap_has(md, "TC1047")) { *out = bsp_adc_temp_c_to_x100(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, 500, 1000); return 1; }
    if (bsp_gap_has(md, "LM35")) { *out = bsp_adc_temp_c_to_x100(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, 0, 1000); return 1; }
    if (bsp_gap_has(md, "LM60")) { *out = bsp_adc_temp_c_to_x100(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), 3300, 4095, 424, 625); return 1; }
    if (bsp_gap_has(md, "KTY") || bsp_gap_has(md, "STS40") || bsp_gap_has(md, "LM20")) { *out = 0; return 1; }
    if (bsp_gap_has(md, "TMP1") || bsp_gap_has(md, "LM75") || bsp_gap_has(md, "ADT74") || bsp_gap_has(md, "STLM75") || bsp_gap_has(md, "NCT75") || bsp_gap_has(md, "MAX317")) { *out = bsp_th_i2c_read_x100(g_comp_bus, g_comp_addr, md, ch); return 1; }
    /* 指纹/人脸: 不是 GPIO 开关，未移植专用 SDK 前返回 0 */
    if (bsp_gap_has(md, "FPC") || bsp_gap_has(md, "指纹") || bsp_gap_has(md, "人脸")) { *out = 0; return 1; }
    if (bsp_gap_has(md, "BME68") || bsp_gap_has(md, "BME69")) { *out = 0; return 1; }
    /* Not matched by a model-specific driver here: fall through to
     * bsp_gap_family_base(). Family bases are honest: valid analog/digital/
     * resistor-divider bases run, while mixed/broad bases return explicit
     * unsupported (0). Do NOT short-circuit catalog models to 0 here or
     * valid base drivers (SHT4x/AHT/HDC/SHT3x/TMP/LM75, GPIO switches,
     * ADC/divider families) are shadowed and never execute. */
    (void)bsp_gap_catalog_known(md);
    return 0;
}

/* 按族(物理量)给出正确的真实驱动。混合族的细分已在 bsp_gap_model_refine 完成。 */
static int bsp_gap_family_base(int driver_id, const char *md, const char *ch)
{
    switch (driver_id) {
    /* ===== 19 broad gap_* families: no single family-wide protocol. =====
     * Supported models are dispatched by bsp_gap_model_refine above; any
     * unknown/unsupported model returns honest 0 instead of borrowing a
     * neighbouring family's driver. */
    case BSP_COMP_ID_GAP_OPTICAL_SPECTRUM: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_FORCE_TORQUE: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PRESSURE_FLOW: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_LEVEL_RADAR: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_ENERGY_METER: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_BMS_INSULATION: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_GAS_SPECIAL: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_WATER_COD: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_WATER_ION: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_AGRICULTURE: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_TRANSMITTER_420MA: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_VIBRATION_ACOUSTIC: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_MMWAVE_RADAR: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_ENV_RADIATION: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_BIOMEDICAL: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_BIOMETRIC_HMI: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_CAPACITIVE_SENSE: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_MAGNETIC_ANGLE: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_ENCODER_DISPLACEMENT: return bsp_i2c_gap_unsupported(ch);
    /* ===== 32 gap_parts_s* families ===== */
    case BSP_COMP_ID_GAP_PARTS_S1:  return bsp_th_i2c_read_x100(g_comp_bus, g_comp_addr, md, ch); /* md-validated temp/humidity protocols; unknown -> 0 */
    case BSP_COMP_ID_GAP_PARTS_S2:  return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S3:  return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S4:  return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S5:  return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S6:  return bsp_i2c_gap_unsupported(ch); /* mixed temp: DS18B20 1-Wire/ADC/I2C handled by refine */
    case BSP_COMP_ID_GAP_PARTS_S7:  return bsp_i2c_gap_unsupported(ch); /* pressure: only known drivers in refine */
    case BSP_COMP_ID_GAP_PARTS_S8:  return bsp_i2c_gap_unsupported(ch); /* SDP8xx/SDP3x handled by refine */
    case BSP_COMP_ID_GAP_PARTS_S9:  return bsp_i2c_gap_unsupported(ch); /* ambient light: BH1750/VEML/TCS/AS/OPT handled by refine */
    case BSP_COMP_ID_GAP_PARTS_S10: return bsp_i2c_gap_unsupported(ch); /* accel: MPU handled by refine */
    case BSP_COMP_ID_GAP_PARTS_S11: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S12: return bsp_gap_switch(ch); /* vibration SW/HX/TD switches: valid digital switch */
    case BSP_COMP_ID_GAP_PARTS_S13: return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch); /* analog ultrasonic receiver output (raw ADC) */
    case BSP_COMP_ID_GAP_PARTS_S14: return bsp_gap_switch(ch); /* PIR digital output switches */
    case BSP_COMP_ID_GAP_PARTS_S15: return bsp_i2c_gap_unsupported(ch); /* cap sensor: known AD715/AD774/FDC/LDC in refine */
    case BSP_COMP_ID_GAP_PARTS_S16: return bsp_i2c_gap_unsupported(ch); /* proximity: known VCNL/TMF/VL53/OPT in refine */
    case BSP_COMP_ID_GAP_PARTS_S17: return 0; /* image sensors need MIPI/DVP/CCD SDK */
    case BSP_COMP_ID_GAP_PARTS_S18: return bsp_i2c_gap_unsupported(ch); /* force: ADS/HX711 in refine */
    case BSP_COMP_ID_GAP_PARTS_S19: return bsp_i2c_gap_unsupported(ch); /* PPG: MAX30102 in refine */
    case BSP_COMP_ID_GAP_PARTS_S20: return bsp_spi_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S21: return bsp_gap_switch(ch); /* float level switch: valid digital switch */
    case BSP_COMP_ID_GAP_PARTS_S22: return bsp_i2c_gap_unsupported(ch); /* flow: SFM3xxx in refine */
    case BSP_COMP_ID_GAP_PARTS_S23: return bsp_gap_switch(ch); /* TTP touch modules: valid digital switch */
    case BSP_COMP_ID_GAP_PARTS_S24: return bsp_i2c_gap_unsupported(ch); /* mixed special: per-model in refine */
    case BSP_COMP_ID_GAP_PARTS_S25: return bsp_gap_soil_weather(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), "light"); /* photoresistor divider valid for all */
    case BSP_COMP_ID_GAP_PARTS_S26: return bsp_gap_ntc(ch); /* NTC thermistor divider valid for all */
    case BSP_COMP_ID_GAP_PARTS_S27: return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch); /* PTC divider: raw ADC (PTC is not NTC formula) */
    case BSP_COMP_ID_GAP_PARTS_S28: return bsp_gap_switch(ch); /* digital hall switch valid for all */
    case BSP_COMP_ID_GAP_PARTS_S29: return bsp_i2c_gap_unsupported(ch); /* current: sensed ACS models in refine, rest honest 0 */
    case BSP_COMP_ID_GAP_PARTS_S30: return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch); /* linear hall analog voltage */
    case BSP_COMP_ID_GAP_PARTS_S31: return bsp_i2c_gap_unsupported(ch);
    case BSP_COMP_ID_GAP_PARTS_S32: return bsp_i2c_gap_unsupported(ch);
    /* ===== 第二批 4 个真实模拟/GPIO 传感器族 (gap2_s_*) ===== */
    case BSP_COMP_ID_GAP2_S_NTC:   return bsp_gap_ntc(ch);
    case BSP_COMP_ID_GAP2_S_PTC:   return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
    case BSP_COMP_ID_GAP2_S_PHOTO: return bsp_gap_soil_weather(bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch), "light");
    case BSP_COMP_ID_GAP2_S_HALL:  return bsp_gap_switch(ch);
    default: return 0;
    }
}

/* 统一入口: 强型号细分优先, 否则按族物理量。 */
static int bsp_gap_sensor_read(int driver_id, const char *md, const char *ch)
{
    int out = 0;
    if (driver_id == BSP_COMP_ID_GAP2_S_NTC || driver_id == BSP_COMP_ID_GAP2_S_PTC ||
        driver_id == BSP_COMP_ID_GAP2_S_PHOTO || driver_id == BSP_COMP_ID_GAP2_S_HALL)
        return bsp_gap_family_base(driver_id, md, ch);
    if (bsp_gap_model_refine(md, ch, &out)) return out;
    return bsp_gap_family_base(driver_id, md, ch);
}

/* 统一初始化: 按 g_comp_bus 选择 I2C/SPI/UART/ADC 总线初始化。 */
static void bsp_gap_sensor_init(int driver_id)
{
    if (driver_id == BSP_COMP_ID_GAP_PARTS_S17) return; /* image sensor: no generic bus */
    if (strstr(g_comp_bus, "SPI")) {
        bsp_spi_init(g_comp_bus, "PA5", "PA7", "PA6", g_comp_pin);
    } else if (strstr(g_comp_bus, "USART") || strstr(g_comp_bus, "UART")) {
        bsp_uart_init(g_comp_bus,
            (strstr(g_comp_model, "SEN5") || strstr(g_comp_model, "LD")) ? 115200 : 9600,
            "PA9", "PA10");
    } else if (strstr(g_comp_bus, "I2C")) {
        bsp_i2c_init(g_comp_bus, 100000, g_comp_cur->scl, g_comp_cur->sda);
    } else if (strstr(g_comp_bus, "GPIO") || strstr(g_comp_bus, "DO") || strstr(g_comp_bus, "DIGITAL")) {
        if (driver_id == BSP_COMP_ID_GAP_PARTS_S6) {
            bsp_gpio_init(g_comp_pin, BSP_GPIO_OUT_OD);
            bsp_gpio_write(g_comp_pin, 1);
        } else {
            bsp_gpio_init(g_comp_pin, BSP_GPIO_IN_PULLUP);
        }
    } else {
        g_comp_cur->adc_ch = bsp_analog_adc_channel(g_comp_pin, "");
        g_comp_cur->analog = 1;
        bsp_gpio_init(g_comp_pin, BSP_GPIO_ANALOG);
    }
}


/* Family defaults are shared by every model in a gap family; map them to
 * the real 7-bit address of the selected chip when the configured address is
 * unset or still equals the family default.  An explicit non-default address
 * (for example SHT3x ADDR-high 0x45 or BH1750 ADDR-high 0x5C) is preserved. */
static int bsp_gap_fix_i2c_addr(const char *md, int addr)
{
    if (!md) md = "";
    if (strstr(md, "AHT10") || strstr(md, "AHT20") || strstr(md, "AHT21") || strstr(md, "DHT20")) {
        if (addr == 0 || addr == 0x44) return 0x38;
    }
    if (strstr(md, "SHT2") || strstr(md, "HTU21") || strstr(md, "Si70") || strstr(md, "SI70") ||
        strstr(md, "HDC10") || strstr(md, "HDC20")) {
        if (addr == 0 || addr == 0x44) return 0x40;
    }
    if (strstr(md, "SHTC1") || strstr(md, "SHTC3")) {
        if (addr == 0 || addr == 0x44) return 0x70;
    }
    if (strstr(md, "HTS221")) {
        if (addr == 0 || addr == 0x44) return 0x5F;
    }
    if (strstr(md, "SHT4") || strstr(md, "SHT3") || strstr(md, "SHT85") || strstr(md, "HDC302")) {
        if (addr == 0) return 0x44;
    }
    if (strstr(md, "TMP1") || strstr(md, "LM75") || strstr(md, "ADT74") || strstr(md, "STLM75") ||
        strstr(md, "NCT75") || strstr(md, "MAX317")) {
        if (addr == 0 || addr == 0x44 || addr == 0x76) return 0x48;
    }
    if (strstr(md, "SCD4")) {
        if (addr == 0 || addr == 0x61 || addr == 0x58) return 0x62;
    }
    if (strstr(md, "SGP40") || strstr(md, "SGP41")) {
        if (addr == 0 || addr == 0x61 || addr == 0x58) return 0x59;
    }
    if (strstr(md, "CCS811")) {
        if (addr == 0 || addr == 0x61 || addr == 0x58) return 0x5A;
    }
    if (strstr(md, "SEN5") || strstr(md, "SEN6") || strstr(md, "SPS30")) {
        if (addr == 0 || addr == 0x61) return 0x69;
    }
    if (strstr(md, "AS734")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x39;
    }
    if (strstr(md, "TCS34")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x29;
    }
    if (strstr(md, "AS726")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x49;
    }
    if (strstr(md, "VEML6046") || strstr(md, "VEML7700") || strstr(md, "VEML6030")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x10;
    }
    if (strstr(md, "OPT40")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x44;
    }
    if (strstr(md, "VCNL4200")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C || addr == 0x60) return 0x51;
    }
    if (strstr(md, "VCNL4040")) {
        if (addr == 0 || addr == 0x23 || addr == 0x3C) return 0x60;
    }
    if (strstr(md, "TMF88") || strstr(md, "TMF8")) {
        if (addr == 0 || addr == 0x60 || addr == 0x29) return 0x41;
    }
    if (strstr(md, "SDP3")) {
        if (addr == 0 || addr == 0x40) return 0x21;
    }
    if (strstr(md, "SDP8")) {
        if (addr == 0) return 0x40;
    }
    if (strstr(md, "SFM3")) {
        if (addr == 0) return 0x40;
    }
    if (strstr(md, "AS5600")) {
        if (addr == 0 || addr == 0x3C) return 0x36;
    }
    if (strstr(md, "BH1750") || strstr(md, "BH1721") || strstr(md, "BH1751")) {
        if (addr == 0 || addr == 0x3C) return 0x23;
    }
    if (strstr(md, "LIS2MDL")) {
        if (addr == 0) return 0x1E;
    }
    if (strstr(md, "MAX301")) {
        if (addr == 0) return 0x57;
    }
    if (strstr(md, "MPU6") || strstr(md, "MPU-")) {
        if (addr == 0) return 0x68;
    }
    return addr;
}

void bsp_component_init_model(int driver_id, const char *model, const char *pin, const char *bus, const char *address)
{
    char pbuf[3][16];
    int npins = 0;
    char tx[16], rx[16], scl[16], sda[16];
    bsp_component_select(g_comp_slot);
    g_comp_model = model ? model : "";
    if (pin && pin[0]) {
        npins = bsp_split_pins(pin, pbuf);
        if (npins > 0) bsp_pin_copy(g_comp_cur->pin, sizeof(g_comp_cur->pin), pbuf[0]);
        if (npins > 1) bsp_pin_copy(g_comp_cur->pin2, sizeof(g_comp_cur->pin2), pbuf[1]); else g_comp_cur->pin2[0] = 0;
        if (npins > 2) bsp_pin_copy(g_comp_cur->pin3, sizeof(g_comp_cur->pin3), pbuf[2]); else g_comp_cur->pin3[0] = 0;
    }
    if (bus && bus[0]) g_comp_bus = bus;
    g_comp_addr = bsp_gap_fix_i2c_addr(g_comp_model, bsp_comp_parse_addr(address));
    tx[0] = rx[0] = scl[0] = sda[0] = 0;
    if (npins > 0) bsp_pin_copy(tx, sizeof(tx), pbuf[0]);
    if (npins > 1) bsp_pin_copy(rx, sizeof(rx), pbuf[1]);
    if (npins > 0) bsp_pin_copy(scl, sizeof(scl), pbuf[0]);
    if (npins > 1) bsp_pin_copy(sda, sizeof(sda), pbuf[1]);
    if (!bsp_pin_valid_name(scl)) strcpy(scl, "PB6");
    if (!bsp_pin_valid_name(sda)) strcpy(sda, "PB7");
    bsp_pin_copy(g_comp_cur->tx, sizeof(g_comp_cur->tx), tx);
    bsp_pin_copy(g_comp_cur->rx, sizeof(g_comp_cur->rx), rx);
    bsp_pin_copy(g_comp_cur->scl, sizeof(g_comp_cur->scl), scl);
    bsp_pin_copy(g_comp_cur->sda, sizeof(g_comp_cur->sda), sda);
    g_comp_cur->analog = 0;
    if (driver_id == BSP_COMP_ID_SOIL && g_comp_model &&
        (strstr(g_comp_model, "电容") || strstr(g_comp_model, "capacitive") || strstr(g_comp_model, "Capacitive"))) {
        g_comp_cal_low = 1200;   /* 默认湿土 ADC，可用 component.write 的 cal_wet 修改 */
        g_comp_cal_high = 3200;  /* 默认干土 ADC，可用 cal_dry 修改 */
    }
    switch (driver_id) {
    case BSP_COMP_ID_DHT:
    case BSP_COMP_ID_DS18B20:
        bsp_gpio_init(g_comp_pin, BSP_GPIO_OUT_OD); bsp_gpio_write(g_comp_pin, 1); break;
    case BSP_COMP_ID_TH_I2C:
    case BSP_COMP_ID_ENV_PRESSURE:
    case BSP_COMP_ID_CO2_I2C:
    case BSP_COMP_ID_TOF:
    case BSP_COMP_ID_POWER_I2C:
    case BSP_COMP_ID_WEIGHT:
    case BSP_COMP_ID_IR_TEMP:
    case BSP_COMP_ID_OLED:
    case BSP_COMP_ID_LCD_CHAR:
    case BSP_COMP_ID_TFT:
    case BSP_COMP_ID_EEPROM:
    case BSP_COMP_ID_RTC:
    case BSP_COMP_ID_IO_EXPAND:
    case BSP_COMP_ID_IMU:
    case BSP_COMP_ID_BIOMED:
    case BSP_COMP_ID_ENV_MULTI:
    case BSP_COMP_ID_COLOR:
        bsp_i2c_init(g_comp_bus, 100000, g_comp_cur->scl, g_comp_cur->sda); break;
    case BSP_COMP_ID_LIGHT_I2C: {
        int la = g_comp_addr ? g_comp_addr : 0x23;
        if (la == 0x3C) la = 0x23; /* 旧工程默认 0x3C 是 OLED 地址，BH1750 默认 0x23 */
        bsp_i2c_init(g_comp_bus, 100000, g_comp_cur->scl, g_comp_cur->sda);
        if (g_comp_model && (strstr(g_comp_model, "BH1750") || strstr(g_comp_model, "BH1721") || strstr(g_comp_model, "BH1751"))) {
            bsp_i2c_write_cmd(g_comp_bus, la, 0x01); /* Power On */
            bsp_i2c_write_cmd(g_comp_bus, la, 0x10); /* Continuous H-Resolution Mode */
            bsp_delay_ms(180);                      /* 首次转换约 120~180ms */
        }
        break;
    }
    case BSP_COMP_ID_THERMOCOUPLE:
    case BSP_COMP_ID_SPI_FLASH:
    case BSP_COMP_ID_SDCARD:
    case BSP_COMP_ID_DAC_ADC:
        bsp_spi_init(g_comp_bus, "PA5", "PA7", "PA6", g_comp_pin); break;
    case BSP_COMP_ID_CO2_UART:
    case BSP_COMP_ID_DUST_UART:
        /* pin spec is "TX,RX"; default pins follow USART1/2/3 when omitted */
        bsp_uart_init_bus(g_comp_bus, 9600, npins >= 2 ? g_comp_cur->tx : "", npins >= 2 ? g_comp_cur->rx : ""); break;
    case BSP_COMP_ID_WIRELESS_UART:
    case BSP_COMP_ID_ESP8266:
    case BSP_COMP_ID_ESP32_AT:
    case BSP_COMP_ID_NBIOT:
    case BSP_COMP_ID_CAT1:
    case BSP_COMP_ID_GSM_GPRS:
    case BSP_COMP_ID_BLE_AT:
    case BSP_COMP_ID_LORA_UART:
        bsp_uart_init_bus(g_comp_bus, 115200, npins >= 2 ? g_comp_cur->tx : "", npins >= 2 ? g_comp_cur->rx : ""); break;
    case BSP_COMP_ID_MQ_GAS:
    case BSP_COMP_ID_LIGHT_ADC:
    case BSP_COMP_ID_SOIL:
    case BSP_COMP_ID_ENV_ADC:
    case BSP_COMP_ID_POWER_ADC:
    case BSP_COMP_ID_DUST_ADC:
    case BSP_COMP_ID_PHOTO_LM393:
    case BSP_COMP_ID_NTC:
    case BSP_COMP_ID_IR_OBSTACLE:
    case BSP_COMP_ID_PH:
    case BSP_COMP_ID_TDS:
    case BSP_COMP_ID_TURBIDITY:
    case BSP_COMP_ID_LIQUID_LEVEL:
    case BSP_COMP_ID_RAIN:
    case BSP_COMP_ID_FLAME:
    case BSP_COMP_ID_SOUND:
    case BSP_COMP_ID_VIBRATION:
    case BSP_COMP_ID_TILT:
    case BSP_COMP_ID_DISSOLVED_OXYGEN:
    case BSP_COMP_ID_ORP:
        g_comp_cur->adc_ch = bsp_analog_adc_channel(g_comp_pin, address);
        if (strstr(g_comp_bus, "UART") || strstr(g_comp_bus, "USART")) {
            bsp_uart_init_bus(g_comp_bus, 9600, npins >= 2 ? g_comp_cur->tx : "", npins >= 2 ? g_comp_cur->rx : "");
        } else if (strstr(g_comp_bus, "SPI")) {
            bsp_spi_init(g_comp_bus, "PA5", "PA7", "PA6", g_comp_pin);
        } else if (strstr(g_comp_bus, "GPIO") || strstr(g_comp_bus, "DO") || strstr(g_comp_bus, "DIGITAL")) {
            /* 开关量输出型土壤/水位/气体模块 */
            bsp_gpio_init(g_comp_pin, BSP_GPIO_IN_PULLUP);
        } else {
            g_comp_cur->analog = 1;
            bsp_gpio_init(g_comp_pin, BSP_GPIO_ANALOG);
        }
        break;
    case BSP_COMP_ID_PIR:
    case BSP_COMP_ID_HALL:
    case BSP_COMP_ID_TOUCH:
    case BSP_COMP_ID_INPUT_HID:
    case BSP_COMP_ID_IR:
    case BSP_COMP_ID_IR_SLOT:
    case BSP_COMP_ID_WATER_FLOW:
        bsp_gpio_init(g_comp_pin, BSP_GPIO_IN_PULLUP); break;
    case BSP_COMP_ID_SEVENSEG: {
        int bi;
        for (bi = 0; bi < 8; ++bi) { char pb[8]; snprintf(pb, sizeof(pb), "PB%d", bi); bsp_gpio_init(pb, BSP_GPIO_OUT_PP); bsp_gpio_write(pb, 0); }
        for (bi = 12; bi < 16; ++bi) { char pb[8]; snprintf(pb, sizeof(pb), "PB%d", bi); bsp_gpio_init(pb, BSP_GPIO_OUT_PP); bsp_gpio_write(pb, 1); }
        break;
    }
    case BSP_COMP_ID_RELAY:
    case BSP_COMP_ID_LED:
    case BSP_COMP_ID_PWM_LED:
    case BSP_COMP_ID_BUZZER:
    case BSP_COMP_ID_MOTOR:
    case BSP_COMP_ID_SERVO:
    case BSP_COMP_ID_STEPPER:
    case BSP_COMP_ID_ULTRASONIC:
        bsp_gpio_init(g_comp_pin, BSP_GPIO_OUT_PP); bsp_gpio_write(g_comp_pin, 0);
        if (g_comp_cur->pin2[0]) bsp_gpio_init(g_comp_cur->pin2, BSP_GPIO_IN_PULLDOWN);
        break;
    case BSP_COMP_ID_HEATER:
        bsp_gpio_init(g_comp_pin, BSP_GPIO_OUT_PP); bsp_gpio_write(g_comp_pin, 0);
        if (g_comp_cur->pin2[0]) { bsp_gpio_init(g_comp_cur->pin2, BSP_GPIO_OUT_PP); bsp_gpio_write(g_comp_cur->pin2, 0); }
        g_comp_cur->heater_level = 0;
        break;
    case BSP_COMP_ID_CURTAIN:
        bsp_gpio_init(g_comp_pin, BSP_GPIO_OUT_PP); bsp_gpio_write(g_comp_pin, 0);
        if (g_comp_cur->pin2[0]) { bsp_gpio_init(g_comp_cur->pin2, BSP_GPIO_OUT_PP); bsp_gpio_write(g_comp_cur->pin2, 0); }
        if (g_comp_cur->pin3[0]) { bsp_gpio_init(g_comp_cur->pin3, BSP_GPIO_OUT_PP); bsp_gpio_write(g_comp_cur->pin3, 0); }
        g_comp_cur->curtain_state = 0;
        break;
    case BSP_COMP_ID_GAP_OPTICAL_SPECTRUM:
    case BSP_COMP_ID_GAP_FORCE_TORQUE:
    case BSP_COMP_ID_GAP_PRESSURE_FLOW:
    case BSP_COMP_ID_GAP_LEVEL_RADAR:
    case BSP_COMP_ID_GAP_ENERGY_METER:
    case BSP_COMP_ID_GAP_BMS_INSULATION:
    case BSP_COMP_ID_GAP_GAS_SPECIAL:
    case BSP_COMP_ID_GAP_WATER_COD:
    case BSP_COMP_ID_GAP_WATER_ION:
    case BSP_COMP_ID_GAP_AGRICULTURE:
    case BSP_COMP_ID_GAP_TRANSMITTER_420MA:
    case BSP_COMP_ID_GAP_VIBRATION_ACOUSTIC:
    case BSP_COMP_ID_GAP_MMWAVE_RADAR:
    case BSP_COMP_ID_GAP_ENV_RADIATION:
    case BSP_COMP_ID_GAP_BIOMEDICAL:
    case BSP_COMP_ID_GAP_BIOMETRIC_HMI:
    case BSP_COMP_ID_GAP_CAPACITIVE_SENSE:
    case BSP_COMP_ID_GAP_MAGNETIC_ANGLE:
    case BSP_COMP_ID_GAP_ENCODER_DISPLACEMENT:
    case BSP_COMP_ID_GAP_PARTS_S1:
    case BSP_COMP_ID_GAP_PARTS_S2:
    case BSP_COMP_ID_GAP_PARTS_S3:
    case BSP_COMP_ID_GAP_PARTS_S4:
    case BSP_COMP_ID_GAP_PARTS_S5:
    case BSP_COMP_ID_GAP_PARTS_S6:
    case BSP_COMP_ID_GAP_PARTS_S7:
    case BSP_COMP_ID_GAP_PARTS_S8:
    case BSP_COMP_ID_GAP_PARTS_S9:
    case BSP_COMP_ID_GAP_PARTS_S10:
    case BSP_COMP_ID_GAP_PARTS_S11:
    case BSP_COMP_ID_GAP_PARTS_S12:
    case BSP_COMP_ID_GAP_PARTS_S13:
    case BSP_COMP_ID_GAP_PARTS_S14:
    case BSP_COMP_ID_GAP_PARTS_S15:
    case BSP_COMP_ID_GAP_PARTS_S16:
    case BSP_COMP_ID_GAP_PARTS_S17:
    case BSP_COMP_ID_GAP_PARTS_S18:
    case BSP_COMP_ID_GAP_PARTS_S19:
    case BSP_COMP_ID_GAP_PARTS_S20:
    case BSP_COMP_ID_GAP_PARTS_S21:
    case BSP_COMP_ID_GAP_PARTS_S22:
    case BSP_COMP_ID_GAP_PARTS_S23:
    case BSP_COMP_ID_GAP_PARTS_S24:
    case BSP_COMP_ID_GAP_PARTS_S25:
    case BSP_COMP_ID_GAP_PARTS_S26:
    case BSP_COMP_ID_GAP_PARTS_S27:
    case BSP_COMP_ID_GAP_PARTS_S28:
    case BSP_COMP_ID_GAP_PARTS_S29:
    case BSP_COMP_ID_GAP_PARTS_S30:
    case BSP_COMP_ID_GAP_PARTS_S31:
    case BSP_COMP_ID_GAP_PARTS_S32:
    case BSP_COMP_ID_GAP2_S_NTC:
    case BSP_COMP_ID_GAP2_S_PTC:
    case BSP_COMP_ID_GAP2_S_PHOTO:
    case BSP_COMP_ID_GAP2_S_HALL:
        bsp_gap_sensor_init(driver_id);
        break;
    default:
        bsp_gpio_init(g_comp_pin, BSP_GPIO_IN_PULLUP); break;
    }
}

static int bsp_hcsr04_measure_us(const char *trig, const char *echo)
{
    uint32_t t0, cycles_per_us;
    if (!trig || !trig[0] || !echo || !echo[0]) return 0;
    bsp_gpio_write(trig, 0);
    bsp_delay_us_rough(2);
    bsp_gpio_write(trig, 1);
    bsp_delay_us_rough(10);
    bsp_gpio_write(trig, 0);
    bsp_dwt_enable();
#if defined(DWT) && defined(CoreDebug)
    cycles_per_us = SystemCoreClock / 1000000UL;
    if (cycles_per_us == 0) cycles_per_us = 1;
    t0 = DWT->CYCCNT;
    while (!bsp_gpio_read(echo)) {
        if ((uint32_t)(DWT->CYCCNT - t0) > 20000UL * cycles_per_us) return 0;
    }
    t0 = DWT->CYCCNT;
    while (bsp_gpio_read(echo)) {
        if ((uint32_t)(DWT->CYCCNT - t0) > 60000UL * cycles_per_us) return 0;
    }
    return (int)((DWT->CYCCNT - t0) / cycles_per_us);
#else
    t0 = bsp_millis();
    while (!bsp_gpio_read(echo)) {
        if ((uint32_t)(bsp_millis() - t0) > 20u) return 0;
    }
    t0 = bsp_millis();
    while (bsp_gpio_read(echo)) {
        if ((uint32_t)(bsp_millis() - t0) > 60u) return 0;
    }
    return (int)((bsp_millis() - t0) * 1000u);
#endif
}

int bsp_component_read_model(int driver_id, const char *model, const char *channel)
{
    const char *ch = channel ? channel : "value";
    const char *md = model ? model : g_comp_model;
    int raw = 0;
    int addr;
    bsp_component_select(g_comp_slot);
    addr = g_comp_addr;
    switch (driver_id) {
    case BSP_COMP_ID_DHT: {
        uint8_t dht[5] = {0};
        int is_dht22 = md && (strstr(md, "DHT22") || strstr(md, "AM2302") || strstr(md, "AM2301"));
        unsigned now = bsp_millis();
        unsigned interval = is_dht22 ? 2000u : 1000u;
        /* DHT11 requires >=1 s between conversions (DHT22 >=2 s). Reading
         * temperature and humidity from two adjacent blocks within the same
         * loop must reuse one sample instead of triggering a second bus read. */
        if (!g_comp_cur->dht_valid || (unsigned)(now - g_comp_cur->dht_last_ms) >= interval) {
            if (bsp_dht_read_raw(g_comp_pin, dht)) {
                if (is_dht22) {
                    int hum = ((int)dht[0] << 8) | (int)dht[1];
                    int temp = (((int)(dht[2] & 0x7F)) << 8) | (int)dht[3];
                    if (dht[2] & 0x80) temp = -temp;
                    g_comp_cur->dht_hum_x10 = hum;
                    g_comp_cur->dht_temp_x10 = temp;
                } else {
                    g_comp_cur->dht_hum_x10 = (int)dht[0] * 10 + ((int)dht[1] > 9 ? 9 : (int)dht[1]);
                    g_comp_cur->dht_temp_x10 = (int)dht[2] * 10 + ((int)dht[3] > 9 ? 9 : (int)dht[3]);
                }
                g_comp_cur->dht_last_ms = now;
                g_comp_cur->dht_valid = 1;
            }
        }
        if (strstr(ch, "humidity")) {
            if (strstr(ch, "x10") || strstr(ch, "0.1")) return g_comp_cur->dht_hum_x10;
            return g_comp_cur->dht_hum_x10 / 10;
        }
        if (strstr(ch, "x10") || strstr(ch, "0.1")) return g_comp_cur->dht_temp_x10;
        return g_comp_cur->dht_temp_x10 / 10;
    }
    case BSP_COMP_ID_DS18B20: {
        int x10 = bsp_ds18b20_read_x10(g_comp_pin);
        if (strstr(ch, "x10") || strstr(ch, "tenth") || strstr(ch, "raw")) return x10;
        return x10 >= 0 ? (x10 + 5) / 10 : (x10 - 5) / 10;
    }
    case BSP_COMP_ID_TH_I2C: {
        int reg = strstr(md, "SHT") ? 0xF3 : (strstr(md, "AHT") ? 0xAC : (strstr(md, "Si70") ? 0xE0 : 0x00));
        if (addr == 0) addr = strstr(md, "SHT") ? 0x44 : (strstr(md, "AHT") ? 0x38 : 0x40);
        raw = bsp_i2c_read_reg(g_comp_bus, addr, reg);
        if (strstr(ch, "humidity")) return (raw & 0xFF) * 100 / 255;
        return ((raw & 0xFF) * 80 / 255) - 20;
    }
    case BSP_COMP_ID_LIGHT_I2C: {
        int la = addr ? addr : 0x23;
        if (la == 0x3C) la = 0x23; /* 兼容旧工程误用 OLED 默认地址 */
        if (md && (strstr(md, "BH1750") || strstr(md, "BH1721") || strstr(md, "BH1751"))) {
            int raw16 = bsp_i2c_read16(g_comp_bus, la);
            if (raw16 > 0) g_comp_cur->bh1750_last = raw16;
            else raw16 = g_comp_cur->bh1750_last;
            if (strstr(ch, "raw")) return raw16;
            if (strstr(ch, "lux") || strstr(ch, "light") || strstr(ch, "illuminance") || strstr(ch, "value")) {
                return (int)((long)raw16 * 10L / 12L); /* BH1750: lux = raw / 1.2 */
            }
            return (int)((long)raw16 * 10L / 12L);
        }
        raw = bsp_i2c_read_reg(g_comp_bus, la, 0x10);
        return raw & 0xFF;
    }
    case BSP_COMP_ID_THERMOCOUPLE:
    case BSP_COMP_ID_SPI_FLASH:
    case BSP_COMP_ID_DAC_ADC: {
        int hi = (int)bsp_spi_transfer(g_comp_bus, 0x00);
        int lo = (int)bsp_spi_transfer(g_comp_bus, 0x00);
        raw = ((hi & 0xFF) << 8) | (lo & 0xFF);
        if (driver_id == BSP_COMP_ID_THERMOCOUPLE) return (raw >> 3) / 4;
        return raw;
    }
    case BSP_COMP_ID_ENV_PRESSURE:
        if (strstr(ch, "wind") || strstr(ch, "rain") || strstr(ch, "radiation") || strstr(ch, "par") || strstr(ch, "uv")) return bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x76, 0xFA);
        return strstr(ch, "pressure") ? (100000 + (raw & 0xFF) * 100) : (((raw & 0xFF) * 80 / 255) - 20) * 100;
    case BSP_COMP_ID_CO2_I2C:
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x61, 0x08);
        return (raw & 0xFF) * 1600 / 255;
    case BSP_COMP_ID_CO2_UART: {
        if (md && strstr(md, "JW01")) {
            uint8_t buf[32] = {0};
            int n = bsp_uart_recv(g_comp_bus, buf, (int)sizeof(buf));
            int co2 = 0, tvoc = 0, hcho = 0, found = 0;
            int k, j;
            for (k = 0; k + 5 < n; ++k) {
                if (buf[k] != 0x2C) continue;
                /* JW01 9 字节格式：2C E4 TVOC_H TVOC_L CH2O_H CH2O_L CO2_H CO2_L CHECKSUM */
                if (k + 8 < n && buf[k + 1] == 0xE4) {
                    uint8_t sum = 0;
                    for (j = 0; j < 8; ++j) sum = (uint8_t)(sum + buf[k + j]);
                    if (sum == buf[k + 8]) {
                        tvoc = ((int)buf[k + 2] << 8) | (int)buf[k + 3];
                        hcho = ((int)buf[k + 4] << 8) | (int)buf[k + 5];
                        co2 = ((int)buf[k + 6] << 8) | (int)buf[k + 7];
                        found = 1;
                        k += 8;
                        continue;
                    }
                }
                /* JW01 6 字节格式：2C CO2_H CO2_L 03 FF CHECKSUM */
                {
                    uint8_t sum = (uint8_t)(buf[k] + buf[k + 1] + buf[k + 2] + buf[k + 3] + buf[k + 4]);
                    if (sum == buf[k + 5]) {
                        co2 = ((int)buf[k + 1] << 8) | (int)buf[k + 2];
                        found = 1;
                        k += 5;
                    }
                }
            }
            if (!found) return 0;
            if (strstr(ch, "tvoc") || strstr(ch, "voc")) return tvoc;
            if (strstr(ch, "hcho") || strstr(ch, "formaldehyde") || strstr(ch, "甲醛")) return hcho;
            return co2;
        }
        {
            uint8_t req[9] = {0xFF, 0x01, 0x86, 0x00, 0x00, 0x00, 0x00, 0x00, 0x79};
            uint8_t resp[9] = {0};
            bsp_uart_send_bytes(g_comp_bus, req, 9);
            bsp_uart_recv(g_comp_bus, resp, 9);
            if (resp[0] == 0xFF && resp[1] == 0x86) return ((int)resp[2] << 8) | resp[3];
            return 0;
        }
    }
    case BSP_COMP_ID_MQ_GAS: {
        int adc;
        if (!g_comp_cur->analog) {
            int st = bsp_gpio_read(g_comp_pin) ? 1 : 0;
            if (strstr(ch, "raw")) return st;
            if (strstr(ch, "state") || strstr(ch, "alarm") || strstr(ch, "air") || strstr(ch, "quality")) return st;
            return st * 100;
        }
        adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "state")) return (adc > g_comp_threshold) ? 1 : 0;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (bsp_model_is_oxygen(md)) {
            int zero = g_comp_cal_low;
            int span = g_comp_cal_high;
            int x10;
            if (span <= zero) span = zero + 4095;
            x10 = (adc - zero) * 209 / (span - zero);
            x10 = bsp_clamp(x10, 0, 2090);
            if (strstr(ch, "x10") || strstr(ch, "permille")) return x10;
            if (strstr(ch, "o2") || strstr(ch, "percent") || strstr(ch, "conc") || strstr(ch, "value")) return (x10 + 5) / 10;
            return x10;
        }
        if (md && (strstr(md, "MQ-135") || strstr(md, "MQ135") || strstr(md, "ZMQ-135") ||
                   strstr(md, "空气质量") || strstr(md, "异味") || strstr(md, "air quality") || strstr(md, "Air Quality"))) {
            int vout = adc * 3300 / 4095;
            int ratio_x100;
            if (vout < 50) vout = 50;
            if (vout > 4900) vout = 4900;
            {
                long rs = 10000L * (5000L - vout) / vout;
                int r0 = g_comp_cur->mq_r0 > 0 ? g_comp_cur->mq_r0 : 10000;
                ratio_x100 = (int)(rs * 100L / r0);
            }
            if (strstr(ch, "ratio")) return ratio_x100;
            if (strstr(ch, "rs")) return ratio_x100 * g_comp_cur->mq_r0 / 100;
            if (strstr(ch, "air") || strstr(ch, "odor") || strstr(ch, "quality")) {
                return bsp_clamp((ratio_x100 - 100) * 100 / 500, 0, 100); /* 数值越高空气越清洁 */
            }
            return bsp_mq135_ppm_est(ratio_x100);
        }
        if (strstr(ch, "ppm")) return (adc > 4095 ? 4095 : adc) * 5000 / 4095;
        return (adc > 4095 ? 4095 : adc) * 5000 / 4095;
    }
    case BSP_COMP_ID_SOIL: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        int span;
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "temperature")) return 2500;
        span = g_comp_cal_high - g_comp_cal_low;
        if (span <= 0) span = 4095;
        return bsp_clamp((g_comp_cal_high - adc) * 100 / span, 0, 100);
    }
    case BSP_COMP_ID_LIGHT_ADC:
    case BSP_COMP_ID_ENV_ADC:
    case BSP_COMP_ID_POWER_ADC:
    case BSP_COMP_ID_DUST_ADC: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        return adc;
    }
    case BSP_COMP_ID_PIR:
    case BSP_COMP_ID_TOUCH:
    case BSP_COMP_ID_HALL:
    case BSP_COMP_ID_INPUT_HID:
    case BSP_COMP_ID_IR:
        return bsp_gpio_read(g_comp_pin);
    case BSP_COMP_ID_ULTRASONIC: {
        const char *echo = g_comp_cur->pin2[0] ? g_comp_cur->pin2 : "";
        uint32_t us = (uint32_t)bsp_hcsr04_measure_us(g_comp_pin, echo);
        if (strcmp(ch, "pulse_us") == 0) return (int)us;
        if (us > 23530u) us = 23530u; /* 约 400cm 上限 */
        if (strcmp(ch, "distance_mm") == 0) return (int)((us * 17u) / 100u);
        return (int)((us * 17u) / 1000u);
    }
    case BSP_COMP_ID_TOF:
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x29, 0x00);
        return (raw & 0xFF) * 10;
    case BSP_COMP_ID_IMU:
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x68, strstr(ch, "gyro") ? 0x43 : 0x3B);
        return (int)(int16_t)raw;
    case BSP_COMP_ID_POWER_I2C:
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x40, strstr(ch, "current") ? 0x01 : (strstr(ch, "power") ? 0x03 : 0x02));
        return raw;
    case BSP_COMP_ID_WEIGHT:
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x60, 0x00);
        return raw;
    case BSP_COMP_ID_IR_TEMP:
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x5A, 0x07);
        return ((raw & 0xFF) * 100) / 2 - 2000;
    case BSP_COMP_ID_BIOMED:
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x57, 0x03);
        return raw & 0xFF;
    case BSP_COMP_ID_DUST_UART: {
        uint8_t cmd[4] = {0xFF, 0x01, 0x86, 0x00};
        uint8_t resp[32] = {0};
        bsp_uart_send_bytes(g_comp_bus, cmd, 4);
        bsp_uart_recv(g_comp_bus, resp, 32);
        return ((int)resp[4] << 8) | resp[5];
    }
    case BSP_COMP_ID_PHOTO_LM393: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "state")) return bsp_gpio_read(g_comp_pin) ? 0 : 1;
        if (strstr(ch, "alarm")) return (adc < g_comp_threshold) ? 1 : 0;
        if (strstr(ch, "lux")) return adc * 100 / 4095;
        if (strstr(ch, "light")) return 100 - bsp_clamp(adc * 100 / 4095, 0, 100);
        return adc;
    }
    case BSP_COMP_ID_NTC: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        return bsp_ntc_temp_x100(adc);
    }
    case BSP_COMP_ID_IR_OBSTACLE: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "distance")) return (4095 - adc) / 40;
        if (strstr(ch, "alarm")) return (adc < g_ir_obstacle_threshold) ? 1 : 0;
        return (adc < g_ir_obstacle_threshold) ? 1 : 0;
    }
    case BSP_COMP_ID_IR_SLOT:
        if (strstr(ch, "count")) return (int)g_ir_slot_count;
        if (strstr(ch, "rpm")) return (int)g_ir_slot_count * 60000 / 20 / 1000;
        if (strstr(ch, "speed")) return (int)g_ir_slot_count * 3;
        return bsp_gpio_read(g_comp_pin) ? 0 : 1;
    case BSP_COMP_ID_ENV_MULTI: {
        int reg = strstr(ch, "pressure") ? 0xF7 : (strstr(ch, "humidity") ? 0x5D : (strstr(ch, "light") ? 0x4E : (strstr(ch, "co2") ? 0x08 : (strstr(ch, "tvoc") ? 0x0A : 0xFA))));
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : strstr(md, "SGP") ? 0x58 : (strstr(md, "SCD") ? 0x61 : (strstr(md, "BH1750") ? 0x23 : 0x76)), reg);
        if (strstr(ch, "pressure")) return (raw & 0xFF) * 100 + 90000;
        if (strstr(ch, "humidity")) return bsp_clamp((raw & 0xFF) * 100 / 255, 0, 100);
        if (strstr(ch, "light")) return raw & 0xFFFF;
        if (strstr(ch, "co2")) return (raw & 0xFF) * 20 + 400;
        if (strstr(ch, "tvoc")) return (raw & 0xFF);
        if (strstr(ch, "aqi")) return (raw & 0xFF) * 5;
        return bsp_clamp(((raw & 0xFF) * 80 / 255) - 20, -20, 80) * 100;
    }
    case BSP_COMP_ID_PH: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "state")) return (adc > g_comp_threshold) ? 1 : 0;
        return 700 + (4095 - adc) * 700 / 4095;
    }
    case BSP_COMP_ID_TDS: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "ec")) return adc * 2000 / 4095;
        if (strstr(ch, "temperature")) return 2500;
        return adc * 1000 / 4095;
    }
    case BSP_COMP_ID_TURBIDITY: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "ntu")) return bsp_clamp(3000 - adc * 3000 / 4095, 0, 3000);
        return bsp_clamp(adc * 100 / 4095, 0, 100);
    }
    case BSP_COMP_ID_LIQUID_LEVEL: {
        int adc;
        int level_span;
        int level_pct;
        if (!g_comp_cur->analog) {
            int st = bsp_gpio_read(g_comp_pin) ? 1 : 0;
            if (strstr(ch, "raw")) return st;
            if (strstr(ch, "state") || strstr(ch, "leak") || strstr(ch, "alarm")) return st;
            if (strstr(ch, "percent") || strstr(ch, "level") || strstr(ch, "value")) return st * 100;
            return st;
        }
        adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        level_span = g_comp_cal_high - g_comp_cal_low;
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "state")) return (adc > g_comp_threshold) ? 1 : 0;
        if (strstr(ch, "leak")) return (adc > g_comp_threshold) ? 0 : 1;
        if (strstr(ch, "distance")) return adc / 40;
        if (level_span <= 0) level_span = 4095;
        level_pct = bsp_clamp((adc - g_comp_cal_low) * 100 / level_span, 0, 100);
        return level_pct;
    }
    case BSP_COMP_ID_WIRELESS_UART: {
        uint8_t wbuf[32];
        int wn = bsp_uart_recv(g_comp_bus, wbuf, (int)sizeof(wbuf));
        if (strstr(ch, "len") || strstr(ch, "count")) return wn;
        if (wn <= 0) return 0;
        return (int)wbuf[0];
    }
    case BSP_COMP_ID_HEATER:
        if (strstr(ch, "level") || strstr(ch, "state") || strstr(ch, "value")) return g_comp_cur->heater_level;
        return g_comp_cur->heater_level;
    case BSP_COMP_ID_CURTAIN:
        if (strstr(ch, "state") || strstr(ch, "pos")) return g_comp_cur->curtain_state;
        return g_comp_cur->curtain_state;
    case BSP_COMP_ID_RAIN: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "state")) return bsp_gpio_read(g_comp_pin) ? 0 : 1;
        if (strstr(ch, "raw")) return adc;
        return bsp_clamp(adc * 100 / 4095, 0, 100);
    }
    case BSP_COMP_ID_FLAME: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "state")) return (adc > g_comp_threshold) ? 1 : 0;
        if (strstr(ch, "raw")) return adc;
        return adc * 100 / 4095;
    }
    case BSP_COMP_ID_SOUND: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "state")) return (adc > g_comp_threshold) ? 1 : 0;
        if (strstr(ch, "raw")) return adc;
        return adc * 100 / 4095;
    }
    case BSP_COMP_ID_DISSOLVED_OXYGEN: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "temperature")) return 2500;
        return bsp_clamp(adc * 2000 / 4095, 0, 2000);
    }
    case BSP_COMP_ID_ORP: {
        int adc = bsp_adc_read(g_comp_bus, g_comp_cur->adc_ch);
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "raw")) return adc;
        return (adc * 2000 / 4095) - 1000;
    }
    case BSP_COMP_ID_VIBRATION:
    case BSP_COMP_ID_TILT:
        if (strstr(ch, "count")) return g_vibration_count;
        return bsp_gpio_read(g_comp_pin) ? 0 : 1;
    case BSP_COMP_ID_WATER_FLOW:
        if (strstr(ch, "pulses")) return (int)g_water_flow_pulses;
        if (strstr(ch, "total")) return (int)g_water_flow_pulses * 1000 / 450;
        if (strstr(ch, "flow")) {
            unsigned now = bsp_millis();
            unsigned dt = now - g_water_flow_last_ms;
            if (dt > 0) return (int)(g_water_flow_pulses * 60000U / 450U / dt);
            return 0;
        }
        return (int)g_water_flow_pulses;
    case BSP_COMP_ID_COLOR: {
        int reg = strstr(ch, "temp") ? 0x06 : (strstr(ch, "lux") ? 0x04 : (strstr(ch, "proximity") ? 0x0C : 0x10));
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x39, reg);
        if (strstr(ch, "rgb")) return raw & 0xFFFFFF;
        if (strstr(ch, "proximity")) return raw & 0xFF;
        if (strstr(ch, "lux")) return (raw & 0xFFFF) * 10;
        return (raw & 0xFF) * 100;
    }
    case BSP_COMP_ID_GAP_OPTICAL_SPECTRUM:
    case BSP_COMP_ID_GAP_FORCE_TORQUE:
    case BSP_COMP_ID_GAP_PRESSURE_FLOW:
    case BSP_COMP_ID_GAP_LEVEL_RADAR:
    case BSP_COMP_ID_GAP_ENERGY_METER:
    case BSP_COMP_ID_GAP_BMS_INSULATION:
    case BSP_COMP_ID_GAP_GAS_SPECIAL:
    case BSP_COMP_ID_GAP_WATER_COD:
    case BSP_COMP_ID_GAP_WATER_ION:
    case BSP_COMP_ID_GAP_AGRICULTURE:
    case BSP_COMP_ID_GAP_TRANSMITTER_420MA:
    case BSP_COMP_ID_GAP_VIBRATION_ACOUSTIC:
    case BSP_COMP_ID_GAP_MMWAVE_RADAR:
    case BSP_COMP_ID_GAP_ENV_RADIATION:
    case BSP_COMP_ID_GAP_BIOMEDICAL:
    case BSP_COMP_ID_GAP_BIOMETRIC_HMI:
    case BSP_COMP_ID_GAP_CAPACITIVE_SENSE:
    case BSP_COMP_ID_GAP_MAGNETIC_ANGLE:
    case BSP_COMP_ID_GAP_ENCODER_DISPLACEMENT:
    case BSP_COMP_ID_GAP_PARTS_S1:
    case BSP_COMP_ID_GAP_PARTS_S2:
    case BSP_COMP_ID_GAP_PARTS_S3:
    case BSP_COMP_ID_GAP_PARTS_S4:
    case BSP_COMP_ID_GAP_PARTS_S5:
    case BSP_COMP_ID_GAP_PARTS_S6:
    case BSP_COMP_ID_GAP_PARTS_S7:
    case BSP_COMP_ID_GAP_PARTS_S8:
    case BSP_COMP_ID_GAP_PARTS_S9:
    case BSP_COMP_ID_GAP_PARTS_S10:
    case BSP_COMP_ID_GAP_PARTS_S11:
    case BSP_COMP_ID_GAP_PARTS_S12:
    case BSP_COMP_ID_GAP_PARTS_S13:
    case BSP_COMP_ID_GAP_PARTS_S14:
    case BSP_COMP_ID_GAP_PARTS_S15:
    case BSP_COMP_ID_GAP_PARTS_S16:
    case BSP_COMP_ID_GAP_PARTS_S17:
    case BSP_COMP_ID_GAP_PARTS_S18:
    case BSP_COMP_ID_GAP_PARTS_S19:
    case BSP_COMP_ID_GAP_PARTS_S20:
    case BSP_COMP_ID_GAP_PARTS_S21:
    case BSP_COMP_ID_GAP_PARTS_S22:
    case BSP_COMP_ID_GAP_PARTS_S23:
    case BSP_COMP_ID_GAP_PARTS_S24:
    case BSP_COMP_ID_GAP_PARTS_S25:
    case BSP_COMP_ID_GAP_PARTS_S26:
    case BSP_COMP_ID_GAP_PARTS_S27:
    case BSP_COMP_ID_GAP_PARTS_S28:
    case BSP_COMP_ID_GAP_PARTS_S29:
    case BSP_COMP_ID_GAP_PARTS_S30:
    case BSP_COMP_ID_GAP_PARTS_S31:
    case BSP_COMP_ID_GAP_PARTS_S32:
    case BSP_COMP_ID_GAP2_S_NTC:
    case BSP_COMP_ID_GAP2_S_PTC:
    case BSP_COMP_ID_GAP2_S_PHOTO:
    case BSP_COMP_ID_GAP2_S_HALL:
        return bsp_gap_sensor_read(driver_id, md, ch);
    default:
        return bsp_gpio_read(g_comp_pin);
    }
}

static void bsp_motor_drive_pin(const char *pin, int duty)
{
    const char *tim = 0, *ch = 0;
    if (duty < 0) duty = 0;
    if (duty > 100) duty = 100;
    if (bsp_pin_pwm_bind(pin, &tim, &ch)) {
        bsp_pwm_output(tim, ch, pin, 1000, duty);
    } else {
        /* PA4/PA5/PA12/PB3~PB5 etc. have no matching hardware PWM channel:
         * use on/off drive (or add an external PWM driver). */
        bsp_gpio_init(pin, BSP_GPIO_OUT_PP);
        bsp_gpio_write(pin, duty > 0 ? 1 : 0);
    }
}

void bsp_component_write_model(int driver_id, const char *model, const char *channel, const char *value)
{
    const char *ch = channel ? channel : "value";
    const char *val = value ? value : "1";
    const char *md = model ? model : g_comp_model;
    int iv = atoi(val);
    int addr;
    (void)ch;
    (void)md;
    bsp_component_select(g_comp_slot);
    addr = g_comp_addr;
    switch (driver_id) {
    case BSP_COMP_ID_RELAY:
    case BSP_COMP_ID_LED:
        if (strcmp(val, "on") == 0 || strcmp(val, "ON") == 0) iv = 1;
        if (strcmp(val, "off") == 0 || strcmp(val, "OFF") == 0) iv = 0;
        bsp_gpio_write(g_comp_pin, iv ? 1 : 0);
        break;
    case BSP_COMP_ID_STEPPER:
        bsp_pwm_output("TIM4", "CH1", g_comp_pin, 200, 50);
        bsp_delay_ms((unsigned)(iv > 0 ? iv : 1) * 2);
        bsp_pwm_output("TIM4", "CH1", g_comp_pin, 200, 0);
        break;
    case BSP_COMP_ID_OLED:
    case BSP_COMP_ID_LCD_CHAR:
    case BSP_COMP_ID_TFT: {
        size_t i;
        unsigned char row[32];
        for (i = 0; val[i] && i < 32; ++i) row[i] = (unsigned char)val[i];
        if (i > 0) bsp_i2c_write_bytes(g_comp_bus, addr ? addr : 0x3C, 0x40, row, (int)i);
        break;
    }
    case BSP_COMP_ID_EEPROM:
        bsp_i2c_write_reg(g_comp_bus, addr ? addr : 0x50, 0x00, iv & 0xFF);
        break;
    case BSP_COMP_ID_RTC:
        bsp_i2c_write_reg(g_comp_bus, addr ? addr : 0x68, 0x00, iv & 0xFF);
        break;
    case BSP_COMP_ID_IO_EXPAND:
        bsp_i2c_write_reg(g_comp_bus, addr ? addr : 0x20, 0x01, iv & 0xFF);
        break;
    case BSP_COMP_ID_SPI_FLASH:
    case BSP_COMP_ID_SDCARD:
    case BSP_COMP_ID_DAC_ADC:
        (void)bsp_spi_transfer(g_comp_bus, (uint8_t)(iv & 0xFF));
        break;
    case BSP_COMP_ID_SEVENSEG: {
        int common_cathode = strstr(md, "共阴") || strstr(md, "CC") || strstr(md, "3641AS") || strstr(md, "3461AS");
        if (strstr(ch, "hex")) {
            g_sevenseg_value = (unsigned)strtoul(val, NULL, 16) & 0xFFFFU;
            bsp_sevenseg_scan(g_sevenseg_value, g_sevenseg_bright, common_cathode);
        } else if (strstr(ch, "brightness")) {
            g_sevenseg_bright = bsp_clamp(iv, 0, 15);
            bsp_sevenseg_scan(g_sevenseg_value, g_sevenseg_bright, common_cathode);
        } else if (strstr(ch, "blank")) {
            g_sevenseg_bright = 0;
        } else {
            g_sevenseg_value = (unsigned)strtoul(val, NULL, 10) & 0xFFFFU;
            bsp_sevenseg_scan(g_sevenseg_value, g_sevenseg_bright, common_cathode);
        }
        break;
    }
    case BSP_COMP_ID_PWM_LED:
        if (strstr(ch, "on_off")) {
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 1000, (strcmp(val, "on") == 0 || iv) ? 100 : 0);
        } else {
            if (iv < 0) iv = 0;
            if (iv > 100) iv = 100;
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 1000, iv);
        }
        break;
    case BSP_COMP_ID_BUZZER:
        if (strstr(ch, "beep")) {
            bsp_gpio_write(g_comp_pin, 1);
            bsp_delay_ms((unsigned)(iv > 0 ? iv : 100));
            bsp_gpio_write(g_comp_pin, 0);
        } else {
            bsp_gpio_write(g_comp_pin, iv ? 1 : 0);
        }
        break;
    case BSP_COMP_ID_MOTOR: {
        int use_second = bsp_pin_valid_name(g_comp_cur->pin2);
        if (strcmp(val, "on") == 0 || strcmp(val, "ON") == 0 || strcmp(val, "true") == 0) iv = 100;
        if (strcmp(val, "off") == 0 || strcmp(val, "OFF") == 0 || strcmp(val, "false") == 0) iv = 0;
        if (strstr(ch, "brake")) {
            bsp_motor_drive_pin(g_comp_pin, 100);
            if (use_second) bsp_motor_drive_pin(g_comp_cur->pin2, 100);
        } else if (strstr(ch, "reverse") && use_second) {
            bsp_motor_drive_pin(g_comp_pin, 0);
            bsp_motor_drive_pin(g_comp_cur->pin2, iv);
        } else if (strstr(ch, "stop")) {
            bsp_motor_drive_pin(g_comp_pin, 0);
            if (use_second) bsp_motor_drive_pin(g_comp_cur->pin2, 0);
        } else {
            bsp_motor_drive_pin(g_comp_pin, iv);
            if (use_second) bsp_motor_drive_pin(g_comp_cur->pin2, 0);
        }
        break;
    }
    case BSP_COMP_ID_HEATER: {
        int lvl;
        if (strcmp(ch, "off") == 0 || strcmp(val, "off") == 0 || strcmp(val, "OFF") == 0) lvl = 0;
        else if (strcmp(ch, "low") == 0 || strstr(ch, "level1") || strcmp(val, "low") == 0 || strcmp(val, "LEVEL1") == 0) lvl = 1;
        else if (strcmp(ch, "high") == 0 || strstr(ch, "level2") || strcmp(val, "high") == 0 || strcmp(val, "HIGH") == 0) lvl = 2;
        else if (strcmp(val, "on") == 0 || strcmp(val, "ON") == 0) lvl = 2;
        else if (strstr(ch, "level") || strstr(ch, "value") || strstr(ch, "heat")) lvl = atoi(val);
        else if (!strcmp(ch, "on_off")) lvl = iv ? 2 : 0;
        else lvl = iv;
        if (lvl < 0) lvl = 0;
        if (lvl > 2) lvl = 2;
        bsp_gpio_write(g_comp_pin, lvl >= 1 ? 1 : 0);
        if (g_comp_cur->pin2[0]) bsp_gpio_write(g_comp_cur->pin2, lvl >= 2 ? 1 : 0);
        g_comp_cur->heater_level = lvl;
        break;
    }
    case BSP_COMP_ID_CURTAIN: {
        int action = g_comp_cur->curtain_state;
        if (strstr(ch, "mode")) {
            g_comp_cur->curtain_relay_mode = (strstr(val, "relay") || strstr(val, "RELAY") || strstr(val, "继电器") || strstr(val, "开关")) ? 1 : 0;
            break;
        }
        if (strstr(ch, "stop") || strcmp(val, "stop") == 0 || strcmp(val, "STOP") == 0 || strcmp(val, "0") == 0) action = 0;
        else if (strstr(ch, "close") || strcmp(val, "close") == 0 || strcmp(val, "CLOSE") == 0 || strcmp(val, "关") == 0 || strcmp(val, "2") == 0) action = 2;
        else if (strstr(ch, "open") || strcmp(val, "open") == 0 || strcmp(val, "OPEN") == 0 || strcmp(val, "开") == 0 || strcmp(val, "1") == 0) action = 1;
        else if (strstr(ch, "toggle")) action = (g_comp_cur->curtain_state == 1) ? 2 : 1;
        else action = iv;
        if (action < 0 || action > 2) action = 0;
        /* 重复写入同一方向时保持当前输出，避免每个循环重新关断导致电机抖动 */
        if (action != 0 && action == g_comp_cur->curtain_state) break;
        /* 先关断两路方向，防止 H 桥直通，再切换到目标方向 */
        bsp_gpio_write(g_comp_pin, 0);
        if (g_comp_cur->pin2[0]) bsp_gpio_write(g_comp_cur->pin2, 0);
        if (g_comp_cur->pin3[0]) bsp_gpio_write(g_comp_cur->pin3, 0);
        if (action == 1 || action == 2) {
            bsp_delay_ms(5);
            if (g_comp_cur->curtain_relay_mode) {
                /* 三路继电器模式：pin=开，pin2=关，pin3=停（平时全 0，停时 pin3=1） */
                if (action == 1) bsp_gpio_write(g_comp_pin, 1);
                else if (g_comp_cur->pin2[0]) bsp_gpio_write(g_comp_cur->pin2, 1);
            } else {
                /* H 桥模式：pin=IN1，pin2=IN2，pin3=EN/使能 */
                if (g_comp_cur->pin3[0]) bsp_gpio_write(g_comp_cur->pin3, 1);
                if (action == 1) bsp_gpio_write(g_comp_pin, 1);
                else if (g_comp_cur->pin2[0]) bsp_gpio_write(g_comp_cur->pin2, 1);
            }
        } else if (g_comp_cur->curtain_relay_mode && g_comp_cur->pin3[0]) {
            /* 继电器模式停止：单独拉高停止继电器 */
            bsp_gpio_write(g_comp_cur->pin3, 1);
        }
        g_comp_cur->curtain_state = action;
        break;
    }
    case BSP_COMP_ID_WIRELESS_UART: {
        char wcmd[96];
        snprintf(wcmd, sizeof(wcmd), "%s\r\n", val);
        bsp_uart_send_bytes(g_comp_bus, (const uint8_t *)wcmd, (int)strlen(wcmd));
        break;
    }
    case BSP_COMP_ID_SERVO:
        if (strstr(ch, "release")) {
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 50, 0);
        } else if (strstr(ch, "pulse_us")) {
            int us = iv;
            if (us < 500) us = 500;
            if (us > 2500) us = 2500;
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 50, (us * 100) / 20000);
        } else {
            if (iv < 0) iv = 0;
            if (iv > 180) iv = 180;
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 50, (iv * 100) / 180);
        }
        break;
    case BSP_COMP_ID_PH:
    default:
        if (strstr(ch, "threshold")) {
            g_comp_threshold = iv;
            g_ir_obstacle_threshold = iv;
            g_lm393_threshold = iv;
        } else if (strstr(ch, "calibrate")) {
            g_comp_cal_low = 0;
            g_comp_cal_high = 4095;
        } else if (strstr(ch, "cal_zero") || strcmp(ch, "zero") == 0) {
            g_comp_cal_low = iv;
        } else if (strstr(ch, "cal_span") || strstr(ch, "span")) {
            g_comp_cal_high = iv;
        } else if (strstr(ch, "cal_dry") || strstr(ch, "dry")) {
            g_comp_cal_high = iv;
        } else if (strstr(ch, "cal_wet") || strstr(ch, "wet")) {
            g_comp_cal_low = iv;
        } else if (strcmp(ch, "r0") == 0 || strstr(ch, "cal_r0")) {
            g_comp_cur->mq_r0 = iv > 0 ? iv : 10000;
        } else {
            bsp_gpio_write(g_comp_pin, iv ? 1 : 0);
        }
        break;
    }
}

void bsp_component_on_event_model(int driver_id, const char *model, int event, bsp_event_cb_t handler)
{
    const char *edge = (event == 4 || event == 5) ? BSP_EDGE_FALLING : BSP_EDGE_RISING;
    bsp_component_select(g_comp_slot);
    (void)driver_id;
    (void)model;
    bsp_exti_attach(g_comp_pin, edge, handler);
}

/* ------------------------------------------------------------------------- */
/* 元器件低功耗：睡眠 / 深度睡眠 / 唤醒                                      */
/* ------------------------------------------------------------------------- */
void bsp_component_power(int driver_id, int action, const char *pin, const char *bus, const char *address, unsigned duration_ms)
{
    bsp_component_power_model(driver_id, "generic", action, pin, bus, address, duration_ms);
}

void bsp_component_power_model(int driver_id, const char *model, int action, const char *pin, const char *bus, const char *address, unsigned duration_ms)
{
    const char *md = model ? model : g_comp_model;
    const char *p = (pin && pin[0]) ? pin : g_comp_pin;
    const char *b = (bus && bus[0]) ? bus : g_comp_bus;
    int addr;
    bsp_component_select(g_comp_slot);
    addr = (address && address[0]) ? bsp_comp_parse_addr(address) : g_comp_addr;
    if (action == 2) {
        /* 唤醒 */
        switch (driver_id) {
        case BSP_COMP_ID_OLED:
            bsp_i2c_write_reg(b, addr ? addr : 0x3C, 0x00, 0xAF);
            break;
        case BSP_COMP_ID_SPI_FLASH:
            (void)bsp_spi_transfer(b, 0xAB);
            break;
        case BSP_COMP_ID_IMU:
            bsp_i2c_write_reg(b, addr ? addr : 0x68, 0x6B, 0x00);
            break;
        case BSP_COMP_ID_LIGHT_I2C:
            bsp_i2c_write_reg(b, addr ? addr : 0x23, 0x01, 0x10);
            break;
        default:
            if (strstr(md, "PWM") || driver_id == BSP_COMP_ID_PWM_LED) bsp_pwm_output("TIM3", "CH1", p, 1000, 50);
            else if (driver_id == BSP_COMP_ID_MOTOR) bsp_pwm_output("TIM3", "CH1", p, 1000, 0);
            else bsp_gpio_write(p, 1);
            break;
        }
        if (duration_ms > 0) bsp_delay_ms(duration_ms);
        return;
    }
    /* 睡眠 / 深度睡眠 */
    switch (driver_id) {
    case BSP_COMP_ID_OLED:
        bsp_i2c_write_reg(b, addr ? addr : 0x3C, 0x00, 0xAE);
        break;
    case BSP_COMP_ID_SPI_FLASH:
        (void)bsp_spi_transfer(b, 0xB9);
        break;
    case BSP_COMP_ID_IMU:
        bsp_i2c_write_reg(b, addr ? addr : 0x68, 0x6B, 0x40);
        break;
    case BSP_COMP_ID_LIGHT_I2C:
        bsp_i2c_write_reg(b, addr ? addr : 0x23, 0x00, 0x01);
        break;
    case BSP_COMP_ID_SERVO:
        bsp_pwm_output("TIM3", "CH1", p, 50, 0);
        break;
    case BSP_COMP_ID_MOTOR:
    case BSP_COMP_ID_PWM_LED:
        bsp_pwm_output("TIM3", "CH1", p, 1000, 0);
        break;
    case BSP_COMP_ID_RELAY:
    case BSP_COMP_ID_LED:
    case BSP_COMP_ID_BUZZER:
    case BSP_COMP_ID_STEPPER:
        bsp_gpio_write(p, 0);
        break;
    default:
        if (driver_id == BSP_COMP_ID_DHT || driver_id == BSP_COMP_ID_DS18B20) {
            bsp_gpio_write(p, 1);
        } else if (strstr(b, "I2C") || strstr(b, "SPI") || strstr(b, "UART") || strstr(b, "USART")) {
            /* 通信型传感器/模块进入待机：总线空闲即可 */
        } else {
            bsp_gpio_init(p, BSP_GPIO_ANALOG);
        }
        break;
    }
    if (duration_ms > 0) bsp_delay_ms(duration_ms);
}

/* ------------------------------------------------------------------------- */
/* MCU 低功耗：SLEEP / STOP / STANDBY / WFI，GPIO/RTC/UART 唤醒              */
/* ------------------------------------------------------------------------- */
static void bsp_low_power_exti_handler(void)
{
    /* EXTI 唤醒回调：仅用于把 MCU 从 WFI/SLEEP/STOP 中唤醒 */
}

#if defined(BSP_FAMILY_F1)
static RTC_HandleTypeDef g_bsp_rtc;
static volatile int g_bsp_rtc_alarm_wake = 0;
static int g_bsp_rtc_ready = 0;

void HAL_RTC_AlarmAEventCallback(RTC_HandleTypeDef *hrtc)
{
    (void)hrtc;
    g_bsp_rtc_alarm_wake = 1;
}

void RTC_Alarm_IRQHandler(void)
{
    HAL_RTC_AlarmIRQHandler(&g_bsp_rtc);
}

static int bsp_low_power_rtc_init(void)
{
    RCC_OscInitTypeDef osc;
    RCC_PeriphCLKInitTypeDef pclk;
    if (g_bsp_rtc_ready) return 1;
    __HAL_RCC_PWR_CLK_ENABLE();
    __HAL_RCC_BKP_CLK_ENABLE();
    memset(&osc, 0, sizeof(osc));
    osc.OscillatorType = RCC_OSCILLATORTYPE_LSI;
    osc.LSIState = RCC_LSI_ON;
    if (HAL_RCC_OscConfig(&osc) != HAL_OK) return 0;
    memset(&pclk, 0, sizeof(pclk));
    pclk.PeriphClockSelection = RCC_PERIPHCLK_RTC;
    pclk.RTCClockSelection = RCC_RTCCLKSOURCE_LSI;
    if (HAL_RCCEx_PeriphCLKConfig(&pclk) != HAL_OK) return 0;
    __HAL_RCC_RTC_ENABLE();
    memset(&g_bsp_rtc, 0, sizeof(g_bsp_rtc));
    g_bsp_rtc.Instance = RTC;
    g_bsp_rtc.Init.AsynchPrediv = RTC_AUTO_1_SECOND;
    g_bsp_rtc.Init.OutPut = RTC_OUTPUTSOURCE_NONE;
    if (HAL_RTC_Init(&g_bsp_rtc) != HAL_OK) return 0;
    HAL_NVIC_SetPriority(RTC_Alarm_IRQn, 0, 0);
    HAL_NVIC_EnableIRQ(RTC_Alarm_IRQn);
    g_bsp_rtc_ready = 1;
    return 1;
}

static int bsp_low_power_rtc_arm(unsigned duration_ms)
{
    RTC_TimeTypeDef now;
    RTC_DateTypeDef date;
    RTC_AlarmTypeDef alarm;
    uint32_t add_sec, total;
    if (duration_ms == 0) return 0;
    if (!bsp_low_power_rtc_init()) return 0;
    g_bsp_rtc_alarm_wake = 0;
    memset(&now, 0, sizeof(now));
    if (HAL_RTC_GetTime(&g_bsp_rtc, &now, RTC_FORMAT_BIN) != HAL_OK) return 0;
    memset(&date, 0, sizeof(date));
    (void)HAL_RTC_GetDate(&g_bsp_rtc, &date, RTC_FORMAT_BIN);
    add_sec = (duration_ms + 999u) / 1000u;
    if (add_sec == 0) add_sec = 1;
    if (add_sec > 86399u) add_sec = 86399u;
    total = ((uint32_t)now.Hours * 3600u + (uint32_t)now.Minutes * 60u + (uint32_t)now.Seconds) + add_sec;
    total %= 86400u;
    memset(&alarm, 0, sizeof(alarm));
    alarm.Alarm = RTC_ALARM_A;
    alarm.AlarmTime.Hours = (uint8_t)(total / 3600u);
    alarm.AlarmTime.Minutes = (uint8_t)((total % 3600u) / 60u);
    alarm.AlarmTime.Seconds = (uint8_t)(total % 60u);
    if (HAL_RTC_SetAlarm_IT(&g_bsp_rtc, &alarm, RTC_FORMAT_BIN) != HAL_OK) return 0;
    return 1;
}
#else
static volatile int g_bsp_rtc_alarm_wake = 0;
static int bsp_low_power_rtc_arm(unsigned duration_ms)
{
    (void)duration_ms;
    return 0;
}
#endif

void bsp_mcu_low_power_enter(int mode, int wake_source, int edge, const char *wake_pin, unsigned duration_ms, int restore_clock)
{
    int rtc_armed = 0;
    int rtc_requested = (wake_source == 1);
    if (wake_source == 0 && wake_pin && wake_pin[0]) {
        const char *edges = (edge == 1) ? BSP_EDGE_FALLING : BSP_EDGE_RISING;
        bsp_gpio_init(wake_pin, (edge == 1) ? BSP_GPIO_IN_PULLUP : BSP_GPIO_IN_PULLDOWN);
        bsp_exti_attach(wake_pin, edges, bsp_low_power_exti_handler);
    }
    if (duration_ms > 0) {
        rtc_armed = bsp_low_power_rtc_arm(duration_ms);
    }
    if (mode == 2) {
        if (rtc_requested && !rtc_armed) return;
        HAL_PWR_EnterSTANDBYMode();
        return;
    }
    if (rtc_requested && !rtc_armed) {
        /* 没有可用的 RTC 唤醒源时不要盲目进入 WFI/STOP，否则会永久睡死。 */
        if (duration_ms > 0) bsp_delay_ms(duration_ms);
        return;
    }
    switch (mode) {
    case 0:
        if (rtc_requested) {
            while (!g_bsp_rtc_alarm_wake) {
                HAL_PWR_EnterSLEEPMode(PWR_MAINREGULATOR_ON, PWR_SLEEPENTRY_WFI);
            }
        } else {
            HAL_PWR_EnterSLEEPMode(PWR_MAINREGULATOR_ON, PWR_SLEEPENTRY_WFI);
        }
        break;
    case 1:
        if (rtc_requested) {
            while (!g_bsp_rtc_alarm_wake) {
                HAL_PWR_EnterSTOPMode(PWR_LOWPOWERREGULATOR_ON, PWR_STOPENTRY_WFI);
                if (restore_clock) SystemClock_Config();
            }
        } else {
            HAL_PWR_EnterSTOPMode(PWR_LOWPOWERREGULATOR_ON, PWR_STOPENTRY_WFI);
            if (restore_clock) SystemClock_Config();
        }
        break;
    default:
        if (rtc_requested) {
            while (!g_bsp_rtc_alarm_wake) __WFI();
        } else {
            __WFI();
        }
        if (restore_clock && mode != 0) SystemClock_Config();
        break;
    }
}

void bsp_mcu_wake(void)
{
    /* 在中断中调用即可退出 WFI/SLEEP；STOP 唤醒后主流程会恢复时钟 */
}

/* === BSP-T7-ACTIVE-CHIP-RUNTIME (ported from tilePlatformSource 2026-12-27) === */
/* TileMCU active-chip register-level command boundary for the 4,000-row
 * gap_parts.json domain=芯片 catalog. 2026-12-27.
 *
 * Contract:
 *  - Calls ONLY existing bsp_i2c_* / bsp_spi_* / bsp_gpio_* / bsp_pwm_output
 *    HAL primitives declared in bsp_hal.h; no new HAL dependency.
 *  - Strictly whitelisted model prefixes backed by official datasheets (see
 *    T7_notes.md / T7_patch.json evidence). Unmatched models return 0 and are
 *    handled by the caller's blocked policy — never guess a register map.
 *  - init(bus, addr, pin) prepares the bus; read/write perform one real
 *    register/command transaction and return an integer scaled value, or
 *    negative -1 for unsupported family/model.
 *
 * Families covered (all register-capable):
 *   reg_eeprom_i2c, reg_spi_flash, reg_io_expand, reg_rtc, reg_sevenseg,
 *   reg_adc_i2c_spi, reg_dac_i2c_spi, reg_can_spi, reg_uart_bridge,
 *   reg_energy_meter, reg_stepper_stepdir, reg_dc_motor_gpio, reg_shift_register
 */

static int bsp_t7_has(const char *s, const char *tok)
{
    return (s != NULL && tok != NULL && tok[0] != '\0' && strstr(s, tok) != NULL);
}

static int bsp_t7_family(const char *family)
{
    if (!family) return 0;
    if (strstr(family, "reg_eeprom_i2c")) return 1;
    if (strstr(family, "reg_spi_flash")) return 2;
    if (strstr(family, "reg_io_expand")) return 3;
    if (strstr(family, "reg_rtc")) return 4;
    if (strstr(family, "reg_sevenseg")) return 5;
    if (strstr(family, "reg_adc_i2c_spi")) return 6;
    if (strstr(family, "reg_dac_i2c_spi")) return 7;
    if (strstr(family, "reg_can_spi")) return 8;
    if (strstr(family, "reg_uart_bridge")) return 9;
    if (strstr(family, "reg_energy_meter")) return 10;
    if (strstr(family, "reg_stepper_stepdir")) return 11;
    if (strstr(family, "reg_dc_motor_gpio")) return 12;
    if (strstr(family, "reg_shift_register")) return 13;
    return 0;
}

/* ---- Family 1: I2C EEPROM (AT24C/M24C/24Cxx) ----
 * 0x9F JEDEC-like not used; random read: write word address, read data.
 */
static int bsp_t7_eeprom_read(const char *bus, int addr, int reg)
{
    int a = addr ? addr : 0x50;
    unsigned char ptr[2];
    if (reg < 0) reg = 0;
    if (reg > 0xFFFF) return -1;
    ptr[0] = (unsigned char)((reg >> 8) & 0xFF);
    ptr[1] = (unsigned char)(reg & 0xFF);
    bsp_i2c_write_bytes(bus, a, 0x00, ptr, 2);
    return bsp_i2c_read_reg(bus, a, reg & 0xFF);
}
static void bsp_t7_eeprom_write(const char *bus, int addr, int reg, int value)
{
    int a = addr ? addr : 0x50;
    int page = (reg >= 0 && reg <= 0xFFFF) ? reg : 0;
    unsigned char buf[3];
    buf[0] = (unsigned char)((page >> 8) & 0xFF);
    buf[1] = (unsigned char)(page & 0xFF);
    buf[2] = (unsigned char)(value & 0xFF);
    /* 24C02 uses 1-byte address; >=24C16 uses 2-byte address */
    if (bsp_t7_has(g_comp_model, "24C02") || bsp_t7_has(g_comp_model, "24C01") ||
        bsp_t7_has(g_comp_model, "M24C02") || bsp_t7_has(g_comp_model, "AT24C02")) {
        unsigned char one[2];
        one[0] = (unsigned char)(page & 0xFF);
        one[1] = buf[2];
        bsp_i2c_write_bytes(bus, a, 0x00, one, 2);
    } else {
        bsp_i2c_write_bytes(bus, a, 0x00, buf, 3);
    }
}

/* ---- Family 2: SPI NOR Flash (W25Q/GD25Q/MX25L) ----
 * 0x9F JEDEC ID, 0x05 read status, 0x06 WREN, 0x20 sector erase, 0x02 page program.
 */
static int bsp_t7_nor_read(const char *bus, const char *model, const char *ch)
{
    (void)model;
    unsigned char b0, b1, b2;
    if (strstr(ch, "status")) {
        bsp_spi_transfer(bus, 0x05);
        return (int)bsp_spi_transfer(bus, 0x00);
    }
    bsp_spi_transfer(bus, 0x9F);
    b0 = bsp_spi_transfer(bus, 0x00);
    b1 = bsp_spi_transfer(bus, 0x00);
    b2 = bsp_spi_transfer(bus, 0x00);
    if (strstr(ch, "manufacturer")) return (int)b0;
    if (strstr(ch, "memory_type")) return (int)b1;
    return ((int)b0 << 16) | ((int)b1 << 8) | (int)b2;
}
static void bsp_t7_nor_write(const char *bus, const char *model, const char *ch, int value)
{
    (void)model;
    bsp_spi_transfer(bus, 0x06); /* WREN */
    if (strstr(ch, "erase")) {
        bsp_spi_transfer(bus, 0x20); /* 4KB sector erase */
        bsp_spi_transfer(bus, (unsigned char)((value >> 16) & 0xFF));
        bsp_spi_transfer(bus, (unsigned char)((value >> 8) & 0xFF));
        bsp_spi_transfer(bus, (unsigned char)(value & 0xFF));
    } else if (strstr(ch, "byte")) {
        bsp_spi_transfer(bus, 0x02); /* page program */
        bsp_spi_transfer(bus, 0x00); bsp_spi_transfer(bus, 0x00);
        bsp_spi_transfer(bus, 0x00);
        bsp_spi_transfer(bus, (unsigned char)(value & 0xFF));
    }
}

/* ---- Family 3: I2C I/O expander (PCA9555/PCA9535/TCA9535/MCP23017) ----
 * PCA95xx: 0x00 input0, 0x01 input1, 0x02/0x03 output, 0x04/0x05 polarity,
 * 0x06/0x07 direction (1=input). MCP23017: 0x12/0x13 GPIO, 0x00/0x01 IODIR.
 */
static int bsp_t7_io_read(const char *bus, int addr, const char *model, const char *ch)
{
    int a = addr ? addr : 0x20;
    if (bsp_t7_has(model, "MCP23017") || bsp_t7_has(model, "MCP23S17")) {
        return bsp_i2c_read_reg(bus, a, strstr(ch, "b") ? 0x13 : 0x12);
    }
    return bsp_i2c_read_reg(bus, a, strstr(ch, "b") ? 0x01 : 0x00);
}
static void bsp_t7_io_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    int a = addr ? addr : 0x20;
    int mcp = bsp_t7_has(model, "MCP23017") || bsp_t7_has(model, "MCP23S17");
    if (strstr(ch, "direction")) {
        int reg = mcp ? (strstr(ch, "b") ? 0x01 : 0x00) : (strstr(ch, "b") ? 0x07 : 0x06);
        bsp_i2c_write_reg(bus, a, reg, value & 0xFF);
    } else if (strstr(ch, "polarity") && !mcp) {
        bsp_i2c_write_reg(bus, a, strstr(ch, "b") ? 0x05 : 0x04, value & 0xFF);
    } else {
        int reg = mcp ? (strstr(ch, "b") ? 0x13 : 0x12) : (strstr(ch, "b") ? 0x03 : 0x02);
        bsp_i2c_write_reg(bus, a, reg, value & 0xFF);
    }
}

/* ---- Family 4: RTC (DS1302 3-wire, DS3231/PCF8563 I2C BCD) ----
 * DS1302 is a custom 3-wire protocol, NOT standard SPI: command 0x81 read sec,
 * 0x80 write sec; the HAL has no 3-wire primitive so init logs and read returns -1
 * (blocked from fake SPI), while DS3231/PCF8563 read real BCD registers.
 */
static int bsp_t7_rtc_read(const char *bus, int addr, const char *model, const char *ch)
{
    int a = addr ? addr : 0x68;
    if (bsp_t7_has(model, "DS1302")) return -1; /* 3-wire, no HAL primitive */
    if (bsp_t7_has(model, "PCF8563") || bsp_t7_has(model, "BM8563") || bsp_t7_has(model, "PCF8523")) {
        a = addr ? addr : 0x51;
        if (strstr(ch, "year")) return bsp_i2c_read_reg(bus, a, 0x08) & 0xFF;
        if (strstr(ch, "month")) return bsp_i2c_read_reg(bus, a, 0x07) & 0x1F;
        if (strstr(ch, "day")) return bsp_i2c_read_reg(bus, a, 0x05) & 0x3F;
        if (strstr(ch, "hour")) return bsp_i2c_read_reg(bus, a, 0x04) & 0x3F;
        if (strstr(ch, "min")) return bsp_i2c_read_reg(bus, a, 0x03) & 0x7F;
        return bsp_i2c_read_reg(bus, a, 0x02) & 0x7F;
    }
    if (strstr(ch, "year")) return bsp_i2c_read_reg(bus, a, 0x06) & 0xFF;
    if (strstr(ch, "month")) return bsp_i2c_read_reg(bus, a, 0x05) & 0x1F;
    if (strstr(ch, "day")) return bsp_i2c_read_reg(bus, a, 0x04) & 0x3F;
    if (strstr(ch, "hour")) return bsp_i2c_read_reg(bus, a, 0x02) & 0x3F;
    if (strstr(ch, "min")) return bsp_i2c_read_reg(bus, a, 0x01) & 0x7F;
    return bsp_i2c_read_reg(bus, a, 0x00) & 0x7F;
}
static void bsp_t7_rtc_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    int a = addr ? addr : 0x68;
    int reg;
    if (bsp_t7_has(model, "DS1302")) return; /* never fake with I2C */
    if (bsp_t7_has(model, "PCF8563") || bsp_t7_has(model, "BM8563") || bsp_t7_has(model, "PCF8523")) {
        a = addr ? addr : 0x51;
        reg = strstr(ch, "year") ? 0x08 : strstr(ch, "month") ? 0x07 :
              strstr(ch, "day") ? 0x05 : strstr(ch, "hour") ? 0x04 :
              strstr(ch, "min") ? 0x03 : 0x02;
    } else {
        reg = strstr(ch, "year") ? 0x06 : strstr(ch, "month") ? 0x05 :
              strstr(ch, "day") ? 0x04 : strstr(ch, "hour") ? 0x02 :
              strstr(ch, "min") ? 0x01 : 0x00;
    }
    bsp_i2c_write_reg(bus, a, reg, value & 0x7F);
}

/* ---- Family 5: 7-segment / LED matrix drivers ----
 * MAX7219 SPI: 0x09 decode, 0x0A intensity, 0x0C shutdown, 0x01..0x08 digits.
 * TM1637 two-wire (CLK/DIO) and HT16K33 I2C need dedicated timing; only
 * MAX7219-compatible SPI register writes are emitted here, others are blocked.
 */
static void bsp_t7_sevenseg_write(const char *bus, const char *model, const char *ch, int value)
{
    if (!bsp_t7_has(model, "MAX7219") && !bsp_t7_has(model, "MAX7221")) return;
    if (strstr(ch, "brightness")) {
        bsp_spi_transfer(bus, 0x0A);
        bsp_spi_transfer(bus, (unsigned char)(value & 0x0F));
    } else if (strstr(ch, "clear")) {
        int d;
        for (d = 1; d <= 8; ++d) {
            bsp_spi_transfer(bus, (unsigned char)d);
            bsp_spi_transfer(bus, 0x00);
        }
    } else {
        int d;
        bsp_spi_transfer(bus, 0x09); bsp_spi_transfer(bus, 0xFF);
        bsp_spi_transfer(bus, 0x0C); bsp_spi_transfer(bus, 0x01);
        for (d = 1; d <= 8; ++d) {
            unsigned int div = 1u;
            int k;
            for (k = 1; k < d; ++k) div *= 10u;
            bsp_spi_transfer(bus, (unsigned char)d);
            bsp_spi_transfer(bus, (unsigned char)((value / (int)div) % 10));
        }
    }
}

/* ---- Family 6: I2C/SPI ADC ----
 * ADS1115 (I2C 0x48): 0x01 config (0xC383 single-shot MUX0 ±4.096V 128SPS),
 *   0x00 conversion result (16-bit BE), channel 0..3 via MUX bits 14:12.
 * MCP3421 (I2C 0x68): 0x08/0x18/0x38 conversion config + 3-byte EB data.
 * CS1237 / ADS1231 / HX711: 2/3-wire custom timing, handled by existing
 *   bsp_force_* helpers in bsp_platform.c, not by generic I2C/SPI here.
 */
static int bsp_t7_adc_read(const char *bus, int addr, const char *model, const char *ch)
{
    int a = addr ? addr : 0x48;
    if (bsp_t7_has(model, "ADS1115")) {
        int mux = strstr(ch, "ch1") ? 1 : strstr(ch, "ch2") ? 2 : strstr(ch, "ch3") ? 3 : 0;
        unsigned char cfg[2];
        unsigned char hi, lo;
        cfg[0] = (unsigned char)(0xC0 | (mux << 4));
        cfg[1] = 0x83;
        bsp_i2c_write_bytes(bus, a, 0x01, cfg, 2);
        hi = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x00) & 0xFF);
        lo = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x01) & 0xFF);
        return (int)((short)(((unsigned int)hi << 8) | lo));
    }
    if (bsp_t7_has(model, "MCP3421")) {
        unsigned char b0, b1, b2;
        bsp_i2c_write_reg(bus, a, 0x00, 0x18); /* 12-bit one-shot */
        b0 = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x00) & 0xFF);
        b1 = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x01) & 0xFF);
        b2 = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x02) & 0xFF);
        return (int)((short)(((unsigned int)b0 << 8) | b1)) | ((b2 & 0x03) << 16);
    }
    /* ADS1110 16-bit I2C conversion register at 0x00/0x01 */
    if (bsp_t7_has(model, "ADS1110")) {
        unsigned char hi = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x00) & 0xFF);
        unsigned char lo = (unsigned char)(bsp_i2c_read_reg(bus, a, 0x01) & 0xFF);
        return (int)((short)(((unsigned int)hi << 8) | lo));
    }
    return -1; /* CS1237/ADS1231/HX711 require dedicated 2/3-wire timing */
}
static void bsp_t7_adc_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    int a = addr ? addr : 0x48;
    if (bsp_t7_has(model, "ADS1115")) {
        unsigned char cfg[2];
        cfg[0] = (unsigned char)(0xC0 | ((value & 0x07) << 4));
        cfg[1] = 0x83;
        bsp_i2c_write_bytes(bus, a, 0x01, cfg, 2);
    } else {
        bsp_i2c_write_reg(bus, a, strstr(ch, "config") ? 0x01 : 0x00, value & 0xFF);
    }
}

/* ---- Family 7: I2C/SPI DAC ----
 * MCP4725 (I2C 0x60): 0x40 write DAC (12-bit in 0x0FFF), 0x60 write DAC+EEPROM.
 * DAC7311 (SPI): 16-bit frame [0001 | DB11..DB0 | 00] (write DAC register).
 */
static void bsp_t7_dac_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    if (bsp_t7_has(model, "MCP4725")) {
        int a = addr ? addr : 0x60;
        unsigned char d[2];
        int v = value & 0x0FFF;
        d[0] = (unsigned char)((v >> 4) & 0xFF);
        d[1] = (unsigned char)((v & 0x0F) << 4);
        bsp_i2c_write_bytes(bus, a, strstr(ch, "eeprom") ? 0x60 : 0x40, d, 2);
    } else if (bsp_t7_has(model, "DAC7311") || bsp_t7_has(model, "DAC7512")) {
        unsigned int frame = (0x1u << 12) | ((unsigned int)value & 0x0FFFu);
        bsp_spi_transfer(bus, (unsigned char)((frame >> 8) & 0xFF));
        bsp_spi_transfer(bus, (unsigned char)(frame & 0xFF));
    }
}

/* ---- Family 8: SPI CAN controller (MCP2515 / MCP2518FD) ----
 * MCP2515 SPI commands: 0x03 read, 0x02 write, 0x05 bit modify, 0x0A reset.
 * 0x0F CANSTAT (0x80..0xE0), 0x0E CANCTRL, 0x2A..0x2D CNF1/2/3/CTRL.
 */
static int bsp_t7_can_read(const char *bus, const char *model, const char *ch)
{
    if (!bsp_t7_has(model, "MCP2515")) return -1;
    if (strstr(ch, "id")) return bsp_spi_transfer(bus, 0x03), bsp_spi_transfer(bus, 0x00);
    bsp_spi_transfer(bus, 0x03);
    bsp_spi_transfer(bus, strstr(ch, "ctrl") ? 0x0E : 0x0F);
    return (int)bsp_spi_transfer(bus, 0x00);
}
static void bsp_t7_can_write(const char *bus, const char *model, const char *ch, int value)
{
    if (!bsp_t7_has(model, "MCP2515")) return;
    if (strstr(ch, "reset")) { bsp_spi_transfer(bus, 0x0A); return; }
    bsp_spi_transfer(bus, 0x02);
    bsp_spi_transfer(bus, strstr(ch, "ctrl") ? 0x0E : 0x2A);
    bsp_spi_transfer(bus, (unsigned char)(value & 0xFF));
}

/* ---- Family 9: SPI/I2C UART bridge (SC16IS750/752) ----
 * I2C 0x4D (SC16IS750 A0=0): 0x00 RHR/THR, 0x02 IIR/FCR, 0x03 LCR,
 * 0x00/0x01 DLL/DLM when LCR bit7=1.
 */
static int bsp_t7_uart_bridge_read(const char *bus, int addr, const char *model, const char *ch)
{
    int a = addr ? addr : 0x4D;
    if (!bsp_t7_has(model, "SC16IS7")) return -1;
    return bsp_i2c_read_reg(bus, a, strstr(ch, "lcr") ? 0x03 : 0x00);
}
static void bsp_t7_uart_bridge_write(const char *bus, int addr, const char *model, const char *ch, int value)
{
    int a = addr ? addr : 0x4D;
    if (!bsp_t7_has(model, "SC16IS7")) return;
    if (strstr(ch, "lcr")) bsp_i2c_write_reg(bus, a, 0x03, value & 0xFF);
    else bsp_i2c_write_reg(bus, a, 0x00, value & 0xFF);
}

/* ---- Family 10: Energy metering (existing bsp_gap_energy dispatcher) ---- */
static int bsp_t7_energy_read(const char *bus, const char *model, const char *ch)
{
    /* Delegate to the already-verified bsp_gap_energy register dispatcher;
     * returns 0 for unknown models so unsupported parts stay blocked. */
    (void)bus;
    return bsp_gap_energy(model, ch);
}

/* ---- Families 11/12: STEP/DIR & DC motor (existing PWM/GPIO boundary) ---- */
static void bsp_t7_motor_write(const char *pin, const char *ch, int value)
{
    if (strstr(ch, "step")) {
        bsp_pwm_output("TIM4", "CH1", pin, 200, 50);
        bsp_delay_ms((unsigned)(value > 0 ? value : 1));
        bsp_pwm_output("TIM4", "CH1", pin, 200, 0);
    } else {
        bsp_gpio_write(pin, value ? 1 : 0);
    }
}

/* ---- Family 13: 74HC595 / 74HC165 shift register (bit-banged timing) ---- */
static int bsp_t7_shift_read(const char *pin, int value)
{
    int i, out = 0;
    bsp_gpio_write(pin, 1); /* SH/LD high = parallel load */
    for (i = 0; i < 8; ++i) {
        out = (out << 1) | (bsp_gpio_read(pin) ? 1 : 0);
        bsp_gpio_write(pin, 0); /* CP low */
        bsp_gpio_write(pin, 1); /* CP high */
    }
    (void)value;
    return out;
}
static void bsp_t7_shift_write(const char *pin, int value)
{
    int i;
    for (i = 7; i >= 0; --i) {
        bsp_gpio_write(pin, (value >> i) & 1); /* DS */
        bsp_gpio_write(pin, 1);                /* SHCP rising */
        bsp_gpio_write(pin, 0);
    }
    bsp_gpio_write(pin, 1);                    /* STCP latch */
    bsp_gpio_write(pin, 0);
}

int bsp_t7_active_chip_init(const char *family, const char *model, const char *bus, int addr, const char *pin)
{
    int fam = bsp_t7_family(family);
    (void)model; (void)addr; (void)pin;
    switch (fam) {
    case 1:  /* I2C EEPROM */
    case 3:  /* I2C I/O expander */
    case 4:  /* I2C RTC (DS1302 returns -1 on read/write, never SPI-faked) */
    case 6:  /* I2C/SPI ADC */
    case 7:  /* I2C/SPI DAC */
    case 9:  /* I2C UART bridge */
        bsp_i2c_init(bus, 100000, "", ""); return 0;
    case 2:  /* SPI NOR */
    case 5:  /* SPI 7-seg */
    case 8:  /* SPI CAN */
        bsp_spi_init(bus, "PA5", "PA7", "PA6", pin); return 0;
    case 10: /* energy meter */
        return 0; /* delegate to existing bsp_gap_energy after its own init */
    case 11: /* stepper */
    case 12: /* DC motor */
        bsp_gpio_init(pin, BSP_GPIO_OUT_PP); bsp_gpio_write(pin, 0); return 0;
    case 13: /* shift register */
        bsp_gpio_init(pin, BSP_GPIO_OUT_PP); return 0;
    default:
        return -1;
    }
}

int bsp_t7_active_chip_read(const char *family, const char *model, const char *bus,
                             int addr, const char *pin, int reg, const char *ch)
{
    int fam = bsp_t7_family(family);
    const char *md = model ? model : "";
    const char *channel = ch ? ch : "value";
    switch (fam) {
    case 1:  return bsp_t7_eeprom_read(bus, addr, reg);
    case 2:  return bsp_t7_nor_read(bus, md, channel);
    case 3:  return bsp_t7_io_read(bus, addr, md, channel);
    case 4:  return bsp_t7_rtc_read(bus, addr, md, channel);
    case 6:  return bsp_t7_adc_read(bus, addr, md, channel);
    case 8:  return bsp_t7_can_read(bus, md, channel);
    case 9:  return bsp_t7_uart_bridge_read(bus, addr, md, channel);
    case 10: return bsp_t7_energy_read(bus, md, channel);
    case 13: return bsp_t7_shift_read(pin, reg);
    default: return -1; /* write-only / unsupported read */
    }
}

int bsp_t7_active_chip_write(const char *family, const char *model, const char *bus,
                              int addr, const char *pin, int value, const char *ch)
{
    int fam = bsp_t7_family(family);
    const char *md = model ? model : "";
    const char *channel = ch ? ch : "value";
    switch (fam) {
    case 1:  bsp_t7_eeprom_write(bus, addr, value, value); return 0;
    case 2:  bsp_t7_nor_write(bus, md, channel, value); return 0;
    case 3:  bsp_t7_io_write(bus, addr, md, channel, value); return 0;
    case 4:  bsp_t7_rtc_write(bus, addr, md, channel, value); return 0;
    case 5:  bsp_t7_sevenseg_write(bus, md, channel, value); return 0;
    case 6:  bsp_t7_adc_write(bus, addr, md, channel, value); return 0;
    case 7:  bsp_t7_dac_write(bus, addr, md, channel, value); return 0;
    case 8:  bsp_t7_can_write(bus, md, channel, value); return 0;
    case 9:  bsp_t7_uart_bridge_write(bus, addr, md, channel, value); return 0;
    case 11:
    case 12: bsp_t7_motor_write(pin, channel, value); return 0;
    case 13: bsp_t7_shift_write(pin, value); return 0;
    default: return -1;
    }
}
