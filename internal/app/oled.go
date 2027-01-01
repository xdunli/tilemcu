package app

import (
	"fmt"
	"image"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// buildOLEDBlockDefs defines dedicated OLED blocks that know about custom text
// and generated 8x8 / 16x16 fonts instead of treating the display like a raw
// byte sink.
func buildOLEDBlockDefs() []*BlockDef {
	ioIn, ioOut := inOut()
	return []*BlockDef{
		{
			Type: "oled.init", Name: "OLED 初始化", Category: CatPeripheral,
			Description: "按 I2C 或 SPI 初始化 SSD1306 / SH1106 OLED 屏幕，并准备本项目需要的 8x8、16x16 中英文点阵字库。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "instance", Label: "屏幕实例名", Kind: "text", Default: "", Placeholder: "oled_a / oled_b（多块屏填不同实例名）"},
				{Key: "interface", Label: "接口", Kind: "select", Default: "I2C", Options: []string{"I2C", "SPI"}},
				{Key: "bus", Label: "总线实例", Kind: "text", Default: "I2C1", Placeholder: "I2C1 / SPI1"},
				{Key: "speed", Label: "I2C 速率", Kind: "select", Default: "跟随总线", Options: []string{"跟随总线", "100000", "400000", "1000000"}, Help: "跟随总线时沿用 i2c.init 的速率；未单独配置 I2C 总线时 STM32F1 默认 100 kHz（默认软件 I2C），其他芯片默认 400 kHz，可按模块稳定性选 100 kHz"},
				{Key: "mode", Label: "I2C 模式", Kind: "select", Default: "跟随总线", Options: []string{"跟随总线", "硬件 I2C", "软件 I2C"}, Help: "跟随总线时沿用 i2c.init 的模式；选硬件/软件可覆盖当前总线模式"},
				{Key: "address", Label: "I2C 地址", Kind: "text", Default: "0x3C", Placeholder: "0x3C / 0x3D"},
				{Key: "driver", Label: "驱动芯片", Kind: "select", Default: "SSD1306", Options: []string{"SSD1306", "SH1106", "SSD1309"}},
				{Key: "width", Label: "像素宽度", Kind: "number", Default: "128", Help: "可自定义屏幕分辨率宽度（1-512），例如 128 / 96 / 160；模拟屏与生成驱动会按该尺寸生成"},
				{Key: "height", Label: "像素高度", Kind: "number", Default: "64", Help: "可自定义屏幕分辨率高度（1-512），例如 64 / 32 / 80 / 128；模拟屏与生成驱动会按该尺寸生成"},
				pinParam("scl", "SCL 引脚（I2C，留空沿用总线配置）", ""),
				pinParam("sda", "SDA 引脚（I2C，留空沿用总线配置）", ""),
				pinParam("sck", "SCK 引脚（SPI，留空沿用总线配置）", ""),
				pinParam("mosi", "MOSI 引脚（SPI，留空沿用总线配置）", ""),
				pinParam("miso", "MISO 引脚（SPI，留空沿用总线配置）", ""),
				pinParam("cs", "CS 引脚（SPI，留空沿用总线配置）", ""),
			},
			CodeTemplate: "oled_init(iface, bus, address, width, height, driver);",
		},
		{
			Type: "oled.clear", Name: "OLED 清屏", Category: CatPeripheral,
			Description: "清空 OLED 显存并刷新到屏幕。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "instance", Label: "屏幕实例名", Kind: "text", Default: "", Placeholder: "oled_a / oled_b（多屏填不同实例名）"},
			},
			CodeTemplate: "oled_clear(); oled_flush();",
		},
		{
			Type: "oled.invert", Name: "OLED 反色显示", Category: CatPeripheral,
			Description: "开启或关闭 OLED 硬件反色显示（SSD1306/SH1106 的 0xA7/0xA6 命令），不改变显存内容。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "instance", Label: "屏幕实例名", Kind: "text", Default: "", Placeholder: "oled_a / oled_b（多屏填不同实例名）"},
				{Key: "mode", Label: "显示模式", Kind: "select", Default: "反色显示", Options: []string{"反色显示", "正常显示"}},
			},
			CodeTemplate: "oled_invert(1); /* 0 = 正常显示，1 = 反色显示 */",
		},
		{
			Type: "oled.power", Name: "OLED 显示开关", Category: CatPeripheral,
			Description: "通过 SSD1306/SH1106 的 0xAF/0xAE 命令开启或关闭显示；关闭后保留显存内容，再次开启可恢复显示。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "instance", Label: "屏幕实例名", Kind: "text", Default: "", Placeholder: "oled_a / oled_b（多屏填不同实例名）"},
				{Key: "mode", Label: "显示开关", Kind: "select", Default: "开启显示", Options: []string{"开启显示", "关闭显示"}},
			},
			CodeTemplate: "oled_power(1); /* 1 = 开启显示，0 = 关闭显示 */",
		},
		{
			Type: "oled.contrast", Name: "OLED 亮度 / 对比度", Category: CatPeripheral,
			Description: "设置 SSD1306/SH1106 的硬件对比度（0~255），数值越大显示越亮。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "instance", Label: "屏幕实例名", Kind: "text", Default: "", Placeholder: "oled_a / oled_b（多屏填不同实例名）"},
				{Key: "value", Label: "对比度（0~255）", Kind: "number", Default: "100"},
			},
			CodeTemplate: "oled_set_contrast(100);",
		},
		{
			Type: "oled.show", Name: "OLED 显示自定义内容", Category: CatPeripheral,
			Description: "在指定行显示自定义文本或表达式（如 123、Hello、温湿度值、nums[i]）；支持单行 / 多行、居中或指定列，text 中的 %d/%02d/%.1f/%s 占位符可配合 args 动态格式化。自动导入 8x8 / 16x16 中英文字库并支持 8x8、8x16、16x16 点阵。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "instance", Label: "屏幕实例名", Kind: "text", Default: "", Placeholder: "oled_a / oled_b（多屏填不同实例名）"},
				{Key: "model", Label: "显示屏型号（可选）", Kind: "select", Default: "通用", Options: oledModelOptions(), Help: "通用表示不限定型号；从积木库拖入具体型号的显示文本时会自动选中对应型号"},
				{Key: "layout", Label: "显示方式", Kind: "select", Default: "单行", Options: []string{"单行", "多行"}, Help: "单行：只显示一行；多行：输入框变成多行输入，换行后的内容依次显示到下一行"},
				{Key: "text", Label: "显示内容 / 表达式", Kind: "text", Default: "123", Placeholder: "自定义文本、表达式，或含 %d / %.1f / %s 的格式字符串"},
				{Key: "args", Label: "格式化参数（可选）", Kind: "text", Default: "", Placeholder: "多个参数用英文逗号分隔，如 temp_x10 / 10.0f, ph_avg, (flag ? \"YES\" : \"NO\")"},
				{Key: "mode", Label: "内容类型", Kind: "select", Default: "自动", Options: []string{"自动", "文本", "数字", "动态文本"}, Help: "自动：按内容判断；文本：按字面字符串显示；数字：按数值显示；动态文本：显示字符串变量/表达式（如 buf、temp_str），直接输入普通文字会按文本显示，无需手动加引号"},
				{Key: "font", Label: "字库尺寸", Kind: "select", Default: "16x16", Options: []string{"16x16", "8x16", "8x8"}},
				{Key: "line", Label: "显示第几行", Kind: "number", Default: "1", Help: "从 1 开始；多行模式从这一行开始逐行向下显示；行数上限随 OLED 高度变化（如 128x64 的 16x16 可选 1-4 行，128x80 可选 1-5 行）"},
				{Key: "col", Label: "起始列（像素）", Kind: "number", Default: "0"},
				{Key: "align", Label: "对齐方式", Kind: "select", Default: "左对齐", Options: []string{"左对齐", "居中"}, Help: "居中时按当前行实际点阵宽度自动计算起始列，适合标题和居中的数据行"},
			},
			CodeTemplate: "oled_show_text(line, \"text\", font_size); /* 多行文本用 \\n 换行；或 oled_show_number(line, expr) / oled_show_expr(line, buf, font) */",
		},
		{
			Type: "oled.font_ascii", Name: "导入全部 ASCII 字库", Category: CatPeripheral,
			Description: "把可打印 ASCII 字符（0x20 ~ 0x7E，共 95 个：空格、数字、英文、标点）全部加入 OLED 点阵字库。需要显示任意英文/数字/符号时拖入本块。",
			Inputs:      ioIn, Outputs: ioOut,
			CodeTemplate: "/* 字库配置块：导入全部可打印 ASCII（0x20-0x7E，95 个字符） */",
		},
		{
			Type: "oled.font_chars", Name: "按字符导入内置字库", Category: CatPeripheral,
			Description: "输入本项目会用到的字符，只把这些字符加入 OLED 点阵字库。例如输入 0123456789 只导入 10 个数字，输入 13579 只导入这 5 个数字。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "chars", Label: "需要导入的字符", Kind: "text", Default: "0123456789", Placeholder: "例如 0123456789 或 13579（只导入输入里出现的字符）", Help: "重复字符自动去重；空白不算字符，运行时会自动跳过空格"},
			},
			CodeTemplate: "/* 字库配置块：按输入字符导入内置字库 */",
		},
		{
			Type: "oled.font_pixel", Name: "OLED 像素画板", Category: CatPeripheral,
			Description: "打开像素画板绘制 8x8 或 16x16 自定义字形/图标，生成 1-bit font 字模并导入 OLED 点阵字库；在 OLED 显示内容中输入对应字符即可显示。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "char", Label: "对应字符", Kind: "text", Default: "★", Placeholder: "例如 ★ / A / 图（显示时输入这个字符）", Help: "一个 Unicode 字符；在 oled.show 的显示内容中输入它即可使用画板字模"},
				{Key: "size", Label: "字模尺寸", Kind: "select", Default: "16x16", Options: []string{"16x16", "8x8"}, Help: "8x8 或 16x16 点阵，8x8 更省 Flash，16x16 更清晰"},
			},
			CodeTemplate: "/* 自定义像素字模配置块：字模数据在生成阶段写入 oled_font.c，无运行时操作 */",
		},
		{
			Type: "oled.image", Name: "OLED 显示图片", Category: CatPeripheral,
			Description: "在 OLED 上显示自定义图片（上传 PNG/JPG/GIF/BMP，自动缩放并生成 1-bit 点阵数组保存到工程，可预览、调阈值、抖动、反色）。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "instance", Label: "屏幕实例名", Kind: "text", Default: "", Placeholder: "oled_a / oled_b（留空使用默认屏幕）"},
				{Key: "symbol", Label: "C 数组名", Kind: "text", Default: "oled_img_1", Placeholder: "oled_img_logo（自动转为合法 C 标识符）"},
				{Key: "x", Label: "显示 X 坐标", Kind: "number", Default: "0", Help: "图片左上角在 OLED 上的 X 坐标（0-127）"},
				{Key: "y", Label: "显示 Y 坐标", Kind: "number", Default: "0", Help: "图片左上角在 OLED 上的 Y 坐标（0-63）"},
				{Key: "width", Label: "图片输出宽度", Kind: "number", Default: "128", Help: "生成点阵的像素宽度，最大 128；修改后会按源图重新取模"},
				{Key: "height", Label: "图片输出高度", Kind: "number", Default: "64", Help: "生成点阵的像素高度，最大 64；修改后会按源图重新取模"},
				{Key: "fit", Label: "缩放方式", Kind: "select", Default: "适应", Options: []string{"适应", "拉伸", "裁剪"}, Help: "适应：保持比例完整显示；拉伸：铺满目标尺寸；裁剪：保持比例居中裁剪"},
				{Key: "threshold", Label: "亮度阈值 (0-255)", Kind: "number", Default: "128", Help: "灰度高于阈值点亮；常用范围 80-180"},
				{Key: "dither", Label: "抖动方式", Kind: "select", Default: "阈值", Options: []string{"阈值", "有序抖动", "Floyd-Steinberg"}, Help: "阈值：硬二值化；抖动：保留更多照片/渐变细节"},
				{Key: "invert", Label: "反色", Kind: "select", Default: "否", Options: []string{"否", "是"}, Help: "把点亮/熄灭像素互换，适合黑字白底图标反转为黑底白字"},
				{Key: "bg", Label: "透明背景处理", Kind: "select", Default: "黑底", Options: []string{"黑底", "白底"}, Help: "PNG 透明区域按黑底（不点亮）或白底（点亮）处理"},
			},
			CodeTemplate: "oled_show_image(x, y, width, height, oled_img_logo);",
		},
	}
}

