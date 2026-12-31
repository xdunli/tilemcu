package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ---- Persisted conversational AI model ----

type AIChatOption struct {
	Label       string `json:"label"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

type AIChatCard struct {
	ID          string         `json:"id,omitempty"`
	Title       string         `json:"title,omitempty"`
	Prompt      string         `json:"prompt,omitempty"`
	Options     []AIChatOption `json:"options,omitempty"`
	AllowInput  bool           `json:"allowInput,omitempty"`
	Placeholder string         `json:"placeholder,omitempty"`
}

type AIChatMessage struct {
	ID      string      `json:"id,omitempty"`
	Role    string      `json:"role"` // user / assistant
	Content string      `json:"content"`
	At      string      `json:"at,omitempty"`
	Kind    string      `json:"kind,omitempty"` // text / card / confirm
	Card    *AIChatCard `json:"card,omitempty"`
}

type AIChatPendingOp struct {
	ID           string           `json:"id,omitempty"`
	Kind         string           `json:"kind"`
	Title        string           `json:"title"`
	Summary      string           `json:"summary"`
	ConfirmLabel string           `json:"confirmLabel,omitempty"`
	RoutineID    string           `json:"routineId,omitempty"`
	BlockIDs     []string         `json:"blockIds,omitempty"`
	ChipName     string           `json:"chipName,omitempty"`
	Actions      []map[string]any `json:"actions,omitempty"`
}

type AIChatFlow struct {
	Stage        string           `json:"stage,omitempty"` // chip_family, chip_part, peripheral, interface, content, font, line, confirm
	RawPrompt    string           `json:"rawPrompt,omitempty"`
	Intent       string           `json:"intent,omitempty"`
	Family       string           `json:"family,omitempty"`
	ChipQuery    string           `json:"chipQuery,omitempty"`
	Chip         string           `json:"chip,omitempty"`
	Peripheral   string           `json:"peripheral,omitempty"`
	Interface    string           `json:"interface,omitempty"`
	Content      string           `json:"content,omitempty"`
	ContentAsked bool             `json:"contentAsked,omitempty"`
	Font         string           `json:"font,omitempty"`
	Line         string           `json:"line,omitempty"`
	DelayMS      int              `json:"delayMs,omitempty"`
	Pending      *AIChatPendingOp `json:"pending,omitempty"`
}

type AIChatResult struct {
	Reply           string
	ProjectChanged  bool
	Replaced        bool
	RoutineID       string
	HistoryNodeID   string
	NeedsSave       bool
	RequestSave     bool
	NeedsAISettings bool
	Card            *AIChatCard
	Summary         string
}

// buildAIChatBlockDefs adds the array variable block requested by the
// conversational assistant's loop carousel pattern.
func buildAIChatBlockDefs() []*BlockDef {
	ioIn, ioOut := inOut()
	return []*BlockDef{{
		Type: "var.array", Name: "数组变量", Category: CatTool,
		Description: "定义整型数组变量，例如 {123, 456, 789}；可供 OLED 显示表达式 nums[i] 使用。",
		Inputs:      ioIn, Outputs: ioOut,
		Params: []ParamDef{
			{Key: "name", Label: "数组名", Kind: "text", Default: "nums"},
			{Key: "values", Label: "初值列表", Kind: "text", Default: "{123, 456, 789}", Placeholder: "{123, 456, 789}"},
		},
		CodeTemplate: "int name[] = {123, 456, 789};",
	}}
}

func parseCArrayValues(raw string) ([]string, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "{")
	s = strings.TrimSuffix(s, "}")
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if strings.TrimSpace(s) == "" {
		return nil, false
	}
	parts := regexp.MustCompile(`[,，;；\s]+`).Split(s, -1)
	out := []string{}
	for _, p := range parts {
		p = strings.TrimSpace(strings.Trim(p, `"'`))
		if p == "" {
			continue
		}
		if _, err := parseFloatLoose(p); err == nil {
			out = append(out, p)
		} else if p == "true" || p == "false" {
			out = append(out, p)
		} else {
			out = append(out, cStringLit(p))
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func aiNow() string { return time.Now().Format("15:04:05") }

func aiEnsureFlow(p *Project) *AIChatFlow {
	if p.AIChatFlow == nil {
		p.AIChatFlow = &AIChatFlow{}
	}
	return p.AIChatFlow
}

func aiClearFlow(p *Project) {
	p.AIChatFlow = &AIChatFlow{}
}

func aiAppendMessage(p *Project, role, content, kind string, card *AIChatCard) *AIChatMessage {
	if p == nil {
		return nil
	}
	msg := AIChatMessage{
		ID:      fmt.Sprintf("msg-%d", len(p.AIChat)+1),
		Role:    role,
		Content: content,
		At:      aiNow(),
		Kind:    kind,
		Card:    card,
	}
	if kind == "" {
		kind = "text"
		msg.Kind = kind
	}
	p.AIChat = append(p.AIChat, msg)
	return &p.AIChat[len(p.AIChat)-1]
}

// EnsureAIChatGreeting keeps a stable greeting available without polluting the
// persisted transcript or dirty state.
func AIChatGreeting() string {
	return "你好，直接说需求即可，例如「用 STM32 做 OLED 显示 123」。我会先确认型号与细节，再生成可编辑工程。"
}

func aiChipSummaryLine(p *Project) string {
	if p == nil || strings.TrimSpace(p.Chip) == "" {
		return "未设置"
	}
	if p.Chip != "" && p.Chip != DefaultChipName {
		return p.Chip
	}
	return p.Chip
}

// ---- Chip candidate helpers ----

func ai8051ChipNames() []string {
	names := []string{"STC89C52RC", "STC89C516RD+", "STC12C5A60S2", "STC15W4K32S4", "STC8H8K64U", "STC8051U", "AT89C52"}
	out := []string{}
	seen := map[string]bool{}
	for _, n := range names {
		if c := lookupChip(n); c != nil && !seen[c.Name] {
			seen[c.Name] = true
			out = append(out, c.Name)
		}
	}
	return out
}

func aiChipSearch(family, query string, limit int) []*ChipSpec {
	if limit <= 0 {
		limit = 8
	}
	q := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(query), " ", ""))
	fam := strings.ToUpper(strings.TrimSpace(family))
	out := []*ChipSpec{}
	seen := map[string]bool{}
	add := func(c *ChipSpec) {
		if c == nil || seen[c.Name] {
			return
		}
		seen[c.Name] = true
		out = append(out, c)
	}
	if fam == "8051" {
		if q == "" {
			for _, n := range ai8051ChipNames() {
				add(lookupChip(n))
			}
		} else {
			for _, n := range ai8051ChipNames() {
				if strings.Contains(strings.ToUpper(n), q) || strings.Contains(q, strings.ToUpper(n)) {
					add(lookupChip(n))
				}
			}
		}
	}
	if fam == "STM32" || strings.HasPrefix(q, "STM32") {
		prefix := q
		if prefix != "" && !strings.HasPrefix(prefix, "STM32") {
			prefix = "STM32" + prefix
		}
		if prefix == "STM32" {
			for _, n := range []string{"STM32F103C8T6", "STM32F103C6T6", "STM32F103RCT6", "STM32F103VET6", "STM32F407VET6", "STM32F030F4P6"} {
				add(lookupChip(n))
			}
		}
		// Ensure the classic F103C choices appear first and are never omitted.
		if strings.Contains(prefix, "F103C") {
			for _, n := range []string{"STM32F103C8T6", "STM32F103C6T6", "STM32F103CBT6", "STM32F103CET6", "STM32F103C4T6"} {
				add(lookupChip(n))
			}
		}
		if prefix != "" {
			for _, c := range chipDB {
				if strings.HasPrefix(strings.ToUpper(c.Name), prefix) {
					add(c)
				}
			}
			for i := range catalogEntries {
				name := catalogEntries[i].Name
				if strings.HasPrefix(strings.ToUpper(name), prefix) {
					if c := lookupChip(name); c != nil {
						add(c)
					}
				}
				if len(out) >= limit+12 {
					break
				}
			}
		}
	}
	if fam != "8051" && fam != "STM32" && q != "" {
		for _, c := range chipDB {
			if strings.Contains(strings.ToUpper(c.Name), q) {
				add(c)
			}
		}
		for i := range catalogEntries {
			name := catalogEntries[i].Name
			if strings.Contains(strings.ToUpper(name), q) {
				if c := lookupChip(name); c != nil {
					add(c)
				}
				if len(out) >= limit+12 {
					break
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := aiChipPriority(out[i].Name), aiChipPriority(out[j].Name)
		if pi != pj {
			return pi < pj
		}
		if len(out[i].Name) != len(out[j].Name) {
			return len(out[i].Name) < len(out[j].Name)
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func aiChipPriority(name string) int {
	switch name {
	case "STM32F103C8T6":
		return 0
	case "STM32F103C6T6":
		return 1
	case "STM32F103CBT6":
		return 2
	case "STM32F103CET6":
		return 3
	case "STM32F103C4T6":
		return 4
	case "STC89C52RC":
		return 0
	case "STC89C516RD+":
		return 1
	case "STC8H8K64U":
		return 2
	}
	return 20
}

func aiChipOptionLabel(c *ChipSpec) AIChatOption {
	desc := strings.TrimSpace(strings.Join([]string{c.Vendor, c.Core, c.Package}, " · "))
	if c.FlashKB > 0 {
		desc += fmt.Sprintf(" · Flash %dKB", c.FlashKB)
		if c.RAMKB > 0 {
			desc += fmt.Sprintf(" / RAM %dKB", c.RAMKB)
		}
	}
	return AIChatOption{Label: c.Name, Value: c.Name, Description: desc}
}

func aiChipOptions(chips []*ChipSpec) []AIChatOption {
	opts := make([]AIChatOption, 0, len(chips))
	for _, c := range chips {
		opts = append(opts, aiChipOptionLabel(c))
	}
	return opts
}

// aiParseChipFromText extracts family / partial / exact chip information from
// natural Chinese requests without defaulting generic "STM32" to F103C8T6.
func aiParseChipFromText(text string) (family, partial, exact string) {
	upper := strings.ToUpper(text)
	// Exact aliases first (at their longest spelling).
	for _, alias := range []string{"STM32F103C8T6", "STM32F103C6T6", "STM32F103RCT6", "STM32F103VET6", "STM32F407VET6", "ESP8266EX", "ESP32", "GD32F103C8T6", "STC89C52RC", "STC89C516RD+", "STC8H8K64U", "STC15W4K32S4", "STC12C5A60S2", "AT89C52"} {
		if strings.Contains(upper, alias) {
			if c := lookupChip(alias); c != nil {
				return familyOfChip(upper, c.Name), "", c.Name
			}
		}
	}
	// STM32 full tokens like STM32F103C8T6 or partial STM32F103C.
	reSTM := regexp.MustCompile(`(?i)\bSTM32[A-Z][0-9]{2,3}[A-Z0-9]{2,8}\b`)
	if m := reSTM.FindString(upper); m != "" {
		if c := lookupChip(m); c != nil {
			return "STM32", "", c.Name
		}
		return "STM32", m, ""
	}
	if strings.Contains(upper, "STM32") {
		return "STM32", "", ""
	}
	// 8051 family and vendor prefixes.
	if strings.Contains(upper, "8051") || strings.Contains(upper, "MCS-51") || strings.Contains(upper, "51单片机") || strings.Contains(upper, "STC") || strings.Contains(upper, "AT89") {
		for _, tok := range regexp.MustCompile(`[A-Z0-9+]{4,}`).FindAllString(upper, -1) {
			if c := lookupChip(tok); c != nil {
				return "8051", "", c.Name
			}
		}
		return "8051", "", ""
	}
	// Other concrete families handled by the existing detector.
	for _, fam := range []string{"ESP8266", "ESP32", "GD32", "STM8", "NRF51", "NRF52", "AVR"} {
		if strings.Contains(upper, fam) {
			if c := lookupChip(fam); c != nil {
				return fam, "", c.Name
			}
			if detected := DetectChipFromPrompt(text); detected != nil && !strings.EqualFold(detected.Name, DefaultChipName) {
				return fam, "", detected.Name
			}
			return fam, "", ""
		}
	}
	if detected := DetectChipFromPrompt(text); detected != nil && !strings.EqualFold(detected.Name, DefaultChipName) {
		return familyOfChip(upper, detected.Name), "", detected.Name
	}
	return "", "", ""
}

func familyOfChip(text, chip string) string {
	u := strings.ToUpper(text + " " + chip)
	switch {
	case strings.Contains(u, "STM32"):
		return "STM32"
	case strings.Contains(u, "STC"), strings.Contains(u, "8051"), strings.Contains(u, "AT89"):
		return "8051"
	case strings.Contains(u, "ESP8266"):
		return "ESP8266"
	case strings.Contains(u, "ESP32"):
		return "ESP32"
	case strings.Contains(u, "GD32"):
		return "GD32"
	default:
		return "MCU"
	}
}

// ---- Flow helpers ----

func aiContainsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func aiDetectPeripheral(s string) string {
	low := strings.ToLower(s)
	if aiContainsAny(low, "oled") {
		return "OLED"
	}
	if aiContainsAny(low, "lcd", "液晶") {
		return "LCD"
	}
	if aiContainsAny(low, "串口", "uart", "串行") {
		return "UART"
	}
	if aiContainsAny(low, "显示", "屏幕") {
		return ""
	}
	return ""
}

func aiDetectInterface(s string) string {
	low := strings.ToLower(s)
	if aiContainsAny(low, "i2c", "iic", "i²c") {
		return "I2C"
	}
	if aiContainsAny(low, "spi") {
		return "SPI"
	}
	return ""
}

func aiDetectContent(original string) string {
	// Capture text following "显示" up to punctuation, e.g. "用8051做OLED显示XXX".
	re := regexp.MustCompile(`显示\s*[「“"]?([^，。,.，；;！!\s」”"]+)`)
	m := re.FindStringSubmatch(original)
	if len(m) >= 2 {
		c := strings.TrimSpace(m[1])
		c = strings.Trim(c, `「」“”"'`)
		generic := map[string]bool{"内容": true, "什么": true, "文字": true, "信息": true, "东西": true, "数字": true, "自定义": true, "一下": true}
		if c != "" && !generic[c] && !strings.Contains(c, "第") && c != "时间" {
			return c
		}
	}
	vals := regexp.MustCompile(`(?:显示|内容[是为：:])\s*[「“"]?([^，。,.，；;！!\s」”"]+)`).FindAllStringSubmatch(original, -1)
	for _, m := range vals {
		c := strings.Trim(strings.TrimSpace(m[1]), `「」“”"'`)
		if c != "" && !map[string]bool{"什么": true, "内容": true, "信息": true, "文字": true}[c] {
			return c
		}
	}
	return ""
}

func aiDetectFont(s string) string {
	low := strings.ToLower(strings.ReplaceAll(s, "×", "x"))
	if strings.Contains(low, "8x8") || strings.Contains(low, "8*8") {
		return "8x8"
	}
	if strings.Contains(low, "8x16") || strings.Contains(low, "8*16") {
		return "8x16"
	}
	if strings.Contains(low, "16x16") || strings.Contains(low, "16*16") || strings.Contains(low, "16号") || strings.Contains(low, "大字体") {
		return "16x16"
	}
	return ""
}

func aiDetectLineNumber(s string) string {
	re := regexp.MustCompile(`第\s*([1-8一二三四五六七八])\s*行`)
	if m := re.FindStringSubmatch(s); len(m) >= 2 {
		conv := map[string]string{"一": "1", "二": "2", "三": "3", "四": "4", "五": "5", "六": "6", "七": "7", "八": "8"}
		if v, ok := conv[m[1]]; ok {
			return v
		}
		return m[1]
	}
	re2 := regexp.MustCompile(`行号\s*[:：=]?\s*([1-8])`)
	if m := re2.FindStringSubmatch(s); len(m) >= 2 {
		return m[1]
	}
	return ""
}

func aiDetectDelayMS(s string) int {
	re := regexp.MustCompile(`(?:延时|延迟|delay|等待)\s*([0-9]+(?:\.[0-9]+)?)\s*(ms|毫秒|s|秒)?`)
	m := re.FindStringSubmatch(strings.ToLower(s))
	if len(m) < 2 {
		return 0
	}
	val := 0.0
	fmt.Sscanf(m[1], "%f", &val)
	if len(m) >= 3 && (m[2] == "s" || m[2] == "秒") {
		val *= 1000
	}
	if val <= 0 {
		return 0
	}
	return int(val + 0.5)
}

func aiLineOptions(font string) []AIChatOption {
	rows := 4
	if strings.HasPrefix(font, "8") {
		rows = 8
	}
	out := make([]AIChatOption, 0, rows)
	for i := 1; i <= rows; i++ {
		out = append(out, AIChatOption{Label: fmt.Sprintf("第 %d 行", i), Value: fmt.Sprint(i)})
	}
	return out
}

func aiClearPending(p *Project) {
	if p != nil {
		p.AIChatFlow = &AIChatFlow{}
	}
}

// ---- Public chat entry points ----

func legacyAIChatSend(p *Project, text string) AIChatResult {
	if p == nil {
		return AIChatResult{Reply: "当前没有打开的工程。"}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return AIChatResult{}
	}
	aiAppendMessage(p, "user", text, "text", nil)
	flow := aiEnsureFlow(p)

	// Pending high-risk confirmation: only an explicit card click may execute.
	if flow.Stage == "confirm" && flow.Pending != nil {
		low := strings.ToLower(text)
		if aiContainsAny(low, "取消", "算了", "不生成", "不要生成") {
			aiReply(p, "已取消本次操作，当前工程没有改动。", nil, "text")
			aiClearPending(p)
			return AIChatResult{Reply: "已取消本次操作，当前工程没有改动。"}
		}
		if aiContainsAny(low, "保存") && !aiContainsAny(low, "不保存") {
			reply := "请先保存当前工程，然后点击卡片上的「立即保存当前工程」或确认按钮。"
			aiReply(p, reply, aiReconfirmCard(flow.Pending), "confirm")
			return AIChatResult{Reply: reply, NeedsSave: true, RequestSave: true, Card: aiReconfirmCard(flow.Pending)}
		}
		if aiContainsAny(low, "确认", "确定", "生成", "执行") {
			reply := "这是高危操作，需要你手动点击下方卡片里的确认按钮后才会执行，直接输入不会生效。"
			aiReply(p, reply, aiReconfirmCard(flow.Pending), "confirm")
			return AIChatResult{Reply: reply, NeedsSave: true, Card: aiReconfirmCard(flow.Pending)}
		}
		// Allow a brand-new request to replace the pending operation.
		if aiIsHighLevelRequest(text) {
			aiClearFlow(p)
		} else {
			reply := "当前正在等待你确认高危操作。请点击卡片上的按钮，或回复「取消」放弃。"
			aiReply(p, reply, aiReconfirmCard(flow.Pending), "confirm")
			return AIChatResult{Reply: reply, NeedsSave: true, Card: aiReconfirmCard(flow.Pending)}
		}
	}

	flow = aiEnsureFlow(p)
	if flow.Stage != "" {
		res := aiHandleStageInput(p, flow, text)
		if res.Reply != "" {
			return res
		}
	}
	return aiHandleFreeText(p, text)
}

// AIChatChoose handles clicking a choice on an assistant card.
func legacyAIChatChoose(p *Project, value string) AIChatResult {
	if p == nil {
		return AIChatResult{}
	}
	value = strings.TrimSpace(value)
	flow := aiEnsureFlow(p)
	label := value
	// Look up the visible label on the latest card for readable transcript.
	for i := len(p.AIChat) - 1; i >= 0; i-- {
		if p.AIChat[i].Card != nil {
			for _, opt := range p.AIChat[i].Card.Options {
				if opt.Value == value {
					label = opt.Label
					break
				}
			}
			break
		}
	}
	if label == "" {
		label = value
	}
	aiAppendMessage(p, "user", "点击："+label, "choice", nil)

	if value == "__cancel__" {
		aiClearPending(p)
		reply := "已取消本次操作，当前工程没有改动。"
		aiReply(p, reply, nil, "text")
		return AIChatResult{Reply: reply}
	}
	if value == "__save__" {
		reply := "请先保存当前工程；保存完成后，再点击卡片中的确认按钮继续。"
		card := aiReconfirmCard(flow.Pending)
		aiReply(p, reply, card, "confirm")
		return AIChatResult{Reply: reply, NeedsSave: true, RequestSave: true, Card: card}
	}
	if value == "__confirm__" {
		if flow.Pending == nil {
			reply := "当前没有待确认的操作。"
			aiReply(p, reply, nil, "text")
			return AIChatResult{Reply: reply}
		}
		res := aiExecutePending(p)
		aiClearFlow(p)
		aiReply(p, res.Reply, nil, "action")
		return res
	}
	if flow.Stage == "confirm" {
		reply := "请点击卡片上的确认、保存或取消按钮。"
		card := aiReconfirmCard(flow.Pending)
		aiReply(p, reply, card, "confirm")
		return AIChatResult{Reply: reply, NeedsSave: true, Card: card}
	}
	if flow.Stage != "" {
		return aiHandleStageInput(p, flow, value)
	}
	// No active question: fall through to normal free-text handling.
	return aiHandleFreeText(p, value)
}

func aiReply(p *Project, reply string, card *AIChatCard, kind string) AIChatResult {
	if kind == "" {
		kind = "text"
	}
	if card != nil {
		kind = "card"
		if card.ID == "" {
			card.ID = fmt.Sprintf("card-%d", len(p.AIChat)+1)
		}
	}
	aiAppendMessage(p, "assistant", reply, kind, card)
	return AIChatResult{Reply: reply, Card: card}
}

func aiReconfirmCard(op *AIChatPendingOp) *AIChatCard {
	label := "确认执行"
	if op != nil && strings.TrimSpace(op.ConfirmLabel) != "" {
		label = op.ConfirmLabel
	}
	hasReplace := false
	if op != nil {
		for _, a := range op.Actions {
			if strings.EqualFold(aiChatActionType(aiChatAction(a)), "replace_project") {
				hasReplace = true
				break
			}
		}
	}
	title := "高危操作确认（需要手动点击）"
	if hasReplace {
		title = "确认重建工程（需要手动点击）"
	}
	options := []AIChatOption{{Label: label, Value: "__confirm__"}}
	options = append(options,
		AIChatOption{Label: "立即保存当前工程", Value: "__save__"},
		AIChatOption{Label: "取消", Value: "__cancel__"},
	)
	prompt := "直接输入文字不会执行；请点击下方按钮确认。"
	return &AIChatCard{
		ID: "confirm-" + aiPendingID(op), Title: title,
		Prompt:  prompt,
		Options: options,
	}
}

func aiPendingID(op *AIChatPendingOp) string {
	if op != nil && op.ID != "" {
		return op.ID
	}
	return "pending"
}

func aiIsHighLevelRequest(text string) bool {
	low := strings.ToLower(text)
	if aiContainsAny(low, "轮播", "删除", "删掉", "去掉", "切换芯片", "换芯片", "换单片机", "整合", "整理", "合并", "自动布局") {
		return true
	}
	if aiContainsAny(low, "stm32", "8051", "51单片机", "esp32", "esp8266", "stc", "gd32") && aiContainsAny(low, "用", "做", "生成", "工程", "项目", "显示", "点灯") {
		return true
	}
	return false
}

// ---- Free text intent routing ----

func aiHandleFreeText(p *Project, text string) AIChatResult {
	low := strings.ToLower(text)
	// 1) Carousel / loop_display_numbers pattern.
	if aiContainsAny(low, "轮播") || (aiContainsAny(low, "数组") && aiContainsAny(low, "显示")) || regexp.MustCompile(`\{[^}]*\d[^}]*\}`).MatchString(text) {
		return aiHandleLoopDisplayRequest(p, text)
	}
	// 2) Chip switching.
	if aiContainsAny(low, "切换芯片", "换芯片", "换单片机", "切换芯片", "改成芯片", "换成芯片") || (aiContainsAny(low, "换成", "切换为", "改用") && aiContainsAny(low, "stm32", "8051", "stc", "esp", "gd32", "单片机")) {
		return aiHandleSwitchChipRequest(p, text)
	}
	// 3) Deletion.
	if aiContainsAny(low, "删除", "删掉", "去掉", "清除") && aiContainsAny(low, "块", "子程序", "函数", "oled", "显示", "循环", "延时", "call", "循环") {
		return aiHandleDeleteRequest(p, text)
	}
	// 4) Layout / integrate.
	if aiContainsAny(low, "整合", "整理", "自动布局", "合并布局", "重新布局") {
		SyncProjectHistory(p)
		for _, r := range p.Routines {
			p.AutoLayout(r)
		}
		hid := RecordHistoryNode(p, "ai", "AI 整理布局", text)
		reply := "已重新整理当前工程的全部画布：识别每个循环块的首尾并自动调整方向和闭环路径，避免连线从卡片底部绕行。"
		aiReply(p, reply, nil, "text")
		return AIChatResult{Reply: reply, ProjectChanged: true, HistoryNodeID: hid, RoutineID: p.MainRoutine}
	}
	// 5) Modify content / font / line.
	if aiContainsAny(low, "修改", "改为", "改成", "改成显示", "改成字库", "换行") {
		if res, ok := aiHandleModifyRequest(p, text); ok {
			return res
		}
	}
	// 6) New project request with a chip mention.
	family, partial, exact := aiParseChipFromText(text)
	if (family != "" || exact != "") && aiContainsAny(low, "用", "做", "生成", "工程", "项目", "显示", "点灯", "串口", "oled", "lcd", "驱动") {
		return aiStartNewProject(p, text, family, partial, exact)
	}
	// 7) Add block generic.
	if aiContainsAny(low, "添加", "加一个", "增加", "再加", "新建") {
		if res, ok := aiHandleAddBlockRequest(p, text); ok {
			return res
		}
	}
	// 8) Basic help/greeting.
	if aiContainsAny(low, "你好", "hello", "hi", "帮助", "怎么用", "你是谁") {
		reply := AIChatGreeting()
		aiReply(p, reply, nil, "text")
		return AIChatResult{Reply: reply}
	}
	reply := "我还没有完全理解这条指令。你可以这样说：\n- 「用 STM32 做 OLED 显示 123」（我会追问具体型号、接口、字库和行号）\n- 「用 8051 做 OLED 显示 XXX」\n- 「我要轮播，创建数组{123,456,789}，延时5秒」（创建 loop_display_numbers 子程序并自动接线）\n- 「切换芯片为 STM32F103C8T6」/「删除 OLED 显示块」/「自动布局整理」"
	aiReply(p, reply, nil, "text")
	return AIChatResult{Reply: reply}
}

// ---- Stage input handling ----

func aiStartNewProject(p *Project, raw, family, partial, exact string) AIChatResult {
	flow := &AIChatFlow{RawPrompt: raw, Intent: "new_project", Family: family, ChipQuery: partial, Chip: exact}
	p.AIChatFlow = flow
	if exact == "" {
		if family == "STM32" {
			flow.Stage = "chip_family"
			card := &AIChatCard{
				Title:  "STM32 信息不完整：请选择具体系列",
				Prompt: "STM32 只是芯片家族。请选择系列，或直接输入如 F103C、F103R、F407V，我再给出完整型号（如 STM32F103C8T6 / C6T6）。",
				Options: []AIChatOption{
					{Label: "STM32F103C", Value: "F103C", Description: "F103 系列常见 48 脚，C8T6 / C6T6 等"},
					{Label: "STM32F103R", Value: "F103R", Description: "F103 系列 64 脚"},
					{Label: "STM32F407V", Value: "F407V", Description: "F407 高性能系列"},
					{Label: "STM32F030F", Value: "F030F", Description: "F030 入门系列"},
				},
				AllowInput: true, Placeholder: "例如输入 F103C",
			}
			p.AIChatFlow = flow
			return aiReply(p, "检测到你想用 STM32，但还没有指定完整型号。请先选择系列或回复如「F103C」。", card, "card")
		}
		if family == "8051" {
			flow.Stage = "chip_part"
			chips := aiChipSearch("8051", "", 8)
			card := &AIChatCard{Title: "8051 具体使用哪款芯片？", Prompt: "8051 是内核家族，不同厂商/型号的寄存器与下载方式不同，请选择具体型号，或直接输入完整型号。", Options: aiChipOptions(chips), AllowInput: true, Placeholder: "例如 STC89C52RC"}
			return aiReply(p, "检测到 8051 需求。请选择具体芯片型号（例如 STC89C52RC / STC8H8K64U），我不会擅自改成 STM32。", card, "card")
		}
		cs := aiChipSearch(family, "", 8)
		if len(cs) > 0 {
			flow.Stage = "chip_part"
			card := &AIChatCard{Title: "请选择完整芯片型号", Prompt: "型号还不完整，请从下面选择：", Options: aiChipOptions(cs), AllowInput: true, Placeholder: "输入完整型号"}
			return aiReply(p, "请确认具体芯片型号。", card, "card")
		}
		flow.Stage = "chip_part"
		card := &AIChatCard{Title: "请提供完整芯片型号", Prompt: "请输入完整型号（例如 STM32F103C8T6 / STC89C52RC / ESP8266EX）。", Options: aiChipOptions(aiChipSearch("STM32", "", 6)), AllowInput: true, Placeholder: "完整芯片型号"}
		return aiReply(p, "需要你补充完整芯片型号后才能生成。", card, "card")
	}
	return aiAdvanceAfterChip(p, flow)
}

func aiHandleStageInput(p *Project, flow *AIChatFlow, text string) AIChatResult {
	switch flow.Stage {
	case "chip_family", "chip_part":
		return aiHandleChipStage(p, flow, text)
	default:
		return aiHandleQuestionStage(p, flow, text)
	}
}

func aiHandleChipStage(p *Project, flow *AIChatFlow, text string) AIChatResult {
	raw := strings.TrimSpace(text)
	upper := strings.ToUpper(strings.ReplaceAll(raw, " ", ""))
	// Direct complete part match.
	if c := lookupChip(raw); c != nil {
		return aiFinishChipSelection(p, flow, c.Name)
	}
	// Combined chip query + suffix (e.g. previous F103C + C8T6).
	if flow.ChipQuery != "" && !strings.HasPrefix(upper, "STM32") {
		comb := "STM32" + strings.ToUpper(strings.TrimPrefix(strings.ToUpper(flow.ChipQuery), "STM32")) + upper
		if c := lookupChip(comb); c != nil {
			return aiFinishChipSelection(p, flow, c.Name)
		}
	}
	// A part-family string such as F103C expands to full MCU options.
	filter := ""
	if flow.ChipQuery != "" && flow.Family == "STM32" {
		if strings.HasPrefix(upper, "STM32") {
			flow.ChipQuery = strings.TrimPrefix(upper, "STM32")
		} else if len(upper) <= 6 && regexp.MustCompile(`^[A-Z0-9]+$`).MatchString(upper) && !strings.HasPrefix(upper, "F") {
			filter = upper
		} else {
			flow.ChipQuery = upper
		}
	} else {
		flow.ChipQuery = upper
	}
	fam := flow.Family
	if fam == "" {
		fam = familyOfChip(upper, "")
	}
	chips := aiChipSearch(fam, flow.ChipQuery, 10)
	if filter != "" {
		matched := []*ChipSpec{}
		for _, c := range chips {
			if strings.Contains(strings.ToUpper(c.Name), filter) {
				matched = append(matched, c)
			}
		}
		if len(matched) > 0 {
			chips = matched
		}
	}
	if len(chips) == 0 {
		flow.Stage = "chip_part"
		card := &AIChatCard{Title: "没有找到匹配的芯片型号", Prompt: "请换一个完整型号或关键词重试。", Options: aiChipOptions(aiChipSearch("STM32", "", 6)), AllowInput: true, Placeholder: "例如 STM32F103C8T6"}
		return aiReply(p, "没有在芯片库中找到「"+raw+"」对应的型号，请检查或换一个关键词。", card, "card")
	}
	if len(chips) == 1 {
		return aiFinishChipSelection(p, flow, chips[0].Name)
	}
	// If text exactly matched one option's suffix, prefer that option.
	for _, c := range chips {
		if strings.EqualFold(c.Name, raw) || (strings.HasSuffix(strings.ToUpper(c.Name), upper) && len(upper) >= 3 && fam == "STM32" && strings.HasPrefix(upper, "STM32")) {
			return aiFinishChipSelection(p, flow, c.Name)
		}
	}
	flow.Stage = "chip_part"
	title := "请选择完整芯片型号"
	prompt := "请从下面选择完整型号："
	if flow.Family == "STM32" && flow.ChipQuery != "" {
		title = "选择 STM32" + strings.TrimPrefix(flow.ChipQuery, "STM32") + " 的具体完整型号"
		prompt = "同一个系列有不同 Flash/RAM 和引脚数，请选择完整型号："
	}
	card := &AIChatCard{Title: title, Prompt: prompt, Options: aiChipOptions(chips), AllowInput: true, Placeholder: "也可直接输入完整型号"}
	return aiReply(p, "找到了以下具体型号，请选择完整芯片名称：", card, "card")
}

func aiFinishChipSelection(p *Project, flow *AIChatFlow, chipName string) AIChatResult {
	flow.Chip = chipName
	flow.Stage = ""
	if flow.Intent == "switch_chip" {
		return aiAskSwitchChipConfirm(p, flow, chipName)
	}
	return aiAdvanceAfterChip(p, flow)
}

func aiAskSwitchChipConfirm(p *Project, flow *AIChatFlow, chipName string) AIChatResult {
	chip := lookupChip(chipName)
	if chip == nil {
		reply := "芯片库中没有找到 " + chipName + "。"
		aiReply(p, reply, nil, "text")
		return AIChatResult{Reply: reply}
	}
	summary := fmt.Sprintf("芯片将从 %s 切换为 %s，并重置为该芯片的默认引脚配置。\n⚠ 这是高危操作，请先确认是否需要保存当前工程。", p.Chip, chip.Name)
	op := &AIChatPendingOp{ID: fmt.Sprintf("op-%d", len(p.AIChat)+2), Kind: "switch_chip", Title: "切换芯片", Summary: summary, ConfirmLabel: "确认切换芯片", ChipName: chip.Name}
	flow.Stage = "confirm"
	flow.Pending = op
	flow.Intent = "switch_chip"
	flow.Chip = chip.Name
	p.AIChatFlow = flow
	card := aiReconfirmCard(op)
	card.Prompt = summary + "\n\n请手动点击按钮确认："
	return aiReply(p, summary, card, "confirm")
}

func aiHandleQuestionStage(p *Project, flow *AIChatFlow, text string) AIChatResult {
	raw := strings.TrimSpace(text)
	switch flow.Stage {
	case "peripheral":
		low := strings.ToLower(raw)
		per := ""
		if aiContainsAny(low, "oled") {
			per = "OLED"
		} else if aiContainsAny(low, "lcd", "液晶") {
			per = "LCD"
		} else if aiContainsAny(low, "串口", "uart") {
			per = "UART"
		}
		if per == "" {
			card := &AIChatCard{Title: "请选择外设", Prompt: "请选择显示/输出外设：", Options: []AIChatOption{{Label: "OLED 显示屏", Value: "OLED"}, {Label: "LCD 液晶屏", Value: "LCD"}, {Label: "串口 UART", Value: "UART"}}}
			return aiReply(p, "请选择要使用的显示或输出外设。", card, "card")
		}
		flow.Peripheral = per
		flow.Stage = ""
		return aiAdvanceAfterChip(p, flow)
	case "interface":
		iface := aiDetectInterface(raw)
		if iface == "" {
			card := &AIChatCard{Title: "OLED 使用哪种接口？", Prompt: "请选择 I2C 还是 SPI：", Options: []AIChatOption{{Label: "I2C（4 针，推荐）", Value: "I2C"}, {Label: "SPI（7 针，速度更快）", Value: "SPI"}}}
			return aiReply(p, "请选择 OLED 的通信接口。", card, "card")
		}
		flow.Interface = iface
		flow.Stage = ""
		return aiAdvanceAfterChip(p, flow)
	case "content":
		trimmed := strings.TrimSpace(raw)
		if trimmed == "自定义输入" || trimmed == "自定义输入其他内容" || trimmed == "自定义" {
			suggested := aiDetectContent(flow.RawPrompt)
			card := &AIChatCard{Title: "请输入要显示的内容", Prompt: "在输入框里输入自定义文字或数字，例如 123、XXX、Hello。", Options: []AIChatOption{}, AllowInput: true, Placeholder: "输入显示内容"}
			if suggested != "" {
				card.Options = append(card.Options, AIChatOption{Label: "显示「" + suggested + "」", Value: suggested})
			}
			flow.Stage = "content"
			return aiReply(p, "请直接输入要显示的内容。", card, "card")
		}
		// Tolerate typed option labels like 显示「XXX」.
		if strings.HasPrefix(trimmed, "显示「") && strings.HasSuffix(trimmed, "」") {
			trimmed = strings.TrimSuffix(strings.TrimPrefix(trimmed, "显示「"), "」")
		}
		if trimmed == "" {
			trimmed = aiDetectContent(flow.RawPrompt)
		}
		flow.Content = trimmed
		flow.ContentAsked = true
		flow.Stage = ""
		return aiAdvanceAfterChip(p, flow)
	case "font":
		f := aiDetectFont(raw)
		if f == "" {
			card := &AIChatCard{Title: "请选择字库大小", Prompt: "中文字库自动生成：8x8 紧凑、16x16 清晰，选择哪种？", Options: []AIChatOption{{Label: "8x8 字库（紧凑小字，中文可能看不清）", Value: "8x8"}, {Label: "16x16 字库（清晰，中英文）", Value: "16x16"}}, AllowInput: true, Placeholder: "输入 8x8 或 16x16"}
			return aiReply(p, "请选择字库尺寸。", card, "card")
		}
		flow.Font = f
		flow.Stage = ""
		return aiAdvanceAfterChip(p, flow)
	case "line":
		n := ""
		lineStr := aiDetectLineNumber(raw)
		if lineStr != "" {
			n = lineStr
		} else if regexp.MustCompile(`^[1-8]$`).MatchString(raw) {
			n = raw
		}
		if n == "" {
			card := &AIChatCard{Title: "显示在第几行？", Prompt: "请选择 OLED 显示行号：", Options: aiLineOptions(flow.Font), AllowInput: true, Placeholder: "输入 1-8"}
			return aiReply(p, "请选择显示行号。", card, "card")
		}
		flow.Line = n
		flow.Stage = ""
		return aiAdvanceAfterChip(p, flow)
	}
	return AIChatResult{}
}

func aiAdvanceAfterChip(p *Project, flow *AIChatFlow) AIChatResult {
	// Determine the peripheral from the original prompt when possible.
	if flow.Peripheral == "" {
		flow.Peripheral = aiDetectPeripheral(flow.RawPrompt)
		if flow.Peripheral == "" {
			flow.Stage = "peripheral"
			card := &AIChatCard{Title: "要用什么外设？", Prompt: "请选择显示或输出外设：", Options: []AIChatOption{{Label: "OLED 显示屏", Value: "OLED"}, {Label: "LCD 液晶屏", Value: "LCD"}, {Label: "串口 UART", Value: "UART"}}}
			p.AIChatFlow = flow
			return aiReply(p, fmt.Sprintf("已确定芯片：%s。接下来要使用什么外设？", flow.Chip), card, "card")
		}
	}
	if flow.Peripheral == "OLED" {
		if flow.Interface == "" {
			flow.Interface = aiDetectInterface(flow.RawPrompt)
		}
		if flow.Interface == "" {
			flow.Stage = "interface"
			card := &AIChatCard{Title: "OLED 使用 SPI 还是 I2C？", Prompt: "请选择接口类型：", Options: []AIChatOption{{Label: "I2C（推荐，接线少）", Value: "I2C"}, {Label: "SPI（刷新快）", Value: "SPI"}}}
			p.AIChatFlow = flow
			return aiReply(p, fmt.Sprintf("芯片 %s 的 OLED 使用 SPI 还是 I2C？", flow.Chip), card, "card")
		}
		if !flow.ContentAsked {
			flow.ContentAsked = true
			flow.Stage = "content"
			suggested := flow.Content
			if suggested == "" {
				suggested = aiDetectContent(flow.RawPrompt)
			}
			opts := []AIChatOption{}
			if suggested != "" {
				opts = append(opts, AIChatOption{Label: "显示「" + suggested + "」", Value: suggested})
				opts = append(opts, AIChatOption{Label: "自定义输入其他内容", Value: "自定义输入", Description: "在输入框里告诉我具体要显示什么"})
			} else {
				opts = append(opts, AIChatOption{Label: "显示 123", Value: "123"}, AIChatOption{Label: "显示 Hello", Value: "Hello"}, AIChatOption{Label: "自定义输入", Value: "自定义输入"})
			}
			card := &AIChatCard{Title: "OLED 要显示什么内容？", Prompt: "选择建议内容，或直接在输入框输入自定义文字 / 数字。", Options: opts, AllowInput: true, Placeholder: "例如 123 / XXX / 温度：25℃"}
			p.AIChatFlow = flow
			return aiReply(p, "OLED 要显示什么内容？（可点击选项，也可直接输入，例如 123）", card, "card")
		}
		if flow.Content == "" {
			flow.Content = aiDetectContent(flow.RawPrompt)
		}
		if flow.Font == "" {
			flow.Font = aiDetectFont(flow.RawPrompt)
		}
		if flow.Font == "" {
			flow.Stage = "font"
			card := &AIChatCard{Title: "选择点阵字库", Prompt: "会自动导入生成中英文字库，选择 8x8 还是 16x16？（8x8 显示中文可能看不清，建议 16x16）", Options: []AIChatOption{{Label: "16x16 字库（清晰）", Value: "16x16"}, {Label: "8x8 字库（紧凑，中文可能看不清）", Value: "8x8"}}}
			p.AIChatFlow = flow
			return aiReply(p, "请选择 8x8 还是 16x16 字库。", card, "card")
		}
		if flow.Line == "" {
			flow.Line = aiDetectLineNumber(flow.RawPrompt)
		}
		if flow.Line == "" {
			flow.Stage = "line"
			card := &AIChatCard{Title: "显示在第几行？", Prompt: "选择 OLED 的行号：", Options: aiLineOptions(flow.Font), AllowInput: true, Placeholder: "输入 1-8"}
			p.AIChatFlow = flow
			return aiReply(p, "请选择要显示在第几行。", card, "card")
		}
		return aiAskGenerateConfirm(p, flow, "generate_oled_project", "生成 OLED 工程")
	}
	if flow.Peripheral == "UART" || flow.Peripheral == "LCD" {
		if !flow.ContentAsked {
			flow.ContentAsked = true
			flow.Stage = "content"
			card := &AIChatCard{Title: "要发送 / 显示什么内容？", Prompt: "输入内容，或选择示例：", Options: []AIChatOption{{Label: "Hello", Value: "Hello"}, {Label: "123", Value: "123"}}, AllowInput: true, Placeholder: "输入文字或数字"}
			p.AIChatFlow = flow
			return aiReply(p, "请告诉我要输出或显示的内容。", card, "card")
		}
		if flow.Content == "" {
			flow.Content = aiDetectContent(flow.RawPrompt)
			if flow.Content == "" {
				flow.Content = "Hello"
			}
		}
		return aiAskGenerateConfirm(p, flow, "generate_simple_project", flow.Peripheral+" 工程")
	}
	flow.Stage = "peripheral"
	card := &AIChatCard{Title: "请选择外设", Prompt: "请选择显示/输出外设：", Options: []AIChatOption{{Label: "OLED 显示屏", Value: "OLED"}, {Label: "LCD 液晶屏", Value: "LCD"}, {Label: "串口 UART", Value: "UART"}}}
	p.AIChatFlow = flow
	return aiReply(p, "请选择外设。", card, "card")
}

func aiAskGenerateConfirm(p *Project, flow *AIChatFlow, kind, title string) AIChatResult {
	summary := fmt.Sprintf("芯片：%s\n外设：%s", flow.Chip, flow.Peripheral)
	if flow.Peripheral == "OLED" {
		summary += fmt.Sprintf("\n接口：%s%s\n显示内容：%s\n字库：%s\n显示行号：第 %s 行\n自动字库：中英文 %s", flow.Interface, aiBusName(flow.Interface), flow.Content, flow.Font, flow.Line, flow.Font)
	} else {
		summary += fmt.Sprintf("\n输出内容：%s", flow.Content)
	}
	if p != nil && p.Chip != "" && !strings.EqualFold(p.Chip, flow.Chip) {
		summary += fmt.Sprintf("\n芯片切换：%s → %s", p.Chip, flow.Chip)
	}
	summary += "\n⚠ 将新建并替换当前工程画布。当前工程如果有未保存修改，请先点击「立即保存当前工程」或先保存工程文件。"
	flow.Stage = "confirm"
	op := &AIChatPendingOp{
		ID: fmt.Sprintf("op-%d", len(p.AIChat)+1), Kind: kind, Title: title,
		Summary: summary, ConfirmLabel: "确认生成工程", ChipName: flow.Chip,
	}
	flow.Pending = op
	p.AIChatFlow = flow
	card := &AIChatCard{
		ID: "confirm-" + op.ID, Title: "确认生成（高危操作：替换当前工程）",
		Prompt:  summary + "\n\n请手动点击按钮确认，直接回复文字不会执行：",
		Options: []AIChatOption{{Label: "确认生成工程", Value: "__confirm__"}, {Label: "立即保存当前工程", Value: "__save__"}, {Label: "取消", Value: "__cancel__"}},
	}
	return aiReply(p, "信息已收集完整。生成前需要你确认：\n"+summary, card, "confirm")
}

func aiBusName(iface string) string {
	if strings.EqualFold(iface, "SPI") {
		return "（SPI1，CS=PA4 / SCK=PA5 / MISO=PA6 / MOSI=PA7）"
	}
	if strings.EqualFold(iface, "I2C") {
		return "（I2C1，SCL=PB6 / SDA=PB7，地址 0x3C）"
	}
	return ""
}

// ---- Execution of pending high-risk operations ----

func aiExecutePending(p *Project) AIChatResult {
	flow := p.AIChatFlow
	if flow == nil || flow.Pending == nil {
		return AIChatResult{Reply: "当前没有待确认的操作。"}
	}
	op := flow.Pending
	switch op.Kind {
	case "generate_oled_project":
		return aiExecuteGenerateProject(p, flow, true)
	case "generate_simple_project":
		return aiExecuteGenerateProject(p, flow, false)
	case "switch_chip":
		SyncProjectHistory(p)
		chip := lookupChip(op.ChipName)
		if chip == nil {
			return AIChatResult{Reply: "找不到芯片 " + op.ChipName + "，操作已取消。"}
		}
		old := p.Chip
		p.Chip = chip.Name
		p.Name = strings.ToLower(strings.ReplaceAll(chip.Name, "+", "_")) + "_project"
		p.Settings = DefaultProjectSettings(chip.Name)
		hid := RecordHistoryNode(p, "ai", "AI 切换芯片："+old+" → "+chip.Name, op.Summary)
		reply := fmt.Sprintf("已将工程芯片从 %s 切换为 %s，并更新了引脚与时钟默认配置。", old, chip.Name)
		return AIChatResult{Reply: reply, ProjectChanged: true, HistoryNodeID: hid, RoutineID: p.MainRoutine, Summary: reply}
	case "delete_blocks":
		return aiExecuteDeleteBlocks(p, op)
	case "delete_routine":
		return aiExecuteDeleteRoutine(p, op)
	}
	return AIChatResult{Reply: "未知的待确认操作，已取消。"}
}

func aiPreserveChatAndApply(p *Project, candidate *Project) string {
	oldHistory := p.History
	oldChat := p.AIChat
	oldFlow := p.AIChatFlow
	oldExport := p.ExportDir
	existed := p != nil
	_ = existed
	// Finalize previous history before replacing project content.
	SyncProjectHistory(p)
	*p = *candidate
	p.History = oldHistory
	p.AIChat = oldChat
	p.AIChatFlow = oldFlow
	// Export memory belongs to the previous project; only carry it when the
	// chip and project name stay the same.
	if candidate.Name == "" {
		p.ExportDir = oldExport
	}
	EnsureProjectHistory(p)
	return ""
}

func aiExecuteGenerateProject(p *Project, flow *AIChatFlow, oled bool) AIChatResult {
	candidate := aiBuildProjectFromFlow(p, flow, oled)
	if candidate == nil {
		return AIChatResult{Reply: "生成失败：芯片型号无效。"}
	}
	SyncProjectHistory(p)
	backupID := ""
	if p.History != nil {
		backupID = p.History.Current
	}
	oldHistory, oldChat := p.History, p.AIChat
	*p = *candidate
	p.History = oldHistory
	p.AIChat = oldChat
	EnsureProjectHistory(p)
	label := "AI 生成工程：" + p.Name
	detail := fmt.Sprintf("%s / %s / %s", flow.Chip, flow.Peripheral, flow.Content)
	hid := RecordHistoryNode(p, "ai", label, detail)
	var reply string
	if oled {
		reply = fmt.Sprintf("已生成 %s 的 %s OLED 工程：显示内容「%s」，%s 字库，第 %s 行，接口 %s%s。已自动生成并导入中英文点阵字库（8x8 / 16x16），可在右侧属性面板继续修改或直接导出。", flow.Chip, flow.Interface, flow.Content, flow.Font, flow.Line, flow.Interface, aiBusName(flow.Interface))
		if flow.Font == "8x8" && oledTextContainsCJK(flow.Content) {
			reply += "\n\n提示：8x8 字库显示中文时笔画过密，实际屏幕上可能看不清，建议改用 16x16 字库。"
		}
	} else {
		reply = fmt.Sprintf("已生成 %s 的 %s 工程，输出内容「%s」。", flow.Chip, flow.Peripheral, flow.Content)
	}
	if backupID != "" {
		reply += "\n\n已自动保留替换前快照（操作历史节点 " + backupID + "），可在「操作历史」中恢复。"
	}
	return AIChatResult{Reply: reply, ProjectChanged: true, Replaced: true, HistoryNodeID: hid, RoutineID: p.MainRoutine, Summary: reply}
}

func aiBlockLabelForType(t string) string {
	if d := BlockDefByType(t); d != nil {
		return d.Name
	}
	return t
}

func aiBuildProjectFromFlow(old *Project, flow *AIChatFlow, oled bool) *Project {
	chip := lookupChip(flow.Chip)
	if chip == nil {
		return nil
	}
	if oled {
		flow.Peripheral = "OLED"
		if flow.Interface == "" {
			flow.Interface = "I2C"
		}
		if flow.Font == "" {
			flow.Font = "16x16"
		}
		if flow.Line == "" {
			flow.Line = "1"
		}
		if flow.Content == "" {
			flow.Content = "123"
		}
	}
	name := "ai_" + sanitizeCIdent(strings.ToLower(flow.Peripheral)) + "_" + sanitizeCIdent(strings.ToLower(chip.Name))
	np := NewProject(name, chip.Name)
	np.Description = fmt.Sprintf("由对话式 AI 助手生成：%s %s", chip.Name, flow.Peripheral)
	main := np.Main()
	var initID, showID, actionID string
	bus := "I2C1"
	iface := "I2C"
	if flow.Peripheral == "OLED" {
		if strings.EqualFold(flow.Interface, "SPI") {
			bus = "SPI1"
			iface = "SPI"
		}
		initB := np.AddBlock(main, "oled.init", 80, 120)
		initB.Label = "OLED 初始化（" + iface + "）"
		initB.Params["interface"] = iface
		initB.Params["bus"] = bus
		initB.Params["address"] = "0x3C"
		initB.Params["driver"] = "SSD1306"
		initB.Params["width"] = "128"
		initB.Params["height"] = "64"
		initID = initB.ID
		fontB := np.AddBlock(main, "oled.font_ascii", 240, 120)
		fontB.Label = "导入全部 ASCII 字库"
		showB := np.AddBlock(main, "oled.show", 400, 120)
		showB.Label = "OLED 显示：" + flow.Content
		showB.Params["text"] = flow.Content
		showB.Params["mode"] = "文本"
		showB.Params["font"] = flow.Font
		showB.Params["line"] = flow.Line
		showB.Params["col"] = "0"
		showID = showB.ID
		np.AddEdge(main, initID, "out", fontB.ID, "in")
		np.AddEdge(main, fontB.ID, "out", showID, "in")
	} else if flow.Peripheral == "UART" {
		initB := np.AddBlock(main, "uart.init", 80, 120)
		initB.Label = "串口初始化"
		if _, ok := initB.Params["instance"]; ok {
			initB.Params["instance"] = "USART1"
		}
		initID = initB.ID
		sendB := np.AddBlock(main, "uart.send", 400, 120)
		sendB.Label = "串口发送：" + flow.Content
		sendB.Params["instance"] = "USART1"
		sendB.Params["data"] = flow.Content
		actionID = sendB.ID
		np.AddEdge(main, initID, "out", actionID, "in")
	} else {
		initB := np.AddBlock(main, "oled.init", 80, 120)
		initB.Label = "屏幕初始化"
		initID = initB.ID
		fontB := np.AddBlock(main, "oled.font_ascii", 240, 120)
		fontB.Label = "导入全部 ASCII 字库"
		showB := np.AddBlock(main, "oled.show", 400, 120)
		showB.Label = "显示：" + flow.Content
		showB.Params["text"] = flow.Content
		showB.Params["mode"] = "文本"
		showB.Params["font"] = "16x16"
		showB.Params["line"] = "1"
		actionID = showB.ID
		np.AddEdge(main, initID, "out", fontB.ID, "in")
		np.AddEdge(main, fontB.ID, "out", actionID, "in")
	}
	np.AutoLayout(main)
	return np
}

func aiExecuteDeleteBlocks(p *Project, op *AIChatPendingOp) AIChatResult {
	r := p.RoutineByID(op.RoutineID)
	if r == nil {
		r = p.Main()
	}
	remove := map[string]bool{}
	for _, id := range op.BlockIDs {
		remove[id] = true
	}
	SyncProjectHistory(p)
	kept := make([]*Block, 0, len(r.Blocks))
	for _, b := range r.Blocks {
		if !remove[b.ID] {
			kept = append(kept, b)
		}
	}
	r.Blocks = kept
	edges := make([]Edge, 0, len(r.Edges))
	for _, e := range r.Edges {
		if !remove[e.From] && !remove[e.To] {
			edges = append(edges, e)
		}
	}
	r.Edges = edges
	hid := RecordHistoryNode(p, "ai", "AI 删除块："+op.Title, op.Summary)
	reply := "已删除 " + op.Title + "，相关连线一并清理。"
	return AIChatResult{Reply: reply, ProjectChanged: true, HistoryNodeID: hid, RoutineID: r.ID, Summary: reply}
}

func aiExecuteDeleteRoutine(p *Project, op *AIChatPendingOp) AIChatResult {
	SyncProjectHistory(p)
	if !p.RemoveRoutine(op.RoutineID) {
		reply := "无法删除主程序，已取消。"
		return AIChatResult{Reply: reply}
	}
	hid := RecordHistoryNode(p, "ai", "AI 删除子程序："+op.Title, op.Summary)
	reply := "已删除子程序 " + op.Title + "，并清理了所有调用点。"
	return AIChatResult{Reply: reply, ProjectChanged: true, HistoryNodeID: hid, RoutineID: p.MainRoutine, Summary: reply}
}

// ---- Switch / delete / modify / add handlers ----

func aiHandleSwitchChipRequest(p *Project, text string) AIChatResult {
	family, partial, exact := aiParseChipFromText(text)
	if exact == "" {
		if family == "" {
			reply := "请告诉我具体芯片型号，例如「切换芯片为 STM32F103C8T6」或「用 8051 的 STC89C52RC」。"
			aiReply(p, reply, nil, "text")
			return AIChatResult{Reply: reply}
		}
		cs := aiChipSearch(family, partial, 8)
		if len(cs) == 0 {
			cs = aiChipSearch(family, "", 8)
		}
		p.AIChatFlow = &AIChatFlow{Stage: "chip_part", RawPrompt: text, Intent: "switch_chip", Family: family, ChipQuery: partial}
		card := &AIChatCard{Title: "切换芯片：请先选择具体完整型号", Prompt: "不同具体型号的 Flash/RAM/引脚不同，请选择完整型号：", Options: aiChipOptions(cs), AllowInput: true, Placeholder: "完整芯片型号"}
		return aiReply(p, "切换芯片前需要先确认具体完整型号。", card, "card")
	}
	chip := lookupChip(exact)
	if chip == nil {
		reply := "芯片库中没有找到 " + exact + "。"
		aiReply(p, reply, nil, "text")
		return AIChatResult{Reply: reply}
	}
	flow := &AIChatFlow{Stage: "confirm", RawPrompt: text, Intent: "switch_chip", Family: family, Chip: chip.Name}
	return aiAskSwitchChipConfirm(p, flow, chip.Name)
}

func aiHandleDeleteRequest(p *Project, text string) AIChatResult {
	low := strings.ToLower(text)
	// Routine deletion first.
	for _, r := range p.Routines {
		if r.ID == p.MainRoutine {
			continue
		}
		if strings.Contains(low, strings.ToLower(r.Name)) || strings.Contains(low, strings.ToLower(r.ID)) {
			op := &AIChatPendingOp{ID: fmt.Sprintf("op-%d", len(p.AIChat)+1), Kind: "delete_routine", Title: r.Name, RoutineID: r.ID, Summary: "将删除子程序 " + r.Name + " 并清理所有调用点，可通过历史回退恢复。", ConfirmLabel: "确认删除子程序"}
			p.AIChatFlow = &AIChatFlow{Stage: "confirm", Pending: op}
			card := aiReconfirmCard(op)
			card.Prompt = op.Summary + "\n\n请手动点击按钮确认："
			return aiReply(p, "删除子程序是高危操作，请确认：", card, "confirm")
		}
	}
	r := p.Main()
	if cur := p.RoutineByID(p.Chip); cur != nil {
		_ = cur
	}
	// Find matching blocks across current routine (default main).
	targets := []*Block{}
	for _, b := range r.Blocks {
		lbl := strings.ToLower(b.Label + " " + aiBlockLabelForType(b.Type) + " " + b.Params["text"] + " " + b.Params["channel"])
		if strings.Contains(low, "oled") && (b.Type == "oled.show" || b.Type == "oled.clear" || blockIsOLEDComponent(b)) {
			targets = append(targets, b)
			continue
		}
		if aiContainsAny(low, "延时") && b.Type == "flow.delay" {
			targets = append(targets, b)
			continue
		}
		if aiContainsAny(low, "循环") && b.Type == "flow.loop" {
			targets = append(targets, b)
			continue
		}
		if len(b.Label) > 0 && strings.Contains(low, strings.ToLower(b.Label)) {
			targets = append(targets, b)
		}
		_ = lbl
	}
	if len(targets) == 0 {
		// Delete the last block on canvas if user only says "删除最后一个块".
		if aiContainsAny(low, "最后", "末尾") && len(r.Blocks) > 0 {
			targets = append(targets, r.Blocks[len(r.Blocks)-1])
		}
	}
	if len(targets) == 0 {
		reply := "没有找到要删除的块或子程序。请说明具体名称，例如「删除 OLED 显示块」或「删除子程序 loop_display_numbers」。"
		aiReply(p, reply, nil, "text")
		return AIChatResult{Reply: reply}
	}
	ids := []string{}
	names := []string{}
	for _, b := range targets {
		ids = append(ids, b.ID)
		names = append(names, b.Label)
	}
	op := &AIChatPendingOp{ID: fmt.Sprintf("op-%d", len(p.AIChat)+1), Kind: "delete_blocks", Title: strings.Join(names, "、"), RoutineID: r.ID, BlockIDs: ids, Summary: "将删除以下块并移除相关连线：" + strings.Join(names, "、") + "。删除后可通过设置中的历史记录回退。", ConfirmLabel: "确认删除"}
	p.AIChatFlow = &AIChatFlow{Stage: "confirm", Pending: op}
	card := aiReconfirmCard(op)
	card.Prompt = op.Summary + "\n\n请手动点击按钮确认："
	return aiReply(p, "删除块是高危操作，请确认：", card, "confirm")
}

func aiHandleModifyRequest(p *Project, text string) (AIChatResult, bool) {
	// Find target OLED show block (prefer last show, else main first).
	var target *Block
	var targetRoutine *Routine
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if oledEffectiveShowBlock(b) != nil {
				target = b
				targetRoutine = r
			}
		}
	}
	if target == nil {
		return AIChatResult{}, false
	}
	SyncProjectHistory(p)
	changed := false
	changes := []string{}
	if f := aiDetectFont(text); f != "" {
		target.Params["font"] = f
		changes = append(changes, "字库="+f)
		changed = true
	}
	if n := aiDetectLineNumber(text); n != "" {
		target.Params["line"] = n
		changes = append(changes, "行号=第 "+n+" 行")
		changed = true
	}
	if iface := aiDetectInterface(text); iface != "" {
		for _, r := range p.Routines {
			for _, b := range r.Blocks {
				if oledEffectiveInitBlock(b) != nil {
					b.Params["interface"] = iface
					if strings.EqualFold(iface, "SPI") {
						b.Params["bus"] = "SPI1"
					} else {
						b.Params["bus"] = "I2C1"
					}
				}
			}
		}
		changes = append(changes, "接口="+iface)
		changed = true
	}
	// Content replacements: "改为 XXX", "改成显示 XXX".
	re := regexp.MustCompile(`(?:改为|改成|修改为|内容换成|显示的内容改为)\s*[「“"]?([^，。,.，；;！!\s」”"]+)`)
	if m := re.FindStringSubmatch(text); len(m) >= 2 {
		newContent := strings.Trim(strings.TrimSpace(m[1]), `「」“”"'`)
		newContent = strings.TrimPrefix(newContent, "显示")
		newContent = strings.TrimSpace(newContent)
		if aiDetectFont(newContent) == "" && aiDetectInterface(newContent) == "" && !strings.Contains(newContent, "字库") && !strings.Contains(newContent, "行") && aiDetectLineNumber(text) == "" {
			target.Params["text"] = newContent
			target.Params["value"] = newContent
			target.Label = "OLED 显示：" + newContent
			changes = append(changes, "内容="+newContent)
			changed = true
		}
	}
	if !changed {
		return AIChatResult{}, false
	}
	hid := RecordHistoryNode(p, "ai", "AI 修改 OLED 显示", strings.Join(changes, "，"))
	reply := "已修改 OLED 显示块：" + strings.Join(changes, "，") + "。"
	return AIChatResult{Reply: reply, ProjectChanged: true, HistoryNodeID: hid, RoutineID: targetRoutine.ID, Summary: reply}, true
}

func aiHandleAddBlockRequest(p *Project, text string) (AIChatResult, bool) {
	low := strings.ToLower(text)
	r := p.Main()
	SyncProjectHistory(p)
	var added *Block
	if aiContainsAny(low, "延时", "delay") {
		ms := aiDetectDelayMS(text)
		if ms <= 0 {
			ms = 500
		}
		added = p.AddBlock(r, "flow.delay", 0, 0)
		added.Label = fmt.Sprintf("延时 %dms", ms)
		added.Params["ms"] = fmt.Sprint(ms)
	} else if aiContainsAny(low, "oled") && aiContainsAny(low, "显示", "显示块") {
		content := aiDetectContent(text)
		if content == "" {
			content = "Hello"
		}
		added = p.AddBlock(r, "oled.show", 0, 0)
		added.Label = "OLED 显示：" + content
		added.Params["text"] = content
		added.Params["mode"] = "文本"
		added.Params["font"] = "16x16"
		added.Params["line"] = "1"
	} else {
		return AIChatResult{}, false
	}
	// Append after last block on the main chain when possible.
	aiAppendBlockAfterLast(p, r, added)
	p.AutoLayout(r)
	hid := RecordHistoryNode(p, "ai", "AI 添加块："+added.Label, text)
	reply := "已在主程序添加「" + added.Label + "」并自动连接。"
	return AIChatResult{Reply: reply, ProjectChanged: true, HistoryNodeID: hid, RoutineID: r.ID, Summary: reply}, true
}

func aiAppendBlockAfterLast(p *Project, r *Routine, b *Block) {
	if p == nil || r == nil || b == nil {
		return
	}
	incoming := map[string]bool{}
	for _, e := range r.Edges {
		incoming[e.To] = true
	}
	var tail *Block
	for _, cand := range r.Blocks {
		if cand.ID == b.ID || incoming[cand.ID] {
			continue
		}
		if def := BlockDefByType(cand.Type); def != nil && hasPort(def, true, "out") {
			tail = cand
		}
	}
	if tail != nil {
		p.AddEdge(r, tail.ID, "out", b.ID, "in")
	}
}

// ---- Carousel loop_display_numbers generator ----

func aiParseArrayValues(text string) []string {
	re := regexp.MustCompile(`[\{｛]([^{}｛｝]+)[\}｝]`)
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return nil
	}
	parts := regexp.MustCompile(`[,，;；\s]+`).Split(strings.TrimSpace(m[1]), -1)
	out := []string{}
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), `"'「」`)
		if p == "" {
			continue
		}
		// Keep numeric values; otherwise keep literal text values.
		if _, err := parseFloatLoose(p); err == nil {
			out = append(out, p)
		} else {
			out = append(out, p)
		}
	}
	return out
}

