package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBrowserUnsupportedInfoCoversKinds(t *testing.T) {
	kinds := []string{
		browserUnsupportedCompile,
		browserUnsupportedFlash,
		browserUnsupportedBuildFlash,
		browserUnsupportedFirmwareDir,
		browserUnsupportedExportDir,
		browserUnsupportedVersions,
		browserUnsupportedSerial,
		"unknown-feature",
	}
	for _, kind := range kinds {
		info := browserUnsupportedInfoFor(kind)
		if strings.TrimSpace(info.Name) == "" || strings.TrimSpace(info.Summary) == "" || strings.TrimSpace(info.Hint) == "" {
			t.Fatalf("%q has incomplete dialog copy: %+v", kind, info)
		}
		if !hasRemixIcon(info.Icon) {
			t.Fatalf("%q maps to missing icon %q", kind, info.Icon)
		}
	}
	if !hasRemixIcon("global-line") || !hasRemixIcon("file-copy-line") || !hasRemixIcon("file-download-line") {
		t.Fatal("unified browser dialog references a missing icon")
	}
	if !strings.HasPrefix(tilemcuOfficialSiteURL, "https://") {
		t.Fatalf("official site URL should be HTTPS, got %q", tilemcuOfficialSiteURL)
	}
}

func TestBrowserUnsupportedDialogShowsDownloadGuide(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.openBrowserUnsupportedDialog(browserUnsupportedCompile)
	if !a.browserUnsupportedOpen || !a.anyModalOpen() {
		t.Fatal("opening the unified dialog should mark it open and block background shortcuts")
	}
	tt := ui.NewTester(a.view, 1440, 900)
	for _, want := range []string{
		"此功能需要桌面客户端",
		"网页版暂不支持「本地编译」",
		tilemcuOfficialSiteURL,
		"前往官网下载客户端",
		"复制网址",
	} {
		if !tt.HasText(want) {
			t.Fatalf("browser-unsupported dialog missing %q", want)
		}
	}

	a.browserUnsupportedOpen = false
	a.openBrowserUnsupportedDialog(browserUnsupportedSerial, "当前页面不是安全上下文")
	tt2 := ui.NewTester(a.view, 1440, 900)
	if !tt2.HasText("当前页面不是安全上下文") {
		t.Fatal("detail override should replace the default summary in the unified dialog")
	}
}
