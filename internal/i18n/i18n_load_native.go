//go:build !js

package i18n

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
	addFrom := func(start string) {
		start = strings.TrimSpace(start)
		if start == "" {
			return
		}
		if abs, err := filepath.Abs(start); err == nil {
			start = abs
		}
		dir := filepath.Clean(start)
		for depth := 0; depth < 12; depth++ {
			add(filepath.Join(dir, "i18n"))
			add(filepath.Join(dir, "web", "i18n"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		addFrom(filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		addFrom(wd)
	}
	return dirs
}

func LoadLocaleBundleExternal(locale string) (*LocaleBundle, error) {
	canonical := NormalizeLocale(locale)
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
		return LoadLocaleBundleFromBytes(canonical, raw)
	}
	return nil, fmt.Errorf("找不到语言文件 %s（已查找：%s）", name, strings.Join(tried, "、"))
}
