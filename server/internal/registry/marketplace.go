package registry

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"mtsec/kernel/seams"
)

//go:embed magpie_registry_snapshot.json
var embeddedMagpieRegistryJSON []byte

//go:embed magpie_stats_snapshot.json
var embeddedMagpieStatsJSON []byte

// MarketplaceItem describes a discoverable official vendor preset or real magpie-community/plugins item.
type MarketplaceItem struct {
	ID              string             `json:"id"`
	Package         string             `json:"package"`
	Name            string             `json:"name"`
	Category        string             `json:"category"` // "official_vendor" | "provider" | "middleware" | "agent" | "tools" | "page" | "privacy"
	Community       bool               `json:"community"`
	Source          string             `json:"source"` // "magpie-community/plugins" | "magpie-builtin-preset"
	RepoURL         string             `json:"repo_url"`
	Icon            string             `json:"icon,omitempty"`
	IconSlug        string             `json:"icon_slug,omitempty"`
	Version         string             `json:"version"`
	Author          string             `json:"author"`
	Description     string             `json:"description"`
	DescriptionZH   string             `json:"description_zh"`
	DefaultBaseURL  string             `json:"default_base_url"`
	DefaultWire     seams.WireProtocol `json:"default_wire"`
	DefaultDriver   string             `json:"default_driver"` // "native_http" | "magpie_bridge"
	Providers       []string           `json:"providers,omitempty"`
	Models          []string           `json:"models"`
	TargetScope     string             `json:"target_scope"`
	Sharable        bool               `json:"sharable"`
	AuthMode        string             `json:"auth_mode"` // "api_key" | "oauth" | "local" | "middleware"
	ConfigSchema    map[string]any     `json:"config_schema"`
	ImportedToCloud bool               `json:"imported_to_cloud"`
	UsersCount      int                `json:"users_count"`
	LikesCount      int                `json:"likes_count"`
}

type MarketplaceStats struct {
	Total          int            `json:"total"`
	CommunityCount int            `json:"community_count"`
	ImportedCount  int            `json:"imported_count"`
	ByCategory     map[string]int `json:"by_category"`
	Source         string         `json:"source"`
	SyncedAt       time.Time      `json:"synced_at"`
}

type rawMagpieRegistry struct {
	Version int `json:"version"`
	Plugins []struct {
		Package   string          `json:"package"`
		Name      string          `json:"name"`
		Kind      string          `json:"kind"`
		Icon      string          `json:"icon"`
		Providers []string        `json:"providers"`
		Community bool            `json:"community"`
		Replaces  json.RawMessage `json:"replaces"`
		Summary   struct {
			En string `json:"en"`
			Zh string `json:"zh"`
		} `json:"summary"`
	} `json:"plugins"`
}

type rawMagpieStats struct {
	Plugins map[string]struct {
		Users int `json:"users"`
		Likes int `json:"likes"`
	} `json:"plugins"`
}

var (
	liveRegistryCache     []MarketplaceItem
	liveRegistrySource    string
	liveRegistryFetchedAt time.Time
	liveStatsCache        map[string]struct{ Users, Likes int }
)

