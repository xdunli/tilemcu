package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// TileMCU 用户系统与云备份 API 客户端。
//
// 后端部署在 EdgeOne Makers（海外区 ap-singapore），元数据存 Neon Postgres，
// 工程 JSON 备份存 EdgeOne Blob。桌面端走 net/http，浏览器 WASM 端走 fetch。
const (
	tileMCUAPIBaseDefault = "https://api.tilemcu.com"
	tileMCUAPIUserAgent   = "TileMCU-Desktop/1.0"
	maxCloudJSONResponse  = 8 * 1024 * 1024
)

// cloudAPIBaseURL 返回 API 根地址。测试或私有部署可用 TILEMCU_API_BASE 覆盖。
func cloudAPIBaseURL() string {
	if v := strings.TrimSpace(os.Getenv("TILEMCU_API_BASE")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return tileMCUAPIBaseDefault
}

// cloudHTTPRequestFunc is a seam for tests. Production always points at
// cloudHTTPRequest (platform-specific transport).
var cloudHTTPRequestFunc = cloudHTTPRequest

var errCloudResponseTooLarge = errors.New("云端响应内容超过大小限制")

// CloudError is a structured API error returned by the backend.
type CloudError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	Status  int            `json:"-"`
}

func (e *CloudError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Code != "" {
		return e.Code
	}
	return fmt.Sprintf("云端请求失败（HTTP %d）", e.Status)
}

func cloudErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	var ce *CloudError
	if errors.As(err, &ce) {
		switch ce.Code {
		case "INVALID_CREDENTIALS":
			return "邮箱或密码错误，请重新输入"
		case "EMAIL_ALREADY_REGISTERED":
			return "该邮箱已注册，可直接登录"
		case "ACCOUNT_LOCKED":
			return "登录失败次数过多，账号已临时锁定，请稍后再试"
		case "ACCOUNT_DISABLED":
			return "账号已被停用，请联系管理员"
		case "EMAIL_CODE_REQUIRED":
			return "当前注册需要邮箱验证码，请先获取邮箱验证码"
		case "EMAIL_CODE_INVALID":
			return "邮箱验证码无效或已过期，请重新获取"
		case "EMAIL_CODE_EXPIRED":
			return "邮箱验证码已过期，请重新获取"
		case "EMAIL_CODE_COOLDOWN":
			return "验证码发送过于频繁，请稍后再试"
		case "EMAIL_NOT_CONFIGURED":
			return "云端尚未配置发件邮箱服务，请联系管理员"
		case "EMAIL_SEND_FAILED":
			return "验证码邮件发送失败，请稍后重试"
		case "INVALID_CURRENT_PASSWORD":
			return "当前密码不正确"
		case "PASSWORD_UNCHANGED":
			return "新密码不能与当前密码相同"
		case "AGREEMENT_UPDATED":
			return "用户协议已更新，请重新阅读并同意最新版本"
		case "SAME_VERSION":
			return "不能对比同一个版本"
		case "MISSING_VERSIONS":
			return "请选择要对比的两个版本"
		case "FEEDBACK_NOT_FOUND", "DIAGNOSTIC_NOT_FOUND":
			return "反馈工单或诊断记录不存在"
		case "SESSION_EXPIRED":
			return "登录已过期，请重新登录"
		case "UNAUTHORIZED":
			return "登录状态已失效，请重新登录"
		case "INVITE_EXHAUSTED":
			return "该邀请码可用次数已用完"
		case "INVITE_NOT_FOUND", "INVITE_DISABLED":
			return "邀请码无效或已停用"
		case "INVITE_REQUIRED":
			return "当前注册需要填写邀请码"
		case "AGREEMENT_REQUIRED":
			return "请先阅读并同意《用户协议》和《隐私政策》"
		case "INVALID_INVITE_CODE":
			return "邀请码无效，请核对后重试"
		case "VERSION_CONFLICT":
			return "云端已有更新版本，请先恢复云端版本或选择强制覆盖"
		case "PROJECT_LIMIT_EXCEEDED":
			if strings.TrimSpace(ce.Message) != "" {
				return ce.Message
			}
			return "云端工程份额已用完，可邀请好友获得更多份额或彻底删除回收站中的旧工程"
		case "PASSWORD_UPGRADE_REQUIRED":
			return "该账号需要升级登录方式，请使用邮箱验证码重置密码后登录"
		case "UNSUPPORTED_PASSWORD_SCHEME":
			return "客户端版本过旧，请刷新页面或更新 TileMCU 后重试"
		case "BACKUP_LIMIT_EXCEEDED":
			return "云端备份版本数量已达上限，请删除旧版本后重试"
		case "STORAGE_QUOTA_EXCEEDED":
			return "云端存储空间不足，请删除旧备份后重试"
		case "PROJECT_NOT_FOUND", "BACKUP_NOT_FOUND":
			return "云端工程或备份版本不存在，可能已被删除"
		case "ORIGIN_NOT_ALLOWED":
			return "当前页面来源未被 API 允许，请通过官方站点访问"
		}
		if ce.Message != "" {
			return ce.Message
		}
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline") {
		return "连接云端超时，请检查网络后重试"
	}
	if strings.Contains(lower, "no such host") || strings.Contains(lower, "connection") || strings.Contains(lower, "network") {
		return "无法连接云端服务，请检查网络后重试"
	}
	if strings.Contains(lower, "failed to fetch") || strings.Contains(lower, "load failed") {
		return "无法连接云端服务，请检查网络或页面来源"
	}
	return "云端请求失败：" + msg
}

