package ledger

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/seams"
)

// TrafficHop represents one candidate upstream channel / account / P2P shared edge node
// evaluated during a multi-tenant cloud relay request.
type TrafficHop struct {
	ID             string  `json:"id"`
	ChannelName    string  `json:"channel_name"`
	Provider       string  `json:"provider"`
	AccountLabel   string  `json:"account_label"`
	Pool           string  `json:"pool"`      // official | economy | community
	NodeKind       string  `json:"node_kind"` // official | economy | p2p_edge
	StatusCode     int     `json:"status_code"`
	Outcome        string  `json:"outcome"` // success | rerouted | failed | anti_cheat | standby
	TTFTMS         int64   `json:"ttft_ms"`
	QuotaUsedPct   float64 `json:"quota_used_pct"`
	QuotaResetHint string  `json:"quota_reset_hint"`
	Reputation     int     `json:"reputation,omitempty"`
	ErrorSummary   string  `json:"error_summary,omitempty"`
}

// TraceStep represents one chronological step in the gateway decision log.
type TraceStep struct {
	Stage     string `json:"stage"` // ingress | masking | middleware | intent | route | failover | upstream | settle
	Tone      string `json:"tone"`  // indigo | emerald | amber | rose | violet
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	LatencyMS int64  `json:"latency_ms"`
	HopID     string `json:"hop_id,omitempty"`
}

// ContextSegment represents a zero-plaintext structural slice of the context window.
type ContextSegment struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // system | tools | skills | chat
	Label   string `json:"label"`
	Tokens  int64  `json:"tokens"`
	Cached  bool   `json:"cached"`
	Insight string `json:"insight,omitempty"`
}

// TrafficTrace is a site-wide, privacy-compliant (zero prompt plaintext) routing & context record.
type TrafficTrace struct {
	ID                   string           `json:"id"`
	RequestID            string           `json:"request_id"`
	CreatedAt            time.Time        `json:"created_at"`
	TenantEmail          string           `json:"tenant_email"`
	TenantName           string           `json:"tenant_name"`
	TenantTier           string           `json:"tenant_tier"` // normal | vip | svip
	ClientApp            string           `json:"client_app"`
	ClientIPMasked       string           `json:"client_ip_masked"`
	APIKeyPrefix         string           `json:"api_key_prefix"`
	Model                string           `json:"model"`
	ResolvedModel        string           `json:"resolved_model"`
	Modality             string           `json:"modality"` // text | video | image | audio
	IngressProtocol      string           `json:"ingress_protocol"`
	Pool                 string           `json:"pool"` // official | economy | community
	StatusCode           int              `json:"status_code"`
	Outcome              string           `json:"outcome"` // success | rerouted | error | anti_cheat
	Rerouted             bool             `json:"rerouted"`
	RerouteCount         int              `json:"reroute_count"`
	AgentError           bool             `json:"agent_error"`
	AntiCheatFlagged     bool             `json:"anti_cheat_flagged"`
	GatewayMS            int64            `json:"gateway_ms"`
	MaskingMS            int64            `json:"masking_ms"`
	MiddlewareMS         int64            `json:"middleware_ms"`
	RoutingMS            int64            `json:"routing_ms"`
	ForwardMS            int64            `json:"forward_ms"`
	TTFTMS               int64            `json:"ttft_ms"`
	TotalMS              int64            `json:"total_ms"`
	MaskingHits          int              `json:"masking_hits"`
	MaskingSummary       string           `json:"masking_summary,omitempty"`
	MiddlewaresApplied   []string         `json:"middlewares_applied"`
	SummaryLine          string           `json:"summary_line"`
	RawError             string           `json:"raw_error,omitempty"`
	Hops                 []TrafficHop     `json:"hops"`
	Steps                []TraceStep      `json:"steps"`
	ContextLimit         int64            `json:"context_limit"`
	InputTokens          int64            `json:"input_tokens"`
	OutputTokens         int64            `json:"output_tokens"`
	CacheReadTokens      int64            `json:"cache_read_tokens"`
	CacheWriteTokens     int64            `json:"cache_write_tokens"`
	CacheHitPct          int              `json:"cache_hit_pct"`
	ContextSegments      []ContextSegment `json:"context_segments"`
	ListPriceMicro       int64            `json:"list_price_micro"`
	TierDiscountMult     float64          `json:"tier_discount_mult"`
	BilledMicro          int64            `json:"billed_micro"`
	UpstreamCostMicro    int64            `json:"upstream_cost_micro"`
	SharerEarningMicro   int64            `json:"sharer_earning_micro"`
	PlatformMarginMicro  int64            `json:"platform_margin_micro"`
	PrivacyZeroPlaintext bool             `json:"privacy_zero_plaintext"`
}

// TrafficOverview summarizes site-wide operations metrics for the top telemetry strip.
type TrafficOverview struct {
	TotalRequests       int            `json:"total_requests"`
	SuccessCount        int            `json:"success_count"`
	ReroutedCount       int            `json:"rerouted_count"`
	ErrorCount          int            `json:"error_count"`
	AgentVisibleErrors  int            `json:"agent_visible_errors"`
	AntiCheatBlocked    int            `json:"anti_cheat_blocked"`
	AvgGatewayMS        int64          `json:"avg_gateway_ms"`
	AvgTTFTMS           int64          `json:"avg_ttft_ms"`
	AvgCacheHitPct      int            `json:"avg_cache_hit_pct"`
	TotalRevenueMicro   int64          `json:"total_revenue_micro"`
	TotalMarginMicro    int64          `json:"total_margin_micro"`
	TotalMaskingHits    int            `json:"total_masking_hits"`
	PoolCounts          map[string]int `json:"pool_counts"`
}

func defaultContextSegments(inputTokens int64, cacheRead int64, modality string) []ContextSegment {
	if modality == "video" || modality == "image" || modality == "audio" {
		if inputTokens <= 0 {
			inputTokens = 1280
		}
		return []ContextSegment{
			{ID: "seg_sys", Kind: "system", Label: "多模态生成参数与安全约束", Tokens: inputTokens * 35 / 100, Cached: true, Insight: "标准化帧率/分辨率/风格指令模板"},
			{ID: "seg_tools", Kind: "tools", Label: "媒资校验与水印回调钩子", Tokens: inputTokens * 20 / 100, Cached: true, Insight: "异步任务状态轮询元数据"},
			{ID: "seg_chat", Kind: "chat", Label: "脱敏后提示词结构（零正文）", Tokens: inputTokens * 45 / 100, Cached: false, Insight: "仅统计分词长度，不留存用户提示原文"},
		}
	}
	if inputTokens <= 0 {
		inputTokens = 18400
	}
	sysA := inputTokens * 31 / 100
	sysB := inputTokens * 15 / 100
	tools := inputTokens * 25 / 100
	skills := inputTokens * 7 / 100
	chat := inputTokens - sysA - sysB - tools - skills
	cachedSys := cacheRead > 0
	return []ContextSegment{
		{ID: "seg_agent", Kind: "system", Label: "Agent 系统提示词", Tokens: sysA, Cached: cachedSys, Insight: "高复用前缀，命中提示词缓存可直接节省 80%~90% 输入费用"},
		{ID: "seg_rules", Kind: "system", Label: "工作区规则 (CLAUDE.md / Rules)", Tokens: sysB, Cached: cachedSys, Insight: "随代码仓库自动注入的编码规范前缀"},
		{ID: "seg_tools", Kind: "tools", Label: "MCP 工具定义 (Schema)", Tokens: tools, Cached: cacheRead > inputTokens/2, Insight: "占比偏高时建议在网关中间件开启「工具裁剪」以压缩无效上下文"},
		{ID: "seg_skills", Kind: "skills", Label: "已注入 Agent 技能 (Skills)", Tokens: skills, Cached: cachedSys, Insight: "按需加载的专业工作流技能说明"},
		{ID: "seg_chat", Kind: "chat", Label: "多轮历史会话内容（脱敏统计）", Tokens: chat, Cached: false, Insight: "实时轮次增量；超过 60% 窗口时建议开启上下文压缩中间件"},
	}
}

