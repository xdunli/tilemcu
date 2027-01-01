//go:build !js

package app

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestAuditInlineESP8266BusinessArraysExternCAndComments(t *testing.T) {
	in := `extern "C" {
int c_counter = 1;
void c_helper(void) {}
}
uint8_t rx_buf[8] = {1, 2};
const char *labels[] = {"a", "b"};
struct Pair pair_value{1, 2};
WiFiClient plain_client; // trailing comment
struct OnlyFields {
    bool started = false;
    int len[4] = {0};
};
void body(void) {
    int local_arr[2] = {1, 2};
}
`
	got := inlineESP8266BusinessGlobals(in)
	for _, want := range []string{
		"inline int c_counter = 1;",
		"inline void c_helper(void) {}",
		"inline uint8_t rx_buf[8] = {1, 2};",
		"inline const char *labels[] = {\"a\", \"b\"};",
		"inline struct Pair pair_value{1, 2};",
		"inline WiFiClient plain_client; // trailing comment",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"inline bool started", "inline int len[4]", "inline int local_arr"} {
		if strings.Contains(got, bad) {
			t.Fatalf("wrongly inlined %q:\n%s", bad, got)
		}
	}
}

func TestAuditRewriteReturnStatementsOnlyInsideMain(t *testing.T) {
	espIDFSrc := `#include <stdio.h>
int helper(void)
{
    printf("return 0;");
    /* return 0; */
    if (1) return 0;
    return 0;
}
int main(void)
{
    if (1) {
        return 0;
    }
    return 0;
}
`
	got := patchESPIDFMain(espIDFSrc)
	if !strings.Contains(got, "void app_main(void)") {
		t.Fatalf("main signature not converted:\n%s", got)
	}
	if strings.Contains(got, "int main") {
		t.Fatalf("old main signature remains:\n%s", got)
	}
	// helper must keep its own returns and string literal unchanged.
	if !strings.Contains(got, "if (1) return 0;") || !strings.Contains(got, `printf("return 0;");`) || !strings.Contains(got, "/* return 0; */") {
		t.Fatalf("helper/string/comment was corrupted:\n%s", got)
	}
	mainPart := got[strings.Index(got, "void app_main(void)"):]
	if strings.Contains(mainPart, "return 0;") || strings.Count(mainPart, "return;") != 2 {
		t.Fatalf("app_main returns not fully rewritten:\n%s", mainPart)
	}

	arduinoSrc := `int helper(void)
{
    if (1) return;
    return 0;
}
int main(void)
{
    if (1) {
        return;
    }
    return;
}
`
	got, _ = patchMainFunctionBody(arduinoSrc,
		regexp.MustCompile(`(?m)^[ \t]*int[ \t]+main[ \t]*\([ \t]*(?:void)?[ \t]*\)`),
		nil, "return;", "return 0;")
	helperPart := got[:strings.Index(got, "int main(void)")]
	if !strings.Contains(helperPart, "if (1) return;") {
		t.Fatalf("helper bare return was modified:\n%s", got)
	}
	mainPart = got[strings.Index(got, "int main(void)"):]
	if strings.Contains(mainPart, "return;") || strings.Count(mainPart, "return 0;") != 2 {
		t.Fatalf("main bare returns not rewritten:\n%s", mainPart)
	}
}

func TestAuditESPIDFTargetAndSdkconfigMatrix(t *testing.T) {
	cases := map[string]string{
		"ESP32":     "esp32",
		"ESP32-S3":  "esp32s3",
		"ESP32-C3":  "esp32c3",
		"ESP32-C6":  "esp32c6",
		"ESP32-C61": "esp32c61",
		"ESP32-C5":  "esp32c5",
		"ESP32-P4":  "esp32p4",
		"ESP32-H2":  "esp32h2",
	}
	for chip, want := range cases {
		if got := espIDFTargetName(chip); got != want {
			t.Fatalf("espIDFTargetName(%q)=%q want %q", chip, got, want)
		}
	}
	if espIDFSpiramConfig("esp32c3") != "" || espIDFSpiramConfig("esp32c6") != "" || espIDFSpiramConfig("esp32h2") != "" {
		t.Fatal("targets without PSRAM must not enable CONFIG_SPIRAM")
	}
	if !strings.Contains(espIDFSpiramConfig("esp32s3"), "CONFIG_SPIRAM_MODE_OCT=y") {
		t.Fatal("ESP32-S3 PSRAM config missing OCT mode")
	}
	if espIDFSpiramConfig("esp32s3") == espIDFSpiramConfig("esp32s2") {
		t.Fatal("S2/S3 PSRAM modes should differ (quad vs oct)")
	}
	for kb, want := range map[int]string{2048: "2MB", 4096: "4MB", 8192: "8MB", 16384: "16MB"} {
		got := espIDFFlashSizeConfig(kb)
		if !strings.Contains(got, "CONFIG_ESPTOOLPY_FLASHSIZE_"+want+"=y") {
			t.Fatalf("flash %dKB config = %q, want %s", kb, got, want)
		}
	}
}

