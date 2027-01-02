package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// 云控（版本更新、公告、协议、关于页）状态与拉取逻辑。
// 与 cloudState（账号/云备份）分离，所有字段只在 UI 线程读写；后台网络结果
// 通过 cloudApply 合并回 UI 线程。

const (
	cloudRemoteConfigName = "cloud_app_config.json"
	cloudRemoteAckName    = "cloud_public_acked.json"
	cloudRemoteFormat     = "tilemcu-remote-config"
	cloudRemoteAckFormat  = "tilemcu-remote-acked"
	cloudRemoteMinPollMin = 10
	cloudRemoteMaxPollMin = 1440
	cloudRemoteDefaultMin = 30
	cloudRemoteRetryMin   = 5
)

type CloudUpdateInfo struct {
	Enabled             bool                  `json:"enabled"`
	Available           bool                  `json:"available"`
	Staged              bool                  `json:"staged"`
	LatestVersion       string                `json:"latestVersion"`
	Title               string                `json:"title"`
	ReleaseNotes        string                `json:"releaseNotes"`
	PublishedAt         string                `json:"publishedAt"`
	DownloadURL         string                `json:"downloadUrl"`
	SHA256              string                `json:"sha256"`
	FileSizeBytes       int64                 `json:"fileSizeBytes"`
	Mirrors             []CloudUpdateMirror   `json:"mirrors"`
	ChangelogURL        string                `json:"changelogUrl"`
	Changelog           []CloudChangelogEntry `json:"changelog"`
	Force               bool                  `json:"force"`
	MinSupportedVersion string                `json:"minSupportedVersion"`
	BelowMinimumVersion bool                  `json:"belowMinimumVersion"`
}

type CloudUpdateMirror struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type CloudChangelogEntry struct {
	Version string `json:"version"`
	Date    string `json:"date"`
	Notes   string `json:"notes"`
	URL     string `json:"url"`
}

type CloudAnnouncement struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Content        string   `json:"content"`
	Level          string   `json:"level"`
	Force          bool     `json:"force"`
	ForceFrequency string   `json:"forceFrequency"`
	Platforms      []string `json:"platforms"`
	Priority       int      `json:"priority"`
	StartsAt       string   `json:"startsAt"`
	EndsAt         string   `json:"endsAt"`
	MinVersion     string   `json:"minVersion"`
	MaxVersion     string   `json:"maxVersion"`
	ButtonText     string   `json:"buttonText"`
	ButtonURL      string   `json:"buttonUrl"`
	UpdatedAt      string   `json:"updatedAt"`
}

type CloudLegalDoc struct {
	Title     string `json:"title"`
	Version   string `json:"version"`
	UpdatedAt string `json:"updatedAt"`
	Content   string `json:"content"`
}

type CloudLegalInfo struct {
	RequireAgreement bool          `json:"requireAgreement"`
	Agreement        CloudLegalDoc `json:"agreement"`
	Privacy          CloudLegalDoc `json:"privacy"`
}

type CloudAboutLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type CloudAboutContact struct {
	Title       string `json:"title"`
	Text        string `json:"text"`
	GroupNumber string `json:"groupNumber"`
	ImageURL    string `json:"imageUrl"`
	LinkLabel   string `json:"linkLabel"`
	LinkURL     string `json:"linkUrl"`
}

type CloudAboutInfo struct {
	Title       string              `json:"title"`
	Description string              `json:"description"`
	Content     string              `json:"content"`
	Copyright   string              `json:"copyright"`
	License     string              `json:"license"`
	Links       []CloudAboutLink    `json:"links"`
	Contacts    []CloudAboutContact `json:"contacts"`
}

type CloudHelpInfo struct {
	FAQs []CloudFAQ `json:"faqs"`
}

type CloudBackupPolicy struct {
	AutoBackupEnabled         bool `json:"autoBackupEnabled"`
	AutoBackupIntervalMinutes int  `json:"autoBackupIntervalMinutes"`
	TrashRetentionDays        int  `json:"trashRetentionDays"`
	QuotaWarnPercent          int  `json:"quotaWarnPercent"`
}

