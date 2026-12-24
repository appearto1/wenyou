import React, { useEffect, useMemo, useState } from "react";
import {
  Check,
  CheckCircle2,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  Flame,
  Globe,
  KeyRound,
  Layers,
  Lock,
  LogIn,
  Play,
  Plus,
  RefreshCw,
  Search,
  Server,
  ShieldCheck,
  Sparkles,
  Trash2,
  Users,
  Wifi,
  Zap,
} from "lucide-react";
import { apiRequest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  Modal,
  ProgressBar,
  Select,
  StatCard,
} from "@mtsec/ui";
import { PluginIcon } from "./MarketplaceView";
import { ErrorDiagnosisCard } from "./LivePlaygroundView";
import type {
  MarketplaceItem,
  MountedProviderView,
  PluginInspectResult,
  PluginOptionDef,
  ProviderAccount,
  ProviderWorkbenchSummary,
  RealPluginAuthSession,
  ToastSetter,
} from "../types";

const fmtUsers = (n?: number) => {
  if (!n) return "";
  if (n >= 1000) return `${(n / 1000).toFixed(n >= 10000 ? 0 : 1)}k`;
  return String(n);
};

function daysUntil(iso?: string): number | null {
  if (!iso) return null;
  const diff = new Date(iso).getTime() - Date.now();
  return Math.max(0, Math.ceil(diff / (24 * 3600 * 1000)));
}

function authBadgeInfo(authType?: string, tx?: (z: string, e: string) => string) {
  const t = tx || ((z: string) => z);
  switch (authType) {
    case "oauth":
      return { label: t("OAuth 已授权", "OAuth Authorized"), tone: "emerald" as const };
    case "device_code":
      return { label: t("设备码已登录", "Device Login"), tone: "violet" as const };
    case "cookie":
      return { label: t("会话 Cookie / Token", "Session Cookie"), tone: "amber" as const };
    case "local":
      return { label: t("本地零密钥", "Local No-Key"), tone: "sky" as const };
    default:
      return { label: t("API Key 已加密", "Encrypted API Key"), tone: "indigo" as const };
  }
}

function poolTierInfo(tier: string, tx: (z: string, e: string) => string) {
  if (tier === "community") return { label: tx("社区共享池", "Community"), tone: "violet" as const };
  if (tier === "economy") return { label: tx("峰谷经济池", "Economy"), tone: "sky" as const };
  return { label: tx("官稳主力池", "Official"), tone: "emerald" as const };
}

const POOL_STRATEGIES = [
  { id: "smart", zh: "smart · 智能优先", descZH: "优先消耗最快重置的配额窗口" },
  { id: "pace", zh: "pace · 均速平滑", descZH: "按 5h/7d 窗口匀速分摊防限流" },
  { id: "order", zh: "order · 主备顺序", descZH: "严格按优先级主备容灾切换" },
  { id: "rotate", zh: "rotate · 轮询均衡", descZH: "多账号均匀轮询分担高并发" },
  { id: "usage", zh: "usage · 余量优先", descZH: "优先派发给当前剩余额度最多账号" },
  { id: "sticky", zh: "sticky · 会话粘性", descZH: "同会话锁死单账号最大化缓存命中" },
];

