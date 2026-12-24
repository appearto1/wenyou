package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"mtsec/kernel/seams"
)

// =============================================================================
// 1. Models & Cost Reconciliation / Margin Guard Simulation Studio APIs
// =============================================================================

type ReconcileModelsInput struct {
	ModelIDs        []string `json:"model_ids"`
	Mode            string   `json:"mode"` // "sync_supplier" | "apply_markup"
	MarkupRatio     float64  `json:"markup_ratio"`
	MaxDiscountRate float64  `json:"max_discount_rate"`
}

type ReconcileModelOutcome struct {
	ModelID      string  `json:"model_id"`
	DisplayName  string  `json:"display_name"`
	Updated      bool    `json:"updated"`
	AuditStatus  string  `json:"audit_status"`
	MarkupRatio  float64 `json:"markup_ratio"`
	MarginOK     bool    `json:"margin_ok"`
	Message      string  `json:"message"`
}

type ReconcileModelsResult struct {
	Mode         string                  `json:"mode"`
	UpdatedCount int                     `json:"updated_count"`
	BlockedCount int                     `json:"blocked_count"`
	Results      []ReconcileModelOutcome `json:"results"`
	Models       []ModelCatalogItem      `json:"models"`
}

var rePriceNum = regexp.MustCompile(`¥\s*([0-9]+(?:\.[0-9]+)?)`)

func fmtSprintfPrice(v float64) string {
	return fmt.Sprintf("%.2f", v)
}

func scalePriceString(raw string, factor float64) string {
	if factor <= 0 {
		return raw
	}
	return rePriceNum.ReplaceAllStringFunc(raw, func(m string) string {
		sub := rePriceNum.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		v, err := strconv.ParseFloat(sub[1], 64)
		if err != nil {
			return m
		}
		scaled := v * factor
		if scaled >= 10 {
			return fmt.Sprintf("¥%.2f", scaled)
		}
		return fmt.Sprintf("¥%.2f", scaled)
	})
}

func (s *Service) ReconcileModels(in ReconcileModelsInput) ReconcileModelsResult {
	mode := strings.TrimSpace(in.Mode)
	if mode == "" {
		mode = "sync_supplier"
	}
	maxDisc := in.MaxDiscountRate
	if maxDisc < 0 || maxDisc > 0.5 {
		maxDisc = 0.2
	}

	s.mu.Lock()
	targets := in.ModelIDs
	if len(targets) == 0 {
		for id := range s.models {
			targets = append(targets, id)
		}
		slices.Sort(targets)
	}

	res := ReconcileModelsResult{
		Mode:    mode,
		Results: make([]ReconcileModelOutcome, 0, len(targets)),
	}

	for _, id := range targets {
		m, ok := s.models[id]
		if !ok {
			continue
		}
		markup := m.MarkupRatio
		if markup <= 0 {
			markup = 1.35
		}
		if mode == "apply_markup" && in.MarkupRatio > 0 {
			markup = math.Round(in.MarkupRatio*100) / 100
		}

		// Check Margin Guard on official pricing rule if present
		marginOK := true
		marginMsg := "核对一致 · 毛利安全"
		if rule, hasRule := s.rules[ruleKey(id, seams.PoolOfficial)]; hasRule && mode == "apply_markup" {
			candidate := rule
			if candidate.UpstreamCostInputMicro > 0 {
				candidate.InputMicroPerM = int64(math.Round(float64(candidate.UpstreamCostInputMicro) * markup))
			}
			if candidate.UpstreamCostOutMicro > 0 {
				candidate.OutputMicroPerM = int64(math.Round(float64(candidate.UpstreamCostOutMicro) * markup))
			}
			if candidate.InputMicroPerM > 0 {
				candidate.CacheReadMicroPerM = max(int64(1), candidate.InputMicroPerM/10)
			}
			if s.pricing != nil {
				if err := s.pricing.ValidateMargin(candidate, maxDisc, 0); err != nil {
					marginOK = false
					marginMsg = "Margin Guard 拦截: " + err.Error()
					res.BlockedCount++
					res.Results = append(res.Results, ReconcileModelOutcome{
						ModelID:     m.ID,
						DisplayName: m.DisplayName,
						Updated:     false,
						AuditStatus: m.AuditStatus,
						MarkupRatio: m.MarkupRatio,
						MarginOK:    false,
						Message:     marginMsg,
					})
					continue
				}
			}
			s.rules[ruleKey(id, seams.PoolOfficial)] = candidate
		}

		// Sync billing tiers & markup cleanly
		m.MarkupRatio = markup
		for i := range m.BillingTiers {
			t := &m.BillingTiers[i]
			if mode == "sync_supplier" {
				if t.SupplierPrice != "" && t.SupplierPrice != "插件实时供给" {
					t.CurrentPrice = t.SupplierPrice
				}
				if t.DiffTone == "rose" || t.DiffTone == "amber" || t.DiffLabel == "新增档位" {
					t.DiffLabel = "已同步一致"
					t.DiffTone = "emerald"
				}
			}
			if t.Unit != "共享池" && strings.Contains(t.SupplierPrice, "¥") {
				t.RetailPrice = scalePriceString(t.SupplierPrice, markup)
				if strings.HasSuffix(t.SupplierPrice, "/秒") || strings.HasSuffix(t.SupplierPrice, "/条") || strings.HasSuffix(t.SupplierPrice, "/张") || strings.HasSuffix(t.SupplierPrice, "/分钟") {
					// suffix already preserved inside t.SupplierPrice
				} else if !strings.Contains(t.RetailPrice, "/M") && strings.Contains(t.Spec, "输入") {
					t.RetailPrice += " /M"
				}
			}
		}
		if mode == "sync_supplier" {
			m.AuditStatus = "consistent"
			marginMsg = fmt.Sprintf("已对齐供应商最新成本，当前加价 %.2f×", markup)
		} else {
			marginMsg = fmt.Sprintf("已调整加价倍率至 %.2f×，通过防倒挂校验", markup)
		}

		res.UpdatedCount++
		res.Results = append(res.Results, ReconcileModelOutcome{
			ModelID:     m.ID,
			DisplayName: m.DisplayName,
			Updated:     true,
			AuditStatus: m.AuditStatus,
			MarkupRatio: m.MarkupRatio,
			MarginOK:    marginOK,
			Message:     marginMsg,
		})
	}

	s.persistVaultLocked()
	s.mu.Unlock()

	res.Models = s.ListPublicModels()
	return res
}

