package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/seams"
	"mtsec/kernel/security"
	"mtsec/server/internal/edgenet"
)

type RoutingGroup struct {
	ID             string                `json:"id"`
	Name           string                `json:"name"`
	Tier           seams.PoolTier        `json:"tier"`
	Strategy       seams.RoutingStrategy `json:"strategy"` // smart | order | pace | rotate | usage | sticky
	ChannelIDs     []string              `json:"channel_ids"`
	NestedGroupIDs []string              `json:"nested_group_ids,omitempty"`
	Description    string                `json:"description"`
	Enabled        bool                  `json:"enabled"`
	UpdatedAt      time.Time             `json:"updated_at"`
}

type Channel struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	AccountLabel     string             `json:"account_label,omitempty"`
	DriverID         string             `json:"driver_id"` // "native_http" | "magpie_bridge"
	Tier             seams.PoolTier     `json:"tier"`
	WireProtocol     seams.WireProtocol `json:"wire_protocol"`
	BaseURL          string             `json:"base_url"`
	ProxyURL         string             `json:"proxy_url,omitempty"`
	EncryptedAPIKey  string             `json:"-"`
	HasAPIKey        bool               `json:"has_api_key"`
	CredentialHint   string             `json:"credential_hint,omitempty"`
	PluginID         string             `json:"plugin_id,omitempty"`
	PluginPackage    string             `json:"plugin_package,omitempty"`
	ProviderName     string             `json:"provider_name,omitempty"`
	ProviderIcon     string             `json:"provider_icon,omitempty"`
	ProviderIconSlug string             `json:"provider_icon_slug,omitempty"`
	AuthType         string             `json:"auth_type,omitempty"`     // "oauth" | "device_code" | "api_key" | "cookie" | "local"
	AuthStatus       string             `json:"auth_status,omitempty"`   // "authenticated" | "configured" | "expiring" | "expired"
	AuthIdentity     string             `json:"auth_identity,omitempty"` // logged-in email / org / seat
	AuthRegion       string             `json:"auth_region,omitempty"`   // "cn" | "global" | "team"
	TokenExpiresAt   *time.Time         `json:"token_expires_at,omitempty"`
	ExtraConfig      map[string]any     `json:"extra_config,omitempty"`
	ModelMappings    map[string]string  `json:"model_mappings"` // logical_model -> upstream_model
	Priority         int                `json:"priority"`
	Weight           int                `json:"weight"`
	MaxConcurrency   int                `json:"max_concurrency"`
	DailyWarmup      bool               `json:"daily_warmup"`
	QuotaWindowHours int                `json:"quota_window_hours"`
	QuotaUsedPct     float64            `json:"quota_used_pct"`
	Enabled          bool               `json:"enabled"`
	CreatedAt        time.Time          `json:"created_at"`
}

type ModelBillingTier struct {
	Unit          string `json:"unit"`           // "按Token" | "按秒" | "按次" | "按张" | "按分钟" | "共享池"
	UnitEN        string `json:"unit_en"`        // "Token" | "Per Sec" | "Per Run" | "Per Img" | "Per Min" | "Shared"
	Spec          string `json:"spec"`           // e.g. "720p", "720-10 · 720p · 1–10s", "≤200K 标准"
	CurrentPrice  string `json:"current_price"`  // e.g. "¥0.19/秒"
	SupplierPrice string `json:"supplier_price"` // e.g. "¥0.19/秒"
	RetailPrice   string `json:"retail_price"`   // e.g. "¥0.29/秒"
	DiffLabel     string `json:"diff_label"`     // e.g. "一致" | "新增档位" | "+¥0.200 (+66.7%)" | "立省 50%"
	DiffTone      string `json:"diff_tone"`      // "neutral" | "emerald" | "amber" | "rose" | "violet"
}

type ModelCatalogItem struct {
	ID               string               `json:"id"`
	DisplayName      string               `json:"display_name"`
	OwnedBy          string               `json:"owned_by"`
	Category         string               `json:"category"` // "text" | "image" | "video" | "audio"
	MarkupRatio      float64              `json:"markup_ratio"`
	AuditStatus      string               `json:"audit_status"` // "consistent" | "changed" | "increased" | "new_tier"
	Protocols        []seams.WireProtocol `json:"protocols"`
	ContextWindow    int64                `json:"context_window"`
	SupportsThinking bool                 `json:"supports_thinking"`
	SupportsCache    bool                 `json:"supports_cache"`
	SupportsVision   bool                 `json:"supports_vision"`
	SupportsTools    bool                 `json:"supports_tools"`
	AvailableTiers   []seams.PoolTier     `json:"available_tiers"`
	BillingTiers     []ModelBillingTier   `json:"billing_tiers"`
	PricingOfficial  *seams.PricingRule   `json:"pricing_official,omitempty"`
	PricingCommunity *seams.PricingRule   `json:"pricing_community,omitempty"`
	Healthy          bool                 `json:"healthy"`
	AvgTTFTMs        int64                `json:"avg_ttft_ms"`
}

// StateVault decouples catalog persistence from the concrete Tier 1 storage plugin.
type StateVault interface {
	SaveJSON(key string, payload any) error
	LoadJSON(key string, out any) (bool, error)
}

// EmbeddedMagpieCore decouples catalog routing & credential sync from the Tier 1 Built-In Magpie Core plugin.
type EmbeddedMagpieCore interface {
	IsHealthy() bool
	Endpoint() string
	GatewayKey() string
	HasModel(providerModelID string) bool
	InstallEmbeddedPlugin(ctx context.Context, specOrPath string) (string, error)
	SyncPluginAuthToEmbeddedCore(providerID string, rawCred string) error
	SyncPresetProviderToEmbeddedCore(ctx context.Context, presetID, apiKey string) error
	SetEmbeddedPluginOptions(ctx context.Context, pluginName string, opts map[string]any) error
}

// Service manages logical models, encrypted upstream channels, tariffs (with Margin Guard),
// and implements pipeline.TargetResolver across the Embedded Official Magpie Core, native channels, and live EdgeHub nodes.
type Service struct {
	box             *security.SecretBox
	pricing         seams.PricingCalculator
	edgeHub         *edgenet.Hub
	vault           StateVault
	magpieCore      EmbeddedMagpieCore
	pluginHostURL   string
	pluginHostToken string

	mu              sync.RWMutex
	channels        map[string]*Channel
	mounted         map[string]*MountedProvider     // pluginID -> mounted Magpie provider plugin
	authSessions    map[string]*ProviderAuthSession // sessionID -> interactive plugin login session
	groups          map[string]*RoutingGroup
	rules           map[string]seams.PricingRule // model|tier -> rule
	models          map[string]*ModelCatalogItem
	extras          *magpieExtras
	userExtras      map[string]*magpieExtras // accountID -> isolated per-user Magpie workspace config
}

