package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalCloseShowsHomeInsteadOfRestoring(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "normal_close.tilemcu")
	p := NewProject("normal_close_project", "STM32F103C8T6")
	if _, _, err := SaveProjectFile(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}
	a := newApp()
	a.dismissModeHint()
	a.adoptProject(p, path, "opened", 1)
	a.markLastSessionClosedCleanly()

	rec, ok := loadLastSessionRecord()
	if !ok {
		t.Fatal("normal close should keep a last-session record marked normalClose")
	}
	if !rec.NormalClose {
		t.Fatal("normal close record should have normalClose=true")
	}

	b := newApp()
	b.dismissModeHint()
	if b.restoreStartupSession() {
		t.Fatal("a normally closed session must not restore the editor")
	}
	b.showHome()
	if !b.homeOpen {
		t.Fatal("after a normal close the next launch should enter the home guide")
	}
}

func TestNormalCloseOfUnsavedProjectIgnoresStaleDraft(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	p := NewProject("draft_only", "STM32F103C8T6")
	a.adoptProject(p, "", "new", 1)
	if err := a.writeAutoSaveDraft(projectDigest(p)); err != nil {
		t.Fatalf("write autosave draft: %v", err)
	}
	// 正常关闭一个尚未落盘的新工程：写入 normalClose 标记（即使没有路径）。
	a.markLastSessionClosedCleanly()
	rec, ok := loadLastSessionRecord()
	if !ok || !rec.NormalClose {
		t.Fatalf("normal close should write a normalClose marker even without a path: ok=%v rec=%+v", ok, rec)
	}
	b := newApp()
	b.dismissModeHint()
	if b.recoveredDraftAtStartup {
		t.Fatal("a normally closed unsaved project must not restore its leftover draft")
	}
	if _, err := os.Stat(autoSaveDraftPath()); !os.IsNotExist(err) {
		t.Fatalf("stale autosave draft should be cleared after normal close, stat err=%v", err)
	}
}

func TestHomeCloseMarksNormalEvenWithoutExistingSession(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.homeOpen = true
	a.markLastSessionClosedCleanly()
	rec, ok := loadLastSessionRecord()
	if !ok || !rec.NormalClose {
		t.Fatalf("closing from home should write a normalClose marker: ok=%v rec=%+v", ok, rec)
	}
}

func TestCrashSessionStillRestoresEditor(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "crash.tilemcu")
	p := NewProject("crash_session_project", "STM32F103C8T6")
	if _, _, err := SaveProjectFile(path, p); err != nil {
		t.Fatalf("save project: %v", err)
	}
	a := newApp()
	a.dismissModeHint()
	a.adoptProject(p, path, "opened", 1)
	// 未调用 markLastSessionClosedCleanly：模拟异常退出。
	rec, ok := loadLastSessionRecord()
	if !ok || rec.NormalClose {
		t.Fatalf("active session record should exist with normalClose=false, got ok=%v rec=%+v", ok, rec)
	}

	b := newApp()
	b.dismissModeHint()
	if !b.restoreStartupSession() {
		t.Fatal("an abnormally closed session should restore the editor")
	}
	if b.homeOpen {
		t.Fatal("restoring a crashed session should leave homeOpen=false")
	}
	if b.proj.Name != "crash_session_project" {
		t.Fatalf("restored project = %q", b.proj.Name)
	}
}

func TestLogoutClearsPendingUnsavedAction(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	p := NewProject("pending_unsaved", "STM32F103C8T6")
	a.adoptProject(p, "", "new", 1)
	called := false
	a.guardUnsaved("从云端恢复工程", func() { called = true })
	if !a.unsavedOpen {
		t.Fatal("dirty project should open unsaved confirmation")
	}
	a.logoutCloud()
	if a.unsavedOpen || a.unsavedAction != nil || called {
		t.Fatalf("logout should clear pending unsaved action: open=%v called=%v", a.unsavedOpen, called)
	}
}

