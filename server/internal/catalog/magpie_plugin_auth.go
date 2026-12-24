package catalog

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/seams"
)

// PluginAuthPrompt describes an interactive prompt field declared by a real Magpie plugin method.
type PluginAuthPrompt struct {
	Key         string `json:"key"`
	Type        string `json:"type"` // "text" | "select"
	Message     string `json:"message"`
	Placeholder string `json:"placeholder,omitempty"`
	Required    bool   `json:"required"`
	Options     []struct {
		Value string `json:"value"`
		Label string `json:"label"`
		Hint  string `json:"hint,omitempty"`
	} `json:"options,omitempty"`
}

// PluginOptionDef describes a native Magpie plugin toggle switch (e.g. WorkBuddy's "Free models only").
type PluginOptionDef struct {
	Key           string `json:"key"`
	Label         string `json:"label"`
	LabelEN       string `json:"label_en,omitempty"`
	Description   string `json:"description"`
	DescriptionEN string `json:"description_en,omitempty"`
	Default       bool   `json:"default"`
	FiltersModels bool   `json:"filters_models"`
}

// PluginAuthMethod describes one real sign-in method declared by a Magpie community plugin.
type PluginAuthMethod struct {
	Index        int                `json:"index"`
	Type         string             `json:"type"` // "oauth" | "api"
	Label        string             `json:"label"`
	Placeholder  string             `json:"placeholder,omitempty"`
	Prompts      []PluginAuthPrompt `json:"prompts,omitempty"`
	HasAuthorize bool               `json:"has_authorize"`
}

// PluginAuthProviderInfo describes one concrete sub-provider exposed by a Magpie plugin (e.g. workbuddy & workbuddy-ai).
type PluginAuthProviderInfo struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	BaseURL      string             `json:"base_url"`
	Models       []string           `json:"models"`
	Capabilities map[string]bool    `json:"capabilities,omitempty"`
	Options      []PluginOptionDef  `json:"options,omitempty"`
	Methods      []PluginAuthMethod `json:"methods"`
}

// PluginInspectResult is returned by plugin-host /magpie/inspect after loading the real npm plugin.
type PluginInspectResult struct {
	Package   string                   `json:"package"`
	Version   string                   `json:"version"`
	Providers []PluginAuthProviderInfo `json:"providers"`
}

type pluginHostCred struct {
	Type     string         `json:"type"`
	Access   string         `json:"access"`
	Refresh  string         `json:"refresh"`
	Expires  int64          `json:"expires"`
	Identity string         `json:"identity"`
	Raw      map[string]any `json:"raw"`
}

type pluginHostAuthResp struct {
	Found        bool            `json:"found,omitempty"`
	SessionID    string          `json:"session_id"`
	Package      string          `json:"package"`
	ProviderID   string          `json:"provider_id"`
	ProviderName string          `json:"provider_name"`
	BaseURL      string          `json:"base_url"`
	Mode         string          `json:"mode"`   // "auto" | "code" | "instant"
	Status       string          `json:"status"` // "pending" | "success" | "failed" | "expired"
	URL          string          `json:"url"`
	Instructions string          `json:"instructions"`
	Error        string          `json:"error,omitempty"`
	Credential   *pluginHostCred `json:"credential,omitempty"`
	Models       []string        `json:"models,omitempty"`
}

// realPluginAuthMeta keeps server-side context for an in-flight plugin-host login session.
type realPluginAuthMeta struct {
	PluginID     string
	Package      string
	SubProvider  string
	AccountLabel string
	Tier         string
	ProxyURL     string
	DailyWarmup  bool
	CompletedID  string // channel ID once already saved (idempotency on concurrent polls)
}

var realAuthMetaMap = make(map[string]*realPluginAuthMeta)

