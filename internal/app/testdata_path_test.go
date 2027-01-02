package app

import (
	"os"
	"path/filepath"
	"strings"
)

// testDataPath resolves optional private test fixtures without hardcoding any
// developer machine path. Set TILEMCU_TESTDATA to a local fixture directory
// (for example a private gap-catalog checkout); otherwise ./testdata is used
// and tests that need missing fixtures skip cleanly.
func testDataPath(rel string) string {
	root := strings.TrimSpace(os.Getenv("TILEMCU_TESTDATA"))
	if root == "" {
		root = "testdata"
	}
	return filepath.Join(root, filepath.FromSlash(rel))
}
