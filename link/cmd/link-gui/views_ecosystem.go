package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mtsec/kernel/seams"
	"mtsec/link/internal/launcher"
)

// --- Page: Providers & Cloud-Managed Magpie Plugins ---

func (a *linkApp) viewProvidersAndPlugins(c *ui.Context, p palette) {
	ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Padding(3).Gap(3).Radius(10).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
			tabs := []struct {
				idx   int
				label string
				count int
			}{
				{0, "云端 Magpie 插件库", len(a.snap.InstalledPlugins)},
				{1, "本机直连供应商", len(a.snap.LocalProviders)},
				{2, "极客本地调试", 0},
			}
			for _, tb := range tabs {
				item := tb
				sel := a.provTab == item.idx
				btn := ui.Row(c.Key(fmt.Sprintf("ptab-%d", item.idx))).Padding(6, 13).Gap(6).Radius(7).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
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
					ui.Text(c, item.label).FontSize(12).FontWeight(w).TextColor(col).SingleLine()
					if item.count > 0 {
						ui.Text(c, fmt.Sprint(item.count)).Font("monospace").FontSize(10.5).TextColor(p.inkMuted).SingleLine()
					}
				})
				if btn.Clicked() {
					a.provTab = item.idx
				}
			}
		})
		ui.Spacer(c)
		if a.provTab == 0 {
			if ghostBtn(c, p, "btn-probe-host", icCpu, "检测插件宿主", "检测本地 plugin-host v2.1 运行状态").Clicked() {
				a.probePluginHostAsync()
			}
			if primaryBtn(c, p, "btn-fetch-cat", icRefresh, "同步云端插件库", a.busy).Clicked() {
				a.fetchMagpieMarketplaceAsync(true)
			}
		} else if a.provTab == 1 {
			if primaryBtn(c, p, "btn-open-add-prov", icPlus, "新增本地供应商", false).Clicked() {
				a.addProvOpen = true
			}
		}
	})

	switch a.provTab {
	case 0:
		a.viewCloudPluginsTab(c, p)
	case 1:
		a.viewLocalProvidersTab(c, p)
	default:
		a.viewDevDebugTab(c, p)
	}
}

func (a *linkApp) viewLocalProvidersTab(c *ui.Context, p palette) {
	if len(a.snap.LocalProviders) == 0 {
		elevatedCard(c, p, "prov-empty", 36, 28, func() {
			ui.Column(c).AlignSelf(ui.Stretch).Center().Gap(12).Children(func() {
				iconTile(c, "pe-ic", icPlug, 48, p.neutralTile, p.inkSub)
				ui.Text(c, "尚未配置本机直连供应商").FontSize(15).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "所有 API Key 仅保存在本机 ~/.mtsec-link/state.json，永不上传云端。支持 Anthropic、OpenAI、DeepSeek 及兼容端点。").
					FontSize(12).TextColor(p.inkMuted)
				if primaryBtn(c, p, "pe-add", icPlus, "新增第一个供应商", false).Clicked() {
					a.addProvOpen = true
				}
			})
		})
		return
	}

	ui.Column(c).AlignSelf(ui.Stretch).Gap(10).Children(func() {
		for _, lp := range a.snap.LocalProviders {
			item := lp
			elevatedCard(c, p, "lp-"+item.ID, 14, 18, func() {
				ui.Row(c).AlignSelf(ui.Stretch).Gap(14).AlignItems(ui.Center).Children(func() {
					iconTile(c, "lpic-"+item.ID, icPlug, 38, p.neutralTile, p.inkSub)
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Row(c).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, item.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink)
							pill(c, "lppr-"+item.ID, string(item.WireProtocol), p.wellBg, p.inkSub)
							pill(c, "lpdr-"+item.ID, item.DriverID, p.wellBg, p.inkMuted)
							if item.PluginTrust == seams.TrustDevUnsigned {
								pill(c, "lpt-"+item.ID, "未签名开发", p.amberBg, p.amberInk)
							}
						})
						ui.Text(c, item.BaseURL).Font("monospace").FontSize(11).TextColor(p.inkMuted).SingleLine()
						ui.Row(c).Wrap().Gap(5).Children(func() {
							for _, m := range item.Models {
								pill(c, "lpm-"+item.ID+"-"+m, m, p.wellBg, p.inkSub)
							}
						})
					})
					en := item.Enabled
					if ui.Switch(c.Key("sw-lp-"+item.ID), &en).Label("启用 "+item.Name).Changed() {
						a.toggleProviderEnabled(item.ID, en)
					}
					if softDangerBtn(c, p, "del-lp-"+item.ID, icTrash, "", false).Clicked() {
						a.deleteProvider(item.ID)
					}
				})
			})
		}
	})
}