// ---- API response types ----

type CloudUser struct {
	UserID                string  `json:"userId"`
	Email                 string  `json:"email"`
	Nickname              string  `json:"nickname"`
	Status                string  `json:"status"`
	EmailVerified         bool    `json:"emailVerified"`
	CreatedAt             string  `json:"createdAt"`
	UpdatedAt             string  `json:"updatedAt"`
	RegisterIP            string  `json:"registerIp"`
	LastLoginIP           string  `json:"lastLoginIp"`
	LastLoginAt           string  `json:"lastLoginAt"`
	LastLoginUserAgent    string  `json:"lastLoginUserAgent"`
	LoginCount            int     `json:"loginCount"`
	QuotaBytes            int64   `json:"quotaBytes"`
	UsedBytes             int64   `json:"usedBytes"`
	RemainingBytes        int64   `json:"remainingBytes"`
	QuotaPercent          int     `json:"quotaPercent"`
	QuotaWarning          string  `json:"quotaWarning"`
	ProjectCount          int     `json:"projectCount"`
	BackupCount           int     `json:"backupCount"`
	TrashProjectCount     int     `json:"trashProjectCount"`
	TrashBackupCount      int     `json:"trashBackupCount"`
	TrashBytes            int64   `json:"trashBytes"`
	ProjectQuota          int     `json:"projectQuota"`
	ProjectQuotaUsed      int     `json:"projectQuotaUsed"`
	RemainingProjectSlots int     `json:"remainingProjectSlots"`
	ProjectQuotaPercent   float32 `json:"projectQuotaPercent"`
	ProjectQuotaWarning   string  `json:"projectQuotaWarning"`
	InviteBonusProjects   int     `json:"inviteBonusProjects"`
	DeactivatedAt         string  `json:"deactivatedAt"`
	InviteCode            string  `json:"inviteCode"`
	InviteMaxUses         int     `json:"inviteMaxUses"`
	InviteUsedCount       int     `json:"inviteUsedCount"`
	InvitedByUserID       string  `json:"invitedByUserId"`
	InvitedByCode         string  `json:"invitedByCode"`
	AgreementVersion      string  `json:"agreementVersion"`
	AgreementAgreedAt     string  `json:"agreementAgreedAt"`
	StoragePrefix         string  `json:"storagePrefix"`
	BackupStoragePrefix   string  `json:"backupStoragePrefix"`
}

type CloudAuthResult struct {
	User      CloudUser `json:"user"`
	Token     string    `json:"token"`
	ExpiresAt string    `json:"expiresAt"`
}

type CloudInvitee struct {
	UserID                string `json:"userId"`
	Nickname              string `json:"nickname"`
	RegisteredAt          string `json:"registeredAt"`
	InviteeRewardProjects int    `json:"inviteeRewardProjects"`
	InviterRewardProjects int    `json:"inviterRewardProjects"`
}

type CloudInviteRewards struct {
	InitialProjects   int   `json:"initialProjects"`
	InviterProjects   int   `json:"inviterProjects"`
	InviteeProjects   int   `json:"inviteeProjects"`
	InviterLadder     []int `json:"inviterLadder"`
	NextInviterReward int   `json:"nextInviterReward"`
	InviteMaxUses     int   `json:"inviteMaxUses"`
}

type CloudInviter struct {
	UserID   string `json:"userId"`
	Code     string `json:"code"`
	Nickname string `json:"nickname"`
}

