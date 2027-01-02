package app

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func sampleRemoteConfig() CloudAppConfig {
	return CloudAppConfig{
		Revision:            3,
		UpdatedAt:           "2026-12-30T01:00:00.000Z",
		PollIntervalMinutes: 15,
		Update: &CloudUpdateInfo{
			Enabled:       true,
			Available:     true,
			LatestVersion: "0.2.0",
			Title:         "TileMCU 0.2.0 更新",
			ReleaseNotes:  "新增云控公告\n修复若干问题",
			DownloadURL:   "https://www.tilemcu.com/TileMCU-Setup.exe",
			Force:         false,
		},
		Announcements: []CloudAnnouncement{
			{
				ID:        "ann-1",
				Title:     "普通公告",
				Content:   "欢迎使用新版",
				Level:     "info",
				Force:     false,
				UpdatedAt: "2026-12-30T00:00:00.000Z",
			},
			{
				ID:        "ann-2",
				Title:     "强制公告",
				Content:   "请查看重要说明",
				Level:     "important",
				Force:     true,
				UpdatedAt: "2026-12-30T00:00:00.000Z",
			},
		},
		Legal: CloudLegalInfo{
			RequireAgreement: true,
			Agreement: CloudLegalDoc{
				Title:     "TileMCU 用户协议",
				Version:   "2027-01-01",
				UpdatedAt: "2026-12-30T00:00:00.000Z",
				Content:   "云端协议正文",
			},
			Privacy: CloudLegalDoc{
				Title:     "TileMCU 隐私政策",
				Version:   "2027-01-01",
				UpdatedAt: "2026-12-30T00:00:00.000Z",
				Content:   "云端隐私正文",
			},
		},
		About: CloudAboutInfo{
			Title:       "TileMCU",
			Description: "云端简介",
			Copyright:   "Copyright (C) 2026 Xdunli · GNU Affero General Public License v3.0 (AGPL-3.0)",
			License:     "AGPL-3.0",
			Links:       []CloudAboutLink{{Label: "官方网站", URL: "https://tilemcu.com"}},
			Contacts: []CloudAboutContact{
				{Title: "QQ 交流群", Text: "欢迎加入", GroupNumber: "123456789", LinkLabel: "加群", LinkURL: "https://example.com/qq"},
			},
		},
	}
}

func TestFetchRemoteAppConfigParsesEnvelope(t *testing.T) {
	t.Setenv("TILEMCU_API_BASE", "http://api.test")
	orig := cloudHTTPRequestFunc
	t.Cleanup(func() { cloudHTTPRequestFunc = orig })

	var gotURL string
	cloudHTTPRequestFunc = func(method, fullURL, token string, body []byte) (int, []byte, error) {
		gotURL = fullURL
		payload, _ := json.Marshal(map[string]any{"ok": true, "config": sampleRemoteConfig()})
		return 200, payload, nil
	}
	cfg, err := fetchRemoteAppConfig()
	if err != nil {
		t.Fatalf("fetch remote config: %v", err)
	}
	u, err := url.Parse(gotURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if u.Path != "/api/app/config" || u.Query().Get("platform") != "desktop" || u.Query().Get("version") != appVersion {
		t.Fatalf("config request URL = %s", gotURL)
	}
	if cfg.Revision != 3 || cfg.Update == nil || cfg.Update.LatestVersion != "0.2.0" {
		t.Fatalf("parsed config = %+v", cfg)
	}
	if cfg.Legal.Agreement.Version != "2027-01-01" || len(cfg.Announcements) != 2 || len(cfg.About.Contacts) != 1 {
		t.Fatalf("parsed config details = %+v", cfg)
	}
}

func TestRemoteConfigCacheAndStartupFlow(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	cfg := sampleRemoteConfig()

	a.applyRemoteConfig(cfg, true)
	if !a.remote.loaded || !a.remote.initialFetchDone {
		t.Fatal("remote config should be marked loaded after apply")
	}
	if !a.remote.updateDialogOpen || !a.remote.capsuleVisible || !a.remote.updatePrompted {
		t.Fatalf("startup update flags = dialog:%v capsule:%v prompted:%v", a.remote.updateDialogOpen, a.remote.capsuleVisible, a.remote.updatePrompted)
	}
	// 普通公告 + 强制公告都应在启动时进入弹窗队列（普通公告先出）。
	if a.remote.announcementCurrent == nil || a.remote.announcementCurrent.ID != "ann-1" {
		t.Fatalf("first announcement = %+v", a.remote.announcementCurrent)
	}
	a.dismissAnnouncement(*a.remote.announcementCurrent)
	if a.remote.announcementCurrent == nil || a.remote.announcementCurrent.ID != "ann-2" {
		t.Fatalf("second announcement = %+v", a.remote.announcementCurrent)
	}
	a.dismissAnnouncement(*a.remote.announcementCurrent)
	if a.remote.announcementCurrent != nil {
		t.Fatalf("announcement queue should be empty, got %+v", a.remote.announcementCurrent)
	}
	if !a.announcementIsAcked(cfg.Announcements[0]) {
		t.Fatal("normal announcement should be acked after dismiss")
	}

	// 非强制更新可关闭，胶囊继续保留；运行中再次拉到同一配置不重复弹窗。
	a.closeUpdateDialog()
	if a.remote.updateDialogOpen || !a.remote.capsuleVisible {
		t.Fatalf("after closing update dialog: open=%v capsule=%v", a.remote.updateDialogOpen, a.remote.capsuleVisible)
	}
	a.applyRemoteConfig(cfg, false)
	if a.remote.updateDialogOpen {
		t.Fatal("non-startup poll must not reopen update dialog automatically")
	}
	if !a.remote.capsuleVisible {
		t.Fatal("capsule should remain visible for runtime update notification")
	}
	// 强制更新不能通过关闭按钮/遮罩关闭。
	forced := cfg
	upd := *cfg.Update
	upd.Force = true
	forced.Update = &upd
	a.applyRemoteConfig(forced, false)
	a.remote.updateDialogOpen = true
	a.closeUpdateDialog()
	if !a.remote.updateDialogOpen {
		t.Fatal("forced update dialog must not close via closeUpdateDialog")
	}

	// 重新启动（模拟新 App）后，普通公告已读不再弹出，强制公告仍会再次弹出。
	a2 := newApp()
	a2.dismissModeHint()
	if !a2.announcementIsAcked(cfg.Announcements[0]) {
		t.Fatal("ack should persist across restart")
	}
	a2.applyRemoteConfig(cfg, true)
	if a2.remote.announcementCurrent == nil || a2.remote.announcementCurrent.ID != "ann-2" {
		t.Fatalf("force announcement should still show on next startup, got %+v", a2.remote.announcementCurrent)
	}
	// 缓存应恢复协议与关于页数据，供离线使用。
	if a2.remoteLegalDoc("agreement").Content != "云端协议正文" || a2.remoteAboutInfo().Description != "云端简介" {
		t.Fatalf("cache not restored: legal=%q about=%q", a2.remoteLegalDoc("agreement").Content, a2.remoteAboutInfo().Description)
	}
	if a2.remoteAgreementVersion() != "2027-01-01" {
		t.Fatalf("agreement version = %q", a2.remoteAgreementVersion())
	}
}

func TestRegisterRequiresAgreementBeforeRequest(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.openAuthDialog("register")
	a.cloud.authEmail = "newuser@example.com"
	a.cloud.authPassword = "Passw0rd!123"
	a.cloud.authAgreed = false
	a.submitAuth()
	if a.cloud.authBusy {
		t.Fatal("submitAuth should not start network request without agreement")
	}
	if !strings.Contains(a.cloud.authError, "同意") {
		t.Fatalf("auth error = %q", a.cloud.authError)
	}
}

func TestRegisterDialogRendersAgreementControls(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.openAuthDialog("register")
	tt := ui.NewTester(a.view, 1280, 900)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"我已阅读并同意", "《用户协议》", "《隐私政策》"} {
		if !strings.Contains(texts, want) {
			t.Errorf("register dialog missing %q", want)
		}
	}
}

