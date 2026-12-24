package driver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

// MagpieCoreConfig governs OwlayAI's Built-In Embedded Official Magpie Core Engine.
// Magpie runs embedded inside OwlayAI (isolated data/magpie-core/home directory, internal loopback port)
// and can be upgraded independently with 1-click SHA-256 verified blue-green swaps from usemagpie.ai/api/latest.
type MagpieCoreConfig struct {
	Mode           string `json:"mode"` // "embedded" (default) | "external"
	EndpointURL    string `json:"endpoint_url"`
	ManagedPort    int    `json:"managed_port"`
	BinaryPath     string `json:"binary_path"`
	DataDir        string `json:"data_dir"`
	GatewayKey     string `json:"gateway_key,omitempty"`
	ReleaseFeedURL string `json:"release_feed_url"`
	ReleaseRepo    string `json:"release_repo"`
	DownloadMirror string `json:"download_mirror,omitempty"`
	AutoSyncModels bool   `json:"auto_sync_models"`
}

// EmbeddedMagpiePluginSummary describes a real plugin loaded inside the Embedded Official Magpie Core.
type EmbeddedMagpiePluginSummary struct {
	Spec     string   `json:"spec"`
	Provides []string `json:"provides"`
	Files    int      `json:"files"`
}

// EmbeddedMagpieProviderSummary describes a provider discovered by the Embedded Official Magpie Core.
type EmbeddedMagpieProviderSummary struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	API         string   `json:"api"`
	SignedIn    bool     `json:"signed_in"`
	ModelsCount int      `json:"models_count"`
	Models      []string `json:"models"`
}

// MagpieCoreStatus reports live health, version, process PID, Bun sandbox readiness, loaded plugins,
// rollback availability, and live discovered models of the Embedded Official Magpie Core.
type MagpieCoreStatus struct {
	Config            MagpieCoreConfig                `json:"config"`
	Healthy           bool                            `json:"healthy"`
	Running           bool                            `json:"running"`
	ManagedPID        int                             `json:"managed_pid,omitempty"`
	InstalledVersion  string                          `json:"installed_version"`
	BinaryExists      bool                            `json:"binary_exists"`
	BunReady          bool                            `json:"bun_ready"`
	CanRollback       bool                            `json:"can_rollback"`
	LatestVersion     string                          `json:"latest_version,omitempty"`
	LatestReleaseURL  string                          `json:"latest_release_url,omitempty"`
	LatestAssetName   string                          `json:"latest_asset_name,omitempty"`
	LatestSHA256      string                          `json:"latest_sha256,omitempty"`
	LatestNotes       string                          `json:"latest_notes,omitempty"`
	LatencyMS         int64                           `json:"latency_ms"`
	ModelsCount       int                             `json:"models_count"`
	Models            []string                        `json:"models"`
	EmbeddedPlugins   []EmbeddedMagpiePluginSummary   `json:"embedded_plugins"`
	EmbeddedProviders []EmbeddedMagpieProviderSummary `json:"embedded_providers"`
	LastError         string                          `json:"last_error,omitempty"`
	CheckedAt         time.Time                       `json:"checked_at"`
}

// MagpieCorePlugin is OwlayAI's Tier 1 Embedded Core Engine & UpstreamDriver plugin.
// It embeds official yetone/magpie directly as OwlayAI's internal execution core (auto-started on boot,
// completely isolated inside data/magpie-core/home, zero external setup required) while keeping Magpie
// 100% independently upgradeable via SHA-256 verified blue-green binary upgrades and instant rollback.
type MagpieCorePlugin struct {
	mu           sync.RWMutex
	cfg          MagpieCoreConfig
	cmd          *exec.Cmd
	stopping     bool
	lastVersion  string
	latestVer    string
	latestURL    string
	latestAsset  string
	latestSHA256 string
	latestNotes  string
	lastModels   []string
	modelSet     map[string]bool
	lastHealthy  bool
	lastErr      string
	client       *http.Client
	onConfigSave func(MagpieCoreConfig)
}

func DefaultMagpieCoreConfig() MagpieCoreConfig {
	binName := "magpie"
	if runtime.GOOS == "windows" {
		binName = "magpie.exe"
	}
	return MagpieCoreConfig{
		Mode:           "embedded",
		EndpointURL:    "http://127.0.0.1:3426",
		ManagedPort:    3426,
		BinaryPath:     filepath.Join("data", "magpie-core", binName),
		DataDir:        filepath.Join("data", "magpie-core", "home"),
		ReleaseFeedURL: "https://usemagpie.ai/api/latest",
		ReleaseRepo:    "yetone/magpie-releases",
		AutoSyncModels: true,
	}
}

