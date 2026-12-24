package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mtsec/kernel/seams"
	"mtsec/link/internal/daemon"
	"mtsec/link/internal/store"
)

// viewPluginDetail renders the full Magpie-style Per-Plugin Governance & Model Settings panel
// (matching WorkBuddy settings: multi-window account quota bars, "+ 添加账号" / "+ 从文件导入账号...",
// filterable family-grouped model checkboxes, image/video/STT/TTS modality buckets, manual add/refresh/test,
// "只通过路由分组使用", and dynamic native Magpie plugin option switches).
func (a *linkApp) viewPluginDetail(c *ui.Context, p palette) {
	var pl *seams.PluginManifest
	for i := range a.snap.InstalledPlugins {
		if a.snap.InstalledPlugins[i].ID == a.pluginDetailID {
			cp := a.snap.InstalledPlugins[i]
			pl = &cp
			break
		}
	}
	if pl == nil {
		elevatedCard(c, p, "pd-notfound", 28, 24, func() {
			ui.Column(c).AlignSelf(ui.Stretch).Center().Gap(10).Children(func() {
				ui.Text(c, "未找到该已安装插件").FontSize(14).FontWeight(600).TextColor(p.ink)
				if primaryBtn(c, p, "pd-back-empty", icBack, "返回插件库", false).Clicked() {
					a.closePluginDetail()
				}
			})
		})
		return
	}

	mono, fromC, toC := pluginBrand(pl.Name, pl.Package)
	var pluginAccounts []store.AccountSlot
	for _, acc := range a.snap.Accounts {
		if acc.PluginID == pl.ID {
			pluginAccounts = append(pluginAccounts, acc)
		}
	}

	// Collect all discoverable models for this plugin and split by modality
	allCandidates := a.daemon.DiscoverablePluginModels(pl.ID, a.pluginDetailInspect)
	for _, cm := range a.pluginDetailDraft.CustomModels {
		if cm != "" && !slices.Contains(allCandidates, cm) {
			allCandidates = append(allCandidates, cm)
		}
	}
	freeProvider := strings.Contains(strings.ToLower(pl.Package+" "+pl.Name), "free")
	selectedMap := a.pluginDetailSelectedMap(allCandidates)

	// 1. Top Plugin Header Bar (← 返回 | Icon + Name + Link | Enable Switch + 保存并同步)
	elevatedCard(c, p, "pd-header", 14, 18, func() {
		ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			if ghostBtn(c, p, "pd-back", icBack, "返回", "返回上一页").Clicked() {
				a.closePluginDetail()
			}
			monogramTile(c, "pd-mono-"+pl.ID, mono, fromC, toC)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, pl.Name).FontSize(16).FontWeight(700).TextColor(p.ink)
					if pl.Version != "" {
						pill(c, "pd-ver", "v"+strings.TrimPrefix(pl.Version, "v"), p.wellBg, p.inkSub)
					}
					if a.pluginDetailDraft.Enabled {
						pill(c, "pd-st-on", "已启用", p.emeraldBg, p.emeraldInk)
					} else {
						pill(c, "pd-st-off", "已停用", p.wellBg, p.inkMuted)
					}
					if a.pluginDetailDirty {
						pill(c, "pd-dirty", "有未保存更改", p.amberBg, p.amberInk)
					}
				})
				meta := pl.Package
				if meta == "" {
					meta = pl.ID
				}
				if pl.DefaultBaseURL != "" {
					meta += "  ·  " + pl.DefaultBaseURL
				}
				ui.Text(c, meta).Font("monospace").FontSize(11).TextColor(p.inkMuted).SingleLine()
			})

			en := a.pluginDetailDraft.Enabled
			if ui.Switch(c.Key("pd-sw-enable"), &en).Label("启用插件").Changed() {
				a.pluginDetailDraft.Enabled = en
				a.pluginDetailDirty = true
			}
			if primaryBtn(c, p, "pd-save-top", icCheck, "保存并同步", a.busy).Clicked() {
				a.savePluginDetail()
			}
		})
	})

	// 2. Section: 账号 (Accounts with Multi-Window Quota Bars + "+ 添加另一个账号" + "+ 从文件导入账号...")
	a.pluginFormSection(c, p, "pd-sec-accounts", "账号", func() {
		ui.Column(c).AlignSelf(ui.Stretch).Gap(0).Radius(12).Clip().
			Background(p.cardBg).Border(1, p.cardBorder).Shadow(0, 2, 10, 0, p.cardShadow).Children(func() {
			if len(pluginAccounts) == 0 {
				ui.Row(c).AlignSelf(ui.Stretch).Padding(14, 16).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "尚未为 "+pl.Name+" 登录任何账号，请点击下方添加账号或从文件导入凭证。").
						FontSize(12).TextColor(p.inkMuted).Grow(1)
				})
			} else {
				for i, acc := range pluginAccounts {
					item := acc
					isPrimary := item.ID == a.snap.AutoSwitch.ActiveAccountID
					if i > 0 {
						ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
					}
					ui.Column(c.Key("pd-acc-"+item.ID)).AlignSelf(ui.Stretch).Padding(13, 16).Gap(9).Children(func() {
						ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							// Check circle badge
							dotBg := p.wellBg
							dotFg := p.inkMuted
							if item.Enabled {
								dotBg = p.emeraldBg
								dotFg = p.emeraldInk
							}
							ui.Row(c).Size(20, 20).Radius(10).Center().Background(dotBg).Children(func() {
								ui.Icon(c, icCheck).Size(11, 11).TextColor(dotFg)
							})
							ui.Text(c, item.Label).FontSize(13).FontWeight(600).TextColor(p.ink)
							planTxt := item.PlanLabel
							if planTxt == "" {
								planTxt = item.Tier
							}
							if planTxt != "" {
								pill(c, "pd-plan-"+item.ID, planTxt, p.wellBg, p.inkSub)
							}
							refBtn := ui.Row(c.Key("pd-aref-"+item.ID)).Size(24, 24).Radius(6).Center().
								Cursor(ui.CursorPointer).Tooltip("刷新该账号实时额度")
							if refBtn.Hovered() {
								refBtn.Background(p.hoverBg)
							}
							refBtn.Children(func() { ui.Icon(c, icRefresh).Size(12, 12).TextColor(p.inkMuted) })
							if refBtn.Clicked() {
								a.refreshAllAccountsAsync()
							}

							ui.Spacer(c)

							if isPrimary {
								pill(c, "pd-inuse-"+item.ID, "使用中", p.accentBg, p.accentInk)
							} else if item.Enabled {
								if ghostBtn(c, p, "pd-setpri-"+item.ID, nil, "设为主力", "").Clicked() {
									a.setPrimaryAccount(item.ID)
								}
							}
							if item.PluginPackage != "" && !strings.HasPrefix(item.PluginPackage, "magpie-builtin/") {
								if ghostBtn(c, p, "pd-chk-"+item.ID, icSparkles, "签到", "每日签到").Clicked() {
									a.checkinAccountAsync(item.ID)
								}
							}
							accEn := item.Enabled
							if ui.Switch(c.Key("pd-asw-"+item.ID), &accEn).Label("启用账号").Changed() {
								a.toggleAccountEnabled(item.ID, accEn)
							}
							if softDangerBtn(c, p, "pd-adel-"+item.ID, icTrash, "", false).Clicked() {
								a.deleteAccount(item.ID)
							}
						})

						// Multi-Window Quota Bars (matching WorkBuddy: 积分 / 额外积分 / 积分合计)
						if len(item.QuotaWindows) > 0 {
							ui.Column(c).AlignSelf(ui.Stretch).Padding(0, 0, 0, 28).Gap(6).Children(func() {
								for wi, win := range item.QuotaWindows {
									w := win
									ratio := w.UsedPct / 100.0
									tone := "gold"
									if w.UsedPct >= 85 {
										tone = "coral"
									} else if wi == 1 {
										tone = "emerald"
									}
									ui.Row(c.Key(fmt.Sprintf("pd-qw-%s-%d", item.ID, wi))).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Children(func() {
										ui.Text(c, w.Label).FontSize(11.5).TextColor(p.inkMuted).Width(64).SingleLine()
										ui.Box(c).Width(120).Children(func() {
											quotaBar(c, p, fmt.Sprintf("pd-qwb-%s-%d", item.ID, wi), ratio, 5, tone)
										})
										detail := formatQuotaWindowDetail(w)
										ui.Text(c, detail).Font("monospace").FontSize(11).FontWeight(500).TextColor(p.inkSub).SingleLine()
										if w.ResetText != "" {
											ui.Text(c, w.ResetText).FontSize(11).TextColor(p.inkMuted).SingleLine()
										}
									})
								}
							})
						} else {
							ui.Column(c).AlignSelf(ui.Stretch).Padding(0, 0, 0, 28).Gap(5).Children(func() {
								quotaBar(c, p, "pd-qb-"+item.ID, item.QuotaRatio, 5, "gold")
								ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
									ui.Textf(c, "剩余 %s / %s token (%.1f%%)",
										formatTokCompact(item.QuotaRemainingTokens),
										formatTokCompact(item.QuotaTotalTokens),
										item.QuotaRatio*100).Font("monospace").FontSize(11).TextColor(p.inkSub)
									if item.QuotaDetail != "" {
										ui.Text(c, "·  "+item.QuotaDetail).FontSize(11).TextColor(p.emeraldInk).SingleLine()
									}
								})
							})
						}
					})
				}
			}

			// Row: "+ 添加另一个 <Plugin> 账号"
			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
			addRow := ui.Row(c.Key("pd-add-acct")).AlignSelf(ui.Stretch).Padding(11, 16).Gap(9).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if addRow.Hovered() {
				addRow.Background(p.hoverBg)
			}
			addRow.Children(func() {
				ui.Icon(c, icPlus).Size(14, 14).TextColor(p.inkMuted)
				ui.Text(c, "添加另一个 "+pl.Name+" 账号").FontSize(12.5).FontWeight(500).TextColor(p.inkSub)
			})
			if addRow.Clicked() {
				a.openPluginAccountLoginWithInspect(pl.ID, a.pluginDetailInspect)
			}

			// Row: "+ 从文件导入账号..."
			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
			impRow := ui.Row(c.Key("pd-import-acct")).AlignSelf(ui.Stretch).Padding(11, 16).Gap(9).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if impRow.Hovered() {
				impRow.Background(p.hoverBg)
			}
			impRow.Children(func() {
				ui.Icon(c, icUpload).Size(14, 14).TextColor(p.inkMuted)
				ui.Text(c, "从文件导入账号...").FontSize(12.5).FontWeight(500).TextColor(p.inkSub)
			})
			if impRow.Clicked() {
				a.importPluginAccountFileAsync(pl.ID)
			}
		})
	})

	// 3. Section: 运行方式
	a.pluginFormSection(c, p, "pd-sec-runtime", "运行方式", func() {
		modeTxt := "社区 " + pl.Name + " 插件，沿用你在这里登录的账号。"
		if strings.HasPrefix(pl.Package, "magpie-builtin/") || pl.Package == "" {
			modeTxt = "内置官方直连插件，沿用你在这里配置的 API 凭证，直连上游端点。"
		}
		ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, modeTxt).FontSize(12.5).TextColor(p.inkSub)
			if a.pluginDetailInspecting {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c).Label("解析中")
					ui.Text(c, "正在读取插件能力与选项...").FontSize(11.5).TextColor(p.accentInk)
				})
			} else if a.pluginDetailInspectErr != "" {
				ui.Text(c, "⚠ "+a.pluginDetailInspectErr).FontSize(11.5).TextColor(p.roseInk)
			}
		})
	})

	// Partition models into Chat vs Multimodal buckets
	var chatModels, imageModels, videoModels, sttModels, ttsModels []string
	for _, m := range allCandidates {
		switch daemon.ClassifyModelModality(m) {
		case daemon.ModalityImage:
			imageModels = append(imageModels, m)
		case daemon.ModalityVideo:
			videoModels = append(videoModels, m)
		case daemon.ModalitySTT:
			sttModels = append(sttModels, m)
		case daemon.ModalityTTS:
			ttsModels = append(ttsModels, m)
		default:
			chatModels = append(chatModels, m)
		}
	}

	// 4. Section: 模型 (Chat Model Curation — Exact Magpie Filter Bar + Family Chips + Toolbar)
	a.pluginFormSection(c, p, "pd-sec-models", "模型", func() {
		elevatedCard(c, p, "pd-models-card", 16, 18, func() {
			// Filter segmented bar: 供应商列表 | 仅所选 | 每系最新 | 仅免费
			filterMode := a.pluginDetailDraft.ModelFilterMode
			if filterMode == "" {
				filterMode = "all"
			}
			ui.Row(c).AlignSelf(ui.Stretch).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Row(c).Padding(3).Gap(3).Radius(9).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					for _, fm := range []struct {
						id, label string
					}{
						{"all", "供应商列表"},
						{"selected", "仅所选"},
						{"latest", "每系最新"},
						{"free", "仅免费"},
					} {
						item := fm
						sel := filterMode == item.id
						seg := ui.Row(c.Key("pd-fm-"+item.id)).Padding(5, 11).Radius(7).Cursor(ui.CursorPointer)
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
							a.pluginDetailDraft.ModelFilterMode = item.id
						}
					}
				})

				ui.Spacer(c)

				selCount := 0
				for _, m := range chatModels {
					if selectedMap[m] {
						selCount++
					}
				}
				pill(c, "pd-chat-cnt", fmt.Sprintf("已勾选 %d / %d", selCount, len(chatModels)), p.accentBg, p.accentInk)
			})

			// 全选 / 全不选 row
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ghostBtn(c, p, "pd-chat-all", nil, "全选", "勾选全部对话模型").Clicked() {
					a.setPluginDetailModelsSelected(allCandidates, chatModels, true)
				}
				if ghostBtn(c, p, "pd-chat-none", nil, "全不选", "取消勾选全部对话模型").Clicked() {
					a.setPluginDetailModelsSelected(allCandidates, chatModels, false)
				}
				if daemonIsFreeOnly(a.pluginDetailDraft.Options) {
					pill(c, "pd-freeonly-hint", "已开启「仅免费模型」：付费模型请求将被拦截", p.emeraldBg, p.emeraldInk)
				}
			})

			// Group chat models by vendor family (DeepSeek, Claude, GPT, Gemini, GLM, Kimi, Qwen, 混元, 其他)
			famOrder, famMap := groupModelsByFamilyForDetail(chatModels)
			if len(chatModels) == 0 {
				ui.Text(c, "暂未发现对话模型，可点击下方「重新获取模型」或手动输入模型 ID 添加。").
					FontSize(12).TextColor(p.inkMuted)
			} else {
				for _, fam := range famOrder {
					models := famMap[fam.id]
					var visible []string
					for idx, m := range models {
						isSel := selectedMap[m]
						isFree := freeProvider || daemon.IsFreeModelID(m, pl.Name)
						switch filterMode {
						case "selected":
							if !isSel {
								continue
							}
						case "free":
							if !isFree {
								continue
							}
						case "latest":
							if idx >= 2 && !isSel {
								continue
							}
						}
						visible = append(visible, m)
					}
					if len(visible) == 0 {
						continue
					}

					expanded := a.pluginDetailExpandedFam[fam.id]
					collapseThreshold := 6
					shown := visible
					hiddenCount := 0
					if !expanded && len(visible) > collapseThreshold {
						shown = visible[:collapseThreshold]
						hiddenCount = len(visible) - collapseThreshold
					}

					ui.Column(c.Key("pd-fam-"+fam.id)).AlignSelf(ui.Stretch).Gap(6).Children(func() {
						ui.Text(c, fam.label).FontSize(11.5).FontWeight(600).TextColor(p.inkMuted)
						ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(7).AlignItems(ui.Center).Children(func() {
							for _, m := range shown {
								mID := m
								checked := selectedMap[mID]
								isFree := freeProvider || daemon.IsFreeModelID(mID, pl.Name)
								ctxLim := daemon.InferModelContextLimit(mID)
								a.modelToggleChip(c, p, "pd-mc-"+mID, mID, checked, isFree, ctxLim, func() {
									a.togglePluginDetailModel(allCandidates, mID)
								})
							}
							if hiddenCount > 0 {
								moreChip := ui.Row(c.Key("pd-more-"+fam.id)).Padding(5, 11).Radius(999).
									Background(p.wellBg).Border(1, p.wellBorder).Cursor(ui.CursorPointer)
								if moreChip.Hovered() {
									moreChip.Background(p.hoverBg)
								}
								moreChip.Children(func() {
									ui.Textf(c, "显示其余 %d 个", hiddenCount).FontSize(11.5).TextColor(p.inkSub).SingleLine()
								})
								if moreChip.Clicked() {
									a.pluginDetailExpandedFam[fam.id] = true
								}
							} else if expanded && len(visible) > collapseThreshold {
								lessChip := ui.Row(c.Key("pd-less-"+fam.id)).Padding(5, 11).Radius(999).
									Background(p.wellBg).Border(1, p.wellBorder).Cursor(ui.CursorPointer)
								lessChip.Children(func() {
									ui.Text(c, "收起").FontSize(11.5).TextColor(p.inkMuted).SingleLine()
								})
								if lessChip.Clicked() {
									a.pluginDetailExpandedFam[fam.id] = false
								}
							}
						})
					})
				}
			}

			ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)

			// Action Toolbar: [添加模型 ID...] [添加模型] [重新获取模型] [测试模型] + last updated time
			ui.Row(c).AlignSelf(ui.Stretch).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if ui.TextInput(c.Key("pd-add-model-in"), &a.pluginDetailNewModel).
					Placeholder("添加模型 ID...").Width(210).Submitted() {
					a.addCustomModelToPluginDetail(allCandidates)
				}
				if ghostBtn(c, p, "pd-add-model-btn", icPlus, "添加模型", "手动添加并勾选自定义模型 ID").Clicked() {
					a.addCustomModelToPluginDetail(allCandidates)
				}
				if ghostBtn(c, p, "pd-ref-models", icRefresh, "重新获取模型", "实时向插件拉取最新可用模型列表").Clicked() {
					a.refreshPluginDetailModelsAsync()
				}
				testTarget := a.firstSelectedChatModel(chatModels, selectedMap)
				if ghostBtn(c, p, "pd-test-model", icPlay, "测试模型", "发送最小探针请求验证模型连通性："+testTarget).Clicked() {
					a.testPluginModelAsync(pl.ID, testTarget)
				}
				ui.Spacer(c)
				if !a.pluginDetailDraft.LastModelsAt.IsZero() {
					ui.Text(c, "供应商列表 · "+formatRelativeAgo(a.pluginDetailDraft.LastModelsAt)).
						FontSize(11).TextColor(p.inkMuted).SingleLine()
				}
			})

			// Live Model Test Result Banner (if user clicked 测试模型)
			if a.pluginDetailTesting {
				ui.Row(c).AlignSelf(ui.Stretch).Padding(9, 12).Gap(8).Radius(9).AlignItems(ui.Center).
					Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
					ui.Spinner(c).Label("测试中")
					ui.Text(c, "正在通过本地网关验证模型连通性...").FontSize(11.5).TextColor(p.inkSub)
				})
			} else if a.pluginDetailTestRes != nil && a.pluginDetailTestRes.PluginID == pl.ID {
				tr := a.pluginDetailTestRes
				bg, fg := p.emeraldBg, p.emeraldInk
				msg := fmt.Sprintf("✓ %s 连通正常 · %dms · 回复：%s", tr.ModelID, tr.LatencyMs, tr.Snippet)
				if !tr.OK {
					bg, fg = p.roseBg, p.roseInk
					msg = fmt.Sprintf("✗ %s 测试失败 (%dms)：%s", tr.ModelID, tr.LatencyMs, tr.Error)
				}
				ui.Row(c).AlignSelf(ui.Stretch).Padding(9, 12).Gap(8).Radius(9).AlignItems(ui.Center).
					Background(bg).Children(func() {
					ui.Text(c, msg).FontSize(11.5).FontWeight(500).TextColor(fg).Grow(1)
				})
			}

			// Checkbox: 只通过路由分组使用
			ro := a.pluginDetailDraft.RoutingOnly
			ui.Column(c).Gap(3).Children(func() {
				if ui.Checkbox(c.Key("pd-routing-only"), &ro, "只通过路由分组使用").Changed() {
					a.pluginDetailDraft.RoutingOnly = ro
					a.pluginDetailDirty = true
				}
				ui.Text(c, "Agent 看到的是已勾选的模型；勾选「只通过路由分组使用」后不会直接出现在 OpenCode/Codex 的供应商分组里，仅由路由分组调度。").
					FontSize(11).TextColor(p.inkMuted)
			})
		})
	})

	// 5. Multimodal Sections (图像模型 / 视频模型 / 语音转文字 / 文字转语音 — matching WorkBuddy screenshot!)
	if len(imageModels) > 0 {
		a.pluginFormSection(c, p, "pd-sec-img", "图像模型", func() {
			ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(7).Children(func() {
				for _, m := range imageModels {
					mID := m
					a.modelToggleChip(c, p, "pd-img-"+mID, mID, selectedMap[mID], freeProvider || daemon.IsFreeModelID(mID, pl.Name), 0, func() {
						a.togglePluginDetailModel(allCandidates, mID)
					})
				}
			})
		})
	}
	if len(videoModels) > 0 {
		a.pluginFormSection(c, p, "pd-sec-vid", "视频模型", func() {
			ui.Column(c).AlignSelf(ui.Stretch).Gap(8).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					if ghostBtn(c, p, "pd-vid-all", nil, "全选", "").Clicked() {
						a.setPluginDetailModelsSelected(allCandidates, videoModels, true)
					}
					if ghostBtn(c, p, "pd-vid-none", nil, "全不选", "").Clicked() {
						a.setPluginDetailModelsSelected(allCandidates, videoModels, false)
					}
				})
				ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(7).Children(func() {
					for _, m := range videoModels {
						mID := m
						a.modelToggleChip(c, p, "pd-vid-"+mID, mID, selectedMap[mID], freeProvider || daemon.IsFreeModelID(mID, pl.Name), 0, func() {
							a.togglePluginDetailModel(allCandidates, mID)
						})
					}
				})
			})
		})
	}
	if len(sttModels) > 0 {
		a.pluginFormSection(c, p, "pd-sec-stt", "语音转文字", func() {
			ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(7).Children(func() {
				for _, m := range sttModels {
					mID := m
					a.modelToggleChip(c, p, "pd-stt-"+mID, mID, selectedMap[mID], false, 0, func() {
						a.togglePluginDetailModel(allCandidates, mID)
					})
				}
			})
		})
	}
	if len(ttsModels) > 0 {
		a.pluginFormSection(c, p, "pd-sec-tts", "文字转语音", func() {
			ui.Row(c).AlignSelf(ui.Stretch).Wrap().Gap(7).Children(func() {
				for _, m := range ttsModels {
					mID := m
					a.modelToggleChip(c, p, "pd-tts-"+mID, mID, selectedMap[mID], false, 0, func() {
						a.togglePluginDetailModel(allCandidates, mID)
					})
				}
			})
		})
	}

	// 6. Section: 插件选项 (Native Magpie Plugin Options — e.g. 仅免费模型 / 隐去 DeepSeek Harness 的名字 / 每日 token)
	opts := collectUniquePluginOptions(a.pluginDetailInspect)
	if len(opts) > 0 {
		a.pluginFormSection(c, p, "pd-sec-options", "插件选项", func() {
			elevatedCard(c, p, "pd-opts-card", 6, 18, func() {
				for idx, opt := range opts {
					o := opt
					if idx > 0 {
						ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
					}
					curVal := o.Default
					if a.pluginDetailDraft.Options != nil {
						if raw, exists := a.pluginDetailDraft.Options[o.Key]; exists {
							if bv, ok := raw.(bool); ok {
								curVal = bv
							}
						}
					}
					label := o.Label
					if label == "" {
						label = o.LabelEN
					}
					if label == "" {
						label = o.Key
					}
					desc := o.Description
					if desc == "" {
						desc = o.DescriptionEN
					}

					ui.Row(c.Key("pd-opt-"+o.Key)).AlignSelf(ui.Stretch).Padding(12, 0).Gap(16).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Gap(4).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(p.ink)
								if o.FiltersModels {
									pill(c, "pd-ofm-"+o.Key, "模型过滤", p.accentBg, p.accentInk)
								}
							})
							if desc != "" {
								ui.Text(c, desc).FontSize(11.5).LineHeight(1.45).TextColor(p.inkMuted)
							}
						})

						// Magpie-style [关闭 | 开启] segmented pill toggle
						ui.Row(c).Padding(3).Gap(2).Radius(8).Background(p.wellBg).Border(1, p.wellBorder).Children(func() {
							offBtn := ui.Row(c.Key("pd-opt-off-"+o.Key)).Padding(5, 12).Radius(6).Cursor(ui.CursorPointer)
							if !curVal {
								offBtn.Background(p.activeNav)
								if !p.dark {
									offBtn.Shadow(0, 1, 3, 0, p.cardShadow)
								}
							}
							offBtn.Children(func() {
								col, w := p.inkMuted, 500
								if !curVal {
									col, w = p.ink, 600
								}
								ui.Text(c, "关闭").FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
							})
							if offBtn.Clicked() && curVal {
								a.setPluginDetailOption(o.Key, false)
							}

							onBtn := ui.Row(c.Key("pd-opt-on-"+o.Key)).Padding(5, 12).Radius(6).Cursor(ui.CursorPointer)
							if curVal {
								onBtn.Background(p.accentBg).Border(1, p.accent)
							}
							onBtn.Children(func() {
								col, w := p.inkMuted, 500
								if curVal {
									col, w = p.accentInk, 600
								}
								ui.Text(c, "开启").FontSize(11.5).FontWeight(w).TextColor(col).SingleLine()
							})
							if onBtn.Clicked() && !curVal {
								a.setPluginDetailOption(o.Key, true)
							}
						})
					})
				}
			})
		})
	}

	// 7. Bottom Footer Bar (移除 | 关闭 | 保存)
	ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(p.hairline)
	ui.Row(c).AlignSelf(ui.Stretch).Padding(4, 0, 8, 0).Gap(10).AlignItems(ui.Center).Children(func() {
		if softDangerBtn(c, p, "pd-remove-btm", icTrash, "移除插件", false).Clicked() {
			id := pl.ID
			a.uninstallInstalledPlugin(id)
			a.closePluginDetail()
		}
		if pl.DefaultBaseURL != "" {
			if ghostBtn(c, p, "pd-copy-base", icCopy, "复制上游地址", pl.DefaultBaseURL).Clicked() {
				mygo.Clipboard.WriteText(pl.DefaultBaseURL)
				c.Toast("已复制上游地址：" + pl.DefaultBaseURL)
			}
		}
		ui.Spacer(c)
		if ghostBtn(c, p, "pd-close-btm", nil, "关闭", "").Clicked() {
			a.closePluginDetail()
		}
		if primaryBtn(c, p, "pd-save-btm", icCheck, "保存并同步到 Agent", a.busy).Clicked() {
			a.savePluginDetail()
		}
	})
}

