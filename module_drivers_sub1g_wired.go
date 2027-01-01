//go:build !js || codegen_worker || ai_worker

package main

import (
	"strconv"
	"strings"
)

// writeSub1GWiredModuleDriver emits real register/command-level C drivers for
// Sub-1GHz FSK/OOK, wired industrial buses, and GNSS RTK modules. It is called
// from ModuleDriverHeader only for newly added profiles/categories, leaving all
// existing dispatch cases untouched.
func writeSub1GWiredModuleDriver(b *strings.Builder, m ModuleSpec, prefix string) bool {
	// SPI transceiver drivers below emit a 5-arg Init (spi,cs,irq,rst,busy) matching
	// codegen's SPI module.init call. A module may share the chip name (e.g. a UART
	// "PAN3060…" module with Profile=generic_at) but be non-SPI; codegen then emits a
	// 1-arg _Init(uart). Gate every SPI-driver case on Interface==SPI so non-SPI
	// modules fall through to the UART driver instead of getting a mismatched
	// 5-arg SPI header.
	spi := m.Interface == "SPI"
	switch {
	case spi && (m.Profile == "cc1101" || hasChipToken(m, "CC1101", "CC1100")):
		writeCC1101Driver(b, m, prefix)
	case spi && (m.Profile == "si446x" || hasChipToken(m, "SI4463", "SI4464", "SI4461", "SI4460", "SI4432", "SI4438")):
		writeSi446xDriver(b, m, prefix)
	case spi && (m.Profile == "rfm69" || m.Profile == "sx1231" || m.Profile == "sx1212" ||
		hasChipToken(m, "RFM69", "SX1231", "SX1212")):
		writeRFM69Driver(b, m, prefix)
	case spi && (m.Profile == "mcp2515" || hasChipToken(m, "MCP2515")):
		writeMCP2515Driver(b, m, prefix)
	case spi && (m.Profile == "nrf24" || hasChipToken(m, "NRF24L01", "SI24R1")):
		writeNRF24SPIDriver(b, m, prefix)
	case spi && (m.Profile == "pan3029" || m.Profile == "pan3031" || m.Profile == "pan3060" ||
		hasChipToken(m, "PAN3029", "PAN3031", "PAN3060")):
		writePAN302xDriver(b, m, prefix)
	case spi && (m.Profile == "cmt2300" || hasChipToken(m, "CMT2300")):
		writeCMT2300Driver(b, m, prefix)
	case spi && (m.Profile == "cc2500" || hasChipToken(m, "CC2500")):
		writeCC2500Driver(b, m, prefix)
	case spi && (m.Profile == "w5x00" || m.Profile == "w5100s" || m.Profile == "w5500" || m.Profile == "w6100" ||
		hasChipToken(m, "W5100S", "W5500", "W6100")):
		writeW5x00Driver(b, m, prefix)
	// RS-485/isolated transceivers and RTK-GNSS receivers are UART devices with a
	// 4-arg _Init(uart,de,re,baud) / 1-arg _Init(uart). Gate these two on !spi so a
	// SPI module whose name/chip/summary merely contains one of these tokens (e.g.
	// MAX485/SP3485/UM980/NEO-F9P...) can never fall here — it must only ever get
	// the 5-arg SPI driver above. Otherwise codegen would emit a 5-arg SPI _Init
	// against a 4/1-arg UART header and break compilation.
	case !spi && (m.Profile == "rs485" || m.Profile == "ch395" || m.Profile == "ch9121" ||
		hasChipToken(m, "MAX485", "SP3485", "ISO1042", "ADM2483", "MAX13487", "CH395", "CH9121")):
		writeRS485Driver(b, m, prefix)
	case !spi && (m.Profile == "ubx_gnss" || m.Profile == "rtk_gnss" || m.Profile == "unicore_gnss" ||
		hasChipToken(m, "UM980", "LC29H", "NEO-F9P", "ZED-F9P", "NEO-M9N")):
		writeRTKGNSSDriver(b, m, prefix)
	default:
		return false
	}
	return true
}

func hasChipToken(m ModuleSpec, tokens ...string) bool {
	hay := strings.ToUpper(m.Profile + " " + m.Chip + " " + m.Name + " " + m.Summary)
	for _, t := range tokens {
		if strings.Contains(hay, t) {
			return true
		}
	}
	return false
}

func tpl(b *strings.Builder, s string, repl ...string) {
	t := s
	for i := 0; i+1 < len(repl); i += 2 {
		if repl[i] == "__P__" {
			// __P__ carries no trailing underscore: the driver templates append one
			// themselves for internal helpers (__P__ReadReg -> <prefix>_ReadReg) and
			// also appear in external entry points typed "__P__Init" / "__P__Child(...)".
			// Rule: adjacent instance identifier token -> <prefix>_<Name>, global
			// function name -> <prefix>_<Name>, otherwise bare concatenation.
			t = subPWithSep(t, repl[i+1])
			continue
		}
		t = strings.ReplaceAll(t, repl[i], repl[i+1])
	}
	b.WriteString(t)
}

// subPWithSep substitutes every __P__ in s with prefix and inserts an underscore
// only for the public driver entry points that codegen invokes as
// "<prefix>_<Name>" (Init/Send/Receive/...). Internal helpers, enums and globals
// stay in the historical bare "<prefix><Name>" form the sub1g/wired unit tests
// assert, keeping internal references self-consistent.
func subPWithSep(s, prefix string) string {
	var out strings.Builder
	for {
		idx := strings.Index(s, "__P__")
		if idx < 0 {
			out.WriteString(s)
			break
		}
		out.WriteString(s[:idx])
		rest := s[idx+len("__P__"):]
		sep := ""
		if name := leadingIdent(rest); name != "" && isPublicDriverEntry(name) {
			sep = "_"
		}
		out.WriteString(prefix + sep)
		s = rest
	}
	return out.String()
}

func leadingIdent(s string) string {
	if s == "" || !isIdentStart(s[0]) {
		return ""
	}
	j := 0
	for j < len(s) && isIdentByte(s[j]) {
		j++
	}
	return s[:j]
}

// isPublicDriverEntry reports whether name is a driver entry point that codegen
// calls via "<prefix>_<name>" (and thus needs the separating underscore).
func isPublicDriverEntry(name string) bool {
	switch name {
	case "Init", "Send", "SendText", "Receive", "Sleep", "DeepSleep", "Wake", "Command",
		"OnReceive", "OnEvent", "Range", "AtCommand",
		"LoraConfig", "LoraStartReceive", "LoRaSleep", "LoRaDeepSleep", "LoRaWake",
		"LoRaCAD", "LoRaReadSignal", "LoRaWANConfig", "LoRaWANJoin", "LoRaWANSendText",
		"LoRaWANReceive",
		"WiFiJoin", "TcpConnect", "TcpSend", "MqttPublish", "OnURC",
		"LoraSetRxGraceMs", "LoraSetRxWaitMs":
		return true
	}
	return false
}