type CloudInviteInfo struct {
	Code                string             `json:"code"`
	MaxUses             int                `json:"maxUses"`
	UsedCount           int                `json:"usedCount"`
	RemainingUses       int                `json:"remainingUses"`
	Disabled            bool               `json:"disabled"`
	Invitees            []CloudInvitee     `json:"invitees"`
	InvitedBy           *CloudInviter      `json:"invitedBy"`
	Rewards             CloudInviteRewards `json:"rewards"`
	ProjectQuota        int                `json:"projectQuota"`
	InviteBonusProjects int                `json:"inviteBonusProjects"`
}

type CloudVersion struct {
	VersionID       string `json:"versionId"`
	Label           string `json:"label"`
	BlobKey         string `json:"blobKey"`
	SHA256          string `json:"sha256"`
	SizeBytes       int64  `json:"sizeBytes"`
	StoredBytes     int64  `json:"storedBytes"`
	ParentVersionID string `json:"parentVersionId"`
	CreatedAt       string `json:"createdAt"`
	DeletedAt       string `json:"deletedAt"`
	RestoredAt      string `json:"restoredAt"`
}

type CloudProject struct {
	ProjectID         string         `json:"projectId"`
	Name              string         `json:"name"`
	Chip              string         `json:"chip"`
	Description       string         `json:"description"`
	CreatedAt         string         `json:"createdAt"`
	UpdatedAt         string         `json:"updatedAt"`
	DeletedAt         string         `json:"deletedAt"`
	LatestVersionID   string         `json:"latestVersionId"`
	VersionCount      int            `json:"versionCount"`
	TotalBytes        int64          `json:"totalBytes"`
	TrashVersionCount int            `json:"trashVersionCount"`
	TrashBytes        int64          `json:"trashBytes"`
	BlobPrefix        string         `json:"blobPrefix"`
	Versions          []CloudVersion `json:"versions"`
	TrashVersions     []CloudVersion `json:"trashVersions"`
}

type CloudBackupRequest struct {
	Project       *Project `json:"project"`
	Name          string   `json:"name,omitempty"`
	Chip          string   `json:"chip,omitempty"`
	Label         string   `json:"label,omitempty"`
	BaseVersionID string   `json:"baseVersionId,omitempty"`
	Force         bool     `json:"force,omitempty"`
}

type CloudBackupResult struct {
	Project      CloudProject `json:"project"`
	Version      CloudVersion `json:"version"`
	User         CloudUser    `json:"user"`
	Deduplicated bool         `json:"deduplicated"`
}

type CloudRollbackResult struct {
	Project      CloudProject `json:"project"`
	Version      CloudVersion `json:"version"`
	User         CloudUser    `json:"user"`
	Deduplicated bool         `json:"deduplicated"`
}

type CloudTrashProjectVersion struct {
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	VersionID   string `json:"versionId"`
	Label       string `json:"label"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"sizeBytes"`
	StoredBytes int64  `json:"storedBytes"`
	CreatedAt   string `json:"createdAt"`
	DeletedAt   string `json:"deletedAt"`
}

type CloudTrash struct {
	Projects []CloudProject             `json:"projects"`
	Versions []CloudTrashProjectVersion `json:"versions"`
	User     CloudUser                  `json:"user"`
}

type CloudDiffEntry struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

type CloudDiffSummary struct {
	Added      int  `json:"added"`
	Removed    int  `json:"removed"`
	Changed    int  `json:"changed"`
	Unchanged  int  `json:"unchanged"`
	Truncated  bool `json:"truncated"`
	EntryCount int  `json:"entryCount"`
}

type CloudBackupDiff struct {
	ProjectID   string           `json:"projectId"`
	ProjectName string           `json:"projectName"`
	From        CloudVersion     `json:"from"`
	To          CloudVersion     `json:"to"`
	Summary     CloudDiffSummary `json:"summary"`
	Entries     []CloudDiffEntry `json:"entries"`
}

type CloudFeedbackReply struct {
	ID         string `json:"id"`
	AuthorType string `json:"authorType"`
	AuthorID   string `json:"authorId"`
	Message    string `json:"message"`
	CreatedAt  string `json:"createdAt"`
}