// pluginFormSection renders Magpie's crisp 2-column form row (Left 86px label | Right flexible content).
func (a *linkApp) pluginFormSection(c *ui.Context, p palette, key, label string, content func()) {
	ui.Row(c.Key(key)).AlignSelf(ui.Stretch).Gap(16).AlignItems(ui.Start).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(p.inkSub).Width(82).Padding(8, 0, 0, 0).SingleLine()
		ui.Column(c).Grow(1).AlignItems(ui.Stretch).Gap(8).Children(content)
	})
}

// modelToggleChip renders a Magpie-style selectable model pill (✓ Model Name [免费] [200K]).
func (a *linkApp) modelToggleChip(c *ui.Context, p palette, key, modelID string, checked, isFree bool, ctxLim int, onClick func()) {
	chip := ui.Row(c.Key(key)).Padding(5, 11).Gap(6).Radius(999).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Tooltip("点击切换勾选状态 · 模型 ID：" + modelID)
	if checked {
		chip.Background(p.accentBg).Border(1.1, p.accent)
	} else {
		chip.Background(p.wellBg).Border(1, p.wellBorder)
		if chip.Hovered() {
			chip.Background(p.hoverBg)
		}
	}
	chip.Children(func() {
		if checked {
			ui.Text(c, "✓").FontSize(11).FontWeight(700).TextColor(p.accentInk).SingleLine()
		}
		col, w := p.inkSub, 500
		if checked {
			col, w = p.accentInk, 600
		}
		ui.Text(c, daemon.PrettifyModelName(modelID)).FontSize(12).FontWeight(w).TextColor(col).SingleLine()
		if isFree {
			ui.Row(c).Padding(1, 5).Radius(4).Background(p.emeraldBg).Children(func() {
				ui.Text(c, "免费").FontSize(10).FontWeight(600).TextColor(p.emeraldInk).SingleLine()
			})
		}
		if ctxLim >= 1_000_000 {
			ui.Row(c).Padding(1, 5).Radius(4).Background(p.wellBg).Children(func() {
				ui.Text(c, "1M").Font("monospace").FontSize(9.5).TextColor(p.inkMuted).SingleLine()
			})
		} else if ctxLim >= 200_000 {
			ui.Row(c).Padding(1, 5).Radius(4).Background(p.wellBg).Children(func() {
				ui.Text(c, fmt.Sprintf("%dK", ctxLim/1000)).Font("monospace").FontSize(9.5).TextColor(p.inkMuted).SingleLine()
			})
		}
	})
	if chip.Clicked() && onClick != nil {
		onClick()
	}
}

