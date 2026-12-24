package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mtsec/kernel/seams"
	"mtsec/link/internal/store"
)

func TestPluginGovernanceFilteringAndFreeOnlyBlock(t *testing.T) {
	d, err := New(t.TempDir(), "", "", nil)
	if err != nil {
		t.Fatalf("daemon.New: %v", err)
	}
	d.HomeDir = t.TempDir()

	// Install WorkBuddy + ZCode plugins and add accounts sharing deepseek-v4.1-flash
	_ = d.Store.Update(func(s *store.State) error {
		s.Mode = store.ModeLocal
		s.InstalledPlugins = []seams.PluginManifest{
			{
				ID:      "workbuddy",
				Package: "magpie-provider-workbuddy",
				Name:    "WorkBuddy",
				Models: []string{
					"deepseek-v4.1-flash",
					"hy4-flash-free",
					"hunyuan-image-alpha",
					"kling-video-v3",
					"workbuddy-speech-recognition",
					"workbuddy-tts",
				},
			},
			{
				ID:      "zcode",
				Package: "magpie-provider-zcode",
				Name:    "ZCode",
				Models:  []string{"deepseek-v4.1-flash", "glm-5.4"},
			},
		}
		s.Accounts = []store.AccountSlot{
			{
				ID:                   "acct-wb-1",
				Kind:                 store.AccountMagpiePlugin,
				Label:                "情绪 (WorkBuddy)",
				ProviderName:         "WorkBuddy",
				PluginID:             "workbuddy",
				PluginPackage:        "magpie-provider-workbuddy",
				SubProvider:          "workbuddy",
				Token:                `{"type":"oauth","access":"wb-tok"}`,
				BaseURL:              "https://api.codebuddy.cn/v1",
				Models:               []string{"deepseek-v4.1-flash", "hy4-flash-free", "hunyuan-image-alpha", "kling-video-v3", "workbuddy-speech-recognition", "workbuddy-tts"},
				QuotaTotalTokens:     4800,
				QuotaRemainingTokens: 4796,
				QuotaRatio:           0.999,
				PlanLabel:            "Free plan",
				Enabled:              true,
			},
			{
				ID:                   "acct-zc-1",
				Kind:                 store.AccountMagpiePlugin,
				Label:                "ZCode 主号",
				ProviderName:         "ZCode",
				PluginID:             "zcode",
				PluginPackage:        "magpie-provider-zcode",
				SubProvider:          "zcode",
				Token:                `{"type":"oauth","access":"zc-tok"}`,
				BaseURL:              "https://open.bigmodel.cn/api/paas/v4",
				Models:               []string{"deepseek-v4.1-flash", "glm-5.4"},
				QuotaTotalTokens:     2_000_000,
				QuotaRemainingTokens: 1_800_000,
				QuotaRatio:           0.9,
				PlanLabel:            "Coding Plan",
				Enabled:              true,
			},
		}
		return nil
	})

	ctx := context.Background()

	// 1. FamilyAggregatedModels should aggregate deepseek-v4.1-flash with BOTH WorkBuddy and ZCode offers,
	// and classify image/video/stt/tts modalities accurately!
	fams := d.FamilyAggregatedModels(ctx)
	var dsModel *AggregatedModel
	modalities := map[string]string{}
	for _, f := range fams {
		for i := range f.Models {
			m := f.Models[i]
			modalities[m.ID] = m.Modality
			if m.ID == "deepseek-v4.1-flash" {
				cp := m
				dsModel = &cp
			}
		}
	}
	if dsModel == nil {
		t.Fatalf("expected deepseek-v4.1-flash in FamilyAggregatedModels, got %+v", fams)
	}
	if len(dsModel.Offers) != 2 {
		t.Fatalf("expected 2 provider offers for deepseek-v4.1-flash, got %d (%+v)", len(dsModel.Offers), dsModel.Offers)
	}
	if modalities["hunyuan-image-alpha"] != ModalityImage {
		t.Fatalf("expected image modality for hunyuan-image-alpha, got %q", modalities["hunyuan-image-alpha"])
	}
	if modalities["kling-video-v3"] != ModalityVideo {
		t.Fatalf("expected video modality for kling-video-v3, got %q", modalities["kling-video-v3"])
	}
	if modalities["workbuddy-speech-recognition"] != ModalitySTT {
		t.Fatalf("expected stt modality, got %q", modalities["workbuddy-speech-recognition"])
	}
	if modalities["workbuddy-tts"] != ModalityTTS {
		t.Fatalf("expected tts modality, got %q", modalities["workbuddy-tts"])
	}

	// 2. Enable WorkBuddy `free_only = true`:
	// - Paid model `deepseek-v4.1-flash` MUST be hard-blocked from WorkBuddy in buildAccountTargets (only ZCode remains!)
	// - Free model `hy4-flash-free` MUST still route to WorkBuddy!
	err = d.SavePluginConfig(ctx, "workbuddy", store.PluginConfig{
		Enabled:         true,
		SelectionSaved:  true,
		SelectedModels:  []string{"deepseek-v4.1-flash", "hy4-flash-free"},
		ModelFilterMode: "selected",
		Options: map[string]any{
			"free_only": true,
			"hide_dsh":  true,
		},
	})
	if err != nil {
		t.Fatalf("SavePluginConfig: %v", err)
	}

	st := d.Store.Snapshot()
	paidTargets := d.buildAccountTargets(st, "deepseek-v4.1-flash", false, true)
	if len(paidTargets) != 1 || paidTargets[0].ID != accountTargetPrefix+"acct-zc-1" {
		t.Fatalf("free_only must block paid model on WorkBuddy; got targets %+v", paidTargets)
	}
	freeTargets := d.buildAccountTargets(st, "hy4-flash-free", false, true)
	if len(freeTargets) != 1 || freeTargets[0].ID != accountTargetPrefix+"acct-wb-1" {
		t.Fatalf("free_only must allow hy4-flash-free on WorkBuddy; got targets %+v", freeTargets)
	}
	// Check plugin_options propagation in UpstreamTarget.Metadata
	var parsedOpts map[string]any
	if err := json.Unmarshal([]byte(freeTargets[0].Metadata["plugin_options"]), &parsedOpts); err != nil {
		t.Fatalf("plugin_options metadata invalid JSON: %v", err)
	}
	if parsedOpts["hide_dsh"] != true || parsedOpts["free_only"] != true {
		t.Fatalf("expected hide_dsh=true & free_only=true in target metadata, got %+v", parsedOpts)
	}

	// 3. Test AgentExportGrouping: default "provider" vs "family"
	provGroups := d.AgentExportGroups(ctx)
	if len(provGroups) != 2 {
		t.Fatalf("expected 2 provider groups (WorkBuddy free + ZCode), got %d", len(provGroups))
	}
	if err := d.SetAgentExportGrouping("family"); err != nil {
		t.Fatalf("SetAgentExportGrouping: %v", err)
	}
	famGroups := d.AgentExportGroups(ctx)
	if len(famGroups) == 0 || famGroups[0].SourceKind != "family" {
		t.Fatalf("expected family-grouped export, got %+v", famGroups)
	}

	// 4. Test Claude Desktop alias fallback (e.g. claude-opus-5-6 -> WorkBuddy allowed model while STILL respecting free_only!)
	aliasTargets, _, _, _ := d.ResolveTargets(ctx, seams.Principal{}, "claude-opus-5-6", seams.PoolOfficial)
	if len(aliasTargets) == 0 {
		t.Fatalf("expected alias fallback target for claude-opus-5-6")
	}
	// WorkBuddy has free_only=true, so WorkBuddy MUST map claude-opus-5-6 to hy4-flash-free, NEVER paid deepseek-v4.1-flash!
	for _, tgt := range aliasTargets {
		if tgt.ID == accountTargetPrefix+"acct-wb-1" && tgt.UpstreamModel != "hy4-flash-free" {
			t.Fatalf("WorkBuddy with free_only must map claude-opus-5-6 to hy4-flash-free, got %q", tgt.UpstreamModel)
		}
	}

	// 4.5. Regression: raw LLM token usage on a credit-based Magpie plugin (e.g. WorkBuddy 4800 credits)
	// MUST NOT subtract 20,000 raw LLM tokens from 4,800 credits and falsely mark the account exhausted!
	d.applyAccountUsageAndAutoSwitch("acct-wb-1", 25_000, 0.01, 200, true, "")
	for _, a := range d.Store.Snapshot().Accounts {
		if a.ID == "acct-wb-1" {
			if a.Status == "exhausted" || a.QuotaRemainingTokens <= 0 {
				t.Fatalf("Magpie credit-based account must not be marked exhausted by raw LLM token count; got status=%s rem=%d", a.Status, a.QuotaRemainingTokens)
			}
		}
	}

	// 5. Test RoutingOnly hides plugin from Coding Agent catalog while still keeping account routable
	err = d.SavePluginConfig(ctx, "zcode", store.PluginConfig{
		Enabled:     true,
		RoutingOnly: true,
		Options:     map[string]any{},
	})
	if err != nil {
		t.Fatalf("SavePluginConfig zcode: %v", err)
	}
	for _, g := range d.GroupedModels(ctx) {
		if g.ID == "owlay_zcode" {
			t.Fatalf("RoutingOnly plugin should not appear in Coding Agent GroupedModels")
		}
	}
}

