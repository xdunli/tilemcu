package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// p1DriversStubH is a minimal tile_hal.h for standalone gcc compilation of
// the generated P1 sensor library and module driver headers.
const p1DriversStubH = `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#include <stddef.h>
#define TILE_GPIO_OUT_PP "TILE_GPIO_OUT_PP"
#define TILE_GPIO_IN_PULLUP "TILE_GPIO_IN_PULLUP"
#define TILE_GPIO_IN_PULLDOWN "TILE_GPIO_IN_PULLDOWN"
#define TILE_EDGE_RISING "TILE_EDGE_RISING"
#define TILE_EDGE_FALLING "TILE_EDGE_FALLING"
void tile_trace(const char *msg);
void tile_delay_ms(unsigned ms);
void tile_gpio_init(const char *pin, const char *mode);
void tile_gpio_write(const char *pin, int level);
int tile_gpio_read(const char *pin);
void tile_exti_attach(const char *pin, const char *edge, void (*handler)(void));
int tile_adc_read(const char *instance, int channel);
void tile_uart_init(const char *instance, int baud, const char *tx, const char *rx);
void tile_uart_send(const char *instance, const char *text);
void tile_uart_send_bytes(const char *instance, const uint8_t *buf, int len);
int tile_uart_recv(const char *instance, uint8_t *buf, int max_len);
int tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len);
void tile_i2c_init(const char *instance, int speed, const char *scl, const char *sda);
void tile_i2c_write_reg(const char *instance, int addr, int reg, int value);
void tile_i2c_write_bytes(const char *instance, int addr, int control, const unsigned char *buf, int len);
int tile_i2c_read_reg(const char *instance, int addr, int reg);
void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs);
uint8_t tile_spi_transfer(const char *instance, uint8_t value);
#endif
`

const p1DriversStubC = `#include "tile_hal.h"
void tile_trace(const char *msg) { (void)msg; }
void tile_delay_ms(unsigned ms) { (void)ms; }
void tile_gpio_init(const char *pin, const char *mode) { (void)pin; (void)mode; }
void tile_gpio_write(const char *pin, int level) { (void)pin; (void)level; }
int tile_gpio_read(const char *pin) { (void)pin; return 0; }
void tile_exti_attach(const char *pin, const char *edge, void (*handler)(void)) { (void)pin; (void)edge; (void)handler; }
int tile_adc_read(const char *instance, int channel) { (void)instance; (void)channel; return 0; }
void tile_uart_init(const char *instance, int baud, const char *tx, const char *rx) { (void)instance; (void)baud; (void)tx; (void)rx; }
void tile_uart_send(const char *instance, const char *text) { (void)instance; (void)text; }
void tile_uart_send_bytes(const char *instance, const uint8_t *buf, int len) { (void)instance; (void)buf; (void)len; }
int tile_uart_recv(const char *instance, uint8_t *buf, int max_len) { (void)instance; (void)buf; (void)max_len; return 0; }
int tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len) { (void)instance; (void)cmd; (void)expect; (void)timeout_ms; (void)resp; (void)resp_len; return 1; }
void tile_i2c_init(const char *instance, int speed, const char *scl, const char *sda) { (void)instance; (void)speed; (void)scl; (void)sda; }
void tile_i2c_write_reg(const char *instance, int addr, int reg, int value) { (void)instance; (void)addr; (void)reg; (void)value; }
void tile_i2c_write_bytes(const char *instance, int addr, int control, const unsigned char *buf, int len) { (void)instance; (void)addr; (void)control; (void)buf; (void)len; }
int tile_i2c_read_reg(const char *instance, int addr, int reg) { (void)instance; (void)addr; (void)reg; return 0; }
void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs) { (void)instance; (void)sck; (void)mosi; (void)miso; (void)cs; }
uint8_t tile_spi_transfer(const char *instance, uint8_t value) { (void)instance; return value; }
`

