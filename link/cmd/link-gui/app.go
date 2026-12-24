package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mtsec/kernel/seams"
	"mtsec/link/internal/daemon"
	"mtsec/link/internal/launcher"
	"mtsec/link/internal/pluginmgr"
	"mtsec/link/internal/sharer"
	"mtsec/link/internal/store"
)

type themePreference string

const (
	themeSystem themePreference = "跟随系统"
	themeDark   themePreference = "曜石琥珀深色"
	themeLight  themePreference = "暖瓷琉璃浅色"
)

// linkApp holds all UI state for the pure-Go MyGo native desktop client.
// UI state fields are only read and mutated on MyGo's main thread (via view,
// tray callbacks, win.Update, or mygo.RunOnMain).
type linkApp struct {
	daemon *daemon.Daemon
	win    *mygo.Window
	tray   *mygo.Tray

	quitting       bool
	shutdownOnce   sync.Once
	stopPoll       chan struct{}
	notifiedToTray bool

	// Navigation & appearance
	nav            string
	provTab        int // 0=本地供应商, 1=云端签名插件, 2=极客调试
	themePref      themePreference
	lastDark       bool
	closeToTray       bool
	minimizeToTray    bool
	autoRestoreOnQuit bool

	// Live snapshots from daemon
	snap              store.State
	agents            []seams.AgentWiringStatus
	detectedCLIs      map[string]launcher.DetectedCLI
	officialClientExe map[string]string
	modelGroups       []seams.AgentModelGroup
	familyGroups      []daemon.FamilyModelGroup
	sharing           sharer.Status
	catalog           []seams.PluginManifest
	catalogKey        string
	pluginHostHealth  daemon.PluginHostHealth
	pluginHostInput   string
	magpieMarket      []daemon.CloudMarketplaceItem
	magpieMarketStats daemon.CloudMarketplaceStats
	marketQuery       string
	marketCategory    string
	marketPageLimit   int
	telemetry         []store.TelemetryRecord
	telemetrySum      store.TelemetrySummary
	poolSummary       daemon.AccountPoolSummary

	// Available Models Hub controls (Studio v5)
	modelsViewMode     string // "family" (default) | "provider"
	modelsQuery        string
	modelsModality     string // "all" | "chat" | "image" | "video" | "audio"
	modelsFreeOnly     bool
	modelsShowAccounts bool

	// Magpie-style Per-Plugin Detail & Settings panel state (Studio v5)
	pluginDetailID          string
	pluginDetailReturnNav   string
	pluginDetailInspect     *daemon.MagpieInspectResult
	pluginDetailInspecting  bool
	pluginDetailInspectErr  string
	pluginDetailDraft       store.PluginConfig
	pluginDetailDirty       bool
	pluginDetailNewModel    string
	pluginDetailExpandedFam map[string]bool
	pluginDetailTestRes     *daemon.PluginModelTestResult
	pluginDetailTesting     bool

	// Compliant Official Client Multi-Profile modal state (Studio v5 A3)
	addProfileOpen   bool
	newProfileClient string // "antigravity" | "codex" | "cursor"
	newProfileName   string
	newProfileNote   string

	// Telemetry filter controls
	telemetryQuery  string
	telemetryFilter string

	// Multi-Account modal & form state
	addAcctOpen      bool
	addAcctTab       int // 0=通过已安装 Magpie 插件登录, 1=OwlayAI 云端账号登录, 2=自定义 API Key 账号
	acctCloudURL     string
	acctAlias        string
	acctEmail        string
	acctPassword     string
	acctProviderName string
	acctBaseURL      string
	acctAPIKey       string
	acctProto        string
	acctModels       string
	acctQuotaTotal   string
	acctBalanceUSD   string

	// Magpie Plugin Account Login modal state (Tab 0)
	pluginAuthPluginID string
	pluginInspect      *daemon.MagpieInspectResult
	pluginInspectErr   string
	pluginInspecting   bool
	pluginSubProvIdx   int
	pluginMethodIdx    int
	pluginPromptValues map[string]string
	pluginAPIKey       string
	pluginBaseURL      string
	pluginAlias        string
	pluginQuotaTotal   string
	pluginSession      *daemon.MagpieAuthSession
	pluginAuthCode     string
	pluginPollStop     chan struct{}

	// Agent launcher working directory
	launchWorkDir string

	// Async busy indicators & feedback
	busy         bool
	busyLabel    string
	pendingToast string
	lastBanner   string
	lastErr      string
	lastSyncAt   time.Time

	// Overview: Cloud login form
	loginCloudURL   string
	loginEmail      string
	loginPassword   string
	loginDeviceName string

	// Providers: Add provider modal
	addProvOpen     bool
	newProvID       string
	newProvName     string
	newProvProto    string
	newProvDriver   string
	newProvBaseURL  string
	newProvAPIKey   string
	newProvModels   string
	newProvPluginID string

	// Providers: Local dev unsigned plugin side-load form
	devPluginID     string
	devPluginName   string
	devPluginPath   string
	devPluginModels string

	// Agents: per-agent model draft input & grouped searchable model picker modal
	agentModelDraft    map[string]string
	modelPickerOpen    bool
	modelPickerAgentID string
	modelPickerQuery   string
	modelPickerCustom  string

	// Sharing & Masking forms
	shareMaxConc  string
	shareTokenCap string
	sharePaceMs   string
	newMaskWord   string

	// Settings: Routing groups modal
	addGroupOpen   bool
	newGroupName   string
	newGroupStrat  string
	newGroupProvs  string
}

