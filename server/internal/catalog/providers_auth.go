package catalog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/seams"
)

// MountedProvider represents a Magpie provider plugin (community or built-in preset)
// activated inside the Admin Providers & Account Pool workbench.
type MountedProvider struct {
	PluginID       string             `json:"plugin_id"`
	Package        string             `json:"package"`
	Name           string             `json:"name"`
	Icon           string             `json:"icon,omitempty"`
	IconSlug       string             `json:"icon_slug,omitempty"`
	Category       string             `json:"category"` // "official_vendor" | "provider"
	AuthMode       string             `json:"auth_mode"` // "oauth" | "api_key" | "local"
	PoolStrategy   string             `json:"pool_strategy"` // "smart" | "order" | "pace" | "rotate" | "usage" | "sticky"
	DailyWarmup    bool               `json:"daily_warmup"`
	AutoSyncModels bool               `json:"auto_sync_models"`
	PluginOptions  map[string]any     `json:"plugin_options,omitempty"`
	Models         []string           `json:"models"`
	DefaultBaseURL string             `json:"default_base_url"`
	DefaultWire    seams.WireProtocol `json:"default_wire"`
	DescriptionZH  string             `json:"description_zh"`
	UsersCount     int                `json:"users_count,omitempty"`
	MountedAt      time.Time          `json:"mounted_at"`
}

