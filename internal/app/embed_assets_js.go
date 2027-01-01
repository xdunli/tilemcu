//go:build js

package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"syscall/js"
)

// The browser build keeps these variables empty at startup. They are populated
// one chunk at a time from web/chunks/*.json.gz / hzk16.bin.gz after the UI is
// already running, so tilemcu.wasm no longer embeds the chip TSV catalogues,
// BSP/FreeRTOS/STM32F1 StdPeriph support files or the HZK16 font.
var (
	vendorChipCatalogTSV  string
	stm32ChipCatalogTSV   string
	oledHZK16Data         []byte
	bspSTM32Source        string
	bspCMSISSource        string
	bspRiscvSoftSource    string
	freeRTOSGCCPortC      string
	freeRTOSGCCPortmacroH string
	splF1Pack             lazyTemplateFS
	gapPartsCatalogTSV    string
	gapPartsV2TSV         string
)

type lazyTemplateFS struct {
	files map[string]string
}

type lazyDirEntry struct {
	name  string
	isDir bool
}

func (e lazyDirEntry) Name() string { return e.name }
func (e lazyDirEntry) IsDir() bool  { return e.isDir }
func (e lazyDirEntry) Type() fs.FileMode {
	if e.isDir {
		return fs.ModeDir
	}
	return 0
}
func (e lazyDirEntry) Info() (fs.FileInfo, error) {
	return nil, errors.New("lazy template entry has no FileInfo")
}

func (l lazyTemplateFS) ReadDir(dir string) ([]fs.DirEntry, error) {
	dir = strings.Trim(strings.ReplaceAll(dir, "\\", "/"), "/")
	prefix := dir + "/"
	seen := map[string]bool{}
	entries := []fs.DirEntry{}
	for p := range l.files {
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		rest := strings.TrimPrefix(p, prefix)
		if rest == "" {
			continue
		}
		name := rest
		isDir := false
		if idx := strings.Index(rest, "/"); idx >= 0 {
			name = rest[:idx]
			isDir = true
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		entries = append(entries, lazyDirEntry{name: name, isDir: isDir})
	}
	if len(entries) == 0 {
		return nil, fs.ErrNotExist
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}

func (l lazyTemplateFS) ReadFile(name string) ([]byte, error) {
	name = strings.Trim(strings.ReplaceAll(name, "\\", "/"), "/")
	s, ok := l.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(s), nil
}

func readEmbeddedLazyStringChunk(kind string) ([]byte, error) {
	return nil, errLazyStringChunkMissing
}

// readPreloadedCoreCatalogText returns the core_catalog chunk text that
// index.html fetches in parallel with tilemcu.wasm before go.run().
func readPreloadedCoreCatalogText() string {
	v := js.Global().Get("__tilemcuCoreCatalogText")
	if v.Type() == js.TypeString {
		return v.String()
	}
	return ""
}

func fetchLazyAssetChunk(kind string) ([]byte, error) {
	fn := js.Global().Get("tilemcuLoadAssetChunk")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("页面未提供分块资源加载功能，请刷新页面")
	}
	value, err := awaitBrowserPromise(fn.Invoke(kind))
	if err != nil {
		msg := err.Error()
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "failed to fetch") || strings.Contains(lower, "networkerror") || strings.Contains(lower, "load failed") {
			return nil, fmt.Errorf("无法获取资源文件（%s）。请确认网页版通过 HTTP/HTTPS 访问、站点已完整上传 web/chunks 目录且网络正常", msg)
		}
		return nil, err
	}
	if value.Type() != js.TypeObject {
		return nil, errors.New("资源分块返回格式异常")
	}
	n := value.Get("byteLength").Int()
	if n <= 0 {
		return nil, errors.New("资源分块内容为空")
	}
	out := make([]byte, n)
	js.CopyBytesToGo(out, js.Global().Get("Uint8Array").New(value))
	return out, nil
}

