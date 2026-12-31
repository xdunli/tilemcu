package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testELFSection struct {
	name  string
	typ   uint32
	flags uint32
	size  uint32
}

func buildTestELF(t *testing.T, sections []testELFSection) []byte {
	t.Helper()
	// String table starts with NUL.
	shstr := []byte{0}
	nameOff := map[string]uint32{}
	for _, s := range sections {
		if _, ok := nameOff[s.name]; !ok {
			nameOff[s.name] = uint32(len(shstr))
			shstr = append(shstr, s.name...)
			shstr = append(shstr, 0)
		}
	}
	if _, ok := nameOff[".shstrtab"]; !ok {
		nameOff[".shstrtab"] = uint32(len(shstr))
		shstr = append(shstr, ".shstrtab"...)
		shstr = append(shstr, 0)
	}
	all := append([]testELFSection{}, sections...)
	all = append(all, testELFSection{name: ".shstrtab", typ: 3, flags: 0, size: uint32(len(shstr))})

	const ehSize = 52
	const shEntSize = 40
	body := bytes.NewBuffer(nil)
	// Reserve ELF header.
	body.Write(make([]byte, ehSize))
	offsets := make([]uint32, len(all))
	for i, s := range all {
		offsets[i] = uint32(body.Len())
		if s.typ == 3 { // SHT_STRTAB
			body.Write(shstr)
		} else if s.typ != 8 { // SHT_NOBITS has no file payload
			body.Write(make([]byte, s.size))
		}
	}
	shoff := uint32(body.Len())
	body.Write(make([]byte, shEntSize)) // SHT_NULL section header
	for i, s := range all {
		sh := make([]byte, shEntSize)
		binary.LittleEndian.PutUint32(sh[0:], nameOff[s.name])
		binary.LittleEndian.PutUint32(sh[4:], s.typ)
		binary.LittleEndian.PutUint32(sh[8:], s.flags)
		if s.typ != 8 {
			binary.LittleEndian.PutUint32(sh[16:], offsets[i])
		}
		binary.LittleEndian.PutUint32(sh[20:], s.size)
		binary.LittleEndian.PutUint32(sh[28:], 1) // alignment
		body.Write(sh)
	}
	data := body.Bytes()
	hdr := data[:ehSize]
	copy(hdr[0:4], []byte{0x7f, 'E', 'L', 'F'})
	hdr[4] = 1                                  // ELFCLASS32
	hdr[5] = 1                                  // little endian
	hdr[6] = 1                                  // version
	binary.LittleEndian.PutUint16(hdr[16:], 2)  // ET_EXEC
	binary.LittleEndian.PutUint16(hdr[18:], 40) // EM_ARM
	binary.LittleEndian.PutUint32(hdr[20:], 1)
	binary.LittleEndian.PutUint32(hdr[24:], 0x08000000)
	binary.LittleEndian.PutUint32(hdr[32:], shoff)
	binary.LittleEndian.PutUint16(hdr[40:], ehSize)
	binary.LittleEndian.PutUint16(hdr[42:], 0)
	binary.LittleEndian.PutUint16(hdr[44:], 0)
	binary.LittleEndian.PutUint16(hdr[46:], shEntSize)
	binary.LittleEndian.PutUint16(hdr[48:], uint16(len(all)+1))
	binary.LittleEndian.PutUint16(hdr[50:], uint16(len(all))) // shstrtab is last
	return data
}

func writeTestFirmwareELF(t *testing.T, dir string) string {
	t.Helper()
	data := buildTestELF(t, []testELFSection{
		{name: ".text", typ: 1, flags: 0x6, size: 1000},
		{name: ".rodata", typ: 1, flags: 0x2, size: 500},
		{name: ".data", typ: 1, flags: 0x3, size: 200},
		{name: ".bss", typ: 8, flags: 0x3, size: 800},
		{name: ".noinit", typ: 8, flags: 0x3, size: 128},
		{name: ".comment", typ: 1, flags: 0x0, size: 100},
	})
	path := filepath.Join(dir, "demo.elf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAnalyzeFirmwareSizeELF(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFirmwareELF(t, dir)
	rep, err := AnalyzeFirmwareSizeFile(path, "STM32F103C8T6")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format != "elf" || rep.FlashUsed != 1700 || rep.RAMUsed != 1128 {
		t.Fatalf("unexpected usage: format=%q flash=%d ram=%d", rep.Format, rep.FlashUsed, rep.RAMUsed)
	}
	if rep.FlashTotal != 64*1024 || rep.RAMTotal != 20*1024 {
		t.Fatalf("unexpected capacity: flash=%d ram=%d", rep.FlashTotal, rep.RAMTotal)
	}
	if len(rep.Sections) != 5 {
		t.Fatalf("expected 5 alloc sections, got %d: %+v", len(rep.Sections), rep.Sections)
	}
	if rep.Sections[0].Name != ".text" || rep.Sections[0].Bytes != 1000 {
		t.Fatalf("sections should sort by size desc: %+v", rep.Sections[0])
	}
	for _, s := range rep.Sections {
		if s.Name == ".comment" {
			t.Fatalf("non-alloc section should be ignored: %+v", s)
		}
	}
	if len(rep.Warnings) != 0 {
		t.Fatalf("small firmware should not warn: %v", rep.Warnings)
	}
	summary := rep.SummaryLine()
	if !strings.Contains(summary, "Flash 1.7 KB / 64.0 KB") || !strings.Contains(summary, "RAM 1.1 KB / 20.0 KB") {
		t.Fatalf("unexpected summary: %s", summary)
	}
	text := FormatFirmwareSizeReport(rep)
	for _, want := range []string{"固件体积：STM32F103C8T6", "Flash：1.7 KB / 64.0 KB", "RAM：1.1 KB / 20.0 KB", "主要段：", ".text"} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q:\n%s", want, text)
		}
	}
	var decoded FirmwareSizeReport
	if err := json.Unmarshal([]byte(FormatFirmwareSizeJSON(rep)), &decoded); err != nil || decoded.FlashUsed != 1700 {
		t.Fatalf("bad JSON report: err=%v rep=%+v", err, decoded)
	}
}

