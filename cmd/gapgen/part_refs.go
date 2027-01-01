package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// partRefCSV is one 领域=芯片 or 领域=元器件 row from the validated 81-row
// TileMCU-官方SDK与调用说明补齐清单.csv. Only SDK names and URLs present
// verbatim in that CSV are ever emitted.
type partRefCSV struct {
	Category string // 分类
	Family   string // 代表型号/家族
	SDK      string // 官方SDK/资料
	URL      string // 官方链接1
	URL2     string // 官方链接2
	Usage    string // 调用/学习要点
	Priority string // 优先级
}

// partClassDesc combines the exact (领域,一级分类,二级分类) key from the
// 184-row TileMCU-缺口芯片与元器件分类说明.csv with its 说明/资料需求.
type partClassDesc struct {
	Domain, Cat1, Cat2, Note string
}

// partRefs holds the validated category/family reference library used to
// backfill the 7500 parts catalog without fabricating URLs or SDK names.
type partRefs struct {
	chips     []partRefCSV
	comps     []partRefCSV
	descs     map[string]string
	urls      map[string]bool
	chipRules []partChipRule
}

type partChipRule struct {
	re   *regexp.Regexp
	rule int
}

type partCompRule struct {
	cat2 string
	rule int
}

// verified chip-family patterns. Each pattern is anchored to a token seen in
// the 4000 chip part numbers and maps to one exact 领域=芯片 row of the 81 CSV.
// Never map a family to a link that the CSV did not provide for that family.
var partChipFamilyPatterns = []struct {
	re   string
	rule int
}{
	{`(?i)^(STM32|STM32F103C8T6)`, 0},                                      // STM32F0/F1/F4/G0/H7
	{`(?i)^(CH32|CH32M030K9U7)`, 1},                                       // RISC-V MCU
	{`(?i)^MSPM0`, 2},                                                             // ARM Cortex-M0+ MCU
	{`(?i)^GD32`, 3},                                                              // GD32 MCU
	{`(?i)^(N32|MM32|PY32)`, 4},                                                   // 国产 MCU
	{`(?i)^(W5500|W5100S|W6100)`, 5},                                              // 以太网控制器
	{`(?i)^(INA226|INA219|ADS1115|ADS1232)`, 6},                                   // 电流/电压/ADC 前端
	{`(?i)^(SP3485|MAX485|ISO1042|ADUM1201|ISO7741)`, 7},                         // 隔离/接口
	{`(?i)^(DRV8833|TB6612|A4988|TMC2209)`, 8},                                   // 电机驱动 / 运动控制
	{`(?i)^(BQ76952|BQ40Z50|BQ25895)`, 9},                                        // BMS / 电池管理
	{`(?i)^(W25Q|GD25Q|AT24C|FM24C|MB85RC)`, 10},                                  // 存储 / 日志
	{`(?i)^(ST7789|ILI9341|GC9A01|SSD1306|AW9962)`, 11},                          // 显示驱动 / 背光
	{`(?i)^(MAX98357A|ES8388|PCM5102|INMP441)`, 12},                               // 音频功放 / 编解码
	{`(?i)^(DS1302|DS3231|PCF8563|RX8025)`, 13},                                   // 时钟 / RTC
	{`(?i)^(TXS0108|74LVC|SN74HC4051|ADUM)`, 14},                                  // 隔离/电平转换/模拟开关
	{`(?i)^(SX126|SX127|SX128|NRF24L01|CC2500|SI4463|PAN3029)`, 15},               // 射频 / 无线收发器
}

// verified component category patterns map each 元器件 一级分类 to one exact
// 领域=元器件 row of the 81 CSV. The only CSV link among these rows belongs to
// 音频与振动 (STM32CubeF4) and is kept verbatim.
var partCompCategoryPatterns = []struct {
	cat1 string
	rule int
}{
	{"无源器件", 0},
	{"分立器件", 1},
	{"二极管", 2},
	{"保护器件", 3},
	{"连接器", 4},
	{"开关", 5},
	{"继电器", 5},
	{"光电器件", 6},
	{"音频与振动", 7},
	{"滤波与磁性", 8},
	{"射频元件", 8},
}