func NewMagpieCorePlugin(cfg MagpieCoreConfig) *MagpieCorePlugin {
	def := DefaultMagpieCoreConfig()
	if cfg.Mode == "" || cfg.Mode == "managed" || cfg.Mode == "runtime_only" {
		cfg.Mode = "embedded"
	}
	if cfg.ManagedPort <= 0 {
		cfg.ManagedPort = def.ManagedPort
	}
	if cfg.Mode == "embedded" {
		cfg.EndpointURL = fmt.Sprintf("http://127.0.0.1:%d", cfg.ManagedPort)
	} else if cfg.EndpointURL == "" {
		cfg.EndpointURL = def.EndpointURL
	}
	if cfg.BinaryPath == "" {
		cfg.BinaryPath = def.BinaryPath
	}
	if cfg.DataDir == "" {
		cfg.DataDir = def.DataDir
	}
	if cfg.ReleaseFeedURL == "" {
		cfg.ReleaseFeedURL = def.ReleaseFeedURL
	}
	if cfg.ReleaseRepo == "" {
		cfg.ReleaseRepo = def.ReleaseRepo
	}
	return &MagpieCorePlugin{
		cfg:        cfg,
		lastModels: make([]string, 0),
		modelSet:   make(map[string]bool),
		client:     &http.Client{Timeout: 0}, // Never cut off long SSE streams
	}
}

func (m *MagpieCorePlugin) ID() string               { return "engine-magpie-core" }
func (m *MagpieCorePlugin) Kind() host.PluginKind    { return host.KindCore }
func (m *MagpieCorePlugin) Requires() []host.ServiceID { return nil }
func (m *MagpieCorePlugin) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceUpstreamDriver, seams.UpstreamDriver(m))
	return nil
}

// Start boots the Embedded Official Magpie Core automatically whenever OwlayAI starts.
func (m *MagpieCorePlugin) Start(ctx context.Context) error {
	m.mu.RLock()
	mode := m.cfg.Mode
	binPath := m.cfg.BinaryPath
	m.mu.RUnlock()

	if mode == "embedded" {
		if _, err := os.Stat(binPath); err == nil {
			_ = m.StartManagedProcess()
			// Wait briefly for the embedded Magpie gateway loopback to come online and warm model cache
			go func() {
				for i := 0; i < 12; i++ {
					time.Sleep(500 * time.Millisecond)
					st := m.Probe(context.Background())
					if st.Healthy {
						return
					}
				}
			}()
		}
	}
	return nil
}

func (m *MagpieCorePlugin) Stop(_ context.Context) error {
	m.mu.Lock()
	m.stopping = true
	m.mu.Unlock()
	return m.StopManagedProcess()
}

func (m *MagpieCorePlugin) DriverID() string { return "magpie_core" }

func (m *MagpieCorePlugin) SetOnConfigSave(fn func(MagpieCoreConfig)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onConfigSave = fn
}

func (m *MagpieCorePlugin) GetConfig() MagpieCoreConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

func (m *MagpieCorePlugin) UpdateConfig(next MagpieCoreConfig) MagpieCoreConfig {
	m.mu.Lock()
	if next.Mode != "" {
		if next.Mode == "managed" {
			next.Mode = "embedded"
		}
		m.cfg.Mode = next.Mode
	}
	if next.ManagedPort > 0 {
		m.cfg.ManagedPort = next.ManagedPort
	}
	if m.cfg.Mode == "embedded" {
		m.cfg.EndpointURL = fmt.Sprintf("http://127.0.0.1:%d", m.cfg.ManagedPort)
	} else if next.EndpointURL != "" {
		m.cfg.EndpointURL = strings.TrimRight(strings.TrimSpace(next.EndpointURL), "/")
	}
	if strings.TrimSpace(next.BinaryPath) != "" {
		m.cfg.BinaryPath = strings.TrimSpace(next.BinaryPath)
	}
	if strings.TrimSpace(next.DataDir) != "" {
		m.cfg.DataDir = strings.TrimSpace(next.DataDir)
	}
	m.cfg.GatewayKey = strings.TrimSpace(next.GatewayKey)
	if strings.TrimSpace(next.ReleaseFeedURL) != "" {
		m.cfg.ReleaseFeedURL = strings.TrimSpace(next.ReleaseFeedURL)
	}
	if strings.TrimSpace(next.ReleaseRepo) != "" {
		m.cfg.ReleaseRepo = strings.TrimSpace(next.ReleaseRepo)
	}
	m.cfg.DownloadMirror = strings.TrimSpace(next.DownloadMirror)
	m.cfg.AutoSyncModels = next.AutoSyncModels
	saved := m.cfg
	cb := m.onConfigSave
	m.mu.Unlock()
	if cb != nil {
		cb(saved)
	}
	return saved
}

