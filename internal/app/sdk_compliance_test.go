package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInsertTileMCUModNoticePreservesSemtechLogoAndVendorHeader(t *testing.T) {
	semtechStyle := `/*!
 * \file      sx126x.c
 *
 * \brief     SX126x driver implementation
 *
 * \copyright Revised BSD License, see section \ref LICENSE.
 *
 * \code
 *                ______                              _
 *               / _____)             _              | |
 *              ( (____  _____ ____ _| |_ _____  ____| |__
 *               \____ \| ___ |    (_   _) ___ |/ ___)  _ \
 *               _____) ) ____| | | || |_| ____( (___| | | |
 *              (______/|_____)_|_|_| \__)_____)\____)_| |_|
 *              (C)2013-2017 Semtech
 * \endcode
 */

#include <stdint.h>
int x = 1;
`
	pack := &SDKPack{
		ID:              "semtech-sx126x",
		Name:            "Semtech SX126x Driver",
		UpstreamURL:     "https://github.com/Lora-net/LoRaMac-node",
		UpstreamVersion: "v4.7.0",
	}
	got := insertTileMCUModNotice(semtechStyle, "c", "src/radio/sx126x/sx126x.c", pack, []string{"Enabled GPIO/SPI only"})

	logoIdx := strings.Index(got, "(C)2013-2017 Semtech")
	noticeIdx := strings.Index(got, "[TileMCU Modification Notice]")
	codeIdx := strings.Index(got, "#include <stdint.h>")
	if logoIdx < 0 || noticeIdx < 0 || codeIdx < 0 {
		t.Fatalf("missing expected sections: logo=%d notice=%d code=%d\n%s", logoIdx, noticeIdx, codeIdx, got)
	}
	if !(logoIdx < noticeIdx && noticeIdx < codeIdx) {
		t.Fatalf("expected vendor logo < TileMCU notice < code, got logo=%d notice=%d code=%d", logoIdx, noticeIdx, codeIdx)
	}
	// Original vendor header prefix must be 100% verbatim.
	origHeaderEnd := strings.Index(semtechStyle, "*/") + 2
	if !strings.HasPrefix(got, semtechStyle[:origHeaderEnd]) {
		t.Fatalf("vendor header was altered:\nwant prefix:\n%s\ngot:\n%s", semtechStyle[:origHeaderEnd], got[:origHeaderEnd])
	}
}

func TestInsertTileMCUModNoticePreservesARMAsmHeader(t *testing.T) {
	armAsm := `;******************** (C) COPYRIGHT 2017 STMicroelectronics ********************
;* File Name          : startup_stm32f103xb.s
;* Author             : MCD Application Team
;*******************************************************************************

Stack_Size      EQU     0x00000400
`
	pack := &SDKPack{
		ID:          "stm32f1",
		Name:        "STM32CubeF1",
		UpstreamURL: "https://github.com/STMicroelectronics/STM32CubeF1",
	}
	got := insertTileMCUModNotice(armAsm, "armasm", "Drivers/CMSIS/Device/ST/STM32F1xx/Source/Templates/arm/startup_stm32f103xb.s", pack, []string{"Tuned Stack_Size for target MCU RAM (20 KB)"})

	copyIdx := strings.Index(got, "COPYRIGHT 2017 STMicroelectronics")
	noticeIdx := strings.Index(got, "; [TileMCU Modification Notice]")
	codeIdx := strings.Index(got, "Stack_Size")
	if !(copyIdx >= 0 && copyIdx < noticeIdx && noticeIdx < codeIdx) {
		t.Fatalf("expected ARM vendor header < TileMCU notice < Stack_Size, got %d / %d / %d\n%s", copyIdx, noticeIdx, codeIdx, got)
	}
}

func TestIsSDKLegalFile(t *testing.T) {
	wantTrue := []string{
		"LICENSE",
		"Drivers/STM32F1xx_HAL_Driver/LICENSE.txt",
		"Drivers/CMSIS/LICENSE.md",
		"NOTICE",
		"COPYING.txt",
		"EULA.rtf",
		"SLA0048.pdf",
		"STMicroelectronics.STM32F1xx_DFP.pdsc",
		"package.xml",
		"Release_Notes.html",
	}
	for _, f := range wantTrue {
		if !isSDKLegalFile(f) {
			t.Errorf("expected isSDKLegalFile(%q) == true", f)
		}
	}
	wantFalse := []string{
		"Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_gpio.c",
		"Drivers/STM32F1xx_HAL_Driver/Inc/stm32f1xx_hal_gpio.h",
		"notes.txt",
	}
	for _, f := range wantFalse {
		if isSDKLegalFile(f) {
			t.Errorf("expected isSDKLegalFile(%q) == false", f)
		}
	}
}