type CloudFeedbackTicket struct {
	ID          string               `json:"id"`
	UserID      string               `json:"userId"`
	Email       string               `json:"email"`
	Category    string               `json:"category"`
	Title       string               `json:"title"`
	Content     string               `json:"content"`
	Contact     string               `json:"contact"`
	Status      string               `json:"status"`
	AppVersion  string               `json:"appVersion"`
	Platform    string               `json:"platform"`
	Diagnostics any                  `json:"diagnostics"`
	Replies     []CloudFeedbackReply `json:"replies"`
	CreatedAt   string               `json:"createdAt"`
	UpdatedAt   string               `json:"updatedAt"`
}

type CloudFAQ struct {
	ID        string `json:"id"`
	Category  string `json:"category"`
	Question  string `json:"question"`
	Answer    string `json:"answer"`
	UpdatedAt string `json:"updatedAt"`
}

// ---- Low level call ----

func cloudAPICall(method, path, token string, in any, out any) error {
	base := cloudAPIBaseURL()
	full := base + path
	var body []byte
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = raw
	}
	status, raw, err := cloudHTTPRequestFunc(method, full, token, body)
	if err != nil {
		return &CloudError{Code: "NETWORK_ERROR", Message: "无法连接云端服务：" + err.Error(), Status: 0}
	}
	if status < 200 || status >= 300 {
		var envelope struct {
			OK    bool       `json:"ok"`
			Error CloudError `json:"error"`
		}
		_ = json.Unmarshal(raw, &envelope)
		ce := envelope.Error
		ce.Status = status
		if ce.Code == "" {
			switch status {
			case 401:
				ce.Code = "UNAUTHORIZED"
				ce.Message = "请先登录"
			case 403:
				ce.Code = "FORBIDDEN"
				ce.Message = "没有权限执行该操作"
			case 404:
				ce.Code = "NOT_FOUND"
				ce.Message = "请求的资源不存在"
			default:
				ce.Code = "HTTP_ERROR"
				ce.Message = fmt.Sprintf("云端请求失败（HTTP %d）", status)
			}
		}
		return &ce
	}
	if out == nil {
		return nil
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &CloudError{Code: "INVALID_RESPONSE", Message: "云端返回数据格式异常", Status: status}
	}
	return nil
}

func cloudAPICallRaw(method, path, token string) ([]byte, error) {
	full := cloudAPIBaseURL() + path
	status, raw, err := cloudHTTPRequestFunc(method, full, token, nil)
	if err != nil {
		return nil, &CloudError{Code: "NETWORK_ERROR", Message: "无法连接云端服务：" + err.Error()}
	}
	if status < 200 || status >= 300 {
		var envelope struct {
			Error CloudError `json:"error"`
		}
		_ = json.Unmarshal(raw, &envelope)
		ce := envelope.Error
		ce.Status = status
		if ce.Code == "" {
			ce.Code = "HTTP_ERROR"
			ce.Message = fmt.Sprintf("云端请求失败（HTTP %d）", status)
		}
		return nil, &ce
	}
	return raw, nil
}

// ---- Endpoint methods ----

func cloudRegister(email, password, nickname, inviteCode, emailCode string, agreed bool, agreementVersion string) (CloudAuthResult, error) {
	payload := map[string]any{
		"email":          strings.TrimSpace(email),
		"passwordProof":  deriveCloudPasswordProof(email, password),
		"passwordScheme": cloudPasswordSchemeV1,
		"agreed":         agreed,
	}
	if strings.TrimSpace(nickname) != "" {
		payload["nickname"] = strings.TrimSpace(nickname)
	}
	if code := strings.ToUpper(strings.TrimSpace(inviteCode)); code != "" {
		payload["inviteCode"] = code
	}
	if code := strings.TrimSpace(emailCode); code != "" {
		payload["emailCode"] = code
	}
	if version := strings.TrimSpace(agreementVersion); version != "" {
		payload["agreementVersion"] = version
	}
	var res CloudAuthResult
	err := cloudAPICall("POST", "/api/auth/register", "", payload, &res)
	return res, err
}

func cloudLogin(email, password string) (CloudAuthResult, error) {
	payload := map[string]string{
		"email":          strings.TrimSpace(email),
		"passwordProof":  deriveCloudPasswordProof(email, password),
		"passwordScheme": cloudPasswordSchemeV1,
	}
	var res CloudAuthResult
	err := cloudAPICall("POST", "/api/auth/login", "", payload, &res)
	return res, err
}

func cloudLogout(token string) error {
	return cloudAPICall("POST", "/api/auth/logout", token, map[string]any{}, nil)
}

func cloudFetchMe(token string) (CloudUser, error) {
	var res struct {
		User CloudUser `json:"user"`
	}
	err := cloudAPICall("GET", "/api/me", token, nil, &res)
	return res.User, err
}