func applyLazyAssetChunk(kind string, raw []byte) error {
	switch kind {
	case lazyAssetKindChipCatalog:
		var payload struct {
			Vendor string `json:"vendor"`
			STM32  string `json:"stm32"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return fmt.Errorf("解析芯片目录失败：%w", err)
		}
		if strings.TrimSpace(payload.Vendor) == "" && strings.TrimSpace(payload.STM32) == "" {
			return errors.New("芯片目录内容为空")
		}
		vendorChipCatalogTSV = payload.Vendor
		stm32ChipCatalogTSV = payload.STM32
		reloadChipCatalogData()

	case lazyAssetKindSDKIndex:
		// The JS side has already loaded the SDK catalogue text; reject an
		// empty/invalid catalogue instead of marking the lazy asset ready and
		// permanently caching an empty pack list (which would make every
		// Cortex-M chip fall back with “未匹配到厂商外设库”).
		if len(loadBrowserSDKPacks()) == 0 {
			return errors.New("芯片支持包清单（SDK）为空或格式异常，请检查网络后重试")
		}
		// Clear any empty lookups cached while the catalogue was unavailable.
		// The Go pack list itself is loaded lazily on first LoadSDKPacks call.
		clearChipSDKSummaryCache()

	case lazyAssetKindTemplates:
		var files map[string]string
		if err := json.Unmarshal(raw, &files); err != nil {
			return fmt.Errorf("解析模板资源包失败：%w", err)
		}
		required := []string{
			"templates/bsp_stm32.c",
			"templates/bsp_cmsis.c",
			"templates/bsp_riscv_soft.c",
			"templates/freertos/gcc/arm_cm3/port.c",
			"templates/freertos/gcc/arm_cm3/portmacro.h",
		}
		for _, k := range required {
			if _, ok := files[k]; !ok {
				return fmt.Errorf("模板资源包缺少 %s", k)
			}
		}
		bspSTM32Source = files["templates/bsp_stm32.c"]
		bspCMSISSource = files["templates/bsp_cmsis.c"]
		bspRiscvSoftSource = files["templates/bsp_riscv_soft.c"]
		freeRTOSGCCPortC = files["templates/freertos/gcc/arm_cm3/port.c"]
		freeRTOSGCCPortmacroH = files["templates/freertos/gcc/arm_cm3/portmacro.h"]

	case lazyAssetKindSPLF1:
		var files map[string]string
		if err := json.Unmarshal(raw, &files); err != nil {
			return fmt.Errorf("解析 STM32F1 标准外设库模板失败：%w", err)
		}
		if len(files) == 0 {
			return errors.New("STM32F1 标准外设库模板为空")
		}
		splF1Pack = lazyTemplateFS{files: files}

	case lazyAssetKindHZK16:
		if len(raw) < 32 {
			return errors.New("HZK16 字库内容为空")
		}
		oledHZK16Data = append([]byte(nil), raw...)
		// Drop glyphs cached while the font was unavailable (they may have
		// fallen back to system/blank pixels) so redraws pick up HZK16.
		oledGlyphCache.Range(func(key, _ any) bool {
			oledGlyphCache.Delete(key)
			return true
		})

	case lazyAssetKindGapParts:
		if err := applyGapPartsLazyChunk(raw); err != nil {
			return err
		}
	case lazyAssetKindGapPartsV2:
		if err := applyGapPartsV2LazyChunk(raw); err != nil {
			return err
		}
	case lazyAssetKindGapPartsV3:
		if err := ApplyGapPartsV3JSON(raw); err != nil {
			return err
		}
	case lazyAssetKindGapPartsV4:
		if err := ApplyGapPartsV4JSON(raw); err != nil {
			return err
		}

	case lazyAssetKindAIPrompts, lazyAssetKindCodegenTemplates, lazyAssetKindCodegenExtras, lazyAssetKindProjectTemplates, lazyAssetKindDrivers:
		if err := applyLazyStringChunk(kind, raw); err != nil {
			return err
		}

	default:
		return fmt.Errorf("未知资源分块：%s", kind)
	}
	return nil
}
