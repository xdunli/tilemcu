// Command sdkweb prepares the external MCU SDK packs for static web hosting.
//
// It writes:
//   - <out>/index.json and <out>/index.json.gz : pack metadata catalogue
//   - <out>/packs/<pack-id>.zip               : on-demand SDK pack archives
//   - <out>/packs/cmsis-core.zip              : ARM CMSIS Core header fallback
//
// The browser build reads index.json(.gz) at startup and downloads only the
// selected chip's pack zip when code generation/export needs it.
package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

type packInfo struct {
	ID    string
	Name  string
	Dir   string
	Raw   json.RawMessage
	Files []string
	Bytes int64
}

func shouldPack(rel string) bool {
	low := strings.ToLower(strings.ReplaceAll(rel, "\\", "/"))
	base := path.Base(low)
	for _, ext := range []string{".h", ".c", ".s", ".inc", ".ld", ".sct", ".icf", ".pdsc"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	if base == "package.xml" {
		return true
	}
	for _, kw := range []string{"license", "licence", "notice", "copying", "copyright", "eula", "patents", "legal", "readme", "release_notes", "sla0"} {
		if strings.Contains(base, kw) {
			switch path.Ext(base) {
			case "", ".txt", ".md", ".html", ".htm", ".rtf", ".pdf", ".xml":
				return true
			}
		}
	}
	return false
}

func writeZipFile(zipPath string, entries []struct{ Name, Path string }) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(zipPath), 0o755); err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(zipPath), ".sdkpack-*.tmp")
	if err != nil {
		return 0, err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	zw := zip.NewWriter(tmp)
	for _, e := range entries {
		info, err := os.Stat(e.Path)
		if err != nil {
			_ = zw.Close()
			return 0, err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			_ = zw.Close()
			return 0, err
		}
		hdr.Name = e.Name
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = zw.Close()
			return 0, err
		}
		in, err := os.Open(e.Path)
		if err != nil {
			_ = zw.Close()
			return 0, err
		}
		_, copyErr := io.Copy(w, in)
		_ = in.Close()
		if copyErr != nil {
			_ = zw.Close()
			return 0, copyErr
		}
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpPath, zipPath); err != nil {
		return 0, err
	}
	ok = true
	st, err := os.Stat(zipPath)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

