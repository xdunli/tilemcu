package main

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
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
	return buildExportArchive(p, true, ".zip", ExportOptions{})
}

// BuildExportArchiveWithOptions builds a ZIP archive including optional reports
// and migration packages selected by opts.
func BuildExportArchiveWithOptions(p *Project, opts ExportOptions) (*ExportArchive, error) {
	return buildExportArchive(p, true, ".zip", opts)
}

// BuildSourceArchive packs the source tree, target project files and the
// editable project document so the downloaded archive can be re-imported to
// restore the original visual blocks instead of falling back to plain C parsing.
func BuildSourceArchive(p *Project) (*ExportArchive, error) {
	return buildExportArchive(p, true, "-source.zip", ExportOptions{})
}

func buildExportArchive(p *Project, includeProjectDoc bool, suffix string, opts ExportOptions) (*ExportArchive, error) {
	work, target, err := prepareExportArchiveProject(p)
	if err != nil {
		return nil, err
	}
	gen := generateProjectForTargetForExport(work)
	attachEmbeddedProjectMeta(work, gen)
	return packExportArchive(work, gen, target, includeProjectDoc, suffix, opts)
}

// prepareExportArchiveProject validates the project and returns the working
// copy selected for the export target.
func prepareExportArchiveProject(p *Project) (*Project, string, error) {
	if p == nil {
		return nil, "", errors.New("没有可导出的工程")
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	target := EffectiveExportTarget(work)
	if target == "" {
		return nil, "", exportErrNoTarget()
	}
	if reason := exportTargetUnavailableReason(work, target); reason != "" {
		return nil, "", errors.New(reason)
	}
	work.Settings.TargetPlatform = target
	if err := ensureDesktopSDKForProject(work, nil); err != nil {
		return nil, "", err
	}
	return work, target, nil
}

// packExportArchive writes the already-generated project files, optional
// reports and editable project document into a ZIP archive.
func packExportArchive(work *Project, gen *GeneratedProject, target string, includeProjectDoc bool, suffix string, opts ExportOptions) (*ExportArchive, error) {
	imported := projectedImported(work)
	prefix := ""
	if imported {
		prefix = "TileMCU/"
	}
	extras, extraWarnings := buildExportExtras(work, opts, prefix)
	return packExportArchiveWithExtras(work, gen, target, includeProjectDoc, suffix, prefix, extras, extraWarnings)
}

// packExportArchiveWithExtras packs already-generated extras. The browser main
// module computes extras in the lazy codegen worker and passes them here, so
// the report/device-tree/migration generators never compile into tilemcu.wasm.
func packExportArchiveWithExtras(work *Project, gen *GeneratedProject, target string, includeProjectDoc bool, suffix string, prefix string, extras []ExportExtraFile, extraWarnings []string) (*ExportArchive, error) {
	imported := projectedImported(work)
	filename := safeFileName(work.Name) + "-" + target + suffix
	res := &ExportResult{
		Dest:     filename,
		Target:   target,
		Prefix:   prefix,
		Warnings: append(append([]string{}, gen.Warnings...), extraWarnings...),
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

	// 2.5) Optional pin/clock reports and migration packages.
	for _, ef := range extras {
		addFile(ef.Path, ef.Data)
	}

	// 3) Editable TileMCU project document, always included so any downloaded
	// archive can restore visual blocks on re-import.
	if includeProjectDoc {
		if rawJSON, err := json.MarshalIndent(work, "", "  "); err == nil {
			addFile(prefix+"project.tilemcu.json", rawJSON)
		} else {
			res.Warnings = append(res.Warnings, "项目 JSON 序列化失败："+err.Error())
		}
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

	data, err := writeZipArchive(finalOrder, files, time.Now())
	if err != nil {
		return nil, err
	}
	return &ExportArchive{
		Filename: filename,
		Data:     data,
		Result:   res,
	}, nil
}

// writeZipArchive writes a standard Deflate ZIP archive without pulling
// archive/zip into the browser main WASM. Entries are plain files with UTF-8
// names and 0644 permissions, matching the previous archive/zip output.
func writeZipArchive(order []string, files map[string][]byte, mod time.Time) ([]byte, error) {
	if len(order) > 0xFFFF {
		return nil, errors.New("导出文件数量超过 ZIP 上限")
	}
	dosTime, dosDate := zipDOSTime(mod)
	var out bytes.Buffer
	type entry struct {
		name             string
		method           uint16
		crc, csize, size uint32
		offset           uint32
	}
	entries := make([]entry, 0, len(order))
	for _, rel := range order {
		name := path.Clean(rel)
		raw := files[rel]
		var compressed bytes.Buffer
		zw, err := flate.NewWriter(&compressed, flate.DefaultCompression)
		if err != nil {
			return nil, err
		}
		if _, err := zw.Write(raw); err != nil {
			_ = zw.Close()
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		if compressed.Len() >= len(raw) {
			// Store incompressible entries as-is, just like archive/zip does.
			entries = append(entries, entry{name: name, method: 0, crc: crc32.ChecksumIEEE(raw), csize: uint32(len(raw)), size: uint32(len(raw)), offset: uint32(out.Len())})
			if err := writeZipLocalHeader(&out, name, 0, dosTime, dosDate, crc32.ChecksumIEEE(raw), uint32(len(raw)), uint32(len(raw))); err != nil {
				return nil, err
			}
			out.Write(raw)
			continue
		}
		crc := crc32.ChecksumIEEE(raw)
		offset := uint32(out.Len())
		if err := writeZipLocalHeader(&out, name, 8, dosTime, dosDate, crc, uint32(compressed.Len()), uint32(len(raw))); err != nil {
			return nil, err
		}
		out.Write(compressed.Bytes())
		entries = append(entries, entry{name: name, method: 8, crc: crc, csize: uint32(compressed.Len()), size: uint32(len(raw)), offset: offset})
	}
	cdStart := out.Len()
	for _, e := range entries {
		if err := binary.Write(&out, binary.LittleEndian, uint32(0x02014b50)); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, uint16(0x0314)); err != nil {
			return nil, err
		} // made by Unix, v2.0
		if err := binary.Write(&out, binary.LittleEndian, uint16(20)); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, uint16(0x0800)); err != nil {
			return nil, err
		} // UTF-8 names
		if err := binary.Write(&out, binary.LittleEndian, e.method); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, dosTime); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, dosDate); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, e.crc); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, e.csize); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, e.size); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, uint16(len(e.name))); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, uint16(0)); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, uint16(0)); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, uint16(0)); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, uint16(0)); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, uint32(0o100644)<<16); err != nil {
			return nil, err
		}
		if err := binary.Write(&out, binary.LittleEndian, e.offset); err != nil {
			return nil, err
		}
		out.WriteString(e.name)
	}
	cdSize := out.Len() - cdStart
	if err := binary.Write(&out, binary.LittleEndian, uint32(0x06054b50)); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint16(0)); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint16(0)); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint16(len(entries))); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint16(len(entries))); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint32(cdSize)); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint32(cdStart)); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint16(0)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func writeZipLocalHeader(out *bytes.Buffer, name string, method uint16, dosTime, dosDate uint16, crc, csize, size uint32) error {
	for _, v := range []any{
		uint32(0x04034b50), uint16(20), uint16(0x0800), method,
		dosTime, dosDate, crc, csize, size,
		uint16(len(name)), uint16(0),
	} {
		if err := binary.Write(out, binary.LittleEndian, v); err != nil {
			return err
		}
	}
	out.WriteString(name)
	return nil
}

func zipDOSTime(t time.Time) (uint16, uint16) {
	if t.IsZero() {
		t = time.Now()
	}
	y := t.Year()
	if y < 1980 {
		y = 1980
	}
	dosTime := uint16((t.Hour() << 11) | (t.Minute() << 5) | (t.Second() / 2))
	dosDate := uint16(((y - 1980) << 9) | (int(t.Month()) << 5) | t.Day())
	return dosTime, dosDate
}
