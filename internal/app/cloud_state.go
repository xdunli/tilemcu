package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	cloudSessionConfigName = "cloud_session.json"
	cloudLinksConfigName   = "cloud_links.json"
	cloudStateFormat       = "tilemcu-cloud-links"
	cloudSessionFormat     = "tilemcu-cloud-session"

	cloudTabProfile  = "profile"
	cloudTabCloud    = "cloud"
	cloudTabTrash    = "trash"
	cloudTabInvite   = "invite"
	cloudTabAccount  = "account"
	cloudTabSecurity = "security"
	cloudTabFeedback = "feedback"
)

type cloudProjectLink struct {
	ProjectID       string `json:"projectId"`
	LatestVersionID string `json:"latestVersionId,omitempty"`
	Name            string `json:"name,omitempty"`
	UpdatedAt       string `json:"updatedAt,omitempty"`
}

type cloudLinkStore struct {
	Format      string                      `json:"format"`
	Version     int                         `json:"version"`
	OwnerUserID string                      `json:"ownerUserId"`
	AutoBackup  bool                        `json:"autoBackup"`
	Links       map[string]cloudProjectLink `json:"links"`
}

type cloudSessionRecord struct {
	Format    string    `json:"format"`
	Version   int       `json:"version"`
	Token     string    `json:"token"`
	ExpiresAt string    `json:"expiresAt"`
	User      CloudUser `json:"user"`
}

// homeState owns the project guide page ("导览台") shown in front of the editor.
type homeState struct {
	section string
	query   string
	// hasActiveEditor records that a project editor is alive behind the guide
	// page (user pressed "返回导览台"), enabling a "继续编辑" shortcut.
	hasActiveEditor bool
}

// cloudState owns login, user center, invite and cloud backup UI state.
type cloudState struct {
	loaded      bool
	gen         int
	token       string
	hasSession  bool
	expiresAt   string
	user        CloudUser
	autoBackup  bool
	links       map[string]cloudProjectLink
	activeID    string
	activeBase  string
	lastAutoSum string
	lastAutoAt  time.Time

	projects        []CloudProject
	projectsLoaded  bool
	projectsLoading bool
	projectsError   string
	invite          *CloudInviteInfo
	inviteLoaded    bool
	inviteLoading   bool
	inviteError     string
	inviteClaimCode string
	inviteClaiming  bool
	inviteClaimMsg  string
	inviteClaimErr  string
	poster          invitePosterState
	refreshing      bool
	refreshError    string
	lastRefreshAt   time.Time

	authOpen         bool
	authMode         string
	authEmail        string
	authPassword     string
	authNickname     string
	authInviteCode   string
	authInviteLocked bool
	inviteLinkCode   string
	authEmailCode    string
	authCodeInfo     string
	authCodeSending  bool
	authCodeSentAt   time.Time
	authAgreed       bool
	authError        string
	authNotice       string
	authBusy         bool

	userCenterOpen bool
	userCenterTab  string
	nicknameDraft  string
	profileSaving  bool
	profileMsg     string
	profileError   string

	// 修改密码
	pwCurrent string
	pwNew     string
	pwConfirm string
	pwSaving  bool
	pwMsg     string
	pwError   string

	// 注销账号（停用并释放邮箱，不删除云端数据）
	deactivateOpen     bool
	deactivatePassword string
	deactivateError    string
	deactivateBusy     bool
	deactivateNotice   string

	// 回收站
	trashProjects []CloudProject
	trashVersions []CloudTrashProjectVersion
	trashLoaded   bool
	trashLoading  bool
	trashError    string
	trashBusyID   string

	// 版本对比 / 回滚
	compareFromID string
	compareToID   string
	diffBusy      bool
	diffError     string
	diffData      *CloudBackupDiff
	rollbackID    string

	// 反馈与诊断
	fbLoaded       bool
	fbLoading      bool
	fbError        string
	fbTickets      []CloudFeedbackTicket
	fbCategory     string
	fbTitle        string
	fbContent      string
	fbContact      string
	fbSending      bool
	fbMsg          string
	diagSending    bool
	diagMsg        string
	replyTargetID  string
	replyDraftText string
	replyBusy      string

	backupBusy       bool
	backupLabel      string
	backupMsg        string
	backupError      string
	backupConflict   bool
	restoringID      string
	deletingID       string
	expandedProjects map[string]bool

	confirmOpen    bool
	confirmTitle   string
	confirmMessage string
	confirmLabel   string
	confirmDanger  bool
	confirmAction  func()
}

func cloudConfigRead(name string) ([]byte, bool) {
	if isBrowserRuntime() {
		raw, ok := browserConfigGet(name)
		return raw, ok && len(raw) > 0
	}
	raw, err := os.ReadFile(filepath.Join(tileMCUConfigDir(), name))
	if err != nil {
		return nil, false
	}
	return raw, len(raw) > 0
}

func cloudConfigWrite(name string, raw []byte) error {
	if isBrowserRuntime() {
		return browserConfigSet(name, raw)
	}
	dir := tileMCUConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func cloudConfigRemove(name string) {
	if isBrowserRuntime() {
		browserConfigRemove(name)
		return
	}
	path := filepath.Join(tileMCUConfigDir(), name)
	_ = os.Remove(path)
	_ = os.Remove(path + ".tmp")
}

// loadCloudSession restores the persisted login session and cloud links at app
// startup. Passwords are never stored; only the bearer token and public user
// snapshot needed to paint the guide page immediately.
func (a *App) loadCloudSession() {
	if a == nil {
		return
	}
	a.cloud.autoBackup = true
	if a.cloud.links == nil {
		a.cloud.links = map[string]cloudProjectLink{}
	}
	a.cloud.loaded = true
	raw, ok := cloudConfigRead(cloudSessionConfigName)
	if ok {
		var rec cloudSessionRecord
		if err := json.Unmarshal(raw, &rec); err == nil && rec.Format == cloudSessionFormat && rec.Token != "" {
			expired := false
			if strings.TrimSpace(rec.ExpiresAt) != "" {
				if t, err := time.Parse(time.RFC3339, rec.ExpiresAt); err == nil && time.Now().After(t) {
					expired = true
				}
			}
			if expired {
				cloudConfigRemove(cloudSessionConfigName)
			} else {
				a.cloud.token = rec.Token
				setAICloudAuthToken(rec.Token)
				a.cloud.hasSession = true
				a.cloud.expiresAt = rec.ExpiresAt
				a.cloud.user = rec.User
				a.cloud.nicknameDraft = rec.User.Nickname
			}
		}
	}
	a.loadCloudLinks()
}

func (a *App) loadCloudLinks() {
	a.cloud.links = map[string]cloudProjectLink{}
	raw, ok := cloudConfigRead(cloudLinksConfigName)
	if !ok {
		return
	}
	var store cloudLinkStore
	if err := json.Unmarshal(raw, &store); err != nil || store.Format != cloudStateFormat {
		return
	}
	if store.Links != nil {
		a.cloud.links = store.Links
	}
	if store.OwnerUserID != "" && store.OwnerUserID != a.cloud.user.UserID {
		a.cloud.links = map[string]cloudProjectLink{}
		a.cloud.autoBackup = true
		return
	}
	a.cloud.autoBackup = store.AutoBackup
}

func (a *App) saveCloudSession() {
	if a == nil {
		return
	}
	if !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" {
		cloudConfigRemove(cloudSessionConfigName)
		return
	}
	rec := cloudSessionRecord{
		Format:    cloudSessionFormat,
		Version:   1,
		Token:     a.cloud.token,
		ExpiresAt: a.cloud.expiresAt,
		User:      a.cloud.user,
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return
	}
	_ = cloudConfigWrite(cloudSessionConfigName, raw)
}

func (a *App) saveCloudLinks() {
	if a == nil {
		return
	}
	if strings.TrimSpace(a.cloud.user.UserID) == "" {
		return
	}
	store := cloudLinkStore{
		Format:      cloudStateFormat,
		Version:     1,
		OwnerUserID: a.cloud.user.UserID,
		AutoBackup:  a.cloud.autoBackup,
		Links:       a.cloud.links,
	}
	raw, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return
	}
	_ = cloudConfigWrite(cloudLinksConfigName, raw)
}

