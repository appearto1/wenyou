package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"mtsec/link/internal/daemon"
	"mtsec/link/internal/launcher"
	"mtsec/link/internal/store"
)

// hydrateMagpieBackground silently probes plugin-host v2.1 health and loads the Cloud-managed
// Magpie Plugin Library right after startup so both the Marketplace and Plugin Login modal are instant!
func (a *linkApp) hydrateMagpieBackground() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	health := a.daemon.CheckPluginHostHealth(ctx)
	mp, mpErr := a.daemon.FetchCloudMagpieMarketplace(ctx, false)
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		a.pluginHostHealth = health
		if mpErr == nil && len(mp.Plugins) > 0 {
			a.magpieMarket = mp.Plugins
			a.magpieMarketStats = mp.Stats
			a.catalogKey = mp.PublicKey
		}
		a.reloadStateLocked()
	})
}

func (a *linkApp) probePluginHostAsync() {
	hostURL := strings.TrimSpace(a.pluginHostInput)
	if hostURL != "" {
		a.daemon.SetPluginHostURL(hostURL)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		health := a.daemon.CheckPluginHostHealth(ctx)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.pluginHostHealth = health
			a.reloadStateLocked()
			if health.Healthy {
				a.notify(fmt.Sprintf("Magpie 插件宿主在线：%s (%d 个已缓存包)", health.Runtime, health.InstalledCount))
			} else {
				a.notifyErr(fmt.Errorf("Magpie 插件宿主未连接：%s", health.Error))
			}
		})
	}()
}

func (a *linkApp) fetchMagpieMarketplaceAsync(refresh bool) {
	if a.busy {
		return
	}
	a.busy = true
	a.busyLabel = "正在从 OwlayAI 云端同步 Magpie 插件库..."
	a.lastErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		health := a.daemon.CheckPluginHostHealth(ctx)
		mp, err := a.daemon.FetchCloudMagpieMarketplace(ctx, refresh)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			a.pluginHostHealth = health
			if err != nil {
				a.notifyErr(err)
				return
			}
			a.magpieMarket = mp.Plugins
			a.magpieMarketStats = mp.Stats
			a.catalogKey = mp.PublicKey
			a.reloadStateLocked()
			a.notify(fmt.Sprintf("已从云端同步 %d 个 Magpie 插件（全部受云端 Kill-Switch 管控）", len(mp.Plugins)))
		})
	}()
}

func (a *linkApp) installMagpiePluginAsync(item daemon.CloudMarketplaceItem, openLoginAfter bool) {
	if a.busy {
		return
	}
	a.busy = true
	a.busyLabel = "正在安装并初始化 Magpie 插件：" + item.Name + "..."
	a.lastErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		manifest, inspected, err := a.daemon.InstallCloudMagpiePlugin(ctx, item)
		health := a.daemon.CheckPluginHostHealth(ctx)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			a.pluginHostHealth = health
			if err != nil {
				a.notifyErr(err)
				return
			}
			a.reloadStateLocked()
			a.notify(fmt.Sprintf("已安装 Magpie 插件：%s (%s)", manifest.Name, manifest.Version))
			if openLoginAfter {
				a.openPluginAccountLoginWithInspect(manifest.ID, inspected)
			}
		})
	}()
}

func (a *linkApp) uninstallInstalledPlugin(pluginID string) {
	if err := a.daemon.UninstallInstalledPlugin(pluginID); err != nil {
		a.notifyErr(err)
		return
	}
	if a.pluginAuthPluginID == pluginID {
		a.pluginAuthPluginID = ""
		a.pluginInspect = nil
	}
	a.reloadStateLocked()
	a.notify("已卸载插件：" + pluginID)
}

// openAddAccountModal opens the unified 3-tab Account Login modal, defaulting to Tab 0 ("Magpie 插件登录")
// and auto-inspecting the first installed plugin if available.
func (a *linkApp) openAddAccountModal() {
	a.addAcctOpen = true
	a.cancelPluginAuthSession()
	if a.addAcctTab == 0 && len(a.snap.InstalledPlugins) > 0 {
		if a.pluginAuthPluginID == "" {
			a.pluginAuthPluginID = a.snap.InstalledPlugins[0].ID
		}
		if a.pluginInspect == nil || a.pluginInspect.PluginID != a.pluginAuthPluginID {
			a.inspectSelectedPluginAsync(a.pluginAuthPluginID)
		}
	}
}

