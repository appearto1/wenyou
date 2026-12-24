package identity

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/seams"
	"mtsec/kernel/security"
)

type Account struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`   // "user" | "admin"
	Tier         string    `json:"tier"`   // "normal" | "vip" | "svip"
	Status       string    `json:"status"` // "active" | "suspended"
	Notes        string    `json:"notes,omitempty"`
	LastLoginAt  time.Time `json:"last_login_at,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type MemberTierConfig struct {
	ID              string             `json:"id"` // "normal" | "vip" | "svip"
	Name            string             `json:"name"`
	NameEN          string             `json:"name_en"`
	BadgeColor      string             `json:"badge_color"` // "slate" | "amber" | "violet"
	MinSpendCredits int64              `json:"min_spend_credits"`
	BaseDiscount    float64            `json:"base_discount"`   // 1.00 = 原价, 0.92 = 9.2折
	GroupDiscounts  map[string]float64 `json:"group_discounts"` // pool/group key -> multiplier
	RPMLimit        int                `json:"rpm_limit"`
	MaxConcurrency  int                `json:"max_concurrency"`
	MaxAPIKeys      int                `json:"max_api_keys"`
	SwapBonusBPS    int                `json:"swap_bonus_bps"` // 500 = +5%
	Perks           []string           `json:"perks"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

type Workspace struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Kind               string    `json:"kind"` // "personal" | "enterprise"
	OwnerAccountID     string    `json:"owner_account_id"`
	EnterpriseLock     bool      `json:"enterprise_lock"`
	AllowCommunityPool bool      `json:"allow_community_pool"`
	CreatedAt          time.Time `json:"created_at"`
}

type APIKey struct {
	ID              string         `json:"id"`
	AccountID       string         `json:"account_id"`
	WorkspaceID     string         `json:"workspace_id"`
	Name            string         `json:"name"`
	KeyHash         string         `json:"-"`
	KeyPrefix       string         `json:"key_prefix"`
	Tier            seams.PoolTier `json:"tier"`
	AllowedModels   []string       `json:"allowed_models"`
	IPAllowlist     []string       `json:"ip_allowlist"`
	QuotaLimitMicro int64          `json:"quota_limit_micro"`
	QuotaUsedMicro  int64          `json:"quota_used_micro"`
	RPMLimit        int            `json:"rpm_limit"`
	TPMLimit        int            `json:"tpm_limit"`
	MaxConcurrency  int            `json:"max_concurrency"`
	Revoked         bool           `json:"revoked"`
	CreatedAt       time.Time      `json:"created_at"`
}

type LinkDevice struct {
	ID                string    `json:"id"`
	AccountID         string    `json:"account_id"`
	ActiveWorkspaceID string    `json:"active_workspace_id"`
	DeviceName        string    `json:"device_name"`
	Platform          string    `json:"platform"`
	LinkVersion       string    `json:"link_version"`
	TokenHash         string    `json:"-"`
	Revoked           bool      `json:"revoked"`
	LastSeenAt        time.Time `json:"last_seen_at"`
	CreatedAt         time.Time `json:"created_at"`
}

// Service manages accounts, personal/enterprise workspaces, API keys, and Link device sessions.
type Service struct {
	mu           sync.RWMutex
	adminToken   string
	accounts     map[string]*Account
	emailIndex   map[string]string
	workspaces   map[string]*Workspace
	memberships  map[string][]string // accountID -> workspaceIDs
	apiKeys      map[string]*APIKey  // id -> key
	keyHashIndex map[string]string   // sha256 -> keyID
	devices      map[string]*LinkDevice
	devTokIndex  map[string]string // sha256 -> deviceID
	userTokens   map[string]string // sha256 -> accountID
	memberTiers  map[string]MemberTierConfig
}

func NewService(adminBootstrapToken string) *Service {
	s := &Service{
		adminToken:   adminBootstrapToken,
		accounts:     make(map[string]*Account),
		emailIndex:   make(map[string]string),
		workspaces:   make(map[string]*Workspace),
		memberships:  make(map[string][]string),
		apiKeys:      make(map[string]*APIKey),
		keyHashIndex: make(map[string]string),
		devices:      make(map[string]*LinkDevice),
		devTokIndex:  make(map[string]string),
		userTokens:   make(map[string]string),
		memberTiers:  defaultMemberTiers(),
	}
	return s
}

func defaultMemberTiers() map[string]MemberTierConfig {
	now := time.Now().UTC()
	return map[string]MemberTierConfig{
		"normal": {
			ID: "normal", Name: "普通会员", NameEN: "Standard", BadgeColor: "slate",
			MinSpendCredits: 0, BaseDiscount: 1.00,
			GroupDiscounts: map[string]float64{
				"official":  1.00,
				"economy":   1.00,
				"community": 1.00,
			},
			RPMLimit: 300, MaxConcurrency: 32, MaxAPIKeys: 5, SwapBonusBPS: 500,
			Perks:     []string{"全模态模型标准公开价", "支持 Link 客户端与云端签名插件", "共享收益转积分 +5% 加成"},
			UpdatedAt: now,
		},
		"vip": {
			ID: "vip", Name: "VIP 会员", NameEN: "Pro VIP", BadgeColor: "amber",
			MinSpendCredits: 199, BaseDiscount: 0.92,
			GroupDiscounts: map[string]float64{
				"official":  0.92,
				"economy":   0.88,
				"community": 0.90,
			},
			RPMLimit: 600, MaxConcurrency: 64, MaxAPIKeys: 20, SwapBonusBPS: 800,
			Perks:     []string{"官稳主力组 9.2 折 · 峰谷经济组 8.8 折 · 共享池 9 折", "RPM 翻倍至 600 / 并发 64 路", "共享收益转积分 +8% 尊享加成", "高优先级 429 瞬切容灾通道"},
			UpdatedAt: now,
		},
		"svip": {
			ID: "svip", Name: "SVIP 尊享", NameEN: "Supreme SVIP", BadgeColor: "violet",
			MinSpendCredits: 999, BaseDiscount: 0.82,
			GroupDiscounts: map[string]float64{
				"official":  0.85,
				"economy":   0.78,
				"community": 0.80,
			},
			RPMLimit: 1500, MaxConcurrency: 128, MaxAPIKeys: 100, SwapBonusBPS: 1200,
			Perks:     []string{"官稳主力组 8.5 折 · 峰谷经济组 7.8 折 · 共享池 8 折", "企业级超高配额 RPM 1500 / 并发 128 路", "共享收益转积分 +12% 顶级加成", "独享旗舰模型优先调度与专属技术支持"},
			UpdatedAt: now,
		},
	}
}

func (s *Service) ValidateAdminToken(token string) bool {
	return s.adminToken != "" && strings.TrimSpace(token) == s.adminToken
}

func (s *Service) RegisterAccount(email, displayName, password, role string) (*Account, *Workspace, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, nil, errors.New("email and password required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.emailIndex[email]; dup {
		return nil, nil, errors.New("email already registered")
	}
	if role == "" {
		role = "user"
	}
	now := time.Now().UTC()
	acc := &Account{
		ID:           "acc_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		Email:        email,
		DisplayName:  displayName,
		PasswordHash: security.HashSecret(password),
		Role:         role,
		Tier:         "normal",
		Status:       "active",
		CreatedAt:    now,
	}
	ws := &Workspace{
		ID:                 "ws_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		Name:               displayName + " Personal",
		Kind:               "personal",
		OwnerAccountID:     acc.ID,
		EnterpriseLock:     false,
		AllowCommunityPool: true,
		CreatedAt:          now,
	}
	s.accounts[acc.ID] = acc
	s.emailIndex[email] = acc.ID
	s.workspaces[ws.ID] = ws
	s.memberships[acc.ID] = append(s.memberships[acc.ID], ws.ID)
	return acc, ws, nil
}

func (s *Service) CreateEnterpriseWorkspace(ownerAccountID, name string, enterpriseLock bool) (*Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[ownerAccountID]; !ok {
		return nil, errors.New("owner account not found")
	}
	ws := &Workspace{
		ID:                 "ws_ent_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10],
		Name:               name,
		Kind:               "enterprise",
		OwnerAccountID:     ownerAccountID,
		EnterpriseLock:     enterpriseLock,
		AllowCommunityPool: !enterpriseLock,
		CreatedAt:          time.Now().UTC(),
	}
	s.workspaces[ws.ID] = ws
	s.memberships[ownerAccountID] = append(s.memberships[ownerAccountID], ws.ID)
	return ws, nil
}

func (s *Service) Login(email, password string) (*Account, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.emailIndex[email]
	if !ok {
		return nil, "", errors.New("invalid credentials")
	}
	acc := s.accounts[id]
	if acc.Status != "active" {
		return nil, "", errors.New("account suspended")
	}
	if acc.PasswordHash != security.HashSecret(password) {
		return nil, "", errors.New("invalid credentials")
	}
	tok, hash, _, err := security.GenerateAPIKey("usr-")
	if err != nil {
		return nil, "", err
	}
	s.userTokens[hash] = acc.ID
	acc.LastLoginAt = time.Now().UTC()
	return acc, tok, nil
}

func (s *Service) AuthenticateUserToken(token string) (*Account, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.userTokens[security.HashSecret(strings.TrimSpace(token))]
	if !ok {
		return nil, errors.New("invalid session token")
	}
	acc := s.accounts[id]
	if acc == nil || acc.Status != "active" {
		return nil, errors.New("account unavailable")
	}
	return acc, nil
}

func (s *Service) ListWorkspaces(accountID string) []*Workspace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Workspace, 0, len(s.memberships[accountID]))
	for _, wid := range s.memberships[accountID] {
		if ws := s.workspaces[wid]; ws != nil {
			cp := *ws
			out = append(out, &cp)
		}
	}
	return out
}

func (s *Service) GetWorkspace(workspaceID string) (*Workspace, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ws, ok := s.workspaces[workspaceID]
	if !ok {
		return nil, false
	}
	cp := *ws
	return &cp, true
}

func (s *Service) UpdateEnterprisePolicy(workspaceID string, enterpriseLock, allowCommunity bool) (*Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws, ok := s.workspaces[workspaceID]
	if !ok {
		return nil, errors.New("workspace not found")
	}
	ws.EnterpriseLock = enterpriseLock
	if enterpriseLock {
		ws.AllowCommunityPool = false
	} else {
		ws.AllowCommunityPool = allowCommunity
	}
	cp := *ws
	return &cp, nil
}

type CreateKeyInput struct {
	AccountID       string
	WorkspaceID     string
	Name            string
	Tier            seams.PoolTier
	AllowedModels   []string
	QuotaLimitMicro int64
	RPMLimit        int
	TPMLimit        int
	MaxConcurrency  int
}

func (s *Service) CreateAPIKey(in CreateKeyInput) (*APIKey, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.workspaces[in.WorkspaceID]; !ok {
		return nil, "", errors.New("workspace not found")
	}
	plain, hash, prefix, err := security.GenerateAPIKey("sk-mt-")
	if err != nil {
		return nil, "", err
	}
	tier := in.Tier
	if tier == "" {
		tier = seams.PoolOfficial
	}
	rpm := in.RPMLimit
	if rpm <= 0 {
		rpm = 300
	}
	tpm := in.TPMLimit
	if tpm <= 0 {
		tpm = 1_000_000
	}
	conc := in.MaxConcurrency
	if conc <= 0 {
		conc = 32
	}
	k := &APIKey{
		ID:              "key_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		AccountID:       in.AccountID,
		WorkspaceID:     in.WorkspaceID,
		Name:            in.Name,
		KeyHash:         hash,
		KeyPrefix:       prefix,
		Tier:            tier,
		AllowedModels:   slices.Clone(in.AllowedModels),
		QuotaLimitMicro: in.QuotaLimitMicro,
		RPMLimit:        rpm,
		TPMLimit:        tpm,
		MaxConcurrency:  conc,
		CreatedAt:       time.Now().UTC(),
	}
	s.apiKeys[k.ID] = k
	s.keyHashIndex[hash] = k.ID
	cp := *k
	return &cp, plain, nil
}

func (s *Service) ListAPIKeys(accountID string) []*APIKey {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*APIKey, 0)
	for _, k := range s.apiKeys {
		if k.AccountID == accountID {
			cp := *k
			out = append(out, &cp)
		}
	}
	return out
}

func (s *Service) RevokeAPIKey(accountID, keyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.apiKeys[keyID]
	if !ok || (accountID != "" && k.AccountID != accountID) {
		return errors.New("api key not found")
	}
	k.Revoked = true
	return nil
}

// RegisterLinkDevice creates a revocable device token for Client Link (zero-config login mode).
func (s *Service) RegisterLinkDevice(accountID, workspaceID, deviceName, platformName, version string) (*LinkDevice, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[accountID]; !ok {
		return nil, "", errors.New("account not found")
	}
	if workspaceID == "" {
		if wsList := s.memberships[accountID]; len(wsList) > 0 {
			workspaceID = wsList[0]
		}
	}
	if _, ok := s.workspaces[workspaceID]; !ok {
		return nil, "", errors.New("workspace not found")
	}
	plain, hash, _, err := security.GenerateAPIKey("lnk-")
	if err != nil {
		return nil, "", err
	}
	now := time.Now().UTC()
	dev := &LinkDevice{
		ID:                "dev_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		AccountID:         accountID,
		ActiveWorkspaceID: workspaceID,
		DeviceName:        deviceName,
		Platform:          platformName,
		LinkVersion:       version,
		TokenHash:         hash,
		LastSeenAt:        now,
		CreatedAt:         now,
	}
	s.devices[dev.ID] = dev
	s.devTokIndex[hash] = dev.ID
	cp := *dev
	return &cp, plain, nil
}

func (s *Service) ListLinkDevices(accountID string) []*LinkDevice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*LinkDevice, 0)
	for _, d := range s.devices {
		if d.AccountID == accountID {
			cp := *d
			out = append(out, &cp)
		}
	}
	return out
}

func (s *Service) SwitchLinkWorkspace(deviceID, workspaceID string) (*LinkDevice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dev, ok := s.devices[deviceID]
	if !ok || dev.Revoked {
		return nil, errors.New("device not active")
	}
	if !slices.Contains(s.memberships[dev.AccountID], workspaceID) {
		return nil, errors.New("account is not a member of workspace")
	}
	dev.ActiveWorkspaceID = workspaceID
	dev.LastSeenAt = time.Now().UTC()
	cp := *dev
	return &cp, nil
}

func (s *Service) RevokeLinkDevice(accountID, deviceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dev, ok := s.devices[deviceID]
	if !ok || (accountID != "" && dev.AccountID != accountID) {
		return errors.New("device not found")
	}
	dev.Revoked = true
	return nil
}

// AuthenticateCredential supports both standard `sk-mt-...` API keys and `lnk-...` Link device tokens!
func (s *Service) AuthenticateCredential(rawSecret string) (seams.Principal, error) {
	rawSecret = strings.TrimSpace(rawSecret)
	if rawSecret == "" {
		return seams.Principal{}, errors.New("missing api key or link token")
	}
	hash := security.HashSecret(rawSecret)

	s.mu.RLock()
	defer s.mu.RUnlock()

	if keyID, ok := s.keyHashIndex[hash]; ok {
		k := s.apiKeys[keyID]
		if k == nil || k.Revoked {
			return seams.Principal{}, errors.New("api key revoked")
		}
		if k.QuotaLimitMicro > 0 && k.QuotaUsedMicro >= k.QuotaLimitMicro {
			return seams.Principal{}, errors.New("api key quota exceeded")
		}
		ws := s.workspaces[k.WorkspaceID]
		if ws == nil {
			return seams.Principal{}, errors.New("workspace missing")
		}
		allowed := make(map[string]bool, len(k.AllowedModels))
		for _, m := range k.AllowedModels {
			allowed[m] = true
		}
		return seams.Principal{
			AccountID:          k.AccountID,
			WorkspaceID:        k.WorkspaceID,
			WorkspaceType:      ws.Kind,
			APIKeyID:           k.ID,
			AuthSource:         "api_key",
			AllowedTier:        k.Tier,
			AllowedModels:      allowed,
			AllowCommunityPool: ws.AllowCommunityPool && !ws.EnterpriseLock,
			EnterpriseLock:     ws.EnterpriseLock,
			KeyRPM:             k.RPMLimit,
			KeyTPM:             k.TPMLimit,
			KeyMaxConcurrent:   k.MaxConcurrency,
		}, nil
	}

	if devID, ok := s.devTokIndex[hash]; ok {
		d := s.devices[devID]
		if d == nil || d.Revoked {
			return seams.Principal{}, errors.New("link device session revoked")
		}
		ws := s.workspaces[d.ActiveWorkspaceID]
		if ws == nil {
			return seams.Principal{}, errors.New("workspace missing")
		}
		return seams.Principal{
			AccountID:          d.AccountID,
			WorkspaceID:        d.ActiveWorkspaceID,
			WorkspaceType:      ws.Kind,
			LinkDeviceID:       d.ID,
			AuthSource:         "link_device",
			AllowedTier:        seams.PoolOfficial,
			AllowCommunityPool: ws.AllowCommunityPool && !ws.EnterpriseLock,
			EnterpriseLock:     ws.EnterpriseLock,
			KeyRPM:             600,
			KeyTPM:             2_000_000,
			KeyMaxConcurrent:   64,
		}, nil
	}

	return seams.Principal{}, fmt.Errorf("invalid api credential")
}

func (s *Service) AuthenticateLinkDevice(rawToken string) (*LinkDevice, *Account, *Workspace, error) {
	hash := security.HashSecret(strings.TrimSpace(rawToken))
	s.mu.Lock()
	defer s.mu.Unlock()
	devID, ok := s.devTokIndex[hash]
	if !ok {
		return nil, nil, nil, errors.New("invalid link device token")
	}
	dev := s.devices[devID]
	if dev == nil || dev.Revoked {
		return nil, nil, nil, errors.New("link device revoked")
	}
	dev.LastSeenAt = time.Now().UTC()
	acc := s.accounts[dev.AccountID]
	ws := s.workspaces[dev.ActiveWorkspaceID]
	dcp, acp, wcp := *dev, *acc, *ws
	return &dcp, &acp, &wcp, nil
}

func (s *Service) RecordKeySpend(keyID string, micro int64) {
	if keyID == "" || micro <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if k, ok := s.apiKeys[keyID]; ok {
		k.QuotaUsedMicro += micro
	}
}

func (s *Service) ListAllAccounts() []*Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Account, 0, len(s.accounts))
	for _, a := range s.accounts {
		cp := *a
		if cp.Tier == "" {
			cp.Tier = "normal"
		}
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *Account) int {
		if a.CreatedAt.After(b.CreatedAt) {
			return -1
		}
		if a.CreatedAt.Before(b.CreatedAt) {
			return 1
		}
		return strings.Compare(a.Email, b.Email)
	})
	return out
}

func (s *Service) GetAccount(accountID string) (*Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.accounts[accountID]
	if !ok {
		return nil, false
	}
	cp := *a
	if cp.Tier == "" {
		cp.Tier = "normal"
	}
	return &cp, true
}

func (s *Service) UpdateAccount(accountID, displayName, tier, status, notes string) (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[accountID]
	if !ok {
		return nil, errors.New("account not found")
	}
	if strings.TrimSpace(displayName) != "" {
		a.DisplayName = strings.TrimSpace(displayName)
	}
	if tier != "" {
		if _, exists := s.memberTiers[tier]; !exists {
			return nil, fmt.Errorf("invalid member tier: %s", tier)
		}
		a.Tier = tier
	}
	if status == "active" || status == "suspended" {
		a.Status = status
	}
	a.Notes = notes
	cp := *a
	return &cp, nil
}

func (s *Service) UpgradeAccountTier(accountID, tier string) (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[accountID]
	if !ok {
		return nil, errors.New("account not found")
	}
	if _, exists := s.memberTiers[tier]; !exists {
		return nil, fmt.Errorf("invalid tier: %s", tier)
	}
	a.Tier = tier
	cp := *a
	return &cp, nil
}

func (s *Service) UpdateOwnProfile(accountID, displayName, currentPassword, newPassword string) (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[accountID]
	if !ok {
		return nil, errors.New("account not found")
	}
	if strings.TrimSpace(displayName) != "" {
		a.DisplayName = strings.TrimSpace(displayName)
	}
	if strings.TrimSpace(newPassword) != "" {
		if len(strings.TrimSpace(newPassword)) < 6 {
			return nil, errors.New("新密码长度至少需要 6 位")
		}
		if a.PasswordHash != security.HashSecret(currentPassword) {
			return nil, errors.New("当前密码校验失败")
		}
		a.PasswordHash = security.HashSecret(strings.TrimSpace(newPassword))
	}
	cp := *a
	return &cp, nil
}

func (s *Service) ListMemberTiers() []MemberTierConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	order := []string{"normal", "vip", "svip"}
	out := make([]MemberTierConfig, 0, len(order))
	for _, id := range order {
		if cfg, ok := s.memberTiers[id]; ok {
			cp := cfg
			cp.GroupDiscounts = make(map[string]float64, len(cfg.GroupDiscounts))
			for k, v := range cfg.GroupDiscounts {
				cp.GroupDiscounts[k] = v
			}
			cp.Perks = append([]string(nil), cfg.Perks...)
			out = append(out, cp)
		}
	}
	return out
}

func (s *Service) GetMemberTier(tierID string) MemberTierConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, ok := s.memberTiers[tierID]
	if !ok {
		cfg = s.memberTiers["normal"]
	}
	cp := cfg
	cp.GroupDiscounts = make(map[string]float64, len(cfg.GroupDiscounts))
	for k, v := range cfg.GroupDiscounts {
		cp.GroupDiscounts[k] = v
	}
	cp.Perks = append([]string(nil), cfg.Perks...)
	return cp
}

func (s *Service) SaveMemberTier(cfg MemberTierConfig) (MemberTierConfig, error) {
	if cfg.ID != "normal" && cfg.ID != "vip" && cfg.ID != "svip" {
		return MemberTierConfig{}, errors.New("tier id must be normal, vip, or svip")
	}
	if cfg.BaseDiscount < 0.50 || cfg.BaseDiscount > 1.00 {
		return MemberTierConfig{}, errors.New("base_discount must be between 0.50 and 1.00")
	}
	cleanGroups := make(map[string]float64, len(cfg.GroupDiscounts))
	for k, v := range cfg.GroupDiscounts {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if v < 0.50 || v > 1.00 {
			return MemberTierConfig{}, fmt.Errorf("group discount for %s must be between 0.50 and 1.00", k)
		}
		cleanGroups[k] = v
	}
	cfg.GroupDiscounts = cleanGroups
	cfg.UpdatedAt = time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.memberTiers[cfg.ID] = cfg
	return cfg, nil
}
