//go:build !js

package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// folderLooksLikeEDAProject 快速判断文件夹是否包含嘉立创EDA / KiCad 原理图索引文件，
// 供通用导入入口（CLI import 等）在进入 Keil/C 源码扫描前自动分流到 EDA 导入管线。
// 只匹配原理图入口文件，避免把普通 Keil 工程里的零散 JSON 误判成 EDA 工程。
func folderLooksLikeEDAProject(root string) bool {
	root = strings.TrimSpace(root)
	info, err := os.Stat(root)
	if err != nil {
		return false
	}
	if !info.IsDir() {
		root = filepath.Dir(root)
	}
	found := false
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d == nil {
			return nil
		}
		if d.IsDir() {
			name := strings.ToLower(d.Name())
			if p != root && (name == ".git" || name == "node_modules" || name == ".vscode" || name == "dist" || name == "build") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".eprj3", ".eprj2", ".eprj", ".kicad_sch", ".kicad_pro":
			found = true
			return filepath.SkipAll
		case ".json":
			st, err := d.Info()
			if err != nil || st.Size() <= 0 || st.Size() > 24*1024*1024 {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err == nil && easyedaStdLooksLikeJSON(raw) {
				found = true
				return filepath.SkipAll
			}
		}
		return nil
	})
	return found
}

// isEDAProjectFile 判断单个文件是否属于可直接交给 EDA 导入管线入口文件。
func isEDAProjectFile(path string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".eprj3", ".eprj2", ".eprj", ".kicad_sch", ".kicad_pro":
		return true
	default:
		return false
	}
}

func collectJLCEDAProjectFiles(root string) (string, []ImportInput, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", nil, errors.New("未选择 EDA 工程文件夹")
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		root = filepath.Dir(root)
	}
	isEDAIndex := func(p, name string) bool {
		ext := strings.ToLower(filepath.Ext(name))
		if ext == ".json" {
			info, err := os.Stat(p)
			if err != nil || info.Size() <= 0 || info.Size() > 24*1024*1024 {
				return false
			}
			raw, err := os.ReadFile(p)
			return err == nil && easyedaStdLooksLikeJSON(raw)
		}
		return ext == ".eprj3" || ext == ".kicad_sch" || ext == ".kicad_pro"
	}
	hasRootIndex := false
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", nil, err
	}
	var childCandidates []string
	for _, e := range entries {
		if e.IsDir() {
			sub, _ := os.ReadDir(filepath.Join(root, e.Name()))
			for _, se := range sub {
				if !se.IsDir() && isEDAIndex(filepath.Join(root, e.Name(), se.Name()), se.Name()) {
					childCandidates = append(childCandidates, filepath.Join(root, e.Name()))
					break
				}
			}
			continue
		}
		if isEDAIndex(filepath.Join(root, e.Name()), e.Name()) {
			hasRootIndex = true
		}
	}
	if !hasRootIndex && len(childCandidates) == 1 {
		root = childCandidates[0]
	}
	files := make([]ImportInput, 0, 64)
	total := int64(0)
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d == nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".eprj3", ".eprj2", ".eprj", ".esch2", ".epcb2", ".epan2", ".json", ".md",
			".kicad_sch", ".kicad_pro", ".kicad_pcb", ".kicad_sym", ".sch":
		default:
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 24*1024*1024 {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		total += int64(len(raw))
		if total > 128*1024*1024 {
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			rel = d.Name()
		}
		files = append(files, ImportInput{Path: filepath.ToSlash(rel), Data: raw})
		return nil
	})
	if len(files) == 0 {
		return "", nil, errors.New("文件夹中没有可解析的嘉立创EDA / KiCad 工程文件（支持 .eprj3、标准版 JSON、.kicad_sch/.kicad_pro/.kicad_pcb）")
	}
	return filepath.Base(root), files, nil
}

func ImportJLCEDAProjectFromFolder(root string) (*Project, *ImportReport, error) {
	name, files, err := collectJLCEDAProjectFiles(root)
	if err != nil {
		return nil, nil, err
	}
	return ImportJLCEDAProjectFromFiles(name, files)
}

// ImportEDAProjectFromFolder 自动识别嘉立创EDA专业版 .eprj3、标准版 JSON 或 KiCad .kicad_sch 工程文件夹。
func ImportEDAProjectFromFolder(root string) (*Project, *ImportReport, error) {
	name, files, err := collectJLCEDAProjectFiles(root)
	if err != nil {
		return nil, nil, err
	}
	return ImportEDAProjectFromFiles(name, files)
}

// LoadEDAProjectFromFolder 解析工程文件夹并返回统一中间模型、积木工程和导入报告。
func LoadEDAProjectFromFolder(root string) (*JLCEDAProject, *Project, *ImportReport, error) {
	name, files, err := collectJLCEDAProjectFiles(root)
	if err != nil {
		return nil, nil, nil, err
	}
	doc, err := extractEDAFromFiles(name, files)
	if err != nil {
		return nil, nil, nil, err
	}
	proj, report := jlcBuildProjectFromEDA(doc)
	return doc, proj, report, nil
}

// LoadJLCEDAProjectFromFolder 解析工程文件夹并同时返回解析文档、积木工程和导入报告，
// 供迁移分析器与界面共用。
func LoadJLCEDAProjectFromFolder(root string) (*JLCEDAProject, *Project, *ImportReport, error) {
	name, files, err := collectJLCEDAProjectFiles(root)
	if err != nil {
		return nil, nil, nil, err
	}
	doc, err := extractJLCEDAFromFiles(name, files)
	if err != nil {
		return nil, nil, nil, err
	}
	proj, report := jlcBuildProjectFromEDA(doc)
	return doc, proj, report, nil
}

// importJLCEDAProjectFromPicked 在桌面构建中直接复用共享解析器。
func importJLCEDAProjectFromPicked(displayName string, files []ImportInput) (*Project, *ImportReport, error) {
	return ImportJLCEDAProjectFromFiles(displayName, files)
}
