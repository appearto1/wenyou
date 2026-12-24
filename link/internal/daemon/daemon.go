package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"mtsec/kernel/host"
	"mtsec/kernel/pipeline"
	"mtsec/kernel/seams"
	"mtsec/kernel/tokenizer"
	"mtsec/link/internal/pluginmgr"
	"mtsec/link/internal/sharer"
	"mtsec/link/internal/store"
	"mtsec/plugins/agent"
	"mtsec/plugins/driver"
	"mtsec/plugins/middleware"
	"mtsec/plugins/protocol"
	"mtsec/plugins/router"
)

// Daemon is the headless local gateway core of Client Link, built on the EXACT same microkernel
// and Tier 1 plugins (protocol codecs, 6-strategy router, bidirectional secret masking, agent adapters)
// as the Cloud Relay Station. GUI (MyGo), TUI, and CLI all control this single engine.
type Daemon struct {
	Store              *store.Store
	Telemetry          *store.TelemetryStore
	Plugins            *pluginmgr.Manager
	Sharer             *sharer.Client
	Kernel             *host.Host
	Masking            *middleware.SecretMaskingPlugin
	Engine             *pipeline.Engine
	Adapters           map[string]seams.AgentAdapter
	Logger             *slog.Logger
	HomeDir            string // optional override for testing; defaults to os.UserHomeDir()
	PluginHostURL      string
	PluginHostToken    string
	magpieDriver       *driver.MagpieBridgeDriver
	pluginAuthMu       sync.Mutex
	pluginAuthSessions map[string]*linkPluginAuthMeta
	cloudModelsMu      sync.Mutex
	cloudModelsCache   []cachedCloudModel
	cloudModelsAt      time.Time
	ginEngine          *gin.Engine
	httpSrv            *http.Server
}

func New(dataDir, pluginHostURL, pluginHostToken string, logger *slog.Logger) (*Daemon, error) {
	if logger == nil {
		logger = slog.Default()
	}
	st, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}
	snap := st.Snapshot()

	// Default plugin-host URL so real Magpie plugins work out-of-the-box without manual env vars!
	if strings.TrimSpace(pluginHostURL) == "" {
		if strings.TrimSpace(snap.PluginHostURL) != "" {
			pluginHostURL = snap.PluginHostURL
		} else {
			pluginHostURL = "http://127.0.0.1:9090"
		}
	}

	h := host.NewHost(logger)
	masking := middleware.NewSecretMaskingPlugin(snap.MaskingEnabled, true, snap.MaskingWords)
	nativeDrv := driver.NewNativeHTTPDriver()
	magpieDrv := driver.NewMagpieBridgeDriver(pluginHostURL, pluginHostToken)

	if err := h.Register(
		protocol.NewOpenAIChatPlugin(),
		protocol.NewOpenAIResponsesPlugin(),
		protocol.NewAnthropicPlugin(),
		protocol.NewMediaPlugin(),
		nativeDrv,
		magpieDrv,
		router.NewSmartRouterPlugin(10*time.Minute),
		masking,
		agent.NewBuiltinAgentAdaptersPlugin(),
	); err != nil {
		return nil, err
	}
	if err := h.Start(context.Background()); err != nil {
		return nil, err
	}

	pe := pipeline.NewEngine()
	for _, c := range host.ResolveAll[seams.ProtocolCodec](h.Registry(), protocol.ServiceProtocolCodec) {
		pe.Codecs[c.Protocol()] = c
	}
	driversMap := make(map[string]seams.UpstreamDriver)
	for _, d := range host.ResolveAll[seams.UpstreamDriver](h.Registry(), driver.ServiceUpstreamDriver) {
		pe.Drivers[d.DriverID()] = d
		driversMap[d.DriverID()] = d
	}
	if rp, err := host.Resolve[seams.RoutingPolicy](h.Registry(), router.ServiceRoutingPolicy); err == nil {
		pe.Router = rp
	}
	pe.Hooks = host.ResolveAll[seams.RequestHook](h.Registry(), middleware.ServiceRequestHook)
	pe.SortHooks()

	adapters := make(map[string]seams.AgentAdapter)
	for _, a := range host.ResolveAll[seams.AgentAdapter](h.Registry(), agent.ServiceAgentAdapter) {
		adapters[a.AgentID()] = a
	}

	pm := pluginmgr.NewManager(st)
	sh := sharer.NewClient(st, pm, driversMap, logger)

	d := &Daemon{
		Store:              st,
		Telemetry:          store.OpenTelemetry(st.Dir()),
		Plugins:            pm,
		Sharer:             sh,
		Kernel:             h,
		Masking:            masking,
		Engine:             pe,
		Adapters:           adapters,
		Logger:             logger,
		PluginHostURL:      strings.TrimRight(pluginHostURL, "/"),
		PluginHostToken:    pluginHostToken,
		magpieDriver:       magpieDrv,
		pluginAuthSessions: make(map[string]*linkPluginAuthMeta),
	}
	magpieDrv.OnAuthRefreshed = d.updateRefreshedAccountAuth
	pe.Resolver = d
	pe.OnComplete = d.recordExecution
	d.buildHTTP()
	return d, nil
}