func loadPartRefs(sdkCSV, descCSV string) (*partRefs, error) {
	refs := &partRefs{
		descs: map[string]string{},
		urls:  map[string]bool{},
	}
	recs, err := readSimpleCSV(sdkCSV)
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		if len(rec) < 10 {
			continue
		}
		domain := clean(rec[0])
		if domain != "芯片" && domain != "元器件" {
			continue
		}
		u1, u2 := clean(rec[7]), clean(rec[8])
		for _, u := range []string{u1, u2} {
			if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
				refs.urls[u] = true
			}
		}
		entry := partRefCSV{
			Category: clean(rec[1]), Family: clean(rec[2]),
			SDK: clean(rec[6]), URL: u1, URL2: u2,
			Usage: clean(rec[9]),
		}
		if len(rec) > 10 {
			entry.Priority = clean(rec[10])
		}
		if domain == "芯片" {
			refs.chips = append(refs.chips, entry)
		} else {
			refs.comps = append(refs.comps, entry)
		}
	}
	if len(refs.chips) != 16 || len(refs.comps) != 9 {
		return nil, fmt.Errorf("part ref CSV rows: chips=%d comps=%d, want 16 and 9", len(refs.chips), len(refs.comps))
	}
	recs, err = readSimpleCSV(descCSV)
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		if len(rec) < 5 || clean(rec[4]) == "" {
			continue
		}
		key := clean(rec[0]) + "|" + clean(rec[1]) + "|" + clean(rec[2])
		refs.descs[key] = clean(rec[4])
	}
	if len(refs.descs) != 184 {
		return nil, fmt.Errorf("part description CSV rows = %d, want 184", len(refs.descs))
	}
	for i, p := range partChipFamilyPatterns {
		re, err := regexp.Compile(p.re)
		if err != nil {
			return nil, fmt.Errorf("bad chip part pattern %d: %v", i, err)
		}
		if p.rule >= len(refs.chips) {
			return nil, fmt.Errorf("chip part pattern %d rule index %d out of range", i, p.rule)
		}
		refs.chipRules = append(refs.chipRules, partChipRule{re: re, rule: p.rule})
	}
	return refs, nil
}

func (r *partRefs) verifyURL(u string) string {
	if u != "" && r.urls[u] {
		return u
	}
	return ""
}

func (r *partRefs) joinURLs(entry partRefCSV) string {
	u1 := r.verifyURL(entry.URL)
	u2 := r.verifyURL(entry.URL2)
	if u1 == "" {
		return u2
	}
	if u2 != "" && u2 != u1 {
		return u1 + " ; " + u2
	}
	return u1
}

// chipNeedsSDK reports whether a chip subcategory is an active IC that requires
// a datasheet/SDK/HAL rather than a passive/logic/level-shifter part. The
// exceptions follow the verified CSV chip rows 隔离/接口 and
// 隔离/电平转换/模拟开关 ("原厂数据手册（无通用 SDK）" / "无需 SDK").
func chipNeedsSDK(cat1, cat2 string) bool {
	if cat1 == "逻辑器件" || cat1 == "功率半导体" || cat1 == "滤波与 EMI" {
		return false
	}
	switch cat2 {
	case "逻辑门", "电平转换器", "反相器", "触发器", "锁存器",
		"缓冲器/驱动器/收发器", "多路复用器/解码器", "移位寄存器", "计数器/分频器",
		"模拟开关/多路复用器", "数字隔离器", "隔离 CAN/RS485/I2C/SPI", "隔离放大器",
		"RS485 / RS422 收发器", "CAN 收发器", "RS232 收发器", "LIN 收发器",
		"晶体管输出光耦", "逻辑输出光耦", "MOS 输出固态继电器", "可控硅/三端双向光耦",
		"栅极驱动光耦", "SiC 二极管", "SiC MOSFET", "GaN 晶体管",
		"RF 滤波器", "SAW 滤波器", "EMI/RFI 滤波器", "RF 开关", "RF 前端电路":
		return false
	}
	return true
}

// chipUsageNote builds the per-category usage note from the exact 184-row
// 说明/资料需求 plus the verified chip-row 调用/学习要点 when a family matches.
func (r *partRefs) chipUsageNote(p partSpec) string {
	base := r.descs[p.Domain+"|"+p.Category+"|"+p.Subcategory]
	// The 184 CSV has one terse sentence per chip category; expand it using the
	// category-level needs from the same verified documents without inventing
	// per-model facts.
	detail := "数据手册/官方 SDK 或 HAL、初始化序列、关键寄存器、时序与最小参考电路"
	if !chipNeedsSDK(p.Category, p.Subcategory) {
		detail = "数据手册（无需通用 SDK）：电气参数、封装、极性/方向与最小参考电路"
	}
	label := p.Subcategory
	if strings.Contains(label, "运算放大器") {
		label = "运放（运算放大器）"
	}
	note := base + "；" + label + "：" + detail
	if rule, ok := r.matchChipRule(p); ok {
		if rule.Usage != "" {
			note += "；" + rule.Usage
		}
	}
	return note
}

