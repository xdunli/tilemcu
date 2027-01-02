package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDeriveCloudPasswordProofMatchesBackendVector(t *testing.T) {
	// 与 cloud-functions/_lib/crypto.js derivePasswordProof 使用完全相同的输入格式。
	got := deriveCloudPasswordProof("  Alice@Example.COM ", "Passw0rd!123")
	const want = "d8a9574f0d5819f72810b995cb633230732d75c116e43d7be763cef0af3336dc"
	if got != want {
		t.Fatalf("password proof = %s, want %s", got, want)
	}
	if again := deriveCloudPasswordProof("alice@example.com", "Passw0rd!123"); again != got {
		t.Fatalf("email normalization mismatch: %s vs %s", again, got)
	}
	if got == deriveCloudPasswordProof("alice@example.com", "Passw0rd!124") {
		t.Fatal("different passwords must derive different proofs")
	}
	if strings.Contains(got, "Passw0rd") {
		t.Fatal("derived proof must not contain raw password")
	}
}

func TestCloudProjectQuotaPercent(t *testing.T) {
	cases := []struct {
		user CloudUser
		want float32
	}{
		{CloudUser{}, 0},
		{CloudUser{ProjectQuota: 3, ProjectQuotaUsed: 0}, 0},
		{CloudUser{ProjectQuota: 3, ProjectQuotaUsed: 1}, 33.333332},
		{CloudUser{ProjectQuota: 5, ProjectQuotaUsed: 5}, 100},
		{CloudUser{ProjectQuota: 3, ProjectQuotaUsed: 4}, 100},
	}
	for _, tc := range cases {
		got := cloudProjectQuotaPercent(tc.user)
		if diff := got - tc.want; diff > 0.001 || diff < -0.001 {
			t.Fatalf("cloudProjectQuotaPercent(%+v) = %v, want %v", tc.user, got, tc.want)
		}
	}
}

func TestCloudInviteLadderPayload(t *testing.T) {
	var info CloudInviteInfo
	raw := `{"code":"ABC234","maxUses":5,"usedCount":1,"remainingUses":4,"rewards":{"initialProjects":0,"inviterProjects":5,"inviteeProjects":5,"inviterLadder":[5,10,15,20,25],"nextInviterReward":10,"inviteMaxUses":5}}`
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		t.Fatalf("unmarshal invite info: %v", err)
	}
	if len(info.Rewards.InviterLadder) != 5 || info.Rewards.InviterLadder[4] != 25 {
		t.Fatalf("inviter ladder = %+v", info.Rewards.InviterLadder)
	}
	if info.Rewards.NextInviterReward != 10 || info.Rewards.InviteeProjects != 5 || info.Rewards.InviteMaxUses != 5 {
		t.Fatalf("rewards = %+v", info.Rewards)
	}
	if got := inviteLadderText(info.Rewards); got != "5、10、15、20、25" {
		t.Fatalf("inviteLadderText = %q", got)
	}
}

func TestCloudSecurityPayloadsNeverContainPlaintext(t *testing.T) {
	t.Setenv("TILEMCU_API_BASE", "http://api.test")
	orig := cloudHTTPRequestFunc
	t.Cleanup(func() { cloudHTTPRequestFunc = orig })

	var bodies []map[string]any
	cloudHTTPRequestFunc = func(method, fullURL, token string, body []byte) (int, []byte, error) {
		var parsed map[string]any
		if len(body) > 0 {
			if err := json.Unmarshal(body, &parsed); err != nil {
				t.Fatalf("invalid JSON body: %v", err)
			}
		}
		bodies = append(bodies, parsed)
		if strings.HasSuffix(fullURL, "/api/auth/deactivate") {
			return 200, []byte(`{"ok":true,"deactivated":true,"message":"账号已注销"}`), nil
		}
		return 200, []byte(`{"ok":true,"message":"ok","token":"tok","user":{"userId":"1234567890","email":"a@example.com"}}`), nil
	}

	email := "a@example.com"
	password := "PlainSecret!2026"
	newPassword := "NewSecret!2026"
	if _, err := cloudLogin(email, password); err != nil {
		t.Fatalf("login err: %v", err)
	}
	if _, err := cloudChangePassword("tok", email, password, newPassword); err != nil {
		t.Fatalf("change err: %v", err)
	}
	if _, err := cloudResetPassword(email, "123456", newPassword); err != nil {
		t.Fatalf("reset err: %v", err)
	}
	if _, err := cloudDeactivateAccount("tok", email, password); err != nil {
		t.Fatalf("deactivate err: %v", err)
	}

	for i, body := range bodies {
		raw, _ := json.Marshal(body)
		text := string(raw)
		for _, forbiddenKey := range []string{`"password"`, `"currentPassword"`, `"newPassword"`} {
			if strings.Contains(text, forbiddenKey) {
				t.Fatalf("request %d contains plaintext field %s: %s", i, forbiddenKey, text)
			}
		}
		if strings.Contains(text, password) || strings.Contains(text, newPassword) {
			t.Fatalf("request %d contains plaintext password value: %s", i, text)
		}
	}
	// 第一个请求是登录：校验 proof 与 scheme 存在。
	if bodies[0]["passwordScheme"] != cloudPasswordSchemeV1 || bodies[0]["passwordProof"] != deriveCloudPasswordProof(email, password) {
		t.Fatalf("login payload = %+v", bodies[0])
	}
	// 注销请求
	if bodies[3]["passwordProof"] != deriveCloudPasswordProof(email, password) || bodies[3]["passwordScheme"] != cloudPasswordSchemeV1 {
		t.Fatalf("deactivate payload = %+v", bodies[3])
	}
}

func TestCloudInviteClaimPayload(t *testing.T) {
	t.Setenv("TILEMCU_API_BASE", "http://api.test")
	orig := cloudHTTPRequestFunc
	t.Cleanup(func() { cloudHTTPRequestFunc = orig })
	var gotMethod, gotURL string
	var gotBody map[string]any
	cloudHTTPRequestFunc = func(method, fullURL, token string, body []byte) (int, []byte, error) {
		gotMethod, gotURL = method, fullURL
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Fatalf("invalid claim body: %v", err)
		}
		return 200, []byte(`{"ok":true,"user":{"userId":"1000000001","projectQuota":5,"projectQuotaUsed":0,"invitedByUserId":"1000000001","invitedByCode":"XYZ789"},"invite":{"code":"ABC234","invitedBy":{"userId":"1000000001","code":"XYZ789"}},"inviteeRewardProjects":5,"inviterRewardProjects":10}`), nil
	}
	res, err := cloudClaimInviteCode("tok", " ab12cd ")
	if err != nil {
		t.Fatalf("claim err: %v", err)
	}
	if gotMethod != "POST" || !strings.HasSuffix(gotURL, "/api/me/invite/claim") {
		t.Fatalf("claim request = %s %s", gotMethod, gotURL)
	}
	if gotBody["inviteCode"] != "AB12CD" {
		t.Fatalf("claim body = %+v", gotBody)
	}
	if res.InviteeRewardProjects != 5 || res.InviterRewardProjects != 10 || res.User.ProjectQuota != 5 || res.Invite.InvitedBy == nil {
		t.Fatalf("claim result = %+v", res)
	}
}