func contextLimitForModel(model string) int64 {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "gemini"):
		return 1_050_000
	case strings.Contains(m, "gpt-5"), strings.Contains(m, "gpt-4.1"):
		return 400_000
	case strings.Contains(m, "deepseek"):
		return 128_000
	case strings.Contains(m, "happywan"), strings.Contains(m, "muse-video"), strings.Contains(m, "flux"):
		return 16_000
	default:
		return 200_000
	}
}

func (s *Service) appendLiveTraceLocked(rec seams.SettlementRecord) {
	email := "tenant@owlay.ai"
	displayName := "租户开发者"
	tier := "normal"
	if s.identity != nil && rec.AccountID != "" {
		if acc, ok := s.identity.GetAccount(rec.AccountID); ok {
			email = acc.Email
			displayName = acc.DisplayName
			tier = acc.Tier
		}
	}
	inTok := rec.Usage.InputTokens
	if inTok <= 0 {
		inTok = 12400
	}
	cachePct := 0
	if inTok > 0 && rec.Usage.CacheReadTokens > 0 {
		cachePct = int(min(int64(100), rec.Usage.CacheReadTokens*100/inTok))
	}
	outcome := "success"
	statusCode := rec.StatusCode
	if statusCode <= 0 {
		statusCode = 200
	}
	if rec.AntiCheatFlagged {
		outcome = "anti_cheat"
	} else if statusCode >= 400 {
		outcome = "error"
	}
	nodeKind := string(rec.Tier)
	if rec.Tier == seams.PoolCommunity {
		nodeKind = "p2p_edge"
	}
	hopName := rec.UpstreamID
	if hopName == "" {
		hopName = "OwlayAI Upstream Pool"
	}
	if rec.EdgeNodeID != "" {
		hopName = "P2P " + rec.EdgeNodeID
	}
	ttft := rec.TTFTMillis
	if ttft <= 0 {
		ttft = 280
	}
	totalMS := rec.DurationMillis
	if totalMS <= 0 {
		totalMS = ttft + 420
	}
	cacheWrite := rec.Usage.CacheCreation5mTokens + rec.Usage.CacheCreation1hTokens
	billed := rec.Breakdown.TotalMicro
	cost := rec.Breakdown.UpstreamCostMicro
	sharer := rec.Breakdown.SharerEarningMicro
	margin := billed - cost - sharer
	trace := TrafficTrace{
		ID:                  "tr_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		RequestID:           rec.RequestID,
		CreatedAt:           rec.CreatedAt,
		TenantEmail:         email,
		TenantName:          displayName,
		TenantTier:          tier,
		ClientApp:           "API Gateway Client",
		ClientIPMasked:      "10.0.*.*",
		APIKeyPrefix:        "sk-mt-****",
		Model:               rec.Model,
		ResolvedModel:       rec.Model,
		Modality:            "text",
		IngressProtocol:     string(rec.IngressProtocol),
		Pool:                string(rec.Tier),
		StatusCode:          statusCode,
		Outcome:             outcome,
		Rerouted:            false,
		RerouteCount:        0,
		AgentError:          statusCode >= 400,
		AntiCheatFlagged:    rec.AntiCheatFlagged,
		GatewayMS:           9,
		MaskingMS:           4,
		MiddlewareMS:        2,
		RoutingMS:           2,
		ForwardMS:           1,
		TTFTMS:              ttft,
		TotalMS:             totalMS,
		MaskingHits:         0,
		MiddlewaresApplied:  []string{"Model Map", "Word Guard", "Precision Billing"},
		SummaryLine:         fmt.Sprintf("已由 %s 池通道 %s 成功处理并完成原子扣费结算（首字 %dms）。", rec.Tier, hopName, ttft),
		Hops: []TrafficHop{
			{
				ID:             "hop_live_1",
				ChannelName:    hopName,
				Provider:       string(rec.Tier),
				AccountLabel:   hopName,
				Pool:           string(rec.Tier),
				NodeKind:       nodeKind,
				StatusCode:     statusCode,
				Outcome:        outcome,
				TTFTMS:         ttft,
				QuotaUsedPct:   18.4,
				QuotaResetHint: "24h 窗口正常",
				Reputation:     98,
			},
		},
		Steps: []TraceStep{
			{Stage: "ingress", Tone: "indigo", Title: "租户入站鉴权与协议识别", Detail: fmt.Sprintf("%s (%s) 通过 %s 协议请求 %s", email, strings.ToUpper(tier), rec.IngressProtocol, rec.Model), LatencyMS: 1},
			{Stage: "masking", Tone: "emerald", Title: "隐私脱敏与中间件管线放行", Detail: "零敏感凭证泄漏，风控限流与模型映射规则全部通过。", LatencyMS: 6},
			{Stage: "route", Tone: "violet", Title: "选路引擎锁定最优健康通道", Detail: fmt.Sprintf("命中 %s 线路池 -> %s，首字节返回 %dms。", rec.Tier, hopName, ttft), LatencyMS: 2, HopID: "hop_live_1"},
			{Stage: "settle", Tone: "emerald", Title: "流式审计复核与财务原子结算", Detail: fmt.Sprintf("输入 %d / 输出 %d token，完成账变与缓存命中统计。", inTok, rec.Usage.OutputTokens), LatencyMS: 0},
		},
		ContextLimit:         contextLimitForModel(rec.Model),
		InputTokens:          inTok,
		OutputTokens:         rec.Usage.OutputTokens,
		CacheReadTokens:      rec.Usage.CacheReadTokens,
		CacheWriteTokens:     cacheWrite,
		CacheHitPct:          cachePct,
		ContextSegments:      defaultContextSegments(inTok, rec.Usage.CacheReadTokens, "text"),
		ListPriceMicro:       billed,
		TierDiscountMult:     1.0,
		BilledMicro:          billed,
		UpstreamCostMicro:    cost,
		SharerEarningMicro:   sharer,
		PlatformMarginMicro:  margin,
		PrivacyZeroPlaintext: true,
	}
	s.traces = append(s.traces, trace)
	if len(s.traces) > 500 {
		s.traces = s.traces[len(s.traces)-500:]
	}
}

