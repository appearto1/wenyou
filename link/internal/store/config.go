package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mtsec/kernel/seams"
)

type LinkMode string

const (
	ModeLocal  LinkMode = "local"  // Mode 1: Zero-Account pure local plugins
	ModeCloud  LinkMode = "cloud"  // Mode 2: Cloud account direct connect
	ModeHybrid LinkMode = "hybrid" // Mode 3: Local plugins + Cloud fallback routing
)

type AccountKind string

const (
	AccountOwlayCloud   AccountKind = "owlay_cloud"   // Logged-in OwlayAI Cloud Relay account (live wallet/tier sync)
	AccountMagpiePlugin AccountKind = "magpie_plugin" // Subscription/OAuth/API account logged in via an installed Magpie plugin!
	AccountAPIProvider  AccountKind = "api_provider"  // Direct upstream subscription / API key account (Codex/Claude/Gemini/DeepSeek)
)

// QuotaWindow describes one live quota / credit meter returned by a Magpie plugin (e.g. 积分 / 额外积分 / 5h窗口).
type QuotaWindow struct {
	Label     string    `json:"label"`
	Used      float64   `json:"used"`
	Total     float64   `json:"total"`
	Unit      string    `json:"unit,omitempty"`
	UsedPct   float64   `json:"used_pct"`
	ResetText string    `json:"reset_text,omitempty"`
	ResetAt   time.Time `json:"reset_at,omitempty"`
}

// PluginConfig persists Magpie-style per-plugin governance: enable switch, curated model checklist,
// custom model IDs, routing-only flag, and native plugin options (e.g. free_only / hide_dsh).
type PluginConfig struct {
	Enabled         bool           `json:"enabled"`
	SelectedModels  []string       `json:"selected_models,omitempty"`
	SelectionSaved  bool           `json:"selection_saved,omitempty"`
	CustomModels    []string       `json:"custom_models,omitempty"`
	RoutingOnly     bool           `json:"routing_only,omitempty"`
	ModelFilterMode string         `json:"model_filter_mode,omitempty"` // "all" | "selected" | "latest" | "free"
	Options         map[string]any `json:"options,omitempty"`
	LastModelsAt    time.Time      `json:"last_models_at,omitempty"`
}

// ClientProfile stores one official isolated profile directory (CODEX_HOME or Electron --user-data-dir)
// so users can keep separate work/personal official client sessions without touching private credentials.
type ClientProfile struct {
	ID         string    `json:"id"`
	ClientType string    `json:"client_type"` // "codex" | "antigravity" | "cursor"
	Name       string    `json:"name"`
	Note       string    `json:"note,omitempty"`
	DirPath    string    `json:"dir_path"`
	LastUsedAt time.Time `json:"last_used_at,omitempty"`
}

