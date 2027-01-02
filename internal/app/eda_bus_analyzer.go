//go:build !js || import_worker

package app

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// EDA 总线自动识别：把原理图里的网络名 / 器件引脚 / MCU 复用引脚还原为
// I2C、SPI、UART 总线配置，供 EDA 导入直接生成对应的总线初始化积木。
// 只依赖解析后的 JLCEDAProject，不绑定某一种 EDA 文件格式，因此嘉立创
// 专业版 .eprj3、标准版 JSON 与 KiCad .kicad_sch 共用同一套识别逻辑。

type edaBus struct {
	Kind     string                       // i2c / spi / uart
	Instance string                       // I2C1 / SPI1 / USART2 ...
	Pins     map[string]string            // scl/sda, sck/mosi/miso/cs, tx/rx -> GPIO
	Nets     map[string]string            // 同角色对应网络名
	Refs     []string                     // 关联的外设位号
	RefPins  map[string]map[string]string // 位号 -> 该器件独立引脚（如多从机 SPI 各自的 CS）
}

type edaBusAnalysis struct {
	Buses []edaBus
	Notes []string
}

func (a *edaBusAnalysis) find(kind, ref string) *edaBus {
	if a == nil || strings.TrimSpace(ref) == "" {
		return nil
	}
	for i := range a.Buses {
		if a.Buses[i].Kind != kind {
			continue
		}
		for _, r := range a.Buses[i].Refs {
			if strings.EqualFold(r, ref) {
				return &a.Buses[i]
			}
		}
	}
	return nil
}

// pinsForRef 返回某个外设实际接入的总线引脚：共享总线沿用公共引脚，
// 但 SPI 多从机各自的 CS 会覆盖为当前器件自己的片选脚，避免 OLED
// 误用同一总线上其他器件（如 Flash）的 CS。
func (a *edaBusAnalysis) pinsForRef(kind, ref string) map[string]string {
	b := a.find(kind, ref)
	if b == nil {
		return nil
	}
	pins := make(map[string]string, len(b.Pins))
	for k, v := range b.Pins {
		pins[k] = v
	}
	if len(b.RefPins) > 0 {
		for r, rp := range b.RefPins {
			if !strings.EqualFold(r, strings.TrimSpace(ref)) {
				continue
			}
			for k, v := range rp {
				if strings.TrimSpace(v) != "" {
					pins[k] = v
				}
			}
			break
		}
	}
	return pins
}

func (a *edaBusAnalysis) findByPins(kind string, pins map[string]string) *edaBus {
	if a == nil {
		return nil
	}
	for i := range a.Buses {
		b := &a.Buses[i]
		if b.Kind != kind {
			continue
		}
		match := true
		checked := 0
		for role, want := range pins {
			want = strings.ToUpper(strings.TrimSpace(want))
			if want == "" || want == "-" {
				continue
			}
			checked++
			if strings.ToUpper(strings.TrimSpace(b.Pins[role])) != want {
				match = false
				break
			}
		}
		if match && checked > 0 {
			return b
		}
	}
	return nil
}

