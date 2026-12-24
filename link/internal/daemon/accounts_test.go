package daemon

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"mtsec/kernel/pipeline"
	"mtsec/kernel/seams"
	"mtsec/link/internal/store"
)

func TestMultiAccountQuotaAutoSwitchAndTelemetry(t *testing.T) {
	d, err := New(t.TempDir(), "", "", slog.Default())
	if err != nil {
		t.Fatalf("daemon.New failed: %v", err)
	}
	d.HomeDir = t.TempDir()
	d.UpdateAutoSwitch(store.AutoSwitchConfig{
		Enabled:            true,
		MinRemainingRatio:  0.15,
		MinRemainingTokens: 50_000,
		Strategy:           "priority_drain",
		SwitchOnError:      true,
		CooldownSeconds:    60,
	})

	a1, err := d.AddProviderAccount(store.AccountSlot{
		ID:                   "acct-a",
		Kind:                 store.AccountAPIProvider,
		Label:                "Codex 主力号 A",
		Email:                "alpha@owlay.ai",
		Tier:                 "Pro",
		ProviderName:         "OpenAI Codex",
		BaseURL:              "https://api.openai.com",
		Token:                "sk-test-a",
		WireProtocol:         seams.WireOpenAIChat,
		Models:               []string{"gpt-5.4"},
		QuotaTotalTokens:     1_000_000,
		QuotaRemainingTokens: 200_000, // 20% left
		QuotaUsedTokens:      800_000,
		Priority:             1,
	})
	if err != nil {
		t.Fatalf("add a1: %v", err)
	}
	a2, err := d.AddProviderAccount(store.AccountSlot{
		ID:                   "acct-b",
		Kind:                 store.AccountAPIProvider,
		Label:                "Codex 备用号 B",
		Email:                "beta@owlay.ai",
		Tier:                 "Pro",
		ProviderName:         "OpenAI Codex",
		BaseURL:              "https://api.openai.com",
		Token:                "sk-test-b",
		WireProtocol:         seams.WireOpenAIChat,
		Models:               []string{"gpt-5.4"},
		QuotaTotalTokens:     1_000_000,
		QuotaRemainingTokens: 900_000, // 90% left
		Priority:             2,
	})
	if err != nil {
		t.Fatalf("add a2: %v", err)
	}
	_ = d.SetActiveAccount(a1.ID, "init")

	// Before deduction, priority_drain prefers active account A.
	targets, _, _, err := d.ResolveTargets(context.Background(), seams.Principal{}, "gpt-5.4", seams.PoolOfficial)
	if err != nil || len(targets) < 2 {
		t.Fatalf("ResolveTargets returned %d targets, err=%v", len(targets), err)
	}
	if targets[0].ID != accountTargetPrefix+a1.ID {
		t.Fatalf("expected primary target %s first, got %s", a1.ID, targets[0].ID)
	}

	// Record a large successful invocation consuming 100K tokens on A -> drops A to 10% (< 15% threshold)!
	d.recordExecution(pipeline.ExecuteReport{
		RequestID:      "req-1",
		Model:          "gpt-5.4",
		IngressProto:   seams.WireOpenAIResponses,
		TargetID:       accountTargetPrefix + a1.ID,
		TargetName:     a1.Label,
		StatusCode:     http.StatusOK,
		Success:        true,
		Usage:          seams.Usage{InputTokens: 98_000, CacheReadTokens: 90_000, OutputTokens: 2_000},
		TTFTMillis:     1400,
		DurationMillis: 12_400,
		CreatedAt:      time.Now().UTC(),
	})

	// Telemetry must have recorded cache hit rate (~91.8%), TPS, and cost.
	recs := d.Telemetry.List()
	if len(recs) != 1 {
		t.Fatalf("expected 1 telemetry record, got %d", len(recs))
	}
	if recs[0].CacheHitRate < 90 || recs[0].TokensPerSec <= 0 || recs[0].CostUSD <= 0 {
		t.Fatalf("unexpected telemetry metrics: %+v", recs[0])
	}

	// Auto-switch must have promoted B as active account and logged a SwitchHistory entry!
	st := d.Store.Snapshot()
	if st.AutoSwitch.ActiveAccountID != a2.ID {
		t.Fatalf("expected auto-switch to %s, still %s", a2.ID, st.AutoSwitch.ActiveAccountID)
	}
	if len(st.SwitchHistory) == 0 || st.SwitchHistory[0].ToID != a2.ID {
		t.Fatalf("expected switch audit event to %s, got %+v", a2.ID, st.SwitchHistory)
	}

	// Next ResolveTargets MUST rank healthy Account B first!
	targets2, _, _, _ := d.ResolveTargets(context.Background(), seams.Principal{}, "gpt-5.4", seams.PoolOfficial)
	if len(targets2) == 0 || targets2[0].ID != accountTargetPrefix+a2.ID {
		t.Fatalf("expected ResolveTargets to route to %s after auto-switch, got %+v", a2.ID, targets2)
	}

	// Pool summary should reflect unified remaining tokens across both accounts (100K + 900K = 1,000K).
	sum := d.AccountPoolSummary()
	if sum.TotalAccounts != 2 || sum.RemainingTokens != 1_000_000 || sum.LowQuotaAccounts != 1 || sum.HealthyAccounts != 1 {
		t.Fatalf("unexpected pool summary: %+v", sum)
	}
}
