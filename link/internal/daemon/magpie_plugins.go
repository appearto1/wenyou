package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/seams"
	"mtsec/link/internal/store"
)

// CloudMarketplaceItem mirrors the OwlayAI Cloud Relay's Magpie plugin library item.
// Link ALWAYS fetches its Magpie plugin list strictly from OUR Cloud Relay Station
// (`/api/v1/plugins/link-marketplace`), never bypassing our Cloud Registry & Kill-Switch.
type CloudMarketplaceItem struct {
	ID              string             `json:"id"`
	Package         string             `json:"package"`
	Name            string             `json:"name"`
	Category        string             `json:"category"` // "provider" | "official_vendor" | "middleware" | "agent" | "tools" | "page"
	Community       bool               `json:"community"`
	Source          string             `json:"source"`
	RepoURL         string             `json:"repo_url"`
	Icon            string             `json:"icon,omitempty"`
	IconSlug        string             `json:"icon_slug,omitempty"`
	Version         string             `json:"version"`
	Author          string             `json:"author"`
	Description     string             `json:"description"`
	DescriptionZH   string             `json:"description_zh"`
	DefaultBaseURL  string             `json:"default_base_url"`
	DefaultWire     seams.WireProtocol `json:"default_wire"`
	DefaultDriver   string             `json:"default_driver"`
	Providers       []string           `json:"providers,omitempty"`
	Models          []string           `json:"models"`
	TargetScope     string             `json:"target_scope"`
	Sharable        bool               `json:"sharable"`
	AuthMode        string             `json:"auth_mode"` // "oauth" | "api_key" | "local" | "middleware"
	ImportedToCloud bool               `json:"imported_to_cloud"`
	UsersCount      int                `json:"users_count"`
	LikesCount      int                `json:"likes_count"`
}

type CloudMarketplaceStats struct {
	Total          int            `json:"total"`
	CommunityCount int            `json:"community_count"`
	ImportedCount  int            `json:"imported_count"`
	ByCategory     map[string]int `json:"by_category"`
	Source         string         `json:"source"`
	SyncedAt       time.Time      `json:"synced_at"`
}

type CloudMarketplaceResponse struct {
	PublicKey string                 `json:"public_key"`
	KillList  []string               `json:"kill_list"`
	Stats     CloudMarketplaceStats  `json:"stats"`
	Plugins   []CloudMarketplaceItem `json:"plugins"`
}

// PluginHostHealth summarizes the live state of OwlayAI's local Magpie Plugin Host v2.1 runtime (:9090).
type PluginHostHealth struct {
	Healthy        bool   `json:"healthy"`
	URL            string `json:"url"`
	Runtime        string `json:"runtime"`
	NodeVersion    string `json:"node_version"`
	InstalledCount int    `json:"installed_magpie_count"`
	LatencyMs      int64  `json:"latency_ms"`
	Error          string `json:"error,omitempty"`
}

// MagpieInspectResult matches plugin-host's POST /magpie/inspect schema.
type MagpieAuthPrompt struct {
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

type MagpieOptionDef struct {
	Key           string `json:"key"`
	Label         string `json:"label"`
	LabelEN       string `json:"label_en,omitempty"`
	Description   string `json:"description"`
	DescriptionEN string `json:"description_en,omitempty"`
	Default       bool   `json:"default"`
	FiltersModels bool   `json:"filters_models"`
}

type MagpieAuthMethod struct {
	Index        int                `json:"index"`
	Type         string             `json:"type"` // "oauth" | "api"
	Label        string             `json:"label"`
	Placeholder  string             `json:"placeholder,omitempty"`
	Prompts      []MagpieAuthPrompt `json:"prompts,omitempty"`
	HasAuthorize bool               `json:"has_authorize"`
}

type MagpieProviderInfo struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	BaseURL      string             `json:"base_url"`
	Models       []string           `json:"models"`
	Capabilities map[string]bool    `json:"capabilities,omitempty"`
	Options      []MagpieOptionDef  `json:"options,omitempty"`
	Methods      []MagpieAuthMethod `json:"methods"`
}

type MagpieInspectResult struct {
	PluginID  string               `json:"plugin_id,omitempty"`
	Package   string               `json:"package"`
	Version   string               `json:"version"`
	IsBuiltin bool                 `json:"is_builtin,omitempty"`
	Providers []MagpieProviderInfo `json:"providers"`
}

type MagpieAuthStartInput struct {
	PluginID      string            `json:"plugin_id"`
	ProviderID    string            `json:"provider_id"`
	MethodIndex   int               `json:"method_index"`
	Inputs        map[string]string `json:"inputs"`
	AccountLabel  string            `json:"account_label"`
	APIKey        string            `json:"api_key,omitempty"`        // used for builtin API-key presets or api method
	BaseURL       string            `json:"base_url,omitempty"`       // optional override for builtin presets
	QuotaTotal    int64             `json:"quota_total,omitempty"`    // optional initial token quota budget
	PluginOptions map[string]any    `json:"plugin_options,omitempty"` // optional Magpie plugin toggles
}