func (a *linkApp) pluginDetailSelectedMap(allCandidates []string) map[string]bool {
	m := make(map[string]bool, len(allCandidates))
	if !a.pluginDetailDraft.SelectionSaved {
		for _, id := range allCandidates {
			m[id] = true
		}
		return m
	}
	for _, id := range a.pluginDetailDraft.SelectedModels {
		m[strings.TrimSpace(id)] = true
	}
	return m
}

func (a *linkApp) togglePluginDetailModel(allCandidates []string, modelID string) {
	selMap := a.pluginDetailSelectedMap(allCandidates)
	selMap[modelID] = !selMap[modelID]
	a.commitSelectedMapToDraft(allCandidates, selMap)
}

func (a *linkApp) setPluginDetailModelsSelected(allCandidates, subset []string, checked bool) {
	selMap := a.pluginDetailSelectedMap(allCandidates)
	for _, m := range subset {
		selMap[m] = checked
	}
	a.commitSelectedMapToDraft(allCandidates, selMap)
}

func (a *linkApp) commitSelectedMapToDraft(allCandidates []string, selMap map[string]bool) {
	next := make([]string, 0, len(selMap))
	seen := map[string]bool{}
	for _, m := range allCandidates {
		if selMap[m] && !seen[m] {
			seen[m] = true
			next = append(next, m)
		}
	}
	for m, ok := range selMap {
		if ok && !seen[m] {
			seen[m] = true
			next = append(next, m)
		}
	}
	a.pluginDetailDraft.SelectionSaved = true
	a.pluginDetailDraft.SelectedModels = next
	a.pluginDetailDirty = true
}

