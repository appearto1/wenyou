import React, { useMemo, useState } from "react";
import {
  CheckSquare,
  Download,
  ExternalLink,
  Flame,
  Globe,
  Heart,
  Layers,
  PackagePlus,
  Puzzle,
  RefreshCw,
  Search,
  ShieldCheck,
  Sparkles,
  Square,
  Trophy,
  Users,
} from "lucide-react";
import { apiRequest, type PluginManifest } from "@mtsec/api-client";
import { useI18n } from "@mtsec/i18n";
import { SchemaForm, type JSONSchemaObject } from "@mtsec/schema-form";
import { Badge, Button, Card, EmptyState, Modal, Select } from "@mtsec/ui";
import type { MarketplaceItem, MarketplaceStats, ToastSetter } from "../types";

const PAGE_SIZE = 24;

function formatCompactUsers(n?: number): string {
  const v = Number(n || 0);
  if (v >= 10000) return `${Math.round(v / 1000)}k`;
  if (v >= 1000) return `${(v / 1000).toFixed(1)}k`;
  return String(v);
}

/** 真实 Magpie 插件图标组件：优先展示官方/社区真实图标或 LobeHub SVG，加载失败时自动多级降级为精致彩色首字母徽章 */
export function PluginIcon({
  name,
  icon,
  iconSlug,
  category,
  size = 38,
}: {
  name: string;
  icon?: string;
  iconSlug?: string;
  category?: string;
  size?: number;
}) {
  const candidates = useMemo(() => {
    const list: string[] = [];
    const normIcon = icon && /\/zcode(-color)?\.svg$/i.test(icon)
      ? "https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/zhipu-color.svg"
      : icon;
    const normSlug = iconSlug && iconSlug.toLowerCase() === "zcode" ? "zhipu-color" : iconSlug;
    if (normIcon) list.push(normIcon);
    if (normSlug) {
      if (normSlug.endsWith("-color")) {
        list.push(`https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/${normSlug}.svg`);
        list.push(`https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/${normSlug.replace(/-color$/, "")}.svg`);
      } else {
        list.push(`https://cdn.jsdelivr.net/npm/@lobehub/icons-static-svg@latest/icons/${normSlug}-color.svg`);
      }
      list.push(`https://usemagpie.ai/api/icon/${encodeURIComponent(normSlug)}`);
    }
    return [...new Set(list)];
  }, [icon, iconSlug]);

  const [idx, setIdx] = useState(0);
  const src = candidates[idx];

  const fallbackBg =
    {
      official_vendor: "from-indigo-500 to-blue-600",
      provider: "from-emerald-500 to-teal-600",
      middleware: "from-violet-500 to-purple-600",
      agent: "from-sky-500 to-cyan-600",
      tools: "from-amber-500 to-orange-600",
      page: "from-pink-500 to-rose-600",
      privacy: "from-rose-500 to-red-600",
    }[category || ""] || "from-slate-600 to-slate-700";

  const initials = (name || "P").trim().slice(0, 2).toUpperCase();

  if (src) {
    return (
      <div
        className="flex shrink-0 items-center justify-center overflow-hidden rounded-xl border border-slate-200/90 bg-white p-1.5 shadow-2xs dark:border-slate-700 dark:bg-slate-800"
        style={{ width: size, height: size }}
      >
        <img
          src={src}
          alt={name}
          loading="lazy"
          referrerPolicy="no-referrer"
          className="h-full w-full object-contain"
          onError={() => setIdx((n) => n + 1)}
        />
      </div>
    );
  }

  return (
    <div
      className={`flex shrink-0 items-center justify-center rounded-xl bg-gradient-to-br ${fallbackBg} text-xs font-bold tracking-tight text-white shadow-xs`}
      style={{ width: size, height: size }}
    >
      {initials}
    </div>
  );
}

