package main

import (
	_ "embed"
	"strings"
	"sync"
)

// fallbackSTM32F1Manifest keeps the official STM32F1xx HAL pack manifest
// inside every build (desktop and browser). The pack sources are still
// downloaded on demand, but chip detection for STM32F103C8T6 no longer depends
// on the remote SDK catalogue having loaded successfully first.
//
//go:embed assets/sdk-stm32f1-fallback.json
var fallbackSTM32F1Manifest []byte

var (
	fallbackSTM32F1Once sync.Once
	fallbackSTM32F1Pack *SDKPack
)

func fallbackSTM32F1SDKPack() *SDKPack {
	fallbackSTM32F1Once.Do(func() {
		fallbackSTM32F1Pack = parseSDKPackManifest(fallbackSTM32F1Manifest)
	})
	return fallbackSTM32F1Pack
}

// fallbackSDKResolvesChipName reports whether the built-in STM32F1 metadata
// alone can resolve a concrete target for this chip. It lets the browser UI
// and export path proceed with these chips as soon as the pack archive is
// available, even while the full SDK catalogue is still loading or failed.
func fallbackSDKResolvesChipName(name string) bool {
	chip := ChipByName(name)
	if chip == nil {
		return false
	}
	pack := fallbackSTM32F1SDKPack()
	if pack == nil || !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(chip.Name)), strings.ToUpper(strings.TrimSpace(pack.Series))) {
		return false
	}
	key := sdkPickF1Target(chip.Name, chip.FlashKB)
	if key == "" {
		return false
	}
	_, ok := pack.Targets[key]
	return ok
}
