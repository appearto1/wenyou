package main

import (
	"bytes"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"mtsec/kernel/seams"
	"mtsec/link/internal/daemon"
	"mtsec/link/internal/store"
)

func TestEmbeddedOwlIconRendersCleanly(t *testing.T) {
	if unsupported := owlayOwlSVG.Unsupported(); len(unsupported) > 0 {
		t.Fatalf("owlay-cute-owl.svg has unsupported SVG features: %v", unsupported)
	}

	for _, tc := range []struct {
		name string
		data []byte
		want int
	}{
		{"tray-64", trayIconPNG(), 64},
		{"window-128", windowIconPNG(), 128},
	} {
		img, err := png.Decode(bytes.NewReader(tc.data))
		if err != nil {
			t.Fatalf("%s PNG decode failed: %v", tc.name, err)
		}
		b := img.Bounds()
		if b.Dx() != tc.want || b.Dy() != tc.want {
			t.Fatalf("%s size = %dx%d, want %dx%d", tc.name, b.Dx(), b.Dy(), tc.want, tc.want)
		}
		nonTransparent := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
					nonTransparent++
				}
			}
		}
		if nonTransparent < (tc.want*tc.want)/2 {
			t.Fatalf("%s appears blank: only %d non-transparent pixels", tc.name, nonTransparent)
		}
	}
}

func TestOwlayThemes(t *testing.T) {
	light := owlayTheme(false)
	dark := owlayTheme(true)
	if light.Dark || !dark.Dark {
		t.Fatalf("unexpected Dark flags: light=%v dark=%v", light.Dark, dark.Dark)
	}
	if light.Accent == dark.Accent {
		t.Fatalf("expected distinct emerald shades for light vs dark theme")
	}
}

func TestHeadlessDaemonHasNoWebUI(t *testing.T) {
	d, err := daemon.New(t.TempDir(), "", "", slog.Default())
	if err != nil {
		t.Fatalf("daemon.New failed: %v", err)
	}

	// /api/hello must respond 200 OK
	rec := httptest.NewRecorder()
	d.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/hello", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/hello = %d, want 200", rec.Code)
	}

	// /ui/ MUST return 404 (confirming zero WebUI is served)
	recUI := httptest.NewRecorder()
	d.Router().ServeHTTP(recUI, httptest.NewRequest(http.MethodGet, "/ui/", nil))
	if recUI.Code != http.StatusNotFound {
		t.Fatalf("GET /ui/ = %d, want 404 (no WebUI)", recUI.Code)
	}
}

