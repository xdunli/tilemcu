package app

import (
	"bytes"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestInvitePosterLinkAndParse(t *testing.T) {
	if got := invitePosterLink(" ab12cd "); got != "https://go.tilemcu.com/?invite=AB12CD" {
		t.Fatalf("invitePosterLink = %q", got)
	}
	for _, raw := range []string{
		"https://go.tilemcu.com/?invite=ab12cd",
		"https://go.tilemcu.com?invite=AB12CD",
		"https://go.tilemcu.com/fr/?foo=1&invite=AB12CD",
		"https://go.tilemcu.com/#invite=AB12CD",
	} {
		if got := parseInviteCodeFromURL(raw); got != "AB12CD" {
			t.Fatalf("parseInviteCodeFromURL(%q) = %q, want AB12CD", raw, got)
		}
	}
	for _, raw := range []string{"", "https://go.tilemcu.com/", "https://go.tilemcu.com/?invite=abc", "https://go.tilemcu.com/?invite=AB12CDX"} {
		if got := parseInviteCodeFromURL(raw); got != "" {
			t.Fatalf("parseInviteCodeFromURL(%q) = %q, want empty", raw, got)
		}
	}
}

func TestRenderInvitePoster(t *testing.T) {
	img, raw, err := renderInvitePoster("ab12cd")
	if err != nil {
		t.Fatalf("renderInvitePoster: %v", err)
	}
	if got := img.Bounds().Size(); got.X != posterWidth || got.Y != posterHeight {
		t.Fatalf("poster size = %v, want %dx%d", got, posterWidth, posterHeight)
	}
	if posterWidth*4 != posterHeight*3 {
		t.Fatalf("poster aspect = %d:%d, want 3:4", posterWidth, posterHeight)
	}
	if got := invitePosterSizeLabel(); got != "1080×1440" {
		t.Fatalf("invitePosterSizeLabel = %q, want 1080×1440", got)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode poster PNG: %v", err)
	}
	if got := decoded.Bounds().Size(); got.X != posterWidth || got.Y != posterHeight {
		t.Fatalf("decoded size = %v", got)
	}
	_, other, err := renderInvitePoster("ZX98YU")
	if err != nil {
		t.Fatalf("render second poster: %v", err)
	}
	if bytes.Equal(raw, other) {
		t.Fatal("poster for a different invite code should differ (code tiles and QR payload)")
	}
	if out := os.Getenv("TILEMCU_POSTER_PREVIEW"); out != "" {
		if err := os.WriteFile(out, raw, 0o644); err != nil {
			t.Fatalf("write preview: %v", err)
		}
	}
}

func TestInvitePosterDialogUISmoke(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.cloud.hasSession = true
	a.cloud.invite = &CloudInviteInfo{Code: "AB12CD", RemainingUses: 5, MaxUses: 10, UsedCount: 5}
	a.showHome()
	a.openInvitePoster("AB12CD")
	st := &a.cloud.poster
	if !st.open || st.generating || st.err != "" || len(st.png) == 0 || st.preview == nil {
		t.Fatalf("poster state after open = open:%v generating:%v err:%q png:%d", st.open, st.generating, st.err, len(st.png))
	}
	tt := ui.NewTester(a.view, 1440, 760)
	previewRect, ok := tt.Find("邀请海报预览图")
	if !ok {
		t.Fatal("poster preview should expose a hit target")
	}
	px, py := previewRect.X+previewRect.W/2, previewRect.Y+previewRect.H/2
	tt.RightClickAt(px, py)
	tt.Frame()
	menu := tt.Menu()
	hasSave := false
	for _, label := range menu {
		if label == "保存 PNG 海报" {
			hasSave = true
			break
		}
	}
	if !hasSave {
		t.Fatalf("poster right-click menu = %v, want 保存 PNG 海报", menu)
	}
	tt.CloseMenu()

	tt.FingerDown(px, py)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !st.actionsOpen {
		t.Fatal("long press on poster preview should open the touch action sheet")
	}
	tt.FingerUp(px, py)
	tt.Frame()
	if !tt.HasText("保存 PNG 到本地…") || !tt.HasText("复制注册链接") {
		t.Fatalf("poster long-press sheet missing actions: %v", tt.Texts())
	}
	st.actionsOpen = false

	_ = ui.NewTester(a.view, 420, 860)
	a.openInvitePoster("ab12cd") // cache hit: no regeneration
	if len(a.cloud.poster.png) == 0 {
		t.Fatal("cached poster should stay available")
	}
}