// openPluginAccountLogin jumps straight into the "通过已安装 Magpie 插件登录订阅账号" tab for a specific plugin!
func (a *linkApp) openPluginAccountLogin(pluginID string) {
	a.openPluginAccountLoginWithInspect(pluginID, nil)
}

func (a *linkApp) openPluginAccountLoginWithInspect(pluginID string, preInspected *daemon.MagpieInspectResult) {
	a.cancelPluginAuthSession()
	a.addAcctOpen = true
	a.addAcctTab = 0
	a.pluginAuthPluginID = pluginID
	a.pluginSubProvIdx = 0
	a.pluginMethodIdx = 0
	a.pluginPromptValues = make(map[string]string)
	a.pluginAPIKey = ""
	a.pluginAlias = ""
	a.pluginAuthCode = ""
	a.pluginInspectErr = ""
	if preInspected != nil {
		a.pluginInspect = preInspected
		a.pluginInspecting = false
		if len(preInspected.Providers) > 0 {
			a.pluginBaseURL = preInspected.Providers[0].BaseURL
		}
		return
	}
	a.inspectSelectedPluginAsync(pluginID)
}

func (a *linkApp) inspectSelectedPluginAsync(pluginID string) {
	if strings.TrimSpace(pluginID) == "" {
		return
	}
	a.cancelPluginAuthSession()
	a.pluginAuthPluginID = pluginID
	a.pluginInspect = nil
	a.pluginInspectErr = ""
	a.pluginInspecting = true
	a.pluginSubProvIdx = 0
	a.pluginMethodIdx = 0
	a.pluginPromptValues = make(map[string]string)
	a.pluginAPIKey = ""
	a.pluginBaseURL = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		res, err := a.daemon.InspectInstalledPlugin(ctx, pluginID, false)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.pluginAuthPluginID != pluginID {
				return
			}
			a.pluginInspecting = false
			if err != nil {
				a.pluginInspectErr = err.Error()
				return
			}
			a.pluginInspect = res
			if len(res.Providers) > 0 {
				a.pluginBaseURL = res.Providers[0].BaseURL
			}
			a.reloadStateLocked()
		})
	}()
}

func (a *linkApp) startPluginAccountLoginAsync() {
	if a.busy || a.pluginInspect == nil || len(a.pluginInspect.Providers) == 0 {
		return
	}
	pIdx := a.pluginSubProvIdx
	if pIdx < 0 || pIdx >= len(a.pluginInspect.Providers) {
		pIdx = 0
	}
	prov := a.pluginInspect.Providers[pIdx]
	mIdx := a.pluginMethodIdx
	if mIdx < 0 || mIdx >= len(prov.Methods) {
		mIdx = 0
	}
	methodIndex := 0
	if len(prov.Methods) > 0 {
		methodIndex = prov.Methods[mIdx].Index
	}

	inputs := make(map[string]string, len(a.pluginPromptValues))
	for k, v := range a.pluginPromptValues {
		inputs[k] = strings.TrimSpace(v)
	}
	quotaTotal, _ := strconv.ParseInt(strings.TrimSpace(a.pluginQuotaTotal), 10, 64)
	if quotaTotal <= 0 {
		quotaTotal = 2_000_000
	}

	req := daemon.MagpieAuthStartInput{
		PluginID:     a.pluginAuthPluginID,
		ProviderID:   prov.ID,
		MethodIndex:  methodIndex,
		Inputs:       inputs,
		AccountLabel: strings.TrimSpace(a.pluginAlias),
		APIKey:       strings.TrimSpace(a.pluginAPIKey),
		BaseURL:      strings.TrimSpace(a.pluginBaseURL),
		QuotaTotal:   quotaTotal,
	}

	a.busy = true
	a.busyLabel = "正在向 Magpie 插件发起登录授权..."
	a.lastErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		sess, err := a.daemon.StartPluginAccountAuth(ctx, req)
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
			if sess.Status == "authorized" && sess.Account != nil {
				a.pluginSession = nil
				a.pluginAPIKey = ""
				a.pluginAlias = ""
				a.addAcctOpen = false
				a.reloadStateLocked()
				a.refreshTray()
				a.notify("插件账号登录成功并加入额度池：" + sess.Account.Label)
				return
			}
			a.pluginSession = sess
			if sess.URL != "" {
				_ = mygo.Shell.OpenExternal(sess.URL)
				a.notify("已在浏览器打开授权页面，完成登录后将自动同步到额度池")
			}
			if sess.Mode != "code" && sess.SessionID != "" {
				a.startPluginAuthPoller(sess.SessionID)
			}
		})
	}()
}