// FetchMagpieMarketplace merges all 35 built-in Magpie official vendor presets with the complete
// real magpie-community/plugins registry.json + live usemagpie.ai/api/plugins/stats rankings.
func (s *Service) FetchMagpieMarketplace(ctx context.Context, refreshLive bool) ([]MarketplaceItem, MarketplaceStats) {
	items := builtinMagpieVendorPresets()

	communityItems := parseMagpieRegistryJSON(embeddedMagpieRegistryJSON)
	statsMap := parseMagpieStatsJSON(embeddedMagpieStatsJSON)
	sourceNote := "magpie-community/plugins + usemagpie.ai/stats (snapshot)"
	syncedAt := time.Now().UTC()

	if refreshLive || (len(liveRegistryCache) > 0 && time.Since(liveRegistryFetchedAt) < 6*time.Hour) {
		if refreshLive || len(liveRegistryCache) == 0 {
			if fetched, src, err := fetchLiveMagpieRegistry(ctx); err == nil && len(fetched) > 0 {
				liveRegistryCache = fetched
				liveRegistrySource = src
				liveRegistryFetchedAt = time.Now().UTC()
			}
			if liveStats, err := fetchLiveMagpieStats(ctx); err == nil && len(liveStats) > 0 {
				liveStatsCache = liveStats
			}
		}
		if len(liveRegistryCache) > 0 {
			communityItems = liveRegistryCache
			sourceNote = liveRegistrySource
			syncedAt = liveRegistryFetchedAt
		}
		if len(liveStatsCache) > 0 {
			statsMap = liveStatsCache
		}
	}

	seen := make(map[string]bool, len(items)+len(communityItems))
	for _, it := range items {
		seen[it.ID] = true
	}
	for _, ci := range communityItems {
		if !seen[ci.ID] {
			items = append(items, ci)
			seen[ci.ID] = true
		}
	}

	stats := MarketplaceStats{
		Total:      len(items),
		ByCategory: make(map[string]int),
		Source:     sourceNote,
		SyncedAt:   syncedAt,
	}

	s.mu.RLock()
	for i := range items {
		if st, ok := statsMap[items[i].Package]; ok {
			items[i].UsersCount = st.Users
			items[i].LikesCount = st.Likes
		}
		if sp, ok := s.plugins[items[i].ID]; ok && !sp.Manifest.Killed {
			items[i].ImportedToCloud = true
			stats.ImportedCount++
		}
		if items[i].Community {
			stats.CommunityCount++
		}
		stats.ByCategory[items[i].Category]++
	}
	s.mu.RUnlock()

	// Default sort by real weekly users descending (hottest first, matching official Magpie Discover).
	slices.SortFunc(items, func(a, b MarketplaceItem) int {
		if a.UsersCount != b.UsersCount {
			return b.UsersCount - a.UsersCount
		}
		if a.LikesCount != b.LikesCount {
			return b.LikesCount - a.LikesCount
		}
		return strings.Compare(a.Name, b.Name)
	})

	return items, stats
}

func parseMagpieStatsJSON(data []byte) map[string]struct{ Users, Likes int } {
	var raw rawMagpieStats
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	out := make(map[string]struct{ Users, Likes int }, len(raw.Plugins))
	for k, v := range raw.Plugins {
		out[k] = struct{ Users, Likes int }{Users: v.Users, Likes: v.Likes}
	}
	return out
}

func fetchLiveMagpieStats(ctx context.Context) (map[string]struct{ Users, Likes int }, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://usemagpie.ai/api/plugins/stats", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "owlayai-registry/1.0")
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("stats status %d", resp.StatusCode)
	}
	var raw rawMagpieStats
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	out := make(map[string]struct{ Users, Likes int }, len(raw.Plugins))
	for k, v := range raw.Plugins {
		out[k] = struct{ Users, Likes int }{Users: v.Users, Likes: v.Likes}
	}
	return out, nil
}

func fetchLiveMagpieRegistry(ctx context.Context) ([]MarketplaceItem, string, error) {
	urls := []struct {
		url   string
		label string
	}{
		{"https://cdn.jsdelivr.net/gh/magpie-community/plugins@main/registry.json", "jsdelivr:magpie-community/plugins/registry.json (live)"},
		{"https://raw.githubusercontent.com/magpie-community/plugins/main/registry.json", "github:magpie-community/plugins/registry.json (live)"},
	}
	client := &http.Client{Timeout: 8 * time.Second}
	var lastErr error
	for _, u := range urls {
		reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.url, nil)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", "mtsec-registry/1.0")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			cancel()
			lastErr = fmt.Errorf("status %d", resp.StatusCode)
			continue
		}
		var raw rawMagpieRegistry
		err = json.NewDecoder(resp.Body).Decode(&raw)
		resp.Body.Close()
		cancel()
		if err != nil || len(raw.Plugins) == 0 {
			lastErr = err
			continue
		}
		return convertRawRegistry(&raw), u.label, nil
	}
	return nil, "", lastErr
}

func parseMagpieRegistryJSON(data []byte) []MarketplaceItem {
	var raw rawMagpieRegistry
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	return convertRawRegistry(&raw)
}

