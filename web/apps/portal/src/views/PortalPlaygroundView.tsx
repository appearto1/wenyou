import React, { useEffect, useRef, useState } from "react";
import {
  AlertTriangle,
  Bot,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  Cpu,
  MessageSquare,
  Send,
  Sliders,
  Sparkles,
  Square,
  Trash2,
  User,
  Zap,
} from "lucide-react";
import { useI18n } from "@mtsec/i18n";
import { Badge, Button, EmptyState, Select } from "@mtsec/ui";
import type { ReadyChatModel, ToastSetter } from "../types";

interface ChatTurn {
  id: string;
  role: "user" | "assistant";
  content: string;
  reasoning?: string;
  model?: string;
  provider?: string;
  ttft_ms?: number;
  latency_ms?: number;
  streaming?: boolean;
  error?: {
    title: string;
    cause: string;
    suggestion: string;
    raw?: string;
  };
}

function parseThinkContent(raw: string): { reasoning: string; answer: string } {
  if (!raw) return { reasoning: "", answer: "" };
  const openIdx = raw.indexOf("<think>");
  if (openIdx < 0) return { reasoning: "", answer: raw };
  const closeIdx = raw.indexOf("</think>", openIdx + 7);
  if (closeIdx < 0) {
    return {
      reasoning: raw.slice(openIdx + 7).trim(),
      answer: raw.slice(0, openIdx).trim(),
    };
  }
  const reasoning = raw.slice(openIdx + 7, closeIdx).trim();
  const answer = (raw.slice(0, openIdx) + raw.slice(closeIdx + 8)).trim();
  return { reasoning, answer };
}