func (a *App) cloudLocalProjectKey() string {
	if a == nil || a.proj == nil {
		return ""
	}
	if !isBrowserRuntime() {
		if path := normalizeRecentPath(a.projectPath); path != "" {
			return "path:" + strings.ToLower(path)
		}
	}
	if isBrowserRuntime() {
		if id := browserRecentIDForProject(a.proj); id != "" {
			return "browser:" + id
		}
	}
	name := strings.ToLower(strings.TrimSpace(a.proj.Name))
	chip := strings.ToLower(strings.TrimSpace(a.proj.Chip))
	if name == "" {
		name = "untitled"
	}
	return "name:" + name + "|" + chip
}

func (a *App) cloudProjectIDForCurrent(create bool) string {
	if a.cloud.activeID != "" {
		return a.cloud.activeID
	}
	key := a.cloudLocalProjectKey()
	if link, ok := a.cloud.links[key]; ok && link.ProjectID != "" {
		return link.ProjectID
	}
	if !create {
		return ""
	}
	return generateCloudProjectID()
}

func generateCloudProjectID() string {
	now := time.Now().UnixMilli()
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err == nil {
		return fmt.Sprintf("p_%x%s", now, hex.EncodeToString(buf))
	}
	return fmt.Sprintf("p_%x", now)
}

// ---- Helpers ----

func isCloudAuthError(err error) bool {
	if err == nil {
		return false
	}
	var ce *CloudError
	if errors.As(err, &ce) {
		return ce.Status == 401 || ce.Code == "UNAUTHORIZED" || ce.Code == "SESSION_EXPIRED"
	}
	return false
}

func cloudErrorCode(err error) string {
	var ce *CloudError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return ""
}

func (a *App) cloudApply(fn func()) {
	if a == nil || fn == nil {
		return
	}
	if a.win != nil {
		a.win.Update(fn)
	} else {
		fn()
	}
}

func formatCloudTime(iso string) string {
	iso = strings.TrimSpace(iso)
	if iso == "" {
		return "—"
	}
	if t, err := time.Parse(time.RFC3339, iso); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return iso
}

func formatCloudRelative(iso string) string {
	iso = strings.TrimSpace(iso)
	if iso == "" {
		return "未知时间"
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	default:
		return t.Local().Format("2006-01-02")
	}
}