type oledGlyph struct {
	R   rune
	W   int
	H   int
	BPR int
	Pix []byte // row-major, MSB first
}

func oledFontHeight(fontSpec string) int {
	switch strings.TrimSpace(strings.ToLower(fontSpec)) {
	case "8x8", "8", "8x16":
		if strings.TrimSpace(strings.ToLower(fontSpec)) == "8x16" {
			return 16
		}
		return 8
	default:
		return 16
	}
}

func oledFontKey(fontSpec string) int {
	low := strings.TrimSpace(strings.ToLower(fontSpec))
	if strings.Contains(low, "8x8") {
		return 8
	}
	return 16
}

func oledBlockFontHeight(b *Block) int {
	if b == nil {
		return 16
	}
	return oledFontKey(b.Params["font"])
}

func oledIsLiteralText(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	// Simple numeric literal or quoted string literal should be shown verbatim.
	if _, err := parseFloatLoose(s); err == nil {
		return true
	}
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return true
	}
	// Plain text containing Chinese or spaces is obviously literal text.
	for _, r := range s {
		if r > 127 || r == ' ' || r == '.' || r == '-' || r == '_' || r == ':' || r == '/' {
			return true
		}
		if r == '[' || r == ']' || r == '(' || r == ')' || r == '+' || r == '*' {
			return false
		}
		if r >= 'a' && r <= 'z' {
			// "counter" / "temp" are expressions; "Hello" also looks like an
			// identifier. Treat single identifiers with uppercase as text, all
			// lowercase without digits as expression only when mode=自动? To keep
			// ordinary English words readable, default to literal text.
			_ = r
		}
	}
	return true
}