type CloudRegistrationInfo struct {
	RequireEmailCode bool `json:"requireEmailCode"`
}

type CloudChangelogInfo struct {
	LatestVersion string                `json:"latestVersion"`
	ChangelogURL  string                `json:"changelogUrl"`
	Changelog     []CloudChangelogEntry `json:"changelog"`
}

type CloudAppConfig struct {
	Revision            int                   `json:"revision"`
	UpdatedAt           string                `json:"updatedAt"`
	PollIntervalMinutes int                   `json:"pollIntervalMinutes"`
	ServerTime          string                `json:"serverTime"`
	Update              *CloudUpdateInfo      `json:"update"`
	UpdateChangelog     *CloudChangelogInfo   `json:"updateChangelog"`
	Announcements       []CloudAnnouncement   `json:"announcements"`
	Legal               CloudLegalInfo        `json:"legal"`
	About               CloudAboutInfo        `json:"about"`
	Help                CloudHelpInfo         `json:"help"`
	BackupPolicy        CloudBackupPolicy     `json:"backupPolicy"`
	Registration        CloudRegistrationInfo `json:"registration"`
}

type remoteImageState struct {
	loading bool
	failed  bool
	img     ui.ImageSource
}

type remoteAckStore struct {
	Format  string            `json:"format"`
	Version int               `json:"version"`
	Acked   map[string]string `json:"acked"`
}

type remoteConfigCache struct {
	Format    string         `json:"format"`
	Version   int            `json:"version"`
	FetchedAt string         `json:"fetchedAt"`
	Config    CloudAppConfig `json:"config"`
}

// remoteState owns cloud-controlled app config and its dialogs.
type remoteState struct {
	loaded           bool
	initialFetchDone bool
	cacheAt          time.Time
	lastError        string
	config           CloudAppConfig

	// desktop update state
	updatePrompted       bool
	capsuleVisible       bool
	capsuleVersion       string
	updateDialogOpen     bool
	checking             bool
	checkNote            string
	updateDownloading    bool
	updateDownloadNote   string
	updateDownloadedPath string
	updateDownloadSHA    string
	updateDownloadOK     bool
	changelogOpen        bool
	deviceID             string

	// announcements
	announcements          []CloudAnnouncement
	announcementQueue      []CloudAnnouncement
	announcementCurrent    *CloudAnnouncement
	announcementShown      map[string]bool
	announcementAcked      map[string]string
	announcementCenterOpen bool

	// legal document modal (opened from register form)
	legalOpen bool
	legalView string

	// remote about images (QQ group QR etc), keyed by URL
	images map[string]*remoteImageState

	faqOpen map[string]bool
}

func defaultRemoteAbout() CloudAboutInfo {
	return CloudAboutInfo{
		Title:       "TileMCU",
		Description: "图形化嵌入式开发工具，支持 STM32 / 8051 / RISC-V 等芯片。",
		Copyright:   "Copyright (C) 2026 Xdunli · GNU Affero General Public License v3.0 (AGPL-3.0)",
		License:     "AGPL-3.0",
		Links: []CloudAboutLink{
			{Label: "官方网站", URL: "https://tilemcu.com"},
			{Label: "开源仓库", URL: "https://github.com/xdunli/tilemcu"},
		},
	}
}

const defaultAgreementTitle = "TileMCU 用户协议"
const defaultPrivacyTitle = "TileMCU 隐私政策"
const defaultLegalVersion = "2026-12-30"

