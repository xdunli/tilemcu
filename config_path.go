package main

import (
	"os"
	"path/filepath"
	"strings"
)

// tileMCUConfigDir returns the per-user folder used for TileMCU's small local
// state files (chip usage history, crash-recovery autosave, etc). Tests and
// portable runs can point TILEMCU_CONFIG_DIR elsewhere.
func tileMCUConfigDir() string {
	if custom := strings.TrimSpace(os.Getenv("TILEMCU_CONFIG_DIR")); custom != "" {
		return custom
	}
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "TileMCU")
}