type persistedUserScope struct {
	Intent          *IntentConfig              `json:"intent,omitempty"`
	Middlewares     map[string]*MiddlewareRule `json:"middlewares,omitempty"`
	Masking         *MaskingPolicy             `json:"masking,omitempty"`
	SearchProviders map[string]*SearchProvider `json:"search_providers,omitempty"`
	Library         map[string]*LibraryItem    `json:"library,omitempty"`
	Settings        *GatewaySettings           `json:"settings,omitempty"`
}

type persistedCatalogState struct {
	Mounted         map[string]*MountedProvider     `json:"mounted"`
	Channels        map[string]*persistedChannel    `json:"channels"`
	Groups          map[string]*RoutingGroup        `json:"groups"`
	Rules           map[string]seams.PricingRule    `json:"rules,omitempty"`
	Models          map[string]*ModelCatalogItem    `json:"models,omitempty"`
	Intent          *IntentConfig                   `json:"intent,omitempty"`
	Middlewares     map[string]*MiddlewareRule      `json:"middlewares,omitempty"`
	Masking         *MaskingPolicy                  `json:"masking,omitempty"`
	SearchProviders map[string]*SearchProvider      `json:"search_providers,omitempty"`
	Library         map[string]*LibraryItem         `json:"library,omitempty"`
	Settings        *GatewaySettings                `json:"settings,omitempty"`
	SharerSplit     *SharerSplitPolicy              `json:"sharer_split,omitempty"`
	UserExtras      map[string]*persistedUserScope  `json:"user_extras,omitempty"`
}

type persistedChannel struct {
	Channel
	EncryptedAPIKey string `json:"encrypted_api_key,omitempty"`
}

func (s *Service) AttachVault(v StateVault) {
	if v == nil {
		return
	}
	s.mu.Lock()
	s.vault = v
	var saved persistedCatalogState
	ok, err := v.LoadJSON("catalog_state", &saved)
	dirty := false
	if err == nil && ok {
		if len(saved.Mounted) > 0 {
			for _, mp := range saved.Mounted {
				if mp != nil && strings.Contains(mp.Icon, "zcode.svg") {
					mp.Icon = "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/zhipu-color.svg"
					mp.IconSlug = "zhipu-color"
					dirty = true
				}
			}
			s.mounted = saved.Mounted
		}
		if len(saved.Channels) > 0 {
			legacyDemoHints := map[string]string{
				"ch_wb_seat01":    "wb_o••••a7bc",
				"ch_zcode_seat01": "zcod••••1e88",
				"ch_ant_prod01":   "sk-a••••92c1",
				"ch_ant_prod02":   "sk-a••••44d9",
				"ch_ark_03":       "ark-••••71e3",
			}
			restored := make(map[string]*Channel, len(saved.Channels))
			for id, pc := range saved.Channels {
				if badHint, isLegacyDemo := legacyDemoHints[id]; isLegacyDemo && pc.CredentialHint == badHint {
					// Safely remove legacy hardcoded demo tokens while keeping EVERY real user account intact!
					dirty = true
					continue
				}
				ch := pc.Channel
				ch.EncryptedAPIKey = pc.EncryptedAPIKey
				ch.HasAPIKey = ch.EncryptedAPIKey != ""
				restored[id] = &ch
			}
			s.channels = restored
		}
		if len(saved.Groups) > 0 {
			s.groups = saved.Groups
		}
		if len(saved.Rules) > 0 {
			for k, r := range saved.Rules {
				s.rules[k] = r
			}
		}
		if len(saved.Models) > 0 {
			for k, m := range saved.Models {
				if m != nil {
					cp := *m
					s.models[k] = &cp
				}
			}
		}
		if saved.Intent != nil {
			s.extras.intent = *saved.Intent
		}
		if len(saved.Middlewares) > 0 {
			s.extras.middlewares = saved.Middlewares
		}
		if saved.Masking != nil {
			s.extras.masking = *saved.Masking
		}
		if len(saved.SearchProviders) > 0 {
			s.extras.searchProviders = saved.SearchProviders
		}
		if len(saved.Library) > 0 {
			s.extras.library = saved.Library
		}
		if saved.Settings != nil {
			s.extras.settings = *saved.Settings
		}
		if saved.SharerSplit != nil {
			s.extras.sharerSplit = *saved.SharerSplit
		}
		if len(saved.UserExtras) > 0 {
			for accID, ue := range saved.UserExtras {
				if ue == nil {
					continue
				}
				ex := newMagpieExtras()
				if ue.Intent != nil {
					ex.intent = *ue.Intent
				}
				if len(ue.Middlewares) > 0 {
					ex.middlewares = ue.Middlewares
				}
				if ue.Masking != nil {
					ex.masking = *ue.Masking
				}
				if len(ue.SearchProviders) > 0 {
					ex.searchProviders = ue.SearchProviders
				}
				if len(ue.Library) > 0 {
					ex.library = ue.Library
				}
				if ue.Settings != nil {
					ex.settings = *ue.Settings
				}
				s.userExtras[accID] = ex
			}
		}
	}
	if dirty {
		s.persistVaultLocked()
	}
	s.mu.Unlock()
}