func (r *partRefs) matchChipRule(p partSpec) (partRefCSV, bool) {
	hay := strings.ToUpper(p.Name)
	for _, cr := range r.chipRules {
		if cr.re.MatchString(hay) {
			return r.chips[cr.rule], true
		}
	}
	return partRefCSV{}, false
}

func (r *partRefs) matchCompRule(p partSpec) (partRefCSV, bool) {
	for _, cr := range partCompCategoryPatterns {
		if cr.cat1 == p.Category && cr.rule < len(r.comps) {
			return r.comps[cr.rule], true
		}
	}
	return partRefCSV{}, false
}

// compUsageNote starts from the exact 184-row 不需要 SDK；补电气参数/封装/极性/推荐电路
// and adds the concrete checklist from the 81 CSV 元器件 rows plus subcategory
// specifics so every component carries actionable selection guidance.
func (r *partRefs) compUsageNote(p partSpec) string {
	base := r.descs[p.Domain+"|"+p.Category+"|"+p.Subcategory]
	parts := []string{base}
	if rule, ok := r.matchCompRule(p); ok && rule.Usage != "" {
		parts = append(parts, rule.Usage)
	}
	if extra := componentDetailNote(p.Subcategory); extra != "" {
		parts = append(parts, extra)
	}
	return strings.Join(parts, "；")
}

// componentDetailNote adds only the subcategory-specific checks already spelled
// out in the verified 81 CSV 元器件 rows / 器件说明与官方SDK补齐清单.md.
func componentDetailNote(sub string) string {
	switch {
	case sub == "MLCC 贴片电容" || sub == "薄膜电容" || sub == "贴片电解电容" ||
		sub == "直插电解电容" || sub == "钽电容":
		return "容值/耐压/精度/材质（X7R/X5R/C0G）/ESR/温度系数/极性"
	case strings.Contains(sub, "电阻") || sub == "电位器":
		return "阻值/精度/功率/温漂/耐压"
	case strings.Contains(sub, "电感"):
		return "感值/直流电阻/饱和电流/自谐振频率"
	case strings.Contains(sub, "晶振") || strings.Contains(sub, "谐振器"):
		return "频率/负载电容/精度/温漂/驱动电平"
	case strings.Contains(sub, "连接器") || sub == "排针" || sub == "DC 电源插座" ||
		sub == "FFC/FPC 连接器" || sub == "RJ45 网络连接器" || sub == "SD/TF 卡座" ||
		sub == "SIM 卡座" || sub == "板对板连接器" || sub == "电池连接器" ||
		sub == "线对板连接器" || sub == "螺钉端子台" || sub == "音频连接器":
		return "间距/针数/公母/卧立贴/额定电流/封装 footprint/pin1 标记"
	case sub == "MOSFET":
		return "N/P 沟道/Vds/Vgs/Rds(on)/Id/Pd/栅极阈值/体二极管/栅极驱动与续流保护"
	case sub == "三极管 BJT" || sub == "数字三极管" || sub == "达林顿管/阵列" ||
		sub == "JFET" || sub == "IGBT" || sub == "晶闸管 SCR/模块" || sub == "智能功率模块 IPM":
		return "极性/Vce(Vds)/Vgs/Ic(Id)/Pd/封装/基极(栅极)驱动与保护电路"
	case strings.Contains(sub, "二极管") || sub == "整流桥":
		return "Vr/Vf/If/封装/极性；TVS/ESD 注意结电容，肖特基注意反向漏电"
	case strings.Contains(sub, "保险丝") || sub == "压敏电阻" || sub == "气体放电管 GDT":
		return "工作电压/钳位电压/峰值脉冲功率/结电容/保持电流与动作时间"
	case strings.Contains(sub, "继电器"):
		return "触点形式/额定电流/线圈电压与电流/三极管或 MOS 驱动/续流二极管/隔离间距"
	case strings.Contains(sub, "开关"):
		return "常开常闭/额定电流/自锁复位/上拉与 10–20ms 消抖；编码器 AB 相"
	case strings.Contains(sub, "LED") || strings.Contains(sub, "光源") || sub == "激光二极管":
		return "波长/Vf/If/亮度/视角/极性/限流电阻或恒流驱动"
	case strings.Contains(sub, "红外"):
		return "波长/Vf/If/极性；红外接收头需 38kHz 载波与定时器输入捕获解码"
	case strings.Contains(sub, "光电"):
		return "波长/响应度/暗电流/极性/上拉或跨阻放大电路"
	case strings.Contains(sub, "蜂鸣器") || sub == "扬声器" || sub == "麦克风" ||
		sub == "MEMS 麦克风" || sub == "振动马达":
		return "阻抗/额定功率/灵敏度/极性/驱动方式（有源蜂鸣器 GPIO，无源需 PWM；马达加驱动管与续流）"
	case sub == "铁氧体磁珠" || sub == "共模滤波器":
		return "阻抗@100MHz/共模阻抗/额定电流/直流电阻与 50Ω 布局"
	case sub == "天线" || sub == "射频线缆/转接":
		return "频段/增益/VSWR/阻抗匹配/50Ω 微带与最短回流路径"
	}
	return ""
}