func (a *linkApp) viewCloudPluginsTab(c *ui.Context, p palette) {
	// 1. Unified Cloud Registry + Local Plugin-Host v2.1 Health Ribbon
	elevatedCard(c, p, "ed25519-bar", 14, 18, func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			iconTile(c, "ed-ic", icShield, 36, p.neutralTile, p.inkSub)
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, "OwlayAI 云端 Magpie 插件库").FontSize(13.5).FontWeight(600).TextColor(p.ink)
					pill(c, "ed-cnt", fmt.Sprintf("本机已装 %d 个", len(a.snap.InstalledPlugins)), p.accentBg, p.accentInk)
					if a.pluginHostHealth.Healthy {
						pill(c, "ph-ok", fmt.Sprintf("● 插件宿主在线 (%d 缓存)", a.pluginHostHealth.InstalledCount), p.emeraldBg, p.emeraldInk)
					} else {
						pill(c, "ph-off", "⚠ 插件宿主未连接 :9090", p.roseBg, p.roseInk)
					}
				})
				cloudSrc := a.snap.CloudURL
				if cloudSrc == "" {
					cloudSrc = "http://127.0.0.1:8080"
				}
				ui.Textf(c, "插件清单严格由您的云端中转站 %s 统一签发与 Kill-Switch 管控；安装后即可直接通过插件 OAuth / API 登录订阅账号。", cloudSrc).
					FontSize(11).TextColor(p.inkMuted)
			})
		})
	})

	// 2. Installed Plugins — Ready for Per-Plugin Model Settings & 1-Click Account Login!
	if len(a.snap.InstalledPlugins) > 0 {
		sectionHeading(c, p, fmt.Sprintf("本机已安装插件 (%d)", len(a.snap.InstalledPlugins)), "点击「模型与设置」可像 Magpie 一样勾选模型、管理多账号与配置插件选项（如仅免费模型、隐藏标识等）", nil)
		ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(12).Children(func() {
			for _, pl := range a.snap.InstalledPlugins {
				item := pl
				mono, fromC, toC := pluginBrand(item.Name, item.Package)
				pCfg := a.daemon.GetPluginConfig(item.ID)
				acctCnt := 0
				for _, acc := range a.snap.Accounts {
					if acc.PluginID == item.ID {
						acctCnt++
					}
				}
				elevatedCard(c, p, "inst-"+item.ID, 14, 16, func() {
					ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
						monogramTile(c, "instm-"+item.ID, mono, fromC, toC)
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
								ui.Text(c, item.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink)
								if item.Version != "" {
									pill(c, "iv-"+item.ID, "v"+strings.TrimPrefix(item.Version, "v"), p.wellBg, p.inkSub)
								}
								if item.Killed {
									pill(c, "ik-"+item.ID, "已熔断", p.roseBg, p.roseInk)
								} else if !pCfg.Enabled {
									pill(c, "ioff-"+item.ID, "已停用", p.wellBg, p.inkMuted)
								} else if acctCnt > 0 {
									pill(c, "iac-"+item.ID, fmt.Sprintf("已登录 %d 账号", acctCnt), p.emeraldBg, p.emeraldInk)
								} else if item.AuthMode == "oauth" {
									pill(c, "ia-"+item.ID, "OAuth 订阅", p.accentBg, p.accentInk)
								} else {
									pill(c, "ia-"+item.ID, "API Key", p.wellBg, p.inkSub)
								}
								if daemonIsFreeOnly(pCfg.Options) {
									pill(c, "ifree-"+item.ID, "仅免费", p.emeraldBg, p.emeraldInk)
								}
							})
							pkgLbl := item.Package
							if pkgLbl == "" {
								pkgLbl = item.ID
							}
							ui.Text(c, pkgLbl).Font("monospace").FontSize(10.5).TextColor(p.inkMuted).SingleLine()
						})
					})
					if item.Description != "" {
						ui.Text(c, item.Description).FontSize(11.5).LineHeight(1.4).TextColor(p.inkMuted)
					}
					ui.Row(c).AlignSelf(ui.Stretch).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
						if len(item.Models) > 0 {
							ui.Textf(c, "%d 个模型", len(item.Models)).Font("monospace").FontSize(11).TextColor(p.inkMuted)
						}
						ui.Spacer(c)
						if !item.Killed {
							if ghostBtn(c, p, "inst-cfg-"+item.ID, icSliders, "模型与设置", "配置该插件的账号、模型勾选、多模态模型与原生插件选项").Clicked() {
								a.openPluginDetail(item.ID)
							}
							if primaryBtn(c, p, "inst-login-"+item.ID, icKey, "登录账号", a.busy).Clicked() {
								a.openPluginAccountLogin(item.ID)
							}
						}
						if softDangerBtn(c, p, "inst-rm-"+item.ID, icTrash, "", false).Clicked() {
							a.uninstallInstalledPlugin(item.ID)
						}
					})
				})
			}
		})
	}

	// 3. Full Cloud-Managed Magpie Plugin Marketplace (274+ Official & Community Plugins)
	sectionHeading(c, p, fmt.Sprintf("云端 Magpie 插件市场 (%d)", len(a.magpieMarket)), "与运营后台同源的官方及社区 Magpie 插件库（WorkBuddy、ZCode、Qoder、Trae、Antigravity 等），按热度排行", nil)

	ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
		ui.TextInput(c.Key("mkt-search"), &a.marketQuery).
			Placeholder("搜索插件名称 / 包名 / 模型（如 WorkBuddy、ZCode、Qoder、Trae）...").Width(330)

		ui.Row(c).Padding(3).Gap(3).Radius(9).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
			for _, cat := range []struct {
				id    string
				label string
			}{
				{"all", "全部插件"},
				{"oauth", "订阅 OAuth"},
				{"community", "Magpie 社区"},
				{"official_vendor", "官方直连"},
				{"installed", "已安装"},
			} {
				item := cat
				sel := a.marketCategory == item.id
				seg := ui.Row(c.Key("mcat-"+item.id)).Padding(5, 10).Radius(7).Cursor(ui.CursorPointer)
				if sel {
					seg.Background(p.activeNav)
					if !p.dark {
						seg.Shadow(0, 1, 3, 0, p.cardShadow)
					}
				} else if seg.Hovered() {
					seg.Background(p.hoverBg)
				}
				seg.Children(func() {
					col, w := p.inkMuted, 500
					if sel {
						col, w = p.ink, 600
					}
					ui.Text(c, item.label).FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
				})
				if seg.Clicked() {
					a.marketCategory = item.id
					a.marketPageLimit = 24
				}
			}
		})
	})

	filtered := a.filteredMagpieMarket()
	if len(filtered) == 0 {
		elevatedCard(c, p, "cat-empty", 30, 24, func() {
			ui.Column(c).AlignSelf(ui.Stretch).Center().Gap(10).Children(func() {
				if len(a.magpieMarket) == 0 {
					ui.Text(c, "点击右上角「同步云端插件库」拉取您的 OwlayAI 云端 Magpie 插件库").FontSize(13.5).FontWeight(600).TextColor(p.ink)
					ui.Text(c, "客户端不直接访问外部未审核源，统一通过您的云端中转站同步全部 Magpie 社区与官方插件").FontSize(12).TextColor(p.inkMuted)
					if primaryBtn(c, p, "cat-emp-sync", icRefresh, "立即同步云端插件库", a.busy).Clicked() {
						a.fetchMagpieMarketplaceAsync(false)
					}
				} else {
					ui.Text(c, "未找到匹配的 Magpie 插件").FontSize(13.5).FontWeight(600).TextColor(p.ink)
					ui.Text(c, "尝试更换搜索关键词或切换到「全部插件」查看完整排行榜").FontSize(12).TextColor(p.inkMuted)
				}
			})
		})
		return
	}

	installedSet := map[string]bool{}
	for _, pl := range a.snap.InstalledPlugins {
		installedSet[pl.ID] = true
	}

	limit := min(len(filtered), max(24, a.marketPageLimit))
	ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(12).Children(func() {
		for i := 0; i < limit; i++ {
			item := filtered[i]
			isInst := installedSet[item.ID]
			mono, fromC, toC := pluginBrand(item.Name, item.Package)
			desc := strings.TrimSpace(item.DescriptionZH)
			if desc == "" {
				desc = strings.TrimSpace(item.Description)
			}

			elevatedCard(c, p, "mkt-"+item.ID, 14, 16, func() {
				ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
					monogramTile(c, "mktm-"+item.ID, mono, fromC, toC)
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, item.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink)
							if isInst {
								pill(c, "mk-in-"+item.ID, "✓ 已安装", p.emeraldBg, p.emeraldInk)
							}
							if item.AuthMode == "oauth" {
								pill(c, "mk-au-"+item.ID, "OAuth 订阅", p.accentBg, p.accentInk)
							} else if item.Category == "official_vendor" {
								pill(c, "mk-au-"+item.ID, "官方 API", p.wellBg, p.inkSub)
							}
						})
						metaParts := []string{}
						if item.UsersCount > 0 {
							metaParts = append(metaParts, formatCompactUsers(item.UsersCount)+" 在用")
						}
						if item.LikesCount > 0 {
							metaParts = append(metaParts, fmt.Sprintf("♥ %d", item.LikesCount))
						}
						if item.Package != "" {
							metaParts = append(metaParts, item.Package)
						}
						ui.Text(c, strings.Join(metaParts, " · ")).Font("monospace").FontSize(10.5).TextColor(p.inkMuted).SingleLine()
					})
				})

				if desc != "" {
					ui.Text(c, desc).FontSize(11.5).LineHeight(1.42).TextColor(p.inkMuted)
				}

				ui.Row(c).AlignSelf(ui.Stretch).Gap(7).AlignItems(ui.Center).Children(func() {
					if item.Community {
						pill(c, "mk-src-"+item.ID, "Magpie 社区", p.wellBg, p.inkMuted)
					} else {
						pill(c, "mk-src-"+item.ID, "官方内置", p.wellBg, p.inkMuted)
					}
					ui.Spacer(c)
					if isInst {
						if ghostBtn(c, p, "mk-cfg-"+item.ID, icSliders, "模型与设置", "进入该插件的详情与模型设置页").Clicked() {
							a.openPluginDetail(item.ID)
						}
						if primaryBtn(c, p, "mk-login-"+item.ID, icKey, "登录账号", a.busy).Clicked() {
							a.openPluginAccountLogin(item.ID)
						}
					} else {
						if ghostBtn(c, p, "mk-inst-"+item.ID, icPlus, "仅安装", "安装插件到本地 plugin-host").Clicked() {
							a.installMagpiePluginAsync(item, false)
						}
						if primaryBtn(c, p, "mk-instgo-"+item.ID, icKey, "安装并登录", a.busy).Clicked() {
							a.installMagpiePluginAsync(item, true)
						}
					}
				})
			})
		}
	})

	if len(filtered) > limit {
		ui.Row(c).AlignSelf(ui.Stretch).Center().Padding(6, 0).Children(func() {
			if ghostBtn(c, p, "mkt-more", icRefresh, fmt.Sprintf("加载更多插件（已展示 %d / %d）", limit, len(filtered)), "").Clicked() {
				a.marketPageLimit += 24
			}
		})
	}
}