// AccountSlot represents one logged-in account inside the T3-style unified multi-account quota pool.
type AccountSlot struct {
	ID                   string             `json:"id"`
	Kind                 AccountKind        `json:"kind"`
	Label                string             `json:"label"`
	Email                string             `json:"email,omitempty"`
	Identity             string             `json:"identity,omitempty"`
	Tier                 string             `json:"tier,omitempty"`       // "normal" | "vip" | "svip" | "Plus" | "Pro" | "Max" | "OAuth"
	PlanLabel            string             `json:"plan_label,omitempty"` // e.g. "Free plan", "CodeBuddy Pro"
	ProviderName         string             `json:"provider_name"`
	DriverID             string             `json:"driver_id,omitempty"`      // "native_http" | "magpie_bridge"
	PluginID             string             `json:"plugin_id,omitempty"`      // installed Magpie plugin ID
	PluginPackage        string             `json:"plugin_package,omitempty"` // real npm package name executed by plugin-host
	SubProvider          string             `json:"sub_provider,omitempty"`   // plugin sub-provider (e.g. "workbuddy", "zcode", "qoder")
	PluginOptions        map[string]any     `json:"plugin_options,omitempty"` // native Magpie plugin options
	AuthType             string             `json:"auth_type,omitempty"`      // "oauth" | "api_key"
	BaseURL              string             `json:"base_url"`
	Token                string             `json:"token"`
	WireProtocol         seams.WireProtocol `json:"wire_protocol"`
	Models               []string           `json:"models,omitempty"`
	DeviceID             string             `json:"device_id,omitempty"`
	WorkspaceID          string             `json:"workspace_id,omitempty"`
	BalanceMicro         int64              `json:"balance_micro"`          // 1,000,000 micro = $1.00
	EarningsMicro        int64              `json:"earnings_micro"`         // P2P sharer earnings in micro
	QuotaTotalTokens     int64              `json:"quota_total_tokens"`     // total token budget for this window/account
	QuotaUsedTokens      int64              `json:"quota_used_tokens"`      // tokens consumed
	QuotaRemainingTokens int64              `json:"quota_remaining_tokens"` // remaining tokens
	QuotaRatio           float64            `json:"quota_ratio"`            // 0..1
	QuotaDetail          string             `json:"quota_detail,omitempty"` // human-readable summary from /magpie/usage
	QuotaWindows         []QuotaWindow      `json:"quota_windows,omitempty"`
	ResetAt              time.Time          `json:"reset_at,omitempty"`
	Status               string             `json:"status"` // "active" | "low_quota" | "exhausted" | "cooldown" | "disabled"
	CooldownUntil        time.Time          `json:"cooldown_until,omitempty"`
	Priority             int                `json:"priority"`
	Enabled              bool               `json:"enabled"`
	RequestsServed       int64              `json:"requests_served"`
	ErrorCount           int64              `json:"error_count"`
	LastUsedAt           time.Time          `json:"last_used_at,omitempty"`
	LastSyncedAt         time.Time          `json:"last_synced_at,omitempty"`
	LastError            string             `json:"last_error,omitempty"`
}

// AutoSwitchConfig controls automatic account rotation when remaining tokens fall below threshold or upstream rate-limits.
type AutoSwitchConfig struct {
	Enabled            bool    `json:"enabled"`
	MinRemainingRatio  float64 `json:"min_remaining_ratio"`  // e.g. 0.10 = switch below 10%
	MinRemainingTokens int64   `json:"min_remaining_tokens"` // e.g. 50000 tokens
	Strategy           string  `json:"strategy"`             // "highest_quota" | "priority_drain" | "round_robin"
	SwitchOnError      bool    `json:"switch_on_error"`
	CooldownSeconds    int     `json:"cooldown_seconds"`
	ActiveAccountID    string  `json:"active_account_id,omitempty"`
}

// AccountSwitchEvent records an automatic or manual account rotation for full transparency.
type AccountSwitchEvent struct {
	Timestamp time.Time `json:"timestamp"`
	FromID    string    `json:"from_id,omitempty"`
	FromLabel string    `json:"from_label,omitempty"`
	ToID      string    `json:"to_id"`
	ToLabel   string    `json:"to_label"`
	Reason    string    `json:"reason"`
}

type LocalProvider struct {
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	PluginID       string             `json:"plugin_id,omitempty"`
	PluginTrust    seams.TrustLevel   `json:"plugin_trust"`
	DriverID       string             `json:"driver_id"` // "native_http" | "magpie_bridge"
	WireProtocol   seams.WireProtocol `json:"wire_protocol"`
	BaseURL        string             `json:"base_url"`
	APIKey         string             `json:"api_key"`
	Models         []string           `json:"models"`
	Priority       int                `json:"priority"`
	QuotaRemaining float64            `json:"quota_remaining"` // 0..1
	QuotaResetAt   time.Time          `json:"quota_reset_at"`
	PaceMillis     int64              `json:"pace_millis"`
	Enabled        bool               `json:"enabled"`
}

type RoutingGroup struct {
	Name        string                `json:"name"`
	Strategy    seams.RoutingStrategy `json:"strategy"` // smart | order | pace | rotate | usage | sticky
	ProviderIDs []string              `json:"provider_ids"`
}

