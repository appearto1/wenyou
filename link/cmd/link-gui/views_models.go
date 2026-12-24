package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mtsec/link/internal/daemon"
	"mtsec/link/internal/store"
)

// viewModels renders the upgraded「可用模型与路由」hub (replacing「账号额度池」):
//   - Top compact Unified Remaining Quota & Auto-Switch Policy Ribbon (with expandable Account Pool Manager)
//   - Search, Modality Filter (全部/对话/图像/视频/语音), 仅免费, View Switcher (按模型厂商聚合 | 按供应商分组)
//   - Agent Export Grouping preference (按供应商分组 推荐 | 按模型厂商聚合) + 1-click Sync to Agents
//   - Default Family-Aggregated View: displays each model with ALL offering providers/accounts side-by-side!
func (a *linkApp) viewModels(c *ui.Context, p palette) {
	pool := a.poolSummary
	cfg := a.snap.AutoSwitch

	// 1. Compact Unified Quota & Auto-Switch Ribbon
	hero := ui.Column(c.Key("models-quota-ribbon")).AlignSelf(ui.Stretch).Padding(16, 20).Gap(12).Radius(16).
		Background(p.cardBg).Border(1, p.cardBorder).Shadow(0, 6, 20, 0, p.cardShadow)
	if p.dark {
		hero.RadialGradient(ui.RadialGradient{
			Center: ui.Point{X: 0.32, Y: 0.0},
			Radius: 340,
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(232, 182, 100, 0.12), At: 0},
				{Color: ui.Transparent, At: 1},
			},
		})
	}
	hero.Children(func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					pill(c, "mq-tag", "可用模型与多账号额度枢纽", p.accentBg, p.accentInk)
					if pool.ActiveAccountLabel != "" {
						pill(c, "mq-pri", "主力账号 · "+pool.ActiveAccountLabel, p.wellBg, p.inkSub)
					}
					if cfg.Enabled {
						pill(c, "mq-as", fmt.Sprintf("自动切号 <%d%%", int(cfg.MinRemainingRatio*100+0.5)), p.emeraldBg, p.emeraldInk)
					}
				})
				ui.Row(c).Gap(12).AlignItems(ui.End).Wrap().Children(func() {
					ui.Textf(c, "%d 个可用模型", a.totalAggregatedModelCount()).FontSize(20).FontWeight(700).TextColor(p.ink)
					ui.Textf(c, "聚合余量 %s tok (%.1f%%) · 已登录 %d 账号 · 健康 %d",
						formatTokCompact(pool.RemainingTokens), pool.OverallQuotaRatio*100, pool.TotalAccounts, pool.HealthyAccounts).
						FontSize(12).TextColor(p.inkMuted).Padding(0, 0, 2, 0)
				})
			})

			if primaryBtn(c, p, "mq-add-acct", icPlus, "登录 / 添加账号", false).Clicked() {
				a.openAddAccountModal()
			}
			if ghostBtn(c, p, "mq-refresh", icRefresh, "刷新额度", "同步全部插件与云端账号的实时余量").Clicked() {
				a.refreshAllAccountsAsync()
			}
			toggleLbl := fmt.Sprintf("账号与切号 (%d)", len(a.snap.Accounts))
			if a.modelsShowAccounts {
				toggleLbl = "收起账号池 ▲"
			}
			if ghostBtn(c, p, "mq-toggle-accts", icWallet, toggleLbl, "展开管理多账号额度列表与自动切号阈值").Clicked() {
				a.modelsShowAccounts = !a.modelsShowAccounts
			}
		})

		quotaBar(c, p, "mq-bar", pool.OverallQuotaRatio, 5.5, "gold")

		// Compact Agent Export Grouping Bar (A2 decision)
		exportMode := a.snap.AgentExportGrouping
		if exportMode != "family" {
			exportMode = "provider"
		}
		ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "导出到 Coding Agent (OpenCode / Codex / Grok) 分组：").FontSize(11.5).TextColor(p.inkMuted)
			ui.Row(c).Padding(2).Gap(2).Radius(8).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
				for _, opt := range []struct {
					id, label string
				}{
					{"provider", "按供应商分组（推荐）"},
					{"family", "按模型厂商聚合"},
				} {
					item := opt
					sel := exportMode == item.id
					seg := ui.Row(c.Key("aeg-"+item.id)).Padding(4, 10).Radius(6).Cursor(ui.CursorPointer)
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
						ui.Text(c, item.label).FontSize(11).FontWeight(w).TextColor(col).SingleLine()
					})
					if seg.Clicked() && !sel {
						a.setAgentExportGrouping(item.id)
					}
				}
			})
			ui.Spacer(c)
			if ghostBtn(c, p, "mq-sync-agents", icRefresh, "同步到已托管 Agent", "立即按所选分组方式刷新全部已托管 Agent 配置").Clicked() {
				a.syncAllWiredAgentModels()
			}
		})
	})

	// 2. Optional Collapsible Multi-Account Pool & Auto-Switch Controls (Retains 100% of T3 Account Pool power!)
	if a.modelsShowAccounts {
		a.viewCompactAccountPoolPanel(c, p, cfg)
	}

	// 3. Model Filter, Modality & View Switcher Toolbar
	viewMode := a.modelsViewMode
	if viewMode != "provider" {
		viewMode = "family"
	}
	ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
		ui.TextInput(c.Key("mdl-search"), &a.modelsQuery).
			Placeholder("搜索模型 / ID / 供应商...").Width(220)

		// Modality Pills
		ui.Row(c).Padding(3).Gap(2).Radius(9).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
			for _, mod := range []struct {
				id, label string
			}{
				{"all", "全部"},
				{daemon.ModalityChat, "对话"},
				{daemon.ModalityImage, "图像"},
				{daemon.ModalityVideo, "视频"},
				{"audio", "语音"},
			} {
				item := mod
				sel := a.modelsModality == item.id
				seg := ui.Row(c.Key("mmod-"+item.id)).Padding(4, 9).Radius(6).Cursor(ui.CursorPointer)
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
					a.modelsModality = item.id
				}
			}
		})

		// Free-only filter pill
		freeChip := ui.Row(c.Key("mfree-toggle")).Padding(5, 10).Radius(8).Cursor(ui.CursorPointer)
		if a.modelsFreeOnly {
			freeChip.Background(p.emeraldBg).Border(1, p.emerald)
		} else {
			freeChip.Background(p.wellBg).Border(1, p.wellBorder)
		}
		freeChip.Children(func() {
			col, w := p.inkSub, 500
			if a.modelsFreeOnly {
				col, w = p.emeraldInk, 600
			}
			ui.Text(c, "仅免费").FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
		})
		if freeChip.Clicked() {
			a.modelsFreeOnly = !a.modelsFreeOnly
		}

		ui.Spacer(c)

		// View Switcher: 按模型厂商聚合 (Default) | 按供应商分组
		ui.Row(c).Padding(3).Gap(3).Radius(9).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
			for _, vm := range []struct {
				id, label string
			}{
				{"family", "按模型厂商聚合"},
				{"provider", "按供应商分组"},
			} {
				item := vm
				sel := viewMode == item.id
				seg := ui.Row(c.Key("mvm-"+item.id)).Padding(5, 11).Radius(7).Cursor(ui.CursorPointer)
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
					a.modelsViewMode = item.id
				}
			}
		})
	})

	// 4. Empty State if no models available
	if len(a.familyGroups) == 0 {
		elevatedCard(c, p, "models-empty", 36, 24, func() {
			ui.Column(c).AlignSelf(ui.Stretch).Center().Gap(12).Children(func() {
				iconTile(c, "me-ic", icLayers, 48, p.neutralTile, p.inkSub)
				ui.Text(c, "尚未发现可用的模型线路").FontSize(15).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "通过已安装的 Magpie 插件登录订阅账号（如 WorkBuddy / ZCode），或登录 OwlayAI 云端账号，所有可用模型将在此按模型厂商聚合展示并自动对比不同供应商余量。").
					FontSize(12).TextColor(p.inkMuted)
				ui.Row(c).Gap(8).Children(func() {
					if primaryBtn(c, p, "me-login", icKey, "通过插件 / 账号登录", false).Clicked() {
						a.openAddAccountModal()
					}
					if ghostBtn(c, p, "me-mkt", icPlug, "浏览云端 Magpie 插件库", "").Clicked() {
						a.nav = "providers"
						a.provTab = 0
					}
				})
			})
		})
		return
	}

	if viewMode == "provider" {
		a.viewModelsByProvider(c, p)
	} else {
		a.viewModelsByFamily(c, p)
	}
}