func (m *MagpieCorePlugin) activeEndpoint() (string, string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ep := strings.TrimRight(m.cfg.EndpointURL, "/")
	if m.cfg.Mode == "embedded" && m.cfg.ManagedPort > 0 {
		ep = fmt.Sprintf("http://127.0.0.1:%d", m.cfg.ManagedPort)
	}
	return ep, m.cfg.GatewayKey
}

// Endpoint returns the active loopback base URL of the Embedded Official Magpie Core.
func (m *MagpieCorePlugin) Endpoint() string {
	ep, _ := m.activeEndpoint()
	return ep
}

// GatewayKey returns the optional gateway key configured for the Embedded Magpie Core.
func (m *MagpieCorePlugin) GatewayKey() string {
	_, key := m.activeEndpoint()
	return key
}

// IsHealthy reports whether the Embedded Official Magpie Core passed its last /api/hello check.
func (m *MagpieCorePlugin) IsHealthy() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastHealthy
}

// HasModel reports whether the Embedded Official Magpie Core currently serves the given `provider/model` ID.
func (m *MagpieCorePlugin) HasModel(providerModelID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.lastHealthy {
		return false
	}
	return m.modelSet[providerModelID]
}

// isolatedEnv constructs an isolated OS environment pointing the Embedded Magpie binary strictly to
// OwlayAI's own data/magpie-core/home sandbox so it never touches any user's personal Magpie config.
func (m *MagpieCorePlugin) isolatedEnv() ([]string, string, error) {
	m.mu.RLock()
	dataDir := m.cfg.DataDir
	port := m.cfg.ManagedPort
	m.mu.RUnlock()
	if dataDir == "" {
		dataDir = filepath.Join("data", "magpie-core", "home")
	}
	absHome, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, "", err
	}
	_ = os.MkdirAll(filepath.Join(absHome, ".config", "magpie"), 0o755)
	_ = os.MkdirAll(filepath.Join(absHome, ".cache", "magpie"), 0o755)
	_ = os.MkdirAll(filepath.Join(absHome, ".local", "share"), 0o755)
	_ = os.MkdirAll(filepath.Join(absHome, "AppData", "Roaming"), 0o755)
	_ = os.MkdirAll(filepath.Join(absHome, "AppData", "Local"), 0o755)

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	overrides := map[string]string{
		"HOME":               absHome,
		"USERPROFILE":        absHome,
		"APPDATA":            filepath.Join(absHome, "AppData", "Roaming"),
		"LOCALAPPDATA":       filepath.Join(absHome, "AppData", "Local"),
		"XDG_CONFIG_HOME":    filepath.Join(absHome, ".config"),
		"XDG_DATA_HOME":      filepath.Join(absHome, ".local", "share"),
		"XDG_CACHE_HOME":     filepath.Join(absHome, ".cache"),
		"MAGPIE_ADDR":        addr,
		"MAGPIE_NO_ACCOUNTS": "1", // Keep OwlayAI multi-tenant pool isolated from random host desktop sessions
	}

	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, kv := range os.Environ() {
		k := kv
		if idx := strings.IndexByte(kv, '='); idx > 0 {
			k = kv[:idx]
		}
		if _, skip := overrides[strings.ToUpper(k)]; skip {
			continue
		}
		if _, skip := overrides[k]; skip {
			continue
		}
		env = append(env, kv)
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env, absHome, nil
}