func (a *linkApp) addCustomModelToPluginDetail(allCandidates []string) {
	id := strings.TrimSpace(a.pluginDetailNewModel)
	if id == "" {
		return
	}
	if !slices.Contains(a.pluginDetailDraft.CustomModels, id) {
		a.pluginDetailDraft.CustomModels = append(a.pluginDetailDraft.CustomModels, id)
	}
	allWithNew := append(slices.Clone(allCandidates), id)
	selMap := a.pluginDetailSelectedMap(allWithNew)
	selMap[id] = true
	a.commitSelectedMapToDraft(allWithNew, selMap)
	a.pluginDetailNewModel = ""
	a.notify("已添加并勾选自定义模型：" + id)
}

func (a *linkApp) setPluginDetailOption(key string, val bool) {
	if a.pluginDetailDraft.Options == nil {
		a.pluginDetailDraft.Options = map[string]any{}
	}
	a.pluginDetailDraft.Options[key] = val
	a.pluginDetailDirty = true
}

func (a *linkApp) firstSelectedChatModel(chatModels []string, selMap map[string]bool) string {
	for _, m := range chatModels {
		if selMap[m] {
			return m
		}
	}
	if len(chatModels) > 0 {
		return chatModels[0]
	}
	return ""
}

type famEntry struct {
	id    string
	label string
}