func TestHALOnDemandPruningAndVerbatimPreservation(t *testing.T) {
	tmp := t.TempDir()
	mustWrite := func(rel, content string) {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	gpioSrc := "/* ST Copyright GPIO */\nvoid HAL_GPIO_Init(void) {}\n"
	uartSrc := "/* ST Copyright UART */\nvoid HAL_UART_Init(void) {}\n"
	ethSrc := "/* ST Copyright ETH */\nvoid HAL_ETH_Init(void) {}\n"
	canSrc := "/* ST Copyright CAN */\nvoid HAL_CAN_Init(void) {}\n"
	licenseTxt := "BSD-3-Clause Vendor License Text\n"
	confTmpl := `/**
  * @file stm32f1xx_hal_conf_template.h
  * Copyright (c) STMicroelectronics.
  */
#define HAL_MODULE_ENABLED
#define HAL_GPIO_MODULE_ENABLED
#define HAL_UART_MODULE_ENABLED
#define HAL_ETH_MODULE_ENABLED
#define HAL_CAN_MODULE_ENABLED
`
	gccStartup := `/**
  * Copyright (c) STMicroelectronics.
  */
Reset_Handler:
  bl entry
`
	mustWrite("LICENSE.md", licenseTxt)
	mustWrite("Drivers/STM32F1xx_HAL_Driver/LICENSE.txt", licenseTxt)
	mustWrite("Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal.c", "/* ST HAL */\nvoid HAL_Init(void) {}\n")
	mustWrite("Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_gpio.c", gpioSrc)
	mustWrite("Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_uart.c", uartSrc)
	mustWrite("Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_eth.c", ethSrc)
	mustWrite("Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_can.c", canSrc)
	mustWrite("Drivers/STM32F1xx_HAL_Driver/Inc/stm32f1xx_hal_conf_template.h", confTmpl)
	mustWrite("Drivers/CMSIS/Device/ST/STM32F1xx/Source/Templates/system_stm32f1xx.c", "/* ST System */\n")
	mustWrite("Drivers/CMSIS/Device/ST/STM32F1xx/Source/Templates/gcc/startup_stm32f103xb.s", gccStartup)

	pack := &SDKPack{
		ID:              "stm32f1",
		Name:            "STM32CubeF1",
		Vendor:          "STMicroelectronics",
		License:         "BSD-3-Clause",
		UpstreamURL:     "https://github.com/STMicroelectronics/STM32CubeF1",
		UpstreamVersion: "v1.8.6",
		HalFamily:       "stm32f1xx",
		HalInc:          "Drivers/STM32F1xx_HAL_Driver/Inc",
		HalSrc:          "Drivers/STM32F1xx_HAL_Driver/Src",
		SystemSrc:       "Drivers/CMSIS/Device/ST/STM32F1xx/Source/Templates/system_stm32f1xx.c",
		Dir:             tmp,
	}
	target := SDKTarget{
		GCCStartup: "Drivers/CMSIS/Device/ST/STM32F1xx/Source/Templates/gcc/startup_stm32f103xb.s",
	}

	// Project uses GPIO and UART (in user business code), NOT ETH or CAN.
	p := NewProject("prune_test", "STM32F103C8T6")
	p.BusinessCode = "UART_HandleTypeDef huart1;\nvoid send(void) { HAL_UART_Transmit(&huart1, 0, 0, 10); }\n"
	needed := collectNeededHALModules(p, nil)

	files, report, err := sdkCopyFilesOpts(pack, target, "STM32F103xB", platformLayout{RAMKB: 20}, nil, needed, false)
	if err != nil {
		t.Fatalf("sdkCopyFilesOpts failed: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	// Used vendor sources must be byte-for-byte identical.
	if byPath["Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_gpio.c"] != gpioSrc {
		t.Fatalf("gpio.c was not preserved verbatim")
	}
	if byPath["Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_uart.c"] != uartSrc {
		t.Fatalf("uart.c was not preserved verbatim")
	}
	// Unused vendor sources must be pruned.
	if _, ok := byPath["Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_eth.c"]; ok {
		t.Fatalf("unused eth.c should have been pruned")
	}
	if _, ok := byPath["Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal_can.c"]; ok {
		t.Fatalf("unused can.c should have been pruned")
	}
	// Vendor licenses must be preserved verbatim.
	if byPath["Drivers/STM32F1xx_HAL_Driver/LICENSE.txt"] != licenseTxt {
		t.Fatalf("driver LICENSE.txt missing or altered")
	}
	if byPath["Drivers/LICENSE.md"] != licenseTxt {
		t.Fatalf("root LICENSE.md missing or altered")
	}
	// Core/Inc/stm32f1xx_hal_conf.h must keep vendor header on top, notice below, and disable ETH/CAN.
	conf := byPath["Core/Inc/stm32f1xx_hal_conf.h"]
	if !strings.Contains(conf, "/* #define HAL_ETH_MODULE_ENABLED */") || !strings.Contains(conf, "/* #define HAL_CAN_MODULE_ENABLED */") {
		t.Fatalf("hal_conf.h did not disable unused ETH/CAN modules:\n%s", conf)
	}
	if !strings.Contains(conf, "\n#define HAL_UART_MODULE_ENABLED") {
		t.Fatalf("hal_conf.h unexpectedly disabled used UART module:\n%s", conf)
	}
	if strings.Index(conf, "Copyright (c) STMicroelectronics.") >= strings.Index(conf, "[TileMCU Modification Notice]") {
		t.Fatalf("hal_conf.h did not place TileMCU notice below vendor copyright:\n%s", conf)
	}
	// Core/Startup/gcc startup must keep vendor header on top and notice below.
	su := byPath["Core/Startup/gcc/startup_stm32f103xb.s"]
	if !strings.Contains(su, "bl main") || strings.Index(su, "Copyright (c) STMicroelectronics.") >= strings.Index(su, "[TileMCU Modification Notice]") {
		t.Fatalf("gcc startup did not preserve header above notice:\n%s", su)
	}

	// THIRD_PARTY_NOTICES.md must document origin, licenses, pruning, and adaptations.
	notices := buildThirdPartyNotices(pack, report.LegalFiles, report.KeptModules, report.PrunedModules, report.ModNotes)
	for _, want := range []string{
		"https://github.com/STMicroelectronics/STM32CubeF1",
		"v1.8.6",
		"Drivers/STM32F1xx_HAL_Driver/LICENSE.txt",
		"eth",
		"can",
		"Core/Inc/stm32f1xx_hal_conf.h",
		"Core/Startup/gcc/startup_stm32f103xb.s",
	} {
		if !strings.Contains(notices, want) {
			t.Errorf("THIRD_PARTY_NOTICES.md missing %q:\n%s", want, notices)
		}
	}
}

func TestExternalSPLAndFreeRTOSPackLoading(t *testing.T) {
	cacheDir := t.TempDir()
	t.Setenv("TILEMCU_SDK_CACHE_DIR", cacheDir)

	writeCache := func(packID, rel, content string) {
		full := filepath.Join(cacheDir, packID, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Stage cached external st-spl-f1 pack.
	writeCache("st-spl-f1", "manifest.json", `{"id":"st-spl-f1","name":"SPL F1","targets":{}}`)
	writeCache("st-spl-f1", "LICENSE.txt", "ST Liberty V2\n")
	writeCache("st-spl-f1", "inc/stm32f10x_gpio.h", "/* ST SPL GPIO H */\n")
	writeCache("st-spl-f1", "src/stm32f10x_gpio.c", "/* ST SPL GPIO C */\n")

	inc, src, legal, pack, err := loadExternalSPLF1Files(false)
	if err != nil {
		t.Fatalf("loadExternalSPLF1Files failed: %v", err)
	}
	if pack == nil || pack.ID != "st-spl-f1" {
		t.Fatalf("unexpected pack: %+v", pack)
	}
	if inc["stm32f10x_gpio.h"] != "/* ST SPL GPIO H */\n" || src["stm32f10x_gpio.c"] != "/* ST SPL GPIO C */\n" {
		t.Fatalf("unexpected SPL files: inc=%v src=%v", inc, src)
	}
	if legal["LICENSE.txt"] != "ST Liberty V2\n" {
		t.Fatalf("missing SPL LICENSE.txt: %v", legal)
	}

	// Stage cached external freertos-kernel-cm3 pack.
	writeCache("freertos-kernel-cm3", "manifest.json", `{"id":"freertos-kernel-cm3","name":"FreeRTOS","targets":{}}`)
	writeCache("freertos-kernel-cm3", "LICENSE.md", "MIT License\n")
	writeCache("freertos-kernel-cm3", "portable/GCC/ARM_CM3/port.c", "/* FreeRTOS port.c */\n")
	writeCache("freertos-kernel-cm3", "portable/GCC/ARM_CM3/portmacro.h", "/* FreeRTOS portmacro.h */\n")

	portC, portH, rtosLegal, rtosPack, err := loadExternalFreeRTOSCM3Port(false)
	if err != nil {
		t.Fatalf("loadExternalFreeRTOSCM3Port failed: %v", err)
	}
	if rtosPack == nil || rtosPack.ID != "freertos-kernel-cm3" {
		t.Fatalf("unexpected rtos pack: %+v", rtosPack)
	}
	if portC != "/* FreeRTOS port.c */\n" || portH != "/* FreeRTOS portmacro.h */\n" {
		t.Fatalf("unexpected FreeRTOS port contents")
	}
	if rtosLegal["LICENSE.md"] != "MIT License\n" {
		t.Fatalf("missing FreeRTOS LICENSE.md: %v", rtosLegal)
	}
}
