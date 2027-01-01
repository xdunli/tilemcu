package main

import (
	"strings"
	"testing"
)

func TestSX126xLLCC68TxClampConfigPatch(t *testing.T) {
	for _, name := range []string{
		"Ra-01S", "Ra-01S-P", "Ra-01SC", "Ra-01SC-P",
		"Ra-01SCH", "Ra-01SCH-P", "Ra-03SCH", "Ra-01SH", "Ra-01SH-P",
	} {
		mod := ModuleByName(name)
		if mod == nil {
			t.Fatalf("module %s not found", name)
		}
		h := ModuleDriverHeader(*mod)
		for _, want := range []string{
			"ReadReg(0x08D8)",
			"| 0x1E",
			"ReadRegister",
			"SpiXfer(0x1D)",
		} {
			if !strings.Contains(h, want) {
				t.Errorf("%s driver missing TxClampConfig anti-mismatch patch token %q", name, want)
			}
		}
	}
	// SX127x 寄存器布局不同，不应被注入 SX126x/LLCC68 的 0x08D8 补丁。
	for _, name := range []string{"Ra-01", "Ra-02", "Ra-01H"} {
		mod := ModuleByName(name)
		if mod == nil {
			t.Fatalf("module %s not found", name)
		}
		h := ModuleDriverHeader(*mod)
		if strings.Contains(h, "0x08D8") {
			t.Errorf("%s (SX127x) should not contain SX126x 0x08D8 patch", name)
		}
	}
}

func TestLoRaWANRa08Ra09Dialects(t *testing.T) {
	mod08 := ModuleByName("Ra-08")
	if mod08 == nil {
		t.Fatal("Ra-08 module not found")
	}
	h08 := ModuleDriverHeader(*mod08)
	for _, want := range []string{
		"AT+CJOINMODE=0",
		"AT+CJOINMODE=1",
		"AT+CDEVEUI=",
		"AT+CAPPEUI=",
		"AT+CAPPKEY=",
		"AT+CDEVADDR=",
		"AT+CNWKSKEY=",
		"AT+CAPPSKEY=",
		"AT+CADR=",
		"AT+CDATARATE=",
		"AT+CJOIN=1,1,8,8",
		"+CJOIN:OK",
		"+CJOIN:FAIL",
		"AT+DTRX=",
		"AT+CAPPPORT=",
		"AT+CCONFIRM=",
		"AT+DRX?",
		"+DRX:",
	} {
		if !strings.Contains(h08, want) {
			t.Errorf("Ra-08 driver missing linkwan_ica_at AT token %q", want)
		}
	}
	for _, bad := range []string{"AT+MODE=", "AT+JOIN=1:0:", "AT+SEND=%d:%d:%s"} {
		if strings.Contains(h08, bad) {
			t.Errorf("Ra-08 driver should not use generic LoRaWAN AT token %q", bad)
		}
	}

	mod09 := ModuleByName("Ra-09")
	if mod09 == nil {
		t.Fatal("Ra-09 module not found")
	}
	h09 := ModuleDriverHeader(*mod09)
	for _, want := range []string{
		"AT+DEUI=%s",
		"AT+APPEUI=%s",
		"AT+APPKEY=%s",
		"AT+DADDR=%s",
		"AT+NWKSKEY=%s",
		"AT+APPSKEY=%s",
		"FormatColon",
		"AT+BAND=%d",
		"AT+ADR=0",
		"AT+JOIN=%d",
		"+EVT:JOINED",
		"+EVT:JOIN FAILED",
		"AT+SEND=%d:%d:%s",
		"+EVT:",
		"len = (len << 4) | hi;",
		"LoRaWAN_AT_Slave",
	} {
		if !strings.Contains(h09, want) {
			t.Errorf("Ra-09 driver missing LoRaWAN_AT_Slave AT token %q", want)
		}
	}
	for _, bad := range []string{"AT+MODE=", "AT+CJOIN", "AT+DTRX"} {
		if strings.Contains(h09, bad) {
			t.Errorf("Ra-09 driver should not use Ra-08/generic AT token %q", bad)
		}
	}
}

func TestLoRaWANRa08Ra09ModelBlocksAndCategoryFilter(t *testing.T) {
	if BlockDefByType("lorawan.config") == nil {
		t.Fatal("lorawan.config block missing")
	}
	for _, typ := range []string{"lorawan.config", "lorawan.join", "lorawan.send", "lorawan.recv"} {
		def := BlockDefByType(typ)
		if def == nil {
			t.Fatalf("block %s missing", typ)
		}
		if def.ModuleOnly != "lora,lorawan" {
			t.Errorf("%s ModuleOnly=%q, want lora,lorawan", typ, def.ModuleOnly)
		}
		found := false
		for _, pd := range def.Params {
			if pd.Key == "module" {
				found = true
				if pd.ModuleCat != "lora,lorawan" {
					t.Errorf("%s module param cat=%q, want lora,lorawan", typ, pd.ModuleCat)
				}
				if pd.Default != "Ra-08" {
					t.Errorf("%s module param default=%q, want Ra-08", typ, pd.Default)
				}
			}
		}
		if !found {
			t.Errorf("%s missing module param", typ)
		}
	}

	catNames := ModuleNamesForCategory("lora,lorawan")
	visNames := ModuleNamesForCategory("lora,lorawan")
	for _, want := range []string{"Ra-01", "Ra-08", "Ra-08H", "Ra-09", "Ra-09H"} {
		if !testContainsString(catNames, want) {
			t.Errorf("ModuleNamesForCategory(lora,lorawan) missing %s", want)
		}
		if !testContainsString(visNames, want) {
			t.Errorf("ModuleNamesForCategory(lora,lorawan) missing %s", want)
		}
	}
	for _, want := range []string{
		"Ra-08 LoRaWAN 参数配置",
		"Ra-08 LoRaWAN 入网",
		"Ra-09 LoRaWAN 参数配置",
		"Ra-09 LoRaWAN 入网",
		"Ra-09H LoRaWAN 发送上行",
	} {
		found := false
		query := strings.Fields(want)[0]
		for _, d := range SearchModelBlocks(query) {
			if d.Name == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("model-specific block %q missing", want)
		}
	}
}

func testContainsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}