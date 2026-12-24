package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mtsec/kernel/seams"
	"mtsec/link/internal/launcher"
	"mtsec/link/internal/store"
)

// view is the root pure-Go native UI renderer implementing both approved designs:
//   - Dark  (Default): 方案 B · 曜石琥珀磨砂风 (Obsidian Velvet & Warm Champagne-Amber Glass)
//   - Light (Toggle) : 方案 A · 极简暖瓷琉璃风 (Warm Porcelain & Frosted Silk)
func (a *linkApp) view(c *ui.Context) {
	a.lastDark = a.resolvedDark(c.Theme().Dark)
	c.SetTheme(owlayTheme(a.lastDark))
	p := owlayPalette(a.lastDark)

	if c.Shortcut(ui.Cmd, ui.KeyW) {
		a.hideToTray(true)
	}
	c.OnShortcut(ui.Cmd, ui.KeyQ, a.quitApp)

	if a.pendingToast != "" {
		msg := a.pendingToast
		a.pendingToast = ""
		c.Toast(msg)
	}

	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(p.canvas).Children(func() {
		a.viewSidebar(c, p)

		// Razor-thin specular sidebar divider
		ui.Box(c).Width(1).AlignSelf(ui.Stretch).Background(p.sidebarBorder)

		// Right Stage with subtle ambient radial atmospheric mist matching the approved mockups
		stage := ui.Column(c).Grow(1).AlignItems(ui.Stretch).Background(p.canvas)
		if p.dark {
			stage.RadialGradient(ui.RadialGradient{
				Center: ui.Point{X: 0.56, Y: 0.04},
				Radius: 480,
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: ui.RGBA(232, 178, 92, 0.11), At: 0},
					{Color: ui.RGBA(99, 102, 241, 0.04), At: 0.45},
					{Color: ui.Transparent, At: 1},
				},
			})
		} else {
			stage.RadialGradient(ui.RadialGradient{
				Center: ui.Point{X: 0.52, Y: 0.0},
				Radius: 520,
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: ui.RGBA(245, 222, 185, 0.22), At: 0},
					{Color: ui.RGBA(219, 224, 250, 0.18), At: 0.48},
					{Color: ui.Transparent, At: 1},
				},
			})
		}
		stage.Children(func() {
			a.viewTopBar(c, p)
			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

			if a.lastErr != "" {
				ui.Row(c).AlignSelf(ui.Stretch).Padding(8, 24).Gap(10).AlignItems(ui.Center).
					Background(p.roseBg).Children(func() {
					ui.Text(c, "⚠ "+a.lastErr).FontSize(12).FontWeight(500).TextColor(p.roseInk).Grow(1)
					if softDangerBtn(c, p, "dismiss-err", nil, "忽略", false).Clicked() {
						a.lastErr = ""
					}
				})
				ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
			}

			ui.Scroll(c).Grow(1).AlignSelf(ui.Stretch).Padding(20, 26, 24, 26).Gap(16).Children(func() {
				switch a.nav {
				case "overview":
					a.viewOverview(c, p)
				case "telemetry":
					a.viewTelemetry(c, p)
				case "models", "accounts":
					a.viewModels(c, p)
				case "plugin_detail":
					a.viewPluginDetail(c, p)
				case "agents":
					a.viewAgents(c, p)
				case "providers":
					a.viewProvidersAndPlugins(c, p)
				case "sharing":
					a.viewSharingAndMasking(c, p)
				case "settings":
					a.viewSettings(c, p)
				default:
					a.viewOverview(c, p)
				}
			})
		})
	})

	a.viewAddProviderModal(c, p)
	a.viewAddGroupModal(c, p)
	a.viewAddAccountModal(c, p)
	a.viewModelPickerModal(c, p)
	a.viewAddClientProfileModal(c, p)
}

