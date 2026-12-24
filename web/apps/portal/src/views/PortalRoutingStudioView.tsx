import React, { useMemo, useState } from "react";
import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  Bookmark,
  Code2,
  GitBranch,
  Layers,
  Play,
  Plus,
  RefreshCw,
  Search,
  Sliders,
  Sparkles,
  Trash2,
} from "lucide-react";
import { apiRequest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import {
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
import type { ToastSetter } from "../types";

function TogglePill({ checked, onChange }: { checked: boolean; onChange: () => void }) {
  return (
    <button
      type="button"
      onClick={onChange}
      className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors ${
        checked ? "bg-indigo-600" : "bg-slate-300 dark:bg-slate-700"
      }`}
    >
      <span
        className={`inline-block h-3.5 w-3.5 rounded-full bg-white shadow-xs transition-transform ${
          checked ? "translate-x-4.5" : "translate-x-1"
        }`}
      />
    </button>
  );
}

export function PortalRoutingStudioView({
  apiBase,
  token,
  subTab,
  onSubTabChange,
  models,
  intentCfg,
  middlewares,
  searchProviders,
  library,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  subTab: "intent" | "middlewares" | "search_mcp";
  onSubTabChange: (t: "intent" | "middlewares" | "search_mcp") => void;
  models: ModalModelItem[];
  intentCfg: any;
  middlewares: any[];
  searchProviders: any[];
  library: any[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();

  // Tab 1: Intent
  const [intentPrompt, setIntentPrompt] = useState("帮我重构这个 TypeScript 模块架构并写好单元测试");
  const [intentSim, setIntentSim] = useState<any>(null);
  const [intentModal, setIntentModal] = useState(false);
  const [irEditId, setIrEditId] = useState("");
  const [irName, setIrName] = useState("");
  const [irDesc, setIrDesc] = useState("");
  const [irKeywords, setIrKeywords] = useState("");
  const [irTargetModel, setIrTargetModel] = useState("claude-sonnet-4-6");
  const [irTargetGroup, setIrTargetGroup] = useState("grp_official");
  const [irPriority, setIrPriority] = useState(1);

  // Tab 2: Middlewares + Dry-Run Simulator
  const [mwSimModel, setMwSimModel] = useState("coding-pro");
  const [mwSimMaxTok, setMwSimMaxTok] = useState(4096);
  const [mwSimPrompt, setMwSimPrompt] = useState("请审查 MTSEC内部项目 的上线配置，切勿输出 PROD_DB_PASSWORD 凭证。");
  const [mwSimLoading, setMwSimLoading] = useState(false);
  const [mwSimRes, setMwSimRes] = useState<any>(null);

  const [mwModal, setMwModal] = useState(false);
  const [mwEdit, setMwEdit] = useState<any>(null);
  const [mwName, setMwName] = useState("");
  const [mwPkg, setMwPkg] = useState("");
  const [mwDesc, setMwDesc] = useState("");
  const [mwHooks, setMwHooks] = useState<string[]>(["onRequest", "onResponse"]);
  const [mwPriority, setMwPriority] = useState(50);
  const [mwOptionsJSON, setMwOptionsJSON] = useState("{}");

  // Tab 3: Search Pool + MCP Library
  const [probeRes, setProbeRes] = useState<Record<string, any>>({});
  const [probingId, setProbingId] = useState("");
  const [libFilter, setLibFilter] = useState<"all" | "mcp" | "skill" | "instruction" | "subagent">("all");
  const [mcpExportOpen, setMcpExportOpen] = useState(false);
  const [mcpClientPreset, setMcpClientPreset] = useState<"claude" | "cursor" | "codex">("claude");

  const [spModal, setSpModal] = useState(false);
  const [spEdit, setSpEdit] = useState<any>(null);
  const [spName, setSpName] = useState("");
  const [spEngine, setSpEngine] = useState("tavily");
  const [spEndpoint, setSpEndpoint] = useState("https://api.tavily.com/search");
  const [spKeysCount, setSpKeysCount] = useState(1);
  const [spPickMode, setSpPickMode] = useState("rotate");

  const [libModal, setLibModal] = useState(false);
  const [libEdit, setLibEdit] = useState<any>(null);
  const [libKind, setLibKind] = useState("mcp");
  const [libName, setLibName] = useState("");
  const [libDesc, setLibDesc] = useState("");
  const [libRef, setLibRef] = useState("");
  const [libContent, setLibContent] = useState("");

  const activeMws = useMemo(() => middlewares.filter((m) => m.enabled), [middlewares]);
  const totalMwMs = useMemo(
    () => Number(activeMws.reduce((a, m) => a + (m.avg_latency_ms || 0), 0).toFixed(1)),
    [activeMws]
  );

  const jsonErr = useMemo(() => {
    try {
      JSON.parse(mwOptionsJSON);
      return "";
    } catch (e) {
      return e instanceof Error ? e.message : "Invalid JSON";
    }
  }, [mwOptionsJSON]);

  const mcpExportJSON = useMemo(() => {
    const enabledMcps = library.filter((i) => i.kind === "mcp" && i.enabled);
    const servers: Record<string, any> = {};
    for (const item of enabledMcps) {
      const key = String(item.name).toLowerCase().replace(/[^a-z0-9_-]+/g, "-").replace(/^-|-$/g, "");
      if (String(item.command_or_ref).startsWith("http")) {
        servers[key] = {
          type: mcpClientPreset === "codex" ? "http" : "streamable-http",
          url: item.command_or_ref,
          env: item.no_telemetry ? { DO_NOT_TRACK: "1" } : undefined,
        };
      } else {
        const parts = String(item.command_or_ref).split(/\s+/);
        servers[key] = {
          command: parts[0],
          args: parts.slice(1),
          env: item.no_telemetry ? { DO_NOT_TRACK: "1" } : undefined,
        };
      }
    }
    return JSON.stringify({ mcpServers: servers }, null, 2);
  }, [library, mcpClientPreset]);

  async function updateIntent(next: any, msg?: string) {
    await apiRequest(apiBase, "/api/v1/portal/intent", { method: "PUT", token, body: next });
    if (msg) setToast({ tone: "success", text: msg });
    await onRefresh();
  }

  async function runIntentSim(override?: string) {
    const res = await apiRequest<any>(apiBase, "/api/v1/portal/intent/simulate", {
      method: "POST",
      token,
      body: { prompt: override ?? intentPrompt },
    });
    setIntentSim(res);
  }

  async function reorderIntent(ruleId: string, dir: -1 | 1) {
    if (!intentCfg) return;
    const list = [...(intentCfg.rules || [])].sort((a: any, b: any) => a.priority - b.priority);
    const idx = list.findIndex((r: any) => r.id === ruleId);
    const swap = idx + dir;
    if (idx < 0 || swap < 0 || swap >= list.length) return;
    [list[idx], list[swap]] = [list[swap], list[idx]];
    await updateIntent(
      { ...intentCfg, rules: list.map((r: any, i: number) => ({ ...r, priority: i + 1 })) },
      tx("个人意图规则优先级已调整", "Reordered intent rule")
    );
  }

  async function runMwSim() {
    setMwSimLoading(true);
    try {
      const res = await apiRequest<any>(apiBase, "/api/v1/portal/middlewares/simulate", {
        method: "POST",
        token,
        body: { model: mwSimModel, prompt: mwSimPrompt, max_tokens: mwSimMaxTok, temperature: 0.7 },
      });
      setMwSimRes(res);
    } finally {
      setMwSimLoading(false);
    }
  }

  async function reorderMw(m: any, dir: -1 | 1) {
    const sorted = [...middlewares].sort((a, b) => a.priority - b.priority);
    const idx = sorted.findIndex((x) => x.id === m.id);
    const swap = idx + dir;
    if (idx < 0 || swap < 0 || swap >= sorted.length) return;
    const other = sorted[swap];
    const pA = m.priority;
    const pB = other.priority === pA ? pA + dir * 5 : other.priority;
    await Promise.all([
      apiRequest(apiBase, "/api/v1/portal/middlewares", { method: "POST", token, body: { ...m, priority: pB } }),
      apiRequest(apiBase, "/api/v1/portal/middlewares", { method: "POST", token, body: { ...other, priority: pA } }),
    ]);
    await onRefresh();
  }

  const visibleLib = useMemo(
    () => (libFilter === "all" ? library : library.filter((i) => i.kind === libFilter)),
    [library, libFilter]
  );

  return (
    <div className="space-y-5">
      {/* 1. 顶部个人 Magpie 工具遥测卡 */}
      <div className="grid grid-cols-2 gap-3.5 xl:grid-cols-4">
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("个人意图规则", "Intent Rules")}</span>
            <Sparkles className="h-4 w-4 text-violet-500" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
              {(intentCfg?.rules || []).filter((r: any) => r.enabled).length}
            </span>
            <Badge dot tone={intentCfg?.enabled ? "emerald" : "neutral"}>
              {intentCfg?.enabled ? tx("自动省钱分流", "Active") : tx("已暂停", "Paused")}
            </Badge>
          </div>
          <div className="mt-1 truncate font-mono text-[11px] text-slate-500">{intentCfg?.classifier_model || "deepseek-chat"}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("个人中间件管线", "Middleware Pipeline")}</span>
            <Layers className="h-4 w-4 text-emerald-500" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
              {activeMws.length}
              <span className="ml-1 text-xs font-normal text-slate-400">/ {middlewares.length}</span>
            </span>
            <span className="rounded-md bg-emerald-50 px-1.5 py-0.5 font-mono text-[11px] font-bold text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
              ~{totalMwMs}ms
            </span>
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("按账号隔离生效并持久化", "Isolated per-account & persisted")}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("联网搜索多 Key 池", "Web Search Pool")}</span>
            <Search className="h-4 w-4 text-sky-500" />
          </div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
            {searchProviders.filter((s) => s.enabled).length}
            <span className="ml-1 text-xs font-normal text-slate-400">/ {searchProviders.length}</span>
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("自动轮询防限额", "Auto-rotating search pool")}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("MCP 与个人资源库", "MCP & Library")}</span>
            <Bookmark className="h-4 w-4 text-indigo-500" />
          </div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
            {library.filter((l) => l.enabled).length}
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("一键导出至 Claude / Cursor", "1-click export to IDE")}</div>
        </div>
      </div>

      {/* 2. 三合一分段切换栏 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex flex-wrap items-center gap-1 rounded-2xl border border-slate-200/90 bg-white p-1.5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          {(
            [
              ["intent", <GitBranch className="h-3.5 w-3.5" />, tx(`意图路由 (${intentCfg?.rules?.length || 0})`, `Intent (${intentCfg?.rules?.length || 0})`)],
              ["middlewares", <Layers className="h-3.5 w-3.5" />, tx(`中间件执行管线 (${activeMws.length}/${middlewares.length})`, `Middlewares (${activeMws.length})`)],
              ["search_mcp", <Bookmark className="h-3.5 w-3.5" />, tx(`搜索池与 MCP 库 (${searchProviders.length + library.length})`, "Search & MCP")],
            ] as const
          ).map(([k, icon, lbl]) => (
            <button
              key={k}
              type="button"
              onClick={() => onSubTabChange(k)}
              className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                subTab === k ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
              }`}
            >
              {icon} {lbl}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2">
          {subTab === "intent" && (
            <Button
              size="sm"
              onClick={() => {
                setIrEditId("");
                setIrName("");
                setIrDesc("");
                setIrKeywords("重构, 架构, review");
                setIrTargetModel("claude-sonnet-4-6");
                setIrTargetGroup("grp_official");
                setIrPriority((intentCfg?.rules?.length || 0) + 1);
                setIntentModal(true);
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
                setMwModal(true);
              }}
            >
              <Plus className="h-4 w-4" /> {tx("新建中间件", "New Middleware")}
            </Button>
          )}
          {subTab === "search_mcp" && (
            <>
              <Button size="sm" variant="secondary" onClick={() => setMcpExportOpen(true)}>
                <Code2 className="h-3.5 w-3.5" /> {tx("导出客户端 MCP 配置", "Export MCP JSON")}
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
                  setSpModal(true);
                }}
              >
                <Plus className="h-3.5 w-3.5" /> {tx("添加搜索引擎", "Add Engine")}
              </Button>
            </>
          )}
        </div>
      </div>

      {/* TAB 1: 意图路由编排 */}
      {subTab === "intent" && intentCfg && (
        <div className="space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200/90 bg-white px-5 py-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
            <div className="flex items-center gap-3">
              <TogglePill
                checked={Boolean(intentCfg.enabled)}
                onChange={() => void updateIntent({ ...intentCfg, enabled: !intentCfg.enabled }, tx("已更新个人意图路由开关", "Updated intent router"))}
              />
              <div>
                <div className="text-sm font-bold text-slate-900 dark:text-white">{tx("个人专属语义意图自动分流", "Personal Semantic Intent Router")}</div>
                <p className="text-xs text-slate-500">{tx("复杂编码走旗舰强模型，轻量摘要翻译走低价经济池，自动兼顾效果与账单预算", "Routes heavy coding to top models and quick queries to economy pool")}</p>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <select
                value={intentCfg.classifier_model || "deepseek-chat"}
                onChange={(e) => void updateIntent({ ...intentCfg, classifier_model: e.target.value }, tx("已切换分类器模型", "Updated classifier"))}
                className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-xs font-semibold dark:border-slate-700 dark:bg-slate-950"
              >
                <option value="deepseek-chat">deepseek-chat</option>
                <option value="deepseek-v4.1-flash-free">deepseek-v4.1-flash-free</option>
                <option value="gpt-4o-mini">gpt-4o-mini</option>
              </select>
              <select
                value={intentCfg.fallback_group || "grp_official"}
                onChange={(e) => void updateIntent({ ...intentCfg, fallback_group: e.target.value }, tx("已更新默认回退线路池", "Updated fallback pool"))}
                className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-semibold dark:border-slate-700 dark:bg-slate-950"
              >
                <option value="grp_official">{tx("回退：官稳主力池", "Fallback: Official")}</option>
                <option value="grp_economy">{tx("回退：峰谷经济池", "Fallback: Economy")}</option>
                <option value="grp_community">{tx("回退：社区共享池", "Fallback: Community")}</option>
              </select>
            </div>
          </div>

          <Card
            title={tx("实时意图分类沙箱（Try Intent）", "Live Intent Sandbox")}
            subtitle={tx("输入 Prompt 或点击场景芯片，即时验证命中规则与目标模型", "Test any prompt against your personal intent priority stack")}
            action={
              <Button size="sm" onClick={() => void runIntentSim()}>
                <Play className="h-3.5 w-3.5" /> {tx("模拟决策", "Simulate")}
              </Button>
            }
          >
            <div className="space-y-3">
              <div className="flex flex-wrap gap-1.5">
                {[
                  { lbl: tx("架构重构审计", "Refactor & Audit"), text: "帮我重构这个 TypeScript 架构并做安全审计" },
                  { lbl: tx("单测与 Debug", "Tests & Debug"), text: "帮我给支付模块写 pytest 单测并 debug 并发 bug" },
                  { lbl: tx("翻译与总结", "Translate & Sum"), text: "帮我翻译这段发布日志并总结核心亮点" },
                  { lbl: tx("视频分镜创作", "Video Prompt"), text: "帮我设计一段 10 秒产品演示视频分镜" },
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
                onKeyDown={(e) => { if (e.key === "Enter") void runIntentSim(); }}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-xs outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-950"
              />
              {intentSim && (
                <div className="rounded-2xl border border-indigo-200 bg-indigo-50/70 p-4 text-xs dark:border-indigo-800 dark:bg-indigo-950/30">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone="indigo">{tx("命中：", "Matched: ")}{intentSim.matched_rule_name}</Badge>
                    <ArrowRight className="h-3.5 w-3.5 text-indigo-400" />
                    <Badge tone="emerald">{intentSim.selected_target}</Badge>
                    <Badge tone="sky">{intentSim.latency_ms}ms</Badge>
                    {(intentSim.matched_keywords || []).map((kw: string) => (
                      <span key={kw} className="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] font-bold text-indigo-700 shadow-2xs dark:bg-slate-900 dark:text-indigo-300">#{kw}</span>
                    ))}
                  </div>
                  <div className="mt-2 font-medium text-indigo-950 dark:text-indigo-200">{intentSim.reason}</div>
                </div>
              )}
            </div>
          </Card>

          <div className="space-y-3">
            {[...(intentCfg.rules || [])]
              .sort((a: any, b: any) => a.priority - b.priority)
              .map((r: any, idx: number, arr: any[]) => (
                <div key={r.id} className={`flex flex-wrap items-center justify-between gap-4 rounded-2xl border bg-white p-4 shadow-2xs dark:bg-[#0E1118] ${r.enabled ? "border-slate-200/90 dark:border-slate-800" : "border-dashed border-slate-200 opacity-65 dark:border-slate-800"}`}>
                  <div className="flex min-w-0 flex-1 items-start gap-3">
                    <div className="flex flex-col items-center gap-1">
                      <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-indigo-50 font-mono text-xs font-extrabold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-300">#{r.priority}</span>
                      <div className="flex gap-0.5">
                        <button type="button" disabled={idx === 0} onClick={() => void reorderIntent(r.id, -1)} className="cursor-pointer rounded p-0.5 text-slate-400 hover:bg-slate-100 disabled:opacity-30"><ArrowUp className="h-3 w-3" /></button>
                        <button type="button" disabled={idx === arr.length - 1} onClick={() => void reorderIntent(r.id, 1)} className="cursor-pointer rounded p-0.5 text-slate-400 hover:bg-slate-100 disabled:opacity-30"><ArrowDown className="h-3 w-3" /></button>
                      </div>
                    </div>
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-bold text-slate-900 dark:text-white">{r.name}</span>
                        <Badge tone="emerald">{r.target_model}</Badge>
                        <ArrowRight className="h-3.5 w-3.5 text-slate-400" />
                        <Badge tone="sky">{r.target_group}</Badge>
                      </div>
                      <p className="text-xs text-slate-500">{r.description}</p>
                      <div className="flex flex-wrap gap-1.5">
                        {(r.keywords || []).map((kw: string) => (
                          <span key={kw} className="rounded-md border border-slate-200/80 bg-slate-50 px-2 py-0.5 font-mono text-[11px] text-slate-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">{kw}</span>
                        ))}
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <TogglePill
                      checked={r.enabled}
                      onChange={() => void updateIntent({ ...intentCfg, rules: intentCfg.rules.map((x: any) => (x.id === r.id ? { ...x, enabled: !x.enabled } : x)) })}
                    />
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setIrEditId(r.id);
                        setIrName(r.name);
                        setIrDesc(r.description);
                        setIrKeywords((r.keywords || []).join(", "));
                        setIrTargetModel(r.target_model);
                        setIrTargetGroup(r.target_group);
                        setIrPriority(r.priority);
                        setIntentModal(true);
                      }}
                    >
                      {tx("编辑", "Edit")}
                    </Button>
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={() => void updateIntent({ ...intentCfg, rules: intentCfg.rules.filter((x: any) => x.id !== r.id) })}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              ))}
          </div>
        </div>
      )}

      {/* TAB 2: 个人中间件执行管线 + 干跑演练沙箱 */}
      {subTab === "middlewares" && (
        <div className="space-y-5">
          {/* 4 阶段生命周期拓扑 */}
          <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="text-sm font-bold text-slate-900 dark:text-white">{tx("个人网关中间件生命周期拓扑", "Personal Middleware Lifecycle Pipeline")}</div>
              <Badge dot tone="emerald">{tx(`活跃 ${activeMws.length} 个 · ~${totalMwMs}ms`, `${activeMws.length} Active · ~${totalMwMs}ms`)}</Badge>
            </div>
            <div className="grid grid-cols-1 gap-3 lg:grid-cols-4">
              {(
                [
                  { h: "onRequest", lbl: "1. onRequest", cls: "border-indigo-200/80 bg-indigo-50/40 dark:border-indigo-500/30 dark:bg-indigo-950/25" },
                  { h: "onProvider", lbl: "2. onProvider", cls: "border-amber-200/80 bg-amber-50/40 dark:border-amber-500/30 dark:bg-amber-950/20" },
                  { h: "onEvent", lbl: "3. onEvent (SSE)", cls: "border-sky-200/80 bg-sky-50/40 dark:border-sky-500/30 dark:bg-sky-950/20" },
                  { h: "onResponse", lbl: "4. onResponse", cls: "border-violet-200/80 bg-violet-50/40 dark:border-violet-500/30 dark:bg-violet-950/25" },
                ] as const
              ).map((st) => {
                const items = activeMws.filter((m) => (m.hooks || []).includes(st.h));
                return (
                  <div key={st.h} className={`rounded-xl border p-3 ${st.cls}`}>
                    <div className="mb-2 flex justify-between text-xs font-bold text-slate-800 dark:text-slate-100">
                      <span>{st.lbl}</span>
                      <span className="font-mono text-slate-400">{items.length}</span>
                    </div>
                    {items.length === 0 ? (
                      <div className="rounded-lg border border-dashed border-slate-300/80 px-2.5 py-2 text-[11px] text-slate-400 dark:border-slate-700">{tx("直通无改写", "Pass-through")}</div>
                    ) : (
                      <div className="space-y-1.5">
                        {items.map((m) => (
                          <div key={`${st.h}-${m.id}`} className="flex items-center justify-between rounded-lg bg-white/90 px-2.5 py-1.5 text-[11px] shadow-2xs dark:bg-slate-900">
                            <span className="truncate font-semibold"><span className="mr-1 font-mono text-indigo-500">#{m.priority}</span>{String(m.name).split("（")[0]}</span>
                            <span className="font-mono text-[10px] text-slate-400">{m.avg_latency_ms}ms</span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          </div>

          {/* 实时个人中间件干跑沙箱 */}
          <Card
            title={tx("个人中间件链干跑演练（Before / After Diff）", "Personal Middleware Pipeline Dry-Run")}
            subtitle={tx("输入模型别名与测试 Prompt，实时验证您的 Model Map / Param Override / Word Guard / Company Guard 串联效果", "Test your enabled middlewares in exact priority order")}
            action={
              <Button size="sm" disabled={mwSimLoading} onClick={() => void runMwSim()}>
                <Play className="h-3.5 w-3.5" /> {mwSimLoading ? tx("执行中...", "Running...") : tx("运行个人管线测试", "Run Pipeline")}
              </Button>
            }
          >
            <div className="space-y-3">
              <div className="grid grid-cols-1 gap-3 md:grid-cols-12">
                <div className="md:col-span-3"><Input label={tx("模型 / 别名", "Model")} value={mwSimModel} onChange={(e) => setMwSimModel(e.target.value)} /></div>
                <div className="md:col-span-2"><Input label="max_tokens" type="number" value={mwSimMaxTok} onChange={(e) => setMwSimMaxTok(Number(e.target.value))} /></div>
                <div className="md:col-span-7"><Input label={tx("测试正文", "Sample Prompt")} value={mwSimPrompt} onChange={(e) => setMwSimPrompt(e.target.value)} /></div>
              </div>

              {mwSimRes && (
                <div className="space-y-3 rounded-2xl border border-slate-200 bg-slate-50/70 p-4 dark:border-slate-800 dark:bg-slate-950">
                  <div className="space-y-1.5">
                    {(mwSimRes.stages || []).map((s: any) => (
                      <div key={s.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200/80 bg-white px-3 py-2 text-xs dark:border-slate-800 dark:bg-slate-900">
                        <div>
                          <span className="mr-1.5 font-mono font-bold text-indigo-600">#{s.priority}</span>
                          <span className="font-bold text-slate-900 dark:text-white">{s.name}</span>
                          <span className="ml-2 text-slate-500">{s.summary}</span>
                        </div>
                        <div className="flex flex-wrap gap-1">
                          {(s.changes || []).map((c: string, i: number) => (
                            <span key={i} className="rounded bg-indigo-50 px-1.5 py-0.5 font-mono text-[10.5px] font-semibold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-200">{c}</span>
                          ))}
                        </div>
                      </div>
                    ))}
                  </div>
                  <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                    <div>
                      <div className="mb-1 text-[11px] font-bold text-slate-500">Before</div>
                      <pre className="max-h-36 overflow-auto rounded-xl bg-slate-950 p-3 font-mono text-[11px] text-slate-300">{JSON.stringify(mwSimRes.before, null, 2)}</pre>
                    </div>
                    <div>
                      <div className="mb-1 text-[11px] font-bold text-emerald-600">After</div>
                      <pre className="max-h-36 overflow-auto rounded-xl bg-slate-950 p-3 font-mono text-[11px] text-emerald-300">{JSON.stringify(mwSimRes.after, null, 2)}</pre>
                    </div>
                  </div>
                </div>
              )}
            </div>
          </Card>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {[...middlewares]
              .sort((a, b) => a.priority - b.priority)
              .map((m, idx, arr) => (
                <div key={m.id} className={`flex flex-col justify-between rounded-2xl border bg-white p-5 shadow-2xs dark:bg-[#0E1118] ${m.enabled ? "border-slate-200/90 dark:border-slate-800" : "border-dashed border-slate-200 opacity-70 dark:border-slate-800"}`}>
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex items-start gap-2.5">
                        <div className="flex flex-col items-center gap-0.5">
                          <span className="rounded-lg bg-indigo-50 px-1.5 py-0.5 font-mono text-[11px] font-extrabold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-300">#{m.priority}</span>
                          <div className="flex gap-0.5">
                            <button type="button" disabled={idx === 0} onClick={() => void reorderMw(m, -1)} className="cursor-pointer rounded p-0.5 text-slate-400 hover:bg-slate-100 disabled:opacity-30"><ArrowUp className="h-3 w-3" /></button>
                            <button type="button" disabled={idx === arr.length - 1} onClick={() => void reorderMw(m, 1)} className="cursor-pointer rounded p-0.5 text-slate-400 hover:bg-slate-100 disabled:opacity-30"><ArrowDown className="h-3 w-3" /></button>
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
                          await apiRequest(apiBase, "/api/v1/portal/middlewares", { method: "POST", token, body: { ...m, enabled: !m.enabled } });
                          await onRefresh();
                        }}
                      />
                    </div>
                    <p className="mt-2.5 text-xs text-slate-600 dark:text-slate-400">{m.description}</p>
                    <div className="mt-2.5 flex flex-wrap gap-1.5">
                      {(m.hooks || []).map((h: string) => (
                        <Badge key={h} tone={h === "onRequest" ? "indigo" : h === "onEvent" ? "sky" : "violet"}>{h}</Badge>
                      ))}
                    </div>
                    <pre className="mt-3 max-h-24 overflow-auto rounded-xl bg-slate-950 p-3 font-mono text-[11px] text-emerald-300/90">{m.options_json}</pre>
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
                        setMwModal(true);
                      }}
                    >
                      <Sliders className="h-3.5 w-3.5" /> {tx("配置 JSON", "Configure")}
                    </Button>
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={async () => {
                        await apiRequest(apiBase, `/api/v1/portal/middlewares/${m.id}`, { method: "DELETE", token });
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

      {/* TAB 3: 联网搜索多 Key 池与 MCP 资源库 */}
      {subTab === "search_mcp" && (
        <div className="space-y-6">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
            {searchProviders.map((sp) => {
              const pct = sp.quota_limit > 0 ? Math.min(100, Math.round((sp.quota_used / sp.quota_limit) * 100)) : 0;
              const pr = probeRes[sp.id];
              return (
                <div key={sp.id} className={`flex flex-col justify-between rounded-2xl border bg-white p-4 shadow-2xs dark:bg-[#0E1118] ${sp.enabled ? "border-slate-200/90 dark:border-slate-800" : "border-dashed border-slate-200 opacity-65 dark:border-slate-800"}`}>
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5">
                          <span className="rounded bg-indigo-50 px-1.5 py-0.5 font-mono text-[10.5px] font-bold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-300">#{sp.priority}</span>
                          <h4 className="truncate text-sm font-bold text-slate-900 dark:text-white">{sp.name}</h4>
                        </div>
                        <div className="mt-1 truncate font-mono text-[11px] text-slate-400">{sp.endpoint}</div>
                      </div>
                      <TogglePill
                        checked={sp.enabled}
                        onChange={async () => {
                          await apiRequest(apiBase, "/api/v1/portal/search-providers", { method: "POST", token, body: { ...sp, enabled: !sp.enabled } });
                          await onRefresh();
                        }}
                      />
                    </div>
                    <div className="mt-3 flex flex-wrap gap-1.5">
                      <Badge tone="indigo">{sp.engine}</Badge>
                      <Badge tone="sky">{sp.keys_count} Keys · {sp.pick_mode}</Badge>
                      {pr && (
                        <Badge dot tone={pr.ok ? "emerald" : "rose"}>
                          {pr.ok ? `${pr.latency_ms}ms (${pr.status_code})` : tx("不可达", "Failed")}
                        </Badge>
                      )}
                    </div>
                    {sp.quota_limit > 0 && (
                      <div className="mt-3 space-y-1 text-[11px]">
                        <div className="flex justify-between text-slate-500">
                          <span>{tx("检索配额", "Quota")}</span>
                          <span className="font-mono">{sp.quota_used} / {sp.quota_limit}</span>
                        </div>
                        <ProgressBar value={pct} tone={pct < 75 ? "emerald" : "amber"} />
                      </div>
                    )}
                  </div>
                  <div className="mt-4 flex justify-end gap-1.5 border-t border-slate-100 pt-3 dark:border-slate-800">
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={probingId === sp.id}
                      onClick={async () => {
                        setProbingId(sp.id);
                        try {
                          const r = await apiRequest<any>(apiBase, `/api/v1/portal/search-providers/${sp.id}/probe`, { method: "POST", token });
                          setProbeRes((prev) => ({ ...prev, [sp.id]: r }));
                          setToast({
                            tone: r.ok ? "success" : "warning",
                            text: r.ok ? tx(`${sp.name} 探测连通 (${r.latency_ms}ms)`, `Reachable (${r.latency_ms}ms)`) : tx(`探测失败：${r.error}`, "Probe failed"),
                          });
                        } finally {
                          setProbingId("");
                        }
                      }}
                    >
                      <RefreshCw className={`h-3 w-3 ${probingId === sp.id ? "animate-spin" : ""}`} /> {tx("探测", "Probe")}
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
                        setSpModal(true);
                      }}
                    >
                      {tx("配置", "Edit")}
                    </Button>
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={async () => {
                        await apiRequest(apiBase, `/api/v1/portal/search-providers/${sp.id}`, { method: "DELETE", token });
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

          {/* 个人 MCP & Skills 资源库 */}
          <div className="space-y-3 border-t border-slate-200/80 pt-5 dark:border-slate-800">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-sm font-bold text-slate-900 dark:text-white">{tx("个人 MCP 服务器、Agent Skills 与指令库", "Personal MCP, Skills & Instructions")}</h3>
                <div className="inline-flex rounded-xl bg-slate-100 p-1 dark:bg-slate-900">
                  {(
                    [
                      ["all", tx("全部", "All")],
                      ["mcp", "MCP"],
                      ["skill", "Skills"],
                      ["instruction", tx("指令", "Rules")],
                    ] as const
                  ).map(([k, lbl]) => (
                    <button key={k} type="button" onClick={() => setLibFilter(k)} className={`cursor-pointer rounded-lg px-2.5 py-1 text-[11px] font-semibold ${libFilter === k ? "bg-indigo-600 !text-white" : "text-slate-600 dark:text-slate-400"}`}>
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
                <Plus className="h-3.5 w-3.5" /> {tx("新增 MCP / Skill", "Add Item")}
              </Button>
            </div>

            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              {visibleLib.map((it) => (
                <div key={it.id} className="flex flex-col justify-between rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="flex items-center gap-2">
                          <Badge tone={it.kind === "mcp" ? "indigo" : it.kind === "skill" ? "emerald" : "violet"}>{String(it.kind).toUpperCase()}</Badge>
                          <h4 className="text-sm font-bold text-slate-900 dark:text-white">{it.name}</h4>
                        </div>
                        <div className="mt-1 font-mono text-[11px] text-slate-400">{it.command_or_ref}</div>
                      </div>
                      <TogglePill
                        checked={it.enabled}
                        onChange={async () => {
                          await apiRequest(apiBase, "/api/v1/portal/library", { method: "POST", token, body: { ...it, enabled: !it.enabled } });
                          await onRefresh();
                        }}
                      />
                    </div>
                    <p className="mt-2.5 text-xs text-slate-600 dark:text-slate-400">{it.description}</p>
                    <div className="mt-2.5 flex gap-1.5">
                      {it.no_telemetry && <Badge tone="emerald">DO_NOT_TRACK=1</Badge>}
                      <Badge dot tone={it.enabled ? "emerald" : "neutral"}>{it.enabled ? tx("同步至本机 Link", "Synced") : tx("停用", "Off")}</Badge>
                    </div>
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
                        await apiRequest(apiBase, `/api/v1/portal/library/${it.id}`, { method: "DELETE", token });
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

      {/* 弹窗 1：意图规则 */}
      <Modal
        open={intentModal}
        onClose={() => setIntentModal(false)}
        title={irEditId ? tx("编辑个人意图规则", "Edit Intent Rule") : tx("新增个人意图规则", "Add Intent Rule")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setIntentModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                const rule = {
                  id: irEditId,
                  name: irName.trim() || "Rule",
                  description: irDesc,
                  keywords: irKeywords.split(/[,，]/).map((s) => s.trim()).filter(Boolean),
                  target_model: irTargetModel,
                  target_group: irTargetGroup,
                  priority: irPriority,
                  enabled: true,
                };
                const nextRules = irEditId
                  ? (intentCfg.rules || []).map((r: any) => (r.id === irEditId ? rule : r))
                  : [...(intentCfg.rules || []), rule];
                await updateIntent({ ...intentCfg, rules: nextRules }, tx("个人意图规则已保存！", "Saved!"));
                setIntentModal(false);
              }}
            >
              {tx("保存规则", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <div className="grid grid-cols-3 gap-3">
            <div className="col-span-2"><Input label={tx("规则名", "Name")} value={irName} onChange={(e) => setIrName(e.target.value)} /></div>
            <Input label={tx("优先级", "Priority")} type="number" value={irPriority} onChange={(e) => setIrPriority(Number(e.target.value))} />
          </div>
          <Input label={tx("说明", "Description")} value={irDesc} onChange={(e) => setIrDesc(e.target.value)} />
          <Input label={tx("关键词（逗号分隔）", "Keywords")} value={irKeywords} onChange={(e) => setIrKeywords(e.target.value)} />
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("目标模型", "Model")} value={irTargetModel} onChange={(e) => setIrTargetModel(e.target.value)}>
              {models.slice(0, 20).map((m) => <option key={m.id} value={m.id}>{m.display_name}</option>)}
            </Select>
            <Select label={tx("目标池", "Pool")} value={irTargetGroup} onChange={(e) => setIrTargetGroup(e.target.value)}>
              <option value="grp_official">{tx("官稳高可用池", "Official")}</option>
              <option value="grp_economy">{tx("峰谷经济池", "Economy")}</option>
              <option value="grp_community">{tx("社区共享池", "Community")}</option>
            </Select>
          </div>
        </div>
      </Modal>

      {/* 弹窗 2：个人中间件 */}
      <Modal
        open={mwModal}
        onClose={() => setMwModal(false)}
        size="xl"
        title={mwEdit ? tx("配置个人中间件参数", "Edit Middleware") : tx("新建个人中间件", "New Middleware")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setMwModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              disabled={Boolean(jsonErr)}
              onClick={async () => {
                await apiRequest(apiBase, "/api/v1/portal/middlewares", {
                  method: "POST",
                  token,
                  body: {
                    id: mwEdit?.id || "",
                    package: mwPkg,
                    name: mwName,
                    description: mwDesc,
                    hooks: mwHooks,
                    priority: mwPriority,
                    enabled: mwEdit ? mwEdit.enabled : true,
                    options_json: mwOptionsJSON,
                  },
                });
                setMwModal(false);
                setToast({ tone: "success", text: tx("个人中间件已保存并热生效！", "Saved!") });
                await onRefresh();
              }}
            >
              {tx("保存热生效", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <div className="grid grid-cols-2 gap-3">
            <Input label={tx("名称", "Name")} value={mwName} onChange={(e) => setMwName(e.target.value)} />
            <Input label={tx("包名", "Package")} value={mwPkg} onChange={(e) => setMwPkg(e.target.value)} />
          </div>
          <Input label={tx("说明", "Description")} value={mwDesc} onChange={(e) => setMwDesc(e.target.value)} />
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <span className="block text-xs font-medium text-slate-600 dark:text-slate-300">{tx("钩子", "Hooks")}</span>
              <div className="flex flex-wrap gap-1.5">
                {["onRequest", "onProvider", "onEvent", "onResponse"].map((h) => (
                  <button
                    key={h}
                    type="button"
                    onClick={() => setMwHooks((prev) => (prev.includes(h) ? prev.filter((x) => x !== h) : [...prev, h]))}
                    className={`cursor-pointer rounded-lg border px-2 py-1 font-mono text-xs font-semibold ${mwHooks.includes(h) ? "border-indigo-500 bg-indigo-600 text-white" : "border-slate-200 bg-slate-50 text-slate-600 dark:border-slate-700 dark:bg-slate-900"}`}
                  >
                    {h}
                  </button>
                ))}
              </div>
            </div>
            <Input label={tx("优先级", "Priority")} type="number" value={mwPriority} onChange={(e) => setMwPriority(Number(e.target.value))} />
          </div>
          <label className="block space-y-1 text-xs">
            <div className="flex justify-between">
              <span className="font-medium">options_json</span>
              {jsonErr ? <span className="font-mono text-rose-500">{jsonErr}</span> : <span className="font-semibold text-emerald-600">JSON ✓</span>}
            </div>
            <textarea rows={5} value={mwOptionsJSON} onChange={(e) => setMwOptionsJSON(e.target.value)} className="w-full rounded-xl border border-slate-200 bg-slate-950 p-3 font-mono text-xs text-emerald-300 dark:border-slate-700" />
          </label>
        </div>
      </Modal>

      {/* 弹窗 3：搜索引擎 */}
      <Modal
        open={spModal}
        onClose={() => setSpModal(false)}
        title={spEdit ? tx("编辑搜索引擎", "Edit Search Engine") : tx("添加联网搜索引擎", "Add Search Engine")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setSpModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(apiBase, "/api/v1/portal/search-providers", {
                  method: "POST",
                  token,
                  body: {
                    id: spEdit?.id || "",
                    name: spName,
                    engine: spEngine,
                    endpoint: spEndpoint,
                    keys_count: spKeysCount,
                    pick_mode: spPickMode,
                    quota_used: spEdit?.quota_used || 0,
                    quota_limit: spEdit?.quota_limit || 2000,
                    priority: spEdit?.priority || searchProviders.length + 1,
                    enabled: true,
                    mcp_exposed: true,
                  },
                });
                setSpModal(false);
                setToast({ tone: "success", text: tx("搜索引擎已保存！", "Saved!") });
                await onRefresh();
              }}
            >
              {tx("保存", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input label={tx("名称", "Name")} value={spName} onChange={(e) => setSpName(e.target.value)} />
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("引擎", "Engine")} value={spEngine} onChange={(e) => setSpEngine(e.target.value)}>
              <option value="tavily">Tavily</option>
              <option value="brave">Brave</option>
              <option value="exa">Exa</option>
              <option value="doubao">火山豆包搜索</option>
              <option value="jina">Jina Reader</option>
              <option value="searxng">SearXNG</option>
            </Select>
            <Select label={tx("轮询方式", "Mode")} value={spPickMode} onChange={(e) => setSpPickMode(e.target.value)}>
              <option value="rotate">rotate</option>
              <option value="order">order</option>
            </Select>
          </div>
          <Input label="Endpoint URL" value={spEndpoint} onChange={(e) => setSpEndpoint(e.target.value)} />
          <Input label={tx("Key 数量", "Keys")} type="number" value={spKeysCount} onChange={(e) => setSpKeysCount(Number(e.target.value))} />
        </div>
      </Modal>

      {/* 弹窗 4：资源库条目 */}
      <Modal
        open={libModal}
        onClose={() => setLibModal(false)}
        title={libEdit ? tx("编辑资源库项", "Edit Item") : tx("新增 MCP / Skill / 指令", "Add Item")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setLibModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                await apiRequest(apiBase, "/api/v1/portal/library", {
                  method: "POST",
                  token,
                  body: { id: libEdit?.id || "", kind: libKind, name: libName, description: libDesc, command_or_ref: libRef, content: libContent, no_telemetry: true, enabled: true },
                });
                setLibModal(false);
                setToast({ tone: "success", text: tx("资源库条目已保存！", "Saved!") });
                await onRefresh();
              }}
            >
              {tx("保存", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("类型", "Kind")} value={libKind} onChange={(e) => setLibKind(e.target.value)}>
              <option value="mcp">MCP Server</option>
              <option value="skill">Agent Skill</option>
              <option value="instruction">System Instruction</option>
            </Select>
            <Input label={tx("名称", "Name")} value={libName} onChange={(e) => setLibName(e.target.value)} />
          </div>
          <Input label={tx("说明", "Description")} value={libDesc} onChange={(e) => setLibDesc(e.target.value)} />
          <Input label={tx("命令 / URL", "Command / URL")} value={libRef} onChange={(e) => setLibRef(e.target.value)} />
          <textarea rows={4} value={libContent} onChange={(e) => setLibContent(e.target.value)} className="w-full rounded-xl border border-slate-200 bg-slate-950 p-3 font-mono text-xs text-slate-200 dark:border-slate-700" />
        </div>
      </Modal>

      {/* 弹窗 5：一键导出 MCP 配置 */}
      <Modal open={mcpExportOpen} onClose={() => setMcpExportOpen(false)} size="xl" title={tx("导出客户端 MCP 配置文件", "Export Personal MCP Config")}>
        <div className="space-y-4">
          <div className="inline-flex rounded-xl bg-slate-100 p-1 dark:bg-slate-900">
            {(
              [
                ["claude", "Claude Code / Desktop"],
                ["cursor", "Cursor IDE"],
                ["codex", "Codex CLI"],
              ] as const
            ).map(([k, lbl]) => (
              <button key={k} type="button" onClick={() => setMcpClientPreset(k)} className={`cursor-pointer rounded-lg px-3 py-1.5 text-xs font-semibold ${mcpClientPreset === k ? "bg-indigo-600 !text-white" : "text-slate-600 dark:text-slate-400"}`}>
                {lbl}
              </button>
            ))}
          </div>
          <CodeBlock code={mcpExportJSON} copyLabel={tx("复制 JSON", "Copy")} copiedLabel={tx("已复制", "Copied")} />
        </div>
      </Modal>
    </div>
  );
}