func newLinkApp(d *daemon.Daemon) *linkApp {
	host, _ := os.Hostname()
	if host == "" {
		host = "OwlayAI-Desktop"
	}
	a := &linkApp{
		daemon:          d,
		stopPoll:        make(chan struct{}),
		nav:             "overview",
		themePref:       themeDark,
		closeToTray:     true,
		minimizeToTray:  false,
		loginDeviceName: host,
		newProvProto:    string(seams.WireAnthropic),
		newProvDriver:   "native_http",
		newGroupStrat:   string(seams.StrategySmart),
		newGroupProvs:   "cloud",
		agentModelDraft: map[string]string{
			"claude-code": "claude-sonnet-4-6",
			"codex":       "gpt-5.4",
			"opencode":    "deepseek-v4-pro",
			"grok":        "deepseek-v4-pro",
			"dsh":         "deepseek-v4",
		},
		telemetryFilter:         "all",
		marketCategory:          "all",
		marketPageLimit:         24,
		modelsViewMode:          "family",
		modelsModality:          "all",
		pluginDetailExpandedFam: make(map[string]bool),
		newProfileClient:        "antigravity",
		pluginPromptValues:      make(map[string]string),
		pluginQuotaTotal:   "2000000",
		acctCloudURL:       "http://127.0.0.1:8080",
		acctProviderName:   "OpenAI Codex",
		acctBaseURL:        "https://api.openai.com",
		acctProto:          string(seams.WireOpenAIResponses),
		acctModels:         "gpt-5.4, o3",
		acctQuotaTotal:     "2000000",
		acctBalanceUSD:     "20.00",
	}
	a.reloadStateLocked()
	a.loginCloudURL = a.snap.CloudURL
	if a.loginCloudURL == "" {
		a.loginCloudURL = "http://127.0.0.1:8080"
	}
	a.acctCloudURL = a.loginCloudURL
	a.pluginHostInput = a.snap.PluginHostURL
	if a.pluginHostInput == "" {
		a.pluginHostInput = "http://127.0.0.1:9090"
	}
	a.loginEmail = a.snap.AccountEmail
	if a.snap.LaunchWorkDir != "" {
		a.launchWorkDir = a.snap.LaunchWorkDir
	} else if wd, err := os.Getwd(); err == nil {
		a.launchWorkDir = wd
	}
	a.shareMaxConc = strconv.Itoa(max(1, a.snap.Share.MaxConcurrency))
	a.shareTokenCap = strconv.FormatInt(max(int64(10000), a.snap.Share.HourlyTokenCap), 10)
	a.sharePaceMs = strconv.FormatInt(max(int64(0), a.snap.Share.PaceMillis), 10)
	return a
}

// reloadStateLocked refreshes cached snapshots from the in-process daemon.
func (a *linkApp) reloadStateLocked() {
	a.snap = a.daemon.Store.Snapshot()
	a.sharing = a.daemon.Sharer.Status()
	a.agents = a.detectAgents()
	a.detectedCLIs = launcher.DetectAllWithCustom(a.snap.AgentCustomPaths)
	a.officialClientExe = map[string]string{
		"antigravity": launcher.DetectOfficialClientExe("antigravity"),
		"codex":       launcher.DetectOfficialClientExe("codex"),
		"cursor":      launcher.DetectOfficialClientExe("cursor"),
	}
	a.modelGroups = a.daemon.GroupedModels(context.Background())
	a.familyGroups = a.daemon.FamilyAggregatedModels(context.Background())
	a.telemetry = a.daemon.Telemetry.List()
	a.telemetrySum = a.daemon.Telemetry.Summary()
	a.poolSummary = a.daemon.AccountPoolSummary()
	bestFallback := a.daemon.BestDefaultModel(context.Background(), "")
	for _, ag := range a.agents {
		cur := strings.TrimSpace(a.agentModelDraft[ag.AgentID])
		if cur == "" && ag.ActiveModel != "" {
			if _, after, hasSlash := strings.Cut(ag.ActiveModel, "/"); hasSlash {
				cur = after
			} else {
				cur = ag.ActiveModel
			}
			a.agentModelDraft[ag.AgentID] = cur
		}
		if len(a.modelGroups) > 0 && bestFallback != "" && !a.modelExistsInGroups(cur) {
			a.agentModelDraft[ag.AgentID] = bestFallback
		}
	}
}

func (a *linkApp) modelExistsInGroups(id string) bool {
	if id == "" {
		return false
	}
	for _, g := range a.modelGroups {
		for _, m := range g.Models {
			if m.ID == id {
				return true
			}
		}
	}
	return false
}

func (a *linkApp) totalGroupedModelCount() int {
	n := 0
	for _, g := range a.modelGroups {
		n += len(g.Models)
	}
	return n
}

func (a *linkApp) modelEntryByID(id string) (seams.AgentModelEntry, bool) {
	for _, g := range a.modelGroups {
		for _, m := range g.Models {
			if m.ID == id {
				return m, true
			}
		}
	}
	return seams.AgentModelEntry{}, false
}

func (a *linkApp) detectAgents() []seams.AgentWiringStatus {
	home, _ := os.UserHomeDir()
	order := []string{"opencode", "codex", "claude-code", "grok", "dsh"}
	var out []seams.AgentWiringStatus
	seen := map[string]bool{}
	for _, id := range order {
		if adp, ok := a.daemon.Adapters[id]; ok {
			out = append(out, adp.Detect(home))
			seen[id] = true
		}
	}
	for id, adp := range a.daemon.Adapters {
		if !seen[id] {
			out = append(out, adp.Detect(home))
		}
	}
	return out
}

// owlayTheme builds the native widget theme matching 方案 B (Obsidian Amber) & 方案 A (Warm Porcelain).
func owlayTheme(dark bool) *ui.Theme {
	p := owlayPalette(dark)
	if dark {
		t := ui.DarkTheme()
		t.Background = p.canvas
		t.Surface = p.wellBg
		t.SurfaceHover = p.hoverBg
		t.SurfacePressed = ui.Hex("#252936")
		t.Border = p.wellBorder
		t.Text = p.ink
		t.TextMuted = p.inkMuted
		t.Accent = p.accent
		t.AccentHover = ui.Hex("#f0cf9b")
		t.AccentPressed = ui.Hex("#c99d58")
		t.AccentText = ui.Hex("#141417")
		t.InactiveAccent = p.accent
		t.Success = p.emerald
		t.Warning = p.amber
		t.Danger = p.rose
		t.Selection = ui.RGBA(229, 190, 130, 0.25)
		t.Focus = ui.RGBA(229, 190, 130, 0.45)
		t.Radius = 9
		return t
	}
	t := ui.LightTheme()
	t.Background = p.canvas
	t.Surface = p.cardBg
	t.SurfaceHover = p.hoverBg
	t.SurfacePressed = ui.Hex("#e8eaef")
	t.Border = p.wellBorder
	t.Text = p.ink
	t.TextMuted = p.inkMuted
	t.Accent = p.accent
	t.AccentHover = ui.Hex("#4338ca")
	t.AccentPressed = ui.Hex("#3730a3")
	t.AccentText = ui.Hex("#ffffff")
	t.InactiveAccent = p.accent
	t.Success = p.emerald
	t.Warning = p.amber
	t.Danger = p.rose
	t.Selection = ui.RGBA(79, 70, 229, 0.16)
	t.Focus = ui.RGBA(79, 70, 229, 0.35)
	t.Radius = 9
	return t
}