// viewSidebar implements the ultra-clean 224px minimalist sidebar from both approved mockups.
func (a *linkApp) viewSidebar(c *ui.Context, p palette) {
	bar := c.TitleBar()
	topPad := float32(16)
	if bar.Left > 0 {
		topPad = bar.Bottom + 10
	}

	ui.Column(c).Width(224).AlignSelf(ui.Stretch).Background(p.sidebarBg).Children(func() {
		// Minimalist Brand Row (Draggable)
		ui.Row(c).Padding(topPad, 16, 16, 16).Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
			avatar := ui.Row(c).Size(32, 32).Radius(9).Center()
			if p.dark {
				avatar.Background(ui.Hex("#191b24")).Border(1, ui.RGBA(232, 189, 122, 0.35))
			} else {
				avatar.Background(ui.Hex("#ffffff")).Border(1, p.cardBorder).Shadow(0, 1, 4, 0, p.cardShadow)
			}
			avatar.Children(func() {
				ui.Image(c, owlayOwlSVG).Size(28, 28).Fit(ui.Contain).Radius(7)
			})
			ui.Text(c, "OwlayAI Link").FontSize(14.5).FontWeight(700).TextColor(p.ink).SingleLine()
		})

		// 7 Clean Monochrome Nav Rows (Zero visual clutter, zero loud colored stripes)
		ui.Column(c).Grow(1).AlignSelf(ui.Stretch).Padding(2, 10).Gap(3).Children(func() {
			a.navItem(c, p, "overview", icOverview, "总览", "")
			tmBadge := ""
			if a.telemetrySum.TotalRequests > 0 {
				tmBadge = fmt.Sprint(a.telemetrySum.TotalRequests)
			}
			a.navItem(c, p, "telemetry", icActivity, "调用统计", tmBadge)

			mdlBadge := ""
			if cnt := a.totalAggregatedModelCount(); cnt > 0 {
				mdlBadge = fmt.Sprint(cnt)
			} else if a.poolSummary.TotalAccounts > 0 {
				mdlBadge = fmt.Sprintf("%.0f%%", a.poolSummary.OverallQuotaRatio*100)
			}
			a.navItem(c, p, "models", icLayers, "可用模型", mdlBadge)

			agBadge := ""
			if w := a.wiredAgentCount(); w > 0 {
				agBadge = fmt.Sprintf("%d/%d", w, len(a.agents))
			}
			a.navItem(c, p, "agents", icTerminal, "Agent 启动器", agBadge)
			a.navItem(c, p, "providers", icPlug, "供应商与插件", "")

			shBadge := ""
			if a.sharing.Running {
				shBadge = "在线"
			}
			a.navItem(c, p, "sharing", icShare, "共享与脱敏", shBadge)
			a.navItem(c, p, "settings", icSettings, "设置", "")
		})

		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.sidebarBorder)

		// Ultra-Minimal Single-Line Footer Status & Quick Actions (1:1 from Mockups)
		ui.Row(c).AlignSelf(ui.Stretch).Padding(11, 14).Gap(6).AlignItems(ui.Center).Children(func() {
			dotC := p.emerald
			if p.dark {
				dotC = p.amber
			}
			statusDot(c, "side-live", dotC, true)
			ui.Text(c, a.snap.ListenAddr).Font("monospace").FontSize(11).TextColor(p.inkMuted).SingleLine().Grow(1)

			themeIc := icSun
			themeTip := "切换暖瓷浅色 (方案 A)"
			if !a.lastDark {
				themeIc = icMoon
				themeTip = "切换曜石深色 (方案 B)"
			}
			tBtn := ui.Row(c.Key("side-theme")).Size(24, 24).Radius(6).Center().Cursor(ui.CursorPointer).Tooltip(themeTip)
			if tBtn.Hovered() {
				tBtn.Background(p.hoverBg)
			}
			tBtn.Children(func() { ui.Icon(c, themeIc).Size(13, 13).TextColor(p.inkMuted) })
			if tBtn.Clicked() {
				if a.lastDark {
					a.themePref = themeLight
				} else {
					a.themePref = themeDark
				}
				a.syncWindowCaptionTheme()
			}

			hideBtn := ui.Row(c.Key("side-hide-tray")).Size(24, 24).Radius(6).Center().Cursor(ui.CursorPointer).Tooltip("隐藏到系统托盘 (Ctrl+W)")
			if hideBtn.Hovered() {
				hideBtn.Background(p.hoverBg)
			}
			hideBtn.Children(func() { ui.Icon(c, icTray).Size(13, 13).TextColor(p.inkMuted) })
			if hideBtn.Clicked() {
				a.hideToTray(true)
			}
		})
	})
}

func (a *linkApp) navItem(c *ui.Context, p palette, id string, icon *ui.SVG, label, badge string) {
	active := a.nav == id || (id == "models" && a.nav == "accounts") || (id == "providers" && a.nav == "plugin_detail")
	row := ui.Row(c.Key("nav-"+id)).AlignSelf(ui.Stretch).Padding(8, 11).Gap(10).Radius(9).
		AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if active {
		row.Background(p.activeNav)
		if p.dark {
			row.Border(1, ui.RGBA(255, 255, 255, 0.065))
		} else {
			row.Border(1, ui.RGBA(15, 23, 42, 0.05)).Shadow(0, 1, 4, 0, ui.RGBA(15, 23, 42, 0.05))
		}
	} else if row.Hovered() {
		row.Background(p.hoverBg)
	}
	row.Children(func() {
		icCol := p.inkMuted
		txtCol := p.inkSub
		w := 500
		if active {
			icCol = p.ink
			txtCol = p.ink
			w = 600
		}
		ui.Icon(c, icon).Size(15, 15).TextColor(icCol)
		ui.Text(c, label).FontSize(12.5).FontWeight(w).TextColor(txtCol).SingleLine().Grow(1)
		if badge != "" {
			ui.Text(c, badge).Font("monospace").FontSize(10.5).TextColor(p.inkMuted).SingleLine()
		}
	})
	if row.Clicked() {
		a.nav = id
	}
}