type MagpieAuthSession struct {
	SessionID    string             `json:"session_id"`
	Status       string             `json:"status"` // "pending" | "authorized" | "failed" | "expired"
	Mode         string             `json:"mode"`   // "auto" | "code" | "instant"
	URL          string             `json:"url,omitempty"`
	Instructions string             `json:"instructions,omitempty"`
	ProviderID   string             `json:"provider_id,omitempty"`
	ProviderName string             `json:"provider_name,omitempty"`
	Error        string             `json:"error,omitempty"`
	Account      *store.AccountSlot `json:"account,omitempty"`
}

type linkPluginAuthMeta struct {
	PluginID      string
	PluginName    string
	Package       string
	SubProvider   string
	AccountLabel  string
	DefaultWire   seams.WireProtocol
	DefaultBase   string
	QuotaTotal    int64
	PluginOptions map[string]any
	CompletedID   string
}

type linkPluginHostCred struct {
	Type     string         `json:"type"`
	Access   string         `json:"access"`
	Refresh  string         `json:"refresh"`
	Expires  int64          `json:"expires"`
	Identity string         `json:"identity"`
	Raw      map[string]any `json:"raw"`
}

type linkPluginHostAuthResp struct {
	Found        bool                `json:"found,omitempty"`
	SessionID    string              `json:"session_id"`
	Package      string              `json:"package"`
	ProviderID   string              `json:"provider_id"`
	ProviderName string              `json:"provider_name"`
	BaseURL      string              `json:"base_url"`
	Mode         string              `json:"mode"`   // "auto" | "code" | "instant"
	Status       string              `json:"status"` // "pending" | "success" | "failed" | "expired"
	URL          string              `json:"url"`
	Instructions string              `json:"instructions"`
	Error        string              `json:"error,omitempty"`
	Credential   *linkPluginHostCred `json:"credential,omitempty"`
	Models       []string            `json:"models,omitempty"`
}

func isRealNpmPackage(pkg string) bool {
	p := strings.TrimSpace(pkg)
	return p != "" && !strings.HasPrefix(p, "magpie-builtin/")
}

func (d *Daemon) effectivePluginHostURL() string {
	if u := strings.TrimSpace(d.PluginHostURL); u != "" {
		return strings.TrimRight(u, "/")
	}
	if u := strings.TrimSpace(d.Store.Snapshot().PluginHostURL); u != "" {
		return strings.TrimRight(u, "/")
	}
	return "http://127.0.0.1:9090"
}

func (d *Daemon) SetPluginHostURL(u string) {
	u = strings.TrimRight(strings.TrimSpace(u), "/")
	if u == "" {
		u = "http://127.0.0.1:9090"
	}
	d.PluginHostURL = u
	if d.magpieDriver != nil {
		d.magpieDriver.HostURL = u
	}
	_ = d.Store.Update(func(s *store.State) error {
		s.PluginHostURL = u
		return nil
	})
}