func TestHomeNavigationState(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "recent.tilemcu")
	RecordRecentProject(RecentProjectEntry{Path: path, Name: "recent_project", Chip: "STM32F103C8T6", Blocks: 3})

	a := newApp()
	a.dismissModeHint()
	a.home.section = ""
	a.showHome()
	if !a.homeOpen || a.home.section != homeSectionRecent {
		t.Fatalf("showHome state = open=%v section=%q", a.homeOpen, a.home.section)
	}
	if len(a.recentProjects) != 1 || a.recentProjects[0].Name != "recent_project" {
		t.Fatalf("showHome should reload recent projects, got %+v", a.recentProjects)
	}
	a.homeOpen = false
	a.returnToHome()
	if !a.homeOpen || !a.home.hasActiveEditor {
		t.Fatalf("returnToHome should record an active editor, open=%v active=%v", a.homeOpen, a.home.hasActiveEditor)
	}
	a.enterEditor()
	if a.homeOpen {
		t.Fatal("enterEditor should close home")
	}
	a.homeSelectSection(homeSectionLocal)
	if a.home.section != homeSectionLocal {
		t.Fatalf("section = %q, want local", a.home.section)
	}
	a.homeSelectSection("nonsense")
	if a.home.section != homeSectionLocal {
		t.Fatalf("invalid section should be ignored, got %q", a.home.section)
	}
}

func TestCloudSessionAndLinksPersistPerUser(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	expires := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	a.applyCloudAuth(CloudAuthResult{
		Token:     "tok_abc",
		ExpiresAt: expires,
		User: CloudUser{
			UserID:     "user_1",
			Email:      "a@example.com",
			Nickname:   "alice",
			QuotaBytes: 50 * 1024 * 1024,
			InviteCode: "AB12CD",
		},
	})
	a.cloud.autoBackup = false
	a.cloud.links["path:c:\\work\\demo.tilemcu"] = cloudProjectLink{
		ProjectID: "p_1", LatestVersionID: "v_1", Name: "demo",
	}
	a.saveCloudLinks()

	b := newApp()
	b.dismissModeHint()
	if !b.cloud.hasSession || b.cloud.token != "tok_abc" || b.cloud.user.UserID != "user_1" {
		t.Fatalf("session did not reload: %+v", b.cloud)
	}
	if b.cloud.autoBackup {
		t.Fatal("autoBackup=false preference should persist per user")
	}
	if link, ok := b.cloud.links["path:c:\\work\\demo.tilemcu"]; !ok || link.ProjectID != "p_1" {
		t.Fatalf("cloud links did not reload: %+v", b.cloud.links)
	}
	if b.cloud.activeID != "" || b.cloud.activeBase != "" {
		t.Fatalf("active project link must start empty until a project is adopted: %+v", b.cloud)
	}

	// 同一份 cloud_links.json 属于另一个用户时，当前用户不能复用。
	raw, _ := json.Marshal(cloudLinkStore{
		Format: cloudStateFormat, Version: 1, OwnerUserID: "someone_else", AutoBackup: true,
		Links: map[string]cloudProjectLink{"path:c:\\work\\demo.tilemcu": {ProjectID: "p_other"}},
	})
	if err := cloudConfigWrite(cloudLinksConfigName, raw); err != nil {
		t.Fatalf("write links: %v", err)
	}
	c := newApp()
	c.dismissModeHint()
	if len(c.cloud.links) != 0 {
		t.Fatalf("links owned by another user must be isolated, got %+v", c.cloud.links)
	}
	if !c.cloud.autoBackup {
		t.Fatal("isolated links should reset autoBackup to default true")
	}
}

func TestCloudLinkReconcileFillsEmptyVersionAndSyncsActiveBase(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.applyCloudAuth(CloudAuthResult{Token: "tok", ExpiresAt: time.Now().Add(time.Hour).Format(time.RFC3339), User: CloudUser{UserID: "u1"}})
	a.proj = NewProject("reconcile_proj", "ESP32-S3")
	key := a.cloudLocalProjectKey()
	a.cloud.links[key] = cloudProjectLink{ProjectID: "p1", LatestVersionID: ""}
	a.cloud.activeID = "p1"
	a.cloud.activeBase = ""
	a.cloud.projects = []CloudProject{{
		ProjectID: "p1", Name: "reconcile_proj", LatestVersionID: "v_latest", VersionCount: 1,
		Versions: []CloudVersion{{VersionID: "v_latest", CreatedAt: time.Now().Format(time.RFC3339)}},
	}}
	a.reconcileCloudLinks()
	if got := a.cloud.links[key].LatestVersionID; got != "v_latest" {
		t.Fatalf("empty link latest version not filled: %q", got)
	}
	if a.cloud.activeBase != "v_latest" {
		t.Fatalf("activeBase not synced to latest: %q", a.cloud.activeBase)
	}
}