// ExecCLI executes a command against the Embedded Official Magpie binary inside its isolated sandbox.
func (m *MagpieCorePlugin) ExecCLI(ctx context.Context, args ...string) (string, error) {
	m.mu.RLock()
	binPath := m.cfg.BinaryPath
	m.mu.RUnlock()
	absBin, err := filepath.Abs(binPath)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(absBin); err != nil {
		return "", fmt.Errorf("内置 Magpie 核心二进制尚未就绪 (%s)", binPath)
	}
	env, _, err := m.isolatedEnv()
	if err != nil {
		return "", err
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, absBin, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// InstallEmbeddedPlugin installs a Magpie community plugin (local extracted dir or npm spec) directly
// into the Embedded Official Magpie Core so it runs inside official Magpie's native Bun plugin host!
func (m *MagpieCorePlugin) InstallEmbeddedPlugin(ctx context.Context, specOrPath string) (string, error) {
	spec := strings.TrimSpace(specOrPath)
	if spec == "" {
		return "", errors.New("plugin spec or path is required")
	}
	out, err := m.ExecCLI(ctx, "plugin", "add", spec)
	if err != nil {
		return out, fmt.Errorf("内置 Magpie 安装插件失败：%s (%w)", out, err)
	}
	return out, nil
}

// RemoveEmbeddedPlugin uninstalls a plugin from the Embedded Official Magpie Core.
func (m *MagpieCorePlugin) RemoveEmbeddedPlugin(ctx context.Context, spec string) (string, error) {
	return m.ExecCLI(ctx, "plugin", "rm", strings.TrimSpace(spec))
}

// UpdateEmbeddedPlugins updates every plugin inside the Embedded Official Magpie Core.
func (m *MagpieCorePlugin) UpdateEmbeddedPlugins(ctx context.Context) (string, error) {
	return m.ExecCLI(ctx, "plugin", "update")
}

// SetEmbeddedPluginOptions writes native plugin options (e.g. WorkBuddy's `free_only`, `hide_dsh`)
// straight into the Embedded Official Magpie Core!
func (m *MagpieCorePlugin) SetEmbeddedPluginOptions(ctx context.Context, pluginName string, opts map[string]any) error {
	if pluginName == "" || len(opts) == 0 {
		return nil
	}
	raw, err := json.Marshal(opts)
	if err != nil {
		return err
	}
	_, err = m.ExecCLI(ctx, "plugin", "options", pluginName, string(raw))
	return err
}

// SyncPluginAuthToEmbeddedCore synchronizes an authenticated Magpie plugin credential (OAuth JSON or API key)
// directly into the Embedded Official Magpie Core's isolated plugin-auth.json so live inference routes natively!
func (m *MagpieCorePlugin) SyncPluginAuthToEmbeddedCore(providerID string, rawCred string) error {
	pid := strings.TrimSpace(providerID)
	credStr := strings.TrimSpace(rawCred)
	if pid == "" || credStr == "" {
		return nil
	}
	_, absHome, err := m.isolatedEnv()
	if err != nil {
		return err
	}
	authPath := filepath.Join(absHome, ".config", "magpie", "plugin-auth.json")
	existing := make(map[string]any)
	if raw, err := os.ReadFile(authPath); err == nil {
		_ = json.Unmarshal(raw, &existing)
	}

	var parsed map[string]any
	if strings.HasPrefix(credStr, "{") && json.Unmarshal([]byte(credStr), &parsed) == nil && len(parsed) > 0 {
		if t, _ := parsed["type"].(string); t == "success" {
			delete(parsed, "type")
			delete(parsed, "provider")
		}
		if _, hasType := parsed["type"]; !hasType {
			if _, hasKey := parsed["key"]; hasKey {
				parsed["type"] = "api"
			} else {
				parsed["type"] = "oauth"
			}
		}
		existing[pid] = parsed
	} else {
		existing[pid] = map[string]any{
			"type": "api",
			"key":  credStr,
		}
	}

	outBytes, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := authPath + ".tmp"
	if err := os.WriteFile(tmpPath, outBytes, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, authPath)
}

// SyncPresetProviderToEmbeddedCore adds/updates a built-in vendor API key inside the Embedded Official Magpie Core.
func (m *MagpieCorePlugin) SyncPresetProviderToEmbeddedCore(ctx context.Context, presetID, apiKey string) error {
	if strings.TrimSpace(presetID) == "" || strings.TrimSpace(apiKey) == "" {
		return nil
	}
	preset := strings.TrimPrefix(strings.TrimSpace(presetID), "preset-")
	_, err := m.ExecCLI(ctx, "provider", "add", preset, strings.TrimSpace(apiKey))
	return err
}

// Dispatch forwards OpenAI Chat / OpenAI Responses / Anthropic / Gemini requests directly into
// OwlayAI's Embedded Official Magpie Core (`http://127.0.0.1:3426`), preserving native streaming,
// thinking signatures, prompt caching, and every future Magpie protocol upgrade!
func (m *MagpieCorePlugin) Dispatch(ctx context.Context, req seams.DispatchRequest) (*seams.DispatchResponse, error) {
	ep, gwKey := m.activeEndpoint()
	if req.Target.BaseURL != "" && strings.Contains(req.Target.BaseURL, "127.0.0.1") {
		ep = strings.TrimRight(req.Target.BaseURL, "/")
	}
	if ep == "" {
		return nil, errors.New("embedded magpie core endpoint not configured")
	}
	path := req.Path
	if path == "" {
		switch req.Target.WireProtocol {
		case seams.WireAnthropic:
			path = "/v1/messages"
		case seams.WireOpenAIResponses:
			path = "/v1/responses"
		case seams.WireGemini:
			path = "/v1beta/models/" + req.Target.UpstreamModel + ":generateContent"
		default:
			path = "/v1/chat/completions"
		}
	}

	// Ensure body carries the exact `provider/model` upstream model expected by Embedded Magpie Core
	bodyToSend := req.Body
	if req.Target.UpstreamModel != "" && len(req.Body) > 0 {
		var bodyObj map[string]any
		if json.Unmarshal(req.Body, &bodyObj) == nil {
			bodyObj["model"] = req.Target.UpstreamModel
			if rewritten, err := json.Marshal(bodyObj); err == nil {
				bodyToSend = rewritten
			}
		}
	}

	url := ep + path
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyToSend))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	for k, vals := range req.Headers {
		kl := strings.ToLower(k)
		if kl == "host" || kl == "content-length" || kl == "authorization" || kl == "x-api-key" {
			continue
		}
		for _, v := range vals {
			httpReq.Header.Add(k, v)
		}
	}
	authKey := gwKey
	if authKey == "" {
		authKey = "magpie"
	}
	if req.Target.WireProtocol == seams.WireAnthropic {
		httpReq.Header.Set("x-api-key", authKey)
	} else {
		httpReq.Header.Set("Authorization", "Bearer "+authKey)
	}
	resp, err := m.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	return &seams.DispatchResponse{
		StatusCode: resp.StatusCode,
		Headers:    resp.Header,
		Body:       resp.Body,
	}, nil
}