func (a *linkApp) syncWindowCaptionTheme() {
	if a.win == nil {
		return
	}
	switch a.themePref {
	case themeDark:
		a.win.SetWindowButtonsTheme(mygo.ThemeDark)
	case themeLight:
		a.win.SetWindowButtonsTheme(mygo.ThemeLight)
	default:
		a.win.SetWindowButtonsTheme(mygo.ThemeSystem)
	}
}

func (a *linkApp) resolvedDark(systemDark bool) bool {
	switch a.themePref {
	case themeDark:
		return true
	case themeLight:
		return false
	default:
		return systemDark
	}
}

func (a *linkApp) ready() {
	// Keep running in the system tray even when the window is closed or hidden.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
	})
	mygo.App.OnQuitCanceled(func() {
		a.quitting = false
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.shutdownClean()
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		a.showWindow()
	})

	a.setupTray()

	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:          "OwlayAI Link · 猫头鹰本地算力连接器",
		Width:          1140,
		Height:         730,
		MinWidth:       960,
		MinHeight:      620,
		TitleBarStyle:  mygo.TitleBarHidden,
		TitleBarHeight: 44,
		StateKey:       "owlayai-link-studio-v3",
		Content:        ui.View(a.view),
	})
	_ = a.win.SetIcon(windowIconPNG())
	a.syncWindowCaptionTheme()

	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting && a.closeToTray {
			e.PreventDefault()
			a.hideToTray(true)
		}
	})
	a.win.OnMinimize(func() {
		if !a.quitting && a.minimizeToTray {
			a.hideToTray(false)
		}
	})

	// Background lightweight status refresh (keeps sharing & daemon stats fresh)
	// plus initial hydration of plugin-host health & Cloud-managed Magpie plugin library.
	go a.pollLoop()
	go a.hydrateMagpieBackground()
}

func (a *linkApp) setupTray() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{
		ID:             "owlayai-link",
		Icon:           trayIconPNG(),
		IconIsTemplate: false,
		ToolTip:        a.trayTooltip(),
	})
	if err != nil {
		a.daemon.Logger.Warn("failed to initialize system tray", "err", err)
		return
	}

	if runtime.GOOS == "linux" {
		a.tray.SetMenu(a.buildTrayMenu())
		return
	}

	a.tray.OnClick(func() {
		a.toggleWindow()
	})

	if runtime.GOOS == "darwin" {
		a.tray.OnRightClick(func() {
			m := a.buildTrayMenu()
			a.tray.SetMenu(m)
			defer a.tray.SetMenu(nil)
			a.tray.PopUpMenu()
		})
	} else {
		// On Windows, wmRButtonUp invokes RightClicked() then automatically pops t.menu.
		a.tray.SetMenu(a.buildTrayMenu())
		a.tray.OnRightClick(func() {
			a.reloadStateLocked()
			a.tray.SetMenu(a.buildTrayMenu())
		})
	}
}

func (a *linkApp) trayTooltip() string {
	shareText := "共享未开启"
	if a.sharing.Running {
		if a.sharing.Draining {
			shareText = "共享排空中"
		} else {
			shareText = fmt.Sprintf("共享在线 (%d 并发)", a.sharing.ActiveStreams)
		}
	}
	return fmt.Sprintf("OwlayAI Link · %s · %s · %s", modeLabel(a.snap.Mode), a.snap.ListenAddr, shareText)
}

func (a *linkApp) refreshTray() {
	if a.tray == nil {
		return
	}
	a.tray.SetToolTip(a.trayTooltip())
	if runtime.GOOS != "darwin" {
		a.tray.SetMenu(a.buildTrayMenu())
	}
}

func (a *linkApp) buildTrayMenu() *mygo.Menu {
	visible := a.win != nil && a.win.IsVisible()
	toggleLabel := "显示 OwlayAI Link 主窗口"
	if visible {
		toggleLabel = "隐藏主窗口到托盘"
	}

	shareLabel := "开启 P2P 共享赚收益"
	if a.sharing.Running {
		shareLabel = "优雅停止共享 (DRAIN)"
	}

	statusTitle := fmt.Sprintf("● 网关运行中 · %s (%s)", a.snap.ListenAddr, modeLabel(a.snap.Mode))
	if a.snap.AccountEmail != "" {
		statusTitle += " · " + a.snap.AccountEmail
	}

	items := []*mygo.MenuItem{
		{Label: statusTitle, Disabled: true},
		mygo.Separator(),
		{
			Label: toggleLabel,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if visible {
					a.hideToTray(false)
				} else {
					a.showWindow()
				}
			},
		},
		{
			Label: "一键拉起客户端与 CLI（已接入 Link 模型）",
			Submenu: []*mygo.MenuItem{
				{Label: "拉起 OpenCode 桌面客户端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("opencode", launcher.LaunchModeDesktop) }},
				{Label: "拉起 OpenAI Codex 桌面客户端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("codex", launcher.LaunchModeDesktop) }},
				{Label: "拉起 Claude 桌面客户端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("claude-code", launcher.LaunchModeDesktop) }},
				{Label: "拉起 Grok Build 客户端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("grok", launcher.LaunchModeDesktop) }},
				mygo.Separator(),
				{Label: "拉起 Codex CLI 终端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("codex", launcher.LaunchModeCLI) }},
				{Label: "拉起 Claude Code CLI 终端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("claude-code", launcher.LaunchModeCLI) }},
				{Label: "拉起 OpenCode CLI 终端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("opencode", launcher.LaunchModeCLI) }},
				{Label: "拉起 Grok Build CLI 终端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("grok", launcher.LaunchModeCLI) }},
				{Label: "拉起 DeepSeek Harness (DSH)", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgentWithMode("dsh", launcher.LaunchModeCLI) }},
				mygo.Separator(),
				{Label: "打开预配置 API 终端", Click: func(*mygo.MenuItem, *mygo.Window) { a.launchAgent("terminal") }},
			},
		},
		{
			Label:    "一键恢复全部客户端原始配置",
			Disabled: a.wiredAgentCount() == 0 && a.backedUpAgentCount() == 0,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.restoreAllAgents()
			},
		},
		mygo.Separator(),
		{
			Label:   "纯本地模式（零账号）",
			Type:    mygo.MenuItemRadio,
			Checked: a.snap.Mode == store.ModeLocal,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.setMode(store.ModeLocal)
			},
		},
		{
			Label:   "云端直连模式（OwlayAI 算力中心）",
			Type:    mygo.MenuItemRadio,
			Checked: a.snap.Mode == store.ModeCloud,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.setMode(store.ModeCloud)
			},
		},
		{
			Label:   "云地混编模式（本地优先 · 云端容灾）",
			Type:    mygo.MenuItemRadio,
			Checked: a.snap.Mode == store.ModeHybrid,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.setMode(store.ModeHybrid)
			},
		},
		mygo.Separator(),
		{
			Label:    shareLabel,
			Disabled: a.snap.EnterpriseLock,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if a.sharing.Running {
					a.stopSharingAsync()
				} else {
					a.startSharingAsync()
				}
			},
		},
		{
			Label:    "全局双向隐私脱敏",
			Type:     mygo.MenuItemCheckbox,
			Checked:  a.snap.MaskingEnabled,
			Disabled: a.snap.EnterpriseLock,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.setMaskingEnabled(!a.snap.MaskingEnabled)
			},
		},
		{
			Label:    "同步云端策略与签名插件库",
			Disabled: a.snap.LinkToken == "",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.syncCloudAsync()
			},
		},
		mygo.Separator(),
		{
			Label: "退出 OwlayAI Link",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.quitApp()
			},
		},
	}
	return mygo.NewMenu(items)
}

