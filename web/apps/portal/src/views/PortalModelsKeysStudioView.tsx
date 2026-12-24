import React, { useMemo, useState } from "react";
import {
  ArrowRight,
  Calculator,
  Check,
  CheckCircle2,
  Code2,
  Copy,
  Cpu,
  Film,
  Image as ImageIcon,
  KeyRound,
  Layers,
  MessageSquare,
  Mic,
  Play,
  Plus,
  Search,
  ShieldCheck,
  Sparkles,
  Terminal,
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
  Select,
  formatMicroCredits,
  formatTokens,
  type ModalModelItem,
} from "@mtsec/ui";
import type { MemberTierInfo, PortalKeyItem, ReadyChatModel, ToastSetter } from "../types";

// =============================================================================
// 1. 开发者多模态模型广场 + 会员专享折后价与实时费用估算器
// =============================================================================
export function PortalModelsStudioView({
  apiBase,
  token,
  models,
  readyModels,
  memberTier,
  sampleKey,
  onTryInPlayground,
  setToast,
}: {
  apiBase: string;
  token: string;
  models: ModalModelItem[];
  readyModels: ReadyChatModel[];
  memberTier?: MemberTierInfo;
  sampleKey: string;
  onTryInPlayground: (modelId: string) => void;
  setToast: ToastSetter;
}) {
  const { locale, tx } = useI18n();
  const [catFilter, setCatFilter] = useState<"all" | "text" | "video" | "image" | "audio">("all");
  const [capFilter, setCapFilter] = useState<"all" | "ready" | "thinking" | "cache" | "vision">("all");
  const [searchQ, setSearchQ] = useState("");

  // 代码接入弹窗（多语言 SDK Tab）
  const [codeModalModel, setCodeModalModel] = useState<ModalModelItem | null>(null);
  const [codeLang, setCodeLang] = useState<"curl" | "python" | "anthropic" | "node">("curl");

  // 实时个人费用估算器弹窗（自动叠加当前会员等级折率）
  const [estOpen, setEstOpen] = useState(false);
  const [estModel, setEstModel] = useState("claude-sonnet-4-6");
  const [estTier, setEstTier] = useState<"official" | "community">("official");
  const [estPeriod, setEstPeriod] = useState<"peak" | "valley">("peak");
  const [estInputTok, setEstInputTok] = useState(80000);
  const [estCacheReadTok, setEstCacheReadTok] = useState(50000);
  const [estOutputTok, setEstOutputTok] = useState(4000);
  const [estLoading, setEstLoading] = useState(false);
  const [estRes, setEstRes] = useState<any>(null);

  const readySet = useMemo(() => new Set(readyModels.map((r) => r.model_id)), [readyModels]);

  const catCounts = useMemo(() => {
    const c: Record<string, number> = { text: 0, video: 0, image: 0, audio: 0 };
    for (const m of models) c[m.category || "text"] = (c[m.category || "text"] || 0) + 1;
    return c;
  }, [models]);

  const filtered = useMemo(() => {
    return models
      .filter((m) => {
        if (catFilter !== "all" && m.category !== catFilter) return false;
        if (capFilter === "ready" && !readySet.has(m.id)) return false;
        if (capFilter === "thinking" && !m.supports_thinking) return false;
        if (capFilter === "cache" && !m.supports_cache) return false;
        if (capFilter === "vision" && !m.supports_vision) return false;
        if (searchQ.trim()) {
          const q = searchQ.trim().toLowerCase();
          return (
            m.id.toLowerCase().includes(q) ||
            m.display_name.toLowerCase().includes(q) ||
            (m.owned_by || "").toLowerCase().includes(q)
          );
        }
        return true;
      })
      .sort((a, b) => {
        const ra = readySet.has(a.id) ? 0 : 1;
        const rb = readySet.has(b.id) ? 0 : 1;
        if (ra !== rb) return ra - rb;
        const ta = (a.billing_tiers || []).length;
        const tb = (b.billing_tiers || []).length;
        if (ta !== tb) return tb - ta;
        return a.id.localeCompare(b.id);
      });
  }, [models, catFilter, capFilter, searchQ, readySet]);

  async function runEstimator(modelOverride?: string) {
    setEstLoading(true);
    try {
      const res = await apiRequest<any>(apiBase, "/api/v1/portal/pricing/estimate", {
        method: "POST",
        token,
        body: {
          model_id: modelOverride || estModel,
          tier: estTier,
          period: estPeriod,
          input_tokens: estInputTok,
          cache_read_tokens: estCacheReadTok,
          output_tokens: estOutputTok,
        },
      });
      setEstRes(res);
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("估算失败", "Estimate failed") });
    } finally {
      setEstLoading(false);
    }
  }

  const offDisc = memberTier?.group_discounts?.official ?? memberTier?.base_discount ?? 1;
  const comDisc = memberTier?.group_discounts?.community ?? memberTier?.base_discount ?? 1;
  const fmtZhe = (m: number) => (m >= 0.999 ? tx("标准价", "100%") : tx(`${Number((m * 10).toFixed(1))}折`, `${Math.round((1 - m) * 100)}% OFF`));

  function buildSnippet(m: ModalModelItem, lang: "curl" | "python" | "anthropic" | "node"): string {
    if (m.category === "video") {
      return `curl -X POST ${apiBase}/v1/videos/generations \\\n  -H "Authorization: Bearer ${sampleKey}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"${m.id}","prompt":"Cinematic golden-hour aerial shot","resolution":"720p","duration":10}'`;
    }
    if (m.category === "image") {
      return `curl -X POST ${apiBase}/v1/images/generations \\\n  -H "Authorization: Bearer ${sampleKey}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"${m.id}","prompt":"Studio glassmorphism mascot icon","size":"1024x1024"}'`;
    }
    if (lang === "python") {
      return `from openai import OpenAI\n\nclient = OpenAI(base_url="${apiBase}/v1", api_key="${sampleKey}")\nstream = client.chat.completions.create(\n    model="${m.id}",\n    stream=True,\n    messages=[{"role": "user", "content": "Hello OwlayAI!"}],\n)\nfor chunk in stream:\n    print(chunk.choices[0].delta.content or "", end="")`;
    }
    if (lang === "anthropic") {
      return `import Anthropic from "@anthropic-ai/sdk";\n\nconst client = new Anthropic({ baseURL: "${apiBase}", apiKey: "${sampleKey}" });\nconst msg = await client.messages.create({\n  model: "${m.id}",\n  max_tokens: 2048,\n  messages: [{ role: "user", content: "Explain microkernel plugins." }],\n});`;
    }
    if (lang === "node") {
      return `import OpenAI from "openai";\n\nconst client = new OpenAI({ baseURL: "${apiBase}/v1", apiKey: "${sampleKey}" });\nconst res = await client.chat.completions.create({\n  model: "${m.id}",\n  messages: [{ role: "user", content: "Hello OwlayAI!" }],\n});\nconsole.log(res.choices[0].message.content);`;
    }
    return `curl -X POST ${apiBase}/v1/chat/completions \\\n  -H "Authorization: Bearer ${sampleKey}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"${m.id}","stream":true,"messages":[{"role":"user","content":"Hello OwlayAI!"}]}'`;
  }

  return (
    <div className="space-y-5">
      {/* 1. 顶部模型广场与会员权益 KPI 条 */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-start justify-between">
            <div>
              <div className="text-xs font-medium text-slate-500">{tx("全模态可调用模型", "Available Models")}</div>
              <div className="mt-2 font-mono text-2xl font-extrabold text-slate-900 dark:text-white">{models.length}</div>
            </div>
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600 dark:bg-indigo-500/15 dark:text-indigo-300">
              <Layers className="h-4.5 w-4.5" />
            </div>
          </div>
          <div className="mt-3 flex flex-wrap gap-1.5 text-[11px] font-medium text-slate-500">
            <span className="rounded-md bg-slate-100 px-1.5 py-0.5 dark:bg-slate-800">{tx("文本", "Text")} {catCounts.text}</span>
            <span className="rounded-md bg-violet-50 px-1.5 py-0.5 text-violet-700 dark:bg-violet-950/60 dark:text-violet-300">{tx("视频", "Video")} {catCounts.video}</span>
            <span className="rounded-md bg-amber-50 px-1.5 py-0.5 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300">{tx("图像", "Image")} {catCounts.image}</span>
            <span className="rounded-md bg-sky-50 px-1.5 py-0.5 text-sky-700 dark:bg-sky-950/60 dark:text-sky-300">{tx("音频", "Audio")} {catCounts.audio}</span>
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-start justify-between">
            <div>
              <div className="text-xs font-medium text-slate-500">{tx("当前实测直连就绪", "Live Ready Seats")}</div>
              <div className="mt-2 font-mono text-2xl font-extrabold text-emerald-600 dark:text-emerald-400">{readyModels.length}</div>
            </div>
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-50 text-emerald-600 dark:bg-emerald-500/15 dark:text-emerald-300">
              <Zap className="h-4.5 w-4.5" />
            </div>
          </div>
          <div className="mt-3 text-[11px] font-medium text-slate-500">
            {tx("支持立即进入「AI 对话体验台」流式试聊", "Ready for instant SSE streaming in Playground")}
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-start justify-between">
            <div>
              <div className="text-xs font-medium text-slate-500">{tx("您的会员折率权益", "Your Member Pricing")}</div>
              <div className="mt-2 text-lg font-extrabold text-slate-900 dark:text-white">
                {memberTier ? (locale === "zh" ? memberTier.name : memberTier.name_en) : tx("普通会员", "Standard")}
              </div>
            </div>
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-amber-50 text-amber-600 dark:bg-amber-500/15 dark:text-amber-300">
              <Sparkles className="h-4.5 w-4.5" />
            </div>
          </div>
          <div className="mt-3 flex flex-wrap gap-1.5 text-[11px] font-semibold">
            <Badge tone="emerald">{tx("官稳池", "Official")} {fmtZhe(offDisc)}</Badge>
            <Badge tone="violet">{tx("共享池", "Shared")} {fmtZhe(comDisc)}</Badge>
          </div>
        </div>

        <button
          type="button"
          onClick={() => {
            setEstOpen(true);
            void runEstimator(estModel);
          }}
          className="group cursor-pointer rounded-2xl border border-indigo-200/80 bg-gradient-to-br from-indigo-600 via-blue-600 to-cyan-500 p-5 text-left text-white shadow-sm transition hover:brightness-105"
        >
          <div className="flex items-start justify-between">
            <div>
              <div className="text-xs font-medium text-indigo-100">{tx("按您的会员折率精确预估", "Personalized Cost Estimator")}</div>
              <div className="mt-2 text-base font-bold">{tx("打开费用精算估算器", "Launch Cost Estimator")}</div>
            </div>
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-white/15 backdrop-blur-xs transition group-hover:scale-105">
              <Calculator className="h-4.5 w-4.5 text-white" />
            </div>
          </div>
          <div className="mt-3 flex items-center gap-1 text-[11px] font-medium whitespace-nowrap text-indigo-50">
            {tx("峰谷低价 × 缓存省费 × 会员折率实测", "Peak/Valley × Cache × Member Tier")}
            <ArrowRight className="h-3 w-3 shrink-0 transition group-hover:translate-x-0.5" />
          </div>
        </button>
      </div>

      {/* 2. 模态与能力筛选条 */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200/90 bg-white px-4 py-3 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex flex-wrap items-center gap-1 rounded-xl bg-slate-100/90 p-1 dark:bg-slate-900">
            {(
              [
                ["all", tx("全部模态", "All"), models.length],
                ["text", tx("文本与代码", "Text"), catCounts.text],
                ["video", tx("视频生成", "Video"), catCounts.video],
                ["image", tx("图像生成", "Image"), catCounts.image],
                ["audio", tx("音频语音", "Audio"), catCounts.audio],
              ] as const
            ).map(([cat, lbl, cnt]) => (
              <button
                key={cat}
                type="button"
                onClick={() => setCatFilter(cat)}
                className={`inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                  catFilter === cat ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 hover:text-slate-900 dark:text-slate-400"
                }`}
              >
                {lbl}
                <span className={`rounded px-1 font-mono text-[10px] ${catFilter === cat ? "bg-white/20 text-white" : "bg-slate-200/80 text-slate-500 dark:bg-slate-800"}`}>
                  {cnt}
                </span>
              </button>
            ))}
          </div>

          <div className="inline-flex flex-wrap items-center gap-1">
            {(
              [
                ["all", tx("全部能力", "All")],
                ["ready", tx(`在线可试聊 (${readyModels.length})`, `Live Chat (${readyModels.length})`)],
                ["thinking", tx("思考签名", "Thinking")],
                ["cache", tx("Prompt 缓存", "Cache")],
                ["vision", tx("视觉多模态", "Vision")],
              ] as const
            ).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                onClick={() => setCapFilter(k)}
                className={`cursor-pointer rounded-full border px-2.5 py-1 text-[11px] font-semibold transition ${
                  capFilter === k
                    ? "border-indigo-300 bg-indigo-50 text-indigo-700 dark:border-indigo-500/40 dark:bg-indigo-500/15 dark:text-indigo-200"
                    : "border-transparent bg-slate-50 text-slate-500 hover:bg-slate-100 dark:bg-slate-900 dark:text-slate-400"
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>
        </div>

        <div className="relative w-60">
          <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
          <input
            value={searchQ}
            onChange={(e) => setSearchQ(e.target.value)}
            placeholder={tx("搜索 Claude / DeepSeek / 视频...", "Search models...")}
            className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-950"
          />
        </div>
      </div>

      {/* 3. 多模态模型卡片清单（堆叠档位 + 一键试聊 + 多语言代码） */}
      {filtered.length === 0 ? (
        <EmptyState title={tx("未找到匹配的模型", "No matching models")} />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="divide-y divide-slate-200/80 dark:divide-slate-800/80">
            {filtered.map((m) => {
              const isReady = readySet.has(m.id);
              const catMeta =
                m.category === "video"
                  ? { lbl: tx("视频", "Video"), tone: "violet" as const, icon: <Film className="h-3 w-3" /> }
                  : m.category === "image"
                    ? { lbl: tx("图像", "Image"), tone: "amber" as const, icon: <ImageIcon className="h-3 w-3" /> }
                    : m.category === "audio"
                      ? { lbl: tx("音频", "Audio"), tone: "sky" as const, icon: <Mic className="h-3 w-3" /> }
                      : { lbl: tx("文本", "Text"), tone: "indigo" as const, icon: <Cpu className="h-3 w-3" /> };

              return (
                <div key={m.id} className="grid grid-cols-1 gap-4 px-5 py-4 transition hover:bg-slate-50/70 lg:grid-cols-12 lg:items-center dark:hover:bg-white/[0.02]">
                  {/* 左列：模型信息 + 能力芯片 */}
                  <div className="space-y-1.5 lg:col-span-4">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-bold text-slate-900 dark:text-white">{m.display_name}</span>
                      <Badge tone={catMeta.tone}>{catMeta.icon} {catMeta.lbl}</Badge>
                      {isReady && <Badge dot tone="emerald">{tx("在线直连", "Live")}</Badge>}
                    </div>
                    <div className="font-mono text-[11px] text-slate-500">
                      {m.id} · {m.owned_by}
                      {m.avg_ttft_ms ? ` · TTFT ~${m.avg_ttft_ms}ms` : ""}
                    </div>
                    <div className="flex flex-wrap gap-1 pt-0.5">
                      {m.context_window ? (
                        <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                          {formatTokens(m.context_window)} ctx
                        </span>
                      ) : null}
                      {m.supports_thinking && <span className="rounded-md bg-violet-50 px-1.5 py-0.5 text-[10px] font-semibold text-violet-700 dark:bg-violet-500/15 dark:text-violet-300">{tx("思考签名", "Thinking")}</span>}
                      {m.supports_cache && <span className="rounded-md bg-emerald-50 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">{tx("Prompt 缓存", "Cache")}</span>}
                      {m.supports_vision && <span className="rounded-md bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold text-amber-700 dark:bg-amber-500/15 dark:text-amber-300">{tx("视觉", "Vision")}</span>}
                      {m.supports_tools && <span className="rounded-md bg-sky-50 px-1.5 py-0.5 text-[10px] font-semibold text-sky-700 dark:bg-sky-500/15 dark:text-sky-300">{tx("工具调用", "Tools")}</span>}
                    </div>
                  </div>

                  {/* 中列：操作按钮 */}
                  <div className="flex flex-wrap items-center gap-1.5 lg:col-span-2 lg:flex-col lg:items-start">
                    {isReady && (
                      <Button size="sm" onClick={() => onTryInPlayground(m.id)} className="whitespace-nowrap">
                        <MessageSquare className="h-3.5 w-3.5" /> {tx("立即试聊", "Try Live")}
                      </Button>
                    )}
                    <Button size="sm" variant="secondary" onClick={() => { setCodeLang("curl"); setCodeModalModel(m); }} className="whitespace-nowrap">
                      <Code2 className="h-3.5 w-3.5" /> {tx("接入代码", "SDK Code")}
                    </Button>
                  </div>

                  {/* 右列：堆叠式公开计费档位 */}
                  <div className="space-y-1.5 lg:col-span-6">
                    {(m.billing_tiers || []).map((t, idx) => (
                      <div
                        key={`${m.id}-${idx}`}
                        className={`grid grid-cols-12 items-center gap-2 rounded-xl border px-3 py-2 text-xs ${
                          t.diff_tone === "violet"
                            ? "border-violet-200/80 bg-violet-50/45 dark:border-violet-900/60 dark:bg-violet-950/20"
                            : t.diff_tone === "emerald"
                              ? "border-emerald-200/80 bg-emerald-50/45 dark:border-emerald-900/60 dark:bg-emerald-950/20"
                              : "border-slate-200/75 bg-slate-50/75 dark:border-slate-800 dark:bg-slate-950/60"
                        }`}
                      >
                        <div className="col-span-5 flex items-center gap-1.5 truncate">
                          <span className="shrink-0 rounded-md bg-white px-1.5 py-0.5 text-[10.5px] font-semibold text-slate-700 ring-1 ring-slate-200/80 dark:bg-slate-900 dark:text-slate-300 dark:ring-slate-700">
                            {locale === "zh" ? t.unit : t.unit_en || t.unit}
                          </span>
                          <span className="truncate font-medium text-slate-800 dark:text-slate-200">{t.spec}</span>
                        </div>
                        <div className="col-span-4 font-mono font-bold text-slate-900 dark:text-white">
                          {t.retail_price}
                        </div>
                        <div className="col-span-3 flex justify-end">
                          <span className="rounded-full bg-indigo-50 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-200">
                            {t.unit === "共享池" ? fmtZhe(comDisc) : t.diff_label}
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

      {/* 弹窗 1：多语言 SDK 接入代码 */}
      <Modal
        open={Boolean(codeModalModel)}
        onClose={() => setCodeModalModel(null)}
        size="xl"
        title={codeModalModel ? `${codeModalModel.display_name} · ${tx("多语言 SDK 快速接入", "Multi-Language Quickstart")}` : ""}
        subtitle={codeModalModel ? `${codeModalModel.id} · ${tx("支持原生协议透传与零拷贝 SSE 流", "Native pass-through & zero-copy SSE")}` : ""}
      >
        {codeModalModel && (
          <div className="space-y-4">
            {codeModalModel.category === "text" && (
              <div className="inline-flex rounded-xl bg-slate-100 p-1 dark:bg-slate-900">
                {(
                  [
                    ["curl", "cURL"],
                    ["python", "Python (OpenAI SDK)"],
                    ["anthropic", "TypeScript (Anthropic)"],
                    ["node", "Node.js (OpenAI)"],
                  ] as const
                ).map(([k, lbl]) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setCodeLang(k)}
                    className={`cursor-pointer rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                      codeLang === k ? "bg-indigo-600 !text-white" : "text-slate-600 dark:text-slate-400"
                    }`}
                  >
                    {lbl}
                  </button>
                ))}
              </div>
            )}
            <CodeBlock
              code={buildSnippet(codeModalModel, codeLang)}
              copyLabel={tx("复制代码", "Copy")}
              copiedLabel={tx("已复制", "Copied")}
            />
          </div>
        )}
      </Modal>

      {/* 弹窗 2：个人实时费用精算估算器 */}
      <Modal
        open={estOpen}
        onClose={() => setEstOpen(false)}
        size="xl"
        title={tx("个人调用费用精算估算器（已自动叠加会员折率）", "Personalized Cost Estimator")}
        subtitle={tx("精确核算您的会员等级折扣、峰谷计费时段与 Prompt 缓存命中为您节省的真实费用", "Calculates exact micro-credit cost with your tier discount, peak/valley & prompt cache")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setEstOpen(false)}>{tx("关闭", "Close")}</Button>
            <Button disabled={estLoading} onClick={() => void runEstimator()}>
              <Play className="h-3.5 w-3.5" /> {estLoading ? tx("核算中...", "Calculating...") : tx("立即精算费用", "Estimate Cost")}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <Select label={tx("选择模型", "Model")} value={estModel} onChange={(e) => setEstModel(e.target.value)}>
              {models.map((m) => (
                <option key={m.id} value={m.id}>{m.display_name}</option>
              ))}
            </Select>
            <Select label={tx("线路池", "Pool")} value={estTier} onChange={(e) => setEstTier(e.target.value as any)}>
              <option value="official">{tx("官稳高可用池", "Official Pool")}</option>
              <option value="community">{tx("社区 P2P 共享池 (低至 5 折)", "Community Shared Pool")}</option>
            </Select>
            <Select label={tx("调用时段", "Time Window")} value={estPeriod} onChange={(e) => setEstPeriod(e.target.value as any)}>
              <option value="peak">{tx("工作日高峰 (09–12 / 14–18)", "Peak")}</option>
              <option value="valley">{tx("夜间/周末低谷特惠", "Valley Discount")}</option>
            </Select>
          </div>
          <div className="grid grid-cols-3 gap-3">
            <Input label={tx("总输入 Token", "Input Tokens")} type="number" step="10000" value={estInputTok} onChange={(e) => setEstInputTok(Number(e.target.value))} />
            <Input label={tx("缓存命中 Token", "Cache Read")} type="number" step="10000" value={estCacheReadTok} onChange={(e) => setEstCacheReadTok(Number(e.target.value))} />
            <Input label={tx("输出 Token", "Output Tokens")} type="number" step="1000" value={estOutputTok} onChange={(e) => setEstOutputTok(Number(e.target.value))} />
          </div>
          {estRes && (
            <div className="rounded-2xl border border-indigo-200 bg-indigo-50/60 p-4 dark:border-indigo-800 dark:bg-indigo-950/30">
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div className="rounded-xl bg-white p-3.5 dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx("挂牌原价积分", "List Price")}</div>
                  <div className="mt-1 font-mono text-lg font-bold text-slate-400 line-through">
                    {formatMicroCredits(estRes.breakdown?.total_micro)}
                  </div>
                </div>
                <div className="rounded-xl bg-white p-3.5 dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx(`您的实付积分 (${fmtZhe(estRes.member_discount)})`, "Your Net Cost")}</div>
                  <div className="mt-1 font-mono text-xl font-extrabold text-indigo-600 dark:text-indigo-400">
                    {formatMicroCredits(estRes.net_billed_micro)}
                  </div>
                </div>
                <div className="rounded-xl bg-white p-3.5 dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx("单次为您立省", "You Save")}</div>
                  <div className="mt-1 font-mono text-lg font-extrabold text-emerald-600">
                    {formatMicroCredits(Math.max(0, (estRes.breakdown?.total_micro || 0) - (estRes.net_billed_micro || 0)))}
                  </div>
                </div>
              </div>
            </div>
          )}
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 2. API 密钥管理 + 30 秒一键接入指南工作台
// =============================================================================
export function PortalKeysQuickstartView({
  apiBase,
  token,
  workspaceId,
  userEmail,
  keys,
  models,
  createdPlainKey,
  onKeyCreated,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  workspaceId: string;
  userEmail: string;
  keys: PortalKeyItem[];
  models: ModalModelItem[];
  createdPlainKey: string;
  onKeyCreated: (plain: string) => void;
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [subTab, setSubTab] = useState<"keys" | "quickstart">("keys");

  // Create key modal with full Allowed Models & Quota Cap!
  const [createOpen, setCreateOpen] = useState(false);
  const [kName, setKName] = useState("Claude Code / Codex 主力密钥");
  const [kTier, setKTier] = useState("official");
  const [kRPM, setKRPM] = useState(300);
  const [kConc, setKConc] = useState(32);
  const [kQuotaCredits, setKQuotaCredits] = useState(0);
  const [kAllowedModels, setKAllowedModels] = useState<string[]>([]);
  const [justGenerated, setJustGenerated] = useState("");

  // Quickstart interactive configurator
  const [tool, setTool] = useState<"link" | "claude" | "codex" | "cursor" | "dsh" | "python">("link");
  const [qsModel, setQsModel] = useState("claude-sonnet-4-6");
  const [copiedId, setCopiedId] = useState("");

  const activeKeys = keys.filter((k) => !k.revoked);
  const sampleKey = createdPlainKey || "sk-mt-your-api-key";

  const quickSnippets: Record<typeof tool, { title: string; subtitle: string; code: string }> = {
    link: {
      title: tx("OwlayAI Link 客户端零配置托管（推荐）", "OwlayAI Link Desktop Connector (Recommended)"),
      subtitle: tx("无需手配 API Key 与环境变量，自动同步余额、脱敏规则与 Ed25519 签名插件", "Zero manual key setup — auto-syncs credits, masking & signed plugins"),
      code: `# 1. 登录猫头鹰云端账号（自动同步空间余额与签名公钥）\nmtsec-link login --cloud ${apiBase} --email ${userEmail || "demo@mtsec.dev"}\n\n# 2. 一键接管本机编码工具（热切换模型无需重启）\nmtsec-link wire claude-code ${qsModel}\nmtsec-link wire codex gpt-5.4\n\n# 3. 启动本机网关守护进程与可视化控制台 (http://127.0.0.1:3425/ui/)\nmtsec-link daemon`,
    },
    claude: {
      title: "Claude Code CLI (/v1/messages 原生透传)",
      subtitle: tx("原生保留思考签名（Thinking Signatures）与 5m / 1h Prompt 缓存断点", "Preserves Anthropic thinking signatures & 5m/1h prompt cache"),
      code: `export ANTHROPIC_BASE_URL="${apiBase}"\nexport ANTHROPIC_AUTH_TOKEN="${sampleKey}"\nexport ANTHROPIC_MODEL="${qsModel}"\nclaude`,
    },
    codex: {
      title: "OpenAI Codex CLI (/v1/responses 原生透传)",
      subtitle: tx("原生支持 OpenAI Responses API 与推理流式事件", "Native OpenAI Responses API with streaming reasoning"),
      code: `export OPENAI_BASE_URL="${apiBase}/v1"\nexport OPENAI_API_KEY="${sampleKey}"\ncodex --model ${qsModel === "claude-sonnet-4-6" ? "gpt-5.4" : qsModel}`,
    },
    cursor: {
      title: "Cursor / Cline / Roo Code IDE 配置",
      subtitle: tx("在 IDE Settings → Models 中覆写 OpenAI Base URL 与 API Key 即可使用全站模型", "Override OpenAI Base URL & API Key inside IDE Settings"),
      code: `OpenAI Base URL: ${apiBase}/v1\nAPI Key:         ${sampleKey}\nCustom Model:    ${qsModel}`,
    },
    dsh: {
      title: "DeepSeek Harness (DSH) / OpenCode",
      subtitle: tx("兼容 OpenAI Chat 协议的开源终端 Agent 一键接入", "One-line env setup for open-source CLI coding agents"),
      code: `export OPENAI_BASE_URL="${apiBase}/v1"\nexport OPENAI_API_KEY="${sampleKey}"\nnpx @deepseek-ai/dsh --model ${qsModel}`,
    },
    python: {
      title: "Python OpenAI SDK 流式调用模板",
      subtitle: tx("标准 OpenAI SDK 零改动接入全站所有文本与代码模型", "Drop-in OpenAI Python SDK integration"),
      code: `from openai import OpenAI\n\nclient = OpenAI(\n    base_url="${apiBase}/v1",\n    api_key="${sampleKey}",\n)\n\nfor chunk in client.chat.completions.create(\n    model="${qsModel}",\n    stream=True,\n    messages=[{"role": "user", "content": "Hello OwlayAI!"}],\n):\n    print(chunk.choices[0].delta.content or "", end="")`,
    },
  };

  return (
    <div className="space-y-5">
      {/* 顶部概览条 */}
      <div className="grid grid-cols-2 gap-3.5 xl:grid-cols-4">
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="text-xs font-medium text-slate-500">{tx("生效中 API 密钥", "Active API Keys")}</div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-emerald-600">{activeKeys.length}</div>
          <div className="mt-1 text-[11px] text-slate-500">{tx(`累计签发 ${keys.length} 把`, `${keys.length} total issued`)}</div>
        </div>
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="text-xs font-medium text-slate-500">{tx("存储安全级别", "Hash Protection")}</div>
          <div className="mt-2 font-mono text-xl font-extrabold text-indigo-600">SHA-256</div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("明文仅创建时展示一次", "Plaintext shown once only")}</div>
        </div>
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="text-xs font-medium text-slate-500">{tx("OpenAI 兼容端点", "OpenAI Base URL")}</div>
          <div className="mt-2 truncate font-mono text-xs font-bold text-slate-900 dark:text-white">{apiBase}/v1</div>
          <button
            type="button"
            onClick={() => {
              void navigator.clipboard?.writeText(`${apiBase}/v1`);
              setCopiedId("base_v1");
              setTimeout(() => setCopiedId(""), 1400);
            }}
            className="mt-1.5 inline-flex cursor-pointer items-center gap-1 text-[11px] font-semibold text-indigo-600 hover:underline"
          >
            {copiedId === "base_v1" ? <Check className="h-3 w-3 text-emerald-500" /> : <Copy className="h-3 w-3" />}
            {copiedId === "base_v1" ? tx("已复制地址", "Copied") : tx("复制 Base URL", "Copy URL")}
          </button>
        </div>
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="text-xs font-medium text-slate-500">{tx("Anthropic 原生端点", "Anthropic Base URL")}</div>
          <div className="mt-2 truncate font-mono text-xs font-bold text-slate-900 dark:text-white">{apiBase}</div>
          <button
            type="button"
            onClick={() => {
              void navigator.clipboard?.writeText(apiBase);
              setCopiedId("base_ant");
              setTimeout(() => setCopiedId(""), 1400);
            }}
            className="mt-1.5 inline-flex cursor-pointer items-center gap-1 text-[11px] font-semibold text-indigo-600 hover:underline"
          >
            {copiedId === "base_ant" ? <Check className="h-3 w-3 text-emerald-500" /> : <Copy className="h-3 w-3" />}
            {copiedId === "base_ant" ? tx("已复制地址", "Copied") : tx("复制 Anthropic URL", "Copy URL")}
          </button>
        </div>
      </div>

      {/* 双标签切换条 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex items-center gap-1 rounded-2xl border border-slate-200/90 bg-white p-1.5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <button
            type="button"
            onClick={() => setSubTab("keys")}
            className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              subTab === "keys" ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300"
            }`}
          >
            <KeyRound className="h-3.5 w-3.5" /> {tx(`API 密钥管理 (${activeKeys.length})`, `API Keys (${activeKeys.length})`)}
          </button>
          <button
            type="button"
            onClick={() => setSubTab("quickstart")}
            className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              subTab === "quickstart" ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300"
            }`}
          >
            <Terminal className="h-3.5 w-3.5" /> {tx("30 秒一键接入指南", "30s Quickstart Guide")}
          </button>
        </div>

        <Button
          size="sm"
          onClick={() => {
            setJustGenerated("");
            setKAllowedModels([]);
            setKQuotaCredits(0);
            setCreateOpen(true);
          }}
        >
          <Plus className="h-4 w-4" /> {tx("签发新 API 密钥", "Issue API Key")}
        </Button>
      </div>

      {subTab === "keys" ? (
        <Card
          title={tx("已签发 API 密钥列表", "Issued API Keys")}
          subtitle={tx("支持按密钥独立绑定线路池、限制可调用模型白名单与消费额度上限", "Bind each key to a routing pool, optional model whitelist, and credit budget cap")}
        >
          {keys.length === 0 ? (
            <EmptyState
              title={tx("尚未创建任何 API 密钥", "No API keys issued yet")}
              description={tx("点击右上角「签发新 API 密钥」生成 sk-mt-* 密钥，或切换至「一键接入指南」用客户端 Link 免密登录。", "Issue an sk-mt-* key above or use Client Link zero-config login.")}
            />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-200 text-[11px] text-slate-500 dark:border-slate-800">
                  <tr>
                    <th className="py-3 font-semibold">{tx("备注名称", "Label")}</th>
                    <th className="py-3 font-semibold">{tx("脱敏前缀", "Prefix")}</th>
                    <th className="py-3 font-semibold">{tx("线路池", "Pool")}</th>
                    <th className="py-3 font-semibold">{tx("模型范围 / 额度上限", "Scope / Budget")}</th>
                    <th className="py-3 font-semibold">{tx("限流 (RPM / 并发)", "Rate Limits")}</th>
                    <th className="py-3 font-semibold">{tx("状态", "Status")}</th>
                    <th className="py-3 text-right font-semibold">{tx("操作", "Actions")}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 dark:divide-slate-800/80">
                  {keys.map((k) => (
                    <tr key={k.id} className="hover:bg-slate-50/60 dark:hover:bg-white/[0.02]">
                      <td className="py-3.5 font-bold text-slate-900 dark:text-white">{k.name}</td>
                      <td className="py-3.5 font-mono text-slate-500">{k.key_prefix}</td>
                      <td className="py-3.5">
                        <Badge tone={k.tier === "community" ? "violet" : k.tier === "economy" ? "sky" : "emerald"}>
                          {k.tier}
                        </Badge>
                      </td>
                      <td className="py-3.5 text-[11px] text-slate-600 dark:text-slate-400">
                        <div>
                          {k.allowed_models && k.allowed_models.length > 0
                            ? tx(`限定 ${k.allowed_models.length} 模型`, `${k.allowed_models.length} models`)
                            : tx("全站模型通用", "All models")}
                        </div>
                        <div className="font-mono text-[10.5px] text-slate-400">
                          {k.quota_limit_micro && k.quota_limit_micro > 0
                            ? tx(`上限 ${formatMicroCredits(k.quota_limit_micro, 2)} 积分`, `Cap ${formatMicroCredits(k.quota_limit_micro, 2)}`)
                            : tx("不限额（随钱包）", "Unlimited")}
                        </div>
                      </td>
                      <td className="py-3.5 font-mono">{k.rpm_limit} / {k.max_concurrency}</td>
                      <td className="py-3.5">
                        <Badge dot tone={k.revoked ? "rose" : "emerald"}>
                          {k.revoked ? tx("已吊销", "Revoked") : tx("生效中", "Active")}
                        </Badge>
                      </td>
                      <td className="py-3.5 text-right">
                        {!k.revoked && (
                          <Button
                            size="sm"
                            variant="danger"
                            onClick={async () => {
                              await apiRequest(apiBase, `/api/v1/portal/keys/${k.id}`, { method: "DELETE", token });
                              setToast({ tone: "info", text: tx("密钥已立即吊销", "API key revoked") });
                              await onRefresh();
                            }}
                          >
                            {tx("吊销", "Revoke")}
                          </Button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      ) : (
        <Card
          title={quickSnippets[tool].title}
          subtitle={quickSnippets[tool].subtitle}
        >
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap gap-1.5">
                {(
                  [
                    ["link", tx("OwlayAI Link (推荐)", "OwlayAI Link")],
                    ["claude", "Claude Code"],
                    ["codex", "Codex CLI"],
                    ["cursor", "Cursor / Cline"],
                    ["dsh", "DSH / OpenCode"],
                    ["python", "Python SDK"],
                  ] as const
                ).map(([k, lbl]) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setTool(k)}
                    className={`cursor-pointer rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                      tool === k
                        ? "bg-indigo-600 !text-white shadow-xs"
                        : "border border-slate-200 bg-slate-50 text-slate-600 hover:bg-slate-100 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                    }`}
                  >
                    {lbl}
                  </button>
                ))}
              </div>
              <div className="w-56">
                <Select value={qsModel} onChange={(e) => setQsModel(e.target.value)}>
                  {models.filter((m) => m.category === "text").slice(0, 20).map((m) => (
                    <option key={m.id} value={m.id}>{m.display_name}</option>
                  ))}
                </Select>
              </div>
            </div>

            <CodeBlock
              code={quickSnippets[tool].code}
              copyLabel={tx("复制接入命令", "Copy Snippet")}
              copiedLabel={tx("已复制", "Copied")}
            />
          </div>
        </Card>
      )}

      {/* 弹窗：签发新 API 密钥（含额度上限与模型白名单） */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        size="lg"
        title={tx("签发新 API 密钥（sk-mt-*）", "Issue New API Key (sk-mt-*)")}
        subtitle={tx("支持细粒度线路池绑定、消费预算上限与允许调用模型范围限制", "Configure routing tier, credit budget cap, RPM, concurrency & model scope")}
        footer={
          justGenerated ? (
            <Button onClick={() => setCreateOpen(false)}>{tx("我已复制保存", "Done")}</Button>
          ) : (
            <>
              <Button variant="secondary" onClick={() => setCreateOpen(false)}>{tx("取消", "Cancel")}</Button>
              <Button
                onClick={async () => {
                  const res = await apiRequest<{ plaintext_key: string }>(apiBase, "/api/v1/portal/keys", {
                    method: "POST",
                    token,
                    body: {
                      workspace_id: workspaceId,
                      name: kName.trim() || "API Key",
                      tier: kTier,
                      rpm_limit: kRPM,
                      max_concurrency: kConc,
                      quota_limit_micro: kQuotaCredits > 0 ? Math.round(kQuotaCredits * 1_000_000) : 0,
                      allowed_models: kAllowedModels,
                    },
                  });
                  setJustGenerated(res.plaintext_key);
                  onKeyCreated(res.plaintext_key);
                  setToast({ tone: "success", text: tx("API 密钥已签发并自动同步至接入指南！", "API Key issued!") });
                  await onRefresh();
                }}
              >
                {tx("立即生成密钥", "Generate Key")}
              </Button>
            </>
          )
        }
      >
        {justGenerated ? (
          <div className="space-y-3">
            <AlertBanner tone="warning">
              {tx("请立即复制保存以下明文密钥，关闭此弹窗后系统将只保留 SHA-256 哈希不可再次找回：", "Copy this key now — it will never be shown again:")}
            </AlertBanner>
            <CodeBlock code={justGenerated} copyLabel={tx("复制明文密钥", "Copy Key")} copiedLabel={tx("已复制", "Copied")} />
          </div>
        ) : (
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Input label={tx("密钥备注名称", "Key Label")} value={kName} onChange={(e) => setKName(e.target.value)} />
              <Select label={tx("绑定线路池", "Routing Pool Tier")} value={kTier} onChange={(e) => setKTier(e.target.value)}>
                <option value="official">{tx("官稳高可用池 (official)", "Official Direct")}</option>
                <option value="economy">{tx("峰谷性价比经济池 (economy)", "Economy Peak/Valley")}</option>
                <option value="community">{tx("社区共享低价池 (community · 强制脱敏)", "Community Shared")}</option>
              </Select>
            </div>
            <div className="grid grid-cols-3 gap-3">
              <Input label={tx("RPM 上限", "RPM Limit")} type="number" value={kRPM} onChange={(e) => setKRPM(Number(e.target.value))} />
              <Input label={tx("最大并发流", "Max Concurrency")} type="number" value={kConc} onChange={(e) => setKConc(Number(e.target.value))} />
              <Input label={tx("消费预算上限 (0=不限)", "Credit Cap (0=None)")} type="number" value={kQuotaCredits} onChange={(e) => setKQuotaCredits(Number(e.target.value))} />
            </div>
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-slate-600 dark:text-slate-300">
                {tx("限制可调用模型白名单（不选则允许调用全站全部模型）", "Allowed Models Whitelist (empty = all models)")}
              </div>
              <div className="flex max-h-28 flex-wrap gap-1.5 overflow-y-auto rounded-xl border border-slate-200 p-2.5 dark:border-slate-800">
                {models.slice(0, 14).map((m) => {
                  const sel = kAllowedModels.includes(m.id);
                  return (
                    <button
                      key={m.id}
                      type="button"
                      onClick={() =>
                        setKAllowedModels((prev) => (sel ? prev.filter((x) => x !== m.id) : [...prev, m.id]))
                      }
                      className={`cursor-pointer rounded-lg border px-2 py-1 font-mono text-[11px] font-medium transition ${
                        sel
                          ? "border-indigo-500 bg-indigo-50 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-200"
                          : "border-slate-200 bg-slate-50 text-slate-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-400"
                      }`}
                    >
                      {m.id}
                    </button>
                  );
                })}
              </div>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
