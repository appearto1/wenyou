package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"mtsec/kernel/seams"
	"mtsec/link/internal/store"
)

// ModelModality constants classify every model into its functional modality bucket.
const (
	ModalityChat  = "chat"
	ModalityImage = "image"
	ModalityVideo = "video"
	ModalitySTT   = "stt"
	ModalityTTS   = "tts"
)

// ModelProviderOffer describes one provider/account offering a given model inside OwlayAI Link.
type ModelProviderOffer struct {
	GroupID      string  `json:"group_id"`
	GroupName    string  `json:"group_name"`
	ProviderName string  `json:"provider_name"`
	PluginID     string  `json:"plugin_id,omitempty"`
	AccountID    string  `json:"account_id,omitempty"`
	AccountLabel string  `json:"account_label,omitempty"`
	SourceKind   string  `json:"source_kind"` // "magpie_plugin" | "api_provider" | "local_provider" | "cloud"
	Free         bool    `json:"free"`
	QuotaRatio   float64 `json:"quota_ratio"` // -1 if unknown/cloud
	PlanLabel    string  `json:"plan_label,omitempty"`
	Status       string  `json:"status"` // "active" | "low_quota" | "cooldown" | "exhausted"
	RoutingOnly  bool    `json:"routing_only,omitempty"`
}

// AggregatedModel represents one model ID aggregated across all providers offering it.
type AggregatedModel struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	FamilyID     string               `json:"family_id"`
	FamilyLabel  string               `json:"family_label"`
	Modality     string               `json:"modality"`
	ContextLimit int                  `json:"context_limit"`
	OutputLimit  int                  `json:"output_limit"`
	SupportsImg  bool                 `json:"supports_img"`
	HasFree      bool                 `json:"has_free"`
	Offers       []ModelProviderOffer `json:"offers"`
}

// FamilyModelGroup groups aggregated models by model vendor/family (DeepSeek, Claude, GPT, Gemini, etc.).
type FamilyModelGroup struct {
	FamilyID    string            `json:"family_id"`
	FamilyLabel string            `json:"family_label"`
	Models      []AggregatedModel `json:"models"`
}

func pluginConfigFor(st store.State, pluginID string) store.PluginConfig {
	if pluginID != "" && st.PluginConfigs != nil {
		if cfg, ok := st.PluginConfigs[pluginID]; ok {
			return cfg
		}
	}
	return store.PluginConfig{
		Enabled:         true,
		ModelFilterMode: "all",
	}
}

func isBoolOptionTrue(opts map[string]any, key string) bool {
	if len(opts) == 0 {
		return false
	}
	v, ok := opts[key]
	if !ok {
		return false
	}
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return strings.EqualFold(strings.TrimSpace(b), "true") || strings.TrimSpace(b) == "1"
	case float64:
		return b != 0
	case int:
		return b != 0
	default:
		return false
	}
}

func mergePluginOptions(cfgOpts, accOpts map[string]any) map[string]any {
	if len(cfgOpts) == 0 && len(accOpts) == 0 {
		return nil
	}
	out := make(map[string]any, len(cfgOpts)+len(accOpts))
	for k, v := range accOpts {
		out[k] = v
	}
	// PluginConfig is the live governance source of truth; override older per-account snapshot.
	for k, v := range cfgOpts {
		out[k] = v
	}
	return out
}