func TestHomeRecentItemsMergesLinkedLocalAndCloudOnly(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	now := time.Now().UTC()
	a.cloud.hasSession = true
	a.cloud.user.UserID = "u1"
	a.cloud.projects = []CloudProject{
		{ProjectID: "p_local", Name: "本地关联工程", Chip: "STM32F103C8T6", UpdatedAt: now.Add(-time.Hour).Format(time.RFC3339), VersionCount: 2},
		{ProjectID: "p_cloud", Name: "纯云端工程", Chip: "ESP32-S3", UpdatedAt: now.Format(time.RFC3339), VersionCount: 1},
	}
	path := filepath.Join(t.TempDir(), "linked.tilemcu")
	a.cloud.links = map[string]cloudProjectLink{
		"path:" + strings.ToLower(normalizeRecentPath(path)): {ProjectID: "p_local", LatestVersionID: "v1"},
	}
	a.recentProjects = []RecentProjectEntry{{
		Path: path, Name: "本地关联工程", Chip: "STM32F103C8T6", Blocks: 4, OpenedAt: now.Add(-2 * time.Hour).Format(time.RFC3339),
	}}
	items := a.homeRecentItems("")
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2 (%+v)", len(items), items)
	}
	var sawLocalLinked, sawCloudOnly bool
	for _, it := range items {
		if it.kind == "local" && it.local != nil {
			if it.linked == nil || it.linked.ProjectID != "p_local" {
				t.Fatalf("local entry should link to cloud project p_local: %+v", it.linked)
			}
			sawLocalLinked = true
		}
		if it.kind == "cloud" && it.cloud != nil && it.cloud.ProjectID == "p_cloud" {
			sawCloudOnly = true
		}
	}
	if !sawLocalLinked || !sawCloudOnly {
		t.Fatalf("expected linked local row and cloud-only row, got %+v", items)
	}
	// 关键词过滤
	if got := a.homeRecentItems("纯云端"); len(got) != 1 || got[0].kind != "cloud" {
		t.Fatalf("query filter failed: %+v", got)
	}
	if got := a.homeRecentItems("不存在"); len(got) != 0 {
		t.Fatalf("query with no matches = %d", len(got))
	}
}