func (s *Service) SaveModelCatalogItem(item ModelCatalogItem) (*ModelCatalogItem, error) {
	item.ID = strings.TrimSpace(item.ID)
	if item.ID == "" {
		return nil, errors.New("model id is required")
	}
	if strings.TrimSpace(item.DisplayName) == "" {
		item.DisplayName = item.ID
	}
	if strings.TrimSpace(item.OwnedBy) == "" {
		item.OwnedBy = "custom"
	}
	if strings.TrimSpace(item.Category) == "" {
		item.Category = "text"
	}
	if item.MarkupRatio <= 0 {
		item.MarkupRatio = 1.35
	}
	if item.AuditStatus == "" {
		item.AuditStatus = "consistent"
	}
	if len(item.Protocols) == 0 {
		switch item.Category {
		case "video":
			item.Protocols = []seams.WireProtocol{seams.WireMediaVideo}
		case "image":
			item.Protocols = []seams.WireProtocol{seams.WireMediaImage}
		default:
			item.Protocols = []seams.WireProtocol{seams.WireOpenAIChat}
		}
	}
	if len(item.AvailableTiers) == 0 {
		item.AvailableTiers = []seams.PoolTier{seams.PoolOfficial}
	}
	if item.AvgTTFTMs <= 0 {
		item.AvgTTFTMs = 380
	}
	item.Healthy = true
	if len(item.BillingTiers) == 0 {
		item.BillingTiers = []ModelBillingTier{
			{
				Unit: "按Token", UnitEN: "Token", Spec: "标准输入 / 输出",
				CurrentPrice: "¥10.00 / ¥30.00", SupplierPrice: "¥10.00 / ¥30.00",
				RetailPrice: fmt.Sprintf("¥%.2f / ¥%.2f /M", 10*item.MarkupRatio, 30*item.MarkupRatio),
				DiffLabel: "一致", DiffTone: "neutral",
			},
		}
	}

	s.mu.Lock()
	cp := item
	s.models[cp.ID] = &cp
	s.persistVaultLocked()
	s.mu.Unlock()
	return &cp, nil
}

