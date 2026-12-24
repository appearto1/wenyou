import React, { useMemo, useState } from "react";
import {
  AlertTriangle,
  ArrowDown,
  ArrowRight,
  ArrowUp,
  Bookmark,
  Check,
  CheckCircle2,
  Code2,
  Copy,
  Cpu,
  GitBranch,
  Globe,
  Layers,
  Play,
  Plus,
  RefreshCw,
  Search,
  Server,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Sparkles,
  Terminal,
  Trash2,
  Zap,
} from "lucide-react";
import { apiRequest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import {
  AlertBanner,
  Badge,
  Button,
  Card,
  CodeBlock,
  EmptyState,
  Input,
  Modal,
  ProgressBar,
  Select,
  type ModalModelItem,
} from "@mtsec/ui";
import type {
  IntentConfig,
  IntentRule,
  LibraryItem,
  MiddlewareRule,
  RoutingGroup,
  SearchProvider,
  ToastSetter,
} from "../types";

interface DryRunRoutingRes {
  requested_model: string;
  resolved_model: string;
  alias_applied?: string;
  intent_result?: {
    matched_rule_id: string;
    matched_rule_name: string;
    matched_keywords: string[];
    selected_target: string;
    reason: string;
    latency_ms: number;
  };
  selected_group?: RoutingGroup;
  strategy: string;
  strategy_reason: string;
  candidates: Array<{
    id: string;
    name: string;
    driver_id: string;
    tier: string;
    wire_protocol: string;
    upstream_model: string;
    priority: number;
    weight: number;
    routed_via: string;
    selected: boolean;
  }>;
  fallback_warning?: string;
  latency_ms: number;
}

interface SimulateMiddlewareRes {
  blocked: boolean;
  total_latency_ms: number;
  before: Record<string, any>;
  after: Record<string, any>;
  stages: Array<{
    id: string;
    name: string;
    package: string;
    priority: number;
    hooks: string[];
    matched: boolean;
    blocked: boolean;
    latency_ms: number;
    summary: string;
    changes: string[];
  }>;
}

function TogglePill({
  checked,
  onChange,
  disabled,
}: {
  checked: boolean;
  onChange: () => void;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onChange}
      className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors ${
        checked ? "bg-indigo-600" : "bg-slate-300 dark:bg-slate-700"
      } ${disabled ? "opacity-50" : ""}`}
    >
      <span
        className={`inline-block h-3.5 w-3.5 rounded-full bg-white shadow-xs transition-transform ${
          checked ? "translate-x-4.5" : "translate-x-1"
        }`}
      />
    </button>
  );
}

const STRATEGY_META: Record<string, { label: string; labelEn: string; desc: string; tone: "indigo" | "emerald" | "violet" | "sky" | "amber" }> = {
  sticky: {
    label: "Sticky 缓存粘性",
    labelEn: "Sticky Cache",
    desc: "同一会话锁定同一上游以最大化 Prompt Cache 命中，首字节前遇 429 自动瞬切",
    tone: "indigo",
  },
  smart: {
    label: "Smart 智能择优",
    labelEn: "Smart Health",
    desc: "综合 TTFT 延迟、健康分与剩余配额自动选择最优通道",
    tone: "emerald",
  },
  pace: {
    label: "Pace 节流保护",
    labelEn: "Pace Guard",
    desc: "按平滑间隔分散请求，防止触发订阅账号与共享节点限速",
    tone: "violet",
  },
  rotate: {
    label: "Rotate 加权轮询",
    labelEn: "Weighted Rotate",
    desc: "按渠道权重在所有活跃席位间均匀分摊并发请求",
    tone: "sky",
  },
  usage: {
    label: "Usage 窗口优先",
    labelEn: "Quota Window",
    desc: "优先消耗即将重置的 5 小时滚动窗口订阅额度",
    tone: "amber",
  },
  order: {
    label: "Order 顺序主备",
    labelEn: "Priority Order",
    desc: "严格按优先级从高到低依次故障转移",
    tone: "indigo",
  },
};

export function RoutingMiddlewareStudioView({
  apiBase,
  adminToken,
  subTab,
  onSubTabChange,
  groups,
  channels,
  models,
  intentCfg,
  middlewares,
  searchProviders,
  libraryItems,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  subTab: "groups" | "intent" | "middlewares" | "search_mcp";
  onSubTabChange: (t: "groups" | "intent" | "middlewares" | "search_mcp") => void;
  groups: RoutingGroup[];
  channels: any[];
  models: ModalModelItem[];
  intentCfg: IntentConfig | null;
  middlewares: MiddlewareRule[];
  searchProviders: SearchProvider[];
  libraryItems: LibraryItem[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { locale, tx } = useI18n();

  // === Tab 1: Routing Groups & Live Dry-Run ===
  const [dryModel, setDryModel] = useState("deepseek-v4.1-flash-free");
  const [dryTier, setDryTier] = useState("official");
  const [dryUseIntent, setDryUseIntent] = useState(false);
  const [dryPrompt, setDryPrompt] = useState("帮我重构高并发 Go 调度器并审计鉴权安全漏洞");
  const [dryLoading, setDryLoading] = useState(false);
  const [dryRes, setDryRes] = useState<DryRunRoutingRes | null>(null);

  const [groupModalOpen, setGroupModalOpen] = useState(false);
  const [editGroupID, setEditGroupID] = useState("");
  const [grpName, setGrpName] = useState("");
  const [grpTier, setGrpTier] = useState("official");
  const [grpStrategy, setGrpStrategy] = useState("sticky");
  const [grpDesc, setGrpDesc] = useState("");
  const [grpChannels, setGrpChannels] = useState<string[]>([]);
  const [grpNested, setGrpNested] = useState<string[]>([]);

  // === Tab 2: Intent Routing Studio ===
  const [intentPrompt, setIntentPrompt] = useState("帮我重构这个 Go 并发调度器架构并做安全审计");
  const [intentSim, setIntentSim] = useState<any>(null);
  const [intentModalOpen, setIntentModalOpen] = useState(false);
  const [editIntentRuleID, setEditIntentRuleID] = useState("");
  const [irName, setIrName] = useState("");
  const [irDesc, setIrDesc] = useState("");
  const [irKeywords, setIrKeywords] = useState("");
  const [irTargetModel, setIrTargetModel] = useState("claude-sonnet-4-6");
  const [irTargetGroup, setIrTargetGroup] = useState("grp_official");
  const [irPriority, setIrPriority] = useState(1);

  // === Tab 3: Middleware Execution Pipeline & Simulator ===
  const [mwSimOpen, setMwSimOpen] = useState(true);
  const [mwSimModel, setMwSimModel] = useState("coding-pro");
  const [mwSimMaxTok, setMwSimMaxTok] = useState(4096);
  const [mwSimPrompt, setMwSimPrompt] = useState("请审查 MTSEC内部项目 的上线配置，切勿输出 PROD_DB_PASSWORD 凭证。");
  const [mwSimLoading, setMwSimLoading] = useState(false);
  const [mwSimRes, setMwSimRes] = useState<SimulateMiddlewareRes | null>(null);

  const [mwModalOpen, setMwModalOpen] = useState(false);
  const [mwEdit, setMwEdit] = useState<MiddlewareRule | null>(null);
  const [mwName, setMwName] = useState("");
  const [mwPkg, setMwPkg] = useState("");
  const [mwDesc, setMwDesc] = useState("");
  const [mwHooks, setMwHooks] = useState<string[]>(["onRequest", "onResponse"]);
  const [mwPriority, setMwPriority] = useState(50);
  const [mwOptionsJSON, setMwOptionsJSON] = useState("{}");

  // === Tab 4: Search Pool & MCP Library ===
  const [searchProbeRes, setSearchProbeRes] = useState<Record<string, { ok: boolean; latency_ms: number; status_code?: number; error?: string }>>({});
  const [probingSearchId, setProbingSearchId] = useState("");
  const [libFilter, setLibFilter] = useState<"all" | "mcp" | "skill" | "instruction" | "subagent">("all");
  const [mcpExportOpen, setMcpExportOpen] = useState(false);
  const [mcpClientPreset, setMcpClientPreset] = useState<"claude" | "cursor" | "codex">("claude");

  const [spModal, setSpModal] = useState(false);
  const [spEdit, setSpEdit] = useState<SearchProvider | null>(null);
  const [spName, setSpName] = useState("");
  const [spEngine, setSpEngine] = useState("tavily");
  const [spEndpoint, setSpEndpoint] = useState("https://api.tavily.com/search");
  const [spKeysCount, setSpKeysCount] = useState(1);
  const [spPickMode, setSpPickMode] = useState("rotate");
  const [spLimit, setSpLimit] = useState(2000);

  const [libModal, setLibModal] = useState(false);
  const [libEdit, setLibEdit] = useState<LibraryItem | null>(null);
  const [libKind, setLibKind] = useState("mcp");
  const [libName, setLibName] = useState("");
  const [libDesc, setLibDesc] = useState("");
  const [libRef, setLibRef] = useState("");
  const [libContent, setLibContent] = useState("");

  const activeMiddlewares = useMemo(() => middlewares.filter((m) => m.enabled), [middlewares]);
  const totalMwOverheadMs = useMemo(
    () => Number(activeMiddlewares.reduce((acc, m) => acc + (m.avg_latency_ms || 0), 0).toFixed(1)),
    [activeMiddlewares]
  );

  const jsonValidationErr = useMemo(() => {
    try {
      JSON.parse(mwOptionsJSON);
      return "";
    } catch (e) {
      return e instanceof Error ? e.message : "Invalid JSON";
    }
  }, [mwOptionsJSON]);

  // --- Handlers ---
  async function runRoutingDryRun(overrideModel?: string, overrideUseIntent?: boolean) {
    setDryLoading(true);
    try {
      const res = await apiRequest<DryRunRoutingRes>(apiBase, "/api/v1/admin/routing/dry-run", {
        method: "POST",
        adminToken,
        body: {
          model: overrideModel ?? dryModel,
          tier: dryTier,
          prompt: dryPrompt,
          use_intent: overrideUseIntent ?? dryUseIntent,
        },
      });
      setDryRes(res);
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("选路演练失败", "Dry-run failed") });
    } finally {
      setDryLoading(false);
    }
  }

  async function saveGroup() {
    if (!grpName.trim()) {
      setToast({ tone: "warning", text: tx("请输入路由分组名称", "Group name required") });
      return;
    }
    try {
      await apiRequest(apiBase, "/api/v1/admin/groups", {
        method: "POST",
        adminToken,
        body: {
          id: editGroupID,
          name: grpName.trim(),
          tier: grpTier,
          strategy: grpStrategy,
          description: grpDesc,
          channel_ids: grpChannels,
          nested_group_ids: grpNested,
          enabled: true,
        },
      });
      setGroupModalOpen(false);
      setToast({ tone: "success", text: tx("路由分组策略已保存并持久化！", "Routing group saved!") });
      await onRefresh();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("保存分组失败", "Failed") });
    }
  }

  async function updateIntentConfig(next: IntentConfig, toastMsg?: string) {
    await apiRequest(apiBase, "/api/v1/admin/intent", { method: "PUT", adminToken, body: next });
    if (toastMsg) setToast({ tone: "success", text: toastMsg });
    await onRefresh();
  }

  async function runIntentSim(promptOverride?: string) {
    const p = promptOverride ?? intentPrompt;
    const sim = await apiRequest<any>(apiBase, "/api/v1/admin/intent/simulate", {
      method: "POST",
      adminToken,
      body: { prompt: p },
    });
    setIntentSim(sim);
  }

  async function reorderIntentRule(ruleId: string, dir: -1 | 1) {
    if (!intentCfg) return;
    const list = [...intentCfg.rules].sort((a, b) => a.priority - b.priority);
    const idx = list.findIndex((r) => r.id === ruleId);
    const swapIdx = idx + dir;
    if (idx < 0 || swapIdx < 0 || swapIdx >= list.length) return;
    const tmp = list[idx];
    list[idx] = list[swapIdx];
    list[swapIdx] = tmp;
    const normalized = list.map((r, i) => ({ ...r, priority: i + 1 }));
    await updateIntentConfig({ ...intentCfg, rules: normalized }, tx("意图规则匹配优先级已更新", "Intent priority reordered"));
  }

  async function saveIntentRule() {
    if (!intentCfg) return;
    const kws = irKeywords
      .split(/[,，]/)
      .map((s) => s.trim())
      .filter(Boolean);
    const nextRule: IntentRule = {
      id: editIntentRuleID,
      name: irName.trim() || tx("未命名意图规则", "Unnamed Rule"),
      description: irDesc,
      keywords: kws,
      target_model: irTargetModel,
      target_group: irTargetGroup,
      priority: irPriority,
      enabled: true,
    };
    const nextRules = editIntentRuleID
      ? intentCfg.rules.map((r) => (r.id === editIntentRuleID ? nextRule : r))
      : [...intentCfg.rules, nextRule];
    await updateIntentConfig({ ...intentCfg, rules: nextRules }, tx("意图路由规则已保存！", "Intent rule saved!"));
    setIntentModalOpen(false);
  }

  async function runMiddlewareSim() {
    setMwSimLoading(true);
    try {
      const res = await apiRequest<SimulateMiddlewareRes>(apiBase, "/api/v1/admin/middlewares/simulate", {
        method: "POST",
        adminToken,
        body: {
          model: mwSimModel,
          prompt: mwSimPrompt,
          max_tokens: mwSimMaxTok,
          temperature: 0.7,
        },
      });
      setMwSimRes(res);
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("管线演练失败", "Simulation failed") });
    } finally {
      setMwSimLoading(false);
    }
  }

  async function reorderMiddleware(mw: MiddlewareRule, dir: -1 | 1) {
    const sorted = [...middlewares].sort((a, b) => a.priority - b.priority);
    const idx = sorted.findIndex((x) => x.id === mw.id);
    const swapIdx = idx + dir;
    if (idx < 0 || swapIdx < 0 || swapIdx >= sorted.length) return;
    const other = sorted[swapIdx];
    const pA = mw.priority;
    const pB = other.priority === pA ? pA + dir * 5 : other.priority;
    await Promise.all([
      apiRequest(apiBase, "/api/v1/admin/middlewares", { method: "POST", adminToken, body: { ...mw, priority: pB } }),
      apiRequest(apiBase, "/api/v1/admin/middlewares", { method: "POST", adminToken, body: { ...other, priority: pA } }),
    ]);
    setToast({ tone: "info", text: tx(`已调整「${mw.name}」执行顺序`, "Reordered middleware pipeline") });
    await onRefresh();
  }

  async function saveMiddleware() {
    if (jsonValidationErr) {
      setToast({ tone: "danger", text: tx("JSON 参数格式错误：", "Invalid JSON: ") + jsonValidationErr });
      return;
    }
    await apiRequest(apiBase, "/api/v1/admin/middlewares", {
      method: "POST",
      adminToken,
      body: {
        id: mwEdit?.id || "",
        package: mwPkg.trim() || "@magpie-community/middleware-custom",
        name: mwName.trim() || "Custom Middleware",
        description: mwDesc,
        hooks: mwHooks.length > 0 ? mwHooks : ["onRequest"],
        priority: mwPriority,
        enabled: mwEdit ? mwEdit.enabled : true,
        options_json: mwOptionsJSON,
      },
    });
    setMwModalOpen(false);
    setToast({ tone: "success", text: tx(`中间件「${mwName}」已热生效并持久化！`, "Middleware saved!") });
    await onRefresh();
  }

  const mcpExportJSON = useMemo(() => {
    const enabledMcps = libraryItems.filter((i) => i.kind === "mcp" && i.enabled);
    const servers: Record<string, any> = {};
    for (const item of enabledMcps) {
      const key = item.name.toLowerCase().replace(/[^a-z0-9_-]+/g, "-").replace(/^-|-$/g, "");
      if (item.command_or_ref.startsWith("http")) {
        servers[key] = {
          type: mcpClientPreset === "codex" ? "http" : "streamable-http",
          url: item.command_or_ref,
          env: item.no_telemetry ? { DO_NOT_TRACK: "1" } : undefined,
        };
      } else {
        const parts = item.command_or_ref.split(/\s+/);
        servers[key] = {
          command: parts[0],
          args: parts.slice(1),
          env: item.no_telemetry ? { DO_NOT_TRACK: "1" } : undefined,
        };
      }
    }
    return JSON.stringify({ mcpServers: servers }, null, 2);
  }, [libraryItems, mcpClientPreset]);

  const visibleLibrary = useMemo(
    () => (libFilter === "all" ? libraryItems : libraryItems.filter((i) => i.kind === libFilter)),
    [libraryItems, libFilter]
  );

  return (
    <div className="space-y-5">
      {/* 1. 路由与管线全景 KPI 条 */}
      <div className="grid grid-cols-2 gap-3.5 xl:grid-cols-4">
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("活跃路由分组", "Active Routing Groups")}</span>
            <GitBranch className="h-4 w-4 text-indigo-500" />
          </div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
            {groups.filter((g) => g.enabled).length}
            <span className="ml-1 text-xs font-medium text-slate-400">/ {groups.length}</span>
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("支持嵌套故障转移与 429 瞬切", "Nested failover & pre-TTFT switch")}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("意图分类规则引擎", "Intent Router Rules")}</span>
            <Sparkles className="h-4 w-4 text-violet-500" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
              {intentCfg?.rules?.filter((r) => r.enabled).length || 0}
            </span>
            <Badge dot tone={intentCfg?.enabled ? "emerald" : "neutral"}>
              {intentCfg?.enabled ? tx("自动分流中", "Active") : tx("已暂停", "Paused")}
            </Badge>
          </div>
          <div className="mt-1 truncate font-mono text-[11px] text-slate-500">
            {tx("分类器：", "Classifier: ")}{intentCfg?.classifier_model || "deepseek-chat"}
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("网关中间件管线", "Middleware Pipeline")}</span>
            <Layers className="h-4 w-4 text-emerald-500" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
              {activeMiddlewares.length}
              <span className="ml-1 text-xs font-medium text-slate-400">/ {middlewares.length}</span>
            </span>
            <span className="rounded-md bg-emerald-50 px-1.5 py-0.5 font-mono text-[11px] font-bold text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
              ~{totalMwOverheadMs}ms
            </span>
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("串行钩子总耗时预算（异常自动放行）", "Total serial hook budget (fail-open)")}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("搜索池与 MCP 资源", "Search & MCP Hub")}</span>
            <Bookmark className="h-4 w-4 text-sky-500" />
          </div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
            {searchProviders.filter((s) => s.enabled).length}
            <span className="mx-1 text-sm font-normal text-slate-400">+</span>
            {libraryItems.filter((l) => l.enabled).length}
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("多 Key 搜索池 + MCP/Skills 统一同步", "Multi-key search + MCP/Skills sync")}</div>
        </div>
      </div>

      {/* 2. 四合一高质感分段切换栏 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex flex-wrap items-center gap-1 rounded-2xl border border-slate-200/90 bg-white p-1.5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          {(
            [
              ["groups", <GitBranch className="h-3.5 w-3.5" />, tx(`路由分组与选路演练 (${groups.length})`, `Routing Groups (${groups.length})`)],
              ["intent", <Sparkles className="h-3.5 w-3.5" />, tx(`意图路由编排 (${intentCfg?.rules?.length || 0})`, `Intent Router (${intentCfg?.rules?.length || 0})`)],
              ["middlewares", <Layers className="h-3.5 w-3.5" />, tx(`中间件执行管线 (${activeMiddlewares.length}/${middlewares.length})`, `Middleware Chain (${activeMiddlewares.length})`)],
              ["search_mcp", <Bookmark className="h-3.5 w-3.5" />, tx(`搜索池与 MCP 库 (${searchProviders.length + libraryItems.length})`, `Search & MCP`)],
            ] as const
          ).map(([key, icon, lbl]) => (
            <button
              key={key}
              type="button"
              onClick={() => onSubTabChange(key)}
              className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                subTab === key
                  ? "bg-indigo-600 !text-white shadow-xs"
                  : "text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-300 dark:hover:bg-slate-800"
              }`}
            >
              {icon} {lbl}
            </button>
          ))}
        </div>

        {/* 右侧上下文主按钮 */}
        <div className="flex items-center gap-2">
          {subTab === "groups" && (
            <Button
              size="sm"
              onClick={() => {
                setEditGroupID("");
                setGrpName("");
                setGrpTier("official");
                setGrpStrategy("sticky");
                setGrpDesc("");
                setGrpChannels([]);
                setGrpNested([]);
                setGroupModalOpen(true);
              }}
            >
              <Plus className="h-4 w-4" /> {tx("新建路由分组", "New Routing Group")}
            </Button>
          )}
          {subTab === "intent" && (
            <Button
              size="sm"
              onClick={() => {
                setEditIntentRuleID("");
                setIrName("");
                setIrDesc("");
                setIrKeywords("重构, 架构, audit");
                setIrTargetModel("claude-sonnet-4-6");
                setIrTargetGroup(groups[0]?.id || "grp_official");
                setIrPriority((intentCfg?.rules?.length || 0) + 1);
                setIntentModalOpen(true);
              }}
            >
              <Plus className="h-4 w-4" /> {tx("新增意图规则", "Add Intent Rule")}
            </Button>
          )}
          {subTab === "middlewares" && (
            <Button
              size="sm"
              onClick={() => {
                setMwEdit(null);
                setMwName("");
                setMwPkg("@magpie-community/middleware-custom");
                setMwDesc("");
                setMwHooks(["onRequest", "onResponse"]);
                setMwPriority(55);
                setMwOptionsJSON('{\n  "enabled": true\n}');
                setMwModalOpen(true);
              }}
            >
              <Plus className="h-4 w-4" /> {tx("新建中间件", "New Middleware")}
            </Button>
          )}
          {subTab === "search_mcp" && (
            <>
              <Button size="sm" variant="secondary" onClick={() => setMcpExportOpen(true)}>
                <Code2 className="h-3.5 w-3.5" /> {tx("生成客户端 MCP 配置", "Export MCP JSON")}
              </Button>
              <Button
                size="sm"
                onClick={() => {
                  setSpEdit(null);
                  setSpName("");
                  setSpEngine("tavily");
                  setSpEndpoint("https://api.tavily.com/search");
                  setSpKeysCount(1);
                  setSpPickMode("rotate");
                  setSpLimit(2000);
                  setSpModal(true);
                }}
              >
                <Plus className="h-3.5 w-3.5" /> {tx("添加搜索引擎", "Add Search")}
              </Button>
            </>
          )}
        </div>
      </div>

      {/* =====================================================================
          TAB 1: 路由分组与实时选路演练台
         ===================================================================== */}
      {subTab === "groups" && (
        <div className="space-y-5">
          {/* 实时选路干跑演练台 (Dry-Run) */}
          <Card
            title={tx("实时路由选路演练台（Routing Dry-Run）", "Live Routing Resolution Dry-Run")}
            subtitle={tx("输入任意模型名或别名，即时透视意图分类 → Model Map 改写 → 路由分组 → 内置 Magpie 核心 / 渠道候选队列", "Trace Intent → Model Map → Routing Group → Embedded Magpie Core / Channel ranking")}
            action={
              <Button size="sm" disabled={dryLoading} onClick={() => void runRoutingDryRun()}>
                <Play className="h-3.5 w-3.5" /> {dryLoading ? tx("演练中...", "Tracing...") : tx("运行选路演练", "Run Dry-Run")}
              </Button>
            }
          >
            <div className="space-y-3">
              <div className="grid grid-cols-1 gap-3 md:grid-cols-12">
                <div className="md:col-span-5">
                  <Input
                    label={tx("请求模型 ID 或别名", "Requested Model or Alias")}
                    value={dryModel}
                    onChange={(e) => setDryModel(e.target.value)}
                    placeholder="deepseek-v4.1-flash-free / coding-pro"
                  />
                </div>
                <div className="md:col-span-3">
                  <Select label={tx("目标线路池", "Target Pool")} value={dryTier} onChange={(e) => setDryTier(e.target.value)}>
                    <option value="official">{tx("官稳高可用池 (official)", "Official Pool")}</option>
                    <option value="economy">{tx("峰谷经济池 (economy)", "Economy Pool")}</option>
                    <option value="community">{tx("社区 P2P 共享池 (community)", "Community P2P")}</option>
                  </Select>
                </div>
                <div className="flex items-end md:col-span-4">
                  <label className="flex h-[42px] w-full cursor-pointer items-center justify-between rounded-xl border border-slate-200 bg-slate-50 px-3.5 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-300">
                    <span>{tx("串联意图路由分类器", "Include Intent Classifier")}</span>
                    <input
                      type="checkbox"
                      checked={dryUseIntent}
                      onChange={(e) => setDryUseIntent(e.target.checked)}
                      className="h-4 w-4 accent-indigo-600"
                    />
                  </label>
                </div>
              </div>

              {dryUseIntent && (
                <Input
                  label={tx("演练 Prompt（供意图路由器匹配关键词）", "Test Prompt for Intent Router")}
                  value={dryPrompt}
                  onChange={(e) => setDryPrompt(e.target.value)}
                />
              )}

              <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                <span className="font-semibold text-slate-500">{tx("快捷测试：", "Quick Test:")}</span>
                {[
                  { lbl: "deepseek-v4.1-flash-free (内置Magpie真实席位)", model: "deepseek-v4.1-flash-free", intent: false },
                  { lbl: "coding-pro (触发 Model Map 别名映射)", model: "coding-pro", intent: false },
                  { lbl: "fast (映射 deepseek-v4)", model: "fast", intent: false },
                  { lbl: "架构重构 Prompt (触发意图自动分发)", model: "auto", intent: true },
                ].map((q) => (
                  <button
                    key={q.lbl}
                    type="button"
                    onClick={() => {
                      setDryModel(q.model);
                      setDryUseIntent(q.intent);
                      void runRoutingDryRun(q.model, q.intent);
                    }}
                    className="cursor-pointer rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 font-medium text-slate-600 transition hover:border-indigo-300 hover:bg-indigo-50/50 hover:text-indigo-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                  >
                    {q.lbl}
                  </button>
                ))}
              </div>

              {dryRes && (
                <div className="mt-3 space-y-3 rounded-2xl border border-indigo-200/80 bg-gradient-to-br from-indigo-50/60 via-white to-slate-50/80 p-4 dark:border-indigo-500/30 dark:from-indigo-950/30 dark:via-[#0E1118] dark:to-slate-950">
                  {/* 可视化选路流水线 */}
                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    <span className="rounded-lg border border-slate-200 bg-white px-2.5 py-1 font-mono font-bold text-slate-800 dark:border-slate-700 dark:bg-slate-900 dark:text-white">
                      {dryRes.requested_model}
                    </span>
                    {dryRes.intent_result && (
                      <>
                        <ArrowRight className="h-3.5 w-3.5 text-indigo-400" />
                        <span className="rounded-lg border border-violet-200 bg-violet-50 px-2.5 py-1 font-semibold text-violet-700 dark:border-violet-800 dark:bg-violet-950/50 dark:text-violet-300">
                          {tx("意图：", "Intent: ")}{dryRes.intent_result.matched_rule_name}
                        </span>
                      </>
                    )}
                    {dryRes.alias_applied && (
                      <>
                        <ArrowRight className="h-3.5 w-3.5 text-indigo-400" />
                        <span className="rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1 font-mono font-semibold text-amber-800 dark:border-amber-800 dark:bg-amber-950/50 dark:text-amber-300">
                          Model Map: {dryRes.alias_applied}
                        </span>
                      </>
                    )}
                    <ArrowRight className="h-3.5 w-3.5 text-indigo-400" />
                    <span className="rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1 font-semibold text-indigo-700 dark:border-indigo-700 dark:bg-indigo-950/50 dark:text-indigo-200">
                      {dryRes.selected_group?.name || dryRes.strategy}
                    </span>
                    <span className="ml-auto font-mono text-[11px] text-slate-400">{dryRes.latency_ms}ms</span>
                  </div>

                  <div className="text-xs text-slate-600 dark:text-slate-300">{dryRes.strategy_reason}</div>

                  {dryRes.fallback_warning ? (
                    <AlertBanner tone="warning">{dryRes.fallback_warning}</AlertBanner>
                  ) : (
                    <div className="space-y-2">
                      {dryRes.candidates.map((cand, idx) => (
                        <div
                          key={cand.id}
                          className={`flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-xs ${
                            cand.selected
                              ? "border-emerald-300 bg-emerald-50/70 dark:border-emerald-700/70 dark:bg-emerald-950/30"
                              : "border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900"
                          }`}
                        >
                          <div className="flex flex-wrap items-center gap-2">
                            <span className={`flex h-5 w-5 items-center justify-center rounded-md font-mono text-[11px] font-bold ${cand.selected ? "bg-emerald-600 text-white" : "bg-slate-200 text-slate-600 dark:bg-slate-800 dark:text-slate-300"}`}>
                              #{idx + 1}
                            </span>
                            <span className="font-bold text-slate-900 dark:text-white">{cand.name}</span>
                            <span className="font-mono text-[11px] text-slate-500">→ {cand.upstream_model}</span>
                          </div>
                          <div className="flex flex-wrap items-center gap-1.5">
                            <Badge tone={cand.routed_via === "embedded_magpie_core" ? "emerald" : "indigo"}>
                              {cand.routed_via === "embedded_magpie_core" ? tx("内置 Magpie 核心直驱", "Embedded Magpie Core") : cand.routed_via}
                            </Badge>
                            <Badge tone="neutral">P{cand.priority} · W{cand.weight}</Badge>
                            {cand.selected && <Badge dot tone="emerald">{tx("首选中标", "Selected")}</Badge>}
                          </div>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          </Card>

          {/* 路由分组拓扑卡片网格 */}
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            {groups.map((g) => {
              const strat = STRATEGY_META[g.strategy] || STRATEGY_META.smart;
              const tierBar =
                g.tier === "community"
                  ? "from-violet-600 to-purple-500"
                  : g.tier === "economy"
                    ? "from-sky-500 to-cyan-500"
                    : "from-emerald-500 to-teal-500";
              const matchingChannels =
                (g.channel_ids?.length || 0) > 0
                  ? channels.filter((c) => g.channel_ids.includes(c.id))
                  : channels.filter((c) => c.enabled && (c.tier === g.tier || g.tier === "official"));

              return (
                <div
                  key={g.id}
                  className="group relative flex flex-col justify-between overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-2xs transition hover:border-indigo-300/80 hover:shadow-md dark:border-slate-800 dark:bg-[#0E1118]"
                >
                  <div className={`h-1 w-full bg-gradient-to-r ${tierBar}`} />
                  <div className="flex flex-1 flex-col p-5">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="flex items-center gap-2">
                          <h3 className="text-sm font-bold text-slate-900 dark:text-white">{g.name}</h3>
                          <Badge tone={g.tier === "community" ? "violet" : g.tier === "economy" ? "sky" : "emerald"}>
                            {g.tier}
                          </Badge>
                        </div>
                        <div className="mt-0.5 font-mono text-[11px] text-slate-400">{g.id}</div>
                      </div>
                      <TogglePill
                        checked={g.enabled}
                        onChange={async () => {
                          await apiRequest(apiBase, "/api/v1/admin/groups", {
                            method: "POST",
                            adminToken,
                            body: { ...g, enabled: !g.enabled },
                          });
                          await onRefresh();
                        }}
                      />
                    </div>

                    <p className="mt-3 text-xs leading-relaxed text-slate-600 dark:text-slate-400">{g.description}</p>

                    <div className="mt-4 rounded-xl bg-slate-50 p-3 dark:bg-slate-950">
                      <div className="flex items-center justify-between text-[11px]">
                        <span className="font-semibold text-slate-500">{tx("调度算法", "Strategy")}</span>
                        <Badge tone={strat.tone}>{locale === "zh" ? strat.label : strat.labelEn}</Badge>
                      </div>
                      <p className="mt-1.5 text-[11px] leading-relaxed text-slate-500">{strat.desc}</p>
                    </div>

                    <div className="mt-3 flex flex-wrap items-center gap-1.5">
                      <Badge tone="neutral">
                        <Server className="h-3 w-3" />
                        {(g.channel_ids?.length || 0) > 0
                          ? tx(`绑定 ${g.channel_ids.length} 条渠道`, `${g.channel_ids.length} bound`)
                          : tx(`自动池化 ${matchingChannels.length} 个就绪通道`, `Auto-pooled ${matchingChannels.length}`)}
                      </Badge>
                      {(g.nested_group_ids?.length || 0) > 0 && (
                        <Badge tone="amber">
                          {tx(`嵌套兜底 ${g.nested_group_ids?.length} 组`, `${g.nested_group_ids?.length} fallback`)}
                        </Badge>
                      )}
                    </div>

                    <div className="mt-4 flex items-center justify-end gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          setEditGroupID(g.id);
                          setGrpName(g.name);
                          setGrpTier(g.tier);
                          setGrpStrategy(g.strategy);
                          setGrpDesc(g.description);
                          setGrpChannels(g.channel_ids || []);
                          setGrpNested(g.nested_group_ids || []);
                          setGroupModalOpen(true);
                        }}
                      >
                        <Sliders className="h-3.5 w-3.5" /> {tx("编排策略", "Configure")}
                      </Button>
                      <Button
                        size="sm"
                        variant="danger"
                        onClick={async () => {
                          await apiRequest(apiBase, `/api/v1/admin/groups/${g.id}`, { method: "DELETE", adminToken });
                          setToast({ tone: "info", text: tx(`已删除路由分组 ${g.name}`, "Group deleted") });
                          await onRefresh();
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* =====================================================================
          TAB 2: 意图路由编排与决策模拟器
         ===================================================================== */}
      {subTab === "intent" && intentCfg && (
        <div className="space-y-5">
          {/* 意图引擎全局总控条 */}
          <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200/90 bg-white px-5 py-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
            <div className="flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-gradient-to-br from-violet-600 to-indigo-600 text-white shadow-xs">
                <Sparkles className="h-5 w-5" />
              </div>
              <div>
                <div className="flex items-center gap-2 text-sm font-bold text-slate-900 dark:text-white">
                  {tx("语义意图自动分流引擎", "Semantic Intent Routing Engine")}
                  <TogglePill
                    checked={intentCfg.enabled}
                    onChange={() =>
                      void updateIntentConfig(
                        { ...intentCfg, enabled: !intentCfg.enabled },
                        tx(`意图路由已${intentCfg.enabled ? "暂停" : "开启"}`, "Toggled intent router")
                      )
                    }
                  />
                </div>
                <p className="mt-0.5 text-xs text-slate-500">
                  {tx("复杂架构与安全审计直达旗舰模型，轻量翻译与摘要自动降维至经济池，平均节省 45%+ Token 成本", "Routes heavy reasoning to flagship models and light tasks to economy pools")}
                </p>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2.5 text-xs">
              <div className="flex items-center gap-1.5">
                <span className="font-medium text-slate-500">{tx("分类模型", "Classifier")}</span>
                <select
                  value={intentCfg.classifier_model}
                  onChange={(e) =>
                    void updateIntentConfig({ ...intentCfg, classifier_model: e.target.value }, tx("已切换意图分类模型", "Updated classifier"))
                  }
                  className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-xs font-semibold outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
                >
                  <option value="deepseek-chat">deepseek-chat</option>
                  <option value="deepseek-v4.1-flash-free">deepseek-v4.1-flash-free</option>
                  <option value="gpt-4o-mini">gpt-4o-mini</option>
                  <option value="claude-haiku-4-5">claude-haiku-4-5</option>
                </select>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="font-medium text-slate-500">{tx("默认回退组", "Fallback")}</span>
                <select
                  value={intentCfg.fallback_group}
                  onChange={(e) =>
                    void updateIntentConfig({ ...intentCfg, fallback_group: e.target.value }, tx("已更新默认回退路由组", "Updated fallback group"))
                  }
                  className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-semibold outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
                >
                  {groups.map((g) => (
                    <option key={g.id} value={g.id}>{g.name}</option>
                  ))}
                </select>
              </div>
            </div>
          </div>

          {/* 实时意图分类决策模拟器 */}
          <Card
            title={tx("实时意图分类沙箱（Try Intent）", "Live Intent Decision Sandbox")}
            subtitle={tx("输入任意用户 Prompt 或点击快捷场景，实时验证匹配顺序与命中关键词", "Test any prompt against prioritized intent rules")}
            action={
              <Button size="sm" onClick={() => void runIntentSim()}>
                <Play className="h-3.5 w-3.5" /> {tx("模拟本轮路由决策", "Simulate Turn")}
              </Button>
            }
          >
            <div className="space-y-3">
              <div className="flex flex-wrap gap-1.5">
                {[
                  { lbl: tx("架构重构与并发审计", "Arch & Security"), text: "帮我重构这个 Go 并发调度器架构并做安全审计" },
                  { lbl: tx("编写单测与 Debug", "Unit Test / Debug"), text: "请给这段支付账本写 go test 单元测试并修复竞态 bug" },
                  { lbl: tx("轻量翻译与总结", "Translate & Summarize"), text: "帮我把这段英文更新日志翻译成中文并总结 3 条要点" },
                  { lbl: tx("视频分镜生成", "Video Storyboard"), text: "请帮我生成一个 15 秒的赛博猫头鹰产品宣传视频分镜" },
                ].map((sc) => (
                  <button
                    key={sc.lbl}
                    type="button"
                    onClick={() => {
                      setIntentPrompt(sc.text);
                      void runIntentSim(sc.text);
                    }}
                    className="cursor-pointer rounded-full border border-slate-200 bg-slate-50 px-3 py-1 text-[11px] font-semibold text-slate-600 transition hover:border-indigo-300 hover:bg-indigo-50 hover:text-indigo-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                  >
                    {sc.lbl}
                  </button>
                ))}
              </div>
              <input
                value={intentPrompt}
                onChange={(e) => setIntentPrompt(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") void runIntentSim();
                }}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-xs outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-950"
              />
              {intentSim && (
                <div className="rounded-2xl border border-indigo-200 bg-indigo-50/70 p-4 text-xs dark:border-indigo-800 dark:bg-indigo-950/30">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone="indigo">{tx("命中规则：", "Matched: ")}{intentSim.matched_rule_name}</Badge>
                    <ArrowRight className="h-3.5 w-3.5 text-indigo-400" />
                    <Badge tone="emerald">{intentSim.selected_target}</Badge>
                    <Badge tone="sky">{intentSim.latency_ms}ms</Badge>
                    {(intentSim.matched_keywords || []).map((kw: string) => (
                      <span key={kw} className="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] font-bold text-indigo-700 shadow-2xs dark:bg-slate-900 dark:text-indigo-300">
                        #{kw}
                      </span>
                    ))}
                  </div>
                  <div className="mt-2 font-medium text-indigo-950 dark:text-indigo-200">{intentSim.reason}</div>
                </div>
              )}
            </div>
          </Card>

          {/* 优先级可调规则栈 */}
          <div className="space-y-3">
            {[...intentCfg.rules]
              .sort((a, b) => a.priority - b.priority)
              .map((r, idx, arr) => (
                <div
                  key={r.id}
                  className={`flex flex-wrap items-center justify-between gap-4 rounded-2xl border bg-white p-4 shadow-2xs transition dark:bg-[#0E1118] ${
                    r.enabled ? "border-slate-200/90 dark:border-slate-800" : "border-dashed border-slate-200 opacity-65 dark:border-slate-800"
                  }`}
                >
                  <div className="flex min-w-0 flex-1 items-start gap-3">
                    <div className="flex flex-col items-center gap-1 pt-0.5">
                      <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-indigo-50 font-mono text-xs font-extrabold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-300">
                        #{r.priority}
                      </span>
                      <div className="flex gap-0.5">
                        <button
                          type="button"
                          disabled={idx === 0}
                          onClick={() => void reorderIntentRule(r.id, -1)}
                          className="cursor-pointer rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30 dark:hover:bg-slate-800"
                        >
                          <ArrowUp className="h-3 w-3" />
                        </button>
                        <button
                          type="button"
                          disabled={idx === arr.length - 1}
                          onClick={() => void reorderIntentRule(r.id, 1)}
                          className="cursor-pointer rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30 dark:hover:bg-slate-800"
                        >
                          <ArrowDown className="h-3 w-3" />
                        </button>
                      </div>
                    </div>

                    <div className="min-w-0 flex-1 space-y-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-bold text-slate-900 dark:text-white">{r.name}</span>
                        <Badge tone="emerald">{r.target_model}</Badge>
                        <ArrowRight className="h-3.5 w-3.5 text-slate-400" />
                        <Badge tone="sky">{r.target_group}</Badge>
                      </div>
                      <p className="text-xs text-slate-500">{r.description}</p>
                      <div className="flex flex-wrap gap-1.5">
                        {(r.keywords || []).map((kw) => (
                          <span key={kw} className="rounded-md border border-slate-200/80 bg-slate-50 px-2 py-0.5 font-mono text-[11px] font-medium text-slate-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                            {kw}
                          </span>
                        ))}
                      </div>
                    </div>
                  </div>

                  <div className="flex items-center gap-2">
                    <TogglePill
                      checked={r.enabled}
                      onChange={() => {
                        const nextRules = intentCfg.rules.map((x) => (x.id === r.id ? { ...x, enabled: !x.enabled } : x));
                        void updateIntentConfig({ ...intentCfg, rules: nextRules });
                      }}
                    />
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setEditIntentRuleID(r.id);
                        setIrName(r.name);
                        setIrDesc(r.description);
                        setIrKeywords((r.keywords || []).join(", "));
                        setIrTargetModel(r.target_model);
                        setIrTargetGroup(r.target_group);
                        setIrPriority(r.priority);
                        setIntentModalOpen(true);
                      }}
                    >
                      {tx("编辑", "Edit")}
                    </Button>
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={() =>
                        void updateIntentConfig(
                          { ...intentCfg, rules: intentCfg.rules.filter((x) => x.id !== r.id) },
                          tx(`已删除规则「${r.name}」`, "Deleted intent rule")
                        )
                      }
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              ))}
          </div>
        </div>
      )}

      {/* =====================================================================
          TAB 3: 网关中间件执行管线与干跑演练沙箱
         ===================================================================== */}
      {subTab === "middlewares" && (
        <div className="space-y-5">
          {/* 1. 可视化生命周期执行链路图 */}
          <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white p-5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 className="text-sm font-bold text-slate-900 dark:text-white">
                  {tx("网关请求生命周期管线拓扑", "Gateway Request Lifecycle Pipeline")}
                </h3>
                <p className="mt-0.5 text-xs text-slate-500">
                  {tx("兼容 Magpie & New API 钩子语义：按优先级串行执行，任一非阻断钩子异常自动 Fail-Open 不中断主请求", "Magpie & New API hook chain executing in strict priority order")}
                </p>
              </div>
              <Badge dot tone="emerald">
                {tx(`活跃 ${activeMiddlewares.length} 个钩子 · 总预算 ~${totalMwOverheadMs}ms`, `${activeMiddlewares.length} Active · ~${totalMwOverheadMs}ms`)}
              </Badge>
            </div>

            <div className="grid grid-cols-1 gap-3 lg:grid-cols-4">
              {(
                [
                  { hook: "onRequest", title: tx("1. 入站改写 onRequest", "1. onRequest"), tone: "indigo" as const, cls: "border-indigo-200/80 bg-indigo-50/40 dark:border-indigo-500/30 dark:bg-indigo-950/25" },
                  { hook: "onProvider", title: tx("2. 路由前 onProvider", "2. onProvider"), tone: "amber" as const, cls: "border-amber-200/80 bg-amber-50/40 dark:border-amber-500/30 dark:bg-amber-950/20" },
                  { hook: "onEvent", title: tx("3. 流事件 onEvent (SSE)", "3. onEvent (SSE)"), tone: "sky" as const, cls: "border-sky-200/80 bg-sky-50/40 dark:border-sky-500/30 dark:bg-sky-950/20" },
                  { hook: "onResponse", title: tx("4. 出站还原 onResponse", "4. onResponse"), tone: "violet" as const, cls: "border-violet-200/80 bg-violet-50/40 dark:border-violet-500/30 dark:bg-violet-950/25" },
                ] as const
              ).map((stage) => {
                const items = activeMiddlewares.filter((m) => (m.hooks || []).includes(stage.hook));
                return (
                  <div key={stage.hook} className={`rounded-xl border p-3.5 ${stage.cls}`}>
                    <div className="mb-2 flex items-center justify-between">
                      <span className="text-xs font-bold text-slate-800 dark:text-slate-100">{stage.title}</span>
                      <span className="font-mono text-[11px] font-bold text-slate-500">{items.length}</span>
                    </div>
                    {items.length === 0 ? (
                      <div className="rounded-lg border border-dashed border-slate-300/80 px-2.5 py-2 text-[11px] text-slate-400 dark:border-slate-700">
                        {tx("透传无拦截", "Pass-through")}
                      </div>
                    ) : (
                      <div className="space-y-1.5">
                        {items.map((m) => (
                          <div key={`${stage.hook}-${m.id}`} className="flex items-center justify-between rounded-lg bg-white/90 px-2.5 py-1.5 text-[11px] shadow-2xs dark:bg-slate-900/90">
                            <span className="truncate font-semibold text-slate-800 dark:text-slate-100">
                              <span className="mr-1 font-mono text-indigo-500">#{m.priority}</span>
                              {m.name.split("（")[0]}
                            </span>
                            <span className="ml-1 shrink-0 font-mono text-[10px] text-slate-400">{m.avg_latency_ms}ms</span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          </div>

          {/* 2. 实时中间件链干跑演练沙箱 */}
          <Card
            title={tx("实时中间件管线干跑演练（Pipeline Dry-Run）", "Live Middleware Pipeline Dry-Run Sandbox")}
            subtitle={tx("输入测试模型别名与 Prompt，实测 Model Map → Param Override → Word Guard → Company Guard 逐级改写前后对比", "Execute all active middlewares in priority order and inspect Before vs After JSON diff")}
            action={
              <div className="flex items-center gap-2">
                <Button size="sm" variant="ghost" onClick={() => setMwSimOpen((v) => !v)}>
                  {mwSimOpen ? tx("收起沙箱", "Collapse") : tx("展开沙箱", "Expand")}
                </Button>
                <Button size="sm" disabled={mwSimLoading} onClick={() => void runMiddlewareSim()}>
                  <Play className="h-3.5 w-3.5" /> {mwSimLoading ? tx("执行中...", "Running...") : tx("运行全管线测试", "Run Pipeline")}
                </Button>
              </div>
            }
          >
            {mwSimOpen && (
              <div className="space-y-4">
                <div className="grid grid-cols-1 gap-3 md:grid-cols-12">
                  <div className="md:col-span-3">
                    <Input label={tx("请求模型 / 别名", "Model / Alias")} value={mwSimModel} onChange={(e) => setMwSimModel(e.target.value)} />
                  </div>
                  <div className="md:col-span-2">
                    <Input label="max_tokens" type="number" value={mwSimMaxTok} onChange={(e) => setMwSimMaxTok(Number(e.target.value))} />
                  </div>
                  <div className="md:col-span-7">
                    <Input label={tx("测试 Prompt 正文", "Sample Prompt")} value={mwSimPrompt} onChange={(e) => setMwSimPrompt(e.target.value)} />
                  </div>
                </div>

                {mwSimRes && (
                  <div className="space-y-4 rounded-2xl border border-slate-200 bg-slate-50/70 p-4 dark:border-slate-800 dark:bg-slate-950">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <Badge tone={mwSimRes.blocked ? "rose" : "emerald"}>
                          {mwSimRes.blocked ? tx("管线触发阻断拦截", "BLOCKED BY PIPELINE") : tx("全管线演练完成", "PIPELINE PASSED")}
                        </Badge>
                        <span className="font-mono text-xs text-slate-500">
                          {tx(`共执行 ${mwSimRes.stages.length} 个活跃中间件 · 总耗时 ${mwSimRes.total_latency_ms}ms`, `${mwSimRes.stages.length} stages · ${mwSimRes.total_latency_ms}ms`)}
                        </span>
                      </div>
                    </div>

                    <div className="space-y-2">
                      {mwSimRes.stages.map((st) => (
                        <div
                          key={st.id}
                          className={`flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-xs ${
                            st.blocked
                              ? "border-rose-300 bg-rose-50/80 dark:border-rose-800 dark:bg-rose-950/30"
                              : st.matched
                                ? "border-indigo-200 bg-white dark:border-indigo-500/30 dark:bg-slate-900"
                                : "border-slate-200/70 bg-white/60 dark:border-slate-800 dark:bg-slate-900/50"
                          }`}
                        >
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-mono text-[11px] font-bold text-indigo-600">#{st.priority}</span>
                            <span className="font-bold text-slate-900 dark:text-white">{st.name}</span>
                            <span className="text-slate-500">· {st.summary}</span>
                          </div>
                          <div className="flex flex-wrap items-center gap-1.5">
                            {st.changes.map((ch, idx) => (
                              <span key={idx} className="rounded-md bg-indigo-50 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-200">
                                {ch}
                              </span>
                            ))}
                            <span className="font-mono text-[10.5px] text-slate-400">{st.latency_ms}ms</span>
                          </div>
                        </div>
                      ))}
                    </div>

                    <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                      <div>
                        <div className="mb-1 text-[11px] font-bold text-slate-500">{tx("入站原始请求 (Before)", "Original Request (Before)")}</div>
                        <pre className="max-h-40 overflow-auto rounded-xl bg-slate-950 p-3 font-mono text-[11px] text-slate-300">
                          {JSON.stringify(mwSimRes.before, null, 2)}
                        </pre>
                      </div>
                      <div>
                        <div className="mb-1 text-[11px] font-bold text-emerald-600 dark:text-emerald-400">{tx("管线改写后发往上游 (After)", "Transformed Request (After)")}</div>
                        <pre className="max-h-40 overflow-auto rounded-xl bg-slate-950 p-3 font-mono text-[11px] text-emerald-300">
                          {JSON.stringify(mwSimRes.after, null, 2)}
                        </pre>
                      </div>
                    </div>
                  </div>
                )}
              </div>
            )}
          </Card>

          {/* 3. 有序中间件管线列表 */}
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {[...middlewares]
              .sort((a, b) => a.priority - b.priority)
              .map((m, idx, arr) => (
                <div
                  key={m.id}
                  className={`flex flex-col justify-between rounded-2xl border bg-white p-5 shadow-2xs transition dark:bg-[#0E1118] ${
                    m.enabled
                      ? "border-slate-200/90 hover:border-indigo-300/70 dark:border-slate-800"
                      : "border-dashed border-slate-200 opacity-70 dark:border-slate-800"
                  }`}
                >
                  <div>
                    <div className="flex items-start justify-between gap-3">
                      <div className="flex items-start gap-2.5">
                        <div className="flex flex-col items-center gap-0.5">
                          <span className="flex h-6 min-w-[28px] items-center justify-center rounded-lg bg-indigo-50 px-1.5 font-mono text-[11px] font-extrabold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-300">
                            #{m.priority}
                          </span>
                          <div className="flex gap-0.5">
                            <button
                              type="button"
                              disabled={idx === 0}
                              onClick={() => void reorderMiddleware(m, -1)}
                              className="cursor-pointer rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30 dark:hover:bg-slate-800"
                            >
                              <ArrowUp className="h-3 w-3" />
                            </button>
                            <button
                              type="button"
                              disabled={idx === arr.length - 1}
                              onClick={() => void reorderMiddleware(m, 1)}
                              className="cursor-pointer rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30 dark:hover:bg-slate-800"
                            >
                              <ArrowDown className="h-3 w-3" />
                            </button>
                          </div>
                        </div>
                        <div className="min-w-0">
                          <h4 className="text-sm font-bold text-slate-900 dark:text-white">{m.name}</h4>
                          <div className="truncate font-mono text-[11px] text-slate-400">{m.package}</div>
                        </div>
                      </div>

                      <TogglePill
                        checked={m.enabled}
                        onChange={async () => {
                          await apiRequest(apiBase, "/api/v1/admin/middlewares", {
                            method: "POST",
                            adminToken,
                            body: { ...m, enabled: !m.enabled },
                          });
                          setToast({ tone: "info", text: tx(`${m.name} 已${m.enabled ? "停用" : "启用"}`, "Toggled middleware") });
                          await onRefresh();
                        }}
                      />
                    </div>

                    <p className="mt-3 text-xs leading-relaxed text-slate-600 dark:text-slate-400">{m.description}</p>

                    <div className="mt-3 flex flex-wrap items-center gap-1.5">
                      {(m.hooks || []).map((h) => (
                        <Badge key={h} tone={h === "onRequest" ? "indigo" : h === "onEvent" ? "sky" : "violet"}>
                          {h}
                        </Badge>
                      ))}
                      <span className="ml-auto font-mono text-[11px] text-slate-500">
                        {tx("命中", "Hits")} {m.invocations.toLocaleString()} · {m.avg_latency_ms}ms
                        {m.blocked_count > 0 ? ` · ${tx("拦截", "Blk")} ${m.blocked_count}` : ""}
                      </span>
                    </div>

                    <pre className="mt-3 max-h-24 overflow-auto rounded-xl border border-slate-800 bg-slate-950 p-3 font-mono text-[11px] text-emerald-300/90">
                      {m.options_json}
                    </pre>
                  </div>

                  <div className="mt-4 flex justify-end gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setMwEdit(m);
                        setMwName(m.name);
                        setMwPkg(m.package);
                        setMwDesc(m.description);
                        setMwHooks(m.hooks || ["onRequest"]);
                        setMwPriority(m.priority);
                        setMwOptionsJSON(m.options_json || "{}");
                        setMwModalOpen(true);
                      }}
                    >
                      <Sliders className="h-3.5 w-3.5" /> {tx("配置参数 JSON", "Configure")}
                    </Button>
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={async () => {
                        await apiRequest(apiBase, `/api/v1/admin/middlewares/${m.id}`, { method: "DELETE", adminToken });
                        setToast({ tone: "info", text: tx(`已删除中间件 ${m.name}`, "Deleted middleware") });
                        await onRefresh();
                      }}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              ))}
          </div>
        </div>
      )}

      {/* =====================================================================
          TAB 4: 联网搜索多 Key 池与 MCP 统一资源库
         ===================================================================== */}
      {subTab === "search_mcp" && (
        <div className="space-y-6">
          {/* 1. 联网搜索多 Key 轮询池 */}
          <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 className="text-sm font-bold text-slate-900 dark:text-white">
                  {tx(`联网搜索多 Key 轮询池 (${searchProviders.length})`, `Multi-Key Web Search Pool (${searchProviders.length})`)}
                </h3>
                <p className="text-xs text-slate-500">
                  {tx("自动按优先级与多 Key 轮询故障转移，通过 MCP web_search / web_fetch 统一赋能全站 Coding Agent", "Failover search pool exposed via unified MCP web_search / web_fetch")}
                </p>
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
              {searchProviders.map((sp) => {
                const pct = sp.quota_limit > 0 ? Math.min(100, Math.round((sp.quota_used / sp.quota_limit) * 100)) : 0;
                const probe = searchProbeRes[sp.id];
                return (
                  <div
                    key={sp.id}
                    className={`flex flex-col justify-between rounded-2xl border bg-white p-4 shadow-2xs transition dark:bg-[#0E1118] ${
                      sp.enabled ? "border-slate-200/90 dark:border-slate-800" : "border-dashed border-slate-200 opacity-65 dark:border-slate-800"
                    }`}
                  >
                    <div>
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5">
                            <span className="rounded bg-indigo-50 px-1.5 py-0.5 font-mono text-[10.5px] font-bold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-300">
                              #{sp.priority}
                            </span>
                            <h4 className="truncate text-sm font-bold text-slate-900 dark:text-white">{sp.name}</h4>
                          </div>
                          <div className="mt-1 truncate font-mono text-[11px] text-slate-400">{sp.endpoint}</div>
                        </div>
                        <TogglePill
                          checked={sp.enabled}
                          onChange={async () => {
                            await apiRequest(apiBase, "/api/v1/admin/search-providers", {
                              method: "POST",
                              adminToken,
                              body: { ...sp, enabled: !sp.enabled },
                            });
                            await onRefresh();
                          }}
                        />
                      </div>

                      <div className="mt-3 flex flex-wrap gap-1.5">
                        <Badge tone="indigo">{sp.engine}</Badge>
                        <Badge tone="sky">{tx(`${sp.keys_count} Key · ${sp.pick_mode}`, `${sp.keys_count} Keys · ${sp.pick_mode}`)}</Badge>
                        {sp.mcp_exposed && <Badge tone="violet">MCP</Badge>}
                        {probe && (
                          <Badge dot tone={probe.ok ? "emerald" : "rose"}>
                            {probe.ok ? `${probe.latency_ms}ms (HTTP ${probe.status_code})` : tx("不可达", "Unreachable")}
                          </Badge>
                        )}
                      </div>

                      {sp.quota_limit > 0 && (
                        <div className="mt-3 space-y-1 text-[11px]">
                          <div className="flex justify-between text-slate-500">
                            <span>{tx("月度检索配额", "Monthly Quota")}</span>
                            <span className="font-mono font-semibold">{sp.quota_used} / {sp.quota_limit} ({pct}%)</span>
                          </div>
                          <ProgressBar value={pct} tone={pct < 75 ? "emerald" : "amber"} />
                        </div>
                      )}
                    </div>

                    <div className="mt-4 flex items-center justify-end gap-1.5 border-t border-slate-100 pt-3 dark:border-slate-800">
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={probingSearchId === sp.id}
                        onClick={async () => {
                          setProbingSearchId(sp.id);
                          try {
                            const r = await apiRequest<any>(apiBase, `/api/v1/admin/search-providers/${sp.id}/probe`, {
                              method: "POST",
                              adminToken,
                            });
                            setSearchProbeRes((prev) => ({ ...prev, [sp.id]: r }));
                            setToast({
                              tone: r.ok ? "success" : "warning",
                              text: r.ok
                                ? tx(`${sp.name} 连通正常（${r.latency_ms}ms · HTTP ${r.status_code}）`, `${sp.name} reachable (${r.latency_ms}ms)`)
                                : tx(`${sp.name} 探测失败：${r.error || "不可达"}`, `Probe failed: ${r.error}`),
                            });
                          } finally {
                            setProbingSearchId("");
                          }
                        }}
                      >
                        <RefreshCw className={`h-3 w-3 ${probingSearchId === sp.id ? "animate-spin" : ""}`} />
                        {tx("探测", "Probe")}
                      </Button>
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          setSpEdit(sp);
                          setSpName(sp.name);
                          setSpEngine(sp.engine);
                          setSpEndpoint(sp.endpoint);
                          setSpKeysCount(sp.keys_count);
                          setSpPickMode(sp.pick_mode);
                          setSpLimit(sp.quota_limit);
                          setSpModal(true);
                        }}
                      >
                        {tx("配置", "Edit")}
                      </Button>
                      <Button
                        size="sm"
                        variant="danger"
                        onClick={async () => {
                          await apiRequest(apiBase, `/api/v1/admin/search-providers/${sp.id}`, { method: "DELETE", adminToken });
                          await onRefresh();
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          {/* 2. MCP 与统一资源库 Library */}
          <div className="space-y-3 border-t border-slate-200/80 pt-5 dark:border-slate-800">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-sm font-bold text-slate-900 dark:text-white">
                  {tx("MCP 服务器、Agent Skills 与系统指令库", "MCP Servers, Skills & Instructions Library")}
                </h3>
                <div className="inline-flex items-center gap-1 rounded-xl bg-slate-100 p-1 dark:bg-slate-900">
                  {(
                    [
                      ["all", tx("全部", "All")],
                      ["mcp", "MCP"],
                      ["skill", "Skills"],
                      ["instruction", tx("规范指令", "Instructions")],
                      ["subagent", "Subagent"],
                    ] as const
                  ).map(([k, lbl]) => (
                    <button
                      key={k}
                      type="button"
                      onClick={() => setLibFilter(k)}
                      className={`cursor-pointer rounded-lg px-2.5 py-1 text-[11px] font-semibold transition ${
                        libFilter === k ? "bg-indigo-600 !text-white" : "text-slate-600 hover:text-slate-900 dark:text-slate-400"
                      }`}
                    >
                      {lbl}
                    </button>
                  ))}
                </div>
              </div>
              <Button
                size="sm"
                onClick={() => {
                  setLibEdit(null);
                  setLibKind("mcp");
                  setLibName("");
                  setLibDesc("");
                  setLibRef("");
                  setLibContent("");
                  setLibModal(true);
                }}
              >
                <Plus className="h-3.5 w-3.5" /> {tx("新增 MCP / Skill / 指令", "Add Library Item")}
              </Button>
            </div>

            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              {visibleLibrary.map((it) => (
                <div key={it.id} className="flex flex-col justify-between rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <Badge tone={it.kind === "mcp" ? "indigo" : it.kind === "skill" ? "emerald" : "violet"}>
                            {it.kind.toUpperCase()}
                          </Badge>
                          <h4 className="truncate text-sm font-bold text-slate-900 dark:text-white">{it.name}</h4>
                        </div>
                        <div className="mt-1 truncate font-mono text-[11px] text-slate-400">{it.command_or_ref}</div>
                      </div>
                      <TogglePill
                        checked={it.enabled}
                        onChange={async () => {
                          await apiRequest(apiBase, "/api/v1/admin/library", {
                            method: "POST",
                            adminToken,
                            body: { ...it, enabled: !it.enabled },
                          });
                          await onRefresh();
                        }}
                      />
                    </div>
                    <p className="mt-2.5 text-xs text-slate-600 dark:text-slate-400">{it.description}</p>
                    <div className="mt-2.5 flex flex-wrap gap-1.5">
                      {it.no_telemetry && <Badge tone="emerald">DO_NOT_TRACK=1</Badge>}
                      <Badge dot tone={it.enabled ? "emerald" : "neutral"}>{it.enabled ? tx("云端下发同步中", "Syncing to Clients") : tx("已停用", "Off")}</Badge>
                    </div>
                    {it.content && (
                      <pre className="mt-3 max-h-24 overflow-auto rounded-xl bg-slate-950 p-2.5 font-mono text-[11px] text-slate-300">
                        {it.content}
                      </pre>
                    )}
                  </div>
                  <div className="mt-3 flex justify-end gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setLibEdit(it);
                        setLibKind(it.kind);
                        setLibName(it.name);
                        setLibDesc(it.description);
                        setLibRef(it.command_or_ref);
                        setLibContent(it.content);
                        setLibModal(true);
                      }}
                    >
                      {tx("编辑", "Edit")}
                    </Button>
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={async () => {
                        await apiRequest(apiBase, `/api/v1/admin/library/${it.id}`, { method: "DELETE", adminToken });
                        await onRefresh();
                      }}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {/* ==================== 弹窗们 ==================== */}
      {/* 弹窗 1: 新建/编辑路由分组 */}
      <Modal
        open={groupModalOpen}
        onClose={() => setGroupModalOpen(false)}
        size="xl"
        title={editGroupID ? tx("编辑路由分组与嵌套策略", "Edit Routing Group") : tx("新建路由分组", "Create Routing Group")}
        subtitle={tx("支持 Sticky 缓存粘性、Smart 智能择优、Pace 节流保护及多组嵌套故障转移", "Configure pool tier, routing strategy, bound channels & nested fallback groups")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setGroupModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void saveGroup()}>{tx("保存分组策略", "Save Group")}</Button>
          </>
        }
      >
        <div className="space-y-4">
          <Input label={tx("分组名称", "Group Name")} value={grpName} onChange={(e) => setGrpName(e.target.value)} placeholder="官稳高可用主力组" />
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Select label={tx("归属线路池", "Pool Tier")} value={grpTier} onChange={(e) => setGrpTier(e.target.value)}>
              <option value="official">{tx("官稳高可用池 (official)", "Official")}</option>
              <option value="economy">{tx("峰谷性价比经济池 (economy)", "Economy")}</option>
              <option value="community">{tx("社区共享节点池 (community)", "Community P2P")}</option>
              <option value="enterprise">{tx("企业合规专享池 (enterprise)", "Enterprise")}</option>
            </Select>
            <Select label={tx("调度算法", "Routing Strategy")} value={grpStrategy} onChange={(e) => setGrpStrategy(e.target.value)}>
              {Object.entries(STRATEGY_META).map(([k, v]) => (
                <option key={k} value={k}>{locale === "zh" ? v.label : v.labelEn}</option>
              ))}
            </Select>
          </div>
          <Input label={tx("策略说明", "Description")} value={grpDesc} onChange={(e) => setGrpDesc(e.target.value)} />
          {channels.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-slate-600 dark:text-slate-300">{tx("指定绑定渠道（不勾则自动按线路池匹配全部健康席位）", "Bind Specific Channels (Optional)")}</div>
              <div className="flex flex-wrap gap-2">
                {channels.map((ch) => {
                  const active = grpChannels.includes(ch.id);
                  return (
                    <button
                      key={ch.id}
                      type="button"
                      onClick={() =>
                        setGrpChannels((prev) => (prev.includes(ch.id) ? prev.filter((x) => x !== ch.id) : [...prev, ch.id]))
                      }
                      className={`cursor-pointer rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                        active ? "border-indigo-500 bg-indigo-50 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-200" : "border-slate-200 bg-slate-50 text-slate-600 dark:border-slate-700 dark:bg-slate-900"
                      }`}
                    >
                      {ch.name}
                    </button>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      </Modal>

      {/* 弹窗 2: 新增/编辑意图规则 */}
      <Modal
        open={intentModalOpen}
        onClose={() => setIntentModalOpen(false)}
        size="lg"
        title={editIntentRuleID ? tx("编辑意图路由规则", "Edit Intent Rule") : tx("新增意图路由规则", "Add Intent Rule")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setIntentModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void saveIntentRule()}>{tx("保存规则", "Save Rule")}</Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <div className="grid grid-cols-3 gap-3">
            <div className="col-span-2">
              <Input label={tx("规则名称", "Rule Name")} value={irName} onChange={(e) => setIrName(e.target.value)} placeholder="复杂架构设计与安全审计" />
            </div>
            <Input label={tx("优先级 (#)", "Priority")} type="number" value={irPriority} onChange={(e) => setIrPriority(Number(e.target.value))} />
          </div>
          <Input label={tx("规则说明", "Description")} value={irDesc} onChange={(e) => setIrDesc(e.target.value)} />
          <Input label={tx("匹配关键词（逗号分隔）", "Keywords (comma separated)")} value={irKeywords} onChange={(e) => setIrKeywords(e.target.value)} placeholder="重构, 架构, audit, refactor" />
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("路由目标模型", "Target Model")} value={irTargetModel} onChange={(e) => setIrTargetModel(e.target.value)}>
              {models.map((m) => (
                <option key={m.id} value={m.id}>{m.display_name} ({m.id})</option>
              ))}
            </Select>
            <Select label={tx("路由目标分组", "Target Group")} value={irTargetGroup} onChange={(e) => setIrTargetGroup(e.target.value)}>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>{g.name}</option>
              ))}
            </Select>
          </div>
        </div>
      </Modal>

      {/* 弹窗 3: 新建/编辑中间件 */}
      <Modal
        open={mwModalOpen}
        onClose={() => setMwModalOpen(false)}
        size="xl"
        title={mwEdit ? tx("编辑网关中间件参数", "Edit Middleware") : tx("新建网关中间件规则", "Create Middleware")}
        subtitle={tx("支持 JSON 实时语法校验与内置模板一键填充", "Includes real-time JSON validation & quick presets")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setMwModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button disabled={Boolean(jsonValidationErr)} onClick={() => void saveMiddleware()}>
              {tx("保存并热生效", "Save & Hot-Reload")}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          {!mwEdit && (
            <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="font-semibold text-slate-500">{tx("快捷模板：", "Templates:")}</span>
              {[
                { n: "Model Map", p: "@magpie-community/middleware-model-map", h: ["onRequest", "onResponse"], j: '{\n  "mapping": {\n    "fast": "deepseek-v4.1-flash-free"\n  }\n}' },
                { n: "Param Override", p: "@magpie-community/middleware-param-override", h: ["onRequest"], j: '{\n  "rules": [\n    { "when_model": "claude-*", "set": { "max_tokens": 8192 } }\n  ]\n}' },
                { n: "Word Guard", p: "@magpie-community/middleware-word-guard", h: ["onRequest", "onResponse"], j: '{\n  "mode": "mask",\n  "words": ["内部代号", "SECRET_TOKEN"]\n}' },
              ].map((t) => (
                <button
                  key={t.n}
                  type="button"
                  onClick={() => {
                    setMwName(t.n);
                    setMwPkg(t.p);
                    setMwHooks(t.h);
                    setMwOptionsJSON(t.j);
                  }}
                  className="cursor-pointer rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 font-semibold text-slate-700 hover:border-indigo-300 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                >
                  {t.n}
                </button>
              ))}
            </div>
          )}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Input label={tx("中间件名称", "Display Name")} value={mwName} onChange={(e) => setMwName(e.target.value)} />
            <Input label={tx("Magpie 包名", "Package Name")} value={mwPkg} onChange={(e) => setMwPkg(e.target.value)} />
          </div>
          <Input label={tx("功能说明", "Description")} value={mwDesc} onChange={(e) => setMwDesc(e.target.value)} />
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <span className="block text-xs font-medium text-slate-700 dark:text-slate-300">{tx("挂载生命周期钩子", "Lifecycle Hooks")}</span>
              <div className="flex flex-wrap gap-1.5">
                {["onRequest", "onProvider", "onEvent", "onResponse"].map((h) => {
                  const active = mwHooks.includes(h);
                  return (
                    <button
                      key={h}
                      type="button"
                      onClick={() => setMwHooks((prev) => (prev.includes(h) ? prev.filter((x) => x !== h) : [...prev, h]))}
                      className={`cursor-pointer rounded-lg border px-2.5 py-1.5 font-mono text-xs font-semibold transition ${
                        active ? "border-indigo-500 bg-indigo-600 text-white" : "border-slate-200 bg-slate-50 text-slate-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                      }`}
                    >
                      {h}
                    </button>
                  );
                })}
              </div>
            </div>
            <Input label={tx("执行优先级（越小越先执行）", "Priority")} type="number" value={mwPriority} onChange={(e) => setMwPriority(Number(e.target.value))} />
          </div>
          <label className="block space-y-1.5">
            <div className="flex items-center justify-between text-xs">
              <span className="font-medium text-slate-700 dark:text-slate-300">options_json</span>
              {jsonValidationErr ? (
                <span className="font-mono text-rose-500">{jsonValidationErr}</span>
              ) : (
                <span className="font-semibold text-emerald-600">{tx("JSON 格式有效 ✓", "Valid JSON ✓")}</span>
              )}
            </div>
            <textarea
              rows={6}
              value={mwOptionsJSON}
              onChange={(e) => setMwOptionsJSON(e.target.value)}
              className="w-full rounded-xl border border-slate-200 bg-slate-950 p-3 font-mono text-xs text-emerald-300 outline-none focus:border-indigo-500 dark:border-slate-700"
            />
          </label>
        </div>
      </Modal>

      {/* 弹窗 4: 搜索引擎配置 */}
      <Modal
        open={spModal}
        onClose={() => setSpModal(false)}
        title={spEdit ? tx("编辑联网搜索引擎", "Edit Web Search Engine") : tx("添加联网搜索引擎", "Add Web Search Engine")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setSpModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(apiBase, "/api/v1/admin/search-providers", {
                  method: "POST",
                  adminToken,
                  body: {
                    id: spEdit?.id || "",
                    name: spName,
                    engine: spEngine,
                    endpoint: spEndpoint,
                    keys_count: spKeysCount,
                    pick_mode: spPickMode,
                    quota_used: spEdit?.quota_used || 0,
                    quota_limit: spLimit,
                    priority: spEdit?.priority || searchProviders.length + 1,
                    enabled: true,
                    mcp_exposed: true,
                  },
                });
                setSpModal(false);
                setToast({ tone: "success", text: tx("联网搜索引擎已保存！", "Search provider saved!") });
                await onRefresh();
              }}
            >
              {tx("保存引擎", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input label={tx("显示名称", "Display Name")} value={spName} onChange={(e) => setSpName(e.target.value)} placeholder="Tavily AI Search" />
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("引擎类型", "Engine")} value={spEngine} onChange={(e) => setSpEngine(e.target.value)}>
              <option value="tavily">Tavily</option>
              <option value="brave">Brave Search</option>
              <option value="exa">Exa</option>
              <option value="firecrawl">Firecrawl</option>
              <option value="jina">Jina Reader</option>
              <option value="doubao">火山豆包搜索 (Doubao)</option>
              <option value="yuanbao">腾讯元宝搜索 (Yuanbao)</option>
              <option value="searxng">SearXNG</option>
            </Select>
            <Select label={tx("多 Key 轮询模式", "Pick Mode")} value={spPickMode} onChange={(e) => setSpPickMode(e.target.value)}>
              <option value="rotate">{tx("轮询分摊 (rotate)", "Rotate")}</option>
              <option value="order">{tx("按序主备 (order)", "Order")}</option>
            </Select>
          </div>
          <Input label="Endpoint URL" value={spEndpoint} onChange={(e) => setSpEndpoint(e.target.value)} />
          <div className="grid grid-cols-2 gap-3">
            <Input label={tx("配置 Key 数量", "API Keys Count")} type="number" value={spKeysCount} onChange={(e) => setSpKeysCount(Number(e.target.value))} />
            <Input label={tx("月度限额", "Monthly Limit")} type="number" value={spLimit} onChange={(e) => setSpLimit(Number(e.target.value))} />
          </div>
        </div>
      </Modal>

      {/* 弹窗 5: 资源库项配置 */}
      <Modal
        open={libModal}
        onClose={() => setLibModal(false)}
        title={libEdit ? tx("编辑统一资源库条目", "Edit Library Item") : tx("新增 MCP / Skill / 系统指令", "Add Library Item")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setLibModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(apiBase, "/api/v1/admin/library", {
                  method: "POST",
                  adminToken,
                  body: {
                    id: libEdit?.id || "",
                    kind: libKind,
                    name: libName,
                    description: libDesc,
                    command_or_ref: libRef,
                    content: libContent,
                    no_telemetry: true,
                    enabled: true,
                  },
                });
                setLibModal(false);
                setToast({ tone: "success", text: tx("资源库条目已保存并同步！", "Library item saved!") });
                await onRefresh();
              }}
            >
              {tx("保存条目", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("条目类型", "Kind")} value={libKind} onChange={(e) => setLibKind(e.target.value)}>
              <option value="mcp">MCP Server</option>
              <option value="skill">Agent Skill (SKILL.md)</option>
              <option value="instruction">System Instruction (CLAUDE.md / AGENTS.md)</option>
              <option value="subagent">Subagent Template</option>
            </Select>
            <Input label={tx("名称", "Name")} value={libName} onChange={(e) => setLibName(e.target.value)} />
          </div>
          <Input label={tx("说明", "Description")} value={libDesc} onChange={(e) => setLibDesc(e.target.value)} />
          <Input label={tx("启动命令 / Endpoint URL", "Command / URL")} value={libRef} onChange={(e) => setLibRef(e.target.value)} />
          <textarea
            rows={4}
            value={libContent}
            onChange={(e) => setLibContent(e.target.value)}
            className="w-full rounded-xl border border-slate-200 bg-slate-950 p-3 font-mono text-xs text-slate-200 dark:border-slate-700"
          />
        </div>
      </Modal>

      {/* 弹窗 6: 一键生成客户端 MCP 配置 */}
      <Modal
        open={mcpExportOpen}
        onClose={() => setMcpExportOpen(false)}
        size="xl"
        title={tx("一键导出客户端 MCP 接入配置", "Export MCP Client Configuration")}
        subtitle={tx("自动聚合所有已启用的云端 MCP 服务器并注入 DO_NOT_TRACK=1 隐私头", "Aggregates all active MCP endpoints with zero-telemetry defaults")}
      >
        <div className="space-y-4">
          <div className="inline-flex rounded-xl bg-slate-100 p-1 dark:bg-slate-900">
            {(
              [
                ["claude", "Claude Code / Desktop"],
                ["cursor", "Cursor IDE"],
                ["codex", "Codex CLI"],
              ] as const
            ).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                onClick={() => setMcpClientPreset(k)}
                className={`cursor-pointer rounded-lg px-3.5 py-1.5 text-xs font-semibold transition ${
                  mcpClientPreset === k ? "bg-indigo-600 !text-white" : "text-slate-600 dark:text-slate-400"
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>
          <CodeBlock code={mcpExportJSON} copyLabel={tx("复制 JSON 配置", "Copy JSON")} copiedLabel={tx("已复制", "Copied")} />
        </div>
      </Modal>
    </div>
  );
}