func (a *linkApp) showWindow() {
	if a.win == nil {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
	a.refreshTray()
}

func (a *linkApp) hideToTray(notifyFirst bool) {
	if a.win == nil {
		return
	}
	a.win.Hide()
	a.refreshTray()
	if notifyFirst && !a.notifiedToTray {
		a.notifiedToTray = true
		mygo.NewNotification(mygo.NotificationOptions{
			ID:     "owlayai-link-hidden-tray",
			Title:  "OwlayAI Link 已最小化到系统托盘",
			Body:   fmt.Sprintf("本地网关 %s 继续在后台稳定运行，点击托盘小猫头鹰即可随时唤起。", a.snap.ListenAddr),
			Silent: true,
			Image:  trayIconPNG(),
		}).Show()
	}
}

func (a *linkApp) toggleWindow() {
	if a.win == nil {
		return
	}
	if a.win.IsVisible() && !a.win.IsMinimized() {
		a.hideToTray(false)
	} else {
		a.showWindow()
	}
}

func (a *linkApp) quitApp() {
	a.quitting = true
	mygo.App.Quit()
}

func (a *linkApp) shutdownClean() {
	a.shutdownOnce.Do(func() {
		a.stopPluginAuthPoller()
		close(a.stopPoll)
		if a.autoRestoreOnQuit {
			_, _ = a.daemon.DisconnectAllAgents(context.Background())
		}
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		_ = a.daemon.Shutdown(ctx)
	})
}

func (a *linkApp) pollLoop() {
	ticker := time.NewTicker(2500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-a.stopPoll:
			return
		case <-ticker.C:
			st := a.daemon.Store.Snapshot()
			sh := a.daemon.Sharer.Status()
			tmSum := a.daemon.Telemetry.Summary()
			poolSum := a.daemon.AccountPoolSummary()
			mygo.RunOnMain(func() {
				changed := st.Mode != a.snap.Mode ||
					st.MaskingEnabled != a.snap.MaskingEnabled ||
					st.EnterpriseLock != a.snap.EnterpriseLock ||
					st.DevDebugMode != a.snap.DevDebugMode ||
					st.AccountEmail != a.snap.AccountEmail ||
					len(st.Accounts) != len(a.snap.Accounts) ||
					len(st.SwitchHistory) != len(a.snap.SwitchHistory) ||
					len(st.LocalProviders) != len(a.snap.LocalProviders) ||
					len(st.InstalledPlugins) != len(a.snap.InstalledPlugins) ||
					tmSum.TotalRequests != a.telemetrySum.TotalRequests ||
					poolSum.RemainingTokens != a.poolSummary.RemainingTokens ||
					poolSum.ActiveAccountID != a.poolSummary.ActiveAccountID ||
					sh.Running != a.sharing.Running ||
					sh.Draining != a.sharing.Draining ||
					sh.ActiveStreams != a.sharing.ActiveStreams ||
					sh.ServedRequests != a.sharing.ServedRequests ||
					sh.LastError != a.sharing.LastError
				if changed {
					a.reloadStateLocked()
					a.refreshTray()
					if a.win != nil {
						a.win.Invalidate()
					}
				}
			})
		}
	}
}

// --- Direct Daemon Actions (In-Process, Zero HTTP Overhead) ---

func (a *linkApp) notify(msg string) {
	a.pendingToast = msg
	a.lastBanner = msg
	a.lastErr = ""
}

func (a *linkApp) notifyErr(err error) {
	if err == nil {
		return
	}
	a.lastErr = err.Error()
	a.pendingToast = "操作失败：" + err.Error()
}