func (s *Service) persistVaultLocked() {
	if s.vault == nil {
		return
	}
	chs := make(map[string]*persistedChannel, len(s.channels))
	for id, ch := range s.channels {
		chs[id] = &persistedChannel{
			Channel:         *ch,
			EncryptedAPIKey: ch.EncryptedAPIKey,
		}
	}
	mountedCopy := make(map[string]*MountedProvider, len(s.mounted))
	for k, v := range s.mounted {
		cp := *v
		mountedCopy[k] = &cp
	}
	groupsCopy := make(map[string]*RoutingGroup, len(s.groups))
	for k, v := range s.groups {
		cp := *v
		groupsCopy[k] = &cp
	}
	rulesCopy := make(map[string]seams.PricingRule, len(s.rules))
	for k, v := range s.rules {
		rulesCopy[k] = v
	}
	modelsCopy := make(map[string]*ModelCatalogItem, len(s.models))
	for k, v := range s.models {
		if v != nil {
			cp := *v
			modelsCopy[k] = &cp
		}
	}
	intentCopy := s.extras.intent
	maskCopy := s.extras.masking
	settingsCopy := s.extras.settings
	splitCopy := s.extras.sharerSplit
	userExtrasCopy := make(map[string]*persistedUserScope, len(s.userExtras))
	for accID, ex := range s.userExtras {
		if ex == nil {
			continue
		}
		ic := ex.intent
		mc := ex.masking
		sc := ex.settings
		userExtrasCopy[accID] = &persistedUserScope{
			Intent:          &ic,
			Middlewares:     ex.middlewares,
			Masking:         &mc,
			SearchProviders: ex.searchProviders,
			Library:         ex.library,
			Settings:        &sc,
		}
	}
	_ = s.vault.SaveJSON("catalog_state", persistedCatalogState{
		Mounted:         mountedCopy,
		Channels:        chs,
		Groups:          groupsCopy,
		Rules:           rulesCopy,
		Models:          modelsCopy,
		Intent:          &intentCopy,
		Middlewares:     s.extras.middlewares,
		Masking:         &maskCopy,
		SearchProviders: s.extras.searchProviders,
		Library:         s.extras.library,
		Settings:        &settingsCopy,
		SharerSplit:     &splitCopy,
		UserExtras:      userExtrasCopy,
	})
}

// UpdateChannelRefreshedAuth re-encrypts & persists OAuth credentials silently renewed by a Magpie plugin.
func (s *Service) UpdateChannelRefreshedAuth(channelID string, refreshedAuthJSON string) {
	if channelID == "" || strings.TrimSpace(refreshedAuthJSON) == "" {
		return
	}
	enc, err := s.box.Encrypt(refreshedAuthJSON)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch, ok := s.channels[channelID]; ok {
		ch.EncryptedAPIKey = enc
		ch.HasAPIKey = true
		ch.AuthStatus = "authenticated"
		exp := time.Now().UTC().Add(30 * 24 * time.Hour)
		ch.TokenExpiresAt = &exp
		s.persistVaultLocked()
	}
}

func NewService(box *security.SecretBox, calc seams.PricingCalculator, hub *edgenet.Hub) *Service {
	s := &Service{
		box:           box,
		pricing:       calc,
		edgeHub:       hub,
		pluginHostURL: "http://127.0.0.1:9090",
		channels:      make(map[string]*Channel),
		mounted:       make(map[string]*MountedProvider),
		authSessions:  make(map[string]*ProviderAuthSession),
		groups:        make(map[string]*RoutingGroup),
		rules:         make(map[string]seams.PricingRule),
		models:        make(map[string]*ModelCatalogItem),
		extras:        newMagpieExtras(),
		userExtras:    make(map[string]*magpieExtras),
	}
	s.seedDefaults()
	s.seedMountedProviders()
	return s
}

func (s *Service) SetPluginHost(url, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(url) != "" {
		s.pluginHostURL = strings.TrimRight(strings.TrimSpace(url), "/")
	}
	s.pluginHostToken = strings.TrimSpace(token)
}

func (s *Service) SetMagpieCore(mc EmbeddedMagpieCore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.magpieCore = mc
}

type SaveChannelInput struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	AccountLabel     string             `json:"account_label"`
	DriverID         string             `json:"driver_id"`
	Tier             seams.PoolTier     `json:"tier"`
	WireProtocol     seams.WireProtocol `json:"wire_protocol"`
	BaseURL          string             `json:"base_url"`
	ProxyURL         string             `json:"proxy_url"`
	APIKey           string             `json:"api_key"`
	PluginID         string             `json:"plugin_id"`
	PluginPackage    string             `json:"plugin_package"`
	ProviderName     string             `json:"provider_name"`
	ProviderIcon     string             `json:"provider_icon"`
	ProviderIconSlug string             `json:"provider_icon_slug"`
	AuthType         string             `json:"auth_type"`
	AuthStatus       string             `json:"auth_status"`
	AuthIdentity     string             `json:"auth_identity"`
	AuthRegion       string             `json:"auth_region"`
	ExtraConfig      map[string]any     `json:"extra_config"`
	ModelMappings    map[string]string  `json:"model_mappings"`
	Priority         int                `json:"priority"`
	Weight           int                `json:"weight"`
	MaxConcurrency   int                `json:"max_concurrency"`
	DailyWarmup      bool               `json:"daily_warmup"`
	QuotaWindowHours int                `json:"quota_window_hours"`
	QuotaUsedPct     float64            `json:"quota_used_pct"`
	Enabled          bool               `json:"enabled"`
}

