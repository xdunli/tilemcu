//go:build !js

package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func collectJLCEDAProjectFiles(root string) (string, []ImportInput, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", nil, errors.New("未选择嘉立创EDA工程文件夹")
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		root = filepath.Dir(root)
	}
	hasRootEPRJ3 := false
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", nil, err
	}
	var childCandidates []string
	for _, e := range entries {
		if e.IsDir() {
			sub, _ := os.ReadDir(filepath.Join(root, e.Name()))
			for _, se := range sub {
				if !se.IsDir() && strings.EqualFold(filepath.Ext(se.Name()), ".eprj3") {
					childCandidates = append(childCandidates, filepath.Join(root, e.Name()))
					break
				}
			}
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".eprj3") {
			hasRootEPRJ3 = true
		}
	}
	if !hasRootEPRJ3 && len(childCandidates) == 1 {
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
		case ".eprj3", ".eprj2", ".eprj", ".esch2", ".epcb2", ".epan2", ".json", ".md":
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
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			rel = d.Name()
		}
		files = append(files, ImportInput{Path: filepath.ToSlash(rel), Data: raw})
		return nil
	})
	if len(files) == 0 {
		return "", nil, errors.New("文件夹中没有可解析的嘉立创EDA工程文件")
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