func (a *linkApp) setMode(m store.LinkMode) {
	err := a.daemon.Store.Update(func(s *store.State) error {
		s.Mode = m
		return nil
	})
	if err != nil {
		a.notifyErr(err)
	} else {
		a.reloadStateLocked()
		a.refreshTray()
		a.notify("运行模式已切换为：" + modeLabel(m))
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *linkApp) setMaskingEnabled(on bool) {
	err := a.daemon.Store.Update(func(s *store.State) error {
		if !on && s.EnterpriseLock {
			return fmt.Errorf("企业合规锁已开启，禁止关闭双向隐私脱敏")
		}
		s.MaskingEnabled = on
		a.daemon.Masking.SetEnabled(s.MaskingEnabled, s.MaskingWords)
		return nil
	})
	if err != nil {
		a.notifyErr(err)
	} else {
		a.reloadStateLocked()
		a.refreshTray()
		if on {
			a.notify("全局双向隐私脱敏已开启")
		} else {
			a.notify("全局双向隐私脱敏已关闭")
		}
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *linkApp) setDevDebugMode(on bool) {
	err := a.daemon.Store.Update(func(s *store.State) error {
		if on && s.EnterpriseLock {
			return fmt.Errorf("企业合规锁已开启，禁止启用本地开发者调试模式")
		}
		s.DevDebugMode = on
		return nil
	})
	if err != nil {
		a.notifyErr(err)
	} else {
		a.reloadStateLocked()
		if on {
			a.notify("本地开发者调试模式已开启（侧载插件仅限本机自用，禁止共享）")
		} else {
			a.notify("本地开发者调试模式已关闭")
		}
	}
}

func (a *linkApp) cloudLoginAsync() {
	if a.busy {
		return
	}
	cloudURL := strings.TrimSpace(a.loginCloudURL)
	email := strings.TrimSpace(a.loginEmail)
	pass := a.loginPassword
	devName := strings.TrimSpace(a.loginDeviceName)
	if cloudURL == "" || email == "" || pass == "" {
		a.notifyErr(fmt.Errorf("请填写云端中转站地址、账号邮箱和密码"))
		return
	}
	a.busy = true
	a.busyLabel = "正在登录 OwlayAI 云端并绑定设备..."
	a.lastErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := a.daemon.LoginCloudAccount(ctx, cloudURL, email, pass, devName, "")
		var cat pluginmgr.CloudCatalogResponse
		if err == nil {
			cat, _ = a.daemon.Plugins.FetchCloudCatalog(ctx)
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			if err != nil {
				a.notifyErr(err)
				return
			}
			a.loginPassword = ""
			if len(cat.Plugins) > 0 {
				a.catalog = cat.Plugins
				a.catalogKey = cat.PublicKey
			}
			a.lastSyncAt = time.Now()
			a.reloadStateLocked()
			a.refreshTray()
			a.notify("已登录 OwlayAI 云端账号：" + a.snap.AccountEmail)
		})
	}()
}

func (a *linkApp) cloudLogout() {
	_ = a.daemon.Sharer.StopGracefully(2 * time.Second)
	_ = a.daemon.Store.Update(func(s *store.State) error {
		s.LinkToken = ""
		s.DeviceID = ""
		s.AccountEmail = ""
		s.ActiveWorkspaceID = ""
		s.EnterpriseLock = false
		return nil
	})
	a.reloadStateLocked()
	a.refreshTray()
	a.notify("已解除云端账号绑定（本地网关继续可用）")
}

func (a *linkApp) syncCloudAsync() {
	if a.busy {
		return
	}
	a.busy = true
	a.busyLabel = "正在同步云端策略与签名插件库..."
	a.lastErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, syncErr := a.daemon.SyncCloud(ctx)
		cat, catErr := a.daemon.Plugins.FetchCloudCatalog(ctx)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			if len(cat.Plugins) > 0 {
				a.catalog = cat.Plugins
				a.catalogKey = cat.PublicKey
			}
			a.reloadStateLocked()
			a.refreshTray()
			if syncErr != nil {
				a.notifyErr(syncErr)
				return
			}
			if catErr != nil {
				a.notify("云端策略已同步（插件库拉取提示：" + catErr.Error() + "）")
				return
			}
			a.lastSyncAt = time.Now()
			a.notify(fmt.Sprintf("云端策略同步成功，拉取到 %d 个签名插件", len(a.catalog)))
		})
	}()
}

func (a *linkApp) fetchCatalogAsync() {
	if a.busy {
		return
	}
	a.busy = true
	a.busyLabel = "正在从 OwlayAI 云端拉取 Ed25519 签名插件库..."
	a.lastErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cat, err := a.daemon.Plugins.FetchCloudCatalog(ctx)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			if err != nil {
				a.notifyErr(err)
				return
			}
			a.catalog = cat.Plugins
			a.catalogKey = cat.PublicKey
			a.reloadStateLocked()
			a.notify(fmt.Sprintf("已获取云端签名插件库（%d 个插件）", len(cat.Plugins)))
		})
	}()
}

func (a *linkApp) installCloudPluginAsync(pluginID string) {
	if a.busy {
		return
	}
	a.busy = true
	a.busyLabel = "正在校验 Ed25519 签名并安装 " + pluginID + "..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		m, err := a.daemon.Plugins.InstallFromCloud(ctx, pluginID)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			if err != nil {
				a.notifyErr(err)
				return
			}
			a.reloadStateLocked()
			a.notify(fmt.Sprintf("验签通过并已安装：%s (%s)", m.Name, m.Version))
		})
	}()
}

func (a *linkApp) installDevPlugin() {
	path := strings.TrimSpace(a.devPluginPath)
	if path == "" {
		a.notifyErr(fmt.Errorf("请输入本地插件文件绝对路径（如 E:\\plugins\\my-plugin.mjs）"))
		return
	}
	models := splitCSV(a.devPluginModels)
	m, err := a.daemon.Plugins.InstallLocalDev(strings.TrimSpace(a.devPluginID), strings.TrimSpace(a.devPluginName), path, models)
	if err != nil {
		a.notifyErr(err)
		return
	}
	a.devPluginID, a.devPluginName, a.devPluginPath, a.devPluginModels = "", "", "", ""
	a.reloadStateLocked()
	a.notify("本地开发调试插件已侧载：" + m.ID + "（仅本机自用）")
}