func TestCloudAPIClientMockTransport(t *testing.T) {
	t.Setenv("TILEMCU_API_BASE", "http://api.test")
	orig := cloudHTTPRequestFunc
	t.Cleanup(func() { cloudHTTPRequestFunc = orig })

	var gotMethod, gotURL, gotToken string
	var gotBody map[string]any
	cloudHTTPRequestFunc = func(method, fullURL, token string, body []byte) (int, []byte, error) {
		gotMethod, gotURL, gotToken = method, fullURL, token
		gotBody = nil
		if len(body) > 0 {
			_ = json.Unmarshal(body, &gotBody)
		}
		if strings.HasSuffix(fullURL, "/api/auth/email-code") {
			return 200, []byte(`{"ok":true,"message":"sent","expiresIn":600}`), nil
		}
		if strings.HasSuffix(fullURL, "/api/auth/register") {
			return 201, []byte(`{"ok":true,"token":"tok_1","expiresAt":"2026-12-31T00:00:00Z","user":{"userId":"u_1","email":"a@example.com","nickname":"alice"}}`), nil
		}
		if strings.HasSuffix(fullURL, "/backups/diff") {
			return 200, []byte(`{"projectId":"p_1","projectName":"demo","summary":{"added":2,"removed":0,"changed":0,"unchanged":1,"truncated":false,"entryCount":1},"entries":[{"path":"nodes[0]","kind":"added","before":null,"after":{"id":"n1"}}]}`), nil
		}
		if strings.HasSuffix(fullURL, "/rollback") {
			return 200, []byte(`{"project":{"projectId":"p_1","latestVersionId":"v_new"},"version":{"versionId":"v_new","label":"回滚至 v1"},"deduplicated":true,"user":{"userId":"u_1","email":"a@example.com"}}`), nil
		}
		if strings.Contains(fullURL, "/api/trash/") {
			return 200, []byte(`{"ok":true,"user":{"userId":"u_1","email":"a@example.com"}}`), nil
		}
		if strings.HasSuffix(fullURL, "/backups") {
			return 409, []byte(`{"ok":false,"error":{"code":"VERSION_CONFLICT","message":"version conflict"}}`), nil
		}
		if strings.Contains(fullURL, "/download") {
			return 200, []byte(`{"name":"demo","chip":"STM32F103C8T6"}`), nil
		}
		return 200, []byte(`{"ok":true}`), nil
	}

	// 注册：邀请码统一转大写并提交
	res, err := cloudRegister("A@Example.com", "password123", "", "ab12cd", "654321", true, "2026-12-30")
	if err != nil {
		t.Fatalf("register error: %v", err)
	}
	if gotMethod != "POST" || gotURL != "http://api.test/api/auth/register" || gotToken != "" {
		t.Fatalf("register request = %s %s token=%q", gotMethod, gotURL, gotToken)
	}
	if gotBody["inviteCode"] != "AB12CD" || gotBody["email"] != "A@Example.com" || gotBody["agreed"] != true || gotBody["agreementVersion"] != "2026-12-30" || gotBody["emailCode"] != "654321" {
		t.Fatalf("register payload = %+v", gotBody)
	}
	if _, hasPlain := gotBody["password"]; hasPlain {
		t.Fatalf("register payload must not contain plaintext password: %+v", gotBody)
	}
	if gotBody["passwordScheme"] != cloudPasswordSchemeV1 || gotBody["passwordProof"] != deriveCloudPasswordProof("A@Example.com", "password123") {
		t.Fatalf("register password proof payload = %+v", gotBody)
	}

	// 邮箱验证码请求
	if msg, err := cloudRequestEmailCode("A@Example.com", "reset_password"); err != nil || msg != "sent" {
		t.Fatalf("email code = %q err=%v", msg, err)
	}
	if gotURL != "http://api.test/api/auth/email-code" || gotBody["purpose"] != "reset_password" || gotBody["email"] != "A@Example.com" {
		t.Fatalf("email code request = %s payload=%+v", gotURL, gotBody)
	}

	// 版本对比
	diff, err := cloudDiffBackups("tok_1", "p_1", "v_old", "v_new")
	if err != nil || diff.Summary.Added != 2 || len(diff.Entries) != 1 || diff.Entries[0].Path != "nodes[0]" {
		t.Fatalf("diff result = %+v err=%v", diff, err)
	}
	if gotURL != "http://api.test/api/projects/p_1/backups/diff" || gotBody["fromVersionId"] != "v_old" || gotBody["toVersionId"] != "v_new" {
		t.Fatalf("diff request = %s payload=%+v", gotURL, gotBody)
	}

	// 单版本回滚
	rb, err := cloudRollbackBackup("tok_1", "p_1", "v_old", "回滚")
	if err != nil || !rb.Deduplicated || rb.Version.VersionID != "v_new" {
		t.Fatalf("rollback result = %+v err=%v", rb, err)
	}
	if gotURL != "http://api.test/api/projects/p_1/backups/v_old/rollback" || gotBody["label"] != "回滚" {
		t.Fatalf("rollback request = %s payload=%+v", gotURL, gotBody)
	}

	// 回收站恢复 / 彻底删除
	if _, _, err := cloudRestoreTrashProject("tok_1", "p_1"); err != nil || gotURL != "http://api.test/api/trash/projects/p_1/restore" {
		t.Fatalf("restore trash request = %s err=%v", gotURL, err)
	}
	if _, err := cloudPurgeTrashProject("tok_1", "p_1"); err != nil || gotMethod != "DELETE" || gotURL != "http://api.test/api/trash/projects/p_1" {
		t.Fatalf("purge trash request = %s %s err=%v", gotMethod, gotURL, err)
	}

	// 反馈与诊断
	if _, err := cloudSubmitDiagnostic("tok_1", map[string]any{"kind": "manual", "message": "diag"}); err != nil || gotURL != "http://api.test/api/diagnostics" || gotBody["kind"] != "manual" {
		t.Fatalf("diagnostic request = %s payload=%+v err=%v", gotURL, gotBody, err)
	}
	if err := cloudReportAnnouncementEvent("ann_1", "shown", "0.0.1", "desktop", "dev_1"); err != nil || gotURL != "http://api.test/api/app/announcement-events" || gotBody["event"] != "shown" {
		t.Fatalf("announcement event request = %s payload=%+v err=%v", gotURL, gotBody, err)
	}
	if res.Token != "tok_1" || res.User.UserID != "u_1" {
		t.Fatalf("register response parsed wrong: %+v", res)
	}

	// 版本冲突错误应保留状态码与错误码
	p := NewProject("demo", "STM32F103C8T6")
	_, err = cloudUploadBackup("tok_1", "p_1", CloudBackupRequest{Project: p, Name: "demo", Chip: "STM32F103C8T6", BaseVersionID: "v_old"})
	var ce *CloudError
	if !errors.As(err, &ce) || ce.Status != 409 || ce.Code != "VERSION_CONFLICT" {
		t.Fatalf("conflict error = %#v", err)
	}
	if cloudErrorMessage(err) != "云端已有更新版本，请先恢复云端版本或选择强制覆盖" {
		t.Fatalf("conflict message = %q", cloudErrorMessage(err))
	}
	if gotURL != "http://api.test/api/projects/p_1/backups" || gotToken != "tok_1" {
		t.Fatalf("backup request = %s %s token=%q", gotMethod, gotURL, gotToken)
	}

	// 下载接口返回原始 JSON 文本，而不是包裹结构。
	raw, err := cloudDownloadBackup("tok_1", "p_1", "v_1")
	if err != nil || !strings.Contains(string(raw), `"name":"demo"`) {
		t.Fatalf("download raw = %q err=%v", raw, err)
	}
	if gotURL != "http://api.test/api/projects/p_1/backups/v_1/download" {
		t.Fatalf("download url = %s", gotURL)
	}
}

