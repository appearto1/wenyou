package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mtsec/kernel/seams"
	"mtsec/link/internal/store"
)

// --- Page: Invocation Telemetry Statistics (High-Density Table Matching User Screenshot) ---

func (a *linkApp) viewTelemetry(c *ui.Context, p palette) {
	sum := a.telemetrySum
	records := a.filteredTelemetry()

	// 1. 5-Tile Clean Monochrome KPI Strip
	ui.Grid(c).AlignSelf(ui.Stretch).Columns(5).Gap(10).Children(func() {
		rateTxt := "—"
		if sum.TotalRequests > 0 {
			rateTxt = fmt.Sprintf("成功率 %.1f%%", sum.SuccessRate)
		}
		a.statTile(c, p, "tm-cnt", icActivity, "总调用次数", fmt.Sprintf("%d 次", sum.TotalRequests), rateTxt)
		a.statTile(c, p, "tm-tok", icLayers, "累计 Token", formatTokCompact(sum.TotalInputTokens), "输出 "+formatTokCompact(sum.TotalOutputTokens))
		cacheTxt := "—"
		if sum.AvgCacheHitRate > 0 {
			cacheTxt = fmt.Sprintf("%.2f%%", sum.AvgCacheHitRate)
		}
		a.statTile(c, p, "tm-cache", icSparkles, "平均缓存命中", cacheTxt, "Prompt Cache 节省")
		tpsTxt := "—"
		if sum.AvgTokensPerSec > 0 {
			tpsTxt = fmt.Sprintf("%.0f tok/s", sum.AvgTokensPerSec)
		}
		a.statTile(c, p, "tm-speed", icCpu, "平均吐字速度", tpsTxt, "首字 "+formatSecApprox(sum.AvgTTFTMillis))
		costTxt := "$0.000"
		if sum.TotalCostUSD > 0 {
			costTxt = fmt.Sprintf("$%.3f", sum.TotalCostUSD)
		}
		a.statTile(c, p, "tm-cost", icWallet, "累计估算费用", costTxt, "实时按模型费率折算")
	})

	// 2. Search & Status Filter Bar
	ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c.Key("tm-search"), &a.telemetryQuery).
			Placeholder("筛选来源、供应商或模型...").Width(240)

		ui.Row(c).Padding(3).Gap(3).Radius(9).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
			for _, f := range []struct {
				id    string
				label string
			}{
				{"all", "全部"},
				{"ok", "仅成功"},
				{"fail", "仅失败"},
			} {
				item := f
				sel := a.telemetryFilter == item.id
				btn := ui.Row(c.Key("tmf-"+item.id)).Padding(5, 11).Radius(7).Cursor(ui.CursorPointer)
				if sel {
					btn.Background(p.activeNav)
					if !p.dark {
						btn.Shadow(0, 1, 3, 0, p.cardShadow)
					}
				} else if btn.Hovered() {
					btn.Background(p.hoverBg)
				}
				btn.Children(func() {
					col, w := p.inkMuted, 500
					if sel {
						col, w = p.ink, 600
					}
					ui.Text(c, item.label).FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
				})
				if btn.Clicked() {
					a.telemetryFilter = item.id
				}
			}
		})

		ui.Spacer(c)

		if len(a.telemetry) > 0 {
			if softDangerBtn(c, p, "tm-clear", icTrash, "清空记录", false).Clicked() {
				a.clearTelemetry()
			}
		}
	})

	// 3. High-Density Invocation Telemetry Table (with Provider column!)
	ui.Column(c.Key("telemetry-table-card")).AlignSelf(ui.Stretch).Gap(0).Radius(14).Clip().
		Background(p.cardBg).Border(1, p.cardBorder).Shadow(0, 4, 16, 0, p.cardShadow).Children(func() {
		ui.Grid(c).AlignSelf(ui.Stretch).
			ColumnTracks(
				ui.Fr(0.92), // 来源
				ui.Fr(1.12), // 供应商
				ui.Fr(1.50), // 模型
				ui.Fr(0.60), // 输入
				ui.Fr(0.54), // 输出
				ui.Fr(0.74), // 缓存命中
				ui.Fr(0.68), // 费用
				ui.Fr(0.76), // 首字
				ui.Fr(0.76), // 总耗时
				ui.Fr(0.98), // 速度
				ui.Fr(0.66), // 状态
			).Padding(9, 16).GapX(6).Background(p.wellBg).Children(func() {
			for _, h := range []string{"来源", "供应商", "模型", "输入", "输出", "缓存命中", "费用", "首字", "总耗时", "速度", "状态"} {
				ui.Text(c, h).FontSize(11).FontWeight(600).TextColor(p.inkMuted).SingleLine()
			}
		})
		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

		if len(records) == 0 {
			ui.Column(c).AlignSelf(ui.Stretch).Padding(42, 24).Center().Gap(10).Children(func() {
				iconTile(c, "tm-emp-ic", icActivity, 44, p.neutralTile, p.inkSub)
				ui.Text(c, "暂无本地调用统计记录").FontSize(14).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "通过本地网关 http://"+a.snap.ListenAddr+" 或一键拉起 Codex / Claude Code 发起对话后，输入/输出 Token、缓存命中率、费用、首字与吐字速度将实时呈现于此。").
					FontSize(12).TextColor(p.inkMuted)
				ui.Row(c).Gap(8).Children(func() {
					if primaryBtn(c, p, "tm-go-launch", icPlay, "一键拉起 Codex / Agent", false).Clicked() {
						a.nav = "agents"
					}
					if ghostBtn(c, p, "tm-go-acct", icWallet, "配置多账号额度池", "").Clicked() {
						a.nav = "accounts"
					}
				})
			})
			return
		}

		limit := min(len(records), 120)
		for i := 0; i < limit; i++ {
			r := records[i]
			if i > 0 {
				ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
			}
			row := ui.Grid(c.Key("tr-"+r.ID+fmt.Sprintf("-%d", i))).AlignSelf(ui.Stretch).
				ColumnTracks(
					ui.Fr(0.92),
					ui.Fr(1.12),
					ui.Fr(1.50),
					ui.Fr(0.60),
					ui.Fr(0.54),
					ui.Fr(0.74),
					ui.Fr(0.68),
					ui.Fr(0.76),
					ui.Fr(0.76),
					ui.Fr(0.98),
					ui.Fr(0.66),
				).Padding(8, 16).GapX(6).AlignItems(ui.Center)
			if row.Hovered() {
				row.Background(p.hoverBg)
			}
			row.Children(func() {
				ui.Text(c, r.Source).FontSize(11.5).TextColor(p.inkSub).SingleLine()
				provDisp, provTip := formatTelemetryProvider(r)
				ui.Row(c).AlignItems(ui.Center).Tooltip(provTip).Children(func() {
					ui.Text(c, provDisp).FontSize(11.5).FontWeight(500).TextColor(p.accentInk).SingleLine()
				})
				ui.Text(c, r.Model).Font("monospace").FontSize(11.5).FontWeight(500).TextColor(p.ink).SingleLine()
				ui.Text(c, formatTokCompact(r.InputTokens)).Font("monospace").FontSize(11.5).TextColor(p.ink).SingleLine()
				ui.Text(c, formatTokCompact(r.OutputTokens)).Font("monospace").FontSize(11.5).TextColor(p.ink).SingleLine()

				hitTxt, hitCol := "—", p.inkMuted
				if r.CacheHitRate > 0 {
					hitTxt = fmt.Sprintf("%.2f%%", r.CacheHitRate)
					hitCol = p.ink
				}
				ui.Text(c, hitTxt).Font("monospace").FontSize(11.5).TextColor(hitCol).SingleLine()

				costTxt, costCol := "—", p.inkMuted
				if r.CostUSD > 0 {
					costTxt = fmt.Sprintf("$%.3f", r.CostUSD)
					costCol = p.emeraldInk
				}
				ui.Text(c, costTxt).Font("monospace").FontSize(11.5).FontWeight(500).TextColor(costCol).SingleLine()

				ui.Text(c, formatSecApprox(r.TTFTMillis)).Font("monospace").FontSize(11.5).TextColor(p.inkSub).SingleLine()

				durCol := p.emeraldInk
				switch {
				case r.DurationMillis >= 30_000:
					durCol = p.roseInk
				case r.DurationMillis >= 10_000:
					durCol = p.amberInk
				}
				ui.Text(c, formatSecApprox(r.DurationMillis)).Font("monospace").FontSize(11.5).FontWeight(500).TextColor(durCol).SingleLine()

				speedTxt, speedCol := "—", p.inkMuted
				if r.TokensPerSec > 0 {
					speedTxt = fmt.Sprintf("%.0f token/秒", r.TokensPerSec)
					speedCol = p.ink
				}
				ui.Text(c, speedTxt).Font("monospace").FontSize(11.5).TextColor(speedCol).SingleLine()

				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					if r.Success {
						ui.Box(c).Size(6, 6).Radius(3).Background(p.emerald)
						ui.Text(c, "成功").FontSize(11.5).TextColor(p.inkSub).SingleLine()
					} else {
						ui.Box(c).Size(6, 6).Radius(3).Background(p.rose)
						ui.Text(c, "失败").FontSize(11.5).TextColor(p.roseInk).SingleLine()
					}
				})
			})
		}
	})
}