func parseFloatLoose(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	if err != nil {
		return 0, err
	}
	return f, nil
}

func oledLiteralText(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1], true
	}
	return s, true
}

func oledIsSimpleIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

// oledLooksLikeCExpr reports whether an unquoted "动态文本" value is an actual
// C expression (variable / array element / function call / cast / arithmetic)
// rather than plain text typed by the user. This keeps plain text such as
// "苹果吃苹果？！" or "Hello World" as a quoted C string literal.
func oledLooksLikeCExpr(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, r := range s {
		if r > 0x7e || (r < 0x20 && r != '\n' && r != '\r' && r != '\t') {
			return false
		}
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return false
	}
	if strings.ContainsAny(s, "[]()") || strings.Contains(s, "->") {
		return true
	}
	if strings.Contains(s, ".") && !strings.HasPrefix(s, "...") && !strings.HasSuffix(s, "...") {
		return true
	}
	if oledIsSimpleIdent(s) {
		if s[0] == '_' || (s[0] >= 'a' && s[0] <= 'z') {
			return true
		}
		// 全大写下划线常量（如 OLED_BUF）或内部含大写字母的驼峰变量
		// （如 TempStr）按表达式处理；"Hello" 等普通单词按文本。
		if strings.ToUpper(s) == s {
			return strings.Contains(s, "_")
		}
		for _, r := range s[1:] {
			if r >= 'A' && r <= 'Z' {
				return true
			}
		}
		return false
	}
	// Binary operators with operands on both sides (counter + 1, a == b).
	for i, r := range s {
		if !strings.ContainsRune("+-*/%<>=!&|?", r) {
			continue
		}
		left := strings.TrimSpace(s[:i])
		right := strings.TrimSpace(s[i+1:])
		if left != "" && right != "" {
			return true
		}
		if left == "" && (r == '!' || r == '&' || r == '*' || r == '-') && right != "" {
			return true
		}
	}
	return false
}

// oledDynamicTextLiteral returns the literal text for a "动态文本" block.
// Quoted input strips its outer quotes; unquoted plain text (Chinese text,
// spaces, punctuation, sentences) is treated as a literal too; only values
// that look like a C string expression are left as expressions.
func oledDynamicTextLiteral(b *Block) (string, bool) {
	if b == nil {
		return "", false
	}
	raw := b.Params["text"]
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", true
	}
	multiline := oledShowIsMultiline(b)
	if len(trimmed) >= 2 && ((trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"') || (trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'')) {
		if multiline {
			return oledMultilineLiteralText(raw), true
		}
		lit, _ := oledLiteralText(trimmed)
		return lit, true
	}
	if oledLooksLikeCExpr(trimmed) {
		return "", false
	}
	if multiline {
		return oledMultilineLiteralText(raw), true
	}
	return trimmed, true
}

// oledValueIsExpression reports whether a display value should be evaluated at
// runtime (array element, variable or arithmetic) instead of emitted verbatim.
func oledValueIsExpression(raw, mode string) bool {
	s := strings.TrimSpace(raw)
	mode = strings.TrimSpace(mode)
	if s == "" {
		return false
	}
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return mode == "动态文本"
	}
	if mode == "文本" {
		return false
	}
	if mode == "数字" || mode == "动态文本" {
		return true
	}
	if _, err := parseFloatLoose(s); err == nil {
		return false
	}
	if strings.ContainsAny(s, "[]()+*/%") {
		return true
	}
	if oledIsSimpleIdent(s) {
		// Lowercase identifiers usually denote variables (counter, temp); an
		// uppercase first letter ("Hello") or text with spaces stays literal.
		first := s[0]
		return first >= 'a' && first <= 'z'
	}
	return false
}

func expandOLEDText(b *Block) string {
	if b == nil {
		return ""
	}
	switch b.Type {
	case "oled.show":
		return b.Params["text"]
	case "component.write":
		if ComponentIDFromChoice(b.Params["component"]) == "oled" {
			if strings.TrimSpace(b.Params["value"]) != "" {
				return b.Params["value"]
			}
		}
	}
	return ""
}

func oledWriteChannelLine(ch string) string {
	ch = strings.TrimSpace(ch)
	if !strings.HasPrefix(ch, "line:") {
		return ""
	}
	fields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(ch, "line:")))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// oledShowBlockFromWrite converts a component.write OLED text block to the
