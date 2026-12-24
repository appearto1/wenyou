package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/pipeline"
	"mtsec/kernel/seams"
	"mtsec/link/internal/store"
)

// PluginModelTestResult reports the outcome of a live minimal connectivity probe on one plugin model.
type PluginModelTestResult struct {
	PluginID   string `json:"plugin_id"`
	ModelID    string `json:"model_id"`
	OK         bool   `json:"ok"`
	StatusCode int    `json:"status_code"`
	LatencyMs  int64  `json:"latency_ms"`
	Snippet    string `json:"snippet,omitempty"`
	Error      string `json:"error,omitempty"`
}

// GetPluginConfig returns the persisted Magpie-style plugin config (or sensible enabled defaults).
func (d *Daemon) GetPluginConfig(pluginID string) store.PluginConfig {
	st := d.Store.Snapshot()
	if cfg, ok := st.PluginConfigs[pluginID]; ok {
		return cfg
	}
	return store.PluginConfig{
		Enabled:         true,
		ModelFilterMode: "all",
		Options:         map[string]any{},
	}
}

// SavePluginConfig persists per-plugin enablement, curated model checklist, custom models,
// routing-only flag, and native Magpie plugin options, propagates options to all accounts of that plugin,
// and triggers automatic re-sync of all wired Coding Agents (OpenCode / Codex / Grok).
func (d *Daemon) SavePluginConfig(ctx context.Context, pluginID string, cfg store.PluginConfig) error {
	if strings.TrimSpace(pluginID) == "" {
		return errors.New("plugin_id is required")
	}
	if cfg.ModelFilterMode == "" {
		cfg.ModelFilterMode = "all"
	}
	if cfg.Options == nil {
		cfg.Options = map[string]any{}
	}
	err := d.Store.Update(func(s *store.State) error {
		if s.PluginConfigs == nil {
			s.PluginConfigs = make(map[string]store.PluginConfig)
		}
		s.PluginConfigs[pluginID] = cfg
		for i := range s.Accounts {
			if s.Accounts[i].PluginID == pluginID {
				opts := make(map[string]any, len(cfg.Options))
				for k, v := range cfg.Options {
					opts[k] = v
				}
				s.Accounts[i].PluginOptions = opts
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	go d.SyncWiredAgents(context.Background())
	return nil
}

// SetAgentExportGrouping sets whether OpenCode/Codex/Grok export groups models by "provider" (default) or "family".
func (d *Daemon) SetAgentExportGrouping(mode string) error {
	if mode != "family" {
		mode = "provider"
	}
	err := d.Store.Update(func(s *store.State) error {
		s.AgentExportGrouping = mode
		return nil
	})
	if err == nil {
		go d.SyncWiredAgents(context.Background())
	}
	return err
}

// RefreshPluginModels invokes the real Magpie plugin's `provider.models` hook (respecting current PluginOptions
// like `free_only`), updates cached models on both the installed plugin and its accounts, and re-syncs wired Agents.
func (d *Daemon) RefreshPluginModels(ctx context.Context, pluginID string) ([]string, error) {
	pl, ok := d.findInstalledPlugin(pluginID)
	if !ok {
		return nil, fmt.Errorf("插件 %s 尚未安装", pluginID)
	}
	cfg := d.GetPluginConfig(pluginID)

	if !isRealNpmPackage(pl.Package) {
		return pl.Models, nil
	}

	// Pick the first enabled account of this plugin to query live models with real credentials + plugin_options.
	st := d.Store.Snapshot()
	var activeAcc *store.AccountSlot
	for i := range st.Accounts {
		if st.Accounts[i].PluginID == pluginID && st.Accounts[i].Enabled && st.Accounts[i].Token != "" {
			cp := st.Accounts[i]
			activeAcc = &cp
			break
		}
	}

	var discovered []string
	var baseURL string
	if activeAcc != nil {
		activeAcc.PluginOptions = cfg.Options
		updatedAcc, err := d.syncMagpieAccountModels(ctx, *activeAcc)
		if err != nil {
			return nil, err
		}
		discovered = updatedAcc.Models
		baseURL = updatedAcc.BaseURL
		_ = d.Store.Update(func(s *store.State) error {
			for i := range s.Accounts {
				if s.Accounts[i].PluginID == pluginID {
					s.Accounts[i].Models = slices.Clone(discovered)
					if baseURL != "" {
						s.Accounts[i].BaseURL = baseURL
					}
					if s.Accounts[i].ID == updatedAcc.ID {
						s.Accounts[i].Token = updatedAcc.Token
					}
				}
			}
			return nil
		})
	} else {
		insp, err := d.InspectInstalledPlugin(ctx, pluginID, true)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, pr := range insp.Providers {
			for _, m := range pr.Models {
				if m != "" && !seen[m] {
					seen[m] = true
					discovered = append(discovered, m)
				}
			}
		}
	}

	_ = d.Store.Update(func(s *store.State) error {
		for i := range s.InstalledPlugins {
			if s.InstalledPlugins[i].ID == pluginID && len(discovered) > 0 {
				s.InstalledPlugins[i].Models = slices.Clone(discovered)
			}
		}
		if s.PluginConfigs == nil {
			s.PluginConfigs = make(map[string]store.PluginConfig)
		}
		c := s.PluginConfigs[pluginID]
		if !c.Enabled && len(c.Options) == 0 && !c.SelectionSaved {
			c.Enabled = true
		}
		c.LastModelsAt = time.Now().UTC()
		s.PluginConfigs[pluginID] = c
		return nil
	})

	go d.SyncWiredAgents(context.Background())
	return discovered, nil
}

// TestPluginModel sends a minimal 1-token chat completion probe through Link's live kernel pipeline
// to verify that the plugin account + model works end-to-end.
func (d *Daemon) TestPluginModel(ctx context.Context, pluginID, modelID string) PluginModelTestResult {
	modelID = strings.TrimSpace(modelID)
	res := PluginModelTestResult{PluginID: pluginID, ModelID: modelID}
	if modelID == "" {
		res.Error = "请先选择一个要测试的模型"
		return res
	}
	start := time.Now()
	payload, _ := json.Marshal(map[string]any{
		"model":      modelID,
		"max_tokens": 16,
		"stream":     false,
		"messages": []map[string]string{
			{"role": "user", "content": "Reply with OK"},
		},
	})
	rec := httptest.NewRecorder()
	st := d.Store.Snapshot()
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	headers := http.Header{
		"Content-Type":   []string{"application/json"},
		"X-Owlay-Client": []string{"模型连通性测试"},
	}
	err := d.Engine.Execute(reqCtx, rec, pipeline.ExecuteInput{
		Principal: seams.Principal{
			AccountID:          st.AccountEmail,
			WorkspaceID:        st.ActiveWorkspaceID,
			AuthSource:         "local",
			AllowedTier:        seams.PoolOfficial,
			EnterpriseLock:     st.EnterpriseLock,
			AllowCommunityPool: !st.EnterpriseLock,
		},
		IngressProto: seams.WireOpenAIChat,
		Method:       http.MethodPost,
		Path:         "/v1/chat/completions",
		ClientIP:     "127.0.0.1",
		Headers:      headers,
		Body:         payload,
	})
	res.LatencyMs = time.Since(start).Milliseconds()
	res.StatusCode = rec.Code
	bodyStr := strings.TrimSpace(rec.Body.String())
	if err != nil {
		res.Error = err.Error()
		return res
	}
	if rec.Code >= 200 && rec.Code < 300 {
		res.OK = true
		res.Snippet = extractTestReplySnippet(bodyStr)
		return res
	}
	res.Error = fmt.Sprintf("HTTP %d: %s", rec.Code, truncateStr(bodyStr, 140))
	return res
}

func extractTestReplySnippet(raw string) string {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal([]byte(raw), &parsed) == nil && len(parsed.Choices) > 0 {
		if s := strings.TrimSpace(parsed.Choices[0].Message.Content); s != "" {
			return truncateStr(s, 60)
		}
	}
	return "连接成功"
}

// ImportPluginAccountFromFile imports a user-selected local JSON credential file for an installed Magpie plugin
// (matching Magpie's "+ 从文件导入账号..." flow).
func (d *Daemon) ImportPluginAccountFromFile(ctx context.Context, pluginID, subProvider, filePath, alias string) (store.AccountSlot, error) {
	pl, ok := d.findInstalledPlugin(pluginID)
	if !ok {
		return store.AccountSlot{}, fmt.Errorf("插件 %s 尚未安装", pluginID)
	}
	rawBytes, err := os.ReadFile(strings.TrimSpace(filePath))
	if err != nil {
		return store.AccountSlot{}, fmt.Errorf("无法读取凭证文件：%w", err)
	}
	rawText := strings.TrimSpace(string(rawBytes))
	if rawText == "" {
		return store.AccountSlot{}, errors.New("所选凭证文件内容为空")
	}

	var parsed map[string]any
	identity := ""
	authType := "oauth"
	if json.Unmarshal(rawBytes, &parsed) == nil && parsed != nil {
		for _, k := range []string{"email", "identity", "username", "user", "nickname", "name", "account"} {
			if v, okStr := parsed[k].(string); okStr && strings.TrimSpace(v) != "" {
				identity = strings.TrimSpace(v)
				break
			}
		}
		if t, okStr := parsed["type"].(string); okStr && t == "api" {
			authType = "api_key"
		}
	} else {
		// Wrap plain token file as standard v1 credential object
		authType = "api_key"
		wrapped, _ := json.Marshal(map[string]any{"type": "api", "key": rawText, "access": rawText})
		rawText = string(wrapped)
	}

	if subProvider == "" && len(pl.Providers) > 0 {
		subProvider = pl.Providers[0]
	}
	label := strings.TrimSpace(alias)
	if label == "" {
		if identity != "" {
			label = fmt.Sprintf("%s (%s)", pl.Name, identity)
		} else {
			label = fmt.Sprintf("%s (%s)", pl.Name, strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath)))
		}
	}

	cfg := d.GetPluginConfig(pluginID)
	drv := "native_http"
	if isRealNpmPackage(pl.Package) {
		drv = "magpie_bridge"
	}
	wire := pl.DefaultWire
	if wire == "" {
		wire = seams.WireOpenAIChat
	}
	models := slices.Clone(pl.Models)
	if len(models) == 0 {
		models = []string{"*"}
	}

	slot := store.AccountSlot{
		ID:                   "acct-mp-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8],
		Kind:                 store.AccountMagpiePlugin,
		Label:                label,
		Email:                identity,
		Identity:             identity,
		Tier:                 "导入账号",
		ProviderName:         pl.Name,
		DriverID:             drv,
		PluginID:             pl.ID,
		PluginPackage:        pl.Package,
		SubProvider:          subProvider,
		PluginOptions:        cfg.Options,
		AuthType:             authType,
		BaseURL:              pl.DefaultBaseURL,
		Token:                rawText,
		WireProtocol:         wire,
		Models:               models,
		QuotaTotalTokens:     2_000_000,
		QuotaRemainingTokens: 2_000_000,
		QuotaRatio:           1.0,
		Status:               "active",
		Priority:             5,
		Enabled:              true,
		LastSyncedAt:         time.Now().UTC(),
	}

	if isRealNpmPackage(pl.Package) {
		if discovered, err := d.syncMagpieAccountModels(ctx, slot); err == nil {
			slot = discovered
		}
		if synced, err := d.RefreshMagpieAccountQuota(ctx, slot); err == nil {
			slot = synced
		}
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
	go d.SyncWiredAgents(context.Background())
	return slot, nil
}

// ParseMagpieQuotaWindows extracts rich multi-window quota bars (like WorkBuddy's 积分 / 额外积分 / 积分合计)
// and plan label from `/magpie/usage` responses.
func ParseMagpieQuotaWindows(u map[string]any) ([]store.QuotaWindow, string) {
	if len(u) == 0 {
		return nil, ""
	}
	plan := ""
	for _, k := range []string{"plan", "tier", "planName", "plan_name", "subscription"} {
		if s, ok := u[k].(string); ok && strings.TrimSpace(s) != "" {
			plan = strings.TrimSpace(s)
			break
		}
	}

	parseOne := func(m map[string]any, fallbackLabel string) (store.QuotaWindow, bool) {
		lbl := fallbackLabel
		for _, k := range []string{"label", "name", "title", "window"} {
			if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
				lbl = strings.TrimSpace(s)
				break
			}
		}
		if lbl == "" {
			lbl = "额度"
		}
		unit := ""
		if s, ok := m["unit"].(string); ok {
			unit = strings.TrimSpace(s)
		}
		var resetAt time.Time
		resetText := ""
		for _, k := range []string{"resetText", "reset_text", "resetsIn", "resets_in"} {
			if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
				resetText = strings.TrimSpace(s)
				break
			}
		}
		for _, k := range []string{"resetAt", "reset_at", "resetsAt", "resets_at"} {
			if v, exists := m[k]; exists {
				if ts := parseFlexibleTime(v); !ts.IsZero() {
					resetAt = ts
					if resetText == "" {
						resetText = formatResetCountdown(ts)
					}
					break
				}
			}
		}

		tot, hasTot := floatFromMap(m, "total", "limit", "quota", "max")
		used, hasUsed := floatFromMap(m, "used", "consumed")
		rem, hasRem := floatFromMap(m, "remaining", "left", "available")
		usedPct, hasUp := floatFromMap(m, "usedPercent", "used_percent", "percent", "usagePercent", "usage_percent")
		remPct, hasRp := floatFromMap(m, "remainingPercent", "remaining_percent", "remainingRatio", "remaining_ratio")

		if !hasTot && !hasUp && !hasRp {
			return store.QuotaWindow{}, false
		}
		if hasTot && tot > 0 {
			if !hasUsed && hasRem {
				used = max(0.0, tot-rem)
			}
			if !hasUp {
				usedPct = clampFloat((used/tot)*100.0, 0, 100)
			}
		} else if hasUp {
			if usedPct <= 1.0 && usedPct > 0 {
				usedPct *= 100.0
			}
			usedPct = clampFloat(usedPct, 0, 100)
		} else if hasRp {
			if remPct <= 1.0 && remPct > 0 {
				remPct *= 100.0
			}
			usedPct = clampFloat(100.0-remPct, 0, 100)
		}

		return store.QuotaWindow{
			Label:     lbl,
			Used:      used,
			Total:     tot,
			Unit:      unit,
			UsedPct:   usedPct,
			ResetText: resetText,
			ResetAt:   resetAt,
		}, true
	}

	var wins []store.QuotaWindow
	for _, listKey := range []string{"windows", "quotas", "items", "bars", "meters"} {
		if arr, isArr := u[listKey].([]any); isArr && len(arr) > 0 {
			for idx, elem := range arr {
				if em, isMap := elem.(map[string]any); isMap {
					if w, ok := parseOne(em, fmt.Sprintf("窗口 %d", idx+1)); ok {
						wins = append(wins, w)
					}
				}
			}
		}
	}
	if len(wins) == 0 {
		if w, ok := parseOne(u, "当前额度"); ok {
			wins = append(wins, w)
		}
	}
	return wins, plan
}

func formatResetCountdown(ts time.Time) string {
	d := time.Until(ts)
	if d <= 0 {
		return "即将重置"
	}
	if d >= 24*time.Hour {
		return fmt.Sprintf("%d 天后重置", int(d.Hours()/24))
	}
	if d >= time.Hour {
		return fmt.Sprintf("%.0f 小时后重置", d.Hours())
	}
	return fmt.Sprintf("%.0f 分钟后重置", d.Minutes())
}

// --- Compliant Official Multi-Profile Management (CODEX_HOME & Electron --user-data-dir) ---

func (d *Daemon) CreateClientProfile(clientType, name, note string) (store.ClientProfile, error) {
	clientType = strings.ToLower(strings.TrimSpace(clientType))
	switch clientType {
	case "codex", "antigravity", "cursor":
	default:
		return store.ClientProfile{}, fmt.Errorf("不支持的客户端 Profile 类型：%s", clientType)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return store.ClientProfile{}, errors.New("请输入配置名称（如：工作账号 / 个人账号）")
	}
	id := "prof-" + clientType + "-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:6]
	dir := filepath.Join(d.Store.Dir(), "client-profiles", clientType, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return store.ClientProfile{}, err
	}
	prof := store.ClientProfile{
		ID:         id,
		ClientType: clientType,
		Name:       name,
		Note:       strings.TrimSpace(note),
		DirPath:    dir,
	}
	err := d.Store.Update(func(s *store.State) error {
		s.ClientProfiles = append(s.ClientProfiles, prof)
		return nil
	})
	return prof, err
}

func (d *Daemon) DeleteClientProfile(id string) error {
	return d.Store.Update(func(s *store.State) error {
		next := make([]store.ClientProfile, 0, len(s.ClientProfiles))
		for _, p := range s.ClientProfiles {
			if p.ID != id {
				next = append(next, p)
			}
		}
		s.ClientProfiles = next
		return nil
	})
}

func (d *Daemon) MarkClientProfileUsed(id string) {
	_ = d.Store.Update(func(s *store.State) error {
		for i := range s.ClientProfiles {
			if s.ClientProfiles[i].ID == id {
				s.ClientProfiles[i].LastUsedAt = time.Now().UTC()
				break
			}
		}
		return nil
	})
}