// viewModelsByFamily renders the default「按模型厂商聚合」view where every model lists ALL offering providers side-by-side!
func (a *linkApp) viewModelsByFamily(c *ui.Context, p palette) {
	q := strings.ToLower(strings.TrimSpace(a.modelsQuery))
	matchedFams := 0

	ui.Column(c).AlignSelf(ui.Stretch).Gap(12).Children(func() {
		for _, fg := range a.familyGroups {
			var filtered []daemon.AggregatedModel
			for _, m := range fg.Models {
				if a.modelsFreeOnly && !m.HasFree {
					continue
				}
				if a.modelsModality != "all" {
					if a.modelsModality == "audio" {
						if m.Modality != daemon.ModalitySTT && m.Modality != daemon.ModalityTTS {
							continue
						}
					} else if m.Modality != a.modelsModality {
						continue
					}
				}
				if q != "" && !matchesAggregatedModel(m, q) {
					continue
				}
				filtered = append(filtered, m)
			}
			if len(filtered) == 0 {
				continue
			}
			matchedFams++

			fam := fg
			elevatedCard(c, p, "mfam-"+fam.FamilyID, 14, 18, func() {
				// Family Header
				ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
					mono, fromC, toC := familyBrand(fam.FamilyID)
					ui.Row(c).Size(24, 24).Radius(7).Center().
						LinearGradient(ui.LinearGradient{From: fromC, To: toC, Angle: 140, Oklab: true}).Children(func() {
						ui.Text(c, mono).FontSize(10).FontWeight(700).TextColor(ui.RGB(255, 255, 255)).SingleLine()
					})
					ui.Text(c, fam.FamilyLabel).FontSize(14).FontWeight(700).TextColor(p.ink)
					pill(c, "mfc-"+fam.FamilyID, fmt.Sprintf("%d 个模型", len(filtered)), p.wellBg, p.inkSub)
					ui.Spacer(c)
					ui.Text(c, "点击供应商胶囊可直达该插件的模型与选项设置").FontSize(10.5).TextColor(p.inkMuted)
				})

				ui.Column(c).AlignSelf(ui.Stretch).Gap(0).Children(func() {
					for i, mdl := range filtered {
						m := mdl
						if i > 0 {
							ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
						}
						ui.Column(c.Key("mfm-"+m.ID)).AlignSelf(ui.Stretch).Padding(10, 2).Gap(7).Children(func() {
							// Row 1: Model Name + ID + Badges + Copy/Test actions
							ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
								ui.Text(c, m.Name).FontSize(13).FontWeight(600).TextColor(p.ink)
								ui.Text(c, m.ID).Font("monospace").FontSize(11).TextColor(p.inkMuted)
								if m.HasFree {
									pill(c, "mf-fr-"+m.ID, "含免费线路", p.emeraldBg, p.emeraldInk)
								}
								if modBadge := modalityLabel(m.Modality); modBadge != "" {
									pill(c, "mf-md-"+m.ID, modBadge, p.indigoBg, p.indigoInk)
								}
								if m.ContextLimit >= 1_000_000 {
									pill(c, "mf-ctx-"+m.ID, "1M", p.wellBg, p.inkMuted)
								} else if m.ContextLimit >= 200_000 {
									pill(c, "mf-ctx-"+m.ID, fmt.Sprintf("%dK", m.ContextLimit/1000), p.wellBg, p.inkMuted)
								}
								ui.Spacer(c)
								cpBtn := ui.Row(c.Key("mf-cp-"+m.ID)).Size(24, 24).Radius(6).Center().
									Cursor(ui.CursorPointer).Tooltip("复制模型 ID")
								if cpBtn.Hovered() {
									cpBtn.Background(p.hoverBg)
								}
								cpBtn.Children(func() { ui.Icon(c, icCopy).Size(12, 12).TextColor(p.inkMuted) })
								if cpBtn.Clicked() {
									mygo.Clipboard.WriteText(m.ID)
									c.Toast("已复制模型 ID：" + m.ID)
								}
								if m.Modality == daemon.ModalityChat {
									if ghostBtn(c, p, "mf-tst-"+m.ID, icPlay, "测试", "通过本地网关测试该模型连通性").Clicked() {
										firstPlug := ""
										if len(m.Offers) > 0 {
											firstPlug = m.Offers[0].PluginID
										}
										a.testPluginModelAsync(firstPlug, m.ID)
									}
								}
							})

							// Row 2: Multi-Provider Offers side-by-side!
							ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "供应线路：").FontSize(11).TextColor(p.inkMuted)
								for oi, off := range m.Offers {
									o := off
									bg, fg := p.wellBg, p.inkSub
									if o.Free {
										bg, fg = p.emeraldBg, p.emeraldInk
									} else if o.Status == "low_quota" || o.Status == "exhausted" {
										bg, fg = p.roseBg, p.roseInk
									} else if o.SourceKind == "cloud" {
										bg, fg = p.indigoBg, p.indigoInk
									}
									lbl := o.ProviderName
									if o.Free {
										lbl += " · 免费"
									}
									if o.QuotaRatio >= 0 {
										lbl += fmt.Sprintf(" · 余 %.0f%%", o.QuotaRatio*100)
									}
									if o.RoutingOnly {
										lbl += " · 仅路由组"
									}
									pillEl := ui.Row(c.Key(fmt.Sprintf("mfo-%s-%d", m.ID, oi))).
										Padding(3, 9).Gap(5).Radius(999).AlignItems(ui.Center).
										Background(bg).Border(1, p.wellBorder)
									if o.PluginID != "" {
										pillEl.Cursor(ui.CursorPointer).Tooltip("点击打开「" + o.ProviderName + "」插件模型与选项设置")
									}
									pillEl.Children(func() {
										ui.Text(c, lbl).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
										if o.PluginID != "" {
											ui.Text(c, "⚙").FontSize(10).TextColor(fg).SingleLine()
										}
									})
									if o.PluginID != "" && pillEl.Clicked() {
										a.openPluginDetail(o.PluginID)
									}
								}
							})
						})
					}
				})
			})
		}
	})

	if matchedFams == 0 {
		elevatedCard(c, p, "models-no-match", 28, 24, func() {
			ui.Column(c).AlignSelf(ui.Stretch).Center().Gap(8).Children(func() {
				ui.Text(c, "没有符合当前筛选条件的模型").FontSize(13.5).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "尝试清空搜索词、切换模态标签或关闭「仅免费」过滤").FontSize(12).TextColor(p.inkMuted)
			})
		})
	}
}

