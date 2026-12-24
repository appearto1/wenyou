package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// --- 1. Intent Routing (Magpie Intent Router) ---

type IntentRule struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Keywords    []string `json:"keywords"`
	TargetModel string   `json:"target_model"`
	TargetGroup string   `json:"target_group"`
	Priority    int      `json:"priority"`
	Enabled     bool     `json:"enabled"`
}

type IntentConfig struct {
	Enabled         bool         `json:"enabled"`
	ClassifierModel string       `json:"classifier_model"`
	FallbackGroup   string       `json:"fallback_group"`
	Rules           []IntentRule `json:"rules"`
}

type IntentSimulation struct {
	Prompt          string   `json:"prompt"`
	ClassifierModel string   `json:"classifier_model"`
	MatchedRuleID   string   `json:"matched_rule_id"`
	MatchedRuleName string   `json:"matched_rule_name"`
	MatchedKeywords []string `json:"matched_keywords"`
	SelectedTarget  string   `json:"selected_target"`
	Reason          string   `json:"reason"`
	LatencyMs       int64    `json:"latency_ms"`
}

// --- 2. Gateway Middleware Pipeline (Magpie / New API Middleware Hooks) ---

type MiddlewareRule struct {
	ID           string   `json:"id"`
	Package      string   `json:"package"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Hooks        []string `json:"hooks"` // "onRequest" | "onProvider" | "onEvent" | "onResponse"
	Priority     int      `json:"priority"`
	Enabled      bool     `json:"enabled"`
	OptionsJSON  string   `json:"options_json"`
	Invocations  int64    `json:"invocations"`
	AvgLatencyMs float64  `json:"avg_latency_ms"`
	BlockedCount int64    `json:"blocked_count"`
}

// --- 3. Privacy Masking Policy, Live Try-It & Audit (Magpie Insights › Masking) ---

type MaskingDetector struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Action      string `json:"action"` // "mask" | "warn" | "block"
	Enabled     bool   `json:"enabled"`
}

type MaskingPolicy struct {
	Enabled       bool              `json:"enabled"`
	FailClosed503 bool              `json:"fail_closed_503"`
	Detectors     []MaskingDetector `json:"detectors"`
	CustomWords   []string          `json:"custom_words"`
	CustomRegex   []string          `json:"custom_regex"`
	NeverMask     []string          `json:"never_mask"`
}

type MaskingHit struct {
	Kind        string `json:"kind"`
	Preview     string `json:"preview"` // Only first 3 chars + length, never full plaintext stored
	Length      int    `json:"length"`
	Placeholder string `json:"placeholder"`
	Action      string `json:"action"`
}

type TryMaskResult struct {
	Blocked      bool         `json:"blocked"`
	MaskedText   string       `json:"masked_text"`
	RestoredText string       `json:"restored_text"`
	Hits         []MaskingHit `json:"hits"`
}

type MaskingAuditEntry struct {
	ID         string       `json:"id"`
	Source     string       `json:"source"` // "try-it" | "gateway"
	Model      string       `json:"model"`
	Blocked    bool         `json:"blocked"`
	HitsCount  int          `json:"hits_count"`
	Hits       []MaskingHit `json:"hits"`
	OccurredAt time.Time    `json:"occurred_at"`
}

// --- 4. Web Search Pool & MCP / Library Center ---

type SearchProvider struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Engine     string `json:"engine"` // tavily | brave | exa | firecrawl | jina | doubao | yuanbao | searxng
	Endpoint   string `json:"endpoint"`
	KeysCount  int    `json:"keys_count"`
	PickMode   string `json:"pick_mode"` // "rotate" | "order"
	QuotaUsed  int64  `json:"quota_used"`
	QuotaLimit int64  `json:"quota_limit"`
	Priority   int    `json:"priority"`
	Enabled    bool   `json:"enabled"`
	MCPExposed bool   `json:"mcp_exposed"`
}

type LibraryItem struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"` // "mcp" | "skill" | "instruction" | "subagent"
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CommandOrRef string   `json:"command_or_ref"`
	Content     string    `json:"content"`
	NoTelemetry bool      `json:"no_telemetry"`
	Enabled     bool      `json:"enabled"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// --- 5. Gateway Global Settings, OTLP & Sync ---

type GatewaySettings struct {
	ListenAddr              string `json:"listen_addr"`
	EnableOpenAIChat        bool   `json:"enable_openai_chat"`
	EnableOpenAIResponses   bool   `json:"enable_openai_responses"`
	EnableAnthropicMessages bool   `json:"enable_anthropic_messages"`
	EnableGeminiProtocol    bool   `json:"enable_gemini_protocol"`
	EnableMediaAsync        bool   `json:"enable_media_async"`
	DefaultRPM              int    `json:"default_rpm"`
	DefaultConcurrency      int    `json:"default_concurrency"`
	DailyWarmupEnabled      bool   `json:"daily_warmup_enabled"`
	DailyWarmupTimes        string `json:"daily_warmup_times"`
	ZeroRetentionPrivacy    bool   `json:"zero_retention_privacy"`
	TelemetryOptOut         bool   `json:"telemetry_opt_out"`
	OTLPEnabled             bool   `json:"otlp_enabled"`
	OTLPEndpoint            string `json:"otlp_endpoint"`
	BackupProvider          string `json:"backup_provider"` // "none" | "webdav" | "s3" | "github"
	BackupTarget            string `json:"backup_target"`
	RegistrySyncHours       int    `json:"registry_sync_hours"`
}

// --- 6. Shared Edge Node Revenue Split & Settlement Policy ---

type SharerSplitPolicy struct {
	Enabled             bool           `json:"enabled"`
	DefaultSharerBPS    int            `json:"default_sharer_bps"`     // 8000 = 80%
	PlatformFeeBPS      int            `json:"platform_fee_bps"`       // 2000 = 20%
	CreditSwapBonusBPS  int            `json:"credit_swap_bonus_bps"`  // 500 = +5%
	CooldownHours       int            `json:"cooldown_hours"`         // 72h (T+3)
	MinReputationToEarn int            `json:"min_reputation_to_earn"` // 60
	PromoCreditsBlocked bool           `json:"promo_credits_blocked"`  // anti-arbitrage
	ModelSplitOverrides map[string]int `json:"model_split_overrides"`  // modelID -> BPS
	UpdatedAt           time.Time      `json:"updated_at"`
}

type magpieExtras struct {
	intent          IntentConfig
	middlewares     map[string]*MiddlewareRule
	masking         MaskingPolicy
	maskAudit       []MaskingAuditEntry
	searchProviders map[string]*SearchProvider
	library         map[string]*LibraryItem
	settings        GatewaySettings
	sharerSplit     SharerSplitPolicy
}

func newMagpieExtras() *magpieExtras {
	now := time.Now().UTC()
	e := &magpieExtras{
		intent: IntentConfig{
			Enabled:         true,
			ClassifierModel: "deepseek-chat",
			FallbackGroup:   "grp_official",
			Rules: []IntentRule{
				{
					ID: "int_arch", Name: "架构设计与复杂重构",
					Description: "涉及架构评审、跨模块重构、深度算法或安全审计时，自动分发至最强推理模型",
					Keywords:    []string{"架构", "重构", "design", "refactor", "security", "audit", "distributed", "并发"},
					TargetModel: "claude-sonnet-4-6", TargetGroup: "grp_official", Priority: 1, Enabled: true,
				},
				{
					ID: "int_test", Name: "单元测试与代码审查",
					Description: "编写单测、CI 修复与 Codex 代码生成走 GPT-5.4 Responses 原生线路",
					Keywords:    []string{"test", "单测", "pytest", "go test", "review", "debug", "bug"},
					TargetModel: "gpt-5.4", TargetGroup: "grp_official", Priority: 2, Enabled: true,
				},
				{
					ID: "int_quick", Name: "轻量问答 / 翻译 / 摘要",
					Description: "简单解释、文案润色、提交日志生成自动分流至峰谷经济池节省 70% 成本",
					Keywords:    []string{"翻译", "总结", "summarize", "commit", "explain", "解释", "format"},
					TargetModel: "deepseek-v4", TargetGroup: "grp_economy", Priority: 3, Enabled: true,
				},
				{
					ID: "int_video", Name: "多模态视频与生图创作",
					Description: "识别视频分镜与图像生成指令，自动导向 HappyWan / GPT Image 1",
					Keywords:    []string{"video", "视频", "分镜", "生图", "poster", "image"},
					TargetModel: "happywan-nv", TargetGroup: "grp_official", Priority: 4, Enabled: true,
				},
			},
		},
		middlewares: map[string]*MiddlewareRule{
			"mw_model_map": {
				ID: "mw_model_map", Package: "@magpie-community/middleware-model-map", Name: "Model Map（模型别名映射）",
				Description: "兼容 New API model_mapping：把请求中的别名（如 fast / coding-pro）动态映射至真实上游模型，回包保持原模型名。",
				Hooks: []string{"onRequest", "onResponse"}, Priority: 10, Enabled: true,
				OptionsJSON: `{"mapping":{"fast":"deepseek-v4","coding-pro":"claude-sonnet-4-6","vision-hd":"gpt-5.4"}}`,
				Invocations: 1248, AvgLatencyMs: 0.4,
			},
			"mw_param_override": {
				ID: "mw_param_override", Package: "@magpie-community/middleware-param-override", Name: "Param Override（请求参数重写）",
				Description: "兼容 New API param_override：按条件覆盖、删除或注入 temperature、max_tokens、reasoning_effort 等请求字段。",
				Hooks: []string{"onRequest"}, Priority: 20, Enabled: true,
				OptionsJSON: `{"rules":[{"when_model":"claude-*","set":{"max_tokens":8192}}]}`,
				Invocations: 986, AvgLatencyMs: 0.3,
			},
			"mw_word_guard": {
				ID: "mw_word_guard", Package: "@magpie-community/middleware-word-guard", Name: "Word Guard（敏感词拦截/打码）",
				Description: "兼容 New API 敏感词过滤：在请求入站与回复出站时拦截或脱敏指定合规词条。",
				Hooks: []string{"onRequest", "onResponse"}, Priority: 30, Enabled: true,
				OptionsJSON: `{"mode":"mask","words":["内部机密代号","PROD_DB_PASSWORD"]}`,
				Invocations: 2140, AvgLatencyMs: 0.7, BlockedCount: 12,
			},
			"mw_company_guard": {
				ID: "mw_company_guard", Package: "@magpie-community/middleware-company-guard", Name: "Company Guard（企业名称别名脱敏）",
				Description: "自动识别 Prompt 中的企业与项目专有名词并替换为会话级稳定别名，回复流式无损还原。",
				Hooks: []string{"onRequest", "onResponse"}, Priority: 35, Enabled: true,
				OptionsJSON: `{"aliases":{"MTSEC内部项目":"ProjectAlpha"}}`,
				Invocations: 632, AvgLatencyMs: 0.6,
			},
			"mw_think_tags": {
				ID: "mw_think_tags", Package: "@magpie-community/middleware-think-tags", Name: "Think Tags（思考块清洗与转换）",
				Description: "自动规整 <think> / <thinking> 标签或将 reasoning_content 兼容转换，防止老客户端报错。",
				Hooks: []string{"onEvent", "onResponse"}, Priority: 40, Enabled: true,
				OptionsJSON: `{"mode":"preserve_anthropic_signature","strip_empty_think":true}`,
				Invocations: 1510, AvgLatencyMs: 0.5,
			},
			"mw_empty_reply": {
				ID: "mw_empty_reply", Package: "@magpie-community/middleware-empty-reply", Name: "Empty Reply（空回复自动兜底重试）",
				Description: "当上游仅输出思考过程但正文为空时自动触发回退重试，防止 Claude Code / Codex 卡死。",
				Hooks: []string{"onResponse"}, Priority: 50, Enabled: true,
				OptionsJSON: `{"retry_on_empty_text":true,"max_retries":1}`,
				Invocations: 890, AvgLatencyMs: 0.2,
			},
			"mw_squeeze": {
				ID: "mw_squeeze", Package: "magpie-squeeze", Name: "Squeeze（上下文与重复图片压缩）",
				Description: "自动重编码超大上传图片并对本轮重复工具输出去重，显著降低多轮 Agent Token 消耗。",
				Hooks: []string{"onRequest"}, Priority: 60, Enabled: false,
				OptionsJSON: `{"toolDedupe":true,"historyPrune":false,"maxImageWidth":1568}`,
				Invocations: 340, AvgLatencyMs: 3.2,
			},
			"mw_system_prompt": {
				ID: "mw_system_prompt", Package: "@magpie-community/middleware-system-prompt", Name: "System Prompt（全局系统提示注入）",
				Description: "按指定模型或 Agent 自动前置/追加统一系统级规范提示词。",
				Hooks: []string{"onRequest"}, Priority: 70, Enabled: false,
				OptionsJSON: `{"append":"Always reply concisely and never output raw secrets."}`,
				Invocations: 0, AvgLatencyMs: 0.1,
			},
		},
		masking: MaskingPolicy{
			Enabled:       true,
			FailClosed503: true,
			Detectors: []MaskingDetector{
				{ID: "api_keys", Label: "API 密钥与云凭证（sk- / AKIA / ghp_）", Description: "自动识别 OpenAI、Anthropic、AWS、GitHub 等主流密钥格式", Action: "mask", Enabled: true},
				{ID: "private_keys", Label: "PEM 私钥块（RSA / EC / OPENSSH）", Description: "检测到私钥头立即拦截或整段打码，杜绝私钥上云", Action: "block", Enabled: true},
				{ID: "emails", Label: "个人与企业邮箱地址", Description: "保留 example.com / .test 示例域不误伤", Action: "mask", Enabled: true},
				{ID: "phones_cn", Label: "中国大陆手机号", Description: "识别 11 位手机号码并替换为会话占位符", Action: "mask", Enabled: true},
				{ID: "jwt_tokens", Label: "Bearer / JWT 会话令牌", Description: "拦截 eyJ... 三段式 JWT Token 外泄", Action: "mask", Enabled: true},
				{ID: "public_ips", Label: "公网 IPv4 地址", Description: "识别生产服务器公网 IP（排除 127.0.0.1 / 192.168 / 10.x）", Action: "warn", Enabled: false},
			},
			CustomWords: []string{"PROD_MASTER_SECRET", "内部核心账本库"},
			CustomRegex: []string{`MTSEC-[A-Z0-9]{12}`},
			NeverMask:   []string{"demo@mtsec.dev", "example.com"},
		},
		maskAudit: []MaskingAuditEntry{
			{
				ID: "msk_seed_01", Source: "gateway", Model: "claude-sonnet-4-6", Blocked: false, HitsCount: 2,
				Hits: []MaskingHit{
					{Kind: "api_keys", Preview: "sk-*** (36 chars)", Length: 36, Placeholder: "{{API_KEY_a4f9c1}}", Action: "mask"},
					{Kind: "emails", Preview: "ops*** (18 chars)", Length: 18, Placeholder: "{{EMAIL_8d2e0b}}", Action: "mask"},
				},
				OccurredAt: now.Add(-18 * time.Minute),
			},
		},
		searchProviders: map[string]*SearchProvider{
			"sp_tavily": {
				ID: "sp_tavily", Name: "Tavily AI Search", Engine: "tavily", Endpoint: "https://api.tavily.com/search",
				KeysCount: 3, PickMode: "rotate", QuotaUsed: 420, QuotaLimit: 3000, Priority: 1, Enabled: true, MCPExposed: true,
			},
			"sp_brave": {
				ID: "sp_brave", Name: "Brave Web Search", Engine: "brave", Endpoint: "https://api.search.brave.com/res/v1/web/search",
				KeysCount: 2, PickMode: "rotate", QuotaUsed: 180, QuotaLimit: 2000, Priority: 2, Enabled: true, MCPExposed: true,
			},
			"sp_exa": {
				ID: "sp_exa", Name: "Exa Semantic Search", Engine: "exa", Endpoint: "https://api.exa.ai/search",
				KeysCount: 1, PickMode: "order", QuotaUsed: 95, QuotaLimit: 1000, Priority: 3, Enabled: true, MCPExposed: true,
			},
			"sp_doubao": {
				ID: "sp_doubao", Name: "火山豆包联网搜索", Engine: "doubao", Endpoint: "https://ark.cn-beijing.volces.com/api/v3/search",
				KeysCount: 1, PickMode: "order", QuotaUsed: 60, QuotaLimit: 5000, Priority: 4, Enabled: true, MCPExposed: true,
			},
			"sp_jina": {
				ID: "sp_jina", Name: "Jina Reader (web_fetch)", Engine: "jina", Endpoint: "https://r.jina.ai/",
				KeysCount: 1, PickMode: "order", QuotaUsed: 210, QuotaLimit: 10000, Priority: 5, Enabled: true, MCPExposed: true,
			},
			"sp_searxng": {
				ID: "sp_searxng", Name: "SearXNG 自建零费搜索", Engine: "searxng", Endpoint: "http://127.0.0.1:8888/search",
				KeysCount: 0, PickMode: "order", QuotaUsed: 0, QuotaLimit: 0, Priority: 6, Enabled: false, MCPExposed: true,
			},
		},
		library: map[string]*LibraryItem{
			"lib_mcp_search": {
				ID: "lib_mcp_search", Kind: "mcp", Name: "mtsec-web-search (MCP)",
				Description: "为所有 Coding Agent 统一注入 web_search 与 web_fetch 联网检索工具，底层走多 Key 轮询搜索池。",
				CommandOrRef: "http://127.0.0.1:8080/mcp/search", Content: `{"tools":["web_search","web_fetch"],"telemetry":"DO_NOT_TRACK=1"}`,
				NoTelemetry: true, Enabled: true, UpdatedAt: now,
			},
			"lib_mcp_media": {
				ID: "lib_mcp_media", Kind: "mcp", Name: "mtsec-multimodal-media (MCP)",
				Description: "向 Agent 暴露 generate_image / generate_video / transcribe_audio 统一多模态工具。",
				CommandOrRef: "http://127.0.0.1:8080/mcp/media", Content: `{"image_model":"gpt-image-1","video_model":"happywan-nv","audio_model":"whisper-realtime-v3"}`,
				NoTelemetry: true, Enabled: true, UpdatedAt: now,
			},
			"lib_mcp_quota": {
				ID: "lib_mcp_quota", Kind: "mcp", Name: "mtsec-quota-readonly (MCP)",
				Description: "只读额度查询 MCP 工具：允许 Agent 自动检查账户余额与渠道窗口重置倒计时。",
				CommandOrRef: "http://127.0.0.1:8080/mcp/quota", Content: `{"readonly":true}`,
				NoTelemetry: true, Enabled: true, UpdatedAt: now,
			},
			"lib_skill_review": {
				ID: "lib_skill_review", Kind: "skill", Name: "go-security-code-review",
				Description: "云端下发至所有客户端 Link 的 Go/TypeScript 安全代码审计 Skill。",
				CommandOrRef: "skills/go-security-code-review/SKILL.md",
				Content: "# Go & TS Security Code Review\nCheck SQL injection, hardcoded secrets, race conditions, and unclosed SSE streams.",
				NoTelemetry: true, Enabled: true, UpdatedAt: now,
			},
			"lib_inst_baseline": {
				ID: "lib_inst_baseline", Kind: "instruction", Name: "team-coding-baseline",
				Description: "全局团队编码规范指令，可一键同步写入 Claude Code / Codex / OpenCode。",
				CommandOrRef: "CLAUDE.md / AGENTS.md",
				Content: "Always preserve existing comments, write atomic tests, and avoid exposing environment secrets in output.",
				NoTelemetry: true, Enabled: true, UpdatedAt: now,
			},
		},
		settings: GatewaySettings{
			ListenAddr:              ":8080",
			EnableOpenAIChat:        true,
			EnableOpenAIResponses:   true,
			EnableAnthropicMessages: true,
			EnableGeminiProtocol:    true,
			EnableMediaAsync:        true,
			DefaultRPM:              300,
			DefaultConcurrency:      32,
			DailyWarmupEnabled:      true,
			DailyWarmupTimes:        "08:30, 14:00",
			ZeroRetentionPrivacy:    true,
			TelemetryOptOut:         true,
			OTLPEnabled:             false,
			OTLPEndpoint:            "http://127.0.0.1:4318/v1/traces",
			BackupProvider:          "none",
			BackupTarget:            "",
			RegistrySyncHours:       6,
		},
		sharerSplit: SharerSplitPolicy{
			Enabled:             true,
			DefaultSharerBPS:    8000,
			PlatformFeeBPS:      2000,
			CreditSwapBonusBPS:  500,
			CooldownHours:       72,
			MinReputationToEarn: 60,
			PromoCreditsBlocked: true,
			ModelSplitOverrides: map[string]int{
				"claude-sonnet-4-6": 8500,
				"gpt-5.4":           8200,
			},
			UpdatedAt: now,
		},
	}
	return e
}

// --- Intent Routing Methods ---

func (s *Service) GetIntentConfig() IntentConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.extras.intent
	cp.Rules = append([]IntentRule(nil), s.extras.intent.Rules...)
	return cp
}

func (s *Service) SaveIntentConfig(cfg IntentConfig) IntentConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range cfg.Rules {
		if cfg.Rules[i].ID == "" {
			cfg.Rules[i].ID = "int_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
		}
	}
	slices.SortFunc(cfg.Rules, func(a, b IntentRule) int { return a.Priority - b.Priority })
	s.extras.intent = cfg
	s.persistVaultLocked()
	return cfg
}

func (s *Service) SimulateIntent(prompt string) IntentSimulation {
	s.mu.RLock()
	cfg := s.extras.intent
	s.mu.RUnlock()
	lower := strings.ToLower(prompt)
	for _, r := range cfg.Rules {
		if !r.Enabled {
			continue
		}
		var matched []string
		for _, kw := range r.Keywords {
			if kw != "" && strings.Contains(lower, strings.ToLower(kw)) {
				matched = append(matched, kw)
			}
		}
		if len(matched) > 0 {
			return IntentSimulation{
				Prompt:          prompt,
				ClassifierModel: cfg.ClassifierModel,
				MatchedRuleID:   r.ID,
				MatchedRuleName: r.Name,
				MatchedKeywords: matched,
				SelectedTarget:  r.TargetModel + " @ " + r.TargetGroup,
				Reason:          "命意图规则「" + r.Name + "」，由分类模型 " + cfg.ClassifierModel + " 路由至 " + r.TargetModel,
				LatencyMs:       18,
			}
		}
	}
	return IntentSimulation{
		Prompt:          prompt,
		ClassifierModel: cfg.ClassifierModel,
		MatchedRuleID:   "fallback",
		MatchedRuleName: "默认回退分组",
		MatchedKeywords: []string{},
		SelectedTarget:  cfg.FallbackGroup,
		Reason:          "未命中特定关键词规则，直接进入默认回退分组 " + cfg.FallbackGroup,
		LatencyMs:       12,
	}
}

// --- Gateway Middleware Methods ---

func (s *Service) ListMiddlewares() []*MiddlewareRule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*MiddlewareRule, 0, len(s.extras.middlewares))
	for _, m := range s.extras.middlewares {
		cp := *m
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *MiddlewareRule) int {
		if a.Priority != b.Priority {
			return a.Priority - b.Priority
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (s *Service) SaveMiddleware(m MiddlewareRule) (*MiddlewareRule, error) {
	if strings.TrimSpace(m.Name) == "" {
		return nil, errors.New("middleware name required")
	}
	if m.ID == "" {
		m.ID = "mw_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if len(m.Hooks) == 0 {
		m.Hooks = []string{"onRequest"}
	}
	if m.OptionsJSON == "" {
		m.OptionsJSON = "{}"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.extras.middlewares[m.ID]; ok && m.Invocations == 0 {
		m.Invocations = prev.Invocations
		m.AvgLatencyMs = prev.AvgLatencyMs
		m.BlockedCount = prev.BlockedCount
	}
	cp := m
	s.extras.middlewares[m.ID] = &cp
	s.persistVaultLocked()
	return &cp, nil
}

func (s *Service) DeleteMiddleware(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.extras.middlewares, id)
	s.persistVaultLocked()
}

// --- Privacy Masking Methods ---

func (s *Service) GetMaskingPolicy() MaskingPolicy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.extras.masking
	cp.Detectors = append([]MaskingDetector(nil), s.extras.masking.Detectors...)
	cp.CustomWords = append([]string(nil), s.extras.masking.CustomWords...)
	cp.CustomRegex = append([]string(nil), s.extras.masking.CustomRegex...)
	cp.NeverMask = append([]string(nil), s.extras.masking.NeverMask...)
	return cp
}

func (s *Service) SaveMaskingPolicy(p MaskingPolicy) MaskingPolicy {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extras.masking = p
	s.persistVaultLocked()
	return p
}

func (s *Service) ListMaskingAudit() []MaskingAuditEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]MaskingAuditEntry, len(s.extras.maskAudit))
	copy(out, s.extras.maskAudit)
	return out
}

var (
	reAPIKey   = regexp.MustCompile(`\b(sk-[A-Za-z0-9_\-]{12,}|AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,})\b`)
	rePEM      = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----`)
	reEmail    = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	rePhoneCN  = regexp.MustCompile(`\b1[3-9]\d{9}\b`)
	reJWT      = regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\b`)
	rePublicIP = regexp.MustCompile(`\b(?:[1-9]\d?|1\d\d|2[0-4]\d|25[0-5])\.(?:\d{1,2}|1\d\d|2[0-4]\d|25[0-5])\.(?:\d{1,2}|1\d\d|2[0-4]\d|25[0-5])\.(?:\d{1,2}|1\d\d|2[0-4]\d|25[0-5])\b`)
)

func (s *Service) TryMask(text string) TryMaskResult {
	pol := s.GetMaskingPolicy()
	res := TryMaskResult{
		MaskedText:   text,
		RestoredText: text,
		Hits:         make([]MaskingHit, 0),
	}
	if !pol.Enabled || strings.TrimSpace(text) == "" {
		return res
	}

	neverSet := make(map[string]bool)
	for _, w := range pol.NeverMask {
		if strings.TrimSpace(w) != "" {
			neverSet[strings.ToLower(strings.TrimSpace(w))] = true
		}
	}
	isNever := func(val string) bool {
		lv := strings.ToLower(val)
		if neverSet[lv] {
			return true
		}
		for nw := range neverSet {
			if strings.Contains(lv, nw) {
				return true
			}
		}
		if strings.HasSuffix(lv, "@example.com") || strings.HasSuffix(lv, ".test") {
			return true
		}
		if strings.HasPrefix(val, "127.") || strings.HasPrefix(val, "192.168.") || strings.HasPrefix(val, "10.") {
			return true
		}
		return false
	}

	placeholderToReal := make(map[string]string)
	applyMatch := func(kind, tag, action, raw string) string {
		if isNever(raw) {
			return raw
		}
		sum := sha256.Sum256([]byte(kind + ":" + raw))
		ph := "{{" + tag + "_" + hex.EncodeToString(sum[:3]) + "}}"
		prefix := raw
		if len(prefix) > 3 {
			prefix = prefix[:3]
		}
		res.Hits = append(res.Hits, MaskingHit{
			Kind:        kind,
			Preview:     prefix + "***",
			Length:      len(raw),
			Placeholder: ph,
			Action:      action,
		})
		if action == "block" {
			res.Blocked = true
			return ph
		}
		if action == "warn" {
			return raw
		}
		placeholderToReal[ph] = raw
		return ph
	}

	out := text
	detMap := map[string]*regexp.Regexp{
		"private_keys": rePEM,
		"api_keys":     reAPIKey,
		"jwt_tokens":   reJWT,
		"emails":       reEmail,
		"phones_cn":    rePhoneCN,
		"public_ips":   rePublicIP,
	}
	tagMap := map[string]string{
		"private_keys": "PRIVATE_KEY",
		"api_keys":     "API_KEY",
		"jwt_tokens":   "JWT",
		"emails":       "EMAIL",
		"phones_cn":    "PHONE",
		"public_ips":   "IP",
	}

	for _, d := range pol.Detectors {
		if !d.Enabled {
			continue
		}
		re, ok := detMap[d.ID]
		if !ok {
			continue
		}
		out = re.ReplaceAllStringFunc(out, func(m string) string {
			return applyMatch(d.ID, tagMap[d.ID], d.Action, m)
		})
	}
	for _, w := range pol.CustomWords {
		w = strings.TrimSpace(w)
		if w == "" || isNever(w) || !strings.Contains(out, w) {
			continue
		}
		ph := applyMatch("custom_word", "SECRET_WORD", "mask", w)
		out = strings.ReplaceAll(out, w, ph)
	}
	for _, pat := range pol.CustomRegex {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		if re, err := regexp.Compile(pat); err == nil {
			out = re.ReplaceAllStringFunc(out, func(m string) string {
				return applyMatch("custom_regex", "CUSTOM", "mask", m)
			})
		}
	}

	restored := out
	for ph, realVal := range placeholderToReal {
		restored = strings.ReplaceAll(restored, ph, realVal)
	}
	res.MaskedText = out
	res.RestoredText = restored

	if len(res.Hits) > 0 {
		s.mu.Lock()
		entry := MaskingAuditEntry{
			ID:         "msk_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8],
			Source:     "try-it",
			Model:      "sandbox-preview",
			Blocked:    res.Blocked,
			HitsCount:  len(res.Hits),
			Hits:       res.Hits,
			OccurredAt: time.Now().UTC(),
		}
		s.extras.maskAudit = append([]MaskingAuditEntry{entry}, s.extras.maskAudit...)
		if len(s.extras.maskAudit) > 100 {
			s.extras.maskAudit = s.extras.maskAudit[:100]
		}
		s.mu.Unlock()
	}
	return res
}

// --- Web Search Pool Methods ---

func (s *Service) ListSearchProviders() []*SearchProvider {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*SearchProvider, 0, len(s.extras.searchProviders))
	for _, sp := range s.extras.searchProviders {
		cp := *sp
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *SearchProvider) int {
		if a.Priority != b.Priority {
			return a.Priority - b.Priority
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (s *Service) SaveSearchProvider(sp SearchProvider) (*SearchProvider, error) {
	if strings.TrimSpace(sp.Name) == "" {
		return nil, errors.New("search provider name required")
	}
	if sp.ID == "" {
		sp.ID = "sp_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if sp.PickMode == "" {
		sp.PickMode = "rotate"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := sp
	s.extras.searchProviders[sp.ID] = &cp
	s.persistVaultLocked()
	return &cp, nil
}

func (s *Service) DeleteSearchProvider(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.extras.searchProviders, id)
	s.persistVaultLocked()
}

// --- MCP & Library Methods ---

func (s *Service) ListLibrary() []*LibraryItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*LibraryItem, 0, len(s.extras.library))
	for _, it := range s.extras.library {
		cp := *it
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *LibraryItem) int {
		if a.Kind != b.Kind {
			return strings.Compare(a.Kind, b.Kind)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func (s *Service) SaveLibraryItem(it LibraryItem) (*LibraryItem, error) {
	if strings.TrimSpace(it.Name) == "" {
		return nil, errors.New("library item name required")
	}
	if it.ID == "" {
		it.ID = "lib_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if it.Kind == "" {
		it.Kind = "mcp"
	}
	it.UpdatedAt = time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := it
	s.extras.library[it.ID] = &cp
	s.persistVaultLocked()
	return &cp, nil
}

func (s *Service) DeleteLibraryItem(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.extras.library, id)
	s.persistVaultLocked()
}

// --- Gateway Settings Methods ---

func (s *Service) GetGatewaySettings() GatewaySettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.extras.settings
}

func (s *Service) SaveGatewaySettings(gs GatewaySettings) GatewaySettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extras.settings = gs
	s.persistVaultLocked()
	return gs
}

// --- Shared Node Revenue Split Policy Methods ---

func (s *Service) GetSharerSplitPolicy() SharerSplitPolicy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.extras.sharerSplit
	cp.ModelSplitOverrides = make(map[string]int, len(s.extras.sharerSplit.ModelSplitOverrides))
	for k, v := range s.extras.sharerSplit.ModelSplitOverrides {
		cp.ModelSplitOverrides[k] = v
	}
	return cp
}

func (s *Service) SaveSharerSplitPolicy(pol SharerSplitPolicy) (SharerSplitPolicy, error) {
	if pol.DefaultSharerBPS < 0 || pol.DefaultSharerBPS > 9500 {
		return SharerSplitPolicy{}, errors.New("default_sharer_bps must be between 0 and 9500 (0% - 95%)")
	}
	if pol.CreditSwapBonusBPS < 0 || pol.CreditSwapBonusBPS > 3000 {
		return SharerSplitPolicy{}, errors.New("credit_swap_bonus_bps must be between 0 and 3000 (0% - 30%)")
	}
	if pol.CooldownHours < 0 || pol.CooldownHours > 336 {
		return SharerSplitPolicy{}, errors.New("cooldown_hours must be between 0 and 336")
	}
	if pol.MinReputationToEarn < 0 || pol.MinReputationToEarn > 100 {
		return SharerSplitPolicy{}, errors.New("min_reputation_to_earn must be between 0 and 100")
	}
	cleanOverrides := make(map[string]int, len(pol.ModelSplitOverrides))
	for m, bps := range pol.ModelSplitOverrides {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if bps < 0 || bps > 9500 {
			return SharerSplitPolicy{}, errors.New("model split override bps must be between 0 and 9500")
		}
		cleanOverrides[m] = bps
	}
	pol.PlatformFeeBPS = 10000 - pol.DefaultSharerBPS
	pol.ModelSplitOverrides = cleanOverrides
	pol.UpdatedAt = time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.extras.sharerSplit = pol

	// Live-sync SharerCommissionBPS across all community-pool pricing rules!
	for key, rule := range s.rules {
		if rule.Tier == "community" {
			bps := pol.DefaultSharerBPS
			if ov, ok := cleanOverrides[rule.ModelID]; ok {
				bps = ov
			}
			rule.SharerCommissionBPS = int64(bps)
			s.rules[key] = rule
		}
	}
	s.persistVaultLocked()
	return pol, nil
}