// filterModelsByPluginConfig merges plugin custom models and applies selection + free_only rules.
func filterModelsByPluginConfig(rawModels []string, cfg store.PluginConfig, providerName string, freeProvider bool, chatOnly bool) []string {
	merged := make([]string, 0, len(rawModels)+len(cfg.CustomModels))
	seen := make(map[string]bool, len(rawModels)+len(cfg.CustomModels))
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m == "" || m == "*" || seen[m] {
			return
		}
		seen[m] = true
		merged = append(merged, m)
	}
	for _, m := range rawModels {
		add(m)
	}
	for _, m := range cfg.CustomModels {
		add(m)
	}

	selectedSet := make(map[string]bool, len(cfg.SelectedModels))
	for _, m := range cfg.SelectedModels {
		selectedSet[strings.TrimSpace(m)] = true
	}
	freeOnly := isBoolOptionTrue(cfg.Options, "free_only")

	out := make([]string, 0, len(merged))
	for _, m := range merged {
		if chatOnly && isNonChatUtilityModel(m) {
			continue
		}
		if cfg.SelectionSaved && !selectedSet[m] {
			continue
		}
		if freeOnly && !(freeProvider || isFreeModelID(m, providerName)) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// GroupedModels builds OwlayAI Link's live, routable chat model catalog grouped cleanly by
// provider / plugin source (e.g. "OwlayAI · WorkBuddy", "OwlayAI · ZCode", "OwlayAI · 云端算力池"),
// respecting per-plugin enablement, model selection checklists, routing-only flags, and `free_only`.
func (d *Daemon) GroupedModels(ctx context.Context) []seams.AgentModelGroup {
	st := d.Store.Snapshot()
	killMap := make(map[string]bool, len(st.CloudKillList))
	for _, k := range st.CloudKillList {
		killMap[k] = true
	}

	groupOrder := make([]string, 0, 8)
	groupMap := make(map[string]*seams.AgentModelGroup)
	groupModelSeen := make(map[string]map[string]bool)

	addModel := func(groupID, groupName, sourceKind, providerName, rawModel string, forceFree bool) {
		mID := strings.TrimSpace(rawModel)
		if mID == "" || mID == "*" || isNonChatUtilityModel(mID) {
			return
		}
		grp, exists := groupMap[groupID]
		if !exists {
			grp = &seams.AgentModelGroup{
				ID:         groupID,
				Name:       groupName,
				SourceKind: sourceKind,
			}
			groupMap[groupID] = grp
			groupModelSeen[groupID] = make(map[string]bool)
			groupOrder = append(groupOrder, groupID)
		}
		if groupModelSeen[groupID][mID] {
			return
		}
		groupModelSeen[groupID][mID] = true
		isFree := forceFree || isFreeModelID(mID, providerName)
		ctxLim, outLim := inferModelLimits(mID)
		grp.Models = append(grp.Models, seams.AgentModelEntry{
			ID:           mID,
			Name:         prettifyModelName(mID),
			GroupID:      groupID,
			GroupName:    groupName,
			ProviderName: providerName,
			Free:         isFree,
			ContextLimit: ctxLim,
			OutputLimit:  outLim,
			SupportsImg:  supportsVisionModel(mID),
		})
	}

	// 1. Local & Magpie Plugin Accounts (available in local & hybrid modes when not enterprise-locked)
	if !st.EnterpriseLock && st.Mode != store.ModeCloud {
		for _, acc := range st.Accounts {
			if !acc.Enabled || acc.Kind == store.AccountOwlayCloud {
				continue
			}
			if acc.PluginID != "" && killMap[acc.PluginID] {
				continue
			}
			if acc.PluginPackage != "" && killMap[acc.PluginPackage] {
				continue
			}
			cfg := pluginConfigFor(st, acc.PluginID)
			if acc.PluginID != "" {
				if !cfg.Enabled || cfg.RoutingOnly {
					continue
				}
			}
			provTitle := strings.TrimSpace(acc.ProviderName)
			if provTitle == "" {
				provTitle = strings.TrimSpace(acc.Label)
			}
			if provTitle == "" {
				provTitle = "本地账号"
			}
			slugBase := acc.SubProvider
			if slugBase == "" {
				slugBase = provTitle
			}
			gid := "owlay_" + sanitizeSlug(slugBase)
			gname := "OwlayAI · " + provTitle
			freeProvider := strings.Contains(strings.ToLower(acc.PluginPackage+" "+provTitle), "free")

			models := acc.Models
			// Fallback to installed plugin's declared models if account has wildcard only.
			if len(models) == 0 || (len(models) == 1 && models[0] == "*") {
				if acc.PluginID != "" {
					if pl, ok := d.findInstalledPlugin(acc.PluginID); ok && len(pl.Models) > 0 {
						models = pl.Models
					}
				}
			}
			if acc.PluginID != "" {
				// Merge effective options from PluginConfig + account snapshot
				effCfg := cfg
				effCfg.Options = mergePluginOptions(cfg.Options, acc.PluginOptions)
				models = filterModelsByPluginConfig(models, effCfg, provTitle, freeProvider, true)
			}
			for _, m := range models {
				addModel(gid, gname, string(acc.Kind), provTitle, m, freeProvider)
			}
		}

		// 2. Direct Local Providers
		for _, lp := range st.LocalProviders {
			if !lp.Enabled {
				continue
			}
			if lp.PluginID != "" && killMap[lp.PluginID] {
				continue
			}
			provTitle := strings.TrimSpace(lp.Name)
			if provTitle == "" {
				provTitle = lp.ID
			}
			gid := "owlay_" + sanitizeSlug(lp.ID)
			gname := "OwlayAI · " + provTitle
			for _, m := range lp.Models {
				addModel(gid, gname, "local_provider", provTitle, m, false)
			}
		}
	}

	// 3. OwlayAI Cloud Relay Models (only when logged into Cloud AND in cloud/hybrid/enterprise mode)
	hasCloudCred := st.LinkToken != ""
	if !hasCloudCred {
		for _, acc := range st.Accounts {
			if acc.Enabled && acc.Kind == store.AccountOwlayCloud && acc.Token != "" {
				hasCloudCred = true
				break
			}
		}
	}
	if hasCloudCred && (st.EnterpriseLock || st.Mode == store.ModeCloud || st.Mode == store.ModeHybrid) {
		cloudModels := d.fetchCachedCloudModels(ctx, st.CloudURL)
		for _, cm := range cloudModels {
			owner := strings.TrimSpace(cm.OwnedBy)
			if owner == "" {
				owner = "云端算力池"
			}
			gid := "owlay_cloud_" + sanitizeSlug(owner)
			gname := "OwlayAI 云端 · " + prettifyVendorName(owner)
			addModel(gid, gname, "cloud", owner, cm.ID, isFreeModelID(cm.ID, owner))
		}
	}

	out := make([]seams.AgentModelGroup, 0, len(groupOrder))
	for _, gid := range groupOrder {
		if grp := groupMap[gid]; grp != nil && len(grp.Models) > 0 {
			slices.SortFunc(grp.Models, func(a, b seams.AgentModelEntry) int {
				return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
			})
			out = append(out, *grp)
		}
	}
	return out
}

// AgentExportGroups builds the model groups pushed into external Coding Agents (OpenCode / Codex / Grok).
// Defaults to grouping by provider ("provider") so users clearly see which provider/free tier serves each model,
// with an opt-in switch to group by model vendor family ("family").
func (d *Daemon) AgentExportGroups(ctx context.Context) []seams.AgentModelGroup {
	providerGroups := d.GroupedModels(ctx)
	st := d.Store.Snapshot()
	if st.AgentExportGrouping != "family" {
		return providerGroups
	}

	famGroups := make(map[string]*seams.AgentModelGroup)
	famSeen := make(map[string]map[string]bool)
	for _, pg := range providerGroups {
		for _, m := range pg.Models {
			famID, famLabel := InferModelFamily(m.ID)
			gid := "owlay_fam_" + famID
			grp, ok := famGroups[famID]
			if !ok {
				grp = &seams.AgentModelGroup{
					ID:         gid,
					Name:       "OwlayAI · " + famLabel,
					SourceKind: "family",
				}
				famGroups[famID] = grp
				famSeen[famID] = make(map[string]bool)
			}
			if famSeen[famID][m.ID] {
				// Promote free badge if ANY provider offers this model free
				if m.Free {
					for i := range grp.Models {
						if grp.Models[i].ID == m.ID {
							grp.Models[i].Free = true
							break
						}
					}
				}
				continue
			}
			famSeen[famID][m.ID] = true
			entry := m
			entry.GroupID = gid
			entry.GroupName = grp.Name
			grp.Models = append(grp.Models, entry)
		}
	}

	out := make([]seams.AgentModelGroup, 0, len(famGroups))
	for _, famID := range familyDisplayOrder() {
		if grp, ok := famGroups[famID]; ok && len(grp.Models) > 0 {
			slices.SortFunc(grp.Models, func(a, b seams.AgentModelEntry) int {
				return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
			})
			out = append(out, *grp)
		}
	}
	return out
}

// FamilyAggregatedModels returns all active Link models (across chat/image/video/stt/tts) aggregated by
// model vendor family, listing every provider/account offering the same model side-by-side.
func (d *Daemon) FamilyAggregatedModels(ctx context.Context) []FamilyModelGroup {
	st := d.Store.Snapshot()
	now := time.Now()
	killMap := make(map[string]bool, len(st.CloudKillList))
	for _, k := range st.CloudKillList {
		killMap[k] = true
	}

	modelMap := make(map[string]*AggregatedModel)
	offerSeen := make(map[string]map[string]bool)

	addOffer := func(rawModel string, offer ModelProviderOffer) {
		mID := strings.TrimSpace(rawModel)
		if mID == "" || mID == "*" || isEmbeddingOrRerank(mID) {
			return
		}
		am, exists := modelMap[mID]
		if !exists {
			famID, famLabel := InferModelFamily(mID)
			ctxLim, outLim := inferModelLimits(mID)
			am = &AggregatedModel{
				ID:           mID,
				Name:         prettifyModelName(mID),
				FamilyID:     famID,
				FamilyLabel:  famLabel,
				Modality:     ClassifyModelModality(mID),
				ContextLimit: ctxLim,
				OutputLimit:  outLim,
				SupportsImg:  supportsVisionModel(mID),
			}
			modelMap[mID] = am
			offerSeen[mID] = make(map[string]bool)
		}
		dedupKey := offer.AccountID
		if dedupKey == "" {
			dedupKey = offer.GroupID
		}
		if offerSeen[mID][dedupKey] {
			return
		}
		offerSeen[mID][dedupKey] = true
		if offer.Free {
			am.HasFree = true
		}
		am.Offers = append(am.Offers, offer)
	}

	// 1. Local & Magpie Plugin Accounts
	if !st.EnterpriseLock && st.Mode != store.ModeCloud {
		for _, acc := range st.Accounts {
			if !acc.Enabled || acc.Kind == store.AccountOwlayCloud {
				continue
			}
			if acc.PluginID != "" && killMap[acc.PluginID] {
				continue
			}
			if acc.PluginPackage != "" && killMap[acc.PluginPackage] {
				continue
			}
			cfg := pluginConfigFor(st, acc.PluginID)
			if acc.PluginID != "" && !cfg.Enabled {
				continue
			}
			provTitle := strings.TrimSpace(acc.ProviderName)
			if provTitle == "" {
				provTitle = strings.TrimSpace(acc.Label)
			}
			if provTitle == "" {
				provTitle = "本地账号"
			}
			slugBase := acc.SubProvider
			if slugBase == "" {
				slugBase = provTitle
			}
			gid := "owlay_" + sanitizeSlug(slugBase)
			gname := "OwlayAI · " + provTitle
			freeProvider := strings.Contains(strings.ToLower(acc.PluginPackage+" "+provTitle), "free")

			models := acc.Models
			if len(models) == 0 || (len(models) == 1 && models[0] == "*") {
				if acc.PluginID != "" {
					if pl, ok := d.findInstalledPlugin(acc.PluginID); ok && len(pl.Models) > 0 {
						models = pl.Models
					}
				}
			}
			if acc.PluginID != "" {
				effCfg := cfg
				effCfg.Options = mergePluginOptions(cfg.Options, acc.PluginOptions)
				models = filterModelsByPluginConfig(models, effCfg, provTitle, freeProvider, false)
			}
			effStatus := effectiveStatus(acc, st.AutoSwitch, now)
			plan := acc.PlanLabel
			if plan == "" {
				plan = acc.Tier
			}
			for _, m := range models {
				addOffer(m, ModelProviderOffer{
					GroupID:      gid,
					GroupName:    gname,
					ProviderName: provTitle,
					PluginID:     acc.PluginID,
					AccountID:    acc.ID,
					AccountLabel: acc.Label,
					SourceKind:   string(acc.Kind),
					Free:         freeProvider || isFreeModelID(m, provTitle),
					QuotaRatio:   acc.QuotaRatio,
					PlanLabel:    plan,
					Status:       effStatus,
					RoutingOnly:  cfg.RoutingOnly,
				})
			}
		}

		// 2. Direct Local Providers
		for _, lp := range st.LocalProviders {
			if !lp.Enabled {
				continue
			}
			if lp.PluginID != "" && killMap[lp.PluginID] {
				continue
			}
			provTitle := strings.TrimSpace(lp.Name)
			if provTitle == "" {
				provTitle = lp.ID
			}
			gid := "owlay_" + sanitizeSlug(lp.ID)
			for _, m := range lp.Models {
				addOffer(m, ModelProviderOffer{
					GroupID:      gid,
					GroupName:    "OwlayAI · " + provTitle,
					ProviderName: provTitle,
					PluginID:     lp.PluginID,
					SourceKind:   "local_provider",
					Free:         isFreeModelID(m, provTitle),
					QuotaRatio:   lp.QuotaRemaining,
					Status:       "active",
				})
			}
		}
	}

	// 3. OwlayAI Cloud Relay Models
	hasCloudCred := st.LinkToken != ""
	if !hasCloudCred {
		for _, acc := range st.Accounts {
			if acc.Enabled && acc.Kind == store.AccountOwlayCloud && acc.Token != "" {
				hasCloudCred = true
				break
			}
		}
	}
	if hasCloudCred && (st.EnterpriseLock || st.Mode == store.ModeCloud || st.Mode == store.ModeHybrid) {
		cloudModels := d.fetchCachedCloudModels(ctx, st.CloudURL)
		for _, cm := range cloudModels {
			owner := strings.TrimSpace(cm.OwnedBy)
			if owner == "" {
				owner = "云端算力池"
			}
			gid := "owlay_cloud_" + sanitizeSlug(owner)
			addOffer(cm.ID, ModelProviderOffer{
				GroupID:      gid,
				GroupName:    "OwlayAI 云端 · " + prettifyVendorName(owner),
				ProviderName: "云端 · " + prettifyVendorName(owner),
				SourceKind:   "cloud",
				Free:         isFreeModelID(cm.ID, owner),
				QuotaRatio:   -1,
				PlanLabel:    "云端中转",
				Status:       "active",
			})
		}
	}

	famBuckets := make(map[string]*FamilyModelGroup)
	for _, am := range modelMap {
		// Sort offers: active+free first, then active+higher quota, then others
		slices.SortFunc(am.Offers, func(a, b ModelProviderOffer) int {
			aActive := a.Status == "active"
			bActive := b.Status == "active"
			if aActive != bActive {
				if aActive {
					return -1
				}
				return 1
			}
			if a.Free != b.Free {
				if a.Free {
					return -1
				}
				return 1
			}
			if a.QuotaRatio != b.QuotaRatio {
				if a.QuotaRatio > b.QuotaRatio {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(a.ProviderName), strings.ToLower(b.ProviderName))
		})
		fg, ok := famBuckets[am.FamilyID]
		if !ok {
			fg = &FamilyModelGroup{
				FamilyID:    am.FamilyID,
				FamilyLabel: am.FamilyLabel,
			}
			famBuckets[am.FamilyID] = fg
		}
		fg.Models = append(fg.Models, *am)
	}

	out := make([]FamilyModelGroup, 0, len(famBuckets))
	for _, famID := range familyDisplayOrder() {
		if fg, ok := famBuckets[famID]; ok && len(fg.Models) > 0 {
			slices.SortFunc(fg.Models, func(a, b AggregatedModel) int {
				if a.HasFree != b.HasFree {
					if a.HasFree {
						return -1
					}
					return 1
				}
				return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
			})
			out = append(out, *fg)
		}
	}
	return out
}

// DiscoverablePluginModels gathers every candidate model ID for an installed plugin
// (combining inspect result, manifest models, logged-in account models, and custom models).
func (d *Daemon) DiscoverablePluginModels(pluginID string, inspected *MagpieInspectResult) []string {
	st := d.Store.Snapshot()
	seen := make(map[string]bool)
	var out []string
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m == "" || m == "*" || seen[m] {
			return
		}
		seen[m] = true
		out = append(out, m)
	}
	if inspected != nil {
		for _, pr := range inspected.Providers {
			for _, m := range pr.Models {
				add(m)
			}
		}
	}
	for _, acc := range st.Accounts {
		if acc.PluginID == pluginID {
			for _, m := range acc.Models {
				add(m)
			}
		}
	}
	for _, pl := range st.InstalledPlugins {
		if pl.ID == pluginID {
			for _, m := range pl.Models {
				add(m)
			}
		}
	}
	if cfg, ok := st.PluginConfigs[pluginID]; ok {
		for _, m := range cfg.CustomModels {
			add(m)
		}
		for _, m := range cfg.SelectedModels {
			add(m)
		}
	}
	return out
}

// FlatModels returns all models across every active group (deduplicated by group+id).
func (d *Daemon) FlatModels(ctx context.Context) []seams.AgentModelEntry {
	groups := d.GroupedModels(ctx)
	var out []seams.AgentModelEntry
	for _, g := range groups {
		out = append(out, g.Models...)
	}
	return out
}

// BestDefaultModel returns the preferred model if it exists in Link's live catalog,
// otherwise picks the best available chat model from the active catalog so launched Agents work immediately.
func (d *Daemon) BestDefaultModel(ctx context.Context, preferred string) string {
	groups := d.GroupedModels(ctx)
	preferred = strings.TrimSpace(preferred)
	if len(groups) == 0 {
		return preferred
	}
	if preferred != "" {
		// Exact match against any available model ID
		for _, g := range groups {
			for _, m := range g.Models {
				if m.ID == preferred {
					return preferred
				}
			}
		}
	}
	// Prefer recognizable flagship coding models if present in active catalog.
	priorities := []string{
		"claude-sonnet-4-6", "claude-opus-4-6", "gpt-5.4", "gpt-5.5",
		"deepseek-v4-pro", "deepseek-v4.1-flash", "deepseek-v4",
		"glm-5.4", "glm-5.3", "kimi-k3.2-flash", "qwen4-max",
		"balanced-model", "fast-model", "deep-model",
	}
	for _, want := range priorities {
		for _, g := range groups {
			for _, m := range g.Models {
				if m.ID == want {
					return m.ID
				}
			}
		}
	}
	return groups[0].Models[0].ID
}

func (d *Daemon) homeDir() string {
	if strings.TrimSpace(d.HomeDir) != "" {
		return d.HomeDir
	}
	h, _ := os.UserHomeDir()
	return h
}

// WireAgentWithModels wires a Coding Agent with OwlayAI Link's full live grouped model catalog
// and triggers hot-reload for running agents that support it (such as OpenCode Desktop v2).
func (d *Daemon) WireAgentWithModels(ctx context.Context, agentID, model string) (seams.AgentWiringStatus, error) {
	adp, ok := d.Adapters[agentID]
	if !ok {
		return seams.AgentWiringStatus{}, os.ErrNotExist
	}
	home := d.homeDir()
	st := d.Store.Snapshot()
	gatewayURL := "http://" + st.ListenAddr
	groups := d.AgentExportGroups(ctx)
	resolvedModel := d.BestDefaultModel(ctx, model)

	var err error
	if catAdp, ok := adp.(seams.AgentCatalogAdapter); ok {
		err = catAdp.WireWithCatalog(home, gatewayURL, "mtsec-local-link", resolvedModel, groups)
	} else {
		err = adp.Wire(home, gatewayURL, "mtsec-local-link", resolvedModel)
	}
	if err != nil {
		return seams.AgentWiringStatus{}, err
	}
	if agentID == "opencode" && d.HomeDir == "" {
		go reloadRunningOpenCode()
	}
	return adp.Detect(home), nil
}

// SyncWiredAgents re-publishes Link's updated grouped model catalog into every currently-wired Coding Agent
// (e.g. right after logging in a new Magpie plugin account, toggling accounts, or switching modes).
func (d *Daemon) SyncWiredAgents(ctx context.Context) int {
	home := d.homeDir()
	st := d.Store.Snapshot()
	gatewayURL := "http://" + st.ListenAddr
	groups := d.AgentExportGroups(ctx)
	synced := 0
	openCodeUpdated := false

	for id, adp := range d.Adapters {
		cur := adp.Detect(home)
		if !cur.Wired {
			continue
		}
		catAdp, ok := adp.(seams.AgentCatalogAdapter)
		if !ok {
			continue
		}
		// Extract bare model ID if active model is "provider/model"
		curModel := cur.ActiveModel
		if _, after, hasSlash := strings.Cut(curModel, "/"); hasSlash {
			curModel = after
		}
		resolved := d.BestDefaultModel(ctx, curModel)
		if err := catAdp.WireWithCatalog(home, gatewayURL, "mtsec-local-link", resolved, groups); err == nil {
			synced++
			if id == "opencode" {
				openCodeUpdated = true
			}
		}
	}
	if openCodeUpdated && d.HomeDir == "" {
		go reloadRunningOpenCode()
	}
	return synced
}

// DisconnectAgent restores a single Coding Agent's original configuration byte-for-byte from backup
// (removing newly-created files if none existed prior to OwlayAI Link) and hot-reloads OpenCode if applicable.
func (d *Daemon) DisconnectAgent(_ context.Context, agentID string) (seams.AgentWiringStatus, error) {
	adp, ok := d.Adapters[agentID]
	if !ok {
		return seams.AgentWiringStatus{}, os.ErrNotExist
	}
	home := d.homeDir()
	if err := adp.Disconnect(home); err != nil {
		return seams.AgentWiringStatus{}, err
	}
	if agentID == "opencode" && d.HomeDir == "" {
		go reloadRunningOpenCode()
	}
	return adp.Detect(home), nil
}

// DisconnectAllAgents restores EVERY wired or backed-up Coding Agent to its exact original pre-Link config.
func (d *Daemon) DisconnectAllAgents(_ context.Context) (int, error) {
	home := d.homeDir()
	restored := 0
	openCodeRestored := false
	var firstErr error
	for id, adp := range d.Adapters {
		st := adp.Detect(home)
		if !st.Wired && !st.HasBackup {
			continue
		}
		if err := adp.Disconnect(home); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		restored++
		if id == "opencode" {
			openCodeRestored = true
		}
	}
	if openCodeRestored && d.HomeDir == "" {
		go reloadRunningOpenCode()
	}
	return restored, firstErr
}

// reloadRunningOpenCode notifies any running OpenCode Desktop / background server to reload opencode.json immediately.
func reloadRunningOpenCode() {
	bin := findOpenCodeCLIBin()
	if bin == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, bin, "reload").Run()
}