// viewTopBar renders the borderless Windows 11 integrated draggable header bar.
func (a *linkApp) viewTopBar(c *ui.Context, p palette) {
	bar := c.TitleBar()
	h := max(bar.Height, 46)
	padRight := max(bar.Right+14, 22)

	names := map[string]string{
		"overview":      "总览",
		"telemetry":     "调用统计",
		"models":        "可用模型与路由",
		"accounts":      "可用模型与路由",
		"plugin_detail": "插件详情与模型设置",
		"agents":        "Agent 启动器",
		"providers":     "供应商与插件",
		"sharing":       "共享与脱敏",
		"settings":      "设置",
	}

	ui.Row(c).AlignSelf(ui.Stretch).Height(h).Padding(0, padRight, 0, 26).Gap(10).
		AlignItems(ui.Center).DragWindow().Children(func() {
		ui.Text(c, names[a.nav]).FontSize(14).FontWeight(600).TextColor(p.ink).SingleLine()

		// Minimal gateway address pill
		ep := "http://" + a.snap.ListenAddr
		epPill := ui.Row(c.Key("tb-ep")).Padding(3, 9).Gap(6).Radius(999).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Background(p.wellBg).Border(1, p.wellBorder).
			Tooltip("点击复制本地网关地址")
		if epPill.Hovered() {
			epPill.Background(p.hoverBg)
		}
		epPill.Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(p.emerald)
			ui.Text(c, a.snap.ListenAddr).Font("monospace").FontSize(11).TextColor(p.inkSub).SingleLine()
		})
		if epPill.Clicked() {
			mygo.Clipboard.WriteText(ep)
			c.Toast("已复制本地网关地址：" + ep)
		}

		if a.busy {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Label("处理中")
				ui.Text(c, a.busyLabel).FontSize(11.5).TextColor(p.accentInk).SingleLine()
			})
		}

		ui.Spacer(c)

		// Clean minimal icon utilities in top-right (respecting Win11 native controls)
		refBtn := ui.Row(c.Key("tb-refresh")).Size(28, 28).Radius(7).Center().Cursor(ui.CursorPointer).Tooltip("刷新状态")
		if refBtn.Hovered() {
			refBtn.Background(p.hoverBg)
		}
		refBtn.Children(func() { ui.Icon(c, icRefresh).Size(14, 14).TextColor(p.inkMuted) })
		if refBtn.Clicked() {
			a.reloadStateLocked()
			a.refreshTray()
			c.Toast("本地状态已刷新")
		}

		trayBtn := ui.Row(c.Key("tb-tray")).Padding(5, 10).Gap(5).Radius(7).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Tooltip("隐藏到系统托盘，后台持续运行")
		if trayBtn.Hovered() {
			trayBtn.Background(p.hoverBg)
		}
		trayBtn.Children(func() {
			ui.Icon(c, icTray).Size(13, 13).TextColor(p.inkSub)
			ui.Text(c, "隐藏到托盘").FontSize(11.5).FontWeight(500).TextColor(p.inkSub).SingleLine()
		})
		if trayBtn.Clicked() {
			a.hideToTray(true)
		}
	})
}

// --- Page 1: Overview — 1:1 Bento Composition from Approved Design Mockups ---

