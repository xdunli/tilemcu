package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func authDialogTexts(t *testing.T, a *App, mode string, w, h int) string {
	t.Helper()
	a.openAuthDialog(mode)
	tt := ui.NewTester(a.view, w, h)
	tt.Frame()
	return strings.Join(tt.Texts(), "\n")
}

func TestAuthDialogCopyIsUserFacing(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()

	for _, mode := range []string{"login", "register", "forgot"} {
		texts := authDialogTexts(t, a, mode, 1440, 900)
		for _, bad := range []string{"Neon", "Postgres", "EdgeOne", "scrypt", "6 位", "6位", "邀请有礼", "账号安全说明", "工程 JSON", "登录令牌"} {
			if strings.Contains(texts, bad) {
				t.Errorf("%s dialog still exposes developer copy %q", mode, bad)
			}
		}
	}

	login := authDialogTexts(t, a, "login", 1440, 900)
	for _, want := range []string{"云端备份", "多设备继续", "多芯片支持"} {
		if !strings.Contains(login, want) {
			t.Errorf("login dialog brand panel missing feature %q", want)
		}
	}
	register := authDialogTexts(t, a, "register", 1440, 900)
	for _, want := range []string{"拖拽积木编程", "多芯片工程导出", "云端备份同步", "完整代码与业务逻辑"} {
		if !strings.Contains(register, want) {
			t.Errorf("register dialog brand panel missing feature %q", want)
		}
	}
	for _, want := range []string{"我已阅读并同意", "《用户协议》", "《隐私政策》", "邀请码（选填）"} {
		if !strings.Contains(register, want) {
			t.Errorf("register dialog form missing %q", want)
		}
	}
}

func TestDefaultPrivacyPolicyHasNoInfrastructureDetails(t *testing.T) {
	content := defaultRemoteLegalDoc("privacy").Content
	for _, bad := range []string{"Neon", "Postgres", "EdgeOne", "scrypt", "会话令牌", "工程 JSON"} {
		if strings.Contains(content, bad) {
			t.Errorf("default privacy policy should not expose implementation detail %q", bad)
		}
	}
	if !strings.Contains(content, "密码不会以明文保存") {
		t.Error("default privacy policy should keep the user-facing protection statement")
	}
}

func TestInviteErrorsDoNotExposeLength(t *testing.T) {
	msg := cloudErrorMessage(&CloudError{Code: "INVALID_INVITE_CODE"})
	if strings.Contains(msg, "6") || strings.Contains(msg, "位") {
		t.Fatalf("invite error should not mention code length, got %q", msg)
	}
	if !strings.Contains(msg, "邀请码") || !strings.Contains(msg, "无效") {
		t.Fatalf("invite error should stay actionable, got %q", msg)
	}
}