func groupModelsByFamilyForDetail(models []string) ([]famEntry, map[string][]string) {
	order := []famEntry{
		{"claude", "Claude"},
		{"openai", "GPT / Codex"},
		{"gemini", "Gemini"},
		{"deepseek", "DeepSeek"},
		{"glm", "智谱 GLM"},
		{"kimi", "Kimi"},
		{"qwen", "通义 Qwen"},
		{"minimax", "MiniMax"},
		{"hunyuan", "混元 Hunyuan"},
		{"grok", "Grok"},
		{"other", "其他"},
	}
	buckets := make(map[string][]string)
	for _, m := range models {
		fid, _ := daemon.InferModelFamily(m)
		buckets[fid] = append(buckets[fid], m)
	}
	var present []famEntry
	for _, f := range order {
		if len(buckets[f.id]) > 0 {
			present = append(present, f)
		}
	}
	return present, buckets
}

func collectUniquePluginOptions(insp *daemon.MagpieInspectResult) []daemon.MagpieOptionDef {
	if insp == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []daemon.MagpieOptionDef
	for _, pr := range insp.Providers {
		for _, o := range pr.Options {
			if o.Key == "" || seen[o.Key] {
				continue
			}
			seen[o.Key] = true
			out = append(out, o)
		}
	}
	return out
}

func daemonIsFreeOnly(opts map[string]any) bool {
	if opts == nil {
		return false
	}
	v, ok := opts["free_only"]
	if !ok {
		return false
	}
	b, _ := v.(bool)
	return b
}

func formatQuotaWindowDetail(w store.QuotaWindow) string {
	if w.Total > 0 {
		unit := w.Unit
		if unit != "" {
			unit = " " + unit
		}
		usedStr := formatFloatTrim(w.Used)
		totStr := formatFloatTrim(w.Total)
		return fmt.Sprintf("%s / %s%s · 已用 %.1f%%", usedStr, totStr, unit, w.UsedPct)
	}
	return fmt.Sprintf("已用 %.1f%%", w.UsedPct)
}

func formatFloatTrim(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.2f", v)
}

func formatRelativeAgo(t time.Time) string {
	d := time.Since(t)
	if d < time.Minute {
		return "刚刚"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	}
	return t.Local().Format("01-02 15:04")
}