func findOpenCodeCLIBin() string {
	if p, err := exec.LookPath("opencode"); err == nil && p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			for _, cand := range []string{
				filepath.Join(localAppData, "Programs", "@opencodedesktop", "resources", "opencode-cli.exe"),
				filepath.Join(localAppData, "Programs", "OpenCode", "resources", "opencode-cli.exe"),
			} {
				if info, err := os.Stat(cand); err == nil && !info.IsDir() {
					return cand
				}
			}
		}
	}
	return ""
}

type cachedCloudModel struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by"`
}

func (d *Daemon) fetchCachedCloudModels(ctx context.Context, cloudURL string) []cachedCloudModel {
	cloudURL = strings.TrimRight(strings.TrimSpace(cloudURL), "/")
	if cloudURL == "" {
		return nil
	}
	d.cloudModelsMu.Lock()
	if len(d.cloudModelsCache) > 0 && time.Since(d.cloudModelsAt) < 60*time.Second {
		cp := slices.Clone(d.cloudModelsCache)
		d.cloudModelsMu.Unlock()
		return cp
	}
	d.cloudModelsMu.Unlock()

	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, cloudURL+"/api/v1/public/models", nil)
	if err != nil {
		return nil
	}
	resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var payload struct {
		Models []cachedCloudModel `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}
	d.cloudModelsMu.Lock()
	d.cloudModelsCache = payload.Models
	d.cloudModelsAt = time.Now()
	d.cloudModelsMu.Unlock()
	return payload.Models
}

func isEmbeddingOrRerank(id string) bool {
	low := strings.ToLower(id)
	return strings.Contains(low, "embedding") || strings.Contains(low, "rerank")
}

// ClassifyModelModality classifies a model ID into chat / image / video / stt / tts.
func ClassifyModelModality(id string) string {
	low := strings.ToLower(strings.TrimSpace(id))
	switch {
	case strings.Contains(low, "video") || strings.Contains(low, "kling") || strings.Contains(low, "sora") ||
		strings.Contains(low, "veo") || strings.Contains(low, "runway") || strings.Contains(low, "luma") ||
		strings.Contains(low, "hailuo") || strings.Contains(low, "seedance"):
		return ModalityVideo
	case strings.Contains(low, "image") || strings.Contains(low, "flux") || strings.Contains(low, "dall-e") ||
		strings.Contains(low, "dalle") || strings.Contains(low, "imagen") || strings.Contains(low, "sdxl") ||
		strings.Contains(low, "midjourney") || strings.Contains(low, "cogview") || strings.Contains(low, "wanx") ||
		strings.Contains(low, "ideogram"):
		return ModalityImage
	case strings.HasSuffix(low, "-transcribe") || strings.Contains(low, "whisper") ||
		strings.Contains(low, "speech recognition") || strings.Contains(low, "speech-recognition") ||
		strings.HasSuffix(low, "-stt") || strings.Contains(low, "asr"):
		return ModalitySTT
	case strings.HasSuffix(low, "-tts") || strings.HasPrefix(low, "tts-") || strings.Contains(low, " tts") ||
		strings.Contains(low, "text-to-speech") || strings.Contains(low, "cosyvoice"):
		return ModalityTTS
	default:
		return ModalityChat
	}
}

// InferModelFamily maps any model ID to its canonical model vendor family.
func InferModelFamily(id string) (familyID, familyLabel string) {
	low := strings.ToLower(strings.TrimSpace(id))
	switch {
	case strings.Contains(low, "claude"):
		return "claude", "Claude"
	case strings.Contains(low, "gpt") || strings.Contains(low, "codex") || strings.HasPrefix(low, "o1") ||
		strings.HasPrefix(low, "o3") || strings.HasPrefix(low, "o4") || strings.Contains(low, "chatgpt"):
		return "openai", "GPT / Codex"
	case strings.Contains(low, "gemini") || strings.Contains(low, "veo") || strings.Contains(low, "imagen"):
		return "gemini", "Gemini"
	case strings.Contains(low, "deepseek"):
		return "deepseek", "DeepSeek"
	case strings.Contains(low, "glm") || strings.Contains(low, "zhipu") || strings.Contains(low, "cogview"):
		return "glm", "智谱 GLM"
	case strings.Contains(low, "kimi") || strings.Contains(low, "moonshot"):
		return "kimi", "Kimi"
	case strings.Contains(low, "qwen") || strings.Contains(low, "qwq") || strings.Contains(low, "wanx"):
		return "qwen", "通义 Qwen"
	case strings.Contains(low, "minimax") || strings.Contains(low, "abab") || strings.Contains(low, "hailuo"):
		return "minimax", "MiniMax"
	case strings.Contains(low, "hy4") || strings.Contains(low, "hy3") || strings.Contains(low, "hunyuan"):
		return "hunyuan", "混元 Hunyuan"
	case strings.Contains(low, "grok"):
		return "grok", "Grok"
	default:
		return "other", "其他"
	}
}

func familyDisplayOrder() []string {
	return []string{"claude", "openai", "gemini", "deepseek", "glm", "kimi", "qwen", "minimax", "hunyuan", "grok", "other"}
}

func isNonChatUtilityModel(id string) bool {
	if isEmbeddingOrRerank(id) {
		return true
	}
	return ClassifyModelModality(id) != ModalityChat
}

// IsFreeModelID exposes Link's free-tier model heuristic for UI & plugin panels.
func IsFreeModelID(id, providerName string) bool {
	return isFreeModelID(id, providerName)
}

// PrettifyModelName exposes Link's clean model display formatting for UI panels.
func PrettifyModelName(id string) string {
	return prettifyModelName(id)
}

// InferModelContextLimit returns estimated context tokens for badge display.
func InferModelContextLimit(id string) int {
	ctxLim, _ := inferModelLimits(id)
	return ctxLim
}

func isFreeModelID(id, providerName string) bool {
	low := strings.ToLower(id)
	if strings.HasSuffix(low, "-free") || strings.Contains(low, "free") {
		return true
	}
	if strings.Contains(strings.ToLower(providerName), "free") {
		return true
	}
	return false
}

func inferModelLimits(id string) (contextLim, outputLim int) {
	low := strings.ToLower(id)
	switch {
	case strings.Contains(low, "gemini"):
		return 1_000_000, 65_536
	case strings.Contains(low, "claude"):
		return 200_000, 64_000
	case strings.Contains(low, "gpt-5") || strings.Contains(low, "gpt-6") || strings.Contains(low, "codex"):
		return 400_000, 128_000
	case strings.Contains(low, "deepseek") || strings.Contains(low, "kimi") || strings.Contains(low, "glm") || strings.Contains(low, "qwen") || strings.Contains(low, "minimax"):
		return 200_000, 32_768
	default:
		return 128_000, 16_384
	}
}

func supportsVisionModel(id string) bool {
	low := strings.ToLower(id)
	return strings.Contains(low, "claude") ||
		strings.Contains(low, "gpt-") ||
		strings.Contains(low, "gemini") ||
		strings.Contains(low, "vl") ||
		strings.Contains(low, "glm-5v") ||
		strings.Contains(low, "qwen") ||
		strings.Contains(low, "kimi")
}

func sanitizeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('_')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "link"
	}
	return out
}

func prettifyVendorName(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "anthropic":
		return "Anthropic"
	case "openai":
		return "OpenAI"
	case "deepseek":
		return "DeepSeek"
	case "google", "gemini":
		return "Google Gemini"
	case "zhipu", "glm":
		return "智谱 GLM"
	case "moonshot", "kimi":
		return "Moonshot Kimi"
	default:
		return v
	}
}

func prettifyModelName(id string) string {
	// Keep clean readable capitalization matching OpenCode's native style (e.g. "DeepSeek V4.1 Flash", "Hy4 Flash Free").
	special := map[string]string{
		"deepseek":  "DeepSeek",
		"glm":       "GLM",
		"gpt":       "GPT",
		"kimi":      "Kimi",
		"minimax":   "MiniMax",
		"qwen":      "Qwen",
		"qwen4":     "Qwen4",
		"qwen3":     "Qwen3",
		"claude":    "Claude",
		"gemini":    "Gemini",
		"mimo":      "MiMo",
		"hy4std":    "Hy4 Std",
		"hy4flash":  "Hy4 Flash",
		"hy4":       "Hy4",
		"hy3":       "Hy3",
		"codex":     "Codex",
		"sonnet":    "Sonnet",
		"opus":      "Opus",
		"haiku":     "Haiku",
		"flash":     "Flash",
		"pro":       "Pro",
		"max":       "Max",
		"free":      "Free",
		"mini":      "Mini",
		"turbo":     "Turbo",
		"highspeed": "Highspeed",
		"preview":   "Preview",
		"step":      "Step",
		"vl":        "VL",
		"tts":       "TTS",
		"stt":       "STT",
		"workbuddy": "WorkBuddy",
	}
	parts := strings.Split(id, "-")
	out := make([]string, 0, len(parts))
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if p == "" {
			continue
		}
		// Join adjacent short numeric version segments like "4" + "6" -> "4.6" (e.g. claude-sonnet-4-6 -> Claude Sonnet 4.6)
		if isAllDigits(p) && len(p) <= 2 && i+1 < len(parts) && isAllDigits(parts[i+1]) && len(parts[i+1]) <= 2 {
			out = append(out, p+"."+parts[i+1])
			i++
			continue
		}
		low := strings.ToLower(p)
		if rep, ok := special[low]; ok {
			out = append(out, rep)
			continue
		}
		if len(p) > 0 && p[0] >= 'a' && p[0] <= 'z' {
			out = append(out, strings.ToUpper(p[:1])+p[1:])
		} else {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return id
	}
	return strings.Join(out, " ")
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