type Profile struct {
	Name          string            `json:"name"`
	Mode          LinkMode          `json:"mode"`
	DefaultGroup  string            `json:"default_group"`
	AgentModels   map[string]string `json:"agent_models"`
	MaskingEnable bool              `json:"masking_enabled"`
}

type ShareSettings struct {
	Enabled           bool     `json:"enabled"`
	NodeID            string   `json:"node_id"`
	MaxConcurrency    int      `json:"max_concurrency"`
	HourlyTokenCap    int64    `json:"hourly_token_cap"`
	PaceMillis        int64    `json:"pace_millis"`
	SharedProviderIDs []string `json:"shared_provider_ids"`
}

type State struct {
	ListenAddr        string                 `json:"listen_addr"`
	Mode              LinkMode               `json:"mode"`
	CloudURL          string                 `json:"cloud_url"`
	PluginHostURL     string                 `json:"plugin_host_url,omitempty"`
	LinkToken         string                 `json:"link_token,omitempty"`
	DeviceID          string                 `json:"device_id,omitempty"`
	AccountEmail      string                 `json:"account_email,omitempty"`
	ActiveWorkspaceID string                 `json:"active_workspace_id,omitempty"`
	EnterpriseLock    bool                   `json:"enterprise_lock"`
	CloudPublicKey    string                 `json:"cloud_public_key,omitempty"`
	CloudKillList     []string               `json:"cloud_kill_list,omitempty"`
	DevDebugMode      bool                   `json:"dev_debug_mode"`
	MaskingEnabled    bool                   `json:"masking_enabled"`
	MaskingWords      []string               `json:"masking_words,omitempty"`
	DefaultGroup        string                  `json:"default_group"`
	AgentExportGrouping string                  `json:"agent_export_grouping,omitempty"` // "provider" (default) | "family"
	LaunchWorkDir       string                  `json:"launch_work_dir,omitempty"`
	AgentCustomPaths    map[string]string       `json:"agent_custom_paths,omitempty"`
	PluginConfigs       map[string]PluginConfig `json:"plugin_configs,omitempty"`
	ClientProfiles      []ClientProfile         `json:"client_profiles,omitempty"`
	Accounts            []AccountSlot           `json:"accounts,omitempty"`
	AutoSwitch        AutoSwitchConfig       `json:"auto_switch"`
	SwitchHistory     []AccountSwitchEvent   `json:"switch_history,omitempty"`
	LocalProviders    []LocalProvider        `json:"local_providers"`
	RoutingGroups     []RoutingGroup         `json:"routing_groups"`
	Profiles          map[string]Profile     `json:"profiles"`
	InstalledPlugins  []seams.PluginManifest `json:"installed_plugins"`
	Share             ShareSettings          `json:"share"`
}

// Store manages persisted Link configuration atomically under ~/.mtsec-link/state.json.
type Store struct {
	path string
	mu   sync.RWMutex
	cur  State
}

func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".mtsec-link"
	}
	return filepath.Join(home, ".mtsec-link")
}

func defaultAutoSwitch() AutoSwitchConfig {
	return AutoSwitchConfig{
		Enabled:            true,
		MinRemainingRatio:  0.10,
		MinRemainingTokens: 50_000,
		Strategy:           "highest_quota",
		SwitchOnError:      true,
		CooldownSeconds:    60,
	}
}