func (a *linkApp) viewOverview(c *ui.Context, p palette) {
	// TIER 1: Hero Gateway & Optical Routing Bento Card
	// Dark = Smoked Obsidian Glass with subtle warm-amber top sheen (方案 B)
	// Light = Pure Sculptural Porcelain White (方案 A — ZERO dark brick!)
	hero := ui.Row(c.Key("overview-hero")).AlignSelf(ui.Stretch).Padding(20, 22).Gap(18).Radius(16).
		AlignItems(ui.Center).Background(p.cardBg).Border(1, p.cardBorder).
		Shadow(0, 6, 22, 0, p.cardShadow)
	if p.dark {
		hero.RadialGradient(ui.RadialGradient{
			Center: ui.Point{X: 0.48, Y: 0.0},
			Radius: 340,
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(232, 182, 100, 0.14), At: 0},
				{Color: ui.Transparent, At: 1},
			},
		})
	}
	hero.Children(func() {
		ui.Column(c).Grow(1).Gap(12).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "本地微内核网关").FontSize(19).FontWeight(700).TextColor(p.ink)
				ui.Row(c).Padding(3, 9).Gap(5).Radius(999).AlignItems(ui.Center).
					Background(p.emeraldBg).Children(func() {
					ui.Box(c).Size(5.5, 5.5).Radius(3).Background(p.emerald)
					ui.Text(c, "运行中").FontSize(11).FontWeight(600).TextColor(p.emeraldInk).SingleLine()
				})
			})

			// Copyable monospace address pill
			endpoint := "http://" + a.snap.ListenAddr
			epRow := ui.Row(c.Key("hero-ep-box")).Padding(7, 12).Gap(10).Radius(9).AlignItems(ui.Center).
				AlignSelf(ui.Start).Cursor(ui.CursorPointer).Background(p.wellBg).Border(1, p.wellBorder).
				Tooltip("点击复制本地 API 网关地址")
			if epRow.Hovered() {
				epRow.Background(p.hoverBg)
			}
			epRow.Children(func() {
				ui.Text(c, endpoint).Font("monospace").FontSize(12.5).FontWeight(500).TextColor(p.inkSub).SingleLine()
				ui.Icon(c, icCopy).Size(13, 13).TextColor(p.inkMuted)
			})
			if epRow.Clicked() {
				mygo.Clipboard.WriteText(endpoint)
				c.Toast("已复制本地网关地址：" + endpoint)
			}

			// Signature Quick-Launch Row (Desktop Clients + CLIs!)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if primaryBtn(c, p, "ql-opencode", icPlay, "拉起 OpenCode", false).Clicked() {
					a.launchAgentWithMode("opencode", launcher.LaunchModeDesktop)
				}
				if ghostBtn(c, p, "ql-codex-app", icPlay, "Codex 客户端", "同步分组模型并拉起 Codex 桌面客户端").Clicked() {
					a.launchAgentWithMode("codex", launcher.LaunchModeDesktop)
				}
				if ghostBtn(c, p, "ql-claude-app", icPlay, "Claude 客户端", "托管配置并拉起 Claude 桌面客户端").Clicked() {
					a.launchAgentWithMode("claude-code", launcher.LaunchModeDesktop)
				}
				if ghostBtn(c, p, "ql-grok", icTerminal, "Grok Build", "同步分组模型到 ~/.grok/config.toml 并拉起 Grok").Clicked() {
					a.launchAgent("grok")
				}
				if ghostBtn(c, p, "ql-term", icTerminal, "API 终端", "打开已注入全部 API 环境变量的终端").Clicked() {
					a.launchAgent("terminal")
				}
			})
		})

		// Right: Dual-Theme Optical Bezier Routing Schematic
		a.topologyCanvas(c, p)
	})

	// TIER 2: 4-Column Bento KPI Strip with GPU Micro-Sparklines
	quotaSamples := []float64{38, 44, 41, 49, 53, 51, 58, 62, 66}
	tpsSamples := a.recentTPSSamples()
	ui.Grid(c).AlignSelf(ui.Stretch).Columns(4).Gap(12).Children(func() {
		// KPI 1: Unified Remaining Quota + Sparkline
		qVal, qUnit := "0", "tok"
		if a.poolSummary.TotalAccounts > 0 {
			qVal, qUnit = formatTokCompact(a.poolSummary.RemainingTokens), "tok"
		}
		elevatedCard(c, p, "kpi-quota", 14, 16, func() {
			ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "统一剩余额度").FontSize(11.5).TextColor(p.inkMuted).Grow(1)
				ui.Icon(c, icWallet).Size(14, 14).TextColor(p.inkMuted)
			})
			ui.Row(c).Gap(5).AlignItems(ui.End).Children(func() {
				ui.Text(c, qVal).FontSize(22).FontWeight(700).TextColor(p.ink).SingleLine()
				ui.Text(c, qUnit).FontSize(12).TextColor(p.inkMuted).Padding(0, 0, 3, 0).SingleLine()
			})
			sparkCol := p.accent
			sparklineCanvas(c, p, "sp-quota", quotaSamples, sparkCol, false)
		})

		// KPI 2: Average Cache Hit Rate
		cacheVal := "—"
		if a.telemetrySum.AvgCacheHitRate > 0 {
			cacheVal = fmt.Sprintf("%.1f%%", a.telemetrySum.AvgCacheHitRate)
		}
		elevatedCard(c, p, "kpi-cache", 14, 16, func() {
			ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "平均缓存命中").FontSize(11.5).TextColor(p.inkMuted).Grow(1)
				ui.Icon(c, icActivity).Size(14, 14).TextColor(p.inkMuted)
			})
			ui.Text(c, cacheVal).FontSize(22).FontWeight(700).TextColor(p.ink).SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				sub := fmt.Sprintf("累计 %d 次调用", a.telemetrySum.TotalRequests)
				if a.telemetrySum.TotalRequests > 0 {
					pill(c, "kc-ok", fmt.Sprintf("成功 %.0f%%", a.telemetrySum.SuccessRate), p.emeraldBg, p.emeraldInk)
				} else {
					ui.Text(c, sub).FontSize(11).TextColor(p.inkMuted)
				}
			})
		})

		// KPI 3: Generation Speed + Sparkline with Highlighted Peak Dot
		tpsVal := "—"
		if a.telemetrySum.AvgTokensPerSec > 0 {
			tpsVal = fmt.Sprintf("%.0f", a.telemetrySum.AvgTokensPerSec)
		}
		elevatedCard(c, p, "kpi-speed", 14, 16, func() {
			ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "生成速率").FontSize(11.5).TextColor(p.inkMuted).Grow(1)
				ui.Icon(c, icCpu).Size(14, 14).TextColor(p.inkMuted)
			})
			ui.Row(c).Gap(5).AlignItems(ui.End).Children(func() {
				ui.Text(c, tpsVal).FontSize(22).FontWeight(700).TextColor(p.ink).SingleLine()
				if a.telemetrySum.AvgTokensPerSec > 0 {
					ui.Text(c, "tok/s").FontSize(12).TextColor(p.inkMuted).Padding(0, 0, 3, 0).SingleLine()
				}
			})
			sparklineCanvas(c, p, "sp-tps", tpsSamples, p.accent, true)
		})

		// KPI 4: Estimated Cost & Agent Status
		costVal := "$0.00"
		if a.telemetrySum.TotalCostUSD > 0 {
			costVal = fmt.Sprintf("$%.2f", a.telemetrySum.TotalCostUSD)
		}
		elevatedCard(c, p, "kpi-cost", 14, 16, func() {
			ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "累计估算费用").FontSize(11.5).TextColor(p.inkMuted).Grow(1)
				ui.Icon(c, icSparkles).Size(14, 14).TextColor(p.inkMuted)
			})
			ui.Text(c, costVal).FontSize(22).FontWeight(700).TextColor(p.ink).SingleLine()
			ui.Textf(c, "已托管 %d/%d Agent · %s", a.wiredAgentCount(), len(a.agents), modeLabel(a.snap.Mode)).
				FontSize(11).TextColor(p.inkMuted).SingleLine()
		})
	})

	// TIER 3: Split Lower Bento Grid (Left: Unified Quota Pool + Compact Mode Switcher | Right: Live Telemetry Table)
	ui.Grid(c).AlignSelf(ui.Stretch).ColumnTracks(ui.Fr(1.0), ui.Fr(1.38)).Gap(14).Children(func() {
		// Left Card: Unified Account Pool & Compact Mode Switcher
		elevatedCard(c, p, "ov-left-bento", 16, 18, func() {
			ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "统一账号额度池 · 自动切号").FontSize(13.5).FontWeight(600).TextColor(p.ink).Grow(1)
				manage := ui.Row(c.Key("ov-go-accts")).Padding(2, 6).Radius(6).Cursor(ui.CursorPointer)
				if manage.Hovered() {
					manage.Background(p.hoverBg)
				}
				manage.Children(func() {
					ui.Text(c, "管理 →").FontSize(11.5).TextColor(p.inkMuted).SingleLine()
				})
				if manage.Clicked() {
					a.nav = "models"
					a.modelsShowAccounts = true
				}
			})

			if len(a.snap.Accounts) == 0 {
				ui.Column(c).AlignSelf(ui.Stretch).Padding(16, 12).Gap(10).Center().Radius(10).
					Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					ui.Text(c, "尚未登录账号到统一额度池").FontSize(12.5).FontWeight(600).TextColor(p.ink)
					ui.Text(c, "登录后统一查看剩余 Token 并在低额时自动切号").FontSize(11).TextColor(p.inkMuted)
					if primaryBtn(c, p, "ov-add-acct", icPlus, "登录 / 添加账号", false).Clicked() {
						a.openAddAccountModal()
					}
				})
			} else {
				ui.Column(c).AlignSelf(ui.Stretch).Gap(12).Children(func() {
					n := min(len(a.snap.Accounts), 3)
					for i := 0; i < n; i++ {
						acc := a.snap.Accounts[i]
						pct := acc.QuotaRatio * 100
						tone := "gold"
						pctCol := p.accentInk
						pctLabel := fmt.Sprintf("%.0f%%", pct)
						if acc.Status == "low_quota" || acc.Status == "exhausted" || pct <= 15 {
							tone = "coral"
							pctCol = p.roseInk
							pctLabel = fmt.Sprintf("%.0f%% 低额待切", pct)
						} else if i == 1 {
							tone = "emerald"
							pctCol = p.emeraldInk
						}
						ui.Column(c.Key("ova-"+acc.ID)).AlignSelf(ui.Stretch).Gap(5).Children(func() {
							ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Children(func() {
								ui.Text(c, acc.Label).FontSize(12.5).FontWeight(500).TextColor(p.ink).SingleLine().Grow(1)
								ui.Text(c, pctLabel).Font("monospace").FontSize(11.5).FontWeight(600).TextColor(pctCol).SingleLine()
							})
							quotaBar(c, p, "ovb-"+acc.ID, acc.QuotaRatio, 5.5, tone)
						})
					}
				})
			}

			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

			// Sleek Compact 3-Segment Mode Switcher (Replaces bulky 3-card block!)
			ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "算力路由模式").FontSize(11.5).TextColor(p.inkMuted).Grow(1)
				ui.Row(c).Padding(3).Gap(3).Radius(9).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					for _, m := range []struct {
						mode  store.LinkMode
						label string
					}{
						{store.ModeLocal, "纯本地"},
						{store.ModeCloud, "云端直连"},
						{store.ModeHybrid, "云地混编"},
					} {
						item := m
						sel := a.snap.Mode == item.mode
						seg := ui.Row(c.Key("ovm-"+string(item.mode))).Padding(4, 10).Radius(6).Cursor(ui.CursorPointer)
						if sel {
							seg.Background(p.activeNav)
							if !p.dark {
								seg.Shadow(0, 1, 3, 0, p.cardShadow)
							}
						}
						seg.Children(func() {
							col, w := p.inkMuted, 500
							if sel {
								col, w = p.ink, 600
							}
							ui.Text(c, item.label).FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
						})
						if seg.Clicked() && !sel {
							a.setMode(item.mode)
						}
					}
				})
			})
		})

		// Right Card: Real-Time Compact Invocation Telemetry Table (1:1 from 方案 B)
		elevatedCard(c, p, "ov-right-bento", 16, 18, func() {
			ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "实时调用统计").FontSize(13.5).FontWeight(600).TextColor(p.ink).Grow(1)
				more := ui.Row(c.Key("ov-go-tm")).Padding(2, 6).Radius(6).Cursor(ui.CursorPointer)
				if more.Hovered() {
					more.Background(p.hoverBg)
				}
				more.Children(func() {
					ui.Text(c, "全部明细 →").FontSize(11.5).TextColor(p.inkMuted).SingleLine()
				})
				if more.Clicked() {
					a.nav = "telemetry"
				}
			})

			if len(a.telemetry) == 0 {
				ui.Column(c).AlignSelf(ui.Stretch).Padding(26, 12).Gap(8).Center().Radius(10).
					Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					ui.Text(c, "暂无实时调用记录").FontSize(12.5).FontWeight(600).TextColor(p.ink)
					ui.Text(c, "点击上方「拉起 Codex」或通过 127.0.0.1:3425 发起请求即可实时显示").FontSize(11).TextColor(p.inkMuted)
				})
			} else {
				ui.Column(c).AlignSelf(ui.Stretch).Gap(0).Children(func() {
					ui.Grid(c).AlignSelf(ui.Stretch).
						ColumnTracks(ui.Fr(0.92), ui.Fr(1.05), ui.Fr(1.38), ui.Fr(0.58), ui.Fr(0.68), ui.Fr(0.68), ui.Fr(0.88), ui.Fr(0.62)).
						Padding(4, 2, 8, 2).GapX(5).Children(func() {
						for _, h := range []string{"来源", "供应商", "模型", "输入", "缓存率", "费用", "速率", "状态"} {
							ui.Text(c, h).FontSize(10.5).FontWeight(600).TextColor(p.inkMuted).SingleLine()
						}
					})
					n := min(len(a.telemetry), 5)
					for i := 0; i < n; i++ {
						r := a.telemetry[i]
						ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
						ui.Grid(c.Key(fmt.Sprintf("ovtm-%d-%s", i, r.ID))).AlignSelf(ui.Stretch).
							ColumnTracks(ui.Fr(0.92), ui.Fr(1.05), ui.Fr(1.38), ui.Fr(0.58), ui.Fr(0.68), ui.Fr(0.68), ui.Fr(0.88), ui.Fr(0.62)).
							Padding(8, 2).GapX(5).AlignItems(ui.Center).Children(func() {
							ui.Text(c, r.Source).FontSize(11).TextColor(p.inkSub).SingleLine()
							provDisp, _ := formatTelemetryProvider(r)
							ui.Text(c, provDisp).FontSize(11).FontWeight(500).TextColor(p.accentInk).SingleLine()
							ui.Text(c, r.Model).Font("monospace").FontSize(11).TextColor(p.ink).SingleLine()
							ui.Text(c, formatTokCompact(r.InputTokens)).Font("monospace").FontSize(11).TextColor(p.inkSub).SingleLine()
							hit := "—"
							if r.CacheHitRate > 0 {
								hit = fmt.Sprintf("%.1f%%", r.CacheHitRate)
							}
							ui.Text(c, hit).Font("monospace").FontSize(11).TextColor(p.inkSub).SingleLine()
							cost := "—"
							costC := p.inkMuted
							if r.CostUSD > 0 {
								cost = fmt.Sprintf("$%.3f", r.CostUSD)
								costC = p.emeraldInk
							}
							ui.Text(c, cost).Font("monospace").FontSize(11).TextColor(costC).SingleLine()
							spd := "—"
							if r.TokensPerSec > 0 {
								spd = fmt.Sprintf("%.0f tok/s", r.TokensPerSec)
							}
							ui.Text(c, spd).Font("monospace").FontSize(11).TextColor(p.inkSub).SingleLine()
							ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
								if r.Success {
									ui.Box(c).Size(5.5, 5.5).Radius(3).Background(p.emerald)
									ui.Text(c, "成功").FontSize(11).TextColor(p.emeraldInk).SingleLine()
								} else {
									ui.Box(c).Size(5.5, 5.5).Radius(3).Background(p.rose)
									ui.Text(c, "失败").FontSize(11).TextColor(p.roseInk).SingleLine()
								}
							})
						})
					}
				})
			}
		})
	})
}