const defaultAgreementFallbackContent = `欢迎使用 TileMCU。在使用注册账号、云备份与邀请码等云端功能前，请仔细阅读并同意本协议。

一、服务说明
TileMCU 提供图形化嵌入式工程编辑、代码生成与导出等本地功能，并可选提供账号、云备份与多设备同步等云端服务。云端服务可能因维护或网络故障暂时中断，请始终保留本地工程文件作为最终备份。

二、账号与安全
你应使用有效邮箱注册账号并妥善保管密码；不得利用本软件或云端服务从事违法违规、侵犯他人权益或危害网络安全的行为。

三、云端内容
你保存在云端的工程文件归你所有。我们仅为提供备份、同步与恢复服务而存储处理相关数据；每个账号享有约定的工程备份份额、存储空间与版本配额，你可以随时删除云端工程或备份版本，也可以通过邀请好友获得更多工程份额。

四、知识产权
TileMCU 软件按仓库声明的开源许可证（AGPL-3.0）授权，第三方芯片厂商 SDK、模板与资料遵循其各自许可证。

五、协议变更
我们可能随功能变化更新本协议并在软件内公布。继续使用云端服务视为接受更新后的协议。`

const defaultPrivacyFallbackContent = `我们重视你的隐私。本政策说明 TileMCU 云端服务会收集哪些信息、如何使用以及如何保护。

一、收集的信息
1. 账号信息：邮箱、昵称、登录密码（不保存明文密码）与用户 ID。
2. 安全与登录信息：注册与最近登录 IP、时间、设备信息与登录次数。
3. 云端工程数据：你选择备份的工程文件、名称、芯片型号、版本备注与时间。
4. 邀请关系：你填写的邀请码、专属邀请码及被邀请人信息。

二、信息的使用
上述信息仅用于提供登录、云备份、版本恢复、配额统计、安全风控与服务改进，不会出售你的个人信息。

三、存储与保护
我们采用加密传输与访问控制保护你的账号信息和云端备份，仅限提供云服务所必需的人员与系统访问；密码不会以明文保存。

四、你的权利
你可以在用户中心查看、修改或删除云端工程与备份，也可以退出登录清除本机登录信息，或在「账号信息」中自助注销账号（停用账号并释放邮箱，云端数据依法留存）。如需导出数据，请通过“关于”页面提供的联系方式联系我们。

五、政策更新
本政策更新后会在软件内公布版本与更新时间。`

func defaultRemoteLegalDoc(kind string) CloudLegalDoc {
	if kind == "privacy" {
		return CloudLegalDoc{
			Title:     defaultPrivacyTitle,
			Version:   defaultLegalVersion,
			UpdatedAt: "",
			Content:   defaultPrivacyFallbackContent,
		}
	}
	return CloudLegalDoc{
		Title:     defaultAgreementTitle,
		Version:   defaultLegalVersion,
		UpdatedAt: "",
		Content:   defaultAgreementFallbackContent,
	}
}

func (a *App) remoteAboutInfo() CloudAboutInfo {
	base := defaultRemoteAbout()
	if a == nil || !a.remote.loaded {
		return base
	}
	src := a.remote.config.About
	if s := strings.TrimSpace(src.Title); s != "" {
		base.Title = s
	}
	base.Description = strings.TrimSpace(src.Description)
	base.Content = strings.TrimSpace(src.Content)
	base.Copyright = strings.TrimSpace(src.Copyright)
	base.License = strings.TrimSpace(src.License)
	// 云端已加载时以云端数组为准，包括空数组，这样后台清空链接/联系方式能真正生效。
	if src.Links != nil {
		base.Links = append([]CloudAboutLink{}, src.Links...)
	}
	if src.Contacts != nil {
		base.Contacts = append([]CloudAboutContact{}, src.Contacts...)
	}
	return base
}

func (a *App) remoteLegalDoc(kind string) CloudLegalDoc {
	base := defaultRemoteLegalDoc(kind)
	if a == nil || !a.remote.loaded {
		return base
	}
	src := a.remote.config.Legal.Agreement
	if kind == "privacy" {
		src = a.remote.config.Legal.Privacy
	}
	if s := strings.TrimSpace(src.Title); s != "" {
		base.Title = s
	}
	if s := strings.TrimSpace(src.Version); s != "" {
		base.Version = s
	}
	if s := strings.TrimSpace(src.UpdatedAt); s != "" {
		base.UpdatedAt = s
	}
	if s := strings.TrimSpace(src.Content); s != "" {
		base.Content = s
	}
	return base
}

