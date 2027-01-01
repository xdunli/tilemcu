//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
)

// T4 wired-bus honesty driver dispatch for the 10000-catalog gap modules.
//
// The generic UART/AT fallback used to emit `"AT"`/`"OK"` handshakes and
// `AT+SLEEP`/`AT+DEEPSLEEP` for isolated RS-485 transceivers, CAN transceivers,
// isolated DC-DC power bricks and USB-UART bridges — none of which have an AT
// command set. This file replaces that false driver with:
//   - a real DE/RE direction-control RS-485 driver built on writeRS485Driver
//     (same 1-arg Init signature expected by codegen), and
//   - WriteDisabledModuleDriver (no Init/Send/Recv API) for passive/board-level
//     modules that have no host-programmable registers.
//
// Every profile keeps the existing 1-argument UART Init compatibility so
// codegen's (Category, Interface, Profile) compile matrix continues to pass.

type t4WiredKind string

const (
	t4NoSDK          t4WiredKind = "no_sdk_required"
	t4RS485DE        t4WiredKind = "rs485_de_re"
	t4CANUnavailable t4WiredKind = "can_controller_required"
)

func t4WiredClassify(m catalog.ModuleSpec) t4WiredKind {
	if !strings.Contains(m.Summary, "缺口目录模组：") || m.Category != "wired_bus" || m.Interface != "UART" {
		return ""
	}
	up := strings.ToUpper(m.Name + " " + m.Summary)
	// CAN transceivers / isolated CAN modules need an external CAN controller
	// (e.g. MCP2515) on the MCU side; they have no AT command set.
	if strings.Contains(up, "CAN") {
		return t4CANUnavailable
	}
	// Isolated / half-duplex RS-485 transceivers: real UART + DE/RE direction
	// control driver (writeRS485Driver provides the actual GPIO toggling).
	if strings.Contains(up, "485") || strings.Contains(up, "RSM") ||
		strings.Contains(up, "ISO1042") || strings.Contains(up, "ADM2483") {
		return t4RS485DE
	}
	// RS232 / isolated RS232 / USB-UART bridge / Ethernet bridge / power brick
	// are all board-level with no host AT command set.
	return t4NoSDK
}

func writeT4WiredDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) bool {
	kind := t4WiredClassify(m)
	switch kind {
	case t4RS485DE:
		fmt.Fprintf(b, "/* %s: 隔离 RS-485 收发器，真实 UART + DE/RE 方向控制（无 AT 指令集） */\n", m.Name)
		// writeRS485Driver emits a 4-arg Init; strip that definition and emit
		// the 1-arg Init that codegen emits for UART modules, applying the
		// DE/RE defaults (PA8 / auto-direction) directly.
		tmp := &strings.Builder{}
		writeRS485Driver(tmp, m, prefix)
		src := strings.Replace(tmp.String(), "static void "+prefix+"_Init(const char *uart, const char *de_pin, const char *re_pin, int baud)\n{\n",
			"static void "+prefix+"_Init(const char *uart)\n{\n", 1)
		src = strings.Replace(src, "    if (uart && uart[0]) "+prefix+"g_uart = uart;\n    if (de_pin && de_pin[0]) "+prefix+"g_de = de_pin;\n    if (re_pin && re_pin[0]) "+prefix+"g_re = re_pin;\n    tile_uart_init("+prefix+"g_uart, baud > 0 ? baud : 9600, \"PA9\", \"PA10\");\n",
			"    if (uart && uart[0]) "+prefix+"g_uart = uart;\n    tile_uart_init("+prefix+"g_uart, 9600, \"PA9\", \"PA10\");\n", 1)
		b.WriteString(src)
		return true
	case t4CANUnavailable, t4NoSDK:
		fmt.Fprintf(b, "/* %s: %s；无主机侧 AT/SPI 驱动，禁止伪造 SDK。 */\n", m.Name,
			map[t4WiredKind]string{
				t4CANUnavailable: "隔离 CAN 收发器/模块，需外接 CAN 控制器（如 MCP2515）并按其驱动调用",
				t4NoSDK:          "板级/隔离/电源/串口桥类器件，按数据手册接线，MCU 侧使用 UART/GPIO 调用边界",
			}[kind])
		WriteDisabledModuleDriver(b, m, prefix)
		return true
	}
	return false
}
