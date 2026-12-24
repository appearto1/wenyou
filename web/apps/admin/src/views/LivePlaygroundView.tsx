import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  AlertTriangle,
  ArrowUpRight,
  Bot,
  Brain,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  Eraser,
  Loader2,
  MessageSquare,
  Plus,
  RefreshCw,
  Send,
  SlidersHorizontal,
  Sparkles,
  Square,
  User,
  Wrench,
  Zap,
} from "lucide-react";
import { apiRequest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import { Badge, Button, EmptyState } from "@mtsec/ui";
import { PluginIcon } from "./MarketplaceView";
import type {
  ErrorDiagnosis,
  MountedProviderView,
  ProviderAccount,
  ToastSetter,
} from "../types";

interface ChatTurn {
  id: string;
  role: "user" | "assistant";
  content: string;
  reasoning?: string;
  streaming?: boolean;
  meta?: {
    channel_name?: string;
    provider?: string;
    plugin?: string;
    model?: string;
    dialect?: string;
    translated?: boolean;
    resolved_url?: string;
    ttft_ms?: number;
    total_ms?: number;
    usage?: {
      prompt_tokens?: number;
      completion_tokens?: number;
      total_tokens?: number;
    };
  };
  error?: {
    status_code?: number;
    diagnosis?: ErrorDiagnosis;
    raw_body?: string;
  };
}

/** Lightweight clean formatter for assistant responses (fenced code blocks + inline code + paragraphs). */
function FormattedResponse({ text }: { text: string }) {
  const [copiedIdx, setCopiedIdx] = useState<number | null>(null);
  const segments = useMemo(() => {
    const out: Array<{ kind: "text" | "code"; lang?: string; body: string }> = [];
    const re = /```([a-zA-Z0-9_-]*)\n?([\s\S]*?)```/g;
    let last = 0;
    let m: RegExpExecArray | null;
    while ((m = re.exec(text)) !== null) {
      if (m.index > last) {
        out.push({ kind: "text", body: text.slice(last, m.index) });
      }
      out.push({ kind: "code", lang: m[1] || "code", body: m[2].replace(/\n$/, "") });
      last = m.index + m[0].length;
    }
    if (last < text.length) {
      out.push({ kind: "text", body: text.slice(last) });
    }
    return out;
  }, [text]);

  return (
    <div className="space-y-2.5 text-[13.5px] leading-relaxed text-slate-800 dark:text-slate-100">
      {segments.map((seg, idx) =>
        seg.kind === "code" ? (
          <div
            key={idx}
            className="overflow-hidden rounded-xl border border-slate-200/90 bg-slate-950 text-slate-100 dark:border-slate-700"
          >
            <div className="flex items-center justify-between border-b border-slate-800 bg-slate-900/90 px-3 py-1.5 text-[11px] text-slate-400">
              <span className="font-mono uppercase">{seg.lang}</span>
              <button
                type="button"
                onClick={() => {
                  void navigator.clipboard?.writeText(seg.body);
                  setCopiedIdx(idx);
                  setTimeout(() => setCopiedIdx(null), 1500);
                }}
                className="inline-flex cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 text-slate-300 transition hover:bg-slate-800 hover:text-white"
              >
                {copiedIdx === idx ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
                {copiedIdx === idx ? "已复制" : "复制"}
              </button>
            </div>
            <pre className="overflow-x-auto p-3.5 font-mono text-[12px] leading-6">{seg.body}</pre>
          </div>
        ) : (
          <div key={idx} className="whitespace-pre-wrap break-words">
            {seg.body}
          </div>
        )
      )}
    </div>
  );
}

/** Clean Chinese Error Diagnosis Card with optional collapsible raw JSON drawer (never dumps raw ugly blobs). */
export function ErrorDiagnosisCard({
  statusCode,
  diagnosis,
  rawBody,
  onAction,
}: {
  statusCode?: number;
  diagnosis?: ErrorDiagnosis;
  rawBody?: string;
  onAction?: (hint: string) => void;
}) {
  const { tx } = useI18n();
  const [showRaw, setShowRaw] = useState(false);

  const d: ErrorDiagnosis = diagnosis || {
    code: statusCode ? `HTTP_${statusCode}` : "ERROR",
    title: tx("请求调用未成功", "Request Failed"),
    detail: rawBody ? rawBody.slice(0, 180) : tx("上游接口返回异常。", "Upstream returned an error."),
    suggestion: tx("请重试或前往供应商账号池检查凭据与模型列表。", "Retry or check credentials in Providers."),
    action_hint: "retry",
  };

  const actionLabel =
    d.action_hint === "relogin"
      ? tx("前往重新登录", "Re-authenticate")
      : d.action_hint === "sync_models"
        ? tx("一键同步模型", "Sync Models")
        : d.action_hint === "checkin"
          ? tx("前往签到领积分", "Go Check-in")
          : d.action_hint === "add_seat"
            ? tx("去扩充账号池", "Add Account")
            : tx("重新尝试", "Retry");

  return (
    <div className="rounded-xl border border-rose-200/90 bg-rose-50/70 p-3.5 text-xs dark:border-rose-900/70 dark:bg-rose-950/30">
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-start gap-2.5">
          <div className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-rose-100 text-rose-600 dark:bg-rose-900/60 dark:text-rose-300">
            <AlertTriangle className="h-3.5 w-3.5" />
          </div>
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-semibold text-rose-900 dark:text-rose-100">{d.title}</span>
              {d.code && (
                <span className="rounded bg-rose-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-rose-700 dark:bg-rose-900/70 dark:text-rose-200">
                  {d.code}
                </span>
              )}
              {statusCode ? (
                <span className="font-mono text-[10px] text-rose-500">HTTP {statusCode}</span>
              ) : null}
            </div>
            <p className="leading-relaxed text-rose-800/90 dark:text-rose-200/90">{d.detail}</p>
            <div className="flex items-center gap-1.5 pt-0.5 text-[11px] font-medium text-slate-700 dark:text-slate-300">
              <Wrench className="h-3 w-3 text-indigo-500" />
              <span>{tx("处理建议：", "Suggestion: ")}{d.suggestion}</span>
            </div>
          </div>
        </div>

        {onAction && (
          <Button
            size="sm"
            variant="secondary"
            onClick={() => onAction(d.action_hint || "retry")}
            className="shrink-0"
          >
            {actionLabel}
          </Button>
        )}
      </div>

      {rawBody && (
        <div className="mt-2.5 border-t border-rose-200/70 pt-2 dark:border-rose-900/60">
          <button
            type="button"
            onClick={() => setShowRaw((v) => !v)}
            className="inline-flex cursor-pointer items-center gap-1 text-[11px] font-medium text-rose-600 hover:underline dark:text-rose-300"
          >
            {showRaw ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
            {showRaw ? tx("收起原始返回报文", "Hide Raw Response") : tx("查看原始返回报文（仅供研发排查）", "Inspect Raw Payload")}
          </button>
          {showRaw && (
            <pre className="mt-2 max-h-40 overflow-auto rounded-lg bg-slate-950 p-2.5 font-mono text-[11px] text-slate-300">
              {rawBody}
            </pre>
          )}
        </div>
      )}
    </div>
  );
}

export function LivePlaygroundView({
  apiBase,
  adminToken,
  providers,
  initialChannelId,
  initialModel,
  onClearInitialTarget,
  onJumpToProviders,
  onRefreshAll,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  providers: MountedProviderView[];
  initialChannelId?: string | null;
  initialModel?: string | null;
  onClearInitialTarget?: () => void;
  onJumpToProviders: (pluginId?: string) => void;
  onRefreshAll: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();

  // Flatten all enabled real accounts grouped with their provider metadata
  const connectedSeats = useMemo(() => {
    const out: Array<{ view: MountedProviderView; account: ProviderAccount }> = [];
    for (const v of providers) {
      for (const acc of v.accounts || []) {
        if (acc.enabled) {
          out.push({ view: v, account: acc });
        }
      }
    }
    return out;
  }, [providers]);

  const [selectedChannelId, setSelectedChannelId] = useState<string>("");
  const [selectedModel, setSelectedModel] = useState<string>("");
  const [systemPrompt, setSystemPrompt] = useState<string>("");
  const [maxTokens, setMaxTokens] = useState<number>(2048);
  const [temperature, setTemperature] = useState<number>(0.7);
  const [showParams, setShowParams] = useState<boolean>(false);
  const [syncingModels, setSyncingModels] = useState<boolean>(false);

  const [turns, setTurns] = useState<ChatTurn[]>([]);
  const [draft, setDraft] = useState<string>("");
  const [streaming, setStreaming] = useState<boolean>(false);
  const [openThinkingIds, setOpenThinkingIds] = useState<Record<string, boolean>>({});
  const abortRef = useRef<AbortController | null>(null);
  const scrollRef = useRef<HTMLDivElement | null>(null);

  const activeSeat = useMemo(() => {
    if (!connectedSeats.length) return null;
    return connectedSeats.find((s) => s.account.id === selectedChannelId) || connectedSeats[0];
  }, [connectedSeats, selectedChannelId]);

  const availableModels = useMemo(() => {
    if (!activeSeat) return [];
    const fromMappings = Object.keys(activeSeat.account.model_mappings || {}).filter((m) => m && m !== "*");
    if (fromMappings.length > 0) return fromMappings;
    return (activeSeat.view.provider.models || []).filter((m) => m && m !== "*");
  }, [activeSeat]);

  // Honor jump-from-provider-seat selection
  useEffect(() => {
    if (initialChannelId) {
      setSelectedChannelId(initialChannelId);
      if (initialModel) setSelectedModel(initialModel);
      onClearInitialTarget?.();
    }
  }, [initialChannelId, initialModel]);

  // Keep selected model valid when switching seat
  useEffect(() => {
    if (!activeSeat) return;
    if (!selectedChannelId) setSelectedChannelId(activeSeat.account.id);
    if (!availableModels.includes(selectedModel)) {
      const preferred =
        availableModels.find((m) => /deepseek-v4\.1-flash|deepseek-v4|claude-sonnet|glm-4|qwen3/i.test(m)) ||
        availableModels[0] ||
        "";
      setSelectedModel(preferred);
    }
  }, [activeSeat?.account.id, availableModels.join(",")]);

  useEffect(() => {
    scrollRef.current?.scrollTo({ top: scrollRef.current.scrollHeight, behavior: "smooth" });
  }, [turns]);

  async function syncActiveModels() {
    if (!activeSeat) return;
    setSyncingModels(true);
    try {
      const res = await apiRequest<any>(apiBase, `/api/v1/admin/channels/${activeSeat.account.id}/sync-models`, {
        method: "POST",
        adminToken,
      });
      setToast({
        tone: "success",
        text: tx(
          `已从真实 Magpie 插件同步 ${res.count ?? (res.models?.length || 0)} 个实时模型！`,
          `Synced ${res.count ?? 0} live models!`
        ),
      });
      await onRefreshAll();
    } catch (err) {
      setToast({
        tone: "danger",
        text: err instanceof Error ? err.message : tx("模型同步失败", "Model sync failed"),
      });
    } finally {
      setSyncingModels(false);
    }
  }

  function stopStreaming() {
    abortRef.current?.abort();
    abortRef.current = null;
    setStreaming(false);
  }

  async function sendMessage(overrideText?: string) {
    const content = (overrideText ?? draft).trim();
    if (!content || !activeSeat || streaming) return;

    const userTurn: ChatTurn = {
      id: `u_${Date.now()}`,
      role: "user",
      content,
    };
    const asstId = `a_${Date.now() + 1}`;
    const asstTurn: ChatTurn = {
      id: asstId,
      role: "assistant",
      content: "",
      reasoning: "",
      streaming: true,
      meta: {
        channel_name: activeSeat.account.name,
        provider: activeSeat.view.provider.name,
        plugin: activeSeat.account.plugin_package || activeSeat.view.provider.package,
        model: selectedModel,
      },
    };

    const historyPayload = [
      ...turns
        .filter((t) => !t.error && (t.content || t.role === "user"))
        .map((t) => ({ role: t.role, content: t.content })),
      { role: "user", content },
    ];

    setTurns((prev) => [...prev, userTurn, asstTurn]);
    if (!overrideText) setDraft("");
    setStreaming(true);

    const ctrl = new AbortController();
    abortRef.current = ctrl;

    try {
      const resp = await fetch(`${apiBase}/api/v1/admin/channels/${activeSeat.account.id}/chat-stream`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Admin-Token": adminToken,
        },
        body: JSON.stringify({
          model: selectedModel,
          system_prompt: systemPrompt.trim(),
          messages: historyPayload,
          max_tokens: maxTokens,
          temperature,
        }),
        signal: ctrl.signal,
      });

      if (!resp.ok || !resp.body) {
        const rawErr = await resp.text().catch(() => "无法建立 SSE 流式连接");
        setTurns((prev) =>
          prev.map((t) =>
            t.id === asstId
              ? {
                  ...t,
                  streaming: false,
                  error: { status_code: resp.status, raw_body: rawErr },
                }
              : t
          )
        );
        return;
      }

      const reader = resp.body.getReader();
      const decoder = new TextDecoder();
      let buf = "";
      let currentEvent = "message";

      const handleEvent = (evName: string, dataRaw: string) => {
        let data: any;
        try {
          data = JSON.parse(dataRaw);
        } catch {
          return;
        }
        if (evName === "meta") {
          setTurns((prev) =>
            prev.map((t) => (t.id === asstId ? { ...t, meta: { ...t.meta, ...data } } : t))
          );
        } else if (evName === "delta") {
          setTurns((prev) =>
            prev.map((t) =>
              t.id === asstId
                ? {
                    ...t,
                    content: t.content + String(data.text || ""),
                    meta: data.ttft_ms ? { ...t.meta, ttft_ms: data.ttft_ms } : t.meta,
                  }
                : t
            )
          );
        } else if (evName === "reasoning") {
          setTurns((prev) =>
            prev.map((t) =>
              t.id === asstId
                ? {
                    ...t,
                    reasoning: (t.reasoning || "") + String(data.text || ""),
                    meta: data.ttft_ms ? { ...t.meta, ttft_ms: data.ttft_ms } : t.meta,
                  }
                : t
            )
          );
        } else if (evName === "done") {
          setTurns((prev) =>
            prev.map((t) =>
              t.id === asstId
                ? {
                    ...t,
                    streaming: false,
                    meta: {
                      ...t.meta,
                      ttft_ms: data.ttft_ms || t.meta?.ttft_ms,
                      total_ms: data.total_ms,
                      usage: data.usage,
                      resolved_url: data.resolved_url || t.meta?.resolved_url,
                      dialect: data.dialect || t.meta?.dialect,
                      translated: data.translated,
                    },
                  }
                : t
            )
          );
        } else if (evName === "error") {
          setTurns((prev) =>
            prev.map((t) =>
              t.id === asstId
                ? {
                    ...t,
                    streaming: false,
                    error: {
                      status_code: data.status_code,
                      diagnosis: data.diagnosis,
                      raw_body: data.raw_body,
                    },
                  }
                : t
            )
          );
        }
      };

      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        buf += decoder.decode(value, { stream: true });
        const lines = buf.split(/\r?\n/);
        buf = lines.pop() || "";
        for (const rawLine of lines) {
          const line = rawLine.trim();
          if (!line) {
            currentEvent = "message";
            continue;
          }
          if (line.startsWith("event:")) {
            currentEvent = line.slice(6).trim();
          } else if (line.startsWith("data:")) {
            handleEvent(currentEvent, line.slice(5).trim());
          }
        }
      }

      // Ensure streaming flag clears even if upstream closed before `done`
      setTurns((prev) => prev.map((t) => (t.id === asstId ? { ...t, streaming: false } : t)));
    } catch (err: any) {
      if (err?.name === "AbortError") {
        setTurns((prev) => prev.map((t) => (t.id === asstId ? { ...t, streaming: false } : t)));
      } else {
        setTurns((prev) =>
          prev.map((t) =>
            t.id === asstId
              ? {
                  ...t,
                  streaming: false,
                  error: {
                    status_code: 0,
                    raw_body: err instanceof Error ? err.message : String(err),
                  },
                }
              : t
          )
        );
      }
    } finally {
      abortRef.current = null;
      setStreaming(false);
    }
  }

  function handleDiagnosisAction(hint: string) {
    if (!activeSeat) return;
    if (hint === "sync_models") {
      void syncActiveModels();
    } else if (hint === "relogin" || hint === "checkin" || hint === "add_seat") {
      onJumpToProviders(activeSeat.view.provider.plugin_id);
    } else {
      const lastUser = [...turns].reverse().find((t) => t.role === "user");
      if (lastUser) void sendMessage(lastUser.content);
    }
  }

  const quickPresets = [
    {
      label: tx("极速连通自检", "Quick Health Check"),
      prompt: "请用一句简短中文回复，并说明你是哪款模型，验证 OwlayAI 猫头鹰智算中心 Magpie 插件通道已通。",
    },
    {
      label: tx("代码与推理实测", "Coding & Reasoning"),
      prompt: "用 Go 写一个并发安全的令牌桶限流器（20 行以内），并给出一行使用说明。",
    },
    {
      label: tx("多轮上下文测试", "Context Follow-up"),
      prompt: "把刚才回答的核心要点提炼成 3 条不超过 15 字的中文结论。",
    },
  ];

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-[300px_minmax(0,1fr)]">
      {/* 左侧：真实连通账号与模型控制台 */}
      <div className="flex flex-col gap-4">
        <div className="rounded-2xl border border-slate-200/80 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="mb-3 flex items-center justify-between">
            <div>
              <div className="text-[13px] font-semibold text-slate-900 dark:text-white">
                {tx("真实可用通道", "Live Supply Seats")}
              </div>
              <div className="text-[11px] text-slate-500">
                {tx("所有请求直走 Magpie 插件真实流式通道", "Direct live SSE via Magpie Plugin Host v2.1")}
              </div>
            </div>
            <Badge tone={connectedSeats.length > 0 ? "emerald" : "amber"}>
              {connectedSeats.length} {tx("在线", "live")}
            </Badge>
          </div>

          {connectedSeats.length === 0 ? (
            <div className="rounded-xl border border-dashed border-slate-300 bg-slate-50 p-4 text-center text-xs dark:border-slate-700 dark:bg-slate-900/50">
              <div className="font-medium text-slate-700 dark:text-slate-200">
                {tx("尚未登录任何真实供应商账号", "No live provider seats yet")}
              </div>
              <p className="mt-1 text-[11px] text-slate-500">
                {tx("请先在供应商工作台登录 WorkBuddy / ZCode / Qoder 或启用免费通道。", "Sign in to a Magpie plugin first.")}
              </p>
              <Button size="sm" className="mt-3 w-full" onClick={() => onJumpToProviders()}>
                <Plus className="h-3.5 w-3.5" /> {tx("前往登录供应商账号", "Go Sign In")}
              </Button>
            </div>
          ) : (
            <div className="max-h-[260px] space-y-1.5 overflow-y-auto pr-0.5">
              {connectedSeats.map(({ view, account }) => {
                const selected = activeSeat?.account.id === account.id;
                const isZenPublic = account.plugin_id === "magpie-community-opencode-zen-free-auth";
                return (
                  <button
                    key={account.id}
                    type="button"
                    onClick={() => setSelectedChannelId(account.id)}
                    className={`flex w-full cursor-pointer items-center gap-2.5 rounded-xl border p-2.5 text-left transition ${
                      selected
                        ? "border-indigo-500/70 bg-indigo-50/70 shadow-xs dark:border-indigo-500/60 dark:bg-indigo-500/15"
                        : "border-slate-200/70 bg-white hover:border-slate-300 hover:bg-slate-50 dark:border-slate-800 dark:bg-slate-900/50 dark:hover:border-slate-700"
                    }`}
                  >
                    <PluginIcon
                      icon={view.provider.icon}
                      iconSlug={view.provider.icon_slug}
                      name={view.provider.name}
                      size={32}
                    />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-xs font-semibold text-slate-900 dark:text-white">
                        {account.name}
                      </div>
                      <div className="mt-0.5 flex items-center gap-1.5 text-[10.5px] text-slate-500">
                        <span className="inline-flex h-1.5 w-1.5 rounded-full bg-emerald-500" />
                        <span className="truncate">
                          {isZenPublic ? tx("免费公共直连", "Free Public") : account.auth_identity || account.auth_type}
                        </span>
                      </div>
                    </div>
                  </button>
                );
              })}
            </div>
          )}

          <button
            type="button"
            onClick={() => onJumpToProviders()}
            className="mt-3 flex w-full cursor-pointer items-center justify-center gap-1.5 rounded-xl border border-dashed border-slate-300 py-2 text-xs font-medium text-slate-600 transition hover:border-indigo-400 hover:bg-indigo-50/40 hover:text-indigo-600 dark:border-slate-700 dark:text-slate-300 dark:hover:border-indigo-500"
          >
            <Plus className="h-3.5 w-3.5" /> {tx("登录更多 Magpie 供应商账号", "Sign in another Magpie provider")}
          </button>
        </div>

        {/* 模型选择与实时同步 */}
        {activeSeat && (
          <div className="rounded-2xl border border-slate-200/80 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-[#0E1118]">
            <div className="mb-2.5 flex items-center justify-between">
              <span className="text-[12.5px] font-semibold text-slate-900 dark:text-white">
                {tx("目标推理模型", "Target Model")}
              </span>
              <button
                type="button"
                disabled={syncingModels}
                onClick={() => void syncActiveModels()}
                className="inline-flex cursor-pointer items-center gap-1 text-[11px] font-medium text-indigo-600 hover:underline disabled:opacity-50 dark:text-indigo-400"
              >
                <RefreshCw className={`h-3 w-3 ${syncingModels ? "animate-spin" : ""}`} />
                {tx("同步实时模型", "Sync Live")}
              </button>
            </div>

            <select
              value={selectedModel}
              onChange={(e) => setSelectedModel(e.target.value)}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-xs font-medium text-slate-800 outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100"
            >
              {availableModels.map((m) => (
                <option key={m} value={m}>
                  {m}
                </option>
              ))}
            </select>

            <div className="mt-2.5 flex flex-wrap gap-1.5">
              {availableModels.slice(0, 6).map((m) => (
                <button
                  key={m}
                  type="button"
                  onClick={() => setSelectedModel(m)}
                  className={`cursor-pointer rounded-lg px-2 py-1 font-mono text-[10.5px] transition ${
                    selectedModel === m
                      ? "bg-indigo-600 font-semibold text-white"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200/80 dark:bg-slate-800 dark:text-slate-300"
                  }`}
                >
                  {m}
                </button>
              ))}
            </div>

            {/* 推理参数折叠区 */}
            <div className="mt-4 border-t border-slate-100 pt-3 dark:border-slate-800">
              <button
                type="button"
                onClick={() => setShowParams((v) => !v)}
                className="flex w-full cursor-pointer items-center justify-between text-xs font-medium text-slate-600 hover:text-slate-900 dark:text-slate-300"
              >
                <span className="inline-flex items-center gap-1.5">
                  <SlidersHorizontal className="h-3.5 w-3.5 text-slate-400" />
                  {tx("系统提示词与采样参数", "System Prompt & Params")}
                </span>
                {showParams ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
              </button>

              {showParams && (
                <div className="mt-3 space-y-3 text-xs">
                  <div>
                    <label className="mb-1 block text-[11px] font-medium text-slate-500">
                      System Prompt
                    </label>
                    <textarea
                      rows={3}
                      value={systemPrompt}
                      onChange={(e) => setSystemPrompt(e.target.value)}
                      placeholder={tx("可选：设定角色或回复风格...", "Optional system instruction...")}
                      className="w-full rounded-xl border border-slate-200 bg-slate-50 p-2.5 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
                    />
                  </div>
                  <div className="grid grid-cols-2 gap-2.5">
                    <div>
                      <label className="mb-1 flex justify-between text-[11px] text-slate-500">
                        <span>Temperature</span>
                        <span className="font-mono font-semibold text-slate-700 dark:text-slate-200">{temperature}</span>
                      </label>
                      <input
                        type="range"
                        min={0}
                        max={1.5}
                        step={0.1}
                        value={temperature}
                        onChange={(e) => setTemperature(Number(e.target.value))}
                        className="w-full accent-indigo-600"
                      />
                    </div>
                    <div>
                      <label className="mb-1 block text-[11px] text-slate-500">Max Tokens</label>
                      <input
                        type="number"
                        min={64}
                        max={16384}
                        step={128}
                        value={maxTokens}
                        onChange={(e) => setMaxTokens(Number(e.target.value) || 2048)}
                        className="w-full rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 font-mono text-xs dark:border-slate-700 dark:bg-slate-950"
                      />
                    </div>
                  </div>
                </div>
              )}
            </div>
          </div>
        )}
      </div>

      {/* 右侧：实时流式对话画布 */}
      <div className="flex min-h-[640px] flex-col overflow-hidden rounded-2xl border border-slate-200/80 bg-white shadow-xs dark:border-slate-800 dark:bg-[#0E1118]">
        {/* 顶部运行态上下文栏 */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200/80 bg-slate-50/70 px-5 py-3 dark:border-slate-800 dark:bg-slate-900/50">
          <div className="flex min-w-0 items-center gap-2.5">
            {activeSeat ? (
              <>
                <PluginIcon
                  icon={activeSeat.view.provider.icon}
                  iconSlug={activeSeat.view.provider.icon_slug}
                  name={activeSeat.view.provider.name}
                  size={34}
                />
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-[13px] font-semibold text-slate-900 dark:text-white">
                      {activeSeat.account.name}
                    </span>
                    <Badge tone="indigo">{selectedModel || tx("未选模型", "No model")}</Badge>
                    <Badge dot tone="emerald">{tx("SSE 原生流式", "Live SSE")}</Badge>
                  </div>
                  <div className="truncate font-mono text-[10.5px] text-slate-400">
                    {activeSeat.account.plugin_package || activeSeat.view.provider.package} · {activeSeat.account.base_url}
                  </div>
                </div>
              </>
            ) : (
              <span className="text-xs font-medium text-slate-500">{tx("请先在左侧选择或登录供应商通道", "Select a live provider seat")}</span>
            )}
          </div>

          <div className="flex items-center gap-2">
            {turns.length > 0 && (
              <Button size="sm" variant="ghost" onClick={() => setTurns([])} disabled={streaming}>
                <Eraser className="h-3.5 w-3.5" /> {tx("清空会话", "Clear")}
              </Button>
            )}
            {activeSeat && (
              <Button
                size="sm"
                variant="secondary"
                onClick={() => onJumpToProviders(activeSeat.view.provider.plugin_id)}
              >
                {tx("管理席位", "Manage Seat")} <ArrowUpRight className="h-3.5 w-3.5" />
              </Button>
            )}
          </div>
        </div>

        {/* 对话消息流 */}
        <div ref={scrollRef} className="flex-1 space-y-5 overflow-y-auto px-6 py-5">
          {turns.length === 0 ? (
            <div className="flex h-full min-h-[380px] flex-col items-center justify-center text-center">
              <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-md shadow-indigo-500/20">
                <Sparkles className="h-6 w-6" />
              </div>
              <h2 className="mt-4 text-base font-semibold text-slate-900 dark:text-white">
                {tx("OwlayAI 智算对话实测台", "OwlayAI Live Inference Playground")}
              </h2>
              <p className="mt-1.5 max-w-md text-xs leading-relaxed text-slate-500">
                {tx(
                  "直接通过真实的 Magpie 社区插件引擎（auth.loader + loader.fetch + 自动协议转译与强制流式适配）进行端到端实时对话验证。",
                  "Stream live tokens end-to-end through real Magpie community plugins with automatic stream & dialect adaptation."
                )}
              </p>

              {activeSeat && (
                <div className="mt-6 grid w-full max-w-xl grid-cols-1 gap-2.5 sm:grid-cols-3">
                  {quickPresets.map((p) => (
                    <button
                      key={p.label}
                      type="button"
                      onClick={() => void sendMessage(p.prompt)}
                      className="cursor-pointer rounded-xl border border-slate-200/90 bg-slate-50/70 p-3 text-left transition hover:border-indigo-400 hover:bg-indigo-50/50 dark:border-slate-800 dark:bg-slate-900/60 dark:hover:border-indigo-500/60"
                    >
                      <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-800 dark:text-slate-100">
                        <Zap className="h-3.5 w-3.5 text-indigo-500" />
                        {p.label}
                      </div>
                      <p className="mt-1 line-clamp-2 text-[11px] leading-relaxed text-slate-500">
                        {p.prompt}
                      </p>
                    </button>
                  ))}
                </div>
              )}
            </div>
          ) : (
            turns.map((turn) =>
              turn.role === "user" ? (
                <div key={turn.id} className="flex justify-end gap-3">
                  <div className="max-w-[78%] rounded-2xl rounded-tr-sm bg-indigo-600 px-4 py-2.5 text-[13.5px] leading-relaxed text-white shadow-xs">
                    <div className="whitespace-pre-wrap break-words">{turn.content}</div>
                  </div>
                  <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                    <User className="h-4 w-4" />
                  </div>
                </div>
              ) : (
                <div key={turn.id} className="flex items-start gap-3">
                  <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600 dark:bg-indigo-500/20 dark:text-indigo-300">
                    {turn.streaming ? <Loader2 className="h-4 w-4 animate-spin" /> : <Bot className="h-4 w-4" />}
                  </div>
                  <div className="min-w-0 max-w-[85%] flex-1 space-y-2">
                    {/* 深度思考折叠块 */}
                    {turn.reasoning && (
                      <div className="rounded-xl border border-violet-200/70 bg-violet-50/50 px-3.5 py-2.5 text-xs dark:border-violet-900/60 dark:bg-violet-950/20">
                        <button
                          type="button"
                          onClick={() =>
                            setOpenThinkingIds((prev) => ({ ...prev, [turn.id]: !(prev[turn.id] ?? true) }))
                          }
                          className="flex w-full cursor-pointer items-center justify-between font-medium text-violet-700 dark:text-violet-300"
                        >
                          <span className="inline-flex items-center gap-1.5">
                            <Brain className="h-3.5 w-3.5" />
                            {turn.streaming && !turn.content
                              ? tx("模型正在深度思考…", "Thinking…")
                              : tx("深度思考过程", "Reasoning Trace")}
                          </span>
                          {(openThinkingIds[turn.id] ?? false) ? (
                            <ChevronDown className="h-3.5 w-3.5" />
                          ) : (
                            <ChevronRight className="h-3.5 w-3.5" />
                          )}
                        </button>
                        {(openThinkingIds[turn.id] ?? (turn.streaming && !turn.content)) && (
                          <div className="mt-2 whitespace-pre-wrap border-t border-violet-200/60 pt-2 font-mono text-[11.5px] leading-relaxed text-violet-900/80 dark:border-violet-900/50 dark:text-violet-200/80">
                            {turn.reasoning}
                          </div>
                        )}
                      </div>
                    )}

                    {/* 正文或错误诊断 */}
                    {turn.error ? (
                      <ErrorDiagnosisCard
                        statusCode={turn.error.status_code}
                        diagnosis={turn.error.diagnosis}
                        rawBody={turn.error.raw_body}
                        onAction={handleDiagnosisAction}
                      />
                    ) : (
                      <div className="rounded-2xl rounded-tl-sm border border-slate-200/80 bg-slate-50/70 px-4 py-3 dark:border-slate-800 dark:bg-slate-900/70">
                        {turn.content ? (
                          <FormattedResponse text={turn.content} />
                        ) : turn.streaming ? (
                          <div className="flex items-center gap-2 text-xs text-slate-400">
                            <span className="inline-flex h-2 w-2 animate-pulse rounded-full bg-indigo-500" />
                            {tx("正在连接 Magpie 插件流式上游…", "Streaming from Magpie plugin…")}
                          </div>
                        ) : (
                          <span className="text-xs text-slate-400">{tx("（上游未返回文本内容）", "(Empty response)")}</span>
                        )}
                      </div>
                    )}

                    {/* 实测遥测元数据条 */}
                    {turn.meta && !turn.error && (
                      <div className="flex flex-wrap items-center gap-2 px-1 font-mono text-[10.5px] text-slate-400 tabular-nums">
                        {turn.meta.dialect === "embedded_magpie_core" && (
                          <span className="rounded bg-emerald-50 px-1.5 py-0.5 font-sans font-semibold text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300">
                            {tx("内置 Magpie 核心直驱", "Embedded Magpie Core")}
                          </span>
                        )}
                        {turn.meta.model && <span>{turn.meta.model}</span>}
                        {turn.meta.ttft_ms ? (
                          <span className="text-emerald-600 dark:text-emerald-400">TTFT {turn.meta.ttft_ms}ms</span>
                        ) : null}
                        {turn.meta.total_ms ? <span>Total {turn.meta.total_ms}ms</span> : null}
                        {turn.meta.usage?.total_tokens ? (
                          <span>
                            {turn.meta.usage.prompt_tokens || 0} in / {turn.meta.usage.completion_tokens || 0} out
                          </span>
                        ) : null}
                        {turn.meta.translated && (
                          <span className="rounded bg-indigo-50 px-1.5 py-0.5 text-indigo-600 dark:bg-indigo-950/60 dark:text-indigo-300">
                            {tx("已自动协议转译 → ", "Auto-translated → ")}{turn.meta.dialect}
                          </span>
                        )}
                        {turn.meta.resolved_url && (
                          <span className="truncate max-w-[280px] opacity-75" title={turn.meta.resolved_url}>
                            {turn.meta.resolved_url}
                          </span>
                        )}
                      </div>
                    )}
                  </div>
                </div>
              )
            )
          )}
        </div>

        {/* 底部输入框 */}
        <div className="border-t border-slate-200/80 bg-white p-4 dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-end gap-2.5 rounded-2xl border border-slate-200 bg-slate-50/70 p-2.5 focus-within:border-indigo-500 focus-within:bg-white dark:border-slate-700/90 dark:bg-slate-900/70 dark:focus-within:bg-slate-950">
            <textarea
              rows={2}
              value={draft}
              disabled={!activeSeat || streaming}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  void sendMessage();
                }
              }}
              placeholder={
                activeSeat
                  ? tx(`向 ${selectedModel || activeSeat.account.name} 发送实时测试消息（Enter 发送，Shift+Enter 换行）…`, `Message ${selectedModel || activeSeat.account.name}…`)
                  : tx("请先在左侧选择或登录真实账号席位…", "Sign in a real seat first…")
              }
              className="max-h-40 flex-1 resize-none bg-transparent px-1.5 py-1 text-[13.5px] leading-relaxed text-slate-900 outline-none placeholder:text-slate-400 dark:text-white"
            />
            {streaming ? (
              <Button variant="danger" size="sm" onClick={stopStreaming} className="h-9 shrink-0 px-3.5">
                <Square className="h-3.5 w-3.5 fill-current" /> {tx("停止", "Stop")}
              </Button>
            ) : (
              <Button
                size="sm"
                disabled={!activeSeat || !draft.trim()}
                onClick={() => void sendMessage()}
                className="h-9 shrink-0 px-4"
              >
                <Send className="h-3.5 w-3.5" /> {tx("发送", "Send")}
              </Button>
            )}
          </div>
          <div className="mt-2 flex items-center justify-between px-1 text-[11px] text-slate-400">
            <span className="inline-flex items-center gap-1.5">
              <MessageSquare className="h-3 w-3" />
              {tx("此实测台直连真实 Magpie 插件（自动兼容流式-only 上游与 Anthropic/OpenAI 多方言），不消耗租户钱包。", "Streams live through Magpie Plugin Host v2.1 without billing tenant wallets.")}
            </span>
          </div>
        </div>
      </div>
    </div>
  );
}
