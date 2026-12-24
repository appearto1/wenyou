import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  Activity,
  AlertTriangle,
  ArrowRight,
  BarChart3,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Clock,
  Cpu,
  EyeOff,
  FileCode2,
  GitBranch,
  Layers,
  Play,
  RefreshCw,
  RotateCcw,
  Search,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  User,
  Zap,
} from "lucide-react";
import { apiRequest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Modal,
  OwlayLogo,
  StatCard,
  formatMicroCredits,
} from "@mtsec/ui";
import type { ToastSetter, TrafficHop, TrafficOverview, TrafficTrace } from "../types";

const fmtK = (n: number) =>
  n >= 1_000_000 ? `${(n / 1_000_000).toFixed(2)}M` : n >= 1000 ? `${(n / 1000).toFixed(1)}K` : String(n);

const fmtTime = (iso?: string) => {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleTimeString("zh-CN", { hour12: false, hour: "2-digit", minute: "2-digit", second: "2-digit" });
};

function tierBadgeStyle(tier: string): { label: string; tone: "violet" | "amber" | "neutral" } {
  if (tier === "svip") return { label: "SVIP 尊享", tone: "violet" };
  if (tier === "vip") return { label: "VIP 会员", tone: "amber" };
  return { label: "普通会员", tone: "neutral" };
}

function poolMeta(pool: string, tx: (zh: string, en: string) => string) {
  if (pool === "community") return { label: tx("社区共享 P2P", "Community P2P"), tone: "violet" as const };
  if (pool === "economy") return { label: tx("峰谷经济池", "Economy Pool"), tone: "sky" as const };
  return { label: tx("官稳主力池", "Official Pool"), tone: "emerald" as const };
}

function outcomeBadge(outcome: string, statusCode: number, tx: (zh: string, en: string) => string) {
  if (outcome === "anti_cheat") return { label: tx("虚报拦截", "Anti-Cheat"), tone: "rose" as const };
  if (outcome === "error" || outcome === "failed" || statusCode >= 400) {
    return { label: `${statusCode || 400} · ${tx("失败", "Error")}`, tone: "rose" as const };
  }
  if (outcome === "rerouted") return { label: tx("429 改道成功", "Rerouted OK"), tone: "amber" as const };
  if (outcome === "standby") return { label: tx("热备待命", "Standby"), tone: "neutral" as const };
  return { label: `${statusCode || 200} · ${tx("成功", "OK")}`, tone: "emerald" as const };
}

function hopStatusPill(hop: TrafficHop, tx: (zh: string, en: string) => string) {
  if (hop.outcome === "anti_cheat") return { text: tx("风控熔断 · 扣信誉", "Anti-Cheat Flagged"), cls: "bg-rose-500 text-white" };
  if (hop.outcome === "rerouted") return { text: `${hop.status_code || 429} · ${tx("已改道", "Rerouted")}`, cls: "bg-amber-500 text-white" };
  if (hop.outcome === "failed") return { text: `${hop.status_code || 400} · ${tx("失败交还", "Failed")}`, cls: "bg-rose-500 text-white" };
  if (hop.outcome === "standby") return { text: tx("热备待命", "Standby"), cls: "bg-slate-200 text-slate-600 dark:bg-slate-800 dark:text-slate-300" };
  return { text: `${hop.status_code || 200} · ${tx("成功交付", "Delivered")}`, cls: "bg-emerald-500 text-white" };
}