func cloudQuotaPercent(u CloudUser) float32 {
	if u.QuotaBytes <= 0 {
		return 0
	}
	p := float32(u.UsedBytes) / float32(u.QuotaBytes) * 100
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

func cloudProjectQuotaPercent(u CloudUser) float32 {
	if u.ProjectQuota <= 0 {
		return 0
	}
	p := float32(u.ProjectQuotaUsed) / float32(u.ProjectQuota) * 100
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

func cloudInitial(nickname, email string) string {
	s := strings.TrimSpace(nickname)
	if s == "" {
		s = strings.TrimSpace(email)
	}
	if s == "" {
		return "T"
	}
	r, _ := utf8.DecodeRuneInString(s)
	if r == 0 || r == utf8.RuneError {
		return "T"
	}
	return strings.ToUpper(string(r))
}

func cloudUserDisplayName(u CloudUser) string {
	if n := strings.TrimSpace(u.Nickname); n != "" {
		return n
	}
	if u.Email != "" {
		if i := strings.IndexByte(u.Email, '@'); i > 0 {
			return u.Email[:i]
		}
		return u.Email
	}
	return "TileMCU 用户"
}

func normalizeInviteCodeInput(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func validateCloudNickname(raw string) (string, error) {
	nick := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(nick)
	if n < 1 || n > 32 {
		return "", errors.New("昵称长度需为 1 到 32 个字符")
	}
	for _, r := range nick {
		if unicode.IsControl(r) {
			return "", errors.New("昵称不能包含控制字符")
		}
	}
	return nick, nil
}

func validateCloudEmail(raw string) string {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > 254 || !strings.Contains(email, "@") || strings.HasPrefix(email, "@") || strings.HasSuffix(email, "@") {
		return ""
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") || strings.HasPrefix(parts[1], ".") || strings.HasSuffix(parts[1], ".") {
		return ""
	}
	return email
}

// ---- Auth dialog actions ----

func (a *App) openAuthDialog(mode string) {
	if a == nil {
		return
	}
	if mode != "register" && mode != "forgot" {
		mode = "login"
	}
	a.cloud.authOpen = true
	a.cloud.authMode = mode
	a.cloud.authAgreed = false
	a.cloud.authError = ""
	a.cloud.authNotice = ""
	a.cloud.authBusy = false
	a.cloud.authEmailCode = ""
	a.cloud.authCodeInfo = ""
	a.cloud.authCodeSending = false
	a.cloud.authCodeSentAt = time.Time{}
	a.cloud.authInviteLocked = false
	if mode == "register" && a.cloud.inviteLinkCode != "" {
		a.cloud.authInviteCode = a.cloud.inviteLinkCode
		a.cloud.authInviteLocked = true
	} else {
		a.cloud.authInviteCode = ""
	}
	a.redraw()
}

func (a *App) openAuthDialogForInvite(code string) {
	code = normalizeInviteCodeInput(code)
	a.cloud.inviteLinkCode = code
	a.openAuthDialog("register")
	if code != "" {
		a.cloud.authInviteCode = code
		a.cloud.authInviteLocked = true
	}
	a.redraw()
}

func (a *App) closeAuthDialog() {
	if a == nil {
		return
	}
	a.cloud.authOpen = false
	a.cloud.authPassword = ""
	a.cloud.authEmailCode = ""
	a.cloud.authCodeInfo = ""
	a.cloud.authCodeSending = false
	a.cloud.authAgreed = false
	a.cloud.authError = ""
	a.cloud.authBusy = false
	a.redraw()
}

func (a *App) switchAuthMode(mode string) {
	if a.cloud.authBusy {
		return
	}
	if mode != "register" && mode != "forgot" {
		mode = "login"
	}
	a.cloud.authMode = mode
	a.cloud.authError = ""
	a.cloud.authNotice = ""
	a.cloud.authPassword = ""
	a.cloud.authEmailCode = ""
	a.cloud.authCodeInfo = ""
	if mode == "register" && a.cloud.inviteLinkCode != "" {
		a.cloud.authInviteCode = a.cloud.inviteLinkCode
		a.cloud.authInviteLocked = true
	}
	a.redraw()
}

func (a *App) authEmailCodePurpose() string {
	if a.cloud.authMode == "register" {
		return "register"
	}
	return "reset_password"
}

func (a *App) authCodeCooldownRemaining() int {
	if a.cloud.authCodeSentAt.IsZero() {
		return 0
	}
	remain := 60 - int(time.Since(a.cloud.authCodeSentAt).Seconds())
	if remain < 0 {
		return 0
	}
	return remain
}

func (a *App) sendAuthEmailCode() {
	if a == nil || a.cloud.authCodeSending {
		return
	}
	mode := a.cloud.authMode
	if mode != "register" && mode != "forgot" {
		a.cloud.authError = "请先切换到注册或找回密码模式"
		a.redraw()
		return
	}
	email := validateCloudEmail(a.cloud.authEmail)
	if email == "" {
		a.cloud.authError = "请输入正确的邮箱地址"
		a.redraw()
		return
	}
	if a.authCodeCooldownRemaining() > 0 {
		return
	}
	purpose := a.authEmailCodePurpose()
	a.cloud.authCodeSending = true
	a.cloud.authError = ""
	a.cloud.authCodeInfo = ""
	a.redraw()
	go func() {
		msg, err := cloudRequestEmailCode(email, purpose)
		a.cloudApply(func() {
			a.cloud.authCodeSending = false
			if err != nil {
				a.cloud.authError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.authCodeSentAt = time.Now()
			if strings.TrimSpace(msg) == "" {
				msg = "验证码已发送，请查收邮箱（含垃圾邮件箱），10 分钟内有效。"
			}
			a.cloud.authCodeInfo = msg
			a.cloud.authError = ""
			a.redraw()
		})
	}()
}

func (a *App) submitAuth() {
	if a == nil || a.cloud.authBusy {
		return
	}
	mode := a.cloud.authMode
	if mode != "register" && mode != "forgot" {
		mode = "login"
	}
	email := validateCloudEmail(a.cloud.authEmail)
	if email == "" {
		a.cloud.authError = "请输入正确的邮箱地址"
		a.redraw()
		return
	}
	password := a.cloud.authPassword
	if len(password) < 8 {
		a.cloud.authError = "密码长度需为 8 到 128 位"
		a.redraw()
		return
	}
	if len(password) > 128 {
		a.cloud.authError = "密码长度不能超过 128 位"
		a.redraw()
		return
	}
	nickname := ""
	inviteCode := ""
	emailCode := strings.TrimSpace(a.cloud.authEmailCode)
	if mode == "forgot" {
		if emailCode == "" {
			a.cloud.authError = "请输入邮箱验证码"
			a.redraw()
			return
		}
		a.cloud.authBusy = true
		a.cloud.authError = ""
		a.cloud.authNotice = ""
		a.redraw()
		go func() {
			_, err := cloudResetPassword(email, emailCode, password)
			a.cloudApply(func() {
				a.cloud.authBusy = false
				if err != nil {
					a.cloud.authError = cloudErrorMessage(err)
					a.redraw()
					return
				}
				a.cloud.authMode = "login"
				a.cloud.authPassword = ""
				a.cloud.authEmailCode = ""
				a.cloud.authCodeInfo = ""
				a.cloud.authError = ""
				a.cloud.authNotice = "密码已重置，请使用新密码登录。"
				a.toast("密码已重置，请重新登录")
				a.redraw()
			})
		}()
		return
	}
	if mode == "register" {
		if strings.TrimSpace(a.cloud.authNickname) != "" {
			var err error
			nickname, err = validateCloudNickname(a.cloud.authNickname)
			if err != nil {
				a.cloud.authError = err.Error()
				a.redraw()
				return
			}
		}
		if strings.TrimSpace(a.cloud.authInviteCode) != "" {
			inviteCode = normalizeInviteCodeInput(a.cloud.authInviteCode)
			if len(inviteCode) != 6 {
				a.cloud.authError = "邀请码格式不正确，请核对后重试"
				a.redraw()
				return
			}
		}
		if a.remoteRequiresEmailCode() && emailCode == "" {
			a.cloud.authError = "当前注册需要邮箱验证码，请先获取并填写邮箱验证码"
			a.redraw()
			return
		}
		if !a.cloud.authAgreed {
			a.cloud.authError = "请先阅读并同意《用户协议》和《隐私政策》"
			a.redraw()
			return
		}
	}
	agreed := a.cloud.authAgreed
	agreementVersion := a.remoteAgreementVersion()
	a.cloud.authBusy = true
	a.cloud.authError = ""
	a.redraw()
	go func() {
		var res CloudAuthResult
		var err error
		if mode == "register" {
			res, err = cloudRegister(email, password, nickname, inviteCode, emailCode, agreed, agreementVersion)
		} else {
			res, err = cloudLogin(email, password)
		}
		a.cloudApply(func() {
			a.cloud.authBusy = false
			if err != nil {
				var ce *CloudError
				if errors.As(err, &ce) && ce.Code == "AGREEMENT_UPDATED" {
					// 服务端协议已更新：取消勾选并立即刷新云端协议，让用户重新阅读最新版。
					a.cloud.authAgreed = false
					a.cloud.authError = "用户协议已更新，正在刷新最新内容，请重新阅读并勾选同意。"
					a.redraw()
					go func() {
						if cfg, ferr := fetchRemoteAppConfig(); ferr == nil {
							a.cloudApply(func() {
								a.applyRemoteConfig(cfg, false)
								a.redraw()
							})
						}
					}()
					return
				}
				a.cloud.authError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.applyCloudAuth(res)
			a.cloud.authOpen = false
			a.cloud.authPassword = ""
			a.cloud.authEmailCode = ""
			a.cloud.authCodeInfo = ""
			a.cloud.authAgreed = false
			a.cloud.authError = ""
			a.cloud.authNotice = ""
			a.cloud.authEmail = res.User.Email
			if mode == "register" {
				a.status = "注册成功，已登录：" + cloudUserDisplayName(res.User)
				a.toast("注册成功，欢迎加入 TileMCU")
			} else {
				a.status = "已登录：" + cloudUserDisplayName(res.User)
				a.toast("欢迎回来，" + cloudUserDisplayName(res.User))
			}
			a.redraw()
			a.refreshCloudAsync(false)
		})
	}()
}

func (a *App) applyCloudAuth(res CloudAuthResult) {
	a.cloud.gen++
	a.cloud.refreshing = false
	a.cloud.projectsLoading = false
	a.cloud.inviteLoading = false
	a.cloud.token = res.Token
	setAICloudAuthToken(res.Token)
	a.cloud.expiresAt = res.ExpiresAt
	a.cloud.hasSession = true
	a.cloud.user = res.User
	a.cloud.nicknameDraft = res.User.Nickname
	a.cloud.projects = nil
	a.cloud.projectsLoaded = false
	a.cloud.projectsError = ""
	a.cloud.invite = nil
	a.cloud.inviteLoaded = false
	a.cloud.inviteError = ""
	a.cloud.refreshError = ""
	a.cloud.backupError = ""
	a.cloud.backupConflict = false
	a.cloud.activeID = ""
	a.cloud.activeBase = ""
	a.cloud.lastAutoSum = ""
	a.loadCloudLinks()
	a.saveCloudSession()
}

func (a *App) clearCloudLocalSession() {
	a.cloud.gen++
	a.cloud.token = ""
	setAICloudAuthToken("")
	a.cloud.expiresAt = ""
	a.cloud.hasSession = false
	a.cloud.user = CloudUser{}
	a.cloud.projects = nil
	a.cloud.projectsLoaded = false
	a.cloud.projectsError = ""
	a.cloud.invite = nil
	a.cloud.inviteLoaded = false
	a.cloud.inviteError = ""
	a.cloud.refreshing = false
	a.cloud.projectsLoading = false
	a.cloud.inviteLoading = false
	a.cloud.activeID = ""
	a.cloud.activeBase = ""
	a.cloud.lastAutoSum = ""
	a.cloud.links = map[string]cloudProjectLink{}
	a.cloud.backupError = ""
	a.cloud.backupConflict = false
	a.cloud.profileMsg = ""
	a.cloud.profileError = ""
	a.cloud.trashProjects = nil
	a.cloud.trashVersions = nil
	a.cloud.trashLoaded = false
	a.cloud.trashError = ""
	a.cloud.trashBusyID = ""
	a.cloud.compareFromID = ""
	a.cloud.compareToID = ""
	a.cloud.diffData = nil
	a.cloud.diffError = ""
	a.cloud.pwCurrent = ""
	a.cloud.pwNew = ""
	a.cloud.pwConfirm = ""
	a.cloud.pwMsg = ""
	a.cloud.pwError = ""
	a.cloud.fbLoaded = false
	a.cloud.fbTickets = nil
	a.cloud.fbError = ""
	a.cloud.fbMsg = ""
	a.cloud.diagMsg = ""
	cloudConfigRemove(cloudSessionConfigName)
	// Keep the per-user cloud_links file on disk; it is scoped by ownerUserId
	// and reloaded only when the same account logs in again.
}

func (a *App) logoutCloud() {
	if a == nil {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.clearCloudLocalSession()
	a.cloud.userCenterOpen = false
	a.cloud.authOpen = false
	a.cloud.authPassword = ""
	// 退出登录时丢弃尚未确认的“未保存修改”后续动作，避免旧弹窗在退出后重现。
	a.unsavedOpen = false
	a.unsavedLabel = ""
	a.unsavedAction = nil
	a.status = "已退出登录，本地工程不受影响"
	a.toast("已退出登录")
	a.redraw()
	if strings.TrimSpace(token) != "" {
		go func() {
			// Best-effort revoke; local logout already succeeded.
			_ = cloudLogout(token)
		}()
	}
	_ = gen
}

func (a *App) expireCloudSession(message string) {
	if a == nil {
		return
	}
	if strings.TrimSpace(message) == "" {
		message = "登录已过期，请重新登录"
	}
	a.clearCloudLocalSession()
	a.cloud.userCenterOpen = false
	a.cloud.authOpen = true
	a.cloud.authMode = "login"
	a.cloud.authError = ""
	a.cloud.authNotice = message
	a.cloud.authBusy = false
	a.unsavedOpen = false
	a.unsavedLabel = ""
	a.unsavedAction = nil
	a.status = message
	a.toast(message)
	a.redraw()
}

// ---- Refresh cloud data ----

func (a *App) refreshCloudAsync(showLoading bool) {
	if a == nil || !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" || a.cloud.refreshing {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.refreshing = true
	if showLoading {
		a.cloud.projectsLoading = true
		a.cloud.inviteLoading = true
	}
	go func() {
		var (
			me, listUser   CloudUser
			meErr, listErr error
			projects       []CloudProject
			invite         CloudInviteInfo
			inviteErr      error
		)
		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			me, meErr = cloudFetchMe(token)
		}()
		go func() {
			defer wg.Done()
			projects, listUser, listErr = cloudListProjects(token)
		}()
		go func() {
			defer wg.Done()
			invite, inviteErr = cloudFetchInvite(token)
		}()
		wg.Wait()
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.refreshing = false
			a.cloud.projectsLoading = false
			a.cloud.inviteLoading = false
			for _, err := range []error{meErr, listErr, inviteErr} {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
			}
			userUpdated := false
			if meErr == nil && me.UserID != "" {
				a.cloud.user = me
				a.cloud.nicknameDraft = me.Nickname
				userUpdated = true
			} else if listErr == nil && listUser.UserID != "" {
				a.cloud.user = listUser
				a.cloud.nicknameDraft = listUser.Nickname
				userUpdated = true
			}
			if listErr == nil {
				a.cloud.projects = projects
				a.cloud.projectsLoaded = true
				a.cloud.projectsError = ""
				a.reconcileCloudLinks()
			} else {
				a.cloud.projectsError = cloudErrorMessage(listErr)
			}
			if inviteErr == nil {
				inv := invite
				a.cloud.invite = &inv
				a.cloud.inviteLoaded = true
				a.cloud.inviteError = ""
			} else {
				a.cloud.inviteError = cloudErrorMessage(inviteErr)
			}
			if meErr == nil || listErr == nil || inviteErr == nil {
				a.cloud.lastRefreshAt = time.Now()
				a.cloud.refreshError = ""
			} else {
				a.cloud.refreshError = "云端数据刷新失败：" + cloudErrorMessage(meErr)
			}
			if userUpdated {
				a.saveCloudSession()
			}
			a.redraw()
		})
	}()
}

func cloudProjectVersionExists(p CloudProject, versionID string) bool {
	if versionID == "" {
		return false
	}
	for _, v := range p.Versions {
		if v.VersionID == versionID {
			return true
		}
	}
	return false
}

func (a *App) reconcileCloudLinks() {
	if len(a.cloud.links) == 0 {
		return
	}
	byID := map[string]CloudProject{}
	for _, p := range a.cloud.projects {
		byID[p.ProjectID] = p
	}
	changed := false
	currentKey := a.cloudLocalProjectKey()
	for key, link := range a.cloud.links {
		p, ok := byID[link.ProjectID]
		if !ok {
			continue
		}
		if link.LatestVersionID == "" || !cloudProjectVersionExists(p, link.LatestVersionID) {
			link.LatestVersionID = p.LatestVersionID
			a.cloud.links[key] = link
			changed = true
		}
		if link.Name != p.Name {
			link.Name = p.Name
			a.cloud.links[key] = link
			changed = true
		}
		if key == currentKey && link.ProjectID == a.cloud.activeID &&
			(a.cloud.activeBase == "" || !cloudProjectVersionExists(p, a.cloud.activeBase)) {
			a.cloud.activeBase = p.LatestVersionID
		}
	}
	if changed {
		a.saveCloudLinks()
	}
}

// ---- Profile actions ----

func (a *App) openUserCenter(tab string) {
	if a == nil {
		return
	}
	if !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" {
		a.openAuthDialog("login")
		return
	}
	if tab == "" {
		tab = cloudTabProfile
	}
	a.cloud.userCenterOpen = true
	a.cloud.userCenterTab = tab
	a.cloud.nicknameDraft = a.cloud.user.Nickname
	a.cloud.profileMsg = ""
	a.cloud.profileError = ""
	a.cloud.backupError = ""
	a.cloud.backupConflict = false
	a.cloud.pwMsg = ""
	a.cloud.pwError = ""
	switch tab {
	case cloudTabCloud, cloudTabInvite:
		a.refreshCloudAsync(false)
	case cloudTabTrash:
		a.loadCloudTrashAsync()
	case cloudTabFeedback:
		a.loadFeedbackAsync()
	}
	a.redraw()
}

func (a *App) selectUserCenterTab(tab string) {
	if a == nil {
		return
	}
	a.cloud.userCenterTab = tab
	a.cloud.profileMsg = ""
	a.cloud.profileError = ""
	switch tab {
	case cloudTabCloud, cloudTabInvite:
		a.refreshCloudAsync(false)
	case cloudTabTrash:
		a.loadCloudTrashAsync()
	case cloudTabFeedback:
		a.loadFeedbackAsync()
	}
	a.redraw()
}

func (a *App) closeUserCenter() {
	if a == nil {
		return
	}
	a.cloud.userCenterOpen = false
	a.redraw()
}

// claimCloudInviteCode 允许注册时未填写邀请码的用户补填一次邀请码。
func (a *App) claimCloudInviteCode() {
	if a == nil || a.cloud.inviteClaiming || !a.cloud.hasSession {
		return
	}
	code := normalizeInviteCodeInput(a.cloud.inviteClaimCode)
	a.cloud.inviteClaimMsg = ""
	a.cloud.inviteClaimErr = ""
	if len(code) != 6 {
		a.cloud.inviteClaimErr = "邀请码格式不正确，请填写 6 位邀请码"
		a.redraw()
		return
	}
	if a.cloud.user.InvitedByUserID != "" {
		a.cloud.inviteClaimErr = "你已经填写过邀请码，不能重复补填"
		a.redraw()
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.inviteClaiming = true
	a.redraw()
	go func() {
		res, err := cloudClaimInviteCode(token, code)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.inviteClaiming = false
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.inviteClaimErr = cloudErrorMessage(err)
				a.redraw()
				return
			}
			if res.User.UserID != "" {
				a.cloud.user = res.User
			}
			inv := res.Invite
			a.cloud.invite = &inv
			a.cloud.inviteLoaded = true
			a.cloud.inviteError = ""
			a.cloud.inviteClaimCode = ""
			a.cloud.inviteClaimMsg = fmt.Sprintf("补填成功：你已获得 +%d 个工程份额", res.InviteeRewardProjects)
			a.saveCloudSession()
			a.toast(a.cloud.inviteClaimMsg)
			a.redraw()
		})
	}()
}

