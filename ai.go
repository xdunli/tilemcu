package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultAIEndpoint = "https://go.tilemcu.com/api/ai/chat"
	DefaultAIModel    = "Xing4.1-Preview"
)

// aiLocalDefaults stays empty when no local AI service override is bundled.
var aiLocalDefaults []byte

// AIConfig stores customizable OpenAI-compatible chat-completions settings.
type AIConfig struct {
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"apiKey"`
	Model    string `json:"model"`
}

type AIBlockPlan struct {
	Type   string
	Label  string
	Params map[string]string
}

type AIPlan struct {
	Name        string
	Description string
	Blocks      []AIBlockPlan
	Edges       [][4]any
}

type AILayoutResult struct {
	Project     *Project
	PlanName    string
	Description string
	Summary     string
	Warnings    []string
	Raw         string
	BlockCount  int
	EdgeCount   int
}

func NormalizeAIConfig(c AIConfig) AIConfig {
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.Model = strings.TrimSpace(c.Model)
	if c.Endpoint == "" {
		c.Endpoint = DefaultAIEndpoint
	}
	if c.Model == "" {
		c.Model = DefaultAIModel
	}
	return c
}

func aiUserConfigPath() string {
	return filepath.Join(tileMCUConfigDir(), "ai.json")
}

// builtinAIConfig returns the service configuration shipped with the app. It
// is only used while the user has not configured their own service, and its
// fields are never copied into the settings form or exposed as editable text.
func builtinAIConfig() AIConfig {
	cfg := AIConfig{Endpoint: DefaultAIEndpoint, Model: DefaultAIModel}
	if len(aiLocalDefaults) == 0 {
		return NormalizeAIConfig(cfg)
	}
	var local AIConfig
	if json.Unmarshal(aiLocalDefaults, &local) != nil {
		return NormalizeAIConfig(cfg)
	}
	return NormalizeAIConfig(AIConfig{
		Endpoint: firstNonEmpty(local.Endpoint, cfg.Endpoint),
		Model:    firstNonEmpty(local.Model, cfg.Model),
		APIKey:   strings.TrimSpace(local.APIKey),
	})
}

func normalizeCustomAIConfig(cfg AIConfig) AIConfig {
	cfg = AIConfig{
		Endpoint: strings.TrimSpace(cfg.Endpoint),
		APIKey:   strings.TrimSpace(cfg.APIKey),
		Model:    strings.TrimSpace(cfg.Model),
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = DefaultAIEndpoint
	}
	if cfg.Model == "" {
		cfg.Model = DefaultAIModel
	}
	return cfg
}

func readSavedUserAIConfig() (AIConfig, bool) {
	raw, err := os.ReadFile(aiUserConfigPath())
	if err != nil {
		return AIConfig{}, false
	}
	var saved AIConfig
	if json.Unmarshal(raw, &saved) != nil {
		return AIConfig{}, false
	}
	saved = AIConfig{
		Endpoint: strings.TrimSpace(saved.Endpoint),
		APIKey:   strings.TrimSpace(saved.APIKey),
		Model:    strings.TrimSpace(saved.Model),
	}
	if saved.Endpoint == "" && saved.APIKey == "" && saved.Model == "" {
		return AIConfig{}, false
	}
	return saved, true
}

func aiConfigSame(a, b AIConfig) bool {
	return strings.EqualFold(strings.TrimSpace(a.Endpoint), strings.TrimSpace(b.Endpoint)) &&
		strings.EqualFold(strings.TrimSpace(a.Model), strings.TrimSpace(b.Model)) &&
		strings.TrimSpace(a.APIKey) == strings.TrimSpace(b.APIKey)
}

// userAIConfigDraft returns only the user's own override values for editing in
// the settings dialog. The built-in endpoint, model and key are never placed
// into the draft, so they cannot be rendered back or saved into ai.json.
func userAIConfigDraft() AIConfig {
	builtin := builtinAIConfig()
	saved, ok := readSavedUserAIConfig()
	if !ok {
		return AIConfig{}
	}
	saved = normalizeCustomAIConfig(saved)
	if aiConfigSame(saved, builtin) {
		// Legacy builds copied the built-in config into ai.json on save.
		// Treat an exact copy as "still using built-in" and keep it hidden.
		return AIConfig{}
	}
	if strings.TrimSpace(saved.APIKey) == strings.TrimSpace(builtin.APIKey) {
		// Never carry the built-in key into a customized configuration.
		saved.APIKey = ""
	}
	return saved
}

// LoadAIConfigWithSource resolves the effective AI configuration and where it
// came from: "builtin", "user" or "env". Customized configuration never falls
// back to the built-in API key; fields the user did not provide stay empty.
func LoadAIConfigWithSource() (AIConfig, string) {
	builtin := builtinAIConfig()
	saved, hasSaved := readSavedUserAIConfig()
	if hasSaved {
		saved = normalizeCustomAIConfig(saved)
		if aiConfigSame(saved, builtin) {
			hasSaved = false
		} else if strings.TrimSpace(saved.APIKey) == strings.TrimSpace(builtin.APIKey) {
			// Old builds may have persisted the built-in key alongside an
			// edited endpoint/model. Drop it so it is never sent to a custom
			// endpoint; the user must supply their own key.
			saved.APIKey = ""
		}
	}

	envEndpoint := strings.TrimSpace(os.Getenv("TILEMCU_AI_ENDPOINT"))
	envKey := strings.TrimSpace(os.Getenv("TILEMCU_AI_KEY"))
	envModel := strings.TrimSpace(os.Getenv("TILEMCU_AI_MODEL"))
	hasEnv := envEndpoint != "" || envKey != "" || envModel != ""

	if !hasSaved && !hasEnv {
		return builtin, "builtin"
	}
	cfg := AIConfig{Endpoint: DefaultAIEndpoint, Model: DefaultAIModel}
	if hasSaved {
		cfg = saved
	}
	if envEndpoint != "" {
		cfg.Endpoint = envEndpoint
	}
	if envModel != "" {
		cfg.Model = envModel
	}
	if envKey != "" {
		cfg.APIKey = envKey
	}
	cfg = NormalizeAIConfig(cfg)
	if envEndpoint != "" || envKey != "" || envModel != "" {
		return cfg, "env"
	}
	return cfg, "user"
}

// LoadAIConfig returns the effective configuration (built-in defaults when no
// user override exists; otherwise only the user's own settings).
func LoadAIConfig() AIConfig {
	cfg, _ := LoadAIConfigWithSource()
	return cfg
}

// SaveAIConfig persists a user-defined override. It refuses to copy the
// built-in API key to disk; saving a configuration identical to the built-in
// defaults simply clears the override.
func SaveAIConfig(cfg AIConfig) error {
	cfg = NormalizeAIConfig(cfg)
	builtin := builtinAIConfig()
	if aiConfigSame(cfg, builtin) {
		return ClearUserAIConfig()
	}
	if strings.TrimSpace(cfg.APIKey) != "" && strings.TrimSpace(cfg.APIKey) == strings.TrimSpace(builtin.APIKey) {
		return errors.New("自定义配置不能复用内置 API Key，请填写你自己的 API Key")
	}
	path := aiUserConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// ClearUserAIConfig removes the saved override so the app returns to the
// built-in AI configuration.
func ClearUserAIConfig() error {
	err := os.Remove(aiUserConfigPath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}

func ValidateAIEndpoint(endpoint string) error {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return errors.New("AI API 地址不是合法 URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("AI API 地址必须使用 http 或 https")
	}
	return nil
}

func buildAIMessages(prompt string, chipName string) []map[string]string {
	chip := ChipByName(chipName)
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	var cat strings.Builder
	for _, d := range blockDefs {
		if d.Hidden {
			continue
		}
		cat.WriteString(d.Type + " | " + d.Name + " | " + d.Category + " | params:")
		if len(d.Params) == 0 {
			cat.WriteString(" none")
		}
		for _, p := range d.Params {
			cat.WriteString(" " + p.Key + "=" + p.Default)
			if len(p.Options) > 0 && len(p.Options) <= 8 {
				cat.WriteString("[" + strings.Join(p.Options, "|") + "]")
			}
			if p.Dynamic != "" {
				cat.WriteString("[chip." + p.Dynamic + "]")
			}
			if p.Kind == "module" {
				cat.WriteString("[module]")
			}
			if p.Kind == "component" {
				cat.WriteString("[component]")
			}
			cat.WriteString(";")
		}
		cat.WriteString("\n")
	}
	pins := strings.Join(chip.Pins, ", ")
	if len(chip.Pins) > 48 {
		pins = strings.Join(chip.Pins[:48], ", ") + ", ..."
	}
	modules := strings.Join(ModuleNamesForCategory(""), ", ")
	atProtocols := "ESP8266/ESP32 AT、NB-IoT、4G Cat.1、GSM、蓝牙 AT、LoRa 串口 AT"
	system := fmt.Sprintf(`你是 TileMCU 图形化 MCU 开发软件的 AI 版图设计师。
把用户的中文/英文需求转换为一个可生成 C 代码的混合硬件模块+代码块流程图。
只返回一个 JSON 对象，不要 Markdown 代码围栏，不要解释文字。

JSON schema:
{"name":"snake_case_name","description":"一句话中文说明","chip":"%s","blocks":[{"type":"block.type","label":"中文短标签","params":{"key":"value"}}],"edges":[[fromIndex,toIndex,"fromPort","toPort"]]}

规则：
- 目标芯片为 %s（%s，封装 %s，%dKB Flash / %dKB RAM）。必须严格使用该芯片的引脚与外设，不要更换为其他芯片；JSON 的 "chip" 字段填写 "%s"。
- 只能使用下面 BLOCK CATALOG 中的 type，不能发明新类型。
- blocks 数量 1 到 14 个，按执行顺序排列；每个 block 的 params 必须覆盖关键参数并取合法值。
- 引脚必须从该芯片可用引脚中选择：%s
- 可用外设：UART=%s；I2C=%s；SPI=%s；TIMER=%s；ADC=%s
- 无线模块只能用这些精确名称：%s
  当需求提到 LoRa / LoRaWAN / 2.4G / WiFi AT / NB-IoT / 4G Cat.1 / GSM / 蓝牙 / GNSS / RF433 / UWB 或具体模块时，使用 module.init / module.send / module.recv / module.command / uwb.range 并在 params.module 写模块名；LoRa/2.4G（SPI）用 GPIO 的 SPI+CS/IRQ/RST（2.4G 用 CE）引脚，LoRa UART 模组 / LoRaWAN / WiFi / NB-IoT / Cat.1 / GSM / 蓝牙 / GNSS / RF433 / UWB 用 UART 实例与 baud/tx/rx。软件界面还提供每个具体型号的独立积木（如 Ra-01 初始化、Ra-08 LoRaWAN 入网、ESP-01S 连接 WiFi 热点、DHT11 读取温度、MQ-2 读取气体浓度），AI 生成的通用积木与型号积木等价。
- LoRa / LoRaWAN 完整能力：lora.config（frequency/bandwidth/sf/cr/power/sync/crc/preamble）→ lora.start_receive（mode/timeout_ms，连续或单次）→ lora.read_signal（rssi_var/snr_var）→ lora.sleep（mode）；lorawan.config（region/activation/dev_eui/join_eui/app_key/dev_addr/nwk_skey/app_skey/adr/data_rate）→ lorawan.join（timeout_ms/variable）→ lorawan.send（data/port/confirmed/variable）→ lorawan.recv（variable）。以上积木 params.module 写模块名（如 "Ra-01"）。
- 无线消息监听与模块中断：module.on_receive（out 端口继续主流程，isr 端口连“收到消息时”的回调积木，回调内可用 module.recv 或 lorawan.recv 读取内容）；module.on_irq（params.event 取 接收完成/发送完成/接收超时/CRC 错误/入网成功/任意中断，isr 端口连中断回调积木）。edges 里回调连接写 [fromIndex, toIndex, "isr", "in"]。
- 串口接收中断与 AT 指令工程（%s）：uart.init 后用 uart.rx_isr（params.instance/mode，isr 端口连“收到数据时”的回调，回调里内联 C 代码可直接使用 data/len）或 at.on_urc（params.instance/keyword，监听 URC / 任意数据，isr 端口连回调）；AT 收发用 at.command（instance/command/expect/timeout_ms/variable/response）、at.wifi_join（ssid/password/timeout_ms/variable）、at.tcp_connect（host/port/timeout_ms/variable）、at.tcp_send（data/variable）、at.mqtt_publish（topic/payload/qos/timeout_ms/variable）。params.instance 必须用芯片的 UART 实例。
- OLED 自定义显示必须优先使用专用积木 oled.init（interface=I2C/SPI，bus，address=0x3C，driver=SSD1306，width=128，height=64）→ oled.show（text=用户要显示的内容或表达式，mode=文本/数字/动态文本，font=16x16/8x8，line=第几行从 1 开始，col=0，可加 oled.clear 清屏）。生成器会自动导入并生成中英文 8x8/16x16 点阵字库。用户说“显示 XXX / 123 / Hello”时必须显示对应内容，除非用户明确要求显示时间，否则不要擅自改成“显示时间”或实时时钟工程。
- 用户明确说出芯片家族或型号（如 8051/STC89C52RC/STM32/ESP8266）时，必须按用户指定芯片生成，不能因为信息不完整就沿用当前工程的 STM32F103C8T6；输出 JSON 的 chip 必须与目标芯片一致。
- 传感器/元器件库：component.init（component/pin/bus/address）→ component.read（component/channel/variable）→ component.write（component/channel/value）→ component.on_irq（component/event，isr 端口连事件回调）。params.component 填元件 ID 或名称，可用 ID：%s。
- 若需要持续运行，使用 flow.loop（condition 默认 "1"），把循环体第一个块连到 flow.loop 的 "body" 端口，退出流程连 "exit"。
- 条件分支使用 flow.if，true 分支连 "true" 端口，false 分支连 "false" 端口，分支结束后的公共后续流程连 flow.if 的 "next" 端口。
- for 循环使用 flow.for（params: init/condition/step），循环体第一个块连 "body"，循环结束后走 "exit"。
- 多路分支使用 flow.switch（params: expression/case1/case2），三个分支分别连 "case1"/"case2"/"default"，switch 结束后走 "next"。
- 循环内跳出/继续使用 flow.break / flow.continue（无输出端口）；提前返回使用 flow.return（params.value 留空表示 return;）。
- 位操作使用 bit.op（variable/op 取 "置位"/"清位"/"翻转"/bit），数学运算使用 math.op（variable/a/op 取 "+"/"-"/"*"/"/"/"%%"/"=" 等/b），缓冲区操作使用 string.op（target/op 取 "memset 清零"/"strcpy 复制"/"strcat 拼接"/"strlen 长度"/value/variable）。
- DMA 初始化使用 dma.init（instance 如 DMA1_Channel4 / channel / direction: 外设到内存/内存到外设/内存到内存 / length）；时钟配置用 cfg.clock（source/sysclk 如 HSE/PLLCLK）；引脚复用用 cfg.pinmux（pin/af）；中断优先级用 cfg.nvic（irq/preempt/sub）；宏定义用 macro.define（name/value）；全局头文件用 cfg.include（header）。
- 需要内联原生 C 代码时可用 code.custom（单块）、code.global（全局变量区）、code.function（独立函数定义，params: signature/code/source）。
- 普通块按顺序连线："out" -> "in"。UART 写寄存器/I2C/SPI 等参数要合理。
- edges 使用 blocks 数组的 0-based 下标：[fromIndex, toIndex, fromPort, toPort]；fromPort 默认 "out"，toPort 默认 "in"。
- 例：LED 闪烁 = gpio.init(<引脚>) -> flow.loop("1") -> [1,"body"] gpio.toggle(<引脚>) -> flow.delay(500)。示例中的 <引脚> 必须替换为该芯片的合法引脚。
- 不要输出与流程无关的说明；description 用用户语言简短描述。

BLOCK CATALOG (type | label | category | params):
%s`, chip.Name, chip.Name, chip.Core, chip.Package, chip.FlashKB, chip.RAMKB, chip.Name, pins,
		strings.Join(chip.UART, ", "), strings.Join(chip.I2C, ", "), strings.Join(chip.SPI, ", "),
		strings.Join(chip.Timers, ", "), strings.Join(chip.ADC, ", "), modules, atProtocols, componentIDsForPrompt(), cat.String())
	return []map[string]string{
		{"role": "system", "content": system},
		{"role": "user", "content": strings.TrimSpace(prompt)},
	}
}

type aiChatRequest struct {
	Model              string              `json:"model"`
	Messages           []map[string]string `json:"messages"`
	Temperature        float64             `json:"temperature"`
	Stream             bool                `json:"stream"`
	EnableThinking     *bool               `json:"enable_thinking,omitempty"`
	ChatTemplateKwargs map[string]any      `json:"chat_template_kwargs,omitempty"`
}

// aiRequestTimeout is generous on purpose: reasoning-style models may keep
// thinking for a long time before returning a non-streaming response.
const aiRequestTimeout = 240 * time.Second

// aiHTTPStatusError carries a non-2xx response so callers can decide whether to
// retry with a simplified request payload.
type aiHTTPStatusError struct {
	Status int
	Body   string
}

func (e *aiHTTPStatusError) Error() string {
	snippet := strings.TrimSpace(e.Body)
	if len(snippet) > 400 {
		snippet = snippet[:400]
	}
	return fmt.Sprintf("AI 接口返回 HTTP %d：%s", e.Status, snippet)
}

type aiChatResponse struct {
	Choices []struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func extractMessageContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []map[string]any
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, part := range parts {
			for _, k := range []string{"text", "content"} {
				if v, ok := part[k].(string); ok {
					b.WriteString(v)
				}
			}
		}
		return b.String()
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		for _, k := range []string{"text", "content", "reasoning_content"} {
			if v, ok := obj[k].(string); ok && v != "" {
				return v
			}
		}
	}
	return ""
}

// buildAIChatPayload prepares a request body. Mode 0 disables thinking through
// both the DashScope-style flag and vLLM chat_template_kwargs; mode 1 only uses
// enable_thinking; mode 2 sends neither, for strict OpenAI-compatible servers
// that reject unknown fields.
func buildAIChatPayload(cfg AIConfig, messages []map[string]string, mode int) ([]byte, error) {
	reqBody := aiChatRequest{Model: cfg.Model, Messages: messages, Temperature: 0.2, Stream: false}
	if mode <= 1 {
		f := false
		reqBody.EnableThinking = &f
	}
	if mode == 0 {
		reqBody.ChatTemplateKwargs = map[string]any{"enable_thinking": false}
	}
	return json.Marshal(reqBody)
}

func doAIChatRequest(reqCtx context.Context, client *http.Client, cfg AIConfig, messages []map[string]string, mode int) (string, error) {
	payload, err := buildAIChatPayload(cfg, messages, mode)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, cfg.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return "", fmt.Errorf("读取 AI 响应失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", &aiHTTPStatusError{Status: resp.StatusCode, Body: string(body)}
	}
	var parsed aiChatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("AI 响应不是合法 JSON：%w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", errors.New("AI 接口错误：" + parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("AI 响应中没有 choices 内容")
	}
	content := extractMessageContent(parsed.Choices[0].Message.Content)
	if strings.TrimSpace(content) == "" {
		return "", errors.New("AI 返回了空内容")
	}
	return content, nil
}

func isAIRequestRetryableStatus(err error) bool {
	var httpErr *aiHTTPStatusError
	if !errors.As(err, &httpErr) {
		return false
	}
	// Some strict OpenAI-compatible gateways reject unknown request fields with
	// 400/422. Retry once with the bare payload.
	return httpErr.Status == http.StatusBadRequest || httpErr.Status == http.StatusUnprocessableEntity
}

func formatAIRequestError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return errors.New("已停止等待 AI 响应")
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("请求 AI 接口超时（已等待 %s）：模型响应过慢或服务繁忙，已自动关闭思考模式，请重试或在 AI 设置里换用更快模型（%v）", aiRequestTimeout, err)
	}
	var httpErr *aiHTTPStatusError
	if errors.As(err, &httpErr) {
		return err
	}
	return fmt.Errorf("请求 AI 接口失败：%w", err)
}

func callAIChat(ctx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
	cfg = NormalizeAIConfig(cfg)
	if cfg.APIKey == "" {
		return "", errors.New("未配置 AI API Key，请在“AI 设置”里填写")
	}
	if err := ValidateAIEndpoint(cfg.Endpoint); err != nil {
		return "", err
	}
	reqCtx, cancel := context.WithTimeout(ctx, aiRequestTimeout)
	defer cancel()
	client := &http.Client{Timeout: aiRequestTimeout + 5*time.Second}
	// Try disabling reasoning first (much faster and avoids 90s+ thought
	// traces). Fall back progressively for strict OpenAI-compatible servers.
	modes := []int{0, 1, 2}
	var lastErr error
	for i, mode := range modes {
		content, err := doAIChatRequest(reqCtx, client, cfg, messages, mode)
		if err == nil {
			return content, nil
		}
		lastErr = err
		if i < len(modes)-1 && isAIRequestRetryableStatus(err) {
			continue
		}
		break
	}
	return "", formatAIRequestError(reqCtx, lastErr)
}

// GenerateAILayout asks the configured AI endpoint for a block layout and
// validates/assembles it into a real Project (ready for code generation).
func GenerateAILayout(ctx context.Context, cfg AIConfig, chipName string, prompt string, current *Project) (*AILayoutResult, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return nil, errors.New("请先描述你想要的工程功能")
	}
	chip := ChipByName(chipName)
	if detected := DetectChipFromPrompt(prompt); detected != nil {
		chip = detected
	}
	if chip == nil {
		if current != nil {
			chip = ChipByName(current.Chip)
		}
		if chip == nil {
			chip = ChipByName(DefaultChipName)
		}
	}
	raw, err := callAIChat(ctx, cfg, buildAIMessages(prompt, chip.Name))
	if err != nil {
		return nil, err
	}
	res, err := parseAILayout(raw, chip, current)
	if err != nil {
		return nil, err
	}
	res.Raw = raw
	return res, nil
}

var trailingCommaRe = regexp.MustCompile(`,\s*([}\]])`)

func extractJSONObject(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	// Strip Markdown fences if present.
	fenceRe := regexp.MustCompile("(?s)^```[a-zA-Z0-9_-]*\\s*(.*?)\\s*```$")
	if m := fenceRe.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	if start < 0 {
		return "", errors.New("AI 返回内容中没有 JSON 对象")
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(text); i++ {
		c := text[i]
		if inString {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[start : i+1], nil
			}
		}
	}
	return "", errors.New("AI 返回的 JSON 对象不完整")
}

func decodeJSONObject(raw string) (map[string]any, error) {
	objText, err := extractJSONObject(raw)
	if err != nil {
		return nil, err
	}
	try := []string{objText, trailingCommaRe.ReplaceAllString(objText, "$1")}
	var lastErr error
	for _, candidate := range try {
		dec := json.NewDecoder(strings.NewReader(candidate))
		dec.UseNumber()
		var obj map[string]any
		if err := dec.Decode(&obj); err == nil {
			return obj, nil
		} else {
			lastErr = err
		}
	}
	return nil, fmt.Errorf("AI 返回的 JSON 无法解析：%v", lastErr)
}

func jsonScalarToString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case json.Number:
		return t.String()
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "1"
		}
		return "0"
	case int:
		return strconv.Itoa(t)
	case nil:
		return ""
	default:
		return ""
	}
}

func jsonNumberInt(v any) (int, bool) {
	switch t := v.(type) {
	case json.Number:
		if n, err := strconv.Atoi(t.String()); err == nil {
			return n, true
		}
		if f, err := t.Float64(); err == nil {
			return int(f), true
		}
	case float64:
		return int(t), true
	case int:
		return t, true
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			return n, true
		}
	}
	return 0, false
}

var aiBlockAliases = map[string]string{
	"delay": "flow.delay", "wait": "flow.delay", "loop": "flow.loop", "while": "flow.loop",
	"if": "flow.if", "condition": "flow.if", "set": "flow.set", "add": "flow.add", "return": "flow.return",
	"call": "call.routine", "call.subroutine": "call.routine",
	"gpio.output": "gpio.write", "gpio.input": "gpio.read", "gpio_out": "gpio.write", "gpio_in": "gpio.read",
	"gpio.init": "gpio.init", "gpio.toggle": "gpio.toggle", "gpio.write": "gpio.write", "gpio.read": "gpio.read",
	"adc": "adc.read", "adc.sample": "adc.read", "pwm": "pwm.output", "pwm.output": "pwm.output",
	"exti": "exti.attach", "interrupt": "exti.attach",
	"uart.tx": "uart.send", "uart.rx": "uart.recv", "uart.write": "uart.send", "uart.read": "uart.recv",
	"i2c.write": "i2c.write", "i2c.read": "i2c.read", "i2c.scan": "i2c.write",
	"spi.tx": "spi.transfer", "spi.rx": "spi.transfer", "spi.send": "spi.transfer",
	"lora.init": "module.init", "lora.send": "module.send", "lora.tx": "module.send", "lora.recv": "module.recv",
	"lora.rx": "module.recv", "lora.receive": "module.recv", "lora.command": "module.command", "lora.setfreq": "lora.config",
	"lora.configure": "lora.config", "lora.setup": "lora.config", "lora.startrx": "lora.start_receive", "lora.receive.start": "lora.start_receive",
	"lora.sleep": "lora.sleep", "lora.rssi": "lora.read_signal", "lora.signal": "lora.read_signal",
	"lorawan.init": "lorawan.config", "lorawan.configure": "lorawan.config", "lorawan.setup": "lorawan.config",
	"lorawan.join": "lorawan.join", "lorawan.send": "lorawan.send", "lorawan.tx": "lorawan.send", "lorawan.recv": "lorawan.recv", "lorawan.rx": "lorawan.recv",
	"module.on_receive": "module.on_receive", "module.onreceive": "module.on_receive", "module.listen": "module.on_receive",
	"module.receive_callback": "module.on_receive", "lora.on_receive": "module.on_receive", "lora.listen": "module.on_receive",
	"module.on_irq": "module.on_irq", "module.irq": "module.on_irq", "module.interrupt": "module.on_irq", "module.event": "module.on_irq",
	"lora.irq": "module.on_irq", "lora.on_irq": "module.on_irq",
	"uart.rx_isr": "uart.rx_isr", "uart.rx_callback": "uart.rx_isr", "uart.on_receive": "uart.rx_isr", "uart.interrupt": "uart.rx_isr",
	"at.command": "at.command", "at.cmd": "at.command", "at.send": "at.command", "at.query": "at.command",
	"at.wifi_join": "at.wifi_join", "wifi.connect": "at.wifi_join", "esp8266.connect": "at.wifi_join",
	"at.tcp_connect": "at.tcp_connect", "tcp.connect": "at.tcp_connect", "at.tcp_send": "at.tcp_send", "tcp.send": "at.tcp_send",
	"at.mqtt_publish": "at.mqtt_publish", "mqtt.publish": "at.mqtt_publish", "at.mqtt": "at.mqtt_publish",
	"at.on_urc": "at.on_urc", "at.urc": "at.on_urc", "at.on_receive": "at.on_urc", "at.listen": "at.on_urc",
	"component.init": "component.init", "sensor.init": "component.init", "device.init": "component.init",
	"component.read": "component.read", "sensor.read": "component.read", "component.write": "component.write", "sensor.write": "component.write",
	"component.on_irq": "component.on_irq", "sensor.on_irq": "component.on_irq", "component.on_event": "component.on_irq",
	"component.sleep": "component.sleep", "component.deep_sleep": "component.deep_sleep", "component.wake": "component.wake",
	"module.sleep": "module.sleep", "module.deep_sleep": "module.deep_sleep", "module.wake": "module.wake",
	"power.lowpower": "power.lowpower", "power.sleep": "power.lowpower", "mcu.lowpower": "power.lowpower",
	"mcu.sleep": "power.lowpower", "mcu.deepsleep": "power.lowpower", "mcu.wake": "power.lowpower",
	"g24.init": "module.init", "nrf.init": "module.init", "nrf24.init": "module.init", "rf433.init": "module.init",
	"uwb.init": "module.init", "uwb.send": "module.send", "uwb.recv": "module.recv", "uwb.range": "uwb.range",
	"module.initialize": "module.init", "module.tx": "module.send", "module.rx": "module.recv", "module.receive": "module.recv",
	"wireless.init": "module.init", "wireless.send": "module.send", "wireless.recv": "module.recv",
	"code": "code.custom", "custom.code": "code.custom", "raw": "code.raw",
	"gpio.setup": "gpio.init", "gpio.configure": "gpio.init", "uart.setup": "uart.init",
	"uart.config": "uart.init", "spi.setup": "spi.init", "i2c.setup": "i2c.init",
	"forever": "flow.loop", "loop.forever": "flow.loop", "main.loop": "flow.loop",
	"delay.ms": "flow.delay", "sleep": "flow.delay", "wait.ms": "flow.delay",
	"set.var": "flow.set", "var.set": "flow.set", "var.add": "flow.add", "math.add": "flow.add",
	"if.else": "flow.if", "branch": "flow.if", "subroutine.call": "call.routine",
	"pwm.set": "pwm.output", "led.blink": "gpio.toggle",
	"switch": "flow.switch", "switch.case": "flow.switch", "multi.branch": "flow.switch",
	"for": "flow.for", "for.loop": "flow.for", "break": "flow.break", "continue": "flow.continue",
	"macro": "macro.define", "define": "macro.define", "dma": "dma.init", "dma.setup": "dma.init",
	"bit": "bit.op", "bitwise": "bit.op", "bit.set": "bit.op", "bit.clear": "bit.op", "bit.toggle": "bit.op",
	"math": "math.op", "math.calc": "math.op", "string": "string.op", "buffer": "string.op", "memset": "string.op",
	"cfg.clock": "cfg.clock", "clock": "cfg.clock", "rcc": "cfg.clock", "clock.config": "cfg.clock",
	"pinmux": "cfg.pinmux", "pin.mux": "cfg.pinmux", "gpio.alt": "cfg.pinmux", "cfg.pin": "cfg.pinmux",
	"nvic": "cfg.nvic", "irq": "cfg.nvic", "interrupt.priority": "cfg.nvic", "cfg.irq": "cfg.nvic",
	"include": "cfg.include", "header": "cfg.include", "cfg.header": "cfg.include",
	"global": "code.global", "global.code": "code.global", "code.globalvar": "code.global",
	"function": "code.function", "code.func": "code.function", "custom.function": "code.function",
	"native.code": "code.custom", "inline.code": "code.custom",
}

func resolveAIModuleHint(raw string, category string) string {
	val := strings.TrimSpace(raw)
	if val != "" {
		if m := ModuleByName(val); m != nil {
			return m.Name
		}
	}
	if val != "" {
		low := strings.ToLower(val + " " + category)
		aliases := []struct {
			key  string
			name string
		}{
			{"sx127", "Ra-01"}, {"ra-01", "Ra-01"}, {"ra01", "Ra-01"}, {"sx126", "Ra-01S"}, {"ra-01s", "Ra-01S"},
			{"ra-02", "Ra-02"}, {"ra-01h", "Ra-01H"}, {"ra-01sh", "Ra-01SH"}, {"ra-05", "Ra-05"},
			{"nf-03", "NF-03"}, {"nf-01-s", "NF-01-S"}, {"nf-01-n", "NF-01-N"}, {"nf-02-pa", "NF-02-PA"},
			{"nf-02-sm", "NF-02-SM"}, {"nf-02-pe", "NF-02-PE"}, {"nf-04", "NF-04"}, {"nf-04-mi", "NF-04-MI"},
			{"nf-05", "NF-05"}, {"nf-05-s", "NF-05-S"},
			{"nrf24", "NRF24L01P"}, {"bk2425", "BK2425"}, {"ci24r1", "CI24R1"}, {"si24r1", "SI24R1"},
			{"sg01", "Ai-SG01"}, {"433", "Ai-SG01"},
			{"bu01", "BU01"}, {"bu03", "BU03"}, {"bu04", "BU04"}, {"uwb", "BU03"},
			{"2.4g", "NRF24L01P"}, {"lora", "Ra-01"}, {"rf433", "Ai-SG01"},
		}
		for _, a := range aliases {
			if strings.Contains(low, a.key) {
				return a.name
			}
		}
	}
	switch category {
	case "lora":
		return "Ra-01"
	case "lora_uart":
		return "E22-400T22S"
	case "lorawan":
		return "Ra-08"
	case "wifi":
		return "ESP-01S"
	case "nbiot":
		return "BC26"
	case "cat1":
		return "Air780E"
	case "gsm":
		return "SIM800C"
	case "ble":
		return "HC-05"
	case "gnss":
		return "NEO-6M-0-001"
	case "g24":
		return "NRF24L01P"
	case "rf433":
		return "Ai-SG01"
	case "uwb":
		return "BU03"
	}
	return ""
}

func normalizeAIPlanParams(def *BlockDef, raw map[string]string, typeHint string) map[string]string {
	out := map[string]string{}
	byLower := map[string]ParamDef{}
	for _, pd := range def.Params {
		byLower[strings.ToLower(pd.Key)] = pd
	}
	for k, v := range raw {
		lk := strings.ToLower(strings.TrimSpace(k))
		if pd, ok := byLower[lk]; ok {
			out[pd.Key] = v
			continue
		}
		// Common synonyms from LLM output.
		var mapped string
		switch lk {
		case "pin", "port", "gpio":
			mapped = "pin"
		case "var", "output_var", "variable_name", "result":
			mapped = "variable"
		case "duration", "delay_ms", "milliseconds":
			mapped = "ms"
		case "port_name", "bus", "peripheral":
			mapped = "instance"
		case "message", "payload", "text":
			mapped = "data"
		case "cmd", "at", "instruction":
			mapped = "command"
		case "module_name", "model", "device":
			mapped = "module"
		case "component", "component_id", "sensor", "part":
			mapped = "component"
		}
		if mapped != "" {
			if pd, ok := byLower[mapped]; ok {
				out[pd.Key] = v
			}
		}
	}
	// Resolve component names / model aliases (e.g. "DHT22", "OLED 0.96") to IDs.
	if pd, ok := byLower["component"]; ok && pd.Kind == "component" {
		if rawVal := strings.TrimSpace(out["component"]); rawVal != "" {
			if id := ComponentIDFromChoice(rawVal); id != "" {
				out["component"] = id
			}
		}
	}
	// Also allow a top-level "component" hint when the LLM used sensor.read etc.
	if _, ok := byLower["component"]; ok {
		if _, done := out["component"]; !done {
			if rawVal := strings.TrimSpace(out["sensor"]); rawVal != "" {
				if id := ComponentIDFromChoice(rawVal); id != "" {
					out["component"] = id
				}
			}
		}
	}
	// Infer module for module.* blocks when the plan spoke in terms of lora.* etc.
	if _, hasModule := byLower["module"]; hasModule {
		cat := ""
		switch {
		case strings.HasPrefix(typeHint, "lorawan"):
			cat = "lorawan"
		case strings.HasPrefix(typeHint, "lora"):
			cat = "lora"
		case strings.HasPrefix(typeHint, "at.wifi") || strings.Contains(strings.ToLower(typeHint), "wifi"):
			cat = "wifi"
		case strings.HasPrefix(typeHint, "g24") || strings.HasPrefix(typeHint, "nrf"):
			cat = "g24"
		case strings.HasPrefix(typeHint, "rf433"):
			cat = "rf433"
		case strings.HasPrefix(typeHint, "uwb"):
			cat = "uwb"
		}
		mod := resolveAIModuleHint(out["module"], cat)
		if mod != "" {
			out["module"] = mod
		}
	}
	return out
}

type aiBlockEntry struct {
	Plan       AIBlockPlan
	OriginalTy string
}

func parseBlockPlans(obj map[string]any) ([]aiBlockEntry, []string, error) {
	var warnings []string
	rawBlocks, ok := obj["blocks"]
	if !ok {
		rawBlocks, ok = obj["components"]
	}
	if !ok {
		return nil, warnings, errors.New("AI 计划缺少 blocks 数组")
	}
	arr, ok := rawBlocks.([]any)
	if !ok {
		return nil, warnings, errors.New("AI 计划的 blocks 不是数组")
	}
	out := []aiBlockEntry{}
	seenTypes := 0
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			if s, ok := item.(string); ok {
				m = map[string]any{"type": s}
			} else {
				continue
			}
		}
		origType := strings.ToLower(strings.TrimSpace(firstAnyString(m, "type", "block", "component", "id")))
		if origType == "" {
			continue
		}
		canonical := origType
		if alias, ok := aiBlockAliases[origType]; ok {
			canonical = alias
		} else {
			// Tolerate underscore / hyphen variants such as gpio_init → gpio.init.
			norm := strings.ReplaceAll(strings.ReplaceAll(origType, "_", "."), "-", ".")
			if alias, ok := aiBlockAliases[norm]; ok {
				canonical = alias
			} else if BlockDefByType(norm) != nil {
				canonical = norm
			}
		}
		if BlockDefByType(canonical) == nil {
			warnings = append(warnings, "AI 返回了不支持的块类型，已跳过："+origType)
			continue
		}
		def := BlockDefByType(canonical)
		paramsRaw := map[string]string{}
		mergeMap := func(mm map[string]any) {
			for k, v := range mm {
				if s := jsonScalarToString(v); s != "" {
					if _, exists := paramsRaw[k]; !exists {
						paramsRaw[k] = s
					}
				}
			}
		}
		if pm, ok := m["params"].(map[string]any); ok {
			mergeMap(pm)
		}
		if cm, ok := m["config"].(map[string]any); ok {
			mergeMap(cm)
		}
		mergeMap(m)
		normalized := normalizeAIPlanParams(def, paramsRaw, origType)
		label := strings.TrimSpace(firstAnyString(m, "label", "name", "title"))
		if len([]rune(label)) > 36 {
			label = string([]rune(label)[:36])
		}
		if label == "" {
			label = def.Name
		}
		seenTypes++
		out = append(out, aiBlockEntry{Plan: AIBlockPlan{Type: canonical, Label: label, Params: normalized}, OriginalTy: origType})
	}
	if len(out) == 0 {
		return nil, warnings, errors.New("AI 计划没有产生任何可用的代码块")
	}
	return out, warnings, nil
}

func firstAnyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s := jsonScalarToString(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func defaultFromPort(def *BlockDef) string {
	if def == nil {
		return "out"
	}
	if len(def.Outputs) == 1 {
		return def.Outputs[0].ID
	}
	switch def.Type {
	case "flow.loop", "flow.for":
		return "body"
	case "flow.if":
		return "true"
	case "flow.switch":
		return "case1"
	}
	if hasPort(def, true, "out") {
		return "out"
	}
	if len(def.Outputs) > 0 {
		return def.Outputs[0].ID
	}
	return "out"
}

func defaultToPort(def *BlockDef) string {
	if def == nil {
		return "in"
	}
	if len(def.Inputs) == 0 {
		return "in"
	}
	return def.Inputs[0].ID
}

// parseAILayout validates an AI JSON plan and turns it into a real Project.
func parseAILayout(raw string, chip *ChipSpec, existing *Project) (*AILayoutResult, error) {
	if chip == nil {
		chip = ChipByName(DefaultChipName)
	}
	obj, err := decodeJSONObject(raw)
	if err != nil {
		return nil, err
	}
	entries, warnings, err := parseBlockPlans(obj)
	if err != nil {
		return nil, err
	}
	planName := strings.ToLower(strings.TrimSpace(firstAnyString(obj, "name")))
	if planName == "" && existing != nil {
		planName = existing.Name
	}
	planName = sanitizeCIdent(planName)
	if planName == "" {
		planName = "ai_layout"
	}
	description := strings.TrimSpace(firstAnyString(obj, "description", "summary"))
	if len([]rune(description)) > 200 {
		description = string([]rune(description)[:200])
	}

	proj := NewProject(planName, chip.Name)
	proj.Description = description
	if existing != nil && strings.EqualFold(existing.Chip, chip.Name) && strings.TrimSpace(existing.BusinessCode) != "" {
		proj.BusinessCode = existing.BusinessCode
	}
	if rc := strings.TrimSpace(firstAnyString(obj, "chip")); rc != "" {
		if rcChip := ChipByName(rc); rcChip != nil && !strings.EqualFold(rcChip.Name, chip.Name) {
			warnings = append(warnings, fmt.Sprintf("AI 返回的 chip 为 %s，与本次目标芯片 %s 不一致，已强制按目标芯片生成", rcChip.Name, chip.Name))
		}
	}
	main := proj.Main()
	created := make([]*Block, len(entries))
	rawIndexToBlock := make([]*Block, len(entries))
	for i, ent := range entries {
		prov := &Block{
			ID: proj.NextBlockID(), Type: ent.Plan.Type, Label: ent.Plan.Label,
			X: float32(90 + (i%4)*280), Y: float32(80 + (i/4)*170), Params: ent.Plan.Params,
		}
		NormalizeBlockParams(prov, chip, proj, main)
		main.Blocks = append(main.Blocks, prov)
		created[i] = prov
		rawIndexToBlock[i] = prov
	}

	// Parse edges.
	edgesRaw, _ := obj["edges"]
	if edgesRaw == nil {
		edgesRaw = obj["links"]
	}
	edgeCount := 0
	if edgeList, ok := edgesRaw.([]any); ok {
		for _, e := range edgeList {
			var fromIdx, toIdx int
			var fromPort, toPort string
			var fromOK, toOK bool
			switch ev := e.(type) {
			case []any:
				if len(ev) >= 2 {
					fromIdx, fromOK = jsonNumberInt(ev[0])
					toIdx, toOK = jsonNumberInt(ev[1])
				}
				if len(ev) >= 3 {
					if s, ok := ev[2].(string); ok {
						fromPort = s
					}
				}
				if len(ev) >= 4 {
					if s, ok := ev[3].(string); ok {
						toPort = s
					}
				}
				// Support [from, fromPort, to] form.
				if len(ev) == 3 {
					if _, ok := ev[1].(string); ok {
						if idx, ok2 := jsonNumberInt(ev[2]); ok2 {
							fromPort = jsonScalarToString(ev[1])
							toIdx = idx
							toOK = true
						}
					}
				}
			case map[string]any:
				fromIdx, fromOK = jsonNumberInt(ev["from"])
				if !fromOK {
					fromIdx, fromOK = jsonNumberInt(ev["source"])
				}
				toIdx, toOK = jsonNumberInt(ev["to"])
				if !toOK {
					toIdx, toOK = jsonNumberInt(ev["target"])
				}
				fromPort = firstAnyString(ev, "fromPort", "from_port", "sourcePort", "source_port", "outPort")
				toPort = firstAnyString(ev, "toPort", "to_port", "targetPort", "target_port", "inPort")
			default:
				continue
			}
			if !fromOK || !toOK || fromIdx == toIdx || fromIdx < 0 || toIdx < 0 || fromIdx >= len(rawIndexToBlock) || toIdx >= len(rawIndexToBlock) {
				if len(edgeList) <= 40 {
					warnings = append(warnings, fmt.Sprintf("已忽略无效连线 [%v, %v]", fromIdx, toIdx))
				}
				continue
			}
			fb, tb := rawIndexToBlock[fromIdx], rawIndexToBlock[toIdx]
			if fb == nil || tb == nil {
				continue
			}
			fdef, tdef := BlockDefByType(fb.Type), BlockDefByType(tb.Type)
			if fromPort == "" {
				fromPort = defaultFromPort(fdef)
			}
			if toPort == "" {
				toPort = defaultToPort(tdef)
			}
			if !hasPort(fdef, true, fromPort) {
				fromPort = defaultFromPort(fdef)
			}
			if !hasPort(tdef, false, toPort) {
				toPort = defaultToPort(tdef)
			}
			if edge := proj.AddEdge(main, fb.ID, fromPort, tb.ID, toPort); edge != nil {
				edgeCount++
			}
		}
	}

	if edgeCount == 0 && len(main.Blocks) > 1 {
		// Stack vertically so an unlinked plan still executes top-to-bottom.
		for i, b := range main.Blocks {
			b.X = 90
			b.Y = float32(70 + i*130)
		}
		warnings = append(warnings, "AI 未提供有效连线，已按块顺序从上到下生成主流程")
	} else {
		proj.AutoLayout(main)
	}

	gen := GenerateProjectForTarget(proj)
	for _, w := range gen.Warnings {
		found := false
		for _, e := range warnings {
			if e == w {
				found = true
				break
			}
		}
		if !found {
			warnings = append(warnings, w)
		}
	}
	summary := fmt.Sprintf("AI 已生成版图：%d 个代码块、%d 条连线（芯片 %s）", len(main.Blocks), edgeCount, chip.Name)
	if planName != "" {
		summary = "「" + planName + "」" + summary
	}
	return &AILayoutResult{
		Project: proj, PlanName: planName, Description: description, Summary: summary,
		Warnings: warnings, BlockCount: len(main.Blocks), EdgeCount: edgeCount,
	}, nil
}