// equivalent oled.show view so codegen, glyph collection and the simulator all
// share the same text/font/line handling.
func oledShowBlockFromWrite(b *Block) *Block {
	if b == nil {
		return nil
	}
	cid, _ := blockComponentIdentity(b)
	if cid != "oled" {
		return nil
	}
	ch := strings.TrimSpace(b.Params["channel"])
	if oledWriteControlChannel(ch) {
		return nil
	}
	params := make(map[string]string, len(b.Params)+6)
	for k, v := range b.Params {
		params[k] = v
	}
	if strings.TrimSpace(params["model"]) == "" {
		if _, model := blockComponentIdentity(b); model != "" {
			params["model"] = model
		}
	}
	text := b.Params["value"]
	if strings.TrimSpace(text) == "" && strings.TrimSpace(b.Params["text"]) != "" {
		text = b.Params["text"]
	}
	params["text"] = text
	if strings.TrimSpace(params["mode"]) == "" {
		params["mode"] = "自动"
	}
	if strings.TrimSpace(params["line"]) == "" {
		if line := oledWriteChannelLine(ch); line != "" {
			params["line"] = line
		} else {
			params["line"] = "1"
		}
	}
	if strings.TrimSpace(params["font"]) == "" {
		if strings.Contains(ch, "8x8") {
			params["font"] = "8x8"
		} else {
			params["font"] = "16x16"
		}
	}
	if strings.TrimSpace(params["col"]) == "" {
		params["col"] = "0"
	}
	if strings.TrimSpace(params["align"]) == "" {
		params["align"] = "左对齐"
	}
	if strings.TrimSpace(params["layout"]) == "" {
		if strings.ContainsAny(text, "\r\n") {
			params["layout"] = "多行"
		} else {
			params["layout"] = "单行"
		}
	}
	return &Block{ID: b.ID, Type: "oled.show", Label: b.Label, X: b.X, Y: b.Y, Params: params}
}

// oledEffectiveShowBlock returns the oled.show-equivalent view for either a
// native oled.show block or a model-specific component.write OLED text block.
func oledEffectiveShowBlock(b *Block) *Block {
	eb := expandModelBlock(b)
	if eb == nil {
		return nil
	}
	if eb.Type == "oled.show" {
		return eb
	}
	if eb.Type == "component.write" {
		return oledShowBlockFromWrite(eb)
	}
	return nil
}

// oledTextContainsCJK reports whether text contains Chinese characters or
// full-width CJK punctuation. Such glyphs lose too many strokes at 8x8 and are
// hard to read on a real OLED.
func oledTextContainsCJK(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
		if (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF01 && r <= 0xFF60) {
			return true
		}
	}
	return false
}

// oled8x8ChineseWarning returns a user-facing hint when an OLED text block
// uses the 8x8 font for Chinese content. The 8x8 glyphs are downsampled and
// dense Chinese strokes often become unreadable on hardware.
func oled8x8ChineseWarning(b *Block) string {
	eb := oledEffectiveShowBlock(b)
	if eb == nil {
		return ""
	}
	if strings.ToLower(strings.TrimSpace(eb.Params["font"])) != "8x8" {
		return ""
	}
	if !oledTextContainsCJK(eb.Params["text"] + " " + eb.Params["args"]) {
		return ""
	}
	return "当前使用 8x8 字库显示中文，中文笔画会压缩得过密、屏幕上可能看不清；建议改用 16x16 字库（每行约 8 个汉字，128x64 可显示 4 行）。"
}

// oledWriteControlChannel reports whether a component.write OLED channel is a
// display control command (clear/brightness/power/invert) rather than text.
func oledWriteControlChannel(ch string) bool {
	switch strings.ToLower(strings.TrimSpace(ch)) {
	case "clear", "brightness", "on_off", "power", "display", "display_on", "display_off", "on", "off", "invert":
		return true
	}
	return false
}

// oledDriverForModel derives the low-level OLED controller driver from a
// component model name, stripping I2C/SPI suffixes used in the catalog.
func oledDriverForModel(model string) string {
	up := strings.ToUpper(strings.TrimSpace(model))
	switch {
	case strings.Contains(up, "SH1106"):
		return "SH1106"
	case strings.Contains(up, "SSD1309"):
		return "SSD1309"
	default:
		return "SSD1306"
	}
}

// oledEffectiveInitBlock normalizes a native oled.init block or a model-specific
// part.oled.*.init / component.init OLED block into the parameter set used by
// codegen, the simulator and framebuffer sizing.
func oledEffectiveInitBlock(b *Block) *Block {
	eb := expandModelBlock(b)
	if eb == nil {
		return nil
	}
	if eb.Type == "oled.init" {
		return eb
	}
	if eb.Type != "component.init" {
		return nil
	}
	cid, model := blockComponentIdentity(eb)
	if cid != "oled" {
		return nil
	}
	params := make(map[string]string, len(eb.Params)+8)
	for k, v := range eb.Params {
		params[k] = v
	}
	iface := strings.TrimSpace(params["interface"])
	if iface == "" {
		upModel := strings.ToUpper(model)
		upBus := strings.ToUpper(strings.TrimSpace(params["bus"]))
		if strings.Contains(upModel, "SPI") || strings.Contains(upBus, "SPI") {
			iface = "SPI"
		} else {
			iface = "I2C"
		}
	}
	iface = strings.ToUpper(iface)
	params["interface"] = iface
	bus := strings.TrimSpace(params["bus"])
	if bus == "" || bus == "-" {
		if iface == "SPI" {
			bus = "SPI1"
		} else {
			bus = "I2C1"
		}
	}
	if iface == "SPI" && strings.Contains(strings.ToUpper(bus), "I2C") {
		bus = "SPI1"
	}
	if iface == "I2C" && strings.Contains(strings.ToUpper(bus), "SPI") {
		bus = "I2C1"
	}
	params["bus"] = bus
	addr := strings.TrimSpace(params["address"])
	if addr == "" || addr == "-" {
		addr = "0x3C"
	}
	params["address"] = addr
	if strings.TrimSpace(params["driver"]) == "" {
		params["driver"] = oledDriverForModel(model)
	}
	if strings.TrimSpace(params["width"]) == "" {
		params["width"] = "128"
	}
	if strings.TrimSpace(params["height"]) == "" {
		params["height"] = "64"
	}
	return &Block{ID: eb.ID, Type: "oled.init", Label: eb.Label, X: eb.X, Y: eb.Y, Params: params}
}

// blockIsOLEDComponent reports whether a block belongs to the OLED component
// family, including model-specific part.oled.* blocks before expansion.
func blockIsOLEDComponent(b *Block) bool {
	eb := expandModelBlock(b)
	if eb == nil {
		return false
	}
	if eb.Type == "oled.init" || eb.Type == "oled.clear" || eb.Type == "oled.invert" || eb.Type == "oled.power" || eb.Type == "oled.show" || eb.Type == "oled.image" {
		return true
	}
	cid, _ := blockComponentIdentity(eb)
	return cid == "oled"
}

// oledModelOptions lists the optional display model selector for oled.show.
// "通用" keeps the block model-agnostic; model-specific palette shortcuts
// preselect their exact catalog model name.
func oledModelOptions() []string {
	opts := []string{"通用"}
	if c := ComponentByID("oled"); c != nil {
		opts = append(opts, componentModelList(*c)...)
	}
	return opts
}