func (a *linkApp) saveNewProvider() {
	id := strings.TrimSpace(a.newProvID)
	name := strings.TrimSpace(a.newProvName)
	baseURL := strings.TrimSpace(a.newProvBaseURL)
	models := splitCSV(a.newProvModels)
	if name == "" || baseURL == "" || len(models) == 0 {
		a.notifyErr(fmt.Errorf("请填写供应商名称、Base URL 以及至少一个模型名称"))
		return
	}
	if id == "" {
		id = "prov-" + strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	}
	lp := store.LocalProvider{
		ID:             id,
		Name:           name,
		PluginID:       strings.TrimSpace(a.newProvPluginID),
		PluginTrust:    seams.TrustCloudSigned,
		DriverID:       a.newProvDriver,
		WireProtocol:   seams.WireProtocol(a.newProvProto),
		BaseURL:        baseURL,
		APIKey:         strings.TrimSpace(a.newProvAPIKey),
		Models:         models,
		Priority:       10,
		QuotaRemaining: 1.0,
		Enabled:        true,
	}
	err := a.daemon.Store.Update(func(s *store.State) error {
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
		a.notifyErr(err)
		return
	}
	a.addProvOpen = false
	a.newProvID, a.newProvName, a.newProvBaseURL, a.newProvAPIKey, a.newProvModels, a.newProvPluginID = "", "", "", "", "", ""
	a.reloadStateLocked()
	a.notify("已保存本地供应商：" + lp.Name)
}

func (a *linkApp) toggleProviderEnabled(id string, enabled bool) {
	_ = a.daemon.Store.Update(func(s *store.State) error {
		for i := range s.LocalProviders {
			if s.LocalProviders[i].ID == id {
				s.LocalProviders[i].Enabled = enabled
				break
			}
		}
		return nil
	})
	a.reloadStateLocked()
}

func (a *linkApp) deleteProvider(id string) {
	_ = a.daemon.Store.Update(func(s *store.State) error {
		next := make([]store.LocalProvider, 0, len(s.LocalProviders))
		for _, lp := range s.LocalProviders {
			if lp.ID != id {
				next = append(next, lp)
			}
		}
		s.LocalProviders = next
		return nil
	})
	a.reloadStateLocked()
	a.notify("已移除本地供应商：" + id)
}

func (a *linkApp) wireAgent(agentID string) {
	adp, ok := a.daemon.Adapters[agentID]
	if !ok {
		return
	}
	model := strings.TrimSpace(a.agentModelDraft[agentID])
	if _, err := a.daemon.WireAgentWithModels(context.Background(), agentID, model); err != nil {
		a.notifyErr(err)
		return
	}
	a.reloadStateLocked()
	a.notify(fmt.Sprintf("%s 已一键托管并同步 %d 个分组模型 (%s)", adp.DisplayName(), a.totalGroupedModelCount(), a.snap.ListenAddr))
}

func (a *linkApp) syncAllWiredAgentModels() {
	n := a.daemon.SyncWiredAgents(context.Background())
	a.reloadStateLocked()
	if n == 0 {
		a.notify("暂无已托管的 Agent 需要同步，点击「拉起启动」或「仅托管」即可同步全部模型")
		return
	}
	a.notify(fmt.Sprintf("已将 %d 组共 %d 个模型同步到 %d 个已托管 Agent", len(a.modelGroups), a.totalGroupedModelCount(), n))
}

func (a *linkApp) openModelPickerForAgent(agentID string) {
	a.reloadStateLocked()
	a.modelPickerAgentID = agentID
	a.modelPickerQuery = ""
	a.modelPickerCustom = a.agentModelDraft[agentID]
	a.modelPickerOpen = true
}

func (a *linkApp) selectModelForAgent(agentID, modelID string) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return
	}
	a.agentModelDraft[agentID] = modelID
	a.modelPickerOpen = false
	// If this agent is already wired, immediately sync its updated default model & grouped catalog!
	for _, ag := range a.agents {
		if ag.AgentID == agentID && ag.Wired {
			_, _ = a.daemon.WireAgentWithModels(context.Background(), agentID, modelID)
			break
		}
	}
	a.reloadStateLocked()
	a.notify("已切换目标模型：" + modelID)
}

func (a *linkApp) disconnectAgent(agentID string) {
	adp, ok := a.daemon.Adapters[agentID]
	if !ok {
		return
	}
	if _, err := a.daemon.DisconnectAgent(context.Background(), agentID); err != nil {
		a.notifyErr(err)
		return
	}
	a.reloadStateLocked()
	a.refreshTray()
	a.notify(fmt.Sprintf("%s 已按备份原样恢复原始配置", adp.DisplayName()))
}

func (a *linkApp) restoreAllAgents() {
	n, err := a.daemon.DisconnectAllAgents(context.Background())
	if err != nil {
		a.notifyErr(err)
		return
	}
	a.reloadStateLocked()
	a.refreshTray()
	if n == 0 {
		a.notify("当前没有需要恢复的已托管客户端配置")
		return
	}
	a.notify(fmt.Sprintf("已原样恢复全部 %d 个客户端的原始配置文件", n))
}

func (a *linkApp) backedUpAgentCount() int {
	n := 0
	for _, ag := range a.agents {
		if ag.HasBackup {
			n++
		}
	}
	return n
}

func (a *linkApp) startSharingAsync() {
	if a.busy {
		return
	}
	maxConc, _ := strconv.Atoi(strings.TrimSpace(a.shareMaxConc))
	tokenCap, _ := strconv.ParseInt(strings.TrimSpace(a.shareTokenCap), 10, 64)
	paceMs, _ := strconv.ParseInt(strings.TrimSpace(a.sharePaceMs), 10, 64)
	if maxConc <= 0 {
		maxConc = 2
	}
	if tokenCap <= 0 {
		tokenCap = 500_000
	}
	if paceMs < 0 {
		paceMs = 500
	}
	_ = a.daemon.Store.Update(func(s *store.State) error {
		s.Share.MaxConcurrency = maxConc
		s.Share.HourlyTokenCap = tokenCap
		s.Share.PaceMillis = paceMs
		return nil
	})
	a.busy = true
	a.busyLabel = "正在建立 WSS 反向加密隧道上线共享节点..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.daemon.Sharer.Start(ctx)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			a.reloadStateLocked()
			a.refreshTray()
			if err != nil {
				a.notifyErr(err)
				return
			}
			a.notify("P2P 共享算力节点已上线，凭证 100% 保留在本机")
		})
	}()
}

func (a *linkApp) stopSharingAsync() {
	if a.busy {
		return
	}
	a.busy = true
	a.busyLabel = "正在发送 DRAIN 排空指令，等待在途流式响应结束..."
	go func() {
		_ = a.daemon.Sharer.StopGracefully(5 * time.Second)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			a.reloadStateLocked()
			a.refreshTray()
			a.notify("共享节点已优雅排空并安全下线")
		})
	}()
}

func (a *linkApp) addMaskingWord() {
	word := strings.TrimSpace(a.newMaskWord)
	if word == "" {
		return
	}
	_ = a.daemon.Store.Update(func(s *store.State) error {
		if !slices.Contains(s.MaskingWords, word) {
			s.MaskingWords = append(s.MaskingWords, word)
		}
		a.daemon.Masking.SetEnabled(s.MaskingEnabled, s.MaskingWords)
		return nil
	})
	a.newMaskWord = ""
	a.reloadStateLocked()
	a.notify("已添加自定义脱敏敏感词：" + word)
}