func pluginBrand(name, pkg string) (string, ui.Color, ui.Color) {
	low := strings.ToLower(name + " " + pkg)
	switch {
	case strings.Contains(low, "workbuddy"):
		return "WB", ui.Hex("#10b981"), ui.Hex("#047857")
	case strings.Contains(low, "zcode") || strings.Contains(low, "glm"):
		return "ZC", ui.Hex("#334155"), ui.Hex("#0f172a")
	case strings.Contains(low, "qoder"):
		return "QD", ui.Hex("#6366f1"), ui.Hex("#4338ca")
	case strings.Contains(low, "trae"):
		return "TR", ui.Hex("#0ea5e9"), ui.Hex("#0369a1")
	case strings.Contains(low, "antigravity") || strings.Contains(low, "agy"):
		return "AG", ui.Hex("#c99d58"), ui.Hex("#966e32")
	case strings.Contains(low, "opencode"):
		return "OC", ui.Hex("#5b5ce6"), ui.Hex("#3730a3")
	case strings.Contains(low, "kimi"):
		return "KM", ui.Hex("#1e293b"), ui.Hex("#0f172a")
	case strings.Contains(low, "claude") || strings.Contains(low, "anthropic"):
		return "CL", ui.Hex("#c96b3b"), ui.Hex("#9a4b24")
	case strings.Contains(low, "codex") || strings.Contains(low, "openai"):
		return "CX", ui.Hex("#334155"), ui.Hex("#1e293b")
	case strings.Contains(low, "deepseek"):
		return "DS", ui.Hex("#3b64b8"), ui.Hex("#254587")
	case strings.Contains(low, "gemini") || strings.Contains(low, "google"):
		return "GM", ui.Hex("#4f46e5"), ui.Hex("#3730a3")
	default:
		clean := strings.TrimSpace(name)
		if len(clean) >= 2 {
			r := []rune(strings.ToUpper(clean))
			if len(r) >= 2 && r[0] < 128 && r[1] < 128 {
				return string(r[:2]), ui.Hex("#475569"), ui.Hex("#334155")
			}
		}
		return "MP", ui.Hex("#475569"), ui.Hex("#334155")
	}
}

func (a *linkApp) viewDevDebugTab(c *ui.Context, p palette) {
	elevatedCard(c, p, "dev-debug-card", 18, 20, func() {
		devOn := a.snap.DevDebugMode
		ui.Row(c).AlignSelf(ui.Stretch).Gap(14).AlignItems(ui.Center).Children(func() {
			iconTile(c, "dd-ic", icCode, 38, p.neutralTile, p.inkSub)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "本地开发者调试模式（极客插件侧载）").FontSize(13.5).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "允许加载本机未签名 .mjs 插件脚本；内核级硬隔离：严禁加入 P2P 共享池或企业工作区").FontSize(12).TextColor(p.inkMuted)
			})
			if ui.Switch(c.Key("sw-dev-mode"), &devOn).Disabled(a.snap.EnterpriseLock).Label("开发者调试模式").Changed() {
				a.setDevDebugMode(devOn)
			}
		})

		if a.snap.DevDebugMode && !a.snap.EnterpriseLock {
			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
			ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(12).Children(func() {
				a.labeledInput(c, p, "dev-id", "插件 ID（选填）", &a.devPluginID, "dev-my-adapter", false, nil)
				a.labeledInput(c, p, "dev-name", "插件显示名称（选填）", &a.devPluginName, "My Custom Provider", false, nil)
				a.labeledInput(c, p, "dev-path", "本地入口脚本路径 *", &a.devPluginPath, `E:\plugins\my-plugin\index.mjs`, false, nil)
				a.labeledInput(c, p, "dev-models", "声明模型列表（逗号分隔）", &a.devPluginModels, "custom-llm-v1, deepseek-v4", false, nil)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				if primaryBtn(c, p, "btn-dev-sideload", icPlus, "侧载本地调试插件", false).Clicked() {
					a.installDevPlugin()
				}
				pill(c, "dev-warn", "仅限本机自用 · 禁止共享", p.amberBg, p.amberInk)
			})
		}
	})
}

