package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/pipeline"
	"mtsec/kernel/seams"
	"mtsec/link/internal/store"
)

const accountTargetPrefix = "acct:"

// AccountPoolSummary aggregates remaining token quota & balance across all logged-in accounts.
type AccountPoolSummary struct {
	TotalAccounts       int     `json:"total_accounts"`
	HealthyAccounts     int     `json:"healthy_accounts"`
	LowQuotaAccounts    int     `json:"low_quota_accounts"`
	ExhaustedAccounts   int     `json:"exhausted_accounts"`
	TotalQuotaTokens    int64   `json:"total_quota_tokens"`
	RemainingTokens     int64   `json:"remaining_tokens"`
	OverallQuotaRatio   float64 `json:"overall_quota_ratio"`
	TotalBalanceMicro   int64   `json:"total_balance_micro"`
	TotalEarningsMicro  int64   `json:"total_earnings_micro"`
	ActiveAccountID     string  `json:"active_account_id"`
	ActiveAccountLabel  string  `json:"active_account_label"`
}

// AccountPoolSummary computes unified quota metrics for the T3-style Account Dashboard.
func (d *Daemon) AccountPoolSummary() AccountPoolSummary {
	st := d.Store.Snapshot()
	now := time.Now()
	var sum AccountPoolSummary
	sum.ActiveAccountID = st.AutoSwitch.ActiveAccountID
	for _, a := range st.Accounts {
		if !a.Enabled {
			continue
		}
		sum.TotalAccounts++
		sum.TotalQuotaTokens += max(int64(0), a.QuotaTotalTokens)
		sum.RemainingTokens += max(int64(0), a.QuotaRemainingTokens)
		sum.TotalBalanceMicro += a.BalanceMicro
		sum.TotalEarningsMicro += a.EarningsMicro
		if a.ID == sum.ActiveAccountID {
			sum.ActiveAccountLabel = a.Label
		}
		eff := effectiveStatus(a, st.AutoSwitch, now)
		switch eff {
		case "exhausted", "cooldown":
			sum.ExhaustedAccounts++
		case "low_quota":
			sum.LowQuotaAccounts++
		case "active":
			sum.HealthyAccounts++
		}
	}
	if sum.TotalQuotaTokens > 0 {
		sum.OverallQuotaRatio = float64(sum.RemainingTokens) / float64(sum.TotalQuotaTokens)
	}
	return sum
}

func effectiveStatus(a store.AccountSlot, cfg store.AutoSwitchConfig, now time.Time) string {
	if !a.Enabled {
		return "disabled"
	}
	if !a.CooldownUntil.IsZero() && now.Before(a.CooldownUntil) {
		return "cooldown"
	}
	if a.QuotaTotalTokens > 0 && a.QuotaRemainingTokens <= 0 {
		return "exhausted"
	}
	if a.Kind == store.AccountOwlayCloud && a.BalanceMicro <= 0 && a.QuotaTotalTokens > 0 && a.QuotaRemainingTokens <= 0 {
		return "exhausted"
	}
	ratio := a.QuotaRatio
	if a.QuotaTotalTokens > 0 {
		ratio = float64(a.QuotaRemainingTokens) / float64(a.QuotaTotalTokens)
	}
	if cfg.Enabled && ((cfg.MinRemainingRatio > 0 && ratio <= cfg.MinRemainingRatio) ||
		(cfg.MinRemainingTokens > 0 && a.QuotaTotalTokens >= cfg.MinRemainingTokens*2 && a.QuotaRemainingTokens <= cfg.MinRemainingTokens)) {
		return "low_quota"
	}
	return "active"
}