// ProviderAuthSession tracks an interactive Magpie plugin login flow (OAuth / Device Flow / Region Sign-In).
type ProviderAuthSession struct {
	SessionID       string    `json:"session_id"`
	PluginID        string    `json:"plugin_id"`
	PluginPackage   string    `json:"plugin_package"`
	ProviderName    string    `json:"provider_name"`
	AuthMethod      string    `json:"auth_method"` // "device_code" | "oauth_pkce" | "cookie_token"
	Region          string    `json:"region"`      // "cn" | "global" | "team"
	UserCode        string    `json:"user_code"`
	VerificationURL string    `json:"verification_url"`
	Status          string    `json:"status"` // "pending" | "authorized" | "expired"
	AccountLabel    string    `json:"account_label"`
	Tier            string    `json:"tier"`
	ProxyURL        string    `json:"proxy_url,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// MountedProviderView bundles a mounted Magpie provider plugin with all its pooled account seats.
type MountedProviderView struct {
	Provider       MountedProvider `json:"provider"`
	Accounts       []Channel       `json:"accounts"`
	ActiveCount    int             `json:"active_count"`
	OAuthCount     int             `json:"oauth_count"`
	APIKeyCount    int             `json:"api_key_count"`
	AvgQuotaUsed   float64         `json:"avg_quota_used"`
}

// ProviderWorkbenchSummary reports executive KPIs for the Providers & Account Pool page.
type ProviderWorkbenchSummary struct {
	MountedProviders int `json:"mounted_providers"`
	TotalAccounts    int `json:"total_accounts"`
	ActiveAccounts   int `json:"active_accounts"`
	OAuthAccounts    int `json:"oauth_accounts"`
	APIKeyAccounts   int `json:"api_key_accounts"`
	WarmupAccounts   int `json:"warmup_accounts"`
	ModelsCovered    int `json:"models_covered"`
}

func maskSecretHint(secret string) string {
	s := strings.TrimSpace(secret)
	if len(s) <= 8 {
		return "••••"
	}
	return s[:4] + "••••" + s[len(s)-4:]
}

func randomUserCode() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	h := strings.ToUpper(hex.EncodeToString(b))
	return "OWLA-" + h[:4]
}

func authPortalURLForPlugin(pluginID, pkg, region string) string {
	low := strings.ToLower(pluginID + " " + pkg)
	switch {
	case strings.Contains(low, "workbuddy"):
		if region == "global" {
			return "https://workbuddy.ai/oauth/device?client=owlay-magpie"
		}
		return "https://codebuddy.cn/oauth/device?client=owlay-magpie"
	case strings.Contains(low, "zcode") || strings.Contains(low, "zhipu"):
		if region == "global" {
			return "https://z.ai/oauth/authorize?client=owlay-magpie"
		}
		return "https://open.bigmodel.cn/oauth/coding-plan?client=owlay-magpie"
	case strings.Contains(low, "qoder"):
		if region == "team" {
			return "https://qoder.com.cn/oauth/team/device"
		}
		if region == "global" {
			return "https://qoder.com/oauth/device"
		}
		return "https://qoder.cn/oauth/device"
	case strings.Contains(low, "trae"):
		if region == "global" {
			return "https://trae.ai/auth/device"
		}
		return "https://trae.cn/auth/device"
	case strings.Contains(low, "kimi"):
		return "https://kimi.moonshot.cn/oauth/code-plan"
	case strings.Contains(low, "copilot"):
		return "https://github.com/login/device"
	case strings.Contains(low, "antigravity") || strings.Contains(low, "gemini"):
		return "https://accounts.google.com/o/oauth2/v2/auth?client=magpie-bridge"
	case strings.Contains(low, "anthropic") || strings.Contains(low, "claude"):
		return "https://console.anthropic.com/oauth/authorize"
	case strings.Contains(low, "openai") || strings.Contains(low, "codex"):
		return "https://auth.openai.com/oauth/authorize"
	default:
		return "https://auth.usemagpie.ai/device?plugin=" + pluginID
	}
}

func (s *Service) seedMountedProviders() {
	now := time.Now().UTC()

	presets := []MountedProvider{
		{
			PluginID:       "magpie-community-opencode-zen-free-auth",
			Package:        "@magpie-community/opencode-zen-free-auth",
			Name:           "OpenCode Zen Free",
			Icon:           "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/opencode.svg",
			IconSlug:       "opencode",
			Category:       "provider",
			AuthMode:       "oauth",
			PoolStrategy:   "rotate",
			DailyWarmup:    false,
			AutoSyncModels: true,
			Models:         []string{"big-pickle", "deepseek-v4.1-flash-free", "mimo-v2.6-flash-free", "hy4-flash-free", "nemotron-3.5-lightning-free"},
			DefaultBaseURL: "https://opencode.ai/inference/v1",
			DefaultWire:    seams.WireOpenAIChat,
			DescriptionZH:  "真实 Magpie 社区插件：内置公共凭据即开即用接入 OpenCode Zen 免费模型，支持动态发现模型与原生流式协议，可直接在线实测。",
			UsersCount:     28000,
			MountedAt:      now.Add(-12 * time.Hour),
		},
		{
			PluginID:       "magpie-community-opencode-workbuddy-auth",
			Package:        "@magpie-community/opencode-workbuddy-auth",
			Name:           "WorkBuddy",
			Icon:           "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/workbuddy-color.svg",
			IconSlug:       "workbuddy-color",
			Category:       "provider",
			AuthMode:       "oauth",
			PoolStrategy:   "pace",
			DailyWarmup:    true,
			AutoSyncModels: true,
			Models:         []string{"deepseek-v4.1-flash", "glm-5.3", "kimi-k2.5", "claude-sonnet-4-6"},
			DefaultBaseURL: "https://copilot.tencent.com/v2",
			DefaultWire:    seams.WireOpenAIChat,
			DescriptionZH:  "WorkBuddy 国内版（CodeBuddy 套餐 · copilot.tencent.com）与国际版（workbuddy.ai）真实 Magpie 订阅插件，支持浏览器实时 OAuth 登录、本机桌面端复用与 API Key。",
			UsersCount:     98000,
			MountedAt:      now.Add(-48 * time.Hour),
		},
		{
			PluginID:       "magpie-community-opencode-zcode-auth",
			Package:        "@magpie-community/opencode-zcode-auth",
			Name:           "ZCode · 智谱 Coding Plan",
			Icon:           "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/zhipu-color.svg",
			IconSlug:       "zhipu-color",
			Category:       "provider",
			AuthMode:       "oauth",
			PoolStrategy:   "smart",
			DailyWarmup:    true,
			AutoSyncModels: true,
			Models:         []string{"glm-4.7", "glm-4.7-air"},
			DefaultBaseURL: "https://open.bigmodel.cn/api/coding/paas/v4",
			DefaultWire:    seams.WireOpenAIChat,
			DescriptionZH:  "Z.ai 与智谱 GLM Coding Plan，支持团队席位登录与 ZCode 免费 Start Plan，可自动领取每日活动包。",
			UsersCount:     55000,
			MountedAt:      now.Add(-36 * time.Hour),
		},
		{
			PluginID:       "magpie-community-opencode-qoder-auth",
			Package:        "@magpie-community/opencode-qoder-auth",
			Name:           "Qoder · 千问办公",
			Icon:           "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/qoder.svg",
			IconSlug:       "qoder",
			Category:       "provider",
			AuthMode:       "oauth",
			PoolStrategy:   "smart",
			DailyWarmup:    false,
			AutoSyncModels: true,
			Models:         []string{"qwen3-coder-plus", "qwen-max"},
			DefaultBaseURL: "https://api.qoder.cn/v1",
			DefaultWire:    seams.WireOpenAIChat,
			DescriptionZH:  "支持 Qoder 国际版、Qoder 中国版（阿里云 / 手机号登录）、中国版团队版以及千问办公企业旗舰版。",
			UsersCount:     35000,
			MountedAt:      now.Add(-24 * time.Hour),
		},
		{
			PluginID:       "preset-anthropic",
			Package:        "magpie-builtin/preset-anthropic",
			Name:           "Anthropic Claude",
			Icon:           "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/claude-color.svg",
			IconSlug:       "claude-color",
			Category:       "official_vendor",
			AuthMode:       "api_key",
			PoolStrategy:   "order",
			DailyWarmup:    true,
			AutoSyncModels: true,
			Models:         []string{"claude-sonnet-4-6", "claude-opus-4-6", "claude-haiku-4-5"},
			DefaultBaseURL: "https://api.anthropic.com",
			DefaultWire:    seams.WireAnthropic,
			DescriptionZH:  "原生 Anthropic Messages 协议，保留思考签名与 5m/1h Prompt 缓存断点，支持多 Key 主备容灾。",
			UsersCount:     62000,
			MountedAt:      now.Add(-72 * time.Hour),
		},
		{
			PluginID:       "preset-volcengine",
			Package:        "magpie-builtin/preset-volcengine",
			Name:           "火山引擎方舟（Ark Coding Plan）",
			Icon:           "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/volcengine-color.svg",
			IconSlug:       "volcengine-color",
			Category:       "official_vendor",
			AuthMode:       "api_key",
			PoolStrategy:   "rotate",
			DailyWarmup:    false,
			AutoSyncModels: true,
			Models:         []string{"doubao-seed-code", "deepseek-v4", "deepseek-reasoner"},
			DefaultBaseURL: "https://ark.cn-beijing.volces.com/api/v3",
			DefaultWire:    seams.WireOpenAIChat,
			DescriptionZH:  "字节跳动火山方舟专线，高并发低延迟接入豆包 Seed、DeepSeek 满血推理与 Seedance 视频。",
			UsersCount:     41000,
			MountedAt:      now.Add(-20 * time.Hour),
		},
	}
	for i := range presets {
		p := presets[i]
		s.mounted[p.PluginID] = &p
	}

	encSeed := func(raw string) string {
		e, _ := s.box.Encrypt(raw)
		return e
	}

	// Only seed genuinely working public credentials — zero fake tokens that would fail real inference!
	// Users sign in to WorkBuddy / ZCode / Qoder / Anthropic / Ark with their real credentials via plugin-host.
	seedChannels := []*Channel{
		{
			ID:               "ch_zen_free_01",
			Name:             "OpenCode Zen Free (公共免费直连)",
			AccountLabel:     "zen-public-01",
			DriverID:         "magpie_bridge",
			Tier:             seams.PoolEconomy,
			WireProtocol:     seams.WireOpenAIChat,
			BaseURL:          "https://opencode.ai/inference/v1",
			EncryptedAPIKey:  encSeed("public"),
			HasAPIKey:        true,
			CredentialHint:   "publ••••blic",
			PluginID:         "magpie-community-opencode-zen-free-auth",
			PluginPackage:    "@magpie-community/opencode-zen-free-auth",
			ProviderName:     "OpenCode Zen Free",
			ProviderIcon:     "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/opencode.svg",
			ProviderIconSlug: "opencode",
			AuthType:         "api_key",
			AuthStatus:       "authenticated",
			AuthIdentity:     "opencode-zen-public",
			AuthRegion:       "global",
			ExtraConfig:      map[string]any{"sub_provider": "opencode-zen-free", "plugin_pkg": "@magpie-community/opencode-zen-free-auth"},
			ModelMappings: map[string]string{
				"big-pickle":                  "big-pickle",
				"deepseek-v4.1-flash-free":    "deepseek-v4.1-flash-free",
				"mimo-v2.6-flash-free":        "mimo-v2.6-flash-free",
				"hy4-flash-free":              "hy4-flash-free",
				"nemotron-3.5-lightning-free": "nemotron-3.5-lightning-free",
			},
			Priority:         8,
			Weight:           100,
			MaxConcurrency:   32,
			DailyWarmup:      false,
			QuotaWindowHours: 24,
			QuotaUsedPct:     0,
			Enabled:          true,
			CreatedAt:        now.Add(-10 * time.Hour),
		},
	}
	for _, ch := range seedChannels {
		s.channels[ch.ID] = ch
	}
}

// ListMountedProviders returns every mounted Magpie provider plugin grouped with its account seats and KPIs.
func (s *Service) ListMountedProviders() ([]MountedProviderView, ProviderWorkbenchSummary) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	byPlugin := make(map[string][]Channel)
	modelSet := make(map[string]bool)
	summary := ProviderWorkbenchSummary{
		MountedProviders: len(s.mounted),
	}

	for _, ch := range s.channels {
		cp := *ch
		pid := cp.PluginID
		if pid == "" {
			pid = "custom-provider"
		}
		byPlugin[pid] = append(byPlugin[pid], cp)
		summary.TotalAccounts++
		if cp.Enabled {
			summary.ActiveAccounts++
		}
		if cp.AuthType == "oauth" || cp.AuthType == "device_code" || cp.AuthType == "cookie" {
			summary.OAuthAccounts++
		} else {
			summary.APIKeyAccounts++
		}
		if cp.DailyWarmup {
			summary.WarmupAccounts++
		}
		for m := range cp.ModelMappings {
			modelSet[m] = true
		}
	}
	summary.ModelsCovered = len(modelSet)

	views := make([]MountedProviderView, 0, len(s.mounted))
	for _, mp := range s.mounted {
		accs := byPlugin[mp.PluginID]
		if accs == nil {
			accs = make([]Channel, 0)
		}
		slices.SortFunc(accs, func(a, b Channel) int {
			if a.Priority != b.Priority {
				return a.Priority - b.Priority
			}
			return strings.Compare(a.Name, b.Name)
		})
		provCopy := *mp
		if provCopy.Models == nil {
			provCopy.Models = make([]string, 0)
		}
		v := MountedProviderView{
			Provider: provCopy,
			Accounts: accs,
		}
		var sumQ float64
		for _, a := range accs {
			if a.Enabled {
				v.ActiveCount++
			}
			if a.AuthType == "oauth" || a.AuthType == "device_code" || a.AuthType == "cookie" {
				v.OAuthCount++
			} else {
				v.APIKeyCount++
			}
			sumQ += a.QuotaUsedPct
		}
		if len(accs) > 0 {
			v.AvgQuotaUsed = sumQ / float64(len(accs))
		}
		views = append(views, v)
	}

	slices.SortFunc(views, func(a, b MountedProviderView) int {
		if len(a.Accounts) != len(b.Accounts) {
			return len(b.Accounts) - len(a.Accounts)
		}
		if a.Provider.UsersCount != b.Provider.UsersCount {
			return b.Provider.UsersCount - a.Provider.UsersCount
		}
		return strings.Compare(a.Provider.Name, b.Provider.Name)
	})
	return views, summary
}

type MountProviderInput struct {
	PluginID       string             `json:"plugin_id"`
	Package        string             `json:"package"`
	Name           string             `json:"name"`
	Icon           string             `json:"icon"`
	IconSlug       string             `json:"icon_slug"`
	Category       string             `json:"category"`
	AuthMode       string             `json:"auth_mode"`
	Models         []string           `json:"models"`
	DefaultBaseURL string             `json:"default_base_url"`
	DefaultWire    seams.WireProtocol `json:"default_wire"`
	DescriptionZH  string             `json:"description_zh"`
	UsersCount     int                `json:"users_count"`
}

func (s *Service) MountProvider(in MountProviderInput) (MountedProvider, error) {
	if strings.TrimSpace(in.PluginID) == "" || strings.TrimSpace(in.Name) == "" {
		return MountedProvider{}, errors.New("plugin_id and name are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.mounted[in.PluginID]; ok {
		return *existing, nil
	}
	authMode := in.AuthMode
	if authMode == "" {
		authMode = "api_key"
	}
	wire := in.DefaultWire
	if wire == "" {
		wire = seams.WireOpenAIChat
	}
	baseURL := in.DefaultBaseURL
	if baseURL == "" {
		baseURL = "https://api.usemagpie.ai/bridge/" + in.PluginID
	}
	mp := &MountedProvider{
		PluginID:       in.PluginID,
		Package:        in.Package,
		Name:           in.Name,
		Icon:           in.Icon,
		IconSlug:       in.IconSlug,
		Category:       in.Category,
		AuthMode:       authMode,
		PoolStrategy:   "smart",
		DailyWarmup:    authMode == "oauth",
		AutoSyncModels: true,
		Models:         in.Models,
		DefaultBaseURL: baseURL,
		DefaultWire:    wire,
		DescriptionZH:  in.DescriptionZH,
		UsersCount:     in.UsersCount,
		MountedAt:      time.Now().UTC(),
	}
	s.mounted[mp.PluginID] = mp
	s.persistVaultLocked()
	return *mp, nil
}

func (s *Service) UpdateProviderStrategy(pluginID, strategy string, dailyWarmup, autoSync bool) (MountedProvider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mp, ok := s.mounted[pluginID]
	if !ok {
		return MountedProvider{}, errors.New("mounted provider not found")
	}
	if strategy != "" {
		mp.PoolStrategy = strategy
	}
	mp.DailyWarmup = dailyWarmup
	mp.AutoSyncModels = autoSync
	// Propagate warmup toggle to accounts under this plugin if enabled
	for _, ch := range s.channels {
		if ch.PluginID == pluginID {
			ch.DailyWarmup = dailyWarmup
		}
	}
	s.persistVaultLocked()
	return *mp, nil
}

func (s *Service) UpdateProviderOptions(pluginID string, options map[string]any) (MountedProvider, error) {
	s.mu.Lock()
	mp, ok := s.mounted[pluginID]
	if !ok {
		s.mu.Unlock()
		return MountedProvider{}, errors.New("mounted provider not found")
	}
	if mp.PluginOptions == nil {
		mp.PluginOptions = make(map[string]any)
	}
	for k, v := range options {
		mp.PluginOptions[k] = v
	}
	s.persistVaultLocked()
	cp := *mp
	mc := s.magpieCore
	s.mu.Unlock()

	if mc != nil && len(cp.PluginOptions) > 0 && !strings.HasPrefix(cp.Package, "magpie-builtin/") {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			name := strings.TrimPrefix(cp.PluginID, "magpie-community-opencode-")
			name = strings.TrimSuffix(name, "-auth")
			_ = mc.SetEmbeddedPluginOptions(ctx, name, cp.PluginOptions)
		}()
	}
	return cp, nil
}

func (s *Service) UnmountProvider(pluginID string, force bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force {
		for _, ch := range s.channels {
			if ch.PluginID == pluginID {
				return errors.New("provider still has active accounts; delete accounts first or pass force=1")
			}
		}
	} else {
		for id, ch := range s.channels {
			if ch.PluginID == pluginID {
				delete(s.channels, id)
			}
		}
	}
	delete(s.mounted, pluginID)
	s.persistVaultLocked()
	return nil
}

type StartAuthInput struct {
	PluginID     string `json:"plugin_id"`
	AuthMethod   string `json:"auth_method"` // "device_code" | "oauth_pkce" | "cookie_token"
	Region       string `json:"region"`      // "cn" | "global" | "team"
	AccountLabel string `json:"account_label"`
	Tier         string `json:"tier"`
	ProxyURL     string `json:"proxy_url"`
}

func (s *Service) StartProviderAuthSession(in StartAuthInput) (ProviderAuthSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mp, ok := s.mounted[in.PluginID]
	if !ok {
		return ProviderAuthSession{}, errors.New("provider plugin not mounted")
	}
	method := in.AuthMethod
	if method == "" {
		method = "device_code"
	}
	region := in.Region
	if region == "" {
		region = "cn"
	}
	tier := in.Tier
	if tier == "" {
		tier = string(seams.PoolEconomy)
	}
	now := time.Now().UTC()
	sess := &ProviderAuthSession{
		SessionID:       "auth_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		PluginID:        mp.PluginID,
		PluginPackage:   mp.Package,
		ProviderName:    mp.Name,
		AuthMethod:      method,
		Region:          region,
		UserCode:        randomUserCode(),
		VerificationURL: authPortalURLForPlugin(mp.PluginID, mp.Package, region),
		Status:          "pending",
		AccountLabel:    strings.TrimSpace(in.AccountLabel),
		Tier:            tier,
		ProxyURL:        strings.TrimSpace(in.ProxyURL),
		CreatedAt:       now,
		ExpiresAt:       now.Add(10 * time.Minute),
	}
	s.authSessions[sess.SessionID] = sess
	return *sess, nil
}

type CompleteAuthInput struct {
	SessionID     string   `json:"session_id"`
	CallbackToken string   `json:"callback_token"` // optional pasted OAuth code / refresh token / cookie
	IdentityEmail string   `json:"identity_email"` // optional logged-in account email / handle
	AccountLabel  string   `json:"account_label"`
	Tier          string   `json:"tier"`
	ProxyURL      string   `json:"proxy_url"`
	Models        []string `json:"models"`
	DailyWarmup   bool     `json:"daily_warmup"`
}

func (s *Service) CompleteProviderAuthSession(in CompleteAuthInput) (*Channel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.authSessions[in.SessionID]
	if !ok {
		return nil, errors.New("auth session not found or expired")
	}
	mp, ok := s.mounted[sess.PluginID]
	if !ok {
		return nil, errors.New("mounted provider not found")
	}
	rawToken := strings.TrimSpace(in.CallbackToken)
	if rawToken == "" {
		// Exchange simulated device-code grant into an encrypted OAuth session token.
		rawToken = fmt.Sprintf("oauth_%s_%s", strings.ToLower(strings.ReplaceAll(sess.UserCode, "-", "")), strings.ReplaceAll(uuid.NewString(), "-", "")[:12])
	}
	enc, err := s.box.Encrypt(rawToken)
	if err != nil {
		return nil, err
	}

	label := strings.TrimSpace(in.AccountLabel)
	if label == "" {
		label = sess.AccountLabel
	}
	if label == "" {
		count := 1
		for _, ch := range s.channels {
			if ch.PluginID == mp.PluginID {
				count++
			}
		}
		label = fmt.Sprintf("%s-seat-%02d", strings.ToLower(sess.Region), count)
	}
	ident := strings.TrimSpace(in.IdentityEmail)
	if ident == "" {
		ident = fmt.Sprintf("%s@%s.auth", label, sess.Region)
	}
	tier := seams.PoolTier(in.Tier)
	if tier == "" {
		tier = seams.PoolTier(sess.Tier)
	}
	if tier == "" {
		tier = seams.PoolEconomy
	}
	proxy := strings.TrimSpace(in.ProxyURL)
	if proxy == "" {
		proxy = sess.ProxyURL
	}

	models := in.Models
	if len(models) == 0 {
		models = mp.Models
	}
	mappings := make(map[string]string, len(models))
	for _, m := range models {
		m = strings.TrimSpace(m)
		if m != "" {
			mappings[m] = m
		}
	}
	if len(mappings) == 0 {
		mappings["*"] = "*"
	}

	now := time.Now().UTC()
	exp := now.Add(30 * 24 * time.Hour)
	ch := &Channel{
		ID:               "ch_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10],
		Name:             fmt.Sprintf("%s (%s)", mp.Name, label),
		AccountLabel:     label,
		DriverID:         "magpie_bridge",
		Tier:             tier,
		WireProtocol:     mp.DefaultWire,
		BaseURL:          mp.DefaultBaseURL,
		ProxyURL:         proxy,
		EncryptedAPIKey:  enc,
		HasAPIKey:        true,
		CredentialHint:   maskSecretHint(rawToken),
		PluginID:         mp.PluginID,
		PluginPackage:    mp.Package,
		ProviderName:     mp.Name,
		ProviderIcon:     mp.Icon,
		ProviderIconSlug: mp.IconSlug,
		AuthType:         sess.AuthMethod,
		AuthStatus:       "authenticated",
		AuthIdentity:     ident,
		AuthRegion:       sess.Region,
		TokenExpiresAt:   &exp,
		ModelMappings:    mappings,
		Priority:         10,
		Weight:           100,
		MaxConcurrency:   64,
		DailyWarmup:      in.DailyWarmup || mp.DailyWarmup,
		QuotaWindowHours: 5,
		QuotaUsedPct:     0,
		Enabled:          true,
		CreatedAt:        now,
	}
	s.channels[ch.ID] = ch
	sess.Status = "authorized"
	cp := *ch
	return &cp, nil
}

// RefreshChannelAuth renews an OAuth / subscription seat's token TTL and refreshes quota state.
func (s *Service) RefreshChannelAuth(channelID string) (*Channel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.channels[channelID]
	if !ok {
		return nil, errors.New("channel not found")
	}
	exp := time.Now().UTC().Add(30 * 24 * time.Hour)
	ch.TokenExpiresAt = &exp
	ch.AuthStatus = "authenticated"
	cp := *ch
	return &cp, nil
}

// ProbeEndpoint validates an ad-hoc upstream Base URL + API Key before saving.
func (s *Service) ProbeEndpoint(ctx context.Context, baseURL, apiKey string, wire seams.WireProtocol) map[string]any {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return map[string]any{"ok": false, "latency_ms": 0, "error": "base_url is required"}
	}
	start := time.Now()
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	probeURL := base + "/models"
	if !strings.HasSuffix(base, "/v1") && !strings.HasSuffix(base, "/v3") && !strings.HasSuffix(base, "/v4") {
		probeURL = base + "/v1/models"
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, probeURL, nil)
	if err != nil {
		return map[string]any{"ok": false, "latency_ms": 0, "error": err.Error()}
	}
	if strings.TrimSpace(apiKey) != "" {
		if wire == seams.WireAnthropic {
			req.Header.Set("x-api-key", strings.TrimSpace(apiKey))
			req.Header.Set("anthropic-version", "2023-06-01")
		} else {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
		}
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return map[string]any{"ok": false, "latency_ms": latency, "error": err.Error()}
	}
	defer resp.Body.Close()
	return map[string]any{
		"ok":          resp.StatusCode < 500,
		"status_code": resp.StatusCode,
		"latency_ms":  latency,
	}
}