func TestAuditArchMakefileLinkerAndPlatformCfg(t *testing.T) {
	if got := riscvMakefile("demo", "rv32imac", "ilp32", "Core/Linker/my_custom.ld", nil, nil); !strings.Contains(got, "LDSCRIPT := Core/Linker/my_custom.ld") || strings.Contains(got, "generated_flash.ld") {
		t.Fatalf("riscv Makefile does not use custom linker:\n%s", got)
	}
	if got := armAMakefile("demo", "cortex-m4", "Core/Linker/my_custom.ld", nil, nil); !strings.Contains(got, "LDSCRIPT := Core/Linker/my_custom.ld") || strings.Contains(got, "generated_flash.ld") {
		t.Fatalf("arm-a Makefile does not use custom linker:\n%s", got)
	}
	if got := keilCPUTag("ARM Cortex-M0+"); got != "Cortex-M0+" {
		t.Fatalf("keilCPUTag(M0+)=%q", got)
	}
	if got := gccCPUFlag("ARM Cortex-M0+"); got != "cortex-m0plus" {
		t.Fatalf("gccCPUFlag(M0+)=%q", got)
	}
	if got := openOCDTargetCfg("STM32F407VET6"); got != "target/stm32f4x.cfg" {
		t.Fatalf("openOCDTargetCfg F4 = %q", got)
	}
	if got := openOCDTargetCfg("STM32F103C8T6"); got != "target/stm32f1x.cfg" {
		t.Fatalf("openOCDTargetCfg F1 = %q", got)
	}
}

func TestAuditMQTTConnackRejectsNonZeroReturnCodes(t *testing.T) {
	if !strings.Contains(esp8266ArduinoRuntimeSource, "ack[0] != 0x20 || ack[1] != 0x02 || ack[3] != 0") {
		t.Fatal("esp8266 MQTT CONNACK check must reject every non-zero return code")
	}
	if strings.Contains(esp8266ArduinoRuntimeSource, "(ack[3] & 0x01)") {
		t.Fatal("old CONNACK bitmask check is still present")
	}
}

func TestAuditMainBodyBracePreservedAndESP8266TemplatesWired(t *testing.T) {
	src := "int main(void)\n{\n    if (1) {\n        return;\n    }\n    return 0;\n}\n"
	got, ok := patchMainFunctionBody(src, regexp.MustCompile(`(?m)^[ \t]*int[ \t]+main[ \t]*\([ \t]*(?:void)?[ \t]*\)`), nil, "return;", "return 0;")
	if !ok || !strings.Contains(got, "int main(void)\n{\n") {
		t.Fatalf("main body opening brace lost after rewrite:\n%s", got)
	}
	for _, spec := range esp8266NativeDemoSpecs() {
		p := buildESP8266NativeProject(spec)
		main := p.Main()
		if len(main.Edges) == 0 {
			t.Fatalf("template %s has no flow edges wired", spec.ID)
		}
		gen := GenerateProjectForTarget(p)
		var mainCpp string
		for _, f := range gen.Files {
			if strings.HasSuffix(f.Path, "/main.cpp") {
				mainCpp = f.Content
				break
			}
		}
		if mainCpp == "" {
			t.Fatalf("template %s missing main.cpp", spec.ID)
		}
		if strings.Contains(mainCpp, "/* 空循环体 */") {
			t.Fatalf("template %s generated empty loop body:\n%s", spec.ID, mainCpp)
		}
		if strings.Contains(mainCpp, "int main(void)\n\n") || !strings.Contains(mainCpp, "int main(void)\n{") {
			t.Fatalf("template %s main brace malformed:\n%s", spec.ID, mainCpp)
		}
	}
}

func TestAuditC51UVProjUsesChipMemoryMap(t *testing.T) {
	chip := ChipByName("STC89C52RC")
	if chip == nil {
		t.Skip("STC89C52RC not in catalog")
	}
	xml := c51UVProj(&Project{Name: "c51demo", Chip: "STC89C52RC"}, "c51demo", nil, nil)
	if chip.FlashKB > 0 {
		want := fmt.Sprintf("IROM(0-0x%X)", chip.FlashKB*1024-1)
		if !strings.Contains(xml, want) {
			t.Fatalf("C51 uvproj missing chip flash range %q:\n%s", want, xml)
		}
	}
	if chip.RAMKB > 0 {
		want := fmt.Sprintf("XRAM(0-0x%X)", chip.RAMKB*1024-1)
		if !strings.Contains(xml, want) {
			t.Fatalf("C51 uvproj missing chip xram range %q:\n%s", want, xml)
		}
	}
}