// CreateLoopDisplayNumbersRoutine builds the traced loop_display_numbers
// subroutine requested by the user: array variable, index i, while loop,
// OLED show nums[i], delay, i += 2, and if (i > 2) i -= 3.
func CreateLoopDisplayNumbersRoutine(p *Project, values []string, delayMS int, font, line string) *Routine {
	if p == nil {
		return nil
	}
	if len(values) == 0 {
		values = []string{"123", "456", "789"}
	}
	if delayMS <= 0 {
		delayMS = 5000
	}
	if font == "" {
		font = "16x16"
	}
	if line == "" {
		line = "1"
	}
	// Reuse existing routine with the same name, otherwise create it.
	r := p.RoutineByName("loop_display_numbers")
	if r == nil {
		r = p.AddRoutine("loop_display_numbers")
	}
	r.Name = "loop_display_numbers"
	r.Blocks = []*Block{}
	r.Edges = []Edge{}
	r.Signature = "void loop_display_numbers(void)"

	arr := p.AddBlock(r, "var.array", 0, 0)
	arr.Label = "数组变量 nums"
	arr.Params["name"] = "nums"
	arr.Params["values"] = "{" + strings.Join(values, ", ") + "}"

	setI := p.AddBlock(r, "flow.set", 0, 0)
	setI.Label = "设置变量 i = 0"
	setI.Params["variable"] = "i"
	setI.Params["value"] = "0"

	loop := p.AddBlock(r, "flow.loop", 0, 0)
	loop.Label = "轮播循环（while）"
	loop.Params["condition"] = "1"

	show := p.AddBlock(r, "oled.show", 0, 0)
	show.Label = "OLED 显示 nums[i]"
	show.Params["text"] = "nums[i]"
	show.Params["mode"] = "数字"
	show.Params["font"] = font
	show.Params["line"] = line
	show.Params["col"] = "0"

	delay := p.AddBlock(r, "flow.delay", 0, 0)
	delay.Label = fmt.Sprintf("延时 %dms", delayMS)
	delay.Params["ms"] = fmt.Sprint(delayMS)

	stepCode, condText, fixCode := "i += 2;", "i > 2", "i -= 3;"
	if n := len(values); n != 3 {
		// 三个数时按用户要求用 +2 / >2 时 -3 得到 0→2→1 的轮播顺序；
		// 其他长度改用顺序推进模 n，避免偶数长度漏项。
		if n <= 0 {
			n = 1
		}
		stepCode = "i += 1;"
		condText = fmt.Sprintf("i >= %d", n)
		fixCode = fmt.Sprintf("i -= %d;", n)
	}
	step := p.AddBlock(r, "code.custom", 0, 0)
	step.Label = "自定义 C：" + stepCode
	step.Params["code"] = stepCode

	cond := p.AddBlock(r, "flow.if", 0, 0)
	cond.Label = "如果 " + condText
	cond.Params["condition"] = condText

	fix := p.AddBlock(r, "code.custom", 0, 0)
	fix.Label = "自定义 C：" + fixCode
	fix.Params["code"] = fixCode

	p.AddEdge(r, arr.ID, "out", setI.ID, "in")
	p.AddEdge(r, setI.ID, "out", loop.ID, "in")
	p.AddEdge(r, loop.ID, "body", show.ID, "in")
	p.AddEdge(r, show.ID, "out", delay.ID, "in")
	p.AddEdge(r, delay.ID, "out", step.ID, "in")
	p.AddEdge(r, step.ID, "out", cond.ID, "in")
	p.AddEdge(r, cond.ID, "true", fix.ID, "in")
	p.AutoLayout(r)
	return r
}