func TestFirmwareSizeWarningsAndCapacityOverflow(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFirmwareELF(t, dir)
	rep, err := firmwareSizeReportFromELF(path, "TINY", 1024, 512)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Warnings) < 2 {
		t.Fatalf("expected Flash and RAM overflow warnings, got %v", rep.Warnings)
	}
	joined := strings.Join(rep.Warnings, " | ")
	if !strings.Contains(joined, "Flash 超出芯片容量") || !strings.Contains(joined, "RAM 超出芯片容量") {
		t.Fatalf("unexpected warnings: %s", joined)
	}
	text := FormatFirmwareSizeReport(rep)
	if !strings.Contains(text, "提示：") || !strings.Contains(text, "超出") {
		t.Fatalf("report should include warnings:\n%s", text)
	}
}

func TestAnalyzeFirmwareSizeBinFallback(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "demo.bin")
	if err := os.WriteFile(bin, bytes.Repeat([]byte{0xA5}, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := AnalyzeFirmwareSizeFile(bin, "STM32F103C8T6")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format != "bin" || rep.FlashUsed != 2048 || rep.HasRAM() {
		t.Fatalf("unexpected bin report: %+v", rep)
	}
	if !strings.Contains(rep.SummaryLine(), "按 BIN 估算") {
		t.Fatalf("summary should mention BIN estimate: %s", rep.SummaryLine())
	}
	if !strings.Contains(FormatFirmwareSizeReport(rep), "RAM：未统计") {
		t.Fatalf("bin report should say RAM unavailable: %s", FormatFirmwareSizeReport(rep))
	}
}

func TestAnalyzeCompileResultSizeAndFindLatestELF(t *testing.T) {
	dir := t.TempDir()
	oldELF := filepath.Join(dir, "old.elf")
	sub := filepath.Join(dir, "build")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	newELF := writeTestFirmwareELF(t, dir)
	if err := os.WriteFile(oldELF, []byte("not an elf"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldELF, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	// Newest ELF exists; a decoy non-ELF must be ignored.
	if err := os.WriteFile(filepath.Join(sub, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := FindLatestFirmwareELF(dir); got != newELF {
		t.Fatalf("FindLatestFirmwareELF=%q want %q", got, newELF)
	}
	res := &CompileResult{
		OK:         true,
		TargetChip: "STM32F103C8T6",
		Firmware: []FirmwareArtifact{
			{Name: "demo.elf", Path: newELF, Kind: "elf"},
			{Name: "demo.bin", Path: filepath.Join(dir, "demo.bin"), Kind: "bin"},
		},
	}
	rep := AnalyzeCompileResultSize(res)
	if rep == nil || rep.FlashUsed != 1700 || rep.RAMUsed != 1128 {
		t.Fatalf("unexpected compile result size: %+v", rep)
	}
	if AnalyzeCompileResultSize(&CompileResult{OK: true}) != nil {
		t.Fatalf("empty compile result should not produce size")
	}
}

func TestCLISizeCommand(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFirmwareELF(t, dir)
	var out, errOut bytes.Buffer
	if code := runCLIWithIO([]string{"size", "--elf", path, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("size --elf --json exit=%d stderr=%s", code, errOut.String())
	}
	var decoded FirmwareSizeReport
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if decoded.FlashUsed != 1700 || decoded.RAMUsed != 1128 {
		t.Fatalf("unexpected CLI size output: %+v", decoded)
	}
	out.Reset()
	errOut.Reset()
	if code := runCLIWithIO([]string{"size", "--elf", path}, &out, &errOut); code != 0 {
		t.Fatalf("size text exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Flash：1.7 KB") || !strings.Contains(out.String(), "主要段：") {
		t.Fatalf("unexpected CLI text output:\n%s", out.String())
	}
	if code := runCLIWithIO([]string{"size"}, &out, &errOut); code == 0 {
		t.Fatalf("size without project/--elf should fail")
	}
}