func TestNativeUIRendersAllTabsAndModals(t *testing.T) {
	d, err := daemon.New(t.TempDir(), "", "", slog.Default())
	if err != nil {
		t.Fatalf("daemon.New failed: %v", err)
	}
	d.HomeDir = t.TempDir()
	// Seed realistic in-memory test records (isolated temp dir only) to verify table & account bar visual layout
	now := time.Now().UTC()
	for _, rec := range []store.TelemetryRecord{
		{ID: "r1", Source: "OpenCode", ProviderName: "WorkBuddy", AccountLabel: "WorkBuddy #1", Model: "deepseek-v4.1-flash", InputTokens: 215000, OutputTokens: 1800, CacheHitRate: 98.62, CostUSD: 0.067, TTFTMillis: 6900, DurationMillis: 19000, TokensPerSec: 144, StatusCode: 200, Success: true, CreatedAt: now},
		{ID: "r2", Source: "Codex CLI", ProviderName: "OpenAI Codex", AccountLabel: "Codex Plus #1", Model: "gpt-5.4", InputTokens: 194000, OutputTokens: 2800, CacheHitRate: 98.13, CostUSD: 0.081, TTFTMillis: 8000, DurationMillis: 30000, TokensPerSec: 126, StatusCode: 200, Success: true, CreatedAt: now},
		{ID: "r3", Source: "Claude Code", ProviderName: "ZCode", AccountLabel: "ZCode Pro", Model: "claude-sonnet-4-6", InputTokens: 212000, OutputTokens: 732, CacheHitRate: 96.44, CostUSD: 0.064, TTFTMillis: 34000, DurationMillis: 42000, TokensPerSec: 96, StatusCode: 200, Success: true, CreatedAt: now},
		{ID: "r4", Source: "本地会话", ProviderName: "OwlayAI 云端", AccountLabel: "OwlayAI SVIP", Model: "gemini-4-helium", InputTokens: 147000, OutputTokens: 1600, CacheHitRate: 98.56, CostUSD: -1, TTFTMillis: 2400, DurationMillis: 7700, TokensPerSec: 301, StatusCode: 200, Success: true, CreatedAt: now},
		{ID: "r5", Source: "OpenCode", ProviderName: "WorkBuddy", AccountLabel: "WorkBuddy #1", Model: "hy4flash-free", InputTokens: 145000, OutputTokens: 109, CacheHitRate: 97.56, CostUSD: -1, TTFTMillis: 2100, DurationMillis: 2400, TokensPerSec: 0, StatusCode: 200, Success: true, CreatedAt: now},
	} {
		d.Telemetry.Append(rec)
	}
	_, _ = d.AddProviderAccount(store.AccountSlot{
		ID: "acct-owlay-1", Kind: store.AccountOwlayCloud, Label: "OwlayAI 主力 SVIP", Email: "demo@mtsec.local",
		Tier: "svip", ProviderName: "OwlayAI 云端", BaseURL: "http://127.0.0.1:8080", Token: "tok-1",
		WireProtocol: seams.WireOpenAIChat, Models: []string{"*"}, BalanceMicro: 18_500_000, EarningsMicro: 2_400_000,
		QuotaTotalTokens: 4_000_000, QuotaRemainingTokens: 3_420_000, RequestsServed: 84,
	})
	_, _ = d.AddProviderAccount(store.AccountSlot{
		ID: "acct-codex-1", Kind: store.AccountAPIProvider, Label: "Codex Plus 订阅号 #1", Email: "codex-a@owlay.ai",
		Tier: "Plus", ProviderName: "OpenAI Codex", BaseURL: "https://api.openai.com", Token: "sk-1",
		WireProtocol: seams.WireOpenAIResponses, Models: []string{"gpt-5.4", "o3"}, BalanceMicro: 12_000_000,
		QuotaTotalTokens: 2_000_000, QuotaRemainingTokens: 480_000, QuotaUsedTokens: 1_520_000, RequestsServed: 41,
	})
	_, _ = d.AddProviderAccount(store.AccountSlot{
		ID: "acct-claude-1", Kind: store.AccountAPIProvider, Label: "Claude Max 备用号 #2", Email: "claude-b@owlay.ai",
		Tier: "Max", ProviderName: "Anthropic Claude", BaseURL: "https://api.anthropic.com", Token: "sk-2",
		WireProtocol: seams.WireAnthropic, Models: []string{"claude-sonnet-4-6"}, BalanceMicro: 1_500_000,
		QuotaTotalTokens: 2_000_000, QuotaRemainingTokens: 160_000, QuotaUsedTokens: 1_840_000, RequestsServed: 62,
	})
	_, _ = d.AddProviderAccount(store.AccountSlot{
		ID: "acct-wb-1", Kind: store.AccountMagpiePlugin, Label: "情绪", Email: "alice@workbuddy.cn",
		Tier: "OAuth 订阅", PlanLabel: "Free plan", ProviderName: "WorkBuddy", DriverID: "magpie_bridge", PluginID: "magpie-workbuddy",
		PluginPackage: "magpie-workbuddy", SubProvider: "workbuddy", AuthType: "oauth",
		BaseURL: "https://www.codebuddy.cn/v1", Token: `{"type":"oauth","access":"tok"}`,
		WireProtocol: seams.WireOpenAIChat,
		Models: []string{
			"deepseek-v4.1-flash", "hy4-flash-free", "claude-sonnet-4-6", "glm-4.7",
			"hunyuan-image-alpha", "kling-video-v3", "minimax-video-h3",
			"workbuddy-speech-recognition", "workbuddy-tts",
		},
		QuotaTotalTokens: 4800, QuotaRemainingTokens: 4796, QuotaUsedTokens: 4,
		QuotaDetail: "积分合计 3.19 / 4,800", RequestsServed: 37,
		QuotaWindows: []store.QuotaWindow{
			{Label: "积分", Used: 0, Total: 500, Unit: "积分", UsedPct: 0, ResetText: "8 天后重置"},
			{Label: "额外积分", Used: 3.19, Total: 4300, Unit: "积分", UsedPct: 0.1},
			{Label: "积分合计", Used: 3.19, Total: 4800, Unit: "积分", UsedPct: 0.1, ResetText: "8 天后重置"},
		},
	})
	_, _ = d.AddProviderAccount(store.AccountSlot{
		ID: "acct-zc-1", Kind: store.AccountMagpiePlugin, Label: "ZCode Pro 订阅号", Email: "dev@zcode.cn",
		Tier: "Coding Plan", PlanLabel: "Coding Plan", ProviderName: "ZCode", DriverID: "magpie_bridge", PluginID: "magpie-zcode",
		PluginPackage: "magpie-zcode", SubProvider: "zcode", AuthType: "oauth",
		BaseURL: "https://open.bigmodel.cn/api/paas/v4", Token: `{"type":"oauth","access":"tok2"}`,
		WireProtocol: seams.WireOpenAIChat, Models: []string{"deepseek-v4.1-flash", "glm-4.7", "glm-5.4"},
		QuotaTotalTokens: 2_000_000, QuotaRemainingTokens: 1_780_000, QuotaUsedTokens: 220_000,
		RequestsServed: 19,
	})
	_, _ = d.CreateClientProfile("antigravity", "Google Pro 主力号", "主力开发工作区")
	_, _ = d.CreateClientProfile("antigravity", "Google Pro 备用号 #2", "主号额度用完后一键切换")
	_, _ = d.CreateClientProfile("codex", "Codex Plus 独立配置", "CODEX_HOME 独立隔离")
	_ = d.Store.Update(func(s *store.State) error {
		s.InstalledPlugins = []seams.PluginManifest{
			{
				ID: "magpie-workbuddy", Package: "magpie-workbuddy", Name: "WorkBuddy", Version: "0.2.75",
				Description: "WorkBuddy 国内版 (CodeBuddy 套餐) 与国际版 OAuth 订阅插件。",
				Kind: "provider", Category: "provider", AuthMode: "oauth", DefaultBaseURL: "https://www.codebuddy.cn",
				Providers: []string{"workbuddy", "workbuddy-ai"},
				Models: []string{
					"deepseek-v4.1-flash", "hy4-flash-free", "claude-sonnet-4-6", "glm-4.7",
					"hunyuan-image-alpha", "kling-video-v3", "minimax-video-h3",
					"workbuddy-speech-recognition", "workbuddy-tts",
				},
				Trust: seams.TrustCloudSigned,
			},
			{
				ID: "magpie-zcode", Package: "magpie-zcode", Name: "ZCode", Version: "0.1.84",
				Description: "智谱 ZCode / GLM Coding Plan 订阅插件，支持每日签到领取额度。",
				Kind: "provider", Category: "provider", AuthMode: "oauth",
				Providers: []string{"zcode"}, Models: []string{"deepseek-v4.1-flash", "glm-4.7", "glm-5.4"},
				Trust: seams.TrustCloudSigned,
			},
		}
		return nil
	})
	_ = d.SetActiveAccount("acct-wb-1", "低额自动切号（Claude Max 剩余 8.0% < 10% 阈值）")

	app := newLinkApp(d)
	app.pluginHostHealth = daemon.PluginHostHealth{Healthy: true, Runtime: "owlay-magpie-plugin-host/2.1", InstalledCount: 7}
	app.magpieMarket = []daemon.CloudMarketplaceItem{
		{ID: "magpie-workbuddy", Package: "magpie-workbuddy", Name: "WorkBuddy", Category: "provider", Community: true, AuthMode: "oauth", DescriptionZH: "WorkBuddy 国内版 (CodeBuddy 套餐) 与国际版订阅插件。", UsersCount: 98000, LikesCount: 180},
		{ID: "magpie-zcode", Package: "magpie-zcode", Name: "ZCode", Category: "provider", Community: true, AuthMode: "oauth", DescriptionZH: "Z.ai 与智谱 GLM Coding Plan，支持团队席位和每日签到。", UsersCount: 55000, LikesCount: 29},
		{ID: "magpie-qoder", Package: "magpie-qoder", Name: "Qoder · 千问办公", Category: "provider", Community: true, AuthMode: "oauth", DescriptionZH: "用 Qoder 设备登录使用 Qoder 国际版与中国版订阅模型。", UsersCount: 35000, LikesCount: 20},
		{ID: "magpie-trae", Package: "magpie-trae", Name: "Trae", Category: "provider", Community: true, AuthMode: "oauth", DescriptionZH: "用 Trae CN 与 Trae 国际版账号使用各自订阅模型。", UsersCount: 35000, LikesCount: 33},
	}
	// Default theme is 方案 B · 曜石琥珀磨砂深色
	app.themePref = themeDark

	previewDir := os.Getenv("OWLAY_PREVIEW_DIR")
	savePreview := func(name string, tester *ui.Tester) {
		if previewDir == "" {
			return
		}
		_ = os.MkdirAll(previewDir, 0o755)
		img := tester.Image()
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("png encode %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(previewDir, name+".png"), buf.Bytes(), 0o644); err != nil {
			t.Fatalf("write preview %s: %v", name, err)
		}
	}

	tester := ui.NewTester(app.view, 1140, 730)
	if !tester.HasText("OwlayAI Link") || !tester.HasText("本地微内核网关") {
		t.Fatalf("expected brand and gateway hero in overview, got: %v", tester.Texts())
	}
	savePreview("01-overview-obsidian-dark", tester)

	for _, tc := range []struct {
		nav      string
		provTab  int
		wantText string
		file     string
	}{
		{"telemetry", 0, "平均缓存命中", "02-telemetry-dark"},
		{"models", 0, "可用模型与多账号额度枢纽", "03-models-family-dark"},
		{"agents", 0, "原生客户端多账号隔离启动（官方标准 Profile）", "04-agents-profiles-dark"},
		{"providers", 0, "模型与设置", "05-providers-magpie-dark"},
		{"sharing", 0, "P2P 算力共享节点（挂机赚收益）", "06-sharing-dark"},
		{"settings", 0, "外观主题与系统托盘偏好", "07-settings-dark"},
	} {
		app.nav = tc.nav
		app.provTab = tc.provTab
		tester.Frame()
		if !tester.HasText(tc.wantText) {
			t.Fatalf("tab %s missing expected text %q", tc.nav, tc.wantText)
		}
		savePreview(tc.file, tester)
	}

	// Verify Models provider-grouped view + Light mode
	app.nav = "models"
	app.modelsViewMode = "provider"
	tester.Frame()
	if !tester.HasText("模型与插件设置") {
		t.Fatalf("expected provider-grouped models view CTA")
	}
	savePreview("03c-models-provider-dark", tester)

	app.modelsViewMode = "family"
	app.themePref = themeLight
	tester.Frame()
	savePreview("03b-models-family-light", tester)
	app.themePref = themeDark

	// Render full Magpie-style Plugin Detail & Settings panel (WorkBuddy with 3 native options + multi-window quota!)
	app.pluginDetailInspect = &daemon.MagpieInspectResult{
		PluginID: "magpie-workbuddy",
		Package:  "magpie-workbuddy",
		Version:  "0.2.75",
		Providers: []daemon.MagpieProviderInfo{
			{
				ID: "workbuddy", Name: "WorkBuddy 国内版", BaseURL: "https://www.codebuddy.cn",
				Models: []string{
					"deepseek-v4.1-flash", "hy4-flash-free", "claude-sonnet-4-6", "glm-4.7",
					"hunyuan-image-alpha", "kling-video-v3", "minimax-video-h3",
					"workbuddy-speech-recognition", "workbuddy-tts",
				},
				Options: []daemon.MagpieOptionDef{
					{Key: "free_only", Label: "仅免费模型", Description: "只列出 WorkBuddy 免费提供的模型；其他模型的请求在这里就被拒绝，不会发出，因此不消耗积分。", Default: false, FiltersModels: true},
					{Key: "hide_dsh", Label: "隐去 DeepSeek Harness 的名字", Description: "把 DeepSeek Harness 的名字从发给 WorkBuddy 的内容里去掉：路径、命令和工具保持不变。", Default: true},
					{Key: "cn_flash_estimate", Label: "统计 deepseek-v4.1-flash 每日 token", Description: "按本机用量统计 deepseek-v4.1-flash 的 token，对照实测的每日 200M 上限。", Default: false},
				},
				Methods: []daemon.MagpieAuthMethod{
					{Index: 0, Type: "oauth", Label: "浏览器一键 OAuth 登录", HasAuthorize: true},
				},
			},
		},
	}
	app.openPluginDetail("magpie-workbuddy")
	app.pluginDetailDraft.LastModelsAt = time.Now().Add(-9 * time.Minute)
	tester.Frame()
	if !tester.HasText("仅免费模型") || !tester.HasText("只通过路由分组使用") || !tester.HasText("从文件导入账号...") {
		t.Fatalf("expected Magpie-style plugin detail elements, got: %v", tester.Texts())
	}
	savePreview("12-plugin-detail-workbuddy-dark", tester)

	// Full tall render to visually inspect multimodal buckets & native plugin options toggles!
	tallTester := ui.NewTester(app.view, 1140, 1380)
	savePreview("12b-plugin-detail-full-dark", tallTester)

	app.themePref = themeLight
	tallTester.Frame()
	savePreview("13-plugin-detail-full-light", tallTester)
	app.themePref = themeDark
	app.closePluginDetail()

	// Also capture full tall Agents page showing Official Multi-Profile Isolation cards!
	app.nav = "agents"
	tallTester.Frame()
	savePreview("04b-agents-profiles-full-dark", tallTester)

	// Render the "Magpie 插件登录" modal!
	app.nav = "models"
	app.addAcctOpen = true
	app.addAcctTab = 0
	app.pluginAuthPluginID = "magpie-workbuddy"
	app.pluginInspect = &daemon.MagpieInspectResult{
		PluginID: "magpie-workbuddy",
		Package:  "magpie-workbuddy",
		Version:  "0.2.75",
		Providers: []daemon.MagpieProviderInfo{
			{
				ID: "workbuddy", Name: "WorkBuddy 国内版", BaseURL: "https://workbuddy.example.com/v1",
				Models: []string{"claude-sonnet-4-6", "glm-4.7"},
				Methods: []daemon.MagpieAuthMethod{
					{Index: 0, Type: "oauth", Label: "浏览器一键 OAuth 登录", HasAuthorize: true},
				},
			},
			{
				ID: "workbuddy-ai", Name: "WorkBuddy 国际版", BaseURL: "https://workbuddy.ai/v1",
				Models: []string{"claude-opus-4-6"},
				Methods: []daemon.MagpieAuthMethod{
					{Index: 0, Type: "oauth", Label: "Global OAuth 登录", HasAuthorize: true},
				},
			},
		},
	}
	tester.Frame()
	if !tester.HasText("启动浏览器 OAuth 登录订阅账号") {
		t.Fatalf("expected plugin OAuth login CTA in modal, got: %v", tester.Texts())
	}
	savePreview("08-modal-magpie-plugin-login-dark", tester)
	app.addAcctOpen = false

	// Render the new grouped searchable Model Picker modal inside Agents!
	app.nav = "agents"
	app.openModelPickerForAgent("opencode")
	tester.Frame()
	if !tester.HasText("OwlayAI · WorkBuddy") || !tester.HasText("管理模型与账号") {
		t.Fatalf("expected grouped model picker modal content, got: %v", tester.Texts())
	}
	savePreview("10-modal-grouped-model-picker-dark", tester)

	// Switch to 方案 A · 极简暖瓷琉璃浅色 and verify grouped picker too!
	app.themePref = themeLight
	tester.Frame()
	savePreview("11-modal-grouped-model-picker-light", tester)
	app.modelPickerOpen = false

	// Verify Providers light view
	app.nav = "providers"
	app.provTab = 0
	tester.Frame()
	savePreview("09-providers-magpie-light", tester)
}