// ResolveTargets implements pipeline.TargetResolver for Link's 3 modes:
// ModeLocal (local plugins only), ModeCloud (cloud relay only), ModeHybrid (local + cloud fallback).
func (d *Daemon) ResolveTargets(_ context.Context, _ seams.Principal, model string, _ seams.PoolTier) ([]seams.UpstreamTarget, seams.RoutingStrategy, seams.PricingRule, error) {
	// Strip any OwlayAI OpenCode provider prefix (e.g. "owlay_workbuddy/deepseek-v4.1-flash" -> "deepseek-v4.1-flash").
	if strings.HasPrefix(model, "owlay_") || strings.HasPrefix(model, "mtsec_link/") {
		if _, after, ok := strings.Cut(model, "/"); ok && after != "" {
			model = after
		}
	}
	st := d.Store.Snapshot()
	strategy := seams.StrategyOrder
	var groupProviders []string
	for _, g := range st.RoutingGroups {
		if g.Name == st.DefaultGroup {
			strategy = g.Strategy
			groupProviders = g.ProviderIDs
			break
		}
	}

	killMap := make(map[string]bool, len(st.CloudKillList))
	for _, k := range st.CloudKillList {
		killMap[k] = true
	}

	var targets []seams.UpstreamTarget
	addCloud := func(priority int) {
		if st.CloudURL == "" || st.LinkToken == "" {
			return
		}
		targets = append(targets, seams.UpstreamTarget{
			ID:             "cloud",
			Name:           "MTSEC Cloud Relay",
			DriverID:       "native_http",
			Tier:           seams.PoolOfficial,
			WireProtocol:   seams.WireOpenAIChat,
			BaseURL:        st.CloudURL,
			APIKey:         st.LinkToken,
			UpstreamModel:  model,
			Priority:       priority,
			Weight:         100,
			QuotaRemaining: 1.0,
			PluginTrust:    seams.TrustBuiltin,
		})
	}

	// Enterprise Compliance Lock forces 100% traffic to Cloud Relay and blocks local untrusted plugins!
	if st.EnterpriseLock || st.Mode == store.ModeCloud {
		if acctTargets := d.buildAccountTargets(st, model, true, false); len(acctTargets) > 0 {
			return acctTargets, seams.StrategyOrder, seams.PricingRule{ModelID: model}, nil
		}
		addCloud(1)
		return targets, seams.StrategyOrder, seams.PricingRule{ModelID: model}, nil
	}

	// Include direct API/Subscription accounts from the unified Multi-Account Auto-Switch pool first.
	if acctAPITargets := d.buildAccountTargets(st, model, false, true); len(acctAPITargets) > 0 {
		targets = append(targets, acctAPITargets...)
	}

	for idx, lp := range st.LocalProviders {
		if !lp.Enabled {
			continue
		}
		if lp.PluginID != "" && killMap[lp.PluginID] {
			continue
		}
		if len(groupProviders) > 0 && !slices.Contains(groupProviders, lp.ID) {
			continue
		}
		if len(lp.Models) > 0 && !slices.Contains(lp.Models, model) && !slices.Contains(lp.Models, "*") {
			continue
		}
		drvID := lp.DriverID
		if drvID == "" {
			drvID = "native_http"
		}
		targets = append(targets, seams.UpstreamTarget{
			ID:             lp.ID,
			Name:           lp.Name,
			DriverID:       drvID,
			Tier:           seams.PoolOfficial,
			WireProtocol:   lp.WireProtocol,
			BaseURL:        lp.BaseURL,
			APIKey:         lp.APIKey,
			UpstreamModel:  model,
			Priority:       lp.Priority + idx,
			Weight:         100,
			QuotaRemaining: lp.QuotaRemaining,
			QuotaResetAt:   lp.QuotaResetAt,
			PaceInterval:   time.Duration(lp.PaceMillis) * time.Millisecond,
			PluginID:       lp.PluginID,
			PluginTrust:    lp.PluginTrust,
		})
	}

	// Smart Local Alias Fallback: when an official client (such as Claude Desktop / Claude Code testing
	// `claude-opus-5-6` / `claude-sonnet-*` / `claude-haiku-*`, or Codex probing an alias) requests a model
	// not directly present by exact ID, automatically route it to the best allowed model in active local/Magpie accounts!
	if len(targets) == 0 {
		if aliasTargets := d.buildAliasFallbackTargets(st, model); len(aliasTargets) > 0 {
			targets = append(targets, aliasTargets...)
		}
	}

	if st.Mode == store.ModeHybrid && (len(groupProviders) == 0 || slices.Contains(groupProviders, "cloud")) {
		if cloudAccts := d.buildAccountTargets(st, model, true, false); len(cloudAccts) > 0 {
			for i := range cloudAccts {
				cloudAccts[i].Priority += 500
			}
			targets = append(targets, cloudAccts...)
		} else {
			addCloud(999) // Natural fallback when local quotas exhaust or hit 429!
		}
	}

	return targets, strategy, seams.PricingRule{ModelID: model}, nil
}