export function ProvidersPoolView({
  apiBase,
  adminToken,
  providers,
  summary,
  marketItems,
  initialFocusPluginId,
  onClearInitialFocus,
  onOpenPlayground,
  onProvidersUpdated,
  onRefreshAll,
  onSyncMarketLive,
  syncingMarket,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  providers: MountedProviderView[];
  summary: ProviderWorkbenchSummary | null;
  marketItems: MarketplaceItem[];
  initialFocusPluginId?: string | null;
  onClearInitialFocus?: () => void;
  onOpenPlayground?: (channelId: string, model?: string) => void;
  onProvidersUpdated: (next: MountedProviderView[], nextSum: ProviderWorkbenchSummary) => void;
  onRefreshAll: () => Promise<void>;
  onSyncMarketLive?: () => Promise<void>;
  syncingMarket?: boolean;
  setToast: ToastSetter;
}) {
  const { locale, tx } = useI18n();

  // Left rail state
  const [railSearch, setRailSearch] = useState("");
  const [selectedPluginId, setSelectedPluginId] = useState<string>("");

  // Per-account probe / usage / checkin / sync / live chat-test state
  const [probeMap, setProbeMap] = useState<Record<string, { ok: boolean; latency_ms: number; status_code?: number; error?: string }>>({});
  const [seatActionMap, setSeatActionMap] = useState<
    Record<
      string,
      {
        tone: "emerald" | "indigo" | "amber" | "rose";
        title: string;
        detail: string;
        windows?: Array<{ name?: string; used?: number; total?: number; remaining?: number; pct?: number; resetsAt?: string }>;
      }
    >
  >({});
  const [seatBusyKey, setSeatBusyKey] = useState<string | null>(null);
  const [probingId, setProbingId] = useState<string | null>(null);
  const [batchProbing, setBatchProbing] = useState(false);

  // Per-provider native Magpie plugin options cache (e.g. WorkBuddy's `仅免费模型`)
  const [providerOptionsCache, setProviderOptionsCache] = useState<Record<string, PluginOptionDef[]>>({});
  const [savingOptionKey, setSavingOptionKey] = useState<string | null>(null);

  // Live Seat Chat Test Modal
  const [chatTestAcc, setChatTestAcc] = useState<ProviderAccount | null>(null);
  const [chatTestModel, setChatTestModel] = useState("");
  const [chatTestPrompt, setChatTestPrompt] = useState("请回复：OwlayAI 猫头鹰插件通道连接正常。");
  const [chatTestBusy, setChatTestBusy] = useState(false);
  const [chatTestRes, setChatTestRes] = useState<any | null>(null);

  // Modal 1: Mount from 170+ Magpie Provider Plugins (including ALL Magpie community plugins + custom npm/GitHub)
  const [pickerOpen, setPickerOpen] = useState(false);
  const [pickerTab, setPickerTab] = useState<"all" | "community" | "official">("all");
  const [pickerSearch, setPickerSearch] = useState("");
  const [customPkgSpec, setCustomPkgSpec] = useState("");
  const [mountingId, setMountingId] = useState<string | null>(null);

  // Modal 2: Unified Magpie Plugin Login & Credential Filling Modal
  const [authModalOpen, setAuthModalOpen] = useState(false);
  const [authModalTab, setAuthModalTab] = useState<"oauth" | "form">("oauth");
  const [editingAccount, setEditingAccount] = useState<ProviderAccount | null>(null);

  // Real Magpie Plugin Host OAuth / Login Flow state
  const [inspectLoading, setInspectLoading] = useState(false);
  const [inspectError, setInspectError] = useState<string | null>(null);
  const [inspectResult, setInspectResult] = useState<PluginInspectResult | null>(null);
  const [selectedSubProvider, setSelectedSubProvider] = useState<string>("");
  const [selectedMethodIdx, setSelectedMethodIdx] = useState<number>(0);
  const [promptValues, setPromptValues] = useState<Record<string, string>>({});
  const [oauthLabel, setOauthLabel] = useState("");
  const [oauthTier, setOauthTier] = useState("economy");
  const [oauthProxy, setOauthProxy] = useState("");
  const [activeSession, setActiveSession] = useState<RealPluginAuthSession | null>(null);
  const [authCodeInput, setAuthCodeInput] = useState("");
  const [oauthWarmup, setOauthWarmup] = useState(true);
  const [oauthBusy, setOauthBusy] = useState(false);
  const [oauthError, setOauthError] = useState<string | null>(null);
  const [copiedURL, setCopiedURL] = useState(false);

  // Manual Form (API Key / Cookie / Base URL / Models) state
  const [formName, setFormName] = useState("");
  const [formLabel, setFormLabel] = useState("");
  const [formIdentity, setFormIdentity] = useState("");
  const [formAuthType, setFormAuthType] = useState<"api_key" | "cookie" | "local">("api_key");
  const [formTier, setFormTier] = useState("official");
  const [formWire, setFormWire] = useState("openai_chat");
  const [formBaseURL, setFormBaseURL] = useState("");
  const [formProxy, setFormProxy] = useState("");
  const [formSecret, setFormSecret] = useState("");
  const [showSecret, setShowSecret] = useState(false);
  const [formModels, setFormModels] = useState("");
  const [formPriority, setFormPriority] = useState(10);
  const [formQuotaHours, setFormQuotaHours] = useState(5);
  const [formDailyWarmup, setFormDailyWarmup] = useState(false);
  const [formEnabled, setFormEnabled] = useState(true);
  const [formProbe, setFormProbe] = useState<{ ok: boolean; latency_ms: number; status_code?: number; error?: string } | null>(null);
  const [formProbing, setFormProbing] = useState(false);
  const [formSaving, setFormSaving] = useState(false);

  const selectedView: MountedProviderView | null = useMemo(() => {
    if (!providers.length) return null;
    return providers.find((p) => p.provider.plugin_id === selectedPluginId) || providers[0];
  }, [providers, selectedPluginId]);

  const mountedIdSet = useMemo(() => new Set(providers.map((p) => p.provider.plugin_id)), [providers]);

  const filteredRail = useMemo(() => {
    const q = railSearch.trim().toLowerCase();
    if (!q) return providers;
    return providers.filter((v) =>
      `${v.provider.name} ${v.provider.package} ${v.provider.plugin_id} ${(v.provider.models || []).join(" ")}`
        .toLowerCase()
        .includes(q)
    );
  }, [providers, railSearch]);

  const catalogProviders = useMemo(() => {
    const q = pickerSearch.trim().toLowerCase();
    return marketItems
      .filter((it) => it.category === "official_vendor" || it.category === "provider")
      .filter((it) => {
        if (pickerTab === "community") return it.category === "provider";
        if (pickerTab === "official") return it.category === "official_vendor";
        return true;
      })
      .filter((it) => {
        if (!q) return true;
        return `${it.name} ${it.package} ${it.description_zh} ${it.description} ${(it.models || []).join(" ")}`
          .toLowerCase()
          .includes(q);
      });
  }, [marketItems, pickerTab, pickerSearch]);

  // Automatically load native Magpie plugin switches (`auth.options`) when switching to a community plugin
  useEffect(() => {
    const mp = selectedView?.provider;
    if (!mp || !mp.package || mp.package.startsWith("magpie-builtin/")) return;
    if (providerOptionsCache[mp.plugin_id] !== undefined) return;
    let cancelled = false;
    void apiRequest<PluginInspectResult>(apiBase, "/api/v1/admin/providers/plugin/inspect", {
      method: "POST",
      adminToken,
      body: { plugin_id: mp.plugin_id, package: mp.package, force: false },
    })
      .then((res) => {
        if (cancelled) return;
        const mergedOpts: PluginOptionDef[] = [];
        const seen = new Set<string>();
        for (const p of res.providers || []) {
          for (const opt of p.options || []) {
            if (!seen.has(opt.key)) {
              seen.add(opt.key);
              mergedOpts.push(opt);
            }
          }
        }
        setProviderOptionsCache((prev) => ({ ...prev, [mp.plugin_id]: mergedOpts }));
      })
      .catch(() => {
        if (!cancelled) {
          setProviderOptionsCache((prev) => ({ ...prev, [mp.plugin_id]: [] }));
        }
      });
    return () => {
      cancelled = true;
    };
  }, [selectedView?.provider.plugin_id]);

  async function togglePluginOption(pluginId: string, optKey: string, nextVal: boolean) {
    setSavingOptionKey(`${pluginId}:${optKey}`);
    try {
      await apiRequest(apiBase, `/api/v1/admin/providers/${pluginId}/options`, {
        method: "PUT",
        adminToken,
        body: { options: { [optKey]: nextVal } },
      });
      setToast({
        tone: "success",
        text: tx(`已更新 Magpie 插件开关「${optKey}」= ${nextVal ? "开启" : "关闭"}`, `Updated plugin option ${optKey}`),
      });
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("保存插件开关失败", "Failed to save option") });
    } finally {
      setSavingOptionKey(null);
    }
  }

  // If navigated from Marketplace "选用为供应商", focus that mounted provider and pop the Login/Fill modal!
  useEffect(() => {
    if (!initialFocusPluginId) return;
    const found = providers.find((v) => v.provider.plugin_id === initialFocusPluginId);
    if (found) {
      setSelectedPluginId(found.provider.plugin_id);
      openAddAccountModal(found, found.provider.auth_mode === "oauth" ? "oauth" : "form");
      onClearInitialFocus?.();
    }
  }, [initialFocusPluginId, providers]);

  async function inspectRealPlugin(pluginId: string, pkg: string, force = false) {
    setInspectLoading(true);
    setInspectError(null);
    setInspectResult(null);
    setPromptValues({});
    try {
      const res = await apiRequest<PluginInspectResult>(apiBase, "/api/v1/admin/providers/plugin/inspect", {
        method: "POST",
        adminToken,
        body: { plugin_id: pluginId, package: pkg, force },
      });
      setInspectResult(res);
      if (res.builtin_api_key_only || !res.providers?.length) {
        setAuthModalTab("form");
      } else {
        // Prefer China edition if present (e.g. "workbuddy" over "workbuddy-ai", "qoder-cn" over "qoder")
        const cnPref =
          res.providers.find((p) => p.id === "workbuddy" || p.id.endsWith("-cn")) || res.providers[0];
        setSelectedSubProvider(cnPref.id);
        setSelectedMethodIdx(0);
      }
    } catch (err) {
      setInspectError(err instanceof Error ? err.message : tx("加载真实 Magpie 插件失败", "Failed to load real Magpie plugin"));
    } finally {
      setInspectLoading(false);
    }
  }

  // Live background auto-polling for `mode === "auto"` (exact Magpie browser sign-in experience!)
  useEffect(() => {
    if (!authModalOpen || !activeSession || activeSession.status !== "pending" || activeSession.mode !== "auto") {
      return;
    }
    let stopped = false;
    const poll = async () => {
      try {
        const res = await apiRequest<RealPluginAuthSession>(
          apiBase,
          `/api/v1/admin/providers/auth/poll/${encodeURIComponent(activeSession.session_id)}`,
          { adminToken }
        );
        if (stopped) return;
        if (res.status === "authorized") {
          if (res.providers && res.summary) {
            onProvidersUpdated(res.providers, res.summary);
          }
          setActiveSession(null);
          setAuthModalOpen(false);
          setToast({
            tone: "success",
            text: tx(
              `真实 Magpie 插件登录成功！「${res.channel?.name || res.provider_name}」已 AES-256-GCM 加密入池`,
              `Real Magpie plugin login succeeded! ${res.channel?.name || res.provider_name} added to pool`
            ),
          });
          await onRefreshAll();
        } else if (res.status === "failed" || res.status === "expired") {
          setActiveSession(res);
          setOauthError(res.error || tx("插件授权超时或失败，请重新发起", "Plugin authorization failed or expired"));
        }
      } catch {
        // keep polling quietly on transient hiccup
      }
    };
    const timer = window.setInterval(() => void poll(), 2000);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [authModalOpen, activeSession?.session_id, activeSession?.status, activeSession?.mode]);

  function openAddAccountModal(view: MountedProviderView, defaultTab: "oauth" | "form") {
    const mp = view.provider;
    const nextIdx = (view.accounts?.length || 0) + 1;
    setEditingAccount(null);
    setAuthModalTab(defaultTab);
    setActiveSession(null);
    setAuthCodeInput("");
    setOauthError(null);
    setCopiedURL(false);
    setOauthLabel(`${mp.plugin_id.split("-").slice(-1)[0] || "seat"}-${String(nextIdx).padStart(2, "0")}`);
    setOauthTier(mp.category === "official_vendor" ? "official" : "economy");
    setOauthProxy("");
    setOauthWarmup(mp.daily_warmup);

    setFormName(`${mp.name} #${String(nextIdx).padStart(2, "0")}`);
    setFormLabel(`seat-${String(nextIdx).padStart(2, "0")}`);
    setFormIdentity("");
    setFormAuthType(mp.auth_mode === "local" ? "local" : "api_key");
    setFormTier(mp.category === "official_vendor" ? "official" : "economy");
    setFormWire(mp.default_wire || "openai_chat");
    setFormBaseURL(mp.default_base_url || "https://api.openai.com/v1");
    setFormProxy("");
    setFormSecret("");
    setShowSecret(false);
    setFormModels((mp.models || ["*"]).join(", "));
    setFormPriority(nextIdx * 5);
    setFormQuotaHours(5);
    setFormDailyWarmup(mp.daily_warmup);
    setFormEnabled(true);
    setFormProbe(null);
    setAuthModalOpen(true);

    if (defaultTab === "oauth" && mp.package && !mp.package.startsWith("magpie-builtin/")) {
      void inspectRealPlugin(mp.plugin_id, mp.package, false);
    } else if (defaultTab === "oauth") {
      setInspectResult({ builtin_api_key_only: true, providers: [] });
      setAuthModalTab("form");
    }
  }

  function openEditAccountModal(view: MountedProviderView, acc: ProviderAccount) {
    setEditingAccount(acc);
    setAuthModalTab("form");
    setActiveSession(null);
    setFormName(acc.name);
    setFormLabel(acc.account_label || "");
    setFormIdentity(acc.auth_identity || "");
    setFormAuthType(acc.auth_type === "cookie" ? "cookie" : acc.auth_type === "local" ? "local" : "api_key");
    setFormTier(acc.tier || "official");
    setFormWire(acc.wire_protocol || view.provider.default_wire || "openai_chat");
    setFormBaseURL(acc.base_url || view.provider.default_base_url);
    setFormProxy(acc.proxy_url || "");
    setFormSecret("");
    setShowSecret(false);
    setFormModels(Object.keys(acc.model_mappings || {}).join(", "));
    setFormPriority(acc.priority || 10);
    setFormQuotaHours(acc.quota_window_hours || 0);
    setFormDailyWarmup(Boolean(acc.daily_warmup));
    setFormEnabled(acc.enabled);
    setFormProbe(null);
    setAuthModalOpen(true);
  }

  async function mountAndOpen(it: MarketplaceItem, openLoginImmediately: boolean) {
    setMountingId(it.id);
    try {
      const res = await apiRequest<{
        provider: MountedProviderView["provider"];
        providers: MountedProviderView[];
        summary: ProviderWorkbenchSummary;
      }>(apiBase, "/api/v1/admin/providers/mount", {
        method: "POST",
        adminToken,
        body: {
          plugin_id: it.id,
          package: it.package,
          name: it.name,
          icon: it.icon || "",
          icon_slug: it.icon_slug || "",
          category: it.category,
          auth_mode: it.auth_mode,
          models: it.models || [],
          default_base_url: it.default_base_url || "",
          default_wire: it.default_wire || "openai_chat",
          description_zh: it.description_zh || it.description || "",
          users_count: it.users_count || 0,
        },
      });
      onProvidersUpdated(res.providers || [], res.summary);
      setSelectedPluginId(it.id);
      setPickerOpen(false);
      setToast({
        tone: "success",
        text: tx(`已挂载 Magpie 插件「${it.name}」并同步云端签名！`, `Mounted Magpie plugin ${it.name}!`),
      });
      if (openLoginImmediately) {
        const mountedView = (res.providers || []).find((v) => v.provider.plugin_id === it.id);
        if (mountedView) {
          openAddAccountModal(mountedView, it.auth_mode === "oauth" ? "oauth" : "form");
        }
      }
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("挂载失败", "Mount failed") });
    } finally {
      setMountingId(null);
    }
  }

  async function updatePoolStrategy(strategy: string, dailyWarmup: boolean, autoSync: boolean) {
    if (!selectedView) return;
    try {
      await apiRequest(apiBase, `/api/v1/admin/providers/${selectedView.provider.plugin_id}/strategy`, {
        method: "PUT",
        adminToken,
        body: { pool_strategy: strategy, daily_warmup: dailyWarmup, auto_sync_models: autoSync },
      });
      setToast({
        tone: "success",
        text: tx(`已更新「${selectedView.provider.name}」多账号调度策略为 ${strategy}`, `Updated pool strategy to ${strategy}`),
      });
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("更新策略失败", "Failed to update strategy") });
    }
  }

  async function startRealOAuthSession() {
    if (!selectedView) return;
    setOauthBusy(true);
    setOauthError(null);
    try {
      const res = await apiRequest<RealPluginAuthSession>(apiBase, "/api/v1/admin/providers/auth/start", {
        method: "POST",
        adminToken,
        body: {
          plugin_id: selectedView.provider.plugin_id,
          package: selectedView.provider.package,
          provider_id: selectedSubProvider,
          method_index: selectedMethodIdx,
          inputs: promptValues,
          account_label: oauthLabel,
          tier: oauthTier,
          proxy_url: oauthProxy,
          daily_warmup: oauthWarmup,
        },
      });
      if (res.status === "authorized") {
        if (res.providers && res.summary) {
          onProvidersUpdated(res.providers, res.summary);
        }
        setAuthModalOpen(false);
        setActiveSession(null);
        setToast({
          tone: "success",
          text: tx(
            `插件登录成功！「${res.channel?.name || res.provider_name}」已 AES-256-GCM 加密入池`,
            `Logged in! ${res.channel?.name || res.provider_name} added to pool`
          ),
        });
        await onRefreshAll();
      } else {
        setActiveSession(res);
        setCopiedURL(false);
      }
    } catch (err) {
      setOauthError(err instanceof Error ? err.message : tx("启动真实 Magpie 插件登录失败", "Failed to start real plugin auth"));
    } finally {
      setOauthBusy(false);
    }
  }

  async function submitRealAuthCode() {
    if (!activeSession || !authCodeInput.trim()) return;
    setOauthBusy(true);
    setOauthError(null);
    try {
      const res = await apiRequest<RealPluginAuthSession>(apiBase, "/api/v1/admin/providers/auth/submit-code", {
        method: "POST",
        adminToken,
        body: {
          session_id: activeSession.session_id,
          code: authCodeInput.trim(),
        },
      });
      if (res.providers && res.summary) {
        onProvidersUpdated(res.providers, res.summary);
      }
      setAuthModalOpen(false);
      setActiveSession(null);
      setAuthCodeInput("");
      setToast({
        tone: "success",
        text: tx(
          `授权码校验通过！「${res.channel?.name || res.provider_name}」已 AES-256-GCM 加密入池`,
          `Authorized! ${res.channel?.name || res.provider_name} added to pool`
        ),
      });
      await onRefreshAll();
    } catch (err) {
      setOauthError(err instanceof Error ? err.message : tx("授权码校验失败", "Auth code exchange failed"));
    } finally {
      setOauthBusy(false);
    }
  }

  async function probeFormCreds() {
    setFormProbing(true);
    try {
      const res = await apiRequest<any>(apiBase, "/api/v1/admin/channels/probe", {
        method: "POST",
        adminToken,
        body: { base_url: formBaseURL, api_key: formSecret, wire_protocol: formWire },
      });
      setFormProbe(res);
    } catch (err) {
      setFormProbe({ ok: false, latency_ms: 0, error: err instanceof Error ? err.message : "probe error" });
    } finally {
      setFormProbing(false);
    }
  }

  async function saveManualAccount() {
    if (!selectedView) return;
    setFormSaving(true);
    try {
      const mappings: Record<string, string> = {};
      formModels
        .split(",")
        .map((m) => m.trim())
        .filter(Boolean)
        .forEach((m) => {
          mappings[m] = m;
        });
      const mp = selectedView.provider;
      await apiRequest(apiBase, "/api/v1/admin/channels", {
        method: "POST",
        adminToken,
        body: {
          id: editingAccount?.id || "",
          name: formName || `${mp.name} (${formLabel || "seat"})`,
          account_label: formLabel,
          driver_id: mp.category === "provider" ? "magpie_bridge" : "native_http",
          tier: formTier,
          wire_protocol: formWire,
          base_url: formBaseURL || mp.default_base_url,
          proxy_url: formProxy,
          api_key: formSecret,
          plugin_id: mp.plugin_id,
          plugin_package: mp.package,
          provider_name: mp.name,
          provider_icon: mp.icon || "",
          provider_icon_slug: mp.icon_slug || "",
          auth_type: editingAccount?.auth_type && !formSecret ? editingAccount.auth_type : formAuthType,
          auth_status: formSecret ? "configured" : editingAccount?.auth_status || "configured",
          auth_identity: formIdentity || formLabel,
          auth_region: selectedSubProvider.includes("ai") ? "global" : "cn",
          model_mappings: mappings,
          priority: Number(formPriority) || 10,
          weight: 100,
          max_concurrency: 128,
          daily_warmup: formDailyWarmup,
          quota_window_hours: Number(formQuotaHours) || 0,
          quota_used_pct: editingAccount?.quota_used_pct || 0,
          enabled: formEnabled,
        },
      });
      setAuthModalOpen(false);
      setToast({
        tone: "success",
        text: editingAccount
          ? tx(`已更新账号席位「${formName}」`, `Updated seat ${formName}`)
          : tx(`账号「${formName}」已加密入池并生效！`, `Account ${formName} encrypted & added to pool!`),
      });
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("保存账号失败", "Failed to save account") });
    } finally {
      setFormSaving(false);
    }
  }

  async function runSeatPluginAction(acc: ProviderAccount, kind: "usage" | "checkin" | "sync-models") {
    const busyId = `${acc.id}:${kind}`;
    setSeatBusyKey(busyId);
    try {
      const res = await apiRequest<any>(apiBase, `/api/v1/admin/channels/${acc.id}/${kind}`, {
        method: "POST",
        adminToken,
      });
      if (kind === "sync-models") {
        if (res.providers && res.summary) {
          onProvidersUpdated(res.providers, res.summary);
        }
        setSeatActionMap((prev) => ({
          ...prev,
          [acc.id]: {
            tone: res.supported === false ? "amber" : "emerald",
            title: tx(`同步模型完成（发现 ${res.count ?? (res.models?.length || 0)} 个模型）`, `Synced ${res.count ?? 0} models`),
            detail: Array.isArray(res.models) ? res.models.join(", ") : res.message || "",
          },
        }));
        setToast({ tone: "success", text: tx(`已从真实 Magpie 插件同步 ${res.count ?? 0} 个模型！`, `Synced ${res.count ?? 0} live models`) });
        await onRefreshAll();
      } else if (kind === "usage") {
        const u = res.usage;
        if (u?.error) {
          setSeatActionMap((prev) => ({
            ...prev,
            [acc.id]: {
              tone: u.signIn === "expired" ? "rose" : "amber",
              title: u.signIn === "expired" ? tx("登录已过期，请重新授权", "Sign-in Expired") : tx("配额查询提示", "Quota Notice"),
              detail: String(u.error),
            },
          }));
        } else if (u && Array.isArray(u.windows)) {
          const planName = u.plan ? `套餐：${u.plan}` : tx("实时配额查询成功", "Live Quota Loaded");
          const wins = u.windows.map((w: any) => {
            const total = Number(w.total ?? w.limit ?? 0);
            const used = Number(w.used ?? (total && w.remaining !== undefined ? total - Number(w.remaining) : 0));
            const remaining = Number(w.remaining ?? Math.max(0, total - used));
            const pct = typeof w.usedPercent === "number" ? w.usedPercent : total > 0 ? Math.min(100, (used / total) * 100) : 0;
            return {
              name: String(w.name || w.label || "配额窗口"),
              used,
              total,
              remaining,
              pct,
              resetsAt: w.resetsAt ? String(w.resetsAt) : "",
            };
          });
          setSeatActionMap((prev) => ({
            ...prev,
            [acc.id]: {
              tone: "indigo",
              title: planName,
              detail: wins.length === 0 ? tx("当前套餐无限制或未返回细分窗口（可正常调用）。", "No fixed quota window reported.") : "",
              windows: wins,
            },
          }));
        } else {
          setSeatActionMap((prev) => ({
            ...prev,
            [acc.id]: {
              tone: res.supported === false ? "amber" : "indigo",
              title: tx("实时配额查询（hooks.auth.usage）", "Live Plugin Usage"),
              detail: res.message || tx("已返回插件配额状态。", "Usage returned."),
            },
          }));
        }
      } else {
        const ck = res.result;
        const outcome = String(ck?.outcome || "");
        const ckTone =
          outcome === "claimed" || outcome === "ok" || outcome === "success"
            ? "emerald"
            : outcome === "already_claimed" || outcome === "ineligible"
              ? "amber"
              : res.supported === false
                ? "amber"
                : "indigo";
        const ckTitle =
          outcome === "claimed"
            ? tx("每日签到成功，已领取今日积分！", "Daily Check-in Claimed!")
            : outcome === "already_claimed"
              ? tx("今日已签到过，无需重复领取", "Already Checked In Today")
              : outcome === "ineligible"
                ? tx("当前账号不符合签到条件", "Check-in Ineligible")
                : tx("每日签到完成", "Daily Check-in Result");
        setSeatActionMap((prev) => ({
          ...prev,
          [acc.id]: {
            tone: ckTone,
            title: ckTitle,
            detail: String(ck?.message || ck?.detail || res.message || (ck ? JSON.stringify(ck) : "")),
          },
        }));
      }
    } catch (err) {
      setSeatActionMap((prev) => ({
        ...prev,
        [acc.id]: {
          tone: "rose",
          title: tx("插件钩子调用返回提示", "Plugin Hook Notice"),
          detail: err instanceof Error ? err.message : String(err),
        },
      }));
    } finally {
      setSeatBusyKey(null);
    }
  }

  function openSeatChatTest(acc: ProviderAccount) {
    const firstModel = Object.keys(acc.model_mappings || {}).find((m) => m && m !== "*") || "deepseek-v4.1-flash-free";
    setChatTestAcc(acc);
    setChatTestModel(firstModel);
    setChatTestRes(null);
  }

  async function executeSeatChatTest() {
    if (!chatTestAcc) return;
    setChatTestBusy(true);
    setChatTestRes(null);
    try {
      const res = await apiRequest<any>(apiBase, `/api/v1/admin/channels/${chatTestAcc.id}/chat-test`, {
        method: "POST",
        adminToken,
        body: { model: chatTestModel, prompt: chatTestPrompt },
      });
      setChatTestRes(res);
    } catch (err) {
      setChatTestRes({ ok: false, error: err instanceof Error ? err.message : "test failed" });
    } finally {
      setChatTestBusy(false);
    }
  }

  async function probeSingleAccount(acc: ProviderAccount) {
    setProbingId(acc.id);
    try {
      const res = await apiRequest<any>(apiBase, `/api/v1/admin/channels/${acc.id}/test`, {
        method: "POST",
        adminToken,
      });
      setProbeMap((prev) => ({ ...prev, [acc.id]: res }));
    } catch (err) {
      setProbeMap((prev) => ({
        ...prev,
        [acc.id]: { ok: false, latency_ms: 0, error: err instanceof Error ? err.message : "probe failed" },
      }));
    } finally {
      setProbingId(null);
    }
  }

  async function probeAllInSelected() {
    const accs = selectedView?.accounts || [];
    if (!selectedView || !accs.length) return;
    setBatchProbing(true);
    try {
      await Promise.all(accs.map((a) => probeSingleAccount(a)));
      setToast({ tone: "info", text: tx(`已完成 ${accs.length} 个席位批量测活`, `Probed ${accs.length} seats`) });
    } finally {
      setBatchProbing(false);
    }
  }

  async function refreshAccountAuth(acc: ProviderAccount) {
    try {
      await apiRequest(apiBase, `/api/v1/admin/channels/${acc.id}/refresh-auth`, {
        method: "POST",
        adminToken,
      });
      setToast({
        tone: "success",
        text: tx(`已为「${acc.name}」完成 OAuth 令牌续签（有效期重置为 30 天）`, `Refreshed OAuth session for ${acc.name}`),
      });
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("续签失败", "Refresh failed") });
    }
  }

  async function toggleAccountEnabled(acc: ProviderAccount) {
    try {
      await apiRequest(apiBase, "/api/v1/admin/channels", {
        method: "POST",
        adminToken,
        body: { ...acc, enabled: !acc.enabled },
      });
      setToast({
        tone: "info",
        text: tx(`账号「${acc.name}」已${acc.enabled ? "停用" : "启用"}`, `Toggled ${acc.name}`),
      });
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("切换状态失败", "Toggle failed") });
    }
  }

  async function deleteAccount(acc: ProviderAccount) {
    try {
      await apiRequest(apiBase, `/api/v1/admin/channels/${acc.id}`, { method: "DELETE", adminToken });
      setToast({ tone: "info", text: tx(`已从账号池移除「${acc.name}」`, `Removed ${acc.name}`) });
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("删除失败", "Delete failed") });
    }
  }

  async function unmountCurrentProvider() {
    if (!selectedView) return;
    try {
      await apiRequest(apiBase, `/api/v1/admin/providers/${selectedView.provider.plugin_id}?force=1`, {
        method: "DELETE",
        adminToken,
      });
      setToast({ tone: "info", text: tx(`已卸载供应商插件「${selectedView.provider.name}」`, `Unmounted ${selectedView.provider.name}`) });
      setSelectedPluginId("");
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("卸载失败", "Unmount failed") });
    }
  }

  const totalCatalogProviders = marketItems.filter((it) => it.category === "official_vendor" || it.category === "provider").length;
  const communityCatalogCount = marketItems.filter((it) => it.category === "provider").length;
  const officialCatalogCount = marketItems.filter((it) => it.category === "official_vendor").length;

  async function mountCustomCommunityPlugin() {
    const spec = customPkgSpec.trim();
    if (!spec) return;
    setMountingId("__custom__");
    try {
      const cleanID = spec
        .toLowerCase()
        .replace(/^@/, "")
        .replace(/^github:/, "")
        .replace(/[/: ]+/g, "-");
      const res = await apiRequest<{
        provider: MountedProviderView["provider"];
        providers: MountedProviderView[];
        summary: ProviderWorkbenchSummary;
      }>(apiBase, "/api/v1/admin/providers/mount", {
        method: "POST",
        adminToken,
        body: {
          plugin_id: cleanID,
          package: spec,
          name: spec.split("/").pop() || spec,
          category: "provider",
          auth_mode: "oauth",
          models: ["*"],
          default_wire: "openai_chat",
          description_zh: `通过自定义 Magpie 社区包地址挂载并签发：${spec}`,
        },
      });
      onProvidersUpdated(res.providers || [], res.summary);
      setSelectedPluginId(res.provider.plugin_id);
      setCustomPkgSpec("");
      setPickerOpen(false);
      setToast({
        tone: "success",
        text: tx(`已挂载自定义 Magpie 社区插件「${spec}」！`, `Mounted custom Magpie community plugin ${spec}!`),
      });
      const mv = (res.providers || []).find((v) => v.provider.plugin_id === res.provider.plugin_id);
      if (mv) openAddAccountModal(mv, "oauth");
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("挂载失败", "Mount failed") });
    } finally {
      setMountingId(null);
    }
  }

  return (
    <div className="space-y-5">
      {/* =====================================================================
          1. 顶部经营概览 KPI 栏
         ===================================================================== */}
      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label={tx("已挂载 Magpie 供应商插件", "Mounted Magpie Providers")}
          value={String(summary?.mounted_providers ?? providers.length)}
          hint={tx(`支持从 ${totalCatalogProviders} 个社区与官方插件库即选即用`, `Pick from ${totalCatalogProviders} community & built-in plugins`)}
          icon={<Layers className="h-4 w-4 text-indigo-600" />}
        />
        <StatCard
          label={tx("在线账号 / 密钥席位", "Active Account Seats")}
          value={`${summary?.active_accounts ?? 0} / ${summary?.total_accounts ?? 0}`}
          hint={tx(
            `OAuth/订阅登录 ${summary?.oauth_accounts ?? 0} · API Key ${summary?.api_key_accounts ?? 0}`,
            `OAuth ${summary?.oauth_accounts ?? 0} · API Key ${summary?.api_key_accounts ?? 0}`
          )}
          icon={<Users className="h-4 w-4 text-emerald-600" />}
        />
        <StatCard
          label={tx("模型供给覆盖 / 每日预热", "Models / Daily Warm-up")}
          value={`${summary?.models_covered ?? 0} ${tx("模型", "models")}`}
          hint={tx(`${summary?.warmup_accounts ?? 0} 个席位已开启 5h 窗口预热`, `${summary?.warmup_accounts ?? 0} seats with 5h warm-up`)}
          icon={<Flame className="h-4 w-4 text-amber-600" />}
        />
        <div className="flex flex-col justify-between rounded-2xl border border-indigo-200/80 bg-gradient-to-br from-indigo-600 via-violet-600 to-indigo-700 p-4 text-white shadow-sm">
          <div>
            <div className="flex items-center gap-1.5 text-xs font-bold">
              <Sparkles className="h-3.5 w-3.5 text-amber-300" />
              {tx("Magpie 供应商生态直连", "Magpie Provider Plugins")}
            </div>
            <p className="mt-1 text-[11px] leading-relaxed text-indigo-100">
              {tx(
                "直接选用 WorkBuddy / ZCode / Qoder / Trae / Anthropic / 火山方舟等插件，在此授权登录或填写多 Key 入池。",
                "Mount any Magpie provider plugin and sign in via OAuth/Device Flow or enter API Keys directly."
              )}
            </p>
          </div>
          <button
            type="button"
            onClick={() => {
              setPickerSearch("");
              setPickerTab("all");
              setPickerOpen(true);
            }}
            className="mt-3 inline-flex w-full cursor-pointer items-center justify-center gap-1.5 rounded-xl bg-white px-3 py-2 text-xs font-bold text-indigo-700 shadow-xs transition hover:bg-indigo-50 active:scale-[0.98]"
          >
            <Plus className="h-3.5 w-3.5" />
            {tx(`挂载 Magpie 供应商插件 (${totalCatalogProviders})`, `Mount Provider Plugin (${totalCatalogProviders})`)}
          </button>
        </div>
      </div>

      {/* =====================================================================
          2. 主从工作台：左栏 Magpie 插件列表 + 右栏账号池与插件登录区
         ===================================================================== */}
      <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
        {/* LEFT 4 COLS: Mounted Magpie Provider Plugins Rail */}
        <div className="xl:col-span-4">
          <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs dark:border-slate-800 dark:bg-slate-900">
            <div className="border-b border-slate-100 p-3.5 dark:border-slate-800">
              <div className="mb-2.5 flex items-center justify-between">
                <span className="text-xs font-bold text-slate-900 dark:text-white">
                  {tx(`已挂载供应商插件 (${providers.length})`, `Mounted Providers (${providers.length})`)}
                </span>
                <button
                  type="button"
                  onClick={() => setPickerOpen(true)}
                  className="inline-flex cursor-pointer items-center gap-1 rounded-lg bg-indigo-50 px-2 py-1 text-[11px] font-bold text-indigo-700 transition hover:bg-indigo-100 dark:bg-indigo-950/60 dark:text-indigo-300"
                >
                  <Plus className="h-3 w-3" /> {tx("添加插件", "Add")}
                </button>
              </div>
              <div className="relative">
                <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
                <input
                  value={railSearch}
                  onChange={(e) => setRailSearch(e.target.value)}
                  placeholder={tx("搜索已挂载插件或模型...", "Filter mounted plugins...")}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
                />
              </div>
            </div>

            <div className="max-h-[620px] divide-y divide-slate-100 overflow-y-auto dark:divide-slate-800/80">
              {filteredRail.map((v) => {
                const mp = v.provider;
                const railAccs = v.accounts || [];
                const isSel = selectedView?.provider.plugin_id === mp.plugin_id;
                const hasAccounts = railAccs.length > 0;
                return (
                  <button
                    key={mp.plugin_id}
                    type="button"
                    onClick={() => setSelectedPluginId(mp.plugin_id)}
                    className={`relative flex w-full cursor-pointer items-center gap-3 px-4 py-3.5 text-left transition ${
                      isSel
                        ? "bg-indigo-50/85 dark:bg-indigo-950/40"
                        : "hover:bg-slate-50/90 dark:hover:bg-slate-800/40"
                    }`}
                  >
                    {isSel && <span className="absolute top-2 bottom-2 left-0 w-1 rounded-r-full bg-indigo-600" />}
                    <PluginIcon name={mp.name} icon={mp.icon} iconSlug={mp.icon_slug} category={mp.category} size={38} />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center justify-between gap-1.5">
                        <span className="truncate text-xs font-bold text-slate-900 dark:text-white">{mp.name}</span>
                        {hasAccounts ? (
                          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-bold text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300">
                            <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                            {v.active_count}/{railAccs.length}
                          </span>
                        ) : (
                          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-amber-50 px-2 py-0.5 text-[10px] font-bold text-amber-700 dark:bg-amber-950/60 dark:text-amber-300">
                            {tx("待登录", "Sign In")}
                          </span>
                        )}
                      </div>
                      <div className="mt-0.5 truncate font-mono text-[10px] text-slate-400">{mp.package}</div>
                      <div className="mt-1.5 flex flex-wrap items-center gap-1">
                        <span
                          className={`rounded px-1.5 py-0.5 text-[9px] font-bold ${
                            mp.auth_mode === "oauth"
                              ? "bg-violet-50 text-violet-700 dark:bg-violet-950/50 dark:text-violet-300"
                              : "bg-sky-50 text-sky-700 dark:bg-sky-950/50 dark:text-sky-300"
                          }`}
                        >
                          {mp.auth_mode === "oauth" ? tx("支持插件登录", "OAuth Login") : tx("API Key", "API Key")}
                        </span>
                        <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[9px] text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                          {mp.pool_strategy}
                        </span>
                        {mp.users_count ? (
                          <span className="text-[9px] text-slate-400">{fmtUsers(mp.users_count)} {tx("人在用", "users")}</span>
                        ) : null}
                      </div>
                    </div>
                  </button>
                );
              })}

              {filteredRail.length === 0 && (
                <div className="p-6 text-center text-xs text-slate-400">
                  {tx("未找到已挂载插件，可点击右上角添加", "No mounted plugins match")}
                </div>
              )}
            </div>
          </div>
        </div>

        {/* RIGHT 8 COLS: Selected Magpie Provider Account Pool & Login Workbench */}
        <div className="space-y-4 xl:col-span-8">
          {selectedView ? (
            <>
              {/* Provider Plugin Header + Action Bar */}
              <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900">
                <div className="flex flex-wrap items-start justify-between gap-4">
                  <div className="flex min-w-0 flex-1 items-start gap-3.5">
                    <PluginIcon
                      name={selectedView.provider.name}
                      icon={selectedView.provider.icon}
                      iconSlug={selectedView.provider.icon_slug}
                      category={selectedView.provider.category}
                      size={50}
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-base font-extrabold text-slate-900 dark:text-white">
                          {selectedView.provider.name}
                        </h3>
                        <Badge tone={selectedView.provider.category === "official_vendor" ? "indigo" : "emerald"}>
                          {selectedView.provider.category === "official_vendor"
                            ? tx("Magpie 官方直连", "Built-in Vendor")
                            : tx("Magpie 社区插件", "Magpie Plugin")}
                        </Badge>
                        {selectedView.provider.auth_mode === "oauth" && (
                          <Badge tone="violet">{tx("支持 OAuth / 扫码 / 设备码登录", "OAuth & Device Login")}</Badge>
                        )}
                      </div>
                      <div className="mt-1 font-mono text-[11px] text-indigo-600 dark:text-indigo-400">
                        {selectedView.provider.package} · {selectedView.provider.default_base_url}
                      </div>
                      <p className="mt-1.5 text-xs leading-relaxed text-slate-600 dark:text-slate-400">
                        {selectedView.provider.description_zh}
                      </p>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <Button
                      size="sm"
                      variant="primary"
                      onClick={() => openAddAccountModal(selectedView, "oauth")}
                    >
                      <LogIn className="h-3.5 w-3.5" /> {tx("插件授权登录", "Plugin Login")}
                    </Button>
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => openAddAccountModal(selectedView, "form")}
                    >
                      <KeyRound className="h-3.5 w-3.5" /> {tx("填写 API Key / Token", "Add Key / Token")}
                    </Button>
                    {(selectedView.accounts || []).length > 0 && (
                      <Button size="sm" variant="ghost" onClick={probeAllInSelected} disabled={batchProbing}>
                        <Wifi className={`h-3.5 w-3.5 ${batchProbing ? "animate-pulse text-indigo-600" : ""}`} />
                        {tx("批量测活", "Probe All")}
                      </Button>
                    )}
                    <button
                      type="button"
                      onClick={unmountCurrentProvider}
                      title={tx("卸载此供应商插件", "Unmount Provider")}
                      className="cursor-pointer rounded-xl border border-slate-200 p-2 text-slate-400 transition hover:border-rose-300 hover:bg-rose-50 hover:text-rose-600 dark:border-slate-700 dark:hover:bg-rose-950/40"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>

                {/* Native Magpie Plugin Options Switches (e.g. WorkBuddy `仅免费模型`) */}
                {(providerOptionsCache[selectedView.provider.plugin_id] || []).length > 0 && (
                  <div className="mt-3.5 rounded-xl border border-indigo-200/70 bg-indigo-50/40 p-3.5 dark:border-indigo-900/60 dark:bg-indigo-950/20">
                    <div className="mb-2 flex items-center justify-between">
                      <span className="text-xs font-bold text-indigo-900 dark:text-indigo-200">
                        {tx("Magpie 插件原生开关（auth.options）", "Native Magpie Plugin Options")}
                      </span>
                      <span className="font-mono text-[10px] text-indigo-500">
                        {selectedView.provider.package}
                      </span>
                    </div>
                    <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                      {(providerOptionsCache[selectedView.provider.plugin_id] || []).map((opt) => {
                        const savedVal = selectedView.provider.plugin_options?.[opt.key];
                        const checked = savedVal !== undefined ? Boolean(savedVal) : Boolean(opt.default);
                        const busy = savingOptionKey === `${selectedView.provider.plugin_id}:${opt.key}`;
                        return (
                          <label
                            key={opt.key}
                            className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-indigo-100 bg-white/90 p-2.5 text-xs transition hover:border-indigo-300 dark:border-indigo-900/50 dark:bg-slate-900/80"
                          >
                            <input
                              type="checkbox"
                              disabled={busy}
                              checked={checked}
                              onChange={(e) => void togglePluginOption(selectedView.provider.plugin_id, opt.key, e.target.checked)}
                              className="mt-0.5 h-4 w-4 shrink-0 accent-indigo-600"
                            />
                            <div className="min-w-0">
                              <div className="font-semibold text-slate-900 dark:text-white">
                                {locale === "zh" ? opt.label : opt.label_en || opt.label}
                              </div>
                              {opt.description && (
                                <p className="mt-0.5 text-[11px] leading-relaxed text-slate-500">
                                  {locale === "zh" ? opt.description : opt.description_en || opt.description}
                                </p>
                              )}
                            </div>
                          </label>
                        );
                      })}
                    </div>
                  </div>
                )}

                {/* Multi-Account Pool Strategy Strip (Magpie「多账号 / 多 Key」调度策略) */}
                <div className="mt-4 rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-950/60">
                  <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-bold text-slate-700 dark:text-slate-200">
                      {tx("多账号 / 多 Key 池化调度策略", "Multi-Account Pool Strategy")}
                    </span>
                    <div className="flex flex-wrap items-center gap-4 text-[11px]">
                      <label className="flex cursor-pointer items-center gap-1.5 font-medium text-slate-600 dark:text-slate-300">
                        <input
                          type="checkbox"
                          checked={selectedView.provider.daily_warmup}
                          onChange={(e) =>
                            void updatePoolStrategy(
                              selectedView.provider.pool_strategy,
                              e.target.checked,
                              selectedView.provider.auto_sync_models
                            )
                          }
                          className="h-3.5 w-3.5 accent-indigo-600"
                        />
                        <Flame className="h-3.5 w-3.5 text-amber-500" />
                        {tx("每日定时预热 (5h 窗口)", "Daily Warm-up")}
                      </label>
                      <label className="flex cursor-pointer items-center gap-1.5 font-medium text-slate-600 dark:text-slate-300">
                        <input
                          type="checkbox"
                          checked={selectedView.provider.auto_sync_models}
                          onChange={(e) =>
                            void updatePoolStrategy(
                              selectedView.provider.pool_strategy,
                              selectedView.provider.daily_warmup,
                              e.target.checked
                            )
                          }
                          className="h-3.5 w-3.5 accent-indigo-600"
                        />
                        {tx("自动同步插件模型", "Auto-Sync Models")}
                      </label>
                    </div>
                  </div>
                  <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-3 lg:grid-cols-6">
                    {POOL_STRATEGIES.map((st) => {
                      const active = selectedView.provider.pool_strategy === st.id;
                      return (
                        <button
                          key={st.id}
                          type="button"
                          onClick={() =>
                            void updatePoolStrategy(
                              st.id,
                              selectedView.provider.daily_warmup,
                              selectedView.provider.auto_sync_models
                            )
                          }
                          title={st.descZH}
                          className={`cursor-pointer rounded-xl border px-2.5 py-1.5 text-left text-[11px] font-semibold transition active:scale-[0.98] ${
                            active
                              ? "border-indigo-500 bg-indigo-600 text-white shadow-xs"
                              : "border-slate-200 bg-white text-slate-600 hover:border-indigo-300 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300"
                          }`}
                        >
                          {st.zh}
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>

              {/* Account Seats Area */}
              {(selectedView.accounts || []).length === 0 ? (
                <div className="rounded-2xl border-2 border-dashed border-slate-200 bg-white p-8 text-center dark:border-slate-800 dark:bg-slate-900">
                  <div className="mx-auto mb-3 flex justify-center">
                    <PluginIcon
                      name={selectedView.provider.name}
                      icon={selectedView.provider.icon}
                      iconSlug={selectedView.provider.icon_slug}
                      category={selectedView.provider.category}
                      size={54}
                    />
                  </div>
                  <h4 className="text-sm font-bold text-slate-900 dark:text-white">
                    {tx(
                      `尚未在「${selectedView.provider.name}」下登录或填写任何账号`,
                      `No accounts signed in for ${selectedView.provider.name} yet`
                    )}
                  </h4>
                  <p className="mx-auto mt-1.5 max-w-md text-xs text-slate-500">
                    {tx(
                      "你可以直接通过该 Magpie 插件发起 OAuth / 设备码授权登录，或手动填写 API Key / Cookie 接入多个席位进行自动池化与 429 容灾。",
                      "Sign in directly via this Magpie plugin's OAuth/Device Flow or enter API Keys/Cookies to pool multiple seats."
                    )}
                  </p>
                  <div className="mt-5 flex flex-wrap justify-center gap-3">
                    <Button onClick={() => openAddAccountModal(selectedView, "oauth")}>
                      <LogIn className="h-4 w-4" /> {tx("立即插件授权登录 (OAuth / 设备码)", "Sign In with Plugin")}
                    </Button>
                    <Button variant="secondary" onClick={() => openAddAccountModal(selectedView, "form")}>
                      <KeyRound className="h-4 w-4" /> {tx("手动填写 API Key / Cookie", "Fill API Key / Cookie")}
                    </Button>
                  </div>
                </div>
              ) : (
                <div className="space-y-3">
                  <div className="flex items-center justify-between px-1">
                    <span className="text-xs font-bold text-slate-700 dark:text-slate-300">
                      {tx(
                        `已入池账号席位 (${(selectedView.accounts || []).length}) · 已启用 ${selectedView.active_count} 个`,
                        `Pooled Accounts (${(selectedView.accounts || []).length}) · ${selectedView.active_count} Active`
                      )}
                    </span>
                    <span className="flex items-center gap-1 text-[11px] text-emerald-600 dark:text-emerald-400">
                      <Lock className="h-3 w-3" /> {tx("所有密钥与 OAuth 令牌均经 AES-256-GCM 加密落库", "All secrets AES-256-GCM encrypted")}
                    </span>
                  </div>

                  {(selectedView.accounts || []).map((acc) => {
                    const ab = authBadgeInfo(acc.auth_type, tx);
                    const pt = poolTierInfo(acc.tier, tx);
                    const probe = probeMap[acc.id];
                    const remDays = daysUntil(acc.token_expires_at);
                    const isOAuthLike = acc.auth_type === "oauth" || acc.auth_type === "device_code" || acc.auth_type === "cookie";
                    return (
                      <div
                        key={acc.id}
                        className={`rounded-2xl border bg-white p-4 shadow-xs transition dark:bg-slate-900 ${
                          acc.enabled
                            ? "border-slate-200/90 hover:border-indigo-300 dark:border-slate-800"
                            : "border-slate-200/60 opacity-65 dark:border-slate-800"
                        }`}
                      >
                        <div className="flex flex-wrap items-start justify-between gap-3">
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="text-sm font-bold text-slate-900 dark:text-white">{acc.name}</span>
                              <Badge tone={ab.tone}>{ab.label}</Badge>
                              <Badge tone={pt.tone}>{pt.label}</Badge>
                              {acc.auth_region && (
                                <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                                  {acc.auth_region === "cn" ? "CN 国内版" : acc.auth_region === "team" ? "TEAM 团队" : "GLOBAL 国际"}
                                </span>
                              )}
                              {acc.daily_warmup && (
                                <Badge tone="amber">
                                  <Flame className="h-3 w-3" /> {tx("每日预热", "Warm-up")}
                                </Badge>
                              )}
                              {acc.proxy_url && <Badge tone="sky">{tx("独立代理", "Proxy")}</Badge>}
                            </div>

                            <div className="mt-1.5 flex flex-wrap items-center gap-3 text-[11px] text-slate-500">
                              {acc.auth_identity && (
                                <span className="font-mono font-semibold text-slate-700 dark:text-slate-300">
                                  {acc.auth_identity}
                                </span>
                              )}
                              {acc.credential_hint && (
                                <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] dark:bg-slate-800">
                                  {acc.credential_hint}
                                </span>
                              )}
                              <span className="font-mono">{acc.wire_protocol}</span>
                              <span>{tx("优先级", "Pri")} #{acc.priority}</span>
                              {remDays !== null && (
                                <span className="text-emerald-600 dark:text-emerald-400">
                                  {tx(`令牌自动续期 · 剩 ${remDays} 天`, `Token valid ${remDays}d`)}
                                </span>
                              )}
                            </div>
                          </div>

                          <div className="flex items-center gap-2">
                            <button
                              type="button"
                              onClick={() => void toggleAccountEnabled(acc)}
                              className="cursor-pointer"
                            >
                              <Badge dot tone={acc.enabled ? "emerald" : "neutral"}>
                                {acc.enabled ? tx("接单中", "Active") : tx("已暂停", "Paused")}
                              </Badge>
                            </button>
                          </div>
                        </div>

                        {/* Models & Quota Window */}
                        <div className="mt-3 grid grid-cols-1 items-center gap-3 md:grid-cols-12">
                          <div className="flex flex-wrap gap-1 md:col-span-7">
                            {Object.keys(acc.model_mappings || {}).map((m) => (
                              <span
                                key={m}
                                className="rounded-md bg-slate-100 px-2 py-0.5 font-mono text-[10px] font-medium text-slate-700 dark:bg-slate-800 dark:text-slate-300"
                              >
                                {m}
                              </span>
                            ))}
                          </div>
                          {acc.quota_window_hours > 0 && (
                            <div className="space-y-1 text-[11px] md:col-span-5">
                              <div className="flex justify-between text-slate-500">
                                <span>{tx(`${acc.quota_window_hours}h 配额窗口`, `${acc.quota_window_hours}h Quota`)}</span>
                                <span className="font-mono font-semibold">
                                  {tx("已用", "Used")} {(acc.quota_used_pct || 0).toFixed(1)}%
                                </span>
                              </div>
                              <ProgressBar
                                value={Math.min(100, acc.quota_used_pct || 0)}
                                tone={(acc.quota_used_pct || 0) >= 85 ? "rose" : (acc.quota_used_pct || 0) >= 60 ? "amber" : "emerald"}
                              />
                            </div>
                          )}
                        </div>

                        {/* Probe Result Banner */}
                        {probe && (
                          <div
                            className={`mt-3 rounded-xl px-3 py-2 text-xs font-medium ${
                              probe.ok
                                ? "bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300"
                                : "bg-rose-50 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300"
                            }`}
                          >
                            {probe.ok
                              ? tx(`连通正常 · HTTP ${probe.status_code} · 延迟 ${probe.latency_ms}ms`, `Reachable · HTTP ${probe.status_code} · ${probe.latency_ms}ms`)
                              : tx(`探测异常 (${probe.latency_ms}ms)：${probe.error || "unreachable"}`, `Failed (${probe.latency_ms}ms): ${probe.error}`)}
                          </div>
                        )}

                        {/* Real Magpie Plugin Hook Feedback (formatted Chinese Quota Bars / Check-in / Sync) */}
                        {seatActionMap[acc.id] && (
                          <div
                            className={`mt-2.5 rounded-xl border px-3.5 py-2.5 text-xs ${
                              seatActionMap[acc.id].tone === "emerald"
                                ? "border-emerald-200 bg-emerald-50/70 text-emerald-900 dark:border-emerald-900 dark:bg-emerald-950/30 dark:text-emerald-200"
                                : seatActionMap[acc.id].tone === "indigo"
                                  ? "border-indigo-200 bg-indigo-50/60 text-indigo-900 dark:border-indigo-900 dark:bg-indigo-950/30 dark:text-indigo-200"
                                  : seatActionMap[acc.id].tone === "amber"
                                    ? "border-amber-200 bg-amber-50/70 text-amber-900 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-200"
                                    : "border-rose-200 bg-rose-50/70 text-rose-900 dark:border-rose-900 dark:bg-rose-950/30 dark:text-rose-200"
                            }`}
                          >
                            <div className="font-semibold">{seatActionMap[acc.id].title}</div>
                            {seatActionMap[acc.id].detail && (
                              <div className="mt-0.5 break-words text-[11px] opacity-90">
                                {seatActionMap[acc.id].detail}
                              </div>
                            )}
                            {seatActionMap[acc.id].windows && seatActionMap[acc.id].windows!.length > 0 && (
                              <div className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2">
                                {seatActionMap[acc.id].windows!.map((w, i) => (
                                  <div key={i} className="rounded-lg bg-white/80 p-2 dark:bg-slate-900/70">
                                    <div className="mb-1 flex items-center justify-between text-[11px]">
                                      <span className="font-medium text-slate-700 dark:text-slate-200">{w.name}</span>
                                      <span className="font-mono font-semibold text-slate-900 dark:text-white">
                                        {w.total ? `${w.remaining} / ${w.total}` : `${(w.pct || 0).toFixed(1)}%`}
                                      </span>
                                    </div>
                                    <ProgressBar
                                      value={Math.min(100, w.pct || 0)}
                                      tone={(w.pct || 0) >= 85 ? "rose" : (w.pct || 0) >= 60 ? "amber" : "emerald"}
                                    />
                                  </div>
                                ))}
                              </div>
                            )}
                          </div>
                        )}

                        {/* Row Actions: Clean 2-tier Primary + Utility layout */}
                        <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
                          <div className="flex flex-wrap items-center gap-2">
                            {onOpenPlayground ? (
                              <Button
                                size="sm"
                                variant="primary"
                                onClick={() => {
                                  const m0 = Object.keys(acc.model_mappings || {}).find((m) => m && m !== "*");
                                  onOpenPlayground(acc.id, m0);
                                }}
                              >
                                <Zap className="h-3.5 w-3.5" /> {tx("进入流式对话实测", "Open Live Playground")}
                              </Button>
                            ) : (
                              <Button size="sm" variant="primary" onClick={() => openSeatChatTest(acc)}>
                                <Zap className="h-3.5 w-3.5" /> {tx("快速实测", "Quick Test")}
                              </Button>
                            )}
                            {acc.driver_id === "magpie_bridge" && (
                              <Button
                                size="sm"
                                variant="secondary"
                                disabled={seatBusyKey === `${acc.id}:sync-models`}
                                onClick={() => void runSeatPluginAction(acc, "sync-models")}
                              >
                                <Sparkles className="h-3.5 w-3.5" />
                                {seatBusyKey === `${acc.id}:sync-models` ? tx("同步中...", "Syncing...") : tx("同步模型", "Sync Models")}
                              </Button>
                            )}
                          </div>

                          <div className="flex flex-wrap items-center gap-1.5">
                            {acc.driver_id === "magpie_bridge" && (
                              <>
                                <Button
                                  size="sm"
                                  variant="ghost"
                                  disabled={seatBusyKey === `${acc.id}:usage`}
                                  onClick={() => void runSeatPluginAction(acc, "usage")}
                                >
                                  {seatBusyKey === `${acc.id}:usage` ? tx("查询中...", "...") : tx("查配额", "Usage")}
                                </Button>
                                <Button
                                  size="sm"
                                  variant="ghost"
                                  disabled={seatBusyKey === `${acc.id}:checkin`}
                                  onClick={() => void runSeatPluginAction(acc, "checkin")}
                                >
                                  {seatBusyKey === `${acc.id}:checkin` ? tx("签到中...", "...") : tx("每日签到", "Check-in")}
                                </Button>
                              </>
                            )}
                            <Button size="sm" variant="ghost" onClick={() => openSeatChatTest(acc)}>
                              <Play className="h-3.5 w-3.5" /> {tx("单轮快测", "Ping")}
                            </Button>
                            {isOAuthLike && (
                              <Button size="sm" variant="ghost" onClick={() => void refreshAccountAuth(acc)}>
                                <RefreshCw className="h-3.5 w-3.5" /> {tx("续签", "Renew")}
                              </Button>
                            )}
                            <Button size="sm" variant="ghost" onClick={() => openEditAccountModal(selectedView, acc)}>
                              {tx("编辑", "Edit")}
                            </Button>
                            <Button size="sm" variant="ghost" onClick={() => void deleteAccount(acc)} className="text-rose-500 hover:bg-rose-50 hover:text-rose-600">
                              <Trash2 className="h-3.5 w-3.5" />
                            </Button>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </>
          ) : (
            <EmptyState
              title={tx("尚未挂载任何 Magpie 供应商插件", "No Magpie provider plugins mounted")}
              description={tx("点击左侧或顶部按钮，从 170+ Magpie 社区与官方插件库中直接挑选挂载并登录账号。", "Click Mount Provider Plugin to pick from 170+ Magpie providers.")}
            />
          )}
        </div>
      </div>

      {/* =====================================================================
          MODAL 1: 从 170+ Magpie 供应商插件库挂载
         ===================================================================== */}
      <Modal
        open={pickerOpen}
        onClose={() => setPickerOpen(false)}
        size="2xl"
        title={tx(`从 Magpie 供应商插件库挂载 (${totalCatalogProviders})`, `Mount Magpie Provider Plugin (${totalCatalogProviders})`)}
        subtitle={tx(
          "涵盖全部真实 Magpie 社区订阅插件（WorkBuddy / ZCode / Qoder / Trae / Antigravity / Kimi 等）与 35 个官方直连厂商；挂载后可直接在此登录账号或填写密钥。",
          "All real Magpie community subscription plugins + 35 official vendor presets. Mount to sign in or configure keys directly."
        )}
      >
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap gap-1.5">
              {(
                [
                  ["all", tx(`全部供应商 (${totalCatalogProviders})`, `All (${totalCatalogProviders})`)],
                  ["community", tx(`Magpie 社区插件 (${communityCatalogCount})`, `Community (${communityCatalogCount})`)],
                  ["official", tx(`官方直连厂商 (${officialCatalogCount})`, `Official (${officialCatalogCount})`)],
                ] as const
              ).map(([k, lbl]) => (
                <button
                  key={k}
                  type="button"
                  onClick={() => setPickerTab(k)}
                  className={`cursor-pointer rounded-full px-3 py-1 text-xs font-semibold transition ${
                    pickerTab === k
                      ? "bg-indigo-600 text-white"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                  }`}
                >
                  {lbl}
                </button>
              ))}
            </div>
            <div className="flex items-center gap-2">
              {onSyncMarketLive && (
                <Button size="sm" variant="secondary" disabled={syncingMarket} onClick={() => void onSyncMarketLive()}>
                  <RefreshCw className={`h-3.5 w-3.5 ${syncingMarket ? "animate-spin" : ""}`} />
                  {tx("同步最新社区库", "Sync Live")}
                </Button>
              )}
              <div className="relative w-56">
                <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
                <input
                  value={pickerSearch}
                  onChange={(e) => setPickerSearch(e.target.value)}
                  placeholder={tx("搜索 Trae / ZCode / Qoder / Kimi...", "Search providers...")}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
                />
              </div>
            </div>
          </div>

          <div className="grid max-h-[48vh] grid-cols-1 gap-3 overflow-y-auto pr-1 sm:grid-cols-2 lg:grid-cols-3">
            {catalogProviders.map((it) => {
              const isMounted = mountedIdSet.has(it.id);
              return (
                <div
                  key={it.id}
                  className="flex flex-col justify-between rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 transition hover:border-indigo-400 dark:border-slate-800 dark:bg-slate-950"
                >
                  <div>
                    <div className="flex items-start gap-2.5">
                      <PluginIcon name={it.name} icon={it.icon} iconSlug={it.icon_slug} category={it.category} size={34} />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between gap-1">
                          <span className="truncate text-xs font-bold text-slate-900 dark:text-white">{it.name}</span>
                          {isMounted && (
                            <span className="inline-flex shrink-0 items-center gap-0.5 rounded-full bg-emerald-100 px-1.5 py-0.5 text-[9px] font-bold text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300">
                              <Check className="h-2.5 w-2.5" /> {tx("已挂载", "Mounted")}
                            </span>
                          )}
                        </div>
                        <div className="mt-0.5 truncate font-mono text-[10px] text-indigo-600 dark:text-indigo-400">{it.package}</div>
                      </div>
                    </div>
                    <p className="mt-2 line-clamp-2 text-[11px] leading-relaxed text-slate-500">
                      {locale === "zh" ? it.description_zh : it.description}
                    </p>
                  </div>

                  <div className="mt-3 flex items-center justify-between gap-2 border-t border-slate-200/70 pt-2.5 dark:border-slate-800">
                    <div className="flex items-center gap-1.5 text-[10px] text-slate-400">
                      <span
                        className={`rounded px-1.5 py-0.5 font-semibold ${
                          it.auth_mode === "oauth"
                            ? "bg-violet-50 text-violet-700 dark:bg-violet-950/50 dark:text-violet-300"
                            : "bg-sky-50 text-sky-700 dark:bg-sky-950/50 dark:text-sky-300"
                        }`}
                      >
                        {it.auth_mode === "oauth" ? tx("OAuth 登录", "OAuth") : "API Key"}
                      </span>
                      {it.users_count ? <span>{fmtUsers(it.users_count)}</span> : null}
                    </div>

                    <Button
                      size="sm"
                      variant={isMounted ? "secondary" : "primary"}
                      disabled={mountingId === it.id}
                      onClick={() => void mountAndOpen(it, true)}
                    >
                      {mountingId === it.id
                        ? tx("挂载中...", "Mounting...")
                        : isMounted
                          ? tx("添加账号", "Add Seat")
                          : tx("挂载并登录", "Mount & Auth")}
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>

          {/* 底部自定义 Magpie 社区 npm 包 / GitHub 仓库一键挂载条 */}
          <div className="flex flex-wrap items-center gap-2 rounded-xl border border-slate-200 bg-slate-50/90 p-3 dark:border-slate-800 dark:bg-slate-950">
            <span className="text-xs font-semibold text-slate-600 dark:text-slate-300">
              {tx("已有第三方 Magpie 社区插件？", "Custom Magpie plugin?")}
            </span>
            <input
              value={customPkgSpec}
              onChange={(e) => setCustomPkgSpec(e.target.value)}
              placeholder={tx("输入 npm 包名（如 @magpie-community/opencode-trae-auth）或 github:owner/repo", "npm package or github:owner/repo")}
              className="min-w-[240px] flex-1 rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-900"
            />
            <Button
              size="sm"
              disabled={!customPkgSpec.trim() || mountingId === "__custom__"}
              onClick={() => void mountCustomCommunityPlugin()}
            >
              <Plus className="h-3.5 w-3.5" /> {tx("挂载并去登录", "Mount & Sign In")}
            </Button>
          </div>
        </div>
      </Modal>

      {/* =====================================================================
          MODAL 2: Magpie 供应商插件登录 & 凭据填写弹窗（双 Tab 一站式）
         ===================================================================== */}
      <Modal
        open={authModalOpen && !!selectedView}
        onClose={() => setAuthModalOpen(false)}
        size="xl"
        title={
          selectedView
            ? editingAccount
              ? tx(`编辑「${selectedView.provider.name}」账号配置`, `Edit ${selectedView.provider.name} Account`)
              : tx(`「${selectedView.provider.name}」插件登录与账号接入`, `Sign In / Configure ${selectedView.provider.name}`)
            : ""
        }
        subtitle={
          selectedView
            ? `${selectedView.provider.package} · ${tx("支持 Magpie 插件 OAuth/设备码直接授权登录，或手动填写 API Key / Cookie 加密入池", "Supports direct Magpie plugin OAuth/Device login or encrypted API Key / Cookie")}`
            : ""
        }
      >
        {selectedView && (
          <div className="space-y-4">
            {/* Mode Switcher Tabs (only shown when adding new account) */}
            {!editingAccount && (
              <div className="grid grid-cols-2 gap-2 rounded-2xl border border-slate-200 bg-slate-50 p-1.5 dark:border-slate-800 dark:bg-slate-950">
                <button
                  type="button"
                  onClick={() => {
                    setAuthModalTab("oauth");
                    if (
                      selectedView &&
                      !inspectResult &&
                      !inspectLoading &&
                      selectedView.provider.package &&
                      !selectedView.provider.package.startsWith("magpie-builtin/")
                    ) {
                      void inspectRealPlugin(selectedView.provider.plugin_id, selectedView.provider.package, false);
                    }
                  }}
                  className={`flex cursor-pointer items-center justify-center gap-2 rounded-xl py-2.5 text-xs font-bold transition ${
                    authModalTab === "oauth"
                      ? "bg-indigo-600 text-white shadow-xs"
                      : "text-slate-600 hover:bg-white dark:text-slate-300 dark:hover:bg-slate-900"
                  }`}
                >
                  <LogIn className="h-4 w-4" />
                  {tx("真实 Magpie 插件登录（浏览器 / 桌面复用）", "Real Magpie Plugin Sign-In")}
                </button>
                <button
                  type="button"
                  onClick={() => setAuthModalTab("form")}
                  className={`flex cursor-pointer items-center justify-center gap-2 rounded-xl py-2.5 text-xs font-bold transition ${
                    authModalTab === "form"
                      ? "bg-indigo-600 text-white shadow-xs"
                      : "text-slate-600 hover:bg-white dark:text-slate-300 dark:hover:bg-slate-900"
                  }`}
                >
                  <KeyRound className="h-4 w-4" />
                  {tx("表单填写（API Key / Token / Cookie）", "Fill API Key / Token / Cookie")}
                </button>
              </div>
            )}

            {/* ---------------- TAB A: Real Magpie Plugin Host Sign-In ---------------- */}
            {authModalTab === "oauth" && !editingAccount ? (
              <div className="space-y-4">
                {inspectLoading ? (
                  <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-indigo-100 bg-indigo-50/40 py-10 text-center dark:border-indigo-900/50 dark:bg-indigo-950/20">
                    <RefreshCw className="h-6 w-6 animate-spin text-indigo-600" />
                    <div>
                      <div className="text-xs font-bold text-slate-900 dark:text-white">
                        {tx(`正在加载真实 Magpie 插件：${selectedView.provider.package}`, `Loading real Magpie plugin ${selectedView.provider.package}...`)}
                      </div>
                      <p className="mt-1 text-[11px] text-slate-500">
                        {tx("首次将自动从 npm 镜像拉取真实插件包并读取官方授权登录入口", "Fetching npm package and inspecting live auth methods from plugin-host")}
                      </p>
                    </div>
                  </div>
                ) : inspectError ? (
                  <div className="space-y-3 rounded-2xl border border-rose-200 bg-rose-50/70 p-4 text-xs text-rose-800 dark:border-rose-900 dark:bg-rose-950/30 dark:text-rose-200">
                    <div className="font-bold">{tx("真实 Magpie 插件加载失败", "Failed to load real Magpie plugin")}</div>
                    <p className="font-mono text-[11px]">{inspectError}</p>
                    <div className="flex gap-2">
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => void inspectRealPlugin(selectedView.provider.plugin_id, selectedView.provider.package, true)}
                      >
                        <RefreshCw className="h-3.5 w-3.5" /> {tx("重试拉取插件", "Retry Load")}
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => setAuthModalTab("form")}>
                        {tx("改用表单填写 API Key", "Use API Key Form")}
                      </Button>
                    </div>
                  </div>
                ) : inspectResult?.builtin_api_key_only || !inspectResult?.providers?.length ? (
                  <div className="space-y-3 rounded-2xl border border-slate-200 bg-slate-50 p-5 text-center text-xs text-slate-600 dark:border-slate-800 dark:bg-slate-950 dark:text-slate-300">
                    <div className="font-bold text-slate-900 dark:text-white">
                      {tx("该官方直连厂商使用 API Key 认证模式", "This built-in vendor uses API Key authentication")}
                    </div>
                    <p>{tx("请切换到右侧「表单填写（API Key / Token / Cookie）」填入密钥并测速入池。", "Switch to the API Key form tab to enter your key.")}</p>
                    <Button size="sm" onClick={() => setAuthModalTab("form")}>
                      <KeyRound className="h-3.5 w-3.5" /> {tx("前往填写 API Key", "Open API Key Form")}
                    </Button>
                  </div>
                ) : !activeSession ? (
                  (() => {
                    const curSub =
                      inspectResult.providers.find((p) => p.id === selectedSubProvider) || inspectResult.providers[0];
                    const curMethod = curSub?.methods?.[selectedMethodIdx] || curSub?.methods?.[0];
                    return (
                      <>
                        {/* Plugin Version Banner */}
                        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-200/80 bg-emerald-50/70 px-3.5 py-2 text-xs text-emerald-900 dark:border-emerald-900/60 dark:bg-emerald-950/30 dark:text-emerald-200">
                          <div className="flex items-center gap-2">
                            <ShieldCheck className="h-4 w-4 text-emerald-600" />
                            <span className="font-bold">
                              {tx(
                                `已加载真实 Magpie 插件 ${inspectResult.package}@${inspectResult.version}`,
                                `Loaded real Magpie plugin ${inspectResult.package}@${inspectResult.version}`
                              )}
                            </span>
                          </div>
                          <span className="font-mono text-[11px] opacity-80">
                            {curSub?.base_url || selectedView.provider.default_base_url} · {curSub?.models?.length || 0} {tx("模型", "models")}
                          </span>
                        </div>

                        {/* Sub-provider picker when a plugin exposes multiple editions (e.g. WorkBuddy CN vs WorkBuddy AI) */}
                        {inspectResult.providers.length > 1 && (
                          <div className="space-y-1.5">
                            <div className="text-xs font-semibold text-slate-700 dark:text-slate-200">
                              {tx("选择插件版本 / 站点（由真实插件声明）", "Select Plugin Provider Edition")}
                            </div>
                            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                              {inspectResult.providers.map((p) => {
                                const active = curSub?.id === p.id;
                                return (
                                  <button
                                    key={p.id}
                                    type="button"
                                    onClick={() => {
                                      setSelectedSubProvider(p.id);
                                      setSelectedMethodIdx(0);
                                      setPromptValues({});
                                      setOauthError(null);
                                    }}
                                    className={`cursor-pointer rounded-xl border p-3 text-left transition ${
                                      active
                                        ? "border-indigo-500 bg-indigo-50/70 ring-2 ring-indigo-500/20 dark:bg-indigo-950/40"
                                        : "border-slate-200 bg-white hover:border-indigo-300 dark:border-slate-800 dark:bg-slate-900"
                                    }`}
                                  >
                                    <div className="flex items-center justify-between gap-2">
                                      <span className="text-xs font-bold text-slate-900 dark:text-white">{p.name}</span>
                                      <Badge tone={active ? "indigo" : "neutral"}>{p.id}</Badge>
                                    </div>
                                    <div className="mt-1 truncate font-mono text-[10px] text-slate-500">
                                      {p.base_url || tx("插件动态端点", "Dynamic endpoint")} · {p.models?.length || 0} {tx("模型", "models")}
                                    </div>
                                  </button>
                                );
                              })}
                            </div>
                          </div>
                        )}

                        {/* Real Auth Methods declared by the plugin */}
                        {curSub?.methods && curSub.methods.length > 0 && (
                          <div className="space-y-1.5">
                            <div className="text-xs font-semibold text-slate-700 dark:text-slate-200">
                              {tx("选择登录方式（与 Magpie 官方一致）", "Choose Sign-In Method (Native Plugin)")}
                            </div>
                            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                              {curSub.methods.map((m) => {
                                const active = (curMethod?.index ?? 0) === m.index;
                                return (
                                  <button
                                    key={m.index}
                                    type="button"
                                    onClick={() => {
                                      setSelectedMethodIdx(m.index);
                                      setPromptValues({});
                                      setOauthError(null);
                                    }}
                                    className={`cursor-pointer rounded-xl border p-3 text-left transition ${
                                      active
                                        ? "border-indigo-500 bg-indigo-50/70 ring-2 ring-indigo-500/20 dark:bg-indigo-950/40"
                                        : "border-slate-200 bg-white hover:border-indigo-300 dark:border-slate-800 dark:bg-slate-900"
                                    }`}
                                  >
                                    <div className="text-xs font-bold text-slate-900 dark:text-white">{m.label}</div>
                                    <div className="mt-1 text-[10px] text-slate-500">
                                      {m.type === "api" ? "API Key" : tx("OAuth / 实时授权", "OAuth / Live Auth")}
                                    </div>
                                  </button>
                                );
                              })}
                            </div>
                          </div>
                        )}

                        {/* Dynamic prompts declared by the chosen method (if any, or raw API Key if pure api method) */}
                        {curMethod?.prompts && curMethod.prompts.length > 0 && (
                          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                            {curMethod.prompts.map((pr) =>
                              pr.type === "select" && pr.options?.length ? (
                                <Select
                                  key={pr.key}
                                  label={pr.message}
                                  value={promptValues[pr.key] ?? pr.options[0]?.value ?? ""}
                                  onChange={(e) => setPromptValues((prev) => ({ ...prev, [pr.key]: e.target.value }))}
                                >
                                  {pr.options.map((opt) => (
                                    <option key={opt.value} value={opt.value}>
                                      {opt.label} {opt.hint ? `(${opt.hint})` : ""}
                                    </option>
                                  ))}
                                </Select>
                              ) : (
                                <Input
                                  key={pr.key}
                                  label={pr.message}
                                  type={pr.key.toLowerCase().includes("key") || pr.key.toLowerCase().includes("token") ? "password" : "text"}
                                  value={promptValues[pr.key] ?? ""}
                                  onChange={(e) => setPromptValues((prev) => ({ ...prev, [pr.key]: e.target.value }))}
                                  placeholder={pr.placeholder || ""}
                                />
                              )
                            )}
                          </div>
                        )}

                        {curMethod?.type === "api" && !curMethod.has_authorize && (!curMethod.prompts || curMethod.prompts.length === 0) && (
                          <Input
                            label={tx(`${curSub?.name || ""} API Key`, "API Key")}
                            type="password"
                            value={promptValues.api_key ?? ""}
                            onChange={(e) => setPromptValues((prev) => ({ ...prev, api_key: e.target.value }))}
                            placeholder="sk-..."
                          />
                        )}

                        {/* Pool Placement Options */}
                        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                          <Input
                            label={tx("账号席位备注", "Seat Label")}
                            value={oauthLabel}
                            onChange={(e) => setOauthLabel(e.target.value)}
                            placeholder="wb-seat-01"
                          />
                          <Select
                            label={tx("入池线路分组", "Target Pool Tier")}
                            value={oauthTier}
                            onChange={(e) => setOauthTier(e.target.value)}
                          >
                            <option value="official">{tx("官稳主力池 (official)", "Official Pool")}</option>
                            <option value="economy">{tx("峰谷经济池 (economy)", "Economy Pool")}</option>
                            <option value="community">{tx("社区共享池 (community)", "Community Pool")}</option>
                          </Select>
                          <Input
                            label={tx("独立代理（可选）", "Proxy (Optional)")}
                            value={oauthProxy}
                            onChange={(e) => setOauthProxy(e.target.value)}
                            placeholder="http://127.0.0.1:7890"
                          />
                        </div>

                        <label className="flex cursor-pointer items-center gap-2 text-xs font-medium text-slate-700 dark:text-slate-300">
                          <input
                            type="checkbox"
                            checked={oauthWarmup}
                            onChange={(e) => setOauthWarmup(e.target.checked)}
                            className="h-4 w-4 accent-indigo-600"
                          />
                          {tx("登录入池后自动开启每日定时预热（提前激活 5 小时滚动额度）", "Enable Daily Warm-up after login")}
                        </label>

                        {oauthError && (
                          <div className="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs font-medium text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
                            {oauthError}
                          </div>
                        )}

                        <div className="flex justify-end gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
                          <Button variant="secondary" onClick={() => setAuthModalOpen(false)}>
                            {tx("取消", "Cancel")}
                          </Button>
                          <Button onClick={() => void startRealOAuthSession()} disabled={oauthBusy}>
                            <Zap className="h-4 w-4" />
                            {oauthBusy ? tx("正在调用真实插件授权...", "Authorizing...") : tx("启动真实插件登录", "Start Real Plugin Sign-In")}
                          </Button>
                        </div>
                      </>
                    );
                  })()
                ) : (
                  <div className="space-y-4">
                    {/* REAL Upstream Login URL returned directly by the Magpie plugin! */}
                    <div className="rounded-2xl border border-indigo-200 bg-gradient-to-br from-indigo-50/90 via-white to-violet-50/70 p-4 dark:border-indigo-800 dark:from-indigo-950/50 dark:via-slate-900 dark:to-violet-950/30">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2 text-xs font-bold text-indigo-900 dark:text-indigo-200">
                          <span className="inline-flex h-2.5 w-2.5 animate-pulse rounded-full bg-emerald-500" />
                          {activeSession.mode === "auto"
                            ? tx("真实插件授权已就绪：打开下方官方页面登录，后台正在自动监听完成！", "Real login ready: sign in on the official page — auto-polling in background!")
                            : tx("真实插件授权已就绪：打开官方页登录后，将回调码粘贴到下方提交", "Sign in on the official page, then paste the callback code below")}
                        </div>
                        <Badge dot tone={activeSession.status === "failed" ? "rose" : "emerald"}>
                          {activeSession.status === "failed"
                            ? tx("授权异常", "Failed")
                            : activeSession.mode === "auto"
                              ? tx("自动监听中...", "Auto-Polling")
                              : tx("等待回填授权码", "Awaiting Code")}
                        </Badge>
                      </div>

                      {activeSession.instructions && (
                        <p className="mt-2 text-xs text-slate-600 dark:text-slate-300">{activeSession.instructions}</p>
                      )}

                      {activeSession.url && (
                        <div className="mt-3 space-y-2.5 rounded-xl border border-indigo-200/80 bg-white p-3.5 dark:border-indigo-900 dark:bg-slate-950">
                          <div className="flex flex-wrap items-center gap-2">
                            <a
                              href={activeSession.url}
                              target="_blank"
                              rel="noreferrer"
                              className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-xs font-bold text-white shadow-xs transition hover:bg-indigo-700"
                            >
                              <ExternalLink className="h-3.5 w-3.5" /> {tx("打开官方真实登录页", "Open Official Login Page")}
                            </a>
                            <Button
                              size="sm"
                              variant="secondary"
                              onClick={() => {
                                void navigator.clipboard?.writeText(activeSession.url);
                                setCopiedURL(true);
                                setTimeout(() => setCopiedURL(false), 1800);
                              }}
                            >
                              {copiedURL ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Copy className="h-3.5 w-3.5" />}
                              {copiedURL ? tx("已复制链接", "Copied URL") : tx("复制登录链接", "Copy Login URL")}
                            </Button>
                          </div>
                          <div className="break-all font-mono text-[10px] text-slate-500">{activeSession.url}</div>
                        </div>
                      )}
                    </div>

                    {activeSession.mode === "code" && (
                      <div className="flex flex-wrap items-end gap-2">
                        <div className="flex-1">
                          <Input
                            label={tx("粘贴官方返回的授权回调码 / Token", "Paste Official Callback Code / Token")}
                            value={authCodeInput}
                            onChange={(e) => setAuthCodeInput(e.target.value)}
                            placeholder={tx("粘贴授权完成后页面显示的 Code...", "Paste code...")}
                          />
                        </div>
                        <Button onClick={() => void submitRealAuthCode()} disabled={oauthBusy || !authCodeInput.trim()}>
                          <ShieldCheck className="h-4 w-4" />
                          {oauthBusy ? tx("校验中...", "Verifying...") : tx("提交并加密入池", "Verify & Pool")}
                        </Button>
                      </div>
                    )}

                    {oauthError && (
                      <div className="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs font-medium text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
                        {oauthError}
                      </div>
                    )}

                    <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
                      <Button
                        variant="ghost"
                        onClick={() => {
                          setActiveSession(null);
                          setOauthError(null);
                        }}
                      >
                        {tx("← 返回重选登录方式", "← Back")}
                      </Button>
                      <Button variant="secondary" onClick={() => setAuthModalOpen(false)}>
                        {tx("关闭窗口", "Close")}
                      </Button>
                    </div>
                  </div>
                )}
              </div>
            ) : (
              /* ---------------- TAB B: Manual Plugin Form (API Key / Token / Cookie) ---------------- */
              <div className="space-y-4">
                <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
                  <Input
                    label={tx("席位显示名称", "Seat Display Name")}
                    value={formName}
                    onChange={(e) => setFormName(e.target.value)}
                    placeholder="Anthropic 官稳主力 #03"
                  />
                  <Input
                    label={tx("账号席位标签 / 组织名", "Account Label / Org")}
                    value={formLabel}
                    onChange={(e) => setFormLabel(e.target.value)}
                    placeholder="org-prod-03"
                  />
                  <Select
                    label={tx("凭据类型", "Credential Type")}
                    value={formAuthType}
                    onChange={(e) => setFormAuthType(e.target.value as any)}
                  >
                    <option value="api_key">{tx("API Key 密钥（AES-256-GCM 加密）", "API Key (Encrypted)")}</option>
                    <option value="cookie">{tx("订阅 Cookie / Refresh Token", "Subscription Cookie / Token")}</option>
                    <option value="local">{tx("本地零密钥直连（Ollama / LM Studio）", "Local No-Key")}</option>
                  </Select>
                  <Select
                    label={tx("归属线路池", "Target Pool Tier")}
                    value={formTier}
                    onChange={(e) => setFormTier(e.target.value)}
                  >
                    <option value="official">{tx("官稳高可用池 (official)", "Official")}</option>
                    <option value="economy">{tx("峰谷经济池 (economy)", "Economy")}</option>
                    <option value="community">{tx("社区共享池 (community)", "Community")}</option>
                  </Select>
                  <Select
                    label={tx("上游原生协议", "Upstream Wire Protocol")}
                    value={formWire}
                    onChange={(e) => setFormWire(e.target.value)}
                  >
                    <option value="openai_chat">OpenAI Chat (/v1/chat/completions)</option>
                    <option value="openai_responses">OpenAI Responses (/v1/responses)</option>
                    <option value="anthropic_messages">Anthropic Messages (/v1/messages)</option>
                  </Select>
                  <Input
                    label="Base URL"
                    value={formBaseURL}
                    onChange={(e) => setFormBaseURL(e.target.value)}
                  />

                  {/* Encrypted Secret Input with Show/Hide toggle */}
                  {formAuthType !== "local" && (
                    <div className="relative sm:col-span-2">
                      <Input
                        label={
                          formAuthType === "cookie"
                            ? tx("Session Cookie / Refresh Token（AES-256-GCM 加密）", "Session Cookie / Refresh Token")
                            : tx("上游 API Key（AES-256-GCM 加密落库）", "Upstream API Key (AES-256-GCM)")
                        }
                        type={showSecret ? "text" : "password"}
                        value={formSecret}
                        onChange={(e) => setFormSecret(e.target.value)}
                        placeholder={
                          editingAccount
                            ? tx("留空表示保持原加密凭据不变", "Leave empty to keep existing secret")
                            : "sk-..."
                        }
                      />
                      <button
                        type="button"
                        onClick={() => setShowSecret((v) => !v)}
                        className="absolute top-8 right-3 cursor-pointer text-slate-400 hover:text-slate-600"
                      >
                        {showSecret ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                      </button>
                    </div>
                  )}

                  <Input
                    label={tx("独立出口代理（可选，HTTP/SOCKS5）", "Per-Account Proxy (Optional)")}
                    value={formProxy}
                    onChange={(e) => setFormProxy(e.target.value)}
                    placeholder="http://127.0.0.1:7890"
                  />
                  <Input
                    label={tx("账号绑定邮箱 / 备注标识", "Account Identity (Optional)")}
                    value={formIdentity}
                    onChange={(e) => setFormIdentity(e.target.value)}
                    placeholder="ops@company.com"
                  />
                  <div className="sm:col-span-2">
                    <Input
                      label={tx("映射逻辑模型列表（逗号分隔，自动预填插件默认模型）", "Mapped Logical Models (comma-separated)")}
                      value={formModels}
                      onChange={(e) => setFormModels(e.target.value)}
                    />
                  </div>
                  <Input
                    label={tx("调度优先级（越小越优先）", "Priority")}
                    type="number"
                    value={formPriority}
                    onChange={(e) => setFormPriority(Number(e.target.value))}
                  />
                  <Input
                    label={tx("配额滚动窗口（小时，0=不限）", "Quota Window (Hours)")}
                    type="number"
                    value={formQuotaHours}
                    onChange={(e) => setFormQuotaHours(Number(e.target.value))}
                  />
                </div>

                <label className="flex cursor-pointer items-center gap-2 text-xs font-medium text-slate-700 dark:text-slate-300">
                  <input
                    type="checkbox"
                    checked={formDailyWarmup}
                    onChange={(e) => setFormDailyWarmup(e.target.checked)}
                    className="h-4 w-4 accent-indigo-600"
                  />
                  {tx("开启每日定时预热（Daily Warm-up：自动提前触发 5h 滚动配额周期）", "Enable Daily Warm-up")}
                </label>

                {formProbe && (
                  <div
                    className={`rounded-xl px-3.5 py-2.5 text-xs font-medium ${
                      formProbe.ok
                        ? "bg-emerald-50 text-emerald-800 dark:bg-emerald-950/40 dark:text-emerald-300"
                        : "bg-rose-50 text-rose-800 dark:bg-rose-950/40 dark:text-rose-300"
                    }`}
                  >
                    {formProbe.ok
                      ? tx(`连通校验通过 · HTTP ${formProbe.status_code} · 延迟 ${formProbe.latency_ms}ms`, `Probe OK · HTTP ${formProbe.status_code} · ${formProbe.latency_ms}ms`)
                      : tx(`探测未连通 (${formProbe.latency_ms}ms)：${formProbe.error || "unreachable"}`, `Probe failed: ${formProbe.error}`)}
                  </div>
                )}

                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
                  <Button variant="secondary" onClick={() => void probeFormCreds()} disabled={formProbing}>
                    <Wifi className="h-3.5 w-3.5" /> {formProbing ? tx("测试中...", "Probing...") : tx("先测连通性", "Test Connection")}
                  </Button>
                  <div className="flex gap-2">
                    <Button variant="secondary" onClick={() => setAuthModalOpen(false)}>
                      {tx("取消", "Cancel")}
                    </Button>
                    <Button onClick={() => void saveManualAccount()} disabled={formSaving}>
                      <CheckCircle2 className="h-4 w-4" />
                      {formSaving ? tx("保存中...", "Saving...") : tx("AES-256-GCM 加密保存", "Save Encrypted Seat")}
                    </Button>
                  </div>
                </div>
              </div>
            )}
          </div>
        )}
      </Modal>

      {/* =====================================================================
          MODAL 3: 单席位真实 Magpie 插件实时对话试测弹窗
         ===================================================================== */}
      <Modal
        open={!!chatTestAcc}
        onClose={() => setChatTestAcc(null)}
        size="lg"
        title={chatTestAcc ? tx(`真实插件推理实测：${chatTestAcc.name}`, `Live Plugin Inference Test: ${chatTestAcc.name}`) : ""}
        subtitle={
          chatTestAcc
            ? `${chatTestAcc.driver_id} · ${chatTestAcc.plugin_package || chatTestAcc.plugin_id} · ${chatTestAcc.base_url}`
            : ""
        }
        footer={
          <>
            <Button variant="secondary" onClick={() => setChatTestAcc(null)}>{tx("关闭", "Close")}</Button>
            <Button onClick={() => void executeSeatChatTest()} disabled={chatTestBusy}>
              <Zap className="h-4 w-4" /> {chatTestBusy ? tx("正在调用上游...", "Testing...") : tx("发送真实推理请求", "Send Test Request")}
            </Button>
          </>
        }
      >
        {chatTestAcc && (
          <div className="space-y-3.5 text-xs">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Select label={tx("选择测试模型", "Model")} value={chatTestModel} onChange={(e) => setChatTestModel(e.target.value)}>
                {Object.keys(chatTestAcc.model_mappings || {})
                  .filter((m) => m && m !== "*")
                  .map((m) => (
                    <option key={m} value={m}>{m}</option>
                  ))}
              </Select>
              <Input
                label={tx("测试提示词", "Prompt")}
                value={chatTestPrompt}
                onChange={(e) => setChatTestPrompt(e.target.value)}
              />
            </div>

            {chatTestRes && (
              chatTestRes.ok ? (
                <div className="space-y-2.5 rounded-xl border border-emerald-200/80 bg-emerald-50/40 p-3.5 dark:border-emerald-900/60 dark:bg-emerald-950/20">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <Badge dot tone="emerald">
                        {tx(`调通成功 · HTTP ${chatTestRes.status_code}`, `OK · HTTP ${chatTestRes.status_code}`)}
                      </Badge>
                      <span className="font-mono text-[11px] font-semibold text-emerald-700 dark:text-emerald-300">
                        {chatTestRes.latency_ms}ms
                      </span>
                      {chatTestRes.translated && (
                        <Badge tone="indigo">{tx("已自动协议转译", "Dialect Translated")}</Badge>
                      )}
                    </div>
                    {chatTestRes.resolved_url && (
                      <span className="max-w-xs truncate font-mono text-[10px] text-slate-400">{chatTestRes.resolved_url}</span>
                    )}
                  </div>
                  {chatTestRes.reasoning_text && (
                    <div className="rounded-lg border border-violet-200/70 bg-violet-50/50 p-2.5 text-[11px] text-violet-900 dark:border-violet-900/50 dark:bg-violet-950/30 dark:text-violet-200">
                      <div className="mb-1 font-semibold">{tx("思考过程", "Reasoning")}</div>
                      <div className="whitespace-pre-wrap">{chatTestRes.reasoning_text}</div>
                    </div>
                  )}
                  <div className="rounded-lg border border-emerald-200/80 bg-white p-3 text-[13px] leading-relaxed text-slate-800 dark:border-emerald-900 dark:bg-slate-900 dark:text-slate-100">
                    {chatTestRes.reply_text || tx("（响应成功，未包含文本正文）", "(Empty response text)")}
                  </div>
                </div>
              ) : (
                <ErrorDiagnosisCard
                  statusCode={chatTestRes.status_code}
                  diagnosis={chatTestRes.diagnosis}
                  rawBody={chatTestRes.raw_body || chatTestRes.error}
                  onAction={(hint) => {
                    if (hint === "sync_models" && chatTestAcc) {
                      setChatTestAcc(null);
                      void runSeatPluginAction(chatTestAcc, "sync-models");
                    } else if (hint === "relogin" && selectedView) {
                      setChatTestAcc(null);
                      openAddAccountModal(selectedView, "oauth");
                    } else {
                      void executeSeatChatTest();
                    }
                  }}
                />
              )
            )}
          </div>
        )}
      </Modal>
    </div>
  );
}
