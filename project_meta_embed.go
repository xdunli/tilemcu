package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
)

const (
	projectMetaBegin = "/*@tilemcu-project-meta:v1"
	projectMetaEnd   = "@tilemcu-project-meta-end@*/"
)

// projectMetaEnvelope is embedded into exported C sources so importing only
// C/H files (without project.tilemcu.json) still restores the complete visual
// block graph losslessly. The comment is ignored by C compilers.
type projectMetaEnvelope struct {
	Format  string   `json:"format"`
	Version int      `json:"version"`
	Project *Project `json:"project"`
}

func projectForEmbeddedMeta(p *Project) *Project {
	if p == nil {
		return nil
	}
	cp := p.DeepCopy()
	// Keep only the editable visual project; imported file snapshots, AI chat
	// transcripts and timeline history would bloat generated C sources.
	cp.ImportedFrom = ""
	cp.ImportedFiles = nil
	cp.ImportedBin = nil
	cp.ImportedRaw = nil
	cp.ImportedEncoding = nil
	cp.PreserveSourceTree = false
	cp.ImportedFiles = nil
	cp.ImportedBin = nil
	cp.ExtraSources = nil
	cp.ImportNotes = nil
	cp.ExportDir = ""
	cp.AIChat = nil
	cp.AIChatFlow = nil
	cp.History = nil
	return cp
}

// encodeProjectMetaComment serializes the visual project into a compact
// gzip+base64 C comment block.
func encodeProjectMetaComment(p *Project) string {
	cp := projectForEmbeddedMeta(p)
	if cp == nil {
		return ""
	}
	raw, err := json.Marshal(projectMetaEnvelope{Format: "tilemcu-embedded-project", Version: 1, Project: cp})
	if err != nil {
		return ""
	}
	var gz bytes.Buffer
	zw, err := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	if err != nil {
		return ""
	}
	if _, err := zw.Write(raw); err != nil {
		return ""
	}
	if err := zw.Close(); err != nil {
		return ""
	}
	b64 := base64.StdEncoding.EncodeToString(gz.Bytes())
	var b strings.Builder
	b.WriteString(projectMetaBegin + "\n")
	for len(b64) > 100 {
		b.WriteString(b64[:100] + "\n")
		b64 = b64[100:]
	}
	if b64 != "" {
		b.WriteString(b64 + "\n")
	}
	b.WriteString(projectMetaEnd)
	return b.String()
}

func decodeProjectMetaComment(text string) (*Project, error) {
	start := strings.Index(text, projectMetaBegin)
	if start < 0 {
		return nil, nil
	}
	rest := text[start+len(projectMetaBegin):]
	end := strings.Index(rest, projectMetaEnd)
	if end < 0 {
		return nil, nil
	}
	b64 := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		}
		return r
	}, rest[:end])
	rawGz, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(rawGz))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	var env projectMetaEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Project == nil || env.Format != "tilemcu-embedded-project" {
		return nil, nil
	}
	p := env.Project
	p.NormalizeForChip()
	p.EnsureSettings()
	p.PreserveSourceTree = false
	p.ImportedFrom = ""
	p.ImportedFiles = nil
	p.ImportedBin = nil
	p.ImportedRaw = nil
	p.ImportedEncoding = nil
	p.ExtraSources = nil
	p.AIChat = nil
	p.AIChatFlow = nil
	p.History = nil
	if p.Routines == nil {
		p.Routines = []*Routine{}
	}
	EnsureProjectHistory(p)
	return p, nil
}

// attachEmbeddedProjectMeta inserts the restore comment into generated
// blocks.c (falling back to main.c) right before export/archiving. Compile
// previews and build artifacts keep the raw generated files untouched.
func attachEmbeddedProjectMeta(p *Project, gen *GeneratedProject) {
	if p == nil || gen == nil {
		return
	}
	// Imported source-tree projects already carry their original files and
	// project.tilemcu.json; embedding their imported bodies again would bloat
	// blocks.c and duplicate vendor source.
	if p.PreserveSourceTree || p.ImportedFrom != "" || len(p.ImportedFiles) > 0 || len(p.ImportedBin) > 0 {
		return
	}
	comment := encodeProjectMetaComment(p)
	if comment == "" {
		return
	}
	target := -1
	for i := range gen.Files {
		if gen.Files[i].Path == "Core/Src/blocks.c" {
			target = i
			break
		}
	}
	if target < 0 {
		for i := range gen.Files {
			if gen.Files[i].Path == "Core/Src/main.c" {
				target = i
				break
			}
		}
	}
	if target < 0 {
		return
	}
	if strings.Contains(gen.Files[target].Content, projectMetaBegin) {
		return
	}
	gen.Files[target].Content = comment + "\n\n" + gen.Files[target].Content
}

func findEmbeddedProjectMetaInMap(files map[string][]byte) (*Project, string, error) {
	for _, name := range []string{"Core/Src/blocks.c", "TileMCU/Core/Src/blocks.c", "Core/Src/main.c", "TileMCU/Core/Src/main.c"} {
		if data, ok := files[name]; ok {
			if p, err := decodeProjectMetaComment(string(data)); p != nil || err != nil {
				return p, name, err
			}
		}
	}
	for path, data := range files {
		low := strings.ToLower(path)
		if !strings.HasSuffix(low, ".c") && !strings.HasSuffix(low, ".h") {
			continue
		}
		if p, err := decodeProjectMetaComment(string(data)); p != nil || err != nil {
			return p, path, err
		}
	}
	return nil, "", nil
}

func findEmbeddedProjectMetaInTexts(files map[string]string) (*Project, string, error) {
	byPath := make(map[string][]byte, len(files))
	for p, s := range files {
		if strings.Contains(s, projectMetaBegin) {
			byPath[p] = []byte(s)
		}
	}
	if len(byPath) == 0 {
		return nil, "", nil
	}
	return findEmbeddedProjectMetaInMap(byPath)
}
