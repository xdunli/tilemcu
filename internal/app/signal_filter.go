package app

import (
	"fmt"
	"strings"
)

// filterModeCode maps the user-facing ADC filter mode to the compact runtime
// selector: 0=off, 1=fast trimmed mean, 2=industrial 16x2ms trimmed mean + EMA.
func filterModeCode(raw string) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	switch {
	case strings.Contains(s, "工业"), strings.Contains(s, "抗工频"), strings.Contains(s, "EMA"), strings.Contains(s, "16"):
		return 2
	case strings.Contains(s, "快速"), strings.Contains(s, "8"):
		return 1
	default:
		return 0
	}
}

func (g *genCtx) filterSlot(b *Block) int {
	if g.filterSlots == nil {
		g.filterSlots = map[string]int{}
	}
	key := ""
	if b != nil {
		key = strings.TrimSpace(b.ID)
		if key == "" {
			key = fmt.Sprintf("%s_%d", b.Type, len(g.filterSlotOrder))
		}
	}
	if idx, ok := g.filterSlots[key]; ok {
		g.usesSignalFilter = true
		return idx
	}
	idx := len(g.filterSlotOrder)
	g.filterSlots[key] = idx
	g.filterSlotOrder = append(g.filterSlotOrder, key)
	g.usesSignalFilter = true
	return idx
}

// addFilterResultVar keeps an already-declared variable type untouched and
// declares a brand-new standalone filter result as float so EMA fractions are
// not silently truncated before the user's first assignment.
func (g *genCtx) addFilterResultVar(raw string) string {
	name := cVarName(raw)
	if name == "" {
		return ""
	}
	if !g.varSet[name] && (g.varTypes == nil || g.varTypes[name] == "") {
		return g.addVarTyped(raw, "float", "0")
	}
	return g.addVar(raw)
}

// signalFilterHeaderSource declares the shared state type and helper API so
// both main.c (inline main flow) and blocks.c (routines) can call filters.
func signalFilterHeaderSource() string {
	return `/* 通用信号抗干扰滤波运行时（按需声明） */
typedef struct {
    float ema_val;
    float last_val;
    uint8_t ema_inited;
    uint8_t db_inited;
} tile_filter_state_t;

float tile_filter_ema(float input, float alpha, tile_filter_state_t *st);
float tile_filter_deadband(float input, float threshold, tile_filter_state_t *st);
float tile_filter_trimmed(float *buf, int n, int trim);
float tile_adc_read_filtered(const char *instance, int ch, int mode, float alpha, tile_filter_state_t *st);
int tile_component_raw_once(int driver_id, const char *model, const char *channel);
float tile_component_read_filtered(int driver_id, const char *model, const char *channel, int mode, float alpha, tile_filter_state_t *st);

`
}

// signalFilterRuntimeSource returns the by-demand C runtime shared by every
// target (STM32 / CH32V / ESP32 / host simulation). It is emitted only when a
// project actually enables a filter, so legacy projects stay byte-identical
// and gain zero flash. Helpers intentionally have external linkage: when only
// one filter mode is used the unused siblings must not trigger -Wunused-function
// in generated MounRiver/Keil/GCC projects.
func signalFilterRuntimeSource() string {
	return `/* 通用信号抗干扰滤波运行时（仅在启用滤波时生成，无动态内存） */
float tile_filter_ema(float input, float alpha, tile_filter_state_t *st)
{
    if (st == 0) return input;
    if (alpha <= 0.0f) alpha = 0.20f;
    if (alpha > 1.0f) alpha = 1.0f;
    if (!st->ema_inited) {
        st->ema_val = input;
        st->ema_inited = 1;
    } else {
        st->ema_val = alpha * input + (1.0f - alpha) * st->ema_val;
    }
    return st->ema_val;
}

float tile_filter_deadband(float input, float threshold, tile_filter_state_t *st)
{
    float diff;
    if (st == 0) return input;
    if (threshold < 0.0f) threshold = -threshold;
    if (!st->db_inited) {
        st->last_val = input;
        st->db_inited = 1;
        return input;
    }
    diff = input - st->last_val;
    if (diff < 0.0f) diff = -diff;
    if (diff >= threshold) st->last_val = input;
    return st->last_val;
}

float tile_filter_trimmed(float *buf, int n, int trim)
{
    float sum = 0.0f;
    int i, j;
    if (buf == 0 || n <= 0) return 0.0f;
    if (n > 16) n = 16;
    if (trim < 0) trim = 0;
    if (trim * 2 >= n) trim = 0;
    for (i = 1; i < n; ++i) {
        float key = buf[i];
        j = i - 1;
        while (j >= 0 && buf[j] > key) {
            buf[j + 1] = buf[j];
            j--;
        }
        buf[j + 1] = key;
    }
    for (i = trim; i < n - trim; ++i) sum += buf[i];
    return sum / (float)(n - 2 * trim);
}

float tile_adc_read_filtered(const char *instance, int ch, int mode, float alpha, tile_filter_state_t *st)
{
    float buf[16];
    float avg;
    int i, n, trim, delay_ms;
    /* 切通道后丢弃第 1 次哑采样，消除采样保持电容通道串扰 */
    (void)tile_adc_read(instance, ch);
    if (mode <= 0) return (float)tile_adc_read(instance, ch);
    n = (mode == 1) ? 8 : 16;
    trim = (mode == 1) ? 2 : 4;
    delay_ms = (mode == 1) ? 0 : 2; /* 16×2ms=32ms，覆盖 >1.5 个 50Hz 工频周期 */
    for (i = 0; i < n; ++i) {
        buf[i] = (float)tile_adc_read(instance, ch);
        if (delay_ms > 0) tile_delay_ms((unsigned)delay_ms);
    }
    avg = tile_filter_trimmed(buf, n, trim);
    if (mode == 1 || st == 0) return avg;
    return tile_filter_ema(avg, alpha, st);
}

int tile_component_raw_once(int driver_id, const char *model, const char *channel)
{
    if (model != 0 && model[0] != '\0') {
        return tile_component_read_model(driver_id, model, channel);
    }
    return tile_component_read(driver_id, channel);
}

float tile_component_read_filtered(int driver_id, const char *model, const char *channel, int mode, float alpha, tile_filter_state_t *st)
{
    float buf[16];
    float avg;
    int i, n, trim, delay_ms;
    /* 切通道后丢弃第 1 次哑采样；调用前已执行 tile_component_select(slot) */
    (void)tile_component_raw_once(driver_id, model, channel);
    if (mode <= 0) return (float)tile_component_raw_once(driver_id, model, channel);
    n = (mode == 1) ? 8 : 16;
    trim = (mode == 1) ? 2 : 4;
    delay_ms = (mode == 1) ? 0 : 2;
    for (i = 0; i < n; ++i) {
        buf[i] = (float)tile_component_raw_once(driver_id, model, channel);
        if (delay_ms > 0) tile_delay_ms((unsigned)delay_ms);
    }
    avg = tile_filter_trimmed(buf, n, trim);
    if (mode == 1 || st == 0) return avg;
    return tile_filter_ema(avg, alpha, st);
}
`
}
