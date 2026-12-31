/*
 * bsp_stm32.c - TileMCU real STM32 HAL board support package.
 * Generated for STMicroelectronics STM32F1/F4 HAL (external SDK pack).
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

#if defined(__GNUC__)
#define BSP_WEAK __attribute__((weak))
#elif defined(__CC_ARM) || defined(__ARMCC_VERSION)
#define BSP_WEAK __weak
#else
#define BSP_WEAK
#endif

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
#define BSP_UART_MAX 3
#define BSP_UART_RX_RING 512
#define BSP_UART_MAX_URC 6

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
    char urc_line[128];
    int urc_len;
} bsp_uart_ctx_t;

static bsp_uart_ctx_t g_uart[BSP_UART_MAX];
static int g_uart_count;

static int bsp_uart_is_name(const char *instance, const char *name)
{
    return instance && strcmp(instance, name) == 0;
}

static bsp_uart_ctx_t *bsp_uart_ctx(const char *instance, int create)
{
    int i;
    const char *name = (instance && instance[0]) ? instance : "USART1";
    for (i = 0; i < g_uart_count; ++i) {
        if (strcmp(g_uart[i].name, name) == 0) return &g_uart[i];
    }
    if (!create || g_uart_count >= BSP_UART_MAX) return NULL;
    memset(&g_uart[g_uart_count], 0, sizeof(g_uart[g_uart_count]));
    g_uart[g_uart_count].name = (bsp_uart_is_name(name, "USART1")) ? "USART1" :
                                (bsp_uart_is_name(name, "USART2")) ? "USART2" :
                                (bsp_uart_is_name(name, "USART3")) ? "USART3" : "USART1";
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
    } else {
        __HAL_RCC_USART1_CLK_ENABLE();
    }
}

static void bsp_uart_arm_rx(bsp_uart_ctx_t *ctx);

static void bsp_uart_init_internal(bsp_uart_ctx_t *ctx, int baud, const char *tx, const char *rx)
{
    GPIO_InitTypeDef gi;
    bsp_pin_ref_t tp, rp;
    if (ctx->inited) return;
    bsp_uart_clock(ctx->name);
    if (bsp_parse_pin(tx, &tp)) {
        bsp_gpio_clock_enable(tp.index);
        memset(&gi, 0, sizeof(gi));
        gi.Pin = tp.pin;
        gi.Mode = GPIO_MODE_AF_PP;
        gi.Speed = GPIO_SPEED_FREQ_HIGH;
#if defined(BSP_FAMILY_F4)
        gi.Alternate = GPIO_AF7_USART1;
#endif
        HAL_GPIO_Init(tp.port, &gi);
    }
    if (bsp_parse_pin(rx, &rp)) {
        bsp_gpio_clock_enable(rp.index);
        memset(&gi, 0, sizeof(gi));
        gi.Pin = rp.pin;
        gi.Mode = GPIO_MODE_INPUT;
        gi.Pull = GPIO_PULLUP;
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
    if (!ctx) return;
    if (!ctx->inited) bsp_uart_init_internal(ctx, 115200, "PA9", "PA10");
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
    bsp_sb_add(cmd, sizeof(cmd), &pos, "AT+MQTTPUB=\"");
    bsp_sb_add(cmd, sizeof(cmd), &pos, topic);
    bsp_sb_add(cmd, sizeof(cmd), &pos, "\",\"");
    bsp_sb_add(cmd, sizeof(cmd), &pos, payload ? payload : "");
    bsp_sb_add(cmd, sizeof(cmd), &pos, "\",");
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
} bsp_i2c_ctx_t;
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

void bsp_i2c_init(const char *instance, int speed, const char *scl, const char *sda)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    if (ctx->inited) return;
    bsp_i2c_clock(idx);
    bsp_gpio_config_af((scl && scl[0]) ? scl : "PB6", GPIO_MODE_AF_OD, GPIO_AF4_I2C1);
    bsp_gpio_config_af((sda && sda[0]) ? sda : "PB7", GPIO_MODE_AF_OD, GPIO_AF4_I2C1);
    ctx->handle.Instance = bsp_i2c_instance(idx);
    ctx->handle.Init.ClockSpeed = (uint32_t)(speed > 0 ? speed : 100000);
    ctx->handle.Init.DutyCycle = I2C_DUTYCYCLE_2;
    ctx->handle.Init.OwnAddress1 = 0;
    ctx->handle.Init.AddressingMode = I2C_ADDRESSINGMODE_7BIT;
    ctx->handle.Init.DualAddressMode = I2C_DUALADDRESS_DISABLE;
    ctx->handle.Init.GeneralCallMode = I2C_GENERALCALL_DISABLE;
    ctx->handle.Init.NoStretchMode = I2C_NOSTRETCH_DISABLE;
    HAL_I2C_Init(&ctx->handle);
    ctx->inited = 1;
}

static uint16_t bsp_i2c_addr(int addr)
{
    if (addr <= 0x7F) return (uint16_t)(addr << 1);
    return (uint16_t)(addr & 0xFE);
}

void bsp_i2c_write_reg(const char *instance, int addr, int reg, int value)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    uint8_t data = (uint8_t)(value & 0xFF);
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "PB6", "PB7");
    HAL_I2C_Mem_Write(&ctx->handle, bsp_i2c_addr(addr), (uint16_t)(reg & 0xFF),
                      I2C_MEMADD_SIZE_8BIT, &data, 1, 100);
}

int bsp_i2c_read_reg(const char *instance, int addr, int reg)
{
    int idx = bsp_i2c_index(instance);
    bsp_i2c_ctx_t *ctx = &g_i2c[idx];
    uint8_t data = 0;
    if (!ctx->inited) bsp_i2c_init(instance, 100000, "PB6", "PB7");
    if (HAL_I2C_Mem_Read(&ctx->handle, bsp_i2c_addr(addr), (uint16_t)(reg & 0xFF),
                         I2C_MEMADD_SIZE_8BIT, &data, 1, 100) != HAL_OK) {
        return 0;
    }
    return (int)data;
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
    bsp_gpio_config_af((miso && miso[0]) ? miso : "PA6", GPIO_MODE_AF_PP, GPIO_AF5_SPI1);
    if (cs && cs[0]) {
        strncpy(ctx->cs, cs, sizeof(ctx->cs) - 1);
        ctx->cs[sizeof(ctx->cs) - 1] = '\0';
        ctx->has_cs = 1;
        bsp_gpio_init(ctx->cs, BSP_GPIO_OUT_PP);
        bsp_gpio_write(ctx->cs, 0);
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

void bsp_pwm_output(const char *timer, const char *channel, const char *pin, int hz, int duty)
{
    static TIM_HandleTypeDef htim[4];
    static int inited[4] = {0, 0, 0, 0};
    int idx = 0;
    uint32_t pulse;
    uint32_t period;
    uint8_t af = 0;
#if defined(BSP_FAMILY_F4)
    af = GPIO_AF2_TIM3;
#endif
    if (timer && strcmp(timer, "TIM1") == 0) idx = 0;
    else if (timer && strcmp(timer, "TIM2") == 0) idx = 1;
    else if (timer && strcmp(timer, "TIM3") == 0) idx = 2;
    else idx = 3;
    if (hz <= 0) hz = 1000;
    if (duty < 0) duty = 0;
    if (duty > 100) duty = 100;
#if defined(BSP_FAMILY_F4)
    if (timer && strcmp(timer, "TIM1") == 0) af = GPIO_AF1_TIM1;
    else if (timer && strcmp(timer, "TIM2") == 0) af = GPIO_AF1_TIM2;
#endif
    bsp_gpio_config_af(pin, GPIO_MODE_AF_PP, af);
    bsp_tim_clock(timer);
    if (!inited[idx]) {
        memset(&htim[idx], 0, sizeof(htim[idx]));
        htim[idx].Instance = bsp_tim_instance(timer);
        htim[idx].Init.Prescaler = 71;
        htim[idx].Init.CounterMode = TIM_COUNTERMODE_UP;
        htim[idx].Init.ClockDivision = TIM_CLOCKDIVISION_DIV1;
#if defined(BSP_FAMILY_F4)
        htim[idx].Init.RepetitionCounter = 0;
        htim[idx].Init.AutoReloadPreload = TIM_AUTORELOAD_PRELOAD_ENABLE;
#else
        htim[idx].Init.RepetitionCounter = 0;
        htim[idx].Init.AutoReloadPreload = TIM_AUTORELOAD_PRELOAD_ENABLE;
#endif
        inited[idx] = 1;
    }
    period = (uint32_t)(72000000u / (72u * (uint32_t)hz));
    if (period == 0) period = 1;
    if (period > 65535u) period = 65535u;
    htim[idx].Init.Period = period - 1u;
    if (HAL_TIM_PWM_Init(&htim[idx]) != HAL_OK) return;
    {
        TIM_OC_InitTypeDef oc;
        uint32_t oc_chan = TIM_CHANNEL_1;
        memset(&oc, 0, sizeof(oc));
        if (channel && strcmp(channel, "CH2") == 0) oc_chan = TIM_CHANNEL_2;
        else if (channel && strcmp(channel, "CH3") == 0) oc_chan = TIM_CHANNEL_3;
        else if (channel && strcmp(channel, "CH4") == 0) oc_chan = TIM_CHANNEL_4;
        oc.OCMode = TIM_OCMODE_PWM1;
        oc.Pulse = (uint32_t)(((period) * (uint32_t)duty) / 100u);
        oc.OCPolarity = TIM_OCPOLARITY_HIGH;
        oc.OCFastMode = TIM_OCFAST_DISABLE;
        HAL_TIM_PWM_ConfigChannel(&htim[idx], &oc, oc_chan);
        HAL_TIM_PWM_Start(&htim[idx], oc_chan);
    }
    (void)pulse;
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
static const char *g_comp_pin = "PA0";
static const char *g_comp_bus = "GPIO";
static const char *g_comp_model = "";
static int g_comp_addr = 0;
static int g_comp_threshold = 2048;
static int g_comp_cal_low = 0;
static int g_comp_cal_high = 4095;
static unsigned g_ir_slot_count = 0;
static unsigned g_water_flow_pulses = 0;
static unsigned g_water_flow_last_ms = 0;
static int g_vibration_count = 0;
static int g_ir_obstacle_threshold = 1800;
static int g_lm393_threshold = 2048;
static unsigned g_sevenseg_value = 0;
static int g_sevenseg_bright = 7;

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

void bsp_component_init_model(int driver_id, const char *model, const char *pin, const char *bus, const char *address)
{
    g_comp_model = model ? model : "";
    if (pin && pin[0]) g_comp_pin = pin;
    if (bus && bus[0]) g_comp_bus = bus;
    g_comp_addr = bsp_comp_parse_addr(address);
    switch (driver_id) {
    case BSP_COMP_ID_DHT:
    case BSP_COMP_ID_DS18B20:
        bsp_gpio_init(g_comp_pin, BSP_GPIO_OUT_OD); bsp_gpio_write(g_comp_pin, 1); break;
    case BSP_COMP_ID_TH_I2C:
    case BSP_COMP_ID_ENV_PRESSURE:
    case BSP_COMP_ID_CO2_I2C:
    case BSP_COMP_ID_LIGHT_I2C:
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
        bsp_i2c_init(g_comp_bus, 100000, "PB6", "PB7"); break;
    case BSP_COMP_ID_THERMOCOUPLE:
    case BSP_COMP_ID_SPI_FLASH:
    case BSP_COMP_ID_SDCARD:
    case BSP_COMP_ID_DAC_ADC:
        bsp_spi_init(g_comp_bus, "PA5", "PA7", "PA6", g_comp_pin); break;
    case BSP_COMP_ID_CO2_UART:
    case BSP_COMP_ID_DUST_UART:
        bsp_uart_init(g_comp_bus, 9600, "PA9", "PA10"); break;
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
        if (strstr(g_comp_bus, "UART") || strstr(g_comp_bus, "USART")) {
            bsp_uart_init(g_comp_bus, 9600, "PA9", "PA10");
        } else if (strstr(g_comp_bus, "SPI")) {
            bsp_spi_init(g_comp_bus, "PA5", "PA7", "PA6", g_comp_pin);
        } else {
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
        bsp_gpio_init(g_comp_pin, BSP_GPIO_OUT_PP); bsp_gpio_write(g_comp_pin, 0); break;
    default:
        bsp_gpio_init(g_comp_pin, BSP_GPIO_IN_PULLUP); break;
    }
}

int bsp_component_read_model(int driver_id, const char *model, const char *channel)
{
    const char *ch = channel ? channel : "value";
    const char *md = model ? model : g_comp_model;
    int raw = 0, i = 0;
    int addr = g_comp_addr;
    switch (driver_id) {
    case BSP_COMP_ID_DHT:
        bsp_gpio_write(g_comp_pin, 0); bsp_delay_ms(20);
        bsp_gpio_write(g_comp_pin, 1); bsp_delay_ms(1);
        for (i = 0; i < 40; ++i) {
            int wait = 0;
            while (bsp_gpio_read(g_comp_pin) && wait++ < 200) { }
            raw = (raw << 1) | (bsp_gpio_read(g_comp_pin) ? 1 : 0);
        }
        if (strstr(ch, "humidity")) return (raw >> 24) & 0xFF;
        return ((raw >> 8) & 0xFF) + (((raw >> 16) & 0xFF) * 10) / 26;
    case BSP_COMP_ID_DS18B20:
        bsp_gpio_write(g_comp_pin, 0); bsp_delay_ms(1);
        bsp_gpio_write(g_comp_pin, 1); bsp_delay_ms(1);
        raw = bsp_gpio_read(g_comp_pin);
        for (i = 0; i < 8; ++i) { bsp_gpio_write(g_comp_pin, 0); bsp_gpio_write(g_comp_pin, 1); }
        return (raw & 0xFF) * 100 / 16;
    case BSP_COMP_ID_TH_I2C: {
        int reg = strstr(md, "SHT") ? 0xF3 : (strstr(md, "AHT") ? 0xAC : (strstr(md, "Si70") ? 0xE0 : 0x00));
        if (addr == 0) addr = strstr(md, "SHT") ? 0x44 : (strstr(md, "AHT") ? 0x38 : 0x40);
        raw = bsp_i2c_read_reg(g_comp_bus, addr, reg);
        if (strstr(ch, "humidity")) return (raw & 0xFF) * 100 / 255;
        return ((raw & 0xFF) * 80 / 255) - 20;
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
        if (strstr(ch, "wind") || strstr(ch, "rain") || strstr(ch, "radiation") || strstr(ch, "par") || strstr(ch, "uv")) return bsp_adc_read(g_comp_bus, 0);
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x76, 0xFA);
        return strstr(ch, "pressure") ? (100000 + (raw & 0xFF) * 100) : (((raw & 0xFF) * 80 / 255) - 20) * 100;
    case BSP_COMP_ID_CO2_I2C:
        raw = bsp_i2c_read_reg(g_comp_bus, addr ? addr : 0x61, 0x08);
        return (raw & 0xFF) * 1600 / 255;
    case BSP_COMP_ID_CO2_UART: {
        uint8_t req[9] = {0xFF, 0x01, 0x86, 0x00, 0x00, 0x00, 0x00, 0x00, 0x79};
        uint8_t resp[9] = {0};
        bsp_uart_send_bytes(g_comp_bus, req, 9);
        bsp_uart_recv(g_comp_bus, resp, 9);
        if (resp[0] == 0xFF && resp[1] == 0x86) return ((int)resp[2] << 8) | resp[3];
        return 0;
    }
    case BSP_COMP_ID_MQ_GAS:
    case BSP_COMP_ID_LIGHT_ADC:
    case BSP_COMP_ID_SOIL:
    case BSP_COMP_ID_ENV_ADC:
    case BSP_COMP_ID_POWER_ADC:
    case BSP_COMP_ID_DUST_ADC: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (driver_id == BSP_COMP_ID_MQ_GAS) return (adc > 4095 ? 4095 : adc) * 5000 / 4095;
        if (driver_id == BSP_COMP_ID_SOIL && strstr(ch, "humidity")) return 100 - (adc > 4095 ? 4095 : adc) * 100 / 4095;
        return adc;
    }
    case BSP_COMP_ID_PIR:
    case BSP_COMP_ID_TOUCH:
    case BSP_COMP_ID_HALL:
    case BSP_COMP_ID_INPUT_HID:
    case BSP_COMP_ID_IR:
        return bsp_gpio_read(g_comp_pin);
    case BSP_COMP_ID_ULTRASONIC:
        bsp_gpio_write(g_comp_pin, 0); bsp_delay_ms(1);
        bsp_gpio_write(g_comp_pin, 1); bsp_delay_ms(1);
        bsp_gpio_write(g_comp_pin, 0);
        for (i = 0; i < 30000; ++i) { if (bsp_gpio_read(g_comp_pin)) raw++; }
        return raw / 58 + 1;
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
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "state")) return bsp_gpio_read(g_comp_pin) ? 0 : 1;
        if (strstr(ch, "alarm")) return (adc < g_comp_threshold) ? 1 : 0;
        if (strstr(ch, "lux")) return adc * 100 / 4095;
        if (strstr(ch, "light")) return 100 - bsp_clamp(adc * 100 / 4095, 0, 100);
        return adc;
    }
    case BSP_COMP_ID_NTC: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        return bsp_ntc_temp_x100(adc);
    }
    case BSP_COMP_ID_IR_OBSTACLE: {
        int adc = bsp_adc_read(g_comp_bus, 0);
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
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "state")) return (adc > g_comp_threshold) ? 1 : 0;
        return 700 + (4095 - adc) * 700 / 4095;
    }
    case BSP_COMP_ID_TDS: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "ec")) return adc * 2000 / 4095;
        if (strstr(ch, "temperature")) return 2500;
        return adc * 1000 / 4095;
    }
    case BSP_COMP_ID_TURBIDITY: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "ntu")) return bsp_clamp(3000 - adc * 3000 / 4095, 0, 3000);
        return bsp_clamp(adc * 100 / 4095, 0, 100);
    }
    case BSP_COMP_ID_LIQUID_LEVEL: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "raw")) return adc;
        if (strstr(ch, "state")) return bsp_gpio_read(g_comp_pin);
        if (strstr(ch, "leak")) return bsp_gpio_read(g_comp_pin) ? 0 : 1;
        if (strstr(ch, "distance")) return adc / 40;
        if (strstr(ch, "percent")) return bsp_clamp(adc * 100 / 4095, 0, 100);
        return bsp_clamp(adc * 100 / 4095, 0, 100);
    }
    case BSP_COMP_ID_RAIN: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "state")) return bsp_gpio_read(g_comp_pin) ? 0 : 1;
        if (strstr(ch, "raw")) return adc;
        return bsp_clamp(adc * 100 / 4095, 0, 100);
    }
    case BSP_COMP_ID_FLAME: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "state")) return (adc > g_comp_threshold) ? 1 : 0;
        if (strstr(ch, "raw")) return adc;
        return adc * 100 / 4095;
    }
    case BSP_COMP_ID_SOUND: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "state")) return (adc > g_comp_threshold) ? 1 : 0;
        if (strstr(ch, "raw")) return adc;
        return adc * 100 / 4095;
    }
    case BSP_COMP_ID_DISSOLVED_OXYGEN: {
        int adc = bsp_adc_read(g_comp_bus, 0);
        if (strstr(ch, "voltage")) return adc * 3300 / 4095;
        if (strstr(ch, "temperature")) return 2500;
        return bsp_clamp(adc * 2000 / 4095, 0, 2000);
    }
    case BSP_COMP_ID_ORP: {
        int adc = bsp_adc_read(g_comp_bus, 0);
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
    default:
        return bsp_gpio_read(g_comp_pin);
    }
}

void bsp_component_write_model(int driver_id, const char *model, const char *channel, const char *value)
{
    const char *ch = channel ? channel : "value";
    const char *val = value ? value : "1";
    const char *md = model ? model : g_comp_model;
    int iv = atoi(val);
    int addr = g_comp_addr;
    (void)ch;
    (void)md;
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
        for (i = 0; val[i] && i < 32; ++i) bsp_i2c_write_reg(g_comp_bus, addr ? addr : 0x3C, 0x40, (unsigned char)val[i]);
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
    case BSP_COMP_ID_MOTOR:
        if (strstr(ch, "brake")) {
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 1000, 100);
            bsp_pwm_output("TIM3", "CH2", g_comp_pin, 1000, 100);
        } else if (strstr(ch, "reverse")) {
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 1000, 0);
            bsp_pwm_output("TIM3", "CH2", g_comp_pin, 1000, bsp_clamp(iv, 0, 100));
        } else if (strstr(ch, "stop")) {
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 1000, 0);
            bsp_pwm_output("TIM3", "CH2", g_comp_pin, 1000, 0);
        } else {
            bsp_pwm_output("TIM3", "CH1", g_comp_pin, 1000, bsp_clamp(iv, 0, 100));
        }
        break;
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
        } else {
            bsp_gpio_write(g_comp_pin, iv ? 1 : 0);
        }
        break;
    }
}

void bsp_component_on_event_model(int driver_id, const char *model, int event, bsp_event_cb_t handler)
{
    const char *edge = (event == 4 || event == 5) ? BSP_EDGE_FALLING : BSP_EDGE_RISING;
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
    int addr = (address && address[0]) ? bsp_comp_parse_addr(address) : g_comp_addr;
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

void bsp_mcu_low_power_enter(int mode, int wake_source, int edge, const char *wake_pin, unsigned duration_ms, int restore_clock)
{
    if (wake_source == 0 && wake_pin && wake_pin[0]) {
        const char *edges = (edge == 1) ? BSP_EDGE_FALLING : BSP_EDGE_RISING;
        bsp_gpio_init(wake_pin, (edge == 1) ? BSP_GPIO_IN_PULLUP : BSP_GPIO_IN_PULLDOWN);
        bsp_exti_attach(wake_pin, edges, bsp_low_power_exti_handler);
    }
    switch (mode) {
    case 0:
        HAL_PWR_EnterSLEEPMode(PWR_MAINREGULATOR_ON, PWR_SLEEPENTRY_WFI);
        break;
    case 1:
        HAL_PWR_EnterSTOPMode(PWR_LOWPOWERREGULATOR_ON, PWR_STOPENTRY_WFI);
        if (restore_clock) SystemClock_Config();
        break;
    case 2:
        HAL_PWR_EnterSTANDBYMode();
        break;
    default:
        __WFI();
        if (restore_clock && mode != 0) SystemClock_Config();
        break;
    }
    if (duration_ms > 0) bsp_delay_ms(duration_ms);
}

void bsp_mcu_wake(void)
{
    /* 在中断中调用即可退出 WFI/SLEEP；STOP 唤醒后主流程会恢复时钟 */
}