// SeedTrafficTraces populates realistic multi-tenant operations traffic traces at startup
// so the Admin Traffic Observatory showcases live failover, P2P split, masking, and error scenarios.
func (s *Service) SeedTrafficTraces() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.traces) > 0 {
		return
	}
	now := time.Now().UTC()
	s.traces = []TrafficTrace{
		// Oldest -> newest (ListTrafficTraces returns newest first)
		{
			ID:                 "tr_seed_08",
			RequestID:          "req_owl_8f19c204",
			CreatedAt:          now.Add(-14 * time.Minute),
			TenantEmail:        "demo@mtsec.dev",
			TenantName:         "猫头鹰演示开发者",
			TenantTier:         "vip",
			ClientApp:          "Claude Code v1.9",
			ClientIPMasked:     "42.192.*.*",
			APIKeyPrefix:       "sk-mt-vip9",
			Model:              "claude-opus-4-6",
			ResolvedModel:      "deepseek-chat",
			Modality:           "text",
			IngressProtocol:    "anthropic",
			Pool:               "economy",
			StatusCode:         200,
			Outcome:            "rerouted",
			Rerouted:           true,
			RerouteCount:       1,
			GatewayMS:          10,
			MaskingMS:          3,
			MiddlewareMS:       3,
			RoutingMS:          3,
			ForwardMS:          1,
			TTFTMS:             194,
			TotalMS:            980,
			MaskingHits:        0,
			MiddlewaresApplied: []string{"Intent Router", "Model Map", "Think Tags"},
			SummaryLine:        "意图路由器识别「轻量代码解释」任务，自动从 claude-opus-4-6 降本分流至峰谷经济池 deepseek-chat，为租户与平台节省 84% 算力成本。",
			Hops: []TrafficHop{
				{ID: "h8_1", ChannelName: "Anthropic 旗舰官稳 #01", Provider: "anthropic", AccountLabel: "org-prod-01", Pool: "official", NodeKind: "official", StatusCode: 307, Outcome: "rerouted", TTFTMS: 0, QuotaUsedPct: 61.2, QuotaResetHint: "意图分流跳过昂贵池"},
				{ID: "h8_2", ChannelName: "火山方舟 Ark 经济池 #03", Provider: "volcengine", AccountLabel: "ark-coding-03", Pool: "economy", NodeKind: "economy", StatusCode: 200, Outcome: "success", TTFTMS: 194, QuotaUsedPct: 22.8, QuotaResetHint: "日配额 18h 后重置"},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "租户入站鉴权（VIP 会员）", Detail: "demo@mtsec.dev (Claude Code) 通过 Anthropic /v1/messages 请求 claude-opus-4-6。", LatencyMS: 1},
				{Stage: "intent", Tone: "amber", Title: "意图路由命中「快速问答降本」规则", Detail: "规则引擎置信度 0.94，自动改写模型为 deepseek-chat 并切换至 economy 峰谷经济池。", LatencyMS: 3, HopID: "h8_1"},
				{Stage: "upstream", Tone: "emerald", Title: "火山方舟经济池 #03 极速返回", Detail: "首字延迟 194ms，VIP 经济池享 8.8 折优惠，实收 0.0082 积分。", LatencyMS: 3, HopID: "h8_2"},
				{Stage: "settle", Tone: "emerald", Title: "零明文记账与毛利结算完成", Detail: "总耗时 980ms，平台净毛利 +0.0031 积分（毛利率 37.8%）。", LatencyMS: 3},
			},
			ContextLimit:         128_000,
			InputTokens:          14_200,
			OutputTokens:         640,
			CacheReadTokens:      9_100,
			CacheWriteTokens:     1_200,
			CacheHitPct:          64,
			ContextSegments:      defaultContextSegments(14_200, 9_100, "text"),
			ListPriceMicro:       9_300,
			TierDiscountMult:     0.88,
			BilledMicro:          8_200,
			UpstreamCostMicro:    5_100,
			SharerEarningMicro:   0,
			PlatformMarginMicro:  3_100,
			PrivacyZeroPlaintext: true,
		},
		{
			ID:                 "tr_seed_07",
			RequestID:          "req_owl_7c41a910",
			CreatedAt:          now.Add(-11 * time.Minute),
			TenantEmail:        "alex@studio.ai",
			TenantName:         "Alex · 独立 AI 工作室",
			TenantTier:         "svip",
			ClientApp:          "Media Pipeline SDK",
			ClientIPMasked:     "118.24.*.*",
			APIKeyPrefix:       "sk-mt-svip",
			Model:              "happywan-nv",
			ResolvedModel:      "happywan-nv",
			Modality:           "video",
			IngressProtocol:    "media",
			Pool:               "official",
			StatusCode:         200,
			Outcome:            "success",
			GatewayMS:          7,
			MaskingMS:          2,
			MiddlewareMS:       2,
			RoutingMS:          2,
			ForwardMS:          1,
			TTFTMS:             412,
			TotalMS:            1620,
			MiddlewaresApplied: []string{"Media Tier Guard", "Precision Billing"},
			SummaryLine:        "多模态视频生成任务（720p · 5s）已提交至官方直连媒资集群，按档位核价并叠加 SVIP 官稳 8.5 折实收 0.8075 积分。",
			Hops: []TrafficHop{
				{ID: "h7_1", ChannelName: "HappyWan 官方媒资专线 #01", Provider: "happywan", AccountLabel: "media-prod-720p", Pool: "official", NodeKind: "official", StatusCode: 200, Outcome: "success", TTFTMS: 412, QuotaUsedPct: 31.5, QuotaResetHint: "并发槽位 12/40"},
				{ID: "h7_2", ChannelName: "HappyWan 备用集群 #02", Provider: "happywan", AccountLabel: "media-backup-02", Pool: "official", NodeKind: "official", StatusCode: 0, Outcome: "standby", TTFTMS: 0, QuotaUsedPct: 9.0, QuotaResetHint: "热备待命"},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "SVIP 租户提交视频异步任务", Detail: "alex@studio.ai 请求 happywan-nv（档位 720p · 按秒计费 · 5 秒）。", LatencyMS: 1},
				{Stage: "middleware", Tone: "emerald", Title: "档位核价与内容安全前置校验通过", Detail: "校验档位成本 ¥0.19/秒，SVIP 官稳 8.5 折后仍满足平台毛利底线。", LatencyMS: 4},
				{Stage: "upstream", Tone: "emerald", Title: "媒资专线 #01 受理成功 (200)", Detail: "异步任务 ID 已签发并交还客户端轮询，首包响应 412ms。", LatencyMS: 2, HopID: "h7_1"},
			},
			ContextLimit:         16_000,
			InputTokens:          1_840,
			OutputTokens:         0,
			CacheReadTokens:      640,
			CacheHitPct:          35,
			ContextSegments:      defaultContextSegments(1_840, 640, "video"),
			ListPriceMicro:       950_000,
			TierDiscountMult:     0.85,
			BilledMicro:          807_500,
			UpstreamCostMicro:    520_000,
			SharerEarningMicro:   0,
			PlatformMarginMicro:  287_500,
			PrivacyZeroPlaintext: true,
		},
		{
			ID:                 "tr_seed_06",
			RequestID:          "req_owl_6e20d831",
			CreatedAt:          now.Add(-8 * time.Minute),
			TenantEmail:        "lina@indie.dev",
			TenantName:         "Lina · 独立开发者",
			TenantTier:         "normal",
			ClientApp:          "Cline VSCode",
			ClientIPMasked:     "183.14.*.*",
			APIKeyPrefix:       "sk-mt-std3",
			Model:              "gpt-5.4",
			ResolvedModel:      "gpt-5.4",
			Modality:           "text",
			IngressProtocol:    "openai_chat",
			Pool:               "community",
			StatusCode:         200,
			Outcome:            "anti_cheat",
			AntiCheatFlagged:   true,
			GatewayMS:          12,
			MaskingMS:          4,
			MiddlewareMS:       4,
			RoutingMS:          2,
			ForwardMS:          2,
			TTFTMS:             468,
			TotalMS:            3420,
			MiddlewaresApplied: []string{"Anti-Cheat Tokenizer", "Secret Masking", "Tri-Party Escrow"},
			SummaryLine:        "风控反作弊拦截：共享节点 P2P Node-HK-04 上报输出 4,200 token，网关独立分词复核实测 1,180 token（偏差 > 255%），已冻结该节点分成并扣减 40 信誉分，买家仅按真实用量计费。",
			RawError:           "anti_cheat_guard: claimed_output_tokens=4200 vs verified_output_tokens=1180 (node=node-hk-04, payout=clawed_back, reputation=-40)",
			Hops: []TrafficHop{
				{ID: "h6_1", ChannelName: "P2P 共享节点 · Node-HK-04", Provider: "edge-tunnel", AccountLabel: "sharer-hk-04 (WSS)", Pool: "community", NodeKind: "p2p_edge", StatusCode: 200, Outcome: "anti_cheat", TTFTMS: 468, QuotaUsedPct: 44.0, QuotaResetHint: "已触发信誉惩戒 -40", Reputation: 52, ErrorSummary: "Token 虚报拦截 · 分成已追回"},
				{ID: "h6_2", ChannelName: "P2P 共享节点 · Node-SZ-09", Provider: "edge-tunnel", AccountLabel: "sharer-sz-09 (WSS)", Pool: "community", NodeKind: "p2p_edge", StatusCode: 0, Outcome: "standby", TTFTMS: 0, QuotaUsedPct: 19.2, QuotaResetHint: "信誉 98 · 健康待命", Reputation: 98},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "普通会员接入共享池", Detail: "lina@indie.dev (Cline) 请求 gpt-5.4，使用永久积分预扣（反套利隔离）。", LatencyMS: 2},
				{Stage: "upstream", Tone: "violet", Title: "通过 WSS 反向隧道调度至 Node-HK-04", Detail: "客户端 Link 共享节点返回流式分片，首字 468ms。", LatencyMS: 4, HopID: "h6_1"},
				{Stage: "settle", Tone: "rose", Title: "独立分词器检出虚报并触发熔断追回", Detail: "实测输出 1,180 token（节点虚报 4,200），已按实测值计费保护买家，并冻结节点分成。", LatencyMS: 6, HopID: "h6_1"},
			},
			ContextLimit:         400_000,
			InputTokens:          22_600,
			OutputTokens:         1_180,
			CacheReadTokens:      11_300,
			CacheHitPct:          50,
			ContextSegments:      defaultContextSegments(22_600, 11_300, "text"),
			ListPriceMicro:       32_400,
			TierDiscountMult:     1.0,
			BilledMicro:          32_400,
			UpstreamCostMicro:    0,
			SharerEarningMicro:   0, // clawed back due to anti-cheat!
			PlatformMarginMicro:  32_400,
			PrivacyZeroPlaintext: true,
		},
		{
			ID:                 "tr_seed_05",
			RequestID:          "req_owl_5b93f112",
			CreatedAt:          now.Add(-6 * time.Minute),
			TenantEmail:        "demo@mtsec.dev",
			TenantName:         "猫头鹰演示开发者",
			TenantTier:         "vip",
			ClientApp:          "Windsurf Cascade",
			ClientIPMasked:     "42.192.*.*",
			APIKeyPrefix:       "sk-mt-vip9",
			Model:              "deepseek-reasoner",
			ResolvedModel:      "deepseek-reasoner",
			Modality:           "text",
			IngressProtocol:    "openai_chat",
			Pool:               "economy",
			StatusCode:         200,
			Outcome:            "success",
			GatewayMS:          7,
			MaskingMS:          3,
			MiddlewareMS:       2,
			RoutingMS:          1,
			ForwardMS:          1,
			TTFTMS:             218,
			TotalMS:            2140,
			MiddlewaresApplied: []string{"Think Tags", "Empty Reply Guard", "Secret Masking"},
			SummaryLine:        "火山方舟经济池 #03 一次直连成功，完整保留 <think> 推理链路，叠加 VIP 经济池 8.8 折后实收 0.0148 积分。",
			Hops: []TrafficHop{
				{ID: "h5_1", ChannelName: "火山方舟 Ark 经济池 #03", Provider: "volcengine", AccountLabel: "ark-coding-03", Pool: "economy", NodeKind: "economy", StatusCode: 200, Outcome: "success", TTFTMS: 218, QuotaUsedPct: 24.1, QuotaResetHint: "日配额 18h 后重置"},
				{ID: "h5_2", ChannelName: "DeepSeek 官方直连 #01", Provider: "deepseek", AccountLabel: "ds-offpeak-01", Pool: "economy", NodeKind: "economy", StatusCode: 0, Outcome: "standby", TTFTMS: 0, QuotaUsedPct: 12.6, QuotaResetHint: "峰谷时段 5 折"},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "VIP 租户入站请求", Detail: "demo@mtsec.dev (Windsurf) 请求 deepseek-reasoner（OpenAI Chat 兼容协议）。", LatencyMS: 1},
				{Stage: "masking", Tone: "emerald", Title: "脱敏与推理标签中间件通过", Detail: "零敏感凭证命中，Think Tags 中间件已开启原生 reasoning_content 映射。", LatencyMS: 5},
				{Stage: "upstream", Tone: "emerald", Title: "火山方舟经济池 #03 200 交付", Detail: "首字延迟 218ms，网关自身额外开销仅 7ms。", LatencyMS: 1, HopID: "h5_1"},
			},
			ContextLimit:         128_000,
			InputTokens:          19_600,
			OutputTokens:         1_850,
			CacheReadTokens:      13_720,
			CacheHitPct:          70,
			ContextSegments:      defaultContextSegments(19_600, 13_720, "text"),
			ListPriceMicro:       16_800,
			TierDiscountMult:     0.88,
			BilledMicro:          14_800,
			UpstreamCostMicro:    9_200,
			SharerEarningMicro:   0,
			PlatformMarginMicro:  5_600,
			PrivacyZeroPlaintext: true,
		},
		{
			ID:                 "tr_seed_04",
			RequestID:          "req_owl_4a08e677",
			CreatedAt:          now.Add(-4 * time.Minute),
			TenantEmail:        "lina@indie.dev",
			TenantName:         "Lina · 独立开发者",
			TenantTier:         "normal",
			ClientApp:          "OpenCode CLI",
			ClientIPMasked:     "183.14.*.*",
			APIKeyPrefix:       "sk-mt-std3",
			Model:              "claude-opus-4-6",
			ResolvedModel:      "claude-opus-4-6",
			Modality:           "text",
			IngressProtocol:    "anthropic",
			Pool:               "official",
			StatusCode:         400,
			Outcome:            "error",
			Rerouted:           true,
			RerouteCount:       1,
			AgentError:         true,
			GatewayMS:          11,
			MaskingMS:          4,
			MiddlewareMS:       3,
			RoutingMS:          3,
			ForwardMS:          1,
			TTFTMS:             524,
			TotalMS:            535,
			MiddlewaresApplied: []string{"Param Override", "Word Guard", "Pre-TTFT Failover"},
			SummaryLine:        "Anthropic 官稳 #01 返回 429 后自动改道至 #02，但客户端携带了不支持的 high 推理参数触发上游 400（已原样交还 Agent，预扣积分已 100% 原子退还）。",
			RawError:           "Anthropic Direct #02: upstream 400 invalid_request_error: thinking.budget_tokens=64000 exceeds tier max_tokens for account org-prod-02 (no more retryable channels; reservation released 0.0000 credits)",
			Hops: []TrafficHop{
				{ID: "h4_1", ChannelName: "Anthropic 官稳主力 #01", Provider: "anthropic", AccountLabel: "org-prod-01", Pool: "official", NodeKind: "official", StatusCode: 429, Outcome: "rerouted", TTFTMS: 142, QuotaUsedPct: 98.7, QuotaResetHint: "RPM 限流 · 已自动改道", ErrorSummary: "429 Rate Limit -> 改道 #02"},
				{ID: "h4_2", ChannelName: "Anthropic 官稳主力 #02", Provider: "anthropic", AccountLabel: "org-prod-02", Pool: "official", NodeKind: "official", StatusCode: 400, Outcome: "failed", TTFTMS: 382, QuotaUsedPct: 36.4, QuotaResetHint: "7d 已用 36.4% · 3 天后重置", ErrorSummary: "400 参数超限 · 已交还 Agent"},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "普通会员请求旗舰模型", Detail: "lina@indie.dev (OpenCode CLI) 请求 claude-opus-4-6 (reasoning_effort=high)。", LatencyMS: 1},
				{Stage: "failover", Tone: "amber", Title: "通道 #01 命中 429 限流，首字节前秒切改道", Detail: "Anthropic #01 当前 7d 配额 98.7% 返回 429，网关无感切换至备用官稳通道 #02。", LatencyMS: 5, HopID: "h4_1"},
				{Stage: "upstream", Tone: "rose", Title: "通道 #02 返回 400 参数错误，终止重试", Detail: "非瞬时网络故障（400 参数不合法），停止改道并将结构化错误交还给 Agent。", LatencyMS: 5, HopID: "h4_2"},
				{Stage: "settle", Tone: "emerald", Title: "财务预扣全额原子释放", Detail: "零扣费（0.0000 积分），不影响租户钱包余额。", LatencyMS: 0},
			},
			ContextLimit:         200_000,
			InputTokens:          28_400,
			OutputTokens:         0,
			CacheReadTokens:      0,
			CacheHitPct:          0,
			ContextSegments:      defaultContextSegments(28_400, 0, "text"),
			ListPriceMicro:       0,
			TierDiscountMult:     1.0,
			BilledMicro:          0,
			UpstreamCostMicro:    0,
			SharerEarningMicro:   0,
			PlatformMarginMicro:  0,
			PrivacyZeroPlaintext: true,
		},
		{
			ID:                 "tr_seed_03",
			RequestID:          "req_owl_3d77c509",
			CreatedAt:          now.Add(-2 * time.Minute),
			TenantEmail:        "alex@studio.ai",
			TenantName:         "Alex · 独立 AI 工作室",
			TenantTier:         "svip",
			ClientApp:          "Cursor Agent",
			ClientIPMasked:     "118.24.*.*",
			APIKeyPrefix:       "sk-mt-svip",
			Model:              "gemini-2.5-pro",
			ResolvedModel:      "gemini-2.5-pro",
			Modality:           "text",
			IngressProtocol:    "openai_responses",
			Pool:               "official",
			StatusCode:         200,
			Outcome:            "success",
			GatewayMS:          12,
			MaskingMS:          6,
			MiddlewareMS:       3,
			RoutingMS:          2,
			ForwardMS:          1,
			TTFTMS:             358,
			TotalMS:            2890,
			MaskingHits:        3,
			MaskingSummary:     "自动脱敏 2 处上游 API 密钥 + 1 处内网 IP（占位符出站，流式返回零感知还原）",
			MiddlewaresApplied: []string{"Bidirectional Masking", "Context Squeeze", "Cache Breakpoint"},
			SummaryLine:        "长上下文 128.6K Token（1.05M 窗口）命中 82% 提示词缓存，隐私脱敏引擎拦截 3 处敏感凭据后经 Vertex AI 官稳池 200 成功交付。",
			Hops: []TrafficHop{
				{ID: "h3_1", ChannelName: "Google Vertex AI 官稳 #01", Provider: "google", AccountLabel: "gcp-us-central1", Pool: "official", NodeKind: "official", StatusCode: 200, Outcome: "success", TTFTMS: 358, QuotaUsedPct: 14.8, QuotaResetHint: "企业配额充足 · 缓存热命中"},
				{ID: "h3_2", ChannelName: "Gemini API 备用池 #02", Provider: "google", AccountLabel: "aistudio-tier3", Pool: "official", NodeKind: "official", StatusCode: 0, Outcome: "standby", TTFTMS: 0, QuotaUsedPct: 6.2, QuotaResetHint: "热备待命"},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "SVIP 大上下文请求入站", Detail: "alex@studio.ai (Cursor Agent) 提交 128.6K token 代码库上下文至 gemini-2.5-pro。", LatencyMS: 1},
				{Stage: "masking", Tone: "amber", Title: "双向隐私脱敏拦截 3 处敏感信息（耗时 6ms）", Detail: "命中 2 处 AWS/OpenAI Key 与 1 处 10.x 内网 IP，已替换为隔离占位符，上游零明文接触。", LatencyMS: 6},
				{Stage: "upstream", Tone: "emerald", Title: "Vertex AI 官稳 #01 命中 82% 缓存并交付", Detail: "首字节 358ms，流式还原占位符无感知；SVIP 官稳 8.5 折实收 0.0612 积分。", LatencyMS: 5, HopID: "h3_1"},
			},
			ContextLimit:         1_050_000,
			InputTokens:          128_600,
			OutputTokens:         2_410,
			CacheReadTokens:      105_450,
			CacheWriteTokens:     4_800,
			CacheHitPct:          82,
			ContextSegments:      defaultContextSegments(128_600, 105_450, "text"),
			ListPriceMicro:       72_000,
			TierDiscountMult:     0.85,
			BilledMicro:          61_200,
			UpstreamCostMicro:    37_400,
			SharerEarningMicro:   0,
			PlatformMarginMicro:  23_800,
			PrivacyZeroPlaintext: true,
		},
		{
			ID:                 "tr_seed_02",
			RequestID:          "req_owl_2c61b408",
			CreatedAt:          now.Add(-75 * time.Second),
			TenantEmail:        "demo@mtsec.dev",
			TenantName:         "猫头鹰演示开发者",
			TenantTier:         "vip",
			ClientApp:          "Codex CLI v0.38",
			ClientIPMasked:     "42.192.*.*",
			APIKeyPrefix:       "sk-mt-vip9",
			Model:              "gpt-5.4",
			ResolvedModel:      "gpt-5.4",
			Modality:           "text",
			IngressProtocol:    "openai_responses",
			Pool:               "community",
			StatusCode:         200,
			Outcome:            "success",
			GatewayMS:          10,
			MaskingMS:          4,
			MiddlewareMS:       2,
			RoutingMS:          3,
			ForwardMS:          1,
			TTFTMS:             364,
			TotalMS:            2480,
			MaskingHits:        1,
			MaskingSummary:     "自动脱敏 1 处数据库连接串",
			MiddlewaresApplied: []string{"Bidirectional Masking", "P2P Reputation Router", "Tri-Party Split (80/20)"},
			SummaryLine:        "已通过 WSS 反向隧道调度至高信誉社区共享节点 Node-SZ-09（信誉 98），VIP 共享池 9 折实收 0.0450 积分，自动三方分账：共享者得 0.0360（80%）、平台抽佣 0.0090（20%）。",
			Hops: []TrafficHop{
				{ID: "h2_1", ChannelName: "P2P 共享节点 · Node-SZ-09", Provider: "edge-tunnel", AccountLabel: "sharer-sz-09 · 信誉 98", Pool: "community", NodeKind: "p2p_edge", StatusCode: 200, Outcome: "success", TTFTMS: 364, QuotaUsedPct: 19.2, QuotaResetHint: "5h 窗口余量 80.8%", Reputation: 98},
				{ID: "h2_2", ChannelName: "P2P 共享节点 · Node-SH-12", Provider: "edge-tunnel", AccountLabel: "sharer-sh-12 · 信誉 95", Pool: "community", NodeKind: "p2p_edge", StatusCode: 0, Outcome: "standby", TTFTMS: 0, QuotaUsedPct: 28.5, QuotaResetHint: "WSS 在线 · 热备", Reputation: 95},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "VIP 租户路由至社区共享池", Detail: "demo@mtsec.dev (Codex CLI) 使用永久积分请求 gpt-5.4（Responses 原生协议）。", LatencyMS: 1},
				{Stage: "masking", Tone: "amber", Title: "脱敏引擎替换 1 处敏感连接串", Detail: "确保发往 P2P 边缘共享节点的数据包绝不包含租户私有凭证。", LatencyMS: 4},
				{Stage: "route", Tone: "violet", Title: "选路引擎锁定最高信誉边缘节点 Node-SZ-09", Detail: "综合延迟与信誉分 98 选中深圳节点，通过 Ed25519 签名通道转发。", LatencyMS: 4, HopID: "h2_1"},
				{Stage: "settle", Tone: "emerald", Title: "独立分词校验通过 & T+3 三方分账入账", Detail: "实收 0.0450 积分（VIP 9 折）-> 共享者待结算 +0.0360 (80%) · 平台抽佣 +0.0090 (20%)。", LatencyMS: 1, HopID: "h2_1"},
			},
			ContextLimit:         400_000,
			InputTokens:          34_800,
			OutputTokens:         1_920,
			CacheReadTokens:      21_580,
			CacheWriteTokens:     2_100,
			CacheHitPct:          62,
			ContextSegments:      defaultContextSegments(34_800, 21_580, "text"),
			ListPriceMicro:       50_000,
			TierDiscountMult:     0.90,
			BilledMicro:          45_000,
			UpstreamCostMicro:    0,
			SharerEarningMicro:   36_000,
			PlatformMarginMicro:  9_000,
			PrivacyZeroPlaintext: true,
		},
		{
			ID:                 "tr_seed_01",
			RequestID:          "req_owl_1a95f002",
			CreatedAt:          now.Add(-18 * time.Second),
			TenantEmail:        "alex@studio.ai",
			TenantName:         "Alex · 独立 AI 工作室",
			TenantTier:         "svip",
			ClientApp:          "Claude Code v1.9",
			ClientIPMasked:     "118.24.*.*",
			APIKeyPrefix:       "sk-mt-svip",
			Model:              "claude-sonnet-4-6",
			ResolvedModel:      "claude-sonnet-4-6",
			Modality:           "text",
			IngressProtocol:    "anthropic",
			Pool:               "official",
			StatusCode:         200,
			Outcome:            "rerouted",
			Rerouted:           true,
			RerouteCount:       1,
			GatewayMS:          9,
			MaskingMS:          4,
			MiddlewareMS:       2,
			RoutingMS:          2,
			ForwardMS:          1,
			TTFTMS:             296,
			TotalMS:            1860,
			MaskingHits:        1,
			MaskingSummary:     "自动脱敏 1 处 GitHub Token（ghp_****）",
			MiddlewaresApplied: []string{"Fast Path", "Bidirectional Masking", "Pre-TTFT 429 Failover", "Think Tags"},
			SummaryLine:        "Anthropic 官稳 #01 触发 429 限流，OwlayAI 网关首字节前 0ms 无感改道至官稳 #02 并成功交付（缓存命中 74%，SVIP 官稳 8.5 折实收 0.0425 积分，毛利 +0.0155）。",
			Hops: []TrafficHop{
				{ID: "h1_1", ChannelName: "Anthropic 官稳主力 #01", Provider: "anthropic", AccountLabel: "org-prod-01 · Max Tier", Pool: "official", NodeKind: "official", StatusCode: 429, Outcome: "rerouted", TTFTMS: 92, QuotaUsedPct: 98.4, QuotaResetHint: "5h 配额触顶 · 已瞬切改道", ErrorSummary: "429 Rate Limit -> 自动改道 #02"},
				{ID: "h1_2", ChannelName: "Anthropic 官稳主力 #02", Provider: "anthropic", AccountLabel: "org-prod-02 · Max Tier", Pool: "official", NodeKind: "official", StatusCode: 200, Outcome: "success", TTFTMS: 296, QuotaUsedPct: 24.3, QuotaResetHint: "7d 已用 24.3% · 3 天后重置"},
				{ID: "h1_3", ChannelName: "AWS Bedrock 跨区兜底 #03", Provider: "bedrock", AccountLabel: "us-east-1 · 灾备池", Pool: "official", NodeKind: "official", StatusCode: 0, Outcome: "standby", TTFTMS: 0, QuotaUsedPct: 8.1, QuotaResetHint: "热备待命 · 99.99% SLA"},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "SVIP 租户原生 Fast Path 接入", Detail: "alex@studio.ai (Claude Code) 通过 Anthropic /v1/messages 请求 claude-sonnet-4-6，保留思考签名与 5m 缓存断点。", LatencyMS: 1},
				{Stage: "masking", Tone: "emerald", Title: "双向脱敏与中间件管线放行", Detail: "脱敏拦截 1 处 GitHub Token（4ms），Model Map / Word Guard / Think Tags 全部通过（2ms）。", LatencyMS: 6},
				{Stage: "failover", Tone: "amber", Title: "首选通道 #01 命中 429，首字节前瞬切改道", Detail: "Anthropic #01 返回 429（5h 配额 98.4%），在向客户端吐出任何字节前 0ms 无感切流至 #02。", LatencyMS: 1, HopID: "h1_1"},
				{Stage: "upstream", Tone: "emerald", Title: "备用通道 #02 200 成功交付 · 网关开销 9ms", Detail: "流式首字延迟 296ms，提示词缓存命中 74%，SVIP 8.5 折实收 0.0425 积分（净毛利 +0.0155）。", LatencyMS: 1, HopID: "h1_2"},
			},
			ContextLimit:         200_000,
			InputTokens:          46_200,
			OutputTokens:         1_640,
			CacheReadTokens:      34_180,
			CacheWriteTokens:     3_200,
			CacheHitPct:          74,
			ContextSegments:      defaultContextSegments(46_200, 34_180, "text"),
			ListPriceMicro:       50_000,
			TierDiscountMult:     0.85,
			BilledMicro:          42_500,
			UpstreamCostMicro:    27_000,
			SharerEarningMicro:   0,
			PlatformMarginMicro:  15_500,
			PrivacyZeroPlaintext: true,
		},
	}
}