func (s *Service) SaveChannel(in SaveChannelInput) (*Channel, error) {
	if in.Name == "" || in.BaseURL == "" {
		return nil, errors.New("channel name and base_url required")
	}
	if in.DriverID == "" {
		in.DriverID = "native_http"
	}
	if in.Tier == "" {
		in.Tier = seams.PoolOfficial
	}
	if in.WireProtocol == "" {
		in.WireProtocol = seams.WireOpenAIChat
	}
	if in.Priority == 0 {
		in.Priority = 10
	}
	if in.Weight == 0 {
		in.Weight = 100
	}
	if in.MaxConcurrency == 0 {
		in.MaxConcurrency = 128
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	id := in.ID
	if id == "" {
		id = "ch_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	}
	encKey := ""
	credHint := ""
	var existingExpires *time.Time
	var existingAuthStatus string
	if existing, ok := s.channels[id]; ok {
		encKey = existing.EncryptedAPIKey
		credHint = existing.CredentialHint
		existingExpires = existing.TokenExpiresAt
		existingAuthStatus = existing.AuthStatus
	}
	if in.APIKey != "" {
		var err error
		encKey, err = s.box.Encrypt(in.APIKey)
		if err != nil {
			return nil, err
		}
		credHint = maskSecretHint(in.APIKey)
	}
	authType := in.AuthType
	if authType == "" {
		authType = "api_key"
	}
	authStatus := in.AuthStatus
	if authStatus == "" {
		if existingAuthStatus != "" {
			authStatus = existingAuthStatus
		} else if encKey != "" {
			authStatus = "configured"
		} else {
			authStatus = "authenticated"
		}
	}
	mappings := make(map[string]string, len(in.ModelMappings))
	for k, v := range in.ModelMappings {
		mappings[k] = v
	}
	pluginID := strings.TrimSpace(in.PluginID)
	if pluginID == "" {
		pluginID = "custom-provider"
	}
	ch := &Channel{
		ID:               id,
		Name:             in.Name,
		AccountLabel:     in.AccountLabel,
		DriverID:         in.DriverID,
		Tier:             in.Tier,
		WireProtocol:     in.WireProtocol,
		BaseURL:          strings.TrimRight(in.BaseURL, "/"),
		ProxyURL:         strings.TrimSpace(in.ProxyURL),
		EncryptedAPIKey:  encKey,
		HasAPIKey:        encKey != "",
		CredentialHint:   credHint,
		PluginID:         pluginID,
		PluginPackage:    in.PluginPackage,
		ProviderName:     in.ProviderName,
		ProviderIcon:     in.ProviderIcon,
		ProviderIconSlug: in.ProviderIconSlug,
		AuthType:         authType,
		AuthStatus:       authStatus,
		AuthIdentity:     in.AuthIdentity,
		AuthRegion:       in.AuthRegion,
		TokenExpiresAt:   existingExpires,
		ExtraConfig:      in.ExtraConfig,
		ModelMappings:    mappings,
		Priority:         in.Priority,
		Weight:           in.Weight,
		MaxConcurrency:   in.MaxConcurrency,
		DailyWarmup:      in.DailyWarmup,
		QuotaWindowHours: in.QuotaWindowHours,
		QuotaUsedPct:     in.QuotaUsedPct,
		Enabled:          in.Enabled,
		CreatedAt:        time.Now().UTC(),
	}
	s.channels[id] = ch
	// Auto-ensure mounted provider record exists if plugin_id was provided.
	if pluginID != "" && pluginID != "custom-provider" {
		if _, ok := s.mounted[pluginID]; !ok {
			pName := in.ProviderName
			if pName == "" {
				pName = in.Name
			}
			models := make([]string, 0, len(mappings))
			for m := range mappings {
				models = append(models, m)
			}
			s.mounted[pluginID] = &MountedProvider{
				PluginID:       pluginID,
				Package:        in.PluginPackage,
				Name:           pName,
				Icon:           in.ProviderIcon,
				IconSlug:       in.ProviderIconSlug,
				Category:       "provider",
				AuthMode:       authType,
				PoolStrategy:   "smart",
				DailyWarmup:    in.DailyWarmup,
				AutoSyncModels: true,
				Models:         models,
				DefaultBaseURL: ch.BaseURL,
				DefaultWire:    ch.WireProtocol,
				MountedAt:      time.Now().UTC(),
			}
		}
	}
	s.persistVaultLocked()
	cp := *ch
	mc := s.magpieCore
	rawKeyForSync := in.APIKey
	if mc != nil && rawKeyForSync != "" {
		go func(c Channel, secret string) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if strings.HasPrefix(c.PluginPackage, "magpie-builtin/") {
				_ = mc.SyncPresetProviderToEmbeddedCore(ctx, c.PluginID, secret)
			} else if c.ExtraConfig != nil {
				if sp, ok := c.ExtraConfig["sub_provider"].(string); ok && sp != "" {
					_ = mc.SyncPluginAuthToEmbeddedCore(sp, secret)
				}
			}
		}(cp, rawKeyForSync)
	}
	return &cp, nil
}

func (s *Service) DeleteChannel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.channels, id)
	s.persistVaultLocked()
}

// TestChannel probes the upstream endpoint latency and reachability.
func (s *Service) TestChannel(ctx context.Context, id string) (map[string]any, error) {
	s.mu.RLock()
	ch, ok := s.channels[id]
	s.mu.RUnlock()
	if !ok {
		return nil, errors.New("channel not found")
	}
	start := time.Now()
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	probeURL := strings.TrimRight(ch.BaseURL, "/") + "/models"
	if !strings.HasSuffix(strings.TrimRight(ch.BaseURL, "/"), "/v1") && !strings.HasSuffix(strings.TrimRight(ch.BaseURL, "/"), "/v4") && !strings.HasSuffix(strings.TrimRight(ch.BaseURL, "/"), "/v3") {
		probeURL = strings.TrimRight(ch.BaseURL, "/") + "/v1/models"
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, probeURL, nil)
	if err != nil {
		return nil, err
	}
	if ch.EncryptedAPIKey != "" {
		if plain, decErr := s.box.Decrypt(ch.EncryptedAPIKey); decErr == nil && plain != "" {
			if ch.WireProtocol == seams.WireAnthropic {
				req.Header.Set("x-api-key", plain)
				req.Header.Set("anthropic-version", "2023-06-01")
			} else {
				req.Header.Set("Authorization", "Bearer "+plain)
			}
		}
	}
	resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return map[string]any{"channel_id": id, "ok": false, "latency_ms": latency, "error": err.Error()}, nil
	}
	defer resp.Body.Close()
	return map[string]any{
		"channel_id":  id,
		"ok":          resp.StatusCode < 500,
		"status_code": resp.StatusCode,
		"latency_ms":  latency,
	}, nil
}

func (s *Service) SaveRoutingGroup(g RoutingGroup) (RoutingGroup, error) {
	if strings.TrimSpace(g.Name) == "" {
		return RoutingGroup{}, errors.New("group name is required")
	}
	if g.ID == "" {
		g.ID = "grp_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if g.Tier == "" {
		g.Tier = seams.PoolOfficial
	}
	if g.Strategy == "" {
		g.Strategy = seams.StrategySticky
	}
	if g.ChannelIDs == nil {
		g.ChannelIDs = []string{}
	}
	g.UpdatedAt = time.Now().UTC()
	s.mu.Lock()
	cp := g
	s.groups[g.ID] = &cp
	s.persistVaultLocked()
	s.mu.Unlock()
	return g, nil
}

func (s *Service) DeleteRoutingGroup(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.groups, id)
	s.persistVaultLocked()
}

