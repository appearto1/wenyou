import React, { useEffect, useState } from "react";
import {
  ArrowRight,
  CheckCircle2,
  Cpu,
  Crown,
  EyeOff,
  Gift,
  GitBranch,
  KeyRound,
  Languages,
  LayoutDashboard,
  MessageSquare,
  Plus,
  RefreshCw,
  Settings,
  Share2,
  ShieldCheck,
  Sparkles,
  UserPlus,
  Wallet as WalletIcon,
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
  StatCard,
  Toast,
  formatMicroCredits,
  type ModalModelItem,
} from "@mtsec/ui";
import type { OverviewData, PortalKeyItem, SharerPolicy, UsageLogItem } from "./types";
import { PortalPlaygroundView } from "./views/PortalPlaygroundView";
import { PortalKeysQuickstartView, PortalModelsStudioView } from "./views/PortalModelsKeysStudioView";
import { PortalRoutingStudioView } from "./views/PortalRoutingStudioView";
import {
  PortalDevicesSettingsView,
  PortalEcosystemView,
  PortalPrivacyShieldView,
  PortalWalletBillingView,
} from "./views/PortalBillingSecurityView";

const API_BASE = (import.meta.env.VITE_API_BASE as string) || "http://127.0.0.1:8080";

export function PortalApp() {
  const { locale, toggleLocale, tx } = useI18n();
  const [token, setToken] = useState<string>(() => localStorage.getItem("mtsec_portal_token") || "");
  const [authMode, setAuthMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("demo@mtsec.dev");
  const [password, setPassword] = useState("demo123456");
  const [regName, setRegName] = useState("");
  const [authLoading, setAuthLoading] = useState(false);

  const [activeTab, setActiveTab] = useState("overview");
  const [routeSubTab, setRouteSubTab] = useState<"intent" | "middlewares" | "search_mcp">("intent");
  const [playgroundModel, setPlaygroundModel] = useState<string | null>(null);

  const [selectedWs, setSelectedWs] = useState("");
  const [overview, setOverview] = useState<OverviewData | null>(null);
  const [keys, setKeys] = useState<PortalKeyItem[]>([]);
  const [models, setModels] = useState<ModalModelItem[]>([]);
  const [plugins, setPlugins] = useState<PluginManifest[]>([]);
  const [sharerPolicy, setSharerPolicy] = useState<SharerPolicy>({
    default_sharer_bps: 8000,
    credit_swap_bonus_bps: 500,
    cooldown_hours: 72,
  });
  const [intentCfg, setIntentCfg] = useState<any>(null);
  const [middlewares, setMiddlewares] = useState<any[]>([]);
  const [maskingPolicy, setMaskingPolicy] = useState<any>(null);
  const [maskingAudit, setMaskingAudit] = useState<any[]>([]);
  const [searchProviders, setSearchProviders] = useState<any[]>([]);
  const [libraryItems, setLibraryItems] = useState<any[]>([]);
  const [userSettings, setUserSettings] = useState<any>(null);
  const [createdPlainKey, setCreatedPlainKey] = useState("");
  const [toast, setToast] = useState<{ tone: "info" | "success" | "warning" | "danger"; text: string } | null>(null);

  // 全局高频弹窗与抽屉
  const [redeemModalOpen, setRedeemModalOpen] = useState(false);
  const [redeemCode, setRedeemCode] = useState("MTSEC-WELCOME-50");
  const [swapModalOpen, setSwapModalOpen] = useState(false);
  const [logDetail, setLogDetail] = useState<UsageLogItem | null>(null);

  async function refreshAll(tok = token, wsId = selectedWs) {
    const [pub, cat, sp] = await Promise.all([
      apiRequest<{ models: ModalModelItem[] }>(API_BASE, "/api/v1/public/models").catch(() => ({ models: [] })),
      apiRequest<{ plugins: PluginManifest[] }>(API_BASE, "/api/v1/plugins/catalog").catch(() => ({ plugins: [] })),
      apiRequest<SharerPolicy>(API_BASE, "/api/v1/public/sharer-policy").catch(() => null),
    ]);
    setModels(pub.models || []);
    setPlugins(cat.plugins || []);
    if (sp) setSharerPolicy(sp);

    if (!tok) return;
    const qs = wsId ? `?workspace_id=${encodeURIComponent(wsId)}` : "";
    try {
      const [ov, ks, intent, mws, msk, spv, lib, gset] = await Promise.all([
        apiRequest<OverviewData>(API_BASE, `/api/v1/portal/overview${qs}`, { token: tok }),
        apiRequest<{ keys: PortalKeyItem[] }>(API_BASE, "/api/v1/portal/keys", { token: tok }),
        apiRequest<any>(API_BASE, "/api/v1/portal/intent", { token: tok }),
        apiRequest<{ middlewares: any[] }>(API_BASE, "/api/v1/portal/middlewares", { token: tok }),
        apiRequest<{ policy: any; audit: any[] }>(API_BASE, "/api/v1/portal/masking", { token: tok }),
        apiRequest<{ providers: any[] }>(API_BASE, "/api/v1/portal/search-providers", { token: tok }),
        apiRequest<{ items: any[] }>(API_BASE, "/api/v1/portal/library", { token: tok }),
        apiRequest<any>(API_BASE, "/api/v1/portal/settings", { token: tok }),
      ]);
      setOverview(ov);
      if (!wsId && ov.workspaces?.length) setSelectedWs(ov.workspaces[0].id);
      setKeys(ks.keys || []);
      setIntentCfg(intent);
      setMiddlewares(mws.middlewares || []);
      setMaskingPolicy(msk.policy || null);
      setMaskingAudit(msk.audit || []);
      setSearchProviders(spv.providers || []);
      setLibraryItems(lib.items || []);
      setUserSettings(gset);
    } catch {
      localStorage.removeItem("mtsec_portal_token");
      setToken("");
    }
  }

  useEffect(() => {
    void refreshAll();
  }, [token, selectedWs]);

  async function handleAuthSubmit(e: React.FormEvent) {
    e.preventDefault();
    setAuthLoading(true);
    try {
      if (authMode === "register") {
        const res = await apiRequest<{ token: string }>(API_BASE, "/api/v1/auth/register", {
          method: "POST",
          body: {
            email: email.trim(),
            display_name: regName.trim() || email.trim().split("@")[0],
            password,
          },
        });
        localStorage.setItem("mtsec_portal_token", res.token);
        setToken(res.token);
        setToast({ tone: "success", text: tx("注册成功！已自动赠送 5.0 体验积分。", "Account created with 5.0 welcome credits!") });
      } else {
        const res = await apiRequest<{ token: string }>(API_BASE, "/api/v1/auth/login", {
          method: "POST",
          body: { email: email.trim(), password },
        });
        localStorage.setItem("mtsec_portal_token", res.token);
        setToken(res.token);
      }
    } catch (err) {
      setToast({
        tone: "danger",
        text: err instanceof Error ? err.message : tx("认证失败，请核对邮箱与密码", "Authentication failed"),
      });
    } finally {
      setAuthLoading(false);
    }
  }

  // =========================================================================
  // 未登录态：OwlayAI 开发者登录 / 注册双模式 Studio 欢迎屏
  // =========================================================================
  if (!token) {
    return (
      <div className="grid min-h-screen grid-cols-1 bg-[#F4F6FA] lg:grid-cols-12 dark:bg-[#080A0F]">
        {/* 左侧品牌视觉展示 */}
        <div className="relative hidden flex-col justify-between overflow-hidden bg-gradient-to-br from-[#090D1A] via-[#121936] to-[#0C1224] p-12 text-white lg:col-span-7 lg:flex">
          <div className="pointer-events-none absolute -top-24 -right-24 h-96 w-96 rounded-full bg-indigo-500/20 blur-3xl" />
          <div className="pointer-events-none absolute -bottom-24 -left-24 h-96 w-96 rounded-full bg-cyan-500/15 blur-3xl" />

          <div className="relative z-10 flex items-center gap-3">
            <OwlayLogo size={44} variant="portal" animated />
            <div>
              <div className="text-lg font-extrabold tracking-tight">OwlayAI · {tx("猫头鹰智算", "Owl Compute")}</div>
              <div className="text-xs text-indigo-200/75">Built-In Magpie Core · Multi-Modal Developer Portal</div>
            </div>
          </div>

          <div className="relative z-10 max-w-2xl space-y-5">
            <div className="inline-flex items-center gap-2 rounded-full border border-indigo-400/30 bg-indigo-500/15 px-3.5 py-1 text-xs font-medium text-indigo-200">
              <Sparkles className="h-3.5 w-3.5" />
              {tx("全模态聚合（文本 / 视频 / 图像 / 音频）· 原生协议透传 · 双向隐私脱敏", "Multi-Modal · Native Pass-Through · Zero-Trust Masking")}
            </div>
            <h1 className="text-3xl leading-tight font-extrabold tracking-tight xl:text-4xl">
              {tx("猫头鹰全天候 AI 算力与开发控制台", "OwlayAI — 24/7 Neural Compute & Developer Studio")}
            </h1>
            <OwlayTopologyAnimation variant="portal" locale={locale} className="border-white/15 bg-slate-950/70" />
            <div className="grid grid-cols-3 gap-4">
              <div className="rounded-2xl border border-white/10 bg-white/5 p-3.5 backdrop-blur">
                <div className="font-mono text-xl font-extrabold text-cyan-300">99.95%</div>
                <div className="mt-1 text-xs text-slate-300">{tx("首字节前 429 瞬切容灾", "Pre-TTFT Failover")}</div>
              </div>
              <div className="rounded-2xl border border-white/10 bg-white/5 p-3.5 backdrop-blur">
                <div className="font-mono text-xl font-extrabold text-emerald-300">{Math.round(sharerPolicy.default_sharer_bps / 100)}%</div>
                <div className="mt-1 text-xs text-slate-300">{tx("P2P 共享实时高分成", "Live P2P Split")}</div>
              </div>
              <div className="rounded-2xl border border-white/10 bg-white/5 p-3.5 backdrop-blur">
                <div className="font-mono text-xl font-extrabold text-violet-300">Ed25519</div>
                <div className="mt-1 text-xs text-slate-300">{tx("签名插件库 + 零正文留存", "Signed Plugins & Privacy")}</div>
              </div>
            </div>
          </div>

          <div className="relative z-10 text-xs text-slate-400">
            {tx("支持 Claude Code · Codex · Cursor · OpenCode · OwlayAI Link 一键接入", "Native support for Claude Code · Codex · Cursor · OpenCode · OwlayAI Link")}
          </div>
        </div>

        {/* 右侧登录 / 注册卡片 */}
        <div className="flex flex-col justify-between p-8 lg:col-span-5 lg:p-14">
          <div className="flex items-center justify-between lg:justify-end">
            <div className="flex items-center gap-2 lg:hidden">
              <OwlayLogo size={32} variant="portal" />
              <span className="text-sm font-extrabold text-slate-900 dark:text-white">OwlayAI</span>
            </div>
            <Button size="sm" variant="secondary" onClick={toggleLocale}>
              <Languages className="h-3.5 w-3.5 text-indigo-500" />
              {locale === "zh" ? "中文 / EN" : "EN / 中文"}
            </Button>
          </div>

          <div className="mx-auto w-full max-w-md space-y-6">
            <div>
              <h2 className="text-2xl font-extrabold tracking-tight text-slate-900 dark:text-white">
                {authMode === "login"
                  ? tx("登录 OwlayAI 开发者工作台", "Sign In to OwlayAI Portal")
                  : tx("创建您的开发者算力账号", "Create Your Developer Account")}
              </h2>
              <p className="mt-1.5 text-sm text-slate-500 dark:text-slate-400">
                {authMode === "login"
                  ? tx("一站式管理 API 密钥、在线试聊、个人路由中间件与共享算力收益", "Manage keys, live chat, personal routing, privacy & P2P earnings")
                  : tx("免费注册立即获赠 5.0 体验积分，畅享全模态模型与零配置 Link 接入", "Sign up free and receive 5.0 welcome credits instantly")}
              </p>
            </div>

            <div className="rounded-2xl border border-slate-200/90 bg-white p-6 shadow-sm dark:border-slate-800 dark:bg-[#0E1118]">
              {/* 登录 / 注册切换 */}
              <div className="mb-5 inline-flex w-full rounded-xl bg-slate-100 p-1 dark:bg-slate-900">
                <button
                  type="button"
                  onClick={() => setAuthMode("login")}
                  className={`flex-1 cursor-pointer rounded-lg py-2 text-xs font-bold transition ${
                    authMode === "login" ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 dark:text-slate-400"
                  }`}
                >
                  {tx("账号登录", "Sign In")}
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setAuthMode("register");
                    if (email === "demo@mtsec.dev") {
                      setEmail("");
                      setPassword("");
                    }
                  }}
                  className={`inline-flex flex-1 cursor-pointer items-center justify-center gap-1 rounded-lg py-2 text-xs font-bold transition ${
                    authMode === "register" ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 dark:text-slate-400"
                  }`}
                >
                  <UserPlus className="h-3.5 w-3.5" /> {tx("免费注册", "Register")}
                </button>
              </div>

              <form onSubmit={handleAuthSubmit} className="space-y-4">
                {authMode === "register" && (
                  <Input
                    label={tx("显示昵称", "Display Name")}
                    value={regName}
                    onChange={(e) => setRegName(e.target.value)}
                    placeholder={tx("例如：极客猫头鹰", "e.g. Owl Dev")}
                  />
                )}
                <Input
                  label={tx("账号邮箱", "Email Address")}
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="you@example.com"
                />
                <Input
                  label={tx("登录密码", "Password")}
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••"
                />
                <Button type="submit" disabled={authLoading} className="w-full py-2.5">
                  {authLoading
                    ? tx("正在认证...", "Authenticating...")
                    : authMode === "login"
                      ? tx("立即登录工作台", "Sign In")
                      : tx("立即注册并领取 5 体验积分", "Register & Claim 5 Credits")}
                  <ArrowRight className="h-4 w-4" />
                </Button>
              </form>

              {authMode === "login" && (
                <div className="mt-4 flex flex-wrap items-center justify-between gap-2 rounded-xl bg-slate-50 px-3.5 py-2.5 text-xs text-slate-500 dark:bg-slate-950 dark:text-slate-400">
                  <span>{tx("体验账号：demo@mtsec.dev", "Demo: demo@mtsec.dev")}</span>
                  <button
                    type="button"
                    onClick={() => {
                      setEmail("demo@mtsec.dev");
                      setPassword("demo123456");
                    }}
                    className="cursor-pointer font-semibold text-indigo-600 hover:underline dark:text-indigo-400"
                  >
                    {tx("一键填充演示账号", "Fill Demo")}
                  </button>
                </div>
              )}
            </div>
          </div>

          <div className="text-center text-xs text-slate-400">
            OwlayAI 猫头鹰智算 · {tx("零正文留存隐私承诺", "Zero-Retention Privacy Guarantee")}
          </div>
        </div>
        <Toast toast={toast} onClose={() => setToast(null)} />
      </div>
    );
  }

  // =========================================================================
  // 已登录态：9 大模块 3 组精简高质感开发者工作台（1440×900 一屏无滚动）
  // =========================================================================
  const wallet = overview?.wallet;
  const sharedNodes = overview?.my_shared_nodes || [];
  const linkDevices = overview?.link_devices || [];
  const sharerPayouts = overview?.sharer_payouts || [];
  const recentUsage = overview?.recent_usage || [];
  const transactions = overview?.transactions || [];
  const readyChatModels = overview?.ready_chat_models || [];
  const allMemberTiers = overview?.all_member_tiers || [];
  const sampleKey = createdPlainKey || "sk-mt-your-api-key";
  const convertibleMicro = (wallet?.available_earnings_micro || 0) + (wallet?.pending_earnings_micro || 0);
  const splitPct = Math.round(sharerPolicy.default_sharer_bps / 100);
  const bonusPct = Math.round(sharerPolicy.credit_swap_bonus_bps / 100);
  const activeKeysCount = keys.filter((k) => !k.revoked).length;
  const activeMwCount = middlewares.filter((m) => m.enabled).length;

  const features: FeaturePlugin[] = [
    // ==================== 分组 1：核心工作台 ====================
    {
      id: "overview",
      group: tx("核心工作台", "Workspace"),
      label: tx("总览仪表盘", "Overview"),
      icon: <LayoutDashboard className="h-4 w-4" />,
      render: () => (
        <div className="space-y-6">
          {/* 顶部个性化算力指挥条 */}
          <div className="relative overflow-hidden rounded-2xl bg-gradient-to-r from-indigo-600 via-blue-600 to-cyan-600 p-6 text-white shadow-md">
            <div className="pointer-events-none absolute -top-12 -right-12 h-48 w-48 rounded-full bg-white/15 blur-2xl" />
            <div className="relative z-10 flex flex-wrap items-center justify-between gap-4">
              <div>
                <div className="flex flex-wrap items-center gap-2 text-xs font-medium text-indigo-100">
                  <span>{tx("OwlayAI 猫头鹰开发者算力中枢", "OwlayAI Personal Compute Hub")}</span>
                  {overview?.member_tier && (
                    <span className="inline-flex items-center gap-1 rounded-full bg-amber-400/25 px-2.5 py-0.5 text-[11px] font-bold text-amber-100 ring-1 ring-amber-300/40">
                      <Crown className="h-3 w-3" />
                      {locale === "zh" ? overview.member_tier.name : overview.member_tier.name_en}
                    </span>
                  )}
                </div>
                <h2 className="mt-1 text-2xl font-extrabold tracking-tight">
                  {tx(`你好，${overview?.account.display_name || "开发者"}`, `Welcome, ${overview?.account.display_name || "Developer"}`)}
                </h2>
                <p className="mt-1 text-xs text-indigo-100/90">
                  {overview?.member_tier
                    ? tx(
                        `会员专享折率：官稳池 ${Number(((overview.member_tier.group_discounts?.official ?? 1) * 10).toFixed(1))} 折 · 经济池 ${Number(((overview.member_tier.group_discounts?.economy ?? 1) * 10).toFixed(1))} 折 · 共享池 ${Number(((overview.member_tier.group_discounts?.community ?? 1) * 10).toFixed(1))} 折`,
                        `Member rates: Official ${Math.round((overview.member_tier.group_discounts?.official ?? 1) * 100)}% · Economy ${Math.round((overview.member_tier.group_discounts?.economy ?? 1) * 100)}% · Shared ${Math.round((overview.member_tier.group_discounts?.community ?? 1) * 100)}%`
                      )
                    : tx("一份积分通花全站文本、代码、视频、图像与语音模型。", "One balance across text, code, video, image & audio models.")}
                </p>
              </div>
              <div className="flex flex-wrap gap-2">
                <button
                  type="button"
                  onClick={() => setActiveTab("playground")}
                  className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-white px-4 py-2 text-xs font-bold text-indigo-700 shadow-xs transition hover:bg-indigo-50"
                >
                  <MessageSquare className="h-3.5 w-3.5" /> {tx("打开 AI 对话体验台", "Open AI Playground")}
                </button>
                <button
                  type="button"
                  onClick={() => setActiveTab("keys")}
                  className="cursor-pointer rounded-xl border border-white/30 bg-white/10 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-white/20"
                >
                  + {tx("签发 API 密钥", "New Key")}
                </button>
                <button
                  type="button"
                  onClick={() => setRedeemModalOpen(true)}
                  className="cursor-pointer rounded-xl border border-white/30 bg-white/10 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-white/20"
                >
                  {tx("卡密充值 / 升级", "Redeem Card")}
                </button>
              </div>
            </div>
          </div>

          {/* 4 格余额与算力概览 */}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard label={tx("永久可用积分", "Permanent Credits")} value={formatMicroCredits(wallet?.permanent_micro)} hint={tx("全站官稳 · 经济 · 共享池通花", "Valid on all pools")} icon={<WalletIcon className="h-4 w-4" />} tone="emerald" />
            <StatCard label={tx("活动 / 赠送积分", "Promo Credits")} value={formatMicroCredits(wallet?.promo_micro)} hint={tx("可用于官稳与经济池调用", "Platform pools ready")} icon={<Gift className="h-4 w-4" />} tone="sky" />
            <StatCard label={tx("共享算力收益", "Sharer Earnings")} value={formatMicroCredits(convertibleMicro)} hint={tx(`一键转积分立享 +${bonusPct}% 加成`, `+${bonusPct}% swap bonus`)} icon={<Share2 className="h-4 w-4" />} tone="violet" />
            <StatCard label={tx("活跃密钥 / Link 设备", "Keys / Devices")} value={`${activeKeysCount} / ${linkDevices.filter((d) => !d.revoked).length}`} hint={tx(`就绪直连模型 ${readyChatModels.length} 个`, `${readyChatModels.length} live chat models`)} icon={<Zap className="h-4 w-4" />} tone="indigo" />
          </div>

          {/* 双栏态势矩阵：左侧就绪实测模型速览 + 右侧个人防护与插件状态 */}
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
            <Card
              className="lg:col-span-8"
              title={tx("实时就绪可体验模型（内置 Magpie 核心加速）", "Live Ready Models (Embedded Magpie Core)")}
              subtitle={tx("点击任意模型立即进入「AI 对话体验台」体验零拷贝 SSE 流式输出", "Click any ready model for instant SSE streaming chat")}
              action={
                <Button size="sm" variant="ghost" onClick={() => setActiveTab("models")}>
                  {tx("查看全部模态与价格 →", "All Models →")}
                </Button>
              }
            >
              {readyChatModels.length === 0 ? (
                <div className="rounded-xl border border-dashed border-slate-200 p-6 text-center text-xs text-slate-500 dark:border-slate-800">
                  {tx("当前暂无在线直连席位，您可前往「多模态模型广场」查看全部支持模型及接入代码。", "Visit Model Plaza to view all models & SDK snippets.")}
                </div>
              ) : (
                <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                  {readyChatModels.slice(0, 6).map((rm) => (
                    <div key={rm.model_id} className="flex items-center justify-between gap-2 rounded-xl border border-slate-200/80 bg-slate-50/70 px-3.5 py-3 transition hover:border-indigo-300 dark:border-slate-800 dark:bg-slate-950">
                      <div className="min-w-0">
                        <div className="truncate font-mono text-xs font-bold text-slate-900 dark:text-white">{rm.model_id}</div>
                        <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-slate-500">
                          <span className="truncate">{rm.provider_name}</span>
                          {rm.embedded_core && <Badge tone="emerald">{tx("内置核心", "Core")}</Badge>}
                        </div>
                      </div>
                      <Button
                        size="sm"
                        variant="secondary"
                        className="shrink-0 whitespace-nowrap"
                        onClick={() => {
                          setPlaygroundModel(rm.model_id);
                          setActiveTab("playground");
                        }}
                      >
                        {tx("试聊", "Chat")}
                      </Button>
                    </div>
                  ))}
                </div>
              )}
            </Card>

            <Card
              className="lg:col-span-4"
              title={tx("个人护盾与智能工具态势", "Personal Shield & Tooling")}
              subtitle={tx("您名下的隔离配置均已加密持久化", "Your isolated Magpie workspace config")}
            >
              <div className="space-y-2.5 text-xs">
                <button type="button" onClick={() => setActiveTab("masking")} className="flex w-full cursor-pointer items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 transition hover:bg-indigo-50/60 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("双向隐私脱敏护盾", "Privacy Masking")}</span>
                  <Badge dot tone={maskingPolicy?.enabled ? "emerald" : "amber"}>{maskingPolicy?.enabled ? tx("保护中", "Active") : tx("已暂停", "Paused")}</Badge>
                </button>
                <button type="button" onClick={() => { setRouteSubTab("intent"); setActiveTab("routing"); }} className="flex w-full cursor-pointer items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 transition hover:bg-indigo-50/60 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("个人意图自动分流", "Intent Router")}</span>
                  <Badge tone="indigo">{(intentCfg?.rules || []).filter((r: any) => r.enabled).length} {tx("条规则", "rules")}</Badge>
                </button>
                <button type="button" onClick={() => { setRouteSubTab("middlewares"); setActiveTab("routing"); }} className="flex w-full cursor-pointer items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 transition hover:bg-indigo-50/60 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("个人网关中间件链", "Middlewares")}</span>
                  <Badge tone="emerald">{activeMwCount} / {middlewares.length}</Badge>
                </button>
                <button type="button" onClick={() => { setRouteSubTab("search_mcp"); setActiveTab("routing"); }} className="flex w-full cursor-pointer items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 transition hover:bg-indigo-50/60 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("搜索池与 MCP 资源", "Search & MCP")}</span>
                  <Badge tone="sky">{searchProviders.length + libraryItems.length}</Badge>
                </button>
                <button type="button" onClick={() => setActiveTab("wallet")} className="flex w-full cursor-pointer items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 transition hover:bg-indigo-50/60 dark:bg-slate-900/70">
                  <span className="text-slate-600 dark:text-slate-300">{tx("最近资金账变流水", "Wallet Txns")}</span>
                  <span className="font-mono font-bold text-slate-900 dark:text-white">{transactions.length}</span>
                </button>
              </div>
            </Card>
          </div>

          <OwlayTopologyAnimation variant="portal" locale={locale} />
        </div>
      ),
    },
    {
      id: "playground",
      group: tx("核心工作台", "Workspace"),
      label: tx("AI 对话体验台", "AI Playground"),
      icon: <MessageSquare className="h-4 w-4" />,
      badge: String(readyChatModels.length),
      badgeTone: readyChatModels.length > 0 ? "emerald" : "neutral",
      render: () => (
        <PortalPlaygroundView
          apiBase={API_BASE}
          token={token}
          readyModels={readyChatModels}
          initialModel={playgroundModel}
          onClearInitialModel={() => setPlaygroundModel(null)}
          onJumpToModels={() => setActiveTab("models")}
          setToast={setToast}
        />
      ),
    },
    {
      id: "models",
      group: tx("核心工作台", "Workspace"),
      label: tx("多模态模型广场", "Model Plaza"),
      icon: <Cpu className="h-4 w-4" />,
      badge: String(models.length),
      badgeTone: "indigo",
      render: () => (
        <PortalModelsStudioView
          apiBase={API_BASE}
          token={token}
          models={models}
          readyModels={readyChatModels}
          memberTier={overview?.member_tier}
          sampleKey={sampleKey}
          onTryInPlayground={(modelId) => {
            setPlaygroundModel(modelId);
            setActiveTab("playground");
          }}
          setToast={setToast}
        />
      ),
    },

    // ==================== 分组 2：密钥与智能路由 ====================
    {
      id: "keys",
      group: tx("密钥与智能路由", "Keys & Routing"),
      label: tx("密钥与一键接入", "Keys & Quickstart"),
      icon: <KeyRound className="h-4 w-4" />,
      badge: String(activeKeysCount),
      badgeTone: activeKeysCount > 0 ? "emerald" : "neutral",
      render: () => (
        <PortalKeysQuickstartView
          apiBase={API_BASE}
          token={token}
          workspaceId={selectedWs}
          userEmail={overview?.account.email || ""}
          keys={keys}
          models={models}
          createdPlainKey={createdPlainKey}
          onKeyCreated={setCreatedPlainKey}
          onRefresh={() => refreshAll()}
          setToast={setToast}
        />
      ),
    },
    {
      id: "routing",
      group: tx("密钥与智能路由", "Keys & Routing"),
      label: tx("路由、中间件与 MCP", "Routing & MCP"),
      icon: <GitBranch className="h-4 w-4" />,
      badge: String(activeMwCount),
      render: () => (
        <PortalRoutingStudioView
          apiBase={API_BASE}
          token={token}
          subTab={routeSubTab}
          onSubTabChange={setRouteSubTab}
          models={models}
          intentCfg={intentCfg}
          middlewares={middlewares}
          searchProviders={searchProviders}
          library={libraryItems}
          onRefresh={() => refreshAll()}
          setToast={setToast}
        />
      ),
    },

    // ==================== 分组 3：账单、安全与算力 ====================
    {
      id: "wallet",
      group: tx("账单、安全与算力", "Billing, Security & Edge"),
      label: tx("钱包、账单与日志", "Wallet & Logs"),
      icon: <WalletIcon className="h-4 w-4" />,
      badge: transactions.length > 0 ? String(transactions.length) : undefined,
      render: () => (
        <PortalWalletBillingView
          wallet={wallet}
          memberTier={overview?.member_tier}
          allTiers={allMemberTiers}
          transactions={transactions}
          recentUsage={recentUsage}
          sharerPayouts={sharerPayouts}
          swapBonusPct={bonusPct}
          onOpenRedeem={() => setRedeemModalOpen(true)}
          onOpenSwap={() => setSwapModalOpen(true)}
          onSelectLog={(r) => setLogDetail(r)}
        />
      ),
    },
    {
      id: "masking",
      group: tx("账单、安全与算力", "Billing, Security & Edge"),
      label: tx("隐私脱敏与安全", "Privacy Shield"),
      icon: <EyeOff className="h-4 w-4" />,
      badge: maskingPolicy?.enabled ? "ON" : "OFF",
      badgeTone: maskingPolicy?.enabled ? "emerald" : "amber",
      render: () => (
        <PortalPrivacyShieldView
          apiBase={API_BASE}
          token={token}
          policy={maskingPolicy}
          audit={maskingAudit}
          onRefresh={() => refreshAll()}
          setToast={setToast}
        />
      ),
    },
    {
      id: "ecosystem",
      group: tx("账单、安全与算力", "Billing, Security & Edge"),
      label: tx("共享算力与插件", "Edge & Plugins"),
      icon: <Share2 className="h-4 w-4" />,
      badge: `${splitPct}%`,
      badgeTone: "violet",
      render: () => (
        <PortalEcosystemView
          sharerPolicy={sharerPolicy}
          sharedNodes={sharedNodes}
          sharerPayouts={sharerPayouts}
          plugins={plugins}
          onOpenSwap={() => setSwapModalOpen(true)}
        />
      ),
    },
    {
      id: "settings",
      group: tx("账单、安全与算力", "Billing, Security & Edge"),
      label: tx("设备、账号与设置", "Devices & Settings"),
      icon: <Settings className="h-4 w-4" />,
      render: () => (
        <PortalDevicesSettingsView
          apiBase={API_BASE}
          token={token}
          account={overview?.account}
          linkDevices={linkDevices}
          settings={userSettings}
          onRefresh={() => refreshAll()}
          setToast={setToast}
        />
      ),
    },
  ];

  return (
    <>
      <AppShell
        brand="OwlayAI · 猫头鹰"
        subtitle={tx("开发者与算力收益控制台", "Developer & Sharer Portal")}
        brandLogo={<OwlayLogo size={36} variant="portal" animated />}
        accentGradient="from-indigo-600 via-blue-600 to-cyan-500"
        features={features}
        activeId={activeTab}
        onSelect={setActiveTab}
        capabilities={overview?.capabilities}
        topbarBadges={
          <Badge dot tone="emerald">
            <CheckCircle2 className="h-3 w-3" /> {tx("网关运行正常", "Gateway Healthy")}
          </Badge>
        }
        topbarRight={
          <div className="flex items-center gap-1.5">
            <Button size="sm" variant="secondary" onClick={() => setActiveTab("playground")}>
              <MessageSquare className="h-3.5 w-3.5" /> {tx("AI 体验台", "Playground")}
            </Button>
            <Button size="sm" variant="ghost" title={tx("刷新账户数据", "Refresh")} onClick={() => void refreshAll()}>
              <RefreshCw className="h-3.5 w-3.5" />
            </Button>
          </div>
        }
        sidebarFooter={
          <button
            type="button"
            onClick={() => setActiveTab("wallet")}
            className="w-full cursor-pointer rounded-xl border border-slate-200/80 bg-gradient-to-br from-white via-white to-cyan-50/40 px-3 py-2.5 text-left transition hover:border-indigo-300/80 dark:border-white/[0.08] dark:from-white/[0.04] dark:to-cyan-500/[0.05]"
          >
            <div className="flex items-center justify-between text-[11px] font-semibold text-slate-600 dark:text-slate-300">
              <span className="flex items-center gap-1.5">
                <WalletIcon className="h-3.5 w-3.5 text-indigo-500" />
                {tx("可用智算积分", "Available Credits")}
              </span>
              <span className="relative flex h-2 w-2">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                <span className="relative inline-flex h-2 w-2 rounded-full bg-emerald-500" />
              </span>
            </div>
            <div className="mt-1 flex items-baseline justify-between">
              <span className="font-mono text-sm font-extrabold tracking-tight text-slate-900 dark:text-white">
                {formatMicroCredits(wallet?.permanent_micro)}
              </span>
              <span className="text-[10px] font-semibold text-indigo-600 dark:text-indigo-400">
                {tx("充值 →", "Top up →")}
              </span>
            </div>
          </button>
        }
        user={{
          name:
            overview?.account?.display_name ||
            overview?.account?.email?.split("@")[0] ||
            tx("开发者用户", "Developer"),
          email: overview?.account?.email,
          roleLabel: overview?.member_tier
            ? locale === "zh"
              ? overview.member_tier.name
              : overview.member_tier.name_en
            : tx("认证开发者", "Developer"),
          roleTone:
            overview?.member_tier?.id === "svip"
              ? "violet"
              : overview?.member_tier?.id === "vip"
                ? "amber"
                : "indigo",
          onSwitchAccount: () => setActiveTab("settings"),
          onOpenSettings: () => setActiveTab("settings"),
          onSignOut: () => {
            localStorage.removeItem("mtsec_portal_token");
            setToken("");
          },
        }}
      />

      {/* 弹窗 1：卡密核销与 VIP / SVIP 升级 */}
      <Modal
        open={redeemModalOpen}
        onClose={() => setRedeemModalOpen(false)}
        size="md"
        title={tx("卡密充值 / VIP·SVIP 升级卡核销", "Redeem Credits / Member Upgrade Card")}
        subtitle={tx("实时到账并自动记录资金流水；会员升级卡将立即生效分组折率", "Credits apply immediately; tier cards upgrade discounts live")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setRedeemModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                try {
                  const res = await apiRequest<{ granted_tier?: string }>(API_BASE, "/api/v1/portal/billing/redeem", {
                    method: "POST",
                    token,
                    body: { workspace_id: selectedWs, code: redeemCode },
                  });
                  setRedeemModalOpen(false);
                  const tierMsg = res.granted_tier
                    ? tx(`，已实时升级为 ${res.granted_tier.toUpperCase()} 尊享会员！`, ` & upgraded to ${res.granted_tier.toUpperCase()}!`)
                    : tx("，积分已入账并写入资金台账！", " — credits added!");
                  setToast({ tone: "success", text: tx("卡密核销成功", "Redeemed") + tierMsg });
                  await refreshAll();
                } catch (err) {
                  setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("兑换失败", "Redeem failed") });
                }
              }}
            >
              {tx("确认核销", "Redeem Now")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input label={tx("卡密编号", "Redeem Code")} value={redeemCode} onChange={(e) => setRedeemCode(e.target.value)} />
          <div className="flex flex-wrap gap-1.5 text-[11px]">
            <span className="font-semibold text-slate-500">{tx("体验卡密：", "Try Demo Codes:")}</span>
            {["MTSEC-WELCOME-50", "OWLAY-VIP-2026", "OWLAY-SVIP-MAX"].map((code) => (
              <button
                key={code}
                type="button"
                onClick={() => setRedeemCode(code)}
                className="cursor-pointer rounded-lg border border-slate-200 bg-slate-50 px-2 py-0.5 font-mono font-semibold text-indigo-600 hover:border-indigo-300 hover:bg-indigo-50 dark:border-slate-700 dark:bg-slate-900 dark:text-indigo-300"
              >
                {code}
              </button>
            ))}
          </div>
        </div>
      </Modal>

      {/* 弹窗 2：共享收益转积分 */}
      <Modal
        open={swapModalOpen}
        onClose={() => setSwapModalOpen(false)}
        size="md"
        title={tx(`共享算力收益一键转永久积分（+${bonusPct}% 激励）`, `Swap Sharer Earnings → Credits (+${bonusPct}%)`)}
        footer={
          <>
            <Button variant="secondary" onClick={() => setSwapModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              disabled={convertibleMicro <= 0}
              onClick={async () => {
                await apiRequest(API_BASE, "/api/v1/portal/sharer/convert", {
                  method: "POST",
                  token,
                  body: { workspace_id: selectedWs, micro: convertibleMicro, include_pending: true },
                });
                setSwapModalOpen(false);
                setToast({ tone: "success", text: tx(`已转化为永久积分（含 +${bonusPct}% 加成）！`, "Swapped to permanent credits!") });
                await refreshAll();
              }}
            >
              {tx(`全部转化 (+${bonusPct}%)`, `Convert All (+${bonusPct}%)`)}
            </Button>
          </>
        }
      >
        <div className="space-y-3 text-xs">
          <div className="rounded-2xl bg-slate-50 p-4 dark:bg-slate-950">
            <div className="text-slate-500">{tx("当前可转化共享收益", "Convertible Earnings")}</div>
            <div className="mt-1 font-mono text-2xl font-extrabold text-violet-600">{formatMicroCredits(convertibleMicro)} {tx("积分", "credits")}</div>
            <div className="mt-1 font-mono text-[11px] font-semibold text-emerald-600">
              {tx(`转化后预计到账：${formatMicroCredits(Math.round(convertibleMicro * (1 + bonusPct / 100)))} 永久积分`, `Expected credit: ${formatMicroCredits(Math.round(convertibleMicro * (1 + bonusPct / 100)))}`)}
            </div>
          </div>
          <p className="text-slate-500">{tx("转化后即时到账，可用于调用全站文本、代码、视频、图像与语音模型，免等提现周期。", "Immediately spendable across all text, video, image & audio models.")}</p>
        </div>
      </Modal>

      {/* 抽屉：元数据调用日志详情 */}
      <Drawer open={Boolean(logDetail)} onClose={() => setLogDetail(null)} title={tx("请求元数据审计详情（零正文）", "Request Metadata Detail")} subtitle={logDetail?.request_id}>
        {logDetail && (
          <div className="space-y-4 text-xs">
            <div className="grid grid-cols-2 gap-3 rounded-xl bg-slate-50 p-4 dark:bg-slate-950">
              <div><span className="text-slate-500">{tx("模型：", "Model: ")}</span><strong>{logDetail.model}</strong></div>
              <div><span className="text-slate-500">{tx("线路池：", "Pool: ")}</span><strong>{logDetail.tier}</strong></div>
              <div><span className="text-slate-500">{tx("协议：", "Protocol: ")}</span><strong className="font-mono">{logDetail.ingress_protocol}</strong></div>
              <div><span className="text-slate-500">{tx("首字耗时：", "TTFT: ")}</span><strong className="font-mono">{logDetail.ttft_ms}ms</strong></div>
            </div>
            <div className="rounded-xl border border-slate-200 p-4 font-mono dark:border-slate-800">
              <div>Input Tokens: {logDetail.usage?.input_tokens}</div>
              <div className="text-emerald-600">Cache Read: {logDetail.usage?.cache_read_tokens}</div>
              <div>Output Tokens: {logDetail.usage?.output_tokens}</div>
              <div className="mt-2 border-t border-slate-200 pt-2 font-bold dark:border-slate-800">
                Total Charged: {formatMicroCredits(logDetail.breakdown?.total_micro)}
              </div>
            </div>
          </div>
        )}
      </Drawer>

      <Toast toast={toast} onClose={() => setToast(null)} />
    </>
  );
}
