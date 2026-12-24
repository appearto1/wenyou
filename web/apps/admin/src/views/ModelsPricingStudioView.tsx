import React, { useMemo, useState } from "react";
import {
  AlertTriangle,
  ArrowRight,
  Calculator,
  CheckCircle2,
  Cpu,
  DollarSign,
  Film,
  Image as ImageIcon,
  Layers,
  MessageSquare,
  Mic,
  Percent,
  Play,
  Plus,
  RefreshCw,
  Search,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Sparkles,
  TrendingUp,
  X,
} from "lucide-react";
import { apiRequest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import {
  AlertBanner,
  Badge,
  Button,
  Drawer,
  EmptyState,
  Input,
  Modal,
  Select,
  formatMicroCredits,
  formatTokens,
  type ModalModelItem,
} from "@mtsec/ui";
import type { ToastSetter } from "../types";

interface SimulatePricingRes {
  model_id: string;
  tier: string;
  period: string;
  member_discount: number;
  net_billed_micro: number;
  net_profit_micro: number;
  gross_margin_pct: number;
  worst_case_margin_ok: boolean;
  margin_guard_message: string;
  breakdown: {
    total_micro: number;
    input_micro: number;
    cache_write_micro: number;
    cache_read_micro: number;
    output_micro: number;
    tool_micro: number;
    media_micro: number;
    upstream_cost_micro: number;
    sharer_earning_micro: number;
    platform_fee_micro: number;
    period_label: string;
    long_context_applied: boolean;
  };
}

interface ReconcileRes {
  mode: string;
  updated_count: number;
  blocked_count: number;
  results: Array<{
    model_id: string;
    display_name: string;
    updated: boolean;
    audit_status: string;
    markup_ratio: number;
    margin_ok: boolean;
    message: string;
  }>;
  models: ModalModelItem[];
}

export function ModelsPricingStudioView({
  apiBase,
  adminToken,
  models,
  onModelsUpdated,
  onRefreshAll,
  onOpenPlayground,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  models: ModalModelItem[];
  onModelsUpdated: (next: ModalModelItem[]) => void;
  onRefreshAll: () => Promise<void>;
  onOpenPlayground: (modelId: string) => void;
  setToast: ToastSetter;
}) {
  const { locale, tx } = useI18n();
  const [catFilter, setCatFilter] = useState<"all" | "text" | "video" | "image" | "audio">("all");
  const [auditFilter, setAuditFilter] = useState<"all" | "drift" | "increased" | "consistent">("all");
  const [searchQ, setSearchQ] = useState("");
  const [selectedIds, setSelectedIds] = useState<string[]>([]);

  // Batch Markup State
  const [batchMarkup, setBatchMarkup] = useState(1.45);
  const [reconciling, setReconciling] = useState(false);

  // Per-Model Pricing & Margin Guard Drawer
  const [drawerModel, setDrawerModel] = useState<ModalModelItem | null>(null);
  const [drawerTier, setDrawerTier] = useState<"official" | "community">("official");
  const [inSell, setInSell] = useState(24);
  const [outSell, setOutSell] = useState(120);
  const [inCost, setInCost] = useState(15);
  const [outCost, setOutCost] = useState(75);
  const [cacheReadSell, setCacheReadSell] = useState(2.4);
  const [peakMult, setPeakMult] = useState(1.0);
  const [valleyMult, setValleyMult] = useState(0.85);
  const [longThreshold, setLongThreshold] = useState(200000);
  const [longMult, setLongMult] = useState(2.0);
  const [maxDiscountGuard, setMaxDiscountGuard] = useState(0.2);
  const [dealerRebateGuard, setDealerRebateGuard] = useState(0.0);
  const [savingPricing, setSavingPricing] = useState(false);

  // Live Micro-Credit & Margin Simulator Modal
  const [simOpen, setSimOpen] = useState(false);
  const [simModel, setSimModel] = useState("claude-sonnet-4-6");
  const [simTier, setSimTier] = useState<"official" | "community">("official");
  const [simPeriod, setSimPeriod] = useState<"peak" | "valley">("peak");
  const [simMemberDisc, setSimMemberDisc] = useState(0.8);
  const [simDealerRebate, setSimDealerRebate] = useState(0);
  const [simInputTok, setSimInputTok] = useState(120000);
  const [simCacheReadTok, setSimCacheReadTok] = useState(80000);
  const [simCacheWriteTok, setSimCacheWriteTok] = useState(10000);
  const [simOutputTok, setSimOutputTok] = useState(6000);
  const [simLoading, setSimLoading] = useState(false);
  const [simRes, setSimRes] = useState<SimulatePricingRes | null>(null);

  // Create Custom Model Modal
  const [createOpen, setCreateOpen] = useState(false);
  const [newId, setNewId] = useState("");
  const [newName, setNewName] = useState("");
  const [newOwner, setNewOwner] = useState("anthropic");
  const [newCat, setNewCat] = useState<"text" | "video" | "image" | "audio">("text");
  const [newCtx, setNewCtx] = useState(200000);
  const [newMarkup, setNewMarkup] = useState(1.4);
  const [newThink, setNewThink] = useState(true);
  const [newCache, setNewCache] = useState(true);
  const [newVision, setNewVision] = useState(true);
  const [newTools, setNewTools] = useState(true);

  const stats = useMemo(() => {
    const byCat: Record<string, number> = { text: 0, video: 0, image: 0, audio: 0 };
    let driftCount = 0;
    let increasedCount = 0;
    let markupSum = 0;
    let markupCnt = 0;
    for (const m of models) {
      const c = m.category || "text";
      byCat[c] = (byCat[c] || 0) + 1;
      if (m.audit_status === "increased") {
        increasedCount++;
        driftCount++;
      } else if (m.audit_status === "changed" || m.audit_status === "new_tier") {
        driftCount++;
      }
      if (m.markup_ratio && m.markup_ratio > 0) {
        markupSum += m.markup_ratio;
        markupCnt++;
      }
    }
    return {
      byCat,
      driftCount,
      increasedCount,
      avgMarkup: markupCnt > 0 ? (markupSum / markupCnt).toFixed(2) : "1.35",
    };
  }, [models]);

  const filteredModels = useMemo(() => {
    const statusWeight = (s?: string) => {
      if (s === "increased") return 0;
      if (s === "changed") return 1;
      if (s === "new_tier") return 2;
      return 3;
    };
    return models
      .filter((m) => {
        if (catFilter !== "all" && m.category !== catFilter) return false;
        if (auditFilter === "increased" && m.audit_status !== "increased") return false;
        if (auditFilter === "drift" && m.audit_status === "consistent") return false;
        if (auditFilter === "consistent" && m.audit_status !== "consistent") return false;
        if (searchQ.trim()) {
          const q = searchQ.trim().toLowerCase();
          const hit =
            m.id.toLowerCase().includes(q) ||
            m.display_name.toLowerCase().includes(q) ||
            (m.owned_by || "").toLowerCase().includes(q) ||
            (m.billing_tiers || []).some((t) => t.spec.toLowerCase().includes(q));
          if (!hit) return false;
        }
        return true;
      })
      .sort((a, b) => {
        const wa = statusWeight(a.audit_status);
        const wb = statusWeight(b.audit_status);
        if (wa !== wb) return wa - wb;
        const ta = (a.billing_tiers || []).length;
        const tb = (b.billing_tiers || []).length;
        if (ta !== tb) return tb - ta;
        return a.id.localeCompare(b.id);
      });
  }, [models, catFilter, auditFilter, searchQ]);

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds]);

  function openPricingDrawer(m: ModalModelItem, tier: "official" | "community" = "official") {
    setDrawerModel(m);
    setDrawerTier(tier);
    const off = m.pricing_official;
    const com = m.pricing_community;
    if (tier === "community" && com) {
      setInSell(Number(((com.input_micro_per_m || 10_000_000) / 1_000_000).toFixed(2)));
      setOutSell(Number(((com.output_micro_per_m || 40_000_000) / 1_000_000).toFixed(2)));
      setInCost(0);
      setOutCost(0);
      setCacheReadSell(Number(((com.cache_read_micro_per_m || 1_000_000) / 1_000_000).toFixed(2)));
      setPeakMult(com.peak_multiplier || 1.0);
      setValleyMult(com.valley_multiplier || 0.8);
      setLongThreshold(0);
      setLongMult(1.0);
    } else if (off) {
      setInSell(Number(((off.input_micro_per_m || 20_000_000) / 1_000_000).toFixed(2)));
      setOutSell(Number(((off.output_micro_per_m || 80_000_000) / 1_000_000).toFixed(2)));
      setInCost(Number(((off.upstream_cost_input_micro || 12_000_000) / 1_000_000).toFixed(2)));
      setOutCost(Number(((off.upstream_cost_out_micro || 50_000_000) / 1_000_000).toFixed(2)));
      setCacheReadSell(Number(((off.cache_read_micro_per_m || 2_000_000) / 1_000_000).toFixed(2)));
      setPeakMult(off.peak_multiplier || 1.0);
      setValleyMult(off.valley_multiplier || 0.85);
      setLongThreshold(off.long_context_threshold || 200000);
      setLongMult(off.long_context_multiplier || 2.0);
    } else {
      const ratio = m.markup_ratio || 1.35;
      setInCost(10);
      setOutCost(30);
      setInSell(Number((10 * ratio).toFixed(2)));
      setOutSell(Number((30 * ratio).toFixed(2)));
      setCacheReadSell(Number((1 * ratio).toFixed(2)));
      setPeakMult(1.0);
      setValleyMult(0.85);
      setLongThreshold(200000);
      setLongMult(2.0);
    }
  }

  // Real-time client-side Margin Guard preview (mirrors plugins/pricing/calculator.go ValidateMargin)
  const drawerMarginCheck = useMemo(() => {
    const netFactor = (valleyMult > 0 ? valleyMult : 1) * (1 - maxDiscountGuard) * (1 - dealerRebateGuard);
    const worstIn = inSell * netFactor;
    const worstOut = outSell * netFactor;
    const inOk = drawerTier === "community" || inCost <= 0 || worstIn >= inCost;
    const outOk = drawerTier === "community" || outCost <= 0 || worstOut >= outCost;
    const minMarginIn = inCost > 0 && worstIn > 0 ? ((worstIn - inCost) / worstIn) * 100 : 100;
    const minMarginOut = outCost > 0 && worstOut > 0 ? ((worstOut - outCost) / worstOut) * 100 : 100;
    const worstMargin = Math.min(minMarginIn, minMarginOut);
    return {
      ok: inOk && outOk,
      inOk,
      outOk,
      worstIn,
      worstOut,
      worstMargin: Number(worstMargin.toFixed(1)),
      effectiveFactor: Number((netFactor * 100).toFixed(1)),
    };
  }, [drawerTier, inSell, outSell, inCost, outCost, valleyMult, maxDiscountGuard, dealerRebateGuard]);

  async function saveDrawerPricing() {
    if (!drawerModel) return;
    setSavingPricing(true);
    try {
      await apiRequest(apiBase, "/api/v1/admin/pricing", {
        method: "PUT",
        adminToken,
        body: {
          rule: {
            model_id: drawerModel.id,
            tier: drawerTier,
            input_micro_per_m: Math.round(inSell * 1_000_000),
            output_micro_per_m: Math.round(outSell * 1_000_000),
            cache_read_micro_per_m: Math.round(cacheReadSell * 1_000_000),
            upstream_cost_input_micro: drawerTier === "official" ? Math.round(inCost * 1_000_000) : 0,
            upstream_cost_out_micro: drawerTier === "official" ? Math.round(outCost * 1_000_000) : 0,
            peak_multiplier: peakMult,
            valley_multiplier: valleyMult,
            long_context_threshold: longThreshold,
            long_context_multiplier: longMult,
          },
          max_discount_rate: maxDiscountGuard,
          max_dealer_rebate_rate: dealerRebateGuard,
        },
      });
      setToast({
        tone: "success",
        text: tx(
          `模型「${drawerModel.display_name}」${drawerTier === "official" ? "官稳池" : "共享池"}定价已通过 Margin Guard 并加密落盘！`,
          `Pricing for ${drawerModel.display_name} passed Margin Guard & saved!`
        ),
      });
      setDrawerModel(null);
      await onRefreshAll();
    } catch (err) {
      setToast({
        tone: "danger",
        text: err instanceof Error ? err.message : tx("Margin Guard 拦截了倒挂定价", "Blocked by Margin Guard"),
      });
    } finally {
      setSavingPricing(false);
    }
  }

  async function runReconcile(ids: string[], mode: "sync_supplier" | "apply_markup", markupRatio?: number) {
    setReconciling(true);
    try {
      const res = await apiRequest<ReconcileRes>(apiBase, "/api/v1/admin/models/reconcile", {
        method: "POST",
        adminToken,
        body: {
          model_ids: ids,
          mode,
          markup_ratio: markupRatio || 0,
          max_discount_rate: 0.2,
        },
      });
      if (res.models) onModelsUpdated(res.models);
      if (res.blocked_count > 0) {
        const firstBlocked = res.results.find((r) => !r.margin_ok);
        setToast({
          tone: "warning",
          text: tx(
            `已更新 ${res.updated_count} 个模型，${res.blocked_count} 个被 Margin Guard 防倒挂拦截（${firstBlocked?.message || ""}）`,
            `Updated ${res.updated_count}, blocked ${res.blocked_count} by Margin Guard`
          ),
        });
      } else {
        setToast({
          tone: "success",
          text:
            mode === "sync_supplier"
              ? tx(`已完成 ${res.updated_count} 个模型的供应商成本同步核对！`, `Reconciled ${res.updated_count} models with supplier cost!`)
              : tx(`已批量调整 ${res.updated_count} 个模型加价至 ${markupRatio}× 并通过毛利校验！`, `Updated ${res.updated_count} models to ${markupRatio}× markup!`),
        });
      }
      setSelectedIds([]);
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("批量核价失败", "Reconcile failed") });
    } finally {
      setReconciling(false);
    }
  }

  async function runPricingSimulator(overrideModel?: string) {
    setSimLoading(true);
    try {
      const res = await apiRequest<SimulatePricingRes>(apiBase, "/api/v1/admin/pricing/simulate", {
        method: "POST",
        adminToken,
        body: {
          model_id: overrideModel || simModel,
          tier: simTier,
          period: simPeriod,
          input_tokens: simInputTok,
          cache_creation_5m_tokens: simCacheWriteTok,
          cache_read_tokens: simCacheReadTok,
          output_tokens: simOutputTok,
          member_discount: simMemberDisc,
          dealer_rebate_rate: simDealerRebate,
        },
      });
      setSimRes(res);
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("试算失败", "Simulation failed") });
    } finally {
      setSimLoading(false);
    }
  }

  async function createCustomModel() {
    if (!newId.trim()) {
      setToast({ tone: "warning", text: tx("请输入模型 ID（如 claude-opus-4-6）", "Model ID required") });
      return;
    }
    try {
      const res = await apiRequest<{ models: ModalModelItem[] }>(apiBase, "/api/v1/admin/models", {
        method: "POST",
        adminToken,
        body: {
          id: newId.trim(),
          display_name: newName.trim() || newId.trim(),
          owned_by: newOwner.trim() || "custom",
          category: newCat,
          markup_ratio: newMarkup,
          context_window: newCat === "text" ? newCtx : 0,
          supports_thinking: newThink,
          supports_cache: newCache,
          supports_vision: newVision,
          supports_tools: newTools,
        },
      });
      if (res.models) onModelsUpdated(res.models);
      setCreateOpen(false);
      setNewId("");
      setNewName("");
      setToast({ tone: "success", text: tx("自定义模型已上架至模型广场与核价清单！", "Custom model published!") });
      await onRefreshAll();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("创建失败", "Failed") });
    }
  }

  const catBadgeMeta = (cat: string) => {
    if (cat === "video") return { label: tx("视频", "Video"), tone: "violet" as const, icon: <Film className="h-3 w-3" /> };
    if (cat === "image") return { label: tx("图像", "Image"), tone: "amber" as const, icon: <ImageIcon className="h-3 w-3" /> };
    if (cat === "audio") return { label: tx("音频", "Audio"), tone: "sky" as const, icon: <Mic className="h-3 w-3" /> };
    return { label: tx("文本", "Text"), tone: "indigo" as const, icon: <Cpu className="h-3 w-3" /> };
  };

  const auditConclusion = (status?: string) => {
    if (status === "increased")
      return (
        <span className="inline-flex items-center gap-1.5 rounded-full border border-rose-200 bg-rose-50 px-2.5 py-1 text-[11px] font-bold text-rose-700 dark:border-rose-800/70 dark:bg-rose-950/60 dark:text-rose-300">
          <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-rose-500" />
          {tx("成本上涨预警", "Cost Up")}
        </span>
      );
    if (status === "changed")
      return (
        <span className="inline-flex items-center gap-1.5 rounded-full border border-amber-200 bg-amber-50 px-2.5 py-1 text-[11px] font-bold text-amber-700 dark:border-amber-800/70 dark:bg-amber-950/60 dark:text-amber-300">
          <span className="h-1.5 w-1.5 rounded-full bg-amber-500" />
          {tx("成本变动", "Changed")}
        </span>
      );
    if (status === "new_tier")
      return (
        <span className="inline-flex items-center gap-1.5 rounded-full border border-sky-200 bg-sky-50 px-2.5 py-1 text-[11px] font-bold text-sky-700 dark:border-sky-800/70 dark:bg-sky-950/60 dark:text-sky-300">
          {tx("新增档位", "New Tier")}
        </span>
      );
    return (
      <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-[11px] font-semibold text-emerald-700 dark:border-emerald-800/70 dark:bg-emerald-950/60 dark:text-emerald-300">
        <CheckCircle2 className="h-3 w-3" />
        {tx("核对一致", "Matched")}
      </span>
    );
  };

  const tierRowStyle = (tone: string) => {
    if (tone === "rose") return "border-rose-200/90 bg-rose-50/55 dark:border-rose-900/60 dark:bg-rose-950/25";
    if (tone === "amber") return "border-amber-200/90 bg-amber-50/55 dark:border-amber-900/60 dark:bg-amber-950/25";
    if (tone === "emerald") return "border-emerald-200/80 bg-emerald-50/45 dark:border-emerald-900/60 dark:bg-emerald-950/20";
    if (tone === "violet") return "border-violet-200/80 bg-violet-50/45 dark:border-violet-900/60 dark:bg-violet-950/20";
    return "border-slate-200/75 bg-slate-50/75 dark:border-slate-800 dark:bg-slate-950/60";
  };

  const diffPillStyle = (tone: string) => {
    if (tone === "rose") return "bg-rose-100 text-rose-700 ring-1 ring-rose-200/80 dark:bg-rose-950 dark:text-rose-300 dark:ring-rose-800/60";
    if (tone === "emerald") return "bg-emerald-100 text-emerald-700 ring-1 ring-emerald-200/80 dark:bg-emerald-950 dark:text-emerald-300 dark:ring-emerald-800/60";
    if (tone === "violet") return "bg-violet-100 text-violet-700 ring-1 ring-violet-200/80 dark:bg-violet-950 dark:text-violet-300 dark:ring-violet-800/60";
    if (tone === "amber") return "bg-amber-100 text-amber-700 ring-1 ring-amber-200/80 dark:bg-amber-950 dark:text-amber-300 dark:ring-amber-800/60";
    return "bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-400";
  };

  return (
    <div className="space-y-5">
      {/* 1. 顶部经营核价仪表盘条 */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div className="relative overflow-hidden rounded-2xl border border-slate-200/90 bg-white p-5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-start justify-between">
            <div>
              <div className="text-xs font-medium text-slate-500">{tx("全站上架多模态模型", "Published Multimodal Models")}</div>
              <div className="mt-2 font-mono text-2xl font-extrabold text-slate-900 dark:text-white">{models.length}</div>
            </div>
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600 dark:bg-indigo-500/15 dark:text-indigo-300">
              <Layers className="h-4.5 w-4.5" />
            </div>
          </div>
          <div className="mt-3 flex flex-wrap gap-1.5 text-[11px] font-medium text-slate-500">
            <span className="rounded-md bg-slate-100 px-1.5 py-0.5 dark:bg-slate-800">{tx("文本", "Text")} {stats.byCat.text || 0}</span>
            <span className="rounded-md bg-violet-50 px-1.5 py-0.5 text-violet-700 dark:bg-violet-950/60 dark:text-violet-300">{tx("视频", "Video")} {stats.byCat.video || 0}</span>
            <span className="rounded-md bg-amber-50 px-1.5 py-0.5 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300">{tx("图像", "Image")} {stats.byCat.image || 0}</span>
            <span className="rounded-md bg-sky-50 px-1.5 py-0.5 text-sky-700 dark:bg-sky-950/60 dark:text-sky-300">{tx("音频", "Audio")} {stats.byCat.audio || 0}</span>
          </div>
        </div>

        <button
          type="button"
          onClick={() => setAuditFilter((prev) => (prev === "drift" ? "all" : "drift"))}
          className={`relative cursor-pointer overflow-hidden rounded-2xl border p-5 text-left shadow-2xs transition ${
            stats.driftCount > 0
              ? "border-rose-200/90 bg-gradient-to-br from-white to-rose-50/40 hover:border-rose-300 dark:border-rose-900/60 dark:from-[#0E1118] dark:to-rose-950/20"
              : "border-emerald-200/80 bg-white hover:border-emerald-300 dark:border-emerald-900/50 dark:bg-[#0E1118]"
          }`}
        >
          <div className="flex items-start justify-between">
            <div>
              <div className="text-xs font-medium text-slate-500">{tx("供应商成本变动预警", "Supplier Cost Drift Alerts")}</div>
              <div className={`mt-2 font-mono text-2xl font-extrabold ${stats.driftCount > 0 ? "text-rose-600 dark:text-rose-400" : "text-emerald-600 dark:text-emerald-400"}`}>
                {stats.driftCount}
              </div>
            </div>
            <div className={`flex h-9 w-9 items-center justify-center rounded-xl ${stats.driftCount > 0 ? "bg-rose-100 text-rose-600 dark:bg-rose-500/20 dark:text-rose-300" : "bg-emerald-50 text-emerald-600 dark:bg-emerald-500/15 dark:text-emerald-300"}`}>
              {stats.driftCount > 0 ? <AlertTriangle className="h-4.5 w-4.5" /> : <CheckCircle2 className="h-4.5 w-4.5" />}
            </div>
          </div>
          <div className="mt-3 text-[11px] font-medium text-slate-500">
            {stats.driftCount > 0
              ? tx(`含 ${stats.increasedCount} 项成本上涨 · 点击筛选并一键同步`, `${stats.increasedCount} cost increases · Click to filter`)
              : tx("全站模型档位成本与上游供应商 100% 一致", "All model tiers reconciled with suppliers")}
          </div>
        </button>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-start justify-between">
            <div>
              <div className="text-xs font-medium text-slate-500">{tx("全站平均加价倍率", "Avg Retail Markup")}</div>
              <div className="mt-2 font-mono text-2xl font-extrabold text-slate-900 dark:text-white">{stats.avgMarkup}×</div>
            </div>
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-50 text-emerald-600 dark:bg-emerald-500/15 dark:text-emerald-300">
              <ShieldCheck className="h-4.5 w-4.5" />
            </div>
          </div>
          <div className="mt-3 flex items-center gap-1.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">
            <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
            {tx("Margin Guard 防倒挂硬锁生效中", "Margin Guard Anti-Inversion Active")}
          </div>
        </div>

        <button
          type="button"
          onClick={() => {
            setSimOpen(true);
            void runPricingSimulator(simModel);
          }}
          className="group cursor-pointer rounded-2xl border border-indigo-200/80 bg-gradient-to-br from-indigo-600 via-violet-600 to-purple-600 p-5 text-left text-white shadow-sm transition hover:brightness-105"
        >
          <div className="flex items-start justify-between">
            <div>
              <div className="text-xs font-medium text-indigo-100">{tx("微积分与防倒挂压测引擎", "Micro-Credit & Margin Simulator")}</div>
              <div className="mt-2 text-base font-bold">{tx("打开毛利试算模拟器", "Launch Margin Simulator")}</div>
            </div>
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-white/15 backdrop-blur-xs transition group-hover:scale-105">
              <Calculator className="h-4.5 w-4.5 text-white" />
            </div>
          </div>
          <div className="mt-3 flex items-center gap-1 text-[11px] font-medium whitespace-nowrap text-indigo-100">
            {tx("峰谷 × SVIP折扣 × 缓存 × >200K 阶梯", "Peak/Valley × SVIP × Cache × >200K")}
            <ArrowRight className="h-3 w-3 shrink-0 transition group-hover:translate-x-0.5" />
          </div>
        </button>
      </div>

      {/* 2. 多模态筛选栏 + 状态切换 + 工具条 */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200/90 bg-white px-4 py-3 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
        <div className="flex flex-wrap items-center gap-2">
          {/* 模态分段器 */}
          <div className="inline-flex flex-wrap items-center gap-1 rounded-xl bg-slate-100/90 p-1 dark:bg-slate-900">
            {(
              [
                ["all", tx("全部模态", "All"), models.length],
                ["text", tx("文本与代码", "Text"), stats.byCat.text || 0],
                ["video", tx("视频生成", "Video"), stats.byCat.video || 0],
                ["image", tx("图像生成", "Image"), stats.byCat.image || 0],
                ["audio", tx("音频语音", "Audio"), stats.byCat.audio || 0],
              ] as const
            ).map(([cat, lbl, cnt]) => (
              <button
                key={cat}
                type="button"
                onClick={() => setCatFilter(cat)}
                className={`inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                  catFilter === cat
                    ? "bg-indigo-600 !text-white shadow-xs"
                    : "text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white"
                }`}
              >
                {lbl}
                <span className={`rounded px-1 font-mono text-[10px] ${catFilter === cat ? "bg-white/20 text-white" : "bg-slate-200/80 text-slate-500 dark:bg-slate-800"}`}>
                  {cnt}
                </span>
              </button>
            ))}
          </div>

          {/* 核对状态微筛选 */}
          <div className="inline-flex items-center gap-1">
            {(
              [
                ["all", tx("全部结论", "All Audit")],
                ["drift", tx(`待核对 (${stats.driftCount})`, `Drift (${stats.driftCount})`)],
                ["increased", tx("成本上涨", "Cost Up")],
                ["consistent", tx("已一致", "Matched")],
              ] as const
            ).map(([st, lbl]) => (
              <button
                key={st}
                type="button"
                onClick={() => setAuditFilter(st)}
                className={`cursor-pointer rounded-full border px-2.5 py-1 text-[11px] font-semibold transition ${
                  auditFilter === st
                    ? "border-indigo-300 bg-indigo-50 text-indigo-700 dark:border-indigo-500/40 dark:bg-indigo-500/15 dark:text-indigo-200"
                    : "border-transparent bg-slate-50 text-slate-500 hover:bg-slate-100 dark:bg-slate-900 dark:text-slate-400"
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="relative w-56">
            <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
            <input
              value={searchQ}
              onChange={(e) => setSearchQ(e.target.value)}
              placeholder={tx("搜索模型 ID / 厂商 / 规格...", "Search models, tiers...")}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-950"
            />
          </div>
          {stats.driftCount > 0 && (
            <Button
              size="sm"
              variant="secondary"
              disabled={reconciling}
              onClick={() => {
                const drifted = models.filter((m) => m.audit_status !== "consistent").map((m) => m.id);
                void runReconcile(drifted, "sync_supplier");
              }}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${reconciling ? "animate-spin" : ""}`} />
              {tx("一键同步变动成本", "Sync All Drifted")}
            </Button>
          )}
          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="h-3.5 w-3.5" /> {tx("上架模型", "Add Model")}
          </Button>
        </div>
      </div>

      {/* 3. 选中模型批量核价悬浮操作条 */}
      {selectedIds.length > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-indigo-200 bg-gradient-to-r from-indigo-50 via-violet-50/80 to-white px-5 py-3 shadow-sm dark:border-indigo-500/30 dark:from-indigo-950/60 dark:via-violet-950/40 dark:to-[#0E1118]">
          <div className="flex items-center gap-2.5 text-xs font-semibold text-indigo-900 dark:text-indigo-200">
            <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-indigo-600 font-mono text-white">
              {selectedIds.length}
            </span>
            <span>{tx(`已勾选 ${selectedIds.length} 个模型进行批量核价治理`, `${selectedIds.length} models selected for batch pricing`)}</span>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="secondary"
              disabled={reconciling}
              onClick={() => void runReconcile(selectedIds, "sync_supplier")}
            >
              <RefreshCw className="h-3.5 w-3.5" /> {tx("同步供应商新价", "Sync Supplier Cost")}
            </Button>

            <div className="flex items-center gap-1.5 rounded-xl border border-indigo-200/80 bg-white px-2.5 py-1 dark:border-indigo-500/30 dark:bg-slate-900">
              <span className="text-[11px] font-medium text-slate-500">{tx("批量倍率", "Markup")}</span>
              {[1.3, 1.5, 1.8].map((r) => (
                <button
                  key={r}
                  type="button"
                  onClick={() => setBatchMarkup(r)}
                  className={`cursor-pointer rounded-md px-1.5 py-0.5 font-mono text-[11px] font-semibold transition ${
                    batchMarkup === r ? "bg-indigo-600 text-white" : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                  }`}
                >
                  {r}×
                </button>
              ))}
              <input
                type="number"
                step="0.05"
                min="1.0"
                max="5.0"
                value={batchMarkup}
                onChange={(e) => setBatchMarkup(Number(e.target.value))}
                className="w-14 rounded-md border border-slate-200 px-1.5 py-0.5 text-center font-mono text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
              />
              <Button
                size="sm"
                disabled={reconciling}
                onClick={() => void runReconcile(selectedIds, "apply_markup", batchMarkup)}
              >
                <Percent className="h-3 w-3" /> {tx("应用倍率", "Apply")}
              </Button>
            </div>

            <button
              type="button"
              onClick={() => setSelectedIds([])}
              className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg text-slate-400 hover:bg-slate-200/70 hover:text-slate-700 dark:hover:bg-slate-800"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>
      )}

      {/* 4. 旗舰堆叠式多模态模型档位核价清单 */}
      {filteredModels.length === 0 ? (
        <EmptyState
          title={tx("未找到匹配条件的模型", "No models match your filters")}
          description={tx("可切换模态标签、清空搜索词，或点击右上角「上架模型」新增。", "Clear filters or add a custom model.")}
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs dark:border-slate-800 dark:bg-[#0E1118]">
          {/* 表头 */}
          <div className="hidden grid-cols-12 items-center gap-3 border-b border-slate-200/80 bg-slate-50/90 px-5 py-3 text-[11px] font-bold tracking-wide text-slate-500 uppercase lg:grid dark:border-slate-800 dark:bg-slate-950/70">
            <div className="col-span-4 flex items-center gap-3">
              <input
                type="checkbox"
                checked={filteredModels.length > 0 && filteredModels.every((m) => selectedSet.has(m.id))}
                onChange={() => {
                  if (filteredModels.every((m) => selectedSet.has(m.id))) {
                    setSelectedIds([]);
                  } else {
                    setSelectedIds(filteredModels.map((m) => m.id));
                  }
                }}
                className="h-4 w-4 cursor-pointer rounded border-slate-300 accent-indigo-600"
              />
              <span>{tx("模型规格与能力矩阵", "Model & Capabilities")}</span>
            </div>
            <div className="col-span-2">{tx("核对结论 / 操作", "Audit & Actions")}</div>
            <div className="col-span-6">{tx("多档位成本核对（当前成本 → 供应商价 · 公开零售） / 变动预警", "Stacked Tier Cost Reconciliation (Current → Supplier · Retail) / Delta")}</div>
          </div>

          <div className="divide-y divide-slate-200/80 dark:divide-slate-800/80">
            {filteredModels.map((m) => {
              const cat = catBadgeMeta(m.category);
              const checked = selectedSet.has(m.id);
              const isDrifted = m.audit_status === "increased" || m.audit_status === "changed" || m.audit_status === "new_tier";
              return (
                <div
                  key={m.id}
                  className={`grid grid-cols-1 gap-4 px-5 py-4 transition lg:grid-cols-12 lg:items-center ${
                    checked
                      ? "bg-indigo-50/40 dark:bg-indigo-950/20"
                      : "hover:bg-slate-50/70 dark:hover:bg-white/[0.02]"
                  }`}
                >
                  {/* 左列：勾选 + 模型头 + 能力芯片 */}
                  <div className="flex items-start gap-3 lg:col-span-4">
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() =>
                        setSelectedIds((prev) => (prev.includes(m.id) ? prev.filter((x) => x !== m.id) : [...prev, m.id]))
                      }
                      className="mt-1 h-4 w-4 cursor-pointer rounded border-slate-300 accent-indigo-600"
                    />
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-bold tracking-tight text-slate-900 dark:text-white">
                          {m.display_name}
                        </span>
                        <Badge tone={cat.tone}>
                          {cat.icon} {cat.label}
                        </Badge>
                      </div>
                      <div className="flex flex-wrap items-center gap-1.5 font-mono text-[11px] text-slate-500 dark:text-slate-400">
                        <span className="font-semibold text-slate-700 dark:text-slate-300">{m.id}</span>
                        <span>·</span>
                        <span>{m.owned_by}</span>
                        {m.markup_ratio ? (
                          <>
                            <span>·</span>
                            <span className="rounded bg-indigo-50 px-1.5 py-0.5 font-semibold text-indigo-700 dark:bg-indigo-500/15 dark:text-indigo-300">
                              {tx("加价", "Markup")} {m.markup_ratio}×
                            </span>
                          </>
                        ) : null}
                      </div>
                      <div className="flex flex-wrap items-center gap-1 pt-0.5">
                        {m.context_window ? (
                          <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                            {formatTokens(m.context_window)} ctx
                          </span>
                        ) : null}
                        {m.supports_thinking && (
                          <span className="rounded-md bg-violet-50 px-1.5 py-0.5 text-[10px] font-semibold text-violet-700 dark:bg-violet-500/15 dark:text-violet-300">
                            {tx("思考签名", "Thinking")}
                          </span>
                        )}
                        {m.supports_cache && (
                          <span className="rounded-md bg-emerald-50 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
                            {tx("Prompt 缓存", "Cache")}
                          </span>
                        )}
                        {m.supports_vision && (
                          <span className="rounded-md bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold text-amber-700 dark:bg-amber-500/15 dark:text-amber-300">
                            {tx("视觉", "Vision")}
                          </span>
                        )}
                        {m.supports_tools && (
                          <span className="rounded-md bg-sky-50 px-1.5 py-0.5 text-[10px] font-semibold text-sky-700 dark:bg-sky-500/15 dark:text-sky-300">
                            {tx("工具调用", "Tools")}
                          </span>
                        )}
                      </div>
                    </div>
                  </div>

                  {/* 中列：核对结论 + 快捷调优动作 */}
                  <div className="flex flex-wrap items-center gap-2 lg:col-span-2 lg:flex-col lg:items-start">
                    {auditConclusion(m.audit_status)}
                    <div className="flex flex-wrap items-center gap-1.5 pt-1">
                      <button
                        type="button"
                        onClick={() => openPricingDrawer(m, "official")}
                        className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 shadow-2xs transition hover:border-indigo-300 hover:text-indigo-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:border-indigo-500"
                      >
                        <Sliders className="h-3 w-3" /> {tx("核价调优", "Tune")}
                      </button>
                      {isDrifted && (
                        <button
                          type="button"
                          onClick={() => void runReconcile([m.id], "sync_supplier")}
                          className="inline-flex cursor-pointer items-center gap-1 rounded-lg bg-rose-600 px-2.5 py-1 text-[11px] font-semibold text-white shadow-2xs transition hover:bg-rose-500"
                        >
                          <RefreshCw className="h-3 w-3" /> {tx("同步", "Sync")}
                        </button>
                      )}
                      {m.category === "text" && (
                        <button
                          type="button"
                          onClick={() => onOpenPlayground(m.id)}
                          title={tx("在智算对话实测台试聊", "Test in Live Playground")}
                          className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-transparent bg-slate-100 px-2 py-1 text-[11px] font-semibold text-slate-600 transition hover:bg-indigo-50 hover:text-indigo-600 dark:bg-slate-800 dark:text-slate-300"
                        >
                          <MessageSquare className="h-3 w-3" />
                        </button>
                      )}
                    </div>
                  </div>

                  {/* 右列：堆叠式多档位成本核对胶囊 */}
                  <div className="space-y-1.5 lg:col-span-6">
                    {(m.billing_tiers || []).map((t, idx) => (
                      <div
                        key={`${m.id}-${idx}`}
                        className={`grid grid-cols-12 items-center gap-2 rounded-xl border px-3 py-2 text-xs transition ${tierRowStyle(t.diff_tone)}`}
                      >
                        <div className="col-span-4 flex items-center gap-1.5 truncate">
                          <span className="shrink-0 rounded-md bg-white/90 px-1.5 py-0.5 text-[10.5px] font-semibold text-slate-700 ring-1 ring-slate-200/80 dark:bg-slate-900 dark:text-slate-300 dark:ring-slate-700">
                            {locale === "zh" ? t.unit : t.unit_en || t.unit}
                          </span>
                          <span className="truncate font-medium text-slate-800 dark:text-slate-200" title={t.spec}>
                            {t.spec}
                          </span>
                        </div>
                        <div className="col-span-5 font-mono text-[11.5px] text-slate-700 dark:text-slate-200">
                          <div className="truncate">
                            <span className="text-slate-400">{t.current_price}</span>
                            <span className="mx-1 text-slate-400">→</span>
                            <strong className="text-slate-900 dark:text-white">{t.supplier_price}</strong>
                          </div>
                          {t.retail_price && (
                            <div className="truncate text-[10.5px] text-indigo-600 dark:text-indigo-400">
                              {tx("零售", "Retail")}: {t.retail_price}
                            </div>
                          )}
                        </div>
                        <div className="col-span-3 flex justify-end">
                          <span className={`rounded-full px-2.5 py-0.5 font-mono text-[10.5px] font-bold whitespace-nowrap ${diffPillStyle(t.diff_tone)}`}>
                            {t.diff_label}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* 5. 右侧滑出抽屉：单模型精算核价与 Margin Guard 防倒挂调优 */}
      <Drawer
        open={Boolean(drawerModel)}
        onClose={() => setDrawerModel(null)}
        title={drawerModel ? `${drawerModel.display_name} · ${tx("精算核价与毛利守护", "Pricing & Margin Guard")}` : ""}
        subtitle={drawerModel ? `${drawerModel.id} · ${tx("实时压力测试谷时 × 最高折扣 × 渠道返佣，杜绝亏损倒挂", "Real-time stress-test under Valley × Max Discount × Rebate")}` : ""}
      >
        {drawerModel && (
          <div className="space-y-5">
            {/* 线路池切换 */}
            <div className="inline-flex w-full rounded-xl border border-slate-200 bg-slate-50 p-1 dark:border-slate-800 dark:bg-slate-950">
              {(["official", "community"] as const).map((tier) => (
                <button
                  key={tier}
                  type="button"
                  onClick={() => openPricingDrawer(drawerModel, tier)}
                  className={`flex-1 cursor-pointer rounded-lg py-2 text-xs font-bold transition ${
                    drawerTier === tier
                      ? "bg-indigo-600 !text-white shadow-xs"
                      : "text-slate-600 hover:text-slate-900 dark:text-slate-400"
                  }`}
                >
                  {tier === "official" ? tx("官稳高可用池定价", "Official Pool Pricing") : tx("社区 P2P 共享池定价", "Community P2P Pricing")}
                </button>
              ))}
            </div>

            {/* 实时 Margin Guard 压测仪表 */}
            <div
              className={`rounded-2xl border p-4 ${
                drawerMarginCheck.ok
                  ? "border-emerald-200 bg-emerald-50/70 dark:border-emerald-800/70 dark:bg-emerald-950/30"
                  : "border-rose-300 bg-rose-50/80 dark:border-rose-800 dark:bg-rose-950/40"
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <span className={`flex items-center gap-1.5 text-xs font-bold ${drawerMarginCheck.ok ? "text-emerald-800 dark:text-emerald-200" : "text-rose-700 dark:text-rose-200"}`}>
                  {drawerMarginCheck.ok ? <ShieldCheck className="h-4 w-4" /> : <ShieldAlert className="h-4 w-4" />}
                  {drawerMarginCheck.ok
                    ? tx("Margin Guard 压测通过 · 绝对不倒挂", "Margin Guard SAFE · Positive Worst-Case Margin")
                    : tx("触发价格倒挂！后端将返回 HTTP 422 拒绝保存", "INVERSION DETECTED · Backend will reject (422)")}
                </span>
                <span className={`rounded-full px-2 py-0.5 font-mono text-xs font-bold ${drawerMarginCheck.ok ? "bg-emerald-600 text-white" : "bg-rose-600 text-white"}`}>
                  {drawerTier === "community" ? tx("分账模式", "Split Mode") : `${drawerMarginCheck.worstMargin}%`}
                </span>
              </div>
              {drawerTier === "official" && (
                <div className="mt-2.5 grid grid-cols-2 gap-2 font-mono text-[11px] text-slate-700 dark:text-slate-300">
                  <div className="rounded-lg bg-white/80 px-2.5 py-1.5 dark:bg-slate-900/70">
                    <div className="text-[10px] text-slate-400">{tx(`输入最坏净收 (${drawerMarginCheck.effectiveFactor}%)`, `Worst Input Net`)}</div>
                    <div className={drawerMarginCheck.inOk ? "font-bold text-emerald-700 dark:text-emerald-300" : "font-bold text-rose-600"}>
                      ¥{drawerMarginCheck.worstIn.toFixed(2)} vs ¥{inCost.toFixed(2)}
                    </div>
                  </div>
                  <div className="rounded-lg bg-white/80 px-2.5 py-1.5 dark:bg-slate-900/70">
                    <div className="text-[10px] text-slate-400">{tx(`输出最坏净收 (${drawerMarginCheck.effectiveFactor}%)`, `Worst Output Net`)}</div>
                    <div className={drawerMarginCheck.outOk ? "font-bold text-emerald-700 dark:text-emerald-300" : "font-bold text-rose-600"}>
                      ¥{drawerMarginCheck.worstOut.toFixed(2)} vs ¥{outCost.toFixed(2)}
                    </div>
                  </div>
                </div>
              )}
            </div>

            {/* 快捷加价策略按钮 */}
            {drawerTier === "official" && (
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="text-[11px] font-semibold text-slate-500">{tx("一键策略：", "Presets:")}</span>
                {[
                  { lbl: tx("稳健 1.45×", "Safe 1.45×"), mult: 1.45 },
                  { lbl: tx("标准 1.65×", "Std 1.65×"), mult: 1.65 },
                  { lbl: tx("旗舰 2.0×", "Prem 2.0×"), mult: 2.0 },
                  { lbl: tx("测试倒挂拦截", "Test 422 Block"), mult: 0.75 },
                ].map((p) => (
                  <button
                    key={p.lbl}
                    type="button"
                    onClick={() => {
                      const cIn = inCost > 0 ? inCost : 10;
                      const cOut = outCost > 0 ? outCost : 30;
                      setInSell(Number((cIn * p.mult).toFixed(2)));
                      setOutSell(Number((cOut * p.mult).toFixed(2)));
                      setCacheReadSell(Number((cIn * p.mult * 0.1).toFixed(2)));
                    }}
                    className={`cursor-pointer rounded-lg border px-2.5 py-1 text-[11px] font-semibold transition ${
                      p.mult < 1
                        ? "border-rose-200 bg-rose-50 text-rose-700 hover:bg-rose-100 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300"
                        : "border-slate-200 bg-white text-slate-700 hover:border-indigo-300 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                    }`}
                  >
                    {p.lbl}
                  </button>
                ))}
              </div>
            )}

            {/* 精算定价表单 */}
            <div className="grid grid-cols-2 gap-3">
              <Input label={tx("输入售价 (积分/百万Token)", "Input Sell /1M")} type="number" step="0.1" value={inSell} onChange={(e) => setInSell(Number(e.target.value))} />
              <Input label={tx("输出售价 (积分/百万Token)", "Output Sell /1M")} type="number" step="0.1" value={outSell} onChange={(e) => setOutSell(Number(e.target.value))} />
              {drawerTier === "official" && (
                <>
                  <Input label={tx("上游输入成本 (/1M)", "Upstream Input Cost")} type="number" step="0.1" value={inCost} onChange={(e) => setInCost(Number(e.target.value))} />
                  <Input label={tx("上游输出成本 (/1M)", "Upstream Output Cost")} type="number" step="0.1" value={outCost} onChange={(e) => setOutCost(Number(e.target.value))} />
                </>
              )}
              <Input label={tx("缓存命中读取售价 (/1M)", "Cache Read Sell /1M")} type="number" step="0.1" value={cacheReadSell} onChange={(e) => setCacheReadSell(Number(e.target.value))} />
              <Input label={tx("高峰倍率 / 低谷倍率", "Valley Multiplier")} type="number" step="0.05" value={valleyMult} onChange={(e) => setValleyMult(Number(e.target.value))} hint={tx(`当前高峰 ${peakMult}× · 夜间低谷 ${valleyMult}×`, `Peak ${peakMult}× / Valley ${valleyMult}×`)} />
              <Input label={tx("长上下文阶梯阈值 (Token)", "Long-Ctx Threshold")} type="number" step="10000" value={longThreshold} onChange={(e) => setLongThreshold(Number(e.target.value))} />
              <Input label={tx("超阈值加价倍率", "Long-Ctx Multiplier")} type="number" step="0.1" value={longMult} onChange={(e) => setLongMult(Number(e.target.value))} />
              {drawerTier === "official" && (
                <>
                  <Input label={tx("压测最高会员折扣 (0.2=8折)", "Max Member Discount")} type="number" step="0.05" min="0" max="0.5" value={maxDiscountGuard} onChange={(e) => setMaxDiscountGuard(Number(e.target.value))} />
                  <Input label={tx("压测最高渠道返佣 (0.05=5%)", "Max Dealer Rebate")} type="number" step="0.01" min="0" max="0.3" value={dealerRebateGuard} onChange={(e) => setDealerRebateGuard(Number(e.target.value))} />
                </>
              )}
            </div>

            <div className="flex items-center justify-end gap-2.5 border-t border-slate-100 pt-4 dark:border-slate-800">
              <Button variant="secondary" onClick={() => setDrawerModel(null)}>{tx("取消", "Cancel")}</Button>
              <Button disabled={savingPricing} onClick={() => void saveDrawerPricing()}>
                <ShieldCheck className="h-4 w-4" />
                {savingPricing ? tx("校验保存中...", "Validating...") : tx("通过防倒挂校验并保存", "Validate & Save Rule")}
              </Button>
            </div>
          </div>
        )}
      </Drawer>

      {/* 6. 弹窗：实时微积分与毛利压测模拟器 */}
      <Modal
        open={simOpen}
        onClose={() => setSimOpen(false)}
        size="2xl"
        title={tx("微积分精算与 Margin Guard 毛利试算器", "Micro-Credit Precision & Margin Guard Simulator")}
        subtitle={tx("直接调用 Go Tier 1 PrecisionPricingPlugin 整数微积分内核，实时验算单次请求账单与毛利结构", "Runs live Go Tier 1 integer micro-credit pricing kernel with peak/valley, cache & SVIP stacking")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setSimOpen(false)}>{tx("关闭", "Close")}</Button>
            <Button disabled={simLoading} onClick={() => void runPricingSimulator()}>
              <Play className="h-3.5 w-3.5" /> {simLoading ? tx("精算中...", "Calculating...") : tx("运行实时精算", "Run Live Calculation")}
            </Button>
          </>
        }
      >
        <div className="space-y-5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <Select label={tx("测试模型", "Model")} value={simModel} onChange={(e) => setSimModel(e.target.value)}>
              {models.map((m) => (
                <option key={m.id} value={m.id}>{m.display_name}</option>
              ))}
            </Select>
            <Select label={tx("线路池", "Routing Pool")} value={simTier} onChange={(e) => setSimTier(e.target.value as any)}>
              <option value="official">{tx("官稳高可用池 (Official)", "Official Pool")}</option>
              <option value="community">{tx("社区 P2P 共享池 (80/20)", "Community P2P")}</option>
            </Select>
            <Select label={tx("峰谷计费时段", "Peak / Valley Window")} value={simPeriod} onChange={(e) => setSimPeriod(e.target.value as any)}>
              <option value="peak">{tx("工作日高峰 (09–12 / 14–18)", "Peak Window")}</option>
              <option value="valley">{tx("夜间/周末低谷特惠", "Valley Discount")}</option>
            </Select>
            <Select label={tx("叠加会员等级折率", "Member Tier Discount")} value={String(simMemberDisc)} onChange={(e) => setSimMemberDisc(Number(e.target.value))}>
              <option value="1">{tx("普通会员 · 原价 (1.0×)", "Standard (1.0×)")}</option>
              <option value="0.9">{tx("VIP 会员 · 9折 (0.9×)", "VIP (0.9×)")}</option>
              <option value="0.8">{tx("SVIP 尊享 · 8折 (0.8×)", "SVIP (0.8×)")}</option>
            </Select>
          </div>

          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <Input label={tx("总输入 Token", "Input Tokens")} type="number" step="10000" value={simInputTok} onChange={(e) => setSimInputTok(Number(e.target.value))} />
            <Input label={tx("缓存命中读取 Token", "Cache Read Tokens")} type="number" step="10000" value={simCacheReadTok} onChange={(e) => setSimCacheReadTok(Number(e.target.value))} />
            <Input label={tx("5分钟缓存写入 Token", "5m Cache Write")} type="number" step="5000" value={simCacheWriteTok} onChange={(e) => setSimCacheWriteTok(Number(e.target.value))} />
            <Input label={tx("输出生成 Token", "Output Tokens")} type="number" step="1000" value={simOutputTok} onChange={(e) => setSimOutputTok(Number(e.target.value))} />
          </div>

          {/* 快捷典型场景 */}
          <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
            <span className="font-semibold text-slate-500">{tx("典型场景：", "Scenarios:")}</span>
            {[
              { lbl: tx("Claude Code 高缓存多轮 (120K / 80K缓存)", "High-Cache Coding"), i: 120000, cr: 80000, cw: 10000, o: 4000 },
              { lbl: tx("超长上下文 >200K 触发2×阶梯", ">200K Long Context"), i: 240000, cr: 60000, cw: 20000, o: 8000 },
              { lbl: tx("轻量日常问答 (4K入 / 1K出)", "Light Chat"), i: 4000, cr: 0, cw: 0, o: 1000 },
            ].map((sc) => (
              <button
                key={sc.lbl}
                type="button"
                onClick={() => {
                  setSimInputTok(sc.i);
                  setSimCacheReadTok(sc.cr);
                  setSimCacheWriteTok(sc.cw);
                  setSimOutputTok(sc.o);
                }}
                className="cursor-pointer rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 font-medium text-slate-700 hover:border-indigo-300 hover:bg-indigo-50/60 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
              >
                {sc.lbl}
              </button>
            ))}
          </div>

          {simRes && (
            <div className="space-y-4 rounded-2xl border border-slate-200 bg-slate-50/70 p-4 dark:border-slate-800 dark:bg-slate-950">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone={simRes.worst_case_margin_ok ? "emerald" : "rose"}>
                    {simRes.worst_case_margin_ok ? tx("Margin Guard 安全通过", "Margin Guard SAFE") : tx("最坏情况存在倒挂风险", "Margin Inversion Risk")}
                  </Badge>
                  <Badge tone="indigo">{simRes.breakdown.period_label === "valley" ? tx("低谷计费", "Valley") : tx("高峰计费", "Peak")}</Badge>
                  {simRes.breakdown.long_context_applied && <Badge tone="amber">{tx("已触发 >200K 长上下文阶梯倍率", ">200K Long-Ctx Multiplier")}</Badge>}
                </div>
                <span className="font-mono text-xs text-slate-500">{simRes.margin_guard_message}</span>
              </div>

              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <div className="rounded-xl bg-white p-3 shadow-2xs dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx("折后买家实付积分", "Net Billed Credits")}</div>
                  <div className="mt-1 font-mono text-lg font-extrabold text-indigo-600 dark:text-indigo-400">
                    {formatMicroCredits(simRes.net_billed_micro)}
                  </div>
                </div>
                <div className="rounded-xl bg-white p-3 shadow-2xs dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">
                    {simRes.tier === "community" ? tx("共享节点分账支出", "Sharer Payout") : tx("上游供应商成本", "Upstream Cost")}
                  </div>
                  <div className="mt-1 font-mono text-lg font-extrabold text-amber-600">
                    {formatMicroCredits(simRes.breakdown.upstream_cost_micro)}
                  </div>
                </div>
                <div className="rounded-xl bg-white p-3 shadow-2xs dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx("平台实际净毛利", "Platform Net Profit")}</div>
                  <div className={`mt-1 font-mono text-lg font-extrabold ${simRes.net_profit_micro >= 0 ? "text-emerald-600" : "text-rose-600"}`}>
                    {formatMicroCredits(simRes.net_profit_micro)}
                  </div>
                </div>
                <div className="rounded-xl bg-white p-3 shadow-2xs dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx("本单毛利率", "Gross Margin %")}</div>
                  <div className={`mt-1 font-mono text-lg font-extrabold ${simRes.gross_margin_pct >= 0 ? "text-emerald-600" : "text-rose-600"}`}>
                    {simRes.gross_margin_pct}%
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2 font-mono text-[11px] text-slate-600 sm:grid-cols-4 dark:text-slate-400">
                <div>{tx("非缓存输入：", "Uncached In: ")}{formatMicroCredits(simRes.breakdown.input_micro)}</div>
                <div>{tx("缓存写入：", "Cache Write: ")}{formatMicroCredits(simRes.breakdown.cache_write_micro)}</div>
                <div>{tx("缓存读取：", "Cache Read: ")}{formatMicroCredits(simRes.breakdown.cache_read_micro)}</div>
                <div>{tx("输出费用：", "Output: ")}{formatMicroCredits(simRes.breakdown.output_micro)}</div>
              </div>
            </div>
          )}
        </div>
      </Modal>

      {/* 7. 弹窗：上架自定义多模态模型 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        size="lg"
        title={tx("上架新多模态模型至模型广场", "Publish Multimodal Model to Plaza")}
        subtitle={tx("支持文本、视频、图像与音频模型，自动生成档位结构并加密持久保存", "Creates a persistent catalog entry with modality badges and billing tiers")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setCreateOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void createCustomModel()}>{tx("立即上架", "Publish Model")}</Button>
          </>
        }
      >
        <div className="space-y-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Input label={tx("模型标准 ID", "Model ID")} value={newId} onChange={(e) => setNewId(e.target.value)} placeholder="claude-opus-4-6 / sora-2-pro" />
            <Input label={tx("展示名称", "Display Name")} value={newName} onChange={(e) => setNewName(e.target.value)} placeholder="Claude Opus 4.6" />
          </div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <Select label={tx("模型模态分类", "Modality")} value={newCat} onChange={(e) => setNewCat(e.target.value as any)}>
              <option value="text">{tx("文本与代码 (Text)", "Text & Code")}</option>
              <option value="video">{tx("视频生成 (Video)", "Video")}</option>
              <option value="image">{tx("图像生成 (Image)", "Image")}</option>
              <option value="audio">{tx("音频与语音 (Audio)", "Audio")}</option>
            </Select>
            <Input label={tx("归属厂商", "Owned By")} value={newOwner} onChange={(e) => setNewOwner(e.target.value)} placeholder="anthropic / openai / wan" />
            <Input label={tx("默认加价倍率", "Markup Ratio")} type="number" step="0.05" value={newMarkup} onChange={(e) => setNewMarkup(Number(e.target.value))} />
          </div>
          {newCat === "text" && (
            <Input label={tx("上下文窗口大小 (Token)", "Context Window")} type="number" step="10000" value={newCtx} onChange={(e) => setNewCtx(Number(e.target.value))} />
          )}
          <div className="flex flex-wrap gap-4 text-xs font-medium text-slate-700 dark:text-slate-300">
            <label className="flex cursor-pointer items-center gap-1.5"><input type="checkbox" checked={newThink} onChange={(e) => setNewThink(e.target.checked)} className="accent-indigo-600" /> {tx("支持思考签名", "Thinking")}</label>
            <label className="flex cursor-pointer items-center gap-1.5"><input type="checkbox" checked={newCache} onChange={(e) => setNewCache(e.target.checked)} className="accent-indigo-600" /> {tx("支持 Prompt 缓存", "Prompt Cache")}</label>
            <label className="flex cursor-pointer items-center gap-1.5"><input type="checkbox" checked={newVision} onChange={(e) => setNewVision(e.target.checked)} className="accent-indigo-600" /> {tx("支持视觉多模态", "Vision")}</label>
            <label className="flex cursor-pointer items-center gap-1.5"><input type="checkbox" checked={newTools} onChange={(e) => setNewTools(e.target.checked)} className="accent-indigo-600" /> {tx("支持工具/MCP 调用", "Tool Calling")}</label>
          </div>
        </div>
      </Modal>
    </div>
  );
}
