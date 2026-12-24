package presets

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/security"
	"mtsec/plugins/driver"
	"mtsec/plugins/middleware"
	"mtsec/plugins/pricing"
	"mtsec/plugins/protocol"
	"mtsec/plugins/router"
	"mtsec/server/internal/catalog"
	"mtsec/server/internal/edgenet"
	"mtsec/server/internal/identity"
	"mtsec/server/internal/ingress"
	"mtsec/server/internal/ledger"
	"mtsec/server/internal/platform"
	"mtsec/server/internal/registry"
)

// Bundle holds an assembled microkernel Host and all core services for a chosen deployment plane.
type Bundle struct {
	Host       *host.Host
	DB         *platform.DB
	Vault      *platform.EncryptedVaultPlugin
	MagpieCore *driver.MagpieCorePlugin
	Identity   *identity.Service
	Registry   *registry.Service
	Catalog    *catalog.Service
	Ledger     *ledger.Service
	EdgeHub    *edgenet.Hub
	Ingress    *ingress.GinServerPlugin
	Signer     *security.PluginSigner
}

// Assemble composes the microkernel with the exact Tier 1 plugin preset for the requested role:
// "all-in-one" | "gateway" | "edge-hub" | "control" | "worker".
func Assemble(ctx context.Context, cfg platform.Config, logger *slog.Logger) (*Bundle, error) {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	db, err := platform.ConnectDB(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		return nil, err
	}

	signer, err := security.GeneratePluginSigner()
	if err != nil {
		return nil, err
	}

	h := host.NewHost(logger)
	idSvc := identity.NewService(cfg.AdminBootstrapToken)
	regSvc := registry.NewService(signer, h.Registry().Events())
	edgeHub := edgenet.NewHub(idSvc, regSvc, h.Registry().Events(), logger)
	ledgerSvc := ledger.NewService(idSvc, 72*time.Hour)
	ledgerSvc.SetAntiCheatCallback(func(nodeID string) {
		edgeHub.AdjustReputation(nodeID, -40)
	})

	secretBox := security.NewSecretBox(cfg.MasterKey)
	pricingPlug := pricing.NewPrecisionPricingPlugin(pricing.DefaultPeakSchedule())
	catSvc := catalog.NewService(secretBox, pricingPlug, edgeHub)
	catSvc.SetPluginHost(cfg.PluginHostURL, cfg.PluginHostToken)

	// Tier 1 Storage Plugin: AES-256-GCM Encrypted Vault (persists logged-in Magpie accounts across restarts).
	var vaultPlug *platform.EncryptedVaultPlugin
	if cfg.HTTPAddr != "" {
		vaultPlug = platform.NewEncryptedVaultPlugin("", secretBox)
		catSvc.AttachVault(vaultPlug)
	}

	// Tier 1 Core Engine Plugin: Built-In Embedded Official yetone/magpie Core Engine!
	mcCfg := driver.DefaultMagpieCoreConfig()
	if vaultPlug != nil {
		var savedMC driver.MagpieCoreConfig
		if ok, _ := vaultPlug.LoadJSON("magpie_core_config", &savedMC); ok {
			// Enforce built-in embedded mode by default (migrating any old "external" default)
			if savedMC.Mode == "" || savedMC.Mode == "external" || savedMC.Mode == "managed" {
				savedMC.Mode = "embedded"
			}
			if savedMC.ReleaseFeedURL == "" {
				savedMC.ReleaseFeedURL = mcCfg.ReleaseFeedURL
			}
			if savedMC.DataDir == "" {
				savedMC.DataDir = mcCfg.DataDir
			}
			mcCfg = savedMC
		}
	}
	if cfg.HTTPAddr == "" {
		// Unit/httptest mode: never spawn embedded subprocesses during go test
		mcCfg.Mode = "external"
	}
	magpieCore := driver.NewMagpieCorePlugin(mcCfg)
	if vaultPlug != nil {
		magpieCore.SetOnConfigSave(func(c driver.MagpieCoreConfig) {
			_ = vaultPlug.SaveJSON("magpie_core_config", c)
		})
	}
	catSvc.SetMagpieCore(magpieCore)

	// Tier 1 Magpie Bridge Driver + Middleware Bridge Hook Plugin (real npm Magpie community plugins v2.0).
	magpieBridge := driver.NewMagpieBridgeDriver(cfg.PluginHostURL, cfg.PluginHostToken)
	magpieBridge.OnAuthRefreshed = catSvc.UpdateChannelRefreshedAuth
	magpieMWHook := middleware.NewMagpieBridgeHookPlugin(magpieBridge, func() []middleware.ActiveMiddlewareSpec {
		rules := catSvc.ListMiddlewares()
		out := make([]middleware.ActiveMiddlewareSpec, 0, len(rules))
		for _, r := range rules {
			if r.Enabled {
				out = append(out, middleware.ActiveMiddlewareSpec{
					ID:          r.ID,
					Package:     r.Package,
					Hooks:       r.Hooks,
					OptionsJSON: r.OptionsJSON,
				})
			}
		}
		return out
	})

	// Seed realistic showcase accounts across 普通会员 / VIP / SVIP + rich redeem card batches.
	if devAcc, devWs, err := idSvc.RegisterAccount("demo@mtsec.dev", "猫头鹰演示开发者", "demo123456", "user"); err == nil {
		_, _ = idSvc.UpdateAccount(devAcc.ID, "猫头鹰演示开发者", "vip", "active", "核心演示账号 · 默认 VIP 会员")
		ledgerSvc.EnsureWallet(devWs.ID, devAcc.ID, 100*ledger.MicroPerCredit, 10*ledger.MicroPerCredit)
		_, _, _ = ledgerSvc.AdjustWalletWithAudit(devAcc.ID, devWs.ID, devAcc.Email, 20*ledger.MicroPerCredit, 0, "新用户 VIP 启航赠礼", "system")
		ledgerSvc.CreateRedeemCode("MTSEC-WELCOME-50", 50*ledger.MicroPerCredit)
	}
	if svipAcc, svipWs, err := idSvc.RegisterAccount("alex@studio.ai", "Alex · 独立 AI 工作室", "demo123456", "user"); err == nil {
		_, _ = idSvc.UpdateAccount(svipAcc.ID, "Alex · 独立 AI 工作室", "svip", "active", "高频编码代理大客户 · SVIP 尊享")
		ledgerSvc.EnsureWallet(svipWs.ID, svipAcc.ID, 1280*ledger.MicroPerCredit, 50*ledger.MicroPerCredit)
		_, _, _ = ledgerSvc.AdjustWalletWithAudit(svipAcc.ID, svipWs.ID, svipAcc.Email, 500*ledger.MicroPerCredit, 0, "企业对公月度预充 #20261201", "admin")
	}
	if normAcc, normWs, err := idSvc.RegisterAccount("lina@indie.dev", "Lina · 独立开发者", "demo123456", "user"); err == nil {
		_, _ = idSvc.UpdateAccount(normAcc.ID, "Lina · 独立开发者", "normal", "active", "社区新注册开发者")
		ledgerSvc.EnsureWallet(normWs.ID, normAcc.ID, 35*ledger.MicroPerCredit, 15*ledger.MicroPerCredit)
	}
	_, _ = ledgerSvc.CreateRedeemBatch(ledger.CreateBatchInput{
		BatchName:      "双十二 VIP 权益升级卡",
		Prefix:         "OWLAY-VIP",
		CustomCode:     "OWLAY-VIP-2026",
		Count:          1,
		CardType:       "tier_upgrade",
		PermanentMicro: 100 * ledger.MicroPerCredit,
		GrantTier:      "vip",
		ExpiresInDays:  90,
	})
	_, _ = ledgerSvc.CreateRedeemBatch(ledger.CreateBatchInput{
		BatchName:      "SVIP 尊享算力黑卡",
		Prefix:         "OWLAY-SVIP",
		CustomCode:     "OWLAY-SVIP-MAX",
		Count:          1,
		CardType:       "tier_upgrade",
		PermanentMicro: 500 * ledger.MicroPerCredit,
		GrantTier:      "svip",
		ExpiresInDays:  180,
	})
	_, _ = ledgerSvc.CreateRedeemBatch(ledger.CreateBatchInput{
		BatchName:      "社群拉新体验卡批次",
		Prefix:         "OWLAY-PROMO",
		Count:          3,
		CardType:       "promo",
		PromoMicro:     30 * ledger.MicroPerCredit,
		ExpiresInDays:  30,
	})
	ledgerSvc.SeedTrafficTraces()

	ginIngress := ingress.NewGinServerPlugin(ingress.Services{
		Host:       h,
		MagpieCore: magpieCore,
		VaultPath: func() string {
			if vaultPlug != nil {
				return vaultPlug.Path()
			}
			return "memory-only (test)"
		}(),
		Identity: idSvc,
		Registry: regSvc,
		Catalog:  catSvc,
		Ledger:   ledgerSvc,
		EdgeHub:  edgeHub,
		Role:     cfg.Role,
		Addr:     cfg.HTTPAddr,
		Logger:   logger,
	})

	// Assemble plugins strictly per plane preset (Everything is a Plugin!).
	var mountList []host.Plugin
	switch cfg.Role {
	case "worker":
		mountList = []host.Plugin{pricingPlug}
	case "edge-hub":
		mountList = []host.Plugin{edgeHub, ginIngress}
	case "control":
		mountList = []host.Plugin{pricingPlug, magpieCore, ginIngress}
	default: // "all-in-one" or "gateway"
		mountList = []host.Plugin{
			protocol.NewOpenAIChatPlugin(),
			protocol.NewOpenAIResponsesPlugin(),
			protocol.NewAnthropicPlugin(),
			protocol.NewGeminiPlugin(),
			protocol.NewMediaPlugin(),
			magpieCore,
			driver.NewNativeHTTPDriver(),
			magpieBridge,
			edgeHub,
			router.NewSmartRouterPlugin(10 * time.Minute),
			middleware.NewSecretMaskingPlugin(false, true, nil),
			middleware.NewSixLayerRateLimiter(middleware.DefaultLimitConfig()),
			magpieMWHook,
			pricingPlug,
			ginIngress,
		}
		if vaultPlug != nil {
			mountList = append(mountList, vaultPlug)
		}
	}

	if err := h.Register(mountList...); err != nil {
		return nil, err
	}

	return &Bundle{
		Host:       h,
		DB:         db,
		Vault:      vaultPlug,
		MagpieCore: magpieCore,
		Identity:   idSvc,
		Registry:   regSvc,
		Catalog:    catSvc,
		Ledger:     ledgerSvc,
		EdgeHub:    edgeHub,
		Ingress:    ginIngress,
		Signer:     signer,
	}, nil
}