// AttachRoutineAfterOLED inserts a call to routineID right after the main
// program's OLED display block and returns the new call block.
func AttachRoutineAfterOLED(p *Project, routineID string) *Block {
	if p == nil {
		return nil
	}
	main := p.Main()
	r := p.RoutineByID(routineID)
	if r == nil {
		return nil
	}
	// Fulfill an existing call block instead of duplicating it.
	for _, b := range main.Blocks {
		if b.Type == "call.routine" && (b.Params["routine"] == routineID || b.Params["routine"] == "") {
			b.Params["routine"] = routineID
			b.Label = "调用子程序：" + r.Name
			return b
		}
	}
	var anchor *Block
	for _, b := range main.Blocks {
		if oledEffectiveShowBlock(b) != nil {
			anchor = b
		}
	}
	if anchor == nil {
		for _, b := range main.Blocks {
			if def := BlockDefByType(b.Type); def != nil && hasPort(def, true, "out") {
				anchor = b
			}
		}
	}
	call := p.AddBlock(main, "call.routine", 0, 0)
	call.Label = "调用子程序：" + r.Name
	call.Params["routine"] = routineID
	if anchor == nil {
		return call
	}
	// Splice the call between anchor and its original successor.
	oldOut := -1
	oldTarget, oldTargetPort := "", ""
	for i, e := range main.Edges {
		if e.From == anchor.ID && e.FromPort == "out" {
			oldOut = i
			oldTarget, oldTargetPort = e.To, e.ToPort
			break
		}
	}
	if oldOut >= 0 {
		main.Edges = append(main.Edges[:oldOut], main.Edges[oldOut+1:]...)
	}
	p.AddEdge(main, anchor.ID, "out", call.ID, "in")
	if oldTarget != "" {
		p.AddEdge(main, call.ID, "out", oldTarget, oldTargetPort)
	}
	return call
}

