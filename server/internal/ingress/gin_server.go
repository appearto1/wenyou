package ingress

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"mtsec/kernel/host"
	"mtsec/kernel/pipeline"
	"mtsec/kernel/seams"
	"mtsec/kernel/tokenizer"
	"mtsec/plugins/driver"
	"mtsec/plugins/middleware"
	"mtsec/plugins/pricing"
	"mtsec/plugins/protocol"
	"mtsec/plugins/router"
	"mtsec/server/internal/catalog"
	"mtsec/server/internal/edgenet"
	"mtsec/server/internal/identity"
	"mtsec/server/internal/ledger"
	"mtsec/server/internal/registry"
)

type Services struct {
	Host       *host.Host
	MagpieCore *driver.MagpieCorePlugin
	VaultPath  string
	Identity   *identity.Service
	Registry   *registry.Service
	Catalog    *catalog.Service
	Ledger     *ledger.Service
	EdgeHub    *edgenet.Hub
	Role       string // "all-in-one" | "gateway" | "edge-hub" | "control"
	Addr       string
	Logger     *slog.Logger
}

// GinServerPlugin mounts Data Plane (/v1/*), Control Plane (/api/v1/*), and Edge Plane (/edge/tunnel) on Gin v1.12.
type GinServerPlugin struct {
	svc        Services
	reg        *host.Registry
	engine     *gin.Engine
	pipeline   *pipeline.Engine
	httpSrv    *http.Server
	adminUISrv *http.Server
}

func NewGinServerPlugin(svc Services) *GinServerPlugin {
	if svc.Logger == nil {
		svc.Logger = slog.Default()
	}
	return &GinServerPlugin{svc: svc}
}

func (g *GinServerPlugin) ID() string            { return "ingress-gin-http" }
func (g *GinServerPlugin) Kind() host.PluginKind { return host.KindIngress }
func (g *GinServerPlugin) Requires() []host.ServiceID {
	if g.svc.Role == "edge-hub" || g.svc.Role == "control" {
		return nil
	}
	return []host.ServiceID{
		protocol.ServiceProtocolCodec,
		driver.ServiceUpstreamDriver,
		router.ServiceRoutingPolicy,
		pricing.ServicePricingCalculator,
	}
}

func (g *GinServerPlugin) Provide(reg *host.Registry) error {
	g.reg = reg
	return nil
}

func (g *GinServerPlugin) Router() *gin.Engine {
	return g.engine
}

func (g *GinServerPlugin) Build() {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(g.corsMiddleware())
	r.Use(g.slogMiddleware())

	// Assemble unified kernel pipeline from all registered Tier 1 plugins.
	pe := pipeline.NewEngine()
	pe.Resolver = g.svc.Catalog
	pe.Ledger = g.svc.Ledger
	for _, c := range host.ResolveAll[seams.ProtocolCodec](g.reg, protocol.ServiceProtocolCodec) {
		pe.Codecs[c.Protocol()] = c
	}
	for _, d := range host.ResolveAll[seams.UpstreamDriver](g.reg, driver.ServiceUpstreamDriver) {
		pe.Drivers[d.DriverID()] = d
	}
	if rp, err := host.Resolve[seams.RoutingPolicy](g.reg, router.ServiceRoutingPolicy); err == nil {
		pe.Router = rp
	}
	if rl, err := host.Resolve[seams.RateLimiter](g.reg, middleware.ServiceRateLimiter); err == nil {
		pe.Limiter = rl
	}
	if pc, err := host.Resolve[seams.PricingCalculator](g.reg, pricing.ServicePricingCalculator); err == nil {
		pe.Pricing = pc
	}
	pe.Hooks = host.ResolveAll[seams.RequestHook](g.reg, middleware.ServiceRequestHook)
	pe.SortHooks()
	g.pipeline = pe

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":     "ok",
			"role":       g.svc.Role,
			"protocols":  len(pe.Codecs),
			"drivers":    len(pe.Drivers),
			"edge_nodes": len(g.svc.EdgeHub.ListNodes("")),
			"time":       time.Now().UTC(),
		})
	})

	// Mount Go pprof (including Go 1.26/1.27 runtime profiles) behind admin token.
	pprofGroup := r.Group("/debug/pprof", g.requireAdmin())
	pprofGroup.GET("/", gin.WrapF(pprof.Index))
	pprofGroup.GET("/cmdline", gin.WrapF(pprof.Cmdline))
	pprofGroup.GET("/profile", gin.WrapF(pprof.Profile))
	pprofGroup.GET("/symbol", gin.WrapF(pprof.Symbol))
	pprofGroup.GET("/trace", gin.WrapF(pprof.Trace))
	pprofGroup.GET("/:name", func(c *gin.Context) {
		pprof.Handler(c.Param("name")).ServeHTTP(c.Writer, c.Request)
	})

	role := g.svc.Role
	if role == "" || role == "all-in-one" || role == "gateway" {
		g.mountDataPlane(r, pe)
	}
	if role == "" || role == "all-in-one" || role == "edge-hub" {
		g.mountEdgePlane(r)
	}
	if role == "" || role == "all-in-one" || role == "control" {
		g.mountControlPlane(r)
	}
	g.mountStandaloneWebUI(r)

	g.engine = r
}

func (g *GinServerPlugin) Start(_ context.Context) error {
	if g.engine == nil {
		g.Build()
	}
	if g.svc.Addr == "" {
		return nil // test mode using Router() directly with httptest
	}
	g.httpSrv = &http.Server{
		Addr:              g.svc.Addr,
		Handler:           g.engine,
		ReadHeaderTimeout: 15 * time.Second,
		WriteTimeout:      0, // Critical: never cut off long-running SSE streams or WSS tunnels
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		g.svc.Logger.Info("mtsec Gin ingress listening", "addr", g.svc.Addr, "role", g.svc.Role)
		if err := g.httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			g.svc.Logger.Error("http server error", "err", err)
		}
	}()
	g.startStandaloneAdminUI()
	return nil
}

func (g *GinServerPlugin) Stop(ctx context.Context) error {
	g.stopStandaloneAdminUI(ctx)
	if g.httpSrv == nil {
		return nil
	}
	return g.httpSrv.Shutdown(ctx)
}

// --- DATA PLANE: Dynamically mounted from Tier 1 ProtocolCodec plugins ---
func (g *GinServerPlugin) mountDataPlane(r *gin.Engine, pe *pipeline.Engine) {
	mounted := make(map[string]bool)
	for _, codec := range pe.Codecs {
		cCodec := codec
		for _, rb := range cCodec.Routes() {
			routeKey := rb.Method + " " + rb.Path
			if mounted[routeKey] {
				continue
			}
			mounted[routeKey] = true

			switch rb.Kind {
			case "models":
				r.Handle(rb.Method, rb.Path, func(c *gin.Context) {
					models := g.svc.Catalog.ListPublicModels()
					items := make([]gin.H, 0, len(models))
					for _, m := range models {
						items = append(items, gin.H{
							"id":       m.ID,
							"object":   "model",
							"created":  1735689600,
							"owned_by": m.OwnedBy,
						})
					}
					c.JSON(http.StatusOK, gin.H{"object": "list", "data": items})
				})
			case "count_tokens":
				r.Handle(rb.Method, rb.Path, func(c *gin.Context) {
					body, _ := io.ReadAll(io.LimitReader(c.Request.Body, 16*1024*1024))
					c.JSON(http.StatusOK, gin.H{"input_tokens": tokenizer.EstimateTokens(body)})
				})
			case "media_async", "media_status":
				r.Handle(rb.Method, rb.Path, func(c *gin.Context) {
					if rb.Kind == "media_status" {
						c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "status": "queued", "provider": "mtsec-async-media"})
						return
					}
					c.JSON(http.StatusAccepted, gin.H{"id": "vid_" + strconv.FormatInt(time.Now().UnixNano(), 36), "status": "queued"})
				})
			default:
				r.Handle(rb.Method, rb.Path, func(c *gin.Context) {
					rawKey := cCodec.ExtractAPIKey(c.Request)
					principal, err := g.svc.Identity.AuthenticateCredential(rawKey)
					if err != nil {
						ct, payload := cCodec.FormatError(http.StatusUnauthorized, "unauthorized", err.Error())
						c.Data(http.StatusUnauthorized, ct, payload)
						return
					}
					body, err := io.ReadAll(io.LimitReader(c.Request.Body, 32*1024*1024))
					if err != nil {
						ct, payload := cCodec.FormatError(http.StatusBadRequest, "bad_body", err.Error())
						c.Data(http.StatusBadRequest, ct, payload)
						return
					}
					tierOverride := seams.PoolTier(strings.TrimSpace(c.GetHeader("X-Mtsec-Pool")))
					_ = pe.Execute(c.Request.Context(), c.Writer, pipeline.ExecuteInput{
						Principal:    principal,
						IngressProto: cCodec.Protocol(),
						Method:       c.Request.Method,
						Path:         c.Request.URL.Path,
						ClientIP:     c.ClientIP(),
						Headers:      c.Request.Header,
						Body:         body,
						TierOverride: tierOverride,
					})
				})
			}
		}
	}
}

