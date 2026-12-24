import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  Command,
  Languages,
  LogOut,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Settings,
  ShieldCheck,
  Sparkles,
  Sun,
  UserCheck,
  X,
} from "lucide-react";
import { useI18n } from "@mtsec/i18n";

export interface FeaturePlugin {
  id: string;
  label: string;
  description?: string;
  group?: string;
  icon?: React.ReactNode;
  capabilityKey?: string;
  badge?: string;
  badgeTone?: "indigo" | "emerald" | "violet" | "amber" | "neutral";
  render: () => React.ReactNode;
}

export interface AppShellUser {
  name: string;
  email?: string;
  roleLabel?: string;
  roleTone?: "indigo" | "emerald" | "violet" | "amber" | "rose";
  avatarText?: string;
  onSwitchAccount?: () => void;
  onOpenSettings?: () => void;
  onSignOut?: () => void;
}

const BADGE_INACTIVE_STYLES: Record<NonNullable<FeaturePlugin["badgeTone"]>, string> = {
  indigo: "bg-indigo-50 text-indigo-600 dark:bg-indigo-500/15 dark:text-indigo-300",
  emerald: "bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300",
  violet: "bg-violet-50 text-violet-700 dark:bg-violet-500/15 dark:text-violet-300",
  amber: "bg-amber-50 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300",
  neutral: "bg-slate-200/70 text-slate-600 dark:bg-slate-800 dark:text-slate-400",
};

const ROLE_PILL_STYLES: Record<NonNullable<AppShellUser["roleTone"]>, string> = {
  indigo: "bg-indigo-50 text-indigo-700 border-indigo-200/70 dark:bg-indigo-500/15 dark:text-indigo-300 dark:border-indigo-500/30",
  emerald: "bg-emerald-50 text-emerald-700 border-emerald-200/70 dark:bg-emerald-500/15 dark:text-emerald-300 dark:border-emerald-500/30",
  violet: "bg-violet-50 text-violet-700 border-violet-200/70 dark:bg-violet-500/15 dark:text-violet-300 dark:border-violet-500/30",
  amber: "bg-amber-50 text-amber-700 border-amber-200/70 dark:bg-amber-500/15 dark:text-amber-300 dark:border-amber-500/30",
  rose: "bg-rose-50 text-rose-700 border-rose-200/70 dark:bg-rose-500/15 dark:text-rose-300 dark:border-rose-500/30",
};

/**
 * OwlayAI Studio 微内核应用壳 v3.0：
 * - 专业设计师质感侧边栏（支持折叠图标轨、快捷指令搜索 ⌘K、可折叠分组、发光激活态图标徽章与底部实时内核脉冲卡）
 * - 顶栏防折行面包屑 + 右上角登录用户身份胶囊与账号管理浮层
 */
