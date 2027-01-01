package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPAN3120DriverUsesVariablePacketsAndConfigurableGc1131Pins(t *testing.T) {
	m := ModuleByName("Ai-SG01-P")
	if m == nil {
		t.Fatal("Ai-SG01-P missing from module catalog")
	}
	var sb strings.Builder
	writePAN3120Driver(&sb, *m, "tilemcu_ai_sg01_p_")
	h := sb.String()
	for _, want := range []string{
		"RxVariablePackedCrcEnable",
		"TxVariablePackedCrcEnable",
		"0x61u",
		"0x21u",
		// 500kHz 中频 0x100000 的高字节不得被 0x0F 掩掉；0x186 需清 bit7（Msk=0xF0）。
		"b3[2] = (uint8_t)((mid_val >> 16) & 0xFFu);",
		"XRmW(0x186, 0xF1u, 0x01u);",
		"PR16(0x205)",
		"RX_LENGTH_IN_PACKET",
		"if (len > 64) len = 64;",
		"EnterTxCmd(int len)",
		"EnterTxCmd(len)",
		"const char *cps, const char *csd",
		"tilemcu_ai_sg01_p__g_cps",
		"tilemcu_ai_sg01_p__g_csd",
		"g_has_gc1131 = 1",
		"XRmW(0x1B1, 0xF0u, 0x00u);",
		"XRmW(0x1B0, 0x00u, 0x40u);",
		"XRmW(0x1B2, 0x04u, 0x00u);",
		"if ((cts & 0xC0u) == 0x40u) return 1;",
		"return (cts & 0xC0u) == 0x40u;",
		// Ai-SG01-P 按官方 at_command_firmware.c 默认 POWER_DCDC_0402 + POWER_N5dBm（-5dBm）并开启 DCDC。
		"芯片侧 -5dBm",
		"PRmW(0x72C, 0xF8u, 0x08u);",
		"PRmW(0x448, 0x3Fu, 0x02u);",
		"PRmW(0x751, 0xF0u, 0xC0u);",
		"PRmW(0x740, 0x80u, 0x80u);",
		"XRmW(0x006, 0x80u, 0x80u);",
		"XRmW(0x2C5, 0xC0u, 0x00u);",
		"PRmW(0x72E, 0x1Fu, 0x0Du);",
		// Receive() 使用 0x23 定点清状态，不再碰 RX FIFO 0x53B，并带 100ms 短轮询窗口。
		"ClearStatusMask(0x08u);",
		"ClearStatusMask(0x06u);",
		"for (k = 0; k < 100; ++k)",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("PAN3120 Ai-SG01-P driver missing %q", want)
		}
	}
	for _, stale := range []string{
		"cts == 0x70u",
		"uint8_t payload[4]",
		"len > 4",
		"fixed payload len 4",
		"tile_gpio_write(\"PB11\"",
		"tile_gpio_write(\"PB0\"",
		"XRmW(0x1B1, 0x0Fu",
		"b3[2] = (uint8_t)((mid_val >> 16) & 0x0Fu);",
		"XRmW(0x186, 0x71u, 0x01u);",
		"PRmW(0x72C, 0xF8u, 0x50u);",
		"PRmW(0x448, 0x3Fu, 0x07u);",
		"PRmW(0x72C, 0xF8u, 0xD0u);",
		"PRmW(0x448, 0x3Fu, 0x3Fu);",
		"PRmW(0x740, 0x80u, 0x00u);",
		"FlushRxFifo",
		"0x53B",
		"芯片侧 3dBm",
		"20dBm",
		"__PA_",
		"__P__",
		"cmd[3] = 0x10u;",
	} {
		if strings.Contains(h, stale) {
			t.Errorf("PAN3120 driver still contains fixed/hardcoded logic %q", stale)
		}
	}

	// Send(): 必须先 EnterReady -> Gc1131Mode(1) -> ClearStatus -> ConfigureTx，且不得被旧 RX_DONE 误判打断。
	sendStart := strings.Index(h, "static int tilemcu_ai_sg01_p__Send(")
	sendEnd := strings.Index(h[sendStart:], "static void tilemcu_ai_sg01_p__SendText(")
	if sendStart < 0 || sendEnd < 0 {
		t.Fatal("cannot locate generated PAN3120 Send() body")
	}
	sendBody := h[sendStart : sendStart+sendEnd]
	wantOrder := strings.Join([]string{
		"tilemcu_ai_sg01_p__EnterReady();",
		"tilemcu_ai_sg01_p__Gc1131Mode(1);",
		"tilemcu_ai_sg01_p__ClearStatus();",
		"tilemcu_ai_sg01_p__ConfigureTx();",
	}, "\n    ")
	if !strings.Contains(sendBody, wantOrder) {
		t.Errorf("PAN3120 Send() order is wrong, want EnterReady -> Gc1131Mode(1) -> ClearStatus -> ConfigureTx")
	}
	if strings.Contains(sendBody, "st[0] & 0x02u") {
		t.Errorf("PAN3120 Send() still aborts TX wait on stale RX_DONE bit")
	}

	// Receive(): 只做定点 0x23 清状态，完全不读写 RX FIFO 0x53B，也不在 RX 态调用全量 ClearStatus。
	recvStart := strings.Index(h, "static int tilemcu_ai_sg01_p__Receive(")
	recvEnd := strings.Index(h[recvStart:], "static void tilemcu_ai_sg01_p__IrqHandler(")
	if recvStart < 0 || recvEnd < 0 {
		t.Fatal("cannot locate generated PAN3120 Receive() body")
	}
	recvBody := h[recvStart : recvStart+recvEnd]
	if strings.Contains(recvBody, "tilemcu_ai_sg01_p__ClearStatus();") {
		t.Errorf("PAN3120 Receive() must not call full ClearStatus() in RX state")
	}
	if strings.Contains(recvBody, "FlushRxFifo") || strings.Contains(recvBody, "0x53B") {
		t.Errorf("PAN3120 Receive() must not touch RX FIFO flush register 0x53B")
	}
}