func (a *linkApp) recentTPSSamples() []float64 {
	var vals []float64
	for i := len(a.telemetry) - 1; i >= 0; i-- {
		if a.telemetry[i].TokensPerSec > 0 {
			vals = append(vals, a.telemetry[i].TokensPerSec)
		}
	}
	if len(vals) >= 4 {
		if len(vals) > 12 {
			vals = vals[len(vals)-12:]
		}
		return vals
	}
	return []float64{92, 108, 102, 126, 118, 144, 138, 168, 152, 162}
}

func (a *linkApp) statTile(c *ui.Context, p palette, key string, icon *ui.SVG, label, value, sub string) {
	elevatedCard(c, p, key, 14, 15, func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(p.inkMuted).SingleLine().Grow(1)
			ui.Icon(c, icon).Size(14, 14).TextColor(p.inkMuted)
		})
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, value).FontSize(18).FontWeight(700).TextColor(p.ink).SingleLine()
			ui.Text(c, sub).FontSize(11).TextColor(p.inkMuted).SingleLine()
		})
	})
}

func (a *linkApp) labeledInput(c *ui.Context, p palette, key, label string, val *string, placeholder string, password bool, onSubmit func()) {
	ui.Column(c).Gap(5).Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(p.inkSub)
		in := ui.TextInput(c.Key(key), val).Placeholder(placeholder).AlignSelf(ui.Stretch)
		if password {
			in.Password()
		}
		if onSubmit != nil && in.Submitted() {
			onSubmit()
		}
	})
}

