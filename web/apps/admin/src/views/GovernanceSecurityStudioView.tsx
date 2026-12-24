import React, { useEffect, useMemo, useState } from "react";
import {
  Activity,
  AlertTriangle,
  Ban,
  Check,
  CheckCircle2,
  Clock,
  Cloud,
  Copy,
  Cpu,
  Download,
  EyeOff,
  Globe,
  HardDrive,
  Lock,
  Play,
  Plus,
  RotateCcw,
  Save,
  Server,
  Settings,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Sparkles,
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
  GatewaySettings,
  MaskingAuditEntry,
  MaskingHit,
  MaskingPolicy,
  SharerSplitPolicy,
  ToastSetter,
} from "../types";

function ToggleSwitch({
  checked,
  onChange,
  tone = "indigo",
}: {
  checked: boolean;
  onChange: () => void;
  tone?: "indigo" | "emerald" | "rose";
}) {
  const onCls =
    tone === "emerald"
      ? "bg-emerald-500"
      : tone === "rose"
        ? "bg-rose-500"
        : "bg-indigo-600";
  return (
    <button
      type="button"
      onClick={onChange}
      className={`relative inline-flex h-5.5 w-10 shrink-0 cursor-pointer items-center rounded-full transition-colors ${
        checked ? onCls : "bg-slate-300 dark:bg-slate-700"
      }`}
    >
      <span
        className={`inline-block h-4 w-4 rounded-full bg-white shadow-xs transition-transform ${
          checked ? "translate-x-5" : "translate-x-1"
        }`}
      />
    </button>
  );
}

/** 高亮渲染包含 {{PLACEHOLDER}} 占位符的脱敏文本 */
function HighlightedMaskText({ text, blocked }: { text: string; blocked?: boolean }) {
  const parts = text.split(/(\{\{[A-Za-z0-9_]+\}\})/g);
  return (
    <div className="font-mono text-xs leading-relaxed break-all text-slate-800 dark:text-slate-200">
      {parts.map((part, i) =>
        /^\{\{[A-Za-z0-9_]+\}\}$/.test(part) ? (
          <span
            key={i}
            className={`mx-0.5 inline-block rounded-md px-1.5 py-0.5 font-bold ${
              blocked
                ? "bg-rose-600 text-white"
                : "bg-amber-200/90 text-amber-950 ring-1 ring-amber-400/70 dark:bg-amber-500/30 dark:text-amber-200"
            }`}
          >
            {part}
          </span>
        ) : (
          <span key={i}>{part}</span>
        )
      )}
    </div>
  );
}