// --- Page: Unified Multi-Account Quota Pool & Auto-Switch Engine (T3-Style) ---

func (a *linkApp) viewAccounts(c *ui.Context, p palette) {
	pool := a.poolSummary
	cfg := a.snap.AutoSwitch

	// 1. Unified Pool Summary Card (Adapts cleanly to BOTH Dark Obsidian Amber & Light Porcelain!)
	hero := ui.Column(c.Key("acct-pool-hero")).AlignSelf(ui.Stretch).Padding(20, 22).Gap(14).Radius(16).
		Background(p.cardBg).Border(1, p.cardBorder).Shadow(0, 6, 22, 0, p.cardShadow)
	if p.dark {
		hero.RadialGradient(ui.RadialGradient{
			Center: ui.Point{X: 0.35, Y: 0.0},
			Radius: 360,
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(232, 182, 100, 0.13), At: 0},
				{Color: ui.Transparent, At: 1},
			},
		})
	}
	hero.Children(func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					pill(c, "ap-tag", "统一多账号额度池 · 自动切号", p.accentBg, p.accentInk)
					if pool.ActiveAccountLabel != "" {
						pill(c, "ap-pri", "当前主力 · "+pool.ActiveAccountLabel, p.wellBg, p.inkSub)
					}
				})
				ui.Row(c).Gap(14).AlignItems(ui.End).Children(func() {
					ui.Text(c, formatTokCompact(pool.RemainingTokens)+" token").FontSize(24).FontWeight(700).TextColor(p.ink)
					ui.Textf(c, "总额度 %s · 剩余 %.1f%% · 聚合余额 $%.2f",
						formatTokCompact(pool.TotalQuotaTokens), pool.OverallQuotaRatio*100, float64(pool.TotalBalanceMicro)/1_000_000.0).
						FontSize(12.5).TextColor(p.inkMuted).Padding(0, 0, 3, 0)
				})
			})

			if primaryBtn(c, p, "acct-open-add", icPlus, "登录 / 添加账号", false).Clicked() {
				a.openAddAccountModal()
			}
			if ghostBtn(c, p, "acct-refresh-all", icRefresh, "刷新全部额度", "同步全部云端钱包与剩余额度").Clicked() {
				a.refreshAllAccountsAsync()
			}
		})

		quotaBar(c, p, "pool-total-bar", pool.OverallQuotaRatio, 6.5, "gold")

		ui.Row(c).AlignSelf(ui.Stretch).Gap(18).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "已启用账号 %d", pool.TotalAccounts).FontSize(11.5).TextColor(p.inkSub)
			ui.Textf(c, "健康可用 %d", pool.HealthyAccounts).FontSize(11.5).TextColor(p.emeraldInk)
			ui.Textf(c, "低额预警 %d", pool.LowQuotaAccounts).FontSize(11.5).TextColor(p.amberInk)
			ui.Textf(c, "耗尽/冷却 %d", pool.ExhaustedAccounts).FontSize(11.5).TextColor(p.roseInk)
			if pool.TotalEarningsMicro > 0 {
				ui.Spacer(c)
				ui.Textf(c, "P2P 共享收益 $%.2f", float64(pool.TotalEarningsMicro)/1_000_000.0).
					Font("monospace").FontSize(11.5).FontWeight(600).TextColor(p.accentInk)
			}
		})
	})

	// 2. Auto-Switch Policy Control Card
	elevatedCard(c, p, "autoswitch-card", 14, 18, func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Children(func() {
			iconTile(c, "as-ic", icSwitch, 34, p.neutralTile, p.inkSub)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "剩余 Token 自动切换账号引擎").FontSize(13.5).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "当主力账号剩余额度低于阈值或遇 429 / 402 限流时，请求前无感无缝切换至下一个高余量账号").FontSize(11.5).TextColor(p.inkMuted)
			})
			en := cfg.Enabled
			if ui.Switch(c.Key("sw-autoswitch"), &en).Label("开启自动切号").Changed() {
				cfg.Enabled = en
				a.saveAutoSwitch(cfg)
			}
		})

		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

		ui.Row(c).AlignSelf(ui.Stretch).Gap(16).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "低额阈值").FontSize(11.5).TextColor(p.inkMuted)
				ui.Row(c).Padding(3).Gap(3).Radius(8).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					for _, pct := range []int{5, 10, 15, 20} {
						r := float64(pct) / 100.0
						sel := int(cfg.MinRemainingRatio*100+0.5) == pct
						seg := ui.Row(c.Key(fmt.Sprintf("as-pct-%d", pct))).Padding(4, 9).Radius(6).Cursor(ui.CursorPointer)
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
							ui.Textf(c, "%d%%", pct).FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
						})
						if seg.Clicked() {
							cfg.MinRemainingRatio = r
							a.saveAutoSwitch(cfg)
						}
					}
				})
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "切号策略").FontSize(11.5).TextColor(p.inkMuted)
				ui.Row(c).Padding(3).Gap(3).Radius(8).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					for _, stg := range []struct {
						id    string
						label string
					}{
						{"highest_quota", "最高余量优先"},
						{"priority_drain", "顺位耗尽切号"},
						{"round_robin", "轮询均衡"},
					} {
						item := stg
						sel := cfg.Strategy == item.id
						seg := ui.Row(c.Key("as-stg-"+item.id)).Padding(4, 10).Radius(6).Cursor(ui.CursorPointer)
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
						if seg.Clicked() {
							cfg.Strategy = item.id
							a.saveAutoSwitch(cfg)
						}
					}
				})
			})

			ui.Spacer(c)

			errSw := cfg.SwitchOnError
			if ui.Checkbox(c.Key("as-onerr"), &errSw, "遇 429 / 402 自动熔断切号").Changed() {
				cfg.SwitchOnError = errSw
				a.saveAutoSwitch(cfg)
			}
		})
	})

	// 3. Unified Logged-In Account Cards
	sectionHeading(c, p, fmt.Sprintf("统一登录账号列表 (%d)", len(a.snap.Accounts)), "支持通过已安装 Magpie 插件（WorkBuddy / ZCode / Qoder / Trae 等）登录订阅账号，以及 OwlayAI 云端与直连 API 账号", nil)

	if len(a.snap.Accounts) == 0 {
		elevatedCard(c, p, "acct-empty", 36, 24, func() {
			ui.Column(c).AlignSelf(ui.Stretch).Center().Gap(12).Children(func() {
				iconTile(c, "ae-ic", icWallet, 48, p.neutralTile, p.inkSub)
				ui.Text(c, "尚未登录任何账号").FontSize(15).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "通过已安装的 Magpie 插件登录订阅账号，或登录 OwlayAI 云端账号 / API Key，即可统一查看剩余额度并享受低额自动切号。").
					FontSize(12).TextColor(p.inkMuted)
				ui.Row(c).Gap(8).Children(func() {
					if primaryBtn(c, p, "ae-add", icKey, "通过插件 / 账号登录", false).Clicked() {
						a.openAddAccountModal()
					}
					if ghostBtn(c, p, "ae-mkt", icPlug, "浏览云端 Magpie 插件库", "").Clicked() {
						a.nav = "providers"
						a.provTab = 0
					}
				})
			})
		})
	} else {
		ui.Column(c).AlignSelf(ui.Stretch).Gap(10).Children(func() {
			for i, acct := range a.snap.Accounts {
				item := acct
				isPrimary := item.ID == cfg.ActiveAccountID
				mono, fromC, toC := accountBrand(item)
				stText, stBg, stFg := accountStatusBadge(p, item.Status, isPrimary)

				tone := "gold"
				if item.Status == "low_quota" || item.Status == "exhausted" || item.QuotaRatio <= 0.15 {
					tone = "coral"
				} else if i%2 == 1 && p.dark {
					tone = "emerald"
				}

				card := ui.Column(c.Key("acct-row-"+item.ID)).AlignSelf(ui.Stretch).Padding(16, 18).Gap(11).Radius(14).
					Background(p.cardBg).Shadow(0, 3, 12, 0, p.cardShadow)
				if isPrimary {
					card.Border(1.4, p.accent)
				} else {
					card.Border(1, p.cardBorder)
				}
				card.Children(func() {
					ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Children(func() {
						monogramTile(c, "am-"+item.ID, mono, fromC, toC)
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Row(c).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
								ui.Text(c, item.Label).FontSize(13.5).FontWeight(600).TextColor(p.ink)
								pill(c, "ast-"+item.ID, stText, stBg, stFg)
								if item.Tier != "" {
									pill(c, "atier-"+item.ID, strings.ToUpper(item.Tier), p.accentBg, p.accentInk)
								}
								if item.Kind == store.AccountMagpiePlugin {
									pill(c, "amp-"+item.ID, "Magpie 插件", p.indigoBg, p.indigoInk)
								}
								pill(c, "aprov-"+item.ID, item.ProviderName, p.wellBg, p.inkSub)
							})
							meta := item.Email
							if meta == "" && item.SubProvider != "" {
								meta = item.PluginPackage + " (" + item.SubProvider + ")"
							}
							if meta == "" {
								meta = item.BaseURL
							}
							drvLbl := string(item.WireProtocol)
							if item.DriverID == "magpie_bridge" {
								drvLbl = "magpie_bridge"
							}
							ui.Textf(c, "%s  ·  已服务 %d 次  ·  %s", meta, item.RequestsServed, drvLbl).
								Font("monospace").FontSize(11).TextColor(p.inkMuted).SingleLine()
						})

						if !isPrimary && item.Enabled {
							if ghostBtn(c, p, "apri-"+item.ID, icCheck, "设为主力", "").Clicked() {
								a.setPrimaryAccount(item.ID)
							}
						}
						if item.Kind == store.AccountMagpiePlugin && item.PluginPackage != "" && !strings.HasPrefix(item.PluginPackage, "magpie-builtin/") {
							if ghostBtn(c, p, "acheckin-"+item.ID, icSparkles, "每日签到", "执行该 Magpie 插件的每日签到奖励钩子").Clicked() {
								a.checkinAccountAsync(item.ID)
							}
						}
						if item.Kind == store.AccountAPIProvider {
							if ghostBtn(c, p, "areset-"+item.ID, icRefresh, "重置额度", "恢复本周期满额 Token").Clicked() {
								a.resetAccountQuota(item.ID)
							}
						}
						en := item.Enabled
						if ui.Switch(c.Key("asw-"+item.ID), &en).Label("启用账号").Changed() {
							a.toggleAccountEnabled(item.ID, en)
						}
						if softDangerBtn(c, p, "adel-"+item.ID, icTrash, "", false).Clicked() {
							a.deleteAccount(item.ID)
						}
					})

					ui.Column(c).AlignSelf(ui.Stretch).Gap(6).Children(func() {
						quotaBar(c, p, "aqb-"+item.ID, item.QuotaRatio, 6, tone)
						ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Textf(c, "剩余 %s / %s token (%.1f%%)",
								formatTokCompact(item.QuotaRemainingTokens),
								formatTokCompact(item.QuotaTotalTokens),
								item.QuotaRatio*100).Font("monospace").FontSize(11.5).FontWeight(500).TextColor(p.inkSub)
							if item.BalanceMicro > 0 {
								ui.Textf(c, "·  余额 $%.2f", float64(item.BalanceMicro)/1_000_000.0).
									Font("monospace").FontSize(11.5).FontWeight(600).TextColor(p.accentInk)
							}
							if item.QuotaDetail != "" {
								ui.Text(c, "·  "+item.QuotaDetail).FontSize(11).TextColor(p.emeraldInk).SingleLine()
							}
							ui.Spacer(c)
							if item.LastError != "" {
								ui.Text(c, "⚠ "+item.LastError).FontSize(11).TextColor(p.roseInk).SingleLine()
							} else if len(item.Models) > 0 {
								ui.Text(c, "模型："+strings.Join(item.Models, ", ")).FontSize(11).TextColor(p.inkMuted).SingleLine()
							}
						})
					})
				})
			}
		})
	}

	// 4. Recent Auto-Switch Audit Log
	if len(a.snap.SwitchHistory) > 0 {
		sectionHeading(c, p, "最近自动切号记录", "实时记录触发阈值或限流熔断后的无缝账号切换轨迹", nil)
		elevatedCard(c, p, "switch-log-card", 8, 16, func() {
			n := min(len(a.snap.SwitchHistory), 8)
			for i := 0; i < n; i++ {
				ev := a.snap.SwitchHistory[i]
				if i > 0 {
					ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
				}
				ui.Row(c.Key(fmt.Sprintf("swev-%d", i))).AlignSelf(ui.Stretch).Padding(7, 2).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ev.Timestamp.Local().Format("15:04:05")).Font("monospace").FontSize(11).TextColor(p.inkMuted)
					pill(c, fmt.Sprintf("swto-%d", i), ev.FromLabel+" → "+ev.ToLabel, p.accentBg, p.accentInk)
					ui.Text(c, ev.Reason).FontSize(11.5).TextColor(p.inkSub).Grow(1).SingleLine()
				})
			}
		})
	}
}