type SimulatePricingInput struct {
	ModelID               string         `json:"model_id"`
	Tier                  seams.PoolTier `json:"tier"`
	Period                string         `json:"period"` // "peak" | "valley"
	InputTokens           int64          `json:"input_tokens"`
	CacheCreation5mTokens int64          `json:"cache_creation_5m_tokens"`
	CacheReadTokens       int64          `json:"cache_read_tokens"`
	OutputTokens          int64          `json:"output_tokens"`
	ImageCount            int64          `json:"image_count"`
	VideoSeconds          int64          `json:"video_seconds"`
	MemberDiscount        float64        `json:"member_discount"` // 1.0 = no discount, 0.8 = 20% off
	DealerRebateRate      float64        `json:"dealer_rebate_rate"`
	RuleOverride          *seams.PricingRule `json:"rule_override,omitempty"`
}

type SimulatePricingResult struct {
	ModelID               string              `json:"model_id"`
	Tier                  seams.PoolTier      `json:"tier"`
	Period                string              `json:"period"`
	Rule                  seams.PricingRule   `json:"rule"`
	Breakdown             seams.PriceBreakdown `json:"breakdown"`
	MemberDiscount        float64             `json:"member_discount"`
	NetBilledMicro        int64               `json:"net_billed_micro"`
	NetProfitMicro        int64               `json:"net_profit_micro"`
	GrossMarginPct        float64             `json:"gross_margin_pct"`
	WorstCaseMarginOK     bool                `json:"worst_case_margin_ok"`
	MarginGuardMessage    string              `json:"margin_guard_message"`
}

func (s *Service) SimulatePricing(in SimulatePricingInput) SimulatePricingResult {
	tier := in.Tier
	if tier == "" {
		tier = seams.PoolOfficial
	}
	s.mu.RLock()
	rule, ok := s.rules[ruleKey(in.ModelID, tier)]
	if !ok {
		rule, ok = s.rules[ruleKey(in.ModelID, seams.PoolOfficial)]
	}
	defaultBPS := s.extras.sharerSplit.DefaultSharerBPS
	if ov, hasOv := s.extras.sharerSplit.ModelSplitOverrides[in.ModelID]; hasOv {
		defaultBPS = ov
	}
	s.mu.RUnlock()

	if in.RuleOverride != nil {
		rule = *in.RuleOverride
	}
	if rule.ModelID == "" {
		rule = seams.PricingRule{
			ModelID:                in.ModelID,
			Tier:                   tier,
			InputMicroPerM:         15_000_000,
			CacheReadMicroPerM:     1_500_000,
			OutputMicroPerM:        60_000_000,
			LongContextThreshold:   200_000,
			LongContextMultiplier:  2.0,
			PeakMultiplier:         1.0,
			ValleyMultiplier:       0.8,
			UpstreamCostInputMicro: 10_000_000,
			UpstreamCostOutMicro:   40_000_000,
			SharerCommissionBPS:    int64(defaultBPS),
		}
	}

	loc := time.FixedZone("CST", 8*3600)
	// Pick a concrete timestamp matching Peak (Wed 10:30) or Valley (Wed 02:30)
	simAt := time.Date(2026, 12, 23, 10, 30, 0, 0, loc)
	period := strings.ToLower(strings.TrimSpace(in.Period))
	if period == "valley" {
		simAt = time.Date(2026, 12, 23, 2, 30, 0, 0, loc)
	} else {
		period = "peak"
	}

	usage := seams.Usage{
		InputTokens:           in.InputTokens,
		CacheCreation5mTokens: in.CacheCreation5mTokens,
		CacheReadTokens:       in.CacheReadTokens,
		OutputTokens:          in.OutputTokens,
		ImageCount:            in.ImageCount,
		VideoSeconds:          in.VideoSeconds,
	}

	isShared := tier == seams.PoolCommunity
	var bd seams.PriceBreakdown
	if s.pricing != nil {
		bd = s.pricing.Calculate(rule, usage, simAt, isShared)
	}

	memDisc := in.MemberDiscount
	if memDisc <= 0 || memDisc > 1.5 {
		memDisc = 1.0
	}
	dealerRebate := math.Max(0, math.Min(0.4, in.DealerRebateRate))
	netBilled := int64(math.Round(float64(bd.TotalMicro) * memDisc * (1.0 - dealerRebate)))
	netProfit := netBilled - bd.UpstreamCostMicro
	marginPct := 0.0
	if netBilled > 0 {
		marginPct = math.Round((float64(netProfit)/float64(netBilled))*1000) / 10
	}

	worstOK := true
	guardMsg := "通过 Margin Guard 最坏情况压力测试（谷时 × 最高折扣 × 返佣无倒挂）"
	if s.pricing != nil && !isShared {
		maxDiscountRate := math.Max(0, 1.0-memDisc)
		if err := s.pricing.ValidateMargin(rule, maxDiscountRate, dealerRebate); err != nil {
			worstOK = false
			guardMsg = err.Error()
		}
	}

	return SimulatePricingResult{
		ModelID:            in.ModelID,
		Tier:               tier,
		Period:             period,
		Rule:               rule,
		Breakdown:          bd,
		MemberDiscount:     memDisc,
		NetBilledMicro:     netBilled,
		NetProfitMicro:     netProfit,
		GrossMarginPct:     marginPct,
		WorstCaseMarginOK:  worstOK,
		MarginGuardMessage: guardMsg,
	}
}