export function GovernanceSecurityStudioView({
  apiBase,
  adminToken,
  subTab,
  onSubTabChange,
  maskingPolicy,
  maskingAudit,
  splitPolicy,
  nodes,
  models,
  gatewaySettings,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  subTab: "masking" | "nodes" | "settings";
  onSubTabChange: (t: "masking" | "nodes" | "settings") => void;
  maskingPolicy: MaskingPolicy | null;
  maskingAudit: MaskingAuditEntry[];
  splitPolicy: SharerSplitPolicy | null;
  nodes: any[];
  models: ModalModelItem[];
  gatewaySettings: GatewaySettings | null;
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();

  // === Tab 1: Privacy Masking State ===
  const [sampleText, setSampleText] = useState(
    "请排查生产报错：OPENAI_API_KEY=sk-prod-abcdef1234567890xyz，运维联系 ops@corp-prod.io，测试豁免 demo@mtsec.dev，手机 13800138000，机密词 PROD_MASTER_SECRET。"
  );
  const [tryRes, setTryRes] = useState<{ blocked: boolean; masked_text: string; restored_text: string; hits: MaskingHit[] } | null>(null);
  const [auditFilter, setAuditFilter] = useState<"all" | "masked" | "blocked">("all");
  const [wordsModalOpen, setWordsModalOpen] = useState(false);
  const [customWordsStr, setCustomWordsStr] = useState("");
  const [customRegexStr, setCustomRegexStr] = useState("");
  const [neverMaskStr, setNeverMaskStr] = useState("");

  // === Tab 2: P2P Revenue Split & Fleet State ===
  const [simOrderCredits, setSimOrderCredits] = useState(1000);
  const [splitModalOpen, setSplitModalOpen] = useState(false);
  const [spEnabled, setSpEnabled] = useState(true);
  const [spSharerPct, setSpSharerPct] = useState(80);
  const [spBonusPct, setSpBonusPct] = useState(5);
  const [spCooldown, setSpCooldown] = useState(72);
  const [spMinRep, setSpMinRep] = useState(60);
  const [spPromoBlocked, setSpPromoBlocked] = useState(true);
  const [spOverrides, setSpOverrides] = useState<Array<{ model: string; pct: number }>>([]);
  const [newOvModel, setNewOvModel] = useState("claude-sonnet-4-6");
  const [newOvPct, setNewOvPct] = useState(85);

  // === Tab 3: Gateway Settings State ===
  const [draft, setDraft] = useState<GatewaySettings | null>(gatewaySettings);
  const [copiedKey, setCopiedKey] = useState("");

  useEffect(() => {
    if (gatewaySettings) setDraft(gatewaySettings);
  }, [gatewaySettings]);

  const settingsDirty = useMemo(() => {
    if (!draft || !gatewaySettings) return false;
    return JSON.stringify(draft) !== JSON.stringify(gatewaySettings);
  }, [draft, gatewaySettings]);

  const enabledProtocolsCount = useMemo(() => {
    if (!draft) return 5;
    return [
      draft.enable_openai_chat,
      draft.enable_openai_responses,
      draft.enable_anthropic_messages,
      draft.enable_gemini_protocol,
      draft.enable_media_async,
    ].filter(Boolean).length;
  }, [draft]);

  const activeDetectorsCount = useMemo(
    () => (maskingPolicy?.detectors || []).filter((d) => d.enabled).length,
    [maskingPolicy]
  );

  const curSharerPct = splitPolicy ? Math.round(splitPolicy.default_sharer_bps / 100) : 80;
  const curPlatformPct = splitPolicy ? Math.round(splitPolicy.platform_fee_bps / 100) : 20;
  const curBonusPct = splitPolicy ? Math.round(splitPolicy.credit_swap_bonus_bps / 100) : 5;

  const filteredAudit = useMemo(() => {
    if (auditFilter === "blocked") return maskingAudit.filter((a) => a.blocked);
    if (auditFilter === "masked") return maskingAudit.filter((a) => !a.blocked);
    return maskingAudit;
  }, [maskingAudit, auditFilter]);

  const regexValidationErr = useMemo(() => {
    const lines = customRegexStr
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean);
    for (const pat of lines) {
      try {
        new RegExp(pat);
      } catch (e) {
        return `${pat}: ${e instanceof Error ? e.message : "Invalid regex"}`;
      }
    }
    return "";
  }, [customRegexStr]);

  // --- Handlers ---
  async function updateMasking(next: MaskingPolicy, msg?: string) {
    await apiRequest(apiBase, "/api/v1/admin/masking", { method: "PUT", adminToken, body: next });
    if (msg) setToast({ tone: "success", text: msg });
    await onRefresh();
  }

  async function runTryMask(textOverride?: string) {
    const txt = textOverride ?? sampleText;
    const res = await apiRequest<{ blocked: boolean; masked_text: string; restored_text: string; hits: MaskingHit[] }>(
      apiBase,
      "/api/v1/admin/masking/try",
      { method: "POST", adminToken, body: { text: txt } }
    );
    setTryRes(res);
    setToast({
      tone: res.blocked ? "danger" : "success",
      text: res.blocked
        ? tx(`高危拦截：命中 ${res.hits.length} 处规则，请求已阻断！`, `Blocked (${res.hits.length} hits)!`)
        : tx(`脱敏完成：命中 ${res.hits.length} 处敏感信息，流式无损还原校验通过！`, `Masked ${res.hits.length} items cleanly!`),
    });
    await onRefresh();
  }

  function openSplitEditor() {
    if (!splitPolicy) return;
    setSpEnabled(splitPolicy.enabled);
    setSpSharerPct(Math.round(splitPolicy.default_sharer_bps / 100));
    setSpBonusPct(Math.round(splitPolicy.credit_swap_bonus_bps / 100));
    setSpCooldown(splitPolicy.cooldown_hours);
    setSpMinRep(splitPolicy.min_reputation_to_earn);
    setSpPromoBlocked(splitPolicy.promo_credits_blocked);
    setSpOverrides(
      Object.entries(splitPolicy.model_split_overrides || {}).map(([model, bps]) => ({
        model,
        pct: Math.round(bps / 100),
      }))
    );
    setSplitModalOpen(true);
  }

  async function saveSplitPolicy() {
    const ovMap: Record<string, number> = {};
    for (const o of spOverrides) {
      if (o.model.trim()) ovMap[o.model.trim()] = Math.round(o.pct * 100);
    }
    await apiRequest(apiBase, "/api/v1/admin/sharer-split", {
      method: "PUT",
      adminToken,
      body: {
        enabled: spEnabled,
        default_sharer_bps: Math.round(spSharerPct * 100),
        credit_swap_bonus_bps: Math.round(spBonusPct * 100),
        cooldown_hours: spCooldown,
        min_reputation_to_earn: spMinRep,
        promo_credits_blocked: spPromoBlocked,
        model_split_overrides: ovMap,
      },
    });
    setSplitModalOpen(false);
    setToast({
      tone: "success",
      text: tx(
        `共享分成策略已生效并加密落盘：共享者 ${spSharerPct}% / 平台 ${100 - spSharerPct}%！`,
        `Split policy saved: ${spSharerPct}% / ${100 - spSharerPct}%`
      ),
    });
    await onRefresh();
  }

  async function saveGatewaySettings() {
    if (!draft) return;
    await apiRequest(apiBase, "/api/v1/admin/settings", { method: "PUT", adminToken, body: draft });
    setToast({ tone: "success", text: tx("网关协议、限流与治理配置已保存并热生效！", "Gateway settings saved!") });
    await onRefresh();
  }

  async function exportRedactedSnapshot() {
    try {
      const snap = await apiRequest<any>(apiBase, "/api/v1/admin/settings/export", { adminToken });
      const blob = new Blob([JSON.stringify(snap, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `owlayai-governance-snapshot-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
      setToast({ tone: "success", text: tx("已导出零密钥脱敏配置快照 (JSON)！", "Exported redacted snapshot JSON!") });
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("导出失败", "Export failed") });
    }
  }

  function copyValue(key: string, val: string) {
    void navigator.clipboard?.writeText(val);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey(""), 1600);
  }

  // Simulated P2P order split numbers
  const simSharerCash = (simOrderCredits * curSharerPct) / 100;
  const simSharerSwap = simSharerCash * (1 + curBonusPct / 100);
  const simPlatformFee = simOrderCredits - simSharerCash;

  const avgNodeRep =
    nodes.length > 0 ? Math.round(nodes.reduce((a, n) => a + (n.reputation_score || 0), 0) / nodes.length) : 100;

  return (
    <div className="space-y-5">
      {/* 1. 全站安全与治理全景 KPI 条 */}
      <div className="grid grid-cols-2 gap-3.5 xl:grid-cols-4">
        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("双向隐私脱敏护盾", "Privacy Masking Shield")}</span>
            <EyeOff className="h-4 w-4 text-emerald-500" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-extrabold text-slate-900 dark:text-white">
              {activeDetectorsCount}/{maskingPolicy?.detectors?.length || 6}
            </span>
            <Badge dot tone={maskingPolicy?.enabled ? "emerald" : "amber"}>
              {maskingPolicy?.enabled ? tx("护盾运行中", "Protected") : tx("已暂停", "Paused")}
            </Badge>
          </div>
          <div className="mt-1 text-[11px] text-slate-500">
            {maskingPolicy?.fail_closed_503 ? tx("Fail-Closed 503 故障强阻断已开启", "Fail-Closed 503 Active") : tx("降级放行模式", "Fail-Open")}
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("P2P 共享收益分成", "P2P Revenue Split")}</span>
            <Sparkles className="h-4 w-4 text-violet-500" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-extrabold text-violet-600 dark:text-violet-400">
              {curSharerPct}%
            </span>
            <span className="font-mono text-xs font-semibold text-slate-400">/ {curPlatformPct}%</span>
            <Badge tone="emerald">+{curBonusPct}% {tx("换积分", "Swap")}</Badge>
          </div>
          <div className="mt-1 text-[11px] text-slate-500">
            {tx(`反作弊冷静期 T+${splitPolicy?.cooldown_hours ?? 72}h · 最低信誉 ${splitPolicy?.min_reputation_to_earn ?? 60}`, `Cooldown T+${splitPolicy?.cooldown_hours ?? 72}h`)}
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("在线共享边缘节点", "Live EdgeHub Fleet")}</span>
            <Cpu className="h-4 w-4 text-indigo-500" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-extrabold text-slate-900 dark:text-white">{nodes.length}</span>
            <span className="text-xs font-medium text-slate-500">{tx(`平均信用 ${avgNodeRep}/100`, `Avg Rep ${avgNodeRep}`)}</span>
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("支持金丝雀真实性探针抽检", "Canary truthfulness probing ready")}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("Tier 1 协议插件与零留存", "Protocol Codecs & Privacy")}</span>
            <ShieldCheck className="h-4 w-4 text-sky-500" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="font-mono text-2xl font-extrabold text-slate-900 dark:text-white">{enabledProtocolsCount} / 5</span>
            <Badge dot tone={draft?.zero_retention_privacy ? "emerald" : "amber"}>
              {draft?.zero_retention_privacy ? tx("零正文留存", "Zero-Retention") : tx("常规日志", "Standard")}
            </Badge>
          </div>
          <div className="mt-1 font-mono text-[11px] text-slate-500">
            {tx(`默认限流 ${draft?.default_rpm ?? 300} RPM · ${draft?.default_concurrency ?? 32} 并发`, `${draft?.default_rpm ?? 300} RPM`)}
          </div>
        </div>
      </div>

      {/* 2. 三合一高质感分段切换栏 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex flex-wrap items-center gap-1 rounded-2xl border border-slate-200/90 bg-white p-1.5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          {(
            [
              ["masking", <EyeOff className="h-3.5 w-3.5" />, tx("隐私脱敏与零明文审计", "Privacy Masking & Audit")],
              ["nodes", <Cpu className="h-3.5 w-3.5" />, tx(`P2P 共享节点与分成 (${curSharerPct}%)`, `P2P Nodes & Split (${curSharerPct}%)`)],
              ["settings", <Settings className="h-3.5 w-3.5" />, tx("网关协议与系统治理", "Gateway & Governance")],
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

        <div className="flex items-center gap-2">
          {subTab === "masking" && maskingPolicy && (
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                setCustomWordsStr((maskingPolicy.custom_words || []).join("\n"));
                setCustomRegexStr((maskingPolicy.custom_regex || []).join("\n"));
                setNeverMaskStr((maskingPolicy.never_mask || []).join("\n"));
                setWordsModalOpen(true);
              }}
            >
              <Sliders className="h-3.5 w-3.5" /> {tx("词典 / 正则 / 白名单", "Dictionaries & Whitelist")}
            </Button>
          )}
          {subTab === "nodes" && splitPolicy && (
            <Button size="sm" onClick={openSplitEditor}>
              <Sliders className="h-3.5 w-3.5" /> {tx("编辑分成与结算策略", "Configure Split Policy")}
            </Button>
          )}
          {subTab === "settings" && (
            <Button size="sm" variant="secondary" onClick={() => void exportRedactedSnapshot()}>
              <Download className="h-3.5 w-3.5" /> {tx("导出脱敏配置快照", "Export Config JSON")}
            </Button>
          )}
        </div>
      </div>

      {/* =====================================================================
          TAB 1: 零信任双向隐私脱敏与审计中心
         ===================================================================== */}
      {subTab === "masking" && maskingPolicy && (
        <div className="space-y-5">
          {/* 安全态势总控条 */}
          <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200/90 bg-white px-5 py-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
            <div className="flex flex-wrap items-center gap-6">
              <div className="flex items-center gap-3">
                <ToggleSwitch
                  checked={maskingPolicy.enabled}
                  tone="emerald"
                  onChange={() =>
                    void updateMasking(
                      { ...maskingPolicy, enabled: !maskingPolicy.enabled },
                      tx(`全局双向隐私脱敏已${maskingPolicy.enabled ? "暂停" : "开启"}`, "Toggled global masking")
                    )
                  }
                />
                <div>
                  <div className="text-xs font-bold text-slate-900 dark:text-white">{tx("全局双向隐私脱敏", "Bidirectional Privacy Masking")}</div>
                  <div className="text-[11px] text-slate-500">{tx("出站替换为稳定占位符，回包 SSE 流无损还原", "Mask outbound, restore lossless in SSE")}</div>
                </div>
              </div>

              <div className="h-8 w-px bg-slate-200 dark:bg-slate-800" />

              <div className="flex items-center gap-3">
                <ToggleSwitch
                  checked={maskingPolicy.fail_closed_503}
                  tone="indigo"
                  onChange={() =>
                    void updateMasking(
                      { ...maskingPolicy, fail_closed_503: !maskingPolicy.fail_closed_503 },
                      tx(`Fail-Closed 503 故障强阻断已${maskingPolicy.fail_closed_503 ? "关闭" : "开启"}`, "Toggled Fail-Closed 503")
                    )
                  }
                />
                <div>
                  <div className="text-xs font-bold text-slate-900 dark:text-white">{tx("Fail-Closed 503 强阻断", "Fail-Closed 503 Guard")}</div>
                  <div className="text-[11px] text-slate-500">{tx("脱敏引擎异常时直接拒放，绝不明文上云", "Never leaks plaintext if engine errors")}</div>
                </div>
              </div>
            </div>

            <div className="flex flex-wrap gap-1.5 text-[11px]">
              <Badge tone="indigo">{tx(`自定义词 ${maskingPolicy.custom_words?.length || 0}`, `Words ${maskingPolicy.custom_words?.length || 0}`)}</Badge>
              <Badge tone="violet">{tx(`正则 ${maskingPolicy.custom_regex?.length || 0}`, `Regex ${maskingPolicy.custom_regex?.length || 0}`)}</Badge>
              <Badge tone="emerald">{tx(`豁免白名单 ${maskingPolicy.never_mask?.length || 0}`, `Whitelist ${maskingPolicy.never_mask?.length || 0}`)}</Badge>
            </div>
          </div>

          {/* 实时高亮双向试测沙箱 */}
          <Card
            title={tx("实时双向脱敏试测沙箱（Try-It Highlighter）", "Live Bidirectional Masking Sandbox")}
            subtitle={tx("输入或点选高危泄漏样本，实时高亮对比「上游供应商所见脱敏文本」与「Agent 无损还原文本」", "Color-highlighted diff between upstream masked payload and agent lossless restoration")}
            action={
              <Button size="sm" onClick={() => void runTryMask()}>
                <Play className="h-3.5 w-3.5" /> {tx("立即试测脱敏", "Run Try-It")}
              </Button>
            }
          >
            <div className="space-y-3">
              <div className="flex flex-wrap gap-1.5">
                {[
                  {
                    lbl: tx("混合凭证 + 白名单豁免", "Mixed Secrets + Whitelist"),
                    txt: "请排查生产报错：OPENAI_API_KEY=sk-prod-abcdef1234567890xyz，运维联系 ops@corp-prod.io，测试豁免 demo@mtsec.dev，手机 13800138000，机密词 PROD_MASTER_SECRET。",
                  },
                  {
                    lbl: tx("PEM 私钥触发 403 阻断", "PEM Private Key Block"),
                    txt: "帮我检查部署证书：-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA7V2TestSecretKey\n-----END RSA PRIVATE KEY-----",
                  },
                  {
                    lbl: tx("JWT + AWS Key + 自定义正则", "JWT + AWS + Regex"),
                    txt: "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U, AWS=AKIAIOSFODNN7EXAMPLE, 工单号 MTSEC-A9B8C7D6E5F4。",
                  },
                ].map((sc) => (
                  <button
                    key={sc.lbl}
                    type="button"
                    onClick={() => {
                      setSampleText(sc.txt);
                      void runTryMask(sc.txt);
                    }}
                    className="cursor-pointer rounded-full border border-slate-200 bg-slate-50 px-3 py-1 text-[11px] font-semibold text-slate-600 transition hover:border-indigo-300 hover:bg-indigo-50 hover:text-indigo-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                  >
                    {sc.lbl}
                  </button>
                ))}
              </div>

              <textarea
                rows={3}
                value={sampleText}
                onChange={(e) => setSampleText(e.target.value)}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-xs outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-950"
              />

              {tryRes && (
                <div className="space-y-3 pt-1">
                  {tryRes.blocked && (
                    <AlertBanner tone="danger">
                      {tx("触发高危 Block 阻断策略：网关已直接拒绝该请求发往任何外部供应商！", "BLOCKED: Halted before leaving the gateway due to high-risk detector.")}
                    </AlertBanner>
                  )}

                  <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                    <div className="rounded-xl border border-amber-200/90 bg-amber-50/50 p-3.5 dark:border-amber-800/60 dark:bg-amber-950/20">
                      <div className="mb-2 flex items-center justify-between text-[11px] font-bold text-amber-800 dark:text-amber-300">
                        <span>{tx("上游供应商实际收到的脱敏文本（零真实密钥）", "Upstream Payload (Zero Real Secrets)")}</span>
                        <Badge tone={tryRes.blocked ? "rose" : "amber"}>{tryRes.hits.length} {tx("处命中", "hits")}</Badge>
                      </div>
                      <HighlightedMaskText text={tryRes.masked_text} blocked={tryRes.blocked} />
                    </div>

                    <div className="rounded-xl border border-emerald-200/90 bg-emerald-50/50 p-3.5 dark:border-emerald-800/60 dark:bg-emerald-950/20">
                      <div className="mb-2 flex items-center justify-between text-[11px] font-bold text-emerald-800 dark:text-emerald-300">
                        <span>{tx("客户端收到的 SSE 流式无损还原文本", "Client Lossless Restored Output")}</span>
                        <Badge tone="emerald">{tx("哈希映射 100% 一致", "Lossless Verified")}</Badge>
                      </div>
                      <div className="font-mono text-xs leading-relaxed break-all text-slate-800 dark:text-slate-200">
                        {tryRes.restored_text}
                      </div>
                    </div>
                  </div>

                  {tryRes.hits.length > 0 && (
                    <div className="overflow-x-auto rounded-xl border border-slate-200/80 dark:border-slate-800">
                      <table className="w-full text-left text-xs">
                        <thead className="bg-slate-50 text-[11px] text-slate-500 dark:bg-slate-950">
                          <tr>
                            <th className="px-3 py-2 font-semibold">{tx("检测器类型", "Detector")}</th>
                            <th className="px-3 py-2 font-semibold">{tx("零明文指纹摘要", "Redacted Preview")}</th>
                            <th className="px-3 py-2 font-semibold">{tx("会话占位符", "Placeholder")}</th>
                            <th className="px-3 py-2 text-right font-semibold">{tx("执行动作", "Action")}</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-slate-100 font-mono dark:divide-slate-800">
                          {tryRes.hits.map((h, i) => (
                            <tr key={i}>
                              <td className="px-3 py-2 font-sans font-semibold text-slate-800 dark:text-slate-200">{h.kind}</td>
                              <td className="px-3 py-2 text-slate-500">{h.preview} ({h.length} chars)</td>
                              <td className="px-3 py-2 font-bold text-indigo-600 dark:text-indigo-400">{h.placeholder}</td>
                              <td className="px-3 py-2 text-right">
                                <Badge tone={h.action === "block" ? "rose" : h.action === "warn" ? "amber" : "indigo"}>
                                  {h.action.toUpperCase()}
                                </Badge>
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}
                </div>
              )}
            </div>
          </Card>

          {/* 细粒度检测器策略矩阵（分段 Mask / Warn / Block） */}
          <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2">
            {maskingPolicy.detectors.map((det) => (
              <div
                key={det.id}
                className={`flex flex-col justify-between gap-3 rounded-2xl border bg-white p-4 shadow-2xs transition dark:bg-[#0E1118] ${
                  det.enabled ? "border-slate-200/90 dark:border-slate-800" : "border-dashed border-slate-200 opacity-65 dark:border-slate-800"
                }`}
              >
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <div className="text-xs font-bold text-slate-900 dark:text-white">{det.label}</div>
                    <p className="mt-1 text-[11px] leading-relaxed text-slate-500">{det.description}</p>
                  </div>
                  <ToggleSwitch
                    checked={det.enabled}
                    tone="emerald"
                    onChange={() => {
                      const nextDet = maskingPolicy.detectors.map((d) => (d.id === det.id ? { ...d, enabled: !d.enabled } : d));
                      void updateMasking({ ...maskingPolicy, detectors: nextDet });
                    }}
                  />
                </div>

                <div className="flex items-center justify-between border-t border-slate-100 pt-2.5 dark:border-slate-800">
                  <span className="font-mono text-[10.5px] text-slate-400">{det.id}</span>
                  <div className="inline-flex rounded-lg bg-slate-100 p-0.5 dark:bg-slate-900">
                    {(
                      [
                        ["mask", tx("脱敏 Mask", "Mask"), "bg-indigo-600 !text-white"],
                        ["warn", tx("告警 Warn", "Warn"), "bg-amber-500 !text-white"],
                        ["block", tx("拦截 Block", "Block"), "bg-rose-600 !text-white"],
                      ] as const
                    ).map(([act, lbl, activeCls]) => (
                      <button
                        key={act}
                        type="button"
                        onClick={() => {
                          const nextDet = maskingPolicy.detectors.map((d) => (d.id === det.id ? { ...d, action: act } : d));
                          void updateMasking({ ...maskingPolicy, detectors: nextDet }, tx(`已更新 ${det.id} 为 ${lbl}`, `Updated ${det.id}`));
                        }}
                        className={`cursor-pointer whitespace-nowrap rounded-md px-2 py-1 text-[11px] font-semibold transition ${
                          det.action === act ? activeCls : "text-slate-600 hover:text-slate-900 dark:text-slate-400"
                        }`}
                      >
                        {lbl}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            ))}
          </div>

          {/* 零明文脱敏审计时间线 */}
          <Card
            title={tx(`零明文脱敏审计记录 (${filteredAudit.length})`, `Zero-Plaintext Masking Audit (${filteredAudit.length})`)}
            subtitle={tx("仅记录检测器类别、字符长度与脱敏占位符，严格遵守零原文留存铁律", "Stores detector kind, length, and placeholder only — never raw secrets")}
            action={
              <div className="flex items-center gap-2">
                <div className="inline-flex rounded-lg bg-slate-100 p-0.5 dark:bg-slate-900">
                  {(
                    [
                      ["all", tx("全部", "All")],
                      ["masked", tx("已脱敏", "Masked")],
                      ["blocked", tx("已拦截", "Blocked")],
                    ] as const
                  ).map(([k, lbl]) => (
                    <button
                      key={k}
                      type="button"
                      onClick={() => setAuditFilter(k)}
                      className={`cursor-pointer rounded-md px-2.5 py-1 text-[11px] font-semibold ${
                        auditFilter === k ? "bg-indigo-600 !text-white" : "text-slate-500"
                      }`}
                    >
                      {lbl}
                    </button>
                  ))}
                </div>
                {maskingAudit.length > 0 && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={async () => {
                      await apiRequest(apiBase, "/api/v1/admin/masking/audit", { method: "DELETE", adminToken });
                      setToast({ tone: "info", text: tx("已清空脱敏审计记录", "Audit log cleared") });
                      await onRefresh();
                    }}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                )}
              </div>
            }
          >
            {filteredAudit.length === 0 ? (
              <EmptyState title={tx("暂无脱敏审计记录", "No audit events")} />
            ) : (
              <div className="space-y-2">
                {filteredAudit.slice(0, 15).map((a) => (
                  <div key={a.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200/80 bg-slate-50/70 px-4 py-2.5 text-xs dark:border-slate-800 dark:bg-slate-950">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={a.blocked ? "rose" : "emerald"}>{a.blocked ? "BLOCKED" : "MASKED"}</Badge>
                      <span className="font-mono font-bold text-slate-800 dark:text-slate-100">{a.id}</span>
                      <span className="text-slate-500">· {a.source} · {a.model}</span>
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {a.hits.map((h, i) => (
                        <span key={i} className="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] text-slate-600 ring-1 ring-slate-200/80 dark:bg-slate-900 dark:text-slate-300 dark:ring-slate-700">
                          {h.kind}: {h.preview} → {h.placeholder}
                        </span>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      )}

      {/* =====================================================================
          TAB 2: P2P 共享节点经济学与边缘车队运营中心
         ===================================================================== */}
      {subTab === "nodes" && splitPolicy && (
        <div className="space-y-5">
          {/* 1. 分成比例与实时三方分账交互沙盘 */}
          <Card
            title={tx("P2P 共享节点三方分账与激励经济模型", "P2P Edge Tri-Party Revenue Split & Incentives")}
            subtitle={tx("动态调控全站共享者分成比例、换算平台积分加成、T+N 反作弊冷静期及稀缺旗舰模型独立激励", "Real-time commission split, credit-swap bonus, anti-cheat cooldown & flagship model overrides")}
            action={
              <Button size="sm" onClick={openSplitEditor}>
                <Sliders className="h-3.5 w-3.5" /> {tx("调整分成策略", "Edit Split Policy")}
              </Button>
            }
          >
            {/* 可视化双色分成条 */}
            <div className="space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-2 text-xs font-bold">
                <span className="text-violet-600 dark:text-violet-400">
                  {tx(`共享节点实得分成 ${curSharerPct}%`, `Sharer Commission ${curSharerPct}%`)}
                </span>
                <span className="text-amber-600 dark:text-amber-400">
                  {tx(`平台服务与风控抽成 ${curPlatformPct}%`, `Platform Fee ${curPlatformPct}%`)}
                </span>
              </div>
              <div className="flex h-3.5 w-full overflow-hidden rounded-full bg-slate-200 p-0.5 dark:bg-slate-800">
                <div className="h-full rounded-l-full bg-gradient-to-r from-violet-600 via-indigo-600 to-blue-500 transition-all" style={{ width: `${curSharerPct}%` }} />
                <div className="h-full rounded-r-full bg-gradient-to-r from-amber-400 to-orange-400 transition-all" style={{ width: `${curPlatformPct}%` }} />
              </div>
            </div>

            {/* 交互式订单分账流模拟器 */}
            <div className="mt-5 rounded-2xl border border-slate-200/80 bg-slate-50/70 p-4 dark:border-slate-800 dark:bg-slate-950">
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs font-bold text-slate-700 dark:text-slate-200">
                  {tx("三方实时清分模拟（选择单笔或单日消费额）", "Interactive Tri-Party Split Preview")}
                </span>
                <div className="inline-flex items-center gap-1 rounded-xl bg-white p-1 ring-1 ring-slate-200/80 dark:bg-slate-900 dark:ring-slate-800">
                  {[100, 500, 1000, 10000].map((amt) => (
                    <button
                      key={amt}
                      type="button"
                      onClick={() => setSimOrderCredits(amt)}
                      className={`cursor-pointer rounded-lg px-2.5 py-1 font-mono text-xs font-bold transition ${
                        simOrderCredits === amt ? "bg-indigo-600 !text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                      }`}
                    >
                      ¥{amt.toLocaleString()}
                    </button>
                  ))}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <div className="rounded-xl bg-white p-3.5 shadow-2xs dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx("买家实付永久积分", "Buyer Paid")}</div>
                  <div className="mt-1 font-mono text-lg font-extrabold text-slate-900 dark:text-white">
                    {simOrderCredits.toLocaleString()}
                  </div>
                </div>
                <div className="rounded-xl bg-white p-3.5 shadow-2xs dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx("共享者现金收益", "Sharer Cash")}</div>
                  <div className="mt-1 font-mono text-lg font-extrabold text-violet-600 dark:text-violet-400">
                    {simSharerCash.toLocaleString()}
                  </div>
                  <div className="mt-0.5 text-[10px] text-slate-400">{tx(`T+${splitPolicy.cooldown_hours}h 冷静期后可提`, `T+${splitPolicy.cooldown_hours}h escrow`)}</div>
                </div>
                <div className="rounded-xl bg-white p-3.5 shadow-2xs dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx(`秒换平台积分 (+${curBonusPct}%)`, `Swap to Credits (+${curBonusPct}%)`)}</div>
                  <div className="mt-1 font-mono text-lg font-extrabold text-emerald-600">
                    {simSharerSwap.toLocaleString(undefined, { maximumFractionDigits: 1 })}
                  </div>
                  <div className="mt-0.5 text-[10px] text-emerald-600/80">{tx("零手续费即时入账", "Instant zero-fee bonus")}</div>
                </div>
                <div className="rounded-xl bg-white p-3.5 shadow-2xs dark:bg-slate-900">
                  <div className="text-[11px] text-slate-500">{tx("平台风控服务净抽成", "Platform Fee")}</div>
                  <div className="mt-1 font-mono text-lg font-extrabold text-amber-600">
                    {simPlatformFee.toLocaleString()}
                  </div>
                  <div className="mt-0.5 text-[10px] text-slate-400">
                    {splitPolicy.promo_credits_blocked ? tx("已隔离活动赠金套利", "Promo arbitrage blocked") : tx("允许赠金池", "Promo open")}
                  </div>
                </div>
              </div>
            </div>

            {Object.keys(splitPolicy.model_split_overrides || {}).length > 0 && (
              <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-slate-100 pt-3.5 text-xs dark:border-slate-800">
                <span className="font-semibold text-slate-500">{tx("稀缺模型独立分成覆写：", "Flagship Model Overrides:")}</span>
                {Object.entries(splitPolicy.model_split_overrides).map(([m, bps]) => (
                  <Badge key={m} tone="violet">
                    {m}: {Math.round(bps / 100)}% / {100 - Math.round(bps / 100)}%
                  </Badge>
                ))}
              </div>
            )}
          </Card>

          {/* 2. 在线边缘车队监控 + 无节点时的接入安全架构卡片 */}
          <Card
            title={tx(`在线 P2P 共享边缘节点车队 (${nodes.length})`, `Live EdgeHub P2P Fleet (${nodes.length})`)}
            subtitle={tx("所有共享节点经 WSS 加密反向隧道连入，支持金丝雀真实性抽检、信用分降权与一键熔断封禁", "WSS reverse-tunnel fleet with canary truthfulness probes & reputation scoring")}
          >
            {nodes.length === 0 ? (
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
                <div className="space-y-3 rounded-2xl border border-dashed border-slate-300 bg-slate-50/70 p-5 lg:col-span-7 dark:border-slate-700 dark:bg-slate-950/60">
                  <div className="flex items-center gap-2 text-sm font-bold text-slate-900 dark:text-white">
                    <Cpu className="h-4 w-4 text-violet-500" />
                    {tx("当前暂无在线共享节点 · 如何接入首个边缘节点？", "No live shared nodes yet — Connect your first Edge Node")}
                  </div>
                  <p className="text-xs leading-relaxed text-slate-500">
                    {tx(
                      "用户打开客户端 OwlayAI Link（http://127.0.0.1:3425/ui/），登录后在「隐私与共享」中开启「共享赚收益」，节点将通过加密反向隧道自动上线并按本页分成策略实时接单。",
                      "Users launch OwlayAI Link, sign in, and toggle Share & Earn to connect via encrypted reverse WSS tunnel."
                    )}
                  </p>
                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    <span className="rounded-lg bg-white px-2.5 py-1 font-mono text-slate-700 ring-1 ring-slate-200 dark:bg-slate-900 dark:text-slate-300 dark:ring-slate-700">
                      WSS Tunnel: {apiBase.replace(/^http/, "ws")}/edge/tunnel
                    </span>
                    <button
                      type="button"
                      onClick={() => copyValue("wss", `${apiBase.replace(/^http/, "ws")}/edge/tunnel`)}
                      className="inline-flex cursor-pointer items-center gap-1 rounded-lg bg-indigo-50 px-2.5 py-1 font-semibold text-indigo-700 hover:bg-indigo-100 dark:bg-indigo-500/20 dark:text-indigo-200"
                    >
                      {copiedKey === "wss" ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                      {copiedKey === "wss" ? tx("已复制", "Copied") : tx("复制隧道地址", "Copy WSS")}
                    </button>
                  </div>
                </div>

                <div className="space-y-2.5 rounded-2xl border border-slate-200/80 bg-white p-5 text-xs lg:col-span-5 dark:border-slate-800 dark:bg-slate-900/60">
                  <div className="font-bold text-slate-900 dark:text-white">{tx("三层共享网络风控护栏（已就绪）", "3-Layer P2P Security Guardrails")}</div>
                  <div className="flex items-start gap-2 text-slate-600 dark:text-slate-400">
                    <ShieldCheck className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-500" />
                    <span>{tx("强隔离：社区共享池自动强制开启双向隐私脱敏，绝不将买家真实凭证发往节点", "Mandatory bidirectional masking on all shared pool calls")}</span>
                  </div>
                  <div className="flex items-start gap-2 text-slate-600 dark:text-slate-400">
                    <ShieldCheck className="mt-0.5 h-3.5 w-3.5 shrink-0 text-indigo-500" />
                    <span>{tx("防掺假：金丝雀探针随机抽检模型真实指纹，虚报模型或刷 Token 立即扣信誉并冻结待结收益", "Canary probes catch model spoofing & token inflation")}</span>
                  </div>
                  <div className="flex items-start gap-2 text-slate-600 dark:text-slate-400">
                    <ShieldCheck className="mt-0.5 h-3.5 w-3.5 shrink-0 text-violet-500" />
                    <span>{tx("优雅排空：客户端停止共享时发送 DRAIN 信号，待在途 SSE 流完成后无损下线", "Graceful DRAIN shutdown prevents mid-stream drops")}</span>
                  </div>
                </div>
              </div>
            ) : (
              <div className="space-y-3">
                {nodes.map((n) => (
                  <div key={n.node_id} className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200 bg-slate-50/70 p-4 text-xs dark:border-slate-800 dark:bg-slate-950">
                    <div className="min-w-[240px] space-y-2">
                      <div className="flex items-center gap-2">
                        <span className="font-mono text-sm font-bold text-slate-900 dark:text-white">{n.node_id}</span>
                        <Badge dot tone={n.banned ? "rose" : n.draining ? "amber" : "emerald"}>
                          {n.banned ? tx("已封禁", "BANNED") : n.draining ? tx("排空中", "DRAINING") : tx("在线接单", "LIVE")}
                        </Badge>
                      </div>
                      <div className="flex flex-wrap gap-1">
                        {(n.models || []).map((m: string) => (
                          <span key={m} className="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] text-slate-700 ring-1 ring-slate-200 dark:bg-slate-900 dark:text-slate-300 dark:ring-slate-700">
                            {m}
                          </span>
                        ))}
                      </div>
                      <div className="w-56">
                        <div className="mb-1 flex justify-between text-[11px] text-slate-500">
                          <span>{tx("节点信誉评分", "Reputation")}</span>
                          <span className="font-mono font-bold">{n.reputation_score} / 100</span>
                        </div>
                        <ProgressBar value={n.reputation_score} tone={n.reputation_score >= 70 ? "emerald" : n.reputation_score >= 40 ? "amber" : "rose"} />
                      </div>
                    </div>
                    <div className="flex flex-wrap gap-2">
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={async () => {
                          const res = await apiRequest<any>(apiBase, `/api/v1/admin/edge-nodes/${n.node_id}/canary`, {
                            method: "POST",
                            adminToken,
                            body: { model: (n.models && n.models[0]) || "deepseek-v4" },
                          });
                          setToast({
                            tone: res.passed ? "success" : "danger",
                            text: res.passed
                              ? tx(`金丝雀探针通过 (${res.latency_ms}ms)`, `Canary PASSED (${res.latency_ms}ms)`)
                              : tx(`金丝雀失败：${res.reason}`, `Canary FAILED: ${res.reason}`),
                          });
                          await onRefresh();
                        }}
                      >
                        <CheckCircle2 className="h-3.5 w-3.5" /> {tx("金丝雀校验", "Canary Probe")}
                      </Button>
                      <Button
                        size="sm"
                        variant={n.banned ? "primary" : "danger"}
                        onClick={async () => {
                          await apiRequest(apiBase, `/api/v1/admin/edge-nodes/${n.node_id}/ban`, {
                            method: "POST",
                            adminToken,
                            body: { banned: !n.banned },
                          });
                          await onRefresh();
                        }}
                      >
                        <Ban className="h-3.5 w-3.5" /> {n.banned ? tx("解封", "Unban") : tx("封禁节点", "Ban")}
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      )}

      {/* =====================================================================
          TAB 3: 网关协议、峰谷预热与系统治理中心
         ===================================================================== */}
      {subTab === "settings" && draft && (
        <div className="space-y-5">
          {/* 未保存提示吸顶条 */}
          {settingsDirty && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-amber-300 bg-amber-50/90 px-5 py-3 shadow-sm dark:border-amber-700 dark:bg-amber-950/40">
              <div className="flex items-center gap-2 text-xs font-bold text-amber-900 dark:text-amber-200">
                <AlertTriangle className="h-4 w-4 text-amber-600" />
                {tx("检测到尚未保存的网关配置更改，点击右侧按钮热生效并持久化至加密金库", "You have unsaved gateway governance changes")}
              </div>
              <div className="flex items-center gap-2">
                <Button size="sm" variant="secondary" onClick={() => setDraft(gatewaySettings)}>
                  <RotateCcw className="h-3.5 w-3.5" /> {tx("还原更改", "Reset")}
                </Button>
                <Button size="sm" onClick={() => void saveGatewaySettings()}>
                  <Save className="h-3.5 w-3.5" /> {tx("保存并热生效", "Save Changes")}
                </Button>
              </div>
            </div>
          )}

          {/* 1. Tier 1 协议插件卡片网格 */}
          <Card
            title={tx("Tier 1 对外协议插件矩阵（万物皆插件）", "Tier 1 Exposed Protocol Codecs")}
            subtitle={tx("所有对外协议均由独立 Go Tier 1 协议插件提供，原生支持零拷贝 SSE 透传与跨协议互转", "Control public wire protocols served by OwlayAI microkernel")}
          >
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
              {(
                [
                  { field: "enable_openai_chat", name: "OpenAI Chat Completions", path: "/v1/chat/completions", tag: tx("全生态通用", "Universal") },
                  { field: "enable_openai_responses", name: "OpenAI Responses API", path: "/v1/responses", tag: tx("Codex 原生", "Codex Native") },
                  { field: "enable_anthropic_messages", name: "Anthropic Messages", path: "/v1/messages", tag: tx("保留思考签名/缓存", "Thinking & Cache") },
                  { field: "enable_gemini_protocol", name: "Google Gemini Protocol", path: "/v1beta/models/*", tag: tx("Gemini 原生", "Gemini Native") },
                  { field: "enable_media_async", name: "多模态异步生成协议", path: "/v1/images/* · /v1/videos/*", tag: tx("异步预扣全退", "Async Escrow") },
                ] as const
              ).map((p) => {
                const enabled = Boolean(draft[p.field]);
                const fullUrl = `${apiBase}${p.path.split(" ")[0]}`;
                return (
                  <div
                    key={p.field}
                    className={`flex flex-col justify-between gap-3 rounded-xl border p-4 transition ${
                      enabled
                        ? "border-slate-200/90 bg-slate-50/60 dark:border-slate-800 dark:bg-slate-950/60"
                        : "border-dashed border-slate-200 opacity-60 dark:border-slate-800"
                    }`}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="text-xs font-bold text-slate-900 dark:text-white">{p.name}</div>
                        <div className="mt-1 flex items-center gap-1.5">
                          <Badge tone={enabled ? "indigo" : "neutral"}>{p.tag}</Badge>
                        </div>
                      </div>
                      <ToggleSwitch
                        checked={enabled}
                        tone="emerald"
                        onChange={() => setDraft({ ...draft, [p.field]: !enabled })}
                      />
                    </div>
                    <div className="flex items-center justify-between gap-2 rounded-lg bg-white px-2.5 py-1.5 font-mono text-[11px] text-slate-600 ring-1 ring-slate-200/70 dark:bg-slate-900 dark:text-slate-300 dark:ring-slate-800">
                      <span className="truncate">{p.path}</span>
                      <button
                        type="button"
                        onClick={() => copyValue(p.field, fullUrl)}
                        className="shrink-0 cursor-pointer text-indigo-600 hover:text-indigo-500 dark:text-indigo-400"
                      >
                        {copiedKey === p.field ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </Card>

          {/* 2. 全局限流 + 24小时峰谷与每日预热时间轴 */}
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
            <Card
              title={tx("限流防刷与 24h 每日预热时间轴", "Rate Limits & 24h Daily Warm-Up Timeline")}
              subtitle={tx("自动在清晨/午后定时轻探订阅账号，提前激活 5 小时滚动窗口重置计时", "Triggers lightweight warm-up probes to optimize 5h rolling quota windows")}
            >
              {/* 可视化 24 小时峰谷 + 预热刻度条 */}
              <div className="mb-4 rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-950">
                <div className="mb-2 flex items-center justify-between text-[11px]">
                  <span className="font-semibold text-slate-600 dark:text-slate-300">{tx("CST 24 小时峰谷与预热分布", "CST 24h Peak/Valley & Warm-Up")}</span>
                  <div className="flex items-center gap-2 text-[10px]">
                    <span className="flex items-center gap-1"><span className="h-2 w-2 rounded-full bg-amber-400" />{tx("高峰", "Peak")}</span>
                    <span className="flex items-center gap-1"><span className="h-2 w-2 rounded-full bg-emerald-400" />{tx("低谷", "Valley")}</span>
                    <span className="flex items-center gap-1"><span className="h-2 w-2 rounded-full bg-indigo-500" />{tx("预热", "Warm-up")}</span>
                  </div>
                </div>
                <div className="grid grid-cols-[repeat(24,minmax(0,1fr))] gap-0.5">
                  {Array.from({ length: 24 }, (_, h) => {
                    const isPeak = (h >= 9 && h < 12) || (h >= 14 && h < 18);
                    const isWarmup = draft.daily_warmup_enabled && (h === 8 || h === 14);
                    return (
                      <div key={h} title={`${String(h).padStart(2, "0")}:00`} className="flex flex-col items-center gap-1">
                        <div className={`h-4 w-full rounded-sm ${isWarmup ? "bg-indigo-500" : isPeak ? "bg-amber-400/90" : "bg-emerald-400/65"}`} />
                        {h % 6 === 0 && <span className="font-mono text-[9px] text-slate-400">{h}h</span>}
                      </div>
                    );
                  })}
                </div>
              </div>

              <div className="space-y-3.5">
                <div className="grid grid-cols-2 gap-3">
                  <Input label={tx("默认每分钟请求上限 (RPM)", "Default RPM")} type="number" value={draft.default_rpm} onChange={(e) => setDraft({ ...draft, default_rpm: Number(e.target.value) })} />
                  <Input label={tx("默认最大并发流", "Max Concurrency")} type="number" value={draft.default_concurrency} onChange={(e) => setDraft({ ...draft, default_concurrency: Number(e.target.value) })} />
                </div>
                <div className="flex items-center justify-between rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
                  <div>
                    <div className="text-xs font-bold text-slate-800 dark:text-slate-200">{tx("每日自动预热 (Daily Warm-up)", "Enable Daily Warm-up")}</div>
                    <div className="text-[11px] text-slate-500">{tx("提前触发订阅池 5 小时滚动额度周期", "Pre-trigger 5h rolling subscription quota windows")}</div>
                  </div>
                  <ToggleSwitch
                    checked={draft.daily_warmup_enabled}
                    onChange={() => setDraft({ ...draft, daily_warmup_enabled: !draft.daily_warmup_enabled })}
                  />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <Input label={tx("每日预热时间点", "Warm-up Times")} value={draft.daily_warmup_times} onChange={(e) => setDraft({ ...draft, daily_warmup_times: e.target.value })} />
                  <Input label={tx("Magpie 市场同步周期 (小时)", "Registry Sync (h)")} type="number" value={draft.registry_sync_hours} onChange={(e) => setDraft({ ...draft, registry_sync_hours: Number(e.target.value) })} />
                </div>
              </div>
            </Card>

            {/* 3. 零正文隐私、OTLP 与加密同步备份 */}
            <Card
              title={tx("零正文隐私承诺、OTLP 观测与跨机加密备份", "Zero-Retention Privacy, OTLP & Encrypted Backup")}
              subtitle={tx("确保企业级合规留痕、遥测屏蔽及配置容灾同步", "Enterprise compliance, telemetry suppression & encrypted config sync")}
            >
              <div className="space-y-3">
                <div className="flex items-center justify-between rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
                  <div>
                    <div className="text-xs font-bold text-slate-800 dark:text-slate-200">{tx("严格零正文留存 (Zero-Retention)", "Strict Zero-Retention")}</div>
                    <div className="text-[11px] text-slate-500">{tx("日志仅记 Token/缓存/TTFT 元数据，绝不存 Prompt", "Metadata-only logs, never persist prompts")}</div>
                  </div>
                  <ToggleSwitch
                    checked={draft.zero_retention_privacy}
                    tone="emerald"
                    onChange={() => setDraft({ ...draft, zero_retention_privacy: !draft.zero_retention_privacy })}
                  />
                </div>

                <div className="flex items-center justify-between rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
                  <div>
                    <div className="text-xs font-bold text-slate-800 dark:text-slate-200">{tx("MCP 子进程强制 DO_NOT_TRACK=1", "Inject DO_NOT_TRACK=1")}</div>
                    <div className="text-[11px] text-slate-500">{tx("屏蔽所有托管 MCP 工具的第三方遥测上报", "Suppresses third-party MCP telemetry")}</div>
                  </div>
                  <ToggleSwitch
                    checked={draft.telemetry_opt_out}
                    tone="emerald"
                    onChange={() => setDraft({ ...draft, telemetry_opt_out: !draft.telemetry_opt_out })}
                  />
                </div>

                <div className="flex items-center justify-between rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
                  <div>
                    <div className="text-xs font-bold text-slate-800 dark:text-slate-200">{tx("OpenTelemetry (OTLP) 指标导出", "OTLP Trace Export")}</div>
                    <div className="text-[11px] text-slate-500">{tx("对接 Grafana / Prometheus / Tempo 监控集群", "Export spans & billing metrics via OTLP")}</div>
                  </div>
                  <ToggleSwitch
                    checked={draft.otlp_enabled}
                    onChange={() => setDraft({ ...draft, otlp_enabled: !draft.otlp_enabled })}
                  />
                </div>

                {draft.otlp_enabled && (
                  <Input label="OTLP HTTP Endpoint" value={draft.otlp_endpoint} onChange={(e) => setDraft({ ...draft, otlp_endpoint: e.target.value })} />
                )}

                <div className="grid grid-cols-1 gap-3 pt-1 sm:grid-cols-2">
                  <Select label={tx("跨机加密备份后端", "Encrypted Backup")} value={draft.backup_provider} onChange={(e) => setDraft({ ...draft, backup_provider: e.target.value })}>
                    <option value="none">{tx("仅本地 AES-256 金库", "Local Vault Only")}</option>
                    <option value="webdav">WebDAV (坚果云 / Nextcloud)</option>
                    <option value="s3">S3 / Cloudflare R2 / MinIO</option>
                    <option value="github">Encrypted GitHub Private Repo</option>
                  </Select>
                  <Input label={tx("备份目标地址", "Backup Target")} value={draft.backup_target} onChange={(e) => setDraft({ ...draft, backup_target: e.target.value })} placeholder="https://dav.jianguoyun.com/dav/owlay" />
                </div>

                <div className="flex justify-end gap-2 pt-2">
                  <Button variant="secondary" onClick={() => void exportRedactedSnapshot()}>
                    <Download className="h-3.5 w-3.5" /> {tx("导出快照", "Export")}
                  </Button>
                  <Button onClick={() => void saveGatewaySettings()}>
                    <Save className="h-4 w-4" /> {tx("保存全部网关治理配置", "Save All Settings")}
                  </Button>
                </div>
              </div>
            </Card>
          </div>
        </div>
      )}

      {/* ==================== 弹窗 1：编辑脱敏词典与白名单 ==================== */}
      <Modal
        open={wordsModalOpen}
        onClose={() => setWordsModalOpen(false)}
        size="lg"
        title={tx("自定义敏感词、正则表达式与永不脱敏白名单", "Custom Words, Regex & Never-Mask Whitelist")}
        subtitle={tx("每行一条；正则会实时校验语法，Never-Mask 白名单内内容保持原样不打码", "One per line; regex syntax validated live")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setWordsModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              disabled={Boolean(regexValidationErr)}
              onClick={async () => {
                if (!maskingPolicy) return;
                const splitLines = (s: string) => s.split("\n").map((x) => x.trim()).filter(Boolean);
                await updateMasking(
                  {
                    ...maskingPolicy,
                    custom_words: splitLines(customWordsStr),
                    custom_regex: splitLines(customRegexStr),
                    never_mask: splitLines(neverMaskStr),
                  },
                  tx("脱敏词典与白名单已保存并持久化！", "Dictionaries saved!")
                );
                setWordsModalOpen(false);
              }}
            >
              {tx("保存词典配置", "Save Dictionaries")}
            </Button>
          </>
        }
      >
        <div className="space-y-4 text-xs">
          <label className="block space-y-1">
            <span className="font-semibold text-slate-700 dark:text-slate-300">{tx("自定义敏感词（每行一个）", "Custom Sensitive Words")}</span>
            <textarea rows={3} value={customWordsStr} onChange={(e) => setCustomWordsStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
          <label className="block space-y-1">
            <div className="flex justify-between">
              <span className="font-semibold text-slate-700 dark:text-slate-300">{tx("自定义正则表达式（每行一条）", "Custom Regex Patterns")}</span>
              {regexValidationErr ? (
                <span className="font-mono text-rose-500">{regexValidationErr}</span>
              ) : (
                <span className="font-semibold text-emerald-600">{tx("正则语法合法 ✓", "Valid Regex ✓")}</span>
              )}
            </div>
            <textarea rows={3} value={customRegexStr} onChange={(e) => setCustomRegexStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
          <label className="block space-y-1">
            <span className="font-semibold text-slate-700 dark:text-slate-300">{tx("Never Mask 豁免白名单（测试邮箱、示例域名等）", "Never-Mask Whitelist")}</span>
            <textarea rows={3} value={neverMaskStr} onChange={(e) => setNeverMaskStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
        </div>
      </Modal>

      {/* ==================== 弹窗 2：配置 P2P 共享分成策略 ==================== */}
      <Modal
        open={splitModalOpen}
        onClose={() => setSplitModalOpen(false)}
        size="xl"
        title={tx("配置 P2P 共享节点分成与反作弊结算策略", "Configure P2P Shared Node Revenue Split")}
        subtitle={tx("修改后立即同步至社区池计费引擎与三方清分账本，并加密落盘", "Live-syncs to community pool pricing & tri-party ledger")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setSplitModalOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button onClick={() => void saveSplitPolicy()}>{tx("保存并立即生效", "Save Split Policy")}</Button>
          </>
        }
      >
        <div className="space-y-5">
          <div className="rounded-2xl border border-indigo-200/80 bg-indigo-50/50 p-4 dark:border-indigo-900 dark:bg-indigo-950/30">
            <div className="mb-2 flex items-center justify-between text-xs font-semibold">
              <span>{tx("全站默认共享者分成比例", "Default Sharer Split Rate")}</span>
              <span className="font-mono text-base font-extrabold text-indigo-600 dark:text-indigo-300">
                {tx(`共享者 ${spSharerPct}% · 平台抽成 ${100 - spSharerPct}%`, `Sharer ${spSharerPct}% · Fee ${100 - spSharerPct}%`)}
              </span>
            </div>
            <input
              type="range"
              min={30}
              max={95}
              step={1}
              value={spSharerPct}
              onChange={(e) => setSpSharerPct(Number(e.target.value))}
              className="w-full cursor-pointer accent-indigo-600"
            />
            <div className="mt-2 flex flex-wrap justify-between gap-2 text-[11px] text-slate-600 dark:text-slate-400">
              <span>{tx(`消费 100 积分 → 共享者现金 ${spSharerPct}.0`, `100 spent → Sharer ${spSharerPct}.0`)}</span>
              <span>{tx(`秒换平台积分 ${(spSharerPct * (1 + spBonusPct / 100)).toFixed(1)} (+${spBonusPct}%)`, `Credit swap ${(spSharerPct * (1 + spBonusPct / 100)).toFixed(1)}`)}</span>
              <span>{tx(`平台抽成 ${100 - spSharerPct}.0`, `Platform ${100 - spSharerPct}.0`)}</span>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
            <Input label={tx("收益转积分加成 (%)", "Swap Bonus (%)")} type="number" min={0} max={30} value={spBonusPct} onChange={(e) => setSpBonusPct(Math.max(0, Math.min(30, Number(e.target.value))))} />
            <Input label={tx("反作弊冷静期 (小时)", "Cooldown (Hours)")} type="number" min={0} max={336} value={spCooldown} onChange={(e) => setSpCooldown(Math.max(0, Math.min(336, Number(e.target.value))))} />
            <Input label={tx("最低接单信用分", "Min Reputation")} type="number" min={0} max={100} value={spMinRep} onChange={(e) => setSpMinRep(Math.max(0, Math.min(100, Number(e.target.value))))} />
          </div>

          <div className="flex flex-wrap gap-6 text-xs">
            <label className="flex cursor-pointer items-center gap-2 font-medium text-slate-700 dark:text-slate-300">
              <input type="checkbox" checked={spEnabled} onChange={(e) => setSpEnabled(e.target.checked)} className="h-4 w-4 accent-indigo-600" />
              {tx("开放社区共享节点接单分账", "Enable Shared Pool Settlements")}
            </label>
            <label className="flex cursor-pointer items-center gap-2 font-medium text-slate-700 dark:text-slate-300">
              <input type="checkbox" checked={spPromoBlocked} onChange={(e) => setSpPromoBlocked(e.target.checked)} className="h-4 w-4 accent-indigo-600" />
              {tx("禁止活动赠金流向共享池（反刷单套利隔离）", "Block promo credits from shared pool")}
            </label>
          </div>

          <div className="space-y-3 border-t border-slate-200 pt-4 dark:border-slate-800">
            <div className="text-xs font-bold text-slate-800 dark:text-slate-200">
              {tx("按模型独立设置分成覆写（给稀缺旗舰模型更高分成激励）", "Per-Model Split Overrides")}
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
                onClick={() =>
                  setSpOverrides((prev) => [
                    ...prev.filter((x) => x.model !== newOvModel),
                    { model: newOvModel, pct: Math.max(10, Math.min(95, newOvPct)) },
                  ])
                }
              >
                <Plus className="h-3.5 w-3.5" /> {tx("添加覆写", "Add")}
              </Button>
            </div>
            {spOverrides.length > 0 && (
              <div className="space-y-1.5">
                {spOverrides.map((ov) => (
                  <div key={ov.model} className="flex items-center justify-between rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-xs dark:border-slate-800 dark:bg-slate-950">
                    <span className="font-mono font-bold">{ov.model}</span>
                    <div className="flex items-center gap-3">
                      <Badge tone="violet">{tx(`共享者 ${ov.pct}% / 平台 ${100 - ov.pct}%`, `${ov.pct}% / ${100 - ov.pct}%`)}</Badge>
                      <button
                        type="button"
                        onClick={() => setSpOverrides((prev) => prev.filter((x) => x.model !== ov.model))}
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
    </div>
  );
}