func (a *linkApp) viewAddProviderModal(c *ui.Context, p palette) {
	ui.Modal(c, &a.addProvOpen, func() {
		ui.Column(c).Width(490).Gap(14).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "新增本机直连供应商").FontSize(16).FontWeight(700).TextColor(p.ink)
				ui.Text(c, "凭证 100% 留存本机加密状态文件，可参与云地混编或 P2P 算力共享").FontSize(12).TextColor(p.inkMuted)
			})
			ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(10).Children(func() {
				a.labeledInput(c, p, "mp-name", "供应商名称 *", &a.newProvName, "DeepSeek / Anthropic", false, nil)
				a.labeledInput(c, p, "mp-id", "唯一 ID（选填）", &a.newProvID, "prov-deepseek", false, nil)
				ui.Column(c).Gap(5).Children(func() {
					ui.Text(c, "协议格式 (WireProtocol)").FontSize(11.5).FontWeight(500).TextColor(p.inkSub)
					ui.Select(c.Key("mp-proto"), &a.newProvProto, []string{
						string(seams.WireAnthropic),
						string(seams.WireOpenAIChat),
						string(seams.WireOpenAIResponses),
						string(seams.WireGemini),
					}).AlignSelf(ui.Stretch)
				})
				ui.Column(c).Gap(5).Children(func() {
					ui.Text(c, "执行驱动 (Driver)").FontSize(11.5).FontWeight(500).TextColor(p.inkSub)
					ui.Select(c.Key("mp-driver"), &a.newProvDriver, []string{"native_http", "magpie_bridge"}).AlignSelf(ui.Stretch)
				})
			})
			a.labeledInput(c, p, "mp-url", "上游 Base URL *", &a.newProvBaseURL, "https://api.deepseek.com", false, nil)
			a.labeledInput(c, p, "mp-key", "API Key（仅存本机）", &a.newProvAPIKey, "sk-...", true, nil)
			a.labeledInput(c, p, "mp-models", "模型列表 *（逗号分隔，支持 * 通配）", &a.newProvModels, "claude-sonnet-4-6, deepseek-v4", false, nil)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ghostBtn(c, p, "mp-cancel", nil, "取消", "").Clicked() {
					a.addProvOpen = false
				}
				if primaryBtn(c, p, "mp-save", icCheck, "保存供应商", false).Clicked() {
					a.saveNewProvider()
				}
			})
		})
	})
}

// --- Page: Coding Agent Direct Launcher & Wiring ---

func agentBrand(agentID string) (monogram string, from, to ui.Color, proto string) {
	switch agentID {
	case "claude-code":
		return "CL", ui.Hex("#c96b3b"), ui.Hex("#9a4b24"), "Anthropic Messages"
	case "codex":
		return "CX", ui.Hex("#334155"), ui.Hex("#1e293b"), "OpenAI Responses + 模型目录"
	case "grok":
		return "GK", ui.Hex("#18181b"), ui.Hex("#3f3f46"), "Grok Build · OpenAI Chat"
	case "dsh":
		return "DS", ui.Hex("#3b64b8"), ui.Hex("#254587"), "OpenAI Chat"
	case "opencode":
		return "OC", ui.Hex("#5b5ce6"), ui.Hex("#4338ca"), "OpenCode v2 分组模型 + 自动启用"
	default:
		return "AG", ui.Hex("#475569"), ui.Hex("#334155"), "Local Gateway"
	}
}