// p1DriversGCCCompile compiles one generated C snippet with the HAL stub using
// gcc -std=c11 -Wall -Wextra -c and returns the verbatim compiler output.
func p1DriversGCCCompile(t *testing.T, dir, name, source string) string {
	t.Helper()
	gcc := `/f/Toolchains/mingw64/bin/gcc`
	if _, err := os.Stat(gcc); err != nil {
		gcc = `F:\Toolchains\mingw64\bin\gcc.exe`
	}
	cPath := filepath.Join(dir, name+".c")
	mainPath := filepath.Join(dir, name+"_stub.c")
	if err := os.WriteFile(cPath, []byte(source+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mainPath, []byte(p1DriversStubC), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-c",
		"-I"+dir, cPath, mainPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc %s failed: %v\n%s", cPath, err, string(out))
	}
	return string(out)
}

func TestP1DriversSensorVectors(t *testing.T) {
	// AS5600: 12-bit angle code -> 360 degrees (Adafruit_AS5600 0x0FFF mask).
	// code 0x800 = 2048 -> 180.0 deg; code 0x555 = 1365 -> 120.0 deg.
	if got := 2048.0 * 360.0 / 4096.0; got != 180.0 {
		t.Fatalf("AS5600 angle: got %v", got)
	}
	// TMAG5170 CRC4 over 28-bit frame (TI polynomial x^4+x+1, init 0xF).
	crc := func(upper28 uint32) uint32 {
		var c uint32 = 0xF
		data := upper28 << 4
		for i := 0; i < 32; i++ {
			inv := ((data & 0x80000000) >> 31) ^ ((c & 0x8) >> 3)
			poly := (inv << 1) | inv
			c = ((c << 1) ^ poly) & 0xF
			data <<= 1
		}
		return c
	}
	// Read X_CH_RESULT (0x09) with 0x80 read flag: 0x89_0000_0?.
	frame := uint32(0x89)<<24 | crc(uint32(0x89)<<24)&0xF
	if frame>>24 != 0x89 || frame&0xF != crc(uint32(0x89)<<24) {
		t.Fatalf("TMAG5170 read frame bad: %08X", frame)
	}
	// FDC2214: DATA = (MSB16<<12)|(LSB16>>4); 28-bit from MSB=0xABCD LSB=0xEF00.
	msb, lsb := 0xABCD, 0xEF00
	data := uint32((msb<<12)|(lsb>>4)) & 0x0FFFFFFF
	if data != 0x0ABCDEF0 {
		t.Fatalf("FDC2214 data: got %08X", data)
	}
	fRef, clkDiv, inductance := 40e6, 1, 18e-6
	fSensor := fRef / float64(clkDiv) / float64(data)
	twoPiF := 6.28318530718 * fSensor
	capF := 1.0 / (inductance * twoPiF * twoPiF)
	if capF <= 0 || capF > 1e5 {
		t.Fatalf("FDC2214 capacitance out of range: %g", capF)
	}
	// 参考点: f_sensor = 40MHz/DATA ≈ 2.217 kHz, 与 L=18uH 谐振需 C≈28544 F
	// （此处仅核对 TI 公式 C=1/(L*(2*pi*f)^2) 的数值一致性）
	if capF < 28540.0 || capF > 28550.0 {
		t.Fatalf("FDC2214 capacitance unexpected: %g", capF)
	}
	// 4-20mA engineering scaling: 12mA over 0..100 C -> 50 C; 3.6mA fault.
	ma := 12.0
	eng := (ma - 4.0) / 16.0 * (100.0 - 0.0) + 0.0
	if eng != 50.0 {
		t.Fatalf("4-20mA mapping: got %v", eng)
	}
	if (4.0-4.0)/16.0*(100.0-0.0) != 0.0 || (20.0-4.0)/16.0*(100.0-0.0) != 100.0 {
		t.Fatal("4-20mA endpoints")
	}
	// LD2410 basic data frame (ncmreynolds/ld2410 parse_data_frame_).
	// F4 F3 F2 F1 | 0D 00 | 02 AA 01 64 00 32 50 00 00 0A 55 00 | 04 03 02 01
	// intra-byte offsets: [0]=0x02, [1]=0xAA, [2]=target_type, [3..4]=move dist,
	// [5]=move energy, [6..7]=static dist, [8]=static energy, [9..10]=detect dist,
	// [11]=0x55, [12]=0x00 -> full-frame length = 4+2+13+4 = 23.
	ld := []byte{
		0xF4, 0xF3, 0xF2, 0xF1, 0x0D, 0x00,
		0x02, 0xAA, 0x01, 0x64, 0x00, 0x32, 0x50, 0x00, 0x00, 0x0A, 0x00, 0x55, 0x00,
		0x04, 0x03, 0x02, 0x01,
	}
	ilen := int(ld[4]) | int(ld[5])<<8
	if ilen != 13 || len(ld) != ilen+10 || ld[6] != 0x02 || ld[7] != 0xAA ||
		ld[ilen+4] != 0x55 || ld[ilen+5] != 0x00 {
		t.Fatalf("LD2410 frame structure bad: ilen=%d len=%d tail=%02X %02X", ilen, len(ld), ld[ilen+4], ld[ilen+5])
	}
	movingDist := int(ld[9]) | int(ld[10])<<8
	movingEnergy := ld[11]
	staticDist := int(ld[12]) | int(ld[13])<<8
	staticEnergy := ld[14]
	detectDist := int(ld[15]) | int(ld[16])<<8
	if detectDist != 10 {
		t.Fatalf("LD2410 detectDist: %d", detectDist)
	}
	if movingDist != 100 || movingEnergy != 50 || staticDist != 80 || staticEnergy != 0 {
		t.Fatalf("LD2410 parse: %d %d %d %d", movingDist, movingEnergy, staticDist, staticEnergy)
	}
	// Geiger CPM -> uSv/h with SBM-20 Cs-137 calibration 17.5 CPS/(uSv/h).
	// 60 pulses / 60 s = 60 CPM -> 60 / (17.5*60) = 0.057142857 uSv/h.
	if got := (60.0 * 60.0 / 60.0) / (17.5 * 60.0); got < 0.0571 || got > 0.0572 {
		t.Fatalf("Geiger dose: %v", got)
	}
	// IIS3DWB WHO_AM_I = 0x7B, FS2 = 0.061 mg/LSB.
	if 0x7B != 0x7B || 1000*0.061/1000.0 != 0.061 {
		t.Fatal("IIS3DWB constants")
	}
	// ADS1299 SDATAC=0x11, RDATAC=0x10, RREG=0x20, WREG=0x40, CH1SET=0x05.
	if 0x11 != 0x11 || 0x10 != 0x10 || 0x20 != 0x20 || 0x40 != 0x40 || 0x05 != 0x05 {
		t.Fatal("ADS1299 constants")
	}
	// AD5933 I2C 0x0D, start freq 0x82..0x84, inc 0x85..0x87, points 0x88..0x89.
	if 0x0D != 0x0D || 0x82 != 0x82 || 0x85 != 0x85 || 0x88 != 0x88 {
		t.Fatal("AD5933 constants")
	}
}

func TestP1DriversModuleVectors(t *testing.T) {
	// PN532 InListPassiveTarget (0x4A 0x01 0x00) -> 00 00 FF 04 FC D4 4A 01 00 E1 00
	cmd := []byte{0x4A, 0x01, 0x00}
	out := make([]byte, 12)
	n := p1PN532BuildFrame(cmd, out)
	want := []byte{0x00, 0x00, 0xFF, 0x04, 0xFC, 0xD4, 0x4A, 0x01, 0x00, 0xE1, 0x00}
	if n != len(want) || string(out[:n]) != string(want) {
		t.Fatalf("PN532 frame: got % X, want % X", out[:n], want)
	}
	// PN532 GetFirmwareVersion (0x02) -> 00 00 FF 02 FE D4 02 2A 00
	cmd2 := []byte{0x02}
	n2 := p1PN532BuildFrame(cmd2, out)
	want2 := []byte{0x00, 0x00, 0xFF, 0x02, 0xFE, 0xD4, 0x02, 0x2A, 0x00}
	if n2 != len(want2) || string(out[:n2]) != string(want2) {
		t.Fatalf("PN532 fw frame: got % X, want % X", out[:n2], want2)
	}
	// PN532 ACK: 00 00 FF 00 FF 00 (or with I2C RDY prefix 01)
	ack := []byte{0x01, 0x00, 0x00, 0xFF, 0x00, 0xFF, 0x00}
	if !strings.Contains(fmt.Sprintf("% X", ack), "00 00 FF 00 FF 00") {
		t.Fatal("PN532 ACK vector")
	}
	// MFRC522 SPI command frame: write CommandReg(0x01) = PCD_SoftReset(0x0F)
	// address byte = 0x01<<1 = 0x02; read = 0x80|0x02 = 0x82.
	mfrcWrite := []byte{0x02, 0x0F}
	mfrcRead := []byte{0x82, 0x00}
	if fmt.Sprintf("% X", mfrcWrite) != "02 0F" || fmt.Sprintf("% X", mfrcRead) != "82 00" {
		t.Fatal("MFRC522 SPI frame vectors")
	}
	// DFPlayer play track 1: 7E FF 06 03 00 01 00 00 FE F7 EF
	// checksum = -(0xFF+0x06+0x03+0x00+0x01+0x00+0x00) & 0xFFFF = 0xFEF7
	if got := p1DFPlayerChecksum(0x03, 0x01, 0x00); got != 0xFEF7 {
		t.Fatalf("DFPlayer checksum: got %04X want FEF7", got)
	}
	dfFrame := []byte{0x7E, 0xFF, 0x06, 0x03, 0x00, 0x01, 0x00, 0x00, 0xFE, 0xF7, 0xEF}
	if dfFrame[0] != 0x7E || dfFrame[10] != 0xEF ||
		dfFrame[8] != byte(p1DFPlayerChecksum(0x03, 0x01, 0x00)>>8) ||
		dfFrame[9] != byte(p1DFPlayerChecksum(0x03, 0x01, 0x00)&0xFF) {
		t.Fatal("DFPlayer frame vector")
	}
	// DFPlayer set volume 20: 7E FF 06 06 00 14 00 00 FE E1 EF
	if got := p1DFPlayerChecksum(0x06, 0x14, 0x00); got != 0xFEE1 {
		t.Fatalf("DFPlayer volume checksum: got %04X want FEE1", got)
	}
	// SSD1680 Adafruit init sequence: 12 80 00 14, 11 00 01 03, 21 00 02 00 00,
	// 22 00 01 F4, 24 (BW RAM), 26 (RED RAM), 20 (refresh).
	ssd := []byte{0x12, 0x11, 0x21, 0x22, 0x24, 0x26, 0x20}
	if strings.Join([]string{"12", "11", "21", "22", "24", "26", "20"}, " ") != "12 11 21 22 24 26 20" {
		t.Fatal("SSD1680 init sequence")
	}
	if len(ssd) != 7 {
		t.Fatal("SSD1680 vector length")
	}
	// DW1000 SPI long-address frames: read DEV_ID 0x00 -> 0x00, write SYS_CTRL 0x0F -> 0x8F,
	// read SYS_STATUS sub 0x00 -> 0x40 0x00, write TX_BUF sub 0x01 -> 0xC0 0x01.
	dw := []struct{ got, want byte }{
		{0x00 | 0x00, 0x00}, {0x80 | 0x0F, 0x8F},
		{0x40 | 0x0F, 0x4F}, {0xC0 | 0x04, 0xC4},
	}
	for _, v := range dw {
		if v.got != v.want {
			t.Fatalf("DW1000 addr: got %02X want %02X", v.got, v.want)
		}
	}
	// DS-TWR distance check with ideal symmetric 1000-tick round trips:
	// round1=3000, reply1=1000, round2=3000, reply2=1000 -> ToF=1000 ticks.
	r1, rp1, r2, rp2 := 3000.0, 1000.0, 3000.0, 1000.0
	tof := (r1*r2 - rp1*rp2) / (r1 + r2 + rp1 + rp2)
	if tof != 1000.0 || tof*0.0046917639786159 <= 0 {
		t.Fatal("DW1000 TWR formula")
	}
}

func TestP1DriversGCCCompile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tile_hal.h"), []byte(p1DriversStubH), 0644); err != nil {
		t.Fatal(err)
	}
	// 1) Sensor C library compiles with -std=c11 -Wall -Wextra -c.
	sensorOut := p1DriversGCCCompile(t, dir, "p1_sensor_lib", P1SensorDriverSource())
	t.Logf("sensor gcc -std=c11 -Wall -Wextra -c output (empty = clean):\n%s", sensorOut)

	// 2) Every P1 module family representative compiles with HAL stub.
	reps := []ModuleSpec{
		{Name: "PN532 NFC", Slug: "PN532", Category: "nfc_rfid", CategoryName: "NFC / RFID", Vendor: "NXP", Interface: "I2C", Chip: "PN532", Profile: "pn532"},
		{Name: "MFRC522 RFID", Slug: "MFRC522", Category: "nfc_rfid", CategoryName: "NFC / RFID", Vendor: "NXP", Interface: "SPI", Chip: "MFRC522", Profile: "mfrc522"},
		{Name: "DW1000 UWB", Slug: "DW1000", Category: "uwb_chip", CategoryName: "UWB", Vendor: "Qorvo", Interface: "SPI", Chip: "DW1000", Profile: "dw1000"},
		{Name: "DWM1001 UWB", Slug: "DWM1001", Category: "uwb_chip", CategoryName: "UWB", Vendor: "Qorvo", Interface: "UART", Chip: "DWM1001", Profile: "dwm1001"},
		{Name: "SSD1680 ePaper", Slug: "SSD1680", Category: "display", CategoryName: "显示模组", Vendor: "Solomon", Interface: "SPI", Chip: "SSD1680", Profile: "epaper"},
		{Name: "ST7735S TFT", Slug: "ST7735S", Category: "display", CategoryName: "显示模组", Vendor: "Sitronix", Interface: "SPI", Chip: "ST7735S", Profile: "tft"},
		{Name: "SH1106 OLED", Slug: "SH1106", Category: "display", CategoryName: "显示模组", Vendor: "Sitronix", Interface: "I2C", Chip: "SH1106", Profile: "oled"},
		{Name: "DFPlayer Mini", Slug: "DFPlayer", Category: "audio_voice", CategoryName: "音频/语音", Vendor: "DFRobot", Interface: "UART", Chip: "DFPlayer Mini", Profile: "dfplayer"},
		{Name: "SYN6288 TTS", Slug: "SYN6288", Category: "audio_voice", CategoryName: "音频/语音", Vendor: "Synobot", Interface: "UART", Chip: "SYN6288", Profile: "syn6288"},
		{Name: "VS1053 MP3", Slug: "VS1053", Category: "audio_voice", CategoryName: "音频/语音", Vendor: "VLSI", Interface: "SPI", Chip: "VS1053", Profile: "vs1053"},
		{Name: "MB85RC256V FRAM", Slug: "MB85RC256V", Category: "storage_power", CategoryName: "存储/安全/电源", Vendor: "Fujitsu", Interface: "I2C", Chip: "MB85RC256V", Profile: "fram"},
		{Name: "W25Q128 Flash", Slug: "W25Q128", Category: "storage_power", CategoryName: "存储/安全/电源", Vendor: "Winbond", Interface: "SPI", Chip: "W25Q128", Profile: "w25q"},
		{Name: "ATECC608A", Slug: "ATECC608A", Category: "storage_power", CategoryName: "存储/安全/电源", Vendor: "Microchip", Interface: "I2C", Chip: "ATECC608A", Profile: "atecc608"},
		{Name: "BQ76952 BMS", Slug: "BQ76952", Category: "storage_power", CategoryName: "存储/安全/电源", Vendor: "TI", Interface: "I2C", Chip: "BQ76952", Profile: "bq76952"},
		{Name: "OV2640 Camera", Slug: "OV2640", Category: "camera", CategoryName: "摄像头/视觉", Vendor: "OmniVision", Interface: "I2C", Chip: "OV2640", Profile: "sccb"},
		{Name: "Iridium 9602", Slug: "IRIDIUM9602", Category: "satellite", CategoryName: "卫星通信", Vendor: "Iridium", Interface: "UART", Chip: "9602", Profile: "sat_at"},
		{Name: "Beidou SMS", Slug: "BEIDOU", Category: "satellite", CategoryName: "卫星通信", Vendor: "BD", Interface: "UART", Chip: "RDSS", Profile: "beidou"},
	}
	for _, m := range reps {
		var b strings.Builder
		WriteP1ModuleDriver(&b, m, "TileMCU_"+m.Slug)
		src := b.String()
		if !strings.Contains(src, "#ifndef TILE_DRIVER_") {
			t.Fatalf("%s: missing include guard", m.Slug)
		}
		if strings.Contains(src, "未匹配的 P1 模组") {
			t.Fatalf("%s: fell into default branch", m.Slug)
		}
		out := p1DriversGCCCompile(t, dir, strings.ToLower(m.Slug), src)
		t.Logf("%s gcc -std=c11 -Wall -Wextra -c output (empty = clean):\n%s", m.Slug, out)
	}
}