func (s *Service) ListRoutingGroups() []RoutingGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]RoutingGroup, 0, len(s.groups))
	for _, g := range s.groups {
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b RoutingGroup) int {
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (s *Service) ListChannels() []*Channel {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Channel, 0, len(s.channels))
	for _, ch := range s.channels {
		cp := *ch
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *Channel) int {
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// SavePricingRule enforces Margin Guard before persisting any pricing rule.
func (s *Service) SavePricingRule(rule seams.PricingRule, maxDiscount, maxDealerRebate float64) error {
	if rule.ModelID == "" {
		return errors.New("model_id required")
	}
	if rule.Tier == "" {
		rule.Tier = seams.PoolOfficial
	}
	if s.pricing != nil {
		if err := s.pricing.ValidateMargin(rule, maxDiscount, maxDealerRebate); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules[ruleKey(rule.ModelID, rule.Tier)] = rule
	// Live-sync catalog display markup & primary tier preview when Official pricing is updated.
	if m, ok := s.models[rule.ModelID]; ok && rule.Tier == seams.PoolOfficial {
		if rule.UpstreamCostInputMicro > 0 && rule.InputMicroPerM > 0 {
			m.MarkupRatio = float64(int((float64(rule.InputMicroPerM)/float64(rule.UpstreamCostInputMicro))*100+0.5)) / 100.0
		}
		m.AuditStatus = "consistent"
		if len(m.BillingTiers) > 0 && m.Category == "text" {
			inCost := float64(rule.UpstreamCostInputMicro) / 1_000_000.0
			outCost := float64(rule.UpstreamCostOutMicro) / 1_000_000.0
			inSell := float64(rule.InputMicroPerM) / 1_000_000.0
			outSell := float64(rule.OutputMicroPerM) / 1_000_000.0
			if inCost > 0 || outCost > 0 {
				costStr := "¥" + strconvFormatPrice(inCost) + " / ¥" + strconvFormatPrice(outCost)
				m.BillingTiers[0].CurrentPrice = costStr
				m.BillingTiers[0].SupplierPrice = costStr
			}
			if inSell > 0 || outSell > 0 {
				m.BillingTiers[0].RetailPrice = "¥" + strconvFormatPrice(inSell) + " / ¥" + strconvFormatPrice(outSell) + " /M"
			}
			m.BillingTiers[0].DiffLabel = "已核价锁定"
			m.BillingTiers[0].DiffTone = "emerald"
		}
	}
	s.persistVaultLocked()
	return nil
}

func strconvFormatPrice(v float64) string {
	return fmtSprintfPrice(v)
}

func (s *Service) ListPricingRules() []seams.PricingRule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]seams.PricingRule, 0, len(s.rules))
	for _, r := range s.rules {
		out = append(out, r)
	}
	return out
}