func (a *linkApp) startPluginAuthPoller(sessionID string) {
	a.stopPluginAuthPoller()
	stopCh := make(chan struct{})
	a.pluginPollStop = stopCh
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		deadline := time.Now().Add(5 * time.Minute)
		for {
			select {
			case <-stopCh:
				return
			case <-a.stopPoll:
				return
			case <-ticker.C:
				if time.Now().After(deadline) {
					if a.win != nil {
						a.win.Update(func() {
							if a.pluginSession != nil && a.pluginSession.SessionID == sessionID {
								a.pluginSession.Status = "expired"
								a.pluginSession.Error = "授权等待超时，请重新发起登录"
							}
						})
					}
					return
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				res, err := a.daemon.PollPluginAccountAuth(ctx, sessionID)
				cancel()
				if err != nil {
					continue
				}
				if res.Status == "authorized" && res.Account != nil {
					if a.win != nil {
						a.win.Update(func() {
							a.stopPluginAuthPoller()
							a.pluginSession = nil
							a.pluginAlias = ""
							a.pluginAPIKey = ""
							a.addAcctOpen = false
							a.reloadStateLocked()
							a.refreshTray()
							a.notify("🎉 Magpie 订阅账号登录成功：" + res.Account.Label)
						})
					}
					return
				}
				if res.Status == "failed" || res.Status == "expired" {
					if a.win != nil {
						a.win.Update(func() {
							a.stopPluginAuthPoller()
							a.pluginSession = res
							if res.Error != "" {
								a.notifyErr(fmt.Errorf("%s", res.Error))
							}
						})
					}
					return
				}
			}
		}
	}()
}

func (a *linkApp) submitPluginAuthCodeAsync() {
	if a.busy || a.pluginSession == nil {
		return
	}
	sid := a.pluginSession.SessionID
	code := strings.TrimSpace(a.pluginAuthCode)
	if code == "" {
		a.notifyErr(fmt.Errorf("请粘贴浏览器回调页面中的授权码"))
		return
	}
	a.busy = true
	a.busyLabel = "正在提交授权码完成插件登录..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := a.daemon.SubmitPluginAccountAuthCode(ctx, sid, code)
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
			a.stopPluginAuthPoller()
			a.pluginSession = nil
			a.pluginAuthCode = ""
			a.pluginAlias = ""
			a.addAcctOpen = false
			a.reloadStateLocked()
			a.refreshTray()
			if res.Account != nil {
				a.notify("🎉 Magpie 订阅账号登录成功：" + res.Account.Label)
			} else {
				a.notify("插件登录已完成")
			}
		})
	}()
}

func (a *linkApp) stopPluginAuthPoller() {
	if a.pluginPollStop != nil {
		close(a.pluginPollStop)
		a.pluginPollStop = nil
	}
}

func (a *linkApp) cancelPluginAuthSession() {
	a.stopPluginAuthPoller()
	a.pluginSession = nil
	a.pluginAuthCode = ""
}

func (a *linkApp) checkinAccountAsync(accountID string) {
	if a.busy {
		return
	}
	a.busy = true
	a.busyLabel = "正在执行 Magpie 插件每日签到..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		msg, err := a.daemon.RunMagpieAccountCheckin(ctx, accountID)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busy = false
			a.busyLabel = ""
			a.reloadStateLocked()
			if err != nil {
				a.notifyErr(err)
				return
			}
			a.notify(msg)
		})
	}()
}