var (
	edaI2CSCLRe = regexp.MustCompile(`(?i)^(?:I2C[_-]?[0-9]*[_-]?)?SCL(?:[_-]?[0-9]+)?$`)
	edaI2CSDARe = regexp.MustCompile(`(?i)^(?:I2C[_-]?[0-9]*[_-]?)?SDA(?:[_-]?[0-9]+)?$`)

	edaSPISCKRe  = regexp.MustCompile(`(?i)^(?:SPI[_-]?[0-9]*[_-]?)?(?:SCK|SCLK)(?:[_-]?[0-9]+)?$`)
	edaSPIMOSIRe = regexp.MustCompile(`(?i)^(?:SPI[_-]?[0-9]*[_-]?)?(?:MOSI|SDI|DIN|SI)(?:[_-]?[0-9]+)?$`)
	edaSPIMISORe = regexp.MustCompile(`(?i)^(?:SPI[_-]?[0-9]*[_-]?)?(?:MISO|SDO|DO|SO)(?:[_-]?[0-9]+)?$`)
	edaSPICSRe   = regexp.MustCompile(`(?i)^(?:SPI[_-]?[0-9]*[_-]?)?(?:CS|NSS|SS|SCS|CSN|FCS)(?:[_-]?[0-9]+)?$`)

	edaUARTTXRe = regexp.MustCompile(`(?i)^(?:(?:MCU|UART|USART)[_-]?[0-9]*[_-]?)?(?:TX|TXD)(?:[_-]?[0-9]+)?$`)
	edaUARTRXRe = regexp.MustCompile(`(?i)^(?:(?:MCU|UART|USART)[_-]?[0-9]*[_-]?)?(?:RX|RXD)(?:[_-]?[0-9]+)?$`)
)