// =============================================================================
// 2. Routing Resolution Dry-Run & Live Middleware Pipeline Simulator
// =============================================================================

type DryRunRoutingInput struct {
	Model     string         `json:"model"`
	Tier      seams.PoolTier `json:"tier"`
	Prompt    string         `json:"prompt"`
	UseIntent bool           `json:"use_intent"`
}

type DryRunCandidate struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	DriverID      string `json:"driver_id"`
	Tier          string `json:"tier"`
	WireProtocol  string `json:"wire_protocol"`
	UpstreamModel string `json:"upstream_model"`
	Priority      int    `json:"priority"`
	Weight        int    `json:"weight"`
	RoutedVia     string `json:"routed_via"`
	Selected      bool   `json:"selected"`
}

type DryRunRoutingResult struct {
	RequestedModel  string            `json:"requested_model"`
	ResolvedModel   string            `json:"resolved_model"`
	AliasApplied    string            `json:"alias_applied,omitempty"`
	IntentResult    *IntentSimulation `json:"intent_result,omitempty"`
	SelectedGroup   *RoutingGroup     `json:"selected_group,omitempty"`
	Strategy        string            `json:"strategy"`
	StrategyReason  string            `json:"strategy_reason"`
	Candidates      []DryRunCandidate `json:"candidates"`
	FallbackWarning string            `json:"fallback_warning,omitempty"`
	LatencyMs       int64             `json:"latency_ms"`
}