func (a *linkApp) viewAgents(c *ui.Context, p palette) {
	elevatedCard(c, p, "launch-workdir-card", 14, 18, func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			iconTile(c, "lwd-ic", icFolder, 34, p.neutralTile, p.inkSub)
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, "启动项目目录").FontSize(12.5).FontWeight(600).TextColor(p.ink)
				ui.Text(c, "拉起后直接在此目录打开终端").FontSize(11).TextColor(p.inkMuted)
			})
			if ui.TextInput(c.Key("in-workdir"), &a.launchWorkDir).Placeholder(`E:\workspace\my-project`).Grow(1).Changed() {
				a.saveLaunchWorkDir(a.launchWorkDir)
			}
			if ghostBtn(c, p, "btn-pick-dir", icFolder, "选择目录", "打开系统文件夹选择器").Clicked() {
				a.pickLaunchWorkDirAsync()
			}
			if primaryBtn(c, p, "btn-open-api-term", icTerminal, "打开预配置 API 终端", false).Clicked() {
				a.launchAgent("terminal")
			}
		})
	})

	sectionHeading(c, p, "本机 Coding Agents 一键拉起与托管", "拉起时自动备份原配置并按分组写入可用模型；随时可点击「恢复原配置」按备份原样还原客户端原始配置", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if len(a.modelGroups) > 0 {
				pill(c, "ag-models-cnt", fmt.Sprintf("%d 组 · %d 模型", len(a.modelGroups), a.totalGroupedModelCount()), p.emeraldBg, p.emeraldInk)
			}
			if ghostBtn(c, p, "ag-sync-models", icRefresh, "同步分组模型", "将最新已登录插件/账号模型重新写入所有已托管 Agent 并热重载 OpenCode").Clicked() {
				a.syncAllWiredAgentModels()
			}
			if a.wiredAgentCount() > 0 || a.backedUpAgentCount() > 0 {
				if softDangerBtn(c, p, "ag-restore-all", icBack, "恢复全部原配置", false).Clicked() {
					a.restoreAllAgents()
				}
			}
			pill(c, "ag-summary", fmt.Sprintf("已托管 %d / %d", a.wiredAgentCount(), len(a.agents)), p.accentBg, p.accentInk)
		})
	})

	ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(14).Children(func() {
		for _, ag := range a.agents {
			item := ag
			draft := a.agentModelDraft[item.AgentID]
			mono, fromC, toC, proto := agentBrand(item.AgentID)
			cliInfo := a.detectedCLIs[item.AgentID]

			elevatedCard(c, p, "ag-"+item.AgentID, 16, 18, func() {
				ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Children(func() {
					monogramTile(c, "agm-"+item.AgentID, mono, fromC, toC)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, item.DisplayName).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
							if item.Wired {
								pill(c, "ags-"+item.AgentID, "已托管", p.emeraldBg, p.emeraldInk)
							} else {
								pill(c, "ags-"+item.AgentID, "未托管", p.wellBg, p.inkMuted)
							}
							if item.HasBackup {
								pill(c, "agbk-"+item.AgentID, "已备份原配置", p.wellBg, p.inkSub)
							}
							if cliInfo.DesktopFound {
								lbl := "客户端就绪"
								if cliInfo.DesktopLabel != "" {
									lbl = "客户端 · " + cliInfo.DesktopLabel
								}
								pill(c, "agdesk-"+item.AgentID, lbl, p.emeraldBg, p.emeraldInk)
							}
							if cliInfo.CLIFound {
								pill(c, "agcli-"+item.AgentID, "CLI · "+filepath.Base(cliInfo.CLIPath), p.accentBg, p.accentInk)
							}
							if !cliInfo.DesktopFound && !cliInfo.CLIFound {
								pill(c, "agnone-"+item.AgentID, "可指定本地程序", p.wellBg, p.inkMuted)
							}
						})
						subTxt := proto
						if cliInfo.DesktopFound && cliInfo.DesktopTarget != "" {
							subTxt = proto + " · " + cliInfo.DesktopTarget
						} else if cliInfo.CLIFound {
							subTxt = proto + " · " + cliInfo.CLIPath
						}
						ui.Text(c, subTxt).FontSize(10.5).TextColor(p.inkMuted).SingleLine()
					})
				})

				ui.Row(c).AlignSelf(ui.Stretch).Padding(6, 10).Radius(8).Background(p.wellBg).Border(1, p.wellBorder).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, item.ConfigPath).Font("monospace").FontSize(10.5).TextColor(p.inkMuted).SingleLine().Grow(1)
					pickBtn := ui.Row(c.Key("ag-path-"+item.AgentID)).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer).
						Tooltip("手动指定该客户端/CLI 的本地 .exe 或快捷方式路径")
					if pickBtn.Hovered() {
						pickBtn.Background(p.hoverBg)
					}
					pickBtn.Children(func() {
						ui.Text(c, "指定程序").FontSize(10.5).FontWeight(500).TextColor(p.accentInk).SingleLine()
					})
					if pickBtn.Clicked() {
						a.pickCustomAgentBinaryAsync(item.AgentID)
					}
				})

				// Row 1: Grouped Model Picker Trigger
				dispModel := draft
				groupTag := ""
				isFree := false
				if entry, found := a.modelEntryByID(draft); found {
					dispModel = entry.Name
					groupTag = strings.TrimPrefix(entry.GroupName, "OwlayAI · ")
					isFree = entry.Free
				}
				if dispModel == "" {
					dispModel = "选择目标模型..."
				}
				picker := ui.Row(c.Key("ag-pick-"+item.AgentID)).AlignSelf(ui.Stretch).Padding(7, 11).Gap(6).Radius(8).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(p.wellBg).Border(1, p.wellBorder).
					Tooltip("点击按供应商分组搜索并切换模型")
				if picker.Hovered() {
					picker.Background(p.hoverBg)
				}
				picker.Children(func() {
					ui.Text(c, dispModel).FontSize(12).FontWeight(500).TextColor(p.ink).SingleLine().Grow(1)
					if isFree {
						pill(c, "agmf-"+item.AgentID, "免费", p.emeraldBg, p.emeraldInk)
					} else if groupTag != "" {
						pill(c, "agmg-"+item.AgentID, groupTag, p.accentBg, p.accentInk)
					}
					ui.Text(c, "▾").FontSize(11).TextColor(p.inkMuted).SingleLine()
				})
				if picker.Clicked() {
					a.openModelPickerForAgent(item.AgentID)
				}

				// Row 2: Dual Launch Actions (Desktop Client + CLI + Wire/Disconnect)
				ui.Row(c).AlignSelf(ui.Stretch).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
					if cliInfo.Spec.SupportsDesktop {
						if cliInfo.DesktopFound {
							if primaryBtn(c, p, "ag-ldesk-"+item.AgentID, icPlay, "拉起客户端", false).Clicked() {
								a.launchAgentWithMode(item.AgentID, launcher.LaunchModeDesktop)
							}
						} else {
							if ghostBtn(c, p, "ag-ldesk-"+item.AgentID, icPlay, "拉起客户端", "需先安装客户端或点击「指定程序」绑定 .exe").Clicked() {
								a.launchAgentWithMode(item.AgentID, launcher.LaunchModeDesktop)
							}
						}
					}
					if cliInfo.Spec.SupportsCLI {
						if !cliInfo.Spec.SupportsDesktop || !cliInfo.DesktopFound {
							if primaryBtn(c, p, "ag-lcli-"+item.AgentID, icTerminal, "拉起 CLI", false).Clicked() {
								a.launchAgentWithMode(item.AgentID, launcher.LaunchModeCLI)
							}
						} else {
							if ghostBtn(c, p, "ag-lcli-"+item.AgentID, icTerminal, "拉起 CLI", "在 Windows Terminal 启动命令行版本").Clicked() {
								a.launchAgentWithMode(item.AgentID, launcher.LaunchModeCLI)
							}
						}
					}
					ui.Spacer(c)
					if item.Wired || item.HasBackup {
						if softDangerBtn(c, p, "ag-unwire-"+item.AgentID, icBack, "恢复原配置", false).Clicked() {
							a.disconnectAgent(item.AgentID)
						}
					} else {
						if ghostBtn(c, p, "ag-wire-"+item.AgentID, icCheck, "仅托管", "备份原配置并写入分组模型，不启动窗口").Clicked() {
							a.wireAgent(item.AgentID)
						}
					}
				})
			})
		}
	})

	// Section 2 (A3): Compliant Official Multi-Profile Isolation Launcher (Antigravity / Codex / Cursor)
	a.viewOfficialClientProfilesSection(c, p)

	sectionHeading(c, p, "通用环境变量与 SDK 接入", "适用于 Cursor、Cline、Roo Code 或自定义脚本直接对接本机微内核网关", nil)
	anthropicEnv := fmt.Sprintf("ANTHROPIC_BASE_URL=http://%s\nANTHROPIC_AUTH_TOKEN=mtsec-local-link", a.snap.ListenAddr)
	openaiEnv := fmt.Sprintf("OPENAI_BASE_URL=http://%s/v1\nOPENAI_API_KEY=mtsec-local-link", a.snap.ListenAddr)
	ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(14).Children(func() {
		a.codeCopyCard(c, p, "Anthropic 协议（Claude Code / SDK）", anthropicEnv)
		a.codeCopyCard(c, p, "OpenAI 协议（Codex / Cursor / SDK）", openaiEnv)
	})
}

func (a *linkApp) codeCopyCard(c *ui.Context, p palette, title, snippet string) {
	elevatedCard(c, p, "env-"+title, 14, 16, func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.ink).Grow(1)
			if ghostBtn(c, p, "cp-"+title, icCopy, "复制", "").Clicked() {
				mygo.Clipboard.WriteText(snippet)
				c.Toast("已复制到剪贴板")
			}
		})
		codeBg := p.wellBg
		codeInk := p.inkSub
		if p.dark {
			codeBg = ui.Hex("#0d0f15")
			codeInk = p.accentInk
		}
		ui.Column(c).AlignSelf(ui.Stretch).Padding(11, 13).Radius(10).
			Background(codeBg).Border(1, p.wellBorder).Children(func() {
			ui.Text(c, snippet).Font("monospace").FontSize(11).LineHeight(1.5).TextColor(codeInk)
		})
	})
}