func TestInviteLinkPrefillsAndLocksInviteCode(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.openAuthDialogForInvite("ab12cd")
	if !a.cloud.authInviteLocked || a.cloud.authInviteCode != "AB12CD" {
		t.Fatalf("invite prefill/lock = %q locked=%v", a.cloud.authInviteCode, a.cloud.authInviteLocked)
	}
	a.switchAuthMode("login")
	a.switchAuthMode("register")
	if !a.cloud.authInviteLocked || a.cloud.authInviteCode != "AB12CD" {
		t.Fatalf("lock should persist across tab switches: code=%q locked=%v", a.cloud.authInviteCode, a.cloud.authInviteLocked)
	}
	tt := ui.NewTester(a.view, 1280, 900)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"AB12CD", "不可修改", "已通过邀请链接自动填入"} {
		if !strings.Contains(texts, want) {
			t.Errorf("locked invite field missing %q", want)
		}
	}
}

func TestRemoteAboutRespectsCloudClearedFields(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	cfg := sampleRemoteConfig()
	cfg.About.Description = ""
	cfg.About.Links = []CloudAboutLink{}
	cfg.About.Contacts = []CloudAboutContact{}
	a.applyRemoteConfig(cfg, false)
	about := a.remoteAboutInfo()
	if about.Description != "" {
		t.Fatalf("empty cloud description should not fall back, got %q", about.Description)
	}
	if len(about.Links) != 0 || len(about.Contacts) != 0 {
		t.Fatalf("cleared links/contacts should stay empty, got links=%v contacts=%v", about.Links, about.Contacts)
	}
	if about.Title != "TileMCU" || about.License != "AGPL-3.0" {
		t.Fatalf("title/license should still use cloud values: %+v", about)
	}
}

func TestRemoteExternalURLValidation(t *testing.T) {
	if normalizeRemoteExternalURL("javascript:alert(1)") != "" {
		t.Fatal("javascript URL must be rejected")
	}
	if normalizeRemoteExternalURL("data:text/html,hi") != "" {
		t.Fatal("data URL must be rejected")
	}
	if normalizeRemoteExternalURL("https://example.com/a") != "https://example.com/a" {
		t.Fatal("https URL should pass")
	}
	if normalizeRemoteExternalURL("mailto:a@example.com") == "" {
		t.Fatal("mailto URL should pass")
	}
	if remoteImageURLAllowed("file:///C:/x.png") != "" {
		t.Fatal("file image URL must be rejected")
	}
	if remotePollInterval(CloudAppConfig{PollIntervalMinutes: 1}) != 30*time.Minute {
		t.Fatal("poll interval should fall back to 30 minutes")
	}
}