func (s *Service) DryRunRouting(ctx context.Context, in DryRunRoutingInput) DryRunRoutingResult {
	start := time.Now()
	reqModel := strings.TrimSpace(in.Model)
	if reqModel == "" {
		reqModel = "deepseek-v4.1-flash-free"
	}
	resolvedModel := reqModel
	tier := in.Tier
	if tier == "" {
		tier = seams.PoolOfficial
	}

	res := DryRunRoutingResult{
		RequestedModel: reqModel,
		ResolvedModel:  resolvedModel,
		Candidates:     make([]DryRunCandidate, 0),
	}

	// Step 1: Intent Classification (optional)
	var preferredGroupID string
	if in.UseIntent && strings.TrimSpace(in.Prompt) != "" {
		sim := s.SimulateIntent(in.Prompt)
		res.IntentResult = &sim
		if sim.MatchedRuleID != "" && sim.MatchedRuleID != "fallback" {
			parts := strings.Split(sim.SelectedTarget, " @ ")
			if len(parts) == 2 {
				resolvedModel = strings.TrimSpace(parts[0])
				preferredGroupID = strings.TrimSpace(parts[1])
			}
		} else {
			preferredGroupID = sim.SelectedTarget
		}
	}

	// Step 2: Check enabled Model Map middleware alias
	s.mu.RLock()
	for _, mw := range s.extras.middlewares {
		if !mw.Enabled || (!strings.Contains(strings.ToLower(mw.Package), "model-map") && !strings.Contains(strings.ToLower(mw.ID), "model_map")) {
			continue
		}
		var opts struct {
			Mapping map[string]string `json:"mapping"`
		}
		if json.Unmarshal([]byte(mw.OptionsJSON), &opts) == nil && opts.Mapping != nil {
			if mapped, ok := opts.Mapping[resolvedModel]; ok && mapped != "" {
				res.AliasApplied = resolvedModel + " → " + mapped
				resolvedModel = mapped
			}
		}
	}

	// Step 3: Select matching Routing Group
	var chosenGroup *RoutingGroup
	if preferredGroupID != "" {
		if g, ok := s.groups[preferredGroupID]; ok && g.Enabled {
			cp := *g
			chosenGroup = &cp
			tier = g.Tier
		}
	}
	if chosenGroup == nil {
		for _, g := range s.groups {
			if g.Enabled && g.Tier == tier {
				cp := *g
				chosenGroup = &cp
				break
			}
		}
	}
	s.mu.RUnlock()

	res.ResolvedModel = resolvedModel
	res.SelectedGroup = chosenGroup

	// Step 4: Resolve live targets (Embedded Magpie Core, Native HTTP, or P2P EdgeHub)
	targets, strat, _, err := s.ResolveTargets(ctx, seams.Principal{AccountID: "dry-run"}, resolvedModel, tier)
	if chosenGroup != nil && chosenGroup.Strategy != "" {
		strat = chosenGroup.Strategy
	}
	res.Strategy = string(strat)
	switch strat {
	case seams.StrategySticky:
		res.StrategyReason = "粘性会话路由（Sticky）：锁定 Prompt Cache 命中节点，遇首字节前 429 自动瞬切备节点"
	case seams.StrategySmart:
		res.StrategyReason = "智能健康调度（Smart）：综合 TTFT 延迟、剩余配额窗口与节点健康分自动择优"
	case seams.StrategyPace:
		res.StrategyReason = "平滑节流调度（Pace）：按冷却间隔均衡分散请求，保护订阅池与共享节点限速红线"
	case seams.StrategyRotate:
		res.StrategyReason = "加权轮询（Rotate）：按权重在所有健康席位间均匀分摊并发流量"
	case seams.StrategyUsage:
		res.StrategyReason = "剩余配额优先（Usage）：优先消耗即将重置的 5 小时滚动窗口额度"
	default:
		res.StrategyReason = "按优先级顺序主备故障转移（Order）"
	}

	if err != nil {
		res.FallbackWarning = err.Error()
	} else if len(targets) == 0 {
		res.FallbackWarning = "当前未匹配到在线供应商渠道，请前往「供应商与账号池」挂载对应 Magpie 插件或启用共享节点。"
	} else {
		slices.SortFunc(targets, func(a, b seams.UpstreamTarget) int {
			if a.Priority != b.Priority {
				return a.Priority - b.Priority
			}
			return b.Weight - a.Weight
		})
		for idx, t := range targets {
			via := t.DriverID
			if t.Metadata != nil && t.Metadata["routed_via"] != "" {
				via = t.Metadata["routed_via"]
			}
			res.Candidates = append(res.Candidates, DryRunCandidate{
				ID:            t.ID,
				Name:          t.Name,
				DriverID:      t.DriverID,
				Tier:          string(t.Tier),
				WireProtocol:  string(t.WireProtocol),
				UpstreamModel: t.UpstreamModel,
				Priority:      t.Priority,
				Weight:        t.Weight,
				RoutedVia:     via,
				Selected:      idx == 0,
			})
		}
	}

	res.LatencyMs = max(int64(1), time.Since(start).Milliseconds())
	return res
}

type SimulateMiddlewareInput struct {
	Model       string  `json:"model"`
	Prompt      string  `json:"prompt"`
	MaxTokens   int     `json:"max_tokens"`
	Temperature float64 `json:"temperature"`
}

type MiddlewareStageTrace struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Package   string   `json:"package"`
	Priority  int      `json:"priority"`
	Hooks     []string `json:"hooks"`
	Matched   bool     `json:"matched"`
	Blocked   bool     `json:"blocked"`
	LatencyMs float64  `json:"latency_ms"`
	Summary   string   `json:"summary"`
	Changes   []string `json:"changes"`
}

type SimulateMiddlewareResult struct {
	Blocked        bool                   `json:"blocked"`
	TotalLatencyMs float64                `json:"total_latency_ms"`
	Before         map[string]any         `json:"before"`
	After          map[string]any         `json:"after"`
	Stages         []MiddlewareStageTrace `json:"stages"`
}

func matchSimpleGlob(pattern, val string) bool {
	p := strings.TrimSpace(pattern)
	if p == "" || p == "*" {
		return true
	}
	if strings.HasSuffix(p, "*") {
		return strings.HasPrefix(strings.ToLower(val), strings.ToLower(strings.TrimSuffix(p, "*")))
	}
	return strings.EqualFold(p, val)
}

func (s *Service) SimulateMiddlewareChain(in SimulateMiddlewareInput) SimulateMiddlewareResult {
	return simulateMiddlewareSlice(s.ListMiddlewares(), in)
}

