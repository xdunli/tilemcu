package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type chipCatalogPayload struct {
	Vendor string `json:"vendor"`
	STM32  string `json:"stm32"`
}

type chunkSpec struct {
	name string
	data []byte
}

func gzipBytes(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(data); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func marshalJSONString(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// marshalOrderedStringMap keeps keys sorted so unchanged sources produce
// byte-identical chunks across builds.
func marshalOrderedStringMap(m map[string]string) ([]byte, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ordered := make(map[string]string, len(keys))
	for _, k := range keys {
		ordered[k] = m[k]
	}
	return marshalJSONString(ordered)
}

func main() {
	root := flag.String("root", ".", "TileMCU repository root")
	outDir := flag.String("out", "", "output directory (default <root>/web/chunks)")
	flag.Parse()
	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fatal(err)
	}
	if strings.TrimSpace(*outDir) == "" {
		*outDir = filepath.Join(absRoot, "web", "chunks")
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal(err)
	}

	vendor, err := os.ReadFile(filepath.Join(absRoot, "assets", "chips-vendor.tsv"))
	if err != nil {
		fatal(err)
	}
	stm32, err := os.ReadFile(filepath.Join(absRoot, "assets", "chips-stm32.tsv"))
	if err != nil {
		fatal(err)
	}
	catalogJSON, err := marshalJSONString(chipCatalogPayload{Vendor: string(vendor), STM32: string(stm32)})
	if err != nil {
		fatal(err)
	}

	templatesRoot := filepath.Join(absRoot, "templates")
	templates := map[string]string{}
	splF1Templates := map[string]string{}
	err = filepath.WalkDir(templatesRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(absRoot, p)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		// STM32F10x StdPeriph is only used by imported legacy SPL F1 projects;
		// keep it out of the core BSP/FreeRTOS chunk fetched for every export.
		if strings.HasPrefix(slashRel, "templates/spl_f1/") {
			splF1Templates[slashRel] = string(raw)
			return nil
		}
		templates[slashRel] = string(raw)
		return nil
	})
	if err != nil {
		fatal(err)
	}
	if len(splF1Templates) == 0 {
		fatal(fmt.Errorf("templates/spl_f1 中没有可打包的 STM32F1 标准外设库文件"))
	}
	templatesJSON, err := marshalOrderedStringMap(templates)
	if err != nil {
		fatal(err)
	}
	splF1JSON, err := marshalOrderedStringMap(splF1Templates)
	if err != nil {
		fatal(err)
	}

	hzk, err := os.ReadFile(filepath.Join(absRoot, "assets", "hzk16.bin"))
	if err != nil {
		fatal(err)
	}

	chunks := []chunkSpec{
		{name: "chip_catalog.json.gz", data: catalogJSON},
		{name: "templates.json.gz", data: templatesJSON},
		{name: "spl_f1.json.gz", data: splF1JSON},
		{name: "hzk16.bin.gz", data: hzk},
	}
	for _, kind := range []string{"ai_prompts", "codegen_templates", "codegen_extras", "project_templates", "drivers", "core_catalog"} {
		raw, err := os.ReadFile(filepath.Join(absRoot, "assets", "lazy", kind+".json"))
		if err != nil {
			fatal(err)
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(raw, &payload); err != nil {
			fatal(fmt.Errorf("解析 assets/lazy/%s.json 失败：%w", kind, err))
		}
		if len(payload) == 0 {
			fatal(fmt.Errorf("assets/lazy/%s.json 内容为空", kind))
		}
		compact, err := marshalJSONString(payload)
		if err != nil {
			fatal(err)
		}
		chunks = append(chunks, chunkSpec{name: kind + ".json.gz", data: compact})
	}
	// gap_parts is a bare []PartSpec array (the 7500-row real-device catalog),
	// not a keyed map, so it is compacted separately. Kept out of core_catalog
	// so the always-prefetched core chunk stays small; the browser fetches it
	// on demand for parts/component search.
	{
		raw, err := os.ReadFile(filepath.Join(absRoot, "assets", "lazy", "gap_parts.json"))
		if err != nil {
			fatal(err)
		}
		var parts []any
		if err := json.Unmarshal(raw, &parts); err != nil {
			fatal(fmt.Errorf("解析 assets/lazy/gap_parts.json 失败：%w", err))
		}
		if len(parts) == 0 {
			fatal(fmt.Errorf("assets/lazy/gap_parts.json 内容为空"))
		}
		compact, err := marshalJSONString(parts)
		if err != nil {
			fatal(err)
		}
		chunks = append(chunks, chunkSpec{name: "gap_parts.json.gz", data: compact})
	}
	// gap_parts_v2 is the second 9,000-row real-device catalog, kept separate
	// from gap_parts so the legacy 7,500-row chunk and parity checks stay stable.
	{
		raw, err := os.ReadFile(filepath.Join(absRoot, "assets", "lazy", "gap_parts_v2.json"))
		if err != nil {
			fatal(err)
		}
		var parts []any
		if err := json.Unmarshal(raw, &parts); err != nil {
			fatal(fmt.Errorf("解析 assets/lazy/gap_parts_v2.json 失败：%w", err))
		}
		if len(parts) == 0 {
			fatal(fmt.Errorf("assets/lazy/gap_parts_v2.json 内容为空"))
		}
		compact, err := marshalJSONString(parts)
		if err != nil {
			fatal(err)
		}
		chunks = append(chunks, chunkSpec{name: "gap_parts_v2.json.gz", data: compact})
	}

	// gap_parts_v3 is the third 12,060-row real-device catalog, kept separate
	// from gap_parts / gap_parts_v2 so legacy chunk sizes stay stable.
	{
		raw, err := os.ReadFile(filepath.Join(absRoot, "assets", "lazy", "gap_parts_v3.json"))
		if err != nil {
			fatal(err)
		}
		var parts []any
		if err := json.Unmarshal(raw, &parts); err != nil {
			fatal(fmt.Errorf("解析 assets/lazy/gap_parts_v3.json 失败：%w", err))
		}
		if len(parts) == 0 {
			fatal(fmt.Errorf("assets/lazy/gap_parts_v3.json 内容为空"))
		}
		compact, err := marshalJSONString(parts)
		if err != nil {
			fatal(err)
		}
		chunks = append(chunks, chunkSpec{name: "gap_parts_v3.json.gz", data: compact})
	}
	// gap_parts_v4 is the fourth 10,309-row real-device catalog (N_EXPANSION_V4).
	{
		raw, err := os.ReadFile(filepath.Join(absRoot, "assets", "lazy", "gap_parts_v4.json"))
		if err != nil {
			fatal(err)
		}
		var parts []any
		if err := json.Unmarshal(raw, &parts); err != nil {
			fatal(fmt.Errorf("解析 assets/lazy/gap_parts_v4.json 失败：%w", err))
		}
		if len(parts) == 0 {
			fatal(fmt.Errorf("assets/lazy/gap_parts_v4.json 内容为空"))
		}
		compact, err := marshalJSONString(parts)
		if err != nil {
			fatal(err)
		}
		chunks = append(chunks, chunkSpec{name: "gap_parts_v4.json.gz", data: compact})
	}

	for _, c := range chunks {
		gz, err := gzipBytes(c.data)
		if err != nil {
			fatal(err)
		}
		if err := os.WriteFile(filepath.Join(*outDir, c.name), gz, 0o644); err != nil {
			fatal(err)
		}
		fmt.Printf("%-28s %8d B raw -> %8d B gz\n", c.name, len(c.data), len(gz))
	}
	fmt.Printf("asset chunks written to %s\n", *outDir)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