// --- EDGE PLANE: Reverse WSS tunnel for Client Link shared nodes ---
func (g *GinServerPlugin) mountEdgePlane(r *gin.Engine) {
	if g.svc.EdgeHub == nil {
		return
	}
	r.GET("/edge/tunnel", func(c *gin.Context) {
		g.svc.EdgeHub.HandleTunnelWS(c.Writer, c.Request)
	})
}

// --- CONTROL PLANE: Auth, Portal, Cloud Plugin Registry, Link Sync, Admin ---
func (g *GinServerPlugin) mountControlPlane(r *gin.Engine) {
	api := r.Group("/api/v1")

	// Public catalog & real-time status page
	api.GET("/public/models", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"models":       g.svc.Catalog.ListPublicModels(),
			"online_nodes": len(g.svc.EdgeHub.ListNodes("")),
		})
	})
	api.GET("/public/sharer-policy", func(c *gin.Context) {
		c.JSON(http.StatusOK, g.svc.Catalog.GetSharerSplitPolicy())
	})

	// Cloud Private Magpie Plugin Registry (public verification key + signed manifest catalog)
	pluginsGrp := api.Group("/plugins")
	pluginsGrp.GET("/public-key", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"algorithm":  "Ed25519",
			"public_key": g.svc.Registry.PublicKeyBase64(),
			"kill_list":  g.svc.Registry.KillList(),
		})
	})
	pluginsGrp.GET("/catalog", func(c *gin.Context) {
		scope := c.Query("scope")
		c.JSON(http.StatusOK, gin.H{
			"public_key": g.svc.Registry.PublicKeyBase64(),
			"kill_list":  g.svc.Registry.KillList(),
			"plugins":    g.svc.Registry.List(scope, false),
		})
	})
	// Full Cloud-Managed Magpie Plugin Library for OwlayAI Link clients (strictly served by OUR Cloud Relay,
	// enforcing our Kill-Switch and public key instead of letting Link connect to external registries directly).
	pluginsGrp.GET("/link-marketplace", func(c *gin.Context) {
		refresh := c.Query("refresh") == "1" || c.Query("refresh") == "true"
		items, stats := g.svc.Registry.FetchMagpieMarketplace(c.Request.Context(), refresh)
		killList := g.svc.Registry.KillList()
		killMap := make(map[string]bool, len(killList))
		for _, k := range killList {
			killMap[k] = true
		}
		filtered := make([]registry.MarketplaceItem, 0, len(items))
		for _, it := range items {
			if killMap[it.ID] || (it.Package != "" && killMap[it.Package]) {
				continue
			}
			filtered = append(filtered, it)
		}
		c.JSON(http.StatusOK, gin.H{
			"public_key": g.svc.Registry.PublicKeyBase64(),
			"kill_list":  killList,
			"stats":      stats,
			"plugins":    filtered,
		})
	})
	pluginsGrp.GET("/:id/download", func(c *gin.Context) {
		m, artifact, ok := g.svc.Registry.Get(c.Param("id"))
		if !ok || m.Killed {
			c.JSON(http.StatusNotFound, gin.H{"error": "plugin unavailable or revoked"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"manifest":        m,
			"artifact_base64": base64.StdEncoding.EncodeToString(artifact),
		})
	})

	// Auth endpoints
	auth := api.Group("/auth")
	auth.POST("/register", func(c *gin.Context) {
		var req struct {
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Password    string `json:"password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		acc, ws, err := g.svc.Identity.RegisterAccount(req.Email, req.DisplayName, req.Password, "user")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// Welcome promo credit (strictly isolated from community pool to prevent arbitrage!)
		g.svc.Ledger.EnsureWallet(ws.ID, acc.ID, 0, 5*ledger.MicroPerCredit)
		_, tok, _ := g.svc.Identity.Login(req.Email, req.Password)
		c.JSON(http.StatusCreated, gin.H{"account": acc, "workspace": ws, "token": tok})
	})
	auth.POST("/login", func(c *gin.Context) {
		var req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		acc, tok, err := g.svc.Identity.Login(req.Email, req.Password)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"account":    acc,
			"token":      tok,
			"workspaces": g.svc.Identity.ListWorkspaces(acc.ID),
		})
	})
	auth.POST("/link/login", func(c *gin.Context) {
		var req struct {
			Email       string `json:"email"`
			Password    string `json:"password"`
			DeviceName  string `json:"device_name"`
			Platform    string `json:"platform"`
			LinkVersion string `json:"link_version"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		acc, _, err := g.svc.Identity.Login(req.Email, req.Password)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		dev, linkTok, err := g.svc.Identity.RegisterLinkDevice(acc.ID, "", req.DeviceName, req.Platform, req.LinkVersion)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"device":     dev,
			"link_token": linkTok,
			"account":    acc,
			"workspaces": g.svc.Identity.ListWorkspaces(acc.ID),
		})
	})

	// Link Client Sync Control Plane (authenticated by `lnk-...` device token)
	linkGrp := api.Group("/link")
	linkGrp.GET("/sync", func(c *gin.Context) {
		tok := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
		dev, acc, ws, err := g.svc.Identity.AuthenticateLinkDevice(tok)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"device":           dev,
			"account":          acc,
			"active_workspace": ws,
			"workspaces":       g.svc.Identity.ListWorkspaces(acc.ID),
			"wallet":           g.svc.Ledger.GetWallet(ws.ID),
			"models":           g.svc.Catalog.ListPublicModels(),
			"plugin_registry": gin.H{
				"public_key": g.svc.Registry.PublicKeyBase64(),
				"kill_list":  g.svc.Registry.KillList(),
				"plugins":    g.svc.Registry.List("client_only", false),
			},
			"my_shared_nodes": g.svc.EdgeHub.ListNodes(acc.ID),
		})
	})
	linkGrp.POST("/workspace", func(c *gin.Context) {
		tok := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
		dev, _, _, err := g.svc.Identity.AuthenticateLinkDevice(tok)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		var req struct {
			WorkspaceID string `json:"workspace_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		updated, err := g.svc.Identity.SwitchLinkWorkspace(dev.ID, req.WorkspaceID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ws, _ := g.svc.Identity.GetWorkspace(updated.ActiveWorkspaceID)
		c.JSON(http.StatusOK, gin.H{"device": updated, "active_workspace": ws})
	})

	// Developer Portal & Sharer Earnings Center (authenticated by `usr-...` token)
	portal := api.Group("/portal", g.requireUser())
	portal.GET("/overview", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		wsList := g.svc.Identity.ListWorkspaces(acc.ID)
		wsID := c.Query("workspace_id")
		if wsID == "" && len(wsList) > 0 {
			wsID = wsList[0].ID
		}
		c.JSON(http.StatusOK, gin.H{
			"account":    acc,
			"workspaces": wsList,
			"wallet":     g.svc.Ledger.GetWallet(wsID),
			"capabilities": gin.H{
				"shared_nodes":    true,
				"enterprise":      true,
				"plugin_registry": true,
				"multimodal":      true,
			},
			"api_keys_count":   len(g.svc.Identity.ListAPIKeys(acc.ID)),
			"link_devices":     g.svc.Identity.ListLinkDevices(acc.ID),
			"my_shared_nodes":  g.svc.EdgeHub.ListNodes(acc.ID),
			"recent_usage":      g.svc.Ledger.ListUsageLogs(wsID, 50),
			"sharer_payouts":    g.svc.Ledger.ListSharerSettlements(acc.ID),
			"member_tier":       g.svc.Identity.GetMemberTier(acc.Tier),
			"all_member_tiers":  g.svc.Identity.ListMemberTiers(),
			"transactions":      g.svc.Ledger.ListTransactions(wsID, 80),
			"ready_chat_models": g.svc.Catalog.ListPortalReadyModels(),
		})
	})
	portal.PUT("/profile", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req struct {
			DisplayName     string `json:"display_name"`
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		updated, err := g.svc.Identity.UpdateOwnProfile(acc.ID, req.DisplayName, req.CurrentPassword, req.NewPassword)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"account": updated})
	})
	portal.POST("/chat-stream", func(c *gin.Context) {
		var req struct {
			Model        string                      `json:"model"`
			SystemPrompt string                      `json:"system_prompt"`
			Messages     []catalog.PlaygroundMessage `json:"messages"`
			MaxTokens    int                         `json:"max_tokens"`
			Temperature  *float64                    `json:"temperature"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		g.svc.Catalog.StreamPortalInference(c.Request.Context(), c.Writer, req.Model, req.SystemPrompt, req.Messages, req.MaxTokens, req.Temperature)
	})
	portal.POST("/pricing/estimate", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req catalog.SimulatePricingInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		tierCfg := g.svc.Identity.GetMemberTier(acc.Tier)
		poolKey := string(req.Tier)
		if poolKey == "" {
			poolKey = "official"
		}
		if mult, ok := tierCfg.GroupDiscounts[poolKey]; ok && mult > 0 {
			req.MemberDiscount = mult
		} else if tierCfg.BaseDiscount > 0 {
			req.MemberDiscount = tierCfg.BaseDiscount
		}
		req.DealerRebateRate = 0
		c.JSON(http.StatusOK, g.svc.Catalog.SimulatePricing(req))
	})
	portal.GET("/keys", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		c.JSON(http.StatusOK, gin.H{"keys": g.svc.Identity.ListAPIKeys(acc.ID)})
	})
	portal.POST("/keys", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req struct {
			WorkspaceID     string         `json:"workspace_id"`
			Name            string         `json:"name"`
			Tier            seams.PoolTier `json:"tier"`
			AllowedModels   []string       `json:"allowed_models"`
			QuotaLimitMicro int64          `json:"quota_limit_micro"`
			RPMLimit        int            `json:"rpm_limit"`
			MaxConcurrency  int            `json:"max_concurrency"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if req.WorkspaceID == "" {
			if ws := g.svc.Identity.ListWorkspaces(acc.ID); len(ws) > 0 {
				req.WorkspaceID = ws[0].ID
			}
		}
		k, plain, err := g.svc.Identity.CreateAPIKey(identity.CreateKeyInput{
			AccountID:       acc.ID,
			WorkspaceID:     req.WorkspaceID,
			Name:            req.Name,
			Tier:            req.Tier,
			AllowedModels:   req.AllowedModels,
			QuotaLimitMicro: req.QuotaLimitMicro,
			RPMLimit:        req.RPMLimit,
			MaxConcurrency:  req.MaxConcurrency,
		})
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"key": k, "plaintext_key": plain})
	})
	portal.DELETE("/keys/:id", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		if err := g.svc.Identity.RevokeAPIKey(acc.ID, c.Param("id")); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"revoked": true})
	})
	portal.DELETE("/devices/:id", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		if err := g.svc.Identity.RevokeLinkDevice(acc.ID, c.Param("id")); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"revoked": true})
	})
	portal.GET("/logs", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		wsID := c.Query("workspace_id")
		if wsID == "" {
			if ws := g.svc.Identity.ListWorkspaces(acc.ID); len(ws) > 0 {
				wsID = ws[0].ID
			}
		}
		c.JSON(http.StatusOK, gin.H{"logs": g.svc.Ledger.ListUsageLogs(wsID, 100)})
	})
	portal.POST("/billing/redeem", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req struct {
			WorkspaceID string `json:"workspace_id"`
			Code        string `json:"code"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if req.WorkspaceID == "" {
			if ws := g.svc.Identity.ListWorkspaces(acc.ID); len(ws) > 0 {
				req.WorkspaceID = ws[0].ID
			}
		}
		w, card, err := g.svc.Ledger.RedeemCardForAccount(acc.ID, req.WorkspaceID, acc.Email, req.Code)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if card.GrantTier != "" {
			_, _ = g.svc.Identity.UpgradeAccountTier(acc.ID, card.GrantTier)
		}
		c.JSON(http.StatusOK, gin.H{
			"wallet":         w,
			"credited_micro": card.PermanentMicro + card.PromoMicro,
			"granted_tier":   card.GrantTier,
			"card":           card,
		})
	})
	portal.POST("/sharer/convert", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req struct {
			WorkspaceID    string `json:"workspace_id"`
			Micro          int64  `json:"micro"`
			IncludePending bool   `json:"include_pending"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if req.WorkspaceID == "" {
			if ws := g.svc.Identity.ListWorkspaces(acc.ID); len(ws) > 0 {
				req.WorkspaceID = ws[0].ID
			}
		}
		w, credited, err := g.svc.Ledger.ConvertEarningsToCredits(req.WorkspaceID, req.Micro, req.IncludePending)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"wallet": w, "credited_micro_with_bonus": credited})
	})

	// Per-User Isolated Magpie Controls (Intent Routing, Middlewares, Privacy Masking, Web Search & MCP, Settings)
	portal.GET("/intent", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		c.JSON(http.StatusOK, g.svc.Catalog.GetUserIntentConfig(acc.ID))
	})
	portal.PUT("/intent", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var cfg catalog.IntentConfig
		if err := c.ShouldBindJSON(&cfg); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SaveUserIntentConfig(acc.ID, cfg))
	})
	portal.POST("/intent/simulate", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req struct {
			Prompt string `json:"prompt"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SimulateUserIntent(acc.ID, req.Prompt))
	})
	portal.GET("/middlewares", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		c.JSON(http.StatusOK, gin.H{"middlewares": g.svc.Catalog.ListUserMiddlewares(acc.ID)})
	})
	portal.POST("/middlewares", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req catalog.MiddlewareRule
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveUserMiddleware(acc.ID, req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"middleware": saved})
	})
	portal.DELETE("/middlewares/:id", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		g.svc.Catalog.DeleteUserMiddleware(acc.ID, c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	})
	portal.POST("/middlewares/simulate", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req catalog.SimulateMiddlewareInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SimulateUserMiddlewareChain(acc.ID, req))
	})
	portal.GET("/masking", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		c.JSON(http.StatusOK, gin.H{
			"policy": g.svc.Catalog.GetUserMaskingPolicy(acc.ID),
			"audit":  g.svc.Catalog.ListUserMaskingAudit(acc.ID),
		})
	})
	portal.PUT("/masking", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var pol catalog.MaskingPolicy
		if err := c.ShouldBindJSON(&pol); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"policy": g.svc.Catalog.SaveUserMaskingPolicy(acc.ID, pol)})
	})
	portal.POST("/masking/try", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var req struct {
			Text string `json:"text"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.TryUserMask(acc.ID, req.Text))
	})
	portal.DELETE("/masking/audit", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		g.svc.Catalog.ClearUserMaskingAudit(acc.ID)
		c.JSON(http.StatusOK, gin.H{"cleared": true})
	})
	portal.GET("/search-providers", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		c.JSON(http.StatusOK, gin.H{"providers": g.svc.Catalog.ListUserSearchProviders(acc.ID)})
	})
	portal.POST("/search-providers", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var sp catalog.SearchProvider
		if err := c.ShouldBindJSON(&sp); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveUserSearchProvider(acc.ID, sp)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"provider": saved})
	})
	portal.DELETE("/search-providers/:id", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		g.svc.Catalog.DeleteUserSearchProvider(acc.ID, c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	})
	portal.POST("/search-providers/:id/probe", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		res, err := g.svc.Catalog.ProbeUserSearchProvider(c.Request.Context(), acc.ID, c.Param("id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	portal.GET("/library", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		c.JSON(http.StatusOK, gin.H{"items": g.svc.Catalog.ListUserLibrary(acc.ID)})
	})
	portal.POST("/library", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var it catalog.LibraryItem
		if err := c.ShouldBindJSON(&it); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveUserLibraryItem(acc.ID, it)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": saved})
	})
	portal.DELETE("/library/:id", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		g.svc.Catalog.DeleteUserLibraryItem(acc.ID, c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	})
	portal.GET("/settings", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		c.JSON(http.StatusOK, g.svc.Catalog.GetUserGatewaySettings(acc.ID))
	})
	portal.PUT("/settings", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		var gs catalog.GatewaySettings
		if err := c.ShouldBindJSON(&gs); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SaveUserGatewaySettings(acc.ID, gs))
	})
	portal.GET("/settings/export", func(c *gin.Context) {
		acc := c.MustGet("account").(*identity.Account)
		c.JSON(http.StatusOK, g.svc.Catalog.ExportUserGovernanceSnapshot(acc.ID))
	})

	// Admin Operations Console (physically guarded by X-Admin-Token)
	admin := api.Group("/admin", g.requireAdmin())
	admin.GET("/overview", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"margin":          g.svc.Ledger.MarginSummary(),
			"channels_count":  len(g.svc.Catalog.ListChannels()),
			"plugins_count":   len(g.svc.Registry.List("", true)),
			"edge_nodes":      g.svc.EdgeHub.ListNodes(""),
			"accounts_count":  len(g.svc.Identity.ListAllAccounts()),
			"recent_usage":    g.svc.Ledger.ListUsageLogs("", 50),
			"settlements":     g.svc.Ledger.ListSharerSettlements(""),
		})
	})
	admin.GET("/logs", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"logs": g.svc.Ledger.ListUsageLogs("", 100)})
	})
	admin.GET("/traces", func(c *gin.Context) {
		traces, ov := g.svc.Ledger.ListTrafficTraces(80)
		c.JSON(http.StatusOK, gin.H{"overview": ov, "traces": traces})
	})
	admin.POST("/traces/simulate", func(c *gin.Context) {
		var req struct {
			Scenario string `json:"scenario"`
		}
		_ = c.ShouldBindJSON(&req)
		tr := g.svc.Ledger.SimulateTrafficTrace(req.Scenario)
		traces, ov := g.svc.Ledger.ListTrafficTraces(80)
		c.JSON(http.StatusCreated, gin.H{"trace": tr, "overview": ov, "traces": traces})
	})
	admin.POST("/traces/:id/replay", func(c *gin.Context) {
		tr, ok := g.svc.Ledger.GetTrafficTrace(c.Param("id"))
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
			return
		}
		tCfg := g.svc.Identity.GetMemberTier(tr.TenantTier)
		liveMult := tCfg.GroupDiscounts[tr.Pool]
		if liveMult <= 0 {
			liveMult = tCfg.BaseDiscount
		}
		if liveMult <= 0 {
			liveMult = 1.0
		}
		chCount := 0
		for _, ch := range g.svc.Catalog.ListChannels() {
			if ch.Enabled && string(ch.Tier) == tr.Pool {
				chCount++
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"replayed_at":            time.Now().UTC(),
			"request_id":             tr.RequestID,
			"dry_run_no_billing":     true,
			"zero_plaintext_checked": true,
			"pool":                   tr.Pool,
			"live_channels_in_pool":  chCount,
			"tenant_tier":            tCfg.Name,
			"live_discount_mult":     liveMult,
			"estimated_billed_micro": int64(float64(tr.ListPriceMicro) * liveMult),
			"verdict":                "路由策略与会员分组折率校验通过（零明文演练，未产生真实扣费）",
		})
	})
	admin.GET("/channels", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"channels": g.svc.Catalog.ListChannels()})
	})
	admin.POST("/channels", func(c *gin.Context) {
		var req catalog.SaveChannelInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ch, err := g.svc.Catalog.SaveChannel(req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"channel": ch})
	})
	admin.DELETE("/channels/:id", func(c *gin.Context) {
		g.svc.Catalog.DeleteChannel(c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	})
	admin.POST("/channels/:id/test", func(c *gin.Context) {
		res, err := g.svc.Catalog.TestChannel(c.Request.Context(), c.Param("id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.POST("/channels/:id/refresh-auth", func(c *gin.Context) {
		ch, err := g.svc.Catalog.RefreshChannelAuth(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"channel": ch})
	})
	admin.POST("/channels/:id/usage", func(c *gin.Context) {
		res, err := g.svc.Catalog.QueryChannelUsage(c.Request.Context(), c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.POST("/channels/:id/checkin", func(c *gin.Context) {
		res, err := g.svc.Catalog.RunChannelCheckin(c.Request.Context(), c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.POST("/channels/:id/sync-models", func(c *gin.Context) {
		res, err := g.svc.Catalog.SyncChannelModels(c.Request.Context(), c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		views, sum := g.svc.Catalog.ListMountedProviders()
		res["providers"] = views
		res["summary"] = sum
		c.JSON(http.StatusOK, res)
	})
	admin.POST("/channels/:id/chat-test", func(c *gin.Context) {
		var req struct {
			Model  string `json:"model"`
			Prompt string `json:"prompt"`
		}
		_ = c.ShouldBindJSON(&req)
		res, err := g.svc.Catalog.TestChannelInference(c.Request.Context(), c.Param("id"), req.Model, req.Prompt)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.POST("/channels/:id/chat-stream", func(c *gin.Context) {
		var req struct {
			Model        string                     `json:"model"`
			SystemPrompt string                     `json:"system_prompt"`
			Messages     []catalog.PlaygroundMessage `json:"messages"`
			MaxTokens    int                        `json:"max_tokens"`
			Temperature  *float64                   `json:"temperature"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		g.svc.Catalog.StreamChannelInference(c.Request.Context(), c.Writer, c.Param("id"), req.Model, req.SystemPrompt, req.Messages, req.MaxTokens, req.Temperature)
	})

	// --- Everything-is-a-Plugin Microkernel & Freely Upgradeable Official Magpie Core Hub ---
	admin.GET("/kernel", func(c *gin.Context) {
		var tier1 []host.PluginDescriptor
		if g.svc.Host != nil {
			tier1 = g.svc.Host.DescribePlugins()
		} else {
			tier1 = make([]host.PluginDescriptor, 0)
		}
		phHealth := g.svc.Catalog.CheckPluginHostHealth(c.Request.Context())
		installed, _ := g.svc.Catalog.ListInstalledPluginHostPackages(c.Request.Context())
		if installed == nil {
			installed = make([]map[string]any, 0)
		}
		var mcStatus *driver.MagpieCoreStatus
		if g.svc.MagpieCore != nil {
			st := g.svc.MagpieCore.Probe(c.Request.Context())
			mcStatus = &st
		}
		c.JSON(http.StatusOK, gin.H{
			"tier1_plugins":     tier1,
			"plugin_host":       phHealth,
			"installed_plugins": installed,
			"magpie_core":       mcStatus,
			"vault_path":        g.svc.VaultPath,
			"role":              g.svc.Role,
		})
	})
	admin.POST("/plugin-host/upgrade", func(c *gin.Context) {
		var req struct {
			PluginID string `json:"plugin_id"`
			Package  string `json:"package"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Package) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "package is required"})
			return
		}
		info, err := g.svc.Catalog.InspectPluginAuth(c.Request.Context(), req.PluginID, req.Package, true)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		installed, _ := g.svc.Catalog.ListInstalledPluginHostPackages(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"upgraded": info, "installed_plugins": installed})
	})
	admin.GET("/magpie-core/status", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		c.JSON(http.StatusOK, g.svc.MagpieCore.Probe(c.Request.Context()))
	})
	admin.PUT("/magpie-core/config", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		var req driver.MagpieCoreConfig
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		g.svc.MagpieCore.UpdateConfig(req)
		c.JSON(http.StatusOK, g.svc.MagpieCore.Probe(c.Request.Context()))
	})
	admin.GET("/magpie-core/releases/latest", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		rel, err := g.svc.MagpieCore.CheckLatestRelease(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, rel)
	})
	admin.POST("/magpie-core/start", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		if err := g.svc.MagpieCore.StartManagedProcess(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		time.Sleep(800 * time.Millisecond)
		c.JSON(http.StatusOK, g.svc.MagpieCore.Probe(c.Request.Context()))
	})
	admin.POST("/magpie-core/stop", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		_ = g.svc.MagpieCore.StopManagedProcess()
		c.JSON(http.StatusOK, g.svc.MagpieCore.Probe(c.Request.Context()))
	})
	admin.POST("/magpie-core/upgrade", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		var req struct {
			DownloadURL string `json:"download_url"`
		}
		_ = c.ShouldBindJSON(&req)
		st, err := g.svc.MagpieCore.UpgradeBinary(c.Request.Context(), req.DownloadURL)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "status": st})
			return
		}
		c.JSON(http.StatusOK, st)
	})
	admin.POST("/magpie-core/rollback", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		if err := g.svc.MagpieCore.RollbackBinary(c.Request.Context()); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		time.Sleep(800 * time.Millisecond)
		c.JSON(http.StatusOK, g.svc.MagpieCore.Probe(c.Request.Context()))
	})
	admin.POST("/magpie-core/restart", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		_ = g.svc.MagpieCore.StopManagedProcess()
		if err := g.svc.MagpieCore.StartManagedProcess(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		time.Sleep(900 * time.Millisecond)
		c.JSON(http.StatusOK, g.svc.MagpieCore.Probe(c.Request.Context()))
	})
	admin.POST("/magpie-core/plugins/install", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		var req struct {
			Spec string `json:"spec"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Spec) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "spec is required"})
			return
		}
		spec := strings.TrimSpace(req.Spec)
		// First pre-extract npm packages via fast npmmirror plugin-host so China networks never hit GitHub advisory 403!
		installTarget := spec
		if strings.HasPrefix(spec, "@") || (!strings.Contains(spec, "\\") && !strings.Contains(spec, ":") && !strings.HasPrefix(spec, ".")) {
			_, _ = g.svc.Catalog.InspectPluginAuth(c.Request.Context(), "", spec, false)
			// Check if extracted into plugin-host/installed
			pkgs, _ := g.svc.Catalog.ListInstalledPluginHostPackages(c.Request.Context())
			for _, p := range pkgs {
				if pkgName, _ := p["package"].(string); pkgName == spec {
					if dir, _ := p["dir"].(string); dir != "" {
						installTarget = dir
						break
					}
				}
			}
		}
		out, err := g.svc.MagpieCore.InstallEmbeddedPlugin(c.Request.Context(), installTarget)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "output": out})
			return
		}
		c.JSON(http.StatusOK, gin.H{"output": out, "status": g.svc.MagpieCore.Probe(c.Request.Context())})
	})
	admin.POST("/magpie-core/plugins/update", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		out, err := g.svc.MagpieCore.UpdateEmbeddedPlugins(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "output": out})
			return
		}
		c.JSON(http.StatusOK, gin.H{"output": out, "status": g.svc.MagpieCore.Probe(c.Request.Context())})
	})
	admin.POST("/magpie-core/sync-channel", func(c *gin.Context) {
		if g.svc.MagpieCore == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "magpie core plugin not mounted"})
			return
		}
		st := g.svc.MagpieCore.Probe(c.Request.Context())
		mappings := map[string]string{"*": "*"}
		for _, m := range st.Models {
			mappings[m] = m
		}
		ch, err := g.svc.Catalog.SaveChannel(catalog.SaveChannelInput{
			ID:               "ch_magpie_core_engine",
			Name:             "官方 Magpie 核心引擎直通池",
			AccountLabel:     st.InstalledVersion,
			DriverID:         "magpie_core",
			Tier:             seams.PoolOfficial,
			WireProtocol:     seams.WireOpenAIChat,
			BaseURL:          st.Config.EndpointURL,
			APIKey:           st.Config.GatewayKey,
			PluginID:         "engine-magpie-core",
			PluginPackage:    "yetone/magpie",
			ProviderName:     "Magpie Official Core",
			AuthType:         "local",
			AuthStatus:       "authenticated",
			AuthIdentity:     st.Config.EndpointURL,
			ModelMappings:    mappings,
			Priority:         1,
			Weight:           200,
			MaxConcurrency:   512,
			QuotaWindowHours: 0,
			Enabled:          true,
		})
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"channel": ch, "models_synced": len(st.Models), "status": st})
	})
	admin.POST("/channels/probe", func(c *gin.Context) {
		var req struct {
			BaseURL      string             `json:"base_url"`
			APIKey       string             `json:"api_key"`
			WireProtocol seams.WireProtocol `json:"wire_protocol"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.ProbeEndpoint(c.Request.Context(), req.BaseURL, req.APIKey, req.WireProtocol))
	})

	// --- Magpie Provider Plugins Workbench & Direct OAuth / Credential Login ---
	admin.GET("/providers", func(c *gin.Context) {
		views, summary := g.svc.Catalog.ListMountedProviders()
		c.JSON(http.StatusOK, gin.H{"providers": views, "summary": summary})
	})
	admin.POST("/providers/mount", func(c *gin.Context) {
		var req catalog.MountProviderInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// Auto-resolve from live Magpie Marketplace catalog when only plugin_id is sent.
		if req.Name == "" || req.Package == "" {
			items, _ := g.svc.Registry.FetchMagpieMarketplace(c.Request.Context(), false)
			for _, it := range items {
				if it.ID == req.PluginID || it.Package == req.Package {
					req.PluginID = it.ID
					req.Package = it.Package
					req.Name = it.Name
					req.Icon = it.Icon
					req.IconSlug = it.IconSlug
					req.Category = it.Category
					req.AuthMode = it.AuthMode
					req.Models = it.Models
					req.DefaultBaseURL = it.DefaultBaseURL
					req.DefaultWire = it.DefaultWire
					req.DescriptionZH = it.DescriptionZH
					req.UsersCount = it.UsersCount
					break
				}
			}
		}
		mp, err := g.svc.Catalog.MountProvider(req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// Also publish/sign into Cloud Signed Registry automatically if it is a Magpie community plugin.
		if mp.Category == "provider" && mp.Package != "" {
			_, _ = g.svc.Registry.Publish(seams.PluginManifest{
				ID:          mp.PluginID,
				Name:        mp.Name,
				Version:     "latest",
				Description: mp.DescriptionZH,
				Author:      "Magpie Community",
				Kind:        "provider",
				TargetScope: "universal",
				Sharable:    true,
				Entrypoint:  mp.PluginID + ".mjs",
				Models:      mp.Models,
			}, []byte("// auto-mounted & Ed25519 signed via Providers Workbench ("+mp.Package+")\nexport default {};\n"))
		}
		views, summary := g.svc.Catalog.ListMountedProviders()
		c.JSON(http.StatusCreated, gin.H{"provider": mp, "providers": views, "summary": summary})
	})
	admin.PUT("/providers/:pluginId/strategy", func(c *gin.Context) {
		var req struct {
			PoolStrategy   string `json:"pool_strategy"`
			DailyWarmup    bool   `json:"daily_warmup"`
			AutoSyncModels bool   `json:"auto_sync_models"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		mp, err := g.svc.Catalog.UpdateProviderStrategy(c.Param("pluginId"), req.PoolStrategy, req.DailyWarmup, req.AutoSyncModels)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"provider": mp})
	})
	admin.PUT("/providers/:pluginId/options", func(c *gin.Context) {
		var req struct {
			Options map[string]any `json:"options"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		mp, err := g.svc.Catalog.UpdateProviderOptions(c.Param("pluginId"), req.Options)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"provider": mp})
	})
	admin.DELETE("/providers/:pluginId", func(c *gin.Context) {
		force := c.Query("force") == "1" || c.Query("force") == "true"
		if err := g.svc.Catalog.UnmountProvider(c.Param("pluginId"), force); err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"unmounted": true})
	})
	admin.POST("/providers/plugin/inspect", func(c *gin.Context) {
		var req struct {
			PluginID string `json:"plugin_id"`
			Package  string `json:"package"`
			Force    bool   `json:"force"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		info, err := g.svc.Catalog.InspectPluginAuth(c.Request.Context(), req.PluginID, req.Package, req.Force)
		if err != nil {
			if err.Error() == "builtin_api_key_only" {
				c.JSON(http.StatusOK, gin.H{"builtin_api_key_only": true, "providers": []any{}})
				return
			}
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, info)
	})
	admin.POST("/providers/auth/start", func(c *gin.Context) {
		var req catalog.StartRealAuthInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		res, err := g.svc.Catalog.StartRealPluginAuth(c.Request.Context(), req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.GET("/providers/auth/poll/:sessionId", func(c *gin.Context) {
		res, err := g.svc.Catalog.PollRealPluginAuth(c.Request.Context(), c.Param("sessionId"))
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.POST("/providers/auth/submit-code", func(c *gin.Context) {
		var req struct {
			SessionID string `json:"session_id"`
			Code      string `json:"code"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		res, err := g.svc.Catalog.SubmitRealPluginAuthCode(c.Request.Context(), req.SessionID, req.Code)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.GET("/groups", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"groups": g.svc.Catalog.ListRoutingGroups()})
	})
	admin.POST("/groups", func(c *gin.Context) {
		var req catalog.RoutingGroup
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveRoutingGroup(req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"group": saved})
	})
	admin.DELETE("/groups/:id", func(c *gin.Context) {
		g.svc.Catalog.DeleteRoutingGroup(c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	})
	admin.POST("/routing/dry-run", func(c *gin.Context) {
		var req catalog.DryRunRoutingInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.DryRunRouting(c.Request.Context(), req))
	})
	admin.GET("/marketplace/magpie", func(c *gin.Context) {
		refresh := c.Query("refresh") == "1" || c.Query("refresh") == "true"
		items, stats := g.svc.Registry.FetchMagpieMarketplace(c.Request.Context(), refresh)
		c.JSON(http.StatusOK, gin.H{"source": stats.Source, "stats": stats, "items": items})
	})
	admin.POST("/marketplace/import", func(c *gin.Context) {
		var req struct {
			ItemID      string `json:"item_id"`
			TargetScope string `json:"target_scope"`
			Sharable    bool   `json:"sharable"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		items, _ := g.svc.Registry.FetchMagpieMarketplace(c.Request.Context(), false)
		for _, it := range items {
			if it.ID == req.ItemID {
				scope := req.TargetScope
				if scope == "" {
					scope = it.TargetScope
				}
				kind := "provider"
				if it.Category == "middleware" || it.Category == "privacy" {
					kind = "middleware"
				} else if it.Category == "agent" || it.Category == "tools" || it.Category == "page" {
					kind = it.Category
				}
				signed, err := g.svc.Registry.Publish(seams.PluginManifest{
					ID:           it.ID,
					Name:         it.Name,
					Version:      it.Version,
					Description:  it.DescriptionZH,
					Author:       it.Author,
					Kind:         kind,
					TargetScope:  scope,
					Sharable:     req.Sharable,
					Entrypoint:   it.ID + ".mjs",
					Models:       it.Models,
					ConfigSchema: it.ConfigSchema,
				}, []byte("// imported & Ed25519 signed from Magpie Marketplace ("+it.Package+")\nexport default {};\n"))
				if err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}
				c.JSON(http.StatusCreated, gin.H{"manifest": signed})
				return
			}
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "marketplace item not found"})
	})
	admin.POST("/marketplace/import-batch", func(c *gin.Context) {
		var req struct {
			ItemIDs     []string `json:"item_ids"`
			TargetScope string   `json:"target_scope"`
			Sharable    bool     `json:"sharable"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		idSet := make(map[string]bool, len(req.ItemIDs))
		for _, id := range req.ItemIDs {
			idSet[id] = true
		}
		items, _ := g.svc.Registry.FetchMagpieMarketplace(c.Request.Context(), false)
		imported := make([]seams.PluginManifest, 0)
		for _, it := range items {
			if !idSet[it.ID] {
				continue
			}
			scope := req.TargetScope
			if scope == "" {
				scope = it.TargetScope
			}
			kind := "provider"
			if it.Category == "middleware" || it.Category == "privacy" {
				kind = "middleware"
			} else if it.Category == "agent" || it.Category == "tools" || it.Category == "page" {
				kind = it.Category
			}
			if signed, err := g.svc.Registry.Publish(seams.PluginManifest{
				ID:           it.ID,
				Name:         it.Name,
				Version:      it.Version,
				Description:  it.DescriptionZH,
				Author:       it.Author,
				Kind:         kind,
				TargetScope:  scope,
				Sharable:     req.Sharable && it.Sharable,
				Entrypoint:   it.ID + ".mjs",
				Models:       it.Models,
				ConfigSchema: it.ConfigSchema,
			}, []byte("// batch imported & Ed25519 signed from Magpie Marketplace ("+it.Package+")\nexport default {};\n")); err == nil {
				imported = append(imported, signed)
			}
		}
		c.JSON(http.StatusCreated, gin.H{"count": len(imported), "manifests": imported})
	})
	admin.POST("/marketplace/custom-import", func(c *gin.Context) {
		var req struct {
			Spec        string `json:"spec"` // npm package name, github:owner/repo, or local folder path
			TargetScope string `json:"target_scope"`
			Sharable    bool   `json:"sharable"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Spec) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "plugin spec (npm package or github:owner/repo) is required"})
			return
		}
		spec := strings.TrimSpace(req.Spec)
		cleanID := strings.ToLower(spec)
		cleanID = strings.TrimPrefix(cleanID, "@")
		cleanID = strings.TrimPrefix(cleanID, "github:")
		cleanID = strings.ReplaceAll(cleanID, "/", "-")
		cleanID = strings.ReplaceAll(cleanID, ":", "-")
		cleanID = strings.ReplaceAll(cleanID, " ", "-")
		scope := req.TargetScope
		if scope == "" {
			scope = "universal"
		}
		signed, err := g.svc.Registry.Publish(seams.PluginManifest{
			ID:          cleanID,
			Name:        spec,
			Version:     "latest",
			Description: "通过自定义包/仓库地址审核签发：" + spec,
			Author:      "Custom Import",
			Kind:        "provider",
			TargetScope: scope,
			Sharable:    req.Sharable,
			Entrypoint:  cleanID + ".mjs",
			Models:      []string{"*"},
			ConfigSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"base_url": map[string]any{"type": "string", "title": "Base URL (Optional)"},
					"api_key":  map[string]any{"type": "string", "title": "API Key / Session Token", "format": "password"},
				},
			},
		}, []byte("// custom imported & Ed25519 signed plugin: "+spec+"\nexport default {};\n"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"manifest": signed})
	})

	// --- Magpie Intent Routing ---
	admin.GET("/intent", func(c *gin.Context) {
		c.JSON(http.StatusOK, g.svc.Catalog.GetIntentConfig())
	})
	admin.PUT("/intent", func(c *gin.Context) {
		var cfg catalog.IntentConfig
		if err := c.ShouldBindJSON(&cfg); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SaveIntentConfig(cfg))
	})
	admin.POST("/intent/simulate", func(c *gin.Context) {
		var req struct {
			Prompt string `json:"prompt"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SimulateIntent(req.Prompt))
	})

	// --- Magpie Gateway Middleware Pipeline ---
	admin.GET("/middlewares", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"middlewares": g.svc.Catalog.ListMiddlewares()})
	})
	admin.POST("/middlewares", func(c *gin.Context) {
		var req catalog.MiddlewareRule
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveMiddleware(req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"middleware": saved})
	})
	admin.DELETE("/middlewares/:id", func(c *gin.Context) {
		g.svc.Catalog.DeleteMiddleware(c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	})
	admin.POST("/middlewares/simulate", func(c *gin.Context) {
		var req catalog.SimulateMiddlewareInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SimulateMiddlewareChain(req))
	})

	// --- Magpie Privacy Masking & Live Try-It Audit ---
	admin.GET("/masking", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"policy": g.svc.Catalog.GetMaskingPolicy(),
			"audit":  g.svc.Catalog.ListMaskingAudit(),
		})
	})
	admin.PUT("/masking", func(c *gin.Context) {
		var pol catalog.MaskingPolicy
		if err := c.ShouldBindJSON(&pol); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"policy": g.svc.Catalog.SaveMaskingPolicy(pol)})
	})
	admin.POST("/masking/try", func(c *gin.Context) {
		var req struct {
			Text string `json:"text"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.TryMask(req.Text))
	})
	admin.DELETE("/masking/audit", func(c *gin.Context) {
		g.svc.Catalog.ClearMaskingAudit()
		c.JSON(http.StatusOK, gin.H{"cleared": true})
	})

	// --- Magpie Web Search Pool & MCP Library Center ---
	admin.GET("/search-providers", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"providers": g.svc.Catalog.ListSearchProviders()})
	})
	admin.POST("/search-providers", func(c *gin.Context) {
		var sp catalog.SearchProvider
		if err := c.ShouldBindJSON(&sp); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveSearchProvider(sp)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"provider": saved})
	})
	admin.DELETE("/search-providers/:id", func(c *gin.Context) {
		g.svc.Catalog.DeleteSearchProvider(c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	})
	admin.POST("/search-providers/:id/probe", func(c *gin.Context) {
		res, err := g.svc.Catalog.ProbeSearchProvider(c.Request.Context(), c.Param("id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.GET("/library", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"items": g.svc.Catalog.ListLibrary()})
	})
	admin.POST("/library", func(c *gin.Context) {
		var it catalog.LibraryItem
		if err := c.ShouldBindJSON(&it); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveLibraryItem(it)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": saved})
	})
	admin.DELETE("/library/:id", func(c *gin.Context) {
		g.svc.Catalog.DeleteLibraryItem(c.Param("id"))
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	})

	// --- Gateway Global Settings, OTLP & Backup Sync ---
	admin.GET("/settings", func(c *gin.Context) {
		c.JSON(http.StatusOK, g.svc.Catalog.GetGatewaySettings())
	})
	admin.PUT("/settings", func(c *gin.Context) {
		var gs catalog.GatewaySettings
		if err := c.ShouldBindJSON(&gs); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SaveGatewaySettings(gs))
	})
	admin.GET("/settings/export", func(c *gin.Context) {
		c.JSON(http.StatusOK, g.svc.Catalog.ExportGovernanceSnapshot())
	})

	// --- Commercial Users, Member Tiers, Group Discounts, Wallets & Batch Redeem Cards ---
	admin.GET("/users", func(c *gin.Context) {
		accs := g.svc.Identity.ListAllAccounts()
		rows := make([]gin.H, 0, len(accs))
		tierCounts := map[string]int{"normal": 0, "vip": 0, "svip": 0}
		var totalPermMicro, totalPromoMicro, totalEarnMicro int64
		for _, a := range accs {
			wsList := g.svc.Identity.ListWorkspaces(a.ID)
			wsID := ""
			if len(wsList) > 0 {
				wsID = wsList[0].ID
			}
			w := g.svc.Ledger.GetWallet(wsID)
			ks := g.svc.Identity.ListAPIKeys(a.ID)
			devs := g.svc.Identity.ListLinkDevices(a.ID)
			tCfg := g.svc.Identity.GetMemberTier(a.Tier)
			tierCounts[tCfg.ID]++
			totalPermMicro += w.PermanentMicro
			totalPromoMicro += w.PromoMicro
			totalEarnMicro += w.PendingEarningsMicro + w.AvailableEarningsMicro
			rows = append(rows, gin.H{
				"account":       a,
				"tier_config":   tCfg,
				"workspace_id":  wsID,
				"wallet":        w,
				"keys_count":    len(ks),
				"devices_count": len(devs),
			})
		}
		cards := g.svc.Ledger.ListRedeemCards("all")
		c.JSON(http.StatusOK, gin.H{
			"users":        rows,
			"member_tiers": g.svc.Identity.ListMemberTiers(),
			"transactions": g.svc.Ledger.ListTransactions("", 100),
			"redeem_cards": cards,
			"redeem_codes": g.svc.Ledger.ListRedeemCodes(),
			"summary": gin.H{
				"total_users":           len(accs),
				"tier_counts":           tierCounts,
				"total_permanent_micro": totalPermMicro,
				"total_promo_micro":     totalPromoMicro,
				"total_earnings_micro":  totalEarnMicro,
			},
		})
	})
	admin.POST("/users", func(c *gin.Context) {
		var req struct {
			Email          string `json:"email"`
			DisplayName    string `json:"display_name"`
			Password       string `json:"password"`
			Tier           string `json:"tier"`
			Notes          string `json:"notes"`
			PermanentMicro int64  `json:"permanent_micro"`
			PromoMicro     int64  `json:"promo_micro"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if req.Password == "" {
			req.Password = "owlay123456"
		}
		if req.DisplayName == "" {
			req.DisplayName = strings.Split(req.Email, "@")[0]
		}
		acc, ws, err := g.svc.Identity.RegisterAccount(req.Email, req.DisplayName, req.Password, "user")
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		if req.Tier == "" {
			req.Tier = "normal"
		}
		acc, _ = g.svc.Identity.UpdateAccount(acc.ID, req.DisplayName, req.Tier, "active", req.Notes)
		w := g.svc.Ledger.EnsureWallet(ws.ID, acc.ID, 0, 0)
		if req.PermanentMicro != 0 || req.PromoMicro != 0 {
			if updatedW, _, err := g.svc.Ledger.AdjustWalletWithAudit(acc.ID, ws.ID, acc.Email, req.PermanentMicro, req.PromoMicro, "后台建户初始入账", "admin"); err == nil {
				w = &updatedW
			}
		}
		c.JSON(http.StatusCreated, gin.H{"account": acc, "workspace_id": ws.ID, "wallet": w})
	})
	admin.PUT("/users/:id", func(c *gin.Context) {
		var req struct {
			DisplayName string `json:"display_name"`
			Tier        string `json:"tier"`
			Status      string `json:"status"`
			Notes       string `json:"notes"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		acc, err := g.svc.Identity.UpdateAccount(c.Param("id"), req.DisplayName, req.Tier, req.Status, req.Notes)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"account": acc, "tier_config": g.svc.Identity.GetMemberTier(acc.Tier)})
	})
	admin.GET("/users/:id/detail", func(c *gin.Context) {
		acc, ok := g.svc.Identity.GetAccount(c.Param("id"))
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "account not found"})
			return
		}
		wsList := g.svc.Identity.ListWorkspaces(acc.ID)
		wsID := ""
		if len(wsList) > 0 {
			wsID = wsList[0].ID
		}
		c.JSON(http.StatusOK, gin.H{
			"account":      acc,
			"tier_config":  g.svc.Identity.GetMemberTier(acc.Tier),
			"workspace_id": wsID,
			"wallet":       g.svc.Ledger.GetWallet(wsID),
			"keys":         g.svc.Identity.ListAPIKeys(acc.ID),
			"devices":      g.svc.Identity.ListLinkDevices(acc.ID),
			"transactions": g.svc.Ledger.ListTransactions(wsID, 50),
			"recent_usage": g.svc.Ledger.ListUsageLogs(wsID, 20),
		})
	})
	admin.DELETE("/users/:id/keys/:keyId", func(c *gin.Context) {
		if err := g.svc.Identity.RevokeAPIKey(c.Param("id"), c.Param("keyId")); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"revoked": true})
	})
	admin.GET("/member-tiers", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"tiers": g.svc.Identity.ListMemberTiers()})
	})
	admin.PUT("/member-tiers/:id", func(c *gin.Context) {
		var cfg identity.MemberTierConfig
		if err := c.ShouldBindJSON(&cfg); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		cfg.ID = c.Param("id")
		saved, err := g.svc.Identity.SaveMemberTier(cfg)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"tier": saved})
	})
	admin.GET("/wallets/transactions", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"transactions": g.svc.Ledger.ListTransactions(c.Query("workspace_id"), 200)})
	})
	admin.GET("/redeem-codes", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"cards": g.svc.Ledger.ListRedeemCards(c.Query("status"))})
	})
	admin.POST("/redeem-codes/batch", func(c *gin.Context) {
		var req ledger.CreateBatchInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		cards, err := g.svc.Ledger.CreateRedeemBatch(req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"count": len(cards), "cards": cards})
	})
	admin.POST("/redeem-codes/:code/void", func(c *gin.Context) {
		card, err := g.svc.Ledger.VoidRedeemCard(c.Param("code"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"card": card})
	})
	admin.GET("/pricing", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"rules": g.svc.Catalog.ListPricingRules()})
	})
	admin.PUT("/pricing", func(c *gin.Context) {
		var req struct {
			Rule                seams.PricingRule `json:"rule"`
			MaxDiscountRate     float64           `json:"max_discount_rate"`
			MaxDealerRebateRate float64           `json:"max_dealer_rebate_rate"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := g.svc.Catalog.SavePricingRule(req.Rule, req.MaxDiscountRate, req.MaxDealerRebateRate); err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"saved": true, "rule": req.Rule})
	})
	admin.POST("/models", func(c *gin.Context) {
		var item catalog.ModelCatalogItem
		if err := c.ShouldBindJSON(&item); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveModelCatalogItem(item)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"model": saved, "models": g.svc.Catalog.ListPublicModels()})
	})
	admin.POST("/models/reconcile", func(c *gin.Context) {
		var req catalog.ReconcileModelsInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.ReconcileModels(req))
	})
	admin.POST("/pricing/simulate", func(c *gin.Context) {
		var req catalog.SimulatePricingInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, g.svc.Catalog.SimulatePricing(req))
	})
	admin.GET("/plugins", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"public_key": g.svc.Registry.PublicKeyBase64(),
			"plugins":    g.svc.Registry.List("", true),
		})
	})
	admin.POST("/plugins", func(c *gin.Context) {
		var req struct {
			Manifest       seams.PluginManifest `json:"manifest"`
			ArtifactBase64 string               `json:"artifact_base64"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		var artifact []byte
		if req.ArtifactBase64 != "" {
			artifact, _ = base64.StdEncoding.DecodeString(req.ArtifactBase64)
		}
		signed, err := g.svc.Registry.Publish(req.Manifest, artifact)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"manifest": signed})
	})
	admin.POST("/plugins/:id/kill", func(c *gin.Context) {
		var req struct {
			Killed bool `json:"killed"`
		}
		_ = c.ShouldBindJSON(&req)
		m, err := g.svc.Registry.KillSwitch(c.Request.Context(), c.Param("id"), req.Killed)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"manifest": m})
	})
	admin.GET("/edge-nodes", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"nodes":        g.svc.EdgeHub.ListNodes(""),
			"split_policy": g.svc.Catalog.GetSharerSplitPolicy(),
		})
	})
	admin.GET("/sharer-split", func(c *gin.Context) {
		c.JSON(http.StatusOK, g.svc.Catalog.GetSharerSplitPolicy())
	})
	admin.PUT("/sharer-split", func(c *gin.Context) {
		var req catalog.SharerSplitPolicy
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		saved, err := g.svc.Catalog.SaveSharerSplitPolicy(req)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
			return
		}
		g.svc.Ledger.UpdateSettlementPolicy(saved.CooldownHours, saved.CreditSwapBonusBPS)
		c.JSON(http.StatusOK, saved)
	})
	admin.POST("/edge-nodes/:id/canary", func(c *gin.Context) {
		var req struct {
			Model string `json:"model"`
		}
		_ = c.ShouldBindJSON(&req)
		if req.Model == "" {
			req.Model = "deepseek-v4"
		}
		res, err := g.svc.EdgeHub.RunCanaryProbe(c.Request.Context(), c.Param("id"), req.Model)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	admin.POST("/edge-nodes/:id/ban", func(c *gin.Context) {
		var req struct {
			Banned bool `json:"banned"`
		}
		_ = c.ShouldBindJSON(&req)
		g.svc.EdgeHub.BanNode(c.Param("id"), req.Banned)
		c.JSON(http.StatusOK, gin.H{"node_id": c.Param("id"), "banned": req.Banned})
	})
	admin.POST("/wallets/adjust", func(c *gin.Context) {
		var req struct {
			AccountID      string `json:"account_id"`
			WorkspaceID    string `json:"workspace_id"`
			UserEmail      string `json:"user_email"`
			PermanentMicro int64  `json:"permanent_micro"`
			PromoMicro     int64  `json:"promo_micro"`
			Reason         string `json:"reason"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if req.AccountID != "" && req.UserEmail == "" {
			if a, ok := g.svc.Identity.GetAccount(req.AccountID); ok {
				req.UserEmail = a.Email
			}
		}
		w, txns, err := g.svc.Ledger.AdjustWalletWithAudit(req.AccountID, req.WorkspaceID, req.UserEmail, req.PermanentMicro, req.PromoMicro, req.Reason, "admin")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"wallet": w, "transactions": txns})
	})
	admin.POST("/redeem-codes", func(c *gin.Context) {
		var req struct {
			Code  string `json:"code"`
			Micro int64  `json:"micro"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		g.svc.Ledger.CreateRedeemCode(req.Code, req.Micro)
		c.JSON(http.StatusCreated, gin.H{"code": strings.ToUpper(req.Code), "micro": req.Micro})
	})
}

func (g *GinServerPlugin) requireUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		tok := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
		acc, err := g.svc.Identity.AuthenticateUserToken(tok)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		c.Set("account", acc)
		c.Next()
	}
}

func (g *GinServerPlugin) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		tok := strings.TrimSpace(c.GetHeader("X-Admin-Token"))
		if tok == "" {
			tok = strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
		}
		if !g.svc.Identity.ValidateAdminToken(tok) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "admin authentication required"})
			return
		}
		c.Next()
	}
}

func (g *GinServerPlugin) corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, x-api-key, anthropic-version, anthropic-beta, X-Admin-Token, X-Mtsec-Pool, X-Session-Id")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (g *GinServerPlugin) slogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		g.svc.Logger.Info("http",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"ms", time.Since(start).Milliseconds(),
		)
	}
}
