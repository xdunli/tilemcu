package app

import (
	"errors"
	"strings"
	"testing"
)

func encodedProjectForChipTest(t *testing.T, chip string) []byte {
	t.Helper()
	p := NewProject("chip-catalog-open", DefaultChipName)
	// NewProject falls back to the default for unknown chips; force the target
	// chip here so the encoded file mirrors a project saved on another build.
	p.Chip = chip
	raw, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatalf("encode project: %v", err)
	}
	return raw
}

func TestDecodeProjectWithBuiltInChipDoesNotNeedChipCatalogChunk(t *testing.T) {
	raw := encodedProjectForChipTest(t, "STM32F103C8T6")
	fetched := false
	p, err := DecodeProjectFileWithChipCatalog(raw, func() error {
		fetched = true
		return errors.New("Failed to fetch")
	})
	if err != nil {
		t.Fatalf("built-in chip project should open without chip_catalog chunk: %v", err)
	}
	if p == nil || p.Chip != "STM32F103C8T6" {
		t.Fatalf("unexpected decoded project: %+v", p)
	}
	if fetched {
		t.Fatal("chip_catalog chunk must not be requested for a built-in chip project")
	}
}

func TestDecodeProjectWithCatalogChipFetchesChipCatalogOnDemand(t *testing.T) {
	savedVendor, savedSTM32 := vendorChipCatalogTSV, stm32ChipCatalogTSV
	defer func() {
		vendorChipCatalogTSV, stm32ChipCatalogTSV = savedVendor, savedSTM32
		reloadChipCatalogData()
	}()

	// Pick a catalogue-only part that is not built in and not resolved by an
	// installed DFP/arch SDK target, so clearing the catalogue really hides it.
	chip := ""
	for _, e := range catalogEntries {
		cand := strings.ToUpper(strings.TrimSpace(e.Name))
		if cand == "" {
			continue
		}
		if _, ok := chipByName[strings.ToLower(cand)]; ok {
			continue
		}
		if _, ok := lookupDFPTarget(cand); ok {
			continue
		}
		if _, ok := lookupArchTarget(cand); ok {
			continue
		}
		chip = cand
		break
	}
	if chip == "" {
		t.Fatal("no catalogue-only chip candidate found")
	}

	vendorChipCatalogTSV, stm32ChipCatalogTSV = "", ""
	reloadChipCatalogData()

	raw := encodedProjectForChipTest(t, chip)

	if _, err := DecodeProjectFileWithChipCatalog(raw, nil); err == nil || !IsUnsupportedChipError(err) {
		t.Fatalf("catalog-only chip should report unsupported before chunk loads, got %v", err)
	}

	attempts := 0
	_, err := DecodeProjectFileWithChipCatalog(raw, func() error {
		attempts++
		return errors.New("Failed to fetch")
	})
	if attempts != 1 {
		t.Fatalf("expected one chip catalog fetch attempt, got %d", attempts)
	}
	if err == nil || !strings.Contains(err.Error(), "加载芯片目录失败") || !strings.Contains(err.Error(), "Failed to fetch") {
		t.Fatalf("catalog failure should keep both chip and chunk errors, got %v", err)
	}

	attempts = 0
	p, err := DecodeProjectFileWithChipCatalog(raw, func() error {
		attempts++
		vendorChipCatalogTSV, stm32ChipCatalogTSV = savedVendor, savedSTM32
		reloadChipCatalogData()
		return nil
	})
	if err != nil {
		t.Fatalf("catalog-only chip should decode after catalog loads: %v", err)
	}
	if attempts != 1 || p == nil || p.Chip != chip {
		t.Fatalf("unexpected catalog load result: attempts=%d project=%+v", attempts, p)
	}
}
