// Command resourcegen builds the desktop external resources directory used by
// the native TileMCU executable (resources/manifest.json, catalogs, chunks and
// templates). It is cross-platform so the Windows, macOS and Linux release
// scripts share the same resource layout.
package main

import (
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type resourcePair struct {
	src string
	dst string
}

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fatal(err)
	}
	resRoot := filepath.Join(absRoot, "resources")

	pairs := []resourcePair{
		{"assets/chips-vendor.tsv", "catalogs/chips-vendor.tsv.gz"},
		{"assets/chips-stm32.tsv", "catalogs/chips-stm32.tsv.gz"},
		{"assets/parts-gap.tsv", "catalogs/parts-gap.tsv.gz"},
		{"assets/parts-gap-v2.tsv", "catalogs/parts-gap-v2.tsv.gz"},
		{"assets/parts-gap-v3.tsv", "catalogs/parts-gap-v3.tsv.gz"},
		{"assets/lazy/gap_sensors.json", "catalogs/gap_sensors.json.gz"},
		{"assets/lazy/gap_sensors_v2.json", "catalogs/gap_sensors_v2.json.gz"},
		{"assets/lazy/gap_modules.json", "catalogs/gap_modules.json.gz"},
		{"assets/lazy/gap_modules_v2.json", "catalogs/gap_modules_v2.json.gz"},
		{"assets/lazy/gap_modules_v3.json", "catalogs/gap_modules_v3.json.gz"},
		{"assets/device_db.json", "catalogs/device_db.json.gz"},
		{"assets/hzk16.bin", "catalogs/hzk16.bin.gz"},
		{"assets/lazy/project_templates.json", "chunks/project_templates.json.gz"},
		{"assets/lazy/codegen_templates.json", "chunks/codegen_templates.json.gz"},
		{"assets/lazy/codegen_extras.json", "chunks/codegen_extras.json.gz"},
		{"assets/lazy/ai_prompts.json", "chunks/ai_prompts.json.gz"},
		{"assets/lazy/drivers.json", "chunks/drivers.json.gz"},
	}
	if _, err := os.Stat(filepath.Join(absRoot, "assets", "parts-gap-v4.tsv")); err == nil {
		pairs = append(pairs, resourcePair{"assets/parts-gap-v4.tsv", "catalogs/parts-gap-v4.tsv.gz"})
	}

	if err := os.MkdirAll(filepath.Join(resRoot, "catalogs"), 0o755); err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(resRoot, "chunks"), 0o755); err != nil {
		fatal(err)
	}

	for _, pair := range pairs {
		src := filepath.Join(absRoot, filepath.FromSlash(pair.src))
		dst := filepath.Join(resRoot, filepath.FromSlash(pair.dst))
		if _, err := os.Stat(src); err != nil {
			fatal(fmt.Errorf("缺少桌面资源源文件：%s: %w", src, err))
		}
		if err := gzipFile(src, dst); err != nil {
			fatal(err)
		}
	}

	templatesDst := filepath.Join(resRoot, "templates")
	if err := os.RemoveAll(templatesDst); err != nil {
		fatal(err)
	}
	if err := copyTree(filepath.Join(absRoot, "templates"), templatesDst); err != nil {
		fatal(err)
	}

	manifest := `{
  "format": "tilemcu-resources",
  "schemaVersion": 1,
  "layout": {
    "catalogs": "catalogs",
    "chunks": "chunks",
    "templates": "templates"
  }
}
`
	if err := os.WriteFile(filepath.Join(resRoot, "manifest.json"), []byte(manifest), 0o644); err != nil {
		fatal(err)
	}
}

func gzipFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if _, err := io.Copy(zw, in); err != nil {
		zw.Close()
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := zw.Close(); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