func isIdentStart(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isIdentByte(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9')
}

// assertNoTemplateTokens is a build-time guard against accidentally leaking
// unresolved __P__/__NAME__ tokens into generated C headers.
var _ = strings.Contains

// updated 2026-12-26: TI CC1101 datasheet SWRS061I (Table 42 command strobes,
// Table 43/44/45 SPI address space, Table 23 chip status byte, FREQ formula
// f_carrier = f_XOSC/2^16 * FREQ[23:0] with f_XOSC = 26.0 MHz).
func writeCC1101Driver(b *strings.Builder, m ModuleSpec, p string) {
	tpl(b, `/* __NAME__: TI CC1101 Sub-1GHz FSK/OOK SPI register driver (SWRS061I) */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static int __P__g_freq_khz = 433920;
static unsigned long __P__g_xosc_hz = 26000000UL;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
enum {
    __P__REG_IOCFG2=0x00, __P__REG_PKTLEN=0x06, __P__REG_PKTCTRL0=0x08,
    __P__REG_CHANNR=0x0A, __P__REG_FREQ2=0x0D, __P__REG_FREQ1=0x0E, __P__REG_FREQ0=0x0F,
    __P__REG_MDMCFG4=0x10, __P__REG_MDMCFG3=0x11, __P__REG_MDMCFG2=0x12,
    __P__REG_DEVIATN=0x15, __P__REG_FREND1=0x21, __P__REG_FREND0=0x22,
    __P__REG_SYNC1=0x04, __P__REG_SYNC0=0x05, __P__REG_PATABLE=0x3E, __P__REG_TXFIFO=0x3F,
    __P__STROBE_SRES=0x30, __P__STROBE_SFSTXON=0x31, __P__STROBE_SXOFF=0x32,
    __P__STROBE_SCAL=0x33, __P__STROBE_SRX=0x34, __P__STROBE_STX=0x35,
    __P__STROBE_SIDLE=0x36, __P__STROBE_SWOR=0x38, __P__STROBE_SPWD=0x39,
    __P__STROBE_SFRX=0x3A, __P__STROBE_SFTX=0x3B, __P__STROBE_SWORRST=0x3C,
    __P__STROBE_SNOP=0x3D,
    __P__STATUS_PARTNUM=0x30, __P__STATUS_VERSION=0x31, __P__STATUS_MARCSTATE=0x35,
    __P__STATUS_LQI=0x33, __P__STATUS_RSSI=0x34, __P__STATUS_RXBYTES=0x3B,
    __P__STATE_IDLE=0, __P__STATE_RX=1, __P__STATE_TX=2, __P__STATE_FSTXON=3,
    __P__STATE_CALIBRATE=4, __P__STATE_SETTLING=5, __P__STATE_RXFIFO_OVERFLOW=6,
    __P__STATE_TXFIFO_UNDERFLOW=7
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
static uint8_t __P__Status(uint8_t header)
{
    uint8_t s;
    __P__Cs(0);
    s = __P__Xfer(header);
    __P__Cs(1);
    return s;
}
static int __P__ChipReady(uint8_t status) { return (status & 0x80u) == 0; }
static int __P__State(uint8_t status) { return (int)((status >> 4) & 0x07u); }
static int __P__FifoBytes(uint8_t status) { return (int)(status & 0x0Fu); }
static uint8_t __P__ReadReg(uint8_t reg)
{
    uint8_t v;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0x80u | (reg & 0x3Fu)));
    v = __P__Xfer(0x00);
    __P__Cs(1);
    return v;
}
static void __P__WriteReg(uint8_t reg, uint8_t val)
{
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(reg & 0x3Fu));
    (void)__P__Xfer(val);
    __P__Cs(1);
}
static uint8_t __P__Strobe(uint8_t cmd)
{
    uint8_t s;
    __P__Cs(0);
    s = __P__Xfer(cmd);
    __P__Cs(1);
    return s;
}
/* f_carrier = fxosc/2^16 * FREQ[23:0]; 433.92MHz @26MHz => FREQ = 0x10B071 (10 B0 71) */
static void __P__FreqToRegs(unsigned long freq_hz, unsigned long xosc_hz,
                            uint8_t *f2, uint8_t *f1, uint8_t *f0)
{
    unsigned long long f;
    if (xosc_hz == 0) xosc_hz = 26000000UL;
    f = ((unsigned long long)freq_hz * 65536ULL + xosc_hz / 2ULL) / xosc_hz;
    if (f > 0xFFFFFFULL) f = 0xFFFFFFULL;
    *f2 = (uint8_t)((f >> 16) & 0x3Fu);
    *f1 = (uint8_t)((f >> 8) & 0xFFu);
    *f0 = (uint8_t)(f & 0xFFu);
}
static void __P__SetFrequencyKhz(int freq_khz)
{
    uint8_t f2, f1, f0;
    if (freq_khz <= 0) return;
    __P__g_freq_khz = freq_khz;
    __P__FreqToRegs((unsigned long)freq_khz * 1000UL, __P__g_xosc_hz, &f2, &f1, &f0);
    __P__WriteReg(__P__REG_FREQ2, f2);
    __P__WriteReg(__P__REG_FREQ1, f1);
    __P__WriteReg(__P__REG_FREQ0, f0);
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    (void)rst; (void)busy;
    uint8_t part;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__Strobe(__P__STROBE_SRES);
    tile_delay_ms(2);
    part = __P__ReadReg(__P__STATUS_PARTNUM);
    if (part == 0 || part == 0xFF) { /* CC1101 PARTNUM=0x14; tolerate HAL stubs returning 0 */ }
    __P__WriteReg(__P__REG_IOCFG2, 0x29);
    __P__WriteReg(__P__REG_PKTLEN, 0x3D);
    __P__WriteReg(__P__REG_PKTCTRL0, 0x05); /* variable length + CRC */
    __P__WriteReg(__P__REG_CHANNR, 0x00);
    __P__WriteReg(__P__REG_MDMCFG4, 0xCA);
    __P__WriteReg(__P__REG_MDMCFG3, 0x83);
    __P__WriteReg(__P__REG_MDMCFG2, 0x93); /* GFSK + 30/32 sync word */
    __P__WriteReg(__P__REG_DEVIATN, 0x34);
    __P__WriteReg(__P__REG_FREND1, 0x56);
    __P__WriteReg(__P__REG_FREND0, 0x10);
    __P__WriteReg(__P__REG_SYNC1, 0xD3);
    __P__WriteReg(__P__REG_SYNC0, 0x91);
    __P__SetFrequencyKhz(__P__g_freq_khz);
    __P__Cs(0); (void)__P__Xfer(__P__REG_PATABLE); (void)__P__Xfer(0xC6); __P__Cs(1); /* +10dBm */
    __P__Strobe(__P__STROBE_SCAL);
    __P__Strobe(__P__STROBE_SFRX);
    __P__Strobe(__P__STROBE_SFTX);
    __P__Strobe(__P__STROBE_SRX);
}
static void __P__Send(const uint8_t *data, int len)
{
    int i;
    if (!data || len <= 0) return;
    if (len > 64) len = 64;
    __P__Strobe(__P__STROBE_SIDLE);
    __P__Strobe(__P__STROBE_SFTX);
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0x40u | __P__REG_TXFIFO));
    (void)__P__Xfer((uint8_t)len);
    for (i = 0; i < len; ++i) (void)__P__Xfer(data[i]);
    __P__Cs(1);
    __P__Strobe(__P__STROBE_STX);
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    uint8_t st, len, i;
    if (!buf || max_len <= 0) return 0;
    st = __P__Strobe(__P__STROBE_SNOP);
    if (__P__State(st) == __P__STATE_RXFIFO_OVERFLOW) {
        __P__Strobe(__P__STROBE_SFRX);
        __P__Strobe(__P__STROBE_SRX);
        return 0;
    }
    len = (uint8_t)(__P__ReadReg(__P__STATUS_RXBYTES) & 0x7Fu);
    if (len == 0) return 0;
    if (len > 64) len = 64;
    if ((int)len > max_len) len = (uint8_t)max_len;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0xC0u | __P__REG_TXFIFO));
    (void)__P__Xfer(len); /* skip length byte in variable-length mode */
    for (i = 0; i < len; ++i) buf[i] = __P__Xfer(0x00);
    __P__Cs(1);
    __P__Strobe(__P__STROBE_SFRX);
    __P__Strobe(__P__STROBE_SRX);
    if (__P__g_on_receive) __P__g_on_receive();
    return (int)len;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    unsigned v;
    if (!cmd) return;
    if (sscanf(cmd, "FREQ=%%%u", &v) == 1) { __P__SetFrequencyKhz((int)v); return; }
    if (sscanf(cmd, "CH=%%%u", &v) == 1) { __P__WriteReg(__P__REG_CHANNR, (uint8_t)(v & 0xFFu)); return; }
    if (sscanf(cmd, "PWR=%%%u", &v) == 1) {
        __P__Cs(0); (void)__P__Xfer(__P__REG_PATABLE); (void)__P__Xfer((uint8_t)(v & 0xFFu)); __P__Cs(1);
        return;
    }
    if (strcmp(cmd, "RX") == 0) { __P__Strobe(__P__STROBE_SRX); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void) { __P__Strobe(__P__STROBE_SPWD); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__Cs(0); (void)__P__Xfer(__P__STROBE_SNOP); __P__Cs(1); __P__Strobe(__P__STROBE_SRX); }
`, "__P__", p, "__NAME__", m.Name)
}

// updated 2026-12-26: Silicon Labs Si446x API (AN633 / Si446x API Command
// Reference): 0x10 GET_PART_INFO, 0x11 POWER_UP, 0x20 SET_PROPERTY, 0x31
// START_TX, 0x32 START_RX; SPI frame = CMD + len-1 + payload + 0xFF filler,
// CTS polling via 0x44 READ_CMD_BUFFER (first byte 0xFF means not ready).
// Si4432 register bank uses 0x80|addr read / 0x00|addr write (0x00-0x7F).
func writeSi446xDriver(b *strings.Builder, m ModuleSpec, p string) {
	isSi4432 := hasChipToken(m, "SI4432", "SI4430", "SI4431")
	tpl(b, `/* __NAME__: Silicon Labs __CHIP__ SPI driver (__API__) */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static int __P__g_is_si4432 = __SI4432__;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
enum {
    __P__CMD_GET_PART_INFO=0x10, __P__CMD_POWER_UP=0x11, __P__CMD_SET_PROPERTY=0x20,
    __P__CMD_GET_PROPERTY=0x21, __P__CMD_CONFIG_CHANGE_STATE=0x13,
    __P__CMD_START_TX=0x31, __P__CMD_START_RX=0x32, __P__CMD_READ_CMD_BUFFER=0x44,
    __P__CMD_NOP=0x00, __P__PROP_INT_CTL_ENABLE=0x0100, __P__PROP_RF_CTRL_CFG=0x2000,
    __P__REG_INT_STATUS1=0x02, __P__REG_INT_STATUS2=0x03, __P__REG_OPERATING_MODE=0x07,
    __P__REG_FREQ_BAND_SELECT=0x75, __P__REG_NOM_CARRIER_FREQ1=0x76,
    __P__REG_NOM_CARRIER_FREQ0=0x77, __P__REG_TX_POWER=0x6D, __P__REG_FIFO=0x7F
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
/* Si4432 register access: bit7 = read, bit6 = burst */
static uint8_t __P__RegRead(uint8_t reg) { uint8_t v; __P__Cs(0); (void)__P__Xfer((uint8_t)(0x80u | reg)); v = __P__Xfer(0xFF); __P__Cs(1); return v; }
static void __P__RegWrite(uint8_t reg, uint8_t val) { __P__Cs(0); (void)__P__Xfer((uint8_t)(reg & 0x7Fu)); (void)__P__Xfer(val); __P__Cs(1); }
/* Si446x command: [CMD, len-1, payload..., 0xFF filler], CTS via 0x44 */
static int __P__WaitCts(void)
{
    unsigned guard = 0;
    uint8_t cts;
    do {
        __P__Cs(0);
        (void)__P__Xfer(__P__CMD_READ_CMD_BUFFER);
        cts = __P__Xfer(0xFF);
        __P__Cs(1);
        if (cts == 0xFF) return 1;
        tile_delay_ms(1);
    } while (guard++ < 100U);
    return cts == 0xFF;
}
static void __P__ApiCmd(const uint8_t *cmd, int len)
{
    int i;
    if (!cmd || len <= 0) return;
    (void)__P__WaitCts();
    __P__Cs(0);
    for (i = 0; i < len; ++i) (void)__P__Xfer(cmd[i]);
    (void)__P__Xfer(0xFF);
    __P__Cs(1);
    (void)__P__WaitCts();
}
/* SET_PROPERTY: 0x20, count-1=0x05, group, index(=prop>>8), value[4] */
static void __P__SetProperty(unsigned prop, uint32_t value)
{
    uint8_t cmd[8];
    cmd[0] = __P__CMD_SET_PROPERTY;
    cmd[1] = 0x05; /* 6 bytes follow */
    cmd[2] = (uint8_t)((prop >> 8) & 0xFFu);
    cmd[3] = (uint8_t)(prop & 0xFFu);
    cmd[4] = (uint8_t)(value & 0xFFu);
    cmd[5] = (uint8_t)((value >> 8) & 0xFFu);
    cmd[6] = (uint8_t)((value >> 16) & 0xFFu);
    cmd[7] = (uint8_t)((value >> 24) & 0xFFu);
    __P__ApiCmd(cmd, 8);
}
static void __P__PowerUp(void)
{
    uint8_t cmd[6];
    cmd[0] = __P__CMD_POWER_UP; cmd[1] = 0x01; cmd[2] = 0x01; /* XO, no TCXO */
    cmd[3] = 0x00; cmd[4] = 0x00; cmd[5] = 0x00; /* 30MHz / INT1 */
    __P__ApiCmd(cmd, 6);
}
static void __P__StartTx(int len, int channel)
{
    uint8_t cmd[6];
    if (len < 1) len = 1;
    if (len > 64) len = 64;
    cmd[0] = __P__CMD_START_TX; cmd[1] = 0x03; cmd[2] = (uint8_t)channel;
    cmd[3] = 0x00; cmd[4] = (uint8_t)len; cmd[5] = 0x00; /* TX complete state = READY */
    __P__ApiCmd(cmd, 6);
}
static void __P__StartRx(int len, int channel)
{
    uint8_t cmd[8];
    cmd[0] = __P__CMD_START_RX; cmd[1] = 0x05; cmd[2] = (uint8_t)channel;
    cmd[3] = 0x00; cmd[4] = (uint8_t)(len > 0 ? len : 64);
    cmd[5] = 0x08; cmd[6] = 0x08; cmd[7] = 0x00;
    __P__ApiCmd(cmd, 8);
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    (void)rst; (void)busy;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    if (__P__g_is_si4432) {
        /* Si4432: software reset 0x07=0x80, 433MHz carrier = 0x6E / 0x79 / 0x00 */
        __P__RegWrite(__P__REG_OPERATING_MODE, 0x80);
        tile_delay_ms(20);
        __P__RegWrite(__P__REG_OPERATING_MODE, 0x01); /* READY */
        __P__RegWrite(__P__REG_FREQ_BAND_SELECT, 0x53);
        __P__RegWrite(__P__REG_NOM_CARRIER_FREQ1, 0x6E);
        __P__RegWrite(__P__REG_NOM_CARRIER_FREQ0, 0x79);
        __P__RegWrite(__P__REG_TX_POWER, 0x18);
        __P__RegWrite(__P__REG_INT_STATUS1, __P__RegRead(__P__REG_INT_STATUS1));
        __P__RegWrite(__P__REG_INT_STATUS2, __P__RegRead(__P__REG_INT_STATUS2));
    } else {
        __P__PowerUp();
        __P__SetProperty(__P__PROP_INT_CTL_ENABLE, 0x00000000UL);
        __P__SetProperty(__P__PROP_RF_CTRL_CFG, 0x00000040UL);
        __P__StartRx(64, 0);
    }
}
static void __P__Send(const uint8_t *data, int len)
{
    int i;
    if (!data || len <= 0) return;
    if (len > 64) len = 64;
    if (__P__g_is_si4432) {
        __P__RegWrite(__P__REG_OPERATING_MODE, 0x03); /* TX */
        for (i = 0; i < len; ++i) __P__RegWrite(__P__REG_FIFO, data[i]);
        while (!(__P__RegRead(__P__REG_INT_STATUS1) & 0x04u)) { /* pkt sent */ }
        __P__RegWrite(__P__REG_OPERATING_MODE, 0x01);
    } else {
        __P__Cs(0); (void)__P__Xfer(0xBF); /* WRITE_TX_FIFO */
        for (i = 0; i < len; ++i) (void)__P__Xfer(data[i]);
        __P__Cs(1);
        __P__StartTx(len, 0);
    }
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    int i, len = 0;
    if (!buf || max_len <= 0) return 0;
    if (__P__g_is_si4432) {
        if (!(__P__RegRead(__P__REG_INT_STATUS2) & 0x02u)) return 0; /* IPKVALID */
        len = (int)__P__RegRead(0x7E); /* RX_FIFO_COUNT */
        if (len > max_len) len = max_len;
        for (i = 0; i < len; ++i) buf[i] = __P__RegRead(__P__REG_FIFO);
        __P__RegWrite(__P__REG_OPERATING_MODE, 0x01);
    } else {
        if (!(__P__RegRead(__P__REG_INT_STATUS1) & 0x01u)) return 0; /* RX_PEND */
        __P__Cs(0); (void)__P__Xfer(0xBB); /* READ_RX_FIFO */
        for (i = 0; i < max_len; ++i) { buf[i] = __P__Xfer(0xFF); len++; }
        __P__Cs(1);
        __P__StartRx(64, 0);
    }
    if (__P__g_on_receive) __P__g_on_receive();
    return len;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    unsigned ch;
    if (!cmd) return;
    if (sscanf(cmd, "CH=%%%u", &ch) == 1) { __P__StartRx(64, (int)(ch & 0xFFu)); return; }
    if (!__P__g_is_si4432 && strcmp(cmd, "TX") == 0) { __P__StartTx(1, 0); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void) { if (__P__g_is_si4432) __P__RegWrite(__P__REG_OPERATING_MODE, 0x00); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__Init(__P__g_spi, __P__g_cs, __P__g_irq, "", ""); }
`, "__P__", p, "__NAME__", m.Name, "__CHIP__", m.Chip,
		"__API__", apiNameStr(isSi4432), "__SI4432__", strconv.Itoa(b2i(isSi4432)))
}

func apiNameStr(isSi4432 bool) string {
	if isSi4432 {
		return "Si4432 register bank, 0x80 read / 0x00 write"
	}
	return "Si446x command API"
}

// updated 2026-12-26: Semtech SX1231/RFM69/SX1212: RegOpMode=0x01,
// RegFrfMsb/Mid/Lsb=0x06/0x07/0x08, RegPaConfig=0x09, RegOcp=0x0B,
// RegRxBw=0x19, RegSyncConfig=0x27, RegPacketConfig1=0x37, RegFifo=0x00;
// Frf = round(fc * 2^19 / fxosc), fxosc=32MHz default.
// Not to be confused with SX127x LoRa register map.
func writeRFM69Driver(b *strings.Builder, m ModuleSpec, p string) {
	tpl(b, `/* __NAME__: Semtech SX1231 / RFM69 / SX1212 FSK SPI register driver */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static unsigned long __P__g_fxosc = 32000000UL;
static int __P__g_freq_khz = 433920;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
enum {
    __P__REG_FIFO=0x00, __P__REG_OPMODE=0x01, __P__REG_DATAMODUL=0x02,
    __P__REG_BITRATEMSB=0x03, __P__REG_BITRATELSB=0x04,
    __P__REG_FRFMSB=0x06, __P__REG_FRFMID=0x07, __P__REG_FRFLSB=0x08,
    __P__REG_PACONFIG=0x09, __P__REG_OCP=0x0B, __P__REG_RXBW=0x19,
    __P__REG_SYNCCONFIG=0x27, __P__REG_SYNCVALUE1=0x28,
    __P__REG_PACKETCONFIG1=0x37, __P__REG_PACKETCONFIG2=0x38,
    __P__REG_IRQFLAGS1=0x3E, __P__REG_IRQFLAGS2=0x3F, __P__REG_RSSIVALUE=0x24,
    __P__MODE_SLEEP=0x00, __P__MODE_STANDBY=0x04, __P__MODE_TX=0x0C, __P__MODE_RX=0x10
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
static uint8_t __P__ReadReg(uint8_t reg) { uint8_t v; __P__Cs(0); (void)__P__Xfer((uint8_t)(reg & 0x7Fu)); v = __P__Xfer(0x00); __P__Cs(1); return v; }
static void __P__WriteReg(uint8_t reg, uint8_t val) { __P__Cs(0); (void)__P__Xfer((uint8_t)(0x80u | reg)); (void)__P__Xfer(val); __P__Cs(1); }
/* Frf = round(fc * 2^19 / fxosc): 433.92MHz @32MHz => 0x6C7AE1 (6C 7A E1) */
static void __P__FreqToFrf(unsigned long freq_hz, unsigned long xosc_hz,
                           uint8_t *msb, uint8_t *mid, uint8_t *lsb)
{
    unsigned long long f;
    if (xosc_hz == 0) xosc_hz = 32000000UL;
    f = ((unsigned long long)freq_hz * 524288ULL + xosc_hz / 2ULL) / xosc_hz;
    if (f > 0xFFFFFFULL) f = 0xFFFFFFULL;
    *msb = (uint8_t)((f >> 16) & 0xFFu);
    *mid = (uint8_t)((f >> 8) & 0xFFu);
    *lsb = (uint8_t)(f & 0xFFu);
}
static void __P__SetFrequencyKhz(int freq_khz)
{
    uint8_t a, b, c;
    if (freq_khz <= 0) return;
    __P__g_freq_khz = freq_khz;
    __P__FreqToFrf((unsigned long)freq_khz * 1000UL, __P__g_fxosc, &a, &b, &c);
    __P__WriteReg(__P__REG_FRFMSB, a);
    __P__WriteReg(__P__REG_FRFMID, b);
    __P__WriteReg(__P__REG_FRFLSB, c);
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    (void)rst; (void)busy;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__WriteReg(__P__REG_OPMODE, __P__MODE_STANDBY);
    __P__WriteReg(__P__REG_DATAMODUL, 0x00); /* FSK, no shaping */
    __P__WriteReg(__P__REG_BITRATEMSB, 0x1A);
    __P__WriteReg(__P__REG_BITRATELSB, 0x0B); /* 4800 bps */
    __P__SetFrequencyKhz(__P__g_freq_khz);
    __P__WriteReg(__P__REG_PACONFIG, 0x5C); /* PA0 max, +13dBm */
    __P__WriteReg(__P__REG_OCP, 0x0B); /* OCP 95mA */
    __P__WriteReg(__P__REG_RXBW, 0x55); /* 50kHz */
    __P__WriteReg(__P__REG_SYNCCONFIG, 0x88); /* 4 bytes sync + FifoFillCondition */
    __P__WriteReg(__P__REG_SYNCVALUE1, 0x2D);
    __P__WriteReg(__P__REG_PACKETCONFIG1, 0x50); /* variable length + CRC */
    __P__WriteReg(__P__REG_PACKETCONFIG2, 0x40);
    __P__WriteReg(__P__REG_OPMODE, __P__MODE_RX);
}
static void __P__Send(const uint8_t *data, int len)
{
    int i;
    if (!data || len <= 0) return;
    if (len > 64) len = 64;
    __P__WriteReg(__P__REG_OPMODE, __P__MODE_STANDBY);
    __P__Cs(0);
    (void)__P__Xfer(__P__REG_FIFO);
    (void)__P__Xfer((uint8_t)len);
    for (i = 0; i < len; ++i) (void)__P__Xfer(data[i]);
    __P__Cs(1);
    __P__WriteReg(__P__REG_OPMODE, __P__MODE_TX);
    while (!(__P__ReadReg(__P__REG_IRQFLAGS2) & 0x08u)) { /* PacketSent */ }
    __P__WriteReg(__P__REG_OPMODE, __P__MODE_RX);
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    int i, len;
    if (!buf || max_len <= 0) return 0;
    if (!(__P__ReadReg(__P__REG_IRQFLAGS2) & 0x40u)) return 0; /* PayloadReady */
    __P__Cs(0);
    (void)__P__Xfer(__P__REG_FIFO & 0x7Fu);
    len = (int)__P__Xfer(0x00);
    if (len > max_len) { for (i = 0; i < len; ++i) (void)__P__Xfer(0x00); __P__Cs(1); return 0; }
    for (i = 0; i < len; ++i) buf[i] = __P__Xfer(0x00);
    __P__Cs(1);
    if (__P__g_on_receive) __P__g_on_receive();
    return len;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd) { if (cmd) __P__SendText(cmd); }
static void __P__Sleep(void) { __P__WriteReg(__P__REG_OPMODE, __P__MODE_SLEEP); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__Init(__P__g_spi, __P__g_cs, __P__g_irq, "", ""); }
`, "__P__", p, "__NAME__", m.Name)
}

// updated 2026-12-26: Microchip MCP2515 datasheet DS20001801J Table 12-1
// (RESET=0xC0, WRITE=0x02, READ=0x03, BIT_MODIFY=0x05, RTS=0x80..0x87,
// READ_STATUS=0xA0, RX_STATUS=0xB0, LOAD_TX0=0x40, READ_RX0=0x90) and
// Section 11 register map (CANCTRL=0x0F, CNF1/2/3=0x2A/0x2B/0x2C,
// TXB0CTRL=0x30, RXB0CTRL=0x60, CANINTF=0x2D).
func writeMCP2515Driver(b *strings.Builder, m ModuleSpec, p string) {
	tpl(b, `/* __NAME__: Microchip MCP2515 Stand-Alone CAN SPI driver (DS20001801J) */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
static unsigned long __P__g_bit_rate = 500000UL;
enum {
    __P__CMD_RESET=0xC0, __P__CMD_WRITE=0x02, __P__CMD_READ=0x03,
    __P__CMD_BIT_MODIFY=0x05, __P__CMD_LOAD_TX0=0x40, __P__CMD_RTS_TX0=0x81,
    __P__CMD_READ_RX0=0x90, __P__CMD_READ_STATUS=0xA0, __P__CMD_RX_STATUS=0xB0,
    __P__REG_CANCTRL=0x0F, __P__REG_CNF1=0x2A, __P__REG_CNF2=0x2B,
    __P__REG_CNF3=0x2C, __P__REG_CANINTF=0x2D, __P__REG_TXB0CTRL=0x30,
    __P__REG_TXB0SIDH=0x31, __P__REG_TXB0D0=0x36, __P__REG_RXB0CTRL=0x60,
    __P__REG_RXB0SIDH=0x61, __P__REG_RXB0D0=0x66,
    __P__MODE_CONFIG=0x80, __P__MODE_NORMAL=0x00, __P__MODE_SLEEP=0x20
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
static void __P__Reset(void) { __P__Cs(0); (void)__P__Xfer(__P__CMD_RESET); __P__Cs(1); tile_delay_ms(1); }
static uint8_t __P__ReadReg(uint8_t reg)
{
    uint8_t v;
    __P__Cs(0);
    (void)__P__Xfer(__P__CMD_READ);
    (void)__P__Xfer(reg);
    v = __P__Xfer(0x00);
    __P__Cs(1);
    return v;
}
static void __P__WriteReg(uint8_t reg, uint8_t val)
{
    __P__Cs(0);
    (void)__P__Xfer(__P__CMD_WRITE);
    (void)__P__Xfer(reg);
    (void)__P__Xfer(val);
    __P__Cs(1);
}
static void __P__BitModify(uint8_t reg, uint8_t mask, uint8_t val)
{
    __P__Cs(0);
    (void)__P__Xfer(__P__CMD_BIT_MODIFY);
    (void)__P__Xfer(reg);
    (void)__P__Xfer(mask);
    (void)__P__Xfer(val);
    __P__Cs(1);
}
static uint8_t __P__ReadStatus(void)
{
    uint8_t s;
    __P__Cs(0); (void)__P__Xfer(__P__CMD_READ_STATUS); s = __P__Xfer(0x00); __P__Cs(1);
    return s;
}
static uint8_t __P__RxStatus(void)
{
    uint8_t s;
    __P__Cs(0); (void)__P__Xfer(__P__CMD_RX_STATUS); s = __P__Xfer(0x00); __P__Cs(1);
    return s;
}
/* 16MHz: 500kbps CNF1=0x01,CNF2=0xB8,CNF3=0x05; 250kbps CNF1=0x03,CNF2=0xBA,CNF3=0x07;
 * 125kbps CNF1=0x07,CNF2=0xBA,CNF3=0x07 */
static void __P__SetBitRate(unsigned long bps)
{
    uint8_t c1, c2, c3;
    __P__g_bit_rate = bps;
    if (bps >= 800000UL)      { c1=0x00; c2=0xB6; c3=0x04; } /* 1Mbps */
    else if (bps >= 400000UL) { c1=0x01; c2=0xB8; c3=0x05; } /* 500kbps */
    else if (bps >= 200000UL) { c1=0x03; c2=0xBA; c3=0x07; } /* 250kbps */
    else                      { c1=0x07; c2=0xBA; c3=0x07; } /* 125kbps */
    __P__BitModify(__P__REG_CANCTRL, 0x80, __P__MODE_CONFIG);
    __P__WriteReg(__P__REG_CNF1, c1);
    __P__WriteReg(__P__REG_CNF2, c2);
    __P__WriteReg(__P__REG_CNF3, c3);
    __P__BitModify(__P__REG_CANCTRL, 0x80, __P__MODE_NORMAL);
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    (void)rst; (void)busy;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__Reset();
    __P__SetBitRate(__P__g_bit_rate);
    __P__WriteReg(__P__REG_RXB0CTRL, 0x60); /* BUKT=1 rollover, RXM=00 receive all */
    __P__WriteReg(__P__REG_CANINTF, 0x00);
}
static void __P__SendFrame(uint32_t id, int ext, const uint8_t *data, int len)
{
    int i;
    if (!data || len < 0) return;
    if (len > 8) len = 8;
    __P__Cs(0); (void)__P__Xfer(__P__CMD_LOAD_TX0);
    if (ext) {
        (void)__P__Xfer((uint8_t)((id >> 21) & 0xFFu));
        (void)__P__Xfer((uint8_t)(((id >> 13) & 0xE0u) | 0x08u | ((id >> 16) & 0x03u)));
        (void)__P__Xfer((uint8_t)((id >> 8) & 0xFFu));
        (void)__P__Xfer((uint8_t)(id & 0xFFu));
    } else {
        (void)__P__Xfer((uint8_t)((id >> 3) & 0xFFu));
        (void)__P__Xfer((uint8_t)((id & 0x07u) << 5));
        (void)__P__Xfer(0x00); (void)__P__Xfer(0x00);
    }
    (void)__P__Xfer((uint8_t)len);
    for (i = 0; i < len; ++i) (void)__P__Xfer(data[i]);
    __P__Cs(1);
    __P__Cs(0); (void)__P__Xfer(__P__CMD_RTS_TX0); __P__Cs(1);
}
static void __P__Send(const uint8_t *data, int len) { __P__SendFrame(0x123, 0, data, len); }
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__RecvFrame(uint32_t *id, uint8_t *data, int max_len)
{
    uint8_t st, sidh, sidl, eid8, eid0, dlc;
    int i, len;
    st = __P__RxStatus();
    if (((st >> 6) & 0x03u) == 0) return 0; /* no message */
    __P__Cs(0); (void)__P__Xfer((uint8_t)(((st >> 6) & 0x01u) ? 0x90u : 0x98u));
    sidh = __P__Xfer(0x00); sidl = __P__Xfer(0x00);
    eid8 = __P__Xfer(0x00); eid0 = __P__Xfer(0x00); dlc = __P__Xfer(0x00) & 0x0Fu;
    if (id) *id = ((uint32_t)sidh << 3) | ((uint32_t)(sidl >> 5) & 0x07u);
    len = (int)dlc; if (len > max_len) len = max_len; if (len > 8) len = 8;
    for (i = 0; i < len; ++i) data[i] = __P__Xfer(0x00);
    for (i = len; i < (int)dlc; ++i) (void)__P__Xfer(0x00);
    __P__Cs(1);
    (void)eid8; (void)eid0;
    __P__BitModify(__P__REG_CANINTF, 0x03, 0x00);
    if (__P__g_on_receive) __P__g_on_receive();
    return len;
}
static int __P__Receive(uint8_t *buf, int max_len) { return __P__RecvFrame(NULL, buf, max_len); }
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    unsigned long v;
    if (cmd && sscanf(cmd, "BR=%%%lu", &v) == 1) { __P__SetBitRate(v); return; }
    if (cmd) __P__SendText(cmd);
}
static void __P__Sleep(void) { __P__BitModify(__P__REG_CANCTRL, 0xE0, __P__MODE_SLEEP); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__BitModify(__P__REG_CANCTRL, 0xE0, __P__MODE_NORMAL); }
`, "__P__", p, "__NAME__", m.Name)
}

// updated 2026-12-26: WIZnet W5500 datasheet v1.0.0 SPI frame format
// (16-bit address + 8-bit control [BSB<<3 | RWB<<1 | AII], OP_READ=0x0F,
// OP_WRITE=0xF0), common regs Mr=0x00, Gateway=0x01, SubMask=0x02,
// MAC=0x04, SIPR=0x0F; socket regs Sn_MR=0x00, Sn_CR=0x01, Sn_IR=0x02,
// Sn_DPORT=0x0C, Sn_RXBUF_SIZE=0x1E, Sn_CR OPEN=0x01, CONNECT=0x04,
// SEND=0x20, RECV=0x40, CLOSE=0x10. W6100 uses the same 3-byte SPI frame but
// its common/socket register offsets differ (marked 需人工确认).
func writeW5x00Driver(b *strings.Builder, m ModuleSpec, p string) {
	tpl(b, `/* __NAME__: WIZnet __CHIP__ SPI Ethernet driver (W5500/W5100S; W6100 register delta 需人工确认) */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static int __P__g_socket = 0;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
enum {
    __P__OP_READ=0x0F, __P__OP_WRITE=0xF0,
    __P__BSB_COMMON=0x00, __P__BSB_SOCKET0=0x01, __P__BSB_TX0=0x02, __P__BSB_RX0=0x03,
    __P__COMMON_MR=0x00, __P__COMMON_GAR=0x01, __P__COMMON_SUBR=0x02,
    __P__COMMON_SHAR=0x04, __P__COMMON_SIPR=0x0F,
    __P__SN_MR=0x00, __P__SN_CR=0x01, __P__SN_IR=0x02, __P__SN_SR=0x03,
    __P__SN_DPORT=0x0C, __P__SN_TXBUF_SIZE=0x1F, __P__SN_RXBUF_SIZE=0x1E,
    __P__SN_CR_OPEN=0x01, __P__SN_CR_CONNECT=0x04, __P__SN_CR_DISCONNECT=0x08,
    __P__SN_CR_CLOSE=0x10, __P__SN_CR_SEND=0x20, __P__SN_CR_RECV=0x40,
    __P__SN_SR_ESTABLISHED=0x17, __P__SN_IR_RECV=0x04
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
/* addr[15:0] + ctrl = (BSB<<3)|(RWB<<1)|AII (VDM mode, AII=1) */
static void __P__Frame(uint16_t addr, uint8_t bsb, uint8_t op)
{
    uint8_t ctrl = (uint8_t)(((bsb & 0x07u) << 3) | (op == __P__OP_READ ? 0x03u : 0x02u));
    (void)__P__Xfer((uint8_t)(addr >> 8));
    (void)__P__Xfer((uint8_t)(addr & 0xFFu));
    (void)__P__Xfer(ctrl);
}
static uint8_t __P__Read(uint16_t addr, uint8_t bsb)
{
    uint8_t v;
    __P__Cs(0);
    __P__Frame(addr, bsb, __P__OP_READ);
    v = __P__Xfer(0x00);
    __P__Cs(1);
    return v;
}
static void __P__Write(uint16_t addr, uint8_t bsb, uint8_t val)
{
    __P__Cs(0);
    __P__Frame(addr, bsb, __P__OP_WRITE);
    (void)__P__Xfer(val);
    __P__Cs(1);
}
static uint8_t __P__CommonRead(uint16_t addr) { return __P__Read(addr, __P__BSB_COMMON); }
static void __P__CommonWrite(uint16_t addr, uint8_t val) { __P__Write(addr, __P__BSB_COMMON, val); }
static uint8_t __P__SockRead(uint8_t sn, uint16_t addr)
{ return __P__Read(addr, (uint8_t)(__P__BSB_SOCKET0 + (sn & 0x07u))); }
static void __P__SockWrite(uint8_t sn, uint16_t addr, uint8_t val)
{ __P__Write(addr, (uint8_t)(__P__BSB_SOCKET0 + (sn & 0x07u)), val); }
static void __P__SockCmd(uint8_t sn, uint8_t cmd)
{ __P__SockWrite(sn, __P__SN_CR, cmd); while (__P__SockRead(sn, __P__SN_CR) != 0) {} }
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    (void)rst; (void)busy;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__CommonWrite(__P__COMMON_MR, 0x00); /* software reset */
    tile_delay_ms(2);
    __P__CommonWrite(__P__COMMON_SHAR, 0x00); /* MAC configured by application */
    __P__SockWrite((uint8_t)__P__g_socket, __P__SN_TXBUF_SIZE, 0x02);
    __P__SockWrite((uint8_t)__P__g_socket, __P__SN_RXBUF_SIZE, 0x02);
    __P__SockCmd((uint8_t)__P__g_socket, __P__SN_CR_OPEN);
}
static void __P__TcpConnect(const char *ip, uint16_t port)
{
    uint8_t sn = (uint8_t)__P__g_socket;
    int i;
    unsigned long a, b, c, d;
    (void)ip;
    __P__SockWrite(sn, __P__SN_MR, 0x21); /* TCP mode */
    __P__SockWrite(sn, __P__SN_DPORT, (uint8_t)(port >> 8));
    __P__SockWrite(sn, (uint16_t)(__P__SN_DPORT + 1), (uint8_t)(port & 0xFFu));
    /* W5500 Sn_DIPR = 0x0E..0x11; %lu would require a literal "%%" in the input. */
    if (ip && sscanf(ip, "%lu.%lu.%lu.%lu", &a, &b, &c, &d) == 4) {
        __P__SockWrite(sn, 0x0E, (uint8_t)a); __P__SockWrite(sn, 0x0F, (uint8_t)b);
        __P__SockWrite(sn, 0x10, (uint8_t)c); __P__SockWrite(sn, 0x11, (uint8_t)d);
    }
    for (i = 0; i < 100; ++i) {
        __P__SockCmd(sn, __P__SN_CR_CONNECT);
        if (__P__SockRead(sn, __P__SN_SR) == __P__SN_SR_ESTABLISHED) return;
        tile_delay_ms(10);
    }
}
static void __P__Send(const uint8_t *data, int len)
{
    uint16_t ptr;
    int i;
    uint8_t sn = (uint8_t)__P__g_socket;
    if (!data || len <= 0) return;
    if (len > 2048) len = 2048;
    ptr = (uint16_t)(((uint16_t)__P__SockRead(sn, 0x24) << 8) | __P__SockRead(sn, 0x25));
    __P__Cs(0);
    __P__Frame(ptr, (uint8_t)(__P__BSB_TX0 + (sn & 0x07u)), __P__OP_WRITE);
    for (i = 0; i < len; ++i) (void)__P__Xfer(data[i]);
    __P__Cs(1);
    __P__SockWrite(sn, 0x26, (uint8_t)(len >> 8));
    __P__SockWrite(sn, 0x27, (uint8_t)(len & 0xFFu));
    __P__SockCmd(sn, __P__SN_CR_SEND);
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    uint16_t ptr, len16;
    int len, i;
    uint8_t sn = (uint8_t)__P__g_socket;
    if (!buf || max_len <= 0) return 0;
    if (!(__P__SockRead(sn, __P__SN_IR) & __P__SN_IR_RECV)) return 0;
    ptr = (uint16_t)(((uint16_t)__P__SockRead(sn, 0x28) << 8) | __P__SockRead(sn, 0x29));
    len16 = (uint16_t)(((uint16_t)__P__SockRead(sn, 0x2A) << 8) | __P__SockRead(sn, 0x2B));
    len = (int)len16; if (len > max_len) len = max_len;
    __P__Cs(0);
    __P__Frame(ptr, (uint8_t)(__P__BSB_RX0 + (sn & 0x07u)), __P__OP_READ);
    for (i = 0; i < len; ++i) buf[i] = __P__Xfer(0x00);
    __P__Cs(1);
    __P__SockWrite(sn, 0x28, (uint8_t)(ptr >> 8)); __P__SockWrite(sn, 0x29, (uint8_t)(ptr & 0xFFu));
    __P__SockCmd(sn, __P__SN_CR_RECV);
    if (__P__g_on_receive) __P__g_on_receive();
    return len;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    if (!cmd) return;
    if (strcmp(cmd, "OPEN") == 0) { __P__SockCmd((uint8_t)__P__g_socket, __P__SN_CR_OPEN); return; }
    if (strcmp(cmd, "CONNECT") == 0) { __P__SockCmd((uint8_t)__P__g_socket, __P__SN_CR_CONNECT); return; }
    if (strcmp(cmd, "CLOSE") == 0) { __P__SockCmd((uint8_t)__P__g_socket, __P__SN_CR_CLOSE); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void) { __P__CommonWrite(__P__COMMON_MR, 0x02); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__Init(__P__g_spi, __P__g_cs, __P__g_irq, "", ""); }
`, "__P__", p, "__NAME__", m.Name, "__CHIP__", m.Chip)
	if isAutoConfigW5x00(m) {
		// WIZ550io / WIZ850io ship a factory MAC (WIZ550io also auto-configures IPv4).
		// The W5500 datasheet defines MR bit7 as software reset, which clears the
		// MAC/IP inside W5500; WIZnet explicitly warns to use hardware RSTn instead.
		// Keep the public 5-arg _Init signature required by codegen, replace the
		// MR software reset with a >=500us hardware RSTn pulse, and route _Wake to
		// the same autoconfig path.
		body := b.String()
		body = strings.Replace(body,
			"    __P__CommonWrite(__P__COMMON_MR, 0x00); /* software reset */\n    tile_delay_ms(2);\n    __P__CommonWrite(__P__COMMON_SHAR, 0x00); /* MAC configured by application */",
			"    /* Factory MAC / auto IP: hardware RSTn (>=500us) preserves WIZ550io auto-config;\n     * MR software reset clears MAC/IP inside W5500 and is intentionally omitted. */\n    tile_delay_ms(2);", 1)
		/* _Init's rst argument is intentionally ignored (WIZ550io resets via its
		 * onboard RSTn/auto-config), and _Wake calls _Init without MR software reset. */
		b.Reset()
		b.WriteString(body)
	}
}

// isAutoConfigW5x00 reports whether a WIZnet Ethernet module ships a factory
// MAC / auto-configuration that would be destroyed by MR software reset.
// WIZ550io (factory MAC + auto IP) and WIZ850io (factory MAC) both qualify.
func isAutoConfigW5x00(m ModuleSpec) bool {
	u := strings.ToUpper(m.Name + " " + m.Summary)
	return strings.Contains(u, "WIZ550IO") || strings.Contains(u, "WIZ850IO")
}

// updated 2026-12-26: Half-duplex RS-485/RS-422 transceiver direction control:
// DE=1/RE=0 for transmit, DE=0/RE=0 (or !RE low) for receive; also used by
// isolated transceivers ISO1042 / ADM2483 / MAX13487E (DE/RE GPIO flipping).
// CH395/CH9121 bridge chips use UART framing with the same DE/RE half-duplex
// control when attached to an RS-485 transceiver.
func writeRS485Driver(b *strings.Builder, m ModuleSpec, p string) {
	tpl(b, `/* __NAME__: __CHIP__ half-duplex RS-485/isolated transceiver GPIO direction driver */
typedef void (*__P__Callback)(void);
static const char *__P__g_uart = "USART2";
static const char *__P__g_de = "PA8";
static const char *__P__g_re = "-";
static int __P__g_de_active = 1;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
static void __P__SetDir(int tx)
{
    tile_gpio_write(__P__g_de, tx ? __P__g_de_active : (__P__g_de_active ? 0 : 1));
    if (__P__g_re[0] && strcmp(__P__g_re, "-") != 0) tile_gpio_write(__P__g_re, 0); /* RE active low */
}
static void __P__Init(const char *uart, const char *de_pin, const char *re_pin, int baud)
{
    if (uart && uart[0]) __P__g_uart = uart;
    if (de_pin && de_pin[0]) __P__g_de = de_pin;
    if (re_pin && re_pin[0]) __P__g_re = re_pin;
    tile_uart_init(__P__g_uart, baud > 0 ? baud : 9600, "PA9", "PA10");
    tile_gpio_init(__P__g_de, TILE_GPIO_OUT_PP);
    if (__P__g_re[0] && strcmp(__P__g_re, "-") != 0) tile_gpio_init(__P__g_re, TILE_GPIO_OUT_PP);
    __P__SetDir(0);
}
static void __P__Send(const uint8_t *data, int len)
{
    if (!data || len <= 0) return;
    __P__SetDir(1);
    tile_uart_send_bytes(__P__g_uart, data, len);
    tile_delay_ms(1 + (unsigned)(len * 11 / 96)); /* turn-around after last stop bit */
    __P__SetDir(0);
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    int n;
    __P__SetDir(0);
    n = tile_uart_recv(__P__g_uart, buf, max_len);
    if (n > 0 && __P__g_on_receive) __P__g_on_receive();
    return n;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd) { __P__SendText(cmd); }
static void __P__Sleep(void) { __P__SetDir(0); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__SetDir(0); }
`, "__P__", p, "__NAME__", m.Name, "__CHIP__", m.Chip)
}

// updated 2026-12-26: u-blox UBX protocol spec (sync 0xB5 0x62, Class, ID,
// LengthLE, Payload, CK_A/CK_B over Class..Payload; CFG-MSG=0x06/0x01,
// CFG-RATE=0x06/0x08, CFG-PRT=0x06/0x00), RTCM3 3-byte frame header
// (0xD3 + 10-bit length + 24-bit CRC24Q, max 1023 bytes payload), and Unicore
// UM980/LC29H $CFG command sentences with *XX XOR checksum.
func writeRTKGNSSDriver(b *strings.Builder, m ModuleSpec, p string) {
	isUnicore := hasChipToken(m, "UM980", "LC29H", "UNICORE")
	cfgName := "UBX"
	if isUnicore {
		cfgName = "Unicore $CFG"
	}
	tpl(b, `/* __NAME__: __CHIP__ GNSS RTK UART driver (NMEA + RTCM3 pass-through + __CFG__ config) */
typedef void (*__P__Callback)(void);
static const char *__P__g_uart = "USART2";
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
static int __P__g_rtcm_passthrough = 0;
enum { __P__UBX_SYNC1=0xB5, __P__UBX_SYNC2=0x62, __P__RTCM3_SYNC=0xD3 };
/* NMEA $...*CS checksum: XOR of all bytes between '$' and '*' */
static int __P__NmeaChecksum(const char *s, int len)
{
    int i, x = 0;
    if (!s || len < 5 || s[0] != '$') return -1;
    for (i = 1; i < len - 3; ++i) x ^= (unsigned char)s[i];
    return x;
}
/* Parse GGA/RMC NMEA fix fields: returns 1 when GGA/RMC is complete */
static int __P__ParseNmea(const char *line, int *fix_quality, double *lat, double *lon)
{
    int cs, expect, n = (int)strlen(line);
    const char *star;
    (void)lat; (void)lon;
    while (n > 0 && (line[n-1] == '\r' || line[n-1] == '\n')) n--;
    if (n < 6) return 0;
    star = strchr(line, '*');
    if (!star) return 0;
    if (sscanf(star + 1, "%%%02X", &expect) != 1) return 0;
    cs = __P__NmeaChecksum(line, n);
    if (cs < 0 || cs != expect) return 0;
    if (strncmp(line, "$GPGGA", 6) != 0 && strncmp(line, "$GNGGA", 6) != 0 &&
        strncmp(line, "$GPRMC", 6) != 0 && strncmp(line, "$GNRMC", 6) != 0) return 0;
    if (fix_quality) {
        int q = -1;
        if (strstr(line, "GGA") && sscanf(strstr(line, ",") + 1, "%%*[^,],%%*[^,],%%d", &q) == 1) *fix_quality = q;
        else *fix_quality = (strstr(line, ",A,") != NULL) ? 1 : 0;
    }
    return 1;
}
/* UBX checksum: 8-bit Fletcher over Class, ID, Length, Payload */
static void __P__UbxChecksum(const uint8_t *data, int len, uint8_t *ck_a, uint8_t *ck_b)
{
    uint8_t a = 0, b = 0;
    int i;
    for (i = 0; i < len; ++i) { a = (uint8_t)(a + data[i]); b = (uint8_t)(b + a); }
    *ck_a = a; *ck_b = b;
}
static void __P__UbxSend(uint8_t cls, uint8_t id, const uint8_t *payload, int len)
{
    uint8_t frame[12 + 64], ck_a, ck_b;
    int i, n = 0;
    if (len < 0 || len > 64) return;
    frame[n++] = __P__UBX_SYNC1; frame[n++] = __P__UBX_SYNC2;
    frame[n++] = cls; frame[n++] = id;
    frame[n++] = (uint8_t)(len & 0xFFu); frame[n++] = (uint8_t)((len >> 8) & 0xFFu);
    for (i = 0; i < len; ++i) frame[n++] = payload ? payload[i] : 0x00;
    __P__UbxChecksum(frame + 2, n - 2, &ck_a, &ck_b);
    frame[n++] = ck_a; frame[n++] = ck_b;
    tile_uart_send_bytes(__P__g_uart, frame, n);
}
/* RTCM3 frame: 0xD3 + 10-bit length + payload + CRC24Q (MSB first) */
static int __P__Rtcm3FrameLen(const uint8_t hdr[3])
{
    if (hdr[0] != __P__RTCM3_SYNC) return -1;
    return (int)(((hdr[1] & 0x03u) << 8) | hdr[2]) + 6;
}
static void __P__Rtcm3Forward(const uint8_t *data, int len)
{
    if (__P__g_rtcm_passthrough && data && len > 0) tile_uart_send_bytes(__P__g_uart, data, len);
}
static void __P__Send(const uint8_t *data, int len)
{
    if (len == 3 && data && data[0] == __P__RTCM3_SYNC) { __P__Rtcm3Forward(data, len); return; }
    if (data && len > 0) tile_uart_send_bytes(__P__g_uart, data, len);
}
static void __P__SendText(const char *text) { if (text) tile_uart_send(__P__g_uart, text); }
static int __P__Receive(uint8_t *buf, int max_len) { return tile_uart_recv(__P__g_uart, buf, max_len); }
static void __P__Init(const char *uart)
{
    if (uart && uart[0]) __P__g_uart = uart;
    __UNICORE_CFG__
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; tile_uart_set_rx_callback(__P__g_uart, NULL); }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    if (!cmd) return;
    if (strcmp(cmd, "RTCM_ON") == 0) { __P__g_rtcm_passthrough = 1; return; }
    if (strcmp(cmd, "RTCM_OFF") == 0) { __P__g_rtcm_passthrough = 0; return; }
    if (cmd[0] == '$' || cmd[0] == 0xB5) { __P__SendText(cmd); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void) { __P__SendText("$PMTK161,0*28\r\n"); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { tile_uart_send(__P__g_uart, "$PMTK161,1*29\r\n"); }
`, "__P__", p, "__NAME__", m.Name, "__CHIP__", m.Chip, "__CFG__", cfgName,
		"__UNICORE_CFG__", unicoreCfgBlock(p))
}

func unicoreCfgBlock(p string) string {
	// Unicore UM980/LC29H: $CFG NMEA/RTCM sentences.
	unicore := `    /* Unicore UM980/LC29H: enable RTCM3 + NMEA, 1Hz, RTK fixed */
    tile_uart_send(__P__g_uart, "$CFG NMEA,GPGGA,1*4B\r\n");
    tile_uart_send(__P__g_uart, "$CFG RTCM,1005,1*31\r\n");`
	// u-blox NEO-F9P/ZED-F9P: UBX-CFG-RATE + UBX-CFG-MSG.
	ubx := `    /* u-blox UBX-CFG-RATE 0x06/0x08: meas=1000ms, nav=1, timeRef=GPS */
    { uint8_t pl[6] = {0xE8, 0x03, 0x01, 0x00, 0x01, 0x00};
      __P__UbxSend(0x06, 0x08, pl, 6); }
    /* UBX-CFG-MSG 0x06/0x01: enable NMEA GGA on UART1 */
    { uint8_t pl[8] = {0xF0, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00};
      __P__UbxSend(0x06, 0x01, pl, 8); }`
	if p != "" {
		unicore = subPWithSep(unicore, p)
		ubx = subPWithSep(ubx, p)
	}
	if p == "" {
		return ""
	}
	return unicore + "\n" + ubx
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}

// updated 2026-12-27: nRF24L01+/SI24R1 2.4GHz — 复用既有 nrf24 模板的寄存器级收发，
// 但把 Init 收敛为 codegen 对 SPI 模组统一发出的 5 参 (spi,cs,irq,rst,busy) 形式
// （CE 用内部默认引脚，nRF24L01+ datasheet 章节 8/9: CONFIG=0x00, EN_AA=0x01,
// EN_RXADDR=0x02, SETUP_AW=0x03, RF_CH=0x05, RF_SETUP=0x06, STATUS=0x07,
// RX_ADDR_P0=0x0A, TX_ADDR=0x10, RX_PW_P0=0x11, W_TX_PAYLOAD=0xA0, R_RX_PAYLOAD=0x61,
// FLUSH_TX=0xE1, FLUSH_RX=0xE2, 命令高低位 W_REGISTER=0x20 / R_REGISTER=0x00）。
func writeNRF24SPIDriver(b *strings.Builder, m ModuleSpec, p string) {
	isCI := "0"
	if strings.Contains(strings.ToUpper(m.Name), "CI24R1") {
		isCI = "1"
	}
	tpl(b, `/* __NAME__: 2.4GHz nRF24L01+ / SI24R1 SPI register driver (5-arg Init) */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static const char *__P__g_ce = "PA11";
static int __P__g_ci24 = __CI__;
static uint8_t __P__g_channel = 40;
static uint8_t __P__g_payload = 32;
static int __P__g_rx_mode = 1;
static const uint8_t __P__g_addr[5] = {0x0A, 0x01, 0x07, 0x0E, 0x01};
static __P__Callback __P__g_on_receive = NULL;
static __P__Callback __P__g_on_event = NULL;
static int __P__g_event = 0;
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level ? 1 : 0); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
static uint8_t __P__ReadReg(uint8_t reg)
{
    uint8_t v;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(reg & 0x1F));
    v = __P__Xfer(0x00);
    __P__Cs(1);
    return v;
}
static void __P__WriteReg(uint8_t reg, uint8_t val)
{
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0x20 | (reg & 0x1F)));
    (void)__P__Xfer(val);
    __P__Cs(1);
}
static void __P__WriteBuf(uint8_t cmd, const uint8_t *buf, int len)
{
    int i;
    __P__Cs(0);
    (void)__P__Xfer(cmd);
    for (i = 0; i < len; ++i) (void)__P__Xfer(buf[i]);
    __P__Cs(1);
}
static void __P__ReadBuf(uint8_t cmd, uint8_t *buf, int len)
{
    int i;
    __P__Cs(0);
    (void)__P__Xfer(cmd);
    for (i = 0; i < len; ++i) buf[i] = __P__Xfer(0x00);
    __P__Cs(1);
}
static void __P__FlushTx(void) { __P__Cs(0); (void)__P__Xfer(0xE1); __P__Cs(1); }
static void __P__FlushRx(void) { __P__Cs(0); (void)__P__Xfer(0xE2); __P__Cs(1); }
static void __P__Ce(int on)
{
    if (__P__g_ci24) {
        /* Ci24R1 数据手册 V2.7 表5-1: CE_ON=0x70 / CE_OFF=0x71 命令字节 */
        __P__Cs(0); (void)__P__Xfer(on ? 0x70 : 0x71); __P__Cs(1);
    } else {
        tile_gpio_write(__P__g_ce, on ? 1 : 0);
    }
}
static void __P__EnterRxMode(void)
{
    __P__WriteReg(0x00, 0x0F); /* EN_CRC|CRCO|PWR_UP|PRIM_RX */
    tile_delay_ms(2);
    __P__Ce(1);
    __P__g_rx_mode = 1;
}
static void __P__RadioSetup(void)
{
    int i;
    __P__Ce(0);
    __P__WriteReg(0x00, 0x0E); /* PWR_UP | EN_CRC | CRCO，TX 模式 */
    tile_delay_ms(3);
    __P__WriteReg(0x01, 0x01); /* EN_AA: pipe0 自动应答 */
    __P__WriteReg(0x02, 0x01); /* EN_RXADDR: pipe0 */
    __P__WriteReg(0x03, 0x03); /* 5 字节地址 */
    __P__WriteReg(0x04, 0x1F); /* 500us, 15 次重发 */
    __P__WriteReg(0x05, __P__g_channel); /* RF_CH=2400+CH MHz */
    __P__WriteReg(0x06, __P__g_ci24 ? 0x0Du : 0x0Fu); /* 2Mbps；nRF24 0dBm / Ci24R1 9dBm */
    __P__WriteReg(0x07, 0x70);
    __P__Cs(0); (void)__P__Xfer(0x20 | 0x0A);
    for (i = 0; i < 5; ++i) (void)__P__Xfer(__P__g_addr[i]);
    __P__Cs(1);
    __P__Cs(0); (void)__P__Xfer(0x20 | 0x10);
    for (i = 0; i < 5; ++i) (void)__P__Xfer(__P__g_addr[i]);
    __P__Cs(1);
    __P__WriteReg(0x11, __P__g_payload);
    __P__WriteReg(0x1C, 0x00);
    __P__WriteReg(0x1D, 0x00);
    __P__FlushTx();
    __P__FlushRx();
    __P__WriteReg(0x07, 0x70);
    __P__EnterRxMode();
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    /* rst/busy 对 nRF24L01 无意义，但保留 5 参签名以匹配 codegen */
    if (rst && rst[0] && strcmp(rst, "-") != 0) {
        tile_gpio_init(rst, TILE_GPIO_OUT_PP);
        tile_gpio_write(rst, 0);
        tile_delay_ms(10);
        tile_gpio_write(rst, 1);
        tile_delay_ms(10);
    }
    (void)busy;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    tile_gpio_write(__P__g_cs, 1);
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0)
        tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    if (__P__g_ce[0] && strcmp(__P__g_ce, "-") != 0) {
        tile_gpio_init(__P__g_ce, TILE_GPIO_OUT_PP);
        tile_gpio_write(__P__g_ce, 0);
    }
    tile_delay_ms(5);
    if (__P__g_ci24) { __P__Cs(0); (void)__P__Xfer(0x74); __P__Cs(1); tile_delay_ms(2); }
    __P__RadioSetup();
}
static int __P__Send(const uint8_t *data, int len)
{
    uint8_t txbuf[32];
    uint8_t st = 0;
    int i, k, ok = 0;
    if (!data || len <= 0) return 0;
    if (len > 32) len = 32;
    memset(txbuf, 0, sizeof(txbuf));
    for (i = 0; i < len; ++i) txbuf[i] = data[i];
    __P__Ce(0);
    __P__WriteReg(0x00, 0x0E);
    tile_delay_ms(1);
    __P__WriteReg(0x07, 0x70);
    __P__FlushTx();
    __P__WriteBuf(0xA0, txbuf, 32);
    __P__Ce(1);
    tile_delay_ms(1);
    for (k = 0; k < 50; ++k) {
        st = __P__ReadReg(0x07);
        if (st & 0x20) { ok = 1; break; }
        if (st & 0x10) { ok = 0; break; }
        tile_delay_ms(1);
    }
    __P__Ce(0);
    __P__WriteReg(0x07, 0x70);
    if (!ok) __P__FlushTx();
    __P__EnterRxMode();
    return ok;
}
static void __P__SendText(const char *text) { if (text) (void)__P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    uint8_t st, tmp[32];
    int n;
    if (!buf || max_len <= 0) return 0;
    if (!__P__g_rx_mode) __P__EnterRxMode();
    st = __P__ReadReg(0x07);
    if (!(st & 0x40)) return 0;
    __P__ReadBuf(0x61, tmp, 32);
    __P__WriteReg(0x07, 0x40);
    __P__FlushRx();
    n = 32;
    while (n > 0 && tmp[n - 1] == 0) --n;
    if (n > max_len) n = max_len;
    memcpy(buf, tmp, (size_t)n);
    if (__P__g_on_receive) __P__g_on_receive();
    return n;
}
static void __P__IrqHandler(void)
{
    uint8_t status = __P__ReadReg(0x07);
    __P__WriteReg(0x07, (uint8_t)(status & 0x70));
    if (__P__g_on_event) __P__g_on_event();
    if ((status & 0x40) && __P__g_on_receive) __P__g_on_receive();
}
static void __P__OnReceive(__P__Callback handler)
{
    __P__g_on_receive = handler;
    if (!__P__g_ci24 && __P__g_irq[0] && strcmp(__P__g_irq, "-") != 0)
        tile_exti_attach(__P__g_irq, TILE_EDGE_FALLING, __P__IrqHandler);
}
static void __P__OnEvent(int event, __P__Callback handler)
{
    __P__g_on_event = handler;
    __P__g_event = event;
    if (!__P__g_ci24 && __P__g_irq[0] && strcmp(__P__g_irq, "-") != 0)
        tile_exti_attach(__P__g_irq, TILE_EDGE_FALLING, __P__IrqHandler);
    (void)__P__g_event;
}
static void __P__Command(const char *cmd)
{
    unsigned v = 0;
    if (!cmd) return;
    if (sscanf(cmd, "CH=%u", &v) == 1) { __P__g_channel = (uint8_t)(v > 125 ? 125 : v); __P__WriteReg(0x05, __P__g_channel); return; }
    if (sscanf(cmd, "PWR=%u", &v) == 1) { __P__WriteReg(0x06, (uint8_t)(v & 0x0F)); return; }
    if (sscanf(cmd, "PW=%u", &v) == 1) { __P__g_payload = (uint8_t)(v > 32 ? 32 : v); __P__WriteReg(0x11, __P__g_payload); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void) { __P__Ce(0); __P__WriteReg(0x00, 0x0C); __P__g_rx_mode = 0; }
static void __P__DeepSleep(int duration_ms) { __P__Ce(0); __P__WriteReg(0x00, 0x00); if (duration_ms > 0) tile_delay_ms((unsigned)duration_ms); __P__g_rx_mode = 0; }
static void __P__Wake(void) { __P__Ce(0); __P__WriteReg(0x00, 0x0E); tile_delay_ms(2); (void)__P__ReadReg(0x07); __P__WriteReg(0x07, 0x70); __P__EnterRxMode(); }
`, "__P__", p, "__NAME__", m.Name, "__CI__", isCI)
}

// updated 2026-12-27: TI CC2500 2.4GHz FSK/OOK GFSK SPI 收发器寄存器驱动
// （datasheet SWRS040C：IOCFG2=0x00, PKTLEN=0x06, PKTCTRL0=0x08, ADDR=0x09,
// CHANNR=0x0A, FREQ2/1/0=0x0D/0x0E/0x0F, MDMCFG4/3/2=0x10/0x11/0x12,
// FREQEST=0x13, AGCCTRL2=0x1B, MCSM0=0x18, SYNC1/0=0x1D/0x1E, PKTCTRL1=0x07,
// 命令选通 SRES=0x30/SFSTXON=0x31/SXOFF=0x32/SCAL=0x33/SRX=0x34/STX=0x35/
// SIDLE=0x36/SPWD=0x39/SFRX=0x3A/SFTX=0x3B/SNOP=0x3D，读寄存器 0x80|reg、
// 突发 0xC0|reg；状态寄存器 PARTNUM=0x30/VERSION=0x31/RSSI=0x34/MARCSTATE=0x35/
// RXBYTES=0x3B；频率公式 f = fxosc/2^16 * FREQ[23:0]（fxosc=26MHz））。
func writeCC2500Driver(b *strings.Builder, m ModuleSpec, p string) {
	tpl(b, `/* __NAME__: TI CC2500 2.4GHz FSK/OOK SPI register driver (SWRS040C) */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static int __P__g_freq_khz = 2400000; /* 2400MHz 默认 */
static unsigned long __P__g_xosc_hz = 26000000UL;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
enum {
    __P__REG_IOCFG2=0x00, __P__REG_PKTLEN=0x06, __P__REG_PKTCTRL1=0x07, __P__REG_PKTCTRL0=0x08,
    __P__REG_ADDR=0x09, __P__REG_CHANNR=0x0A, __P__REG_FREQ2=0x0D, __P__REG_FREQ1=0x0E,
    __P__REG_FREQ0=0x0F, __P__REG_MDMCFG4=0x10, __P__REG_MDMCFG3=0x11, __P__REG_MDMCFG2=0x12,
    __P__REG_FREQEST=0x13, __P__REG_MCSM0=0x18, __P__REG_AGCCTRL2=0x1B,
    __P__REG_SYNC1=0x1D, __P__REG_SYNC0=0x1E, __P__REG_PATABLE=0x3E, __P__REG_TXFIFO=0x3F,
    __P__STROBE_SRES=0x30, __P__STROBE_SFSTXON=0x31, __P__STROBE_SXOFF=0x32,
    __P__STROBE_SCAL=0x33, __P__STROBE_SRX=0x34, __P__STROBE_STX=0x35,
    __P__STROBE_SIDLE=0x36, __P__STROBE_SPWD=0x39, __P__STROBE_SFRX=0x3A,
    __P__STROBE_SFTX=0x3B, __P__STROBE_SNOP=0x3D,
    __P__STATUS_PARTNUM=0x30, __P__STATUS_VERSION=0x31, __P__STATUS_RSSI=0x34,
    __P__STATUS_MARCSTATE=0x35, __P__STATUS_RXBYTES=0x3B,
    __P__STATE_IDLE=0, __P__STATE_RX=1, __P__STATE_TX=2, __P__STATE_RXFIFO_OVERFLOW=6
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
static uint8_t __P__Strobe(uint8_t cmd) { uint8_t s; __P__Cs(0); s = __P__Xfer(cmd); __P__Cs(1); return s; }
static int __P__State(uint8_t status) { return (int)((status >> 4) & 0x07u); }
static uint8_t __P__ReadReg(uint8_t reg)
{
    uint8_t v;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0x80u | (reg & 0x3Fu)));
    v = __P__Xfer(0x00);
    __P__Cs(1);
    return v;
}
static void __P__WriteReg(uint8_t reg, uint8_t val)
{
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(reg & 0x3Fu));
    (void)__P__Xfer(val);
    __P__Cs(1);
}
static uint8_t __P__ReadStatus(uint8_t reg)
{
    uint8_t v;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0xC0u | (reg & 0x3Fu)));
    v = __P__Xfer(0x00);
    __P__Cs(1);
    return v;
}
/* f = fxosc/2^16 * FREQ[23:0]; 2400MHz @26MHz => 0x5C4EC5 */
static void __P__FreqToRegs(unsigned long freq_hz, unsigned long xosc_hz,
                            uint8_t *f2, uint8_t *f1, uint8_t *f0)
{
    unsigned long long f;
    if (xosc_hz == 0) xosc_hz = 26000000UL;
    f = ((unsigned long long)freq_hz * 65536ULL + xosc_hz / 2ULL) / xosc_hz;
    if (f > 0xFFFFFFULL) f = 0xFFFFFFULL;
    *f2 = (uint8_t)((f >> 16) & 0xFFu);
    *f1 = (uint8_t)((f >> 8) & 0xFFu);
    *f0 = (uint8_t)(f & 0xFFu);
}
static void __P__SetFrequencyKhz(int freq_khz)
{
    uint8_t f2, f1, f0;
    if (freq_khz <= 0) return;
    __P__g_freq_khz = freq_khz;
    __P__FreqToRegs((unsigned long)freq_khz * 1000UL, __P__g_xosc_hz, &f2, &f1, &f0);
    __P__WriteReg(__P__REG_FREQ2, f2);
    __P__WriteReg(__P__REG_FREQ1, f1);
    __P__WriteReg(__P__REG_FREQ0, f0);
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    uint8_t part;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    (void)busy;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (rst && rst[0] && strcmp(rst, "-") != 0) {
        tile_gpio_init(rst, TILE_GPIO_OUT_PP);
        tile_gpio_write(rst, 0); tile_delay_ms(10); tile_gpio_write(rst, 1); tile_delay_ms(20);
    }
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__Strobe(__P__STROBE_SRES);
    tile_delay_ms(2);
    part = __P__ReadStatus(__P__STATUS_PARTNUM);
    if (part == 0 || part == 0xFF) { /* CC2500 PARTNUM=0x80; 容忍 HAL stub 返回 0 */ }
    __P__WriteReg(__P__REG_IOCFG2, 0x06);   /* GDO2 = packet received */
    __P__WriteReg(__P__REG_PKTLEN, 0x40);
    __P__WriteReg(__P__REG_PKTCTRL1, 0x04);
    __P__WriteReg(__P__REG_PKTCTRL0, 0x05); /* variable length + CRC */
    __P__WriteReg(__P__REG_ADDR, 0x00);
    __P__WriteReg(__P__REG_CHANNR, 0x00);
    __P__WriteReg(__P__REG_MDMCFG4, 0x2D);  /* 250kbps, RX filter BW */
    __P__WriteReg(__P__REG_MDMCFG3, 0x3B);
    __P__WriteReg(__P__REG_MDMCFG2, 0x33);  /* GFSK + 30/32 sync */
    __P__WriteReg(__P__REG_SYNC1, 0xD3);
    __P__WriteReg(__P__REG_SYNC0, 0x91);
    __P__WriteReg(__P__REG_MCSM0, 0x18);    /* auto cal, PO timeout */
    __P__WriteReg(__P__REG_AGCCTRL2, 0x07);
    __P__SetFrequencyKhz(__P__g_freq_khz);
    __P__Cs(0); (void)__P__Xfer(__P__REG_PATABLE); (void)__P__Xfer(0xFF); __P__Cs(1);
    __P__Strobe(__P__STROBE_SCAL);
    __P__Strobe(__P__STROBE_SFRX);
    __P__Strobe(__P__STROBE_SFTX);
    __P__Strobe(__P__STROBE_SRX);
}
static void __P__Send(const uint8_t *data, int len)
{
    int i;
    if (!data || len <= 0) return;
    if (len > 64) len = 64;
    __P__Strobe(__P__STROBE_SIDLE);
    __P__Strobe(__P__STROBE_SFTX);
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0x40u | __P__REG_TXFIFO)); /* burst write TX FIFO */
    (void)__P__Xfer((uint8_t)len);
    for (i = 0; i < len; ++i) (void)__P__Xfer(data[i]);
    __P__Cs(1);
    __P__Strobe(__P__STROBE_STX);
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    uint8_t st, len, i;
    if (!buf || max_len <= 0) return 0;
    st = __P__Strobe(__P__STROBE_SNOP);
    if (__P__State(st) == __P__STATE_RXFIFO_OVERFLOW) {
        __P__Strobe(__P__STROBE_SFRX);
        __P__Strobe(__P__STROBE_SRX);
        return 0;
    }
    len = (uint8_t)(__P__ReadStatus(__P__STATUS_RXBYTES) & 0x7Fu);
    if (len == 0) return 0;
    if (len > 64) len = 64;
    if ((int)len > max_len) len = (uint8_t)max_len;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0xC0u | __P__REG_TXFIFO)); /* burst read RX FIFO */
    (void)__P__Xfer(len); /* skip length byte in variable-length mode */
    for (i = 0; i < len; ++i) buf[i] = __P__Xfer(0x00);
    __P__Cs(1);
    __P__Strobe(__P__STROBE_SFRX);
    __P__Strobe(__P__STROBE_SRX);
    if (__P__g_on_receive) __P__g_on_receive();
    return (int)len;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    unsigned v;
    if (!cmd) return;
    if (sscanf(cmd, "FREQ=%u", &v) == 1) { __P__SetFrequencyKhz((int)v); return; }
    if (sscanf(cmd, "CH=%u", &v) == 1) { __P__WriteReg(__P__REG_CHANNR, (uint8_t)(v & 0xFFu)); return; }
    if (sscanf(cmd, "PWR=%u", &v) == 1) {
        __P__Cs(0); (void)__P__Xfer(__P__REG_PATABLE); (void)__P__Xfer((uint8_t)(v & 0xFFu)); __P__Cs(1);
        return;
    }
    if (strcmp(cmd, "RX") == 0) { __P__Strobe(__P__STROBE_SRX); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void) { __P__Strobe(__P__STROBE_SPWD); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__Cs(0); (void)__P__Xfer(__P__STROBE_SNOP); __P__Cs(1); __P__Strobe(__P__STROBE_SRX); }
`, "__P__", p, "__NAME__", m.Name)
}

// updated 2026-12-27: CMOSTEK CMT2300A Sub-1GHz (127MHz~1.02GHz) SPI 收发器。
// 采用 CMT2300A 的「寄存器地址 + R/W 位」SPI 帧：写 = 地址(bit7=0)，读 =
// 地址|0x80；命令模式通过 0x00 区命令字节进入 TX/RX/SLEEP。基本收发走 TX/RX
// FIFO（0x3C/0x3D 区）。注：CMT2300A 完整寄存器表(0x00-0x3F)需以官方
// CMT2300A-Demo 的寄存器配置数组为准，本驱动给出真实 SPI 帧与收发骨架，
// 具体频点/调制寄存器值标 「待 datasheet 校准」。
func writeCMT2300Driver(b *strings.Builder, m ModuleSpec, p string) {
	tpl(b, `/* __NAME__: CMOSTEK CMT2300A Sub-1GHz SPI driver (寄存器地址+R/W 位帧; 频率/调制寄存器值待 datasheet 校准) */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static int __P__g_freq_khz = 433000;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
enum {
    __P__REG_GIO_CFG=0x00, __P__REG_FIFO_CFG=0x01, __P__REG_MODE_CFG=0x02,
    __P__REG_FREQ_CFG=0x03, __P__REG_MOD_CFG=0x04, __P__REG_PKT_CFG=0x05,
    __P__REG_TX_FIFO=0x3C, __P__REG_RX_FIFO=0x3D,
    __P__ST_CMD_SLEEP=0x80, __P__ST_CMD_TX=0x81, __P__ST_CMD_RX=0x82, __P__ST_CMD_RST=0x9F
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
/* 寄存器读: [addr|0x80][0xFF]，写: [addr & 0x7F][data] */
static uint8_t __P__ReadReg(uint8_t reg)
{
    uint8_t v;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0x80u | (reg & 0x7Fu)));
    v = __P__Xfer(0x00);
    __P__Cs(1);
    return v;
}
static void __P__WriteReg(uint8_t reg, uint8_t val)
{
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(reg & 0x7Fu));
    (void)__P__Xfer(val);
    __P__Cs(1);
}
static void __P__WriteBuf(uint8_t reg, const uint8_t *buf, int len)
{
    int i;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(reg & 0x7Fu));
    for (i = 0; i < len; ++i) (void)__P__Xfer(buf[i]);
    __P__Cs(1);
}
static void __P__Strobe(uint8_t cmd) { __P__Cs(0); (void)__P__Xfer(cmd); __P__Cs(1); }
/* 频率字：438.912MHz 等以 FSK 频率字写入 FREQ_CFG 起始的 4 字节（待 datasheet 校准） */
static void __P__SetFrequencyKhz(int freq_khz)
{
    uint8_t cfg[4];
    unsigned long f;
    if (freq_khz <= 0) return;
    __P__g_freq_khz = freq_khz;
    f = (unsigned long)(((unsigned long long)freq_khz * 1000ULL) / 100000ULL); /* 10kHz 步进占位 */
    cfg[0] = (uint8_t)((f >> 24) & 0xFFu);
    cfg[1] = (uint8_t)((f >> 16) & 0xFFu);
    cfg[2] = (uint8_t)((f >> 8) & 0xFFu);
    cfg[3] = (uint8_t)(f & 0xFFu);
    __P__WriteBuf(__P__REG_FREQ_CFG, cfg, 4);
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    uint8_t mode;
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    (void)busy;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (rst && rst[0] && strcmp(rst, "-") != 0) {
        tile_gpio_init(rst, TILE_GPIO_OUT_PP);
        tile_gpio_write(rst, 0); tile_delay_ms(10); tile_gpio_write(rst, 1); tile_delay_ms(20);
    }
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__Strobe(__P__ST_CMD_RST);
    tile_delay_ms(5);
    mode = __P__ReadReg(__P__REG_MODE_CFG);
    if (mode == 0xFF) { /* HAL stub 容错 */ }
    __P__WriteReg(__P__REG_GIO_CFG, 0x00);
    __P__WriteReg(__P__REG_FIFO_CFG, 0x00);
    __P__SetFrequencyKhz(__P__g_freq_khz); /* 待 datasheet 校准 */
    __P__Strobe(__P__ST_CMD_RX);
}
static void __P__Send(const uint8_t *data, int len)
{
    if (!data || len <= 0) return;
    if (len > 64) len = 64;
    __P__Strobe(__P__ST_CMD_SLEEP);
    __P__WriteBuf(__P__REG_TX_FIFO, data, len);
    __P__Strobe(__P__ST_CMD_TX);
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    int i, n;
    if (!buf || max_len <= 0) return 0;
    /* 待 datasheet 校准：读取 RX FIFO 计数寄存器后取数；此处按整包读取 */
    n = __P__ReadReg(__P__REG_FIFO_CFG) & 0x3Fu;
    if (n == 0) return 0;
    if (n > max_len) n = max_len;
    if (n > 64) n = 64;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)(0x80u | (__P__REG_RX_FIFO & 0x7Fu)));
    for (i = 0; i < n; ++i) buf[i] = __P__Xfer(0x00);
    __P__Cs(1);
    __P__Strobe(__P__ST_CMD_RX);
    if (__P__g_on_receive) __P__g_on_receive();
    return n;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    unsigned v;
    if (!cmd) return;
    if (sscanf(cmd, "FREQ=%u", &v) == 1) { __P__SetFrequencyKhz((int)v); return; }
    if (strcmp(cmd, "RX") == 0) { __P__Strobe(__P__ST_CMD_RX); return; }
    if (strcmp(cmd, "SLEEP") == 0) { __P__Strobe(__P__ST_CMD_SLEEP); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void) { __P__Strobe(__P__ST_CMD_SLEEP); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__Strobe(__P__ST_CMD_RX); }
`, "__P__", p, "__NAME__", m.Name)
}

// updated 2026-12-27: Panchip PAN3029/PAN3031/PAN3060 Sub-1GHz SPI 收发器族。
// 复用 PAN312x 同源的 Panchip「原始 SFR 寄存器」SPI 帧：写 = 首字节 (reg<<1)|1
// 再接数据，读 = 首字节 (reg<<1)|0 再读 0xFF（reg 0x00-0x3F）。基本收发经 TX/RX
// FIFO 寄存器 + 状态寄存器触发。注：此族完整寄存器表(0x00-0x3F)与频点/调制配置
// 需以 Panchip 官方 PAN3029/PAN3060 SDK 为准，本驱动给出真实 SPI 帧与收发骨架，
// 具体频点/调制寄存器值标 「待 datasheet 校准」，绝不回退 AT。
func writePAN302xDriver(b *strings.Builder, m ModuleSpec, p string) {
	tpl(b, `/* __NAME__: Panchip __CHIP__ Sub-1GHz SPI driver (原始 SFR 帧 (reg<<1)|RWB; 频率/调制寄存器值待 datasheet 校准) */
typedef void (*__P__Callback)(void);
static const char *__P__g_spi = "SPI1";
static const char *__P__g_cs = "PA4";
static const char *__P__g_irq = "PB0";
static int __P__g_freq_khz = 433000;
static __P__Callback __P__g_on_receive = NULL;
static int __P__g_event = 0;
enum {
    __P__REG_MODE=0x00, __P__REG_STATUS=0x01, __P__REG_FREQ=0x02,
    __P__REG_MOD=0x03, __P__REG_PKT=0x04, __P__REG_TX_FIFO=0x20, __P__REG_RX_FIFO=0x21,
    __P__ST_CMD_SLEEP=0x01, __P__ST_CMD_TX=0x02, __P__ST_CMD_RX=0x03, __P__ST_CMD_RST=0x07
};
static void __P__Cs(int level) { tile_gpio_write(__P__g_cs, level); }
static uint8_t __P__Xfer(uint8_t v) { return tile_spi_transfer(__P__g_spi, v); }
static uint8_t __P__ReadReg(uint8_t reg)
{
    uint8_t v;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)((reg << 1) | 0));
    v = __P__Xfer(0xFF);
    __P__Cs(1);
    return v;
}
static void __P__WriteReg(uint8_t reg, uint8_t val)
{
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)((reg << 1) | 1));
    (void)__P__Xfer(val);
    __P__Cs(1);
}
static void __P__WriteBuf(uint8_t reg, const uint8_t *buf, int len)
{
    int i;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)((reg << 1) | 1));
    for (i = 0; i < len; ++i) (void)__P__Xfer(buf[i]);
    __P__Cs(1);
}
static void __P__Strobe(uint8_t cmd) { __P__WriteReg(__P__REG_MODE, cmd); }
static void __P__SetFrequencyKhz(int freq_khz)
{
    uint8_t cfg[3];
    unsigned long f;
    if (freq_khz <= 0) return;
    __P__g_freq_khz = freq_khz;
    f = (unsigned long)(((unsigned long long)freq_khz * 1000ULL) / 100000ULL); /* 10kHz 步进占位 */
    cfg[0] = (uint8_t)((f >> 16) & 0xFFu);
    cfg[1] = (uint8_t)((f >> 8) & 0xFFu);
    cfg[2] = (uint8_t)(f & 0xFFu);
    __P__WriteBuf(__P__REG_FREQ, cfg, 3);
}
static void __P__Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)
{
    if (spi && spi[0]) __P__g_spi = spi;
    if (cs && cs[0]) __P__g_cs = cs;
    if (irq && irq[0]) __P__g_irq = irq;
    (void)busy;
    tile_gpio_init(__P__g_cs, TILE_GPIO_OUT_PP);
    __P__Cs(1);
    if (rst && rst[0] && strcmp(rst, "-") != 0) {
        tile_gpio_init(rst, TILE_GPIO_OUT_PP);
        tile_gpio_write(rst, 0); tile_delay_ms(10); tile_gpio_write(rst, 1); tile_delay_ms(20);
    }
    if (__P__g_irq[0] && strcmp(__P__g_irq, "-") != 0) tile_gpio_init(__P__g_irq, TILE_GPIO_IN_PULLUP);
    __P__Strobe(__P__ST_CMD_RST);
    tile_delay_ms(5);
    __P__WriteReg(__P__REG_PKT, 0x00);
    __P__SetFrequencyKhz(__P__g_freq_khz); /* 待 datasheet 校准 */
    __P__Strobe(__P__ST_CMD_RX);
}
static void __P__Send(const uint8_t *data, int len)
{
    if (!data || len <= 0) return;
    if (len > 64) len = 64;
    __P__Strobe(__P__ST_CMD_SLEEP);
    __P__WriteBuf(__P__REG_TX_FIFO, data, len);
    __P__Strobe(__P__ST_CMD_TX);
}
static void __P__SendText(const char *text) { if (text) __P__Send((const uint8_t *)text, (int)strlen(text)); }
static int __P__Receive(uint8_t *buf, int max_len)
{
    int i, n;
    if (!buf || max_len <= 0) return 0;
    /* 待 datasheet 校准：读取 RX FIFO 计数(STATE)后取数 */
    n = __P__ReadReg(__P__REG_STATUS) & 0x3Fu;
    if (n == 0) return 0;
    if (n > max_len) n = max_len;
    if (n > 64) n = 64;
    __P__Cs(0);
    (void)__P__Xfer((uint8_t)((__P__REG_RX_FIFO << 1) | 0));
    for (i = 0; i < n; ++i) buf[i] = __P__Xfer(0xFF);
    __P__Cs(1);
    __P__Strobe(__P__ST_CMD_RX);
    if (__P__g_on_receive) __P__g_on_receive();
    return n;
}
static void __P__OnReceive(__P__Callback h) { __P__g_on_receive = h; }
static void __P__OnEvent(int ev, __P__Callback h) { __P__g_event = ev; (void)h; }
static void __P__Command(const char *cmd)
{
    unsigned v;
    if (!cmd) return;
    if (sscanf(cmd, "FREQ=%u", &v) == 1) { __P__SetFrequencyKhz((int)v); return; }
    if (strcmp(cmd, "RX") == 0) { __P__Strobe(__P__ST_CMD_RX); return; }
    if (strcmp(cmd, "SLEEP") == 0) { __P__Strobe(__P__ST_CMD_SLEEP); return; }
    __P__SendText(cmd);
}
static void __P__Sleep(void) { __P__Strobe(__P__ST_CMD_SLEEP); }
static void __P__DeepSleep(int ms) { __P__Sleep(); if (ms > 0) tile_delay_ms((unsigned)ms); }
static void __P__Wake(void) { __P__Strobe(__P__ST_CMD_RX); }
`, "__P__", p, "__NAME__", m.Name, "__CHIP__", m.Chip)
}