func edaToken(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func edaRoleI2C(raw string) string {
	u := edaToken(raw)
	if u == "" {
		return ""
	}
	if edaI2CSCLRe.MatchString(u) {
		return "scl"
	}
	if edaI2CSDARe.MatchString(u) {
		return "sda"
	}
	return ""
}

func edaRoleSPI(raw string) string {
	u := edaToken(raw)
	if u == "" {
		return ""
	}
	switch {
	case edaSPISCKRe.MatchString(u):
		return "sck"
	case edaSPIMOSIRe.MatchString(u):
		return "mosi"
	case edaSPIMISORe.MatchString(u):
		return "miso"
	case edaSPICSRe.MatchString(u):
		return "cs"
	}
	return ""
}

func edaRoleUART(raw string) string {
	u := edaToken(raw)
	if u == "" {
		return ""
	}
	if edaUARTTXRe.MatchString(u) {
		return "tx"
	}
	if edaUARTRXRe.MatchString(u) {
		return "rx"
	}
	return ""
}

// edaBusNetIndex 从带编号的网络名中提取总线序号（如 I2C2_SCL -> 2、SCL1 -> 1）。
func edaBusNetIndex(raw string) int {
	u := edaToken(raw)
	for i := 0; i < len(u); i++ {
		if u[i] < '0' || u[i] > '9' {
			continue
		}
		j := i
		for j < len(u) && u[j] >= '0' && u[j] <= '9' {
			j++
		}
		n := 0
		for _, ch := range u[i:j] {
			n = n*10 + int(ch-'0')
			if n > 99 {
				break
			}
		}
		return n
	}
	return 0
}

type edaPinPairMap struct {
	tx, rx   string
	instance string
}

type edaSPIPinMap struct {
	sck, mosi, miso, cs string
	instance            string
}

type edaI2CPinMap struct {
	scl, sda string
	instance string
}

var edaI2CMaps = []edaI2CPinMap{
	{scl: "PB6", sda: "PB7", instance: "I2C1"},
	{scl: "PB8", sda: "PB9", instance: "I2C1"},
	{scl: "PB10", sda: "PB11", instance: "I2C2"},
	{scl: "PA8", sda: "PC9", instance: "I2C3"},
}

var edaSPIMaps = []edaSPIPinMap{
	{sck: "PA5", mosi: "PA7", miso: "PA6", cs: "PA4", instance: "SPI1"},
	{sck: "PB13", mosi: "PB15", miso: "PB14", cs: "PB12", instance: "SPI2"},
	{sck: "PB3", mosi: "PB5", miso: "PB4", cs: "PA15", instance: "SPI3"},
	{sck: "PC10", mosi: "PC12", miso: "PC11", cs: "", instance: "SPI3"},
}

var edaUARTMaps = []edaPinPairMap{
	{tx: "PA9", rx: "PA10", instance: "USART1"},
	{tx: "PB6", rx: "PB7", instance: "USART1"},
	{tx: "PA2", rx: "PA3", instance: "USART2"},
	{tx: "PB10", rx: "PB11", instance: "USART3"},
	{tx: "PC10", rx: "PC11", instance: "UART4"},
	{tx: "PC12", rx: "PD2", instance: "UART5"},
	{tx: "PC6", rx: "PC7", instance: "USART6"},
}

func edaBusInstanceForI2C(scl, sda string, used map[string]bool) string {
	for _, m := range edaI2CMaps {
		if m.scl == scl && m.sda == sda && !used[m.instance] {
			return m.instance
		}
	}
	return edaNextFreeInstance("I2C", used)
}

func edaBusInstanceForSPI(pins map[string]string, used map[string]bool) string {
	sck := strings.ToUpper(pins["sck"])
	mosi := strings.ToUpper(pins["mosi"])
	miso := strings.ToUpper(pins["miso"])
	for _, m := range edaSPIMaps {
		if sck != m.sck {
			continue
		}
		if (mosi == "" || mosi == m.mosi) && (miso == "" || miso == m.miso) && !used[m.instance] {
			return m.instance
		}
	}
	return edaNextFreeInstance("SPI", used)
}

// edaResolveUART 根据 STM32 常见复用引脚确定 UART 实例和 TX/RX 方向。
// 如果两个引脚命中已知硬件串口，优先采用硬件外设的 TX/RX 定义；否则采用
// 调用方给出的方向（例如外设 TXD 接到 MCU 的哪一脚）。
func edaResolveUART(gpioA, gpioB, fallbackTx, fallbackRx string, used map[string]bool) (instance, tx, rx string) {
	a := strings.ToUpper(strings.TrimSpace(gpioA))
	b := strings.ToUpper(strings.TrimSpace(gpioB))
	for _, m := range edaUARTMaps {
		if (m.tx == a && m.rx == b) || (m.tx == b && m.rx == a) {
			return m.instance, m.tx, m.rx
		}
	}
	tx = strings.ToUpper(strings.TrimSpace(fallbackTx))
	rx = strings.ToUpper(strings.TrimSpace(fallbackRx))
	if tx == "" {
		tx = a
	}
	if rx == "" {
		rx = b
	}
	if rx == tx {
		rx = ""
	}
	// 无法匹配硬件串口时选一个未使用的实例，避免多条串口生成重复的 USART1。
	for _, name := range []string{"USART1", "USART2", "USART3", "UART4", "UART5", "USART6"} {
		if !used[name] {
			return name, tx, rx
		}
	}
	return "USART1", tx, rx
}

func edaNextFreeInstance(prefix string, used map[string]bool) string {
	for i := 1; i <= 9; i++ {
		name := fmt.Sprintf("%s%d", prefix, i)
		if !used[name] {
			return name
		}
	}
	return prefix + "1"
}

// edaAnalyzeBuses 结合网络表与器件引脚识别 I2C / SPI / UART 总线。
func edaAnalyzeBuses(doc *JLCEDAProject, mcuIndex int, netToMCUPin map[string]string) edaBusAnalysis {
	var out edaBusAnalysis
	if doc == nil {
		return out
	}
	upperNetToPin := map[string]string{}
	for k, v := range netToMCUPin {
		upperNetToPin[strings.ToUpper(strings.TrimSpace(k))] = strings.ToUpper(strings.TrimSpace(v))
	}
	gpioForNet := func(net string) string {
		key := strings.ToUpper(strings.TrimSpace(net))
		if key == "" {
			return ""
		}
		if g, ok := upperNetToPin[key]; ok {
			return g
		}
		if g := jlcGPIOPinName(net); g != "" {
			return strings.ToUpper(g)
		}
		return ""
	}

	usedI2C := map[string]bool{}
	usedSPI := map[string]bool{}
	usedUART := map[string]bool{}
	// 保留原始类型，避免同一条总线被器件扫描和网络扫描重复生成。
	var i2cBuses, spiBuses, uartBuses []edaBus

	addI2C := func(pins, nets map[string]string, ref string) {
		scl, sda := pins["scl"], pins["sda"]
		if scl == "" || sda == "" || scl == sda {
			return
		}
		for i := range i2cBuses {
			b := &i2cBuses[i]
			if b.Pins["scl"] == scl && b.Pins["sda"] == sda {
				edaMergeBusRef(b, ref)
				edaMergeBusNets(b, nets)
				return
			}
		}
		inst := edaBusInstanceForI2C(scl, sda, usedI2C)
		usedI2C[inst] = true
		b := edaBus{Kind: "i2c", Instance: inst, Pins: map[string]string{"scl": scl, "sda": sda}, Nets: map[string]string{}}
		edaMergeBusNets(&b, nets)
		edaMergeBusRef(&b, ref)
		i2cBuses = append(i2cBuses, b)
	}
	addSPI := func(pins, nets map[string]string, ref string) {
		sck := pins["sck"]
		if sck == "" || (pins["mosi"] == "" && pins["miso"] == "" && pins["cs"] == "") {
			return
		}
		keyPins := map[string]string{"sck": sck, "mosi": pins["mosi"], "miso": pins["miso"], "cs": pins["cs"]}
		edaSameOptional := func(a, b string) bool {
			return a == "" || b == "" || strings.EqualFold(a, b)
		}
		for i := range spiBuses {
			b := &spiBuses[i]
			if b.Pins["sck"] == sck &&
				edaSameOptional(b.Pins["mosi"], pins["mosi"]) &&
				edaSameOptional(b.Pins["miso"], pins["miso"]) {
				// 同一组时钟/数据线挂多个 SPI 器件时，按器件记录各自的 CS，
				// 公共总线只保留首个片选；OLED 等器件会通过 pinsForRef 取回自己的 CS。
				for _, role := range []string{"mosi", "miso", "cs"} {
					if b.Pins[role] == "" && pins[role] != "" {
						b.Pins[role] = pins[role]
					}
				}
				edaMergeBusRef(b, ref)
				edaMergeBusNets(b, nets)
				edaSetBusRefPins(b, ref, pins)
				return
			}
		}
		inst := edaBusInstanceForSPI(keyPins, usedSPI)
		usedSPI[inst] = true
		b := edaBus{Kind: "spi", Instance: inst, Pins: keyPins, Nets: map[string]string{}}
		edaMergeBusNets(&b, nets)
		edaMergeBusRef(&b, ref)
		edaSetBusRefPins(&b, ref, pins)
		spiBuses = append(spiBuses, b)
	}
	addUART := func(gpioA, gpioB, fallbackTx, fallbackRx string, nets map[string]string, ref string) {
		if gpioA == "" || gpioB == "" || gpioA == gpioB {
			return
		}
		inst, tx, rx := edaResolveUART(gpioA, gpioB, fallbackTx, fallbackRx, usedUART)
		if tx == "" || rx == "" {
			return
		}
		for i := range uartBuses {
			b := &uartBuses[i]
			if b.Pins["tx"] == tx && b.Pins["rx"] == rx {
				edaMergeBusRef(b, ref)
				edaMergeBusNets(b, nets)
				return
			}
		}
		// 同实例已被其他引脚占用时改用下一个空闲串口。
		if usedUART[inst] {
			inst, _ = edaNextFreeUART(usedUART)
		}
		usedUART[inst] = true
		b := edaBus{Kind: "uart", Instance: inst, Pins: map[string]string{"tx": tx, "rx": rx}, Nets: map[string]string{}}
		edaMergeBusNets(&b, nets)
		edaMergeBusRef(&b, ref)
		uartBuses = append(uartBuses, b)
	}

	// 1) 逐个外设器件按引脚名 / 引脚网络识别总线，能保留 TX/RX 方向与器件关联。
	for ci := range doc.Components {
		if ci == mcuIndex {
			continue
		}
		c := &doc.Components[ci]
		i2cPins := map[string]string{}
		i2cNets := map[string]string{}
		spiPins := map[string]string{}
		spiNets := map[string]string{}
		uartPins := map[string]string{}
		uartNets := map[string]string{}
		for _, pin := range c.Pins {
			gpio := gpioForNet(pin.Net)
			if gpio == "" {
				continue
			}
			roleSource := pin.Name
			netRoleSource := pin.Net
			if role := edaRoleI2C(roleSource); role != "" {
				if i2cPins[role] == "" {
					i2cPins[role] = gpio
					i2cNets[role] = pin.Net
				}
				continue
			}
			if role := edaRoleI2C(netRoleSource); role != "" {
				if i2cPins[role] == "" {
					i2cPins[role] = gpio
					i2cNets[role] = pin.Net
				}
				continue
			}
			if role := edaRoleSPI(roleSource); role != "" {
				if spiPins[role] == "" {
					spiPins[role] = gpio
					spiNets[role] = pin.Net
				}
				continue
			}
			if role := edaRoleSPI(netRoleSource); role != "" {
				if spiPins[role] == "" {
					spiPins[role] = gpio
					spiNets[role] = pin.Net
				}
				continue
			}
			if role := edaRoleUART(roleSource); role != "" {
				if uartPins[role] == "" {
					uartPins[role] = gpio
					uartNets[role] = pin.Net
				}
				continue
			}
			if role := edaRoleUART(netRoleSource); role != "" {
				if uartPins[role] == "" {
					uartPins[role] = gpio
					uartNets[role] = pin.Net
				}
			}
		}
		if len(i2cPins) == 2 {
			addI2C(i2cPins, i2cNets, c.Ref)
		}
		if spiPins["sck"] != "" && (spiPins["mosi"] != "" || spiPins["miso"] != "" || spiPins["cs"] != "") {
			addSPI(spiPins, spiNets, c.Ref)
		}
		if uartPins["tx"] != "" && uartPins["rx"] != "" {
			// 外设 TXD 接 MCU RX、外设 RXD 接 MCU TX；若引脚能匹配硬件串口，方向会被校正。
			addUART(uartPins["tx"], uartPins["rx"], uartPins["rx"], uartPins["tx"], uartNets, c.Ref)
		}
	}

	// 2) 网络标签兜底：有些工程外设引脚名只有 1/2/3，但网络名已写明 SCL/SDA、SCLK/MOSI 等。
	netSet := map[string]string{} // uppercase -> canonical name
	addNet := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToUpper(name)
		if _, ok := netSet[key]; !ok {
			netSet[key] = name
		}
	}
	for _, n := range doc.Nets {
		addNet(n.Name)
	}
	for n := range netToMCUPin {
		addNet(n)
	}
	for _, c := range doc.Components {
		for _, pin := range c.Pins {
			addNet(pin.Net)
		}
	}
	netNames := make([]string, 0, len(netSet))
	for key := range netSet {
		netNames = append(netNames, key)
	}
	sort.Strings(netNames)

	i2cGroups := map[int]map[string]edaNamedSignal{}
	spiGroups := map[int]map[string]edaNamedSignal{}
	uartGroups := map[int]map[string]edaNamedSignal{}
	addNamed := func(groups map[int]map[string]edaNamedSignal, idx int, role, gpio, net string) {
		if groups[idx] == nil {
			groups[idx] = map[string]edaNamedSignal{}
		}
		if _, exists := groups[idx][role]; !exists {
			groups[idx][role] = edaNamedSignal{gpio: gpio, net: netSet[strings.ToUpper(net)]}
		}
	}
	for _, key := range netNames {
		gpio := gpioForNet(key)
		if gpio == "" {
			continue
		}
		idx := edaBusNetIndex(key)
		if role := edaRoleI2C(key); role != "" {
			addNamed(i2cGroups, idx, role, gpio, key)
			continue
		}
		if role := edaRoleSPI(key); role != "" {
			addNamed(spiGroups, idx, role, gpio, key)
			continue
		}
		if role := edaRoleUART(key); role != "" {
			addNamed(uartGroups, idx, role, gpio, key)
		}
	}
	i2cNamedOK := false
	for _, k := range edaNamedGroupKeys(i2cGroups) {
		g := i2cGroups[k]
		if g["scl"].gpio == "" || g["sda"].gpio == "" {
			continue
		}
		addI2C(
			map[string]string{"scl": g["scl"].gpio, "sda": g["sda"].gpio},
			map[string]string{"scl": g["scl"].net, "sda": g["sda"].net},
			"",
		)
		i2cNamedOK = true
	}
	if !i2cNamedOK {
		i2cNamed := edaMergeNamedGroups(i2cGroups)
		if i2cNamed["scl"].gpio != "" && i2cNamed["sda"].gpio != "" {
			addI2C(
				map[string]string{"scl": i2cNamed["scl"].gpio, "sda": i2cNamed["sda"].gpio},
				map[string]string{"scl": i2cNamed["scl"].net, "sda": i2cNamed["sda"].net},
				"",
			)
		}
	}
	spiNamedOK := false
	for _, k := range edaNamedGroupKeys(spiGroups) {
		g := spiGroups[k]
		if g["sck"].gpio == "" || (g["mosi"].gpio == "" && g["miso"].gpio == "" && g["cs"].gpio == "") {
			continue
		}
		addSPI(
			map[string]string{
				"sck": g["sck"].gpio, "mosi": g["mosi"].gpio,
				"miso": g["miso"].gpio, "cs": g["cs"].gpio,
			},
			map[string]string{
				"sck": g["sck"].net, "mosi": g["mosi"].net,
				"miso": g["miso"].net, "cs": g["cs"].net,
			},
			"",
		)
		spiNamedOK = true
	}
	if !spiNamedOK {
		spiNamed := edaMergeNamedGroups(spiGroups)
		if spiNamed["sck"].gpio != "" && (spiNamed["mosi"].gpio != "" || spiNamed["miso"].gpio != "" || spiNamed["cs"].gpio != "") {
			addSPI(
				map[string]string{
					"sck": spiNamed["sck"].gpio, "mosi": spiNamed["mosi"].gpio,
					"miso": spiNamed["miso"].gpio, "cs": spiNamed["cs"].gpio,
				},
				map[string]string{
					"sck": spiNamed["sck"].net, "mosi": spiNamed["mosi"].net,
					"miso": spiNamed["miso"].net, "cs": spiNamed["cs"].net,
				},
				"",
			)
		}
	}
	uartNamedOK := false
	for _, k := range edaNamedGroupKeys(uartGroups) {
		g := uartGroups[k]
		if g["tx"].gpio == "" || g["rx"].gpio == "" {
			continue
		}
		// 网络标签通常以 MCU 视角命名：TX 为 MCU 发送脚、RX 为接收脚；命中硬件串口时会自动校正。
		addUART(g["tx"].gpio, g["rx"].gpio, g["tx"].gpio, g["rx"].gpio,
			map[string]string{"tx": g["tx"].net, "rx": g["rx"].net}, "")
		uartNamedOK = true
	}
	if !uartNamedOK {
		uartNamed := edaMergeNamedGroups(uartGroups)
		if uartNamed["tx"].gpio != "" && uartNamed["rx"].gpio != "" {
			// 网络标签通常以 MCU 视角命名：TX 为 MCU 发送脚、RX 为接收脚；命中硬件串口时会自动校正。
			addUART(uartNamed["tx"].gpio, uartNamed["rx"].gpio, uartNamed["tx"].gpio, uartNamed["rx"].gpio,
				map[string]string{"tx": uartNamed["tx"].net, "rx": uartNamed["rx"].net}, "")
		}
	}

	// 输出顺序固定：I2C → SPI → UART，便于报告和测试稳定。
	buses := append(append(append([]edaBus{}, i2cBuses...), spiBuses...), uartBuses...)
	out.Buses = buses
	for _, b := range buses {
		out.Notes = append(out.Notes, edaBusSummary(b))
	}
	return out
}