export function MarketplaceView({
  apiBase,
  adminToken,
  items,
  stats,
  cloudPlugins,
  pubKey,
  syncing,
  onSyncLive,
  onRefresh,
  onUseAsChannel,
  onMountMiddleware,
  setToast,
}: {
  apiBase: string;
  adminToken: string;
  items: MarketplaceItem[];
  stats: MarketplaceStats | null;
  cloudPlugins: PluginManifest[];
  pubKey: string;
  syncing: boolean;
  onSyncLive: () => Promise<void>;
  onRefresh: () => Promise<void>;
  onUseAsChannel: (it: MarketplaceItem) => void;
  onMountMiddleware: (it: MarketplaceItem) => Promise<void>;
  setToast: ToastSetter;
}) {
  const { locale, tx } = useI18n();
  const [subTab, setSubTab] = useState<"market" | "owned">("market");
  const [cat, setCat] = useState("all");
  const [sortBy, setSortBy] = useState<"hot" | "likes" | "name">("hot");
  const [search, setSearch] = useState("");
  const [onlyCommunity, setOnlyCommunity] = useState(false);
  const [onlyNotImported, setOnlyNotImported] = useState(false);
  const [page, setPage] = useState(1);

  const [selectedIDs, setSelectedIDs] = useState<string[]>([]);
  const [importModalItem, setImportModalItem] = useState<MarketplaceItem | null>(null);
  const [importScope, setImportScope] = useState("universal");
  const [importSharable, setImportSharable] = useState(true);
  const [previewPlugin, setPreviewPlugin] = useState<PluginManifest | null>(null);
  const [batchLoading, setBatchLoading] = useState(false);
  const [customSpec, setCustomSpec] = useState("");
  const [customLoading, setCustomLoading] = useState(false);

  const byCat = stats?.by_category || {};
  const tabs = [
    { id: "all", label: tx("全部", "All"), count: stats?.total ?? items.length },
    { id: "official_vendor", label: tx("官方厂商预设", "Built-in Vendors"), count: byCat.official_vendor || 0 },
    { id: "provider", label: tx("社区供应商", "Community Providers"), count: byCat.provider || 0 },
    { id: "middleware", label: tx("网关中间件", "Middleware"), count: byCat.middleware || 0 },
    { id: "agent", label: tx("Agent 适配", "Agents"), count: byCat.agent || 0 },
    { id: "tools", label: tx("MCP 工具", "MCP Tools"), count: byCat.tools || 0 },
    { id: "page", label: tx("扩展面板", "Pages"), count: byCat.page || 0 },
    { id: "privacy", label: tx("隐私插件", "Privacy"), count: byCat.privacy || 0 },
  ];

  // 官方同款双排行榜（用的人最多 TOP 5 / 最受好评 TOP 5）
  const topUsed = useMemo(
    () =>
      [...items]
        .filter((x) => (x.users_count || 0) > 0)
        .sort((a, b) => (b.users_count || 0) - (a.users_count || 0))
        .slice(0, 5),
    [items]
  );

  const topLiked = useMemo(
    () =>
      [...items]
        .filter((x) => (x.likes_count || 0) > 0)
        .sort((a, b) => (b.likes_count || 0) - (a.likes_count || 0) || (b.users_count || 0) - (a.users_count || 0))
        .slice(0, 5),
    [items]
  );

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    const list = items.filter((it) => {
      if (cat !== "all" && it.category !== cat) return false;
      if (onlyCommunity && !it.community) return false;
      if (onlyNotImported && it.imported_to_cloud) return false;
      if (q) {
        return (
          it.name.toLowerCase().includes(q) ||
          it.id.toLowerCase().includes(q) ||
          (it.package || "").toLowerCase().includes(q) ||
          (it.description_zh || "").toLowerCase().includes(q) ||
          (it.description || "").toLowerCase().includes(q)
        );
      }
      return true;
    });
    return [...list].sort((a, b) => {
      if (sortBy === "likes") {
        if ((b.likes_count || 0) !== (a.likes_count || 0)) return (b.likes_count || 0) - (a.likes_count || 0);
        return (b.users_count || 0) - (a.users_count || 0);
      }
      if (sortBy === "name") return a.name.localeCompare(b.name);
      if ((b.users_count || 0) !== (a.users_count || 0)) return (b.users_count || 0) - (a.users_count || 0);
      return (b.likes_count || 0) - (a.likes_count || 0);
    });
  }, [items, cat, onlyCommunity, onlyNotImported, search, sortBy]);

  const totalPages = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
  const safePage = Math.min(page, totalPages);
  const pageItems = filtered.slice((safePage - 1) * PAGE_SIZE, safePage * PAGE_SIZE);

  const toggleSelect = (id: string) => {
    setSelectedIDs((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  async function handleBatchImport() {
    if (selectedIDs.length === 0) return;
    setBatchLoading(true);
    try {
      const res = await apiRequest<{ count: number }>(apiBase, "/api/v1/admin/marketplace/import-batch", {
        method: "POST",
        adminToken,
        body: { item_ids: selectedIDs, target_scope: "universal", sharable: true },
      });
      setToast({
        tone: "success",
        text: tx(`已批量 Ed25519 签名导入 ${res.count} 个插件至云端自有库！`, `Batch signed & imported ${res.count} plugins!`),
      });
      setSelectedIDs([]);
      await onRefresh();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("批量导入失败", "Batch import failed") });
    } finally {
      setBatchLoading(false);
    }
  }

  async function handleCustomImport(e: React.FormEvent) {
    e.preventDefault();
    if (!customSpec.trim()) return;
    setCustomLoading(true);
    try {
      await apiRequest(apiBase, "/api/v1/admin/marketplace/custom-import", {
        method: "POST",
        adminToken,
        body: { spec: customSpec.trim(), target_scope: "universal", sharable: true },
      });
      setToast({ tone: "success", text: tx(`已审核并 Ed25519 签名导入自定义插件「${customSpec.trim()}」！`, `Imported ${customSpec.trim()}!`) });
      setCustomSpec("");
      await onRefresh();
    } catch (err) {
      setToast({ tone: "danger", text: err instanceof Error ? err.message : tx("自定义导入失败", "Custom import failed") });
    } finally {
      setCustomLoading(false);
    }
  }

  const catBadgeTone = (c: string): "indigo" | "emerald" | "violet" | "sky" | "amber" | "neutral" => {
    if (c === "official_vendor") return "indigo";
    if (c === "provider") return "emerald";
    if (c === "middleware" || c === "privacy") return "violet";
    if (c === "agent") return "sky";
    if (c === "tools") return "amber";
    return "neutral";
  };

  const catLabel = (c: string) =>
    ({
      official_vendor: tx("官方厂商", "Built-in"),
      provider: tx("社区订阅", "Provider"),
      middleware: tx("中间件", "Middleware"),
      agent: tx("Agent", "Agent"),
      tools: tx("MCP 工具", "Tools"),
      page: tx("扩展面板", "Page"),
      privacy: tx("隐私安全", "Privacy"),
    }[c] || c);

  const openImportModal = (it: MarketplaceItem) => {
    setImportModalItem(it);
    setImportScope(it.target_scope || "universal");
    setImportSharable(it.sharable);
  };

  return (
    <div className="space-y-5">
      {/* 顶部模式切换 + 实时同步按钮 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 rounded-2xl border border-slate-200 bg-white p-1 dark:border-slate-800 dark:bg-slate-900">
          <button
            type="button"
            onClick={() => setSubTab("market")}
            className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              subTab === "market" ? "bg-indigo-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            }`}
          >
            <Globe className="h-3.5 w-3.5" />
            {tx(`Magpie 发现市场与排行榜 (${stats?.total ?? items.length})`, `Magpie Discover & Rankings (${stats?.total ?? items.length})`)}
          </button>
          <button
            type="button"
            onClick={() => setSubTab("owned")}
            className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              subTab === "owned" ? "bg-indigo-600 text-white" : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            }`}
          >
            <ShieldCheck className="h-3.5 w-3.5" />
            {tx(`我的云端签名库 (${cloudPlugins.length})`, `My Signed Registry (${cloudPlugins.length})`)}
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {subTab === "market" && selectedIDs.length > 0 && (
            <Button size="sm" onClick={() => void handleBatchImport()} disabled={batchLoading}>
              <Download className="h-3.5 w-3.5" />
              {tx(`批量签名导入 (${selectedIDs.length})`, `Batch Sign & Import (${selectedIDs.length})`)}
            </Button>
          )}
          <Button size="sm" variant="secondary" onClick={() => void onSyncLive()} disabled={syncing}>
            <RefreshCw className={`h-3.5 w-3.5 ${syncing ? "animate-spin" : ""}`} />
            {syncing ? tx("同步插件与榜单中...", "Syncing...") : tx("实时同步社区插件与热度榜", "Live Sync Registry & Rankings")}
          </Button>
        </div>
      </div>

      {subTab === "market" ? (
        <>
          {/* === 官方同款双排行榜：用的人最多 TOP 5 + 最受好评 TOP 5 === */}
          {!search.trim() && topUsed.length > 0 && (
            <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
              {/* 左栏：用的人最多 TOP 5 */}
              <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900">
                <div className="mb-3.5 flex items-center justify-between">
                  <div className="flex items-center gap-1.5 text-sm font-bold text-slate-900 dark:text-white">
                    <Flame className="h-4 w-4 text-orange-500" />
                    <span>{tx("用的人最多", "Most Used")}</span>
                  </div>
                  <span className="text-[11px] text-slate-400">{tx("magpie 上周实况", "Weekly Active")}</span>
                </div>
                <div className="space-y-2.5">
                  {topUsed.map((it, idx) => (
                    <div key={it.id} className="flex items-center justify-between gap-2 rounded-xl px-2 py-1.5 transition hover:bg-slate-50 dark:hover:bg-slate-800/60">
                      <div className="flex min-w-0 items-center gap-2.5">
                        <span
                          className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-md font-mono text-[11px] font-bold ${
                            idx === 0
                              ? "bg-amber-100 text-amber-700 dark:bg-amber-900/50 dark:text-amber-300"
                              : idx === 1
                                ? "bg-slate-200 text-slate-700 dark:bg-slate-700 dark:text-slate-200"
                                : idx === 2
                                  ? "bg-orange-100 text-orange-700 dark:bg-orange-950 dark:text-orange-300"
                                  : "text-slate-400"
                          }`}
                        >
                          {idx + 1}
                        </span>
                        <PluginIcon name={it.name} icon={it.icon} iconSlug={it.icon_slug} category={it.category} size={32} />
                        <div className="min-w-0">
                          <div className="truncate text-xs font-semibold text-slate-900 dark:text-white">{it.name}</div>
                          <div className="text-[11px] text-slate-500">
                            {catLabel(it.category)} · <span className="font-mono font-semibold text-indigo-600 dark:text-indigo-400">{formatCompactUsers(it.users_count)}</span> {tx("人在用", "users")}
                          </div>
                        </div>
                      </div>
                      <Button size="sm" variant={it.imported_to_cloud ? "ghost" : "secondary"} onClick={() => openImportModal(it)}>
                        {it.imported_to_cloud ? tx("已签名", "Signed") : tx("导入", "Import")}
                      </Button>
                    </div>
                  ))}
                </div>
              </div>

              {/* 右栏：最受好评 TOP 5 */}
              <div className="rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900">
                <div className="mb-3.5 flex items-center justify-between">
                  <div className="flex items-center gap-1.5 text-sm font-bold text-slate-900 dark:text-white">
                    <Trophy className="h-4 w-4 text-rose-500" />
                    <span>{tx("最受好评", "Top Rated")}</span>
                  </div>
                  <span className="text-[11px] text-slate-400">{tx("magpie 用户点赞", "Community Likes")}</span>
                </div>
                <div className="space-y-2.5">
                  {topLiked.map((it, idx) => (
                    <div key={it.id} className="flex items-center justify-between gap-2 rounded-xl px-2 py-1.5 transition hover:bg-slate-50 dark:hover:bg-slate-800/60">
                      <div className="flex min-w-0 items-center gap-2.5">
                        <span
                          className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-md font-mono text-[11px] font-bold ${
                            idx === 0
                              ? "bg-rose-100 text-rose-700 dark:bg-rose-900/50 dark:text-rose-300"
                              : idx === 1
                                ? "bg-violet-100 text-violet-700 dark:bg-violet-900/50 dark:text-violet-300"
                                : "text-slate-400"
                          }`}
                        >
                          {idx + 1}
                        </span>
                        <PluginIcon name={it.name} icon={it.icon} iconSlug={it.icon_slug} category={it.category} size={32} />
                        <div className="min-w-0">
                          <div className="truncate text-xs font-semibold text-slate-900 dark:text-white">{it.name}</div>
                          <div className="flex items-center gap-1 text-[11px] text-slate-500">
                            <Heart className="h-3 w-3 fill-rose-500 text-rose-500" />
                            <span className="font-mono font-semibold text-rose-600 dark:text-rose-400">{it.likes_count || 0}</span>
                            <span>· {catLabel(it.category)}</span>
                          </div>
                        </div>
                      </div>
                      <Button size="sm" variant={it.imported_to_cloud ? "ghost" : "secondary"} onClick={() => openImportModal(it)}>
                        {it.imported_to_cloud ? tx("已签名", "Signed") : tx("导入", "Import")}
                      </Button>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          )}

          {/* 分类筛选 + 排序 + 搜索条 */}
          <div className="space-y-3 rounded-2xl border border-slate-200/90 bg-white p-4 dark:border-slate-800 dark:bg-slate-900">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap gap-1.5">
                {tabs.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => {
                      setCat(t.id);
                      setPage(1);
                    }}
                    className={`cursor-pointer rounded-full px-3 py-1.5 text-xs font-semibold transition ${
                      cat === t.id
                        ? "bg-indigo-600 text-white shadow-xs"
                        : "bg-slate-100/80 text-slate-600 hover:bg-slate-200/70 dark:bg-slate-800 dark:text-slate-300 dark:hover:bg-slate-700"
                    }`}
                  >
                    {t.label} <span className="ml-0.5 opacity-75">({t.count})</span>
                  </button>
                ))}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <select
                  value={sortBy}
                  onChange={(e) => {
                    setSortBy(e.target.value as "hot" | "likes" | "name");
                    setPage(1);
                  }}
                  className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-medium text-slate-700 outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-200"
                >
                  <option value="hot">{tx("排序：最热（在用最多）", "Sort: Most Used")}</option>
                  <option value="likes">{tx("排序：好评最多（点赞）", "Sort: Most Liked")}</option>
                  <option value="name">{tx("排序：名称 A–Z", "Sort: Name A–Z")}</option>
                </select>
                <div className="relative w-64">
                  <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-slate-400" />
                  <input
                    value={search}
                    onChange={(e) => {
                      setSearch(e.target.value);
                      setPage(1);
                    }}
                    placeholder={tx("搜索 WorkBuddy / ZCode / Copilot / Squeeze...", "Search plugins, npm...")}
                    className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-8 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
                  />
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-2.5 text-[11px] text-slate-500 dark:border-slate-800">
              <div className="flex flex-wrap items-center gap-4">
                <label className="inline-flex cursor-pointer items-center gap-1.5">
                  <input
                    type="checkbox"
                    checked={onlyCommunity}
                    onChange={(e) => {
                      setOnlyCommunity(e.target.checked);
                      setPage(1);
                    }}
                    className="h-3.5 w-3.5 accent-indigo-600"
                  />
                  <span>{tx(`仅看 @magpie-community 社区官方 (${stats?.community_count ?? 0})`, `Community Official Only (${stats?.community_count ?? 0})`)}</span>
                </label>
                <label className="inline-flex cursor-pointer items-center gap-1.5">
                  <input
                    type="checkbox"
                    checked={onlyNotImported}
                    onChange={(e) => {
                      setOnlyNotImported(e.target.checked);
                      setPage(1);
                    }}
                    className="h-3.5 w-3.5 accent-indigo-600"
                  />
                  <span>{tx("仅看未导入自有库", "Hide Imported")}</span>
                </label>
              </div>
              <div className="flex items-center gap-3 font-mono">
                <span>{tx("数据源：", "Source: ")}{stats?.source || "magpie-community/plugins"}</span>
                <span>·</span>
                <span>{tx(`匹配 ${filtered.length} 个`, `${filtered.length} matched`)}</span>
              </div>
            </div>
          </div>

          {pageItems.length === 0 ? (
            <EmptyState title={tx("未找到匹配的 Magpie 插件", "No matching plugins")} description={tx("请尝试更换分类标签或清空搜索关键词。", "Try switching category tabs or clearing search.")} />
          ) : (
            <>
              <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
                {pageItems.map((it) => {
                  const checked = selectedIDs.includes(it.id);
                  const isProvider = it.category === "official_vendor" || it.category === "provider";
                  const isMiddleware = it.category === "middleware" || it.category === "privacy";
                  return (
                    <div
                      key={it.id}
                      className={`flex flex-col justify-between rounded-2xl border bg-white p-5 shadow-xs transition dark:bg-slate-900 ${
                        checked
                          ? "border-indigo-500 ring-2 ring-indigo-500/20 dark:border-indigo-500"
                          : "border-slate-200/90 hover:border-indigo-300 dark:border-slate-800 dark:hover:border-indigo-700"
                      }`}
                    >
                      <div>
                        <div className="flex items-start justify-between gap-2">
                          <div className="flex min-w-0 items-start gap-2.5">
                            <button
                              type="button"
                              onClick={() => toggleSelect(it.id)}
                              className="mt-2 shrink-0 cursor-pointer text-slate-400 hover:text-indigo-600"
                              title={tx("勾选用于批量签名导入", "Select for batch import")}
                            >
                              {checked ? <CheckSquare className="h-4 w-4 text-indigo-600" /> : <Square className="h-4 w-4" />}
                            </button>
                            <PluginIcon name={it.name} icon={it.icon} iconSlug={it.icon_slug} category={it.category} size={38} />
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5">
                                <span className="truncate text-sm font-bold text-slate-900 dark:text-white">{it.name}</span>
                                {it.community && (
                                  <span title="Magpie Community Official">
                                    <Sparkles className="h-3.5 w-3.5 shrink-0 text-amber-500" />
                                  </span>
                                )}
                              </div>
                              <div className="mt-0.5 truncate font-mono text-[11px] text-slate-400" title={it.package}>
                                {it.package}
                              </div>
                            </div>
                          </div>
                          <Badge tone={catBadgeTone(it.category)}>{catLabel(it.category)}</Badge>
                        </div>

                        <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
                          {it.imported_to_cloud && (
                            <Badge tone="emerald">
                              <ShieldCheck className="h-3 w-3" /> {tx("已在自有库", "Signed")}
                            </Badge>
                          )}
                          {it.community ? (
                            <Badge tone="indigo">{tx("magpie 社区", "Community")}</Badge>
                          ) : (
                            <Badge tone="neutral">{tx("第三方贡献", "3rd-Party")}</Badge>
                          )}
                          {(it.users_count || 0) > 0 && (
                            <span className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2 py-0.5 font-mono text-[11px] font-semibold text-slate-700 dark:bg-slate-800 dark:text-slate-300">
                              <Users className="h-3 w-3 text-indigo-500" /> {formatCompactUsers(it.users_count)}
                            </span>
                          )}
                          {(it.likes_count || 0) > 0 && (
                            <span className="inline-flex items-center gap-1 rounded-full bg-rose-50 px-2 py-0.5 font-mono text-[11px] font-semibold text-rose-600 dark:bg-rose-950/50 dark:text-rose-300">
                              <Heart className="h-3 w-3 fill-rose-500 text-rose-500" /> {it.likes_count}
                            </span>
                          )}
                        </div>

                        <p className="mt-3 line-clamp-3 text-xs leading-relaxed text-slate-600 dark:text-slate-400">
                          {locale === "zh" ? it.description_zh : it.description}
                        </p>
                      </div>

                      <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3.5 dark:border-slate-800">
                        <div className="flex items-center gap-1.5">
                          <Button size="sm" variant="secondary" onClick={() => openImportModal(it)}>
                            <ShieldCheck className="h-3.5 w-3.5" />
                            {it.imported_to_cloud ? tx("更新签名", "Re-sign") : tx("导入自有库", "Sign & Import")}
                          </Button>
                          {it.repo_url && (
                            <a
                              href={it.repo_url}
                              target="_blank"
                              rel="noreferrer"
                              className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-slate-200 text-slate-400 hover:bg-slate-50 hover:text-slate-700 dark:border-slate-700 dark:hover:bg-slate-800"
                              title={it.repo_url}
                            >
                              <ExternalLink className="h-3.5 w-3.5" />
                            </a>
                          )}
                        </div>

                        {isProvider && (
                          <Button size="sm" onClick={() => onUseAsChannel(it)}>
                            {tx("选用为供应商", "Use Provider")}
                          </Button>
                        )}
                        {isMiddleware && (
                          <Button size="sm" variant="primary" onClick={() => void onMountMiddleware(it)}>
                            <Layers className="h-3.5 w-3.5" />
                            {tx("挂载中间件", "Mount Hook")}
                          </Button>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>

              {/* 分页条 */}
              {totalPages > 1 && (
                <div className="flex items-center justify-between rounded-2xl border border-slate-200 bg-white px-4 py-3 text-xs dark:border-slate-800 dark:bg-slate-900">
                  <span className="text-slate-500">
                    {tx(
                      `第 ${safePage} / ${totalPages} 页 · 共 ${filtered.length} 个插件`,
                      `Page ${safePage} of ${totalPages} · ${filtered.length} plugins`
                    )}
                  </span>
                  <div className="flex items-center gap-2">
                    <Button size="sm" variant="secondary" disabled={safePage <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))}>
                      {tx("上一页", "Prev")}
                    </Button>
                    <Button size="sm" variant="secondary" disabled={safePage >= totalPages} onClick={() => setPage((p) => Math.min(totalPages, p + 1))}>
                      {tx("下一页", "Next")}
                    </Button>
                  </div>
                </div>
              )}
            </>
          )}

          {/* 官方同款底部快速导入栏：直接输入 npm 包名 / github:owner/repo 签名导入 */}
          <form
            onSubmit={handleCustomImport}
            className="flex flex-wrap items-center gap-3 rounded-2xl border border-slate-200/90 bg-white px-4 py-3 shadow-xs dark:border-slate-800 dark:bg-slate-900"
          >
            <div className="flex items-center gap-2 text-xs font-semibold text-slate-700 dark:text-slate-300">
              <PackagePlus className="h-4 w-4 text-indigo-500" />
              <span>{tx("已有想装的？", "Have a package?")}</span>
            </div>
            <input
              value={customSpec}
              onChange={(e) => setCustomSpec(e.target.value)}
              placeholder={tx("输入 npm 包名（如 @magpie-community/opencode-workbuddy-auth）、GitHub 仓库（github:owner/repo）或本机路径", "npm package, github:owner/repo, or local folder")}
              className="min-w-[260px] flex-1 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-xs outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-950"
            />
            <Button type="submit" size="sm" disabled={customLoading || !customSpec.trim()}>
              <ShieldCheck className="h-3.5 w-3.5" />
              {customLoading ? tx("签发中...", "Signing...") : tx("审核并签发导入", "Sign & Import")}
            </Button>
          </form>
        </>
      ) : (
        <div className="space-y-4">
          <div className="rounded-xl border border-slate-200 bg-white px-4 py-3 font-mono text-xs text-slate-600 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-400">
            <span className="font-sans font-semibold text-slate-900 dark:text-white">{tx("云端插件库 Ed25519 公钥：", "Registry Ed25519 Public Key: ")}</span>
            <span className="break-all">{pubKey || "initializing..."}</span>
          </div>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {cloudPlugins.map((p) => {
              const matched = items.find((it) => it.id === p.id);
              const fallbackSlug =
                matched?.icon_slug ||
                ({
                  "magpie-claude-coding": "claude-color",
                  "magpie-openai-compat": "openai",
                  "magpie-glm-coding-plan": "zhipu-color",
                  "magpie-kimi-code": "kimi-color",
                }[p.id] || "");
              const scopeLabel =
                ({
                  universal: tx("全端通用", "Universal"),
                  client_only: tx("仅客户端 Link", "Client Only"),
                  cloud_only: tx("仅云端网关", "Cloud Only"),
                }[p.target_scope] || p.target_scope);
              const kindLabel =
                ({
                  provider: tx("供应商插件", "Provider"),
                  middleware: tx("网关中间件", "Middleware"),
                  agent: tx("Agent 适配", "Agent"),
                  tools: tx("MCP 工具", "Tools"),
                  page: tx("扩展面板", "Page"),
                }[p.kind] || p.kind);

              return (
                <div
                  key={p.id}
                  className="flex flex-col justify-between rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900"
                >
                  <div>
                    <div className="flex items-start justify-between gap-3">
                      <div className="flex min-w-0 items-center gap-3">
                        <PluginIcon
                          name={p.name}
                          icon={matched?.icon}
                          iconSlug={fallbackSlug}
                          category={p.kind === "middleware" ? "middleware" : "provider"}
                          size={40}
                        />
                        <div className="min-w-0">
                          <div className="truncate text-sm font-bold text-slate-900 dark:text-white">
                            {p.name} · v{p.version}
                          </div>
                          <div className="mt-0.5 truncate font-mono text-[11px] text-slate-400">
                            {p.id} · {p.author}
                          </div>
                        </div>
                      </div>
                      <Badge dot tone={p.killed ? "rose" : "emerald"}>
                        {p.killed ? tx("已全局熔断", "KILLED") : tx("Ed25519 生效中", "Signed Active")}
                      </Badge>
                    </div>
                    <p className="mt-3 mb-3 text-xs leading-relaxed text-slate-600 dark:text-slate-400">{p.description}</p>
                    <div className="mb-4 flex flex-wrap gap-1.5">
                      <Badge tone="sky">{scopeLabel}</Badge>
                      <Badge tone="neutral">{kindLabel}</Badge>
                      {p.sharable && <Badge tone="violet">{tx("允许共享节点", "Sharable")}</Badge>}
                    </div>
                  </div>
                  <div className="flex flex-wrap gap-2 border-t border-slate-100 pt-3.5 dark:border-slate-800">
                    <Button size="sm" variant="secondary" onClick={() => setPreviewPlugin(p)}>
                      <Puzzle className="h-3.5 w-3.5" /> {tx("预览配置表单", "Preview Schema")}
                    </Button>
                    <Button
                      size="sm"
                      variant={p.killed ? "primary" : "danger"}
                      onClick={async () => {
                        await apiRequest(apiBase, `/api/v1/admin/plugins/${p.id}/kill`, {
                          method: "POST",
                          adminToken,
                          body: { killed: !p.killed },
                        });
                        setToast({
                          tone: "warning",
                          text: p.killed ? tx(`已恢复插件 ${p.name}`, `Restored ${p.name}`) : tx(`已向全网客户端 Link 下发熔断指令：${p.name}`, `Kill-Switch pushed for ${p.name}`),
                        });
                        await onRefresh();
                      }}
                    >
                      {p.killed ? tx("恢复上线", "Restore") : tx("全局熔断下线", "Kill-Switch")}
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* 弹窗：审核并签名导入自有库 */}
      <Modal
        open={Boolean(importModalItem)}
        onClose={() => setImportModalItem(null)}
        size="md"
        title={tx("审核并签名导入至自有云端插件库", "Audit & Ed25519 Sign to Cloud Registry")}
        subtitle={importModalItem ? `${importModalItem.name} (${importModalItem.package})` : ""}
        footer={
          <>
            <Button variant="secondary" onClick={() => setImportModalItem(null)}>{tx("取消", "Cancel")}</Button>
            <Button
              onClick={async () => {
                if (!importModalItem) return;
                await apiRequest(apiBase, "/api/v1/admin/marketplace/import", {
                  method: "POST",
                  adminToken,
                  body: { item_id: importModalItem.id, target_scope: importScope, sharable: importSharable },
                });
                setToast({ tone: "success", text: tx(`已用 Ed25519 私钥签名发布「${importModalItem.name}」，客户端 Link 可直接安装！`, `Signed & published ${importModalItem.name}!`) });
                setImportModalItem(null);
                await onRefresh();
              }}
            >
              {tx("确认审核并签发", "Sign & Publish")}
            </Button>
          </>
        }
      >
        {importModalItem && (
          <div className="space-y-4">
            <div className="flex items-center gap-3 rounded-xl bg-slate-50 p-3 dark:bg-slate-950">
              <PluginIcon name={importModalItem.name} icon={importModalItem.icon} iconSlug={importModalItem.icon_slug} category={importModalItem.category} size={40} />
              <div className="text-xs leading-relaxed text-slate-600 dark:text-slate-400">
                {locale === "zh" ? importModalItem.description_zh : importModalItem.description}
              </div>
            </div>
            <Select label={tx("允许安装范围 (Target Scope)", "Target Scope")} value={importScope} onChange={(e) => setImportScope(e.target.value)}>
              <option value="universal">{tx("云端 + 客户端全通用 (universal)", "Universal (Cloud & Link)")}</option>
              <option value="client_only">{tx("仅限客户端 Link (client_only)", "Client Link Only")}</option>
              <option value="cloud_only">{tx("仅限云端中转站 (cloud_only)", "Cloud Only")}</option>
            </Select>
            <label className="flex items-center gap-2 text-xs text-slate-700 dark:text-slate-300">
              <input type="checkbox" checked={importSharable} onChange={(e) => setImportSharable(e.target.checked)} className="h-4 w-4 accent-indigo-600" />
              {tx("允许接入 P2P 共享节点池赚取收益（仅已签名插件可开启）", "Allow participation in Shared Edge Node Pool")}
            </label>
          </div>
        )}
      </Modal>

      {/* 弹窗：动态 SchemaForm 预览 */}
      <Modal
        open={Boolean(previewPlugin)}
        onClose={() => setPreviewPlugin(null)}
        title={previewPlugin ? `${tx("客户端 Link 自动渲染表单预览", "Client SchemaForm Preview")} · ${previewPlugin.name}` : ""}
        subtitle={tx("客户端 Link 无需升级二进制，即按此 JSON Schema 动态生成配置弹窗", "Rendered dynamically in Client Link without binary updates")}
      >
        {previewPlugin && (
          <SchemaForm
            schema={previewPlugin.config_schema as JSONSchemaObject}
            values={{}}
            onChange={() => {}}
          />
        )}
      </Modal>
    </div>
  );
}