func simulateMiddlewareSlice(mws []*MiddlewareRule, in SimulateMiddlewareInput) SimulateMiddlewareResult {
	model := strings.TrimSpace(in.Model)
	if model == "" {
		model = "coding-pro"
	}
	prompt := in.Prompt
	if strings.TrimSpace(prompt) == "" {
		prompt = "请帮我检查 MTSEC内部项目 的配置文件，注意不要泄露 PROD_DB_PASSWORD。"
	}
	maxTok := in.MaxTokens
	if maxTok <= 0 {
		maxTok = 4096
	}
	temp := in.Temperature
	if temp <= 0 {
		temp = 0.7
	}

	before := map[string]any{
		"model":       model,
		"prompt":      prompt,
		"max_tokens":  maxTok,
		"temperature": temp,
	}
	after := map[string]any{
		"model":       model,
		"prompt":      prompt,
		"max_tokens":  maxTok,
		"temperature": temp,
	}

	res := SimulateMiddlewareResult{
		Before: before,
		After:  after,
		Stages: make([]MiddlewareStageTrace, 0, len(mws)),
	}

	for _, mw := range mws {
		if !mw.Enabled {
			continue
		}
		stage := MiddlewareStageTrace{
			ID:        mw.ID,
			Name:      mw.Name,
			Package:   mw.Package,
			Priority:  mw.Priority,
			Hooks:     mw.Hooks,
			LatencyMs: mw.AvgLatencyMs,
			Changes:   make([]string, 0),
		}
		if stage.LatencyMs <= 0 {
			stage.LatencyMs = 0.3
		}
		res.TotalLatencyMs += stage.LatencyMs

		var opts map[string]any
		_ = json.Unmarshal([]byte(mw.OptionsJSON), &opts)
		lowerPkg := strings.ToLower(mw.Package + " " + mw.ID)

		switch {
		case strings.Contains(lowerPkg, "model-map") || strings.Contains(lowerPkg, "model_map"):
			if mp, ok := opts["mapping"].(map[string]any); ok {
				curModel, _ := after["model"].(string)
				if dst, ok2 := mp[curModel].(string); ok2 && dst != "" {
					stage.Matched = true
					after["model"] = dst
					stage.Changes = append(stage.Changes, fmt.Sprintf("model: %s → %s", curModel, dst))
					stage.Summary = fmt.Sprintf("命中模型别名映射，已改写为 %s", dst)
				} else {
					stage.Summary = fmt.Sprintf("模型 %s 无需别名改写，透传通过", curModel)
				}
			}

		case strings.Contains(lowerPkg, "param-override") || strings.Contains(lowerPkg, "param_override"):
			curModel, _ := after["model"].(string)
			if rules, ok := opts["rules"].([]any); ok {
				for _, rawR := range rules {
					rm, ok2 := rawR.(map[string]any)
					if !ok2 {
						continue
					}
					pat, _ := rm["when_model"].(string)
					if matchSimpleGlob(pat, curModel) {
						if setObj, ok3 := rm["set"].(map[string]any); ok3 {
							stage.Matched = true
							for k, v := range setObj {
								oldV := after[k]
								after[k] = v
								stage.Changes = append(stage.Changes, fmt.Sprintf("%s: %v → %v", k, oldV, v))
							}
						}
					}
				}
			}
			if stage.Matched {
				stage.Summary = fmt.Sprintf("匹配模型规则，已重写 %d 项请求参数", len(stage.Changes))
			} else {
				stage.Summary = "未命中参数重写条件，保持原参数"
			}

		case strings.Contains(lowerPkg, "word-guard") || strings.Contains(lowerPkg, "word_guard"):
			modeStr, _ := opts["mode"].(string)
			if modeStr == "" {
				modeStr = "mask"
			}
			curPrompt, _ := after["prompt"].(string)
			if words, ok := opts["words"].([]any); ok {
				for _, wRaw := range words {
					w, _ := wRaw.(string)
					if w != "" && strings.Contains(curPrompt, w) {
						stage.Matched = true
						if modeStr == "block" {
							stage.Blocked = true
							res.Blocked = true
							stage.Changes = append(stage.Changes, fmt.Sprintf("BLOCK 敏感词「%s」", w))
						} else {
							curPrompt = strings.ReplaceAll(curPrompt, w, "{{WORD_GUARD_MASKED}}")
							stage.Changes = append(stage.Changes, fmt.Sprintf("脱敏「%s」→ {{WORD_GUARD_MASKED}}", w))
						}
					}
				}
			}
			after["prompt"] = curPrompt
			if stage.Blocked {
				stage.Summary = "命中合规词拦截策略，已阻断请求发往上游"
			} else if stage.Matched {
				stage.Summary = fmt.Sprintf("命中 %d 处敏感词并完成占位符打码", len(stage.Changes))
			} else {
				stage.Summary = "敏感词扫描通过，0 命中"
			}

		case strings.Contains(lowerPkg, "company-guard") || strings.Contains(lowerPkg, "company_guard"):
			curPrompt, _ := after["prompt"].(string)
			if aliases, ok := opts["aliases"].(map[string]any); ok {
				for realName, aliasRaw := range aliases {
					alias, _ := aliasRaw.(string)
					if realName != "" && alias != "" && strings.Contains(curPrompt, realName) {
						stage.Matched = true
						curPrompt = strings.ReplaceAll(curPrompt, realName, alias)
						stage.Changes = append(stage.Changes, fmt.Sprintf("实体别名「%s」→「%s」", realName, alias))
					}
				}
			}
			after["prompt"] = curPrompt
			if stage.Matched {
				stage.Summary = fmt.Sprintf("已将 %d 个企业专有名词替换为会话级安全别名", len(stage.Changes))
			} else {
				stage.Summary = "未检测到企业别名词典实体"
			}

		case strings.Contains(lowerPkg, "system-prompt") || strings.Contains(lowerPkg, "system_prompt"):
			if app, ok := opts["append"].(string); ok && app != "" {
				stage.Matched = true
				after["system_prompt_injected"] = app
				stage.Changes = append(stage.Changes, "注入全局 system prompt 尾缀")
				stage.Summary = "已注入全局系统规范提示词"
			} else {
				stage.Summary = "已就绪（未配置 append 内容）"
			}

		case strings.Contains(lowerPkg, "think-tags") || strings.Contains(lowerPkg, "think_tags"):
			stage.Matched = true
			stage.Summary = "已挂载 SSE onEvent/onResponse 钩子：保留思考签名并清洗空 <think> 块"
			stage.Changes = append(stage.Changes, "stream_hook: preserve_anthropic_signature")

		case strings.Contains(lowerPkg, "empty-reply") || strings.Contains(lowerPkg, "empty_reply"):
			stage.Matched = true
			stage.Summary = "已挂载 onResponse 守护钩子：正文为空时自动触发 1 次兜底重试"
			stage.Changes = append(stage.Changes, "guard: retry_on_empty_text=true")

		case strings.Contains(lowerPkg, "squeeze"):
			stage.Matched = true
			stage.Summary = "已挂载上下文压缩钩子：重复工具输出去重 + 大图重编码"
			stage.Changes = append(stage.Changes, "squeeze: toolDedupe=true")

		default:
			stage.Summary = "自定义中间件已挂载，将在对应生命周期钩子按序执行"
		}

		res.Stages = append(res.Stages, stage)
		if stage.Blocked {
			break
		}
	}

	res.TotalLatencyMs = math.Round(res.TotalLatencyMs*10) / 10
	return res
}

