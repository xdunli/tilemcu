//go:build !js

package resources

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"
)

// Desktop resources live outside tilemcu.exe in the standard install layout:
//
//	<install>/tilemcu.exe
//	<install>/resources/manifest.json
//	<install>/resources/catalogs/*.gz
//	<install>/resources/chunks/*.gz
//	<install>/resources/templates/...
//
// When running from a source checkout (or a nested package directory during
// tests) before build.ps1 has produced resources/, the same names fall back to
// the nearest ancestor containing assets/ and templates/ so tests and
// `go test ./...` keep working. Nothing is ever extracted next to the
// executable.
type desktopResourcePaths struct {
	resourceDir string
	sourceRoot  string
}

var (
	desktopResourcesOnce sync.Once
	desktopResources     desktopResourcePaths
)

func discoverDesktopResources() desktopResourcePaths {
	desktopResourcesOnce.Do(func() {
		var resourceCandidates []string
		var sourceCandidates []string
		add := func(list *[]string, dir string) {
			dir = strings.TrimSpace(dir)
			if dir == "" {
				return
			}
			if abs, err := filepath.Abs(dir); err == nil {
				dir = abs
			}
			dir = filepath.Clean(dir)
			key := strings.ToLower(dir)
			for _, existing := range *list {
				if strings.ToLower(filepath.Clean(existing)) == key {
					return
				}
			}
			*list = append(*list, dir)
		}
		addWithAncestors := func(list *[]string, suffix string, start string) {
			start = strings.TrimSpace(start)
			if start == "" {
				return
			}
			if abs, err := filepath.Abs(start); err == nil {
				start = abs
			}
			dir := filepath.Clean(start)
			for depth := 0; depth < 12; depth++ {
				add(list, filepath.Join(dir, suffix))
				parent := filepath.Dir(dir)
				if parent == dir {
					break
				}
				dir = parent
			}
		}

		if env := strings.TrimSpace(os.Getenv("TILEMCU_RESOURCE_DIR")); env != "" {
			add(&resourceCandidates, env)
		}
		if exe, err := os.Executable(); err == nil {
			exeDir := filepath.Dir(exe)
			addWithAncestors(&resourceCandidates, "resources", exeDir)
			addWithAncestors(&sourceCandidates, "", exeDir)
		}
		if wd, err := os.Getwd(); err == nil {
			addWithAncestors(&resourceCandidates, "resources", wd)
			addWithAncestors(&sourceCandidates, "", wd)
		}

		for _, dir := range resourceCandidates {
			if st, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil && !st.IsDir() {
				desktopResources.resourceDir = dir
				break
			}
		}
		for _, dir := range sourceCandidates {
			if isDir(filepath.Join(dir, "assets")) && isDir(filepath.Join(dir, "templates")) {
				desktopResources.sourceRoot = dir
				break
			}
		}
	})
	return desktopResources
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func desktopSourceResourcePath(root, name string) string {
	name = strings.TrimPrefix(filepath.ToSlash(name), "/")
	if strings.HasPrefix(name, "templates/") {
		return filepath.Join(root, filepath.FromSlash(name))
	}
	base := path.Base(strings.TrimSuffix(name, ".gz"))
	switch {
	case strings.HasPrefix(name, "chunks/"):
		return filepath.Join(root, "assets", "lazy", filepath.FromSlash(base))
	case strings.HasPrefix(name, "catalogs/"):
		if strings.HasSuffix(base, ".json") && strings.HasPrefix(base, "gap_") {
			return filepath.Join(root, "assets", "lazy", filepath.FromSlash(base))
		}
		return filepath.Join(root, "assets", filepath.FromSlash(base))
	}
	return filepath.Join(root, filepath.FromSlash(name))
}

func gunzipDesktopResource(data []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	// gzip 尾部最后 4 字节是原始长度（ISIZE）。桌面资源都是单个 gzip 成员，
	// 直接按目标大小一次性分配，避免 io.ReadAll 反复扩容造成的双倍峰值内存。
	if len(data) >= 4 {
		size := int(binary.LittleEndian.Uint32(data[len(data)-4:]))
		if size >= 0 && size <= 512<<20 {
			out := make([]byte, size)
			if _, err := io.ReadFull(zr, out); err == nil {
				var extra [1]byte
				if n, rerr := zr.Read(extra[:]); n == 0 && rerr == io.EOF {
					return out, nil
				}
			}
			zr2, err2 := gzip.NewReader(bytes.NewReader(data))
			if err2 != nil {
				return nil, err2
			}
			defer zr2.Close()
			return io.ReadAll(zr2)
		}
	}
	return io.ReadAll(zr)
}

func readDesktopResourceBytes(name string) ([]byte, error) {
	paths := discoverDesktopResources()
	var tried []string
	load := func(fp string, packaged bool) ([]byte, bool, error) {
		data, err := os.ReadFile(fp)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, true, err
			}
			return nil, false, nil
		}
		if packaged && strings.HasSuffix(name, ".gz") {
			out, err := gunzipDesktopResource(data)
			if err != nil {
				return nil, true, fmt.Errorf("解析资源 %s 失败：%w", fp, err)
			}
			return out, true, nil
		}
		return data, true, nil
	}

	if paths.resourceDir != "" {
		fp := filepath.Join(paths.resourceDir, filepath.FromSlash(name))
		tried = append(tried, fp)
		if data, ok, err := load(fp, true); err != nil {
			return nil, err
		} else if ok {
			return data, nil
		}
	}
	if paths.sourceRoot != "" {
		fp := desktopSourceResourcePath(paths.sourceRoot, name)
		tried = append(tried, fp)
		if data, ok, err := load(fp, false); err != nil {
			return nil, err
		} else if ok {
			return data, nil
		}
	}
	if len(tried) == 0 {
		return nil, fmt.Errorf("找不到桌面资源目录（缺少 resources/manifest.json 或源码 assets/templates 目录）：%s", name)
	}
	return nil, fmt.Errorf("找不到外部资源 %s（已查找：%s）。请确认安装目录 resources 完整，或重新运行 build.ps1 生成资源目录", name, strings.Join(tried, "、"))
}