// oledShowModel returns the selected display model for an oled.show block, or
// an empty string when it is generic/unselected.
func oledShowModel(b *Block) string {
	if b == nil {
		return ""
	}
	model := strings.TrimSpace(b.Params["model"])
	if model == "" || model == "通用" || strings.EqualFold(model, "generic") {
		return ""
	}
	return model
}

// isOLEDModelTextAliasDef reports whether a palette definition is one of the
// model-specific OLED text shortcuts that should materialize as a unified
// oled.show block with its model preselected.
func isOLEDModelTextAliasDef(def *BlockDef) bool {
	return def != nil && def.ModelKind == "component" && def.FamilyID == "oled" &&
		def.OpType == "component.write" && strings.HasSuffix(def.Type, ".write_text")
}

// oledModelControlAliasType maps model-specific OLED control shortcuts to the
// unified native OLED blocks so saved projects and code generation never keep
// a second, parallel control implementation.
func oledModelControlAliasType(def *BlockDef) string {
	if def == nil || def.ModelKind != "component" || def.FamilyID != "oled" ||
		def.OpType != "component.write" || !strings.HasPrefix(def.Type, "part.oled.") {
		return ""
	}
	switch {
	case strings.HasSuffix(def.Type, ".write_clear"):
		return "oled.clear"
	case strings.HasSuffix(def.Type, ".write_invert"):
		return "oled.invert"
	case strings.HasSuffix(def.Type, ".write_power"):
		return "oled.power"
	case strings.HasSuffix(def.Type, ".write_brightness"):
		return "oled.contrast"
	}
	return ""
}

func isOLEDFontConfigType(typ string) bool {
	switch typ {
	case "oled.font_ascii", "oled.font_chars", "oled.font_pixel":
		return true
	}
	return false
}

func oledInitAnchorBlock(r *Routine) *Block {
	if r == nil {
		return nil
	}
	for _, b := range r.Blocks {
		if b != nil && b.Type == "oled.init" {
			return b
		}
	}
	for _, b := range r.Blocks {
		if b != nil && b.Type == "component.init" && oledEffectiveInitBlock(b) != nil {
			return b
		}
	}
	return nil
}

// normalizeOLEDFontBlockOrder keeps OLED font configuration blocks right after
// the OLED initialization block and before every OLED display block. AI and
// imported plans sometimes append the font block after oled.show; because the
// font data is compile-time configuration, moving it before display is safe and
// keeps the visual flow / generated main loop in the expected order.
func normalizeOLEDFontBlockOrder(p *Project, r *Routine) bool {
	if p == nil || r == nil {
		return false
	}
	fonts := []*Block{}
	hasShow := false
	for _, b := range r.Blocks {
		if b == nil {
			continue
		}
		if isOLEDFontConfigType(b.Type) {
			fonts = append(fonts, b)
		}
		if oledEffectiveShowBlock(b) != nil {
			hasShow = true
		}
	}
	if len(fonts) == 0 || !hasShow {
		return false
	}
	anchor := oledInitAnchorBlock(r)
	if anchor != nil {
		count := 0
		cur := anchor.ID
		for {
			outIdx := -1
			for i, e := range r.Edges {
				if e.From == cur && e.FromPort == "out" {
					outIdx = i
					break
				}
			}
			if outIdx < 0 {
				break
			}
			next := r.BlockByID(r.Edges[outIdx].To)
			if next == nil || !isOLEDFontConfigType(next.Type) {
				break
			}
			count++
			cur = next.ID
		}
		if count == len(fonts) {
			return false
		}
	}

	detach := func(fid string) {
		var inE, outE *Edge
		kept := r.Edges[:0]
		for _, e := range r.Edges {
			if inE == nil && e.To == fid && e.ToPort == "in" {
				cp := e
				inE = &cp
				continue
			}
			if outE == nil && e.From == fid && e.FromPort == "out" {
				cp := e
				outE = &cp
				continue
			}
			kept = append(kept, e)
		}
		r.Edges = kept
		if inE != nil && outE != nil && inE.From != fid && outE.To != fid {
			p.AddEdge(r, inE.From, inE.FromPort, outE.To, outE.ToPort)
		}
	}
	for _, f := range fonts {
		detach(f.ID)
	}

	if anchor != nil {
		nextID, nextPort := "", ""
		for i, e := range r.Edges {
			if e.From == anchor.ID && e.FromPort == "out" {
				nextID, nextPort = e.To, e.ToPort
				r.Edges = append(r.Edges[:i], r.Edges[i+1:]...)
				break
			}
		}
		p.AddEdge(r, anchor.ID, "out", fonts[0].ID, "in")
		for i := 0; i+1 < len(fonts); i++ {
			p.AddEdge(r, fonts[i].ID, "out", fonts[i+1].ID, "in")
		}
		if nextID != "" {
			p.AddEdge(r, fonts[len(fonts)-1].ID, "out", nextID, nextPort)
		}
		return true
	}

	var firstShow *Block
	for _, b := range r.Blocks {
		if b != nil && oledEffectiveShowBlock(b) != nil {
			firstShow = b
			break
		}
	}
	if firstShow == nil {
		return false
	}
	prevID, prevPort := "", ""
	for i, e := range r.Edges {
		if e.To == firstShow.ID && e.ToPort == "in" {
			prevID, prevPort = e.From, e.FromPort
			r.Edges = append(r.Edges[:i], r.Edges[i+1:]...)
			break
		}
	}
	if prevID != "" {
		p.AddEdge(r, prevID, prevPort, fonts[0].ID, "in")
	}
	for i := 0; i+1 < len(fonts); i++ {
		p.AddEdge(r, fonts[i].ID, "out", fonts[i+1].ID, "in")
	}
	p.AddEdge(r, fonts[len(fonts)-1].ID, "out", firstShow.ID, "in")
	return true
}

// oledShowIsMultiline reports whether an oled.show block uses the multi-line
// layout (多行). Older projects without the layout parameter stay single-line.
func oledShowIsMultiline(b *Block) bool {
	if b == nil {
		return false
	}
	return strings.TrimSpace(b.Params["layout"]) == "多行"
}