func TestParseMagpieQuotaWindowsAndClientProfiles(t *testing.T) {
	resetAt := time.Now().Add(8 * 24 * time.Hour).UTC().Format(time.RFC3339)
	wins, plan := ParseMagpieQuotaWindows(map[string]any{
		"plan": "Free plan",
		"windows": []any{
			map[string]any{"label": "积分", "used": 0.0, "total": 500.0, "unit": "积分", "resetAt": resetAt},
			map[string]any{"label": "额外积分", "used": 3.19, "total": 4300.0, "unit": "积分"},
			map[string]any{"label": "积分合计", "used": 3.19, "total": 4800.0, "unit": "积分", "resetAt": resetAt},
		},
	})
	if plan != "Free plan" {
		t.Fatalf("expected plan 'Free plan', got %q", plan)
	}
	if len(wins) != 3 {
		t.Fatalf("expected 3 quota windows, got %d", len(wins))
	}
	if wins[2].Label != "积分合计" || wins[2].Total != 4800 {
		t.Fatalf("unexpected 3rd window: %+v", wins[2])
	}

	d, err := New(t.TempDir(), "", "", nil)
	if err != nil {
		t.Fatalf("daemon.New: %v", err)
	}
	d.HomeDir = t.TempDir()

	// Create & delete compliant client profile
	prof, err := d.CreateClientProfile("antigravity", "工作 Pro 号", "主力 Google Pro")
	if err != nil {
		t.Fatalf("CreateClientProfile: %v", err)
	}
	if _, err := os.Stat(prof.DirPath); err != nil {
		t.Fatalf("expected isolated profile directory created: %v", err)
	}
	if err := d.DeleteClientProfile(prof.ID); err != nil {
		t.Fatalf("DeleteClientProfile: %v", err)
	}

	// Test ImportPluginAccountFromFile
	_ = d.Store.Update(func(s *store.State) error {
		s.InstalledPlugins = []seams.PluginManifest{{
			ID:             "demo-plug",
			Package:        "magpie-builtin/demo",
			Name:           "Demo",
			DefaultBaseURL: "https://api.example.com/v1",
			Models:         []string{"demo-chat"},
		}}
		return nil
	})
	credFile := filepath.Join(t.TempDir(), "cred.json")
	_ = os.WriteFile(credFile, []byte(`{"type":"api","email":"dev@example.com","key":"sk-test-123"}`), 0o600)
	acc, err := d.ImportPluginAccountFromFile(context.Background(), "demo-plug", "demo", credFile, "")
	if err != nil {
		t.Fatalf("ImportPluginAccountFromFile: %v", err)
	}
	if acc.Identity != "dev@example.com" {
		t.Fatalf("expected identity dev@example.com, got %q", acc.Identity)
	}
}