func (a *App) saveCloudProfile() {
	if a == nil || a.cloud.profileSaving || !a.cloud.hasSession {
		return
	}
	nick, err := validateCloudNickname(a.cloud.nicknameDraft)
	if err != nil {
		a.cloud.profileError = err.Error()
		a.cloud.profileMsg = ""
		a.redraw()
		return
	}
	if nick == strings.TrimSpace(a.cloud.user.Nickname) {
		a.cloud.profileMsg = "昵称没有变化"
		a.cloud.profileError = ""
		a.redraw()
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.profileSaving = true
	a.cloud.profileError = ""
	a.cloud.profileMsg = ""
	a.redraw()
	go func() {
		user, err := cloudUpdateNickname(token, nick)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.profileSaving = false
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.profileError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.user = user
			a.cloud.nicknameDraft = user.Nickname
			a.cloud.profileMsg = "资料已保存"
			a.saveCloudSession()
			a.toast("个人资料已更新")
			a.redraw()
		})
	}()
}

// ---- Account security ----

func (a *App) changeCloudPassword() {
	if a == nil || a.cloud.pwSaving || !a.cloud.hasSession {
		return
	}
	current := a.cloud.pwCurrent
	newPw := a.cloud.pwNew
	confirm := a.cloud.pwConfirm
	a.cloud.pwMsg = ""
	a.cloud.pwError = ""
	switch {
	case current == "":
		a.cloud.pwError = "请输入当前密码"
	case len(newPw) < 8 || len(newPw) > 128:
		a.cloud.pwError = "新密码长度需为 8 到 128 位"
	case newPw != confirm:
		a.cloud.pwError = "两次输入的新密码不一致"
	case newPw == current:
		a.cloud.pwError = "新密码不能与当前密码相同"
	}
	if a.cloud.pwError != "" {
		a.redraw()
		return
	}
	token := a.cloud.token
	email := a.cloud.user.Email
	gen := a.cloud.gen
	a.cloud.pwSaving = true
	a.redraw()
	go func() {
		msg, err := cloudChangePassword(token, email, current, newPw)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.pwSaving = false
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.pwError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.pwCurrent = ""
			a.cloud.pwNew = ""
			a.cloud.pwConfirm = ""
			if strings.TrimSpace(msg) == "" {
				msg = "密码已修改，下次登录请使用新密码。"
			}
			a.cloud.pwMsg = msg
			a.toast("密码修改成功")
			a.redraw()
		})
	}()
}