// oledMultilineLiteralText preserves line breaks and indentation for the
// multi-line oled.show editor. Only a pair of quotes wrapping the whole text
// is stripped, matching the single-line literal rules without trimming spaces.
func oledMultilineLiteralText(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	trimmed := strings.TrimSpace(s)
	if len(trimmed) >= 2 &&
		((trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"') ||
			(trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'')) {
		return trimmed[1 : len(trimmed)-1]
	}
	return s
}

// oledFormatNumericRunes returns the extra ASCII runes needed by printf-style
// numeric placeholders in an OLED format string (e.g. "Temp: %d C" or "%.1f").
// This keeps numeric output readable even when the user forgot to add an OLED
// font block or only imported a few custom characters.
func oledFormatNumericRunes(text string) string {
	found := false
	hex := false
	for i := 0; i < len(text); i++ {
		if text[i] != '%' {
			continue
		}
		i++
		if i >= len(text) {
			break
		}
		if text[i] == '%' {
			continue
		}
		for i < len(text) && strings.ContainsRune("-+ #0", rune(text[i])) {
			i++
		}
		for i < len(text) && text[i] >= '0' && text[i] <= '9' {
			i++
		}
		if i < len(text) && text[i] == '.' {
			i++
			for i < len(text) && text[i] >= '0' && text[i] <= '9' {
				i++
			}
		}
		for i < len(text) && strings.ContainsRune("hlLzjt", rune(text[i])) {
			i++
		}
		if i >= len(text) {
			break
		}
		switch text[i] {
		case 'd', 'i', 'u', 'o', 'f', 'F', 'g', 'G', 'e', 'E', 'a', 'A':
			found = true
		case 'x', 'X':
			found = true
			hex = true
		}
	}
	if !found {
		return ""
	}
	if hex {
		return "0123456789-.+abcdefABCDEF"
	}
	return "0123456789-.+eE"
}

// oledGlyphRuneSet collects only the runes and font sizes the project actually
// displays, so generated OLED firmware stays as small as possible.
func oledGlyphRuneSet(p *Project) (map[string]map[rune]bool, map[int]bool) {
	byFont := map[string]map[rune]bool{}
	sizes := map[int]bool{}
	extra := map[rune]bool{}
	fullASCII := false
	hasFontBlock := false
	hasPixelFontBlock := false
	for _, r := range p.Routines {
		for _, raw := range r.Blocks {
			b := expandModelBlock(raw)
			if b.Type == "component.write" {
				if sb := oledShowBlockFromWrite(b); sb != nil {
					b = sb
				}
			}
			switch b.Type {
			case "oled.font_ascii":
				fullASCII = true
				hasFontBlock = true
			case "oled.font_chars":
				hasFontBlock = true
				for _, ch := range b.Params["chars"] {
					if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
						continue
					}
					extra[ch] = true
				}
			case "oled.font_pixel":
				hasPixelFontBlock = true
				if spec, ok := parseOLEDPixelFontBlock(b); ok {
					extra[spec.R] = true
				}
			}
		}
	}
	addTo := func(fk int, ch rune) {
		// 显式使用字库块时，ASCII 字符完全由字库块决定，显示文本不再额外带入
		// ASCII；中文及中文标点仍按显示文本自动按需收集。
		if hasFontBlock && ch < 0x80 {
			return
		}
		rkey := fmt.Sprint(fk)
		if byFont[rkey] == nil {
			byFont[rkey] = map[rune]bool{}
		}
		byFont[rkey][ch] = true
	}
	forceAddTo := func(fk int, ch rune) {
		rkey := fmt.Sprint(fk)
		if byFont[rkey] == nil {
			byFont[rkey] = map[rune]bool{}
		}
		byFont[rkey][ch] = true
	}
	addFormatRunes := func(fk int, text string) {
		for _, ch := range oledFormatNumericRunes(text) {
			forceAddTo(fk, ch)
		}
	}
	addLiteral := func(fk int, text string) {
		for _, ch := range text {
			if ch == '\n' || ch == '\r' || ch == '\t' {
				continue
			}
			addTo(fk, ch)
		}
	}
	addNumberRunes := func(fk int) {
		for _, ch := range "0123456789-" {
			addTo(fk, ch)
		}
	}
	hasFontSelection := false
	for _, r := range p.Routines {
		for _, raw := range r.Blocks {
			b := expandModelBlock(raw)
			if b.Type == "oled.font_ascii" || b.Type == "oled.font_chars" {
				hasFontSelection = true
			}
		}
	}
	for _, r := range p.Routines {
		for _, raw := range r.Blocks {
			b := expandModelBlock(raw)
			if b.Type == "component.write" {
				if sb := oledShowBlockFromWrite(b); sb != nil {
					b = sb
				}
			}
			switch b.Type {
			case "oled.font_ascii":
				fullASCII = true
				continue
			case "oled.font_chars":
				for _, ch := range b.Params["chars"] {
					if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
						continue
					}
					extra[ch] = true
				}
				continue
			case "oled.font_pixel":
				if spec, ok := parseOLEDPixelFontBlock(b); ok {
					sizes[spec.FontKey] = true
				}
				continue
			}
			txt := expandOLEDText(b)
			if txt == "" {
				continue
			}
			fkey := 16
			if b.Type == "oled.show" {
				fkey = oledFontKey(b.Params["font"])
			}
			sizes[fkey] = true
			mode := ""
			if b.Type == "oled.show" {
				mode = strings.TrimSpace(b.Params["mode"])
			}
			if b.Type == "oled.show" && strings.TrimSpace(b.Params["args"]) != "" {
				lit := b.Params["text"]
				if hasFontSelection {
					for _, ch := range lit {
						if ch >= 0x80 && ch != '\n' && ch != '\r' && ch != '\t' {
							addTo(fkey, ch)
						}
					}
				} else {
					addLiteral(fkey, lit)
				}
				addFormatRunes(fkey, lit)
				continue
			}
			if b.Type == "oled.show" && mode == "动态文本" {
				if lit, ok := oledDynamicTextLiteral(b); ok {
					if hasFontSelection {
						for _, ch := range lit {
							if ch >= 0x80 && ch != '\n' && ch != '\r' && ch != '\t' {
								addTo(fkey, ch)
							}
						}
					} else {
						addLiteral(fkey, lit)
					}
					addFormatRunes(fkey, lit)
					continue
				}
				// Runtime string / sprintf expression: collect non-ASCII labels
				// (Chinese chars and punctuation) and the small set of ASCII
				// characters commonly produced at runtime, never C identifiers.
				// 一旦工程显式放了字库块，ASCII 就只由字库块决定。
				for _, ch := range txt {
					if ch >= 0x80 {
						if ch != '\n' && ch != '\r' && ch != '\t' {
							addTo(fkey, ch)
						}
					} else if !hasFontSelection && strings.ContainsRune(" :.+-/%?,", ch) {
						addTo(fkey, ch)
					}
				}
				if !hasFontSelection {
					addNumberRunes(fkey)
				}
				addFormatRunes(fkey, txt)
				continue
			}
			if b.Type == "oled.show" && oledShowIsMultiline(b) {
				// 多行模式默认按原样文本渲染（保留换行和缩进），
				// 避免文本里的 % ( ) 等字符被误判成 C 表达式。
				if mode == "数字" {
					if !hasFontSelection {
						addNumberRunes(fkey)
					}
					continue
				}
				lit := oledMultilineLiteralText(txt)
				if hasFontSelection {
					for _, ch := range lit {
						if ch >= 0x80 && ch != '\n' && ch != '\r' && ch != '\t' {
							addTo(fkey, ch)
						}
					}
				} else {
					addLiteral(fkey, lit)
				}
				continue
			}
			if b.Type == "oled.show" && (mode == "数字" || oledValueIsExpression(txt, mode)) {
				if !hasFontSelection {
					addNumberRunes(fkey)
				}
				addFormatRunes(fkey, txt)
				continue
			}
			lit, _ := oledLiteralText(txt)
			if hasFontSelection {
				for _, ch := range lit {
					if ch >= 0x80 && ch != '\n' && ch != '\r' && ch != '\t' {
						addTo(fkey, ch)
					}
				}
			} else {
				addLiteral(fkey, lit)
			}
		}
	}
	// 手工字库块（全部 ASCII / 指定字符）只扩充工程实际用到的字号；
	// 如果工程只放了字库块而没有显示块，默认按 16 号字库生成。
	if len(sizes) == 0 && (fullASCII || len(extra) > 0 || hasPixelFontBlock) {
		sizes[16] = true
	}
	for fk := range sizes {
		rkey := fmt.Sprint(fk)
		if byFont[rkey] == nil {
			byFont[rkey] = map[rune]bool{}
		}
		for ch := range extra {
			byFont[rkey][ch] = true
		}
		if fullASCII {
			for ch := rune(32); ch <= 126; ch++ {
				byFont[rkey][ch] = true
			}
		}
		if len(byFont[rkey]) == 0 {
			byFont[rkey][' '] = true
		}
	}
	return byFont, sizes
}

