package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ExportArchive is a self-contained ZIP of an exported project, used by the
// browser build where writing to a local folder is not available.
type ExportArchive struct {
	Filename string
	Data     []byte
	Result   *ExportResult
}

func exportedImportedSource(work *Project, rel, content string) []byte {
	data := []byte(content)
	if work.ImportedEncoding[rel] != "gbk" {
		return data
	}
	exact := false
	// Unmodified legacy files are written back byte-for-byte so non-standard
	// CP936 bytes survive the import/export round trip.
	if rawB64 := work.ImportedRaw[rel]; rawB64 != "" {
		if raw, derr := base64.StdEncoding.DecodeString(rawB64); derr == nil {
			if decoded, derr2 := simplifiedchinese.GBK.NewDecoder().Bytes(raw); derr2 == nil && string(decoded) == content {
				data = raw
				exact = true
			}
		}
	}
	if exact {
		return data
	}
	if enc, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(content)); err == nil {
		return enc
	}
	return encodeGBKBestEffort(content)
}

// BuildExportArchive generates the same project tree as ExportProject and
// packs it into a ZIP archive for browser download.
func BuildExportArchive(p *Project) (*ExportArchive, error) {
	if p == nil {
		return nil, errors.New("没有可导出的工程")
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	target := EffectiveExportTarget(work)
	if target == "" {
		return nil, exportErrNoTarget()
	}
	work.Settings.TargetPlatform = target
	gen := GenerateProjectForTarget(work)
	imported := projectedImported(work)
	prefix := ""
	if imported {
		prefix = "TileMCU/"
	}
	res := &ExportResult{
		Dest:     safeFileName(work.Name) + "-" + target + ".zip",
		Target:   target,
		Prefix:   prefix,
		Warnings: gen.Warnings,
		Routines: gen.Routines,
		Blocks:   gen.Blocks,
		UsedMods: gen.UsedMods,
	}

	files := map[string][]byte{}
	order := []string{}
	addFile := func(rel string, data []byte) {
		clean, ok := safeRelPath(rel)
		if !ok {
			res.Warnings = append(res.Warnings, "跳过不安全的路径："+rel)
			return
		}
		if _, exists := files[clean]; !exists {
			order = append(order, clean)
		}
		files[clean] = data
		res.Bytes += len(data)
	}

	// 1) Preserve every original text/binary source file for imported projects.
	if imported {
		for rel, content := range work.ImportedFiles {
			addFile(rel, exportedImportedSource(work, rel, content))
			res.Preserved++
		}
		for rel, b64 := range work.ImportedBin {
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				res.Warnings = append(res.Warnings, "跳过损坏的 Base64 原始文件："+rel)
				continue
			}
			addFile(rel, raw)
			res.Preserved++
		}
	}
	// Manually added / edited source files are exported in both modes.
	for rel, content := range work.ExtraSources {
		addFile(rel, []byte(content))
	}

	// 2) Generated project files.
	for _, gf := range gen.Files {
		content := gf.Content
		if imported && gf.Path == "README.md" && len(work.ImportNotes) > 0 {
			content += "\n## 原工程导入记录\n\n"
			for _, note := range work.ImportNotes {
				content += "- " + note + "\n"
			}
			content += "\n> 原工程源码已按原目录结构保留在本导出目录的根目录下；上方的 TileMCU/ 是识别拆分后的可视化重构工程。\n"
		}
		addFile(prefix+gf.Path, []byte(content))
	}

	// 3) Editable TileMCU project document.
	if rawJSON, err := json.MarshalIndent(work, "", "  "); err == nil {
		addFile(prefix+"project.tilemcu.json", rawJSON)
	} else {
		res.Warnings = append(res.Warnings, "项目 JSON 序列化失败："+err.Error())
	}

	// Deterministic archive order.
	seen := map[string]bool{}
	finalOrder := make([]string, 0, len(order))
	for _, f := range order {
		if !seen[f] {
			seen[f] = true
			finalOrder = append(finalOrder, f)
		}
	}
	res.Files = append(res.Files, finalOrder...)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	now := time.Now()
	for _, rel := range finalOrder {
		hdr := &zip.FileHeader{Name: path.Clean(rel), Method: zip.Deflate, Modified: now}
		hdr.SetMode(0o644)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(files[rel]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return &ExportArchive{
		Filename: safeFileName(work.Name) + "-" + target + ".zip",
		Data:     buf.Bytes(),
		Result:   res,
	}, nil
}