export function PortalPlaygroundView({
  apiBase,
  token,
  readyModels,
  initialModel,
  onClearInitialModel,
  onJumpToModels,
  setToast,
}: {
  apiBase: string;
  token: string;
  readyModels: ReadyChatModel[];
  initialModel?: string | null;
  onClearInitialModel?: () => void;
  onJumpToModels: () => void;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [selectedModel, setSelectedModel] = useState<string>("");
  const [systemPrompt, setSystemPrompt] = useState("你是 OwlayAI 猫头鹰智算助手，请给出精准、清晰且可直接执行的中文解答。");
  const [temperature, setTemperature] = useState(0.7);
  const [maxTokens, setMaxTokens] = useState(2048);
  const [showParams, setShowParams] = useState(false);

  const [turns, setTurns] = useState<ChatTurn[]>([]);
  const [input, setInput] = useState("");
  const [streaming, setStreaming] = useState(false);
  const [openThinkIds, setOpenThinkIds] = useState<Record<string, boolean>>({});
  const [copiedTurnId, setCopiedTurnId] = useState("");
  const abortRef = useRef<AbortController | null>(null);
  const bottomRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (initialModel && readyModels.some((m) => m.model_id === initialModel)) {
      setSelectedModel(initialModel);
      onClearInitialModel?.();
    } else if (!selectedModel && readyModels.length > 0) {
      setSelectedModel(readyModels[0].model_id);
    }
  }, [readyModels, initialModel, selectedModel, onClearInitialModel]);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [turns]);

  const activeMeta = readyModels.find((m) => m.model_id === selectedModel) || readyModels[0];

  async function sendMessage(overridePrompt?: string) {
    const prompt = (overridePrompt ?? input).trim();
    if (!prompt || streaming) return;
    if (!activeMeta) {
      setToast({ tone: "warning", text: tx("当前暂无就绪对话模型，请稍后重试", "No ready model available") });
      return;
    }

    const userTurn: ChatTurn = {
      id: `u_${Date.now()}`,
      role: "user",
      content: prompt,
    };
    const asstId = `a_${Date.now() + 1}`;
    const asstTurn: ChatTurn = {
      id: asstId,
      role: "assistant",
      content: "",
      reasoning: "",
      model: activeMeta.model_id,
      provider: activeMeta.provider_name,
      streaming: true,
    };

    const history = [...turns, userTurn]
      .filter((t) => !t.error && t.content.trim())
      .map((t) => ({ role: t.role, content: t.content }));

    setTurns((prev) => [...prev, userTurn, asstTurn]);
    if (!overridePrompt) setInput("");
    setStreaming(true);

    const ctrl = new AbortController();
    abortRef.current = ctrl;
    let accText = "";
    let accReason = "";

    try {
      const resp = await fetch(`${apiBase}/api/v1/portal/chat-stream`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({
          model: activeMeta.model_id,
          system_prompt: systemPrompt,
          messages: history,
          max_tokens: maxTokens,
          temperature,
        }),
        signal: ctrl.signal,
      });

      if (!resp.ok || !resp.body) {
        const errTxt = await resp.text();
        setTurns((prev) =>
          prev.map((t) =>
            t.id === asstId
              ? {
                  ...t,
                  streaming: false,
                  error: {
                    title: tx(`请求失败 (HTTP ${resp.status})`, `Request Failed (${resp.status})`),
                    cause: errTxt || tx("服务返回异常状态", "Unexpected upstream error"),
                    suggestion: tx("请切换其他就绪模型或稍后重试。", "Try another ready model or retry shortly."),
                  },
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

      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buf += decoder.decode(value, { stream: true });
        const lines = buf.split("\n");
        buf = lines.pop() || "";

        for (const rawLine of lines) {
          const line = rawLine.trim();
          if (!line) {
            currentEvent = "message";
            continue;
          }
          if (line.startsWith("event:")) {
            currentEvent = line.slice(6).trim();
            continue;
          }
          if (!line.startsWith("data:")) continue;
          const payloadStr = line.slice(5).trim();
          if (!payloadStr || payloadStr === "[DONE]") continue;
          try {
            const ev = JSON.parse(payloadStr);
            if (currentEvent === "meta") {
              setTurns((prev) =>
                prev.map((t) =>
                  t.id === asstId
                    ? { ...t, model: ev.model || t.model, provider: ev.provider || t.provider }
                    : t
                )
              );
            } else if (currentEvent === "reasoning") {
              const rChunk = ev.text ?? ev.reasoning ?? "";
              if (rChunk) accReason += rChunk;
              setTurns((prev) =>
                prev.map((t) =>
                  t.id === asstId
                    ? {
                        ...t,
                        reasoning: accReason,
                        ttft_ms: ev.ttft_ms || t.ttft_ms,
                      }
                    : t
                )
              );
            } else if (currentEvent === "delta") {
              if (ev.reasoning) accReason += ev.reasoning;
              const tChunk = ev.text ?? ev.content ?? "";
              if (tChunk) accText += tChunk;
              const parsed = parseThinkContent(accText);
              setTurns((prev) =>
                prev.map((t) =>
                  t.id === asstId
                    ? {
                        ...t,
                        content: parsed.answer,
                        reasoning: accReason || parsed.reasoning,
                        ttft_ms: ev.ttft_ms || t.ttft_ms,
                      }
                    : t
                )
              );
            } else if (currentEvent === "done") {
              const parsed = parseThinkContent(accText);
              setTurns((prev) =>
                prev.map((t) =>
                  t.id === asstId
                    ? {
                        ...t,
                        content: parsed.answer || ev.reply || t.content,
                        reasoning: accReason || parsed.reasoning || ev.reasoning || t.reasoning,
                        ttft_ms: ev.ttft_ms || t.ttft_ms,
                        latency_ms: ev.total_ms || ev.latency_ms || t.latency_ms,
                        streaming: false,
                      }
                    : t
                )
              );
            } else if (currentEvent === "error") {
              const diag = ev.diagnosis || {};
              setTurns((prev) =>
                prev.map((t) =>
                  t.id === asstId
                    ? {
                        ...t,
                        streaming: false,
                        error: {
                          title: diag.title || tx("上游模型调用受阻", "Upstream Inference Error"),
                          cause: diag.cause || ev.raw_body || tx("上游暂不可用", "Upstream unavailable"),
                          suggestion: diag.suggestion || tx("建议切换其他可用模型重新发送。", "Try switching to another live model."),
                          raw: ev.raw_body,
                        },
                      }
                    : t
                )
              );
            }
          } catch {
            // ignore non-JSON SSE heartbeat
          }
        }
      }
    } catch (err) {
      if ((err as Error).name !== "AbortError") {
        setTurns((prev) =>
          prev.map((t) =>
            t.id === asstId
              ? {
                  ...t,
                  streaming: false,
                  error: {
                    title: tx("流式连接中断", "Stream Interrupted"),
                    cause: err instanceof Error ? err.message : String(err),
                    suggestion: tx("请检查网络连接后重试。", "Check connection and retry."),
                  },
                }
              : t
          )
        );
      }
    } finally {
      setStreaming(false);
      setTurns((prev) => prev.map((t) => (t.id === asstId ? { ...t, streaming: false } : t)));
      abortRef.current = null;
    }
  }

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      {/* 左侧模型与推理控制列 */}
      <div className="space-y-4 lg:col-span-4 xl:col-span-3">
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="mb-3 flex items-center justify-between">
            <span className="flex items-center gap-1.5 text-xs font-bold text-slate-900 dark:text-white">
              <Zap className="h-3.5 w-3.5 text-indigo-500" />
              {tx("实时就绪模型选择", "Live Ready Models")}
            </span>
            <Badge dot tone={readyModels.length > 0 ? "emerald" : "amber"}>
              {readyModels.length} {tx("可用", "Live")}
            </Badge>
          </div>

          {readyModels.length === 0 ? (
            <div className="rounded-xl border border-dashed border-slate-200 p-4 text-center text-xs text-slate-500 dark:border-slate-800">
              {tx("当前中转站暂无已就绪的在线文本席位，请先查看模型广场。", "No live chat seats currently ready.")}
              <Button size="sm" variant="secondary" className="mt-3 w-full" onClick={onJumpToModels}>
                {tx("查看模型广场", "Browse Model Plaza")}
              </Button>
            </div>
          ) : (
            <div className="space-y-2.5">
              <Select value={selectedModel} onChange={(e) => setSelectedModel(e.target.value)}>
                {readyModels.map((m) => (
                  <option key={m.model_id} value={m.model_id}>
                    {m.model_id} ({m.provider_name})
                  </option>
                ))}
              </Select>

              {activeMeta && (
                <div className="rounded-xl border border-slate-200/80 bg-slate-50/80 p-3 text-[11px] dark:border-slate-800 dark:bg-slate-950">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-slate-700 dark:text-slate-200">{activeMeta.provider_name}</span>
                    <Badge tone={activeMeta.embedded_core ? "emerald" : "indigo"}>
                      {activeMeta.embedded_core ? tx("内置 Magpie 直驱", "Embedded Core") : activeMeta.tier}
                    </Badge>
                  </div>
                  <div className="mt-1.5 font-mono text-[10.5px] text-slate-400">
                    SSE Zero-Copy Stream · {tx("支持思考块折叠", "Think-block aware")}
                  </div>
                </div>
              )}
            </div>
          )}

          <div className="mt-4 border-t border-slate-100 pt-3 dark:border-slate-800">
            <button
              type="button"
              onClick={() => setShowParams((v) => !v)}
              className="flex w-full cursor-pointer items-center justify-between text-xs font-semibold text-slate-600 hover:text-indigo-600 dark:text-slate-300"
            >
              <span className="flex items-center gap-1.5">
                <Sliders className="h-3.5 w-3.5" /> {tx("推理参数与系统提示词", "Inference Parameters")}
              </span>
              {showParams ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
            </button>

            {showParams && (
              <div className="mt-3 space-y-3 text-xs">
                <div>
                  <div className="mb-1 flex justify-between text-[11px] text-slate-500">
                    <span>Temperature</span>
                    <span className="font-mono font-bold">{temperature}</span>
                  </div>
                  <input
                    type="range"
                    min={0}
                    max={1.5}
                    step={0.1}
                    value={temperature}
                    onChange={(e) => setTemperature(Number(e.target.value))}
                    className="w-full cursor-pointer accent-indigo-600"
                  />
                </div>
                <div>
                  <div className="mb-1 flex justify-between text-[11px] text-slate-500">
                    <span>Max Tokens</span>
                    <span className="font-mono font-bold">{maxTokens}</span>
                  </div>
                  <input
                    type="range"
                    min={256}
                    max={8192}
                    step={256}
                    value={maxTokens}
                    onChange={(e) => setMaxTokens(Number(e.target.value))}
                    className="w-full cursor-pointer accent-indigo-600"
                  />
                </div>
                <label className="block space-y-1">
                  <span className="text-[11px] font-medium text-slate-500">{tx("System Prompt 角色预设", "System Prompt")}</span>
                  <textarea
                    rows={3}
                    value={systemPrompt}
                    onChange={(e) => setSystemPrompt(e.target.value)}
                    className="w-full rounded-xl border border-slate-200 bg-slate-50 p-2 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
                  />
                </label>
              </div>
            )}
          </div>
        </div>

        {/* 快捷灵感提示卡片 */}
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="mb-2.5 flex items-center gap-1.5 text-xs font-bold text-slate-900 dark:text-white">
            <Sparkles className="h-3.5 w-3.5 text-violet-500" />
            {tx("一键快速实测指令", "Quick Prompt Starters")}
          </div>
          <div className="space-y-1.5">
            {[
              { lbl: tx("Go 并发限流器实现", "Go Rate Limiter"), text: "请用 Go 写出一个线程安全的令牌桶限流器，简洁高效并附简短注释。" },
              { lbl: tx("TS 类型体操精解", "TypeScript Types"), text: "用 3 个实用例子解释 TypeScript 条件类型与 infer 关键字的最佳实践。" },
              { lbl: tx("API 架构审查清单", "API Review"), text: "给我一份高并发 AI 网关上线前的 5 条核心稳定性检查清单。" },
              { lbl: tx("极速连通性打招呼", "Quick Ping"), text: "你好，请用两句话介绍你的模型能力，并确认当前流式输出正常。" },
            ].map((p) => (
              <button
                key={p.lbl}
                type="button"
                disabled={streaming}
                onClick={() => void sendMessage(p.text)}
                className="w-full cursor-pointer rounded-xl border border-slate-200/80 bg-slate-50/70 px-3 py-2 text-left text-xs font-medium text-slate-700 transition hover:border-indigo-300 hover:bg-indigo-50/50 hover:text-indigo-700 disabled:opacity-50 dark:border-slate-800 dark:bg-slate-950 dark:text-slate-300"
              >
                {p.lbl}
              </button>
            ))}
          </div>
        </div>
      </div>

      {/* 右侧沉浸式流式对话画布 */}
      <div className="flex h-[680px] flex-col overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs lg:col-span-8 xl:col-span-9 dark:border-slate-800 dark:bg-[#0E1118]">
        {/* 顶栏 */}
        <div className="flex items-center justify-between border-b border-slate-100 px-5 py-3.5 dark:border-slate-800">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-600 to-cyan-500 text-white shadow-xs">
              <MessageSquare className="h-4 w-4" />
            </div>
            <div>
              <div className="text-sm font-bold text-slate-900 dark:text-white">
                {activeMeta ? activeMeta.model_id : tx("OwlayAI 在线体验台", "OwlayAI Live Playground")}
              </div>
              <div className="text-[11px] text-slate-500">
                {tx("实时 SSE 流式直连 · 零正文留存隐私保护", "Live SSE Stream · Zero-Retention Privacy")}
              </div>
            </div>
          </div>
          <Button size="sm" variant="ghost" disabled={streaming || turns.length === 0} onClick={() => setTurns([])}>
            <Trash2 className="h-3.5 w-3.5" /> {tx("清空会话", "Clear")}
          </Button>
        </div>

        {/* 消息流 */}
        <div className="flex-1 space-y-4 overflow-y-auto px-5 py-5">
          {turns.length === 0 ? (
            <div className="flex h-full flex-col items-center justify-center text-center">
              <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br from-indigo-500/15 to-cyan-500/15 text-indigo-600 dark:text-indigo-300">
                <Bot className="h-7 w-7" />
              </div>
              <h3 className="mt-4 text-base font-bold text-slate-900 dark:text-white">
                {tx("立即在线体验 OwlayAI 全速流式推理", "Experience OwlayAI Live Streaming Inference")}
              </h3>
              <p className="mt-1.5 max-w-md text-xs leading-relaxed text-slate-500">
                {tx("支持多轮对话、实时首字节延迟（TTFT）遥测与深度思考过程折叠。点击左侧快捷指令或在下方输入任意问题即可开始！", "Supports multi-turn chat, live TTFT telemetry, and collapsible reasoning traces.")}
              </p>
            </div>
          ) : (
            turns.map((turn) => (
              <div key={turn.id} className={`flex gap-3 ${turn.role === "user" ? "justify-end" : "justify-start"}`}>
                {turn.role === "assistant" && (
                  <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-600 to-violet-600 text-white shadow-xs">
                    <Bot className="h-4 w-4" />
                  </div>
                )}

                <div
                  className={`max-w-[82%] space-y-2 rounded-2xl px-4 py-3 text-xs leading-relaxed ${
                    turn.role === "user"
                      ? "bg-indigo-600 text-white shadow-xs"
                      : "border border-slate-200/90 bg-slate-50/80 text-slate-800 dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100"
                  }`}
                >
                  {turn.reasoning && (
                    <div className="rounded-xl border border-violet-200/80 bg-violet-50/60 px-3 py-2 dark:border-violet-800/60 dark:bg-violet-950/30">
                      <button
                        type="button"
                        onClick={() => setOpenThinkIds((prev) => ({ ...prev, [turn.id]: !prev[turn.id] }))}
                        className="flex w-full cursor-pointer items-center justify-between text-[11px] font-semibold text-violet-700 dark:text-violet-300"
                      >
                        <span className="flex items-center gap-1.5">
                          <Cpu className="h-3 w-3" /> {tx("深度思考过程 (Reasoning)", "Reasoning Trace")}
                        </span>
                        {openThinkIds[turn.id] ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
                      </button>
                      {openThinkIds[turn.id] && (
                        <div className="mt-2 whitespace-pre-wrap font-mono text-[11px] text-violet-900/80 dark:text-violet-200/80">
                          {turn.reasoning}
                        </div>
                      )}
                    </div>
                  )}

                  {turn.error ? (
                    <div className="space-y-1.5 rounded-xl border border-rose-200 bg-rose-50/80 p-3 text-rose-800 dark:border-rose-800 dark:bg-rose-950/40 dark:text-rose-200">
                      <div className="flex items-center gap-1.5 font-bold">
                        <AlertTriangle className="h-3.5 w-3.5" /> {turn.error.title}
                      </div>
                      <div className="text-[11px]">{turn.error.cause}</div>
                      <div className="text-[11px] font-medium opacity-90">{tx("建议：", "Tip: ")}{turn.error.suggestion}</div>
                    </div>
                  ) : (
                    <div className="whitespace-pre-wrap break-words">
                      {turn.content || (turn.streaming ? tx("正在等待上游首字响应…", "Waiting for first token…") : "")}
                      {turn.streaming && <span className="ml-1 inline-block h-3.5 w-1.5 animate-pulse bg-indigo-500 align-middle" />}
                    </div>
                  )}

                  {turn.role === "assistant" && !turn.streaming && !turn.error && (
                    <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200/70 pt-2 text-[10.5px] text-slate-400 dark:border-slate-800">
                      <div className="flex flex-wrap items-center gap-2 font-mono">
                        <span>{turn.model}</span>
                        {turn.ttft_ms ? <span>· TTFT {turn.ttft_ms}ms</span> : null}
                        {turn.latency_ms ? <span>· {tx("总计", "Total")} {turn.latency_ms}ms</span> : null}
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          void navigator.clipboard?.writeText(turn.content);
                          setCopiedTurnId(turn.id);
                          setTimeout(() => setCopiedTurnId(""), 1400);
                        }}
                        className="inline-flex cursor-pointer items-center gap-1 text-slate-500 hover:text-indigo-600"
                      >
                        {copiedTurnId === turn.id ? <Check className="h-3 w-3 text-emerald-500" /> : <Copy className="h-3 w-3" />}
                        {copiedTurnId === turn.id ? tx("已复制", "Copied") : tx("复制", "Copy")}
                      </button>
                    </div>
                  )}
                </div>

                {turn.role === "user" && (
                  <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-slate-200 text-slate-700 dark:bg-slate-800 dark:text-slate-200">
                    <User className="h-4 w-4" />
                  </div>
                )}
              </div>
            ))
          )}
          <div ref={bottomRef} />
        </div>

        {/* 输入发送区 */}
        <div className="border-t border-slate-100 bg-slate-50/70 p-4 dark:border-slate-800 dark:bg-slate-950/60">
          <div className="flex items-end gap-2.5">
            <textarea
              rows={2}
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  void sendMessage();
                }
              }}
              placeholder={tx("输入你的问题，按 Enter 立即流式发送（Shift+Enter 换行）…", "Ask anything — Enter to stream, Shift+Enter for newline…")}
              className="flex-1 resize-none rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-900"
            />
            {streaming ? (
              <Button variant="danger" onClick={() => abortRef.current?.abort()}>
                <Square className="h-3.5 w-3.5" /> {tx("停止", "Stop")}
              </Button>
            ) : (
              <Button disabled={!input.trim() || readyModels.length === 0} onClick={() => void sendMessage()}>
                <Send className="h-3.5 w-3.5" /> {tx("发送", "Send")}
              </Button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
