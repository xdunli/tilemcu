package app

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"
)

// bytesToStringNoCopy converts freshly read or cache-owned immutable SDK file
// bytes to a string without the extra full-file copy that string(data) makes.
// Callers must never mutate data afterwards.
func bytesToStringNoCopy(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(data), len(data))
}

const cmsisCorePackID = "cmsis-core"

type sdkPackEntry struct {
	Rel  string
	Size int64
}

func sdkNormalizeRel(rel string) string {
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	rel = strings.TrimLeft(rel, "/")
	if rel == "" {
		return ""
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return ""
	}
	return clean
}

// isSDKLegalFile reports whether rel is a vendor license, notice, copyright,
// readme, or package metadata file that must always be preserved verbatim.
func isSDKLegalFile(rel string) bool {
	low := strings.ToLower(strings.ReplaceAll(rel, "\\", "/"))
	base := path.Base(low)
	if strings.HasSuffix(base, ".pdsc") || base == "package.xml" {
		return true
	}
	for _, kw := range []string{"license", "licence", "notice", "copying", "copyright", "eula", "patents", "legal", "readme", "release_notes", "sla0"} {
		if strings.Contains(base, kw) {
			ext := path.Ext(base)
			switch ext {
			case "", ".txt", ".md", ".html", ".htm", ".rtf", ".pdf", ".xml":
				return true
			}
		}
	}
	return false
}

// sdkProgressFunc reports SDK archive download progress. detail is non-empty
// for split archives (for example "分段 2") and empty for a single .zip file.
type sdkProgressFunc func(loaded, total int64, detail string)

func sdkPackResolvedDir(pack *SDKPack) string {
	if pack == nil {
		return ""
	}
	if d := strings.TrimSpace(pack.Dir); d != "" {
		return d
	}
	if id := strings.TrimSpace(pack.ID); id != "" {
		if d := sdkCachePackDir(id); d != "" {
			return d
		}
	}
	return ""
}

func sdkPackIsVirtual(pack *SDKPack) bool {
	if pack == nil || pack.ID == cmsisGeneratedPackID {
		return false
	}
	return sdkPackResolvedDir(pack) == ""
}

// sdkPackUsesSynthesizedSupport reports whether codegen builds the device
// headers, startup file, linker script and BSP directly from the manifest and
// project settings instead of copying source files from the pack directory.
// Such packs intentionally ship only manifest.json (or are catalog metadata),
// so the browser must never try to download a source archive for them.
func sdkPackUsesSynthesizedSupport(pack *SDKPack) bool {
	if pack == nil {
		return false
	}
	if pack.ID == cmsisGeneratedPackID {
		return true
	}
	arch := strings.ToLower(strings.TrimSpace(pack.Arch))
	if arch != "" && arch != "cmsis-dfp" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(pack.HalFamily), "cmsis-catalog")
}

// sdkPackListFiles lists the SDK pack contents. Desktop packs are walked from
// disk; browser packs are unpacked in memory after an on-demand download.
func sdkPackListFiles(pack *SDKPack) ([]sdkPackEntry, error) {
	return sdkPackListFilesOpts(pack, true)
}

func sdkPackListFilesOpts(pack *SDKPack, allowVirtualFetch bool) ([]sdkPackEntry, error) {
	if pack == nil || pack.ID == cmsisGeneratedPackID || sdkPackUsesSynthesizedSupport(pack) {
		return nil, nil
	}
	if sdkPackIsVirtual(pack) {
		if !isBrowserRuntime() {
			if !allowVirtualFetch {
				return nil, nil
			}
			if err := ensureDesktopSDKPack(pack); err != nil {
				return nil, err
			}
		} else {
			if !allowVirtualFetch {
				return virtualSDKPackCachedListFiles(pack)
			}
			return virtualSDKPackListFiles(pack)
		}
	}
	base := filepath.Clean(sdkPackResolvedDir(pack))
	if base == "" || base == "." {
		return nil, nil
	}
	out := []sdkPackEntry{}
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(base, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if clean := sdkNormalizeRel(rel); clean != "" {
			rel = clean
		}
		info, err := d.Info()
		size := int64(0)
		if err == nil {
			size = info.Size()
		}
		out = append(out, sdkPackEntry{Rel: rel, Size: size})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, nil
}

func sdkPackReadFile(pack *SDKPack, rel string) ([]byte, error) {
	return sdkPackReadFileOpts(pack, rel, true)
}

func sdkPackReadFileOpts(pack *SDKPack, rel string, allowVirtualFetch bool) ([]byte, error) {
	if pack == nil {
		return nil, errors.New("芯片支持包不存在")
	}
	if pack.ID == cmsisGeneratedPackID || sdkPackUsesSynthesizedSupport(pack) {
		return nil, os.ErrNotExist
	}
	rel = sdkNormalizeRel(rel)
	if rel == "" {
		return nil, errors.New("无效的芯片支持包文件路径")
	}
	if sdkPackIsVirtual(pack) {
		if !isBrowserRuntime() {
			if !allowVirtualFetch {
				return nil, os.ErrNotExist
			}
			if err := ensureDesktopSDKPack(pack); err != nil {
				return nil, err
			}
		} else {
			if !allowVirtualFetch {
				return virtualSDKPackCachedReadFile(pack, rel)
			}
			return virtualSDKPackReadFile(pack, rel)
		}
	}
	base := sdkPackResolvedDir(pack)
	if base == "" {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
}