// ---- Account deactivation ----

func (a *App) openCloudDeactivateDialog() {
	if a == nil || !a.cloud.hasSession {
		return
	}
	a.cloud.deactivateOpen = true
	a.cloud.deactivatePassword = ""
	a.cloud.deactivateError = ""
	a.cloud.deactivateBusy = false
	a.redraw()
}

func (a *App) closeCloudDeactivateDialog() {
	if a == nil || a.cloud.deactivateBusy {
		return
	}
	a.cloud.deactivateOpen = false
	a.cloud.deactivatePassword = ""
	a.cloud.deactivateError = ""
	a.redraw()
}

func (a *App) submitCloudDeactivate() {
	if a == nil || !a.cloud.hasSession || a.cloud.deactivateBusy {
		return
	}
	password := a.cloud.deactivatePassword
	if password == "" {
		a.cloud.deactivateError = "请输入当前密码以确认注销"
		a.redraw()
		return
	}
	token := a.cloud.token
	email := a.cloud.user.Email
	gen := a.cloud.gen
	a.cloud.deactivateBusy = true
	a.cloud.deactivateError = ""
	a.redraw()
	go func() {
		msg, err := cloudDeactivateAccount(token, email, password)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			if err != nil {
				a.cloud.deactivateBusy = false
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.deactivateError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.clearCloudLocalSession()
			a.cloud.deactivateOpen = false
			a.cloud.deactivatePassword = ""
			a.cloud.deactivateError = ""
			a.cloud.deactivateBusy = false
			a.cloud.userCenterOpen = false
			a.unsavedOpen = false
			a.unsavedLabel = ""
			a.unsavedAction = nil
			if strings.TrimSpace(msg) == "" {
				msg = "账号已注销。旧账号已停用，云端数据仍保留；你可以使用同一邮箱重新注册。"
			}
			a.cloud.authOpen = true
			a.cloud.authMode = "register"
			a.cloud.authEmail = email
			a.cloud.authPassword = ""
			a.cloud.authNickname = ""
			a.cloud.authInviteCode = ""
			a.cloud.authInviteLocked = false
			if a.cloud.inviteLinkCode != "" {
				a.cloud.authInviteCode = a.cloud.inviteLinkCode
				a.cloud.authInviteLocked = true
			}
			a.cloud.authEmailCode = ""
			a.cloud.authAgreed = false
			a.cloud.authError = ""
			a.cloud.authNotice = msg
			a.cloud.authBusy = false
			a.status = "账号已注销，可使用同一邮箱重新注册"
			a.toast("账号已注销")
			a.redraw()
		})
	}()
}

// ---- Trash (recycle bin) ----

func (a *App) loadCloudTrashAsync() {
	if a == nil || !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" || a.cloud.trashLoading {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.trashLoading = true
	a.cloud.trashError = ""
	a.redraw()
	go func() {
		trash, err := cloudFetchTrash(token)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.trashLoading = false
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.trashError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.trashProjects = trash.Projects
			a.cloud.trashVersions = trash.Versions
			if trash.User.UserID != "" {
				a.cloud.user = trash.User
				a.saveCloudSession()
			}
			a.cloud.trashLoaded = true
			a.cloud.trashError = ""
			a.redraw()
		})
	}()
}

func (a *App) restoreTrashProject(projectID string) {
	if !a.cloud.hasSession || a.cloud.trashBusyID != "" {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.trashBusyID = "restore:" + projectID
	a.redraw()
	go func() {
		_, user, err := cloudRestoreTrashProject(token, projectID)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.trashBusyID = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.trashError = "恢复云端工程失败：" + cloudErrorMessage(err)
				a.toast(a.cloud.trashError)
				a.redraw()
				return
			}
			if user.UserID != "" {
				a.cloud.user = user
				a.saveCloudSession()
			}
			a.toast("已恢复到云端工程列表")
			a.loadCloudTrashAsync()
			a.refreshCloudAsync(false)
		})
	}()
}

func (a *App) confirmPurgeTrashProject(item CloudProject) {
	a.cloud.confirmOpen = true
	a.cloud.confirmTitle = "彻底删除云端工程"
	a.cloud.confirmMessage = fmt.Sprintf("确定彻底删除回收站中的工程「%s」吗？\n该工程及其中 %d 个备份版本将被永久删除，无法恢复。", item.Name, item.VersionCount)
	a.cloud.confirmLabel = "彻底删除"
	a.cloud.confirmDanger = true
	projectID := item.ProjectID
	a.cloud.confirmAction = func() { a.startPurgeTrashProject(projectID) }
	a.redraw()
}

func (a *App) startPurgeTrashProject(projectID string) {
	if !a.cloud.hasSession || a.cloud.trashBusyID != "" {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.trashBusyID = "purge:" + projectID
	a.redraw()
	go func() {
		user, err := cloudPurgeTrashProject(token, projectID)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.trashBusyID = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.trashError = "彻底删除失败：" + cloudErrorMessage(err)
				a.toast(a.cloud.trashError)
				a.redraw()
				return
			}
			if user.UserID != "" {
				a.cloud.user = user
				a.saveCloudSession()
			}
			a.toast("已彻底删除云端工程")
			a.loadCloudTrashAsync()
		})
	}()
}

func (a *App) restoreTrashBackup(projectID, versionID string) {
	if !a.cloud.hasSession || a.cloud.trashBusyID != "" {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.trashBusyID = "restore:" + versionID
	a.redraw()
	go func() {
		_, _, user, err := cloudRestoreTrashBackup(token, projectID, versionID)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.trashBusyID = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.trashError = "恢复备份版本失败：" + cloudErrorMessage(err)
				a.toast(a.cloud.trashError)
				a.redraw()
				return
			}
			if user.UserID != "" {
				a.cloud.user = user
				a.saveCloudSession()
			}
			a.toast("已恢复备份版本")
			a.loadCloudTrashAsync()
			a.refreshCloudAsync(false)
		})
	}()
}

func (a *App) confirmPurgeTrashBackup(item CloudTrashProjectVersion) {
	label := strings.TrimSpace(item.Label)
	if label == "" {
		label = formatCloudTime(item.CreatedAt)
	}
	a.cloud.confirmOpen = true
	a.cloud.confirmTitle = "彻底删除备份版本"
	a.cloud.confirmMessage = fmt.Sprintf("确定彻底删除工程「%s」的备份版本「%s」吗？\n删除后无法恢复。", item.ProjectName, label)
	a.cloud.confirmLabel = "彻底删除"
	a.cloud.confirmDanger = true
	projectID, versionID := item.ProjectID, item.VersionID
	a.cloud.confirmAction = func() { a.startPurgeTrashBackup(projectID, versionID) }
	a.redraw()
}

func (a *App) startPurgeTrashBackup(projectID, versionID string) {
	if !a.cloud.hasSession || a.cloud.trashBusyID != "" {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.trashBusyID = "purge:" + versionID
	a.redraw()
	go func() {
		user, err := cloudPurgeTrashBackup(token, projectID, versionID)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.trashBusyID = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.trashError = "彻底删除失败：" + cloudErrorMessage(err)
				a.toast(a.cloud.trashError)
				a.redraw()
				return
			}
			if user.UserID != "" {
				a.cloud.user = user
				a.saveCloudSession()
			}
			a.toast("已彻底删除备份版本")
			a.loadCloudTrashAsync()
		})
	}()
}

// ---- Version compare & rollback ----