func convertRawRegistry(raw *rawMagpieRegistry) []MarketplaceItem {
	out := make([]MarketplaceItem, 0, len(raw.Plugins))
	for _, p := range raw.Plugins {
		cat := strings.TrimSpace(p.Kind)
		if cat == "" {
			if len(p.Providers) > 0 {
				cat = "provider"
			} else {
				cat = "provider"
			}
		}
		id := sanitizePluginID(p.Package)
		descEn := strings.TrimSpace(p.Summary.En)
		descZh := strings.TrimSpace(p.Summary.Zh)
		if descZh == "" {
			descZh = descEn
		}
		if descEn == "" {
			descEn = descZh
		}

		author := "third-party"
		if p.Community || strings.HasPrefix(p.Package, "@magpie-community/") {
			author = "@magpie-community"
		} else if strings.HasPrefix(p.Package, "@") {
			if parts := strings.SplitN(p.Package, "/", 2); len(parts) == 2 {
				author = parts[0]
			}
		}

		targetScope := "universal"
		authMode := "api_key"
		driver := "magpie_bridge"
		defaultWire := seams.WireOpenAIChat
		sharable := false
		models := make([]string, 0)
		schema := map[string]any{
			"type": "object",
			"properties": map[string]any{
				"enabled": map[string]any{"type": "boolean", "title": "Enable Plugin", "default": true},
			},
		}

		switch cat {
		case "provider":
			sharable = true
			pkgLow := strings.ToLower(p.Package + " " + p.Name + " " + descZh)
			if strings.Contains(pkgLow, "-auth") ||
				strings.Contains(pkgLow, "workbuddy") ||
				strings.Contains(pkgLow, "zcode") ||
				strings.Contains(pkgLow, "qoder") ||
				strings.Contains(pkgLow, "trae") ||
				strings.Contains(pkgLow, "antigravity") ||
				strings.Contains(pkgLow, "copilot") ||
				strings.Contains(pkgLow, "cursor") ||
				strings.Contains(pkgLow, "kiro") ||
				strings.Contains(pkgLow, "marvis") ||
				strings.Contains(pkgLow, "amazon") ||
				strings.Contains(pkgLow, "登录") ||
				strings.Contains(pkgLow, "订阅") ||
				strings.Contains(pkgLow, "oauth") {
				authMode = "oauth"
			}
			for _, pid := range p.Providers {
				models = append(models, pid+"/*")
			}
			if len(models) == 0 {
				models = []string{"*"}
			}
			schema = map[string]any{
				"type":     "object",
				"required": []string{"api_key"},
				"properties": map[string]any{
					"base_url": map[string]any{"type": "string", "title": "Base URL / 端点地址（可选）"},
					"api_key":  map[string]any{"type": "string", "title": "API Key / OAuth Token / Cookie", "format": "password"},
					"region":   map[string]any{"type": "string", "title": "服务区域（国内版 CN / 国际版 Global）", "default": "cn"},
					"proxy":    map[string]any{"type": "string", "title": "独立出口代理 HTTP/SOCKS5（可选）"},
				},
			}
		case "middleware", "privacy":
			authMode = "middleware"
			schema = map[string]any{
				"type": "object",
				"properties": map[string]any{
					"priority":     map[string]any{"type": "number", "title": "Execution Priority", "default": 50},
					"options_json": map[string]any{"type": "string", "title": "Middleware Options (JSON)", "default": "{}"},
				},
			}
		case "agent":
			targetScope = "client_only"
			authMode = "local"
		case "tools":
			authMode = "api_key"
			schema = map[string]any{
				"type": "object",
				"properties": map[string]any{
					"api_key": map[string]any{"type": "string", "title": "Tool API Key (Optional)", "format": "password"},
				},
			}
		case "page":
			authMode = "local"
		}

		iconRaw := strings.TrimSpace(p.Icon)
		iconURL := ""
		iconSlug := ""
		switch {
		case strings.HasPrefix(iconRaw, "http://"), strings.HasPrefix(iconRaw, "https://"), strings.HasPrefix(iconRaw, "data:image/"):
			iconURL = iconRaw
		case iconRaw != "":
			iconSlug = iconRaw
			iconURL = "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/" + iconRaw + ".svg"
		}

		out = append(out, MarketplaceItem{
			ID:             id,
			Package:        p.Package,
			Name:           p.Name,
			Category:       cat,
			Community:      p.Community || strings.HasPrefix(p.Package, "@magpie-community/"),
			Source:         "magpie-community/plugins",
			RepoURL:        "https://www.npmjs.com/package/" + p.Package,
			Icon:           iconURL,
			IconSlug:       iconSlug,
			Version:        "latest",
			Author:         author,
			Description:    descEn,
			DescriptionZH:  descZh,
			DefaultBaseURL: "",
			DefaultWire:    defaultWire,
			DefaultDriver:  driver,
			Providers:      p.Providers,
			Models:         models,
			TargetScope:    targetScope,
			Sharable:       sharable,
			AuthMode:       authMode,
			ConfigSchema:   schema,
		})
	}
	return out
}