func (s *Service) callPluginHost(ctx context.Context, method, path string, body any, out any) error {
	s.mu.RLock()
	hostURL := s.pluginHostURL
	hostTok := s.pluginHostToken
	s.mu.RUnlock()
	if hostURL == "" {
		hostURL = "http://127.0.0.1:9090"
	}

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, hostURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if hostTok != "" {
		req.Header.Set("X-Plugin-Host-Token", hostTok)
	}
	resp, err := (&http.Client{Timeout: 40 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("无法连接本地 Magpie 插件宿主 (%s)：%w", hostURL, err)
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		var errObj struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(respBytes, &errObj) == nil && errObj.Error != "" {
			return errors.New(errObj.Error)
		}
		return fmt.Errorf("plugin-host HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}

func isRealNpmMagpiePlugin(pkg string) bool {
	p := strings.TrimSpace(pkg)
	if p == "" || strings.HasPrefix(p, "magpie-builtin/") {
		return false
	}
	return true
}

// InspectPluginAuth loads the real npm Magpie community plugin in plugin-host and returns its exact login methods.
func (s *Service) InspectPluginAuth(ctx context.Context, pluginID, pkgName string, force bool) (*PluginInspectResult, error) {
	s.mu.RLock()
	mp, ok := s.mounted[pluginID]
	if ok && pkgName == "" {
		pkgName = mp.Package
	}
	s.mu.RUnlock()

	if !isRealNpmMagpiePlugin(pkgName) {
		return nil, errors.New("builtin_api_key_only")
	}

	var res PluginInspectResult
	if err := s.callPluginHost(ctx, http.MethodPost, "/magpie/inspect", map[string]any{
		"package": pkgName,
		"force":   force,
	}, &res); err != nil {
		return nil, err
	}

	// Sync real discovered models and base URL back to MountedProvider metadata!
	s.mu.Lock()
	if m, exists := s.mounted[pluginID]; exists && len(res.Providers) > 0 {
		seenModels := make(map[string]bool)
		merged := make([]string, 0)
		for _, p := range res.Providers {
			for _, mdl := range p.Models {
				if !seenModels[mdl] {
					seenModels[mdl] = true
					merged = append(merged, mdl)
				}
			}
		}
		if len(merged) > 0 {
			m.Models = merged
		}
		if res.Providers[0].BaseURL != "" {
			m.DefaultBaseURL = res.Providers[0].BaseURL
		}
	}
	s.mu.Unlock()
	return &res, nil
}

type StartRealAuthInput struct {
	PluginID     string            `json:"plugin_id"`
	Package      string            `json:"package"`
	ProviderID   string            `json:"provider_id"`
	MethodIndex  int               `json:"method_index"`
	Inputs       map[string]string `json:"inputs"`
	AccountLabel string            `json:"account_label"`
	Tier         string            `json:"tier"`
	ProxyURL     string            `json:"proxy_url"`
	DailyWarmup  bool              `json:"daily_warmup"`
}

type RealAuthActionResponse struct {
	SessionID    string                    `json:"session_id"`
	Status       string                    `json:"status"` // "pending" | "authorized" | "failed" | "expired"
	Mode         string                    `json:"mode"`   // "auto" | "code" | "instant"
	URL          string                    `json:"url"`
	Instructions string                    `json:"instructions"`
	ProviderID   string                    `json:"provider_id"`
	ProviderName string                    `json:"provider_name"`
	Error        string                    `json:"error,omitempty"`
	Channel      *Channel                  `json:"channel,omitempty"`
	Providers    []MountedProviderView     `json:"providers,omitempty"`
	Summary      *ProviderWorkbenchSummary `json:"summary,omitempty"`
}

func (s *Service) persistRealPluginChannelLocked(meta *realPluginAuthMeta, resp *pluginHostAuthResp) (*Channel, error) {
	if meta.CompletedID != "" {
		if existing, ok := s.channels[meta.CompletedID]; ok {
			cp := *existing
			return &cp, nil
		}
	}
	mp, ok := s.mounted[meta.PluginID]
	if !ok {
		return nil, errors.New("mounted provider not found")
	}
	if resp.Credential == nil {
		return nil, errors.New("plugin returned empty credential")
	}

	// Encrypt the full v1 credential JSON (access + refresh + expires + metadata) with AES-256-GCM
	// so the runtime plugin loader can use and auto-refresh it seamlessly.
	rawCredJSON, err := json.Marshal(resp.Credential.Raw)
	if err != nil || len(rawCredJSON) == 0 {
		rawCredJSON = []byte(resp.Credential.Access)
	}
	secretToStore := resp.Credential.Access
	if secretToStore == "" {
		secretToStore = string(rawCredJSON)
	}
	encKey, err := s.box.Encrypt(string(rawCredJSON))
	if err != nil {
		return nil, err
	}

	label := strings.TrimSpace(meta.AccountLabel)
	if label == "" {
		count := 1
		for _, ch := range s.channels {
			if ch.PluginID == mp.PluginID {
				count++
			}
		}
		sub := resp.ProviderID
		if sub == "" {
			sub = "seat"
		}
		label = fmt.Sprintf("%s-%02d", sub, count)
	}
	ident := strings.TrimSpace(resp.Credential.Identity)
	if ident == "" {
		ident = label
	}
	tier := seams.PoolTier(meta.Tier)
	if tier == "" {
		tier = seams.PoolEconomy
	}
	baseURL := strings.TrimRight(resp.BaseURL, "/")
	if baseURL == "" {
		baseURL = mp.DefaultBaseURL
	}
	models := resp.Models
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
	var expPtr *time.Time
	if resp.Credential.Expires > 0 {
		expMS := resp.Credential.Expires
		if expMS < 10_000_000_000 {
			expMS *= 1000
		}
		t := time.UnixMilli(expMS).UTC()
		expPtr = &t
	} else {
		t := now.Add(30 * 24 * time.Hour)
		expPtr = &t
	}

	authType := "oauth"
	if resp.Credential.Type == "api" {
		authType = "api_key"
	}
	region := "cn"
	if strings.Contains(strings.ToLower(resp.ProviderID), "ai") || strings.Contains(strings.ToLower(resp.ProviderID), "global") {
		region = "global"
	} else if strings.Contains(strings.ToLower(resp.ProviderID), "team") {
		region = "team"
	}

	dispName := resp.ProviderName
	if dispName == "" {
		dispName = mp.Name
	}

	ch := &Channel{
		ID:               "ch_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10],
		Name:             fmt.Sprintf("%s (%s)", dispName, label),
		AccountLabel:     label,
		DriverID:         "magpie_bridge",
		Tier:             tier,
		WireProtocol:     mp.DefaultWire,
		BaseURL:          baseURL,
		ProxyURL:         strings.TrimSpace(meta.ProxyURL),
		EncryptedAPIKey:  encKey,
		HasAPIKey:        true,
		CredentialHint:   maskSecretHint(secretToStore),
		PluginID:         mp.PluginID,
		PluginPackage:    mp.Package,
		ProviderName:     mp.Name,
		ProviderIcon:     mp.Icon,
		ProviderIconSlug: mp.IconSlug,
		AuthType:         authType,
		AuthStatus:       "authenticated",
		AuthIdentity:     ident,
		AuthRegion:       region,
		TokenExpiresAt:   expPtr,
		ExtraConfig: map[string]any{
			"sub_provider": resp.ProviderID,
			"plugin_pkg":   mp.Package,
		},
		ModelMappings:    mappings,
		Priority:         10,
		Weight:           100,
		MaxConcurrency:   64,
		DailyWarmup:      meta.DailyWarmup || mp.DailyWarmup,
		QuotaWindowHours: 5,
		QuotaUsedPct:     0,
		Enabled:          true,
		CreatedAt:        now,
	}
	s.channels[ch.ID] = ch
	meta.CompletedID = ch.ID
	s.persistVaultLocked()
	cp := *ch

	// Synchronize real authenticated plugin + credential straight into Embedded Official Magpie Core!
	if mc := s.magpieCore; mc != nil {
		subProvID := resp.ProviderID
		pkgName := mp.Package
		rawJSON := string(rawCredJSON)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			// Ensure plugin directory extracted by plugin-host is also mounted in Embedded Magpie Core
			if dir := localExtractedPluginDir(pkgName); dir != "" {
				_, _ = mc.InstallEmbeddedPlugin(ctx, dir)
			}
			if subProvID != "" {
				_ = mc.SyncPluginAuthToEmbeddedCore(subProvID, rawJSON)
			}
		}()
	}
	return &cp, nil
}

func localExtractedPluginDir(pkgName string) string {
	s := strings.TrimSpace(pkgName)
	if s == "" || strings.HasPrefix(s, "magpie-builtin/") {
		return ""
	}
	s = strings.TrimPrefix(s, "@")
	var b strings.Builder
	if strings.HasPrefix(strings.TrimSpace(pkgName), "@") {
		b.WriteString("at_")
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	cand := filepath.Join("plugin-host", "installed", b.String())
	if abs, err := filepath.Abs(cand); err == nil {
		if _, statErr := os.Stat(filepath.Join(abs, "package.json")); statErr == nil {
			return abs
		}
	}
	return ""
}

// StartRealPluginAuth triggers the ACTUAL Magpie plugin's authorize() hook in plugin-host.
func (s *Service) StartRealPluginAuth(ctx context.Context, in StartRealAuthInput) (*RealAuthActionResponse, error) {
	s.mu.RLock()
	mp, ok := s.mounted[in.PluginID]
	pkg := strings.TrimSpace(in.Package)
	if ok && pkg == "" {
		pkg = mp.Package
	}
	s.mu.RUnlock()
	if !ok {
		return nil, errors.New("mounted provider not found")
	}
	if !isRealNpmMagpiePlugin(pkg) {
		return nil, errors.New("该内置厂商采用 API Key 直连模式，请切换到「表单填写（API Key / Token）」标签填入密钥")
	}

	var phResp pluginHostAuthResp
	if err := s.callPluginHost(ctx, http.MethodPost, "/magpie/auth/start", map[string]any{
		"package":      pkg,
		"provider_id":  in.ProviderID,
		"method_index": in.MethodIndex,
		"inputs":       in.Inputs,
	}, &phResp); err != nil {
		return nil, err
	}

	meta := &realPluginAuthMeta{
		PluginID:     in.PluginID,
		Package:      pkg,
		SubProvider:  phResp.ProviderID,
		AccountLabel: in.AccountLabel,
		Tier:         in.Tier,
		ProxyURL:     in.ProxyURL,
		DailyWarmup:  in.DailyWarmup,
	}

	s.mu.Lock()
	realAuthMetaMap[phResp.SessionID] = meta
	if phResp.Status == "success" && phResp.Credential != nil {
		ch, err := s.persistRealPluginChannelLocked(meta, &phResp)
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
		views, sum := s.ListMountedProviders()
		return &RealAuthActionResponse{
			SessionID:    phResp.SessionID,
			Status:       "authorized",
			Mode:         phResp.Mode,
			ProviderID:   phResp.ProviderID,
			ProviderName: phResp.ProviderName,
			Channel:      ch,
			Providers:    views,
			Summary:      &sum,
		}, nil
	}
	s.mu.Unlock()

	return &RealAuthActionResponse{
		SessionID:    phResp.SessionID,
		Status:       phResp.Status,
		Mode:         phResp.Mode,
		URL:          phResp.URL,
		Instructions: phResp.Instructions,
		ProviderID:   phResp.ProviderID,
		ProviderName: phResp.ProviderName,
		Error:        phResp.Error,
	}, nil
}

// PollRealPluginAuth polls the live Magpie plugin's background callback() in plugin-host.
func (s *Service) PollRealPluginAuth(ctx context.Context, sessionID string) (*RealAuthActionResponse, error) {
	var phResp pluginHostAuthResp
	if err := s.callPluginHost(ctx, http.MethodGet, "/magpie/auth/poll?session_id="+url.QueryEscape(sessionID), nil, &phResp); err != nil {
		return nil, err
	}

	s.mu.Lock()
	meta := realAuthMetaMap[sessionID]
	if phResp.Status == "success" && phResp.Credential != nil && meta != nil {
		ch, err := s.persistRealPluginChannelLocked(meta, &phResp)
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
		views, sum := s.ListMountedProviders()
		return &RealAuthActionResponse{
			SessionID:    sessionID,
			Status:       "authorized",
			Mode:         phResp.Mode,
			URL:          phResp.URL,
			Instructions: phResp.Instructions,
			ProviderID:   phResp.ProviderID,
			ProviderName: phResp.ProviderName,
			Channel:      ch,
			Providers:    views,
			Summary:      &sum,
		}, nil
	}
	s.mu.Unlock()

	return &RealAuthActionResponse{
		SessionID:    sessionID,
		Status:       phResp.Status,
		Mode:         phResp.Mode,
		URL:          phResp.URL,
		Instructions: phResp.Instructions,
		ProviderID:   phResp.ProviderID,
		ProviderName: phResp.ProviderName,
		Error:        phResp.Error,
	}, nil
}

// SubmitRealPluginAuthCode forwards the pasted OAuth/callback code to the real plugin's callback(code).
func (s *Service) SubmitRealPluginAuthCode(ctx context.Context, sessionID, code string) (*RealAuthActionResponse, error) {
	var phResp pluginHostAuthResp
	if err := s.callPluginHost(ctx, http.MethodPost, "/magpie/auth/submit-code", map[string]any{
		"session_id": sessionID,
		"code":       code,
	}, &phResp); err != nil {
		return nil, err
	}

	s.mu.Lock()
	meta := realAuthMetaMap[sessionID]
	if phResp.Status == "success" && phResp.Credential != nil && meta != nil {
		ch, err := s.persistRealPluginChannelLocked(meta, &phResp)
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
		views, sum := s.ListMountedProviders()
		return &RealAuthActionResponse{
			SessionID:    sessionID,
			Status:       "authorized",
			Mode:         phResp.Mode,
			ProviderID:   phResp.ProviderID,
			ProviderName: phResp.ProviderName,
			Channel:      ch,
			Providers:    views,
			Summary:      &sum,
		}, nil
	}
	s.mu.Unlock()
	return nil, errors.New("插件授权未完成，请核对回调码后重试")
}

func (s *Service) resolveChannelRuntimeTarget(channelID string) (*Channel, string, string, string, map[string]any, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ch, ok := s.channels[channelID]
	if !ok {
		return nil, "", "", "", nil, errors.New("channel not found")
	}
	cp := *ch
	rawCred := ""
	if ch.EncryptedAPIKey != "" {
		rawCred, _ = s.box.Decrypt(ch.EncryptedAPIKey)
	}
	subProv := ""
	if ch.ExtraConfig != nil {
		if v, ok := ch.ExtraConfig["sub_provider"].(string); ok {
			subProv = v
		}
	}
	pkg := ch.PluginPackage
	var pluginOpts map[string]any
	if mp, ok := s.mounted[ch.PluginID]; ok {
		if pkg == "" {
			pkg = mp.Package
		}
		if len(mp.PluginOptions) > 0 {
			pluginOpts = make(map[string]any, len(mp.PluginOptions))
			for k, v := range mp.PluginOptions {
				pluginOpts[k] = v
			}
		}
	}
	return &cp, pkg, subProv, rawCred, pluginOpts, nil
}

// CheckPluginHostHealth probes the Node Tier 2 Magpie Plugin Host v2.0 runtime.
func (s *Service) CheckPluginHostHealth(ctx context.Context) map[string]any {
	var out map[string]any
	start := time.Now()
	if err := s.callPluginHost(ctx, http.MethodGet, "/health", nil, &out); err != nil {
		return map[string]any{
			"healthy":    false,
			"latency_ms": time.Since(start).Milliseconds(),
			"error":      err.Error(),
		}
	}
	out["healthy"] = true
	out["latency_ms"] = time.Since(start).Milliseconds()
	return out
}

// ListInstalledPluginHostPackages lists every real Magpie npm package cached in plugin-host/installed.
func (s *Service) ListInstalledPluginHostPackages(ctx context.Context) ([]map[string]any, error) {
	var res struct {
		Plugins []map[string]any `json:"plugins"`
	}
	if err := s.callPluginHost(ctx, http.MethodGet, "/magpie/installed", nil, &res); err != nil {
		return nil, err
	}
	if res.Plugins == nil {
		res.Plugins = make([]map[string]any, 0)
	}
	return res.Plugins, nil
}

// QueryChannelUsage executes the real Magpie plugin's `hooks.auth.usage` for this account seat.
func (s *Service) QueryChannelUsage(ctx context.Context, channelID string) (map[string]any, error) {
	ch, pkg, subProv, rawCred, pluginOpts, err := s.resolveChannelRuntimeTarget(channelID)
	if err != nil {
		return nil, err
	}
	if !isRealNpmMagpiePlugin(pkg) {
		return map[string]any{
			"supported":  false,
			"channel_id": ch.ID,
			"message":    "内置直连厂商不支持 Magpie 订阅配额钩子，可直接使用测速与实时对话试测",
		}, nil
	}
	var res map[string]any
	if err := s.callPluginHost(ctx, http.MethodPost, "/magpie/usage", map[string]any{
		"package":        pkg,
		"provider_id":    subProv,
		"raw_credential": rawCred,
		"plugin_options": pluginOpts,
	}, &res); err != nil {
		return nil, err
	}
	if ref, ok := res["refreshed_auth"]; ok && ref != nil {
		if raw, mErr := json.Marshal(ref); mErr == nil {
			s.UpdateChannelRefreshedAuth(ch.ID, string(raw))
		}
	}
	return res, nil
}

// RunChannelCheckin executes the real Magpie plugin's `hooks.auth.checkin` (e.g. ZCode / WorkBuddy daily reward).
func (s *Service) RunChannelCheckin(ctx context.Context, channelID string) (map[string]any, error) {
	ch, pkg, subProv, rawCred, pluginOpts, err := s.resolveChannelRuntimeTarget(channelID)
	if err != nil {
		return nil, err
	}
	if !isRealNpmMagpiePlugin(pkg) {
		return map[string]any{
			"supported":  false,
			"channel_id": ch.ID,
			"message":    "内置直连厂商无每日签到钩子",
		}, nil
	}
	var res map[string]any
	if err := s.callPluginHost(ctx, http.MethodPost, "/magpie/checkin", map[string]any{
		"package":        pkg,
		"provider_id":    subProv,
		"raw_credential": rawCred,
		"plugin_options": pluginOpts,
	}, &res); err != nil {
		return nil, err
	}
	if ref, ok := res["refreshed_auth"]; ok && ref != nil {
		if raw, mErr := json.Marshal(ref); mErr == nil {
			s.UpdateChannelRefreshedAuth(ch.ID, string(raw))
		}
	}
	return res, nil
}

// SyncChannelModels executes the real Magpie plugin's `hooks.provider.models` and updates the channel & provider catalog.
func (s *Service) SyncChannelModels(ctx context.Context, channelID string) (map[string]any, error) {
	ch, pkg, subProv, rawCred, pluginOpts, err := s.resolveChannelRuntimeTarget(channelID)
	if err != nil {
		return nil, err
	}
	if !isRealNpmMagpiePlugin(pkg) {
		return map[string]any{
			"supported":  false,
			"channel_id": ch.ID,
			"models":     ch.ModelMappings,
			"message":    "内置直连厂商使用静态配置模型列表",
		}, nil
	}
	var res struct {
		ProviderID    string         `json:"provider_id"`
		BaseURL       string         `json:"base_url"`
		Models        []string       `json:"models"`
		Detailed      map[string]any `json:"detailed"`
		RefreshedAuth any            `json:"refreshed_auth"`
	}
	if err := s.callPluginHost(ctx, http.MethodPost, "/magpie/models", map[string]any{
		"package":        pkg,
		"provider_id":    subProv,
		"raw_credential": rawCred,
		"plugin_options": pluginOpts,
	}, &res); err != nil {
		return nil, err
	}
	if res.RefreshedAuth != nil {
		if raw, mErr := json.Marshal(res.RefreshedAuth); mErr == nil {
			s.UpdateChannelRefreshedAuth(ch.ID, string(raw))
		}
	}
	if len(res.Models) > 0 {
		s.mu.Lock()
		if stored, ok := s.channels[ch.ID]; ok {
			mappings := make(map[string]string, len(res.Models))
			for _, m := range res.Models {
				mappings[m] = m
			}
			stored.ModelMappings = mappings
			if res.BaseURL != "" {
				stored.BaseURL = strings.TrimRight(res.BaseURL, "/")
			}
		}
		if mp, ok := s.mounted[ch.PluginID]; ok {
			mp.Models = res.Models
			if res.BaseURL != "" {
				mp.DefaultBaseURL = strings.TrimRight(res.BaseURL, "/")
			}
		}
		s.persistVaultLocked()
		s.mu.Unlock()
	}
	return map[string]any{
		"supported":   true,
		"channel_id":  ch.ID,
		"provider_id": res.ProviderID,
		"base_url":    res.BaseURL,
		"models":      res.Models,
		"count":       len(res.Models),
	}, nil
}

// DiagnoseUpstreamError translates raw vendor / Magpie plugin HTTP errors into clean, actionable Chinese diagnostics.
func DiagnoseUpstreamError(statusCode int, rawBody string) map[string]any {
	low := strings.ToLower(rawBody)
	var parsed map[string]any
	_ = json.Unmarshal([]byte(rawBody), &parsed)

	codeStr := ""
	vendorMsg := ""
	if parsed != nil {
		if c, ok := parsed["code"]; ok {
			codeStr = fmt.Sprintf("%v", c)
		}
		if m, ok := parsed["msg"].(string); ok && m != "" {
			vendorMsg = m
		}
		if dm, ok := parsed["displayMsg"].(map[string]any); ok {
			if zh, ok := dm["zh"].(string); ok && zh != "" {
				vendorMsg = zh
			}
		}
		if errObj, ok := parsed["error"].(map[string]any); ok {
			if m, ok := errObj["message"].(string); ok && m != "" {
				vendorMsg = m
			}
			if c, ok := errObj["code"]; ok && codeStr == "" {
				codeStr = fmt.Sprintf("%v", c)
			}
		} else if errStr, ok := parsed["error"].(string); ok && errStr != "" {
			vendorMsg = errStr
		}
	}

	switch {
	case strings.Contains(low, "11101") || strings.Contains(low, "non-stream chat request is currently not supported"):
		return map[string]any{
			"code":        "11101",
			"title":       "上游仅接受流式请求（已由 Plugin Host v2.1 自动适配）",
			"detail":      "该供应商接口拒绝非流式 JSON 请求。请确认本地 Plugin Host 已升级至 v2.1（自动强制 stream:true 并聚合返回）。",
			"suggestion":  "重启 Plugin Host 或直接在「智算对话实测台」使用实时流式对话。",
			"action_hint": "retry_stream",
		}
	case strings.Contains(low, "14018") || strings.Contains(low, "credits exhausted") || strings.Contains(low, "额度已用尽") || strings.Contains(low, "insufficient_quota"):
		return map[string]any{
			"code":        "14018",
			"title":       "账号积分或套餐额度已用尽",
			"detail":      "上游提示当前账号没有可用积分套餐（部分平台连 0 费率免费模型也要求有生效套餐）。",
			"suggestion":  "请点击「每日签到」领取免费积分，或切换到其他有额度的账号/模型。",
			"action_hint": "checkin",
		}
	case strings.Contains(low, "11158") || strings.Contains(low, "entitlement") || strings.Contains(low, "no permission"):
		return map[string]any{
			"code":        "11158",
			"title":       "当前账号套餐无权使用该模型",
			"detail":      "该模型需要更高订阅等级（如 Pro/Enterprise 套餐或企业席位）才能调用。",
			"suggestion":  "点击「同步模型」刷新本账号可用模型列表，或切换为 deepseek-v4.1-flash 等免费/标准模型。",
			"action_hint": "sync_models",
		}
	case strings.Contains(low, "11166") || strings.Contains(low, "is offline since") || strings.Contains(low, "not_found_error") || statusCode == 404:
		return map[string]any{
			"code":        "MODEL_OFFLINE",
			"title":       "模型已下线或当前席位未开放该模型",
			"detail":      firstNonEmpty(vendorMsg, "上游返回模型不存在或已下线。"),
			"suggestion":  "请在账号卡片点击「同步模型」获取实时在服模型列表，再选择新模型对话。",
			"action_hint": "sync_models",
		}
	case strings.Contains(low, "11140") || strings.Contains(low, "restricted due to unusual activity") || strings.Contains(low, "账号存在异常行为"):
		return map[string]any{
			"code":        "11140",
			"title":       "上游风控限制了该账号",
			"detail":      "供应商检测到异常调用行为并临时限制了该席位。",
			"suggestion":  "建议在供应商官方客户端申诉，并暂时停用该席位，路由将自动切至健康席位。",
			"action_hint": "relogin",
		}
	case statusCode == 401 || strings.Contains(low, "isn't signed in") || strings.Contains(low, "invalid_api_key") || strings.Contains(low, "refused the refresh token") || strings.Contains(low, "unauthorized") || strings.Contains(low, "token expired"):
		return map[string]any{
			"code":        "AUTH_EXPIRED",
			"title":       "账号凭据无效或 OAuth 登录已过期",
			"detail":      firstNonEmpty(vendorMsg, "上游拒绝了当前凭据（HTTP 401）。"),
			"suggestion":  "请在「供应商与账号池」重新通过真实 Magpie 插件浏览器登录或更新 API Key。",
			"action_hint": "relogin",
		}
	case statusCode == 429 || strings.Contains(low, "rate limit") || strings.Contains(low, "freeusagelimiterror") || strings.Contains(low, "too many requests"):
		return map[string]any{
			"code":        "RATE_LIMITED",
			"title":       "上游触发频控限流（HTTP 429）",
			"detail":      firstNonEmpty(vendorMsg, "当前账号或免费公共池请求过于频繁，需短暂冷却。"),
			"suggestion":  "稍等 5–10 秒后重试，或在账号池中再挂载 1–2 个账号开启 smart/pace 多席位负载均衡。",
			"action_hint": "add_seat",
		}
	case strings.Contains(low, "unapproved channel") || strings.Contains(low, "illegal api invocation"):
		return map[string]any{
			"code":        "PROMPT_FILTERED",
			"title":       "系统提示词触发了上游渠道校验",
			"detail":      "上游拒绝了系统提示词中的特定客户端标识（如 Claude Code / Codex 标识）。",
			"suggestion":  "请在插件开关中保持「隐去 DeepSeek Harness 名字」开启，或精简自定义 System Prompt 后重试。",
			"action_hint": "retry",
		}
	default:
		return map[string]any{
			"code":        firstNonEmpty(codeStr, fmt.Sprintf("HTTP_%d", statusCode)),
			"title":       fmt.Sprintf("上游接口返回异常（HTTP %d）", statusCode),
			"detail":      firstNonEmpty(vendorMsg, truncateText(rawBody, 220)),
			"suggestion":  "请检查网络连通性、独立代理配置，或展开下方原始响应排查详情。",
			"action_hint": "retry",
		}
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func truncateText(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

func (s *Service) invokeChannelHTTP(ctx context.Context, ch *Channel, pkg, subProv, rawCred string, pluginOpts map[string]any, model string, messages []map[string]any, maxTokens int, temperature *float64, stream bool) (*http.Response, string, string, bool, error) {
	reqBody := map[string]any{
		"model":      model,
		"messages":   messages,
		"max_tokens": maxTokens,
		"stream":     stream,
	}
	if temperature != nil {
		reqBody["temperature"] = *temperature
	}
	if ch.WireProtocol == seams.WireAnthropic && !(ch.DriverID == "magpie_bridge" && isRealNpmMagpiePlugin(pkg)) {
		// Native Anthropic direct call (extract system message if present)
		var sysParts []string
		var anthMsgs []map[string]any
		for _, m := range messages {
			role, _ := m["role"].(string)
			content, _ := m["content"].(string)
			if role == "system" {
				if strings.TrimSpace(content) != "" {
					sysParts = append(sysParts, content)
				}
				continue
			}
			anthMsgs = append(anthMsgs, map[string]any{"role": role, "content": content})
		}
		if len(anthMsgs) == 0 {
			anthMsgs = []map[string]any{{"role": "user", "content": "Hello"}}
		}
		reqBody = map[string]any{
			"model":      model,
			"max_tokens": maxTokens,
			"messages":   anthMsgs,
			"stream":     stream,
		}
		if len(sysParts) > 0 {
			reqBody["system"] = strings.Join(sysParts, "\n\n")
		}
		if temperature != nil {
			reqBody["temperature"] = *temperature
		}
	}

	resolvedURL := ch.BaseURL
	dialect := string(ch.WireProtocol)
	translated := false

	// PRIORITY 1: Route directly through OwlayAI's Built-In Embedded Official Magpie Core (`127.0.0.1:3426`)
	// whenever the embedded core is healthy and serves `<sub_provider>/<model>`!
	s.mu.RLock()
	mc := s.magpieCore
	s.mu.RUnlock()
	if mc != nil && mc.IsHealthy() && subProv != "" {
		embeddedModelID := subProv + "/" + model
		if mc.HasModel(embeddedModelID) {
			mcBody := map[string]any{
				"model":      embeddedModelID,
				"messages":   messages,
				"max_tokens": maxTokens,
				"stream":     stream,
			}
			if temperature != nil {
				mcBody["temperature"] = *temperature
			}
			rawBytes, _ := json.Marshal(mcBody)
			ep := strings.TrimRight(mc.Endpoint(), "/") + "/v1/chat/completions"
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(rawBytes))
			if err != nil {
				return nil, ep, "embedded_magpie_core", false, err
			}
			req.Header.Set("Content-Type", "application/json")
			gwKey := mc.GatewayKey()
			if gwKey == "" {
				gwKey = "magpie"
			}
			req.Header.Set("Authorization", "Bearer "+gwKey)
			httpResp, err := (&http.Client{Timeout: 0}).Do(req)
			return httpResp, fmt.Sprintf("embedded-magpie://%s (%s)", strings.TrimPrefix(ep, "http://"), embeddedModelID), "embedded_magpie_core", false, err
		}
	}

	if ch.DriverID == "magpie_bridge" && isRealNpmMagpiePlugin(pkg) {
		s.mu.RLock()
		hostURL := s.pluginHostURL
		hostTok := s.pluginHostToken
		s.mu.RUnlock()
		if hostURL == "" {
			hostURL = "http://127.0.0.1:9090"
		}
		envRaw, _ := json.Marshal(map[string]any{
			"request_id":     "play_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10],
			"plugin_id":      ch.PluginID,
			"plugin_package": pkg,
			"provider_id":    subProv,
			"model":          model,
			"wire":           "openai_chat", // Playground speaks standard OpenAI Chat; plugin-host auto-translates to model's native dialect!
			"base_url":       ch.BaseURL,
			"plugin_options": pluginOpts,
			"credentials": map[string]string{
				"api_key": rawCred,
				"raw":     rawCred,
			},
			"body": reqBody,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, hostURL+"/magpie/invoke", bytes.NewReader(envRaw))
		if err != nil {
			return nil, resolvedURL, dialect, translated, err
		}
		req.Header.Set("Content-Type", "application/json")
		if hostTok != "" {
			req.Header.Set("X-Plugin-Host-Token", hostTok)
		}
		httpResp, err := (&http.Client{Timeout: 0}).Do(req)
		if err != nil {
			return nil, resolvedURL, dialect, translated, err
		}
		if u := httpResp.Header.Get("X-Owlay-Magpie-Resolved-URL"); u != "" {
			resolvedURL = u
		}
		if d := httpResp.Header.Get("X-Owlay-Magpie-Dialect"); d != "" {
			dialect = d
		}
		if httpResp.Header.Get("X-Owlay-Magpie-Translated") == "1" {
			translated = true
		}
		if b64 := httpResp.Header.Get("X-Owlay-Refreshed-Auth"); b64 != "" {
			if decoded, decErr := base64.StdEncoding.DecodeString(b64); decErr == nil && len(decoded) > 0 {
				go s.UpdateChannelRefreshedAuth(ch.ID, string(decoded))
			}
		}
		return httpResp, resolvedURL, dialect, translated, nil
	}

	endpoint := strings.TrimRight(ch.BaseURL, "/")
	if ch.WireProtocol == seams.WireAnthropic {
		if strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/messages"
		} else {
			endpoint += "/v1/messages"
		}
	} else {
		if strings.HasSuffix(endpoint, "/v1") || strings.HasSuffix(endpoint, "/v2") || strings.HasSuffix(endpoint, "/v3") || strings.HasSuffix(endpoint, "/v4") {
			endpoint += "/chat/completions"
		} else {
			endpoint += "/v1/chat/completions"
		}
	}
	resolvedURL = endpoint
	rawBytes, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBytes))
	if err != nil {
		return nil, resolvedURL, dialect, translated, err
	}
	req.Header.Set("Content-Type", "application/json")
	if rawCred != "" {
		if ch.WireProtocol == seams.WireAnthropic {
			req.Header.Set("x-api-key", rawCred)
			req.Header.Set("anthropic-version", "2023-06-01")
		} else {
			req.Header.Set("Authorization", "Bearer "+rawCred)
		}
	}
	httpResp, err := (&http.Client{Timeout: 0}).Do(req)
	return httpResp, resolvedURL, dialect, translated, err
}

// TestChannelInference executes a real live single-turn chat completion directly through this channel's
// exact driver (real Magpie plugin-host v2.1 with automatic stream:true + SSE aggregation & dialect translation).
func (s *Service) TestChannelInference(ctx context.Context, channelID, model, prompt string) (map[string]any, error) {
	ch, pkg, subProv, rawCred, pluginOpts, err := s.resolveChannelRuntimeTarget(channelID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(prompt) == "" {
		prompt = "请用一句话回复：OwlayAI 猫头鹰智算中心连接正常。"
	}
	chosenModel := strings.TrimSpace(model)
	if chosenModel == "" {
		for k := range ch.ModelMappings {
			if k != "" && k != "*" {
				chosenModel = k
				break
			}
		}
	}
	if chosenModel == "" {
		chosenModel = "deepseek-v4.1-flash-free"
	}

	messages := []map[string]any{{"role": "user", "content": prompt}}
	start := time.Now()
	reqCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	httpResp, resolvedURL, dialect, translated, err := s.invokeChannelHTTP(
		reqCtx, ch, pkg, subProv, rawCred, pluginOpts, chosenModel, messages, 256, nil, false,
	)
	if err != nil {
		return map[string]any{
			"ok":         false,
			"channel_id": ch.ID,
			"model":      chosenModel,
			"driver":     ch.DriverID,
			"latency_ms": time.Since(start).Milliseconds(),
			"error":      err.Error(),
			"diagnosis":  DiagnoseUpstreamError(502, err.Error()),
		}, nil
	}
	defer httpResp.Body.Close()

	latency := time.Since(start).Milliseconds()
	bodyBytes, _ := io.ReadAll(io.LimitReader(httpResp.Body, 512*1024))
	bodyText := string(bodyBytes)

	replyText := ""
	reasoningText := ""
	var usageObj any
	var parsed map[string]any
	if json.Unmarshal(bodyBytes, &parsed) == nil {
		if u, ok := parsed["usage"]; ok {
			usageObj = u
		}
		if choices, ok := parsed["choices"].([]any); ok && len(choices) > 0 {
			if c0, ok := choices[0].(map[string]any); ok {
				if msg, ok := c0["message"].(map[string]any); ok {
					if content, ok := msg["content"].(string); ok {
						replyText = content
					}
					if rc, ok := msg["reasoning_content"].(string); ok {
						reasoningText = rc
					}
				}
			}
		} else if contentArr, ok := parsed["content"].([]any); ok {
			for _, item := range contentArr {
				if m, ok := item.(map[string]any); ok {
					if t, ok := m["text"].(string); ok {
						replyText += t
					}
					if th, ok := m["thinking"].(string); ok {
						reasoningText += th
					}
				}
			}
		}
	}

	isOK := httpResp.StatusCode >= 200 && httpResp.StatusCode < 300
	result := map[string]any{
		"ok":             isOK,
		"status_code":    httpResp.StatusCode,
		"channel_id":     ch.ID,
		"channel_name":   ch.Name,
		"plugin":         pkg,
		"model":          chosenModel,
		"driver":         ch.DriverID,
		"dialect":        dialect,
		"translated":     translated,
		"resolved_url":   resolvedURL,
		"latency_ms":     latency,
		"reply_text":     replyText,
		"reasoning_text": reasoningText,
		"usage":          usageObj,
		"raw_body":       bodyText,
	}
	if !isOK {
		result["diagnosis"] = DiagnoseUpstreamError(httpResp.StatusCode, bodyText)
	}
	return result, nil
}

// PlaygroundMessage is a single chat turn sent by the OwlayAI Live Chat Playground.
type PlaygroundMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// StreamChannelInference streams live SSE tokens (`meta`, `delta`, `reasoning`, `done`, `error`)
// from any real Magpie plugin or native channel directly to the OwlayAI Live Chat Playground!
func (s *Service) StreamChannelInference(ctx context.Context, w http.ResponseWriter, channelID, model, systemPrompt string, history []PlaygroundMessage, maxTokens int, temperature *float64) {
	flusher, _ := w.(http.Flusher)
	writeSSE := func(event string, payload any) {
		raw, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
		if flusher != nil {
			flusher.Flush()
		}
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, pkg, subProv, rawCred, pluginOpts, err := s.resolveChannelRuntimeTarget(channelID)
	if err != nil {
		writeSSE("error", map[string]any{"diagnosis": DiagnoseUpstreamError(404, err.Error()), "raw_body": err.Error()})
		return
	}
	chosenModel := strings.TrimSpace(model)
	if chosenModel == "" {
		for k := range ch.ModelMappings {
			if k != "" && k != "*" {
				chosenModel = k
				break
			}
		}
	}
	if maxTokens <= 0 {
		maxTokens = 2048
	}

	msgs := make([]map[string]any, 0, len(history)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": systemPrompt})
	}
	for _, m := range history {
		role := m.Role
		if role != "assistant" && role != "system" {
			role = "user"
		}
		msgs = append(msgs, map[string]any{"role": role, "content": m.Content})
	}
	if len(msgs) == 0 {
		msgs = append(msgs, map[string]any{"role": "user", "content": "你好，请自我介绍。"})
	}

	start := time.Now()
	reqCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()

	httpResp, resolvedURL, dialect, translated, err := s.invokeChannelHTTP(
		reqCtx, ch, pkg, subProv, rawCred, pluginOpts, chosenModel, msgs, maxTokens, temperature, true,
	)
	if err != nil {
		writeSSE("error", map[string]any{
			"status_code": 502,
			"latency_ms":  time.Since(start).Milliseconds(),
			"diagnosis":   DiagnoseUpstreamError(502, err.Error()),
			"raw_body":    err.Error(),
		})
		return
	}
	defer httpResp.Body.Close()

	writeSSE("meta", map[string]any{
		"channel_id":   ch.ID,
		"channel_name": ch.Name,
		"provider":     ch.ProviderName,
		"plugin":       pkg,
		"model":        chosenModel,
		"dialect":      dialect,
		"translated":   translated,
		"resolved_url": resolvedURL,
	})

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		errBytes, _ := io.ReadAll(io.LimitReader(httpResp.Body, 256*1024))
		rawErr := string(errBytes)
		writeSSE("error", map[string]any{
			"status_code": httpResp.StatusCode,
			"latency_ms":  time.Since(start).Milliseconds(),
			"diagnosis":   DiagnoseUpstreamError(httpResp.StatusCode, rawErr),
			"raw_body":    rawErr,
		})
		return
	}

	var ttftMs int64
	var usageObj map[string]any
	scanner := bufio.NewScanner(httpResp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if dataStr == "" || dataStr == "[DONE]" {
			continue
		}
		var ev map[string]any
		if json.Unmarshal([]byte(dataStr), &ev) != nil {
			continue
		}
		if errField, hasErr := ev["error"]; hasErr && errField != nil {
			errRaw, _ := json.Marshal(ev)
			writeSSE("error", map[string]any{
				"status_code": 502,
				"latency_ms":  time.Since(start).Milliseconds(),
				"diagnosis":   DiagnoseUpstreamError(502, string(errRaw)),
				"raw_body":    string(errRaw),
			})
			return
		}
		if u, ok := ev["usage"].(map[string]any); ok {
			usageObj = u
		}
		// Standard OpenAI Chat SSE chunk
		if choices, ok := ev["choices"].([]any); ok && len(choices) > 0 {
			if c0, ok := choices[0].(map[string]any); ok {
				if delta, ok := c0["delta"].(map[string]any); ok {
					if rc, ok := delta["reasoning_content"].(string); ok && rc != "" {
						if ttftMs == 0 {
							ttftMs = time.Since(start).Milliseconds()
						}
						writeSSE("reasoning", map[string]any{"text": rc, "ttft_ms": ttftMs})
					} else if r2, ok := delta["reasoning"].(string); ok && r2 != "" {
						if ttftMs == 0 {
							ttftMs = time.Since(start).Milliseconds()
						}
						writeSSE("reasoning", map[string]any{"text": r2, "ttft_ms": ttftMs})
					}
					if txt, ok := delta["content"].(string); ok && txt != "" {
						if ttftMs == 0 {
							ttftMs = time.Since(start).Milliseconds()
						}
						writeSSE("delta", map[string]any{"text": txt, "ttft_ms": ttftMs})
					}
				}
			}
			continue
		}
		// Direct Anthropic SSE chunk (for native_http Anthropic channels)
		if evType, _ := ev["type"].(string); evType == "content_block_delta" {
			if delta, ok := ev["delta"].(map[string]any); ok {
				if t, ok := delta["text"].(string); ok && t != "" {
					if ttftMs == 0 {
						ttftMs = time.Since(start).Milliseconds()
					}
					writeSSE("delta", map[string]any{"text": t, "ttft_ms": ttftMs})
				}
				if th, ok := delta["thinking"].(string); ok && th != "" {
					if ttftMs == 0 {
						ttftMs = time.Since(start).Milliseconds()
					}
					writeSSE("reasoning", map[string]any{"text": th, "ttft_ms": ttftMs})
				}
			}
		}
	}

	writeSSE("done", map[string]any{
		"ttft_ms":      ttftMs,
		"total_ms":     time.Since(start).Milliseconds(),
		"usage":        usageObj,
		"resolved_url": resolvedURL,
		"dialect":      dialect,
		"translated":   translated,
	})
}