// Unified 3-Tab Modal: (0) Installed Magpie Plugin Subscription Login | (1) OwlayAI Cloud Account | (2) Direct API Key
func (a *linkApp) viewAddAccountModal(c *ui.Context, p palette) {
	wasOpen := a.addAcctOpen
	ui.Modal(c, &a.addAcctOpen, func() {
		ui.Column(c).Width(560).Gap(14).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "登录 / 添加算力账号到统一额度池").FontSize(16).FontWeight(700).TextColor(p.ink)
				ui.Text(c, "直接通过已安装的 Magpie 插件（WorkBuddy / ZCode / Qoder / Trae 等）登录订阅账号，或接入云端 / API 账号").
					FontSize(12).TextColor(p.inkMuted)
			})

			ui.Row(c).Padding(3).Gap(4).Radius(9).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
				for _, tab := range []struct {
					idx   int
					label string
				}{
					{0, "Magpie 插件登录"},
					{1, "OwlayAI 云端账号"},
					{2, "自定义 API Key"},
				} {
					item := tab
					sel := a.addAcctTab == item.idx
					btn := ui.Row(c.Key(fmt.Sprintf("matab-%d", item.idx))).Grow(1).Padding(6, 10).Radius(7).Center().Cursor(ui.CursorPointer)
					if sel {
						btn.Background(p.activeNav)
						if !p.dark {
							btn.Shadow(0, 1, 4, 0, p.cardShadow)
						}
					}
					btn.Children(func() {
						col, w := p.inkMuted, 500
						if sel {
							col, w = p.ink, 600
						}
						ui.Text(c, item.label).FontSize(12).FontWeight(w).TextColor(col).SingleLine()
					})
					if btn.Clicked() {
						a.addAcctTab = item.idx
						if item.idx == 0 && len(a.snap.InstalledPlugins) > 0 && a.pluginAuthPluginID == "" {
							a.inspectSelectedPluginAsync(a.snap.InstalledPlugins[0].ID)
						}
					}
				}
			})

			switch a.addAcctTab {
			case 0:
				a.viewPluginLoginModalTab(c, p)
			case 1:
				ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(10).Children(func() {
					a.labeledInput(c, p, "ma-url", "OwlayAI 中转站地址 *", &a.acctCloudURL, "http://127.0.0.1:8080", false, nil)
					a.labeledInput(c, p, "ma-alias", "账号备注名（选填）", &a.acctAlias, "主力 SVIP 号", false, nil)
					a.labeledInput(c, p, "ma-email", "账号邮箱 *", &a.acctEmail, "demo@mtsec.local", false, nil)
					a.labeledInput(c, p, "ma-pass", "登录密码 *", &a.acctPassword, "输入密码", true, a.loginCloudAccountModalAsync)
				})
				ui.Text(c, "登录后自动拉取该账号的实时钱包余额、会员等级（VIP/SVIP）及估算剩余 Token 额度。").
					FontSize(11).TextColor(p.inkMuted)
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if ghostBtn(c, p, "ma-cancel", nil, "取消", "").Clicked() {
						a.addAcctOpen = false
					}
					if primaryBtn(c, p, "ma-login", icCloud, "立即登录并加入额度池", a.busy).Clicked() {
						a.loginCloudAccountModalAsync()
					}
				})
			default:
				ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "快速预设：").FontSize(11).TextColor(p.inkMuted)
					for _, pr := range []struct {
						name, prov, url, proto, models, quota string
					}{
						{"Codex / OpenAI", "OpenAI Codex", "https://api.openai.com", string(seams.WireOpenAIResponses), "gpt-5.4, o3", "2000000"},
						{"Claude Code", "Anthropic Claude", "https://api.anthropic.com", string(seams.WireAnthropic), "claude-sonnet-4-6, claude-opus-4-6", "2000000"},
						{"DeepSeek", "DeepSeek", "https://api.deepseek.com", string(seams.WireOpenAIChat), "deepseek-v4, deepseek-chat", "5000000"},
						{"Gemini / 兼容", "Google Gemini", "https://generativelanguage.googleapis.com/v1beta/openai", string(seams.WireOpenAIChat), "gemini-4-neon, gemini-4-helium", "3000000"},
					} {
						item := pr
						if ghostBtn(c, p, "apre-"+item.name, nil, item.name, "").Clicked() {
							a.acctProviderName = item.prov
							a.acctBaseURL = item.url
							a.acctProto = item.proto
							a.acctModels = item.models
							a.acctQuotaTotal = item.quota
							if a.acctAlias == "" {
								a.acctAlias = item.name + " 账号"
							}
						}
					}
				})

				ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(10).Children(func() {
					a.labeledInput(c, p, "map-alias", "账号名称 *", &a.acctAlias, "Codex 主力号 #1", false, nil)
					a.labeledInput(c, p, "map-email", "关联邮箱 / 标识", &a.acctEmail, "user@example.com", false, nil)
					a.labeledInput(c, p, "map-prov", "所属供应商", &a.acctProviderName, "OpenAI Codex", false, nil)
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "接口协议").FontSize(11.5).FontWeight(500).TextColor(p.inkSub)
						ui.Select(c.Key("map-proto"), &a.acctProto, []string{
							string(seams.WireOpenAIResponses),
							string(seams.WireOpenAIChat),
							string(seams.WireAnthropic),
						}).AlignSelf(ui.Stretch)
					})
					a.labeledInput(c, p, "map-quota", "本周期总 Token 额度", &a.acctQuotaTotal, "2000000", false, nil)
					a.labeledInput(c, p, "map-bal", "初始余额 USD（选填）", &a.acctBalanceUSD, "20.00", false, nil)
				})
				a.labeledInput(c, p, "map-url", "上游 Base URL *", &a.acctBaseURL, "https://api.openai.com", false, nil)
				a.labeledInput(c, p, "map-key", "API Key / Session Token *", &a.acctAPIKey, "sk-...", true, nil)
				a.labeledInput(c, p, "map-models", "支持模型（英文逗号分隔，* 表示全部）", &a.acctModels, "gpt-5.4, *", false, nil)
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if ghostBtn(c, p, "map-cancel", nil, "取消", "").Clicked() {
						a.addAcctOpen = false
					}
					if primaryBtn(c, p, "map-save", icCheck, "添加到统一额度池", false).Clicked() {
						a.saveProviderAccountModal()
					}
				})
			}
		})
	})
	if wasOpen && !a.addAcctOpen {
		a.cancelPluginAuthSession()
	}
}