export function AppShell({
  brand,
  subtitle,
  brandLogo,
  accentGradient = "from-indigo-600 to-violet-600",
  features,
  activeId,
  onSelect,
  capabilities = {},
  topbarBadges,
  topbarRight,
  sidebarFooter,
  user,
}: {
  brand: string;
  subtitle: string;
  brandLogo?: React.ReactNode;
  accentGradient?: string;
  features: FeaturePlugin[];
  activeId: string;
  onSelect: (id: string) => void;
  capabilities?: Record<string, boolean>;
  topbarBadges?: React.ReactNode;
  topbarRight?: React.ReactNode;
  sidebarFooter?: React.ReactNode;
  user?: AppShellUser;
}) {
  const { locale, toggleLocale, tx } = useI18n();
  const [dark, setDark] = useState<boolean>(() => {
    try {
      return localStorage.getItem("mtsec_theme") === "dark";
    } catch {
      return false;
    }
  });
  const [collapsed, setCollapsed] = useState<boolean>(() => {
    try {
      return localStorage.getItem("owlay_sidebar_collapsed") === "1";
    } catch {
      return false;
    }
  });
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>({});
  const [quickOpen, setQuickOpen] = useState(false);
  const [quickQuery, setQuickQuery] = useState("");
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const userMenuRef = useRef<HTMLDivElement | null>(null);
  const quickInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    try {
      localStorage.setItem("mtsec_theme", dark ? "dark" : "light");
    } catch {
      // ignore
    }
  }, [dark]);

  useEffect(() => {
    try {
      localStorage.setItem("owlay_sidebar_collapsed", collapsed ? "1" : "0");
    } catch {
      // ignore
    }
  }, [collapsed]);

  // Global Cmd/Ctrl+K quick navigation palette + Escape close
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setQuickOpen((v) => !v);
        setQuickQuery("");
      } else if (e.key === "Escape") {
        setQuickOpen(false);
        setUserMenuOpen(false);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => {
    if (quickOpen) {
      setTimeout(() => quickInputRef.current?.focus(), 20);
    }
  }, [quickOpen]);

  // Close user menu on outside click
  useEffect(() => {
    if (!userMenuOpen) return;
    const onDown = (e: MouseEvent) => {
      if (userMenuRef.current && !userMenuRef.current.contains(e.target as Node)) {
        setUserMenuOpen(false);
      }
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [userMenuOpen]);

  const visible = useMemo(
    () => features.filter((f) => !f.capabilityKey || capabilities[f.capabilityKey] !== false),
    [features, capabilities]
  );
  const current = visible.find((f) => f.id === activeId) || visible[0];

  const groups = useMemo(() => {
    const out: Array<{ name: string; items: FeaturePlugin[] }> = [];
    for (const item of visible) {
      const g = item.group || "";
      let bucket = out.find((x) => x.name === g);
      if (!bucket) {
        bucket = { name: g, items: [] };
        out.push(bucket);
      }
      bucket.items.push(item);
    }
    return out;
  }, [visible]);

  const quickFiltered = useMemo(() => {
    const q = quickQuery.trim().toLowerCase();
    if (!q) return visible;
    return visible.filter((f) =>
      `${f.label} ${f.group || ""} ${f.description || ""} ${f.id}`.toLowerCase().includes(q)
    );
  }, [visible, quickQuery]);

  const userInitials = useMemo(() => {
    if (!user?.name) return "U";
    if (user.avatarText) return user.avatarText.slice(0, 2).toUpperCase();
    const clean = user.name.trim();
    return clean.slice(0, 1).toUpperCase();
  }, [user?.name, user?.avatarText]);

  return (
    <div className="flex min-h-screen bg-[#F4F6FA] text-slate-900 antialiased dark:bg-[#080A0F] dark:text-slate-100">
      {/* =====================================================================
          左侧专业设计师导航栏（珍珠白/曜石黑分层 + 可折叠图标轨 + ⌘K 快捷直达）
         ===================================================================== */}
      <aside
        className={`sticky top-0 z-30 flex h-screen shrink-0 flex-col border-r border-slate-200/80 bg-[#FAFBFC] transition-[width] duration-200 ease-out dark:border-white/[0.07] dark:bg-[#0C0F16] ${
          collapsed ? "w-[74px]" : "w-[264px]"
        }`}
      >
        {/* 顶部微妙品牌光晕装饰 */}
        <div className="pointer-events-none absolute inset-x-0 top-0 h-28 bg-gradient-to-b from-indigo-500/[0.06] via-violet-500/[0.02] to-transparent dark:from-indigo-500/[0.12] dark:via-violet-500/[0.03]" />

        {/* 1. 品牌标识与折叠按钮 */}
        <div className={`relative flex h-16 items-center border-b border-slate-200/70 dark:border-white/[0.06] ${collapsed ? "justify-center px-2" : "justify-between px-4"}`}>
          <div className={`flex min-w-0 items-center ${collapsed ? "justify-center" : "gap-3"}`}>
            <div className="relative shrink-0">
              {brandLogo || (
                <div className={`flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br ${accentGradient} text-sm font-bold text-white shadow-sm`}>
                  O
                </div>
              )}
            </div>
            {!collapsed && (
              <div className="min-w-0">
                <div className="truncate text-[14.5px] font-extrabold tracking-tight text-slate-900 dark:text-white">
                  {brand}
                </div>
                <div className="truncate text-[11px] font-medium text-slate-500 dark:text-slate-400">
                  {subtitle}
                </div>
              </div>
            )}
          </div>

          {!collapsed && (
            <button
              type="button"
              onClick={() => setCollapsed(true)}
              title={tx("收起侧边栏", "Collapse sidebar")}
              className="inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-lg text-slate-400 transition hover:bg-slate-200/60 hover:text-slate-700 dark:text-slate-500 dark:hover:bg-white/[0.06] dark:hover:text-slate-200"
            >
              <PanelLeftClose className="h-4 w-4" />
            </button>
          )}
        </div>

        {/* 2. 快捷搜索跳转条（展开态显示 ⌘K 搜索框，折叠态显示展开与搜索微按钮） */}
        <div className={`relative ${collapsed ? "px-2.5 pt-3 pb-1" : "px-3.5 pt-3.5 pb-2"}`}>
          {collapsed ? (
            <div className="flex flex-col items-center gap-1.5">
              <button
                type="button"
                onClick={() => setCollapsed(false)}
                title={tx("展开侧边栏", "Expand sidebar")}
                className="flex h-9 w-9 cursor-pointer items-center justify-center rounded-xl border border-slate-200/80 bg-white text-slate-500 shadow-2xs transition hover:border-indigo-300 hover:text-indigo-600 dark:border-white/[0.08] dark:bg-white/[0.04] dark:text-slate-400 dark:hover:text-indigo-300"
              >
                <PanelLeftOpen className="h-4 w-4" />
              </button>
              <button
                type="button"
                onClick={() => {
                  setQuickQuery("");
                  setQuickOpen(true);
                }}
                title={tx("快捷搜索 (Ctrl+K)", "Quick jump (Ctrl+K)")}
                className="flex h-9 w-9 cursor-pointer items-center justify-center rounded-xl text-slate-400 transition hover:bg-slate-200/60 hover:text-slate-700 dark:text-slate-500 dark:hover:bg-white/[0.06] dark:hover:text-slate-200"
              >
                <Search className="h-4 w-4" />
              </button>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => {
                setQuickQuery("");
                setQuickOpen(true);
              }}
              className="group flex w-full cursor-pointer items-center justify-between rounded-xl border border-slate-200/85 bg-white/90 px-3 py-2 text-xs text-slate-400 shadow-[0_1px_2px_rgba(15,23,42,0.03)] transition hover:border-indigo-300/80 hover:text-slate-600 dark:border-white/[0.08] dark:bg-white/[0.03] dark:text-slate-500 dark:hover:border-indigo-500/40 dark:hover:text-slate-300"
            >
              <span className="flex items-center gap-2 truncate">
                <Search className="h-3.5 w-3.5 text-slate-400 transition group-hover:text-indigo-500" />
                <span className="truncate">{tx("快速跳转菜单…", "Quick jump…")}</span>
              </span>
              <kbd className="inline-flex shrink-0 items-center gap-0.5 rounded-md border border-slate-200/90 bg-slate-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-slate-400 dark:border-white/[0.08] dark:bg-white/[0.04]">
                <Command className="h-2.5 w-2.5" />K
              </kbd>
            </button>
          )}
        </div>

        {/* 3. 分组导航菜单列表 */}
        <nav className={`relative flex-1 overflow-y-auto ${collapsed ? "space-y-3 px-2.5 py-2" : "space-y-4 px-3 py-2"}`}>
          {groups.map((grp, grpIdx) => {
            const grpKey = grp.name || `grp_${grpIdx}`;
            const isGroupCollapsed = !collapsed && Boolean(collapsedGroups[grpKey]);
            return (
              <div key={grpKey} className="space-y-1">
                {grp.name && !collapsed && (
                  <button
                    type="button"
                    onClick={() =>
                      setCollapsedGroups((prev) => ({ ...prev, [grpKey]: !prev[grpKey] }))
                    }
                    className="group flex w-full cursor-pointer items-center justify-between px-2.5 pt-1 pb-1 text-left"
                  >
                    <span className="text-[10.5px] font-bold tracking-[0.08em] text-slate-400/95 uppercase transition group-hover:text-slate-600 dark:text-slate-500 dark:group-hover:text-slate-300">
                      {grp.name}
                    </span>
                    <ChevronDown
                      className={`h-3 w-3 text-slate-300 transition-transform duration-150 group-hover:text-slate-500 dark:text-slate-600 ${
                        isGroupCollapsed ? "-rotate-90" : ""
                      }`}
                    />
                  </button>
                )}
                {collapsed && grpIdx > 0 && (
                  <div className="mx-2 my-2 border-t border-slate-200/70 dark:border-white/[0.06]" />
                )}

                {!isGroupCollapsed && (
                  <div className="space-y-1">
                    {grp.items.map((item) => {
                      const active = current?.id === item.id;
                      const badgeTone = item.badgeTone || "neutral";
                      return (
                        <button
                          key={item.id}
                          type="button"
                          onClick={() => onSelect(item.id)}
                          title={collapsed ? `${item.label}${item.badge ? ` (${item.badge})` : ""}` : undefined}
                          className={`group relative flex w-full cursor-pointer items-center transition-all duration-150 ${
                            collapsed
                              ? "justify-center rounded-xl p-2"
                              : "justify-between rounded-xl px-2.5 py-2 text-left"
                          } ${
                            active
                              ? "bg-white text-slate-900 shadow-[0_2px_8px_-2px_rgba(79,70,229,0.14),0_0_0_1px_rgba(99,102,241,0.18)] dark:bg-white/[0.07] dark:text-white dark:shadow-[inset_0_1px_0_rgba(255,255,255,0.08),0_0_0_1px_rgba(129,140,248,0.28)]"
                              : "text-slate-600 hover:bg-slate-200/50 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-white/[0.045] dark:hover:text-slate-100"
                          }`}
                        >
                          {/* 激活态左侧渐变发光指示条 */}
                          {active && !collapsed && (
                            <span
                              className={`absolute top-2 bottom-2 left-0 w-[3px] rounded-r-full bg-gradient-to-b ${accentGradient} shadow-[0_0_8px_rgba(99,102,241,0.55)]`}
                            />
                          )}

                          <span className={`flex min-w-0 items-center ${collapsed ? "justify-center" : "gap-2.5"}`}>
                            {/* 精致图标容器胶囊 */}
                            <span
                              className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg transition-all duration-150 ${
                                active
                                  ? `bg-gradient-to-br ${accentGradient} text-white shadow-xs shadow-indigo-500/25`
                                  : "bg-slate-200/55 text-slate-500 group-hover:bg-white group-hover:text-indigo-600 group-hover:shadow-2xs dark:bg-white/[0.05] dark:text-slate-400 dark:group-hover:bg-white/[0.1] dark:group-hover:text-indigo-300"
                              }`}
                            >
                              {item.icon}
                            </span>

                            {!collapsed && (
                              <span className="min-w-0 flex-1">
                                <span
                                  className={`block truncate text-[13px] leading-snug ${
                                    active ? "font-semibold tracking-tight text-slate-900 dark:text-white" : "font-medium"
                                  }`}
                                >
                                  {item.label}
                                </span>
                                {item.description && (
                                  <span className="block truncate text-[10.5px] font-normal text-slate-400 dark:text-slate-500">
                                    {item.description}
                                  </span>
                                )}
                              </span>
                            )}
                          </span>

                          {!collapsed && item.badge && (
                            <span
                              className={`ml-2 shrink-0 rounded-md px-1.5 py-0.5 font-mono text-[10.5px] font-semibold tabular-nums transition ${
                                active
                                  ? "bg-indigo-50 text-indigo-700 ring-1 ring-indigo-200/80 dark:bg-indigo-500/25 dark:text-indigo-200 dark:ring-indigo-400/30"
                                  : BADGE_INACTIVE_STYLES[badgeTone]
                              }`}
                            >
                              {item.badge}
                            </span>
                          )}

                          {/* 折叠态微角标 */}
                          {collapsed && active && (
                            <span className="absolute right-1.5 bottom-1.5 h-1.5 w-1.5 rounded-full bg-indigo-500" />
                          )}
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>
            );
          })}
        </nav>

        {/* 4. 底部内核实时状态卡 */}
        <div className={`relative border-t border-slate-200/70 dark:border-white/[0.06] ${collapsed ? "p-2.5" : "p-3"}`}>
          {collapsed ? (
            <div
              title={tx("OwlayAI 内置 Magpie 核心运行中", "OwlayAI Embedded Magpie Core Online")}
              className="mx-auto flex h-9 w-9 items-center justify-center rounded-xl border border-emerald-200/80 bg-emerald-50/70 dark:border-emerald-500/30 dark:bg-emerald-500/10"
            >
              <span className="relative flex h-2.5 w-2.5">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-emerald-500" />
              </span>
            </div>
          ) : (
            sidebarFooter || (
              <div className="rounded-xl border border-slate-200/80 bg-gradient-to-br from-white to-slate-50/90 px-3 py-2.5 text-[11px] shadow-2xs dark:border-white/[0.07] dark:from-white/[0.04] dark:to-white/[0.015]">
                <div className="flex items-center justify-between font-semibold text-slate-800 dark:text-slate-100">
                  <span className="flex items-center gap-1.5">
                    <Sparkles className="h-3.5 w-3.5 text-indigo-500" />
                    OwlayAI · {tx("猫头鹰内核", "Owl Core")}
                  </span>
                  <span className="relative flex h-2 w-2">
                    <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                    <span className="relative inline-flex h-2 w-2 rounded-full bg-emerald-500" />
                  </span>
                </div>
                <div className="mt-1 flex items-center justify-between text-[10.5px] text-slate-400 dark:text-slate-500">
                  <span>{tx("Go 1.26 · 内置 Magpie 内核", "Go 1.26 · Embedded Magpie")}</span>
                </div>
              </div>
            )
          )}
        </div>
      </aside>

      {/* =====================================================================
          右侧主视口：防折行精致顶栏 + 右上角登录用户身份菜单
         ===================================================================== */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-16 items-center justify-between gap-4 border-b border-slate-200/80 bg-white/85 px-6 backdrop-blur-md dark:border-white/[0.07] dark:bg-[#0C0F16]/85">
          {/* 左侧：面包屑与实时引擎徽章（严格不折行） */}
          <div className="flex min-w-0 items-center gap-2.5">
            {current?.group && (
              <>
                <span className="hidden shrink-0 whitespace-nowrap text-xs font-medium text-slate-400 lg:inline">
                  {current.group}
                </span>
                <ChevronRight className="hidden h-3.5 w-3.5 shrink-0 text-slate-300 lg:inline dark:text-slate-600" />
              </>
            )}
            <h1 className="truncate whitespace-nowrap text-[15px] font-bold tracking-tight text-slate-900 dark:text-white">
              {current?.label}
            </h1>
            {topbarBadges && (
              <div className="ml-1 hidden shrink-0 items-center gap-2 whitespace-nowrap xl:flex">
                {topbarBadges}
              </div>
            )}
          </div>

          {/* 右侧：快捷操作 + 语言/主题 + 登录用户名身份胶囊 */}
          <div className="flex shrink-0 items-center gap-2">
            {topbarRight}

            <div className="hidden h-5 w-px bg-slate-200/80 sm:block dark:bg-white/[0.08]" />

            <button
              type="button"
              onClick={toggleLocale}
              title={tx("切换为英文", "Switch to Chinese")}
              className="inline-flex h-8 shrink-0 cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-lg border border-slate-200/90 bg-white px-2.5 text-xs font-medium text-slate-700 transition hover:bg-slate-50 dark:border-white/[0.08] dark:bg-white/[0.04] dark:text-slate-200 dark:hover:bg-white/[0.08]"
            >
              <Languages className="h-3.5 w-3.5 text-indigo-500" />
              {locale === "zh" ? "中文" : "EN"}
            </button>

            <button
              type="button"
              onClick={() => setDark((d) => !d)}
              title={dark ? tx("切换浅色模式", "Light mode") : tx("切换深色模式", "Dark mode")}
              className="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-lg border border-slate-200/90 bg-white text-slate-600 transition hover:bg-slate-50 dark:border-white/[0.08] dark:bg-white/[0.04] dark:text-slate-300 dark:hover:bg-white/[0.08]"
            >
              {dark ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />}
            </button>

            {/* 右上角登录用户名身份胶囊与下拉面板 */}
            {user && (
              <div ref={userMenuRef} className="relative">
                <button
                  type="button"
                  onClick={() => setUserMenuOpen((v) => !v)}
                  className="group flex h-9 shrink-0 cursor-pointer items-center gap-2.5 rounded-xl border border-slate-200/90 bg-white py-1 pr-2.5 pl-1.5 text-left shadow-2xs transition hover:border-indigo-300 hover:bg-indigo-50/30 dark:border-white/[0.09] dark:bg-white/[0.04] dark:hover:border-indigo-500/40 dark:hover:bg-white/[0.08]"
                >
                  <div className="relative flex h-6.5 w-6.5 shrink-0 items-center justify-center rounded-lg bg-gradient-to-br from-indigo-600 via-violet-600 to-purple-600 text-[11px] font-bold text-white shadow-xs">
                    {userInitials}
                    <span className="absolute -right-0.5 -bottom-0.5 h-2 w-2 rounded-full border-[1.5px] border-white bg-emerald-500 dark:border-[#0C0F16]" />
                  </div>
                  <div className="min-w-0 leading-tight">
                    <div className="max-w-[140px] truncate whitespace-nowrap text-[12.5px] font-semibold text-slate-900 dark:text-white">
                      {user.name}
                    </div>
                    {user.roleLabel && (
                      <div className="max-w-[140px] truncate whitespace-nowrap text-[10px] font-medium text-slate-400 dark:text-slate-400">
                        {user.roleLabel}
                      </div>
                    )}
                  </div>
                  <ChevronDown
                    className={`h-3.5 w-3.5 shrink-0 text-slate-400 transition-transform duration-150 ${
                      userMenuOpen ? "rotate-180 text-indigo-500" : "group-hover:text-slate-600"
                    }`}
                  />
                </button>

                {userMenuOpen && (
                  <div className="absolute right-0 mt-2 w-64 overflow-hidden rounded-2xl border border-slate-200/90 bg-white p-1.5 shadow-xl shadow-slate-900/10 dark:border-white/[0.1] dark:bg-[#121620] dark:shadow-black/40">
                    <div className="rounded-xl bg-slate-50/90 p-3 dark:bg-white/[0.03]">
                      <div className="flex items-center gap-2.5">
                        <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-600 via-violet-600 to-purple-600 text-xs font-bold text-white shadow-xs">
                          {userInitials}
                        </div>
                        <div className="min-w-0 flex-1">
                          <div className="truncate text-xs font-bold text-slate-900 dark:text-white">
                            {user.name}
                          </div>
                          {user.email && (
                            <div className="truncate font-mono text-[10.5px] text-slate-500 dark:text-slate-400">
                              {user.email}
                            </div>
                          )}
                        </div>
                      </div>
                      {user.roleLabel && (
                        <div className="mt-2.5 flex items-center justify-between">
                          <span
                            className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[10.5px] font-semibold ${
                              ROLE_PILL_STYLES[user.roleTone || "indigo"]
                            }`}
                          >
                            <ShieldCheck className="h-3 w-3" />
                            {user.roleLabel}
                          </span>
                          <span className="inline-flex items-center gap-1 text-[10px] font-medium text-emerald-600 dark:text-emerald-400">
                            <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                            {tx("已认证在线", "Verified")}
                          </span>
                        </div>
                      )}
                    </div>

                    <div className="mt-1 space-y-0.5">
                      {user.onSwitchAccount && (
                        <button
                          type="button"
                          onClick={() => {
                            setUserMenuOpen(false);
                            user.onSwitchAccount?.();
                          }}
                          className="flex w-full cursor-pointer items-center gap-2 rounded-xl px-3 py-2 text-xs font-medium text-slate-700 transition hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-white/[0.06]"
                        >
                          <UserCheck className="h-3.5 w-3.5 text-indigo-500" />
                          {tx("修改显示名 / 切换账号", "Edit Profile / Switch")}
                        </button>
                      )}
                      {user.onOpenSettings && (
                        <button
                          type="button"
                          onClick={() => {
                            setUserMenuOpen(false);
                            user.onOpenSettings?.();
                          }}
                          className="flex w-full cursor-pointer items-center gap-2 rounded-xl px-3 py-2 text-xs font-medium text-slate-700 transition hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-white/[0.06]"
                        >
                          <Settings className="h-3.5 w-3.5 text-slate-400" />
                          {tx("安全与系统设置", "Security & Settings")}
                        </button>
                      )}
                      {user.onSignOut && (
                        <button
                          type="button"
                          onClick={() => {
                            setUserMenuOpen(false);
                            user.onSignOut?.();
                          }}
                          className="flex w-full cursor-pointer items-center gap-2 rounded-xl px-3 py-2 text-xs font-medium text-rose-600 transition hover:bg-rose-50 dark:text-rose-400 dark:hover:bg-rose-500/10"
                        >
                          <LogOut className="h-3.5 w-3.5" />
                          {tx("退出登录", "Sign Out")}
                        </button>
                      )}
                    </div>
                  </div>
                )}
              </div>
            )}
          </div>
        </header>

        <main className="mx-auto w-full max-w-[1400px] flex-1 px-7 py-6">{current?.render()}</main>
      </div>

      {/* =====================================================================
          ⌘K 快捷导航命令面板
         ===================================================================== */}
      {quickOpen && (
        <div
          className="fixed inset-0 z-50 flex items-start justify-center bg-slate-950/40 px-4 pt-[14vh] backdrop-blur-xs"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setQuickOpen(false);
          }}
        >
          <div className="w-full max-w-lg overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-2xl dark:border-white/[0.1] dark:bg-[#111520]">
            <div className="flex items-center gap-2.5 border-b border-slate-100 px-4 py-3 dark:border-white/[0.06]">
              <Search className="h-4 w-4 text-indigo-500" />
              <input
                ref={quickInputRef}
                value={quickQuery}
                onChange={(e) => setQuickQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && quickFiltered.length > 0) {
                    onSelect(quickFiltered[0].id);
                    setQuickOpen(false);
                  }
                }}
                placeholder={tx("输入功能名称快速直达，如 实测台 / WorkBuddy / 市场 / 脱敏…", "Jump to any workspace view…")}
                className="flex-1 bg-transparent text-sm text-slate-900 outline-none placeholder:text-slate-400 dark:text-white"
              />
              <button
                type="button"
                onClick={() => setQuickOpen(false)}
                className="inline-flex h-6 w-6 cursor-pointer items-center justify-center rounded-md text-slate-400 hover:bg-slate-100 hover:text-slate-600 dark:hover:bg-white/[0.06]"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
            <div className="max-h-80 overflow-y-auto p-2">
              {quickFiltered.length === 0 ? (
                <div className="py-8 text-center text-xs text-slate-400">
                  {tx("未找到匹配的菜单项", "No matching navigation items")}
                </div>
              ) : (
                quickFiltered.map((item) => {
                  const active = current?.id === item.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      onClick={() => {
                        onSelect(item.id);
                        setQuickOpen(false);
                      }}
                      className={`flex w-full cursor-pointer items-center justify-between rounded-xl px-3 py-2.5 text-left transition ${
                        active
                          ? "bg-indigo-50 text-indigo-700 dark:bg-indigo-500/15 dark:text-indigo-200"
                          : "text-slate-700 hover:bg-slate-100 dark:text-slate-200 dark:hover:bg-white/[0.05]"
                      }`}
                    >
                      <span className="flex items-center gap-2.5">
                        <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-slate-100 text-slate-600 dark:bg-white/[0.06] dark:text-slate-300">
                          {item.icon}
                        </span>
                        <span>
                          <span className="block text-xs font-semibold">{item.label}</span>
                          {item.group && (
                            <span className="block text-[10.5px] text-slate-400">{item.group}</span>
                          )}
                        </span>
                      </span>
                      {item.badge && (
                        <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10.5px] font-semibold text-slate-500 dark:bg-white/[0.06] dark:text-slate-400">
                          {item.badge}
                        </span>
                      )}
                    </button>
                  );
                })
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