func (a *App) remoteAgreementVersion() string {
	return a.remoteLegalDoc("agreement").Version
}

func normalizeRemoteExternalURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return ""
		}
		return u.String()
	case "mailto":
		if u.Opaque == "" && u.Path == "" {
			return ""
		}
		return u.String()
	default:
		return ""
	}
}

func remoteImageURLAllowed(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return u.String()
}

func remoteDeviceID() string {
	const name = "cloud_device_id"
	if raw, ok := cloudConfigRead(name); ok {
		if id := strings.TrimSpace(string(raw)); id != "" {
			return id
		}
	}
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	id := "dev_" + hex.EncodeToString(buf)
	_ = cloudConfigWrite(name, []byte(id))
	return id
}

func fetchRemoteAppConfig() (CloudAppConfig, error) {
	platform := "desktop"
	if isBrowserRuntime() {
		platform = "web"
	}
	version := strings.TrimSpace(appVersion)
	if version == "" {
		version = "0.0.0"
	}
	path := "/api/app/config?platform=" + platform + "&version=" + url.QueryEscape(version)
	if deviceID := remoteDeviceID(); deviceID != "" {
		path += "&deviceId=" + url.QueryEscape(deviceID)
	}
	var res struct {
		Config CloudAppConfig `json:"config"`
	}
	if err := cloudAPICall("GET", path, "", nil, &res); err != nil {
		return CloudAppConfig{}, err
	}
	return res.Config, nil
}

func (a *App) remoteBackupPolicy() CloudBackupPolicy {
	policy := CloudBackupPolicy{
		AutoBackupEnabled:         true,
		AutoBackupIntervalMinutes: 5,
		TrashRetentionDays:        30,
		QuotaWarnPercent:          80,
	}
	if a != nil && a.remote.loaded {
		src := a.remote.config.BackupPolicy
		if src.AutoBackupIntervalMinutes >= 1 && src.AutoBackupIntervalMinutes <= 1440 {
			policy.AutoBackupIntervalMinutes = src.AutoBackupIntervalMinutes
		}
		if src.TrashRetentionDays >= 0 && src.TrashRetentionDays <= 365 {
			policy.TrashRetentionDays = src.TrashRetentionDays
		}
		if src.QuotaWarnPercent >= 50 && src.QuotaWarnPercent <= 100 {
			policy.QuotaWarnPercent = src.QuotaWarnPercent
		}
		policy.AutoBackupEnabled = src.AutoBackupEnabled
	}
	return policy
}

func (a *App) remoteRequiresEmailCode() bool {
	return a != nil && a.remote.loaded && a.remote.config.Registration.RequireEmailCode
}

func remotePollInterval(cfg CloudAppConfig) time.Duration {
	minutes := cfg.PollIntervalMinutes
	if minutes < cloudRemoteMinPollMin || minutes > cloudRemoteMaxPollMin {
		minutes = cloudRemoteDefaultMin
	}
	return time.Duration(minutes) * time.Minute
}

func (a *App) loadRemoteConfigCache() {
	if a == nil {
		return
	}
	if a.remote.announcementShown == nil {
		a.remote.announcementShown = map[string]bool{}
	}
	if a.remote.announcementAcked == nil {
		a.remote.announcementAcked = map[string]string{}
	}
	if a.remote.images == nil {
		a.remote.images = map[string]*remoteImageState{}
	}
	if a.remote.faqOpen == nil {
		a.remote.faqOpen = map[string]bool{}
	}
	if a.remote.deviceID == "" {
		a.remote.deviceID = remoteDeviceID()
	}
	if raw, ok := cloudConfigRead(cloudRemoteAckName); ok {
		var store remoteAckStore
		if err := json.Unmarshal(raw, &store); err == nil && store.Format == cloudRemoteAckFormat && store.Acked != nil {
			a.remote.announcementAcked = store.Acked
		}
	}
	raw, ok := cloudConfigRead(cloudRemoteConfigName)
	if !ok {
		return
	}
	var cache remoteConfigCache
	if err := json.Unmarshal(raw, &cache); err != nil || cache.Format != cloudRemoteFormat || cache.Version != 1 {
		return
	}
	a.remote.config = cache.Config
	a.remote.announcements = append([]CloudAnnouncement(nil), cache.Config.Announcements...)
	if t, err := time.Parse(time.RFC3339, cache.FetchedAt); err == nil {
		a.remote.cacheAt = t
	}
	if cache.Config.Revision > 0 || cache.Config.About.Title != "" || cache.Config.Legal.Agreement.Content != "" {
		a.remote.loaded = true
	}
}

