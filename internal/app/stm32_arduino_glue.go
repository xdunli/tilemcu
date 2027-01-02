//go:build !js || ide_writer_worker

package app

// stm32ArduinoBSPGlueSource bridges bsp_exti_attach to STM32duino's interrupt
// dispatcher (the core owns EXTIx_IRQHandler and HAL_GPIO_EXTI_Callback).
const stm32ArduinoBSPGlueSource = `/* TileMCU STM32duino BSP glue: EXTI bridge */
#include <Arduino.h>
#include <string.h>

extern "C" {

typedef void (*tile_exti_cb_t)(void);
static tile_exti_cb_t g_tile_exti_cb[16];

#define TILE_EXTI_TRAMP(N) static void tile_exti_tramp_##N(void) { if (g_tile_exti_cb[N]) g_tile_exti_cb[N](); }
TILE_EXTI_TRAMP(0)  TILE_EXTI_TRAMP(1)  TILE_EXTI_TRAMP(2)  TILE_EXTI_TRAMP(3)
TILE_EXTI_TRAMP(4)  TILE_EXTI_TRAMP(5)  TILE_EXTI_TRAMP(6)  TILE_EXTI_TRAMP(7)
TILE_EXTI_TRAMP(8)  TILE_EXTI_TRAMP(9)  TILE_EXTI_TRAMP(10) TILE_EXTI_TRAMP(11)
TILE_EXTI_TRAMP(12) TILE_EXTI_TRAMP(13) TILE_EXTI_TRAMP(14) TILE_EXTI_TRAMP(15)
#undef TILE_EXTI_TRAMP

static tile_exti_cb_t tile_exti_tramp(int line) {
    switch (line) {
    case 0: return tile_exti_tramp_0; case 1: return tile_exti_tramp_1;
    case 2: return tile_exti_tramp_2; case 3: return tile_exti_tramp_3;
    case 4: return tile_exti_tramp_4; case 5: return tile_exti_tramp_5;
    case 6: return tile_exti_tramp_6; case 7: return tile_exti_tramp_7;
    case 8: return tile_exti_tramp_8; case 9: return tile_exti_tramp_9;
    case 10: return tile_exti_tramp_10; case 11: return tile_exti_tramp_11;
    case 12: return tile_exti_tramp_12; case 13: return tile_exti_tramp_13;
    case 14: return tile_exti_tramp_14; default: return tile_exti_tramp_15;
    }
}

static GPIO_TypeDef *tile_exti_port(const char *pin, int *line, uint16_t *mask) {
    if (!pin || (pin[0] != 'P' && pin[0] != 'p')) return NULL;
    char port = pin[1];
    if (port >= 'a' && port <= 'z') port = (char)(port - 'a' + 'A');
    int n = 0;
    const char *p = pin + 2;
    while (*p >= '0' && *p <= '9') { n = n * 10 + (*p - '0'); p++; }
    if (n < 0 || n > 15) return NULL;
    *line = n;
    *mask = (uint16_t)(1u << n);
    switch (port) {
    case 'A': return GPIOA;
    case 'B': return GPIOB;
    case 'C': return GPIOC;
#ifdef GPIOD
    case 'D': return GPIOD;
#endif
#ifdef GPIOE
    case 'E': return GPIOE;
#endif
#ifdef GPIOF
    case 'F': return GPIOF;
#endif
#ifdef GPIOG
    case 'G': return GPIOG;
#endif
#ifdef GPIOH
    case 'H': return GPIOH;
#endif
    default: return NULL;
    }
}

void bsp_exti_attach(const char *pin, const char *edge, void (*handler)(void)) {
    int line = 0;
    uint16_t mask = 0;
    GPIO_TypeDef *port = tile_exti_port(pin, &line, &mask);
    if (!port) return;
    g_tile_exti_cb[line] = handler;
    uint32_t mode = GPIO_MODE_IT_RISING;
    if (edge && strstr(edge, "FALL")) mode = GPIO_MODE_IT_FALLING;
    else if (edge && (strstr(edge, "BOTH") || strstr(edge, "CHANGE"))) mode = GPIO_MODE_IT_RISING_FALLING;
    stm32_interrupt_enable(port, mask, tile_exti_tramp(line), mode);
}

}
`