func collectPack(dir string) (*packInfo, error) {
	manifestPath := filepath.Join(dir, "manifest.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
	var meta struct {
		ID    string                     `json:"id"`
		Name  string                     `json:"name"`
		Goals map[string]json.RawMessage `json:"targets"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, err
	}
	if strings.TrimSpace(meta.ID) == "" || len(meta.Goals) == 0 {
		return nil, fmt.Errorf("manifest 缺少 id/targets")
	}
	compact := &bytes.Buffer{}
	if err := json.Compact(compact, raw); err != nil {
		return nil, err
	}
	info := &packInfo{ID: meta.ID, Name: meta.Name, Dir: dir, Raw: json.RawMessage(compact.Bytes())}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "manifest.json" || !shouldPack(rel) {
			return nil
		}
		info.Files = append(info.Files, rel)
		if st, err := d.Info(); err == nil {
			info.Bytes += st.Size()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(info.Files)
	return info, nil
}

func buildCMSISCoreZip(outPath string, packs []*packInfo) (int64, bool, error) {
	var sourceDir string
	for _, p := range packs {
		dir := filepath.Join(p.Dir, "Drivers", "CMSIS", "Include")
		if st, err := os.Stat(filepath.Join(dir, "core_cm3.h")); err == nil && !st.IsDir() {
			sourceDir = dir
			break
		}
	}
	if sourceDir == "" {
		for _, p := range packs {
			dir := filepath.Join(p.Dir, "CMSIS", "Include")
			if st, err := os.Stat(filepath.Join(dir, "core_cm3.h")); err == nil && !st.IsDir() {
				sourceDir = dir
				break
			}
		}
	}
	if sourceDir == "" {
		return 0, false, nil
	}
	des, err := os.ReadDir(sourceDir)
	if err != nil {
		return 0, false, err
	}
	entries := []struct{ Name, Path string }{}
	for _, de := range des {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".h") {
			continue
		}
		entries = append(entries, struct{ Name, Path string }{
			Name: "CMSIS/Include/" + de.Name(),
			Path: filepath.Join(sourceDir, de.Name()),
		})
	}
	if len(entries) == 0 {
		return 0, false, nil
	}
	size, err := writeZipFile(outPath, entries)
	if err != nil {
		return 0, false, err
	}
	return size, true, nil
}

func main() {
	src := flag.String("src", "sdks", "external SDK packs directory")
	out := flag.String("out", "web/sdk", "output static directory (web/sdk)")
	packsFlag := flag.String("packs", "", "comma-separated pack IDs to archive (default: all)")
	workers := flag.Int("workers", 0, "parallel zip workers (default: min(4, NumCPU))")
	skipExisting := flag.Bool("skip-existing", false, "keep existing pack zip files")
	indexOnly := flag.Bool("index-only", false, "only write index.json(.gz)")
	flag.Parse()

	srcDir, err := filepath.Abs(*src)
	if err != nil {
		fmt.Fprintln(os.Stderr, "SDK 目录无效："+err.Error())
		os.Exit(1)
	}
	outDir, err := filepath.Abs(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "输出目录无效："+err.Error())
		os.Exit(1)
	}
	des, err := os.ReadDir(srcDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取 SDK 目录失败："+err.Error())
		os.Exit(1)
	}
	packs := make([]*packInfo, 0, len(des))
	for _, de := range des {
		if !de.IsDir() {
			continue
		}
		info, err := collectPack(filepath.Join(srcDir, de.Name()))
		if err != nil {
			fmt.Fprintf(os.Stderr, "跳过 %s：%v\n", de.Name(), err)
			continue
		}
		packs = append(packs, info)
	}
	sort.Slice(packs, func(i, j int) bool { return packs[i].ID < packs[j].ID })
	if len(packs) == 0 {
		fmt.Fprintln(os.Stderr, "没有找到可用的 SDK 包")
		os.Exit(1)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "创建输出目录失败："+err.Error())
		os.Exit(1)
	}

	// Write catalogue index (array of raw manifests, consumed by the web app).
	raws := make([]json.RawMessage, 0, len(packs))
	for _, p := range packs {
		raws = append(raws, p.Raw)
	}
	indexJSON, err := json.Marshal(raws)
	if err != nil {
		fmt.Fprintln(os.Stderr, "生成 SDK 清单失败："+err.Error())
		os.Exit(1)
	}
	indexPath := filepath.Join(outDir, "index.json")
	if err := os.WriteFile(indexPath, indexJSON, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "写入 SDK 清单失败："+err.Error())
		os.Exit(1)
	}
	gzPath := filepath.Join(outDir, "index.json.gz")
	gzFile, err := os.Create(gzPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "创建压缩清单失败："+err.Error())
		os.Exit(1)
	}
	gw, err := gzip.NewWriterLevel(gzFile, gzip.BestCompression)
	if err == nil {
		_, err = gw.Write(indexJSON)
	}
	if err == nil {
		err = gw.Close()
	}
	if cerr := gzFile.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "写入压缩清单失败："+err.Error())
		os.Exit(1)
	}
	fmt.Printf("SDK 清单：%d 个包，index.json %.2f MB -> index.json.gz %.2f MB\n",
		len(packs), float64(len(indexJSON))/(1<<20), float64(mustSize(gzPath))/(1<<20))
	if *indexOnly {
		return
	}

	selected := map[string]bool{}
	if strings.TrimSpace(*packsFlag) != "" {
		for _, id := range strings.Split(*packsFlag, ",") {
			if id = strings.TrimSpace(id); id != "" {
				selected[id] = true
			}
		}
	}
	todo := make([]*packInfo, 0, len(packs))
	for _, p := range packs {
		if len(selected) > 0 && !selected[p.ID] {
			continue
		}
		todo = append(todo, p)
	}
	workerCount := *workers
	if workerCount <= 0 {
		workerCount = runtime.NumCPU()
		if workerCount > 4 {
			workerCount = 4
		}
	}
	if workerCount < 1 {
		workerCount = 1
	}
	jobs := make(chan *packInfo)
	var wg sync.WaitGroup
	var done int32
	var totalBytes int64
	var failed int32
	var mu sync.Mutex
	started := 0
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				zipPath := filepath.Join(outDir, "packs", p.ID+".zip")
				// Metadata-only packs (architecture support and CMSIS catalogue
				// entries) are synthesized by the app from index.json; shipping an
				// empty zip makes the browser report “芯片支持包内容为空”. Skip
				// them and remove any stale empty archive from earlier builds.
				if len(p.Files) == 0 {
					if err := os.Remove(zipPath); err != nil && !os.IsNotExist(err) {
						atomic.AddInt32(&failed, 1)
						fmt.Fprintf(os.Stderr, "清理空支持包失败 %s：%v\n", p.ID, err)
					}
					atomic.AddInt32(&done, 1)
					continue
				}
				if *skipExisting {
					if st, err := os.Stat(zipPath); err == nil && !st.IsDir() {
						atomic.AddInt32(&done, 1)
						continue
					}
				}
				entries := make([]struct{ Name, Path string }, 0, len(p.Files))
				for _, rel := range p.Files {
					entries = append(entries, struct{ Name, Path string }{
						Name: rel,
						Path: filepath.Join(p.Dir, filepath.FromSlash(rel)),
					})
				}
				size, err := writeZipFile(zipPath, entries)
				if err != nil {
					atomic.AddInt32(&failed, 1)
					fmt.Fprintf(os.Stderr, "打包失败 %s：%v\n", p.ID, err)
					continue
				}
				atomic.AddInt64(&totalBytes, size)
				n := atomic.AddInt32(&done, 1)
				if n%25 == 0 || n == int32(len(todo)) {
					mu.Lock()
					fmt.Printf("已完成 %d/%d 个 SDK 支持包（当前累计 %.1f MB）\n", n, len(todo), float64(atomic.LoadInt64(&totalBytes))/(1<<20))
					mu.Unlock()
				}
			}
		}()
	}
	for _, p := range todo {
		if selected != nil && len(selected) > 0 && !selected[p.ID] {
			continue
		}
		jobs <- p
		started++
	}
	close(jobs)
	wg.Wait()
	_ = started
	coreSize, hasCore, err := buildCMSISCoreZip(filepath.Join(outDir, "packs", "cmsis-core.zip"), packs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成 CMSIS Core 备用包失败：%v\n", err)
		atomic.AddInt32(&failed, 1)
	} else if hasCore {
		fmt.Printf("CMSIS Core 备用包：%.2f MB\n", float64(coreSize)/(1<<20))
	}
	if failed > 0 {
		fmt.Fprintf(os.Stderr, "有 %d 个支持包失败\n", failed)
		os.Exit(1)
	}
	fmt.Printf("完成：%d 个支持包，输出目录 %s\n", len(todo), outDir)
}

func mustSize(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return st.Size()
}