func (a *App) toggleCompareVersion(proj CloudProject, versionID string) {
	if a.cloud.compareToID == versionID {
		a.cloud.compareToID = ""
	} else if a.cloud.compareFromID == versionID {
		a.cloud.compareFromID = a.cloud.compareToID
		a.cloud.compareToID = ""
	} else if a.cloud.compareFromID == "" {
		a.cloud.compareFromID = versionID
	} else if a.cloud.compareToID == "" {
		a.cloud.compareToID = versionID
	} else {
		a.cloud.compareFromID = a.cloud.compareToID
		a.cloud.compareToID = versionID
	}
	a.cloud.diffData = nil
	a.cloud.diffError = ""
	if a.cloud.compareFromID != "" && a.cloud.compareToID != "" {
		a.startCompareCloudVersions(proj)
	}
	a.redraw()
}

func (a *App) startCompareCloudVersions(proj CloudProject) {
	if a == nil || a.cloud.diffBusy || !a.cloud.hasSession {
		return
	}
	fromID, toID := a.cloud.compareFromID, a.cloud.compareToID
	if fromID == "" || toID == "" {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.diffBusy = true
	a.cloud.diffError = ""
	a.cloud.diffData = nil
	a.redraw()
	go func() {
		diff, err := cloudDiffBackups(token, proj.ProjectID, fromID, toID)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.diffBusy = false
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.diffError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.diffData = &diff
			a.redraw()
		})
	}()
}

func (a *App) confirmRollbackCloudVersion(proj CloudProject, ver CloudVersion) {
	label := strings.TrimSpace(ver.Label)
	if label == "" {
		label = formatCloudTime(ver.CreatedAt)
	}
	a.cloud.confirmOpen = true
	a.cloud.confirmTitle = "回滚到历史版本"
	a.cloud.confirmMessage = fmt.Sprintf("确定把工程「%s」回滚到版本「%s」吗？\n系统会把该版本复制为一个新的最新版本，不会删除其他历史版本；如当前版本与目标内容一致则不会重复创建。", proj.Name, label)
	a.cloud.confirmLabel = "确认回滚"
	a.cloud.confirmDanger = false
	project := proj
	version := ver
	a.cloud.confirmAction = func() { a.startRollbackCloudVersion(project, version) }
	a.redraw()
}

func (a *App) startRollbackCloudVersion(proj CloudProject, ver CloudVersion) {
	if a == nil || !a.cloud.hasSession || a.cloud.rollbackID != "" {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.rollbackID = ver.VersionID
	a.cloud.backupError = ""
	a.cloud.backupMsg = ""
	a.redraw()
	go func() {
		res, err := cloudRollbackBackup(token, proj.ProjectID, ver.VersionID, "回滚至 "+versionDisplayName(ver))
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.rollbackID = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.backupError = "回滚失败：" + cloudErrorMessage(err)
				a.toast(a.cloud.backupError)
				a.redraw()
				return
			}
			if res.User.UserID != "" {
				a.cloud.user = res.User
				a.saveCloudSession()
			}
			a.upsertCloudProject(res.Project)
			a.cloud.projectsLoaded = true
			if a.cloud.links != nil {
				for key, link := range a.cloud.links {
					if link.ProjectID == res.Project.ProjectID {
						link.LatestVersionID = res.Project.LatestVersionID
						a.cloud.links[key] = link
					}
				}
				a.saveCloudLinks()
			}
			if res.Deduplicated {
				a.cloud.backupMsg = "当前最新版本已与所选版本内容一致，无需重复回滚"
			} else {
				a.cloud.backupMsg = "已回滚，并生成新的最新版本"
			}
			a.cloud.diffData = nil
			a.cloud.compareFromID = ""
			a.cloud.compareToID = ""
			a.toast(a.cloud.backupMsg)
			a.redraw()
		})
	}()
}

// ---- Feedback & diagnostics ----

func (a *App) loadFeedbackAsync() {
	if a == nil || !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" || a.cloud.fbLoading {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.fbLoading = true
	a.cloud.fbError = ""
	a.redraw()
	go func() {
		tickets, err := cloudListFeedback(token)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.fbLoading = false
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.fbError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.fbTickets = tickets
			a.cloud.fbLoaded = true
			a.redraw()
		})
	}()
}

func cloudPlatformName() string {
	if isBrowserRuntime() {
		return "web"
	}
	return "desktop"
}

func (a *App) collectDiagnosticsSnapshot() map[string]any {
	logs := []string{
		fmt.Sprintf("appVersion=%s platform=%s project=%s", appVersion, cloudPlatformName(), a.projectPath),
	}
	if raw, ok := cloudConfigRead(filepath.Join("logs", "crash.log")); ok {
		lines := strings.Split(string(raw), "\n")
		if len(lines) > 40 {
			lines = lines[len(lines)-40:]
		}
		logs = append(logs, lines...)
	}
	return map[string]any{
		"appVersion": strings.TrimSpace(appVersion),
		"platform":   cloudPlatformName(),
		"logs":       logs,
	}
}

func (a *App) submitCloudFeedback() {
	if a == nil || a.cloud.fbSending {
		return
	}
	if !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" {
		a.openAuthDialog("login")
		return
	}
	title := strings.TrimSpace(a.cloud.fbTitle)
	content := strings.TrimSpace(a.cloud.fbContent)
	if title == "" || content == "" {
		a.cloud.fbError = "请填写反馈标题和详细描述"
		a.redraw()
		return
	}
	category := strings.TrimSpace(a.cloud.fbCategory)
	if category == "" {
		category = "其他"
	}
	token := a.cloud.token
	gen := a.cloud.gen
	payload := map[string]any{
		"category":    category,
		"title":       title,
		"content":     content,
		"contact":     strings.TrimSpace(a.cloud.fbContact),
		"appVersion":  strings.TrimSpace(appVersion),
		"platform":    cloudPlatformName(),
		"diagnostics": a.collectDiagnosticsSnapshot(),
	}
	a.cloud.fbSending = true
	a.cloud.fbError = ""
	a.cloud.fbMsg = ""
	a.redraw()
	go func() {
		ticket, err := cloudSubmitFeedback(token, payload)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.fbSending = false
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.fbError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.fbTitle = ""
			a.cloud.fbContent = ""
			a.cloud.fbContact = ""
			a.cloud.fbMsg = "工单已提交，编号 " + ticket.ID + "，管理员回复后会显示在这里。"
			a.cloud.fbTickets = append([]CloudFeedbackTicket{ticket}, a.cloud.fbTickets...)
			a.cloud.fbLoaded = true
			a.toast("反馈已提交")
			a.redraw()
		})
	}()
}

func (a *App) replyCloudFeedback(ticketID string) {
	if a == nil || a.cloud.replyBusy != "" || !a.cloud.hasSession {
		return
	}
	msg := strings.TrimSpace(a.cloud.replyDraftText)
	if msg == "" {
		return
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.replyBusy = ticketID
	a.redraw()
	go func() {
		ticket, err := cloudReplyFeedback(token, ticketID, msg)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.replyBusy = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.fbError = "补充回复失败：" + cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.replyTargetID = ""
			a.cloud.replyDraftText = ""
			for i := range a.cloud.fbTickets {
				if a.cloud.fbTickets[i].ID == ticket.ID {
					a.cloud.fbTickets[i] = ticket
					break
				}
			}
			a.toast("已补充回复")
			a.redraw()
		})
	}()
}

func (a *App) reportCloudDiagnosticAsync(kind, message, stack string) {
	if a == nil || strings.TrimSpace(message) == "" {
		return
	}
	token := a.cloud.token
	snapshot := map[string]any{
		"kind":       kind,
		"message":    message,
		"stack":      stack,
		"appVersion": strings.TrimSpace(appVersion),
		"platform":   cloudPlatformName(),
		"deviceId":   a.remote.deviceID,
		"logs":       a.collectDiagnosticsSnapshot()["logs"],
	}
	go func() {
		_, _ = cloudSubmitDiagnostic(token, snapshot)
	}()
}