// activeChipSubcategories preserves the 47 active IC subcategories (1631 parts)
// of the shipped 7500-part catalog. The remaining 28 chip subcategories are
// hardware peripheral / passivity parts that carry no MCU register interface.
var activeChipSubcategories = map[string]bool{
	"ADC 模数转换器": true, "CAN 控制器": true, "CPLD / FPGA": true,
	"DAC 数模转换器": true, "DDR SDRAM": true, "DSP / DSC": true,
	"EEPROM": true, "FRAM": true, "I/O 扩展器": true, "LCD 驱动 IC": true,
	"NAND Flash": true, "NOR Flash": true, "OLED 驱动 IC": true,
	"PSRAM": true, "RF 开关": true, "RF 收发器 IC": true,
	"RF 放大器/LNA/PA": true, "RF 杂项 IC": true, "RF 调制解调器": true,
	"RFID 芯片": true, "SDRAM": true, "SRAM": true, "UART 接口": true,
	"USB Hub 控制器": true, "USB PD 控制器": true, "USB 转串口/桥接": true,
	"eMMC": true, "专用 ADC/DAC": true, "专用接口 IC": true,
	"专用电源管理 IC": true, "串行器/解串器 SerDes": true, "以太网控制器": true,
	"以太网收发器/PHY": true, "信号缓冲/中继/分配": true, "安全认证/加密 IC": true,
	"实时时钟 RTC": true, "微控制器 MCU/MPU/SoC": true, "数字电位器": true,
	"数码管驱动 IC": true, "无刷直流 BLDC 驱动": true, "时钟发生器/PLL/频率合成": true,
	"有刷直流电机驱动": true, "模拟前端 AFE": true, "步进电机驱动": true,
	"电池管理/BMS": true, "电能计量 IC": true, "直接数字合成 DDS": true,
}

// partLCSCPage is the LCSC selection reference bound to each part. It is kept
// strictly in datasheet/usageNote (never in officialUrl unless a verified CSV
// link exists) so the shipped catalog's selection index stays reproducible.
func partLCSCPage(p partSpec) string {
	if p.LCSC == "" {
		return ""
	}
	return "https://www.lcsc.com/product-detail/" + p.LCSC + ".html"
}

// fillPartRef attaches the validated structured reference fields to one part,
// preserving the enriched native/browser catalog fields (LCSC selection page,
// driver status) while adding verified official + community references.
func fillPartRef(p *partSpec, refs *partRefs) {
	lcscPage := partLCSCPage(*p)
	// LCSC product-detail HTML pages are selection references, never a
	// datasheet or official URL (verified PDFs are bound by the datasheet
	// post-processing step); keep the LCSC clue only in usageNote.
	if p.Domain == "元器件" {
		p.NeedsSDK = false
		p.OfficialSDK = "不需要 SDK"
		p.DriverDir = "无（分立/无源/逻辑器件，无需专用 MCU 驱动）"
		p.UsageNote = refs.compUsageNote(*p)
		if rule, ok := refs.matchCompRule(*p); ok {
			p.OfficialURL = refs.joinURLs(rule)
		}
		return
	}
	p.NeedsSDK = chipNeedsActivePart(*p)
	if !p.NeedsSDK {
		p.Datasheet = ""
		p.OfficialSDK = "无需 MCU SDK（仅选型/参数；无 MCU 可编程主机接口）"
		p.DriverDir = "无（逻辑/分立/接口电路，无需专用 MCU 驱动）"
		p.UsageNote = refs.chipUsageNote(*p)
		return
	}
	p.DriverDir = "未移植（该型号专用驱动未接入）"
	p.OfficialSDK = "未取得（需该型号原厂 SDK/寄存器手册）"
	p.UsageNote = "需按型号官方数据手册/SDK核对初始化序列、寄存器/协议帧与错误处理后再移植"
	if lcscPage != "" {
		p.UsageNote += "；第三方资料线索（仅选型参考，非原厂官方数据手册）：" + lcscPage
	}
	if rule, ok := refs.matchChipRule(*p); ok {
		if u := refs.joinURLs(rule); u != "" {
			p.OfficialSDK = rule.SDK
			p.OfficialURL = appendOfficialURL(p.OfficialURL, u)
			if rule.Usage != "" {
				p.UsageNote = refs.chipUsageNote(*p)
			}
		}
	}
}