// viewPluginLoginModalTab renders the real Magpie Plugin Subscription Login experience inside the modal.
func (a *linkApp) viewPluginLoginModalTab(c *ui.Context, p palette) {
	if len(a.snap.InstalledPlugins) == 0 {
		ui.Column(c).AlignSelf(ui.Stretch).Padding(24, 16).Center().Gap(10).Radius(12).
			Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
			iconTile(c, "pl-emp-ic", icPlug, 40, p.neutralTile, p.inkSub)
			ui.Text(c, "本机尚未安装任何 Magpie 插件").FontSize(13.5).FontWeight(600).TextColor(p.ink)
			ui.Text(c, "请先前往「供应商与插件 -> 云端 Magpie 插件库」一键安装 WorkBuddy、ZCode、Qoder、Trae 等插件，再回来登录订阅账号。").
				FontSize(11.5).TextColor(p.inkMuted)
			ui.Row(c).Gap(8).Children(func() {
				if ghostBtn(c, p, "pl-emp-cancel", nil, "取消", "").Clicked() {
					a.addAcctOpen = false
				}
				if primaryBtn(c, p, "pl-emp-go", icPlug, "前往云端 Magpie 插件库", false).Clicked() {
					a.addAcctOpen = false
					a.nav = "providers"
					a.provTab = 0
					if len(a.magpieMarket) == 0 {
						a.fetchMagpieMarketplaceAsync(false)
					}
				}
			})
		})
		return
	}

	// 1. Installed Plugin Selector Strip
	ui.Column(c).AlignSelf(ui.Stretch).Gap(6).Children(func() {
		ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "1. 选择已安装的 Magpie 插件").FontSize(11.5).FontWeight(600).TextColor(p.inkSub).Grow(1)
			goLib := ui.Row(c.Key("pl-go-more")).Padding(2, 6).Radius(6).Cursor(ui.CursorPointer)
			if goLib.Hovered() {
				goLib.Background(p.hoverBg)
			}
			goLib.Children(func() {
				ui.Text(c, "+ 去插件库安装更多").FontSize(11).TextColor(p.accentInk).SingleLine()
			})
			if goLib.Clicked() {
				a.cancelPluginAuthSession()
				a.addAcctOpen = false
				a.nav = "providers"
				a.provTab = 0
			}
		})

		ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(6).Children(func() {
			for _, pl := range a.snap.InstalledPlugins {
				item := pl
				if item.Killed {
					continue
				}
				sel := a.pluginAuthPluginID == item.ID
				chip := ui.Row(c.Key("plpick-"+item.ID)).Padding(6, 11).Gap(6).Radius(8).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if sel {
					chip.Background(p.accentBg).Border(1.2, p.accent)
				} else {
					chip.Background(p.wellBg).Border(1, p.wellBorder)
					if chip.Hovered() {
						chip.Background(p.hoverBg)
					}
				}
				chip.Children(func() {
					col, w := p.inkSub, 500
					if sel {
						col, w = p.accentInk, 600
					}
					ui.Text(c, item.Name).FontSize(12).FontWeight(w).TextColor(col).SingleLine()
				})
				if chip.Clicked() && (!sel || a.pluginInspect == nil) {
					a.inspectSelectedPluginAsync(item.ID)
				}
			}
		})
	})

	// 2. Live Inspect State
	if a.pluginInspecting {
		ui.Row(c).AlignSelf(ui.Stretch).Padding(18, 14).Gap(10).Center().Radius(10).
			Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
			ui.Spinner(c).Label("解析中")
			ui.Text(c, "正在通过本地 Magpie 插件宿主解析登录方式与模型列表...").FontSize(12).TextColor(p.inkSub)
		})
		return
	}
	if a.pluginInspectErr != "" {
		ui.Column(c).AlignSelf(ui.Stretch).Padding(14, 16).Gap(8).Radius(10).
			Background(p.roseBg).Border(1, ui.RGBA(232, 106, 106, 0.25)).Children(func() {
			ui.Text(c, "插件登录方式解析失败："+a.pluginInspectErr).FontSize(12).TextColor(p.roseInk)
			ui.Row(c).Gap(8).Children(func() {
				if ghostBtn(c, p, "pl-retry-ins", icRefresh, "重新检测插件", "").Clicked() {
					a.inspectSelectedPluginAsync(a.pluginAuthPluginID)
				}
			})
		})
		return
	}
	if a.pluginInspect == nil || len(a.pluginInspect.Providers) == 0 {
		ui.Text(c, "请点击上方任意已安装插件以加载其登录方式。").FontSize(12).TextColor(p.inkMuted)
		return
	}

	// 3. Active In-Flight OAuth / Device-Code / Code-Paste Session Panel
	if a.pluginSession != nil && a.pluginSession.Status != "authorized" {
		sess := a.pluginSession
		ui.Column(c).AlignSelf(ui.Stretch).Padding(16, 16).Gap(10).Radius(12).
			Background(p.wellBg).Border(1.2, p.accent).Children(func() {
			ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
				if sess.Status == "pending" {
					ui.Spinner(c).Label("授权中")
				}
				ui.Text(c, "正在等待 "+sess.ProviderName+" 完成授权").FontSize(13).FontWeight(600).TextColor(p.ink).Grow(1)
				pill(c, "ps-mode", strings.ToUpper(sess.Mode), p.accentBg, p.accentInk)
			})
			if sess.Instructions != "" {
				ui.Text(c, sess.Instructions).FontSize(12).LineHeight(1.45).TextColor(p.inkSub)
			}
			if sess.Error != "" {
				ui.Text(c, "⚠ "+sess.Error).FontSize(11.5).TextColor(p.roseInk)
			}
			if sess.URL != "" {
				ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					if primaryBtn(c, p, "ps-open-url", icExternal, "打开浏览器完成授权", false).Clicked() {
						_ = mygo.Shell.OpenExternal(sess.URL)
					}
					if ghostBtn(c, p, "ps-copy-url", icCopy, "复制授权链接", "").Clicked() {
						mygo.Clipboard.WriteText(sess.URL)
						c.Toast("已复制授权链接")
					}
				})
			}
			if sess.Mode == "code" {
				a.labeledInput(c, p, "ps-code-in", "粘贴浏览器回调授权码 *", &a.pluginAuthCode, "粘贴完整授权码或回调 URL 后提交", false, a.submitPluginAuthCodeAsync)
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if ghostBtn(c, p, "ps-cancel-code", nil, "取消授权", "").Clicked() {
						a.cancelPluginAuthSession()
					}
					if primaryBtn(c, p, "ps-submit-code", icCheck, "提交授权码完成登录", a.busy).Clicked() {
						a.submitPluginAuthCodeAsync()
					}
				})
			} else {
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					ui.Text(c, "浏览器授权通过后自动写入额度池...").FontSize(11).TextColor(p.inkMuted).Grow(1)
					if ghostBtn(c, p, "ps-cancel-auto", nil, "取消等待", "").Clicked() {
						a.cancelPluginAuthSession()
					}
				})
			}
		})
		return
	}

	// 4. Sub-Provider & Auth Method Selection Form
	if a.pluginSubProvIdx >= len(a.pluginInspect.Providers) {
		a.pluginSubProvIdx = 0
	}
	prov := a.pluginInspect.Providers[a.pluginSubProvIdx]

	if len(a.pluginInspect.Providers) > 1 {
		ui.Column(c).AlignSelf(ui.Stretch).Gap(5).Children(func() {
			ui.Text(c, "2. 选择子线路 / 地区版本").FontSize(11.5).FontWeight(600).TextColor(p.inkSub)
			ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(6).Children(func() {
				for idx, sp := range a.pluginInspect.Providers {
					i := idx
					sub := sp
					sel := a.pluginSubProvIdx == i
					chip := ui.Row(c.Key("sp-"+sub.ID)).Padding(5, 10).Radius(7).Cursor(ui.CursorPointer)
					if sel {
						chip.Background(p.accentBg).Border(1, p.accent)
					} else {
						chip.Background(p.wellBg).Border(1, p.wellBorder)
					}
					chip.Children(func() {
						col, w := p.inkSub, 500
						if sel {
							col, w = p.accentInk, 600
						}
						lbl := sub.Name
						if lbl == "" {
							lbl = sub.ID
						}
						ui.Text(c, lbl).FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
					})
					if chip.Clicked() {
						a.pluginSubProvIdx = i
						a.pluginMethodIdx = 0
						a.pluginBaseURL = sub.BaseURL
					}
				}
			})
		})
	}

	if a.pluginMethodIdx >= len(prov.Methods) {
		a.pluginMethodIdx = 0
	}
	if len(prov.Methods) > 1 {
		ui.Column(c).AlignSelf(ui.Stretch).Gap(5).Children(func() {
			ui.Text(c, "选择登录方式").FontSize(11.5).FontWeight(600).TextColor(p.inkSub)
			ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(6).Children(func() {
				for idx, meth := range prov.Methods {
					i := idx
					m := meth
					sel := a.pluginMethodIdx == i
					chip := ui.Row(c.Key(fmt.Sprintf("pm-%d-%s", i, m.Type))).Padding(5, 10).Radius(7).Cursor(ui.CursorPointer)
					if sel {
						chip.Background(p.accentBg).Border(1, p.accent)
					} else {
						chip.Background(p.wellBg).Border(1, p.wellBorder)
					}
					chip.Children(func() {
						col, w := p.inkSub, 500
						if sel {
							col, w = p.accentInk, 600
						}
						lbl := m.Label
						if lbl == "" {
							lbl = strings.ToUpper(m.Type)
						}
						ui.Text(c, lbl).FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
					})
					if chip.Clicked() {
						a.pluginMethodIdx = i
					}
				}
			})
		})
	}

	var activeMethod *struct {
		Type        string
		Label       string
		Placeholder string
	}
	if len(prov.Methods) > 0 {
		m := prov.Methods[a.pluginMethodIdx]
		activeMethod = &struct {
			Type        string
			Label       string
			Placeholder string
		}{Type: m.Type, Label: m.Label, Placeholder: m.Placeholder}
		// Render any custom prompts declared by this Magpie plugin!
		for _, pr := range m.Prompts {
			pKey := pr.Key
			curVal := a.pluginPromptValues[pKey]
			lbl := pr.Message
			if lbl == "" {
				lbl = pKey
			}
			ui.Column(c.Key("plpr-col-"+pKey)).AlignSelf(ui.Stretch).Gap(4).Children(func() {
				ui.Text(c, lbl).FontSize(11.5).FontWeight(500).TextColor(p.inkSub)
				if pr.Type == "select" && len(pr.Options) > 0 {
					opts := make([]string, 0, len(pr.Options))
					for _, o := range pr.Options {
						opts = append(opts, o.Value)
					}
					if curVal == "" {
						curVal = opts[0]
						a.pluginPromptValues[pKey] = curVal
					}
					if ui.Select(c.Key("plpr-sel-"+pKey), &curVal, opts).AlignSelf(ui.Stretch).Changed() {
						a.pluginPromptValues[pKey] = curVal
					}
				} else {
					if ui.TextInput(c.Key("plpr-in-"+pKey), &curVal).Placeholder(pr.Placeholder).AlignSelf(ui.Stretch).Changed() {
						a.pluginPromptValues[pKey] = curVal
					}
				}
			})
		}
	}

	// Account alias & quota + API key inputs when method is "api" or builtin
	ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(10).Children(func() {
		a.labeledInput(c, p, "pl-alias", "账号备注名（选填）", &a.pluginAlias, prov.Name+" 订阅号 #1", false, nil)
		a.labeledInput(c, p, "pl-quota", "额度参考上限（同步后自动校准）", &a.pluginQuotaTotal, "2000000", false, nil)
	})

	isAPI := a.pluginInspect.IsBuiltin || (activeMethod != nil && activeMethod.Type == "api")
	if isAPI {
		ph := "sk-..."
		if activeMethod != nil && activeMethod.Placeholder != "" {
			ph = activeMethod.Placeholder
		}
		a.labeledInput(c, p, "pl-apikey", "API Key / 访问令牌 *", &a.pluginAPIKey, ph, true, a.startPluginAccountLoginAsync)
		if a.pluginInspect.IsBuiltin {
			a.labeledInput(c, p, "pl-baseurl", "上游 Base URL *", &a.pluginBaseURL, "https://api.example.com/v1", false, nil)
		}
	}

	if len(prov.Models) > 0 {
		preview := prov.Models
		if len(preview) > 5 {
			preview = preview[:5]
		}
		ui.Text(c, "插件声明模型："+strings.Join(preview, ", ")).FontSize(11).TextColor(p.inkMuted).SingleLine()
	}

	ctaLabel := "启动浏览器 OAuth 登录订阅账号"
	if isAPI {
		ctaLabel = "验证并添加插件账号到额度池"
	}
	ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
		if ghostBtn(c, p, "pl-cancel", nil, "取消", "").Clicked() {
			a.addAcctOpen = false
		}
		if primaryBtn(c, p, "pl-start-auth", icKey, ctaLabel, a.busy).Clicked() {
			a.startPluginAccountLoginAsync()
		}
	})
}