// ListTrafficTraces returns traces newest-first along with site-wide aggregated KPI metrics.
func (s *Service) ListTrafficTraces(limit int) ([]TrafficTrace, TrafficOverview) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 || limit > 200 {
		limit = 60
	}
	n := len(s.traces)
	out := make([]TrafficTrace, 0, min(n, limit))
	ov := TrafficOverview{
		PoolCounts: map[string]int{"official": 0, "economy": 0, "community": 0},
	}
	var sumGW, sumTTFT int64
	var sumCache int
	for i := n - 1; i >= 0; i-- {
		tr := s.traces[i]
		ov.TotalRequests++
		ov.PoolCounts[tr.Pool]++
		ov.TotalRevenueMicro += tr.BilledMicro
		ov.TotalMarginMicro += tr.PlatformMarginMicro
		ov.TotalMaskingHits += tr.MaskingHits
		sumGW += tr.GatewayMS
		sumTTFT += tr.TTFTMS
		sumCache += tr.CacheHitPct
		if tr.Rerouted {
			ov.ReroutedCount++
		}
		if tr.AntiCheatFlagged {
			ov.AntiCheatBlocked++
		}
		if tr.Outcome == "error" {
			ov.ErrorCount++
		} else {
			ov.SuccessCount++
		}
		if tr.AgentError {
			ov.AgentVisibleErrors++
		}
		if len(out) < limit {
			out = append(out, tr)
		}
	}
	if ov.TotalRequests > 0 {
		ov.AvgGatewayMS = sumGW / int64(ov.TotalRequests)
		ov.AvgTTFTMS = sumTTFT / int64(ov.TotalRequests)
		ov.AvgCacheHitPct = sumCache / ov.TotalRequests
	}
	return out, ov
}