func (a *linkApp) filteredMagpieMarket() []daemon.CloudMarketplaceItem {
	q := strings.ToLower(strings.TrimSpace(a.marketQuery))
	installedSet := make(map[string]bool, len(a.snap.InstalledPlugins))
	for _, pl := range a.snap.InstalledPlugins {
		installedSet[pl.ID] = true
	}
	var out []daemon.CloudMarketplaceItem
	for _, it := range a.magpieMarket {
		// Focus on provider/subscription/official_vendor plugins (plus any matching search query)
		if q == "" && it.Category != "provider" && it.Category != "official_vendor" && it.Category != "middleware" && a.marketCategory == "all" {
			continue
		}
		switch a.marketCategory {
		case "oauth":
			if it.AuthMode != "oauth" {
				continue
			}
		case "official_vendor":
			if it.Category != "official_vendor" {
				continue
			}
		case "community":
			if !it.Community {
				continue
			}
		case "installed":
			if !installedSet[it.ID] {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(it.Name + " " + it.ID + " " + it.Package + " " + it.DescriptionZH + " " + it.Description + " " + strings.Join(it.Models, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func formatCompactUsers(n int) string {
	switch {
	case n >= 10000:
		return fmt.Sprintf("%.1fW", float64(n)/10000.0)
	case n >= 1000:
		return fmt.Sprintf("%.1fK", float64(n)/1000.0)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// --- Studio v5: Per-Plugin Detail Governance, Model Testing, File Import & Compliant Client Profiles ---

func (a *linkApp) openPluginDetail(pluginID string) {
	if strings.TrimSpace(pluginID) == "" {
		return
	}
	if a.nav != "plugin_detail" {
		a.pluginDetailReturnNav = a.nav
	}
	if a.pluginDetailReturnNav == "" {
		a.pluginDetailReturnNav = "providers"
	}
	a.pluginDetailID = pluginID
	a.pluginDetailDraft = clonePluginConfig(a.daemon.GetPluginConfig(pluginID))
	a.pluginDetailDirty = false
	a.pluginDetailNewModel = ""
	a.pluginDetailTestRes = nil
	a.pluginDetailTesting = false
	a.pluginDetailInspectErr = ""
	a.pluginDetailExpandedFam = make(map[string]bool)
	a.nav = "plugin_detail"

	// Reuse existing inspect cache if matching, otherwise inspect asynchronously
	if a.pluginDetailInspect != nil && a.pluginDetailInspect.PluginID == pluginID {
		a.pluginDetailInspecting = false
		return
	}
	a.pluginDetailInspect = nil
	a.pluginDetailInspecting = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		res, err := a.daemon.InspectInstalledPlugin(ctx, pluginID, false)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.pluginDetailID != pluginID {
				return
			}
			a.pluginDetailInspecting = false
			if err != nil {
				a.pluginDetailInspectErr = err.Error()
				return
			}
			a.pluginDetailInspect = res
			a.reloadStateLocked()
		})
	}()
}

func (a *linkApp) closePluginDetail() {
	ret := a.pluginDetailReturnNav
	if ret == "" || ret == "plugin_detail" {
		ret = "providers"
	}
	a.nav = ret
}

func (a *linkApp) savePluginDetail() {
	if a.pluginDetailID == "" {
		return
	}
	cfg := clonePluginConfig(a.pluginDetailDraft)
	if err := a.daemon.SavePluginConfig(context.Background(), a.pluginDetailID, cfg); err != nil {
		a.notifyErr(err)
		return
	}
	a.pluginDetailDirty = false
	a.reloadStateLocked()
	a.refreshTray()
	a.notify("插件设置已保存并同步到所有已托管 Coding Agent")
}

func (a *linkApp) refreshPluginDetailModelsAsync() {
	if a.busy || a.pluginDetailID == "" {
		return
	}
	pid := a.pluginDetailID
	// Save current options first so plugin-host honors e.g. free_only during refresh!
	_ = a.daemon.SavePluginConfig(context.Background(), pid, clonePluginConfig(a.pluginDetailDraft))
	a.pluginDetailDirty = false
	a.busy = true
	a.busyLabel = "正在从插件重新获取模型列表..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		models, err := a.daemon.RefreshPluginModels(ctx, pid)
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
			a.pluginDetailDraft = clonePluginConfig(a.daemon.GetPluginConfig(pid))
			a.reloadStateLocked()
			a.notify(fmt.Sprintf("已重新获取 %d 个插件模型并同步到 Agent", len(models)))
		})
	}()
}

func (a *linkApp) testPluginModelAsync(pluginID, modelID string) {
	if a.pluginDetailTesting || strings.TrimSpace(modelID) == "" {
		return
	}
	// If testing from plugin detail and user has unsaved edits, save first so routing honors them!
	if a.nav == "plugin_detail" && a.pluginDetailID == pluginID && a.pluginDetailDirty {
		_ = a.daemon.SavePluginConfig(context.Background(), pluginID, clonePluginConfig(a.pluginDetailDraft))
		a.pluginDetailDirty = false
	}
	a.pluginDetailTesting = true
	a.pluginDetailTestRes = nil
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 28*time.Second)
		defer cancel()
		res := a.daemon.TestPluginModel(ctx, pluginID, modelID)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.pluginDetailTesting = false
			a.pluginDetailTestRes = &res
			a.reloadStateLocked()
			if res.OK {
				a.notify(fmt.Sprintf("✓ %s 连通正常 (%dms)", res.ModelID, res.LatencyMs))
			} else {
				a.notifyErr(fmt.Errorf("%s 测试失败：%s", res.ModelID, res.Error))
			}
		})
	}()
}