// --- Page: P2P Shared Edge Node & Privacy Shield ---

func (a *linkApp) viewSharingAndMasking(c *ui.Context, p palette) {
	sectionHeading(c, p, "P2P 算力共享节点（挂机赚收益）", "通过 WSS 反向加密隧道分享本机已签名算力，上游密钥 100% 留存本机永不外泄", nil)

	elevatedCard(c, p, "share-cockpit", 18, 20, func() {
		statusTitle := "共享节点待机中"
		statusDesc := "启动后自动与 OwlayAI 云端建立加密反向隧道并按分成比例结算收益"
		dotCol := p.inkMuted
		if a.sharing.Running {
			statusTitle = "P2P 共享节点在线 · 正在承接算力分发"
			statusDesc = "已通过 Ed25519 签名验证，实时按请求自动计费结算"
			dotCol = p.emerald
			if a.sharing.Draining {
				statusTitle = "正在优雅排空 (DRAIN)..."
				statusDesc = "不再接收新请求，等待在途流式响应安全结束"
				dotCol = p.amber
			}
		}

		ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Children(func() {
			statusDot(c, "sh-beacon", dotCol, a.sharing.Running)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, statusTitle).FontSize(14.5).FontWeight(600).TextColor(p.ink)
				ui.Text(c, statusDesc).FontSize(11.5).TextColor(p.inkMuted)
				if a.sharing.LastError != "" {
					ui.Text(c, "连接提示："+a.sharing.LastError).FontSize(11).TextColor(p.roseInk)
				}
			})
			if a.sharing.Running {
				if softDangerBtn(c, p, "btn-share-stop", icPower, "优雅停止 (DRAIN)", a.busy).Clicked() {
					a.stopSharingAsync()
				}
			} else {
				if primaryBtn(c, p, "btn-share-start", icShare, "启动共享赚收益", a.busy || a.snap.EnterpriseLock).Clicked() {
					a.startSharingAsync()
				}
			}
		})

		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

		nodeID := a.sharing.NodeID
		if nodeID == "" {
			nodeID = "首次启动自动签发"
		}
		ui.Grid(c).AlignSelf(ui.Stretch).Columns(3).Gap(10).Children(func() {
			a.miniMetric(c, p, "节点标识 (Node ID)", nodeID)
			a.miniMetric(c, p, "累计承接请求", fmt.Sprintf("%d 次", a.sharing.ServedRequests))
			a.miniMetric(c, p, "当前在途并发流", fmt.Sprintf("%d 路", a.sharing.ActiveStreams))
		})

		ui.Grid(c).AlignSelf(ui.Stretch).Columns(3).Gap(12).Children(func() {
			a.labeledInput(c, p, "sh-conc", "最大并发流数", &a.shareMaxConc, "2", false, nil)
			a.labeledInput(c, p, "sh-cap", "每小时 Token 上限", &a.shareTokenCap, "500000", false, nil)
			a.labeledInput(c, p, "sh-pace", "护号节流间隔 (ms)", &a.sharePaceMs, "500", false, nil)
		})
		ui.Text(c, "硬安全约束：仅允许已启用且通过云端 Ed25519 验签的供应商参与共享；本地未签名调试插件将被自动拦截。").
			FontSize(11.5).TextColor(p.inkMuted)
	})

	sectionHeading(c, p, "全局双向隐私脱敏防火墙", "发往上游前自动替换敏感凭证为占位符，流式响应返回时在本地毫秒级无损还原", nil)
	elevatedCard(c, p, "masking-card", 18, 20, func() {
		maskOn := a.snap.MaskingEnabled
		ui.Row(c).AlignSelf(ui.Stretch).Gap(14).AlignItems(ui.Center).Children(func() {
			iconTile(c, "mk-ic", icShield, 38, p.neutralTile, p.inkSub)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "双向隐私脱敏引擎 (Secret Masking)").FontSize(13.5).FontWeight(600).TextColor(p.ink)
					if maskOn {
						pill(c, "mk-on", "保护中", p.emeraldBg, p.emeraldInk)
					} else {
						pill(c, "mk-off", "未开启", p.wellBg, p.inkMuted)
					}
				})
				sub := "自动识别并保护内置 6 类凭证 + 下方自定义敏感词库"
				if a.snap.EnterpriseLock {
					sub = "企业合规锁已强制要求开启全局脱敏，不可关闭"
				}
				ui.Text(c, sub).FontSize(11.5).TextColor(p.inkMuted)
			})
			if ui.Switch(c.Key("sw-mask-main"), &maskOn).Disabled(a.snap.EnterpriseLock).Label("隐私脱敏开关").Changed() {
				a.setMaskingEnabled(maskOn)
			}
		})

		ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "内置识别规则：").FontSize(11).TextColor(p.inkMuted)
			for _, tag := range []string{"API Key / Bearer", "JWT Token", "PEM 私钥", "手机号码", "电子邮箱", "内网 IP / 域名"} {
				pill(c, "bt-"+tag, tag, p.wellBg, p.inkSub)
			}
		})

		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

		ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.TextInput(c.Key("in-mask-word"), &a.newMaskWord).
				Placeholder("添加自定义敏感词（公司代号、内网主机名、项目密级词）后按回车").Grow(1).Submitted() {
				a.addMaskingWord()
			}
			if primaryBtn(c, p, "btn-add-mask-word", icPlus, "添加敏感词", false).Clicked() {
				a.addMaskingWord()
			}
		})

		if len(a.snap.MaskingWords) > 0 {
			ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(7).Children(func() {
				for _, w := range a.snap.MaskingWords {
					word := w
					ui.Row(c.Key("mw-"+word)).Padding(4, 10).Gap(6).Radius(999).AlignItems(ui.Center).
						Background(p.amberBg).Border(1, ui.RGBA(234, 179, 84, 0.25)).Children(func() {
						ui.Text(c, word).FontSize(11.5).FontWeight(500).TextColor(p.amberInk)
						rm := ui.Row(c.Key("rm-mw-"+word)).Padding(0, 3).Cursor(ui.CursorPointer)
						rm.Children(func() {
							ui.Text(c, "×").FontSize(13).FontWeight(700).TextColor(p.roseInk)
						})
						if rm.Clicked() {
							a.removeMaskingWord(word)
						}
					})
				}
			})
		}
	})
}

