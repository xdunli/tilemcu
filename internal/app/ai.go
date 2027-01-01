package app

import (
	"strconv"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultAIEndpoint      = "https://go.tilemcu.com/api/ai/chat"
	DefaultAIModel         = "Xing4.1-Preview"
	DefaultAIProxyEndpoint = "https://go.tilemcu.com/api/ai/chat"
)

// aiProxyEndpoint is a variable so tests can point built-in proxy flows at a
// local httptest server; production always uses DefaultAIProxyEndpoint.
var aiProxyEndpoint = DefaultAIProxyEndpoint

// Built-in AI traffic is always relayed through the protected same-origin /
// EdgeOne proxy. Neither browser WASM nor desktop binaries embed the upstream
// API key; the key only lives in the server-side proxy environment.

// AIConfig stores customizable OpenAI-compatible chat-completions settings.
type AIConfig struct {
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"apiKey"`
	Model    string `json:"model"`
}

type AIBlockPlan struct {
	Type   string
	Label  string
	Params map[string]string
}

type AIPlan struct {
	Name        string
	Description string
	Blocks      []AIBlockPlan
	Edges       [][4]any
}

type AILayoutResult struct {
	Project     *Project
	PlanName    string
	Description string
	Summary     string
	Warnings    []string
	Raw         string
	BlockCount  int
	EdgeCount   int
}

func NormalizeAIConfig(c AIConfig) AIConfig {
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.Model = strings.TrimSpace(c.Model)
	if c.Endpoint == "" {
		c.Endpoint = DefaultAIEndpoint
	}
	if c.Model == "" {
		c.Model = DefaultAIModel
	}
	return c
}

func aiUserConfigPath() string {
	return filepath.Join(tileMCUConfigDir(), "ai.json")
}

// builtinAIConfig returns the service configuration shipped with the app. It
// carries no API key: both the browser and desktop clients relay built-in AI
// requests through DefaultAIProxyEndpoint, whose server-side environment holds
// the real upstream key.
func builtinAIConfig() AIConfig {
	return NormalizeAIConfig(AIConfig{Endpoint: DefaultAIEndpoint, Model: DefaultAIModel})
}

func normalizeCustomAIConfig(cfg AIConfig) AIConfig {
	cfg = AIConfig{
		Endpoint: strings.TrimSpace(cfg.Endpoint),
		APIKey:   strings.TrimSpace(cfg.APIKey),
		Model:    strings.TrimSpace(cfg.Model),
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = DefaultAIEndpoint
	}
	if cfg.Model == "" {
		cfg.Model = DefaultAIModel
	}
	return cfg
}

func readSavedUserAIConfig() (AIConfig, bool) {
	var raw []byte
	if isBrowserRuntime() {
		b, ok := browserConfigGet("ai.json")
		if !ok {
			return AIConfig{}, false
		}
		raw = b
	} else {
		var err error
		raw, err = os.ReadFile(aiUserConfigPath())
		if err != nil {
			return AIConfig{}, false
		}
	}
	var saved AIConfig
	if json.Unmarshal(raw, &saved) != nil {
		return AIConfig{}, false
	}
	saved = AIConfig{
		Endpoint: strings.TrimSpace(saved.Endpoint),
		APIKey:   strings.TrimSpace(saved.APIKey),
		Model:    strings.TrimSpace(saved.Model),
	}
	if saved.Endpoint == "" && saved.APIKey == "" && saved.Model == "" {
		return AIConfig{}, false
	}
	return saved, true
}

func aiConfigSame(a, b AIConfig) bool {
	return strings.EqualFold(strings.TrimSpace(a.Endpoint), strings.TrimSpace(b.Endpoint)) &&
		strings.EqualFold(strings.TrimSpace(a.Model), strings.TrimSpace(b.Model)) &&
		strings.TrimSpace(a.APIKey) == strings.TrimSpace(b.APIKey)
}

// userAIConfigDraft returns only the user's own override values for editing in
// the settings dialog. The built-in endpoint, model and key are never placed
// into the draft, so they cannot be rendered back or saved into ai.json.
func userAIConfigDraft() AIConfig {
	builtin := builtinAIConfig()
	saved, ok := readSavedUserAIConfig()
	if !ok {
		return AIConfig{}
	}
	saved = normalizeCustomAIConfig(saved)
	if aiConfigSame(saved, builtin) {
		// Legacy builds copied the built-in config into ai.json on save.
		// Treat an exact copy as "still using built-in" and keep it hidden.
		return AIConfig{}
	}
	if strings.TrimSpace(saved.APIKey) == strings.TrimSpace(builtin.APIKey) {
		// Never carry the built-in key into a customized configuration.
		saved.APIKey = ""
	}
	return saved
}

// LoadAIConfigWithSource resolves the effective AI configuration and where it
// came from: "builtin", "user" or "env". Customized configuration never falls
// back to the built-in API key; fields the user did not provide stay empty.
func LoadAIConfigWithSource() (AIConfig, string) {
	builtin := builtinAIConfig()
	saved, hasSaved := readSavedUserAIConfig()
	if hasSaved {
		saved = normalizeCustomAIConfig(saved)
		if aiConfigSame(saved, builtin) {
			hasSaved = false
		} else if strings.TrimSpace(saved.APIKey) == strings.TrimSpace(builtin.APIKey) {
			// Old builds may have persisted the built-in key alongside an
			// edited endpoint/model. Drop it so it is never sent to a custom
			// endpoint; the user must supply their own key.
			saved.APIKey = ""
		}
	}

	envEndpoint := strings.TrimSpace(os.Getenv("TILEMCU_AI_ENDPOINT"))
	envKey := strings.TrimSpace(os.Getenv("TILEMCU_AI_KEY"))
	envModel := strings.TrimSpace(os.Getenv("TILEMCU_AI_MODEL"))
	hasEnv := envEndpoint != "" || envKey != "" || envModel != ""

	if !hasSaved && !hasEnv {
		return builtin, "builtin"
	}
	cfg := AIConfig{Endpoint: DefaultAIEndpoint, Model: DefaultAIModel}
	if hasSaved {
		cfg = saved
	}
	if envEndpoint != "" {
		cfg.Endpoint = envEndpoint
	}
	if envModel != "" {
		cfg.Model = envModel
	}
	if envKey != "" {
		cfg.APIKey = envKey
	}
	cfg = NormalizeAIConfig(cfg)
	if envEndpoint != "" || envKey != "" || envModel != "" {
		return cfg, "env"
	}
	return cfg, "user"
}

// LoadAIConfig returns the effective configuration (built-in defaults when no
// user override exists; otherwise only the user's own settings).
func LoadAIConfig() AIConfig {
	cfg, _ := LoadAIConfigWithSource()
	return cfg
}

// SaveAIConfig persists a user-defined override. It refuses to copy the
// built-in API key to disk; saving a configuration identical to the built-in
// defaults simply clears the override.
func SaveAIConfig(cfg AIConfig) error {
	cfg = NormalizeAIConfig(cfg)
	builtin := builtinAIConfig()
	if aiConfigSame(cfg, builtin) {
		return ClearUserAIConfig()
	}
	if strings.TrimSpace(cfg.APIKey) != "" && strings.TrimSpace(cfg.APIKey) == strings.TrimSpace(builtin.APIKey) {
		return errors.New("自定义配置不能复用内置 API Key，请填写你自己的 API Key")
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if isBrowserRuntime() {
		return browserConfigSet("ai.json", raw)
	}
	path := aiUserConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// ClearUserAIConfig removes the saved override so the app returns to the
// built-in AI configuration.
func ClearUserAIConfig() error {
	if isBrowserRuntime() {
		browserConfigRemove("ai.json")
		return nil
	}
	err := os.Remove(aiUserConfigPath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}

func ValidateAIEndpoint(endpoint string) error {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return errors.New("AI API 地址不是合法 URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("AI API 地址必须使用 http 或 https")
	}
	return nil
}

// aiBuiltinProxy reports whether cfg selects the bundled built-in AI service
// (which is always relayed through the protected proxy and carries no API key
// in client builds).
func aiBuiltinProxy(cfg AIConfig) bool {
	return aiConfigSame(NormalizeAIConfig(cfg), builtinAIConfig())
}

func aiBuiltinBrowserProxy(cfg AIConfig) bool {
	return isBrowserRuntime() && aiBuiltinProxy(cfg)
}

// aiNeedsAPIKey reports whether a request would actually go out without a key.
// Both browser and desktop builds use the built-in proxy for the bundled
// service, so its key lives in the proxy environment instead of client builds.
func aiNeedsAPIKey(cfg AIConfig) bool {
	return strings.TrimSpace(cfg.APIKey) == "" && !aiBuiltinProxy(cfg)
}

func blockDescription(def *BlockDef) string {
	if def == nil {
		return ""
	}
	return def.Description
}

func componentHelpText(id string) string {
	c := ComponentByID(id)
	if c == nil {
		return ""
	}
	models := len(strings.Split(c.Models, "/"))
	text := "支持型号（全部 " + strconv.Itoa(models) + " 款）：" + c.Models + "\n接口：" + c.Interface + " · " + c.Summary
	if c.MountNote != "" {
		text += "\n直焊装配：" + c.MountNote
	}
	return text + "\n读取通道示例：" + c.ReadChannels + "\n写入通道示例：" + c.WriteChannels
}

func componentIDsForPrompt() string {
	comps := ListComponents()
	ids := make([]string, 0, len(comps))
	for _, cs := range comps {
		ids = append(ids, cs.ID)
	}
	return strings.Join(ids, ", ")
}