func (a *App) sendManualDiagnosticReport() {
	if a == nil || a.cloud.diagSending {
		return
	}
	a.cloud.diagSending = true
	a.cloud.diagMsg = ""
	a.cloud.fbError = ""
	a.redraw()
	go func() {
		_, err := cloudSubmitDiagnostic(a.cloud.token, map[string]any{
			"kind":       "manual",
			"message":    "用户手动上报诊断日志",
			"appVersion": strings.TrimSpace(appVersion),
			"platform":   cloudPlatformName(),
			"deviceId":   a.remote.deviceID,
			"logs":       a.collectDiagnosticsSnapshot()["logs"],
		})
		a.cloudApply(func() {
			a.cloud.diagSending = false
			if err != nil {
				a.cloud.fbError = "诊断日志上报失败：" + cloudErrorMessage(err)
				a.redraw()
				return
			}
			a.cloud.diagMsg = "诊断日志已上报，感谢你的反馈。"
			a.toast("诊断日志已上报")
			a.redraw()
		})
	}()
}

// ---- Cloud backup actions ----

func (a *App) cloudHasBackupSource() bool {
	if a == nil || a.proj == nil {
		return false
	}
	if !a.homeOpen {
		return true
	}
	return a.home.hasActiveEditor || strings.TrimSpace(a.projectPath) != "" || a.recoveredDraftAtStartup
}

func cloudBackupLabelOrAuto(label string) string {
	if strings.TrimSpace(label) != "" {
		return label
	}
	return time.Now().Format("01-02 15:04")
}

func (a *App) backupCurrentProjectToCloud(force bool) {
	a.startCloudBackup(force, strings.TrimSpace(a.cloud.backupLabel), false)
}

func (a *App) startCloudBackup(force bool, label string, silent bool) {
	if a == nil || a.cloud.backupBusy {
		return
	}
	if !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" {
		if !silent {
			a.openAuthDialog("login")
		}
		return
	}
	if !a.cloudHasBackupSource() || a.proj == nil {
		if !silent {
			a.toast("请先打开一个本地工程或新建工程，再备份到云端")
		}
		return
	}
	if label == "" {
		label = cloudBackupLabelOrAuto("")
	}
	key := a.cloudLocalProjectKey()
	baseVersionID := ""
	if !force {
		baseVersionID = a.cloud.activeBase
		if baseVersionID == "" {
			if link, ok := a.cloud.links[key]; ok {
				baseVersionID = link.LatestVersionID
			}
		}
	}
	projectID := a.cloudProjectIDForCurrent(false)
	if projectID == "" {
		projectID = generateCloudProjectID()
		// 先把待上传的 projectId 绑定到当前工程：即使本次上传因网络失败，
		// 下次重试也会继续写入同一个云端工程，而不是不断生成新工程。
		if key != "" {
			if a.cloud.links == nil {
				a.cloud.links = map[string]cloudProjectLink{}
			}
			a.cloud.links[key] = cloudProjectLink{
				ProjectID:       projectID,
				LatestVersionID: baseVersionID,
				Name:            a.proj.Name,
				UpdatedAt:       time.Now().Format(time.RFC3339),
			}
			a.saveCloudLinks()
		}
	}
	proj := a.proj
	req := CloudBackupRequest{
		Project:       proj,
		Name:          proj.Name,
		Chip:          proj.Chip,
		Label:         label,
		BaseVersionID: baseVersionID,
		Force:         force,
	}
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.backupBusy = true
	if !silent {
		a.cloud.backupError = ""
		a.cloud.backupMsg = ""
		a.cloud.backupConflict = false
	}
	a.redraw()
	go func() {
		res, err := cloudUploadBackup(token, projectID, req)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.backupBusy = false
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				if cloudErrorCode(err) == "VERSION_CONFLICT" {
					// 版本冲突后清掉本地基版本，下次保存/刷新时跟随云端最新版本。
					a.cloud.activeBase = ""
					a.cloud.backupConflict = true
					a.cloud.backupError = cloudErrorMessage(err)
					if !silent {
						a.toast(a.cloud.backupError)
					}
					a.redraw()
					a.refreshCloudAsync(false)
					return
				}
				a.cloud.backupError = cloudErrorMessage(err)
				if !silent {
					a.status = "云备份失败：" + a.cloud.backupError
					a.toast("云备份失败：" + a.cloud.backupError)
				}
				a.redraw()
				return
			}
			a.applyCloudBackupResult(res, key, silent)
		})
	}()
}

func (a *App) applyCloudBackupResult(res CloudBackupResult, key string, silent bool) {
	a.cloud.backupBusy = false
	a.cloud.backupConflict = false
	a.cloud.backupError = ""
	if res.Deduplicated {
		a.cloud.backupMsg = "内容与云端最新版本一致，已复用现有版本（增量去重）"
	} else {
		a.cloud.backupMsg = "已备份到云端 · " + formatCloudRelative(res.Version.CreatedAt)
	}
	if res.User.UserID != "" {
		a.cloud.user = res.User
		a.cloud.nicknameDraft = res.User.Nickname
		a.saveCloudSession()
	}
	if key == "" {
		key = a.cloudLocalProjectKey()
	}
	currentKey := a.cloudLocalProjectKey()
	if key != "" {
		if a.cloud.links == nil {
			a.cloud.links = map[string]cloudProjectLink{}
		}
		a.cloud.links[key] = cloudProjectLink{
			ProjectID:       res.Project.ProjectID,
			LatestVersionID: res.Project.LatestVersionID,
			Name:            res.Project.Name,
			UpdatedAt:       res.Project.UpdatedAt,
		}
		a.saveCloudLinks()
	}
	if key == currentKey {
		a.cloud.activeID = res.Project.ProjectID
		a.cloud.activeBase = res.Project.LatestVersionID
		a.cloud.lastAutoSum = projectDigest(a.proj)
	}
	a.upsertCloudProject(res.Project)
	a.cloud.projectsLoaded = true
	if silent {
		a.status = "已自动云备份：" + res.Project.Name
	} else {
		a.status = "云备份成功：" + res.Project.Name
		a.cloud.backupLabel = ""
		a.toast("已备份到云端「" + res.Project.Name + "」")
	}
	a.redraw()
}

func (a *App) upsertCloudProject(p CloudProject) {
	found := false
	for i := range a.cloud.projects {
		if a.cloud.projects[i].ProjectID == p.ProjectID {
			a.cloud.projects[i] = p
			found = true
			break
		}
	}
	if !found {
		a.cloud.projects = append(a.cloud.projects, p)
	}
	sort.SliceStable(a.cloud.projects, func(i, j int) bool {
		return a.cloud.projects[i].UpdatedAt > a.cloud.projects[j].UpdatedAt
	})
}

func (a *App) autoCloudBackupAfterSave() {
	if a == nil || !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" || !a.cloud.autoBackup {
		return
	}
	if a.homeOpen || a.proj == nil || a.cloud.backupBusy {
		return
	}
	policy := a.remoteBackupPolicy()
	if a.remote.loaded && !policy.AutoBackupEnabled {
		// 管理员在云控里关闭了自动备份策略时，仍保留手动备份与本地开关状态。
		return
	}
	interval := time.Duration(policy.AutoBackupIntervalMinutes) * time.Minute
	if !a.cloud.lastAutoAt.IsZero() && interval > 0 && time.Since(a.cloud.lastAutoAt) < interval {
		return
	}
	digest := projectDigest(a.proj)
	if digest != "" && digest == a.cloud.lastAutoSum {
		return
	}
	a.cloud.lastAutoAt = time.Now()
	a.startCloudBackup(false, "自动备份", true)
}

func (a *App) requestRestoreCloudBackup(proj CloudProject, ver CloudVersion) {
	if a == nil {
		return
	}
	if !a.cloud.hasSession || strings.TrimSpace(a.cloud.token) == "" {
		a.openAuthDialog("login")
		return
	}
	start := func() { a.startRestoreCloudBackup(proj, ver) }
	if a.projectDirty {
		a.guardUnsaved("从云端恢复工程「"+proj.Name+"」（会替换当前工程）", start)
		a.redraw()
		return
	}
	start()
}