func (d *Daemon) callPluginHost(ctx context.Context, method, path string, body any, out any) error {
	hostURL := d.effectivePluginHostURL()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, hostURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if d.PluginHostToken != "" {
		req.Header.Set("X-Plugin-Host-Token", d.PluginHostToken)
	}
	resp, err := (&http.Client{Timeout: 45 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("无法连接本地 Magpie 插件宿主 (%s)，请确认 plugin-host 已运行：%w", hostURL, err)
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

// CheckPluginHostHealth probes the local Node Magpie Plugin Host v2.1 runtime.
func (d *Daemon) CheckPluginHostHealth(ctx context.Context) PluginHostHealth {
	hostURL := d.effectivePluginHostURL()
	start := time.Now()
	var raw struct {
		Status         string `json:"status"`
		Runtime        string `json:"runtime"`
		NodeVersion    string `json:"node_version"`
		InstalledCount int    `json:"installed_magpie_count"`
	}
	if err := d.callPluginHost(ctx, http.MethodGet, "/health", nil, &raw); err != nil {
		return PluginHostHealth{
			Healthy:   false,
			URL:       hostURL,
			LatencyMs: time.Since(start).Milliseconds(),
			Error:     err.Error(),
		}
	}
	return PluginHostHealth{
		Healthy:        raw.Status == "ok",
		URL:            hostURL,
		Runtime:        raw.Runtime,
		NodeVersion:    raw.NodeVersion,
		InstalledCount: raw.InstalledCount,
		LatencyMs:      time.Since(start).Milliseconds(),
	}
}

// FetchCloudMagpieMarketplace fetches the full Cloud-managed Magpie plugin library strictly from OUR Cloud Relay Station.
func (d *Daemon) FetchCloudMagpieMarketplace(ctx context.Context, refresh bool) (CloudMarketplaceResponse, error) {
	st := d.Store.Snapshot()
	cloudURL := strings.TrimRight(strings.TrimSpace(st.CloudURL), "/")
	if cloudURL == "" {
		cloudURL = "http://127.0.0.1:8080"
	}
	endpoint := cloudURL + "/api/v1/plugins/link-marketplace"
	if refresh {
		endpoint += "?refresh=1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return CloudMarketplaceResponse{}, err
	}
	resp, err := (&http.Client{Timeout: 25 * time.Second}).Do(req)
	if err != nil {
		return CloudMarketplaceResponse{}, fmt.Errorf("无法连接 OwlayAI 云端插件库 (%s)：%w", cloudURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return CloudMarketplaceResponse{}, fmt.Errorf("云端插件库返回异常 (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out CloudMarketplaceResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return CloudMarketplaceResponse{}, err
	}

	// Sync Cloud public key and apply Cloud Kill-Switch to local installed plugins.
	_ = d.Store.Update(func(s *store.State) error {
		if out.PublicKey != "" {
			s.CloudPublicKey = out.PublicKey
		}
		s.CloudKillList = out.KillList
		killMap := make(map[string]bool, len(out.KillList))
		for _, k := range out.KillList {
			killMap[k] = true
		}
		for i := range s.InstalledPlugins {
			if killMap[s.InstalledPlugins[i].ID] || (s.InstalledPlugins[i].Package != "" && killMap[s.InstalledPlugins[i].Package]) {
				s.InstalledPlugins[i].Killed = true
			}
		}
		return nil
	})
	return out, nil
}

// InstallCloudMagpiePlugin installs a Cloud-curated Magpie plugin into Link AND pre-loads its real npm package
// in plugin-host so it is immediately ready for subscription account login and live inference!
func (d *Daemon) InstallCloudMagpiePlugin(ctx context.Context, item CloudMarketplaceItem) (seams.PluginManifest, *MagpieInspectResult, error) {
	st := d.Store.Snapshot()
	if st.EnterpriseLock {
		return seams.PluginManifest{}, nil, errors.New("企业合规锁已开启，禁止本机安装第三方插件")
	}
	if slices.Contains(st.CloudKillList, item.ID) || (item.Package != "" && slices.Contains(st.CloudKillList, item.Package)) {
		return seams.PluginManifest{}, nil, errors.New("该插件已被云端安全策略熔断 (Kill-Switch)")
	}
	if strings.TrimSpace(item.ID) == "" {
		return seams.PluginManifest{}, nil, errors.New("无效的插件 ID")
	}

	var inspected *MagpieInspectResult
	models := slices.Clone(item.Models)
	providers := slices.Clone(item.Providers)
	baseURL := strings.TrimRight(strings.TrimSpace(item.DefaultBaseURL), "/")
	version := item.Version
	authMode := item.AuthMode
	if authMode == "" {
		authMode = "api_key"
	}

	// For real npm Magpie plugins, actually download & inspect them in plugin-host right now!
	if isRealNpmPackage(item.Package) {
		var res MagpieInspectResult
		if err := d.callPluginHost(ctx, http.MethodPost, "/magpie/inspect", map[string]any{
			"package": item.Package,
			"force":   false,
		}, &res); err != nil {
			return seams.PluginManifest{}, nil, fmt.Errorf("安装 Magpie 插件 %s 失败：%w", item.Name, err)
		}
		res.PluginID = item.ID
		inspected = &res
		if res.Version != "" {
			version = res.Version
		}
		if len(res.Providers) > 0 {
			providers = make([]string, 0, len(res.Providers))
			seenModels := make(map[string]bool)
			var mergedModels []string
			hasOAuth := false
			for _, p := range res.Providers {
				if p.ID != "" {
					providers = append(providers, p.ID)
				}
				if baseURL == "" && p.BaseURL != "" {
					baseURL = strings.TrimRight(p.BaseURL, "/")
				}
				for _, m := range p.Models {
					if m != "" && !seenModels[m] {
						seenModels[m] = true
						mergedModels = append(mergedModels, m)
					}
				}
				for _, meth := range p.Methods {
					if meth.Type == "oauth" {
						hasOAuth = true
					}
				}
			}
			if len(mergedModels) > 0 {
				models = mergedModels
			}
			if hasOAuth {
				authMode = "oauth"
			}
		}
	}

	desc := strings.TrimSpace(item.DescriptionZH)
	if desc == "" {
		desc = strings.TrimSpace(item.Description)
	}
	wire := item.DefaultWire
	if wire == "" {
		wire = seams.WireOpenAIChat
	}
	drv := item.DefaultDriver
	if isRealNpmPackage(item.Package) {
		drv = "magpie_bridge"
	} else if drv == "" {
		drv = "native_http"
	}
	kind := "provider"
	if item.Category == "middleware" || item.Category == "privacy" {
		kind = "middleware"
	}

	manifest := seams.PluginManifest{
		ID:             item.ID,
		Package:        item.Package,
		Name:           item.Name,
		Version:        version,
		Description:    desc,
		Author:         item.Author,
		Kind:           kind,
		Category:       item.Category,
		AuthMode:       authMode,
		TargetScope:    item.TargetScope,
		Sharable:       item.Sharable,
		Providers:      providers,
		DefaultBaseURL: baseURL,
		DefaultWire:    wire,
		DefaultDriver:  drv,
		Icon:           item.Icon,
		Models:         models,
		Trust:          seams.TrustCloudSigned,
		PublishedAt:    time.Now().UTC(),
	}

	err := d.Store.Update(func(s *store.State) error {
		for i := range s.InstalledPlugins {
			if s.InstalledPlugins[i].ID == manifest.ID {
				s.InstalledPlugins[i] = manifest
				return nil
			}
		}
		s.InstalledPlugins = append(s.InstalledPlugins, manifest)
		return nil
	})
	return manifest, inspected, err
}

func (d *Daemon) UninstallInstalledPlugin(pluginID string) error {
	return d.Store.Update(func(s *store.State) error {
		next := make([]seams.PluginManifest, 0, len(s.InstalledPlugins))
		for _, p := range s.InstalledPlugins {
			if p.ID != pluginID {
				next = append(next, p)
			}
		}
		s.InstalledPlugins = next
		return nil
	})
}

func (d *Daemon) findInstalledPlugin(pluginID string) (seams.PluginManifest, bool) {
	for _, p := range d.Store.Snapshot().InstalledPlugins {
		if p.ID == pluginID {
			return p, true
		}
	}
	return seams.PluginManifest{}, false
}

// InspectInstalledPlugin queries plugin-host for an installed Magpie plugin's exact sub-providers,
// auth methods (OAuth / Device Code / Code Paste / API Key), prompts, and plugin options.
// Builtin official vendor plugins synthesize a clean API-key login descriptor so EVERY installed plugin works seamlessly!
func (d *Daemon) InspectInstalledPlugin(ctx context.Context, pluginID string, force bool) (*MagpieInspectResult, error) {
	pl, ok := d.findInstalledPlugin(pluginID)
	if !ok {
		return nil, fmt.Errorf("插件 %s 尚未安装", pluginID)
	}
	if pl.Killed {
		return nil, errors.New("该插件已被云端安全熔断 (Kill-Switch)，无法使用")
	}

	// Builtin preset or Ed25519 manifest without an npm Magpie package → clean API Key provider flow!
	if !isRealNpmPackage(pl.Package) {
		subID := pl.ID
		if len(pl.Providers) > 0 && pl.Providers[0] != "" {
			subID = pl.Providers[0]
		}
		return &MagpieInspectResult{
			PluginID:  pl.ID,
			Package:   pl.Package,
			Version:   pl.Version,
			IsBuiltin: true,
			Providers: []MagpieProviderInfo{{
				ID:      subID,
				Name:    pl.Name,
				BaseURL: pl.DefaultBaseURL,
				Models:  pl.Models,
				Methods: []MagpieAuthMethod{{
					Index:       0,
					Type:        "api",
					Label:       "API Key / Token 直连登录",
					Placeholder: "sk-...",
				}},
			}},
		}, nil
	}

	var res MagpieInspectResult
	if err := d.callPluginHost(ctx, http.MethodPost, "/magpie/inspect", map[string]any{
		"package": pl.Package,
		"force":   force,
	}, &res); err != nil {
		return nil, err
	}
	res.PluginID = pl.ID

	// Refresh cached models / providers / base_url on the installed manifest.
	if len(res.Providers) > 0 {
		_ = d.Store.Update(func(s *store.State) error {
			for i := range s.InstalledPlugins {
				if s.InstalledPlugins[i].ID == pl.ID {
					var provs, mdls []string
					seen := map[string]bool{}
					for _, pr := range res.Providers {
						if pr.ID != "" {
							provs = append(provs, pr.ID)
						}
						if s.InstalledPlugins[i].DefaultBaseURL == "" && pr.BaseURL != "" {
							s.InstalledPlugins[i].DefaultBaseURL = strings.TrimRight(pr.BaseURL, "/")
						}
						for _, m := range pr.Models {
							if m != "" && !seen[m] {
								seen[m] = true
								mdls = append(mdls, m)
							}
						}
					}
					if len(provs) > 0 {
						s.InstalledPlugins[i].Providers = provs
					}
					if len(mdls) > 0 {
						s.InstalledPlugins[i].Models = mdls
					}
					break
				}
			}
			return nil
		})
	}
	return &res, nil
}

// StartPluginAccountAuth launches a real Magpie plugin login flow (OAuth / Device Code / Code Paste / API Key)
// and creates a unified AccountSlot inside Link's Multi-Account Quota Pool upon authorization!
func (d *Daemon) StartPluginAccountAuth(ctx context.Context, in MagpieAuthStartInput) (*MagpieAuthSession, error) {
	pl, ok := d.findInstalledPlugin(in.PluginID)
	if !ok {
		return nil, errors.New("所选插件尚未安装，请先在插件库安装")
	}
	if pl.Killed {
		return nil, errors.New("该插件已被云端安全熔断 (Kill-Switch)")
	}

	// Path A: Builtin vendor plugin (direct API Key login)
	if !isRealNpmPackage(pl.Package) {
		apiKey := strings.TrimSpace(in.APIKey)
		if apiKey == "" && in.Inputs != nil {
			for _, k := range []string{"api_key", "key", "token"} {
				if v := strings.TrimSpace(in.Inputs[k]); v != "" {
					apiKey = v
					break
				}
			}
		}
		if apiKey == "" {
			return nil, errors.New("请输入该插件的 API Key / Token")
		}
		baseURL := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
		if baseURL == "" {
			baseURL = strings.TrimRight(strings.TrimSpace(pl.DefaultBaseURL), "/")
		}
		if baseURL == "" {
			return nil, errors.New("请填写上游 Base URL")
		}
		label := strings.TrimSpace(in.AccountLabel)
		if label == "" {
			label = pl.Name + " 账号"
		}
		quotaTotal := in.QuotaTotal
		if quotaTotal <= 0 {
			quotaTotal = 2_000_000
		}
		wire := pl.DefaultWire
		if wire == "" {
			wire = seams.WireOpenAIChat
		}
		models := pl.Models
		if len(models) == 0 {
			models = []string{"*"}
		}
		slot, err := d.AddProviderAccount(store.AccountSlot{
			Kind:                 store.AccountMagpiePlugin,
			Label:                label,
			Tier:                 "Plugin",
			ProviderName:         pl.Name,
			DriverID:             "native_http",
			PluginID:             pl.ID,
			PluginPackage:        pl.Package,
			SubProvider:          in.ProviderID,
			AuthType:             "api_key",
			BaseURL:              baseURL,
			Token:                apiKey,
			WireProtocol:         wire,
			Models:               models,
			QuotaTotalTokens:     quotaTotal,
			QuotaRemainingTokens: quotaTotal,
		})
		if err != nil {
			return nil, err
		}
		return &MagpieAuthSession{
			SessionID:    "instant-" + slot.ID,
			Status:       "authorized",
			Mode:         "instant",
			ProviderID:   in.ProviderID,
			ProviderName: pl.Name,
			Account:      &slot,
		}, nil
	}

	// Path B: Real npm Magpie Community Plugin -> call plugin-host /magpie/auth/start!
	inputs := make(map[string]string, len(in.Inputs)+1)
	for k, v := range in.Inputs {
		inputs[k] = v
	}
	if strings.TrimSpace(in.APIKey) != "" {
		if _, exists := inputs["key"]; !exists {
			inputs["key"] = strings.TrimSpace(in.APIKey)
		}
		if _, exists := inputs["apiKey"]; !exists {
			inputs["apiKey"] = strings.TrimSpace(in.APIKey)
		}
	}

	var phResp linkPluginHostAuthResp
	if err := d.callPluginHost(ctx, http.MethodPost, "/magpie/auth/start", map[string]any{
		"package":      pl.Package,
		"provider_id":  in.ProviderID,
		"method_index": in.MethodIndex,
		"inputs":       inputs,
	}, &phResp); err != nil {
		return nil, err
	}

	meta := &linkPluginAuthMeta{
		PluginID:      pl.ID,
		PluginName:    pl.Name,
		Package:       pl.Package,
		SubProvider:   phResp.ProviderID,
		AccountLabel:  strings.TrimSpace(in.AccountLabel),
		DefaultWire:   pl.DefaultWire,
		DefaultBase:   pl.DefaultBaseURL,
		QuotaTotal:    in.QuotaTotal,
		PluginOptions: in.PluginOptions,
	}
	if meta.SubProvider == "" {
		meta.SubProvider = in.ProviderID
	}

	d.pluginAuthMu.Lock()
	d.pluginAuthSessions[phResp.SessionID] = meta
	d.pluginAuthMu.Unlock()

	if phResp.Status == "success" && phResp.Credential != nil {
		slot, err := d.persistMagpiePluginAccount(ctx, meta, &phResp)
		if err != nil {
			return nil, err
		}
		return &MagpieAuthSession{
			SessionID:    phResp.SessionID,
			Status:       "authorized",
			Mode:         phResp.Mode,
			ProviderID:   phResp.ProviderID,
			ProviderName: phResp.ProviderName,
			Account:      &slot,
		}, nil
	}

	return &MagpieAuthSession{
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

// PollPluginAccountAuth polls plugin-host for an in-flight OAuth/device-code plugin login session.
func (d *Daemon) PollPluginAccountAuth(ctx context.Context, sessionID string) (*MagpieAuthSession, error) {
	var phResp linkPluginHostAuthResp
	if err := d.callPluginHost(ctx, http.MethodGet, "/magpie/auth/poll?session_id="+url.QueryEscape(sessionID), nil, &phResp); err != nil {
		return nil, err
	}

	d.pluginAuthMu.Lock()
	meta := d.pluginAuthSessions[sessionID]
	d.pluginAuthMu.Unlock()

	if phResp.Status == "success" && phResp.Credential != nil && meta != nil {
		slot, err := d.persistMagpiePluginAccount(ctx, meta, &phResp)
		if err != nil {
			return nil, err
		}
		return &MagpieAuthSession{
			SessionID:    sessionID,
			Status:       "authorized",
			Mode:         phResp.Mode,
			URL:          phResp.URL,
			Instructions: phResp.Instructions,
			ProviderID:   phResp.ProviderID,
			ProviderName: phResp.ProviderName,
			Account:      &slot,
		}, nil
	}

	return &MagpieAuthSession{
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

// SubmitPluginAccountAuthCode completes a manual code-paste OAuth plugin login flow.
func (d *Daemon) SubmitPluginAccountAuthCode(ctx context.Context, sessionID, code string) (*MagpieAuthSession, error) {
	if strings.TrimSpace(code) == "" {
		return nil, errors.New("请粘贴授权回调码")
	}
	var phResp linkPluginHostAuthResp
	if err := d.callPluginHost(ctx, http.MethodPost, "/magpie/auth/submit-code", map[string]any{
		"session_id": sessionID,
		"code":       strings.TrimSpace(code),
	}, &phResp); err != nil {
		return nil, err
	}

	d.pluginAuthMu.Lock()
	meta := d.pluginAuthSessions[sessionID]
	d.pluginAuthMu.Unlock()

	if phResp.Status == "success" && phResp.Credential != nil && meta != nil {
		slot, err := d.persistMagpiePluginAccount(ctx, meta, &phResp)
		if err != nil {
			return nil, err
		}
		return &MagpieAuthSession{
			SessionID:    sessionID,
			Status:       "authorized",
			Mode:         phResp.Mode,
			ProviderID:   phResp.ProviderID,
			ProviderName: phResp.ProviderName,
			Account:      &slot,
		}, nil
	}
	if phResp.Error != "" {
		return nil, errors.New(phResp.Error)
	}
	return nil, errors.New("授权码校验未通过，请核对后重试")
}

func (d *Daemon) persistMagpiePluginAccount(ctx context.Context, meta *linkPluginAuthMeta, resp *linkPluginHostAuthResp) (store.AccountSlot, error) {
	d.pluginAuthMu.Lock()
	if meta.CompletedID != "" {
		id := meta.CompletedID
		d.pluginAuthMu.Unlock()
		for _, a := range d.Store.Snapshot().Accounts {
			if a.ID == id {
				return a, nil
			}
		}
	}
	d.pluginAuthMu.Unlock()

	if resp.Credential == nil {
		return store.AccountSlot{}, errors.New("插件未返回有效登录凭证")
	}
	rawCredJSON, err := json.Marshal(resp.Credential.Raw)
	if err != nil || len(rawCredJSON) == 0 || string(rawCredJSON) == "null" {
		rawCredJSON, _ = json.Marshal(map[string]any{
			"type":     resp.Credential.Type,
			"access":   resp.Credential.Access,
			"refresh":  resp.Credential.Refresh,
			"expires":  resp.Credential.Expires,
			"identity": resp.Credential.Identity,
		})
	}

	subProv := resp.ProviderID
	if subProv == "" {
		subProv = meta.SubProvider
	}
	provName := resp.ProviderName
	if provName == "" {
		provName = meta.PluginName
	}
	ident := strings.TrimSpace(resp.Credential.Identity)
	label := strings.TrimSpace(meta.AccountLabel)
	if label == "" {
		if ident != "" {
			label = fmt.Sprintf("%s (%s)", provName, ident)
		} else {
			count := 1
			for _, a := range d.Store.Snapshot().Accounts {
				if a.PluginID == meta.PluginID {
					count++
				}
			}
			label = fmt.Sprintf("%s #%d", provName, count)
		}
	}

	authType := "oauth"
	tier := "OAuth 订阅"
	if resp.Credential.Type == "api" {
		authType = "api_key"
		tier = "插件 API"
	}

	wire := meta.DefaultWire
	if wire == "" {
		wire = seams.WireOpenAIChat
	}
	baseURL := strings.TrimRight(strings.TrimSpace(resp.BaseURL), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(strings.TrimSpace(meta.DefaultBase), "/")
	}
	models := resp.Models
	if len(models) == 0 {
		if pl, ok := d.findInstalledPlugin(meta.PluginID); ok && len(pl.Models) > 0 {
			models = slices.Clone(pl.Models)
		}
	}
	if len(models) == 0 {
		models = []string{"*"}
	}

	quotaTotal := meta.QuotaTotal
	if quotaTotal <= 0 {
		quotaTotal = 2_000_000
	}

	pluginOpts := meta.PluginOptions
	if len(pluginOpts) == 0 && meta.PluginID != "" {
		pluginOpts = d.GetPluginConfig(meta.PluginID).Options
	}
	slot := store.AccountSlot{
		ID:                   "acct-mp-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8],
		Kind:                 store.AccountMagpiePlugin,
		Label:                label,
		Email:                ident,
		Identity:             ident,
		Tier:                 tier,
		ProviderName:         provName,
		DriverID:             "magpie_bridge",
		PluginID:             meta.PluginID,
		PluginPackage:        meta.Package,
		SubProvider:          subProv,
		PluginOptions:        pluginOpts,
		AuthType:             authType,
		BaseURL:              baseURL,
		Token:                string(rawCredJSON),
		WireProtocol:         wire,
		Models:               models,
		QuotaTotalTokens:     quotaTotal,
		QuotaRemainingTokens: quotaTotal,
		QuotaRatio:           1.0,
		Status:               "active",
		Priority:             5,
		Enabled:              true,
		LastSyncedAt:         time.Now().UTC(),
	}

	// Best-effort real-time model discovery & live quota pull immediately after login!
	if discovered, dErr := d.syncMagpieAccountModels(ctx, slot); dErr == nil {
		slot = discovered
	}
	if synced, uErr := d.RefreshMagpieAccountQuota(ctx, slot); uErr == nil {
		slot = synced
	}

	err = d.Store.Update(func(s *store.State) error {
		upsertAccountSlot(&s.Accounts, slot)
		if s.AutoSwitch.ActiveAccountID == "" {
			s.AutoSwitch.ActiveAccountID = slot.ID
		}
		return nil
	})
	if err != nil {
		return store.AccountSlot{}, err
	}

	d.pluginAuthMu.Lock()
	meta.CompletedID = slot.ID
	d.pluginAuthMu.Unlock()
	go d.SyncWiredAgents(context.Background())
	return slot, nil
}

func (d *Daemon) syncMagpieAccountModels(ctx context.Context, acc store.AccountSlot) (store.AccountSlot, error) {
	if !isRealNpmPackage(acc.PluginPackage) {
		return acc, nil
	}
	effOpts := mergePluginOptions(d.GetPluginConfig(acc.PluginID).Options, acc.PluginOptions)
	var res struct {
		BaseURL       string   `json:"base_url"`
		Models        []string `json:"models"`
		RefreshedAuth any      `json:"refreshed_auth"`
	}
	if err := d.callPluginHost(ctx, http.MethodPost, "/magpie/models", map[string]any{
		"package":        acc.PluginPackage,
		"provider_id":    acc.SubProvider,
		"raw_credential": acc.Token,
		"plugin_options": effOpts,
	}, &res); err != nil {
		return acc, err
	}
	if len(res.Models) > 0 {
		acc.Models = res.Models
	}
	if strings.TrimSpace(res.BaseURL) != "" {
		acc.BaseURL = strings.TrimRight(res.BaseURL, "/")
	}
	if res.RefreshedAuth != nil {
		if raw, err := json.Marshal(res.RefreshedAuth); err == nil && len(raw) > 0 {
			acc.Token = string(raw)
		}
	}
	return acc, nil
}

// RefreshMagpieAccountQuota invokes the real Magpie plugin's `auth.usage` hook and translates
// its remaining percentage / window / reset time into Link's unified quota bar!
func (d *Daemon) RefreshMagpieAccountQuota(ctx context.Context, acc store.AccountSlot) (store.AccountSlot, error) {
	if !isRealNpmPackage(acc.PluginPackage) {
		acc.QuotaRatio = clampRatio(acc.QuotaRemainingTokens, acc.QuotaTotalTokens)
		acc.LastSyncedAt = time.Now().UTC()
		return acc, nil
	}
	effOpts := mergePluginOptions(d.GetPluginConfig(acc.PluginID).Options, acc.PluginOptions)
	var res struct {
		Supported     bool           `json:"supported"`
		Message       string         `json:"message"`
		Usage         map[string]any `json:"usage"`
		RefreshedAuth any            `json:"refreshed_auth"`
	}
	if err := d.callPluginHost(ctx, http.MethodPost, "/magpie/usage", map[string]any{
		"package":        acc.PluginPackage,
		"provider_id":    acc.SubProvider,
		"raw_credential": acc.Token,
		"plugin_options": effOpts,
	}, &res); err != nil {
		return acc, err
	}
	if res.RefreshedAuth != nil {
		if raw, err := json.Marshal(res.RefreshedAuth); err == nil && len(raw) > 0 {
			acc.Token = string(raw)
		}
	}
	acc.LastSyncedAt = time.Now().UTC()
	if !res.Supported || len(res.Usage) == 0 {
		acc.QuotaRatio = clampRatio(acc.QuotaRemainingTokens, acc.QuotaTotalTokens)
		return acc, nil
	}

	if wins, plan := ParseMagpieQuotaWindows(res.Usage); len(wins) > 0 || plan != "" {
		if len(wins) > 0 {
			acc.QuotaWindows = wins
		}
		if plan != "" {
			acc.PlanLabel = plan
		}
	}

	if ratio, total, rem, resetAt, detail, parsed := parseMagpieUsageMetrics(res.Usage, acc.QuotaTotalTokens); parsed {
		if total > 0 {
			acc.QuotaTotalTokens = total
		}
		acc.QuotaRemainingTokens = rem
		acc.QuotaUsedTokens = max(int64(0), acc.QuotaTotalTokens-rem)
		acc.QuotaRatio = ratio
		if !resetAt.IsZero() {
			acc.ResetAt = resetAt
		}
		if detail != "" {
			acc.QuotaDetail = detail
		}
	}
	return acc, nil
}

// RunMagpieAccountCheckin invokes a plugin's `auth.checkin` daily reward hook (e.g. ZCode / WorkBuddy).
func (d *Daemon) RunMagpieAccountCheckin(ctx context.Context, accountID string) (string, error) {
	var target *store.AccountSlot
	for _, a := range d.Store.Snapshot().Accounts {
		if a.ID == accountID {
			cp := a
			target = &cp
			break
		}
	}
	if target == nil {
		return "", errors.New("未找到该账号")
	}
	if !isRealNpmPackage(target.PluginPackage) {
		return "", errors.New("该账号未关联 Magpie 社区插件，无每日签到钩子")
	}
	var res struct {
		Supported     bool   `json:"supported"`
		Message       string `json:"message"`
		Result        any    `json:"result"`
		RefreshedAuth any    `json:"refreshed_auth"`
	}
	if err := d.callPluginHost(ctx, http.MethodPost, "/magpie/checkin", map[string]any{
		"package":        target.PluginPackage,
		"provider_id":    target.SubProvider,
		"raw_credential": target.Token,
		"plugin_options": target.PluginOptions,
	}, &res); err != nil {
		return "", err
	}
	if res.RefreshedAuth != nil {
		if raw, err := json.Marshal(res.RefreshedAuth); err == nil && len(raw) > 0 {
			d.updateRefreshedAccountAuth(accountTargetPrefix+target.ID, string(raw))
		}
	}
	if !res.Supported {
		return res.Message, nil
	}
	rawRes, _ := json.Marshal(res.Result)
	return "签到完成：" + truncateStr(string(rawRes), 120), nil
}

// updateRefreshedAccountAuth persists silently-refreshed OAuth tokens returned via X-Owlay-Refreshed-Auth.
func (d *Daemon) updateRefreshedAccountAuth(targetID, refreshedAuthJSON string) {
	acctID := strings.TrimPrefix(targetID, accountTargetPrefix)
	if acctID == "" || strings.TrimSpace(refreshedAuthJSON) == "" {
		return
	}
	_ = d.Store.Update(func(s *store.State) error {
		for i := range s.Accounts {
			if s.Accounts[i].ID == acctID {
				s.Accounts[i].Token = refreshedAuthJSON
				s.Accounts[i].LastSyncedAt = time.Now().UTC()
				return nil
			}
		}
		return nil
	})
}

// parseMagpieUsageMetrics extracts remaining ratio, counts, reset time, and summary text
// across the various response shapes returned by real Magpie community plugins.
func parseMagpieUsageMetrics(u map[string]any, fallbackTotal int64) (ratio float64, total, rem int64, resetAt time.Time, detail string, ok bool) {
	if fallbackTotal <= 0 {
		fallbackTotal = 2_000_000
	}
	inspectMap := func(m map[string]any) (float64, int64, int64, time.Time, string, bool) {
		var r float64
		var tot, remaining int64
		var rst time.Time
		var lbl string
		found := false

		for _, k := range []string{"label", "name", "title", "window", "plan"} {
			if s, okStr := m[k].(string); okStr && strings.TrimSpace(s) != "" {
				lbl = strings.TrimSpace(s)
				break
			}
		}
		for _, k := range []string{"resetAt", "reset_at", "resetsAt", "resets_at"} {
			if v, exists := m[k]; exists {
				if ts := parseFlexibleTime(v); !ts.IsZero() {
					rst = ts
					break
				}
			}
		}

		// Case 1: explicit remainingPercent / usedPercent (0..100 or 0..1)
		if vp, exists := floatFromMap(m, "remainingPercent", "remaining_percent", "remainingRatio", "remaining_ratio"); exists {
			if vp > 1 {
				vp = vp / 100.0
			}
			r = clampFloat(vp, 0, 1)
			tot = fallbackTotal
			remaining = int64(float64(tot) * r)
			found = true
		} else if up, exists := floatFromMap(m, "usedPercent", "used_percent", "percent", "usagePercent", "usage_percent"); exists {
			if up > 1 {
				up = up / 100.0
			}
			r = clampFloat(1.0-up, 0, 1)
			tot = fallbackTotal
			remaining = int64(float64(tot) * r)
			found = true
		}

		// Case 2: explicit total/limit + remaining/used numbers
		if tVal, hasT := floatFromMap(m, "total", "limit", "quota", "max"); hasT && tVal > 0 {
			if remVal, hasR := floatFromMap(m, "remaining", "left", "available"); hasR {
				r = clampFloat(remVal/tVal, 0, 1)
				tot = int64(tVal)
				remaining = int64(remVal)
				found = true
			} else if usedVal, hasU := floatFromMap(m, "used", "consumed"); hasU {
				remVal = max(0.0, tVal-usedVal)
				r = clampFloat(remVal/tVal, 0, 1)
				tot = int64(tVal)
				remaining = int64(remVal)
				found = true
			}
		}

		if found && lbl == "" {
			lbl = fmt.Sprintf("实时余量 %.1f%%", r*100)
		}
		return r, tot, remaining, rst, lbl, found
	}

	if r, tot, remaining, rst, lbl, found := inspectMap(u); found {
		return r, tot, remaining, rst, lbl, true
	}
	// Check nested `windows` / `quotas` / `items` arrays (common in Magpie 5h/7d quota plugins)
	for _, listKey := range []string{"windows", "quotas", "items", "bars"} {
		if arr, isArr := u[listKey].([]any); isArr && len(arr) > 0 {
			bestRatio := 2.0
			var bestTot, bestRem int64
			var bestReset time.Time
			var parts []string
			for _, elem := range arr {
				if em, isMap := elem.(map[string]any); isMap {
					if r, tot, remaining, rst, lbl, found := inspectMap(em); found {
						if lbl != "" {
							parts = append(parts, fmt.Sprintf("%s %.0f%%", lbl, r*100))
						}
						if r < bestRatio {
							bestRatio, bestTot, bestRem, bestReset = r, tot, remaining, rst
						}
					}
				}
			}
			if bestRatio <= 1.0 {
				return bestRatio, bestTot, bestRem, bestReset, strings.Join(parts, " · "), true
			}
		}
	}
	return 0, 0, 0, time.Time{}, "", false
}

func floatFromMap(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, exists := m[k]; exists {
			switch n := v.(type) {
			case float64:
				return n, true
			case int64:
				return float64(n), true
			case int:
				return float64(n), true
			}
		}
	}
	return 0, false
}

func parseFlexibleTime(v any) time.Time {
	switch x := v.(type) {
	case string:
		for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05"} {
			if t, err := time.Parse(layout, strings.TrimSpace(x)); err == nil {
				return t
			}
		}
	case float64:
		ms := int64(x)
		if ms > 0 {
			if ms < 10_000_000_000 {
				return time.Unix(ms, 0).UTC()
			}
			return time.UnixMilli(ms).UTC()
		}
	}
	return time.Time{}
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