func (a *linkApp) importPluginAccountFileAsync(pluginID string) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  "选择账号凭证文件 (.json)",
		})
		if err != nil || len(paths) == 0 || a.win == nil {
			return
		}
		chosen := paths[0]
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		slot, impErr := a.daemon.ImportPluginAccountFromFile(ctx, pluginID, "", chosen, "")
		a.win.Update(func() {
			if impErr != nil {
				a.notifyErr(impErr)
				return
			}
			a.reloadStateLocked()
			a.refreshTray()
			a.notify("已从文件导入账号：" + slot.Label)
		})
	}()
}

func (a *linkApp) setAgentExportGrouping(mode string) {
	if err := a.daemon.SetAgentExportGrouping(mode); err != nil {
		a.notifyErr(err)
		return
	}
	a.reloadStateLocked()
	if mode == "family" {
		a.notify("已切换为「按模型厂商聚合」并同步到已托管 Coding Agent")
	} else {
		a.notify("已切换为「按供应商分组」并同步到已托管 Coding Agent")
	}
}

func (a *linkApp) createClientProfile() {
	prof, err := a.daemon.CreateClientProfile(a.newProfileClient, a.newProfileName, a.newProfileNote)
	if err != nil {
		a.notifyErr(err)
		return
	}
	a.newProfileName = ""
	a.newProfileNote = ""
	a.addProfileOpen = false
	a.reloadStateLocked()
	a.notify("已创建隔离账号配置：" + prof.Name + "（点击「独立启动」即可使用官方登录）")
}

func (a *linkApp) launchClientProfile(prof store.ClientProfile) {
	res, err := launcher.LaunchClientProfile(
		prof.ClientType,
		prof.Name,
		prof.DirPath,
		a.launchWorkDir,
		a.daemon.Store.Dir(),
	)
	if err != nil {
		a.notifyErr(err)
		return
	}
	a.daemon.MarkClientProfileUsed(prof.ID)
	a.reloadStateLocked()
	a.notify(fmt.Sprintf("已独立启动「%s」(%s)，数据与登录态完全隔离在独立目录", prof.Name, res.Terminal))
}

func (a *linkApp) deleteClientProfile(id string) {
	if err := a.daemon.DeleteClientProfile(id); err != nil {
		a.notifyErr(err)
		return
	}
	a.reloadStateLocked()
	a.notify("已移除该隔离配置条目（本地目录文件已保留以便随时备份）")
}

func clonePluginConfig(c store.PluginConfig) store.PluginConfig {
	out := c
	out.SelectedModels = slices.Clone(c.SelectedModels)
	out.CustomModels = slices.Clone(c.CustomModels)
	out.Options = make(map[string]any, len(c.Options))
	for k, v := range c.Options {
		out.Options[k] = v
	}
	return out
}