// viewModelsByProvider renders the alternate「按供应商分组」view with 1-click jump into Plugin Detail settings!
func (a *linkApp) viewModelsByProvider(c *ui.Context, p palette) {
	q := strings.ToLower(strings.TrimSpace(a.modelsQuery))
	type provBucket struct {
		groupID      string
		providerName string
		pluginID     string
		sourceKind   string
		models       []daemon.AggregatedModel
	}
	order := make([]string, 0, 8)
	buckets := make(map[string]*provBucket)

	for _, fg := range a.familyGroups {
		for _, m := range fg.Models {
			if a.modelsFreeOnly && !m.HasFree {
				continue
			}
			if a.modelsModality != "all" {
				if a.modelsModality == "audio" {
					if m.Modality != daemon.ModalitySTT && m.Modality != daemon.ModalityTTS {
						continue
					}
				} else if m.Modality != a.modelsModality {
					continue
				}
			}
			if q != "" && !matchesAggregatedModel(m, q) {
				continue
			}
			for _, off := range m.Offers {
				if a.modelsFreeOnly && !off.Free {
					continue
				}
				b, ok := buckets[off.GroupID]
				if !ok {
					b = &provBucket{
						groupID:      off.GroupID,
						providerName: off.GroupName,
						pluginID:     off.PluginID,
						sourceKind:   off.SourceKind,
					}
					buckets[off.GroupID] = b
					order = append(order, off.GroupID)
				}
				// Deduplicate same model within same provider bucket
				dup := false
				for _, ex := range b.models {
					if ex.ID == m.ID {
						dup = true
						break
					}
				}
				if !dup {
					b.models = append(b.models, m)
				}
			}
		}
	}

	ui.Column(c).AlignSelf(ui.Stretch).Gap(12).Children(func() {
		for _, gid := range order {
			b := buckets[gid]
			if len(b.models) == 0 {
				continue
			}
			elevatedCard(c, p, "mprov-"+b.groupID, 14, 18, func() {
				ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, b.providerName).FontSize(14).FontWeight(700).TextColor(p.ink)
					pill(c, "mpc-"+b.groupID, fmt.Sprintf("%d 个模型", len(b.models)), p.wellBg, p.inkSub)
					ui.Spacer(c)
					if b.pluginID != "" {
						if ghostBtn(c, p, "mp-cfg-"+b.groupID, icSliders, "模型与插件设置", "管理该插件勾选的模型、账号与插件选项").Clicked() {
							a.openPluginDetail(b.pluginID)
						}
					}
				})
				ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(7).Children(func() {
					for _, mdl := range b.models {
						m := mdl
						chip := ui.Row(c.Key("mpm-"+b.groupID+"-"+m.ID)).Padding(5, 11).Gap(6).Radius(999).
							AlignItems(ui.Center).Background(p.wellBg).Border(1, p.wellBorder).
							Cursor(ui.CursorPointer).Tooltip("点击复制模型 ID：" + m.ID)
						if chip.Hovered() {
							chip.Background(p.hoverBg)
						}
						chip.Children(func() {
							ui.Text(c, m.Name).FontSize(12).FontWeight(500).TextColor(p.ink).SingleLine()
							if m.HasFree {
								ui.Row(c).Padding(1, 5).Radius(4).Background(p.emeraldBg).Children(func() {
									ui.Text(c, "免费").FontSize(10).FontWeight(600).TextColor(p.emeraldInk).SingleLine()
								})
							}
							if mb := modalityLabel(m.Modality); mb != "" {
								ui.Row(c).Padding(1, 5).Radius(4).Background(p.indigoBg).Children(func() {
									ui.Text(c, mb).FontSize(10).TextColor(p.indigoInk).SingleLine()
								})
							}
						})
						if chip.Clicked() {
							mygo.Clipboard.WriteText(m.ID)
							c.Toast("已复制模型 ID：" + m.ID)
						}
					}
				})
			})
		}
	})
}