func (a *linkApp) miniMetric(c *ui.Context, p palette, label, val string) {
	ui.Column(c.Key("mm-"+label)).Padding(10, 12).Gap(3).Radius(10).
		Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(p.inkMuted)
		ui.Text(c, val).Font("monospace").FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine()
	})
}

// viewModelPickerModal renders a clean searchable, provider-grouped model picker modeled directly
// after OpenCode's grouped dropdown (search bar -> group headers -> model name + "免费" badge -> manage models).
func (a *linkApp) viewModelPickerModal(c *ui.Context, p palette) {
	ui.Modal(c, &a.modelPickerOpen, func() {
		q := strings.ToLower(strings.TrimSpace(a.modelPickerQuery))
		curSelected := a.agentModelDraft[a.modelPickerAgentID]

		ui.Column(c).Width(470).Gap(10).Children(func() {
			// 1. Search Box Header
			ui.TextInput(c.Key("mp-search-model"), &a.modelPickerQuery).
				Placeholder("🔍 搜索模型名称、ID 或供应商分组（如 WorkBuddy / DeepSeek / GLM）...").
				AlignSelf(ui.Stretch)

			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

			// 2. Scrollable Grouped Model List
			ui.Scroll(c).AlignSelf(ui.Stretch).Height(340).Gap(10).Children(func() {
				matchedGroups := 0
				for _, grp := range a.modelGroups {
					var matched []seams.AgentModelEntry
					for _, m := range grp.Models {
						if q == "" ||
							strings.Contains(strings.ToLower(m.Name), q) ||
							strings.Contains(strings.ToLower(m.ID), q) ||
							strings.Contains(strings.ToLower(grp.Name), q) {
							matched = append(matched, m)
						}
					}
					if len(matched) == 0 {
						continue
					}
					matchedGroups++

					ui.Column(c.Key("mpg-"+grp.ID)).AlignSelf(ui.Stretch).Gap(3).Children(func() {
						// Muted Provider Group Header (matching screenshot's "OpenCode" group header)
						ui.Row(c).AlignSelf(ui.Stretch).Padding(4, 8, 2, 8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, grp.Name).FontSize(11.5).FontWeight(600).TextColor(p.inkMuted).Grow(1).SingleLine()
							ui.Textf(c, "%d 个模型", len(matched)).Font("monospace").FontSize(10.5).TextColor(p.inkMuted).SingleLine()
						})

						for _, m := range matched {
							entry := m
							sel := entry.ID == curSelected
							row := ui.Row(c.Key("mpm-"+grp.ID+"-"+entry.ID)).AlignSelf(ui.Stretch).
								Padding(8, 10).Gap(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							if sel {
								row.Background(p.accentBg).Border(1, p.accent)
							} else if row.Hovered() {
								row.Background(p.hoverBg)
							}
							row.Children(func() {
								col, w := p.ink, 500
								if sel {
									col, w = p.accentInk, 600
								}
								ui.Text(c, entry.Name).FontSize(13).FontWeight(w).TextColor(col).SingleLine()
								if entry.Free {
									ui.Row(c).Padding(2, 6).Radius(5).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
										ui.Text(c, "免费").FontSize(10.5).FontWeight(500).TextColor(p.inkSub).SingleLine()
									})
								}
								ui.Spacer(c)
								ui.Text(c, entry.ID).Font("monospace").FontSize(10.5).TextColor(p.inkMuted).SingleLine()
								if sel {
									ui.Icon(c, icCheck).Size(13, 13).TextColor(p.accentInk)
								}
							})
							if row.Clicked() {
								a.selectModelForAgent(a.modelPickerAgentID, entry.ID)
							}
						}
					})
				}

				if matchedGroups == 0 {
					ui.Column(c).AlignSelf(ui.Stretch).Padding(36, 16).Center().Gap(8).Children(func() {
						if len(a.modelGroups) == 0 {
							ui.Text(c, "尚未发现已登录的可用模型").FontSize(13.5).FontWeight(600).TextColor(p.ink)
							ui.Text(c, "请先在「账号额度池」登录 Magpie 插件订阅账号（如 WorkBuddy）或 OwlayAI 云端账号，模型将自动按供应商分组呈现。").
								FontSize(11.5).TextColor(p.inkMuted)
						} else {
							ui.Text(c, "未找到匹配的模型").FontSize(13).FontWeight(600).TextColor(p.ink)
							ui.Text(c, "可在下方直接输入自定义模型 ID，或清空搜索关键词").FontSize(11.5).TextColor(p.inkMuted)
						}
					})
				}
			})

			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

			// 3. Custom Model Input + Footer ("⚙ 管理模型" matching screenshot!)
			ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.TextInput(c.Key("mp-custom-id"), &a.modelPickerCustom).
					Placeholder("或手动输入模型 ID 后回车...").Grow(1).Submitted() {
					a.selectModelForAgent(a.modelPickerAgentID, a.modelPickerCustom)
				}
				if ghostBtn(c, p, "mp-use-custom", icCheck, "使用", "").Clicked() {
					a.selectModelForAgent(a.modelPickerAgentID, a.modelPickerCustom)
				}
			})

			ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Children(func() {
				manage := ui.Row(c.Key("mp-manage-models")).Padding(6, 8).Gap(6).Radius(8).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if manage.Hovered() {
					manage.Background(p.hoverBg)
				}
				manage.Children(func() {
					ui.Icon(c, icSettings).Size(13, 13).TextColor(p.inkSub)
					ui.Text(c, "管理模型与账号").FontSize(12).FontWeight(500).TextColor(p.inkSub).SingleLine()
				})
				if manage.Clicked() {
					a.modelPickerOpen = false
					a.nav = "models"
				}
				ui.Spacer(c)
				if ghostBtn(c, p, "mp-close", nil, "关闭", "").Clicked() {
					a.modelPickerOpen = false
				}
			})
		})
	})
}