// Probe checks /api/hello, /v1/models, Bun runtime readiness, and loaded embedded plugins/providers.
func (m *MagpieCorePlugin) Probe(ctx context.Context) MagpieCoreStatus {
	m.mu.RLock()
	cfg := m.cfg
	pid := 0
	running := false
	if m.cmd != nil && m.cmd.Process != nil {
		pid = m.cmd.Process.Pid
		running = true
	}
	latestVer := m.latestVer
	latestURL := m.latestURL
	latestAsset := m.latestAsset
	latestSHA := m.latestSHA256
	latestNotes := m.latestNotes
	m.mu.RUnlock()

	ep, gwKey := m.activeEndpoint()
	_, binErr := os.Stat(cfg.BinaryPath)
	_, prevErr := os.Stat(cfg.BinaryPath + ".prev")

	// Detect Bun runtime cached inside embedded home
	bunReady := false
	if _, absHome, err := m.isolatedEnv(); err == nil {
		matches, _ := filepath.Glob(filepath.Join(absHome, ".cache", "magpie", "bun", "*", "magpie-bun*"))
		if len(matches) > 0 {
			bunReady = true
		}
	}

	st := MagpieCoreStatus{
		Config:            cfg,
		Running:           running,
		ManagedPID:        pid,
		BinaryExists:      binErr == nil,
		BunReady:          bunReady,
		CanRollback:       prevErr == nil,
		LatestVersion:     latestVer,
		LatestReleaseURL:  latestURL,
		LatestAssetName:   latestAsset,
		LatestSHA256:      latestSHA,
		LatestNotes:       latestNotes,
		Models:            make([]string, 0),
		EmbeddedPlugins:   make([]EmbeddedMagpiePluginSummary, 0),
		EmbeddedProviders: make([]EmbeddedMagpieProviderSummary, 0),
		CheckedAt:         time.Now().UTC(),
	}

	// Read embedded plugin-loaded.json & plugin-providers.json straight from isolated config (0ms!)
	if _, absHome, err := m.isolatedEnv(); err == nil {
		cfgDir := filepath.Join(absHome, ".config", "magpie")
		if raw, err := os.ReadFile(filepath.Join(cfgDir, "plugin-loaded.json")); err == nil {
			var wrap struct {
				Plugins []struct {
					Spec     string   `json:"spec"`
					Provides []string `json:"provides"`
					Files    []string `json:"files"`
				} `json:"plugins"`
			}
			if json.Unmarshal(raw, &wrap) == nil {
				for _, it := range wrap.Plugins {
					st.EmbeddedPlugins = append(st.EmbeddedPlugins, EmbeddedMagpiePluginSummary{
						Spec:     it.Spec,
						Provides: it.Provides,
						Files:    len(it.Files),
					})
				}
			}
		}
		if raw, err := os.ReadFile(filepath.Join(cfgDir, "plugin-providers.json")); err == nil {
			var provs []struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				API      string `json:"api"`
				SignedIn bool   `json:"signedIn"`
				Models   []struct {
					ID string `json:"id"`
				} `json:"models"`
			}
			if json.Unmarshal(raw, &provs) == nil {
				authMap := make(map[string]any)
				if aRaw, aErr := os.ReadFile(filepath.Join(cfgDir, "plugin-auth.json")); aErr == nil {
					_ = json.Unmarshal(aRaw, &authMap)
				}
				for _, p := range provs {
					mids := make([]string, 0, len(p.Models))
					for _, mm := range p.Models {
						if mm.ID != "" {
							mids = append(mids, mm.ID)
						}
					}
					_, hasAuth := authMap[p.ID]
					st.EmbeddedProviders = append(st.EmbeddedProviders, EmbeddedMagpieProviderSummary{
						ID:          p.ID,
						Name:        p.Name,
						API:         p.API,
						SignedIn:    p.SignedIn || hasAuth,
						ModelsCount: len(mids),
						Models:      mids,
					})
				}
			}
		}
	}

	// Probe live /api/hello on Embedded Magpie Core loopback
	start := time.Now()
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(probeCtx, http.MethodGet, ep+"/api/hello", nil)
	if gwKey != "" {
		req.Header.Set("Authorization", "Bearer "+gwKey)
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	st.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		st.LastError = err.Error()
		// Still detect local binary CLI version even if stopped
		if st.BinaryExists {
			verCtx, vCancel := context.WithTimeout(ctx, 2*time.Second)
			out, vErr := exec.CommandContext(verCtx, cfg.BinaryPath, "--version").CombinedOutput()
			vCancel()
			if vErr == nil && len(out) > 0 {
				st.InstalledVersion = strings.TrimSpace(string(out))
			}
		}
	} else {
		defer resp.Body.Close()
		var hello struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&hello)
		if resp.StatusCode == http.StatusOK {
			st.Healthy = true
			st.Running = true
			if hello.Version != "" {
				st.InstalledVersion = hello.Version
			}
		} else {
			st.LastError = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
	}

	// Fetch live /v1/models when Embedded Magpie Core is healthy
	nextModelSet := make(map[string]bool)
	if st.Healthy {
		mReq, _ := http.NewRequestWithContext(probeCtx, http.MethodGet, ep+"/v1/models", nil)
		authKey := gwKey
		if authKey == "" {
			authKey = "magpie"
		}
		mReq.Header.Set("Authorization", "Bearer "+authKey)
		if mResp, mErr := (&http.Client{Timeout: 4 * time.Second}).Do(mReq); mErr == nil {
			defer mResp.Body.Close()
			var list struct {
				Data []struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			if json.NewDecoder(io.LimitReader(mResp.Body, 4*1024*1024)).Decode(&list) == nil {
				models := make([]string, 0, len(list.Data))
				for _, item := range list.Data {
					if item.ID != "" {
						models = append(models, item.ID)
						nextModelSet[item.ID] = true
					}
				}
				st.Models = models
				st.ModelsCount = len(models)
			}
		}
	}

	m.mu.Lock()
	m.lastVersion = st.InstalledVersion
	m.lastModels = st.Models
	m.modelSet = nextModelSet
	m.lastHealthy = st.Healthy
	m.lastErr = st.LastError
	m.mu.Unlock()
	return st
}

