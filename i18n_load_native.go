//go:build !js

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// localeSearchDirs lists the external language-file locations checked by the
// desktop app. Language packs are intentionally loaded from disk at runtime,
// never embedded into the executable.
func localeSearchDirs() []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		key := strings.ToLower(filepath.Clean(dir))
		if seen[key] {
			return
		}
		seen[key] = true
		dirs = append(dirs, dir)
	}
	if env := strings.TrimSpace(os.Getenv("TILEMCU_I18N_DIR")); env != "" {
		add(env)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		add(filepath.Join(exeDir, "i18n"))
		add(filepath.Join(exeDir, "web", "i18n"))
	}
	if wd, err := os.Getwd(); err == nil {
		add(filepath.Join(wd, "i18n"))
		add(filepath.Join(wd, "web", "i18n"))
	}
	return dirs
}

func loadLocaleBundleExternal(locale string) (*localeBundle, error) {
	canonical := normalizeLocale(locale)
	if canonical == "" {
		return nil, fmt.Errorf("不支持的语言代码：%s", locale)
	}
	name := canonical + ".json"
	var tried []string
	for _, dir := range localeSearchDirs() {
		path := filepath.Join(dir, name)
		tried = append(tried, path)
		raw, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("读取语言文件失败：%s：%w", path, err)
		}
		return loadLocaleBundleFromBytes(canonical, raw)
	}
	return nil, fmt.Errorf("找不到语言文件 %s（已查找：%s）", name, strings.Join(tried, "、"))
}