// viewOfficialClientProfilesSection implements Studio v5 A3: strictly compliant official multi-profile isolation
// using CODEX_HOME (Codex) and Electron --user-data-dir (Antigravity / Cursor).
func (a *linkApp) viewOfficialClientProfilesSection(c *ui.Context, p palette) {
	sectionHeading(c, p, "原生客户端多账号隔离启动（官方标准 Profile）",
		"适用于 Google Antigravity / OpenAI Codex / Cursor 等使用官方独立账号的客户端；通过官方 CODEX_HOME 与 --user-data-dir 目录隔离，互不串号且不触碰系统密钥链",
		func() {
			if primaryBtn(c, p, "btn-new-cprof", icPlus, "新建隔离账号配置", false).Clicked() {
				a.addProfileOpen = true
			}
		})

	// Detected official clients status ribbon
	elevatedCard(c, p, "cprof-detect-bar", 12, 16, func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			for _, spec := range []struct {
				id, label, mechanism string
			}{
				{"antigravity", "Antigravity (Google 账号)", "--user-data-dir"},
				{"codex", "Codex (OpenAI 账号)", "CODEX_HOME"},
				{"cursor", "Cursor 桌面版", "--user-data-dir"},
			} {
				exe := a.officialClientExe[spec.id]
				if exe != "" {
					pill(c, "cpdet-"+spec.id, "● "+spec.label+" · "+spec.mechanism, p.emeraldBg, p.emeraldInk)
				} else {
					pill(c, "cpdet-"+spec.id, "○ "+spec.label+" (未检测到)", p.wellBg, p.inkMuted)
				}
			}
			ui.Spacer(c)
			pill(c, "cp-safe", "合规零侵入隔离", p.accentBg, p.accentInk)
		})
	})

	if len(a.snap.ClientProfiles) == 0 {
		elevatedCard(c, p, "cprof-empty", 22, 20, func() {
			ui.Row(c).AlignSelf(ui.Stretch).Gap(14).AlignItems(ui.Center).Wrap().Children(func() {
				iconTile(c, "cpe-ic", icUsers, 38, p.neutralTile, p.inkSub)
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "尚未创建原生客户端隔离账号配置").FontSize(13).FontWeight(600).TextColor(p.ink)
					ui.Text(c, "例如为你的 2 个 Google Pro 账号分别创建「Antigravity 主号」与「Antigravity 备用号」，点击「独立启动」后各自官方登录，一个额度用完随时一键切换启动另一个。").
						FontSize(11.5).TextColor(p.inkMuted)
				})
				if primaryBtn(c, p, "cpe-add", icPlus, "创建第一个隔离配置", false).Clicked() {
					a.addProfileOpen = true
				}
			})
		})
		return
	}

	ui.Grid(c).AlignSelf(ui.Stretch).Columns(2).Gap(12).Children(func() {
		for _, prof := range a.snap.ClientProfiles {
			item := prof
			mono, fromC, toC, mech := clientProfileBrand(item.ClientType)
			inited := launcher.IsProfileInitialized(item.ClientType, item.DirPath)
			elevatedCard(c, p, "cprof-"+item.ID, 14, 16, func() {
				ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
					monogramTile(c, "cpm-"+item.ID, mono, fromC, toC)
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, item.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink)
							pill(c, "cpmec-"+item.ID, mech, p.wellBg, p.inkSub)
							if inited {
								pill(c, "cpini-"+item.ID, "已初始化登录态", p.emeraldBg, p.emeraldInk)
							} else {
								pill(c, "cpini-"+item.ID, "待首次官方登录", p.amberBg, p.amberInk)
							}
						})
						sub := item.DirPath
						if item.Note != "" {
							sub = item.Note + "  ·  " + item.DirPath
						}
						ui.Text(c, sub).Font("monospace").FontSize(10.5).TextColor(p.inkMuted).SingleLine()
					})
				})
				ui.Row(c).AlignSelf(ui.Stretch).Gap(7).AlignItems(ui.Center).Children(func() {
					if !item.LastUsedAt.IsZero() {
						ui.Text(c, "上次启动："+formatRelativeAgo(item.LastUsedAt)).FontSize(11).TextColor(p.inkMuted)
					}
					ui.Spacer(c)
					if ghostBtn(c, p, "cpdir-"+item.ID, icFolder, "目录", item.DirPath).Clicked() {
						_ = mygo.Shell.OpenPath(item.DirPath)
					}
					if primaryBtn(c, p, "cprun-"+item.ID, icPlay, "独立启动", false).Clicked() {
						a.launchClientProfile(item)
					}
					if softDangerBtn(c, p, "cpdel-"+item.ID, icTrash, "", false).Clicked() {
						a.deleteClientProfile(item.ID)
					}
				})
			})
		}
	})
}

func clientProfileBrand(clientType string) (string, ui.Color, ui.Color, string) {
	switch clientType {
	case "antigravity":
		return "AG", ui.Hex("#c99d58"), ui.Hex("#966e32"), "Antigravity · --user-data-dir"
	case "codex":
		return "CX", ui.Hex("#334155"), ui.Hex("#1e293b"), "Codex · CODEX_HOME"
	case "cursor":
		return "CR", ui.Hex("#0ea5e9"), ui.Hex("#0369a1"), "Cursor · --user-data-dir"
	default:
		return "PR", ui.Hex("#475569"), ui.Hex("#334155"), clientType
	}
}

func (a *linkApp) viewAddClientProfileModal(c *ui.Context, p palette) {
	ui.Modal(c, &a.addProfileOpen, func() {
		ui.Column(c).Width(470).Gap(14).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "新建原生客户端多账号隔离配置").FontSize(16).FontWeight(700).TextColor(p.ink)
				ui.Text(c, "使用官方标准目录隔离参数（--user-data-dir / CODEX_HOME），各配置独立登录互不影响。").
					FontSize(12).TextColor(p.inkMuted)
			})

			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "目标原生客户端").FontSize(11.5).FontWeight(600).TextColor(p.inkSub)
				ui.Row(c).AlignSelf(ui.Stretch).Gap(6).Children(func() {
					for _, opt := range []struct{ id, label string }{
						{"antigravity", "Antigravity (Google)"},
						{"codex", "Codex (CODEX_HOME)"},
						{"cursor", "Cursor 桌面版"},
					} {
						item := opt
						sel := a.newProfileClient == item.id
						chip := ui.Row(c.Key("npc-"+item.id)).Grow(1).Padding(7, 10).Radius(8).Center().Cursor(ui.CursorPointer)
						if sel {
							chip.Background(p.accentBg).Border(1.2, p.accent)
						} else {
							chip.Background(p.wellBg).Border(1, p.wellBorder)
						}
						chip.Children(func() {
							col, w := p.inkSub, 500
							if sel {
								col, w = p.accentInk, 600
							}
							ui.Text(c, item.label).FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
						})
						if chip.Clicked() {
							a.newProfileClient = item.id
						}
					}
				})
			})

			a.labeledInput(c, p, "np-name", "账号配置名称 *", &a.newProfileName, "例如：Google Pro 主力号 / Pro 备用号 #2", false, a.createClientProfile)
			a.labeledInput(c, p, "np-note", "备注说明（选填）", &a.newProfileNote, "例如：主号额度用完后切换此号", false, a.createClientProfile)

			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ghostBtn(c, p, "np-cancel", nil, "取消", "").Clicked() {
					a.addProfileOpen = false
				}
				if primaryBtn(c, p, "np-create", icCheck, "创建隔离配置", false).Clicked() {
					a.createClientProfile()
				}
			})
		})
	})
}