// 变长包模式（0x21/0x61，RXLEN=0）：TX FIFO 只写 payload，不额外写长度字节；
// 长度由 COMMAND_START_TX 的 TXLEN 字段（EnterTxCmd(len)）交给芯片硬件插入。
func TestPAN3120VariablePacketSendsPayloadOnlyWithTxlLength(t *testing.T) {
	m := ModuleByName("Ai-SG01-P")
	if m == nil {
		t.Fatal("Ai-SG01-P missing from module catalog")
	}
	var sb strings.Builder
	writePAN3120Driver(&sb, *m, "tilemcu_ai_sg01_p_")
	h := sb.String()
	for _, want := range []string{
		"for (i = 0; i < len; ++i) (void)tilemcu_ai_sg01_p__Xfer(data[i]);",
		"cmd[4] = (uint8_t)(len & 0xFF);",
		"cmd[5] = (uint8_t)((len >> 8) & 0x1F);",
		"tilemcu_ai_sg01_p__EnterTxCmd(len);",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("PAN3120 variable packet driver missing %q", want)
		}
	}
	if strings.Contains(h, "Xfer((uint8_t)(len & 0xFF))") || strings.Contains(h, "Xfer((uint8_t)len)") {
		t.Errorf("PAN3120 Send() must not prepend a length byte to TX FIFO in variable packet mode")
	}
}

func TestPAN3120RegularAiSG01Keeps20dBm(t *testing.T) {
	m := ModuleByName("Ai-SG01")
	if m == nil {
		t.Fatal("Ai-SG01 missing from module catalog")
	}
	var sb strings.Builder
	writePAN3120Driver(&sb, *m, "tilemcu_ai_sg01_")
	h := sb.String()
	for _, want := range []string{
		"g_has_gc1131 = 0",
		"20dBm",
		"b3[2] = (uint8_t)((mid_val >> 16) & 0xFFu);",
		"XRmW(0x186, 0xF1u, 0x01u);",
		"PRmW(0x72C, 0xF8u, 0xD0u);",
		"PRmW(0x448, 0x3Fu, 0x3Fu);",
		"cmd[3] = 0x00u;",
		"PRmW(0x740, 0x80u, 0x00u);",
		"PRmW(0x751, 0xF0u, 0xC0u);",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("PAN3120 Ai-SG01 driver missing %q", want)
		}
	}
	for _, stale := range []string{
		"PRmW(0x72C, 0xF8u, 0x50u);",
		"PRmW(0x448, 0x3Fu, 0x07u);",
		"PRmW(0x740, 0x80u, 0x80u);",
		"XRmW(0x006, 0x80u, 0x80u);",
		"XRmW(0x2C5, 0xC0u, 0x00u);",
		"PRmW(0x72E, 0x1Fu, 0x0Du);",
		"芯片侧 3dBm",
		"芯片侧 -5dBm",
		"__PA_",
		"__P__",
		"cmd[3] = 0x10u;",
	} {
		if strings.Contains(h, stale) {
			t.Errorf("PAN3120 Ai-SG01 driver should keep 20dBm, found %q", stale)
		}
	}
}

