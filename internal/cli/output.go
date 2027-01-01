package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"strings"
)

// UsageError prints a consistent CLI argument error message and returns exit
// code 2.
func UsageError(stderr io.Writer, message, usage string) int {
	fmt.Fprintf(stderr, "参数错误：%s\n用法：%s\n", message, usage)
	return 2
}

// WriteJSON writes an indented JSON payload without HTML escaping.
func WriteJSON(w io.Writer, v interface{}) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// VersionInfo reports the CLI version and runtime build details. defaultVersion
// is used unless Go's build info carries a concrete module version.
func VersionInfo(defaultVersion string) map[string]string {
	version := defaultVersion
	revision := ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := strings.TrimSpace(bi.Main.Version); v != "" && v != "(devel)" && !strings.HasPrefix(v, "v0.0.0-") {
			version = v
		}
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				revision = s.Value
				if len(revision) > 7 {
					revision = revision[:7]
				}
			}
		}
	}
	return map[string]string{
		"version":  version,
		"revision": revision,
		"go":       runtime.Version(),
		"os":       runtime.GOOS,
		"arch":     runtime.GOARCH,
	}
}
