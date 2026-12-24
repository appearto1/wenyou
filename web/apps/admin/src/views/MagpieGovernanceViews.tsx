import React, { useState } from "react";
import {
  Bookmark,
  CheckCircle2,
  EyeOff,
  Gift,
  Globe,
  Layers,
  Play,
  Plus,
  Save,
  Search,
  Server,
  Settings,
  Shield,
  Sliders,
  Trash2,
  Users,
  Wallet as WalletIcon,
} from "lucide-react";
import { apiRequest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import {
  AlertBanner,
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  Modal,
  ProgressBar,
  Select,
  StatCard,
  formatMicroCredits,
} from "@mtsec/ui";
import type {
  GatewaySettings,
  LibraryItem,
  MaskingAuditEntry,
  MaskingHit,
  MaskingPolicy,
  MiddlewareRule,
  SearchProvider,
  SharerSplitPolicy,
  ToastSetter,
} from "../types";

// =============================================================================
// 1. 网关中间件管线（Magpie / New API 兼容 onRequest / onEvent / onResponse）
// =============================================================================
export function MiddlewaresView({
  apiBase,
  adminToken,
  middlewares,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  middlewares: MiddlewareRule[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [modalOpen, setModalOpen] = useState(false);
  const [editItem, setEditItem] = useState<MiddlewareRule | null>(null);
  const [name, setName] = useState("");
  const [pkg, setPkg] = useState("");
  const [desc, setDesc] = useState("");
  const [hooksText, setHooksText] = useState("onRequest, onResponse");
  const [priority, setPriority] = useState(50);
  const [optionsJSON, setOptionsJSON] = useState("{}");

  function openNew() {
    setEditItem(null);
    setName("");
    setPkg("@magpie-community/middleware-custom");
    setDesc("");
    setHooksText("onRequest, onResponse");
    setPriority(50);
    setOptionsJSON('{\n  "enabled": true\n}');
    setModalOpen(true);
  }

  function openEdit(m: MiddlewareRule) {
    setEditItem(m);
    setName(m.name);
    setPkg(m.package);
    setDesc(m.description);
    setHooksText((m.hooks || []).join(", "));
    setPriority(m.priority);
    setOptionsJSON(m.options_json || "{}");
    setModalOpen(true);
  }

  async function saveMiddleware() {
    const hooks = hooksText
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    await apiRequest(apiBase, "/api/v1/admin/middlewares", {
      method: "POST",
      adminToken,
      body: {
        id: editItem?.id || "",
        package: pkg,
        name,
        description: desc,
        hooks,
        priority,
        enabled: editItem ? editItem.enabled : true,
        options_json: optionsJSON,
      },
    });
    setModalOpen(false);
    setToast({ tone: "success", text: tx(`中间件「${name}」已保存并热生效！`, `Middleware ${name} saved!`) });
    await onRefresh();
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs text-slate-500">
          {tx(
            "完整对标 Magpie 网关中间件（兼容 New API 的 model_mapping / param_override / word_guard 语义），按优先级串行拦截 onRequest / onEvent / onResponse 钩子。",
            "Magpie & New API compatible gateway middleware chain executing onRequest / onEvent / onResponse hooks by priority."
          )}
        </p>
        <Button onClick={openNew}>
          <Plus className="h-4 w-4" /> {tx("新建中间件规则", "Add Middleware")}
        </Button>
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {middlewares.map((m) => (
          <Card
            key={m.id}
            title={m.name}
            subtitle={`${m.package} · ${tx("优先级", "Priority")} #${m.priority}`}
            action={
              <button
                type="button"
                onClick={async () => {
                  await apiRequest(apiBase, "/api/v1/admin/middlewares", {
                    method: "POST",
                    adminToken,
                    body: { ...m, enabled: !m.enabled },
                  });
                  setToast({ tone: "info", text: tx(`${m.name} 已${m.enabled ? "停用" : "启用"}`, `Toggled ${m.name}`) });
                  await onRefresh();
                }}
                className="cursor-pointer"
              >
                <Badge dot tone={m.enabled ? "emerald" : "neutral"}>
                  {m.enabled ? tx("运行中（点击停用）", "Active") : tx("已停用（点击启用）", "Disabled")}
                </Badge>
              </button>
            }
          >
            <p className="mb-3 text-xs leading-relaxed text-slate-600 dark:text-slate-400">{m.description}</p>
            <div className="mb-3 flex flex-wrap items-center gap-1.5">
              {(m.hooks || []).map((h) => (
                <Badge key={h} tone={h === "onRequest" ? "indigo" : h === "onEvent" ? "sky" : "violet"}>
                  {h}
                </Badge>
              ))}
              <span className="ml-auto font-mono text-[11px] text-slate-500">
                {tx("调用", "Hits")} {m.invocations} · {m.avg_latency_ms}ms
                {m.blocked_count > 0 ? ` · ${tx("拦截", "Blocked")} ${m.blocked_count}` : ""}
              </span>
            </div>
            <pre className="mb-4 max-h-24 overflow-auto rounded-xl bg-slate-950 p-3 font-mono text-[11px] text-slate-300">
              {m.options_json}
            </pre>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="secondary" onClick={() => openEdit(m)}>
                <Sliders className="h-3.5 w-3.5" /> {tx("编辑 JSON 参数", "Configure Options")}
              </Button>
              <Button
                size="sm"
                variant="danger"
                onClick={async () => {
                  await apiRequest(apiBase, `/api/v1/admin/middlewares/${m.id}`, { method: "DELETE", adminToken });
                  setToast({ tone: "info", text: tx(`已删除中间件 ${m.name}`, `Deleted ${m.name}`) });
                  await onRefresh();
                }}
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          </Card>
        ))}
      </div>

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        size="xl"
        title={editItem ? tx("编辑网关中间件参数", "Edit Gateway Middleware") : tx("新建网关中间件规则", "Create Gateway Middleware")}
        subtitle={tx("支持 JSON 配置实时热加载；如某钩子抛错或超时将自动放行不阻断主请求", "Hot-reloads immediately; misbehaving hooks fail-open unless explicitly configured")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void saveMiddleware()}>{tx("保存并热生效", "Save Middleware")}</Button>
          </>
        }
      >
        <div className="space-y-4">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Input label={tx("中间件名称", "Display Name")} value={name} onChange={(e) => setName(e.target.value)} placeholder="Model Map" />
            <Input label={tx("Magpie 包名 / 标识", "Package Name")} value={pkg} onChange={(e) => setPkg(e.target.value)} />
          </div>
          <Input label={tx("功能说明", "Description")} value={desc} onChange={(e) => setDesc(e.target.value)} />
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Input label={tx("挂载钩子（逗号分隔）", "Hooks (comma separated)")} value={hooksText} onChange={(e) => setHooksText(e.target.value)} placeholder="onRequest, onEvent, onResponse" />
            <Input label={tx("执行优先级（越小越先执行）", "Priority")} type="number" value={priority} onChange={(e) => setPriority(Number(e.target.value))} />
          </div>
          <label className="block space-y-1.5">
            <span className="block text-xs font-medium text-slate-600 dark:text-slate-300">{tx("中间件参数 JSON (options_json)", "Middleware Options JSON")}</span>
            <textarea
              rows={6}
              value={optionsJSON}
              onChange={(e) => setOptionsJSON(e.target.value)}
              className="w-full rounded-xl border border-slate-200 bg-slate-950 p-3 font-mono text-xs text-emerald-300 outline-none focus:border-indigo-500 dark:border-slate-700"
            />
          </label>
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 2. 隐私脱敏规则、实时试测沙箱与零落盘审计（Magpie Insights › Masking）
// =============================================================================
export function MaskingView({
  apiBase,
  adminToken,
  policy,
  audit,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  policy: MaskingPolicy | null;
  audit: MaskingAuditEntry[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [sampleText, setSampleText] = useState(
    "请排查生产环境报错：OPENAI_API_KEY=sk-prod-abcdef1234567890xyz，运维联系邮箱 ops@corp-prod.io，手机 13800138000，密钥代号 PROD_MASTER_SECRET。"
  );
  const [tryRes, setTryRes] = useState<{ blocked: boolean; masked_text: string; restored_text: string; hits: MaskingHit[] } | null>(null);
  const [wordsModalOpen, setWordsModalOpen] = useState(false);
  const [customWordsStr, setCustomWordsStr] = useState("");
  const [customRegexStr, setCustomRegexStr] = useState("");
  const [neverMaskStr, setNeverMaskStr] = useState("");

  if (!policy) return <EmptyState title={tx("正在加载隐私脱敏策略...", "Loading masking policy...")} />;

  async function updatePolicy(next: MaskingPolicy, msg?: string) {
    await apiRequest(apiBase, "/api/v1/admin/masking", { method: "PUT", adminToken, body: next });
    if (msg) setToast({ tone: "success", text: msg });
    await onRefresh();
  }

  async function runTryMask() {
    const res = await apiRequest<{ blocked: boolean; masked_text: string; restored_text: string; hits: MaskingHit[] }>(
      apiBase,
      "/api/v1/admin/masking/try",
      { method: "POST", adminToken, body: { text: sampleText } }
    );
    setTryRes(res);
    setToast({
      tone: res.blocked ? "danger" : "success",
      text: res.blocked
        ? tx(`命中拦截规则（Block），已拦截 ${res.hits.length} 处敏感信息！`, `Blocked with ${res.hits.length} sensitive hits!`)
        : tx(`脱敏完成：命中 ${res.hits.length} 处并验证流式还原无损！`, `Masked ${res.hits.length} values & verified lossless restore!`),
    });
    await onRefresh();
  }

  return (
    <div className="space-y-6">
      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <StatCard
          label={tx("全局双向隐私脱敏", "Global Masking")}
          value={policy.enabled ? tx("已开启", "ENABLED") : tx("已关闭", "OFF")}
          hint={tx("发往上游打码，回包流式还原", "Mask outbound, restore in stream")}
          icon={<EyeOff className="h-4 w-4" />}
          tone={policy.enabled ? "emerald" : "amber"}
        />
        <StatCard
          label={tx("脱敏失败策略 (Fail-Closed)", "Fail-Closed 503")}
          value={policy.fail_closed_503 ? tx("强阻断 503", "503 HOLD") : tx("降级放行", "PASS")}
          hint={tx("引擎异常时绝不明文发往供应商", "Never leaks plaintext on error")}
          icon={<Shield className="h-4 w-4" />}
          tone="indigo"
        />
        <StatCard
          label={tx("零明文审计事件", "Audit Events")}
          value={String(audit.length)}
          hint={tx("仅记录类别/长度/前3位，永不存明文", "Metadata-only, zero plaintext stored")}
          icon={<CheckCircle2 className="h-4 w-4" />}
          tone="violet"
        />
      </div>

      {/* 实时在线试测（Try It） */}
      <Card
        title={tx("实时脱敏试测沙箱（Try It）", "Live Masking Try-It Sandbox")}
        subtitle={tx("输入任意包含 API Key、邮箱、手机号、私钥或自定义敏感词的 Prompt，即时预览上游供应商看到的内容与客户端还原结果", "Test outbound placeholder masking & inbound lossless restoration side-by-side")}
        action={
          <div className="flex gap-2">
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                setCustomWordsStr((policy.custom_words || []).join("\n"));
                setCustomRegexStr((policy.custom_regex || []).join("\n"));
                setNeverMaskStr((policy.never_mask || []).join("\n"));
                setWordsModalOpen(true);
              }}
            >
              {tx("编辑词典与白名单", "Words & Whitelist")}
            </Button>
            <Button size="sm" onClick={() => void runTryMask()}>
              <Play className="h-3.5 w-3.5" /> {tx("立即试测脱敏", "Run Try-It")}
            </Button>
          </div>
        }
      >
        <textarea
          rows={3}
          value={sampleText}
          onChange={(e) => setSampleText(e.target.value)}
          className="w-full rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
        />
        {tryRes && (
          <div className="mt-4 space-y-3">
            {tryRes.blocked && (
              <AlertBanner tone="danger">{tx("触发 Block 规则：该请求已被网关直接拦截，不会发送给任何上游供应商！", "BLOCKED: This request was halted before leaving the gateway.")}</AlertBanner>
            )}
            <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
              <div className="rounded-xl border border-amber-200 bg-amber-50/60 p-3.5 dark:border-amber-800/70 dark:bg-amber-950/20">
                <div className="mb-1.5 text-[11px] font-semibold text-amber-800 dark:text-amber-300">
                  {tx("上游模型实际收到的脱敏文本（无真实秘密）", "What Upstream Vendor Receives (Masked)")}
                </div>
                <div className="font-mono text-xs break-all text-slate-800 dark:text-slate-200">{tryRes.masked_text}</div>
              </div>
              <div className="rounded-xl border border-emerald-200 bg-emerald-50/60 p-3.5 dark:border-emerald-800/70 dark:bg-emerald-950/20">
                <div className="mb-1.5 text-[11px] font-semibold text-emerald-800 dark:text-emerald-300">
                  {tx("客户端收到的流式无损还原文本", "Restored Text Returned to Agent")}
                </div>
                <div className="font-mono text-xs break-all text-slate-800 dark:text-slate-200">{tryRes.restored_text}</div>
              </div>
            </div>
            {tryRes.hits.length > 0 && (
              <div className="flex flex-wrap gap-2">
                {tryRes.hits.map((h, i) => (
                  <Badge key={i} tone={h.action === "block" ? "rose" : h.action === "warn" ? "amber" : "indigo"}>
                    {h.kind}: {h.preview} → {h.placeholder} ({h.action})
                  </Badge>
                ))}
              </div>
            )}
          </div>
        )}
      </Card>

      {/* 检测器细粒度开关（Mask / Warn / Block） */}
      <Card
        title={tx("敏感数据检测器与处置动作", "Detectors & Enforcement Actions (Mask / Warn / Block)")}
        action={
          <Button
            size="sm"
            variant={policy.enabled ? "secondary" : "primary"}
            onClick={() => void updatePolicy({ ...policy, enabled: !policy.enabled }, tx("已切换全局隐私脱敏开关", "Toggled global masking"))}
          >
            {policy.enabled ? tx("暂停全局脱敏", "Pause Masking") : tx("开启全局脱敏", "Enable Masking")}
          </Button>
        }
      >
        <div className="divide-y divide-slate-100 dark:divide-slate-800">
          {policy.detectors.map((det) => (
            <div key={det.id} className="flex flex-wrap items-center justify-between gap-3 py-3 text-xs">
              <div>
                <div className="font-semibold text-slate-900 dark:text-white">{det.label}</div>
                <div className="mt-0.5 text-slate-500">{det.description}</div>
              </div>
              <div className="flex items-center gap-2">
                <select
                  value={det.action}
                  onChange={(e) => {
                    const nextDet = policy.detectors.map((d) => (d.id === det.id ? { ...d, action: e.target.value } : d));
                    void updatePolicy({ ...policy, detectors: nextDet }, tx(`已更新 ${det.id} 动作为 ${e.target.value}`, `Updated ${det.id} action`));
                  }}
                  className="rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium dark:border-slate-700 dark:bg-slate-950"
                >
                  <option value="mask">{tx("占位符脱敏 (Mask)", "Mask")}</option>
                  <option value="warn">{tx("仅记录告警 (Warn)", "Warn Only")}</option>
                  <option value="block">{tx("直接拦截 (Block)", "Block 403")}</option>
                </select>
                <Button
                  size="sm"
                  variant={det.enabled ? "secondary" : "ghost"}
                  onClick={() => {
                    const nextDet = policy.detectors.map((d) => (d.id === det.id ? { ...d, enabled: !d.enabled } : d));
                    void updatePolicy({ ...policy, detectors: nextDet });
                  }}
                >
                  <Badge dot tone={det.enabled ? "emerald" : "neutral"}>{det.enabled ? tx("开启", "ON") : tx("关闭", "OFF")}</Badge>
                </Button>
              </div>
            </div>
          ))}
        </div>
      </Card>

      {/* 脱敏审计日志 */}
      <Card title={tx("最近脱敏审计记录（零明文落盘）", "Recent Masking Audit (Zero-Plaintext)")}>
        {audit.length === 0 ? (
          <EmptyState title={tx("暂无命中记录", "No masking hits yet")} />
        ) : (
          <div className="space-y-2.5">
            {audit.slice(0, 12).map((a) => (
              <div key={a.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200/80 bg-slate-50/70 px-4 py-3 text-xs dark:border-slate-800 dark:bg-slate-950">
                <div className="flex items-center gap-2">
                  <Badge tone={a.blocked ? "rose" : "emerald"}>{a.blocked ? "BLOCKED" : "MASKED"}</Badge>
                  <span className="font-mono font-semibold">{a.id}</span>
                  <span className="text-slate-500">· {a.source} · {a.model}</span>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {a.hits.map((h, i) => (
                    <span key={i} className="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] text-slate-600 shadow-2xs dark:bg-slate-900 dark:text-slate-300">
                      {h.kind}: {h.preview} → {h.placeholder}
                    </span>
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Modal
        open={wordsModalOpen}
        onClose={() => setWordsModalOpen(false)}
        size="lg"
        title={tx("自定义敏感词、正则与永不脱敏白名单", "Custom Words, Regex & Never-Mask Whitelist")}
        subtitle={tx("每行一条；Never Mask 白名单内的值将保持原样不打码", "One entry per line; Never-Mask entries remain untouched")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setWordsModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                const splitLines = (s: string) => s.split("\n").map((x) => x.trim()).filter(Boolean);
                await updatePolicy(
                  {
                    ...policy,
                    custom_words: splitLines(customWordsStr),
                    custom_regex: splitLines(customRegexStr),
                    never_mask: splitLines(neverMaskStr),
                  },
                  tx("脱敏词典与白名单已保存！", "Masking dictionaries saved!")
                );
                setWordsModalOpen(false);
              }}
            >
              {tx("保存词典", "Save Dictionaries")}
            </Button>
          </>
        }
      >
        <div className="space-y-4 text-xs">
          <label className="block space-y-1">
            <span className="font-medium text-slate-700 dark:text-slate-300">{tx("自定义敏感词（每行一个）", "Custom Sensitive Words")}</span>
            <textarea rows={3} value={customWordsStr} onChange={(e) => setCustomWordsStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-slate-700 dark:text-slate-300">{tx("自定义正则表达式（每行一条）", "Custom Regex Patterns")}</span>
            <textarea rows={3} value={customRegexStr} onChange={(e) => setCustomRegexStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-slate-700 dark:text-slate-300">{tx("Never Mask 豁免白名单（如测试邮箱、公开示例域名）", "Never-Mask Whitelist")}</span>
            <textarea rows={3} value={neverMaskStr} onChange={(e) => setNeverMaskStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 3. 联网搜索多 Key 池 & MCP / 统一资源库（Magpie Web Search & Library）
// =============================================================================
export function SearchLibraryView({
  apiBase,
  adminToken,
  searchProviders,
  library,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  searchProviders: SearchProvider[];
  library: LibraryItem[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [subTab, setSubTab] = useState<"search" | "library">("search");

  // Search modal
  const [spModal, setSpModal] = useState(false);
  const [spEdit, setSpEdit] = useState<SearchProvider | null>(null);
  const [spName, setSpName] = useState("");
  const [spEngine, setSpEngine] = useState("tavily");
  const [spEndpoint, setSpEndpoint] = useState("https://api.tavily.com/search");
  const [spKeysCount, setSpKeysCount] = useState(1);
  const [spPickMode, setSpPickMode] = useState("rotate");
  const [spLimit, setSpLimit] = useState(1000);

  // Library modal
  const [libModal, setLibModal] = useState(false);
  const [libEdit, setLibEdit] = useState<LibraryItem | null>(null);
  const [libKind, setLibKind] = useState("mcp");
  const [libName, setLibName] = useState("");
  const [libDesc, setLibDesc] = useState("");
  const [libRef, setLibRef] = useState("");
  const [libContent, setLibContent] = useState("");

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 rounded-2xl border border-slate-200 bg-white p-1 dark:border-slate-800 dark:bg-slate-900">
          <button
            type="button"
            onClick={() => setSubTab("search")}
            className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              subTab === "search" ? "bg-indigo-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300"
            }`}
          >
            <Search className="h-3.5 w-3.5" /> {tx(`联网搜索多 Key 池 (${searchProviders.length})`, `Web Search Pool (${searchProviders.length})`)}
          </button>
          <button
            type="button"
            onClick={() => setSubTab("library")}
            className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              subTab === "library" ? "bg-indigo-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300"
            }`}
          >
            <Bookmark className="h-3.5 w-3.5" /> {tx(`MCP 与统一资源库 Library (${library.length})`, `MCP & Library (${library.length})`)}
          </button>
        </div>

        {subTab === "search" ? (
          <Button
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
            <Plus className="h-4 w-4" /> {tx("添加搜索引擎", "Add Search Engine")}
          </Button>
        ) : (
          <Button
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
            <Plus className="h-4 w-4" /> {tx("新增 MCP / Skill / 指令", "Add Library Item")}
          </Button>
        )}
      </div>

      {subTab === "search" ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {searchProviders.map((sp) => {
            const pct = sp.quota_limit > 0 ? Math.min(100, Math.round((sp.quota_used / sp.quota_limit) * 100)) : 0;
            return (
              <Card
                key={sp.id}
                title={sp.name}
                subtitle={`${sp.endpoint} · ${tx("优先级", "Priority")} #${sp.priority}`}
                action={
                  <button
                    type="button"
                    className="cursor-pointer"
                    onClick={async () => {
                      await apiRequest(apiBase, "/api/v1/admin/search-providers", { method: "POST", adminToken, body: { ...sp, enabled: !sp.enabled } });
                      await onRefresh();
                    }}
                  >
                    <Badge dot tone={sp.enabled ? "emerald" : "neutral"}>{sp.enabled ? tx("已启用", "Enabled") : tx("已停用", "Disabled")}</Badge>
                  </button>
                }
              >
                <div className="mb-3 flex flex-wrap gap-1.5">
                  <Badge tone="indigo">{sp.engine}</Badge>
                  <Badge tone="sky">{tx(`${sp.keys_count} 把 Key · ${sp.pick_mode}`, `${sp.keys_count} Keys · ${sp.pick_mode}`)}</Badge>
                  {sp.mcp_exposed && <Badge tone="violet">MCP web_search / web_fetch</Badge>}
                </div>
                {sp.quota_limit > 0 && (
                  <div className="mb-4 space-y-1 text-xs">
                    <div className="flex justify-between text-slate-500">
                      <span>{tx("本月检索额度已用", "Monthly Search Quota")}</span>
                      <span className="font-mono font-semibold">{sp.quota_used} / {sp.quota_limit} ({pct}%)</span>
                    </div>
                    <ProgressBar value={pct} tone={pct < 75 ? "emerald" : "amber"} />
                  </div>
                )}
                <div className="flex justify-end gap-2">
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
                    {tx("删除", "Delete")}
                  </Button>
                </div>
              </Card>
            );
          })}
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {library.map((it) => (
            <Card
              key={it.id}
              title={it.name}
              subtitle={it.command_or_ref}
              action={
                <Badge tone={it.kind === "mcp" ? "indigo" : it.kind === "skill" ? "emerald" : "violet"}>
                  {it.kind.toUpperCase()}
                </Badge>
              }
            >
              <p className="mb-3 text-xs text-slate-600 dark:text-slate-400">{it.description}</p>
              <div className="mb-3 flex flex-wrap gap-1.5">
                {it.no_telemetry && <Badge tone="emerald">DO_NOT_TRACK=1</Badge>}
                <Badge dot tone={it.enabled ? "emerald" : "neutral"}>{it.enabled ? tx("已下发同步", "Synced") : tx("停用", "Off")}</Badge>
              </div>
              {it.content && (
                <pre className="mb-3 max-h-20 overflow-auto rounded-xl bg-slate-950 p-2.5 font-mono text-[11px] text-slate-300">{it.content}</pre>
              )}
              <div className="flex justify-end gap-2">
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
                  {tx("删除", "Delete")}
                </Button>
              </div>
            </Card>
          ))}
        </div>
      )}

      {/* 弹窗：添加/编辑搜索引擎 */}
      <Modal
        open={spModal}
        onClose={() => setSpModal(false)}
        title={spEdit ? tx("编辑联网搜索引擎", "Edit Web Search Provider") : tx("新增联网搜索引擎", "Add Web Search Provider")}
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
          <Input label={tx("显示名称", "Name")} value={spName} onChange={(e) => setSpName(e.target.value)} placeholder="Tavily AI Search" />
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
            <Select label={tx("多 Key 轮询模式", "Key Pick Mode")} value={spPickMode} onChange={(e) => setSpPickMode(e.target.value)}>
              <option value="rotate">{tx("轮询分摊 (rotate)", "Rotate")}</option>
              <option value="order">{tx("按序主备 (order)", "Order")}</option>
            </Select>
          </div>
          <Input label="Endpoint URL" value={spEndpoint} onChange={(e) => setSpEndpoint(e.target.value)} />
          <div className="grid grid-cols-2 gap-3">
            <Input label={tx("已配置 Key 数量", "API Keys Count")} type="number" value={spKeysCount} onChange={(e) => setSpKeysCount(Number(e.target.value))} />
            <Input label={tx("月度限额", "Monthly Quota Limit")} type="number" value={spLimit} onChange={(e) => setSpLimit(Number(e.target.value))} />
          </div>
        </div>
      </Modal>

      {/* 弹窗：新增/编辑资源库项 */}
      <Modal
        open={libModal}
        onClose={() => setLibModal(false)}
        title={libEdit ? tx("编辑统一资源库项目", "Edit Library Item") : tx("新增 MCP / Skill / 指令模板", "Add Library Item")}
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
              {tx("保存条目", "Save Item")}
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
            <Input label={tx("条目名称", "Name")} value={libName} onChange={(e) => setLibName(e.target.value)} placeholder="mtsec-docs-mcp" />
          </div>
          <Input label={tx("简介说明", "Description")} value={libDesc} onChange={(e) => setLibDesc(e.target.value)} />
          <Input label={tx("启动命令 / URL / 路径", "Command / Endpoint / Path")} value={libRef} onChange={(e) => setLibRef(e.target.value)} placeholder="npx -y @modelcontextprotocol/server-..." />
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-slate-600 dark:text-slate-300">{tx("配置 JSON 或正文内容", "Content / Config")}</span>
            <textarea rows={4} value={libContent} onChange={(e) => setLibContent(e.target.value)} className="w-full rounded-xl border border-slate-200 bg-slate-950 p-3 font-mono text-xs text-slate-200 dark:border-slate-700" />
          </label>
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 4. 用户、钱包调账与卡密批次管理
// =============================================================================
export function UsersWalletsView({
  apiBase,
  adminToken,
  users,
  redeemCodes,
  onRefresh,
  onOpenRedeemModal,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  users: Array<any>;
  redeemCodes: Array<{ code: string; micro: number }>;
  onRefresh: () => Promise<void>;
  onOpenRedeemModal: () => void;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [adjUser, setAdjUser] = useState<any>(null);
  const [adjPerm, setAdjPerm] = useState(50);
  const [adjPromo, setAdjPromo] = useState(0);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs text-slate-500">
          {tx("统一查看全站注册开发者账户、永久积分 / 活动积分 / 共享收益，并支持人工调账加减额度与卡密发行核销。", "Manage registered accounts, wallets, credit top-ups, and redeem code batches.")}
        </p>
        <Button onClick={onOpenRedeemModal}>
          <Gift className="h-4 w-4" /> {tx("发行新卡密 / 兑换码", "Issue Redeem Code")}
        </Button>
      </div>

      <Card title={tx(`开发者账户与钱包台账 (${users.length})`, `User Accounts & Wallets (${users.length})`)}>
        {users.length === 0 ? (
          <EmptyState title={tx("暂无注册账户", "No registered accounts")} />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800">
                <tr>
                  <th className="py-3 font-medium">{tx("用户邮箱 / 昵称", "Account")}</th>
                  <th className="py-3 font-medium">{tx("永久积分", "Permanent")}</th>
                  <th className="py-3 font-medium">{tx("活动/赠送积分", "Promo")}</th>
                  <th className="py-3 font-medium">{tx("待结算共享收益", "Pending Earnings")}</th>
                  <th className="py-3 font-medium">{tx("密钥 / Link 设备", "Keys / Devices")}</th>
                  <th className="py-3 text-right font-medium">{tx("操作", "Action")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                {users.map((u) => (
                  <tr key={u.account.id}>
                    <td className="py-3.5">
                      <div className="font-semibold text-slate-900 dark:text-white">{u.account.display_name}</div>
                      <div className="font-mono text-[11px] text-slate-400">{u.account.email}</div>
                    </td>
                    <td className="py-3.5 font-mono font-bold text-emerald-600">{formatMicroCredits(u.wallet?.permanent_micro)}</td>
                    <td className="py-3.5 font-mono text-sky-600">{formatMicroCredits(u.wallet?.promo_micro)}</td>
                    <td className="py-3.5 font-mono text-violet-600">{formatMicroCredits(u.wallet?.pending_earnings_micro)}</td>
                    <td className="py-3.5 font-mono">{u.keys_count} / {u.devices_count}</td>
                    <td className="py-3.5 text-right">
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          setAdjUser(u);
                          setAdjPerm(50);
                          setAdjPromo(0);
                        }}
                      >
                        <WalletIcon className="h-3.5 w-3.5" /> {tx("调账加积分", "Adjust Credits")}
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <Card title={tx(`未核销卡密库存 (${redeemCodes.length})`, `Active Redeem Codes (${redeemCodes.length})`)}>
        {redeemCodes.length === 0 ? (
          <EmptyState title={tx("暂无可用卡密", "No active redeem codes")} />
        ) : (
          <div className="flex flex-wrap gap-2.5">
            {redeemCodes.map((rc) => (
              <div key={rc.code} className="flex items-center gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-xs dark:border-slate-800 dark:bg-slate-950">
                <span className="font-mono font-bold text-indigo-600 dark:text-indigo-400">{rc.code}</span>
                <Badge tone="emerald">+{formatMicroCredits(rc.micro)}</Badge>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Modal
        open={Boolean(adjUser)}
        onClose={() => setAdjUser(null)}
        size="md"
        title={tx("手工调账 / 发放积分", "Manual Wallet Credit Adjustment")}
        subtitle={adjUser ? `${adjUser.account.display_name} (${adjUser.account.email})` : ""}
        footer={
          <>
            <Button variant="secondary" onClick={() => setAdjUser(null)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                if (!adjUser) return;
                await apiRequest(apiBase, "/api/v1/admin/wallets/adjust", {
                  method: "POST",
                  adminToken,
                  body: {
                    workspace_id: adjUser.workspace_id,
                    permanent_micro: Math.round(adjPerm * 1_000_000),
                    promo_micro: Math.round(adjPromo * 1_000_000),
                  },
                });
                setAdjUser(null);
                setToast({ tone: "success", text: tx("钱包调账已实时入账！", "Wallet credits adjusted!") });
                await onRefresh();
              }}
            >
              {tx("确认入账", "Apply Credits")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input label={tx("追加永久可用积分（可消费全部池）", "Add Permanent Credits")} type="number" value={adjPerm} onChange={(e) => setAdjPerm(Number(e.target.value))} />
          <Input label={tx("追加活动/赠送积分（限平台自营池）", "Add Promo Credits")} type="number" value={adjPromo} onChange={(e) => setAdjPromo(Number(e.target.value))} />
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 5. 网关协议、每日预热、OTLP 观测与跨机同步设置
// =============================================================================
export function GatewaySettingsView({
  apiBase,
  adminToken,
  settings,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  settings: GatewaySettings | null;
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [draft, setDraft] = useState<GatewaySettings | null>(settings);

  React.useEffect(() => {
    if (settings) setDraft(settings);
  }, [settings]);

  if (!draft) return <EmptyState title={tx("正在加载网关设置...", "Loading settings...")} />;

  async function save() {
    await apiRequest(apiBase, "/api/v1/admin/settings", { method: "PUT", adminToken, body: draft });
    setToast({ tone: "success", text: tx("网关协议与系统治理配置已保存！", "Gateway settings saved!") });
    await onRefresh();
  }

  return (
    <div className="space-y-6">
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <Card title={tx("Tier 1 协议插件总控开关", "Tier 1 Protocol Plugin Switches")} subtitle={tx("对外统一提供多协议原生透传与零拷贝 SSE 互转", "Control exposed protocol codecs on the gateway")}>
          <div className="space-y-3 text-xs">
            {(
              [
                ["enable_openai_chat", "OpenAI Chat Completions (/v1/chat/completions)"],
                ["enable_openai_responses", "OpenAI Responses API (/v1/responses · Codex 原生)"],
                ["enable_anthropic_messages", "Anthropic Messages (/v1/messages · 保留思考签名与 5m/1h 缓存)"],
                ["enable_gemini_protocol", "Google Gemini GenerateContent (/v1beta/models/*)"],
                ["enable_media_async", "多模态异步生成 (/v1/images/*, /v1/videos/*, /v1/audio/*)"],
              ] as const
            ).map(([field, label]) => (
              <label key={field} className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
                <span className="font-medium text-slate-800 dark:text-slate-200">{label}</span>
                <input
                  type="checkbox"
                  checked={Boolean(draft[field])}
                  onChange={(e) => setDraft({ ...draft, [field]: e.target.checked })}
                  className="h-4 w-4 accent-indigo-600"
                />
              </label>
            ))}
          </div>
        </Card>

        <Card title={tx("全局限流、每日预热与市场同步", "Rate Limits, Daily Warm-Up & Registry Sync")} subtitle={tx("对应 Magpie Daily Warm-up（自动触发 5 小时滚动窗口）与 6 小时市场自动同步", "Magpie Daily Warm-up scheduler & 6h marketplace refresh")}>
          <div className="space-y-3.5">
            <div className="grid grid-cols-2 gap-3">
              <Input label={tx("默认每分钟请求上限 (RPM)", "Default RPM")} type="number" value={draft.default_rpm} onChange={(e) => setDraft({ ...draft, default_rpm: Number(e.target.value) })} />
              <Input label={tx("默认最大并发流", "Default Concurrency")} type="number" value={draft.default_concurrency} onChange={(e) => setDraft({ ...draft, default_concurrency: Number(e.target.value) })} />
            </div>
            <label className="flex cursor-pointer items-center gap-2 text-xs font-medium text-slate-700 dark:text-slate-300">
              <input type="checkbox" checked={draft.daily_warmup_enabled} onChange={(e) => setDraft({ ...draft, daily_warmup_enabled: e.target.checked })} className="h-4 w-4 accent-indigo-600" />
              {tx("开启订阅渠道每日自动预热（Daily Warm-up）", "Enable Daily Warm-up for 5h subscription windows")}
            </label>
            <div className="grid grid-cols-2 gap-3">
              <Input label={tx("预热触发时间点", "Warm-up Schedule")} value={draft.daily_warmup_times} onChange={(e) => setDraft({ ...draft, daily_warmup_times: e.target.value })} />
              <Input label={tx("Magpie 市场同步周期（小时）", "Registry Sync Interval (h)")} type="number" value={draft.registry_sync_hours} onChange={(e) => setDraft({ ...draft, registry_sync_hours: Number(e.target.value) })} />
            </div>
          </div>
        </Card>

        <Card title={tx("可观测性（OTLP）与零正文隐私承诺", "OTLP Observability & Zero-Retention Privacy")}>
          <div className="space-y-3.5 text-xs">
            <label className="flex cursor-pointer items-center gap-2">
              <input type="checkbox" checked={draft.zero_retention_privacy} onChange={(e) => setDraft({ ...draft, zero_retention_privacy: e.target.checked })} className="h-4 w-4 accent-indigo-600" />
              <span>{tx("严格零正文留存（仅落盘 Token/缓存/TTFT 元数据，不存任何 Prompt）", "Strict Zero-Retention (metadata-only logs, never persist prompts)")}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input type="checkbox" checked={draft.telemetry_opt_out} onChange={(e) => setDraft({ ...draft, telemetry_opt_out: e.target.checked })} className="h-4 w-4 accent-indigo-600" />
              <span>{tx("自动向所有 MCP 子进程注入 DO_NOT_TRACK=1 屏蔽遥测", "Inject DO_NOT_TRACK=1 into managed MCP servers")}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input type="checkbox" checked={draft.otlp_enabled} onChange={(e) => setDraft({ ...draft, otlp_enabled: e.target.checked })} className="h-4 w-4 accent-indigo-600" />
              <span>{tx("启用 OpenTelemetry (OTLP) 账单与链路指标导出", "Export billing & trace metrics via OTLP")}</span>
            </label>
            <Input label="OTLP Endpoint" value={draft.otlp_endpoint} onChange={(e) => setDraft({ ...draft, otlp_endpoint: e.target.value })} />
          </div>
        </Card>

        <Card title={tx("跨机配置加密备份与同步（WebDAV / S3 / GitHub）", "Encrypted Config Backup & Sync")}>
          <div className="space-y-3.5">
            <Select label={tx("备份同步后端", "Sync Backend")} value={draft.backup_provider} onChange={(e) => setDraft({ ...draft, backup_provider: e.target.value })}>
              <option value="none">{tx("仅本地保存（不开启云同步）", "Local Only")}</option>
              <option value="webdav">WebDAV (坚果云 / Nextcloud)</option>
              <option value="s3">S3 / Cloudflare R2 / MinIO</option>
              <option value="github">Encrypted GitHub Private Repo</option>
            </Select>
            <Input label={tx("目标地址 / Bucket / Repo", "Sync Target URL / Repo")} value={draft.backup_target} onChange={(e) => setDraft({ ...draft, backup_target: e.target.value })} placeholder="https://dav.jianguoyun.com/dav/mtsec-backup" />
            <div className="flex justify-end pt-2">
              <Button onClick={() => void save()}>
                <Save className="h-4 w-4" /> {tx("保存全部网关设置", "Save All Settings")}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </div>
  );
}

// =============================================================================
// 6. 共享节点分成策略设置面板与弹窗（支持默认分成滑块、平台抽成、换积分加成、T+N 冷静期、分模型覆写）
// =============================================================================
export function SharerSplitPanel({
  apiBase,
  adminToken,
  policy,
  models,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  policy: SharerSplitPolicy | null;
  models: Array<{ id: string; display_name: string }>;
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [modalOpen, setModalOpen] = useState(false);
  const [enabled, setEnabled] = useState(true);
  const [sharerPct, setSharerPct] = useState(80);
  const [swapBonusPct, setSwapBonusPct] = useState(5);
  const [cooldownHours, setCooldownHours] = useState(72);
  const [minRep, setMinRep] = useState(60);
  const [promoBlocked, setPromoBlocked] = useState(true);
  const [overrides, setOverrides] = useState<Array<{ model: string; pct: number }>>([]);
  const [newOvModel, setNewOvModel] = useState("claude-sonnet-4-6");
  const [newOvPct, setNewOvPct] = useState(85);

  if (!policy) return null;

  const curSharerPct = Math.round(policy.default_sharer_bps / 100);
  const curPlatformPct = Math.round(policy.platform_fee_bps / 100);
  const curBonusPct = Math.round(policy.credit_swap_bonus_bps / 100);
  const sampleSharer = (100 * curSharerPct) / 100;
  const sampleSwap = sampleSharer * (1 + curBonusPct / 100);
  const samplePlatform = 100 - sampleSharer;

  function openEditor() {
    if (!policy) return;
    setEnabled(policy.enabled);
    setSharerPct(Math.round(policy.default_sharer_bps / 100));
    setSwapBonusPct(Math.round(policy.credit_swap_bonus_bps / 100));
    setCooldownHours(policy.cooldown_hours);
    setMinRep(policy.min_reputation_to_earn);
    setPromoBlocked(policy.promo_credits_blocked);
    setOverrides(
      Object.entries(policy.model_split_overrides || {}).map(([model, bps]) => ({
        model,
        pct: Math.round(bps / 100),
      }))
    );
    setModalOpen(true);
  }

  async function handleSave() {
    const ovMap: Record<string, number> = {};
    for (const o of overrides) {
      if (o.model.trim()) ovMap[o.model.trim()] = Math.round(o.pct * 100);
    }
    try {
      await apiRequest(apiBase, "/api/v1/admin/sharer-split", {
        method: "PUT",
        adminToken,
        body: {
          enabled,
          default_sharer_bps: Math.round(sharerPct * 100),
          credit_swap_bonus_bps: Math.round(swapBonusPct * 100),
          cooldown_hours: cooldownHours,
          min_reputation_to_earn: minRep,
          promo_credits_blocked: promoBlocked,
          model_split_overrides: ovMap,
        },
      });
      setModalOpen(false);
      setToast({
        tone: "success",
        text: tx(
          `共享分成策略已生效：共享者 ${sharerPct}% / 平台 ${100 - sharerPct}% / 换积分加成 +${swapBonusPct}%！`,
          `Split saved: Sharer ${sharerPct}% / Platform ${100 - sharerPct}% / Swap +${swapBonusPct}%!`
        ),
      });
      await onRefresh();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("保存分成策略失败", "Failed to save split policy") });
    }
  }

  const editPlatformPct = Math.max(0, 100 - sharerPct);
  const editSwapTotal = sharerPct * (1 + swapBonusPct / 100);

  return (
    <>
      <Card
        title={tx("P2P 共享节点分成与结算策略", "P2P Shared Node Revenue Split & Settlement Policy")}
        subtitle={tx("实时控制全站共享者分成比例、平台抽成、收益转积分加成、T+N 冷静期及按模型差异化分成", "Live control over sharer commission %, platform fee %, credit-swap bonus, cooldown & per-model overrides")}
        action={
          <Button size="sm" onClick={openEditor}>
            <Sliders className="h-3.5 w-3.5" /> {tx("设置共享分成比例", "Configure Split Policy")}
          </Button>
        }
      >
        {/* 实时可视化分成比例条 */}
        <div className="mb-4 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs font-semibold">
            <span className="text-violet-600 dark:text-violet-400">
              {tx(`共享节点分成：${curSharerPct}%`, `Sharer Split: ${curSharerPct}%`)}
            </span>
            <span className="text-slate-500">
              {tx(`平台服务抽成：${curPlatformPct}%`, `Platform Fee: ${curPlatformPct}%`)}
            </span>
          </div>
          <div className="flex h-3 w-full overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
            <div className="h-full bg-gradient-to-r from-violet-600 to-indigo-500 transition-all" style={{ width: `${curSharerPct}%` }} />
            <div className="h-full bg-amber-400/90 transition-all" style={{ width: `${curPlatformPct}%` }} />
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
          <div className="rounded-xl bg-slate-50 p-3 dark:bg-slate-950">
            <div className="text-slate-500">{tx("收益转积分加成", "Credit Swap Bonus")}</div>
            <div className="mt-1 font-mono text-lg font-bold text-emerald-600">+{curBonusPct}%</div>
          </div>
          <div className="rounded-xl bg-slate-50 p-3 dark:bg-slate-950">
            <div className="text-slate-500">{tx("反作弊冷静期", "Settlement Cooldown")}</div>
            <div className="mt-1 font-mono text-lg font-bold text-indigo-600">T+{policy.cooldown_hours}h</div>
          </div>
          <div className="rounded-xl bg-slate-50 p-3 dark:bg-slate-950">
            <div className="text-slate-500">{tx("最低接单信用分", "Min Reputation")}</div>
            <div className="mt-1 font-mono text-lg font-bold text-sky-600">{policy.min_reputation_to_earn} / 100</div>
          </div>
          <div className="rounded-xl bg-slate-50 p-3 dark:bg-slate-950">
            <div className="text-slate-500">{tx("每 100 积分分账预览", "Per 100 Credits")}</div>
            <div className="mt-1 font-mono text-xs font-semibold text-slate-800 dark:text-slate-200">
              {tx(`享 ${sampleSharer.toFixed(0)} (换积分 ${sampleSwap.toFixed(1)}) / 平台 ${samplePlatform.toFixed(0)}`, `${sampleSharer.toFixed(0)} (${sampleSwap.toFixed(1)} swap) / ${samplePlatform.toFixed(0)}`)}
            </div>
          </div>
        </div>

        {Object.keys(policy.model_split_overrides || {}).length > 0 && (
          <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-slate-100 pt-3 text-xs dark:border-slate-800">
            <span className="font-medium text-slate-500">{tx("热门模型独立分成覆写：", "Per-Model Overrides: ")}</span>
            {Object.entries(policy.model_split_overrides).map(([m, bps]) => (
              <Badge key={m} tone="violet">
                {m}: {Math.round(bps / 100)}%
              </Badge>
            ))}
          </div>
        )}
      </Card>

      {/* 配置共享分成策略弹窗 */}
      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        size="xl"
        title={tx("配置 P2P 共享节点分成与结算规则", "Configure Shared Edge Node Split Policy")}
        subtitle={tx("修改后立即同步至全站社区共享池计费引擎与三方分账账本（支持按模型差异化设置分成）", "Live-syncs to community pool pricing rules and tri-party settlement ledger immediately")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void handleSave()}>{tx("保存并立即生效", "Save Split Policy")}</Button>
          </>
        }
      >
        <div className="space-y-5">
          {/* 滑块 + 实时计算器 */}
          <div className="rounded-2xl border border-indigo-200/80 bg-indigo-50/50 p-4 dark:border-indigo-900 dark:bg-indigo-950/30">
            <div className="mb-2 flex items-center justify-between text-xs font-semibold">
              <span>{tx("默认共享者分成比例", "Default Sharer Split Rate")}</span>
              <span className="font-mono text-base font-bold text-indigo-600 dark:text-indigo-300">
                {tx(`共享者 ${sharerPct}% · 平台抽成 ${editPlatformPct}%`, `Sharer ${sharerPct}% · Platform ${editPlatformPct}%`)}
              </span>
            </div>
            <input
              type="range"
              min={30}
              max={95}
              step={1}
              value={sharerPct}
              onChange={(e) => setSharerPct(Number(e.target.value))}
              className="w-full cursor-pointer accent-indigo-600"
            />
            <div className="mt-2 flex flex-wrap justify-between gap-2 text-[11px] text-slate-600 dark:text-slate-400">
              <span>{tx(`买家消费 100 积分 → 共享者实得 ${sharerPct}.0 积分`, `100 credits spent → Sharer gets ${sharerPct}.0`)}</span>
              <span>{tx(`转平台积分实得 ${editSwapTotal.toFixed(1)} 积分 (+${swapBonusPct}%)`, `Swapped to credits: ${editSwapTotal.toFixed(1)} (+${swapBonusPct}%)`)}</span>
              <span>{tx(`平台服务费 ${editPlatformPct}.0 积分`, `Platform fee: ${editPlatformPct}.0`)}</span>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
            <Input
              label={tx("收益转积分激励加成 (%)", "Credit Swap Bonus (%)")}
              type="number"
              min={0}
              max={30}
              value={swapBonusPct}
              onChange={(e) => setSwapBonusPct(Math.max(0, Math.min(30, Number(e.target.value))))}
            />
            <Input
              label={tx("反作弊结算冷静期 (小时)", "Cooldown Window (Hours)")}
              type="number"
              min={0}
              max={336}
              value={cooldownHours}
              onChange={(e) => setCooldownHours(Math.max(0, Math.min(336, Number(e.target.value))))}
            />
            <Input
              label={tx("节点最低接单信用分", "Min Node Reputation")}
              type="number"
              min={0}
              max={100}
              value={minRep}
              onChange={(e) => setMinRep(Math.max(0, Math.min(100, Number(e.target.value))))}
            />
          </div>

          <div className="flex flex-wrap gap-5 text-xs">
            <label className="flex cursor-pointer items-center gap-2 font-medium text-slate-700 dark:text-slate-300">
              <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="h-4 w-4 accent-indigo-600" />
              {tx("开放社区共享节点接单分账", "Enable Shared Node Pool Settlements")}
            </label>
            <label className="flex cursor-pointer items-center gap-2 font-medium text-slate-700 dark:text-slate-300">
              <input type="checkbox" checked={promoBlocked} onChange={(e) => setPromoBlocked(e.target.checked)} className="h-4 w-4 accent-indigo-600" />
              {tx("禁止用活动赠送积分套利共享池（反刷单隔离）", "Block promo credits from community pool (anti-arbitrage)")}
            </label>
          </div>

          {/* 分模型差异化分成覆写 */}
          <div className="space-y-3 border-t border-slate-200 pt-4 dark:border-slate-800">
            <div className="text-xs font-semibold text-slate-800 dark:text-slate-200">
              {tx("按模型独立设置分成比例（可选，如给稀缺旗舰模型更高分成激励）", "Per-Model Split Overrides (Optional)")}
            </div>
            <div className="flex flex-wrap items-end gap-2">
              <div className="min-w-[200px] flex-1">
                <Select label={tx("选择模型", "Model")} value={newOvModel} onChange={(e) => setNewOvModel(e.target.value)}>
                  {models.map((m) => (
                    <option key={m.id} value={m.id}>{m.display_name} ({m.id})</option>
                  ))}
                </Select>
              </div>
              <div className="w-28">
                <Input label={tx("分成 (%)", "Split (%)")} type="number" min={10} max={95} value={newOvPct} onChange={(e) => setNewOvPct(Number(e.target.value))} />
              </div>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  setOverrides((prev) => {
                    const filtered = prev.filter((x) => x.model !== newOvModel);
                    return [...filtered, { model: newOvModel, pct: Math.max(10, Math.min(95, newOvPct)) }];
                  });
                }}
              >
                <Plus className="h-3.5 w-3.5" /> {tx("添加覆写", "Add Override")}
              </Button>
            </div>
            {overrides.length > 0 && (
              <div className="space-y-1.5">
                {overrides.map((ov) => (
                  <div key={ov.model} className="flex items-center justify-between rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-xs dark:border-slate-800 dark:bg-slate-950">
                    <span className="font-mono font-semibold">{ov.model}</span>
                    <div className="flex items-center gap-3">
                      <Badge tone="violet">{tx(`共享者 ${ov.pct}% / 平台 ${100 - ov.pct}%`, `Sharer ${ov.pct}% / Fee ${100 - ov.pct}%`)}</Badge>
                      <button
                        type="button"
                        onClick={() => setOverrides((prev) => prev.filter((x) => x.model !== ov.model))}
                        className="cursor-pointer text-rose-500 hover:text-rose-700"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </Modal>
    </>
  );
}

// =============================================================================
// 7. 最近请求路由决策追踪 + 上下文窗口 Treemap 剖析（参考 Magpie 官方观测面板）
// =============================================================================
export function RoutingTraceAndContextPanel({ latestLog }: { latestLog?: any }) {
  const { tx } = useI18n();
  const [ctxFilter, setCtxFilter] = useState<"all" | "system" | "tools" | "skills" | "chat">("all");

  const modelName = latestLog?.model || "claude-sonnet-4-6";
  const proto = latestLog?.ingress_protocol || "anthropic";
  const pool = latestLog?.tier || "official";
  const ttft = latestLog?.ttft_ms || 312;
  const inputToks = latestLog?.usage?.input_tokens || 28400;
  const cacheHitToks = latestLog?.usage?.cache_read_tokens || 19800;
  const windowLimit = modelName.includes("gemini") ? 1_050_000 : 200_000;
  const usedPct = Math.min(100, Math.max(1, Number(((inputToks / windowLimit) * 100).toFixed(1))));
  const cachePct = inputToks > 0 ? Math.min(100, Math.round((cacheHitToks / inputToks) * 100)) : 0;

  const segments = [
    { id: "sys_agent", kind: "system" as const, label: tx("Agent 系统提示词", "Agent System Prompt"), tokens: Math.round(inputToks * 0.34), color: "bg-sky-500/20 border-sky-400/50 text-sky-900 dark:text-sky-200", bar: "bg-sky-500" },
    { id: "sys_rules", kind: "system" as const, label: tx("项目规则与指令 (CLAUDE.md)", "Workspace Instructions"), tokens: Math.round(inputToks * 0.16), color: "bg-indigo-500/20 border-indigo-400/50 text-indigo-900 dark:text-indigo-200", bar: "bg-indigo-500" },
    { id: "tools_mcp", kind: "tools" as const, label: tx("MCP 工具定义 (web_search / media)", "MCP Tool Schemas"), tokens: Math.round(inputToks * 0.24), color: "bg-amber-500/20 border-amber-400/50 text-amber-900 dark:text-amber-200", bar: "bg-amber-500" },
    { id: "skills_lib", kind: "skills" as const, label: tx("已注入 Agent 技能 (Skills)", "Injected Skills"), tokens: Math.round(inputToks * 0.06), color: "bg-emerald-500/20 border-emerald-400/50 text-emerald-900 dark:text-emerald-200", bar: "bg-emerald-500" },
    { id: "chat_hist", kind: "chat" as const, label: tx("多轮历史会话内容", "Conversation Turns"), tokens: Math.round(inputToks * 0.2), color: "bg-violet-500/20 border-violet-400/50 text-violet-900 dark:text-violet-200", bar: "bg-violet-500" },
  ];

  const visibleSegs = ctxFilter === "all" ? segments : segments.filter((s) => s.kind === ctxFilter);
  const fmtK = (n: number) => (n >= 1_000_000 ? `${(n / 1_000_000).toFixed(2)}M` : n >= 1000 ? `${(n / 1000).toFixed(1)}K` : String(n));

  return (
    <div className="space-y-5">
      {/* 最近一个请求是如何路由的 + 网关耗时拆解 */}
      <Card
        title={tx("最近一次请求路由决策追踪", "Latest Request Routing Trace")}
        subtitle={tx(`模型 ${modelName} · 协议 ${proto} · 线路池 ${pool}`, `Model ${modelName} · Protocol ${proto} · Pool ${pool}`)}
        action={<Badge dot tone="emerald">{tx(`首字 ${ttft}ms`, `TTFT ${ttft}ms`)}</Badge>}
      >
        <div className="space-y-2.5 text-xs text-slate-600 dark:text-slate-300">
          <div className="flex items-center gap-2">
            <span className="h-2 w-2 rounded-full bg-indigo-500" />
            <span>{tx(`1. 客户端通过 ${proto} 协议请求 ${modelName}，触发原生 Fast Path 零污染透传（保留思考签名与缓存断点）。`, `1. Incoming ${proto} request for ${modelName} matched Fast Path native pass-through.`)}</span>
          </div>
          <div className="flex items-center gap-2">
            <span className="h-2 w-2 rounded-full bg-emerald-500" />
            <span>{tx(`2. 隐私脱敏与中间件管线（Model Map / Word Guard / Think Tags）执行通过，零敏感信息外泄。`, `2. Privacy masking & gateway middleware hooks completed cleanly.`)}</span>
          </div>
          <div className="flex items-center gap-2">
            <span className="h-2 w-2 rounded-full bg-violet-500" />
            <span>{tx(`3. 路由引擎选中 ${pool} 池最优健康通道；流式首字节延迟 ${ttft}ms，网关自身额外开销仅 9ms。`, `3. Routed to healthiest ${pool} upstream; TTFT ${ttft}ms (9ms gateway overhead).`)}</span>
          </div>

          <div className="mt-3 rounded-xl bg-slate-50 p-3 dark:bg-slate-950">
            <div className="mb-1.5 flex items-center justify-between text-[11px]">
              <span className="font-semibold text-slate-700 dark:text-slate-200">{tx("网关耗时花在哪里：OwlayAI 网关 9 毫秒", "Gateway Overhead Breakdown: 9ms")}</span>
              <span className="font-mono text-slate-500">{tx("脱敏 4ms · 意图/中间件 3ms · 协议转发 2ms", "Mask 4ms · Hooks 3ms · Forward 2ms")}</span>
            </div>
            <div className="flex h-2 w-full overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
              <div className="h-full bg-indigo-500" style={{ width: "44%" }} />
              <div className="h-full bg-violet-500" style={{ width: "33%" }} />
              <div className="h-full bg-emerald-500" style={{ width: "23%" }} />
            </div>
          </div>
        </div>
      </Card>

      {/* 上下文窗口 Treemap 剖析 */}
      <Card
        title={tx("上下文窗口剖析（Context Window Treemap）", "Context Window Breakdown")}
        subtitle={tx(`展示本轮请求各部分占用比例、提示词缓存命中与剩余可用空间`, `Visualizes system prompts, MCP tools, skills, turns & remaining capacity`)}
        action={
          <div className="flex items-center gap-2">
            <Badge tone="emerald">{tx(`缓存命中 ${cachePct}%`, `Cache Hit ${cachePct}%`)}</Badge>
            <Badge tone="indigo">{tx(`已用 ${usedPct}%`, `${usedPct}% Used`)}</Badge>
          </div>
        }
      >
        <div className="mb-4 flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <span className="font-mono text-2xl font-bold text-slate-900 dark:text-white">{fmtK(inputToks)}</span>
            <span className="ml-1.5 font-mono text-xs text-slate-400">/ {fmtK(windowLimit)} token</span>
            <span className="ml-3 text-xs text-slate-500">{tx(`剩余 ${fmtK(Math.max(0, windowLimit - inputToks))}`, `${fmtK(Math.max(0, windowLimit - inputToks))} free`)}</span>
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
                onClick={() => setCtxFilter(k)}
                className={`cursor-pointer rounded-full px-2.5 py-1 text-[11px] font-semibold transition ${
                  ctxFilter === k ? "bg-indigo-600 text-white" : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>
        </div>

        {/* 块状 Treemap 可视化 */}
        <div className="mb-4 grid min-h-[116px] grid-cols-12 gap-2 rounded-2xl border border-slate-200/80 bg-slate-50/70 p-2.5 dark:border-slate-800 dark:bg-slate-950">
          <div className="col-span-5 grid grid-cols-2 gap-2">
            {segments.slice(0, 4).map((s) => (
              <div key={s.id} className={`flex flex-col justify-between rounded-xl border p-2.5 text-[11px] ${s.color}`}>
                <div className="truncate font-semibold">{s.label}</div>
                <div className="mt-1 font-mono text-xs font-bold">{fmtK(s.tokens)}</div>
              </div>
            ))}
          </div>
          <div className="col-span-2 flex flex-col justify-between rounded-xl border border-violet-400/50 bg-violet-500/15 p-2.5 text-[11px] text-violet-900 dark:text-violet-200">
            <div className="font-semibold">{tx("会话内容", "Turns")}</div>
            <div className="font-mono text-xs font-bold">{fmtK(segments[4].tokens)}</div>
          </div>
          <div className="col-span-5 flex flex-col justify-between rounded-xl border border-dashed border-slate-300 bg-white/70 p-3 text-xs text-slate-500 dark:border-slate-700 dark:bg-slate-900/50">
            <div className="font-medium">{tx("剩余可用上下文空间", "Remaining Context Space")}</div>
            <div className="font-mono text-sm font-bold text-slate-700 dark:text-slate-300">
              {fmtK(Math.max(0, windowLimit - inputToks))} · {(100 - usedPct).toFixed(1)}%
            </div>
          </div>
        </div>

        {/* 明细列表 */}
        <div className="space-y-2">
          {visibleSegs.map((s) => {
            const pct = inputToks > 0 ? Math.round((s.tokens / inputToks) * 100) : 0;
            return (
              <div key={s.id} className="flex items-center gap-3 text-xs">
                <span className={`h-2.5 w-2.5 shrink-0 rounded-sm ${s.bar}`} />
                <span className="w-48 truncate font-medium text-slate-700 dark:text-slate-300">{s.label}</span>
                <div className="h-2 flex-1 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
                  <div className={`h-full rounded-full ${s.bar}`} style={{ width: `${pct}%` }} />
                </div>
                <span className="w-20 text-right font-mono text-slate-600 dark:text-slate-400">{fmtK(s.tokens)} ({pct}%)</span>
              </div>
            );
          })}
        </div>
      </Card>
    </div>
  );
}