func TestCloudAPIErrorFallback(t *testing.T) {
	t.Setenv("TILEMCU_API_BASE", "http://api.test")
	orig := cloudHTTPRequestFunc
	t.Cleanup(func() { cloudHTTPRequestFunc = orig })
	cloudHTTPRequestFunc = func(method, fullURL, token string, body []byte) (int, []byte, error) {
		return 0, nil, errors.New("dial tcp: no such host")
	}
	_, err := cloudFetchMe("tok")
	if err == nil {
		t.Fatal("expected network error")
	}
	if msg := cloudErrorMessage(err); !strings.Contains(msg, "无法连接云端服务") {
		t.Fatalf("network message = %q", msg)
	}
}

func TestCloudStartupMarkerNoopOnDesktop(t *testing.T) {
	// 桌面端通过窗口 OnClose 处理，no-op 标记函数不应影响会话文件。
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	installBrowserCloseMarker()
	if _, err := os.Stat(lastSessionFile()); !os.IsNotExist(err) {
		t.Fatalf("marker must not create session file on desktop, stat err=%v", err)
	}
}

func TestFormatCloudHelpers(t *testing.T) {
	if got := normalizeInviteCodeInput(" ab12cd "); got != "AB12CD" {
		t.Fatalf("invite normalize = %q", got)
	}
	if got := validateCloudEmail("  A@Example.com "); got != "a@example.com" {
		t.Fatalf("email normalize = %q", got)
	}
	if validateCloudEmail("not-an-email") != "" || validateCloudEmail("a@b") != "" {
		t.Fatal("invalid emails accepted")
	}
	if cloudInitial("alice", "a@example.com") != "A" || cloudInitial("", "bob@example.com") != "B" || cloudInitial("", "") != "T" {
		t.Fatal("cloudInitial mismatch")
	}
	if cloudQuotaPercent(CloudUser{QuotaBytes: 100, UsedBytes: 50}) != 50 {
		t.Fatal("quota percent mismatch")
	}
	if cloudQuotaPercent(CloudUser{}) != 0 {
		t.Fatal("zero quota percent should be 0")
	}
	if got := cloudBackupLabelOrAuto("  自定义  "); got != "  自定义  " {
		t.Fatalf("explicit label should be kept, got %q", got)
	}
	if got := cloudBackupLabelOrAuto("   "); got == "" || strings.Contains(got, "  ") {
		t.Fatalf("blank label should fall back to a timestamp, got %q", got)
	}
	if _, err := validateCloudNickname("  "); err == nil {
		t.Fatal("blank nickname accepted")
	}
	if _, err := validateCloudNickname(strings.Repeat("a", 33)); err == nil {
		t.Fatal("too long nickname accepted")
	}
}
