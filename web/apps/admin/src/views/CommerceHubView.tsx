import React, { useMemo, useState } from "react";
import {
  ArrowDownLeft,
  ArrowUpRight,
  Ban,
  Check,
  Copy,
  CreditCard,
  Crown,
  Download,
  Eye,
  Gift,
  KeyRound,
  Laptop,
  Layers,
  Percent,
  Plus,
  Search,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Sparkles,
  UserPlus,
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
  Drawer,
  EmptyState,
  Input,
  Modal,
  Select,
  StatCard,
  formatMicroCredits,
} from "@mtsec/ui";
import type { RoutingGroup, ToastSetter } from "../types";

export interface MemberTierConfig {
  id: "normal" | "vip" | "svip" | string;
  name: string;
  name_en: string;
  badge_color: string;
  min_spend_credits: number;
  base_discount: number;
  group_discounts: Record<string, number>;
  rpm_limit: number;
  max_concurrency: number;
  max_api_keys: number;
  swap_bonus_bps: number;
  perks: string[];
}

export interface WalletTransaction {
  id: string;
  account_id: string;
  workspace_id: string;
  user_email: string;
  kind: string;
  bucket: string;
  delta_micro: number;
  balance_after_micro: number;
  reason: string;
  operator: string;
  created_at: string;
}

export interface RedeemCard {
  code: string;
  batch_id: string;
  batch_name: string;
  card_type: "credits" | "promo" | "tier_upgrade" | string;
  permanent_micro: number;
  promo_micro: number;
  grant_tier?: string;
  status: "active" | "redeemed" | "voided" | string;
  expires_at?: string;
  redeemed_by_email?: string;
  redeemed_at?: string;
  created_at: string;
}

function formatDiscountZH(mult: number, zh: boolean): string {
  if (!mult || mult >= 0.999) return zh ? "原价 (1.0×)" : "100% (Base)";
  const zhe = Number((mult * 10).toFixed(1));
  const off = Math.round((1 - mult) * 100);
  return zh ? `${zhe} 折 (-${off}%)` : `${off}% OFF`;
}

function TierBadge({ tier, zh = true }: { tier: string; zh?: boolean }) {
  if (tier === "svip") {
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-gradient-to-r from-violet-600 via-purple-600 to-amber-500 px-2.5 py-0.5 text-[11px] font-bold text-white shadow-xs">
        <Crown className="h-3 w-3" /> {zh ? "SVIP 尊享" : "SVIP"}
      </span>
    );
  }
  if (tier === "vip") {
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-gradient-to-r from-amber-500 to-orange-500 px-2.5 py-0.5 text-[11px] font-bold text-white shadow-xs">
        <Sparkles className="h-3 w-3" /> {zh ? "VIP 会员" : "VIP"}
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2.5 py-0.5 text-[11px] font-semibold text-slate-600 dark:bg-slate-800 dark:text-slate-300">
      {zh ? "普通会员" : "Standard"}
    </span>
  );
}