func (a *App) saveRemoteConfigCache(cfg CloudAppConfig) {
	cache := remoteConfigCache{
		Format:    cloudRemoteFormat,
		Version:   1,
		FetchedAt: time.Now().Format(time.RFC3339),
		Config:    cfg,
	}
	raw, err := json.Marshal(cache)
	if err != nil {
		return
	}
	_ = cloudConfigWrite(cloudRemoteConfigName, raw)
}

func (a *App) saveRemoteAckStore() {
	store := remoteAckStore{
		Format:  cloudRemoteAckFormat,
		Version: 1,
		Acked:   a.remote.announcementAcked,
	}
	raw, err := json.Marshal(store)
	if err != nil {
		return
	}
	_ = cloudConfigWrite(cloudRemoteAckName, raw)
}

func cloudAnnouncementKey(a CloudAnnouncement) string {
	id := strings.TrimSpace(a.ID)
	updated := strings.TrimSpace(a.UpdatedAt)
	if updated == "" {
		updated = fmt.Sprintf("%s|%d|%s", a.Title, len(a.Content), a.Content)
	}
	return id + "|" + updated
}

func (a *App) announcementIsAcked(ann CloudAnnouncement) bool {
	if a.remote.announcementAcked == nil {
		return false
	}
	_, ok := a.remote.announcementAcked[cloudAnnouncementKey(ann)]
	return ok
}

func (a *App) ackAnnouncementKey(key string) {
	if a.remote.announcementAcked == nil {
		a.remote.announcementAcked = map[string]string{}
	}
	if _, exists := a.remote.announcementAcked[key]; exists {
		return
	}
	a.remote.announcementAcked[key] = time.Now().Format(time.RFC3339)
	a.saveRemoteAckStore()
}

func (a *App) ackAnnouncement(ann CloudAnnouncement) {
	a.ackAnnouncementKey(cloudAnnouncementKey(ann))
}

func cloudForceFrequency(ann CloudAnnouncement) string {
	switch strings.TrimSpace(ann.ForceFrequency) {
	case "per_version", "daily":
		return strings.TrimSpace(ann.ForceFrequency)
	default:
		return "every_launch"
	}
}

func cloudAnnouncementForceAckKey(ann CloudAnnouncement) string {
	base := cloudAnnouncementKey(ann)
	switch cloudForceFrequency(ann) {
	case "per_version":
		return "force-version|" + base + "|v" + strings.TrimSpace(appVersion)
	case "daily":
		return "force-daily|" + base + "|" + time.Now().Format("2006-01-02")
	default:
		return ""
	}
}

func (a *App) reportAnnouncementEvent(ann CloudAnnouncement, event string) {
	id := strings.TrimSpace(ann.ID)
	if id == "" {
		return
	}
	platform := "desktop"
	if isBrowserRuntime() {
		platform = "web"
	}
	deviceID := a.remote.deviceID
	go func() {
		_ = cloudReportAnnouncementEvent(id, event, strings.TrimSpace(appVersion), platform, deviceID)
	}()
}