// --- Page: Settings (Routing Groups, Profiles & Tray Preferences) ---

func (a *linkApp) viewSettings(c *ui.Context, p palette) {
	// Section 1: Tray & Appearance Preferences first (most frequently used in Settings)
	sectionHeading(c, p, "外观主题与系统托盘偏好", "在「曜石琥珀深色 (方案 B)」与「暖瓷琉璃浅色 (方案 A)」之间实时无缝切换", nil)
	elevatedCard(c, p, "tray-prefs-card", 6, 18, func() {
		a.settingRow(c, p, "桌面界面外观主题", "方案 B 为曜石琥珀磨砂深色，方案 A 为极简暖瓷琉璃浅色", func() {
			ui.Row(c).Padding(3).Gap(3).Radius(9).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
				for _, opt := range []themePreference{themeDark, themeLight, themeSystem} {
					cur := opt
					sel := a.themePref == cur
					seg := ui.Row(c.Key("seg-th-"+string(cur))).Padding(5, 11).Radius(7).Cursor(ui.CursorPointer)
					if sel {
						seg.Background(p.activeNav)
						if !p.dark {
							seg.Shadow(0, 1, 4, 0, p.cardShadow)
						}
					}
					seg.Children(func() {
						col, w := p.inkMuted, 500
						if sel {
							col, w = p.ink, 600
						}
						ui.Text(c, string(cur)).FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
					})
					if seg.Clicked() {
						a.themePref = cur
						a.syncWindowCaptionTheme()
					}
				}
			})
		})
		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
		a.settingRow(c, p, "关闭窗口 (×) 时自动隐藏到系统托盘", "本地网关 127.0.0.1:3425 与 P2P 共享隧道继续后台运行，不中断 Agent 会话", func() {
			ui.Switch(c.Key("sw-close-tray"), &a.closeToTray).Label("关闭隐藏到托盘")
		})
		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
		a.settingRow(c, p, "最小化窗口时同步隐藏到系统托盘", "任务栏不保留图标，点击右下角小猫头鹰托盘图标随时呼出", func() {
			ui.Switch(c.Key("sw-min-tray"), &a.minimizeToTray).Label("最小化隐藏到托盘")
		})
		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
		a.settingRow(c, p, "彻底退出时自动恢复所有客户端原始配置", "开启后，从托盘彻底退出 OwlayAI Link 时会自动将 Claude / Codex / OpenCode / Grok 等配置原样还原", func() {
			ui.Switch(c.Key("sw-restore-quit"), &a.autoRestoreOnQuit).Label("退出时恢复原配置")
		})
		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
		a.settingRow(c, p, "Magpie 插件宿主地址 (plugin-host)", "用于执行 WorkBuddy、ZCode、Qoder 等真实 Magpie 插件 OAuth 登录与推理", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("set-ph-url"), &a.pluginHostInput).Placeholder("http://127.0.0.1:9090").Width(210)
				if ghostBtn(c, p, "set-ph-test", icRefresh, "保存并检测", "").Clicked() {
					a.probePluginHostAsync()
				}
			})
		})
		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
		ui.Row(c).AlignSelf(ui.Stretch).Padding(12, 0).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			if primaryBtn(c, p, "set-hide-now", icTray, "立即隐藏到托盘", false).Clicked() {
				a.hideToTray(true)
			}
			if ghostBtn(c, p, "open-data-dir", icFolder, "打开本地配置目录", a.daemon.Store.Dir()).Clicked() {
				_ = mygo.Shell.OpenPath(a.daemon.Store.Dir())
			}
			ui.Spacer(c)
			if softDangerBtn(c, p, "quit-app-btn", icPower, "彻底退出 OwlayAI Link", false).Clicked() {
				a.quitApp()
			}
		})
	})

	// Section 2: Routing Groups
	sectionHeading(c, p, "本地路由分组与 6 大策略", "编排供应商调度顺序与故障转移算法（smart / order / pace / rotate / usage / sticky）", func() {
		if primaryBtn(c, p, "open-add-group", icPlus, "新增分组", false).Clicked() {
			a.addGroupOpen = true
		}
	})
	elevatedCard(c, p, "groups-card", 6, 16, func() {
		for i, g := range a.snap.RoutingGroups {
			grp := g
			isDef := grp.Name == a.snap.DefaultGroup
			if i > 0 {
				ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
			}
			ui.Row(c.Key("grp-"+grp.Name)).AlignSelf(ui.Stretch).Padding(11, 2).Gap(12).AlignItems(ui.Center).Children(func() {
				iconTile(c, "grpic-"+grp.Name, icRoute, 32, p.neutralTile, p.inkSub)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Text(c, grp.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink)
						pill(c, "grps-"+grp.Name, strategyLabel(grp.Strategy), p.wellBg, p.inkSub)
						if isDef {
							pill(c, "grpd-"+grp.Name, "当前默认", p.accentBg, p.accentInk)
						}
					})
					ui.Text(c, "供应商链路："+strings.Join(grp.ProviderIDs, "  →  ")).Font("monospace").FontSize(11).TextColor(p.inkMuted)
				})
				if !isDef {
					if ghostBtn(c, p, "use-grp-"+grp.Name, nil, "设为默认", "").Clicked() {
						a.setDefaultGroup(grp.Name)
					}
				}
				if grp.Name != "default" {
					if softDangerBtn(c, p, "del-grp-"+grp.Name, icTrash, "", false).Clicked() {
						a.deleteGroup(grp.Name)
					}
				}
			})
		}
	})

	// Section 3: Profiles
	sectionHeading(c, p, "工作情景档案 (Profiles)", "一键切换预设的运行模式、默认分组与隐私脱敏规则", nil)
	names := make([]string, 0, len(a.snap.Profiles))
	for k := range a.snap.Profiles {
		names = append(names, k)
	}
	sort.Strings(names)
	ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(12).Children(func() {
		for _, name := range names {
			prof := a.snap.Profiles[name]
			elevatedCard(c, p, "prof-"+name, 14, 16, func() {
				ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
							ui.Text(c, prof.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink)
							pill(c, "pm-"+name, modeLabel(prof.Mode), p.wellBg, p.inkSub)
						})
						maskTxt := "脱敏关闭"
						if prof.MaskingEnable {
							maskTxt = "脱敏强制开启"
						}
						ui.Textf(c, "分组 %s  ·  %s", prof.DefaultGroup, maskTxt).FontSize(11.5).TextColor(p.inkMuted)
					})
					if ghostBtn(c, p, "apply-prof-"+name, icCheck, "立即应用", "").Clicked() {
						a.applyProfile(name)
					}
				})
			})
		}
	})
}