// StartTestHandler builds and starts an in-process all-in-one Cloud Relay Station HTTP handler for black-box E2E tests.
func StartTestHandler(ctx context.Context, adminToken string) (http.Handler, func(), error) {
	cfg := platform.LoadConfig("all-in-one")
	cfg.HTTPAddr = ""
	cfg.AdminBootstrapToken = adminToken
	b, err := Assemble(ctx, cfg, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		return nil, nil, err
	}
	if err := b.Host.Start(ctx); err != nil {
		return nil, nil, err
	}
	stop := func() {
		_ = b.Host.Stop(context.Background())
		b.DB.Close()
	}
	return b.Ingress.Router(), stop, nil
}

// RunUntilSignal starts the assembled plane and drains gracefully on SIGINT/SIGTERM.
func RunUntilSignal(defaultRole string) {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := platform.LoadConfig(defaultRole)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	b, err := Assemble(ctx, cfg, logger)
	if err != nil {
		logger.Error("failed to assemble mtsec server", "role", cfg.Role, "err", err)
		os.Exit(1)
	}
	defer b.DB.Close()

	if err := b.Host.Start(ctx); err != nil {
		logger.Error("failed to start microkernel", "err", err)
		os.Exit(1)
	}

	// Background worker loop (settlement maturity & periodic health telemetry).
	if cfg.Role == "all-in-one" || cfg.Role == "worker" {
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-ticker.C:
					if matured := b.Ledger.MaturePendingEarnings(now); matured > 0 {
						logger.Info("matured pending sharer settlements", "count", matured)
					}
				}
			}
		}()
	}

	logger.Info("mtsec server ready", "role", cfg.Role, "plugins", b.Host.LoadedPlugins())
	<-ctx.Done()
	logger.Info("shutting down gracefully...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = b.Host.Stop(shutCtx)
}