func cloudUpdateNickname(token, nickname string) (CloudUser, error) {
	var res struct {
		User CloudUser `json:"user"`
	}
	err := cloudAPICall("PATCH", "/api/me", token, map[string]string{"nickname": nickname}, &res)
	return res.User, err
}

type CloudInviteClaimResult struct {
	User                  CloudUser       `json:"user"`
	Invite                CloudInviteInfo `json:"invite"`
	InviteeRewardProjects int             `json:"inviteeRewardProjects"`
	InviterRewardProjects int             `json:"inviterRewardProjects"`
}

func cloudFetchInvite(token string) (CloudInviteInfo, error) {
	var res struct {
		Invite CloudInviteInfo `json:"invite"`
	}
	err := cloudAPICall("GET", "/api/me/invite", token, nil, &res)
	return res.Invite, err
}

func cloudClaimInviteCode(token, inviteCode string) (CloudInviteClaimResult, error) {
	payload := map[string]string{"inviteCode": strings.ToUpper(strings.TrimSpace(inviteCode))}
	var res CloudInviteClaimResult
	err := cloudAPICall("POST", "/api/me/invite/claim", token, payload, &res)
	return res, err
}

func cloudListProjects(token string) ([]CloudProject, CloudUser, error) {
	var res struct {
		Projects []CloudProject `json:"projects"`
		User     CloudUser      `json:"user"`
	}
	err := cloudAPICall("GET", "/api/projects", token, nil, &res)
	if res.Projects == nil {
		res.Projects = []CloudProject{}
	}
	return res.Projects, res.User, err
}

func cloudUploadBackup(token, projectID string, req CloudBackupRequest) (CloudBackupResult, error) {
	var res CloudBackupResult
	path := "/api/projects/" + url.PathEscape(projectID) + "/backups"
	err := cloudAPICall("POST", path, token, req, &res)
	return res, err
}

func cloudDownloadBackup(token, projectID, versionID string) ([]byte, error) {
	path := "/api/projects/" + url.PathEscape(projectID) + "/backups/" + url.PathEscape(versionID) + "/download"
	return cloudAPICallRaw("GET", path, token)
}

func cloudDeleteProject(token, projectID string) error {
	return cloudAPICall("DELETE", "/api/projects/"+url.PathEscape(projectID), token, nil, nil)
}

func cloudDeleteBackup(token, projectID, versionID string) error {
	path := "/api/projects/" + url.PathEscape(projectID) + "/backups/" + url.PathEscape(versionID)
	return cloudAPICall("DELETE", path, token, nil, nil)
}

func cloudRequestEmailCode(email, purpose string) (string, error) {
	var res struct {
		OK        bool   `json:"ok"`
		Message   string `json:"message"`
		ExpiresIn int    `json:"expiresIn"`
	}
	err := cloudAPICall("POST", "/api/auth/email-code", "", map[string]string{
		"email":   strings.TrimSpace(email),
		"purpose": purpose,
	}, &res)
	return res.Message, err
}

func cloudResetPassword(email, code, newPassword string) (string, error) {
	var res struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	err := cloudAPICall("POST", "/api/auth/password/reset", "", map[string]string{
		"email":             strings.TrimSpace(email),
		"code":              strings.TrimSpace(code),
		"newPasswordProof":  deriveCloudPasswordProof(email, newPassword),
		"newPasswordScheme": cloudPasswordSchemeV1,
	}, &res)
	return res.Message, err
}

func cloudChangePassword(token, email, currentPassword, newPassword string) (string, error) {
	var res struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	err := cloudAPICall("POST", "/api/auth/password/change", token, map[string]string{
		"currentPasswordProof":  deriveCloudPasswordProof(email, currentPassword),
		"currentPasswordScheme": cloudPasswordSchemeV1,
		"newPasswordProof":      deriveCloudPasswordProof(email, newPassword),
		"newPasswordScheme":     cloudPasswordSchemeV1,
	}, &res)
	return res.Message, err
}

func cloudDeactivateAccount(token, email, password string) (string, error) {
	var res struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	err := cloudAPICall("POST", "/api/auth/deactivate", token, map[string]string{
		"passwordProof":  deriveCloudPasswordProof(email, password),
		"passwordScheme": cloudPasswordSchemeV1,
	}, &res)
	return res.Message, err
}