// chipNeedsActivePart reproduces the shipped 1631/4000 active-chip split: a
// chip needs a dedicated MCU SDK/register port only when its subcategory is one
// of the 47 active families AND its bus is a real programmable interface (or an
// unverified interface inside a family whose parts are all active). Passive /
// power / analog peripheral chips stay "不需要 SDK".
func chipNeedsActivePart(p partSpec) bool {
	if !activeChipSubcategories[p.Subcategory] {
		return false
	}
	iface := p.Interface
	// GPIO/PWM motor drivers and LVDS buffers are pin/power-level hardware,
	// not register-programmable ICs (PLL/clock generators are still active).
	if iface == "GPIO/PWM" || iface == "PWM" ||
		(iface == "LVDS" && p.Subcategory == "信号缓冲/中继/分配") {
		return false
	}
	for _, bus := range []string{"SPI", "I2C", "UART", "USB", "Ethernet", "Parallel", "I2S",
		"LVDS", "MIPI", "PCIe", "SDIO", "JTAG", "1-Wire", "GPIO", "DAC", "ADC", "RSD"} {
		if strings.Contains(iface, bus) {
			return true
		}
	}
	// Unverified-interface parts are active only when every member of their
	// subcategory is a programmable part (e.g. CPLD/FPGA, DDR SDRAM, memory).
	switch p.Subcategory {
	case "CPLD / FPGA", "DDR SDRAM", "SDRAM", "eMMC", "RF 杂项 IC",
		"LCD 驱动 IC", "OLED 驱动 IC", "数码管驱动 IC", "实时时钟 RTC",
		"时钟发生器/PLL/频率合成", "CAN 控制器", "RF 收发器 IC",
		"RF 调制解调器", "专用接口 IC", "串行器/解串器 SerDes",
		"以太网收发器/PHY", "NAND Flash", "PSRAM", "SRAM", "UART 接口":
		return true
	case "USB 转串口/桥接":
		// Only the three PD/charging-controller bridges in this subcategory
		// were triaged as active in the delivered catalog.
		return p.Name == "HUSB238_002DD" || p.Name == "FP6601AP5" || p.Name == "RH7901"
	}
	return false
}

func appendOfficialURL(existing, add string) string {
	for _, u := range strings.Split(existing, " ; ") {
		if u == add {
			return existing
		}
	}
	if existing == "" {
		return add
	}
	return existing + " ; " + add
}

func reportPartRefStats(parts []partSpec) {
	usage, sdk, url, needs := 0, 0, 0, 0
	chipNeeds, chipNo, compNeeds := 0, 0, 0
	noURL := map[string]int{}
	for _, p := range parts {
		if p.UsageNote != "" {
			usage++
		}
		if p.OfficialSDK != "" && p.OfficialSDK != "不需要 SDK" {
			sdk++
		}
		if p.OfficialURL != "" {
			url++
		} else {
			noURL[p.Domain+"/"+p.Category+"/"+p.Subcategory]++
		}
		if p.NeedsSDK {
			needs++
		}
		if p.Domain == "芯片" {
			if p.NeedsSDK {
				chipNeeds++
			} else {
				chipNo++
			}
		} else if p.NeedsSDK {
			compNeeds++
		}
	}
	keys := make([]string, 0, len(noURL))
	for k := range noURL {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Printf("gapgen: part refs UsageNote=%d/%d OfficialSDK(non-None)=%d OfficialURL=%d NeedsSDK=%d (chip true=%d false=%d comp true=%d)\n",
		usage, len(parts), sdk, url, needs, chipNeeds, chipNo, compNeeds)
	fmt.Printf("gapgen: noURL categories=%d\n", len(keys))
	for _, k := range keys {
		fmt.Printf("  %s %d\n", k, noURL[k])
	}
}

var _ = csv.NewReader
var _ = os.Open