func Open(dir string) (*Store, error) {
	if dir == "" {
		dir = DefaultDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	p := filepath.Join(dir, "state.json")
	st := &Store{
		path: p,
		cur: State{
			ListenAddr:    "127.0.0.1:3425",
			Mode:          ModeHybrid,
			CloudURL:      "http://127.0.0.1:8080",
			PluginHostURL: "http://127.0.0.1:9090",
			DefaultGroup:  "default",
			AutoSwitch:   defaultAutoSwitch(),
			RoutingGroups: []RoutingGroup{{
				Name:        "default",
				Strategy:    seams.StrategyOrder,
				ProviderIDs: []string{"cloud"},
			}},
			Profiles: map[string]Profile{
				"coding": {
					Name:          "coding",
					Mode:          ModeHybrid,
					DefaultGroup:  "default",
					AgentModels:   map[string]string{"claude-code": "claude-sonnet-4-6", "codex": "gpt-5.4", "dsh": "deepseek-v4"},
					MaskingEnable: false,
				},
				"enterprise": {
					Name:          "enterprise",
					Mode:          ModeCloud,
					DefaultGroup:  "default",
					AgentModels:   map[string]string{"claude-code": "claude-sonnet-4-6", "codex": "gpt-5.4"},
					MaskingEnable: true,
				},
			},
			Share: ShareSettings{
				MaxConcurrency: 2,
				HourlyTokenCap: 500_000,
				PaceMillis:     500,
			},
		},
	}
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &st.cur)
	}
	// Backfill safe AutoSwitch defaults for existing state.json files.
	if st.cur.AutoSwitch.Strategy == "" {
		st.cur.AutoSwitch = defaultAutoSwitch()
	}
	if st.cur.AutoSwitch.CooldownSeconds <= 0 {
		st.cur.AutoSwitch.CooldownSeconds = 60
	}
	if st.cur.PluginHostURL == "" {
		st.cur.PluginHostURL = "http://127.0.0.1:9090"
	}
	// Migrate legacy single cloud account into unified Accounts slice if not present yet.
	if st.cur.LinkToken != "" && len(st.cur.Accounts) == 0 {
		st.cur.Accounts = append(st.cur.Accounts, AccountSlot{
			ID:                   "acct-cloud-primary",
			Kind:                 AccountOwlayCloud,
			Label:                st.cur.AccountEmail,
			Email:                st.cur.AccountEmail,
			Tier:                 "normal",
			ProviderName:         "OwlayAI 云端账号",
			BaseURL:              st.cur.CloudURL,
			Token:                st.cur.LinkToken,
			WireProtocol:         seams.WireOpenAIChat,
			DeviceID:             st.cur.DeviceID,
			WorkspaceID:          st.cur.ActiveWorkspaceID,
			QuotaTotalTokens:     2_000_000,
			QuotaRemainingTokens: 2_000_000,
			QuotaRatio:           1.0,
			Status:               "active",
			Priority:             1,
			Enabled:              true,
		})
		st.cur.AutoSwitch.ActiveAccountID = "acct-cloud-primary"
	}
	return st, nil
}

func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.cur
	cp.Accounts = append([]AccountSlot(nil), s.cur.Accounts...)
	cp.SwitchHistory = append([]AccountSwitchEvent(nil), s.cur.SwitchHistory...)
	cp.LocalProviders = append([]LocalProvider(nil), s.cur.LocalProviders...)
	cp.RoutingGroups = append([]RoutingGroup(nil), s.cur.RoutingGroups...)
	cp.InstalledPlugins = append([]seams.PluginManifest(nil), s.cur.InstalledPlugins...)
	cp.MaskingWords = append([]string(nil), s.cur.MaskingWords...)
	cp.ClientProfiles = append([]ClientProfile(nil), s.cur.ClientProfiles...)
	if len(s.cur.AgentCustomPaths) > 0 {
		cp.AgentCustomPaths = make(map[string]string, len(s.cur.AgentCustomPaths))
		for k, v := range s.cur.AgentCustomPaths {
			cp.AgentCustomPaths[k] = v
		}
	}
	if len(s.cur.PluginConfigs) > 0 {
		cp.PluginConfigs = make(map[string]PluginConfig, len(s.cur.PluginConfigs))
		for k, v := range s.cur.PluginConfigs {
			vCopy := v
			vCopy.SelectedModels = append([]string(nil), v.SelectedModels...)
			vCopy.CustomModels = append([]string(nil), v.CustomModels...)
			if len(v.Options) > 0 {
				vCopy.Options = make(map[string]any, len(v.Options))
				for ok, ov := range v.Options {
					vCopy.Options[ok] = ov
				}
			}
			cp.PluginConfigs[k] = vCopy
		}
	}
	return cp
}

func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.cur); err != nil {
		return err
	}
	return s.saveLocked()
}

func (s *Store) Dir() string {
	return filepath.Dir(s.path)
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.cur, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