func sanitizePluginID(pkg string) string {
	s := strings.ToLower(strings.TrimSpace(pkg))
	s = strings.TrimPrefix(s, "@")
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, "_", "-")
	return s
}

// builtinMagpieVendorPresets covers all 36 built-in provider presets shipped in yetone/magpie.
func builtinMagpieVendorPresets() []MarketplaceItem {
	stdSchema := func(defaultURL, keyTitle string) map[string]any {
		return map[string]any{
			"type":     "object",
			"required": []string{"api_key"},
			"properties": map[string]any{
				"base_url": map[string]any{"type": "string", "title": "Base URL", "default": defaultURL},
				"api_key":  map[string]any{"type": "string", "title": keyTitle, "format": "password"},
				"proxy":    map[string]any{"type": "string", "title": "HTTP/SOCKS5 Proxy (Optional)"},
			},
		}
	}
	preset := func(id, name, iconSlug, descZH, descEN, baseURL string, wire seams.WireProtocol, models []string, auth string) MarketplaceItem {
		schema := stdSchema(baseURL, name+" API Key")
		if auth == "local" {
			schema = map[string]any{
				"type": "object",
				"properties": map[string]any{
					"base_url": map[string]any{"type": "string", "title": "Local Server URL", "default": baseURL},
				},
			}
		}
		iconURL := ""
		if iconSlug != "" {
			iconURL = "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/" + iconSlug + ".svg"
		}
		return MarketplaceItem{
			ID:             id,
			Package:        "magpie-builtin/" + id,
			Name:           name,
			Category:       "official_vendor",
			Community:      true,
			Source:         "magpie-builtin-preset",
			RepoURL:        "https://github.com/yetone/magpie",
			Icon:           iconURL,
			IconSlug:       iconSlug,
			Version:        "builtin",
			Author:         "Magpie / MTSEC Built-in",
			Description:    descEN,
			DescriptionZH:  descZH,
			DefaultBaseURL: baseURL,
			DefaultWire:    wire,
			DefaultDriver:  "native_http",
			Providers:      []string{strings.TrimPrefix(id, "preset-")},
			Models:         models,
			TargetScope:    "universal",
			Sharable:       auth != "local",
			AuthMode:       auth,
			ConfigSchema:   schema,
		}
	}

	return []MarketplaceItem{
		preset("preset-anthropic", "Anthropic Claude", "claude-color", "原生 Anthropic Messages 协议，保留思考签名与 5m/1h Prompt 缓存断点。", "Native Anthropic Messages with thinking signatures & 5m/1h caching.", "https://api.anthropic.com", seams.WireAnthropic, []string{"claude-sonnet-4-6", "claude-opus-4-6", "claude-haiku-4-5"}, "api_key"),
		preset("preset-openai", "OpenAI / Codex Responses", "openai", "支持 OpenAI Chat Completions 与原生 /v1/responses 接口，覆盖 GPT-5.4 与图像/语音。", "OpenAI Chat & native /v1/responses for GPT-5.4, image & audio.", "https://api.openai.com/v1", seams.WireOpenAIResponses, []string{"gpt-5.4", "gpt-5.4-mini", "gpt-image-1", "whisper-realtime-v3"}, "api_key"),
		preset("preset-gemini", "Google Gemini", "gemini-color", "Google Gemini Developer API，支持超长上下文、原生多模态视觉与视频理解。", "Google Gemini API with long context and native multimodal support.", "https://generativelanguage.googleapis.com/v1beta/openai", seams.WireOpenAIChat, []string{"gemini-2.5-pro", "gemini-2.5-flash"}, "api_key"),
		preset("preset-vertex", "Google Vertex AI", "vertexai-color", "企业级 Google Cloud Vertex AI 通道，支持 Claude / Gemini 区域合规接入。", "Enterprise Google Cloud Vertex AI for Gemini & Claude.", "https://us-central1-aiplatform.googleapis.com/v1", seams.WireAnthropic, []string{"claude-sonnet-4-6", "gemini-2.5-pro"}, "api_key"),
		preset("preset-bedrock", "Amazon Bedrock", "bedrock-color", "AWS Bedrock Runtime / Mantle 企业级托管通道，高吞吐低风控。", "AWS Bedrock Runtime & Mantle enterprise endpoint.", "https://bedrock-runtime.us-east-1.amazonaws.com", seams.WireAnthropic, []string{"claude-sonnet-4-6", "claude-opus-4-6"}, "api_key"),
		preset("preset-deepseek", "DeepSeek 官方", "deepseek-color", "DeepSeek 官方直连 API，支持夜间低谷特惠与满血推理模型。", "DeepSeek official API with off-peak discounts and reasoning.", "https://api.deepseek.com/v1", seams.WireOpenAIChat, []string{"deepseek-v4", "deepseek-chat", "deepseek-reasoner"}, "api_key"),
		preset("preset-kimi", "Moonshot Kimi / Kimi Code", "kimi-color", "月之暗面 Kimi 开放平台与 Kimi Code 编码订阅通道。", "Moonshot Kimi API & Kimi Code coding plan.", "https://api.moonshot.cn/v1", seams.WireOpenAIChat, []string{"kimi-k2.5", "kimi-k2-thinking"}, "api_key"),
		preset("preset-zhipu-glm", "智谱清言 GLM / Coding Plan", "zhipu-color", "智谱 BigModel 开放平台与 GLM Coding Plan 专线。", "Zhipu GLM API & GLM Coding Plan.", "https://open.bigmodel.cn/api/coding/paas/v4", seams.WireOpenAIChat, []string{"glm-4.7", "glm-4.7-air"}, "api_key"),
		preset("preset-minimax", "MiniMax 开放平台", "minimax-color", "MiniMax 文本编码与 Hailuo 视频/语音生成全模态接口。", "MiniMax text, coding, Hailuo video & audio endpoints.", "https://api.minimax.chat/v1", seams.WireOpenAIChat, []string{"minimax-m1", "minimax-video-h3"}, "api_key"),
		preset("preset-stepfun", "阶跃星辰 StepFun", "stepfun-color", "阶跃星辰 Step 系列文本、多模态视觉与音频模型。", "StepFun multimodal text, vision & audio models.", "https://api.stepfun.com/v1", seams.WireOpenAIChat, []string{"step-5", "step-3.7-flash"}, "api_key"),
		preset("preset-longcat", "美团 LongCat", "longcat-color", "美团 LongCat 开放模型与高性价比长文本编程接口。", "Meituan LongCat open coding & long-context API.", "https://api.longcat.chat/openai/v1", seams.WireOpenAIChat, []string{"longcat-flash-chat", "longcat-coder"}, "api_key"),
		preset("preset-bailian", "阿里云百炼（DashScope / Qwen）", "qwen-color", "阿里云百炼企业通道，支持通义千问 Qwen3-Coder、Wan 视频生成与满血 DeepSeek。", "Alibaba Cloud Bailian for Qwen3-Coder, Wan Video & DeepSeek.", "https://dashscope.aliyuncs.com/compatible-mode/v1", seams.WireOpenAIChat, []string{"qwen3-coder-plus", "qwen-max", "happywan-nv"}, "api_key"),
		preset("preset-volcengine", "火山引擎方舟（Ark Coding Plan）", "volcengine-color", "字节跳动火山方舟专线，支持豆包 Seed、Seedance 视频与高并发 DeepSeek。", "Volcengine Ark for Doubao Seed, video & high-QPS DeepSeek.", "https://ark.cn-beijing.volces.com/api/v3", seams.WireOpenAIChat, []string{"doubao-seed-code", "deepseek-v4"}, "api_key"),
		preset("preset-qianfan", "百度智能云千帆", "wenxin-color", "百度千帆大模型平台，覆盖文心与主流开源模型托管。", "Baidu Qianfan ModelBuilder enterprise endpoint.", "https://qianfan.baidubce.com/v2", seams.WireOpenAIChat, []string{"ernie-4.5", "deepseek-v4"}, "api_key"),
		preset("preset-tencent", "腾讯云混元 / 知识引擎", "hunyuan-color", "腾讯云混元大模型与 DeepSeek 高并发专线。", "Tencent Cloud Hunyuan & DeepSeek endpoint.", "https://api.hunyuan.cloud.tencent.com/v1", seams.WireOpenAIChat, []string{"hunyuan-turbos", "hunyuan-t1"}, "api_key"),
		preset("preset-huawei-maas", "华为云 ModelArts MaaS", "huawei-color", "华为云昇腾算力 MaaS 推理服务，国内低延迟专线。", "Huawei Cloud ModelArts MaaS inference endpoint.", "https://maas-cn-southwest-2.modelarts-maas.com/v1", seams.WireOpenAIChat, []string{"deepseek-v4", "qwen3-coder-plus"}, "api_key"),
		preset("preset-xai", "xAI Grok", "grok", "xAI 官方 API，支持 Grok 4 强推理与快速响应。", "xAI official API for Grok 4 & reasoning.", "https://api.x.ai/v1", seams.WireOpenAIChat, []string{"grok-4", "grok-4-fast"}, "api_key"),
		preset("preset-openrouter", "OpenRouter", "openrouter", "聚合全球 300+ 模型的统一中转路由平台。", "Unified routing across 300+ global models.", "https://openrouter.ai/api/v1", seams.WireOpenAIChat, []string{"anthropic/claude-sonnet-4-6", "openai/gpt-5.4"}, "api_key"),
		preset("preset-vercel-gateway", "Vercel AI Gateway", "vercel", "Vercel 全球边缘 AI 网关，内置可观测性与回退。", "Vercel global edge AI gateway.", "https://ai-gateway.vercel.sh/v1", seams.WireOpenAIChat, []string{"anthropic/claude-sonnet-4-6", "openai/gpt-5.4"}, "api_key"),
		preset("preset-groq", "Groq LPU", "groq", "超低首字延迟 Groq LPU 硬件加速推理。", "Ultra-low TTFT Groq LPU inference.", "https://api.groq.com/openai/v1", seams.WireOpenAIChat, []string{"llama-3.3-70b-versatile", "qwen-qwq-32b"}, "api_key"),
		preset("preset-mistral", "Mistral AI", "mistral-color", "Mistral / Codestral 欧洲合规高性能代码与多语言模型。", "Mistral & Codestral coding and multilingual models.", "https://api.mistral.ai/v1", seams.WireOpenAIChat, []string{"codestral-latest", "mistral-large-latest"}, "api_key"),
		preset("preset-siliconflow", "硅基流动 SiliconFlow", "siliconcloud-color", "国内高性价比开源模型推理平台，覆盖 DeepSeek / Qwen / Flux / Wan。", "SiliconFlow high-throughput inference for text, image & video.", "https://api.siliconflow.cn/v1", seams.WireOpenAIChat, []string{"deepseek-v4", "qwen3-coder-plus", "flux-pro"}, "api_key"),
		preset("preset-together", "Together AI", "together-color", "Together 高速开源大模型与图像生成托管平台。", "Together AI fast open-weight inference.", "https://api.together.xyz/v1", seams.WireOpenAIChat, []string{"deepseek-ai/DeepSeek-V4", "Qwen/Qwen3-Coder"}, "api_key"),
		preset("preset-fireworks", "Fireworks AI", "fireworks-color", "Fireworks 低延迟 Serverless 推理与微调托管。", "Fireworks ultra-fast serverless inference.", "https://api.fireworks.ai/inference/v1", seams.WireOpenAIChat, []string{"accounts/fireworks/models/deepseek-v4"}, "api_key"),
		preset("preset-nvidia-nim", "NVIDIA NIM", "nvidia-color", "NVIDIA 官方免费额度与企业级 NIM 推理目录。", "NVIDIA NIM developer & enterprise inference catalog.", "https://integrate.api.nvidia.com/v1", seams.WireOpenAIChat, []string{"deepseek-ai/deepseek-v4", "meta/llama-3.3-70b-instruct"}, "api_key"),
		preset("preset-modelscope", "魔搭社区 ModelScope", "modelscope-color", "阿里魔搭社区免费与企业级开源模型 API。", "ModelScope API inference platform.", "https://api-inference.modelscope.cn/v1", seams.WireOpenAIChat, []string{"Qwen/Qwen3-Coder-Plus", "deepseek-ai/DeepSeek-V4"}, "api_key"),
		preset("preset-nebius", "Nebius Token Factory", "nebius", "Nebius 欧洲 GPU 云高吞吐推理平台。", "Nebius Token Factory GPU cloud inference.", "https://api.studio.nebius.com/v1", seams.WireOpenAIChat, []string{"deepseek-ai/DeepSeek-V4"}, "api_key"),
		preset("preset-gmi", "GMI Cloud", "gmi", "GMI Cloud H100/H200 专用高速推理节点。", "GMI Cloud dedicated H100/H200 inference.", "https://api.gmi-serving.com/v1", seams.WireOpenAIChat, []string{"deepseek-v4"}, "api_key"),
		preset("preset-nous", "Nous Portal", "nousresearch", "Nous Research Hermes 推理与 Agent 专用通道。", "Nous Research Hermes portal.", "https://inference-api.nousresearch.com/v1", seams.WireOpenAIChat, []string{"Hermes-4-70B"}, "api_key"),
		preset("preset-meta", "Meta Model API", "meta-color", "Meta 官方 Llama API 通道。", "Meta official Llama Model API.", "https://api.llama.com/compat/v1", seams.WireOpenAIChat, []string{"Llama-4-Maverick", "Llama-4-Scout"}, "api_key"),
		preset("preset-voyage", "Voyage AI", "voyage-color", "专业代码检索 Embedding 与 Rerank 向量服务。", "Voyage AI code embeddings & reranking.", "https://api.voyageai.com/v1", seams.WireOpenAIChat, []string{"voyage-code-3", "rerank-2"}, "api_key"),
		preset("preset-ollama", "Ollama 本机模型", "ollama", "零密钥连接本机或内网 Ollama 推理服务。", "Zero-key local Ollama inference server.", "http://127.0.0.1:11434/v1", seams.WireOpenAIChat, []string{"qwen3-coder:32b", "deepseek-r1:32b"}, "local"),
		preset("preset-lmstudio", "LM Studio 本机服务", "lmstudio", "连接本机 LM Studio 提供的 OpenAI 兼容端点。", "Local LM Studio OpenAI-compatible server.", "http://127.0.0.1:1234/v1", seams.WireOpenAIChat, []string{"local-model"}, "local"),
		preset("preset-custom-openai", "自定义 OpenAI 兼容中转", "openai", "填入任意符合 OpenAI Chat / Responses 协议的第三方 Base URL 与密钥。", "Any custom OpenAI-compatible base URL & API key.", "https://api.example.com/v1", seams.WireOpenAIChat, []string{"*"}, "api_key"),
		preset("preset-custom-anthropic", "自定义 Anthropic 兼容中转", "anthropic", "填入任意符合 Anthropic /v1/messages 协议的上游中转站点。", "Any custom Anthropic /v1/messages upstream.", "https://api.example.com", seams.WireAnthropic, []string{"claude-sonnet-4-6", "claude-opus-4-6"}, "api_key"),
	}
}
