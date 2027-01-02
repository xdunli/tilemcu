//go:build !js

package app

import (
	"embed"
	"io/fs"
	"strings"
)

// Desktop builds keep the Remix Icon subset inside the binary: offline, instant,
// and no chunk fetch can fail at runtime. icons_test.go reads remixIconFS to
// verify every embedded SVG parses and covers the UI.
//
//go:embed assets/icons/remix/*.svg
var remixIconFS embed.FS

func remixIconAvailableNames() []string {
	entries, err := fs.ReadDir(remixIconFS, remixIconDir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".svg") {
			continue
		}
		names = append(names, strings.TrimSuffix(entry.Name(), ".svg"))
	}
	return names
}

func remixIconSource(name string) ([]byte, bool) {
	data, err := remixIconFS.ReadFile(remixIconDir + "/" + name + ".svg")
	if err != nil {
		return nil, false
	}
	return data, true
}
