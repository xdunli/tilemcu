package main

import (
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func gbkTestBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDecodeSerialAutoGBK(t *testing.T) {
	want := "[状态] LoRa 模组初始化完成，进入主循环"
	raw := gbkTestBytes(t, want)
	if got := decodeSerialBytes(raw, "自动（UTF-8 / GBK）"); got != want {
		t.Fatalf("auto GBK = %q, want %q", got, want)
	}
	if got := decodeSerialBytes(raw, "GBK"); got != want {
		t.Fatalf("manual GBK = %q, want %q", got, want)
	}
}

func TestDecodeSerialAutoUTF8(t *testing.T) {
	want := "[状态] LoRa 模组初始化完成，进入主循环"
	raw := []byte(want)
	if got := decodeSerialBytes(raw, "自动（UTF-8 / GBK）"); got != want {
		t.Fatalf("auto UTF-8 = %q, want %q", got, want)
	}
	if got := decodeSerialBytes(raw, "UTF-8"); got != want {
		t.Fatalf("manual UTF-8 = %q, want %q", got, want)
	}
}

func TestDecodeSerialShortGBKBracket(t *testing.T) {
	// GBK bytes for "[状态]" are also accidentally valid UTF-8 as Hebrew +
	// combining marks; auto decoding must still pick GBK and not trigger RTL.
	raw := gbkTestBytes(t, "[状态]")
	if got := decodeSerialBytes(raw, "自动（UTF-8 / GBK）"); got != "[状态]" {
		t.Fatalf("short GBK = %q, want [状态]", got)
	}
}

func TestAppendSerialRawSplitGBKByteByByte(t *testing.T) {
	a := &App{serialEncoding: "自动（UTF-8 / GBK）"}
	want := "[状态] LoRa 模组初始化完成，进入主循环"
	raw := gbkTestBytes(t, want)
	for i := 0; i < len(raw); i++ {
		a.appendSerialRaw(raw[i : i+1])
	}
	if a.serialData != want {
		t.Fatalf("byte-by-byte GBK = %q, want %q", a.serialData, want)
	}
	if a.serialRX != len(raw) {
		t.Fatalf("serialRX = %d, want raw byte count %d", a.serialRX, len(raw))
	}
}

func TestAppendSerialRawSplitUTF8ByteByByte(t *testing.T) {
	a := &App{serialEncoding: "自动（UTF-8 / GBK）"}
	want := "[状态] LoRa 模组初始化完成，进入主循环"
	raw := []byte(want)
	for i := 0; i < len(raw); i++ {
		a.appendSerialRaw(raw[i : i+1])
	}
	if a.serialData != want {
		t.Fatalf("byte-by-byte UTF-8 = %q, want %q", a.serialData, want)
	}
	if a.serialRX != len(raw) {
		t.Fatalf("serialRX = %d, want raw byte count %d", a.serialRX, len(raw))
	}
}

func TestDecodeSerialASCII(t *testing.T) {
	if got := decodeSerialBytes([]byte("AT+RST\r\n"), "自动（UTF-8 / GBK）"); got != "AT+RST\r\n" {
		t.Fatalf("ASCII = %q", got)
	}
}

func TestSerialEncodingOptions(t *testing.T) {
	opts := SerialEncodingOptions()
	if len(opts) == 0 || opts[0] != "自动（UTF-8 / GBK）" {
		t.Fatalf("unexpected encoding options: %v", opts)
	}
	for _, opt := range opts {
		switch opt {
		case "自动（UTF-8 / GBK）", "GBK", "UTF-8":
		default:
			t.Fatalf("unexpected option %q", opt)
		}
	}
}