func (s *Service) ProbeSearchProvider(ctx context.Context, id string) (map[string]any, error) {
	s.mu.RLock()
	sp, ok := s.extras.searchProviders[id]
	var cp SearchProvider
	if ok {
		cp = *sp
	}
	s.mu.RUnlock()
	if !ok {
		return nil, errors.New("search provider not found")
	}
	return probeEndpointHTTP(ctx, id, cp.Name, cp.Endpoint), nil
}

// =============================================================================
// 3. Governance Audit Maintenance & Redacted Config Snapshot Export
// =============================================================================

func (s *Service) ClearMaskingAudit() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extras.maskAudit = make([]MaskingAuditEntry, 0)
}

// =============================================================================
// 4. Personal Developer Portal Studio APIs (Per-User Middleware Sim, Search Probe & Live Chat)
// =============================================================================

func (s *Service) SimulateUserMiddlewareChain(accountID string, in SimulateMiddlewareInput) SimulateMiddlewareResult {
	mws := s.ListUserMiddlewares(accountID)
	return simulateMiddlewareSlice(mws, in)
}

func (s *Service) ProbeUserSearchProvider(ctx context.Context, accountID, id string) (map[string]any, error) {
	_ = s.userScopeRead(accountID)
	s.mu.RLock()
	ex := s.extras
	if accountID != "" && s.userExtras[accountID] != nil {
		ex = s.userExtras[accountID]
	}
	sp, ok := ex.searchProviders[id]
	var cp SearchProvider
	if ok {
		cp = *sp
	}
	s.mu.RUnlock()
	if !ok {
		return nil, errors.New("search provider not found")
	}
	return probeEndpointHTTP(ctx, id, cp.Name, cp.Endpoint), nil
}