// viewCompactAccountPoolPanel renders the expandable Multi-Account Auto-Switch & Slot list inside「可用模型与路由」.
func (a *linkApp) viewCompactAccountPoolPanel(c *ui.Context, p palette, cfg store.AutoSwitchConfig) {
	elevatedCard(c, p, "models-acct-panel", 14, 18, func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			iconTile(c, "mas-ic", icSwitch, 32, p.neutralTile, p.inkSub)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "统一多账号额度池 · 剩余 Token 自动切号引擎").FontSize(13).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "同一模型存在多个账号时按余量自动切换；点击账号右侧「设置」可进入对应插件配置页").FontSize(11).TextColor(p.inkMuted)
			})
			en := cfg.Enabled
			if ui.Switch(c.Key("m-sw-as"), &en).Label("自动切号").Changed() {
				cfg.Enabled = en
				a.saveAutoSwitch(cfg)
			}
		})

		ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "低额阈值").FontSize(11).TextColor(p.inkMuted)
				ui.Row(c).Padding(2).Gap(2).Radius(7).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					for _, pct := range []int{5, 10, 15, 20} {
						r := float64(pct) / 100.0
						sel := int(cfg.MinRemainingRatio*100+0.5) == pct
						seg := ui.Row(c.Key(fmt.Sprintf("mas-pct-%d", pct))).Padding(3, 8).Radius(5).Cursor(ui.CursorPointer)
						if sel {
							seg.Background(p.activeNav)
						}
						seg.Children(func() {
							col, w := p.inkMuted, 500
							if sel {
								col, w = p.ink, 600
							}
							ui.Textf(c, "%d%%", pct).FontSize(11).FontWeight(w).TextColor(col).SingleLine()
						})
						if seg.Clicked() {
							cfg.MinRemainingRatio = r
							a.saveAutoSwitch(cfg)
						}
					}
				})
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "切号策略").FontSize(11).TextColor(p.inkMuted)
				ui.Row(c).Padding(2).Gap(2).Radius(7).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					for _, stg := range []struct{ id, label string }{
						{"highest_quota", "最高余量"},
						{"priority_drain", "顺位耗尽"},
						{"round_robin", "轮询均衡"},
					} {
						item := stg
						sel := cfg.Strategy == item.id
						seg := ui.Row(c.Key("mas-stg-"+item.id)).Padding(3, 8).Radius(5).Cursor(ui.CursorPointer)
						if sel {
							seg.Background(p.activeNav)
						}
						seg.Children(func() {
							col, w := p.inkMuted, 500
							if sel {
								col, w = p.ink, 600
							}
							ui.Text(c, item.label).FontSize(11).FontWeight(w).TextColor(col).SingleLine()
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
			if ui.Checkbox(c.Key("mas-onerr"), &errSw, "遇 429/402 自动熔断切号").Changed() {
				cfg.SwitchOnError = errSw
				a.saveAutoSwitch(cfg)
			}
		})

		if len(a.snap.Accounts) > 0 {
			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
			for i, acc := range a.snap.Accounts {
				item := acc
				isPri := item.ID == cfg.ActiveAccountID
				stText, stBg, stFg := accountStatusBadge(p, item.Status, isPri)
				if i > 0 {
					ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
				}
				ui.Row(c.Key("macct-"+item.ID)).AlignSelf(ui.Stretch).Padding(8, 2).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, item.Label).FontSize(12.5).FontWeight(600).TextColor(p.ink)
							pill(c, "mast-"+item.ID, stText, stBg, stFg)
							pill(c, "mapv-"+item.ID, item.ProviderName, p.wellBg, p.inkSub)
							if item.PlanLabel != "" {
								pill(c, "mapl-"+item.ID, item.PlanLabel, p.accentBg, p.accentInk)
							}
						})
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Width(130).Children(func() {
								tone := "gold"
								if item.QuotaRatio <= 0.15 {
									tone = "coral"
								}
								quotaBar(c, p, "maqb-"+item.ID, item.QuotaRatio, 4.5, tone)
							})
							ui.Textf(c, "余 %s / %s (%.0f%%)", formatTokCompact(item.QuotaRemainingTokens), formatTokCompact(item.QuotaTotalTokens), item.QuotaRatio*100).
								Font("monospace").FontSize(11).TextColor(p.inkMuted)
						})
					})
					if item.PluginID != "" {
						if ghostBtn(c, p, "macfg-"+item.ID, icSliders, "插件设置", "").Clicked() {
							a.openPluginDetail(item.PluginID)
						}
					}
					if !isPri && item.Enabled {
						if ghostBtn(c, p, "mapri-"+item.ID, icCheck, "设为主力", "").Clicked() {
							a.setPrimaryAccount(item.ID)
						}
					}
					accEn := item.Enabled
					if ui.Switch(c.Key("masw-"+item.ID), &accEn).Label("启用").Changed() {
						a.toggleAccountEnabled(item.ID, accEn)
					}
					if softDangerBtn(c, p, "madel-"+item.ID, icTrash, "", false).Clicked() {
						a.deleteAccount(item.ID)
					}
				})
			}
		}

		if len(a.snap.SwitchHistory) > 0 {
			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
			ui.Text(c, "最近自动切号记录").FontSize(11).FontWeight(600).TextColor(p.inkMuted)
			n := min(len(a.snap.SwitchHistory), 4)
			for i := 0; i < n; i++ {
				ev := a.snap.SwitchHistory[i]
				ui.Row(c.Key(fmt.Sprintf("mswev-%d", i))).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ev.Timestamp.Local().Format("15:04:05")).Font("monospace").FontSize(10.5).TextColor(p.inkMuted)
					pill(c, fmt.Sprintf("mswto-%d", i), ev.FromLabel+" → "+ev.ToLabel, p.accentBg, p.accentInk)
					ui.Text(c, ev.Reason).FontSize(11).TextColor(p.inkSub).Grow(1).SingleLine()
				})
			}
		}
	})
}