// LoginCloudAccount signs into an OwlayAI Cloud Relay account, syncs its real wallet balance & tier,
// and registers/updates it in the unified multi-account quota pool.
func (d *Daemon) LoginCloudAccount(ctx context.Context, cloudURL, email, password, deviceName, alias string) (store.AccountSlot, error) {
	if strings.TrimSpace(cloudURL) == "" {
		cloudURL = d.Store.Snapshot().CloudURL
	}
	if strings.TrimSpace(cloudURL) == "" {
		cloudURL = "http://127.0.0.1:8080"
	}
	cloudURL = strings.TrimRight(strings.TrimSpace(cloudURL), "/")
	if deviceName == "" {
		deviceName, _ = os.Hostname()
	}
	body, _ := json.Marshal(map[string]any{
		"email":        strings.TrimSpace(email),
		"password":     password,
		"device_name":  deviceName,
		"platform":     runtime.GOOS + "/" + runtime.GOARCH,
		"link_version": "1.0.0",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cloudURL+"/api/v1/auth/link/login", bytes.NewReader(body))
	if err != nil {
		return store.AccountSlot{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return store.AccountSlot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return store.AccountSlot{}, fmt.Errorf("云端登录失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		LinkToken string `json:"link_token"`
		Device    struct {
			ID                string `json:"id"`
			ActiveWorkspaceID string `json:"active_workspace_id"`
		} `json:"device"`
		Account struct {
			ID          string `json:"id"`
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Tier        string `json:"tier"`
		} `json:"account"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return store.AccountSlot{}, err
	}

	label := strings.TrimSpace(alias)
	if label == "" {
		if out.Account.DisplayName != "" {
			label = out.Account.DisplayName
		} else {
			label = out.Account.Email
		}
	}
	tier := out.Account.Tier
	if tier == "" {
		tier = "normal"
	}

	slot := store.AccountSlot{
		ID:                   "acct-owlay-" + shortHash(cloudURL+"|"+out.Account.Email),
		Kind:                 store.AccountOwlayCloud,
		Label:                label,
		Email:                out.Account.Email,
		Tier:                 tier,
		ProviderName:         "OwlayAI 云端",
		BaseURL:              cloudURL,
		Token:                out.LinkToken,
		WireProtocol:         seams.WireOpenAIChat,
		Models:               []string{"*"},
		DeviceID:             out.Device.ID,
		WorkspaceID:          out.Device.ActiveWorkspaceID,
		QuotaTotalTokens:     2_000_000,
		QuotaRemainingTokens: 2_000_000,
		QuotaRatio:           1.0,
		Status:               "active",
		Priority:             10,
		Enabled:              true,
		LastSyncedAt:         time.Now().UTC(),
	}

	// Immediately fetch live wallet balance & enterprise policy from /api/v1/link/sync.
	enterpriseLock := false
	if synced, lock, syncErr := fetchCloudSlotQuota(ctx, slot); syncErr == nil {
		slot = synced
		enterpriseLock = lock
	}

	err = d.Store.Update(func(s *store.State) error {
		upsertAccountSlot(&s.Accounts, slot)
		// Sync primary legacy fields so cloud plugin catalog & P2P sharer always stay connected.
		s.CloudURL = cloudURL
		s.LinkToken = out.LinkToken
		s.DeviceID = out.Device.ID
		s.AccountEmail = out.Account.Email
		s.ActiveWorkspaceID = out.Device.ActiveWorkspaceID
		if enterpriseLock {
			s.EnterpriseLock = true
			s.MaskingEnabled = true
			d.Masking.SetEnabled(true, s.MaskingWords)
		}
		if s.AutoSwitch.ActiveAccountID == "" {
			s.AutoSwitch.ActiveAccountID = slot.ID
		}
		return nil
	})
	if err != nil {
		return store.AccountSlot{}, err
	}
	_, _ = d.Plugins.FetchCloudCatalog(ctx)
	go d.SyncWiredAgents(context.Background())
	return slot, nil
}

// AddProviderAccount registers an upstream API / subscription account slot (Codex, Claude, Gemini, DeepSeek, etc.)
// with explicit token quota tracking so it participates in unified quota view and auto-switching.
func (d *Daemon) AddProviderAccount(slot store.AccountSlot) (store.AccountSlot, error) {
	if strings.TrimSpace(slot.Label) == "" {
		return store.AccountSlot{}, errors.New("账号名称不能为空")
	}
	if strings.TrimSpace(slot.BaseURL) == "" {
		return store.AccountSlot{}, errors.New("上游 Base URL 不能为空")
	}
	if slot.ID == "" {
		slot.ID = "acct-api-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if slot.Kind == "" {
		slot.Kind = store.AccountAPIProvider
	}
	if slot.ProviderName == "" {
		slot.ProviderName = "自定义订阅号"
	}
	if slot.WireProtocol == "" {
		slot.WireProtocol = seams.WireOpenAIChat
	}
	if len(slot.Models) == 0 {
		slot.Models = []string{"*"}
	}
	if slot.QuotaTotalTokens <= 0 {
		slot.QuotaTotalTokens = 2_000_000
	}
	if slot.QuotaRemainingTokens <= 0 && slot.QuotaUsedTokens == 0 {
		slot.QuotaRemainingTokens = slot.QuotaTotalTokens
	}
	slot.QuotaRatio = clampRatio(slot.QuotaRemainingTokens, slot.QuotaTotalTokens)
	slot.Enabled = true
	if slot.Priority <= 0 {
		slot.Priority = 10
	}
	slot.Status = effectiveStatus(slot, d.Store.Snapshot().AutoSwitch, time.Now())
	slot.LastSyncedAt = time.Now().UTC()

	err := d.Store.Update(func(s *store.State) error {
		upsertAccountSlot(&s.Accounts, slot)
		if s.AutoSwitch.ActiveAccountID == "" {
			s.AutoSwitch.ActiveAccountID = slot.ID
		}
		return nil
	})
	if err == nil {
		go d.SyncWiredAgents(context.Background())
	}
	return slot, err
}

// RefreshAllAccountQuotas refreshes live wallet/quota balances for all logged-in cloud accounts
// and re-evaluates cooldown/low-quota states for all accounts.
func (d *Daemon) RefreshAllAccountQuotas(ctx context.Context) (int, error) {
	st := d.Store.Snapshot()
	now := time.Now()
	updated := 0
	var firstErr error
	next := slices.Clone(st.Accounts)

	for i := range next {
		acc := next[i]
		if !acc.CooldownUntil.IsZero() && now.After(acc.CooldownUntil) {
			acc.CooldownUntil = time.Time{}
			acc.LastError = ""
		}
		if acc.Kind == store.AccountOwlayCloud && acc.Token != "" && acc.BaseURL != "" {
			synced, lock, err := fetchCloudSlotQuota(ctx, acc)
			if err != nil {
				acc.LastError = err.Error()
				if firstErr == nil {
					firstErr = err
				}
			} else {
				acc = synced
				acc.LastError = ""
				updated++
				if lock {
					_ = d.Store.Update(func(s *store.State) error {
						s.EnterpriseLock = true
						s.MaskingEnabled = true
						d.Masking.SetEnabled(true, s.MaskingWords)
						return nil
					})
				}
			}
		} else if acc.Kind == store.AccountMagpiePlugin && acc.Token != "" && isRealNpmPackage(acc.PluginPackage) {
			synced, err := d.RefreshMagpieAccountQuota(ctx, acc)
			if err != nil {
				acc.LastError = err.Error()
				if firstErr == nil {
					firstErr = err
				}
			} else {
				acc = synced
				acc.LastError = ""
				updated++
			}
		} else {
			acc.QuotaRatio = clampRatio(acc.QuotaRemainingTokens, acc.QuotaTotalTokens)
			updated++
		}
		acc.Status = effectiveStatus(acc, st.AutoSwitch, now)
		next[i] = acc
	}

	_ = d.Store.Update(func(s *store.State) error {
		s.Accounts = next
		return nil
	})
	return updated, firstErr
}

// SetActiveAccount manually promotes an account slot to primary priority and logs a switch event.
func (d *Daemon) SetActiveAccount(accountID, reason string) error {
	return d.Store.Update(func(s *store.State) error {
		var fromLabel, toLabel string
		found := false
		for i := range s.Accounts {
			if s.Accounts[i].ID == s.AutoSwitch.ActiveAccountID {
				fromLabel = s.Accounts[i].Label
			}
			if s.Accounts[i].ID == accountID {
				found = true
				toLabel = s.Accounts[i].Label
				s.Accounts[i].Enabled = true
				s.Accounts[i].CooldownUntil = time.Time{}
				s.Accounts[i].LastError = ""
				s.Accounts[i].Status = effectiveStatus(s.Accounts[i], s.AutoSwitch, time.Now())
				if s.Accounts[i].Kind == store.AccountOwlayCloud && s.Accounts[i].Token != "" {
					s.CloudURL = s.Accounts[i].BaseURL
					s.LinkToken = s.Accounts[i].Token
					s.AccountEmail = s.Accounts[i].Email
					s.DeviceID = s.Accounts[i].DeviceID
					s.ActiveWorkspaceID = s.Accounts[i].WorkspaceID
				}
			}
		}
		if !found {
			return errors.New("未找到对应账号")
		}
		prevID := s.AutoSwitch.ActiveAccountID
		s.AutoSwitch.ActiveAccountID = accountID
		if prevID != accountID {
			if reason == "" {
				reason = "手动切换主力账号"
			}
			appendSwitchEvent(&s.SwitchHistory, store.AccountSwitchEvent{
				Timestamp: time.Now().UTC(),
				FromID:    prevID,
				FromLabel: fromLabel,
				ToID:      accountID,
				ToLabel:   toLabel,
				Reason:    reason,
			})
		}
		return nil
	})
}

func (d *Daemon) ToggleAccountEnabled(accountID string, enabled bool) {
	_ = d.Store.Update(func(s *store.State) error {
		for i := range s.Accounts {
			if s.Accounts[i].ID == accountID {
				s.Accounts[i].Enabled = enabled
				s.Accounts[i].Status = effectiveStatus(s.Accounts[i], s.AutoSwitch, time.Now())
				break
			}
		}
		return nil
	})
	go d.SyncWiredAgents(context.Background())
}

func (d *Daemon) ResetAccountQuota(accountID string) {
	_ = d.Store.Update(func(s *store.State) error {
		for i := range s.Accounts {
			if s.Accounts[i].ID == accountID {
				s.Accounts[i].QuotaUsedTokens = 0
				s.Accounts[i].QuotaRemainingTokens = max(int64(1_000_000), s.Accounts[i].QuotaTotalTokens)
				s.Accounts[i].QuotaRatio = 1.0
				s.Accounts[i].CooldownUntil = time.Time{}
				s.Accounts[i].LastError = ""
				s.Accounts[i].Status = "active"
				break
			}
		}
		return nil
	})
}

func (d *Daemon) DeleteAccount(accountID string) {
	_ = d.Store.Update(func(s *store.State) error {
		next := make([]store.AccountSlot, 0, len(s.Accounts))
		for _, a := range s.Accounts {
			if a.ID != accountID {
				next = append(next, a)
			}
		}
		s.Accounts = next
		if s.AutoSwitch.ActiveAccountID == accountID {
			s.AutoSwitch.ActiveAccountID = ""
			if len(next) > 0 {
				s.AutoSwitch.ActiveAccountID = next[0].ID
			}
		}
		return nil
	})
	go d.SyncWiredAgents(context.Background())
}

func (d *Daemon) UpdateAutoSwitch(cfg store.AutoSwitchConfig) {
	_ = d.Store.Update(func(s *store.State) error {
		if cfg.Strategy == "" {
			cfg.Strategy = "highest_quota"
		}
		if cfg.CooldownSeconds <= 0 {
			cfg.CooldownSeconds = 60
		}
		cfg.ActiveAccountID = s.AutoSwitch.ActiveAccountID
		s.AutoSwitch = cfg
		now := time.Now()
		for i := range s.Accounts {
			s.Accounts[i].Status = effectiveStatus(s.Accounts[i], cfg, now)
		}
		return nil
	})
}

// buildAccountTargets ranks eligible logged-in account slots for the requested model,
// automatically placing healthy high-quota accounts ahead of low-quota/exhausted slots.
func (d *Daemon) buildAccountTargets(st store.State, model string, allowCloud, allowAPI bool) []seams.UpstreamTarget {
	now := time.Now()
	cfg := st.AutoSwitch

	type rankedSlot struct {
		acc     store.AccountSlot
		status  string
		healthy bool
	}
	killMap := make(map[string]bool, len(st.CloudKillList))
	for _, k := range st.CloudKillList {
		killMap[k] = true
	}

	var list []rankedSlot
	for _, a := range st.Accounts {
		if !a.Enabled || a.Token == "" {
			continue
		}
		if a.PluginID != "" && killMap[a.PluginID] {
			continue
		}
		if a.PluginPackage != "" && killMap[a.PluginPackage] {
			continue
		}
		isMagpieBridge := a.Kind == store.AccountMagpiePlugin && isRealNpmPackage(a.PluginPackage)
		if !isMagpieBridge && a.BaseURL == "" {
			continue
		}
		if a.Kind == store.AccountOwlayCloud && !allowCloud {
			continue
		}
		if (a.Kind == store.AccountAPIProvider || a.Kind == store.AccountMagpiePlugin) && !allowAPI {
			continue
		}
		pCfg := pluginConfigFor(st, a.PluginID)
		if a.PluginID != "" {
			if !pCfg.Enabled {
				continue
			}
			effOpts := mergePluginOptions(pCfg.Options, a.PluginOptions)
			freeProvider := strings.Contains(strings.ToLower(a.PluginPackage+" "+a.ProviderName), "free")
			// Hard-enforce Magpie's `free_only` option: reject paid models before dispatch so zero credits are spent!
			if isBoolOptionTrue(effOpts, "free_only") && !(freeProvider || isFreeModelID(model, a.ProviderName)) {
				continue
			}
			if pCfg.SelectionSaved && !slices.Contains(pCfg.SelectedModels, model) {
				continue
			}
		}
		if len(a.Models) > 0 && !slices.Contains(a.Models, model) && !slices.Contains(a.Models, "*") && !slices.Contains(pCfg.CustomModels, model) {
			continue
		}
		eff := effectiveStatus(a, cfg, now)
		if eff == "exhausted" || eff == "cooldown" || eff == "disabled" {
			continue
		}
		list = append(list, rankedSlot{
			acc:     a,
			status:  eff,
			healthy: eff == "active",
		})
	}
	if len(list) == 0 {
		return nil
	}

	slices.SortStableFunc(list, func(a, b rankedSlot) int {
		// Healthy accounts (> min remaining quota threshold) ALWAYS outrank low-quota accounts!
		if a.healthy != b.healthy {
			if a.healthy {
				return -1
			}
			return 1
		}
		switch cfg.Strategy {
		case "priority_drain":
			if a.acc.ID == cfg.ActiveAccountID {
				return -1
			}
			if b.acc.ID == cfg.ActiveAccountID {
				return 1
			}
			if a.acc.Priority != b.acc.Priority {
				return a.acc.Priority - b.acc.Priority
			}
			return compareInt64Desc(a.acc.QuotaRemainingTokens, b.acc.QuotaRemainingTokens)
		case "round_robin":
			if !a.acc.LastUsedAt.Equal(b.acc.LastUsedAt) {
				if a.acc.LastUsedAt.Before(b.acc.LastUsedAt) {
					return -1
				}
				return 1
			}
			return compareInt64Desc(a.acc.QuotaRemainingTokens, b.acc.QuotaRemainingTokens)
		default: // "highest_quota"
			if a.acc.QuotaRatio != b.acc.QuotaRatio {
				if a.acc.QuotaRatio > b.acc.QuotaRatio {
					return -1
				}
				return 1
			}
			return compareInt64Desc(a.acc.QuotaRemainingTokens, b.acc.QuotaRemainingTokens)
		}
	})

	targets := make([]seams.UpstreamTarget, 0, len(list))
	for idx, item := range list {
		proto := item.acc.WireProtocol
		if proto == "" {
			proto = seams.WireOpenAIChat
		}
		drvID := item.acc.DriverID
		if drvID == "" {
			if item.acc.Kind == store.AccountMagpiePlugin && isRealNpmPackage(item.acc.PluginPackage) {
				drvID = "magpie_bridge"
			} else {
				drvID = "native_http"
			}
		}
		var meta map[string]string
		if drvID == "magpie_bridge" || item.acc.PluginPackage != "" {
			meta = map[string]string{
				"plugin_package": item.acc.PluginPackage,
				"sub_provider":   item.acc.SubProvider,
			}
			pCfg := pluginConfigFor(st, item.acc.PluginID)
			effOpts := mergePluginOptions(pCfg.Options, item.acc.PluginOptions)
			if len(effOpts) > 0 {
				if rawOpts, err := json.Marshal(effOpts); err == nil {
					meta["plugin_options"] = string(rawOpts)
				}
			}
		}
		trust := seams.TrustBuiltin
		if item.acc.PluginID != "" {
			trust = seams.TrustCloudSigned
		}
		targets = append(targets, seams.UpstreamTarget{
			ID:             accountTargetPrefix + item.acc.ID,
			Name:           item.acc.Label,
			DriverID:       drvID,
			Tier:           seams.PoolOfficial,
			WireProtocol:   proto,
			BaseURL:        item.acc.BaseURL,
			APIKey:         item.acc.Token,
			UpstreamModel:  model,
			Priority:       idx + 1,
			Weight:         100,
			QuotaRemaining: max(0.01, item.acc.QuotaRatio),
			QuotaResetAt:   item.acc.ResetAt,
			PluginID:       item.acc.PluginID,
			PluginTrust:    trust,
			Metadata:       meta,
		})
	}
	return targets
}

// buildAliasFallbackTargets transparently maps external client model names that don't exist by exact ID
// on any local account (e.g. Claude Desktop's `claude-opus-5-6` / `claude-sonnet-5-6` / `claude-haiku-4-5`)
// to the best allowed chat model inside the user's active local/Magpie accounts.
// It NEVER bypasses `free_only`, `Enabled == false`, or unchecked models: if `requestedModel` already
// belongs to a local account and was intentionally filtered out, fallback refuses to override that guard.
func (d *Daemon) buildAliasFallbackTargets(st store.State, requestedModel string) []seams.UpstreamTarget {
	lowReq := strings.ToLower(strings.TrimSpace(requestedModel))
	if lowReq == "" {
		return nil
	}

	// Never override explicit per-plugin rejection (e.g. free_only blocking a known paid model).
	for _, a := range st.Accounts {
		if !a.Enabled || a.Kind == store.AccountOwlayCloud {
			continue
		}
		if slices.Contains(a.Models, requestedModel) {
			return nil
		}
	}

	killMap := make(map[string]bool, len(st.CloudKillList))
	for _, k := range st.CloudKillList {
		killMap[k] = true
	}

	// Read user's selected non-Claude target model from ~/.claude/settings.json if requesting claude-*
	preferredClaudeTarget := ""
	if strings.HasPrefix(lowReq, "claude-") {
		preferredClaudeTarget = d.readClaudeTargetModelHint()
	}

	now := time.Now()
	cfg := st.AutoSwitch
	var targets []seams.UpstreamTarget
	for idx, a := range st.Accounts {
		if !a.Enabled || a.Token == "" || a.Kind == store.AccountOwlayCloud {
			continue
		}
		if a.PluginID != "" && killMap[a.PluginID] {
			continue
		}
		if a.PluginPackage != "" && killMap[a.PluginPackage] {
			continue
		}
		isMagpieBridge := a.Kind == store.AccountMagpiePlugin && isRealNpmPackage(a.PluginPackage)
		if !isMagpieBridge && a.BaseURL == "" {
			continue
		}
		eff := effectiveStatus(a, cfg, now)
		if eff == "exhausted" || eff == "cooldown" || eff == "disabled" {
			continue
		}

		pCfg := pluginConfigFor(st, a.PluginID)
		if a.PluginID != "" && !pCfg.Enabled {
			continue
		}
		effCfg := pCfg
		effCfg.Options = mergePluginOptions(pCfg.Options, a.PluginOptions)
		provTitle := a.ProviderName
		if provTitle == "" {
			provTitle = a.Label
		}
		freeProvider := strings.Contains(strings.ToLower(a.PluginPackage+" "+provTitle), "free")

		candModels := a.Models
		if len(candModels) == 0 || (len(candModels) == 1 && candModels[0] == "*") {
			if a.PluginID != "" {
				if pl, ok := d.findInstalledPlugin(a.PluginID); ok && len(pl.Models) > 0 {
					candModels = pl.Models
				}
			}
		}
		allowed := filterModelsByPluginConfig(candModels, effCfg, provTitle, freeProvider, true)
		if len(allowed) == 0 {
			continue
		}

		mappedModel := pickBestAliasModel(lowReq, preferredClaudeTarget, allowed)
		if mappedModel == "" {
			continue
		}

		proto := a.WireProtocol
		if proto == "" {
			proto = seams.WireOpenAIChat
		}
		drvID := a.DriverID
		if drvID == "" {
			if isMagpieBridge {
				drvID = "magpie_bridge"
			} else {
				drvID = "native_http"
			}
		}
		var meta map[string]string
		if drvID == "magpie_bridge" || a.PluginPackage != "" {
			meta = map[string]string{
				"plugin_package": a.PluginPackage,
				"sub_provider":   a.SubProvider,
			}
			if len(effCfg.Options) > 0 {
				if rawOpts, err := json.Marshal(effCfg.Options); err == nil {
					meta["plugin_options"] = string(rawOpts)
				}
			}
		}
		trust := seams.TrustBuiltin
		if a.PluginID != "" {
			trust = seams.TrustCloudSigned
		}
		targets = append(targets, seams.UpstreamTarget{
			ID:             accountTargetPrefix + a.ID,
			Name:           a.Label,
			DriverID:       drvID,
			Tier:           seams.PoolOfficial,
			WireProtocol:   proto,
			BaseURL:        a.BaseURL,
			APIKey:         a.Token,
			UpstreamModel:  mappedModel,
			Priority:       50 + idx,
			Weight:         100,
			QuotaRemaining: max(0.01, a.QuotaRatio),
			QuotaResetAt:   a.ResetAt,
			PluginID:       a.PluginID,
			PluginTrust:    trust,
			Metadata:       meta,
		})
	}
	return targets
}

func (d *Daemon) readClaudeTargetModelHint() string {
	raw, err := os.ReadFile(d.homeDir() + "/.claude/settings.json")
	if err != nil {
		return ""
	}
	var obj struct {
		Env map[string]string `json:"env"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	return strings.TrimSpace(obj.Env["OWLAY_CLAUDE_TARGET_MODEL"])
}

func pickBestAliasModel(lowReq, preferred string, allowed []string) string {
	if preferred != "" && slices.Contains(allowed, preferred) {
		return preferred
	}
	var tierPrefs []string
	switch {
	case strings.Contains(lowReq, "haiku") || strings.Contains(lowReq, "fast") || strings.Contains(lowReq, "flash") || strings.Contains(lowReq, "mini"):
		tierPrefs = []string{"fast-model", "deepseek-v4.1-flash", "hy4flash-free", "hy4-flash-free", "hy4flash", "glm-5.3-flash", "kimi-k3.2-flash", "minimax-m3.1-flash"}
	case strings.Contains(lowReq, "opus") || strings.Contains(lowReq, "deep") || strings.Contains(lowReq, "pro"):
		tierPrefs = []string{"deep-model", "deepseek-v4-pro", "glm-5.4", "qwen4-max", "kimi-k3.1-pro", "minimax-m4", "balanced-model", "deepseek-v4.1-flash", "hy4flash-free", "hy4-flash-free"}
	default:
		tierPrefs = []string{"balanced-model", "deepseek-v4-pro", "glm-5.4", "deepseek-v4.1-flash", "kimi-k3.2-flash", "qwen4-max", "hy4flash-free", "hy4-flash-free"}
	}
	for _, want := range tierPrefs {
		if slices.Contains(allowed, want) {
			return want
		}
	}
	return allowed[0]
}

// recordExecution ingests real invocation telemetry into TelemetryStore,
// deducts consumed tokens from the routed AccountSlot, and performs automatic account switching
// whenever remaining tokens drop below threshold or an account hits 402/429/401/5xx.
func (d *Daemon) recordExecution(rep pipeline.ExecuteReport) {
	totalIn := rep.Usage.InputTokens
	cacheRead := rep.Usage.CacheReadTokens
	cacheWrite := rep.Usage.CacheCreation5mTokens + rep.Usage.CacheCreation1hTokens
	if totalIn < cacheRead {
		totalIn = cacheRead + rep.Usage.InputTokens
	}
	var hitRate float64
	if denom := totalIn + cacheWrite; denom > 0 && cacheRead > 0 {
		hitRate = min(100.0, float64(cacheRead)*100.0/float64(denom))
	}

	var tps float64
	genMs := rep.DurationMillis - rep.TTFTMillis
	if genMs <= 0 {
		genMs = rep.DurationMillis
	}
	if rep.Usage.OutputTokens >= 12 && genMs >= 150 {
		tps = float64(rep.Usage.OutputTokens) / (float64(genMs) / 1000.0)
	}

	costUSD := store.EstimateModelCostUSD(rep.Model, totalIn, cacheRead, rep.Usage.OutputTokens)
	acctID := ""
	if strings.HasPrefix(rep.TargetID, accountTargetPrefix) {
		acctID = strings.TrimPrefix(rep.TargetID, accountTargetPrefix)
	}
	providerName := d.resolveTelemetryProviderName(acctID, rep.TargetID, rep.TargetName)

	d.Telemetry.Append(store.TelemetryRecord{
		ID:             rep.RequestID,
		Source:         inferClientSource(rep.Headers, rep.IngressProto),
		Model:          rep.Model,
		ProviderName:   providerName,
		AccountID:      acctID,
		AccountLabel:   rep.TargetName,
		InputTokens:    totalIn,
		CacheReadTok:   cacheRead,
		CacheWriteTok:  cacheWrite,
		OutputTokens:   rep.Usage.OutputTokens,
		CacheHitRate:   hitRate,
		CostUSD:        costUSD,
		TTFTMillis:     rep.TTFTMillis,
		DurationMillis: rep.DurationMillis,
		TokensPerSec:   tps,
		StatusCode:     rep.StatusCode,
		Success:        rep.Success,
		ErrorMsg:       rep.ErrorMsg,
		CreatedAt:      rep.CreatedAt,
	})

	if acctID == "" {
		return
	}
	d.applyAccountUsageAndAutoSwitch(acctID, totalIn+rep.Usage.OutputTokens, costUSD, rep.StatusCode, rep.Success, rep.ErrorMsg)
}

func (d *Daemon) resolveTelemetryProviderName(acctID, targetID, targetName string) string {
	st := d.Store.Snapshot()
	if acctID != "" {
		for _, a := range st.Accounts {
			if a.ID == acctID {
				if p := strings.TrimSpace(a.ProviderName); p != "" {
					return p
				}
				if l := strings.TrimSpace(a.Label); l != "" {
					return l
				}
				break
			}
		}
	}
	if targetID == "cloud" {
		return "OwlayAI 云端"
	}
	for _, lp := range st.LocalProviders {
		if lp.ID == targetID {
			if n := strings.TrimSpace(lp.Name); n != "" {
				return n
			}
			break
		}
	}
	if s := strings.TrimSpace(targetName); s != "" {
		return s
	}
	return "本地网关"
}

func (d *Daemon) applyAccountUsageAndAutoSwitch(acctID string, usedTokens int64, costUSD float64, statusCode int, success bool, errMsg string) {
	now := time.Now()
	var refreshMagpieSlot *store.AccountSlot
	_ = d.Store.Update(func(s *store.State) error {
		cfg := s.AutoSwitch
		idx := -1
		for i := range s.Accounts {
			if s.Accounts[i].ID == acctID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil
		}

		acc := &s.Accounts[idx]
		acc.LastUsedAt = now.UTC()
		needSwitchReason := ""
		isMagpieCreditAccount := acc.Kind == store.AccountMagpiePlugin && isRealNpmPackage(acc.PluginPackage)

		if success {
			acc.RequestsServed++
			acc.LastError = ""
			if isMagpieCreditAccount {
				// Real Magpie subscription plugins track quota in provider-specific credits/windows
				// (e.g. WorkBuddy's 4,800 credits), NOT 1:1 LLM tokens! Never subtract raw LLM tokens
				// from credit totals; instead schedule a throttled live `/magpie/usage` refresh.
				if time.Since(acc.LastSyncedAt) >= 20*time.Second {
					cp := *acc
					refreshMagpieSlot = &cp
				}
			} else if usedTokens > 0 {
				acc.QuotaUsedTokens += usedTokens
				if acc.QuotaTotalTokens > 0 {
					acc.QuotaRemainingTokens = max(int64(0), acc.QuotaTotalTokens-acc.QuotaUsedTokens)
					acc.QuotaRatio = clampRatio(acc.QuotaRemainingTokens, acc.QuotaTotalTokens)
				}
			}
			if costUSD > 0 && acc.BalanceMicro > 0 {
				deductMicro := int64(costUSD * 1_000_000)
				acc.BalanceMicro = max(int64(0), acc.BalanceMicro-deductMicro)
			}
			acc.Status = effectiveStatus(*acc, cfg, now)
			if cfg.Enabled && (acc.Status == "low_quota" || acc.Status == "exhausted") {
				needSwitchReason = fmt.Sprintf("剩余额度 %.1f%% (%s token) 触发自动切号阈值",
					acc.QuotaRatio*100, formatCompactInt(acc.QuotaRemainingTokens))
			}
		} else {
			acc.ErrorCount++
			acc.LastError = fmt.Sprintf("HTTP %d: %s", statusCode, truncateStr(errMsg, 80))
			if cfg.Enabled && cfg.SwitchOnError {
				if statusCode == http.StatusPaymentRequired {
					acc.QuotaRemainingTokens = 0
					acc.QuotaRatio = 0
					acc.Status = "exhausted"
					needSwitchReason = "账号额度耗尽 (HTTP 402)"
				} else if statusCode == http.StatusTooManyRequests || statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden || statusCode >= 500 {
					cool := time.Duration(max(15, cfg.CooldownSeconds)) * time.Second
					acc.CooldownUntil = now.Add(cool)
					acc.Status = "cooldown"
					needSwitchReason = fmt.Sprintf("上游触发限流/异常 (HTTP %d)，自动冷却 %ds", statusCode, int(cool.Seconds()))
				}
			}
		}

		if needSwitchReason != "" {
			// Select best healthy replacement account
			bestIdx := -1
			for i := range s.Accounts {
				if i == idx {
					continue
				}
				if effectiveStatus(s.Accounts[i], cfg, now) != "active" {
					continue
				}
				if bestIdx < 0 || s.Accounts[i].QuotaRemainingTokens > s.Accounts[bestIdx].QuotaRemainingTokens {
					bestIdx = i
				}
			}
			if bestIdx >= 0 {
				nextAcc := s.Accounts[bestIdx]
				s.AutoSwitch.ActiveAccountID = nextAcc.ID
				if nextAcc.Kind == store.AccountOwlayCloud && nextAcc.Token != "" {
					s.CloudURL = nextAcc.BaseURL
					s.LinkToken = nextAcc.Token
					s.AccountEmail = nextAcc.Email
					s.DeviceID = nextAcc.DeviceID
					s.ActiveWorkspaceID = nextAcc.WorkspaceID
				}
				appendSwitchEvent(&s.SwitchHistory, store.AccountSwitchEvent{
					Timestamp: now.UTC(),
					FromID:    acc.ID,
					FromLabel: acc.Label,
					ToID:      nextAcc.ID,
					ToLabel:   nextAcc.Label,
					Reason:    needSwitchReason,
				})
			}
		}
		return nil
	})

	if refreshMagpieSlot != nil {
		slot := *refreshMagpieSlot
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			synced, err := d.RefreshMagpieAccountQuota(ctx, slot)
			if err != nil {
				return
			}
			_ = d.Store.Update(func(s *store.State) error {
				for i := range s.Accounts {
					if s.Accounts[i].ID == slot.ID {
						s.Accounts[i].QuotaTotalTokens = synced.QuotaTotalTokens
						s.Accounts[i].QuotaRemainingTokens = synced.QuotaRemainingTokens
						s.Accounts[i].QuotaUsedTokens = synced.QuotaUsedTokens
						s.Accounts[i].QuotaRatio = synced.QuotaRatio
						s.Accounts[i].QuotaDetail = synced.QuotaDetail
						s.Accounts[i].QuotaWindows = synced.QuotaWindows
						if synced.PlanLabel != "" {
							s.Accounts[i].PlanLabel = synced.PlanLabel
						}
						if !synced.ResetAt.IsZero() {
							s.Accounts[i].ResetAt = synced.ResetAt
						}
						s.Accounts[i].LastSyncedAt = synced.LastSyncedAt
						s.Accounts[i].Status = effectiveStatus(s.Accounts[i], s.AutoSwitch, time.Now())
						break
					}
				}
				return nil
			})
		}()
	}
}

func fetchCloudSlotQuota(ctx context.Context, slot store.AccountSlot) (store.AccountSlot, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(slot.BaseURL, "/")+"/api/v1/link/sync", nil)
	if err != nil {
		return slot, false, err
	}
	req.Header.Set("Authorization", "Bearer "+slot.Token)
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return slot, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return slot, false, fmt.Errorf("云端额度查询失败 (%d)", resp.StatusCode)
	}
	var payload struct {
		Account struct {
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Tier        string `json:"tier"`
		} `json:"account"`
		ActiveWorkspace struct {
			ID             string `json:"id"`
			EnterpriseLock bool   `json:"enterprise_lock"`
		} `json:"active_workspace"`
		Wallet struct {
			PermanentMicro         int64 `json:"permanent_micro"`
			PromoMicro             int64 `json:"promo_micro"`
			ReservedMicro          int64 `json:"reserved_micro"`
			AvailableEarningsMicro int64 `json:"available_earnings_micro"`
		} `json:"wallet"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return slot, false, err
	}
	availMicro := max(int64(0), payload.Wallet.PermanentMicro+payload.Wallet.PromoMicro-payload.Wallet.ReservedMicro)
	slot.BalanceMicro = availMicro
	slot.EarningsMicro = payload.Wallet.AvailableEarningsMicro
	if payload.Account.Tier != "" {
		slot.Tier = payload.Account.Tier
	}
	if payload.Account.Email != "" {
		slot.Email = payload.Account.Email
	}
	if payload.ActiveWorkspace.ID != "" {
		slot.WorkspaceID = payload.ActiveWorkspace.ID
	}
	// Map USD credit balance to approximate token budget ($1 ≈ 500K blended tokens) so cloud & subscription quotas share a unified bar.
	estRemainingTokens := (availMicro * 500_000) / 1_000_000
	if estRemainingTokens > slot.QuotaTotalTokens {
		slot.QuotaTotalTokens = estRemainingTokens
	}
	if slot.QuotaTotalTokens <= 0 {
		slot.QuotaTotalTokens = max(int64(1_000_000), estRemainingTokens)
	}
	slot.QuotaRemainingTokens = estRemainingTokens
	slot.QuotaUsedTokens = max(int64(0), slot.QuotaTotalTokens-slot.QuotaRemainingTokens)
	slot.QuotaRatio = clampRatio(slot.QuotaRemainingTokens, slot.QuotaTotalTokens)
	slot.LastSyncedAt = time.Now().UTC()
	return slot, payload.ActiveWorkspace.EnterpriseLock, nil
}

func inferClientSource(h http.Header, proto seams.WireProtocol) string {
	if h != nil {
		if explicit := strings.TrimSpace(h.Get("X-Owlay-Client")); explicit != "" {
			return explicit
		}
		ua := strings.ToLower(h.Get("User-Agent"))
		switch {
		case strings.Contains(ua, "claude"):
			return "Claude Code"
		case strings.Contains(ua, "codex"):
			return "Codex CLI"
		case strings.Contains(ua, "opencode"):
			return "OpenCode"
		case strings.Contains(ua, "dsh") || strings.Contains(ua, "deepseek"):
			return "DSH"
		case strings.Contains(ua, "cursor"):
			return "Cursor"
		}
	}
	switch proto {
	case seams.WireAnthropic:
		return "本地会话"
	case seams.WireOpenAIResponses:
		return "Codex CLI"
	default:
		return "本地会话"
	}
}

func upsertAccountSlot(list *[]store.AccountSlot, item store.AccountSlot) {
	for i := range *list {
		if (*list)[i].ID == item.ID {
			(*list)[i] = item
			return
		}
	}
	*list = append(*list, item)
}

func appendSwitchEvent(list *[]store.AccountSwitchEvent, ev store.AccountSwitchEvent) {
	*list = append([]store.AccountSwitchEvent{ev}, *list...)
	if len(*list) > 50 {
		*list = (*list)[:50]
	}
}

func clampRatio(rem, total int64) float64 {
	if total <= 0 {
		return 0
	}
	r := float64(rem) / float64(total)
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return r
}

func compareInt64Desc(a, b int64) int {
	if a > b {
		return -1
	}
	if a < b {
		return 1
	}
	return 0
}

func shortHash(s string) string {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return fmt.Sprintf("%08x", h)
}

func formatCompactInt(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func truncateStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "…"
}