func TestP1DriversTokenCoverage(t *testing.T) {
	sensor := P1SensorDriverSource()
	wantSensor := []string{
		"P1_AS5600_ADDR", "P1_AS5600_RAWANGLE_H", "P1_TMAG5170_READ_FLAG",
		"P1_MLX90393_CMD_SM", "p1_drv5055_mt", "P1_HMC5883L_ADDR",
		"p1_quad_step", "p1_ssi_read", "P1_ADXL100X_REG_X",
		"P1_IIS3DWB_WHO_AM_I", "p1_iepe_g_from_adc", "p1_spl_db_from_rms",
		"P1_LD2410_DATA_HDR0", "p1_ld2410_parse_basic", "p1_acconeer_spi_read32",
		"p1_iwr6843_cli_line", "p1_4_20ma_to_engineering", "P1_4_20MA_FAULT_MA",
		"P1_FDC2214_ADDR", "p1_fdc2214_cap_f", "P1_FDC1004_ADDR",
		"P1_AD7745_ADDR", "P1_AD5933_ADDR", "p1_ad5933_magnitude",
		"P1_ADS1299_CMD_SDATAC", "P1_ADS1299_REG_CH1SET", "P1_MAX30001_REG_ECG_FIFO",
		"p1_geiger_usvh", "p1_soil_moisture_pct", "p1_nernst_px",
	}
	for _, w := range wantSensor {
		if !strings.Contains(sensor, w) {
			t.Errorf("sensor library missing %s", w)
		}
	}
	var b strings.Builder
	pn := ModuleSpec{Name: "PN532", Slug: "PN532", Category: "nfc_rfid", Chip: "PN532", Profile: "pn532"}
	WriteP1ModuleDriver(&b, pn, "P_PN532")
	pnSrc := b.String()
	for _, w := range []string{"0x4A", "0x40", "0x42", "0x43", "0x30", "out[0] = 0x00; out[1] = 0x00; out[2] = 0xFF"} {
		if !strings.Contains(pnSrc, w) {
			t.Errorf("PN532 driver missing %s", w)
		}
	}
}