func TestPAN3120ModuleInitParamsAndValidation(t *testing.T) {
	pSpec := ModuleByName("Ai-SG01-P")
	if pSpec == nil {
		t.Fatal("Ai-SG01-P missing")
	}
	def := moduleInitDef(*pSpec)
	defaults := map[string]string{}
	for _, pd := range def.Params {
		defaults[pd.Key] = pd.Default
	}
	if defaults["cps"] != "PB0" || defaults["csd"] != "PB11" || defaults["rst_n"] != "PB14" || defaults["irq"] != "PB1" {
		t.Fatalf("Ai-SG01-P module.init defaults = %+v", defaults)
	}
	sgSpec := ModuleByName("Ai-SG01")
	if sgSpec == nil {
		t.Fatal("Ai-SG01 missing")
	}
	for _, pd := range moduleInitDef(*sgSpec).Params {
		if pd.Key == "cps" || pd.Key == "csd" {
			t.Fatalf("Ai-SG01 (non-P) should not expose %s", pd.Key)
		}
	}

	newProject := func(csd string) *Project {
		p := NewProject("PAN3120冲突测试", "STM32F103C8T6")
		r := p.Main()
		mod := p.AddBlock(r, "module.init", 0, 0)
		mod.Params["module"] = "Ai-SG01-P"
		mod.Params["spi"] = "SPI1"
		mod.Params["cs"] = "PA4"
		mod.Params["irq"] = "PB1"
		mod.Params["rst_n"] = "PB14"
		mod.Params["busy"] = "-"
		mod.Params["cps"] = "PB0"
		mod.Params["csd"] = csd

		oled := p.AddBlock(r, "oled.init", 0, 100)
		oled.Params["interface"] = "I2C"
		oled.Params["i2c"] = "I2C2"
		oled.Params["scl"] = "PB10"
		oled.Params["sda"] = "PB11"
		return p
	}
	hasPB11Conflict := func(p *Project) bool {
		for _, issue := range ValidateProject(p) {
			if issue.Severity == "error" && strings.Contains(issue.Message, "引脚 PB11 冲突") &&
				strings.Contains(issue.Message, "GC1131 CSD") {
				return true
			}
		}
		return false
	}
	if !hasPB11Conflict(newProject("PB11")) {
		t.Fatalf("ValidateProject must report GC1131 CSD PB11 conflict with OLED I2C2 SDA: %+v", ValidateProject(newProject("PB11")))
	}
	if hasPB11Conflict(newProject("PB12")) {
		t.Fatalf("moving CSD to PB12 should resolve PB11 conflict: %+v", ValidateProject(newProject("PB12")))
	}

	// Existing projects may omit cps/csd; validation must still use the board defaults.
	pOld := newProject("")
	delete(pOld.Routines[0].Blocks[0].Params, "cps")
	delete(pOld.Routines[0].Blocks[0].Params, "csd")
	if !hasPB11Conflict(pOld) {
		t.Fatalf("missing cps/csd on Ai-SG01-P should fall back to PB0/PB11 and report PB11 conflict: %+v", ValidateProject(pOld))
	}
}

func TestPAN3120ExportPassesGc1131Pins(t *testing.T) {
	specs := RadioPingPongSpecs()
	var spec radioPingPongSpec
	for _, s := range specs {
		if s.Module == "Ai-SG01-P" {
			spec = s
			break
		}
	}
	if spec.Module == "" {
		t.Fatal("Ai-SG01-P pingpong spec missing")
	}
	p := buildRadioPingPongProject(spec, true)
	var initBlock *Block
	for _, b := range p.Main().Blocks {
		if b.Type == "module.init" {
			initBlock = b
			break
		}
	}
	if initBlock == nil {
		t.Fatal("missing module.init in Ai-SG01-P pingpong project")
	}
	if initBlock.Params["cps"] != "PB0" || initBlock.Params["csd"] != "PB11" {
		t.Fatalf("pingpong project cps/csd = %q/%q, want PB0/PB11", initBlock.Params["cps"], initBlock.Params["csd"])
	}
	initBlock.Params["cps"] = "PB12"
	initBlock.Params["csd"] = "PB13"

	out := filepath.Join(t.TempDir(), "export_sg01p")
	if _, err := ExportProject(p, out); err != nil {
		t.Fatalf("export: %v", err)
	}
	src := ""
	for _, rel := range []string{"Core/Src/blocks.c", "Core/Src/main.c"} {
		raw, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		src += string(raw)
	}
	want := `_Init("SPI1", "PA4", "PB1", "PB14", "-", "PB12", "PB13");`
	if !strings.Contains(src, want) {
		t.Fatalf("exported code missing configurable GC1131 pins call %q", want)
	}
	if findCompiler("arm-none-eabi-gcc") != nil {
		res := CompileProject(p, "auto")
		if !res.OK || len(res.Firmware) == 0 {
			t.Fatalf("Ai-SG01-P firmware compile failed: %s\n%s", res.Message, res.Output)
		}
	}
}