func aiHandleLoopDisplayRequest(p *Project, text string) AIChatResult {
	values := aiParseArrayValues(text)
	if len(values) == 0 {
		values = []string{"123", "456", "789"}
	}
	delayMS := aiDetectDelayMS(text)
	if delayMS <= 0 {
		delayMS = 5000
	}
	font := aiDetectFont(text)
	if font == "" {
		font = "16x16"
	}
	line := aiDetectLineNumber(text)
	if line == "" {
		line = "1"
	}
	// Inherit OLED settings from the existing show block when available.
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if show := oledEffectiveShowBlock(b); show != nil {
				if f := strings.TrimSpace(show.Params["font"]); f != "" && aiDetectFont(text) == "" {
					font = f
				}
				if l := strings.TrimSpace(show.Params["line"]); l != "" && aiDetectLineNumber(text) == "" {
					line = l
				}
			}
		}
	}
	SyncProjectHistory(p)
	r := CreateLoopDisplayNumbersRoutine(p, values, delayMS, font, line)
	if r == nil {
		reply := "创建轮播子程序失败。"
		aiReply(p, reply, nil, "text")
		return AIChatResult{Reply: reply}
	}
	call := AttachRoutineAfterOLED(p, r.ID)
	if call != nil && p.Main() != nil {
		p.AutoLayout(p.Main())
	}
	// Relay the sub-routine signature so the code generator emits a callable
	// function instead of treating it as main-like inline code.
	hid := RecordHistoryNode(p, "ai", "AI 创建子程序 loop_display_numbers", fmt.Sprintf("数组 {%s}，延时 %dms，自动在 OLED 显示后调用", strings.Join(values, ", "), delayMS))
	order := append([]string(nil), values...)
	stepText, condShow, fixText := "i += 2", "i > 2", "i -= 3"
	if len(values) != 3 {
		n := len(values)
		if n <= 0 {
			n = 1
		}
		stepText, condShow, fixText = "i += 1", fmt.Sprintf("i >= %d", n), fmt.Sprintf("i -= %d", n)
	} else {
		order = []string{values[0], values[2], values[1]}
	}
	reply := fmt.Sprintf("已创建子程序 loop_display_numbers 并自动接在主程序 OLED 显示之后：数组 nums = {%s}，变量 i = 0，while 循环内依次执行 OLED 显示 nums[i] → 延时 %dms → %s → if (%s) %s;，显示顺序为 %s 循环轮播。已跳转到该子程序画布。", strings.Join(values, ", "), delayMS, stepText, condShow, fixText, strings.Join(order, " → "))
	aiReply(p, reply, nil, "action")
	return AIChatResult{Reply: reply, ProjectChanged: true, HistoryNodeID: hid, RoutineID: r.ID, Summary: reply}
}

// AiHistoryRollback is a convenience wrapper used by settings UI / tests.
func AiHistoryRollback(p *Project, nodeID string) bool {
	return RestoreHistoryNode(p, nodeID)
}
