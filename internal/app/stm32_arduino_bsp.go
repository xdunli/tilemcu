//go:build !js || codegen_worker

package app

import "strings"

func bspReplaceTopFunction(src, name, repl string) string {
	funcs := parseBSPTopFunctions(src)
	for _, f := range funcs {
		if f.name == name {
			return src[:f.start] + repl + src[f.end:]
		}
	}
	return src
}

// adaptSTM32ArduinoBSP patches the STM32 HAL BSP for the STM32duino sketch.
// STM32duino's SrcWrapper library already provides strong SysTick/TIM/UART/EXTI
// IRQ handlers and HAL callbacks; making TileMCU's copies weak avoids multiple
// definitions (linker keeps the core's strong handlers). UART RX is switched
// to a non-blocking register poll because the core owns the USART IRQs; EXTI is
// bridged through STM32duino's stm32_interrupt_enable() in the glue file.
func adaptSTM32ArduinoBSP(src string) string {
	src = strings.Replace(src, "#define BSP_WEAK\n", "#define BSP_WEAK __attribute__((weak))\n", 1)
	for _, fn := range []string{"HAL_TIM_PeriodElapsedCallback", "TIM1_UP_IRQHandler", "TIM1_UP_TIM10_IRQHandler", "TIM2_IRQHandler", "TIM3_IRQHandler", "TIM4_IRQHandler"} {
		src = strings.ReplaceAll(src, "\nvoid "+fn+"(", "\n__attribute__((weak)) void "+fn+"(")
	}
	src = bspRemoveTopFunctions(src, map[string]bool{"bsp_exti_attach": true})
	src = bspReplaceTopFunction(src, "bsp_uart_irq_enable",
		"static void bsp_uart_irq_enable(const char *name)\n{\n    (void)name; /* STM32duino core owns USART IRQ handlers; poll RX instead. */\n}\n")
	src = bspReplaceTopFunction(src, "bsp_uart_arm_rx",
		"static void bsp_uart_arm_rx(bsp_uart_ctx_t *ctx)\n{\n    (void)ctx;\n}\n")
	src = bspReplaceTopFunction(src, "bsp_uart_recv",
		`static void bsp_uart_dispatch_urc(bsp_uart_ctx_t *ctx);
int bsp_uart_recv(const char *instance, uint8_t *buf, int max_len)
{
    bsp_uart_ctx_t *ctx = bsp_uart_ctx(instance, 1);
    int count = 0;
    if (!ctx || !buf || max_len <= 0) return 0;
    bsp_uart_ensure(ctx);
    while (ctx->inited && __HAL_UART_GET_FLAG(&ctx->handle, UART_FLAG_RXNE)) {
        uint8_t b = (uint8_t)(ctx->handle.Instance->DR & 0xFF);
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
    while (count < max_len && bsp_uart_ring_pop(ctx, &buf[count])) count++;
    return count;
}
`)
	src = bspReplaceTopFunction(src, "bsp_uart_recv_wait",
		`static int __attribute__((unused)) bsp_uart_recv_wait(const char *instance, uint8_t *buf, int max_len, int min_len, uint32_t timeout_ms)
{
    uint32_t start;
    int count = 0;
    if (!buf || max_len <= 0) return 0;
    if (min_len < 1) min_len = 1;
    if (min_len > max_len) min_len = max_len;
    start = HAL_GetTick();
    while (count < max_len) {
        int r = bsp_uart_recv(instance, buf + count, max_len - count);
        if (r > 0) count += r;
        if (count >= min_len) {
            uint32_t quiet = HAL_GetTick();
            while (count < max_len && (HAL_GetTick() - quiet) < 5u) {
                r = bsp_uart_recv(instance, buf + count, max_len - count);
                if (r > 0) { count += r; quiet = HAL_GetTick(); }
                else HAL_Delay(1);
            }
            break;
        }
        if ((HAL_GetTick() - start) >= timeout_ms) break;
        HAL_Delay(1);
    }
    return count;
}
`)
	return src
}