func (a *App) startRestoreCloudBackup(proj CloudProject, ver CloudVersion) {
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.restoringID = ver.VersionID
	a.cloud.backupError = ""
	a.cloud.backupMsg = ""
	a.redraw()
	go func() {
		raw, err := cloudDownloadBackup(token, proj.ProjectID, ver.VersionID)
		var p *Project
		if err == nil {
			p, err = DecodeProjectFileWithChipCatalog(raw, a.ensureChipCatalogForOpen)
		}
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.restoringID = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				msg := "恢复云端工程失败：" + cloudErrorMessage(err)
				a.cloud.backupError = msg
				a.status = msg
				a.toast(msg)
				a.redraw()
				return
			}
			a.pushUndo()
			status := "已从云端恢复工程：「" + proj.Name + "」"
			a.adoptProject(p, "", status, 1)
			// 恢复出的工程先作为未落盘工程保存在本地，同时关联云端 projectId，
			// 下次一键备份会直接更新同一个云端工程。
			a.cloud.activeID = proj.ProjectID
			a.cloud.activeBase = proj.LatestVersionID
			if a.cloud.links == nil {
				a.cloud.links = map[string]cloudProjectLink{}
			}
			key := a.cloudLocalProjectKey()
			a.cloud.links[key] = cloudProjectLink{
				ProjectID:       proj.ProjectID,
				LatestVersionID: proj.LatestVersionID,
				Name:            proj.Name,
				UpdatedAt:       proj.UpdatedAt,
			}
			a.saveCloudLinks()
			a.rememberLastSession()
			if err := a.writeAutoSaveDraft(projectDigest(a.proj)); err == nil {
				a.autoSaveLastDigest = projectDigest(a.proj)
			}
			a.cloud.userCenterOpen = false
			a.cloud.confirmOpen = false
			a.cloud.backupError = ""
			a.cloud.backupMsg = ""
			a.templateOpen = false
			a.homeOpen = false
			a.home.hasActiveEditor = true
			a.status = status
			a.toast("已恢复云端工程「" + proj.Name + "」")
			a.redraw()
		})
	}()
}

func (a *App) confirmDeleteCloudProject(proj CloudProject) {
	a.cloud.confirmOpen = true
	a.cloud.confirmTitle = "删除云端工程"
	a.cloud.confirmMessage = fmt.Sprintf("确定删除云端工程「%s」吗？\n该工程及 %d 个备份版本会移入云端回收站，可在回收站中恢复或彻底删除；本地工程文件不受影响。", proj.Name, proj.VersionCount)
	a.cloud.confirmLabel = "删除云端工程"
	a.cloud.confirmDanger = true
	project := proj
	a.cloud.confirmAction = func() {
		a.startDeleteCloudProject(project)
	}
	a.redraw()
}

func (a *App) startDeleteCloudProject(proj CloudProject) {
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.deletingID = proj.ProjectID
	a.cloud.backupError = ""
	a.redraw()
	go func() {
		err := cloudDeleteProject(token, proj.ProjectID)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.deletingID = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.backupError = "删除云端工程失败：" + cloudErrorMessage(err)
				a.toast(a.cloud.backupError)
				a.redraw()
				return
			}
			out := make([]CloudProject, 0, len(a.cloud.projects))
			for _, p := range a.cloud.projects {
				if p.ProjectID != proj.ProjectID {
					out = append(out, p)
				}
			}
			a.cloud.projects = out
			if a.cloud.activeID == proj.ProjectID {
				a.cloud.activeID = ""
				a.cloud.activeBase = ""
			}
			for key, link := range a.cloud.links {
				if link.ProjectID == proj.ProjectID {
					delete(a.cloud.links, key)
				}
			}
			a.saveCloudLinks()
			if a.cloud.user.ProjectCount > 0 {
				a.cloud.user.ProjectCount--
			}
			a.cloud.user.BackupCount -= proj.VersionCount
			if a.cloud.user.BackupCount < 0 {
				a.cloud.user.BackupCount = 0
			}
			a.cloud.user.UsedBytes -= proj.TotalBytes
			if a.cloud.user.UsedBytes < 0 {
				a.cloud.user.UsedBytes = 0
			}
			a.cloud.user.RemainingBytes = a.cloud.user.QuotaBytes - a.cloud.user.UsedBytes
			if a.cloud.user.RemainingBytes < 0 {
				a.cloud.user.RemainingBytes = 0
			}
			a.saveCloudSession()
			a.toast("已删除云端工程「" + proj.Name + "」")
			a.redraw()
			a.refreshCloudAsync(false)
		})
	}()
}

func (a *App) confirmDeleteCloudBackup(proj CloudProject, ver CloudVersion) {
	label := strings.TrimSpace(ver.Label)
	if label == "" {
		label = formatCloudTime(ver.CreatedAt)
	}
	a.cloud.confirmOpen = true
	a.cloud.confirmTitle = "删除云端备份版本"
	a.cloud.confirmMessage = fmt.Sprintf("确定删除工程「%s」的备份版本「%s」吗？\n该版本会移入云端回收站，可在回收站中恢复或彻底删除，其他版本不受影响。", proj.Name, label)
	a.cloud.confirmLabel = "删除此版本"
	a.cloud.confirmDanger = true
	project := proj
	version := ver
	a.cloud.confirmAction = func() {
		a.startDeleteCloudBackup(project, version)
	}
	a.redraw()
}

func (a *App) startDeleteCloudBackup(proj CloudProject, ver CloudVersion) {
	token := a.cloud.token
	gen := a.cloud.gen
	a.cloud.deletingID = ver.VersionID
	a.cloud.backupError = ""
	a.redraw()
	go func() {
		err := cloudDeleteBackup(token, proj.ProjectID, ver.VersionID)
		a.cloudApply(func() {
			if gen != a.cloud.gen || !a.cloud.hasSession {
				return
			}
			a.cloud.deletingID = ""
			if err != nil {
				if isCloudAuthError(err) {
					a.expireCloudSession(cloudErrorMessage(err))
					return
				}
				a.cloud.backupError = "删除备份版本失败：" + cloudErrorMessage(err)
				a.toast(a.cloud.backupError)
				a.redraw()
				return
			}
			a.toast("已删除备份版本")
			a.redraw()
			a.refreshCloudAsync(false)
		})
	}()
}

func (a *App) closeCloudConfirm() {
	a.cloud.confirmOpen = false
	a.cloud.confirmAction = nil
	a.redraw()
}

func (a *App) runCloudConfirm() {
	action := a.cloud.confirmAction
	a.cloud.confirmOpen = false
	a.cloud.confirmAction = nil
	if action != nil {
		action()
	}
	a.redraw()
}

// ---- Home / editor navigation ----

const (
	homeSectionRecent = "recent"
	homeSectionCloud  = "cloud"
	homeSectionLocal  = "local"
	homeSectionInvite = "invite"
	homeSectionHelp   = "help"
)

func (a *App) resetHomeSearch() {
	a.home.query = ""
}

// showHome enters the project guide page. It is called at startup after a
// normal close (or when no session to restore exists) and by the editor's
// "导览台" button.
func (a *App) showHome() {
	if a == nil {
		return
	}
	a.homeOpen = true
	if a.home.section == "" {
		a.home.section = homeSectionRecent
	}
	a.reloadRecentProjects()
	a.redraw()
}

// returnToHome keeps the open project alive in memory and shows the guide.
func (a *App) returnToHome() {
	if a == nil {
		return
	}
	if !a.homeOpen {
		a.home.hasActiveEditor = true
	}
	a.homeOpen = true
	if a.home.section == "" {
		a.home.section = homeSectionRecent
	}
	a.reloadRecentProjects()
	if a.cloud.hasSession {
		a.refreshCloudAsync(false)
	}
	a.redraw()
}

func (a *App) enterEditor() {
	if a == nil {
		return
	}
	a.homeOpen = false
	a.home.hasActiveEditor = true
	a.redraw()
}

func (a *App) homeSelectSection(section string) {
	switch section {
	case homeSectionRecent, homeSectionCloud, homeSectionLocal, homeSectionInvite, homeSectionHelp:
	default:
		return
	}
	a.home.section = section
	if (section == homeSectionCloud || section == homeSectionInvite) && a.cloud.hasSession {
		a.refreshCloudAsync(false)
	}
	if section == homeSectionHelp && a.cloud.hasSession {
		a.loadFeedbackAsync()
	}
	a.redraw()
}

func (a *App) homeStartNew() {
	a.guardUnsaved("新建工程（会替换当前工程）", func() {
		a.startTemplates()
	})
}

func (a *App) homeStartOpen() {
	a.startOpenProject()
}

func (a *App) homeHasLocalEntry() bool {
	return len(a.recentProjects) > 0
}
