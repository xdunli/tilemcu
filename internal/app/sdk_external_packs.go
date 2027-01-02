//go:build !js || codegen_worker

package app

import (
	"fmt"
	"path"
	"strings"
)

// externalSPLF1Pack returns the official-source metadata descriptor for the
// STM32F10x Standard Peripheral Library (V3.5.0). No vendor SPL source code is
// embedded in TileMCU; the pack is fetched on demand from cloud sdks/ or the
// official upstream archive and cached externally.
func externalSPLF1Pack() *SDKPack {
	return &SDKPack{
		ID:              "st-spl-f1",
		Name:            "STM32F10x Standard Peripheral Library",
		Vendor:          "STMicroelectronics",
		Series:          "STM32F1",
		Description:     "ST 官方 STM32F10x 标准外设库（仅用于导入的旧版 SPL 工程按需补齐）",
		License:         "ST Liberty V2 (See vendor LICENSE in pack)",
		Source:          "https://www.st.com/en/embedded-software/stsw-stm32054.html",
		UpstreamURL:     "https://www.st.com/en/embedded-software/stsw-stm32054.html",
		UpstreamVersion: "V3.5.0",
		HalFamily:       "stm32f1xx-spl",
	}
}

// externalFreeRTOSCM3Pack returns the official-source metadata descriptor for
// the official FreeRTOS-Kernel GCC Cortex-M3 port. No FreeRTOS source code is
// embedded in TileMCU; the pack is fetched on demand from cloud sdks/ or the
// official GitHub release archive and cached externally.
func externalFreeRTOSCM3Pack() *SDKPack {
	return &SDKPack{
		ID:              "freertos-kernel-cm3",
		Name:            "FreeRTOS-Kernel ARM_CM3 GCC Port",
		Vendor:          "FreeRTOS",
		Series:          "Cortex-M3",
		Description:     "FreeRTOS 官方 GCC Cortex-M3 移植层（用于导入的 ARMCC FreeRTOS 工程在 GCC 下编译）",
		License:         "MIT",
		Source:          "https://github.com/FreeRTOS/FreeRTOS-Kernel/archive/refs/tags/V11.1.0.tar.gz",
		UpstreamURL:     "https://github.com/FreeRTOS/FreeRTOS-Kernel/archive/refs/tags/V11.1.0.tar.gz",
		UpstreamVersion: "V11.1.0",
		HalFamily:       "freertos-port",
	}
}

func resolveExternalAuxSDKPack(fallback *SDKPack) *SDKPack {
	if fallback == nil {
		return nil
	}
	for _, p := range LoadSDKPacks() {
		if p != nil && strings.EqualFold(strings.TrimSpace(p.ID), fallback.ID) {
			return p
		}
	}
	return fallback
}

func loadExternalSPLF1Files(allowPackFetch bool) (incFiles, srcFiles, legalFiles map[string]string, pack *SDKPack, err error) {
	pack = resolveExternalAuxSDKPack(externalSPLF1Pack())
	if pack == nil {
		return nil, nil, nil, nil, fmt.Errorf("未配置外部 STM32F10x 标准外设库包")
	}
	entries, err := sdkPackListFilesOpts(pack, allowPackFetch)
	if err != nil {
		return nil, nil, nil, pack, err
	}
	if len(entries) == 0 {
		return nil, nil, nil, pack, fmt.Errorf("外部支持包 %s 尚未下载或为空", pack.ID)
	}
	incFiles = map[string]string{}
	srcFiles = map[string]string{}
	legalFiles = map[string]string{}
	for _, e := range entries {
		rel := e.Rel
		low := strings.ToLower(rel)
		base := path.Base(rel)
		if isSDKLegalFile(rel) {
			if data, rerr := sdkPackReadFileOpts(pack, rel, allowPackFetch); rerr == nil {
				legalFiles[rel] = string(data)
			}
			continue
		}
		switch {
		case strings.HasSuffix(low, ".h") && (strings.Contains("/"+low, "/inc/") || strings.HasPrefix(strings.ToLower(base), "stm32f10x")):
			if data, rerr := sdkPackReadFileOpts(pack, rel, allowPackFetch); rerr == nil {
				incFiles[base] = string(data)
			}
		case strings.HasSuffix(low, ".c") && (strings.Contains("/"+low, "/src/") || strings.HasPrefix(strings.ToLower(base), "stm32f10x_")):
			if data, rerr := sdkPackReadFileOpts(pack, rel, allowPackFetch); rerr == nil {
				srcFiles[base] = string(data)
			}
		}
	}
	if len(incFiles) == 0 && len(srcFiles) == 0 {
		return nil, nil, nil, pack, fmt.Errorf("外部支持包 %s 中未找到 STM32F10x 标准外设库源码", pack.ID)
	}
	return incFiles, srcFiles, legalFiles, pack, nil
}

func loadExternalFreeRTOSCM3Port(allowPackFetch bool) (portC, portmacroH string, legalFiles map[string]string, pack *SDKPack, err error) {
	pack = resolveExternalAuxSDKPack(externalFreeRTOSCM3Pack())
	if pack == nil {
		return "", "", nil, nil, fmt.Errorf("未配置外部 FreeRTOS 移植包")
	}
	entries, err := sdkPackListFilesOpts(pack, allowPackFetch)
	if err != nil {
		return "", "", nil, pack, err
	}
	if len(entries) == 0 {
		return "", "", nil, pack, fmt.Errorf("外部支持包 %s 尚未下载或为空", pack.ID)
	}
	legalFiles = map[string]string{}
	for _, e := range entries {
		rel := e.Rel
		low := strings.ToLower(rel)
		if isSDKLegalFile(rel) {
			if data, rerr := sdkPackReadFileOpts(pack, rel, allowPackFetch); rerr == nil {
				legalFiles[rel] = string(data)
			}
			continue
		}
		if strings.HasSuffix(low, "/gcc/arm_cm3/port.c") || low == "gcc/arm_cm3/port.c" || low == "port.c" {
			if data, rerr := sdkPackReadFileOpts(pack, rel, allowPackFetch); rerr == nil {
				portC = string(data)
			}
		} else if strings.HasSuffix(low, "/gcc/arm_cm3/portmacro.h") || low == "gcc/arm_cm3/portmacro.h" || low == "portmacro.h" {
			if data, rerr := sdkPackReadFileOpts(pack, rel, allowPackFetch); rerr == nil {
				portmacroH = string(data)
			}
		}
	}
	if portC == "" || portmacroH == "" {
		return "", "", nil, pack, fmt.Errorf("外部支持包 %s 缺少 GCC ARM_CM3 port.c / portmacro.h", pack.ID)
	}
	return portC, portmacroH, legalFiles, pack, nil
}