func (a *App) pumpAnnouncementQueue() {
	if a.remote.announcementCurrent != nil {
		return
	}
	for len(a.remote.announcementQueue) > 0 {
		next := a.remote.announcementQueue[0]
		a.remote.announcementQueue = a.remote.announcementQueue[1:]
		a.remote.announcementCurrent = &next
		a.reportAnnouncementEvent(next, "shown")
		return
	}
}

func (a *App) processAnnouncements(startup bool) {
	if a.remote.announcementShown == nil {
		a.remote.announcementShown = map[string]bool{}
	}
	for _, ann := range a.remote.announcements {
		key := cloudAnnouncementKey(ann)
		if a.remote.announcementShown[key] {
			continue
		}
		if ann.Force {
			// 强制公告频控：every_launch 每次启动弹一次；per_version 同一版本
			// 只弹一次；daily 每天只弹一次。非启动时新下发的公告仍会立即弹出。
			freq := cloudForceFrequency(ann)
			if freq != "every_launch" {
				ackKey := cloudAnnouncementForceAckKey(ann)
				if a.remote.announcementAcked != nil {
					if _, seen := a.remote.announcementAcked[ackKey]; seen {
						continue
					}
				}
				a.ackAnnouncementKey(ackKey)
			}
			a.remote.announcementShown[key] = true
			a.remote.announcementQueue = append(a.remote.announcementQueue, ann)
			continue
		}
		if startup && !a.announcementIsAcked(ann) {
			a.remote.announcementShown[key] = true
			a.remote.announcementQueue = append(a.remote.announcementQueue, ann)
		}
	}
	a.pumpAnnouncementQueue()
}

func (a *App) applyRemoteConfig(cfg CloudAppConfig, startup bool) {
	if a == nil {
		return
	}
	a.remote.initialFetchDone = true
	a.remote.loaded = true
	a.remote.lastError = ""
	a.remote.config = cfg
	a.remote.announcements = append([]CloudAnnouncement(nil), cfg.Announcements...)
	a.remote.cacheAt = time.Now()
	a.saveRemoteConfigCache(cfg)

	if a.remote.deviceID == "" {
		a.remote.deviceID = remoteDeviceID()
	}
	if isBrowserRuntime() {
		// WASM/网页版本身始终加载最新版本，不显示任何自动更新弹窗或胶囊。
		a.remote.capsuleVisible = false
		a.remote.updateDialogOpen = false
	} else if cfg.Update != nil {
		if cfg.Update.Available {
			if a.remote.capsuleVersion != cfg.Update.LatestVersion {
				a.remote.updateDownloadNote = ""
				a.remote.updateDownloadedPath = ""
				a.remote.updateDownloadOK = false
				a.remote.updateDownloadSHA = ""
			}
			a.remote.capsuleVisible = true
			a.remote.capsuleVersion = cfg.Update.LatestVersion
			if startup && !a.remote.updatePrompted {
				a.remote.updatePrompted = true
				a.remote.updateDialogOpen = true
			}
		} else {
			a.remote.capsuleVisible = false
			a.remote.updateDialogOpen = false
		}
	}
	a.processAnnouncements(startup)
	a.redraw()
}

// startRemoteMonitor 启动时立即拉取云控配置，之后按服务端下发的间隔循环检查。
// 拉取失败不影响软件使用：协议/关于页使用本地缓存或内置默认值。
func (a *App) startRemoteMonitor() {
	if a == nil {
		return
	}
	for {
		cfg, err := fetchRemoteAppConfig()
		a.cloudApply(func() {
			if err != nil {
				a.remote.lastError = cloudErrorMessage(err)
				a.redraw()
				return
			}
			startup := !a.remote.initialFetchDone
			a.applyRemoteConfig(cfg, startup)
		})
		wait := remotePollInterval(cfg)
		if err != nil {
			wait = cloudRemoteRetryMin * time.Minute
		}
		// 加一点抖动，避免所有客户端在同一秒集中请求。
		jitter := time.Duration(time.Now().UnixNano() % int64(90*time.Second))
		if jitter < 0 {
			jitter = 0
		}
		time.Sleep(wait + jitter)
	}
}