func (a *linkApp) totalAggregatedModelCount() int {
	n := 0
	for _, f := range a.familyGroups {
		n += len(f.Models)
	}
	return n
}

func matchesAggregatedModel(m daemon.AggregatedModel, q string) bool {
	if strings.Contains(strings.ToLower(m.ID), q) ||
		strings.Contains(strings.ToLower(m.Name), q) ||
		strings.Contains(strings.ToLower(m.FamilyLabel), q) {
		return true
	}
	for _, off := range m.Offers {
		if strings.Contains(strings.ToLower(off.ProviderName+" "+off.AccountLabel), q) {
			return true
		}
	}
	return false
}

func modalityLabel(mod string) string {
	switch mod {
	case daemon.ModalityImage:
		return "图像"
	case daemon.ModalityVideo:
		return "视频"
	case daemon.ModalitySTT:
		return "语音转文字"
	case daemon.ModalityTTS:
		return "文字转语音"
	default:
		return ""
	}
}

func familyBrand(famID string) (string, ui.Color, ui.Color) {
	switch famID {
	case "claude":
		return "CL", ui.Hex("#c96b3b"), ui.Hex("#9a4b24")
	case "openai":
		return "GP", ui.Hex("#334155"), ui.Hex("#1e293b")
	case "gemini":
		return "GM", ui.Hex("#4f46e5"), ui.Hex("#3730a3")
	case "deepseek":
		return "DS", ui.Hex("#3b64b8"), ui.Hex("#254587")
	case "glm":
		return "GL", ui.Hex("#0ea5e9"), ui.Hex("#0369a1")
	case "kimi":
		return "KM", ui.Hex("#1e293b"), ui.Hex("#0f172a")
	case "qwen":
		return "QW", ui.Hex("#6366f1"), ui.Hex("#4338ca")
	case "minimax":
		return "MM", ui.Hex("#db2777"), ui.Hex("#9d174d")
	case "hunyuan":
		return "HY", ui.Hex("#10b981"), ui.Hex("#047857")
	case "grok":
		return "GK", ui.Hex("#27272a"), ui.Hex("#09090b")
	default:
		return "AI", ui.Hex("#475569"), ui.Hex("#334155")
	}
}
