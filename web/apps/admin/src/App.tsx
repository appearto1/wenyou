import React, { useEffect, useState } from "react";
import {
  Activity,
  DollarSign,
  GitBranch,
  MessageSquare,
  Plus,
  RefreshCw,
  Search,
  Server,
  ShieldCheck,
  Sparkles,
  Store,
  TrendingUp,
  Users,
  Zap,
} from "lucide-react";
import { apiRequest, type PluginManifest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import { AppShell, type FeaturePlugin } from "@mtsec/shell";
import {
  Badge,
  Button,
  Card,
  Drawer,
  Input,
  Modal,
  OwlayLogo,
  OwlayTopologyAnimation,
  ProgressBar,
  Select,
  StatCard,
  Toast,
  formatMicroCredits,
  type ModalModelItem,
} from "@mtsec/ui";
import type {
  GatewaySettings,
  IntentConfig,
  KernelSnapshot,
  LibraryItem,
  MarketplaceItem,
  MarketplaceStats,
  MaskingAuditEntry,
  MaskingPolicy,
  MiddlewareRule,
  MountedProviderView,
  ProviderWorkbenchSummary,
  RoutingGroup,
  SearchProvider,
  SharerSplitPolicy,
  TrafficOverview,
  TrafficTrace,
} from "./types";
import { MarketplaceView, PluginIcon } from "./views/MarketplaceView";
import {
  CommerceHubView,
  type MemberTierConfig,
  type RedeemCard,
  type WalletTransaction,
} from "./views/CommerceHubView";
import { ProvidersPoolView } from "./views/ProvidersPoolView";
import { KernelCoreView } from "./views/KernelCoreView";
import { LivePlaygroundView } from "./views/LivePlaygroundView";
import { TrafficObservatoryView } from "./views/TrafficObservatoryView";
import { ModelsPricingStudioView } from "./views/ModelsPricingStudioView";
import { RoutingMiddlewareStudioView } from "./views/RoutingMiddlewareStudioView";
import { GovernanceSecurityStudioView } from "./views/GovernanceSecurityStudioView";

const API_BASE = (import.meta.env.VITE_API_BASE as string) || "http://127.0.0.1:8080";
const DEFAULT_ADMIN_TOKEN = (import.meta.env.VITE_ADMIN_TOKEN as string) || "mtsec-admin-dev-token";

export function AdminApp() {
  const { locale, tx } = useI18n();
  const [adminToken, setAdminToken] = useState<string>(() => {
    try {
      return localStorage.getItem("owlay_admin_token") || DEFAULT_ADMIN_TOKEN;
    } catch {
      return DEFAULT_ADMIN_TOKEN;
    }
  });
  const [adminProfile, setAdminProfile] = useState<{ name: string; email: string; role: string }>(() => {
    try {
      const raw = localStorage.getItem("owlay_admin_profile");
      if (raw) {
        const parsed = JSON.parse(raw);
        if (parsed && typeof parsed.name === "string" && parsed.name.trim()) {
          return {
            name: parsed.name.trim(),
            email: typeof parsed.email === "string" ? parsed.email : "admin@owlay.ai",
            role: typeof parsed.role === "string" ? parsed.role : "超级管理员",
          };
        }
      }
    } catch {
      // ignore
    }
    return { name: "Admin 运营总管", email: "admin@owlay.ai", role: "超级管理员" };
  });
  const [adminProfileModalOpen, setAdminProfileModalOpen] = useState(false);
  const [draftAdminName, setDraftAdminName] = useState(adminProfile.name);
  const [draftAdminEmail, setDraftAdminEmail] = useState(adminProfile.email);
  const [draftAdminRole, setDraftAdminRole] = useState(adminProfile.role);
  const [draftAdminToken, setDraftAdminToken] = useState(adminToken);
  const [activeTab, setActiveTab] = useState("overview");

  // 核心后端状态
  const [overview, setOverview] = useState<any>(null);
  const [channels, setChannels] = useState<any[]>([]);
  const [groups, setGroups] = useState<RoutingGroup[]>([]);
  const [intentCfg, setIntentCfg] = useState<IntentConfig | null>(null);
  const [models, setModels] = useState<ModalModelItem[]>([]);
  const [cloudPlugins, setCloudPlugins] = useState<PluginManifest[]>([]);
  const [pubKey, setPubKey] = useState("");
  const [marketItems, setMarketItems] = useState<MarketplaceItem[]>([]);
  const [marketStats, setMarketStats] = useState<MarketplaceStats | null>(null);
  const [syncingMarket, setSyncingMarket] = useState(false);
  const [middlewares, setMiddlewares] = useState<MiddlewareRule[]>([]);
  const [maskingPolicy, setMaskingPolicy] = useState<MaskingPolicy | null>(null);
  const [maskingAudit, setMaskingAudit] = useState<MaskingAuditEntry[]>([]);
  const [searchProviders, setSearchProviders] = useState<SearchProvider[]>([]);
  const [libraryItems, setLibraryItems] = useState<LibraryItem[]>([]);
  const [gatewaySettings, setGatewaySettings] = useState<GatewaySettings | null>(null);
  const [usersList, setUsersList] = useState<any[]>([]);
  const [memberTiers, setMemberTiers] = useState<MemberTierConfig[]>([]);
  const [walletTxns, setWalletTxns] = useState<WalletTransaction[]>([]);
  const [redeemCards, setRedeemCards] = useState<RedeemCard[]>([]);
  const [commerceSummary, setCommerceSummary] = useState<any>(null);
  const [nodes, setNodes] = useState<any[]>([]);
  const [splitPolicy, setSplitPolicy] = useState<SharerSplitPolicy | null>(null);
  const [logs, setLogs] = useState<any[]>([]);
  const [toast, setToast] = useState<{ tone: "info" | "success" | "warning" | "danger"; text: string } | null>(null);

  // 子标签与跨页直达状态
  const [routeSubTab, setRouteSubTab] = useState<"groups" | "intent" | "middlewares" | "search_mcp">("groups");
  const [ecosystemSubTab, setEcosystemSubTab] = useState<"market" | "kernel">("market");
  const [governanceSubTab, setGovernanceSubTab] = useState<"masking" | "nodes" | "settings">("masking");
  const [playgroundTarget, setPlaygroundTarget] = useState<{ channelId: string; model?: string } | null>(null);

  // === 弹窗 1：从市场/预设添加或编辑供应商渠道（含独立代理与每日预热） ===
  const [channelModalOpen, setChannelModalOpen] = useState(false);
  const [channelStep, setChannelStep] = useState<"pick" | "config">("pick");
  const [vendorPickerQuery, setVendorPickerQuery] = useState("");
  const [editChannelID, setEditChannelID] = useState("");
  const [chName, setChName] = useState("");
  const [chAccountLabel, setChAccountLabel] = useState("");
  const [chTier, setChTier] = useState("official");
  const [chWire, setChWire] = useState("openai_chat");
  const [chDriver, setChDriver] = useState("native_http");
  const [chPluginID, setChPluginID] = useState("");
  const [chBaseURL, setChBaseURL] = useState("");
  const [chProxyURL, setChProxyURL] = useState("");
  const [chKey, setChKey] = useState("");
  const [chModels, setChModels] = useState("deepseek-v4");
  const [chPriority, setChPriority] = useState(10);
  const [chDailyWarmup, setChDailyWarmup] = useState(false);
  const [chQuotaHours, setChQuotaHours] = useState(5);

  // === 弹窗 5：卡密发行弹窗 ===
  const [redeemModalOpen, setRedeemModalOpen] = useState(false);
  const [redeemCode, setRedeemCode] = useState("MTSEC-VIP-100");
  const [redeemCredits, setRedeemCredits] = useState(100);

  // === 抽屉：流量日志详情 ===
  const [logDrawer, setLogDrawer] = useState<any>(null);
  const [trafficTraces, setTrafficTraces] = useState<TrafficTrace[]>([]);
  const [trafficOverview, setTrafficOverview] = useState<TrafficOverview | null>(null);
  const [mountedProviders, setMountedProviders] = useState<MountedProviderView[]>([]);
  const [providerSummary, setProviderSummary] = useState<ProviderWorkbenchSummary | null>(null);
  const [focusPluginId, setFocusPluginId] = useState<string | null>(null);
  const [kernelSnap, setKernelSnap] = useState<KernelSnapshot | null>(null);

  async function refreshAll(refreshMarket = false) {
    try {
      const [ov, ch, grps, intent, pubMod, pl, mkt, mws, msk, sp, lib, gset, usr, nd, lg, tr, prov, krn] = await Promise.all([
        apiRequest<any>(API_BASE, "/api/v1/admin/overview", { adminToken }),
        apiRequest<{ channels: any[] }>(API_BASE, "/api/v1/admin/channels", { adminToken }),
        apiRequest<{ groups: RoutingGroup[] }>(API_BASE, "/api/v1/admin/groups", { adminToken }),
        apiRequest<IntentConfig>(API_BASE, "/api/v1/admin/intent", { adminToken }),
        apiRequest<{ models: ModalModelItem[] }>(API_BASE, "/api/v1/public/models"),
        apiRequest<{ public_key: string; plugins: PluginManifest[] }>(API_BASE, "/api/v1/admin/plugins", { adminToken }),
        apiRequest<{ source: string; stats: MarketplaceStats; items: MarketplaceItem[] }>(
          API_BASE,
          `/api/v1/admin/marketplace/magpie${refreshMarket ? "?refresh=1" : ""}`,
          { adminToken }
        ),
        apiRequest<{ middlewares: MiddlewareRule[] }>(API_BASE, "/api/v1/admin/middlewares", { adminToken }),
        apiRequest<{ policy: MaskingPolicy; audit: MaskingAuditEntry[] }>(API_BASE, "/api/v1/admin/masking", { adminToken }),
        apiRequest<{ providers: SearchProvider[] }>(API_BASE, "/api/v1/admin/search-providers", { adminToken }),
        apiRequest<{ items: LibraryItem[] }>(API_BASE, "/api/v1/admin/library", { adminToken }),
        apiRequest<GatewaySettings>(API_BASE, "/api/v1/admin/settings", { adminToken }),
        apiRequest<{
          users: any[];
          member_tiers?: MemberTierConfig[];
          transactions?: WalletTransaction[];
          redeem_cards?: RedeemCard[];
          summary?: any;
        }>(API_BASE, "/api/v1/admin/users", { adminToken }),
        apiRequest<{ nodes: any[]; split_policy?: SharerSplitPolicy }>(API_BASE, "/api/v1/admin/edge-nodes", { adminToken }),
        apiRequest<{ logs: any[] }>(API_BASE, "/api/v1/admin/logs", { adminToken }),
        apiRequest<{ overview: TrafficOverview; traces: TrafficTrace[] }>(API_BASE, "/api/v1/admin/traces", { adminToken }),
        apiRequest<{ providers: MountedProviderView[]; summary: ProviderWorkbenchSummary }>(API_BASE, "/api/v1/admin/providers", { adminToken }),
        apiRequest<KernelSnapshot>(API_BASE, "/api/v1/admin/kernel", { adminToken }),
      ]);
      setOverview(ov);
      setChannels(ch.channels || []);
      setGroups(grps.groups || []);
      setIntentCfg(intent);
      setModels(pubMod.models || []);
      setCloudPlugins(pl.plugins || []);
      setPubKey(pl.public_key || "");
      setMarketItems(mkt.items || []);
      setMarketStats(mkt.stats || null);
      setMiddlewares(mws.middlewares || []);
      setMaskingPolicy(msk.policy || null);
      setMaskingAudit(msk.audit || []);
      setSearchProviders(sp.providers || []);
      setLibraryItems(lib.items || []);
      setGatewaySettings(gset);
      setUsersList(usr.users || []);
      setMemberTiers(usr.member_tiers || []);
      setWalletTxns(usr.transactions || []);
      setRedeemCards(usr.redeem_cards || []);
      setCommerceSummary(usr.summary || null);
      setNodes(nd.nodes || []);
      if (nd.split_policy) setSplitPolicy(nd.split_policy);
      setLogs(lg.logs || []);
      setTrafficTraces(tr.traces || []);
      setTrafficOverview(tr.overview || null);
      setMountedProviders(prov.providers || []);
      setProviderSummary(prov.summary || null);
      setKernelSnap(krn || null);
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("后台接口加载失败", "Failed to load admin data") });
    }
  }

  useEffect(() => {
    void refreshAll(false);
  }, []);

  async function openChannelFromVendor(item: MarketplaceItem) {
    try {
      const res = await apiRequest<{
        providers: MountedProviderView[];
        summary: ProviderWorkbenchSummary;
      }>(API_BASE, "/api/v1/admin/providers/mount", {
        method: "POST",
        adminToken,
        body: {
          plugin_id: item.id,
          package: item.package,
          name: item.name,
          icon: item.icon || "",
          icon_slug: item.icon_slug || "",
          category: item.category,
          auth_mode: item.auth_mode,
          models: item.models || [],
          default_base_url: item.default_base_url || "",
          default_wire: item.default_wire || "openai_chat",
          description_zh: item.description_zh || item.description || "",
          users_count: item.users_count || 0,
        },
      });
      setMountedProviders(res.providers || []);
      setProviderSummary(res.summary || null);
      setFocusPluginId(item.id);
      setActiveTab("channels");
      setToast({
        tone: "success",
        text: tx(`已将 Magpie 插件「${item.name}」挂载至供应商工作台，请完成登录或凭据填写！`, `Mounted ${item.name} into Providers Workbench`),
      });
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("挂载供应商失败", "Mount failed") });
    }
  }

  function openEditChannel(c: any) {
    setEditChannelID(c.id);
    setChName(c.name);
    setChAccountLabel(c.account_label || "");
    setChTier(c.tier || "official");
    setChWire(c.wire_protocol || "openai_chat");
    setChDriver(c.driver_id || "native_http");
    setChPluginID(c.plugin_id || "");
    setChBaseURL(c.base_url || "");
    setChProxyURL(c.proxy_url || "");
    setChKey("");
    setChModels(Object.keys(c.model_mappings || {}).join(", "));
    setChPriority(c.priority || 10);
    setChDailyWarmup(Boolean(c.daily_warmup));
    setChQuotaHours(c.quota_window_hours || 5);
    setChannelStep("config");
    setChannelModalOpen(true);
  }

  async function saveChannel() {
    const mappings: Record<string, string> = {};
    for (const m of chModels.split(",").map((x) => x.trim()).filter(Boolean)) {
      mappings[m] = m;
    }
    try {
      await apiRequest(API_BASE, "/api/v1/admin/channels", {
        method: "POST",
        adminToken,
        body: {
          id: editChannelID,
          name: chName,
          account_label: chAccountLabel,
          driver_id: chDriver,
          tier: chTier,
          wire_protocol: chWire,
          base_url: chBaseURL,
          proxy_url: chProxyURL,
          api_key: chKey,
          plugin_id: chPluginID,
          model_mappings: mappings,
          priority: chPriority,
          daily_warmup: chDailyWarmup,
          quota_window_hours: chQuotaHours,
          enabled: true,
        },
      });
      setChannelModalOpen(false);
      setToast({ tone: "success", text: tx(`供应商渠道「${chName}」已加密入库并生效！`, `Channel ${chName} saved!`) });
      await refreshAll(false);
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("保存失败", "Save failed") });
    }
  }

  async function mountCommunityMiddleware(it: MarketplaceItem) {
    await apiRequest(API_BASE, "/api/v1/admin/middlewares", {
      method: "POST",
      adminToken,
      body: {
        id: "mw_" + it.id,
        package: it.package,
        name: it.name,
        description: locale === "zh" ? it.description_zh : it.description,
        hooks: ["onRequest", "onResponse"],
        priority: 45,
        enabled: true,
        options_json: "{}",
      },
    });
    setToast({ tone: "success", text: tx(`已将社区中间件「${it.name}」挂载至网关管线！`, `Mounted ${it.name} to gateway middleware pipeline!`) });
    await refreshAll(false);
    setActiveTab("routing");
    setRouteSubTab("middlewares");
  }

  const margin = overview?.margin;
  const grossPct =
    margin && margin.total_revenue_micro > 0
      ? Math.round((margin.gross_margin_micro / margin.total_revenue_micro) * 100)
      : 100;

  const providerMarketItems = marketItems.filter((it) => {
    if (it.category !== "official_vendor" && it.category !== "provider") return false;
    if (vendorPickerQuery.trim()) {
      const q = vendorPickerQuery.toLowerCase();
      return (
        it.name.toLowerCase().includes(q) ||
        it.package.toLowerCase().includes(q) ||
        (it.description_zh || "").toLowerCase().includes(q)
      );
    }
    return true;
  });

  const liveSeatsCount = mountedProviders.reduce((acc, p) => acc + (p.active_count || 0), 0);

  const features: FeaturePlugin[] = [
    // ==================== 分组 1：核心工作台 ====================
    {
      id: "overview",
      group: tx("核心工作台", "Core Workspace"),
      label: tx("工作台总览", "Overview"),
      icon: <TrendingUp className="h-4 w-4" />,
      render: () => (
        <div className="space-y-6">
          {/* 顶部 4 格经营与供给指标 */}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard
              label={tx("已就绪真实席位", "Live Supply Seats")}
              value={`${liveSeatsCount}`}
              hint={tx(`${mountedProviders.length} 个已挂载 Magpie 供应商插件`, `${mountedProviders.length} mounted Magpie providers`)}
              icon={<Server className="h-4 w-4" />}
              tone="emerald"
            />
            <StatCard
              label={tx("可调度推理模型", "Available Models")}
              value={`${providerSummary?.models_covered ?? models.length}`}
              hint={tx(`市场支持 ${marketStats?.total ?? marketItems.length} 个 Magpie 插件`, `${marketStats?.total ?? marketItems.length} Magpie catalog plugins`)}
              icon={<Sparkles className="h-4 w-4" />}
              tone="indigo"
            />
            <StatCard
              label={tx("平台总营收积分", "Total Revenue")}
              value={formatMicroCredits(margin?.total_revenue_micro)}
              hint={`${tx("累计调用", "Reqs")} ${margin?.total_requests || 0}`}
              icon={<DollarSign className="h-4 w-4" />}
              tone="sky"
            />
            <StatCard
              label={tx("净毛利与安全水位", "Gross Margin")}
              value={`${grossPct}%`}
              hint={formatMicroCredits(margin?.gross_margin_micro)}
              icon={<TrendingUp className="h-4 w-4" />}
              tone="violet"
            />
          </div>

          {/* 真实 Magpie 供给状态矩阵 + 双引擎健康卡片 */}
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
            <Card
              className="lg:col-span-8"
              title={tx("真实 Magpie 供应商供给状态", "Live Magpie Provider Supply")}
              subtitle={tx("仅展示真实已认证与免费公共席位（零模拟假账号），点击即可登录或直接流式实测", "Real authenticated & public supply only — sign in or stream-test in one click")}
              action={
                <div className="flex items-center gap-2">
                  <Button size="sm" variant="secondary" onClick={() => setActiveTab("channels")}>
                    <Plus className="h-3.5 w-3.5" /> {tx("挂载 / 登录账号", "Mount & Sign In")}
                  </Button>
                  <Button size="sm" onClick={() => setActiveTab("playground")}>
                    <MessageSquare className="h-3.5 w-3.5" /> {tx("打开对话实测台", "Open Playground")}
                  </Button>
                </div>
              }
            >
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {mountedProviders.map((v) => {
                  const mp = v.provider;
                  const activeAcc = (v.accounts || []).find((a) => a.enabled);
                  const count = (v.accounts || []).length;
                  return (
                    <div
                      key={mp.plugin_id}
                      className="flex items-center justify-between gap-3 rounded-xl border border-slate-200/80 bg-slate-50/60 p-3.5 transition hover:border-indigo-300 dark:border-slate-800 dark:bg-slate-900/60"
                    >
                      <div className="flex min-w-0 items-center gap-3">
                        <PluginIcon name={mp.name} icon={mp.icon} iconSlug={mp.icon_slug} category={mp.category} size={36} />
                        <div className="min-w-0">
                          <div className="truncate text-xs font-bold text-slate-900 dark:text-white">{mp.name}</div>
                          <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-slate-500">
                            {count > 0 ? (
                              <span className="inline-flex items-center gap-1 font-medium text-emerald-600 dark:text-emerald-400">
                                <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                                {tx(`已就绪 ${v.active_count} 席位`, `${v.active_count} ready`)}
                              </span>
                            ) : (
                              <span className="text-amber-600 dark:text-amber-400">{tx("未登录账号", "Not signed in")}</span>
                            )}
                            <span>·</span>
                            <span className="truncate font-mono text-[10px]">{mp.models?.length || 0} {tx("模型", "models")}</span>
                          </div>
                        </div>
                      </div>
                      {activeAcc ? (
                        <Button
                          size="sm"
                          variant="secondary"
                          className="shrink-0 whitespace-nowrap"
                          onClick={() => {
                            const m0 = Object.keys(activeAcc.model_mappings || {}).find((m) => m && m !== "*");
                            setPlaygroundTarget({ channelId: activeAcc.id, model: m0 });
                            setActiveTab("playground");
                          }}
                        >
                          {tx("实测", "Chat")}
                        </Button>
                      ) : (
                        <Button
                          size="sm"
                          variant="primary"
                          className="shrink-0 whitespace-nowrap"
                          onClick={() => {
                            setFocusPluginId(mp.plugin_id);
                            setActiveTab("channels");
                          }}
                        >
                          {tx("去登录", "Sign In")}
                        </Button>
                      )}
                    </div>
                  );
                })}
              </div>
            </Card>

            <Card
              className="lg:col-span-4"
              title={tx("内置 Magpie 内核与风控哨兵", "Embedded Magpie Core & Sentinel")}
              subtitle={tx("官方 Magpie 内置为执行核心 · 支持一键自由升级", "Official Magpie embedded as core engine · 1-click upgrades")}
              action={
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    setEcosystemSubTab("kernel");
                    setActiveTab("ecosystem");
                  }}
                >
                  {tx("内核管理", "Manage Core")}
                </Button>
              }
            >
              <div className="space-y-2.5 text-xs">
                <div className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("内置官方 Magpie 核心", "Embedded Magpie Core")}</span>
                  <Badge dot tone={kernelSnap?.magpie_core?.healthy ? "emerald" : "rose"}>
                    {kernelSnap?.magpie_core?.healthy
                      ? `v${kernelSnap.magpie_core.installed_version?.replace(/^magpie\s+|^v/, "")}`
                      : tx("未运行", "Offline")}
                  </Badge>
                </div>
                <div className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("内置 Bun 1.5 插件沙箱", "Bun 1.5 Sandbox")}</span>
                  <Badge dot tone={kernelSnap?.magpie_core?.bun_ready ? "emerald" : "amber"}>
                    {kernelSnap?.magpie_core?.bun_ready
                      ? tx(`就绪 · ${kernelSnap.magpie_core.embedded_plugins?.length || 0} 插件`, `Ready · ${kernelSnap.magpie_core.embedded_plugins?.length || 0}`)
                      : tx("初始化中", "Init")}
                  </Badge>
                </div>
                <div className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("Go Tier 1 微内核插件", "Tier 1 Plugins")}</span>
                  <Badge tone="indigo">{kernelSnap?.tier1_plugins?.length ?? 16} / 16</Badge>
                </div>
                <div className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("双向隐私脱敏引擎", "Privacy Masking")}</span>
                  <Badge dot tone={maskingPolicy?.enabled ? "emerald" : "amber"}>
                    {maskingPolicy?.enabled ? tx("已开启", "ON") : tx("关闭", "OFF")}
                  </Badge>
                </div>
                <div className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("在线共享节点 / 会员", "Nodes / Users")}</span>
                  <span className="font-mono font-bold text-slate-900 dark:text-white">
                    {nodes.length} / {usersList.length}
                  </span>
                </div>
                <div className="pt-1">
                  <div className="mb-1 flex items-center justify-between text-[11px]">
                    <span className="text-slate-500">{tx("Margin Guard 防倒挂健康度", "Margin Guard")}</span>
                    <span className="font-mono font-bold text-emerald-600">{grossPct}%</span>
                  </div>
                  <ProgressBar value={grossPct} tone="emerald" />
                </div>
              </div>
            </Card>
          </div>

          <OwlayTopologyAnimation
            variant="admin"
            locale={locale}
            pluginCount={marketStats?.total ?? marketItems.length}
          />
        </div>
      ),
    },
    {
      id: "playground",
      group: tx("核心工作台", "Core Workspace"),
      label: tx("智算对话实测台", "Live Playground"),
      icon: <MessageSquare className="h-4 w-4" />,
      badge: `${liveSeatsCount}`,
      badgeTone: liveSeatsCount > 0 ? "emerald" : "neutral",
      render: () => (
        <LivePlaygroundView
          apiBase={API_BASE}
          adminToken={adminToken}
          providers={mountedProviders}
          initialChannelId={playgroundTarget?.channelId}
          initialModel={playgroundTarget?.model}
          onClearInitialTarget={() => setPlaygroundTarget(null)}
          onJumpToProviders={(pid) => {
            if (pid) setFocusPluginId(pid);
            setActiveTab("channels");
          }}
          onRefreshAll={() => refreshAll(false)}
          setToast={setToast}
        />
      ),
    },
    {
      id: "logs",
      group: tx("核心工作台", "Core Workspace"),
      label: tx("全站流量与上下文", "Traffic & Context"),
      icon: <Activity className="h-4 w-4" />,
      badge: String(trafficOverview?.total_requests ?? trafficTraces.length),
      render: () => (
        <TrafficObservatoryView
          apiBase={API_BASE}
          adminToken={adminToken}
          traces={trafficTraces}
          overview={trafficOverview}
          onTracesUpdated={(nextTraces, nextOverview) => {
            setTrafficTraces(nextTraces);
            setTrafficOverview(nextOverview);
          }}
          setToast={setToast}
        />
      ),
    },

    // ==================== 分组 2：Magpie 供给与生态 ====================
    {
      id: "channels",
      group: tx("Magpie 供给与生态", "Magpie Supply & Ecosystem"),
      label: tx("供应商与账号池", "Providers & Pool"),
      icon: <Server className="h-4 w-4" />,
      badge: `${liveSeatsCount}`,
      badgeTone: liveSeatsCount > 0 ? "emerald" : "amber",
      render: () => (
        <ProvidersPoolView
          apiBase={API_BASE}
          adminToken={adminToken}
          providers={mountedProviders}
          summary={providerSummary}
          marketItems={marketItems}
          initialFocusPluginId={focusPluginId}
          onClearInitialFocus={() => setFocusPluginId(null)}
          onOpenPlayground={(channelId, model) => {
            setPlaygroundTarget({ channelId, model });
            setActiveTab("playground");
          }}
          onProvidersUpdated={(next, nextSum) => {
            setMountedProviders(next);
            setProviderSummary(nextSum);
          }}
          onRefreshAll={() => refreshAll(false)}
          syncingMarket={syncingMarket}
          onSyncMarketLive={async () => {
            setSyncingMarket(true);
            try {
              const mkt = await apiRequest<{ source: string; stats: MarketplaceStats; items: MarketplaceItem[] }>(
                API_BASE,
                "/api/v1/admin/marketplace/magpie?refresh=1",
                { adminToken }
              );
              setMarketItems(mkt.items || []);
              setMarketStats(mkt.stats || null);
              setToast({
                tone: "success",
                text: tx(`已实时同步 ${mkt.items?.length || 0} 个 Magpie 社区与官方插件！`, `Synced ${mkt.items?.length || 0} plugins!`),
              });
            } catch (err) {
              setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("同步失败", "Sync failed") });
            } finally {
              setSyncingMarket(false);
            }
          }}
          setToast={setToast}
        />
      ),
    },
    {
      id: "ecosystem",
      group: tx("Magpie 供给与生态", "Magpie Supply & Ecosystem"),
      label: tx("Magpie 市场与内核", "Marketplace & Core"),
      icon: <Store className="h-4 w-4" />,
      badge: String(marketStats?.total ?? marketItems.length),
      badgeTone: "indigo",
      render: () => (
        <div className="space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="inline-flex items-center gap-1 rounded-xl border border-slate-200/90 bg-white p-1 shadow-xs dark:border-slate-800 dark:bg-[#0E1118]">
              <button
                type="button"
                onClick={() => setEcosystemSubTab("market")}
                className={`inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition ${
                  ecosystemSubTab === "market"
                    ? "bg-indigo-600 !text-white shadow-xs"
                    : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                }`}
              >
                <Store className="h-3.5 w-3.5" />
                {tx(`发现市场与排行榜 (${marketStats?.total ?? marketItems.length})`, `Marketplace (${marketStats?.total ?? marketItems.length})`)}
              </button>
              <button
                type="button"
                onClick={() => setEcosystemSubTab("kernel")}
                className={`inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition ${
                  ecosystemSubTab === "kernel"
                    ? "bg-indigo-600 !text-white shadow-xs"
                    : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                }`}
              >
                <Zap className="h-3.5 w-3.5" />
                {tx(`Magpie 核心升级与微内核 (${kernelSnap?.tier1_plugins?.length ?? 16})`, `Core & Microkernel (${kernelSnap?.tier1_plugins?.length ?? 16})`)}
              </button>
            </div>
          </div>

          {ecosystemSubTab === "market" ? (
            <MarketplaceView
              apiBase={API_BASE}
              adminToken={adminToken}
              items={marketItems}
              stats={marketStats}
              cloudPlugins={cloudPlugins}
              pubKey={pubKey}
              syncing={syncingMarket}
              onSyncLive={async () => {
                setSyncingMarket(true);
                try {
                  const mkt = await apiRequest<{ source: string; stats: MarketplaceStats; items: MarketplaceItem[] }>(
                    API_BASE,
                    "/api/v1/admin/marketplace/magpie?refresh=1",
                    { adminToken }
                  );
                  setMarketItems(mkt.items || []);
                  setMarketStats(mkt.stats || null);
                  setToast({ tone: "success", text: tx(`已实时同步 ${mkt.items?.length || 0} 个 Magpie 插件（${mkt.source}）！`, `Synced ${mkt.items?.length || 0} plugins (${mkt.source})!`) });
                } catch (err) {
                  setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("同步失败", "Sync failed") });
                } finally {
                  setSyncingMarket(false);
                }
              }}
              onRefresh={() => refreshAll(false)}
              onUseAsChannel={openChannelFromVendor}
              onMountMiddleware={mountCommunityMiddleware}
              setToast={setToast}
            />
          ) : (
            <KernelCoreView
              apiBase={API_BASE}
              adminToken={adminToken}
              kernel={kernelSnap}
              channels={channels}
              onKernelUpdated={setKernelSnap}
              onRefreshAll={() => refreshAll(false)}
              setToast={setToast}
            />
          )}
        </div>
      ),
    },
    {
      id: "models",
      group: tx("Magpie 供给与生态", "Magpie Supply & Ecosystem"),
      label: tx("模型广场与核价", "Models & Pricing"),
      icon: <DollarSign className="h-4 w-4" />,
      badge: String(models.length),
      badgeTone: models.some((m) => m.audit_status === "increased") ? "amber" : "neutral",
      render: () => (
        <ModelsPricingStudioView
          apiBase={API_BASE}
          adminToken={adminToken}
          models={models}
          onModelsUpdated={setModels}
          onRefreshAll={() => refreshAll(false)}
          onOpenPlayground={(modelId) => {
            setPlaygroundTarget({ channelId: "", model: modelId });
            setActiveTab("playground");
          }}
          setToast={setToast}
        />
      ),
    },

    // ==================== 分组 3：路由、商业与安全 ====================
    {
      id: "routing",
      group: tx("路由、商业与安全", "Routing, Commerce & Security"),
      label: tx("智能路由与中间件", "Routing & Middleware"),
      icon: <GitBranch className="h-4 w-4" />,
      badge: String(groups.length),
      render: () => (
        <RoutingMiddlewareStudioView
          apiBase={API_BASE}
          adminToken={adminToken}
          subTab={routeSubTab}
          onSubTabChange={setRouteSubTab}
          groups={groups}
          channels={channels}
          models={models}
          intentCfg={intentCfg}
          middlewares={middlewares}
          searchProviders={searchProviders}
          libraryItems={libraryItems}
          onRefresh={() => refreshAll(false)}
          setToast={setToast}
        />
      ),
    },
    {
      id: "users",
      group: tx("路由、商业与安全", "Routing, Commerce & Security"),
      label: tx("用户、等级与卡密", "Members & Billing"),
      icon: <Users className="h-4 w-4" />,
      badge: String(usersList.length),
      render: () => (
        <CommerceHubView
          apiBase={API_BASE}
          adminToken={adminToken}
          users={usersList}
          memberTiers={memberTiers}
          transactions={walletTxns}
          redeemCards={redeemCards}
          summary={commerceSummary}
          groups={groups}
          onRefresh={() => refreshAll(false)}
          setToast={setToast}
        />
      ),
    },
    {
      id: "governance",
      group: tx("路由、商业与安全", "Routing, Commerce & Security"),
      label: tx("安全、共享与设置", "Security & Settings"),
      icon: <ShieldCheck className="h-4 w-4" />,
      badge: `${splitPolicy ? Math.round(splitPolicy.default_sharer_bps / 100) : 80}%`,
      badgeTone: "violet",
      render: () => (
        <GovernanceSecurityStudioView
          apiBase={API_BASE}
          adminToken={adminToken}
          subTab={governanceSubTab}
          onSubTabChange={setGovernanceSubTab}
          maskingPolicy={maskingPolicy}
          maskingAudit={maskingAudit}
          splitPolicy={splitPolicy}
          nodes={nodes}
          models={models}
          gatewaySettings={gatewaySettings}
          onRefresh={() => refreshAll(false)}
          setToast={setToast}
        />
      ),
    },
  ];

  return (
    <>
      <AppShell
        brand="OwlayAI 猫头鹰"
        subtitle={tx("AI 智算中心运营台", "AI Computing Center")}
        brandLogo={<OwlayLogo size={36} variant="admin" animated />}
        accentGradient="from-indigo-600 via-violet-600 to-purple-600"
        features={features}
        activeId={activeTab}
        onSelect={setActiveTab}
        topbarBadges={
          <div className="flex items-center gap-2">
            <Badge dot tone={kernelSnap?.magpie_core?.healthy ? "emerald" : "amber"}>
              {kernelSnap?.magpie_core?.healthy
                ? tx(
                    `内置 Magpie v${kernelSnap.magpie_core.installed_version?.replace(/^magpie\s+|^v/, "")}`,
                    `Embedded Magpie v${kernelSnap.magpie_core.installed_version?.replace(/^magpie\s+|^v/, "")}`
                  )
                : tx("内置 Magpie 启动中", "Magpie Booting")}
            </Badge>
            <Badge tone="indigo">
              {tx(`就绪席位 ${liveSeatsCount}`, `${liveSeatsCount} Live Seats`)}
            </Badge>
          </div>
        }
        topbarRight={
          <div className="flex items-center gap-1.5">
            <Button size="sm" variant="secondary" onClick={() => setActiveTab("playground")}>
              <MessageSquare className="h-3.5 w-3.5" /> {tx("对话实测", "Playground")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              title={tx("刷新全站实时数据", "Refresh live data")}
              onClick={() => void refreshAll(false)}
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </Button>
          </div>
        }
        sidebarFooter={
          <button
            type="button"
            onClick={() => {
              setEcosystemSubTab("kernel");
              setActiveTab("ecosystem");
            }}
            className="group w-full cursor-pointer rounded-xl border border-slate-200/80 bg-gradient-to-br from-white via-white to-indigo-50/40 px-3 py-2.5 text-left transition hover:border-indigo-300/80 hover:shadow-xs dark:border-white/[0.08] dark:from-white/[0.045] dark:via-white/[0.025] dark:to-indigo-500/[0.06] dark:hover:border-indigo-500/40"
          >
            <div className="flex items-center justify-between gap-2">
              <span className="flex items-center gap-1.5 text-[11.5px] font-bold text-slate-800 dark:text-slate-100">
                <Zap className="h-3.5 w-3.5 text-indigo-500 transition group-hover:scale-110" />
                {tx("内置 Magpie 核心", "Embedded Magpie")}
              </span>
              <span className="relative flex h-2 w-2 shrink-0">
                <span
                  className={`absolute inline-flex h-full w-full animate-ping rounded-full opacity-75 ${
                    kernelSnap?.magpie_core?.healthy ? "bg-emerald-400" : "bg-amber-400"
                  }`}
                />
                <span
                  className={`relative inline-flex h-2 w-2 rounded-full ${
                    kernelSnap?.magpie_core?.healthy ? "bg-emerald-500" : "bg-amber-500"
                  }`}
                />
              </span>
            </div>
            <div className="mt-1 flex items-center justify-between font-mono text-[10.5px] text-slate-500 dark:text-slate-400">
              <span>
                {kernelSnap?.magpie_core?.installed_version
                  ? `v${kernelSnap.magpie_core.installed_version.replace(/^magpie\s+|^v/, "")}`
                  : "v0.1.7136"}
              </span>
              <span className="text-indigo-600 dark:text-indigo-400">
                {kernelSnap?.magpie_core?.latest_version &&
                kernelSnap.magpie_core.latest_version.replace(/^magpie\s+|^v/, "") !==
                  kernelSnap.magpie_core.installed_version?.replace(/^magpie\s+|^v/, "")
                  ? tx("有新版本 →", "Update →")
                  : tx(`${liveSeatsCount} 席位在线`, `${liveSeatsCount} seats`)}
              </span>
            </div>
          </button>
        }
        user={{
          name: adminProfile.name,
          email: adminProfile.email,
          roleLabel: adminProfile.role,
          roleTone: "indigo",
          onSwitchAccount: () => {
            setDraftAdminName(adminProfile.name);
            setDraftAdminEmail(adminProfile.email);
            setDraftAdminRole(adminProfile.role);
            setDraftAdminToken(adminToken);
            setAdminProfileModalOpen(true);
          },
          onOpenSettings: () => {
            setGovernanceSubTab("settings");
            setActiveTab("governance");
          },
          onSignOut: () => {
            setDraftAdminName(adminProfile.name);
            setDraftAdminEmail(adminProfile.email);
            setDraftAdminRole(adminProfile.role);
            setDraftAdminToken("");
            setAdminProfileModalOpen(true);
            setToast({
              tone: "info",
              text: tx("已锁定管理员会话，请输入管理员凭据重新登录或切换账号。", "Session locked — sign in or switch admin account."),
            });
          },
        }}
      />

      {/* === 弹窗 1：从 130+ 市场与官方预设挑选供应商 + 填写凭据/代理/预热 === */}
      <Modal
        open={channelModalOpen}
        onClose={() => setChannelModalOpen(false)}
        size="2xl"
        title={
          editChannelID
            ? tx("编辑上游供应商渠道", "Edit Upstream Provider Channel")
            : channelStep === "pick"
              ? tx(`第 1 步：从 Magpie 官方预设与社区市场选择供应商 (${providerMarketItems.length})`, `Step 1: Pick Provider (${providerMarketItems.length})`)
              : tx("第 2 步：填写上游凭据、代理与模型映射", "Step 2: Configure Credentials, Proxy & Models")
        }
        subtitle={
          channelStep === "pick"
            ? tx("覆盖 35 个 Magpie 内置主流厂商 + 96 个 magpie-community 社区供应商插件", "Includes 35 built-in presets + 96 real magpie-community provider plugins")
            : tx("密钥将经 AES-256-GCM 加密保存，支持独立 HTTP/SOCKS5 代理与每日自动预热", "Keys are AES-256-GCM encrypted with per-channel proxy & daily warm-up support")
        }
        footer={
          channelStep === "config" ? (
            <>
              {!editChannelID && (
                <Button variant="ghost" onClick={() => setChannelStep("pick")}>{tx("← 重选厂商", "← Back")}</Button>
              )}
              <Button variant="secondary" onClick={() => setChannelModalOpen(false)}>{tx("取消", "Cancel")}</Button>
              <Button onClick={() => void saveChannel()}>{tx("加密保存渠道", "Save Channel")}</Button>
            </>
          ) : undefined
        }
      >
        {channelStep === "pick" ? (
          <div className="space-y-4">
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-slate-400" />
              <input
                value={vendorPickerQuery}
                onChange={(e) => setVendorPickerQuery(e.target.value)}
                placeholder={tx("快速搜索 Anthropic / OpenAI / DeepSeek / 百炼 / 火山 / Copilot / Cursor / ZCode / Trae...", "Search 130+ providers...")}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 py-2 pr-3 pl-9 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
              />
            </div>
            <div className="grid max-h-[54vh] grid-cols-1 gap-3 overflow-y-auto pr-1 sm:grid-cols-2 lg:grid-cols-3">
              {providerMarketItems.slice(0, 60).map((it) => (
                <button
                  key={it.id}
                  type="button"
                  onClick={() => openChannelFromVendor(it)}
                  className="flex cursor-pointer flex-col justify-between rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 text-left transition hover:border-indigo-500 hover:bg-indigo-50/40 dark:border-slate-800 dark:bg-slate-950 dark:hover:border-indigo-500"
                >
                  <div>
                    <div className="flex items-center gap-2.5">
                      <PluginIcon name={it.name} icon={it.icon} iconSlug={it.icon_slug} category={it.category} size={32} />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between gap-1">
                          <span className="truncate text-xs font-bold text-slate-900 dark:text-white">{it.name}</span>
                          <Badge tone={it.category === "official_vendor" ? "indigo" : "emerald"}>
                            {it.category === "official_vendor" ? tx("内置", "Built-in") : tx("社区", "Plugin")}
                          </Badge>
                        </div>
                        <div className="mt-0.5 truncate font-mono text-[10px] text-indigo-600 dark:text-indigo-400">{it.package}</div>
                      </div>
                    </div>
                    <p className="mt-2 line-clamp-2 text-[11px] text-slate-500">{locale === "zh" ? it.description_zh : it.description}</p>
                  </div>
                </button>
              ))}
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Input label={tx("渠道显示名称", "Channel Name")} value={chName} onChange={(e) => setChName(e.target.value)} />
            <Input label={tx("账号席位备注（多账号池化）", "Account Seat Label")} value={chAccountLabel} onChange={(e) => setChAccountLabel(e.target.value)} placeholder="team-seat-01" />
            <Select label={tx("归属线路池", "Pool Tier")} value={chTier} onChange={(e) => setChTier(e.target.value)}>
              <option value="official">{tx("官稳高可用池 (official)", "Official")}</option>
              <option value="economy">{tx("峰谷经济池 (economy)", "Economy")}</option>
              <option value="community">{tx("社区共享池 (community)", "Community")}</option>
            </Select>
            <Select label={tx("上游原生协议", "Upstream Wire Protocol")} value={chWire} onChange={(e) => setChWire(e.target.value)}>
              <option value="openai_chat">OpenAI Chat (/v1/chat/completions)</option>
              <option value="openai_responses">OpenAI Responses (/v1/responses)</option>
              <option value="anthropic">Anthropic Messages (/v1/messages)</option>
            </Select>
            <Input label="Base URL" value={chBaseURL} onChange={(e) => setChBaseURL(e.target.value)} />
            <Input label={tx("独立出口代理（可选，HTTP/SOCKS5）", "Per-Channel Proxy (Optional)")} value={chProxyURL} onChange={(e) => setChProxyURL(e.target.value)} placeholder="http://127.0.0.1:7890" />
            <Input label={tx("上游 API Key / OAuth Token（AES-256-GCM 加密）", "API Key / Session Token")} type="password" value={chKey} onChange={(e) => setChKey(e.target.value)} placeholder={editChannelID ? tx("留空表示保持原密钥不变", "Leave empty to keep existing key") : "sk-..."} />
            <Input label={tx("逻辑模型列表（逗号分隔）", "Logical Models (comma separated)")} value={chModels} onChange={(e) => setChModels(e.target.value)} />
            <Input label={tx("调度优先级（越小越优先）", "Priority")} type="number" value={chPriority} onChange={(e) => setChPriority(Number(e.target.value))} />
            <Input label={tx("配额滚动窗口（小时，0 表示不限）", "Quota Reset Window (Hours)")} type="number" value={chQuotaHours} onChange={(e) => setChQuotaHours(Number(e.target.value))} />
            <label className="flex cursor-pointer items-center gap-2 text-xs font-medium text-slate-700 md:col-span-2 dark:text-slate-300">
              <input type="checkbox" checked={chDailyWarmup} onChange={(e) => setChDailyWarmup(e.target.checked)} className="h-4 w-4 accent-indigo-600" />
              {tx("开启每日定时预热（Daily Warm-up：自动提前触发 5 小时订阅额度窗口）", "Enable Daily Warm-up for 5h subscription windows")}
            </label>
          </div>
        )}
      </Modal>

      {/* === 弹窗 5：卡密发行弹窗 === */}
      <Modal
        open={redeemModalOpen}
        onClose={() => setRedeemModalOpen(false)}
        size="md"
        title={tx("发行卡密 / 充值兑换码", "Issue Redeem Code")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setRedeemModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(API_BASE, "/api/v1/admin/redeem-codes", {
                  method: "POST",
                  adminToken,
                  body: { code: redeemCode, micro: redeemCredits * 1_000_000 },
                });
                setRedeemModalOpen(false);
                setToast({ tone: "success", text: tx(`卡密 ${redeemCode.toUpperCase()}（${redeemCredits} 积分）发行成功！`, `Issued ${redeemCode}!`) });
                await refreshAll(false);
              }}
            >
              {tx("立即发行", "Issue Now")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input label={tx("卡密编号", "Redeem Code")} value={redeemCode} onChange={(e) => setRedeemCode(e.target.value)} />
          <Input label={tx("面值永久积分", "Permanent Credits")} type="number" value={redeemCredits} onChange={(e) => setRedeemCredits(Number(e.target.value))} />
        </div>
      </Modal>

      {/* === 抽屉：流量日志详情 === */}
      <Drawer open={Boolean(logDrawer)} onClose={() => setLogDrawer(null)} title={tx("全站请求审计详情（零正文）", "Request Audit Detail")} subtitle={logDrawer?.request_id}>
        {logDrawer && (
          <div className="space-y-4 text-xs">
            <div className="grid grid-cols-2 gap-3 rounded-xl bg-slate-50 p-4 dark:bg-slate-950">
              <div><span className="text-slate-500">{tx("模型：", "Model: ")}</span><strong>{logDrawer.model}</strong></div>
              <div><span className="text-slate-500">{tx("线路池：", "Pool: ")}</span><strong>{logDrawer.tier}</strong></div>
              <div><span className="text-slate-500">{tx("入站协议：", "Protocol: ")}</span><strong className="font-mono">{logDrawer.ingress_protocol}</strong></div>
              <div><span className="text-slate-500">{tx("首字耗时：", "TTFT: ")}</span><strong className="font-mono">{logDrawer.ttft_ms}ms</strong></div>
            </div>
            <div className="rounded-xl border border-slate-200 p-4 font-mono dark:border-slate-800">
              <div>Input Tokens: {logDrawer.usage?.input_tokens}</div>
              <div className="text-emerald-600">Cache Read: {logDrawer.usage?.cache_read_tokens}</div>
              <div>Output Tokens: {logDrawer.usage?.output_tokens}</div>
              <div className="mt-2 border-t border-slate-200 pt-2 dark:border-slate-800">
                Revenue: {formatMicroCredits(logDrawer.breakdown?.total_micro)} · Cost: {formatMicroCredits(logDrawer.breakdown?.upstream_cost_micro)} · Sharer: {formatMicroCredits(logDrawer.breakdown?.sharer_earning_micro)}
              </div>
            </div>
          </div>
        )}
      </Drawer>

      {/* === 弹窗 6：管理员登录身份与显示名设置 === */}
      <Modal
        open={adminProfileModalOpen}
        onClose={() => setAdminProfileModalOpen(false)}
        size="md"
        title={tx("管理员账号与身份设置", "Administrator Profile & Session")}
        subtitle={tx("实时更新右上角显示的登录用户名、角色称谓与管理员鉴权令牌", "Update top-right logged-in username, role label, or switch admin token")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setAdminProfileModalOpen(false)}>
              {tx("取消", "Cancel")}
            </Button>
            <Button
              onClick={() => {
                const nextProfile = {
                  name: draftAdminName.trim() || "Admin 运营总管",
                  email: draftAdminEmail.trim() || "admin@owlay.ai",
                  role: draftAdminRole.trim() || tx("超级管理员", "Super Admin"),
                };
                const nextTok = draftAdminToken.trim() || DEFAULT_ADMIN_TOKEN;
                setAdminProfile(nextProfile);
                setAdminToken(nextTok);
                try {
                  localStorage.setItem("owlay_admin_profile", JSON.stringify(nextProfile));
                  localStorage.setItem("owlay_admin_token", nextTok);
                } catch {
                  // ignore
                }
                setAdminProfileModalOpen(false);
                setToast({
                  tone: "success",
                  text: tx(`已切换登录身份为「${nextProfile.name}」`, `Signed in as ${nextProfile.name}`),
                });
                void refreshAll(false);
              }}
            >
              {tx("保存并应用", "Save & Apply")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input
            label={tx("登录用户名（显示在右上角）", "Display Username (Top-Right)")}
            value={draftAdminName}
            onChange={(e) => setDraftAdminName(e.target.value)}
            placeholder="Admin 运营总管"
          />
          <Input
            label={tx("管理员邮箱", "Admin Email")}
            value={draftAdminEmail}
            onChange={(e) => setDraftAdminEmail(e.target.value)}
            placeholder="admin@owlay.ai"
          />
          <Input
            label={tx("身份角色徽章", "Role Title")}
            value={draftAdminRole}
            onChange={(e) => setDraftAdminRole(e.target.value)}
            placeholder="超级管理员"
          />
          <Input
            label={tx("Admin 鉴权令牌（留空使用本地默认令牌）", "Admin Token (leave blank for default)")}
            type="password"
            value={draftAdminToken}
            onChange={(e) => setDraftAdminToken(e.target.value)}
            placeholder="mtsec-admin-dev-token"
          />
        </div>
      </Modal>

      <Toast toast={toast} onClose={() => setToast(null)} />
    </>
  );
}