// --- Formatting & Badge Helpers ---

func (a *linkApp) filteredTelemetry() []store.TelemetryRecord {
	q := strings.ToLower(strings.TrimSpace(a.telemetryQuery))
	var out []store.TelemetryRecord
	for _, r := range a.telemetry {
		if a.telemetryFilter == "ok" && !r.Success {
			continue
		}
		if a.telemetryFilter == "fail" && r.Success {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(r.Model), q) &&
			!strings.Contains(strings.ToLower(r.Source), q) &&
			!strings.Contains(strings.ToLower(r.ProviderName), q) &&
			!strings.Contains(strings.ToLower(r.AccountLabel), q) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func formatTelemetryProvider(r store.TelemetryRecord) (display, tooltip string) {
	prov := strings.TrimSpace(r.ProviderName)
	acct := strings.TrimSpace(r.AccountLabel)
	switch {
	case prov != "" && acct != "" && !strings.EqualFold(prov, acct):
		if strings.HasPrefix(strings.ToLower(acct), strings.ToLower(prov)) {
			return acct, prov + " · " + acct
		}
		return prov, prov + " · " + acct
	case prov != "":
		return prov, prov
	case acct != "":
		return acct, acct
	default:
		return "—", "未记录供应商"
	}
}

func formatTokCompact(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000.0)
	case n >= 100_000:
		return fmt.Sprintf("%.0fK", float64(n)/1_000.0)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000.0)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func formatSecApprox(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	sec := float64(ms) / 1000.0
	switch {
	case sec < 1.0:
		return fmt.Sprintf("%d ms", ms)
	case sec < 10.0:
		return fmt.Sprintf("≈%.1f 秒", sec)
	default:
		return fmt.Sprintf("≈%.0f 秒", sec)
	}
}

func accountBrand(a store.AccountSlot) (string, ui.Color, ui.Color) {
	if a.Kind == store.AccountOwlayCloud {
		return "OW", ui.Hex("#c99d58"), ui.Hex("#966e32")
	}
	if a.Kind == store.AccountMagpiePlugin {
		return pluginBrand(a.ProviderName+" "+a.Label, a.PluginPackage)
	}
	low := strings.ToLower(a.ProviderName + " " + a.Label)
	switch {
	case strings.Contains(low, "claude") || strings.Contains(low, "anthropic"):
		return "CL", ui.Hex("#c96b3b"), ui.Hex("#9a4b24")
	case strings.Contains(low, "codex") || strings.Contains(low, "openai"):
		return "CX", ui.Hex("#334155"), ui.Hex("#1e293b")
	case strings.Contains(low, "deepseek"):
		return "DS", ui.Hex("#3b64b8"), ui.Hex("#254587")
	case strings.Contains(low, "gemini") || strings.Contains(low, "google"):
		return "GM", ui.Hex("#5b5ce6"), ui.Hex("#4338ca")
	default:
		return "AK", ui.Hex("#475569"), ui.Hex("#334155")
	}
}

func accountStatusBadge(p palette, status string, isPrimary bool) (string, ui.Color, ui.Color) {
	switch status {
	case "exhausted":
		return "已耗尽 · 自动跳过", p.roseBg, p.roseInk
	case "cooldown":
		return "限流冷却中", p.amberBg, p.amberInk
	case "low_quota":
		return "低额预警 · 待切号", p.roseBg, p.roseInk
	case "disabled":
		return "已暂停", p.wellBg, p.inkMuted
	default:
		if isPrimary {
			return "● 当前主力", p.accentBg, p.accentInk
		}
		return "就绪待命", p.emeraldBg, p.emeraldInk
	}
}