func (a *App) checkForUpdatesManual() {
	if a == nil || a.remote.checking {
		return
	}
	if isBrowserRuntime() {
		a.toast("网页版始终使用最新版本，无需手动更新")
		return
	}
	a.remote.checking = true
	a.remote.checkNote = "正在检查更新…"
	a.redraw()
	go func() {
		cfg, err := fetchRemoteAppConfig()
		a.cloudApply(func() {
			a.remote.checking = false
			if err != nil {
				a.remote.checkNote = "检查更新失败：" + cloudErrorMessage(err)
				a.toast("检查更新失败，请稍后重试")
				a.redraw()
				return
			}
			a.applyRemoteConfig(cfg, false)
			if cfg.Update != nil && cfg.Update.Available {
				a.remote.updatePrompted = true
				a.remote.updateDialogOpen = true
				a.remote.capsuleVisible = true
				a.remote.capsuleVersion = cfg.Update.LatestVersion
				a.remote.checkNote = "发现新版本 v" + cfg.Update.LatestVersion
				a.toast("发现新版本 v" + cfg.Update.LatestVersion)
			} else if cfg.Update != nil && cfg.Update.Staged {
				a.remote.updateDialogOpen = false
				a.remote.capsuleVisible = false
				a.remote.checkNote = "新版本 v" + cfg.Update.LatestVersion + " 正在灰度发布，暂未对你的设备开放"
				a.toast("新版本正在灰度发布中")
			} else {
				a.remote.updateDialogOpen = false
				a.remote.capsuleVisible = false
				a.remote.checkNote = "当前已是最新版本"
				a.toast("当前已是最新版本")
			}
			a.redraw()
		})
	}()
}

func (a *App) closeUpdateDialog() {
	if a == nil || !a.remote.updateDialogOpen {
		return
	}
	if a.remote.config.Update != nil && a.remote.config.Update.Force {
		return
	}
	a.remote.updateDialogOpen = false
	a.redraw()
}

func (a *App) openUpdateDownload() {
	if a == nil || a.remote.config.Update == nil {
		return
	}
	u := a.remote.config.Update
	raw := normalizeRemoteExternalURL(u.DownloadURL)
	if raw == "" {
		a.toast("下载地址无效，请稍后重试")
		return
	}
	if openRemoteExternalURL(raw) {
		a.toast("已在浏览器打开下载页面")
		if !u.Force {
			a.remote.updateDialogOpen = false
		}
		a.redraw()
		return
	}
	a.toast("无法打开浏览器，请手动复制下载链接")
}

func (a *App) openUpdateMirror(raw string) {
	u := normalizeRemoteExternalURL(raw)
	if u == "" {
		a.toast("镜像地址无效")
		return
	}
	if openRemoteExternalURL(u) {
		a.toast("已在浏览器打开下载镜像")
		a.redraw()
		return
	}
	a.toast("无法打开浏览器，请手动复制镜像链接")
}