func (s *Service) ListPublicModels() []ModelCatalogItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ModelCatalogItem, 0, len(s.models))
	for _, m := range s.models {
		cp := *m
		if r, ok := s.rules[ruleKey(m.ID, seams.PoolOfficial)]; ok {
			rc := r
			cp.PricingOfficial = &rc
		}
		if r, ok := s.rules[ruleKey(m.ID, seams.PoolCommunity)]; ok {
			rc := r
			cp.PricingCommunity = &rc
		}
		out = append(out, cp)
	}
	// Also merge any dynamic models exposed by enabled Magpie plugin channels so /v1/models & Portal stay in sync.
	seen := make(map[string]bool, len(out))
	for _, m := range out {
		seen[m.ID] = true
	}
	for _, ch := range s.channels {
		if !ch.Enabled {
			continue
		}
		for logicalModel := range ch.ModelMappings {
			if logicalModel == "" || logicalModel == "*" || seen[logicalModel] {
				continue
			}
			seen[logicalModel] = true
			owner := ch.ProviderName
			if owner == "" {
				owner = ch.PluginID
			}
			out = append(out, ModelCatalogItem{
				ID:             logicalModel,
				DisplayName:    logicalModel,
				OwnedBy:        owner,
				Category:       "text",
				MarkupRatio:    1.25,
				AuditStatus:    "consistent",
				Protocols:      []seams.WireProtocol{ch.WireProtocol, seams.WireOpenAIChat},
				ContextWindow:  200000,
				SupportsTools:  true,
				AvailableTiers: []seams.PoolTier{ch.Tier},
				Healthy:        true,
				AvgTTFTMs:      350,
				BillingTiers: []ModelBillingTier{
					{Unit: "按Token", UnitEN: "Token", Spec: "Magpie 插件动态供给", CurrentPrice: "¥0.00 /M", SupplierPrice: "插件实时供给", RetailPrice: "按分组折率", DiffLabel: "插件同步", DiffTone: "emerald"},
				},
			})
		}
	}
	slices.SortFunc(out, func(a, b ModelCatalogItem) int {
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// ResolveTargets implements pipeline.TargetResolver, supporting both logical model names and Magpie-style
// "provider/model" routing across Official, Economy, Magpie Plugin, Official Magpie Core, and P2P Community pools.
func (s *Service) ResolveTargets(_ context.Context, principal seams.Principal, model string, tier seams.PoolTier) ([]seams.UpstreamTarget, seams.RoutingStrategy, seams.PricingRule, error) {
	// Support Magpie-style "provider/model" explicit selector (e.g. "opencode-zen-free/deepseek-v4.1-flash-free")
	wantProvider := ""
	cleanModel := strings.TrimSpace(model)
	if slash := strings.Index(cleanModel, "/"); slash > 0 {
		prefix := strings.ToLower(cleanModel[:slash])
		// Keep OpenRouter-style vendor/model intact only if no mounted provider matches prefix
		wantProvider = prefix
	}

	s.mu.RLock()
	rule, hasRule := s.rules[ruleKey(cleanModel, tier)]
	if !hasRule {
		rule = s.rules[ruleKey(cleanModel, seams.PoolOfficial)]
	}
	if rule.ModelID == "" {
		defaultBPS := s.extras.sharerSplit.DefaultSharerBPS
		if ov, ok := s.extras.sharerSplit.ModelSplitOverrides[cleanModel]; ok {
			defaultBPS = ov
		}
		rule = seams.PricingRule{
			ModelID:               cleanModel,
			Tier:                  tier,
			InputMicroPerM:        15_000_000,
			CacheReadMicroPerM:    1_500_000,
			OutputMicroPerM:       60_000_000,
			PeakMultiplier:        1.0,
			ValleyMultiplier:      0.8,
			SharerCommissionBPS:   int64(defaultBPS),
			LongContextThreshold:  200_000,
			LongContextMultiplier: 2.0,
		}
	}

	if tier == seams.PoolCommunity {
		s.mu.RUnlock()
		if s.edgeHub == nil {
			return nil, seams.StrategySmart, rule, errors.New("edge shared node hub not mounted")
		}
		nodes := s.edgeHub.CandidatesForModel(cleanModel, principal.AccountID)
		if len(nodes) == 0 {
			return nil, seams.StrategySmart, rule, errors.New("no online shared edge nodes currently serve " + cleanModel)
		}
		return nodes, seams.StrategySmart, rule, nil
	}

	collectForTier := func(matchTier seams.PoolTier, allowAnyNonCommunity bool) []seams.UpstreamTarget {
		var list []seams.UpstreamTarget
		for _, ch := range s.channels {
			if !ch.Enabled {
				continue
			}
			if ch.Tier == seams.PoolCommunity {
				continue
			}
			if !allowAnyNonCommunity && ch.Tier != matchTier && !(matchTier == seams.PoolEnterprise && ch.Tier == seams.PoolOfficial) {
				continue
			}
			// Check provider/model prefix match first
			subProv := ""
			if ch.ExtraConfig != nil {
				if v, ok := ch.ExtraConfig["sub_provider"].(string); ok {
					subProv = v
				}
			}
			lookupModel := cleanModel
			if wantProvider != "" {
				if strings.EqualFold(subProv, wantProvider) || strings.Contains(strings.ToLower(ch.PluginID), wantProvider) {
					lookupModel = cleanModel[strings.Index(cleanModel, "/")+1:]
				}
			}
			mapped, ok := ch.ModelMappings[lookupModel]
			if !ok {
				if m2, ok2 := ch.ModelMappings[cleanModel]; ok2 {
					mapped, ok = m2, true
				} else if wildcard, wOk := ch.ModelMappings["*"]; wOk {
					mapped = lookupModel
					if wildcard != "" && wildcard != "*" {
						mapped = wildcard
					}
					ok = true
				}
			}
			if !ok {
				continue
			}
			plainKey := ""
			if ch.EncryptedAPIKey != "" {
				plainKey, _ = s.box.Decrypt(ch.EncryptedAPIKey)
			}
			meta := map[string]string{
				"channel_id":     ch.ID,
				"plugin_package": ch.PluginPackage,
				"sub_provider":   subProv,
				"proxy_url":      ch.ProxyURL,
				"auth_type":      ch.AuthType,
			}
			if mp, ok := s.mounted[ch.PluginID]; ok && len(mp.PluginOptions) > 0 {
				if rawOpts, err := json.Marshal(mp.PluginOptions); err == nil {
					meta["plugin_options"] = string(rawOpts)
				}
			}
			driverID := ch.DriverID
			baseURL := ch.BaseURL
			upstreamModel := mapped
			// Route natively through OwlayAI's Embedded Official Magpie Core whenever it serves this model!
			if s.magpieCore != nil && s.magpieCore.IsHealthy() && subProv != "" {
				embeddedID := subProv + "/" + mapped
				if s.magpieCore.HasModel(embeddedID) {
					driverID = "magpie_core"
					baseURL = s.magpieCore.Endpoint()
					upstreamModel = embeddedID
					meta["routed_via"] = "embedded_magpie_core"
				}
			}
			list = append(list, seams.UpstreamTarget{
				ID:              ch.ID,
				Name:            ch.Name,
				DriverID:        driverID,
				Tier:            ch.Tier,
				WireProtocol:    ch.WireProtocol,
				BaseURL:         baseURL,
				APIKey:          plainKey,
				UpstreamModel:   upstreamModel,
				Priority:        ch.Priority,
				Weight:          ch.Weight,
				MaxConcurrency:  ch.MaxConcurrency,
				PluginID:        ch.PluginID,
				PluginTrust:     seams.TrustCloudSigned,
				CostInputMicro:  rule.UpstreamCostInputMicro,
				CostOutputMicro: rule.UpstreamCostOutMicro,
				Metadata:        meta,
			})
		}
		return list
	}

	targets := collectForTier(tier, false)
	if len(targets) == 0 && tier != seams.PoolEnterprise {
		// Graceful cross-pool resolution across platform pools (official <-> economy) for Magpie plugin models
		targets = collectForTier(tier, true)
	}
	s.mu.RUnlock()
	return targets, seams.StrategySticky, rule, nil
}

func ruleKey(model string, tier seams.PoolTier) string {
	return model + "|" + string(tier)
}

func (s *Service) seedDefaults() {
	models := []*ModelCatalogItem{
		{
			ID: "claude-sonnet-4-6", DisplayName: "Claude Sonnet 4.6", OwnedBy: "anthropic",
			Category: "text", MarkupRatio: 1.35, AuditStatus: "consistent",
			Protocols: []seams.WireProtocol{seams.WireAnthropic, seams.WireOpenAIChat},
			ContextWindow: 200000, SupportsThinking: true, SupportsCache: true, SupportsVision: true, SupportsTools: true,
			AvailableTiers: []seams.PoolTier{seams.PoolOfficial, seams.PoolEnterprise, seams.PoolCommunity},
			Healthy: true, AvgTTFTMs: 420,
			BillingTiers: []ModelBillingTier{
				{Unit: "按Token", UnitEN: "Token", Spec: "≤200K 标准 · 输入 / 输出", CurrentPrice: "¥15.00 / ¥75.00", SupplierPrice: "¥15.00 / ¥75.00", RetailPrice: "¥24.00 / ¥120.00 /M", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按Token", UnitEN: "Token", Spec: "Prompt 缓存 · 5m写 / 1h写 / 读", CurrentPrice: "¥18.75 / ¥30 / ¥1.5", SupplierPrice: "¥18.75 / ¥30 / ¥1.5", RetailPrice: "¥30 / ¥48 / ¥2.4 /M", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按Token", UnitEN: "Token", Spec: ">200K 长上下文阶梯倍率", CurrentPrice: "2.0×", SupplierPrice: "2.0×", RetailPrice: "2.0× 自动阶梯", DiffLabel: "防倒挂已锁", DiffTone: "emerald"},
				{Unit: "共享池", UnitEN: "Shared", Spec: "社区边缘节点（双向脱敏）", CurrentPrice: "¥9.60 / ¥48.00", SupplierPrice: "¥9.60 / ¥48.00", RetailPrice: "¥12.00 / ¥60.00 /M", DiffLabel: "立省 50%", DiffTone: "violet"},
			},
		},
		{
			ID: "gpt-5.4", DisplayName: "GPT-5.4 Coding", OwnedBy: "openai",
			Category: "text", MarkupRatio: 1.4, AuditStatus: "consistent",
			Protocols: []seams.WireProtocol{seams.WireOpenAIResponses, seams.WireOpenAIChat},
			ContextWindow: 256000, SupportsThinking: true, SupportsCache: true, SupportsVision: true, SupportsTools: true,
			AvailableTiers: []seams.PoolTier{seams.PoolOfficial, seams.PoolEnterprise, seams.PoolCommunity},
			Healthy: true, AvgTTFTMs: 380,
			BillingTiers: []ModelBillingTier{
				{Unit: "按Token", UnitEN: "Token", Spec: "Responses 原生 · 输入 / 输出", CurrentPrice: "¥12.00 / ¥50.00", SupplierPrice: "¥12.00 / ¥50.00", RetailPrice: "¥20.00 / ¥80.00 /M", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按Token", UnitEN: "Token", Spec: "缓存命中输入 (Cached)", CurrentPrice: "¥1.20/M", SupplierPrice: "¥1.20/M", RetailPrice: "¥2.00/M", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "共享池", UnitEN: "Shared", Spec: "社区共享线路（Codex 专优）", CurrentPrice: "¥8.00 / ¥32.00", SupplierPrice: "¥8.00 / ¥32.00", RetailPrice: "¥10.00 / ¥40.00 /M", DiffLabel: "立省 50%", DiffTone: "violet"},
			},
		},
		{
			ID: "deepseek-v4", DisplayName: "DeepSeek V4", OwnedBy: "deepseek",
			Category: "text", MarkupRatio: 1.5, AuditStatus: "changed",
			Protocols: []seams.WireProtocol{seams.WireOpenAIChat, seams.WireAnthropic},
			ContextWindow: 128000, SupportsThinking: true, SupportsCache: true, SupportsTools: true,
			AvailableTiers: []seams.PoolTier{seams.PoolOfficial, seams.PoolEconomy, seams.PoolCommunity},
			Healthy: true, AvgTTFTMs: 310,
			BillingTiers: []ModelBillingTier{
				{Unit: "按Token", UnitEN: "Token", Spec: "常规峰值 · 输入 / 输出", CurrentPrice: "¥2.00 / ¥6.00", SupplierPrice: "¥2.00 / ¥6.00", RetailPrice: "¥4.00 / ¥12.00 /M", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按Token", UnitEN: "Token", Spec: "夜间低谷 0.65× · 输入 / 输出", CurrentPrice: "¥1.30 / ¥3.90", SupplierPrice: "¥1.30 / ¥3.90", RetailPrice: "¥2.60 / ¥7.80 /M", DiffLabel: "低谷特惠", DiffTone: "emerald"},
				{Unit: "共享池", UnitEN: "Shared", Spec: "社区共享经济池", CurrentPrice: "¥1.92 / ¥5.76", SupplierPrice: "¥1.92 / ¥5.76", RetailPrice: "¥2.40 / ¥7.20 /M", DiffLabel: "立省 40%", DiffTone: "violet"},
			},
		},
		{
			ID: "happywan-nv", DisplayName: "HappyWan 视频生成", OwnedBy: "wan",
			Category: "video", MarkupRatio: 1.5, AuditStatus: "changed",
			Protocols: []seams.WireProtocol{seams.WireMediaVideo},
			ContextWindow: 0, SupportsVision: true,
			AvailableTiers: []seams.PoolTier{seams.PoolOfficial},
			Healthy: true, AvgTTFTMs: 1850,
			BillingTiers: []ModelBillingTier{
				{Unit: "按秒", UnitEN: "Per Sec", Spec: "480p", CurrentPrice: "¥0.09/秒", SupplierPrice: "¥0.09/秒", RetailPrice: "¥0.14/秒", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按秒", UnitEN: "Per Sec", Spec: "720p", CurrentPrice: "¥0.19/秒", SupplierPrice: "¥0.19/秒", RetailPrice: "¥0.29/秒", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按秒", UnitEN: "Per Sec", Spec: "1080p", CurrentPrice: "¥0.35/秒", SupplierPrice: "¥0.35/秒", RetailPrice: "¥0.53/秒", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按秒", UnitEN: "Per Sec", Spec: "default (异步预扣失败全退)", CurrentPrice: "无", SupplierPrice: "¥0.00/秒", RetailPrice: "按实际分辨率结算", DiffLabel: "新增档位", DiffTone: "emerald"},
			},
		},
		{
			ID: "muse-video-60s", DisplayName: "muse-video-60s 长视频", OwnedBy: "muse",
			Category: "video", MarkupRatio: 1.6, AuditStatus: "increased",
			Protocols: []seams.WireProtocol{seams.WireMediaVideo},
			ContextWindow: 0, SupportsVision: true,
			AvailableTiers: []seams.PoolTier{seams.PoolOfficial},
			Healthy: true, AvgTTFTMs: 2400,
			BillingTiers: []ModelBillingTier{
				{Unit: "按次", UnitEN: "Per Run", Spec: "720-10 · 720p · 1–10s", CurrentPrice: "¥0.30/条", SupplierPrice: "¥0.50/条", RetailPrice: "¥0.80/条", DiffLabel: "+¥0.200 (+66.7%)", DiffTone: "rose"},
				{Unit: "按次", UnitEN: "Per Run", Spec: "720-20 · 720p · 11–20s", CurrentPrice: "¥0.60/条", SupplierPrice: "¥1.10/条", RetailPrice: "¥1.76/条", DiffLabel: "+¥0.500 (+83.3%)", DiffTone: "rose"},
				{Unit: "按次", UnitEN: "Per Run", Spec: "720-30 · 720p · 21–30s", CurrentPrice: "¥0.90/条", SupplierPrice: "¥1.50/条", RetailPrice: "¥2.40/条", DiffLabel: "+¥0.600 (+66.7%)", DiffTone: "rose"},
				{Unit: "按次", UnitEN: "Per Run", Spec: "720-60 · 720p · 51–60s", CurrentPrice: "¥1.80/条", SupplierPrice: "¥2.80/条", RetailPrice: "¥4.48/条", DiffLabel: "+¥1.000 (+55.6%)", DiffTone: "rose"},
			},
		},
		{
			ID: "gpt-image-1", DisplayName: "GPT Image 1 图像生成", OwnedBy: "openai",
			Category: "image", MarkupRatio: 1.4, AuditStatus: "consistent",
			Protocols: []seams.WireProtocol{seams.WireMediaImage},
			ContextWindow: 0, SupportsVision: true,
			AvailableTiers: []seams.PoolTier{seams.PoolOfficial},
			Healthy: true, AvgTTFTMs: 2100,
			BillingTiers: []ModelBillingTier{
				{Unit: "按张", UnitEN: "Per Img", Spec: "1024×1024 标准画质 (Standard)", CurrentPrice: "¥0.28/张", SupplierPrice: "¥0.28/张", RetailPrice: "¥0.40/张", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按张", UnitEN: "Per Img", Spec: "1024×1536 高清画质 (HD)", CurrentPrice: "¥0.56/张", SupplierPrice: "¥0.56/张", RetailPrice: "¥0.78/张", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按张", UnitEN: "Per Img", Spec: "图像编辑 / 局部重绘 (Edits)", CurrentPrice: "¥0.36/张", SupplierPrice: "¥0.36/张", RetailPrice: "¥0.50/张", DiffLabel: "一致", DiffTone: "neutral"},
			},
		},
		{
			ID: "whisper-realtime-v3", DisplayName: "Whisper V3 & 实时语音", OwnedBy: "openai",
			Category: "audio", MarkupRatio: 1.35, AuditStatus: "consistent",
			Protocols: []seams.WireProtocol{seams.WireOpenAIChat},
			ContextWindow: 0, SupportsTools: true,
			AvailableTiers: []seams.PoolTier{seams.PoolOfficial, seams.PoolEnterprise},
			Healthy: true, AvgTTFTMs: 260,
			BillingTiers: []ModelBillingTier{
				{Unit: "按分钟", UnitEN: "Per Min", Spec: "STT 语音转写 (Whisper V3)", CurrentPrice: "¥0.04/分钟", SupplierPrice: "¥0.04/分钟", RetailPrice: "¥0.06/分钟", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按字符", UnitEN: "Per 1M Chars", Spec: "TTS 高清拟人语音合成", CurrentPrice: "¥10.00/M字", SupplierPrice: "¥10.00/M字", RetailPrice: "¥13.50/M字", DiffLabel: "一致", DiffTone: "neutral"},
				{Unit: "按秒", UnitEN: "Per Sec", Spec: "Realtime 全双工实时语音对话", CurrentPrice: "¥0.12/秒", SupplierPrice: "¥0.12/秒", RetailPrice: "¥0.16/秒", DiffLabel: "低延迟", DiffTone: "emerald"},
			},
		},
	}
	for _, m := range models {
		s.models[m.ID] = m
	}

	rules := []seams.PricingRule{
		{
			ModelID: "claude-sonnet-4-6", Tier: seams.PoolOfficial,
			InputMicroPerM: 24_000_000, CacheWrite5mMicroPerM: 30_000_000, CacheWrite1hMicroPerM: 48_000_000,
			CacheReadMicroPerM: 2_400_000, OutputMicroPerM: 120_000_000, ToolCallMicro: 0,
			LongContextThreshold: 200_000, LongContextMultiplier: 2.0,
			PeakMultiplier: 1.0, ValleyMultiplier: 0.85,
			UpstreamCostInputMicro: 15_000_000, UpstreamCostOutMicro: 75_000_000,
		},
		{
			ModelID: "claude-sonnet-4-6", Tier: seams.PoolCommunity,
			InputMicroPerM: 12_000_000, CacheReadMicroPerM: 1_200_000, OutputMicroPerM: 60_000_000,
			PeakMultiplier: 1.0, ValleyMultiplier: 0.8, SharerCommissionBPS: 8000,
		},
		{
			ModelID: "gpt-5.4", Tier: seams.PoolOfficial,
			InputMicroPerM: 20_000_000, CacheReadMicroPerM: 2_000_000, OutputMicroPerM: 80_000_000,
			LongContextThreshold: 200_000, LongContextMultiplier: 2.0,
			PeakMultiplier: 1.0, ValleyMultiplier: 0.85,
			UpstreamCostInputMicro: 12_000_000, UpstreamCostOutMicro: 50_000_000,
		},
		{
			ModelID: "gpt-5.4", Tier: seams.PoolCommunity,
			InputMicroPerM: 10_000_000, CacheReadMicroPerM: 1_000_000, OutputMicroPerM: 40_000_000,
			PeakMultiplier: 1.0, ValleyMultiplier: 0.8, SharerCommissionBPS: 8000,
		},
		{
			ModelID: "deepseek-v4", Tier: seams.PoolOfficial,
			InputMicroPerM: 4_000_000, CacheReadMicroPerM: 400_000, OutputMicroPerM: 12_000_000,
			PeakMultiplier: 1.0, ValleyMultiplier: 0.65,
			UpstreamCostInputMicro: 2_000_000, UpstreamCostOutMicro: 6_000_000,
		},
		{
			ModelID: "deepseek-v4", Tier: seams.PoolCommunity,
			InputMicroPerM: 2_400_000, CacheReadMicroPerM: 240_000, OutputMicroPerM: 7_200_000,
			PeakMultiplier: 1.0, ValleyMultiplier: 0.7, SharerCommissionBPS: 8000,
		},
		{
			ModelID: "gpt-image-1", Tier: seams.PoolOfficial,
			ImageMicroEach: 400_000, PeakMultiplier: 1.0, ValleyMultiplier: 0.9,
		},
	}
	for _, r := range rules {
		s.rules[ruleKey(r.ModelID, r.Tier)] = r
	}

	defaultGroups := []RoutingGroup{
		{ID: "grp_official", Name: "官稳高可用主力组", Tier: seams.PoolOfficial, Strategy: seams.StrategySticky, ChannelIDs: []string{}, Description: "Prompt Cache 粘性路由 + 首字节前 429 瞬切，专供 Claude Code / Codex 生产编码", Enabled: true, UpdatedAt: time.Now().UTC()},
		{ID: "grp_economy", Name: "峰谷性价比经济组", Tier: seams.PoolEconomy, Strategy: seams.StrategySmart, ChannelIDs: []string{}, Description: "优先调度重置周期临近与谷时优惠上游，大幅降低日常调用成本", Enabled: true, UpdatedAt: time.Now().UTC()},
		{ID: "grp_community", Name: "社区共享节点池", Tier: seams.PoolCommunity, Strategy: seams.StrategyPace, ChannelIDs: []string{}, Description: "由客户端 Link 加密反向隧道实时供给，自动强制双向隐私脱敏与三方 80/20 分账", Enabled: true, UpdatedAt: time.Now().UTC()},
	}
	for _, g := range defaultGroups {
		cp := g
		s.groups[g.ID] = &cp
	}
}