export function TrafficObservatoryView({
  apiBase,
  adminToken,
  traces,
  overview,
  onTracesUpdated,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  traces: TrafficTrace[];
  overview: TrafficOverview | null;
  onTracesUpdated: (nextTraces: TrafficTrace[], nextOverview: TrafficOverview) => void;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();

  // Selection & Filters
  const [selectedId, setSelectedId] = useState<string>("");
  const [searchQ, setSearchQ] = useState("");
  const [outcomeFilter, setOutcomeFilter] = useState<"all" | "success" | "rerouted" | "error">("all");
  const [poolFilter, setPoolFilter] = useState<"all" | "official" | "economy" | "community">("all");
  const [expandedStage, setExpandedStage] = useState(true);

  // Interactive Flight Animation State:
  // 0 = idle/completed, 1 = Tenant -> Gateway flight, 2 = Gateway masking/middleware pulse,
  // 3 = Gateway -> Failover/Primary hop, 4 = Gateway -> Final Recovery / Delivery glow
  const [animPhase, setAnimPhase] = useState<number>(0);
  const [animRunKey, setAnimRunKey] = useState<number>(0);
  const [clickedNode, setClickedNode] = useState<string | null>(null);
  const [focusedHopId, setFocusedHopId] = useState<string | null>(null);
  const [focusedStepIdx, setFocusedStepIdx] = useState<number | null>(null);
  const timersRef = useRef<number[]>([]);

  // Context Window Treemap state
  const [ctxFilter, setCtxFilter] = useState<"all" | "system" | "tools" | "skills" | "chat">("all");
  const [selectedSegId, setSelectedSegId] = useState<string | null>(null);

  // Modals & Replay / Simulation
  const [payloadModalOpen, setPayloadModalOpen] = useState(false);
  const [billingModalOpen, setBillingModalOpen] = useState(false);
  const [simulating, setSimulating] = useState(false);
  const [replaying, setReplaying] = useState(false);
  const [replayBanner, setReplayBanner] = useState<any | null>(null);

  const selectedTrace: TrafficTrace | null = useMemo(() => {
    if (!traces.length) return null;
    return traces.find((t) => t.id === selectedId) || traces[0];
  }, [traces, selectedId]);

  const filteredTraces = useMemo(() => {
    const q = searchQ.trim().toLowerCase();
    return traces.filter((t) => {
      if (poolFilter !== "all" && t.pool !== poolFilter) return false;
      if (outcomeFilter === "success" && (t.outcome === "error" || t.outcome === "anti_cheat")) return false;
      if (outcomeFilter === "rerouted" && !t.rerouted) return false;
      if (outcomeFilter === "error" && t.outcome !== "error" && !t.anti_cheat_flagged) return false;
      if (!q) return true;
      const hay = `${t.request_id} ${t.tenant_email} ${t.tenant_name} ${t.model} ${t.resolved_model} ${t.client_app} ${t.hops.map((h) => h.channel_name).join(" ")}`.toLowerCase();
      return hay.includes(q);
    });
  }, [traces, searchQ, outcomeFilter, poolFilter]);

  function clearAnimTimers() {
    timersRef.current.forEach((id) => window.clearTimeout(id));
    timersRef.current = [];
  }

  // Trigger crisp stepped flight animation across the entire topology!
  function playFlightAnimation(trace: TrafficTrace | null, targetHopId?: string | null) {
    if (!trace) return;
    clearAnimTimers();
    setReplayBanner(null);
    setAnimRunKey((k) => k + 1);
    setFocusedHopId(targetHopId || null);
    setAnimPhase(1);
    setFocusedStepIdx(0);

    const hasFailover = trace.hops.some((h) => h.outcome === "rerouted");
    const t1 = window.setTimeout(() => {
      setAnimPhase(2);
      setFocusedStepIdx(Math.min(1, trace.steps.length - 1));
    }, 520);
    const t2 = window.setTimeout(() => {
      setAnimPhase(3);
      setFocusedStepIdx(Math.min(2, trace.steps.length - 1));
      if (hasFailover && !targetHopId) {
        const failHop = trace.hops.find((h) => h.outcome === "rerouted");
        if (failHop) setFocusedHopId(failHop.id);
      }
    }, 1060);
    const t3 = window.setTimeout(() => {
      setAnimPhase(4);
      setFocusedStepIdx(trace.steps.length - 1);
      if (!targetHopId) {
        const finalHop =
          trace.hops.find((h) => h.outcome === "success" || h.outcome === "failed" || h.outcome === "anti_cheat") ||
          trace.hops[trace.hops.length - 1];
        if (finalHop) setFocusedHopId(finalHop.id);
      }
    }, hasFailover ? 1720 : 1480);
    const t4 = window.setTimeout(() => {
      setAnimPhase(0);
    }, hasFailover ? 2550 : 2150);

    timersRef.current = [t1, t2, t3, t4];
  }

  // Auto-play gentle initial animation once when traces first arrive
  const initPlayedRef = useRef(false);
  useEffect(() => {
    if (!initPlayedRef.current && selectedTrace) {
      initPlayedRef.current = true;
      playFlightAnimation(selectedTrace);
    }
    return () => clearAnimTimers();
  }, [selectedTrace?.id]);

  function handleSelectTrace(tr: TrafficTrace) {
    setSelectedId(tr.id);
    setSelectedSegId(null);
    setCtxFilter("all");
    setClickedNode(null);
    playFlightAnimation(tr);
  }

  function handleNodeClick(nodeKey: string, hopId?: string) {
    setClickedNode(nodeKey);
    window.setTimeout(() => setClickedNode((prev) => (prev === nodeKey ? null : prev)), 680);
    if (!selectedTrace) return;
    if (nodeKey === "tenant") {
      setFocusedStepIdx(0);
      setFocusedHopId(null);
      playFlightAnimation(selectedTrace);
    } else if (nodeKey === "gateway") {
      setFocusedStepIdx(Math.min(1, selectedTrace.steps.length - 1));
      playFlightAnimation(selectedTrace);
    } else if (hopId) {
      setFocusedHopId(hopId);
      const stepIdx = selectedTrace.steps.findIndex((s) => s.hop_id === hopId);
      if (stepIdx >= 0) setFocusedStepIdx(stepIdx);
      playFlightAnimation(selectedTrace, hopId);
    }
  }

  async function runSimulation(scenario: "failover_429" | "p2p_split" | "upstream_400") {
    setSimulating(true);
    try {
      const res = await apiRequest<{ trace: TrafficTrace; overview: TrafficOverview; traces: TrafficTrace[] }>(
        apiBase,
        "/api/v1/admin/traces/simulate",
        { method: "POST", adminToken, body: { scenario } }
      );
      onTracesUpdated(res.traces || [], res.overview);
      if (res.trace) {
        setSelectedId(res.trace.id);
        setSelectedSegId(null);
        setCtxFilter("all");
        playFlightAnimation(res.trace);
        setToast({
          tone: scenario === "upstream_400" ? "warning" : "success",
          text: tx(
            `已注入实时流量演练「${res.trace.request_id}」并触发路由动画！`,
            `Injected live drill ${res.trace.request_id} and launched routing animation!`
          ),
        });
      }
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("演练失败", "Simulation failed") });
    } finally {
      setSimulating(false);
    }
  }

  async function runDryReplay() {
    if (!selectedTrace) return;
    setReplaying(true);
    playFlightAnimation(selectedTrace);
    try {
      const res = await apiRequest<any>(apiBase, `/api/v1/admin/traces/${selectedTrace.id}/replay`, {
        method: "POST",
        adminToken,
      });
      setReplayBanner(res);
      setToast({
        tone: "success",
        text: tx("零明文策略演练重放完成（未产生真实扣费）", "Zero-plaintext dry-run replay verified"),
      });
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("重放失败", "Replay failed") });
    } finally {
      setReplaying(false);
    }
  }

  const totalReqs = overview?.total_requests ?? traces.length;
  const successRate = totalReqs > 0 ? (((overview?.success_count ?? 0) / totalReqs) * 100).toFixed(1) : "100.0";

  // Context Window computations
  const activeSegments = selectedTrace?.context_segments || [];
  const visibleSegments = ctxFilter === "all" ? activeSegments : activeSegments.filter((s) => s.kind === ctxFilter);
  const inputToks = selectedTrace?.input_tokens || 0;
  const ctxLimit = selectedTrace?.context_limit || 200_000;
  const usedPct = Math.min(100, Math.max(0.5, Number(((inputToks / Math.max(1, ctxLimit)) * 100).toFixed(1))));
  const remainingToks = Math.max(0, ctxLimit - inputToks);
  const selectedSeg = activeSegments.find((s) => s.id === selectedSegId) || null;

  const segColorMap: Record<string, { box: string; bar: string; dot: string; activeRing: string }> = {
    system: {
      box: "border-sky-300/80 bg-sky-50/90 text-sky-950 hover:bg-sky-100/80 dark:border-sky-800/80 dark:bg-sky-950/40 dark:text-sky-100",
      bar: "bg-sky-500",
      dot: "bg-sky-500",
      activeRing: "ring-2 ring-sky-500 shadow-md shadow-sky-500/20 scale-[1.02]",
    },
    tools: {
      box: "border-amber-300/80 bg-amber-50/90 text-amber-950 hover:bg-amber-100/80 dark:border-amber-800/80 dark:bg-amber-950/40 dark:text-amber-100",
      bar: "bg-amber-500",
      dot: "bg-amber-500",
      activeRing: "ring-2 ring-amber-500 shadow-md shadow-amber-500/20 scale-[1.02]",
    },
    skills: {
      box: "border-emerald-300/80 bg-emerald-50/90 text-emerald-950 hover:bg-emerald-100/80 dark:border-emerald-800/80 dark:bg-emerald-950/40 dark:text-emerald-100",
      bar: "bg-emerald-500",
      dot: "bg-emerald-500",
      activeRing: "ring-2 ring-emerald-500 shadow-md shadow-emerald-500/20 scale-[1.02]",
    },
    chat: {
      box: "border-violet-300/80 bg-violet-50/90 text-violet-950 hover:bg-violet-100/80 dark:border-violet-800/80 dark:bg-violet-950/40 dark:text-violet-100",
      bar: "bg-violet-500",
      dot: "bg-violet-500",
      activeRing: "ring-2 ring-violet-500 shadow-md shadow-violet-500/20 scale-[1.02]",
    },
  };

  const gwTotal = Math.max(1, selectedTrace?.gateway_ms || 9);

  return (
    <div className="space-y-5">
      {/* Custom motion keyframes for click ripples, owl flight gliding, dash flow & failover shake */}
      <style>{`
        @keyframes owlay-dash-flow {
          to { stroke-dashoffset: -28; }
        }
        @keyframes owlay-fly-lr {
          0% { left: 6%; opacity: 0; transform: translate(-50%, -50%) scale(0.75) rotate(-8deg); }
          15% { opacity: 1; transform: translate(-50%, -50%) scale(1.06) rotate(4deg); }
          85% { opacity: 1; transform: translate(-50%, -50%) scale(1.06) rotate(-3deg); }
          100% { left: 94%; opacity: 0; transform: translate(-50%, -50%) scale(0.85) rotate(0deg); }
        }
        @keyframes owlay-ripple {
          0% { transform: scale(0.88); opacity: 0.75; }
          100% { transform: scale(1.12); opacity: 0; }
        }
        @keyframes owlay-failover-bump {
          0%, 100% { transform: translateX(0); }
          25% { transform: translateX(-4px); }
          55% { transform: translateX(4px); }
          80% { transform: translateX(-2px); }
        }
        @keyframes owlay-spin-slow {
          from { transform: rotate(0deg); }
          to { transform: rotate(360deg); }
        }
        .owlay-dashed-flow {
          stroke-dasharray: 5 5;
          animation: owlay-dash-flow 0.9s linear infinite;
        }
        .owlay-flight-glider {
          animation: owlay-fly-lr 0.56s cubic-bezier(0.22, 1, 0.36, 1) forwards;
        }
        .owlay-node-ripple {
          animation: owlay-ripple 0.62s ease-out forwards;
        }
        .owlay-bump-amber {
          animation: owlay-failover-bump 0.42s ease-in-out;
        }
        .owlay-orbit-ring {
          animation: owlay-spin-slow 6s linear infinite;
        }
        .owlay-hatched-free {
          background-image: repeating-linear-gradient(
            -45deg,
            rgba(148, 163, 184, 0.08),
            rgba(148, 163, 184, 0.08) 6px,
            transparent 6px,
            transparent 12px
          );
        }
      `}</style>

      {/* =====================================================================
          1. 全站实时运营监控 KPI 顶栏
         ===================================================================== */}
      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-5">
        <StatCard
          label={tx("全站观测请求", "Global Requests")}
          value={String(totalReqs)}
          hint={tx(`交付成功率 ${successRate}% · 实时追踪`, `${successRate}% Delivered · Live`)}
          icon={<Activity className="h-4 w-4 text-indigo-600" />}
        />
        <StatCard
          label={tx("智能改道 / 429 容灾", "Auto Reroutes")}
          value={String(overview?.rerouted_count ?? 0)}
          hint={tx("首字节前 0ms 无感切流挽回", "Pre-TTFT zero-drop failover")}
          icon={<GitBranch className="h-4 w-4 text-amber-600" />}
        />
        <StatCard
          label={tx("报错 / 反作弊拦截", "Errors / Anti-Cheat")}
          value={`${overview?.agent_visible_errors ?? 0} / ${overview?.anti_cheat_blocked ?? 0}`}
          hint={tx(
            `脱敏累计命中 ${overview?.total_masking_hits ?? 0} 处敏感凭证`,
            `${overview?.total_masking_hits ?? 0} secrets masked`
          )}
          icon={<ShieldAlert className="h-4 w-4 text-rose-600" />}
        />
        <StatCard
          label={tx("平均网关开销 / TTFT", "Avg Gateway / TTFT")}
          value={`${overview?.avg_gateway_ms ?? 9}ms`}
          hint={tx(`全站平均首字 ${overview?.avg_ttft_ms ?? 310}ms`, `Avg TTFT ${overview?.avg_ttft_ms ?? 310}ms`)}
          icon={<Zap className="h-4 w-4 text-emerald-600" />}
        />
        <StatCard
          label={tx("缓存命中 / 净毛利", "Cache Hit / Margin")}
          value={`${overview?.avg_cache_hit_pct ?? 64}%`}
          hint={tx(
            `本批净毛利 +${formatMicroCredits(overview?.total_margin_micro ?? 0)}`,
            `Net Margin +${formatMicroCredits(overview?.total_margin_micro ?? 0)}`
          )}
          icon={<Sparkles className="h-4 w-4 text-violet-600" />}
        />
      </div>

      {/* =====================================================================
          2. 核心交互式全站路由动画舞台（参考 Magpie 路由视图 + 全站运营适配 + 点击动画）
         ===================================================================== */}
      {selectedTrace ? (
        <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-sm dark:border-slate-800 dark:bg-slate-900">
          {/* Top Stage Header */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 bg-slate-50/70 px-5 py-3.5 dark:border-slate-800 dark:bg-slate-950/60">
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex h-2.5 w-2.5 animate-pulse rounded-full bg-emerald-500" />
                <span className="font-mono text-sm font-bold text-slate-900 dark:text-white">
                  {selectedTrace.model}
                  {selectedTrace.resolved_model !== selectedTrace.model && (
                    <span className="ml-1.5 text-amber-600 dark:text-amber-400">→ {selectedTrace.resolved_model}</span>
                  )}
                </span>
                <Badge tone={poolMeta(selectedTrace.pool, tx).tone}>{poolMeta(selectedTrace.pool, tx).label}</Badge>
                <Badge tone="neutral">{selectedTrace.ingress_protocol}</Badge>
                <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700 ring-1 ring-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:ring-emerald-800">
                  <ShieldCheck className="h-3 w-3" />
                  {tx("全站合规 · 零正文留存", "Zero-Plaintext Ops")}
                </span>
              </div>
              <p className="text-xs text-slate-500 dark:text-slate-400">
                {tx(
                  `当前剖析请求 ${selectedTrace.request_id} · 通道池共评估 ${selectedTrace.hops.length} 个候选通道（点击任意节点或下方请求行即可重演猫头鹰路由飞行动画）`,
                  `Inspecting ${selectedTrace.request_id} · ${selectedTrace.hops.length} candidate channels (click any node or log row to replay animation)`
                )}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <Button
                size="sm"
                variant="primary"
                onClick={() => playFlightAnimation(selectedTrace)}
                className="transition active:scale-95"
              >
                <Play className="h-3.5 w-3.5" /> {tx("播放路由动画", "Play Animation")}
              </Button>
              <div className="flex items-center overflow-hidden rounded-xl border border-slate-200 bg-white text-[11px] font-semibold dark:border-slate-700 dark:bg-slate-900">
                <button
                  type="button"
                  disabled={simulating}
                  onClick={() => runSimulation("failover_429")}
                  className="cursor-pointer px-2.5 py-1.5 text-amber-700 transition hover:bg-amber-50 active:scale-95 disabled:opacity-50 dark:text-amber-300 dark:hover:bg-amber-950/40"
                >
                  {tx("+ 429 改道演练", "+ 429 Failover")}
                </button>
                <span className="h-4 w-px bg-slate-200 dark:bg-slate-700" />
                <button
                  type="button"
                  disabled={simulating}
                  onClick={() => runSimulation("p2p_split")}
                  className="cursor-pointer px-2.5 py-1.5 text-violet-700 transition hover:bg-violet-50 active:scale-95 disabled:opacity-50 dark:text-violet-300 dark:hover:bg-violet-950/40"
                >
                  {tx("+ P2P 分账", "+ P2P Split")}
                </button>
                <span className="h-4 w-px bg-slate-200 dark:bg-slate-700" />
                <button
                  type="button"
                  disabled={simulating}
                  onClick={() => runSimulation("upstream_400")}
                  className="cursor-pointer px-2.5 py-1.5 text-rose-700 transition hover:bg-rose-50 active:scale-95 disabled:opacity-50 dark:text-rose-300 dark:hover:bg-rose-950/40"
                >
                  {tx("+ 故障演练", "+ Error Drill")}
                </button>
              </div>
              <button
                type="button"
                onClick={() => setExpandedStage((v) => !v)}
                className="inline-flex cursor-pointer items-center gap-1 rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-600 transition hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
              >
                {expandedStage ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
                {expandedStage ? tx("收起", "Collapse") : tx("展开", "Expand")}
              </button>
            </div>
          </div>

          {/* Animated 3-Column Routing Topology Stage */}
          {expandedStage && (
            <div className="relative bg-gradient-to-b from-slate-50/40 via-white to-slate-50/40 px-5 py-6 dark:from-slate-950/40 dark:via-slate-900 dark:to-slate-950/40">
              {/* Subtle dot grid texture */}
              <div
                className="pointer-events-none absolute inset-0 opacity-40 dark:opacity-15"
                style={{
                  backgroundImage: "radial-gradient(#cbd5e1 1px, transparent 1px)",
                  backgroundSize: "20px 20px",
                }}
              />

              <div className="relative z-10 grid grid-cols-1 items-center gap-4 lg:grid-cols-12">
                {/* ---------- NODE 1: 租户调用端 (Clickable!) ---------- */}
                <div className="lg:col-span-3">
                  <button
                    type="button"
                    onClick={() => handleNodeClick("tenant")}
                    className={`group relative w-full cursor-pointer rounded-2xl border bg-white p-4 text-left shadow-sm transition-all duration-300 hover:-translate-y-0.5 hover:shadow-md active:scale-[0.98] dark:bg-slate-900 ${
                      animPhase === 1
                        ? "border-indigo-500 ring-4 ring-indigo-500/20"
                        : "border-slate-200/90 hover:border-indigo-300 dark:border-slate-700"
                    }`}
                  >
                    {(clickedNode === "tenant" || animPhase === 1) && (
                      <span className="owlay-node-ripple pointer-events-none absolute inset-0 rounded-2xl border-2 border-indigo-400" />
                    )}
                    <div className="mb-2 flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span className="flex h-7 w-7 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600 dark:bg-indigo-950/60 dark:text-indigo-300">
                          <User className="h-4 w-4" />
                        </span>
                        <span className="truncate text-xs font-bold text-slate-900 dark:text-white">
                          {selectedTrace.client_app}
                        </span>
                      </div>
                      <Badge tone={tierBadgeStyle(selectedTrace.tenant_tier).tone}>
                        {tierBadgeStyle(selectedTrace.tenant_tier).label}
                      </Badge>
                    </div>
                    <div className="truncate font-mono text-xs font-semibold text-slate-700 dark:text-slate-200">
                      {selectedTrace.tenant_email}
                    </div>
                    <div className="mt-1.5 flex items-center justify-between text-[11px] text-slate-500">
                      <span className="font-mono">{selectedTrace.client_ip_masked}</span>
                      <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] dark:bg-slate-800">
                        {selectedTrace.api_key_prefix}
                      </span>
                    </div>
                  </button>
                </div>

                {/* ---------- TRACK 1: Tenant -> OwlayAI Gateway Flight Path ---------- */}
                <div className="relative hidden h-16 items-center justify-center lg:col-span-1 lg:flex">
                  <svg className="h-12 w-full overflow-visible" viewBox="0 0 100 40" fill="none">
                    <path
                      d="M 0 20 L 94 20"
                      stroke={animPhase >= 1 ? "#6366f1" : "#cbd5e1"}
                      strokeWidth={animPhase === 1 ? "2.5" : "2"}
                      className="owlay-dashed-flow transition-colors duration-300"
                    />
                    <polygon
                      points="90,15 100,20 90,25"
                      fill={animPhase >= 1 ? "#6366f1" : "#94a3b8"}
                      className="transition-colors duration-300"
                    />
                  </svg>
                  {/* Flying cute baby eagle-owl during Phase 1! */}
                  {animPhase === 1 && (
                    <div
                      key={`glider-1-${animRunKey}`}
                      className="owlay-flight-glider pointer-events-none absolute top-1/2 z-20 flex items-center gap-1"
                    >
                      <span className="rounded-full bg-white p-0.5 shadow-lg ring-2 ring-indigo-400">
                        <OwlayLogo size={26} variant="admin" animated={false} />
                      </span>
                    </div>
                  )}
                </div>

                {/* ---------- NODE 2: OwlayAI 猫头鹰全站网关 (Clickable!) ---------- */}
                <div className="lg:col-span-3">
                  <button
                    type="button"
                    onClick={() => handleNodeClick("gateway")}
                    className={`group relative w-full cursor-pointer rounded-2xl border bg-white p-4 text-left shadow-sm transition-all duration-300 hover:-translate-y-0.5 hover:shadow-md active:scale-[0.98] dark:bg-slate-900 ${
                      animPhase === 2
                        ? "border-amber-400 ring-4 ring-amber-400/25"
                        : selectedTrace.outcome === "error" || selectedTrace.anti_cheat_flagged
                          ? "border-rose-300 dark:border-rose-800"
                          : "border-indigo-200 dark:border-indigo-800"
                    }`}
                  >
                    {(clickedNode === "gateway" || animPhase === 2) && (
                      <span className="owlay-node-ripple pointer-events-none absolute inset-0 rounded-2xl border-2 border-amber-400" />
                    )}
                    <div className="flex items-center gap-3">
                      <div className="relative shrink-0">
                        {animPhase >= 1 && animPhase <= 4 && (
                          <span className="owlay-orbit-ring pointer-events-none absolute -inset-1.5 rounded-2xl border-2 border-dashed border-amber-400/80" />
                        )}
                        <OwlayLogo size={42} variant="admin" />
                      </div>
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between gap-1">
                          <span className="truncate text-sm font-bold text-slate-900 dark:text-white">
                            {tx("OwlayAI 全站网关", "OwlayAI Gateway")}
                          </span>
                          <span className="rounded-full bg-indigo-50 px-2 py-0.5 font-mono text-[10px] font-bold text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300">
                            {selectedTrace.gateway_ms}ms
                          </span>
                        </div>
                        <div className="mt-0.5 font-mono text-[11px] text-slate-500">
                          cloud-relay :8080 · {tx("多租户微内核", "Microkernel")}
                        </div>
                      </div>
                    </div>

                    <div className="mt-3 flex flex-wrap gap-1.5 text-[10px]">
                      <span
                        className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-semibold ${
                          selectedTrace.masking_hits > 0
                            ? "bg-amber-50 text-amber-700 ring-1 ring-amber-200 dark:bg-amber-950/40 dark:text-amber-300"
                            : "bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300"
                        }`}
                      >
                        <EyeOff className="h-3 w-3" />
                        {selectedTrace.masking_hits > 0
                          ? tx(`脱敏命中 ${selectedTrace.masking_hits}`, `Masked ${selectedTrace.masking_hits}`)
                          : tx("脱敏放行", "Mask Clean")}
                      </span>
                      <span className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2 py-0.5 font-medium text-slate-700 dark:bg-slate-800 dark:text-slate-300">
                        <Layers className="h-3 w-3" />
                        {tx(`中间件 ${selectedTrace.middlewares_applied.length}`, `Hooks ${selectedTrace.middlewares_applied.length}`)}
                      </span>
                      {selectedTrace.rerouted && (
                        <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 font-semibold text-amber-700 dark:text-amber-300">
                          <GitBranch className="h-3 w-3" /> {tx("429 瞬切", "Failover")}
                        </span>
                      )}
                    </div>
                  </button>
                </div>

                {/* ---------- TRACK 2: OwlayAI Gateway -> Upstream Pool Multi-Hop Flight Path ---------- */}
                <div className="relative hidden h-28 items-center justify-center lg:col-span-1 lg:flex">
                  <svg className="h-full w-full overflow-visible" viewBox="0 0 100 100" fill="none">
                    {/* Upper curve (Hop 1) */}
                    <path
                      d={selectedTrace.hops.length > 1 ? "M 0 50 C 42 50, 52 24, 94 24" : "M 0 50 L 94 50"}
                      stroke={
                        animPhase === 3
                          ? selectedTrace.hops[0]?.outcome === "rerouted"
                            ? "#f59e0b"
                            : selectedTrace.hops[0]?.outcome === "failed" || selectedTrace.hops[0]?.outcome === "anti_cheat"
                              ? "#f43f5e"
                              : "#10b981"
                          : selectedTrace.hops[0]?.outcome === "rerouted"
                            ? "#fbbf24"
                            : "#10b981"
                      }
                      strokeWidth={animPhase === 3 ? "2.8" : "2"}
                      className="owlay-dashed-flow transition-colors duration-300"
                    />
                    <polygon
                      points={selectedTrace.hops.length > 1 ? "90,19 100,24 90,29" : "90,45 100,50 90,55"}
                      fill={selectedTrace.hops[0]?.outcome === "rerouted" ? "#f59e0b" : "#10b981"}
                    />
                    {/* Lower curve (Hop 2 failover/recovery or standby) */}
                    {selectedTrace.hops.length > 1 && (
                      <>
                        <path
                          d="M 0 50 C 42 50, 52 74, 94 74"
                          stroke={
                            selectedTrace.hops[1]?.outcome === "success"
                              ? "#10b981"
                              : selectedTrace.hops[1]?.outcome === "failed"
                                ? "#f43f5e"
                                : "#cbd5e1"
                          }
                          strokeWidth={animPhase === 4 ? "2.8" : "1.8"}
                          className={
                            selectedTrace.hops[1]?.outcome === "standby"
                              ? "opacity-60"
                              : "owlay-dashed-flow transition-colors duration-300"
                          }
                          strokeDasharray={selectedTrace.hops[1]?.outcome === "standby" ? "4 4" : undefined}
                        />
                        <polygon
                          points="90,69 100,74 90,79"
                          fill={
                            selectedTrace.hops[1]?.outcome === "success"
                              ? "#10b981"
                              : selectedTrace.hops[1]?.outcome === "failed"
                                ? "#f43f5e"
                                : "#cbd5e1"
                          }
                        />
                      </>
                    )}
                  </svg>

                  {/* Flying cute baby eagle-owl during Phase 3 or Phase 4! */}
                  {(animPhase === 3 || animPhase === 4) && (
                    <div
                      key={`glider-2-${animPhase}-${animRunKey}`}
                      className="owlay-flight-glider pointer-events-none absolute z-20"
                      style={{
                        top:
                          selectedTrace.hops.length === 1
                            ? "50%"
                            : animPhase === 3
                              ? "25%"
                              : "74%",
                      }}
                    >
                      <span
                        className={`block rounded-full bg-white p-0.5 shadow-lg ring-2 ${
                          animPhase === 3 && selectedTrace.hops[0]?.outcome === "rerouted"
                            ? "ring-amber-400"
                            : selectedTrace.outcome === "error"
                              ? "ring-rose-500"
                              : "ring-emerald-400"
                        }`}
                      >
                        <OwlayLogo size={26} variant="admin" animated={false} />
                      </span>
                    </div>
                  )}
                </div>

                {/* ---------- NODE 3: 上游通道池 / P2P 共享节点容器 (Magpie Dashed Pool Frame!) ---------- */}
                <div className="lg:col-span-4">
                  <div className="space-y-2 rounded-2xl border-2 border-dashed border-slate-300/90 bg-white/80 p-3 dark:border-slate-700 dark:bg-slate-900/60">
                    <div className="flex items-center justify-between px-1 text-[11px] font-semibold text-slate-500">
                      <span className="flex items-center gap-1.5">
                        <Server className="h-3.5 w-3.5 text-indigo-500" />
                        {tx("候选上游通道 / 共享节点池", "Upstream Pool / Shared Nodes")}
                      </span>
                      <span className="font-mono">{selectedTrace.hops.length} {tx("个节点", "nodes")}</span>
                    </div>

                    {selectedTrace.hops.map((hop, idx) => {
                      const pill = hopStatusPill(hop, tx);
                      const isFocused = focusedHopId === hop.id;
                      const isBumping = animPhase === 3 && idx === 0 && hop.outcome === "rerouted";
                      const isGlowingSuccess =
                        (animPhase === 4 && (hop.outcome === "success" || hop.outcome === "failed")) ||
                        (animPhase === 3 && selectedTrace.hops.length === 1);
                      return (
                        <button
                          key={hop.id}
                          type="button"
                          onClick={() => handleNodeClick(`hop-${hop.id}`, hop.id)}
                          className={`relative w-full cursor-pointer rounded-xl border p-3 text-left transition-all duration-300 hover:shadow-sm active:scale-[0.98] ${
                            isBumping ? "owlay-bump-amber" : ""
                          } ${
                            hop.outcome === "standby"
                              ? "border-slate-200/80 bg-slate-50/70 opacity-75 hover:opacity-100 dark:border-slate-800 dark:bg-slate-950/40"
                              : hop.outcome === "rerouted"
                                ? "border-amber-300 bg-amber-50/60 dark:border-amber-800 dark:bg-amber-950/30"
                                : hop.outcome === "failed" || hop.outcome === "anti_cheat"
                                  ? "border-rose-300 bg-rose-50/70 dark:border-rose-800 dark:bg-rose-950/30"
                                  : "border-emerald-300 bg-emerald-50/50 dark:border-emerald-800 dark:bg-emerald-950/25"
                          } ${
                            isFocused || isGlowingSuccess
                              ? hop.outcome === "failed" || hop.outcome === "anti_cheat"
                                ? "ring-2 ring-rose-400"
                                : hop.outcome === "rerouted"
                                  ? "ring-2 ring-amber-400"
                                  : "ring-2 ring-emerald-400"
                              : ""
                          }`}
                        >
                          {clickedNode === `hop-${hop.id}` && (
                            <span className="owlay-node-ripple pointer-events-none absolute inset-0 rounded-xl border-2 border-indigo-400" />
                          )}
                          <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5">
                                {hop.node_kind === "p2p_edge" ? (
                                  <Cpu className="h-3.5 w-3.5 shrink-0 text-violet-600" />
                                ) : (
                                  <Server className="h-3.5 w-3.5 shrink-0 text-indigo-600" />
                                )}
                                <span className="truncate text-xs font-bold text-slate-900 dark:text-white">
                                  {hop.channel_name}
                                </span>
                              </div>
                              <div className="mt-0.5 truncate font-mono text-[10px] text-slate-500">
                                {hop.account_label}
                                {hop.ttft_ms > 0 && ` · TTFT ${hop.ttft_ms}ms`}
                              </div>
                            </div>
                            <span className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-bold shadow-xs ${pill.cls}`}>
                              {pill.text}
                            </span>
                          </div>

                          {/* Magpie-inspired 7d / 5h Quota Bar */}
                          <div className="mt-2">
                            <div className="mb-1 flex items-center justify-between text-[10px] text-slate-500">
                              <span className="truncate">{hop.quota_reset_hint}</span>
                              <span className="font-mono font-semibold">{hop.quota_used_pct.toFixed(1)}%</span>
                            </div>
                            <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-200/90 dark:bg-slate-800">
                              <div
                                className={`h-full rounded-full transition-all duration-700 ${
                                  hop.quota_used_pct >= 90
                                    ? "bg-rose-500"
                                    : hop.quota_used_pct >= 70
                                      ? "bg-amber-500"
                                      : hop.node_kind === "p2p_edge"
                                        ? "bg-violet-500"
                                        : "bg-emerald-500"
                                }`}
                                style={{ width: `${Math.min(100, hop.quota_used_pct)}%` }}
                              />
                            </div>
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>
            </div>
          )}

          {/* Magpie-inspired Outcome Conclusion Strip + Trio Counters + Action Buttons */}
          <div className="flex flex-wrap items-center justify-between gap-4 border-t border-slate-100 bg-white px-5 py-3.5 dark:border-slate-800 dark:bg-slate-900">
            <div className="flex min-w-0 flex-1 items-start gap-2.5">
              {selectedTrace.outcome === "error" || selectedTrace.anti_cheat_flagged ? (
                <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-rose-500" />
              ) : selectedTrace.rerouted ? (
                <GitBranch className="mt-0.5 h-4 w-4 shrink-0 text-amber-500" />
              ) : (
                <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-500" />
              )}
              <p className="text-xs leading-relaxed font-medium text-slate-700 dark:text-slate-200">
                {selectedTrace.summary_line}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-5">
              {/* Magpie Signature Trio Counters */}
              <div className="flex items-center gap-4 border-r border-slate-200 pr-4 text-center dark:border-slate-800">
                <div>
                  <div className="font-mono text-base font-bold text-slate-900 dark:text-white">{totalReqs}</div>
                  <div className="text-[10px] text-slate-400">{tx("全站请求", "Requests")}</div>
                </div>
                <div>
                  <div className="font-mono text-base font-bold text-amber-600">{overview?.rerouted_count ?? 0}</div>
                  <div className="text-[10px] text-slate-400">{tx("智能改道", "Reroutes")}</div>
                </div>
                <div>
                  <div className="font-mono text-base font-bold text-rose-600">
                    {overview?.agent_visible_errors ?? 0}
                  </div>
                  <div className="text-[10px] text-slate-400">{tx("Agent 收到错误", "Agent Errors")}</div>
                </div>
              </div>

              {/* 3 Ops Action Buttons (inspired by Magpie 请求与响应 / 查看用量 / 重放) */}
              <div className="flex flex-wrap items-center gap-2">
                <Button size="sm" variant="secondary" onClick={() => setPayloadModalOpen(true)}>
                  <FileCode2 className="h-3.5 w-3.5" /> {tx("脱敏请求结构", "Redacted Trace")}
                </Button>
                <Button size="sm" variant="secondary" onClick={() => setBillingModalOpen(true)}>
                  <BarChart3 className="h-3.5 w-3.5" /> {tx("用量与毛利", "Usage & Margin")}
                </Button>
                <Button size="sm" variant="ghost" onClick={runDryReplay} disabled={replaying}>
                  <RotateCcw className={`h-3.5 w-3.5 ${replaying ? "animate-spin" : ""}`} />
                  {tx("演练重放", "Dry Replay")}
                </Button>
              </div>
            </div>
          </div>

          {/* Live Dry-Run Replay Verification Banner */}
          {replayBanner && (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-emerald-200/80 bg-emerald-50/70 px-5 py-2.5 text-xs text-emerald-900 dark:border-emerald-900/60 dark:bg-emerald-950/30 dark:text-emerald-200">
              <div className="flex items-center gap-2">
                <ShieldCheck className="h-4 w-4 text-emerald-600" />
                <span className="font-semibold">{replayBanner.verdict}</span>
                <span className="font-mono text-[11px] opacity-80">
                  {tx(
                    `当前会员等级：${replayBanner.tenant_tier} · 生效折率 ${(replayBanner.live_discount_mult * 10).toFixed(1)} 折 · 预估实收 ${formatMicroCredits(replayBanner.estimated_billed_micro)}`,
                    `Tier ${replayBanner.tenant_tier} · ${replayBanner.live_discount_mult}x · Est ${formatMicroCredits(replayBanner.estimated_billed_micro)}`
                  )}
                </span>
              </div>
              <button
                type="button"
                onClick={() => setReplayBanner(null)}
                className="cursor-pointer text-[11px] font-semibold underline"
              >
                {tx("关闭", "Dismiss")}
              </button>
            </div>
          )}
        </div>
      ) : (
        <EmptyState title={tx("暂无全站流量追踪记录", "No traffic traces yet")} />
      )}

      {/* =====================================================================
          3. 深度剖析双栏区：左侧「路由决策链 + 时间花在哪里」，右侧「上下文窗口 Treemap」
         ===================================================================== */}
      {selectedTrace && (
        <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
          {/* LEFT 5 COLS: Step-by-Step Decision Trace + Animated Latency Breakdown */}
          <div className="xl:col-span-5">
            <Card
              title={tx("选中请求是如何路由的", "Step-by-Step Routing Trace")}
              subtitle={`${selectedTrace.request_id} · ${fmtTime(selectedTrace.created_at)} · ${selectedTrace.tenant_email}`}
              action={
                <Badge dot tone={outcomeBadge(selectedTrace.outcome, selectedTrace.status_code, tx).tone}>
                  {outcomeBadge(selectedTrace.outcome, selectedTrace.status_code, tx).label}
                </Badge>
              }
            >
              <div className="space-y-2.5">
                {selectedTrace.steps.map((st, idx) => {
                  const isActive =
                    focusedStepIdx === idx ||
                    (animPhase > 0 && idx === Math.min(animPhase - 1, selectedTrace.steps.length - 1));
                  const dotCls =
                    st.tone === "rose"
                      ? "bg-rose-500"
                      : st.tone === "amber"
                        ? "bg-amber-500"
                        : st.tone === "emerald"
                          ? "bg-emerald-500"
                          : st.tone === "violet"
                            ? "bg-violet-500"
                            : "bg-indigo-500";
                  return (
                    <button
                      key={`${st.stage}-${idx}`}
                      type="button"
                      onClick={() => {
                        setFocusedStepIdx(idx);
                        if (st.hop_id) {
                          handleNodeClick(`hop-${st.hop_id}`, st.hop_id);
                        } else {
                          playFlightAnimation(selectedTrace);
                        }
                      }}
                      className={`flex w-full cursor-pointer items-start gap-2.5 rounded-xl border p-2.5 text-left transition-all duration-200 active:scale-[0.99] ${
                        isActive
                          ? "border-indigo-300 bg-indigo-50/60 shadow-xs dark:border-indigo-700 dark:bg-indigo-950/40"
                          : "border-transparent bg-slate-50/70 hover:border-slate-200 hover:bg-slate-50 dark:bg-slate-950/40 dark:hover:border-slate-800"
                      }`}
                    >
                      <span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${dotCls} ${isActive ? "scale-125 ring-4 ring-indigo-500/20" : ""}`} />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-xs font-bold text-slate-900 dark:text-white">{st.title}</span>
                          {st.latency_ms > 0 && (
                            <span className="shrink-0 font-mono text-[10px] text-slate-400">{st.latency_ms}ms</span>
                          )}
                        </div>
                        <p className="mt-0.5 text-[11px] leading-relaxed text-slate-600 dark:text-slate-400">
                          {st.detail}
                        </p>
                      </div>
                    </button>
                  );
                })}
              </div>

              {/* 「时间花在哪里」Animated Multi-Segment Waterfall */}
              <div className="mt-4 rounded-xl border border-slate-200/80 bg-slate-50/80 p-3.5 dark:border-slate-800 dark:bg-slate-950/60">
                <div className="mb-2 flex items-center justify-between text-xs">
                  <span className="flex items-center gap-1.5 font-bold text-slate-800 dark:text-slate-100">
                    <Clock className="h-3.5 w-3.5 text-indigo-500" />
                    {tx(`时间花在哪里 · OwlayAI 网关 ${selectedTrace.gateway_ms} 毫秒`, `Gateway Overhead: ${selectedTrace.gateway_ms}ms`)}
                  </span>
                  <span className="font-mono text-[11px] text-slate-500">
                    {tx(`上游首字 ${selectedTrace.ttft_ms}ms`, `Upstream TTFT ${selectedTrace.ttft_ms}ms`)}
                  </span>
                </div>

                <div className="flex h-2.5 w-full overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
                  <div
                    className="h-full bg-indigo-500 transition-all duration-700"
                    style={{ width: `${Math.max(12, Math.round((selectedTrace.masking_ms / gwTotal) * 100))}%` }}
                    title={tx(`脱敏 ${selectedTrace.masking_ms}ms`, `Masking ${selectedTrace.masking_ms}ms`)}
                  />
                  <div
                    className="h-full bg-violet-500 transition-all duration-700"
                    style={{ width: `${Math.max(10, Math.round((selectedTrace.middleware_ms / gwTotal) * 100))}%` }}
                    title={tx(`中间件 ${selectedTrace.middleware_ms}ms`, `Middleware ${selectedTrace.middleware_ms}ms`)}
                  />
                  <div
                    className="h-full bg-amber-500 transition-all duration-700"
                    style={{ width: `${Math.max(10, Math.round((selectedTrace.routing_ms / gwTotal) * 100))}%` }}
                    title={tx(`选路 ${selectedTrace.routing_ms}ms`, `Routing ${selectedTrace.routing_ms}ms`)}
                  />
                  <div
                    className="h-full bg-emerald-500 transition-all duration-700"
                    style={{ width: `${Math.max(8, Math.round((selectedTrace.forward_ms / gwTotal) * 100))}%` }}
                    title={tx(`转发 ${selectedTrace.forward_ms}ms`, `Forward ${selectedTrace.forward_ms}ms`)}
                  />
                </div>

                <div className="mt-2 flex flex-wrap items-center gap-3 text-[11px] text-slate-500">
                  <span className="flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-indigo-500" />
                    {tx(`脱敏 ${selectedTrace.masking_ms}ms`, `Mask ${selectedTrace.masking_ms}ms`)}
                  </span>
                  <span className="flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-violet-500" />
                    {tx(`中间件 ${selectedTrace.middleware_ms}ms`, `Hooks ${selectedTrace.middleware_ms}ms`)}
                  </span>
                  <span className="flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-amber-500" />
                    {tx(`智能选路 ${selectedTrace.routing_ms}ms`, `Route ${selectedTrace.routing_ms}ms`)}
                  </span>
                  <span className="flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-emerald-500" />
                    {tx(`流式转发 ${selectedTrace.forward_ms}ms`, `Forward ${selectedTrace.forward_ms}ms`)}
                  </span>
                </div>
              </div>

              {/* Magpie-style Raw Error / Anti-Cheat 原话 box */}
              {selectedTrace.raw_error && (
                <div className="mt-3 rounded-xl border border-rose-200 bg-rose-50/70 p-3 font-mono text-[11px] leading-relaxed text-rose-800 dark:border-rose-900/70 dark:bg-rose-950/40 dark:text-rose-200">
                  <span className="mr-1.5 font-sans font-bold">{tx("原话 / 风控记录：", "Upstream / Guard Raw:")}</span>
                  {selectedTrace.raw_error}
                </div>
              )}
            </Card>
          </div>

          {/* RIGHT 7 COLS: Interactive Zero-Plaintext Context Window Treemap */}
          <div className="xl:col-span-7">
            <Card
              title={tx("上下文窗口剖析（Context Window Treemap）", "Context Window Treemap")}
              subtitle={tx(
                "仅按分词元数据聚合统计（零租户正文留存）· 点击任意区块可联动定位明细与成本优化建议",
                "Zero-plaintext structural token breakdown · Click any block to inspect optimization insights"
              )}
              action={
                <div className="flex items-center gap-1.5">
                  <Badge tone="emerald">
                    {tx(`缓存命中 ${selectedTrace.cache_hit_pct}%`, `Cache ${selectedTrace.cache_hit_pct}%`)}
                  </Badge>
                  <Badge tone="indigo">{tx(`已用 ${usedPct}%`, `${usedPct}% Used`)}</Badge>
                </div>
              }
            >
              {/* Token Headline + Category Filter Pills */}
              <div className="mb-3.5 flex flex-wrap items-end justify-between gap-3">
                <div>
                  <div className="flex items-baseline gap-1.5">
                    <span className="font-mono text-2xl font-bold text-slate-900 dark:text-white">{fmtK(inputToks)}</span>
                    <span className="font-mono text-xs text-slate-400">/ {fmtK(ctxLimit)} token</span>
                  </div>
                  <div className="mt-0.5 text-[11px] text-slate-500">
                    {tx(
                      `剩余 ${fmtK(remainingToks)} · 缓存读取 ${fmtK(selectedTrace.cache_read_tokens)} · 输出 ${fmtK(selectedTrace.output_tokens)}`,
                      `${fmtK(remainingToks)} free · Cache read ${fmtK(selectedTrace.cache_read_tokens)} · Output ${fmtK(selectedTrace.output_tokens)}`
                    )}
                  </div>
                </div>

                <div className="flex flex-wrap gap-1.5">
                  {(
                    [
                      ["all", tx("全部", "All")],
                      ["system", tx("系统提示词", "System")],
                      ["tools", tx("工具", "Tools")],
                      ["skills", tx("技能", "Skills")],
                      ["chat", tx("会话内容", "Turns")],
                    ] as const
                  ).map(([k, lbl]) => (
                    <button
                      key={k}
                      type="button"
                      onClick={() => {
                        setCtxFilter(k);
                        setSelectedSegId(null);
                      }}
                      className={`cursor-pointer rounded-full px-2.5 py-1 text-[11px] font-semibold transition active:scale-95 ${
                        ctxFilter === k
                          ? "bg-indigo-600 text-white shadow-xs"
                          : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                      }`}
                    >
                      {lbl}
                    </button>
                  ))}
                </div>
              </div>

              {/* Interactive Clickable Treemap (Magpie Pastel Blocks + Diagonal Hatched Remaining Space) */}
              <div className="mb-3.5 grid min-h-[146px] grid-cols-12 gap-2 rounded-2xl border border-slate-200/80 bg-slate-50/70 p-2.5 dark:border-slate-800 dark:bg-slate-950/70">
                <div className="col-span-7 grid grid-cols-2 gap-2">
                  {activeSegments.map((seg, i) => {
                    const style = segColorMap[seg.kind] || segColorMap.system;
                    const isSelected = selectedSegId === seg.id;
                    const isDimmed =
                      (ctxFilter !== "all" && seg.kind !== ctxFilter) || (selectedSegId !== null && !isSelected);
                    const pct = inputToks > 0 ? Math.round((seg.tokens / inputToks) * 100) : 0;
                    const spanCls = i === activeSegments.length - 1 && activeSegments.length % 2 === 1 ? "col-span-2" : "";
                    return (
                      <button
                        key={seg.id}
                        type="button"
                        onClick={() => setSelectedSegId((prev) => (prev === seg.id ? null : seg.id))}
                        className={`flex cursor-pointer flex-col justify-between rounded-xl border p-2.5 text-left transition-all duration-200 active:scale-[0.97] ${spanCls} ${style.box} ${
                          isSelected ? style.activeRing : ""
                        } ${isDimmed ? "opacity-40" : "opacity-100"}`}
                      >
                        <div className="flex items-start justify-between gap-1.5">
                          <span className="line-clamp-1 text-[11px] font-bold">{seg.label}</span>
                          {seg.cached && (
                            <span className="shrink-0 rounded bg-white/80 px-1 py-0.5 text-[9px] font-bold text-emerald-700 dark:bg-slate-900/70 dark:text-emerald-300">
                              CACHE
                            </span>
                          )}
                        </div>
                        <div className="mt-1.5 flex items-baseline justify-between font-mono">
                          <span className="text-xs font-extrabold">{fmtK(seg.tokens)}</span>
                          <span className="text-[10px] opacity-75">{pct}%</span>
                        </div>
                      </button>
                    );
                  })}
                </div>

                {/* Hatched Diagonal Remaining Space Block (Signature Magpie Visual!) */}
                <div className="owlay-hatched-free col-span-5 flex flex-col justify-between rounded-xl border border-dashed border-slate-300 bg-white/80 p-3 dark:border-slate-700 dark:bg-slate-900/50">
                  <div>
                    <div className="text-xs font-semibold text-slate-600 dark:text-slate-300">
                      {tx("剩余可用上下文空间", "Remaining Context Space")}
                    </div>
                    <div className="mt-1 text-[11px] text-slate-400">
                      {tx("模型上限 ", "Window ")}
                      {fmtK(ctxLimit)} token
                    </div>
                  </div>
                  <div>
                    <div className="font-mono text-lg font-extrabold text-slate-800 dark:text-slate-100">
                      {fmtK(remainingToks)}
                    </div>
                    <div className="mt-1 flex items-center justify-between text-[10px] text-slate-500">
                      <span>{tx("空闲占比", "Free Ratio")}</span>
                      <span className="font-mono font-bold">{(100 - usedPct).toFixed(1)}%</span>
                    </div>
                  </div>
                </div>
              </div>

              {/* Dynamic Click Insight Banner when a Treemap Block is clicked */}
              {selectedSeg && (
                <div className="mb-3.5 flex items-center justify-between gap-2 rounded-xl border border-indigo-200 bg-indigo-50/70 px-3.5 py-2 text-xs text-indigo-900 dark:border-indigo-800 dark:bg-indigo-950/40 dark:text-indigo-200">
                  <div className="flex items-center gap-2">
                    <Sparkles className="h-3.5 w-3.5 shrink-0 text-indigo-600" />
                    <span>
                      <strong>{selectedSeg.label}</strong>（{fmtK(selectedSeg.tokens)} token）：
                      {selectedSeg.insight || tx("已纳入上下文结构统计。", "Included in structural token telemetry.")}
                    </span>
                  </div>
                  <button
                    type="button"
                    onClick={() => setSelectedSegId(null)}
                    className="shrink-0 cursor-pointer text-[11px] font-semibold underline"
                  >
                    {tx("取消高亮", "Clear")}
                  </button>
                </div>
              )}

              {/* Breakdown Bars List (Synced Click Highlight) */}
              <div className="space-y-1.5">
                {visibleSegments.map((seg) => {
                  const style = segColorMap[seg.kind] || segColorMap.system;
                  const pct = inputToks > 0 ? Math.round((seg.tokens / inputToks) * 100) : 0;
                  const isSelected = selectedSegId === seg.id;
                  return (
                    <button
                      key={seg.id}
                      type="button"
                      onClick={() => setSelectedSegId((prev) => (prev === seg.id ? null : seg.id))}
                      className={`flex w-full cursor-pointer items-center gap-3 rounded-lg px-2 py-1.5 text-xs transition ${
                        isSelected
                          ? "bg-indigo-50/80 ring-1 ring-indigo-300 dark:bg-indigo-950/40 dark:ring-indigo-700"
                          : "hover:bg-slate-50 dark:hover:bg-slate-800/50"
                      }`}
                    >
                      <span className={`h-2.5 w-2.5 shrink-0 rounded-sm ${style.dot}`} />
                      <span className="w-44 truncate text-left font-medium text-slate-700 dark:text-slate-300">
                        {seg.label}
                      </span>
                      <div className="h-2 flex-1 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
                        <div
                          className={`h-full rounded-full transition-all duration-500 ${style.bar}`}
                          style={{ width: `${Math.max(2, pct)}%` }}
                        />
                      </div>
                      <span className="w-24 text-right font-mono text-[11px] text-slate-600 dark:text-slate-400">
                        {fmtK(seg.tokens)} ({pct}%)
                      </span>
                    </button>
                  );
                })}
              </div>
            </Card>
          </div>
        </div>
      )}

      {/* =====================================================================
          4. 全站多租户实时请求流（点击任意行自动播放路由飞行动画并切换上下文剖析）
         ===================================================================== */}
      <Card
        title={tx(`全站实时请求流（${filteredTraces.length} / ${traces.length}）`, `Global Live Traffic Stream (${filteredTraces.length})`)}
        subtitle={tx(
          "点击任意一条多租户请求记录，立即在上方舞台重演猫头鹰路由飞行动画、429 改道过程与上下文 Treemap 剖析",
          "Click any multi-tenant request row to replay the animated routing topology & context breakdown above"
        )}
      >
        {/* Multi-Dimensional Filter Bar */}
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-1.5">
            {(
              [
                ["all", tx("全部状态", "All")],
                ["success", tx("成功交付", "Delivered")],
                ["rerouted", tx("发生改道", "Rerouted")],
                ["error", tx("报错 / 风控", "Errors / Guard")],
              ] as const
            ).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                onClick={() => setOutcomeFilter(k)}
                className={`cursor-pointer rounded-full px-3 py-1 text-xs font-semibold transition active:scale-95 ${
                  outcomeFilter === k
                    ? "bg-indigo-600 text-white"
                    : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                }`}
              >
                {lbl}
              </button>
            ))}

            <span className="mx-1 h-4 w-px bg-slate-200 dark:bg-slate-700" />

            {(
              [
                ["all", tx("全部池", "All Pools")],
                ["official", tx("官稳主力", "Official")],
                ["economy", tx("峰谷经济", "Economy")],
                ["community", tx("社区共享", "P2P Shared")],
              ] as const
            ).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                onClick={() => setPoolFilter(k)}
                className={`cursor-pointer rounded-full px-2.5 py-1 text-xs font-medium transition active:scale-95 ${
                  poolFilter === k
                    ? "bg-slate-900 text-white dark:bg-white dark:text-slate-900"
                    : "border border-slate-200 bg-white text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>

          <div className="relative w-64">
            <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
            <input
              value={searchQ}
              onChange={(e) => setSearchQ(e.target.value)}
              placeholder={tx("搜索请求 ID / 租户 / 模型 / 通道...", "Search req ID, tenant, model...")}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
            />
          </div>
        </div>

        {filteredTraces.length === 0 ? (
          <EmptyState title={tx("没有匹配的流量记录", "No matching traces")} />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800">
                <tr>
                  <th className="py-2.5 pl-3 font-medium">{tx("时间 / 请求 ID", "Time / Req ID")}</th>
                  <th className="py-2.5 font-medium">{tx("租户 & 等级", "Tenant & Tier")}</th>
                  <th className="py-2.5 font-medium">{tx("模型 & 协议", "Model & Proto")}</th>
                  <th className="py-2.5 font-medium">{tx("路由路径与改道", "Route & Failover")}</th>
                  <th className="py-2.5 font-medium">{tx("首字 / 网关", "TTFT / GW")}</th>
                  <th className="py-2.5 font-medium">{tx("上下文 / 缓存", "Context / Cache")}</th>
                  <th className="py-2.5 font-medium">{tx("实收 / 毛利", "Billed / Margin")}</th>
                  <th className="py-2.5 pr-3 text-right font-medium">{tx("状态", "Status")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-slate-800/80">
                {filteredTraces.map((tr) => {
                  const isSel = selectedTrace?.id === tr.id;
                  const ob = outcomeBadge(tr.outcome, tr.status_code, tx);
                  const tb = tierBadgeStyle(tr.tenant_tier);
                  const activeHop =
                    tr.hops.find((h) => h.outcome === "success" || h.outcome === "failed" || h.outcome === "anti_cheat") ||
                    tr.hops[0];
                  return (
                    <tr
                      key={tr.id}
                      onClick={() => handleSelectTrace(tr)}
                      className={`group cursor-pointer transition-all ${
                        isSel
                          ? "bg-indigo-50/80 dark:bg-indigo-950/35"
                          : "hover:bg-slate-50/90 dark:hover:bg-slate-800/40"
                      }`}
                    >
                      <td className="relative py-3 pl-3">
                        {isSel && <span className="absolute top-1.5 bottom-1.5 left-0 w-1 rounded-r-full bg-indigo-600" />}
                        <div className="flex items-center gap-1.5 font-mono text-[11px] font-bold text-indigo-600 dark:text-indigo-400">
                          {isSel && <Play className="h-3 w-3 fill-current" />}
                          {tr.request_id}
                        </div>
                        <div className="font-mono text-[10px] text-slate-400">{fmtTime(tr.created_at)}</div>
                      </td>
                      <td className="py-3">
                        <div className="flex items-center gap-1.5">
                          <span className="font-medium text-slate-800 dark:text-slate-100">{tr.tenant_email}</span>
                          <Badge tone={tb.tone}>{tb.label}</Badge>
                        </div>
                        <div className="text-[10px] text-slate-400">
                          {tr.client_app} · {tr.client_ip_masked}
                        </div>
                      </td>
                      <td className="py-3">
                        <div className="font-mono font-semibold text-slate-900 dark:text-white">
                          {tr.model}
                          {tr.resolved_model !== tr.model && (
                            <span className="ml-1 text-[10px] text-amber-600">→ {tr.resolved_model}</span>
                          )}
                        </div>
                        <div className="text-[10px] text-slate-400">{tr.ingress_protocol}</div>
                      </td>
                      <td className="py-3">
                        <div className="flex items-center gap-1.5">
                          <Badge tone={poolMeta(tr.pool, tx).tone}>{poolMeta(tr.pool, tx).label}</Badge>
                          {tr.rerouted && (
                            <span className="inline-flex items-center gap-0.5 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
                              <GitBranch className="h-2.5 w-2.5" /> {tx("改道", "Reroute")}
                            </span>
                          )}
                        </div>
                        <div className="mt-0.5 max-w-[200px] truncate text-[10px] text-slate-500">
                          {activeHop?.channel_name || "-"}
                        </div>
                      </td>
                      <td className="py-3 font-mono">
                        <div className="font-semibold text-slate-800 dark:text-slate-200">{tr.ttft_ms}ms</div>
                        <div className="text-[10px] text-slate-400">GW {tr.gateway_ms}ms</div>
                      </td>
                      <td className="py-3 font-mono">
                        <div className="text-slate-800 dark:text-slate-200">{fmtK(tr.input_tokens)}</div>
                        <div className="text-[10px] text-emerald-600 dark:text-emerald-400">
                          {tx(`缓存 ${tr.cache_hit_pct}%`, `Cache ${tr.cache_hit_pct}%`)}
                        </div>
                      </td>
                      <td className="py-3 font-mono">
                        <div className="font-semibold text-slate-900 dark:text-white">
                          {formatMicroCredits(tr.billed_micro)}
                        </div>
                        <div className="text-[10px] text-emerald-600">
                          +{formatMicroCredits(tr.platform_margin_micro)}
                        </div>
                      </td>
                      <td className="py-3 pr-3 text-right">
                        <Badge dot tone={ob.tone}>{ob.label}</Badge>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {/* =====================================================================
          Modal 1: 脱敏请求结构（零明文合规审计）
         ===================================================================== */}
      <Modal
        open={payloadModalOpen && !!selectedTrace}
        onClose={() => setPayloadModalOpen(false)}
        title={tx("脱敏请求结构与合规审计（零正文留存）", "Redacted Request Structure (Zero-Plaintext)")}
        subtitle={selectedTrace ? `${selectedTrace.request_id} · ${selectedTrace.tenant_email}` : ""}
        size="lg"
      >
        {selectedTrace && (
          <div className="space-y-4 text-xs">
            <div className="flex items-start gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50/70 p-3 text-emerald-900 dark:border-emerald-900/60 dark:bg-emerald-950/30 dark:text-emerald-200">
              <Shield className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
              <div>
                <div className="font-bold">{tx("全站运营零明文隔离策略已生效", "Zero-Plaintext Operations Compliance Active")}</div>
                <p className="mt-0.5 opacity-90">
                  {tx(
                    "出于多租户隐私合规要求，运营后台仅采集请求路由元数据、分词结构占比、中间件执行轨迹与脱敏命中摘要，严禁存储或回显任何租户原始对话正文。",
                    "For multi-tenant privacy compliance, the Ops Console records routing metadata, token structure, middleware traces, and redaction counts without storing raw user prompts."
                  )}
                </p>
              </div>
            </div>

            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              <div className="rounded-xl border border-slate-200 bg-slate-50 p-3 dark:border-slate-800 dark:bg-slate-950">
                <div className="text-[10px] text-slate-400">{tx("接入协议 & 模型", "Protocol & Model")}</div>
                <div className="mt-1 font-mono font-bold">{selectedTrace.ingress_protocol}</div>
                <div className="font-mono text-[11px] text-indigo-600">{selectedTrace.model}</div>
              </div>
              <div className="rounded-xl border border-slate-200 bg-slate-50 p-3 dark:border-slate-800 dark:bg-slate-950">
                <div className="text-[10px] text-slate-400">{tx("隐私脱敏扫描", "Privacy Masking")}</div>
                <div className="mt-1 font-mono font-bold">
                  {tx(`命中 ${selectedTrace.masking_hits} 处`, `${selectedTrace.masking_hits} hits`)}
                </div>
                <div className="text-[11px] text-slate-500">
                  {selectedTrace.masking_summary || tx("未检出敏感凭据", "No secrets detected")}
                </div>
              </div>
              <div className="rounded-xl border border-slate-200 bg-slate-50 p-3 dark:border-slate-800 dark:bg-slate-950">
                <div className="text-[10px] text-slate-400">{tx("客户端指纹（脱敏）", "Client Fingerprint")}</div>
                <div className="mt-1 font-semibold">{selectedTrace.client_app}</div>
                <div className="font-mono text-[11px] text-slate-500">
                  {selectedTrace.client_ip_masked} · {selectedTrace.api_key_prefix}
                </div>
              </div>
            </div>

            <div>
              <div className="mb-1.5 font-semibold text-slate-700 dark:text-slate-200">
                {tx("已执行网关中间件管线", "Executed Gateway Middleware Pipeline")}
              </div>
              <div className="flex flex-wrap gap-1.5">
                {selectedTrace.middlewares_applied.map((m) => (
                  <Badge key={m} tone="indigo">{m}</Badge>
                ))}
              </div>
            </div>

            <pre className="max-h-60 overflow-auto rounded-xl bg-slate-950 p-3.5 font-mono text-[11px] leading-relaxed text-emerald-300">
{JSON.stringify(
  {
    request_id: selectedTrace.request_id,
    privacy_zero_plaintext: true,
    tenant: { email: selectedTrace.tenant_email, tier: selectedTrace.tenant_tier, ip: selectedTrace.client_ip_masked },
    routing: {
      requested_model: selectedTrace.model,
      resolved_model: selectedTrace.resolved_model,
      pool: selectedTrace.pool,
      rerouted: selectedTrace.rerouted,
      hops: selectedTrace.hops.map((h) => ({
        channel: h.channel_name,
        status: h.status_code,
        outcome: h.outcome,
        ttft_ms: h.ttft_ms,
      })),
    },
    tokens: {
      input: selectedTrace.input_tokens,
      output: selectedTrace.output_tokens,
      cache_read: selectedTrace.cache_read_tokens,
      cache_hit_pct: selectedTrace.cache_hit_pct,
    },
    prompt_body: "[REDACTED_BY_OWLAY_ZERO_PLAINTEXT_POLICY]",
  },
  null,
  2
)}
            </pre>
          </div>
        )}
      </Modal>

      {/* =====================================================================
          Modal 2: 用量、会员分组折扣与三方毛利结算明细
         ===================================================================== */}
      <Modal
        open={billingModalOpen && !!selectedTrace}
        onClose={() => setBillingModalOpen(false)}
        title={tx("本次请求用量、分组折率与毛利结算明细", "Request Billing, Tier Discount & Margin Breakdown")}
        subtitle={selectedTrace ? `${selectedTrace.request_id} · ${selectedTrace.tenant_email}` : ""}
        size="md"
      >
        {selectedTrace && (
          <div className="space-y-4 text-xs">
            <div className="grid grid-cols-2 gap-3">
              <div className="rounded-xl border border-slate-200 bg-slate-50 p-3 dark:border-slate-800 dark:bg-slate-950">
                <div className="text-[10px] text-slate-400">{tx("标准挂牌价", "List Price")}</div>
                <div className="mt-1 font-mono text-base font-bold text-slate-800 dark:text-slate-100">
                  {formatMicroCredits(selectedTrace.list_price_micro)}
                </div>
              </div>
              <div className="rounded-xl border border-indigo-200 bg-indigo-50/60 p-3 dark:border-indigo-800 dark:bg-indigo-950/30">
                <div className="text-[10px] text-indigo-600 dark:text-indigo-300">
                  {tx("会员分组折后实收", "Billed After Tier Discount")}
                </div>
                <div className="mt-1 flex items-baseline gap-2">
                  <span className="font-mono text-base font-bold text-indigo-700 dark:text-indigo-200">
                    {formatMicroCredits(selectedTrace.billed_micro)}
                  </span>
                  <Badge tone={tierBadgeStyle(selectedTrace.tenant_tier).tone}>
                    {selectedTrace.tier_discount_mult < 1
                      ? `${(selectedTrace.tier_discount_mult * 10).toFixed(1)} 折`
                      : tx("原价", "1.0x")}
                  </Badge>
                </div>
              </div>
            </div>

            <div className="space-y-2 rounded-xl border border-slate-200 p-3.5 dark:border-slate-800">
              <div className="flex items-center justify-between">
                <span className="text-slate-500">{tx("上游采购成本", "Upstream Cost")}</span>
                <span className="font-mono font-semibold">{formatMicroCredits(selectedTrace.upstream_cost_micro)}</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-500">{tx("P2P 共享节点分成", "P2P Sharer Payout")}</span>
                <span className="font-mono font-semibold text-violet-600">
                  {formatMicroCredits(selectedTrace.sharer_earning_micro)}
                </span>
              </div>
              <div className="flex items-center justify-between border-t border-slate-100 pt-2 dark:border-slate-800">
                <span className="font-bold text-slate-900 dark:text-white">{tx("平台净毛利", "Net Platform Margin")}</span>
                <span className="font-mono text-sm font-extrabold text-emerald-600">
                  +{formatMicroCredits(selectedTrace.platform_margin_micro)}
                </span>
              </div>
            </div>

            <div className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 text-[11px] text-slate-500 dark:bg-slate-950">
              <span>{tx("Token 核算", "Token Usage")}</span>
              <span className="font-mono">
                In {fmtK(selectedTrace.input_tokens)} · Cache {fmtK(selectedTrace.cache_read_tokens)} · Out {fmtK(selectedTrace.output_tokens)}
              </span>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