func (a *linkApp) removeMaskingWord(word string) {
	_ = a.daemon.Store.Update(func(s *store.State) error {
		next := make([]string, 0, len(s.MaskingWords))
		for _, w := range s.MaskingWords {
			if w != word {
				next = append(next, w)
			}
		}
		s.MaskingWords = next
		a.daemon.Masking.SetEnabled(s.MaskingEnabled, s.MaskingWords)
		return nil
	})
	a.reloadStateLocked()
}

func (a *linkApp) setDefaultGroup(name string) {
	_ = a.daemon.Store.Update(func(s *store.State) error {
		s.DefaultGroup = name
		return nil
	})
	a.reloadStateLocked()
	a.notify("默认路由分组已切换为：" + name)
}

func (a *linkApp) saveNewGroup() {
	name := strings.TrimSpace(a.newGroupName)
	provs := splitCSV(a.newGroupProvs)
	if name == "" || len(provs) == 0 {
		a.notifyErr(fmt.Errorf("请填写分组名称和供应商 ID 列表（可包含 cloud）"))
		return
	}
	grp := store.RoutingGroup{
		Name:        name,
		Strategy:    seams.RoutingStrategy(a.newGroupStrat),
		ProviderIDs: provs,
	}
	_ = a.daemon.Store.Update(func(s *store.State) error {
		for i := range s.RoutingGroups {
			if s.RoutingGroups[i].Name == grp.Name {
				s.RoutingGroups[i] = grp
				return nil
			}
		}
		s.RoutingGroups = append(s.RoutingGroups, grp)
		return nil
	})
	a.addGroupOpen = false
	a.newGroupName = ""
	a.newGroupProvs = "cloud"
	a.reloadStateLocked()
	a.notify("已保存路由分组：" + grp.Name)
}

func (a *linkApp) deleteGroup(name string) {
	if name == "default" {
		a.notifyErr(fmt.Errorf("默认分组 default 不可删除"))
		return
	}
	_ = a.daemon.Store.Update(func(s *store.State) error {
		next := make([]store.RoutingGroup, 0, len(s.RoutingGroups))
		for _, g := range s.RoutingGroups {
			if g.Name != name {
				next = append(next, g)
			}
		}
		s.RoutingGroups = next
		if s.DefaultGroup == name {
			s.DefaultGroup = "default"
		}
		return nil
	})
	a.reloadStateLocked()
	a.notify("已删除路由分组：" + name)
}

func (a *linkApp) applyProfile(name string) {
	err := a.daemon.Store.Update(func(s *store.State) error {
		prof, ok := s.Profiles[name]
		if !ok {
			return fmt.Errorf("未找到情景档案 %s", name)
		}
		if prof.Mode != "" {
			s.Mode = prof.Mode
		}
		if prof.DefaultGroup != "" {
			s.DefaultGroup = prof.DefaultGroup
		}
		s.MaskingEnabled = prof.MaskingEnable || s.EnterpriseLock
		a.daemon.Masking.SetEnabled(s.MaskingEnabled, s.MaskingWords)
		return nil
	})
	if err != nil {
		a.notifyErr(err)
		return
	}
	a.reloadStateLocked()
	a.refreshTray()
	a.notify("已应用情景档案：" + name)
}

// --- Display helpers ---

func modeLabel(m store.LinkMode) string {
	switch m {
	case store.ModeLocal:
		return "纯本地模式"
	case store.ModeCloud:
		return "云端直连"
	case store.ModeHybrid:
		return "云地混编"
	default:
		return string(m)
	}
}

func strategyLabel(s seams.RoutingStrategy) string {
	switch s {
	case seams.StrategySmart:
		return "smart（智能综合）"
	case seams.StrategyOrder:
		return "order（优先级顺位）"
	case seams.StrategyPace:
		return "pace（节奏限速护号）"
	case seams.StrategyRotate:
		return "rotate（轮询均衡）"
	case seams.StrategyUsage:
		return "usage（余量优先）"
	case seams.StrategySticky:
		return "sticky（缓存粘性亲和）"
	default:
		return string(s)
	}
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (a *linkApp) wiredAgentCount() int {
	n := 0
	for _, ag := range a.agents {
		if ag.Wired {
			n++
		}
	}
	return n
}

func (a *linkApp) enabledProviderCount() int {
	n := 0
	for _, lp := range a.snap.LocalProviders {
		if lp.Enabled {
			n++
		}
	}
	return n
}

// --- Telemetry, Multi-Account Pool & Direct Agent Launcher Actions ---

func (a *linkApp) clearTelemetry() {
	a.daemon.Telemetry.Clear()
	a.reloadStateLocked()
	a.notify("调用统计记录已清空")
}

func (a *linkApp) loginCloudAccountModalAsync() {
	if a.busy {
		return
	}
	cloudURL := strings.TrimSpace(a.acctCloudURL)
	email := strings.TrimSpace(a.acctEmail)
	pass := a.acctPassword
	alias := strings.TrimSpace(a.acctAlias)
	if cloudURL == "" || email == "" || pass == "" {
		a.notifyErr(fmt.Errorf("请填写中转站地址、账号邮箱和密码"))
		return
	}
	a.busy = true
	a.busyLabel = "正在登录云端账号并拉取实时额度..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		slot, err := a.daemon.LoginCloudAccount(ctx, cloudURL, email, pass, a.loginDeviceName, alias)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			if err != nil {
				a.notifyErr(err)
				return
			}
			a.acctPassword = ""
			a.acctAlias = ""
			a.addAcctOpen = false
			a.reloadStateLocked()
			a.refreshTray()
			a.notify(fmt.Sprintf("账号 %s 已登录并加入统一额度池（余额 $%.2f）", slot.Label, float64(slot.BalanceMicro)/1_000_000.0))
		})
	}()
}