func targetAssetName() string {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	return fmt.Sprintf("magpie-cli-%s-%s%s", runtime.GOOS, runtime.GOARCH, ext)
}

// CheckLatestRelease queries official https://usemagpie.ai/api/latest (R2 CDN + signed SHA-256)
// first so version checks & upgrades work reliably worldwide without GitHub API rate limits!
func (m *MagpieCorePlugin) CheckLatestRelease(ctx context.Context) (map[string]any, error) {
	m.mu.RLock()
	feedURL := m.cfg.ReleaseFeedURL
	mirror := m.cfg.DownloadMirror
	m.mu.RUnlock()
	if feedURL == "" {
		feedURL = "https://usemagpie.ai/api/latest"
	}

	httpClient := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			ForceAttemptHTTP2: false,
		},
	}
	var resp *http.Response
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		req, rErr := http.NewRequestWithContext(reqCtx, http.MethodGet, feedURL, nil)
		if rErr != nil {
			cancel()
			return nil, rErr
		}
		req.Header.Set("User-Agent", "curl/8.7.1")
		req.Header.Set("Accept", "application/json")
		resp, err = httpClient.Do(req)
		cancel()
		if err == nil {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("usemagpie.ai feed HTTP %d", resp.StatusCode)
	}
	var feed struct {
		Version   string `json:"version"`
		Notes     string `json:"notes"`
		URL       string `json:"url"`
		Published string `json:"published"`
		Assets    map[string]struct {
			URL    string `json:"url"`
			Size   int64  `json:"size"`
			SHA256 string `json:"sha256"`
			GitHub string `json:"github"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&feed); err != nil {
		return nil, err
	}

	want := targetAssetName()
	asset, ok := feed.Assets[want]
	if !ok {
		for name, a := range feed.Assets {
			if strings.Contains(name, runtime.GOOS) && strings.Contains(name, runtime.GOARCH) && !strings.HasSuffix(name, ".zst") {
				want = name
				asset = a
				ok = true
				break
			}
		}
	}
	if !ok || asset.URL == "" {
		return nil, fmt.Errorf("未在官方发布清单中找到匹配 %s/%s 的内置内核包", runtime.GOOS, runtime.GOARCH)
	}

	dlURL := asset.URL
	if mirror != "" && asset.GitHub != "" {
		dlURL = strings.TrimRight(mirror, "/") + "/" + asset.GitHub
	}

	m.mu.Lock()
	m.latestVer = feed.Version
	m.latestURL = dlURL
	m.latestAsset = want
	m.latestSHA256 = asset.SHA256
	m.latestNotes = feed.Notes
	m.mu.Unlock()

	return map[string]any{
		"tag":          "v" + strings.TrimPrefix(feed.Version, "v"),
		"version":      feed.Version,
		"published_at": feed.Published,
		"release_url":  feed.URL,
		"notes":        feed.Notes,
		"asset_name":   want,
		"sha256":       asset.SHA256,
		"download_url": dlURL,
		"github_url":   asset.GitHub,
		"os":           runtime.GOOS,
		"arch":         runtime.GOARCH,
	}, nil
}

// StartManagedProcess launches the Embedded Official Magpie Core (`magpie serve`) inside OwlayAI's isolated sandbox.
func (m *MagpieCorePlugin) StartManagedProcess() error {
	m.mu.Lock()
	if m.cmd != nil && m.cmd.Process != nil {
		m.mu.Unlock()
		return nil
	}
	binPath := m.cfg.BinaryPath
	m.stopping = false
	m.mu.Unlock()

	absBin, err := filepath.Abs(binPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(absBin); err != nil {
		return fmt.Errorf("内置 Magpie 核心二进制尚未下载 (%s)，请点击「一键安装 / 升级内置 Magpie 内核」", binPath)
	}
	env, absHome, err := m.isolatedEnv()
	if err != nil {
		return err
	}

	logPath := filepath.Join(filepath.Dir(absBin), "magpie-core.log")
	logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)

	cmd := exec.Command(absBin, "serve")
	cmd.Dir = absHome
	cmd.Env = env
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		return err
	}

	m.mu.Lock()
	m.cmd = cmd
	m.mu.Unlock()

	go func(c *exec.Cmd, lf *os.File) {
		_ = c.Wait()
		if lf != nil {
			_ = lf.Close()
		}
		m.mu.Lock()
		wasMine := m.cmd == c
		if wasMine {
			m.cmd = nil
			m.lastHealthy = false
		}
		shouldRestart := wasMine && !m.stopping && m.cfg.Mode == "embedded"
		m.mu.Unlock()
		if shouldRestart {
			time.Sleep(2 * time.Second)
			_ = m.StartManagedProcess()
		}
	}(cmd, logFile)
	return nil
}

// StopManagedProcess gracefully stops the Embedded Official Magpie Core process.
func (m *MagpieCorePlugin) StopManagedProcess() error {
	m.mu.Lock()
	cmd := m.cmd
	m.cmd = nil
	m.lastHealthy = false
	m.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		time.Sleep(300 * time.Millisecond)
	}
	return nil
}

// UpgradeBinary performs an atomic, SHA-256 verified blue-green upgrade of the Embedded Official Magpie Core
// directly from https://usemagpie.ai/api/latest with automatic health verification and instant rollback!
func (m *MagpieCorePlugin) UpgradeBinary(ctx context.Context, downloadURL string) (MagpieCoreStatus, error) {
	url := strings.TrimSpace(downloadURL)
	expectedSHA := ""
	if url == "" {
		rel, err := m.CheckLatestRelease(ctx)
		if err != nil {
			return m.Probe(ctx), err
		}
		url, _ = rel["download_url"].(string)
		expectedSHA, _ = rel["sha256"].(string)
	} else {
		m.mu.RLock()
		if url == m.latestURL {
			expectedSHA = m.latestSHA256
		}
		m.mu.RUnlock()
	}
	if url == "" {
		return m.Probe(ctx), errors.New("未解析到内置 Magpie 内核下载地址")
	}

	m.mu.RLock()
	binPath := m.cfg.BinaryPath
	m.mu.RUnlock()

	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		return m.Probe(ctx), err
	}
	newPath := binPath + ".new"
	prevPath := binPath + ".prev"

	dlCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, url, nil)
	if err != nil {
		return m.Probe(ctx), err
	}
	req.Header.Set("User-Agent", "owlayai-embedded-magpie/3.0")
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return m.Probe(ctx), fmt.Errorf("下载内置 Magpie 内核失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return m.Probe(ctx), fmt.Errorf("下载内置 Magpie 内核返回 HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(newPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return m.Probe(ctx), err
	}
	hasher := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(f, hasher), resp.Body)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(newPath)
		return m.Probe(ctx), fmt.Errorf("写入新内核文件失败：%v %v", copyErr, closeErr)
	}

	// Verify official SHA-256 signature from usemagpie.ai before swapping!
	if expectedSHA != "" {
		gotSHA := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(gotSHA, expectedSHA) {
			_ = os.Remove(newPath)
			return m.Probe(ctx), fmt.Errorf("SHA-256 校验失败（期望 %s，实际 %s），已中止升级并保持原内核不变", expectedSHA[:12], gotSHA[:12])
		}
	}

	// Stop embedded core cleanly before replacing executable (required on Windows)
	m.mu.Lock()
	m.stopping = true
	m.mu.Unlock()
	_ = m.StopManagedProcess()

	if _, err := os.Stat(binPath); err == nil {
		_ = os.Remove(prevPath)
		if err := os.Rename(binPath, prevPath); err != nil {
			_ = os.Remove(newPath)
			_ = m.StartManagedProcess()
			return m.Probe(ctx), fmt.Errorf("备份旧版内核失败：%w", err)
		}
	}
	if err := os.Rename(newPath, binPath); err != nil {
		_ = os.Rename(prevPath, binPath)
		_ = m.StartManagedProcess()
		return m.Probe(ctx), fmt.Errorf("切换新版内核失败：%w", err)
	}
	_ = os.Chmod(binPath, 0o755)

	if err := m.StartManagedProcess(); err != nil {
		_ = m.RollbackBinary(ctx)
		return m.Probe(ctx), fmt.Errorf("新版内置内核启动失败，已自动回滚至上一版本：%w", err)
	}

	for i := 0; i < 10; i++ {
		time.Sleep(500 * time.Millisecond)
		st := m.Probe(ctx)
		if st.Healthy {
			return st, nil
		}
	}
	return m.Probe(ctx), nil
}

// RollbackBinary restores the previous Embedded Official Magpie Core (.prev) and restarts it.
func (m *MagpieCorePlugin) RollbackBinary(ctx context.Context) error {
	m.mu.Lock()
	binPath := m.cfg.BinaryPath
	m.stopping = true
	m.mu.Unlock()
	prevPath := binPath + ".prev"
	if _, err := os.Stat(prevPath); err != nil {
		return errors.New("没有可回滚的上一版本内置 Magpie 备份 (.prev)")
	}
	_ = m.StopManagedProcess()
	_ = os.Remove(binPath)
	if err := os.Rename(prevPath, binPath); err != nil {
		return err
	}
	return m.StartManagedProcess()
}