// ReadDesktopResourceBytes reads a resource from the external resources/
// directory (or the source tree fallback). It is used by desktop builds.
func ReadDesktopResourceBytes(name string) ([]byte, error) {
	return readDesktopResourceBytes(name)
}

func MustReadBytes(name string) []byte {
	data, err := readDesktopResourceBytes(name)
	if err != nil {
		panic(err.Error())
	}
	return data
}

func MustReadText(name string) string {
	data := MustReadBytes(name)
	if len(data) == 0 {
		return ""
	}
	// data 是刚解压出来且不再被修改的只读资源，直接零拷贝转成 string，
	// 避免启动阶段把几十 MB 目录文本再复制一份。
	return unsafe.String(unsafe.SliceData(data), len(data))
}

type DesktopTemplateFS interface {
	fs.FS
	fs.ReadDirFS
	fs.ReadFileFS
}

type desktopTemplateRootFS struct {
	fs.FS
}

func (d desktopTemplateRootFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(d.FS, name)
}

func (d desktopTemplateRootFS) ReadFile(name string) ([]byte, error) {
	return fs.ReadFile(d.FS, name)
}

func TemplatesFS() DesktopTemplateFS {
	paths := discoverDesktopResources()
	if paths.resourceDir != "" && isDir(filepath.Join(paths.resourceDir, "templates")) {
		return desktopTemplateRootFS{FS: os.DirFS(paths.resourceDir)}
	}
	if paths.sourceRoot != "" {
		return desktopTemplateRootFS{FS: os.DirFS(paths.sourceRoot)}
	}
	return desktopTemplateRootFS{FS: os.DirFS(".")}
}

// ReadEmbeddedLazyStringChunk loads one of the lazy JSON string chunks from
// the external resources directory in desktop builds.
func ReadEmbeddedLazyStringChunk(kind string) ([]byte, error) {
	switch kind {
	case LazyAssetKindAIPrompts, LazyAssetKindCodegenTemplates, LazyAssetKindCodegenExtras, LazyAssetKindProjectTemplates, LazyAssetKindDrivers:
		return readDesktopResourceBytes("chunks/" + kind + ".json.gz")
	}
	return nil, fmt.Errorf("未知的内嵌懒资源：%s", kind)
}
