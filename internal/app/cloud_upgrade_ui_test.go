package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func newCloudUpgradeSmokeApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.remote.loaded = true
	a.remote.config.Help.FAQs = []CloudFAQ{
		{ID: "faq-1", Category: "云备份", Question: "如何回滚版本？", Answer: "在云端备份中展开版本列表，点击回滚即可。"},
	}
	a.remote.config.BackupPolicy = CloudBackupPolicy{AutoBackupEnabled: true, AutoBackupIntervalMinutes: 5, TrashRetentionDays: 30, QuotaWarnPercent: 80}
	a.remote.config.Registration = CloudRegistrationInfo{RequireEmailCode: true}
	a.cloud.hasSession = true
	a.cloud.token = "tok_smoke"
	a.cloud.user = CloudUser{
		UserID: "1234567890", Email: "smoke@example.com", Nickname: "烟测用户", EmailVerified: true,
		QuotaBytes: 100 << 20, UsedBytes: 86 << 20, ProjectCount: 1, BackupCount: 2,
		TrashProjectCount: 1, TrashBackupCount: 1, QuotaWarning: "warning", QuotaPercent: 86,
		ProjectQuota: 3, ProjectQuotaUsed: 2, RemainingProjectSlots: 1, ProjectQuotaPercent: 66.7, ProjectQuotaWarning: "ok",
		InviteBonusProjects: 1, InviteMaxUses: 2, InviteCode: "ABC234",
		CreatedAt: "2026-12-30T00:00:00Z",
	}
	a.cloud.projects = []CloudProject{{
		ProjectID: "p_smoke", Name: "烟雾测试工程", LatestVersionID: "v_2", VersionCount: 2,
		Versions: []CloudVersion{
			{VersionID: "v_1", Label: "初始版本", SHA256: strings.Repeat("a", 64), SizeBytes: 2048, CreatedAt: "2026-12-29T10:00:00Z"},
			{VersionID: "v_2", Label: "自动备份", SHA256: strings.Repeat("b", 64), SizeBytes: 4096, CreatedAt: "2026-12-30T10:00:00Z"},
		},
		TrashVersionCount: 1, TrashBytes: 1024,
	}}
	a.cloud.expandedProjects = map[string]bool{"p_smoke": true}
	a.cloud.compareFromID = "v_1"
	a.cloud.compareToID = "v_2"
	a.cloud.diffData = &CloudBackupDiff{
		ProjectID: "p_smoke", ProjectName: "烟雾测试工程",
		From:    CloudVersion{VersionID: "v_1", Label: "初始版本"},
		To:      CloudVersion{VersionID: "v_2", Label: "自动备份"},
		Summary: CloudDiffSummary{Added: 1, Changed: 1, Unchanged: 2, EntryCount: 2},
		Entries: []CloudDiffEntry{
			{Path: "nodes[0].params.text", Kind: "changed", Before: "旧文本", After: "新文本"},
			{Path: "nodes[1]", Kind: "added", After: map[string]any{"id": "n1"}},
		},
	}
	a.cloud.trashProjects = []CloudProject{{ProjectID: "p_trash", Name: "已删工程", VersionCount: 2, TotalBytes: 8192, DeletedAt: "2026-12-30T11:00:00Z"}}
	a.cloud.trashVersions = []CloudTrashProjectVersion{{ProjectID: "p_smoke", ProjectName: "烟雾测试工程", VersionID: "v_old", Label: "旧备份", SizeBytes: 1000, DeletedAt: "2026-12-30T11:00:00Z"}}
	a.cloud.trashLoaded = true
	a.cloud.fbLoaded = true
	a.cloud.fbTickets = []CloudFeedbackTicket{{
		ID: "fb_1", Title: "测试工单", Category: "Bug 反馈", Content: "内容", Status: "processing", AppVersion: "0.0.1", Platform: "desktop", UpdatedAt: "2026-12-30T11:00:00Z",
		Replies: []CloudFeedbackReply{{ID: "r1", AuthorType: "admin", Message: "已收到", CreatedAt: "2026-12-30T11:05:00Z"}},
	}}
	a.remote.config.Update = &CloudUpdateInfo{
		Enabled: true, Available: true, LatestVersion: "1.2.3", Title: "新版本", ReleaseNotes: "修复若干问题",
		DownloadURL: "https://www.tilemcu.com/TileMCU-Setup.exe", SHA256: strings.Repeat("c", 64), FileSizeBytes: 12411914,
		Mirrors:      []CloudUpdateMirror{{Label: "官网镜像", URL: "https://www.tilemcu.com/TileMCU-Setup.exe"}},
		ChangelogURL: "https://www.tilemcu.com/changelog.html",
		Changelog:    []CloudChangelogEntry{{Version: "1.2.3", Date: "2026-12-30", Notes: "新增校验", URL: "https://www.tilemcu.com/changelog.html"}},
	}
	a.remote.config.UpdateChangelog = &CloudChangelogInfo{LatestVersion: "1.2.3", ChangelogURL: "https://www.tilemcu.com/changelog.html", Changelog: a.remote.config.Update.Changelog}
	return a
}

func TestCloudUpgradeUISmoke(t *testing.T) {
	a := newCloudUpgradeSmokeApp(t)
	a.showHome()

	// 导览台云端备份（展开版本对比/回滚）、回收站、帮助与反馈
	for _, section := range []string{homeSectionCloud, homeSectionHelp} {
		a.homeSelectSection(section)
		_ = ui.NewTester(a.view, 1440, 900)
	}
	// 用户中心各新页签（桌面 + 窄屏）
	for _, tab := range []string{cloudTabCloud, cloudTabTrash, cloudTabSecurity, cloudTabFeedback, cloudTabProfile, cloudTabInvite, cloudTabAccount} {
		a.cloud.userCenterOpen = true
		a.cloud.userCenterTab = tab
		_ = ui.NewTester(a.view, 1440, 900)
		_ = ui.NewTester(a.view, 420, 860)
	}
	a.cloud.userCenterOpen = false

	// 登录 / 注册（要求邮箱验证码）/ 找回密码
	for _, mode := range []string{"login", "register", "forgot"} {
		a.openAuthDialog(mode)
		_ = ui.NewTester(a.view, 1440, 900)
		_ = ui.NewTester(a.view, 420, 860)
	}
	a.closeAuthDialog()

	// 桌面更新弹窗、更新日志弹窗
	a.remote.updateDialogOpen = true
	a.remote.capsuleVisible = true
	_ = ui.NewTester(a.view, 1440, 900)
	a.remote.changelogOpen = true
	_ = ui.NewTester(a.view, 1440, 900)

	// 注销账号确认弹窗（桌面 + 窄屏）
	a.cloud.userCenterOpen = false
	a.cloud.deactivateOpen = true
	a.cloud.deactivatePassword = "ConfirmPass!123"
	_ = ui.NewTester(a.view, 1440, 900)
	_ = ui.NewTester(a.view, 420, 860)
	a.cloud.deactivateOpen = false
}
