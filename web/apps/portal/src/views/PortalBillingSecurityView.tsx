import React, { useEffect, useMemo, useState } from "react";
import {
  Activity,
  AlertTriangle,
  ArrowDownLeft,
  ArrowUpRight,
  Check,
  CheckCircle2,
  Copy,
  Cpu,
  Crown,
  Download,
  EyeOff,
  Gift,
  Laptop,
  Lock,
  Play,
  Puzzle,
  RotateCcw,
  Save,
  Search,
  Settings,
  Share2,
  Shield,
  ShieldCheck,
  Sliders,
  Sparkles,
  Trash2,
  User,
  Wallet as WalletIcon,
} from "lucide-react";
import { apiRequest, type PluginManifest, type Wallet } from "@mtsec/api-client";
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
} from "@mtsec/ui";
import type {
  MemberTierInfo,
  SharerPayoutItem,
  SharerPolicy,
  ToastSetter,
  UsageLogItem,
  WalletTransaction,
} from "../types";

function ToggleSwitch({
  checked,
  onChange,
  tone = "indigo",
}: {
  checked: boolean;
  onChange: () => void;
  tone?: "indigo" | "emerald";
}) {
  return (
    <button
      type="button"
      onClick={onChange}
      className={`relative inline-flex h-5.5 w-10 shrink-0 cursor-pointer items-center rounded-full transition-colors ${
        checked ? (tone === "emerald" ? "bg-emerald-500" : "bg-indigo-600") : "bg-slate-300 dark:bg-slate-700"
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

// =============================================================================
// 1. 钱包、资金账变流水、会员权益与元数据调用日志中心
// =============================================================================
export function PortalWalletBillingView({
  wallet,
  memberTier,
  allTiers,
  transactions,
  recentUsage,
  sharerPayouts,
  swapBonusPct,
  onOpenRedeem,
  onOpenSwap,
  onSelectLog,
}: {
  wallet?: Wallet;
  memberTier?: MemberTierInfo;
  allTiers: MemberTierInfo[];
  transactions: WalletTransaction[];
  recentUsage: UsageLogItem[];
  sharerPayouts: SharerPayoutItem[];
  swapBonusPct: number;
  onOpenRedeem: () => void;
  onOpenSwap: () => void;
  onSelectLog: (r: UsageLogItem) => void;
}) {
  const { locale, tx } = useI18n();
  const [tab, setTab] = useState<"transactions" | "usage" | "payouts" | "tiers">("transactions");
  const [txnFilter, setTxnFilter] = useState("all");
  const [logSearch, setLogSearch] = useState("");

  const filteredTxns = useMemo(
    () => (txnFilter === "all" ? transactions : transactions.filter((t) => t.kind === txnFilter)),
    [transactions, txnFilter]
  );

  const filteredLogs = useMemo(() => {
    if (!logSearch.trim()) return recentUsage;
    const q = logSearch.trim().toLowerCase();
    return recentUsage.filter(
      (r) => r.model.toLowerCase().includes(q) || r.request_id.toLowerCase().includes(q) || r.tier.toLowerCase().includes(q)
    );
  }, [recentUsage, logSearch]);

  const fmtZhe = (m?: number) => {
    if (!m || m >= 0.999) return tx("原价 10折", "100%");
    return tx(`${Number((m * 10).toFixed(1))} 折`, `${Math.round((1 - m) * 100)}% OFF`);
  };

  return (
    <div className="space-y-5">
      {/* 4 格余额卡 */}
      <div className="grid grid-cols-2 gap-3.5 xl:grid-cols-4">
        <div className="rounded-2xl border border-emerald-200/80 bg-gradient-to-br from-white to-emerald-50/40 p-4 shadow-2xs dark:border-emerald-900/50 dark:from-[#0E1118] dark:to-emerald-950/20">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("永久可用积分", "Permanent Credits")}</span>
            <WalletIcon className="h-4 w-4 text-emerald-600" />
          </div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-emerald-700 dark:text-emerald-400">
            {formatMicroCredits(wallet?.permanent_micro)}
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("全站官稳 / 经济 / 共享池通花", "Valid across all pools")}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("活动 / 赠送积分", "Promo Credits")}</span>
            <Gift className="h-4 w-4 text-sky-500" />
          </div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-sky-600 dark:text-sky-400">
            {formatMicroCredits(wallet?.promo_micro)}
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("仅限平台官稳与经济池", "Official & economy pools")}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("待结算共享收益", "Pending Earnings")}</span>
            <Share2 className="h-4 w-4 text-violet-500" />
          </div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-violet-600 dark:text-violet-400">
            {formatMicroCredits(wallet?.pending_earnings_micro)}
          </div>
          <div className="mt-1 text-[11px] text-slate-500">{tx("冷静期托管中，可提前转积分", "Convertible to credits anytime")}</div>
        </div>

        <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <div className="flex items-center justify-between text-xs font-medium text-slate-500">
            <span>{tx("可提 / 可转共享收益", "Available Earnings")}</span>
            <Sparkles className="h-4 w-4 text-indigo-500" />
          </div>
          <div className="mt-2 font-mono text-2xl font-extrabold text-indigo-600 dark:text-indigo-400">
            {formatMicroCredits(wallet?.available_earnings_micro)}
          </div>
          <div className="mt-1 text-[11px] text-emerald-600">{tx(`一键秒换积分立享 +${swapBonusPct}% 激励`, `+${swapBonusPct}% instant credit swap`)}</div>
        </div>
      </div>

      {/* 导航栏与主操作 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex flex-wrap items-center gap-1 rounded-2xl border border-slate-200/90 bg-white p-1.5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          {(
            [
              ["transactions", tx(`资金账变流水 (${transactions.length})`, `Transactions (${transactions.length})`)],
              ["usage", tx(`元数据调用日志 (${recentUsage.length})`, `Usage Logs (${recentUsage.length})`)],
              ["payouts", tx(`共享分账收益 (${sharerPayouts.length})`, `Payouts (${sharerPayouts.length})`)],
              ["tiers", tx("会员等级与折率权益", "Member Tiers")],
            ] as const
          ).map(([k, lbl]) => (
            <button
              key={k}
              type="button"
              onClick={() => setTab(k)}
              className={`cursor-pointer rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                tab === k ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
              }`}
            >
              {lbl}
            </button>
          ))}
        </div>

        <div className="flex gap-2">
          <Button size="sm" variant="secondary" onClick={onOpenRedeem}>
            <Gift className="h-3.5 w-3.5" /> {tx("卡密充值 / 升级会员", "Redeem Card")}
          </Button>
          <Button size="sm" onClick={onOpenSwap}>
            <Share2 className="h-3.5 w-3.5" /> {tx(`收益换积分 (+${swapBonusPct}%)`, `Swap (+${swapBonusPct}%)`)}
          </Button>
        </div>
      </div>

      {/* Tab 1: 资金账变明细 */}
      {tab === "transactions" && (
        <Card
          title={tx("钱包资金账变明细（整数微积分精算）", "Wallet Credit & Debit Ledger")}
          subtitle={tx("完整记录每一笔卡密核销、收益转积分、模型消费扣费与平台调账", "Immutable ledger of redemptions, swaps, top-ups & API charges")}
          action={
            <div className="inline-flex rounded-lg bg-slate-100 p-0.5 dark:bg-slate-900">
              {(
                [
                  ["all", tx("全部", "All")],
                  ["redeem", tx("卡密核销", "Redeem")],
                  ["swap", tx("收益转积分", "Swap")],
                  ["adjust", tx("入账调账", "Adjust")],
                ] as const
              ).map(([k, lbl]) => (
                <button key={k} type="button" onClick={() => setTxnFilter(k)} className={`cursor-pointer rounded-md px-2.5 py-1 text-[11px] font-semibold ${txnFilter === k ? "bg-indigo-600 !text-white" : "text-slate-500"}`}>
                  {lbl}
                </button>
              ))}
            </div>
          }
        >
          {filteredTxns.length === 0 ? (
            <EmptyState title={tx("暂无资金账变记录", "No wallet transactions yet")} description={tx("尝试点击右上角「卡密充值」兑换体验码 MTSEC-WELCOME-50 即可看到实时入账流水。", "Redeem MTSEC-WELCOME-50 to see live ledger entries.")} />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-200 text-[11px] text-slate-500 dark:border-slate-800">
                  <tr>
                    <th className="py-2.5 font-semibold">{tx("流水编号", "Txn ID")}</th>
                    <th className="py-2.5 font-semibold">{tx("类型 / 钱包桶", "Type / Bucket")}</th>
                    <th className="py-2.5 font-semibold">{tx("摘要说明", "Reason")}</th>
                    <th className="py-2.5 text-right font-semibold">{tx("变动积分", "Delta")}</th>
                    <th className="py-2.5 text-right font-semibold">{tx("变动后余额", "Balance After")}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                  {filteredTxns.map((t) => {
                    const pos = t.delta_micro >= 0;
                    return (
                      <tr key={t.id} className="hover:bg-slate-50/70 dark:hover:bg-white/[0.02]">
                        <td className="py-3 font-mono text-[11px] text-slate-500">{t.id}</td>
                        <td className="py-3">
                          <div className="flex items-center gap-1.5">
                            <Badge tone={pos ? "emerald" : "rose"}>{t.kind}</Badge>
                            <span className="font-mono text-[11px] text-slate-400">{t.bucket}</span>
                          </div>
                        </td>
                        <td className="py-3 font-medium text-slate-800 dark:text-slate-200">{t.reason}</td>
                        <td className={`py-3 text-right font-mono font-bold ${pos ? "text-emerald-600" : "text-rose-600"}`}>
                          <span className="inline-flex items-center gap-0.5">
                            {pos ? <ArrowDownLeft className="h-3 w-3" /> : <ArrowUpRight className="h-3 w-3" />}
                            {pos ? "+" : ""}
                            {formatMicroCredits(t.delta_micro)}
                          </span>
                        </td>
                        <td className="py-3 text-right font-mono text-slate-600 dark:text-slate-400">
                          {formatMicroCredits(t.balance_after_micro)}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      )}

      {/* Tab 2: 元数据级调用日志 */}
      {tab === "usage" && (
        <Card
          title={tx("元数据级 API 调用日志（零正文留存）", "Metadata-Only Usage Logs")}
          subtitle={tx("仅保存请求编号、模型、Token、缓存命中与延迟；点击任意一行打开详细计费抽屉", "Click any row for token, cache & micro-credit breakdown drawer")}
          action={
            <div className="relative w-56">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
              <input
                value={logSearch}
                onChange={(e) => setLogSearch(e.target.value)}
                placeholder={tx("搜索模型 / 请求编号...", "Filter logs...")}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
              />
            </div>
          }
        >
          {filteredLogs.length === 0 ? (
            <EmptyState title={tx("暂无 API 调用日志", "No usage logs yet")} />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-200 text-[11px] text-slate-500 dark:border-slate-800">
                  <tr>
                    <th className="py-2.5 font-semibold">{tx("请求编号", "Request ID")}</th>
                    <th className="py-2.5 font-semibold">{tx("模型", "Model")}</th>
                    <th className="py-2.5 font-semibold">{tx("线路池", "Pool")}</th>
                    <th className="py-2.5 font-semibold">{tx("输入 / 缓存命中 / 输出", "In / Cache / Out")}</th>
                    <th className="py-2.5 font-semibold">{tx("首字延迟", "TTFT")}</th>
                    <th className="py-2.5 text-right font-semibold">{tx("实扣积分", "Charged")}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 font-mono dark:divide-slate-800">
                  {filteredLogs.map((r) => (
                    <tr key={r.request_id} onClick={() => onSelectLog(r)} className="cursor-pointer hover:bg-slate-50 dark:hover:bg-white/[0.02]">
                      <td className="py-3 text-indigo-600 dark:text-indigo-400">{r.request_id}</td>
                      <td className="py-3 font-sans font-bold text-slate-900 dark:text-white">{r.model}</td>
                      <td className="py-3"><Badge tone={r.tier === "community" ? "violet" : "emerald"}>{r.tier}</Badge></td>
                      <td className="py-3">{r.usage.input_tokens} / <span className="font-bold text-emerald-600">{r.usage.cache_read_tokens}</span> / {r.usage.output_tokens}</td>
                      <td className="py-3">{r.ttft_ms}ms</td>
                      <td className="py-3 text-right font-bold text-rose-600">-{formatMicroCredits(r.breakdown.total_micro)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      )}

      {/* Tab 3: 共享分账明细 */}
      {tab === "payouts" && (
        <Card title={tx("P2P 共享节点收益分账台账", "P2P Shared Node Settlements")}>
          {sharerPayouts.length === 0 ? (
            <EmptyState title={tx("暂无共享收益流水", "No sharer settlements yet")} />
          ) : (
            <div className="space-y-2.5">
              {sharerPayouts.map((p) => (
                <div key={p.id} className="flex items-center justify-between rounded-xl border border-slate-200/80 bg-slate-50/70 px-4 py-3 text-xs dark:border-slate-800 dark:bg-slate-950">
                  <span className="font-mono">{p.request_id} · {p.edge_node_id}</span>
                  <div className="flex items-center gap-3">
                    <span className="font-mono font-bold text-emerald-600">+{formatMicroCredits(p.sharer_micro)}</span>
                    <Badge tone={p.status === "clawed_back" ? "rose" : "violet"}>{p.status}</Badge>
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>
      )}

      {/* Tab 4: 会员等级与分组折率对比 */}
      {tab === "tiers" && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          {(allTiers.length > 0 ? allTiers : memberTier ? [memberTier] : []).map((t) => {
            const isMine = memberTier?.id === t.id;
            return (
              <div
                key={t.id}
                className={`relative overflow-hidden rounded-2xl border p-5 shadow-2xs transition ${
                  isMine
                    ? "border-indigo-400 bg-gradient-to-br from-indigo-50/60 via-white to-violet-50/40 ring-2 ring-indigo-500/20 dark:border-indigo-500/60 dark:from-indigo-950/40 dark:via-[#0E1118] dark:to-violet-950/30"
                    : "border-slate-200/90 bg-white dark:border-slate-800 dark:bg-[#0E1118]"
                }`}
              >
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Crown className={`h-4.5 w-4.5 ${t.id === "svip" ? "text-violet-600" : t.id === "vip" ? "text-amber-500" : "text-slate-400"}`} />
                    <h4 className="text-base font-extrabold text-slate-900 dark:text-white">{locale === "zh" ? t.name : t.name_en}</h4>
                  </div>
                  {isMine && <Badge dot tone="emerald">{tx("当前等级", "Current")}</Badge>}
                </div>

                <div className="mt-4 space-y-2 rounded-xl bg-slate-50/90 p-3 text-xs dark:bg-slate-950">
                  <div className="flex justify-between"><span className="text-slate-500">{tx("官稳高可用池折率", "Official Pool")}</span><strong className="font-mono text-emerald-600">{fmtZhe(t.group_discounts?.official)}</strong></div>
                  <div className="flex justify-between"><span className="text-slate-500">{tx("峰谷经济池折率", "Economy Pool")}</span><strong className="font-mono text-sky-600">{fmtZhe(t.group_discounts?.economy)}</strong></div>
                  <div className="flex justify-between"><span className="text-slate-500">{tx("社区共享池折率", "Shared Pool")}</span><strong className="font-mono text-violet-600">{fmtZhe(t.group_discounts?.community)}</strong></div>
                  <div className="flex justify-between"><span className="text-slate-500">{tx("收益转积分加成", "Swap Bonus")}</span><strong className="font-mono text-indigo-600">+{Math.round((t.swap_bonus_bps || 500) / 100)}%</strong></div>
                </div>

                {!isMine && (t.id === "vip" || t.id === "svip") && (
                  <Button size="sm" variant="secondary" className="mt-4 w-full" onClick={onOpenRedeem}>
                    <Gift className="h-3.5 w-3.5" /> {tx(`核销升级卡升级至 ${t.id.toUpperCase()}`, `Upgrade to ${t.id.toUpperCase()}`)}
                  </Button>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

// =============================================================================
// 2. 个人零信任隐私脱敏与安全中心（高亮占位符对比 + 分段检测器 + 零明文审计）
// =============================================================================
export function PortalPrivacyShieldView({
  apiBase,
  token,
  policy,
  audit,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  policy: any;
  audit: any[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [sampleText, setSampleText] = useState(
    "测试个人隐私脱敏：OPENAI_API_KEY=sk-user-secret9876543210abc，联系 dev@myteam.io，白名单 demo@mtsec.dev，手机 13900139000，词条 PROD_MASTER_SECRET。"
  );
  const [tryRes, setTryRes] = useState<any>(null);
  const [auditFilter, setAuditFilter] = useState<"all" | "masked" | "blocked">("all");
  const [wordsModal, setWordsModal] = useState(false);
  const [customWordsStr, setCustomWordsStr] = useState("");
  const [customRegexStr, setCustomRegexStr] = useState("");
  const [neverMaskStr, setNeverMaskStr] = useState("");

  const regexErr = useMemo(() => {
    for (const pat of customRegexStr.split("\n").map((s) => s.trim()).filter(Boolean)) {
      try {
        new RegExp(pat);
      } catch (e) {
        return `${pat}: ${e instanceof Error ? e.message : "Invalid"}`;
      }
    }
    return "";
  }, [customRegexStr]);

  if (!policy) return <EmptyState title={tx("正在加载个人隐私脱敏策略...", "Loading masking policy...")} />;

  async function updatePolicy(next: any, msg?: string) {
    await apiRequest(apiBase, "/api/v1/portal/masking", { method: "PUT", token, body: next });
    if (msg) setToast({ tone: "success", text: msg });
    await onRefresh();
  }

  async function runTry(override?: string) {
    const res = await apiRequest<any>(apiBase, "/api/v1/portal/masking/try", {
      method: "POST",
      token,
      body: { text: override ?? sampleText },
    });
    setTryRes(res);
    setToast({
      tone: res.blocked ? "danger" : "success",
      text: res.blocked
        ? tx(`高危拦截：已阻止 ${res.hits.length} 处敏感信息发往外部！`, `Blocked ${res.hits.length} hits!`)
        : tx(`脱敏成功：命中 ${res.hits.length} 处，回包还原 100% 一致！`, `Masked ${res.hits.length} items!`),
    });
    await onRefresh();
  }

  const filteredAudit = auditFilter === "blocked" ? audit.filter((a) => a.blocked) : auditFilter === "masked" ? audit.filter((a) => !a.blocked) : audit;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200/90 bg-white px-5 py-4 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
        <div className="flex flex-wrap items-center gap-6">
          <div className="flex items-center gap-3">
            <ToggleSwitch checked={Boolean(policy.enabled)} tone="emerald" onChange={() => void updatePolicy({ ...policy, enabled: !policy.enabled }, tx("已切换个人隐私脱敏开关", "Toggled masking"))} />
            <div>
              <div className="text-xs font-bold text-slate-900 dark:text-white">{tx("双向隐私脱敏护盾", "Bidirectional Privacy Shield")}</div>
              <div className="text-[11px] text-slate-500">{tx("请求发往上游打码，回包 SSE 无损还原", "Mask outbound, restore lossless")}</div>
            </div>
          </div>
          <div className="flex items-center gap-3">
            <ToggleSwitch checked={Boolean(policy.fail_closed_503)} onChange={() => void updatePolicy({ ...policy, fail_closed_503: !policy.fail_closed_503 }, tx("已更新 Fail-Closed 503 保护", "Updated Fail-Closed"))} />
            <div>
              <div className="text-xs font-bold text-slate-900 dark:text-white">{tx("Fail-Closed 503 强阻断", "Fail-Closed 503")}</div>
              <div className="text-[11px] text-slate-500">{tx("引擎异常绝不放行明文", "Never leaks plaintext on error")}</div>
            </div>
          </div>
        </div>
        <Button
          size="sm"
          variant="secondary"
          onClick={() => {
            setCustomWordsStr((policy.custom_words || []).join("\n"));
            setCustomRegexStr((policy.custom_regex || []).join("\n"));
            setNeverMaskStr((policy.never_mask || []).join("\n"));
            setWordsModal(true);
          }}
        >
          <Sliders className="h-3.5 w-3.5" /> {tx("词典 / 正则 / 白名单", "Dictionaries & Whitelist")}
        </Button>
      </div>

      {/* 高亮双向试测沙箱 */}
      <Card
        title={tx("个人脱敏实时高亮试测沙箱（Try-It）", "Personal Highlighted Masking Sandbox")}
        subtitle={tx("点击预设高危泄漏样本或粘贴代码片段，即时验证上游脱敏与流式无损还原", "Color-highlighted diff between upstream masked text and restored output")}
        action={
          <Button size="sm" onClick={() => void runTry()}>
            <Play className="h-3.5 w-3.5" /> {tx("执行试测", "Run Try-It")}
          </Button>
        }
      >
        <div className="space-y-3">
          <div className="flex flex-wrap gap-1.5">
            {[
              { lbl: tx("混合密钥 + 白名单豁免", "Secrets + Whitelist"), txt: "测试个人隐私脱敏：OPENAI_API_KEY=sk-user-secret9876543210abc，联系 dev@myteam.io，白名单 demo@mtsec.dev，手机 13900139000，词条 PROD_MASTER_SECRET。" },
              { lbl: tx("PEM 私钥阻断演示", "PEM Key Block"), txt: "检查密钥：-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA7V2DemoSecret\n-----END RSA PRIVATE KEY-----" },
              { lbl: tx("JWT + AWS Key", "JWT + AWS"), txt: "Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U, AWS=AKIAIOSFODNN7EXAMPLE" },
            ].map((sc) => (
              <button key={sc.lbl} type="button" onClick={() => { setSampleText(sc.txt); void runTry(sc.txt); }} className="cursor-pointer rounded-full border border-slate-200 bg-slate-50 px-3 py-1 text-[11px] font-semibold text-slate-600 transition hover:border-indigo-300 hover:bg-indigo-50 hover:text-indigo-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                {sc.lbl}
              </button>
            ))}
          </div>
          <textarea rows={3} value={sampleText} onChange={(e) => setSampleText(e.target.value)} className="w-full rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-xs outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-950" />
          {tryRes && (
            <div className="space-y-3">
              {tryRes.blocked && <AlertBanner tone="danger">{tx("触发高危 Block 规则：已拦截本次内容，绝不发往任何外部供应商！", "BLOCKED before leaving gateway.")}</AlertBanner>}
              <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                <div className="rounded-xl border border-amber-200/90 bg-amber-50/50 p-3.5 dark:border-amber-800/60 dark:bg-amber-950/20">
                  <div className="mb-2 flex items-center justify-between text-[11px] font-bold text-amber-800 dark:text-amber-300">
                    <span>{tx("发往上游的脱敏文本（零真实密钥）", "Upstream Masked Payload")}</span>
                    <Badge tone={tryRes.blocked ? "rose" : "amber"}>{tryRes.hits.length} {tx("处命中", "hits")}</Badge>
                  </div>
                  <HighlightedMaskText text={tryRes.masked_text} blocked={tryRes.blocked} />
                </div>
                <div className="rounded-xl border border-emerald-200/90 bg-emerald-50/50 p-3.5 dark:border-emerald-800/60 dark:bg-emerald-950/20">
                  <div className="mb-2 flex items-center justify-between text-[11px] font-bold text-emerald-800 dark:text-emerald-300">
                    <span>{tx("客户端流式无损还原文本", "Client Restored Output")}</span>
                    <Badge tone="emerald">{tx("100% 无损一致", "Lossless")}</Badge>
                  </div>
                  <div className="font-mono text-xs leading-relaxed break-all text-slate-800 dark:text-slate-200">{tryRes.restored_text}</div>
                </div>
              </div>
            </div>
          )}
        </div>
      </Card>

      {/* 分段式检测器矩阵 */}
      <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2">
        {(policy.detectors || []).map((det: any) => (
          <div key={det.id} className={`flex flex-col justify-between gap-3 rounded-2xl border bg-white p-4 shadow-2xs dark:bg-[#0E1118] ${det.enabled ? "border-slate-200/90 dark:border-slate-800" : "border-dashed border-slate-200 opacity-65 dark:border-slate-800"}`}>
            <div className="flex items-start justify-between gap-3">
              <div>
                <div className="text-xs font-bold text-slate-900 dark:text-white">{det.label}</div>
                <p className="mt-1 text-[11px] text-slate-500">{det.description}</p>
              </div>
              <ToggleSwitch
                checked={det.enabled}
                tone="emerald"
                onChange={() => void updatePolicy({ ...policy, detectors: policy.detectors.map((d: any) => (d.id === det.id ? { ...d, enabled: !d.enabled } : d)) })}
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
                    onClick={() => void updatePolicy({ ...policy, detectors: policy.detectors.map((d: any) => (d.id === det.id ? { ...d, action: act } : d)) }, tx(`已切换为 ${lbl}`, "Updated"))}
                    className={`cursor-pointer whitespace-nowrap rounded-md px-2 py-1 text-[11px] font-semibold ${det.action === act ? activeCls : "text-slate-600 dark:text-slate-400"}`}
                  >
                    {lbl}
                  </button>
                ))}
              </div>
            </div>
          </div>
        ))}
      </div>

      {/* 零明文审计 */}
      <Card
        title={tx(`个人脱敏审计日志 (${filteredAudit.length})`, `Personal Masking Audit (${filteredAudit.length})`)}
        action={
          <div className="flex items-center gap-2">
            <div className="inline-flex rounded-lg bg-slate-100 p-0.5 dark:bg-slate-900">
              {(["all", "masked", "blocked"] as const).map((k) => (
                <button key={k} type="button" onClick={() => setAuditFilter(k)} className={`cursor-pointer rounded-md px-2 py-1 text-[11px] font-semibold ${auditFilter === k ? "bg-indigo-600 !text-white" : "text-slate-500"}`}>
                  {k === "all" ? tx("全部", "All") : k === "masked" ? tx("脱敏", "Masked") : tx("拦截", "Blocked")}
                </button>
              ))}
            </div>
            {audit.length > 0 && (
              <Button size="sm" variant="ghost" onClick={async () => { await apiRequest(apiBase, "/api/v1/portal/masking/audit", { method: "DELETE", token }); await onRefresh(); }}>
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            )}
          </div>
        }
      >
        {filteredAudit.length === 0 ? (
          <EmptyState title={tx("暂无脱敏审计记录", "No masking events")} />
        ) : (
          <div className="space-y-2">
            {filteredAudit.slice(0, 12).map((a) => (
              <div key={a.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200/80 bg-slate-50/70 px-3.5 py-2.5 text-xs dark:border-slate-800 dark:bg-slate-950">
                <div className="flex items-center gap-2">
                  <Badge tone={a.blocked ? "rose" : "emerald"}>{a.blocked ? "BLOCKED" : "MASKED"}</Badge>
                  <span className="font-mono font-bold">{a.id}</span>
                  <span className="text-slate-500">· {a.source}</span>
                </div>
                <div className="flex flex-wrap gap-1">
                  {(a.hits || []).map((h: any, i: number) => (
                    <span key={i} className="rounded bg-white px-2 py-0.5 font-mono text-[11px] text-slate-600 ring-1 ring-slate-200 dark:bg-slate-900 dark:text-slate-300 dark:ring-slate-700">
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
        open={wordsModal}
        onClose={() => setWordsModal(false)}
        title={tx("自定义敏感词、正则与豁免白名单", "Custom Dictionaries & Never-Mask")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setWordsModal(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              disabled={Boolean(regexErr)}
              onClick={async () => {
                const split = (s: string) => s.split("\n").map((x) => x.trim()).filter(Boolean);
                await updatePolicy({ ...policy, custom_words: split(customWordsStr), custom_regex: split(customRegexStr), never_mask: split(neverMaskStr) }, tx("个人脱敏词典已保存！", "Saved!"));
                setWordsModal(false);
              }}
            >
              {tx("保存词典", "Save")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5 text-xs">
          <label className="block space-y-1"><span className="font-semibold">{tx("自定义敏感词（每行一个）", "Custom Words")}</span><textarea rows={3} value={customWordsStr} onChange={(e) => setCustomWordsStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" /></label>
          <label className="block space-y-1">
            <div className="flex justify-between"><span className="font-semibold">{tx("自定义正则", "Regex")}</span>{regexErr ? <span className="font-mono text-rose-500">{regexErr}</span> : <span className="font-semibold text-emerald-600">Regex ✓</span>}</div>
            <textarea rows={3} value={customRegexStr} onChange={(e) => setCustomRegexStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" />
          </label>
          <label className="block space-y-1"><span className="font-semibold">{tx("Never-Mask 豁免白名单", "Never-Mask Whitelist")}</span><textarea rows={3} value={neverMaskStr} onChange={(e) => setNeverMaskStr(e.target.value)} className="w-full rounded-xl border border-slate-200 p-2.5 font-mono dark:border-slate-700 dark:bg-slate-950" /></label>
        </div>
      </Modal>
    </div>
  );
}

// =============================================================================
// 3. 共享算力收益（带收益估算器）+ 云端 Ed25519 签名插件库
// =============================================================================
export function PortalEcosystemView({
  sharerPolicy,
  sharedNodes,
  sharerPayouts,
  plugins,
  onOpenSwap,
}: {
  sharerPolicy: SharerPolicy;
  sharedNodes: Array<{ node_id: string; models: string[]; active_streams: number; reputation_score: number; draining: boolean }>;
  sharerPayouts: SharerPayoutItem[];
  plugins: PluginManifest[];
  onOpenSwap: () => void;
}) {
  const { tx } = useI18n();
  const [subTab, setSubTab] = useState<"sharer" | "plugins">("sharer");
  const [dailyVolume, setDailyVolume] = useState(50);
  const [pluginSearch, setPluginSearch] = useState("");
  const [pluginKind, setPluginKind] = useState("all");

  const splitPct = Math.round(sharerPolicy.default_sharer_bps / 100);
  const bonusPct = Math.round(sharerPolicy.credit_swap_bonus_bps / 100);
  const monthlyCash = Math.round((dailyVolume * 30 * splitPct) / 100);
  const monthlySwap = Math.round(monthlyCash * (1 + bonusPct / 100));

  const filteredPlugins = useMemo(() => {
    return plugins.filter((p) => {
      if (pluginKind !== "all" && p.kind !== pluginKind) return false;
      if (pluginSearch.trim()) {
        const q = pluginSearch.trim().toLowerCase();
        return p.name.toLowerCase().includes(q) || p.id.toLowerCase().includes(q) || p.description.toLowerCase().includes(q);
      }
      return true;
    });
  }, [plugins, pluginKind, pluginSearch]);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex items-center gap-1 rounded-2xl border border-slate-200/90 bg-white p-1.5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          <button type="button" onClick={() => setSubTab("sharer")} className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${subTab === "sharer" ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 dark:text-slate-300"}`}>
            <Share2 className="h-3.5 w-3.5" /> {tx(`共享节点与收益 (${splitPct}%)`, `Sharer Earnings (${splitPct}%)`)}
          </button>
          <button type="button" onClick={() => setSubTab("plugins")} className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${subTab === "plugins" ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 dark:text-slate-300"}`}>
            <Puzzle className="h-3.5 w-3.5" /> {tx(`云端签名插件库 (${plugins.length})`, `Signed Plugins (${plugins.length})`)}
          </button>
        </div>

        {subTab === "sharer" && (
          <Button size="sm" onClick={onOpenSwap}>
            <Sparkles className="h-3.5 w-3.5" /> {tx(`收益转永久积分 (+${bonusPct}%)`, `Swap Earnings (+${bonusPct}%)`)}
          </Button>
        )}
      </div>

      {subTab === "sharer" ? (
        <div className="space-y-5">
          {/* 个人共享收益预估器 */}
          <Card
            title={tx(`分享闲置算力，独享 ${splitPct}% 高额实时分成`, `Share Idle Compute — Earn ${splitPct}% Commission`)}
            subtitle={tx(`通过本机 OwlayAI Link 加密反向隧道接单，账号密钥绝不上传云端；收益转平台积分立享 +${bonusPct}% 激励`, `Reverse WSS tunnel keeps credentials strictly on your machine`)}
          >
            <div className="space-y-4">
              <div className="rounded-2xl border border-violet-200/80 bg-gradient-to-br from-violet-50/70 via-white to-indigo-50/50 p-4 dark:border-violet-800/60 dark:from-violet-950/30 dark:via-[#0E1118] dark:to-indigo-950/20">
                <div className="mb-2 flex items-center justify-between text-xs font-bold">
                  <span>{tx("拖动预估您的节点日均承接额（积分/天）", "Estimated Daily Served Volume (Credits/day)")}</span>
                  <span className="font-mono text-base text-violet-600 dark:text-violet-300">¥{dailyVolume} / 天</span>
                </div>
                <input type="range" min={10} max={500} step={10} value={dailyVolume} onChange={(e) => setDailyVolume(Number(e.target.value))} className="w-full cursor-pointer accent-violet-600" />
                <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
                  <div className="rounded-xl bg-white p-3 shadow-2xs dark:bg-slate-900">
                    <div className="text-[11px] text-slate-500">{tx(`预计月现金分成 (${splitPct}%)`, "Est. Monthly Cash")}</div>
                    <div className="mt-1 font-mono text-xl font-extrabold text-violet-600">¥{monthlyCash.toLocaleString()}</div>
                  </div>
                  <div className="rounded-xl bg-white p-3 shadow-2xs dark:bg-slate-900">
                    <div className="text-[11px] text-slate-500">{tx(`转永久积分月收益 (+${bonusPct}%)`, "Est. Monthly Credits")}</div>
                    <div className="mt-1 font-mono text-xl font-extrabold text-emerald-600">{monthlySwap.toLocaleString()} {tx("积分", "cr")}</div>
                  </div>
                  <div className="rounded-xl bg-white p-3 shadow-2xs dark:bg-slate-900">
                    <div className="text-[11px] text-slate-500">{tx("结算冷静期 / 保护", "Cooldown & Guard")}</div>
                    <div className="mt-1 font-mono text-sm font-bold text-slate-800 dark:text-slate-100">T+{sharerPolicy.cooldown_hours}h · Pace {tx("节流", "Guard")}</div>
                  </div>
                </div>
              </div>

              {sharedNodes.length > 0 ? (
                <div className="space-y-2.5">
                  {sharedNodes.map((n) => (
                    <div key={n.node_id} className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 text-xs dark:border-slate-800 dark:bg-slate-950">
                      <div>
                        <div className="font-mono text-sm font-bold text-slate-900 dark:text-white">{n.node_id}</div>
                        <div className="mt-1 text-slate-500">{tx("共享模型：", "Models: ")}{n.models.join(", ")}</div>
                      </div>
                      <div className="flex items-center gap-2">
                        <Badge dot tone="emerald">{tx("信用分", "Rep")} {n.reputation_score}</Badge>
                        <Badge tone="sky">{tx("活跃流", "Streams")} {n.active_streams}</Badge>
                      </div>
                    </div>
                  ))}
                </div>
              ) : (
                <div className="rounded-xl border border-dashed border-slate-300 bg-slate-50/60 p-4 text-xs text-slate-600 dark:border-slate-700 dark:bg-slate-950/60 dark:text-slate-400">
                  {tx("当前暂无在线共享节点：打开本机 OwlayAI Link 控制台（http://127.0.0.1:3425/ui/）→「隐私与共享」→ 开启「共享赚收益」即可立即接入！", "Open local OwlayAI Link UI (http://127.0.0.1:3425/ui/) and toggle Share & Earn to connect.")}
                </div>
              )}
            </div>
          </Card>

          <Card title={tx(`历史共享分账记录 (${sharerPayouts.length})`, `Settlement History (${sharerPayouts.length})`)}>
            {sharerPayouts.length === 0 ? (
              <EmptyState title={tx("暂无共享分账记录", "No settlements yet")} />
            ) : (
              <div className="space-y-2">
                {sharerPayouts.map((p) => (
                  <div key={p.id} className="flex items-center justify-between rounded-xl border border-slate-200/80 bg-slate-50/60 px-4 py-3 text-xs dark:border-slate-800 dark:bg-slate-950">
                    <span className="font-mono">{p.request_id} · {p.edge_node_id}</span>
                    <div className="flex items-center gap-3">
                      <span className="font-mono font-bold text-emerald-600">+{formatMicroCredits(p.sharer_micro)}</span>
                      <Badge tone={p.status === "clawed_back" ? "rose" : "violet"}>{p.status}</Badge>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      ) : (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200/90 bg-white px-4 py-3 dark:border-slate-800 dark:bg-[#0E1118]">
            <div className="inline-flex gap-1 rounded-xl bg-slate-100 p-1 dark:bg-slate-900">
              {(
                [
                  ["all", tx("全部插件", "All")],
                  ["provider", tx("供应商插件", "Providers")],
                  ["middleware", tx("安全中间件", "Middleware")],
                ] as const
              ).map(([k, lbl]) => (
                <button key={k} type="button" onClick={() => setPluginKind(k)} className={`cursor-pointer rounded-lg px-3 py-1.5 text-xs font-semibold ${pluginKind === k ? "bg-indigo-600 !text-white" : "text-slate-600 dark:text-slate-400"}`}>
                  {lbl}
                </button>
              ))}
            </div>
            <div className="relative w-60">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
              <input value={pluginSearch} onChange={(e) => setPluginSearch(e.target.value)} placeholder={tx("搜索签名插件...", "Search signed plugins...")} className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950" />
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {filteredPlugins.map((p) => (
              <div key={p.id} className="flex flex-col justify-between rounded-2xl border border-slate-200/90 bg-white p-5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <h4 className="text-sm font-bold text-slate-900 dark:text-white">{p.name}</h4>
                      <div className="mt-0.5 font-mono text-[11px] text-slate-400">{p.id} · v{p.version} · {p.author}</div>
                    </div>
                    <Badge tone="emerald"><ShieldCheck className="h-3.5 w-3.5" /> Ed25519</Badge>
                  </div>
                  <p className="mt-2.5 text-xs leading-relaxed text-slate-600 dark:text-slate-400">{p.description}</p>
                </div>
                <div className="mt-4 flex flex-wrap gap-1.5 border-t border-slate-100 pt-3 dark:border-slate-800">
                  <Badge tone="sky">{p.target_scope === "universal" ? tx("全端通用", "Universal") : p.target_scope === "client_only" ? tx("仅 Link 客户端", "Client Only") : tx("云端网关", "Cloud")}</Badge>
                  <Badge tone="neutral">{p.kind}</Badge>
                  {p.sharable && <Badge tone="violet">{tx("支持共享赚收益", "Sharable")}</Badge>}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

// =============================================================================
// 4. 已绑 Link 设备、个人网关偏好与账号资料安全中心
// =============================================================================
export function PortalDevicesSettingsView({
  apiBase,
  token,
  account,
  linkDevices,
  settings,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  token: string;
  account?: { id: string; email: string; display_name: string; tier?: string };
  linkDevices: Array<{ id: string; device_name: string; platform: string; active_workspace_id: string; revoked: boolean }>;
  settings: any;
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { tx } = useI18n();
  const [subTab, setSubTab] = useState<"settings" | "devices" | "profile">("settings");
  const [draft, setDraft] = useState<any>(settings);
  const [copied, setCopied] = useState("");

  // Profile edit
  const [displayName, setDisplayName] = useState(account?.display_name || "");
  const [curPwd, setCurPwd] = useState("");
  const [newPwd, setNewPwd] = useState("");
  const [savingProfile, setSavingProfile] = useState(false);

  useEffect(() => {
    if (settings) setDraft(settings);
  }, [settings]);

  useEffect(() => {
    if (account?.display_name) setDisplayName(account.display_name);
  }, [account?.display_name]);

  const dirty = useMemo(() => Boolean(draft && settings && JSON.stringify(draft) !== JSON.stringify(settings)), [draft, settings]);

  async function saveSettings() {
    await apiRequest(apiBase, "/api/v1/portal/settings", { method: "PUT", token, body: draft });
    setToast({ tone: "success", text: tx("个人网关协议与系统偏好已保存并加密落盘！", "Preferences saved!") });
    await onRefresh();
  }

  async function exportMyConfig() {
    const snap = await apiRequest<any>(apiBase, "/api/v1/portal/settings/export", { token });
    const blob = new Blob([JSON.stringify(snap, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `owlayai-personal-config-${new Date().toISOString().slice(0, 10)}.json`;
    a.click();
    URL.revokeObjectURL(url);
    setToast({ tone: "success", text: tx("已导出个人零密钥脱敏配置快照 (JSON)！", "Exported personal config snapshot!") });
  }

  async function saveProfile() {
    setSavingProfile(true);
    try {
      await apiRequest(apiBase, "/api/v1/portal/profile", {
        method: "PUT",
        token,
        body: {
          display_name: displayName,
          current_password: curPwd,
          new_password: newPwd,
        },
      });
      setCurPwd("");
      setNewPwd("");
      setToast({ tone: "success", text: tx("账号显示名与安全设置已实时更新！", "Profile updated!") });
      await onRefresh();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("更新失败", "Update failed") });
    } finally {
      setSavingProfile(false);
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex flex-wrap items-center gap-1 rounded-2xl border border-slate-200/90 bg-white p-1.5 shadow-2xs dark:border-slate-800 dark:bg-[#0E1118]">
          {(
            [
              ["settings", <Settings className="h-3.5 w-3.5" />, tx("网关协议与系统偏好", "Gateway Preferences")],
              ["devices", <Laptop className="h-3.5 w-3.5" />, tx(`已绑 Link 设备 (${linkDevices.filter((d) => !d.revoked).length})`, `Link Devices (${linkDevices.filter((d) => !d.revoked).length})`)],
              ["profile", <User className="h-3.5 w-3.5" />, tx("个人资料与密码安全", "Profile & Security")],
            ] as const
          ).map(([k, icon, lbl]) => (
            <button key={k} type="button" onClick={() => setSubTab(k)} className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${subTab === k ? "bg-indigo-600 !text-white shadow-xs" : "text-slate-600 dark:text-slate-300"}`}>
              {icon} {lbl}
            </button>
          ))}
        </div>

        {subTab === "settings" && (
          <Button size="sm" variant="secondary" onClick={() => void exportMyConfig()}>
            <Download className="h-3.5 w-3.5" /> {tx("导出个人脱敏配置快照", "Export Config JSON")}
          </Button>
        )}
      </div>

      {/* Tab 1: 网关偏好 */}
      {subTab === "settings" && draft && (
        <div className="space-y-5">
          {dirty && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-amber-300 bg-amber-50/90 px-5 py-3 shadow-sm dark:border-amber-700 dark:bg-amber-950/40">
              <div className="flex items-center gap-2 text-xs font-bold text-amber-900 dark:text-amber-200">
                <AlertTriangle className="h-4 w-4 text-amber-600" />
                {tx("您有未保存的个人网关设置更改", "You have unsaved preference changes")}
              </div>
              <div className="flex gap-2">
                <Button size="sm" variant="secondary" onClick={() => setDraft(settings)}><RotateCcw className="h-3.5 w-3.5" /> {tx("还原", "Reset")}</Button>
                <Button size="sm" onClick={() => void saveSettings()}><Save className="h-3.5 w-3.5" /> {tx("保存生效", "Save")}</Button>
              </div>
            </div>
          )}

          <Card title={tx("个人对外协议开关与端点", "Personal Protocol Endpoints")}>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
              {(
                [
                  { f: "enable_openai_chat", name: "OpenAI Chat", path: "/v1/chat/completions" },
                  { f: "enable_openai_responses", name: "OpenAI Responses", path: "/v1/responses" },
                  { f: "enable_anthropic_messages", name: "Anthropic Messages", path: "/v1/messages" },
                  { f: "enable_gemini_protocol", name: "Google Gemini", path: "/v1beta/models/*" },
                  { f: "enable_media_async", name: "多模态视频/图像/语音", path: "/v1/images/* · /v1/videos/*" },
                ] as const
              ).map((p) => {
                const on = Boolean(draft[p.f]);
                return (
                  <div key={p.f} className={`flex flex-col justify-between gap-3 rounded-xl border p-3.5 ${on ? "border-slate-200/90 bg-slate-50/60 dark:border-slate-800 dark:bg-slate-950/60" : "border-dashed border-slate-200 opacity-60 dark:border-slate-800"}`}>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-bold text-slate-900 dark:text-white">{p.name}</span>
                      <ToggleSwitch checked={on} tone="emerald" onChange={() => setDraft({ ...draft, [p.f]: !on })} />
                    </div>
                    <div className="flex items-center justify-between rounded-lg bg-white px-2.5 py-1.5 font-mono text-[11px] text-slate-500 ring-1 ring-slate-200/70 dark:bg-slate-900 dark:ring-slate-800">
                      <span className="truncate">{p.path}</span>
                      <button
                        type="button"
                        onClick={() => {
                          void navigator.clipboard?.writeText(`${apiBase}${p.path.split(" ")[0]}`);
                          setCopied(p.f);
                          setTimeout(() => setCopied(""), 1400);
                        }}
                        className="cursor-pointer text-indigo-600"
                      >
                        {copied === p.f ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </Card>

          <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
            <Card title={tx("限流保护与 24h 峰谷/预热分布", "Rate Limits & 24h Peak/Valley Schedule")}>
              <div className="mb-4 rounded-xl border border-slate-200/80 bg-slate-50/70 p-3 dark:border-slate-800 dark:bg-slate-950">
                <div className="mb-2 flex items-center justify-between text-[11px]">
                  <span className="font-semibold text-slate-600 dark:text-slate-300">{tx("CST 24 小时峰谷优惠与预热", "CST 24h Peak/Valley")}</span>
                  <div className="flex gap-2 text-[10px]">
                    <span className="flex items-center gap-1"><span className="h-2 w-2 rounded-full bg-amber-400" />{tx("高峰", "Peak")}</span>
                    <span className="flex items-center gap-1"><span className="h-2 w-2 rounded-full bg-emerald-400" />{tx("低谷省钱", "Valley")}</span>
                  </div>
                </div>
                <div className="grid grid-cols-[repeat(24,minmax(0,1fr))] gap-0.5">
                  {Array.from({ length: 24 }, (_, h) => {
                    const isPeak = (h >= 9 && h < 12) || (h >= 14 && h < 18);
                    return <div key={h} title={`${h}:00`} className={`h-3.5 rounded-sm ${isPeak ? "bg-amber-400/90" : "bg-emerald-400/70"}`} />;
                  })}
                </div>
              </div>
              <div className="space-y-3">
                <div className="grid grid-cols-2 gap-3">
                  <Input label={tx("个人默认 RPM", "Default RPM")} type="number" value={draft.default_rpm || 300} onChange={(e) => setDraft({ ...draft, default_rpm: Number(e.target.value) })} />
                  <Input label={tx("最大并发流", "Max Concurrency")} type="number" value={draft.default_concurrency || 32} onChange={(e) => setDraft({ ...draft, default_concurrency: Number(e.target.value) })} />
                </div>
                <div className="flex items-center justify-between rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
                  <span className="text-xs font-semibold">{tx("开启订阅每日自动预热 (Daily Warm-up)", "Enable Daily Warm-up")}</span>
                  <ToggleSwitch checked={Boolean(draft.daily_warmup_enabled)} onChange={() => setDraft({ ...draft, daily_warmup_enabled: !draft.daily_warmup_enabled })} />
                </div>
              </div>
            </Card>

            <Card title={tx("隐私承诺与跨设备加密同步", "Zero-Retention & Cross-Device Backup")}>
              <div className="space-y-3">
                <div className="flex items-center justify-between rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
                  <span className="text-xs font-semibold">{tx("严格零正文留存（仅记元数据账单）", "Strict Zero-Retention Privacy")}</span>
                  <ToggleSwitch checked={Boolean(draft.zero_retention_privacy)} tone="emerald" onChange={() => setDraft({ ...draft, zero_retention_privacy: !draft.zero_retention_privacy })} />
                </div>
                <Select label={tx("跨设备配置同步后端", "Cross-Device Sync")} value={draft.backup_provider || "none"} onChange={(e) => setDraft({ ...draft, backup_provider: e.target.value })}>
                  <option value="none">{tx("仅云端账号保存", "Cloud Account Only")}</option>
                  <option value="webdav">WebDAV (坚果云 / Nextcloud)</option>
                  <option value="s3">S3 / Cloudflare R2 / MinIO</option>
                  <option value="github">Encrypted GitHub Private Repo</option>
                </Select>
                <Input label={tx("同步目标地址 / OTLP 端点", "Target URL")} value={draft.backup_target || ""} onChange={(e) => setDraft({ ...draft, backup_target: e.target.value })} placeholder="https://dav.jianguoyun.com/dav/owlayai" />
                <div className="flex justify-end pt-1">
                  <Button onClick={() => void saveSettings()}>
                    <Save className="h-4 w-4" /> {tx("保存个人设置", "Save Preferences")}
                  </Button>
                </div>
              </div>
            </Card>
          </div>
        </div>
      )}

      {/* Tab 2: 已绑 Link 设备 */}
      {subTab === "devices" && (
        <Card title={tx("已绑定的客户端 Link 设备", "Bound Client Link Devices")} subtitle={tx("客户端 Link 采用设备令牌免手配 API Key；设备遗失可随时远程踢下线", "Zero-config desktop connectors — revoke remotely anytime")}>
          {linkDevices.length === 0 ? (
            <div className="space-y-4">
              <EmptyState title={tx("暂无已绑定的 Link 桌面设备", "No Link devices connected yet")} description={tx("在本机终端运行以下命令即可绑定客户端 Link：", "Run the command below on your computer to bind OwlayAI Link:")} />
              <CodeBlock code={`mtsec-link login --cloud ${apiBase} --email ${account?.email || "demo@mtsec.dev"}`} copyLabel={tx("复制命令", "Copy")} copiedLabel={tx("已复制", "Copied")} />
            </div>
          ) : (
            <div className="space-y-2.5">
              {linkDevices.map((d) => (
                <div key={d.id} className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 text-xs dark:border-slate-800 dark:bg-slate-950">
                  <div>
                    <div className="font-bold text-slate-900 dark:text-white">{d.device_name || d.id}</div>
                    <div className="mt-0.5 font-mono text-[11px] text-slate-500">{d.platform} · {d.active_workspace_id}</div>
                  </div>
                  {d.revoked ? (
                    <Badge tone="rose">{tx("已远程吊销", "Revoked")}</Badge>
                  ) : (
                    <Button size="sm" variant="danger" onClick={async () => { await apiRequest(apiBase, `/api/v1/portal/devices/${d.id}`, { method: "DELETE", token }); setToast({ tone: "info", text: tx("设备已远程下线", "Device revoked") }); await onRefresh(); }}>
                      {tx("远程踢下线", "Revoke")}
                    </Button>
                  )}
                </div>
              ))}
            </div>
          )}
        </Card>
      )}

      {/* Tab 3: 个人资料与密码安全 */}
      {subTab === "profile" && (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
          <Card title={tx("个人显示名称与基础资料", "Account Display Profile")} subtitle={tx("修改显示名后将实时更新右上角登录用户名展示", "Updates your top-right logged-in display name immediately")}>
            <div className="space-y-3.5">
              <Input label={tx("登录邮箱（唯一标识）", "Account Email")} value={account?.email || ""} disabled />
              <Input label={tx("显示用户名", "Display Name")} value={displayName} onChange={(e) => setDisplayName(e.target.value)} placeholder="猫头鹰开发者" />
              <div className="flex justify-end pt-1">
                <Button disabled={savingProfile} onClick={() => void saveProfile()}>
                  <Save className="h-4 w-4" /> {tx("保存个人资料", "Save Profile")}
                </Button>
              </div>
            </div>
          </Card>

          <Card title={tx("修改登录密码", "Change Password")} subtitle={tx("密码采用强单向哈希存储，修改后立即生效", "Strong hashed password storage")}>
            <div className="space-y-3.5">
              <Input label={tx("当前密码", "Current Password")} type="password" value={curPwd} onChange={(e) => setCurPwd(e.target.value)} />
              <Input label={tx("新密码（至少 6 位）", "New Password (min 6 chars)")} type="password" value={newPwd} onChange={(e) => setNewPwd(e.target.value)} />
              <div className="flex justify-end pt-1">
                <Button variant="secondary" disabled={savingProfile || !newPwd} onClick={() => void saveProfile()}>
                  <Lock className="h-3.5 w-3.5" /> {tx("更新登录密码", "Update Password")}
                </Button>
              </div>
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}