func rasterizeOLEDGlyph(face font.Face, r rune, w, h, ptSize int) []byte {
	img := image.NewAlpha(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: img, Src: image.Opaque, Face: face}
	m := face.Metrics()
	ascent := m.Ascent.Ceil()
	descent := m.Descent.Ceil()
	lineH := ascent + descent
	baseline := (h-lineH)/2 + ascent
	if baseline <= 0 {
		baseline = ascent
	}
	// Horizontally measure the glyph and center it inside the fixed grid.
	adv := d.MeasureString(string(r)).Ceil()
	x0 := 0
	if adv < w && adv > 0 {
		x0 = (w - adv) / 2
	}
	d.Dot = fixed.P(x0, baseline)
	d.DrawString(string(r))
	bpr := (w + 7) / 8
	pix := make([]byte, bpr*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := img.AlphaAt(x, y).A
			if a >= 72 {
				pix[y*bpr+x/8] |= 1 << uint(7-x%8)
			}
		}
	}
	return pix
}

var oledGlyphCache sync.Map

func buildOLEDGlyph(fontKey int, r rune) oledGlyph {
	cacheKey := int64(fontKey)<<32 | int64(uint32(r))
	if v, ok := oledGlyphCache.Load(cacheKey); ok {
		return v.(oledGlyph)
	}
	var w, h, pt int
	if fontKey == 8 {
		w, h = 8, 8
		pt = 8
		if r < 128 {
			pt = 8
		}
	} else {
		if r < 128 {
			w, h = 8, 16
			pt = 14
		} else {
			w, h = 16, 16
			pt = 16
		}
	}
	if r == ' ' {
		g := oledGlyph{R: r, W: w, H: h, BPR: (w + 7) / 8, Pix: make([]byte, ((w+7)/8)*h)}
		oledGlyphCache.Store(cacheKey, g)
		return g
	}
	// 中文与中文标点优先使用嵌入的 HZK16 点阵：不依赖系统 TTF，
	// 浏览器/WASM 端也能正确生成「？！」等字形。
	if r >= 0x80 {
		if hzk, ok := oledHZKGlyph16(r); ok {
			if fontKey == 8 {
				pix := make([]byte, 8)
				for y := 0; y < 8; y++ {
					var row byte
					for x := 0; x < 8; x++ {
						on := false
						for dy := 0; dy < 2 && !on; dy++ {
							for dx := 0; dx < 2; dx++ {
								sx, sy := x*2+dx, y*2+dy
								if hzk[sy*2+sx/8]&(0x80>>uint(sx%8)) != 0 {
									on = true
									break
								}
							}
						}
						if on {
							row |= 0x80 >> uint(x)
						}
					}
					pix[y] = row
				}
				g := oledGlyph{R: r, W: 8, H: 8, BPR: 1, Pix: pix}
				oledGlyphCache.Store(cacheKey, g)
				return g
			}
			g := oledGlyph{R: r, W: 16, H: 16, BPR: 2, Pix: hzk}
			oledGlyphCache.Store(cacheKey, g)
			return g
		}
	}
	face := loadOLEDSystemFace(pt)
	pix := rasterizeOLEDGlyph(face, r, w, h, pt)
	g := oledGlyph{R: r, W: w, H: h, BPR: (w + 7) / 8, Pix: pix}
	oledGlyphCache.Store(cacheKey, g)
	return g
}