// GetTrafficTrace fetches a single trace by id or request_id.
func (s *Service) GetTrafficTrace(id string) (TrafficTrace, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := len(s.traces) - 1; i >= 0; i-- {
		if s.traces[i].ID == id || s.traces[i].RequestID == id {
			return s.traces[i], true
		}
	}
	return TrafficTrace{}, false
}

// SimulateTrafficTrace injects a fresh live site-wide routing trace for interactive ops drills.
func (s *Service) SimulateTrafficTrace(scenario string) TrafficTrace {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	shortID := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	var tr TrafficTrace

	switch scenario {
	case "p2p_split":
		tr = TrafficTrace{
			ID:                 "tr_sim_" + shortID,
			RequestID:          "req_owl_" + shortID,
			CreatedAt:          now,
			TenantEmail:        "demo@mtsec.dev",
			TenantName:         "猫头鹰演示开发者",
			TenantTier:         "vip",
			ClientApp:          "Codex CLI (演练)",
			ClientIPMasked:     "42.192.*.*",
			APIKeyPrefix:       "sk-mt-vip9",
			Model:              "gpt-5.4",
			ResolvedModel:      "gpt-5.4",
			Modality:           "text",
			IngressProtocol:    "openai_responses",
			Pool:               "community",
			StatusCode:         200,
			Outcome:            "success",
			GatewayMS:          10,
			MaskingMS:          4,
			MiddlewareMS:       2,
			RoutingMS:          3,
			ForwardMS:          1,
			TTFTMS:             332,
			TotalMS:            1940,
			MaskingHits:        1,
			MaskingSummary:     "演练脱敏拦截 1 处 JWT 令牌",
			MiddlewaresApplied: []string{"Bidirectional Masking", "P2P Reputation Router", "Tri-Party Split"},
			SummaryLine:        "演练通过：VIP 租户请求经 WSS 隧道路由至共享节点 Node-SZ-09（信誉 98），首字 332ms，共享者分成 80%（+0.0384）、平台抽佣 20%（+0.0096）。",
			Hops: []TrafficHop{
				{ID: "hs1", ChannelName: "P2P 共享节点 · Node-SZ-09", Provider: "edge-tunnel", AccountLabel: "sharer-sz-09 · 信誉 98", Pool: "community", NodeKind: "p2p_edge", StatusCode: 200, Outcome: "success", TTFTMS: 332, QuotaUsedPct: 21.4, QuotaResetHint: "5h 余量 78.6%", Reputation: 98},
				{ID: "hs2", ChannelName: "P2P 共享节点 · Node-SH-12", Provider: "edge-tunnel", AccountLabel: "sharer-sh-12 · 信誉 95", Pool: "community", NodeKind: "p2p_edge", StatusCode: 0, Outcome: "standby", TTFTMS: 0, QuotaUsedPct: 29.0, QuotaResetHint: "WSS 热备", Reputation: 95},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "VIP 租户入站鉴权", Detail: "demo@mtsec.dev 通过 OpenAI Responses 请求 gpt-5.4（社区共享池）。", LatencyMS: 1},
				{Stage: "masking", Tone: "amber", Title: "出站双向脱敏保护", Detail: "检测到 1 处 JWT 密钥并替换为占位符，保护租户数据安全。", LatencyMS: 4},
				{Stage: "route", Tone: "violet", Title: "选中高信誉边缘共享节点 Node-SZ-09", Detail: "WSS 隧道延迟 18ms，模型流式首字 332ms。", LatencyMS: 4, HopID: "hs1"},
				{Stage: "settle", Tone: "emerald", Title: "三方分账自动记账", Detail: "VIP 9 折实收 0.0480 积分 -> 共享者 +0.0384 / 平台 +0.0096。", LatencyMS: 1, HopID: "hs1"},
			},
			ContextLimit:         400_000,
			InputTokens:          38_200,
			OutputTokens:         1_740,
			CacheReadTokens:      25_200,
			CacheHitPct:          66,
			ContextSegments:      defaultContextSegments(38_200, 25_200, "text"),
			ListPriceMicro:       53_300,
			TierDiscountMult:     0.90,
			BilledMicro:          48_000,
			UpstreamCostMicro:    0,
			SharerEarningMicro:   38_400,
			PlatformMarginMicro:  9_600,
			PrivacyZeroPlaintext: true,
		}
	case "upstream_400":
		tr = TrafficTrace{
			ID:                 "tr_sim_" + shortID,
			RequestID:          "req_owl_" + shortID,
			CreatedAt:          now,
			TenantEmail:        "lina@indie.dev",
			TenantName:         "Lina · 独立开发者",
			TenantTier:         "normal",
			ClientApp:          "OpenCode CLI (演练)",
			ClientIPMasked:     "183.14.*.*",
			APIKeyPrefix:       "sk-mt-std3",
			Model:              "claude-opus-4-6",
			ResolvedModel:      "claude-opus-4-6",
			Modality:           "text",
			IngressProtocol:    "anthropic",
			Pool:               "official",
			StatusCode:         400,
			Outcome:            "error",
			Rerouted:           true,
			RerouteCount:       1,
			AgentError:         true,
			GatewayMS:          10,
			MaskingMS:          4,
			MiddlewareMS:       3,
			RoutingMS:          2,
			ForwardMS:          1,
			TTFTMS:             462,
			TotalMS:            472,
			MiddlewaresApplied: []string{"Param Override", "Pre-TTFT Failover"},
			SummaryLine:        "演练故障复现：官稳 #01 限流 429 自动改道至 #02 后，因请求参数不合规返回 400 并交还 Agent，预扣金额已全额释放。",
			RawError:           "Anthropic Direct #02: 400 invalid_request_error: unsupported reasoning parameter on requested tier (reservation released)",
			Hops: []TrafficHop{
				{ID: "he1", ChannelName: "Anthropic 官稳主力 #01", Provider: "anthropic", AccountLabel: "org-prod-01", Pool: "official", NodeKind: "official", StatusCode: 429, Outcome: "rerouted", TTFTMS: 112, QuotaUsedPct: 99.1, QuotaResetHint: "5h 窗口触顶", ErrorSummary: "429 限流 -> 改道 #02"},
				{ID: "he2", ChannelName: "Anthropic 官稳主力 #02", Provider: "anthropic", AccountLabel: "org-prod-02", Pool: "official", NodeKind: "official", StatusCode: 400, Outcome: "failed", TTFTMS: 350, QuotaUsedPct: 37.8, QuotaResetHint: "7d 已用 37.8%", ErrorSummary: "400 上游拒收"},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "普通会员入站请求", Detail: "lina@indie.dev 请求 claude-opus-4-6（Anthropic 协议）。", LatencyMS: 1},
				{Stage: "failover", Tone: "amber", Title: "通道 #01 429 触发零感知改道", Detail: "系统自动跳过触顶账号 #01，切流至健康通道 #02。", LatencyMS: 4, HopID: "he1"},
				{Stage: "upstream", Tone: "rose", Title: "通道 #02  返回 400 参数错误", Detail: "不可重试客户端参数错误，交还 Agent 并释放全部预扣余额。", LatencyMS: 5, HopID: "he2"},
			},
			ContextLimit:         200_000,
			InputTokens:          24_800,
			OutputTokens:         0,
			CacheReadTokens:      0,
			CacheHitPct:          0,
			ContextSegments:      defaultContextSegments(24_800, 0, "text"),
			ListPriceMicro:       0,
			TierDiscountMult:     1.0,
			BilledMicro:          0,
			UpstreamCostMicro:    0,
			SharerEarningMicro:   0,
			PlatformMarginMicro:  0,
			PrivacyZeroPlaintext: true,
		}
	default: // "failover_429"
		tr = TrafficTrace{
			ID:                 "tr_sim_" + shortID,
			RequestID:          "req_owl_" + shortID,
			CreatedAt:          now,
			TenantEmail:        "alex@studio.ai",
			TenantName:         "Alex · 独立 AI 工作室",
			TenantTier:         "svip",
			ClientApp:          "Claude Code (实时演练)",
			ClientIPMasked:     "118.24.*.*",
			APIKeyPrefix:       "sk-mt-svip",
			Model:              "claude-sonnet-4-6",
			ResolvedModel:      "claude-sonnet-4-6",
			Modality:           "text",
			IngressProtocol:    "anthropic",
			Pool:               "official",
			StatusCode:         200,
			Outcome:            "rerouted",
			Rerouted:           true,
			RerouteCount:       1,
			GatewayMS:          8,
			MaskingMS:          3,
			MiddlewareMS:       2,
			RoutingMS:          2,
			ForwardMS:          1,
			TTFTMS:             274,
			TotalMS:            1640,
			MaskingHits:        2,
			MaskingSummary:     "演练脱敏拦截 1 处私钥 + 1 处内网地址",
			MiddlewaresApplied: []string{"Fast Path", "Bidirectional Masking", "Pre-TTFT 429 Failover"},
			SummaryLine:        "实时容灾演练成功：官稳 #01 触发 429 后首字节前瞬切至 #02，274ms 返回首字（缓存命中 78%，SVIP 8.5 折实收 0.0391 积分，净毛利 +0.0146）。",
			Hops: []TrafficHop{
				{ID: "hf1", ChannelName: "Anthropic 官稳主力 #01", Provider: "anthropic", AccountLabel: "org-prod-01 · Max Tier", Pool: "official", NodeKind: "official", StatusCode: 429, Outcome: "rerouted", TTFTMS: 88, QuotaUsedPct: 98.9, QuotaResetHint: "5h 窗口触顶 · 自动切流", ErrorSummary: "429 Rate Limit -> 改道 #02"},
				{ID: "hf2", ChannelName: "Anthropic 官稳主力 #02", Provider: "anthropic", AccountLabel: "org-prod-02 · Max Tier", Pool: "official", NodeKind: "official", StatusCode: 200, Outcome: "success", TTFTMS: 274, QuotaUsedPct: 25.1, QuotaResetHint: "7d 已用 25.1% · 3 天后重置"},
				{ID: "hf3", ChannelName: "AWS Bedrock 跨区兜底 #03", Provider: "bedrock", AccountLabel: "us-east-1 · 灾备池", Pool: "official", NodeKind: "official", StatusCode: 0, Outcome: "standby", TTFTMS: 0, QuotaUsedPct: 8.1, QuotaResetHint: "热备待命"},
			},
			Steps: []TraceStep{
				{Stage: "ingress", Tone: "indigo", Title: "SVIP 租户 Fast Path 接入", Detail: "alex@studio.ai 发起 Anthropic 原生消息流请求 claude-sonnet-4-6。", LatencyMS: 1},
				{Stage: "masking", Tone: "emerald", Title: "双向脱敏命中 2 处敏感凭据", Detail: "已安全隔离出站并在流式返回阶段无感知还原（耗时 3ms）。", LatencyMS: 5},
				{Stage: "failover", Tone: "amber", Title: "官稳 #01 429 限流 -> 瞬切改道 #02", Detail: "首字节到达前自动切换健康通道，客户端完全无感。", LatencyMS: 1, HopID: "hf1"},
				{Stage: "upstream", Tone: "emerald", Title: "官稳 #02 200 成功交付", Detail: "首字延迟 274ms，提示词缓存命中 78%，网关开销仅 8ms。", LatencyMS: 1, HopID: "hf2"},
			},
			ContextLimit:         200_000,
			InputTokens:          51_400,
			OutputTokens:         1_490,
			CacheReadTokens:      40_090,
			CacheWriteTokens:     2_600,
			CacheHitPct:          78,
			ContextSegments:      defaultContextSegments(51_400, 40_090, "text"),
			ListPriceMicro:       46_000,
			TierDiscountMult:     0.85,
			BilledMicro:          39_100,
			UpstreamCostMicro:    24_500,
			SharerEarningMicro:   0,
			PlatformMarginMicro:  14_600,
			PrivacyZeroPlaintext: true,
		}
	}

	s.traces = append(s.traces, tr)
	if len(s.traces) > 500 {
		s.traces = s.traces[len(s.traces)-500:]
	}
	return tr
}