// CloudLogin authenticates with the Cloud Relay Station and stores the revocable Link device token.
func (d *Daemon) CloudLogin(ctx context.Context, cloudURL, email, password, deviceName string) (map[string]any, error) {
	if cloudURL == "" {
		cloudURL = d.Store.Snapshot().CloudURL
	}
	if deviceName == "" {
		deviceName, _ = os.Hostname()
	}
	body, _ := json.Marshal(map[string]any{
		"email":        email,
		"password":     password,
		"device_name":  deviceName,
		"platform":     runtime.GOOS + "/" + runtime.GOARCH,
		"link_version": "1.0.0",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cloudURL, "/")+"/api/v1/auth/link/login", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("cloud login failed (%d): %s", resp.StatusCode, string(raw))
	}
	var out struct {
		LinkToken string `json:"link_token"`
		Device    struct {
			ID                string `json:"id"`
			ActiveWorkspaceID string `json:"active_workspace_id"`
		} `json:"device"`
		Account struct {
			Email string `json:"email"`
		} `json:"account"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	err = d.Store.Update(func(s *store.State) error {
		s.CloudURL = strings.TrimRight(cloudURL, "/")
		s.LinkToken = out.LinkToken
		s.DeviceID = out.Device.ID
		s.AccountEmail = out.Account.Email
		s.ActiveWorkspaceID = out.Device.ActiveWorkspaceID
		return nil
	})
	if err != nil {
		return nil, err
	}
	_, _ = d.Plugins.FetchCloudCatalog(ctx)
	return map[string]any{
		"device_id":    out.Device.ID,
		"account":      out.Account.Email,
		"workspace_id": out.Device.ActiveWorkspaceID,
	}, nil
}

// SyncCloud fetches live workspace policy, balances, models, and signed plugin registry kill-list.
func (d *Daemon) SyncCloud(ctx context.Context) (map[string]any, error) {
	st := d.Store.Snapshot()
	if st.LinkToken == "" {
		return nil, errors.New("not logged into cloud account")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(st.CloudURL, "/")+"/api/v1/link/sync", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+st.LinkToken)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cloud sync failed (%d)", resp.StatusCode)
	}
	var data map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	if ws, ok := data["active_workspace"].(map[string]any); ok {
		lock, _ := ws["enterprise_lock"].(bool)
		wsID, _ := ws["id"].(string)
		_ = d.Store.Update(func(s *store.State) error {
			s.ActiveWorkspaceID = wsID
			s.EnterpriseLock = lock
			if lock {
				s.MaskingEnabled = true
				d.Masking.SetEnabled(true, s.MaskingWords)
			}
			return nil
		})
	}
	return data, nil
}

func (d *Daemon) Router() *gin.Engine { return d.ginEngine }

func (d *Daemon) ListenAndServe(addr string) error {
	if addr == "" {
		addr = d.Store.Snapshot().ListenAddr
	}
	d.httpSrv = &http.Server{
		Addr:              addr,
		Handler:           d.ginEngine,
		ReadHeaderTimeout: 15 * time.Second,
		WriteTimeout:      0,
	}
	d.Logger.Info("MTSEC Link daemon listening", "addr", addr)
	return d.httpSrv.ListenAndServe()
}

func (d *Daemon) Shutdown(ctx context.Context) error {
	_ = d.Sharer.StopGracefully(5 * time.Second)
	if d.httpSrv != nil {
		_ = d.httpSrv.Shutdown(ctx)
	}
	return d.Kernel.Stop(ctx)
}

func (d *Daemon) buildHTTP() {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, x-api-key, anthropic-version, anthropic-beta")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	// Magpie-compatible health & quota endpoints
	r.GET("/api/hello", func(c *gin.Context) {
		st := d.Store.Snapshot()
		c.JSON(http.StatusOK, gin.H{
			"app":             "mtsec-link",
			"version":         "1.0.0",
			"mode":            st.Mode,
			"enterprise_lock": st.EnterpriseLock,
			"dev_debug_mode":  st.DevDebugMode,
			"sharing":         d.Sharer.Status(),
		})
	})
	r.GET("/v1/link/quotas", func(c *gin.Context) {
		st := d.Store.Snapshot()
		c.JSON(http.StatusOK, gin.H{
			"mode":      st.Mode,
			"providers": st.LocalProviders,
		})
	})

	// Mount all Tier 1 ProtocolCodec routes directly on localhost (Claude Code / Codex / DSH / OpenCode talk here!)
	mounted := make(map[string]bool)
	for _, codec := range d.Engine.Codecs {
		cCodec := codec
		for _, rb := range cCodec.Routes() {
			key := rb.Method + " " + rb.Path
			if mounted[key] {
				continue
			}
			mounted[key] = true
			if rb.Kind == "count_tokens" {
				r.Handle(rb.Method, rb.Path, func(c *gin.Context) {
					body, _ := io.ReadAll(io.LimitReader(c.Request.Body, 8*1024*1024))
					c.JSON(http.StatusOK, gin.H{"input_tokens": max(int64(1), tokenizer.EstimateTokens(body))})
				})
				continue
			}
			if rb.Kind == "models" {
				r.Handle(rb.Method, rb.Path, func(c *gin.Context) {
					groups := d.GroupedModels(c.Request.Context())
					seen := map[string]bool{}
					items := make([]gin.H, 0, 32)
					for _, g := range groups {
						for _, m := range g.Models {
							if seen[m.ID] {
								continue
							}
							seen[m.ID] = true
							items = append(items, gin.H{
								"id":           m.ID,
								"object":       "model",
								"owned_by":     g.Name,
								"group":        g.Name,
								"group_id":     g.ID,
								"display_name": m.Name,
								"free":         m.Free,
							})
						}
					}
					c.JSON(http.StatusOK, gin.H{"object": "list", "data": items})
				})
				continue
			}
			r.Handle(rb.Method, rb.Path, func(c *gin.Context) {
				body, _ := io.ReadAll(io.LimitReader(c.Request.Body, 32*1024*1024))
				st := d.Store.Snapshot()
				_ = d.Engine.Execute(c.Request.Context(), c.Writer, pipeline.ExecuteInput{
					Principal: seams.Principal{
						AccountID:          st.AccountEmail,
						WorkspaceID:        st.ActiveWorkspaceID,
						AuthSource:         "local",
						AllowedTier:        seams.PoolOfficial,
						EnterpriseLock:     st.EnterpriseLock,
						AllowCommunityPool: !st.EnterpriseLock,
					},
					IngressProto: cCodec.Protocol(),
					Method:       c.Request.Method,
					Path:         c.Request.URL.Path,
					ClientIP:     c.ClientIP(),
					Headers:      c.Request.Header,
					Body:         body,
				})
			})
		}
	}

	// Local Control API (consumed by link-gui / link-tui / link-cli)
	local := r.Group("/api/local")
	local.GET("/state", func(c *gin.Context) {
		home, _ := os.UserHomeDir()
		var agents []seams.AgentWiringStatus
		for _, a := range d.Adapters {
			agents = append(agents, a.Detect(home))
		}
		c.JSON(http.StatusOK, gin.H{
			"state":   d.Store.Snapshot(),
			"agents":  agents,
			"sharing": d.Sharer.Status(),
		})
	})
	local.PUT("/settings", func(c *gin.Context) {
		var req struct {
			Mode           *store.LinkMode `json:"mode"`
			CloudURL       *string         `json:"cloud_url"`
			DevDebugMode   *bool           `json:"dev_debug_mode"`
			MaskingEnabled *bool           `json:"masking_enabled"`
			MaskingWords   []string        `json:"masking_words"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		err := d.Store.Update(func(s *store.State) error {
			if req.Mode != nil {
				s.Mode = *req.Mode
			}
			if req.CloudURL != nil {
				s.CloudURL = strings.TrimRight(*req.CloudURL, "/")
			}
			if req.DevDebugMode != nil {
				if *req.DevDebugMode && s.EnterpriseLock {
					return errors.New("cannot enable developer debug mode under enterprise lock")
				}
				s.DevDebugMode = *req.DevDebugMode
			}
			if req.MaskingEnabled != nil {
				if !*req.MaskingEnabled && s.EnterpriseLock {
					return errors.New("enterprise compliance lock requires secret masking enabled")
				}
				s.MaskingEnabled = *req.MaskingEnabled
			}
			if req.MaskingWords != nil {
				s.MaskingWords = req.MaskingWords
			}
			d.Masking.SetEnabled(s.MaskingEnabled, s.MaskingWords)
			return nil
		})
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"state": d.Store.Snapshot()})
	})
	local.POST("/cloud/login", func(c *gin.Context) {
		var req struct {
			CloudURL   string `json:"cloud_url"`
			Email      string `json:"email"`
			Password   string `json:"password"`
			DeviceName string `json:"device_name"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		res, err := d.CloudLogin(c.Request.Context(), req.CloudURL, req.Email, req.Password, req.DeviceName)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	local.GET("/cloud/sync", func(c *gin.Context) {
		data, err := d.SyncCloud(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, data)
	})
	local.POST("/providers", func(c *gin.Context) {
		var lp store.LocalProvider
		if err := c.ShouldBindJSON(&lp); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if lp.PluginTrust == "" {
			lp.PluginTrust = seams.TrustCloudSigned
		}
		if lp.QuotaRemaining <= 0 {
			lp.QuotaRemaining = 1.0
		}
		err := d.Store.Update(func(s *store.State) error {
			for i := range s.LocalProviders {
				if s.LocalProviders[i].ID == lp.ID {
					s.LocalProviders[i] = lp
					return nil
				}
			}
			s.LocalProviders = append(s.LocalProviders, lp)
			return nil
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"provider": lp})
	})
	local.DELETE("/providers/:id", func(c *gin.Context) {
		pid := c.Param("id")
		_ = d.Store.Update(func(s *store.State) error {
			next := make([]store.LocalProvider, 0, len(s.LocalProviders))
			for _, lp := range s.LocalProviders {
				if lp.ID != pid {
					next = append(next, lp)
				}
			}
			s.LocalProviders = next
			return nil
		})
		c.JSON(http.StatusOK, gin.H{"deleted": pid})
	})
	local.POST("/groups", func(c *gin.Context) {
		var grp store.RoutingGroup
		if err := c.ShouldBindJSON(&grp); err != nil || strings.TrimSpace(grp.Name) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "group name required"})
			return
		}
		if grp.Strategy == "" {
			grp.Strategy = seams.StrategyOrder
		}
		_ = d.Store.Update(func(s *store.State) error {
			for i := range s.RoutingGroups {
				if s.RoutingGroups[i].Name == grp.Name {
					s.RoutingGroups[i] = grp
					return nil
				}
			}
			s.RoutingGroups = append(s.RoutingGroups, grp)
			return nil
		})
		c.JSON(http.StatusOK, gin.H{"group": grp, "state": d.Store.Snapshot()})
	})
	local.DELETE("/groups/:name", func(c *gin.Context) {
		name := c.Param("name")
		_ = d.Store.Update(func(s *store.State) error {
			next := make([]store.RoutingGroup, 0, len(s.RoutingGroups))
			for _, g := range s.RoutingGroups {
				if g.Name != name {
					next = append(next, g)
				}
			}
			s.RoutingGroups = next
			return nil
		})
		c.JSON(http.StatusOK, gin.H{"deleted": name})
	})
	local.POST("/profiles", func(c *gin.Context) {
		var prof store.Profile
		if err := c.ShouldBindJSON(&prof); err != nil || strings.TrimSpace(prof.Name) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "profile name required"})
			return
		}
		_ = d.Store.Update(func(s *store.State) error {
			if s.Profiles == nil {
				s.Profiles = make(map[string]store.Profile)
			}
			s.Profiles[prof.Name] = prof
			return nil
		})
		c.JSON(http.StatusOK, gin.H{"profile": prof})
	})
	local.POST("/profiles/:name/use", func(c *gin.Context) {
		name := c.Param("name")
		err := d.Store.Update(func(s *store.State) error {
			prof, ok := s.Profiles[name]
			if !ok {
				return errors.New("profile not found")
			}
			if prof.Mode != "" {
				s.Mode = prof.Mode
			}
			if prof.DefaultGroup != "" {
				s.DefaultGroup = prof.DefaultGroup
			}
			s.MaskingEnabled = prof.MaskingEnable || s.EnterpriseLock
			d.Masking.SetEnabled(s.MaskingEnabled, s.MaskingWords)
			return nil
		})
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"applied": name, "state": d.Store.Snapshot()})
	})
	local.DELETE("/profiles/:name", func(c *gin.Context) {
		name := c.Param("name")
		_ = d.Store.Update(func(s *store.State) error {
			delete(s.Profiles, name)
			return nil
		})
		c.JSON(http.StatusOK, gin.H{"deleted": name})
	})
	local.GET("/plugins/cloud-catalog", func(c *gin.Context) {
		cat, err := d.Plugins.FetchCloudCatalog(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, cat)
	})
	local.POST("/plugins/install", func(c *gin.Context) {
		var req struct {
			PluginID string `json:"plugin_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		m, err := d.Plugins.InstallFromCloud(c.Request.Context(), req.PluginID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"installed": m})
	})
	local.POST("/plugins/dev-install", func(c *gin.Context) {
		var req struct {
			ID       string   `json:"id"`
			Name     string   `json:"name"`
			FilePath string   `json:"file_path"`
			Models   []string `json:"models"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		m, err := d.Plugins.InstallLocalDev(req.ID, req.Name, req.FilePath, req.Models)
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"installed": m})
	})
	local.GET("/models", func(c *gin.Context) {
		groups := d.GroupedModels(c.Request.Context())
		total := 0
		for _, g := range groups {
			total += len(g.Models)
		}
		c.JSON(http.StatusOK, gin.H{
			"groups":                groups,
			"total":                 total,
			"agent_export_grouping": d.Store.Snapshot().AgentExportGrouping,
		})
	})
	local.GET("/models/aggregated", func(c *gin.Context) {
		fams := d.FamilyAggregatedModels(c.Request.Context())
		total := 0
		for _, f := range fams {
			total += len(f.Models)
		}
		c.JSON(http.StatusOK, gin.H{
			"families":              fams,
			"total":                 total,
			"agent_export_grouping": d.Store.Snapshot().AgentExportGrouping,
		})
	})
	local.PUT("/models/export-grouping", func(c *gin.Context) {
		var req struct {
			Mode string `json:"mode"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := d.SetAgentExportGrouping(req.Mode); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"agent_export_grouping": d.Store.Snapshot().AgentExportGrouping})
	})
	local.GET("/plugins/:id/config", func(c *gin.Context) {
		pid := c.Param("id")
		c.JSON(http.StatusOK, gin.H{
			"plugin_id": pid,
			"config":    d.GetPluginConfig(pid),
		})
	})
	local.PUT("/plugins/:id/config", func(c *gin.Context) {
		pid := c.Param("id")
		var cfg store.PluginConfig
		if err := c.ShouldBindJSON(&cfg); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := d.SavePluginConfig(c.Request.Context(), pid, cfg); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"plugin_id": pid, "config": d.GetPluginConfig(pid)})
	})
	local.POST("/plugins/:id/refresh-models", func(c *gin.Context) {
		pid := c.Param("id")
		models, err := d.RefreshPluginModels(c.Request.Context(), pid)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"plugin_id": pid, "models": models})
	})
	local.POST("/plugins/:id/test-model", func(c *gin.Context) {
		pid := c.Param("id")
		var req struct {
			Model string `json:"model"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, d.TestPluginModel(c.Request.Context(), pid, req.Model))
	})
	local.POST("/plugins/:id/import-account", func(c *gin.Context) {
		pid := c.Param("id")
		var req struct {
			SubProvider string `json:"sub_provider"`
			FilePath    string `json:"file_path"`
			Alias       string `json:"alias"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slot, err := d.ImportPluginAccountFromFile(c.Request.Context(), pid, req.SubProvider, req.FilePath, req.Alias)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"account": slot})
	})
	local.GET("/client-profiles", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"profiles": d.Store.Snapshot().ClientProfiles})
	})
	local.POST("/client-profiles", func(c *gin.Context) {
		var req struct {
			ClientType string `json:"client_type"`
			Name       string `json:"name"`
			Note       string `json:"note"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		prof, err := d.CreateClientProfile(req.ClientType, req.Name, req.Note)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"profile": prof})
	})
	local.DELETE("/client-profiles/:id", func(c *gin.Context) {
		id := c.Param("id")
		_ = d.DeleteClientProfile(id)
		c.JSON(http.StatusOK, gin.H{"deleted": id})
	})
	local.POST("/agents/:id/wire", func(c *gin.Context) {
		var req struct {
			Model string `json:"model"`
		}
		_ = c.ShouldBindJSON(&req)
		st, err := d.WireAgentWithModels(c.Request.Context(), c.Param("id"), req.Model)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				c.JSON(http.StatusNotFound, gin.H{"error": "unknown agent adapter"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": st})
	})
	local.POST("/agents/sync-models", func(c *gin.Context) {
		n := d.SyncWiredAgents(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"synced": n})
	})
	local.POST("/agents/:id/disconnect", func(c *gin.Context) {
		st, err := d.DisconnectAgent(c.Request.Context(), c.Param("id"))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				c.JSON(http.StatusNotFound, gin.H{"error": "unknown agent adapter"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": st})
	})
	local.POST("/agents/restore-all", func(c *gin.Context) {
		n, err := d.DisconnectAllAgents(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"restored": n, "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"restored": n})
	})
	local.POST("/share/start", func(c *gin.Context) {
		var req struct {
			MaxConcurrency int      `json:"max_concurrency"`
			HourlyTokenCap int64    `json:"hourly_token_cap"`
			PaceMillis     int64    `json:"pace_millis"`
			ProviderIDs    []string `json:"provider_ids"`
		}
		_ = c.ShouldBindJSON(&req)
		_ = d.Store.Update(func(s *store.State) error {
			if req.MaxConcurrency > 0 {
				s.Share.MaxConcurrency = req.MaxConcurrency
			}
			if req.HourlyTokenCap > 0 {
				s.Share.HourlyTokenCap = req.HourlyTokenCap
			}
			if req.PaceMillis >= 0 {
				s.Share.PaceMillis = req.PaceMillis
			}
			if req.ProviderIDs != nil {
				s.Share.SharedProviderIDs = req.ProviderIDs
			}
			return nil
		})
		if err := d.Sharer.Start(c.Request.Context()); err != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"sharing": d.Sharer.Status()})
	})
	local.POST("/share/stop", func(c *gin.Context) {
		_ = d.Sharer.StopGracefully(5 * time.Second)
		c.JSON(http.StatusOK, gin.H{"sharing": d.Sharer.Status()})
	})
	local.GET("/telemetry", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"summary": d.Telemetry.Summary(),
			"records": d.Telemetry.List(),
		})
	})
	local.DELETE("/telemetry", func(c *gin.Context) {
		d.Telemetry.Clear()
		c.JSON(http.StatusOK, gin.H{"cleared": true})
	})
	local.GET("/accounts", func(c *gin.Context) {
		st := d.Store.Snapshot()
		c.JSON(http.StatusOK, gin.H{
			"summary":        d.AccountPoolSummary(),
			"accounts":       st.Accounts,
			"auto_switch":    st.AutoSwitch,
			"switch_history": st.SwitchHistory,
		})
	})
	local.POST("/accounts/refresh", func(c *gin.Context) {
		n, err := d.RefreshAllAccountQuotas(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusPartialContent, gin.H{"updated": n, "error": err.Error(), "summary": d.AccountPoolSummary()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"updated": n, "summary": d.AccountPoolSummary()})
	})
	// Local Magpie Plugin Ecosystem endpoints (Cloud-managed library + real plugin-host login/quota)
	local.GET("/magpie/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, d.CheckPluginHostHealth(c.Request.Context()))
	})
	local.GET("/magpie/marketplace", func(c *gin.Context) {
		res, err := d.FetchCloudMagpieMarketplace(c.Request.Context(), c.Query("refresh") == "1")
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	local.POST("/magpie/install", func(c *gin.Context) {
		var item CloudMarketplaceItem
		if err := c.ShouldBindJSON(&item); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		m, inspected, err := d.InstallCloudMagpiePlugin(c.Request.Context(), item)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"installed": m, "inspect": inspected})
	})
	local.POST("/magpie/inspect", func(c *gin.Context) {
		var req struct {
			PluginID string `json:"plugin_id"`
			Force    bool   `json:"force"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		res, err := d.InspectInstalledPlugin(c.Request.Context(), req.PluginID, req.Force)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	local.POST("/magpie/auth/start", func(c *gin.Context) {
		var req MagpieAuthStartInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		res, err := d.StartPluginAccountAuth(c.Request.Context(), req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	local.GET("/magpie/auth/poll", func(c *gin.Context) {
		res, err := d.PollPluginAccountAuth(c.Request.Context(), c.Query("session_id"))
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
	local.POST("/magpie/auth/submit-code", func(c *gin.Context) {
		var req struct {
			SessionID string `json:"session_id"`
			Code      string `json:"code"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		res, err := d.SubmitPluginAccountAuthCode(c.Request.Context(), req.SessionID, req.Code)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})

	d.ginEngine = r
}