func buildOLEDFontTables(p *Project) (string, string) {
	byFont, sizes := oledGlyphRuneSet(p)
	fontKeys := make([]int, 0, len(sizes))
	for k := range sizes {
		fontKeys = append(fontKeys, k)
	}
	sort.Ints(fontKeys)

	var ch strings.Builder
	ch.WriteString("/* OLED 中英文点阵字库（按工程实际使用的字号和字符按需生成） */\n")
	ch.WriteString("#ifndef OLED_FONT_H\n#define OLED_FONT_H\n\n#include <stdint.h>\n\n")
	if sizes[8] {
		ch.WriteString("#define OLED_FONT_HAS_8 1\n")
	}
	if sizes[16] {
		ch.WriteString("#define OLED_FONT_HAS_16 1\n")
	}
	if sizes[8] || sizes[16] {
		ch.WriteString("\n")
	}
	ch.WriteString("typedef struct {\n    uint32_t codepoint;\n    uint8_t width;\n    uint8_t height;\n    uint8_t bytes_per_row;\n    const uint8_t *pixels;\n} oled_glyph_t;\n\n")
	for _, fk := range fontKeys {
		prefix := fmt.Sprintf("oled_font_%d", fk)
		ch.WriteString(fmt.Sprintf("extern const oled_glyph_t %s[];\n", prefix))
		ch.WriteString(fmt.Sprintf("extern const int %s_count;\n", prefix))
	}
	ch.WriteString("\nconst oled_glyph_t *oled_font_lookup(uint32_t codepoint, int font_size);\n")
	ch.WriteString("\n#endif /* OLED_FONT_H */\n")

	var cs strings.Builder
	cs.WriteString("/* OLED 中英文点阵字库数据（按需生成） */\n")
	cs.WriteString("#include \"oled_font.h\"\n#include <stddef.h>\n\n")
	for _, fk := range fontKeys {
		runes := make([]rune, 0, len(byFont[fmt.Sprint(fk)]))
		for r := range byFont[fmt.Sprint(fk)] {
			runes = append(runes, r)
		}
		if len(runes) == 0 {
			runes = append(runes, ' ')
		}
		sort.Slice(runes, func(i, j int) bool { return runes[i] < runes[j] })
		glyphs := make([]oledGlyph, 0, len(runes))
		for _, r := range runes {
			if custom, ok := oledCustomGlyphFor(p, fk, r); ok {
				glyphs = append(glyphs, custom)
				continue
			}
			glyphs = append(glyphs, buildOLEDGlyph(fk, r))
		}
		for i, g := range glyphs {
			cs.WriteString(fmt.Sprintf("static const uint8_t %s_g%d[%d] = {", fmt.Sprintf("oled_font_%d", fk), i, len(g.Pix)))
			for j, b := range g.Pix {
				if j%16 == 0 {
					cs.WriteString("\n    ")
				}
				cs.WriteString(fmt.Sprintf("0x%02X,", b))
			}
			cs.WriteString("\n};\n")
		}
		cs.WriteString(fmt.Sprintf("const oled_glyph_t oled_font_%d[] = {\n", fk))
		for i, g := range glyphs {
			cs.WriteString(fmt.Sprintf("    {0x%04X, %d, %d, %d, %s_g%d},\n", g.R, g.W, g.H, g.BPR, fmt.Sprintf("oled_font_%d", fk), i))
		}
		cs.WriteString("};\n")
		cs.WriteString(fmt.Sprintf("const int oled_font_%d_count = %d;\n\n", fk, len(glyphs)))
	}
	cs.WriteString("const oled_glyph_t *oled_font_lookup(uint32_t codepoint, int font_size)\n{\n")
	cs.WriteString("    (void)codepoint;\n    (void)font_size;\n")
	if sizes[8] {
		cs.WriteString("#ifdef OLED_FONT_HAS_8\n")
		cs.WriteString("    if (font_size <= 8) {\n")
		cs.WriteString("        int lo = 0, hi = oled_font_8_count - 1;\n")
		cs.WriteString("        while (lo <= hi) {\n            int mid = (lo + hi) / 2;\n")
		cs.WriteString("            if (oled_font_8[mid].codepoint == codepoint) return &oled_font_8[mid];\n")
		cs.WriteString("            if (oled_font_8[mid].codepoint < codepoint) lo = mid + 1; else hi = mid - 1;\n        }\n")
		cs.WriteString("    }\n#endif\n")
	}
	if sizes[16] {
		cs.WriteString("#ifdef OLED_FONT_HAS_16\n")
		cs.WriteString("    if (font_size > 8) {\n")
		cs.WriteString("        int lo = 0, hi = oled_font_16_count - 1;\n")
		cs.WriteString("        while (lo <= hi) {\n            int mid = (lo + hi) / 2;\n")
		cs.WriteString("            if (oled_font_16[mid].codepoint == codepoint) return &oled_font_16[mid];\n")
		cs.WriteString("            if (oled_font_16[mid].codepoint < codepoint) lo = mid + 1; else hi = mid - 1;\n        }\n")
		cs.WriteString("    }\n#endif\n")
	}
	cs.WriteString("    return NULL;\n}\n")
	return ch.String(), cs.String()
}

func buildOLEDDriverSource(p *Project, slotCount ...int) string {
	w, h := oledFramebufferSizeForProject(p)
	slots := 1
	if len(slotCount) > 0 && slotCount[0] > 0 {
		slots = slotCount[0]
	}
	src := lazyChunkString(lazyAssetKindCodegenTemplates, "oledDriverSource")
	src = strings.ReplaceAll(src, "__OLED_FB_WIDTH__", fmt.Sprintf("%d", w))
	src = strings.ReplaceAll(src, "__OLED_FB_HEIGHT__", fmt.Sprintf("%d", h))
	src = strings.ReplaceAll(src, "__OLED_SLOT_COUNT__", fmt.Sprintf("%d", slots))
	return src
}

func oledSlotCountForProject(p *Project) int {
	if p == nil {
		return 1
	}
	clone := p.DeepCopy()
	g := &genCtx{
		proj:                     clone,
		blockInstances:           map[string]string{},
		modelDefaultInstance:     map[string]string{},
		componentDefaultInstance: map[string]string{},
		componentModelDefault:    map[string]string{},
		componentSlots:           map[string]int{},
		oledSlots:                map[string]int{},
		componentInitCount:       map[string]int{},
		moduleInitCount:          map[string]int{},
	}
	g.prepareLoRaInstances()
	return g.oledSlotCount()
}

func oledGeneratedFiles(p *Project) []GeneratedFile {
	return oledGeneratedFilesWithSlots(p, oledSlotCountForProject(p))
}

func oledGeneratedFilesWithSlots(p *Project, slotCount int) []GeneratedFile {
	fh, fc := buildOLEDFontTables(p)
	return []GeneratedFile{
		{Path: "Core/Inc/oled_font.h", Content: fh},
		{Path: "Core/Src/oled_font.c", Content: fc},
		{Path: "Core/Inc/oled.h", Content: lazyChunkString(lazyAssetKindCodegenTemplates, "oledHeaderSource")},
		{Path: "Core/Src/oled.c", Content: buildOLEDDriverSource(p, slotCount)},
	}
}