export function CommerceHubView({
  apiBase,
  adminToken,
  users,
  memberTiers,
  transactions,
  redeemCards,
  summary,
  groups,
  onRefresh,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  users: any[];
  memberTiers: MemberTierConfig[];
  transactions: WalletTransaction[];
  redeemCards: RedeemCard[];
  summary: any;
  groups: RoutingGroup[];
  onRefresh: () => Promise<void>;
  setToast: ToastSetter;
}) {
  const { locale, tx } = useI18n();
  const zh = locale === "zh";
  const [subTab, setSubTab] = useState<"users" | "tiers" | "wallets" | "cards">("users");

  // 用户筛选
  const [userQuery, setUserQuery] = useState("");
  const [tierFilter, setTierFilter] = useState("all");
  const [statusFilter, setStatusFilter] = useState("all");

  // 账变筛选
  const [txnKindFilter, setTxnKindFilter] = useState("all");

  // 卡密筛选 & 复制提示
  const [cardStatusFilter, setCardStatusFilter] = useState("all");
  const [cardQuery, setCardQuery] = useState("");
  const [copiedCode, setCopiedCode] = useState("");

  // 弹窗 1：新建用户
  const [createUserOpen, setCreateUserOpen] = useState(false);
  const [cuEmail, setCuEmail] = useState("");
  const [cuName, setCuName] = useState("");
  const [cuPass, setCuPass] = useState("owlay123456");
  const [cuTier, setCuTier] = useState("normal");
  const [cuPerm, setCuPerm] = useState(50);
  const [cuPromo, setCuPromo] = useState(10);
  const [cuNotes, setCuNotes] = useState("");

  // 弹窗 2：编辑用户 / 调级 / 冻结
  const [editUser, setEditUser] = useState<any>(null);
  const [euName, setEuName] = useState("");
  const [euTier, setEuTier] = useState("normal");
  const [euStatus, setEuStatus] = useState("active");
  const [euNotes, setEuNotes] = useState("");

  // 弹窗 3：钱包人工调账（支持加款/扣减+审计原因）
  const [adjOpen, setAdjOpen] = useState(false);
  const [adjUserId, setAdjUserId] = useState("");
  const [adjDirection, setAdjDirection] = useState<"credit" | "debit">("credit");
  const [adjBucket, setAdjBucket] = useState<"permanent" | "promo">("permanent");
  const [adjAmount, setAdjAmount] = useState(100);
  const [adjReason, setAdjReason] = useState("线下对公转账充值入账");

  // 弹窗 4：编辑会员等级与分组优惠
  const [editTier, setEditTier] = useState<MemberTierConfig | null>(null);
  const [etDraft, setEtDraft] = useState<MemberTierConfig | null>(null);

  // 弹窗 5：批量发行卡密 / 会员升级卡
  const [batchModalOpen, setBatchModalOpen] = useState(false);
  const [bName, setBName] = useState("2026 春季 VIP 算力礼包");
  const [bPrefix, setBPrefix] = useState("OWLAY-VIP");
  const [bCustomCode, setBCustomCode] = useState("");
  const [bCount, setBCount] = useState(5);
  const [bCardType, setBCardType] = useState<"credits" | "promo" | "tier_upgrade">("credits");
  const [bGrantTier, setBGrantTier] = useState<"vip" | "svip">("vip");
  const [bPermCredits, setBPermCredits] = useState(100);
  const [bPromoCredits, setBPromoCredits] = useState(0);
  const [bExpiresDays, setBExpiresDays] = useState(90);
  const [generatedBatch, setGeneratedBatch] = useState<RedeemCard[]>([]);

  // 抽屉：360° 用户详情
  const [drawerLoading, setDrawerLoading] = useState(false);
  const [drawerData, setDrawerData] = useState<any>(null);

  async function openUserDrawer(accountId: string) {
    setDrawerLoading(true);
    try {
      const data = await apiRequest<any>(apiBase, `/api/v1/admin/users/${accountId}/detail`, { adminToken });
      setDrawerData(data);
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("加载用户详情失败", "Failed to load profile") });
    } finally {
      setDrawerLoading(false);
    }
  }

  function openEditUserModal(u: any) {
    setEditUser(u);
    setEuName(u.account.display_name || "");
    setEuTier(u.account.tier || "normal");
    setEuStatus(u.account.status || "active");
    setEuNotes(u.account.notes || "");
  }

  function openAdjustModal(accountId?: string) {
    setAdjUserId(accountId || users[0]?.account?.id || "");
    setAdjDirection("credit");
    setAdjBucket("permanent");
    setAdjAmount(100);
    setAdjReason(tx("线下转账 / 活动补偿入账", "Manual top-up / compensation"));
    setAdjOpen(true);
  }

  function openTierModal(t: MemberTierConfig) {
    setEditTier(t);
    const mergedGroups: Record<string, number> = {
      official: t.group_discounts?.official ?? t.base_discount,
      economy: t.group_discounts?.economy ?? t.base_discount,
      community: t.group_discounts?.community ?? t.base_discount,
      ...(t.group_discounts || {}),
    };
    setEtDraft({ ...t, group_discounts: mergedGroups, perks: [...(t.perks || [])] });
  }

  const filteredUsers = useMemo(() => {
    const q = userQuery.trim().toLowerCase();
    return users.filter((u) => {
      const tier = u.account?.tier || "normal";
      const status = u.account?.status || "active";
      if (tierFilter !== "all" && tier !== tierFilter) return false;
      if (statusFilter !== "all" && status !== statusFilter) return false;
      if (q) {
        return (
          (u.account?.email || "").toLowerCase().includes(q) ||
          (u.account?.display_name || "").toLowerCase().includes(q) ||
          (u.account?.notes || "").toLowerCase().includes(q) ||
          (u.account?.id || "").toLowerCase().includes(q)
        );
      }
      return true;
    });
  }, [users, userQuery, tierFilter, statusFilter]);

  const filteredTxns = useMemo(() => {
    return transactions.filter((t) => txnKindFilter === "all" || t.kind === txnKindFilter);
  }, [transactions, txnKindFilter]);

  const filteredCards = useMemo(() => {
    const q = cardQuery.trim().toLowerCase();
    return redeemCards.filter((c) => {
      if (cardStatusFilter !== "all" && c.status !== cardStatusFilter) return false;
      if (q) {
        return (
          c.code.toLowerCase().includes(q) ||
          (c.batch_name || "").toLowerCase().includes(q) ||
          (c.redeemed_by_email || "").toLowerCase().includes(q)
        );
      }
      return true;
    });
  }, [redeemCards, cardStatusFilter, cardQuery]);

  const activeCardsCount = redeemCards.filter((c) => c.status === "active").length;
  const redeemedCardsCount = redeemCards.filter((c) => c.status === "redeemed").length;
  const tierCounts = summary?.tier_counts || { normal: 0, vip: 0, svip: 0 };

  const matrixGroups = [
    { key: "official", label: tx("官稳高可用主力组", "Official Direct Pool"), refModel: "Claude Sonnet 4.6", basePrice: 24 },
    { key: "economy", label: tx("峰谷性价比经济组", "Economy Peak/Valley Pool"), refModel: "DeepSeek V4", basePrice: 4 },
    { key: "community", label: tx("社区共享节点池", "Community Shared Pool"), refModel: "Claude Sonnet 4.6 (共享)", basePrice: 12 },
  ];

  const copyText = (text: string, label?: string) => {
    void navigator.clipboard?.writeText(text);
    setCopiedCode(text);
    setToast({ tone: "success", text: label || tx(`已复制：${text}`, `Copied: ${text}`) });
    setTimeout(() => setCopiedCode(""), 1800);
  };

  function exportCardsCSV(list: RedeemCard[]) {
    const header = "Code,Batch,Type,GrantTier,PermanentCredits,PromoCredits,Status,RedeemedBy\n";
    const rows = list
      .map(
        (c) =>
          `${c.code},"${c.batch_name}",${c.card_type},${c.grant_tier || ""},${(c.permanent_micro / 1_000_000).toFixed(2)},${(c.promo_micro / 1_000_000).toFixed(2)},${c.status},${c.redeemed_by_email || ""}`
      )
      .join("\n");
    const blob = new Blob(["\uFEFF" + header + rows], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `owlayai-redeem-cards-${Date.now()}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <div className="space-y-6">
      {/* 顶部 4 张经营级核心资产 KPI */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label={tx("注册会员总览", "Member Directory")}
          value={String(users.length)}
          hint={tx(`普通 ${tierCounts.normal || 0} · VIP ${tierCounts.vip || 0} · SVIP ${tierCounts.svip || 0}`, `Std ${tierCounts.normal || 0} · VIP ${tierCounts.vip || 0} · SVIP ${tierCounts.svip || 0}`)}
          icon={<Users className="h-4 w-4" />}
          tone="indigo"
        />
        <StatCard
          label={tx("全站永久积分沉淀池", "Permanent Credit Float")}
          value={formatMicroCredits(summary?.total_permanent_micro)}
          hint={tx("用户已充值实付可用余额", "Paid spendable balance")}
          icon={<WalletIcon className="h-4 w-4" />}
          tone="emerald"
        />
        <StatCard
          label={tx("活动积分 / 待结算收益", "Promo / Earnings Float")}
          value={formatMicroCredits((summary?.total_promo_micro || 0) + (summary?.total_earnings_micro || 0))}
          hint={tx(`账变流水累计 ${transactions.length} 笔`, `${transactions.length} audit ledger txns`)}
          icon={<Sparkles className="h-4 w-4" />}
          tone="violet"
        />
        <StatCard
          label={tx("卡密库存（待核销 / 总数）", "Redeem Cards (Active / Total)")}
          value={`${activeCardsCount} / ${redeemCards.length}`}
          hint={tx(`已成功核销 ${redeemedCardsCount} 张`, `${redeemedCardsCount} redeemed`)}
          icon={<CreditCard className="h-4 w-4" />}
          tone="amber"
        />
      </div>

      {/* 4 标签专业商业化分段导航 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5 rounded-2xl border border-slate-200 bg-white p-1 shadow-2xs dark:border-slate-800 dark:bg-slate-900">
          {(
            [
              ["users", tx(`用户管理 (${users.length})`, `Users (${users.length})`), <Users className="h-3.5 w-3.5" />],
              ["tiers", tx("会员等级与分组优惠", "Tiers & Group Discounts"), <Crown className="h-3.5 w-3.5" />],
              ["wallets", tx(`钱包总账与流水 (${transactions.length})`, `Wallet Ledger (${transactions.length})`), <WalletIcon className="h-3.5 w-3.5" />],
              ["cards", tx(`卡密批次与核销 (${redeemCards.length})`, `Redeem Cards (${redeemCards.length})`), <Gift className="h-3.5 w-3.5" />],
            ] as const
          ).map(([id, lbl, ic]) => (
            <button
              key={id}
              type="button"
              onClick={() => setSubTab(id)}
              className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
                subTab === id
                  ? "bg-indigo-600 text-white shadow-xs"
                  : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
              }`}
            >
              {ic} {lbl}
            </button>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {subTab === "users" && (
            <Button
              size="sm"
              onClick={() => {
                setCuEmail("");
                setCuName("");
                setCuPass("owlay123456");
                setCuTier("vip");
                setCuPerm(100);
                setCuPromo(20);
                setCuNotes("");
                setCreateUserOpen(true);
              }}
            >
              <UserPlus className="h-3.5 w-3.5" /> {tx("新建会员账号", "New User")}
            </Button>
          )}
          {subTab === "wallets" && (
            <Button size="sm" onClick={() => openAdjustModal()}>
              <Sliders className="h-3.5 w-3.5" /> {tx("人工调账（加款 / 扣减）", "Manual Adjust")}
            </Button>
          )}
          {subTab === "cards" && (
            <>
              <Button size="sm" variant="secondary" onClick={() => exportCardsCSV(filteredCards)}>
                <Download className="h-3.5 w-3.5" /> {tx("导出 CSV", "Export CSV")}
              </Button>
              <Button
                size="sm"
                onClick={() => {
                  setGeneratedBatch([]);
                  setBatchModalOpen(true);
                }}
              >
                <Plus className="h-3.5 w-3.5" /> {tx("批量发行卡密 / 升级卡", "Generate Card Batch")}
              </Button>
            </>
          )}
        </div>
      </div>

      {/* ================================================================= */}
      {/* TAB 1: 专业用户管理目录 */}
      {/* ================================================================= */}
      {subTab === "users" && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200/90 bg-white px-4 py-3 dark:border-slate-800 dark:bg-slate-900">
            <div className="flex flex-wrap items-center gap-1.5">
              {(
                [
                  ["all", tx("全部等级", "All Tiers")],
                  ["normal", tx("普通会员", "Standard")],
                  ["vip", tx("VIP 会员", "VIP")],
                  ["svip", tx("SVIP 尊享", "SVIP")],
                ] as const
              ).map(([tid, lbl]) => (
                <button
                  key={tid}
                  type="button"
                  onClick={() => setTierFilter(tid)}
                  className={`cursor-pointer rounded-full px-3 py-1 text-xs font-semibold transition ${
                    tierFilter === tid ? "bg-indigo-600 text-white" : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                  }`}
                >
                  {lbl}
                </button>
              ))}
              <select
                value={statusFilter}
                onChange={(e) => setStatusFilter(e.target.value)}
                className="ml-1 rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-medium dark:border-slate-700 dark:bg-slate-950"
              >
                <option value="all">{tx("全部状态", "All Status")}</option>
                <option value="active">{tx("正常生效", "Active")}</option>
                <option value="suspended">{tx("已冻结", "Suspended")}</option>
              </select>
            </div>
            <div className="relative w-64">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
              <input
                value={userQuery}
                onChange={(e) => setUserQuery(e.target.value)}
                placeholder={tx("搜索昵称 / 邮箱 / 运营备注...", "Search name, email, notes...")}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
              />
            </div>
          </div>

          <Card>
            {filteredUsers.length === 0 ? (
              <EmptyState title={tx("没有匹配的会员账号", "No matching users")} />
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800">
                    <tr>
                      <th className="py-3 font-medium">{tx("会员档案", "Member Profile")}</th>
                      <th className="py-3 font-medium">{tx("等级与分组专享优惠", "Tier & Group Discounts")}</th>
                      <th className="py-3 font-medium">{tx("钱包余额（永久 / 活动 / 收益）", "Wallet Balances")}</th>
                      <th className="py-3 font-medium">{tx("密钥 / 设备", "Keys / Link")}</th>
                      <th className="py-3 font-medium">{tx("状态", "Status")}</th>
                      <th className="py-3 text-right font-medium">{tx("操作", "Actions")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100 dark:divide-slate-800/80">
                    {filteredUsers.map((u) => {
                      const acc = u.account;
                      const tc: MemberTierConfig | undefined = u.tier_config;
                      const avatarBg =
                        acc.tier === "svip"
                          ? "from-violet-600 to-amber-500"
                          : acc.tier === "vip"
                            ? "from-amber-500 to-orange-500"
                            : "from-slate-500 to-slate-600";
                      return (
                        <tr key={acc.id} className="transition hover:bg-slate-50/70 dark:hover:bg-slate-800/30">
                          <td className="py-3.5 pr-3">
                            <div className="flex items-center gap-3">
                              <div className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br ${avatarBg} text-xs font-bold text-white shadow-xs`}>
                                {(acc.display_name || acc.email || "U").slice(0, 1).toUpperCase()}
                              </div>
                              <div className="min-w-0">
                                <div className="font-semibold text-slate-900 dark:text-white">{acc.display_name}</div>
                                <div className="font-mono text-[11px] text-slate-400">{acc.email}</div>
                                {acc.notes && <div className="mt-0.5 max-w-[220px] truncate text-[10px] text-slate-500">{acc.notes}</div>}
                              </div>
                            </div>
                          </td>
                          <td className="py-3.5 pr-3">
                            <div className="space-y-1.5">
                              <TierBadge tier={acc.tier || "normal"} zh={zh} />
                              {tc && (
                                <div className="flex flex-wrap gap-1 text-[10px] text-slate-500">
                                  <span className="rounded bg-slate-100 px-1.5 py-0.5 dark:bg-slate-800">
                                    {tx("官稳", "Off")} {formatDiscountZH(tc.group_discounts?.official ?? tc.base_discount, zh)}
                                  </span>
                                  <span className="rounded bg-slate-100 px-1.5 py-0.5 dark:bg-slate-800">
                                    {tx("经济", "Eco")} {formatDiscountZH(tc.group_discounts?.economy ?? tc.base_discount, zh)}
                                  </span>
                                  <span className="rounded bg-slate-100 px-1.5 py-0.5 dark:bg-slate-800">
                                    {tx("共享", "Com")} {formatDiscountZH(tc.group_discounts?.community ?? tc.base_discount, zh)}
                                  </span>
                                </div>
                              )}
                            </div>
                          </td>
                          <td className="py-3.5 pr-3 font-mono">
                            <div className="font-bold text-emerald-600 dark:text-emerald-400">
                              {formatMicroCredits(u.wallet?.permanent_micro)} <span className="font-sans text-[10px] font-normal text-slate-400">{tx("永久", "Perm")}</span>
                            </div>
                            <div className="mt-0.5 flex items-center gap-2 text-[11px]">
                              <span className="text-sky-600 dark:text-sky-400">{formatMicroCredits(u.wallet?.promo_micro)} {tx("活动", "Promo")}</span>
                              <span className="text-slate-300">·</span>
                              <span className="text-violet-600 dark:text-violet-400">{formatMicroCredits((u.wallet?.pending_earnings_micro || 0) + (u.wallet?.available_earnings_micro || 0))} {tx("收益", "Earn")}</span>
                            </div>
                          </td>
                          <td className="py-3.5 font-mono text-slate-600 dark:text-slate-300">
                            {u.keys_count} / {u.devices_count}
                          </td>
                          <td className="py-3.5">
                            <Badge dot tone={acc.status === "suspended" ? "rose" : "emerald"}>
                              {acc.status === "suspended" ? tx("已冻结", "Suspended") : tx("正常", "Active")}
                            </Badge>
                          </td>
                          <td className="py-3.5 text-right">
                            <div className="inline-flex items-center gap-1.5">
                              <Button size="sm" variant="ghost" onClick={() => void openUserDrawer(acc.id)}>
                                <Eye className="h-3.5 w-3.5" /> {tx("360° 档案", "Profile")}
                              </Button>
                              <Button size="sm" variant="secondary" onClick={() => openEditUserModal(u)}>
                                <Crown className="h-3.5 w-3.5" /> {tx("调级", "Tier")}
                              </Button>
                              <Button size="sm" onClick={() => openAdjustModal(acc.id)}>
                                <WalletIcon className="h-3.5 w-3.5" /> {tx("调账", "Adjust")}
                              </Button>
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </div>
      )}

      {/* ================================================================= */}
      {/* TAB 2: 会员等级（普通会员 / VIP / SVIP）与分组差异化优惠矩阵 */}
      {/* ================================================================= */}
      {subTab === "tiers" && (
        <div className="space-y-6">
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
            {memberTiers.map((t) => {
              const accentBar =
                t.id === "svip"
                  ? "from-violet-600 via-purple-600 to-amber-500"
                  : t.id === "vip"
                    ? "from-amber-400 via-amber-500 to-orange-500"
                    : "from-slate-400 to-slate-500";
              const count = tierCounts[t.id] || 0;
              return (
                <div
                  key={t.id}
                  className="flex flex-col justify-between overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs transition hover:shadow-md dark:border-slate-800 dark:bg-slate-900"
                >
                  <div>
                    <div className={`h-1.5 w-full bg-gradient-to-r ${accentBar}`} />
                    <div className="p-5">
                      <div className="flex items-start justify-between gap-2">
                        <div>
                          <TierBadge tier={t.id} zh={zh} />
                          <div className="mt-2 text-xs text-slate-500">
                            {t.min_spend_credits > 0
                              ? tx(`累计消费/充值满 ¥${t.min_spend_credits} 或后台直授`, `Threshold ¥${t.min_spend_credits} or manual grant`)
                              : tx("注册即享默认基础等级", "Default tier upon signup")}
                          </div>
                        </div>
                        <Badge tone="neutral">{tx(`${count} 位会员`, `${count} users`)}</Badge>
                      </div>

                      <div className="mt-4 flex items-baseline gap-2 rounded-xl bg-slate-50 p-3.5 dark:bg-slate-950">
                        <span className="font-mono text-2xl font-bold text-slate-900 dark:text-white">
                          {t.base_discount >= 0.999 ? tx("原价", "100%") : `${Number((t.base_discount * 10).toFixed(1))} ${tx("折", "x")}`}
                        </span>
                        <span className="text-xs text-slate-500">{tx("全局基准折率", "Base Rate")}</span>
                        <span className="ml-auto font-mono text-xs font-semibold text-emerald-600">
                          {tx(`换积分 +${Math.round(t.swap_bonus_bps / 100)}%`, `Swap +${Math.round(t.swap_bonus_bps / 100)}%`)}
                        </span>
                      </div>

                      {/* 分组差异化折率 pills */}
                      <div className="mt-4 space-y-1.5 text-xs">
                        <div className="text-[11px] font-semibold text-slate-500">{tx("各路由分组专享折扣：", "Per-Group Discounts:")}</div>
                        <div className="grid grid-cols-3 gap-1.5 text-center">
                          {(
                            [
                              ["official", tx("官稳主力", "Official")],
                              ["economy", tx("峰谷经济", "Economy")],
                              ["community", tx("社区共享", "Shared")],
                            ] as const
                          ).map(([gk, glbl]) => {
                            const val = t.group_discounts?.[gk] ?? t.base_discount;
                            return (
                              <div key={gk} className="rounded-xl border border-slate-200/80 px-2 py-2 dark:border-slate-800">
                                <div className="text-[10px] text-slate-400">{glbl}</div>
                                <div className="mt-0.5 font-mono text-xs font-bold text-indigo-600 dark:text-indigo-400">
                                  {val >= 0.999 ? tx("原价", "1.0×") : `${Number((val * 10).toFixed(1))}${tx("折", "x")}`}
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      </div>

                      <div className="mt-4 grid grid-cols-3 gap-2 text-center text-[11px] text-slate-500">
                        <div className="rounded-lg bg-slate-50 py-1.5 dark:bg-slate-950">
                          <div className="font-mono font-bold text-slate-800 dark:text-slate-200">{t.rpm_limit}</div>
                          <div>RPM</div>
                        </div>
                        <div className="rounded-lg bg-slate-50 py-1.5 dark:bg-slate-950">
                          <div className="font-mono font-bold text-slate-800 dark:text-slate-200">{t.max_concurrency}</div>
                          <div>{tx("并发", "Conc")}</div>
                        </div>
                        <div className="rounded-lg bg-slate-50 py-1.5 dark:bg-slate-950">
                          <div className="font-mono font-bold text-slate-800 dark:text-slate-200">{t.max_api_keys}</div>
                          <div>{tx("密钥上限", "Max Keys")}</div>
                        </div>
                      </div>

                      <ul className="mt-4 space-y-1.5 text-xs text-slate-600 dark:text-slate-400">
                        {(t.perks || []).map((pk, i) => (
                          <li key={i} className="flex items-start gap-1.5">
                            <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-500" />
                            <span>{pk}</span>
                          </li>
                        ))}
                      </ul>
                    </div>
                  </div>

                  <div className="border-t border-slate-100 bg-slate-50/70 px-5 py-3 dark:border-slate-800 dark:bg-slate-950/50">
                    <Button size="sm" variant="secondary" className="w-full" onClick={() => openTierModal(t)}>
                      <Percent className="h-3.5 w-3.5" /> {tx("配置等级权益与分组折率", "Configure Tier & Discounts")}
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>

          {/* 分组优惠实时对比试算矩阵 */}
          <Card
            title={tx("全站路由分组 × 会员等级优惠试算矩阵", "Routing Group × Member Tier Discount Matrix")}
            subtitle={tx("清晰对比不同会员等级在各线路分组下享有的真实折率与代表模型折后单价，防止价格倒挂", "Live comparison of effective discount & net unit price per routing group across tiers")}
          >
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800">
                  <tr>
                    <th className="py-3 font-medium">{tx("路由分组 / 线路池", "Routing Group / Pool")}</th>
                    <th className="py-3 font-medium">{tx("基准参考价", "Base Reference")}</th>
                    {memberTiers.map((t) => (
                      <th key={t.id} className="py-3 font-medium">
                        <TierBadge tier={t.id} zh={zh} />
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                  {matrixGroups.map((mg) => (
                    <tr key={mg.key}>
                      <td className="py-3.5">
                        <div className="font-semibold text-slate-900 dark:text-white">{mg.label}</div>
                        <div className="font-mono text-[11px] text-slate-400">{mg.key} · {mg.refModel}</div>
                      </td>
                      <td className="py-3.5 font-mono font-semibold text-slate-600 dark:text-slate-300">
                        ¥{mg.basePrice.toFixed(2)}/M
                      </td>
                      {memberTiers.map((t) => {
                        const mult = t.group_discounts?.[mg.key] ?? t.base_discount;
                        const net = mg.basePrice * mult;
                        const lowMargin = mult < 0.72;
                        return (
                          <td key={t.id} className="py-3.5 font-mono">
                            <div className="flex items-center gap-2">
                              <span className="font-bold text-slate-900 dark:text-white">¥{net.toFixed(2)}/M</span>
                              <Badge tone={lowMargin ? "rose" : mult < 0.99 ? "emerald" : "neutral"}>
                                {formatDiscountZH(mult, zh)}
                              </Badge>
                            </div>
                          </td>
                        );
                      })}
                    </tr>
                  ))}
                  {groups
                    .filter((g) => !["official", "economy", "community"].includes(g.id))
                    .map((g) => (
                      <tr key={g.id}>
                        <td className="py-3.5">
                          <div className="font-semibold text-slate-900 dark:text-white">{g.name}</div>
                          <div className="font-mono text-[11px] text-slate-400">{g.id} · {tx("策略", "Strategy")}: {g.strategy} ({g.tier})</div>
                        </td>
                        <td className="py-3.5 text-slate-400">{tx(`继承 ${g.tier} 池`, `Inherits ${g.tier}`)}</td>
                        {memberTiers.map((t) => {
                          const mult = t.group_discounts?.[g.id] ?? t.group_discounts?.[g.tier] ?? t.base_discount;
                          return (
                            <td key={t.id} className="py-3.5">
                              <Badge tone={mult < 0.99 ? "indigo" : "neutral"}>{formatDiscountZH(mult, zh)}</Badge>
                            </td>
                          );
                        })}
                      </tr>
                    ))}
                </tbody>
              </table>
            </div>
          </Card>
        </div>
      )}

      {/* ================================================================= */}
      {/* TAB 3: 钱包总账与不可篡改账变审计流水 */}
      {/* ================================================================= */}
      {subTab === "wallets" && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-1.5 rounded-2xl border border-slate-200/90 bg-white px-4 py-3 dark:border-slate-800 dark:bg-slate-900">
            {(
              [
                ["all", tx("全部流水", "All")],
                ["admin_credit", tx("后台加款", "Admin Credit")],
                ["admin_debit", tx("后台扣减", "Admin Debit")],
                ["redeem_code", tx("卡密核销", "Card Redeem")],
                ["sharer_swap", tx("共享收益转积分", "Sharer Swap")],
              ] as const
            ).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                onClick={() => setTxnKindFilter(k)}
                className={`cursor-pointer rounded-full px-3 py-1 text-xs font-semibold transition ${
                  txnKindFilter === k ? "bg-indigo-600 text-white" : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>

          <Card title={tx("全站不可篡改资金账变流水", "Immutable Wallet Transaction Ledger")} subtitle={tx("每笔人工调账、卡密核销、冲正扣减均留痕记录操作人、资金桶与变动后余额", "Full audit trail for every credit/debit mutation")}>
            {filteredTxns.length === 0 ? (
              <EmptyState title={tx("暂无匹配账变流水", "No wallet transactions yet")} />
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800">
                    <tr>
                      <th className="py-3 font-medium">{tx("流水号", "Txn ID")}</th>
                      <th className="py-3 font-medium">{tx("用户邮箱", "User")}</th>
                      <th className="py-3 font-medium">{tx("业务类型 / 资金池", "Kind / Bucket")}</th>
                      <th className="py-3 font-medium">{tx("变动金额", "Delta")}</th>
                      <th className="py-3 font-medium">{tx("变动后余额", "Balance After")}</th>
                      <th className="py-3 font-medium">{tx("审计备注 / 操作人", "Reason / Operator")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                    {filteredTxns.map((t) => {
                      const pos = t.delta_micro >= 0;
                      const kindLbl =
                        ({
                          admin_credit: tx("人工加款", "Admin Credit"),
                          admin_debit: tx("人工扣减", "Admin Debit"),
                          redeem_code: tx("卡密核销", "Card Redeem"),
                          sharer_swap: tx("收益转积分", "Sharer Swap"),
                        }[t.kind] || t.kind);
                      return (
                        <tr key={t.id}>
                          <td className="py-3 font-mono text-slate-500">{t.id}</td>
                          <td className="py-3 font-mono font-semibold text-slate-900 dark:text-white">{t.user_email || t.workspace_id}</td>
                          <td className="py-3">
                            <div className="flex items-center gap-1.5">
                              <Badge tone={pos ? "emerald" : "rose"}>{kindLbl}</Badge>
                              <Badge tone={t.bucket === "promo" ? "sky" : "neutral"}>
                                {t.bucket === "promo" ? tx("活动池", "Promo") : tx("永久池", "Permanent")}
                              </Badge>
                            </div>
                          </td>
                          <td className={`py-3 font-mono font-bold ${pos ? "text-emerald-600" : "text-rose-600"}`}>
                            <span className="inline-flex items-center gap-0.5">
                              {pos ? <ArrowDownLeft className="h-3.5 w-3.5" /> : <ArrowUpRight className="h-3.5 w-3.5" />}
                              {pos ? "+" : ""}
                              {formatMicroCredits(t.delta_micro)}
                            </span>
                          </td>
                          <td className="py-3 font-mono text-slate-700 dark:text-slate-300">{formatMicroCredits(t.balance_after_micro)}</td>
                          <td className="py-3">
                            <div className="text-slate-700 dark:text-slate-200">{t.reason}</div>
                            <div className="font-mono text-[10px] text-slate-400">by {t.operator}</div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </div>
      )}

      {/* ================================================================= */}
      {/* TAB 4: 卡密批次与权益升级卡管理 */}
      {/* ================================================================= */}
      {subTab === "cards" && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200/90 bg-white px-4 py-3 dark:border-slate-800 dark:bg-slate-900">
            <div className="flex flex-wrap gap-1.5">
              {(
                [
                  ["all", tx(`全部 (${redeemCards.length})`, `All (${redeemCards.length})`)],
                  ["active", tx(`待核销 (${activeCardsCount})`, `Active (${activeCardsCount})`)],
                  ["redeemed", tx(`已核销 (${redeemedCardsCount})`, `Redeemed (${redeemedCardsCount})`)],
                  ["voided", tx("已作废", "Voided")],
                ] as const
              ).map(([st, lbl]) => (
                <button
                  key={st}
                  type="button"
                  onClick={() => setCardStatusFilter(st)}
                  className={`cursor-pointer rounded-full px-3 py-1 text-xs font-semibold transition ${
                    cardStatusFilter === st ? "bg-indigo-600 text-white" : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                  }`}
                >
                  {lbl}
                </button>
              ))}
            </div>
            <div className="relative w-64">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
              <input
                value={cardQuery}
                onChange={(e) => setCardQuery(e.target.value)}
                placeholder={tx("搜索卡密 / 批次名 / 核销人...", "Search code, batch, user...")}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
              />
            </div>
          </div>

          <Card>
            {filteredCards.length === 0 ? (
              <EmptyState title={tx("暂无符合条件的卡密", "No matching redeem cards")} />
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800">
                    <tr>
                      <th className="py-3 font-medium">{tx("卡密编号", "Redeem Code")}</th>
                      <th className="py-3 font-medium">{tx("所属批次 / 卡类型", "Batch / Type")}</th>
                      <th className="py-3 font-medium">{tx("面值与附赠会员等级", "Value & Tier Perk")}</th>
                      <th className="py-3 font-medium">{tx("状态", "Status")}</th>
                      <th className="py-3 font-medium">{tx("核销追踪", "Redemption")}</th>
                      <th className="py-3 text-right font-medium">{tx("操作", "Action")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                    {filteredCards.map((c) => (
                      <tr key={c.code}>
                        <td className="py-3.5">
                          <div className="inline-flex items-center gap-1.5 rounded-lg bg-slate-100 px-2.5 py-1 font-mono font-bold text-indigo-700 dark:bg-slate-800 dark:text-indigo-300">
                            <span>{c.code}</span>
                            <button type="button" onClick={() => copyText(c.code)} className="cursor-pointer opacity-70 hover:opacity-100">
                              {copiedCode === c.code ? <Check className="h-3 w-3 text-emerald-500" /> : <Copy className="h-3 w-3" />}
                            </button>
                          </div>
                        </td>
                        <td className="py-3.5">
                          <div className="font-semibold text-slate-800 dark:text-slate-200">{c.batch_name}</div>
                          <div className="mt-0.5">
                            <Badge tone={c.card_type === "tier_upgrade" ? "violet" : c.card_type === "promo" ? "sky" : "emerald"}>
                              {c.card_type === "tier_upgrade" ? tx("会员升级卡", "Tier Upgrade Card") : c.card_type === "promo" ? tx("拉新体验卡", "Promo Card") : tx("积分充值卡", "Credit Card")}
                            </Badge>
                          </div>
                        </td>
                        <td className="py-3.5">
                          <div className="flex flex-wrap items-center gap-1.5">
                            {c.grant_tier && <TierBadge tier={c.grant_tier} zh={zh} />}
                            {c.permanent_micro > 0 && (
                              <span className="font-mono font-bold text-emerald-600">+{formatMicroCredits(c.permanent_micro, 2)} {tx("永久", "Perm")}</span>
                            )}
                            {c.promo_micro > 0 && (
                              <span className="font-mono font-bold text-sky-600">+{formatMicroCredits(c.promo_micro, 2)} {tx("活动", "Promo")}</span>
                            )}
                          </div>
                        </td>
                        <td className="py-3.5">
                          <Badge dot tone={c.status === "active" ? "emerald" : c.status === "redeemed" ? "indigo" : "rose"}>
                            {c.status === "active" ? tx("待核销", "Active") : c.status === "redeemed" ? tx("已核销", "Redeemed") : tx("已作废", "Voided")}
                          </Badge>
                        </td>
                        <td className="py-3.5 font-mono text-[11px] text-slate-500">
                          {c.redeemed_by_email ? c.redeemed_by_email : tx("未核销", "Unused")}
                        </td>
                        <td className="py-3.5 text-right">
                          {c.status === "active" && (
                            <Button
                              size="sm"
                              variant="danger"
                              onClick={async () => {
                                await apiRequest(apiBase, `/api/v1/admin/redeem-codes/${encodeURIComponent(c.code)}/void`, {
                                  method: "POST",
                                  adminToken,
                                });
                                setToast({ tone: "warning", text: tx(`卡密 ${c.code} 已作废`, `Voided ${c.code}`) });
                                await onRefresh();
                              }}
                            >
                              <Ban className="h-3.5 w-3.5" /> {tx("作废", "Void")}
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
        </div>
      )}

      {/* ================================================================= */}
      {/* 弹窗 1：新建会员账号 */}
      {/* ================================================================= */}
      <Modal
        open={createUserOpen}
        onClose={() => setCreateUserOpen(false)}
        title={tx("新建会员账号并授信", "Create Member Account")}
        subtitle={tx("直接指定会员等级（普通 / VIP / SVIP）与开户初始积分，自动记录账变审计流水", "Set initial tier & starting balance with immutable audit log")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setCreateUserOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                try {
                  await apiRequest(apiBase, "/api/v1/admin/users", {
                    method: "POST",
                    adminToken,
                    body: {
                      email: cuEmail,
                      display_name: cuName,
                      password: cuPass,
                      tier: cuTier,
                      notes: cuNotes,
                      permanent_micro: Math.round(cuPerm * 1_000_000),
                      promo_micro: Math.round(cuPromo * 1_000_000),
                    },
                  });
                  setCreateUserOpen(false);
                  setToast({ tone: "success", text: tx(`会员「${cuEmail}」开户成功！`, `Created account ${cuEmail}!`) });
                  await onRefresh();
                } catch (err) {
                  setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("建户失败", "Create failed") });
                }
              }}
            >
              {tx("确认开户", "Create Member")}
            </Button>
          </>
        }
      >
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <Input label={tx("登录邮箱 *", "Email *")} value={cuEmail} onChange={(e) => setCuEmail(e.target.value)} placeholder="dev@company.com" />
          <Input label={tx("会员昵称", "Display Name")} value={cuName} onChange={(e) => setCuName(e.target.value)} placeholder="张工 / 极客团队" />
          <Input label={tx("初始密码", "Initial Password")} value={cuPass} onChange={(e) => setCuPass(e.target.value)} />
          <Select label={tx("会员等级", "Member Tier")} value={cuTier} onChange={(e) => setCuTier(e.target.value)}>
            <option value="normal">{tx("普通会员（标准原价）", "Standard (Base)")}</option>
            <option value="vip">{tx("VIP 会员（分组专享 8.8~9.2 折）", "VIP Member")}</option>
            <option value="svip">{tx("SVIP 尊享（分组专享 7.8~8.5 折）", "SVIP Supreme")}</option>
          </Select>
          <Input label={tx("初始永久积分", "Initial Permanent Credits")} type="number" value={cuPerm} onChange={(e) => setCuPerm(Number(e.target.value))} />
          <Input label={tx("初始活动积分", "Initial Promo Credits")} type="number" value={cuPromo} onChange={(e) => setCuPromo(Number(e.target.value))} />
          <div className="sm:col-span-2">
            <Input label={tx("运营备注（如客户来源 / 商务对接人）", "Operator Notes")} value={cuNotes} onChange={(e) => setCuNotes(e.target.value)} />
          </div>
        </div>
      </Modal>

      {/* ================================================================= */}
      {/* 弹窗 2：调级 / 冻结 / 编辑用户 */}
      {/* ================================================================= */}
      <Modal
        open={Boolean(editUser)}
        onClose={() => setEditUser(null)}
        size="md"
        title={tx("调整会员等级与账号状态", "Update Member Tier & Status")}
        subtitle={editUser ? `${editUser.account.display_name} (${editUser.account.email})` : ""}
        footer={
          <>
            <Button variant="secondary" onClick={() => setEditUser(null)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                if (!editUser) return;
                await apiRequest(apiBase, `/api/v1/admin/users/${editUser.account.id}`, {
                  method: "PUT",
                  adminToken,
                  body: { display_name: euName, tier: euTier, status: euStatus, notes: euNotes },
                });
                setEditUser(null);
                setToast({ tone: "success", text: tx("会员等级与状态已实时生效！", "Member updated!") });
                await onRefresh();
              }}
            >
              {tx("保存变更", "Save Changes")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Input label={tx("会员昵称", "Display Name")} value={euName} onChange={(e) => setEuName(e.target.value)} />
          <Select label={tx("会员等级（切换后即时享受对应分组优惠）", "Member Tier")} value={euTier} onChange={(e) => setEuTier(e.target.value)}>
            {memberTiers.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name} ({formatDiscountZH(t.base_discount, zh)})
              </option>
            ))}
          </Select>
          <Select label={tx("账号状态", "Account Status")} value={euStatus} onChange={(e) => setEuStatus(e.target.value)}>
            <option value="active">{tx("正常使用 (active)", "Active")}</option>
            <option value="suspended">{tx("冻结封禁 (suspended)", "Suspended")}</option>
          </Select>
          <Input label={tx("运营备注", "Operator Notes")} value={euNotes} onChange={(e) => setEuNotes(e.target.value)} />
        </div>
      </Modal>

      {/* ================================================================= */}
      {/* 弹窗 3：钱包人工调账（加款 / 扣减 + 审计备注） */}
      {/* ================================================================= */}
      <Modal
        open={adjOpen}
        onClose={() => setAdjOpen(false)}
        size="md"
        title={tx("钱包人工调账（留痕审计）", "Audited Manual Wallet Adjustment")}
        subtitle={tx("支持正向加款或负向冲正扣减，每笔操作永久写入资金账变流水", "Credits or debits balance with immutable audit reason")}
        footer={
          <>
            <Button variant="secondary" onClick={() => setAdjOpen(false)}>{tx("取消", "Cancel")}</Button>
            <Button
              variant={adjDirection === "debit" ? "danger" : "primary"}
              onClick={async () => {
                const target = users.find((u) => u.account.id === adjUserId);
                if (!target) return;
                const sign = adjDirection === "debit" ? -1 : 1;
                const micro = Math.round(Math.abs(adjAmount) * 1_000_000) * sign;
                try {
                  await apiRequest(apiBase, "/api/v1/admin/wallets/adjust", {
                    method: "POST",
                    adminToken,
                    body: {
                      account_id: target.account.id,
                      workspace_id: target.workspace_id,
                      user_email: target.account.email,
                      permanent_micro: adjBucket === "permanent" ? micro : 0,
                      promo_micro: adjBucket === "promo" ? micro : 0,
                      reason: adjReason,
                    },
                  });
                  setAdjOpen(false);
                  setToast({ tone: "success", text: tx(`已为 ${target.account.email} 完成调账并记入审计流水！`, `Adjusted wallet for ${target.account.email}!`) });
                  await onRefresh();
                } catch (err) {
                  setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("调账失败", "Adjustment failed") });
                }
              }}
            >
              {adjDirection === "debit" ? tx("确认扣减冲正", "Apply Debit") : tx("确认入账加款", "Apply Credit")}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <Select label={tx("选择目标会员", "Target Member")} value={adjUserId} onChange={(e) => setAdjUserId(e.target.value)}>
            {users.map((u) => (
              <option key={u.account.id} value={u.account.id}>
                {u.account.display_name} ({u.account.email}) · {formatMicroCredits(u.wallet?.permanent_micro, 2)}
              </option>
            ))}
          </Select>
          <div className="grid grid-cols-2 gap-3">
            <Select label={tx("调账方向", "Direction")} value={adjDirection} onChange={(e) => setAdjDirection(e.target.value as "credit" | "debit")}>
              <option value="credit">{tx("正向加款 (+)", "Credit (+)")}</option>
              <option value="debit">{tx("负向扣减 / 冲正 (-)", "Debit (-)")}</option>
            </Select>
            <Select label={tx("目标资金桶", "Wallet Bucket")} value={adjBucket} onChange={(e) => setAdjBucket(e.target.value as "permanent" | "promo")}>
              <option value="permanent">{tx("永久积分池（全池通花）", "Permanent Credits")}</option>
              <option value="promo">{tx("活动赠送池（限平台自营）", "Promo Credits")}</option>
            </Select>
          </div>
          <Input label={tx("变动积分数量", "Credits Amount")} type="number" min={1} value={adjAmount} onChange={(e) => setAdjAmount(Number(e.target.value))} />
          <Input label={tx("调账原因 / 财务单号（必填审计留痕）", "Audit Reason / Reference")} value={adjReason} onChange={(e) => setAdjReason(e.target.value)} />
        </div>
      </Modal>

      {/* ================================================================= */}
      {/* 弹窗 4：配置会员等级权益与分组差异化折率 */}
      {/* ================================================================= */}
      <Modal
        open={Boolean(editTier && etDraft)}
        onClose={() => { setEditTier(null); setEtDraft(null); }}
        size="xl"
        title={etDraft ? tx(`配置「${etDraft.name}」权益与分组差异化优惠`, `Configure ${etDraft.name} Privileges & Group Discounts`) : ""}
        subtitle={tx("每个路由分组均可独立设置折扣系数（例如 0.85 = 8.5 折），修改后全站实时生效", "Set per-group multipliers (e.g. 0.85 = 15% off) with live Margin Guard warning")}
        footer={
          <>
            <Button variant="secondary" onClick={() => { setEditTier(null); setEtDraft(null); }}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                if (!etDraft) return;
                try {
                  await apiRequest(apiBase, `/api/v1/admin/member-tiers/${etDraft.id}`, {
                    method: "PUT",
                    adminToken,
                    body: etDraft,
                  });
                  setEditTier(null);
                  setEtDraft(null);
                  setToast({ tone: "success", text: tx(`「${etDraft.name}」分组优惠与配额已保存并生效！`, `Saved ${etDraft.name} tier config!`) });
                  await onRefresh();
                } catch (err) {
                  setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("保存失败", "Save failed") });
                }
              }}
            >
              {tx("保存等级策略", "Save Tier Policy")}
            </Button>
          </>
        }
      >
        {etDraft && (
          <div className="space-y-5">
            <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
              <Input label={tx("等级中文名", "Tier Name")} value={etDraft.name} onChange={(e) => setEtDraft({ ...etDraft, name: e.target.value })} />
              <Input label={tx("升级门槛 (¥)", "Upgrade Threshold (¥)")} type="number" value={etDraft.min_spend_credits} onChange={(e) => setEtDraft({ ...etDraft, min_spend_credits: Number(e.target.value) })} />
              <Input label={tx("全局基准系数 (0.50~1.00)", "Base Multiplier")} type="number" step="0.01" min={0.5} max={1} value={etDraft.base_discount} onChange={(e) => setEtDraft({ ...etDraft, base_discount: Number(e.target.value) })} />
            </div>

            {/* 分组差异化优惠配置 */}
            <div className="space-y-3 rounded-2xl border border-indigo-200/80 bg-indigo-50/40 p-4 dark:border-indigo-900 dark:bg-indigo-950/25">
              <div className="flex items-center justify-between text-xs font-semibold text-indigo-900 dark:text-indigo-200">
                <span>{tx("路由分组差异化折率（拖动或输入 0.50 ~ 1.00）", "Per-Group Discount Multipliers")}</span>
                <span className="font-mono text-[11px]">{tx("0.85 = 8.5 折 · 1.00 = 原价", "0.85 = 15% OFF")}</span>
              </div>
              {(
                [
                  ["official", tx("官稳高可用主力组 (official)", "Official Direct Pool")],
                  ["economy", tx("峰谷性价比经济组 (economy)", "Economy Peak/Valley Pool")],
                  ["community", tx("社区共享节点池 (community)", "Community Shared Pool")],
                ] as const
              ).map(([gk, glbl]) => {
                const val = etDraft.group_discounts?.[gk] ?? etDraft.base_discount;
                return (
                  <div key={gk} className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-white px-3.5 py-2.5 text-xs dark:bg-slate-900">
                    <span className="min-w-[200px] font-medium text-slate-800 dark:text-slate-200">{glbl}</span>
                    <input
                      type="range"
                      min={0.6}
                      max={1.0}
                      step={0.01}
                      value={val}
                      onChange={(e) =>
                        setEtDraft({
                          ...etDraft,
                          group_discounts: { ...etDraft.group_discounts, [gk]: Number(e.target.value) },
                        })
                      }
                      className="w-40 cursor-pointer accent-indigo-600"
                    />
                    <Badge tone={val < 0.72 ? "rose" : val < 0.99 ? "emerald" : "neutral"}>
                      {formatDiscountZH(val, zh)}
                    </Badge>
                  </div>
                );
              })}
              {Object.values(etDraft.group_discounts || {}).some((v) => v < 0.72) && (
                <AlertBanner tone="warning">
                  {tx("Margin Guard 提醒：部分分组折率低于 7.2 折，请核对上游采购底价以防毛利倒挂！", "Margin Guard Warning: Discount below 28% off may squeeze upstream margin.")}
                </AlertBanner>
              )}
            </div>

            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              <Input label="RPM 上限" type="number" value={etDraft.rpm_limit} onChange={(e) => setEtDraft({ ...etDraft, rpm_limit: Number(e.target.value) })} />
              <Input label={tx("并发流上限", "Concurrency")} type="number" value={etDraft.max_concurrency} onChange={(e) => setEtDraft({ ...etDraft, max_concurrency: Number(e.target.value) })} />
              <Input label={tx("密钥数量上限", "Max API Keys")} type="number" value={etDraft.max_api_keys} onChange={(e) => setEtDraft({ ...etDraft, max_api_keys: Number(e.target.value) })} />
              <Input
                label={tx("换积分加成 (%)", "Swap Bonus (%)")}
                type="number"
                value={Math.round(etDraft.swap_bonus_bps / 100)}
                onChange={(e) => setEtDraft({ ...etDraft, swap_bonus_bps: Number(e.target.value) * 100 })}
              />
            </div>
          </div>
        )}
      </Modal>

      {/* ================================================================= */}
      {/* 弹窗 5：批量发行卡密 / 会员升级卡 + 一键导出 CSV */}
      {/* ================================================================= */}
      <Modal
        open={batchModalOpen}
        onClose={() => setBatchModalOpen(false)}
        size="lg"
        title={tx("批量发行充值卡 / VIP·SVIP 会员升级卡", "Generate Redeem / Tier Upgrade Card Batch")}
        subtitle={tx("支持单张定制码或单批最多 100 张随机卡密，支持核销后自动升级会员等级并入账积分", "Generate 1–100 cards with optional auto VIP/SVIP tier upgrade on redemption")}
        footer={
          generatedBatch.length > 0 ? (
            <>
              <Button variant="secondary" onClick={() => exportCardsCSV(generatedBatch)}>
                <Download className="h-3.5 w-3.5" /> {tx("导出 CSV", "Export CSV")}
              </Button>
              <Button onClick={() => copyText(generatedBatch.map((c) => c.code).join("\n"), tx(`已复制全部 ${generatedBatch.length} 张卡密！`, `Copied all ${generatedBatch.length} codes!`))}>
                <Copy className="h-3.5 w-3.5" /> {tx("一键复制全部卡密", "Copy All Codes")}
              </Button>
              <Button variant="ghost" onClick={() => setBatchModalOpen(false)}>{tx("完成", "Done")}</Button>
            </>
          ) : (
            <>
              <Button variant="secondary" onClick={() => setBatchModalOpen(false)}>{tx("取消", "Cancel")}</Button>
              <Button
                onClick={async () => {
                  try {
                    const res = await apiRequest<{ cards: RedeemCard[] }>(apiBase, "/api/v1/admin/redeem-codes/batch", {
                      method: "POST",
                      adminToken,
                      body: {
                        batch_name: bName,
                        prefix: bPrefix,
                        custom_code: bCount === 1 ? bCustomCode : "",
                        count: bCount,
                        card_type: bCardType,
                        grant_tier: bCardType === "tier_upgrade" ? bGrantTier : "",
                        permanent_micro: bCardType === "promo" ? 0 : Math.round(bPermCredits * 1_000_000),
                        promo_micro: bCardType === "promo" ? Math.round(bPromoCredits * 1_000_000) : 0,
                        expires_in_days: bExpiresDays,
                      },
                    });
                    setGeneratedBatch(res.cards || []);
                    setToast({ tone: "success", text: tx(`成功发行 ${res.cards?.length || 0} 张卡密！`, `Generated ${res.cards?.length || 0} cards!`) });
                    await onRefresh();
                  } catch (err) {
                    setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("发行失败", "Generation failed") });
                  }
                }}
              >
                {tx("立即批量发行", "Generate Batch")}
              </Button>
            </>
          )
        }
      >
        {generatedBatch.length > 0 ? (
          <div className="space-y-3">
            <AlertBanner tone="success">
              {tx(`批次「${bName}」已成功生成 ${generatedBatch.length} 张卡密，请及时复制或导出分发：`, `Generated ${generatedBatch.length} cards in batch "${bName}":`)}
            </AlertBanner>
            <div className="max-h-64 space-y-1.5 overflow-y-auto rounded-xl border border-slate-200 bg-slate-950 p-3.5 font-mono text-xs text-emerald-300 dark:border-slate-800">
              {generatedBatch.map((c) => (
                <div key={c.code} className="flex items-center justify-between">
                  <span>{c.code}</span>
                  <span className="text-[11px] text-slate-400">
                    {c.grant_tier ? `[${c.grant_tier.toUpperCase()}] ` : ""}
                    {c.permanent_micro > 0 ? `+${formatMicroCredits(c.permanent_micro, 0)} 永久` : `+${formatMicroCredits(c.promo_micro, 0)} 活动`}
                  </span>
                </div>
              ))}
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <Input label={tx("批次活动名称", "Batch Name")} value={bName} onChange={(e) => setBName(e.target.value)} />
            <Select label={tx("卡密类型", "Card Type")} value={bCardType} onChange={(e) => setBCardType(e.target.value as any)}>
              <option value="credits">{tx("永久积分充值卡 (credits)", "Permanent Credit Card")}</option>
              <option value="tier_upgrade">{tx("会员等级升级卡 (VIP / SVIP + 赠积分)", "VIP / SVIP Upgrade Card")}</option>
              <option value="promo">{tx("拉新体验活动卡 (promo · 防套利)", "Promo Trial Card")}</option>
            </Select>
            <Input label={tx("卡密前缀", "Code Prefix")} value={bPrefix} onChange={(e) => setBPrefix(e.target.value)} />
            <Input label={tx("生成数量 (1 ~ 100)", "Quantity (1-100)")} type="number" min={1} max={100} value={bCount} onChange={(e) => setBCount(Math.max(1, Math.min(100, Number(e.target.value))))} />
            {bCount === 1 && (
              <div className="sm:col-span-2">
                <Input label={tx("自定义卡密号（可选，留空自动随机生成）", "Custom Code (Optional)")} value={bCustomCode} onChange={(e) => setBCustomCode(e.target.value)} placeholder="OWLAY-SVIP-8888" />
              </div>
            )}
            {bCardType === "tier_upgrade" && (
              <Select label={tx("核销后自动升级至等级", "Grant Tier on Redeem")} value={bGrantTier} onChange={(e) => setBGrantTier(e.target.value as any)}>
                <option value="vip">{tx("升级为 VIP 会员", "Upgrade to VIP")}</option>
                <option value="svip">{tx("升级为 SVIP 尊享", "Upgrade to SVIP")}</option>
              </Select>
            )}
            {bCardType !== "promo" ? (
              <Input label={tx("面值永久积分", "Permanent Credits")} type="number" min={0} value={bPermCredits} onChange={(e) => setBPermCredits(Number(e.target.value))} />
            ) : (
              <Input label={tx("面值活动积分", "Promo Credits")} type="number" min={1} value={bPromoCredits} onChange={(e) => setBPromoCredits(Number(e.target.value))} />
            )}
            <Input label={tx("有效天数（0 表示永久有效）", "Valid Days (0 = Never)")} type="number" min={0} value={bExpiresDays} onChange={(e) => setBExpiresDays(Number(e.target.value))} />
          </div>
        )}
      </Modal>

      {/* ================================================================= */}
      {/* 右侧滑出抽屉：用户 360° 档案详情 */}
      {/* ================================================================= */}
      <Drawer
        open={Boolean(drawerData) || drawerLoading}
        onClose={() => setDrawerData(null)}
        title={drawerData ? `${drawerData.account.display_name} · ${tx("360° 会员档案", "Member 360° Profile")}` : tx("正在加载会员档案...", "Loading...")}
        subtitle={drawerData?.account?.email}
      >
        {drawerData && (
          <div className="space-y-5 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl bg-slate-50 p-4 dark:bg-slate-950">
              <div className="space-y-1">
                <div className="flex items-center gap-2">
                  <TierBadge tier={drawerData.account.tier || "normal"} zh={zh} />
                  <Badge dot tone={drawerData.account.status === "suspended" ? "rose" : "emerald"}>
                    {drawerData.account.status === "suspended" ? tx("已冻结", "Suspended") : tx("正常", "Active")}
                  </Badge>
                </div>
                <div className="font-mono text-[11px] text-slate-500">ID: {drawerData.account.id}</div>
              </div>
              <div className="flex gap-1.5">
                <Button size="sm" variant="secondary" onClick={() => { setDrawerData(null); openEditUserModal(drawerData); }}>
                  {tx("调级 / 状态", "Edit Tier")}
                </Button>
                <Button size="sm" onClick={() => { setDrawerData(null); openAdjustModal(drawerData.account.id); }}>
                  {tx("调账", "Adjust")}
                </Button>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-2.5 text-center">
              <div className="rounded-xl border border-slate-200 p-3 dark:border-slate-800">
                <div className="text-[11px] text-slate-500">{tx("永久积分", "Permanent")}</div>
                <div className="mt-1 font-mono text-sm font-bold text-emerald-600">{formatMicroCredits(drawerData.wallet?.permanent_micro, 2)}</div>
              </div>
              <div className="rounded-xl border border-slate-200 p-3 dark:border-slate-800">
                <div className="text-[11px] text-slate-500">{tx("活动积分", "Promo")}</div>
                <div className="mt-1 font-mono text-sm font-bold text-sky-600">{formatMicroCredits(drawerData.wallet?.promo_micro, 2)}</div>
              </div>
              <div className="rounded-xl border border-slate-200 p-3 dark:border-slate-800">
                <div className="text-[11px] text-slate-500">{tx("共享收益", "Earnings")}</div>
                <div className="mt-1 font-mono text-sm font-bold text-violet-600">{formatMicroCredits((drawerData.wallet?.pending_earnings_micro || 0) + (drawerData.wallet?.available_earnings_micro || 0), 2)}</div>
              </div>
            </div>

            {/* 专享分组折率 */}
            {drawerData.tier_config && (
              <div className="rounded-xl border border-indigo-200/70 bg-indigo-50/40 p-3.5 dark:border-indigo-900 dark:bg-indigo-950/20">
                <div className="mb-2 font-semibold text-indigo-900 dark:text-indigo-200">{tx("当前生效分组专享优惠", "Active Group Discounts")}</div>
                <div className="flex flex-wrap gap-1.5">
                  <Badge tone="indigo">{tx("官稳池", "Official")}: {formatDiscountZH(drawerData.tier_config.group_discounts?.official ?? 1, zh)}</Badge>
                  <Badge tone="sky">{tx("经济池", "Economy")}: {formatDiscountZH(drawerData.tier_config.group_discounts?.economy ?? 1, zh)}</Badge>
                  <Badge tone="violet">{tx("共享池", "Shared")}: {formatDiscountZH(drawerData.tier_config.group_discounts?.community ?? 1, zh)}</Badge>
                </div>
              </div>
            )}

            {/* API 密钥列表 */}
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 font-semibold text-slate-800 dark:text-slate-200">
                <KeyRound className="h-3.5 w-3.5 text-indigo-500" /> {tx(`API 密钥 (${(drawerData.keys || []).length})`, `API Keys (${(drawerData.keys || []).length})`)}
              </div>
              {(drawerData.keys || []).length === 0 ? (
                <div className="rounded-xl border border-dashed border-slate-200 p-3 text-slate-400 dark:border-slate-800">{tx("暂未签发 API 密钥", "No API keys")}</div>
              ) : (
                (drawerData.keys || []).map((k: any) => (
                  <div key={k.id} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-2 dark:border-slate-800">
                    <div>
                      <div className="font-semibold">{k.name}</div>
                      <div className="font-mono text-[11px] text-slate-400">{k.key_prefix} · {k.tier}</div>
                    </div>
                    {k.revoked ? (
                      <Badge tone="rose">{tx("已吊销", "Revoked")}</Badge>
                    ) : (
                      <Button
                        size="sm"
                        variant="danger"
                        onClick={async () => {
                          await apiRequest(apiBase, `/api/v1/admin/users/${drawerData.account.id}/keys/${k.id}`, { method: "DELETE", adminToken });
                          setToast({ tone: "warning", text: tx("已强制吊销该用户密钥", "Revoked key") });
                          await openUserDrawer(drawerData.account.id);
                          await onRefresh();
                        }}
                      >
                        {tx("吊销", "Revoke")}
                      </Button>
                    )}
                  </div>
                ))
              )}
            </div>

            {/* 专属账变流水 */}
            <div className="space-y-2">
              <div className="font-semibold text-slate-800 dark:text-slate-200">{tx(`最近资金账变 (${(drawerData.transactions || []).length})`, `Recent Wallet Ledger (${(drawerData.transactions || []).length})`)}</div>
              {(drawerData.transactions || []).length === 0 ? (
                <div className="rounded-xl border border-dashed border-slate-200 p-3 text-slate-400 dark:border-slate-800">{tx("暂无账变记录", "No transactions")}</div>
              ) : (
                (drawerData.transactions || []).slice(0, 10).map((t: WalletTransaction) => (
                  <div key={t.id} className="flex items-center justify-between rounded-xl bg-slate-50 px-3 py-2 dark:bg-slate-950">
                    <div>
                      <div className="font-medium text-slate-800 dark:text-slate-200">{t.reason}</div>
                      <div className="font-mono text-[10px] text-slate-400">{t.id} · {t.bucket}</div>
                    </div>
                    <span className={`font-mono font-bold ${t.delta_micro >= 0 ? "text-emerald-600" : "text-rose-600"}`}>
                      {t.delta_micro >= 0 ? "+" : ""}{formatMicroCredits(t.delta_micro, 2)}
                    </span>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </Drawer>
    </div>
  );
}