type PortalReadyModel struct {
	ModelID      string `json:"model_id"`
	ProviderName string `json:"provider_name"`
	Tier         string `json:"tier"`
	ChannelID    string `json:"channel_id"`
	EmbeddedCore bool   `json:"embedded_core"`
}

func (s *Service) ListPortalReadyModels() []PortalReadyModel {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PortalReadyModel, 0)
	seen := make(map[string]bool)
	mcHealthy := s.magpieCore != nil && s.magpieCore.IsHealthy()

	for _, ch := range s.channels {
		if !ch.Enabled {
			continue
		}
		subProv := ""
		if ch.ExtraConfig != nil {
			if v, ok := ch.ExtraConfig["sub_provider"].(string); ok {
				subProv = v
			}
		}
		pName := ch.ProviderName
		if pName == "" {
			pName = ch.Name
		}
		for logicalModel, mapped := range ch.ModelMappings {
			if logicalModel == "" || logicalModel == "*" || seen[logicalModel] {
				continue
			}
			seen[logicalModel] = true
			isEmb := mcHealthy && subProv != "" && s.magpieCore.HasModel(subProv+"/"+mapped)
			out = append(out, PortalReadyModel{
				ModelID:      logicalModel,
				ProviderName: pName,
				Tier:         string(ch.Tier),
				ChannelID:    ch.ID,
				EmbeddedCore: isEmb,
			})
		}
	}
	slices.SortFunc(out, func(a, b PortalReadyModel) int {
		if a.EmbeddedCore != b.EmbeddedCore {
			if a.EmbeddedCore {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ModelID, b.ModelID)
	})
	return out
}

func (s *Service) StreamPortalInference(ctx context.Context, w http.ResponseWriter, model, systemPrompt string, history []PlaygroundMessage, maxTokens int, temperature *float64) {
	ready := s.ListPortalReadyModels()
	targetChID := ""
	targetModel := strings.TrimSpace(model)
	for _, r := range ready {
		if strings.EqualFold(r.ModelID, targetModel) {
			targetChID = r.ChannelID
			targetModel = r.ModelID
			break
		}
	}
	if targetChID == "" && len(ready) > 0 {
		targetChID = ready[0].ChannelID
		if targetModel == "" {
			targetModel = ready[0].ModelID
		}
	}
	if targetChID == "" {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		raw, _ := json.Marshal(map[string]any{
			"status_code": 503,
			"diagnosis":   DiagnoseUpstreamError(503, "当前中转站暂无就绪上游模型通道，请等待管理员启用供应商席位或挂载 Magpie 插件。"),
			"raw_body":    "no ready channel available",
		})
		_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", raw)
		return
	}
	s.StreamChannelInference(ctx, w, targetChID, targetModel, systemPrompt, history, maxTokens, temperature)
}

func probeEndpointHTTP(ctx context.Context, id, name, endpoint string) map[string]any {
	start := time.Now()
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, endpoint, nil)
	if err != nil {
		return map[string]any{"id": id, "name": name, "ok": false, "latency_ms": 0, "error": err.Error()}
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return map[string]any{"id": id, "name": name, "ok": false, "latency_ms": latency, "error": err.Error()}
	}
	defer resp.Body.Close()
	return map[string]any{
		"id":          id,
		"name":        name,
		"ok":          resp.StatusCode < 500,
		"status_code": resp.StatusCode,
		"latency_ms":  latency,
		"endpoint":    endpoint,
	}
}

func (s *Service) ExportGovernanceSnapshot() map[string]any {
	return map[string]any{
		"exported_at":      time.Now().UTC().Format(time.RFC3339),
		"platform":         "OwlayAI (猫头鹰 AI 智算中心)",
		"redacted_secrets": true,
		"gateway_settings": s.GetGatewaySettings(),
		"masking_policy":   s.GetMaskingPolicy(),
		"sharer_split":     s.GetSharerSplitPolicy(),
		"routing_groups":   s.ListRoutingGroups(),
		"intent_config":    s.GetIntentConfig(),
		"middlewares":      s.ListMiddlewares(),
		"search_providers": s.ListSearchProviders(),
		"library":          s.ListLibrary(),
	}
}
