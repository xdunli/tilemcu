package app

import "testing"

func TestFallbackSTM32F1PackResolvesF103C8T6(t *testing.T) {
	pack := fallbackSTM32F1SDKPack()
	if pack == nil {
		t.Fatal("内置 STM32F1 支持包清单解析失败")
	}
	if pack.ID != "stm32f1-hal" {
		t.Fatalf("内置支持包 ID = %q，期望 stm32f1-hal", pack.ID)
	}
	chip := ChipByName("STM32F103C8T6")
	if chip == nil {
		t.Fatal("未找到 STM32F103C8T6")
	}
	key := sdkPickF1Target(chip.Name, chip.FlashKB)
	if key != "STM32F103xB" {
		t.Fatalf("目标型号 = %q，期望 STM32F103xB", key)
	}
	if _, ok := pack.Targets[key]; !ok {
		t.Fatalf("内置清单缺少目标 %s", key)
	}
	if !fallbackSDKResolvesChipName("STM32F103C8T6") {
		t.Fatal("内置兜底应能解析 STM32F103C8T6")
	}
	if fallbackSDKResolvesChipName("STM32F407VET6") {
		t.Fatal("内置兜底不应误判 STM32F407VET6")
	}
}

func TestLoadSDKPacksIncludesSTM32F1HAL(t *testing.T) {
	ResetSDKPackCache()
	defer ResetSDKPackCache()
	found := false
	for _, p := range LoadSDKPacks() {
		if p != nil && p.ID == "stm32f1-hal" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("LoadSDKPacks 未包含 stm32f1-hal")
	}
}