func sha256FileHex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// startUpdateDownload downloads the installer to the local updates directory
// in a background goroutine and verifies its SHA-256 against the cloud config.
func (a *App) startUpdateDownload(rawURL string) {
	if a == nil || a.remote.updateDownloading || isBrowserRuntime() {
		return
	}
	upd := a.remote.config.Update
	if upd == nil || strings.TrimSpace(upd.LatestVersion) == "" {
		return
	}
	useURL := normalizeRemoteExternalURL(rawURL)
	if useURL == "" {
		useURL = normalizeRemoteExternalURL(upd.DownloadURL)
	}
	if useURL == "" {
		a.toast("下载地址无效，请稍后重试")
		return
	}
	expected := strings.ToLower(strings.TrimSpace(upd.SHA256))
	version := strings.TrimSpace(upd.LatestVersion)
	dir := filepath.Join(tileMCUConfigDir(), "updates")
	dest := filepath.Join(dir, "TileMCU-Setup-"+version+".exe")
	a.remote.updateDownloading = true
	a.remote.updateDownloadOK = false
	a.remote.updateDownloadedPath = ""
	a.remote.updateDownloadSHA = ""
	a.remote.updateDownloadNote = "正在下载安装包…"
	a.redraw()
	go func() {
		err := cloudDownloadUpdateFile(useURL, dest)
		gotSHA := ""
		if err == nil {
			gotSHA, err = sha256FileHex(dest)
		}
		a.cloudApply(func() {
			a.remote.updateDownloading = false
			if err != nil {
				a.remote.updateDownloadNote = "下载失败：" + err.Error()
				a.remote.updateDownloadedPath = ""
				a.remote.updateDownloadOK = false
				a.toast("安装包下载失败，请尝试其他镜像")
				a.redraw()
				return
			}
			gotSHA = strings.ToLower(strings.TrimSpace(gotSHA))
			a.remote.updateDownloadedPath = dest
			a.remote.updateDownloadSHA = gotSHA
			if expected == "" {
				a.remote.updateDownloadOK = false
				a.remote.updateDownloadNote = "下载完成，但云端未配置 SHA-256，无法校验完整性。文件已保存：" + dest
				a.toast("已下载安装包，但缺少 SHA-256 校验值")
			} else if gotSHA == expected {
				a.remote.updateDownloadOK = true
				a.remote.updateDownloadNote = "SHA-256 校验通过，安装包完整可信。文件已保存：" + dest
				a.toast("安装包已下载并通过 SHA-256 校验")
			} else {
				a.remote.updateDownloadOK = false
				a.remote.updateDownloadNote = "SHA-256 校验失败！安装包可能被篡改或损坏，请勿运行，请更换镜像重试。实际：" + gotSHA
				_ = os.Remove(dest)
				a.toast("SHA-256 校验失败，已删除下载文件")
			}
			a.redraw()
		})
	}()
}

func (a *App) openAnnouncementCenter() {
	if a == nil {
		return
	}
	a.remote.announcementCenterOpen = true
	a.redraw()
}

func (a *App) dismissAnnouncement(ann CloudAnnouncement) {
	if !ann.Force {
		a.ackAnnouncement(ann)
	}
	a.reportAnnouncementEvent(ann, "dismissed")
	a.remote.announcementCurrent = nil
	a.pumpAnnouncementQueue()
	a.redraw()
}

func (a *App) openUpdateChangelog() {
	if a == nil {
		return
	}
	a.remote.changelogOpen = true
	a.redraw()
}

func (a *App) closeUpdateChangelog() {
	if a == nil {
		return
	}
	a.remote.changelogOpen = false
	a.redraw()
}

func (a *App) openCloudLegal(kind string) {
	if kind != "privacy" {
		kind = "agreement"
	}
	a.remote.legalView = kind
	a.remote.legalOpen = true
	a.redraw()
}

func (a *App) closeCloudLegal() {
	a.remote.legalOpen = false
	a.redraw()
}

const cloudRemoteImageMaxBytes = 2 * 1024 * 1024

func (a *App) ensureRemoteImage(rawURL string) *remoteImageState {
	if a == nil {
		return nil
	}
	u := remoteImageURLAllowed(rawURL)
	if u == "" {
		return &remoteImageState{failed: true}
	}
	if a.remote.images == nil {
		a.remote.images = map[string]*remoteImageState{}
	}
	if st, ok := a.remote.images[u]; ok {
		return st
	}
	st := &remoteImageState{loading: true}
	a.remote.images[u] = st
	go func() {
		status, raw, err := cloudHTTPRequestFunc("GET", u, "", nil)
		var img ui.ImageSource
		failed := err != nil || status < 200 || status >= 300 || len(raw) > cloudRemoteImageMaxBytes
		if !failed {
			if decoded, derr := ui.DecodeBitmap(raw); derr == nil {
				img = decoded
			} else {
				failed = true
			}
		}
		a.cloudApply(func() {
			st.loading = false
			st.failed = failed
			st.img = img
			a.redraw()
		})
	}()
	return st
}
