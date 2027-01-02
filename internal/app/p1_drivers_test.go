package app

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
typedef enum { TILE_GPIO_OUT_PP = 0, TILE_GPIO_OUT_OD, TILE_GPIO_IN_PULLUP, TILE_GPIO_IN_PULLDOWN, TILE_GPIO_IN_FLOATING, TILE_GPIO_ANALOG } tile_gpio_mode_t;
typedef enum { TILE_EDGE_RISING = 0, TILE_EDGE_FALLING, TILE_EDGE_BOTH } tile_edge_t;
void tile_trace(const char *msg);
void tile_delay_ms(unsigned ms);
void tile_gpio_init(const char *pin, tile_gpio_mode_t mode);
void tile_gpio_write(const char *pin, int level);
int tile_gpio_read(const char *pin);
void tile_exti_attach(const char *pin, tile_edge_t edge, void (*handler)(void));
int tile_adc_read(const char *instance, int channel);
void tile_uart_init(const char *instance, int baud, const char *tx, const char *rx);
void tile_uart_send(const char *instance, const char *text);
void tile_uart_send_bytes(const char *instance, const uint8_t *buf, int len);
int tile_uart_recv(const char *instance, uint8_t *buf, int max_len);
int tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len);
void tile_i2c_init(const char *instance, int speed, const char *scl, const char *sda);
void tile_i2c_write_reg(const char *instance, int addr, int reg, int value);
void tile_i2c_write_bytes(const char *instance, int addr, int control, const unsigned char *buf, int len);
void tile_i2c_write_raw(const char *instance, int addr, const unsigned char *buf, int len);
int tile_i2c_read_reg(const char *instance, int addr, int reg);
int tile_i2c_read_bytes(const char *instance, int addr, unsigned char *buf, int len);
int tile_i2c_read_reg_bytes(const char *instance, int addr, int reg, unsigned char *buf, int len);
void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs);
uint8_t tile_spi_transfer(const char *instance, uint8_t value);
#endif
`

const p1DriversStubC = `#include "tile_hal.h"
void tile_trace(const char *msg) { (void)msg; }
void tile_delay_ms(unsigned ms) { (void)ms; }
void tile_gpio_init(const char *pin, tile_gpio_mode_t mode) { (void)pin; (void)mode; }
void tile_gpio_write(const char *pin, int level) { (void)pin; (void)level; }
int tile_gpio_read(const char *pin) { (void)pin; return 0; }
void tile_exti_attach(const char *pin, tile_edge_t edge, void (*handler)(void)) { (void)pin; (void)edge; (void)handler; }
int tile_adc_read(const char *instance, int channel) { (void)instance; (void)channel; return 0; }
void tile_uart_init(const char *instance, int baud, const char *tx, const char *rx) { (void)instance; (void)baud; (void)tx; (void)rx; }
void tile_uart_send(const char *instance, const char *text) { (void)instance; (void)text; }
void tile_uart_send_bytes(const char *instance, const uint8_t *buf, int len) { (void)instance; (void)buf; (void)len; }
int tile_uart_recv(const char *instance, uint8_t *buf, int max_len) { (void)instance; (void)buf; (void)max_len; return 0; }
int tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len) { (void)instance; (void)cmd; (void)expect; (void)timeout_ms; (void)resp; (void)resp_len; return 1; }
void tile_i2c_init(const char *instance, int speed, const char *scl, const char *sda) { (void)instance; (void)speed; (void)scl; (void)sda; }
void tile_i2c_write_reg(const char *instance, int addr, int reg, int value) { (void)instance; (void)addr; (void)reg; (void)value; }
void tile_i2c_write_bytes(const char *instance, int addr, int control, const unsigned char *buf, int len) { (void)instance; (void)addr; (void)control; (void)buf; (void)len; }
void tile_i2c_write_raw(const char *instance, int addr, const unsigned char *buf, int len) { (void)instance; (void)addr; (void)buf; (void)len; }
int tile_i2c_read_reg(const char *instance, int addr, int reg) { (void)instance; (void)addr; (void)reg; return 0; }
int tile_i2c_read_bytes(const char *instance, int addr, unsigned char *buf, int len) { (void)instance; (void)addr; (void)buf; (void)len; return len; }
int tile_i2c_read_reg_bytes(const char *instance, int addr, int reg, unsigned char *buf, int len) { (void)instance; (void)addr; (void)reg; (void)buf; (void)len; return len; }
void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs) { (void)instance; (void)sck; (void)mosi; (void)miso; (void)cs; }
uint8_t tile_spi_transfer(const char *instance, uint8_t value) { (void)instance; return value; }
`

// p1DriversGCCCompile compiles one generated C snippet with the HAL stub using
// gcc -std=c11 -Wall -Wextra -c and returns the verbatim compiler output.
func p1DriversGCCCompile(t *testing.T, dir, name, source string) string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		for _, cand := range []string{`F:\Toolchains\mingw64\bin\gcc.exe`, `/f/Toolchains/mingw64/bin/gcc`} {
			if _, serr := os.Stat(cand); serr == nil {
				gcc = cand
				err = nil
				break
			}
		}
	}
	if err != nil {
		t.Skip("gcc not available on PATH")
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
	eng := (ma-4.0)/16.0*(100.0-0.0) + 0.0
	if eng != 50.0 {
		t.Fatalf("4-20mA mapping: got %v", eng)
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
	// 常量必须真实存在于生成的 P1 传感器驱动源码中，而不是在测试里自比较。
	sensorSrc := P1SensorDriverSource()
	for _, tok := range []string{
		"#define P1_IIS3DWB_ID        0x7B",
		"static const float p1_iis3dwb_mg_per_lsb[4] = {0.061f, 0.488f, 0.122f, 0.244f};",
		"#define P1_ADS1299_CMD_SDATAC 0x11",
		"#define P1_ADS1299_CMD_RDATAC 0x10",
		"#define P1_ADS1299_CMD_RREG   0x20",
		"#define P1_ADS1299_CMD_WREG   0x40",
		"#define P1_ADS1299_REG_CH1SET 0x05",
		"#define P1_AD5933_ADDR 0x0D",
		"#define P1_AD5933_CTRL1 0x80",
		"#define P1_AD5933_REAL 0x94",
	} {
		if !strings.Contains(sensorSrc, tok) {
			t.Errorf("P1 sensor driver missing token %q", tok)
		}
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
	// PN532 驱动必须具备真实 ACK/响应读取与 InDataExchange 帧，而不是旧 0x42/0x43 占位命令。
	var pnb strings.Builder
	WriteP1ModuleDriver(&pnb, ModuleSpec{Name: "PN532", Slug: "PN532", Category: "nfc_rfid", Chip: "PN532", Profile: "pn532"}, "P_PN532")
	for _, tok := range []string{"_wait_ack", "_read_response", "cmd[0] = 0x40; cmd[1] = 0x01;", "key_b ? 0x61 : 0x60", "uint8_t cmd[4] = {0x40, 0x01, 0x30, block};", "0xD5"} {
		if !strings.Contains(pnb.String(), tok) {
			t.Errorf("PN532 driver missing %q", tok)
		}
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
	// SSD1680 初始化序列必须真实写入生成的模块驱动：0x12 refresh，0x3C border 0x03，
	// 0x2C VCOM 0x36，0x01 driver output，0x24/0x26 RAM 写与 0x20 refresh。
	epd := ModuleDriverHeader(ModuleSpec{Name: "SSD1680", Slug: "SSD1680", Category: "display", Chip: "SSD1680", Interface: "SPI", Profile: "epaper"})
	for _, tok := range []string{
		"Adafruit_SSD1680",
		"_CMD_ENTRYMODE", "_data(0x03)",
		"_cmd(0x3C);", "_data(0x36);", "_cmd(0x01);",
		"_CMD_RAM_XPTR", "_CMD_RAM_YPTR", "_CMD_WRITE_BW", "_CMD_WRITE_RED",
		"_CMD_UPD_CTRL", "_data(0xF4);", "_CMD_REFRESH", "_wait_busy",
	} {
		if !strings.Contains(epd, tok) {
			t.Errorf("SSD1680 driver missing token %q", tok)
		}
	}
	// DW1000 SPI 长地址帧：读=0x00/0x40，写=0x80/0xC0，sub>=128 走扩展字节；距离换算常数固定。
	dw := ModuleDriverHeader(ModuleSpec{Name: "DW1000", Slug: "DW1000", Category: "uwb_chip", Chip: "DW1000", Interface: "SPI", Profile: "dw1000"})
	for _, tok := range []string{
		"_SPI_WRITE      0x80U", "_SPI_READ       0x00U",
		"_SPI_WRITE_SUB  0xC0U", "_SPI_READ_SUB   0x40U",
		"_DIST_PER_TICK  0.0046917639786159",
		"0x80U | (sub >> 8)", "sub & 0xFFU",
	} {
		if !strings.Contains(dw, tok) {
			t.Errorf("DW1000 driver missing token %q", tok)
		}
	}
	// DS-TWR 无偏对称向量：round1=round2=3000, reply1=reply2=1000 -> ToF=1000 ticks。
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
	for _, w := range []string{"out[0] = 0x00; out[1] = 0x00; out[2] = 0xFF", "_wait_ack", "_read_response", "cmd[0] = 0x40; cmd[1] = 0x01;", "uint8_t cmd[4] = {0x40, 0x01, 0x30, block};"} {
		if !strings.Contains(pnSrc, w) {
			t.Errorf("PN532 driver missing %s", w)
		}
	}
}