func (a *linkApp) saveProviderAccountModal() {
	alias := strings.TrimSpace(a.acctAlias)
	baseURL := strings.TrimSpace(a.acctBaseURL)
	apiKey := strings.TrimSpace(a.acctAPIKey)
	if alias == "" || baseURL == "" || apiKey == "" {
		a.notifyErr(fmt.Errorf("请填写账号名称、Base URL 和 API Key / Token"))
		return
	}
	quotaTotal, _ := strconv.ParseInt(strings.TrimSpace(a.acctQuotaTotal), 10, 64)
	if quotaTotal <= 0 {
		quotaTotal = 2_000_000
	}
	balUSD, _ := strconv.ParseFloat(strings.TrimSpace(a.acctBalanceUSD), 64)
	balMicro := int64(max(0.0, balUSD) * 1_000_000.0)
	models := splitCSV(a.acctModels)
	if len(models) == 0 {
		models = []string{"*"}
	}
	slot, err := a.daemon.AddProviderAccount(store.AccountSlot{
		Kind:                 store.AccountAPIProvider,
		Label:                alias,
		Email:                strings.TrimSpace(a.acctEmail),
		Tier:                 "Pro",
		ProviderName:         strings.TrimSpace(a.acctProviderName),
		BaseURL:              baseURL,
		Token:                apiKey,
		WireProtocol:         seams.WireProtocol(a.acctProto),
		Models:               models,
		BalanceMicro:         balMicro,
		QuotaTotalTokens:     quotaTotal,
		QuotaRemainingTokens: quotaTotal,
	})
	if err != nil {
		a.notifyErr(err)
		return
	}
	a.acctAlias, a.acctAPIKey = "", ""
	a.addAcctOpen = false
	a.reloadStateLocked()
	a.refreshTray()
	a.notify("账号已加入统一额度池：" + slot.Label)
}

func (a *linkApp) refreshAllAccountsAsync() {
	if a.busy {
		return
	}
	a.busy = true
	a.busyLabel = "正在同步全部已登录账号实时额度..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		n, err := a.daemon.RefreshAllAccountQuotas(ctx)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			a.reloadStateLocked()
			a.refreshTray()
			if err != nil {
				a.notify(fmt.Sprintf("已刷新 %d 个账号，部分提示：%s", n, err.Error()))
				return
			}
			a.notify(fmt.Sprintf("全部 %d 个账号实时额度已刷新", n))
		})
	}()
}

func (a *linkApp) setPrimaryAccount(id string) {
	if err := a.daemon.SetActiveAccount(id, "用户在统一额度池手动设为主力"); err != nil {
		a.notifyErr(err)
		return
	}
	a.reloadStateLocked()
	a.refreshTray()
	a.notify("已切换当前主力账号：" + a.poolSummary.ActiveAccountLabel)
}

func (a *linkApp) toggleAccountEnabled(id string, enabled bool) {
	a.daemon.ToggleAccountEnabled(id, enabled)
	a.reloadStateLocked()
	a.refreshTray()
}

func (a *linkApp) resetAccountQuota(id string) {
	a.daemon.ResetAccountQuota(id)
	a.reloadStateLocked()
	a.notify("已重置该账号本周期剩余 Token 额度")
}

func (a *linkApp) deleteAccount(id string) {
	a.daemon.DeleteAccount(id)
	a.reloadStateLocked()
	a.refreshTray()
	a.notify("已从登录列表移除该账号")
}

func (a *linkApp) saveAutoSwitch(cfg store.AutoSwitchConfig) {
	a.daemon.UpdateAutoSwitch(cfg)
	a.reloadStateLocked()
	a.notify("自动切号策略已实时生效")
}

func (a *linkApp) saveLaunchWorkDir(dir string) {
	a.launchWorkDir = dir
	_ = a.daemon.Store.Update(func(s *store.State) error {
		s.LaunchWorkDir = dir
		return nil
	})
}

func (a *linkApp) pickLaunchWorkDirAsync() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择 Coding Agent 启动项目目录",
			DefaultPath: a.launchWorkDir,
			Directory:   true,
		})
		if err != nil || len(paths) == 0 || a.win == nil {
			return
		}
		dir := paths[0]
		a.win.Update(func() {
			a.saveLaunchWorkDir(dir)
			a.notify("项目工作目录已更新：" + dir)
		})
	}()
}

func (a *linkApp) pickCustomAgentBinaryAsync(agentID string) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  "选择 " + agentID + " 本地可执行程序 (.exe / .cmd / .lnk)",
		})
		if err != nil || len(paths) == 0 || a.win == nil {
			return
		}
		chosen := paths[0]
		a.win.Update(func() {
			_ = a.daemon.Store.Update(func(s *store.State) error {
				if s.AgentCustomPaths == nil {
					s.AgentCustomPaths = make(map[string]string)
				}
				s.AgentCustomPaths[agentID] = chosen
				return nil
			})
			a.reloadStateLocked()
			a.notify("已绑定程序路径：" + chosen)
		})
	}()
}

// launchAgent auto-wires the agent config with the full live grouped model catalog
// and launches in auto mode (Desktop or CLI).
func (a *linkApp) launchAgent(agentID string) {
	a.launchAgentWithMode(agentID, launcher.LaunchModeAuto)
}

func (a *linkApp) launchAgentWithMode(agentID string, mode launcher.LaunchMode) {
	gatewayURL := "http://" + a.snap.ListenAddr
	model := strings.TrimSpace(a.agentModelDraft[agentID])
	if _, ok := a.daemon.Adapters[agentID]; ok {
		model = a.daemon.BestDefaultModel(context.Background(), model)
		a.agentModelDraft[agentID] = model
		_, _ = a.daemon.WireAgentWithModels(context.Background(), agentID, model)
	}
	customPath := ""
	if a.snap.AgentCustomPaths != nil {
		customPath = a.snap.AgentCustomPaths[agentID]
	}
	res, err := launcher.Launch(launcher.LaunchRequest{
		AgentID:    agentID,
		Mode:       mode,
		CustomPath: customPath,
		GatewayURL: gatewayURL,
		APIKey:     "mtsec-local-link",
		Model:      model,
		WorkDir:    a.launchWorkDir,
		DataDir:    a.daemon.Store.Dir(),
	})
	if err != nil {
		a.notifyErr(err)
		return
	}
	a.reloadStateLocked()
	if agentID == "terminal" {
		a.notify(fmt.Sprintf("已通过 %s 打开预配置 API 终端（自动接入 %s）", res.Terminal, gatewayURL))
		return
	}
	spec, _ := launcher.SpecByID(agentID)
	if res.Launched == launcher.LaunchModeDesktop {
		a.notify(fmt.Sprintf("已拉起 %s 客户端（%s），Link 分组模型已自动配置就绪", spec.DisplayName, res.Terminal))
		return
	}
	if res.FoundBin {
		a.notify(fmt.Sprintf("已通过 %s 拉起 %s CLI（已接入 %s）", res.Terminal, spec.DisplayName, gatewayURL))
	} else {
		a.notify(fmt.Sprintf("已打开预配置 %s 终端（环境变量已就绪，可按提示安装或点击「指定程序」绑定路径）", res.Terminal))
	}
}