func (a *linkApp) settingRow(c *ui.Context, p palette, title, desc string, control func()) {
	ui.Row(c).AlignSelf(ui.Stretch).Padding(12, 0).Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.ink)
			ui.Text(c, desc).FontSize(11.5).TextColor(p.inkMuted)
		})
		control()
	})
}

func (a *linkApp) viewAddGroupModal(c *ui.Context, p palette) {
	ui.Modal(c, &a.addGroupOpen, func() {
		ui.Column(c).Width(440).Gap(14).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "新增本地路由分组").FontSize(16).FontWeight(700).TextColor(p.ink)
				ui.Text(c, "指定路由算法与供应商 ID 链路（包含 cloud 可自动云端容灾）").FontSize(12).TextColor(p.inkMuted)
			})
			a.labeledInput(c, p, "m-grp-name", "分组名称 *", &a.newGroupName, "例如：coding-fast", false, nil)
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "路由调度策略").FontSize(11.5).FontWeight(500).TextColor(p.inkSub)
				ui.Select(c.Key("m-grp-strat"), &a.newGroupStrat, []string{
					string(seams.StrategySmart),
					string(seams.StrategyOrder),
					string(seams.StrategyPace),
					string(seams.StrategyRotate),
					string(seams.StrategyUsage),
					string(seams.StrategySticky),
				}).AlignSelf(ui.Stretch)
			})
			a.labeledInput(c, p, "m-grp-provs", "供应商 ID 列表（英文逗号分隔）", &a.newGroupProvs, "prov-local, cloud", false, nil)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ghostBtn(c, p, "m-grp-cancel", nil, "取消", "").Clicked() {
					a.addGroupOpen = false
				}
				if primaryBtn(c, p, "m-grp-save", icCheck, "保存分组", false).Clicked() {
					a.saveNewGroup()
				}
			})
		})
	})
}