func edaNextFreeUART(used map[string]bool) (string, bool) {
	for _, name := range []string{"USART1", "USART2", "USART3", "UART4", "UART5", "USART6"} {
		if !used[name] {
			return name, true
		}
	}
	return "", false
}

type edaNamedSignal struct {
	gpio string
	net  string
}

func edaNamedGroupKeys(groups map[int]map[string]edaNamedSignal) []int {
	keys := make([]int, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}

// edaMergeNamedGroups 把带序号的网络标签组（如 I2C1_SCL / I2C2_SCL）合并成单组信号；
// 同一角色优先保留序号最小的已连接信号。
func edaMergeNamedGroups(groups map[int]map[string]edaNamedSignal) map[string]edaNamedSignal {
	if len(groups) == 0 {
		return nil
	}
	if len(groups) == 1 {
		for _, g := range groups {
			return g
		}
	}
	out := map[string]edaNamedSignal{}
	keys := make([]int, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		for role, sig := range groups[k] {
			if existing, ok := out[role]; !ok || existing.gpio == "" {
				out[role] = sig
			}
		}
	}
	return out
}

func edaMergeBusRef(b *edaBus, ref string) {
	ref = strings.TrimSpace(ref)
	if b == nil || ref == "" {
		return
	}
	for _, r := range b.Refs {
		if strings.EqualFold(r, ref) {
			return
		}
	}
	b.Refs = append(b.Refs, ref)
}

func edaSetBusRefPins(b *edaBus, ref string, pins map[string]string) {
	ref = strings.TrimSpace(ref)
	if b == nil || ref == "" || len(pins) == 0 {
		return
	}
	if b.RefPins == nil {
		b.RefPins = map[string]map[string]string{}
	}
	key := strings.ToUpper(ref)
	cp := map[string]string{}
	for role, gpio := range pins {
		gpio = strings.ToUpper(strings.TrimSpace(gpio))
		if gpio != "" {
			cp[role] = gpio
		}
	}
	if len(cp) == 0 {
		return
	}
	b.RefPins[key] = cp
}

func edaMergeBusNets(b *edaBus, nets map[string]string) {
	if b == nil || len(nets) == 0 {
		return
	}
	if b.Nets == nil {
		b.Nets = map[string]string{}
	}
	for role, net := range nets {
		net = strings.TrimSpace(net)
		if net != "" && b.Nets[role] == "" {
			b.Nets[role] = net
		}
	}
}

func edaBusSummary(b edaBus) string {
	switch b.Kind {
	case "i2c":
		return fmt.Sprintf("识别 I2C 总线 %s：SCL=%s，SDA=%s", b.Instance, b.Pins["scl"], b.Pins["sda"])
	case "spi":
		parts := []string{"SCK=" + b.Pins["sck"]}
		if b.Pins["mosi"] != "" {
			parts = append(parts, "MOSI="+b.Pins["mosi"])
		}
		if b.Pins["miso"] != "" {
			parts = append(parts, "MISO="+b.Pins["miso"])
		}
		if b.Pins["cs"] != "" {
			parts = append(parts, "CS="+b.Pins["cs"])
		}
		return fmt.Sprintf("识别 SPI 总线 %s：%s", b.Instance, strings.Join(parts, "，"))
	case "uart":
		return fmt.Sprintf("识别串口 %s：TX=%s，RX=%s", b.Instance, b.Pins["tx"], b.Pins["rx"])
	}
	return ""
}