func cloudFetchTrash(token string) (CloudTrash, error) {
	var res CloudTrash
	err := cloudAPICall("GET", "/api/trash", token, nil, &res)
	if res.Projects == nil {
		res.Projects = []CloudProject{}
	}
	if res.Versions == nil {
		res.Versions = []CloudTrashProjectVersion{}
	}
	return res, err
}

func cloudRestoreTrashProject(token, projectID string) (CloudProject, CloudUser, error) {
	var res struct {
		Project CloudProject `json:"project"`
		User    CloudUser    `json:"user"`
	}
	err := cloudAPICall("POST", "/api/trash/projects/"+url.PathEscape(projectID)+"/restore", token, map[string]any{}, &res)
	return res.Project, res.User, err
}

func cloudPurgeTrashProject(token, projectID string) (CloudUser, error) {
	var res struct {
		User CloudUser `json:"user"`
	}
	err := cloudAPICall("DELETE", "/api/trash/projects/"+url.PathEscape(projectID), token, nil, &res)
	return res.User, err
}

func cloudRestoreTrashBackup(token, projectID, versionID string) (CloudProject, CloudVersion, CloudUser, error) {
	var res struct {
		Project CloudProject `json:"project"`
		Version CloudVersion `json:"version"`
		User    CloudUser    `json:"user"`
	}
	path := "/api/trash/projects/" + url.PathEscape(projectID) + "/backups/" + url.PathEscape(versionID) + "/restore"
	err := cloudAPICall("POST", path, token, map[string]any{}, &res)
	return res.Project, res.Version, res.User, err
}

func cloudPurgeTrashBackup(token, projectID, versionID string) (CloudUser, error) {
	var res struct {
		User CloudUser `json:"user"`
	}
	path := "/api/trash/projects/" + url.PathEscape(projectID) + "/backups/" + url.PathEscape(versionID)
	err := cloudAPICall("DELETE", path, token, nil, &res)
	return res.User, err
}

func cloudDiffBackups(token, projectID, fromVersionID, toVersionID string) (CloudBackupDiff, error) {
	var res CloudBackupDiff
	path := "/api/projects/" + url.PathEscape(projectID) + "/backups/diff"
	err := cloudAPICall("POST", path, token, map[string]string{
		"fromVersionId": fromVersionID,
		"toVersionId":   toVersionID,
	}, &res)
	if res.Entries == nil {
		res.Entries = []CloudDiffEntry{}
	}
	return res, err
}

func cloudRollbackBackup(token, projectID, versionID, label string) (CloudRollbackResult, error) {
	var res CloudRollbackResult
	path := "/api/projects/" + url.PathEscape(projectID) + "/backups/" + url.PathEscape(versionID) + "/rollback"
	payload := map[string]string{}
	if strings.TrimSpace(label) != "" {
		payload["label"] = strings.TrimSpace(label)
	}
	err := cloudAPICall("POST", path, token, payload, &res)
	return res, err
}

func cloudListFeedback(token string) ([]CloudFeedbackTicket, error) {
	var res struct {
		Tickets []CloudFeedbackTicket `json:"tickets"`
	}
	err := cloudAPICall("GET", "/api/feedback", token, nil, &res)
	if res.Tickets == nil {
		res.Tickets = []CloudFeedbackTicket{}
	}
	return res.Tickets, err
}

func cloudSubmitFeedback(token string, payload map[string]any) (CloudFeedbackTicket, error) {
	var res struct {
		Ticket CloudFeedbackTicket `json:"ticket"`
	}
	err := cloudAPICall("POST", "/api/feedback", token, payload, &res)
	return res.Ticket, err
}

func cloudReplyFeedback(token, ticketID, message string) (CloudFeedbackTicket, error) {
	var res struct {
		Ticket CloudFeedbackTicket `json:"ticket"`
	}
	err := cloudAPICall("POST", "/api/feedback/"+url.PathEscape(ticketID)+"/replies", token, map[string]string{"message": message}, &res)
	return res.Ticket, err
}

func cloudSubmitDiagnostic(token string, payload map[string]any) (string, error) {
	var res struct {
		ID string `json:"id"`
	}
	err := cloudAPICall("POST", "/api/diagnostics", token, payload, &res)
	return res.ID, err
}

func cloudReportAnnouncementEvent(announcementID, event, version, platform, deviceID string) error {
	return cloudAPICall("POST", "/api/app/announcement-events", "", map[string]string{
		"announcementId": announcementID,
		"event":          event,
		"version":        version,
		"platform":       platform,
		"deviceId":       deviceID,
	}, nil)
}
