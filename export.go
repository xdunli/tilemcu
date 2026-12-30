package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ExportResult describes a completed export.
type ExportResult struct {
	Dest      string
	Prefix    string
	Files     []string
	Warnings  []string
	Preserved int
	Bytes     int
	Routines  int
	Blocks    int
	UsedMods  []string
}

func safeRelPath(rel string) (string, bool) {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	if rel == "" {
		return "", false
	}
	if strings.HasPrefix(rel, "/") || strings.Contains(rel, ":") {
		return "", false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." || seg == "" || seg == "." {
			return "", false
		}
	}
	clean := pathpkg.Clean(rel)
	if clean == "." || strings.HasPrefix(clean, "../") || clean == ".." {
		return "", false
	}
	return clean, true
}

// ExportProject writes generated C sources, build scripts, project JSON and
// (for imported projects) every preserved original source file to dest.
func ExportProject(p *Project, dest string) (*ExportResult, error) {
	if p == nil {
		return nil, errors.New("没有可导出的工程")
	}
	dest = strings.TrimSpace(dest)
	if dest == "" {
		return nil, errors.New("导出目录为空")
	}
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(absDest); err == nil && !st.IsDir() {
		return nil, errors.New("导出路径不是文件夹：" + absDest)
	}
	if err := os.MkdirAll(absDest, 0o755); err != nil {
		return nil, err
	}

	gen := GenerateProject(p)
	imported := p.ImportedFrom != "" || len(p.ImportedFiles) > 0 || len(p.ImportedBin) > 0
	prefix := ""
	if imported {
		prefix = "TileMCU/"
	}

	res := &ExportResult{
		Dest:     absDest,
		Prefix:   prefix,
		Warnings: gen.Warnings,
		Routines: gen.Routines,
		Blocks:   gen.Blocks,
		UsedMods: gen.UsedMods,
	}

	written := map[string]bool{}
	writeOne := func(rel string, data []byte) {
		clean, ok := safeRelPath(rel)
		if !ok {
			return
		}
		full := filepath.Join(absDest, filepath.FromSlash(clean))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			res.Warnings = append(res.Warnings, "创建目录失败："+clean)
			return
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			res.Warnings = append(res.Warnings, "写入失败："+clean+" ("+err.Error()+")")
			return
		}
		written[clean] = true
		res.Files = append(res.Files, clean)
		res.Bytes += len(data)
	}

	// 1) Preserve every original text/binary source file for imported projects.
	if imported {
		for rel, content := range p.ImportedFiles {
			data := []byte(content)
			if p.ImportedEncoding[rel] == "gbk" {
				if enc, err := simplifiedchinese.GBK.NewEncoder().Bytes(data); err == nil {
					data = enc
				} else {
					res.Warnings = append(res.Warnings, "GBK 编码失败，已按 UTF-8 写出："+rel)
				}
			}
			writeOne(rel, data)
			res.Preserved++
		}
		for rel, b64 := range p.ImportedBin {
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				res.Warnings = append(res.Warnings, "跳过损坏的 Base64 原始文件："+rel)
				continue
			}
			writeOne(rel, raw)
			res.Preserved++
		}
	}
	// Manually added / edited source files are exported in both modes.
	for rel, content := range p.ExtraSources {
		writeOne(rel, []byte(content))
	}

	// 2) Write generated project files.
	for _, gf := range gen.Files {
		content := gf.Content
		if imported && gf.Path == "README.md" && len(p.ImportNotes) > 0 {
			content += "\n## 原工程导入记录\n\n"
			for _, note := range p.ImportNotes {
				content += "- " + note + "\n"
			}
			content += "\n> 原工程源码已按原目录结构保留在本导出目录的根目录下；上方的 TileMCU/ 是识别拆分后的可视化重构工程。\n"
		}
		writeOne(prefix+gf.Path, []byte(content))
	}

	// 3) Write the editable TileMCU project document so it can be re-imported.
	rawJSON, err := json.MarshalIndent(p, "", "  ")
	if err == nil {
		writeOne(prefix+"project.tilemcu.json", rawJSON)
	} else {
		res.Warnings = append(res.Warnings, "项目 JSON 序列化失败："+err.Error())
	}

	return res, nil
}